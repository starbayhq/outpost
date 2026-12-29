package resources

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

var rootSSHQuery = []string{"sshd", "-T", "-C", "user=root"}

func TestPlainKeys(t *testing.T) {
	key := systemtest.TestKey()
	for _, tc := range []struct {
		name, line string
		valid      bool
	}{
		{"plain", "  " + key + " example comment", true},
		{"CRLF", key + "\r", true},
		{"options", `from="example.com",no-agent-forwarding ` + key, false},
		{"force command with spaces", `command="echo hello world" ` + key, false},
		{"certificate authority", "cert-authority " + key, false},
		{"comment", "# " + key, false},
		{"mismatched type", strings.Replace(key, "ssh-ed25519", "ssh-rsa", 1), false},
		{"truncated key", strings.TrimRight(key[:len(key)-4], "="), false},
		{"invalid encoding", "ssh-ed25519 !!!", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			typ, entry := plainKey(tc.line)
			if tc.valid && (typ != "ssh-ed25519" || entry != key) || !tc.valid && (typ != "" || entry != "") {
				t.Fatal("unexpected public key parsing")
			}
		})
	}
}

func TestPlainKeyFields(t *testing.T) {
	check := func(valid bool, kind string, fields ...string) {
		t.Helper()
		var blob []byte
		for _, field := range append([]string{kind}, fields...) {
			blob = binary.BigEndian.AppendUint32(blob, uint32(len(field)))
			blob = append(blob, field...)
		}
		line := kind + " " + base64.StdEncoding.EncodeToString(blob)
		typ, entry := plainKey(line)
		if valid && (typ != kind || entry != line) || !valid && (typ != "" || entry != "") {
			t.Fatalf("%s key with %d fields, want valid=%t", kind, len(fields), valid)
		}
	}
	modulus := "\x00\x80" + strings.Repeat("\x55", 255)
	check(true, "ssh-rsa", "\x01\x00\x01", modulus)
	for _, invalid := range []string{"", "\x00", "\x00\x01", "\x80"} {
		check(false, "ssh-rsa", invalid, modulus)
		check(false, "ssh-rsa", "\x01\x00\x01", invalid)
	}
	const sk = "sk-ssh-ed25519@openssh.com"
	ed := strings.Repeat("\x00", 32)
	check(true, sk, ed, "ssh:")
	check(false, sk, ed)
	check(false, sk, ed, "")
	check(false, "ssh-ed25519", ed, "extra")
	for _, curve := range []elliptic.Curve{elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		p := curve.Params()
		point, err := (&ecdsa.PublicKey{Curve: curve, X: p.Gx, Y: p.Gy}).Bytes()
		if err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("nistp%d", p.BitSize)
		check(true, "ecdsa-sha2-"+name, name, string(point))
		check(false, "ecdsa-sha2-"+name, "other", string(point))
		check(false, "ecdsa-sha2-"+name, name, string(point[:len(point)-1]))
		check(p.BitSize == 256, "sk-ecdsa-sha2-"+name+"@openssh.com", name, string(point), "ssh:")
	}
}

func testRSAKey(bits int) string {
	blob := binary.BigEndian.AppendUint32(nil, 7)
	blob = append(blob, "ssh-rsa\x00\x00\x00\x03\x01\x00\x01"...)
	blob = binary.BigEndian.AppendUint32(blob, uint32(bits/8+1))
	blob = append(append(blob, 0, 0x80), make([]byte, bits/8-1)...)
	return "ssh-rsa " + base64.StdEncoding.EncodeToString(blob)
}

// sshd ignores a key its policy refuses, so that key must not count as root's way in.
func TestRootKeyPolicy(t *testing.T) {
	const algorithms, methods = "pubkeyacceptedalgorithms ssh-ed25519,", "authenticationmethods any"
	ed := systemtest.TestKey()
	for _, tc := range []struct {
		name, key, from, to, reason string
	}{
		{name: "stock Ed25519", key: ed},
		{name: "stock RSA", key: testRSAKey(2048)},
		{"one RSA signature", testRSAKey(2048), "rsa-sha2-512,", "", ""},
		{"key type refused", ed, algorithms, "pubkeyacceptedalgorithms ", "that sshd accepts"},
		{"only a certificate accepted", ed, algorithms, "pubkeyacceptedalgorithms ssh-ed25519-cert-v01@openssh.com,", "that sshd accepts"},
		{"algorithms unknown", ed, "pubkeyacceptedalgorithms", "other", "that sshd accepts"},
		{"RSA with SHA-1 only", testRSAKey(2048), "rsa-sha2-512,rsa-sha2-256", "ssh-rsa", "that sshd accepts"},
		{"RSA below limit", testRSAKey(2048), "requiredrsasize 1024", "requiredrsasize 3072", "that sshd accepts"},
		{"RSA limit unknown", testRSAKey(2048), "requiredrsasize 1024\n", "", "that sshd accepts"},
		{"public key alternative", ed, methods, "authenticationmethods publickey,password publickey", ""},
		{"second factor", ed, methods, "authenticationmethods publickey,password", "AuthenticationMethods"},
		{"two keys", ed, methods, "authenticationmethods publickey,publickey", "AuthenticationMethods"},
		{"methods unknown", ed, methods + "\n", "", "AuthenticationMethods"},
		{"allowed users", ed, methods, methods + "\nallowusers dev", "AllowUsers"},
		{"several allowed users", ed, methods, methods + "\nallowusers dev\nallowusers ops", "AllowUsers"},
		{"denied users", ed, methods, methods + "\ndenyusers root", "DenyUsers"},
		{"allowed groups", ed, methods, methods + "\nallowgroups ssh", "AllowGroups"},
		{"denied groups", ed, methods, methods + "\ndenygroups root", "DenyGroups"},
		{"revocation setting omitted", ed, "revokedkeys none\n", "", ""},
		{"revocation list", ed, "revokedkeys none", "revokedkeys /etc/ssh/revoked", "RevokedKeys"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccountHost()
			f.Nodes[paths.AuthorizedKeys("/root")].Data = tc.key + "\n"
			policy := strings.Replace(systemtest.SSHKeyPolicy, tc.from, tc.to, 1)
			f.Script(system.Result{Out: "permitrootlogin yes\npubkeyauthentication yes\nauthorizedkeysfile .ssh/authorized_keys\n" + policy}, rootSSHQuery...)
			if reason := RootKeyLogin(f, rootSSHQuery); (reason == "") != (tc.reason == "") || !strings.Contains(reason, tc.reason) {
				t.Fatalf("reason %q, want %q", reason, tc.reason)
			}
		})
	}
}

func TestProviderConsoleKeySkipped(t *testing.T) {
	f := newAccountHost()
	file := f.Nodes[paths.AuthorizedKeys("/root")]
	console := systemtest.TestKey() + ` {"os_user":"root","actor_email":"dev@example.com","expire_at":"2026-01-01T00:00:00Z"}-dotty_ssh`
	for _, end := range []string{"\n", "\r\n"} {
		file.Data = "# Added and Managed by DigitalOcean Droplet Agent" + end + console + end
		if reason := RootKeyLogin(f, rootSSHQuery); !strings.Contains(reason, "no supported plain public keys") {
			t.Fatalf("a temporary console key counts as a root login: %q", reason)
		}
	}
	owner := testRSAKey(2048)
	file.Data = owner + "\n" + console + "\n"
	if k := rootKeys(f, rootSSHQuery); string(k.data) != owner+"\n" || len(k.counts) != 1 {
		t.Fatalf("copied %q", k.data)
	}
}

func TestRootKeyLineEndings(t *testing.T) {
	f := newAccountHost()
	file := f.Nodes[paths.AuthorizedKeys("/root")]
	key := systemtest.TestKey()
	file.Data = key + "\r\n"
	if reason := RootKeyLogin(f, rootSSHQuery); reason != "" {
		t.Fatal("valid CRLF key rejected", reason)
	}
	file.Data = key[:len(key)-4] + "\r" + key[len(key)-4:] + "\n"
	if reason := RootKeyLogin(f, rootSSHQuery); reason == "" {
		t.Error("a carriage return inside the key satisfied the root login check")
	}
	a := Account{Config: config.Config{Developer: "dev", CreateDeveloper: true}}
	if _, _, err := a.Inspect(f); err != nil {
		t.Fatal(err)
	}
	malformed := file.Data
	file.Data = key
	if err := a.Apply(t.Context(), f); err == nil || len(f.Mutations()) != 0 {
		t.Fatal("accepted a key that became eligible after review")
	}
	file.Data = malformed
	if err := a.Apply(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if f.Nodes[paths.AuthorizedKeys("/home/dev")] != nil {
		t.Fatal("copied the malformed key into the new account")
	}
}

func newAccountHost() *systemtest.Fake {
	f := systemtest.New()
	f.Dir("/home", 0, 0755)
	f.Account("root", 0, "/root", "/bin/bash")
	f.Dir("/root/.ssh", 0, 0700)
	key := systemtest.TestKey()
	f.File(paths.AuthorizedKeys("/root"), key+" private-comment\nno-agent-forwarding "+key+"\n", 0, 0600)
	f.Script(system.Result{Out: "permitrootlogin prohibit-password\npubkeyauthentication yes\nauthorizedkeysfile .ssh/authorized_keys .ssh/authorized_keys2\n" + systemtest.SSHKeyPolicy}, rootSSHQuery...)
	f.OnExecute = func(argv []string) (system.Result, error) {
		if !slices.Equal(argv, []string{"useradd", "--create-home", "--home-dir", "/home/dev", "--shell", "/bin/bash", "--user-group", "--groups", "", "--", "dev"}) {
			return system.Result{}, errors.New("unexpected account command")
		}
		f.Account("dev", 1000, "/home/dev", "/bin/bash")
		return system.Result{}, nil
	}
	return f
}

func TestRootKeySourcePrefixes(t *testing.T) {
	for _, tc := range []struct {
		name, prefix string
		allowed      bool
	}{
		{"relative", "", true},
		{"absolute", "/root/", true},
		{"home token", "%h/", true},
		{"absolute then home token", "/root/%h/", false},
		{"home token then absolute", "%h//root/", false},
		{"repeated absolute", "/root//root/", false},
		{"repeated home token", "%h/%h/", false},
	} {
		for _, file := range []string{"authorized_keys", "authorized_keys2"} {
			t.Run(tc.name+"/"+file, func(t *testing.T) {
				f := newAccountHost()
				path := "/root/.ssh/" + file
				f.File(path, systemtest.TestKey()+"\n", 0, 0600)
				source := tc.prefix + ".ssh/" + file
				f.Script(system.Result{Out: "permitrootlogin yes\npubkeyauthentication yes\nauthorizedkeysfile " + source + "\n" + systemtest.SSHKeyPolicy}, rootSSHQuery...)
				reason := RootKeyLogin(f, rootSSHQuery)
				read := calledWith(f, "ReadFile", path)
				if (reason == "") != tc.allowed || read != tc.allowed || len(f.Mutations()) != 0 {
					t.Fatalf("source %q: reason %q, stock file read %t, mutations %d", source, reason, read, len(f.Mutations()))
				}
			})
		}
	}
}

func TestInitialKeysWrittenOnce(t *testing.T) {
	for _, failSeed := range []bool{false, true} {
		f := newAccountHost()
		if failSeed {
			f.Errors["CreateAuthorizedKeys"] = errors.New("private-detail")
		}
		a := Account{Config: config.Config{Developer: "dev", CreateDeveloper: true}}
		key := systemtest.TestKey()
		missing, message, err := a.Inspect(f)
		if err != nil || !missing || len(f.Mutations()) != 0 || !strings.Contains(message, "1 ssh-ed25519") ||
			strings.Contains(message, key) || strings.Contains(message, "private-comment") {
			t.Fatal("plan should show only key counts and types")
		}

		var log bytes.Buffer
		ctx := system.WithCommandLog(t.Context(), output.CommandLog(&log))
		err = a.Apply(ctx, f)
		if !strings.Contains(log.String(), "useradd") || strings.Contains(log.String(), key) ||
			strings.Contains(log.String(), "private-comment") {
			t.Fatal("account command log should omit key contents")
		}
		path := paths.AuthorizedKeys("/home/dev")
		if failSeed {
			if err == nil || !strings.Contains(err.Error(), "sudo -u dev -H") || strings.Contains(err.Error(), "private-detail") {
				t.Fatal("expected manual steps without command or key contents")
			}
		} else if n := f.Nodes[path]; err != nil || n == nil || n.UID != 1000 || n.Mode.Perm() != 0600 || n.Data != key+"\n" {
			t.Fatal("first creation should copy only the plain key as the new developer")
		}
		delete(f.Nodes, path)
		f.Calls = nil
		if err := a.Apply(ctx, f); err != nil || len(f.Mutations()) != 0 || f.Nodes[path] != nil {
			t.Fatal("rerun must never reseed the existing account")
		}
	}
}

func TestUnknownOrUnsafeRootSourceSkipsInitialKeys(t *testing.T) {
	const manual = "effective SSH key source"
	for _, tc := range []struct {
		name, guidance string
		edit           func(*systemtest.Fake)
	}{
		{"absent directory", "Root has no .ssh directory. For the default key file", func(f *systemtest.Fake) {
			delete(f.Nodes, paths.AuthorizedKeys("/root"))
			delete(f.Nodes, "/root/.ssh")
		}},
		{"PermitRootLogin no", manual, func(f *systemtest.Fake) {
			f.Script(system.Result{Out: "permitrootlogin no\npubkeyauthentication yes\nauthorizedkeysfile .ssh/authorized_keys\n" + systemtest.SSHKeyPolicy}, rootSSHQuery...)
		}},
		{"unknown settings", manual, func(f *systemtest.Fake) { f.Script(system.Result{Code: 1}, rootSSHQuery...) }},
		{"nonstandard source", manual, func(f *systemtest.Fake) {
			f.Script(system.Result{Out: "permitrootlogin yes\npubkeyauthentication yes\nauthorizedkeysfile /etc/ssh/keys\n" + systemtest.SSHKeyPolicy}, rootSSHQuery...)
		}},
		{"symlink source", manual, func(f *systemtest.Fake) { f.Link(paths.AuthorizedKeys("/root"), "/tmp/other") }},
		{"writable source", manual, func(f *systemtest.Fake) { f.Nodes[paths.AuthorizedKeys("/root")].Mode = 0666 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccountHost()
			tc.edit(f)
			a := Account{Config: config.Config{Developer: "dev", CreateDeveloper: true}}
			missing, message, err := a.Inspect(f)
			if err != nil || !missing || !strings.Contains(message, tc.guidance) || len(f.Mutations()) != 0 {
				t.Fatal("expected manual SSH guidance")
			}
			if err := a.Apply(t.Context(), f); err != nil || f.Nodes[paths.AuthorizedKeys("/home/dev")] != nil {
				t.Fatal("account should be created without initial keys")
			}
			if calledWith(f, "ReadFile", paths.AuthorizedKeys("/root")) {
				t.Fatal("unsafe or unknown key source was read")
			}
		})
	}
}

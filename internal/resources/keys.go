package resources

import (
	"crypto/ecdh"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/system"
)

// RootSSHSettings reads effective settings for root when sshd can evaluate them.
func RootSSHSettings(s system.Facts) map[string]string {
	return sshSettings(s, system.RootSSH())
}

func sshSettings(s system.Facts, query []string) map[string]string {
	if s.Euid() != 0 {
		return nil
	}
	r := s.Query(query...)
	if r.Code != 0 {
		return nil
	}
	settings := make(map[string]string)
	for line := range strings.SplitSeq(r.Out, "\n") {
		key, v, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		if _, duplicate := settings[key]; duplicate {
			settings[key] = ""
		} else {
			settings[key] = strings.TrimSpace(v)
		}
	}
	return settings
}

// RootKeyLogin reports why root has no supported plain login key under the settings that
// query prints, or an empty string when it has one.
func RootKeyLogin(f system.Facts, query []string) string {
	return rootKeys(f, query).reason
}

type keySeed struct {
	data          []byte
	counts        map[string]int
	reason        string
	standardFiles bool
}

func (k keySeed) summary(name string) string {
	if len(k.data) == 0 {
		if k.standardFiles {
			return k.reason + " " + addDefaultKey(name)
		}
		return k.reason + " Skip initial SSH keys. " + manualSSH(name)
	}
	var types []string
	for t, n := range k.counts {
		types = append(types, fmt.Sprintf("%d %s", n, t))
	}
	slices.Sort(types)
	return "Copy plain root SSH keys into the new developer's default authorized_keys (" +
		strings.Join(types, ", ") + "). Test a second SSH login."
}

func rootKeys(s system.Facts, query []string) keySeed {
	settings := sshSettings(s, query)
	switch settings["permitrootlogin"] {
	case "no":
		return keySeed{reason: "PermitRootLogin is no."}
	case "forced-commands-only":
		return keySeed{reason: "Root login requires forced commands."}
	case "yes", "prohibit-password", "without-password":
	default:
		return keySeed{reason: "Root SSH settings are unavailable."}
	}
	if settings["pubkeyauthentication"] != "yes" {
		return keySeed{reason: "Root public key authentication is disabled or unknown."}
	}
	for _, rule := range []string{"allowusers", "denyusers", "allowgroups", "denygroups"} {
		if _, set := settings[rule]; set {
			return keySeed{reason: "SSH logins are restricted by AllowUsers, DenyUsers, AllowGroups or DenyGroups."}
		}
	}
	// sshd omits this setting or prints none when no list is configured.
	if list, set := settings["revokedkeys"]; set && list != "none" {
		return keySeed{reason: "RevokedKeys is set and could refuse root's key."}
	}
	// With passwords off, a method list that also needs one would leave no way in.
	methods := strings.Fields(settings["authenticationmethods"])
	if !slices.Contains(methods, "any") && !slices.Contains(methods, "publickey") {
		return keySeed{reason: "Root's AuthenticationMethods need more than a public key or are unknown."}
	}
	u, err := s.LookupUser("root")
	sources := strings.Fields(settings["authorizedkeysfile"])
	if err != nil || u.Name != "root" || u.UID != 0 || u.Home != "/root" || len(sources) == 0 {
		return keySeed{reason: "Root's authorized key source is unknown."}
	}
	for i, source := range sources {
		// Resolve the supported key filenames relative to root's home.
		source, hasRootPrefix := strings.CutPrefix(source, "/root/")
		if !hasRootPrefix {
			source = strings.TrimPrefix(source, "%h/")
		}
		if source != ".ssh/authorized_keys" && source != ".ssh/authorized_keys2" {
			return keySeed{reason: "Root uses a nonstandard authorized key source."}
		}
		sources[i] = filepath.Join(u.Home, source)
	}
	if err := system.TrustedDirectory(s, "/root/.ssh", false); errors.Is(err, fs.ErrNotExist) {
		return keySeed{reason: "Root has no .ssh directory.", standardFiles: true}
	} else if err != nil {
		return keySeed{reason: "Root's .ssh directory is unreadable or unsafe."}
	}
	return readRootKeys(s, sources, settings)
}

func readRootKeys(s system.Facts, sources []string, settings map[string]string) keySeed {
	k := keySeed{counts: make(map[string]int), standardFiles: true}
	seen := make(map[string]bool)
	for _, path := range sources {
		f, err := s.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !f.Mode.IsRegular() || f.UID != 0 || f.Mode.Perm()&0022 != 0 {
			return keySeed{reason: "A root authorized key file is unreadable or unsafe."}
		}
		data, err := s.ReadFile(path)
		if err != nil {
			return keySeed{reason: "Cannot read a root authorized key file."}
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			// DigitalOcean's agent adds a temporary key for each web console login and
			// removes it by this ending. A copy would keep it valid for good.
			if strings.HasSuffix(strings.TrimSpace(line), "dotty_ssh") {
				continue
			}
			keyType, key := plainKey(line)
			if key != "" && !seen[key] && acceptedKey(settings, keyType, key) {
				seen[key] = true
				k.counts[keyType]++
				k.data = append(k.data, key+"\n"...)
			}
		}
	}
	if len(k.data) == 0 {
		k.reason = "Root's authorized key files contain no supported plain public keys that sshd accepts."
	}
	return k
}

// acceptedKey applies sshd's algorithm list and RSA size limit. sshd ignores any other
// key, so counting one could leave root without a working login.
func acceptedKey(settings map[string]string, keyType, key string) bool {
	accepted := strings.Split(settings["pubkeyacceptedalgorithms"], ",")
	if keyType != "ssh-rsa" {
		return slices.Contains(accepted, keyType)
	}
	blob, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(key, "ssh-rsa "))
	wire := sshWire(blob)
	wire.field() // Key type
	wire.field() // Exponent
	minimum, err := strconv.Atoi(settings["requiredrsasize"])
	// Current clients sign with SHA-2, even for a key stored as ssh-rsa.
	return err == nil && new(big.Int).SetBytes(wire.field()).BitLen() >= minimum &&
		(slices.Contains(accepted, "rsa-sha2-256") || slices.Contains(accepted, "rsa-sha2-512"))
}

// sshWire consumes length-prefixed SSH fields. Invalid input cannot produce a field.
type sshWire []byte

func (b *sshWire) field() []byte {
	if len(*b) >= 4 {
		n := uint64(binary.BigEndian.Uint32(*b))
		if n <= uint64(len(*b)-4) {
			field := (*b)[4 : 4+n]
			*b = (*b)[4+n:]
			return field
		}
	}
	*b = nil
	return nil
}

func positiveMPInt(bytes []byte) bool {
	if len(bytes) == 0 || bytes[0]&0x80 != 0 {
		return false
	}
	return bytes[0] != 0 || len(bytes) > 1 && bytes[1]&0x80 != 0
}

func plainKey(line string) (keyType, entry string) {
	fields := strings.FieldsFunc(strings.TrimSuffix(line, "\r"), func(r rune) bool {
		return r == ' ' || r == '\t'
	})
	// Even Strict base64 decoding ignores line breaks inside the encoded key.
	if len(fields) < 2 || strings.ContainsAny(fields[1], "\r\n") {
		return "", ""
	}
	keyType = fields[0]
	blob, err := base64.StdEncoding.Strict().DecodeString(fields[1])
	if err != nil {
		return "", ""
	}
	payload := sshWire(blob)
	if string(payload.field()) != keyType {
		return "", ""
	}
	var valid bool
	switch keyType {
	case "ssh-ed25519", "sk-ssh-ed25519@openssh.com":
		valid = len(payload.field()) == 32
	case "ssh-rsa":
		valid = positiveMPInt(payload.field()) && positiveMPInt(payload.field())
	case "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521",
		"sk-ecdsa-sha2-nistp256@openssh.com":
		valid = payload.ecdsaKey(keyType)
	}
	if strings.HasPrefix(keyType, "sk-") {
		valid = valid && len(payload.field()) > 0
	}
	if !valid || len(payload) != 0 {
		return "", ""
	}
	// Comments are unnecessary and may contain identifying data.
	return keyType, keyType + " " + fields[1]
}

func (b *sshWire) ecdsaKey(keyType string) bool {
	keyType = strings.TrimPrefix(keyType, "sk-")
	curveName := strings.TrimSuffix(strings.TrimPrefix(keyType, "ecdsa-sha2-"), "@openssh.com")
	if string(b.field()) != curveName {
		return false
	}
	curve := ecdh.P256()
	switch curveName {
	case "nistp384":
		curve = ecdh.P384()
	case "nistp521":
		curve = ecdh.P521()
	}
	_, err := curve.NewPublicKey(b.field())
	return err == nil
}

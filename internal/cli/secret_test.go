package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/testsupport"
)

const marker = "fixture-value-unique-to-stdin"

type secretReader func([]byte) (int, error)

func (r secretReader) Read(p []byte) (int, error) { return r(p) }

func secretCLI(t *testing.T, f *systemtest.Fake, in io.Reader, want int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	code := testsupport.Run(args, f, in, &out, &stderr)
	report := out.String() + stderr.String()
	if code != want {
		t.Errorf("%v exited %d, want %d: %s", args, code, want, report)
	}
	if strings.Contains(report, marker) || strings.Contains(fmt.Sprint(f.Calls), marker) {
		t.Fatal("secret appeared in output or the call trace")
	}
	for _, c := range f.Calls {
		switch c.Method {
		case "AcquireLock", "NewLog", "AppendLog", "Execute", "DevExecute":
			t.Fatalf("unexpected secret operation %s", c.Method)
		}
	}
	return report
}

func TestSecretExactBytesAndRotation(t *testing.T) {
	f := systemtest.Ubuntu()
	const cfg = "/etc/fixture/config.toml"
	f.File(cfg, systemtest.Minimal, 0, 0644)
	delete(f.Nodes, paths.Config)
	name := "9" + strings.Repeat("x", 61) + "-"
	path := outpost.SecretPath(name)
	if path != paths.Secrets+"/"+name {
		t.Fatal(path)
	}
	for _, value := range []string{marker + "\x00\xff\n\r\n ", marker, strings.Repeat("x", 1<<20), "x"} {
		old := f.Nodes[path]
		report := secretCLI(t, f, strings.NewReader(value), 0, "--config", cfg, "secret", name)
		node := f.Nodes[path]
		if !strings.Contains(report, "Stored secret "+name+".") || node == nil || old == node ||
			node.Data != value || node.Mode != 0600 || !node.RootOwnedFile() {
			t.Fatal("secret publication did not preserve the expected bytes or metadata")
		}
	}
}

func TestSecretRejectsInvalidNamesAndGatesBeforeStdin(t *testing.T) {
	neverRead := secretReader(func([]byte) (int, error) {
		t.Error("stdin was read before validation")
		return 0, io.EOF
	})
	for _, args := range [][]string{
		{"secret"}, {"secret", ""}, {"secret", "../item"}, {"secret", "upperA"}, {"secret", "x/y"},
		{"secret", "bad_name"}, {"secret", "-bad"}, {"secret", strings.Repeat("x", 64)}, {"secret", "valid", "extra"},
		{"secret", "valid", "--yes"}, {"secret", "valid", "--exit-code"},
	} {
		f := systemtest.Ubuntu()
		secretCLI(t, f, neverRead, 2, args...)
		if len(f.Calls) != 0 {
			t.Fatal("invalid arguments reached the host", f.Calls)
		}
	}
	for _, tc := range []struct {
		name        string
		code        int
		setup       func(*systemtest.Fake)
		wantMessage string
	}{
		{"non-root", 1, func(f *systemtest.Fake) { f.UID = 1000 }, "root administration session"},
		{"executable", 1, func(f *systemtest.Fake) { f.Nodes[f.Binary].Mode = 0777 }, "installed executable"},
		{"config", 1, func(f *systemtest.Fake) { f.Nodes[paths.Config].UID = 1000 }, "untrusted configuration"},
		{"missing config", 2, func(f *systemtest.Fake) { delete(f.Nodes, paths.Config) }, "Cannot read the configuration"},
		{"invalid config", 2, func(f *systemtest.Fake) { f.Nodes[paths.Config].Data = "bad = [" }, "line"},
		{"platform", 3, func(f *systemtest.Fake) { f.Kernel = "darwin" }, "Unsupported platform"},
		{"pid 1", 3, func(f *systemtest.Fake) { f.Nodes[paths.PIDOne].Data = "init\n" }, "systemd as PID 1"},
		{"arm64", 3, func(f *systemtest.Fake) { f.Script(outpost.Result{Out: "arm64\n"}, "dpkg", "--print-architecture") }, "allow-experimental-platform"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			tc.setup(f)
			got := secretCLI(t, f, neverRead, tc.code, "secret", "new-name")
			if !strings.Contains(got, tc.wantMessage) || len(f.Mutations()) != 0 {
				t.Fatal(got, f.Mutations())
			}
		})
	}
	f := systemtest.Ubuntu()
	f.Script(outpost.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	secretCLI(t, f, strings.NewReader(marker), 0, "secret", "new-name", "--allow-experimental-platform")
}

func TestSecretRejectsBadInputWithoutLeaking(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   io.Reader
		code int
		msg  string
	}{
		{"missing", nil, 2, "No secret on standard input."},
		{"empty", strings.NewReader(""), 2, "No secret on standard input."},
		{"oversize", strings.NewReader(marker + strings.Repeat("x", 1<<20)), 2, "1 byte to 1 MiB"},
		{"read error", secretReader(func(p []byte) (int, error) { return copy(p, marker), errors.New(marker) }), 1, "could not read secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			if got := secretCLI(t, f, tc.in, tc.code, "secret", "demo"); !strings.Contains(got, tc.msg) || len(f.Mutations()) != 0 {
				t.Fatal(got, f.Mutations())
			}
		})
	}
}

func TestSecretCancellationBeforeMutation(t *testing.T) {
	for _, before := range []bool{true, false} {
		f := systemtest.Ubuntu()
		ctx, cancel := context.WithCancel(context.Background())
		if before {
			cancel()
		}
		in := secretReader(func(p []byte) (int, error) {
			if before {
				t.Error("read stdin with a cancelled context")
			}
			cancel()
			return copy(p, marker), io.EOF
		})
		var out, stderr bytes.Buffer
		if code := cli.RunContext(ctx, nil, []string{"secret", "demo"}, f, in, &out, &stderr); code != 1 ||
			!strings.Contains(stderr.String(), "context canceled") || len(f.Mutations()) != 0 ||
			strings.Contains(stderr.String()+out.String()+fmt.Sprint(f.Calls), marker) {
			t.Fatal(code, stderr.String(), f.Mutations())
		}
		cancel()
	}
}

func TestSecretRefusesUnsafeDestination(t *testing.T) {
	path := outpost.SecretPath("demo")
	for _, tc := range []struct {
		name  string
		setup func(*systemtest.Fake)
		msg   string
	}{
		{"symlink", func(f *systemtest.Fake) { f.Link(path, paths.Config) }, "could not store the secret"},
		{"directory", func(f *systemtest.Fake) { f.Dir(path, 0, 0700) }, "could not store the secret"},
		{"FIFO", func(f *systemtest.Fake) { f.File(path, "", 0, fs.ModeNamedPipe|0600) }, "could not store the secret"},
		{"owner", func(f *systemtest.Fake) { f.File(path, "old", 1000, 0600) }, "could not store the secret"},
		{"group", func(f *systemtest.Fake) { f.File(path, "old", 0, 0600).GID = 1000 }, "could not store the secret"},
		{"hard link", func(f *systemtest.Fake) { f.File(path, "old", 0, 0600).Links = 2 }, "could not store the secret"},
		{"write error", func(f *systemtest.Fake) { f.Errors["WriteFileAtomic "+path] = errors.New(marker) }, "could not store the secret"},
		{"writable parent", func(f *systemtest.Fake) { f.Dir(paths.Secrets, 0, 0775) }, "could not prepare the secret directory"},
		{"linked parent", func(f *systemtest.Fake) { f.Link(paths.Secrets, "/etc") }, "could not prepare the secret directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			tc.setup(f)
			old, config := f.Nodes[path], f.Nodes[paths.Config]
			report := secretCLI(t, f, strings.NewReader(marker), 1, "secret", "demo")
			if !strings.Contains(report, tc.msg) || f.Nodes[path] != old || f.Nodes[paths.Config] != config {
				t.Fatal("refusal changed an existing entry")
			}
		})
	}
}

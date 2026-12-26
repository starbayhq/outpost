package cli_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/testsupport"
)

const (
	testID    = "0123456789abcdef0123456789abcdef"
	idFile    = "/etc/machine-id"
	claimFile = "/etc/outpost-machine"
)

func claimedHost() *testsupport.Fake {
	f := testsupport.Workbench()
	f.ClaimMachine("example", testID)
	return f
}

func TestMachineCommandGate(t *testing.T) {
	for _, args := range [][]string{
		{"info"}, {"info", "--json"},
		{"doctor"}, {"init"}, {"init", "--print"}, {"plan", "--config", "/etc/other"},
		{"status"}, {"status", "--json"}, {"status", "core", "--json"}, {"status", "demo/job", "--json"},
		{"apply", "--yes"}, {"secret", "example"}, {"run", "demo/job"},
		{"upgrade", "mise", "--latest"}, {"upgrade", "mise", "--yes"},
	} {
		f := claimedHost()
		in := strings.NewReader("untouched")
		var out, diag bytes.Buffer
		code := testsupport.RunForMachine("other", args, f, in, &out, &diag, component(job("operation")))
		if code != 1 || !strings.Contains(diag.String(), "machine identity mismatch") || out.Len() != 0 ||
			in.Len() != len("untouched") || len(f.Mutations()) != 0 || strings.Contains(diag.String(), testID) {
			t.Fatalf("%v: exit %d, out %q, diagnostic %q, mutations %v", args, code, &out, &diag, f.Mutations())
		}
		for _, c := range f.Calls {
			if c.Method != "ReadFile" && c.Method != "Lstat" {
				t.Fatalf("%v: unexpected work before claim check: %v", args, c)
			}
		}
	}
	for _, args := range [][]string{{"version", "--no-color"}, {"--help"}, {"run", "--help"}, {"secret", "--help"}, {"operations", "--json"}, {"operations", "demo/job"}} {
		f := testsupport.New()
		if code := testsupport.RunForMachine("example", args, f, nil, io.Discard, io.Discard, component(job("operation"))); code != 0 || len(f.Calls) != 0 {
			t.Fatalf("%v: exit %d, calls %v", args, code, f.Calls)
		}
	}
	for _, name := range []string{"", "-leading", "two words", "bad\nname", strings.Repeat("a", 64)} {
		f := testsupport.New()
		if code := testsupport.RunForMachine(name, []string{"version"}, f, nil, io.Discard, io.Discard); code != 2 || len(f.Calls) != 0 {
			t.Fatalf("invalid name accepted: exit %d, calls %v", code, f.Calls)
		}
	}
}

func TestMachineClaim(t *testing.T) {
	check := func(f *testsupport.Fake, want int) {
		t.Helper()
		f.Calls = nil
		var out, diag bytes.Buffer
		code := testsupport.RunForMachine("example", []string{"plan", "--exit-code"}, f, nil, &out, &diag)
		if code != want || len(f.Mutations()) != 0 || want == 1 && (diag.Len() == 0 || out.Len() != 0) {
			t.Fatalf("unexpected identity check, exit %d, want %d", code, want)
		}
		report := out.String() + diag.String()
		// Include the truncated ID, uppercase ID and unrelated claim used below.
		for _, marker := range []string{testID[1:], strings.ToUpper(testID), strings.Repeat("0", 32), strings.Repeat("a", 32)} {
			if strings.Contains(report, marker) {
				t.Fatal("machine ID exposed")
			}
		}
		if want == 0 {
			// A valid identity must be checked before any host inspection.
			for i, op := range []string{
				"Lstat /", "Lstat /etc", "Lstat " + idFile, "ReadFile " + idFile,
				"Lstat " + claimFile, "ReadFile " + claimFile,
			} {
				if i >= len(f.Calls) || f.Calls[i].Method+" "+strings.Join(f.Calls[i].Args, " ") != op {
					t.Fatalf("expected %s at call %d", op, i)
				}
			}
		}
	}
	for _, uid := range []int{0, 1000} {
		f := claimedHost()
		f.UID = uid
		check(f, 0)
		f.Nodes[idFile].Mode = 0644
		check(f, 0)
	}
	for _, path := range []string{"/", "/etc", idFile, claimFile} {
		for _, change := range []func(*testsupport.Fake){
			func(f *testsupport.Fake) { f.Errors["Lstat "+path] = errors.New("cannot stat") },
			func(f *testsupport.Fake) { f.Nodes[path].UID = 1000 },
			func(f *testsupport.Fake) { f.Nodes[path].GID = 1000 },
			func(f *testsupport.Fake) { f.Nodes[path].Mode |= fs.ModeSticky },
			func(f *testsupport.Fake) { f.Nodes[path].Mode &^= 0077 },
			func(f *testsupport.Fake) { f.Nodes[path].Mode |= 0020 },
			func(f *testsupport.Fake) { f.Link(path, "/tmp/other") },
			func(f *testsupport.Fake) {
				f.Nodes["/target"] = f.Nodes[path]
				f.Nodes["/target/machine-id"] = f.Nodes[idFile]
				f.Nodes["/target/outpost-machine"] = f.Nodes[claimFile]
				f.Link(path, "/target")
			},
		} {
			f := claimedHost()
			change(f)
			check(f, 1)
		}
	}
	for _, path := range []string{idFile, claimFile} {
		f := claimedHost()
		delete(f.Nodes, path)
		check(f, 1)
		f = claimedHost()
		f.Nodes[path].Links = 2
		check(f, 1)
		f = claimedHost()
		f.Errors["ReadFile "+path] = errors.New("must remain private " + testID)
		check(f, 1)
	}
	for _, bad := range []string{
		strings.Repeat("0", 32) + "\n", strings.ToUpper(testID) + "\n", "x\n",
		testID[1:] + "\n", testID + "a\n", "g" + testID[1:] + "\n",
		testID, testID + "\n\n", testID + "\r\n", testID + "\x00\n",
	} {
		f := claimedHost()
		f.Nodes[idFile].Data = bad
		f.Nodes[claimFile].Data = "example " + bad
		check(f, 1)
	}
	f := claimedHost()
	f.Nodes[claimFile].Mode = 0444
	check(f, 1)
	const line = "example " + testID
	for _, bad := range []string{
		"Example " + testID + "\n", "example " + strings.Repeat("a", 32) + "\n",
		"example  " + testID + "\n", "example\t" + testID + "\n",
		line, line + "\n\n", line + "\r\n", line + "\x00\n", line + "\nextra\n",
	} {
		f := claimedHost()
		f.Nodes[claimFile].Data = bad
		check(f, 1)
	}
}

func TestClaimedMachineWorkflow(t *testing.T) {
	f := claimedHost()
	f.Script(outpost.Result{}, jobPath)
	for _, args := range [][]string{{"apply", "--yes"}, {"secret", "sample"}, {"run", "demo/job"}, {"status", "--exit-code"}} {
		var out, diag bytes.Buffer
		code := testsupport.RunForMachine("example", args, f, strings.NewReader("fixture"), &out, &diag, component(job("operation")))
		if code != 0 || strings.Contains(out.String()+diag.String(), testID) {
			t.Fatalf("%v: exit %d, out %s, diagnostic %s", args, code, &out, &diag)
		}
	}
	if f.Nodes[outpost.SecretPath("sample")].Data != "fixture" || !strings.HasSuffix(f.Nodes[recordPath].Data, " 0\n") ||
		f.Nodes[idFile].Data != testID+"\n" || f.Nodes[claimFile].Data != "example "+testID+"\n" {
		t.Fatal("unexpected operation, secret or identity state")
	}
}

type changingMachine struct{ *testsupport.Fake }

func (h changingMachine) AcquireLock(path string) (io.Closer, error) {
	lock, err := h.Fake.AcquireLock(path)
	if err == nil {
		other := strings.Repeat("2", 32) + "\n"
		h.Nodes[idFile].Data = other
		h.Nodes[claimFile].Data = "example " + other
	}
	return lock, err
}

func TestMachineChangeUnderLock(t *testing.T) {
	for _, args := range [][]string{{"run", "demo/job"}, {"upgrade", "codex", "--yes"}} {
		h := changingMachine{upgradeHost()}
		h.ClaimMachine("example", testID)
		op := job("operation")
		h.File(jobPath, op.Body, 0, 0755)
		name := "example"
		var diag bytes.Buffer
		code := cli.RunContext(t.Context(), &name, args, h, nil, io.Discard, &diag, component(op))
		if code != 1 || !strings.Contains(diag.String(), "machine identity mismatch") {
			t.Fatalf("%v: exit %d, diagnostic %s", args, code, &diag)
		}
		for _, c := range h.Mutations() {
			if c.Method != "MkdirAll" && c.Method != "AcquireLock" {
				t.Fatalf("%v: unexpected mutation %v", args, c)
			}
		}
	}
}

type changingInput struct {
	*bytes.Buffer
	change func()
}

func (in changingInput) Read(p []byte) (int, error) {
	in.change()
	return in.Buffer.Read(p)
}

func TestMachineChangeDuringInput(t *testing.T) {
	for _, args := range [][]string{{"secret", "sample"}, {"apply"}} {
		f := claimedHost()
		f.Terminal = true
		in := changingInput{bytes.NewBufferString("y\n"), func() {
			other := strings.Repeat("1", 32) + "\n"
			f.Nodes[idFile].Data = other
			f.Nodes[claimFile].Data = "example " + other
		}}
		var diag bytes.Buffer
		code := testsupport.RunForMachine("example", args, f, in, io.Discard, &diag, component(job("operation")))
		if code != 1 || !strings.Contains(diag.String(), "machine identity mismatch") {
			t.Fatalf("%v: %d %s", args, code, &diag)
		}
		for _, call := range f.Mutations() {
			if args[0] == "secret" || call.Method != "MkdirAll" && call.Method != "AcquireLock" {
				t.Fatalf("%v: unexpected mutation %v", args, call)
			}
		}
	}
}

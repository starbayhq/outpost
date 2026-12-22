package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestInteractiveKeyWarning(t *testing.T) {
	f := claimedHost()
	f.Terminal = true
	delete(f.Nodes, paths.AuthorizedKeys("/home/dev"))
	var out, diag bytes.Buffer
	code := cli.RunContext(t.Context(), new("example"), []string{"status", "account", "-i", "--exit-code", "--no-color"},
		f, bytes.NewBufferString("f\n1\n/SSH key warning\nq\n"), &out, &diag)
	if code != 0 || diag.Len() != 0 || len(f.Mutations()) != 0 || !strings.Contains(out.String(), "1 SSH key warning") ||
		!strings.Contains(out.String(), "Search results  ·  1") ||
		!strings.Contains(out.String(), "Findings") || !strings.Contains(out.String(), "missing or empty") {
		t.Fatal(code, out.String(), diag.String())
	}
}

func TestInteractiveStatusNavigation(t *testing.T) {
	f := claimedHost()
	f.Terminal = true
	op := job("operation")
	op.Verify = "Check the service. token=private-fixture"
	op.Effect = "changes"
	op.Check = op.Body
	f.File(jobPath, op.Body, 0, 0755)
	f.File(jobPath+".check", op.Check, 0, 0755)
	f.Script(outpost.Result{}, jobPath+".check")
	f.File(recordPath, "2026-01-01T00:00:00Z 7\n", 0, 0644)
	f.File("/etc/occupied", "", 1000, 0644)
	guard := func(outpost.Facts) (string, error) { return "token=private-fixture\x1b[2J", nil }
	extra := component(op, outpost.RootFile("/etc/occupied", ""), outpost.WaitFor(outpost.RootFile("/etc/wait", ""), guard),
		outpost.Unless(outpost.RootFile("/etc/skip", ""), guard))
	var out, diag bytes.Buffer
	in := bytes.NewBufferString("f\n\no\n1\n\n/demo/WAIT\n1\napply\nr\nq\n")
	args := []string{"status", "-i", "--exit-code"}
	code := cli.RunContext(t.Context(), new("example"), args, f, in, &out, &diag, extra)
	if code != 10 || diag.Len() != 0 || len(f.Mutations()) != 0 {
		t.Fatalf("exit %d: %s, changes %v", code, &diag, f.Mutations())
	}
	for _, want := range []string{"Starbay Outpost  /  example", "root", "1 history only", "1 waiting", "1 skipped", "1 preserved",
		"Operation guide", "changes", "Check the service. token=[redacted]", "demo/root-file:/etc/wait", "Choose a shortcut",
		"Findings", "Operations", "Search results", "Command + Enter", "refresh machine", "\x1b["} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q\n%s", want, &out)
		}
	}
	for _, secret := range []string{"private-fixture", "\x1b[2J", testID, "#!/bin/sh"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("leaked fixture %q", secret)
		}
	}
	probes, configs, claims := 0, 0, 0
	for _, call := range f.Calls {
		switch call.Method {
		case "ObserveScript":
			probes++
		case "ReadFile":
			switch call.Args[0] {
			case paths.Config:
				configs++
			case claimFile:
				claims++
			}
		}
	}
	if probes != 2 || configs != 2 || claims != 2 {
		t.Fatalf("expected one initial inspection and one refresh, got %d probes, %d configs and %d claims", probes, configs, claims)
	}
}

func TestInteractiveStatusPagingAndScope(t *testing.T) {
	var files []outpost.Resource
	for i := 1; i <= 15; i++ {
		files = append(files, outpost.RootFile(fmt.Sprintf("/etc/config-%02d", i), ""))
	}
	for _, color := range []string{"flag", "env", "dumb"} {
		f := systemtest.Workbench()
		f.UID, f.Terminal = 1000, true
		f.Errors["LookupUser dev"] = io.ErrUnexpectedEOF // Unrelated components must stay out.
		args := []string{"status", "demo", "--interactive"}
		switch color {
		case "flag":
			args = append(args, "--no-color")
		case "env":
			f.Env["NO_COLOR"] = ""
		case "dumb":
			f.Env["TERM"] = "dumb"
		}
		var out, diag bytes.Buffer
		in := bytes.NewBufferString("n\n13\n\np\n\n1\na\n/no-match\n")
		code := cli.RunContext(t.Context(), nil, args, f, in, &out, &diag, component(files...))
		if code != 0 || diag.Len() != 0 || strings.ContainsAny(out.String(), "\x1b") || len(f.Mutations()) > 0 {
			t.Fatalf("%s: exit %d, err %s, output %q", color, code, &diag, &out)
		}
		for _, want := range []string{"limited view", "15 pending", "1–12 of 15", "13–15 of 15", "config-13", "No matching resources"} {
			if !strings.Contains(out.String(), want) {
				t.Fatal(want, &out)
			}
		}
	}
}

func TestInteractiveSingleScriptAndFilteredRefresh(t *testing.T) {
	f := systemtest.Workbench()
	f.Terminal = true
	op := job("operation")
	op.Effect = "destructive"
	const long = "/etc/a-very-long-file-name-for-the-first-application-configuration.conf"
	extra := component(op, outpost.RootFile(long, ""))
	for _, tc := range []struct{ scope, keys, detail string }{
		{"demo/job", "r\nq\n", "Operation guide"},
		{"demo", "/PENDING\n2\nr\nq\n", "demo/root-file:" + long},
	} {
		var out, diag bytes.Buffer
		args := []string{"status", tc.scope, "-i", "--no-color", "--exit-code"}
		in := bytes.NewBufferString(tc.keys)
		code := cli.RunContext(t.Context(), nil, args, f, in, &out, &diag, extra)
		text := out.String()
		if code != 10 || diag.Len() != 0 || strings.Count(text, tc.detail) != 2 ||
			!strings.Contains(text, "refresh selection") || strings.Contains(text, "refresh machine") ||
			strings.Contains(text, "number  open") && tc.scope == "demo/job" || len(f.Mutations()) != 0 {
			t.Fatal(code, diag.String(), text)
		}
		if tc.scope == "demo/job" && (!strings.Contains(text, "1 resource ") ||
			strings.Contains(text, "1 resources") || !strings.Contains(text, "destructive")) {
			t.Fatal(text)
		}
		if tc.scope == "demo" && (!strings.Contains(text, "Search results  ·  2") || !strings.Contains(text, "…")) {
			t.Fatal(text)
		}
	}
}

func TestInteractiveRefreshAmbiguousID(t *testing.T) {
	packages := []outpost.Resource{outpost.AptPackages("git"), outpost.AptPackages("jq")}
	files := []outpost.Resource{outpost.RootFile("/etc/token=private-first", ""), outpost.RootFile("/etc/token=private-second", "")}
	for _, tc := range []struct {
		before, after []outpost.Resource
		open, detail  string
	}{
		{packages, packages, "2\n", "missing packages: jq"},
		{packages, packages[:1], "2\n", "missing packages: jq"},
		{packages[1:], packages, "", "missing packages: jq"},
		{packages, packages, "/jq\n1\n", "missing packages: jq"},
		{files, files, "2\n", "Create /etc/token=[redacted]"},
	} {
		f := systemtest.Workbench()
		f.Terminal = true
		f.Package("jq", "")
		rows := tc.before
		extra := func(outpost.Config) outpost.Component { return outpost.Component{Name: "demo", Resources: rows} }
		in := keyInput{io.Discard, func(p []byte) (int, error) {
			rows = tc.after
			return copy(p, tc.open+"r\nq\n"), io.EOF
		}}
		var out, diag bytes.Buffer
		code := cli.RunContext(t.Context(), nil, []string{"status", "demo", "-i", "--no-color"}, f, in, &out, &diag, extra)
		parts := strings.Split(out.String(), "Checking status…")
		if code != 0 || diag.Len() != 0 || len(f.Mutations()) != 0 || strings.Contains(out.String(), "private-") ||
			len(parts) != 3 || !strings.Contains(parts[1], tc.detail) || !strings.Contains(parts[2], "#  State      Resource") {
			t.Errorf("exit %d, diagnostics %q\n%s", code, &diag, &out)
		}
	}
}

func TestInteractiveHeaderFields(t *testing.T) {
	op := job("operation")
	op.Name = "sk-configuration-sync"
	for _, tc := range []struct {
		name, want string
		uid        int
	}{
		{"ssh-backup", "ssh-backup  /  demo/sk-configuration-sync  ·  root", 0},
		{"sk-configuration-sync", "[redacted]  /  demo/sk-configuration-sync  ·  limited view", 1000},
	} {
		f := systemtest.Workbench()
		f.ClaimMachine(tc.name, testID)
		f.UID, f.Terminal = tc.uid, true
		var out, diag bytes.Buffer
		args := []string{"status", "demo/" + op.Name, "-i", "--no-color"}
		code := cli.RunContext(t.Context(), &tc.name, args, f, bytes.NewBufferString("q\n"), &out, &diag, component(op))
		if code != 0 || diag.Len() != 0 || len(f.Mutations()) > 0 || !strings.Contains(out.String(), "Starbay Outpost  /  "+tc.want) {
			t.Fatal(code, diag.String(), &out)
		}
	}
}

func TestInteractiveBackKeepsComponentPage(t *testing.T) {
	var count int
	var extra []func(outpost.Config) outpost.Component
	for i := range 12 {
		name := fmt.Sprintf("e%d", i)
		extra = append(extra, func(outpost.Config) outpost.Component {
			if i >= count {
				return outpost.Component{Name: name}
			}
			return outpost.Component{Name: name, Resources: []outpost.Resource{outpost.RootFile("/etc/"+name, "")}}
		})
	}
	for _, tc := range []struct {
		keys, want string
		remaining  int
	}{
		{"n\n13\nr\n\nq\n", "13–15 of 15", 12},
		{"n\n13\na\nr\n\nq\n", "13–15 of 15", 12},
		{"n\na\nr\n\nq\n", "13–15 of 15", 12},
		{"n\n13\nf\nr\n\nq\n", "  1  account", 9},
	} {
		f := systemtest.Workbench()
		f.Terminal = true
		count = len(extra)
		in := keyInput{io.Discard, func(p []byte) (int, error) {
			count = tc.remaining
			return copy(p, tc.keys), io.EOF
		}}
		var out, diag bytes.Buffer
		code := cli.RunContext(t.Context(), nil, []string{"status", "-i", "--no-color"}, f, in, &out, &diag, extra...)
		parts := strings.Split(out.String(), "Checking status…")
		if code != 0 || diag.Len() > 0 || len(f.Mutations()) != 0 || len(parts) != 3 ||
			!strings.Contains(parts[1], "13–15 of 15") || !strings.Contains(parts[2], tc.want) {
			t.Errorf("%q: exit %d, diagnostics %q\n%s", tc.keys, code, &diag, &out)
		}
	}
}

func TestInteractiveStatusRejectsPipesAndChangesBeforeInspection(t *testing.T) {
	for _, args := range [][]string{
		{"status", "-i"}, {"status", "-i", "--json"}, {"status", "--interactive", "--compact"},
		{"plan", "-i"}, {"apply", "-i", "--yes"}, {"run", "demo/job", "-i"},
	} {
		f := claimedHost()
		var out, diag bytes.Buffer
		in := bytes.NewBufferString("q\n")
		if code := cli.RunContext(t.Context(), new("example"), args, f, in, &out, &diag, component(job("operation"))); code != 2 ||
			out.Len() != 0 || in.Len() != 2 {
			t.Errorf("%v: exit %d, output %q, calls %v", args, code, &out, f.Calls)
		}
		for _, call := range f.Calls {
			if call.Method != "IsTerminal" {
				t.Fatal(args, call)
			}
		}
	}
}

type keyInput struct {
	io.Writer
	read func([]byte) (int, error)
}

func (i keyInput) Read(p []byte) (int, error) { return i.read(p) }

func TestInteractiveStatusRefreshRechecksMachine(t *testing.T) {
	f := claimedHost()
	f.Terminal = true
	var out, diag bytes.Buffer
	in := keyInput{io.Discard, func(p []byte) (int, error) {
		f.ClaimMachine("example", strings.Repeat("2", 32))
		return copy(p, "r\n"), io.EOF
	}}
	code := cli.RunContext(t.Context(), new("example"), []string{"status", "core", "-i"}, f, in, &out, &diag)
	if code != 1 || !strings.Contains(diag.String(), "machine identity mismatch") || strings.Count(out.String(), "Checking status") != 1 || len(f.Mutations()) != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, &out, &diag)
	}
}

func TestInteractiveStatusCancelsAtPrompt(t *testing.T) {
	f := systemtest.Workbench()
	f.Terminal = true
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release := make(chan struct{})
	defer close(release)
	in := keyInput{io.Discard, func([]byte) (int, error) {
		cancel()
		<-release
		return 0, io.EOF
	}}
	var diag bytes.Buffer
	code := cli.RunContext(ctx, nil, []string{"status", "core", "-i"}, f, in, io.Discard, &diag)
	if code != 1 || !strings.Contains(diag.String(), "context canceled") || len(f.Mutations()) > 0 {
		t.Fatal(code, diag.String())
	}
}

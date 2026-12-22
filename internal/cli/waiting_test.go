package cli_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestWaitingResources(t *testing.T) {
	f := testsupport.Workbench()
	const path = "/etc/example.conf"
	const reason = "Supply the prerequisite."
	ready := false
	guard := func(outpost.Facts) (string, error) {
		if ready {
			return "", nil
		}
		return reason, nil
	}
	factory := component(
		outpost.WaitFor(outpost.OwnedFile(path, "data", 0644), guard),
		outpost.Unless(outpost.WaitFor(job("operation"), guard), outpost.NeedsRoot),
		outpost.Unless(outpost.RootFile("/etc/optional", ""), func(outpost.Facts) (string, error) { return "disabled", nil }),
	)
	for _, cmd := range []string{"plan", "status"} {
		rows := inspectJSON(t, testsupport.Workbench(), []string{cmd, "--exit-code"}, 0, true, factory).Resources
		for _, r := range rows[len(rows)-3 : len(rows)-1] {
			if r.State != "waiting" || !r.Waiting || r.Skipped {
				t.Fatal(r)
			}
		}
		for _, compact := range []bool{false, true} {
			args := []string{cmd, "--exit-code"}
			if compact {
				args = append(args, "--compact")
			}
			out, diag := scriptCLI(t, f, factory, 0, args...)
			if diag != "" || !strings.Contains(out, "waiting  demo/file:"+path+"  "+reason) ||
				!strings.Contains(out, "waiting  demo/job  "+reason) || !strings.HasSuffix(out, "2 waiting.\n") ||
				strings.Contains(out, "/etc/optional") == compact {
				t.Fatal(out, diag)
			}
		}
	}
	if len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
	out, _ := scriptCLI(t, f, factory, 0, "apply")
	if strings.Contains(out, "Applying ") || f.Nodes[path] != nil || f.Nodes[jobPath] != nil {
		t.Fatal(out, f.Mutations())
	}
	ready = true
	out, _ = scriptCLI(t, f, factory, 10, "plan", "--exit-code")
	if !strings.Contains(out, "2 pending.") || strings.Contains(out, "waiting") {
		t.Fatal(out)
	}
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	if f.Nodes[path] == nil || f.Nodes[jobPath] == nil || f.Nodes["/etc/optional"] != nil {
		t.Fatal(f.Mutations())
	}
	ready = false
	_, diag := scriptCLI(t, f, factory, 1, "run", "demo/job")
	if !strings.Contains(diag, reason) {
		t.Fatal(diag)
	}
	out, _ = scriptCLI(t, f, factory, 10, "status", "--compact", "--exit-code")
	if !strings.Contains(out, "attention  demo/job  "+reason) || !strings.Contains(out, "exit=1") ||
		!strings.Contains(out, "1 waiting.\n1 need attention.") {
		t.Fatal(out)
	}
}

func TestWaitingErrorAndRecheck(t *testing.T) {
	f := testsupport.Workbench()
	guard := func(outpost.Facts) (string, error) { return "", errors.New("cannot check prerequisite") }
	for _, r := range []outpost.Resource{job("setup"), outpost.OwnedFile("/etc/demo", "ok", 0644)} {
		_, diag := scriptCLI(t, f, component(outpost.WaitFor(r, guard)), 1, "plan")
		if !strings.Contains(diag, "cannot check prerequisite") || len(f.Mutations()) != 0 {
			t.Fatal(diag, f.Mutations())
		}
	}
	const first = "/etc/first"
	const other = "/etc/second"
	waiting := func(f outpost.Facts) (string, error) {
		if _, err := f.Lstat(first); err == nil {
			return "Check first.", nil
		}
		return "", nil
	}
	factory := component(outpost.OwnedFile(first, "one", 0644),
		outpost.WaitFor(outpost.OwnedFile(other, "two", 0644), waiting),
		outpost.WaitFor(job("setup"), waiting))
	out, _ := scriptCLI(t, f, factory, 0, "apply", "--yes", "--compact")
	if !strings.Contains(out, "Applying demo .\n  waiting  demo/file:/etc/second  Check first.\n  waiting  demo/job  Check first.") ||
		f.Nodes[first] == nil || f.Nodes[other] != nil || f.Nodes[jobPath] != nil {
		t.Fatal(out, f.Mutations())
	}
}

func TestWaitingRequiresAnotherPlan(t *testing.T) {
	f := testsupport.Workbench()
	ready := func(f outpost.Facts) (string, error) {
		if _, err := f.Lstat("/etc/ready"); err != nil {
			return "Check readiness.", nil
		}
		return "", nil
	}
	factory := component(outpost.OwnedFile("/etc/ready", "ok", 0644), outpost.WaitFor(job("operation"), ready))
	out, _ := scriptCLI(t, f, factory, 0, "apply", "--yes")
	if !strings.Contains(out, "1 waiting.\n1 pending.") || f.Nodes[jobPath] != nil {
		t.Fatal(out, f.Mutations())
	}
	out, _ = scriptCLI(t, f, factory, 10, "plan", "--exit-code")
	if !strings.Contains(out, "pending  demo/job") {
		t.Fatal(out)
	}
}

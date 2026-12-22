package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/testsupport"
)

func TestFilesOnlyPublication(t *testing.T) {
	const first, last = "/etc/demo-first", "/etc/demo-last"
	for _, who := range []string{"root", "developer"} {
		for _, check := range []int{0, 1, 2} {
			f := testsupport.Workbench()
			job := job("setup")
			job.As = who
			guard := func(outpost.Facts) (string, error) { return "", nil }
			factory := component(outpost.WaitFor(outpost.Unless(outpost.OwnedFile(first, "new", 0644), guard), guard),
				outpost.Unless(job, guard), outpost.OwnedFile(last, "last", 0600))
			f.File(first, "old", 0, 0644)
			f.File(jobPath+".check", "old", 0, 0755)
			f.Script(outpost.Result{Code: check}, jobPath+".check")
			plan := inspectJSON(t, f, []string{"plan", "--exit-code"}, 10, true, factory)
			if !plan.FilesOnlyEligible || !plan.Resources[len(plan.Resources)-2].MayRunSetup {
				t.Fatal("expected reviewed publication")
			}
			want := 0
			if check != 0 {
				want = 1
			}
			out, diag := scriptCLI(t, f, factory, want, "apply", "--files-only", "--yes", "--expect-plan", plan.PlanID)
			if f.Nodes[first].Data != "new" || f.Nodes[jobPath].Data != job.Body || f.Nodes[jobPath+".check"].Data != job.Check ||
				(f.Nodes[last] != nil) != (check == 0) || !strings.Contains(out, "File-only apply blocks setup") ||
				strings.Contains(out, "Next steps") || check == 1 && !strings.Contains(diag, "--files-only blocked") {
				t.Fatal(who, check, out, diag)
			}
			probes := 0
			for _, c := range f.Calls {
				switch c.Method {
				case "Execute", "DevExecute":
					t.Fatal("ran an action", c)
				case "ObserveScript":
					probes++
				}
			}
			if probes != 1 {
				t.Fatal("post-publication probes", probes)
			}
			if check == 1 && inspectJSON(t, f, []string{"plan", "--exit-code"}, 10, true, factory).FilesOnlyEligible {
				t.Fatal("known unmet setup accepted")
			}
			if check == 0 && inspectJSON(t, f, []string{"plan", "--exit-code"}, 0, true, factory).FilesOnlyEligible {
				t.Fatal("converged plan offered an apply")
			}
		}
	}
}

func TestFilesOnlyRefusesBeforePublication(t *testing.T) {
	const first, other = "/etc/demo-first", "/etc/demo-other"
	for name, item := range map[string]outpost.Resource{
		"create only": outpost.RootFile(other, "new"),
		"follow-up":   outpost.OwnedFile(other, "new", 0644, []string{"systemctl", "daemon-reload"}),
		"validation": outpost.ValidatedOwnedFile(other, "new", 0644, outpost.Validation{
			Candidate: first, Command: []string{"/usr/bin/check", first}, Summary: "Validate"}),
		"developer file": outpost.DeveloperFile("dev", "example", "new"),
		"custom wrapper": struct{ outpost.Resource }{outpost.OwnedFile(other, "new", 0644)},
		"setup":          job("setup"),
	} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.Workbench()
			f.File(jobPath+".check", job("setup").Check, 0, 0755)
			f.Script(outpost.Result{Code: 1}, jobPath+".check")
			factory := component(outpost.OwnedFile(first, "new", 0644), item)
			plan := inspectJSON(t, f, []string{"plan", "--exit-code"}, 10, true, factory)
			if plan.FilesOnlyEligible || plan.PlanID == "" {
				t.Fatal("unsafe mixed plan")
			}
			_, diag := scriptCLI(t, f, factory, 1, "apply", "--files-only", "--yes", "--expect-plan", plan.PlanID)
			if !strings.Contains(diag, "--files-only refused demo/") {
				t.Fatal(diag)
			}
			for _, c := range f.Mutations() {
				if c.Method != "MkdirAll" && c.Method != "AcquireLock" {
					t.Fatal("refusal reached", c)
				}
			}
		})
	}
}

func TestFilesOnlyRefusesUnavailableInstalledProbe(t *testing.T) {
	f := testsupport.Workbench()
	factory := component(job("setup"))
	f.File(jobPath+".check", job("setup").Check, 0, 0755)
	f.Errors["ObserveScript"] = system.ErrReadOnly
	plan := inspectJSON(t, f, []string{"plan", "--exit-code"}, 10, true, factory)
	if plan.FilesOnlyEligible || plan.Resources[len(plan.Resources)-1].Check != "unavailable" {
		t.Fatal("unavailable installed probe permitted publication")
	}
	_, diag := scriptCLI(t, f, factory, 1, "apply", "--files-only", "--yes", "--expect-plan", plan.PlanID)
	if f.Nodes[jobPath] != nil || !strings.Contains(diag, "--files-only refused") {
		t.Fatal(diag)
	}
}

func TestFilesOnlyRechecksSetupBeforePublishing(t *testing.T) {
	f := testsupport.Workbench()
	factory := component(job("setup"))
	f.File(jobPath+".check", job("setup").Check, 0, 0755)
	f.File(jobPath, "old", 0, 0755)
	f.Script(outpost.Result{}, jobPath+".check")
	plan := inspectJSON(t, f, []string{"plan", "--exit-code"}, 10, true, factory)
	if !plan.FilesOnlyEligible {
		t.Fatal("expected a healthy check and a pending body")
	}
	probes := 0
	f.OnQuery = func(a []string) (outpost.Result, bool) {
		if len(a) == 1 && a[0] == jobPath+".check" {
			probes++
			if probes == 2 {
				return outpost.Result{Code: 1}, true
			}
		}
		return outpost.Result{}, false
	}
	_, diag := scriptCLI(t, f, factory, 1, "apply", "--files-only", "--yes", "--expect-plan", plan.PlanID)
	if !strings.Contains(diag, "--files-only blocked") || f.Nodes[jobPath].Data != "old" || probes != 2 {
		t.Fatal(diag, probes)
	}
}

func TestFilesOnlyConfirmation(t *testing.T) {
	for _, answer := range []string{"\n", "yes\n"} {
		f := testsupport.Workbench()
		f.Terminal = true
		var out, diag bytes.Buffer
		factory := component(outpost.OwnedFile("/etc/example", "ready", 0644))
		code := cli.RunContext(t.Context(), nil, []string{"apply", "--files-only", "--compact", "--no-color"},
			f, bytes.NewBufferString(answer), &out, &diag, factory)
		approved := answer == "yes\n"
		if !strings.Contains(out.String(), "Apply files only? [y/N]") || (code == 0) != approved ||
			(f.Nodes["/etc/example"] != nil) != approved {
			t.Fatal(answer, code, &out, &diag)
		}
	}
}

func TestFilesOnlyNeedsReviewedInput(t *testing.T) {
	for _, kind := range []string{"operation", "check"} {
		f := testsupport.Workbench()
		factory := component(job(kind))
		_, diag := scriptCLI(t, f, factory, 1, "apply", "--files-only")
		if !strings.Contains(diag, "apply --files-only --yes --expect-plan ID") {
			t.Fatal(diag)
		}
		plan := inspectJSON(t, f, []string{"plan", "--exit-code"}, 10, true, factory)
		if !plan.FilesOnlyEligible {
			t.Fatal("missing eligibility for", kind)
		}
		f.Package("curl", "")
		_, diag = scriptCLI(t, f, factory, 1, "apply", "--files-only", "--yes", "--expect-plan", plan.PlanID)
		if !strings.Contains(diag, "plan changed") {
			t.Fatal(diag)
		}
	}
}

type cancelReview struct {
	*testsupport.Fake
	cancel context.CancelFunc
}

func (s cancelReview) ExecutableSHA256() ([]byte, error) {
	s.cancel()
	return s.Fake.ExecutableSHA256()
}

func TestCancelledReviewCannotOfferFilesOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f := cancelReview{testsupport.Workbench(), cancel}
	var out, diag bytes.Buffer
	code := cli.RunContext(ctx, nil, []string{"plan", "--json"}, f, nil, &out, &diag, component(job("operation")))
	var r reportContract
	if code != 1 || json.Unmarshal(out.Bytes(), &r) != nil || r.Complete || r.PlanID != "" || r.FilesOnlyEligible {
		t.Fatal(code, out.String(), diag.String())
	}
}

package cli_test

import (
	_ "embed"
	"regexp"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/testsupport"
)

var (
	//go:embed testdata/fresh-cloud-init.txt
	freshInit string
	//go:embed testdata/fresh-cloud-plan.txt
	freshPlan string
	//go:embed testdata/fresh-cloud-doctor.txt
	freshDoctor string
	//go:embed testdata/fresh-cloud-apply.txt
	applyAfterPlan string
	//go:embed testdata/fresh-cloud-clean-plan.txt
	cleanPlan string
)

func TestFreshCloudTranscript(t *testing.T) {
	f := testsupport.FreshCloud()

	// Keep the entire log path except for the random run ID.
	logID := regexp.MustCompile(`(?m)^(Command log: /var/lib/outpost/logs/apply-[0-9]{8}T[0-9]{6}Z-)[A-Z2-7]{26}\.log$`)
	for _, step := range []struct {
		args []string
		exit int
		want string
	}{
		{[]string{"init", "--developer", "dev"}, 0, strings.Replace(freshInit, "Review starbay-outpost plan", "Review "+paths.Command+" plan", 1)},
		{[]string{"plan"}, 0, freshPlan},
		{[]string{"plan", "--exit-code"}, 10, freshPlan},
		{[]string{"doctor"}, 0, freshDoctor},
		{[]string{"status"}, 0, freshPlan},
		{[]string{"apply", "--yes"}, 0, freshPlan + applyAfterPlan},
		{[]string{"plan"}, 0, cleanPlan},
		{[]string{"status", "--exit-code"}, 0, cleanPlan},
		{[]string{"apply", "--compact"}, 0, "Nothing to change.\n" +
			"Command log: /var/lib/outpost/logs/apply-20270115T080000Z-<run-id>.log\n"},
	} {
		f.Calls = nil
		code, out, stderr := run(f, step.args...)
		if code != step.exit || stderr != "" {
			t.Fatalf("%v: exit %d, want %d, stderr %q\n%s", step.args, code, step.exit, stderr, out)
		}
		switch step.args[0] {
		case "plan", "doctor", "status":
			if writes := f.Mutations(); len(writes) != 0 {
				t.Fatalf("%v made writes: %v", step.args, writes)
			}
		case "apply":
			if f.Nodes["/var/lib/systemd/linger/dev"] == nil {
				t.Fatal("apply did not enable lingering for dev")
			}
			out = logID.ReplaceAllString(out, "${1}<run-id>.log")
		}
		if out != step.want {
			t.Fatalf("%v: unexpected stdout\n%s", step.args, out)
		}
	}
	// A clean swap plan and the next doctor report must agree.
	m := inspectJSON(t, f, []string{"doctor"}, 0, true).Measurements
	if m["swap_total_kib"] != float64(4194300) || m["swap_free_kib"] != m["swap_total_kib"] {
		t.Fatalf("swap after apply: total %v, free %v", m["swap_total_kib"], m["swap_free_kib"])
	}
}

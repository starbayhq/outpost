package doctor_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestPendingUpdatesOptIn(t *testing.T) {
	f := systemtest.Ubuntu()
	d, err := runDoctor(t, f, "")
	if err != nil || d.ExitCode != 0 {
		t.Fatal(d, err)
	}
	for _, row := range d.Findings {
		if row.Title == "Pending updates" {
			t.Fatal("unexpected default update check")
		}
	}
	f.Kernel = "darwin"
	d, err = doctor.Run(t.Context(), system.NewReadOnly(f), "", false, true)
	if err != nil || d.ExitCode != apperr.Unsupported || len(d.Findings) != 1 || len(f.Mutations()) != 0 {
		t.Fatal(d, err, f.Mutations())
	}
	for _, c := range f.Calls {
		if c.Method == "Query" && (c.Args[0] == "apt" || c.Args[0] == "apt-get") {
			t.Fatal("queried updates by default or on an unsupported host", c)
		}
	}
}

func TestPendingUpdatesFromLocalLists(t *testing.T) {
	const current = "apt/resolute,now 3.1.0 amd64 [installed]\n"
	const pending = "private-marker/resolute-updates,resolute-security 1:2.0+dfsg-2 amd64 [upgradable from: 1:2.0~rc1-1]\n"
	const apt = "apt/resolute-updates 3.1.1 arm64 [upgradable from: 3.1.0]\n"
	for _, tc := range []struct {
		name            string
		r               system.Result
		status, message string
	}{
		{"current", system.Result{Out: current}, "pass", "No pending package updates"},
		{"one", system.Result{Out: current + pending}, "warn", "1 pending"},
		{"including apt", system.Result{Out: apt + pending}, "warn", "2 pending"},
		{"missing", system.Result{}, "unknown", "local APT lists"},
		{"no indexes", system.Result{Out: "apt/now 3.1.0 amd64 [installed,local]\n"}, "unknown", "local APT lists"},
		{"missing apt", system.Result{Out: pending}, "unknown", "local APT lists"},
		{"unexpected package", system.Result{Out: current + "demo/resolute,now 1 all [installed]\n"}, "unknown", "local APT lists"},
		{"duplicate", system.Result{Out: current + pending + pending}, "unknown", "local APT lists"},
		{"partial", system.Result{Out: current + strings.TrimSpace(pending)}, "unknown", "local APT lists"},
		{"unexpected text", system.Result{Out: current + "private-marker\n"}, "unknown", "local APT lists"},
		{"timeout", system.Result{Code: 124, Out: current}, "unknown", "local APT lists"},
		{"error", system.Result{Code: -1, Err: "private-marker"}, "unknown", "local APT lists"},
		{"diagnostic", system.Result{Out: current, Err: "private-marker"}, "unknown", "local APT lists"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.UID = 1000
			f.Script(tc.r, system.AptPending()...)
			d, err := doctor.Run(t.Context(), system.NewReadOnly(f), "", false, true)
			if err != nil || d.ExitCode != 0 || len(d.Findings) != 20 || d.Findings[len(d.Findings)-1].Title != "Pending updates" || len(f.Mutations()) != 0 {
				t.Fatal(d, err, f.Mutations())
			}
			finding(t, d, "Pending updates", tc.status, tc.message)
			finding(t, d, "Security updates", "unknown", "allowed origins")
			if msg := d.Findings[len(d.Findings)-1].Message; strings.Contains(msg, "private-marker") || strings.Contains(msg, "security") {
				t.Fatal("exposed raw details or inferred security coverage", msg)
			}
			var queries int
			for _, c := range f.Calls {
				if c.Method == "Query" && slices.Equal(c.Args, system.AptPending()) {
					queries++
				}
			}
			if queries != 1 {
				t.Fatal("unexpected pending update query count", queries)
			}
		})
	}
}

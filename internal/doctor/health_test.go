package doctor_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestMemoryPressure(t *testing.T) {
	const path = "/proc/pressure/memory"
	const some = "some avg10=15.50 avg60=9.99 avg300=2.00 total=200000000\n"
	const full = "full avg10=1.50 avg60=0.99 avg300=1.00 total=10000000\n"
	for _, tc := range []struct {
		name, data, status, message string
	}{
		{"low", some + full, "pass", "9.99% some, 0.99% full"},
		{"some", strings.Replace(some, "9.99", "10.00", 1) + full, "warn", "Review memory"},
		{"full", some + strings.Replace(full, "0.99", "1.00", 1), "warn", "1.00% full"},
		{"empty", "", "unknown", path},
		{"inaccessible", some + full, "unknown", path},
		{"missing full", some, "unknown", path},
		{"missing some", full, "unknown", path},
		{"duplicate", some + some + full, "unknown", path},
		{"incomplete", some + strings.TrimSpace(full), "unknown", path},
		{"wrong field", strings.Replace(some, "avg10", "avg60", 1) + full, "unknown", path},
		{"invalid", strings.Replace(some, "9.99", "NaN", 1) + full, "unknown", path},
		{"out of range", strings.Replace(some, "2.00", "100.01", 1) + full, "unknown", path},
		{"impossible full", some + strings.Replace(full, "0.99", "10.00", 1), "unknown", path},
		{"bad total", strings.Replace(some, "200000000", "1", 1) + full, "unknown", path},
		{"overflow", some + strings.Replace(full, "10000000", "18446744073709551616", 1), "unknown", path},
		{"extra", some + full + "private-marker\n", "unknown", path},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.File(path, tc.data, 0, 0444)
			if tc.name == "inaccessible" {
				f.Errors["ReadFile "+path] = fs.ErrPermission
			}
			d, err := runDoctor(t, f, "")
			if err != nil || d.ExitCode != 0 {
				t.Fatal(d, err)
			}
			finding(t, d, "Memory pressure", tc.status, tc.message)
			finding(t, d, "Memory", "pass", "1024 MiB")
		})
	}
}

func TestFailedUnits(t *testing.T) {
	for _, tc := range []struct {
		r               system.Result
		status, message string
	}{
		{system.Result{Out: "0\n"}, "pass", "No failed"},
		{system.Result{Out: "12\n"}, "warn", "12 failed. Inspect systemctl --failed"},
		{system.Result{}, "unknown", "systemctl --failed"},
		{system.Result{Out: "1"}, "unknown", "systemctl --failed"},
		{system.Result{Out: "0\n1\n"}, "unknown", "systemctl --failed"},
		{system.Result{Out: "-1\n"}, "unknown", "systemctl --failed"},
		{system.Result{Out: "4294967296\n"}, "unknown", "systemctl --failed"},
		{system.Result{Out: "private-marker.service\n"}, "unknown", "systemctl --failed"},
		{system.Result{Out: "0\n", Err: "private-marker"}, "unknown", "systemctl --failed"},
		{system.Result{Out: "0\n", Code: 124}, "unknown", "systemctl --failed"},
	} {
		f := systemtest.Ubuntu()
		f.UID = 1000
		f.Script(tc.r, system.FailedUnits()...)
		d, err := runDoctor(t, f, "")
		if err != nil || d.ExitCode != 0 {
			t.Fatal(d, err)
		}
		finding(t, d, "Failed units", tc.status, tc.message)
	}
}

func TestFailedUnitsRequiresSystemd(t *testing.T) {
	f := systemtest.Ubuntu()
	f.File(paths.PIDOne, "other\n", 0, 0444)
	d, err := runDoctor(t, f, "")
	if err != nil || d.ExitCode != 1 {
		t.Fatal(d, err)
	}
	finding(t, d, "Failed units", "unknown", "PID 1")
	for _, c := range f.Calls {
		if c.Method == "Query" && slices.Equal(c.Args, system.FailedUnits()) {
			t.Fatal("queried failed units without systemd")
		}
	}
}

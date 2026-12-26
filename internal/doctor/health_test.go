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

func TestBuildFilesystems(t *testing.T) {
	for _, tc := range []struct {
		path          string
		free          uint64
		used          [2]int
		state, detail string
	}{
		{"/home", 1<<30 - 1, [2]int{60, 10}, "warn", "/home 1023 MiB free"},
		{"/home", 1 << 30, [2]int{84, 20}, "pass", "/home 1.0 GiB free"},
		{"/tmp", 256 << 20, [2]int{1, 2}, "pass", "/tmp 256 MiB free"},
		{"/tmp", 256 << 20, [2]int{85, 1}, "warn", "85% space used"},
		{"/tmp", 256 << 20, [2]int{0, 100}, "warn", "100% inodes used"},
	} {
		f := systemtest.Ubuntu()
		f.Free[tc.path], f.Used[tc.path] = tc.free, tc.used
		d, err := runDoctor(t, f, "")
		if err != nil || d.ExitCode != 0 {
			t.Fatal(d, err)
		}
		finding(t, d, "Disk", tc.state, tc.detail)
	}
	f := systemtest.Ubuntu()
	delete(f.Free, "/var")
	delete(f.Free, "/tmp")
	for _, state := range []string{"unknown", "warn", "fail"} {
		d, err := runDoctor(t, f, "")
		if err != nil || len(d.Filesystems) != 2 || (d.ExitCode == 1) != (state == "fail") {
			t.Fatal(d, err)
		}
		finding(t, d, "Disk", state, "Cannot measure /tmp")
		if state == "unknown" {
			f.Free["/home"] = 0
		} else {
			f.Free["/"] = 0
		}
	}
}

func TestMemoryAndSwapAreIndependent(t *testing.T) {
	const available = "MemAvailable:   524288 kB\n"
	const total = "SwapTotal: 4194304 kB\n"
	const free = "SwapFree:    524288 kB\n"
	for _, tc := range []struct{ text, ram, swap, detail string }{
		{total + free + available, "pass", "pass", "512 of 4096 MiB"},
		{available + total + "SwapFree: 4 kB\n", "pass", "pass", "<1 of 4096 MiB"},
		{available + total + "SwapFree: 0 kB\n", "pass", "warn", "No free swap"},
		{available + "SwapTotal: 0 kB\nSwapFree: 0 kB\n", "pass", "warn", "No active swap"},
		{available + total + free + free, "pass", "unknown", "meminfo"},
		{available + total + "SwapFree: 4200000 kB\n", "pass", "unknown", "meminfo"},
		{available + total + "SwapFree: private-marker\n", "pass", "unknown", "meminfo"},
		{available + total + "SwapFree: 1 kB", "pass", "unknown", "meminfo"},
		{available + available + total + free, "unknown", "pass", "512 of 4096 MiB"},
		{"MemAvailable: 0 kB\n", "warn", "unknown", "meminfo"},
	} {
		f := systemtest.Ubuntu()
		f.File(paths.Meminfo, tc.text, 0, 0444)
		d, err := runDoctor(t, f, "")
		if err != nil || d.ExitCode != 0 || (d.MemAvailableKiB == nil) != (tc.ram == "unknown") ||
			(d.SwapFreeKiB == nil) != (tc.swap == "unknown") || (d.SwapTotalKiB == nil) != (tc.swap == "unknown") {
			t.Fatal(d, err)
		}
		finding(t, d, "Memory", tc.ram, "")
		finding(t, d, "Swap", tc.swap, tc.detail)
	}
}

func TestBuildLimits(t *testing.T) {
	const vm = "/proc/vmstat"
	const watches = "/proc/sys/fs/inotify/max_user_watches"
	const instances = "/proc/sys/fs/inotify/max_user_instances"
	const some = "some avg10=0.00 avg60=50.00 avg300=0.00 total=100\n"
	const full = "full avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"
	for _, tc := range []struct{ path, data, title, state, detail string }{
		{vm, "oom_kill 25\npgfault 1\n", "OOM kills", "warn", "25 since boot"},
		{vm, "oom_kill 0\noom_kill 1\n", "OOM kills", "unknown", vm},
		{vm, "oom_kill 18446744073709551616\n", "OOM kills", "unknown", vm},
		{vm, "oom_kill -1\n", "OOM kills", "unknown", vm},
		{watches, "524287\n", "File watches", "warn", "524287 watches"},
		{instances, "127\n", "File watches", "warn", "127 instances"},
		{instances, "128\nprivate-marker\n", "File watches", "unknown", "inotify"},
		{"/proc/pressure/cpu", some + full, "CPU pressure", "warn", "50.00% some"},
		{"/proc/pressure/cpu", strings.Replace(some, "50.00", "49.99", 1) + full, "CPU pressure", "pass", "49.99% some"},
		{"/proc/pressure/io", strings.Replace(some, "50.00", "10.00", 1) + full, "I/O pressure", "warn", "10.00% some"},
		{"/proc/pressure/io", some, "I/O pressure", "unknown", "/proc/pressure/io"},
	} {
		f := systemtest.Ubuntu()
		f.UID = 1000
		f.File(tc.path, tc.data, 0, 0444)
		d, err := runDoctor(t, f, "")
		if err != nil || d.ExitCode != 0 {
			t.Fatal(d, err)
		}
		finding(t, d, tc.title, tc.state, tc.detail)
		finding(t, d, "Memory pressure", "pass", "0.00% some")
	}
}

func TestMemoryPressure(t *testing.T) {
	const path = "/proc/pressure/memory"
	const some = "some avg10=15.50 avg60=9.99 avg300=2.00 total=200000000\n"
	const full = "full avg10=1.50 avg60=0.99 avg300=1.00 total=10000000\n"
	for _, tc := range []struct {
		name, data, status, message string
	}{
		{"low", some + full, "pass", "9.99% some, 0.99% full"},
		{"some", strings.Replace(some, "9.99", "10.00", 1) + full, "warn", "Reduce concurrent"},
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

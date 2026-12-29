package doctor

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

type filesystem struct {
	AvailableBytes    uint64 `json:"available_bytes"`
	UsedPercent       *int   `json:"used_percent,omitempty"`
	InodesUsedPercent *int   `json:"inodes_used_percent,omitempty"`
}

var cpuRecord = regexp.MustCompile(`(?m)^cpu[0-9]+[ \t]+[0-9]`)

// Workload measures local capacity and pressure without service or package queries.
func (m *Measurements) Workload(s system.Facts) []Finding {
	if data, err := s.ReadFile("/proc/stat"); err == nil {
		m.OnlineCPUs = len(cpuRecord.FindAll(data, -1))
	}
	memory, swap := m.memory(s)
	return []Finding{
		m.disk(s), memory, swap, m.oomKills(s), m.pressure(s, "memory", "Memory pressure"),
		m.pressure(s, "cpu", "CPU pressure"), m.pressure(s, "io", "I/O pressure"), m.watches(s),
	}
}

func (m *Measurements) disk(s system.Facts) Finding {
	const title = "Disk"
	const gib = 1 << 30
	m.Filesystems = make(map[string]filesystem)
	var rows []string
	state := pass
	for _, path := range []string{"/", "/var", "/home", "/tmp"} {
		free, used, inodes, err := system.DiskStats(s, path)
		switch {
		case err != nil:
			if state == pass {
				state = unknown
			}
			rows = append(rows, "Cannot measure "+path)
			continue
		case free < gib && (path == "/" || path == "/var"):
			state = fail
		case state != fail && (max(used, inodes) >= 85 || path == "/home" && free < gib):
			state = warn
		}
		stats := filesystem{AvailableBytes: free}
		row := fmt.Sprintf("%s %.1f GiB free", path, float64(free)/gib)
		if free < gib {
			row = fmt.Sprintf("%s %d MiB free", path, free>>20)
		}
		if used >= 0 {
			stats.UsedPercent = &used
		}
		if used >= 85 {
			row += fmt.Sprintf(", %d%% space used", used)
		}
		if inodes >= 0 {
			stats.InodesUsedPercent = &inodes
		}
		if inodes >= 85 {
			row += fmt.Sprintf(", %d%% inodes used", inodes)
		}
		if free < gib && path != "/tmp" {
			row += ", make at least 1 GiB available"
		}
		m.Filesystems[path] = stats
		rows = append(rows, row)
	}
	return Finding{title, state, strings.Join(rows, ". ") + "."}
}

// Read one complete, unambiguous /proc counter. Other fields may vary by kernel.
func counter(data, key, suffix string) *uint64 {
	var value *uint64
	for line := range strings.Lines(data) {
		text, found := strings.CutPrefix(line, key)
		if !found {
			continue
		}
		text, complete := strings.CutSuffix(text, suffix+"\n")
		n, err := strconv.ParseUint(strings.TrimLeft(text, " "), 10, 64)
		if value != nil || !complete || err != nil {
			return nil
		}
		value = &n
	}
	return value
}

func mib(kib uint64) string {
	if kib > 0 && kib < 1024 {
		return "<1"
	}
	return strconv.FormatUint(kib/1024, 10)
}

func (m *Measurements) memory(s system.Facts) (Finding, Finding) {
	ram := Finding{"Memory", unknown, "Cannot determine available memory. Check /proc/meminfo."}
	swap := Finding{"Swap", unknown, "Cannot determine swap space. Check /proc/meminfo."}
	data, err := s.ReadFile(paths.Meminfo)
	if err != nil {
		return ram, swap
	}
	text := string(data)
	m.MemTotalKiB = counter(text, "MemTotal: ", " kB")
	if available := counter(text, "MemAvailable: ", " kB"); available != nil {
		m.MemAvailableKiB = available
		ram.Status, ram.Message = pass, mib(*available)+" MiB available."
		if *available < 512*1024 {
			ram.Status = warn
			ram.Message += " Review memory use before running builds."
		}
	}
	total, free := counter(text, "SwapTotal: ", " kB"), counter(text, "SwapFree: ", " kB")
	if total != nil && free != nil && *free <= *total {
		m.SwapTotalKiB, m.SwapFreeKiB = total, free
		swap.Status, swap.Message = pass, fmt.Sprintf("%s of %s MiB free.", mib(*free), mib(*total))
		if *total == 0 {
			swap.Status, swap.Message = warn, "No active swap. Limit concurrent builds."
		} else if *free == 0 {
			swap.Status = warn
			swap.Message += " No free swap. Limit concurrent builds."
		}
	}
	return ram, swap
}

func (m *Measurements) oomKills(s system.Facts) Finding {
	const title = "OOM kills"
	data, err := s.ReadFile("/proc/vmstat")
	n := counter(string(data), "oom_kill ", "")
	if err != nil || n == nil {
		return Finding{title, unknown, "Cannot count kernel OOM kills. Check /proc/vmstat."}
	}
	m.OOMKills = n
	if *n > 0 {
		return Finding{title, warn, fmt.Sprintf("%d since boot. Compare before and after a job to detect new kills.", *n)}
	}
	return Finding{title, pass, "No kernel OOM kills since boot."}
}

func (m *Measurements) watches(s system.Facts) Finding {
	const title = "File watches"
	watches, err := s.ReadFile("/proc/sys/fs/inotify/max_user_watches")
	instances, err2 := s.ReadFile("/proc/sys/fs/inotify/max_user_instances")
	w, i := counter(string(watches), "", ""), counter(string(instances), "", "")
	if err != nil || err2 != nil || w == nil || i == nil {
		return Finding{title, unknown, "Cannot read inotify limits. Check /proc/sys/fs/inotify."}
	}
	m.InotifyWatches, m.InotifyInstances = w, i
	message := fmt.Sprintf("Inotify allows %d watches and %d instances per user.", *w, *i)
	if *w < 524288 || *i < 128 {
		return Finding{title, warn, message + " Exclude generated directories from large watch jobs."}
	}
	return Finding{title, pass, message}
}

// Linux reports stall percentages over 10, 60 and 300 seconds, then cumulative microseconds.
const psiAverage = `([0-9]{1,3}\.[0-9]{2})`
const psiRow = ` avg10=` + psiAverage + ` avg60=` + psiAverage + ` avg300=` + psiAverage + ` total=([0-9]+)\n`

var pressurePSI = regexp.MustCompile(`^some` + psiRow + `full` + psiRow + `$`)

func (metrics *Measurements) pressure(s system.Facts, resource, title string) Finding {
	path := "/proc/pressure/" + resource
	unavailable := Finding{title, unknown, "Cannot measure stalls. Check " + path + "."}
	data, err := s.ReadFile(path)
	m := pressurePSI.FindStringSubmatch(string(data))
	if err != nil || m == nil {
		return unavailable
	}
	someTotal, errSome := strconv.ParseUint(m[4], 10, 64)
	fullTotal, errFull := strconv.ParseUint(m[8], 10, 64)
	if errSome != nil || errFull != nil || fullTotal > someTotal {
		return unavailable
	}
	var some, full [3]float64
	for i := range some {
		some[i], _ = strconv.ParseFloat(m[i+1], 64)
		full[i], _ = strconv.ParseFloat(m[i+5], 64)
		if some[i] > 100 || full[i] > some[i] {
			return unavailable
		}
	}
	message := fmt.Sprintf("60s stall averages %.2f%% some, %.2f%% full.", some[1], full[1])
	high := some[1] >= 10 || full[1] >= 1
	switch resource {
	case "cpu":
		// System-wide CPU full is undefined.
		metrics.CPUSomeAvg60 = &some[1]
		message, high = fmt.Sprintf("60s stall average %.2f%% some.", some[1]), some[1] >= 50
	case "io":
		metrics.IOSomeAvg60, metrics.IOFullAvg60 = &some[1], &full[1]
	case "memory":
		metrics.MemorySomeAvg60, metrics.MemoryFullAvg60 = &some[1], &full[1]
	}
	if high {
		return Finding{title, warn, message + " Reduce concurrent work and check again."}
	}
	return Finding{title, pass, message}
}

func (m *Measurements) failedUnits(s system.Facts, pidOne string) Finding {
	const title = "Failed units"
	if pidOne != "systemd" {
		return Finding{title, unknown, "Cannot confirm systemd is PID 1."}
	}
	r := s.Query(system.FailedUnits()...)
	value, complete := strings.CutSuffix(r.Out, "\n")
	n, err := strconv.ParseUint(value, 10, 32)
	if r.Code != 0 || r.Err != "" || !complete || err != nil {
		return Finding{title, unknown, "Cannot count failed units. Inspect systemctl --failed."}
	}
	m.FailedUnits = &n
	if n != 0 {
		return Finding{title, warn, fmt.Sprintf("%d failed. Inspect systemctl --failed.", n)}
	}
	return Finding{title, pass, "No failed systemd units."}
}

// RebootRequested reports the host's request, or nil if the indicator cannot be inspected.
func RebootRequested(s system.Facts) *bool {
	_, err := s.Stat(paths.Reboot)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	requested := err == nil
	return &requested
}

func reboot(s system.Facts) Finding {
	const title = "Reboot"
	requested := RebootRequested(s)
	if requested == nil {
		return Finding{title, unknown, "Cannot inspect the reboot indicator."}
	}
	if !*requested {
		return Finding{title, pass, "No reboot request recorded."}
	}
	return Finding{
		title, warn, "The host requests a reboot. Schedule it when work can be interrupted.",
	}
}

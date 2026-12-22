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

func disk(s system.Facts) Finding {
	const title = "Disk"
	const gib = 1 << 30
	var rows []string
	state := pass
	for _, path := range []string{"/", "/var"} {
		free, used, inodes, err := system.DiskStats(s, path)
		switch {
		case err != nil:
			state = unknown
			rows = append(rows, "Cannot measure "+path)
			continue
		case free < gib:
			return Finding{title, fail, "Make at least 1 GiB available on " + path + "."}
		case state == pass && max(used, inodes) >= 85:
			state = warn
		}
		row := fmt.Sprintf("%s %.1f GiB free", path, float64(free)/gib)
		if used >= 0 {
			row += fmt.Sprintf(", %d%% space used", used)
		}
		if inodes >= 0 {
			row += fmt.Sprintf(", %d%% inodes used", inodes)
		}
		rows = append(rows, row)
	}
	return Finding{title, state, strings.Join(rows, ". ") + "."}
}

func memory(s system.Facts) Finding {
	const title = "Memory"
	const unavailable = "Cannot determine available memory. Check /proc/meminfo."
	data, err := s.ReadFile(paths.Meminfo)
	if err != nil {
		return Finding{title, unknown, unavailable}
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "MemAvailable:" || fields[2] != "kB" {
			continue
		}
		n, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			break
		}
		message := fmt.Sprintf("%d MiB available.", n/1024)
		if n < 512*1024 {
			return Finding{title, warn, message + " Review memory use before running builds."}
		}
		return Finding{title, pass, message}
	}
	return Finding{title, unknown, unavailable}
}

// Linux reports stall percentages over 10, 60 and 300 seconds, then cumulative microseconds.
const psiAverage = `([0-9]{1,3}\.[0-9]{2})`
const psiRow = ` avg10=` + psiAverage + ` avg60=` + psiAverage + ` avg300=` + psiAverage + ` total=([0-9]+)\n`

var memoryPSI = regexp.MustCompile(`^some` + psiRow + `full` + psiRow + `$`)

func (metrics *Measurements) memoryPressure(s system.Facts) Finding {
	const title = "Memory pressure"
	unavailable := Finding{title, unknown, "Cannot measure memory stalls. Check /proc/pressure/memory."}
	data, err := s.ReadFile("/proc/pressure/memory")
	m := memoryPSI.FindStringSubmatch(string(data))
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
	metrics.MemorySomeAvg60, metrics.MemoryFullAvg60 = &some[1], &full[1]
	message := fmt.Sprintf("60s stall averages %.2f%% some, %.2f%% full.", some[1], full[1])
	if some[1] >= 10 || full[1] >= 1 {
		return Finding{title, warn, message + " Review memory use and concurrent builds."}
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

func reboot(s system.Facts) Finding {
	const title = "Reboot"
	_, err := s.Stat(paths.Reboot)
	if errors.Is(err, fs.ErrNotExist) {
		return Finding{title, pass, "No reboot request recorded."}
	}
	if err != nil {
		return Finding{title, unknown, "Cannot inspect the reboot indicator."}
	}
	return Finding{
		title, warn, "The host requests a reboot. Schedule it when work can be interrupted.",
	}
}

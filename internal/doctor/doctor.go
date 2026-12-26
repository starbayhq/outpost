// Package doctor checks platform support, access and host health using read-only facts.
// Each finding carries a status and a message for the operator.
package doctor

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/trust"
)

// Diagnosis is the ordered report returned by Run.
type Diagnosis struct {
	Measurements
	// Findings are in display order, with the platform check first.
	Findings []Finding
	// ExitCode is the command result for this report.
	ExitCode int
}

// Measurements distinguishes a measured zero from an unavailable or omitted check.
type Measurements struct {
	Filesystems      map[string]filesystem `json:"filesystems,omitempty"`
	OnlineCPUs       int                   `json:"online_cpus,omitempty"`
	MemTotalKiB      *uint64               `json:"mem_total_kib,omitempty"`
	MemAvailableKiB  *uint64               `json:"mem_available_kib,omitempty"`
	SwapTotalKiB     *uint64               `json:"swap_total_kib,omitempty"`
	SwapFreeKiB      *uint64               `json:"swap_free_kib,omitempty"`
	OOMKills         *uint64               `json:"oom_kills_since_boot,omitempty"`
	InotifyWatches   *uint64               `json:"inotify_max_user_watches,omitempty"`
	InotifyInstances *uint64               `json:"inotify_max_user_instances,omitempty"`
	CPUSomeAvg60     *float64              `json:"cpu_some_avg60,omitempty"`
	IOSomeAvg60      *float64              `json:"io_some_avg60,omitempty"`
	IOFullAvg60      *float64              `json:"io_full_avg60,omitempty"`
	MemorySomeAvg60  *float64              `json:"memory_some_avg60,omitempty"`
	MemoryFullAvg60  *float64              `json:"memory_full_avg60,omitempty"`
	FailedUnits      *uint64               `json:"failed_units,omitempty"`
	PendingUpdates   *int                  `json:"pending_updates,omitempty"`
	UFWEnabled       *bool                 `json:"ufw_enabled,omitempty"`
	IPv4Input        string                `json:"ipv4_input_policy,omitempty"`
	IPv6Input        string                `json:"ipv6_input_policy,omitempty"`
}

// Finding reports the outcome of a single host check.
type Finding struct {
	// Title names the check in the report.
	Title string `json:"title"`
	// Status is pass, warn, fail, unknown or skip.
	Status string `json:"status"`
	// Message describes the result and any suggested operator action.
	Message string `json:"message"`
}

// Run inspects the host and reports any failed checks in the diagnosis.
// An empty config path selects the optional default. An explicit path must be readable.
// checkUpdates adds a count from the local APT lists without refreshing them.
func Run(ctx context.Context, s system.Facts, configPath string, experimental, checkUpdates bool) (Diagnosis, error) {
	host := platform.Inspect(s)
	if err := ctx.Err(); err != nil {
		return Diagnosis{}, err
	}
	if !host.Supported(experimental) {
		finding := Finding{"Platform", fail, platform.UnsupportedHint}
		return Diagnosis{Findings: []Finding{finding}, ExitCode: apperr.Unsupported}, nil
	}
	cfg, configStatus, err := configuration(s, configPath)
	if err != nil {
		return Diagnosis{}, err
	}
	developer, sudo := access(s, cfg)
	var d Diagnosis
	login, firewallStatus, updates := d.packageFindings(s)
	base := Finding{"Platform", pass, platform.Target + " " + host.Arch + "."}
	if host.Arch == platform.ExperimentalArch {
		base.Status = warn
		base.Message += " Experimental support enabled."
	}
	d.Findings = []Finding{
		base, systemd(s, host.PIDOne), configStatus, developer, sudo, login, firewallStatus,
	}
	d.Findings = append(d.Findings, d.Workload(s)...)
	d.Findings = append(d.Findings, d.failedUnits(s, host.PIDOne), packageAudit(s), updates, reboot(s))
	if checkUpdates {
		d.Findings = append(d.Findings, d.pendingUpdates(s))
	}
	for _, f := range d.Findings {
		if f.Status == fail {
			d.ExitCode = apperr.Failure
			break
		}
	}
	return d, ctx.Err()
}

const (
	pass    = "pass"
	warn    = "warn"
	fail    = "fail"
	unknown = "unknown"
	skip    = "skip"
)

func configuration(s system.Facts, configPath string) (config.Config, Finding, error) {
	const title = "Configuration"
	path := cmp.Or(configPath, paths.Config)
	data, err := s.ReadFile(path)
	switch {
	case err != nil && configPath != "":
		message := "Cannot read the file selected with --config."
		if errors.Is(err, fs.ErrNotExist) {
			message = "The file selected with --config does not exist."
		}
		return config.Config{}, Finding{}, apperr.New(apperr.Invalid, message)
	case errors.Is(err, fs.ErrNotExist):
		return config.Config{}, Finding{
			title, skip, "No default configuration. Run " + paths.Command + " init to create one.",
		}, nil
	case err != nil:
		return config.Config{}, Finding{
			title, unknown, "Cannot read the default configuration. Check file access.",
		}, nil
	}
	cfg, err := config.Parse(data)
	if err != nil {
		message := "Invalid configuration. " + strings.ReplaceAll(err.Error(), "\n", " ")
		return config.Config{}, Finding{title, fail, message}, nil
	}
	t, err := trust.Check(s, path)
	if err != nil {
		return cfg, Finding{
			title, unknown, "Configuration is valid. Cannot verify file and parent ownership.",
		}, nil
	}
	if !t.Trusted {
		return cfg, Finding{title, warn,
			"Configuration is valid. Use a root-owned file and parent directories " +
				"without group or world write access."}, nil
	}
	return cfg, Finding{title, pass, "Configuration is valid and trusted."}, nil
}

func systemd(s system.Facts, pidOne string) Finding {
	const title = "Systemd"
	if pidOne == "" {
		return Finding{title, unknown, "Cannot identify PID 1. Host changes require systemd as PID 1."}
	}
	if pidOne != "systemd" {
		return Finding{title, fail, "Systemd is not PID 1. Use a server booted with systemd."}
	}
	r := s.Query("systemctl", "is-system-running")
	state := strings.TrimSpace(r.Out)
	switch state {
	case "running":
		if r.Code == 0 {
			return Finding{title, pass, "Systemd is PID 1 and reports a running system."}
		}
	case "degraded", "initializing", "starting", "maintenance", "stopping", "offline":
		return Finding{title, warn, "Systemd reports " + state + ". Inspect systemctl status."}
	}
	return Finding{title, unknown, "Systemd is PID 1. Inspect systemctl status for manager health."}
}

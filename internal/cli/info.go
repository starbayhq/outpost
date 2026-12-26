package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/version"
)

type hostInfo struct {
	OS           string     `json:"os"`
	Release      string     `json:"release"`
	Architecture string     `json:"architecture"`
	Systemd      bool       `json:"systemd_pid1"`
	Actor        string     `json:"actor"`
	Trusted      bool       `json:"trusted_inputs"`
	Tools        []toolInfo `json:"tools"`
	JobsStatus   string     `json:"jobs_status"`
	Jobs         []jobInfo  `json:"jobs"`
}

type toolInfo struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
}

type jobInfo struct {
	Name  string `json:"name"`
	ID    string `json:"job_id"`
	State string `json:"state"`
}

// Inspect only the Workbench launchers and compiled helper files. No extension
// probes are bound and no per-job command is needed.
func (c composition) info(ctx context.Context, f system.Facts, host platform.Facts, developer string,
	trusted bool, w output.Writer, out io.Writer, report *jsonReport,
) error {
	info := &hostInfo{OS: host.ID, Release: host.Release, Architecture: host.Arch,
		Systemd: host.PIDOne == platform.RequiredInit, Actor: "other", Trusted: trusted, JobsStatus: "not_configured"}
	user, err := f.LookupUser(developer)
	known := err == nil && user.Name == developer && user.UID >= 1000
	if f.Euid() == 0 {
		info.Actor = "root"
	} else if known && f.Euid() == user.UID {
		info.Actor = "developer"
	}

	for _, component := range c.components {
		for _, r := range component.Resources {
			path := resources.AgentHelper(r)
			name, tool := strings.CutPrefix(r.ID(), "workbench/tool:")
			if path != "" {
				name = strings.TrimPrefix(path, "/usr/local/bin/")
			} else if component.Name != "workbench" || !tool {
				continue
			}
			inspection, err := resources.Describe(ctx, r, f)
			item := toolInfo{Name: name, State: "installed", Version: output.Redact(inspection.InstalledVersion)}
			switch {
			case err != nil:
				item.State = "unknown"
			case inspection.Skipped:
				item.State = "skipped"
			case inspection.Waiting:
				item.State = "waiting"
			case inspection.Preserved:
				item.State = "preserved"
			case inspection.Replaces:
				item.State = "drifted"
			case inspection.Pending:
				item.State = "missing"
			}
			info.Tools = append(info.Tools, item)
			if path != system.JobHelper {
				continue
			}
			info.JobsStatus = "unavailable"
			if item.State == "installed" && trusted && known && info.Systemd && ctx.Err() == nil {
				info.Jobs = readJobs(system.DeveloperJobs(f, user))
				if info.Jobs != nil {
					info.JobsStatus = "available"
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var measures doctor.Measurements
	findings := slices.DeleteFunc(measures.Workload(f), func(row doctor.Finding) bool { return row.Status == "pass" })
	if err := ctx.Err(); err != nil {
		return err
	}
	if report != nil {
		report.hostInfo, report.Version = info, version.Version
		report.Measurements, report.Findings = measures, findings
		return nil
	}
	return info.render(w, out, c.extraNames, measures, findings)
}

var jobID = regexp.MustCompile(`^[0-9a-f]{32}$`)
var jobStates = map[string]struct {
	priority int
	role     string
}{
	"starting": {0, "pending"}, "running": {0, "pending"}, "stopping": {0, "pending"},
	"failed": {1, "fail"}, "timeout": {1, "fail"}, "succeeded": {2, "pass"},
}

// The developer controls the user manager. Project a small validated subset,
// never its diagnostics, command lines, log text or arbitrary JSON.
func readJobs(result system.Result) []jobInfo {
	var list struct {
		Schema   int
		Command  string
		Complete bool
		Code     *int `json:"exit_code"`
		Jobs     []jobInfo
	}
	if result.Code != 0 || result.Err != "" || json.Unmarshal([]byte(result.Out), &list) != nil ||
		list.Schema != 1 || list.Command != "list" || !list.Complete || list.Code == nil || *list.Code != 0 {
		return nil
	}
	names, ids := map[string]bool{}, map[string]bool{}
	for _, row := range list.Jobs {
		if !paths.ValidName(row.Name) || output.Redact(row.Name) != row.Name || !jobID.MatchString(row.ID) ||
			jobStates[row.State].role == "" || names[row.Name] || ids[row.ID] {
			return nil
		}
		names[row.Name], ids[row.ID] = true, true
	}
	slices.SortFunc(list.Jobs, func(a, b jobInfo) int {
		return cmp.Or(jobStates[a.State].priority-jobStates[b.State].priority, strings.Compare(a.Name, b.Name))
	})
	return list.Jobs
}

func (h hostInfo) render(w output.Writer, out io.Writer, extras []string, m doctor.Measurements, findings []doctor.Finding) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s  %s  ·  %s\n", w.Label("heading", "Starbay Outpost "+version.Version), platform.Target, h.Architecture, h.Actor)
	line := func(role, label string, fields ...string) {
		fmt.Fprintf(&b, "  %s  ", w.Label(role, fmt.Sprintf("%-12s", label)))
		// A job named "basic" must not mask the ID beside it.
		for i, field := range fields {
			fields[i] = output.Redact(field)
		}
		text := strings.Join(fields, "  ")
		for len(text) > 64 {
			end := strings.LastIndexByte(text[:65], ' ')
			if end < 1 {
				break
			}
			fmt.Fprintf(&b, "%s\n                ", strings.TrimRight(text[:end], " "))
			text = strings.TrimLeft(text[end:], " ")
		}
		fmt.Fprintln(&b, text)
	}
	if !h.Trusted {
		line("warn", "Unverified", "Check the executable and configuration before relying on this report.")
	}
	if !h.Systemd {
		line("warn", "Init", "Cannot confirm systemd as PID 1.")
	}
	if len(extras) > 0 {
		line("label", "Components", strings.Join(extras, "  "))
	}
	groups := map[string][]string{}
	for _, item := range h.Tools {
		groups[item.State] = append(groups[item.State], strings.TrimSpace(item.Name+" "+item.Version))
	}
	for _, state := range []string{"installed", "missing", "drifted", "preserved", "waiting", "skipped", "unknown"} {
		if tools := groups[state]; len(tools) > 0 {
			role := "warn"
			if state == "installed" {
				role = "pass"
			}
			line(role, state, strings.Join(tools, "  "))
		}
	}
	b.WriteByte('\n')
	switch h.JobsStatus {
	case "not_configured":
		line("muted", "Jobs", "No job helper configured.")
	case "unavailable":
		line("warn", "Jobs", "Unavailable. Check the helper and the developer’s user manager.")
	default:
		line("label", "Jobs", fmt.Sprintf("%d active or retained", len(h.Jobs)))
		shown := min(len(h.Jobs), 8)
		for _, job := range h.Jobs[:shown] {
			line(jobStates[job.State].role, job.State, job.Name, job.ID)
		}
		if more := len(h.Jobs) - shown; more > 0 {
			line("muted", "", fmt.Sprintf("%d more jobs. Use %s info --json for the full list.", more, paths.Command))
		}
	}
	fmt.Fprintf(&b, "\n%s\n", w.Label("heading", "Host capacity"))
	if m.OnlineCPUs > 0 {
		line("label", "CPUs", fmt.Sprintf("%d online", m.OnlineCPUs))
	}
	if m.MemAvailableKiB != nil {
		memory := fmt.Sprintf("%d MiB available", *m.MemAvailableKiB>>10)
		if m.MemTotalKiB != nil {
			memory += fmt.Sprintf(" of %d MiB", *m.MemTotalKiB>>10)
		}
		line("label", "Memory", memory)
	}
	if disk, ok := m.Filesystems["/home"]; ok {
		line("label", "Disk", fmt.Sprintf("%.1f GiB free on /home", float64(disk.AvailableBytes)/(1<<30)))
	}
	if m.CPUSomeAvg60 != nil && m.MemorySomeAvg60 != nil && m.IOSomeAvg60 != nil {
		line("label", "Stalls (60s)", fmt.Sprintf("CPU %.1f%%  ·  memory %.1f%%  ·  I/O %.1f%%", *m.CPUSomeAvg60, *m.MemorySomeAvg60, *m.IOSomeAvg60))
	}
	for _, f := range findings {
		line(f.Status, f.Status, f.Title+"  "+f.Message)
	}
	if h.JobsStatus == "available" {
		fmt.Fprintln(&b, w.Label("muted", "  Check outpost-job limits in the work session before starting a build."))
	}
	_, err := io.WriteString(out, b.String())
	return err
}

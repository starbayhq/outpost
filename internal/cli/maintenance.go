package cli

import (
	"fmt"
	"strings"

	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/system"
)

// Work covers observed jobs and agent processes only. A reboot request says
// nothing about whether interrupting them is acceptable.
type maintenanceInfo struct {
	Work            string `json:"work"`
	ActiveJobs      *int   `json:"active_jobs"`
	T3AgentSlice    string `json:"t3_agent_slice"`
	RebootRequested *bool  `json:"reboot_requested"`
}

func (h hostInfo) maintenance(f system.Facts, user system.User, known, t3 bool) maintenanceInfo {
	m := maintenanceInfo{Work: "unknown", T3AgentSlice: "not_configured", RebootRequested: doctor.RebootRequested(f)}
	if t3 {
		m.T3AgentSlice = "unknown"
		if h.Trusted && h.Systemd && known && h.Actor != "other" {
			if actual, err := f.LookupUID(user.UID); err == nil && actual == user {
				m.T3AgentSlice = agentSlice(f, user.UID)
			}
		}
	}
	active := 0
	if h.JobsStatus == "available" {
		for _, job := range h.Jobs {
			switch job.State {
			case "starting", "running", "stopping":
				active++
			}
		}
		m.ActiveJobs = &active
	}
	if active > 0 || m.T3AgentSlice == "populated" {
		m.Work = "busy"
	} else if m.ActiveJobs != nil && m.T3AgentSlice != "unknown" {
		m.Work = "no_activity_observed"
	}
	return m
}

// T3 can run without scopes. A missing cgroup is not an empty one, and
// populated describes processes in the subtree, not the state of any turn.
func agentSlice(f system.Facts, uid int) string {
	path := fmt.Sprintf("/sys/fs/cgroup/user.slice/user-%d.slice/user@%d.service/app.slice/app-t3code.slice/app-t3code-agents.slice/cgroup.events", uid, uid)
	data, err := f.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	state := "unknown"
	for line := range strings.Lines(string(data)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		if key != "populated" {
			continue
		}
		if state != "unknown" || (value != "0" && value != "1") {
			return "unknown"
		}
		state = "empty"
		if value == "1" {
			state = "populated"
		}
	}
	return state
}

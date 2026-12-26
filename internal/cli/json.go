package cli

import (
	"encoding/json"
	"io"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
)

// Only report fields go on the wire. Resource declarations can contain file and script bodies.
type jsonReport struct {
	Schema            int                 `json:"schema"`
	Command           string              `json:"command"`
	Selector          string              `json:"selector,omitempty"`
	ExitCode          int                 `json:"exit_code"`
	Complete          bool                `json:"complete"`
	PlanID            string              `json:"plan_id,omitempty"`
	FilesOnlyEligible bool                `json:"files_only_eligible,omitempty"`
	ExtraComponents   []string            `json:"extra_components"`
	Version           string              `json:"version,omitempty"`
	Findings          []doctor.Finding    `json:"findings,omitzero"`
	Measurements      doctor.Measurements `json:"measurements,omitzero"`
	Summary           *statusSummary      `json:"summary,omitempty"`
	Resources         []resourceRow       `json:"resources,omitzero"`
	Operations        []operation         `json:"operations,omitzero"`
	*versionInfo
	*hostInfo
}

type versionInfo struct {
	ConfigSchemaVersion int               `json:"config_schema_version"`
	StatusSelectors     []string          `json:"status_selectors"`
	Target              map[string]string `json:"target"`
}

type statusSummary struct {
	Total            int `json:"total"`
	Pending          int `json:"pending"`
	CurrentAttention int `json:"current_attention"`
	HistoryOnly      int `json:"history_only"`
	Waiting          int `json:"waiting"`
	Skipped          int `json:"skipped"`
	Preserved        int `json:"preserved"`
	KeyWarnings      int `json:"key_warnings,omitempty"`
}

func summarizeStatus(rows []resourceRow) *statusSummary {
	s := &statusSummary{Total: len(rows)}
	for _, row := range rows {
		switch {
		case row.State == "pending":
			s.Pending++
		case row.HistoryOnly:
			s.HistoryOnly++
		case row.State == "attention":
			s.CurrentAttention++
		}
		if row.Waiting {
			s.Waiting++
		}
		if row.Skipped {
			s.Skipped++
		}
		if row.Preserved {
			s.Preserved++
		}
		if row.KeyWarning != "" {
			s.KeyWarnings++
		}
	}
	return s
}

type resourceRow struct {
	Component          string `json:"component"`
	ID                 string `json:"id"`
	State              string `json:"state"`
	Message            string `json:"message"`
	Waiting            bool   `json:"waiting,omitempty"`
	Skipped            bool   `json:"skipped,omitempty"`
	Preserved          bool   `json:"preserved,omitempty"`
	Replaces           bool   `json:"replaces,omitempty"`
	KeyWarning         string `json:"key_warning,omitempty"`
	InstalledVersion   string `json:"installed_version,omitempty"`
	FirewallConfigured bool   `json:"firewall_configured,omitempty"`
	resources.ScriptStatus
	*resources.PlanDetails
}

func (r *jsonReport) row(component, id, state string, result resources.Inspection) error {
	// Bound scripts have validated IDs and filter their free text before adding evidence.
	if result.ScriptKind == "" {
		id, result.Message = output.Redact(id), output.Redact(result.Message)
	}
	row := resourceRow{
		Component: output.Redact(component), ID: id, State: state,
		Message: result.Message, Skipped: result.Skipped, Waiting: result.Waiting,
		KeyWarning: result.KeyWarning, InstalledVersion: output.Redact(result.InstalledVersion),
		FirewallConfigured: result.FirewallConfigured,
		Preserved:          result.Preserved, Replaces: result.Replaces, ScriptStatus: result.ScriptStatus,
	}
	if r.Command == "plan" && state == "pending" {
		row.PlanDetails = result.PlanDetails()
	}
	r.Resources = append(r.Resources, row)
	return nil
}

func (r *jsonReport) write(out io.Writer, extras []string, code int, err error) error {
	r.ExtraComponents = make([]string, len(extras))
	for i, name := range extras {
		r.ExtraComponents[i] = output.Redact(name)
	}
	r.Complete = err == nil && code != apperr.Unsupported
	if r.Complete && r.Command == "status" {
		r.Summary = summarizeStatus(r.Resources)
	}
	if err != nil {
		code = apperr.Code(err)
	}
	r.ExitCode = code
	return json.NewEncoder(out).Encode(r)
}

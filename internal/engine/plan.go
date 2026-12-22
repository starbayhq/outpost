// Package engine inspects live resources and prints plan and status reports in component order.
// Apply and named operations share a lock and open a command log after authorization.
package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// PendingRow keeps the inspection that selected the resource for apply.
type PendingRow struct {
	resources.Resource
	resources.Inspection
}

// Inspect prints the ordered plan and returns the resources marked pending or needing attention.
// An inspection or output error stops the report at that resource.
func Inspect(
	ctx context.Context, s system.Facts, components []resources.Component, w output.Writer,
) ([]PendingRow, error) {
	var attention, keyWarning bool
	var waiting, history int
	heading := w.Heading
	if w.Compact {
		heading = nil
	}
	pending, err := InspectRows(ctx, s, components, heading, func(_, id, state string, result resources.Inspection) error {
		if state == "error" {
			if result.Message == "" {
				return nil
			}
			return w.Text("  " + id + "  " + result.Message)
		}
		if result.KeyWarning != "" {
			keyWarning, state = true, "warn"
		}
		if w.Compact && state == "present" {
			return nil
		}
		if state == "waiting" {
			waiting++
		}
		attention = attention || state == "attention"
		if w.Compact && result.Brief != "" {
			result.Message = result.Brief
		}
		if result.HistoryOnly {
			history++
			result.Message = "history only  " + result.Message
		}
		if result.ScriptKind != "" {
			return w.ScriptRow(state, id, indent(result.Message))
		}
		return w.Row(state, detail(id, result.Message))
	})
	if err != nil {
		return nil, err
	}
	if waiting > 0 {
		if err := w.Summary("waiting", fmt.Sprintf("%d waiting.", waiting)); err != nil {
			return nil, err
		}
		if len(pending) == 0 {
			return nil, nil
		}
	}
	if len(pending) == 0 {
		if keyWarning {
			return nil, w.Summary("warn", "No managed changes. Test a second SSH login.")
		}
		return nil, w.Summary("pass", "Nothing to change.")
	}
	if history > 0 {
		return pending, w.Summary("attention", fmt.Sprintf("Current findings  %d    History only  %d", len(pending)-history, history))
	}
	if attention {
		return pending, w.Summary("attention", fmt.Sprintf("%d need attention.", len(pending)))
	}
	return pending, w.Summary("pending", fmt.Sprintf("%d pending.", len(pending)))
}

// InspectRows reports each inspection once in component order, including the first
// failure. A nil heading skips component headings.
func InspectRows(
	ctx context.Context, s system.Facts, components []resources.Component, heading func(string) error,
	row func(component, id, state string, result resources.Inspection) error,
) ([]PendingRow, error) {
	var pending []PendingRow
	for _, c := range components {
		if heading != nil && len(c.Resources) > 0 {
			if err := heading(c.Name); err != nil {
				return nil, err
			}
		}
		for _, r := range c.Resources {
			result, err := resources.Describe(ctx, r, s)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			state := "present"
			switch {
			case err != nil:
				state = "error"
			case result.Pending:
				state = "pending"
			case result.Attention:
				state = "attention"
			case result.Waiting:
				state = "waiting"
			}
			if e := row(c.Name, r.ID(), state, result); e != nil {
				return nil, e
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.ID(), err)
			}
			if result.Pending || result.Attention {
				pending = append(pending, PendingRow{r, result})
			}
		}
	}
	return pending, ctx.Err()
}

// Indent continuation lines under the resource ID.
func detail(id, message string) string {
	return strings.TrimRight(id+"  "+indent(message), " ")
}

func indent(message string) string {
	return strings.ReplaceAll(strings.TrimRight(message, "\n"), "\n", "\n           ")
}

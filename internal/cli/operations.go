package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/starbayhq/outpost/internal/output"
)

// Only public declaration fields belong here. A Script also contains executable bytes.
type operation struct {
	ID             string `json:"id"`
	Summary        string `json:"summary"`
	As             string `json:"as"`
	Timeout        string `json:"timeout"`
	Effect         string `json:"effect"`
	Stdin          string `json:"stdin"`
	Output         string `json:"output"`
	Prerequisites  string `json:"prerequisites"`
	Verify         string `json:"verify"`
	HasCheck       bool   `json:"has_check"`
	RequiresRoot   bool   `json:"requires_root"`
	RecordsAttempt bool   `json:"records_attempt"`
}

func (c composition) operations(o options) []operation {
	// compose already validated an exact selector.
	var ids []string
	if o.operand != "" {
		ids = []string{o.operand}
	} else {
		for id, s := range c.scripts {
			if s.Kind == "operation" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
	}
	note := func(v string) string { return output.Redact(cmp.Or(v, "unknown")) }
	ops := make([]operation, len(ids))
	for i, id := range ids {
		s := c.scripts[id]
		ops[i] = operation{
			ID: id, Summary: note(s.Summary), As: s.As, Timeout: s.Timeout.String(),
			HasCheck: s.Check != "", RequiresRoot: true, RecordsAttempt: true,
		}
		if o.json || o.operand != "" {
			op := &ops[i]
			op.Effect, op.Stdin, op.Output = note(s.Effect), note(s.Stdin), note(s.Output)
			op.Prerequisites, op.Verify = note(s.Prerequisites), note(s.Verify)
		}
	}
	return ops
}

// Format the individually filtered notes without re-filtering validated IDs.
func (c composition) operationHelp(o options) string {
	var b strings.Builder
	for _, op := range c.operations(o) {
		if b.Len() == 0 {
			b.WriteString("\n\nCompiled operations")
		}
		fmt.Fprintf(&b, "\n  %s (%s, %s)  %s", op.ID, op.As, op.Timeout, op.Summary)
		if o.operand != "" {
			fmt.Fprintf(&b, "\n    Body effect: %s\n    Stdin: %s\n    Output: %s", op.Effect, op.Stdin, op.Output)
			fmt.Fprintf(&b, "\n    Prerequisites: %s\n    Verify: %s\n    Has check: %t", op.Prerequisites, op.Verify, op.HasCheck)
			b.WriteString("\n    A run requires root and records an attempt, even for a read-only body.")
		}
	}
	return b.String()
}

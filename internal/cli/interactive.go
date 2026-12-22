package cli

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// Only refresh consults the host. Navigation uses the same filtered rows as JSON.
func interactiveStatus(ctx context.Context, s system.System, streams system.Streams, w output.Writer,
	o options, extra []func(config.Config) resources.Component, declared composition,
) (int, error) {
	input := bufio.NewScanner(streams.In)
	title := "Starbay Outpost"
	if o.machine != nil {
		title += "  /  " + o.machine.name
	}
	access := "limited view"
	if s.Euid() == 0 {
		access = "root"
	}
	// Filter the machine separately from the validated selector and privilege.
	title = w.Label("heading", title) + "  /  " + cmp.Or(o.operand, "whole machine") + w.Label("heading", "  ·  "+access)
	var view statusBrowser
	for {
		if err := w.Summary("muted", "  Checking status…"); err != nil {
			return 0, err
		}
		var report jsonReport
		code, err := runConfiguredCommand(ctx, s, streams, w, o, extra, declared, &report)
		if err != nil {
			return 0, err
		}
		view.load(report.Resources, o.scopedStatus())
		header := title + w.Label("muted", s.Now().UTC().Format("  15:04:05 UTC"))
		for {
			if _, err := io.WriteString(streams.Out, view.screen(w, header, declared)); err != nil {
				return 0, err
			}
			// Custom builds catch interrupts during probes and while waiting for input.
			scanned := make(chan bool, 1)
			go func() { scanned <- input.Scan() }()
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case ok := <-scanned:
				if !ok {
					return code, input.Err()
				}
			}
			key := strings.TrimSpace(input.Text())
			if key == "q" || key == "quit" {
				return code, nil
			}
			if key == "r" {
				if err := o.machine.check(system.NewReadOnly(s)); err != nil {
					return 0, err
				}
				break
			}
			view.choose(key)
		}
	}
}

const pageSize = 12

type statusBrowser struct {
	rows, list   []resourceRow // A nil list displays the component index.
	groups       [][]resourceRow
	detail       *resourceRow
	start, index int
	filter, hint string
	scoped       bool
}

// Refresh the original scope. Keep the selected component or resource by name,
// never by its old position in the report.
func (v *statusBrowser) load(rows []resourceRow, scoped bool) {
	old := *v
	*v = statusBrowser{rows: rows, scoped: scoped}
	for rest := rows; len(rest) > 0; {
		n := 1
		for n < len(rest) && rest[n].Component == rest[0].Component {
			n++
		}
		v.groups = append(v.groups, rest[:n])
		rest = rest[n:]
	}
	switch {
	case old.filter != "":
		v.choose(old.filter)
		v.index = min(old.index, (len(v.groups)-1)/pageSize*pageSize)
	case old.rows == nil && scoped:
		v.list = rows
		if len(rows) == 1 {
			v.detail = &rows[0]
		}
	case len(old.list) > 0:
		for i, group := range v.groups {
			if group[0].Component == old.list[0].Component {
				v.list, v.index = group, i/pageSize*pageSize
				break
			}
		}
	}
	v.start = min(old.start, (v.size()-1)/pageSize*pageSize)
	if detail := old.detail; detail != nil && old.uniqueID(detail.ID) && v.uniqueID(detail.ID) {
		for i := range v.list {
			if v.list[i].ID == detail.ID {
				v.detail, v.start = &v.list[i], i/pageSize*pageSize
				break
			}
		}
	}
}

// Declarations and redacted paths can share an ID, even outside the current filter.
func (v *statusBrowser) uniqueID(id string) bool {
	matches := 0
	for i := range v.rows {
		if v.rows[i].ID == id {
			matches++
		}
	}
	return matches == 1
}

func (v *statusBrowser) size() int {
	if v.list == nil {
		return len(v.groups)
	}
	return len(v.list)
}

func (v *statusBrowser) choose(key string) {
	v.hint = ""
	if v.list == nil {
		v.index = v.start
	}
	n, err := strconv.Atoi(key)
	search, searching := strings.CutPrefix(strings.ToLower(key), "/")
	switch {
	case key == "":
		if v.detail == nil && v.list != nil {
			v.list, v.start, v.filter = nil, v.index, ""
		}
		v.detail = nil
	case key == "n" && v.detail == nil && v.start+pageSize < v.size():
		v.start += pageSize
	case key == "p" && v.detail == nil && v.start > 0:
		v.start -= pageSize
	case err == nil && n > v.start && n <= min(v.start+pageSize, v.size()) && v.detail == nil:
		if v.list == nil {
			v.list, v.start = v.groups[n-1], 0
		} else {
			v.detail = &v.list[n-1]
		}
	case key == "a":
		v.list, v.start, v.detail, v.filter = v.rows, 0, nil, key
	case key == "f" || key == "o" || searching && search != "":
		v.list, v.start, v.detail, v.filter = []resourceRow{}, 0, nil, key
		for _, row := range v.rows {
			if key == "o" && row.ScriptKind == "operation" ||
				key == "f" && (row.State != "present" || row.Skipped || row.Preserved || row.KeyWarning != "") ||
				searching && row.matches(search) {
				v.list = append(v.list, row)
			}
		}
		if len(v.list) == 0 {
			v.hint = "No matching resources in this snapshot."
		}
	default:
		v.hint = "Choose a shortcut below."
	}
}

func (r resourceRow) matches(query string) bool {
	return strings.Contains(strings.ToLower(r.ID+" "+r.Message+" "+r.State+" "+r.ScriptKind), query) ||
		r.HistoryOnly && strings.Contains("history only", query) || r.Preserved && strings.Contains("preserved", query) ||
		r.Skipped && strings.Contains("skipped", query) || r.Waiting && strings.Contains("waiting", query) ||
		r.KeyWarning != "" && strings.Contains("ssh key warning", query)
}

func statusCounts(w output.Writer, rows []resourceRow) string {
	s := summarizeStatus(rows)
	var counts []string
	add := func(n int, role, label string) {
		if n > 0 {
			counts = append(counts, w.Label(role, fmt.Sprintf("%d %s", n, label)))
		}
	}
	add(s.Pending, "pending", "pending")
	add(s.CurrentAttention, "attention", "attention")
	add(s.Waiting, "waiting", "waiting")
	add(s.HistoryOnly, "muted", "history only")
	add(s.Skipped, "warn", "skipped")
	add(s.Preserved, "warn", "preserved")
	add(s.KeyWarnings, "warn", "SSH key warning")
	if len(counts) == 0 {
		return w.Label("pass", "present")
	}
	return strings.Join(counts, "  ")
}

func (v statusBrowser) screen(w output.Writer, header string, declared composition) string {
	var b strings.Builder
	count := fmt.Sprintf("%d resources", len(v.rows))
	if len(v.rows) == 1 {
		count = "1 resource"
	}
	fmt.Fprintf(&b, "\n  %s\n  %s    %s\n\n", header, count, statusCounts(w, v.rows))
	if row := v.detail; row != nil {
		fmt.Fprintf(&b, "  %s  %s\n    %s\n", statusCounts(w, []resourceRow{*row}), row.ID,
			strings.ReplaceAll(row.Message, "\n", "\n    "))
		if row.ScriptKind == "operation" {
			op := declared.operations(options{operand: row.ID})[0]
			if op.Effect == "destructive" {
				op.Effect = w.Label("fail", op.Effect)
			}
			fmt.Fprintf(&b, "\n  %s\n    Effect   %s\n    Runs as  %s  ·  timeout %s\n    Input    %s\n    Output   %s\n    Needs    %s\n    Verify   %s\n",
				w.Label("label", "Operation guide  ·  a run requires root and records an attempt"),
				op.Effect, op.As, op.Timeout, op.Stdin, op.Output, op.Prerequisites, op.Verify)
		}
	} else {
		end := min(v.start+pageSize, v.size())
		if v.list == nil {
			b.WriteString(w.Label("muted", "    #  Component           Rows   Status") + "\n")
		} else {
			title := "Search results"
			switch v.filter {
			case "":
				title = v.list[0].Component
			case "o":
				title = "Operations"
			case "f":
				title = "Findings"
			case "a":
				title = "All resources"
			}
			fmt.Fprintf(&b, "  %s  ·  %d\n", w.Label("label", title), v.size())
			b.WriteString(w.Label("muted", "    #  State      Resource") + "\n")
		}
		for i := v.start; i < end; i++ {
			number := w.Label("prompt", fmt.Sprintf("%3d", i+1))
			if v.list == nil {
				group := v.groups[i]
				fmt.Fprintf(&b, "  %s  %-19s %4d   %s\n", number, group[0].Component, len(group), statusCounts(w, group))
				continue
			}
			row := v.list[i]
			state, role := row.State, row.State
			switch {
			case row.HistoryOnly:
				state, role = "history", "muted"
			case row.KeyWarning != "":
				state, role = "SSH key", "warn"
			case row.Skipped && state == "present":
				state, role = "skipped", "warn"
			case row.Preserved && state == "present":
				state, role = "preserved", "warn"
			}
			fmt.Fprintf(&b, "  %s  %s  %s\n", number, w.Label(role, fmt.Sprintf("%-9s", state)), shortID(row.ID))
		}
		if v.size() > pageSize {
			fmt.Fprintf(&b, "  %d–%d of %d", v.start+1, end, v.size())
			if v.start > 0 {
				b.WriteString("    p  previous")
			}
			if end < v.size() {
				b.WriteString("    n  next")
			}
			b.WriteByte('\n')
		}
	}
	if v.hint != "" {
		fmt.Fprintf(&b, "  %s\n", w.Label("warn", v.hint))
	}
	keys := "f  findings    a  all    o  operations    /text  search"
	if v.detail == nil && v.size() > 0 {
		keys = "number  open    " + keys
	}
	refresh := "r  refresh machine"
	if v.scoped {
		refresh = "r  refresh selection"
	}
	if v.list != nil {
		refresh = "Enter  back    " + refresh
	}
	fmt.Fprintf(&b, "\n  %s\n  %s\n  %s ", w.Label("label", keys),
		w.Label("muted", refresh+"    q  quit    ·    read-only"), w.Label("prompt", "Command + Enter ›"))
	return b.String()
}

// Leave the component and filename visible in an 80-column list. Details use the full ID.
func shortID(id string) string {
	if len(id) > 60 {
		if chars := []rune(id); len(chars) > 60 {
			return string(chars[:27]) + "…" + string(chars[len(chars)-32:])
		}
	}
	return id
}

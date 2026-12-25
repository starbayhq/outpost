// Package output renders CLI reports and filters sensitive text in reports and command logs.
// Only the renderer adds terminal escapes, after redaction.
package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/starbayhq/outpost/internal/system"
)

// Writer sends report lines and diagnostics to the streams supplied to New.
type Writer struct {
	out, stderr       io.Writer
	color, errorColor bool
	// Compact omits routine rows. It never changes inspections or child streams.
	Compact bool
	group   string
}

// New checks each destination independently. Redirecting diagnostics must keep them plain.
func New(sys system.Facts, out, stderr io.Writer, noColor bool) Writer {
	w := Writer{out: out, stderr: stderr}
	if !noColor {
		_, disabled := sys.Getenv("NO_COLOR")
		term, _ := sys.Getenv("TERM")
		if !disabled && term != "dumb" {
			w.color, w.errorColor = sys.IsTerminal(out), sys.IsTerminal(stderr)
		}
	}
	return w
}

var colors = map[string]string{
	"muted": "2", "label": "1",
	"heading": "1;35", "prompt": "1;36", "pending": "36", "waiting": "33",
	"attention": "1;33", "warn": "1;33", "unknown": "1;33",
	"fail": "1;31", "pass": "1;32",
}

// Label styles one filtered part of a terminal line.
func (w Writer) Label(role, text string) string { return styled(w.color, role, text) }

func styled(enabled bool, role, text string) string {
	text = strings.TrimRight(Redact(text), "\n")
	code := colors[role]
	if !enabled || code == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// Row highlights just the state, keeping columns aligned and report details plain.
func (w Writer) Row(state, detail string) error {
	return w.row(state, Redact(detail))
}

// ScriptRow prints a validated compiled ID and the script's individually filtered fields.
func (w Writer) ScriptRow(state, id, message string) error {
	return w.row(state, id+"  "+message)
}

func (w Writer) row(state, detail string) error {
	label := styled(w.color, state, fmt.Sprintf("%-7s", state))
	_, err := fmt.Fprintf(w.out, "  %s  %s\n", label, detail)
	return err
}

// Summary highlights a single line according to its report state.
func (w Writer) Summary(state, s string) error {
	_, err := fmt.Fprintln(w.out, styled(w.color, state, s))
	return err
}

func (w Writer) Heading(s string) error { return w.Summary("heading", s) }
func (w Writer) Prompt(s string) error  { return w.Summary("prompt", s) }
func (w Writer) Text(s string) error    { return w.Summary("", s) }

// Applying writes before every change, including successive items in one compact group.
// Setup actions get a separate line before they inherit the output streams.
func (w *Writer) Applying(id string, setup bool) error {
	group, _, _ := strings.Cut(id, "/")
	if w.group != "" && (setup || group != w.group) {
		if err := w.EndProgress(); err != nil {
			return err
		}
	}
	if !w.Compact || setup {
		return w.Text("Applying " + id)
	}
	text := "."
	if w.group == "" {
		w.group = group
		text = "Applying " + Redact(group) + " ."
	}
	_, err := fmt.Fprint(w.out, text)
	return err
}

// EndProgress closes an open compact line, including on apply failure.
func (w *Writer) EndProgress() error {
	if w.group == "" {
		return nil
	}
	w.group = ""
	return w.Text("")
}

// WaitNotice names a program that must finish after cancellation. A compact line can still be open.
func (w *Writer) WaitNotice(program string) {
	fmt.Fprintf(w.stderr, "\nWaiting for %s to finish. Stopping it partway could break the host.\n", Redact(program))
}

// Error writes a redacted diagnostic with one trailing newline.
func (w Writer) Error(s string) error {
	_, err := fmt.Fprintln(w.stderr, styled(w.errorColor, "fail", s))
	return err
}

// CommandLog writes one quoted, redacted record per command.
func CommandLog(dest io.Writer) func([]string) error {
	return func(argv []string) error {
		line := QuoteCommand(argv) + "\n"
		n, err := io.WriteString(dest, line)
		if err == nil && n != len(line) {
			return io.ErrShortWrite
		}
		return err
	}
}

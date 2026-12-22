package cli_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestOperationsCatalog(t *testing.T) {
	dev := outpost.DeveloperOperation("disk", "Report disk usage", 10*time.Second, "#!/bin/sh\nexec /usr/bin/df -h /\n")
	dev.Check = "#!/bin/sh\nexit 0\n"
	dev.Effect, dev.Stdin, dev.Output = "read-only", "none", "Disk usage on stdout."
	dev.Prerequisites, dev.Verify = "Developer account.", "Check the mount point."
	admin := outpost.RootOperation("audit", "Report token=placeholder", time.Minute, dev.Body)
	check := job("check")
	check.Name = "health"
	factory := component(job("setup"), check, dev, outpost.Unless(admin, func(outpost.Facts) (string, error) {
		t.Fatal("discovery evaluated a guard")
		return "", nil
	}))
	f := testsupport.New()
	list, diag := scriptCLI(t, f, factory, 0, "operations")
	if diag != "" || list != "Compiled operations\n  demo/audit (root, 1m0s)  Report token=[redacted]\n  demo/disk (developer, 10s)  Report disk usage\n" {
		t.Fatal(list, diag)
	}
	detail, diag := scriptCLI(t, f, factory, 0, "operations", "demo/disk")
	if diag != "" || strings.Contains(detail, "demo/audit") {
		t.Fatal(detail, diag)
	}
	for _, text := range []string{"Body effect: read-only", "Stdin: none", dev.Output, dev.Prerequisites, dev.Verify,
		"Has check: true", "requires root and records an attempt"} {
		if !strings.Contains(detail, text) {
			t.Fatal(text, detail)
		}
	}

	want := []map[string]any{
		{"id": "demo/audit", "summary": "Report token=[redacted]", "as": "root", "timeout": "1m0s",
			"effect": "unknown", "stdin": "unknown", "output": "unknown", "prerequisites": "unknown",
			"verify": "unknown", "has_check": false, "requires_root": true, "records_attempt": true},
		{"id": "demo/disk", "summary": dev.Summary, "as": "developer", "timeout": "10s",
			"effect": "read-only", "stdin": "none", "output": dev.Output, "prerequisites": dev.Prerequisites,
			"verify": dev.Verify, "has_check": true, "requires_root": true, "records_attempt": true},
	}
	for i, args := range [][]string{{"operations", "--json"}, {"--json", "operations", "demo/disk"}} {
		out, diag := scriptCLI(t, f, factory, 0, args...)
		var report struct{ Operations []map[string]any }
		if diag != "" || json.Unmarshal([]byte(out), &report) != nil || !reflect.DeepEqual(report.Operations, want[i:]) ||
			strings.Contains(out, "#!/") || strings.Contains(out, "placeholder") {
			t.Fatal(args, out, diag)
		}
	}
	for _, args := range [][]string{{"demo/job"}, {"demo/health", "--json"}, {"demo/unknown"}, {"demo/disk", "extra"},
		{"--config", "/missing"}, {"--yes"}, {"--exit-code"}, {"--compact"}} {
		scriptCLI(t, f, factory, 2, append([]string{"operations"}, args...)...)
	}
	if len(f.Calls) != 0 {
		t.Fatal(f.Calls)
	}
}

func TestOperationsStock(t *testing.T) {
	f := testsupport.New()
	var out, diag bytes.Buffer
	for _, args := range [][]string{{"operations"}, {"operations", "--json"}} {
		out.Reset()
		if code := testsupport.Run(args, f, nil, &out, &diag); code != 0 || diag.Len() != 0 {
			t.Fatal(code, out.String(), diag.String())
		}
		if len(args) == 1 {
			if out.String() != "No compiled operations.\n" {
				t.Fatal(out.String())
			}
		} else {
			var report struct{ Operations []any }
			if json.Unmarshal(out.Bytes(), &report) != nil || report.Operations == nil || len(report.Operations) != 0 {
				t.Fatal(out.String())
			}
		}
	}
	if code := testsupport.Run([]string{"operations", "demo/job"}, f, nil, &out, &diag); code != 2 || len(f.Calls) != 0 {
		t.Fatal(code, f.Calls)
	}
}

func TestOperationDeclarationNotes(t *testing.T) {
	for field, change := range map[string]func(*outpost.Script){
		"Effect":        func(s *outpost.Script) { s.Effect = "safe" },
		"Stdin":         func(s *outpost.Script) { s.Stdin = "two\nlines" },
		"Output":        func(s *outpost.Script) { s.Output = "\x1b[0m" },
		"Prerequisites": func(s *outpost.Script) { s.Prerequisites = "  " },
		"Verify":        func(s *outpost.Script) { s.Verify = "tab\there" },
		"operation":     func(s *outpost.Script) { s.Kind, s.Effect = "check", "read-only" },
	} {
		op := job("operation")
		change(&op)
		f := testsupport.New()
		_, diag := scriptCLI(t, f, component(op), 2, "operations")
		if len(f.Calls) != 0 || !strings.Contains(diag, field) {
			t.Fatal(diag, f.Calls)
		}
	}
	f := testsupport.Workbench()
	scriptCLI(t, f, func(c outpost.Config) outpost.Component {
		op := job("operation")
		if c.Developer != "" {
			op.Effect = "destructive"
		}
		return component(op)(c)
	}, 2, "run", "demo/job")
	if len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
}

package config_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/config"
)

const minimal = "schema_version=1\nmachine.developer='dev'"

func TestValidation(t *testing.T) {
	for _, tc := range []struct {
		name, toml string
		problems   []string
	}{
		{"missing schema", "[machine]\ndeveloper='dev'", []string{"schema_version"}},
		{"missing developer", "schema_version=1", []string{"machine.developer"}},
		{"wrong tables", "schema_version=true\nmachine=3\ndevelopment=[]", []string{"development", "machine", "schema_version"}},
		{"all problems", "schema_version=2\n[machine]\ndevelper='dev'\n[development]\ncore=0\nextra=true", []string{"machine.developer", "development.core", "development.extra", "machine.develper", "schema_version"}},
		{"float schema", "schema_version=1.0\n[machine]\ndeveloper='dev'", []string{"schema_version"}},
		{"root", "schema_version=1\n[machine]\ndeveloper='root'", []string{"machine.developer"}},
		{"wrong Codex type", "schema_version=1\nmachine.developer='dev'\nagents.codex=1", []string{"agents.codex"}},
		{"wrong PATH type", "schema_version=1\nmachine.developer='dev'\nshell.path_block='true'", []string{"shell.path_block"}},
		{"wrong vendor types", "schema_version=1\nmachine.developer='dev'\nbaseline.tailscale='yes'\ndocker.rootless=1", []string{"baseline.tailscale", "docker.rootless"}},
		{"bad create", "schema_version=1\n[machine]\ndeveloper='dev'\ncreate_developer='true'", []string{"machine.create_developer"}},
		{"bad core", "schema_version=1\n[machine]\ndeveloper='dev'\n[development]\ncore='false'", []string{"development.core"}},
		{"bad developer type", "schema_version=1\n[machine]\ndeveloper=42", []string{"machine.developer"}},
		{"bad TOML", "[bad", []string{"config"}},
		{"duplicate key", "schema_version=1\nschema_version=1", []string{"config"}},
		{"literal dot", "schema_version=1\n[machine]\ndeveloper='dev'\n'name.extra'=1", []string{`machine."name.extra"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.toml))
			p, ok := errors.AsType[config.Problems](err)
			if !ok {
				t.Fatalf("expected configuration problems, got %v", err)
			}
			var keys []string
			for _, v := range p {
				k, _, _ := strings.Cut(v, ":")
				keys = append(keys, k)
			}
			if !slices.Equal(keys, tc.problems) {
				t.Errorf("got %v, want %v", keys, tc.problems)
			}
		})
	}
}

func TestUnknownPathsAndSuggestions(t *testing.T) {
	for _, tc := range []struct{ name, extra, want string }{
		{"empty table", "\n[network]", "network: unknown key."},
		{"unknown nested table", "\n[backup.storage]", "backup.storage: unknown key."},
		{"removed switch", "\n[development]\ncore=true", "development.core: unknown key."},
		{"Claude switch removed", "\n[agents]\nclaude_code=true", "agents.claude_code: unknown key."},
		{"old feature", "\n[services]\ndocker=true", "services.docker: unknown key."},
		{"array of tables", "\n[[tools]]\nname='x'", "tools: unknown key."},
		{"unknown leaf", "\n[machine.extra]\nname='x'", "machine.extra.name: unknown key."},
		{"literal dots in unknown path", "\n[machine.'extra.name']\n'a.b'=1", `machine."extra.name"."a.b": unknown key.`},
		{"mistyped table", "\n[machin]", "machin: unknown key. Did you mean machine?"},
		{"mistyped table with leaf", "\n[machin]\nname='x'", "machin.name: unknown key. Did you mean machine?"},
		{"mistyped developer", "\nmachine.develper='dev'", "machine.develper: unknown key. Did you mean machine.developer?"},
		{"mistyped creation", "\nmachine.create_devloper=true", "machine.create_devloper: unknown key. Did you mean machine.create_developer?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(minimal + tc.extra))
			if err == nil || err.Error() != tc.want {
				t.Fatal(err)
			}
		})
	}
}

func TestProblemReportIsBounded(t *testing.T) {
	const last = "More problems follow. Fix these first."
	many, table := strings.Builder{}, strings.Repeat("t", 4096)
	for i := range 200 {
		fmt.Fprintf(&many, "\n%s.k%d=1", strings.Repeat("a.", 200)+"b", i)
	}
	short := strings.Builder{}
	for i := range 2000 {
		fmt.Fprintf(&short, "\nk%d=1", i)
	}
	for _, tc := range []struct {
		name, toml string
		lines      int
	}{
		{"nested keys", minimal + many.String(), 10},
		{"short keys", minimal + short.String(), 100},
		{"invalid name comes last", "schema_version=1" + short.String() + "\n[machine]\ndeveloper='root'", 100},
		{"one long path", minimal + "\n" + strings.Repeat(strings.Repeat("a", 99)+".", 200) + "b=1", 1},
	} {
		_, err := config.Parse([]byte(tc.toml))
		if err == nil {
			t.Fatal("accepted unknown keys", tc.name)
		}
		lines := strings.Split(err.Error(), "\n")
		if len(err.Error()) > 16<<10 || len(lines) < tc.lines || lines[len(lines)-1] != last || strings.Count(err.Error(), last) != 1 {
			t.Errorf("%s: %d bytes on %d lines, last %q", tc.name, len(err.Error()), len(lines), lines[len(lines)-1])
		}
	}
	// A full report ends the walk, so more keys must not cost more memory.
	for _, nested := range []bool{true, false} {
		allocated := func(leaves int) float64 {
			keys := make(map[string]any)
			for i := range leaves {
				keys[fmt.Sprintf("k%04d", i)] = int64(1)
			}
			if nested {
				keys = map[string]any{table: keys}
			}
			return testing.AllocsPerRun(5, func() { _, _ = config.Validate(keys) })
		}
		if few, more := allocated(1000), allocated(5000); more > few+50 {
			t.Errorf("nested %t: %v allocations for 1000 keys, %v for 5000", nested, few, more)
		}
	}
}

func TestDeveloperName(t *testing.T) {
	for _, name := range []string{"_", "dev", "_dev-2", strings.Repeat("x", 32)} {
		if err := config.DeveloperName(name); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{"", "root", "9dev", "Deb", "dev/other", "dev\n", "dev;cmd", "-dev", "développeur", strings.Repeat("x", 33)} {
		if err := config.DeveloperName(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestDefaultsAndStarters(t *testing.T) {
	c, err := config.Parse([]byte(minimal))
	if err != nil || c != (config.Config{Developer: "dev"}) {
		t.Fatal(c, err)
	}
	for _, create := range []bool{true, false} {
		text, err := config.Starter("dev", create)
		if err != nil || !strings.Contains(text, "~/.bashrc") || !strings.Contains(text, "Codex") {
			t.Fatal(err, text)
		}
		c, err = config.Parse([]byte(text))
		if err != nil || c != (config.Config{Developer: "dev", CreateDeveloper: create, PathBlock: true, Codex: true, DockerRootless: true, SSH: true, Firewall: true, Tuning: true}) {
			t.Fatal(c, err)
		}
	}
}

func TestErrorsDoNotEchoValues(t *testing.T) {
	for _, s := range []string{"[machine]\ndeveloper='hidden-fixture'\n[bad", "schema_version=1\n[machine]\ndeveloper='hidden-fixture;root'"} {
		_, err := config.Parse([]byte(s))
		if err == nil || strings.Contains(err.Error(), "hidden-fixture") {
			t.Fatal(err)
		}
	}
}

func TestIndependentConfigSwitches(t *testing.T) {
	for _, tc := range []struct {
		key  string
		want config.Config
	}{
		{"machine.create_developer", config.Config{CreateDeveloper: true}},
		{"shell.path_block", config.Config{PathBlock: true}},
		{"agents.codex", config.Config{Codex: true}},
		{"baseline.ssh", config.Config{SSH: true}},
		{"baseline.firewall", config.Config{Firewall: true}},
		{"baseline.tuning", config.Config{Tuning: true}},
		{"baseline.tailscale", config.Config{Tailscale: true}},
		{"docker.rootless", config.Config{DockerRootless: true}},
	} {
		tc.want.Developer = "dev"
		doc := minimal + "\n" + tc.key + "=true"
		if got, err := config.Parse([]byte(doc)); err != nil || got != tc.want {
			t.Errorf("%s: got %+v, want %+v, error %v", tc.key, got, tc.want, err)
		}
	}
}

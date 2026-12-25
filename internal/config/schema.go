package config

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/version"
)

// Problems lists the diagnostics for a configuration in reporting order.
type Problems []string

// Error returns one diagnostic per line.
func (p Problems) Error() string {
	return strings.Join(p, "\n")
}

// Validate checks a decoded TOML document against the supported schema.
// It returns a zero Config and all detected problems if validation fails.
func Validate(values map[string]any) (Config, error) {
	var c Config
	var p Problems
	if _, ok := values["schema_version"]; !ok {
		p.add("schema_version", "required key is missing.")
	}
	m, exists := values["machine"]
	if t, ok := m.(map[string]any); ok || !exists {
		if _, ok := t["developer"]; !ok {
			p.add("machine.developer", "required key is missing.")
		}
	}

	// Field order breaks ties between equally close spelling suggestions.
	fields := []field{
		{name: "schema_version"},
		{name: "machine", children: []field{
			{name: "developer"},
			{name: "create_developer", flag: &c.CreateDeveloper},
		}},
		{name: "shell", children: []field{{name: "path_block", flag: &c.PathBlock}}},
		{name: "agents", children: []field{{name: "codex", flag: &c.Codex}}},
		{name: "baseline", children: []field{
			{name: "ssh", flag: &c.SSH},
			{name: "firewall", flag: &c.Firewall},
			{name: "tuning", flag: &c.Tuning},
			{name: "tailscale", flag: &c.Tailscale},
		}},
		{name: "docker", children: []field{{name: "rootless", flag: &c.DockerRootless}}},
	}
	c.readTable(values, "", fields, &p)
	if len(p) > 0 {
		return Config{}, p
	}
	return c, nil
}

type field struct {
	name     string
	flag     *bool
	children []field
}

var bareKey = regexp.MustCompile("^[A-Za-z0-9_-]+$")

func quoteKey(key string) string {
	if !bareKey.MatchString(key) {
		return strconv.Quote(key)
	}
	return key
}

// problemLimit bounds the report in bytes. Nested unknown keys repeat their full path, so
// a small malformed file could otherwise expand into megabytes.
const problemLimit = 16 << 10
const moreProblems = "More problems follow. Fix these first."

func (p *Problems) add(path, message string) {
	if p.full() {
		return
	}
	size := len(path) + len(": ") + len(message) + len("\n") + len(moreProblems)
	for _, line := range *p {
		size += len(line) + len("\n")
	}
	line := moreProblems
	if size <= problemLimit {
		line = path + ": " + message
	}
	*p = append(*p, line)
}

func (p *Problems) full() bool { return len(*p) > 0 && (*p)[len(*p)-1] == moreProblems }

func (c *Config) readTable(table map[string]any, prefix string, fields []field, p *Problems) {
	for _, k := range slices.Sorted(maps.Keys(table)) {
		if p.full() {
			return
		}
		i := slices.IndexFunc(fields, func(f field) bool { return f.name == k })
		if i < 0 {
			unknown(prefix+quoteKey(k), table[k], suggestion(fields, prefix, k), p)
			continue
		}
		f, path, v := fields[i], prefix+k, table[k]
		switch {
		case f.children != nil:
			if child, ok := v.(map[string]any); ok {
				c.readTable(child, path+".", f.children, p)
			} else {
				p.add(path, "expected a TOML table.")
			}
		case f.flag != nil:
			if b, ok := v.(bool); ok {
				*f.flag = b
			} else {
				p.add(path, "expected a boolean.")
			}
		case path == "schema_version":
			if n, ok := v.(int64); !ok || n != version.ConfigSchemaVersion {
				p.add(path, fmt.Sprintf("expected integer %d.", version.ConfigSchemaVersion))
			}
		case path == "machine.developer":
			name, ok := v.(string)
			if !ok {
				p.add(path, "expected a string.")
			} else if err := DeveloperName(name); err != nil {
				p.add(path, strings.TrimPrefix(err.Error(), path+": "))
			} else {
				c.Developer = name
			}
		}
	}
}

func suggestion(fields []field, prefix, key string) string {
	hint := ""
	best := min(3, (len(key)+1)/2)
	for _, other := range fields {
		if len(key) > len(other.name)+best || len(other.name) > len(key)+best {
			continue
		}
		if distance := editDistance(key, other.name); distance <= best {
			hint = " Did you mean " + prefix + other.name + "?"
			best = distance - 1
		}
	}
	return hint
}

// Report every unknown leaf, or the table's own path when it is empty.
func unknown(path string, value any, hint string, problems *Problems) {
	// Stop once the report is full. A path this long fills it by itself.
	if table, ok := value.(map[string]any); ok && len(table) > 0 && len(path) <= problemLimit {
		for _, key := range slices.Sorted(maps.Keys(table)) {
			if problems.full() {
				return
			}
			unknown(path+"."+quoteKey(key), table[key], hint, problems)
		}
		return
	}
	problems.add(path, "unknown key."+hint)
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 0; i < len(a); i++ {
		prev := row[0]
		row[0] = i + 1
		for j := 0; j < len(b); j++ {
			cost := 0
			if a[i] != b[j] {
				cost = 1
			}
			old := row[j+1]
			row[j+1] = min(old+1, row[j]+1, prev+cost)
			prev = old
		}
	}
	return row[len(b)]
}

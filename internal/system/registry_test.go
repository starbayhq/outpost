package system_test

import (
	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDocumentedComponentRegistryOrder(t *testing.T) {
	data, err := os.ReadFile("../../docs/architecture.md")
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := strings.Cut(string(data), "\n### Component registry\n")
	if !ok {
		t.Fatal("missing registry")
	}
	body, _, _ = strings.Cut(body, "\n#")
	if !strings.Contains(body, "| Component | Source | Manages |") {
		t.Fatal("unexpected registry header")
	}
	cell := regexp.MustCompile("^\\|\\s*`([^`]+)`\\s*\\|")
	var documented, registered []string
	for line := range strings.SplitSeq(body, "\n") {
		if m := cell.FindStringSubmatch(line); m != nil {
			documented = append(documented, m[1])
		}
	}
	for _, c := range components.All(config.Config{Developer: "dev"}) {
		registered = append(registered, c.Name)
	}
	if !slices.Equal(documented, registered) {
		t.Fatal(documented, registered)
	}
}

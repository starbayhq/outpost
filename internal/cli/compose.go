package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

type composition struct {
	components []resources.Component
	inspection []resources.Component // Keep the full catalog and query policy for guards.
	extraNames []string
	scripts    map[string]*resources.Script
}

// ValidateConfig checks a build locally without a host, command policy or script calls.
func ValidateConfig(data []byte, extra []func(config.Config) resources.Component) (config.Config, error) {
	if len(data) > system.InspectionLimit {
		return config.Config{}, system.ErrInspectionLimit
	}
	cfg, err := config.Parse(data)
	if err == nil && len(extra) > 0 {
		ctx := context.Background()
		var declared composition
		declared, err = compose(ctx, config.Config{}, extra, options{}, composition{})
		if err == nil {
			_, err = compose(ctx, cfg, extra, options{}, declared)
		}
	}
	if err != nil {
		return config.Config{}, errors.New(output.Redact(err.Error()))
	}
	return cfg, nil
}

// The first pass builds the catalog. The configured pass checks each script
// against it in declaration order before any calls can be bound.
func compose(
	ctx context.Context, cfg config.Config, extra []func(config.Config) resources.Component,
	o options, declared composition,
) (composition, error) {
	result := composition{
		components: slices.Grow(components.All(cfg), len(extra)),
		extraNames: make([]string, 0, len(extra)),
		scripts:    make(map[string]*resources.Script, len(declared.scripts)),
	}
	componentIndex := func(name string) int {
		return slices.IndexFunc(result.components, func(c resources.Component) bool {
			return c.Name == name
		})
	}
	var newDeveloper string
	if cfg.CreateDeveloper {
		newDeveloper = cfg.Developer
	}
	for index, factory := range extra {
		if factory == nil {
			return composition{}, usage(fmt.Sprintf("Missing component factory at position %d.", index+1))
		}
		c := factory(cfg)
		if declared.scripts != nil && c.Name != declared.extraNames[index] {
			return composition{}, usage("Component name differs from its compile-time declaration: " + declared.extraNames[index])
		}
		if c.Name == "" || componentIndex(c.Name) >= 0 {
			return composition{}, usage("Invalid or duplicate extension name: " + c.Name)
		}
		// A displayed component must round-trip as one literal status operand,
		// never as a flag, a script ID or a different redacted name.
		if !utf8.ValidString(c.Name) || strings.TrimSpace(c.Name) != c.Name ||
			strings.HasPrefix(c.Name, "-") || strings.ContainsAny(c.Name, "/*?[]") ||
			strings.ContainsFunc(c.Name, func(r rune) bool { return !unicode.IsPrint(r) }) || output.Redact(c.Name) != c.Name {
			return composition{}, usage("Invalid extension name. Use a printable name without surrounding spaces, " +
				"options, paths, patterns or sensitive text.")
		}
		for _, required := range c.Requires {
			if componentIndex(required) < 0 {
				return composition{}, usage(fmt.Sprintf("Component %q requires %q to be listed before it.", c.Name, required))
			}
		}
		declarations := c.Resources
		c.Resources = make([]resources.Resource, len(declarations))
		ids := make(map[string]bool, len(c.Resources))
		for i, r := range declarations {
			script, err := resources.BindScript(r, c.Name, ctx, o.command, newDeveloper, declared.scripts)
			if err != nil {
				return composition{}, usage(err.Error())
			}
			if script != nil {
				c.Resources[i] = script
			} else {
				c.Resources[i] = resources.WithID(r, c.Name+"/"+r.ID())
			}
			id := c.Resources[i].ID()
			if ids[id] && (script != nil || result.scripts[id] != nil) {
				return composition{}, usage("Duplicate script ID: " + id)
			}
			if script != nil {
				result.scripts[id] = script
			}
			ids[id] = true
		}
		result.components = append(result.components, c)
		result.extraNames = append(result.extraNames, c.Name)
	}
	if (o.command == "run" || o.command == "operations") && o.operand != "" {
		if op := result.scripts[o.operand]; op == nil || op.Kind != "operation" {
			return composition{}, usage("Unknown operation: " + o.operand)
		}
	}
	if len(result.scripts) < len(declared.scripts) {
		for _, id := range slices.Sorted(maps.Keys(declared.scripts)) {
			if result.scripts[id] == nil {
				return composition{}, usage("Script missing from configured catalog: " + id)
			}
		}
	}
	result.inspection = result.components
	if o.scopedStatus() {
		name, _, script := strings.Cut(o.operand, "/")
		if script {
			s := result.scripts[o.operand]
			if s == nil {
				return composition{}, usage("Unknown script. Use an exact COMPONENT/NAME from status.")
			}
			result.inspection = []resources.Component{{Name: name, Resources: []resources.Resource{s}}}
		} else {
			i := componentIndex(name)
			if i < 0 {
				return composition{}, usage("Unknown component. Use an exact component name from status.")
			}
			result.inspection = result.components[i : i+1]
		}
	}
	if err := resources.CheckDestinations(result.components, paths.Config); err != nil {
		return composition{}, usage(err.Error())
	}
	// Optional components can be empty until the configured pass.
	if o.scopedStatus() && declared.scripts != nil && len(result.inspection[0].Resources) == 0 {
		return composition{}, usage("The selected component has no configured resources.")
	}
	return result, nil
}

func (c composition) bindScripts(
	s system.System, developer string, streams *system.Streams, o options, trusted bool,
) error {
	binder, ok := s.(system.ScriptBinder)
	if len(c.scripts) > 0 && !ok {
		return system.ErrUnsupported
	}
	for id, script := range c.scripts {
		component, _, _ := strings.Cut(id, "/")
		allowProbe := trusted && o.command != "run" && (o.operand == "" || id == o.operand || component == o.operand)
		allowAction := (o.command == "apply" && !o.filesOnly && script.Kind == "setup") ||
			(o.command == "run" && id == o.operand)
		script.BindCalls(binder, developer, streams, allowAction, allowProbe)
	}
	return nil
}

func setCommandPolicy(cs []resources.Component) {
	var root, dev commandVectors
	for _, c := range cs {
		for _, r := range c.Resources {
			asRoot, asDev := resources.Vectors(r)
			root.add(asRoot)
			dev.add(asDev)
		}
	}
	query := func(argv []string) bool {
		return slices.ContainsFunc(cs, func(c resources.Component) bool {
			return c.Query != nil && c.Query(argv)
		})
	}
	execute := func(argv []string) bool {
		return root.contains(argv) || slices.ContainsFunc(cs, func(c resources.Component) bool {
			return c.Execute != nil && c.Execute(argv)
		})
	}
	system.SetCommands(query, execute, dev.contains)
}

// Copy each argv so the policy uses the declared arguments throughout the invocation.
type commandVectors [][]string

func (v *commandVectors) add(vectors [][]string) {
	for _, argv := range vectors {
		*v = append(*v, slices.Clone(argv))
	}
}

func (v commandVectors) contains(argv []string) bool {
	return slices.ContainsFunc(v, func(declared []string) bool {
		return slices.Equal(argv, declared)
	})
}

package components

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// PinnedTool declares an extension tool with a component-local ID and architecture-specific assets.
func PinnedTool(tool system.Tool) resources.Resource {
	return resources.WithID(pinnedTool{tool}, "tool:"+tool.Name)
}

const toolRoot = "/opt/outpost"

type pinnedTool struct{ system.Tool }

// WorkbenchTool returns the compiled pin for one enabled stock tool.
func WorkbenchTool(cfg config.Config, name string) (system.Tool, bool) {
	for _, r := range workbench(cfg).Resources {
		if t, ok := r.(pinnedTool); ok && t.Name == name {
			return t.Tool, true
		}
	}
	return system.Tool{}, false
}

// WorkbenchUpgrade limits the plan to the selected release. Ordinary apply stays create-only.
func WorkbenchUpgrade(t system.Tool) resources.Component {
	return resources.Component{Name: "workbench", Resources: []resources.Resource{
		&upgrade{tool: pinnedTool{t}},
	}}
}

type upgrade struct {
	tool pinnedTool
	plan system.ToolUpgrade
}

func (r *upgrade) ID() string { return r.tool.ID() }

func (r *upgrade) Inspect(f system.Facts) (bool, string, error) {
	if r.plan.From == "" {
		u, err := system.InspectUpgrade(f, r.tool.Tool)
		if err != nil {
			return false, "", err
		}
		if u.From == u.To {
			return false, u.Launcher + " already points to " + u.To, nil
		}
		r.plan = u
	} else if err := r.plan.Recheck(f); err != nil {
		return false, "", err
	}
	u := r.plan
	return true, fmt.Sprintf("Switch %s from %s to %s. Keep the previous release.\n%s\nSHA-256 %s",
		u.Launcher, u.From, u.To, u.URL, u.SHA256) + r.tool.downloadNotice(), nil
}

func (r pinnedTool) downloadNotice() string {
	if r.Name == "rex" {
		return "\nDownloading Rex indicates acceptance of https://www.superlogical.com/terms."
	}
	return ""
}

func (r *upgrade) Apply(ctx context.Context, s system.System) error {
	host, ok := s.(interface {
		UpgradeTool(context.Context, system.ToolUpgrade) error
	})
	if !ok {
		return system.ErrUnsupported
	}
	if err := host.UpgradeTool(ctx, r.plan); err != nil {
		return err
	}
	r.plan = system.ToolUpgrade{}
	return nil
}

// ID identifies a stock tool in the workbench plan.
func (r pinnedTool) ID() string { return "workbench/tool:" + r.Name }

func (r pinnedTool) FilePaths() []string {
	var paths []string
	for _, asset := range []system.Asset{r.AMD64, r.ARM64} {
		for name := range asset.Launchers {
			paths = append(paths, filepath.Join("/usr/local/bin", name))
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

// Inspect recognizes managed launchers, preserves foreign launchers and reports partial installs.
func (r pinnedTool) Inspect(f system.Facts) (bool, string, error) {
	item, err := r.InspectDetails(f)
	return item.Pending, item.Message, err
}

// InspectDetails reports a managed version only when one launcher identifies it.
func (r pinnedTool) InspectDetails(f system.Facts) (resources.Inspection, error) {
	architecture, ok := system.Architecture(f)
	if !ok {
		return resources.Inspection{}, errors.New("cannot determine target architecture")
	}
	asset, ok := system.ToolAsset(r.Tool, architecture)
	if !ok {
		return resources.Inspection{}, errors.New("unsupported target architecture for workbench")
	}
	launchers := slices.Sorted(maps.Keys(asset.Launchers))
	if len(launchers) == 0 {
		return resources.Inspection{}, fmt.Errorf("tool %s has no launchers for %s", r.Name, architecture)
	}

	dir := filepath.Join(toolRoot, r.Name+"-"+r.Version)
	var foreign, installed int
	var version string
	for i, name := range launchers {
		launchers[i] = filepath.Join("/usr/local/bin", name)
		target, err := r.managedLauncherTarget(f, launchers[i], asset.Launchers[name])
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return resources.Inspection{}, err
		case target == "":
			foreign++
		default:
			installed++
			if len(launchers) == 1 {
				version = system.LauncherVersion(r.Tool, asset.Launchers[name], target)
			}
			launchers[i] += " points to " + target
		}
	}

	if foreign == len(launchers) {
		return resources.Inspection{Preserved: true, Message: strings.Join(launchers, ", ") + " is present, not installed by Outpost."}, nil
	}
	if installed == len(launchers) {
		return resources.Inspection{InstalledVersion: version, Message: strings.Join(launchers, ", ") + "."}, nil
	}
	info, err := f.Lstat(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return resources.Inspection{}, fmt.Errorf("cannot inspect managed installation at %s", dir)
	}
	if foreign > 0 || installed > 0 {
		return resources.Inspection{}, fmt.Errorf("partial launcher layout for %s", dir)
	}
	if err == nil {
		if info.Mode.IsDir() {
			return resources.Inspection{}, fmt.Errorf("incomplete or unsafe managed installation at %s. "+
				"Remove that directory and run apply again.", dir)
		}
		return resources.Inspection{}, fmt.Errorf("unexpected entry at managed installation path %s", dir)
	}
	if err := system.CheckTool(f, r.Tool, asset); err != nil {
		return resources.Inspection{}, err
	}
	return resources.Inspection{Pending: true, Message: fmt.Sprintf("Install %s %s (%s) in %s and link %s.\n%s\nSHA-256 %s",
		r.Name, r.Version, architecture, dir, strings.Join(launchers, ", "), asset.URL, asset.SHA256) + r.downloadNotice()}, nil
}

// Apply installs the selected asset only if its launchers and directory are still absent.
func (r pinnedTool) Apply(ctx context.Context, s system.System) error {
	missing, _, err := r.Inspect(s)
	if err != nil || !missing {
		return err
	}
	return s.InstallTool(ctx, r.Tool)
}

// managedLauncherTarget returns the verified target of a managed launcher, an empty target
// for a foreign entry, or fs.ErrNotExist for an absent launcher.
func (r pinnedTool) managedLauncherTarget(f system.Facts, launcher, member string) (string, error) {
	info, err := f.Lstat(launcher)
	if errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("cannot inspect %s", launcher)
	}
	if info.Mode&fs.ModeSymlink == 0 {
		return "", nil
	}
	target, err := f.Readlink(launcher)
	if err != nil {
		return "", fmt.Errorf("cannot read launcher %s", launcher)
	}
	raw := target
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(launcher), target)
	}
	target = filepath.Clean(target)
	if target != toolRoot && !strings.HasPrefix(target, toolRoot+"/") {
		return "", nil
	}
	if raw != target || info.UID != 0 || info.GID != 0 || info.Links != 1 ||
		system.TrustedSearchPath(f, filepath.Dir(launcher), false) != nil ||
		system.LauncherVersion(r.Tool, member, target) == "" || !system.ManagedExecutable(f, target) {
		return "", fmt.Errorf("incomplete or unsafe managed launcher %s pointing to %s",
			launcher, target)
	}
	return target, nil
}

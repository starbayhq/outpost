package components

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

var dockerAptSource = resources.RootFile{
	Path:    distro.AptSources + "outpost-docker.sources",
	Content: distro.DockerSource(),
}

var dockerUnits = []string{"docker.service", "docker.socket", "containerd.service"}

// docker masks the system units before installing packages for the developer's rootless daemon.
func docker(cfg config.Config) resources.Component {
	c := resources.Component{Name: "docker"}
	if !cfg.DockerRootless {
		return c
	}
	for _, unit := range dockerUnits {
		mask := resources.Symlink{Path: "/etc/systemd/system/" + unit, Target: "/dev/null"}
		c.Resources = append(c.Resources, resources.WithID(mask, "docker/mask:"+unit))
	}
	modules := resources.RootFile{
		Path:    "/etc/modules-load.d/outpost-docker.conf",
		Content: "nf_tables\n",
		Then:    [][]string{{"/usr/sbin/modprobe", "nf_tables"}},
	}
	packages := resources.Packages{Names: distro.DockerPackages(), BeforeInstall: requireDockerMasks}
	linger := resources.RootFile{Path: "/var/lib/systemd/linger/" + cfg.Developer}
	c.Resources = append(c.Resources,
		resources.WithID(modules, "docker/modules"),
		resources.WithID(dockerAptSource, "docker/apt-source"),
		resources.WithID(packages, "docker/apt-packages"),
		resources.WithID(linger, "docker/linger:"+cfg.Developer),
	)
	for i, r := range c.Resources {
		c.Resources[i] = resources.Unless(r, DockerConflict)
	}
	return c
}

// Missing masks are normal during planning, but unsafe at package installation.
func requireDockerMasks(f system.Facts) error {
	for _, unit := range dockerUnits {
		if target, err := f.Readlink("/etc/systemd/system/" + unit); err != nil || target != "/dev/null" {
			return fmt.Errorf("cannot confirm the mask for %s. Run plan again.", unit)
		}
	}
	return nil
}

// DockerConflict detects foreign unit paths. Before all masks exist it also looks for
// another Docker installation or apt source.
func DockerConflict(f system.Facts) (string, error) {
	const reason = "This host has its own Docker. Leaving Docker alone."
	masked := 0
	for _, unit := range dockerUnits {
		target, err := f.Readlink("/etc/systemd/system/" + unit)
		switch {
		case target == "/dev/null":
			masked++
		case !errors.Is(err, fs.ErrNotExist):
			return reason, nil
		}
	}
	if masked < len(dockerUnits) && exists(f,
		"/usr/bin/docker", "/usr/bin/containerd",
		distro.AptSources+"docker.list", distro.AptSources+"docker.sources",
	) {
		return reason, nil
	}
	_, skip, err := dockerAptSource.SkipIfOccupied(f)
	return skip, err
}

// exists reports whether any path is present. An unreadable path counts as present.
func exists(f system.Facts, paths ...string) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		_, err := f.Lstat(path)
		return !errors.Is(err, fs.ErrNotExist)
	})
}

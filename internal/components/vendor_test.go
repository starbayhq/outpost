package components_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

var (
	dockerIDs = []string{"docker/mask:docker.service", "docker/mask:docker.socket", "docker/mask:containerd.service",
		"docker/modules", "docker/apt-source", "docker/apt-packages", "docker/linger:dev"}
	tailscaleIDs = []string{"baseline/tailscale-source", "baseline/tailscale-updates", "baseline/apt-packages:tailscale"}
	modprobe     = []string{"/usr/sbin/modprobe", "nf_tables"}
)

// vendor returns the baseline and docker components.
func vendor(tailscale, docker bool) []resources.Component {
	return components.All(config.Config{Developer: "dev", Tailscale: tailscale, DockerRootless: docker})[3:]
}

func inspect(t *testing.T, f *systemtest.Fake, cs []resources.Component) (ids []string, report string) {
	t.Helper()
	var out bytes.Buffer
	pending, err := engine.Inspect(t.Context(), system.NewReadOnly(f), cs, output.New(f, &out, &out, true))
	if err != nil {
		t.Fatal(err, out.String())
	}
	for _, r := range pending {
		ids = append(ids, r.ID())
	}
	return ids, out.String()
}

func apply(t *testing.T, f *systemtest.Fake, cs []resources.Component) (changes []systemtest.Call) {
	t.Helper()
	f.Calls = nil
	var out bytes.Buffer
	if err := engine.Apply(t.Context(), f, cs, output.New(f, &out, &out, true), func([]engine.PendingRow) error { return nil }); err != nil {
		t.Fatal(err, out.String())
	}
	for _, c := range f.Mutations() {
		if slices.Contains([]string{"Execute", "WriteFileAtomic", "SymlinkAtomic"}, c.Method) {
			changes = append(changes, c)
		}
	}
	return changes
}

func TestVendorFreshHostConverges(t *testing.T) {
	f := systemtest.Workbench()
	f.VendorHost()
	cs := vendor(true, true)
	if ids, _ := inspect(t, f, cs); !slices.Equal(ids, slices.Concat(tailscaleIDs, dockerIDs)) {
		t.Fatal(ids)
	}
	changes := apply(t, f, cs)
	step := func(method, arg string) int {
		return slices.IndexFunc(changes, func(c systemtest.Call) bool { return c.Method == method && slices.Contains(c.Args, arg) })
	}
	install := step("Execute", "docker-ce")
	if mask := step("SymlinkAtomic", "/etc/systemd/system/containerd.service"); mask < 0 || install < mask ||
		step("Execute", modprobe[0]) < 0 || step("WriteFileAtomic", "/var/lib/systemd/linger/dev") < install {
		t.Fatal("masks must precede the Docker packages", changes)
	}
	for _, c := range changes {
		if c.Method == "Execute" && !strings.HasPrefix(c.Args[0], "apt-get") && !slices.Equal(c.Args, modprobe) {
			t.Fatal("unexpected command", c)
		}
	}
	if ids, report := inspect(t, f, cs); len(ids) != 0 || !strings.Contains(report, "Nothing to change.") {
		t.Fatal(ids, report)
	}
	if len(apply(t, f, cs)) != 0 {
		t.Fatal("a repeat apply must change nothing")
	}
}

func TestDockerRequiresMasksThroughInstallation(t *testing.T) {
	for _, stage := range []string{modprobe[0], "apt-get"} {
		for _, unit := range []string{"docker.service", "docker.socket", "containerd.service"} {
			t.Run(stage+"/"+unit, func(t *testing.T) {
				f := systemtest.Workbench()
				f.VendorHost()
				execute := f.OnExecute
				f.OnExecute = func(a []string) (system.Result, error) {
					if a[0] == stage {
						delete(f.Nodes, "/etc/systemd/system/"+unit)
					}
					return execute(a)
				}
				var out bytes.Buffer
				err := engine.Apply(t.Context(), f, vendor(false, true), output.New(f, &out, &out, true),
					func([]engine.PendingRow) error { return nil })
				for _, c := range f.Mutations() {
					if c.Method == "Execute" && slices.Contains(c.Args, "docker-ce") {
						t.Fatalf("requested packages with a missing mask: %v", c)
					}
				}
				if err == nil || !strings.Contains(err.Error(), unit) {
					t.Fatal(err, out.String())
				}
			})
		}
	}
}

func TestForeignSetupsAreLeftAlone(t *testing.T) {
	for _, tc := range []struct {
		name, product string
		prepare       func(*systemtest.Fake)
	}{
		{"unit file", "Docker", func(f *systemtest.Fake) { f.File("/etc/systemd/system/docker.service", "[Unit]\n", 0, 0644) }},
		{"other link", "Docker", func(f *systemtest.Fake) {
			f.Link("/etc/systemd/system/docker.socket", "/lib/systemd/system/docker.socket")
		}},
		{"docker CLI only", "Docker", func(f *systemtest.Fake) { f.File("/usr/bin/docker", "", 0, 0755) }},
		{"docker CLI, one mask", "Docker", func(f *systemtest.Fake) {
			f.Link("/etc/systemd/system/docker.service", "/dev/null")
			f.File("/usr/bin/docker", "", 0, 0755)
		}},
		{"containerd only", "Docker", func(f *systemtest.Fake) { f.File("/usr/bin/containerd", "", 0, 0755) }},
		{"docker.list", "Docker", func(f *systemtest.Fake) { f.File("/etc/apt/sources.list.d/docker.list", "deb x\n", 0, 0644) }},
		{"docker.sources", "Docker", func(f *systemtest.Fake) { f.File("/etc/apt/sources.list.d/docker.sources", "Types: deb\n", 0, 0644) }},
		{"tailscale.list", "Tailscale", func(f *systemtest.Fake) { f.File("/etc/apt/sources.list.d/tailscale.list", "deb x\n", 0, 0644) }},
		{"tailscale", "Tailscale", func(f *systemtest.Fake) { f.Package("tailscale", "1") }},
		{"tailscale without source directory", "Tailscale", func(f *systemtest.Fake) {
			delete(f.Nodes, "/etc/apt/sources.list.d")
			f.Package("tailscale", "1")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Workbench()
			f.VendorHost()
			tc.prepare(f)
			docker := tc.product == "Docker"
			cs := vendor(!docker, docker)
			ids, report := inspect(t, f, cs)
			want := "This host has its own " + tc.product
			wantRows := len(tailscaleIDs)
			if docker {
				wantRows = len(dockerIDs)
			}
			if len(ids) != 0 || strings.Count(report, want) != wantRows {
				t.Fatal(ids, report)
			}
			if changes := apply(t, f, cs); len(changes) != 0 {
				t.Fatal("changed a foreign setup", changes)
			}
		})
	}
}

func TestFileCommandDeclarations(t *testing.T) {
	cs := components.All(config.Config{Tuning: true, DockerRootless: true})
	if cs[4].Query != nil || cs[4].Execute != nil || vendor(true, false)[0].Execute != nil {
		t.Fatal("vendor commands should come only from file declarations")
	}
	var commands [][]string
	for _, c := range cs {
		for _, r := range c.Resources {
			root, dev := resources.Vectors(r)
			if len(dev) != 0 {
				t.Fatalf("%s declared unexpected developer commands %q", r.ID(), dev)
			}
			commands = append(commands, root...)
		}
	}
	if len(commands) != 2 || !slices.Equal(commands[0], loadSysctl) || !slices.Equal(commands[1], modprobe) {
		t.Fatal("unexpected root command declarations", commands)
	}
}

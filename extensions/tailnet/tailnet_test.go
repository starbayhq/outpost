package tailnet

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

const path = "/etc/systemd/dns-delegate.d/tailnet.dns-delegate"

func run(t *testing.T, f *testsupport.Fake, want int, domain string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	code := testsupport.Run(args, f, nil, &out, &out, func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "network", Resources: []outpost.Resource{Names(domain)}}
	})
	if code != want {
		t.Fatalf("%q exited %d, want %d:\n%s", args, code, want, &out)
	}
	return out.String()
}

func TestNames(t *testing.T) {
	f := testsupport.Workbench()
	var commands [][]string
	f.OnExecute = func(args []string) (outpost.Result, error) {
		commands = append(commands, args)
		return outpost.Result{}, nil
	}
	if out := run(t, f, 0, "example.ts.net", "plan"); !strings.Contains(out, "network/file:"+path) || !strings.Contains(out, "systemd-resolved.service") {
		t.Fatalf("the plan hides the file or the restart:\n%s", out)
	}
	if len(f.Mutations()) != 0 {
		t.Fatal("plan changed the host")
	}
	run(t, f, 0, "example.ts.net", "apply", "--yes")
	const want = "# Managed by Outpost. Only names in the tailnet go to Tailscale.\n[Delegate]\nDNS=100.100.100.100\nDomains=~example.ts.net\n"
	if f.Nodes[path] == nil || f.Nodes[path].Data != want {
		t.Fatalf("unexpected file: %+v", f.Nodes[path])
	}
	restart := []string{"systemctl", "try-restart", "systemd-resolved.service"}
	if len(commands) != 1 || !slices.Equal(commands[0], restart) {
		t.Fatalf("commands %q", commands)
	}
	run(t, f, 0, "example.ts.net", "apply", "--yes")
	if len(commands) != 1 {
		t.Fatalf("a second apply ran %q", commands[1:])
	}
}

func TestNamesRefusesOtherDomains(t *testing.T) {
	for _, domain := range []string{"", "ts.net", ".ts.net", "example.com", "a.b.ts.net", "example.ts.net.", "~example.ts.net", "example.ts.net\nDNS=203.0.113.1"} {
		f := testsupport.Workbench()
		run(t, f, 2, domain, "plan")
		if len(f.Mutations()) != 0 {
			t.Fatalf("%q changed the host", domain)
		}
	}
}

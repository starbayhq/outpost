package workspace

import (
	"bytes"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestWorkspace(t *testing.T) {
	const path = "/usr/local/bin/outpost-workspace"
	factory := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "tools", Resources: []outpost.Resource{Report(), Checkpoint()}}
	}
	f := testsupport.Workbench()
	f.VendorHost()
	run := func(want int, args ...string) string {
		t.Helper()
		f.Calls = nil
		var out bytes.Buffer
		code := testsupport.Run(args, f, nil, &out, &out, factory)
		if code != want || args[0] != "apply" && len(f.Mutations()) > 0 {
			t.Fatalf("%v exit %d: %s", args, code, &out)
		}
		return out.String()
	}
	if plan := run(10, "plan", "--exit-code"); !strings.Contains(plan, "tools/file:"+path) {
		t.Fatal(plan)
	}
	run(0, "apply", "--yes")
	if file := f.Nodes[path]; file == nil || !file.RootOwnedFile() || file.Mode != 0755 || file.Data != report {
		t.Fatal("missing or incorrect workspace helper")
	}
	if file := f.Nodes["/usr/local/bin/outpost-checkpoint"]; file == nil || !file.RootOwnedFile() || file.Mode != 0755 || file.Data != checkpoint {
		t.Fatal("missing or incorrect checkpoint helper")
	}
	run(0, "plan", "--exit-code")
	run(0, "status", "--exit-code")
}

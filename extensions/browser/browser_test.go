package browser

import (
	"bytes"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestBrowser(t *testing.T) {
	const path = "/usr/local/bin/outpost-browser"
	factory := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "web", Resources: Resources()}
	}
	f := testsupport.Workbench()
	f.VendorHost()
	const packages = "python3-gi, gir1.2-webkit-6.0, xvfb, fonts-dejavu-core, fonts-liberation"
	for _, name := range strings.Split(packages, ", ") {
		f.Package(name, "")
	}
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
	plan := run(10, "plan", "--exit-code")
	if strings.Contains(plan, "outpost-desktop") || strings.Contains(plan, "tigervnc") ||
		!strings.Contains(plan, packages+".") ||
		!strings.Contains(plan, "web/file:"+path) {
		t.Fatal(plan)
	}
	run(0, "apply", "--yes")
	if n := f.Nodes[path]; n == nil || !n.RootOwnedFile() || n.Mode != 0755 || n.Data != webkit+helper {
		t.Fatal("missing or incorrect browser helper")
	}
	run(0, "plan", "--exit-code")
	run(0, "status", "--exit-code")
}

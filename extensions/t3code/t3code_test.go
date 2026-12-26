package t3code

import (
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestCLI(t *testing.T) {
	f := testsupport.Workbench()
	const path = "/var/lib/outpost/scripts/editor/cli"
	s := CLI()
	f.File(path, s.Body, 0, 0755)
	f.File(path+".check", s.Check, 0, 0755)
	f.Script(outpost.Result{}, path+".check")
	component := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "editor", Resources: []outpost.Resource{CLI()}}
	}
	var out strings.Builder
	if code := testsupport.Run([]string{"plan", "--exit-code"}, f, nil, &out, &out, component); code != 0 ||
		!strings.Contains(out.String(), "present  editor/cli") || s.As != "developer" || len(f.Mutations()) != 0 {
		t.Fatalf("unexpected plan (%d): %s", code, &out)
	}
}

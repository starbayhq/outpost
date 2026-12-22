package resources_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestApplyContinuesPastForeignFD(t *testing.T) {
	f := systemtest.New()
	f.File(paths.FDLink, "existing fd", 0, 0755)
	f.Script(system.Result{Code: 1, Err: "no packages found matching make"}, "dpkg-query", "-W", "-f", system.PackageFormat, "make")
	f.Script(system.Result{}, "apt-get", "--error-on=any", "update")
	f.Script(system.Result{}, "apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "make")
	component := resources.Component{Name: "core", Resources: []resources.Resource{
		resources.Symlink{Path: paths.FDLink, Target: paths.FDFind}, resources.Packages{Names: []string{"make"}},
	}}
	var out bytes.Buffer
	err := engine.Apply(context.Background(), f, []resources.Component{component}, output.New(f, &out, &out, true), func([]engine.PendingRow) error { return nil })
	if err != nil || !strings.Contains(out.String(), "present  core/symlink:") ||
		!strings.Contains(out.String(), "Applying core/apt-packages:tools") || f.Nodes[paths.FDLink].Data != "existing fd" {
		t.Fatal("apply should preserve foreign fd and continue installing missing packages", err)
	}
}

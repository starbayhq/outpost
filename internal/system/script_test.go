package system_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestBoundProbeIdentityAndFixedPath(t *testing.T) {
	f := systemtest.Workbench()
	const path = paths.Scripts + "/demo/health.check"
	f.Script(outpost.Result{}, path)
	check := f.BindScript(path, "dev", time.Second, nil)
	ro := system.NewReadOnly(f)
	for _, other := range []string{path, paths.Scripts + "/demo/health", path + " extra"} {
		if r := ro.Query(other); r.Code != -1 {
			t.Fatal("ordinary Query admitted", other, r)
		}
	}
	for _, uid := range []int{0, f.Accounts["dev"].UID} {
		f.UID = uid
		f.Calls = nil
		if code, err := check(context.Background()); err != nil || code != 0 {
			t.Fatal(uid, code, err)
		}
		i := slices.IndexFunc(f.Calls, func(c systemtest.Call) bool { return c.Method == "ObserveScript" })
		if i < 0 {
			t.Fatal(f.Calls)
		}
		a := f.Calls[i].Args
		if a[len(a)-1] != path || (a[0] == "/usr/sbin/runuser") != (uid == 0) || !slices.Contains(a, "USER=dev") {
			t.Fatal(uid, a)
		}
	}
	f.UID++
	if _, err := check(context.Background()); !errors.Is(err, system.ErrReadOnly) {
		t.Fatal(err)
	}
}

func TestRootScriptIdentityWithoutDeveloperAccount(t *testing.T) {
	f := systemtest.New()
	const path = paths.Scripts + "/demo/prepare"
	f.Script(outpost.Result{}, path)
	for _, streams := range []*system.Streams{nil, {}} {
		f.UID = 0
		f.Calls = nil
		call := system.BindRootScript(f, path, "dev", time.Second, streams)
		if code, err := call(t.Context()); code != 0 || err != nil {
			t.Fatal(code, err)
		}
		for _, c := range f.Calls {
			if c.Method == "LookupUser" {
				t.Fatal("root script looked up the developer", c)
			}
		}
		f.UID = 1000
		f.Calls = nil
		if _, err := call(t.Context()); !errors.Is(err, system.ErrReadOnly) || len(f.Mutations()) != 0 {
			t.Fatal(err, f.Calls)
		}
	}
}

type interruptProbeHost struct {
	*systemtest.Fake
	observed bool
}

func (h *interruptProbeHost) BindScript(path, developer string, timeout time.Duration, streams *system.Streams) system.ScriptCall {
	return system.BindIdentity(h, path, developer, streams != nil, func(ctx context.Context, a []string) (int, error) {
		proc, err := os.FindProcess(os.Getpid())
		if err != nil {
			return -1, err
		}
		if err = proc.Signal(os.Interrupt); err != nil {
			return -1, err
		}
		select {
		case <-ctx.Done():
			h.observed = true
			return 124, ctx.Err()
		case <-time.After(2 * time.Second):
			return -1, errors.New("probe did not receive interrupt")
		}
	})
}

// A test child receives the real signal so a missing handler cannot interrupt
// other tests. All product inspection takes place on the fake.
func TestInterruptCancelsExtensionInspection(t *testing.T) {
	if n := len(os.Args); n >= 3 && os.Args[n-2] == "--" {
		command := os.Args[n-1]
		s := outpost.Script{Kind: "setup", Name: "prepare", Summary: "Prepare a fixture", As: "root",
			Body: "#!/bin/sh\nexit 0\n", Check: "#!/bin/sh\nexit 1\n", Timeout: time.Second}
		h := &interruptProbeHost{Fake: systemtest.Workbench()}
		h.File(paths.Scripts+"/demo/prepare", s.Body, 0, 0755)
		h.File(paths.Scripts+"/demo/prepare.check", s.Check, 0, 0755)
		factory := func(outpost.Config) outpost.Component {
			return outpost.Component{Name: "demo", Resources: []outpost.Resource{s}}
		}
		var diag bytes.Buffer
		if got := cli.Run(nil, []string{command}, h, nil, io.Discard, &diag, factory); got != 1 || !h.observed || len(h.Mutations()) != 0 {
			t.Fatal(command, got, h.observed, diag.String(), h.Mutations())
		}
		return
	}
	for _, command := range []string{"plan", "status"} {
		t.Run(command, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestInterruptCancelsExtensionInspection$", "--", command)
			if out, err := child.CombinedOutput(); err != nil {
				t.Fatalf("%s: %s", err, out)
			}
		})
	}
}

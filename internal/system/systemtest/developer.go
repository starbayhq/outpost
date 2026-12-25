package systemtest

import (
	"context"
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/system"
)

// DevQuery simulates test, stat and cat for the supplied account.
func (f *Fake) DevQuery(u system.User, a ...string) system.Result {
	unknown := system.Result{Code: -1, Err: "developer path is unsafe or unavailable"}
	err := f.record("DevQuery", append([]string{u.Name}, a...)...)
	if err != nil || f.UID != 0 && f.UID != u.UID || f.Accounts[u.Name] != u ||
		!system.AllowsDeveloperQuery(u, a) {
		return unknown
	}
	if a[0] == "stat" {
		if _, err := f.resolveAs(a[2], false, &u); err != nil {
			return system.Result{Code: 1, Err: "stat failed"}
		}
		return system.Result{Out: "."}
	}
	// The admitted expressions are conjunctions with at most one final negated test.
	for len(a) > 3 {
		if a[1] == "!" {
			r := f.devQuery(u, a[2], a[3])
			if r.Code >= 0 {
				r.Code = 1 - r.Code
			}
			return r
		}
		if r := f.devQuery(u, a[1], a[2]); r.Code != 0 {
			return r
		}
		a = a[3:]
	}
	return f.devQuery(u, a[1], a[2])
}

// Match test's effective permissions for the developer and primary group.
func (n *Node) permissions(u system.User) fs.FileMode {
	perm := n.Mode.Perm()
	if n.UID == u.UID {
		perm >>= 6
	} else if n.GID == u.GID {
		perm >>= 3
	}
	return perm & 7
}

func (f *Fake) devQuery(u system.User, flag, path string) system.Result {
	unknown := system.Result{Code: -1, Err: "developer path is unsafe or unavailable"}
	p, err := f.resolveAs(path, flag != "-L", &u)
	if flag != "--" && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission)) {
		return system.Result{Code: 1}
	}
	if err != nil {
		return unknown
	}
	n := f.Nodes[p]
	perm := n.permissions(u)
	if flag == "--" {
		if !n.Mode.IsRegular() || perm&4 == 0 || len(n.Data) > system.InspectionLimit {
			return unknown
		}
		return system.Result{Out: n.Data}
	}
	ok := false
	switch flag {
	case "-e":
		ok = true
	case "-L":
		ok = n.Mode&fs.ModeSymlink != 0
	case "-f":
		ok = n.Mode.IsRegular()
	case "-d":
		ok = n.Mode.IsDir()
	case "-r":
		ok = perm&4 != 0
	case "-w":
		ok = perm&2 != 0
	case "-x":
		ok = perm&1 != 0
	case "-s":
		ok = len(n.Data) != 0
	case "-O":
		ok = n.UID == u.UID
	}
	if ok {
		return system.Result{}
	}
	return system.Result{Code: 1}
}

// DevRun records the developer operation and applies its effect to the fixture nodes.
func (f *Fake) DevRun(ctx context.Context, u system.User, stdin []byte, a ...string) error {
	if err := f.record("DevRun", a...); err != nil {
		return err
	}
	if !system.AllowsDeveloperWrite(u, a, stdin) || f.UID != 0 || f.Accounts[u.Name] != u {
		return fs.ErrPermission
	}
	argv := append([]string{"runuser", "-u", u.Name, "--"}, a...)
	if err := system.LogCommand(ctx, argv); err != nil {
		return err
	}
	home := f.Nodes[u.Home]
	if home == nil || home.UID != u.UID || !home.Mode.IsDir() {
		return fs.ErrPermission
	}
	path := a[len(a)-1]
	switch a[0] {
	case "mkdir":
		mode := fs.FileMode(0755)
		if a[1] == "-m" {
			mode = 0700
		}
		if f.Nodes[path] != nil && a[1] == "-m" {
			return fs.ErrExist
		}
		f.makeDirs(path, u.UID, mode)
	case "dd":
		path := strings.TrimPrefix(a[1], "of=")
		if f.Nodes[path] != nil {
			return fs.ErrExist
		}
		f.File(path, string(stdin), u.UID, 0644)
	case "chmod":
		n := f.Nodes[path]
		if n == nil || n.UID != u.UID || n.Mode&fs.ModeSymlink != 0 {
			return fs.ErrPermission
		}
		mode, err := strconv.ParseUint(a[1], 8, 32)
		if err != nil {
			return err
		}
		n.Mode = n.Mode.Type() | fs.FileMode(mode)
	case "mv":
		from := a[len(a)-2]
		if f.Nodes[from] == nil {
			return fs.ErrNotExist
		}
		for p, n := range f.Nodes {
			if p == from || strings.HasPrefix(p, from+"/") {
				f.Nodes[path+strings.TrimPrefix(p, from)] = n
				delete(f.Nodes, p)
			}
		}
	case "rmdir":
		for p := range f.Nodes {
			if strings.HasPrefix(p, path+"/") {
				return fs.ErrPermission
			}
		}
		delete(f.Nodes, path)
	default:
		return fs.ErrInvalid
	}
	return nil
}

// UpgradeTool models publication and a single launcher switch, keeping the old tree.
func (f *Fake) UpgradeTool(ctx context.Context, u system.ToolUpgrade) error {
	if err := f.record("UpgradeTool", u.Name, u.Version); err != nil {
		return err
	}
	if f.UID != 0 {
		return fs.ErrPermission
	}
	if err := u.Recheck(f); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f.File(u.To, "", 0, 0755)
	f.Link(u.Launcher, u.To)
	return nil
}

// InstallTool adds absent launchers and models their executable targets in memory.
func (f *Fake) InstallTool(_ context.Context, tool system.Tool) error {
	if err := f.record("InstallTool", tool.Name, tool.Version); err != nil {
		return err
	}
	arch, read := system.Architecture(f)
	a, ok := system.ToolAsset(tool, arch)
	if !read || !ok {
		return system.ErrUnsupported
	}
	if f.UID != 0 {
		return fs.ErrPermission
	}
	if err := system.CheckTool(f, tool, a); err != nil {
		return err
	}
	for name, member := range a.Launchers {
		path := "/usr/local/bin/" + name
		if f.Nodes[path] != nil {
			continue
		}
		target := "/opt/outpost/" + tool.Name + "-" + tool.Version + "/" + member
		f.File(target, "", 0, 0755)
		f.Link(path, target)
	}
	return nil
}

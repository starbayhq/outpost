package components

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// DeveloperItem declares a path relative to the developer's home. A nil content pointer
// requests a directory. A non-nil pointer supplies the bytes for a new file.
func DeveloperItem(id, dev, path string, content *string) resources.Resource {
	r := homeItem{developer: dev, path: path, kind: homeDirectory}
	if content != nil {
		r.kind, r.seed = homeFile, *content
	}
	return resources.WithID(r, id)
}

//go:embed all:lazyvim
var lazyvimStarter embed.FS

type homeKind uint8

const (
	keep homeKind = iota
	homeDirectory
	homeFile
	homeStarter
	homePATH // Edit an existing .bashrc. A missing one is a homeFile creation.
)

type homeItem struct {
	developer string
	path      string
	kind      homeKind
	seed      string
	detail    string
}

// ID identifies a stock developer-home item by its relative path.
func (r homeItem) ID() string { return "workbench/home:" + r.path }

func (r homeItem) checkPath() error {
	if !filepath.IsLocal(r.path) || filepath.Clean(r.path) != r.path || r.path == "." {
		return errors.New("cannot establish a safe developer home")
	}
	for part := range strings.SplitSeq(r.path, "/") {
		if len(part) > 255 {
			return errors.New("a developer path component exceeds 255 bytes")
		}
	}
	return nil
}

// Inspect checks the path as the developer, or describes it provisionally for a missing account.
func (r homeItem) Inspect(f system.Facts) (bool, string, error) {
	if err := r.checkPath(); err != nil {
		return false, "", err
	}
	user, err := f.LookupUser(r.developer)
	if errors.Is(err, fs.ErrNotExist) {
		return true, r.pendingAccount(), nil
	}
	if err != nil {
		return false, "", errors.New("cannot look up the developer account")
	}
	state, err := r.inspect(f, user)
	return state.action != keep, state.message, err
}

// Apply creates the item or publishes the opted-in Bash PATH edit as the developer.
func (r homeItem) Apply(ctx context.Context, s system.System) error {
	if err := r.checkPath(); err != nil {
		return err
	}
	user, err := s.LookupUser(r.developer)
	if err != nil {
		return errors.New("cannot look up the developer account")
	}
	state, err := r.inspect(s, user)
	if err != nil || state.action == keep {
		return err
	}
	target := filepath.Join(user.Home, r.path)
	switch state.action {
	case homeDirectory:
		return s.DevRun(ctx, user, nil, "mkdir", "-p", "--", target)
	case homeFile:
		if parent := filepath.Dir(target); parent != user.Home {
			if err := s.DevRun(ctx, user, nil, "mkdir", "-p", "--", parent); err != nil {
				return err
			}
		}
		return writeNewDeveloperFile(ctx, s, user, target, []byte(state.content))
	case homeStarter:
		return seedLazyVim(ctx, s, user, target)
	case homePATH:
		return r.editPATH(ctx, s, user, target, state.content)
	}
	return errors.New("unknown developer resource")
}

type homeState struct {
	action  homeKind
	content string // New file bytes or the original .bashrc to recheck before editing.
	message string
}

func (r homeItem) createMessage() string { return "Create ~/" + r.path + r.detail }

// pendingAccount describes the item while the account is absent. useradd copies
// /etc/skel/.bashrc, so apply then rewrites that file rather than creating it.
func (r homeItem) pendingAccount() string {
	if r.kind == homePATH {
		return "Add the PATH block to ~/" + r.path + " after the developer account exists. " +
			"An existing file is rewritten with mode 0600.\n" + pathBlock
	}
	return r.createMessage() + " after the developer account exists."
}

func (r homeItem) inspect(f system.Facts, user system.User) (homeState, error) {
	if user.UID <= 0 || !system.ValidTarget(user.Home) {
		return homeState{}, errors.New("cannot establish a safe developer home")
	}
	target := user.Home
	home := system.HomeLink(f, user)
	if home.Err != "" || home.Code != 0 && home.Code != 1 {
		return homeState{}, r.pathError()
	}
	linked := home.Code == 0
	for part := range strings.SplitSeq(r.path, "/") {
		if linked {
			return r.unsafeParent()
		}
		child := filepath.Join(target, part)
		// Reports usually find existing entries. A successful lstat also proves
		// the parent is searchable. Apply goes straight to the creation checks.
		if system.IsReport(f) && r.kind != homePATH && child == user.Home+"/"+r.path {
			entry := f.DevQuery(user, "stat", "--printf=.", child)
			if entry.Code == 0 && entry.Out == "." && entry.Err == "" {
				return r.present(), nil
			}
			if entry.Code != 1 {
				return homeState{}, r.pathError()
			}
		}
		// GNU test evaluates every operand. Only follow a parent already checked for links.
		step, err := r.test(f, user, "-d", target, "-a", "-x", target, "-a", "!", "-L", child)
		if err != nil {
			return homeState{}, err
		}
		if !step {
			// Distinguish a missing or unusable parent from a linked child.
			dir, err := r.test(f, user, "-d", target)
			if err != nil {
				return homeState{}, err
			}
			if !dir {
				if target == user.Home {
					return homeState{}, errors.New("the developer home is missing or inaccessible")
				}
				return r.creation(f, user, target, true)
			}
			if ok, err := r.test(f, user, "-x", target); err != nil || !ok {
				return homeState{}, r.pathError()
			}
			linked = true
		}
		target = child
	}
	if r.kind == homePATH {
		return r.inspectPATH(f, user, target, linked)
	}
	if linked {
		return r.present(), nil
	}
	return r.creation(f, user, target, false)
}

func (r homeItem) present() homeState {
	return homeState{message: "~/" + r.path + " is present; left unchanged."}
}

// The previous path step ruled out a link at target. A report can establish
// absence and parent access in one call. Apply keeps its individual checks.
func (r homeItem) creation(f system.Facts, user system.User, target string, parent bool) (homeState, error) {
	next := homeState{action: r.kind, content: r.seed, message: r.createMessage() + "."}
	if system.IsReport(f) {
		dir := filepath.Dir(target)
		if ok, err := r.test(f, user, "-w", dir, "-a", "-x", dir, "-a", "!", "-e", target); err != nil {
			return homeState{}, err
		} else if ok {
			return next, nil
		}
	}
	occupied, err := r.test(f, user, "-e", target)
	if err != nil {
		return homeState{}, err
	}
	if !occupied {
		if system.IsReport(f) {
			return homeState{}, r.parentError()
		}
		return r.planWrite(f, user, target, next)
	}
	if parent {
		return r.unsafeParent()
	}
	return r.present(), nil
}

// target is the first missing entry or the file to replace.
func (r homeItem) planWrite(f system.Facts, user system.User, target string, next homeState) (homeState, error) {
	if writable, err := r.test(f, user, "-w", filepath.Dir(target)); err != nil {
		return homeState{}, err
	} else if !writable {
		return homeState{}, r.parentError()
	}
	return next, nil
}

func (r homeItem) parentError() error {
	return fmt.Errorf("the parent directory for ~/%s must be writable and searchable by the developer", r.path)
}

func (r homeItem) unsafeParent() (homeState, error) {
	if r.kind == homePATH {
		return homeState{}, r.pathError()
	}
	return homeState{message: "~/" + r.path +
		" left unchanged because a parent is not a real directory."}, nil
}

func (r homeItem) test(f system.Facts, user system.User, args ...string) (bool, error) {
	result := f.DevQuery(user, append([]string{"test"}, args...)...)
	if result.Err != "" || result.Out != "" || result.Code != 0 && result.Code != 1 {
		return false, r.pathError()
	}
	return result.Code == 0, nil
}

func (r homeItem) pathError() error {
	if r.kind == homePATH {
		return errors.New("cannot safely edit ~/.bashrc. As the developer, " +
			"add these lines at the top of your Bash startup file:\n" + pathBlock)
	}
	return fmt.Errorf("cannot inspect ~/%s as the developer", r.path)
}

func writeNewDeveloperFile(
	ctx context.Context, s system.System, user system.User, target string, content []byte,
) error {
	return s.DevRun(ctx, user, content, "dd", "of="+target, "conv=excl", "status=none")
}

func seedLazyVim(ctx context.Context, s system.System, user system.User, target string) error {
	return fs.WalkDir(lazyvimStarter, "lazyvim", func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		_, rel, _ := strings.Cut(p, "/")
		dest := filepath.Join(target, rel)
		if entry.IsDir() {
			return s.DevRun(ctx, user, nil, "mkdir", "-p", "--", dest)
		}
		data, err := lazyvimStarter.ReadFile(p)
		if err != nil {
			return err
		}
		return writeNewDeveloperFile(ctx, s, user, dest, data)
	})
}

package system

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/starbayhq/outpost/internal/distro"
)

// Streams carries the raw standard streams for a compiled script action.
type Streams struct {
	// In supplies the child's standard input.
	In io.Reader
	// Out and Err receive the child's standard output and standard error.
	Out, Err io.Writer
}

// ScriptCall invokes a bound script and returns its status or an invocation error.
type ScriptCall func(context.Context) (int, error)

// ScriptBinder binds compiled script paths to the identity and streams for a call.
type ScriptBinder interface {
	// BindScript selects root for an empty developer name. Nil streams bind a silent
	// probe. Supplying streams binds an action that requires a root caller.
	BindScript(path, developer string, timeout time.Duration, streams *Streams) ScriptCall
}

type rootScriptDeveloperKey struct{}

// BindRootScript keeps the configured name local to the call. The empty identity
// still requires root and skips the developer account lookup.
func BindRootScript(b ScriptBinder, path, developer string, timeout time.Duration, streams *Streams) ScriptCall {
	call := b.BindScript(path, "", timeout, streams)
	return func(ctx context.Context) (int, error) {
		return call(context.WithValue(ctx, rootScriptDeveloperKey{}, developer))
	}
}

// RootScriptDeveloper returns the configured name during a root script call.
func RootScriptDeveloper(ctx context.Context) string {
	name, _ := ctx.Value(rootScriptDeveloperKey{}).(string)
	return name
}

// BindIdentity captures a compiled path and resolves its account at each call.
// An earlier resource may create the developer after the script is bound.
func BindIdentity(s System, path, developer string, action bool,
	start func(context.Context, []string) (int, error),
) ScriptCall {
	return func(ctx context.Context) (int, error) {
		uid := s.Euid()
		argv := []string{path}
		if uid != 0 && (action || developer == "") {
			return -1, ErrReadOnly
		}
		if developer != "" {
			u, err := WithQueryContext(s, ctx).LookupUser(developer)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return -1, err
			}
			argv = developerArgv(u, argv, uid == 0)
			if argv == nil || u.Name != developer || uid != 0 && uid != u.UID {
				return -1, ErrReadOnly
			}
		}
		if err := LogCommand(ctx, argv); err != nil {
			return -1, err
		}
		return start(ctx, argv)
	}
}

// DeveloperVector builds the logged runuser command for an admitted developer vector.
// It returns nil if the vector or the supplied account is unsuitable.
func DeveloperVector(u User, argv []string) []string {
	if !admits(extraDev, argv) || strings.HasPrefix(argv[0], "-") || strings.Contains(argv[0], "=") {
		return nil
	}
	return developerArgv(u, argv, true)
}

// JobHelper is the only managed helper queried by info, after verifying its installed file.
const JobHelper = "/usr/local/bin/outpost-job"

// DeveloperJobs keeps the fixed list query out of the general developer command policy.
func DeveloperJobs(s Facts, u User) Result {
	if ro, ok := s.(readOnly); ok {
		s = ro.Facts
	}
	host, ok := s.(interface{ ListDeveloperJobs(User) Result })
	if ok && (s.Euid() == 0 || s.Euid() == u.UID) && u.UID >= 1000 && homePath(u, u.Home) {
		if actual, err := s.LookupUID(u.UID); err == nil && actual == u {
			return host.ListDeveloperJobs(u)
		}
	}
	return Result{Code: -1}
}

// SeedAuthorizedKeys reserves .ssh with one exclusive mkdir as the developer.
// Only the caller that created the directory may write the initial key file.
func SeedAuthorizedKeys(ctx context.Context, s System, u User, data []byte) error {
	dir := filepath.Join(u.Home, ".ssh")
	if err := s.DevRun(ctx, u, nil, "mkdir", "-m", "0700", "--", dir); err != nil {
		return err
	}
	key := filepath.Join(dir, "authorized_keys")
	if err := s.DevRun(ctx, u, data, "dd", "of="+key, "conv=excl", "status=none"); err != nil {
		return err
	}
	return s.DevRun(ctx, u, nil, "chmod", "0600", "--", key)
}

func developerEnvPrefix(u User, asRoot bool) []string {
	const env = distro.GNUCoreutils + "env"
	if asRoot {
		return []string{"/usr/sbin/runuser", "-u", u.Name, "--", env, "-i"}
	}
	return []string{env, "-i"}
}

func developerVars(u User) []string {
	return []string{"LANG=C.UTF-8", "LC_ALL=C.UTF-8", "HOME=" + u.Home, "USER=" + u.Name}
}

func developerArgv(u User, argv []string, asRoot bool) []string {
	if u.UID < 1000 || !homePath(u, u.Home) {
		return nil
	}
	path := "PATH=" + u.Home + "/.local/bin:" + u.Home + "/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin"
	return slices.Concat(developerEnvPrefix(u, asRoot), []string{"-C", u.Home, path}, developerVars(u),
		[]string{"XDG_RUNTIME_DIR=/run/user/" + strconv.Itoa(u.UID)}, argv)
}

func homePath(u User, path string) bool {
	return u.UID > 0 && accountName.MatchString(u.Name) && ValidTarget(u.Home) &&
		(path == u.Home || strings.HasPrefix(path, u.Home+"/") && filepath.Clean(path) == path)
}

// IsReport distinguishes plan and status from apply's read-only inspections.
func IsReport(f Facts) bool {
	ro, _ := f.(readOnly)
	return ro.observations != nil
}

// HomeLink checks the home entry as the developer. Only reuse a negative
// result when the developer cannot replace that entry. Members of the home
// and every apply inspection always get fresh checks.
func HomeLink(f Facts, u User) Result {
	ro, _ := f.(readOnly)
	cache := ro.observations
	if cache != nil && homePath(u, u.Home) && TrustedSearchPath(f, filepath.Dir(u.Home), false) == nil {
		if result, ok := cache.Load(u); ok {
			return result.(Result)
		}
		r := f.DevQuery(u, "test", "-L", u.Home)
		if r.Code == 1 && r.Err == "" {
			cache.Store(u, r)
		}
		return r
	}
	return f.DevQuery(u, "test", "-L", u.Home)
}

// AllowsDeveloperQuery checks the read vector and the path in the developer's home.
func AllowsDeveloperQuery(u User, argv []string) bool {
	if len(argv) < 3 || !homePath(u, argv[2]) {
		return false
	}
	path := argv[2]
	switch argv[0] {
	case "stat":
		// Probe an absolute path without following the final link or printing its name.
		return len(argv) == 3 && argv[1] == "--printf=."
	case "cat":
		return len(argv) == 3 && argv[1] == "--"
	case "test":
		switch len(argv) {
		case 3:
			return slices.Contains([]string{"-e", "-L", "-f", "-d", "-r", "-w", "-x", "-s", "-O"}, argv[1])
		case 9:
			return slices.Equal(argv[1:], []string{"-f", path, "-a", "-r", path, "-a", "-s", path})
		case 10:
			return homePath(u, argv[9]) && filepath.Dir(argv[9]) == path &&
				(slices.Equal(argv[1:9], []string{"-d", path, "-a", "-x", path, "-a", "!", "-L"}) ||
					slices.Equal(argv[1:9], []string{"-w", path, "-a", "-x", path, "-a", "!", "-e"}))
		case 12:
			return slices.Equal(argv[1:], []string{"-d", path, "-a", "-O", path, "-a", "-x", path, "-a", "-w", path}) ||
				slices.Equal(argv[1:], []string{"-f", path, "-a", "-O", path, "-a", "-r", path, "-a", "-s", path})
		}
	}
	return false
}

func bashStage(u User, path string) bool {
	return filepath.Dir(path) == u.Home && strings.HasPrefix(filepath.Base(path), ".outpost-")
}

// AllowsDeveloperWrite checks the home operation, its paths and whether it may take stdin.
func AllowsDeveloperWrite(u User, argv []string, stdin []byte) bool {
	if len(argv) == 0 || stdin != nil && argv[0] != "dd" {
		return false
	}
	inHome := func(path string) bool { return path != u.Home && homePath(u, path) }
	switch argv[0] {
	case "dd":
		if len(argv) != 4 || argv[2] != "conv=excl" || argv[3] != "status=none" {
			return false
		}
		path, ok := strings.CutPrefix(argv[1], "of=")
		return ok && inHome(path)
	case "mkdir":
		if len(argv) == 4 {
			return argv[1] == "-p" && argv[2] == "--" && inHome(argv[3])
		}
		return len(argv) == 5 && slices.Equal(argv[1:4], []string{"-m", "0700", "--"}) &&
			inHome(argv[4]) && (argv[4] == filepath.Join(u.Home, ".ssh") || bashStage(u, argv[4]))
	case "chmod":
		return len(argv) == 4 && slices.Contains([]string{"0600", "0644", "0700", "0755"}, argv[1]) &&
			argv[2] == "--" && inHome(argv[3])
	case "rmdir":
		return len(argv) == 3 && argv[1] == "--" && inHome(argv[2]) && bashStage(u, argv[2])
	case "mv":
		return len(argv) == 5 && argv[1] == "-T" && argv[2] == "--" &&
			inHome(argv[3]) && bashStage(u, filepath.Dir(argv[3])) &&
			inHome(argv[4]) && argv[4] == filepath.Join(u.Home, ".bashrc")
	}
	return false
}

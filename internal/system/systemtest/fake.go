// Package systemtest provides an in-memory host for tests.
// Fixtures set up accounts, files and command results. Calls records observations
// and changes in execution order so tests can check the work a command requested.
package systemtest

import (
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/starbayhq/outpost/internal/system"
)

// Fake implements the host boundary using mutable fixtures and a call log.
type Fake struct {
	// Kernel supplies the operating system name returned by OS.
	Kernel string
	// UID is the caller's effective user ID.
	UID int
	// Env holds variables visible through Getenv.
	Env map[string]string
	// Clock is the time returned by Now.
	Clock time.Time
	// Terminal supplies the result of IsTerminal for every writer.
	Terminal bool
	// Binary is the path returned by Executable.
	Binary string
	// Nodes stores filesystem entries by path.
	Nodes map[string]*Node
	// Accounts stores account records by login name.
	Accounts map[string]system.User
	// Free holds available bytes by filesystem path.
	Free map[string]uint64
	// Used holds space and inode percentages by path.
	Used map[string][2]int
	// Commands maps NUL-separated argument vectors to scripted results.
	Commands map[string]system.Result
	// Errors holds injected failures keyed by method or by method, space and first argument.
	Errors map[string]error
	// Calls records observations and changes in execution order.
	Calls []Call
	// OnExecute handles root commands in place of scripted results.
	OnExecute func([]string) (system.Result, error)
	// OnDevExecute handles commands for the supplied developer account.
	OnDevExecute func(system.User, []string) (system.Result, error)
	// OnQuery may answer a query before the scripted result is consulted.
	// The same precedence applies to individual package fixtures in a batch.
	OnQuery   func([]string) (system.Result, bool)
	nextInode uint64
	lockMu    sync.Mutex
	locks     map[string]chan struct{}
}

// Call records a method name and a copy of its arguments.
type Call struct {
	// Method names the recorded host operation.
	Method string
	// Args holds the command vector or identifying values such as a path.
	Args []string
	// ScriptDeveloper holds OUTPOST_DEVELOPER for root script actions and probes.
	ScriptDeveloper string
}

var _ system.System = (*Fake)(nil)

// New returns an empty Linux fixture with effective UID 0 and a root directory.
func New() *Fake {
	f := &Fake{
		Kernel:   "linux",
		Clock:    time.Unix(1800000000, 0),
		Env:      map[string]string{},
		Nodes:    map[string]*Node{},
		Accounts: map[string]system.User{},
		Free:     map[string]uint64{},
		Used:     map[string][2]int{},
		Commands: map[string]system.Result{},
		Errors:   map[string]error{},
		locks:    map[string]chan struct{}{},
	}
	f.Dir("/", 0, 0755)
	return f
}

// Mutations selects calls that can change the host, including refused attempts.
func (f *Fake) Mutations() []Call {
	var calls []Call
	for _, c := range f.Calls {
		switch c.Method {
		case "Execute", "WriteFileAtomic", "SymlinkAtomic", "MkdirAll", "AcquireLock",
			"CreateAuthorizedKeys", "NewLog", "AppendLog", "DevRun", "DevExecute", "InstallTool", "UpgradeTool":
			calls = append(calls, c)
		}
	}
	return calls
}

// Script sets the result for an exact command vector.
func (f *Fake) Script(r system.Result, argv ...string) {
	f.Commands[strings.Join(argv, "\x00")] = r
}

// Account adds an account with a matching primary group and creates its home.
func (f *Fake) Account(name string, uid int, home, shell string) {
	f.Accounts[name] = system.User{Name: name, UID: uid, GID: uid, Home: home, Shell: shell}
	f.Dir(home, uid, 0755)
}

// Executable records the lookup and returns the configured binary path.
func (f *Fake) Executable() (string, error) { return f.Binary, f.record("Executable") }

func (f *Fake) ExecutableSHA256() ([]byte, error) {
	data, err := f.ReadFile(f.Binary)
	sum := sha256.Sum256(data)
	return sum[:], err
}

// LookupUser returns the account registered under name.
func (f *Fake) LookupUser(name string) (system.User, error) {
	if err := f.record("LookupUser", name); err != nil {
		return system.User{}, err
	}
	if u, ok := f.Accounts[name]; ok {
		return u, nil
	}
	return system.User{}, fs.ErrNotExist
}

// LookupUID finds an account with the numeric user ID.
func (f *Fake) LookupUID(id int) (system.User, error) {
	if err := f.record("LookupUID", strconv.Itoa(id)); err != nil {
		return system.User{}, err
	}
	for _, u := range f.Accounts {
		if u.UID == id {
			return u, nil
		}
	}
	return system.User{}, fs.ErrNotExist
}

// Users returns all configured accounts in unspecified order.
func (f *Fake) Users() ([]system.User, error) {
	if err := f.record("Users"); err != nil {
		return nil, err
	}
	return slices.Collect(maps.Values(f.Accounts)), nil
}

// DiskUsage returns the available bytes configured for path.
func (f *Fake) DiskUsage(path string) (uint64, error) {
	if err := f.record("DiskUsage", path); err != nil {
		return 0, err
	}
	if free, ok := f.Free[path]; ok {
		return free, nil
	}
	return 0, fs.ErrNotExist
}

func (f *Fake) DiskStats(path string) (uint64, int, int, error) {
	free, err := f.DiskUsage(path)
	return free, f.Used[path][0], f.Used[path][1], err
}

// OS records the observation and returns Kernel.
func (f *Fake) OS() string {
	f.record("OS")
	return f.Kernel
}

// Euid records the observation and returns UID.
func (f *Fake) Euid() int {
	f.record("Euid")
	return f.UID
}

// Getenv looks up a variable in Env and records its name.
func (f *Fake) Getenv(k string) (string, bool) {
	f.record("Getenv", k)
	v, ok := f.Env[k]
	return v, ok
}

// IsTerminal records the check and returns Terminal for any writer.
func (f *Fake) IsTerminal(io.Writer) bool {
	f.record("IsTerminal")
	return f.Terminal
}

// Now records the observation and returns Clock.
func (f *Fake) Now() time.Time {
	f.record("Now")
	return f.Clock
}

// Query tries OnQuery, the exact vector, then individual package fixtures.
func (f *Fake) Query(argv ...string) system.Result {
	f.record("Query", argv...)
	if f.OnQuery != nil {
		if r, ok := f.OnQuery(argv); ok {
			return r
		}
	}
	if r, ok := f.Commands[strings.Join(argv, "\x00")]; ok {
		return r
	}
	lookup := system.PackageLookup()
	if len(argv) > len(lookup)+1 && slices.Equal(argv[:len(lookup)], lookup) {
		prefix := strings.Join(lookup, "\x00") + "\x00"
		var out, stderr strings.Builder
		code := 0
		for _, name := range argv[len(lookup):] {
			var r system.Result
			var ok bool
			if f.OnQuery != nil {
				r, ok = f.OnQuery(system.PackageLookup(name))
			}
			if !ok {
				r, ok = f.Commands[prefix+name]
			}
			if !ok {
				return system.Result{Code: 127, Err: "command unavailable"}
			}
			if r.Code != 0 && r.Code != 1 {
				return r
			}
			// Combining contradictory replies can make a failed lookup look valid.
			if r.Code == 0 && r.Err != "" || r.Code == 1 && r.Out != "" {
				return system.Result{Code: -1, Err: "ambiguous package fixture"}
			}
			code = max(code, r.Code)
			out.WriteString(r.Out)
			if r.Err != "" {
				stderr.WriteString(strings.TrimSuffix(r.Err, "\n"))
				stderr.WriteByte('\n')
			}
		}
		return system.Result{Code: code, Out: out.String(), Err: stderr.String()}
	}
	return system.Result{Code: 127, Err: "command unavailable"}
}

// Execute records a root command, then uses OnExecute or its scripted result.
func (f *Fake) Execute(argv []string, timeout time.Duration) (system.Result, error) {
	return f.execute(argv, "")
}

func (f *Fake) execute(argv []string, scriptDeveloper string) (system.Result, error) {
	if err := f.recordCommand("Execute", argv, scriptDeveloper); err != nil {
		return system.Result{Code: -1}, err
	}
	if f.OnExecute != nil {
		return f.OnExecute(argv)
	}
	if r, ok := f.Commands[strings.Join(argv, "\x00")]; ok {
		if r.Code != 0 {
			return r, errors.New("command failed")
		}
		return r, nil
	}
	return system.Result{Code: -1}, errors.New("command failed")
}

func (f *Fake) record(method string, args ...string) error {
	return f.recordCommand(method, args, "")
}

func (f *Fake) recordCommand(method string, args []string, scriptDeveloper string) error {
	f.Calls = append(f.Calls, Call{Method: method, Args: slices.Clone(args), ScriptDeveloper: scriptDeveloper})
	if len(args) > 0 {
		if err := f.Errors[method+" "+args[0]]; err != nil {
			return err
		}
	}
	return f.Errors[method]
}

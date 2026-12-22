package systemtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/starbayhq/outpost/internal/system"
)

// BindScript records probes and actions separately and uses the account present at call time.
func (f *Fake) BindScript(
	path, developer string, timeout time.Duration, streams *system.Streams,
) system.ScriptCall {
	start := func(ctx context.Context, argv []string) (int, error) {
		if err := ctx.Err(); err != nil {
			return 124, err
		}
		name := system.RootScriptDeveloper(ctx)
		switch {
		case streams == nil:
			if err := f.recordCommand("ObserveScript", argv, name); err != nil {
				return -1, err
			}
		case argv[0] == "/usr/sbin/runuser":
			if err := f.recordCommand("DevExecute", argv, name); err != nil {
				return -1, err
			}
			if f.OnDevExecute != nil {
				r, err := f.OnDevExecute(f.Accounts[argv[2]], []string{path})
				return r.Code, err
			}
		default:
			r, err := f.execute(argv, name)
			return r.Code, err
		}
		return f.Query(path).Code, nil
	}
	return system.BindIdentity(f, path, developer, streams != nil, start)
}

// DevExecute checks the declared developer vector and account before simulating execution.
func (f *Fake) DevExecute(
	ctx context.Context, u system.User, a []string, timeout time.Duration,
) (system.Result, error) {
	argv := system.DeveloperVector(u, a)
	if argv == nil || f.UID != 0 || f.Accounts[u.Name] != u {
		return system.Result{Code: -1}, fs.ErrPermission
	}
	if err := system.LogCommand(ctx, argv); err != nil {
		return system.Result{Code: -1}, err
	}
	if err := ctx.Err(); err != nil {
		return system.Result{Code: -1}, err
	}
	if timeout <= 0 {
		return system.Result{Code: -1}, errors.New("command and positive timeout required")
	}
	if err := f.record("DevExecute", argv...); err != nil {
		return system.Result{Code: -1}, err
	}
	result, ok := f.Commands[strings.Join(a, "\x00")]
	var err error
	if f.OnDevExecute != nil {
		result, err = f.OnDevExecute(u, a)
	} else if !ok {
		result = system.Result{Code: 127}
	}
	if err == nil && result.Code != 0 {
		err = fmt.Errorf("command exited with status %d", result.Code)
	}
	return result, err
}

// ExecuteContext enforces the CLI policy when present. Direct fixture calls use scripted commands.
func (f *Fake) ExecuteContext(
	ctx context.Context, a []string, timeout time.Duration,
) (system.Result, error) {
	if f.UID != 0 || system.RejectsRootVector(a) {
		return system.Result{Code: -1}, fs.ErrPermission
	}
	if err := ctx.Err(); err != nil {
		return system.Result{Code: -1}, err
	}
	if err := system.LogCommand(ctx, a); err != nil {
		return system.Result{Code: -1}, err
	}
	return f.Execute(a, timeout)
}

// AcquireLock holds an exclusive fixture lock until its handle is closed.
func (f *Fake) AcquireLock(path string) (io.Closer, error) {
	f.lockMu.Lock()
	defer f.lockMu.Unlock()
	if err := f.record("AcquireLock", path); err != nil {
		return nil, err
	}
	if err := system.CheckWrite(f, path, false); err != nil {
		return nil, err
	}
	n := f.Nodes[path]
	if n == nil {
		n = f.File(path, "", 0, 0600)
	}
	if n.Mode != 0600 || !n.RootOwnedFile() {
		return nil, fs.ErrPermission
	}
	ch := f.locks[path]
	if ch == nil {
		ch = make(chan struct{}, 1)
		f.locks[path] = ch
	}
	select {
	case ch <- struct{}{}:
		return closer(func() error {
			<-ch
			return nil
		}), nil
	default:
		return nil, system.ErrLocked
	}
}

// NewLog creates a 0640 fixture whose writer records each append.
func (f *Fake) NewLog(path string) (io.WriteCloser, error) {
	if err := f.record("NewLog", path); err != nil {
		return nil, err
	}
	if err := system.CheckWrite(f, path, false); err != nil {
		return nil, err
	}
	if _, ok := f.Nodes[path]; ok {
		return nil, fs.ErrExist
	}
	f.File(path, "", 0, 0640)
	return logFile{f, path}, nil
}

// CreateAuthorizedKeys records one seeding attempt and its developer home operations.
func (f *Fake) CreateAuthorizedKeys(ctx context.Context, u system.User, data []byte) error {
	if err := f.record("CreateAuthorizedKeys", u.Name); err != nil {
		return err
	}
	return system.SeedAuthorizedKeys(ctx, f, u, data)
}

type closer func() error

// Close releases the fixture lock.
func (c closer) Close() error { return c() }

type logFile struct {
	f    *Fake
	path string
}

// Write records the append and adds the bytes to the fixture log.
func (l logFile) Write(b []byte) (int, error) {
	if err := l.f.record("AppendLog", l.path); err != nil {
		return 0, err
	}
	l.f.Nodes[l.path].Data += string(b)
	return len(b), nil
}

// Close satisfies io.WriteCloser for the in-memory log.
func (l logFile) Close() error { return nil }

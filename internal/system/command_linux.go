//go:build linux

package system

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Query checks read admission and resolves the sshd query to its system binary.
func (s realSystem) Query(argv ...string) Result {
	if !canQuery(argv) {
		return Result{Code: -1, Err: ErrReadOnly.Error()}
	}
	if argv[0] == "sshd" {
		argv = append([]string{"/usr/sbin/sshd"}, argv[1:]...)
	}
	return s.query(argv)
}

// ExecuteContext checks root and command admission before logging and running argv.
func (realSystem) ExecuteContext(
	ctx context.Context, argv []string, timeout time.Duration,
) (Result, error) {
	if os.Geteuid() != 0 || !canExecute(argv) {
		return Result{Code: -1}, fs.ErrPermission
	}
	if argv[0] == "useradd" {
		argv = append([]string{"/usr/sbin/useradd"}, argv[1:]...)
	}
	return execute(ctx, argv, timeout, nil, captureOutput)
}

const (
	commandPath  = "/usr/sbin:/usr/bin:/sbin:/bin"
	queryTimeout = 15 * time.Second
)

var commandEnv = []string{
	"PATH=" + commandPath, "LANG=C.UTF-8", "LC_ALL=C.UTF-8",
	"DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=l",
}

type commandMode int

const (
	captureOutput commandMode = iota
	discardOutput
	developerForeground
	scriptForeground
)

func (s realSystem) withQueryContext(ctx context.Context) System {
	s.queryCtx = ctx
	return s
}

func (s realSystem) query(argv []string) Result {
	ctx := cmp.Or(s.queryCtx, context.Background())
	if err := LogCommand(ctx, argv); err != nil {
		return Result{Code: -1, Err: "could not write command log"}
	}
	return run(ctx, argv, queryTimeout, nil, captureOutput, nil)
}

func execute(
	ctx context.Context, argv []string, timeout time.Duration, stdin []byte, mode commandMode,
) (Result, error) {
	if err := LogCommand(ctx, argv); err != nil {
		return Result{Code: -1}, err
	}
	result := run(ctx, argv, timeout, stdin, mode, nil)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if result.Code != 0 {
		return result, fmt.Errorf("command exited with status %d", result.Code)
	}
	return result, nil
}

func run(
	ctx context.Context, argv []string, timeout time.Duration, stdin []byte,
	mode commandMode, streams *Streams,
) Result {
	if len(argv) == 0 || timeout <= 0 {
		return Result{Code: -1, Err: "command and positive timeout required"}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	program := argv[0]
	if !filepath.IsAbs(program) {
		program = filepath.Join("/usr/bin", program)
	}
	cmd := exec.CommandContext(ctx, program, argv[1:]...)
	if mode == developerForeground || mode == scriptForeground {
		foregroundSession(cmd)
	}
	cmd.Dir = "/"
	cmd.Env = commandEnv
	if developer := RootScriptDeveloper(ctx); mode == scriptForeground && developer != "" {
		cmd.Env = append(slices.Clip(commandEnv), "OUTPOST_DEVELOPER="+developer)
	}
	cmd.WaitDelay = time.Second
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, stderr limitedBuffer
	if streams != nil {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = streams.In, streams.Out, streams.Err
	} else if mode == captureOutput || mode == developerForeground {
		cmd.Stdout, cmd.Stderr = &out, &stderr
	}
	return commandResult(ctx, cmd.Run(), mode, &out, &stderr)
}

func foregroundSession(cmd *exec.Cmd) {
	// runuser -u keeps this session. Cancel it as a group, including foreground children.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != syscall.ESRCH {
			return err
		}
		return os.ErrProcessDone
	}
}

func commandResult(
	ctx context.Context, err error, mode commandMode, out, stderr *limitedBuffer,
) Result {
	if ctx.Err() != nil {
		return Result{Code: 124, Err: "command cancelled or timed out"}
	}
	if out.truncated || stderr.truncated {
		return Result{Code: -1, Err: "output exceeds inspection limit"}
	}
	code := 0
	if err != nil {
		exit, ok := errors.AsType[*exec.ExitError](err)
		if !ok {
			return Result{Code: -1, Err: "command could not complete"}
		}
		code = exit.ExitCode()
		if mode == scriptForeground && code < 0 {
			code = 128 + int(exit.Sys().(syscall.WaitStatus).Signal())
		}
	}
	return Result{Code: code, Out: out.buf.String(), Err: stderr.buf.String()}
}

type limitedBuffer struct {
	buf       strings.Builder
	truncated bool
}

var pipeBuffers = sync.Pool{New: func() any { return new([32 << 10]byte) }}

// Reuse os/exec's copy space across short queries. Hide ReadFrom to avoid recursion.
func (b *limitedBuffer) ReadFrom(r io.Reader) (int64, error) {
	buf := pipeBuffers.Get().(*[32 << 10]byte)
	n, err := io.CopyBuffer(struct{ io.Writer }{b}, r, buf[:])
	clear(buf[:])
	pipeBuffers.Put(buf)
	return n, err
}

// Write consumes the whole chunk and marks overflow so the child can finish writing.
func (b *limitedBuffer) Write(p []byte) (int, error) {
	count := min(len(p), InspectionLimit-b.buf.Len())
	b.buf.Write(p[:count])
	b.truncated = b.truncated || count < len(p)
	return len(p), nil
}

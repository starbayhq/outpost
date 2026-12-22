package system

import (
	"context"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

// InterruptContext cancels on SIGINT and SIGTERM. A hangup must not kill a running
// command, so SIGHUP and SIGPIPE are ignored here and in every command started later.
func InterruptContext() (context.Context, context.CancelFunc) {
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// host supplies the process facts shared by Linux and unsupported platforms.
type host struct{}

func (host) OS() string                       { return runtime.GOOS }
func (host) Now() time.Time                   { return time.Now() }
func (host) Euid() int                        { return os.Geteuid() }
func (host) Getenv(key string) (string, bool) { return os.LookupEnv(key) }

// IsTerminal checks the file descriptor underlying w.
func (host) IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && terminal(f)
}

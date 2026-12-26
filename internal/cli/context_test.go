package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

type contextFake struct {
	*systemtest.Fake
	ctx     context.Context
	queries *int
	t       *testing.T
}

func (h contextFake) WithQueryContext(ctx context.Context) system.System {
	h.ctx = ctx
	return h
}

func (h contextFake) Query(argv ...string) system.Result {
	*h.queries++
	if h.ctx == nil || h.ctx.Value(contextFake{}) == nil {
		h.t.Errorf("query without the invocation context: %q", argv)
	}
	return h.Fake.Query(argv...)
}

// Ctrl-C must also end a query that hangs before the first change.
func TestQueriesUseInvocationContext(t *testing.T) {
	for _, args := range [][]string{{"info"}, {"plan"}, {"status"}, {"doctor"}, {"apply", "--yes"}, {"upgrade", "mise"}} {
		t.Run(args[0], func(t *testing.T) {
			f, queries := systemtest.Workbench(), 0
			f.VendorHost()
			ctx := context.WithValue(t.Context(), contextFake{}, true)
			cli.RunContext(ctx, nil, args, contextFake{Fake: f, queries: &queries, t: t}, nil, io.Discard, io.Discard)
			if queries == 0 {
				t.Fatal("command made no query")
			}
		})
	}
}

type lockHost struct {
	*systemtest.Fake
	locked  func()
	query   func([]string) (system.Result, bool)
	execute func(context.Context) (system.Result, error)
	closed  chan struct{}
}

func (h *lockHost) AcquireLock(path string) (io.Closer, error) {
	lock, err := h.Fake.AcquireLock(path)
	if h.locked != nil {
		h.locked()
	}
	return closeLock{lock, h.closed}, err
}

func (h *lockHost) Query(argv ...string) system.Result {
	if h.query != nil {
		if r, ok := h.query(argv); ok {
			return r
		}
	}
	return h.Fake.Query(argv...)
}

func (h *lockHost) ExecuteContext(ctx context.Context, argv []string, d time.Duration) (system.Result, error) {
	if h.execute != nil {
		return h.execute(ctx)
	}
	return h.Fake.ExecuteContext(ctx, argv, d)
}

type closeLock struct {
	io.Closer
	closed chan struct{}
}

func (c closeLock) Close() error {
	if c.closed != nil {
		close(c.closed)
	}
	return c.Closer.Close()
}

// Equal contents are not enough. The second file is one that the extension replaces.
func TestConfigurationPathIsRevalidated(t *testing.T) {
	const link, first, second = "/etc/link.toml", "/etc/example/first.toml", "/etc/example/second.toml"
	h := &lockHost{Fake: systemtest.Workbench()}
	data := h.Nodes[paths.Config].Data
	h.File(first, data, 0, 0644)
	h.File(second, data, 0, 0644)
	h.Link(link, first)
	h.locked = func() { h.Link(link, second) }
	_, diag := scriptCLI(t, h, component(outpost.OwnedFile(second, "replaced", 0644)), 1, "apply", "--yes", "--config", link)
	if !strings.Contains(diag, "configuration changed before execution") || h.Nodes[second].Data != data {
		t.Fatal(diag, h.Nodes[second].Data)
	}
}

func TestCancelledRevalidationKeepsItsReason(t *testing.T) {
	h := &lockHost{Fake: systemtest.Workbench()}
	factory := component(job("operation"))
	scriptCLI(t, h, factory, 0, "apply", "--yes")
	ctx, stop := context.WithCancel(t.Context())
	locked := false
	h.locked = func() { locked = true }
	h.query = func(argv []string) (system.Result, bool) {
		if !locked || !slices.Equal(argv, []string{"dpkg", "--print-architecture"}) {
			return system.Result{}, false
		}
		stop()
		return system.Result{Code: 124, Err: "command cancelled or timed out"}, true
	}
	var diag bytes.Buffer
	if code := cli.RunContext(ctx, nil, []string{"run", "demo/job"}, h, nil, io.Discard, &diag, factory); code != 1 ||
		!locked || !strings.Contains(diag.String(), "context canceled") || strings.Contains(diag.String(), "platform") {
		t.Fatal(code, diag.String())
	}
}

// blockedWriter stands in for one pipe behind both streams. Setting release blocks it until that channel closes.
type blockedWriter struct {
	t       *testing.T
	release chan struct{}
	busy    sync.Mutex
	text    strings.Builder
}

func (w *blockedWriter) Write(p []byte) (int, error) {
	if !w.busy.TryLock() {
		w.t.Error("two writes at once")
		w.busy.Lock()
	}
	defer w.busy.Unlock()
	if w.release != nil {
		select {
		case <-w.release:
			time.Sleep(10 * time.Millisecond) // Leave room for a write that does not wait its turn.
		case <-time.After(5 * time.Second):
			w.t.Error("lock still held while output is blocked")
		}
	}
	return w.text.Write(p)
}

func TestWaitNoticeDoesNotHoldLock(t *testing.T) {
	h := &lockHost{Fake: systemtest.Workbench(), closed: make(chan struct{})}
	h.Package("jq", "")
	pipe := &blockedWriter{t: t}
	h.execute = func(ctx context.Context) (system.Result, error) {
		pipe.release = h.closed
		system.NotifyWait(ctx, "apt-get")
		return system.Result{Code: 124}, errors.New("fixture stopped")
	}
	code := cli.RunContext(t.Context(), nil, []string{"apply", "--yes", "--compact"}, h, nil, pipe, pipe)
	_, after, found := strings.Cut(pipe.text.String(),
		".\nWaiting for apt-get to finish. Stopping it partway could break the host.\n\n")
	if code != 1 || !found || !strings.Contains(after, "fixture stopped") {
		t.Fatal(code, pipe.text.String())
	}
}

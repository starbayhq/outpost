package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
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
	for _, args := range [][]string{{"plan"}, {"status"}, {"doctor"}, {"apply", "--yes"}, {"upgrade", "mise"}} {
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

// A terminal that accepts no output must not keep the lock after the command ended.
type blockedWriter struct {
	t       *testing.T
	release chan struct{}
	text    strings.Builder
}

func (w *blockedWriter) Write(p []byte) (int, error) {
	select {
	case <-w.release:
	case <-time.After(5 * time.Second):
		w.t.Error("lock still held while the wait notice is blocked")
	}
	return w.text.Write(p)
}

func TestWaitNoticeDoesNotHoldLock(t *testing.T) {
	h := &lockHost{Fake: systemtest.Workbench(), closed: make(chan struct{})}
	h.Package("jq", "")
	h.execute = func(ctx context.Context) (system.Result, error) {
		system.NotifyWait(ctx, "apt-get")
		return system.Result{Code: 124}, errors.New("fixture stopped")
	}
	diag := &blockedWriter{t: t, release: h.closed}
	code := cli.RunContext(t.Context(), nil, []string{"apply", "--yes"}, h, nil, io.Discard, diag)
	if text := diag.text.String(); code != 1 || !strings.Contains(text, "Waiting for apt-get to finish.") ||
		strings.Index(text, "Waiting for") > strings.Index(text, "fixture stopped") {
		t.Fatal(code, text)
	}
}

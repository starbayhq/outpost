package system

import (
	"context"
	"crypto/rand"
)

// RunID returns a random identifier for a new log or staging path.
func RunID() string { return rand.Text() }

// WithCommandLog attaches a recorder for command vectors to ctx.
func WithCommandLog(ctx context.Context, record func([]string) error) context.Context {
	return context.WithValue(ctx, commandLogKey{}, record)
}

// WithQueryContext passes cancellation and any command log to host queries.
func WithQueryContext(s System, ctx context.Context) System {
	if host, ok := s.(interface{ WithQueryContext(context.Context) System }); ok {
		return host.WithQueryContext(ctx)
	}
	return s
}

// LogCommand passes argv to the recorder attached to ctx, if any.
func LogCommand(ctx context.Context, argv []string) error {
	if record, ok := ctx.Value(commandLogKey{}).(func([]string) error); ok {
		return record(argv)
	}
	return nil
}

// WithWaitNotice attaches the function that names a step still finishing after ctx ended.
func WithWaitNotice(ctx context.Context, notify func(program string)) context.Context {
	return context.WithValue(ctx, waitNoticeKey{}, notify)
}

// NotifyWait names a program that is still finishing after ctx ended.
func NotifyWait(ctx context.Context, program string) {
	if notify, ok := ctx.Value(waitNoticeKey{}).(func(string)); ok {
		notify(program)
	}
}

type commandLogKey struct{}
type waitNoticeKey struct{}

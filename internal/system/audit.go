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
	if real, ok := s.(interface{ withQueryContext(context.Context) System }); ok {
		return real.withQueryContext(ctx)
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

type commandLogKey struct{}

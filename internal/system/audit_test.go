package system

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"
)

type contextHost struct {
	System
	ctx context.Context
}

func (contextHost) Euid() int { return 0 }

func (h contextHost) WithQueryContext(ctx context.Context) System {
	h.ctx = ctx
	return h
}

func (h contextHost) LookupUser(name string) (User, error) {
	if h.ctx == nil {
		return User{}, errors.New("lookup without the call context")
	}
	if err := LogCommand(h.ctx, []string{"getent", "passwd", name}); err != nil {
		return User{}, err
	}
	return User{}, fs.ErrNotExist
}

// Apply attaches its command log after scripts are bound, so each call must pass its own context.
func TestScriptIdentityUsesCallContext(t *testing.T) {
	var logged [][]string
	ctx := WithCommandLog(t.Context(), func(argv []string) error {
		logged = append(logged, argv)
		return nil
	})
	call := BindIdentity(contextHost{}, "/fixture", "dev", true, func(context.Context, []string) (int, error) {
		t.Error("script ran without an account")
		return 0, nil
	})
	if _, err := call(ctx); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
	if len(logged) != 1 || !slices.Equal(logged[0], []string{"getent", "passwd", "dev"}) {
		t.Fatal("account lookup missing from the command log", logged)
	}
}

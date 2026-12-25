package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// Apply locks the host, inspects the plan and asks for confirmation before applying changes.
// The caller must first validate the platform, executable and configuration.
func Apply(
	ctx context.Context, s system.System, components []resources.Component,
	w output.Writer, confirm func([]PendingRow) error,
) (err error) {
	// Blocked output must not keep the lock. Deferred calls release it first, then finish the
	// notice, then end the progress line, so the two never write at once.
	var notice sync.WaitGroup
	defer func() {
		notice.Wait()
		err = errors.Join(err, w.EndProgress())
	}()
	ctx = system.WithWaitNotice(ctx, func(program string) {
		notice.Go(func() { w.WaitNotice(program) })
	})

	lock, err := acquireLock(s)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()

	pending, err := Inspect(ctx, system.NewReadOnly(s), components, w)
	if err == nil {
		err = confirm(pending)
	}
	if err := errors.Join(err, ctx.Err()); err != nil {
		return err
	}
	path, log, err := openLog(s, w, "apply")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, log.Close()) }()
	ctx = system.WithCommandLog(ctx, output.CommandLog(log))
	return applyPending(ctx, system.WithQueryContext(s, ctx), pending, &w, path)
}

func applyPending(
	ctx context.Context, s system.System, pending []PendingRow, w *output.Writer, logPath string,
) error {
	ro := system.NewReadOnly(s)
	for _, r := range pending {
		if err := ctx.Err(); err != nil {
			return err
		}
		// An earlier resource (or the developer) may have supplied this item.
		result, err := resources.Recheck(ctx, r.Resource, ro)
		if err != nil {
			return fmt.Errorf("%s: %s %w", r.ID(), result.Message, err)
		}
		if !result.Pending {
			label := "present"
			if result.Waiting {
				if err := w.EndProgress(); err != nil {
					return err
				}
				label = "waiting"
			} else if w.Compact {
				continue
			}
			if err := w.Row(label, detail(r.ID(), result.Message)); err != nil {
				return err
			}
			continue
		}
		if err := r.CheckChanges(result); err != nil {
			return fmt.Errorf("%s: %w", r.ID(), err)
		}
		// Rechecking and printing progress can both block. File writes have no context.
		script, ok := r.Resource.(*resources.Script)
		if err := errors.Join(w.Applying(r.ID(), ok && script.Kind == "setup"), ctx.Err()); err != nil {
			return err
		}
		if err := resources.ApplyPlanned(ctx, s, r.Resource, r.Inspection); err != nil {
			if errors.Is(err, resources.ErrCreationConflict) {
				return fmt.Errorf("%s: %w", r.ID(), resources.ErrCreationConflict)
			}
			return fmt.Errorf("%s: %w. See %s", r.ID(), err, logPath)
		}
	}
	return ctx.Err()
}

func acquireLock(s system.System) (io.Closer, error) {
	if err := system.TrustedDirectory(s, paths.Logs, true); err != nil {
		return nil, err
	}
	if err := s.MkdirAll(paths.StateDir, 0755); err != nil {
		return nil, err
	}
	lock, err := s.AcquireLock(paths.ApplyLock)
	if errors.Is(err, system.ErrLocked) {
		return nil, apperr.New(apperr.Locked,
			"Another apply, upgrade or run holds the lock. Wait for it to finish.")
	}
	return lock, err
}

func openLog(s system.System, w output.Writer, kind string) (string, io.WriteCloser, error) {
	if err := s.MkdirAll(paths.Logs, 0755); err != nil {
		return "", nil, err
	}
	stamp := s.Now().UTC().Format("20060102T150405Z")
	path := filepath.Join(paths.Logs, kind+"-"+stamp+"-"+system.RunID()+".log")
	log, err := s.NewLog(path)
	if err != nil {
		return "", nil, err
	}
	if err := w.Text("Command log: " + path); err != nil {
		return "", nil, errors.Join(err, log.Close())
	}
	return path, log, nil
}

package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// Run executes a bound operation under the apply lock and records its result.
// It validates the prior attempt and calls revalidate under the lock before opening the log.
func Run(
	ctx context.Context, s system.System, op *resources.Script, w output.Writer, revalidate func() error,
) (err error) {
	lock, err := acquireLock(s)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()

	_, _, err = op.LastAttempt(s)
	if err == nil {
		err = revalidate()
	}
	if err := errors.Join(err, ctx.Err()); err != nil {
		return err
	}
	_, log, err := openLog(s, w, "run")
	if err != nil {
		return err
	}
	ctx = system.WithCommandLog(ctx, output.CommandLog(log))
	return run(ctx, s, op, log)
}

func run(ctx context.Context, s system.System, op *resources.Script, log io.WriteCloser) error {
	start := s.Now().UTC().Format(time.RFC3339)
	record := func(exit string) error {
		_, err := s.Lstat(op.AttemptPath())
		return s.WriteFileAtomic(op.AttemptPath(), []byte(start+" "+exit+"\n"), 0644, err == nil)
	}
	_, err := fmt.Fprintf(log, "start %s %s\n", start, op.ID())
	if err == nil {
		err = record("-")
	}
	if err != nil {
		return errors.Join(err, log.Close())
	}
	code, runErr := op.Run(ctx, s)
	var detail string
	if code < 0 || code > 255 || code == 0 && runErr != nil {
		code, detail = 1, " (no child result)"
	}
	_, writeErr := fmt.Fprintf(log, "exit %d%s\n", code, detail)
	closeErr := log.Close()
	recordErr := record(fmt.Sprint(code))
	if err := errors.Join(writeErr, closeErr, recordErr); err != nil {
		return fmt.Errorf("%s result %d%s, could not finish recording the attempt: %w",
			op.ID(), code, detail, errors.Join(err, runErr))
	}
	if runErr != nil {
		return apperr.New(code, op.ID()+": "+runErr.Error())
	}
	return nil
}

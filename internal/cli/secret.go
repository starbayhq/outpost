package cli

import (
	"context"
	"errors"
	"io"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

func storeSecret(
	ctx context.Context, s system.System, in io.Reader, w output.Writer, o options,
) error {
	const limit = 1 << 20
	if in == nil {
		return usage("No secret on standard input.")
	}
	data, err := io.ReadAll(io.LimitReader(in, limit+1))
	if cancelled := ctx.Err(); cancelled != nil {
		return cancelled
	}
	if err != nil {
		return errors.New("could not read secret from standard input")
	}
	if len(data) == 0 {
		return usage("No secret on standard input.")
	}
	if len(data) > limit {
		return usage("Secret input must be 1 byte to 1 MiB.")
	}
	if err := o.machine.check(system.NewReadOnly(s)); err != nil {
		return err
	}
	name := o.operand
	if err := s.MkdirAll(paths.Secrets, 0755); err != nil {
		return errors.New("could not prepare the secret directory")
	}
	path := paths.Secrets + "/" + name
	_, err = s.Lstat(path)
	if err = s.WriteFileAtomic(path, data, 0600, err == nil); err != nil {
		return errors.New("could not store the secret at " + path)
	}
	return w.Text("Stored secret " + name + ".")
}

package cli

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// The ID binds a review to the pending changes, independent of terminal formatting.
func planID(s system.System, m *machine, cfg config.Config, pending []engine.PendingRow) (string, error) {
	image, ok := s.(interface{ ExecutableSHA256() ([]byte, error) })
	if !ok {
		return "", system.ErrUnsupported
	}
	sum, err := image.ExecutableSHA256()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "%x %#v\n", sum, cfg)
	if m != nil {
		fmt.Fprintf(h, "%q %q\n", m.name, m.id)
	}
	for _, row := range pending {
		fmt.Fprintf(h, "%q %t %t %q\n", row.ID(), row.CreateOnly, row.Replaces, row.Message)
		if a, ok := row.Resource.(*resources.Account); ok {
			h.Write(a.SeedDigest[:])
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func terminalPair(s system.Facts, in io.Reader, out io.Writer) bool {
	// A terminal input file implements both stream interfaces.
	input, ok := in.(io.Writer)
	return ok && s.IsTerminal(input) && s.IsTerminal(out)
}

func confirm(
	ctx context.Context, s system.Facts, in io.Reader, out io.Writer, w output.Writer, filesOnly bool,
) error {
	prompt, next := "Apply these changes? [y/N]", " plan, then run apply --yes"
	if filesOnly {
		prompt, next = "Apply files only? [y/N]", " plan --json, then run apply --files-only --yes --expect-plan ID"
	}
	if !terminalPair(s, in, out) {
		return errors.New("confirmation requires a terminal. Review " + paths.Command + next)
	}
	if err := w.Prompt(prompt); err != nil {
		return err
	}
	answer := make(chan bool, 1)
	go func() {
		line, err := bufio.NewReader(confirmationInput{in}).ReadString('\n')
		v := strings.ToLower(strings.TrimSpace(line))
		answer <- err == nil && (v == "y" || v == "yes")
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case ok := <-answer:
		if !ok {
			return errors.New("changes were declined")
		}
		return nil
	}
}

type confirmationInput struct{ source io.Reader }

// Read caps each request at one byte so setup actions receive everything after the newline.
func (in confirmationInput) Read(p []byte) (int, error) {
	return in.source.Read(p[:min(len(p), 1)])
}

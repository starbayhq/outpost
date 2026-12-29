package resources

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/system"
)

// ErrCreationConflict reports a planned creation that now needs replacement.
var ErrCreationConflict = errors.New("a file now exists where the plan showed a creation. Run plan again.")

// Validation checks an installed candidate before publishing the same bytes.
type Validation struct {
	Candidate string                   // Absolute path of a matching owned file.
	Command   []string                 // Fixed root vector including Candidate.
	Summary   string                   // Public description of the change.
	Before    func(system.Facts) error // Optional read-only prerequisite at apply.
}

// RootFile publishes a root-owned file under trusted directories. By default the parent
// must exist and an occupied path is preserved.
type RootFile struct {
	// Path is the clean absolute destination.
	Path string
	// Content holds the exact bytes to publish.
	Content string
	// Mode defaults to 0644 and may use any bits in 0755.
	Mode fs.FileMode
	// Replace allows missing parents to be created and eligible files to be updated.
	// An eligible file is regular, owned by root:root, and has a single link.
	Replace bool
	// JobHelper opts the fixed job command into read-only discovery.
	JobHelper bool
	// Capabilities describe the exact helper bytes supplied by this build.
	Capabilities []string
	// Validation runs before publication for a validated owned file.
	Validation *Validation
	// Then lists the root commands to run in order after a successful write.
	Then [][]string
}

// ID identifies the file by its destination.
func (r RootFile) ID() string { return "root-file:" + r.Path }

func (r RootFile) FilePaths() []string { return []string{r.Path} }

// Vectors declares the follow-up commands for root execution.
func (r RootFile) Vectors() ([][]string, [][]string) {
	if r.Validation != nil {
		return append([][]string{r.Validation.Command}, r.Then...), nil
	}
	return r.Then, nil
}

// Inspect reports absent files and eligible replacements as pending. The plan explains
// whether an existing entry matches or will be left alone.
func (r RootFile) Inspect(f system.Facts) (bool, string, error) {
	result, err := Describe(context.Background(), r, f)
	return result.Pending, result.Message, err
}

// SkipIfOccupied reports whether the file is present and gives a skip reason for a foreign entry.
func (r RootFile) SkipIfOccupied(f system.Facts) (present bool, reason string, err error) {
	state, _, err := r.inspect(f)
	if state == occupied || errors.Is(err, system.ErrInspectionLimit) {
		return true, r.Path + " is occupied; left unchanged. Skipping dependent resources.", nil
	}
	return err == nil && state != absent, "", err
}

// Apply publishes the file and runs its follow-ups. Replacement requires a fresh
// inspection so a matching or ineligible file can be skipped.
func (r RootFile) Apply(ctx context.Context, s system.System) error {
	state := absent
	if r.Replace {
		var err error
		if state, _, err = r.inspect(s); err != nil || state != absent && state != drift {
			return err
		}
	}
	if v := r.Validation; v != nil {
		if v.Before != nil {
			if err := v.Before(system.NewReadOnly(s)); err != nil {
				return err
			}
		}
		candidate := RootFile{Path: v.Candidate, Content: r.Content, Mode: r.Mode, Replace: true}
		if match, _, err := candidate.inspect(s); err != nil || match != exact {
			return fmt.Errorf("missing, unsafe or different validation candidate %s", v.Candidate)
		}
		if err := Command(ctx, s, time.Minute, "validation", v.Command); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return r.publish(ctx, s, state)
}

func (r RootFile) mode() fs.FileMode { return cmp.Or(r.Mode, 0644) }

func (r RootFile) change(action string) string {
	msg := fmt.Sprintf("%s %s (root:root %04o)", action, r.Path, r.mode())
	if v := r.Validation; v != nil {
		msg += " after validating with " + output.QuoteCommand(v.Command) + ". " + v.Summary
	}
	for _, a := range r.Then {
		if r.Replace {
			msg += ", then run " + output.QuoteCommand(a)
		} else {
			msg += ", then run " + strings.Join(a, " ")
		}
	}
	return msg + "."
}

type fileMatch uint8

type fileChange struct {
	path  string
	state fileMatch
}

func (i Inspection) checkFile(path string, state fileMatch) error {
	if slices.Contains(i.files, fileChange{path, state}) {
		return nil
	}
	if state == drift {
		return ErrCreationConflict
	}
	// A setup can be pending solely because of its check, with no file writes.
	if i.ScriptKind != "" || i.Replaces {
		return fmt.Errorf("the plan did not include creating %s. Run plan again.", path)
	}
	return nil
}

const (
	exact fileMatch = iota
	absent
	drift
	occupied
)

func (r RootFile) inspect(f system.Facts) (fileMatch, string, error) {
	if !system.ValidTarget(r.Path) || r.mode()&^0755 != 0 {
		return exact, r.Path, fs.ErrInvalid
	}
	if len(r.Content) > system.InspectionLimit {
		return exact, r.Path, errors.New("desired file exceeds inspection limit")
	}
	if slices.ContainsFunc(r.Then, func(argv []string) bool { return len(argv) == 0 || argv[0] == "" }) {
		return exact, r.Path, errors.New("empty follow-up command")
	}
	if v := r.Validation; v != nil && (v.Candidate == r.Path || !system.ValidTarget(v.Candidate) ||
		len(v.Command) < 2 || !system.ValidTarget(v.Command[0]) || !slices.Contains(v.Command[1:], v.Candidate)) {
		return exact, r.Path, errors.New("invalid validation command or candidate path")
	}
	if err := system.TrustedDirectory(f, filepath.Dir(r.Path), r.Replace); err != nil {
		return exact, r.Path, err
	}
	info, err := f.Lstat(r.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return absent, r.change("Create"), nil
	case err != nil:
		return exact, r.Path, err
	case info.RootOwnedFile() && (r.Replace || info.Mode.Perm()&0022 == 0):
		if r.Replace && info.Mode != r.mode() {
			return drift, r.change("Replace"), nil
		}
		data, err := f.ReadFile(r.Path)
		if r.Replace && errors.Is(err, system.ErrInspectionLimit) {
			return drift, r.change("Replace"), nil
		}
		if err != nil || string(data) == r.Content {
			message := r.Path + " is present."
			if v := r.Validation; v != nil && err == nil {
				message += " " + v.Summary + "."
			}
			return exact, message, err
		}
		if r.Replace {
			return drift, r.change("Replace"), nil
		}
	}
	if r.Validation != nil {
		return occupied, r.Path, errors.New("refusing an occupied validation destination")
	}
	return occupied, r.Path + " is occupied; left unchanged.", nil
}

func (r RootFile) publish(ctx context.Context, s system.System, state fileMatch) error {
	if plan, ok := ctx.Value(reviewKey{}).(*Inspection); ok {
		if err := plan.checkFile(r.Path, state); err != nil {
			return err
		}
	}
	if dir := filepath.Dir(r.Path); r.Replace && state == absent && dir != "/" {
		if err := s.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	if err := s.WriteFileAtomic(r.Path, []byte(r.Content), r.mode(), state == drift); err != nil {
		if state == absent && errors.Is(err, fs.ErrExist) {
			return ErrCreationConflict
		}
		if state == drift && errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s is missing and the plan did not include creating it. Run plan again", r.Path)
		}
		return err
	}
	for i, argv := range r.Then {
		step := "follow-up"
		if len(argv) != 0 && !r.Replace {
			step = argv[0]
		}
		if err := Command(ctx, s, time.Minute, step, argv); err != nil {
			if !r.Replace && len(r.Then) == 1 {
				return fmt.Errorf("%s is in place, but %w. Run %s as root by hand",
					r.Path, err, strings.Join(argv, " "))
			}
			var remaining []string
			for _, followUp := range r.Then[i:] {
				remaining = append(remaining, output.QuoteCommand(followUp))
			}
			return fmt.Errorf("%s is in place, but %w. Run these remaining vectors as root in order: [%s]",
				r.Path, err, strings.Join(remaining, " "))
		}
	}
	return nil
}

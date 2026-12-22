package resources

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

// Script declares the executable files, identity and checks for one compiled extension action.
// BindScript qualifies its name and binds a copy for the current invocation.
type Script struct {
	// Kind is setup, operation or check.
	Kind string
	// Name is local to the component until binding qualifies it.
	Name string
	// Summary describes the action in the plan.
	Summary string
	// Body contains the executable bytes, starting with the interpreter line.
	Body string
	// As selects the root or developer identity.
	As string
	// Check contains the companion probe. Setup requires one and operations may supply one.
	Check string
	// Timeout bounds each action or check call.
	Timeout time.Duration
	// Effect describes the operation body only. A run also records the attempt.
	Effect string
	// Stdin and Output describe the streams, including any sensitive output.
	Stdin, Output string
	// Prerequisites and Verify describe what to check before and after a run.
	Prerequisites, Verify string
	*scriptBinding
}

// ID returns the declaration's name, qualified by the component after binding.
func (s Script) ID() string { return s.Name }

// SameDeclaration compares the compiled fields independently of their invocation bindings.
func (s Script) SameDeclaration(other Script) bool {
	s.scriptBinding = other.scriptBinding
	return s == other
}

// BindScript validates a declaration and binds a copy with its enclosing guards.
// A non-nil catalog requires a match with the validated zero-config declaration.
// It returns nil without an error for other resource types.
func BindScript(
	r Resource, component string, ctx context.Context, command, newDeveloper string,
	declared map[string]*Script,
) (*Script, error) {
	var guards []guard
	for w, ok := r.(skipped); ok; w, ok = r.(skipped) {
		if w.check == nil {
			return nil, fmt.Errorf("missing guard in component %q", component)
		}
		guards = append(guards, w.guard)
		r = w.Resource
	}
	if r == nil {
		return nil, fmt.Errorf("missing resource in component %q", component)
	}
	if p, ok := r.(*Script); ok {
		if p == nil {
			return nil, fmt.Errorf("missing script in component %q", component)
		}
		r = *p
	}
	declaration, ok := r.(Script)
	if !ok {
		return nil, nil
	}
	s := declaration // Only scripts need a bound copy.
	s.Name = component + "/" + s.Name
	s.scriptBinding = &scriptBinding{
		ctx: ctx, command: command, newDeveloper: newDeveloper, guards: guards,
	}
	// Reuse immutable files only for an exact match. Guards and calls belong to this pass.
	if prior := declared[s.Name]; prior != nil && prior.SameDeclaration(s) {
		s.files = prior.files
		return &s, nil
	}
	if problem := declaration.declarationProblem(component); problem != "" {
		return nil, fmt.Errorf("invalid script %q: %s", s.Name, problem)
	}
	if declared != nil {
		return nil, fmt.Errorf("Script differs from its compile-time declaration: %s", s.Name)
	}
	path := paths.Scripts + "/" + s.Name
	if s.Kind == "check" {
		path += ".check"
	}
	body := RootFile{Path: path, Content: s.Body, Mode: 0755, Replace: true}
	if s.Check == "" {
		s.files = []RootFile{body}
	} else {
		s.files = []RootFile{body, {Path: path + ".check", Content: s.Check, Mode: 0755, Replace: true}}
	}
	return &s, nil
}

// BindCalls obtains the authorized action and probe calls for this invocation.
// Only the action receives the caller's streams.
func (s Script) BindCalls(
	b system.ScriptBinder, developer string, streams *system.Streams, action, probe bool,
) {
	bind := func(path string, streams *system.Streams) system.ScriptCall {
		if s.As == "root" {
			return system.BindRootScript(b, path, developer, s.Timeout, streams)
		}
		return b.BindScript(path, developer, s.Timeout, streams)
	}
	if action {
		s.action = bind(s.files[0].Path, streams)
	}
	if probe && (s.Check != "" || s.Kind == "check") {
		s.probe = bind(s.files[len(s.files)-1].Path, nil)
	}
}

// Inspect describes the files, setup work and status attention for the bound command.
func (s Script) Inspect(f system.Facts) (bool, string, error) {
	result, err := s.describe(f)
	return result.Pending || result.Attention, result.Message, err
}

// Attention reports whether the most recent status inspection found no actionable work.
// It distinguishes status-only attention when Inspect returned true.
func (s Script) Attention() bool { return s.command == "status" && !s.applyPending }

// Recheck inspects a pending item with the apply context, including its command log for probes.
func Recheck(ctx context.Context, r Resource, f system.Facts) (Inspection, error) {
	if s, ok := r.(*Script); ok {
		return s.evaluate(ctx, f, nil)
	}
	return Describe(ctx, r, f)
}

// Apply publishes declared files and runs setup when its check is unmet.
func (s Script) Apply(ctx context.Context, host system.System) error {
	_, err := s.Run(ctx, host)
	return err
}

// Run rechecks the files and returns the action's exit code. A named operation requires
// exact files. During apply, files may be published and a successful setup must pass its check.
func (s Script) Run(ctx context.Context, host system.System) (int, error) {
	publish := func(file RootFile, state fileMatch) error { return file.publish(ctx, host, state) }
	result, err := s.evaluate(ctx, system.NewReadOnly(host), publish)
	if err != nil {
		return -1, err
	}
	if s.command != "run" && (s.Kind != "setup" || !(result.Pending || result.Attention)) {
		return 0, nil
	}
	if s.action == nil {
		return -1, system.ErrReadOnly
	}
	code, err := s.action(ctx)
	if ctx.Err() != nil {
		return 124, ctx.Err()
	}
	if code != 0 && err == nil {
		err = fmt.Errorf("script exited with status %d", code)
	}
	if err == nil && s.Kind == "setup" {
		var health string
		health, err = s.check(ctx, true)
		if err == nil && health != "healthy" {
			err = errors.New("setup postcheck did not pass")
		}
	}
	return code, err
}

// AttemptPath returns the last-attempt record path for the bound operation.
func (s Script) AttemptPath() string {
	return paths.StateDir + "/last-" + strings.Replace(s.Name, "/", ".", 1)
}

// Attempt is the validated last operation record. An empty start means never run.
// A start without an exit code means the attempt is incomplete.
type Attempt struct {
	Started  string `json:"started,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	source   system.File
}

// LastAttempt reads the operation's start and exit record. The bool flags an incomplete
// or unsuccessful attempt. An operation without a record reports "never".
func (s Script) LastAttempt(f system.Facts) (string, bool, error) {
	last, err := s.readAttempt(f)
	text, failed := last.describe()
	return text, failed, err
}

func (a *Attempt) describe() (string, bool) {
	switch {
	case a == nil:
		return "", false
	case a.Started == "":
		return "never", false
	case a.ExitCode == nil:
		return a.Started + " (no exit recorded)", true
	default:
		return a.Started + " exit=" + strconv.Itoa(*a.ExitCode), *a.ExitCode != 0
	}
}

func (s Script) readAttempt(f system.Facts) (*Attempt, error) {
	if err := system.TrustedDirectory(f, paths.StateDir, true); err != nil {
		return nil, err
	}
	path := s.AttemptPath()
	node, err := f.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Attempt{}, nil
	}
	if err != nil || !node.RootOwnedFile() || node.Mode != 0644 {
		return nil, errors.New("unsafe last-attempt file")
	}
	data, err := f.ReadFile(path)
	if err != nil {
		return nil, err
	}
	last, err := parseAttempt(string(data))
	if err == nil {
		last.source = node
	}
	return last, err
}

type scriptBinding struct {
	ctx           context.Context
	action, probe system.ScriptCall
	command       string
	newDeveloper  string
	applyPending  bool
	files         []RootFile
	guards        []guard
}

// Identify the field without echoing script bytes or operation notes.
func (s Script) declarationProblem(component string) string {
	printable := func(text string) bool {
		return strings.TrimSpace(text) != "" && !strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) })
	}
	switch {
	case !paths.ValidName(component) || !paths.ValidName(s.Name):
		return "component and script Name must each match [a-z0-9][a-z0-9-]{0,62}"
	case !slices.Contains([]string{"setup", "operation", "check"}, s.Kind):
		return "Kind must be setup, operation or check"
	case s.As != "root" && s.As != "developer":
		return "As must be root or developer"
	case s.Timeout <= 0:
		return "Timeout must be positive"
	case !printable(s.Summary):
		return "Summary must be one nonempty printable line"
	case s.Kind == "setup" && s.Check == "":
		return "setup requires a Check"
	case s.Kind == "check" && s.Check != "":
		return "a check uses Body as its probe, so leave Check empty"
	case !validScriptBody(s.Body):
		return "Body needs a system interpreter shebang, no NUL bytes and a size of at most 8 MiB"
	case s.Check != "" && !validScriptBody(s.Check):
		return "Check needs a system interpreter shebang, no NUL bytes and a size of at most 8 MiB"
	case s.Effect != "" && (s.Kind != "operation" ||
		!slices.Contains([]string{"read-only", "changes", "destructive", "unknown"}, s.Effect)):
		return "only an operation accepts Effect (read-only, changes, destructive or unknown)"
	}
	for _, note := range []struct{ field, text string }{
		{"Stdin", s.Stdin}, {"Output", s.Output}, {"Prerequisites", s.Prerequisites}, {"Verify", s.Verify},
	} {
		if note.text != "" && (s.Kind != "operation" || !printable(note.text)) {
			return note.field + " must be one printable line on an operation"
		}
	}
	return ""
}

var interpreter = regexp.MustCompile(`^#![ \t]*/(?:usr/)?bin/([[:alnum:]_+.-]+)(?:[ \t]+[^\r\n]*)?$`)

func validScriptBody(body string) bool {
	line, _, _ := strings.Cut(body, "\n")
	match := interpreter.FindStringSubmatch(line)
	return len(match) > 0 && !slices.Contains([]string{".", "..", "env", "gnuenv"}, match[1]) &&
		!strings.ContainsRune(body, 0) && len(body) <= system.InspectionLimit
}

func (s Script) describe(f system.Facts) (Inspection, error) {
	// Filter free text before appending the generated file, probe and attempt fields.
	// A key or header in the summary could otherwise mask the rest of the line.
	s.Summary = output.Redact(s.Summary)
	// Read the attempt before the probe. A concurrent run can publish an identical
	// timestamp and exit code, so compare the file itself after the probe.
	operation := s.scriptBinding != nil && s.command == "status" && s.Kind == "operation"
	var attempt *Attempt
	var attemptErr error
	if operation && s.Check != "" {
		attempt, attemptErr = s.readAttempt(f)
	}
	result, err := s.evaluate(nil, f, nil)
	result.ScriptKind, result.As = s.Kind, s.As
	if err == nil && operation {
		if result.Check == "" {
			// Without a probe, report the latest attempt after checking guards and files.
			attempt, attemptErr = s.readAttempt(f)
		}
		if attemptErr != nil {
			return result, attemptErr
		}
		if result.Check != "" {
			now, err := f.Lstat(s.AttemptPath())
			if now != attempt.source || err != nil && !errors.Is(err, fs.ErrNotExist) {
				result.Message = "Operation changed during inspection. Run status again."
				result.Check = ""
				return result, errors.New("cannot pair the check with the latest attempt")
			}
		}
		result.Last = attempt
		last, failed := result.Last.describe()
		result.Message += "  last=" + last
		if failed && !result.Pending {
			// A guard can prevent inspection without setting attention.
			result.HistoryOnly = result.Last.ExitCode != nil && !result.Attention && !result.Skipped && !result.Waiting
			result.Attention = true
		}
		return result, err
	}
	return result, err
}

// Only Run supplies a publisher. A named operation must already have exact files.
type filePublisher func(RootFile, fileMatch) error

func (s Script) evaluate(
	ctx context.Context, f system.Facts, publish filePublisher,
) (Inspection, error) {
	if s.scriptBinding == nil {
		return Inspection{}, fs.ErrInvalid
	}
	filesOnly := ctx != nil && s.command == "apply" && s.action == nil
	if ctx == nil {
		ctx = s.ctx
	}
	s.applyPending = false
	for _, g := range s.guards {
		reason, err := g.check(f)
		if ctx.Err() != nil {
			return Inspection{}, ctx.Err()
		}
		if reason != "" || err != nil {
			if s.command == "run" && err == nil {
				err = errors.New(reason)
			}
			return Inspection{Message: output.Redact(reason), Waiting: g.waiting, Skipped: err == nil && !g.waiting}, err
		}
	}
	files, err := s.prepareFiles(f, publish)
	result := Inspection{Preserved: files.blocked, Message: fmt.Sprintf("%s (%s, %s, %s)", s.Summary, s.Kind, s.As, s.Timeout) +
		files.detail}
	if err != nil {
		return result, err
	}
	status, setup := s.command == "status", s.Kind == "setup"
	if files.blocked && !status && setup {
		return result, errors.New("setup path is occupied")
	}
	pending, attention := len(files.pending) > 0, files.blocked
	if setup || status && (s.Check != "" || s.Kind == "check") {
		health, err := s.check(ctx, files.checkReady)
		if err != nil {
			return result, err
		}
		result.Check = health
		result.Message += "  check=" + health
		if filesOnly && setup && files.checkReady && health != "healthy" {
			return result, errors.New("--files-only blocked a failed or unavailable setup check. Files already written remain. Review plan and status")
		}
		if publish != nil && health == "unavailable" {
			return result, errors.New("setup check unavailable")
		}
		attention = attention || health != "healthy"
		pending = pending || setup && health == "unhealthy"
		if setup && !pending && !files.blocked && health == "unavailable" && s.As == "developer" && s.newDeveloper != "" {
			// A disabled probe alone says nothing about account existence.
			_, err := f.LookupUser(s.newDeveloper)
			pending = errors.Is(err, fs.ErrNotExist)
		}
	}
	// Keep the review text identical across modes. The plan ID covers this message.
	const setupHint = "  standard apply may run setup if the check is unmet"
	if pending && !status && setup {
		result.Message += setupHint
	}
	result.Pending = pending && !files.blocked
	result.files = files.pending
	result.CreateOnly = !files.replaces
	result.Replaces = result.Pending && !result.CreateOnly
	result.Attention = status && attention && !result.Pending
	if !status && len(files.pending) == len(s.files) && result.CreateOnly {
		result.Brief = fmt.Sprintf("Install %s (%s)  %s", s.Kind, s.As, s.Summary)
		if setup {
			result.Brief += setupHint
		}
	}
	s.applyPending = result.Pending
	return result, nil
}

type scriptFiles struct {
	detail     string
	pending    []fileChange
	replaces   bool
	blocked    bool
	checkReady bool
}

func (s Script) prepareFiles(f system.Facts, publish filePublisher) (scriptFiles, error) {
	var files scriptFiles
	for _, file := range s.files {
		state, detail, err := file.inspect(f)
		if s.command == "run" && (err != nil || state != exact) {
			return files, fmt.Errorf("%s (run apply first)", strings.TrimSuffix(detail, "."))
		}
		if err != nil {
			return files, err
		}
		// The companion check is the last file. A standalone check is the only file.
		files.checkReady = state == exact
		if files.checkReady {
			continue
		}
		files.detail += "  " + strings.TrimSuffix(detail, ".")
		switch {
		case state == occupied:
			files.blocked = true
		case publish == nil:
			files.pending = append(files.pending, fileChange{file.Path, state})
			files.replaces = files.replaces || state == drift
		default:
			if err := publish(file, state); err != nil {
				return files, err
			}
			files.checkReady = true
		}
	}
	return files, nil
}

func (s Script) check(ctx context.Context, ready bool) (string, error) {
	if !ready || s.probe == nil {
		return "unavailable", nil
	}
	code, err := s.probe(ctx)
	if errors.Is(err, system.ErrReadOnly) {
		return "unavailable", nil
	}
	if err != nil {
		return "", err
	}
	if code < 0 || code > 1 {
		return "", fmt.Errorf("check failed with status %d", code)
	}
	return []string{"healthy", "unhealthy"}[code], nil
}

func parseAttempt(data string) (*Attempt, error) {
	line, newline := strings.CutSuffix(data, "\n")
	start, exit, space := strings.Cut(line, " ")
	stamp, timeErr := time.Parse(time.RFC3339, start)
	code, exitErr := strconv.Atoi(exit)
	validExit := exit == "-" || exitErr == nil && code >= 0 && code <= 255 && exit == strconv.Itoa(code)
	if !newline || !space || timeErr != nil || start != stamp.UTC().Format(time.RFC3339) || !validExit {
		return nil, errors.New("invalid last-attempt record")
	}
	if exit == "-" {
		return &Attempt{Started: start}, nil
	}
	return &Attempt{Started: start, ExitCode: &code}, nil
}

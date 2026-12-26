//go:build linux

package system

import (
	"cmp"
	"context"
	"io/fs"
	"slices"
	"time"

	"github.com/starbayhq/outpost/internal/distro"
)

// DevExecute runs a declared vector as the current developer in a separate process group.
func (s realSystem) DevExecute(
	ctx context.Context, u User, a []string, timeout time.Duration,
) (Result, error) {
	argv := DeveloperVector(u, a)
	if argv == nil || s.Euid() != 0 || !s.developer(u) {
		return Result{Code: -1}, fs.ErrPermission
	}
	return execute(ctx, argv, timeout, nil, foreground)
}

// BindScript connects a compiled path to the Linux runner. Nil streams select a silent probe.
func (s realSystem) BindScript(
	path, developer string, timeout time.Duration, streams *Streams,
) ScriptCall {
	start := func(ctx context.Context, argv []string) (int, error) {
		return run(ctx, argv, timeout, nil, scriptForeground, streams).Code, nil
	}
	return BindIdentity(s, path, developer, streams != nil, start)
}

// DevQuery checks the current account and inspects its home using GNU coreutils.
func (s realSystem) DevQuery(u User, a ...string) Result {
	if !AllowsDeveloperQuery(u, a) || !s.developer(u) {
		return Result{Code: -1, Err: "developer path or identity unavailable"}
	}
	return s.query(homeArgv(u, a, s.Euid() == 0))
}

func (s realSystem) ListDeveloperJobs(u User) Result {
	argv := developerArgv(u, []string{JobHelper, "list", "--json"}, s.Euid() == 0)
	if argv == nil || !s.developer(u) {
		return Result{Code: -1}
	}
	result, err := execute(cmp.Or(s.queryCtx, context.Background()), argv, queryTimeout, nil, foreground)
	if err != nil {
		return Result{Code: -1}
	}
	return result
}

// DevRun checks root and the current developer before running a fixed home operation.
func (s realSystem) DevRun(ctx context.Context, u User, stdin []byte, a ...string) error {
	if !AllowsDeveloperWrite(u, a, stdin) || s.Euid() != 0 || !s.developer(u) {
		return fs.ErrPermission
	}
	_, err := execute(ctx, homeArgv(u, a, s.Euid() == 0), queryTimeout, stdin, discardOutput)
	return err
}

// CreateAuthorizedKeys seeds the new directory through developer commands.
func (s realSystem) CreateAuthorizedKeys(ctx context.Context, u User, data []byte) error {
	return SeedAuthorizedKeys(ctx, s, u, data)
}

func (s realSystem) developer(u User) bool {
	if !homePath(u, u.Home) || (s.Euid() != 0 && s.Euid() != u.UID) {
		return false
	}
	actual, err := s.LookupUser(u.Name)
	return err == nil && actual == u
}

func homeArgv(u User, a []string, asRoot bool) []string {
	program := []string{distro.GNUCoreutils + a[0]}
	if !asRoot {
		return slices.Concat(program, a[1:])
	}
	return slices.Concat(developerEnvPrefix(u, true), []string{"PATH=" + commandPath}, developerVars(u), program, a[1:])
}

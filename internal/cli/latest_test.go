package cli_test

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

type releaseHost struct {
	*systemtest.Fake
	response string
	lookups  []string
}

func (h *releaseHost) ReleaseMetadata(_ context.Context, name string) ([]byte, error) {
	h.lookups = append(h.lookups, name)
	if h.response == "" {
		return nil, errors.New("offline")
	}
	return []byte(h.response), nil
}

func githubRelease(tag, url, digest string) string {
	return fmt.Sprintf(`{"tag_name":%q,"draft":false,"prerelease":false,"assets":[{"name":%q,"state":"uploaded","browser_download_url":%q,"digest":"sha256:%s"}]}`, tag, path.Base(url), url, digest)
}

const rexCommit = "0123456789abcdef0123456789abcdef01234567"

func rexFeed(version, arch, url, digest string) string {
	return fmt.Sprintf(`{"schemaVersion":1,"product":"rex","channel":"stable","version":%q,"commit":%q,"artifacts":[{"os":"linux","arch":%q,"filename":%q,"downloadUrl":%q,"sha256":%q}]}`,
		version, rexCommit, arch, path.Base(url), url, digest)
}

func TestLatestUpgrade(t *testing.T) {
	for _, tool := range []string{"codex", "gh", "mise", "rex", "tree-sitter"} {
		for _, arch := range []string{"amd64", "arm64"} {
			t.Run(tool+"/"+arch, func(t *testing.T) {
				f := &releaseHost{Fake: upgradeHost()}
				f.Script(system.Result{Out: arch}, "dpkg", "--print-architecture")
				cfg := config.Config{Codex: true}
				seed, ok := components.WorkbenchTool(cfg, tool)
				if !ok {
					t.Fatal(tool)
				}
				asset, _ := system.ToolAsset(seed, arch)
				const next = "9000.10.0"
				digest := strings.Repeat("ab", 32)
				url := strings.ReplaceAll(asset.URL, seed.Version, next)
				tag := "v" + next
				if tool == "codex" {
					tag = "rust-" + tag
				}
				f.response = githubRelease(tag, url, digest)
				if tool == "rex" {
					url = "https://blob.superlogical.com/download/rex/stable/" + rexCommit + "/rex-linux-" + arch + ".tar.gz"
					f.response = rexFeed(next, arch, url, digest)
				}
				var link, from, to string
				for name, member := range asset.Launchers {
					link = "/usr/local/bin/" + name
					from = "/opt/outpost/" + tool + "-" + seed.Version + "/" + member
					to = strings.ReplaceAll(from, seed.Version, next)
				}
				f.File(from, "original", 0, 0755)
				f.Link(link, from)
				// Offline preview is independent of release metadata.
				f.UID = 1000
				code, preview, diag := run(f, "upgrade", tool, "--allow-experimental-platform")
				if code != 0 || diag != "" || !strings.Contains(preview, "already points to "+from) || len(f.lookups) != 0 {
					t.Fatal(code, preview, diag, f.lookups)
				}
				args := []string{"upgrade", tool, "--latest", "--allow-experimental-platform"}
				code, preview, diag = run(f, args...)
				if code != 0 || diag != "" || len(f.lookups) != 1 || f.lookups[0] != tool || len(f.Mutations()) != 0 ||
					!strings.Contains(preview, "from "+from+" to "+to) || !strings.Contains(preview, url) || !strings.Contains(preview, "SHA-256 "+digest) {
					t.Fatal(code, preview, diag, f.lookups, f.Mutations())
				}
				f.UID = 0
				code, report, diag := run(f, append(args, "--yes")...)
				if code != 0 || diag != "" || !strings.HasPrefix(report, preview) || len(f.lookups) != 2 ||
					f.Nodes[link].Target != to || f.Nodes[from].Data != "original" {
					t.Fatal(code, report, diag, f.lookups, f.Nodes[link])
				}
				code, report, diag = run(f, append(args, "--yes")...)
				if code != 0 || diag != "" || len(f.lookups) != 3 || !strings.Contains(report, "already points to "+to) {
					t.Fatal(code, report, diag, f.lookups)
				}
				switches := 0
				for _, call := range f.Mutations() {
					if call.Method == "UpgradeTool" {
						switches++
					}
				}
				if switches != 1 {
					t.Fatal("unexpected switches", switches)
				}
				// A lookup must never mutate the compiled asset maps.
				code, _, diag = run(f, "upgrade", tool, "--allow-experimental-platform")
				if code != 1 || !strings.Contains(diag, "refusing to downgrade") || len(f.lookups) != 3 {
					t.Fatal(code, diag, f.lookups)
				}
			})
		}
	}
}

func TestLatestRefusals(t *testing.T) {
	seed, _ := components.WorkbenchTool(config.Config{Codex: true}, "codex")
	const version = "9000.0.0"
	url := strings.ReplaceAll(seed.AMD64.URL, seed.Version, version)
	hash := strings.Repeat("a", 64)
	good := githubRelease("rust-v"+version, url, hash)
	for name, metadata := range map[string]string{
		"offline":            "",
		"malformed":          "{",
		"wrong repo":         strings.Replace(good, "openai/codex", "other/codex", 1),
		"wrong architecture": strings.ReplaceAll(good, "x86_64", "aarch64"),
		"single executable":  strings.ReplaceAll(good, "codex-package-", "codex-"),
		"wrong filename":     strings.Replace(good, "codex-package", "another-package", 1),
		"wrong tag":          strings.Replace(good, "rust-v", "v", 1),
		"wrong type":         strings.Replace(good, "sha256:", "sha512:", 1),
		"empty digest":       strings.Replace(good, hash, "", 1),
		"invalid digest":     strings.Replace(good, hash, strings.Repeat("z", 64), 1),
		"truncated digest":   strings.Replace(good, hash, hash[:62], 1),
		"tag mismatch":       strings.Replace(good, version, "9000.0.1", 1),
		"draft":              strings.Replace(good, `"draft":false`, `"draft":true`, 1),
		"prerelease":         strings.Replace(good, `"prerelease":false`, `"prerelease":true`, 1),
		"missing prerelease": strings.Replace(good, `"prerelease":false,`, "", 1),
		"alpha tag":          strings.ReplaceAll(good, version, version+"-alpha.1"),
		"unsafe tag":         strings.ReplaceAll(good, version, "../0.2.1"),
		"stale":              strings.ReplaceAll(good, version, "0.10.0"),
		"replaced seed":      strings.ReplaceAll(good, version, seed.Version),
		"incomplete upload":  strings.Replace(good, "uploaded", "starter", 1),
		"duplicate asset":    strings.TrimSuffix(good, "]}") + "," + strings.Split(good, "[")[1],
	} {
		t.Run(name, func(t *testing.T) {
			f := &releaseHost{Fake: upgradeHost(), response: metadata}
			code, out, diag := run(f, "upgrade", "codex", "--latest", "--yes")
			if code != 1 || diag == "" || out != "" || len(f.Mutations()) != 0 || len(f.lookups) != 1 || f.Nodes[codexLink].Target != previousCodex {
				t.Fatal(code, out, diag, f.lookups, f.Mutations())
			}
		})
	}
	for _, change := range []func(*systemtest.Fake){
		func(f *systemtest.Fake) { f.UID = 1000 },
		func(f *systemtest.Fake) { f.Nodes[paths.Config].UID = 1000 },
		func(f *systemtest.Fake) { f.File(paths.Config, systemtest.Minimal, 0, 0644) },
	} {
		f := &releaseHost{Fake: upgradeHost(), response: good}
		change(f.Fake)
		code, _, _ := run(f, "upgrade", "codex", "--latest", "--yes")
		if code == 0 || len(f.lookups) != 0 || len(f.Mutations()) != 0 {
			t.Fatal(code, f.lookups, f.Mutations())
		}
	}
}

func TestRexStableFeed(t *testing.T) {
	seed, _ := components.WorkbenchTool(config.Config{}, "rex")
	const link = "/usr/local/bin/rex"
	const original = "/opt/outpost/rex-0.0.1/rex"
	host := func(feed string) *releaseHost {
		f := &releaseHost{Fake: upgradeHost(), response: feed}
		f.File(original, "keep", 0, 0755)
		f.Link(link, original)
		return f
	}
	asset := seed.AMD64
	release := rexFeed(seed.Version, "amd64", asset.URL, asset.SHA256)
	commit := path.Base(path.Dir(asset.URL))
	release = strings.Replace(release, rexCommit, commit, 1)
	f := host(release)
	code, out, diag := run(f, "upgrade", "rex", "--latest")
	if code != 0 || !strings.Contains(out, asset.URL) || !strings.Contains(out, "https://www.superlogical.com/terms") ||
		diag != "" || len(f.Mutations()) != 0 {
		t.Fatal(code, out, diag, f.Mutations())
	}
	good := rexFeed("9000.0.0", "amd64", strings.Replace(asset.URL, commit, rexCommit, 1), strings.Repeat("a", 64))
	for name, feed := range map[string]string{
		"unknown schema":     strings.Replace(good, `"schemaVersion":1`, `"schemaVersion":2`, 1),
		"product":            strings.Replace(good, `"rex"`, `"other"`, 1),
		"channel":            strings.ReplaceAll(good, "stable", "preview"),
		"short commit":       strings.ReplaceAll(good, rexCommit, rexCommit[:39]),
		"bad commit":         strings.ReplaceAll(good, rexCommit, strings.Repeat("z", 40)),
		"mismatched commit":  strings.Replace(good, rexCommit, commit, 1),
		"foreign origin":     strings.Replace(good, "blob.superlogical.com", "example.com", 1),
		"wrong os":           strings.Replace(good, `"linux"`, `"darwin"`, 1),
		"wrong arch":         strings.Replace(good, "amd64", "arm64", 1),
		"wrong archive":      strings.ReplaceAll(good, ".tar.gz", "-musl.tar.gz"),
		"missing hash":       strings.Replace(good, strings.Repeat("a", 64), "", 1),
		"duplicate":          strings.TrimSuffix(good, "]}") + "," + strings.Split(good, "[")[1],
		"conflicting commit": strings.ReplaceAll(release, commit, rexCommit),
		"conflicting digest": strings.Replace(release, asset.SHA256, strings.Repeat("b", 64), 1),
		"unstable version":   strings.Replace(good, "9000.0.0", "9000.0.0-preview.1", 1),
	} {
		t.Run(name, func(t *testing.T) {
			f := host(feed)
			code, out, diag := run(f, "upgrade", "rex", "--latest", "--yes")
			if code != 1 || out != "" || diag == "" || len(f.Mutations()) != 0 || f.Nodes[link].Target != original {
				t.Fatal(code, out, diag, f.Mutations())
			}
		})
	}
}

package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

// Only the upstream release metadata is dynamic. Package URLs, archive layout
// and executable paths come from the stock tool declaration.
var releaseFeeds = map[string]string{
	"codex":       "https://api.github.com/repos/openai/codex/releases/latest",
	"gh":          "https://api.github.com/repos/cli/cli/releases/latest",
	"mise":        "https://api.github.com/repos/jdx/mise/releases/latest",
	"tree-sitter": "https://api.github.com/repos/tree-sitter/tree-sitter/releases/latest",
	"herdr-core":  "https://releases.herdr.dev/core/latest.json",
}

func (host) ReleaseMetadata(ctx context.Context, name string) ([]byte, error) {
	feed, ok := releaseFeeds[name]
	if !ok {
		return nil, ErrUnsupported
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release metadata returned HTTP %d", resp.StatusCode)
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if len(data) > limit {
		return nil, errors.New("release metadata exceeds 2 MiB")
	}
	return data, err
}

// LatestTool resolves one host-specific pin for the entire upgrade, including
// the locked recheck. No lookup is available through the read-only Facts API.
func LatestTool(ctx context.Context, s System, t Tool) (Tool, error) {
	source, ok := s.(interface {
		ReleaseMetadata(context.Context, string) ([]byte, error)
	})
	machine, read := Architecture(s)
	a, supported := ToolAsset(t, machine)
	if !ok || !read || !supported || releaseFeeds[t.Name] == "" {
		return Tool{}, ErrUnsupported
	}
	data, err := source.ReleaseMetadata(ctx, t.Name)
	if err != nil {
		return Tool{}, fmt.Errorf("cannot look up %s release: %w", t.Name, err)
	}
	version, digest := releasePin(data, t, a, machine)
	numbers := releaseNumbers(version)
	hash, err := hex.DecodeString(digest)
	if err != nil || len(hash) != sha256.Size || numbers == nil ||
		slices.Compare(numbers, releaseNumbers(t.Version)) < 0 ||
		version == t.Version && digest != a.SHA256 {
		return Tool{}, fmt.Errorf("invalid, older or conflicting %s release metadata for %s", t.Name, machine)
	}
	asset := Asset{URL: strings.ReplaceAll(a.URL, t.Version, version), SHA256: digest, Launchers: map[string]string{}}
	for name, member := range a.Launchers {
		asset.Launchers[name] = strings.ReplaceAll(member, t.Version, version)
	}
	latest := Tool{Name: t.Name, Version: version, Format: t.Format}
	if machine == "amd64" {
		latest.AMD64 = asset
	} else {
		latest.ARM64 = asset
	}
	return latest, nil
}

func releasePin(data []byte, t Tool, a Asset, arch string) (string, string) {
	if t.Name == "herdr-core" {
		var release struct {
			Version string
			Targets map[string]struct{ URL, SHA256 string }
		}
		if json.Unmarshal(data, &release) != nil {
			return "", ""
		}
		key := map[string]string{"amd64": "linux-x86_64", "arm64": "linux-aarch64"}[arch]
		target := release.Targets[key]
		if target.URL != strings.ReplaceAll(a.URL, t.Version, release.Version) {
			return "", ""
		}
		return release.Version, target.SHA256
	}
	var release struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease *bool
		Assets            []struct {
			Name, Digest, State string
			URL                 string `json:"browser_download_url"`
		}
	}
	prefix := "v"
	if t.Name == "codex" {
		prefix = "rust-v"
	}
	if json.Unmarshal(data, &release) != nil || release.Draft == nil || *release.Draft ||
		release.Prerelease == nil || *release.Prerelease || !strings.HasPrefix(release.Tag, prefix) {
		return "", ""
	}
	version := strings.TrimPrefix(release.Tag, prefix)
	expected := strings.ReplaceAll(a.URL, t.Version, version)
	var digest string
	for _, file := range release.Assets {
		if file.Name != path.Base(expected) {
			continue
		}
		hash, ok := strings.CutPrefix(file.Digest, "sha256:")
		if digest != "" || file.URL != expected || file.State != "uploaded" || !ok || hash == "" {
			return "", ""
		}
		digest = hash
	}
	return version, digest
}

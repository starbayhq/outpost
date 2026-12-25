//go:build linux

package system

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpgradePublication(t *testing.T) {
	const payload = "inert replacement"
	for _, scenario := range []string{"verified", "bad digest", "changed launcher", "occupied", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			base := t.TempDir()
			old := filepath.Join(base, "old")
			dest := filepath.Join(base, "example-2.0.0")
			u := ToolUpgrade{
				Tool: Tool{Name: "example", Version: "2.0.0", Format: "raw"},
				Asset: Asset{URL: "https://example.com/tool", SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(payload))),
					Launchers: map[string]string{"example": "example"}},
				Launcher: filepath.Join(base, "example"), From: old, To: filepath.Join(dest, "example"),
			}
			if err := os.WriteFile(old, []byte("original"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(old, u.Launcher); err != nil {
				t.Fatal(err)
			}
			if scenario == "bad digest" {
				u.SHA256 = strings.Repeat("0", 64)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client := &http.Client{Transport: fixtureTransport(func(*http.Request) (*http.Response, error) {
				if data, err := os.ReadFile(u.Launcher); err != nil || string(data) != "original" {
					t.Fatal("old launcher unavailable during transfer")
				}
				switch scenario {
				case "changed launcher":
					if err := os.Remove(u.Launcher); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("/foreign", u.Launcher); err != nil {
						t.Fatal(err)
					}
				case "occupied":
					if err := os.Mkdir(dest, 0700); err != nil {
						t.Fatal(err)
					}
				case "cancelled":
					cancel()
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})}
			err := switchTool(ctx, u, dest, client)
			if (err == nil) != (scenario == "verified") {
				t.Fatalf("unexpected publication result: %v", err)
			}
			want := old
			if scenario == "verified" {
				want = u.To
				if data, err := os.ReadFile(u.To); err != nil || string(data) != payload {
					t.Fatal("missing verified release", err)
				}
			} else if _, err := os.Lstat(u.To); !os.IsNotExist(err) {
				t.Fatal("unexpected new release", err)
			}
			if scenario == "changed launcher" {
				want = "/foreign"
			}
			if link, err := os.Readlink(u.Launcher); err != nil || link != want {
				t.Fatal(link, want, err)
			}
			if data, err := os.ReadFile(old); err != nil || string(data) != "original" {
				t.Fatal("old release changed", err)
			}
			if names, err := fs.Glob(os.DirFS(base), ".outpost-*"); err != nil || len(names) != 0 {
				t.Fatal("leftover staging files", names, err)
			}
		})
	}
}

func TestToolPublication(t *testing.T) {
	const payload = "inert fixture payload"
	for _, scenario := range []string{"mismatch", "foreign launcher", "valid", "partial directory"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			base, bin := filepath.Join(root, "releases"), filepath.Join(root, "bin")
			if err := os.Mkdir(bin, 0755); err != nil {
				t.Fatal(err)
			}
			dest, launcher := filepath.Join(base, "example-1"), filepath.Join(bin, "example")
			tool := Tool{Name: "example", Version: "1", Format: "raw"}
			digest := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
			switch scenario {
			case "mismatch":
				digest = strings.Repeat("0", 64)
			case "foreign launcher":
				if err := os.Symlink("/foreign/example", launcher); err != nil {
					t.Fatal(err)
				}
			case "valid":
				previous := syscall.Umask(0077)
				defer syscall.Umask(previous)
				New()
			case "partial directory":
				if err := os.MkdirAll(dest, 0755); err != nil {
					t.Fatal(err)
				}
			}
			asset := Asset{"https://example.com/tool", digest, map[string]string{"example": "example"}}
			requests := 0
			client := &http.Client{Transport: fixtureTransport(func(_ *http.Request) (*http.Response, error) {
				requests++
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})}
			err := installTool(context.Background(), tool, asset, base, bin, client)
			wantErr := scenario == "mismatch" || scenario == "partial directory"
			if (err != nil) != wantErr {
				t.Fatal(err)
			}
			target, err := os.Readlink(launcher)
			switch scenario {
			case "valid":
				info, statErr := os.Stat(dest)
				if statErr != nil {
					t.Fatal(statErr)
				}
				if got := info.Mode().Perm(); got != 0755 {
					t.Fatalf("published directory mode = %#o, want 0755", got)
				}
				got, readErr := os.ReadFile(launcher)
				if err != nil || target != filepath.Join(dest, "example") || string(got) != payload || readErr != nil || requests != 1 {
					t.Fatal(target, err, string(got), readErr, requests)
				}
			case "foreign launcher":
				if err != nil || target != "/foreign/example" || requests != 0 {
					t.Fatal(target, err, requests)
				}
			case "mismatch":
				entries, readErr := os.ReadDir(base)
				if err == nil || readErr != nil || len(entries) != 0 || requests != 1 {
					t.Fatal(err, entries, readErr, requests)
				}
			case "partial directory":
				if err == nil || requests != 0 {
					t.Fatal(err, requests)
				}
			}
		})
	}
}

func TestDownloadRedirects(t *testing.T) {
	const payload, start = "inert fixture payload", "https://example.com/tool"
	asset := Asset{URL: start, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))}
	for _, tc := range []struct {
		name, target, want string
		requests           int
	}{
		{"HTTPS", "https://cdn.example.com/tool?signature=public-fixture", "", 2},
		{"HTTP", "http://cdn.example.com/tool?signature=public-fixture", "redirect refused", 1},
		{"credentials", "https://public-fixture@cdn.example.com/tool", "redirect refused", 1},
		{"loop", start, "redirect refused", 10},
		{"malformed", "https://cdn.example.com/%zz?signature=public-fixture", "could not be used", 1},
		{"unreachable target", "https://down.example.com/tool?signature=public-fixture", "connection reset", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			client := toolClient()
			client.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
				requests++
				switch {
				case requests > 20: // Without the limit this loop would use memory until the test times out.
					return nil, errors.New("redirect limit missing")
				case r.URL.String() == start:
					return &http.Response{StatusCode: 302, Header: http.Header{"Location": {tc.target}}, Body: http.NoBody}, nil
				case r.URL.Host == "down.example.com":
					return nil, syscall.ECONNRESET
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})
			err := download(t.Context(), client, asset, filepath.Join(t.TempDir(), "payload"))
			if requests != tc.requests || (err == nil) != (tc.want == "") {
				t.Fatalf("%d requests, error %v", requests, err)
			}
			if err != nil && (!strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "public-fixture")) {
				t.Fatal("wrong or revealing error:", err)
			}
		})
	}
	// Cancellation can coincide with a malformed redirect. Neither may print its target.
	ctx, stop := context.WithCancel(t.Context())
	client := toolClient()
	client.Transport = fixtureTransport(func(*http.Request) (*http.Response, error) {
		stop()
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://cdn.example.com/%zz?signature=public-fixture"}}, Body: http.NoBody}, nil
	})
	if err := download(ctx, client, asset, filepath.Join(t.TempDir(), "payload")); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "public-fixture") {
		t.Fatal("wrong or revealing error:", err)
	}
	if u, err := url.Parse("https:///tool"); err != nil || secureURL(u) {
		t.Fatal("accepted a URL without a host", err)
	}
}

// Unpacking must refuse anything except plain files and directories, then fix every mode.
func TestArchiveMembers(t *testing.T) {
	file := tar.Header{Name: "bin/example", Typeflag: tar.TypeReg, Mode: 0711}
	for _, tc := range []struct {
		name  string
		extra tar.Header
		ok    bool
	}{
		{"plain file", tar.Header{Name: "doc/notes", Typeflag: tar.TypeReg, Mode: 0600}, true},
		{"private directory", tar.Header{Name: "doc/", Typeflag: tar.TypeDir, Mode: 0700}, true},
		{"symlink", tar.Header{Name: "doc", Typeflag: tar.TypeSymlink, Linkname: "/etc"}, false},
		{"hard link", tar.Header{Name: "copy", Typeflag: tar.TypeLink, Linkname: "bin/example"}, false},
		{"named pipe", tar.Header{Name: "pipe", Typeflag: tar.TypeFifo, Mode: 0644}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var archive bytes.Buffer
			zip := gzip.NewWriter(&archive)
			w := tar.NewWriter(zip)
			for _, h := range []tar.Header{file, tc.extra} {
				if err := w.WriteHeader(&h); err != nil {
					t.Fatal(err)
				}
			}
			if err := errors.Join(w.Close(), zip.Close()); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			base := filepath.Join(root, "releases")
			client := &http.Client{Transport: fixtureTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(archive.Bytes()))}, nil
			})}
			asset := Asset{"https://example.com/tool", fmt.Sprintf("%x", sha256.Sum256(archive.Bytes())), map[string]string{"example": "bin/example"}}
			err := installTool(t.Context(), Tool{Name: "example", Version: "1", Format: "tar.gz"}, asset, base, root, client)
			dest := filepath.Join(base, "example-1")
			if !tc.ok {
				if _, statErr := os.Lstat(dest); err == nil || !strings.Contains(err.Error(), "unexpected archive member") || !os.IsNotExist(statErr) {
					t.Fatal("published an unsafe member", err, statErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for path, want := range map[string]fs.FileMode{"bin": 0755, "bin/example": 0755, "doc": 0755, "doc/notes": 0644} {
				info, err := os.Lstat(filepath.Join(dest, path))
				if path == "doc/notes" && os.IsNotExist(err) && tc.extra.Typeflag == tar.TypeDir {
					continue
				}
				if err != nil || info.Mode().Perm() != want {
					t.Fatal(path, info, err)
				}
			}
		})
	}
}

// tar can drop these bits while it unpacks, so set them on disk.
func TestArchiveMemberSpecialBits(t *testing.T) {
	for _, mode := range []fs.FileMode{fs.ModeSetuid, fs.ModeSetgid, fs.ModeSticky} {
		tree := t.TempDir()
		if err := os.WriteFile(filepath.Join(tree, "example"), nil, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(tree, "example"), 0755|mode); err != nil {
			t.Fatal(err)
		}
		if err := filepath.WalkDir(tree, normalizeArchiveMember); err == nil {
			t.Fatal("accepted", mode)
		}
	}
}

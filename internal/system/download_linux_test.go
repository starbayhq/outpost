//go:build linux

package system

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"net/http"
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

package system

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type metadataTransport func(*http.Request) (*http.Response, error)

func (fn metadataTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestReleaseMetadata(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	const feed = "https://api.github.com/repos/openai/codex/releases/latest"
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{"ok", 200, "valid", false},
		{"redirect", 302, "", true},
		{"rate limited", 403, "private diagnostic", true},
		{"oversized", 200, strings.Repeat("a", (2<<20)+1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			http.DefaultTransport = metadataTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.String() != feed || r.Method != "GET" || r.Header.Get("Authorization") != "" || calls != 1 {
					t.Fatal(r.URL, calls)
				}
				if _, ok := r.Context().Deadline(); !ok {
					t.Fatal("missing time limit")
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"https://example.com/"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			s := host{}
			data, err := s.ReleaseMetadata(t.Context(), "codex")
			if (err != nil) != tc.wantErr || calls != 1 || !tc.wantErr && string(data) != tc.body || tc.wantErr && len(data) > 0 {
				t.Fatal(err, calls, len(data))
			}
			if _, err := s.ReleaseMetadata(context.Background(), "other"); err == nil || calls != 1 {
				t.Fatal("unknown tool made a request")
			}
		})
	}
}

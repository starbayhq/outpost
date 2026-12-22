package output_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestRedactControlSplitCredentials(t *testing.T) {
	for input, want := range map[string]string{
		"token\x1b=private-fixture":                        "token=[redacted]",
		"to\x00ken=private-fixture":                        "token=[redacted]",
		"token=\x1b \"private fixture\"":                   "token= [redacted]",
		"Authorization: \rprivate-fixture":                 "Authorization: [redacted]",
		"Cookie: a=first\rb=private-fixture\r\nok":         "Cookie: [redacted]\nok",
		"Proxy-Authorization \t: Digest private-fixture":   "Proxy-Authorization: [redacted]",
		"Be\x7farer private-fixture":                       "Bearer [redacted]",
		"Ba\x1b[1;31msic\x1b[0m private-fixture":           "Basic [redacted]",
		"token=\x1b[38;5;1mprivate-fixture\x1b[0m next":    "token=[redacted] next",
		"to\x1b]0;title\x07ken=private-fixture":            "token=[redacted]",
		"--token\x1b=private-fixture":                      "--token=[redacted]",
		"api_key\u009b0m=private-fixture":                  "api_key=[redacted]",
		"--token\rprivate-fixture":                         "--token [redacted]",
		"--token\x00s= private-fixture":                    "--token [redacted]",
		"--token = private-fixture":                        "--token = [redacted]",
		"note\x00ghp_abcdefghijkl":                         "note [redacted]",
		"note\rBearer private-fixture":                     "note Bearer [redacted]",
		"ghp_abcd\x1befghijkl":                             "[redacted]",
		"https:\x00//dev:private-fixture@example.com/path": "https://[redacted]@example.com/path",
		"\x1b[1mready\x1b[0m\tfor\r\nwork":                 "ready\tfor\nwork",
	} {
		if got := output.Redact(input); got != want {
			t.Errorf("Redact(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestGuardMessagesRedacted(t *testing.T) {
	guard := func(outpost.Facts) (string, error) {
		return "token\x1b=private-fixture\nAuthorization: \rprivate-fixture\nto\x1b[31;1mken=private-fixture", nil
	}
	job := outpost.Script{Kind: "operation", Name: "job", Summary: "Check the service", Body: "#!/bin/sh\nexit 0\n", As: "root", Timeout: time.Second}
	factory := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "demo", Resources: []outpost.Resource{outpost.Unless(job, guard)}}
	}
	for _, args := range [][]string{{"status", "demo/job"}, {"status", "demo/job", "--json"}, {"status", "demo/job", "-i"}} {
		f := systemtest.Workbench()
		f.Terminal = true
		var out, diag bytes.Buffer
		code := cli.RunContext(t.Context(), nil, args, f, bytes.NewBufferString("q\n"), &out, &diag, factory)
		if code != 0 || diag.Len() != 0 || len(f.Mutations()) > 0 || strings.Contains(out.String(), "private-fixture") ||
			strings.Count(out.String(), "token=[redacted]") != 2 || !strings.Contains(out.String(), "Authorization: [redacted]") || !strings.Contains(out.String(), "last=") {
			t.Errorf("%v: exit %d, out=%q err=%q", args, code, out.String(), diag.String())
		}
	}
}

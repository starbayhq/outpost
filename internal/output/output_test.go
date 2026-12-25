package output_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestTerminalRendering(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		tty, flag, noColor, want bool
	}{
		{"terminal", true, false, false, true}, {"pipe", false, false, false, false}, {"explicit", true, true, false, false}, {"NO_COLOR even empty", true, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.Terminal = tc.tty
			if tc.noColor {
				f.Env["NO_COLOR"] = ""
			}
			var b bytes.Buffer
			w := output.New(f, &b, &b, tc.flag)
			if err := w.Heading("account"); err != nil || strings.Contains(b.String(), "\x1b[") != tc.want || !strings.Contains(b.String(), "account") {
				t.Fatal(err, b.String())
			}
		})
	}
}

type singleTerminal struct {
	*systemtest.Fake
	tty io.Writer
}

func (s singleTerminal) IsTerminal(w io.Writer) bool { return w == s.tty }

func TestReportColorAndRedirection(t *testing.T) {
	ansi := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	var plain string
	for _, dest := range []string{"pipe", "stdout", "stderr", "flag", "NO_COLOR", "dumb"} {
		f := systemtest.Ubuntu()
		var out, diag bytes.Buffer
		s := singleTerminal{f, &out}
		switch dest {
		case "pipe":
			s.tty = nil
		case "stderr":
			s.tty = &diag
		case "NO_COLOR":
			f.Env["NO_COLOR"] = ""
		case "dumb":
			f.Env["TERM"] = "dumb"
		}
		w := output.New(s, &out, &diag, dest == "flag")
		for _, label := range []string{"pass", "present", "skip", "pending", "attention", "unknown", "warn", "fail"} {
			if err := w.Row(label, "example token=private-fixture\x1b[9m"); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Prompt("Proceed?"); err != nil {
			t.Fatal(err)
		}
		if err := w.Error("token=private-fixture"); err != nil {
			t.Fatal(err)
		}
		if ansi.Match(out.Bytes()) != (dest == "stdout") || ansi.Match(diag.Bytes()) != (dest == "stderr") {
			t.Fatalf("%s: out=%q stderr=%q", dest, out.String(), diag.String())
		}
		combined := out.String() + diag.String()
		if strings.Contains(combined, "private-fixture") || strings.Contains(combined, "\x1b[9m") {
			t.Fatalf("unsafe report in %s mode", dest)
		}
		if dest == "pipe" {
			plain = combined
		}
		if ansi.ReplaceAllString(combined, "") != plain {
			t.Fatalf("formatting changed the text or spacing in %s mode", dest)
		}
		if dest == "stdout" {
			for _, match := range []string{"\x1b[1;32mpass", "\x1b[36mpending", "\x1b[1;33mattention", "\x1b[1;33mwarn", "\x1b[1;31mfail", "\x1b[1;36mProceed?\x1b[0m\n", "  present  example", "  skip     example"} {
				if !strings.Contains(out.String(), match) {
					t.Errorf("missing %q in %q", match, out.String())
				}
			}
		}
	}
}

func TestRedactionBeforeEveryWriter(t *testing.T) {
	f := systemtest.Ubuntu()
	var b bytes.Buffer
	w := output.New(f, &b, &b, true)
	const secret = "hidden-fixture"
	for _, text := range []string{
		"Authorization: Bearer " + secret, "https://dev:" + secret + "@example.com/path?token=" + secret,
		"-----BEGIN PRIVATE KEY-----\n" + secret + "\n-----END PRIVATE KEY-----", "--api-key " + secret,
		systemtest.TestKey() + " " + secret, "Cookie: session=" + secret + "; other=" + secret, "AWS_SECRET_ACCESS_KEY=" + secret,
	} {
		for _, write := range []func(string) error{w.Text, w.Error, w.Heading} {
			if err := write(text); err != nil {
				t.Fatal(err)
			}
		}
	}
	if strings.Contains(b.String(), secret) || !strings.Contains(b.String(), "[redacted]") {
		t.Fatal("sensitive text reached output")
	}
}

func TestRedactCredentialNames(t *testing.T) {
	for _, name := range []string{
		"password", "passwd", "passphrase", "token", "secret", "api-key", "private_key",
		"accesskey", "access_key_id", "credential", "authorization", "cookie", "paſſword", "toKen",
	} {
		for _, key := range []string{name, strings.ToUpper(name)} {
			for _, input := range []string{"app." + key + "=fixture", "--" + key + "s fixture"} {
				if got := output.Redact(input); strings.Contains(got, "fixture") {
					t.Errorf("unmasked value for %s", key)
				}
			}
		}
	}
}

func TestRedactIsolatedCredentials(t *testing.T) {
	for input, want := range map[string]string{
		"Bearer\tvalue":               "Bearer [redacted]",
		"Baſic value":                 "Baſic [redacted]",
		"token=value":                 "token=[redacted]",
		"token:value":                 "token:[redacted]",
		"--token\nvalue":              "--token\n[redacted]",
		"Cookie:value":                "Cookie: [redacted]",
		"https://dev@example.com":     "https://[redacted]@example.com",
		"ghp_abcdefghijkl":            "[redacted]",
		"github_pat_example":          "[redacted]",
		"sk-abcdefghijklmnop":         "[redacted]",
		"api_Key=value":               "api_Key=[redacted]",
		"private-ſecret=value":        "private-ſecret=[redacted]",
		"-----BEGIN PRIVATE KEY-----": "[redacted]",
		"ssh-ed25519\tAAAA":           "[redacted]",
		"ecdsa-example AAAA":          "[redacted]",
		"sk-example AAAA":             "[redacted]",
		"unchanged\x1b\ttext":         "unchanged\ttext",
	} {
		if got := output.Redact(input); got != want {
			t.Errorf("Redact(%q) = %q, want %q", input, got, want)
		}
	}
}

type shortLog struct{ err error }

func (l shortLog) Write([]byte) (int, error) { return 0, l.err }

func TestCommandLogQuotesArguments(t *testing.T) {
	var b bytes.Buffer
	ctx := system.WithCommandLog(context.Background(), output.CommandLog(&b))
	argv := []string{"dd", "of=/home/dev/a path", "conv=excl", "status=none", "", "first\nsecond", "\"\\\t\r\x1b\xff"}
	if err := system.LogCommand(ctx, argv); err != nil || b.String() != fmt.Sprintf("%q\n", argv) {
		t.Fatal(err, b.String())
	}
}

func TestCommandLogPreservesArgvAndRedactsPaths(t *testing.T) {
	const marker = "public-fixture"
	const headerRecord = `["check" "Authorization: [redacted]`
	for _, tc := range []struct {
		name             string
		argv             []string
		record, terminal string
	}{
		{"path assignment", []string{"test", "-f", "/home/dev/token=" + marker + "/bin"},
			`["test" "-f" "/home/dev/token=[redacted]`, ""},
		{"comma after assignment", []string{"check", "--token=," + marker, "after"},
			`["check" "--token=[redacted] "after"]`, ""},
		{"URL with tab", []string{"check", "https://dev:\t" + marker + "@example.com", "after"},
			`["check" "https://[redacted]@example.com" "after"]`, ""},
		{"scheme ending in space", []string{"check", "Bearer ", "--api-key", "public fixture", "after"},
			`["check" "Bearer [redacted] "--api-key" "[redacted]" "after"]`, ""},
		{"malformed option filtered again by Writer.Text", []string{"check", "--token ", "--api-key", "public fixture", "after"},
			`["check" "--token [redacted]--api-key" "[redacted]" "after"]`, `["check" "--token [redacted] "[redacted]" "after"]`},
		{"separate header value", []string{"check", "Authorization:", marker},
			headerRecord, ""},
		{"separate Basic scheme", []string{"check", "Authorization:", "Basic", marker, "after"},
			headerRecord, ""},
		{"Basic ending in space", []string{"check", "Authorization:", "Basic ", marker, "after"},
			headerRecord, ""},
		{"Bearer ending in tab", []string{"check", "Authorization:", "bEaReR\t", marker, "after"},
			headerRecord, ""},
		{"split key block", []string{"check", "-----END CERTIFICATE----- -----BEGIN PRIVATE KEY-----", marker, "-----END PRIVATE KEY-----", "after"},
			`["check" "-----END CERTIFICATE----- [redacted]" "after"]`, ""},
		{"separate token", []string{"check", "--token", marker, "after"},
			`["check" "--token" "[redacted]" "after"]`, ""},
		{"token with spaces", []string{"check", "--token", "a b", "after"},
			`["check" "--token" "[redacted]" "after"]`, ""},
		{"escaped token", []string{"check", "-token", "a \"b\"\\c\n", "after"},
			`["check" "-token" "[redacted]" "after"]`, ""},
		{"assignment with spaces", []string{"check", "token=a b", "after"},
			`["check" "token=[redacted] "after"]`, ""},
		{"assignment with a line break and quotes", []string{"check", "--api-key=a \"b\"\n" + marker, "after"},
			`["check" "--api-key=[redacted] "after"]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b, terminal bytes.Buffer
			ctx := system.WithCommandLog(t.Context(), output.CommandLog(&b))
			if err := system.LogCommand(ctx, tc.argv); err != nil || b.String() != tc.record+"\n" {
				t.Errorf("log = %q, want %s and a newline, err = %v", b.String(), tc.record, err)
			}
			want := tc.record
			if tc.terminal != "" {
				want = tc.terminal
			}
			w := output.New(systemtest.New(), &terminal, io.Discard, true)
			if err := w.Text(output.QuoteCommand(tc.argv)); err != nil || terminal.String() != want+"\n" {
				t.Errorf("terminal = %q, want %s and a newline, err = %v", terminal.String(), want, err)
			}
		})
	}
}

func TestCommandLogWriteErrors(t *testing.T) {
	for _, tc := range []struct{ writeErr, want error }{{nil, io.ErrShortWrite}, {io.ErrClosedPipe, io.ErrClosedPipe}} {
		ctx := system.WithCommandLog(context.Background(), output.CommandLog(shortLog{tc.writeErr}))
		if err := system.LogCommand(ctx, []string{"check"}); err != tc.want {
			t.Errorf("log error = %v, want %v", err, tc.want)
		}
	}
}

func TestApplyRedactsCommandArguments(t *testing.T) {
	const marker = "public-fixture"
	argv := []string{"check", "--token", marker + " with\nspace", "token=a b", "", "next\nline"}
	const record = `["check" "--token" "[redacted]" "token=[redacted] "" "next\nline"]`
	const finish = `["finish" "--password=[redacted] "with space"]`
	r := resources.RootFile{Path: "/etc/example/check", Replace: true, Then: [][]string{
		slices.Clone(argv), {"finish", "--password=" + marker + " with space", "with space"},
	}}
	f := systemtest.New()
	f.OnExecute = func(got []string) (system.Result, error) {
		if !slices.Equal(got, argv) {
			t.Errorf("execution vector changed: %q", got)
		}
		return system.Result{Code: 13}, nil
	}
	var plan bytes.Buffer
	err := engine.Apply(context.Background(), f, []resources.Component{{Name: "example", Resources: []resources.Resource{r}}},
		output.New(f, &plan, io.Discard, true), func([]engine.PendingRow) error { return nil })
	if !strings.Contains(plan.String(), "then run "+record+", then run "+finish+".") || strings.Contains(plan.String(), marker) {
		t.Error("plan did not preserve the masked vectors")
	}
	wantRecovery := "status 13. Run these remaining vectors as root in order: [" + record + " " + finish + "]"
	if err == nil || !strings.Contains(output.Redact(err.Error()), wantRecovery) || strings.Contains(err.Error(), marker) {
		t.Error("recovery message did not preserve the masked vectors")
	}
	var log string
	for _, call := range f.Mutations() {
		if call.Method == "NewLog" {
			log = f.Nodes[call.Args[0]].Data
		}
	}
	if log != record+"\n" {
		t.Errorf("command log = %q", log)
	}
}

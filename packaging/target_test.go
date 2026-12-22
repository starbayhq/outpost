package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

// Compile a second profile without adding a selectable target to a shipping binary.
func TestAlternateProfile(t *testing.T) {
	cmd := exec.Command("go", "test", "-mod=readonly", "-count=1", "-overlay=testdata/profile.json", "testdata/profile_test.go")
	cmd.Env = append(cmd.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("alternate profile: %v\n%s", err, out)
	}
}

// Each installer must work as a standalone file before a trusted binary exists.
// Run only its release predicate, feeding synthetic os-release data on stdin.
func TestInstallersMatchTarget(t *testing.T) {
	for _, file := range []string{"install.sh", "install-custom.sh"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, tail, ok := strings.Cut(string(b), "target_release() {\n")
		body, _, closed := strings.Cut(tail, "\n}")
		if !ok || !closed || strings.Count(body, "/etc/os-release") != 1 {
			t.Fatalf("%s has no standalone release check", file)
		}
		script := strings.Replace(body, "/etc/os-release", "-", 1)
		const target = "ID=" + distro.ID + "\nVERSION_ID=" + distro.Release + "\n"
		for input, want := range map[string]bool{
			target: true,
			"ID='" + distro.ID + "'\nVERSION_ID=\"" + distro.Release + "\"\n":      true,
			"  ID=" + distro.ID + " \r\n\tVERSION_ID=" + distro.Release + "\t\r\n": true,
			"": false, "ID=" + distro.ID + "\n": false,
			"ID=debian\nVERSION_ID=13\n":                                   false,
			"ID=other\n" + target:                                          false,
			target + "VERSION_ID=13\n":                                     false,
			target + target:                                                false,
			target + "  ID=debian\n":                                       false,
			"\tVERSION_ID=13\n" + target:                                   false,
			target + "ID\n":                                                false,
			target + "VERSION_ID =13\n":                                    false,
			"ID= " + distro.ID + "\nVERSION_ID=" + distro.Release:          false,
			strings.TrimSpace(target) + "0\n":                              false,
			"ID=\"" + distro.ID + "'\nVERSION_ID=" + distro.Release + "\n": false,
		} {
			s := systemtest.Ubuntu()
			s.File(paths.OSRelease, input, 0, 0644)
			if got := platform.Inspect(s).RequireMutation(false); (got == nil) != want {
				t.Errorf("binary for %q (want %v): %v", input, want, got)
			}
			cmd := exec.Command("sh", "-c", script)
			cmd.Stdin = strings.NewReader(input)
			if out, err := cmd.CombinedOutput(); (err == nil) != want || len(out) != 0 {
				t.Errorf("%s for %q (want %v): %v %s", file, input, want, err, out)
			}
		}
	}
}

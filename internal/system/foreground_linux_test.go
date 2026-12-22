//go:build linux

package system

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDeveloperForegroundStopsChild(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s := realSystem{}
	u, lookupErr := s.LookupUser("dev")
	_, envErr := os.Stat("/usr/bin/gnuenv")
	useRunuser := s.Euid() == 0 && lookupErr == nil && u.UID >= 1000 && envErr == nil
	var fixtures []string
	for _, tc := range []struct {
		raw    bool
		cancel bool
	}{{false, false}, {false, true}, {true, false}, {true, true}} {
		dir := t.TempDir()
		binary := exe
		if useRunuser {
			// The developer needs a searchable parent and its own fixture directory.
			dir, err = os.MkdirTemp("/tmp", "outpost-foreground-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(dir) })
			binary = filepath.Join(dir, "fixture")
			image, err := os.ReadFile(exe)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(binary, image, 0600); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(os.Chmod(binary, 0755), os.Chmod(dir, 0755), os.Chown(dir, u.UID, u.GID)); err != nil {
				t.Fatal(err)
			}
		}
		ctx, stop := context.WithCancel(context.Background())
		argv := foregroundFixtureArgs(binary, "parent", dir)
		SetCommands(nil, nil, func(a []string) bool { return slices.Equal(a, argv) })
		t.Cleanup(func() { SetCommands(nil, nil, nil) })
		timeout := time.Second
		if tc.cancel {
			timeout = 5 * time.Second
		}
		type outcome struct {
			result Result
			err    error
		}
		finished := make(chan outcome, 1)
		go func() {
			if tc.raw {
				if useRunuser {
					argv = DeveloperVector(u, argv)
				}
				finished <- outcome{result: run(ctx, argv, timeout, nil, scriptForeground, &Streams{})}
			} else if useRunuser {
				result, err := s.DevExecute(ctx, u, argv, timeout)
				finished <- outcome{result: result, err: err}
			} else {
				finished <- outcome{result: run(ctx, argv, timeout, nil, developerForeground, nil)}
			}
		}()
		poll := time.NewTicker(5 * time.Millisecond)
		startup := time.NewTimer(3 * time.Second)
		defer poll.Stop()
		defer startup.Stop()
		ready := filepath.Join(dir, "ready")
		for {
			if _, err := os.Stat(ready); err == nil {
				break
			}
			select {
			case got := <-finished:
				stop()
				t.Fatalf("foreground fixture exited before readiness: code=%d stdout=%q stderr=%q error=%v",
					got.result.Code, got.result.Out, got.result.Err, got.err)
			case <-startup.C:
				stop()
				got := <-finished
				t.Fatalf("foreground fixture child did not start: code=%d stdout=%q stderr=%q error=%v",
					got.result.Code, got.result.Out, got.result.Err, got.err)
			case <-poll.C:
			}
		}
		poll.Stop()
		startup.Stop()
		if tc.cancel {
			stop()
		}
		got := <-finished
		stop()
		if got.result.Code != 124 {
			t.Fatalf("foreground fixture did not stop on cancellation or timeout: code=%d stdout=%q stderr=%q error=%v",
				got.result.Code, got.result.Out, got.result.Err, got.err)
		}
		if err := os.WriteFile(filepath.Join(dir, "continue"), nil, 0644); err != nil {
			t.Fatal(err)
		}
		fixtures = append(fixtures, dir)
	}
	// A surviving child reports through a file. Give the last one the full
	// grace period while the earlier ones have had at least as long.
	time.Sleep(200 * time.Millisecond)
	for _, dir := range fixtures {
		if _, err := os.Stat(filepath.Join(dir, "continued")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("foreground child continued after cancellation or timeout", err)
		}
	}
}

func TestRawScriptStreams(t *testing.T) {
	ready, diagnostic := []byte("ready\x00"), []byte("stderr\xff\n")
	childIn, send, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer send.Close()
	recv, childOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer recv.Close()
	var stderr bytes.Buffer
	streams := Streams{In: childIn, Out: childOut, Err: &stderr}
	// Re-executing the Go test binary can add coverage diagnostics to stderr.
	argv := []string{"/bin/sh", "-ec", `printf 'ready\000'
/bin/cat
printf 'stderr\377\n' >&2
exit 7`}
	done := make(chan Result, 1)
	go func() {
		r := run(context.Background(), argv, 15*time.Second, nil, scriptForeground, &streams)
		childIn.Close()
		childOut.Close()
		done <- r
	}()
	first := make([]byte, len(ready))
	if _, err := io.ReadFull(recv, first); err != nil || !bytes.Equal(first, ready) {
		t.Fatal("missing live output before input", first, err)
	}
	payload := bytes.Repeat([]byte{0, 255}, InspectionLimit/2+1)
	written := make(chan error, 1)
	go func() {
		_, err := send.Write(payload)
		written <- errors.Join(err, send.Close())
	}()
	got, err := io.ReadAll(recv)
	r := <-done
	if writeErr := <-written; err != nil || writeErr != nil || !bytes.Equal(got, payload) || !bytes.Equal(stderr.Bytes(), diagnostic) ||
		r.Code != 7 || r.Out != "" || r.Err != "" {
		t.Fatal("raw streams or direct child result changed", err, writeErr, len(got), r)
	}
}

func foregroundFixtureArgs(binary, role, dir string) []string {
	return []string{binary, "-test.run=^TestForegroundFixture$", "--", role, dir}
}

func TestForegroundFixture(t *testing.T) {
	if len(os.Args) != 5 || os.Args[2] != "--" {
		return
	}
	dir := os.Args[4]
	if os.Args[3] == "parent" {
		args := foregroundFixtureArgs(os.Args[0], "child", dir)
		// Nil streams make the child independent of the command's output pipes.
		if err := exec.Command(args[0], args[1:]...).Run(); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		if _, err := os.Stat(filepath.Join(dir, "continue")); err == nil {
			if err := os.WriteFile(filepath.Join(dir, "continued"), nil, 0644); err != nil {
				t.Fatal(err)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

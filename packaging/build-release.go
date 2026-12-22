// Command build-release builds release archives for Linux on amd64 and arm64.
// Run it from the source tree with go run ./packaging/build-release.go.
// It compares two builds of each target before publishing the archives and SHA256SUMS.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/starbayhq/outpost/internal/version"
)

func main() {
	dist := flag.String("out", "dist", "release output directory")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := release(*dist); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func release(dist string) error {
	if !regexp.MustCompile(`^[0-9][A-Za-z0-9._+-]*$`).MatchString(version.Version) {
		return fmt.Errorf("invalid release version %q", version.Version)
	}
	var seconds int64
	if value, set := os.LookupEnv("SOURCE_DATE_EPOCH"); set {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return fmt.Errorf("SOURCE_DATE_EPOCH must be a nonnegative integer")
		}
		seconds = n
	}
	if err := os.MkdirAll(dist, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dist, ".release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	epoch := time.Unix(seconds, 0)
	var sums bytes.Buffer
	var files []string
	for _, arch := range []string{"amd64", "arm64"} {
		prefix := "starbay-outpost-" + version.Version + "-linux-" + arch
		name := prefix + ".tar.gz"
		data, err := buildArchiveTwice(arch, prefix, stage, epoch)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(stage, name), data, 0644); err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), name)
		files = append(files, name)
	}
	if err := os.WriteFile(filepath.Join(stage, "SHA256SUMS"), sums.Bytes(), 0644); err != nil {
		return err
	}
	for _, file := range append(files, "SHA256SUMS") {
		src, dst := filepath.Join(stage, file), filepath.Join(dist, file)
		if err := os.Rename(src, dst); err != nil {
			return err
		}
	}
	_, err = fmt.Print(sums.String())
	return err
}

func buildArchiveTwice(arch, prefix, stage string, epoch time.Time) ([]byte, error) {
	first, err := build(arch, prefix, filepath.Join(stage, "first"), epoch)
	if err != nil {
		return nil, err
	}
	second, err := build(arch, prefix, filepath.Join(stage, "second"), epoch)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(first, second) {
		return nil, fmt.Errorf("repeat builds of %s.tar.gz differ", prefix)
	}
	return first, nil
}

func build(arch, prefix, output string, epoch time.Time) ([]byte, error) {
	// Recompile even when the previous build populated the same Go cache.
	cmd := exec.Command("go", "build",
		"-a", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-buildid= -s -w",
		"-o", output, "./cmd/starbay-outpost",
	)
	cmd.Env = append(os.Environ(),
		"GOWORK=off", "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch,
		"GOAMD64=v1", "GOARM64=v8.0", "GOFLAGS=",
	)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("linux/%s build: %w", arch, err)
	}
	binary, err := os.ReadFile(output)
	if err != nil {
		return nil, err
	}
	return archive(prefix, binary, epoch)
}

type member struct {
	path string
	mode int64
	kind byte
	data []byte
}

func archive(prefix string, binary []byte, epoch time.Time) ([]byte, error) {
	license, err := os.ReadFile("LICENSE")
	if err != nil {
		return nil, err
	}
	notices, err := os.ReadFile("THIRD-PARTY-NOTICES.md")
	if err != nil {
		return nil, err
	}
	if len(notices) == 0 {
		return nil, fmt.Errorf("THIRD-PARTY-NOTICES.md is empty")
	}
	installer, err := os.ReadFile("packaging/install.sh")
	if err != nil {
		return nil, err
	}
	// Keep members sorted by their full archive name. Never inherit checkout metadata.
	return encodeArchive(prefix, epoch, []member{
		{"/", 0755, tar.TypeDir, nil},
		{"/LICENSE", 0644, tar.TypeReg, license},
		{"/THIRD-PARTY-NOTICES.md", 0644, tar.TypeReg, notices},
		{"/VERSION", 0644, tar.TypeReg, []byte(version.Version + "\n")},
		{"/bin/", 0755, tar.TypeDir, nil},
		{"/bin/starbay-outpost", 0755, tar.TypeReg, binary},
		{"/install.sh", 0755, tar.TypeReg, installer},
	})
}

func encodeArchive(prefix string, epoch time.Time, members []member) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf) // Empty name and zero header mtime.
	tw := tar.NewWriter(gz)
	for _, file := range members {
		header := tar.Header{
			Name:     prefix + file.path,
			Mode:     file.mode,
			Typeflag: file.kind,
			Size:     int64(len(file.data)),
			ModTime:  epoch,
			Format:   tar.FormatPAX,
		}
		if err := tw.WriteHeader(&header); err != nil {
			return nil, err
		}
		if len(file.data) == 0 {
			continue
		}
		if _, err := tw.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

//go:build linux

package system

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// InstallTool selects the pinned asset and checks the roots used to publish it.
func (s realSystem) InstallTool(ctx context.Context, t Tool) error {
	arch, read := Architecture(s)
	asset, ok := ToolAsset(t, arch)
	if !read || !ok {
		return ErrUnsupported
	}
	if s.Euid() != 0 {
		return fs.ErrPermission
	}
	if err := CheckTool(s, t, asset); err != nil {
		return err
	}
	return installTool(ctx, t, asset, toolRoot, launcherRoot, toolClient())
}

var errRedirect = errors.New("download redirect refused")

func toolClient() *http.Client {
	return &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !secureURL(req.URL) || len(via) >= 10 {
			return errRedirect
		}
		return nil
	}}
}

const (
	toolTimeout = 10 * time.Minute
	downloadCap = 256 << 20
)

func installTool(ctx context.Context, t Tool, a Asset, base, bin string, client *http.Client) error {
	dest := filepath.Join(base, t.Name+"-"+t.Version)
	missing, err := missingLaunchers(t, a, dest, bin)
	if err != nil || len(missing) == 0 {
		return err
	}
	if err := publishTool(ctx, t, a, dest, client, nil); err != nil {
		return err
	}
	slices.Sort(missing)
	for _, name := range missing {
		target := filepath.Join(dest, a.Launchers[name])
		if err := os.Symlink(target, filepath.Join(bin, name)); err != nil {
			return fmt.Errorf("tool published at %s but could not link %s: %w", dest, name, err)
		}
	}
	return nil
}

// UpgradeTool rechecks the approved launcher before staging a separate, verified release.
func (s realSystem) UpgradeTool(ctx context.Context, u ToolUpgrade) error {
	if s.Euid() != 0 {
		return fs.ErrPermission
	}
	if err := u.Recheck(s); err != nil {
		return err
	}
	return switchTool(ctx, u, filepath.Join(toolRoot, u.Name+"-"+u.Version), toolClient())
}

func switchTool(ctx context.Context, u ToolUpgrade, dest string, client *http.Client) error {
	old, err := os.Lstat(u.Launcher)
	if err != nil {
		return err
	}
	check := func() error {
		current, err := os.Lstat(u.Launcher)
		target, linkErr := os.Readlink(u.Launcher)
		if err != nil || linkErr != nil || target != u.From || !os.SameFile(old, current) {
			return errors.New("launcher changed during upgrade")
		}
		return ctx.Err()
	}
	temp := filepath.Join(filepath.Dir(u.Launcher), ".outpost-"+RunID())
	if err := os.Symlink(u.To, temp); err != nil {
		return err
	}
	defer os.Remove(temp)
	if err := publishTool(ctx, u.Tool, u.Asset, dest, client, check); err != nil {
		return err
	}
	if err := check(); err != nil {
		return err
	}
	return os.Rename(temp, u.Launcher)
}

func publishTool(ctx context.Context, t Tool, a Asset, dest string, client *http.Client, check func() error) error {
	base := filepath.Dir(dest)
	if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("unexpected or unreadable tool directory %s", dest)
	}
	if err := mkdirIfAbsent(base, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(base, ".outpost-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	ctx, cancel := context.WithTimeout(ctx, toolTimeout)
	defer cancel()
	tree, err := prepareToolTree(ctx, client, stage, t.Format, a)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	return renameExclusive(tree, dest)
}

func missingLaunchers(t Tool, a Asset, dest, bin string) ([]string, error) {
	if !validTool(t, a) {
		return nil, fs.ErrInvalid
	}
	var missing []string
	for name, member := range a.Launchers {
		p := filepath.Join(bin, name)
		f, err := os.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			missing = append(missing, name)
		case err != nil:
			return nil, err
		case f.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return nil, err
			}
			if !filepath.IsAbs(target) {
				target = filepath.Join(bin, target)
			}
			target = filepath.Clean(target)
			if (target == dest || strings.HasPrefix(target, dest+"/")) &&
				(target != filepath.Join(dest, member) || !executableFile(target)) {
				return nil, fmt.Errorf("unexpected managed launcher %s", p)
			}
		}
	}
	if len(missing) != 0 && len(missing) != len(a.Launchers) {
		return nil, errors.New("partial launcher layout")
	}
	return missing, nil
}

func prepareToolTree(
	ctx context.Context, client *http.Client, stage, format string, a Asset,
) (string, error) {
	payload := filepath.Join(stage, "payload.gz")
	if err := download(ctx, client, a, payload); err != nil {
		return "", err
	}
	tree := filepath.Join(stage, "tree")
	if err := os.Mkdir(tree, 0755); err != nil {
		return "", err
	}
	if err := unpackTool(ctx, format, payload, tree, a); err != nil {
		return "", err
	}
	for _, member := range a.Launchers {
		if !executableFile(filepath.Join(tree, member)) {
			return "", fmt.Errorf("launcher member %s is not executable", member)
		}
	}
	return tree, nil
}

func download(ctx context.Context, client *http.Client, a Asset, file string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil || !secureURL(req.URL) {
		return errors.New("invalid HTTPS download URL")
	}
	digest, err := hex.DecodeString(a.SHA256)
	if err != nil || len(digest) != sha256.Size {
		return errors.New("invalid pinned SHA-256")
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("download failed: %w", ctx.Err())
		}
		// url.Error prints the failing URL, and its cause can quote a malformed redirect.
		// Either can carry a signed query, so name only causes that hold no URL.
		if failed, ok := errors.AsType[*url.Error](err); ok {
			err = failed.Err
		}
		_, network := errors.AsType[net.Error](err)
		_, certificate := errors.AsType[*tls.CertificateVerificationError](err)
		if !network && !certificate && err != errRedirect {
			err = errors.New("the server's reply could not be used")
		}
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > downloadCap {
		return fmt.Errorf("download refused (HTTP %d or size exceeds %d bytes)", resp.StatusCode, downloadCap)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, downloadCap+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if n > downloadCap || !slices.Equal(hash.Sum(nil), digest) {
		return errors.New("download exceeds size limit or SHA-256 does not match")
	}
	return nil
}

func executableFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0
}

func unpackTool(ctx context.Context, format, payload, tree string, a Asset) error {
	if format == "tar.gz" {
		argv := []string{"tar", "-xzf", payload, "--no-same-owner", "--no-same-permissions", "-C", tree}
		if _, err := execute(ctx, argv, toolTimeout, nil, discardOutput); err != nil {
			return err
		}
	} else {
		if format == "gz" {
			argv := []string{"gzip", "-d", "--", payload}
			if _, err := execute(ctx, argv, toolTimeout, nil, discardOutput); err != nil {
				return err
			}
			payload = strings.TrimSuffix(payload, ".gz")
		}
		if err := os.Chmod(payload, 0755); err != nil {
			return err
		}
		for _, member := range a.Launchers {
			return os.Rename(payload, filepath.Join(tree, member))
		}
	}
	return filepath.WalkDir(tree, normalizeArchiveMember)
}

func normalizeArchiveMember(path string, entry fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	f, err := fileInfo(entry.Info())
	if err != nil || f.UID != os.Geteuid() || (!f.Mode.IsRegular() && !f.Mode.IsDir()) ||
		f.Mode&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 || f.Mode.IsRegular() && f.Links != 1 {
		return fmt.Errorf("unexpected archive member %s", filepath.Base(path))
	}
	mode := fs.FileMode(0644)
	if f.Mode.IsDir() || f.Mode.Perm()&0111 != 0 {
		mode = 0755
	}
	return os.Chmod(path, mode)
}

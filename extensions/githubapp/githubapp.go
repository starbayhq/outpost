// Package githubapp gives a single developer checkout access to one private repository.
package githubapp

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/starbayhq/outpost"
)

// Options are fixed by the build. Use the exact casing reported by GitHub.
type Options struct {
	Slug, Owner, Repository string // Personal App slug, owner login and private repository name.
	PublicOrigin            string // Public owner/repository, without .git.
	Checkout                string // projects/<name>, relative to the configured developer's home.
}

var (
	login = regexp.MustCompile(`^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$`)
	name  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
)

func (o Options) valid() bool {
	owner, repo, _ := strings.Cut(o.PublicOrigin, "/")
	dir, ok := strings.CutPrefix(o.Checkout, "projects/")
	for _, s := range []string{o.Repository, repo, dir} {
		if !name.MatchString(s) || strings.Contains(s, "..") || strings.HasSuffix(s, ".") ||
			strings.HasSuffix(strings.ToLower(s), ".git") {
			return false
		}
	}
	return ok && len(o.Slug) <= 100 && login.MatchString(o.Slug) && o.Slug == strings.ToLower(o.Slug) &&
		len(o.Owner) <= 39 && login.MatchString(o.Owner) && len(owner) <= 39 && login.MatchString(owner) &&
		!strings.EqualFold(o.PublicOrigin, o.Owner+"/"+o.Repository)
}

//go:embed scripts
var files embed.FS

var text = outpost.EmbeddedText(files)

const (
	helper     = "/var/lib/outpost/github-app-credential"
	credential = ".outpost-github-app/credential"
)

// Component returns a factory result for outpost.Main. Outpost rejects an empty name
// before host inspection if the build supplied invalid options.
func (o Options) Component(cfg outpost.Config) outpost.Component {
	if !o.valid() {
		return outpost.Component{}
	}
	common := text("scripts/common.py") + fmt.Sprintf(
		"SLUG, OWNER, REPO, ORIGIN, CHECKOUT, CREDENTIAL = %q, %q, %q, %q, %q, %q\n",
		o.Slug, o.Owner, o.Repository, o.PublicOrigin, o.Checkout, credential)
	auth := text("scripts/auth.py")
	body := common + auth + text("scripts/credential")
	git := common + fmt.Sprintf("HELPER, DIGEST = Path(%q), '%x'\n", helper, sha256.Sum256([]byte(body))) + text("scripts/git.py")
	publish := text("scripts/publish.py")
	return outpost.Component{
		Name: "github-app", Requires: []string{"workbench"},
		Resources: []outpost.Resource{
			outpost.AptPackages("python3", "openssl", outpost.GNUCoreutilsPackage),
			outpost.OwnedFile(helper, body, 0755),
			outpost.Script{Name: "install-key", Kind: "operation", As: "root", Timeout: 3 * time.Minute,
				Summary: "Validate github-app-key and install it for the developer. Supply the numeric App ID and LF on stdin",
				Effect:  "changes", Stdin: "Positive decimal App ID followed by one LF and EOF", Output: "Silent on success. Diagnostics on stderr.",
				Prerequisites: "Dedicated single-repository App, protected key slot and verified developer account.",
				Verify:        "Check the checkout plan and verify private access after setup.",
				Body:          common + auth + publish + fmt.Sprintf("SECRET = Path(%q)\n", outpost.SecretPath("github-app-key")) + outpost.WithGNUCoreutils(text("scripts/install-key"))},
			outpost.Script{Name: "verify", Kind: "operation", As: "developer", Timeout: 5 * time.Minute,
				Summary: "Verify App access and list private refs without printing them",
				Effect:  "read-only", Stdin: "none", Output: "Silent on success. Diagnostics on stderr.",
				Prerequisites: "Installed helper, developer credential, configured checkout and Git 2.53 or newer.",
				Verify:        "Check the exit code and latest attempt in status.",
				Body:          git + text("scripts/verify")},
			outpost.WaitFor(outpost.Script{
				Name: "checkout", Kind: "setup", As: "developer", Timeout: 10 * time.Minute,
				Summary: "Clone " + o.PublicOrigin + " into ~/" + o.Checkout + " if absent, disable origin pushes and add private " + o.Owner + "/" + o.Repository,
				Body:    git + publish + text("scripts/checkout"), Check: git + text("scripts/checkout.check"),
			}, func(f outpost.Facts) (string, error) { return ready(f, cfg.Developer) }),
		},
	}
}

func ready(f outpost.Facts, dev string) (string, error) {
	const wait = "Run github-app/install-key to install developer credentials."
	u, err := f.LookupUser(dev)
	if errors.Is(err, fs.ErrNotExist) {
		return wait, nil
	}
	if err != nil {
		return "", err
	}
	if u.UID < 1000 || u.UID == 65534 || u.Name != dev {
		return "", errors.New("unsafe developer account for GitHub App access")
	}
	file := filepath.Join(u.Home, credential)
	unsafe := errors.New("check the type, ownership and access of the developer home and GitHub App credential path")
	for _, path := range []string{u.Home, filepath.Dir(file), file} {
		if r := f.DevQuery(u, "test", "-L", path); r.Code != 1 || r.Err != "" {
			return "", unsafe
		}
		if path != u.Home {
			r := f.DevQuery(u, "test", "-e", path)
			if r.Code == 1 && r.Err == "" {
				return wait, nil
			}
			if r.Code != 0 || r.Err != "" {
				return "", unsafe
			}
		}
		// A failed lookup below a non-directory or unsearchable parent can look like absence.
		kind, access, last := "-d", "-x", "-w"
		if path == file {
			kind, access, last = "-f", "-r", "-s"
		}
		r := f.DevQuery(u, "test", kind, path, "-a", "-O", path, "-a", access, path, "-a", last, path)
		if r.Code != 0 || r.Err != "" {
			return "", unsafe
		}
	}
	return "", nil
}

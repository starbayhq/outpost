# GitHub App access for one checkout

With this optional extension, Starbay Outpost clones a public project’s default branch into a fresh developer checkout. It gives that checkout a second HTTPS remote named `private`, backed by a separate private repository under a personal GitHub account. The extension never pushes, updates an existing checkout or writes global Git settings.

## Compile the extension

Add the extension to a [custom build](../../docs/build-on-outpost.md). Use the exact case of GitHub’s names. The example uses fictional values. Keep the actual names in your own build. They appear in the binary, installed scripts and plan.

```go
package main

import (
    "github.com/starbayhq/outpost"
    "github.com/starbayhq/outpost/extensions/githubapp"
)

func main() {
    app := githubapp.Options{
        Slug:         "example-app",
        Owner:        "dev",
        Repository:   "example-private",
        PublicOrigin: "example/project",
        Checkout:     "projects/project",
    }
    outpost.Main(app.Component)
}
```

The App slug uses lowercase ASCII letters, digits and single interior hyphens. Account names also accept uppercase letters. The limits are 100 characters for the slug and 39 for an account. Repository names and the single directory below `~/projects` start with an ASCII letter or digit, may also contain dots, underscores or hyphens and have a 100-character limit. Omit `.git` suffixes. Consecutive dots, trailing dots and identical public and private repositories are refused. Invalid options return an empty component name, so `version` rejects the build before host inspection.

Use Outpost’s configured `machine.developer`. The extension requires a matching non-root account with UID at least 1000, excluding 65534, and a real developer-owned home. The built-ins supply [Git 2.53 on Ubuntu 26.04](https://packages.ubuntu.com/en/resolute/git), CA certificates and `~/projects`. The extension declares Ubuntu’s [Python 3](https://packages.ubuntu.com/en/resolute/python3), [OpenSSL](https://packages.ubuntu.com/en/resolute/openssl) and [GNU coreutils](https://packages.ubuntu.com/en/resolute/amd64/gnu-coreutils/filelist) packages. The built-in developer checks already need the GNU commands, including `gnuenv` and `gnutest`, before the extension can run. Use an image that supplies them. Scripts use the Linux `memfd_create` and `renameat2` interfaces.

## Install the key and checkout

1. Create a dedicated [GitHub App](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/registering-a-github-app) under the personal account that owns the private repository. Grant only repository Contents read and write, with the implicit Metadata read permission. Install it once, on that same account. Choose selected repositories and select only the standalone private repository. A fork is refused. Generate an unencrypted RSA private key and protect it outside your repository.
2. On a fresh target, follow the [custom installer guide](../../docs/build-on-outpost.md#install-a-custom-binary) with permission to install. Use the installed command name throughout. Check `starbay-outpost version --json` and `starbay-outpost operations --json`. Prepare and review the [configuration](../../docs/cli.md#configuration). As root, review `starbay-outpost plan` and get separate approval for `starbay-outpost apply` to install the helper and operations. The checkout reports `waiting` until the developer credential exists.
3. Supply the key and numeric App ID through separate protected inputs. The ID file must contain one positive decimal integer of at most 19 digits, without leading zeros, followed by a single LF and EOF. Supply only the PEM to `secret`, up to 16 KiB. Use protected pipes or root-only files and keep both inputs out of arguments, logs, terminal history and configuration.
4. Only after the key installation succeeds, review the new checkout plan. Confirm the origin, private repository and destination before approving apply. Verification is a separate operation that contacts GitHub. Each named run starts immediately and records an attempt.

Run each command separately in the authorized root session. Stop on failure. The owner supplies protected inputs. Agents need explicit permission for each change and named run and must use the [reviewed plan ID](../../docs/cli.md#apply) for noninteractive apply.

```sh
starbay-outpost secret github-app-key < /root/app-key.input
starbay-outpost run github-app/install-key < /root/app-id.input
starbay-outpost plan
```

After review and approval, run `starbay-outpost apply` and confirm the plan in the terminal. Once setup completes, run verification if authorized.

```sh
starbay-outpost run github-app/verify
starbay-outpost status
```

The [secret slot](../../docs/security.md#secret-storage) is `/etc/outpost/secrets/github-app-key`, root:root mode `0600`. The root operation checks its parents, ownership, mode and link count. It verifies the App and permissions before sending the validated record over stdin through `runuser`. The developer process publishes the ID and key together in `~/.outpost-github-app/credential` at `0600` inside a `0700` directory.

**Anyone who can read the developer’s files can use the App key directly.** Keep this App dedicated to the one repository. Do not broaden its permissions or installations. Keep key material away from agents and containers that should have no repository access. The developer controls the checkout, Git settings and credential file. The helper limits what it returns to Git. It cannot restrict another program with the same file access.

## What gets checked

On installation and on each credential request, the extension signs a short-lived [App JWT](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app) with OpenSSL. It checks the [App and installation](https://docs.github.com/en/rest/apps/apps) against the compiled slug, owner and permissions. The single active installation must match the same personal account and select repositories individually. A metadata-only token lets the helper [list every accessible repository](https://docs.github.com/en/rest/apps/installations#list-repositories-accessible-to-the-app-installation) before requesting a [Contents write token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app) scoped to that sole repository’s numeric ID. API redirects, pagination and unexpected credentials fail the check. The helper accepts both [opaque and JWT-format installation tokens](https://github.blog/changelog/2026-05-15-github-app-installation-tokens-per-request-override-header/). Tokens stay in memory.

The root-owned helper at `/var/lib/outpost/github-app-credential` handles [Git’s credential protocol](https://git-scm.com/docs/gitcredentials) only for the exact `https://github.com/OWNER/REPOSITORY.git` destination. A successful `get` returns the installation token as the HTTP password to Git. It ignores `store` and `erase`. Avoid printing credentials with `git credential fill` or running the helper by hand.

Setup runs as the developer with isolated Git configuration. It clones over anonymous HTTPS with redirects and terminal prompts disabled. It stages a fresh clone under `~/projects`, sets `push.default=nothing`, disables the push URL for `origin` and adds `private`. It publishes only into a vacant path, including when an empty directory appears mid-clone. A private push is a separate developer decision requiring an explicit destination and refspec. These settings guard against mistakes. A developer can still change them or use another URL.

The probe checks file metadata, the helper digest, the checkout’s local settings and whether `HEAD` resolves to a commit. It reads no secret contents, contacts no remote and makes no checkout changes. Verification requires the checkout and Git 2.53 or newer. It uses [Git’s proactive HTTP authentication](https://github.com/git/git/blob/v2.53.0/Documentation/config/http.adoc#L58-L77) to ask the helper for credentials even if the repository became public. It runs `git ls-remote` with [credential prompts disabled](https://github.com/git/git/blob/v2.53.0/credential.c#L246-L264) and discards the output. A successful verification establishes read access and the API’s permission grant. It does not test branch protection or attempt a push.

## Conflicts and recovery

The extension refuses unsafe owners, writable-by-others directories and files, links and conflicting configuration. System and developer Git files may contain one setting each for `user.name`, `user.email`, `init.defaultBranch`, `core.editor`, `color.ui` and `pull.rebase`. Includes, extra helpers, URL rewrites, `~/.netrc` and custom transports require manual resolution. Probe exit 2 means inspection could not establish a safe checkout. An occupied target is preserved. Keep other writers out during setup and rotation. After an interruption, inspect the target and any temporary directories before retrying.

For rotation, store the new key, run `github-app/install-key` with the App ID again, then run `github-app/verify` before revoking the previous key. A failed API check leaves the installed developer credential unchanged. The root slot already holds the new input. A changed App or private repository needs manual retirement of the previous developer credential and a fresh checkout. Changing the build or deleting a local file does not revoke credentials on GitHub.

## Offline checks

Run `go test ./extensions/githubapp` and, on Linux with Git, Python 3.10 or newer and OpenSSL, `python3 -IB extensions/githubapp/scripts_test.py` from the repository root. The Go tests exercise the catalog, identities and read-only CLI against the fake host. Script tests use a generated RSA key, simulated HTTPS responses and a temporary local Git repository. Real account switching, GitHub authentication and a live checkout still need verification on a disposable host.

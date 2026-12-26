#!/usr/bin/env bash
# Local checks use only this checkout, cached Go dependencies and temporary fixtures.
set -euo pipefail
cd "$(dirname -- "$0")/.."
export GOWORK=off GOPROXY=off GOTOOLCHAIN=local

if [[ $(uname -s) == Linux ]]; then
    missing=()
    for tool in /usr/bin/{git,jq,openssl,python3}; do
        if [[ ! -x $tool ]]; then missing+=("$tool"); fi
    done
    if ((${#missing[@]})); then
        echo "Linux extension fixtures need ${missing[*]}." >&2
        exit 1
    fi
fi

# Include untracked sources and examples, but never scan Git's private storage
# or what the website installs and copies.
unformatted=$(find . \( -name .git -o -path ./website/node_modules -o -path ./website/.source \) -prune -o -type f -name '*.go' -exec gofmt -l {} +)
if [[ -n $unformatted ]]; then printf '%s\n' "$unformatted" >&2; exit 1; fi
if command -v shellcheck >/dev/null && git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    bash tests/shellcheck.sh
else
    echo 'Skipping ShellCheck. It needs shellcheck and a Git checkout.'
fi
# Go embed cannot cross module roots. Keep the rehearsal on the exact starter.
cmp examples/personal/coding-box.toml cmd/agent-outpost/testdata/coding-box.toml
for module in . examples/{personal,discourse,webapp}; do
    echo "Checking $module"
    go -C "$module" vet -mod=readonly ./...
    go -C "$module" test -mod=readonly -count=1 ./...
done
go test -mod=readonly -count=1 -ldflags '-X github.com/starbayhq/outpost/internal/paths.Command=ops-outpost' ./internal/cli
for arch in amd64 arm64; do
    echo "Vetting linux/$arch"
    GOOS=linux GOARCH=$arch CGO_ENABLED=0 go vet -mod=readonly ./...
done
shasum -a 256 -c branding/SHA256SUMS
if [[ $(uname -s) == Linux ]]; then
    python3 -IB tests/install_custom.py
    for check in extensions/*/scripts_test.sh; do bash "$check"; done
    for check in extensions/*/*_test.py; do python3 -IB "$check"; done
else
    echo 'Skipping Linux-only installer and extension tests.'
fi

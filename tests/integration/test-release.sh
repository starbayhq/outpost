#!/usr/bin/env bash
# Host-only release controls. The synthetic Linux program is compiled but never run.
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd -P)
repo=$(cd -- "$here/../.." && pwd -P)
tmp=$(cd -- "${TMPDIR:-/tmp}" && pwd -P)
work=$(mktemp -d "$tmp/outpost-it-build.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work"/{source/{cmd/starbay-outpost,internal/version,packaging},cache,modules,tmp}
export GOCACHE="$work/cache" GOMODCACHE="$work/modules" TMPDIR="$work/tmp"
export GOTOOLCHAIN=local GOTELEMETRY=off GOENV=off GOWORK=off GOPROXY=off GOSUMDB=off SOURCE_DATE_EPOCH=946684800
cd "$work/source"
cp -- "$repo"/{LICENSE,THIRD-PARTY-NOTICES.md} .
cp -- "$repo"/packaging/{build-release.go,install.sh} packaging/
printf 'module github.com/starbayhq/outpost\n\ngo 1.23\n' >go.mod
printf 'package version\nconst Version = "0.0.0-fixture"\n' >internal/version/version.go
printf 'package main\nfunc main() {}\n' >cmd/starbay-outpost/main.go
go build -mod=readonly -trimpath -o "$work/builder" ./packaging/build-release.go
"$work/builder" -out "$work/first" >"$work/printed"
cmp "$work/printed" "$work/first/SHA256SUMS"
# A write to read-only stdout fails after the archives and checksums are published.
if "$work/builder" -out "$work/second" 1</dev/null 2>"$work/print-error"; then
    echo 'Release builder succeeded with read-only stdout.' >&2
    exit 1
fi
grep -Fq 'write /dev/stdout' "$work/print-error"
diff -rq -- "$work/first" "$work/second"
# Exercise the detached manifest signature with an ephemeral fixture signer.
ssh-keygen -q -t ed25519 -N '' -C fixture -f "$work/key"
printf 'release %s\n' "$(<"$work/key.pub")" >"$work/signers"
sums=$work/first/SHA256SUMS
ssh-keygen -q -Y sign -f "$work/key" -n starbay-outpost "$sums"
verify() { ssh-keygen -q -Y verify -f "$work/signers" -I release -n starbay-outpost -s "$sums.sig"; }
verify <"$sums"
if verify <<< 'changed' 2>/dev/null; then exit 1; fi
(cd "$work/first" && shasum -a 256 -c SHA256SUMS)
check=(python3 -IB "$here/check-release.py")
reject() {
    local reason=$1
    shift
    if "${check[@]}" "$archive" "$@" >"$work/result" 2>&1 || ! grep -Fq "$reason" "$work/result"; then
        echo "Expected rejection: $reason" >&2
        exit 1
    fi
}
printf 'different\n' >"$work/wrong"
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch GOAMD64=v1 GOARM64=v8.0 GOFLAGS='' \
        go build -mod=readonly -trimpath -buildvcs=false -ldflags='-buildid= -s -w' -o "$work/expected" ./cmd/starbay-outpost
    sha=$(shasum -a 256 "$work/expected" | cut -d' ' -f1)
    archive=$work/first/starbay-outpost-0.0.0-fixture-linux-$arch.tar.gz
    "${check[@]}" "$archive" THIRD-PARTY-NOTICES.md packaging/install.sh "$arch" "$sha"
    python3 -IB -c 'import os,sys,tarfile; t=tarfile.open(sys.argv[1]); assert {m.mtime for m in t}=={int(os.environ["SOURCE_DATE_EPOCH"])}' "$archive"
    reject 'Release notice differs' "$work/wrong" packaging/install.sh "$arch" "$sha"
    cp "$work/wrong" LICENSE
    reject 'License differs' THIRD-PARTY-NOTICES.md packaging/install.sh "$arch" "$sha"
    cp "$repo/LICENSE" LICENSE
    reject 'Installer differs' THIRD-PARTY-NOTICES.md "$work/wrong" "$arch" "$sha"
    reject 'Release payload differs' THIRD-PARTY-NOTICES.md packaging/install.sh "$arch" bad
done
printf 'Repeat builds, licenses, notices, installers and payload digests passed for both targets.\n'

#!/usr/bin/env bash
# Each group gets a fresh guest. The host only stages reviewed test inputs.
set -euo pipefail
here=$(cd -- "$(dirname -- "$0")" && pwd -P)
# shellcheck source=tests/integration/lib.sh
source "$here/lib.sh"
usage() {
    echo 'Usage: run.sh --arch amd64|arm64 [--allow-experimental-platform] --release-dir DIR --expect-binary-sha256 HEX [--dry-run] [all|fresh|existing|refusals|platform|agents]'
}
arch=amd64 dist='' expected='' selected=all opt_in=false dry=false
while (($#)); do
    case $1 in
        --arch|--release-dir|--expect-binary-sha256)
            [[ -n ${2:-} ]] || { usage >&2; exit 2; }
            case $1 in
                --arch) arch=$2 ;;
                --release-dir) dist=$2 ;;
                --expect-binary-sha256) expected=$2 ;;
            esac
            shift ;;
        --allow-experimental-platform) opt_in=true ;;
        --dry-run) dry=true ;;
        --help|-h) usage; exit 0 ;;
        all|fresh|existing|refusals|platform|agents) selected=$1; [[ $# == 1 ]] || { usage >&2; exit 2; } ;;
        *) usage >&2; exit 2 ;;
    esac
    shift
done
[[ $arch == amd64 || $arch == arm64 ]] || { usage >&2; exit 2; }
[[ $arch != arm64 || $opt_in == true ]] || { echo 'Pass --allow-experimental-platform on arm64.' >&2; exit 2; }
if ! "$dry" && [[ ! -d $dist || ! $expected =~ ^[0-9a-f]{64}$ ]]; then
    echo 'A reviewed release directory and its independently supplied ELF digest are required.' >&2; exit 2
fi
if [[ $selected == all ]]; then
    args=(--arch "$arch")
    if [[ -n $dist ]]; then args+=(--release-dir "$dist"); fi
    if [[ -n $expected ]]; then args+=(--expect-binary-sha256 "$expected"); fi
    if "$opt_in"; then args+=(--allow-experimental-platform); fi
    if "$dry"; then args+=(--dry-run); fi
    rc=0
    for group in fresh existing refusals platform; do bash "$0" "${args[@]}" "$group" || rc=1; done
    exit "$rc"
fi
image=resolute
case $selected in
    fresh) cases=(01-readonly 02-config 03-first-apply 04-workbench 05-path 06-repeat) ;;
    existing) cases=(07-preserve 08-developer-writes) ;;
    refusals) cases=(09-lock-conflict) ;;
    platform) cases=(10-platform); image=noble ;;
    agents) cases=(11-agents) ;;
esac
for id in "${cases[@]}"; do [[ -f $here/scenarios/$id.sh ]]; done
printf '%s on ubuntu:%s (%s): %s\n' "$selected" "$image" "$arch" "${cases[*]}"
if "$dry"; then exit 0; fi

entry=$(awk -v arch="$arch" 'NF == 2 && $2 ~ ("^starbay-outpost-[0-9][a-zA-Z0-9._+-]*-linux-" arch "[.]tar[.]gz$") {
    print $1, $2; count++ } END {exit count != 1}' "$dist/SHA256SUMS")
read -r sum archive <<<"$entry"
[[ $sum =~ ^[0-9a-f]{64}$ && $(shasum -a 256 -- "$dist/$archive" | cut -d' ' -f1) == "$sum" ]]
python3 -IB "$here/check-release.py" "$dist/$archive" "$here/../../THIRD-PARTY-NOTICES.md" \
    "$here/../../packaging/install.sh" "$arch" "$expected"
work=$(mktemp -d /tmp/outpost-it.XXXXXXXXXXXX)
cleanup() {
    local rc=$?
    trap - EXIT
    if [[ -n $created_machine ]]; then machine_delete "$created_machine" || rc=1; fi
    rm -rf -- "$work"
    list_remaining || rc=1
    exit "$rc"
}
trap cleanup EXIT
nonce=$(LC_ALL=C tr '[:upper:]' '[:lower:]' <<<"${work##*.}")
name=outpost-it-lean-$arch-$nonce
interrupted=0
trap 'interrupted=1' INT TERM HUP
machine_create "$name" "$arch" "$image" ituser true
trap 'exit 1' INT TERM HUP
((interrupted == 0))
if [[ $selected == fresh || $selected == existing ]]; then
    machine_exec "$name" root bash -ceu '
        probe=$(mktemp -d /opt/outpost-it-archive.XXXXXXXX); trap "rm -rf -- \"\$probe\"" EXIT
        mkdir -p -- "$probe/input/bin" "$probe/unpacked"; printf "probe\n" >"$probe/input/bin/file"
        /usr/bin/tar --format=ustar -czf "$probe/probe.tar.gz" -C "$probe" input
        /usr/bin/tar -xzf "$probe/probe.tar.gz" --no-same-owner --no-same-permissions -C "$probe/unpacked" || {
            echo "Archive check failed: this guest cannot unpack archives. Translated amd64 on Apple Silicon has this limitation. Run amd64 cases 01–08 in a full VM." >&2; exit 1; }'
fi
COPYFILE_DISABLE=1 tar --format ustar --uid 0 --gid 0 --uname root --gname root \
    -czf "$work/suite.tgz" -C "$here" guest scenarios
suite_sum=$(shasum -a 256 "$work/suite.tgz" | cut -d' ' -f1)
stage=/var/lib/outpost-it
machine_exec "$name" ituser mkdir -m 0700 -- /home/ituser/inbox
machine_push "$name" "$work/suite.tgz" "$dist/$archive" inbox/
if [[ $selected == agents ]]; then
    browser=$here/../../extensions/browser/scripts
    for tool in outpost-browser outpost-desktop; do
        cat "$browser/webkit.py" "$browser/$tool" >"$work/$tool"
    done
    machine_push "$name" "$here/../../extensions/usermanager/scripts/outpost-job" \
        "$work/outpost-browser" \
        "$work/outpost-desktop" \
        "$here/../../extensions/workspace/scripts/outpost-workspace" \
        "$here/../../extensions/workspace/scripts/outpost-checkpoint" \
        "$here/../../extensions/workspace/checkpoint_test.py" inbox/
fi
machine_exec "$name" root bash -ceu '
    install -d -m 0755 -- "$1"
    cd "$1"
    cp -- /home/ituser/inbox/suite.tgz .
    printf "%s  suite.tgz\n" "$2" | sha256sum --check --strict -
    python3 -IB -m tarfile --filter data -e suite.tgz .
' bash "$stage" "$suite_sum"
machine_exec "$name" root bash "$stage/guest/prepare-releases.sh" "$archive" "$sum" "$expected" "$selected"
for id in "${cases[@]}"; do
    printf 'Running %s on %s.\n' "$id" "$arch"
    if ! machine_exec "$name" root env "OUTPOST_IT_ARCH=$arch" "OUTPOST_IT_IMAGE=$image" bash "$stage/scenarios/$id.sh"; then
        if machine_exec "$name" root test -f "$stage/private/output"; then
            evidence=$(mktemp -d /tmp/outpost-it-failure.XXXXXXXX)
            (umask 077; machine_exec "$name" root cat "$stage/private/output" >"$evidence/cli-output")
            printf 'Private CLI output retained in %s.\n' "$evidence" >&2
        fi
        exit 1
    fi
    printf 'PASS %s on %s.\n' "$id" "$arch"
done

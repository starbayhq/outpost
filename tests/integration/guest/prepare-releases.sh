#!/usr/bin/env bash
set -euo pipefail
guest=$(cd -- "$(dirname -- "$0")" && pwd -P)
# shellcheck source=tests/integration/guest/guard.sh
source "$guest/guard.sh"
cd /var/lib/outpost-it
archive=$1 sum=$2 expected=$3 group=$4
arch=$(dpkg --print-architecture)
# The disposable guest provides its distribution metadata.
# shellcheck disable=SC1091
printf 'Fixture Ubuntu %s, dpkg %s, machine %s, kernel %s, virtualization %s, PID 1 %s.\n' \
    "$(. /etc/os-release && printf '%s' "$VERSION_ID")" "$arch" "$(uname -m)" "$(uname -r)" \
    "$(systemd-detect-virt)" "$(cat /proc/1/comm)"
[[ $(id -u) == 0 && $archive =~ ^starbay-outpost-([0-9][a-zA-Z0-9._+-]*)-linux-(amd64|arm64)\.tar\.gz$ ]]
version=${BASH_REMATCH[1]} target=${BASH_REMATCH[2]}
[[ $arch == "$target" && $sum =~ ^[0-9a-f]{64}$ && $expected =~ ^[0-9a-f]{64}$ ]]
cp -- "/home/ituser/inbox/$archive" .
printf '%s  %s\n' "$sum" "$archive" | sha256sum --check --strict -
python3 -IB -m tarfile --filter data -e "$archive" .
release=$PWD/${archive%.tar.gz}
printf '%s  %s/bin/starbay-outpost\n' "$expected" "$release" | sha256sum --check --strict -
flags=()
if [[ $arch == arm64 ]]; then flags=(--allow-experimental-platform); fi
snapshot() { bash "$guest/snapshot.sh"; }
if [[ $group == platform ]]; then
    ln -sT "$release/bin" bin
    before=$(snapshot)
    rc=0
    "$release/install.sh" --allow-experimental-platform || rc=$?
    [[ $rc == 3 && $(snapshot) == "$before" ]]
    exit 0
fi
launcher=/usr/local/bin/starbay-outpost
base=/opt/outpost
[[ ! -e $launcher && ! -L $launcher && ! -e $base && ! -L $base ]]
selected() {
    [[ $(readlink "$base/current") == "$1" && $(realpath -e "$launcher") == "$base/$1/bin/starbay-outpost" ]]
}
refuse_activation() {
    local want=$1 before rc=0
    shift
    before=$(snapshot)
    "$@" "${flags[@]}" || rc=$?
    [[ $rc == "$want" && $(snapshot) == "$before" ]]
}
if [[ $group == fresh ]]; then
    before=$(snapshot)
    "$release/install.sh" --dry-run "${flags[@]}"
    [[ $(snapshot) == "$before" ]]
    refuse_activation 1 "$release/install.sh" --activate
    refuse_activation 2 "$release/install.sh" --activate=
    refuse_activation 2 "$release/install.sh" --activate=relative
    (set -C; printf 'foreign fixture\n' >"$launcher")
    before=$(snapshot)
    rc=0
    "$release/install.sh" "${flags[@]}" || rc=$?
    [[ $rc == 1 && $(snapshot) == "$before" ]]
    rm -- "$launcher"

    next=$version-activation-fixture
    upgrade=$PWD/starbay-outpost-$next-linux-$arch
    cp -a -- "$release" "$upgrade"
    printf '%s\n' "$next" >"$upgrade/VERSION"
    # Distinguish the installer bytes without changing its behavior.
    mkdir -m 0755 -- first
    prior=$PWD/first/${release##*/}
    cp -a -- "$release" "$prior"
    printf '\n# First release fixture\n' >>"$prior/install.sh"
    release=$prior
fi
"$release/install.sh" "${flags[@]}"
[[ $(readlink "$launcher") == "$base/current/bin/starbay-outpost" ]]
selected "$version"
printf '%s  %s\n' "$expected" "$launcher" | sha256sum --check --strict -
cmp -s "$release/THIRD-PARTY-NOTICES.md" "$base/$version/THIRD-PARTY-NOTICES.md"
if [[ $group == fresh ]]; then
    before=$(snapshot)
    "$release/install.sh" "${flags[@]}"
    [[ $(snapshot) == "$before" ]]

    mv "$base/$version/THIRD-PARTY-NOTICES.md" "$PWD/notice"
    refuse_activation 1 "$upgrade/install.sh"
    mv "$PWD/notice" "$base/$version/THIRD-PARTY-NOTICES.md"
    "$upgrade/install.sh" "${flags[@]}"
    selected "$next"

    # Model an interruption after publishing the version directory, before switching current.
    ln -sTf -- "$version" "$base/current"
    before=$(snapshot)
    "$upgrade/install.sh" "${flags[@]}"
    [[ $(snapshot) == "$before" ]]
    printf 'fixture difference\n' >>"$upgrade/bin/starbay-outpost"
    refuse_activation 1 "$upgrade/install.sh" --activate
    cp -- "$release/bin/starbay-outpost" "$upgrade/bin/starbay-outpost"
    (
        # The controller can hold the runtime lock while the installer takes the /opt lock.
        state=/var/lib/outpost
        mkdir -m 0755 -- "$state"
        trap 'rm -f -- "$state/lock"; rmdir -- "$state"' EXIT
        install -m 0600 -- /dev/null "$state/lock"
        exec 8<>"$state/lock"
        flock --exclusive 8
        timeout 30 "$upgrade/install.sh" --activate "${flags[@]}" 8>&-
    )
    selected "$next"

    before=$(snapshot)
    "$upgrade/install.sh" --activate "${flags[@]}"
    "$release/install.sh" "${flags[@]}"
    preview=$("$upgrade/install.sh" --dry-run --activate="$release" "${flags[@]}")
    [[ $preview == "Version $version is already installed and identical."$'\n'"Would point $base/current at $version." &&
        $(snapshot) == "$before" ]]

    # The verified newer installer bytes must not substitute for the older source's installer.
    refuse_activation 1 "$upgrade/install.sh" --activate="$PWD/${archive%.tar.gz}"
    chmod g+w -- "${release%/*}"
    refuse_activation 1 "$upgrade/install.sh" --activate="$release"
    chmod g-w -- "${release%/*}"
    ln -sTf -- "./$next" "$base/current"
    refuse_activation 1 "$upgrade/install.sh" --activate="$release"
    ln -sTf -- "$next" "$base/current"
    "$upgrade/install.sh" --activate="$release" "${flags[@]}"
    selected "$version"
    diff -qr --no-dereference -- "$release" "$base/$version"
    diff -qr --no-dereference -- "$upgrade" "$base/$next"
    before=$(snapshot)
    "$upgrade/install.sh" --activate="$release" "${flags[@]}"
    [[ $(snapshot) == "$before" ]]
fi

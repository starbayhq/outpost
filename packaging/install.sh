#!/bin/sh
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
unset CDPATH

help() {
    cat <<'EOF'
Usage: ./install.sh [--dry-run] [--activate[=/absolute/source]] [--allow-experimental-platform]
Install this unpacked release offline as root on Ubuntu 26.04.
Verify and unpack the archive in a directory controlled by root before running this script.
Pass --allow-experimental-platform on arm64. Use --dry-run to preview changes.
Use --activate to select this release when it is already installed.
Use --activate=/absolute/source to select a different verified unpacked release.
A default reinstall preserves an existing current selection.

To remove the installed program manually:
1. Check that /usr/local/bin/starbay-outpost points to /opt/outpost/current/bin/starbay-outpost, then remove that link.
2. Remove the installed version directories and the current link in /opt/outpost, then remove the empty directory.
EOF
}

fail() { printf '%s\n' "$*" >&2; exit 1; }
unsupported() { printf '%s\n' "$*" >&2; exit 3; }
exists() { [ -e "$1" ] || [ -L "$1" ]; }
# Protect trailing newlines in a foreign link target from shell substitution.
link_value() { readlink -n -- "$1" && printf '.'; }
valid_version() {
    case "$1" in ''|*[!a-zA-Z0-9._+-]*|[!0-9]*) return 1 ;; esac
}

preview=false
activate=false
source_dir=
experimental=false
for option do
    case $option in
        --help|-h) help; exit 0 ;;
        --dry-run) preview=true ;;
        --activate) activate=true; source_dir= ;;
        --activate=/*) activate=true; source_dir=${option#*=} ;;
        --activate=*) printf '%s\n' '--activate requires an absolute source directory.' >&2; exit 2 ;;
        --allow-experimental-platform) experimental=true ;;
        *) printf 'Unknown installer option: %s\n' "$option" >&2; exit 2 ;;
    esac
done

# Read each release identifier once. Never evaluate os-release as a shell script.
target_release() {
    awk '
        function matches(key, value) {
            return $0 == key value || $0 == key "\"" value "\"" || $0 == key "\047" value "\047"
        }
        { sub(/^[ \t\r]+/, ""); sub(/[ \t\r]+$/, "") }
        /^ID([ \t=]|$)/         { ids++; ok += matches("ID=", "ubuntu") }
        /^VERSION_ID([ \t=]|$)/ { versions++; ok += matches("VERSION_ID=", "26.04") }
        END { exit !(ids == 1 && versions == 1 && ok == 2) }
    ' /etc/os-release
}

[ "$(id -u)" = 0 ] || fail "Run the installer as root."
if [ "$(uname -s)" != Linux ] || ! target_release; then unsupported "Ubuntu 26.04 is required."; fi
arch=$(dpkg --print-architecture) || unsupported "Could not read the dpkg architecture."
case $arch in
    amd64) ;;
    arm64) "$experimental" || unsupported "Pass --allow-experimental-platform to install on arm64." ;;
    *) unsupported "Unsupported dpkg architecture: $arch." ;;
esac
pid1=
if ! IFS= read -r pid1 < /proc/1/comm || [ "$pid1" != systemd ]; then
    unsupported "Installation requires systemd as PID 1. Could not confirm it on this machine."
fi
# Read the ELF identification and machine fields without executing the payload.
payload_arch() {
    header=$(od -An -v -N6 -tx1 -- "$1") || return 1
    [ "$(printf '%s' "$header" | tr -d '[:space:]')" = 7f454c460201 ] || return 1
    machine=$(od -An -v -j18 -N2 -tx1 -- "$1") || return 1
    case $(printf '%s' "$machine" | tr -d '[:space:]') in
        3e00) echo amd64 ;;
        b700) echo arm64 ;;
        *) return 1 ;;
    esac
}

check_layout() (
    cd -P -- "$1" || exit 1
    [ -d bin ] && [ ! -L bin ] || exit 1
    for file in install.sh bin/starbay-outpost LICENSE THIRD-PARTY-NOTICES.md VERSION; do
        [ -f "$file" ] && [ ! -L "$file" ] || exit 1
    done
    [ -s THIRD-PARTY-NOTICES.md ] || exit 1
    unexpected=$(find . -mindepth 1 ! -path ./bin ! -path ./bin/starbay-outpost \
        ! -path ./install.sh ! -path ./LICENSE ! -path ./THIRD-PARTY-NOTICES.md ! -path ./VERSION -print -quit) || exit 1
    [ -z "$unexpected" ]
)
check_installed() (
    [ -d "$1" ] && [ ! -L "$1" ] && check_layout "$1" || exit 1
    cd -P -- "$1" || exit 1
    [ "$(cat VERSION)" = "$2" ] || exit 1
    wrong=$(find . \( ! -uid 0 -o ! -gid 0 -o \( -type d ! -perm 0755 \) -o \
        \( -type f \( -path ./bin/starbay-outpost -o -path ./install.sh \) ! -perm 0755 \) -o \
        \( -type f ! -path ./bin/starbay-outpost ! -path ./install.sh ! -perm 0644 \) \) -print -quit) || exit 1
    [ -z "$wrong" ]
)
trusted_directory() {
    [ -d "$1" ] && [ ! -L "$1" ] || fail "Expected a real directory at $1."
    unsafe=$(find "$1" -maxdepth 0 \( ! -uid 0 -o -perm /022 \) -print) || exit 1
    [ -z "$unsafe" ] || fail "Expected $1 to be owned by root and writable only by root."
}

cd -P -- "${source_dir:-$(dirname -- "$0")}"
ancestor=$PWD
while :; do
    trusted_directory "$ancestor"
    [ "$ancestor" != / ] || break
    ancestor=${ancestor%/*}
    ancestor=${ancestor:-/}
done
check_layout . || fail "The unpacked release has missing or unexpected entries."
unsafe=$(find . \( ! -uid 0 -o -perm /022 \) -print -quit)
[ -z "$unsafe" ] || fail "Release inputs must be owned by root and writable only by root. Verify and unpack again in root-controlled staging."
version=$(cat VERSION)
valid_version "$version" || fail "VERSION must contain a path-safe release number."
release_arch=$(payload_arch bin/starbay-outpost) || unsupported "Expected a Linux amd64 or arm64 ELF64 release binary."
[ "$release_arch" = "$arch" ] || unsupported "The release binary is for $release_arch. This machine uses $arch."
case ${PWD##*/} in
    starbay-outpost-*-linux-*) [ "${PWD##*/}" = "starbay-outpost-$version-linux-$release_arch" ] ||
        unsupported "The release directory name and binary architecture or version disagree." ;;
esac
base=/opt/outpost
target=$base/$version
launcher=/usr/local/bin/starbay-outpost
command_path=$base/current/bin/starbay-outpost
for parent in / /opt /usr /usr/local /usr/local/bin; do trusted_directory "$parent"; done
# Lock the existing parent directory without creating a lock file, even on first install.
exec 9</opt
flock --exclusive 9
if exists "$base"; then trusted_directory "$base"; fi
if exists "$launcher"; then
    [ -L "$launcher" ] && [ "$(link_value "$launcher")" = "$command_path." ] ||
        fail "A different entry exists at $launcher. Inspect it and move it aside before installing."
fi

active=
if exists "$base/current"; then
    [ -L "$base/current" ] || fail "Expected a Starbay Outpost release link at $base/current."
    active=$(link_value "$base/current")
    active=${active%.}
    if ! valid_version "$active" || ! check_installed "$base/$active" "$active"; then
        fail "The current link does not identify an installed Starbay Outpost release. Inspect $base/current."
    fi
fi

installed=false
if exists "$target"; then
    if ! check_installed "$target" "$version" || ! diff -qr --no-dereference -- . "$target" >/dev/null; then
        fail "The existing $target differs from this release. Inspect it before continuing."
    fi
    installed=true
    printf 'Version %s is already installed and identical.\n' "$version"
elif "$activate"; then
    fail "Version $version is not installed. Install it before using --activate."
fi

# Preserve the active release on a default reinstall.
# Complete a missing current link when retrying an interrupted first install.
switch=false
if [ "$active" != "$version" ] && { [ -z "$active" ] || ! "$installed" || "$activate"; }; then
    switch=true
fi
link=false
if ! exists "$launcher"; then link=true; fi
if "$preview"; then
    if [ ! -d "$base" ]; then printf 'Would create %s.\n' "$base"; fi
    if ! "$installed"; then printf 'Would install version %s in %s.\n' "$version" "$target"; fi
    if "$switch"; then printf 'Would point %s/current at %s.\n' "$base" "$version"; fi
    if "$link"; then printf 'Would link %s to %s.\n' "$launcher" "$command_path"; fi
    exit 0
fi
if "$installed" && ! "$switch" && ! "$link"; then exit 0; fi
umask 022
if [ ! -d "$base" ]; then
    install -d -o root -g root -m 0755 -- "$base"
    printf 'Created %s.\n' "$base"
fi
if ! "$installed" || "$switch"; then
    stage=$(mktemp -d -- "$base/.install.XXXXXXXX")
    trap 'rm -rf -- "$stage"' EXIT
    trap 'exit 1' HUP INT TERM
    if ! "$installed"; then
        install -d -o root -g root -m 0755 -- "$stage/release" "$stage/release/bin"
        install -o root -g root -m 0644 -- LICENSE THIRD-PARTY-NOTICES.md VERSION "$stage/release/"
        install -o root -g root -m 0755 -- install.sh "$stage/release/"
        install -o root -g root -m 0755 -- bin/starbay-outpost "$stage/release/bin/"
        [ "$(payload_arch "$stage/release/bin/starbay-outpost")" = "$arch" ] || fail "The staged binary changed architecture."
        check_installed "$stage/release" "$version" || fail "The staged release failed validation."
        diff -qr --no-dereference -- . "$stage/release" >/dev/null || fail "The staged files differ from the verified source."
        mv -nT -- "$stage/release" "$target"
        [ ! -e "$stage/release" ] || fail "Another entry appeared at $target."
        printf 'Installed version %s in %s.\n' "$version" "$target"
    fi
    if "$switch"; then
        ln -s -- "$version" "$stage/current"
        mv -Tf -- "$stage/current" "$base/current"
        printf 'Pointed %s/current at %s.\n' "$base" "$version"
    fi
fi
if "$link"; then
    ln -sT -- "$command_path" "$launcher"
    printf 'Linked %s to %s.\n' "$launcher" "$command_path"
fi

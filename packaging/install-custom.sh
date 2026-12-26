#!/bin/bash
# Install one trusted, owner-built Outpost binary from stdin. No host configuration.
set -euo pipefail
shopt -u nocasematch
export LC_ALL=C PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077

usage() { echo 'Usage: install-custom.sh NAME SHA256 [--allow-experimental-platform] < BINARY'; }
fail() { echo "$1" >&2; exit "${2:-1}"; }
if [[ $# == 1 && ( $1 == --help || $1 == -h ) ]]; then usage; exit 0; fi
[[ ( $# == 2 || ( $# == 3 && $3 == --allow-experimental-platform ) ) &&
   $1 =~ ^[a-z0-9][a-z0-9-]{0,62}$ && $2 =~ ^[0-9a-f]{64}$ ]] || { usage >&2; exit 2; }
name=$1 digest=$2
case $name in
    fd|mise|gh|rex|tree-sitter|codex|outpost-job|outpost-browser|outpost-desktop|outpost-workspace|outpost-checkpoint) fail "Outpost reserves $name for a managed launcher." 2 ;;
esac
[[ $EUID == 0 ]] || fail 'Run the installer as root.'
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
if ! target_release || [[ $(< /proc/1/comm) != systemd ]]; then
    fail 'Ubuntu 26.04 with systemd is required.' 3
fi
arch=$(dpkg --print-architecture) || fail 'Could not read the dpkg architecture.' 3
case $arch in
    amd64) machine=3e00 ;;
    arm64) [[ $# == 3 ]] || fail 'Pass --allow-experimental-platform for arm64.' 3
           machine=b700 ;;
    *) fail 'Unsupported architecture.' 3 ;;
esac

directory() {
    local path=$1 mode
    [[ -d $path && ! -L $path && $(stat -c %u "$path") == 0 ]] || fail "Unsafe directory $path."
    mode=$(stat -c %a "$path")
    (( (8#$mode & 022) == 0 )) || fail "Unsafe directory $path."
}
check_file() {
    [[ ! -L $1 && ( ! -e $1 || ( -f $1 && $(stat -c '%u:%g:%h:%a' "$1") == "0:0:1:$2" ) ) ]] ||
        fail "Unsafe file $1."
}
sha() { sha256sum < "$1" | cut -d ' ' -f 1; }

# A fresh host may lack jq. Outpost writes one compact line with flat fields
# and a single target object. Accept new fields of the same scalar/list types.
check_target() {
    local LC_ALL=C report target string list member key
    local -A fields=()
    IFS= read -r report < "$1" && cmp -s "$1" - <<<"$report" || return 1
    [[ $report == '{'*'}' ]] || return 1
    # Some C.UTF-8 locales also decode values beyond Unicode's U+10FFFF.
    [[ $report != *[$'\xf5'-$'\xff']* && $report != *$'\xf4'[$'\x90'-$'\xbf']* ]] || return 1
    LC_ALL=C.UTF-8
    target='{"experimental_arch":"arm64","id":"ubuntu","required_init":"systemd","stable_arch":"amd64","version_id":"26.04"}'
    string='"([^"\\[:cntrl:]]|\\["\\]|\\u[[:xdigit:]]{4})*"'
    list="\[($string(,$string)*)?\]"
    member='^,"([a-z][a-z0-9_]*)":'
    # Give every member a leading comma, including the first.
    report=,${report:1:-1}
    while [[ $report =~ $member("$target"|true|false|null|0|[1-9][0-9]*|$string|$list) ]]; do
        key=${BASH_REMATCH[1]}
        [[ ! -v fields[$key] ]] || return 1
        fields[$key]=${BASH_REMATCH[2]}
        report=${report#"${BASH_REMATCH[0]}"}
    done
    [[ -z $report && ${fields[schema]-} == 1 && ${fields[command]-} == '"version"' &&
       ${fields[complete]-} == true && ${fields[exit_code]-} == 0 && ${fields[target]-} == "$target" &&
       ${fields[extra_components]-} =~ ^$list$ && ${fields[status_selectors]-} =~ ^$list$ &&
       ${fields[config_schema_version]-} =~ ^[1-9][0-9]*$ && ${fields[version]-} == '"'?*'"' ]]
}

bin=/usr/local/bin
target=$bin/$name backup=$bin/$name.previous receipt=$bin/.$name.outpost.sha256
state=/var/lib/outpost
for parent in / /usr /usr/local "$bin" /opt /var /var/lib; do directory "$parent"; done
# Coordinate with the stock release installer, custom installers and active Outpost work.
exec 7</opt 9<"$bin"
if ! flock -n 7 || ! flock -n 9; then fail 'Another installation is in progress.' 4; fi
if [[ -e $state || -L $state ]]; then
    directory "$state"
    check_file "$state/lock" 600
    if [[ -e $state/lock ]]; then
        exec 8<"$state/lock"
        flock -n 8 || fail 'Outpost is busy. Try again later.' 4
    fi
fi

check_file "$target" 755
check_file "$backup" 600
check_file "$receipt" 600
if [[ ! -e $target ]] && PATH=$PATH:/usr/local/sbin:/usr/local/bin command -v -- "$name" >/dev/null; then
    fail "The name $name would shadow an existing command."
fi

current='' previous='' recorded='' saved=''
if [[ -e $target ]]; then current=$(sha "$target"); fi
if [[ -e $backup ]]; then previous=$(sha "$backup"); fi
if [[ -e $receipt ]]; then
    if ! read -r recorded saved < "$receipt" ||
       [[ ! $recorded =~ ^[0-9a-f]{64}$ || ( $saved && ! $saved =~ ^[0-9a-f]{64}$ ) ]] ||
       ! cmp -s "$receipt" - <<<"$recorded $saved"; then
        fail "Invalid receipt for $target."
    fi

    # Publication order is backup, receipt, command. A retry can find two
    # copies of the old build before or after the receipt changed.
    [[ ( $current == "$recorded" && ( $previous == "$saved" || $previous == "$current" ) ) ||
       ( $current == "$previous" && $previous == "$saved" && $digest == "$recorded" ) ]] ||
        fail "Cannot verify $target and its backup. Inspect them before proceeding."
elif [[ $current || $previous ]]; then
    fail "No receipt for $target. Choose an unused name."
fi

stage=$(mktemp -d "$bin/.outpost.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
trap 'exit 1' HUP INT TERM
cat > "$stage/$name"
[[ $(sha "$stage/$name") == "$digest" ]] || fail 'Binary SHA-256 mismatch.'
header=$(od -An -v -N20 -tx1 "$stage/$name")
[[ ${header//[[:space:]]/} =~ ^7f454c460201[0-9a-f]{24}$machine$ ]] ||
    fail 'Expected a Linux ELF64 binary for this host.' 3
chown 0:0 "$stage/$name"
chmod 0755 "$stage/$name"
version=$("$stage/$name" version </dev/null 7<&- 8<&- 9<&-)
[[ $version == 'Starbay Outpost '* ]] || fail 'Expected a custom Starbay Outpost build.'
"$stage/$name" version --json </dev/null 7<&- 8<&- 9<&- > "$stage/version.json" 2>/dev/null ||
    fail 'Could not verify the binary target.' 3
check_target "$stage/version.json" ||
    fail 'Expected a complete version report targeting Ubuntu 26.04 with systemd on amd64 or experimental arm64.' 3
printf '%s\n' "$version"

if [[ $current && $current != "$digest" && $previous != "$current" ]]; then
    install -o root -g root -m 0600 "$target" "$stage/backup.bin"
    mv -T "$stage/backup.bin" "$backup"
    previous=$current
fi
if [[ $recorded != "$digest" || $saved != "$previous" ]]; then
    printf '%s %s\n' "$digest" "$previous" > "$stage/receipt.sha256"
    chown 0:0 "$stage/receipt.sha256"
    chmod 0600 "$stage/receipt.sha256"
    mv -T "$stage/receipt.sha256" "$receipt"
fi
if [[ ! $current ]]; then
    mv -nT "$stage/$name" "$target"
    [[ ! -e $stage/$name ]] || fail "Another entry appeared at $target."
elif [[ $current != "$digest" ]]; then
    mv -T "$stage/$name" "$target"
fi

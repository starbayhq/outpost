# shellcheck shell=bash
# shellcheck disable=SC2154
for file in "$unit".{service,timer}; do
    [[ -e $file || -L $file ]] || exit 1
    metadata=$(stat -c '%u:%g:%h:%a' "$file") || exit 2
    [[ -f $file && ! -L $file && $metadata == 0:0:1:* ]] || exit 2
    [[ $metadata == 0:0:1:644 ]] || exit 1
done
# shellcheck disable=SC2154
sha256sum --check --status <<< "$service  $unit.service
$timer  $unit.timer" || exit 1
systemd-analyze --generators=no --man=no verify "$unit".{service,timer} &>/dev/null || exit 2
# Return 1 for a stale definition and 2 when the reply cannot establish one.
loaded() {
    local state file i=0 stale=0
    local -a rows
    state=$(systemctl show -p FragmentPath,NeedDaemonReload -- "${unit##*/}".{service,timer} 2>/dev/null) || return 2
    # A blank line separates units. The two properties can arrive in either order.
    mapfile -t rows <<< "$state"
    [[ ${#rows[@]} == 5 && -z ${rows[2]} ]] || return 2
    for file in "$unit".{service,timer}; do
        case ${rows[i]},${rows[i+1]} in
            "FragmentPath=$file,NeedDaemonReload=no" | "NeedDaemonReload=no,FragmentPath=$file") ;;
            FragmentPath=*,NeedDaemonReload=yes | NeedDaemonReload=yes,FragmentPath=* | \
            FragmentPath=*,NeedDaemonReload=no | NeedDaemonReload=no,FragmentPath=*) stale=1 ;;
            *) return 2 ;;
        esac
        ((i += 3))
    done
    return "$stale"
}

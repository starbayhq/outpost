#!/bin/bash
# Exercise health probes with no bus, network or real status files.
set -eu
cd "$(dirname "$0")"
work=$(mktemp -d)
trap 'rm -r -- "$work"' EXIT
systemctl() {
    if [[ $1 != show ]]; then return "${inactive-0}"; fi
    if [[ $3 == Result ]]; then echo "${result-success}"; return; fi
    echo "$*" >>"$unit.calls"
    [[ $* == 'show -p FragmentPath,NeedDaemonReload -- job.service job.timer' ]] || return 2
    printf '%s\n' "$reply"
    return "${query_status-0}"
}
curl() { echo "${http-200}"; }
export -f systemctl curl
sed "s|/var/lib|$work|" health.sh >"$work/probe"
probe() { name=app kind=$1 value=$2 bash "$work/probe"; }
probe service 8080
if http=503 probe service 8080 || inactive=1 probe service 0 || probe backup 60; then exit 1; fi
mkdir "$work/app"
touch "$work/app/success"
probe backup 60
if result=failed probe backup 60; then exit 1; fi
touch -d '2 minutes ago' "$work/app/success"
if probe backup 60; then exit 1; fi

unit=$work/app/job
touch "$unit".{service,timer}
hash=$(sha256sum <"$unit.service" | cut -d' ' -f1)
stat() { echo "${meta-0:0:1:644}"; }
systemd-analyze() { return 0; }
export -f stat systemd-analyze
{ cat units.sh; echo loaded; } >"$work/verify"
verify() { unit=$unit service=$hash timer=$hash bash "$work/verify"; }
service_state="FragmentPath=$unit.service"$'\nNeedDaemonReload=no'
timer_state=$'NeedDaemonReload=no\n'"FragmentPath=$unit.timer"
export reply="$service_state"$'\n\n'"$timer_state"
verify
[[ $(wc -l < "$unit.calls") == 1 ]]
if meta=0:0:1:600 verify; then exit 1; else [[ $? == 1 ]]; fi
if meta=1:0:1:644 verify; then exit 1; else [[ $? == 2 ]]; fi
if query_status=1 verify; then exit 1; else [[ $? == 2 ]]; fi
for stale in "${reply/NeedDaemonReload=no/NeedDaemonReload=yes}" "${reply/job.timer/other.timer}" "${reply/$unit.service/}" \
             "$service_state"$'\n\n'"${timer_state/NeedDaemonReload=no/NeedDaemonReload=yes}" \
             "$service_state"$'\n\n'"$service_state"; do
    if reply=$stale verify; then exit 1; else [[ $? == 1 ]]; fi
done
for bad in "" "$service_state" "$reply"$'\nNeedDaemonReload=no' "${reply/NeedDaemonReload=no/NeedDaemonReload=maybe}" \
           "$service_state"$'\nNeedDaemonReload=no\n\n'"FragmentPath=$unit.timer" \
           "$service_state"$'\n\nNeedDaemonReload=no\nNeedDaemonReload=no' \
           "${service_state/=no/=yes}"$'\n\nNeedDaemonReload=no\nNeedDaemonReload=no'; do
    if reply=$bad verify; then exit 1; else [[ $? == 2 ]]; fi
done
echo changed >"$unit.timer"
if verify; then exit 1; fi

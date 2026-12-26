#!/bin/bash
# Linux fixtures. No host account, allocation files, manager or Docker client.
set -eu
cd "${BASH_SOURCE[0]%/*}"
tmp=$(mktemp -d "$PWD/.fixtures.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
home=$tmp/home/dev
bin=$tmp/bin
run=$tmp/run/user/1234
units=$home/.config/systemd/user
unit=$units/docker.service
config=$home/.docker/config.json
meta=$home/.docker/contexts/meta/12b961af5feb3e9d39f93b2cefb9a1a944f18d02cca0cac2f04f5a982240605f
mkdir -p "$home" "$bin" "$tmp/ids" "$run"
for tool in awk jq find; do
    ln -s "/usr/bin/$tool" "$bin/$tool"
done
for tool in stat sha256sum; do
    if [[ -x /usr/bin/gnu$tool ]]; then
        ln -s "/usr/bin/gnu$tool" "$bin/gnu$tool"
    else
        # Multicall coreutils dispatches by name, so keep the original basename.
        cat > "$bin/gnu$tool" <<WRAPPER
#!/bin/bash
exec /usr/bin/$tool "\$@"
WRAPPER
        chmod +x "$bin/gnu$tool"
    fi
done

# Substitute only fixed host paths and IDs in the fixture copy. Keep the
# production prefix free of test switches. Both search paths are isolated.
# shellcheck disable=SC2016
sed -e 's|@GNU@|gnu|g' -e "s|PATH=/usr/bin:/bin|PATH=$bin|" -e "s|/usr/bin|$bin|g" \
    -e "s|/run/user/|$tmp/run/user/|g" -e "s|/etc/sub|$tmp/ids/sub|g" \
    -e 's/$EUID/1234/g; s/${GROUPS\[0\]}/2345/g' scripts/probe > "$tmp/check"
sed "s@/etc/sub@$tmp/ids/sub@g" "$tmp/check" scripts/setup > "$tmp/action"
if grep -Eq '/usr/bin|/etc/sub|PATH=/(bin|sbin)' "$tmp/action"; then exit 1; fi
cat >> "$tmp/check" <<'CHECK'
if [[ $1 == preflight ]]; then
    preflight
    printf '[%s,%s,%s]' "$service" "$enablement" "$context" >&3
else
    probe "$1"
fi
CHECK

cat > "$bin/systemctl" <<'FAKE'
#!/bin/bash
printf 'synthetic diagnostic\n' >&2
case "$*" in
    'list-units --all --plain --no-legend --no-pager --full user@1234.service')
        printf M >&3
        printf '%s\n' "${manager-user@1234.service loaded active running}"
        exit "${manager_error:-0}" ;;
    '--user list-sockets --state=active --full --no-legend --no-pager')
        printf B >&3
        printf '%s/bus %s dbus.service\n%s\n' "$XDG_RUNTIME_DIR" "${bus-dbus.socket}" "$extra"
        exit "${bus_error:-0}" ;;
    '--user show --all --property=LoadState,FragmentPath,DropInPaths,TriggeredBy,NeedDaemonReload,UnitFileState,ActiveState,SubState docker.service')
        printf S >&3
        if [[ -f $fixture_state ]]; then properties=$(<"$fixture_state"); fi
        printf '%s\n' "$properties"
        exit "${show_error:-0}" ;;
    '--user show-environment')
        printf E >&3
        echo 'synthetic environment'
        exit "${environment_error:-0}" ;;
    '--user enable docker.service') printf A >&3; exec change enable ;;
    '--user start docker.service') printf T >&3; exec change start ;;
    *) printf X >&3; exit 2 ;;
esac
FAKE
cat > "$bin/docker" <<'FAKE'
#!/bin/bash
case "$*" in
    "context create rootless --docker host=unix://$XDG_RUNTIME_DIR/docker.sock") printf N >&3; exec change create ;;
    'context use rootless') printf U >&3; exec change select ;;
    'context inspect --format {{.Name}}|{{.Endpoints.docker.Host}}')
        printf C >&3
        if [[ -n $warning ]]; then printf 'synthetic warning\n' >&2; fi
        printf '%s\n' "${effective-rootless|unix://$XDG_RUNTIME_DIR/docker.sock}"
        exit "${context_error:-0}" ;;
    'info --format {{range .SecurityOptions}}{{if eq . "name=rootless"}}rootless{{end}}{{end}}|{{.CgroupDriver}}|{{.CgroupVersion}}')
        printf I >&3
        printf 'synthetic diagnostic\n' >&2
        printf '%s\n' "${info-rootless|systemd|2}"
        exit "${info_error:-0}" ;;
    *) printf X >&3; exit 2 ;;
esac
FAKE
for tool in newuidmap newgidmap dockerd-rootless.sh dockerd-rootless-setuptool.sh; do
    printf '#!/bin/bash\nprintf X >&3\nexit 2\n' > "$bin/$tool"
done
chmod +x "$bin"/{docker,systemctl,newuidmap,newgidmap,dockerd-rootless*.sh}

# Bind synthetic socket nodes without a listener. Relative paths keep the
# names short even in a deep checkout.
socket() (
    cd "$run"
    /usr/bin/python3 -ISB -c 'import socket,sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "$1"
)

# M = system manager, B = user bus, S = service, C = context, I = engine.
# Every bus query must be preceded by a fresh manager check.
expect() {
    local code=0 trace script=check expected=${2//B/MB}
    if [[ $3 == action ]]; then script=action; fi
    trace=$(/usr/bin/env -i HOME="$home" USER=dev XDG_RUNTIME_DIR="$run" \
        fixture_state="$tmp/state" meta="$meta" unit="$unit" config="$config" \
        PATH="$home/.local/bin:$bin" properties="$properties" "${@:4}" \
        /bin/bash "$tmp/$script" "$3" </dev/null 3>&1 >"$tmp/out" 2>"$tmp/err") || code=$?
    if [[ $code != "$1" || $trace != "$expected" || -s $tmp/out ]]; then
        printf 'fixture line %s failed (%s exit %s trace %s, expected %s %s)\n' "${BASH_LINENO[0]}" "$3" "$code" "$trace" "$1" "$expected" >&2
        exit 1
    fi
    if [[ $script == action && $1 != 0 ]]; then
        if [[ $1 == 3 ]]; then
            grep -q 'Manually allocate.*65,536.*UIDs and GIDs' "$tmp/err"
        fi
        [[ -s $tmp/err ]] || exit 1
        if grep -q 'synthetic' "$tmp/err"; then exit 1; fi
    elif [[ -s $tmp/err ]]; then
        exit 1
    fi
}

properties='LoadState=not-found
FragmentPath=
DropInPaths=
TriggeredBy=
NeedDaemonReload=no
UnitFileState=
ActiveState=inactive
SubState=dead'
missing=$properties
for tool in newuidmap newgidmap docker dockerd-rootless.sh dockerd-rootless-setuptool.sh jq; do
    mv "$bin/$tool" "$tmp/held"
    expect 1 '' setup
    expect 1 '' action
    mv "$tmp/held" "$bin/$tool"
done
expect 2 '' setup
echo 'dev:100000:65536' > "$tmp/ids/subuid"
echo '1234:200000:65536' > "$tmp/ids/subgid"
for file in "$tmp/ids"/sub{uid,gid}; do
    mv "$file" "$tmp/held"
    for invalid in '' 'other:100000:65536' 'dev:100000:65535' 'dev:100000:65536x' \
        'dev:1:65536' 'dev:4294967290:65536' $'dev:100000:40000\n1234:100001:40000'; do
        printf '%s\n' "$invalid" > "$file"
        expect 3 '' preflight
        expect 3 '' action
        [[ $(<"$file") == "$invalid" ]]
    done
    mv "$tmp/held" "$file"
done
printf '1234:132768:32768\ndev:100000:32768\n' > "$tmp/ids/subuid"
mv "$run" "$tmp/held"
expect 1 '' setup
mv "$tmp/held" "$run"
expect 1 '' setup
touch "$run/bus"
expect 2 '' preflight
rm "$run/bus"
socket bus
mkdir "$run/systemd"
socket systemd/private
inactive='user@1234.service loaded inactive dead'
expect 2 M setup manager_error=1
expect 2 M setup manager= manager_error=3
for bad in "${inactive/1234/1235}" "${inactive/.service/xservice}" "${inactive/loaded/masked}" \
    "${inactive/inactive/unknown}" "${inactive% dead}" "$inactive"$'\n'"$inactive"; do
    expect 2 M setup "manager=$bad"
done
expect 2 B setup bus_error=1
expect 2 B action bus_error=1
expect 2 B preflight bus=other.socket
expect 2 BS setup show_error=1
expect 2 BS action show_error=1
expect 2 BS setup properties=
expect 1 BS setup
expect 0 'BS[missing,,missing]' preflight
[[ ! -e $home/.docker && ! -e $home/.config ]]

# Exact installer output with no flags, including the ExecStart space.
mkdir -p "$units"
space=' '
cat > "$unit" <<UNIT
[Unit]
Description=Docker Application Container Engine (Rootless)
Documentation=https://docs.docker.com/go/rootless/
Requires=dbus.socket

[Service]
Environment=PATH=/usr/bin:/sbin:/usr/sbin:/usr/bin:/bin
ExecStart=/usr/bin/dockerd-rootless.sh${space}
ExecReload=/bin/kill -s HUP \$MAINPID
TimeoutSec=0
RestartSec=2
Restart=always
StartLimitBurst=3
StartLimitInterval=60s
LimitNOFILE=infinity
LimitNPROC=infinity
LimitCORE=infinity
TasksMax=infinity
Delegate=yes
Type=notify
NotifyAccess=all
KillMode=mixed

[Install]
WantedBy=default.target
UNIT
expect 2 BS preflight
properties="LoadState=loaded
FragmentPath=$unit
DropInPaths=
TriggeredBy=
NeedDaemonReload=no
UnitFileState=disabled
ActiveState=inactive
SubState=dead"
stopped=$properties
cp "$unit" "$tmp/template"
expect 0 'BS[stopped,disabled,missing]' preflight
expect 1 BS setup
mv "$unit" "$tmp/held"
ln -s "$tmp/held" "$unit"
expect 2 BS preflight
rm "$unit"
ln "$tmp/held" "$unit"
expect 2 BS preflight
rm "$unit"
sed 's/Restart=always/Restart=no/' "$tmp/held" > "$unit"
expect 2 BS preflight
expect 2 BS action
grep -q 'Restart=no' "$unit"
mv "$tmp/held" "$unit"
for conflict in "$properties"$'\nActiveState=inactive' "${properties/DropInPaths=/DropInPaths=override.conf}" \
    "${properties/TriggeredBy=/TriggeredBy=docker.socket}" "${properties/disabled/masked}" \
    "${properties/Reload=no/Reload=yes}" "${properties/"$unit"/elsewhere}"; do
    expect 2 BS preflight "properties=$conflict"
done

properties=${properties/disabled/enabled}
mkdir -p "$meta"
write_meta() {
    printf '{"Name":"rootless","Metadata":{"Description":"Rootless mode"},"Endpoints":{"docker":{"Host":"%s","SkipTLSVerify":false}}}\n' "$1" > "$meta/meta.json"
}
write_meta unix:///var/run/docker.sock
expect 2 '' preflight
expect 2 '' setup manager=
expect 2 '' action
grep -q 'unix:///var/run/docker.sock' "$meta/meta.json"
write_meta "unix://$run/docker.sock"
expect 0 'BS[stopped,enabled,default]' preflight
echo '{"auths":{},"currentContext":"default"}' > "$config"

# D = one stat per JSON file and one for the unit. Reject bad metadata
# before reading the next file, even if stat printed a plausible result.
mv "$bin/gnustat" "$tmp/gnustat"
cat > "$bin/gnustat" <<'FAKE'
#!/bin/bash
printf D >&3
if [[ -v stat_output ]]; then
    printf '%s\n' "$stat_output"
    exit "${stat_error:-0}"
fi
exec "${fixture_state%/*}/gnustat" "$@"
FAKE
chmod +x "$bin/gnustat"
expect 0 'DDBSD[stopped,enabled,default]' preflight
expect 2 D action stat_output=1:42 stat_error=1
for bad in '' '1' '1:' '2:42' '01:42' '1:042' '1:-1' '1:1+2' '1:18446744073709551616' '1:42:0' $'1:42\n1:42'; do
    expect 2 D preflight "stat_output=$bad"
done
mv "$config" "$tmp/held"
mkdir "$config"
expect 2 '' preflight
rmdir "$config"
ln -s "$tmp/held" "$config"
expect 2 '' preflight
rm "$config"
ln "$tmp/held" "$config"
expect 2 D preflight
rm "$tmp/held"
mv "$tmp/gnustat" "$bin/gnustat"

for invalid in '{' '{}{}' '{"currentContext":"custom"}' '{"cliPluginsExtraDirs":["."]}' '{"other":true}' \
    '{"currentContext":"custom","currentContext":"default"}' \
    '{"currentContext":"custom","current\u0043ontext":null}' \
    '{"currentContext":"rootless","nested":[{"a":{"x":1},"a":{"y":1}}]}'; do
    echo "$invalid" > "$config"
    expect 2 '' preflight
    expect 2 '' action
    [[ $(<"$config") == "$invalid" ]]
done
echo '{"currentContext":"rootless"}' > "$config"
cp "$meta/meta.json" "$tmp/original"
for duplicate in 's|"Host":|"Host":"unix:///other","Host":|' \
    's|"Description":|"Description":"other","Description":|' \
    's|"Name":|"Name":"other","Name":|'; do
    sed "$duplicate" "$tmp/original" > "$meta/meta.json"
    expect 2 '' preflight
done
mv "$tmp/original" "$meta/meta.json"

# Check every declaration, even if the canonical lookup would succeed.
other=$(dirname "$meta")/.other
mkdir "$other"
cp "$meta/meta.json" "$other/meta.json"
expect 2 '' preflight
echo '{"Name":"rootless","Endpoints":{"docker":{"Host":"unix:///other"}}}' > "$other/meta.json"
expect 2 '' setup
echo '{"Name":"rootless","Name":"other"}' > "$other/meta.json"
expect 2 '' preflight
mv "$other/meta.json" "$tmp/held"
ln -s "$tmp/held" "$other/meta.json"
expect 2 '' preflight
rm "$other/meta.json" "$tmp/held"
ln -s "$meta" "$other/link"
expect 2 '' preflight
rm "$other/link"
unrelated='{"Name":"other","Metadata":{},"Endpoints":{"docker":{"Host":"unix:///other"}}}'
echo "$unrelated" > "$other/meta.json"
expect 0 'BSC[stopped,enabled,rootless]' preflight

# Bound the work even for unrelated contexts. A failed listing is never empty.
printf '%*s' 1048576 "$unrelated" > "$other/meta.json"
expect 0 'BSC[stopped,enabled,rootless]' preflight
printf ' ' >> "$other/meta.json"
expect 2 '' preflight
printf '{"Name":"other","data":[%s0]}' "$(printf '%s,' {1..4096})" > "$other/meta.json"
expect 2 '' preflight
printf '{"Name":"other","data":%s0%s}' "$(printf '[%.0s' {1..65})" "$(printf ']%.0s' {1..65})" > "$other/meta.json"
expect 2 '' preflight
echo "$unrelated" > "$other/meta.json"
mv "$bin/find" "$tmp/list"
expect 2 '' preflight
cat > "$bin/find" <<'FAKE'
#!/bin/bash
for ((i=0; i<513; i++)); do printf '%s\0' "$2"; done
FAKE
chmod +x "$bin/find"
expect 2 '' preflight
mv "$tmp/list" "$bin/find"

mv "$meta" "$tmp/held"
expect 2 '' preflight
mv "$tmp/held" "$meta"
mkdir "$home/.docker/cli-plugins"
expect 2 '' setup
rmdir "$home/.docker/cli-plugins"
expect 1 BSC setup
expect 0 'BSC[stopped,enabled,rootless]' preflight
expect 2 BSC preflight context_error=1
expect 2 BSC preflight warning=yes
expect 2 BSC action warning=yes
expect 2 BSC setup effective="other|unix://$run/docker.sock"
expect 2 BSC setup effective='rootless|unix:///var/run/docker.sock'
for override in DOCKER_HOST DOCKER_CONTEXT DOCKER_CONFIG DOCKER_TLS_VERIFY XDG_CONFIG_HOME XDG_RUNTIME_DIR DBUS_SESSION_BUS_ADDRESS; do
    expect 2 '' setup "$override=other"
done
mkdir -p "$home/.local/bin"
ln -s "$bin/docker" "$home/.local/bin/docker"
expect 2 '' setup
rm "$home/.local/bin/docker"

# A stopped manager can leave both socket nodes behind. Never try either.
for row in '' "$inactive" 'user@1234.service loaded activating start'; do
    for mode in setup driver v2 action; do
        expect 1 M "$mode" "manager=$row" bus_error=1
    done
done
starting=${properties/inactive/activating}
starting=${starting/dead/start}
for mode in setup driver v2; do
    expect 2 B "$mode" bus_error=1
    expect 1 BSC "$mode" "properties=$starting"
done
expect 2 BS setup "properties=${starting/SubState=start/SubState=auto-restart}"
expect 2 BS setup "properties=${starting/enabled/disabled}"
expect 2 BS setup "properties=${starting/"$unit"/elsewhere}"
echo '# changed' >> "$unit"
expect 2 BS action "properties=$starting"
cp "$tmp/template" "$unit"
touch "$run/docker.sock"
expect 2 BS setup "properties=$starting"
rm "$run/docker.sock"
socket docker.sock
for mode in setup driver v2; do
    expect 1 BSC "$mode" "properties=$starting"
done
expect 2 BS setup
expect 2 BS action
properties=${properties/inactive/active}
properties=${properties/dead/running}
expect 2 B setup "extra=$run/docker.sock other.socket other.service"
expect 1 BSC setup "properties=${properties/enabled/enabled-runtime}"
expect 0 'BSC[running,disabled,rootless]' preflight "properties=${properties/enabled/disabled}"
expect 1 BSC setup "properties=${properties/enabled/disabled}"
mv "$run/docker.sock" "$tmp/held"
expect 2 BS setup
ln -s "$tmp/held" "$run/docker.sock"
expect 2 BS setup
mv -T "$tmp/held" "$run/docker.sock"
ln "$run/docker.sock" "$tmp/held"
expect 2 BS setup
rm "$tmp/held"
expect 0 'BSC[running,enabled,rootless]' preflight
expect 2 BSC setup effective='rootless|unix:///var/run/docker.sock'
write_meta unix:///var/run/docker.sock
expect 2 '' setup
write_meta "unix://$run/docker.sock"
for mode in setup driver v2; do
    expect 0 BSCI "$mode"
    expect 2 BSCI "$mode" info_error=1
    expect 2 BSCI "$mode" 'info=|systemd|2'
    expect 2 BSCI "$mode" info=
done
expect 0 BSCI setup 'info=rootless||'
expect 1 BSCI driver 'info=rootless|cgroupfs|2'
expect 0 BSCI v2 'info=rootless|cgroupfs|2'
expect 1 BSCI v2 'info=rootless|systemd|1'
expect 0 BSCI driver 'info=rootless|systemd|1'

rm "$config"
expect 1 BS setup
rm "$meta/meta.json"
expect 2 '' preflight
rmdir "$meta"
expect 0 'BS[running,enabled,missing]' preflight
expect 1 BS setup
[[ $(<"$other/meta.json") == "$unrelated" ]]
mkdir "$other/nested"
echo '{"Name":"rootless"}' > "$other/nested/meta.json"
expect 2 '' preflight
mv "$other/nested/meta.json" "$other/meta.json"
expect 2 '' preflight
[[ ! -e $meta && ! -e $config ]]

# Simulate each completed step on disk. Subsequent preflights and retries
# must use that state. E = environment query, P = packaged installation,
# A = enable, T = start, N = new context, U = use context.
echo "$unrelated" > "$other/meta.json"
printf '%s\n' "$stopped" > "$tmp/stopped"
cat > "$bin/dockerd-rootless-setuptool.sh" <<'FAKE'
#!/bin/bash
[[ $# == 1 && $1 == install ]] || { printf X >&3; exit 2; }
exec change install
FAKE
cat > "$bin/change" <<'FAKE'
#!/bin/bash
set -eu
dir=${fixture_state%/*}
[[ $PATH == "$dir/bin" ]] || { printf X >&3; exit 2; }
echo 'synthetic diagnostic' >&2
enable() {
    local s
    s=$(<"$fixture_state")
    s=${s/enabled-runtime/enabled}
    printf '%s\n' "${s/disabled/enabled}" > "$fixture_state"
}
start() {
    local s
    s=$(<"$fixture_state")
    if [[ $s == *ActiveState=activating* ]]; then
        [[ ${fail-} != waiting ]] || exit 1
        [[ ${fail-} != stuck ]] || exit 0
        s=${s/activating/active}
        s=${s/SubState=start/SubState=running}
    fi
    s=${s/inactive/active}
    printf '%s\n' "${s/dead/running}" > "$fixture_state"
    cd "$XDG_RUNTIME_DIR"
    [[ ! -S docker.sock ]] || return 0
    /usr/bin/python3 -ISB -c 'import socket; socket.socket(socket.AF_UNIX).bind("docker.sock")'
}
create() {
    /bin/mkdir -p "$meta"
    printf '{"Name":"rootless","Metadata":{},"Endpoints":{"docker":{"Host":"unix://%s/docker.sock","SkipTLSVerify":false}}}\n' \
        "$XDG_RUNTIME_DIR" > "$meta/meta.json"
}
select_context() {
    echo '{"currentContext":"rootless"}' > "$config"
}
case $1 in
    install)
        printf P >&3
        case ${fail-} in
            install) exit 1 ;;
            fallback) create; select_context; exit 0 ;;
        esac
        /bin/cp "$dir/template" "$unit"
        /bin/cp "$dir/stopped" "$fixture_state"
        [[ ${fail-} != unit ]] || exit 1
        enable
        start
        create
        [[ ${fail-} != created ]] || exit 1
        select_context ;;
    enable) enable ;;
    start) start ;;
    create)
        if [[ ${fail-} == endpoint ]]; then XDG_RUNTIME_DIR=/other; fi
        create ;;
    select) select_context ;;
esac
[[ ${fail-} != "$1" ]]
FAKE
chmod +x "$bin/change"
rm "$unit" "$run/docker.sock"
properties=$missing
mkdir "$units/default.target.wants"
ln -s elsewhere "$units/default.target.wants/docker.service"
expect 2 BS action
rm "$units/default.target.wants/docker.service"
expect 2 BSE action environment_error=1
expect 2 BSEP action fail=install
expect 2 BSEPBS action fail=fallback
expect 2 BS action
[[ ! -e $unit ]]
rm "$meta/meta.json" "$config"
rmdir "$meta"
expect 0 BSEPBSC action
expect 0 BSCI setup
expect 0 BSC action

# A running unit with a selected context needs only persistent enablement.
# Neither a nonminimal selected config nor unrelated metadata may be rewritten.
echo '{"currentContext":"rootless","other":true}' > "$config"
cp "$config" "$tmp/preserved"
running=$(<"$tmp/state")
printf '%s\n' "${running/enabled/disabled}" > "$tmp/state"
expect 0 BSCABSC action
printf '%s\n' "${running/enabled/enabled-runtime}" > "$tmp/state"
expect 0 BSCABSC action
# Start joins the enabled unit's job even if its socket already exists.
printf '%s\n' "$starting" > "$tmp/state"
expect 2 BSCT action fail=waiting
expect 2 BSCTBSC action fail=stuck
expect 0 BSCTBSC action
expect 0 BSCI setup
rm "$run/docker.sock"
printf '%s\n' "$starting" > "$tmp/state"
expect 0 BSCTBSC action
rm "$run/docker.sock"
printf '%s\n' "${stopped/disabled/enabled}" > "$tmp/state"
expect 1 BSC setup
expect 0 BSCTBSC action
expect 0 BSCI setup
cmp "$config" "$tmp/preserved"
cmp "$unit" "$tmp/template"
[[ $(<"$other/meta.json") == "$unrelated" ]]

# Installer failed just after publishing the unit. Interrupt each subsequent
# operation as well, checking exactly which work remains on the next run.
fresh() {
    rm "$tmp/state" "$run/docker.sock" "$unit" "$config" "$meta/meta.json"
    rmdir "$meta"
}
fresh
expect 2 BSEP action fail=unit
expect 1 BS setup
expect 2 BSA action fail=enable
expect 2 BST action fail=start
# A successful create with unexpected metadata must not lead to selection.
expect 2 BSN action fail=endpoint
[[ ! -e $config ]]
grep -q 'unix:///other/docker.sock' "$meta/meta.json"
rm "$meta/meta.json"
rmdir "$meta"
expect 2 BSN action fail=create
expect 2 BSU action fail=select
expect 0 BSCI setup
fresh
expect 2 BSEP action fail=unit
expect 0 BSABSTBSNBSUBSC action
expect 0 BSCI setup
fresh
expect 2 BSEP action fail=created
cp "$meta/meta.json" "$tmp/preserved"
expect 0 BSUBSC action
cmp "$meta/meta.json" "$tmp/preserved"
expect 0 BSCI setup
[[ $(<"$other/meta.json") == "$unrelated" ]]

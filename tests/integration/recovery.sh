#!/usr/bin/env bash
# Offline recovery or an explicit online agent VPS rehearsal. A fresh overlay is the guest's only writable disk.
set -euo pipefail
umask 077
if (( $# != 6 )); then
    echo "Usage: recovery.sh IMAGE IMAGE_SHA256 ARCHIVE STOCK_ELF_SHA256 AGENT AGENT_SHA256" >&2
    echo "       recovery.sh --agent-vps {preserve-rex|install-rex} IMAGE IMAGE_SHA256 AGENT AGENT_SHA256" >&2
    exit 2
fi
[[ $(uname -sm) == 'Linux x86_64' && -w /dev/kvm && $EUID != 0 ]]
here=$(cd -- "$(dirname -- "$0")" && pwd -P)
if [[ $1 == --agent-vps ]]; then
    [[ $2 == preserve-rex || $2 == install-rex ]]
    image=$(realpath -e -- "$3")
    image_sum=$4
else
    image=$(realpath -e -- "$1")
    image_sum=$2
    archive=${3##*/}
    [[ $archive =~ ^starbay-outpost-[0-9][a-zA-Z0-9._+-]*-linux-amd64\.tar\.gz$ && $4 =~ ^[0-9a-f]{64}$ ]]
fi
[[ -f $image && $image_sum =~ ^[0-9a-f]{64}$ && $6 =~ ^[0-9a-f]{64}$ ]]
[[ $(sha256sum < "$image" | cut -d' ' -f1) == "$image_sum" ]]
cache=${XDG_CACHE_HOME:-$HOME/.cache}
[[ $cache == /* ]]
mkdir -p -- "$cache"
work=$(mktemp -d "$cache/outpost-it-XXXXXXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
name=${work##*/}
name=${name,,}
[[ $name =~ ^outpost-it-[a-z0-9]+$ ]]
seed=$work/seed
mkdir "$seed"
cp -- "$5" "$seed/agent-outpost"
[[ $(sha256sum < "$seed/agent-outpost" | cut -d' ' -f1) == "$6" ]]
printf 'Image %s\nAgent %s\n' "$image_sum" "$6"
printf 'instance-id: %s\n' "$name" >"$seed/meta-data"
printf '%s\n' "$name" >"$seed/marker"
mkdir "$seed/guest" "$seed/scenarios"
cp -- "$here"/guest/{common,guard}.sh "$seed/guest/"
if [[ $1 == --agent-vps ]]; then
    nic=user,model=virtio-net-pci,ipv6=off
    memory=4096
    deadline=1800s
    expected=$'PASS provision\nPASS repeat\nPASS reconnect\nPASS T3'
    printf '%s\n' "$2" "$6" >"$seed/inputs"
    cat >"$seed/network-config" <<'NET'
version: 2
ethernets:
  vmnic:
    match:
      driver: virtio_net
    dhcp4: true
    dhcp6: false
    optional: true
NET
    cp -- "$here/../../packaging/install-custom.sh" "$here/../../examples/personal/coding-box.toml" "$seed/"
    cp -- "$here/guest/t3-model.py" "$seed/guest/"
    cp -- "$here"/scenarios/{03-first-apply,04-workbench,05-path,13-agent-vps,14-t3code}.sh "$seed/scenarios/"
else
    nic=none
    memory=2048
    deadline=360s
    expected=$'PASS activation\nPASS recovery\nPASS reboot'
    cp -- "$3" "$seed/$archive"
    python3 -IB "$here/check-release.py" "$seed/$archive" "$here/../../THIRD-PARTY-NOTICES.md" \
        "$here/../../packaging/install.sh" amd64 "$4"
    sum=$(sha256sum < "$seed/$archive" | cut -d' ' -f1)
    printf 'Archive %s\nStock %s\n' "$sum" "$4"
    printf '%s\n' "$archive" "$sum" "$4" "$6" >"$seed/inputs"
    printf 'version: 2\nethernets: {}\n' >"$seed/network-config"
    cp -- "$here"/guest/{prepare-releases,snapshot}.sh "$seed/guest/"
    cp -- "$here/scenarios/12-recovery.sh" "$seed/scenarios/"
    cp -- "$here/../../extensions/usermanager/scripts/outpost-job" "$seed/"
fi
cat >"$seed/user-data" <<'GUEST'
#!/bin/bash
set -euo pipefail
trap 'systemctl poweroff --no-block' EXIT
trap 'echo "Guest setup failed at line $LINENO" >&2' ERR
mount -o ro /dev/vdb /mnt
[[ $(systemd-detect-virt) == kvm && ! -e /etc/outpost-it-machine ]]
install -m 0644 /mnt/marker /etc/outpost-it-machine
stage=/var/lib/outpost-it
mkdir "$stage"
cp -R /mnt/{guest,scenarios} "$stage/"
cd "$stage"
mapfile -t inputs </mnt/inputs
useradd -m -s /bin/bash ituser
export OUTPOST_IT_ARCH=amd64 OUTPOST_IT_IMAGE=resolute
if [[ -f scenarios/13-agent-vps.sh ]]; then
    scenario=13-agent-vps.sh
    bash "scenarios/$scenario" "${inputs[@]}"
else
    scenario=12-recovery.sh
    mkdir /home/ituser/inbox
    cp "/mnt/${inputs[0]}" /home/ituser/inbox/
    bash guest/prepare-releases.sh "${inputs[@]:0:3}" fresh
    echo "PASS activation" >/dev/ttyS1
    bash "scenarios/$scenario" "${inputs[3]}"
    echo "PASS recovery" >/dev/ttyS1
fi
ln -s "$scenario" scenarios/reboot.sh
cat >/etc/systemd/system/outpost-it-reboot.service <<'UNIT'
[Unit]
After=systemd-logind.service
SuccessAction=poweroff
FailureAction=poweroff
[Service]
Type=oneshot
TimeoutStartSec=300s
Environment=OUTPOST_IT_ARCH=amd64 OUTPOST_IT_IMAGE=resolute
ExecStart=/bin/bash /var/lib/outpost-it/scenarios/reboot.sh after-reboot
StandardOutput=journal+console
[Install]
WantedBy=multi-user.target
UNIT
systemctl enable --no-reload outpost-it-reboot.service
systemctl reboot --no-block
trap - EXIT
GUEST
bsdtar -cf "$work/seed.iso" --format iso9660 --options iso9660:volume-id=cidata -C "$seed" .
cd "$work"
qemu-img create -q -f qcow2 -F qcow2 -b "$image" disk.qcow2
if [[ $nic != none ]]; then qemu-img resize -q disk.qcow2 20G; fi
timeout -k 10s "$deadline" qemu-system-x86_64 -name "$name" -enable-kvm -cpu host -m "$memory" -smp 2 \
    -display none -monitor none -nic "$nic" \
    -serial file:boot -serial file:results \
    -drive file=disk.qcow2,if=virtio,format=qcow2 -drive file=seed.iso,if=virtio,format=raw,readonly=on || failed=1
if [[ ${failed:-0} == 1 || $(tr -d '\r' < results) != "$expected" ]]; then
    log=$(mktemp "$cache/outpost-it-boot.XXXXXXXX")
    if [[ -f boot ]]; then cp -- boot "$log"; fi
    echo "Recovery failed. Private boot log in $log" >&2
    exit 1
fi
printf '%s\n' "$expected"
if [[ $nic != none ]]; then
    grep -Eo 'T3 after completion: (populated busy|empty no_activity_observed|unknown unknown)' boot || :
fi

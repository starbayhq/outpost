#!/usr/bin/env bash
# Offline amd64 recovery drill. A fresh overlay is the guest's only writable disk.
set -euo pipefail
umask 077
if (( $# != 6 )); then
    echo "Usage: recovery.sh IMAGE IMAGE_SHA256 ARCHIVE STOCK_ELF_SHA256 AGENT AGENT_SHA256" >&2
    exit 2
fi
[[ $(uname -sm) == 'Linux x86_64' && -w /dev/kvm && $EUID != 0 ]]
here=$(cd -- "$(dirname -- "$0")" && pwd -P)
image=$(realpath -e -- "$1")
archive=${3##*/}
[[ -f $image && $archive =~ ^starbay-outpost-[0-9][a-zA-Z0-9._+-]*-linux-amd64\.tar\.gz$ ]]
for digest in "$2" "$4" "$6"; do [[ $digest =~ ^[0-9a-f]{64}$ ]]; done
[[ $(sha256sum < "$image" | cut -d' ' -f1) == "$2" ]]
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
cp -- "$3" "$seed/$archive"
cp -- "$5" "$seed/agent-outpost"
[[ $(sha256sum < "$seed/agent-outpost" | cut -d' ' -f1) == "$6" ]]
python3 -IB "$here/check-release.py" "$seed/$archive" "$here/../../THIRD-PARTY-NOTICES.md" \
    "$here/../../packaging/install.sh" amd64 "$4"
sum=$(sha256sum < "$seed/$archive" | cut -d' ' -f1)
printf 'Image %s\nArchive %s\nStock %s\nAgent %s\n' "$2" "$sum" "$4" "$6"
printf 'instance-id: %s\n' "$name" >"$seed/meta-data"
printf '%s\n' "$name" >"$seed/marker"
printf '%s\n' "$archive" "$sum" "$4" "$6" >"$seed/inputs"
printf 'version: 2\nethernets: {}\n' >"$seed/network-config"
mkdir "$seed/guest" "$seed/scenarios"
cp -- "$here"/guest/{common,guard,prepare-releases,snapshot}.sh "$seed/guest/"
cp -- "$here/scenarios/12-recovery.sh" "$seed/scenarios/"
cp -- "$here/../../extensions/usermanager/scripts/outpost-job" "$seed/"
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
mkdir /home/ituser/inbox
cp "/mnt/${inputs[0]}" /home/ituser/inbox/
export OUTPOST_IT_ARCH=amd64 OUTPOST_IT_IMAGE=resolute
bash guest/prepare-releases.sh "${inputs[@]:0:3}" fresh
echo "PASS activation" >/dev/ttyS1
bash scenarios/12-recovery.sh "${inputs[3]}"
echo "PASS recovery" >/dev/ttyS1
cat >/etc/systemd/system/outpost-it-reboot.service <<'UNIT'
[Unit]
After=systemd-logind.service
SuccessAction=poweroff
FailureAction=poweroff
[Service]
Type=oneshot
Environment=OUTPOST_IT_ARCH=amd64 OUTPOST_IT_IMAGE=resolute
ExecStart=/bin/bash /var/lib/outpost-it/scenarios/12-recovery.sh after-reboot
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
timeout -k 10s 360s qemu-system-x86_64 -name "$name" -enable-kvm -cpu host -m 2048 -smp 2 \
    -display none -monitor none -nic none \
    -serial file:boot -serial file:results \
    -drive file=disk.qcow2,if=virtio,format=qcow2 -drive file=seed.iso,if=virtio,format=raw,readonly=on || failed=1
if [[ ${failed:-0} == 1 || $(tr -d '\r' < results) != $'PASS activation\nPASS recovery\nPASS reboot' ]]; then
    log=$(mktemp "$cache/outpost-it-boot.XXXXXXXX")
    if [[ -f boot ]]; then cp -- boot "$log"; fi
    echo "Recovery failed. Private boot log in $log" >&2
    exit 1
fi
echo 'PASS activation, recovery and reboot on Ubuntu 26.04 amd64'

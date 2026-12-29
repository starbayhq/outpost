#!/usr/bin/env bash
# Run a trusted synthetic backup fixture on two separate offline guests.
set -euo pipefail
umask 077
if (( $# != 4 )); then
    echo "Usage: restore.sh IMAGE IMAGE_SHA256 FIXTURE.tar FIXTURE_SHA256" >&2
    exit 2
fi
[[ $(uname -sm) == 'Linux x86_64' && -w /dev/kvm && $EUID != 0 ]] ||
    { echo 'Requires an unprivileged Linux amd64 user with KVM access.' >&2; exit 1; }
for tool in bsdtar mkfs.ext4 qemu-img qemu-system-x86_64 sha256sum timeout; do
    command -v "$tool" >/dev/null || { echo "Missing $tool." >&2; exit 1; }
done
image=$(realpath -e -- "$1")
[[ -f $image && -f $3 && $2 =~ ^[0-9a-f]{64}$ && $4 =~ ^[0-9a-f]{64}$ ]] ||
    { echo 'Supply two regular files and their saved SHA-256 digests.' >&2; exit 1; }
[[ $(sha256sum < "$image" | cut -d' ' -f1) == "$2" ]] ||
    { echo 'Base image SHA-256 mismatch.' >&2; exit 1; }
cache=${XDG_CACHE_HOME:-$HOME/.cache}
[[ $cache == /* ]]
mkdir -p -- "$cache"
work=$(mktemp -d "$cache/outpost-it-XXXXXXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
name=${work##*/}
name=${name,,}
[[ $name =~ ^outpost-it-[a-z0-9]+$ ]]
cp --reflink=auto -- "$3" "$work/fixture.tar"
[[ $(sha256sum < "$work/fixture.tar" | cut -d' ' -f1) == "$4" ]] ||
    { echo 'Fixture SHA-256 mismatch.' >&2; exit 1; }
mkdir "$work/seed"
cp -- "$(dirname -- "$0")/guest/guard.sh" "$work/seed/guard"
cd "$work"
bsdtar -tf fixture.tar 2>/dev/null | grep -Ex '(\./)?scenario\.sh' >/dev/null ||
    { echo 'The fixture must contain scenario.sh at its root.' >&2; exit 1; }
truncate -s 256M transfer
mkfs.ext4 -q -m 0 transfer
# Explicitly configure loopback so an offline image has no physical interface to wait for.
printf 'version: 2\nethernets:\n  lo:\n    addresses: [127.0.0.1/8]\n    optional: true\n' >seed/network-config
cat >seed/user-data <<'GUEST'
#!/bin/bash
set -euo pipefail
trap 'systemctl poweroff --no-block' EXIT
trap 'echo "Guest failed at line $LINENO" >&2' ERR
mount -o ro /dev/vdb /mnt
[[ $(systemd-detect-virt) == kvm && ! -e /etc/outpost-it-machine && $(ls /sys/class/net) == lo ]]
install -m 0644 /mnt/marker /etc/outpost-it-machine
# shellcheck source=/dev/null
source /mnt/guard
phase=$(cat /mnt/phase)
mkdir /fixture /transfer
cd /fixture
tar -xf /dev/vdc
case $phase in
    backup) mount /dev/vdd /transfer ;;
    restore)
        [[ $(blockdev --getro /dev/vdd) == 1 ]]
        mount -o ro,noload /dev/vdd /transfer ;;
    *) exit 1 ;;
esac
SECONDS=0
bash scenario.sh "$phase" /transfer
umount /transfer
printf 'PASS %s %s\n' "$phase" "$SECONDS" >/dev/ttyS1
GUEST
printf 'Image %s\nFixture %s\n' "$2" "$4"
for phase in backup restore; do
    readonly=off
    if [[ $phase == restore ]]; then readonly=on; fi
    printf '%s\n' "$phase" >seed/phase
    printf '%s-%s\n' "$name" "$phase" >seed/marker
    printf 'instance-id: %s-%s\n' "$name" "$phase" >seed/meta-data
    bsdtar -cf seed.iso --format iso9660 --options iso9660:volume-id=cidata -C seed .
    qemu-img create -q -f qcow2 -F qcow2 -b "$image" disk.qcow2 24G
    started=$SECONDS
    if ! timeout -k 10s 600s qemu-system-x86_64 -name "$name-$phase" -enable-kvm -cpu host -m 4096 -smp 2 \
        -display none -monitor none -nic none -no-reboot -serial file:boot -serial file:result \
        -drive file=disk.qcow2,if=virtio,format=qcow2 -drive file=seed.iso,if=virtio,format=raw,readonly=on \
        -drive file=fixture.tar,if=virtio,format=raw,readonly=on -drive file=transfer,if=virtio,format=raw,readonly="$readonly" ||
        [[ ! $(tr -d '\r' < result) =~ ^PASS\ $phase\ [0-9]+$ ]]; then
        log=$(mktemp "$cache/outpost-it-$phase.XXXXXXXX")
        cp -- boot "$log"
        echo "$phase failed. Private guest log in $log" >&2
        exit 1
    fi
    read -r _ _ elapsed < <(tr -d '\r' <result)
    printf 'PASS %s scenario_seconds=%d guest_seconds=%d\n' "$phase" "$elapsed" "$((SECONDS-started))"
    rm -- disk.qcow2 seed.iso boot result
done

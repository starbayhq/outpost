#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"
[[ $(systemd-detect-virt) == kvm && $OUTPOST_IT_ARCH == amd64 ]]
[[ $(cat /proc/sys/kernel/random/boot_id) != "$(cat "$work/boot-id")" ]]
[[ $(cat /etc/outpost-it-machine) == "$(cat /var/lib/cloud/data/instance-id)" ]]
# Scenario 13 has finished its login checks. Leave only loopback for the test turn.
mapfile -t uplinks < <(ip -o link show | awk -F': ' '$2 != "lo" {print $2}')
[[ ${#uplinks[@]} == 1 && $(readlink -e "/sys/class/net/${uplinks[0]}/device/driver") == */virtio_net ]]
ip link set dev "${uplinks[0]}" down
[[ -z $(ip route show default) && $(ip -o link show up | awk -F': ' '{print $2}') == lo ]]
as_dev env XDG_RUNTIME_DIR="/run/user/$(id -u dev)" T3CODE_HOME=/home/dev/.t3 \
    PATH=/home/dev/.local/bin:/usr/local/bin:/usr/bin:/bin \
    timeout -k 5s 150s python3 -IB - <"$guest/t3-model.py"
[[ $(ip -o link show up | awk -F': ' '{print $2}') == lo ]]
call 0 root status t3code/service --exit-code --json

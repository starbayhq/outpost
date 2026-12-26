#!/usr/bin/env bash
# shellcheck source=tests/integration/guest/common.sh
source "$(dirname -- "$0")/../guest/common.sh"

file=/home/dev/.bashrc
[[ $(stat -c '%u:%g:%a' "$file") == "$(id -u dev):$(id -g dev):600" && ! -L $file ]]
as_dev python3 -IB - <<'PY'
from pathlib import Path
b = Path("/home/dev/.bashrc").read_bytes()
original = Path("/etc/skel/.bashrc").read_bytes()
assert original and b.endswith(original)
for marker in (b"# >>> outpost PATH >>>", b"# <<< outpost PATH <<<"):
    assert b.count(marker) == 1
assert b.startswith(b"# >>> outpost PATH >>>")
PY
# Evaluated by the developer's Bash.
# shellcheck disable=SC2016
probe='[[ $PATH == "$HOME/.local/share/mise/shims:$HOME/.local/bin:"* && :$PATH: == *:/usr/bin:* ]]'
as_dev env -i HOME=/home/dev PATH=/usr/bin:/bin /bin/bash --noprofile --norc -c '. "$HOME/.bashrc"; '"$probe"
as_dev env -i HOME=/home/dev PATH=/usr/bin:/bin TERM=dumb /bin/bash --noprofile --rcfile "$file" -ic "$probe" >"$out" 2>&1

# Pin the guest host's public key and open a separate, loopback-only SSH session.
keys=$(cat "$work/key-fixture-dir")
[[ -z $(ss -H -lnt 'sport = :22222') ]]
/usr/sbin/sshd -D -e -p 22222 -o ListenAddress=127.0.0.1 -o "PidFile=$work/sshd.pid" >"$work/sshd.log" 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || :; wait "$server" 2>/dev/null || :' EXIT
for ((try=0; try<50; try++)); do
    kill -0 "$server"
    if [[ $(ss -H -lnt 'sport = :22222') == *'127.0.0.1:22222'* ]]; then break; fi
    sleep 0.2
done
[[ $(ss -H -lnt 'sport = :22222') == *'127.0.0.1:22222'* ]]
awk '{print "[127.0.0.1]:22222",$1,$2}' /etc/ssh/ssh_host_ed25519_key.pub >"$keys/known_hosts"
chmod 0644 "$keys/known_hosts"
# The session scope can outlive the SSH client. Record what existed before login.
scopes() { systemctl list-unit-files --no-legend --no-pager | awk '$1 ~ /^session-.*\.scope$/ {print $1}' | sort; }
before=$(scopes)
# The remote developer shell expands HOME and PATH.
# shellcheck disable=SC2016
remote='case "$PATH" in "$HOME/.local/share/mise/shims:$HOME/.local/bin:"*) /usr/bin/id -u;; *) exit 1;; esac'
runuser -u ituser -- ssh -F /dev/null -p 22222 -i "$keys/plain" -o BatchMode=yes -o IdentitiesOnly=yes \
    -o IdentityAgent=none -o PreferredAuthentications=publickey -o HostKeyAlgorithms=ssh-ed25519 \
    -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$keys/known_hosts" -o ConnectTimeout=10 \
    dev@127.0.0.1 "$remote" >"$work/remote-uid" 2>"$out"
[[ $(cat "$work/remote-uid") == "$(id -u dev)" ]]
rc=0
{ sudo -n -l -U dev || rc=$?; } >"$out" 2>&1
[[ $rc == 0 || $rc == 1 ]]
if [[ $(grep -c . "$out") != 1 ]] || ! grep -Exq 'User dev is not allowed to run sudo on .+\.' "$out"; then
    echo 'The effective sudo policy did not establish a complete denial.' >&2; exit 1
fi
rc=0
as_dev sudo -n -u root -- /usr/bin/id -u >"$out" 2>&1 || rc=$?
[[ $rc == 1 ]]

# Let logind retire this login before the next case snapshots all unit files.
for ((try=0; try<50; try++)); do
    current=$(scopes)
    if [[ $current == "$before" ]]; then exit 0; fi
    sleep 0.2
done
echo 'Session scopes did not settle after the test login.' >&2
exit 1

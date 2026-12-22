"""Check the installed product's ordinary apply log. Emit command forms only."""

import os
import shlex
import sys
from pathlib import Path

marker = Path("/etc/outpost-it-machine")
if (os.uname().sysname != "Linux" or marker.is_symlink() or not marker.is_file()
        or marker.stat().st_uid != 0 or marker.stat().st_mode & 0o022
        or not marker.read_text().strip().startswith("outpost-it-")):
    raise SystemExit("This check requires a disposable Linux integration guest.")

home = Path("/home/dev")
ops = []
apt = []
for log in sorted(Path("/var/lib/outpost/logs").glob("*")):
    if not log.is_file() or log.is_symlink():
        raise SystemExit("Expected a regular command log.")
    for line in log.read_text().splitlines():
        if not (line.startswith('["') and line.endswith("]")):
            continue
        argv = shlex.split(line[1:-1])
        if argv[0] == "apt-get":
            apt.append(argv[1:])
        if Path(argv[0]).name in {"sh", "bash", "mise", "tree-sitter", "hc", "herdr-core", "gh",
                                  "codex", "claude", "nvim", "node"} or argv[0].startswith("/opt/outpost/"):
            raise SystemExit("A root command attempted to run a shell or a workbench program.")
        if argv[0] != "/usr/sbin/runuser":
            continue
        assert argv[1:6] == ["-u", "dev", "--", "/usr/bin/gnuenv", "-i"]
        cmd = next(i for i in range(6, len(argv)) if "=" not in argv[i])
        assert argv[cmd].startswith("/usr/bin/gnu") and os.access(argv[cmd], os.X_OK)
        ops.append((Path(argv[cmd]).name, argv[cmd + 1:]))

installed = {name.removesuffix(":" + os.environ["OUTPOST_IT_ARCH"])
             for name in Path(sys.argv[1]).read_text().splitlines()}
missing = set("git curl ca-certificates jq unzip ripgrep fd-find fzf neovim gcc g++ make".split()) - installed
prefix = ["install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--"]
if missing:
    assert len(apt) in (1, 2) and apt[0] == ["--error-on=any", "update"], "Expected a strict apt refresh."
else:
    assert not apt, "Apply ran apt with all core packages present."
if len(apt) == 2:
    assert apt[1][:len(prefix)] == prefix, "Unexpected apt install options."
    requested = apt[1][len(prefix):]
    assert requested and set(requested) <= missing and len(requested) == len(set(requested)), "Unexpected package request."
    print(f"Verified strict apt refresh and install options for {len(requested)} missing core packages.")
else:
    print(f"Observed {len(apt)} apt refresh and no package install.")

def contains(name, args):
    return (name, args) in ops

assert any(n == "gnutest" and len(a) == 2 and a[1].startswith(str(home) + "/") for n, a in ops)
assert contains("gnucat", ["--", str(home / ".bashrc")])
assert contains("gnumkdir", ["-p", "--", str(home / "projects")])
assert contains("gnudd", ["of=" + str(home / ".ssh/authorized_keys"), "conv=excl", "status=none"])
assert contains("gnuchmod", ["0600", "--", str(home / ".ssh/authorized_keys")])
moves = [a for n, a in ops if n == "gnumv" and len(a) == 4 and a[:2] == ["-T", "--"]
         and a[3] == str(home / ".bashrc")]
assert len(moves) == 1
temp = moves[0][2]
stage = str(Path(temp).parent)
assert Path(stage).parent == home
ordered = [("gnumkdir", ["-m", "0700", "--", stage]),
           ("gnudd", ["of=" + temp, "conv=excl", "status=none"]),
           ("gnuchmod", ["0600", "--", temp]), ("gnumv", moves[0]), ("gnurmdir", ["--", stage])]
positions = [ops.index(op) for op in ordered]
assert positions == sorted(positions) and not os.path.lexists(stage)
print("Verified developer runuser, gnuenv -i, gnutest, gnucat, gnumkdir, gnudd conv=excl, gnuchmod, gnumv -T and gnurmdir in the apply log.")

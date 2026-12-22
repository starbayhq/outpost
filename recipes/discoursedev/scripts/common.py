#!/usr/bin/python3 -ISB
# Outpost embeds this prefix in all three programs. Isolate imports and disable bytecode writes.
import hashlib
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys

MISE = Path("/usr/local/bin/mise")
# Match the raw Workbench downloads. Other managed releases may have different
# GitHub backend verification semantics.
MISE_DIGESTS = {
    "amd64": "78c52668fc94bc7e4b82a902f9a192f80296edd7a04990c4ff4da47d174ccdef",
    "arm64": "1ce80ad2b79f13e322c33ae25ecb221b1951fc25c85d5c52a19d05d5d6772395",
}
TOOL = "github:discourse/dv"
FIRST = "1.0.116"
DIGESTS = {
    "amd64": "b9825e6792ad90bda5573076581a6b39de658dac6dabd247530683a89546169e",
    "arm64": "ab4db24c163f217f890af046fc415cba56687c448c358a42d30fb04afff69bd4",
}
HOME = Path(os.environ["HOME"])
CONFIG = HOME / ".config/mise"
PIN = CONFIG / "conf.d/dv.toml"
DATA = HOME / ".local/share/mise"
INSTALLS = DATA / "installs/github-discourse-dv"
PENDING = INSTALLS / ".outpost-dv.pending"
SHIM = DATA / "shims/dv"


def require(ok):
    if not ok:
        raise ValueError("unexpected dv installation")


def metadata(path):
    try:
        return path.lstat()
    except FileNotFoundError:
        return None


def directory(path):
    # Check every component before traversing it, including dangling links.
    info = metadata(path)
    if info is None:
        return False
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.geteuid()
            and os.access(path, os.X_OK))
    return True


def regular(path):
    info = metadata(path)
    if info is None:
        return False
    require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1
            and info.st_uid == os.geteuid() and os.access(path, os.R_OK))
    return True


def pin(version, arch, checksum, binary):
    return ('# Managed by Starbay Outpost discourse-dev/dv\n'
            f'# dv sha256:{binary}\n'
            f'[tools."{TOOL}"]\n'
            f'version = "{version}"\n'
            f'asset_pattern = "dv_{version}_linux_{arch}.tar.gz"\n'
            f'checksum = "sha256:{checksum}"\n').encode()


def small_file(path):
    with path.open("rb") as f:
        data = f.read(1024)
    require(len(data) < 1024)
    return data


def numbers(version):
    require(re.fullmatch(r"[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}", version))
    parts = tuple(map(int, version.split(".")))
    require(".".join(map(str, parts)) == version)
    return parts


def selection(arch):
    if not regular(PIN):
        return FIRST, DIGESTS[arch], None
    data = small_file(PIN)
    # Extract only bounded fields, then require a byte-for-byte canonical file.
    text = data.decode("ascii")
    binary, checksum = re.findall(r'sha256:([0-9a-f]{64})', text)
    version, = re.findall(r'version = "([^"]+)"', text)
    require(numbers(version) >= numbers(FIRST))
    require(version != FIRST or checksum == DIGESTS[arch])
    require(data == pin(version, arch, checksum, binary))
    return version, checksum, binary


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def verify(path, version):
    require(regular(path) and os.access(path, os.X_OK))
    result = subprocess.run([path, "version"], env=dict(os.environ, DV_SKIP_UPDATE_CHECK="1"),
                            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                            stderr=subprocess.DEVNULL, check=True, timeout=10)
    require(re.fullmatch(rb"dv version " + re.escape(version.encode()) +
                         rb" \(commit: [0-9a-f]+, built: [^\r\n()]+\)\n", result.stdout))


def shim_ready():
    if metadata(SHIM) is None:
        return False
    require(SHIM.readlink() == MISE)
    return True


def check_config():
    # Accept the Workbench seed, including earlier numeric Node pins. Do not
    # evaluate arbitrary home configuration to see whether it overrides dv.
    fragments = {}
    seed = CONFIG / "config.toml"
    if regular(seed):
        fragments[seed] = small_file(seed)
        require(re.fullmatch(rb'\[tools\]\nnode = "[0-9]+\.[0-9]+\.[0-9]+"\n', fragments[seed]))
    if directory(PIN.parent):
        seen = {"dv", "node", "nodejs"}
        for path in PIN.parent.iterdir():
            if path == PIN:
                continue
            require(regular(path))
            if path.suffix != ".toml":
                continue
            # One simple numeric tool pin per fragment. No other tables,
            # templates, backend options or duplicate tool names.
            fragments[path] = small_file(path)
            match = re.fullmatch(
                rb'\[tools\]\n("?)([a-z][a-z0-9_-]*)\1[ \t]*=[ \t]*"[0-9]+\.[0-9]+\.[0-9]+"\n?',
                fragments[path])
            require(match)
            name = match[2].decode("ascii")
            if name == "golang":
                name = "go"
            require(name not in seen)
            seen.add(name)
    if directory(CONFIG):
        require(all(p == seed for p in CONFIG.iterdir() if p.suffix in (".toml", ".lock")))
    for name in (".tool-versions", ".miserc.toml", ".config/mise.toml", ".mise", "mise"):
        require(metadata(HOME / name) is None)
    require(not any(re.fullmatch(r"\.?mise(\..*)?\.toml", p.name) for p in HOME.iterdir()))
    return fragments


def pending():
    if not regular(PENDING):
        return False
    require(regular(PIN) and small_file(PENDING) == small_file(PIN))
    return True


def reviewed_mise(arch):
    require(str(MISE.readlink()) == "/opt/outpost/mise-2026.12.6/mise"
            and digest(MISE) == MISE_DIGESTS[arch])


def inspect():
    require(os.geteuid() != 0 and HOME.resolve(strict=True) == HOME and directory(HOME))
    for leaf in (PIN.parent, HOME / ".local/bin", INSTALLS, SHIM.parent,
                 HOME / ".cache/mise", HOME / ".local/state/mise"):
        path = HOME
        for part in leaf.relative_to(HOME).parts:
            path /= part
            if not directory(path):
                break
    check_config()

    # Workbench can still be pending. A launcher it preserved may be foreign.
    ready = metadata(MISE) is not None
    if ready:
        require(re.fullmatch(r"/opt/outpost/mise-[0-9]+\.[0-9]+\.[0-9]+/mise",
                             str(MISE.readlink())) and os.access(MISE, os.X_OK))
    require(metadata(HOME / ".local/bin/dv") is None)
    shim = shim_ready()
    if ready and shim:
        require(shutil.which("dv") == str(SHIM))

    arch = {"x86_64": "amd64", "aarch64": "arm64"}[os.uname().machine]
    version, checksum, binary = selection(arch)
    # Without our pin there is no evidence this is our tool directory.
    require(binary is not None or metadata(INSTALLS) is None)
    root = INSTALLS / version
    executable = root / "dv"
    if directory(root):
        require(all(p.name in ("dv", "LICENSE", "README.md") and regular(p)
                    for p in root.iterdir()))
    backend = regular(INSTALLS / ".mise.backend.toml")
    resolved = not pending() and shim
    installed = regular(executable)
    if ready and not (installed and resolved):
        reviewed_mise(arch)
    if installed:
        require(backend)
        require(digest(executable) == binary)
        verify(executable, version)
    return ready, resolved, installed, arch, version, checksum, binary

#!/usr/bin/python3 -ISB
"""Inspect numeric mise pins and installed binaries without running mise or a shim."""
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tomllib

HOME = Path(os.environ["HOME"])
MISE = Path("/usr/local/bin/mise")
CONFIG = HOME / ".config/mise"
PARTS = CONFIG / "conf.d"
SOURCE = {"node": CONFIG / "config.toml", "go": PARTS / "go.toml", "lazygit": PARTS / "lazygit.toml"}


def require(ok):
    if not ok:
        raise ValueError("unexpected tool or pin")


def present(path, directory=False):
    try:
        info = path.lstat()
    except FileNotFoundError:
        return False
    require(info.st_uid == os.geteuid() and not info.st_mode & stat.S_IWOTH)
    if directory:
        require(stat.S_ISDIR(info.st_mode) and os.access(path, os.X_OK))
    else:
        require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1)
    return True


def numbers(version):
    require(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", version))
    parts = tuple(map(int, version.split(".")))
    require(".".join(map(str, parts)) == version)
    return parts


def pins():
    versions, files = {}, {}
    require(HOME.resolve(strict=True) == HOME and present(HOME, True))
    for path in HOME.iterdir():
        require(path.name not in (".tool-versions", ".miserc.toml", ".mise", "mise")
                and not re.fullmatch(r"\.?mise(\..*)?\.toml", path.name))
    if not present(CONFIG.parent, True):
        return versions, files
    require(not present(CONFIG.parent / "mise.toml"))
    if not present(CONFIG, True):
        return versions, files
    require(all(p == SOURCE["node"] or p.suffix not in (".toml", ".lock") for p in CONFIG.iterdir()))
    paths = [SOURCE["node"]]
    if present(PARTS, True):
        paths.extend(p for p in PARTS.iterdir() if p.suffix == ".toml")
    for path in paths:
        if not present(path):
            continue
        with path.open("rb") as f:
            files[path] = f.read(4097)
        require(len(files[path]) <= 4096)
        config = tomllib.loads(files[path].decode())
        require(config.keys() == {"tools"})
        tools = config["tools"]
        if path in (SOURCE["go"], SOURCE["lazygit"]):
            require(tools.keys() == {path.stem})  # Only these single-tool files can be replaced.
        for name, source in SOURCE.items():
            require((name in tools) == (path == source))
        for name, version in tools.items():
            if name == "github:discourse/dv":
                require(path == PARTS / "dv.toml" and version.keys() == {"version", "asset_pattern", "checksum"})
                require(re.fullmatch(r"dv_[0-9.]+_linux_(amd64|arm64)\.tar\.gz", version["asset_pattern"]))
                require(re.fullmatch(r"sha256:[0-9a-f]{64}", version["checksum"]))
                name, version = "dv", version["version"]
            require(re.fullmatch(r"[a-z][a-z0-9_-]*", name) and name not in ("nodejs", "golang") and name not in versions)
            numbers(version)
            versions[name] = version
    return versions, files


def executable(name, version):
    path = HOME
    for part in (".local", "share", "mise", "installs", name, version):
        path /= part
        if not present(path, True):
            return None
    if name != "lazygit":
        path /= "bin"
        if not present(path, True):
            return None
    exe = path / name
    return exe if present(exe) and os.access(exe, os.X_OK) else None


def shim_ready(name):
    shim = HOME / ".local/share/mise/shims" / name
    selected = shutil.which(name)
    require(selected != str(HOME / ".local/bin" / name))
    try:
        shim.lstat()
    except FileNotFoundError:
        return False
    require(selected == str(shim) and shim.samefile(MISE))
    return True


def read_version(exe, arg, pattern, **env):
    # Keep the check observational even on the first run.
    require(os.geteuid() != 0)
    out = subprocess.check_output([exe, arg], timeout=10, stdin=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                  cwd="/", env={"PATH": "/usr/bin:/bin", **env})
    match = re.fullmatch(pattern, out)
    require(match)
    return match[1].decode()


def go_version(exe):
    return read_version(exe, "version", rb"go version go(\S+) \S+/\S+\n?", GOENV="off", GOTOOLCHAIN="local")


def check(name, target=None, required=()):
    try:
        version = pins()[0].get(name)
        try:
            MISE.lstat()
        except FileNotFoundError:
            sys.exit(1)
        require(MISE.is_file() and os.access(MISE, os.X_OK))
        exe = version and executable(name, version)
        ready = exe and shim_ready(name)
        if ready and name == "go":
            ready = version == target == go_version(exe)
        if ready and name == "node":
            actual = read_version(exe, "--version", rb"v(\S+)\n?")
            numbers(actual)
            ready = version == actual
        sys.exit(0 if ready and all(shutil.which(os.path.expanduser(p)) for p in required) else 1)
    except Exception:
        sys.exit(2)

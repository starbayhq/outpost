#!/usr/bin/python3 -ISB
# Outpost embeds the build's validated names immediately after this prefix.
import os
from pathlib import Path
import re
import stat
import subprocess
import sys


def require(condition):
    if not condition:
        raise ValueError()


def metadata(path):
    try:
        return path.lstat()
    except FileNotFoundError:
        return None


def directory(path, uid):
    info = path.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == uid and not info.st_mode & 0o022)
    return info


def regular(path, uid, mode=None):
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == uid and info.st_nlink == 1
            and not info.st_mode & 0o022)
    if mode is not None:
        require(stat.S_IMODE(info.st_mode) == mode)
    return info


def read_file(path, info, limit=65536):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb") as f:
        require(os.fstat(f.fileno()) == info)
        data = f.read(limit + 1)
        require(len(data) <= limit)
        return data


def trusted_parents(path):
    for parent in reversed(path.parents):
        directory(parent, 0)


def developer_id(uid):
    return uid >= 1000 and uid != 65534


def developer_home(home):
    require(developer_id(os.geteuid()) and home != Path("/") and home.resolve(strict=True) == home)
    directory(home, os.geteuid())
    return home


def credential_info(path):
    require(stat.S_IMODE(directory(path.parent, os.geteuid()).st_mode) == 0o700)
    return regular(path, os.geteuid(), 0o600)

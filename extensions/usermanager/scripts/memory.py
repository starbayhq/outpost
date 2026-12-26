#!/usr/bin/python3 -ISB
"""Check the developer's cgroup and the settings systemd saves for future boots."""
import os
from pathlib import Path
import stat


def target():
    # The Go guard checks the forward and reverse lookups. Re-read the local
    # record here because provisioning can create the account during apply.
    name = os.environ['OUTPOST_DEVELOPER']
    rows = [s.split(':') for s in Path('/etc/passwd').read_text().splitlines()
            if s.startswith(name + ':')]
    if not rows:
        return None
    row, = rows
    uid = int(row[2])
    if not name or len(row) != 7 or not 1000 <= uid < 4294967295 or uid == 65535 or str(uid) != row[2]:
        raise ValueError('invalid developer account')
    return f'user-{uid}.slice'


def pending(unit, high, maximum):
    group = Path('/sys/fs/cgroup/user.slice') / unit
    settings = Path('/etc/systemd/system.control') / (unit + '.d')
    for directory in (settings.parent, settings):
        try:
            info = directory.lstat()
        except FileNotFoundError:
            break
        if not stat.S_ISDIR(info.st_mode) or info.st_uid or info.st_gid or info.st_mode & 0o022:
            raise ValueError('unsafe systemd directory')
    changes = []
    for prop, key, mib in [('MemoryHigh', 'high', high), ('MemoryMax', 'max', maximum)]:
        if not mib:
            continue
        value = str(mib << 20)
        setting = f'{prop}={value}'
        file = settings / f'50-{prop}.conf'
        try:
            info = file.lstat()
        except FileNotFoundError:
            saved = False
        else:
            if not stat.S_ISREG(info.st_mode) or info.st_uid or info.st_gid or info.st_nlink != 1 or info.st_mode & 0o022:
                raise ValueError('unsafe systemd drop-in')
            data = [s for s in file.read_text().splitlines() if s and not s.startswith('#')]
            if data != ['[Slice]', setting]:
                raise ValueError('conflicting systemd drop-in')
            saved = True
        live = (group / ('memory.' + key)).read_text().strip()
        if live not in ('max', value):
            raise ValueError('conflicting live memory setting')
        if not saved or live != value:
            changes.append(setting)
    return changes


def check(high, maximum):
    try:
        unit = target()
        if not unit or pending(unit, high, maximum):
            raise SystemExit(1)
    except FileNotFoundError:
        raise SystemExit(1)
    except (OSError, ValueError, KeyError, IndexError):
        raise SystemExit(2)


def apply(high, maximum):
    import subprocess
    unit = target()
    if not unit:
        raise SystemExit('Developer account missing.')
    changes = pending(unit, high, maximum)
    if any(arg.startswith('MemoryMax=') for arg in changes):
        current = Path('/sys/fs/cgroup/user.slice') / unit / 'memory.current'
        if int(current.read_text()) >= (maximum << 20):
            raise SystemExit('Developer memory use must fall below the new maximum before applying.')
    if changes:
        subprocess.run(['/usr/bin/systemctl', '--no-ask-password', 'set-property', unit, *changes], check=True)

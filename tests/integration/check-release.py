"""Verify a local release as data. Never invoke its installer or its executable."""

import argparse
import hashlib
import re
import struct
import tarfile
from pathlib import Path


def require(condition, message):
    if not condition:
        raise ValueError(message)


def check(archive, notice, installer, arch, expected):
    match = re.fullmatch(r"(starbay-outpost-([0-9][a-zA-Z0-9_.+-]*)-linux-(amd64|arm64))\.tar\.gz", archive.name)
    require(match is not None and match[3] == arch, "Archive name or architecture differs.")
    prefix, version = match[1], match[2]
    with archive.open("rb") as stream:
        header = stream.read(10)
    require(header[:3] == b"\x1f\x8b\x08" and not header[3] & 8 and header[4:8] == bytes(4),
            "Gzip contains a name or timestamp, or has an invalid header.")
    entries = ("", "/LICENSE", "/THIRD-PARTY-NOTICES.md", "/VERSION", "/bin", "/bin/starbay-outpost", "/install.sh")
    with tarfile.open(archive, "r:gz") as bundle:
        members = bundle.getmembers()
        require([m.name for m in members] == [prefix + n for n in entries], "Archive members or order differ.")
        for member, suffix in zip(members, entries):
            directory = suffix in ("", "/bin")
            mode = 0o755 if directory or suffix in ("/install.sh", "/bin/starbay-outpost") else 0o644
            require((member.isdir() if directory else member.isfile()) and member.mode == mode and
                    (member.uid, member.gid, member.uname, member.gname) == (0, 0, "", "") and
                    member.mtime == members[0].mtime, "Archive type, ownership, mode or timestamp differs.")
        def read(name):
            return bundle.extractfile(prefix + "/" + name).read()
        require(read("VERSION") == (version + "\n").encode(), "Archive version differs.")
        require(read("install.sh") == installer.read_bytes(), "Installer differs from the reviewed source.")
        notices = read("THIRD-PARTY-NOTICES.md")
        require(notices == notice.read_bytes(), "Release notice differs from the reviewed source.")
        require(read("LICENSE") == notice.with_name("LICENSE").read_bytes(), "License differs from the reviewed source.")
        for term in (b"lazyvim/starter", b"803bc181d7c0d6d5eeba9274d9be49b287294d99",
                     b"apache license", b"end of terms and conditions"):
            require(term in notices.lower(), "Release notice lacks starter attribution or Apache license text.")
        elf = read("bin/starbay-outpost")
    require(hashlib.sha256(elf).hexdigest() == expected, "Release payload differs from the reviewed SHA-256.")
    require(elf[:6] == b"\x7fELF\x02\x01" and struct.unpack_from("<H", elf, 18)[0] ==
            {"amd64": 62, "arm64": 183}[arch], "ELF architecture differs.")
    offset, = struct.unpack_from("<Q", elf, 32)
    size, count = struct.unpack_from("<HH", elf, 54)
    require(size == 56 and count and offset + count * size <= len(elf), "Invalid ELF program headers.")
    for index in range(count):
        kind, _, start, _, _, length, _, _ = struct.unpack_from("<IIQQQQQQ", elf, offset + index * size)
        require(kind != 3, "ELF has an interpreter.")
        if kind == 2:
            for entry in range(start, start + length, 16):
                tag, = struct.unpack_from("<q", elf, entry)
                if tag == 0:
                    break
                require(tag != 1, "ELF needs a shared library.")
    print(f"Verified linux/{arch} archive, static ELF, SHA-256 and starter attribution.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path)
    parser.add_argument("notice", type=Path)
    parser.add_argument("installer", type=Path)
    parser.add_argument("arch", choices=("amd64", "arm64"))
    parser.add_argument("expected_sha256")
    args = parser.parse_args()
    try:
        check(args.archive, args.notice, args.installer, args.arch, args.expected_sha256)
    except (OSError, ValueError, struct.error, tarfile.TarError) as exc:
        parser.exit(1, f"{exc}\n")

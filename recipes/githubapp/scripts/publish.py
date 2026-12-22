
import ctypes
import tempfile


def publish_new(source, target):
    # Linux renameat2(AT_FDCWD, ..., RENAME_NOREPLACE), even for empty directories.
    rename = ctypes.CDLL(None).renameat2
    require(rename(-100, os.fsencode(source), -100, os.fsencode(target), 1) == 0)

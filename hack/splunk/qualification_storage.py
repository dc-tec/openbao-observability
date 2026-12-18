"""Initialize the anonymous data mount in the disposable Splunk qualification container."""

import grp
import os
import pwd
import stat
import sys
from pathlib import Path

VOLUME = Path("/opt/splunk/var")


def describe(stage, info):
    print(f"storage {stage} uid={info.st_uid} gid={info.st_gid} mode={stat.S_IMODE(info.st_mode):04o}", flush=True)


def initialize(path, uid, gid):
    if uid <= 0 or gid <= 0 or path.resolve(strict=True) != path:
        raise ValueError("unsafe service identity or path")
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        if os.listdir(fd):
            raise ValueError("data volume is not empty")
        describe("before", os.fstat(fd))
        os.fchown(fd, uid, gid)
        os.fchmod(fd, 0o750)
        describe("after", os.fstat(fd))
    finally:
        os.close(fd)


def check_access(path, uid, gid):
    # This process drops privileges permanently. The parent starts the usual provisioning script.
    os.setgroups([])
    os.setgid(gid)
    os.setuid(uid)
    if (os.geteuid(), os.getegid()) != (uid, gid):
        raise ValueError("wrong service identity")

    for name in ("log", "run"):
        parent = path / name
        parent.mkdir(mode=0o750)
        directory = parent / "splunk"
        directory.mkdir(mode=0o750)
        probe = directory / ".qualification"
        with probe.open("xb") as stream:
            stream.write(b"ok")
        probe.unlink()
        describe(name, directory.stat())
    print(f"storage access=passed uid={uid} gid={gid}", flush=True)


def prepare():
    # Docker bind mounts can share a device with their parent. Check the actual mount table.
    mounts = Path("/proc/self/mountinfo").read_bytes().splitlines()
    if sum(row.split()[4] == os.fsencode(VOLUME) for row in mounts) != 1:
        raise ValueError("expected a separate data mount")
    account = pwd.getpwnam("splunk")
    group = grp.getgrnam("splunk")
    if account.pw_gid != group.gr_gid or (os.getenv("SPLUNK_USER"), os.getenv("SPLUNK_GROUP")) != ("splunk", "splunk"):
        raise ValueError("unexpected service account")
    initialize(VOLUME, account.pw_uid, group.gr_gid)
    check_access(VOLUME, account.pw_uid, group.gr_gid)


if __name__ == "__main__":
    if Path(__file__) != Path("/openbao/storage.py") or os.getenv("SPLUNK_HOME") != "/opt/splunk":
        sys.exit("storage access=refused outside the qualification container")
    try:
        prepare()
    except OSError as error:
        sys.exit(f"storage access=failed errno={error.errno}")
    except (ValueError, KeyError) as error:
        sys.exit(f"storage access=refused reason={error}")

#!/usr/bin/python3 -I
"""Restricted SSH command run by takt-deploy. Only two fixed commands use sudo."""
import fcntl
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
from urllib.request import urlopen

BASE = Path("/opt/takt/managed")
CURRENT = BASE / "current"
LIMIT = 64 * 1024 * 1024
RESTART = ["sudo", "-n", "/usr/bin/systemctl", "restart", "takt.service"]


def unpack(data, target):
    total = 0
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as archive:
        for item in archive:
            if item.isdir():
                continue
            name = item.name
            total += item.size
            if (not item.isfile() or total > LIMIT or ".." in name.split("/")
                    or not (name == "takt" or re.fullmatch(r"web/dist/[\w./-]+", name))):
                raise ValueError("Invalid release member")
            out = target / name
            out.parent.mkdir(parents=True, exist_ok=True)
            with archive.extractfile(item) as src, out.open("xb") as dst:
                shutil.copyfileobj(src, dst)
            out.chmod(0o755 if name == "takt" else 0o644)
    for name in ("takt", "web/dist/index.html"):
        if not (target / name).stat().st_size:
            raise ValueError("Incomplete release")
    (target / ".local").symlink_to("/var/lib/takt")


def switch(target):
    link = BASE / "next"
    link.unlink(missing_ok=True)
    link.symlink_to(target)
    link.replace(CURRENT)


def restart_and_check(target):
    subprocess.run(RESTART, check=True)
    index = (target / "web/dist/index.html").read_bytes()
    for _ in range(20):
        try:
            with urlopen("http://127.0.0.1:8087/api/me", timeout=2) as res:
                ok = json.load(res).get("role") == "guest"
            with urlopen("http://127.0.0.1:8087/", timeout=2) as res:
                if ok and res.read() == index:
                    return
        except (OSError, ValueError):
            pass
        time.sleep(1)
    raise RuntimeError("Health check failed")


def deploy():
    command = re.fullmatch(r"deploy ([a-f0-9]{40}) ([a-f0-9]{64})", os.getenv("SSH_ORIGINAL_COMMAND", ""))
    if not command:
        sys.exit("Expected a deployment request")
    revision, digest = command.groups()
    signal.alarm(120)
    data = sys.stdin.buffer.read(LIMIT + 1)
    signal.alarm(0)
    if len(data) > LIMIT or hashlib.sha256(data).hexdigest() != digest:
        sys.exit("Invalid release size or checksum")

    # Finish the switch or rollback even if the SSH client disconnects.
    signal.signal(signal.SIGHUP, signal.SIG_IGN)
    previous = CURRENT.resolve(strict=True)
    release = Path(tempfile.mkdtemp(prefix=revision + "-", dir=BASE / "releases"))
    try:
        unpack(data, release)
        release.chmod(0o755)
        subprocess.run(["sudo", "-n", "/usr/local/sbin/takt-backup"], check=True)
        switch(release)
        try:
            restart_and_check(release)
        except Exception:
            switch(previous)
            restart_and_check(previous)
            print("Previous version restored", file=sys.stderr)
            raise
    except Exception:
        if CURRENT.resolve() != release:
            shutil.rmtree(release)
        raise

    releases = sorted((BASE / "releases").iterdir(), key=lambda p: p.stat().st_mtime, reverse=True)
    for old in releases[5:]:
        if old not in (release, previous) and re.fullmatch(r"[a-f0-9]{40}-[\w-]+", old.name):
            shutil.rmtree(old)
    print("Deployed and verified", revision)


if __name__ == "__main__":
    os.umask(0o022)
    with (BASE / "deploy.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        deploy()

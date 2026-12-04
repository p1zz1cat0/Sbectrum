#!/usr/bin/env python3
"""Build a static release directory for the shared CLI."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
VERSION = re.compile(r"v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?")
PLATFORMS = (("darwin", "arm64"), ("darwin", "x64"), ("linux", "arm64"), ("linux", "x64"))

def atomic_write(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as stream:
        pending = Path(stream.name)
        try:
            stream.write(data)
            stream.flush()
            os.fsync(stream.fileno())
            stream.close()
            os.replace(pending, path)
        finally:
            pending.unlink(missing_ok=True)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("version")
    parser.add_argument("output", nargs="?", type=Path, default=ROOT / ".build/release")
    args = parser.parse_args()
    if not VERSION.fullmatch(args.version):
        parser.error("version must be a semantic version")
    output = args.output.resolve()
    releases = output / "releases"
    releases.mkdir(parents=True, exist_ok=True)
    destination = releases / args.version
    if destination.exists():
        parser.error("release already exists; version artifacts are immutable")
    stable_path = releases / "stable.txt"
    stable = stable_path.read_text().strip() if stable_path.exists() else ""
    if stable and (not VERSION.fullmatch(stable) or "-" in stable):
        parser.error("invalid existing stable release")
    if "-" in args.version and not stable:
        parser.error("publish a stable release before publishing a prerelease")

    with tempfile.TemporaryDirectory(prefix=".release-", dir=releases) as temporary:
        staged = Path(temporary)
        for system, arch in PLATFORMS:
            directory = staged / f"{system}-{arch}"
            directory.mkdir()
            target = directory / "sbec"
            env = dict(os.environ, CGO_ENABLED="0", GOOS=system,
                       GOARCH="amd64" if arch == "x64" else arch)
            subprocess.run(["go", "build", "-trimpath", "-ldflags",
                            f"-s -w -X sbectrum/internal/core.BuildVersion={args.version}",
                            "-o", str(target), "./cmd/sbec"],
                           cwd=ROOT, env=env, check=True)
            digest = hashlib.sha256(target.read_bytes()).hexdigest()
            (directory / "sbec.sha256").write_text(digest + "\n")
        shutil.copyfile(ROOT / "THIRD_PARTY_NOTICES.md", staged / "THIRD_PARTY_NOTICES.md")
        os.rename(staged, destination)

    if "-" not in args.version:
        current = tuple(map(int, args.version.lstrip("v").split(".")))
        if not stable or current >= tuple(map(int, stable.lstrip("v").split("."))):
            stable = args.version
    atomic_write(output / "install.sh", (ROOT / "Scripts/install/install.sh").read_bytes())
    (output / "install.sh").chmod(0o755)
    atomic_write(stable_path, (stable + "\n").encode())
    print(output)

if __name__ == "__main__":
    main()

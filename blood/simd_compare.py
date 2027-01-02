"""Compare the same Go and Blood drivers before and after the numeric optimizations."""
from pathlib import Path
import shutil
import subprocess
import tempfile

import compare

BASE = "2b7de063b276c6ff9abfcf00344b1ae28369f197"


def cases():
    yield from compare.extended_cases()
    for label, item in [("short-fractions", b"1.2"), ("signed", b"-123"), ("zeros", b"0")]:
        yield label, "document", 1500, b"[" + b",".join([item] * 3000) + b"]"
    for n in (2, 7, 8, 12, 16, 19):
        yield f"int{n}", "integer", 2000000, b"1234567890123456789"[:n]


def main(tmp):
    here = compare.HERE
    archive = tmp / "base.tar"
    subprocess.run(["git", "archive", "-o", archive, BASE], cwd=here.parent, check=True)
    old = tmp / "before"
    shutil.unpack_archive(archive, old)
    for driver in ("baseline.go.in", "main.blood.in"):
        shutil.copy(here / driver, old / "blood")
    runners = []
    for label, source in [("old", old / "blood"), ("new", here)]:
        target = tmp / label
        target.mkdir()
        go, blood = compare.build(target, ("swar",), source=source)
        runners.extend([go.rename(tmp / ("go-" + label)), blood.rename(tmp / ("b-" + label))])
    compare.compare(tmp, runners, cases(), go_runners=set(runners[::2]))


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as directory:
        main(Path(directory))

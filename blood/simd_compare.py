"""Compare the same Go and Blood drivers before and after the scanner optimizations."""
import argparse
from pathlib import Path
import shutil
import subprocess
import tempfile

import compare

BASE = "2b7de063b276c6ff9abfcf00344b1ae28369f197"
PRE_INDEX = "614748f912e033b70e7c45518606475bd7de59c9"


def cases():
    yield from compare.extended_cases()
    for label, item in [("short-fractions", b"1.2"), ("signed", b"-123"), ("zeros", b"0")]:
        yield label, "document", 1500, b"[" + b",".join([item] * 3000) + b"]"
    for n in (2, 7, 8, 12, 16, 19):
        yield f"int{n}", "integer", 2000000, b"1234567890123456789"[:n]


def main(tmp, index=False):
    here = compare.HERE
    archive = tmp / "base.tar"
    subprocess.run(["git", "archive", "-o", archive, PRE_INDEX if index else BASE], cwd=here.parent, check=True)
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
    workloads = compare.extended_cases() if index else cases()
    compare.compare(tmp, runners, workloads, go_runners=set(runners[::2]))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--index", action="store_true", help="compare with the numeric optimizations already enabled")
    options = parser.parse_args()
    with tempfile.TemporaryDirectory() as directory:
        main(Path(directory), options.index)

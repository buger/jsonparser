"""Compare the same Go and Blood drivers before and after the scanner optimizations."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

import compare

RELEASE = "a415de62fd19aca9154a4d46dd14f44b06ebfb41"  # v1.8.0
BASE = "2b7de063b276c6ff9abfcf00344b1ae28369f197"
PRE_BATCH = "a6394e27d4e4af2d48bbf5315078dce55a57b872"
PRE_INDEX = "614748f912e033b70e7c45518606475bd7de59c9"


def cases():
    yield from compare.extended_cases()
    for label, item in [("short-fractions", b"1.2"), ("signed", b"-123"), ("zeros", b"0")]:
        yield label, "document", 1500, b"[" + b",".join([item] * 3000) + b"]"
    for n in (2, 7, 8, 12, 16, 19):
        yield f"int{n}", "integer", 2000000, b"1234567890123456789"[:n]


def checkout(tmp, label, revision):
    archive = tmp / (label + ".tar")
    subprocess.run(["git", "archive", "-o", archive, revision], cwd=compare.HERE.parent, check=True)
    target = tmp / label
    shutil.unpack_archive(archive, target)
    return target


def iteration_cases():
    yield from compare.array_cases()
    data = next(compare.array_cases())[-1]
    for mode in ("array-count", "array-index"):
        yield mode, mode, 1000, data

    for name, values in (
        ("ten", list(range(10))),
        ("single-digit", [i % 10 for i in range(5600)]),
        ("mixed-width", [10 ** (i % 9) + 1 for i in range(5600)]),
        ("signed", list(range(-2800, 2800))),
        ("padded", list(range(5600))),
        ("fractions", [1.25] * 3000),
    ):
        comma = ", " if name == "padded" else ","
        raw = json.dumps(values, separators=(comma, ":")).encode()
        mode = "array-raw" if name == "fractions" else "array-int"
        yield name, mode, 250000 if name == "ten" else 1000, raw
    for case in compare.workloads():
        if case[0] in ("small", "medium", "large"):
            yield case


def main(tmp, index=False, release=False, iteration=False):
    here = compare.HERE
    baseline = PRE_BATCH if iteration else PRE_INDEX if index else BASE
    old = checkout(tmp, "before", baseline)
    for driver in ("baseline.go.in", "main.blood.in"):
        shutil.copy(here / driver, old / "blood")
    if iteration:
        old_build = tmp / "build-old"
        old_build.mkdir()
        _, previous = compare.build(old_build, ("swar",), source=old / "blood")
        go, blood, pull = compare.build(tmp, ("swar", "pull"))
        runners = [go, previous.rename(tmp / "previous"), blood.rename(tmp / "blood"), pull]
        compare.compare(tmp, runners, iteration_cases())
        return
    if release:
        from writes import DATA
        # The released Go module contains no Blood package. Use the PR
        # snapshot before SIMD for the independent Blood comparison.
        prior = checkout(tmp, "release", RELEASE)
        go_old = tmp / "go-1.8"
        shutil.copy(here / "baseline.go.in", tmp / "release.go")
        subprocess.run(["go", "build", "-o", go_old, tmp / "release.go"], cwd=prior, check=True)
        old_build = tmp / "build-old"
        old_build.mkdir()
        _, old_blood = compare.build(old_build, ("swar",), source=old / "blood")
        go, blood, pull = compare.build(tmp, ("swar", "pull"))
        go = go.rename(tmp / "go-pr")
        runners = [go_old, go, old_blood.rename(tmp / "blood-old"), blood.rename(tmp / "blood-pr")]
        reads = list(compare.extended_cases()) + list(compare.array_cases())[1:]
        compare.compare(tmp, runners + [pull], reads, go_runners={go_old, go})
        edits = [(name, name, 200000, DATA) for name in ("set", "append", "delete")]
        edits.append(("multi", "multi", 400000, compare.fixtures()[b"small"]))
        compare.compare(tmp, runners, edits, go_runners={go_old, go})
        return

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
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--release", action="store_true", help="compare Go with v1.8.0 and Blood with the pre-SIMD PR snapshot")
    group.add_argument("--index", action="store_true", help="compare with the numeric optimizations already enabled")
    group.add_argument("--iteration", action="store_true", help="compare array iteration before and after Blood integer batches")
    options = parser.parse_args()
    with tempfile.TemporaryDirectory() as directory:
        main(Path(directory), options.index, options.release, options.iteration)

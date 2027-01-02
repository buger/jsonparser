"""Compare the current C and Go checkouts, optionally adding native peers.

Run python3 -B benchmark/c/compare.py --quick for a correctness smoke test.
Use --rounds 7 --blood --yyjson /path/to/yyjson/src --simdjson /path/to/singleheader
for timings. --validate adds separate full-document checks on the same inputs.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import random
import shutil
from statistics import median
import subprocess as sp
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(HERE.parent / "history"))
import run as history

# https://github.com/ibireme/yyjson/tree/0.13.0/src (6447536015f3d600f3d65323b10976103b337ca7)
YYJSON = {
    "yyjson.h": "ef803cda5c06b8962face6dfa39c3284b3bcf3e73f4d7317664690cc779679ca",
    "yyjson.c": "d2d58ef0a3b2267862dc363832c4f3185fd375aea933d5d3419d1a940d6ece2e",
}


def verify(folder, hashes):
    for name, expected in hashes.items():
        path = folder / name
        if hashlib.sha256(path.read_bytes()).hexdigest() != expected:
            raise ValueError(f"unexpected SHA-256 for {path}")


def build(tmp, args):
    cc = os.getenv("CC", "cc")
    flags = ["-O3", "-DNDEBUG", "-march=native"]
    c = [cc, "-std=c11", *flags]
    print(sp.check_output([cc, "--version"], text=True).splitlines()[0], *c[1:])
    programs = {}
    builds = {"C": [], "CPaths": ["-DC_PATHS"]}
    if args.validate:
        builds["CChecked"] = ["-DC_VALIDATE_FIRST"]
    for name, options in builds.items():
        programs[name] = tmp / name
        sp.run([*c, *options, "-I", ROOT / "c", ROOT / "c/jsonparser.c", HERE / "query.c",
                "-o", programs[name]], check=True)

    # Compile against the working tree, including uncommitted changes.
    print(sp.check_output(["go", "version"], text=True).strip(), "GOMAXPROCS=1")
    src = tmp / "go-src"
    src.mkdir()
    (src / "go.mod").write_text("module example.org/bench\n\ngo 1.13\n\n"
                                "require github.com/buger/jsonparser v0.0.0\n"
                                f"replace github.com/buger/jsonparser => {json.dumps(str(ROOT))}\n")
    history.go_program(src, tmp / "Go", "paths", "modern")
    shutil.copyfile(HERE / "plan.go.in", src / "paths.go")
    history.go_program(src, tmp / "GoPlan", "modern")
    programs.update(Go=tmp / "Go", GoPlan=tmp / "GoPlan")
    if args.yyjson:
        verify(args.yyjson, YYJSON)
        print("yyjson 0.13.0: fresh DOM + free per call, preallocated pool, immutable input")
        programs["yyjson"] = tmp / "yyjson"
        sp.run([*c, "-I", args.yyjson, args.yyjson / "yyjson.c", HERE / "yy.c",
                "-o", programs["yyjson"]], check=True)
    if args.simdjson:
        verify(args.simdjson, history.SIMDJSON)
        cxx = os.getenv("CXX", "c++")
        print(sp.check_output([cxx, "--version"], text=True).splitlines()[0],
              "-std=c++20", *flags, "simdjson v5.6.1 On-Demand, padded inputs, reused parser")
        cpp = tmp / "ondemand.cpp"
        shutil.copyfile(history.HERE / "ondemand.cpp.in", cpp)
        programs["OnDemand"] = tmp / "OnDemand"
        sp.run([cxx, "-std=c++20", *flags, "-I", args.simdjson, cpp,
                args.simdjson / "simdjson.cpp", "-o", programs["OnDemand"]], check=True)
    if args.blood:
        print(sp.check_output(["blood", "--version"], text=True).strip(), "SWAR")
        folder = tmp / "blood"
        folder.mkdir()
        _, programs["Blood"] = history.compare.build(folder, ("swar",), stdout=sys.stderr)
    return programs


def cases():
    fixtures = history.compare.fixtures()
    for mode in ("small", "medium", "large"):
        yield mode, mode, fixtures[mode.encode()]
    yield "array-int", "array-int", next(history.compare.array_cases())[-1]

    # Change all 92 answers while preserving total length. Then separately
    # permute unused fields so the three requested fields stay in source order.
    data = fixtures[b"large"]
    for case in ("new-values", "reordered"):
        doc = json.loads(data)
        for rows, key in ((doc["users"], "username"), (doc["topics"]["topics"], "slug")):
            widths = [len(r[key].encode()) for r in rows]
            for i, row in enumerate(rows):
                if case == "new-values":
                    row[key] = chr(65 + i % 26) * widths[(i + 3) % len(rows)]
                    if key == "slug":
                        row["id"] += 1 if row["id"] % 10 < 9 else -1
                elif key == "username":
                    row["id"] = row.pop("id")
                else:
                    keys = list(row)
                    keys[1], keys[2] = keys[2], keys[1]
                    rows[i] = {k: row[k] for k in keys}
        raw = data.replace(data.strip(), json.dumps(doc, ensure_ascii=False, separators=(",", ":")).encode())
        if len(raw) != len(data) or raw == data:
            raise ValueError("layout control changed size or had no effect")
        yield case, "large", raw

    rng = random.Random(322)
    limits = (10 ** (1 + i % 16) for i in range(5600))
    values = [rng.randrange(-limit, limit) for limit in limits]
    yield "signed-mixed", "array-int", json.dumps(values, separators=(",", ":")).encode()


def measure(path, mode, programs, expected, n, rounds):
    names = list(programs)
    samples = {name: [] for name in names}
    task = path.stem if path.stem == mode else f"{path.stem} ({mode})"
    print(f"\n{task} {path.stat().st_size} bytes, digest {expected}, "
          f"{rounds} rounds x {n}", flush=True)
    # Every call starts a new process. history.run checks the first and
    # accumulated digests independently of the measured time.
    for i in range(-1, rounds):
        offset = i % len(names)
        for name in names[offset:] + names[:offset]:
            elapsed = history.run((programs[name], ""), path, mode,
                                  max(10, n // 10) if i < 0 else n, expected)
            if i >= 0:
                samples[name].append(elapsed)
    print("runner        median ns/op   samples ns/op in round order")
    for name, values in samples.items():
        print(f"{name:14} {median(values):10.2f}  ", *(f"{v:.2f}" for v in values), flush=True)


def main(tmp, args):
    os.environ.update(GOWORK="off", GOMAXPROCS="1", GOFLAGS="", GOEXPERIMENT="")
    programs = build(tmp, args)
    print("Two alternating input copies. Setup, file I/O and first query excluded.")
    rounds = args.rounds or (1 if args.quick else 7)
    for label, mode, data in cases():
        path = tmp / f"{label}.json"
        path.write_bytes(data)
        active = dict(programs)
        if mode != "large":
            del active["GoPlan"]
        n = history.COUNTS[mode] // (2 if label == "signed-mixed" else 1)
        expected = history.compare.reference(mode, data)
        if mode == "large" and (expected == 3104594136428344231) != (label != "new-values"):
            raise ValueError(f"unexpected large-document digest for {label}")
        measure(path, mode, active, expected, 10 if args.quick else n, rounds)
        if args.validate:
            validators = {"C": programs["C"], "json.Valid": programs["GoPlan"]}
            if "yyjson" in programs:
                validators["yyjson"] = programs["yyjson"]
            measure(path, "validate", validators, 1, 10 if args.quick else n // 3, rounds)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--quick", action="store_true", help="10 iterations per sample")
    parser.add_argument("--rounds", type=int, help="rotated timing rounds (default 7, quick 1)")
    parser.add_argument("--blood", action="store_true", help="add Blood SWAR")
    parser.add_argument("--simdjson", type=Path, help="simdjson v5.6.1 singleheader directory")
    parser.add_argument("--yyjson", type=Path, help="yyjson 0.13.0 src directory")
    parser.add_argument("--validate", action="store_true", help="time validation separately")
    options = parser.parse_args()
    if options.rounds is not None and options.rounds < 1:
        parser.error("rounds must be positive")
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder), options)

"""Compare the same checked outputs across historic Go releases, Blood and peers."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
from statistics import median
import subprocess as sp
import sys
import tempfile

import replay

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "blood"))
import compare
from simd_compare import checkout

REVS = {
    "launch": "faf14254f6280583071671db199ed1c696488021",
    "day3": "fa30cd8cc294289f9117eedcd747f025cddd6b92",
    "v1.0.0": "5754b3eaeae78aeca49528d2ab980c0f26ca707c",
    "v1.6.1": replay.ANNIVERSARY,
    "v1.8.0": "a415de62fd19aca9154a4d46dd14f44b06ebfb41",
    "PR322": replay.CURRENT,
}
COUNTS = {"small": 140000, "medium": 18000, "large": 2400, "array-int": 600}
SIMDJSON = {  # v5.6.1 singleheader/
    "simdjson.h": "25a27e4e56907ce7a2dc13ad2a8d63a0bf25f2c45b863d570df7d2316de44e19",
    "simdjson.cpp": "0f45413c427dea646e85b4bf51e57afd21d076a1549f3fda016565e2e3b9c528",
}


def go_program(src, exe, *files):
    for name in ("main", *files):
        code = (HERE / (name + ".go.in")).read_text()
        if exe.name == "day3":
            code = code.replace("jp.NULL", "jp.Null")
        (src / (name + ".go")).write_text(code)
    sp.run(["go", "build", "-mod=mod", "-o", exe, "."], cwd=src, check=True)


def peers(tmp, suite, correct):
    # Isolate the article's payloads from ffjson's generated methods.
    label = "peers" if correct else "as-published"
    src = tmp / (label + "-src")
    src.mkdir()
    for name in ("go.mod", "go.sum"):
        shutil.copyfile(suite / name, src / name)
    for name in ("benchmark.go", "benchmark_easyjson.go"):
        code = (suite / name).read_text().replace("package benchmark", "package main", 1)
        if correct and name == "benchmark_easyjson.go":
            if code.count('case "full_name":') != 1:
                raise ValueError("unexpected generated decoder")
            code = code.replace('case "full_name":', 'case "fullName":')
        (src / name).write_text(code)
    go_program(src, tmp / label, "peers")
    return tmp / label


def build(tmp, simdjson, *, labels=REVS, go_only=False):
    samples = {}
    fixtures = compare.fixtures()
    sources = {}
    for label in labels:
        rev = REVS[label]
        root = sources[label] = checkout(tmp, label + "-source", rev)
        literals = (root / "benchmark/benchmark.go").read_bytes()
        old = dict(re.findall(rb"var (\w+)Fixture .*?`([^`]+)`", literals))
        for key in (b"small", b"medium", b"large"):
            if old[key] != fixtures[key]:
                raise ValueError(f"fixture changed: {label} {key}")
        legacy = label in ("launch", "day3")
        if legacy:
            # Only the March 20 source imports goterm (for disabled debug output).
            mod = "module github.com/buger/jsonparser\n\ngo 1.13\n"
            if label == "launch":
                mod += "require github.com/buger/goterm v1.0.4\n"
            (root / "go.mod").write_text(mod)
        src = root / "historycmd"
        src.mkdir()
        go_program(src, tmp / label, "paths", "legacy" if legacy else "modern")
        samples[label] = (tmp / label, "")
        print(label, rev, "fixtures identical", flush=True)
    suite = sources["v1.6.1"] / "benchmark"
    old_easy = peers(tmp, suite, False)
    exe = peers(tmp, suite, True)
    for name in ("gjson", "easyjson", "sonic", "encoding"):
        samples[name] = (exe, name + "/")
    if go_only:
        return samples, old_easy
    bdir = tmp / "blood"
    bdir.mkdir()
    # This snapshot kept its drivers alongside the Blood package.
    archived = sources["PR322"] / "blood"
    _, pull, blood = compare.build(bdir, ("pull", "swar"), source=archived,
                                   drivers=archived, stdout=sys.stderr)
    samples["Blood"] = (blood, "")
    samples["Pull"] = (pull, "")
    if simdjson:
        for name, sha in SIMDJSON.items():
            if hashlib.sha256((simdjson / name).read_bytes()).hexdigest() != sha:
                raise ValueError(f"expected simdjson v5.6.1 singleheader/{name}")
        cpp = tmp / "ondemand.cpp"
        shutil.copyfile(HERE / "ondemand.cpp.in", cpp)
        cxx = os.getenv("CXX", "c++")
        print(sp.check_output([cxx, "--version"], text=True).splitlines()[0])
        exe = tmp / "ondemand"
        sp.run([cxx, "-std=c++20", "-O3", "-DNDEBUG", "-march=native",
                "-I", simdjson, cpp, simdjson / "simdjson.cpp", "-o", exe], check=True)
        samples["OnDemand"] = (exe, "")
    return samples, old_easy


def run(program, path, mode, n, expected):
    exe, prefix = program
    out = sp.check_output([exe, path, prefix + mode, str(n)], text=True, timeout=90)
    elapsed, single, total = map(int, out.split())
    if elapsed <= 0 or (single, total) != (expected, compare.signed(n * expected)):
        raise ValueError(f"{exe.name} {prefix}{mode} returned {out!r}, expected {expected}")
    return elapsed / n


def sanity(samples, old_easy, path, data):
    # Reproduce two wrong answers. Each must match its known wrong digest.
    doc = json.loads(data)
    field = doc["person"]["github"]["company"]
    for name, program, value in [
        ("launch", samples["launch"], {**doc, "company": field}),
        ("easyjson-archived", (old_easy, "easyjson/"), json.loads(data)),
    ]:
        if name != "launch":
            value["person"]["name"]["fullName"] = ""
        wrong = compare.reference("medium", json.dumps(value).encode())
        if wrong == compare.reference("medium", data):
            raise ValueError("expected a different digest")
        run(program, path, "medium", 1, wrong)
        print("EXCLUDED", name, "medium", wrong, flush=True)


def main(tmp, args):
    os.environ.update(GOWORK="off", GOMAXPROCS="1", GOFLAGS="", GOEXPERIMENT="")
    for command in (["go", "version"], ["blood", "--version"]):
        print(sp.check_output(command, text=True).strip())
    print("GOMAXPROCS=1; startup and file I/O excluded; validation of single and accumulated digest")
    samples, old_easy = build(tmp, args.simdjson)
    inputs = {name.decode(): data for name, data in compare.fixtures().items()}
    inputs["array-int"] = next(compare.array_cases())[-1]
    for mode, count in COUNTS.items():
        path = tmp / (mode + ".json")
        data = inputs[mode]
        path.write_bytes(data)
        expected = compare.reference(mode, data)
        active = dict(samples)
        if mode == "medium":
            sanity(samples, old_easy, path, data)
            del active["launch"]
        if mode == "large":
            # The March 22 version fixed company but missed topics.topics.
            exe, _ = active.pop("day3")
            probe = sp.run([exe, path, mode, "1"], capture_output=True, text=True, timeout=10)
            if not probe.returncode or not probe.stderr.startswith("panic: Key path not found"):
                raise ValueError("unexpected result from the March 22 version")
            print("EXCLUDED day3 large: key path not found")
        if mode == "array-int":
            del active["easyjson"]  # no generated array decoder in the article
        names = list(active)
        rounds = 1 if args.quick else len(names)
        n = 10 if args.quick else count
        print(f"\n{mode} {len(data)} bytes; expected {expected}; {rounds} rounds x {n}", flush=True)
        times = {name: [] for name in names}
        for name in names:
            run(active[name], path, mode, max(1, n // 10), expected)
        for i in range(rounds):
            for name in names[i:] + names[:i]:
                times[name].append(run(active[name], path, mode, n, expected))
        print("runner median_ns/op then all samples in round order")
        for name, values in times.items():
            print(f"{name:10} {median(values):11.2f}", *(f"{t:.2f}" for t in values), flush=True)
        print("PR322 vs each runner: median paired time change, faster pairs")
        for name, values in times.items():
            if name != "PR322":
                ratios = [a / b for a, b in zip(times["PR322"], values)]
                print(f"vs {name:10} {median(ratios)-1:+.1%} {sum(r < 1 for r in ratios)}/{rounds}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--quick", action="store_true", help="smoke-test only")
    parser.add_argument("--simdjson", type=Path, help="path to simdjson 5.6.1 singleheader/")
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder), parser.parse_args())

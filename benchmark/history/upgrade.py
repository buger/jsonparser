"""Pair the anniversary Go toolchain with Go 1.27.5 on identical sources."""
import argparse
import os
from pathlib import Path
from statistics import median
import subprocess as sp
import tempfile

import replay
import run

VERSIONS = ("go1.26.3", "go1.27.5")
LABELS = ("launch", "v1.6.1", "v1.8.0", "PR322")
BACKENDS = ("nojsonv2", "default")
ROUNDS = 12


def build(tmp, simdjson):
    programs, controls = {}, {}
    data = run.compare.fixtures()[b"medium"]
    path = tmp / "medium.json"
    path.write_bytes(data)
    for index, version in enumerate(VERSIONS):
        os.environ["GOTOOLCHAIN"] = version
        actual = sp.check_output(["go", "version"], text=True).strip()
        if actual.split()[2] != version:
            raise ValueError(actual)
        print(actual, flush=True)
        dest = tmp / version
        dest.mkdir()
        samples, archived = run.build(dest, simdjson, labels=LABELS, go_only=index != 0)
        suite = dest / "PR322-source/benchmark"
        files = sp.check_output(["go", "list", "-f", "{{.GoFiles}}", "github.com/bytedance/sonic"],
                                cwd=suite, text=True)
        print("Omitting Sonic v1.15.2, files:", files.strip())
        del samples["sonic"]
        for key in ("Blood", "Pull", "OnDemand"):
            if key in samples:
                controls[key] = [samples.pop(key)]
        for key, value in samples.items():
            programs.setdefault(key, []).append(value)
        run.sanity(samples, archived, path, data)
    return {**programs, **controls}


def backends(tmp):
    # Isolate Go 1.27's encoding/json change without changing the Unmarshal API.
    os.environ["GOTOOLCHAIN"] = VERSIONS[1]
    suite = replay.archive(tmp, replay.ANNIVERSARY)
    programs = []
    for name in BACKENDS:
        os.environ["GOEXPERIMENT"] = "" if name == "default" else name
        dest = tmp / name
        dest.mkdir()
        print(sp.check_output(["go", "version"], text=True).strip(), name)
        files = sp.check_output(["go", "list", "-f", "{{.GoFiles}}", "encoding/json"],
                                cwd=suite, text=True)
        print(files.strip())
        if ("v2_decode.go" in files) != (name == "default"):
            raise ValueError("unexpected encoding/json backend")
        programs.append((run.peers(dest, suite, True), "encoding/"))
    return {"encoding": programs}


def report(label, times, versions=VERSIONS):
    for version, values in zip(versions if len(times) == 2 else ["control"], times):
        print(label, version, *(f"{v:.2f}" for v in [median(values)] + values))
    if len(times) == 2:
        ratios = [b / a for a, b in zip(*times)]
        print("change", label, f"{median(ratios)-1:+.1%}", f"{sum(r < 1 for r in ratios)}/{len(ratios)}")


def checked(tmp, programs, rounds, versions=VERSIONS):
    inputs = {k.decode(): v for k, v in run.compare.fixtures().items()}
    inputs["array-int"] = next(run.compare.array_cases())[-1]
    print(f"Median ns/op, then samples. Changes are paired, with faster pairs for {versions[1]}.")
    for mode, count in run.COUNTS.items():
        path = tmp / (mode + ".json")
        path.write_bytes(inputs[mode])
        expected = run.compare.reference(mode, inputs[mode])
        active = dict(programs)
        if mode == "medium":
            active.pop("launch", None)
        if mode == "array-int":
            active.pop("easyjson", None)
        names = list(active)
        times = {name: [[] for _ in active[name]] for name in names}
        print("\nchecked", mode, len(inputs[mode]), "bytes, expected", expected, flush=True)
        for i in range(-1, rounds):
            start = i % len(names)
            for name in names[start:] + names[:start]:
                # Keep toolchain pairs adjacent, reversing their order every round.
                order = range(len(active[name]))
                for k in (reversed(order) if i % 2 else order):
                    n = count // 5 if name == "encoding" else count
                    if i < 0 or rounds == 1:
                        n = 10
                    t = run.run(active[name][k], path, mode, n, expected)
                    if i >= 0:
                        times[name][k].append(t)
        for name in names:
            report(name, times[name], versions)


def original(tmp, rounds):
    print("\nPR322 original Go benchmarks. Some discard results. Median B/op and allocs/op.")
    times = {name: [[], []] for name in replay.SUBJECTS}
    memory = {}
    for i in range(-1, rounds):
        for k in ((1, 0) if i % 2 else (0, 1)):
            version = VERSIONS[k]
            os.environ["GOTOOLCHAIN"] = version
            suite = tmp / version / "PR322-source/benchmark"
            duration = "10ms" if i < 0 or rounds == 1 else "80ms"
            rows, cpu = replay.sample(suite, replay.SUBJECTS, duration)
            if i >= 0:
                for name, (ns, size, allocs) in rows.items():
                    times[name][k].append(ns)
                    memory.setdefault((name, version), []).append((size, allocs))
    print(cpu)
    for name in times:
        report(name, times[name])
        for version in VERSIONS:
            print("memory", name, version, *map(median, zip(*memory[name, version])))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--simdjson", type=Path, help="simdjson v5.6.1 singleheader/")
    parser.add_argument("--stdlib", action="store_true", help="isolate Go 1.27 JSON backends")
    parser.add_argument("--quick", action="store_true", help="smoke-test only")
    args = parser.parse_args()
    os.environ.update(GOWORK="off", GOFLAGS="", GOEXPERIMENT="", GOMAXPROCS="1")
    rounds = 1 if args.quick else ROUNDS
    if not args.stdlib:
        print(sp.check_output(["blood", "--version"], text=True).strip())
    print("GOMAXPROCS=1,", rounds, "rounds after warmup")
    with tempfile.TemporaryDirectory() as folder:
        tmp = Path(folder)
        if args.stdlib:
            checked(tmp, backends(tmp), rounds, BACKENDS)
        else:
            checked(tmp, build(tmp, args.simdjson), rounds)
            original(tmp, rounds)

"""Prepare pinned sources, then run the same programs under two Go toolchains."""
import argparse
from ctypes import c_int64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
from statistics import median
import subprocess as sp
import tarfile

HERE = Path(__file__).resolve().parent
GOTERM = "45c1d39fe6b92d222144a46a24b526a452082f0f"
GOTERM_SHA256 = "454402577c12dd8c71b54a5d182932866adc36c7d9ff22450832095006993d07"


def prepare(dest, archive):
    # Only this step requires the repository and its history.
    import run as history

    def source(rev, name):
        return sp.check_output(["git", "show", rev + ":" + name], cwd=HERE).decode()

    if hashlib.sha256(archive.read_bytes()).hexdigest() != GOTERM_SHA256:
        raise ValueError("expected the March 21 goterm archive")
    dest.mkdir()
    shutil.copyfile(__file__, dest / "toolchains.py")
    shutil.copyfile(HERE / "allocations.go.in", dest / "probe.go")
    deps = dest / "launch/src/github.com/buger/goterm"
    deps.mkdir(parents=True)
    with tarfile.open(archive) as src:
        for f in src:
            p = Path(f.name)
            if f.isfile() and p.parent == Path("goterm-" + GOTERM) and p.suffix == ".go":
                (deps / p.name).write_bytes(src.extractfile(f).read())

    # Go 1.6 predates modules, os.ReadFile and the any alias.
    main = (HERE / "main.go.in").read_text().replace('"os"', '"os"\n\t"io/ioutil"')
    main = main.replace("os.ReadFile", "ioutil.ReadFile")
    revs = {k: history.REVS[k] for k in ("launch", "v1.6.1", "PR322")}
    for name, rev in revs.items():
        src = dest / name / "src"
        parser = src / "github.com/buger/jsonparser"
        parser.mkdir(parents=True)
        for file in sp.check_output(["git", "ls-tree", "--name-only", rev],
                                    cwd=history.replay.ROOT, text=True).splitlines():
            if file.endswith((".go", ".s")) and not file.endswith("_test.go"):
                (parser / file).write_text(source(rev, file))
        driver = src / "driver"
        driver.mkdir()
        (driver / "main.go").write_text(main)
        for file in ("paths", "legacy" if name == "launch" else "modern"):
            shutil.copyfile(HERE / (file + ".go.in"), driver / (file + ".go"))

    # Typed standard-library control. The payloads have no generated methods.
    enc = dest / "launch/src/typed"
    enc.mkdir()
    (enc / "main.go").write_text(main)
    types = source(revs["v1.6.1"], "benchmark/benchmark.go")
    (enc / "types.go").write_text(types.replace("package benchmark", "package main", 1))
    peers = (HERE / "peers.go.in").read_text()
    decode = peers[peers.index("func decode("):peers.index("func generated(")]
    (enc / "query.go").write_text(
        'package main\nimport "encoding/json"\n'
        'func selectQuery(mode string) func([]byte) int64 { return decode(mode, json.Unmarshal) }\n'
        + decode.replace(", any)", ", interface{})")
    )

    # Keep the original functions and fixtures, omitting unrelated third-party tests.
    old = dest / "launch/src/oldbench"
    old.mkdir()
    (old / "benchmark.go").write_text(source(revs["launch"], "benchmark/benchmark.go"))
    test = 'package benchmark\nimport (\n "testing"\n "github.com/buger/jsonparser"\n)\n'
    for size in ("small", "medium", "large"):
        code = source(revs["launch"], "benchmark/benchmark_" + size + "_payload_test.go")
        if size == "small":
            test += re.search(r"(?m)^func nothing.*$", code)[0] + "\n"
        test += re.search(r"(?ms)^func BenchmarkJsonParser\w+\(.*?^}", code)[0] + "\n"
    (old / "parser_test.go").write_text(test)

    expected = {}
    for size in ("small", "large"):
        data = history.compare.fixtures()[size.encode()]
        if data not in (old / "benchmark.go").read_bytes():
            raise ValueError("launch input differs")
        (dest / (size + ".json")).write_bytes(data)
        expected[size] = history.compare.reference(size, data)
    (dest / "inputs.json").write_text(json.dumps(dict(revs=revs, expected=expected)))


def run(modern, legacy, quick):
    os.environ.update(GO111MODULE="off", CGO_ENABLED="0", GOWORK="off", GOMAXPROCS="1",
                      GOTOOLCHAIN="local", GOFLAGS="", GOAMD64="v1", GOEXPERIMENT="")
    spec = json.loads((HERE / "inputs.json").read_text())
    print(spec, "goterm", GOTERM, "GOMAXPROCS=1")
    if hasattr(os, "sched_getaffinity"):
        print("CPU affinity", sorted(os.sched_getaffinity(0)))
        cpuinfo = Path("/proc/cpuinfo")
        if cpuinfo.exists():
            print(next((s for s in cpuinfo.read_text().splitlines() if s.startswith("model name")), ""))
    programs, tests = {}, {}
    roots = [("old", legacy), ("new", modern)] if legacy else [("new", modern)]
    for tag, root in roots:
        go = root.resolve() / "bin/go"
        os.environ.update(GOROOT=str(go.parent.parent))
        version = sp.check_output([go, "version"], text=True).strip()
        print(tag, version, flush=True)
        if version.split()[2] != ("go1.6" if tag == "old" else "go1.26.3"):
            raise ValueError("unexpected toolchain")
        names = ["launch"] if tag == "old" else list(spec["revs"])
        for name in names:
            os.environ.update(GOPATH=str(HERE / name))
            exe = programs[name + "-" + tag] = HERE / (name + "-" + tag)
            sp.run([go, "build", "-o", exe, "driver"], check=True)
            if name == "launch":
                enc = programs["encoding-" + tag] = HERE / ("encoding-" + tag)
                sp.run([go, "build", "-o", enc, "typed"], check=True)
                tests[tag] = HERE / ("bench-" + tag)
                sp.run([go, "test", "-c", "-o", tests[tag], "oldbench"], check=True)

    for size, count in [("small", 140000), ("large", 1400)]:
        expected = spec["expected"][size]
        print("\nchecked", size, "times in ns/op, median then paired samples", flush=True)
        names = list(programs)
        times = {key: [] for key in names}
        for i in range(-1, 1 if quick else 12):
            for key in names[i:] + names[:i]:
                n = 10 if quick or i < 0 else count // (5 if key.startswith("encoding") else 1)
                out = sp.check_output([programs[key], HERE / (size + ".json"), size, str(n)],
                                      timeout=60, text=True)
                elapsed, one, total = map(int, out.split())
                if elapsed <= 0 or (one, total) != (expected, c_int64(n * expected).value):
                    raise ValueError((size, key, out))
                if i >= 0:
                    times[key].append(elapsed / n)
        for key, samples in times.items():
            print(key, *(f"{v:.2f}" for v in [median(samples)] + samples), flush=True)

    print("\n2016 go test, unchecked (medium returns the wrong company)")
    for i in range(-1, 1 if quick else 8):
        for key in (reversed(tests) if i % 2 else tests):
            target = "1ms" if quick or i < 0 else "100ms"
            out = sp.check_output([tests[key], "-test.bench=.", "-test.benchmem",
                                   "-test.benchtime=" + target], text=True, timeout=60)
            lines = [line for line in out.splitlines() if line.startswith("Benchmark")]
            if len(lines) != 3:
                raise ValueError(out)
            if i >= 0:
                for line in lines:
                    print(i + 1, key, " ".join(line.split()), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    prep = commands.add_parser("prepare")
    prep.add_argument("dest", type=Path)
    prep.add_argument("goterm", type=Path)
    bench = commands.add_parser("run")
    bench.add_argument("modern", type=Path)
    bench.add_argument("--legacy", type=Path)
    bench.add_argument("--quick", action="store_true")
    args = parser.parse_args()
    if args.command == "prepare":
        prepare(args.dest, args.goterm)
    else:
        run(args.modern, args.legacy, args.quick)

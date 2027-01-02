"""Repeat the three checked lookups with byte and prebuilt string inputs."""
import os
from pathlib import Path
import shutil
from statistics import median
import subprocess as sp
import tempfile

import run

HERE = Path(__file__).resolve().parent
ROUNDS = 12
SIZES = ("small", "medium", "large")


def text_program(tmp, suite):
    src = tmp / "text-src"
    src.mkdir()
    shutil.copyfile(suite / "go.sum", src / "go.sum")
    (src / "go.mod").write_text(
        "module example.org/text\n\ngo 1.26.3\n\nrequire (\n"
        "    github.com/tidwall/gjson v1.19.0\n    github.com/bytedance/sonic v1.16.0\n)\n")
    # Reuse the timed byte loop, preparing the doubled string outside the timer.
    main = (HERE / "main.go.in").read_text().replace(
        "both := append(data, data...)", "both := string(append(data, data...))"
    ).replace("first := query(data)", "first := query(both[:size])")
    (src / "main.go").write_text(main)
    peers = (HERE / "peers.go.in").read_text()
    search = peers[peers.index("func search("):peers.index("\n// Use the article")]
    search = search.replace("func([]byte)", "func(string)").replace("func(d []byte)", "func(d string)")
    search = search.replace("gjson.GetBytes(", "gjson.Get(").replace("gjson.ParseBytes(", "gjson.Parse(")
    (src / "text.go").write_text((HERE / "text.go.in").read_text() + search)
    exe = tmp / "text"
    sp.run(["go", "build", "-mod=mod", "-o", exe, "."], cwd=src, check=True)
    return exe, src


def build(tmp):
    root = run.checkout(tmp, "candidate", run.REVS["PR322"])
    suite = run.checkout(tmp, "article", run.REVS["v1.6.1"]) / "benchmark"
    go = root / "historycmd"
    go.mkdir()
    run.go_program(go, tmp / "PR322", "paths", "modern")
    peer = run.peers(tmp, suite, False)
    text, src = text_program(tmp, suite)
    return {
        "PR322": (tmp / "PR322", "", go),
        "GJSON-bytes": (peer, "gjson/", tmp / "as-published-src"),
        "GJSON-string": (text, "gjson/", src),
        "Sonic-search": (text, "sonic/", src),
    }


# Measure memory separately using the same compiled queries, without digest timing.
PROBE = """package main
import ("os"; "testing")
var sink int64
func BenchmarkQuery(b *testing.B) {
    raw, err := os.ReadFile(os.Getenv("FIXTURE"))
    check(err)
    data := INPUT
    query := selectQuery(os.Getenv("QUERY"))
    sink = query(data)
    b.ResetTimer()
    for i := 0; i < b.N; i++ { sink = query(data) }
}
"""


def memory(programs, tmp):
    for name, (_, prefix, src) in programs.items():
        arg = "raw" if src.name != "text-src" else "string(raw)"
        (src / "memory_test.go").write_text(PROBE.replace("INPUT", arg))
        exe = tmp / (name + ".test")
        sp.run(["go", "test", "-c", "-o", exe, "."], cwd=src, check=True)
        for mode in SIZES:
            env = dict(os.environ, FIXTURE=str(tmp / mode), QUERY=prefix + mode)
            out = sp.check_output([exe, "-test.run=^$", "-test.bench=BenchmarkQuery",
                                   "-test.benchmem", "-test.benchtime=200x"], env=env, text=True)
            row = next(s.split() for s in out.splitlines() if s.startswith("BenchmarkQuery"))
            print(name, mode, *row[-4:])


def main(tmp):
    os.environ.update(GOMAXPROCS="1", GOWORK="off", GOFLAGS="", GOEXPERIMENT="")
    programs = build(tmp)
    print(sp.check_output(["go", "version"], text=True).strip())
    print("PR322", run.REVS["PR322"], "GJSON v1.19.0, Sonic v1.16.0 ast.NewSearcher defaults")
    print("String conversion excluded. Fresh search per document. GOMAXPROCS=1, 12 rotated rounds.")
    for mode in SIZES:
        data = run.compare.fixtures()[mode.encode()]
        path = tmp / mode
        path.write_bytes(data)
        expected = run.compare.reference(mode, data)
        n = run.COUNTS[mode]
        names = list(programs)
        samples = {name: [] for name in names}
        for exe, prefix, _ in programs.values():
            run.run((exe, prefix), path, mode, n // 10, expected)
        print(f"\n{mode}, {len(data)} bytes, {n} per round, checked digest {expected}", flush=True)
        for i in range(ROUNDS):
            k = i % len(names)
            for name in names[k:] + names[:k]:
                samples[name].append(run.run(programs[name][:2], path, mode, n, expected))
        print("runner median_ns/op then all samples in round order")
        for name, values in samples.items():
            print(f"{name:13} {median(values):10.2f}", *(f"{v:.2f}" for v in values))
        for a, b in [("GJSON-string", "GJSON-bytes"), *(("PR322", x) for x in names[1:])]:
            ratios = [x/y for x, y in zip(samples[a], samples[b])]
            print(f"{a} vs {b} median paired change {median(ratios)-1:+.1%}, faster {sum(r < 1 for r in ratios)}/{ROUNDS}")
    print("\nSeparate allocation probe, 200 repetitions per query")
    memory(programs, tmp)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder))

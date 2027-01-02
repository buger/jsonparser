"""Rerun the Go benchmarks from the July 2026 jsonparser anniversary post.

Use a checkout with both commits. Run python3 -B benchmark/history/replay.py
and redirect stdout to a file to retain the sample log.
"""
import os
from pathlib import Path
import shutil
from statistics import median
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
ANNIVERSARY = "5663ba4b4f9836695ac8a47d213dd3052583abf9"
CURRENT = "4e0026d6818b0cdbe6f0706aeba6257fd1f3eb0e"
ROUNDS = 9
SIZES = ("Small", "Medium", "Large")
SUBJECTS = tuple("JsonParser" + s for s in SIZES) + (
    "JsonParserEachKeyManualSmall", "JsonParserEachKeyManualMedium",
    "JsonParserObjectEachStructSmall",
)
OTHERS = tuple(lib + s for lib in ("Gjson", "Sonic", "EasyJson", "EncodingJsonStruct")
               for s in SIZES)


def archive(tmp, rev):
    path = tmp / (rev + ".tar")
    subprocess.run(["git", "archive", "-o", path, rev], cwd=ROOT, check=True)
    shutil.unpack_archive(path, tmp / rev)
    return tmp / rev / "benchmark"


def sample(folder, names, duration):
    selector = "^Benchmark(" + "|".join(names) + ")$"
    out = subprocess.check_output([
        "go", "test", "-count=1", "-cpu=1", "-run=^$", "-benchmem",
        "-benchtime=" + duration, "-bench=" + selector, ".",
    ], cwd=folder, text=True)
    results = {}
    for line in out.splitlines():
        if not line.startswith("Benchmark"):
            continue
        fields = line.split()
        name = fields[0].split("-")[0][len("Benchmark"):]
        if fields[3::2] != ["ns/op", "B/op", "allocs/op"] or name in results:
            raise ValueError(line)
        results[name] = (float(fields[2]), int(fields[4]), int(fields[6]))
    if set(results) != set(names):
        raise ValueError(out)
    return results, next((s for s in out.splitlines() if s.startswith("cpu: ")), "")


def main(tmp):
    os.environ.update(GOWORK="off", GOMAXPROCS="1", GOFLAGS="", GOEXPERIMENT="")
    old, new = archive(tmp, ANNIVERSARY), archive(tmp, CURRENT)
    runs = [("v1.6.1", old, SUBJECTS), ("PR322", new, SUBJECTS), ("others", old, OTHERS)]
    samples = {(label, name): [] for label, _, names in runs for name in names}
    print("Unmodified historical Go benchmarks. Results are discarded by many methods.")
    print("INVALID EasyJsonMedium skips fullName because the generated decoder expects full_name.")
    print("v1.6.1 and others", ANNIVERSARY)
    print("PR322", CURRENT)
    print(subprocess.check_output(["go", "version"], cwd=old, text=True).strip())
    print("GOMAXPROCS=1, go test -count=1 -cpu=1 -run=^$ -benchmem -benchtime=80ms")
    print("One discarded 20 ms warmup per suite, then nine paired rounds alternating revisions.")
    print("Other parsers run on the anniversary suite after each pair. Each go test starts a new process.")
    for _, path, names in runs:
        _, cpu = sample(path, names, "20ms")
    print(cpu, flush=True)
    for i in range(ROUNDS):
        pair = runs[:2] if i % 2 == 0 else runs[1::-1]
        for label, path, names in pair + runs[2:]:
            values, _ = sample(path, names, "80ms")
            for name, row in values.items():
                samples[label, name].append(row)
    print("\nSuite Benchmark Median_ns/op Median_B/op Median_allocs/op   ns/op in round order")
    for (label, name), rows in samples.items():
        ns, size, allocs = zip(*rows)
        print(label, name, median(ns), median(size), median(allocs), " ", *ns)
    print("\nPR322 relative to v1.6.1, median paired time change and faster pairs")
    for name in SUBJECTS:
        ratios = [b[0] / a[0] for a, b in zip(samples["v1.6.1", name], samples["PR322", name])]
        print(name, f"{median(ratios)-1:+.1%}", f"{sum(r < 1 for r in ratios)}/{ROUNDS}")
    print("\nAll measured samples")
    print("Round Suite Benchmark ns/op B/op allocs/op")
    for i in range(ROUNDS):
        for (label, name), rows in samples.items():
            print(i+1, label, name, *rows[i])


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder))

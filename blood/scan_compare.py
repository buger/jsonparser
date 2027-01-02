"""Reproduce the Go scanner comparison and the independent code layout control."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

import compare

BASE = "5ad76c6f4655c76c36f22a9a39cda248db54104d"


def build(root, exe, driver, *flags):
    subprocess.run(["go", "build", "-trimpath", *flags, "-o", exe, driver], cwd=root, check=True)
    return exe


def layouts(tmp, old, driver):
    # Only move code in the benchmark. Call the extra function once at
    # startup so it survives linking but never runs inside a timed loop.
    source = driver.read_text()
    runners = [build(old, tmp / "xold", driver)]
    for n in (0, 2, 4, 7, 9, 11):
        pad = ("//go:noinline\nfunc vary(x uint64) uint64 {\n"
               + "x ^= x >> 21; x *= 0x517cc1b727220a95\n" * n + "return x}\n")
        text = source.replace("func once(", pad + "func once(")
        moved = tmp / "p.go"
        startup = 'func main() { if vary(uint64(len(os.Args)))==17 { panic("layout") }'
        moved.write_text(text.replace("func main() {", startup))
        runners.append(build(old, tmp / f"pad{n}", moved))
    for exe in runners:
        symbols = subprocess.check_output(["go", "tool", "nm", "-size", exe], text=True)
        print(exe.name, *(line.strip() for line in symbols.splitlines()
                          if line.endswith((".objectEachConfig", "main.once.func1"))))

    # Separate reachability control. Abort on any call, even below 512 B.
    compare.substitute(old / "parser.go", "selected bool) int {",
                       'selected bool) int { panic("entered scanBlock")')
    guard = build(old, tmp / "guarded", driver)
    cases = [(label, mode, count // 6, data) for label, mode, count, data in compare.workloads()
             if mode in ("small", "object", "each")]
    for _, mode, _, data in cases:
        sample = tmp / "probe.json"
        sample.write_bytes(data)
        subprocess.run([guard, sample, mode, "1"], check=True)
    compare.compare(tmp, runners, [c for c in cases if c[1] == "object"], go_runners=set(runners))


def main(tmp, layout):
    root = compare.HERE.parent
    archive = tmp / "old.tar"
    subprocess.run(["git", "archive", "-o", archive, BASE], cwd=root, check=True)
    old = tmp / "base"
    shutil.unpack_archive(archive, old)
    # Keep the historical main and callback layout for both revisions.
    driver = tmp / "bench.go"
    shutil.copyfile(old / "blood/baseline.go.in", driver)
    if layout:
        layouts(tmp, old, driver)
        return
    runners = [build(old, tmp / "xportable", driver, "-tags", "purego"),
               build(old, tmp / "xold", driver),
               build(root, tmp / "pureafter", driver, "-tags", "purego"),
               build(root, tmp / "after", driver)]
    cases = list(compare.workloads())
    cases.extend(c for c in compare.extended_cases() if c[0] not in compare.COUNTS)
    small = json.loads(compare.fixtures()[b"small"])
    cases.append(("minified", "object", 400000, json.dumps(small, separators=(",", ":")).encode()))
    compare.compare(tmp, runners, [(l, m, n // 4, d) for l, m, n, d in cases], go_runners=set(runners))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--layout", action="store_true", help="vary code placement with the old parser fixed")
    with tempfile.TemporaryDirectory() as directory:
        main(Path(directory), parser.parse_args().layout)

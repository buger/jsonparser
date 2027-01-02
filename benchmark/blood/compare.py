"""Build native runners, verify results, then rotate timing order."""
import argparse
import ctypes
import json
from pathlib import Path
import re
import shutil
from statistics import median
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
BLOOD = ROOT / "blood"
ROUNDS = 12
COUNTS = {
    "small": 400000, "each": 400000, "object": 400000,
    "medium": 50000, "large": 8000, "document": 12000,
}
FIXTURE = {"document": b"large", "each": b"small", "object": b"small"}


def signed(n):
    return ctypes.c_int64(n).value


def reference(mode, data):
    doc = json.loads(data)
    if mode == "integer":
        return doc
    if mode == "array-count":
        return len(doc)
    if mode == "array-index":
        return doc[5599]
    if mode == "array-raw":
        return sum(len(str(value)) for value in doc)
    if mode == "array-int":
        return sum(doc)
    if mode in ("set", "append", "delete"):
        if mode == "set":
            doc["user"]["id"] = 1234
        elif mode == "append":
            doc["items"].append(1234)
        else:
            del doc["user"]["id"]
        h = 0
        for b in json.dumps(doc, separators=(",", ":")).encode():
            h = signed(h * 31 + b)
        return signed(h * 31 + 256)
    if mode == "document":
        return len(data.strip()) * 31 + len(data.rstrip())
    if mode in ("each", "object", "multi"):
        values = [v for k, v in doc.items() if k in ("uuid", "tz", "ua", "st")]
    elif mode == "small":
        values = [doc[k] for k in ("uuid", "tz", "ua", "st")]
    elif mode == "medium":
        p = doc["person"]
        values = [p["name"]["fullName"], p["github"]["followers"], doc["company"]]
        values.extend(a["url"] for a in p["gravatar"]["avatars"])
    else:
        values = [u["username"] for u in doc["users"]]
        for t in doc["topics"]["topics"]:
            values.extend([t["id"], t["slug"]])
    h = 0
    for value in values:
        if type(value) is int:
            h = signed(h * 31 + value)
        else:
            # The benchmark strings have no JSON escapes. Get preserves escapes.
            for byte in (b"null" if value is None else value.encode()):
                h = signed(h * 31 + byte)
            h = signed(h * 31 + 256)
    return h


def substitute(path, old, new):
    source = path.read_text()
    if old not in source:
        raise ValueError(f"Missing backend selector {old!r} in {path}")
    path.write_text(source.replace(old, new))


def build(tmp, variants=("pull", "scalar", "swar", "simd", "hybrid"),
          *, source=BLOOD, drivers=HERE, stdout=None):
    go = tmp / "go-base"
    shutil.copyfile(drivers / "baseline.go.in", tmp / "baseline.go")
    for cmd in (["go", "version"], ["blood", "--version"],
                ["go", "build", "-o", go, tmp / "baseline.go"]):
        subprocess.run(cmd, cwd=source, check=True, stdout=stdout)
    runners = [go]
    for name in variants:
        # Compile independent programs. No backend dispatch in the timed loop.
        src = tmp / (name + "-src")
        src.mkdir()
        for file in source.glob("*.blood"):
            shutil.copy(file, src)
        shutil.copytree(source / "custom", src / "custom")
        # Only the disposable runner gets host capabilities.
        (src / "package.blood").write_text(
            'Package { name: "jsonparser", src: ".", caps: [.Fs, .Env, .Stdio], '
            'entry: "jsonparser.main" }\n')
        main = (drivers / "main.blood.in").read_text()
        if name == "pull":
            # Include the differential oracle only in the baseline executable.
            (src / "pull_tests.blood").rename(src / "pull.blood")
            main = re.sub(r"\b(get|get_int|elements|fields)\(", r"pull_\1(", main)
            main = main.replace("return array_total(", "return pull_array_total(")
            main = main.replace("get_array_len(data, [])?", "pull_count(data)?")
        else:
            scanner = src / "custom/strings.blood"
            variant = "swar" if name == "unhinted" else name
            substitute(src / "custom/config.blood", ".Swar", f".{variant.capitalize()}")
            if name == "unhinted":
                substitute(scanner, "@inline(always)\npriv fn quoted", "@inline\npriv fn quoted")
                substitute(scanner, "@cold\npriv fn escape_end", "priv fn escape_end")
        (src / "main.blood").write_text(main)
        exe = tmp / name
        subprocess.run(["blood", "test", "--release"], cwd=src, check=True, stdout=stdout)
        subprocess.run(["blood", "build", "--release", "--opt", "3",
                        "--lto", "full", "-o", exe], cwd=src, check=True, stdout=stdout)
        runners.append(exe)
    return runners


def fixtures():
    source = (HERE.parent / "benchmark.go").read_bytes()
    return dict(re.findall(rb"var (\w+)Fixture .*?`([^`]+)`", source))


def workloads():
    data = fixtures()
    for mode, count in COUNTS.items():
        yield mode, mode, count, data[FIXTURE.get(mode, mode.encode())]


def extended_cases():
    for label, mode, count, data in workloads():
        if mode != "each":
            yield label, mode, count, data
    for name, value in (
        ("pretty", json.loads(fixtures()[b"large"])),
        ("unicode", ["日本語漢字🎶Привет мир" * 8] * 100),
        ("numbers", list(range(5600))),
        ("decimals", [1.2345678901234567e-110] * 1000),
        ("long", ["a" * 240] * 110),
        ("escaped", ['ab"c\\d\\n[}]'] * 1850),
    ):
        data = json.dumps(value, ensure_ascii=False, indent=2 if name == "pretty" else None,
                          separators=(",", ":")).encode()
        yield name, "document", 2500, data
    yield "deep", "document", 100000, b"[" * 120 + b"0" + b"]" * 120


def array_cases():
    # Hold the input fixed and change only the amount of work requested.
    _, _, count, data = next(case for case in extended_cases() if case[0] == "numbers")
    yield "array-span", "document", count, data
    yield "array-raw", "array-raw", 1000, data
    yield "array-int", "array-int", 1000, data


def compare(tmp, runners, cases=None, *, go_runners=None):
    if go_runners is None:
        go_runners = {runners[0]}
    for label, mode, count, data in workloads() if cases is None else cases:
        file = tmp / (mode + ".json")
        file.write_bytes(data)
        expected = reference(mode, data)
        samples = {exe: [] for exe in runners}
        for i in range(ROUNDS + 1):
            n = count if i else count // 10
            offset = i % len(runners)
            for exe in runners[offset:] + runners[:offset]:
                # Both Go APIs target the same single-pass Blood workload.
                task = "each" if mode == "object" and exe not in go_runners else mode
                out = subprocess.check_output([exe, file, task, str(n)])
                ns, single, total = map(int, out.split())
                if (single, total) != (expected, signed(expected * n)):
                    raise ValueError(f"{label} {exe.name} disagrees with reference: {out}")
                if i:
                    samples[exe].append(ns / n)
        print(f"{label} ({len(data)} bytes), {count} iterations/sample", flush=True)
        go_ns = median(samples[runners[0]])
        for exe, times in samples.items():
            ns = median(times)
            print(f"{exe.name:8} {ns:9.1f} ns {ns/go_ns:.3f}x Go time  ",
                  " ".join(f"{t:.1f}" for t in times), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--readme", action="store_true",
                        help="compare Go, std.json.Pull and Blood jsonparser")
    parser.add_argument("--extended", action="store_true",
                        help="time strict reads on additional document shapes with and without PGO")
    parser.add_argument("--arrays", action="store_true",
                        help="compare root span, raw element lengths and integer sum for the same array")
    options = parser.parse_args()
    with tempfile.TemporaryDirectory() as directory:
        tmp = Path(directory)
        if options.arrays:
            compare(tmp, build(tmp, ("pull", "swar")), array_cases())
        elif options.extended:
            from native import optimize
            runners = build(tmp, ("pull", "swar"))
            runners.append(optimize(tmp / "swar-src", tmp))
            compare(tmp, runners, extended_cases())
        elif options.readme:
            # The specialized EachKey comparison is a separate experiment.
            cases = (case for case in workloads() if case[1] != "each")
            compare(tmp, build(tmp, ("pull", "swar")), cases)
        else:
            compare(tmp, build(tmp))

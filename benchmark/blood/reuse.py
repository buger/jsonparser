"""Compare edits and streaming against the Blood package before Go PRs 319 and 323."""
import argparse
import json
from pathlib import Path
import shutil
from statistics import median
import subprocess
import tempfile

from compare import BLOOD, HERE, ROUNDS, signed
from simd_compare import checkout

BASE = "d0dfa39d25ff5846d8ac50af4abb8f3e69a92bfd"
PRE_REUSE = "905ac6230347f4d3babec010610092afdb43f722"


def build(tmp, label, source, driver="reuse.blood.in"):
    src = tmp / (label + "-src")
    src.mkdir()
    for file in source.glob("*.blood"):
        shutil.copy(file, src)
    shutil.copytree(source / "custom", src / "custom")
    (src / "package.blood").write_text(
        'Package { name: "jsonparser", src: ".", caps: [.Fs, .Env, .Stdio], '
        'entry: "jsonparser.main" }\n')
    main = (HERE / "main.blood.in").read_text()
    start = main.index("@overflow(wrap)\npriv fn once(")
    end = main.index("@overflow(wrap)\npriv fn run(")
    (src / "main.blood").write_text(
        main[:start] + (HERE / driver).read_text() + main[end:])
    exe = tmp / label
    subprocess.run(["blood", "build", "--release", "--opt", "3", "--lto", "full",
                    "-o", exe], cwd=src, check=True)
    return exe


def digest(data, seed=0):
    for byte in data:
        seed = signed(seed * 31 + byte)
    return signed(seed * 31 + 256)


def cases():
    for mode, expected in {
        "existing": b'{"id":1}',
        "create": b'{"id":0,"missing":{"child":1}}',
        "text": b'{"id":"a plain text"}',
        "quoted": b'{"id":"a\\nb"}',
        "singleton": b'{"id":0,"missing":{"child":[1]}}',
        "config": b"{'id':1}",
    }.items():
        raw = b"{'id':0}" if mode == "config" else b'{"id":0}'
        yield mode, mode, raw, 150000, digest(expected)
    for name, item in [("update", b'{"id":0}'), ("insert", b'{}'), ("missing", b'{"other":3}')]:
        raw = b'{"items":[' + b','.join([item] * 256) + b']}'
        data = json.loads(raw)
        for element in data["items"]:
            element["id"] = 1
        yield name, "edit", raw, 900, digest(json.dumps(data, separators=(",", ":")).encode())
    keys = "".join(f'"reader_key_{i}":0,' for i in range(256))
    raw = b'{' + keys.encode() + b'"target":7}'
    for mode in ["stream", "split"]:
        yield mode, mode, raw, 1000, digest(b"7", len(raw) - 1)
    raw = b'{"s":"' + b'x' * (1 << 20) + b'","target":7}'
    yield "skipped", "stream", raw, 60, digest(b"7", len(raw) - 1)


def lenient_cases():
    # Get the last field so the parser must cross the whole prefix.
    target = b'"target":"hello"}'

    def lookups(name, value):
        prefix = b'{"s":"' + value
        for suffix, filler, count in [("", 0, 100000), ("-long", 24000, 500)]:
            yield name + suffix, prefix + b'x' * filler + b'",' + target, count
        yield name + "-dense", b'{' + (b'"s":"' + value + b'",') * 256 + target, 900

    def docs():
        for name, value in [("plain", b"a"), ("apostrophe", b"don't"),
                            ("escaped", b"a\\nb"), ("unknown", b"a\\qb")]:
            yield from lookups(name, value)
        yield "single", b"{'s':'A'," + target, 100000
        yield "single-long", b"{'s':'A" + b'x' * 24000 + b"'," + target, 500
        yield "single-dense", b"{" + b"'s':'abc'," * 256 + target, 900
        yield "sparse", b'{"s":"' + b'x' * 24000 + b'","x":"\\q",' + target, 500
        yield "many-escapes", b'{"s":"' + b'\\u0061\\n' * 1024 + b'",' + target, 500

    for name, raw, count in docs():
        yield name, "get", raw, count, digest(b'"hello"', len(raw) - 1)
        if name in ("single-dense", "apostrophe-dense"):
            prefix = raw[:-len(target)]
            yield name + "-text", "text", raw, count, digest(b"hello")
            yield name + "-set", "set", raw, count, digest(prefix + b'"target":2}')
            yield name + "-del", "del", raw, count, digest(prefix[:-1] + b'}')
            stride = (len(prefix) - 1) // 256
            ends = sum(i * stride for i in range(1, 257)) + len(raw) - 1
            yield name + "-fields", "fields", raw, count, ends


def main(tmp, lenient=False):
    previous = checkout(tmp, "before", PRE_REUSE if lenient else BASE) / "blood"
    driver = "lenient.blood.in" if lenient else "reuse.blood.in"
    runners = [build(tmp, "prev", previous, driver), build(tmp, "helper", BLOOD, driver)]
    for name, mode, raw, count, expected in (lenient_cases() if lenient else cases()):
        path = tmp / (name + ".json")
        path.write_bytes(raw)
        samples = {exe.name: [] for exe in runners}
        for i in range(ROUNDS + 1):
            reps = count if i else count // 10
            for exe in runners[::-1] if i % 2 else runners:
                out = subprocess.check_output([exe, path, mode, str(reps)])
                elapsed, single, total = map(int, out.split())
                if (single, total) != (expected, signed(expected * reps)):
                    raise ValueError((exe, name, single, total, expected))
                if i:
                    samples[exe.name].append(elapsed / reps)
        print(name, [(k, round(median(v)), list(map(round, v)))
                     for k, v in samples.items()], flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lenient", action="store_true",
                        help="compare configured reads and writes against 905ac62")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder), args.lenient)

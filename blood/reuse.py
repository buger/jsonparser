"""Compare edits and streaming against the Blood package before Go PRs 319 and 323."""
import json
from pathlib import Path
import shutil
from statistics import median
import subprocess
import tempfile

from compare import HERE, ROUNDS, signed
from simd_compare import checkout

BASE = "d0dfa39d25ff5846d8ac50af4abb8f3e69a92bfd"


def build(tmp, label, source):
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
        main[:start] + (HERE / "reuse.blood.in").read_text() + main[end:])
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


def main(tmp):
    previous = checkout(tmp, "before", BASE) / "blood"
    runners = [build(tmp, "prev", previous), build(tmp, "helper", HERE)]
    for name, mode, raw, count, expected in cases():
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
    with tempfile.TemporaryDirectory() as folder:
        main(Path(folder))

"""Seeded differential testing of independent native Go and Blood consumers."""
import argparse
from collections import Counter
from dataclasses import asdict, dataclass, replace
import json
from itertools import islice
from pathlib import Path
import random
import shutil
import struct
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
OPS = "get string int set append delete stream parse_path set_wildcard array_len object_len lenient_string wildcard each_key float".split()
SIZE = struct.Struct("<I")


def field(b):
    return SIZE.pack(len(b)) + b


@dataclass
class Case:
    data: str  # hexadecimal to preserve arbitrary bytes through JSON replay
    path: list
    value: str
    expr: str
    width: int

    def pack(self):
        return (field(bytes.fromhex(self.data)) + field(self.value.encode()) + field(self.expr.encode())
                + bytes([self.width, len(self.path)]) + b"".join(field(p.encode()) for p in self.path))


def build(tmp):
    src = tmp / "src"
    src.mkdir()
    for f in HERE.parent.rglob("*.blood"):
        if f.name.endswith("_tests.blood") or f.name == "package.blood" or "verification" in f.parts:
            continue
        dest = src / f.relative_to(HERE.parent)
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(f, dest)
    shutil.copyfile(HERE / "runner.blood.in", src / "main.blood")
    (src / "package.blood").write_text(
        'Package { name: "jsonparser", src: ".", caps: [.Fs, .Env, .Stdio], entry: "differential.main" }\n')
    shutil.copyfile(HERE / "oracle.go.in", tmp / "oracle.go")
    subprocess.run(["go", "build", "-o", tmp / "go", tmp / "oracle.go"], cwd=HERE, check=True)
    subprocess.run(["blood", "build", "--release", "-o", tmp / "blood"], cwd=src, check=True)


def run(tmp, cases):
    filename = tmp / "input"
    filename.write_bytes(b"".join(c.pack() for c in cases))
    answers = []
    for exe in ("go", "blood"):
        data = subprocess.check_output([tmp / exe, filename], timeout=30)
        pos = 0
        fields = []
        for _ in range(len(cases) * len(OPS)):
            size, = SIZE.unpack_from(data, pos)
            pos += SIZE.size
            fields.append(data[pos:pos + size])
            pos += size
        if pos != len(data):
            raise ValueError(f"{exe} response length mismatch")
        answers.append(fields)
    return zip(*answers)


def encode(x, rng):
    return json.dumps(x, ensure_ascii=rng.choice([True, False]),
                      separators=rng.choice([(",", ":"), (", ", ": "), (",\n", " : ")]))


def generate(rng, corrupt):
    pick = rng.choice
    keys = ["a", "", "b", "a.b", "é", "a", "[0]", "x", "😀", 'q"', "k\\y", "t\n"]
    atoms = [None, True, False, 0, -1, 1.25, 2**63, -(2**63), 2**64, "", "x\t😀", "\\", "é"]

    def node(depth):
        if depth == 0 or rng.randrange(4) == 0:
            return pick(atoms)
        if rng.randrange(2):
            return [node(depth-1) for _ in range(rng.randrange(4))]
        return {pick(keys): node(depth-1) for _ in range(rng.randrange(4))}

    root = node(rng.randrange(1, 6))
    path = []
    obj = root
    while obj and isinstance(obj, (dict, list)) and rng.randrange(6):
        if isinstance(obj, list):
            i = rng.randrange(len(obj))
            path.append(f"[{i}]")
        else:
            i = pick(list(obj))
            path.append(i)
        obj = obj[i]
    text = encode(root, rng)
    mode = rng.randrange(15)
    if mode == 0:
        text = '{"a":{},"a":' + text + '}'
        path.insert(0, "a")
    elif mode == 1:
        text = '[' + text + ',{},' + encode(node(2), rng) + ']'
        path.insert(0, "[*]")
    elif mode == 2:
        text = pick(["-0", "1e-300", "1e999", "9223372036854775808", r'"\ud800"', r'"\u0061"'])
        path = []
    elif mode == 3:
        text = '{"a":' + text + ',"a":' + encode(node(3), rng) + '}'
        path.insert(0, "a")
    elif mode == 4:
        text = '[' + ','.join([text, text, '[]']) + ']'
        path.insert(0, pick(["[0]", "[01]", "[*]"]))
    elif mode == 5:
        text = "0." + str(rng.randrange(10**22)) + "e" + str(rng.randrange(-333, 333))
        path = []
    elif mode == 6:
        text = '{"a":[[' + text + '],[],[1,{}]]}'
        path = ["a", "[*]", "[*]"] + path
    elif mode == 7:
        depth = pick([4, 5, 63, 64, 65, 72])
        text = "[" * depth + text + "]" * depth
        path = ["[0]"] * depth + path
    elif mode == 8:
        text = '{  "a" : 1  , "x" : ' + text + '  ,  "a" : 3  }'
        path = [pick(["a", "x", "missing"])]
    elif mode == 9:
        text = '{"a":[1,2],"a":[3],"b":0}'
        path = ["a", pick(["[0]", "[1]", "[2]", "[*]", "[01]"])]
    if rng.randrange(3) == 0:
        path.append(pick(keys + ["[1]", "[9]", "[*]", "[01]", "[18446744073709551616]"]))
    expr = "$" + "".join(p if p.startswith("[") else "." + json.dumps(p) for p in path)
    doc = (pick(["", " ", "\n\t"]) + text + pick(["", "\r\n"])).encode()
    if corrupt:
        i = rng.randrange(len(doc))
        junk = pick([b"", b'"', b",", b":", b"}", b"[", b"\\", b"\0", rng.randbytes(1)])
        doc = pick([doc[:i], doc[:i] + junk + doc[i+1:], doc[:i] + junk + doc[i:],
                    rng.randbytes(rng.randrange(32)), doc.replace(b'"', b"'")])
        expr = expr[:rng.randrange(len(expr)+1)] + pick(["[", ".", "]", '"', "", "[*]"])
    return Case(doc.hex(), path, encode(node(2), rng), expr, pick([1, 2, 3, 7, 16, 63]))


def valid(case):
    try:
        json.loads(bytes.fromhex(case.data).decode("utf8"), parse_constant=reject_constant)
        return True
    except (UnicodeError, ValueError, RecursionError):
        return False


def reject_constant(name):
    raise ValueError(name)


def outcome(op, data):
    if data == b"!" or data in (b"overflow", b"null"):
        return data.decode()
    if op == "delete" and data.startswith(b"-"):
        return "miss"
    return "ok"


def differences(answers):
    for i, (a, b) in enumerate(answers):
        if a != b:
            op = OPS[i % len(OPS)]
            yield i // len(OPS), (op, outcome(op, a), outcome(op, b)), a, b


def smaller(c):
    # Try simple fields first, then remove contiguous spans (largest first).
    if c.width != 1:
        yield replace(c, width=1)
    if c.value != "0":
        yield replace(c, value="0")
    for key, seq in [("expr", c.expr), ("path", c.path), ("data", bytes.fromhex(c.data))]:
        size = len(seq)
        while size:
            for i in range(0, len(seq) - size + 1, size):
                v = seq[:i] + seq[i+size:]
                yield replace(c, **{key: v.hex() if key == "data" else v})
            size //= 2


def minimize(tmp, c, signature):
    # Keep the original syntax class and direction of the disagreement.
    original = valid(c)
    for _ in range(32):
        candidates = [s for s in smaller(c) if valid(s) == original][:512]
        if not candidates:
            break
        j = next((i for i, sig, _, _ in differences(run(tmp, candidates)) if sig == signature), None)
        if j is None:
            break
        c = candidates[j]
    return c


def campaign(tmp, cases, output, shrink):
    output.mkdir(parents=True)
    counts, docs, examples = Counter(), Counter(), {}
    bad = 0
    with (output / "mismatches.jsonl").open("w") as log:
        while batch := list(islice(cases, 512)):
            try:
                answers = run(tmp, batch)
            except (subprocess.SubprocessError, ValueError, struct.error):
                (output / "failed-batch.jsonl").write_text(
                    "".join(json.dumps(asdict(c)) + "\n" for c in batch))
                raise
            errors = {}
            for j, sig, a, b in differences(answers):
                errors.setdefault(j, []).append((sig, a, b))
            for j, c in enumerate(batch):
                category = "valid" if valid(c) else "invalid"
                docs[category] += 1
                if j not in errors:
                    continue
                docs[category + "_different"] += 1
                log.write(json.dumps(asdict(c)) + "\n")
                bad += 1
                for sig, a, b in errors[j]:
                    key = (category, *sig)
                    counts[key] += 1
                    if key not in examples or len(c.pack()) < len(examples[key].pack()):
                        examples[key] = c
    print(dict(docs), "operations per case:", len(OPS), flush=True)
    with (output / "examples.jsonl").open("w") as log:
        for key, count in sorted(counts.items()):
            category, *sig = key
            c = examples[key]
            if shrink:
                c = minimize(tmp, c, tuple(sig))
            pair = list(run(tmp, [c]))[OPS.index(sig[0])]
            print(category, *sig, count, bytes.fromhex(c.data)[:70], c.path)
            log.write(json.dumps(dict(asdict(c), category=category, operation=sig[0],
                                      go=pair[0].hex(), blood=pair[1].hex(), count=count)) + "\n")
    return bad


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--cases", type=int, default=10000)
    parser.add_argument("--mutate", action="store_true", help="perturb documents and path expressions")
    parser.add_argument("--replay", type=Path)
    parser.add_argument("--output", type=Path, required=True, help="new directory for findings")
    parser.add_argument("--shrink", action="store_true", help="reduce one example per divergence class")
    args = parser.parse_args()
    if args.output.exists():
        parser.error("choose a new output directory to preserve earlier findings")
    rng = random.Random(args.seed)
    if args.replay:
        rows = args.replay.read_text().splitlines()
        if not rows:
            parser.error("empty replay corpus")
        cases = (Case(**{k: row[k] for k in Case.__annotations__}) for row in map(json.loads, rows))
    else:
        if args.cases < 1:
            parser.error("cases must be positive")
        cases = (generate(rng, args.mutate) for _ in range(args.cases))
    with tempfile.TemporaryDirectory() as folder:
        tmp = Path(folder)
        build(tmp)
        return int(campaign(tmp, cases, args.output, args.shrink) > 0)


if __name__ == "__main__":
    raise SystemExit(main())

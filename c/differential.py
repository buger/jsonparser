"""Generate valid JSON and compare borrowed spans, decoding and integer reads to Python."""
import argparse
import ctypes as ct
import json
import os
from pathlib import Path
import random
import shlex
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
OK, DONE = 0, 1
KINDS = {str: 0, int: 1, float: 1, dict: 2, list: 3, bool: 4, type(None): 5}
MIN, MAX = -(1 << 63), (1 << 63) - 1
KEYS = ["", "a", "A", "[0]", "a.b", "\\", '"', "x\n", "雪", "😀", "é", "e\u0301"]
STRINGS = KEYS + ["\0", "x\0y", "\b\f\t\r\n", '["\\\\"]}', "\U0010ffff"]


class Value(ct.Structure):
    _fields_ = [("data", ct.c_void_p), ("len", ct.c_size_t), ("kind", ct.c_int)]


def build(tmp):
    lib = Path(tmp) / "parser.so"
    shared = "-dynamiclib" if sys.platform == "darwin" else "-shared"
    # Ask C for the cursor size instead of mirroring private fields.
    cmd = shlex.split(os.environ.get("CC", "cc")) + [
        "-std=c11", "-O2", "-fPIC", shared, "jsonparser.c", "-x", "c", "-", "-o", str(lib)]
    subprocess.run(cmd, cwd=HERE, check=True, text=True, input=(
        '#include "jsonparser.h"\nsize_t cursor_size(void) { return sizeof(jp_cursor); }\n'))
    jp = ct.CDLL(str(lib))
    ptr, size, chars, i64 = ct.c_void_p, ct.c_size_t, ct.c_char_p, ct.c_int64
    jp.cursor_size.restype = size
    jp.jp_validate.argtypes = [chars, size]
    jp.jp_get.argtypes = [chars, size, ct.POINTER(chars), size, ct.POINTER(Value)]
    jp.jp_unescape.argtypes = [Value, ptr, size, ct.POINTER(size)]
    jp.jp_init.argtypes = [ptr, ptr, size]
    jp.jp_init.restype = None
    jp.jp_i64.argtypes = [ptr, ct.POINTER(i64)]
    jp.jp_array.argtypes = [ptr]
    jp.jp_ints.argtypes = [ptr, ct.POINTER(i64), size, ct.POINTER(size)]
    return jp


def generate(r, depth):
    choice = r.randrange(6) if depth else 5
    if choice < 2:
        return {k: generate(r, depth-1) for k in r.sample(KEYS, r.randrange(5))}
    if choice < 4:
        return [generate(r, depth-1) for _ in range(r.randrange(5))]
    return r.choice([None, True, False, MIN, MAX, MIN-1, MAX+1, r.randint(MIN, MAX),
                     -0.0, r.uniform(-1e120, 1e120), r.choice(STRINGS) * r.randrange(12)])


def walk(value, path=()):
    yield path, value
    if isinstance(value, dict):
        for key, child in value.items():
            yield from walk(child, path + (key.encode(),))
    if isinstance(value, list):
        for i, child in enumerate(value):
            yield from walk(child, path + (f"[{i}]".encode(),))


def document(jp, cursor, obj, ascii_only, compact):
    def dump(value):
        sep = (",", ":") if compact else (",\n", ": ")
        return json.dumps(value, ensure_ascii=ascii_only, separators=sep).encode()

    data = b" \t" + dump(obj) + b"\r\n"
    assert jp.jp_validate(data, len(data)) == OK, data
    count = 0
    for path, want in walk(json.loads(data)):
        v = Value()
        keys = (ct.c_char_p * len(path))(*path)
        status = jp.jp_get(data, len(data), keys, len(path), ct.byref(v))
        assert status == OK and v.kind == KINDS[type(want)], (path, status, v.kind, data)
        expected = dump(want)
        assert v.len == len(expected) and ct.string_at(v.data, v.len) == expected, (path, data)
        if type(want) is str:
            text = want.encode()
            buf = ct.create_string_buffer(len(text) + 1)
            n = ct.c_size_t()
            assert jp.jp_unescape(v, buf, len(text), ct.byref(n)) == OK, (path, data)
            assert n.value == len(text) and buf.raw[:n.value] == text, (path, data)
        elif type(want) is int:
            jp.jp_init(cursor, v.data, v.len)
            num = ct.c_int64()
            status = jp.jp_i64(cursor, ct.byref(num))
            assert (status == OK) == (MIN <= want <= MAX), (path, want, status)
            assert status != OK or num.value == want, (path, want, num.value)
        count += 1
    return count


def batch(jp, cursor, r, i):
    n = r.choice([0, 1, 7, 16, 31, 32, 63, 64, 65, 127, 128, 255, 256, 1000])
    lo, hi = [(0, 9), (0, 99999), (MIN, MAX)][i % 3]
    data = json.dumps([r.randint(lo, hi) for _ in range(n)], separators=(",", ":")).encode()
    assert jp.jp_validate(data, len(data)) == OK
    if n:
        truncated = data[:-1] + b",]"
        assert jp.jp_validate(truncated, len(truncated)) != OK
    jp.jp_init(cursor, data, len(data))
    assert jp.jp_array(cursor) == OK
    out = (ct.c_int64 * r.choice([1, 7, 16, 32, 64, 129]))()
    got = []
    while True:
        count = ct.c_size_t()
        status = jp.jp_ints(cursor, out, len(out), ct.byref(count))
        if status == DONE:
            assert count.value == 0 and got == json.loads(data), (data, got)
            return
        assert status == OK and 0 < count.value <= len(out), (data, status, count.value)
        got.extend(out[:count.value])
        assert len(got) <= n, (data, got)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--cases", type=int, default=1000)
    args = parser.parse_args()
    if not __debug__ or args.cases < 1:
        parser.error("Enable assertions and use a positive case count")
    r = random.Random(args.seed)
    paths = batches = 0
    with tempfile.TemporaryDirectory() as tmp:
        jp = build(tmp)
        cursor = ct.create_string_buffer(jp.cursor_size())
        for i in range(args.cases):
            try:
                paths += document(jp, cursor, generate(r, 4), i % 2 == 0, i % 4 < 2)
                if i % 10 == 0:
                    batch(jp, cursor, r, batches)
                    batches += 1
            except AssertionError as exc:
                raise AssertionError(f"seed={args.seed} case={i} {exc}") from exc
    print(f"seed={args.seed} documents={args.cases} paths={paths} integer arrays={batches} passed")


if __name__ == "__main__":
    main()

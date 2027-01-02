"""Replay Go's mutation tables in Blood without modifying either checkout."""
import json
from pathlib import Path
import tempfile

from parity import replay

# A Go overlay can reach unexported test vectors without duplicating them.
# Record actual results, including failure and deletion flags, for comparison.
ORACLE = """
package jsonparser

import (
    "encoding/json"
    "os"
    "testing"
)

func TestExportCases(t *testing.T) {
    f, err := os.Create(os.Getenv("PARITY_CASES"))
    if err != nil { t.Fatal(err) }
    defer f.Close()
    enc := json.NewEncoder(f)
    record := func(op, input string, path []string, value string, out []byte, ok bool) {
        if err := enc.Encode([]interface{}{op, input, path, value, string(out), ok}); err != nil {
            t.Fatal(err)
        }
    }
    for _, c := range setTests {
        d, e := Set([]byte(c.json), []byte(c.setData), c.path...)
        record("set", c.json, c.path, c.setData, d, e == nil)
        d, e = Append([]byte(c.json), []byte(c.setData), c.path...)
        record("append", c.json, c.path, c.setData, d, e == nil)
        d, e = SetString([]byte(c.json), c.setData, c.path...)
        record("set_string", c.json, c.path, c.setData, d, e == nil)
    }
    for _, c := range deleteTests {
        d, found := DeleteFound([]byte(c.json), c.path...)
        record("delete", c.json, c.path, "", d, found)
    }
}
"""


def blood_test(i, op, data, path, value, want, ok):
    def literal(s):
        return json.dumps(s, ensure_ascii=False)

    args = literal(path or [])
    if op == "delete":
        body = (f"let (out, found) = delete_found({literal(data)}, {args})\n"
                f"assert found == {literal(ok)}\n"
                f"assert std.bytes.eq(out, {literal(want)})")
    else:
        expr = f"{op}({literal(data)}, {literal(value)}, {args})?"
        if ok:
            body = f"assert std.bytes.eq({expr}, {literal(want)})"
        else:
            body = f"assert try {{ {expr}; false }} catch {{ _ => true }}"
    return f'test "mutation parity {i} {op}" {{\n{body}\n}}\n'


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        replay(Path(folder), "mutation", ORACLE, blood_test)

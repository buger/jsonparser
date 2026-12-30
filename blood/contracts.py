"""Exercise selected shared requirements through independent Go and Blood consumers."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
# Requirement, example name, input, path, expected bytes or integer, exclusive end.
# These examples witness individual clauses. They do not discharge whole requirements.
CASES = [
    ("001", "escaped member", r'{"\u0061":"x\ny"}', ["a"], r"x\ny", 16),
    ("001", "array path", '{"a":[0,"ok"]}', ["a", "[1]"], "ok", 12),
    ("003", "negative", '{"n":-42}', ["n"], -42, None),
    ("003", "upper limit", '9223372036854775807', [], 9223372036854775807, None),
    ("045", "unfinished string", '"open', [], None, None),
    ("046", "unfinished array", '[1,2', [], None, None),
    ("046", "unfinished object", '{"x":1', [], None, None),
    ("001", "later complete match", '{"a":{},"a":{"b":"ok"}}', ["a", "b"], "ok", 21),
]


def consumers(folder):
    app = folder / "consumer"
    app.mkdir()
    (folder / "workspace.blood").write_text('Workspace { members: ["blood", "consumer"] }\n')
    shutil.copytree(HERE, folder / "blood", ignore=shutil.ignore_patterns("__pycache__"))
    (app / "package.blood").write_text(
        'Package { name: "consumer", src: ".", caps: [], deps: ['
        'Dep { name: "jsonparser", source: .Path { path: "../blood" }, caps: [] }] }\n')
    (app / "go.mod").write_text(
        'module example.org/consumer\n\ngo 1.13\n\nrequire github.com/buger/jsonparser v0.0.0\n'
        f'replace github.com/buger/jsonparser => {json.dumps(str(ROOT))}\n')
    go = ['package consumer', 'import ("testing"; jp "github.com/buger/jsonparser")',
          'func TestShared(t *testing.T) {']
    blood = ['namespace consumer']
    for case in CASES:
        req, label, data, path, expected, end = case
        ident = f"SYS-REQ-{req}"
        spec = ROOT / "specs/system/requirements" / f"{ident}.req.yaml"
        if f"id: {ident}" not in spec.read_text().splitlines():
            raise ValueError(f"Missing requirement {ident}")
        name = f"{ident} {label}"
        src = json.dumps(data)
        args = ", ".join(map(json.dumps, path))
        g = f"[]byte({src}), []string{{{args}}}..."
        b = f"{src}, [{args}]"
        go.append(f't.Run("{name}",func(t *testing.T) {{')
        blood.append(f'test "shared {name}" {{')
        if isinstance(expected, int):
            go.append(f'v,e:=jp.GetInt({g}); if e!=nil || v!={expected} {{t.Fatal(v,e)}}')
            blood.append(f'assert jsonparser.fast.get_int({b})? == {expected}i64')
        elif expected is None:
            go.append(f'if _,_,_,e:=jp.Get({g}); e==nil {{t.Fatal("accepted truncation")}}')
            blood.append(f'let bad = try {{ jsonparser.fast.get({b})?; false }} catch '
                         '{ jsonparser.LookupError.Malformed => true, _ => ? }\nassert bad')
        else:
            want = json.dumps(expected)
            go.append(f'v,k,n,e:=jp.Get({g}); if e!=nil || k!=jp.String || n!={end} || '
                      f'string(v)!={want} {{t.Fatal(string(v),k,n,e)}}')
            blood.append(f'let v = jsonparser.fast.get({b})?\nassert v.kind is .Str\n'
                         f'assert v.end == {end}\nassert std.bytes.eq(v.bytes(), {want})')
        go.append('})')
        blood.append('}')
    (app / "shared_test.go").write_text('\n'.join(go + ['}']))
    (app / "shared_tests.blood").write_text('\n'.join(blood))
    subprocess.run(["go", "test", "-count=1", "-v", "."], cwd=app, check=True,
                   env=dict(os.environ, GOWORK="off"))
    subprocess.run(["blood", "test", "--release", "-k", "shared SYS-REQ-"],
                   cwd=app, check=True)
    print(f"{len(CASES)} shared examples passed in both consumers.")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        consumers(Path(tmp))

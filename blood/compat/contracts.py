"""Exercise selected shared requirements through independent Go and Blood consumers."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

BLOOD = Path(__file__).resolve().parents[1]
ROOT = BLOOD.parent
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


# Public-API workflows shared between downstream consumers.
WORKFLOWS = [
    ("009", "string edit",
     r'''out,e:=jp.SetString([]byte("{}"),"a\nb","name")
if e!=nil || string(out)!=`{"name":"a\nb"}` {t.Fatal(string(out),e)}''',
     r'''let out = jsonparser.set_string("{}", "a\nb", ["name"])?
assert std.bytes.eq(out, r#"{"name":"a\nb"}"#)'''),
    ("010", "remove first item",
     '''out,found:=jp.DeleteFound([]byte("[1,2]"),"[0]")
if !found || string(out)!="[2]" {t.Fatal(string(out),found)}''',
     '''let (out, found) = jsonparser.delete_found("[1,2]", ["[0]"])
assert found && std.bytes.eq(out, "[2]")'''),
    ("112", "duplicate names",
     '''n,e:=jp.GetObjectLen([]byte(`{"a":1,"a":2}`))
if e!=nil || n!=2 {t.Fatal(n,e)}''',
     '''assert jsonparser.get_object_len(r#"{"a":1,"a":2}"#, [])? == 2'''),
    ("113", "wildcard insertion",
     '''out,e:=jp.SetWildcard([]byte("[{},{}]"),[]byte("7"),"[*]","id")
if e!=nil || string(out)!=`[{"id":7},{"id":7}]` {t.Fatal(string(out),e)}''',
     '''let out = jsonparser.set_wildcard("[{},{}]", "7", ["[*]", "id"])?
assert std.bytes.eq(out, r#"[{"id":7},{"id":7}]"#)'''),
    ("114", "compiled path",
     '''p,e:=jp.CompilePath("a[0]")
if e!=nil {t.Fatal(e)}
v,e:=p.GetInt([]byte(`{"a":[7]}`))
if e!=nil || v!=7 {t.Fatal(v,e)}''',
     '''let p = jsonparser.compile_path("a[0]")?
assert p.get_int(r#"{"a":[7]}"#)? == 7'''),
    ("115", "single quotes",
     '''v,e:=jp.Lenient.GetString([]byte("{'a':'ok'}"),"a")
if e!=nil || v!="ok" {t.Fatal(v,e)}''',
     '''assert jsonparser.LENIENT.get_string("{'a':'ok'}", ["a"])? == "ok"'''),
    ("116", "streamed string",
     '''r:=jp.NewReaderParser(strings.NewReader(`{"a":"ok"}`),jp.Config{MaxBufferSize:1})
v,e:=r.GetString("a")
if e!=nil || v!="ok" {t.Fatal(v,e)}''',
     '''let r = jsonparser.ReaderParser.new(["a"], jsonparser.DEFAULT_CONFIG)
assert r.feed(r#"{"a":"o"#)? == 7
assert r.feed(r#"k"}"#)? == 2
assert r.get_string()? == "ok"'''),
    ("117", "float range",
     '''v,e:=jp.ParseFloatWithRangeError([]byte("-1e999"))
if e!=jp.OverflowFloatError || !math.IsInf(v,-1) {t.Fatal(v,e)}''',
     '''let v = try { jsonparser.parse_float_with_range_error("-1e999")? } catch {
    e => e.infinity() ?? 0.0
}
assert v < 0.0 && !std.f64.is_finite(v)'''),
    ("118", "append to existing array",
     '''out,e:=jp.Append([]byte("[1]"),[]byte("2"))
if e!=nil || string(out)!="[1,2]" {t.Fatal(string(out),e)}''',
     '''assert std.bytes.eq(jsonparser.append("[1]", "2", [])?, "[1,2]")'''),
]


def consumers(folder):
    app = folder / "consumer"
    app.mkdir()
    (folder / "workspace.blood").write_text('Workspace { members: ["blood", "consumer"] }\n')
    shutil.copytree(BLOOD, folder / "blood", ignore=shutil.ignore_patterns("__pycache__"))
    (app / "package.blood").write_text(
        'Package { name: "consumer", src: ".", caps: [], deps: ['
        'Dep { name: "jsonparser", source: .Path { path: "../blood" }, caps: [] }] }\n')
    (app / "go.mod").write_text(
        'module example.org/consumer\n\ngo 1.13\n\nrequire github.com/buger/jsonparser v0.0.0\n'
        f'replace github.com/buger/jsonparser => {json.dumps(str(ROOT))}\n')
    go = ['package consumer', 'import ("testing"; "strings"; "math"; jp "github.com/buger/jsonparser")',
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
            blood.append(f'assert jsonparser.get_int({b})? == {expected}i64')
        elif expected is None:
            go.append(f'if _,_,_,e:=jp.Get({g}); e==nil {{t.Fatal("accepted truncation")}}')
            blood.append(f'let bad = try {{ jsonparser.get({b})?; false }} catch '
                         '{ jsonparser.LookupError.Malformed => true, _ => ? }\nassert bad')
        else:
            want = json.dumps(expected)
            go.append(f'v,k,n,e:=jp.Get({g}); if e!=nil || k!=jp.String || n!={end} || '
                      f'string(v)!={want} {{t.Fatal(string(v),k,n,e)}}')
            blood.append(f'let v = jsonparser.get({b})?\nassert v.kind is .Str\n'
                         f'assert v.end == {end}\nassert std.bytes.eq(v.bytes(), {want})')
        go.append('})')
        blood.append('}')
    for req, label, go_case, blood_case in WORKFLOWS:
        ident = f"SYS-REQ-{req}"
        spec = ROOT / "specs/system/requirements" / f"{ident}.req.yaml"
        if f"id: {ident}" not in spec.read_text().splitlines():
            raise ValueError(f"Missing requirement {ident}")
        name = f"{ident} {label}"
        go.append(f't.Run("{name}",func(t *testing.T) {{\n{go_case}\n}})')
        blood.append(f'test "shared {name}" {{\n{blood_case}\n}}')
    (app / "shared_test.go").write_text('\n'.join(go + ['}']))
    (app / "shared_tests.blood").write_text('\n'.join(blood))
    subprocess.run(["go", "test", "-count=1", "-v", "."], cwd=app, check=True,
                   env=dict(os.environ, GOWORK="off"))
    subprocess.run(["blood", "test", "--release", "-k", "shared SYS-REQ-"],
                   cwd=app, check=True)
    print(f"{len(CASES) + len(WORKFLOWS)} shared examples passed in both consumers.")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        consumers(Path(tmp))

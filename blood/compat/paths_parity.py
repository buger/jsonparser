"""Generate Blood consumer assertions from Go path lookups and edits."""
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

BLOOD = Path(__file__).resolve().parents[1]

# Keep the Go calls in an ordinary downstream program, without test hooks.
ORACLE = r"""
package main
import (
    "encoding/json"
    "os"
    jp "github.com/buger/jsonparser"
)
func main() {
    var rows []struct{ Data string; Paths []string; Wildcard bool }
    if e := json.NewDecoder(os.Stdin).Decode(&rows); e != nil { panic(e) }
    enc := json.NewEncoder(os.Stdout)
    for _, row := range rows {
        data := []byte(row.Data)
        paths := make([][]string, len(row.Paths))
        for i, expression := range row.Paths {
            keys, e := jp.ParsePath(expression)
            if e != nil { panic(e) }
            paths[i] = keys
        }
        found := [][]interface{}{}
        visit := func(i int, v []byte, kind jp.ValueType, e error) {
            if e != nil { panic(e) }
            found = append(found, []interface{}{i, string(v)})
        }
        var edit []byte
        position := -1
        if row.Wildcard {
            e := jp.EachKeyWildcard(data, visit, paths[0]...)
            if e != nil { panic(e) }
            edit, e = jp.SetWildcard(data, []byte("true"), paths[0]...)
            if e != nil { panic(e) }
        } else {
            position = jp.EachKey(data, visit, paths...)
        }
        if e := enc.Encode([]interface{}{paths, found, string(edit), position}); e != nil { panic(e) }
    }
}
"""


def cases():
    for doc in ['{"a":[1,"two",true,null]}', '{"a":[]}', '{"a":[{},{"x":2}],"a":[{"x":3}]}',
                r'{"\u0061":[{"x":1,"x":2}, {"b":7}]}', '{"a":[["s"],{"x":"123"}]}']:
        for path in ["a[*]", "a[*].x", "a[*].nested[0]"]:
            yield dict(Data=doc, Paths=[path], Wildcard=True)
        yield dict(Data=doc, Paths=["a[1].x", "a[0]", "a[0].x", "a[0]", "a[1]", "missing"])
    for doc in ['[[],{},{"x":[0]},1]', '[{"x":[{}],"x":[1]}, {"x":[1,2]}, {}]']:
        for path in ["[*].x[*]", "[*].x[*].value"]:
            yield dict(Data=doc, Paths=[path], Wildcard=True)
    yield dict(Data=r'{"x":{},"x":{"\u0061":1},"":[0]}', Paths=['""[0]', 'x.a', 'x.a', 'x'])
    yield dict(Data='[{"a":1,"b":2},3]', Paths=["[1]", "[0].b", "[0]", "[0].a"])
    yield dict(Data='{"x":[1,2]}', Paths=["x[1]", "x[0]"] * 34)


def render(i, row, answer):
    def literal(s):
        return json.dumps(s, ensure_ascii=False).replace("$", "$$")

    parts, found, edit, position = answer
    out = [f'test "paths parity {i}" {{', f'let d = {literal(row["Data"])}']
    unique = list(dict.fromkeys(row["Paths"]))
    for j, path in enumerate(unique):
        source = row["Paths"].index(path)
        out.append(f'let p{j} = jsonparser.compile_path({literal(path)})?')
        out.append(f'assert p{j}.parts().len() == {len(parts[source])}')
        for k, part in enumerate(parts[source]):
            out.append(f'assert p{j}.parts()[{k}] == {literal(part)}')
    if row.get("Wildcard"):
        out.append('let it = jsonparser.each_key_wildcard(d, p0.parts())?')
        out.append(f'assert std.bytes.eq(jsonparser.set_wildcard(d, "true", p0.parts())?, {literal(edit)})')
    else:
        paths = ", ".join(f"p{unique.index(path)}.parts()" for path in row["Paths"])
        out.append(f'let it = jsonparser.each_key(d, [{paths}])')
    for j, (index, value) in enumerate(found):
        out.append(f'let .Some((i{j}, v{j})) = it.next()? else {{ assert false; return }}')
        out.append(f'assert i{j} == {index} && std.bytes.eq(v{j}.bytes(), {literal(value)})')
    out.append("assert it.next()? is .None")
    if not row.get("Wildcard"):
        if position < 0:
            out.append("assert it.offset() is .None")
        else:
            out.append(f"assert (it.offset() ?? d.len()) == {position}")
    return "\n".join(out + ["}"])


def check(folder):
    rows = list(cases())
    oracle = folder / "oracle.go"
    oracle.write_text(ORACLE)
    answers = subprocess.check_output(["go", "run", oracle], cwd=BLOOD.parent,
                                      input=json.dumps(rows), text=True).splitlines()
    if len(answers) != len(rows):
        raise ValueError("Missing Go path comparisons")
    shutil.copytree(BLOOD, folder / "blood", ignore=shutil.ignore_patterns("__pycache__"))
    app = folder / "consumer"
    app.mkdir()
    (folder / "workspace.blood").write_text('Workspace { members: ["blood", "consumer"] }\n')
    (app / "package.blood").write_text(
        'Package { name: "consumer", src: ".", caps: [], deps: ['
        'Dep { name: "jsonparser", source: .Path { path: "../blood" }, caps: [] }] }\n')
    tests = [render(i, row, json.loads(answers[i])) for i, row in enumerate(rows)]
    (app / "paths_tests.blood").write_text("namespace consumer\n" + "\n".join(tests))
    subprocess.run(["blood", "test", "--engine", "vm", "-k", "paths parity"], cwd=app, check=True)
    print(f"{len(rows)} downstream path scenarios matched Go.")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        check(Path(tmp))

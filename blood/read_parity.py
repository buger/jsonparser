"""Compare values, types, offsets and success against the Go read tables."""
import json
from pathlib import Path
import tempfile

from parity import replay

ORACLE = """
package jsonparser
import ("encoding/json"; "math"; "os"; "testing")
func TestExportCases(t *testing.T) {
    f, err := os.Create(os.Getenv("PARITY_CASES"))
    if err != nil { t.Fatal(err) }
    defer f.Close()
    enc := json.NewEncoder(f)
    emit := func(op string, c GetTest, val interface{}, err error) {
        if err := enc.Encode([]interface{}{op,c.json,c.path,val,err==nil}); err!=nil { t.Fatal(err) }
    }
    for _, c := range getTests {
        v,k,n,e:=Get([]byte(c.json),c.path...)
        emit("get",c,[]interface{}{string(v),k.String(),n},e)
    }
    for _, c := range getArrayTests {
        var rows []interface{}
        end,e := ArrayEach([]byte(c.json),func(v []byte,k ValueType,at int,err error){
            rows = append(rows, []interface{}{"",string(v),k.String(),at})
        }, c.path...)
        emit("elements",c,[]interface{}{rows,end},e)
    }
    for _, c := range objectEachTests {
        var rows []interface{}
        e := ObjectEach([]byte(c.json),func(key,v []byte,k ValueType,at int)error{
            rows = append(rows, []interface{}{string(key),string(v),k.String(),at})
            return nil
        })
        emit("fields",GetTest{json:c.json},[]interface{}{rows,0},e)
    }
    for _,c:=range getIntTests { v,e:=GetInt([]byte(c.json),c.path...); emit("get_int",c,v,e) }
    for _,c:=range getFloatTests { v,e:=GetFloat([]byte(c.json),c.path...); emit("get_float",c,v,e) }
    for _,c:=range getStringTests { v,e:=GetString([]byte(c.json),c.path...); emit("get_string",c,v,e) }
    for _,c:=range getUnsafeStringTests { v,e:=GetUnsafeString([]byte(c.json),c.path...); emit("get_unsafe_string",c,v,e) }
    for _,c:=range getBoolTests { v,e:=GetBoolean([]byte(c.json),c.path...); emit("get_boolean",c,v,e) }
    for _,c:=range parseStringTest { v,e:=ParseString([]byte(c.in)); emit("parse_string",GetTest{json:c.in},v,e) }
    for _,c:=range parseFloatTest { v,e:=ParseFloat([]byte(c.in)); emit("parse_float",GetTest{json:c.in},v,e) }
    for _,s:=range []string{"1_234.5_6","0x1p0","-0x_1.8p+2","0x1p-1074","0x1p-1075",
        "0x3p-1075","0x1.0000000000000801p0","0x1.fffffffffffffp1023","0x1p1024","-0x0p0","0x1p","1__2"} {
        v,e:=ParseFloat([]byte(s)); emit("float_bits",GetTest{json:s},math.Float64bits(v),e)
    }
    for _,c:=range parseBoolTests { v,e:=ParseBoolean([]byte(c.in)); emit("parse_boolean",GetTest{json:c.in},v,e) }
}
"""


def literal(s):
    if isinstance(s, list):
        return "[" + ", ".join(map(literal, s)) + "]"
    if isinstance(s, str) and any(ord(c) < 32 or c == "$" for c in s):
        return f"std.text.from_utf8_slice({list(s.encode())})?"
    return json.dumps(s, ensure_ascii=False)


def blood_test(i, op, data, path, want, ok):
    if op == "get" and data == '{"a":"b":"c"}' and path in (["a"], ["b"]):
        # Keep Go's result under test as well as Blood's stricter boundary.
        expected = {"a": ["b", "string", 8], "b": ["c", "string", 12]}
        if not ok or want != expected[path[0]]:
            raise ValueError(f"Go changed its second-colon behavior: {path}, {want}, {ok}")
        return (f'test "read parity {i} expected strict difference" {{\n'
                f'assert try {{ get({literal(data)}, {literal(path)})?; false }} '
                'catch { LookupError.Malformed => true, _ => ? }\n}\n')
    args = literal(data)
    if op == "float_bits":
        expr = f"parse_float({args})?"
        body = (f"assert {expr}.to_bits() == {want}u64" if ok else
                f"assert try {{ {expr}; false }} catch {{ _ => true }}")
        return f'test "read parity {i} {op}" {{\n{body}\n}}\n'
    if not op.startswith("parse_"):
        args += ", " + literal(path or [])
    call = f"{op}({args})?"
    if op in ("elements", "fields"):
        rows, end = want
        step = "next_decoded" if op == "fields" else "next"
        code = [f"let it = {call}"]
        if not ok:
            code.append(f"while it.{step}()? is .Some {{}}")
            body = "assert try { " + "; ".join(code) + "; false } catch { _ => true }"
        else:
            for j, (key, val, kind, at) in enumerate(rows or []):
                match = f"(k{j}, v{j})" if op == "fields" else f"v{j}"
                code.append(f"let .Some({match}) = it.{step}()? else {{ assert false; return }}")
                if op == "fields":
                    code.append(f"assert k{j} == {literal(key)} && v{j}.end == {at}")
                else:
                    code.append(f"assert v{j}.array_offset() == {at}")
                code.append(f"assert v{j}.type_name() == {literal(kind)}")
                code.append(f"assert std.bytes.eq(v{j}.bytes(), {literal(val)})")
            code.append(f"assert it.{step}()? is .None")
            if op == "elements":
                code.append(f"assert (it.offset() ?? 0) == {end}")
            body = "\n".join(code)
    elif not ok:
        body = f"assert try {{ {call}; false }} catch {{ _ => true }}"
    elif op == "get":
        text, kind, end = want
        tag = {"string": "Str", "boolean": "Bool"}.get(kind, kind.capitalize())
        body = (f"let v = {call}\nassert v.kind is .{tag}\nassert v.end == {end}\n"
                f"assert std.bytes.eq(v.bytes(), {literal(text)})")
    elif op == "get_unsafe_string":
        body = f"assert std.bytes.eq({call}, {literal(want)})"
    else:
        value = repr(float(want)) if op.endswith("float") else literal(want)
        body = f"assert {call} == {value}"
    return f'test "read parity {i} {op}" {{\n{body}\n}}\n'


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as folder:
        replay(Path(folder), "read", ORACLE, blood_test)

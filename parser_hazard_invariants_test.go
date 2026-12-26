package jsonparser

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-086
// SYS-REQ-086:determinism:nominal
// MCDC SYS-REQ-086: get_called_twice_with_same_input=T, get_returns_identical_results=T => TRUE
func TestRepeatedLookupTuple(t *testing.T) {
	doc := []byte(`{"a":[],"a":[17]}`)
	for i := 0; i < 50; i++ {
		v, typ, end, err := Get(doc, "a", "[0]")
		if string(v) != "17" || typ != Number || end != len(doc)-2 || err != nil {
			t.Fatalf("read %d: %q, %v, %d, %v", i, v, typ, end, err)
		}
		v, typ, end, err = Get(doc, "a", "[1]")
		if v != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
			t.Fatalf("miss %d: %q, %v, %d, %v", i, v, typ, end, err)
		}
	}
}

// Verifies: SYS-REQ-087
// SYS-REQ-087:idempotency:nominal
// SYS-REQ-087:no_input_mutation:nominal
// MCDC SYS-REQ-087: get_called_on_valid_input=T, get_does_not_mutate_input=T => TRUE
func TestLookupInputOwnership(t *testing.T) {
	const src = `{"\u0061":"x\ny","keep":1}`
	all := []byte(src + "guard")
	doc := all[:len(src)]
	for i := 0; i < 2; i++ {
		v, _, _, err := Get(doc, "a")
		if string(v) != `x\ny` || cap(v) != len(v) || err != nil {
			t.Fatalf("read %d: %q cap %d, %v", i, v, cap(v), err)
		}
		if _, _, _, err := Get(doc, "missing"); err != KeyPathNotFoundError {
			t.Fatal(err)
		}
		if string(all) != src+"guard" {
			t.Fatalf("input changed after read %d: %q", i, all)
		}
	}
}

// Verifies: SYS-REQ-088, SYS-REQ-091, SYS-REQ-095, SYS-REQ-104
// SYS-REQ-088:nil_safety:nominal
// SYS-REQ-088:nil_safety:negative
// SYS-REQ-091:nil_safety:nominal
// SYS-REQ-091:nil_safety:negative
// SYS-REQ-095:nil_safety:nominal
// SYS-REQ-095:nil_safety:negative
// SYS-REQ-104:nil_safety:nominal
// SYS-REQ-104:nil_safety:negative
// MCDC SYS-REQ-088: get_input_is_nil=T, get_returns_safe_result_for_nil=T => TRUE
// MCDC SYS-REQ-091: getstring_input_is_nil=T, getstring_returns_safe_result_for_nil=T => TRUE
// MCDC SYS-REQ-095: typed_getter_input_is_nil=T, typed_getter_returns_safe_result_for_nil=T => TRUE
// MCDC SYS-REQ-104: getunsafestring_input_is_nil=T, getunsafestring_returns_safe_result_for_nil=T => TRUE
func TestNilLookups(t *testing.T) {
	for _, path := range [][]string{nil, {"a"}} {
		want := MalformedJsonError
		if len(path) > 0 {
			want = KeyPathNotFoundError
		}
		if v, typ, end, e := Get(nil, path...); v != nil || typ != NotExist || end != -1 || e != want {
			t.Errorf("Get %q: %s, %v, %d, %v", path, v, typ, end, e)
		}
		if v, e := GetString(nil, path...); v != "" || e != want {
			t.Errorf("GetString %q: %q, %v", path, v, e)
		}
		if v, e := GetUnsafeString(nil, path...); v != "" || e != want {
			t.Errorf("GetUnsafeString %q: %q, %v", path, v, e)
		}
		if v, e := GetInt(nil, path...); v != 0 || e != want {
			t.Errorf("GetInt %q: %d, %v", path, v, e)
		}
		if v, e := GetFloat(nil, path...); v != 0 || e != want {
			t.Errorf("GetFloat %q: %v, %v", path, v, e)
		}
		if v, e := GetBoolean(nil, path...); v || e != want {
			t.Errorf("GetBoolean %q: %v, %v", path, v, e)
		}
	}
	doc := []byte(`{"s":"a\nb","i":5,"f":0.5,"b":true}`)
	if v, typ, _, err := Get(doc, "s"); string(v) != `a\nb` || typ != String || err != nil {
		t.Errorf("Get = %q %v %v", v, typ, err)
	}
	if v, e := GetString(doc, "s"); v != "a\nb" || e != nil {
		t.Errorf("string %q, %v", v, e)
	}
	if v, e := GetUnsafeString(doc, "s"); v != `a\nb` || e != nil {
		t.Errorf("raw %q, %v", v, e)
	}
	if v, e := GetInt(doc, "i"); v != 5 || e != nil {
		t.Errorf("int %d, %v", v, e)
	}
	if v, e := GetFloat(doc, "f"); v != 0.5 || e != nil {
		t.Errorf("float %v, %v", v, e)
	}
	if v, e := GetBoolean(doc, "b"); !v || e != nil {
		t.Errorf("bool %v, %v", v, e)
	}
}

// Verifies: SYS-REQ-089
// SYS-REQ-089:edge_case:nominal
// SYS-REQ-089:edge_case:negative
// MCDC SYS-REQ-089: get_handles_deep_nesting_safely=T, get_input_is_deeply_nested=T => TRUE
func TestDeepLookupPaths(t *testing.T) {
	for _, level := range []int{63, 64, 65, 128} {
		for _, pair := range []struct{ open, close, key string }{{`{"a":`, "}", "a"}, {"[", "]", "[0]"}} {
			prefix := strings.Repeat(pair.open, level)
			path := make([]string, level)
			for i := range path {
				path[i] = pair.key
			}
			doc := []byte(prefix + "7" + strings.Repeat(pair.close, level))
			v, typ, end, e := Get(doc, path...)
			if string(v) != "7" || typ != Number || end != len(prefix)+1 || e != nil {
				t.Fatalf("depth %d: %q, %v, %d, %v", level, v, typ, end, e)
			}
			if v, _, _, e := Get([]byte(prefix+`"cut`), path...); v != nil || e == nil {
				t.Fatalf("incomplete depth %d: %q, %v", level, v, e)
			}
		}
	}
}

// Verifies: SYS-REQ-090, SYS-REQ-103
// SYS-REQ-090:determinism:nominal
// SYS-REQ-103:determinism:nominal
// MCDC SYS-REQ-090: getstring_called_twice_with_same_input=T, getstring_returns_identical_results=T => TRUE
// MCDC SYS-REQ-103: getunsafestring_called_twice_with_same_input=T, getunsafestring_returns_identical_results=T => TRUE
func TestRepeatedStringViews(t *testing.T) {
	doc := []byte(`{"s":"\u0061\n","bad":"\u0"}`)
	for i := 0; i < 50; i++ {
		if v, e := GetString(doc, "s"); v != "a\n" || e != nil {
			t.Fatalf("decode %d: %q, %v", i, v, e)
		}
		if v, e := GetUnsafeString(doc, "s"); v != `\u0061\n` || e != nil {
			t.Fatalf("raw %d: %q, %v", i, v, e)
		}
		if v, e := GetString(doc, "bad"); v != "" || e != MalformedValueError {
			t.Fatalf("bad %d: %q, %v", i, v, e)
		}
		if v, e := GetUnsafeString(doc, "missing"); v != "" || e != KeyPathNotFoundError {
			t.Fatalf("miss %d: %q, %v", i, v, e)
		}
	}
}

// Verifies: SYS-REQ-092, SYS-REQ-105
// SYS-REQ-092:encoding_safety:nominal
// SYS-REQ-105:edge_case:nominal
// MCDC SYS-REQ-092: getstring_decodes_and_preserves_semantics=T, getstring_input_has_escaped_unicode=T => TRUE
// MCDC SYS-REQ-105: getunsafestring_handles_unicode_edges_safely=T, getunsafestring_input_has_unicode_edge_cases=T => TRUE
func TestUnicodeViews(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`\u00e9\u0000\uD83D\uDE00`, "é\x00😀"},
		{`e\u0301`, "e\u0301"},
		{"\uFEFF東\u200D京", "\uFEFF東\u200D京"},
	} {
		doc := []byte(`"` + tc.source + `"`)
		if v, e := GetUnsafeString(doc); v != tc.source || e != nil {
			t.Errorf("raw %q, %v", v, e)
		}
		v, e := GetString(doc)
		if v != tc.want || e != nil {
			t.Fatalf("decoded %q, %v, want %q", v, e, tc.want)
		}
		encoded, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if got, e := GetString(encoded); got != tc.want || e != nil {
			t.Fatalf("round trip %q, %v", got, e)
		}
	}
}

// Verifies: SYS-REQ-094
// SYS-REQ-094:determinism:nominal
// MCDC SYS-REQ-094: typed_getter_called_twice_with_same_input=T, typed_getter_returns_identical_results=T => TRUE
func TestRepeatedTypedValues(t *testing.T) {
	doc := []byte(`{"i":-7,"f":-0.0,"b":true,"n":null}`)
	for i := 0; i < 50; i++ {
		if v, e := GetInt(doc, "i"); v != -7 || e != nil {
			t.Fatalf("integer %d, %v", v, e)
		}
		if v, e := GetFloat(doc, "f"); math.Float64bits(v) != 1<<63 || e != nil {
			t.Fatalf("float %v, %v", v, e)
		}
		if v, e := GetBoolean(doc, "b"); !v || e != nil {
			t.Fatalf("bool %v, %v", v, e)
		}
		if v, e := GetInt(doc, "n"); v != 0 || e != NullValueError {
			t.Fatalf("null integer %d, %v", v, e)
		}
		if v, e := GetFloat(doc, "n"); v != 0 || e != NullValueError {
			t.Fatalf("null float %v, %v", v, e)
		}
		if v, e := GetBoolean(doc, "n"); v || e != NullValueError {
			t.Fatalf("null boolean %v, %v", v, e)
		}
	}
}

// Verifies: SYS-REQ-097
// SYS-REQ-097:determinism:nominal
// MCDC SYS-REQ-097: traversal_called_twice_with_same_input=T, traversal_returns_identical_results=T => TRUE
func TestRepeatedTraversalTrace(t *testing.T) {
	doc := []byte(`{"a":[1,true],"a":2,"b":3}`)
	var first []string
	for i := 0; i < 50; i++ {
		var events []string
		end, err := ArrayEach(doc, func(v []byte, typ ValueType, offset int, e error) {
			events = append(events, fmt.Sprintf("array %s %v %d %v", v, typ, offset, e))
		}, "a")
		if err != nil || end != 12 {
			t.Fatalf("array end %d, %v", end, err)
		}
		err = ObjectEach(doc, func(k, v []byte, typ ValueType, offset int) error {
			events = append(events, fmt.Sprintf("object %s %s %v %d", k, v, typ, offset))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		end = EachKey(doc, func(j int, v []byte, typ ValueType, e error) {
			events = append(events, fmt.Sprintf("path %d %s %v %v", j, v, typ, e))
		}, []string{"b"}, []string{"a", "[0]"})
		if len(events) != 7 || end < 0 {
			t.Fatalf("events %q, end %d", events, end)
		}
		events = append(events, fmt.Sprintf("end %d", end))
		if i == 0 {
			first = events
		} else if !reflect.DeepEqual(first, events) {
			t.Fatalf("iteration %d: %q, first %q", i, events, first)
		}
	}
}

// Verifies: SYS-REQ-098
// SYS-REQ-098:nil_safety:nominal
// SYS-REQ-098:nil_safety:negative
// MCDC SYS-REQ-098: traversal_input_is_nil=T, traversal_returns_safe_result_for_nil=T => TRUE
func TestNilTraversal(t *testing.T) {
	for _, empty := range []bool{true, false} {
		arr, doc := []byte("[1]"), []byte(`{"a":1}`)
		want := 3
		if empty {
			arr = nil
			doc = nil
			want = 0
		}
		n := 0
		_, ae := ArrayEach(arr, func([]byte, ValueType, int, error) { n++ })
		oe := ObjectEach(doc, func([]byte, []byte, ValueType, int) error { n++; return nil })
		end := EachKey(doc, func(int, []byte, ValueType, error) { n++ }, []string{"a"})
		if n != want || (ae != nil) != empty || (oe != nil) != empty || (end == -1) != empty {
			t.Fatalf("nil=%v calls=%d errors=%v/%v end=%d", empty, n, ae, oe, end)
		}
	}
}

// Verifies: SYS-REQ-100
// SYS-REQ-100:idempotency:nominal
// MCDC SYS-REQ-100: set_applied_twice_with_same_args=T, set_second_call_produces_same_result=T => TRUE
func TestIdempotentReplacement(t *testing.T) {
	doc := []byte(`{"a":[{"v":1},{"v":2}]}`)
	for i := 0; i < 2; i++ {
		next, err := Set(doc, []byte(`"replacement"`), "a", "[1]", "v")
		if err != nil || string(next) != `{"a":[{"v":1},{"v":"replacement"}]}` {
			t.Fatalf("pass %d: %s, %v", i, next, err)
		}
		doc = next
	}
}

// Verifies: SYS-REQ-101
// SYS-REQ-101:nil_safety:nominal
// SYS-REQ-101:nil_safety:negative
// MCDC SYS-REQ-101: mutation_input_is_nil=T, mutation_returns_safe_result_for_nil=T => TRUE
func TestNilMutation(t *testing.T) {
	for _, path := range [][]string{nil, {"a"}, {"[0]"}} {
		if out, err := Set(nil, []byte("1"), path...); out != nil || err != KeyPathNotFoundError {
			t.Errorf("Set nil %v: %q, %v", path, out, err)
		}
		if out := Delete(nil, path...); len(out) != 0 || (len(path) > 0 && out != nil) {
			t.Errorf("Delete nil %v: %#v", path, out)
		}
	}
	out, err := Set([]byte(`{}`), []byte("1"), "a")
	if err != nil || string(out) != `{"a":1}` || string(Delete(out, "a")) != "{}" {
		t.Fatalf("ordinary mutation: %s, %v", out, err)
	}
}

// Verifies: SYS-REQ-102
// SYS-REQ-102:edge_case:nominal
// MCDC SYS-REQ-102: mutation_handles_unicode_keys_safely=T, mutation_input_has_unicode_keys=T => TRUE
func TestUnicodeMutationIdentity(t *testing.T) {
	const src = `{"\u00e9":1,"e\u0301":2,"雪":3}`
	out, err := Set([]byte(src), []byte("9"), "é")
	if err != nil || string(out) != `{"\u00e9":9,"e\u0301":2,"雪":3}` {
		t.Fatalf("Unicode replacement: %s, %v", out, err)
	}
	if v := Delete(out, "é"); string(v) != `{"e\u0301":2,"雪":3}` {
		t.Fatalf("lost distinct Unicode name: %s", v)
	}
	if v := Delete(out, "é\u200D"); string(v) != string(out) {
		t.Fatalf("absent extended key removed data: %s", v)
	}
}

// Verifies: SYS-REQ-106
// SYS-REQ-106:determinism:nominal
// MCDC SYS-REQ-106: parse_helper_called_twice_with_same_input=T, parse_helper_returns_identical_results=T => TRUE
func TestRepeatedPrimitiveResults(t *testing.T) {
	for i := 0; i < 50; i++ {
		if v, e := ParseInt([]byte("-9223372036854775808")); v != -9223372036854775808 || e != nil {
			t.Fatalf("int %v, %v", v, e)
		}
		if v, e := ParseInt([]byte("9223372036854775808")); v != 0 || e != OverflowIntegerError {
			t.Fatalf("overflow %v, %v", v, e)
		}
		if v, e := ParseFloat([]byte("-0")); math.Float64bits(v) != 1<<63 || e != nil {
			t.Fatalf("float %v, %v", v, e)
		}
		if v, e := ParseFloat([]byte("1e")); v != 0 || e != MalformedValueError {
			t.Fatalf("bad exponent %v, %v", v, e)
		}
		if v, e := ParseBoolean([]byte("true")); !v || e != nil {
			t.Fatalf("bool %v, %v", v, e)
		}
		if v, e := ParseBoolean([]byte("tru")); v || e != MalformedValueError {
			t.Fatalf("partial bool %v, %v", v, e)
		}
		if v, e := ParseString([]byte(`a\tb`)); v != "a\tb" || e != nil {
			t.Fatalf("string %q, %v", v, e)
		}
		if v, e := ParseString([]byte(`a\u01`)); v != "" || e != MalformedValueError {
			t.Fatalf("bad escape %q, %v", v, e)
		}
	}
}

// Verifies: SYS-REQ-107
// SYS-REQ-107:nil_safety:nominal
// SYS-REQ-107:nil_safety:negative
// MCDC SYS-REQ-107: parse_helper_input_is_nil=T, parse_helper_returns_safe_result_for_nil=T => TRUE
func TestNilPrimitiveResults(t *testing.T) {
	if v, e := ParseInt(nil); v != 0 || e != MalformedValueError {
		t.Errorf("nil integer %v, %v", v, e)
	}
	if v, e := ParseFloat(nil); v != 0 || e != MalformedValueError {
		t.Errorf("nil float %v, %v", v, e)
	}
	if v, e := ParseBoolean(nil); v || e != MalformedValueError {
		t.Errorf("nil boolean %v, %v", v, e)
	}
	if v, e := ParseString(nil); v != "" || e != nil {
		t.Errorf("nil string %q, %v", v, e)
	}
	if v, e := ParseInt([]byte("1")); v != 1 || e != nil {
		t.Errorf("integer %v, %v", v, e)
	}
	if v, e := ParseFloat([]byte("1.5")); v != 1.5 || e != nil {
		t.Errorf("float %v, %v", v, e)
	}
	if v, e := ParseBoolean([]byte("true")); !v || e != nil {
		t.Errorf("boolean %v, %v", v, e)
	}
	if v, e := ParseString([]byte(`\t`)); v != "\t" || e != nil {
		t.Errorf("string %q, %v", v, e)
	}
}

// Verifies: SYS-REQ-111
// SYS-REQ-111:missing_path:negative
// MCDC SYS-REQ-111: completes_without_panic_on_empty_key_component=T, handles_empty_member_in_context=T, path_component_is_empty_string=T => TRUE
func TestEmptyComponentContexts(t *testing.T) {
	const src = `{"":1,"child":[]}`
	if v, e := GetInt([]byte(src), ""); v != 1 || e != nil {
		t.Fatalf("literal empty member: %d, %v", v, e)
	}
	if v, _, _, e := Get([]byte(src), "child", ""); v != nil || e != KeyPathNotFoundError {
		t.Fatalf("empty array selector: %s, %v", v, e)
	}
	if got := Delete([]byte(src), "child", ""); string(got) != src {
		t.Fatalf("deleted an unmatched member: %s", got)
	}
	if got := Delete([]byte(src), ""); string(got) != `{"child":[]}` {
		t.Fatalf("empty-name deletion: %s", got)
	}
	if got, e := Set([]byte(`[1]`), []byte("9"), ""); got != nil || e != KeyPathNotFoundError {
		t.Fatalf("empty array-root target: %s, %v", got, e)
	}
	if got, e := Set([]byte(src), []byte("2"), "child", ""); string(got) != `{"":1,"child":{"":2}}` || e != nil {
		t.Fatalf("nested creation: %s, %v", got, e)
	}
	calls := 0
	EachKey([]byte(src), func(i int, v []byte, typ ValueType, e error) {
		calls++
		if i != 0 || string(v) != "1" || typ != Number || e != nil {
			t.Fatalf("callback %d %s %v %v", i, v, typ, e)
		}
	}, []string{""}, []string{"child", ""})
	if calls != 1 {
		t.Fatalf("empty name produced %d callbacks", calls)
	}
}

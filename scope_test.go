package jsonparser

import (
	"bytes"
	"testing"
)

// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-114
func TestScopedArrayLookupPreservesObjectKeys(t *testing.T) {
	for _, key := range []string{"[tag]", "[0]", "[prefix"} {
		t.Run(key, func(t *testing.T) {
			path, err := CompilePath(`$.a."` + key + `"`)
			if err != nil {
				t.Fatal(err)
			}
			doc := []byte(`{"a":{"` + key + `":4,"keep":5},"b":[7]}`)
			got, _, _, err := path.Get(doc)
			if err != nil || string(got) != "4" {
				t.Errorf("Get = %s, %v", got, err)
			}
			updated, err := path.Set(doc, []byte("99"))
			if err != nil || string(updated) != `{"a":{"`+key+`":99,"keep":5},"b":[7]}` {
				t.Errorf("Set = %s, %v", updated, err)
			}
		})
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-034, SYS-REQ-010
// SYS-REQ-016:missing_path:negative
func TestScopedArrayLookupPreservesSiblings(t *testing.T) {
	const doc = `{"a":1,"b":[7]}`
	value, typ, offset, err := Get([]byte(doc), "a", "[0]")
	if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
		t.Errorf("Get = %s, %v, %d, %v", value, typ, offset, err)
	}
	got, found := DeleteFound([]byte(doc), "a", "[0]")
	if found || string(got) != doc {
		t.Errorf("DeleteFound = %s, %v", got, found)
	}
	updated, err := Set([]byte(doc), []byte("99"), "a", "[0]")
	// The established scalar replacement policy must leave b untouched.
	if err != nil || string(updated) != `{"a":[99],"b":[7]}` {
		t.Errorf("Set = %s, %v", updated, err)
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-114
func TestDeleteBracketKeysByParent(t *testing.T) {
	for _, tc := range []struct {
		name, doc, path, want string
		found                 bool
	}{
		{"only", `{"a":{"[tag]":4}}`, `$.a."[tag]"`, `{"a":{}}`, true},
		{"first", " \n" + `{"[0]":1,"keep":2}`, `$."[0]"`, " \n" + `{"keep":2}`, true},
		{"middle", `{"a":{"x":1,"[prefix":2,"y":3}}`, `$.a."[prefix"`, `{"a":{"x":1,"y":3}}`, true},
		{"last", `[{"keep":1,"\u005b0]":2},3]`, `$[0]."[0]"`, `[{"keep":1},3]`, true},
		{"missing", `{"a":{"keep":1},"b":[7]}`, `$.a."[0]"`, `{"a":{"keep":1},"b":[7]}`, false},
		{"array", `{"a":[1,2],"keep":3}`, `$.a[0]`, `{"a":[2],"keep":3}`, true},
		{"nested array", `[[1,2],[3,4]]`, `$[1][1]`, `[[1,2],[3]]`, true},
		{"root array", " \n[1,2]", `$[0]`, " \n[2]", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, err := CompilePath(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			data := []byte(tc.doc)
			got, found := DeleteFound(data, path.Parts()...)
			if found != tc.found || string(got) != tc.want {
				t.Errorf("DeleteFound = %s, %v, want %s, %v", got, found, tc.want, tc.found)
			}
			if got := path.Delete(data); string(got) != tc.want {
				t.Errorf("compiled Delete = %s, want %s", got, tc.want)
			}
			if string(data) != tc.doc {
				t.Errorf("input mutated to %s", data)
			}
		})
	}
}

// Verifies: SYS-REQ-033, SYS-REQ-115
func TestLenientDeleteBracketKey(t *testing.T) {
	if got := Lenient.Delete([]byte(`{'a':{'[0]':1,'keep':2}}`), "a", "[0]"); string(got) != `{'a':{'keep':2}}` {
		t.Errorf("Lenient.Delete = %s", got)
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-010, SYS-REQ-033
func TestDeleteArrayInDuplicateMember(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{`{"a":1,"a":[7]}`, `{"a":1,"a":[]}`},
		{`{"a":{},"a":[7,8],"b":9}`, `{"a":{},"a":[8],"b":9}`},
		{`{"a":[7],"a":[8]}`, `{"a":[],"a":[8]}`},
		{`{"a":{"[0]" : 7,"keep":1},"a":[8]}`, `{"a":{"keep":1},"a":[8]}`},
	} {
		data := []byte(tc.doc)
		if v, _, _, err := Get(data, "a", "[0]"); err != nil || string(v) != "7" {
			t.Fatalf("Get(%s) = %s, %v", data, v, err)
		}
		if got, found := DeleteFound(data, "a", "[0]"); !found || string(got) != tc.want {
			t.Errorf("DeleteFound(%s) = %s, %v, want %s, true", data, got, found, tc.want)
		}
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-021, SYS-REQ-022, SYS-REQ-023, SYS-REQ-047, SYS-REQ-116
// SYS-REQ-016:missing_path:negative
func TestArrayIndexLookupContinuesPastDuplicateMember(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		path      []string
		want      string
		wantType  ValueType
	}{
		{"literal index before array", `{"a":{"[0]":0},"a":[{"c":1}]}`, []string{"a", "[0]", "c"}, "1", Number},
		{"escaped index and second parent", `{"x":{"a":{"\u005b0]":"old"},"a":[{"c":2}]}}`, []string{"x", "a", "[0]", "c"}, "2", Number},
		{"two levels before array", `{"a":{"b":{"[0]":false}},"a":{"b":[{"c":3}]}}`, []string{"a", "b", "[0]", "c"}, "3", Number},
		{"earlier complete array", `{"a":{"[0]":0},"a":[{"c":1}],"a":{"[0]":{"c":2}}}`, []string{"a", "[0]", "c"}, "1", Number},
		{"scalar before repeated object", `{"a":{"b":{"c":false}},"a":{"b":{"c":{"d":3}}}}`, []string{"a", "b", "c", "d"}, "3", Number},
		{"index past short first member", `{"token":[],"token":["s3cret"]}`, []string{"token", "[0]"}, "s3cret", String},
		{"index past shorter first member", `{"a":[1],"a":[1,2]}`, []string{"a", "[1]"}, "2", Number},
		{"key under indexed element", `{"a":[{"x":1}],"a":[{"b":2}]}`, []string{"a", "[0]", "b"}, "2", Number},
		{"index under indexed element", `{"a":[[1]],"a":[["x",9]]}`, []string{"a", "[0]", "[1]"}, "9", Number},
		{"intervening member", `{"a":[1],"b":2,"a":[1,2]}`, []string{"a", "[1]"}, "2", Number},
		{"literal key after array member", `{"a":[1],"a":{"[x]":5}}`, []string{"a", "[x]"}, "5", Number},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.doc)
			got, typ, _, err := Get(data, tc.path...)
			if err != nil || typ != tc.wantType || string(got) != tc.want {
				t.Errorf("Get = %s, %v, %v, want %s, %v", got, typ, err, tc.want, tc.wantType)
			}
			calls := 0
			EachKey(data, func(i int, v []byte, k ValueType, e error) {
				calls++
				if i != 0 || string(v) != tc.want || k != tc.wantType || e != nil {
					t.Errorf("EachKey callback %d: %q, %v, %v", i, v, k, e)
				}
			}, tc.path)
			if calls != 1 {
				t.Errorf("EachKey delivered %d callbacks", calls)
			}
			// The streaming parser resolves the same path; the two must agree.
			rp := NewReaderParser(bytes.NewReader(data))
			streamed, streamType, err := rp.Get(tc.path...)
			if err != nil || streamType != typ || string(streamed) != string(got) {
				t.Errorf("ReaderParser.Get = %s, %v, %v, want %s, %v", streamed, streamType, err, got, typ)
			}
		})
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-023, SYS-REQ-047
// SYS-REQ-023:missing_path:negative
func TestArrayIndexLookupStillMissesWhenAbsent(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		path      []string
	}{
		{"out of bounds", `{"a":[1]}`, []string{"a", "[5]"}},
		{"out of bounds in every member", `{"a":[1],"a":[2]}`, []string{"a", "[1]"}},
		{"negative index", `{"a":[1,2]}`, []string{"a", "[-1]"}},
		{"malformed index", `{"a":[1,2]}`, []string{"a", "[x]"}},
		{"key missing under element", `{"a":[{"x":1}],"a":[{"y":2}]}`, []string{"a", "[0]", "b"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, typ, offset, err := Get([]byte(tc.doc), tc.path...)
			if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
				t.Errorf("Get = %s, %v, %d, %v", value, typ, offset, err)
			}
		})
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-010
func TestMutateArrayIndexInLaterDuplicateMember(t *testing.T) {
	const doc = `{"token":[],"token":["s3cret"]}`

	got, found := DeleteFound([]byte(doc), "token", "[0]")
	if !found || string(got) != `{"token":[],"token":[]}` {
		t.Errorf("DeleteFound = %s, %v", got, found)
	}

	updated, err := Set([]byte(doc), []byte(`"redacted"`), "token", "[0]")
	if err != nil || string(updated) != `{"token":[],"token":["redacted"]}` {
		t.Errorf("Set = %s, %v", updated, err)
	}
}

// A map decoder would silently collapse repeated names. Each fixture instead
// specifies the exact occurrence to change and the siblings to preserve.
// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-010, SYS-REQ-033, SYS-REQ-024
func TestFirstCompletePathAcrossDuplicateParents(t *testing.T) {
	for _, tc := range []struct {
		name, doc        string
		path             []string
		updated, deleted string
	}{
		{"literal index before array", `{"a":{"[0]":0},"a":[{"c":1}]}`, []string{"a", "[0]", "c"},
			`{"a":{"[0]":0},"a":[{"c":9}]}`, `{"a":{"[0]":0},"a":[{}]}`},
		{"two levels before array", `{"a":{"b":{"[0]":false}},"a":{"b":[{"c":3}]}}`, []string{"a", "b", "[0]", "c"},
			`{"a":{"b":{"[0]":false}},"a":{"b":[{"c":9}]}}`, `{"a":{"b":{"[0]":false}},"a":{"b":[{}]}}`},
		{"earlier complete array", `{"a":{"[0]":0},"a":[{"c":1}],"a":{"[0]":{"c":2}}}`, []string{"a", "[0]", "c"},
			`{"a":{"[0]":0},"a":[{"c":9}],"a":{"[0]":{"c":2}}}`, `{"a":{"[0]":0},"a":[{}],"a":{"[0]":{"c":2}}}`},
		{"array element", `{"a":[{"x":1}],"a":[{"b":2}]}`, []string{"a", "[0]", "b"},
			`{"a":[{"x":1}],"a":[{"b":9}]}`, `{"a":[{"x":1}],"a":[{}]}`},
		{"object", `{"a":{},"a":{"b":2,"x":1},"a":{"b":3}}`, []string{"a", "b"},
			`{"a":{},"a":{"b":9,"x":1},"a":{"b":3}}`, `{"a":{},"a":{"x":1},"a":{"b":3}}`},
		{"nested escaped names", `[[{"a":{"b":1},"\u0061":{"b":2}}]]`, []string{"[0]", "[0]", "a", "b"},
			`[[{"a":{"b":9},"\u0061":{"b":2}}]]`, `[[{"a":{},"\u0061":{"b":2}}]]`},
		{"bracket name", `{"a":[],"a":{"x":1,"\u005b1]":2}}`, []string{"a", "[1]"},
			`{"a":[],"a":{"x":1,"\u005b1]":9}}`, `{"a":[],"a":{"x":1}}`},
		{"inner arrays", `{"a":[[]],"a":[[{"x":1,"b":2}]]}`, []string{"a", "[0]", "[0]", "b"},
			`{"a":[[]],"a":[[{"x":1,"b":9}]]}`, `{"a":[[]],"a":[[{"x":1}]]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := []byte(tc.doc)
			got, err := Set(doc, []byte("9"), tc.path...)
			if err != nil || string(got) != tc.updated {
				t.Errorf("Set = %s, %v, want %s", got, err, tc.updated)
			}
			got, found := DeleteFound(doc, tc.path...)
			if !found || string(got) != tc.deleted {
				t.Errorf("DeleteFound = %s, %v, want %s", got, found, tc.deleted)
			}
			if string(doc) != tc.doc {
				t.Errorf("input mutated to %s", doc)
			}
		})
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-010, SYS-REQ-016, SYS-REQ-033, SYS-REQ-116
func TestDuplicateMemberRestoresOnlyEnclosingPath(t *testing.T) {
	// A map would erase the duplicates. Keep the original byte layout in
	// the oracle and vary the member that ends the unsuccessful first path.
	for _, prefix := range []string{`"[0]"`, `"\u005b0]"`} {
		for _, leaf := range []string{"0", "false", "null", `""`, `"x"`, "[]", "{}"} {
			for _, sibling := range []string{"", `,"other":[{"c":8}]`} {
				left := `{"root":{"a":{` + prefix + ":" + leaf + "}" + sibling
				path := []string{"root", "a", "[0]", "c"}
				absent := []byte(left + `}}`)
				if _, _, _, err := Get(absent, path...); err != KeyPathNotFoundError {
					t.Fatalf("%s: incomplete path returned %v", absent, err)
				}
				before := left + `,"\u0061":[{`
				after := `}],"a":[{"c":3}]}}`
				doc := []byte(before + `"c":2` + after)
				wantEnd := len(before) + len(`"c":2`)
				if v, k, end, err := Get(doc, path...); err != nil || string(v) != "2" || k != Number || end != wantEnd {
					t.Fatalf("%s: got %q, %v, %d, %v, want 2 at end %d", doc, v, k, end, err, wantEnd)
				}
				if v, k, err := NewReaderParser(bytes.NewReader(doc), Config{MaxBufferSize: 1}).Get(path...); err != nil || k != Number || string(v) != "2" {
					t.Fatalf("%s: stream got %q, %v, %v", doc, v, k, err)
				}
				if out, err := Set(doc, []byte("4"), path...); err != nil || string(out) != before+`"c":4`+after {
					t.Fatalf("%s: replacement %q, %v", doc, out, err)
				}
				if out, found := DeleteFound(doc, path...); !found || string(out) != before+after {
					t.Fatalf("%s: deletion %q, %t", doc, out, found)
				}
			}
		}
	}
}

// A duplicate name selects an occurrence. Reversing two different values
// must change the result. Repeating a value must keep the first end offset.
//
// Verifies: SYS-REQ-001
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestOrderedMemberSelection(t *testing.T) {
	for _, firstKey := range []string{`"a"`, `"\u0061"`} {
		for _, first := range []string{"false", "true"} {
			for _, second := range []string{"false", "true"} {
				prefix := "{" + firstKey + ": " + first
				doc := []byte(prefix + `, "a": ` + second + "}")
				raw, typ, end, err := Get(doc, "a")
				if err != nil || typ != Boolean || string(raw) != first || end != len(prefix) || cap(raw) != len(raw) {
					t.Errorf("Get(%s) = %q, %v, %d, %v with capacity %d, want first token %s ending at %d",
						doc, raw, typ, end, err, cap(raw), first, len(prefix))
				}
				got, err := GetBoolean(doc, "a")
				if err != nil || got != (first == "true") {
					t.Errorf("GetBoolean(%s) = %v, %v, want %s", doc, got, err, first)
				}
				stream := NewReaderParser(bytes.NewReader(doc), Config{MaxBufferSize: 1})
				value, kind, err := stream.Get("a")
				if err != nil || kind != Boolean || string(value) != first {
					t.Errorf("one-byte reader on %s returned %q, %v, %v, want %s", doc, value, kind, err, first)
				}
			}
		}
	}
}

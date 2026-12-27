package apitest

import (
	"bytes"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-114
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestScopedArrayLookupPreservesObjectKeys(t *testing.T) {
	for _, key := range []string{"[tag]", "[0]", "[prefix"} {
		t.Run(key, func(t *testing.T) {
			path, err := jp.CompilePath(`$.a."` + key + `"`)
			if err != nil {
				t.Fatal(err)
			}
			doc := []byte(`{"a":{"` + key + `":4,"keep":5},"b":[7]}`)
			if parts := path.Parts(); len(parts) != 2 || parts[0] != "a" || parts[1] != key {
				t.Fatalf("wrong compiled components %q", parts)
			}
			got, k, end, err := path.Get(doc)
			if err != nil || string(got) != "4" || k != jp.Number || end != bytes.IndexByte(doc, '4')+1 || cap(got) != len(got) {
				t.Errorf("Get = %s, %v", got, err)
			}
			if raw, typ, offset, e := jp.Get(doc, "a", key); e != nil || typ != k || !bytes.Equal(raw, got) || offset != end || cap(raw) != len(raw) {
				t.Fatalf("direct lookup returned %s, %v, %d, %v", raw, typ, offset, e)
			}
			updated, err := path.Set(doc, []byte("99"))
			if err != nil || string(updated) != `{"a":{"`+key+`":99,"keep":5},"b":[7]}` {
				t.Errorf("Set = %s, %v", updated, err)
			}
		})
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-021, SYS-REQ-022, SYS-REQ-023, SYS-REQ-047, SYS-REQ-116
// SYS-REQ-016:missing_path:negative
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-021: array_index_is_in_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_value_from_in_bounds_array_index=T => TRUE
// MCDC SYS-REQ-022: array_index_segment_is_valid=F, path_segment_is_array_index=T, returns_invalid_array_index_not_found=T => TRUE
// MCDC SYS-REQ-023: array_index_is_out_of_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_oob_array_index_not_found=T => TRUE
// MCDC SYS-REQ-047: path_segment_is_negative_array_index=T, returns_not_found_for_negative_array_index=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestArrayIndexLookupContinuesPastDuplicateMember(t *testing.T) {
	// Exhaust both candidate arrays before reporting a miss. Malformed
	// selectors would be literal names only if a parent were an object.
	for _, key := range []string{"[2]", "[x]", "[-1]"} {
		data := []byte(`{"a":[],"a":[1,2],"unrelated":[3,4,5]}`)
		if v, typ, off, err := jp.Get(data, "a", key); v != nil || typ != jp.NotExist || off != -1 || err != jp.KeyPathNotFoundError {
			t.Fatalf("miss for %s = %q, %v, %d, %v", key, v, typ, off, err)
		}
	}
	for _, tc := range []struct {
		name, doc string
		path      []string
		want      string
		wantType  jp.ValueType
	}{
		{"literal index before array", `{"a":{"[0]":0},"a":[{"c":1}]}`, []string{"a", "[0]", "c"}, "1", jp.Number},
		{"escaped index and second parent", `{"x":{"a":{"\u005b0]":"old"},"a":[{"c":2}]}}`, []string{"x", "a", "[0]", "c"}, "2", jp.Number},
		{"two levels before array", `{"a":{"b":{"[0]":false}},"a":{"b":[{"c":3}]}}`, []string{"a", "b", "[0]", "c"}, "3", jp.Number},
		{"earlier complete array", `{"a":{"[0]":0},"a":[{"c":1}],"a":{"[0]":{"c":2}}}`, []string{"a", "[0]", "c"}, "1", jp.Number},
		{"scalar before repeated object", `{"a":{"b":{"c":false}},"a":{"b":{"c":{"d":3}}}}`, []string{"a", "b", "c", "d"}, "3", jp.Number},
		{"index past short first member", `{"token":[],"token":["s3cret"]}`, []string{"token", "[0]"}, "s3cret", jp.String},
		{"index past shorter first member", `{"a":[1],"a":[1,2]}`, []string{"a", "[1]"}, "2", jp.Number},
		{"key under indexed element", `{"a":[{"x":1}],"a":[{"b":2}]}`, []string{"a", "[0]", "b"}, "2", jp.Number},
		{"index under indexed element", `{"a":[[1]],"a":[["x",9]]}`, []string{"a", "[0]", "[1]"}, "9", jp.Number},
		{"intervening member", `{"a":[1],"b":2,"a":[1,2]}`, []string{"a", "[1]"}, "2", jp.Number},
		{"literal key after array member", `{"a":[1],"a":{"[x]":5}}`, []string{"a", "[x]"}, "5", jp.Number},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.doc)
			got, typ, end, err := jp.Get(data, tc.path...)
			token := tc.want
			if tc.wantType == jp.String {
				token = `"` + token + `"`
			}
			if err != nil || typ != tc.wantType || string(got) != tc.want || cap(got) != len(got) || end < len(token) || end > len(data) || string(data[end-len(token):end]) != token {
				t.Errorf("Get = %s, %v, %v, want %s, %v", got, typ, err, tc.want, tc.wantType)
			}
			calls := 0
			jp.EachKey(data, func(i int, v []byte, k jp.ValueType, e error) {
				calls++
				if i != 0 || string(v) != tc.want || k != tc.wantType || e != nil {
					t.Errorf("EachKey callback %d: %q, %v, %v", i, v, k, e)
				}
			}, tc.path)
			if calls != 1 {
				t.Errorf("EachKey delivered %d callbacks", calls)
			}
			// The streaming parser resolves the same path; the two must agree.
			source := bytes.NewReader(data)
			rp := jp.NewReaderParser(source, jp.Config{MaxBufferSize: 1})
			streamed, streamType, err := rp.Get(tc.path...)
			if err != nil || streamType != typ || string(streamed) != string(got) {
				t.Errorf("ReaderParser.Get = %s, %v, %v, want %s, %v", streamed, streamType, err, got, typ)
			}
			if tc.name == "earlier complete array" && source.Len() == 0 {
				t.Fatal("reader consumed the later duplicate after a complete match")
			}
		})
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-023, SYS-REQ-047
// SYS-REQ-023:missing_path:negative
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-023: array_index_is_out_of_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_oob_array_index_not_found=T => TRUE
// MCDC SYS-REQ-047: path_segment_is_negative_array_index=T, returns_not_found_for_negative_array_index=T => TRUE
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
			value, typ, offset, err := jp.Get([]byte(tc.doc), tc.path...)
			if value != nil || typ != jp.NotExist || offset != -1 || err != jp.KeyPathNotFoundError {
				t.Errorf("Get = %s, %v, %d, %v", value, typ, offset, err)
			}
		})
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
				raw, typ, end, err := jp.Get(doc, "a")
				if err != nil || typ != jp.Boolean || string(raw) != first || end != len(prefix) || cap(raw) != len(raw) {
					t.Errorf("Get(%s) = %q, %v, %d, %v with capacity %d, want first token %s ending at %d",
						doc, raw, typ, end, err, cap(raw), first, len(prefix))
				}
				got, err := jp.GetBoolean(doc, "a")
				if err != nil || got != (first == "true") {
					t.Errorf("GetBoolean(%s) = %v, %v, want %s", doc, got, err, first)
				}
				stream := jp.NewReaderParser(bytes.NewReader(doc), jp.Config{MaxBufferSize: 1})
				value, kind, err := stream.Get("a")
				if err != nil || kind != jp.Boolean || string(value) != first {
					t.Errorf("one-byte reader on %s returned %q, %v, %v, want %s", doc, value, kind, err, first)
				}
			}
		}
	}
}

// A suffix miss must unwind every indexed scope before trying the next
// duplicate parent. The first complete match fixes the edit location too.
// Verifies: SYS-REQ-089, SYS-REQ-001, SYS-REQ-033
// MCDC SYS-REQ-089: get_handles_deep_nesting_safely=T, get_input_is_deeply_nested=T => TRUE
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// reqproof:proptest parser.scanKeyScope, parser.walkArray
func TestIndexedScopeUnwindsToDuplicateParent(t *testing.T) {
	for _, depth := range []int{1, 2, 3, 4, 5, 8, 16, 32, 63, 64, 65, 128} {
		open, close := strings.Repeat("[", depth), strings.Repeat("]", depth)
		path := []string{"items"}
		for i := 0; i < depth; i++ {
			path = append(path, "[0]")
		}
		path = append(path, "id")
		prefix := `{"items":` + open + `{"other":0}` + close + `,"items":` + open + `{"keep":1`
		suffix := `}` + close + `,"items":` + open + `{"id":3}` + close + `}`
		const member = `,"id":"雪"`
		doc := []byte(prefix + member + suffix)
		if v, typ, end, err := jp.Get(doc, path...); err != nil || string(v) != "雪" || cap(v) != len(v) || typ != jp.String || end != len(prefix)+len(member) {
			t.Fatalf("Get returned %q, %v, %d, %v", v, typ, end, err)
		}
		if out, err := jp.Set(doc, []byte("7"), path...); err != nil || string(out) != prefix+`,"id":7`+suffix {
			t.Fatalf("Set changed the wrong member: %s, %v", out, err)
		}
		if out, found := jp.DeleteFound(doc, path...); !found || string(out) != prefix+suffix || string(doc) != prefix+member+suffix {
			t.Fatalf("DeleteFound changed the wrong member: %s, %t", out, found)
		}
	}
}

// Verifies: SYS-REQ-051
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestIndexedScopeUnfinishedParent(t *testing.T) {
	const src = `[{"x":1},`
	doc := []byte(src)
	if v, _, _, err := jp.Get(doc, "[0]", "x"); err != nil || string(v) != "1" {
		t.Fatalf("complete child = %q, %v", v, err)
	}
	if v, _, _, err := jp.Get(doc, "[0]", "absent"); v != nil || err != jp.KeyPathNotFoundError {
		t.Fatalf("incomplete parent miss = %q, %v", v, err)
	}
	if out, err := jp.Set(doc, []byte("2"), "[0]", "x"); out != nil || err != jp.MalformedArrayError || string(doc) != src {
		t.Fatalf("edit without parent close returned %s, %v", out, err)
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-024
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
func TestDeleteFoundLiteralBackslash(t *testing.T) {
	const doc = `{"\"q":1,"keep":0,"a\\b":2}`
	data := []byte(doc)
	if v, k, _, e := jp.Get(data, `a\b`); e != nil || string(v) != "2" || k != jp.Number {
		t.Fatalf("escaped name: %q, %v, %v", v, k, e)
	}
	got, found := jp.DeleteFound(data, `a\b`)
	if string(data) != doc {
		t.Fatalf("changed original: %s", data)
	}
	if !found || string(got) != `{"\"q":1,"keep":0}` {
		t.Fatalf("DeleteFound = %s, %v", got, found)
	}
	if again, found := jp.DeleteFound(got, `a\b`); found || string(again) != string(got) {
		t.Fatalf("second DeleteFound = %s, %v", again, found)
	}
}

// Verifies: SYS-REQ-026
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
func TestSelectedCompositeKeepsBestEffortLookup(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
		want string
		typ  jp.ValueType
	}{
		{`[{"x":1}] trailing`, nil, `[{"x":1}]`, jp.Array},
		{`{"ok":{"a":[2]},"bad":[}`, []string{"ok"}, `{"a":[2]}`, jp.Object},
		{`{"bad":[{"x":1],"ok":[2]}`, []string{"ok"}, `[2]`, jp.Array},
		{`[{"bad":[1}, {"ok":[2]}]`, []string{"[1]"}, `{"ok":[2]}`, jp.Object},
		{`[{"ok":[2],"bad":[1}]`, []string{"[0]", "ok"}, `[2]`, jp.Array},
		{`[{"ok":[2]}`, []string{"[0]"}, `{"ok":[2]}`, jp.Object},
	} {
		v, typ, end, err := jp.Get([]byte(tc.doc), tc.path...)
		if string(v) != tc.want || cap(v) != len(v) || typ != tc.typ || end != strings.Index(tc.doc, tc.want)+len(tc.want) || err != nil {
			t.Fatalf("Get(%s, %v) = %q, %v, %d, %v", tc.doc, tc.path, v, typ, end, err)
		}
	}
}

// Verifies: SYS-REQ-089
// MCDC SYS-REQ-089: get_handles_deep_nesting_safely=T, get_input_is_deeply_nested=T => TRUE
// reqproof:proptest parser.scanBlock
func TestSelectedCompositeQuotedAndDeep(t *testing.T) {
	tokens := []string{
		`[{"s":"}\"[}]"}]`,
		`{'s':['}]']}`,
	}
	for depth := 1; depth <= 80; depth++ {
		tokens = append(tokens, strings.Repeat(`[{"x":`, depth)+"0"+strings.Repeat("}]", depth))
	}
	for _, token := range tokens {
		v, _, end, err := jp.Lenient.Get([]byte(token + "[]"))
		if string(v) != token || end != len(token) || err != nil {
			t.Fatalf("quoted or nested token %s = %q, %d, %v", token, v, end, err)
		}
	}
}

// Verifies: SYS-REQ-052
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
func TestSelectedCompositeIteratorRejectsDamagedElement(t *testing.T) {
	calls := 0
	_, err := jp.ArrayEach([]byte(`[ {"bad":[1},2]`), func(v []byte, typ jp.ValueType, off int, err error) {
		calls++
		if v != nil || typ != jp.Object || off != 2 || err != jp.MalformedObjectError {
			t.Fatalf("bad element callback = %q, %v, %d, %v", v, typ, off, err)
		}
	})
	if calls != 1 || err != jp.MalformedObjectError {
		t.Fatalf("array iteration = %d callbacks, %v", calls, err)
	}
}

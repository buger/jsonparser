package jsonparser

import (
	"bytes"
	"strings"
	"testing"
)

// Confirm both deletion APIs agree on the target and leave even spare
// capacity untouched. A missing path must preserve every input byte.
func checkScopedDeletion(t *testing.T, doc, want string, removed bool, path ...string) {
	t.Helper()
	source := []byte(doc + "spare")
	data := source[:len(doc)]
	if out := Delete(data, path...); string(out) != want || string(source) != doc+"spare" {
		t.Fatalf("Delete(%s, %q) = %q, source %q", doc, path, out, source)
	}
	if out, found := DeleteFound(data, path...); found != removed || string(out) != want || string(source) != doc+"spare" {
		t.Fatalf("DeleteFound(%s, %q) = %q, %t, source %q", doc, path, out, found, source)
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-114
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestScopedArrayLookupPreservesObjectKeys(t *testing.T) {
	for _, key := range []string{"[tag]", "[0]", "[prefix"} {
		t.Run(key, func(t *testing.T) {
			path, err := CompilePath(`$.a."` + key + `"`)
			if err != nil {
				t.Fatal(err)
			}
			doc := []byte(`{"a":{"` + key + `":4,"keep":5},"b":[7]}`)
			if parts := path.Parts(); len(parts) != 2 || parts[0] != "a" || parts[1] != key {
				t.Fatalf("wrong compiled components %q", parts)
			}
			got, k, end, err := path.Get(doc)
			if err != nil || string(got) != "4" || k != Number || end != bytes.IndexByte(doc, '4')+1 || cap(got) != len(got) {
				t.Errorf("Get = %s, %v", got, err)
			}
			if raw, typ, offset, e := Get(doc, "a", key); e != nil || typ != k || !bytes.Equal(raw, got) || offset != end || cap(raw) != len(raw) {
				t.Fatalf("direct lookup returned %s, %v, %d, %v", raw, typ, offset, e)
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
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestScopedArrayLookupPreservesSiblings(t *testing.T) {
	const doc = `{"a":1,"b":[7]}`
	checkScopedDeletion(t, doc, doc, false, "a", "[0]")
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
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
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
			checkScopedDeletion(t, tc.doc, tc.want, tc.found, path.Parts()...)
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
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestLenientDeleteBracketKey(t *testing.T) {
	if got := Lenient.Delete([]byte(`{'a':{'[0]':1,'keep':2}}`), "a", "[0]"); string(got) != `{'a':{'keep':2}}` {
		t.Errorf("Lenient.Delete = %s", got)
	}
	const quoted = `{'a':{'[0]':1,'keep':'two'}}`
	out := Lenient.Delete([]byte(quoted), "a", "[0]")
	if got, err := Lenient.GetString(out, "a", "keep"); got != "two" || err != nil {
		t.Fatalf("surviving member = %q, %v", got, err)
	}
	if _, err := GetString(out, "a", "keep"); err == nil {
		t.Fatal("strict getter accepted single quotes")
	}
	checkScopedDeletion(t, `{"a":{"[0]":1,"keep":"two"}}`, `{"a":{"keep":"two"}}`, true, "a", "[0]")
}

// Verifies: SYS-REQ-001, SYS-REQ-010, SYS-REQ-033
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
func TestDeleteArrayInDuplicateMember(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{`{"a":1,"a":[7]}`, `{"a":1,"a":[]}`},
		{`{"a":{},"a":[7,8],"b":9}`, `{"a":{},"a":[8],"b":9}`},
		{`{"a":[7],"a":[8]}`, `{"a":[],"a":[8]}`},
		{`{"a":{"[0]" : 7,"keep":1},"a":[8]}`, `{"a":{"keep":1},"a":[8]}`},
	} {
		data := []byte(tc.doc)
		if got, typ, end, err := Get(data, "a", "[0]"); err != nil || typ != Number || string(got) != "7" || cap(got) != len(got) || end != bytes.IndexByte(data, '7')+1 {
			t.Fatalf("selected element in %s = %q, %v, %d, %v", data, got, typ, end, err)
		}
		checkScopedDeletion(t, tc.doc, tc.want, true, "a", "[0]")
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
		if v, typ, off, err := Get(data, "a", key); v != nil || typ != NotExist || off != -1 || err != KeyPathNotFoundError {
			t.Fatalf("miss for %s = %q, %v, %d, %v", key, v, typ, off, err)
		}
	}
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
			got, typ, end, err := Get(data, tc.path...)
			token := tc.want
			if tc.wantType == String {
				token = `"` + token + `"`
			}
			if err != nil || typ != tc.wantType || string(got) != tc.want || cap(got) != len(got) || end < len(token) || end > len(data) || string(data[end-len(token):end]) != token {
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
			source := bytes.NewReader(data)
			rp := NewReaderParser(source, Config{MaxBufferSize: 1})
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
			value, typ, offset, err := Get([]byte(tc.doc), tc.path...)
			if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
				t.Errorf("Get = %s, %v, %d, %v", value, typ, offset, err)
			}
		})
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-010
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestMutateArrayIndexInLaterDuplicateMember(t *testing.T) {
	const doc = `{"token":[],"token":["s3cret"]}`
	checkScopedDeletion(t, doc, `{"token":[],"token":[]}`, true, "token", "[0]")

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
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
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
			// Each expected replacement contains one new digit 9 in place
			// of a single original digit, exposing the exact selected offset.
			pos := bytes.IndexByte([]byte(tc.updated), '9')
			if v, typ, end, err := Get(doc, tc.path...); err != nil || typ != Number || end != pos+1 || cap(v) != len(v) || string(v) != tc.doc[pos:pos+1] {
				t.Fatalf("Get(%s) = %q, %v, %d, %v, want digit at %d", doc, v, typ, end, err, pos)
			}
			checkScopedDeletion(t, tc.doc, tc.deleted, true, tc.path...)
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
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestDuplicateMemberRestoresOnlyEnclosingPath(t *testing.T) {
	// A map would erase the duplicates. Keep the original byte layout in
	// the oracle and vary the member that ends the unsuccessful first path.
	for _, prefix := range []string{`"[0]"`, `"\u005b0]"`} {
		for _, leaf := range []string{"0", "false", "null", `""`, `"x"`, "[]", "{}"} {
			for _, sibling := range []string{"", `,"other":[{"c":8}]`} {
				left := `{"root":{"a":{` + prefix + ":" + leaf + "}" + sibling
				path := []string{"root", "a", "[0]", "c"}
				absent := []byte(left + `}}`)
				if v, k, end, err := Get(absent, path...); v != nil || k != NotExist || end != -1 || err != KeyPathNotFoundError {
					t.Fatalf("%s: incomplete path returned %v", absent, err)
				}
				before := left + `,"\u0061":[{`
				after := `}],"a":[{"c":3}]}}`
				doc := []byte(before + `"c":2` + after)
				wantEnd := len(before) + len(`"c":2`)
				if v, k, end, err := Get(doc, path...); err != nil || string(v) != "2" || k != Number || end != wantEnd || cap(v) != len(v) {
					t.Fatalf("%s: got %q, %v, %d, %v, want 2 at end %d", doc, v, k, end, err, wantEnd)
				}
				source := bytes.NewReader(doc)
				if v, k, err := NewReaderParser(source, Config{MaxBufferSize: 1}).Get(path...); err != nil || k != Number || string(v) != "2" || source.Len() == 0 {
					t.Fatalf("%s: stream got %q, %v, %v", doc, v, k, err)
				}
				if out, err := Set(doc, []byte("4"), path...); err != nil || string(out) != before+`"c":4`+after {
					t.Fatalf("%s: replacement %q, %v", doc, out, err)
				}
				checkScopedDeletion(t, string(doc), before+after, true, path...)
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
		if v, typ, end, err := Get(doc, path...); err != nil || string(v) != "雪" || cap(v) != len(v) || typ != String || end != len(prefix)+len(member) {
			t.Fatalf("Get returned %q, %v, %d, %v", v, typ, end, err)
		}
		if out, err := Set(doc, []byte("7"), path...); err != nil || string(out) != prefix+`,"id":7`+suffix {
			t.Fatalf("Set changed the wrong member: %s, %v", out, err)
		}
		if out, found := DeleteFound(doc, path...); !found || string(out) != prefix+suffix || string(doc) != prefix+member+suffix {
			t.Fatalf("DeleteFound changed the wrong member: %s, %t", out, found)
		}
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-021
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-021: array_index_is_in_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_value_from_in_bounds_array_index=T => TRUE
func TestIndexedScopeResumesWithinSelectedElement(t *testing.T) {
	const src = `[{"a":[{}],"a":[{"x":2}]},{"a":[{"y":3}]}]`
	doc := []byte(src)
	if offset, parent, err := searchKeyLocation(DefaultConfig, doc, nil, false); offset != 0 || parent != -1 || err != nil {
		t.Fatalf("root location = %d, %d, %v", offset, parent, err)
	}
	if v, typ, end, err := Get(doc, "[0]", "a", "[0]", "x"); err != nil || typ != Number || string(v) != "2" || end != strings.IndexByte(src, '2')+1 {
		t.Fatalf("inner duplicate = %q, %v, %d, %v", v, typ, end, err)
	}
	if v, typ, end, err := Get(doc, "[0]", "a", "[0]", "y"); v != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Fatalf("escaped selected element: %q, %v, %d, %v", v, typ, end, err)
	}
}

// Verifies: SYS-REQ-051
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestIndexedScopeUnfinishedParent(t *testing.T) {
	const src = `[{"x":1},`
	doc := []byte(src)
	if v, _, _, err := Get(doc, "[0]", "x"); err != nil || string(v) != "1" {
		t.Fatalf("complete child = %q, %v", v, err)
	}
	if v, _, _, err := Get(doc, "[0]", "absent"); v != nil || err != KeyPathNotFoundError {
		t.Fatalf("incomplete parent miss = %q, %v", v, err)
	}
	if out, err := Set(doc, []byte("2"), "[0]", "x"); out != nil || err != MalformedArrayError || string(doc) != src {
		t.Fatalf("edit without parent close returned %s, %v", out, err)
	}
}

// An unterminated child cannot contain another member of its parent.
// Verifies: SYS-REQ-010, SYS-REQ-035, SYS-REQ-046, SYS-REQ-056
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-046: blockEnd_returns_negative_one=T, caller_handles_blockEnd_sentinel=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteUnterminatedChild(t *testing.T) {
	for _, doc := range []string{`{"other":["test":1}`, `{"other":{"test":1`, `,{"test":1{}`} {
		if offset, err := findKeyStart([]byte(doc), "test"); offset != -1 || err != KeyPathNotFoundError {
			t.Errorf("findKeyStart(%q) = %d, %v", doc, offset, err)
		}
		data := []byte(doc)
		if got, found := DeleteFound(data, "test"); found || string(got) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%q) = %q, %v", doc, got, found)
		}
	}
	if v, _, _, err := Get([]byte(`{"other":{"test":1`), "other"); err != MalformedObjectError || v != nil {
		t.Fatalf("unclosed child: %q, %v", v, err)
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
	if v, k, _, e := Get(data, `a\b`); e != nil || string(v) != "2" || k != Number {
		t.Fatalf("escaped name: %q, %v, %v", v, k, e)
	}
	got, found := DeleteFound(data, `a\b`)
	if string(data) != doc {
		t.Fatalf("changed original: %s", data)
	}
	if !found || string(got) != `{"\"q":1,"keep":0}` {
		t.Fatalf("DeleteFound = %s, %v", got, found)
	}
	if again, found := DeleteFound(got, `a\b`); found || string(again) != string(got) {
		t.Fatalf("second DeleteFound = %s, %v", again, found)
	}
}

// Verifies: SYS-REQ-017, SYS-REQ-042
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=T, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=T => TRUE
// MCDC SYS-REQ-042: addressed_structure_is_unclosed=T, returns_error_for_truncated_mid_structure=T => TRUE
func TestSelectedCompositeRequiresNestedClosers(t *testing.T) {
	// The internal scanner must reject a close without a pending opener
	// as well as a different close from the one on the stack.
	for _, span := range []string{"]", "}", "[}", "{]"} {
		if end := scanBlock(DefaultConfig, []byte(span), '[', ']', true); end != -1 {
			t.Fatalf("unexpected close in %q ended a block at %d", span, end)
		}
	}
	for _, tc := range []struct {
		doc   string
		path  []string
		typ   ValueType
		start int
		want  error
	}{
		{`[{"x":1]`, nil, Array, 0, MalformedArrayError},
		{` {"x":[1}`, nil, Object, 1, MalformedObjectError},
		{`{"a": [{"x":1]}`, []string{"a"}, Array, 6, MalformedArrayError},
		{`{"a":{"x":[1}}`, []string{"a"}, Object, 5, MalformedObjectError},
		{`[0, {"x":[1}]`, []string{"[1]"}, Object, 4, MalformedObjectError},
		{`[{"x":[1}]]`, nil, Array, 0, MalformedArrayError},
	} {
		v, typ, end, err := Get([]byte(tc.doc), tc.path...)
		if v != nil || typ != tc.typ || end != tc.start || err != tc.want {
			t.Fatalf("Get(%s, %v) = %q, %v, %d, %v", tc.doc, tc.path, v, typ, end, err)
		}
	}
}

// Verifies: SYS-REQ-026
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
func TestSelectedCompositeKeepsBestEffortLookup(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
		want string
		typ  ValueType
	}{
		{`[{"x":1}] trailing`, nil, `[{"x":1}]`, Array},
		{`{"ok":{"a":[2]},"bad":[}`, []string{"ok"}, `{"a":[2]}`, Object},
		{`{"bad":[{"x":1],"ok":[2]}`, []string{"ok"}, `[2]`, Array},
		{`[{"bad":[1}, {"ok":[2]}]`, []string{"[1]"}, `{"ok":[2]}`, Object},
		{`[{"ok":[2],"bad":[1}]`, []string{"[0]", "ok"}, `[2]`, Array},
		{`[{"ok":[2]}`, []string{"[0]"}, `{"ok":[2]}`, Object},
	} {
		v, typ, end, err := Get([]byte(tc.doc), tc.path...)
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
		v, _, end, err := Lenient.Get([]byte(token + "[]"))
		if string(v) != token || end != len(token) || err != nil {
			t.Fatalf("quoted or nested token %s = %q, %d, %v", token, v, end, err)
		}
	}
}

// Verifies: SYS-REQ-052
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
func TestSelectedCompositeIteratorRejectsDamagedElement(t *testing.T) {
	calls := 0
	_, err := ArrayEach([]byte(`[ {"bad":[1},2]`), func(v []byte, typ ValueType, off int, err error) {
		calls++
		if v != nil || typ != Object || off != 2 || err != MalformedObjectError {
			t.Fatalf("bad element callback = %q, %v, %d, %v", v, typ, off, err)
		}
	})
	if calls != 1 || err != MalformedObjectError {
		t.Fatalf("array iteration = %d callbacks, %v", calls, err)
	}
}

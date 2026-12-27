package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestScopedMutationTreeOracle builds the input and each expected tree directly
// from Go containers. Reading a mutation back through Get alone could confirm
// the wrong sibling if the lookup and mutation share a traversal bug.
//
// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-009, SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-110
// SYS-REQ-016:missing_path:nominal
// SYS-REQ-034:missing_path:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestScopedMutationTreeOracle(t *testing.T) {
	type object = map[string]interface{}
	type array = []interface{}
	replacement := object{"new": array{true, 9}}
	keep := array{json.Number("9007199254740993"), "unchanged"}

	// Cross every leaf shape with root, object, and array-of-object paths.
	// The outer siblings carry plausible matches at the wrong depth.
	for _, scope := range []struct {
		prefix []string
		wrap   func(interface{}) interface{}
	}{
		{nil, func(v interface{}) interface{} { return v }},
		{[]string{"[0]"}, func(v interface{}) interface{} {
			return object{"[0]": v, "a": array{73}, "z": keep}
		}},
		{[]string{"[1]", `a\b`}, func(v interface{}) interface{} {
			return array{object{`a\b`: keep}, object{`a\b`: v, "z": array{74}}, keep}
		}},
	} {
		check := func(before, afterSet, afterDelete interface{}, suffix ...string) {
			t.Helper()
			path := append(scope.prefix, suffix...)
			t.Run(fmt.Sprintf("%q", path), func(t *testing.T) {
				checkScopedTree(t, path, scope.wrap(before), scope.wrap(afterSet), scope.wrap(afterDelete), replacement)
			})
		}

		// An escaped key before the target catches accidental reuse of a
		// scratch buffer when matching a literal backslash (PR #293).
		for _, key := range []string{"[0]", "[tag]", "[prefix", "a.b", `a\b`, `x"y`, "x\ny", "北京"} {
			member := func(value interface{}) object {
				return object{`"q`: 1, "Z": keep, key: value, "z": array{71, 72}}
			}
			check(member("old"), member(replacement), object{`"q`: 1, "Z": keep, "z": array{71, 72}}, key)
		}

		// A missing index below a scalar must never select a sibling's
		// array (PR #300). Set builds the array at the requested member.
		member := func(v interface{}) object {
			return object{"a": v, "b": array{71, 72}, "keep": keep}
		}
		for _, scalar := range []interface{}{nil, false, 1, "[7]"} {
			for _, idx := range []string{"[0]", "[1]"} {
				check(member(scalar), member(array{replacement}), member(scalar), "a", idx)
			}
		}
		check(member(array{3, 410, 5}), member(array{3, replacement, 5}), member(array{3, 5}), "a", "[1]")
		check(member(array{nil, 4}), member(array{replacement, 4}), member(array{4}), "a", "[0]")
		check(member(array{3, 4}), member(array{3, 4, replacement}), member(array{3, 4}), "a", "[99]")
		// Newly created names sort after the existing member so the
		// expected tree also checks insertion order at every scope.
		missing := member(object{"A": keep})
		for _, key := range []string{"new", `x"y`, "x\ny", `x\y`, "[*]", "[typescript]"} {
			check(missing, member(object{"A": keep, key: replacement}), missing, "a", key)
		}
		check(missing, member(array{replacement}), missing, "a", "[0]")
	}
}

func checkScopedTree(t *testing.T, path []string, before, afterSet, afterDelete, replacement interface{}) {
	t.Helper()
	encode := func(v interface{}) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// Include surrounding and interior whitespace. Missing deletions
	// preserve these bytes exactly, even when re-encoding would be valid.
	var spaced bytes.Buffer
	spaced.WriteByte('\n')
	if err := json.Indent(&spaced, encode(before), "", "  "); err != nil {
		t.Fatal(err)
	}
	spaced.WriteByte('\t')
	doc := spaced.Bytes()
	want, exists := oraclePathLookup(before, path)
	checkOutput := func(op string, got []byte, expected interface{}) {
		t.Helper()
		// Compact instead of decoding into a map. This checks the order
		// of surviving members, duplicate insertions and exact integer
		// values. The one newly inserted member sorts last in its object.
		var compact bytes.Buffer
		if json.Compact(&compact, got) != nil || !bytes.Equal(compact.Bytes(), encode(expected)) {
			t.Fatalf("%s(%s, %q) = %s, want %s", op, doc, path, got, encode(expected))
		}
	}

	assertInputUnchanged(t, doc, func() {
		value, typ, offset, err := Get(doc, path...)
		if !exists {
			if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
				t.Fatalf("missing Get(%s, %q) = %q, %v, %d, %v", doc, path, value, typ, offset, err)
			}
		} else {
			// Each generated target has a unique encoded token in the input.
			token := encode(want)
			wantEnd := bytes.Index(doc, token) + len(token)
			wantType := Number
			switch want.(type) {
			case string:
				wantType = String
				token = token[1 : len(token)-1]
			case nil:
				wantType = Null
			}
			if err != nil || typ != wantType || offset != wantEnd || cap(value) != len(value) || !bytes.Equal(value, token) {
				t.Fatalf("Get(%s, %q) = %q, %v, %d, %v, want %q, %v, %d", doc, path, value, typ, offset, err, token, wantType, wantEnd)
			}
		}

		updated, err := Set(doc, encode(replacement), path...)
		if err != nil {
			t.Fatalf("Set(%s, %q): %v", doc, path, err)
		}
		checkOutput("Set", updated, afterSet)

		deleted, found := DeleteFound(doc, path...)
		if found != exists {
			t.Fatalf("DeleteFound(%s, %q) found = %v, want %v", doc, path, found, exists)
		}
		checkOutput("DeleteFound", deleted, afterDelete)
		plain := Delete(doc, path...)
		checkOutput("Delete", plain, afterDelete)
		if !exists && (!bytes.Equal(deleted, doc) || !bytes.Equal(plain, doc)) {
			t.Fatalf("deletion changed bytes on missing path %q in %s", path, doc)
		}
	})
}

// orderedPathExists independently checks a complete path without erasing
// duplicate names. The second result excludes malformed input, ambiguous
// replacement runes in decoded keys and path depths beyond the test budget.
// Reference decoder for SYS-REQ-001, SYS-REQ-016, SYS-REQ-033 and SYS-REQ-034.
// The test below compares public parser results against this independent oracle.
func orderedPathExists(data []byte, path []string) (exists bool, supported bool) {
	if len(path) > 128 || !utf8.Valid(data) || !json.Valid(data) {
		return false, false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var visit func([]string) (bool, bool)
	visit = func(rest []string) (bool, bool) {
		if len(rest) == 0 {
			return true, true
		}
		first, err := decoder.Token()
		if err != nil {
			return false, false
		}
		open, ok := first.(json.Delim)
		if !ok {
			return false, true
		}
		index := -1
		key := rest[0]
		if open == '[' && len(key) >= 3 && key[0] == '[' && key[len(key)-1] == ']' {
			if n, err := strconv.Atoi(key[1 : len(key)-1]); err == nil {
				index = n
			}
		}
		for i := 0; decoder.More(); i++ {
			match := index == i
			if open == '{' {
				tok, err := decoder.Token()
				member, ok := tok.(string)
				if err != nil || !ok || strings.ContainsRune(member, utf8.RuneError) {
					return false, false
				}
				match = member == key
			}
			if match {
				if found, ok := visit(rest[1:]); found || !ok {
					return found, ok
				}
			} else {
				var skip json.RawMessage
				if err := decoder.Decode(&skip); err != nil {
					return false, false
				}
			}
		}
		_, err = decoder.Token()
		return false, err == nil
	}
	return visit(path)
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-033, SYS-REQ-034
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
func TestOrderedPathExists(t *testing.T) {
	const doc = `{"a":[],"\u0061":[{"b":4}],"a":[{"x":5}],"y":{"[0]":null}}`
	for _, tc := range []struct {
		path []string
		want bool
	}{
		{[]string{"a", "[0]", "b"}, true},
		{[]string{"a", "[0]", "x"}, true},
		{[]string{"a", "[1]", "b"}, false},
		{[]string{"a", "[0]", "y"}, false},
		{[]string{"y", "[0]"}, true},
	} {
		found, ok := orderedPathExists([]byte(doc), tc.path)
		if !tc.want {
			if v, k, end, e := Get([]byte(doc), tc.path...); v != nil || k != NotExist || end != -1 || e != KeyPathNotFoundError {
				t.Fatalf("missing %q: %q, %v, %d, %v", tc.path, v, k, end, e)
			}
			if out, removed := DeleteFound([]byte(doc), tc.path...); removed || string(out) != doc {
				t.Fatalf("absent deletion: %s, %v", out, removed)
			}
		}
		if !ok || found != tc.want {
			t.Fatalf("path %q = %v, supported %v", tc.path, found, ok)
		}
	}
	const prefix = `{"a":[],"\u0061":[{"b":4`
	value, k, end, e := Get([]byte(doc), "a", "[0]", "b")
	if e != nil || string(value) != "4" || k != Number || end != len(prefix) || len(value) != cap(value) {
		t.Fatalf("duplicate read: %s, %v, %d, %v", value, k, end, e)
	}
	if out, ok := DeleteFound([]byte(doc), "a", "[0]", "b"); !ok || string(out) != `{"a":[],"\u0061":[{}],"a":[{"x":5}],"y":{"[0]":null}}` {
		t.Fatalf("duplicate delete: %s, %v", out, ok)
	}

}

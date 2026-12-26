package jsonparser

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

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

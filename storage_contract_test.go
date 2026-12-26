package jsonparser

import (
	"bytes"
	"testing"
)

// Verifies: SYS-REQ-008
// SYS-REQ-008:api_consistency:nominal
// SYS-REQ-008:api_consistency:negative
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyAgreesWithGetOnDistinctNames(t *testing.T) {
	// Distinct member names avoid imposing any duplicate-selection policy.
	doc := []byte(`{"a":[{"\u0069d":1},null,{"id":false}],"b":[{"id":4}],"metadata":{"id":"x"}}`)
	paths := [][]string{{"a", "[0]", "id"}, {"a", "[1]", "id"}, {"a", "[2]", "id"}, {"a", "[3]", "id"}, {"b", "[0]"}, {"metadata", "id"}}
	seen := make([]bool, len(paths))
	EachKey(doc, func(i int, v []byte, k ValueType, err error) {
		if i < 0 || i >= len(paths) || seen[i] {
			t.Fatalf("unexpected callback %d", i)
		}
		seen[i] = true
		want, kind, _, lookupErr := Get(doc, paths[i]...)
		if err != nil || lookupErr != nil || kind != k || !bytes.Equal(want, v) {
			t.Errorf("EachKey(%v) = %q, %v, %v; Get = %q, %v, %v", paths[i], v, k, err, want, kind, lookupErr)
		}
	}, paths...)
	for i, p := range paths {
		_, _, _, err := Get(doc, p...)
		missing := i == 1 || i == 3
		if (missing && err != KeyPathNotFoundError) || (!missing && err != nil) || seen[i] == missing {
			t.Errorf("path %v: Get error %v, callback %v, want missing %v", p, err, seen[i], missing)
		}
	}
}

// Verifies: SYS-REQ-009
// SYS-REQ-009:no_input_mutation:nominal
// SYS-REQ-009:no_input_mutation:negative
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetKeepsStorageAcrossArrayGrowth(t *testing.T) {
	doc, snapshot := inputWithSpareCapacity(`{"a":[1,2],"b":[3]}`)
	result, err := Set(doc, []byte("4"), "a", "[7]")
	if err != nil || string(result) != `{"a":[1,2,4],"b":[3]}` {
		t.Fatalf("Set = %s, %v", result, err)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
	result[0] = '!'
	assertBackingArrayUnchanged(t, doc, snapshot)
	if _, err := Set(doc, []byte("0")); err != KeyPathNotFoundError {
		t.Fatalf("Set without path = %v", err)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
}

// Verifies: SYS-REQ-010
// SYS-REQ-010:no_input_mutation:nominal
// SYS-REQ-010:no_input_mutation:negative
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestDeleteKeepsStorageAcrossArrayRemoval(t *testing.T) {
	doc, snapshot := inputWithSpareCapacity(`{"a":[1,2],"b":[3]}`)
	removed, found := DeleteFound(doc, "a", "[0]")
	result := Delete(doc, "a", "[0]")
	if !found || !bytes.Equal(result, removed) {
		t.Fatalf("DeleteFound = %s,%v, Delete = %s", removed, found, result)
	}
	if string(result) != `{"a":[2],"b":[3]}` {
		t.Fatalf("Delete = %s", result)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
	result[0] = '!'
	assertBackingArrayUnchanged(t, doc, snapshot)
	if result := Delete(doc, "a", "[7]"); !bytes.Equal(result, doc) {
		t.Fatalf("missing index = %s", result)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
}

// Verifies: SYS-REQ-008, SYS-REQ-113
// SYS-REQ-008:api_consistency:negative
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestEachKeyDoesNotReparseArrayStrings(t *testing.T) {
	doc := []byte(`["[1]",[2],"[false]",null]`)
	count, err := ArrayEachWildcard(doc, func(int, []byte, ValueType, int, error) error {
		t.Fatal("unexpected expansion inside a quoted value")
		return nil
	}, "[0]", "[*]")
	if count != 0 || err != MalformedArrayError {
		t.Fatalf("wildcard over quoted array = %d, %v", count, err)
	}
	paths := [][]string{{"[0]", "[0]"}, {"[1]", "[0]"}, {"[2]", "[0]"}, {"[3]", "[0]"}, {"[0]"}}
	for _, withErr := range []bool{false, true} {
		var mask int
		check := func(i int, v []byte, k ValueType, e error) {
			if i != 1 && i != 4 || mask&(1<<i) != 0 {
				t.Fatalf("callback for missing or repeated path %d: %q", i, v)
			}
			mask |= 1 << i
			want, kind, _, err := Get(doc, paths[i]...)
			if e != nil || err != nil || kind != k || !bytes.Equal(want, v) {
				t.Fatal(i, v, k, e, err)
			}
		}
		if withErr {
			if err := EachKeyErr(doc, func(i int, v []byte, k ValueType, e error) error { check(i, v, k, e); return nil }, paths...); err != nil {
				t.Fatal(err)
			}
		} else {
			EachKey(doc, check, paths...)
		}
		if mask != 1<<1|1<<4 {
			t.Fatal(mask)
		}
	}
}

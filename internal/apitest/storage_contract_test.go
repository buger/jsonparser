package apitest

import (
	"bytes"
	"testing"

	jp "github.com/buger/jsonparser"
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
	jp.EachKey(doc, func(i int, v []byte, k jp.ValueType, err error) {
		if i < 0 || i >= len(paths) || seen[i] {
			t.Fatalf("unexpected callback %d", i)
		}
		seen[i] = true
		want, kind, _, lookupErr := jp.Get(doc, paths[i]...)
		if err != nil || lookupErr != nil || kind != k || !bytes.Equal(want, v) {
			t.Errorf("EachKey(%v) = %q, %v, %v; Get = %q, %v, %v", paths[i], v, k, err, want, kind, lookupErr)
		}
	}, paths...)
	for i, p := range paths {
		_, _, _, err := jp.Get(doc, p...)
		missing := i == 1 || i == 3
		if (missing && err != jp.KeyPathNotFoundError) || (!missing && err != nil) || seen[i] == missing {
			t.Errorf("path %v: Get error %v, callback %v, want missing %v", p, err, seen[i], missing)
		}
	}
}

// Verifies: SYS-REQ-008, SYS-REQ-113
// SYS-REQ-008:api_consistency:negative
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestEachKeyDoesNotReparseArrayStrings(t *testing.T) {
	doc := []byte(`["[1]",[2],"[false]",null]`)
	count, err := jp.ArrayEachWildcard(doc, func(int, []byte, jp.ValueType, int, error) error {
		t.Fatal("unexpected expansion inside a quoted value")
		return nil
	}, "[0]", "[*]")
	if count != 0 || err != jp.MalformedArrayError {
		t.Fatalf("wildcard over quoted array = %d, %v", count, err)
	}
	paths := [][]string{{"[0]", "[0]"}, {"[1]", "[0]"}, {"[2]", "[0]"}, {"[3]", "[0]"}, {"[0]"}}
	for _, withErr := range []bool{false, true} {
		var mask int
		check := func(i int, v []byte, k jp.ValueType, e error) {
			if i != 1 && i != 4 || mask&(1<<i) != 0 {
				t.Fatalf("callback for missing or repeated path %d: %q", i, v)
			}
			mask |= 1 << i
			want, kind, _, err := jp.Get(doc, paths[i]...)
			if e != nil || err != nil || kind != k || !bytes.Equal(want, v) {
				t.Fatal(i, v, k, e, err)
			}
		}
		if withErr {
			if err := jp.EachKeyErr(doc, func(i int, v []byte, k jp.ValueType, e error) error { check(i, v, k, e); return nil }, paths...); err != nil {
				t.Fatal(err)
			}
		} else {
			jp.EachKey(doc, check, paths...)
		}
		if mask != 1<<1|1<<4 {
			t.Fatal(mask)
		}
	}
}

// Verifies: SYS-REQ-008 [regression, issue #232]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyDescendsIntoArrayIndexAtEndOfPath(t *testing.T) {
	data := []byte(`{"request":{"headers":{"User-Agent":["abc"]}}}`)
	path := []string{"request", "headers", "User-Agent", "[0]"}

	getValue, getType, _, err := jp.Get(data, path...)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}

	callbacks := 0
	jp.EachKey(data, func(idx int, value []byte, valueType jp.ValueType, err error) {
		callbacks++
		if err != nil {
			t.Errorf("EachKey callback returned error: %v", err)
		}
		if idx != 0 {
			t.Errorf("EachKey callback index = %d, want 0", idx)
		}
		if !bytes.Equal(value, getValue) {
			t.Errorf("EachKey value = %q, want Get value %q", value, getValue)
		}
		if valueType != getType {
			t.Errorf("EachKey type = %v, want Get type %v", valueType, getType)
		}
	}, path)

	if callbacks != 1 {
		t.Fatalf("EachKey callback count = %d, want 1", callbacks)
	}
}

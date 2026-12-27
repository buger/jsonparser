package apitest

import (
	"strconv"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// For a failing truth-table row, check the observation whose absence or
// misclassification would violate the requirement on this input.

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=F, multipath_value_scan_failed=F => TRUE [no-action: no callback when no path was requested]
func TestMCDC_SYS_REQ_008_NoRequests(t *testing.T) {
	jp.EachKey([]byte(`{"a":1}`), func(int, []byte, jp.ValueType, error) { t.Fatal("callback without a path") })
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=F => FALSE
func TestMCDC_SYS_REQ_008_Single(t *testing.T) {
	seen := 0
	jp.EachKey([]byte(`{"a":1}`), func(i int, v []byte, k jp.ValueType, e error) {
		seen++
		if i != 0 || k != jp.Number || string(v) != "1" || e != nil {
			t.Fatal(i, k, e)
		}
	}, []string{"a"})
	if seen != 1 {
		t.Fatal(seen)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=F => FALSE
func TestMCDC_SYS_REQ_008_EmptyStringValue(t *testing.T) {
	n := 0
	jp.EachKey([]byte(`{"a":""}`), func(_ int, v []byte, k jp.ValueType, e error) {
		n++
		if e != nil || k != jp.String || len(v) != 0 {
			t.Fatal(v, k, e)
		}
	}, []string{"a"})
	if n != 1 {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestMCDC_SYS_REQ_008_NoValue(t *testing.T) {
	n := 0
	jp.EachKey([]byte(`{"a":`), func(_ int, v []byte, _ jp.ValueType, e error) {
		n++
		if e == nil || v != nil {
			t.Fatal(v, e)
		}
	}, []string{"a"})
	if n != 1 {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => FALSE
func TestMCDC_SYS_REQ_008_Duplicates(t *testing.T) {
	n := 0
	jp.EachKey([]byte(`{"a":true}`), func(i int, v []byte, k jp.ValueType, e error) {
		if e != nil || i != n || k != jp.Boolean || string(v) != "true" {
			t.Fatal(i, v, k, e)
		}
		n++
	}, []string{"a"}, []string{"a"})
	if n != 2 {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => FALSE
func TestMCDC_SYS_REQ_008_BeyondStack(t *testing.T) {
	paths := make([][]string, 70)
	var fields []string
	for i := range paths {
		key := strconv.Itoa(i)
		fields = append(fields, `"`+key+`":`+key)
		paths[i] = []string{key}
	}
	n := 0
	jp.EachKey([]byte("{"+strings.Join(fields, ",")+"}"), func(i int, v []byte, k jp.ValueType, e error) {
		if i != n || string(v) != strconv.Itoa(n) || e != nil || k != jp.Number {
			t.Fatal(i, n, e)
		}
		n++
	}, paths...)
	if n != len(paths) {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=F => FALSE
func TestMCDC_SYS_REQ_008_MissingOnly(t *testing.T) {
	jp.EachKey([]byte(`{"a":[1]}`), func(i int, _ []byte, _ jp.ValueType, _ error) { t.Fatal(i) }, []string{"a", "[2]"}, []string{"b"})
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestMCDC_SYS_REQ_008_EscapedParent(t *testing.T) {
	n := 0
	jp.EachKey([]byte(`{"\u0061":{"k":null}}`), func(i int, v []byte, k jp.ValueType, e error) {
		n++
		if i != 1 || k != jp.Null || e != nil || string(v) != "null" {
			t.Fatal(i, k, e)
		}
	}, []string{"a", "missing"}, []string{"a", "k"})
	if n != 1 {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=T => FALSE
func TestMCDC_SYS_REQ_008_NoSilentTruncation(t *testing.T) {
	n := 0
	jp.EachKey([]byte(`{"x":"bad`), func(_ int, _ []byte, _ jp.ValueType, e error) {
		n++
		if e != jp.MalformedStringError {
			t.Fatal(e)
		}
	}, []string{"x"})
	if n != 1 {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestMCDC_SYS_REQ_008_EarlierMatch(t *testing.T) {
	n := 0
	jp.EachKey([]byte(`{"a":1,"b":`), func(i int, v []byte, _ jp.ValueType, e error) {
		if i != n || i == 0 && (string(v) != "1" || e != nil) || i == 1 && e == nil {
			t.Fatal(i, v, e)
		}
		n++
	}, []string{"a"}, []string{"b"})
	if n != 2 {
		t.Fatal(n)
	}
}

// Verifies: SYS-REQ-099
// MCDC SYS-REQ-099: json_input_is_well_formed=F, traversal_handles_deep_nesting_safely=F, traversal_input_is_deeply_nested=F, traversal_preserves_outer_entries=F => TRUE [no-action: no deep value delivered on a lone opening bracket]
func TestMCDC_SYS_REQ_099_ShortInput(t *testing.T) {
	if _, e := jp.ArrayEach([]byte("["), func([]byte, jp.ValueType, int, error) { t.Fatal("unexpected value") }); e == nil {
		t.Fatal("incomplete input")
	}
}

// SYS-REQ-099:boundary:negative
// Verifies: SYS-REQ-099
// MCDC SYS-REQ-099: json_input_is_well_formed=F, traversal_handles_deep_nesting_safely=F, traversal_input_is_deeply_nested=T, traversal_preserves_outer_entries=F => FALSE
func TestMCDC_SYS_REQ_099_UnfinishedArray(t *testing.T) {
	if _, e := jp.ArrayEach([]byte(strings.Repeat("[", 64)), func(v []byte, _ jp.ValueType, _ int, e error) {
		if e == nil {
			t.Fatal(v)
		}
	}); e == nil {
		t.Fatal("truncated array")
	}
}

// Verifies: SYS-REQ-099
// MCDC SYS-REQ-099: json_input_is_well_formed=F, traversal_handles_deep_nesting_safely=T, traversal_input_is_deeply_nested=T, traversal_preserves_outer_entries=F => TRUE
func TestMCDC_SYS_REQ_099_UnfinishedObject(t *testing.T) {
	if e := jp.ObjectEach([]byte(strings.Repeat(`{"k":`, 65)), func([]byte, []byte, jp.ValueType, int) error { t.Fatal("partial entry"); return nil }); e == nil {
		t.Fatal("truncated object")
	}
}

// Verifies: SYS-REQ-099
// MCDC SYS-REQ-099: json_input_is_well_formed=T, traversal_handles_deep_nesting_safely=F, traversal_input_is_deeply_nested=T, traversal_preserves_outer_entries=T => FALSE
func TestMCDC_SYS_REQ_099_ManyLevels(t *testing.T) {
	value := strings.Repeat("[", 2047) + "0" + strings.Repeat("]", 2047)
	n := 0
	_, e := jp.ArrayEach([]byte("["+value+"]"), func(v []byte, k jp.ValueType, _ int, e error) {
		n++
		if string(v) != value || k != jp.Array || e != nil {
			t.Fatal(k, e)
		}
	})
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-099
// MCDC SYS-REQ-099: json_input_is_well_formed=T, traversal_handles_deep_nesting_safely=T, traversal_input_is_deeply_nested=T, traversal_preserves_outer_entries=F => FALSE
func TestMCDC_SYS_REQ_099_OuterSiblings(t *testing.T) {
	value := strings.Repeat(`{"k":`, 63) + "0" + strings.Repeat("}", 63)
	var all []string
	e := jp.ObjectEach([]byte(`{"a":`+value+`,"b":1}`), func(key, v []byte, _ jp.ValueType, _ int) error { all = append(all, string(key)+string(v)); return nil })
	if e != nil || len(all) != 2 || all[0] != "a"+value || all[1] != "b1" {
		t.Fatal(all, e)
	}
}

// Verifies: SYS-REQ-099
// MCDC SYS-REQ-099: json_input_is_well_formed=T, traversal_handles_deep_nesting_safely=T, traversal_input_is_deeply_nested=T, traversal_preserves_outer_entries=T => TRUE
func TestMCDC_SYS_REQ_099_MixedContainers(t *testing.T) {
	element := strings.Repeat(`[{"a":`, 32) + "42" + strings.Repeat("}]", 32)
	n := 0
	_, e := jp.ArrayEach([]byte("["+element+",false]"), func(v []byte, k jp.ValueType, _ int, e error) {
		if e != nil || n == 0 && (k != jp.Array || string(v) != element) || n == 1 && (k != jp.Boolean || string(v) != "false") {
			t.Fatal(n, k, e)
		}
		n++
	})
	if n != 2 || e != nil {
		t.Fatal(n, e)
	}
}

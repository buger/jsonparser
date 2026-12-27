package apitest

import (
	"errors"
	"fmt"
	"testing"

	jp "github.com/buger/jsonparser"
)

// =============================================================================
// REMOVAL 1: `for true` → `for {}` in ArrayEach, Unescape, ObjectEach
// These are cosmetic changes. We verify exit conditions still work.
// =============================================================================

// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=T, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=F, array_callback_receives_elements_in_order=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestRemoval1_ArrayEach_LoopExitsOnEmptyArray(t *testing.T) {
	_, err := jp.ArrayEach([]byte(`[]`), func(value []byte, dataType jp.ValueType, offset int, err error) {
		t.Fatal("callback should not be called for empty array")
	})
	if err != nil {
		t.Fatalf("unexpected error on empty array: %v", err)
	}
}

// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestRemoval1_ArrayEach_LoopExitsOnSingleElement(t *testing.T) {
	count := 0
	_, err := jp.ArrayEach([]byte(`[1]`), func(value []byte, dataType jp.ValueType, offset int, err error) {
		if string(value) != "1" || cap(value) != len(value) || dataType != jp.Number || offset != 1 || err != nil {
			t.Fatalf("single element %q, %v, %d, %v", value, dataType, offset, err)
		}
		count++
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 callback, got %d", count)
	}
}

// Verifies: SYS-REQ-007 [boundary]
// MCDC SYS-REQ-007: addressed_object_is_empty=T, addressed_object_is_well_formed=T, object_callback_receives_entries=F => TRUE
func TestRemoval1_ObjectEach_LoopExitsOnEmptyObject(t *testing.T) {
	err := jp.ObjectEach([]byte(`{}`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		t.Fatal("callback should not be called for empty object")
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error on empty object: %v", err)
	}
}

// Verifies: SYS-REQ-007 [boundary]
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func TestRemoval1_ObjectEach_LoopExitsOnSingleEntry(t *testing.T) {
	count := 0
	err := jp.ObjectEach([]byte(`{"a":1}`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number || cap(key) != len(key) || cap(value) != len(value) {
			t.Fatalf("member %q = %q (%v)", key, value, dataType)
		}
		count++
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 callback, got %d", count)
	}
}

// =============================================================================
// REMOVAL 4: `data[i] == '{'` block removed in EachKey
// Test: unmatched key followed by nested object must still be skipped.
// =============================================================================

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_SkipNestedObject(t *testing.T) {
	data := []byte(`{"skip":{"nested":"deep"},"want":"found"}`)
	paths := [][]string{{"want"}}

	var foundValue []byte
	var foundType jp.ValueType
	checkSkippedAndMissing(t, data, "found")
	jp.EachKey(data, func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			foundValue = value
			foundType = vt
		}
	}, paths...)

	if foundValue == nil {
		t.Fatal("UNSAFE: EachKey failed to find 'want' after skipping nested object")
	}
	if string(foundValue) != "found" {
		t.Fatalf("expected 'found', got %q", foundValue)
	}
	if foundType != jp.String {
		t.Fatalf("expected String type, got %v", foundType)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_SkipDeeplyNestedObject(t *testing.T) {
	data := []byte(`{"skip":{"a":{"b":{"c":"deep"}}},"want":"found"}`)
	paths := [][]string{{"want"}}

	var foundValue []byte
	checkSkippedAndMissing(t, data, "found")
	jp.EachKey(data, func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			foundValue = value
		}
	}, paths...)

	if foundValue == nil {
		t.Fatal("UNSAFE: EachKey failed to find 'want' after deeply nested skip")
	}
	if string(foundValue) != "found" {
		t.Fatalf("expected 'found', got %q", foundValue)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_SkipNestedArray(t *testing.T) {
	data := []byte(`{"skip":[1,2,3],"want":"found"}`)
	paths := [][]string{{"want"}}

	var foundValue []byte
	checkSkippedAndMissing(t, data, "found")
	jp.EachKey(data, func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			foundValue = value
		}
	}, paths...)

	if foundValue == nil {
		t.Fatal("UNSAFE: EachKey failed to find 'want' after array skip")
	}
	if string(foundValue) != "found" {
		t.Fatalf("expected 'found', got %q", foundValue)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_SkipMultipleNestedObjects(t *testing.T) {
	data := []byte(`{"a":{"x":1},"b":{"y":2},"want":"found"}`)
	paths := [][]string{{"want"}}

	var foundValue []byte
	checkSkippedAndMissing(t, data, "found")
	jp.EachKey(data, func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			foundValue = value
		}
	}, paths...)

	if foundValue == nil {
		t.Fatal("UNSAFE: EachKey failed to find 'want' after multiple nested objects")
	}
	if string(foundValue) != "found" {
		t.Fatalf("expected 'found', got %q", foundValue)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_NestedObjectWithString(t *testing.T) {
	// This tests the case where a string value contains braces
	data := []byte(`{"skip":"has {braces}","want":"found"}`)
	paths := [][]string{{"want"}}

	var foundValue []byte
	checkSkippedAndMissing(t, data, "found")
	jp.EachKey(data, func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			foundValue = value
		}
	}, paths...)

	if foundValue == nil {
		t.Fatal("UNSAFE: EachKey failed to find 'want' after string with braces")
	}
	if string(foundValue) != "found" {
		t.Fatalf("expected 'found', got %q", foundValue)
	}
}

// =============================================================================
// REMOVAL 6: `if e != nil` inside `if o == 0` removed in ArrayEach
// Critical: Can Get return (_, _, 0, nil)?
// =============================================================================

// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=F, array_callback_offsets_locate_values=F, array_callback_receives_elements_in_order=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE [no-action: the first element is missing so no callback can consume the following value]
func TestRemoval6_ArrayEach_GetReturnsZeroOffset(t *testing.T) {
	// Get is called with data[offset:]. For Get to return endOffset=0,
	// internalGet would need to return endOffset=0.
	// In internalGet: if no keys, offset starts at 0.
	// nO := nextToken(data[0:]) — if data is whitespace-only, returns -1 → error.
	// If data starts with a token, offset += nO.
	// Then getType is called. getType returns endOffset from getType.
	//
	// The question: can getType return endOffset=0?
	// endOffset starts as `offset` in getType. If offset=0 and data[0] is '"',
	// stringEnd returns idx, so endOffset = 0 + idx + 1 >= 1. Not 0.
	// If data[0] is '[', blockEnd returns endOffset >= 1. Not 0.
	// If data[0] is '{', blockEnd returns endOffset >= 1. Not 0.
	// Otherwise tokenEnd(data[0:]) — for empty would be 0 but offset is 0,
	// so value = data[0:0+0] = empty, which would fail the boolean/null/number check.
	//
	// So: getType CAN return endOffset=0 if the token at position 0 is a
	// zero-length number token... which means tokenEnd(data[0:])=0, meaning
	// data[0] IS a delimiter. But that contradicts reaching the else branch
	// (data[0] is not '"', '[', or '{').
	//
	// Actually, for endOffset to be 0, we need offset=0 AND
	// tokenEnd(data[0:])=0, which means data[0] is a delimiter (space, comma, etc.).
	// But nextToken would have skipped past spaces. If data[0] is comma,
	// nextToken returns 0 (comma is not whitespace per nextToken).
	// Then getType is called with offset=0, data[0]=','.
	// getType falls to the default case → UnknownValueTypeError.
	// endOffset = offset + end = 0 + 0 = 0. Error is returned.
	// So internalGet returns endOffset=0 WITH an error.
	// This means Get returns offset=0 WITH an error.

	// Test: ArrayEach with malformed content where Get returns offset 0
	// The `,` after `[` will cause Get to fail with offset 0
	count := 0
	_, err := jp.ArrayEach([]byte(`[,1]`), func(value []byte, dataType jp.ValueType, offset int, err error) {
		count++
	})
	if err == nil || count != 0 {
		t.Fatalf("missing element returned %v after %d callbacks", err, count)
	}
}

// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestRemoval6_ArrayEach_EmptyStringElement(t *testing.T) {
	// Can Get return ([], String, 0, nil) for an empty string ""?
	// Get("\"\"") → internalGet → searchKeys skipped → nextToken → offset 0
	// → getType(data, 0) → data[0]='"' → stringEnd(data[1:])
	// stringEnd on `"` → finds quote at position 0 → returns (1, false)
	// So endOffset = 0 + 1 + 1 = 2. NOT 0.
	// Get returns offset=2 (the endOffset from internalGet's 4th return).
	// Wait — Get returns internalGet's 4th value as `offset`.
	// Let me re-check: Get returns (a, b, d, e) where d = endOffset from internalGet.
	// For "" at position 0: endOffset from getType = 2, so Get returns offset=2.

	count := 0
	_, err := jp.ArrayEach([]byte(`["","b"]`), func(value []byte, dataType jp.ValueType, offset int, err error) {
		if count >= 2 || dataType != jp.String || cap(value) != len(value) || string(value) != []string{"", "b"}[count] || offset != 3+3*count || err != nil {
			t.Fatalf("string %d = %q, %v, %d, %v", count, value, dataType, offset, err)
		}
		count++
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 callbacks, got %d", count)
	}
}

// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=F, array_callback_offsets_locate_values=F, array_callback_receives_elements_in_order=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE [no-action: no token follows the opening bracket and whitespace so iteration never starts]
func TestRemoval6_ArrayEach_WhitespaceOnlyInput(t *testing.T) {
	// Can Get return (nil, NotExist, 0, nil)?
	// Get("   ") → nextToken returns 0 pointing to first space... no.
	// nextToken skips spaces. "   " → returns -1 → MalformedJsonError.
	// So Get returns (nil, NotExist, 0, MalformedJsonError). offset=0, err!=nil.
	// In ArrayEach: if o==0, returns offset, e — correct.
	_, err := jp.ArrayEach([]byte(`[   `), func(value []byte, dataType jp.ValueType, offset int, err error) {
		t.Fatal("whitespace is not an element")
		// should not be called
	})
	if err == nil {
		t.Fatal("expected error for whitespace-only array content")
	}
	t.Logf("Correctly got error: %v", err)
}

// =============================================================================
// EXTRA: ObjectEach `for offset < len(data)` → `for {}`
// Verify the loop can't run past the end of data.
// =============================================================================

// Verifies: SYS-REQ-007 [boundary]
// Verifies: SYS-REQ-031 [boundary]
// MCDC SYS-REQ-007: addressed_object_is_empty=T, addressed_object_is_well_formed=T, object_callback_receives_entries=F => TRUE
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestRemoval_ObjectEach_MalformedTrailingComma(t *testing.T) {
	stop := errors.New("stop")
	for _, tc := range []struct {
		input       string
		callbackErr error
		wantErr     error
		wantCalls   int
	}{
		{`{"a":1,}`, nil, jp.MalformedObjectError, 1},
		{"{\"a\":1, \n }", nil, jp.MalformedObjectError, 1},
		{`{}`, nil, nil, 0},
		{`{"a":1,"b":2}`, nil, nil, 2},
		{`{"a":1,"b":2}`, stop, stop, 1},
	} {
		calls := 0
		err := jp.ObjectEach([]byte(tc.input), func([]byte, []byte, jp.ValueType, int) error {
			calls++
			return tc.callbackErr
		})
		if err != tc.wantErr || calls != tc.wantCalls {
			t.Errorf("ObjectEach(%q): got error %v and %d callbacks, want error %v and %d callbacks",
				tc.input, err, calls, tc.wantErr, tc.wantCalls)
		}
	}
}

// Verifies: SYS-REQ-007 [boundary]
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=F, object_callback_receives_entries=F => TRUE [no-action: the object ending after the colon has no complete member to deliver]
func TestRemoval_ObjectEach_MalformedNoClosingBrace(t *testing.T) {
	if err := jp.ObjectEach([]byte(`{"a":`), func([]byte, []byte, jp.ValueType, int) error {
		t.Fatal("incomplete member")
		return nil
	}); err == nil {
		t.Fatal("accepted a missing value")
	}
	// `{"a":1` — no closing brace. After parsing "a":1,
	// nextToken on remaining data. Get consumes "1", offset moves past it.
	// nextToken(data[offset:]) on empty/near-empty → returns -1 → error.
	err := jp.ObjectEach([]byte(`{"a":1`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		return nil
	})
	if err == nil {
		t.Fatal("expected error for missing closing brace")
	}
	t.Logf("Correctly got error: %v", err)
}

// =============================================================================
// STRESS: Ensure no infinite loops or panics on pathological inputs
// =============================================================================

// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestStress_ArrayEach_NestedEmpty(t *testing.T) {
	count := 0
	_, err := jp.ArrayEach([]byte(`[[],[]]`), func(value []byte, dataType jp.ValueType, offset int, err error) {
		if dataType != jp.Array || string(value) != "[]" || cap(value) != len(value) || offset != 1+3*count || err != nil {
			t.Fatalf("array %d = %q, %v, %d, %v", count, value, dataType, offset, err)
		}
		count++
	})
	if count != 2 {
		t.Fatalf("got %d arrays", count)
	}
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestStress_EachKey_LargeNestedSkip(t *testing.T) {
	// Build a large nested object that must be skipped
	inner := `{"a":{"b":{"c":{"d":"deep"}}}}`
	data := fmt.Sprintf(`{"skip":%s,"want":"found"}`, inner)
	paths := [][]string{{"want"}}

	var found bool
	checkSkippedAndMissing(t, []byte(data), "found")
	jp.EachKey([]byte(data), func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			found = true
			if string(value) != "found" {
				t.Fatalf("expected 'found', got %q", value)
			}
		}
	}, paths...)

	if !found {
		t.Fatal("EachKey failed to find 'want' after large nested skip")
	}
}

// =============================================================================
// CRITICAL PATH: Verify EachKey correctly handles the removed block-skip
// by walking through the exact scenario step by step
// =============================================================================

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_TracePath(t *testing.T) {
	// {"skip":{"n":1},"want":"ok"}
	// When EachKey processes "skip" and match==-1:
	// - i is at ':' (the colon after "skip")
	// - tokenOffset := nextToken(data[i+1:]) — finds '{' at offset 0
	// - i += 0 (tokenOffset is 0, but wait: nextToken skips whitespace,
	//   and data[i+1] = '{', which is not whitespace, so nextToken returns 0)
	// - BUT: i += tokenOffset means i is still at ':'. No, wait:
	//   the code says `i += tokenOffset`, not `i = tokenOffset`.
	//   If i was at position of ':', say position 7 in {"skip":{"n":1},"want":"ok"}
	//   then data[i+1:] starts with '{"n":1},"want":"ok"}'
	//   nextToken returns 0 (first char '{' is not whitespace)
	//   i += 0 → i is still 7 (the colon position)
	//
	// Then we hit `switch data[i]` where data[7] = ':'
	// ':' is not in {'{', '}', '[', '"'} so no i-- adjustment.
	//
	// Then the outer loop does i++ → i = 8, which is '{'.
	// The outer switch hits case '{': → level++.
	// The parser then navigates the nested object naturally.
	//
	// The OLD code had: if data[i] == '{' { blockSkip = blockEnd(...); i += blockSkip + 1 }
	// This would have jumped past the entire nested object.
	// The NEW code relies on the natural '{' handler in the outer switch.
	//
	// Both should work, but the new code is O(n) walking character by character
	// through the nested object, while the old code was O(n) via blockEnd.
	// Functionally equivalent.

	data := []byte(`{"skip":{"n":1},"want":"ok"}`)
	paths := [][]string{{"want"}}

	var found bool
	checkSkippedAndMissing(t, data, "ok")
	jp.EachKey(data, func(idx int, value []byte, vt jp.ValueType, err error) {
		if idx == 0 {
			found = true
			if string(value) != "ok" {
				t.Fatalf("expected 'ok', got %q", value)
			}
		}
	}, paths...)

	if !found {
		t.Fatal("UNSAFE: EachKey failed the trace path test")
	}
}

// Test with value types that aren't objects — numbers, arrays, strings, bools
// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestRemoval4_EachKey_SkipVariousValueTypes(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"number", `{"skip":42,"want":"ok"}`},
		{"negative", `{"skip":-1,"want":"ok"}`},
		{"float", `{"skip":3.14,"want":"ok"}`},
		{"bool_true", `{"skip":true,"want":"ok"}`},
		{"bool_false", `{"skip":false,"want":"ok"}`},
		{"null", `{"skip":null,"want":"ok"}`},
		{"string", `{"skip":"hello","want":"ok"}`},
		{"array", `{"skip":[1,2,3],"want":"ok"}`},
		{"nested_array", `{"skip":[[1],[2]],"want":"ok"}`},
		{"object", `{"skip":{"a":1},"want":"ok"}`},
		{"deep_object", `{"skip":{"a":{"b":{"c":1}}},"want":"ok"}`},
		{"empty_object", `{"skip":{},"want":"ok"}`},
		{"empty_array", `{"skip":[],"want":"ok"}`},
		{"empty_string", `{"skip":"","want":"ok"}`},
	}

	paths := [][]string{{"want"}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var found bool
			checkSkippedAndMissing(t, []byte(tt.json), "ok")
			jp.EachKey([]byte(tt.json), func(idx int, value []byte, vt jp.ValueType, err error) {
				if idx == 0 {
					found = true
					if string(value) != "ok" {
						t.Fatalf("expected 'ok', got %q", value)
					}
				}
			}, paths...)
			if !found {
				t.Fatalf("EachKey failed to find 'want' in %s case", tt.name)
			}
		})
	}
}

func checkSkippedAndMissing(t *testing.T, data []byte, want string) {
	t.Helper()
	calls := 0
	end := jp.EachKey(data, func(i int, v []byte, k jp.ValueType, err error) {
		calls++
		if i != 1 || string(v) != want || k != jp.String || err != nil {
			t.Fatalf("callback %d = %q, %v, %v", i, v, k, err)
		}
	}, []string{"absent"}, []string{"want"})
	if calls != 1 || end != -1 {
		t.Fatalf("got %d callbacks and final offset %d", calls, end)
	}
}

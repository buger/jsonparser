package jsonparser

import (
	"errors"
	"math"
	"testing"
)

// =============================================================================
// Truncated-input tests (SYS-REQ-041, SYS-REQ-042, SYS-REQ-043)
// =============================================================================

// Verifies: SYS-REQ-041 [malformed]
// A complete value at EOF can be read even when its parent is unfinished.
// MCDC SYS-REQ-041: input_is_truncated_at_value_boundary=T, returns_error_for_truncated_value_boundary=T => TRUE
func TestTruncatedAtValueBoundary(t *testing.T) {
	for _, tc := range []struct {
		data, key, want string
		kind            ValueType
	}{
		{`{"test":1`, "test", "1", Number},
		{`{"a":{"b":1}`, "a", `{"b":1}`, Object},
		{`{"x":12345`, "x", "12345", Number},
	} {
		got, kind, end, err := Get([]byte(tc.data), tc.key)
		if err != nil || string(got) != tc.want || kind != tc.kind || end != len(tc.data) {
			t.Errorf("Get(%q, %q) = %q, %v, %d, %v", tc.data, tc.key, got, kind, end, err)
		}
	}
	for _, doc := range []string{`{"test":`, "{\"test\": \r\n\t"} {
		got, kind, end, err := Get([]byte(doc), "test")
		if got != nil || kind != NotExist || end != -1 || err != MalformedJsonError {
			t.Errorf("Get(%q) = %q, %v, %d, %v, want missing value at EOF", doc, got, kind, end, err)
		}
	}
}

// Verifies: SYS-REQ-042 [malformed]
// When JSON input is truncated mid-structure (e.g. '{"a":[1,2'), Get shall
// return a parse-related error and shall not panic.
// MCDC SYS-REQ-042: addressed_structure_is_unclosed=T, returns_error_for_truncated_mid_structure=T => TRUE
func TestTruncatedMidStructure(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "unclosed array", data: `{"a":[1,2`, keys: []string{"a"}},
		{name: "unclosed nested object", data: `{"a":{"b":`, keys: []string{"a"}},
		{name: "unclosed string value", data: `{"a":"hello`, keys: []string{"a"}},
		{name: "deeply nested unclosed", data: `{"a":{"b":{"c":[1`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("Get(%q, %v) panicked: %v", tc.data, tc.keys, r)
					}
				}()
				_, _, _, err := Get([]byte(tc.data), tc.keys...)
				if err == nil {
					t.Fatalf("Get(%q, %v) returned no error", tc.data, tc.keys)
				}
			}()
		})
	}
}

// Verifies: SYS-REQ-043 [malformed]
// When JSON input is truncated mid-key (e.g. '{"a'), Get shall return a
// parse-related error and shall not panic.
// MCDC SYS-REQ-043: input_is_truncated_mid_key=T, returns_error_for_truncated_mid_key=T => TRUE
func TestTruncatedMidKey(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "key not terminated", data: `{"a`, keys: []string{"a"}},
		{name: "key with no colon", data: `{"abc"`, keys: []string{"abc"}},
		{name: "second key truncated", data: `{"a":1,"b`, keys: []string{"b"}},
		{name: "empty object start", data: `{`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("Get(%q, %v) panicked: %v", tc.data, tc.keys, r)
					}
				}()
				_, _, _, err := Get([]byte(tc.data), tc.keys...)
				if err == nil {
					t.Fatalf("Get(%q, %v) should return error for truncated mid-key input", tc.data, tc.keys)
				}
			}()
		})
	}
}

// =============================================================================
// Sentinel-value tests (SYS-REQ-044, SYS-REQ-045, SYS-REQ-046)
// =============================================================================

// Verifies: SYS-REQ-044 [boundary]
// tokenEnd returns len(data) when no delimiter found. Callers must bounds-check.
// MCDC SYS-REQ-044: caller_bounds_checks_tokenEnd_sentinel=T, tokenEnd_returns_len_data=T => TRUE
func TestTokenEndSentinel(t *testing.T) {
	if v, k, end, e := Get([]byte("123")); e != nil || end != 3 || k != Number || string(v) != "123" {
		t.Fatal(v, k, end, e)
	}
	// tokenEnd on a value with no terminator returns len(data)
	data := []byte(`123`)
	end := tokenEnd(data)
	if end != len(data) {
		t.Fatalf("tokenEnd(%q) = %d, want %d (sentinel)", string(data), end, len(data))
	}

	// Verify tokenEnd returns correct index when delimiter exists
	data2 := []byte(`123,`)
	end2 := tokenEnd(data2)
	if end2 != 3 {
		t.Fatalf("tokenEnd(%q) = %d, want 3", string(data2), end2)
	}

	// Empty input
	data3 := []byte(``)
	end3 := tokenEnd(data3)
	if end3 != 0 {
		t.Fatalf("tokenEnd(empty) = %d, want 0", end3)
	}
}

// Verifies: SYS-REQ-045 [boundary]
// stringEnd returns -1 when no closing quote found. Callers must handle.
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
func TestStringEndSentinel(t *testing.T) {
	if v, _, _, e := Get([]byte(`"hello`)); e != MalformedStringError || v != nil {
		t.Fatal(v, e)
	}
	// No closing quote
	idx, _ := stringEnd([]byte(`hello`))
	if idx != -1 {
		t.Fatalf("stringEnd(no closing quote) = %d, want -1", idx)
	}

	// Proper closing quote
	idx2, _ := stringEnd([]byte(`hello"`))
	if idx2 < 0 {
		t.Fatalf("stringEnd(with closing quote) = %d, want non-negative", idx2)
	}

	// Empty input
	idx3, _ := stringEnd([]byte(``))
	if idx3 != -1 {
		t.Fatalf("stringEnd(empty) = %d, want -1", idx3)
	}
}

// Verifies: SYS-REQ-046 [boundary]
// blockEnd returns -1 when no matching closing bracket/brace found.
// MCDC SYS-REQ-046: blockEnd_returns_negative_one=T, caller_handles_blockEnd_sentinel=T => TRUE
func TestBlockEndSentinel(t *testing.T) {
	if v, _, _, e := Get([]byte(`[1,2`)); e != MalformedArrayError || v != nil {
		t.Fatal(v, e)
	}
	if v, _, _, e := Get([]byte(`{"a":1`)); e != MalformedObjectError || v != nil {
		t.Fatal(v, e)
	}
	// Unclosed array
	end := blockEnd([]byte(`[1,2`), '[', ']')
	if end != -1 {
		t.Fatalf("blockEnd(unclosed array) = %d, want -1", end)
	}

	// Unclosed object
	end2 := blockEnd([]byte(`{"a":1`), '{', '}')
	if end2 != -1 {
		t.Fatalf("blockEnd(unclosed object) = %d, want -1", end2)
	}

	// Properly closed
	end3 := blockEnd([]byte(`[1,2]`), '[', ']')
	if end3 < 0 {
		t.Fatalf("blockEnd(closed array) = %d, want non-negative", end3)
	}
}

// =============================================================================
// Negative array index (SYS-REQ-047)
// =============================================================================

// Verifies: SYS-REQ-047 [boundary]
// Negative array indices are not supported. Get shall return not-found.
// MCDC SYS-REQ-047: path_segment_is_negative_array_index=T, returns_not_found_for_negative_array_index=T => TRUE
func TestNegativeArrayIndex(t *testing.T) {
	data := []byte(`{"arr":[10,20,30]}`)
	v, k, end, err := Get(data, "arr", "[-1]")
	if v != nil || k != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Fatalf("unexpected array miss = %q, %v, %d, %v", v, k, end, err)
	}

}

// =============================================================================
// Delete truncation tests (SYS-REQ-048, SYS-REQ-049, SYS-REQ-050, SYS-REQ-056)
// =============================================================================

// Verifies: SYS-REQ-048 [malformed]
// Delete on input truncated at a value boundary (the PR #280 case) shall
// return the original input unchanged and shall not panic.
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
func TestDeleteTruncatedAtValueBoundary(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "PR280 case object", data: `{"test":1`, keys: []string{"test"}},
		{name: "truncated after colon", data: `{"a":`, keys: []string{"a"}},
		{name: "truncated number", data: `{"a":123`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.data)
			if got := Delete(data, tc.keys...); string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("Delete(%q, %v) returned %q and left input %q", tc.data, tc.keys, got, data)
			}
			if got, found := DeleteFound(data, tc.keys...); found || string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("DeleteFound(%q, %v) returned (%q, %v) and left input %q", tc.data, tc.keys, got, found, data)
			}
		})
	}
}

// Verifies: SYS-REQ-049 [malformed]
// Delete where internalGet returns an error shall return original input unchanged.
// MCDC SYS-REQ-049: delete_propagates_internalGet_error=T, delete_value_lookup_failed=T => TRUE
func TestDeleteErrorPropagation(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "malformed JSON colon chain", data: `{"a"::"b"}`, keys: []string{"a"}},
		{name: "key not found", data: `{"a":1}`, keys: []string{"missing"}},
		{name: "empty input", data: ``, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.data)
			if got := Delete(data, tc.keys...); string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("Delete(%q, %v) returned %q and left input %q", tc.data, tc.keys, got, data)
			}
			if got, found := DeleteFound(data, tc.keys...); found || string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("DeleteFound(%q, %v) returned (%q, %v) and left input %q", tc.data, tc.keys, got, found, data)
			}
		})
	}
}

// Verifies: SYS-REQ-050 [malformed]
// Delete with array-element path on truncated array input shall return
// original input unchanged and shall not panic.
// MCDC SYS-REQ-050: delete_array_input_is_truncated=T, delete_completes_without_panic_on_truncated_array=T, delete_returns_original_input_on_truncated_array=T => TRUE
func TestDeleteTruncatedArrayInput(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "truncated array", data: `{"a":[1,2`, keys: []string{"a", "[1]"}},
		{name: "unclosed array with complete target", data: `[1,2`, keys: []string{"[0]"}},
		{name: "nested array after comma", data: `{"a":[1,`, keys: []string{"a", "[0]"}},
		{name: "truncated ancestor", data: `[{"b":1},`, keys: []string{"[0]", "b"}},
		// An unmatched } used to allow Delete to produce [} without
		// ever seeing a closing array bracket.
		{name: "wrong closing delimiter", data: `[1}`, keys: []string{"[0]"}},
		{name: "quoted bracket", data: `["]",`, keys: []string{"[0]"}},
		{name: "single element no close", data: `[1`, keys: []string{"[0]"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.data)
			if got := Delete(data, tc.keys...); string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("Delete(%q, %v) returned %q and left input %q", tc.data, tc.keys, got, data)
			}
			if got, found := DeleteFound(data, tc.keys...); found || string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("DeleteFound(%q, %v) returned (%q, %v) and left input %q", tc.data, tc.keys, got, found, data)
			}
		})
	}
}

// Verifies: SYS-REQ-026, SYS-REQ-050 [malformed]
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
// MCDC SYS-REQ-050: delete_array_input_is_truncated=T, delete_completes_without_panic_on_truncated_array=T, delete_returns_original_input_on_truncated_array=T => TRUE
func TestGetAndDeleteTruncatedArray(t *testing.T) {
	const doc = `{"items":[{"id":7},`
	data := []byte(doc)
	path := []string{"items", "[0]", "id"}
	value, typ, _, err := Get(data, path...)
	if err != nil || typ != Number || string(value) != "7" {
		t.Fatalf("expected readable id, got (%q, %v, %v)", value, typ, err)
	}
	if got := DefaultConfig.Delete(data, path...); string(got) != doc {
		t.Fatalf("Delete modified truncated ancestor: %s", got)
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-050 [boundary]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-050: delete_array_input_is_truncated=T, delete_completes_without_panic_on_truncated_array=T, delete_returns_original_input_on_truncated_array=T => TRUE
func TestDeleteClosedArrayWithTrailingComma(t *testing.T) {
	checkScopedDeletion(t, `[1,2,]`, `[1]`, true, "[1]")
	// Removing the closing bracket makes the exact same edit unsafe.
	checkScopedDeletion(t, `[1,2,`, `[1,2,`, false, "[1]")
	// Iteration fails on the trailing comma, but the array is complete.
	// Keep the existing cleanup of the trailing comma alongside its element.
	got, found := DeleteFound([]byte(`[1,2,]`), "[1]")
	if !found || string(got) != `[1]` {
		t.Fatalf("expected [1], got (%q, %v)", got, found)
	}
}

// Verifies: SYS-REQ-056 [malformed]
// Delete on mid-structure truncation shall return original input and not panic.
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteTruncatedMidStructure(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "nested unclosed object", data: `{"a":{"b":1`, keys: []string{"a"}},
		{name: "nested unclosed array in object", data: `{"a":[{"b":1`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.data)
			if got := Delete(data, tc.keys...); string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("Delete(%q, %v) returned %q and left input %q", tc.data, tc.keys, got, data)
			}
			if got, found := DeleteFound(data, tc.keys...); found || string(got) != tc.data || string(data) != tc.data {
				t.Fatalf("DeleteFound(%q, %v) returned (%q, %v) and left input %q", tc.data, tc.keys, got, found, data)
			}
		})
	}
}

// =============================================================================
// Set truncation and edge cases (SYS-REQ-051, SYS-REQ-068, SYS-REQ-069, SYS-REQ-070)
// =============================================================================

// Verifies: SYS-REQ-051 [malformed]
// Set on truncated input shall return an error rather than corrupt output or panic.
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestSetTruncatedInput(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "truncated object", data: `{"a":`, keys: []string{"a"}},
		{name: "truncated nested", data: `{"a":{"b":`, keys: []string{"a", "b"}},
		{name: "malformed colon chain", data: `{"a"::"b"}`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := Set([]byte(tc.data), []byte(`"new"`), tc.keys...); err == nil || got != nil {
				t.Fatalf("Set(%q, %v) yielded %q, %v", tc.data, tc.keys, got, err)
			}
		})
	}
}

// Verifies: SYS-REQ-068 [boundary]
// A complete scalar does not provide a safe insertion point in an unfinished parent.
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestSetPathBeyondEOF(t *testing.T) {
	for _, doc := range []string{`{"a":1`, `{"a":`, `{"a":{"deep":`} {
		data := []byte(doc)
		got, err := Set(data, []byte(`"v"`), "a", "deep", "path")
		if err == nil || got != nil || string(data) != doc {
			t.Errorf("Set(%q) = %q, %v, input after call %q", doc, got, err, data)
		}
	}
}

// Verifies: SYS-REQ-069 [boundary]
// Set with multi-level path where intermediate levels exist but leaf does not.
// MCDC SYS-REQ-069: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_updated_document=T, set_target_exists=F, set_target_is_nested_in_existing_structure=T => TRUE
func TestSetNestedMutation(t *testing.T) {
	data := `{"a":{"b":1}}`
	got, err := Set([]byte(data), []byte(`"newval"`), "a", "c")
	if err != nil {
		t.Fatalf("Set nested mutation returned error: %v", err)
	}
	// The new key "c" should be created inside "a"
	if string(got) != `{"a":{"b":1,"c":"newval"}}` {
		t.Fatalf("nested insertion did not preserve siblings: %s", got)
	}
	val, _, _, err := Get(got, "a", "c")
	if err != nil {
		t.Fatalf("Get on Set result failed: %v", err)
	}
	if string(val) != "newval" {
		t.Fatalf("Set nested mutation: got %q, want %q", string(val), "newval")
	}
}

// Verifies: SYS-REQ-070 [boundary]
// Set without any path shall return KeyPathNotFoundError.
// MCDC SYS-REQ-070: set_path_is_provided=F, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F => TRUE
func TestSetNoPath(t *testing.T) {
	out, err := Set([]byte(`{"a":1}`), []byte(`"v"`))
	if out != nil {
		t.Fatalf("missing path returned %q", out)
	}
	if !errors.Is(err, KeyPathNotFoundError) {
		t.Fatalf("Set with no path error = %v, want %v", err, KeyPathNotFoundError)
	}
}

// =============================================================================
// ArrayEach error propagation and truncation (SYS-REQ-052, SYS-REQ-053, SYS-REQ-055)
// =============================================================================

// Verifies: SYS-REQ-052 [malformed]
// ArrayEach shall propagate element-level Get errors to the caller.
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
func TestArrayEachErrorPropagation(t *testing.T) {
	calls := 0
	_, failure := ArrayEach([]byte(`[1, tru, 3]`), func(value []byte, typ ValueType, offset int, err error) {
		calls++
		if calls == 1 && string(value) == "1" && typ == Number && offset == 1 && err == nil {
			return
		}
		if calls != 2 || value != nil || typ != Unknown || offset != 4 || err != UnknownValueTypeError {
			t.Fatalf("unexpected token %q, %v, %d, %v", value, typ, offset, err)
		}
	})
	if failure != UnknownValueTypeError || calls != 2 {
		t.Fatalf("returned %v after %d calls", failure, calls)
	}
	// Array with a truncated element
	_, err := ArrayEach([]byte(`[1, {"a":}`), func(value []byte, dataType ValueType, offset int, err error) {})
	if err == nil {
		t.Fatal("ArrayEach on array with malformed element should return error")
	}
}

// Verifies: SYS-REQ-053 [malformed]
// ArrayEach on truncated mid-element shall return error, not panic.
// MCDC SYS-REQ-053: array_is_truncated_mid_element=T, returns_error_for_truncated_array_element=T => TRUE
func TestArrayEachTruncatedMidElement(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "truncated object element", data: `[1, {"a":`},
		{name: "truncated string element", data: `["hello", "world`},
		{name: "truncated array element", data: `[[1,2`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("ArrayEach(%q) panicked: %v", tc.data, r)
					}
				}()
				_, err := ArrayEach([]byte(tc.data), func(value []byte, dataType ValueType, offset int, err error) {})
				if err == nil {
					t.Fatalf("ArrayEach(%q) returned no error", tc.data)
				}
			}()
		})
	}
}

// Verifies: SYS-REQ-055 [malformed]
// ArrayEach with malformed delimiter between elements shall return MalformedArrayError.
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
func TestArrayEachMalformedDelimiter(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "semicolon delimiter", data: `[1; 2]`},
		{name: "space only delimiter", data: `[1 2]`},
		{name: "colon delimiter", data: `[1: 2]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ArrayEach([]byte(tc.data), func(value []byte, dataType ValueType, offset int, err error) {})
			if err != MalformedArrayError {
				t.Fatalf("ArrayEach(%q) delimiter error = %v", tc.data, err)
			}
		})
	}
}

// =============================================================================
// ObjectEach truncation (SYS-REQ-054)
// =============================================================================

// Verifies: SYS-REQ-054 [malformed]
// ObjectEach on truncated mid-entry shall return error, not panic.
// MCDC SYS-REQ-054: object_is_truncated_mid_entry=T, returns_error_for_truncated_object_entry=T => TRUE
func TestObjectEachTruncatedMidEntry(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "truncated second value", data: `{"a":1, "b":`},
		{name: "truncated nested object value", data: `{"a":{"b":1`},
		{name: "truncated string value", data: `{"a":"hello`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("ObjectEach(%q) panicked: %v", tc.data, r)
					}
				}()
				err := ObjectEach([]byte(tc.data), func(key []byte, value []byte, dataType ValueType, offset int) error {
					return nil
				})
				if err == nil {
					t.Fatalf("ObjectEach(%q) returned no error (partial parse may succeed)", tc.data)
				}
			}()
		})
	}
}

// =============================================================================
// ParseBoolean partial literals (SYS-REQ-057)
// =============================================================================

// Verifies: SYS-REQ-057 [boundary]
// Partial boolean literals shall return MalformedValueError.
// MCDC SYS-REQ-057: raw_boolean_literal_is_partial=T, returns_error_for_partial_boolean_literal=T => TRUE
func TestParseBooleanPartialLiterals(t *testing.T) {
	cases := []string{"tru", "fals", "t", "f", "tr", "fa", "TRUE", "FALSE"}
	for _, input := range cases {
		t.Run(input, func(t *testing.T) {
			_, err := ParseBoolean([]byte(input))
			if !errors.Is(err, MalformedValueError) {
				t.Fatalf("ParseBoolean(%q) error = %v, want %v", input, err, MalformedValueError)
			}
		})
	}
}

// =============================================================================
// ParseInt boundary values (SYS-REQ-058, SYS-REQ-059, SYS-REQ-064)
// =============================================================================

// Verifies: SYS-REQ-058 [boundary]
// ParseInt at exact int64 boundary values shall return correct values.
// SYS-REQ-058:boundary:nominal
// SYS-REQ-059:boundary:nominal
// MCDC SYS-REQ-058: raw_int_token_is_at_int64_max_boundary=T, returns_correct_value_at_int64_boundary=T => TRUE
func TestParseIntBoundaryValues(t *testing.T) {
	// int64 max: 9223372036854775807
	maxVal, err := ParseInt([]byte("9223372036854775807"))
	if err != nil {
		t.Fatalf("ParseInt(int64 max) error: %v", err)
	}
	if maxVal != math.MaxInt64 {
		t.Fatalf("ParseInt(int64 max) = %d, want %d", maxVal, int64(math.MaxInt64))
	}

	// int64 min: -9223372036854775808
	minVal, err := ParseInt([]byte("-9223372036854775808"))
	if err != nil {
		t.Fatalf("ParseInt(int64 min) error: %v", err)
	}
	if minVal != math.MinInt64 {
		t.Fatalf("ParseInt(int64 min) = %d, want %d", minVal, int64(math.MinInt64))
	}
}

// Verifies: SYS-REQ-059 [boundary]
// ParseInt one beyond int64 range shall return OverflowIntegerError.
// SYS-REQ-059:boundary:negative
// MCDC SYS-REQ-059: raw_int_token_is_at_int64_max_plus_one=T, returns_overflow_at_int64_max_plus_one=T => TRUE
func TestParseIntOverflowBoundary(t *testing.T) {
	// max + 1: 9223372036854775808
	_, err := ParseInt([]byte("9223372036854775808"))
	if !errors.Is(err, OverflowIntegerError) {
		t.Fatalf("ParseInt(int64 max+1) error = %v, want %v", err, OverflowIntegerError)
	}

	// min - 1: -9223372036854775809
	_, err = ParseInt([]byte("-9223372036854775809"))
	if !errors.Is(err, OverflowIntegerError) {
		t.Fatalf("ParseInt(int64 min-1) error = %v, want %v", err, OverflowIntegerError)
	}
}

// Verifies: SYS-REQ-064 [boundary]
// ParseInt on empty input shall return MalformedValueError.
// MCDC SYS-REQ-064: numeric_token_is_empty=T, returns_parseint_malformed_for_empty=T => TRUE
func TestParseIntEmpty(t *testing.T) {
	_, err := ParseInt([]byte(``))
	if !errors.Is(err, MalformedValueError) {
		t.Fatalf("ParseInt(empty) error = %v, want %v", err, MalformedValueError)
	}
}

// =============================================================================
// ParseFloat empty (SYS-REQ-065)
// =============================================================================

// Verifies: SYS-REQ-065 [boundary]
// ParseFloat on empty input shall return MalformedValueError.
// MCDC SYS-REQ-065: numeric_token_is_empty=T, returns_parsefloat_malformed_for_empty=T => TRUE
func TestParseFloatEmpty(t *testing.T) {
	_, err := ParseFloat([]byte(``))
	if !errors.Is(err, MalformedValueError) {
		t.Fatalf("ParseFloat(empty) error = %v, want %v", err, MalformedValueError)
	}
}

// =============================================================================
// ParseBoolean empty (SYS-REQ-066)
// =============================================================================

// Verifies: SYS-REQ-066 [boundary]
// ParseBoolean on empty input shall return MalformedValueError.
// MCDC SYS-REQ-066: parseboolean_input_is_empty=T, returns_parseboolean_malformed_for_empty=T => TRUE
func TestParseBooleanEmpty(t *testing.T) {
	_, err := ParseBoolean([]byte(``))
	if !errors.Is(err, MalformedValueError) {
		t.Fatalf("ParseBoolean(empty) error = %v, want %v", err, MalformedValueError)
	}
}

// =============================================================================
// ParseString empty and escape edge cases (SYS-REQ-067, SYS-REQ-060, SYS-REQ-061, SYS-REQ-062, SYS-REQ-063)
// =============================================================================

// Verifies: SYS-REQ-067 [boundary]
// ParseString on empty input shall return empty string without error.
// MCDC SYS-REQ-067: parsestring_input_is_empty=T, returns_parsestring_identity_for_empty=T => TRUE
func TestParseStringEmpty(t *testing.T) {
	val, err := ParseString([]byte(``))
	if err != nil {
		t.Fatalf("ParseString(empty) error = %v, want nil", err)
	}
	if val != "" {
		t.Fatalf("ParseString(empty) = %q, want %q", val, "")
	}
}

// Verifies: SYS-REQ-060 [malformed]
// Truncated escape sequences in ParseString shall return MalformedValueError.
// MCDC SYS-REQ-060: raw_string_has_truncated_escape_sequence=T, returns_error_for_truncated_escape_sequence=T => TRUE
func TestTruncatedEscapeSequences(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{name: "truncated unicode 2 hex", input: `\u00`},
		{name: "truncated unicode 1 hex", input: `\u0`},
		{name: "truncated unicode no hex", input: `\u`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseString([]byte(tc.input))
			if !errors.Is(err, MalformedValueError) {
				t.Fatalf("ParseString(%q) error = %v, want %v", tc.input, err, MalformedValueError)
			}
		})
	}
}

// Verifies: SYS-REQ-061 [malformed]
// A lone high surrogate is malformed per RFC 8259/WHATWG; per DEFECT-260727-SNGT
// the parser matches encoding/json by substituting U+FFFD (NOT returning
// MalformedValueError). SYS-REQ-061's strict error-return is superseded for
// the lone-surrogate case by the encoding/json parity fix.
// MCDC SYS-REQ-061: raw_string_has_missing_low_surrogate=T, substitutes_replacement_for_missing_low_surrogate=T => TRUE
func TestMissingSurrogateLow(t *testing.T) {
	// \uD800 alone (high surrogate, no low) → U+FFFD substitution, no error.
	got, err := ParseString([]byte(`\uD800`))
	if err != nil {
		t.Fatalf("ParseString(high surrogate only) error = %v, want nil (U+FFFD substitution)", err)
	}
	if got != "\uFFFD" {
		t.Fatalf("ParseString(high surrogate only) = %q, want %q (U+FFFD)", got, "\uFFFD")
	}

	// High surrogate followed by non-escape text → U+FFFD + literal text.
	got, err = ParseString([]byte(`\uD800abc`))
	if err != nil {
		t.Fatalf("ParseString(high surrogate + text) error = %v, want nil", err)
	}
	if got != "\uFFFDabc" {
		t.Fatalf("ParseString(high surrogate + text) = %q, want %q", got, "\uFFFDabc")
	}
}

// Verifies: SYS-REQ-062 [malformed]
// A high surrogate followed by an out-of-range second escape is a lone high
// surrogate → U+FFFD + the second escape reprocessed, matching encoding/json
// (DEFECT-260727-SNGT). SYS-REQ-062's error-return is superseded for this case.
// MCDC SYS-REQ-062: raw_string_has_invalid_low_surrogate=T, substitutes_replacement_for_invalid_low_surrogate=T => TRUE
func TestInvalidSurrogateLow(t *testing.T) {
	// \uD800\u0041 - valid unicode escape but not in low surrogate range → U+FFFD + 'A'.
	got, err := ParseString([]byte(`\uD800\u0041`))
	if err != nil {
		t.Fatalf("ParseString(invalid low surrogate) error = %v, want nil (U+FFFD + 'A')", err)
	}
	if got != "\uFFFDA" {
		t.Fatalf("ParseString(invalid low surrogate) = %q, want %q", got, "\uFFFDA")
	}
}

// Verifies: SYS-REQ-063 [malformed]
// Backslash at end of string shall return MalformedValueError.
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=F, trailing_run_is_even=F => TRUE
func TestBackslashAtEnd(t *testing.T) {
	_, err := ParseString([]byte(`\`))
	if !errors.Is(err, MalformedValueError) {
		t.Fatalf("ParseString(lone backslash) error = %v, want %v", err, MalformedValueError)
	}
}

// =============================================================================
// GetString edge cases (SYS-REQ-071, SYS-REQ-072, SYS-REQ-073, SYS-REQ-074)
// =============================================================================

// Verifies: SYS-REQ-071 [malformed]
// GetString on malformed input shall propagate Get error.
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
func TestGetStringMalformedInput(t *testing.T) {
	doc := []byte(`{"a"::`)
	_, _, _, want := Get(doc, "a")
	if got, e := GetString(doc, "a"); want == nil || e != want || got != "" {
		t.Fatalf("malformed value = %v, %v, want error %v", got, e, want)
	}
}

// Verifies: SYS-REQ-072 [malformed]
// A short Unicode escape is malformed even when the token is complete.
// MCDC SYS-REQ-072: getstring_value_has_truncated_escape=T, returns_getstring_error_for_truncated_escape=T => TRUE
func TestGetStringTruncatedEscape(t *testing.T) {
	for _, suffix := range []string{`\u`, `\uD`, `\uD8`, `\uD80`} {
		doc := []byte(`{"a":"hello` + suffix + `"}`)
		if got, err := GetString(doc, "a"); got != "" || err != MalformedValueError {
			t.Errorf("GetString(%q) = %q, %v, want empty string and MalformedValueError", doc, got, err)
		}
	}
	// An escaped backslash leaves the same text literal.
	if got, err := GetString([]byte(`{"a":"hello\\uD800"}`), "a"); got != `hello\uD800` || err != nil {
		t.Errorf("literal escape = %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-073 [boundary]
// GetString on non-string value shall return a type-mismatch error.
// MCDC SYS-REQ-073: getstring_addressed_value_is_not_string=T, returns_getstring_type_mismatch_error=T => TRUE
func TestGetStringTypeMismatch(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "number", data: `{"a":42}`, keys: []string{"a"}},
		{name: "boolean", data: `{"a":true}`, keys: []string{"a"}},
		{name: "object", data: `{"a":{"b":1}}`, keys: []string{"a"}},
		{name: "array", data: `{"a":[1,2]}`, keys: []string{"a"}},
		{name: "null", data: `{"a":null}`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := GetString([]byte(tc.data), tc.keys...)
			if err == nil {
				t.Fatalf("GetString(%q, %v) should return error for non-string value", tc.data, tc.keys)
			}
		})
	}
}

// Verifies: SYS-REQ-074 [boundary]
// GetString on empty input shall return error.
// MCDC SYS-REQ-074: getstring_input_is_empty=T, returns_getstring_error_for_empty_input=T => TRUE
func TestGetStringEmptyInput(t *testing.T) {
	if got, e := GetString([]byte(``), "a"); e != KeyPathNotFoundError || got != "" {
		t.Fatalf("empty input = %v, %v", got, e)
	}
}

// =============================================================================
// GetInt edge cases (SYS-REQ-075, SYS-REQ-076, SYS-REQ-077, SYS-REQ-078)
// =============================================================================

// Verifies: SYS-REQ-075 [malformed]
// GetInt on malformed input shall propagate Get error.
// MCDC SYS-REQ-075: getint_input_is_malformed=T, returns_getint_error_for_malformed=T => TRUE
func TestGetIntMalformedInput(t *testing.T) {
	doc := []byte(`{"a"::`)
	_, _, _, want := Get(doc, "a")
	if got, e := GetInt(doc, "a"); want == nil || e != want || got != 0 {
		t.Fatalf("malformed value = %v, %v, want error %v", got, e, want)
	}
}

// Verifies: SYS-REQ-076 [boundary]
// GetInt on overflow value shall return overflow error.
// MCDC SYS-REQ-076: getint_value_overflows_int64=T, returns_getint_overflow_error=T => TRUE
func TestGetIntOverflow(t *testing.T) {
	_, err := GetInt([]byte(`{"a":9223372036854775808}`), "a")
	if !errors.Is(err, OverflowIntegerError) {
		t.Fatalf("GetInt(overflow) error = %v, want %v", err, OverflowIntegerError)
	}
}

// Verifies: SYS-REQ-077 [boundary]
// GetInt on non-number value shall return type-mismatch error.
// MCDC SYS-REQ-077: getint_addressed_value_is_not_number=T, returns_getint_type_mismatch_error=T => TRUE
func TestGetIntTypeMismatch(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "string", data: `{"a":"hello"}`, keys: []string{"a"}},
		{name: "boolean", data: `{"a":true}`, keys: []string{"a"}},
		{name: "object", data: `{"a":{"b":1}}`, keys: []string{"a"}},
		{name: "array", data: `{"a":[1,2]}`, keys: []string{"a"}},
		{name: "null", data: `{"a":null}`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := GetInt([]byte(tc.data), tc.keys...)
			if err == nil {
				t.Fatalf("GetInt(%q, %v) should return error for non-number value", tc.data, tc.keys)
			}
		})
	}
}

// Verifies: SYS-REQ-078 [boundary]
// GetInt on empty input shall return error.
// MCDC SYS-REQ-078: getint_input_is_empty=T, returns_getint_error_for_empty_input=T => TRUE
func TestGetIntEmptyInput(t *testing.T) {
	if got, e := GetInt([]byte(``), "a"); e != KeyPathNotFoundError || got != 0 {
		t.Fatalf("empty input = %v, %v", got, e)
	}
}

// =============================================================================
// GetBoolean partial literal (SYS-REQ-079)
// =============================================================================

// Verifies: SYS-REQ-079 [boundary]
// GetBoolean on partial boolean literal shall return error.
// MCDC SYS-REQ-079: getboolean_addressed_value_is_partial_literal=T, returns_getboolean_error_for_partial=T => TRUE
func TestGetBooleanPartialLiteral(t *testing.T) {
	for _, literal := range []string{"tru", "fals"} {
		if v, e := GetBoolean([]byte(`{"a":`+literal+`}`), "a"); v || (e != UnknownValueTypeError && e != MalformedValueError) {
			t.Fatalf("partial %s = %t, %v", literal, v, e)
		}
	}
	// When a value is something like "tru" (not a real boolean), Get classifies it
	// differently (Number or Unknown) and GetBoolean returns a type error.
	_, err := GetBoolean([]byte(`{"a":1}`), "a")
	if err == nil {
		t.Fatal("GetBoolean on numeric value should return error")
	}

	_, err = GetBoolean([]byte(`{"a":"true"}`), "a")
	if err == nil {
		t.Fatal("GetBoolean on string 'true' should return error")
	}
}

// =============================================================================
// GetUnsafeString edge cases (SYS-REQ-080, SYS-REQ-081, SYS-REQ-082)
// =============================================================================

// Verifies: SYS-REQ-080 [malformed]
// GetUnsafeString on malformed input shall propagate Get error.
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=T, returns_getunsafestring_error_for_malformed=T => TRUE
func TestGetUnsafeStringMalformedInput(t *testing.T) {
	doc := []byte(`{"a"::`)
	_, _, _, want := Get(doc, "a")
	if got, e := GetUnsafeString(doc, "a"); want == nil || e != want || got != "" {
		t.Fatalf("malformed value = %v, %v, want error %v", got, e, want)
	}
}

// Verifies: SYS-REQ-081 [boundary]
// GetUnsafeString on empty input shall return error.
// MCDC SYS-REQ-081: getunsafestring_input_is_empty=T, returns_getunsafestring_error_for_empty=T => TRUE
func TestGetUnsafeStringEmptyInput(t *testing.T) {
	if got, e := GetUnsafeString([]byte(``), "a"); e != KeyPathNotFoundError || got != "" {
		t.Fatalf("empty input = %v, %v", got, e)
	}
}

// Verifies: SYS-REQ-082 [malformed]
// A complete selected token remains usable when only the parent is incomplete.
// MCDC SYS-REQ-082: getunsafestring_input_is_truncated_at_value_boundary=T, returns_getunsafestring_error_for_truncated_value=T => TRUE
func TestGetUnsafeStringTruncatedValue(t *testing.T) {
	for _, tc := range []struct {
		doc, want string
		err       error
	}{
		{`{"a":`, "", MalformedJsonError},
		{`{"a":"end\`, "", MalformedStringError},
		{`{"a":1`, "1", nil},
		{`{"a":"line\n"`, `line\n`, nil},
	} {
		got, err := GetUnsafeString([]byte(tc.doc), "a")
		if err != tc.err || got != tc.want {
			t.Errorf("GetUnsafeString(%q) = %q, %v, want %q, %v", tc.doc, got, err, tc.want, tc.err)
		}
	}
}

// =============================================================================
// ArrayEach truncated at value boundary (SYS-REQ-083)
// =============================================================================

// Verifies: SYS-REQ-083 [malformed]
// ArrayEach on truncated-at-value-boundary input shall return error, not panic.
// MCDC SYS-REQ-083: arrayeach_input_is_truncated_at_value_boundary=T, returns_error_for_arrayeach_truncated_value=T => TRUE
func TestArrayEachTruncatedAtValueBoundary(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "top level truncated", data: `[1,2`, keys: nil},
		{name: "nested truncated", data: `{"a":[1,2`, keys: []string{"a"}},
		{name: "single element no bracket", data: `[1`, keys: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("ArrayEach(%q, %v) panicked: %v", tc.data, tc.keys, r)
					}
				}()
				_, err := ArrayEach([]byte(tc.data), func(value []byte, dataType ValueType, offset int, err error) {}, tc.keys...)
				if err == nil {
					t.Fatalf("ArrayEach(%q, %v) returned no error", tc.data, tc.keys)
				}
			}()
		})
	}
}

// =============================================================================
// ObjectEach truncated mid-structure (SYS-REQ-084)
// =============================================================================

// Verifies: SYS-REQ-084 [malformed]
// ObjectEach on truncated mid-structure input shall return error, not panic.
// MCDC SYS-REQ-084: objecteach_input_is_truncated_mid_structure=T, returns_error_for_objecteach_truncated_structure=T => TRUE
func TestObjectEachTruncatedMidStructure(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{name: "unclosed object", data: `{"a":1, "b":2`},
		{name: "unclosed nested", data: `{"a":{"b":1`},
		{name: "value truncated", data: `{"a":"hello`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("ObjectEach(%q) panicked: %v", tc.data, r)
					}
				}()
				err := ObjectEach([]byte(tc.data), func(key []byte, value []byte, dataType ValueType, offset int) error {
					return nil
				})
				if err == nil {
					t.Fatalf("ObjectEach(%q) returned no error", tc.data)
				}
			}()
		})
	}
}

// =============================================================================
// EachKey sentinel handling (SYS-REQ-085)
// =============================================================================

// Verifies: SYS-REQ-085 [malformed]
// EachKey on truncated input with tokenEnd sentinel shall handle safely.
// MCDC SYS-REQ-085: eachkey_handles_sentinel_safely=T, eachkey_tokenEnd_sentinel_reached=T => TRUE
func TestEachKeySentinelHandling(t *testing.T) {
	cases := []struct {
		name  string
		data  string
		paths [][]string
	}{
		{
			name:  "truncated at value boundary",
			data:  `{"a":1`,
			paths: [][]string{{"a"}},
		},
		{
			name:  "truncated mid key",
			data:  `{"a`,
			paths: [][]string{{"a"}},
		},
		{
			name:  "truncated array",
			data:  `[1,2`,
			paths: [][]string{{"[0]"}},
		},
		{
			name:  "missing value after colon",
			data:  `{"a":`,
			paths: [][]string{{"a"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("EachKey(%q, %v) panicked: %v", tc.data, tc.paths, r)
					}
				}()
				calls := 0
				got := EachKey([]byte(tc.data), func(idx int, value []byte, vt ValueType, err error) {
					calls++
					if tc.name == "truncated at value boundary" && (idx != 0 || string(value) != "1" || vt != Number || err != nil) {
						t.Fatalf("EOF token = %d, %q, %v, %v", idx, value, vt, err)
					}
				}, tc.paths...)
				if tc.name == "truncated at value boundary" && (calls != 1 || got != 4) {
					t.Fatalf("EOF returned %d after %d calls", got, calls)
				}
			}()
		})
	}
}

// =============================================================================
// Additional Get path tests for SYS-REQ-016 through SYS-REQ-027
// =============================================================================

// Verifies: SYS-REQ-016 [boundary]
// Not-found key returns NotExist, offset -1, KeyPathNotFoundError.
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
func TestGetNotFoundResult(t *testing.T) {
	data := []byte(`{"a":1,"b":2}`)
	val, dt, off, err := Get(data, "missing")
	if !errors.Is(err, KeyPathNotFoundError) {
		t.Fatalf("Get not-found error = %v, want %v", err, KeyPathNotFoundError)
	}
	if dt != NotExist {
		t.Fatalf("Get not-found type = %v, want NotExist", dt)
	}
	if off != -1 {
		t.Fatalf("Get not-found offset = %d, want -1", off)
	}
	if val != nil {
		t.Fatalf("Get not-found value = %v, want nil", val)
	}
}

// Verifies: SYS-REQ-017 [malformed]
// Incomplete/truncated input returns parse error.
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=T, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=T => TRUE
func TestGetTruncatedReturnsError(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "truncated value", data: `{"test":`, keys: []string{"test"}},
		{name: "truncated string", data: `{"a":"hello`, keys: []string{"a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := Get([]byte(tc.data), tc.keys...)
			if err == nil {
				t.Fatalf("Get(%q, %v) should return error for truncated input", tc.data, tc.keys)
			}
		})
	}
}

// Verifies: SYS-REQ-018 [boundary]
// No key path returns root value.
// SYS-REQ-018:nominal:nominal
// MCDC SYS-REQ-018: json_input_is_well_formed=T, key_path_is_provided=F, returns_root_value_without_key_path=T => TRUE
func TestGetNoKeyPathReturnsRoot(t *testing.T) {
	data := []byte(`{"a":1}`)
	val, dt, _, err := Get(data)
	if err != nil {
		t.Fatalf("Get(no keys) error = %v", err)
	}
	if dt != Object {
		t.Fatalf("Get(no keys) type = %v, want Object", dt)
	}
	if string(val) != `{"a":1}` {
		t.Fatalf("Get(no keys) value = %q, want %q", string(val), `{"a":1}`)
	}
}

// Verifies: SYS-REQ-019 [boundary]
// Empty input with key path returns KeyPathNotFoundError.
// MCDC SYS-REQ-019: json_input_is_empty=T, key_path_is_provided=T, returns_missing_path_result_for_empty_input=T => TRUE
func TestGetEmptyInputWithPath(t *testing.T) {
	v, dt, off, err := Get([]byte(``), "a")
	if v != nil || dt != NotExist || off != -1 || err != KeyPathNotFoundError {
		t.Fatalf("empty lookup = %q, %v, %d, %v", v, dt, off, err)
	}
}

// Verifies: SYS-REQ-020 [boundary]
// Object key resolved at correct scope.
// SYS-REQ-020:nominal:nominal
// MCDC SYS-REQ-020: path_segment_is_object_key=T, returns_value_from_current_scope_object_key=T, segment_is_evaluated_at_current_scope=T => TRUE
func TestGetObjectKeyScope(t *testing.T) {
	data := []byte(`{"a":{"b":1},"b":2}`)
	val, _, _, err := Get(data, "a", "b")
	if err != nil {
		t.Fatalf("Get nested scope error: %v", err)
	}
	if string(val) != "1" {
		t.Fatalf("Get nested scope = %q, want %q", string(val), "1")
	}
}

// Verifies: SYS-REQ-021 [boundary]
// Valid in-bounds array index returns correct element.
// SYS-REQ-021:nominal:nominal
// MCDC SYS-REQ-021: array_index_is_in_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_value_from_in_bounds_array_index=T => TRUE
func TestGetArrayIndexInBounds(t *testing.T) {
	data := []byte(`{"arr":[10,20,30]}`)
	val, _, _, err := Get(data, "arr", "[1]")
	if err != nil {
		t.Fatalf("Get array index error: %v", err)
	}
	if string(val) != "20" {
		t.Fatalf("Get array index = %q, want %q", string(val), "20")
	}
}

// Verifies: SYS-REQ-022 [boundary]
// Malformed array index returns not-found.
// MCDC SYS-REQ-022: array_index_segment_is_valid=F, path_segment_is_array_index=T, returns_invalid_array_index_not_found=T => TRUE
func TestGetMalformedArrayIndex(t *testing.T) {
	data := []byte(`{"arr":[1,2,3]}`)
	v, k, end, err := Get(data, "arr", "[abc]")
	if v != nil || k != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Fatalf("unexpected array miss = %q, %v, %d, %v", v, k, end, err)
	}

}

// Verifies: SYS-REQ-023 [boundary]
// Out-of-bounds array index returns not-found.
// MCDC SYS-REQ-023: array_index_is_out_of_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_oob_array_index_not_found=T => TRUE
func TestGetArrayIndexOutOfBounds(t *testing.T) {
	data := []byte(`{"arr":[1,2,3]}`)
	v, k, end, err := Get(data, "arr", "[5]")
	if v != nil || k != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Fatalf("unexpected array miss = %q, %v, %d, %v", v, k, end, err)
	}

}

// Verifies: SYS-REQ-024 [boundary]
// Escaped key in payload matches decoded path segment.
// SYS-REQ-024:nominal:nominal
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
func TestGetEscapedKey(t *testing.T) {
	data := []byte(`{"a\nb":42}`)
	val, _, _, err := Get(data, "a\nb")
	if err != nil {
		t.Fatalf("Get escaped key error: %v", err)
	}
	if string(val) != "42" {
		t.Fatalf("Get escaped key = %q, want %q", string(val), "42")
	}
}

// Verifies: SYS-REQ-025 [boundary]
// String value returned without surrounding quotes and without unescaping.
// SYS-REQ-025:nominal:nominal
// MCDC SYS-REQ-025: addressed_value_is_string=T, returns_unquoted_raw_string_contents=T => TRUE
func TestGetStringValueRaw(t *testing.T) {
	checkSelectedToken(t, []byte(`{"a":"a\nb"}`), `a\nb`, String, 11, "a")
	data := []byte(`{"a":"hello world"}`)
	val, dt, _, err := Get(data, "a")
	if err != nil {
		t.Fatalf("Get string value error: %v", err)
	}
	if dt != String {
		t.Fatalf("Get string value type = %v, want String", dt)
	}
	if string(val) != "hello world" {
		t.Fatalf("Get string value = %q, want %q", string(val), "hello world")
	}
}

// Verifies: SYS-REQ-026 [malformed]
// Malformed input outside addressed path allows best-effort result.
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
func TestGetBestEffortMalformed(t *testing.T) {
	// Malformed after the value we're looking for
	data := []byte(`{"a":1,"b":INVALID}`)
	val, _, _, err := Get(data, "a")
	if err != nil {
		t.Fatalf("Get best-effort error: %v (should succeed for key before malformed section)", err)
	}
	if string(val) != "1" {
		t.Fatalf("Get best-effort = %q, want %q", string(val), "1")
	}
}

// Verifies: SYS-REQ-027 [malformed]
// Unclassifiable token returns value-type error.
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=T, returns_value_type_error=T => TRUE
func TestGetUnknownValueType(t *testing.T) {
	data := []byte(`{"a":INVALID}`)
	_, _, _, err := Get(data, "a")
	if err != UnknownValueTypeError {
		t.Fatalf("unclassifiable token returned %v", err)
	}
}

// =============================================================================
// Delete no-path edge case
// =============================================================================

// Verifies: SYS-REQ-035 [boundary]
// Delete with no keys returns empty slice.
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestDeleteNoPath(t *testing.T) {
	const incomplete = `{"a":`
	if out := Delete([]byte(incomplete)); len(out) != 0 {
		t.Fatalf("root deletion returned %q", out)
	}
	checkScopedDeletion(t, incomplete, incomplete, false, "a")
	data := []byte(`{"a":1}`)
	result := Delete(data)
	if len(result) != 0 {
		t.Fatalf("Delete with no keys = %q, want empty", string(result))
	}
}

// Verifies: SYS-REQ-052 [malformed]
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
func TestArrayEachCallbackReceivesElementError(t *testing.T) {
	// Array where the second element is malformed — callback should receive the
	// error for the malformed element instead of ArrayEach silently stopping.
	var callbackErrors []error
	var callbackValues []string
	_, err := ArrayEach([]byte(`[1, nope, 3]`), func(value []byte, dataType ValueType, offset int, err error) {
		callbackValues = append(callbackValues, string(value))
		callbackErrors = append(callbackErrors, err)
	})
	if err == nil {
		t.Fatal("expected ArrayEach to return an error for malformed element")
	}
	// The callback should have been called for element "1" (success) and then
	// for the malformed "nope" element (with error).
	if len(callbackErrors) != 2 {
		t.Fatalf("expected callback to be called exactly 2 times (including error element), got %d", len(callbackErrors))
	}
	// First element should have no error
	if callbackErrors[0] != nil {
		t.Fatalf("first callback should have nil error, got %v", callbackErrors[0])
	}
	// Second element should have a non-nil error
	if callbackErrors[1] != err {
		t.Fatalf("second callback error = %v, want returned error %v", callbackErrors[1], err)
	}
}

// Verifies: SYS-REQ-052 [boundary]
// MCDC SYS-REQ-052: array_element_error_returned=F, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => FALSE
func TestArrayEachCallbackErrorNotSwallowed(t *testing.T) {
	var received error
	calls := 0
	_, err := ArrayEach([]byte(`[1, nope, 2]`), func(_ []byte, _ ValueType, _ int, err error) {
		calls++
		received = err
	})
	if calls != 2 || received == nil || err != received {
		t.Fatalf("callbacks = %d, last error = %v, returned error = %v", calls, received, err)
	}
}

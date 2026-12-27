package apitest

import (
	"testing"

	jp "github.com/buger/jsonparser"
)

// Test that ObjectEach doesn't panic with out-of-bounds access
// after removing the `offset < len(data)` loop guard.

// Verifies: SYS-REQ-031 [malformed]
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEach_OOB_TruncatedAfterComma(t *testing.T) {
	// {"a":1, — truncated right after comma, no more data
	// After parsing "a":1, finds comma at step 4, increments offset past comma.
	// Then step "skip to next token after comma" calls nextToken on remaining data.
	// The missing token after the comma must produce MalformedObjectError.
	// No panic.
	calls := 0
	err := jp.ObjectEach([]byte(`{"a":1,`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		calls++
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number {
			t.Errorf("unexpected callback: %q, %q, %v", key, value, dataType)
		}
		return nil
	})
	if err != jp.MalformedObjectError || calls != 1 {
		t.Fatalf("incomplete object: %d calls, %v, want 1 calls and %v", calls, err, jp.MalformedObjectError)
	}
}

// Verifies: SYS-REQ-031 [malformed]
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEach_OOB_TruncatedAfterColon(t *testing.T) {
	// {"a": — truncated after colon
	calls := 0
	err := jp.ObjectEach([]byte(`{"a":`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		calls++
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number {
			t.Errorf("unexpected callback: %q, %q, %v", key, value, dataType)
		}
		return nil
	})
	if err != jp.MalformedJsonError || calls != 0 {
		t.Fatalf("incomplete object: %d calls, %v, want 0 calls and %v", calls, err, jp.MalformedJsonError)
	}
}

// Verifies: SYS-REQ-031 [malformed]
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEach_OOB_TruncatedAfterKey(t *testing.T) {
	// {"a" — truncated after key string
	calls := 0
	err := jp.ObjectEach([]byte(`{"a"`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		calls++
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number {
			t.Errorf("unexpected callback: %q, %q, %v", key, value, dataType)
		}
		return nil
	})
	if err != jp.MalformedJsonError || calls != 0 {
		t.Fatalf("incomplete object: %d calls, %v, want 0 calls and %v", calls, err, jp.MalformedJsonError)
	}
}

// Verifies: SYS-REQ-031 [malformed]
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEach_OOB_TruncatedMidKey(t *testing.T) {
	// {"a — unterminated string
	calls := 0
	err := jp.ObjectEach([]byte(`{"a`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		calls++
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number {
			t.Errorf("unexpected callback: %q, %q, %v", key, value, dataType)
		}
		return nil
	})
	if err != jp.MalformedJsonError || calls != 0 {
		t.Fatalf("incomplete object: %d calls, %v, want 0 calls and %v", calls, err, jp.MalformedJsonError)
	}
}

// Verifies: SYS-REQ-031 [malformed]
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEach_OOB_JustOpenBrace(t *testing.T) {
	// { — only opening brace, then nothing
	calls := 0
	err := jp.ObjectEach([]byte(`{`), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		calls++
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number {
			t.Errorf("unexpected callback: %q, %q, %v", key, value, dataType)
		}
		return nil
	})
	if err != jp.MalformedJsonError || calls != 0 {
		t.Fatalf("incomplete object: %d calls, %v, want 0 calls and %v", calls, err, jp.MalformedJsonError)
	}
}

// Verifies: SYS-REQ-031 [malformed]
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEach_OOB_BraceAndWhitespace(t *testing.T) {
	// {    — opening brace then only whitespace
	calls := 0
	err := jp.ObjectEach([]byte(`{   `), func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		calls++
		if string(key) != "a" || string(value) != "1" || dataType != jp.Number {
			t.Errorf("unexpected callback: %q, %q, %v", key, value, dataType)
		}
		return nil
	})
	if err != jp.MalformedJsonError || calls != 0 {
		t.Fatalf("incomplete object: %d calls, %v, want 0 calls and %v", calls, err, jp.MalformedJsonError)
	}
}

// ArrayEach infinite loop guard: verify o==0 catches all no-progress cases
// Verifies: SYS-REQ-006 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestArrayEach_OOB_MalformedElements(t *testing.T) {
	tests := []struct {
		name string
		json string
	}{
		{"bare_comma", `[,]`},
		{"double_comma", `[1,,2]`},
		{"just_bracket", `[`},
		{"bracket_space", `[   `},
		{"unclosed_string", `["abc`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count := 0
			_, err := jp.ArrayEach([]byte(tt.json), func(value []byte, dataType jp.ValueType, offset int, err error) {
				count++
				if count > 100 {
					t.Fatal("possible infinite loop detected")
				}
			})
			want := jp.UnknownValueTypeError
			calls := 0
			switch tt.name {
			case "double_comma":
				calls = 1
			case "just_bracket", "bracket_space":
				want = jp.MalformedJsonError
			case "unclosed_string":
				calls, want = 1, jp.MalformedStringError
				// Completing the string restores one callback at the historical string offset.
				calls := 0
				_, err := jp.ArrayEach([]byte(`["abc"]`), func(v []byte, k jp.ValueType, off int, e error) {
					calls++
					if string(v) != "abc" || k != jp.String || off != 3 || e != nil {
						t.Fatalf("complete member: %s, %v, %d, %v", v, k, off, e)
					}
				})
				if calls != 1 || err != nil {
					t.Fatalf("complete array: %d calls, %v", calls, err)
				}
			}
			if err != want || count != calls {
				t.Fatalf("%s: %d calls, %v, want %d, %v", tt.json, count, err, calls, want)
			}
		})
	}
}

package apitest

import (
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-051, SYS-REQ-068, SYS-REQ-009
// SYS-REQ-051:truncated_at_value_boundary:nominal
// SYS-REQ-051:truncated_at_value_boundary:negative
// SYS-REQ-068:sentinel_value_boundary:nominal
// SYS-REQ-068:sentinel_value_boundary:negative
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestSetMissingPathNeedsCompleteParent(t *testing.T) {
	for _, tc := range []struct {
		input string
		path  []string
		want  string
	}{
		{`{"a":{}}`, []string{"a", "b"}, `{"a":{"b":2}}`},
		{`{"a":1}`, []string{"b"}, `{"a":1,"b":2}`},
		{`{"a":1}`, []string{"a", "b"}, `{"a":{"b":2}}`},
		{`{`, []string{"a"}, ""},
		{`{"a":`, []string{"a", "b"}, ""},
		{`{"a":1`, []string{"a", "b"}, ""},
		{`{"a":1`, []string{"b"}, ""},
		{`{"a":{}`, []string{"b"}, ""},
		{`{"a":"}`, []string{"b"}, ""},
		{`{"a":[1,`, []string{"a", "[2]"}, ""},
		{`{"a":[1,`, []string{"a", "[0]"}, ""},
		{`{"a":[1]`, []string{"b"}, ""},
		{`{"a":{`, []string{"a", "b"}, ""},
		{`{"a":`, []string{"[0]"}, ""},
		{`[1,`, []string{"a"}, ""},
	} {
		data := []byte(tc.input)
		got, err := jp.Set(data, []byte("2"), tc.path...)
		if string(data) != tc.input {
			t.Errorf("Set modified input %q to %q", tc.input, data)
		}
		if tc.want == "" {
			if err == nil || got != nil {
				t.Errorf("Set(%q, %v) returned %q, %v for unfinished input", tc.input, tc.path, got, err)
			}
		} else if err != nil || string(got) != tc.want {
			t.Errorf("Set(%q, %v) returned %q, %v, want %q", tc.input, tc.path, got, err, tc.want)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-026
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
func TestSetCompleteValueBeforeMalformedSuffix(t *testing.T) {
	if value, typ, end, err := jp.Get([]byte(`{"a":1,"b":`), "a"); err != nil || typ != jp.Number || string(value) != "1" || end != 6 {
		t.Fatalf("complete first value = %s, %v, %d, %v", value, typ, end, err)
	}
	got, err := jp.Set([]byte(`{"a":1,"b":`), []byte("2"), "a")
	if err != nil || string(got) != `{"a":2,"b":` {
		t.Fatalf("targeted replacement changed: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-068
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=F, set_returns_error_for_path_beyond_eof=F => TRUE [no-action: the complete scalar has no missing closing delimiter and the path miss is not a truncation error]
func TestSetCompleteStringRootIsMissingPath(t *testing.T) {
	for _, doc := range []string{`"text"`, ` "text"   `} {
		if got, err := jp.Set([]byte(doc), []byte("1"), "a"); got != nil || err != jp.KeyPathNotFoundError {
			t.Fatalf("Set(%s) = %q, %v", doc, got, err)
		}
	}
}

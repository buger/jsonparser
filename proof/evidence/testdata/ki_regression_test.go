// Run a single case by name with go test on this file. It uses only APIs
// shared by the historical pre-fix revisions and the current package.
package regression_test

import (
	"github.com/buger/jsonparser"
	"testing"
)

// Verifies: SYS-REQ-016, SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
func TestKI1EmptyComponent(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("empty path component panicked: %v", p)
		}
	}()
	v, typ, end, err := jsonparser.Get([]byte(`[1]`), "")
	if v != nil || typ != jsonparser.NotExist || end != -1 || err != jsonparser.KeyPathNotFoundError {
		t.Fatalf("empty component on array: (%q, %v, %d, %v)", v, typ, end, err)
	}
	got, err := jsonparser.Set([]byte(`{}`), []byte("1"), "")
	if err != nil || string(got) != `{"":1}` {
		t.Fatalf("empty member creation: (%s, %v)", got, err)
	}
}

// Verifies: SYS-REQ-015, SYS-REQ-039
// MCDC SYS-REQ-015: raw_int_token_is_well_formed=F, returns_parseint_value=F => TRUE [no-action: a sign is neither an integer nor an overflow and produces no numeric result]
// MCDC SYS-REQ-039: raw_int_token_overflows_int64=F, returns_parseint_overflow_error=F => TRUE [no-action: a sign is neither an integer nor an overflow and produces no numeric result]
func TestKI2SignOnly(t *testing.T) {
	if got, err := jsonparser.ParseInt([]byte("-")); got != 0 || err != jsonparser.MalformedValueError {
		t.Fatalf("sign alone yielded (%d, %v), want zero and MalformedValueError", got, err)
	}
}

// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestKI3ContainerMismatch(t *testing.T) {
	got, err := jsonparser.Set([]byte(`{"a":{"b":1},"keep":2}`), []byte("9"), "a", "[5]")
	if err != nil || string(got) != `{"a":[9],"keep":2}` {
		t.Fatalf("nested array creation: (%s, %v)", got, err)
	}
}

// Verifies: SYS-REQ-110
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestKI4RootAppend(t *testing.T) {
	got, err := jsonparser.Set([]byte(`[1,2]`), []byte("9"), "[5]")
	if err != nil || string(got) != `[1,2,9]` {
		t.Fatalf("out-of-range root append: (%s, %v)", got, err)
	}
}

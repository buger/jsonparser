package jsonparser

import "testing"

// An unterminated child cannot contain another member of its parent.
// Verifies: SYS-REQ-010, SYS-REQ-035, SYS-REQ-046, SYS-REQ-056
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-046: blockEnd_returns_negative_one=T, caller_handles_blockEnd_sentinel=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteUnterminatedChild(t *testing.T) {
	for _, doc := range []string{`{"other":["test":1}`, `{"other":{"test":1`, `,{"test":1{}`} {
		if offset, err := findKeyStart([]byte(doc), "test"); offset != -1 || err != KeyPathNotFoundError {
			t.Errorf("findKeyStart(%q) = %d, %v", doc, offset, err)
		}
		data := []byte(doc)
		if got, found := DeleteFound(data, "test"); found || string(got) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%q) = %q, %v", doc, got, found)
		}
	}
	if v, _, _, err := Get([]byte(`{"other":{"test":1`), "other"); err != MalformedObjectError || v != nil {
		t.Fatalf("unclosed child: %q, %v", v, err)
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-024
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
func TestDeleteFoundLiteralBackslash(t *testing.T) {
	const doc = `{"\"q":1,"keep":0,"a\\b":2}`
	data := []byte(doc)
	if v, k, _, e := Get(data, `a\b`); e != nil || string(v) != "2" || k != Number {
		t.Fatalf("escaped name: %q, %v, %v", v, k, e)
	}
	got, found := DeleteFound(data, `a\b`)
	if string(data) != doc {
		t.Fatalf("changed original: %s", data)
	}
	if !found || string(got) != `{"\"q":1,"keep":0}` {
		t.Fatalf("DeleteFound = %s, %v", got, found)
	}
	if again, found := DeleteFound(got, `a\b`); found || string(again) != string(got) {
		t.Fatalf("second DeleteFound = %s, %v", again, found)
	}
}

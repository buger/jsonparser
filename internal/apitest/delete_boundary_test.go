package apitest

import (
	"encoding/json"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-010, SYS-REQ-048, SYS-REQ-056
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteRequiresMemberDelimiter(t *testing.T) {
	for _, doc := range []string{`{"items":{"a":1`, `{"a":0,"items":1]}`, `{"items":{"x":1}]}`, `{"items":1 "b":2}`, `{"items":[]true}`, `[1 2]`, `[{}false]`} {
		key := "items"
		if doc[0] == '[' {
			key = "[0]"
		}
		data := []byte(doc)
		if plain := jp.Delete(data, key); string(plain) != doc || string(data) != doc {
			t.Fatalf("Delete changed %s to %s", doc, plain)
		}
		if out, found := jp.DeleteFound(data, key); found || string(out) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%s)=%s,%v", doc, out, found)
		}
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-048
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
func TestDeleteFinalPaddedMember(t *testing.T) {
	for _, doc := range []string{`[1, 2 ]`, `{"a": 1, "b": 2 }`, "{\n  \"a\": 1,\n  \"b\": 2\n}"} {
		key := "b"
		if doc[0] == '[' {
			key = "[1]"
		}
		data := []byte(doc)
		unfinished := data[:len(data)-1]
		if out, found := jp.DeleteFound(unfinished, key); found || string(out) != doc[:len(doc)-1] || string(jp.Delete(unfinished, key)) != doc[:len(doc)-1] {
			t.Fatalf("removal accepted missing close in %s", unfinished)
		}
		if out, ok := jp.DeleteFound(data, key); !ok || !json.Valid(out) || string(data) != doc || string(out) != string(jp.Delete(data, key)) {
			t.Errorf("DeleteFound(%s)=%s, %v", doc, out, ok)
		}
	}
}

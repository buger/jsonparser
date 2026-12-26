package jsonparser

import (
	"encoding/json"
	"testing"
)

// Verifies: SYS-REQ-010, SYS-REQ-048, SYS-REQ-056
func TestDeleteRequiresMemberDelimiter(t *testing.T) {
	for _, doc := range []string{`{"a":0,"items":1]}`, `{"items":{"x":1}]}`, `{"items":1 "b":2}`, `{"items":[]true}`, `[1 2]`, `[{}false]`} {
		key := "items"
		if doc[0] == '[' {
			key = "[0]"
		}
		data := []byte(doc)
		if out, found := DeleteFound(data, key); found || string(out) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%s)=%s,%v", doc, out, found)
		}
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-048
func TestDeleteFinalPaddedMember(t *testing.T) {
	for _, doc := range []string{`[1, 2 ]`, `{"a": 1, "b": 2 }`, "{\n  \"a\": 1,\n  \"b\": 2\n}"} {
		key := "b"
		if doc[0] == '[' {
			key = "[1]"
		}
		if out, ok := DeleteFound([]byte(doc), key); !ok || !json.Valid(out) {
			t.Errorf("DeleteFound(%s)=%s, %v", doc, out, ok)
		}
	}
}

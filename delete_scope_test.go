package jsonparser

import "testing"

// An unterminated child cannot contain another member of its parent.
// Verifies: SYS-REQ-010, SYS-REQ-035, SYS-REQ-046, SYS-REQ-056
func TestDeleteUnterminatedChild(t *testing.T) {
	for _, doc := range []string{`{"other":["test":1}`, `{"other":{"test":1`, `,{"test":1{}`} {
		if offset, err := findKeyStart([]byte(doc), "test"); offset != -1 || err != KeyPathNotFoundError {
			t.Errorf("findKeyStart(%q) = %d, %v", doc, offset, err)
		}
		if got, found := DeleteFound([]byte(doc), "test"); found || string(got) != doc {
			t.Errorf("DeleteFound(%q) = %q, %v", doc, got, found)
		}
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-024
func TestDeleteFoundLiteralBackslash(t *testing.T) {
	const doc = `{"\"q":1,"keep":0,"a\\b":2}`
	got, found := DeleteFound([]byte(doc), `a\b`)
	if !found || string(got) != `{"\"q":1,"keep":0}` {
		t.Fatalf("DeleteFound = %s, %v", got, found)
	}
	if again, found := DeleteFound(got, `a\b`); found || string(again) != string(got) {
		t.Fatalf("second DeleteFound = %s, %v", again, found)
	}
}

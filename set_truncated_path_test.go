package jsonparser

import "testing"

// Verifies: SYS-REQ-051, SYS-REQ-068, SYS-REQ-009
// SYS-REQ-051:truncated_at_value_boundary:nominal
// SYS-REQ-051:truncated_at_value_boundary:negative
// SYS-REQ-068:sentinel_value_boundary:nominal
// SYS-REQ-068:sentinel_value_boundary:negative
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
		got, err := Set(data, []byte("2"), tc.path...)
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
func TestSetCompleteValueBeforeMalformedSuffix(t *testing.T) {
	got, err := Set([]byte(`{"a":1,"b":`), []byte("2"), "a")
	if err != nil || string(got) != `{"a":2,"b":` {
		t.Fatalf("targeted replacement changed: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-068
func TestSetCompleteStringRootIsMissingPath(t *testing.T) {
	for _, doc := range []string{`"text"`, ` "text"   `} {
		if got, err := Set([]byte(doc), []byte("1"), "a"); got != nil || err != KeyPathNotFoundError {
			t.Fatalf("Set(%s) = %q, %v", doc, got, err)
		}
	}
}

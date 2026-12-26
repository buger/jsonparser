package jsonparser

import (
	"strings"
	"testing"
)

// Verifies: SYS-REQ-017, SYS-REQ-042
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=T, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=T => TRUE
// MCDC SYS-REQ-042: addressed_structure_is_unclosed=T, returns_error_for_truncated_mid_structure=T => TRUE
func TestSelectedCompositeRequiresNestedClosers(t *testing.T) {
	// The internal scanner must reject a close without a pending opener
	// as well as a different close from the one on the stack.
	for _, span := range []string{"]", "}", "[}", "{]"} {
		if end := scanBlock(DefaultConfig, []byte(span), '[', ']', true); end != -1 {
			t.Fatalf("unexpected close in %q ended a block at %d", span, end)
		}
	}
	for _, tc := range []struct {
		doc   string
		path  []string
		typ   ValueType
		start int
		want  error
	}{
		{`[{"x":1]`, nil, Array, 0, MalformedArrayError},
		{` {"x":[1}`, nil, Object, 1, MalformedObjectError},
		{`{"a": [{"x":1]}`, []string{"a"}, Array, 6, MalformedArrayError},
		{`{"a":{"x":[1}}`, []string{"a"}, Object, 5, MalformedObjectError},
		{`[0, {"x":[1}]`, []string{"[1]"}, Object, 4, MalformedObjectError},
		{`[{"x":[1}]]`, nil, Array, 0, MalformedArrayError},
	} {
		v, typ, end, err := Get([]byte(tc.doc), tc.path...)
		if v != nil || typ != tc.typ || end != tc.start || err != tc.want {
			t.Fatalf("Get(%s, %v) = %q, %v, %d, %v", tc.doc, tc.path, v, typ, end, err)
		}
	}
}

// Verifies: SYS-REQ-026
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
func TestSelectedCompositeKeepsBestEffortLookup(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
		want string
		typ  ValueType
	}{
		{`[{"x":1}] trailing`, nil, `[{"x":1}]`, Array},
		{`{"ok":{"a":[2]},"bad":[}`, []string{"ok"}, `{"a":[2]}`, Object},
		{`{"bad":[{"x":1],"ok":[2]}`, []string{"ok"}, `[2]`, Array},
		{`[{"bad":[1}, {"ok":[2]}]`, []string{"[1]"}, `{"ok":[2]}`, Object},
		{`[{"ok":[2],"bad":[1}]`, []string{"[0]", "ok"}, `[2]`, Array},
		{`[{"ok":[2]}`, []string{"[0]"}, `{"ok":[2]}`, Object},
	} {
		v, typ, end, err := Get([]byte(tc.doc), tc.path...)
		if string(v) != tc.want || cap(v) != len(v) || typ != tc.typ || end != strings.Index(tc.doc, tc.want)+len(tc.want) || err != nil {
			t.Fatalf("Get(%s, %v) = %q, %v, %d, %v", tc.doc, tc.path, v, typ, end, err)
		}
	}
}

// Verifies: SYS-REQ-089
// MCDC SYS-REQ-089: get_handles_deep_nesting_safely=T, get_input_is_deeply_nested=T => TRUE
// reqproof:proptest parser.scanBlock
func TestSelectedCompositeQuotedAndDeep(t *testing.T) {
	tokens := []string{
		`[{"s":"}\"[}]"}]`,
		`{'s':['}]']}`,
	}
	for depth := 1; depth <= 80; depth++ {
		tokens = append(tokens, strings.Repeat(`[{"x":`, depth)+"0"+strings.Repeat("}]", depth))
	}
	for _, token := range tokens {
		v, _, end, err := Lenient.Get([]byte(token + "[]"))
		if string(v) != token || end != len(token) || err != nil {
			t.Fatalf("quoted or nested token %s = %q, %d, %v", token, v, end, err)
		}
	}
}

// Verifies: SYS-REQ-052
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
func TestSelectedCompositeIteratorRejectsDamagedElement(t *testing.T) {
	calls := 0
	_, err := ArrayEach([]byte(`[ {"bad":[1},2]`), func(v []byte, typ ValueType, off int, err error) {
		calls++
		if v != nil || typ != Object || off != 2 || err != MalformedObjectError {
			t.Fatalf("bad element callback = %q, %v, %d, %v", v, typ, off, err)
		}
	})
	if calls != 1 || err != MalformedObjectError {
		t.Fatalf("array iteration = %d callbacks, %v", calls, err)
	}
}

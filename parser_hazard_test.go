package jsonparser

import (
	"errors"
	"testing"
)

// Verifies: SYS-REQ-017, SYS-REQ-026
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=F, lookup_finishes_without_panic=F, returns_parse_error_for_incomplete_lookup=F => FALSE
func TestGetMalformedScopeTerminates(t *testing.T) {
	// At negative or zero depth no key can match. Searching beyond a
	// complete root must never index an invalid stack position.
	for _, doc := range []string{`}`, `}{"x":1}`, `{}"x":2`, `{}]}"x":0`, `{{{"":`} {
		if got, kind, off, err := Get([]byte(doc), "missing"); got != nil ||
			kind != NotExist || off != -1 || err != KeyPathNotFoundError {
			t.Fatalf("Get(%q, missing) = %q, %v, %d, %v", doc, got, kind, off, err)
		}
	}
	if got, typ, _, err := Get([]byte(`{"x":42}}"y":`), "x"); err != nil || string(got) != "42" || typ != Number {
		t.Fatalf("complete value before trailing damage = %q, %v, %v", got, typ, err)
	}
}

// Verifies: SYS-REQ-022, SYS-REQ-026
// SYS-REQ-022:malformed_input:nominal
// SYS-REQ-022:malformed_input:negative
// SYS-REQ-026:malformed_input:nominal
// SYS-REQ-026:malformed_input:negative
func TestGetIndexAndRecoveryBoundary(t *testing.T) {
	for _, doc := range []string{`{"a":[7],"b":2}`, `{"a":[7],"b":INVALID}`} {
		if value, typ, _, err := Get([]byte(doc), "a", "[0]"); err != nil || string(value) != "7" || typ != Number {
			t.Fatalf("Get(%s) = %q, %v, %v", doc, value, typ, err)
		}
		for _, path := range [][]string{{"a", "["}, {"a", "[x]"}, {"missing"}} {
			value, typ, off, err := Get([]byte(doc), path...)
			if err != KeyPathNotFoundError || value != nil || typ != NotExist || off != -1 {
				t.Fatalf("Get(%s, %q) = %q, %v, %d, %v", doc, path, value, typ, off, err)
			}
		}
	}
}

// Verifies: SYS-REQ-030, SYS-REQ-032
// SYS-REQ-030:empty_input:nominal
// SYS-REQ-032:nominal:nominal
func TestEmptyContainerCallbacks(t *testing.T) {
	stop := errors.New("stop")
	calls := 0
	cb := func(key, value []byte, typ ValueType, _ int) error {
		calls++
		if len(key) != 0 || string(value) != "7" || typ != Number {
			t.Fatalf("unexpected member %q %q %v", key, value, typ)
		}
		return stop
	}
	if err := ObjectEach([]byte(`{"a":{ }}`), cb, "a"); err != nil || calls != 0 {
		t.Fatalf("empty object = %d callbacks, %v", calls, err)
	}
	if err := ObjectEach([]byte(`{"a":{"":7,"next":8}}`), cb, "a"); err != stop || calls != 1 {
		t.Fatalf("nonempty object = %d callbacks, %v", calls, err)
	}
}

// Verifies: SYS-REQ-037
// SYS-REQ-037:malformed_input:nominal
// SYS-REQ-037:malformed_input:negative
func TestParseFloatIncompleteExponent(t *testing.T) {
	if v, err := ParseFloat([]byte("3e+2")); err != nil || v != 300 {
		t.Fatalf("complete exponent = %v, %v", v, err)
	}
	if v, err := ParseFloat([]byte("3e+")); err != MalformedValueError || v != 0 {
		t.Fatalf("missing exponent = %v, %v", v, err)
	}
}

// Verifies: SYS-REQ-042, SYS-REQ-045, SYS-REQ-046
// SYS-REQ-045:sentinel_value_boundary:nominal
// SYS-REQ-046:sentinel_value_boundary:nominal
func TestGetRequiresSelectedCloser(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		kind ValueType
		want error
	}{
		{`"a\"b"`, String, MalformedStringError},
		{`["]"]`, Array, MalformedArrayError},
		{`{"x":"}"}`, Object, MalformedObjectError},
	} {
		doc := []byte(tc.doc)
		if _, kind, off, err := Get(doc); kind != tc.kind || off != len(doc) || err != nil {
			t.Fatalf("complete %s = %v, %d, %v", doc, kind, off, err)
		}
		if v, _, _, err := Get(doc[:len(doc)-1]); err != tc.want || v != nil {
			t.Fatalf("removed final closer from %s = %q, %v, want %v", doc, v, err, tc.want)
		}
	}
}

// Verifies: SYS-REQ-049, SYS-REQ-050
// SYS-REQ-050:truncated_at_value_boundary:nominal
func TestDeleteRequiresParentBoundary(t *testing.T) {
	if got, found := DeleteFound([]byte(`[1,2]`), "[0]"); !found || string(got) != "[2]" {
		t.Fatalf("complete array deletion = %s, %v", got, found)
	}
	const truncated = `[1,`
	if got, found := DeleteFound([]byte(truncated), "[0]"); found || string(got) != truncated {
		t.Fatalf("unfinished array deletion = %s, %v", got, found)
	}
	if got, found := DeleteFound([]byte(`{"a":"cut`), "a"); found || string(got) != `{"a":"cut` {
		t.Fatalf("failed value lookup = %s, %v", got, found)
	}
}

// Verifies: SYS-REQ-052
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=F => FALSE
func TestArrayElementFailureStopsTraversal(t *testing.T) {
	calls := 0
	var failure error
	_, err := ArrayEach([]byte(`[1, nope, 3]`), func(_ []byte, _ ValueType, _ int, err error) {
		if failure != nil {
			t.Fatal("received a later element after an error")
		}
		calls++
		failure = err
	})
	if failure == nil || err != failure || calls != 2 {
		t.Fatalf("expected two callbacks and propagation, got %d, %v, %v", calls, failure, err)
	}
}

// Verifies: SYS-REQ-052, SYS-REQ-053, SYS-REQ-054
// SYS-REQ-054:truncated_mid_element:nominal
// MCDC SYS-REQ-052: array_element_error_returned=F, array_element_lookup_failed=T, array_iteration_stopped_at_error=F => FALSE
func TestIncompleteTraversalRejectsPartialValues(t *testing.T) {
	valid := 0
	_, err := ArrayEach([]byte(`[1,{"x":`), func(_ []byte, _ ValueType, _ int, err error) {
		if err == nil {
			valid++
		}
	})
	if err != MalformedObjectError || valid != 1 {
		t.Fatalf("incomplete array = %d completed elements, %v", valid, err)
	}
	for _, doc := range []string{`{"a":1,"b":2}`, `{"a":1,"b":`} {
		count := 0
		err := ObjectEach([]byte(doc), func(_, _ []byte, _ ValueType, _ int) error {
			count++
			return nil
		})
		if doc[len(doc)-1] == '}' {
			if err != nil || count != 2 {
				t.Fatalf("complete object = %d entries, %v", count, err)
			}
		} else if err == nil || count != 1 {
			t.Fatalf("incomplete object = %d entries, %v", count, err)
		}
	}
}

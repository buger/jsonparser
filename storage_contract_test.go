package jsonparser

import (
	"bytes"
	"testing"
)

// Verifies: SYS-REQ-008
// SYS-REQ-008:api_consistency:nominal
// SYS-REQ-008:api_consistency:negative
func TestEachKeyAgreesWithGetOnDistinctNames(t *testing.T) {
	// Distinct member names avoid imposing any duplicate-selection policy.
	doc := []byte(`{"a":[{"\u0069d":1},null,{"id":false}],"b":[{"id":4}],"metadata":{"id":"x"}}`)
	paths := [][]string{{"a", "[0]", "id"}, {"a", "[1]", "id"}, {"a", "[2]", "id"}, {"a", "[3]", "id"}, {"b", "[0]"}, {"metadata", "id"}}
	seen := make([]bool, len(paths))
	EachKey(doc, func(i int, v []byte, k ValueType, err error) {
		if i < 0 || i >= len(paths) || seen[i] {
			t.Fatalf("unexpected callback %d", i)
		}
		seen[i] = true
		want, kind, _, lookupErr := Get(doc, paths[i]...)
		if err != nil || lookupErr != nil || kind != k || !bytes.Equal(want, v) {
			t.Errorf("EachKey(%v) = %q, %v, %v; Get = %q, %v, %v", paths[i], v, k, err, want, kind, lookupErr)
		}
	}, paths...)
	for i, p := range paths {
		_, _, _, err := Get(doc, p...)
		missing := i == 1 || i == 3
		if (missing && err != KeyPathNotFoundError) || (!missing && err != nil) || seen[i] == missing {
			t.Errorf("path %v: Get error %v, callback %v, want missing %v", p, err, seen[i], missing)
		}
	}
}

// Verifies: SYS-REQ-009
// SYS-REQ-009:no_input_mutation:nominal
// SYS-REQ-009:no_input_mutation:negative
func TestSetKeepsStorageAcrossArrayGrowth(t *testing.T) {
	doc, snapshot := inputWithSpareCapacity(`{"a":[1,2],"b":[3]}`)
	result, err := Set(doc, []byte("4"), "a", "[7]")
	if err != nil || string(result) != `{"a":[1,2,4],"b":[3]}` {
		t.Fatalf("Set = %s, %v", result, err)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
	result[0] = '!'
	assertBackingArrayUnchanged(t, doc, snapshot)
	if _, err := Set(doc, []byte("0")); err != KeyPathNotFoundError {
		t.Fatalf("Set without path = %v", err)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
}

// Verifies: SYS-REQ-010
// SYS-REQ-010:no_input_mutation:nominal
// SYS-REQ-010:no_input_mutation:negative
func TestDeleteKeepsStorageAcrossArrayRemoval(t *testing.T) {
	doc, snapshot := inputWithSpareCapacity(`{"a":[1,2],"b":[3]}`)
	result := Delete(doc, "a", "[0]")
	if string(result) != `{"a":[2],"b":[3]}` {
		t.Fatalf("Delete = %s", result)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
	result[0] = '!'
	assertBackingArrayUnchanged(t, doc, snapshot)
	if result := Delete(doc, "a", "[7]"); !bytes.Equal(result, doc) {
		t.Fatalf("missing index = %s", result)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
}

// Verifies: SYS-REQ-008, SYS-REQ-113
// SYS-REQ-008:api_consistency:negative
func TestEachKeyDoesNotReparseArrayStrings(t *testing.T) {
	doc := []byte(`["[1]",[2],"[false]",null]`)
	paths := [][]string{{"[0]", "[0]"}, {"[1]", "[0]"}, {"[2]", "[0]"}, {"[3]", "[0]"}, {"[0]"}}
	for _, withErr := range []bool{false, true} {
		var mask int
		check := func(i int, v []byte, k ValueType, e error) {
			if i != 1 && i != 4 || mask&(1<<i) != 0 {
				t.Fatalf("callback for missing or repeated path %d: %q", i, v)
			}
			mask |= 1 << i
			want, kind, _, err := Get(doc, paths[i]...)
			if e != nil || err != nil || kind != k || !bytes.Equal(want, v) {
				t.Fatal(i, v, k, e, err)
			}
		}
		if withErr {
			if err := EachKeyErr(doc, func(i int, v []byte, k ValueType, e error) error { check(i, v, k, e); return nil }, paths...); err != nil {
				t.Fatal(err)
			}
		} else {
			EachKey(doc, check, paths...)
		}
		if mask != 1<<1|1<<4 {
			t.Fatal(mask)
		}
	}
}

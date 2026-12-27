package apitest

import (
	"testing"

	jp "github.com/buger/jsonparser"
)

// =============================================================================
// Coverage closure tests for fuzz harness functions
// =============================================================================
//
// The proof coverage tool maps requirement annotations in fuzz.go to coverage
// data. Fuzz functions that are never called during unit tests show 0% line
// coverage, dragging the per-requirement score below the 80% threshold. These
// tests exercise every branch of the uncovered fuzz harness functions.

// Verifies: SYS-REQ-008 [fuzz]
// MCDC SYS-REQ-008: N/A
func TestFuzzEachKeyHarnessCoverage(t *testing.T) {
	// FuzzEachKey exercises EachKey with 12 hard-coded paths against
	// arbitrary data. The function always returns 1 regardless of whether
	// paths are found. Exercise it with data that matches some paths and
	// data that matches none.

	// Case 1: well-formed JSON matching several of the hard-coded paths
	data := []byte(`{
		"name": "test",
		"order": 1,
		"nested": {"a": 1, "b": 2, "nested3": {"b": 3}},
		"nested2": {"a": 4},
		"arr": [{"b": 5}, {"b": 6}],
		"arrInt": [0, 1, 2, 3, 4, 5]
	}`)
	if got := jp.FuzzEachKey(data); got != 1 {
		t.Fatalf("FuzzEachKey with matching paths = %d, want 1", got)
	}

	// Case 2: empty JSON object, no paths match
	if got := jp.FuzzEachKey([]byte(`{}`)); got != 1 {
		t.Fatalf("FuzzEachKey with empty object = %d, want 1", got)
	}

	// Case 3: malformed JSON -- EachKey returns -1 internally but the
	// fuzz harness still returns 1 (it ignores the return value)
	if got := jp.FuzzEachKey([]byte(`{`)); got != 1 {
		t.Fatalf("FuzzEachKey with malformed JSON = %d, want 1", got)
	}
}

// Verifies: SYS-REQ-010 [fuzz]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestFuzzDeleteHarnessCoverage(t *testing.T) {
	// FuzzDelete calls Delete(data, "test") and always returns 1.
	// Exercise it with data that contains and does not contain the key.

	// Case 1: data contains the "test" key -- Delete removes it
	const original = `{"test":"value","other":"keep"}`
	data := []byte(original)
	if out, ok := jp.DeleteFound(data, "test"); !ok || string(out) != `{"other":"keep"}` || string(jp.Delete(data, "test")) != string(out) || string(data) != original {
		t.Fatalf("delete of test = %q, %t, source %q", out, ok, data)
	}
	if got := jp.FuzzDelete(data); got != 1 {
		t.Fatalf("FuzzDelete with existing key = %d, want 1", got)
	}

	// Case 2: data does not contain the "test" key -- Delete returns data unchanged
	if got := jp.FuzzDelete([]byte(`{"other":"value"}`)); got != 1 {
		t.Fatalf("FuzzDelete with missing key = %d, want 1", got)
	}

	// Case 3: empty JSON object
	if got := jp.FuzzDelete([]byte(`{}`)); got != 1 {
		t.Fatalf("FuzzDelete with empty object = %d, want 1", got)
	}
}

// Verifies: SYS-REQ-007 [fuzz]
// MCDC SYS-REQ-007: N/A
func TestFuzzObjectEachHarnessCoverage(t *testing.T) {
	// FuzzObjectEach calls ObjectEach with a no-op callback and returns 1.
	// Exercise it with various inputs covering both branches.

	// Case 1: well-formed JSON object with entries
	data := []byte(`{"key1":"value1","key2":42}`)
	if got := jp.FuzzObjectEach(data); got != 1 {
		t.Fatalf("FuzzObjectEach with valid object = %d, want 1", got)
	}

	// Case 2: empty JSON object -- ObjectEach returns nil immediately
	if got := jp.FuzzObjectEach([]byte(`{}`)); got != 1 {
		t.Fatalf("FuzzObjectEach with empty object = %d, want 1", got)
	}

	// Case 3: malformed input -- ObjectEach returns an error, but
	// the fuzz harness ignores the return value of ObjectEach
	if got := jp.FuzzObjectEach([]byte(`not json`)); got != 1 {
		t.Fatalf("FuzzObjectEach with malformed input = %d, want 1", got)
	}
}

// =============================================================================
// MC/DC witness row closure for SYS-REQ-010
// =============================================================================
//
// SYS-REQ-010 has 3 MC/DC rows; row 2 (Delete without path returns empty) is
// already covered by TestDelete. Rows 1 and 3 need explicit witnesses.

// Verifies: SYS-REQ-010 [boundary]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=F, delete_returns_empty_document_without_path=T => TRUE
func TestMCDC_SYS_REQ_010_Row1_NoPathNoEmpty(t *testing.T) {
	// A nonempty source distinguishes clearing the root from a no-op.
	data := []byte(`{"a":1}`)
	out, found := jp.DeleteFound(data)
	if !found || len(out) != 0 || len(jp.Delete(data)) != 0 || string(data) != `{"a":1}` {
		t.Fatalf("delete root = %q, %t, source %q", out, found, data)
	}
	result := jp.Delete([]byte{})
	if len(result) != 0 {
		t.Fatalf("Delete(empty, no path) returned %d bytes, want 0", len(result))
	}
}

// Verifies: SYS-REQ-010 [boundary]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestMCDC_SYS_REQ_010_Row3_PathProvided(t *testing.T) {
	data := []byte(`{"a":1,"b":2}`)
	result := jp.Delete(data, "a")
	if out, found := jp.DeleteFound(data, "a"); !found || string(out) != `{"b":2}` || string(result) != string(out) || string(data) != `{"a":1,"b":2}` {
		t.Fatalf("delete a = %q, %t, source %q", out, found, data)
	}
	if len(result) == 0 {
		t.Fatal("Delete with valid path returned empty, want non-empty")
	}
	// Verify "a" was actually removed
	_, _, _, err := jp.Get(result, "a")
	if err != jp.KeyPathNotFoundError {
		t.Fatalf("expected key 'a' to be deleted, got err = %v", err)
	}
}

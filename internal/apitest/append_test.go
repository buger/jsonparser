package apitest

import (
	"bytes"
	"errors"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendTopLevelArray(t *testing.T) {
	got, err := jp.Append([]byte(`[1,2,3]`), []byte(`4`))
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if want := `[1,2,3,4]`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
	if viaIndex, e := jp.Set([]byte(`[1,2,3]`), []byte(`4`), "[3]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendEmptyArray(t *testing.T) {
	got, err := jp.Append([]byte(`[]`), []byte(`1`))
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if want := `[1]`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
	if viaIndex, e := jp.Set([]byte(`[]`), []byte(`1`), "[0]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendNestedArray(t *testing.T) {
	got, err := jp.Append([]byte(`{"items":[1,2]}`), []byte(`3`), "items")
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if want := `{"items":[1,2,3]}`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
	if viaIndex, e := jp.Set([]byte(`{"items":[1,2]}`), []byte(`3`), "items", "[2]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendObject(t *testing.T) {
	got, err := jp.Append([]byte(`{"users":[]}`), []byte(`{"name":"Bob"}`), "users")
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if want := `{"users":[{"name":"Bob"}]}`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
	if viaIndex, e := jp.Set([]byte(`{"users":[]}`), []byte(`{"name":"Bob"}`), "users", "[0]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendString(t *testing.T) {
	got, err := jp.Append([]byte(`{"tags":["a"]}`), jp.Escape("b"), "tags")
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if want := `{"tags":["a","b"]}`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
	if viaIndex, e := jp.Set([]byte(`{"tags":["a"]}`), jp.Escape("b"), "tags", "[1]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

// Verifies: SYS-REQ-009 (Append delegates missing array creation to Set)
// reqproof:proptest:skip
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestAppendCreatePath(t *testing.T) {
	got, err := jp.Append([]byte(`{"a":{}}`), []byte(`1`), "a", "items")
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if want := `{"a":{"items":[1]}}`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
}

// Verifies: SYS-REQ-009 (Append checks the existing target type)
// reqproof:proptest:skip
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestAppendNonArrayError(t *testing.T) {
	got, err := jp.Append([]byte(`{"a":1}`), []byte(`2`), "a")
	if !errors.Is(err, jp.MalformedArrayError) {
		t.Fatalf("Append error = %v, want %v", err, jp.MalformedArrayError)
	}
	if got != nil {
		t.Fatalf("Append result = %s, want nil", got)
	}
	// A missing target can be created. An existing scalar must survive.
	if out, e := jp.Append([]byte(`{"a":1}`), []byte("2"), "b"); e != nil || string(out) != `{"a":1,"b":[2]}` {
		t.Fatalf("missing array: %s, %v", out, e)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendRoundTrip(t *testing.T) {
	got, err := jp.Append([]byte(`[1,2]`), []byte(`{"id":3}`))
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}

	last, dataType, _, err := jp.Get(got, "[2]")
	if err != nil {
		t.Fatalf("Get appended value returned error: %v", err)
	}
	if dataType != jp.Object {
		t.Fatalf("Get appended value type = %v, want %v", dataType, jp.Object)
	}
	if want := `{"id":3}`; string(last) != want {
		t.Fatalf("Get appended value = %s, want %s", last, want)
	}
	if viaIndex, e := jp.Set([]byte(`[1,2]`), []byte(`{"id":3}`), "[2]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendMultiple(t *testing.T) {
	got := []byte(`[]`)
	var err error
	for i, value := range []string{"1", "2", "3"} {
		indexed, e := jp.Set(got, []byte(value), []string{"[0]", "[1]", "[2]"}[i])
		got, err = jp.Append(got, []byte(value))
		if e != nil || !bytes.Equal(indexed, got) {
			t.Fatalf("step %d Set at length: %s, %v, want %s", i, indexed, e, got)
		}
		if err != nil {
			t.Fatalf("Append %s returned error: %v", value, err)
		}
	}
	if want := `[1,2,3]`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
}

// Verifies: SYS-REQ-110 (Set/array append)
// reqproof:proptest:skip
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendDoesNotMutateInput(t *testing.T) {
	input := []byte(`{"items":[1,2]}`)
	original := bytes.Clone(input)

	got, err := jp.Append(input, []byte(`3`), "items")
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}
	if !bytes.Equal(input, original) {
		t.Fatalf("Append mutated input: got %s, want %s", input, original)
	}
	if want := `{"items":[1,2,3]}`; string(got) != want {
		t.Fatalf("Append result = %s, want %s", got, want)
	}
	if viaIndex, e := jp.Set([]byte(`{"items":[1,2]}`), []byte(`3`), "items", "[2]"); e != nil || !bytes.Equal(viaIndex, got) {
		t.Fatalf("Set at length: %s, %v, want %s", viaIndex, e, got)
	}
}

package jsonparser

import (
	"strings"
	"testing"
)

// A suffix miss must unwind every indexed scope before trying the next
// duplicate parent. The first complete match fixes the edit location too.
// Verifies: SYS-REQ-089, SYS-REQ-001, SYS-REQ-033
// MCDC SYS-REQ-089: get_handles_deep_nesting_safely=T, get_input_is_deeply_nested=T => TRUE
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// reqproof:proptest parser.scanKeyScope, parser.walkArray
func TestIndexedScopeUnwindsToDuplicateParent(t *testing.T) {
	for _, depth := range []int{1, 2, 3, 4, 5, 8, 16, 32, 63, 64, 65, 128} {
		open, close := strings.Repeat("[", depth), strings.Repeat("]", depth)
		path := []string{"items"}
		for i := 0; i < depth; i++ {
			path = append(path, "[0]")
		}
		path = append(path, "id")
		prefix := `{"items":` + open + `{"other":0}` + close + `,"items":` + open + `{"keep":1`
		suffix := `}` + close + `,"items":` + open + `{"id":3}` + close + `}`
		const member = `,"id":"雪"`
		doc := []byte(prefix + member + suffix)
		if v, typ, end, err := Get(doc, path...); err != nil || string(v) != "雪" || cap(v) != len(v) || typ != String || end != len(prefix)+len(member) {
			t.Fatalf("Get returned %q, %v, %d, %v", v, typ, end, err)
		}
		if out, err := Set(doc, []byte("7"), path...); err != nil || string(out) != prefix+`,"id":7`+suffix {
			t.Fatalf("Set changed the wrong member: %s, %v", out, err)
		}
		if out, found := DeleteFound(doc, path...); !found || string(out) != prefix+suffix || string(doc) != prefix+member+suffix {
			t.Fatalf("DeleteFound changed the wrong member: %s, %t", out, found)
		}
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-021
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-021: array_index_is_in_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_value_from_in_bounds_array_index=T => TRUE
func TestIndexedScopeResumesWithinSelectedElement(t *testing.T) {
	const src = `[{"a":[{}],"a":[{"x":2}]},{"a":[{"y":3}]}]`
	doc := []byte(src)
	if offset, parent, err := searchKeyLocation(DefaultConfig, doc, nil, false); offset != 0 || parent != -1 || err != nil {
		t.Fatalf("root location = %d, %d, %v", offset, parent, err)
	}
	if v, typ, end, err := Get(doc, "[0]", "a", "[0]", "x"); err != nil || typ != Number || string(v) != "2" || end != strings.IndexByte(src, '2')+1 {
		t.Fatalf("inner duplicate = %q, %v, %d, %v", v, typ, end, err)
	}
	if v, typ, end, err := Get(doc, "[0]", "a", "[0]", "y"); v != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Fatalf("escaped selected element: %q, %v, %d, %v", v, typ, end, err)
	}
}

// Verifies: SYS-REQ-051
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestIndexedScopeUnfinishedParent(t *testing.T) {
	const src = `[{"x":1},`
	doc := []byte(src)
	if v, _, _, err := Get(doc, "[0]", "x"); err != nil || string(v) != "1" {
		t.Fatalf("complete child = %q, %v", v, err)
	}
	if v, _, _, err := Get(doc, "[0]", "absent"); v != nil || err != KeyPathNotFoundError {
		t.Fatalf("incomplete parent miss = %q, %v", v, err)
	}
	if out, err := Set(doc, []byte("2"), "[0]", "x"); out != nil || err != MalformedArrayError || string(doc) != src {
		t.Fatalf("edit without parent close returned %s, %v", out, err)
	}
}

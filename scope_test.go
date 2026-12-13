package jsonparser

import "testing"

// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-114
func TestScopedArrayLookupPreservesObjectKeys(t *testing.T) {
	for _, key := range []string{"[tag]", "[0]", "[prefix"} {
		t.Run(key, func(t *testing.T) {
			path, err := CompilePath(`$.a."` + key + `"`)
			if err != nil {
				t.Fatal(err)
			}
			doc := []byte(`{"a":{"` + key + `":4,"keep":5},"b":[7]}`)
			got, _, _, err := path.Get(doc)
			if err != nil || string(got) != "4" {
				t.Errorf("Get = %s, %v", got, err)
			}
			updated, err := path.Set(doc, []byte("99"))
			if err != nil || string(updated) != `{"a":{"`+key+`":99,"keep":5},"b":[7]}` {
				t.Errorf("Set = %s, %v", updated, err)
			}
		})
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-034, SYS-REQ-010
// SYS-REQ-016:missing_path:negative
func TestScopedArrayLookupPreservesSiblings(t *testing.T) {
	const doc = `{"a":1,"b":[7]}`
	value, typ, offset, err := Get([]byte(doc), "a", "[0]")
	if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
		t.Errorf("Get = %s, %v, %d, %v", value, typ, offset, err)
	}
	got, found := DeleteFound([]byte(doc), "a", "[0]")
	if found || string(got) != doc {
		t.Errorf("DeleteFound = %s, %v", got, found)
	}
	updated, err := Set([]byte(doc), []byte("99"), "a", "[0]")
	// The established scalar replacement policy must leave b untouched.
	if err != nil || string(updated) != `{"a":[99],"b":[7]}` {
		t.Errorf("Set = %s, %v", updated, err)
	}
}

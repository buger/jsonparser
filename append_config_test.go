package jsonparser

import "testing"

// Verifies: SYS-REQ-115 (config-aware parsing)
func TestConfigAppend(t *testing.T) {
	// A lenient document that the strict package-level Append cannot read:
	// single-quoted strings throughout.
	data := []byte(`{'items':['a'],'name':'x'}`)

	got, err := Lenient.Append(data, []byte(`'b'`), "items")
	if err != nil {
		t.Fatalf("Lenient.Append existing array: %v", err)
	}
	if want := `{'items':['a','b'],'name':'x'}`; string(got) != want {
		t.Errorf("Lenient.Append existing array = %s, want %s", got, want)
	}

	// A missing path is created through the config-aware Set, so the
	// surrounding single-quoted members are preserved as-is.
	got, err = Lenient.Append(data, []byte(`1`), "extra")
	if err != nil {
		t.Fatalf("Lenient.Append missing path: %v", err)
	}
	if want := `{'items':['a'],'name':'x',"extra":[1]}`; string(got) != want {
		t.Errorf("Lenient.Append missing path = %s, want %s", got, want)
	}

	if _, err := Append(data, []byte(`'b'`), "items"); err == nil {
		t.Error("strict Append accepted a single-quoted document")
	}
}

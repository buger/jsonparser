package apitest

import (
	"testing"

	jp "github.com/buger/jsonparser"
)

// A closing bracket inside a damaged object cannot close an enclosing
// array. Even if the requested value can be read, a mutation needs the
// array to end after that value.
//
// Verifies: SYS-REQ-056, SYS-REQ-051, SYS-REQ-068
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestIndexedMutationRequiresClosingBracketAfterValue(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
	}{
		{`[{"a":]},1`, []string{"[1]"}},
		{`[{"a":]},1  `, []string{"[1]"}},
		{`[{"a":]},1 ,2`, []string{"[1]"}},
		{`[{"a":]}`, []string{"[0]"}},
		{`[1,{"a":]}`, []string{"[0]"}},
		{`[{"a":]},1`, []string{"[9]"}},
		{`[{"a":]},1]`, []string{"[9]"}},
		{`[{"a":]},1`, []string{"[18446744073709551616]"}},
		// Counting only braces would mistake the object for a complete
		// element and accept a bracket that belongs to the inner array.
		{`[0,{"a":[}]`, []string{"[0]"}},
		{`[0,{"a":[}]`, []string{"[1]"}},
		{`[0,{"a":[}]`, []string{"[9]"}},
		{`{"list":[{"a":]},1 `, []string{"list", "[1]"}},
		{`[{"a":]},{"x":1}`, []string{"[1]", "x"}},
	} {
		data := []byte(tc.doc)
		if got, err := jp.Set(data, []byte("2"), tc.path...); got != nil || err != jp.MalformedArrayError || string(data) != tc.doc {
			t.Errorf("Set(%q, %q) = %q, %v, input %q, want no output and MalformedArrayError", tc.doc, tc.path, got, err, data)
		}
		data = []byte(tc.doc)
		if got, found := jp.DeleteFound(data, tc.path...); found || string(got) != tc.doc || string(data) != tc.doc {
			t.Errorf("DeleteFound(%q, %q) = %q, %v, input %q, want unchanged and false", tc.doc, tc.path, got, found, data)
		}
	}

	// In a complete document the inner bracket is string content.
	const doc = `[{"a":"]"},1]`
	if got, err := jp.Set([]byte(doc), []byte("2"), "[1]"); err != nil || string(got) != `[{"a":"]"},2]` {
		t.Errorf("Set with quoted bracket = %q, %v", got, err)
	}
	if got, found := jp.DeleteFound([]byte(doc), "[1]"); !found || string(got) != `[{"a":"]"}]` {
		t.Errorf("DeleteFound with quoted bracket = %q, %v", got, found)
	}
}

// Verifies: SYS-REQ-115, SYS-REQ-051, SYS-REQ-056
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestIndexedMutationHonorsConfiguredQuotes(t *testing.T) {
	// The apostrophe is escaped. All following brackets and braces
	// inside that string must be ignored when matching delimiters.
	const first = `{'a':'it\'s ]{['}`
	const doc = "[" + first + ",1]"
	data := []byte(doc)
	if _, err := jp.DefaultConfig.GetString(data, "[0]", "a"); err == nil {
		t.Fatal("default reader accepted single quotes")
	}
	if got, err := jp.Lenient.GetString(data, "[0]", "a"); err != nil || got != "it's ]{[" {
		t.Fatalf("lenient string = %q, %v", got, err)
	}
	if got, err := jp.Lenient.Set(data, []byte("2"), "[1]"); err != nil || string(got) != "["+first+",2]" {
		t.Errorf("Set with quoted delimiters = %q, %v", got, err)
	}
	if got := jp.Lenient.Delete(data, "[1]"); string(got) != "["+first+"]" {
		t.Errorf("Delete with quoted delimiters = %q", got)
	}
	if string(data) != doc {
		t.Errorf("input changed to %q", data)
	}
	unfinished := doc[:len(doc)-1]
	if got, err := jp.Lenient.Set([]byte(unfinished), []byte("2"), "[1]"); got != nil || err != jp.MalformedArrayError {
		t.Errorf("Set in unfinished array = %q, %v", got, err)
	}
	if got := jp.Lenient.Delete([]byte(unfinished), "[1]"); string(got) != unfinished {
		t.Errorf("Delete in unfinished array = %q", got)
	}
}

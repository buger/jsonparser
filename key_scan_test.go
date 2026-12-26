package jsonparser

import "testing"

// Verifies: SYS-REQ-016, SYS-REQ-051
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestKeyScanStops(t *testing.T) {
	// scanKeyScope must dispatch every delimiter even when single quotes
	// are disabled or a closing bracket only matters to mutations.
	for i := 0; i < 256; i++ {
		want := false
		switch byte(i) {
		case '"', '\'', '{', '}', '[', ']', ':':
			want = true
		}
		if got := keyScanStop[i]; got != want {
			t.Errorf("keyScanStop[%#02x] = %t, want %t", i, got, want)
		}
	}

	const prefix = `{"n":-12.75e+3`
	if v, typ, end, err := Get([]byte(prefix+"}"), "missing"); v != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Errorf("missing path after number returned %q, %v, %d, %v", v, typ, end, err)
	}
	if out, err := Set([]byte(prefix+"]"), []byte("1"), "missing"); out != nil || err != MalformedObjectError {
		t.Errorf("unexpected edit after unmatched bracket: %q, %v", out, err)
	}
	if out, err := Set([]byte(prefix), []byte("1"), "missing"); out != nil || err == nil || err == KeyPathNotFoundError {
		t.Errorf("unexpected edit after truncated number field: %q, %v", out, err)
	}
}

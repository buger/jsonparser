package jsonparser

import "testing"

// Verifies: SYS-REQ-016, SYS-REQ-051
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
}

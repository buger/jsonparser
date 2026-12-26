package jsonparser

import (
	"testing"
)

// =============================================================================
// Code-level MC/DC supplement tests.
// =============================================================================
//
// These tests drive specific branch combinations reported as gaps by
// `proof mcdc report --view hotspots`. They target:
//   - lastToken / tokenStart / tokenEnd whitespace branches
//   - createInsertComponent / calcAllocateSpace (len(keys[i]) > 0)

// -----------------------------------------------------------------------------
// tokenStart / tokenEnd — direct unit tests to drive the short-circuit gaps.
// These helpers are reachable from the parser but the short-circuit operands
// only fire under very specific trailing/leading byte patterns, so we drive
// them directly here.
// -----------------------------------------------------------------------------

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartDirect(t *testing.T) {
	// Each input ends with the targeted delimiter byte, so tokenStart's
	// for-loop returns that index with the corresponding c != <delim>
	// operand as the independent flipper.
	cases := map[byte]int{
		'\n': tokenStart([]byte("abc\n")), // 10
		'\r': tokenStart([]byte("abc\r")), // 13
		'\t': tokenStart([]byte("abc\t")), // 9
	}
	for delim, got := range cases {
		doc := []byte(`{"a":` + string(delim) + `123}`)
		if v, k, end, e := Get(doc, "a"); e != nil || string(v) != "123" || k != Number || end != len(doc)-1 || cap(v) != len(v) {
			t.Errorf("%q: %q, %v, %d, %v", doc, v, k, end, e)
		}
		if got != 3 {
			t.Errorf("tokenStart with trailing %q returned %d, want 3", delim, got)
		}
	}
	// Baseline row: no delimiter present, falls through to return 0.
	if got := tokenStart([]byte("abc")); got != 0 {
		t.Errorf("tokenStart(abc) = %d, want 0", got)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenEndDirect(t *testing.T) {
	// tokenEnd scans forward looking for a delimiter. Drive the c != 9
	// (TAB) operand as the independent flipper.
	if got := tokenEnd([]byte("abc\t")); got != 3 {
		t.Errorf("tokenEnd(abc\\t) = %d, want 3", got)
	}
	doc := []byte("{\"a\":123\t}")
	if v, k, end, e := Get(doc, "a"); e != nil || string(v) != "123" || k != Number || end != len(doc)-2 || cap(v) != len(v) {
		t.Errorf("%q: %q, %v, %d, %v", doc, v, k, end, e)
	}
}

// -----------------------------------------------------------------------------
// lastToken / tokenStart / tokenEnd — drive each whitespace branch.
// `lastToken` is reached via Set on a top-level key of a non-empty object that
// has trailing whitespace; `tokenStart`/`tokenEnd` are reached via Get on
// inputs whose first/last bytes are the targeted whitespace.
// -----------------------------------------------------------------------------

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenNewline(t *testing.T) {
	// Set a top-level key on an object with trailing '\n' whitespace forces
	// lastToken to walk past '\n' (c == '\n' = T branch).
	if got, err := Set([]byte("{\"a\":1}\n"), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42}\n" {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenCarriageReturn(t *testing.T) {
	if got, err := Set([]byte("{\"a\":1}\r"), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42}\r" {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenTab(t *testing.T) {
	if got, err := Set([]byte("{\"a\":1}\t"), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42}\t" {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenSpace(t *testing.T) {
	// Space is the already-covered T branch; keep it as the baseline row.
	if got, err := Set([]byte("{\"a\":1} "), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42} " {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartNewline(t *testing.T) {
	// Leading '\n' before the value exercises the c != 10 short-circuit gap
	// in tokenStart (parser.go:173).
	if v, k, end, err := Get([]byte("\n{\"a\":1}"), "a"); err != nil || k != Number || string(v) != "1" || end != 7 || cap(v) != len(v) {
		t.Fatalf("selection: %q, %v, %d, %v", v, k, end, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartCarriageReturn(t *testing.T) {
	if v, k, end, err := Get([]byte("\r{\"a\":1}"), "a"); err != nil || k != Number || string(v) != "1" || end != 7 || cap(v) != len(v) {
		t.Fatalf("selection: %q, %v, %d, %v", v, k, end, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartTab(t *testing.T) {
	if v, k, end, err := Get([]byte("\t{\"a\":1}"), "a"); err != nil || k != Number || string(v) != "1" || end != 7 || cap(v) != len(v) {
		t.Fatalf("selection: %q, %v, %d, %v", v, k, end, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenEndTab(t *testing.T) {
	// A bare scalar terminated by TAB drives the c != 9 branch in tokenEnd
	// (parser.go:53).
	if _, _, _, err := Get([]byte("1\t")); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	doc := []byte("{\"a\":1\t}")
	if v, k, end, e := Get(doc, "a"); e != nil || string(v) != "1" || k != Number || end != len(doc)-2 || cap(v) != len(v) {
		t.Errorf("%q: %q, %v, %d, %v", doc, v, k, end, e)
	}
}

// -----------------------------------------------------------------------------
// createInsertComponent / calcAllocateSpace — direct call to drive the
// `len(keys[i]) > 0` short-circuit gap with an empty intermediate key.
// -----------------------------------------------------------------------------

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_CreateInsertComponentEmptyKey(t *testing.T) {
	// Direct invocation with an empty-string intermediate key drives the
	// `len(keys[i]) > 0` operand to F.
	keys := []string{"a", "", "b"}
	got := createInsertComponent(keys, []byte(`42`), false, false)
	if len(got) == 0 {
		t.Fatal("expected non-empty result from createInsertComponent")
	}
	if out, err := Set([]byte(`{"keep":1}`), []byte("42"), keys...); err != nil || string(out) != `{"keep":1,"a":{"":{"b":42}}}` {
		t.Fatalf("empty key insertion: %q, %v", out, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_CalcAllocateSpaceEmptyKey(t *testing.T) {
	keys := []string{"a", "", "b"}
	if got := calcAllocateSpace(keys, []byte(`42`), false, false); got <= 0 {
		t.Fatalf("expected positive allocation, got %d", got)
	}
	if out, err := Set([]byte(`{"keep":1}`), []byte("42"), keys...); err != nil || string(out) != `{"keep":1,"a":{"":{"b":42}}}` {
		t.Fatalf("empty key insertion: %q, %v", out, err)
	}
}

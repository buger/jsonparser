package jsonparser

import (
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-027
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=F, returns_value_type_error=F => TRUE [no-action: the 1e token returns Number at offset 7 with a nil classification error before conversion]
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=T, returns_value_type_error=T => TRUE
func TestRawNumberClassification(t *testing.T) {
	data := []byte(`{"n":1e}`)
	v, typ, end, err := Get(data, "n")
	if string(v) != "1e" || typ != Number || end != 7 || err != nil {
		t.Fatalf("raw number = %q, %v, %d, %v", v, typ, end, err)
	}
	if n, err := GetFloat(data, "n"); n != 0 || err != MalformedValueError {
		t.Fatalf("incomplete exponent converted to %v, %v", n, err)
	}
	if v, typ, end, err := Get([]byte(`{"n":truex}`), "n"); v != nil || typ != Unknown || end != 5 || err != UnknownValueTypeError {
		t.Fatalf("unknown literal = %q, %v, %d, %v", v, typ, end, err)
	}
}

// Verifies: SYS-REQ-031
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestRawMemberValidation(t *testing.T) {
	calls := 0
	err := ObjectEach([]byte(`{"a":"\q","b":1e}`), func(k, v []byte, typ ValueType, end int) error {
		calls++
		if string(k) != "a" || string(v) != `\q` || typ != String || end != 9 {
			t.Fatalf("raw member = %q, %q, %v, %d", k, v, typ, end)
		}
		if s, err := ParseString(v); s != "" || err != MalformedValueError {
			t.Fatalf("decoded invalid escape = %q, %v", s, err)
		}
		return nil
	})
	if calls != 1 || err != MalformedObjectError {
		t.Fatalf("invalid number reached visitor or lost error, calls=%d err=%v", calls, err)
	}
	if err := ObjectEach([]byte(`{"\q":1}`), func([]byte, []byte, ValueType, int) error {
		t.Fatal("visited key with invalid escape")
		return nil
	}); err != MalformedStringEscapeError {
		t.Fatalf("invalid key error = %v", err)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestCompiledEachKeyReportsTokenError(t *testing.T) {
	path, err := CompilePath("$.a")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = path.EachKey([]byte(`{"a":"unfinished`), func(i int, v []byte, typ ValueType, err error) {
		calls++
		if i != 0 || v != nil || typ != String || err != MalformedStringError {
			t.Fatalf("callback = %d, %q, %v, %v", i, v, typ, err)
		}
	})
	if err != nil || calls != 1 {
		t.Fatalf("compiled traversal = %d calls, %v", calls, err)
	}
}

// WriteToBuffer is a helper used in SYS-REQ-009. Its result is the source size.
// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestWriteToBufferShortDestination(t *testing.T) {
	// Set sizes the buffer before writing a quoted member. An advance by
	// the wrong length would move the following colon or value.
	if got, err := Set([]byte(`{"y":0}`), []byte("1"), `a"b`); err != nil || string(got) != `{"y":0,"a\"b":1}` {
		t.Fatalf("insert = %s, %v", got, err)
	}
	buf := []byte("xyz")
	if n := WriteToBuffer(buf[:1], "ab"); n != 2 || string(buf) != "ayz" {
		t.Fatalf("short copy = %d, %q", n, buf)
	}
	if n := WriteToBuffer(nil, "ab"); n != 2 {
		t.Fatalf("empty destination returned %d", n)
	}
}

// The string value retains escapes even when iteration reaches the closing brace.
// Verifies: SYS-REQ-031
// MCDC SYS-REQ-031: addressed_object_is_well_formed=T, malformed_object_input_returns_error=F => TRUE
func TestRawMemberDecodingIsSeparate(t *testing.T) {
	data := []byte(`{"a":"\q"}`)
	calls := 0
	err := ObjectEach(data, func(k, v []byte, typ ValueType, end int) error {
		calls++
		if string(k) != "a" || string(v) != `\q` || typ != String || end != 9 {
			t.Fatalf("member = %q %q %v %d", k, v, typ, end)
		}
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
	if text, err := GetString(data, "a"); text != "" || err != MalformedValueError {
		t.Fatalf("GetString = %q, %v", text, err)
	}
}

// Verifies: SYS-REQ-051
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestValueScannerStopsBeforeSibling(t *testing.T) {
	if v, err := Set([]byte(`{"a":[1`), []byte("0"), "a"); err != MalformedArrayError || v != nil {
		t.Fatalf("truncated array edit = %s, %v", v, err)
	}
	for data, want := range map[string]int{`["]"],7`: 5, `{"k":"}"},7`: 9, `[{]`: -1, `{[}`: -1} {
		if n := mutationEnd(DefaultConfig, []byte(data)); n != want {
			t.Errorf("mutationEnd(%s) = %d, want %d", data, n, want)
		}
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestBracketNamedMemberTraversal(t *testing.T) {
	calls := 0
	offset := EachKey([]byte(`{"[tag]":3}`), func(idx int, v []byte, typ ValueType, err error) {
		calls++
		if idx != 0 || string(v) != "3" || typ != Number || err != nil {
			t.Fatalf("member = %d %q %v %v", idx, v, typ, err)
		}
	}, []string{"[tag]"}, []string{"absent"})
	if offset != -1 {
		t.Fatalf("missing request offset = %d", offset)
	}
	if calls != 1 {
		t.Fatalf("callbacks = %d", calls)
	}
}

// Verifies: SYS-REQ-037, SYS-REQ-038
// MCDC SYS-REQ-037: raw_float_token_is_well_formed=F, returns_parsefloat_error=T => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=T, returns_parsestring_error=F => TRUE
func TestTokenConversionBackends(t *testing.T) {
	if n, err := ParseFloat([]byte("1e")); n != 0 || err != MalformedValueError {
		t.Fatalf("ParseFloat exponent = %v, %v", n, err)
	}
	prefix := strings.Repeat("x", unescapeStackBufSize+1)
	if v, err := ParseString([]byte(prefix + `\n`)); err != nil || v != prefix+"\n" {
		t.Fatalf("long string = %q, %v", v, err)
	}
	for _, s := range []string{"", "1e", "1e9999"} {
		b := []byte(s)
		if _, err := parseFloat(&b); err == nil {
			t.Errorf("accepted %q", s)
		} else if _, ok := err.(*strconv.NumError); !ok {
			t.Errorf("parseFloat(%q) error type %T", s, err)
		}
	}
}

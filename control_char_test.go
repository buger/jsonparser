package jsonparser_test

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-001, SYS-REQ-029, SYS-REQ-071, SYS-REQ-080, SYS-REQ-115
// RFC 8259 section 7: characters below 0x20 must be escaped inside a string.
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=F, key_path_is_provided=T, returns_existing_path_lookup_result=F => TRUE
// MCDC SYS-REQ-029: array_each_emits_no_callbacks=F, array_each_has_non_array_root=F, array_each_returns_required_error=T, array_each_target_unusable=T => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=T, returns_getunsafestring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
func TestUnescapedControlCharactersRejected(t *testing.T) {
	for c := 0; c < 0x20; c++ {
		doc := []byte(`{"k":"a` + string(rune(c)) + `b"}`)
		if _, err := jsonparser.GetString(doc, "k"); !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("GetString with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
		if v, _, _, err := jsonparser.Get(doc, "k"); v != nil || !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("Get with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
		if _, err := jsonparser.GetUnsafeString(doc, "k"); !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("GetUnsafeString with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
		calls := 0
		_, err := jsonparser.ArrayEach([]byte(`["a`+string(rune(c))+`b"]`), func(value []byte, dataType jsonparser.ValueType, offset int, err error) {
			calls++
			if value != nil || err != jsonparser.UnescapedControlCharacterError {
				t.Errorf("control %#x callback: %q, %v", c, value, err)
			}
		})
		if calls != 1 {
			t.Errorf("control %#x: %d error callbacks", c, calls)
		}
		if !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("ArrayEach with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
	}

	// Legal string content keeps working: 0x20, DEL, non-ASCII, and escapes.
	ok := []string{
		`{"k":"a b"}`,
		`{"k":"a` + "\x7f" + `b"}`,
		`{"k":"aé😀b"}`,
		`{"k":"a\u0001b"}`,
		`{"k":"a\nb"}`,
		`{"k":"a\tb"}`,
		`{"k":""}`,
	}
	for _, doc := range ok {
		if _, err := jsonparser.GetString([]byte(doc), "k"); err != nil {
			t.Errorf("GetString(%q) error = %v, want nil", doc, err)
		}
	}
	if v, err := jsonparser.GetString([]byte(`{"k":"a\u0001b"}`), "k"); err != nil || v != "a\x01b" {
		t.Errorf("escaped control character = %q, %v; want \"a\\x01b\", nil", v, err)
	}
}

// Verifies: SYS-REQ-038, SYS-REQ-071, SYS-REQ-115, SYS-REQ-116
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestControlCharactersAcrossScanBoundaries(t *testing.T) {
	for _, pos := range []int{0, 1, 7, 8, 9, 15, 16, 23} {
		prefix := strings.Repeat("a", pos)
		for c := byte(0); c < 0x20; c++ {
			body := prefix + string(c) + "abcdefgh"
			doc := []byte("\"" + body + "\"")
			if _, err := jsonparser.GetString(doc); err != jsonparser.UnescapedControlCharacterError {
				t.Fatalf("GetString control %#x at %d returned %v", c, pos, err)
			}
			if _, err := jsonparser.ParseString([]byte(body)); err != jsonparser.MalformedValueError {
				t.Fatalf("ParseString control %#x at %d returned %v", c, pos, err)
			}
			reader := jsonparser.NewReaderParser(iotest.OneByteReader(strings.NewReader(string(doc))))
			if _, err := reader.GetString(); err != jsonparser.UnescapedControlCharacterError {
				t.Fatalf("ReaderParser control %#x at %d returned %v", c, pos, err)
			}
		}
		// The quote and trailing whitespace may share the same eight-byte word.
		if v, err := jsonparser.GetString([]byte("\"" + prefix + "\\n\"\t\r\n    ")); v != prefix+"\n" || err != nil {
			t.Fatalf("valid escaped string at %d returned %q, %v", pos, v, err)
		}
	}
}

// Verifies: SYS-REQ-008, SYS-REQ-024, SYS-REQ-031, SYS-REQ-045, SYS-REQ-112, SYS-REQ-115, SYS-REQ-116
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestControlCharactersInObjectKeys(t *testing.T) {
	key := "x\ny"
	doc := []byte("{\"" + key + "\":1}")
	if _, _, _, err := jsonparser.Get(doc, key); err != jsonparser.KeyPathNotFoundError {
		t.Errorf("Get accepted invalid key or gave wrong error: %v", err)
	}
	reader := jsonparser.NewReaderParser(iotest.OneByteReader(strings.NewReader(string(doc))))
	if _, _, err := reader.Get(key); err != jsonparser.UnescapedControlCharacterError {
		t.Errorf("reader returned %v", err)
	}
	err := jsonparser.ObjectEach(doc, func(k, v []byte, _ jsonparser.ValueType, _ int) error {
		t.Errorf("unexpected callback %q %q", k, v)
		return nil
	})
	if err != jsonparser.UnescapedControlCharacterError {
		t.Errorf("ObjectEach returned %v", err)
	}
	if got := jsonparser.EachKey(doc, func(_ int, v []byte, _ jsonparser.ValueType, _ error) {
		t.Errorf("unexpected EachKey callback %q", v)
	}, []string{key}); got != -1 {
		t.Errorf("EachKey returned %d", got)
	}
	if err := jsonparser.EachKeyErr(doc, func(_ int, v []byte, _ jsonparser.ValueType, _ error) error {
		t.Errorf("unexpected EachKeyErr callback %q", v)
		return nil
	}, []string{key}); err != nil {
		t.Errorf("EachKeyErr returned %v", err)
	}
	if n, err := jsonparser.GetObjectLen(doc); n != 0 || err != jsonparser.MalformedObjectError {
		t.Errorf("GetObjectLen returned %v", err)
	}
	if _, err := jsonparser.GetArrayLen([]byte("[\"x\ny\"]")); err != jsonparser.MalformedArrayError {
		t.Errorf("GetArrayLen returned %v", err)
	}
	if _, err := jsonparser.Lenient.GetString([]byte("'x\ny'")); err != jsonparser.UnescapedControlCharacterError {
		t.Errorf("Lenient.GetString returned %v", err)
	}
	escaped := []byte("{\"x\\ny\":1}")
	// A cut inside the escaped name must stop the object scan.
	if err := jsonparser.ObjectEach(escaped[:5], func(_, _ []byte, _ jsonparser.ValueType, _ int) error {
		t.Fatal("unfinished name reached callback")
		return nil
	}); err == nil {
		t.Fatal("accepted truncated escaped key")
	}
	calls := 0
	end := jsonparser.EachKey(escaped, func(i int, value []byte, kind jsonparser.ValueType, err error) {
		calls++
		if i != 0 || string(value) != "1" || kind != jsonparser.Number || err != nil {
			t.Fatalf("escaped callback: %d %q %v %v", i, value, kind, err)
		}
	}, []string{key}, []string{"missing"})
	if calls != 1 || end != -1 {
		t.Fatalf("escaped key with missing sibling: %d calls, end %d", calls, end)
	}
	if v, err := jsonparser.GetInt(escaped, key); err != nil || v != 1 {
		t.Errorf("escaped key returned %d, %v", v, err)
	}
}

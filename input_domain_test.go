package jsonparser

import (
	"bytes"
	"strings"
	"testing"
)

// Verifies: STK-REQ-001, SYS-REQ-001
// STK-REQ-001:input_domain:nominal
// SYS-REQ-001:input_domain:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestLookupByteDomain(t *testing.T) {
	for _, ws := range []string{"", " ", "\t", "\r", "\n", "\r\n", strings.Repeat(" ", 65537)} {
		array := []byte("[" + ws + "42]")
		v, typ, end, err := Get(array, "[0]")
		if err != nil || typ != Number || string(v) != "42" || end != len(array)-1 || cap(v) != len(v) {
			t.Fatalf("array after %d whitespace bytes: %q %v %d %v", len(ws), v, typ, end, err)
		}
		v, typ, _, err = Get([]byte(ws + "42"))
		if err != nil || typ != Number || string(v) != "42" {
			t.Fatalf("root after %d whitespace bytes: %q %v", len(ws), v, err)
		}
	}
}

// Verifies: STK-REQ-001, SYS-REQ-001
// STK-REQ-001:input_domain:negative
// SYS-REQ-001:input_domain:negative
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestLookupRecoveryIsLocal(t *testing.T) {
	// A standard space needs no recovery and counts toward the source offset.
	if v, typ, end, err := Get([]byte(` {"k":1}`), "k"); err != nil || string(v) != "1" || typ != Number || end != 7 || cap(v) != len(v) {
		t.Fatalf("ordinary prefix: %q %v %d %v", v, typ, end, err)
	}
	for _, prefix := range []string{"\ufeff", "\u00a0", "\u2028", "\u2029", "\u3000", "\xff"} {
		if _, _, _, err := Get([]byte(prefix + "1")); err != UnknownValueTypeError {
			t.Errorf("prefix %q yielded %v", prefix, err)
		}
		if v, _, _, err := Get([]byte(prefix+"{\"k\":1}"), "k"); err != nil || string(v) != "1" {
			t.Errorf("named recovery after %q gave %q %v", prefix, v, err)
		}
	}
	if _, _, _, err := Get(nil); err == nil {
		t.Error("empty input returned a value")
	}
}

// Verifies: STK-REQ-002, STK-REQ-006, STK-REQ-007, SYS-REQ-002, SYS-REQ-011, SYS-REQ-014
// STK-REQ-002:input_domain:nominal
// STK-REQ-006:input_domain:nominal
// STK-REQ-006:nominal:nominal
// STK-REQ-007:input_domain:nominal
// STK-REQ-007:nominal:nominal
// SYS-REQ-002:input_domain:nominal
// SYS-REQ-011:input_domain:nominal
// SYS-REQ-014:input_domain:nominal
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestStringBodyDomain(t *testing.T) {
	// The raw body distinguishes an escaped newline from a literal one.
	if raw, err := GetUnsafeString([]byte("\"\n\"")); raw != "" || err != UnescapedControlCharacterError {
		t.Fatalf("raw newline: %q, %v", raw, err)
	}
	for _, tc := range []struct{ body, decoded string }{{"", ""}, {"\\n", "\n"}, {"\xff", "\xff"}, {"\ufeff\u2028", "\ufeff\u2028"}, {strings.Repeat("夏", 65537), strings.Repeat("夏", 65537)}} {
		doc := []byte("\"" + tc.body + "\"")
		checkEscapedBodyRoundTrip(t, tc.decoded)
		if raw, err := GetUnsafeString(doc); err != nil || raw != tc.body {
			t.Errorf("raw body length %d: %v", len(tc.body), err)
		}
		if s, err := GetString(doc); err != nil || s != tc.decoded {
			t.Errorf("decoded body length %d: %v", len(tc.body), err)
		}
		if s, err := ParseString([]byte(tc.body)); err != nil || s != tc.decoded {
			t.Errorf("token body length %d: %v", len(tc.body), err)
		}
	}
}

// Verifies: STK-REQ-002, STK-REQ-006, STK-REQ-007, SYS-REQ-002, SYS-REQ-011, SYS-REQ-014, SYS-REQ-038, SYS-REQ-071, SYS-REQ-115
// STK-REQ-002:input_domain:negative
// STK-REQ-006:input_domain:negative
// STK-REQ-007:input_domain:negative
// SYS-REQ-002:input_domain:negative
// SYS-REQ-011:input_domain:negative
// SYS-REQ-014:input_domain:negative
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=F, returns_getstring_decoded_value=F => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
func TestStringControlWordBoundaries(t *testing.T) {
	for _, n := range []int{0, 7, 8, 15, 16} {
		for b := byte(0); b < 32; b++ {
			body := strings.Repeat("x", n) + string(b) + "abcdefgh"
			doc := []byte("\"" + body + "\"")
			checkEscapedBodyRoundTrip(t, body)
			if raw, err := GetString(doc); raw != "" || err != UnescapedControlCharacterError {
				t.Errorf("decoded control %x at %d", b, n)
			}
			if raw, err := GetUnsafeString(doc); raw != "" || err != UnescapedControlCharacterError {
				t.Errorf("read raw control %x at %d", b, n)
			}
			if raw, err := ParseString([]byte(body)); raw != "" || err != MalformedValueError {
				t.Errorf("parsed control %x at %d: %v", b, n, err)
			}
		}
	}
}

// Verifies: STK-REQ-003, SYS-REQ-003
// STK-REQ-003:input_domain:nominal
// STK-REQ-003:nominal:nominal
// SYS-REQ-003:input_domain:nominal
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
func TestTypedRootDomain(t *testing.T) {
	if v, e := GetInt([]byte("\t\r\n -42")); v != -42 || e != nil {
		t.Fatal(v, e)
	}
	if v, e := GetBoolean([]byte("\rtrue")); !v || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: STK-REQ-003, STK-REQ-007, SYS-REQ-003, SYS-REQ-040, SYS-REQ-109
// STK-REQ-003:input_domain:negative
// SYS-REQ-003:input_domain:negative
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=F, returns_getint_value=F => TRUE
// MCDC SYS-REQ-040: raw_int_token_is_well_formed=F, raw_int_token_overflows_int64=F, returns_parseint_malformed_error=T => TRUE
// MCDC SYS-REQ-109: parseint_handles_edge_numbers_safely=T, parseint_input_has_edge_case_number=T => TRUE
func TestIntegerByteDomain(t *testing.T) {
	for _, token := range []string{"", "\ufeff1", "\u00a01", "\u20281", "\xff1"} {
		if _, e := GetInt([]byte(token)); e == nil {
			t.Errorf("GetInt accepted %q", token)
		}
		if _, e := ParseInt([]byte(token)); e != MalformedValueError {
			t.Errorf("ParseInt(%q) returned %v", token, e)
		}
	}
	large := bytes.Repeat([]byte("9"), 4096)
	if got, e := GetInt(large); got != 0 || e != OverflowIntegerError {
		t.Fatal(got, e)
	}
	if got, e := ParseInt(large); got != 0 || e != OverflowIntegerError {
		t.Fatal(got, e)
	}
}

// Verifies: STK-REQ-004, SYS-REQ-006, SYS-REQ-112
// STK-REQ-004:input_domain:nominal
// SYS-REQ-006:input_domain:nominal
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestIteratorByteDomain(t *testing.T) {
	data := []byte("[\t" + strings.Repeat("1,\r\n", 8192) + "2\r]")
	calls := 0
	if n, err := GetArrayLen(data); n != 8193 || err != nil {
		t.Fatalf("array count = %d, %v", n, err)
	}
	_, err := ArrayEach(data, func(v []byte, typ ValueType, offset int, e error) {
		if offset != 2+4*calls {
			t.Fatalf("element %d starts at %d", calls, offset)
		}
		want := "1"
		if calls == 8192 {
			want = "2"
		}
		if e != nil || typ != Number || string(v) != want {
			t.Fatalf("at %d got %s %v", calls, v, e)
		}
		calls++
	})
	if err != nil || calls != 8193 {
		t.Fatal(calls, err)
	}
}

// Verifies: STK-REQ-004, SYS-REQ-006, SYS-REQ-112
// STK-REQ-004:input_domain:negative
// SYS-REQ-006:input_domain:negative
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=F, array_callback_offsets_locate_values=F, array_callback_receives_elements_in_order=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
func TestIteratorInvalidPrefix(t *testing.T) {
	for _, prefix := range []string{"\ufeff", "\u00a0", "\xff"} {
		data := []byte(prefix + "[1]")
		if n, err := GetArrayLen(data); n != 0 || err != KeyPathNotFoundError {
			t.Errorf("counted after %q", prefix)
		}
		if _, err := ArrayEach(data, func([]byte, ValueType, int, error) { t.Fatal("unexpected callback") }); err == nil {
			t.Errorf("iterated after %q", prefix)
		}
	}
}

// Verifies: STK-REQ-005, SYS-REQ-009
// STK-REQ-005:input_domain:nominal
// SYS-REQ-009:input_domain:nominal
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetPreservesLineBreaksAndNames(t *testing.T) {
	name := strings.Repeat("夏", 512)
	doc := []byte("{\r\n\t\"sibling\":42,\n\"target\":{}\n}")
	got, err := SetString(doc, "a\nb", "target", name)
	want := bytes.Replace(doc, []byte("{}"), []byte(`{"`+name+`":"a\nb"}`), 1)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("SetString changed a sibling, whitespace, name or string body: %q, %v", got, err)
	}
}

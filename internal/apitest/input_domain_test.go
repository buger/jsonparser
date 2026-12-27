package apitest

import (
	"bytes"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: STK-REQ-001, SYS-REQ-001
// STK-REQ-001:input_domain:nominal
// SYS-REQ-001:input_domain:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestLookupByteDomain(t *testing.T) {
	for _, ws := range []string{"", " ", "\t", "\r", "\n", "\r\n", strings.Repeat(" ", 65537)} {
		array := []byte("[" + ws + "42]")
		v, typ, end, err := jp.Get(array, "[0]")
		if err != nil || typ != jp.Number || string(v) != "42" || end != len(array)-1 || cap(v) != len(v) {
			t.Fatalf("array after %d whitespace bytes: %q %v %d %v", len(ws), v, typ, end, err)
		}
		v, typ, _, err = jp.Get([]byte(ws + "42"))
		if err != nil || typ != jp.Number || string(v) != "42" {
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
	if v, typ, end, err := jp.Get([]byte(` {"k":1}`), "k"); err != nil || string(v) != "1" || typ != jp.Number || end != 7 || cap(v) != len(v) {
		t.Fatalf("ordinary prefix: %q %v %d %v", v, typ, end, err)
	}
	for _, prefix := range []string{"\ufeff", "\u00a0", "\u2028", "\u2029", "\u3000", "\xff"} {
		if _, _, _, err := jp.Get([]byte(prefix + "1")); err != jp.UnknownValueTypeError {
			t.Errorf("prefix %q yielded %v", prefix, err)
		}
		if v, _, _, err := jp.Get([]byte(prefix+"{\"k\":1}"), "k"); err != nil || string(v) != "1" {
			t.Errorf("named recovery after %q gave %q %v", prefix, v, err)
		}
	}
	if _, _, _, err := jp.Get(nil); err == nil {
		t.Error("empty input returned a value")
	}
}

// Verifies: STK-REQ-003, SYS-REQ-003
// STK-REQ-003:input_domain:nominal
// STK-REQ-003:nominal:nominal
// SYS-REQ-003:input_domain:nominal
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
func TestTypedRootDomain(t *testing.T) {
	if v, e := jp.GetInt([]byte("\t\r\n -42")); v != -42 || e != nil {
		t.Fatal(v, e)
	}
	if v, e := jp.GetBoolean([]byte("\rtrue")); !v || e != nil {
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
		if _, e := jp.GetInt([]byte(token)); e == nil {
			t.Errorf("GetInt accepted %q", token)
		}
		if _, e := jp.ParseInt([]byte(token)); e != jp.MalformedValueError {
			t.Errorf("ParseInt(%q) returned %v", token, e)
		}
	}
	large := bytes.Repeat([]byte("9"), 4096)
	if got, e := jp.GetInt(large); got != 0 || e != jp.OverflowIntegerError {
		t.Fatal(got, e)
	}
	if got, e := jp.ParseInt(large); got != 0 || e != jp.OverflowIntegerError {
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
	if n, err := jp.GetArrayLen(data); n != 8193 || err != nil {
		t.Fatalf("array count = %d, %v", n, err)
	}
	_, err := jp.ArrayEach(data, func(v []byte, typ jp.ValueType, offset int, e error) {
		if offset != 2+4*calls {
			t.Fatalf("element %d starts at %d", calls, offset)
		}
		want := "1"
		if calls == 8192 {
			want = "2"
		}
		if e != nil || typ != jp.Number || string(v) != want {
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
		if n, err := jp.GetArrayLen(data); n != 0 || err != jp.KeyPathNotFoundError {
			t.Errorf("counted after %q", prefix)
		}
		if _, err := jp.ArrayEach(data, func([]byte, jp.ValueType, int, error) { t.Fatal("unexpected callback") }); err == nil {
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
	got, err := jp.SetString(doc, "a\nb", "target", name)
	want := bytes.Replace(doc, []byte("{}"), []byte(`{"`+name+`":"a\nb"}`), 1)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("SetString changed a sibling, whitespace, name or string body: %q, %v", got, err)
	}
}

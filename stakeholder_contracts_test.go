package jsonparser

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"
)

// A malformed selected string is distinct from a valid empty string. The
// low-level APIs need not validate unrelated parts of a document.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007
// STK-REQ-001:encoding_aware:negative
// STK-REQ-001:malformed_recovers_or_errors_loudly:negative
// STK-REQ-002:encoding_aware:negative
// STK-REQ-002:malformed_recovers_or_errors_loudly:negative
// STK-REQ-003:encoding_aware:negative
// STK-REQ-003:malformed_recovers_or_errors_loudly:negative
// STK-REQ-004:encoding_aware:negative
// STK-REQ-004:malformed_recovers_or_errors_loudly:negative
// STK-REQ-005:encoding_aware:negative
// STK-REQ-005:malformed_recovers_or_errors_loudly:negative
// STK-REQ-006:encoding_aware:negative
// STK-REQ-006:malformed_recovers_or_errors_loudly:negative
// STK-REQ-007:encoding_aware:negative
// STK-REQ-007:malformed_recovers_or_errors_loudly:negative
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017, SYS-REQ-031, SYS-REQ-038, SYS-REQ-071, SYS-REQ-079, SYS-REQ-080
// SYS-REQ-001:encoding_aware:negative
// SYS-REQ-002:encoding_aware:negative
// SYS-REQ-003:encoding_aware:negative
// SYS-REQ-007:encoding_aware:negative
// SYS-REQ-009:encoding_aware:negative
// SYS-REQ-011:encoding_aware:negative
// SYS-REQ-014:encoding_aware:negative
// SYS-REQ-017:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-071:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-079:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-031:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-009:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-080:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-038:malformed_recovers_or_errors_loudly:negative
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=F, returns_getint_value=F => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=F, object_callback_receives_entries=F => TRUE [no-action: the unfinished first member yields an error before any object callback]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=F, raw_view_has_control=F, raw_view_reports_control=F, returns_unsafe_string_view=F => TRUE [no-action: the token lacks a closing quote and no raw view is returned]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => TRUE
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=T, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=T => TRUE
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-079: getboolean_addressed_value_is_partial_literal=T, returns_getboolean_error_for_partial=T => TRUE
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=T, returns_getunsafestring_error_for_malformed=T => TRUE
func TestIncompleteEncodedMember(t *testing.T) {
	empty := []byte(`{"\u00e9":""}`)
	if v, typ, end, err := Get(empty, "é"); err != nil || typ != String || len(v) != 0 || cap(v) != 0 || end != len(empty)-1 {
		t.Fatalf("empty member = %q, %v, %d, %v", v, typ, end, err)
	}
	if v, err := GetString(empty, "é"); err != nil || v != "" {
		t.Fatalf("decoded empty member = %q, %v", v, err)
	}
	doc := []byte(`{"\u00e9":"unfinished`)
	if v, _, _, err := Get(doc, "é"); err != MalformedStringError || v != nil {
		t.Fatalf("Get accepted incomplete string: %q, %v", v, err)
	}
	for _, read := range []func([]byte, ...string) (string, error){GetString, GetUnsafeString} {
		if value, err := read(doc, "é"); value != "" || err != MalformedStringError {
			t.Fatalf("read accepted incomplete string: %q, %v", value, err)
		}
	}
	if _, err := GetInt([]byte(`{"\u00e9":１}`), "é"); err == nil {
		t.Fatal("accepted non-ASCII decimal digit")
	}
	if n, err := GetInt([]byte(`{"\u00e9":1.5}`), "é"); err != MalformedValueError || n != 0 {
		t.Fatalf("fractional member = %d, %v", n, err)
	}
	if _, err := GetBoolean([]byte(`{"\u00e9":tru}`), "é"); err == nil {
		t.Fatal("accepted partial boolean")
	}
	if err := ObjectEach(doc, func(k, v []byte, kind ValueType, offset int) error {
		t.Errorf("reported unfinished %q = %q", k, v)
		return nil
	}); err == nil {
		t.Fatal("iteration did not report unfinished member")
	}
	if out, err := Set([]byte(`{"\u00e9":`), []byte("1"), "é"); err == nil || err == KeyPathNotFoundError || out != nil {
		t.Fatalf("edit of unfinished member returned %q, %v", out, err)
	}
	if _, err := ParseString([]byte(`abc\u00`)); err != MalformedValueError {
		t.Fatal("accepted unfinished scalar escape")
	}
	// The same bytes can be data when the backslash itself is escaped.
	checkEscapedBody(t, `abc\u00`)
}

func checkEscapedBody(t *testing.T, s string) {
	t.Helper()
	q := Escape(s)
	body := q[1 : len(q)-1]
	if v, err := ParseString(body); err != nil || v != s {
		t.Fatalf("quoted body = %q, %v, want %q", v, err, s)
	}
	if v, err := Unescape(body, q[2:]); err != nil || string(v) != s {
		t.Fatalf("overlapping decode = %q, %v, want %q", v, err, s)
	}
}

// Exercise the same encoded body through the path, scalar, callback and
// mutation APIs. This measures progress on the generated examples only.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007
// STK-REQ-001:denial_of_service_resistant:fuzz
// STK-REQ-002:denial_of_service_resistant:fuzz
// STK-REQ-003:denial_of_service_resistant:fuzz
// STK-REQ-004:denial_of_service_resistant:fuzz
// STK-REQ-005:denial_of_service_resistant:fuzz
// STK-REQ-006:denial_of_service_resistant:fuzz
// STK-REQ-007:denial_of_service_resistant:fuzz
// Verifies: SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017
// SYS-REQ-017:denial_of_service_resistant:fuzz
// SYS-REQ-002:denial_of_service_resistant:fuzz
// SYS-REQ-003:denial_of_service_resistant:fuzz
// SYS-REQ-007:denial_of_service_resistant:fuzz
// SYS-REQ-009:denial_of_service_resistant:fuzz
// SYS-REQ-011:denial_of_service_resistant:fuzz
// SYS-REQ-014:denial_of_service_resistant:fuzz
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=F, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=F => TRUE
func FuzzEncodedMemberAgreement(f *testing.F) {
	for _, s := range []string{"", "é", "日本語", "a\n\"b", "🌲"} {
		f.Add(s)
	}
	f.Fuzz(checkEncodedMember)
}

// Keep large examples deterministic and separate from native fuzz mutations.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017
// SYS-REQ-017:denial_of_service_resistant:nominal
// SYS-REQ-002:denial_of_service_resistant:nominal
// SYS-REQ-003:denial_of_service_resistant:nominal
// SYS-REQ-007:denial_of_service_resistant:nominal
// SYS-REQ-009:denial_of_service_resistant:nominal
// SYS-REQ-011:denial_of_service_resistant:nominal
// SYS-REQ-014:denial_of_service_resistant:nominal
// STK-REQ-001:denial_of_service_resistant:nominal
// STK-REQ-002:denial_of_service_resistant:nominal
// STK-REQ-003:denial_of_service_resistant:nominal
// STK-REQ-004:denial_of_service_resistant:nominal
// STK-REQ-005:denial_of_service_resistant:nominal
// STK-REQ-006:denial_of_service_resistant:nominal
// STK-REQ-007:denial_of_service_resistant:nominal
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017, SYS-REQ-031, SYS-REQ-038, SYS-REQ-071, SYS-REQ-079, SYS-REQ-080
// SYS-REQ-001:encoding_aware:nominal
// SYS-REQ-002:encoding_aware:nominal
// SYS-REQ-003:encoding_aware:nominal
// SYS-REQ-007:encoding_aware:nominal
// SYS-REQ-009:encoding_aware:nominal
// SYS-REQ-011:encoding_aware:nominal
// SYS-REQ-014:encoding_aware:nominal
// SYS-REQ-017:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-071:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-079:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-031:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-009:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-080:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-038:malformed_recovers_or_errors_loudly:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=F, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=F => TRUE
// MCDC SYS-REQ-031: addressed_object_is_well_formed=T, malformed_object_input_returns_error=F => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=T, returns_parsestring_error=F => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=F, returns_getstring_error_for_malformed=F => TRUE [no-action: complete strings decode successfully at all tested sizes]
// MCDC SYS-REQ-079: getboolean_addressed_value_is_partial_literal=F, returns_getboolean_error_for_partial=F => TRUE [no-action: the complete true literal decodes without a partial token error]
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=F, returns_getunsafestring_error_for_malformed=F => TRUE [no-action: the complete quoted bodies return their raw views without a lookup error]
func TestEncodedMemberAgreementAcrossBufferSizes(t *testing.T) {
	if value, err := GetBoolean([]byte(`{"\u00e9":true}`), "é"); err != nil || !value {
		t.Fatalf("complete boolean = %v, %v", value, err)
	}
	for _, size := range []int{63, 64, 65, 4096, 65537} {
		checkEncodedMember(t, string(bytes.Repeat([]byte("🌲"), size)))
	}
}

func checkEncodedMember(t *testing.T, s string) {
	t.Helper()
	quoted, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var want string
	if err := json.Unmarshal(quoted, &want); err != nil {
		t.Fatal(err)
	}
	body := quoted[1 : len(quoted)-1]
	doc := []byte(`{"\u00e9":` + string(quoted) + `,"length":` + strconv.Itoa(len(body)) + `}`)
	raw, kind, end, err := Get(doc, "é")
	if err != nil || kind != String || end != len(`{"\u00e9":`)+len(quoted) || cap(raw) != len(raw) || !bytes.Equal(raw, body) {
		t.Fatalf("body mismatch: %q, %v, %v", raw, kind, err)
	}
	if val, err := GetString(doc, "é"); err != nil || val != want {
		t.Fatalf("decoded %q, %v, expected %q", val, err, want)
	}
	if val, err := GetUnsafeString(doc, "é"); err != nil || val != string(body) {
		t.Fatalf("raw %q, %v, expected %q", val, err, body)
	}
	// A raw newline immediately before the closing quote invalidates the view.
	withControl := []byte(`{"\u00e9":"` + string(body) + "\n\"}")
	if v, err := GetUnsafeString(withControl, "é"); err != UnescapedControlCharacterError || v != "" {
		t.Fatalf("raw control produced a view %q, %v", v, err)
	}
	if val, err := ParseString(raw); err != nil || val != want {
		t.Fatalf("parsed %q, %v, expected %q", val, err, want)
	}
	checkEscapedBody(t, want)
	if n, err := GetInt(doc, "length"); err != nil || n != int64(len(body)) {
		t.Fatalf("length %d, %v, expected %d", n, err, len(body))
	}
	count := 0
	EachKey(doc, func(i int, v []byte, k ValueType, e error) {
		count++
		if i != 0 || k != String || e != nil || !bytes.Equal(v, body) {
			t.Errorf("callback %d, %q, %v, %v", i, v, k, e)
		}
	}, []string{"é"})
	if count != 1 {
		t.Fatalf("got %d callbacks", count)
	}
	members := 0
	err = ObjectEach(doc, func(key, value []byte, kind ValueType, offset int) error {
		if cap(key) != len(key) || cap(value) != len(value) {
			t.Errorf("unclipped callback slices for %q", key)
		}
		switch members {
		case 0:
			if string(key) != "é" || kind != String || !bytes.Equal(value, body) {
				t.Errorf("first member %q = %q (%v)", key, value, kind)
			}
		case 1:
			if string(key) != "length" || kind != Number || string(value) != strconv.Itoa(len(body)) {
				t.Errorf("second member %q = %q (%v)", key, value, kind)
			}
		}
		members++
		return nil
	})
	if err != nil || members != 2 {
		t.Fatalf("object callbacks %d, %v", members, err)
	}
	out, err := Set(doc, []byte("0"), "length")
	var after map[string]json.RawMessage
	if err != nil || json.Unmarshal(out, &after) != nil || len(after) != 2 || string(after["length"]) != "0" || !bytes.Equal(after["é"], quoted) {
		t.Fatalf("edit changed sibling or failed: %q, %v", out, err)
	}
}

// Verifies: SYS-REQ-009
// SYS-REQ-009:boundary:nominal
// SYS-REQ-009:nested_mutation:nominal
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetAppendsOneNestedElementAtBoundary(t *testing.T) {
	input := []byte(`{"rows":[{"id":1}],"keep":"yes"}`)
	got, err := Set(input, []byte("2"), "rows", "[1]", "id")
	if err != nil || string(got) != `{"rows":[{"id":1},{"id":2}],"keep":"yes"}` {
		t.Fatalf("append at length: %s, %v", got, err)
	}
}

// Verifies: SYS-REQ-029
// SYS-REQ-029:non_array_root_no_callback:nominal
// MCDC SYS-REQ-029: array_each_emits_no_callbacks=T, array_each_has_non_array_root=T, array_each_returns_required_error=T, array_each_target_unusable=T => TRUE
func TestArrayEachDistinguishesRootKind(t *testing.T) {
	calls := 0
	visit := func(value []byte, kind ValueType, offset int, err error) {
		calls++
		if string(value) != `\u0061` || kind != String || err != nil {
			t.Errorf("unexpected array element %q, %v, %v", value, kind, err)
		}
	}
	if _, err := ArrayEach([]byte(`"\u0061"`), visit); err != MalformedArrayError || calls != 0 {
		t.Fatalf("string root: %d callbacks, %v", calls, err)
	}
	if _, err := ArrayEach([]byte(`["\u0061"]`), visit); err != nil || calls != 1 {
		t.Fatalf("array root: %d callbacks, %v", calls, err)
	}
}

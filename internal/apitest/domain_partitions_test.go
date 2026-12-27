package apitest

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-047
// SYS-REQ-047:totality:nominal
// SYS-REQ-047:totality:negative
// MCDC SYS-REQ-047: path_segment_is_negative_array_index=T, returns_not_found_for_negative_array_index=T => TRUE
func TestNegativeSelectorPartitions(t *testing.T) {
	for _, part := range []string{"[-1]", "[-2]", "[-9223372036854775808]", "[-" + strings.Repeat("9", 256) + "]"} {
		for _, doc := range []string{"[]", "[1]", "[1,2]"} {
			v, k, o, e := jp.Get([]byte(doc), part)
			if v != nil || k != jp.NotExist || o != -1 || e != jp.KeyPathNotFoundError {
				t.Fatalf("Get(%q,%q) = %q, %v, %d, %v", doc, part, v, k, o, e)
			}
		}
		if v, e := jp.GetInt([]byte(`{"`+part+`":7}`), part); v != 7 || e != nil {
			t.Fatal(part, v, e)
		}
	}
}

// Verifies: SYS-REQ-093
// SYS-REQ-093:totality:nominal
// SYS-REQ-093:totality:negative
// MCDC SYS-REQ-093: getstring_handles_unicode_edges_safely=T, getstring_input_has_unicode_edge_cases=T => TRUE
func TestUnicodeBoundaryPartitions(t *testing.T) {
	for _, body := range []string{"", "\ufeff", "\u200d", "雪", "🚀", "\xff"} {
		for n := 0; n <= len(body); n++ {
			v, e := jp.GetString([]byte(`"` + body[:n] + `"`))
			if v != body[:n] || e != nil {
				t.Fatalf("prefix %x yielded %x, %v", body[:n], v, e)
			}
		}
	}
	for _, s := range []string{`"\ud800"`, `"\udfff"`} {
		if v, e := jp.GetString([]byte(s)); v != "\ufffd" || e != nil {
			t.Fatal(s, v, e)
		}
	}
	for _, s := range []string{`"\u"`, `"\u123"`, `"\uZZZZ"`} {
		if v, e := jp.GetString([]byte(s)); v != "" || e != jp.MalformedValueError {
			t.Fatal(s, v, e)
		}
	}
}

// SYS-REQ-040:malformed_input:nominal
// SYS-REQ-040:malformed_input:negative
// Verifies: SYS-REQ-109, SYS-REQ-040
// SYS-REQ-109:totality:nominal
// SYS-REQ-109:totality:negative
// MCDC SYS-REQ-040: raw_int_token_is_well_formed=F, raw_int_token_overflows_int64=F, returns_parseint_malformed_error=T => TRUE
// MCDC SYS-REQ-109: parseint_handles_edge_numbers_safely=T, parseint_input_has_edge_case_number=T => TRUE
func TestIntegerMagnitudePartitions(t *testing.T) {
	for _, sign := range []string{"", "-"} {
		for _, d := range []string{"0", "1", "9223372036854775807", "9223372036854775808", "9223372036854775809", strings.Repeat("9", 4096)} {
			token := sign + d
			want, err := strconv.ParseInt(token, 10, 64)
			got, e := jp.ParseInt([]byte(token))
			if err == nil && (got != want || e != nil) || err != nil && e != jp.OverflowIntegerError {
				t.Fatalf("magnitude %q gave %d, %v", token, got, e)
			}
		}
	}
	for _, s := range []string{"", "-", "+", "-1.0", "1e3"} {
		if _, e := jp.ParseInt([]byte(s)); e != jp.MalformedValueError {
			t.Fatal(s, e)
		}
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-071
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
func TestFailedArrayCandidateHasNoOffset(t *testing.T) {
	for _, ws := range []string{"", " ", "  ", "\r\n\t"} {
		// A valid array distinguishes an ordinary out-of-range miss from
		// a selected string whose scan stops before its closing quote.
		good := []byte("[1," + ws + `"ok"]`)
		if v, k, end, err := jp.Get(good, "[1]"); err != nil || k != jp.String || string(v) != "ok" || cap(v) != len(v) || end != len(good)-1 {
			t.Fatalf("complete candidate: %q %v %d %v", v, k, end, err)
		}
		if v, k, end, err := jp.Get(good, "[2]"); v != nil || k != jp.NotExist || end != -1 || err != jp.KeyPathNotFoundError {
			t.Fatalf("missing candidate: %q %v %d %v", v, k, end, err)
		}
		for _, bad := range []string{"\"a\nb\"]", `"unterminated`, `{"k":"unfinished`} {
			data := []byte("[1," + ws + bad)
			v, k, o, e := jp.Get(data, "[1]")
			if v != nil || k != jp.NotExist || o != -1 || e != jp.KeyPathNotFoundError {
				t.Errorf("Get(%q) produced a location %q %v %d, %v", data, v, k, o, e)
			}
			if got, e := jp.GetString(data, "[1]"); got != "" || e != jp.KeyPathNotFoundError {
				t.Fatalf("incomplete candidate: %q %v", got, e)
			}
			if n, e := jp.GetInt(data, "[0]"); n != 1 || e != nil {
				t.Fatalf("lost earlier scalar in %q: %d %v", data, n, e)
			}
		}
	}
}

// Verifies: SYS-REQ-004, SYS-REQ-013
// SYS-REQ-004:nominal:nominal
// SYS-REQ-013:nominal:nominal
// MCDC SYS-REQ-004: addressed_value_is_number=T, raw_number_token_is_float_parseable=T, returns_getfloat_value=T => TRUE
// MCDC SYS-REQ-013: float_token_overflows=F, raw_float_token_is_well_formed=T, returns_parsefloat_value=T => TRUE
func TestFiniteFloatAgreement(t *testing.T) {
	for _, token := range []string{"-0", "3.125", "1.25e-10", "5e-324", "1.7976931348623157e308"} {
		want, err := strconv.ParseFloat(token, 64)
		a, ea := jp.ParseFloat([]byte(token))
		b, eb := jp.GetFloat([]byte(`{"v":`+token+`}`), "v")
		if err != nil || ea != nil || eb != nil || math.Float64bits(a) != math.Float64bits(want) || math.Float64bits(b) != math.Float64bits(want) {
			t.Fatalf("%s got %v %v, %v %v", token, a, ea, b, eb)
		}
	}
}

// Verifies: SYS-REQ-005, SYS-REQ-007
// SYS-REQ-005:nominal:nominal
// SYS-REQ-007:boundary:nominal
// MCDC SYS-REQ-005: addressed_value_is_boolean=T, raw_boolean_token_is_well_formed=T, returns_getboolean_value=T => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func TestBooleanMemberViews(t *testing.T) {
	doc := []byte(`{"a":false,"b":true}`)
	count := 0
	err := jp.ObjectEach(doc, func(k, v []byte, typ jp.ValueType, _ int) error {
		got, e := jp.GetBoolean(doc, string(k))
		if e != nil || got != (count == 1) || typ != jp.Boolean || string(v) != strconv.FormatBool(got) || len(k) != cap(k) || len(v) != cap(v) {
			t.Fatal(k, v, got, e)
		}
		count++
		return nil
	})
	if err != nil || count != 2 {
		t.Fatal(err, count)
	}
}

// Verifies: SYS-REQ-108
// SYS-REQ-108:encoding_safety:nominal
// SYS-REQ-108:encoding_safety:negative
// MCDC SYS-REQ-108: parsestring_input_has_standard_escapes=T, parsestring_roundtrip_preserves_semantics=T => TRUE
func TestStandardEscapePartitions(t *testing.T) {
	v, e := jp.ParseString([]byte(`\t\r\n\f\b\\\"\/\u96ea`))
	if e != nil || v != "\t\r\n\f\b\\\"/雪" {
		t.Fatal(v, e)
	}
	for _, s := range []string{`\u00`, `\u0g00`, `\uD800\u123`} {
		if v, e := jp.ParseString([]byte(s)); e != jp.MalformedValueError || v != "" {
			t.Fatal(s, v, e)
		}
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=F, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=F, returns_getint_value=F => TRUE [no-action: a missing number returns zero and KeyPathNotFoundError]
func TestMCDC_SYS_REQ_003_Missing(t *testing.T) {
	if n, e := jp.GetInt([]byte(`{}`), "n"); n != 0 || e != jp.KeyPathNotFoundError {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=F, returns_getint_value=F => FALSE
func TestMCDC_SYS_REQ_003_Fraction(t *testing.T) {
	if v, e := jp.GetInt([]byte("3.5")); v != 0 || e != jp.MalformedValueError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
func TestMCDC_SYS_REQ_003_UnsignedMaximum(t *testing.T) {
	if v, e := jp.GetUint64([]byte("18446744073709551615")); v != ^uint64(0) || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=F, returns_getint_value=F => TRUE
func TestMCDC_SYS_REQ_003_SignedRange(t *testing.T) {
	if v, e := jp.GetInt([]byte("9223372036854775808")); v != 0 || e != jp.OverflowIntegerError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=F, returns_getint_value=T => FALSE
func TestMCDC_SYS_REQ_003_UnsignedNegative(t *testing.T) {
	if v, e := jp.GetUint64([]byte("-1")); v != 0 || e != jp.MalformedValueError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=T, returns_getint_value=F => FALSE
func TestMCDC_SYS_REQ_003_NegativeZero(t *testing.T) {
	if v, e := jp.GetUint64([]byte("-0")); v != 0 || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=T, returns_getint_value=T => FALSE
func TestMCDC_SYS_REQ_003_MinimumSigned(t *testing.T) {
	if v, e := jp.GetInt([]byte("-9223372036854775808")); v != math.MinInt64 || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-010
// MCDC SYS-REQ-010: delete_found_matches_removal=F, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=T => FALSE
func TestMCDC_SYS_REQ_010_NoFalseHit(t *testing.T) {
	doc := []byte(`{"a":1}`)
	if v, ok := jp.DeleteFound(doc, "b"); ok || string(v) != `{"a":1}` {
		t.Fatal(v, ok)
	}
}

// Verifies: SYS-REQ-010
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=F, delete_path_is_provided=T, delete_returns_empty_document_without_path=T => FALSE
func TestMCDC_SYS_REQ_010_NoWriteThrough(t *testing.T) {
	doc := []byte(`[1,2]`)
	v, ok := jp.DeleteFound(doc, "[0]")
	if !ok || string(v) != "[2]" || string(doc) != "[1,2]" {
		t.Fatal(v, ok, doc)
	}
}

// Verifies: SYS-REQ-010
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=F, delete_returns_empty_document_without_path=F => FALSE
func TestMCDC_SYS_REQ_010_ClearRoot(t *testing.T) {
	if v := jp.Delete([]byte(`{"a":0}`)); len(v) != 0 || cap(v) != 0 {
		t.Fatal(v)
	}
}

// Verifies: SYS-REQ-010
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=F, delete_returns_empty_document_without_path=T => TRUE
func TestMCDC_SYS_REQ_010_RootFound(t *testing.T) {
	doc := []byte(`[1]`)
	v, ok := jp.DeleteFound(doc)
	if !ok || len(v) != 0 || string(doc) != "[1]" {
		t.Fatal(v, ok)
	}
}

// Verifies: SYS-REQ-010
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestMCDC_SYS_REQ_010_MemberFound(t *testing.T) {
	v, ok := jp.DeleteFound([]byte(`{"k":null}`), "k")
	if !ok || string(v) != "{}" {
		t.Fatal(v, ok)
	}
}

// Verifies: SYS-REQ-010
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=T => TRUE
func TestMCDC_SYS_REQ_010_NoOpEmptyDocument(t *testing.T) {
	if v, ok := jp.DeleteFound([]byte{}, "missing"); ok || len(v) != 0 {
		t.Fatal(v, ok)
	}
}

// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=F, returns_container_element_count=F => FALSE
func TestMCDC_SYS_REQ_112_WrongKind(t *testing.T) {
	if n, e := jp.GetObjectLen([]byte("[]")); n != 0 || e != jp.KeyPathNotFoundError {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
func TestMCDC_SYS_REQ_112_RejectExponent(t *testing.T) {
	if n, e := jp.GetArrayLen([]byte("[1e]")); e != jp.MalformedArrayError || n != 0 {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=F => FALSE
func TestMCDC_SYS_REQ_112_EmptyObject(t *testing.T) {
	if n, e := jp.GetObjectLen([]byte("{}")); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestMCDC_SYS_REQ_112_DuplicateNames(t *testing.T) {
	if n, e := jp.GetObjectLen([]byte(`{"a":1,"a":null}`)); e != nil || n != 2 {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=T, returns_container_element_count=F => FALSE
func TestMCDC_SYS_REQ_112_MixedArray(t *testing.T) {
	if n, e := jp.GetArrayLen([]byte(`[1e3,null,false,[]]`)); e != nil || n != 4 {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-055, SYS-REQ-031, SYS-REQ-112, SYS-REQ-116
// SYS-REQ-055:malformed_input:negative
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestRejectJoinedArrayPrimitives(t *testing.T) {
	for _, pair := range []string{"1;2", "1; 2", "0:1", "-4.2|0", "1e+2;3", "1true", "1e"} {
		doc := []byte("[" + pair + "]")
		_, err := jp.ArrayEach(doc, func(v []byte, _ jp.ValueType, _ int, e error) {
			if e == nil {
				t.Errorf("ArrayEach accepted %q", v)
			}
		})
		if err != jp.MalformedArrayError {
			t.Errorf("ArrayEach(%s): %v", doc, err)
		}
		n, err := jp.ArrayEachErr(doc, func(v []byte, _ jp.ValueType, _ int, e error) error {
			if e == nil {
				t.Errorf("ArrayEachErr accepted %q", v)
			}
			return nil
		})
		if n != 0 || err != jp.MalformedArrayError {
			t.Errorf("ArrayEachErr(%s): %d, %v", doc, n, err)
		}
		err = jp.NewReaderParser(strings.NewReader(string(doc))).ArrayEach(func(v []byte, _ jp.ValueType, e error) {
			if e == nil {
				t.Errorf("reader accepted %q", v)
			}
		})
		if err != jp.MalformedArrayError {
			t.Errorf("reader(%s): %v", doc, err)
		}
		if n, e := jp.GetArrayLen(doc); n != 0 || e != jp.MalformedArrayError {
			t.Error(pair, e)
		}
		obj := []byte(`{"k":` + pair + `}`)
		if e := jp.ObjectEach(obj, func(_, v []byte, _ jp.ValueType, _ int) error { t.Errorf("ObjectEach accepted %q", v); return nil }); e != jp.MalformedObjectError {
			t.Error(pair, e)
		}
	}
}

// Verifies: SYS-REQ-048
// SYS-REQ-048:truncated_at_value_boundary:negative
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
func TestDeleteRequiresDelimiterAfterWhitespace(t *testing.T) {
	for _, v := range []string{"1", "false", "null", `"a"`, "[]", "{}"} {
		for _, ws := range []string{"", " ", "\r\n\t", "   "} {
			input := `{"keep":1,"a":` + v + ws
			doc := []byte(input)
			if got, found := jp.DeleteFound(doc, "a"); found || string(got) != input || string(doc) != input {
				t.Errorf("DeleteFound(%q) = %q, %v", input, got, found)
			}
			if got := jp.Delete(doc, "a"); string(got) != input {
				t.Errorf("Delete(%q) = %q", input, got)
			}
			if got, found := jp.DeleteFound([]byte(input+"}"), "a"); !found || !json.Valid(got) {
				t.Fatalf("valid object: %q %v", got, found)
			}
		}
	}
}

// Verifies: SYS-REQ-037, SYS-REQ-013
// MCDC SYS-REQ-013: float_token_overflows=F, raw_float_token_is_well_formed=T, returns_parsefloat_value=T => TRUE
// MCDC SYS-REQ-037: raw_float_token_is_well_formed=F, returns_parsefloat_error=T => TRUE
func TestFloatTokenAndDocumentGrammars(t *testing.T) {
	for _, s := range []string{"NaN", "+1", "0x1p0", "Inf"} {
		v, e := jp.ParseFloat([]byte(s))
		ref, err := strconv.ParseFloat(s, 64)
		if e != nil || err != nil || v != ref && !(math.IsNaN(v) && math.IsNaN(ref)) {
			t.Fatal(s, v, e)
		}
		if _, e := jp.GetArrayLen([]byte("[" + s + "]")); e != jp.MalformedArrayError {
			t.Fatal(s, e)
		}
	}
	for _, s := range []string{"+", "NaNx", "3.2e"} {
		if v, e := jp.ParseFloat([]byte(s)); v != 0 || e != jp.MalformedValueError {
			t.Fatal(s, v, e)
		}
	}
}

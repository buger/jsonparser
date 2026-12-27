package apitest

import (
	"math"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-061, SYS-REQ-062
// SYS-REQ-061:truncated_escape_sequence:nominal
// SYS-REQ-061:truncated_escape_sequence:negative
// SYS-REQ-062:truncated_escape_sequence:nominal
// SYS-REQ-062:truncated_escape_sequence:negative
// MCDC SYS-REQ-061: raw_string_has_missing_low_surrogate=T, substitutes_replacement_for_missing_low_surrogate=T => TRUE
// MCDC SYS-REQ-062: raw_string_has_invalid_low_surrogate=T, substitutes_replacement_for_invalid_low_surrogate=T => TRUE
func TestSurrogateRecovery(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`\uD83D\uDE00`, "😀"},
		{`\uD800`, "\uFFFD"},
		{`\uD800xxDC00`, "\uFFFDxxDC00"},
		{`\uD800\u0041`, "\uFFFDA"},
		{`\uD800\uD83D\uDE00`, "\uFFFD😀"},
		{`\uD800\uE000`, "\uFFFD\uE000"},
	} {
		if got, err := jp.ParseString([]byte(tc.body)); err != nil || got != tc.want {
			t.Errorf("ParseString(%q) = %q, %v, want %q", tc.body, got, err, tc.want)
		}
	}
	if got, err := jp.ParseString([]byte(`\uD800\u12`)); got != "" || err != jp.MalformedValueError {
		t.Fatalf("truncated suffix returned %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-064, SYS-REQ-065, SYS-REQ-066
// SYS-REQ-064:empty_input:nominal
// SYS-REQ-065:empty_input:nominal
// SYS-REQ-066:empty_input:nominal
// SYS-REQ-064:empty_input:negative
// SYS-REQ-065:empty_input:negative
// SYS-REQ-066:empty_input:negative
// MCDC SYS-REQ-064: numeric_token_is_empty=T, returns_parseint_malformed_for_empty=T => TRUE
// MCDC SYS-REQ-065: numeric_token_is_empty=T, returns_parsefloat_malformed_for_empty=T => TRUE
// MCDC SYS-REQ-066: parseboolean_input_is_empty=T, returns_parseboolean_malformed_for_empty=T => TRUE
func TestEmptyPrimitiveTokens(t *testing.T) {
	if v, e := jp.ParseInt([]byte("0")); v != 0 || e != nil {
		t.Fatalf("integer zero: %d, %v", v, e)
	}
	if v, e := jp.ParseFloat([]byte("-0.0")); !math.Signbit(v) || v != 0 || e != nil {
		t.Fatalf("negative zero: %v, %v", v, e)
	}
	if v, e := jp.ParseBoolean([]byte("false")); v || e != nil {
		t.Fatalf("false: %v, %v", v, e)
	}
	for _, b := range [][]byte{nil, {}, []byte("0")[:0]} {
		if v, e := jp.ParseInt(b); v != 0 || e != jp.MalformedValueError {
			t.Errorf("empty integer: %d, %v", v, e)
		}
		if v, e := jp.ParseFloat(b); v != 0 || e != jp.MalformedValueError {
			t.Errorf("empty float: %v, %v", v, e)
		}
		if v, e := jp.ParseBoolean(b); v || e != jp.MalformedValueError {
			t.Errorf("empty boolean: %v, %v", v, e)
		}
	}
}

// Verifies: SYS-REQ-069
// SYS-REQ-069:nested_mutation:nominal
// MCDC SYS-REQ-069: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_updated_document=T, set_target_exists=F, set_target_is_nested_in_existing_structure=T => TRUE
func TestNestedLeafInsertion(t *testing.T) {
	const src = `{"r":[{"k":1},{"s":2}],"z":3}`
	input := []byte(src)
	got, err := jp.Set(input, []byte("4"), "r", "[1]", "k")
	if err != nil || string(input) != src || string(got) != `{"r":[{"k":1},{"s":2,"k":4}],"z":3}` {
		t.Fatalf("nested insertion returned %s, %v and left %q", got, err, input)
	}
}

// Verifies: SYS-REQ-070, SYS-REQ-111
// SYS-REQ-070:no_path_provided:nominal
// MCDC SYS-REQ-070: set_path_is_provided=F, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F => TRUE
// MCDC SYS-REQ-111: completes_without_panic_on_empty_key_component=T, handles_empty_member_in_context=T, path_component_is_empty_string=T => TRUE
func TestSetPathRequired(t *testing.T) {
	if got, err := jp.Set([]byte("{}"), []byte("7")); got != nil || err != jp.KeyPathNotFoundError {
		t.Fatalf("missing target returned %s, %v", got, err)
	}
	if got, err := jp.Set([]byte("{}"), []byte("7"), ""); string(got) != `{"":7}` || err != nil {
		t.Fatalf("empty member returned %s, %v", got, err)
	}
}

// Verifies: SYS-REQ-072, SYS-REQ-075, SYS-REQ-080, SYS-REQ-082
// SYS-REQ-075:malformed_input:negative
// SYS-REQ-080:malformed_input:negative
// MCDC SYS-REQ-072: getstring_value_has_truncated_escape=T, returns_getstring_error_for_truncated_escape=T => TRUE
// MCDC SYS-REQ-075: getint_input_is_malformed=T, returns_getint_error_for_malformed=T => TRUE
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=T, returns_getunsafestring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-082: getunsafestring_input_is_truncated_at_value_boundary=T, returns_getunsafestring_error_for_truncated_value=T => TRUE
func TestTruncatedStringLayers(t *testing.T) {
	if v, e := jp.GetString([]byte(`{"a":"abc\u12"}`), "a"); v != "" || e != jp.MalformedValueError {
		t.Errorf("incomplete escape: %q, %v", v, e)
	}
	for _, tc := range []struct {
		doc  string
		want error
	}{
		{`{"a":"abc\`, jp.MalformedStringError},
		{`{"a":   `, jp.MalformedJsonError},
	} {
		if v, e := jp.GetString([]byte(tc.doc), "a"); v != "" || e != tc.want {
			t.Errorf("GetString(%q) = %q, %v", tc.doc, v, e)
		}
		if v, e := jp.GetUnsafeString([]byte(tc.doc), "a"); v != "" || e != tc.want {
			t.Errorf("GetUnsafeString(%q) = %q, %v", tc.doc, v, e)
		}
	}
	if v, e := jp.GetInt([]byte(`{"r":{"a":tru}}`), "r", "a"); v != 0 || e != jp.UnknownValueTypeError {
		t.Fatalf("GetInt accepted partial literal: %v, %v", v, e)
	}
	if v, e := jp.GetUnsafeString([]byte(`{"a":"ok","b":`), "a"); v != "ok" || e != nil {
		t.Fatalf("lost complete value: %q, %v", v, e)
	}
}

// Verifies: SYS-REQ-073, SYS-REQ-077
// MCDC SYS-REQ-073: getstring_addressed_value_is_not_string=T, returns_getstring_type_mismatch_error=T => TRUE
// MCDC SYS-REQ-077: getint_addressed_value_is_not_number=T, returns_getint_type_mismatch_error=T => TRUE
func TestTypedMismatchPartitions(t *testing.T) {
	for _, token := range []string{`"001"`, "1", "true", "null", "[]", "{}"} {
		if token != "1" {
			if v, e := jp.GetInt([]byte(token)); v != 0 || e == nil || (e == jp.NullValueError) != (token == "null") {
				t.Errorf("GetInt(%s) = %d, %v", token, v, e)
			}
		}
		if token != `"001"` {
			if v, e := jp.GetString([]byte(token)); v != "" || e == nil || (e == jp.NullValueError) != (token == "null") {
				t.Errorf("GetString(%s) = %q, %v", token, v, e)
			}
		}
	}
}

// Verifies: SYS-REQ-074, SYS-REQ-078, SYS-REQ-081
// MCDC SYS-REQ-074: getstring_input_is_empty=T, returns_getstring_error_for_empty_input=T => TRUE
// MCDC SYS-REQ-078: getint_input_is_empty=T, returns_getint_error_for_empty_input=T => TRUE
// MCDC SYS-REQ-081: getunsafestring_input_is_empty=T, returns_getunsafestring_error_for_empty=T => TRUE
func TestEmptyTypedLookups(t *testing.T) {
	for _, doc := range [][]byte{nil, {}, []byte("1")[:0]} {
		for _, path := range [][]string{nil, {"a"}} {
			want := jp.MalformedJsonError
			if len(path) > 0 {
				want = jp.KeyPathNotFoundError
			}
			if v, e := jp.GetString(doc, path...); v != "" || e != want {
				t.Errorf("GetString %v: %q, %v", path, v, e)
			}
			if v, e := jp.GetUnsafeString(doc, path...); v != "" || e != want {
				t.Errorf("GetUnsafeString %v: %q, %v", path, v, e)
			}
			if v, e := jp.GetInt(doc, path...); v != 0 || e != want {
				t.Errorf("GetInt %v: %d, %v", path, v, e)
			}
		}
	}
	if v, e := jp.GetInt([]byte("0")); v != 0 || e != nil {
		t.Errorf("valid integer zero: %d, %v", v, e)
	}
	if v, e := jp.GetString([]byte(`""`)); v != "" || e != nil {
		t.Errorf("valid empty string: %q, %v", v, e)
	}
	if v, e := jp.GetUnsafeString([]byte(`""`)); v != "" || e != nil {
		t.Errorf("valid empty raw string: %q, %v", v, e)
	}
}

// Verifies: SYS-REQ-076, SYS-REQ-096
// SYS-REQ-096:edge_case:nominal
// SYS-REQ-096:edge_case:negative
// MCDC SYS-REQ-076: getint_value_overflows_int64=T, returns_getint_overflow_error=T => TRUE
// MCDC SYS-REQ-096: getint_handles_large_numbers_safely=T, getint_input_has_large_number_edge_case=T => TRUE
func TestIntegerSyntaxAndRange(t *testing.T) {
	for _, tc := range []struct {
		token string
		v     int64
		err   error
	}{
		{"9223372036854775807", 9223372036854775807, nil},
		{"-9223372036854775808", -9223372036854775808, nil},
		{"9223372036854775808", 0, jp.OverflowIntegerError},
		{"-9223372036854775809", 0, jp.OverflowIntegerError},
		{"1e40", 0, jp.MalformedValueError},
		{"1.25", 0, jp.MalformedValueError},
		{strings.Repeat("0", 100) + "17", 17, nil},
		{strings.Repeat("9", 100), 0, jp.OverflowIntegerError},
	} {
		if v, err := jp.GetInt([]byte(tc.token)); v != tc.v || err != tc.err {
			t.Errorf("GetInt(%s) = %v, %v, want %v, %v", tc.token, v, err, tc.v, tc.err)
		}
	}
}

// Verifies: SYS-REQ-079
// MCDC SYS-REQ-079: getboolean_addressed_value_is_partial_literal=T, returns_getboolean_error_for_partial=T => TRUE
func TestPartialBooleans(t *testing.T) {
	for _, token := range []string{"true", "false"} {
		for i := 1; i < len(token); i++ {
			if got, e := jp.GetBoolean([]byte(token[:i])); got || e != jp.UnknownValueTypeError {
				t.Errorf("GetBoolean(%q) = %v, %v", token[:i], got, e)
			}
		}
		if v, e := jp.GetBoolean([]byte(token)); v != (token == "true") || e != nil {
			t.Errorf("complete token %q = %v, %v", token, v, e)
		}
	}
}

// Verifies: SYS-REQ-083, SYS-REQ-084
// MCDC SYS-REQ-083: arrayeach_input_is_truncated_at_value_boundary=T, returns_error_for_arrayeach_truncated_value=T => TRUE
// MCDC SYS-REQ-084: objecteach_input_is_truncated_mid_structure=T, returns_error_for_objecteach_truncated_structure=T => TRUE
func TestIteratorPrefixesAtEOF(t *testing.T) {
	var array, object []string
	_, ae := jp.ArrayEach([]byte(`[1,true`), func(v []byte, typ jp.ValueType, off int, err error) { array = append(array, string(v)) })
	oe := jp.ObjectEach([]byte(`{"a":1,"b":[true`), func(k, v []byte, typ jp.ValueType, off int) error {
		object = append(object, string(k)+"="+string(v))
		return nil
	})
	if ae != jp.MalformedArrayError || strings.Join(array, ",") != "1,true" {
		t.Errorf("array prefix %q, %v", array, ae)
	}
	if oe != jp.MalformedArrayError || strings.Join(object, ",") != "a=1" {
		t.Errorf("object prefix %q, %v", object, oe)
	}
}

// Verifies: SYS-REQ-085
// MCDC SYS-REQ-085: eachkey_handles_sentinel_safely=T, eachkey_tokenEnd_sentinel_reached=T => TRUE
func TestEachKeyEOFCompletion(t *testing.T) {
	for _, tc := range []struct {
		input string
		paths [][]string
		want  int
		err   error
	}{
		{`{"a":42`, [][]string{{"a"}}, 4, nil},
		{`{"a":42`, [][]string{{"a"}, {"b"}}, -1, nil},
		{`{"a":tru`, [][]string{{"a"}}, 4, jp.UnknownValueTypeError},
	} {
		calls := 0
		got := jp.EachKey([]byte(tc.input), func(i int, v []byte, typ jp.ValueType, e error) {
			calls++
			if i != 0 || e != tc.err || (e == nil && (typ != jp.Number || string(v) != "42")) || (e != nil && v != nil) {
				t.Fatalf("unexpected callback %d %q %v %v", i, v, typ, e)
			}
		}, tc.paths...)
		if calls != 1 || got != tc.want {
			t.Errorf("EachKey(%q, %v) returned %d and %d callbacks", tc.input, tc.paths, got, calls)
		}
	}
}

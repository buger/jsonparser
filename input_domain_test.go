package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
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

// Verifies: SYS-REQ-011 [property]
// reqproof:proptest StringToBytes, bytesToString
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
func TestPropertyByteViews(t *testing.T) {
	r := newRNG(jsonSeed + 51)
	for i := 0; i < 1024; i++ {
		b := make([]byte, i)
		r.Read(b)
		s := string(b)
		if got := bytesToString(&b); got != s {
			t.Fatalf("byte view changed %d input bytes", i)
		}
		if got := StringToBytes(s); !bytes.Equal(got, b) {
			t.Fatalf("string view changed %d input bytes", i)
		}
	}
	// A raw control cannot be exposed through the quoted string view.
	for _, b := range []byte{0, 9, 10, 31} {
		if raw, err := GetUnsafeString([]byte{'"', b, '"'}); err != UnescapedControlCharacterError || raw != "" {
			t.Fatalf("raw control %d: %q, %v", b, raw, err)
		}
	}
}

// Verifies: SYS-REQ-014, SYS-REQ-038, SYS-REQ-060, SYS-REQ-061, SYS-REQ-062, SYS-REQ-108 [property]
// reqproof:proptest escape.combineUTF16Surrogates, escape.isUTF16EncodedRune, escape.h2I, escape.decodeSingleUnicodeEscape, escape.decodeUnicodeEscape
// reqproof:proptest escape.unescapeToUTF8Config, escape.Unescape, escape.unescapeConfig, parser.decodeString
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
// MCDC SYS-REQ-060: raw_string_has_truncated_escape_sequence=T, returns_error_for_truncated_escape_sequence=T => TRUE
// MCDC SYS-REQ-061: raw_string_has_missing_low_surrogate=T, substitutes_replacement_for_missing_low_surrogate=T => TRUE
// MCDC SYS-REQ-062: raw_string_has_invalid_low_surrogate=T, substitutes_replacement_for_invalid_low_surrogate=T => TRUE
// MCDC SYS-REQ-108: parsestring_input_has_standard_escapes=T, parsestring_roundtrip_preserves_semantics=T => TRUE
func TestPropertyUnicodeEscapes(t *testing.T) {
	r := newRNG(jsonSeed + 52)
	for i := 0; i < 1024; i++ {
		// Construct a valid pair from a known scalar, then vary its tail.
		scalar := rune(0x10000 + r.Intn(0x100000))
		hi, lo := utf16.EncodeRune(scalar)
		pair := fmt.Sprintf(`\u%04X\u%04x`, hi, lo)
		bmp := fmt.Sprintf(`\u%04X`, r.Intn(0xd800))
		var buf [4]byte
		n, written := unescapeToUTF8([]byte(pair), buf[:])
		if n != len(pair) || written != len(string(scalar)) || string(buf[:written]) != string(scalar) {
			t.Fatalf("single escape %s consumed %d, wrote %d bytes %x, want %U", pair, n, written, buf, scalar)
		}
		for _, body := range []string{pair, bmp, pair[:6], pair[6:], pair[:6] + bmp, pair[:5] + "g", pair[:10]} {
			var want string
			refErr := json.Unmarshal([]byte(`"`+body+`"`), &want)
			got, err := ParseString([]byte(body))
			if err == nil {
				checkEscapedRoundTrip(t, got)
				encoded, e := json.Marshal(got)
				if e != nil || !json.Valid(encoded) {
					t.Fatalf("encoding %q: %v", got, e)
				}
				var decoded string
				if json.Unmarshal(encoded, &decoded) != nil || decoded != want {
					t.Fatalf("round trip of %s: %q, want %q", body, decoded, want)
				}
			}
			if (refErr == nil && (err != nil || got != want)) || (refErr != nil && err != MalformedValueError) {
				t.Fatalf("ParseString(%q) = %q, %v, reference %q, %v", body, got, err, want, refErr)
			}
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-014 [property]
// reqproof:proptest escape.Escape, escape.appendJSONLiteral, escape.jsonKeyLen, escape.writeJSONKey, escape.SetString
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestPropertyQuotedKeysAndValues(t *testing.T) {
	r := newRNG(jsonSeed + 53)
	alphabet := []rune("x\"\\/\x00\n\r\b\t\f\x1f雪😀<&>\u2028")
	for i := 0; i < 1024; i++ {
		key := make([]rune, r.Intn(100))
		for j := range key {
			key[j] = alphabet[r.Intn(len(alphabet))]
		}
		name := string(key)
		value := name + "\n" + strconv.Itoa(i)
		checkEscapedRoundTrip(t, value)
		out, err := SetString([]byte(`{"keep":"old"}`), value, name)
		var decoded map[string]string
		if err != nil || json.Unmarshal(out, &decoded) != nil || len(decoded) != 2 ||
			decoded["keep"] != "old" || decoded[name] != value {
			t.Fatalf("SetString with key %q and value %q returned %q, %v", name, value, out, err)
		}
	}
}

// Verifies: SYS-REQ-003, SYS-REQ-004, SYS-REQ-013, SYS-REQ-117 [property]
// reqproof:proptest parser.GetUint64, parser.GetFloatWithRangeError, parser.ParseFloatWithRangeError, parser.getFloatToken, parseFloat
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=F, returns_getint_value=F => TRUE
// MCDC SYS-REQ-004: addressed_value_is_number=T, raw_number_token_is_float_parseable=T, returns_getfloat_value=T => TRUE
// MCDC SYS-REQ-013: float_token_overflows=F, raw_float_token_is_well_formed=T, returns_parsefloat_value=T => TRUE
// MCDC SYS-REQ-117: float_token_overflows=T, preserves_legacy_float_overflow=T, returns_signed_infinity_and_overflow_error=T => TRUE
func TestPropertyNumericRanges(t *testing.T) {
	r := newRNG(jsonSeed + 54)
	for i := 0; i < 1024; i++ {
		n := r.Uint64()
		if i < 2 {
			n = []uint64{0, math.MaxUint64}[i]
		}
		decimal := strconv.FormatUint(n, 10)
		for _, token := range []string{decimal, "-" + decimal, "2" + strings.Repeat("0", 19) + decimal} {
			want, refErr := strconv.ParseUint(token, 10, 64)
			var wantErr error
			switch {
			case token == "-0":
				want = 0
			case token[0] == '-':
				want, wantErr = 0, MalformedValueError
			case refErr != nil:
				want, wantErr = 0, OverflowIntegerError
			}
			got, err := GetUint64([]byte(`{"n":`+token+`}`), "n")
			if got != want || err != wantErr {
				t.Fatalf("GetUint64(%s) = %d, %v, want %d, %v", token, got, err, want, wantErr)
			}
		}

		token := decimal + "e" + strconv.Itoa(r.Intn(900)-450)
		if i%2 == 0 {
			token = "-" + token
		}
		want, refErr := strconv.ParseFloat(token, 64)
		var wantErr error
		if refErr != nil {
			wantErr = OverflowFloatError // all generated tokens are well formed
		}
		legacy, parseErr := ParseFloat([]byte(token))
		read, readErr := GetFloat([]byte(`{"n":`+token+`}`), "n")
		if refErr == nil {
			if parseErr != nil || readErr != nil || math.Float64bits(read) != math.Float64bits(want) || math.Float64bits(legacy) != math.Float64bits(want) {
				t.Fatalf("finite %s: %v, %v, %v, %v", token, legacy, parseErr, read, readErr)
			}
		} else if legacy != 0 || read != 0 || parseErr != MalformedValueError || readErr != MalformedValueError {
			t.Fatalf("overflow %s: %v, %v, %v, %v", token, legacy, parseErr, read, readErr)
		}
		got, err := ParseFloatWithRangeError([]byte(token))
		field, fieldErr := GetFloatWithRangeError([]byte(`{"n":`+token+`}`), "n")
		if math.Float64bits(got) != math.Float64bits(want) || math.Float64bits(field) != math.Float64bits(want) ||
			err != wantErr || fieldErr != wantErr {
			t.Fatalf("%s parsed as %v, %v and %v, %v, want %v, %v", token, got, err, field, fieldErr, want, wantErr)
		}
	}
}

// Compare both decoders against the original bytes, including when the
// destination starts one byte into the input buffer.
func checkEscapedRoundTrip(t *testing.T, value string) {
	t.Helper()
	token := Escape(value)
	body := token[1 : len(token)-1]
	if got, err := ParseString(body); err != nil || got != value {
		t.Fatalf("encoded %q: %q, %v", value, got, err)
	}
	for _, shift := range []int{0, 1} {
		buf := make([]byte, len(body)+1)
		copy(buf, body)
		got, err := Unescape(buf[:len(body)], buf[shift:])
		if err != nil || string(got) != value {
			t.Fatalf("shift %d decoding %q: %q, %v", shift, body, got, err)
		}
	}
}

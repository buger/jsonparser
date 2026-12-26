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

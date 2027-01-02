package jsonparser

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"unsafe"
)

type ParseIntTest struct {
	in         string
	out        int64
	isErr      bool
	isOverflow bool
}

var parseIntTests = []ParseIntTest{
	{
		in:  "0",
		out: 0,
	},
	{
		in:  "1",
		out: 1,
	},
	{
		in:  "-1",
		out: -1,
	},
	{
		in:  "12345",
		out: 12345,
	},
	{
		in:  "-12345",
		out: -12345,
	},
	{
		in:  "9223372036854775807", // = math.MaxInt64
		out: 9223372036854775807,
	},
	{
		in:  "-9223372036854775808", // = math.MinInt64
		out: -9223372036854775808,
	},
	{
		in:  "-9223372036854775807", // = -math.MaxInt64 — slow path (19 digits), neg=T
		out: -9223372036854775807,
	},
	{
		in:         "-92233720368547758081",
		out:        0,
		isErr:      true,
		isOverflow: true,
	},
	{
		in:         "18446744073709551616", // = 2^64
		out:        0,
		isErr:      true,
		isOverflow: true,
	},
	{
		in:         "9223372036854775808", // = math.MaxInt64 - 1
		out:        0,
		isErr:      true,
		isOverflow: true,
	},
	{
		in:         "-9223372036854775809", // = math.MaxInt64 - 1
		out:        0,
		isErr:      true,
		isOverflow: true,
	},
	{
		in:    "",
		isErr: true,
	},
	{
		in:    "abc",
		isErr: true,
	},
	{
		in:    "12345x",
		isErr: true,
	},
	{
		in:    "123e5",
		isErr: true,
	},
	{
		in:    "9223372036854775807x",
		isErr: true,
	},
	{
		in:         "27670116110564327410",
		out:        0,
		isErr:      true,
		isOverflow: true,
	},
	{
		in:         "-27670116110564327410",
		out:        0,
		isErr:      true,
		isOverflow: true,
	},
}

// Verifies: SYS-REQ-015 [boundary]
// MCDC SYS-REQ-015: N/A
func TestBytesParseInt(t *testing.T) {
	for _, test := range parseIntTests {
		out, ok, overflow := parseInt([]byte(test.in))
		if overflow != test.isOverflow {
			t.Errorf("Test '%s' error return did not overflow expectation (obtained %t, expected %t)", test.in, overflow, test.isOverflow)
		}
		if ok != !test.isErr {
			t.Errorf("Test '%s' error return did not match expectation (obtained %t, expected %t)", test.in, !ok, test.isErr)
		} else if ok && out != test.out {
			t.Errorf("Test '%s' did not return the expected value (obtained %d, expected %d)", test.in, out, test.out)
		}
	}
}

// Verifies: SYS-REQ-015 [example]
// MCDC SYS-REQ-015: N/A
func BenchmarkParseInt(b *testing.B) {
	bytes := []byte("123")
	for i := 0; i < b.N; i++ {
		parseInt(bytes)
	}
}

// Alternative implementation using unsafe and delegating to strconv.ParseInt
// Verifies: SYS-REQ-015 [example]
// MCDC SYS-REQ-015: N/A
func BenchmarkParseIntUnsafeSlower(b *testing.B) {
	bytes := []byte("123")
	baseline, err := strconv.ParseInt(*(*string)(unsafe.Pointer(&bytes)), 10, 64)
	got, ok, overflow := parseInt(bytes)
	if err != nil || !ok || overflow || got != baseline {
		b.Fatalf("parseInt(%q) = (%d, %t, %t), expected baseline %d", bytes, got, ok, overflow, baseline)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		strconv.ParseInt(*(*string)(unsafe.Pointer(&bytes)), 10, 64)
	}
}

// Old implementation that did not check for overflows.
// Verifies: SYS-REQ-015 [example]
// MCDC SYS-REQ-015: N/A
func BenchmarkParseIntOverflows(b *testing.B) {
	bytes := []byte("123")
	baseline, parsed := parseIntOverflows(bytes)
	got, ok, overflow := parseInt(bytes)
	if !parsed || !ok || overflow || got != baseline {
		b.Fatalf("parseInt(%q) = (%d, %t, %t), expected baseline %d", bytes, got, ok, overflow, baseline)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parseIntOverflows(bytes)
	}
}

// Test helper for SYS-REQ-015.
func parseIntOverflows(bytes []byte) (v int64, ok bool) {
	if len(bytes) == 0 {
		return 0, false
	}

	var neg bool = false
	if bytes[0] == '-' {
		neg = true
		bytes = bytes[1:]
	}

	for _, c := range bytes {
		if c >= '0' && c <= '9' {
			v = (10 * v) + int64(c-'0')
		} else {
			return 0, false
		}
	}

	if neg {
		return -v, true
	} else {
		return v, true
	}
}

// Verifies: SYS-REQ-112, SYS-REQ-055
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
func TestNumberSyntaxAfterExponent(t *testing.T) {
	for _, token := range []string{"", "1e", "1e+", "1e+2", "1e-3", "1e3.", "1E9Z"} {
		input := []byte(token)
		if token != "" {
			doc := []byte("[0," + token + "]")
			n, err := GetArrayLen(doc)
			if json.Valid(input) {
				if n != 2 || err != nil {
					t.Fatalf("%s: count %d, %v", doc, n, err)
				}
			} else if n != 0 || err != MalformedArrayError {
				t.Fatalf("%s: count %d, %v", doc, n, err)
			}
		}
		if got, want := validJSONNumber(input), json.Valid(input); got != want {
			t.Errorf("%q validity = %v, want %v", token, got, want)
		}
	}
	// A digit after exponent whitespace starts a second value without a comma.
	calls := 0
	_, err := ArrayEach([]byte("[1e2 3]"), func(v []byte, k ValueType, off int, e error) {
		calls++
		if e != nil || string(v) != "1e2" || off != 1 || k != Number {
			t.Errorf("unexpected exponent callback %s %d %v %v", v, off, k, e)
		}
	})
	if err != MalformedArrayError || calls != 1 {
		t.Fatalf("missing separator after exponent: %d calls, %v", calls, err)
	}
}

// validJSONNumber decides whether a value inside a container is a number, and
// it had no test at all: only 30% of its statements ran, and the untested ones
// are the rules that make it a JSON number rather than "something that starts
// with a digit". The cases below are the grammar from RFC 8259 section 6,
// including the ones a lenient parser would wave through.
// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestValidJSONNumber(t *testing.T) {
	valid := []string{
		"0", "-0", "1", "-1", "10", "-10", "1234567890",
		"0.5", "-0.5", "1.0", "0.0",
		"1e5", "1E5", "1e+5", "1e-5", "1.5e-10", "-1.5E+10", "0e0",
	}
	for _, s := range valid {
		if n, err := GetArrayLen([]byte("[" + s + ",null]")); n != 2 || err != nil {
			t.Errorf("number %s in array: count %d, %v", s, n, err)
		}
		if !validJSONNumber([]byte(s)) {
			t.Errorf("validJSONNumber(%q) = false, want true", s)
		}
	}

	invalid := []string{
		"-", "--1", "+1", ".5", "-.5", "1.", "1..2",
		"01", "00", "-01",
		"1e", "1e+", "1e-", "1.e5",
		"0x10", "1x", "1_000", "Infinity", "NaN",
		" 1", "1 ", "\t1",
	}
	for _, s := range invalid {
		if validJSONNumber([]byte(s)) {
			t.Errorf("validJSONNumber(%q) = true, want false", s)
		}
	}
}

// validContainerPrimitive trims trailing whitespace only, which is not
// symmetric and is easy to "fix" into something that accepts a leading space
// too. Empty and whitespace-only values are rejected rather than passed on to
// validJSONNumber, which expects at least one byte.
// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestValidContainerPrimitive(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"true", true},
		{"false", true},
		{"null", true},
		{"truex", false},
		{"1", true},
		{"1.5", true},
		{"-0", true},
		{"1 ", true},
		{"1\t", true},
		{" true ", false},
		{" true", false},
		{"", false},
		{" ", false},
		{"  ", false},
	}

	for _, tc := range tests {
		if tc.want {
			if n, err := GetObjectLen([]byte(`{"v":` + tc.in + "}")); n != 1 || err != nil {
				t.Errorf("primitive %q in object: count %d, %v", tc.in, n, err)
			}
		}
		if got := validContainerPrimitive([]byte(tc.in)); got != tc.want {
			t.Errorf("validContainerPrimitive(%q) = %v, want %v", tc.in, got, tc.want)
		}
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

// Verifies: SYS-REQ-015, SYS-REQ-058, SYS-REQ-059, SYS-REQ-064 [property]
// reqproof:proptest bytes.firstSixteen
func TestDecimalWordLanes(t *testing.T) {
	for _, prefix := range []string{"", "-"} {
		for i := 0; i < 16; i++ {
			data := []byte(prefix + "1234567890123456")
			for b := 0; b < 256; b++ {
				data[len(prefix)+i] = byte(b)
				got, ok, overflow := parseInt(data)
				want, err := strconv.ParseInt(string(data), 10, 64)
				valid := b >= '0' && b <= '9' || prefix == "" && i == 0 && b == '-'
				if overflow || ok != valid || (ok && (err != nil || got != want)) {
					t.Fatalf("%q: got (%d,%t,%t), want digit=%t value=%d", data, got, ok, overflow, valid, want)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-046, SYS-REQ-115 [property]
// reqproof:proptest parser.skipArrayRun
func TestArrayRunStopsBeforeStructuralBytes(t *testing.T) {
	for i := 0; i < 24; i++ {
		data := bytes.Repeat([]byte("2"), 24)
		for b := 0; b < 256; b++ {
			data[i] = byte(b)
			end := skipArrayRun(data, 0)
			if structural[b] && end > i {
				t.Fatalf("skipped %q at %d, resumed at %d", b, i, end)
			}
		}
	}
}

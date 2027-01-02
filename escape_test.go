package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: N/A
func TestH2I(t *testing.T) {
	hexChars := []byte{'0', '9', 'A', 'F', 'a', 'f', 'x', '\000'}
	hexValues := []int{0, 9, 10, 15, 10, 15, -1, -1}

	for i, c := range hexChars {
		if v := h2I(c); v != hexValues[i] {
			t.Errorf("h2I('%c') returned wrong value (obtained %d, expected %d)", c, v, hexValues[i])
		}
	}
}

type escapedUnicodeRuneTest struct {
	in    string
	isErr bool
	out   rune
	len   int
}

var commonUnicodeEscapeTests = []escapedUnicodeRuneTest{
	{in: `\u0041`, out: 'A', len: 6},
	{in: `\u0000`, out: 0, len: 6},
	{in: `\u00b0`, out: '°', len: 6},
	{in: `\u00B0`, out: '°', len: 6},

	{in: `\x1234`, out: 0x1234, len: 6}, // These functions do not check the \u prefix

	{in: ``, isErr: true},
	{in: `\`, isErr: true},
	{in: `\u`, isErr: true},
	{in: `\u1`, isErr: true},
	{in: `\u11`, isErr: true},
	{in: `\u111`, isErr: true},
	{in: `\u123X`, isErr: true},
}

var singleUnicodeEscapeTests = append([]escapedUnicodeRuneTest{
	{in: `\uD83D`, out: 0xD83D, len: 6},
	{in: `\uDE03`, out: 0xDE03, len: 6},
	{in: `\uFFFF`, out: 0xFFFF, len: 6},
	{in: `\uFF11`, out: '１', len: 6},
}, commonUnicodeEscapeTests...)

var multiUnicodeEscapeTests = append([]escapedUnicodeRuneTest{
	// Lone surrogates: malformed per RFC 8259/WHATWG. Match encoding/json by
	// substituting U+FFFD (utf8.RuneError) and consuming only the 6 bytes of
	// the lone-surrogate escape. See DEFECT-260727-SNGT.
	{in: `\uD83D`, out: utf8.RuneError, len: 6}, // lone high surrogate
	{in: `\uDE03`, out: utf8.RuneError, len: 6}, // lone low surrogate
	{in: `\uFFFF`, out: '\uFFFF', len: 6},
	{in: `\uFF11`, out: '１', len: 6},

	{in: `\uD83D\uDE03`, out: '\U0001F603', len: 12},
	{in: `\uD800\uDC00`, out: '\U00010000', len: 12},

	{in: `\uD800\`, out: utf8.RuneError, len: 6},      // high surrogate not followed by "\u" → lone high
	{in: `\uD800\u`, isErr: true},                     // second escape truncated → malformed
	{in: `\uD800\uD`, isErr: true},                    // second escape truncated → malformed
	{in: `\uD800\uDC`, isErr: true},                   // second escape truncated → malformed
	{in: `\uD800\uDC0`, isErr: true},                  // second escape truncated → malformed
	{in: `\uD800\uDBFF`, out: utf8.RuneError, len: 6}, // second escape is high surrogate, not low → lone high
}, commonUnicodeEscapeTests...)

// Verifies: SYS-REQ-014 [malformed]
// MCDC SYS-REQ-014: N/A
func TestDecodeSingleUnicodeEscape(t *testing.T) {
	for _, test := range singleUnicodeEscapeTests {
		r, ok := decodeSingleUnicodeEscape([]byte(test.in))
		isErr := !ok

		if isErr != test.isErr {
			t.Errorf("decodeSingleUnicodeEscape(%s) returned isErr mismatch: expected %t, obtained %t", test.in, test.isErr, isErr)
		} else if isErr {
			continue
		} else if r != test.out {
			t.Errorf("decodeSingleUnicodeEscape(%s) returned rune mismatch: expected %x (%c), obtained %x (%c)", test.in, test.out, test.out, r, r)
		}
	}
}

// Verifies: SYS-REQ-014 [malformed]
// MCDC SYS-REQ-014: N/A
func TestDecodeUnicodeEscape(t *testing.T) {
	for _, test := range multiUnicodeEscapeTests {
		r, len := decodeUnicodeEscape([]byte(test.in))
		isErr := (len == -1)

		if isErr != test.isErr {
			t.Errorf("decodeUnicodeEscape(%s) returned isErr mismatch: expected %t, obtained %t", test.in, test.isErr, isErr)
		} else if isErr {
			continue
		} else if len != test.len {
			t.Errorf("decodeUnicodeEscape(%s) returned length mismatch: expected %d, obtained %d", test.in, test.len, len)
		} else if r != test.out {
			t.Errorf("decodeUnicodeEscape(%s) returned rune mismatch: expected %x (%c), obtained %x (%c)", test.in, test.out, test.out, r, r)
		}
	}
}

type unescapeTest struct {
	in       string // escaped string
	out      string // expected unescaped string
	canAlloc bool   // can unescape cause an allocation (depending on buffer size)? true iff 'in' contains escape sequence(s)
	isErr    bool   // should this operation result in an error
}

var unescapeTests = []unescapeTest{
	{in: ``, out: ``, canAlloc: false},
	{in: `a`, out: `a`, canAlloc: false},
	{in: `abcde`, out: `abcde`, canAlloc: false},

	{in: `ab\n`, out: "ab\n", canAlloc: true},
	{in: `ab\\de`, out: `ab\de`, canAlloc: true},
	{in: `ab\"de`, out: `ab"de`, canAlloc: true},
	{in: `ab \u00B0 de`, out: `ab ° de`, canAlloc: true},
	{in: `ab \uFF11 de`, out: `ab １ de`, canAlloc: true},
	{in: `\uFFFF`, out: "\uFFFF", canAlloc: true},
	{in: `ab \uD83D\uDE03 de`, out: "ab \U0001F603 de", canAlloc: true},
	{in: `\u0000\u0000\u0000\u0000\u0000`, out: "\u0000\u0000\u0000\u0000\u0000", canAlloc: true},
	{in: `\u0000 \u0000 \u0000 \u0000 \u0000`, out: "\u0000 \u0000 \u0000 \u0000 \u0000", canAlloc: true},
	{in: ` \u0000 \u0000 \u0000 \u0000 \u0000 `, out: " \u0000 \u0000 \u0000 \u0000 \u0000 ", canAlloc: true},

	// Lone surrogates: malformed per RFC 8259/WHATWG. Match encoding/json by
	// substituting U+FFFD and preserving the following literal bytes. See
	// DEFECT-260727-SNGT.
	{in: `\uD800`, out: "\uFFFD", canAlloc: true},
	{in: `abcde\uD800`, out: "abcde\uFFFD", canAlloc: true},
	{in: `ab\uD800de`, out: "ab\uFFFDde", canAlloc: true},
	{in: `\uD800abcde`, out: "\uFFFDabcde", canAlloc: true},
	{in: `\uDB29A7FA`, out: "\uFFFDA7FA", canAlloc: true},   // high surrogate followed by non-escape bytes
	{in: `\uD800\u0041`, out: "\uFFFDA", canAlloc: true},    // high surrogate followed by BMP escape
	{in: `\uDC00`, out: "\uFFFD", canAlloc: true},           // lone low surrogate
	{in: `\uD800\uDC00`, out: "\U00010000", canAlloc: true}, // valid pair still works

	// Truncated / malformed escape sequences (non-surrogate) still error.
	{in: `abcde\`, isErr: true},
	{in: `abcde\x`, isErr: true},
	{in: `abcde\u`, isErr: true},
	{in: `abcde\u1`, isErr: true},
	{in: `abcde\u12`, isErr: true},
	{in: `abcde\u123`, isErr: true},
}

// isSameMemory checks if two slices contain the same memory pointer (meaning one is a
// subslice of the other, with possibly differing lengths/capacities).
// Test helper for SYS-REQ-014.
func isSameMemory(a, b []byte) bool {
	if cap(a) == 0 || cap(b) == 0 {
		return cap(a) == cap(b)
	} else if a, b = a[:1], b[:1]; a[0] != b[0] {
		return false
	} else {
		a[0]++
		same := (a[0] == b[0])
		a[0]--
		return same
	}

}

// Verifies: SYS-REQ-014 [malformed]
// MCDC SYS-REQ-014: N/A
func TestUnescape(t *testing.T) {
	for _, test := range unescapeTests {
		type bufferTestCase struct {
			buf        []byte
			isTooSmall bool
		}

		var bufs []bufferTestCase

		if len(test.in) == 0 {
			// If the input string is length 0, only a buffer of size 0 is a meaningful test
			bufs = []bufferTestCase{{nil, false}}
		} else {
			// For non-empty input strings, we can try several buffer sizes (0, len-1, len)
			bufs = []bufferTestCase{
				{nil, true},
				{make([]byte, 0, len(test.in)-1), true},
				{make([]byte, 0, len(test.in)), false},
			}
		}

		for _, buftest := range bufs {
			in := []byte(test.in)
			buf := buftest.buf

			out, err := Unescape(in, buf)
			isErr := (err != nil)
			isAlloc := !isSameMemory(out, in) && !isSameMemory(out, buf)

			if isErr != test.isErr {
				t.Errorf("Unescape(`%s`, bufsize=%d) returned isErr mismatch: expected %t, obtained %t", test.in, cap(buf), test.isErr, isErr)
				break
			} else if isErr {
				continue
			} else if !bytes.Equal(out, []byte(test.out)) {
				t.Errorf("Unescape(`%s`, bufsize=%d) returned unescaped mismatch: expected `%s` (%v, len %d), obtained `%s` (%v, len %d)", test.in, cap(buf), test.out, []byte(test.out), len(test.out), string(out), out, len(out))
				break
			} else if isAlloc != (test.canAlloc && buftest.isTooSmall) {
				t.Errorf("Unescape(`%s`, bufsize=%d) returned isAlloc mismatch: expected %t, obtained %t", test.in, cap(buf), buftest.isTooSmall, isAlloc)
				break
			}
		}
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestUnescapeOverlappingBuffers(t *testing.T) {
	for _, test := range unescapeTests {
		if !test.isErr {
			checkEscapedBodyRoundTrip(t, test.out)
		}
		n := len(test.in)
		// Shift the destination from just before to just after the input,
		// covering both directions of overlap and exact in-place decoding.
		for start := 0; start <= 2*n; start++ {
			b := bytes.Repeat([]byte{'!'}, 3*n)
			in := b[n : 2*n]
			copy(in, test.in)
			out := b[start : start+n : start+n]
			got, err := Unescape(in, out)
			if test.isErr {
				if err != MalformedStringEscapeError || got != nil {
					t.Fatalf("Unescape(%q, shift %d) = %q, %v, want malformed escape", test.in, start-n, got, err)
				}
				continue
			}
			if err != nil || string(got) != test.out {
				t.Fatalf("Unescape(%q, shift %d) = %q, %v, want %q", test.in, start-n, got, err, test.out)
			}
			want := in
			if test.canAlloc {
				want = out
			}
			if len(got) > 0 && &got[0] != &want[0] {
				t.Fatalf("Unescape(%q, shift %d) returned the wrong buffer", test.in, start-n)
			}
		}
	}
}

// =============================================================================
// Lone-Unicode-surrogate regression tests (DEFECT-260727-SNGT).
//
// Root cause: decodeUnicodeEscape (escape.go:115) read a high surrogate and
// then called decodeSingleUnicodeEscape(in[6:]) to fetch the low surrogate
// WITHOUT verifying in[6:8] == "\u". decodeSingleUnicodeEscape assumes the
// "\u" prefix and reads hex at fixed offsets, so literal bytes following a
// lone high surrogate (e.g. the "A7FA" after "\uDB29") were misread as a low
// surrogate and a bogus non-BMP code point was synthesized. The fix matches
// encoding/json: a lone surrogate (high or low) is malformed → substitute
// U+FFFD and consume only the 6 bytes of the lone-surrogate escape.
// =============================================================================

const replacementChar = "\uFFFD"

// Verifies: SYS-REQ-014 [boundary] — lone high surrogate → U+FFFD, no
// following bytes consumed.
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestUnescapeLoneHighSurrogate(t *testing.T) {
	out, err := Unescape([]byte(`\uDB29`), nil)
	if err != nil {
		t.Fatalf("Unescape(`\\uDB29`) returned error %v; expected U+FFFD substitution", err)
	}
	if got := string(out); got != replacementChar {
		t.Errorf("Unescape(`\\uDB29`) = %q; expected %q (U+FFFD)", got, replacementChar)
	}
	checkEscapedBodyRoundTrip(t, string(out))
}

// Verifies: SYS-REQ-014 [boundary] — the bug: high surrogate followed by
// non-escape bytes was synthesizing U+DC271; must be U+FFFD + literal "A7FA".
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestUnescapeLoneHighSurrogateFollowedByNonEscape(t *testing.T) {
	out, err := Unescape([]byte(`\uDB29A7FA`), nil)
	if err != nil {
		t.Fatalf("Unescape(`\\uDB29A7FA`) returned error %v; expected U+FFFD + literal A7FA", err)
	}
	if want, got := replacementChar+"A7FA", string(out); got != want {
		t.Errorf("Unescape(`\\uDB29A7FA`) = %q; expected %q", got, want)
	}
	checkEscapedBodyRoundTrip(t, string(out))
}

// Verifies: SYS-REQ-014 [boundary] — lone low surrogate → U+FFFD.
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestUnescapeLoneLowSurrogate(t *testing.T) {
	out, err := Unescape([]byte(`\uDC00`), nil)
	if err != nil {
		t.Fatalf("Unescape(`\\uDC00`) returned error %v; expected U+FFFD substitution", err)
	}
	if got := string(out); got != replacementChar {
		t.Errorf("Unescape(`\\uDC00`) = %q; expected %q (U+FFFD)", got, replacementChar)
	}
	checkEscapedBodyRoundTrip(t, string(out))
}

// Verifies: SYS-REQ-014 [boundary] — high surrogate followed by a "\u" escape
// that is NOT a low surrogate (here a BMP codepoint U+0041 'A') → U+FFFD + 'A'.
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestUnescapeHighSurrogateThenNonSurrogate(t *testing.T) {
	out, err := Unescape([]byte(`\uD800\u0041`), nil)
	if err != nil {
		t.Fatalf("Unescape(`\\uD800\\u0041`) returned error %v; expected U+FFFD + A", err)
	}
	if want, got := replacementChar+"A", string(out); got != want {
		t.Errorf("Unescape(`\\uD800\\u0041`) = %q; expected %q", got, want)
	}
	checkEscapedBodyRoundTrip(t, string(out))
}

// Verifies: SYS-REQ-014 [happy-path] — a valid UTF-16 surrogate pair must
// still combine into the supplementary-plane code point (regression guard).
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestUnescapeValidSurrogatePairStillWorks(t *testing.T) {
	out, err := Unescape([]byte(`\uD800\uDC00`), nil)
	if err != nil {
		t.Fatalf("Unescape(`\\uD800\\uDC00`) returned error %v; expected U+10000", err)
	}
	if want, got := "\U00010000", string(out); got != want {
		t.Errorf("Unescape(`\\uD800\\uDC00`) = %q; expected %q", got, want)
	}
	checkEscapedBodyRoundTrip(t, string(out))
}

// Verifies: SYS-REQ-014 [differential] — for a corpus of lone-surrogate
// inputs, ParseString must byte-match encoding/json.Unmarshal (the oracle
// exercised by the FuzzJSONStructureAware checkParseStringGate finder).
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestParseStringLoneSurrogateMatchesEncodingJSON(t *testing.T) {
	corpus := []string{
		`\uDB29`,
		`\uDB29A7FA`,
		`\uDB29A7FA71 a`,
		`\uD800`,
		`\uD83D`,
		`\uDBFF`,
		`\uDC00`,
		`\uDFFF`,
		`\uDE03`,
		`\uD800\u0041`,
		`\uD800\uD800`,
		`\uD800\uDBFF`,
		`\uD800\uE000`,
		`\uD800\uFFFF`,
		`\uDB29\uDC00`,
		`\uD83D\uDE03 more`,
		`\uD800\uDC00`,
		`\u0000\uD800\u0000`,
	}
	for _, esc := range corpus {
		// Reference oracle: encoding/json unescapes the quoted string.
		var want string
		jsonInput := `"` + esc + `"`
		if err := json.Unmarshal([]byte(jsonInput), &want); err != nil {
			// encoding/json rejects malformed escapes (e.g. truncated "\u"). The
			// corpus above is chosen to all be accepted; if one is rejected we
			// want to know rather than silently skip.
			t.Errorf("encoding/json rejected corpus input %q: %v", jsonInput, err)
			continue
		}

		checkEscapedBodyRoundTrip(t, want)
		got, err := ParseString([]byte(esc))
		if err != nil {
			t.Errorf("ParseString(%q) returned error %v; encoding/json accepted it as %q", esc, err, want)
			continue
		}
		if got != want {
			t.Errorf("ParseString(%q) divergence:\n  got  = %q (% x)\n  want = %q (% x)",
				esc, got, []byte(got), want, []byte(want))
		}
	}
}

// Verifies: SYS-REQ-014 (escape handling)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestEscape(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "hello", want: `"hello"`},
		{name: "quotation mark", in: `"`, want: `"\""`},
		{name: "reverse solidus", in: `\`, want: `"\\"`},
		{name: "solidus", in: `/`, want: `"/"`},
		{name: "backspace", in: "\b", want: `"\b"`},
		{name: "form feed", in: "\f", want: `"\f"`},
		{name: "line feed", in: "\n", want: `"\n"`},
		{name: "carriage return", in: "\r", want: `"\r"`},
		{name: "tab", in: "\t", want: `"\t"`},
		{name: "unicode escape", in: "\x01", want: `"\u0001"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checkEscapedBodyRoundTrip(t, test.in)
			escaped := Escape(test.in)
			if got := string(escaped); got != test.want {
				t.Fatalf("Escape(%q) = %q; want %q", test.in, got, test.want)
			}

			unescaped, err := Unescape(escaped[1:len(escaped)-1], nil)
			if err != nil {
				t.Fatalf("Unescape(Escape(%q)) returned error: %v", test.in, err)
			}
			if got := string(unescaped); got != test.in {
				t.Fatalf("Unescape(Escape(%q)) = %q; want %q", test.in, got, test.in)
			}
		})
	}
}

// Verifies: SYS-REQ-014 (escape handling)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestEscapeControlChars(t *testing.T) {
	for c := byte(0); c < 0x20; c++ {
		checkEscapedBodyRoundTrip(t, string([]byte{c}))
		escaped := Escape(string([]byte{c}))

		var want string
		switch c {
		case '\b':
			want = `"\b"`
		case '\f':
			want = `"\f"`
		case '\n':
			want = `"\n"`
		case '\r':
			want = `"\r"`
		case '\t':
			want = `"\t"`
		default:
			want = string([]byte{'"', '\\', 'u', '0', '0', lowerHex[c>>4], lowerHex[c&0x0f], '"'})
		}

		if got := string(escaped); got != want {
			t.Errorf("Escape control character 0x%02x = %q; want %q", c, got, want)
		}

		unescaped, err := Unescape(escaped[1:len(escaped)-1], nil)
		if err != nil {
			t.Errorf("Unescape(Escape(0x%02x)) returned error: %v", c, err)
			continue
		}
		if len(unescaped) != 1 || unescaped[0] != c {
			t.Errorf("Unescape(Escape(0x%02x)) = % x; want %02x", c, unescaped, c)
		}
	}
}

// Verifies: SYS-REQ-014 (escape handling)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestEscapeUnicode(t *testing.T) {
	in := "你好，世界 🌍"
	checkEscapedBodyRoundTrip(t, in)
	escaped := Escape(in)
	if want := `"` + in + `"`; string(escaped) != want {
		t.Fatalf("Escape(%q) = %q; want %q", in, escaped, want)
	}

	unescaped, err := Unescape(escaped[1:len(escaped)-1], nil)
	if err != nil {
		t.Fatalf("Unescape(Escape(%q)) returned error: %v", in, err)
	}
	if got := string(unescaped); got != in {
		t.Fatalf("Unescape(Escape(%q)) = %q; want %q", in, got, in)
	}
}

// Verifies: SYS-REQ-014 (escape handling)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestEscapeEmptyString(t *testing.T) {
	checkEscapedBodyRoundTrip(t, "")
	if got, want := string(Escape("")), `""`; got != want {
		t.Fatalf("Escape(\"\") = %q; want %q", got, want)
	}
}

// Verifies: SYS-REQ-009 (Set)
// Verifies: SYS-REQ-009 (Set)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func TestSetString(t *testing.T) {
	got, err := SetString([]byte(`{"key":"old"}`), "hello", "key")
	if err != nil {
		t.Fatalf("SetString returned error: %v", err)
	}
	if !json.Valid(got) {
		t.Fatalf("SetString returned invalid JSON: %s", got)
	}
	if want := `{"key":"hello"}`; string(got) != want {
		t.Fatalf("SetString result = %s; want %s", got, want)
	}
}

// Verifies: SYS-REQ-002 (GetString)
// Verifies: SYS-REQ-009 (Set)
// Verifies: SYS-REQ-009 (Set)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func TestSetStringRoundTrip(t *testing.T) {
	const want = "你好 🌍"
	data, err := SetString([]byte(`{"key":null,"keep":1}`), want, "key")
	if string(data) != `{"key":"你好 🌍","keep":1}` {
		t.Fatalf("unexpected replacement: %q, %v", data, err)
	}
	if err != nil {
		t.Fatalf("SetString returned error: %v", err)
	}

	got, err := GetString(data, "key")
	if err != nil {
		t.Fatalf("GetString returned error: %v", err)
	}
	if got != want {
		t.Fatalf("GetString after SetString = %q; want %q", got, want)
	}
}

// Verifies: SYS-REQ-002 (GetString)
// Verifies: SYS-REQ-009 (Set)
// Verifies: SYS-REQ-009 (Set)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func TestSetStringSpecialChars(t *testing.T) {
	tests := []string{
		`a\b`,
		`a"b`,
		"a\nb",
		"a\tb",
	}

	for _, want := range tests {
		t.Run(want, func(t *testing.T) {
			data, err := SetString([]byte(`{"key":"","keep":1}`), want, "key")
			if string(data) != `{"key":`+string(Escape(want))+`,"keep":1}` {
				t.Fatalf("unexpected quoted replacement: %q, %v", data, err)
			}
			if err != nil {
				t.Fatalf("SetString(%q) returned error: %v", want, err)
			}
			if !json.Valid(data) {
				t.Fatalf("SetString(%q) returned invalid JSON: %s", want, data)
			}

			got, err := GetString(data, "key")
			if err != nil {
				t.Fatalf("GetString after SetString(%q) returned error: %v", want, err)
			}
			if got != want {
				t.Fatalf("GetString after SetString(%q) = %q; want %q", want, got, want)
			}
		})
	}
}

func checkEscapedBodyRoundTrip(t *testing.T, value string) {
	t.Helper()
	quoted := Escape(value)
	if len(quoted) < 2 || quoted[0] != '"' || quoted[len(quoted)-1] != '"' {
		t.Fatalf("Escape returned an unquoted value: %q", quoted)
	}
	body := quoted[1 : len(quoted)-1]
	if got, err := ParseString(body); err != nil || got != value {
		t.Fatalf("ParseString after Escape = %q, %v, want %q", got, err, value)
	}
	if got, err := Unescape(body, body); err != nil || string(got) != value {
		t.Fatalf("in-place Unescape after Escape = %q, %v, want %q", got, err, value)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval1_Unescape_LoopExitsOnSingleEscape(t *testing.T) {
	checkDecodedEscape(t, `hello\nworld`, "hello\nworld")
	out, err := Unescape([]byte(`hello\nworld`), make([]byte, 64))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "hello\nworld" {
		t.Fatalf("unexpected result: %q", out)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval1_Unescape_LoopExitsOnTrailingEscape(t *testing.T) {
	checkDecodedEscape(t, `\n`, "\n")
	out, err := Unescape([]byte(`\n`), make([]byte, 64))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "\n" {
		t.Fatalf("unexpected result: %q", out)
	}
}

// =============================================================================
// REMOVAL 3: `r <= basicMultilingualPlaneOffset` removed in decodeUnicodeEscape
// Verify that decodeSingleUnicodeEscape can NEVER produce r > 0xFFFF.
// =============================================================================

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval3_DecodeSingleUnicodeEscape_MaxValue(t *testing.T) {
	checkDecodedEscape(t, `\uFFFF`, "\uFFFF")
	// \uFFFF is the maximum possible value from a single \uXXXX escape.
	// 4 hex digits: max = 0xFFFF = 65535 = basicMultilingualPlaneOffset
	r, ok := decodeSingleUnicodeEscape([]byte(`\uFFFF`))
	if !ok {
		t.Fatal("failed to decode \\uFFFF")
	}
	if r != 0xFFFF {
		t.Fatalf("expected 0xFFFF, got 0x%X", r)
	}
	if r > basicMultilingualPlaneOffset {
		t.Fatalf("UNSAFE: r=0x%X exceeds BMP offset 0x%X", r, basicMultilingualPlaneOffset)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval3_DecodeSingleUnicodeEscape_MinValue(t *testing.T) {
	checkDecodedEscape(t, `\u0000`, "\x00")
	r, ok := decodeSingleUnicodeEscape([]byte(`\u0000`))
	if !ok {
		t.Fatal("failed to decode \\u0000")
	}
	if r != 0 {
		t.Fatalf("expected 0, got 0x%X", r)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval3_DecodeUnicodeEscape_BMP_NonSurrogate(t *testing.T) {
	checkDecodedEscape(t, `\u0041`, "A")
	// \u0041 = 'A', well within BMP and not a surrogate
	r, n := decodeUnicodeEscape([]byte(`\u0041`))
	if n != 6 {
		t.Fatalf("expected consumed=6, got %d", n)
	}
	if r != 'A' {
		t.Fatalf("expected 'A', got %c (0x%X)", r, r)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval3_DecodeUnicodeEscape_HighSurrogateAlone(t *testing.T) {
	checkDecodedEscape(t, `\uD800`, string(utf8.RuneError))
	// \uD800 is a lone high surrogate. Per RFC 8259/WHATWG a lone surrogate in
	// a JSON string is malformed; match encoding/json by substituting U+FFFD
	// and consuming only the 6 bytes of the escape (DEFECT-260727-SNGT).
	r, n := decodeUnicodeEscape([]byte(`\uD800`))
	if n != 6 {
		t.Fatalf("expected consumed=6 for lone high surrogate (U+FFFD substitution), got n=%d", n)
	}
	if r != utf8.RuneError {
		t.Fatalf("expected U+FFFD (utf8.RuneError), got U+%X", r)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval3_DecodeUnicodeEscape_ValidSurrogatePair(t *testing.T) {
	checkDecodedEscape(t, `\uD83D\uDE00`, "😀")
	// \uD83D\uDE00 = U+1F600 (grinning face emoji)
	r, n := decodeUnicodeEscape([]byte(`\uD83D\uDE00`))
	if n != 12 {
		t.Fatalf("expected consumed=12, got %d", n)
	}
	if r != 0x1F600 {
		t.Fatalf("expected U+1F600, got U+%X", r)
	}
}

// Verifies: SYS-REQ-014 [formal]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval3_MathematicalProof(t *testing.T) {
	// Mathematical proof: decodeSingleUnicodeEscape computes
	// h1<<12 + h2<<8 + h3<<4 + h4
	// where h1..h4 are in [0, 15].
	// Maximum: 15<<12 + 15<<8 + 15<<4 + 15 = 61440 + 3840 + 240 + 15 = 65535 = 0xFFFF
	// This equals basicMultilingualPlaneOffset exactly.
	// Therefore r <= basicMultilingualPlaneOffset is ALWAYS true.
	maxR := rune(15<<12 + 15<<8 + 15<<4 + 15)
	checkDecodedEscape(t, fmt.Sprintf(`\u%04X`, maxR), string(maxR))
	if maxR != basicMultilingualPlaneOffset {
		t.Fatalf("max possible rune 0x%X != basicMultilingualPlaneOffset 0x%X", maxR, basicMultilingualPlaneOffset)
	}
	t.Logf("PROVEN: max rune from \\uXXXX = 0x%X = basicMultilingualPlaneOffset", maxR)
}

// =============================================================================
// ADDITIONAL: Test that the Unescape loop change doesn't affect error handling
// =============================================================================

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => TRUE
func TestRemoval1_Unescape_InvalidEscape(t *testing.T) {
	if s, err := ParseString([]byte(`\z`)); err != MalformedValueError || s != "" {
		t.Fatalf("unknown escape = %q, %v", s, err)
	}
	checkEscapedBody(t, `\z`)
	_, err := Unescape([]byte(`\z`), make([]byte, 64))
	if err == nil {
		t.Fatal("expected MalformedStringEscapeError for \\z")
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval1_Unescape_ConsecutiveEscapes(t *testing.T) {
	checkDecodedEscape(t, `\n\t\r`, "\n\t\r")
	out, err := Unescape([]byte(`\n\t\r`), make([]byte, 64))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != "\n\t\r" {
		t.Fatalf("unexpected result: %q", out)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestRemoval1_Unescape_EscapedQuote(t *testing.T) {
	checkDecodedEscape(t, `hello\"world`, `hello"world`)
	out, err := Unescape([]byte(`hello\"world`), make([]byte, 64))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(out) != `hello"world` {
		t.Fatalf("unexpected result: %q", out)
	}
}

func checkDecodedEscape(t *testing.T, body, want string) {
	t.Helper()
	if got, err := ParseString([]byte(body)); err != nil || got != want {
		t.Fatalf("ParseString(%q) = %q, %v, want %q", body, got, err, want)
	}
	checkEscapedBody(t, want)
}

func unescapeToUTF8(in, out []byte) (inLen int, outLen int) {
	return unescapeToUTF8Config(DefaultConfig, in, out)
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
// reqproof:proptest escape.Escape, escape.measureJSONLiteral, escape.appendJSONLiteral, escape.jsonKeyLen, escape.writeJSONKey, escape.SetString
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

// Verifies: SYS-REQ-014
// reqproof:proptest:skip exhaustive byte encoding and single allocation check
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestEscapeEveryByte(t *testing.T) {
	var input, want strings.Builder
	want.WriteByte('"')
	for n := 0; n < 256; n++ {
		c := byte(n)
		input.WriteByte(c)
		// Escape works on bytes. Preserve high bytes, including invalid UTF-8.
		if c >= 32 && c != '"' && c != '\\' {
			want.WriteByte(c)
		} else {
			encoded, err := json.Marshal(string(c))
			if err != nil {
				t.Fatal(err)
			}
			want.Write(encoded[1 : len(encoded)-1])
		}
	}
	want.WriteByte('"')
	value := input.String()
	var got []byte
	allocs := testing.AllocsPerRun(10, func() { got = Escape(value) })
	if string(got) != want.String() || len(got) != jsonKeyLen(value) {
		t.Fatalf("got %q, want %q", got, want.String())
	}
	if allocs > 1 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
		t.Fatalf("%.0f allocations for a single literal", allocs)
	}
}

var benchmarkEscaped []byte

func BenchmarkEscapeSizes(b *testing.B) {
	for _, tc := range []struct{ name, input, want string }{
		{"short", "abc", `"abc"`},
		{"plain", strings.Repeat("a", 1024), `"` + strings.Repeat("a", 1024) + `"`},
		{"sparse", strings.Repeat("x", 1023) + "\t", `"` + strings.Repeat("x", 1023) + `\t"`},
		{"mixed", strings.Repeat("test\t", 205), `"` + strings.Repeat(`test\t`, 205) + `"`},
		{"front", "\n" + strings.Repeat("x", 1023), `"\n` + strings.Repeat("x", 1023) + `"`},
		{"prose", strings.Repeat("plain text and symbols!\t", 43), `"` + strings.Repeat(`plain text and symbols!\t`, 43) + `"`},
		{"tabs", strings.Repeat("a\t", 512), `"` + strings.Repeat(`a\t`, 512) + `"`},
		{"control", strings.Repeat("\x01", 1024), `"` + strings.Repeat(`\u0001`, 1024) + `"`},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchmarkEscaped = Escape(tc.input)
				if string(benchmarkEscaped) != tc.want {
					b.Fatalf("Escape = %q", benchmarkEscaped)
				}
			}
		})
	}
}

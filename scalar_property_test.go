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
}

// Verifies: SYS-REQ-014, SYS-REQ-038, SYS-REQ-060, SYS-REQ-061, SYS-REQ-062, SYS-REQ-108 [property]
// reqproof:proptest escape.combineUTF16Surrogates, escape.isUTF16EncodedRune, escape.h2I, escape.decodeSingleUnicodeEscape, escape.decodeUnicodeEscape
// reqproof:proptest escape.unescapeToUTF8, escape.unescapeToUTF8Config, escape.Unescape, escape.unescapeConfig, parser.decodeString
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
			if (refErr == nil && (err != nil || got != want)) || (refErr != nil && err != MalformedValueError) {
				t.Fatalf("ParseString(%q) = %q, %v, reference %q, %v", body, got, err, want, refErr)
			}
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-014 [property]
// reqproof:proptest escape.Escape, escape.appendJSONLiteral, escape.jsonKeyLen, escape.writeJSONKey, escape.SetString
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
		got, err := ParseFloatWithRangeError([]byte(token))
		field, fieldErr := GetFloatWithRangeError([]byte(`{"n":`+token+`}`), "n")
		if math.Float64bits(got) != math.Float64bits(want) || math.Float64bits(field) != math.Float64bits(want) ||
			err != wantErr || fieldErr != wantErr {
			t.Fatalf("%s parsed as %v, %v and %v, %v, want %v, %v", token, got, err, field, fieldErr, want, wantErr)
		}
	}
}

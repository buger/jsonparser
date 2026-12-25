package jsonparser

import (
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-047
// SYS-REQ-047:totality:nominal
// SYS-REQ-047:totality:negative
func TestNegativeSelectorPartitions(t *testing.T) {
	for _, part := range []string{"[-1]", "[-2]", "[-9223372036854775808]", "[-" + strings.Repeat("9", 256) + "]"} {
		for _, doc := range []string{"[]", "[1]", "[1,2]"} {
			v, k, o, e := Get([]byte(doc), part)
			if v != nil || k != NotExist || o != -1 || e != KeyPathNotFoundError {
				t.Fatalf("Get(%q,%q) = %q, %v, %d, %v", doc, part, v, k, o, e)
			}
		}
		if v, e := GetInt([]byte(`{"`+part+`":7}`), part); v != 7 || e != nil {
			t.Fatal(part, v, e)
		}
	}
}

// Verifies: SYS-REQ-093
// SYS-REQ-093:totality:nominal
// SYS-REQ-093:totality:negative
func TestUnicodeBoundaryPartitions(t *testing.T) {
	for _, body := range []string{"", "\ufeff", "\u200d", "雪", "🚀", "\xff"} {
		for n := 0; n <= len(body); n++ {
			v, e := GetString([]byte(`"` + body[:n] + `"`))
			if v != body[:n] || e != nil {
				t.Fatalf("prefix %x yielded %x, %v", body[:n], v, e)
			}
		}
	}
	for _, s := range []string{`"\ud800"`, `"\udfff"`} {
		if v, e := GetString([]byte(s)); v != "\ufffd" || e != nil {
			t.Fatal(s, v, e)
		}
	}
	for _, s := range []string{`"\u"`, `"\u123"`, `"\uZZZZ"`} {
		if v, e := GetString([]byte(s)); v != "" || e != MalformedValueError {
			t.Fatal(s, v, e)
		}
	}
}

// Verifies: SYS-REQ-109, SYS-REQ-040
// SYS-REQ-109:totality:nominal
// SYS-REQ-109:totality:negative
func TestIntegerMagnitudePartitions(t *testing.T) {
	for _, sign := range []string{"", "-"} {
		for _, d := range []string{"0", "1", "9223372036854775807", "9223372036854775808", "9223372036854775809", strings.Repeat("9", 4096)} {
			token := sign + d
			want, err := strconv.ParseInt(token, 10, 64)
			got, e := ParseInt([]byte(token))
			if err == nil && (got != want || e != nil) || err != nil && e != OverflowIntegerError {
				t.Fatalf("magnitude %q gave %d, %v", token, got, e)
			}
		}
	}
	for _, s := range []string{"", "-", "+", "-1.0", "1e3"} {
		if _, e := ParseInt([]byte(s)); e != MalformedValueError {
			t.Fatal(s, e)
		}
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-071
func TestFailedArrayCandidateHasNoOffset(t *testing.T) {
	for _, ws := range []string{"", " ", "  ", "\r\n\t"} {
		for _, bad := range []string{"\"a\nb\"]", `"unterminated`, `{"k":"unfinished`} {
			data := []byte("[1," + ws + bad)
			v, k, o, e := Get(data, "[1]")
			if v != nil || k != NotExist || o != -1 || e != KeyPathNotFoundError {
				t.Errorf("Get(%q) produced a location %q %v %d, %v", data, v, k, o, e)
			}
			if n, e := GetInt(data, "[0]"); n != 1 || e != nil {
				t.Fatalf("lost earlier scalar in %q: %d %v", data, n, e)
			}
		}
	}
}

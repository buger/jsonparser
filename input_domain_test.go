package jsonparser

import (
	"bytes"
	"strings"
	"testing"
)

// Verifies: STK-REQ-001, SYS-REQ-001
// STK-REQ-001:input_domain:nominal
// SYS-REQ-001:input_domain:nominal
func TestLookupByteDomain(t *testing.T) {
	for _, ws := range []string{"", " ", "\t", "\r", "\n", "\r\n", strings.Repeat(" ", 65537)} {
		v, typ, _, err := Get([]byte(ws + "42"))
		if err != nil || typ != Number || string(v) != "42" {
			t.Fatalf("root after %d whitespace bytes: %q %v", len(ws), v, err)
		}
	}
}

// Verifies: STK-REQ-001, SYS-REQ-001
// STK-REQ-001:input_domain:negative
// SYS-REQ-001:input_domain:negative
func TestLookupRecoveryIsLocal(t *testing.T) {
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
func TestStringBodyDomain(t *testing.T) {
	for _, tc := range []struct{ body, decoded string }{{"", ""}, {"\\n", "\n"}, {"\xff", "\xff"}, {"\ufeff\u2028", "\ufeff\u2028"}, {strings.Repeat("夏", 65537), strings.Repeat("夏", 65537)}} {
		doc := []byte("\"" + tc.body + "\"")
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
func TestStringControlWordBoundaries(t *testing.T) {
	for _, n := range []int{0, 7, 8, 15, 16} {
		for b := byte(0); b < 32; b++ {
			body := strings.Repeat("x", n) + string(b) + "abcdefgh"
			doc := []byte("\"" + body + "\"")
			if _, err := GetString(doc); err == nil {
				t.Errorf("decoded control %x at %d", b, n)
			}
			if _, err := GetUnsafeString(doc); err == nil {
				t.Errorf("read raw control %x at %d", b, n)
			}
			if _, err := ParseString([]byte(body)); err != MalformedValueError {
				t.Errorf("parsed control %x at %d: %v", b, n, err)
			}
		}
	}
}

// Verifies: STK-REQ-003, SYS-REQ-003
// STK-REQ-003:input_domain:nominal
// STK-REQ-003:nominal:nominal
// SYS-REQ-003:input_domain:nominal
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
func TestIntegerByteDomain(t *testing.T) {
	for _, token := range []string{"", "\ufeff1", "\u00a01", "\u20281", "\xff1"} {
		if _, e := GetInt([]byte(token)); e == nil {
			t.Errorf("GetInt accepted %q", token)
		}
		if _, e := ParseInt([]byte(token)); e != MalformedValueError {
			t.Errorf("ParseInt(%q) returned %v", token, e)
		}
	}
	if _, e := GetInt(bytes.Repeat([]byte("9"), 4096)); e != OverflowIntegerError {
		t.Fatal(e)
	}
}

// Verifies: STK-REQ-004, SYS-REQ-006, SYS-REQ-112
// STK-REQ-004:input_domain:nominal
// SYS-REQ-006:input_domain:nominal
func TestIteratorByteDomain(t *testing.T) {
	data := []byte("[\t" + strings.Repeat("1,\r\n", 8192) + "2\r]")
	calls := 0
	_, err := ArrayEach(data, func(v []byte, typ ValueType, _ int, e error) {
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
func TestIteratorInvalidPrefix(t *testing.T) {
	for _, prefix := range []string{"\ufeff", "\u00a0", "\xff"} {
		data := []byte(prefix + "[1]")
		if _, err := GetArrayLen(data); err == nil {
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
func TestSetPreservesLineBreaksAndNames(t *testing.T) {
	name := strings.Repeat("夏", 512)
	doc := []byte("{\r\n\t\"sibling\":42,\n\"target\":{}\n}")
	got, err := SetString(doc, "a\nb", "target", name)
	want := bytes.Replace(doc, []byte("{}"), []byte(`{"`+name+`":"a\nb"}`), 1)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("SetString changed a sibling, whitespace, name or string body: %q, %v", got, err)
	}
}

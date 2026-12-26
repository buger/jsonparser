package jsonparser

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"testing"
)

// Issue #317. The raw content of a string begins one byte before the
// historical callback offset. Each token below occurs only once in data.
// Verifies: SYS-REQ-006, SYS-REQ-113, SYS-REQ-114
func TestArrayCallbackByteOffsets(t *testing.T) {
	const array = `[12, "x", "", "a\"b\u0041", "雪🐱", true, null, {"a":1}, [3]]`
	elements := []struct {
		token string
		typ   ValueType
	}{
		{"12", Number}, {`"x"`, String}, {`""`, String}, {`"a\"b\u0041"`, String},
		{`"雪🐱"`, String}, {"true", Boolean}, {"null", Null}, {`{"a":1}`, Object}, {"[3]", Array},
	}
	for _, tc := range []struct {
		path, prefix, suffix string
		keys                 []string
	}{
		{"$", "", "", nil},
		{"$.groups[0].items", ` {"name":"é","groups":[{"items": `, `}]} `, []string{"groups", "[0]", "items"}},
	} {
		spaced := strings.ReplaceAll(array, ", ", ",\r\n\t ")
		data := []byte(tc.prefix + spaced + tc.suffix)
		closeAt := len(tc.prefix) + len(spaced) - 1
		compiled, err := CompilePath(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		wildcard := append(tc.keys, "[*]")
		t.Run(tc.path, func(t *testing.T) {
			calls := 0
			check := func(value []byte, typ ValueType, offset int, err error) {
				if err != nil || calls >= len(elements) {
					t.Fatalf("callback %d for %q: %v", calls, value, err)
				}
				want := elements[calls]
				calls++
				tokenAt := bytes.Index(data, []byte(want.token))
				wantOffset, raw, start := tokenAt, want.token, offset
				if want.typ == String {
					wantOffset += 2
					raw = raw[1 : len(raw)-1]
					start--
				}
				if typ != want.typ || offset != wantOffset || string(value) != raw {
					t.Fatalf("callback %d = (%q, %v, %d), want (%q, %v, %d)", calls-1, value, typ, offset, raw, want.typ, wantOffset)
				}
				if !bytes.Equal(data[start:start+len(value)], value) || cap(value) != len(value) {
					t.Fatalf("callback %d: raw value %q at %d, capacity %d", calls-1, value, start, cap(value))
				}
			}
			visit := func(value []byte, typ ValueType, offset int, err error) error {
				check(value, typ, offset, err)
				return nil
			}
			indexed := func(index int, value []byte, typ ValueType, offset int, err error) error {
				if index != calls {
					t.Fatalf("index %d, want %d", index, calls)
				}
				return visit(value, typ, offset, err)
			}

			checkResult := func(got int, err error, want int) {
				t.Helper()
				if err != nil || got != want || calls != len(elements) {
					t.Fatalf("returned %d, %v after %d callbacks, want %d, nil after %d", got, err, calls, want, len(elements))
				}
				calls = 0
			}
			end, err := ArrayEach(data, check, tc.keys...)
			checkResult(end, err, closeAt)
			EachArray(data, check, tc.keys...)
			if calls != len(elements) {
				t.Fatalf("EachArray called back %d times, want %d", calls, len(elements))
			}
			calls = 0
			end, err = DefaultConfig.ArrayEach(data, check, tc.keys...)
			checkResult(end, err, closeAt)
			end, err = Lenient.ArrayEach(data, check, tc.keys...)
			checkResult(end, err, closeAt)
			end, err = compiled.ArrayEach(data, check)
			checkResult(end, err, closeAt)

			count, err := ArrayEachErr(data, visit, tc.keys...)
			checkResult(count, err, len(elements))
			count, err = EachArrayErr(data, visit, tc.keys...)
			checkResult(count, err, len(elements))
			count, err = ArrayEachWildcard(data, indexed, tc.keys...)
			checkResult(count, err, len(elements))
			count, err = ArrayEachWildcard(data, indexed, wildcard...)
			checkResult(count, err, len(elements))
			count, err = EachArrayWildcard(data, indexed, wildcard...)
			checkResult(count, err, len(elements))
		})
	}
}

// An indexed lookup uses the callback offset to reconstruct the quoted
// token. Get then reports the end of that token, including the closing quote.
// Verifies: SYS-REQ-001, SYS-REQ-021, SYS-REQ-115, SYS-REQ-006
func TestArrayOffsetIndexedStringLookup(t *testing.T) {
	for _, tc := range []struct {
		config Config
		tokens []string
	}{
		{Config{}, []string{`""`, `"雪\"x"`, `"[]"`}},
		{Config{AllowUnknownEscapes: true}, []string{`"a\q"`, `"b\z"`}},
		{Config{AllowSingleQuotes: true}, []string{`''`, `'雪\'x'`, `'[]'`}},
	} {
		const prefix = `{"groups":[{"items":[ `
		data := []byte(prefix + strings.Join(tc.tokens, ", ") + ` ]}]}`)
		calls := 0
		closeAt, err := tc.config.ArrayEach(data, func(value []byte, typ ValueType, offset int, err error) {
			if calls >= len(tc.tokens) {
				t.Fatal("extra callback")
			}
			token := tc.tokens[calls]
			key := "[" + strconv.Itoa(calls) + "]"
			calls++
			start := bytes.Index(data, []byte(token))
			if err != nil || typ != String || offset != start+2 || string(value) != token[1:len(token)-1] || !bytes.Equal(data[offset-1:offset-1+len(value)], value) {
				t.Fatalf("%s: callback (%q, %v, %d, %v) for %s at %d", key, value, typ, offset, err, token, start)
			}
			got, kind, end, err := tc.config.Get(data, "groups", "[0]", "items", key)
			if err != nil || kind != String || !bytes.Equal(got, value) || end != start+len(token) || string(data[offset-2:end]) != token {
				t.Fatalf("%s: Get returned (%q, %v, %d, %v) for %s at %d", key, got, kind, end, err, token, start)
			}
		}, "groups", "[0]", "items")
		if err != nil || calls != len(tc.tokens) || closeAt != len(data)-4 {
			t.Fatalf("array end %d, %v after %d calls for %s", closeAt, err, calls, data)
		}
	}
}

// Verifies: SYS-REQ-052, SYS-REQ-115
func TestArrayOffsetMalformedString(t *testing.T) {
	const prefix = "{\"a\":[ \r\n\t"
	for _, tc := range []struct {
		token string
		want  error
	}{
		{`"unfinished`, MalformedStringError},
		{"\"a\nb\"]}", UnescapedControlCharacterError},
		{`'unfinished`, MalformedStringError},
		{"'a\nb']}", UnescapedControlCharacterError},
	} {
		data := []byte(prefix + tc.token)
		calls := 0
		check := func(value []byte, typ ValueType, offset int, err error) {
			calls++
			if value != nil || typ != String || offset != len(prefix) || err != tc.want {
				t.Fatalf("%q: got (%q, %v, %d, %v)", data, value, typ, offset, err)
			}
		}
		if tc.token[0] == '\'' {
			if _, err := Lenient.ArrayEach(data, check, "a"); err != tc.want || calls != 1 {
				t.Fatalf("Lenient.ArrayEach(%q): %v after %d calls", data, err, calls)
			}
			continue
		}
		if _, err := ArrayEach(data, check, "a"); err != tc.want || calls != 1 {
			t.Fatalf("ArrayEach(%q): %v after %d calls", data, err, calls)
		}
		calls = 0
		n, err := ArrayEachErr(data, func(v []byte, typ ValueType, offset int, err error) error {
			check(v, typ, offset, err)
			return nil
		}, "a")
		if err != tc.want || n != 1 || calls != 1 {
			t.Fatalf("ArrayEachErr(%q): %d, %v after %d calls", data, n, err, calls)
		}
	}
}

// Verifies: SYS-REQ-052, SYS-REQ-113, SYS-REQ-114
func TestArrayErrorOffsetAfterSuccess(t *testing.T) {
	path, err := CompilePath("$.a")
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "{\"a\":[1,\r\n\t"
	for _, tc := range []struct {
		token string
		kind  ValueType
		want  error
	}{
		{`"unfinished`, String, MalformedStringError},
		{"\"one\ntwo\"]}", String, UnescapedControlCharacterError},
		{`tru]}`, Unknown, UnknownValueTypeError},
	} {
		data := []byte(prefix + tc.token)
		calls := 0
		check := func(v []byte, k ValueType, off int, e error) {
			calls++
			if calls == 1 && string(v) == "1" && k == Number && off == 6 && e == nil {
				return
			}
			if calls != 2 || v != nil || k != tc.kind || e != tc.want || off != len(prefix) {
				t.Fatalf("%q callback %d: %q, %v, %d, %v", data, calls, v, k, off, e)
			}
		}
		// On this second element the return value is the cursor after the
		// comma. Only the callback skips whitespace to the malformed token.
		cursor := strings.IndexByte(prefix, ',') + 1
		if end, e := ArrayEach(data, check, "a"); end != cursor || e != tc.want || calls != 2 {
			t.Fatalf("direct %q: offset %d, error %v, calls %d", data, end, e, calls)
		}
		calls = 0
		if end, e := Lenient.ArrayEach(data, check, "a"); end != cursor || e != tc.want || calls != 2 {
			t.Fatalf("lenient %q: offset %d, error %v, calls %d", data, end, e, calls)
		}
		// The visitor sees the parser error before deciding whether to stop.
		for _, stop := range []struct{ visitor, want error }{
			{nil, tc.want}, {io.EOF, nil}, {io.ErrClosedPipe, io.ErrClosedPipe},
		} {
			calls = 0
			n, e := ArrayEachErr(data, func(v []byte, k ValueType, off int, e error) error {
				check(v, k, off, e)
				if e != nil {
					return stop.visitor
				}
				return nil
			}, "a")
			if e != stop.want || calls != 2 || n != 2 {
				t.Fatalf("stoppable %q, visitor %v: %v, %d, %d", data, stop.visitor, e, n, calls)
			}
		}
		calls = 0
		if end, e := path.ArrayEach(data, check); end != cursor || e != tc.want || calls != 2 {
			t.Fatalf("compiled %q: offset %d, error %v, calls %d", data, end, e, calls)
		}
		calls = 0
		n, e := ArrayEachWildcard(data, func(index int, v []byte, k ValueType, off int, e error) error {
			if index != calls {
				t.Fatal(index, calls)
			}
			check(v, k, off, e)
			return nil
		}, "a", "[*]")
		if e != tc.want || n != 2 || calls != 2 {
			t.Fatalf("wildcard %q: %v, %d, %d", data, e, n, calls)
		}
	}
}

// Verifies: SYS-REQ-006
func TestArrayEmptyClosingOffset(t *testing.T) {
	data := []byte(" [\r\n\t ] ")
	end, err := ArrayEach(data, func([]byte, ValueType, int, error) { t.Fatal("unexpected empty-array callback") })
	if err != nil || end != bytes.IndexByte(data, ']') {
		t.Fatal(end, err)
	}
}

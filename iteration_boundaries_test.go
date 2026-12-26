package jsonparser

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-008
func TestEachKeyErrWideAndDeep(t *testing.T) {
	// Both the request flags and the path stack exceed their inline buffers.
	const depth = 129
	path := make([]string, depth)
	paths := make([][]string, depth)
	for i := range path {
		path[i] = "a"
		paths[i] = []string{fmt.Sprint(i)}
	}
	paths[depth-1] = path
	doc := strings.Repeat(`{"a":`, depth) + "1" + strings.Repeat("}", depth)
	calls := 0
	err := EachKeyErr([]byte(doc), func(i int, v []byte, typ ValueType, err error) error {
		calls++
		if err != nil || i != depth-1 || typ != Number || string(v) != "1" {
			t.Errorf("callback %d = (%q, %v, %v)", i, v, typ, err)
		}
		return nil
	}, paths...)
	if err != nil || calls != 1 {
		t.Fatalf("got %d callbacks and %v, want one callback and no error", calls, err)
	}
}

// Verifies: SYS-REQ-008
func TestEachKeyErrSelectsUnderMatchingParent(t *testing.T) {
	for _, tc := range []struct {
		doc   string
		paths [][]string
	}{
		{`{"a":{"item":0},"b":{"item":2},"extra":{"nested":{"item":5}}}`, [][]string{{"b", "item"}, {"missing"}}},
		{`{"a":[0],"\u0062":[2],"b":[4]}`, [][]string{{"b", "[0]"}, {"b", ""}, {"b", "item"}, {"b", "[18446744073709551616]"}}},
		{`{"a":[0],"\u0062":{"\u0069tem":2}}`, [][]string{{"b", "item"}}},
	} {
		calls := 0
		err := EachKeyErr([]byte(tc.doc), func(i int, v []byte, typ ValueType, err error) error {
			calls++
			if err != nil || i != 0 || typ != Number || string(v) != "2" {
				t.Errorf("%s callback %d = (%q, %v, %v)", tc.doc, i, v, typ, err)
			}
			return nil
		}, tc.paths...)
		if err != nil || calls != 1 {
			t.Errorf("%s got %d callbacks and %v", tc.doc, calls, err)
		}
	}
}

// Verifies: SYS-REQ-008
func TestEachKeySkipsIncompletePath(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
	}{
		{`{"x" `, []string{"x"}},
		{`{"other":`, []string{"x"}},
		{`{"\q":0,"x":1}`, []string{"x"}},
		{`{"a":[1`, []string{"x"}},
		{`[bad]`, []string{"[0]", "x"}},
	} {
		unexpected := func(i int, v []byte, typ ValueType, err error) {
			t.Errorf("%s unexpected callback %d = (%q, %v, %v)", tc.doc, i, v, typ, err)
		}
		if pos := EachKey([]byte(tc.doc), unexpected, tc.path); pos != -1 {
			t.Errorf("%s reported a match at %d", tc.doc, pos)
		}
		err := EachKeyErr([]byte(tc.doc), func(i int, v []byte, typ ValueType, err error) error {
			unexpected(i, v, typ, err)
			return nil
		}, tc.path)
		if err != nil {
			t.Errorf("%s callback error = %v", tc.doc, err)
		}
	}
}

// Verifies: SYS-REQ-008
func TestEachKeyErrMalformedRootStops(t *testing.T) {
	stop := errors.New("stop")
	for _, doc := range []string{`"x":1`, `}[0]`} {
		for _, response := range []error{nil, fmt.Errorf("done: %w", io.EOF), stop} {
			calls := 0
			err := EachKeyErr([]byte(doc), func(i int, v []byte, typ ValueType, err error) error {
				calls++
				if i != -1 || v != nil || typ != Unknown || err != MalformedJsonError {
					t.Errorf("%s callback %d = (%q, %v, %v)", doc, i, v, typ, err)
				}
				return response
			}, []string{"x"})
			want := response
			if errors.Is(want, io.EOF) {
				want = nil
			}
			if calls != 1 || err != want {
				t.Errorf("%s with %v got %d callbacks, %v, want one and %v", doc, response, calls, err, want)
			}
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-055
func TestArrayEachErrBeforeAndAfterValue(t *testing.T) {
	for _, tc := range []struct {
		doc   string
		path  []string
		want  error
		calls int
	}{
		{"", nil, MalformedObjectError, 0},
		{" \t", nil, MalformedJsonError, 0},
		{`{}`, []string{"x"}, KeyPathNotFoundError, 0},
		{`{"x": `, []string{"x"}, MalformedJsonError, 0},
		{`{"x":null}`, []string{"x"}, MalformedArrayError, 0},
		{`[ `, nil, MalformedJsonError, 0},
		{`[1 `, nil, MalformedArrayError, 1},
		{`[1 2]`, nil, MalformedArrayError, 1},
	} {
		calls := 0
		count, err := ArrayEachErr([]byte(tc.doc), func(v []byte, typ ValueType, offset int, err error) error {
			calls++
			if string(v) != "1" || typ != Number || offset != 1 || err != nil {
				t.Errorf("%q callback = (%q, %v, %d, %v)", tc.doc, v, typ, offset, err)
			}
			return nil
		}, tc.path...)
		if calls != tc.calls || count != tc.calls || err != tc.want {
			t.Errorf("%q got %d callbacks, count %d, %v, want %d and %v", tc.doc, calls, count, err, tc.calls, tc.want)
		}
	}
}

// Verifies: SYS-REQ-113
func TestWildcardStopsAfterReportingParseError(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
	}{
		{`[1,bad,3]`, []string{"[*]"}},
		{`[{"x":1},{"x":bad},{"x":3}]`, []string{"[*]", "x"}},
	} {
		calls := 0
		err := EachKeyWildcard([]byte(tc.doc), func(i int, v []byte, typ ValueType, err error) {
			if i != calls {
				t.Errorf("%q index = %d, want %d", tc.doc, i, calls)
			}
			calls++
			if i == 0 {
				if string(v) != "1" || typ != Number || err != nil {
					t.Errorf("%q first value = (%q, %v, %v)", tc.doc, v, typ, err)
				}
			} else if v != nil || typ != Unknown || err != UnknownValueTypeError {
				t.Errorf("%q error callback = (%q, %v, %v)", tc.doc, v, typ, err)
			}
		}, tc.path...)
		if calls != 2 || err != UnknownValueTypeError {
			t.Errorf("%q got %d callbacks and %v", tc.doc, calls, err)
		}
	}
}

// Verifies: SYS-REQ-113
func TestArrayEachWildcardImplicitSelection(t *testing.T) {
	for _, tc := range []struct {
		doc    string
		path   []string
		offset int
	}{
		{`[7]`, nil, 1},
		{`{"a":[7]}`, []string{"a"}, 6},
		{`{"a":[7]}`, []string{"a", "[*]"}, 6},
	} {
		calls := 0
		count, err := ArrayEachWildcard([]byte(tc.doc), func(i int, v []byte, typ ValueType, off int, err error) error {
			calls++
			if i != 0 || string(v) != "7" || typ != Number || off != tc.offset || err != nil {
				t.Errorf("%q callback %d = (%q, %v, %d, %v)", tc.doc, i, v, typ, off, err)
			}
			return nil
		}, tc.path...)
		if calls != 1 || count != 1 || err != nil {
			t.Errorf("%q got %d callbacks, count %d, %v", tc.doc, calls, count, err)
		}
	}
}

// Verifies: SYS-REQ-031
func TestObjectEachErrorByMemberProgress(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  error
		calls int
	}{
		{"{", MalformedJsonError, 0},
		{"{ \n\t", MalformedJsonError, 0},
		{`{"x":1`, MalformedObjectError, 1},
		{`{"x":1  `, MalformedObjectError, 1},
		{`{"x":1,}`, MalformedObjectError, 1},
		{`{"x":1}`, nil, 1},
	} {
		calls := 0
		err := ObjectEach([]byte(tc.input), func(key, value []byte, kind ValueType, offset int) error {
			calls++
			if string(key) != "x" || string(value) != "1" || kind != Number {
				t.Errorf("%q unexpected member %q %q (%v)", tc.input, key, value, kind)
			}
			return nil
		})
		if err != tc.want || calls != tc.calls {
			t.Errorf("%q: got %d callbacks and %v, want %d and %v", tc.input, calls, err, tc.calls, tc.want)
		}
	}
}

package apitest

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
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
	err := jp.EachKeyErr([]byte(doc), func(i int, v []byte, typ jp.ValueType, err error) error {
		calls++
		if err != nil || i != depth-1 || typ != jp.Number || string(v) != "1" {
			t.Errorf("callback %d = (%q, %v, %v)", i, v, typ, err)
		}
		return nil
	}, paths...)
	if err != nil || calls != 1 {
		t.Fatalf("got %d callbacks and %v, want one callback and no error", calls, err)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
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
		err := jp.EachKeyErr([]byte(tc.doc), func(i int, v []byte, typ jp.ValueType, err error) error {
			calls++
			if err != nil || i != 0 || typ != jp.Number || string(v) != "2" {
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
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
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
		unexpected := func(i int, v []byte, typ jp.ValueType, err error) {
			t.Errorf("%s unexpected callback %d = (%q, %v, %v)", tc.doc, i, v, typ, err)
		}
		if pos := jp.EachKey([]byte(tc.doc), unexpected, tc.path); pos != -1 {
			t.Errorf("%s reported a match at %d", tc.doc, pos)
		}
		err := jp.EachKeyErr([]byte(tc.doc), func(i int, v []byte, typ jp.ValueType, err error) error {
			unexpected(i, v, typ, err)
			return nil
		}, tc.path)
		if err != nil {
			t.Errorf("%s callback error = %v", tc.doc, err)
		}
	}
	// Completing the key allows a value callback while the absent path stays silent.
	calls := 0
	jp.EachKey([]byte(`{"x":3}`), func(i int, v []byte, k jp.ValueType, e error) {
		calls++
		if i != 0 || string(v) != "3" || k != jp.Number || e != nil {
			t.Errorf("completed path: %d, %s, %v, %v", i, v, k, e)
		}
	}, []string{"x"}, []string{"missing"})
	if calls != 1 {
		t.Fatalf("completed path: %d calls", calls)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestEachKeyErrMalformedRootStops(t *testing.T) {
	stop := errors.New("stop")
	for _, doc := range []string{`"x":1`, `}[0]`} {
		for _, response := range []error{nil, fmt.Errorf("done: %w", io.EOF), stop} {
			calls := 0
			err := jp.EachKeyErr([]byte(doc), func(i int, v []byte, typ jp.ValueType, err error) error {
				calls++
				if i != -1 || v != nil || typ != jp.Unknown || err != jp.MalformedJsonError {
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
	// A malformed token at a located key also stops on the callback error.
	calls := 0
	err := jp.EachKeyErr([]byte(`{"x":bad,"y":1}`), func(i int, v []byte, k jp.ValueType, e error) error {
		calls++
		if v != nil || e != jp.UnknownValueTypeError {
			t.Errorf("invalid member: %d, %v, %q, %v", i, k, v, e)
		}
		return stop
	}, []string{"x"}, []string{"y"})
	if calls != 1 || err != stop {
		t.Fatalf("malformed member: %d calls, %v", calls, err)
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-055
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
func TestArrayEachErrBeforeAndAfterValue(t *testing.T) {
	for _, tc := range []struct {
		doc   string
		path  []string
		want  error
		calls int
	}{
		{"", nil, jp.MalformedObjectError, 0},
		{" \t", nil, jp.MalformedJsonError, 0},
		{`{}`, []string{"x"}, jp.KeyPathNotFoundError, 0},
		{`{"x": `, []string{"x"}, jp.MalformedJsonError, 0},
		{`{"x":null}`, []string{"x"}, jp.MalformedArrayError, 0},
		{`[ `, nil, jp.MalformedJsonError, 0},
		{`[1 `, nil, jp.MalformedArrayError, 1},
		{`[1 2]`, nil, jp.MalformedArrayError, 1},
		{`[1]`, nil, nil, 1},
	} {
		calls := 0
		count, err := jp.ArrayEachErr([]byte(tc.doc), func(v []byte, typ jp.ValueType, offset int, err error) error {
			calls++
			if string(v) != "1" || typ != jp.Number || offset != 1 || err != nil {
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
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestWildcardStopsAfterReportingParseError(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
	}{
		{`[1,bad,3]`, []string{"[*]"}},
		{`[{"x":1},{"x":bad},{"x":3}]`, []string{"[*]", "x"}},
	} {
		calls := 0
		err := jp.EachKeyWildcard([]byte(tc.doc), func(i int, v []byte, typ jp.ValueType, err error) {
			if i != calls {
				t.Errorf("%q index = %d, want %d", tc.doc, i, calls)
			}
			calls++
			if i == 0 {
				if string(v) != "1" || typ != jp.Number || err != nil {
					t.Errorf("%q first value = (%q, %v, %v)", tc.doc, v, typ, err)
				}
			} else if v != nil || typ != jp.Unknown || err != jp.UnknownValueTypeError {
				t.Errorf("%q error callback = (%q, %v, %v)", tc.doc, v, typ, err)
			}
		}, tc.path...)
		if calls != 2 || err != jp.UnknownValueTypeError {
			t.Errorf("%q got %d callbacks and %v", tc.doc, calls, err)
		}
	}
	// A bad target fails before the first element is delivered.
	if e := jp.EachKeyWildcard([]byte(`{"x":1}`), func(int, []byte, jp.ValueType, error) { t.Fatal("non-array produced an element") }, "x", "[*]"); e != jp.MalformedArrayError {
		t.Fatalf("non-array error: %v", e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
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
		count, err := jp.ArrayEachWildcard([]byte(tc.doc), func(i int, v []byte, typ jp.ValueType, off int, err error) error {
			calls++
			if i != 0 || string(v) != "7" || typ != jp.Number || off != tc.offset || err != nil {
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
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestObjectEachErrorByMemberProgress(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  error
		calls int
	}{
		{"{", jp.MalformedJsonError, 0},
		{"{ \n\t", jp.MalformedJsonError, 0},
		{`{"x":1`, jp.MalformedObjectError, 1},
		{`{"x":1  `, jp.MalformedObjectError, 1},
		{`{"x":1,}`, jp.MalformedObjectError, 1},
		{`{"x":1}`, nil, 1},
	} {
		calls := 0
		err := jp.ObjectEach([]byte(tc.input), func(key, value []byte, kind jp.ValueType, offset int) error {
			calls++
			if string(key) != "x" || string(value) != "1" || kind != jp.Number {
				t.Errorf("%q unexpected member %q %q (%v)", tc.input, key, value, kind)
			}
			return nil
		})
		if err != tc.want || calls != tc.calls {
			t.Errorf("%q: got %d callbacks and %v, want %d and %v", tc.input, calls, err, tc.calls, tc.want)
		}
	}
}

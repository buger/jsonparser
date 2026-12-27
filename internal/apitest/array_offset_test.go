package apitest

import (
	"bytes"
	"io"
	"strconv"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Issue #317. The raw content of a string begins one byte before the
// historical callback offset. Each token below occurs only once in data.
// Verifies: SYS-REQ-006, SYS-REQ-113, SYS-REQ-114
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestArrayCallbackByteOffsets(t *testing.T) {
	const array = `[12, "x", "", "a\"b\u0041", "雪🐱", true, null, {"a":1}, [3]]`
	elements := []struct {
		token string
		typ   jp.ValueType
	}{
		{"12", jp.Number}, {`"x"`, jp.String}, {`""`, jp.String}, {`"a\"b\u0041"`, jp.String},
		{`"雪🐱"`, jp.String}, {"true", jp.Boolean}, {"null", jp.Null}, {`{"a":1}`, jp.Object}, {"[3]", jp.Array},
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
		compiled, err := jp.CompilePath(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		parts := compiled.Parts()
		if len(parts) != len(tc.keys) {
			t.Fatalf("%s compiled to %q, want %q", tc.path, parts, tc.keys)
		}
		for i, key := range tc.keys {
			if parts[i] != key {
				t.Fatalf("%s part %d = %q, want %q", tc.path, i, parts[i], key)
			}
		}
		wildcard := append(tc.keys, "[*]")
		t.Run(tc.path, func(t *testing.T) {
			calls := 0
			check := func(value []byte, typ jp.ValueType, offset int, err error) {
				if err != nil || calls >= len(elements) {
					t.Fatalf("callback %d for %q: %v", calls, value, err)
				}
				want := elements[calls]
				calls++
				tokenAt := bytes.Index(data, []byte(want.token))
				wantOffset, raw, start := tokenAt, want.token, offset
				if want.typ == jp.String {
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
			visit := func(value []byte, typ jp.ValueType, offset int, err error) error {
				check(value, typ, offset, err)
				return nil
			}
			indexed := func(index int, value []byte, typ jp.ValueType, offset int, err error) error {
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
			end, err := jp.ArrayEach(data, check, tc.keys...)
			checkResult(end, err, closeAt)
			jp.EachArray(data, check, tc.keys...)
			if calls != len(elements) {
				t.Fatalf("EachArray called back %d times, want %d", calls, len(elements))
			}
			calls = 0
			end, err = jp.DefaultConfig.ArrayEach(data, check, tc.keys...)
			checkResult(end, err, closeAt)
			end, err = jp.Lenient.ArrayEach(data, check, tc.keys...)
			checkResult(end, err, closeAt)
			end, err = compiled.ArrayEach(data, check)
			checkResult(end, err, closeAt)

			count, err := jp.ArrayEachErr(data, visit, tc.keys...)
			checkResult(count, err, len(elements))
			count, err = jp.EachArrayErr(data, visit, tc.keys...)
			checkResult(count, err, len(elements))
			count, err = jp.ArrayEachWildcard(data, indexed, tc.keys...)
			checkResult(count, err, len(elements))
			count, err = jp.ArrayEachWildcard(data, indexed, wildcard...)
			checkResult(count, err, len(elements))
			count, err = jp.EachArrayWildcard(data, indexed, wildcard...)
			checkResult(count, err, len(elements))
		})
	}
}

// An indexed lookup uses the callback offset to reconstruct the quoted
// token. Get then reports the end of that token, including the closing quote.
// The first case exercises well-formed JSON. The others require opt-in decoding.
// Verifies: SYS-REQ-001, SYS-REQ-021, SYS-REQ-115, SYS-REQ-006
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-021: array_index_is_in_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_value_from_in_bounds_array_index=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestArrayOffsetIndexedStringLookup(t *testing.T) {
	for _, tc := range []struct {
		config  jp.Config
		tokens  []string
		decoded []string
	}{
		{jp.Config{}, []string{`""`, `"雪\"x"`, `"[]"`}, []string{"", `雪"x`, "[]"}},
		{jp.Config{AllowUnknownEscapes: true}, []string{`"a\q"`, `"b\z"`}, []string{"aq", "bz"}},
		{jp.Config{AllowSingleQuotes: true}, []string{`''`, `'雪\'x'`, `'[]'`}, []string{"", "雪'x", "[]"}},
	} {
		const prefix = `{"groups":[{"items":[ `
		data := []byte(prefix + strings.Join(tc.tokens, ", ") + ` ]}]}`)
		calls := 0
		closeAt, err := tc.config.ArrayEach(data, func(value []byte, typ jp.ValueType, offset int, err error) {
			if calls >= len(tc.tokens) {
				t.Fatal("extra callback")
			}
			token := tc.tokens[calls]
			key := "[" + strconv.Itoa(calls) + "]"
			start := bytes.Index(data, []byte(token))
			if err != nil || typ != jp.String || offset != start+2 || cap(value) != len(value) || string(value) != token[1:len(token)-1] || !bytes.Equal(data[offset-1:offset-1+len(value)], value) {
				t.Fatalf("%s: callback (%q, %v, %d, %v) for %s at %d", key, value, typ, offset, err, token, start)
			}
			keys := []string{"groups", "[0]", "items", key}
			got, kind, end, err := tc.config.Get(data, keys...)
			if err != nil || kind != jp.String || cap(got) != len(got) || !bytes.Equal(got, value) || end != start+len(token) || string(data[offset-2:end]) != token {
				t.Fatalf("%s: Get returned (%q, %v, %d, %v) for %s at %d", key, got, kind, end, err, token, start)
			}
			if decoded, e := tc.config.GetString(data, keys...); e != nil || decoded != tc.decoded[calls] {
				t.Fatalf("%s: GetString returned (%q, %v), want %q", key, decoded, e, tc.decoded[calls])
			}
			if tc.config.AllowSingleQuotes || tc.config.AllowUnknownEscapes {
				if _, e := jp.GetString(data[offset-2 : end]); e == nil {
					t.Fatalf("%s: strict decoding accepted %s", key, token)
				}
			} else if raw, typ, next, e := jp.Get(data, keys...); e != nil || typ != jp.String || next != end || cap(raw) != len(raw) || !bytes.Equal(raw, value) {
				t.Fatalf("%s: package Get returned (%q, %v, %d, %v)", key, raw, typ, next, e)
			}
			calls++
		}, "groups", "[0]", "items")
		if err != nil || calls != len(tc.tokens) || closeAt != len(data)-4 {
			t.Fatalf("array end %d, %v after %d calls for %s", closeAt, err, calls, data)
		}
	}
}

// Verifies: SYS-REQ-052, SYS-REQ-115
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
func TestArrayOffsetMalformedString(t *testing.T) {
	const prefix = "{\"a\":[ \r\n\t"
	for _, tc := range []struct {
		token string
		want  error
	}{
		{`"unfinished`, jp.MalformedStringError},
		{"\"a\nb\"]}", jp.UnescapedControlCharacterError},
		{"\"a\nb\",9]}", jp.UnescapedControlCharacterError},
		{`'unfinished`, jp.MalformedStringError},
		{"'a\nb']}", jp.UnescapedControlCharacterError},
		{"'a\nb',9]}", jp.UnescapedControlCharacterError},
	} {
		data := []byte(prefix + tc.token)
		calls := 0
		check := func(value []byte, typ jp.ValueType, offset int, err error) {
			calls++
			if value != nil || typ != jp.String || offset != len(prefix) || err != tc.want {
				t.Fatalf("%q: got (%q, %v, %d, %v)", data, value, typ, offset, err)
			}
			if decoded, e := jp.Lenient.GetString(data[offset:]); decoded != "" || e != tc.want {
				t.Fatalf("lenient decoding at %d returned (%q, %v), want %v", offset, decoded, e, tc.want)
			}
		}
		if tc.token[0] == '\'' {
			if _, err := jp.Lenient.ArrayEach(data, check, "a"); err != tc.want || calls != 1 {
				t.Fatalf("Lenient.ArrayEach(%q): %v after %d calls", data, err, calls)
			}
			continue
		}
		if _, err := jp.ArrayEach(data, check, "a"); err != tc.want || calls != 1 {
			t.Fatalf("ArrayEach(%q): %v after %d calls", data, err, calls)
		}
		calls = 0
		n, err := jp.ArrayEachErr(data, func(v []byte, typ jp.ValueType, offset int, err error) error {
			check(v, typ, offset, err)
			return nil
		}, "a")
		if err != tc.want || n != 1 || calls != 1 {
			t.Fatalf("ArrayEachErr(%q): %d, %v after %d calls", data, n, err, calls)
		}
	}
}

// Verifies: SYS-REQ-052, SYS-REQ-113, SYS-REQ-114
// MCDC SYS-REQ-052: array_element_error_returned=T, array_element_lookup_failed=T, array_iteration_stopped_at_error=T => TRUE
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestArrayErrorOffsetAfterSuccess(t *testing.T) {
	path, err := jp.CompilePath("$.a")
	if err != nil {
		t.Fatal(err)
	}
	if parts := path.Parts(); len(parts) != 1 || parts[0] != "a" {
		t.Fatalf("compiled $.a to %q", parts)
	}
	// A non-array wildcard target fails before any callback. An element
	// error in an actual array below must instead reach the visitor.
	n, err := jp.ArrayEachWildcard([]byte(`{"a":"[1,tru]"}`), func(int, []byte, jp.ValueType, int, error) error {
		t.Fatal("unexpected callback for a string target")
		return nil
	}, "a", "[*]")
	if n != 0 || err != jp.MalformedArrayError {
		t.Fatalf("non-array wildcard target returned (%d, %v)", n, err)
	}
	const prefix = "{\"a\":[1,\r\n\t"
	for _, tc := range []struct {
		token string
		kind  jp.ValueType
		want  error
	}{
		{`"unfinished`, jp.String, jp.MalformedStringError},
		{"\"one\ntwo\"]}", jp.String, jp.UnescapedControlCharacterError},
		{`tru]}`, jp.Unknown, jp.UnknownValueTypeError},
		{`tru,3]}`, jp.Unknown, jp.UnknownValueTypeError},
	} {
		data := []byte(prefix + tc.token)
		calls := 0
		check := func(v []byte, k jp.ValueType, off int, e error) {
			calls++
			if calls == 1 && string(v) == "1" && k == jp.Number && off == 6 && e == nil {
				return
			}
			if calls != 2 || v != nil || k != tc.kind || e != tc.want || off != len(prefix) {
				t.Fatalf("%q callback %d: %q, %v, %d, %v", data, calls, v, k, off, e)
			}
		}
		// On this second element the return value is the cursor after the
		// comma. Only the callback skips whitespace to the malformed token.
		cursor := strings.IndexByte(prefix, ',') + 1
		if end, e := jp.ArrayEach(data, check, "a"); end != cursor || e != tc.want || calls != 2 {
			t.Fatalf("direct %q: offset %d, error %v, calls %d", data, end, e, calls)
		}
		calls = 0
		if end, e := jp.Lenient.ArrayEach(data, check, "a"); end != cursor || e != tc.want || calls != 2 {
			t.Fatalf("lenient %q: offset %d, error %v, calls %d", data, end, e, calls)
		}
		// The visitor sees the parser error before deciding whether to stop.
		for _, stop := range []struct{ visitor, want error }{
			{nil, tc.want}, {io.EOF, nil}, {io.ErrClosedPipe, io.ErrClosedPipe},
		} {
			calls = 0
			n, e := jp.ArrayEachErr(data, func(v []byte, k jp.ValueType, off int, e error) error {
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
		n, e := jp.ArrayEachWildcard(data, func(index int, v []byte, k jp.ValueType, off int, e error) error {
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
// MCDC SYS-REQ-006: addressed_array_is_empty=T, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=F, array_callback_receives_elements_in_order=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE [no-action: an empty array has no elements to visit]
func TestArrayEmptyClosingOffset(t *testing.T) {
	data := []byte(" [\r\n\t ] ")
	end, err := jp.ArrayEach(data, func([]byte, jp.ValueType, int, error) { t.Fatal("unexpected empty-array callback") })
	if err != nil || end != bytes.IndexByte(data, ']') {
		t.Fatal(end, err)
	}
}

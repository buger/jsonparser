package jsonparser

import (
	"io"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-006, SYS-REQ-112 [property]
// reqproof:proptest parser.integerRun, parser.integerPrefix
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestIntegerArraySpans(t *testing.T) {
	// Vary both the address of the first digit and the position of the
	// first decimal point. An incomplete integer may extend past a block.
	for i := 0; i < 64; i++ {
		left := strings.Repeat(" ", i) + `{"a":[`
		body := strings.Repeat("0,11,222,3456,", 12) + strings.Repeat("9", i+1) +
			".75,-1,0e3,\t42, " + strings.Repeat("100,0,", 24) + "17"
		doc := []byte(left + body + "]}")
		parts := strings.Split(body, ",")
		n, err := GetArrayLen(doc, "a")
		if err != nil || n != len(parts) {
			t.Fatalf("shift %d: length %d, %v, want %d", i, n, err, len(parts))
		}
		seen, next := 0, len(left)
		check := func(v []byte, typ ValueType, off int, err error) {
			if seen >= len(parts) {
				t.Fatalf("shift %d: excess callback %d", i, seen)
			}
			part := parts[seen]
			want := strings.TrimSpace(part)
			start := next + len(part) - len(want)
			if err != nil || typ != Number || string(v) != want || cap(v) != len(v) || off != start || &v[0] != &doc[start] {
				t.Fatalf("shift %d, element %d: %q (%v) at %d cap %d, %v, want %q at %d", i, seen, v, typ, off, cap(v), err, want, start)
			}
			next += len(part) + 1
			seen++
		}
		if end, err := ArrayEach(doc, check, "a"); err != nil || seen != n || end != len(doc)-2 {
			t.Fatalf("shift %d: %d callbacks, end %d, %v", i, seen, end, err)
		}
		seen, next = 0, len(left)
		count, err := ArrayEachErr(doc, func(v []byte, typ ValueType, off int, e error) error {
			check(v, typ, off, e)
			return nil
		}, "a")
		if err != nil || count != n || seen != n {
			t.Fatalf("shift %d: %d callbacks, count %d, %v", i, seen, count, err)
		}
	}
}

// Verifies: SYS-REQ-053, SYS-REQ-055, SYS-REQ-083, SYS-REQ-112 [boundary]
// MCDC SYS-REQ-053: array_is_truncated_mid_element=T, returns_error_for_truncated_array_element=T => TRUE
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
// MCDC SYS-REQ-083: arrayeach_input_is_truncated_at_value_boundary=T, returns_error_for_arrayeach_truncated_value=T => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
func TestIntegerArrayMalformedSuffix(t *testing.T) {
	// The invalid token starts before, at or after the end of a block.
	// Keep a long tail after some errors so they fall inside a full load.
	tail := strings.Repeat(",7", 40) + "]"
	for _, width := range []int{31, 32, 33, 62, 63, 64, 65, 126, 127, 128, 129} {
		prefix := "[" + strings.Repeat("1", 1+width%2) + "," + strings.Repeat("1,", width/2-1)
		for _, tc := range []struct {
			suffix         string
			extra, advance int
			err            error
		}{
			{"", 0, 0, MalformedJsonError},
			{"1", 1, 1, MalformedArrayError},
			{"1e+", 0, 0, MalformedArrayError},
			{"]", 0, 0, UnknownValueTypeError},
			{tail, 0, 0, UnknownValueTypeError},
			{"01" + tail, 0, 0, MalformedArrayError},
			{"1x" + tail, 0, 0, MalformedArrayError},
			{"1 2" + tail, 1, 2, MalformedArrayError},
		} {
			doc := []byte(prefix + tc.suffix)
			want := width/2 + tc.extra
			calls := 0
			end, err := ArrayEach(doc, func([]byte, ValueType, int, error) { calls++ })
			if err != tc.err || end != len(prefix)+tc.advance || calls != want {
				t.Fatalf("%q: end %d, calls %d, %v, want %d, %d, %v", doc, end, calls, err, len(prefix)+tc.advance, want, tc.err)
			}
			count, err := ArrayEachErr(doc, func([]byte, ValueType, int, error) error { return nil })
			if err != tc.err || count != want {
				t.Fatalf("%q: count %d, %v, want %d, %v", doc, count, err, want, tc.err)
			}
			if n, err := GetArrayLen(doc); n != 0 || err != MalformedArrayError {
				t.Fatalf("%q: length %d, %v", doc, n, err)
			}
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-026 [boundary]
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=T, array_visitor_requests_stop=T => TRUE
// MCDC SYS-REQ-026: addressed_token_can_be_isolated=T, malformed_input_outside_addressed_token=T, returns_best_effort_lookup_result=T => TRUE
func TestIntegerArrayStopAndLookup(t *testing.T) {
	prefix := "[" + strings.Repeat("3,", 32) + "42," + strings.Repeat("5,", 64)
	for _, last := range []string{"6]", "01]"} {
		doc := []byte(prefix + last)
		if v, typ, end, err := Get(doc, "[32]"); string(v) != "42" || typ != Number || end != 67 || err != nil {
			t.Fatalf("lookup [32]: %q (%v) end %d, %v", v, typ, end, err)
		}
		for _, stop := range []int{1, 31, 32, 33, 34, 64} {
			for _, signal := range []error{io.EOF, io.ErrUnexpectedEOF} {
				calls := 0
				count, err := ArrayEachErr(doc, func(v []byte, typ ValueType, off int, e error) error {
					calls++
					if e != nil || typ != Number || string(doc[off:off+len(v)]) != string(v) {
						t.Fatalf("callback %d at %d: %q, %v, %v", calls, off, v, typ, e)
					}
					if calls == stop {
						return signal
					}
					return nil
				})
				want := signal
				if signal == io.EOF {
					want = nil
				}
				if calls != stop || count != stop || err != want {
					t.Fatalf("stop %d (%v): calls %d, count %d, %v", stop, signal, calls, count, err)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-118 [property]
// reqproof:proptest parser.scanMutation
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=F, append_target_damaged=F => TRUE
// MCDC SYS-REQ-118: append_extends_array=F, append_rejects_edit=T, append_target_damaged=T => TRUE
func TestIntegerArrayMutation(t *testing.T) {
	for n := 31; n <= 65; n++ {
		prefix := "[" + strings.Repeat("1,", n)
		for _, tail := range []string{"2", "0", "-1.2e3", " 7", "true", "[1]", `{"k":0}`} {
			body := prefix + tail
			out, err := Append([]byte(body+"]"), []byte("3"))
			if err != nil || string(out) != body+",3]" {
				t.Fatalf("append after %q: %s, %v", body, out, err)
			}
			doc := `{"a":` + body + `],"b":1}`
			out, err = Set([]byte(doc), []byte("4"), "b")
			if err != nil || string(out) != doc[:len(doc)-2]+"4}" {
				t.Fatalf("set after %q: %s, %v", body, out, err)
			}
		}
		for _, tail := range []string{"", "00", ",1", "  ", "1 2", "3e"} {
			bad := prefix + tail + "]"
			if _, err := Append([]byte(bad), []byte("3")); err != MalformedArrayError {
				t.Fatalf("append to %q: %v", bad, err)
			}
			if _, err := Set([]byte(`{"a":`+bad+`,"b":1}`), []byte("4"), "b"); err == nil {
				t.Fatalf("set accepted malformed preceding array %q", bad)
			}
		}
	}
}

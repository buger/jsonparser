package jsonparser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-010, SYS-REQ-034, SYS-REQ-035, SYS-REQ-056 [property]
// reqproof:proptest parser.plainMember, parser.scanMutation, parser.scanBlockFrom
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestCheckedMemberBoundaries(t *testing.T) {
	for _, depth := range []int{0, 1, 2, 31, 32, 33, 64} {
		keys := make([]string, depth+1)
		for i := range keys {
			keys[i] = "k"
		}
		prefix := strings.Repeat(`{"k":`, depth)
		suffix := strings.Repeat("}", depth)
		for _, sibling := range []string{`"text"`, "false", "null", "true", "-1.5e-2", `{"k":[{},"]"]}`, `[1,{"k":true}]`} {
			before := prefix + `{"prev":` + sibling
			doc := before + `,"k":2}` + suffix
			data := []byte(doc)
			start, after := plainMember(DefaultConfig, data, keys)
			if start != len(before)+1 || after != start+4 {
				t.Fatalf("location in %q = %d..%d", doc, start, after)
			}
			checkScopedDeletion(t, doc, before+"}"+suffix, true, keys...)
			// The target can be complete even if an outer close is wrong.
			damaged := doc[:len(doc)-1] + "]"
			checkScopedDeletion(t, damaged, damaged, false, keys...)
			if _, ok := scanMutation(DefaultConfig, data[:len(prefix)], beforeValue, data[len(prefix):]); !ok {
				t.Fatalf("valid boundary after %q rejected", prefix)
			}
			miss := doc + " \n"
			checkScopedDeletion(t, miss, miss, false, "new")
			out, err := Set([]byte(miss), []byte("3"), "new", "leaf")
			want := doc[:len(doc)-1] + `,"new":{"leaf":3}}` + " \n"
			if err != nil || string(out) != want || !json.Valid(out) {
				t.Fatalf("insert in %q = %q, %v", miss, out, err)
			}
		}
	}
}

// Verifies: SYS-REQ-007 [property]
// reqproof:proptest parser.skipJSONSpace, parser.jsonNumberEnd
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func TestObjectNumberOffsets(t *testing.T) {
	for i := -64; i <= 64; i++ {
		number := fmt.Sprintf("%d.25e%+d", i, i)
		space := strings.Repeat(" \n\r\t", (i+64)%5)
		prefix := `{"n":` + space
		data := []byte(prefix + number + space + "}")
		if skipJSONSpace(data, 5) != len(prefix) || jsonNumberEnd(data[len(prefix):]) != len(number) || !json.Valid(data) {
			t.Fatalf("wrong number span in %q", data)
		}
		calls := 0
		err := ObjectEach(data, func(k, v []byte, typ ValueType, end int) error {
			calls++
			if string(k) != "n" || string(v) != number || typ != Number || end != len(prefix)+len(number) || cap(v) != len(v) {
				t.Fatalf("member of %q = %q %q %v %d", data, k, v, typ, end)
			}
			return nil
		})
		if err != nil || calls != 1 {
			t.Fatalf("ObjectEach(%q) = %d calls, %v", data, calls, err)
		}
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeySharedLeafAndTrailingSpace(t *testing.T) {
	doc := []byte(`{"a":{"n":0},"b":{"n":1}} ` + "\n")
	paths := [][]string{{"b", "n"}, {"c", "n"}}
	calls := 0
	cb := func(index int, v []byte, typ ValueType, err error) {
		calls++
		if index != 0 || string(v) != "1" || typ != Number || err != nil {
			t.Fatalf("callback = %d %q %v %v", index, v, typ, err)
		}
	}
	if end := EachKey(doc, cb, paths...); end != -1 || calls != 1 {
		t.Fatalf("EachKey = %d, %d calls", end, calls)
	}
	calls = 0
	err := EachKeyErr(doc, func(index int, v []byte, typ ValueType, err error) error { cb(index, v, typ, err); return nil }, paths...)
	if err != nil || calls != 1 {
		t.Fatalf("EachKeyErr = %v, %d calls", err, calls)
	}
}

// Verifies: SYS-REQ-014, SYS-REQ-038 [property]
// reqproof:proptest parser.ParseString
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
func TestParseStringWordLanes(t *testing.T) {
	for i := 0; i < 24; i++ {
		prefix := strings.Repeat("x", i)
		suffix := strings.Repeat("a", 24-i)
		for n := 0; n < 256; n++ {
			body := prefix + string([]byte{byte(n)}) + suffix
			got, err := ParseString([]byte(body))
			if n < 32 || n == '\\' {
				// A backslash followed by 'a' is an invalid JSON escape.
				if got != "" || err != MalformedValueError {
					t.Fatalf("ParseString(%q) = %q, %v", body, got, err)
				}
			} else if err != nil || got != body {
				t.Fatalf("ParseString(%q) = %q, %v", body, got, err)
			}
		}
		if got, err := ParseString([]byte(prefix + `\n` + suffix)); err != nil || got != prefix+"\n"+suffix {
			t.Fatalf("escaped newline at %d = %q, %v", i, got, err)
		}
	}
}

// Verifies: SYS-REQ-045 [property]
// reqproof:proptest parser.unescapedQuote, parser.mutationString
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
func TestMutationStringWordBoundaries(t *testing.T) {
	const prefix = `{"k":"`
	for pos := 0; pos < 24; pos++ {
		left := prefix + strings.Repeat("a", pos)
		for n := 0; n < 256; n++ {
			// A quote may precede a control in the same word. A
			// backslash here escapes the first quote, even across words.
			data := append([]byte(left), byte(n), '"', 'b', '"', '\n', '\\', '"', ' ', ' ')
			want := len(left) + 1
			switch {
			case n < 0x20:
				want = -1
			case n == '"':
				want = len(left)
			case n == '\\':
				want = len(left) + 3
			}
			if got := mutationString(DefaultConfig, data, len(prefix), '"'); got != want {
				t.Fatalf("byte %#x at %d in %q closed at %d, want %d", n, pos, data, got, want)
			}
		}
		for _, tail := range []string{`"`, `\u0061"`, `\q"`, `\\"`, `\"`, ""} {
			data := []byte(left + tail)
			want := -1
			if json.Valid(data[len(prefix)-1:]) {
				want = len(data) - 1
			}
			if got := mutationString(DefaultConfig, data, len(prefix), '"'); got != want {
				t.Fatalf("tail %q at %d closed at %d, want %d", tail, pos, got, want)
			}
		}
	}
}

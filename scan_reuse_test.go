package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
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

// Verifies: SYS-REQ-016, SYS-REQ-051
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestKeyScanStops(t *testing.T) {
	// scanKeyScope must dispatch every delimiter even when single quotes
	// are disabled or a closing bracket only matters to mutations.
	for i := 0; i < 256; i++ {
		want := false
		switch byte(i) {
		case '"', '\'', '{', '}', '[', ']', ':':
			want = true
		}
		if got := keyScanStop[i]; got != want {
			t.Errorf("keyScanStop[%#02x] = %t, want %t", i, got, want)
		}
	}

	const prefix = `{"n":-12.75e+3`
	if v, typ, end, err := Get([]byte(prefix+"}"), "missing"); v != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
		t.Errorf("missing path after number returned %q, %v, %d, %v", v, typ, end, err)
	}
	if out, err := Set([]byte(prefix+"]"), []byte("1"), "missing"); out != nil || err != MalformedObjectError {
		t.Errorf("unexpected edit after unmatched bracket: %q, %v", out, err)
	}
	if out, err := Set([]byte(prefix), []byte("1"), "missing"); out != nil || err == nil || err == KeyPathNotFoundError {
		t.Errorf("unexpected edit after truncated number field: %q, %v", out, err)
	}
}

// =============================================================================
// Focused equivalence tests for the stringEnd fast path (PR #285-style
// "fast path for the provably-safe common case" pattern).
//
// These tests pin the contract that stringEnd's new SIMD fast path returns
// EXACTLY the same (endIndex, escaped) tuple the original per-byte loop
// would return across the full input domain:
//
//   1. no '"' and no '\'           -> (-1, false)
//   2. no '"' with '\' somewhere   -> (-1, true)
//   3. '"' before any '\'          -> (quoteIdx+1, false)
//   4. '\' before any '"'          -> slow path (validate against reference)
//   5. random fuzz against a reference implementation
// =============================================================================

// referenceStringEnd is the original byte-at-a-time implementation, kept here
// as an oracle. Do NOT modify — it is the semantic reference.
func referenceStringEnd(data []byte) (int, bool) {
	escaped := false
	for i, c := range data {
		if c == '"' {
			if !escaped {
				return i + 1, false
			} else {
				j := i - 1
				for {
					if j < 0 || data[j] != '\\' {
						return i + 1, true
					}
					j--
					if j < 0 || data[j] != '\\' {
						break
					}
					j--
				}
			}
		} else if c == '\\' {
			escaped = true
		}
	}
	return -1, escaped
}

// Verifies: SYS-REQ-045
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
func TestStringEnd_FastPathEquivalence_Cases(t *testing.T) {
	cases := [][]byte{
		{},                   // empty
		[]byte(`hello`),      // no '"' no '\'  -> (-1, false)
		[]byte(`he\llo`),     // '\' no '"'     -> (-1, true)
		[]byte(`hello"`),     // '"' no '\'     -> (6, false)
		[]byte(`a\"b"`),      // '\' then '"'   -> slow path, escaped
		[]byte(`a\\"b"`),     // '\\' then '"'  -> slow path, unescaped
		[]byte(`a\\\"b"`),    // '\\\' then '"' -> slow path, escaped
		[]byte(`"`),          // lone quote
		[]byte(`\`),          // lone backslash
		[]byte(`\"`),         // '\' then '"' (escaped quote, no terminator)
		[]byte(`""`),         // two unescaped quotes — should return at first
		[]byte(`a"b"c"`),     // first quote wins
		[]byte(`a\""b"`),     // escaped then unescaped
		[]byte(`a\\\"\\\\"`), // complex escape mix ending unescaped
		[]byte(`\u00e9"`),    // unicode escape, common
	}
	for i, in := range cases {
		gotEnd, gotEsc := stringEnd(in)
		if gotEnd < 0 {
			checkUnclosedToken(t, in)
		}
		wantEnd, wantEsc := referenceStringEnd(in)
		if gotEnd != wantEnd || gotEsc != wantEsc {
			t.Errorf("case %d (%q): stringEnd=(%d,%v) want=(%d,%v)",
				i, in, gotEnd, gotEsc, wantEnd, wantEsc)
		}
	}
}

// Verifies: SYS-REQ-045
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
func TestStringEnd_FastPathEquivalence_Random(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	alphabets := [][]byte{
		[]byte(`abcXYZ 123`),
		[]byte(`abc\"\\`),
		[]byte(`abc"`),
	}
	const iterations = 20000
	maxLen := 32

	for i := 0; i < iterations; i++ {
		n := 1 + r.Intn(maxLen)
		buf := make([]byte, n)
		for j := range buf {
			alphabet := alphabets[r.Intn(len(alphabets))]
			buf[j] = alphabet[r.Intn(len(alphabet))]
		}
		gotEnd, gotEsc := stringEnd(buf)
		if gotEnd < 0 {
			checkUnclosedToken(t, buf)
		}
		wantEnd, wantEsc := referenceStringEnd(buf)
		if gotEnd != wantEnd || gotEsc != wantEsc {
			t.Fatalf("iter %d input=%q: stringEnd=(%d,%v) want=(%d,%v)",
				i, buf, gotEnd, gotEsc, wantEnd, wantEsc)
		}
	}
}

// Directly exercise the fast-path branches with long inputs that would be
// expensive under per-byte scanning.
// Verifies: SYS-REQ-045
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
func TestStringEnd_FastPath_LongInputs(t *testing.T) {
	checkUnclosedToken(t, bytes.Repeat([]byte("a"), 1024))
	// 1 KiB of 'a' followed by closing quote — exercises IndexByte SIMD scan.
	long := bytes.Repeat([]byte{'a'}, 1024)
	longWithQuote := append(append([]byte{}, long...), '"')
	gotEnd, gotEsc := stringEnd(longWithQuote)
	if gotEnd != 1025 || gotEsc {
		t.Fatalf("long no-escape: stringEnd=(%d,%v) want=(1025,false)", gotEnd, gotEsc)
	}

	// Long with backslash far after the quote — still fast path.
	longLateEscape := append(append([]byte{}, long...), '"', '\\', 'n')
	gotEnd, gotEsc = stringEnd(longLateEscape)
	if gotEnd != 1025 || gotEsc {
		t.Fatalf("long late-escape: stringEnd=(%d,%v) want=(1025,false)", gotEnd, gotEsc)
	}

	// Long with backslash BEFORE the quote — slow path; result must still match.
	longWithEscape := append(append([]byte{}, long...), '\\', '"')
	gotEnd, gotEsc = stringEnd(longWithEscape)
	wantEnd, wantEsc := referenceStringEnd(longWithEscape)
	if gotEnd != wantEnd || gotEsc != wantEsc {
		t.Errorf("long early-escape: stringEnd=(%d,%v) want=(%d,%v)", gotEnd, gotEsc, wantEnd, wantEsc)
	}
}

func checkUnclosedToken(t *testing.T, body []byte) {
	t.Helper()
	if end, _ := stringEnd(body); end != -1 {
		t.Fatalf("unexpected string end %d", end)
	}
	doc := append([]byte{'"'}, body...)
	if v, _, _, err := Get(doc); err == nil || v != nil {
		t.Fatalf("unterminated string yielded %q, %v", v, err)
	}
}

// =============================================================================
// Micro-benchmarks for the fast-path optimizations modeled on PR #285.
//
// Each benchmark measures one of the optimized hot paths on inputs that
// exercise (a) the common-case fast path and (b) the rare-case slow path,
// so the before/after delta is attributable to the optimization rather
// than input mix.
// =============================================================================

// --- stringEnd ---------------------------------------------------------------
// Common case: a string value with NO backslash escapes. The fast path uses
// bytes.IndexByte (SIMD on amd64/arm64) to skip the per-byte scan.

func BenchmarkStringEnd_NoEscape_Short(b *testing.B) {
	data := []byte(`hello world"`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = stringEnd(data)
	}
}

func BenchmarkStringEnd_NoEscape_Long(b *testing.B) {
	// 128-byte string value, no escapes — exercises the SIMD fast path.
	data := []byte(strings.Repeat("a", 128) + `"`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = stringEnd(data)
	}
}

func BenchmarkStringEnd_WithEscape(b *testing.B) {
	// Slow path: contains an escaped quote so the per-byte walker runs.
	data := []byte(`hello \"world"`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = stringEnd(data)
	}
}

// --- tokenEnd ---------------------------------------------------------------
// Common case: a bare scalar value (number, boolean, null) terminated by a
// delimiter. The fast path uses bytes.IndexAny (SIMD) to find it.

func BenchmarkTokenEnd_Number(b *testing.B) {
	// Typical short number terminated by a comma.
	data := []byte(`1234567890,`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tokenEnd(data)
	}
}

func BenchmarkTokenEnd_LongNumber(b *testing.B) {
	// A 64-digit number — exercises the SIMD scan.
	data := []byte(strings.Repeat("1", 64) + `,`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tokenEnd(data)
	}
}

func BenchmarkTokenEnd_Boolean(b *testing.B) {
	data := []byte(`true,`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tokenEnd(data)
	}
}

// --- end-to-end Get with a string value -------------------------------------
// Verifies that stringEnd's fast path actually shows up in a realistic call.

func BenchmarkGet_StringValue_NoEscape(b *testing.B) {
	data := []byte(`{"key":"` + strings.Repeat("a", 128) + `"}`)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = Get(data, "key")
	}
}

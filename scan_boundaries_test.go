package jsonparser

import (
	"strings"
	"testing"
)

// Verifies: SYS-REQ-045, SYS-REQ-115 [property]
// reqproof:proptest parser.stringEndControl, parser.unescapedQuote, parser.stringTail
// MCDC SYS-REQ-045: caller_handles_stringEnd_sentinel=T, stringEnd_returns_negative_one=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestStringControlFirstHit(t *testing.T) {
	// Track backslash parity one byte at a time, independently of word
	// boundaries. A raw control still counts after a backslash.
	reference := func(d []byte, quote byte) (int, bool, bool) {
		escaped, control, odd := false, false, false
		for i, c := range d {
			if c == quote && !odd {
				return i + 1, escaped, control
			}
			escaped = escaped || c == '\\'
			control = control || c < 32
			odd = !odd && c == '\\'
		}
		return -1, escaped, control
	}
	for _, q := range []byte{'"', '\''} {
		cfg := Config{AllowSingleQuotes: q == '\''}
		for i := 0; i < 16; i++ {
			for c := 0; c < 256; c++ {
				for _, tail := range []string{"", "\\", "\\\\", "\\\\\\"} {
					d := []byte(strings.Repeat("a", i) + tail)
					d = append(d, byte(c), q, '\n', '\\', q, q, ' ', ' ', ' ')
					// Also resume the word scan after an early escape.
					long := append([]byte(`\n`+strings.Repeat("x", 72)), d...)
					for _, input := range [][]byte{d, d[:len(d)-8], long} {
						n, esc, ctl := stringEndControl(cfg, input, q)
						if end, escaped, control := reference(input, q); n != end || esc != escaped || ctl != control {
							t.Fatalf("%c%q = (%d,%t,%t), want (%d,%t,%t)", q, input, n, esc, ctl, end, escaped, control)
						}
					}
				}
			}
		}
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-035, SYS-REQ-046, SYS-REQ-056 [property]
// reqproof:proptest parser.deleteFoundConfig, parser.scanMutation, parser.scanBlockFrom, index_simd.scanBlockStart
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-046: blockEnd_returns_negative_one=T, caller_handles_blockEnd_sentinel=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeletionResumesPendingClosers(t *testing.T) {
	// The plain path has two pending objects. The array path makes
	// scanMutation resume with an array between those objects.
	for _, tc := range []struct {
		prefix, closes string
		path           []string
	}{
		{`{"a":{`, "}}", []string{"a", "x"}},
		{`{"a":[{`, "}]}", []string{"a", "[0]", "x"}},
	} {
		for _, size := range []int{511, 512, 513, 575, 576, 577} {
			const start, stop = `1,"keep":["`, `\"}][",{}]`
			value := start + strings.Repeat("a", size-len(start+stop+tc.closes)) + stop
			for _, suffix := range []string{tc.closes, tc.closes[:len(tc.closes)-1], tc.closes[:len(tc.closes)-1] + "]"} {
				remaining := []byte(value + suffix)
				want := scanBlockFrom(DefaultConfig, remaining, 0, 0, []byte(tc.closes))
				if n := scanBlockStart(DefaultConfig, remaining, 0, 0, []byte(tc.closes)); n != want {
					t.Fatalf("resume %q with %d bytes: end %d, want %d", tc.prefix, len(remaining), n, want)
				}
				doc := tc.prefix + `"x":` + string(remaining)
				if suffix == tc.closes {
					checkScopedDeletion(t, doc, tc.prefix+value[2:]+suffix, true, tc.path...)
				} else {
					checkScopedDeletion(t, doc, doc, false, tc.path...)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-112 [property]
// reqproof:proptest parser.GetArrayLen, parser.GetObjectLen, parser.scanContainerLen, parser.primitiveEnd
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestLengthSkipsOnlyCompleteChildren(t *testing.T) {
	for i := 0; i < 64; i++ {
		prefix := `[{"text":"` + strings.Repeat("a", 512+i)
		child := prefix + `\"}],["}]`
		for _, tc := range []struct {
			count             func([]byte, ...string) (int, error)
			left, next, close string
			bad               error
		}{
			{GetArrayLen, `[{},`, `,`, `]`, MalformedArrayError},
			{GetObjectLen, `{"a":{},"b":`, `,"c":`, `}`, MalformedObjectError},
		} {
			right := tc.next + "0" + tc.close
			if n, err := tc.count([]byte(tc.left + child + right)); n != 3 || err != nil {
				t.Fatalf("valid child in %q at %d: count %d, %v", tc.left, i, n, err)
			}
			// A complete child cannot hide a missing value after a comma
			// or colon, or a second primitive without a separator.
			for _, invalid := range []string{prefix + `"]}` + right, prefix + "\n\"}]" + right,
				prefix, child + tc.next + " \t", child + tc.next + "1 2" + tc.close} {
				if n, err := tc.count([]byte(tc.left + invalid)); n != 0 || err != tc.bad {
					t.Fatalf("invalid child in %q at %d: count %d, %v, want %v", tc.left, i, n, err, tc.bad)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-116 [property]
// reqproof:proptest reader_parser.scanString, reader_parser.scanComposite, reader_parser.captureValue, reader_parser.skipValue
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderBufferedScanBoundaries(t *testing.T) {
	// Byte 511 is a backslash. Check both retaining and discarding
	// windows, including a refill between that escape and its quote.
	prefix := `["` + strings.Repeat("x", 509) + `\`
	for _, tc := range []struct {
		tail, unread string
		err          error
	}{
		{`"]}",{}]`, `,42`, nil},
		{`\"]`, `,42`, nil},
		{"\n", `"]`, UnescapedControlCharacterError},
		{`"xyz"`, `}`, MalformedJsonError},
		{`"xyz"`, "", MalformedArrayError},
		{"", "", MalformedStringError},
	} {
		doc := prefix + tc.tail
		for _, width := range []int{1, 8, 63, 64, 65, 511, 512, 513, 1024} {
			for _, retain := range []bool{false, true} {
				rp := NewReaderParser(strings.NewReader(doc+tc.unread), Config{MaxBufferSize: width})
				var err error
				if retain {
					var raw []byte
					raw, err = rp.captureValue()
					if err == nil && string(raw) != doc {
						t.Fatalf("window %d, tail %q: captured %q", width, tc.tail, raw)
					}
				} else {
					err = rp.skipValue()
				}
				if end := rp.bufStart + int64(rp.pos); err != tc.err || end != int64(len(doc)) {
					t.Fatalf("window %d retain=%t tail %q: at %d got %v, want %d and %v", width, retain, tc.tail, end, err, len(doc), tc.err)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-055 [property]
// reqproof:proptest parser.arrayElement, parser.numberToken, parser.jsonNumberEnd
// MCDC SYS-REQ-006: N/A
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
func TestArrayElementNumberBoundaries(t *testing.T) {
	for n := 0; n < 32; n++ {
		space := strings.Repeat(" ", n)
		for _, token := range []string{"0", "-0", "1", "-9", "12345678901234567890", "-12.34E+56"} {
			for _, sep := range []string{",", "]", "\n", "}", ""} {
				data := []byte(space + token + sep)
				v, typ, end, err := arrayElement(DefaultConfig, data)
				if string(v) != token || typ != Number || len(v) != cap(v) || end != len(space)+len(token) || err != nil {
					t.Fatalf("%q: got %q %v at %d, error %v", data, v, typ, end, err)
				}
			}
		}
		for _, bad := range []string{"-", "00", "-01", "2e", "1.2.3", "1;2", "0true"} {
			doc := []byte("[1," + space + bad + "]")
			count, err := ArrayEachErr(doc, func([]byte, ValueType, int, error) error { return nil })
			if count != 1 || err != MalformedArrayError {
				t.Fatalf("%q: count %d, error %v", doc, count, err)
			}
		}
		doc := []byte("[1," + space)
		count, err := ArrayEachErr(doc, func([]byte, ValueType, int, error) error { return nil })
		if count != 1 || err != MalformedJsonError {
			t.Fatalf("%q: count %d, error %v", doc, count, err)
		}
	}
}

// Verifies: SYS-REQ-042, SYS-REQ-046 [property]
// reqproof:proptest parser.scanBlock
func TestLargeContainerNeedsClosingByte(t *testing.T) {
	for _, open := range []byte{'[', '{'} {
		for n := 65534; n <= 65538; n++ {
			doc := string(open) + strings.Repeat(" ", n-1)
			for _, suffix := range []string{"", string(open + 2), string(open+2) + " more", `"` + string(open+2) + `"`} {
				in := []byte(doc + suffix)
				for _, selected := range []bool{false, true} {
					want := -1
					if len(suffix) > 0 && suffix[0] == open+2 {
						want = n + 1
					}
					if got := scanBlock(DefaultConfig, in, open, open+2, selected); got != want {
						t.Fatalf("%c length %d suffix %q selected %t: got %d want %d", open, n, suffix, selected, got, want)
					}
				}
			}
		}
	}
}

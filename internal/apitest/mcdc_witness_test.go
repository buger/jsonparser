package apitest

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"

	jp "github.com/buger/jsonparser"
)

// Each FALSE row describes the failure the assertion must catch. Execute
// the API on that input partition and reject the faulty observation.

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=F, raw_view_has_control=F, raw_view_reports_control=F, returns_unsafe_string_view=F => TRUE [no-action: missing path returns no raw bytes and KeyPathNotFoundError]
func TestMCDC_SYS_REQ_011_MissingRawBody(t *testing.T) {
	if v, e := jp.GetUnsafeString([]byte(`{}`), "absent"); v != "" || e != jp.KeyPathNotFoundError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=F, raw_view_reports_control=F, returns_unsafe_string_view=F => FALSE
// SYS-REQ-011:nominal:nominal
func TestMCDC_SYS_REQ_011_KeepEscapeSpelling(t *testing.T) {
	if v, e := jp.GetUnsafeString([]byte(`"x\u000a"`)); e != nil || v != `x\u000a` {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=F, raw_view_reports_control=T, returns_unsafe_string_view=F => FALSE
func TestMCDC_SYS_REQ_011_EscapedControlIsData(t *testing.T) {
	if v, e := jp.GetUnsafeString([]byte(`{"a":"\t"}`), "a"); e != nil || v != `\t` {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=F, returns_unsafe_string_view=F => FALSE
func TestMCDC_SYS_REQ_011_RejectEmbeddedNul(t *testing.T) {
	if _, e := jp.GetUnsafeString([]byte("\"a\x00b\"")); e != jp.UnescapedControlCharacterError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
func TestMCDC_SYS_REQ_011_RejectRawTab(t *testing.T) {
	if v, e := jp.GetUnsafeString([]byte("\"\t\"")); v != "" || e != jp.UnescapedControlCharacterError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=T => FALSE
func TestMCDC_SYS_REQ_011_NoPartialView(t *testing.T) {
	if v, e := jp.GetUnsafeString([]byte("{\"a\":\"longprefix\nend\"}"), "a"); len(v) != 0 || e != jp.UnescapedControlCharacterError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=F, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => FALSE
func TestMCDC_SYS_REQ_014_QuoteIncompleteEscape(t *testing.T) {
	input := `a\`
	if _, e := jp.ParseString([]byte(input)); e != jp.MalformedValueError {
		t.Fatal(e)
	}
	q := jp.Escape(input)
	if v, e := jp.ParseString(q[1 : len(q)-1]); v != input || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => TRUE
func TestMCDC_SYS_REQ_014_RoundTripRawControl(t *testing.T) {
	if _, e := jp.ParseString([]byte{0}); e != jp.MalformedValueError {
		t.Fatal(e)
	}
	q := jp.Escape("\x00")
	if string(q) != `"\u0000"` {
		t.Fatal(string(q))
	}
	if v, e := jp.ParseString(q[1 : len(q)-1]); v != "\x00" || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=F => FALSE
func TestMCDC_SYS_REQ_014_DecodePair(t *testing.T) {
	s, e := jp.ParseString([]byte(`\ud83d\ude80`))
	if s != "🚀" || e != nil {
		t.Fatal(s, e)
	}
	q := jp.Escape(s)
	if v, e := jp.ParseString(q[1 : len(q)-1]); e != nil || v != s {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestMCDC_SYS_REQ_014_RoundTripHighBytes(t *testing.T) {
	s := "\xff雪\"\\\n"
	q := jp.Escape(s)
	if q[0] != '"' || q[len(q)-1] != '"' {
		t.Fatal(q)
	}
	if v, e := jp.ParseString(q[1 : len(q)-1]); e != nil || v != s {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=F, returns_error_for_backslash_at_end=F, returns_paired_backslashes=F, trailing_run_is_even=F => TRUE [no-action: the string ends in text and decoding returns no trailing escape error]
func TestMCDC_SYS_REQ_063_NoRun(t *testing.T) {
	if s, e := jp.ParseString([]byte(`\nend`)); s != "\nend" || e != nil {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=F, returns_paired_backslashes=F, trailing_run_is_even=F => FALSE
func TestMCDC_SYS_REQ_063_RejectLoneSlash(t *testing.T) {
	if _, e := jp.ParseString([]byte{92}); e != jp.MalformedValueError {
		t.Fatal(e)
	}
}

// SYS-REQ-063:truncated_escape_sequence:nominal
// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=F, returns_paired_backslashes=T, trailing_run_is_even=T => TRUE
func TestMCDC_SYS_REQ_063_EvenSuffix(t *testing.T) {
	if s, e := jp.ParseString([]byte(`abc\\`)); s != `abc\` || e != nil {
		t.Fatal(s, e)
	}
}

// SYS-REQ-063:truncated_escape_sequence:negative
// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=F, trailing_run_is_even=F => TRUE
func TestMCDC_SYS_REQ_063_OddSuffix(t *testing.T) {
	if s, e := jp.ParseString([]byte(`a\\\`)); s != "" || e != jp.MalformedValueError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=F, trailing_run_is_even=T => FALSE
func TestMCDC_SYS_REQ_063_LongPairs(t *testing.T) {
	if s, e := jp.ParseString([]byte(strings.Repeat(`\\`, 130))); e != nil || s != strings.Repeat(`\`, 130) {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=T, trailing_run_is_even=F => FALSE
func TestMCDC_SYS_REQ_063_NoPartialPairs(t *testing.T) {
	if s, e := jp.ParseString([]byte(strings.Repeat(`\`, 257))); len(s) > 0 || e != jp.MalformedValueError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=T, trailing_run_is_even=T => FALSE
func TestMCDC_SYS_REQ_063_PairsAfterEscape(t *testing.T) {
	if s, e := jp.ParseString([]byte(`\t\\\\`)); s != "\t"+`\\` || e != nil {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=F => FALSE
func TestMCDC_SYS_REQ_113_MissingPrefix(t *testing.T) {
	if e := jp.EachKeyWildcard([]byte(`{}`), func(int, []byte, jp.ValueType, error) { t.Fatal("unexpected match") }, "a", "[*]"); e != jp.KeyPathNotFoundError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestMCDC_SYS_REQ_113_NonArray(t *testing.T) {
	if _, e := jp.SetWildcard([]byte(`{"a":false}`), []byte("2"), "a", "[*]"); e != jp.MalformedArrayError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => FALSE
func TestMCDC_SYS_REQ_113_StringIsNotArray(t *testing.T) {
	if e := jp.EachKeyWildcard([]byte(`["[1]"]`), func(int, []byte, jp.ValueType, error) { t.Fatal("string promoted to array") }, "[*]", "[*]"); e != jp.MalformedArrayError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=F => FALSE
func TestMCDC_SYS_REQ_113_SparseRead(t *testing.T) {
	calls := 0
	e := jp.EachKeyWildcard([]byte(`[{"k":1},{},{"k":3}]`), func(i int, v []byte, typ jp.ValueType, e error) {
		if e != nil || typ != jp.Number || i != calls || string(v) != []string{"1", "3"}[i] {
			t.Fatal(i, string(v), e)
		}
		calls++
	}, "[*]", "k")
	if calls != 2 || e != nil {
		t.Fatal(calls, e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestMCDC_SYS_REQ_113_SparseWrite(t *testing.T) {
	out, e := jp.SetWildcard([]byte(`[{"x":[1]},{},{"x":[2,3]}]`), []byte("0"), "[*]", "x", "[*]")
	if e != nil || string(out) != `[{"x":[0]},{},{"x":[0,0]}]` {
		t.Fatal(string(out), e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=F, string_extension_permitted=F => FALSE
func TestMCDC_SYS_REQ_115_NoUnknownEscapeByDefault(t *testing.T) {
	if s, e := jp.DefaultConfig.GetString([]byte(`"a\q"`)); s != "" || e != jp.MalformedValueError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
func TestMCDC_SYS_REQ_115_NoSingleQuoteByDefault(t *testing.T) {
	if _, e := jp.GetString([]byte(`{'a':'x'}`), "a"); e == nil {
		t.Fatal("single quote accepted")
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=F => FALSE
func TestMCDC_SYS_REQ_115_SingleQuotesOnly(t *testing.T) {
	c := jp.Config{AllowSingleQuotes: true}
	if _, e := c.GetString([]byte("\x27\\q\x27")); e != jp.MalformedValueError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestMCDC_SYS_REQ_115_AllowedEscapes(t *testing.T) {
	c := jp.Config{AllowUnknownEscapes: true}
	if s, e := c.GetString([]byte(`"\q"`)); s != "q" || e != nil {
		t.Fatal(s, e)
	}
	if s, e := jp.Lenient.GetString([]byte("\x27a\x27")); s != "a" || e != nil {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=T, string_extension_permitted=F => FALSE
func TestMCDC_SYS_REQ_115_NoControlWithExtensions(t *testing.T) {
	if s, e := jp.Lenient.GetString([]byte("\x27a\nb\x27")); s != "" || e != jp.UnescapedControlCharacterError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=F => FALSE
func TestMCDC_SYS_REQ_116_EmptyReader(t *testing.T) {
	if _, _, e := jp.NewReaderParser(strings.NewReader("")).Get(); e != jp.KeyPathNotFoundError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestMCDC_SYS_REQ_116_ReaderError(t *testing.T) {
	if _, _, e := jp.NewReaderParser(iotest.ErrReader(io.ErrUnexpectedEOF)).Get(); e != io.ErrUnexpectedEOF {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => FALSE
func TestMCDC_SYS_REQ_116_NoPartialToken(t *testing.T) {
	if s, e := jp.NewReaderParser(strings.NewReader(`"abc`)).GetString(); s != "" || e != jp.MalformedStringError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=F => FALSE
func TestMCDC_SYS_REQ_116_ReadBeforeEOF(t *testing.T) {
	r := io.MultiReader(strings.NewReader(`{"k":"early",`), iotest.ErrReader(io.ErrUnexpectedEOF))
	if s, e := jp.NewReaderParser(r).GetString("k"); e != nil || s != "early" {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestMCDC_SYS_REQ_116_SplitEscape(t *testing.T) {
	r := iotest.OneByteReader(strings.NewReader(`{"users":[{"name":"A\u006cice"}]}`))
	if s, e := jp.NewReaderParser(r).GetString("users", "[0]", "name"); s != "Alice" || e != nil {
		t.Fatal(s, e)
	}
}

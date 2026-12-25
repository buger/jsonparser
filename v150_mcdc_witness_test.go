package jsonparser

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// Each FALSE row describes the failure the assertion must catch. Execute
// the API on that input partition and reject the faulty observation.

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=F, raw_view_has_control=F, raw_view_reports_control=F, returns_unsafe_string_view=F => TRUE [no-action: missing path returns no raw bytes and KeyPathNotFoundError]
func TestMCDC_SYS_REQ_011_MissingRawBody(t *testing.T) {
	if v, e := GetUnsafeString([]byte(`{}`), "absent"); v != "" || e != KeyPathNotFoundError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=F, raw_view_reports_control=F, returns_unsafe_string_view=F => FALSE
// SYS-REQ-011:nominal:nominal
func TestMCDC_SYS_REQ_011_KeepEscapeSpelling(t *testing.T) {
	if v, e := GetUnsafeString([]byte(`"x\u000a"`)); e != nil || v != `x\u000a` {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=F, raw_view_reports_control=T, returns_unsafe_string_view=F => FALSE
func TestMCDC_SYS_REQ_011_EscapedControlIsData(t *testing.T) {
	if v, e := GetUnsafeString([]byte(`{"a":"\t"}`), "a"); e != nil || v != `\t` {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=F, returns_unsafe_string_view=F => FALSE
func TestMCDC_SYS_REQ_011_RejectEmbeddedNul(t *testing.T) {
	if _, e := GetUnsafeString([]byte("\"a\x00b\"")); e != UnescapedControlCharacterError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
func TestMCDC_SYS_REQ_011_RejectRawTab(t *testing.T) {
	if v, e := GetUnsafeString([]byte("\"\t\"")); v != "" || e != UnescapedControlCharacterError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=T => FALSE
func TestMCDC_SYS_REQ_011_NoPartialView(t *testing.T) {
	if v, e := GetUnsafeString([]byte("{\"a\":\"longprefix\nend\"}"), "a"); len(v) != 0 || e != UnescapedControlCharacterError {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=F, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => FALSE
func TestMCDC_SYS_REQ_014_QuoteIncompleteEscape(t *testing.T) {
	input := `a\`
	if _, e := ParseString([]byte(input)); e != MalformedValueError {
		t.Fatal(e)
	}
	q := Escape(input)
	if v, e := ParseString(q[1 : len(q)-1]); v != input || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => TRUE
func TestMCDC_SYS_REQ_014_RoundTripRawControl(t *testing.T) {
	if _, e := ParseString([]byte{0}); e != MalformedValueError {
		t.Fatal(e)
	}
	q := Escape("\x00")
	if string(q) != `"\u0000"` {
		t.Fatal(string(q))
	}
	if v, e := ParseString(q[1 : len(q)-1]); v != "\x00" || e != nil {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=F => FALSE
func TestMCDC_SYS_REQ_014_DecodePair(t *testing.T) {
	s, e := ParseString([]byte(`\ud83d\ude80`))
	if s != "🚀" || e != nil {
		t.Fatal(s, e)
	}
	q := Escape(s)
	if v, e := ParseString(q[1 : len(q)-1]); e != nil || v != s {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestMCDC_SYS_REQ_014_RoundTripHighBytes(t *testing.T) {
	s := "\xff雪\"\\\n"
	q := Escape(s)
	if q[0] != '"' || q[len(q)-1] != '"' {
		t.Fatal(q)
	}
	if v, e := ParseString(q[1 : len(q)-1]); e != nil || v != s {
		t.Fatal(v, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=F, returns_error_for_backslash_at_end=F, returns_paired_backslashes=F, trailing_run_is_even=F => TRUE [no-action: the string ends in text and decoding returns no trailing escape error]
func TestMCDC_SYS_REQ_063_NoRun(t *testing.T) {
	if s, e := ParseString([]byte(`\nend`)); s != "\nend" || e != nil {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=F, returns_paired_backslashes=F, trailing_run_is_even=F => FALSE
func TestMCDC_SYS_REQ_063_RejectLoneSlash(t *testing.T) {
	if _, e := ParseString([]byte{92}); e != MalformedValueError {
		t.Fatal(e)
	}
}

// SYS-REQ-063:truncated_escape_sequence:nominal
// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=F, returns_paired_backslashes=T, trailing_run_is_even=T => TRUE
func TestMCDC_SYS_REQ_063_EvenSuffix(t *testing.T) {
	if s, e := ParseString([]byte(`abc\\`)); s != `abc\` || e != nil {
		t.Fatal(s, e)
	}
}

// SYS-REQ-063:truncated_escape_sequence:negative
// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=F, trailing_run_is_even=F => TRUE
func TestMCDC_SYS_REQ_063_OddSuffix(t *testing.T) {
	if s, e := ParseString([]byte(`a\\\`)); s != "" || e != MalformedValueError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=F, trailing_run_is_even=T => FALSE
func TestMCDC_SYS_REQ_063_LongPairs(t *testing.T) {
	if s, e := ParseString([]byte(strings.Repeat(`\\`, 130))); e != nil || s != strings.Repeat(`\`, 130) {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=T, trailing_run_is_even=F => FALSE
func TestMCDC_SYS_REQ_063_NoPartialPairs(t *testing.T) {
	if s, e := ParseString([]byte(strings.Repeat(`\`, 257))); len(s) > 0 || e != MalformedValueError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-063
// MCDC SYS-REQ-063: raw_string_has_backslash_at_end=T, returns_error_for_backslash_at_end=T, returns_paired_backslashes=T, trailing_run_is_even=T => FALSE
func TestMCDC_SYS_REQ_063_PairsAfterEscape(t *testing.T) {
	if s, e := ParseString([]byte(`\t\\\\`)); s != "\t"+`\\` || e != nil {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=F => FALSE
func TestMCDC_SYS_REQ_113_MissingPrefix(t *testing.T) {
	if e := EachKeyWildcard([]byte(`{}`), func(int, []byte, ValueType, error) { t.Fatal("unexpected match") }, "a", "[*]"); e != KeyPathNotFoundError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestMCDC_SYS_REQ_113_NonArray(t *testing.T) {
	if _, e := SetWildcard([]byte(`{"a":false}`), []byte("2"), "a", "[*]"); e != MalformedArrayError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => FALSE
func TestMCDC_SYS_REQ_113_StringIsNotArray(t *testing.T) {
	if e := EachKeyWildcard([]byte(`["[1]"]`), func(int, []byte, ValueType, error) { t.Fatal("string promoted to array") }, "[*]", "[*]"); e != MalformedArrayError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=F => FALSE
func TestMCDC_SYS_REQ_113_SparseRead(t *testing.T) {
	calls := 0
	e := EachKeyWildcard([]byte(`[{"k":1},{},{"k":3}]`), func(i int, v []byte, typ ValueType, e error) {
		if e != nil || typ != Number || i != calls || string(v) != []string{"1", "3"}[i] {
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
	out, e := SetWildcard([]byte(`[{"x":[1]},{},{"x":[2,3]}]`), []byte("0"), "[*]", "x", "[*]")
	if e != nil || string(out) != `[{"x":[0]},{},{"x":[0,0]}]` {
		t.Fatal(string(out), e)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=F, path_syntax_is_valid=F => FALSE
func TestMCDC_SYS_REQ_114_EmptyPath(t *testing.T) {
	if _, e := CompilePath(""); e != errEmptyPath {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=T, path_syntax_is_valid=F => TRUE
func TestMCDC_SYS_REQ_114_UnfinishedKey(t *testing.T) {
	if _, e := CompilePath(`$."a`); e != errUnterminatedKey {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=F => FALSE
func TestMCDC_SYS_REQ_114_NoPartialPath(t *testing.T) {
	if p, e := CompilePath(`$.user[bad]`); e != errMalformedPath || len(p.Parts()) != 0 {
		t.Fatal(p, e)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestMCDC_SYS_REQ_114_LiteralParts(t *testing.T) {
	p, e := CompilePath(`$."a.b"[0]`)
	if e != nil {
		t.Fatal(e)
	}
	p.Parts()[0] = "b"
	doc := []byte(`{"a.b":[7],"b":[2]}`)
	v, typ, end, e := p.Get(doc)
	direct, k, off, err := Get(doc, "a.b", "[0]")
	if e != nil || err != nil || typ != k || end != off || string(v) != "7" || string(direct) != "7" {
		t.Fatal(v, e, err)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=T, path_syntax_is_valid=F => FALSE
func TestMCDC_SYS_REQ_114_QuotedControl(t *testing.T) {
	if p, e := CompilePath("$.a.\"x\ny\""); e != errMalformedPath || len(p.Parts()) != 0 {
		t.Fatal(p, e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=F, string_extension_permitted=F => FALSE
func TestMCDC_SYS_REQ_115_NoUnknownEscapeByDefault(t *testing.T) {
	if s, e := DefaultConfig.GetString([]byte(`"a\q"`)); s != "" || e != MalformedValueError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
func TestMCDC_SYS_REQ_115_NoSingleQuoteByDefault(t *testing.T) {
	if _, e := GetString([]byte(`{'a':'x'}`), "a"); e == nil {
		t.Fatal("single quote accepted")
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=F => FALSE
func TestMCDC_SYS_REQ_115_SingleQuotesOnly(t *testing.T) {
	c := Config{AllowSingleQuotes: true}
	if _, e := c.GetString([]byte("\x27\\q\x27")); e != MalformedValueError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestMCDC_SYS_REQ_115_AllowedEscapes(t *testing.T) {
	c := Config{AllowUnknownEscapes: true}
	if s, e := c.GetString([]byte(`"\q"`)); s != "q" || e != nil {
		t.Fatal(s, e)
	}
	if s, e := Lenient.GetString([]byte("\x27a\x27")); s != "a" || e != nil {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=T, string_extension_permitted=F => FALSE
func TestMCDC_SYS_REQ_115_NoControlWithExtensions(t *testing.T) {
	if s, e := Lenient.GetString([]byte("\x27a\nb\x27")); s != "" || e != UnescapedControlCharacterError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=F => FALSE
func TestMCDC_SYS_REQ_116_EmptyReader(t *testing.T) {
	if _, _, e := NewReaderParser(strings.NewReader("")).Get(); e != KeyPathNotFoundError {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestMCDC_SYS_REQ_116_ReaderError(t *testing.T) {
	if _, _, e := NewReaderParser(iotest.ErrReader(io.ErrUnexpectedEOF)).Get(); e != io.ErrUnexpectedEOF {
		t.Fatal(e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => FALSE
func TestMCDC_SYS_REQ_116_NoPartialToken(t *testing.T) {
	if s, e := NewReaderParser(strings.NewReader(`"abc`)).GetString(); s != "" || e != MalformedStringError {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=F => FALSE
func TestMCDC_SYS_REQ_116_ReadBeforeEOF(t *testing.T) {
	r := io.MultiReader(strings.NewReader(`{"k":"early",`), iotest.ErrReader(io.ErrUnexpectedEOF))
	if s, e := NewReaderParser(r).GetString("k"); e != nil || s != "early" {
		t.Fatal(s, e)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestMCDC_SYS_REQ_116_SplitEscape(t *testing.T) {
	r := iotest.OneByteReader(strings.NewReader(`{"users":[{"name":"A\u006cice"}]}`))
	if s, e := NewReaderParser(r).GetString("users", "[0]", "name"); s != "Alice" || e != nil {
		t.Fatal(s, e)
	}
}

package jsonparser_test

import (
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-114, SYS-REQ-115, SYS-REQ-116
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestPublicParserDeclarations(t *testing.T) {
	// Make the documented presets observable across the package boundary.
	if jp.DefaultConfig != (jp.Config{}) || jp.Lenient != (jp.Config{AllowSingleQuotes: true, AllowUnknownEscapes: true}) {
		t.Fatalf("unexpected presets, default %#v, lenient %#v", jp.DefaultConfig, jp.Lenient)
	}
	const input = `{"a.b":"strict"}`
	var compiled jp.CompiledPath
	compiled, err := jp.CompilePath(`$."a.b"`)
	if err != nil {
		t.Fatal(err)
	}
	if parts := compiled.Parts(); len(parts) != 1 || parts[0] != "a.b" {
		t.Fatalf("compiled literal = %q", parts)
	}
	if v, err := jp.GetString([]byte(input), "a.b"); err != nil || v != "strict" {
		t.Fatalf("direct lookup = %q, %v", v, err)
	}
	if v, err := compiled.GetString([]byte(input)); err != nil || v != "strict" {
		t.Fatalf("compiled lookup = %q, %v", v, err)
	}
	const extension = `{'a.b':'x\q'}`
	var strict *jp.ReaderParser = jp.NewReaderParser(strings.NewReader(extension))
	if v, err := strict.GetString("a.b"); err == nil {
		t.Fatalf("default reader accepted %q", v)
	}
	reader := jp.NewReaderParser(strings.NewReader(extension), jp.Lenient)
	if v, err := reader.GetString("a.b"); err != nil || v != "xq" {
		t.Fatalf("lenient reader = %q, %v", v, err)
	}
}

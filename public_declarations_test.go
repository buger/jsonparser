package jsonparser_test

import (
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-114, SYS-REQ-115, SYS-REQ-116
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

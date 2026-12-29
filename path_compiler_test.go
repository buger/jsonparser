package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// SYS-REQ-114:nominal:nominal
// SYS-REQ-114:malformed_input:nominal
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestParsePath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want []string
	}{
		{
			name: "dot notation",
			path: "person.name.fullName",
			want: []string{"person", "name", "fullName"},
		},
		{
			name: "optional root prefix",
			path: "$.person.name.fullName",
			want: []string{"person", "name", "fullName"},
		},
		{
			name: "array index",
			path: "users[0].name",
			want: []string{"users", "[0]", "name"},
		},
		{
			name: "root array and multiple brackets",
			path: "[0][1]",
			want: []string{"[0]", "[1]"},
		},
		{
			name: "root array with dollar",
			path: "$[0][1]",
			want: []string{"[0]", "[1]"},
		},
		{
			name: "wildcard",
			path: "data.items[*].id",
			want: []string{"data", "items", "[*]", "id"},
		},
		{
			name: "quoted key",
			path: `$."my key".value`,
			want: []string{"my key", "value"},
		},
		{
			name: "quoted syntax characters",
			path: `$."key.with[syntax]".value`,
			want: []string{"key.with[syntax]", "value"},
		},
		{
			name: "quoted escaped key",
			path: `$."say \"hello\"".value`,
			want: []string{`say "hello"`, "value"},
		},
		{
			name: "root",
			path: "$",
			want: []string{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			compiled, e := CompilePath(test.path)
			if e != nil || len(compiled.Parts()) != len(test.want) || len(test.want) > 0 && !reflect.DeepEqual(compiled.Parts(), test.want) {
				t.Fatalf("compiled %q: %v, %v", test.path, compiled.Parts(), e)
			}
			got, err := ParsePath(test.path)
			if err != nil {
				t.Fatalf("ParsePath(%q) returned error: %v", test.path, err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("ParsePath(%q) = %#v, want %#v", test.path, got, test.want)
			}
		})
	}
}

// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// SYS-REQ-114:boundary:negative
// SYS-REQ-114:malformed_input:negative
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=T, path_syntax_is_valid=F => TRUE
func TestParsePathErrors(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{name: "empty", path: ""},
		{name: "root prefix only", path: "$."},
		{name: "trailing dot", path: "person.name."},
		{name: "leading dot", path: ".person"},
		{name: "double dot", path: "person..name"},
		{name: "unclosed bracket", path: "users[0"},
		{name: "empty bracket", path: "users[]"},
		{name: "non numeric bracket", path: "users[first]"},
		{name: "malformed wildcard", path: "users[**]"},
		{name: "stray closing bracket", path: "users]"},
		{name: "unterminated quote", path: `$."my key.value`},
		{name: "characters after quote", path: `$."my key"value`},
		{name: "characters after bracket", path: "users[0]name"},
		{name: "dollar without separator", path: "$person.name"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			want := errMalformedPath
			switch test.name {
			case "empty":
				want = errEmptyPath
			case "unterminated quote":
				want = errUnterminatedKey
			}
			if compiled, e := CompilePath(test.path); e != want || len(compiled.Parts()) != 0 {
				t.Fatalf("compiled %q: %v, %v, want %v", test.path, compiled.Parts(), e, want)
			}
			if got, err := ParsePath(test.path); err != want || got != nil {
				t.Fatalf("ParsePath(%q) = %#v, want error", test.path, got)
			}
		})
	}
}

// Verifies: SYS-REQ-001 (Get)
// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestCompilePathGet(t *testing.T) {
	path, err := CompilePath("person.name")
	if err != nil {
		t.Fatalf("CompilePath returned error: %v", err)
	}

	tests := []struct {
		data string
		want string
	}{
		{data: `{"person":{"name":"Ada"}}`, want: "Ada"},
		{data: `{"person":{"name":"Grace"}}`, want: "Grace"},
	}

	for _, test := range tests {
		doc := []byte(test.data)
		raw, k, end, e := Get(doc, "person", "name")
		compiled, ck, ce, err := path.Get(doc)
		if e != nil || err != nil || k != String || k != ck || string(raw) != test.want || !bytes.Equal(compiled, raw) || end != len(doc)-2 || ce != end || cap(raw) != len(raw) {
			t.Fatalf("lookup %s: direct %q, %d, %v, compiled %q, %d, %v", doc, raw, end, e, compiled, ce, err)
		}
		got, err := path.GetString(doc)
		if err != nil {
			t.Fatalf("GetString(%s) returned error: %v", test.data, err)
		}
		if got != test.want {
			t.Fatalf("GetString(%s) = %q, want %q", test.data, got, test.want)
		}
	}
}

// Verifies: SYS-REQ-009 (Set)
// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestCompilePathSet(t *testing.T) {
	path, err := CompilePath("users[0].name")
	if err != nil {
		t.Fatalf("CompilePath returned error: %v", err)
	}

	got, err := path.Set([]byte(`{"users":[{"name":"Ada"}]}`), []byte(`"Grace"`))
	if err != nil {
		t.Fatalf("Set returned error: %v", err)
	}
	want := []byte(`{"users":[{"name":"Grace"}]}`)
	direct, e := Set([]byte(`{"users":[{"name":"Ada"}]}`), []byte(`"Grace"`), "users", "[0]", "name")
	if e != nil || !bytes.Equal(direct, got) {
		t.Fatalf("direct Set: %s, %v, compiled %s", direct, e, got)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Set result = %s, want %s", got, want)
	}
}

// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// SYS-REQ-114:nominal:nominal
// SYS-REQ-114:boundary:nominal
// SYS-REQ-114:malformed_input:nominal
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestCompilePathRoundTrip(t *testing.T) {
	data := []byte(`{"users":[{"profile":{"name":"Ada","age":36}}]}`)
	path, err := CompilePath("$.users[0].profile.age")
	if err != nil {
		t.Fatalf("CompilePath returned error: %v", err)
	}

	compiledValue, compiledType, compiledOffset, compiledErr := path.Get(data)
	directValue, directType, directOffset, directErr := Get(data, "users", "[0]", "profile", "age")
	if !bytes.Equal(compiledValue, directValue) ||
		compiledType != directType ||
		compiledOffset != directOffset ||
		compiledErr != directErr {
		t.Fatalf(
			"compiled Get = (%s, %v, %d, %v), direct Get = (%s, %v, %d, %v)",
			compiledValue, compiledType, compiledOffset, compiledErr,
			directValue, directType, directOffset, directErr,
		)
	}

	compiledSet, err := path.Set(data, []byte(`37`))
	if err != nil {
		t.Fatalf("compiled Set returned error: %v", err)
	}
	directSet, err := Set(data, []byte(`37`), "users", "[0]", "profile", "age")
	if err != nil {
		t.Fatalf("direct Set returned error: %v", err)
	}
	if !bytes.Equal(compiledSet, directSet) {
		t.Fatalf("compiled Set = %s, direct Set = %s", compiledSet, directSet)
	}
}

// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestCompiledPathMethods(t *testing.T) {
	t.Run("GetInt", func(t *testing.T) {
		path, err := CompilePath("person.age")
		if err != nil {
			t.Fatal(err)
		}
		got, err := path.GetInt([]byte(`{"person":{"age":36}}`))
		if err != nil || got != 36 {
			t.Fatalf("GetInt = (%d, %v), want (36, nil)", got, err)
		}
	})

	t.Run("Delete", func(t *testing.T) {
		path, err := CompilePath("person.age")
		if err != nil {
			t.Fatal(err)
		}
		got := path.Delete([]byte(`{"person":{"name":"Ada","age":36}}`))
		want := []byte(`{"person":{"name":"Ada"}}`)
		if !bytes.Equal(got, want) {
			t.Fatalf("Delete result = %s, want %s", got, want)
		}
	})

	t.Run("ArrayEach", func(t *testing.T) {
		path, err := CompilePath("values")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		count, err := path.ArrayEach([]byte(`{"values":[1,2,3]}`), func(value []byte, _ ValueType, _ int, err error) {
			if err != nil {
				t.Errorf("ArrayEach callback error: %v", err)
				return
			}
			got = append(got, string(value))
		})
		if err != nil {
			t.Fatalf("ArrayEach returned error: %v", err)
		}
		if count <= 0 || !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
			t.Fatalf("ArrayEach = (%d, %#v), want three values", count, got)
		}
	})

	t.Run("EachKey", func(t *testing.T) {
		path, err := CompilePath("person.name")
		if err != nil {
			t.Fatal(err)
		}
		var got string
		err = path.EachKey([]byte(`{"person":{"name":"Ada"}}`), func(_ int, value []byte, _ ValueType, err error) {
			if err != nil {
				t.Errorf("EachKey callback error: %v", err)
				return
			}
			got = string(value)
		})
		if err != nil {
			t.Fatalf("EachKey returned error: %v", err)
		}
		if got != "Ada" {
			t.Fatalf("EachKey value = %q, want Ada", got)
		}
	})
}

// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestCompiledPathPartsReturnsCopy(t *testing.T) {
	path, err := CompilePath("person.name")
	if err != nil {
		t.Fatalf("CompilePath returned error: %v", err)
	}

	parts := path.Parts()
	parts[0] = "changed"

	got, err := path.GetString([]byte(`{"person":{"name":"Ada"},"changed":{"name":"Grace"}}`))
	if err != nil {
		t.Fatalf("GetString returned error: %v", err)
	}
	if got != "Ada" {
		t.Fatalf("mutating Parts changed compiled path: got %q, want Ada", got)
	}
}

// Verifies: SYS-REQ-114 (JSONPath compiled paths)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestCompiledPathSetCreatesBracketedKey(t *testing.T) {
	path, err := CompilePath(`$."[typescript]"."editor.formatOnSave"`)
	if err != nil {
		t.Fatalf("CompilePath returned error: %v", err)
	}

	out, err := path.Set([]byte(`{"editor.tabSize":2}`), []byte("true"))
	if err != nil {
		t.Fatalf("Set returned error: %v", err)
	}
	want := `{"editor.tabSize":2,"[typescript]":{"editor.formatOnSave":true}}`
	if string(out) != want {
		t.Fatalf("Set = %s, want %s", out, want)
	}

	value, _, _, err := path.Get(out)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if string(value) != "true" {
		t.Fatalf("Get = %s, want true", value)
	}
}

func BenchmarkParsePath(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if _, err := ParsePath("users[0].profile.name"); err != nil {
			b.Fatal(err)
		}
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=T, path_syntax_is_valid=F => TRUE
func TestParsePathHintClampPreservesResults(t *testing.T) {
	for _, n := range []int{1, 2, 511, 512, 513, 2600} {
		keys := make([]string, n)
		for i := range keys {
			keys[i] = "k"
		}
		path := strings.Join(keys, ".")

		got, err := ParsePath(path)
		if err != nil {
			t.Fatalf("n=%d: unexpected error: %v", n, err)
		}
		if len(got) != n {
			t.Fatalf("n=%d: got %d components, want %d", n, len(got), n)
		}
		for i, c := range got {
			if c != "k" {
				t.Fatalf("n=%d idx=%d: got %q, want \"k\"", n, i, c)
			}
		}
	}

	// Long runs of bracket components must still parse.
	var sb strings.Builder
	sb.WriteString("a")
	for i := 0; i < 1500; i++ {
		sb.WriteString("[0]")
	}
	if got, err := ParsePath(sb.String()); err != nil {
		t.Fatalf("bracket path: %v", err)
	} else if len(got) != 1501 {
		t.Fatalf("bracket path: got %d components, want 1501", len(got))
	}

	// Malformed paths must still be rejected.
	for _, bad := range []string{"", ".", "..", ".a", "a..b", "a[", "a]"} {
		if _, err := CompilePath(bad); err == nil {
			t.Fatalf("compiled invalid path %q", bad)
		}
		if _, err := ParsePath(bad); err == nil {
			t.Errorf("ParsePath(%q): expected an error", bad)
		}
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestParsePathHintDoesNotRegressDeepPaths(t *testing.T) {
	const n = 2000
	path := strings.Repeat("k.", n-1) + "k"
	checkRepeatedKeyPath(t, path, n)

	// A fixed ceiling forces append to grow the result for a valid path.
	// Check the reservation directly, since coverage probes can allocate.
	if hint := pathHintCap(n, len(path)); hint != n {
		t.Fatalf("reserved %d slots for %d keys", hint, n)
	}
	got, err := ParsePath(path)
	if err != nil || len(got) != n || cap(got) != n {
		t.Fatalf("ParsePath: len=%d cap=%d err=%v, want len=cap=%d and no error", len(got), cap(got), err, n)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func BenchmarkParsePathDeepKeys(b *testing.B) {
	path := strings.Repeat("k.", 1999) + "k"
	checkRepeatedKeyPath(b, path, 2000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParsePath(path); err != nil {
			b.Fatal(err)
		}
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=T, path_syntax_is_valid=F => TRUE
func TestParsePathHintClampsSeparatorRun(t *testing.T) {
	dots := strings.Repeat(".", 100000)
	if _, err := CompilePath(dots); err == nil {
		t.Fatal("compiled a run of separators")
	}
	if _, err := ParsePath(dots); err == nil {
		t.Fatal("accepted an empty path component")
	}

	// Quoting makes the same run a valid key and exposes the reserved
	// capacity without relying on the size of a string header or timing.
	path := `"` + dots + `"`
	parts, err := ParsePath(path)
	if err != nil || len(parts) != 1 || parts[0] != dots {
		t.Fatalf("quoted dots: got %d components, err=%v", len(parts), err)
	}
	if cap(parts) > len(path)/2+1 {
		t.Fatalf("reserved %d components for a %d-byte path", cap(parts), len(path))
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=T, path_syntax_is_valid=F => TRUE
func BenchmarkParsePathSeparatorRun(b *testing.B) {
	path := strings.Repeat(".", 100000)
	if _, err := CompilePath(path); err == nil {
		b.Fatal("compiled a run of separators")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ParsePath(path)
	}
}

func checkRepeatedKeyPath(t testing.TB, path string, depth int) {
	t.Helper()
	p, err := CompilePath(path)
	if err != nil {
		t.Fatal(err)
	}
	parts := p.Parts()
	if len(parts) != depth || strings.Join(parts, ".") != path {
		t.Fatalf("compiled %d keys, want %d", len(parts), depth)
	}
	data := []byte(strings.Repeat(`{"k":`, depth) + "7" + strings.Repeat("}", depth))
	value, typ, end, err := p.Get(data)
	plain, pt, pe, e := Get(data, parts...)
	if err != nil || typ != Number || string(value) != "7" || end != len(data)-depth || e != nil || string(plain) != string(value) || pt != typ || pe != end {
		t.Fatalf("compiled and direct results = %q, %v, %d, %v and %q, %v, %d, %v", value, typ, end, err, plain, pt, pe, e)
	}
}

// Verifies: SYS-REQ-114
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=F, invalid_path_fails_compilation=T, path_syntax_is_valid=F => TRUE
func TestPathSyntaxAtQuotesAndIndexes(t *testing.T) {
	for _, tc := range []struct {
		path string
		want error
	}{
		{`$.key"name`, errMalformedPath},
		{`$."key\`, errUnterminatedKey},
		{`$."key\q"`, errMalformedPath},
		{`$.[[0]]`, errMalformedPath},
		{`$.a["key"]`, errMalformedPath},
		{`$.a[-1]`, errMalformedPath},
	} {
		if parts, err := ParsePath(tc.path); err != tc.want || parts != nil {
			t.Errorf("ParsePath(%q) = %q, %v, want no parts and %v", tc.path, parts, err, tc.want)
		}
		if _, err := CompilePath(tc.path); err != tc.want {
			t.Errorf("CompilePath(%q) = %v, want %v", tc.path, err, tc.want)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-114 [property]
// reqproof:proptest path_compiler.CompilePath, path_compiler.ParsePath, path_compiler.Parts, path_compiler.pathHintCap
// reqproof:proptest path_compiler.parseQuotedPathKey, path_compiler.parseBracketPathComponent
// reqproof:proptest path_compiler.Get, path_compiler.GetString, path_compiler.GetInt, path_compiler.Set, path_compiler.Delete, path_compiler.ArrayEach, path_compiler.EachKey
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestPropertyCompiledPaths(t *testing.T) {
	r := newRNG(jsonSeed + 56)
	for i := 0; i < 1024; i++ {
		key := []string{"a.b", "[typescript]", "雪\t", `"\\`, strings.Repeat(".[", 32)}[i%5] + strconv.Itoa(i)
		quoted, _ := json.Marshal(key)
		index := r.Intn(8)
		bracket := fmt.Sprintf("[%d]", index)
		expr := "$." + string(quoted) + bracket
		// Many separators inside one quoted key must not reserve more
		// components than a path of the same byte length could contain.
		parts, err := ParsePath(expr)
		if err != nil || len(parts) != 2 || cap(parts) > len(expr)/2+1 {
			t.Fatalf("ParsePath(%q) = %q, capacity %d, %v", expr, parts, cap(parts), err)
		}
		p, err := CompilePath(expr)
		if err != nil || !reflect.DeepEqual(p.Parts(), []string{key, bracket}) {
			t.Fatalf("CompilePath(%q) = %q, %v", expr, p.Parts(), err)
		}
		p.Parts()[0] = "unexpected alias"
		if _, err := ParsePath(expr[:len(expr)-1]); err == nil {
			t.Fatalf("accepted unterminated path %q", expr[:len(expr)-1])
		}

		// Construct the prefix, addressed slot and suffix independently.
		prefix := "{" + string(quoted) + ":[" + strings.Repeat("null,", index)
		suffix := `,false],"z":2}`
		doc := []byte(prefix + string(quoted) + suffix)
		if direct, err := GetString(doc, key, bracket); err != nil || direct != key {
			t.Fatalf("direct read of %q = %q, %v", expr, direct, err)
		}
		if got, err := p.GetString(doc); err != nil || got != key {
			t.Fatalf("GetString(%q) = %q, %v, want %q", expr, got, err, key)
		}
		n := r.Int63()
		token := strconv.FormatInt(n, 10)
		updated, err := p.Set(doc, []byte(token))
		if err != nil || string(updated) != prefix+token+suffix {
			t.Fatalf("Set(%q) = %q, %v", expr, updated, err)
		}
		if got, err := p.GetInt(updated); err != nil || got != n {
			t.Fatalf("GetInt(%q) = %d, %v, want %d", expr, got, err, n)
		}
		if got, kind, off, err := p.Get(updated); err != nil || kind != Number ||
			string(got) != token || off != len(prefix)+len(token) {
			t.Fatalf("Get(%q) = %q, %v, %d, %v", expr, got, kind, off, err)
		}
		if got := p.Delete(doc); string(got) != prefix+suffix[1:] {
			t.Fatalf("Delete(%q) = %q, want %q", expr, got, prefix+suffix[1:])
		}
		seen := 0
		err = p.EachKey(updated, func(idx int, value []byte, kind ValueType, err error) {
			if idx != 0 || string(value) != token || kind != Number || err != nil {
				t.Fatalf("EachKey(%q) = %d, %q, %v, %v", expr, idx, value, kind, err)
			}
			seen++
		})
		if err != nil || seen != 1 {
			t.Fatalf("EachKey(%q) called %d times, error %v", expr, seen, err)
		}
		seen = 0
		arrayDoc := []byte(prefix + "[" + token + "]" + suffix)
		_, err = p.ArrayEach(arrayDoc, func(value []byte, kind ValueType, _ int, err error) {
			if string(value) != token || kind != Number || err != nil {
				t.Fatalf("ArrayEach(%q) = %q, %v, %v", expr, value, kind, err)
			}
			seen++
		})
		if err != nil || seen != 1 {
			t.Fatalf("ArrayEach(%q) called %d times, error %v", expr, seen, err)
		}
	}
}

// Verifies: SYS-REQ-113 [property]
// reqproof:proptest wildcard.EachKeyWildcard, wildcard.eachKeyWildcard, wildcard.wildcardIndex, wildcard.SetWildcard, wildcard.expandWildcardPaths
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestPropertySparseWildcards(t *testing.T) {
	r := newRNG(jsonSeed + 57)
	for i := 0; i < 1024; i++ {
		// Construct two independent trees. The flattened list contains only
		// child elements of actual groups, in original array order.
		groups := make([]interface{}, r.Intn(8))
		updated := make([]interface{}, len(groups))
		var expected []int
		for j := range groups {
			switch r.Intn(4) {
			case 0:
				groups[j], updated[j] = `{"items":[99]}`, `{"items":[99]}`
			case 1:
				groups[j], updated[j] = map[string]int{"id": j}, map[string]int{"id": j}
			default:
				items := make([]int, r.Intn(5))
				after := make([]int, len(items))
				for k := range items {
					items[k] = r.Intn(10000)
					expected = append(expected, items[k])
					after[k] = -1
				}
				groups[j] = map[string][]int{"items": items}
				updated[j] = map[string][]int{"items": after}
			}
		}
		doc, _ := json.Marshal(groups)
		want, _ := json.Marshal(updated)
		path := []string{"[*]", "items", "[*]"}
		seen := 0
		err := EachKeyWildcard(doc, func(idx int, value []byte, kind ValueType, err error) {
			if err != nil || idx != seen || kind != Number || seen >= len(expected) || string(value) != strconv.Itoa(expected[seen]) {
				t.Fatalf("EachKeyWildcard(%s) = %d, %s, %v, %v, want %v", doc, idx, value, kind, err, expected)
			}
			seen++
		}, path...)
		if err != nil || seen != len(expected) {
			t.Fatalf("EachKeyWildcard(%s) emitted %d values, %v, want %v", doc, seen, err, expected)
		}
		got, err := SetWildcard(doc, []byte("-1"), path...)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("SetWildcard(%s) = %s, %v, want %s", doc, got, err, want)
		}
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

func TestCompiledPathEachKeyRoot(t *testing.T) {
	path, err := CompilePath("$")
	if err != nil {
		t.Fatal(err)
	}
	var got string
	err = path.EachKey([]byte(`{"rows":[0,""]}`), func(_ int, value []byte, _ ValueType, _ error) {
		got = string(value)
	})
	if err != nil || got != `{"rows":[0,""]}` {
		t.Fatalf("EachKey root = %q, %v; want the root object", got, err)
	}
}

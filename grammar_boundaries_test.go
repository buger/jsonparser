package jsonparser

import (
	"encoding/json"
	"testing"
)

// Verifies: SYS-REQ-112
func TestContainerLengthRejectsIncompleteMembers(t *testing.T) {
	for _, tc := range []struct {
		count func([]byte, ...string) (int, error)
		want  error
		docs  []string
	}{
		{GetArrayLen, MalformedArrayError, []string{
			`[,]`, `[}`, `[:]`, `[1,]`, `[false, "x" 1]`, `[bad,1]`,
			`[1}`, `[[{"k":"open}]]`, `[1e2.0]`,
		}},
		{GetObjectLen, MalformedObjectError, []string{
			`{"k":1,}`, `{k:1}`, `{"k" 1}`, `{"k":,}`, `{"k":}`, `{"k":]`, `{"k"::1}`,
			`{"k":"open}`, `{"k":bad,"b":2}`, `{"k":1]`, `{"k":"v" "b":2}`,
		}},
		{GetArrayLen, KeyPathNotFoundError, []string{"", " \r\n"}},
	} {
		for _, doc := range tc.docs {
			if json.Valid([]byte(doc)) {
				t.Fatalf("expected invalid JSON fixture %q", doc)
			}
			if n, err := tc.count([]byte(doc)); n != 0 || err != tc.want {
				t.Errorf("%q count = (%d, %v), want zero and %v", doc, n, err, tc.want)
			}
		}
	}
	if n, err := GetObjectLen([]byte(`{"k" : "v" , "k" : [] }`)); n != 2 || err != nil {
		t.Errorf("whitespace and duplicate names = %d, %v", n, err)
	}
}

// Verifies: SYS-REQ-112, SYS-REQ-055
func TestNumberSyntaxAfterExponent(t *testing.T) {
	for _, token := range []string{"", "1e", "1e+", "1e+2", "1e-3", "1e3.", "1E9Z"} {
		input := []byte(token)
		if got, want := validJSONNumber(input), json.Valid(input); got != want {
			t.Errorf("%q validity = %v, want %v", token, got, want)
		}
	}
}

// Verifies: SYS-REQ-114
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

// Verifies: SYS-REQ-115, SYS-REQ-061, SYS-REQ-062
func TestConfigStringBoundaries(t *testing.T) {
	strict := Config{}
	if s, err := strict.GetString([]byte(`null`)); s != "" || err != NullValueError {
		t.Errorf("null = %q, %v", s, err)
	}
	if s, err := strict.GetString([]byte(`false`)); s != "" || err == nil || err == NullValueError {
		t.Errorf("false = %q, %v", s, err)
	}
	if s, err := strict.GetString([]byte(`"\'"`)); s != "" || err != MalformedValueError {
		t.Errorf("escaped apostrophe = %q, %v", s, err)
	}
	// A high surrogate followed by a newline escape is a lone surrogate.
	// The next escape must survive and decode separately.
	if s, err := strict.GetString([]byte(`"\uD800\n"`)); s != "\uFFFD\n" || err != nil {
		t.Errorf("lone surrogate = %q, %v", s, err)
	}
	if err := strict.ObjectEach([]byte(`{'x':1}`), func([]byte, []byte, ValueType, int) error {
		t.Fatal("accepted a single-quoted key in strict mode")
		return nil
	}); err != MalformedObjectError {
		t.Errorf("single-quoted object key = %v", err)
	}
}

// Verifies: SYS-REQ-003
func TestGetUint64Null(t *testing.T) {
	if v, err := GetUint64([]byte(`{"n":null}`), "n"); v != 0 || err != NullValueError {
		t.Errorf("null uint = %d, %v", v, err)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-010, SYS-REQ-068
func TestMutationOnMalformedAncestor(t *testing.T) {
	const doc = `[{"\q":0,"x":1}]`
	data := []byte(doc)
	if _, typ, _, err := Get(data, "[0]", "x"); typ != NotExist || err != KeyPathNotFoundError {
		t.Errorf("Get across malformed key = %v, %v", typ, err)
	}
	if out, err := Set(data, []byte("2"), "[0]", "x"); out != nil || err != MalformedStringEscapeError {
		t.Errorf("Set across malformed key = %q, %v", out, err)
	}
	if out, found := DeleteFound(data, "[0]", "x"); found || string(out) != doc {
		t.Errorf("DeleteFound across malformed key = %q, %v", out, found)
	}
	if string(data) != doc {
		t.Errorf("mutated source = %q", data)
	}
	if out, err := Set([]byte(`{"a":bad}`), []byte("1"), "a", "x"); out != nil || err != UnknownValueTypeError {
		t.Errorf("Set over invalid parent = %q, %v", out, err)
	}
	if out, err := Append([]byte(`{"a":[1}`), []byte("2"), "a"); out != nil || err != MalformedArrayError {
		t.Errorf("Append on incomplete array = %q, %v", out, err)
	}
	// Do not mistake malformed key bytes for a literal key while
	// locating the name of a value selected for deletion.
	if off, err := findKeyStartConfig(Config{}, []byte(`{"\q":1}`), `\q`); off != -1 || err != KeyPathNotFoundError {
		t.Errorf("malformed escape matched at %d, error %v", off, err)
	}
	const unfinished = `{"a":{"x":1,`
	if out, found := DeleteFound([]byte(unfinished), "a", "x"); found || string(out) != unfinished {
		t.Errorf("DeleteFound in incomplete parent = %q, %v", out, found)
	}
}

// Verifies: SYS-REQ-022
func TestIndexBeyondMachineRange(t *testing.T) {
	const idx = "[18446744073709551616]"
	if _, typ, _, err := Get([]byte(`[1,2]`), idx); typ != NotExist || err != KeyPathNotFoundError {
		t.Errorf("oversized index = %v, %v", typ, err)
	}
	if v, err := GetInt([]byte(`{"[18446744073709551616]":3}`), idx); v != 3 || err != nil {
		t.Errorf("literal member = %d, %v", v, err)
	}
}

// Verifies: SYS-REQ-113
func TestSetWildcardConcreteAndInvalidTargets(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		keys []string
		want string
		err  error
	}{
		{`{"a":1}`, []string{"a"}, `{"a":2}`, nil},
		{`{"":[1]}`, []string{"", "[*]"}, `{"":[2]}`, nil},
		{`[{"x":1},{"\q":0}]`, []string{"[*]", "x"}, "", MalformedStringEscapeError},
	} {
		data := []byte(tc.doc)
		got, err := SetWildcard(data, []byte("2"), tc.keys...)
		if err != tc.err || string(got) != tc.want || string(data) != tc.doc || err != nil && got != nil {
			t.Errorf("SetWildcard(%q, %q) = %q, %v, source %q", tc.doc, tc.keys, got, err, data)
		}
	}
}

// Verifies: SYS-REQ-009
func TestSetRepairsACommaWithoutElements(t *testing.T) {
	// The comma has no preceding value, so replacing it must not leave a
	// leading comma in the recreated array.
	data := []byte("[ , \t]")
	got, err := Set(data, []byte("1"), "[0]")
	if string(got) != "[1]" || err != nil || string(data) != "[ , \t]" {
		t.Errorf("Set = %q, %v, source %q", got, err, data)
	}
}

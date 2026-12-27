package jsonparser

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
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
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=F, container_count_reports_error=T, returns_container_element_count=F => TRUE
// MCDC SYS-REQ-055: array_has_malformed_delimiter=T, returns_error_for_malformed_array_delimiter=T => TRUE
func TestNumberSyntaxAfterExponent(t *testing.T) {
	for _, token := range []string{"", "1e", "1e+", "1e+2", "1e-3", "1e3.", "1E9Z"} {
		input := []byte(token)
		if token != "" {
			doc := []byte("[0," + token + "]")
			n, err := GetArrayLen(doc)
			if json.Valid(input) {
				if n != 2 || err != nil {
					t.Fatalf("%s: count %d, %v", doc, n, err)
				}
			} else if n != 0 || err != MalformedArrayError {
				t.Fatalf("%s: count %d, %v", doc, n, err)
			}
		}
		if got, want := validJSONNumber(input), json.Valid(input); got != want {
			t.Errorf("%q validity = %v, want %v", token, got, want)
		}
	}
	// A digit after exponent whitespace starts a second value without a comma.
	calls := 0
	_, err := ArrayEach([]byte("[1e2 3]"), func(v []byte, k ValueType, off int, e error) {
		calls++
		if e != nil || string(v) != "1e2" || off != 1 || k != Number {
			t.Errorf("unexpected exponent callback %s %d %v %v", v, off, k, e)
		}
	})
	if err != MalformedArrayError || calls != 1 {
		t.Fatalf("missing separator after exponent: %d calls, %v", calls, err)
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

// Verifies: SYS-REQ-115, SYS-REQ-061, SYS-REQ-062
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
// MCDC SYS-REQ-061: raw_string_has_missing_low_surrogate=T, substitutes_replacement_for_missing_low_surrogate=T => TRUE
// MCDC SYS-REQ-062: raw_string_has_invalid_low_surrogate=T, substitutes_replacement_for_invalid_low_surrogate=T => TRUE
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
	for _, tc := range []struct{ body, want string }{{`\uD800`, "\ufffd"}, {`\uD800\uE000`, "\ufffd\ue000"}} {
		if got, err := ParseString([]byte(tc.body)); err != nil || got != tc.want {
			t.Errorf("ParseString(%q)=%q, %v", tc.body, got, err)
		}
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
func TestGetUint64Null(t *testing.T) {
	if v, err := GetUint64([]byte(`{"n":null}`), "n"); v != 0 || err != NullValueError {
		t.Errorf("null uint = %d, %v", v, err)
	}
	if v, err := GetUint64([]byte(`{"n":0}`), "n"); v != 0 || err != nil {
		t.Fatalf("numeric zero = %d, %v", v, err)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-010, SYS-REQ-068
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestMutationOnMalformedAncestor(t *testing.T) {
	const doc = `[{"\q":0,"x":1}]`
	data := []byte(doc)
	if _, typ, _, err := Get(data, "[0]", "x"); typ != NotExist || err != KeyPathNotFoundError {
		t.Errorf("Get across malformed key = %v, %v", typ, err)
	}
	if out, err := Set(data, []byte("2"), "[0]", "x"); out != nil || err != MalformedStringEscapeError {
		t.Errorf("Set across malformed key = %q, %v", out, err)
	}
	if out, found := DeleteFound(data, "[0]", "x"); found || string(out) != doc || string(data) != doc {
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
	if out, err := Set([]byte(unfinished), []byte("2"), "a", "new"); out != nil || err == nil || err == KeyPathNotFoundError {
		t.Fatalf("incomplete insertion parent: %s, %v", out, err)
	}
}

// Verifies: SYS-REQ-022, SYS-REQ-023
// MCDC SYS-REQ-022: array_index_segment_is_valid=F, path_segment_is_array_index=T, returns_invalid_array_index_not_found=T => TRUE
// MCDC SYS-REQ-023: array_index_is_out_of_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_oob_array_index_not_found=T => TRUE
func TestIndexBeyondMachineRange(t *testing.T) {
	const idx = "[18446744073709551616]"
	if v, typ, end, err := Get([]byte(`[1,2]`), idx); v != nil || end != -1 || typ != NotExist || err != KeyPathNotFoundError {
		t.Errorf("oversized index = %v, %v", typ, err)
	}
	if v, err := GetInt([]byte(`{"[18446744073709551616]":3}`), idx); v != 3 || err != nil {
		t.Errorf("literal member = %d, %v", v, err)
	}
	if v, k, end, e := Get([]byte(`[1,2]`), "[+18446744073709551616]"); v != nil || k != NotExist || end != -1 || e != KeyPathNotFoundError {
		t.Errorf("signed oversized index = %q, %v, %d, %v", v, k, end, e)
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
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
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetRepairsACommaWithoutElements(t *testing.T) {
	// With no preceding element the replacement must consume the only comma.
	// Append to a missing path creates an array through the same insertion.
	for _, tc := range []struct {
		doc, key, wantSet, wantAppend string
	}{
		{`{,}`, "x", `{"x":1}`, `{"x":[1]}`},
		{`[,]`, "[0]", `[1]`, `[[1]]`},
		{"{ , \t}", "x", `{ "x":1}`, `{ "x":[1]}`},
		{"[ , \t]", "[0]", `[1]`, `[[1]]`},
	} {
		const tail = "next record"
		storage := []byte(tc.doc + tail)
		data := storage[:len(tc.doc)]
		got, err := Set(data, []byte("1"), tc.key)
		if err != nil || string(got) != tc.wantSet || string(storage) != tc.doc+tail {
			t.Fatalf("Set(%q, 1, %q) = %q, %v, storage %q", tc.doc, tc.key, got, err, storage)
		}
		got, err = Append(data, []byte("1"), tc.key)
		if err != nil || string(got) != tc.wantAppend || string(storage) != tc.doc+tail {
			t.Fatalf("Append(%q, 1, %q) = %q, %v, storage %q", tc.doc, tc.key, got, err, storage)
		}
	}
}

// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
func TestSetRejectsRepeatedFinalSeparators(t *testing.T) {
	for _, tc := range []struct{ doc, key string }{
		{`{,,}`, "x"}, {`[,,]`, "[0]"},
		{`{"k":0, ,}`, "x"}, {`[0, ,]`, "[1]"},
	} {
		data := []byte(tc.doc)
		if out, err := Set(data, []byte("1"), tc.key); err != MalformedJsonError || out != nil || string(data) != tc.doc {
			t.Errorf("Set(%q, 1, %q) = %q, %v, source %q", tc.doc, tc.key, out, err, data)
		}
		if out, err := Append(data, []byte("1"), tc.key); err != MalformedJsonError || out != nil || string(data) != tc.doc {
			t.Errorf("Append(%q, 1, %q) = %q, %v, source %q", tc.doc, tc.key, out, err, data)
		}
	}
}

// validJSONNumber decides whether a value inside a container is a number, and
// it had no test at all: only 30% of its statements ran, and the untested ones
// are the rules that make it a JSON number rather than "something that starts
// with a digit". The cases below are the grammar from RFC 8259 section 6,
// including the ones a lenient parser would wave through.
// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestValidJSONNumber(t *testing.T) {
	valid := []string{
		"0", "-0", "1", "-1", "10", "-10", "1234567890",
		"0.5", "-0.5", "1.0", "0.0",
		"1e5", "1E5", "1e+5", "1e-5", "1.5e-10", "-1.5E+10", "0e0",
	}
	for _, s := range valid {
		if n, err := GetArrayLen([]byte("[" + s + ",null]")); n != 2 || err != nil {
			t.Errorf("number %s in array: count %d, %v", s, n, err)
		}
		if !validJSONNumber([]byte(s)) {
			t.Errorf("validJSONNumber(%q) = false, want true", s)
		}
	}

	invalid := []string{
		"-", "--1", "+1", ".5", "-.5", "1.", "1..2",
		"01", "00", "-01",
		"1e", "1e+", "1e-", "1.e5",
		"0x10", "1x", "1_000", "Infinity", "NaN",
		" 1", "1 ", "\t1",
	}
	for _, s := range invalid {
		if validJSONNumber([]byte(s)) {
			t.Errorf("validJSONNumber(%q) = true, want false", s)
		}
	}
}

// validContainerPrimitive trims trailing whitespace only, which is not
// symmetric and is easy to "fix" into something that accepts a leading space
// too. Empty and whitespace-only values are rejected rather than passed on to
// validJSONNumber, which expects at least one byte.
// Verifies: SYS-REQ-112
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestValidContainerPrimitive(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"true", true},
		{"false", true},
		{"null", true},
		{"truex", false},
		{"1", true},
		{"1.5", true},
		{"-0", true},
		{"1 ", true},
		{"1\t", true},
		{" true ", false},
		{" true", false},
		{"", false},
		{" ", false},
		{"  ", false},
	}

	for _, tc := range tests {
		if tc.want {
			if n, err := GetObjectLen([]byte(`{"v":` + tc.in + "}")); n != 1 || err != nil {
				t.Errorf("primitive %q in object: count %d, %v", tc.in, n, err)
			}
		}
		if got := validContainerPrimitive([]byte(tc.in)); got != tc.want {
			t.Errorf("validContainerPrimitive(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// Verifies: SYS-REQ-027
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=F, returns_value_type_error=F => TRUE [no-action: the 1e token returns Number at offset 7 with a nil classification error before conversion]
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=T, returns_value_type_error=T => TRUE
func TestRawNumberClassification(t *testing.T) {
	data := []byte(`{"n":1e}`)
	v, typ, end, err := Get(data, "n")
	if string(v) != "1e" || typ != Number || end != 7 || err != nil {
		t.Fatalf("raw number = %q, %v, %d, %v", v, typ, end, err)
	}
	if n, err := GetFloat(data, "n"); n != 0 || err != MalformedValueError {
		t.Fatalf("incomplete exponent converted to %v, %v", n, err)
	}
	if v, typ, end, err := Get([]byte(`{"n":truex}`), "n"); v != nil || typ != Unknown || end != 5 || err != UnknownValueTypeError {
		t.Fatalf("unknown literal = %q, %v, %d, %v", v, typ, end, err)
	}
}

// Verifies: SYS-REQ-031
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestRawMemberValidation(t *testing.T) {
	calls := 0
	err := ObjectEach([]byte(`{"a":"\q","b":1e}`), func(k, v []byte, typ ValueType, end int) error {
		calls++
		if string(k) != "a" || string(v) != `\q` || typ != String || end != 9 {
			t.Fatalf("raw member = %q, %q, %v, %d", k, v, typ, end)
		}
		if s, err := ParseString(v); s != "" || err != MalformedValueError {
			t.Fatalf("decoded invalid escape = %q, %v", s, err)
		}
		return nil
	})
	if calls != 1 || err != MalformedObjectError {
		t.Fatalf("invalid number reached visitor or lost error, calls=%d err=%v", calls, err)
	}
	if err := ObjectEach([]byte(`{"\q":1}`), func([]byte, []byte, ValueType, int) error {
		t.Fatal("visited key with invalid escape")
		return nil
	}); err != MalformedStringEscapeError {
		t.Fatalf("invalid key error = %v", err)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestCompiledEachKeyReportsTokenError(t *testing.T) {
	path, err := CompilePath("$.a")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = path.EachKey([]byte(`{"a":"unfinished`), func(i int, v []byte, typ ValueType, err error) {
		calls++
		if i != 0 || v != nil || typ != String || err != MalformedStringError {
			t.Fatalf("callback = %d, %q, %v, %v", i, v, typ, err)
		}
	})
	if err != nil || calls != 1 {
		t.Fatalf("compiled traversal = %d calls, %v", calls, err)
	}
}

// WriteToBuffer is a helper used in SYS-REQ-009. Its result is the source size.
// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestWriteToBufferShortDestination(t *testing.T) {
	// Set sizes the buffer before writing a quoted member. An advance by
	// the wrong length would move the following colon or value.
	if got, err := Set([]byte(`{"y":0}`), []byte("1"), `a"b`); err != nil || string(got) != `{"y":0,"a\"b":1}` {
		t.Fatalf("insert = %s, %v", got, err)
	}
	buf := []byte("xyz")
	if n := WriteToBuffer(buf[:1], "ab"); n != 2 || string(buf) != "ayz" {
		t.Fatalf("short copy = %d, %q", n, buf)
	}
	if n := WriteToBuffer(nil, "ab"); n != 2 {
		t.Fatalf("empty destination returned %d", n)
	}
}

// The string value retains escapes even when iteration reaches the closing brace.
// Verifies: SYS-REQ-031
// MCDC SYS-REQ-031: addressed_object_is_well_formed=T, malformed_object_input_returns_error=F => TRUE
func TestRawMemberDecodingIsSeparate(t *testing.T) {
	data := []byte(`{"a":"\q"}`)
	calls := 0
	err := ObjectEach(data, func(k, v []byte, typ ValueType, end int) error {
		calls++
		if string(k) != "a" || string(v) != `\q` || typ != String || end != 9 {
			t.Fatalf("member = %q %q %v %d", k, v, typ, end)
		}
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
	if text, err := GetString(data, "a"); text != "" || err != MalformedValueError {
		t.Fatalf("GetString = %q, %v", text, err)
	}
}

// Verifies: SYS-REQ-051
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
func TestValueScannerStopsBeforeSibling(t *testing.T) {
	if v, err := Set([]byte(`{"a":[1`), []byte("0"), "a"); err != MalformedArrayError || v != nil {
		t.Fatalf("truncated array edit = %s, %v", v, err)
	}
	for data, want := range map[string]int{`["]"],7`: 5, `{"k":"}"},7`: 9, `[{]`: -1, `{[}`: -1} {
		if n := mutationEnd(DefaultConfig, []byte(data)); n != want {
			t.Errorf("mutationEnd(%s) = %d, want %d", data, n, want)
		}
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestBracketNamedMemberTraversal(t *testing.T) {
	calls := 0
	offset := EachKey([]byte(`{"[tag]":3}`), func(idx int, v []byte, typ ValueType, err error) {
		calls++
		if idx != 0 || string(v) != "3" || typ != Number || err != nil {
			t.Fatalf("member = %d %q %v %v", idx, v, typ, err)
		}
	}, []string{"[tag]"}, []string{"absent"})
	if offset != -1 {
		t.Fatalf("missing request offset = %d", offset)
	}
	if calls != 1 {
		t.Fatalf("callbacks = %d", calls)
	}
}

// Verifies: SYS-REQ-037, SYS-REQ-038
// MCDC SYS-REQ-037: raw_float_token_is_well_formed=F, returns_parsefloat_error=T => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=T, returns_parsestring_error=F => TRUE
func TestTokenConversionBackends(t *testing.T) {
	if n, err := ParseFloat([]byte("1e")); n != 0 || err != MalformedValueError {
		t.Fatalf("ParseFloat exponent = %v, %v", n, err)
	}
	prefix := strings.Repeat("x", unescapeStackBufSize+1)
	if v, err := ParseString([]byte(prefix + `\n`)); err != nil || v != prefix+"\n" {
		t.Fatalf("long string = %q, %v", v, err)
	}
	for _, s := range []string{"", "1e", "1e9999"} {
		b := []byte(s)
		if _, err := parseFloat(&b); err == nil {
			t.Errorf("accepted %q", s)
		} else if _, ok := err.(*strconv.NumError); !ok {
			t.Errorf("parseFloat(%q) error type %T", s, err)
		}
	}
}

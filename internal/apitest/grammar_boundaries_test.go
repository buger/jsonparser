package apitest

import (
	"encoding/json"
	"testing"

	jp "github.com/buger/jsonparser"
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
		{jp.GetArrayLen, jp.MalformedArrayError, []string{
			`[,]`, `[}`, `[:]`, `[1,]`, `[false, "x" 1]`, `[bad,1]`,
			`[1}`, `[[{"k":"open}]]`, `[1e2.0]`,
		}},
		{jp.GetObjectLen, jp.MalformedObjectError, []string{
			`{"k":1,}`, `{k:1}`, `{"k" 1}`, `{"k":,}`, `{"k":}`, `{"k":]`, `{"k"::1}`,
			`{"k":"open}`, `{"k":bad,"b":2}`, `{"k":1]`, `{"k":"v" "b":2}`,
		}},
		{jp.GetArrayLen, jp.KeyPathNotFoundError, []string{"", " \r\n"}},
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
	if n, err := jp.GetObjectLen([]byte(`{"k" : "v" , "k" : [] }`)); n != 2 || err != nil {
		t.Errorf("whitespace and duplicate names = %d, %v", n, err)
	}
}

// Verifies: SYS-REQ-115, SYS-REQ-061, SYS-REQ-062
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=F, string_extension_is_rejected=T, string_extension_permitted=F => TRUE
// MCDC SYS-REQ-061: raw_string_has_missing_low_surrogate=T, substitutes_replacement_for_missing_low_surrogate=T => TRUE
// MCDC SYS-REQ-062: raw_string_has_invalid_low_surrogate=T, substitutes_replacement_for_invalid_low_surrogate=T => TRUE
func TestConfigStringBoundaries(t *testing.T) {
	strict := jp.Config{}
	if s, err := strict.GetString([]byte(`null`)); s != "" || err != jp.NullValueError {
		t.Errorf("null = %q, %v", s, err)
	}
	if s, err := strict.GetString([]byte(`false`)); s != "" || err == nil || err == jp.NullValueError {
		t.Errorf("false = %q, %v", s, err)
	}
	if s, err := strict.GetString([]byte(`"\'"`)); s != "" || err != jp.MalformedValueError {
		t.Errorf("escaped apostrophe = %q, %v", s, err)
	}
	// A high surrogate followed by a newline escape is a lone surrogate.
	// The next escape must survive and decode separately.
	if s, err := strict.GetString([]byte(`"\uD800\n"`)); s != "\uFFFD\n" || err != nil {
		t.Errorf("lone surrogate = %q, %v", s, err)
	}
	if err := strict.ObjectEach([]byte(`{'x':1}`), func([]byte, []byte, jp.ValueType, int) error {
		t.Fatal("accepted a single-quoted key in strict mode")
		return nil
	}); err != jp.MalformedObjectError {
		t.Errorf("single-quoted object key = %v", err)
	}
	for _, tc := range []struct{ body, want string }{{`\uD800`, "\ufffd"}, {`\uD800\uE000`, "\ufffd\ue000"}} {
		if got, err := jp.ParseString([]byte(tc.body)); err != nil || got != tc.want {
			t.Errorf("ParseString(%q)=%q, %v", tc.body, got, err)
		}
	}
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
func TestGetUint64Null(t *testing.T) {
	if v, err := jp.GetUint64([]byte(`{"n":null}`), "n"); v != 0 || err != jp.NullValueError {
		t.Errorf("null uint = %d, %v", v, err)
	}
	if v, err := jp.GetUint64([]byte(`{"n":0}`), "n"); v != 0 || err != nil {
		t.Fatalf("numeric zero = %d, %v", v, err)
	}
}

// Verifies: SYS-REQ-022, SYS-REQ-023
// MCDC SYS-REQ-022: array_index_segment_is_valid=F, path_segment_is_array_index=T, returns_invalid_array_index_not_found=T => TRUE
// MCDC SYS-REQ-023: array_index_is_out_of_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_oob_array_index_not_found=T => TRUE
func TestIndexBeyondMachineRange(t *testing.T) {
	const idx = "[18446744073709551616]"
	if v, typ, end, err := jp.Get([]byte(`[1,2]`), idx); v != nil || end != -1 || typ != jp.NotExist || err != jp.KeyPathNotFoundError {
		t.Errorf("oversized index = %v, %v", typ, err)
	}
	if v, err := jp.GetInt([]byte(`{"[18446744073709551616]":3}`), idx); v != 3 || err != nil {
		t.Errorf("literal member = %d, %v", v, err)
	}
	if v, k, end, e := jp.Get([]byte(`[1,2]`), "[+18446744073709551616]"); v != nil || k != jp.NotExist || end != -1 || e != jp.KeyPathNotFoundError {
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
		{`[{"x":1},{"\q":0}]`, []string{"[*]", "x"}, "", jp.MalformedStringEscapeError},
	} {
		data := []byte(tc.doc)
		got, err := jp.SetWildcard(data, []byte("2"), tc.keys...)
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
		got, err := jp.Set(data, []byte("1"), tc.key)
		if err != nil || string(got) != tc.wantSet || string(storage) != tc.doc+tail {
			t.Fatalf("Set(%q, 1, %q) = %q, %v, storage %q", tc.doc, tc.key, got, err, storage)
		}
		got, err = jp.Append(data, []byte("1"), tc.key)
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
		if out, err := jp.Set(data, []byte("1"), tc.key); err != jp.MalformedJsonError || out != nil || string(data) != tc.doc {
			t.Errorf("Set(%q, 1, %q) = %q, %v, source %q", tc.doc, tc.key, out, err, data)
		}
		if out, err := jp.Append(data, []byte("1"), tc.key); err != jp.MalformedJsonError || out != nil || string(data) != tc.doc {
			t.Errorf("Append(%q, 1, %q) = %q, %v, source %q", tc.doc, tc.key, out, err, data)
		}
	}
}

// Verifies: SYS-REQ-027
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=F, returns_value_type_error=F => TRUE [no-action: the 1e token returns Number at offset 7 with a nil classification error before conversion]
// MCDC SYS-REQ-027: addressed_token_shape_is_invalid=T, returns_value_type_error=T => TRUE
func TestRawNumberClassification(t *testing.T) {
	data := []byte(`{"n":1e}`)
	v, typ, end, err := jp.Get(data, "n")
	if string(v) != "1e" || typ != jp.Number || end != 7 || err != nil {
		t.Fatalf("raw number = %q, %v, %d, %v", v, typ, end, err)
	}
	if n, err := jp.GetFloat(data, "n"); n != 0 || err != jp.MalformedValueError {
		t.Fatalf("incomplete exponent converted to %v, %v", n, err)
	}
	if v, typ, end, err := jp.Get([]byte(`{"n":truex}`), "n"); v != nil || typ != jp.Unknown || end != 5 || err != jp.UnknownValueTypeError {
		t.Fatalf("unknown literal = %q, %v, %d, %v", v, typ, end, err)
	}
}

// Verifies: SYS-REQ-031
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
func TestRawMemberValidation(t *testing.T) {
	calls := 0
	err := jp.ObjectEach([]byte(`{"a":"\q","b":1e}`), func(k, v []byte, typ jp.ValueType, end int) error {
		calls++
		if string(k) != "a" || string(v) != `\q` || typ != jp.String || end != 9 {
			t.Fatalf("raw member = %q, %q, %v, %d", k, v, typ, end)
		}
		if s, err := jp.ParseString(v); s != "" || err != jp.MalformedValueError {
			t.Fatalf("decoded invalid escape = %q, %v", s, err)
		}
		return nil
	})
	if calls != 1 || err != jp.MalformedObjectError {
		t.Fatalf("invalid number reached visitor or lost error, calls=%d err=%v", calls, err)
	}
	if err := jp.ObjectEach([]byte(`{"\q":1}`), func([]byte, []byte, jp.ValueType, int) error {
		t.Fatal("visited key with invalid escape")
		return nil
	}); err != jp.MalformedStringEscapeError {
		t.Fatalf("invalid key error = %v", err)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestCompiledEachKeyReportsTokenError(t *testing.T) {
	path, err := jp.CompilePath("$.a")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	err = path.EachKey([]byte(`{"a":"unfinished`), func(i int, v []byte, typ jp.ValueType, err error) {
		calls++
		if i != 0 || v != nil || typ != jp.String || err != jp.MalformedStringError {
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
	if got, err := jp.Set([]byte(`{"y":0}`), []byte("1"), `a"b`); err != nil || string(got) != `{"y":0,"a\"b":1}` {
		t.Fatalf("insert = %s, %v", got, err)
	}
	buf := []byte("xyz")
	if n := jp.WriteToBuffer(buf[:1], "ab"); n != 2 || string(buf) != "ayz" {
		t.Fatalf("short copy = %d, %q", n, buf)
	}
	if n := jp.WriteToBuffer(nil, "ab"); n != 2 {
		t.Fatalf("empty destination returned %d", n)
	}
}

// The string value retains escapes even when iteration reaches the closing brace.
// Verifies: SYS-REQ-031
// MCDC SYS-REQ-031: addressed_object_is_well_formed=T, malformed_object_input_returns_error=F => TRUE
func TestRawMemberDecodingIsSeparate(t *testing.T) {
	data := []byte(`{"a":"\q"}`)
	calls := 0
	err := jp.ObjectEach(data, func(k, v []byte, typ jp.ValueType, end int) error {
		calls++
		if string(k) != "a" || string(v) != `\q` || typ != jp.String || end != 9 {
			t.Fatalf("member = %q %q %v %d", k, v, typ, end)
		}
		return nil
	})
	if err != nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
	if text, err := jp.GetString(data, "a"); text != "" || err != jp.MalformedValueError {
		t.Fatalf("GetString = %q, %v", text, err)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestBracketNamedMemberTraversal(t *testing.T) {
	calls := 0
	offset := jp.EachKey([]byte(`{"[tag]":3}`), func(idx int, v []byte, typ jp.ValueType, err error) {
		calls++
		if idx != 0 || string(v) != "3" || typ != jp.Number || err != nil {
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

// Verifies: SYS-REQ-009
// SYS-REQ-009:boundary:nominal
// SYS-REQ-009:nested_mutation:nominal
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetAppendsOneNestedElementAtBoundary(t *testing.T) {
	input := []byte(`{"rows":[{"id":1}],"keep":"yes"}`)
	got, err := jp.Set(input, []byte("2"), "rows", "[1]", "id")
	if err != nil || string(got) != `{"rows":[{"id":1},{"id":2}],"keep":"yes"}` {
		t.Fatalf("append at length: %s, %v", got, err)
	}
}

// Verifies: SYS-REQ-029
// SYS-REQ-029:non_array_root_no_callback:nominal
// MCDC SYS-REQ-029: array_each_emits_no_callbacks=T, array_each_has_non_array_root=T, array_each_returns_required_error=T, array_each_target_unusable=T => TRUE
func TestArrayEachDistinguishesRootKind(t *testing.T) {
	calls := 0
	visit := func(value []byte, kind jp.ValueType, offset int, err error) {
		calls++
		if string(value) != `\u0061` || kind != jp.String || err != nil {
			t.Errorf("unexpected array element %q, %v, %v", value, kind, err)
		}
	}
	if _, err := jp.ArrayEach([]byte(`"\u0061"`), visit); err != jp.MalformedArrayError || calls != 0 {
		t.Fatalf("string root: %d callbacks, %v", calls, err)
	}
	if _, err := jp.ArrayEach([]byte(`["\u0061"]`), visit); err != nil || calls != 1 {
		t.Fatalf("array root: %d callbacks, %v", calls, err)
	}
}

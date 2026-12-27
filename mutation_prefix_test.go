package jsonparser

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-048, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestEditRequiresMemberBoundary(t *testing.T) {
	// The prefix can also be complete while the selected member itself
	// ends inside its value or before the required separator.
	checkScopedDeletion(t, `{"ok":`, `{"ok":`, false, "ok", "nested")
	for _, doc := range []string{`{"ok":[1`, `{"ok":[1] "next":2}`} {
		checkScopedDeletion(t, doc, doc, false, "ok")
	}
	if out, err := Set([]byte(`{"ok":`), []byte("2"), "ok"); err == nil || err == KeyPathNotFoundError || out != nil {
		t.Fatalf("missing member value produced %q, %v", out, err)
	}
	for _, doc := range []string{
		`{"bad":"ok":[1]}`, `{"bad":true{},"ok":[1]}`, `{"bad":true"foo","ok":[1]}`,
		`{"bad":'x',"ok":[1]}`, `{"bad":[1 2],"ok":[1]}`,
		`{"bad":1:2,"ok":[1]}`, `junk {"ok":[1]}`, `{"bad":01,"ok":[1]}`,
		`{"bad":{"x":1,},"ok":[1]}`, `{"bad":"x""y","ok":[1]}`,
		`{"bad":{},,"ok":[1]}`, `{"bad":{}"fake","ok":[1]}`, `{"bad":1,"x" "abc","ok":[1]}`,
		`{"bad":{"x":1} "ok":[1]}`, `{"bad":1 "ok":[1]}`,
		`{"bad":,"ok":[1]}`, `{"bad":truX,"ok":[1]}`,
		`}{{"ok":[1]}}`, `{"bad":  , "ok":[1]}`,
	} {
		data := []byte(doc)
		if out, err := Set(data, []byte("2"), "ok"); err == nil || out != nil {
			t.Errorf("Set(%s) = %q, %v", doc, out, err)
		}
		if out, err := Append(data, []byte("2"), "ok"); err == nil || out != nil {
			t.Errorf("Append(%s) = %q, %v", doc, out, err)
		}
		if out, found := DeleteFound(data, "ok"); found || string(out) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%s) = %q,%t", doc, out, found)
		}
	}
}

// Verifies: SYS-REQ-035, SYS-REQ-048, SYS-REQ-056
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteRequiresClosedParent(t *testing.T) {
	for _, doc := range []string{`{"a"  `, `{"a":1`, `{"a":[1`, `{"a":1,`, `{"a":1,"b":]}`, `{"a":1, "b":[}`} {
		checkScopedDeletion(t, doc, doc, false, "a")
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-051, SYS-REQ-068
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestMissingLeafChecksAncestorDelimiters(t *testing.T) {
	for _, doc := range []string{`{"a":{"b":{}, "x":]}}`, `{"a":{"b":1,"x":[}}`, `{"a":{"b":{}`} {
		if out, err := Set([]byte(doc), []byte("2"), "a", "b", "c"); err == nil || err == KeyPathNotFoundError || out != nil {
			t.Errorf("Set(%s)=%q,%v", doc, out, err)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-115 [property]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
// reqproof:proptest parser.mutationPrefix
func TestEditAfterCompleteSibling(t *testing.T) {
	// An extension in the preceding sibling requires the matching option.
	const quoted = `{"a":'x',"b":2}`
	checkScopedDeletion(t, quoted, quoted, false, "b")
	c := Config{AllowSingleQuotes: true}
	if got, err := c.Set([]byte(quoted), []byte("3"), "b"); err != nil || string(got) != `{"a":'x',"b":3}` {
		t.Fatalf("edit after single quotes returned %q, %v", got, err)
	} else if s, err := c.GetString(got, "a"); err != nil || s != "x" {
		t.Fatalf("edited sibling returned %q, %v", s, err)
	}
	for _, prev := range []string{"false", "true", "null", "-1.23e+1", "0", `"}" `, `[]`, `{"a":[{}]}`} {
		for i := 0; i < 16; i++ {
			pad := strings.Repeat(" \r\n\t", i)
			prefix := `{"a":` + pad + prev + pad + "," + pad
			doc := prefix + `"b":2}`
			if got, err := Set([]byte(doc), []byte("3"), "b"); err != nil || string(got) != prefix+`"b":3}` {
				t.Fatalf("Set(%s)=%s,%v", doc, got, err)
			}
			if _, found := DeleteFound([]byte(doc), "b"); !found {
				t.Fatalf("DeleteFound(%s) failed", doc)
			}
		}
	}
}

// Verifies: SYS-REQ-035, SYS-REQ-056
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestEmptyMutationBoundary(t *testing.T) {
	const open = `{"a":[`
	checkScopedDeletion(t, open, open, false, "a")
	for _, prefix := range []string{",", " \t, ", "{", "true", `{"a"`} {
		if mutationPrefix(DefaultConfig, []byte(prefix), beforeValue) {
			t.Errorf("accepted empty prefix %q", prefix)
		}
	}
	if mutationEnd(DefaultConfig, nil) != -1 {
		t.Fatal("empty input has no composite end")
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-051, SYS-REQ-068, SYS-REQ-115, SYS-REQ-118 [property]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=F, append_target_damaged=F => TRUE
// reqproof:proptest parser.mutationPrefix
func TestMutationGrammar(t *testing.T) {
	for _, raw := range []string{
		"", " ", "null", "1 ", "1 2", "0.", "1e+1", "[]", "{}", "[,]", "[1,", "[1,]", "[0}", "[[]", "{1:2}",
		`["a","b"]`, `"unterminated`, `{"a"}`, `{"a":[1,2],"b":false}`, `{"a":"\u0041"}`, `{"a":"\q"}`,
		`{"a":{} "b":1}`, `{"a":{},"b":1}`, `{"a":[{},{}]}`, `{"a":1,}`, `{"a":[t]}`, `{'a':'b'}`,
		strings.Repeat("[", 512) + strings.Repeat("]", 512),
	} {
		data := []byte(raw)
		want := json.Valid(data)
		if got := mutationPrefix(DefaultConfig, data, afterValue); got != want {
			t.Errorf("complete %q = %v, want %v", raw, got, want)
		}
		if got, err := Append(data, []byte("2")); (err == nil) != (want && raw[0] == '[') || err == nil && !json.Valid(got) {
			t.Errorf("Append(%q)=%q, %v", raw, got, err)
		}
	}
	if !mutationPrefix(Lenient, []byte(`{'a':'x\q'}`), afterValue) {
		t.Error("lenient grammar rejected configured quotes and escapes")
	}
	if s, err := Lenient.GetString([]byte(`{'a':'x\q'}`), "a"); err != nil || s != "xq" {
		t.Fatalf("lenient string = %q, %v", s, err)
	}
	checkArrayExtension(t, `["a","b"]`, `["a","b",2]`)
	if out, err := Set([]byte(`{"a":[1,2`), []byte("2"), "new"); err == nil || err == KeyPathNotFoundError || out != nil {
		t.Fatalf("inserted after an incomplete array: %q, %v", out, err)
	}
	for _, doc := range []string{`{"a":true{}}`, `{"a":1 2}`, `{"a":1,,}`, `{"a":false,"b"}`, `{"a":[1 2]}`} {
		if out, err := Set([]byte(doc), []byte("2"), "new"); err == nil || out != nil {
			t.Errorf("inserted after malformed sibling %q -> %q, %v", doc, out, err)
		}
	}
	if mutationPrefix(DefaultConfig, []byte("true"), beforeInsertion) {
		t.Error("scalar is not an open parent")
	}
}

// Preserve spare capacity as well as the source bytes on successful edits.
func checkArrayExtension(t *testing.T, doc, want string, keys ...string) {
	t.Helper()
	backing := []byte(doc + "spare")
	out, err := Append(backing[:len(doc)], []byte("2"), keys...)
	if err != nil || string(out) != want || string(backing) != doc+"spare" {
		t.Fatalf("Append(%q) returned %q, %v, backing %q", doc, out, err, backing)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-118
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=F, append_target_damaged=F => TRUE
func TestEditStaysInFirstRoot(t *testing.T) {
	checkArrayExtension(t, `{"a":{"ok":[1]}}{"a":{"ok":[3]}}`, `{"a":{"ok":[1,2]}}{"a":{"ok":[3]}}`, "a", "ok")
	if got, err := Set([]byte(`{"a":{"ok":[1]}}{"a":{"ok":[3]}}`), []byte("2"), "a", "ok"); err != nil || string(got) != `{"a":{"ok":2}}{"a":{"ok":[3]}}` {
		t.Fatalf("first-root replacement = %q, %v", got, err)
	}
	for _, doc := range []string{`{"a":1}{{"ok":[1]}}`, `123{"a":{"ok":[1]}}`, `"str"{"a":{"ok":[1]}}`, `{"a":{"bad","ok":[1]}}`, `{"a":{:"ok":[1]}}`} {
		data := []byte(doc)
		path := []string{"a", "ok"}
		if out, err := Set(data, []byte("2"), path...); err == nil || out != nil {
			t.Errorf("Set(%s) = %q, %v", doc, out, err)
		}
		if out, err := Append(data, []byte("2"), path...); err == nil || out != nil {
			t.Errorf("Append(%s) = %q, %v", doc, out, err)
		}
		checkScopedDeletion(t, doc, doc, false, path...)
		if out, found := DeleteFound(data, path...); found || string(out) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%s) = %q, %t", doc, out, found)
		}
	}
}

// Verifies: SYS-REQ-035, SYS-REQ-048, SYS-REQ-050, SYS-REQ-056
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
// MCDC SYS-REQ-050: delete_array_input_is_truncated=T, delete_completes_without_panic_on_truncated_array=T, delete_returns_original_input_on_truncated_array=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteRequiresEveryEnclosingClose(t *testing.T) {
	for _, tc := range []struct {
		doc, key string
	}{
		{`{"outer":{"a":1}`, "a"},
		{`{"outer":{"a":1]`, "a"},
		{`{"outer":{"a":1}]`, "a"},
		{`{"outer":{"a":1},"b":[}`, "a"},
		{" \t" + `{"outer":[1,2]`, "[0]"},
		{`{"outer":[1,2]]`, "[0]"},
	} {
		data := []byte(tc.doc)
		got, found := DeleteFound(data, "outer", tc.key)
		if found || string(got) != tc.doc || string(data) != tc.doc {
			t.Errorf("DeleteFound(%s)=%q,%v", tc.doc, got, found)
		}
		if out := Delete(data, "outer", tc.key); string(out) != tc.doc {
			t.Errorf("Delete(%s)=%q", tc.doc, out)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-118 [property]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=F, append_target_damaged=F => TRUE
// reqproof:proptest parser.mutationPrefix
func TestControlBytesCannotAuthorizeEdits(t *testing.T) {
	for b := byte(0); b < 32; b++ {
		// Escaping that same byte makes the element valid for append.
		quoted := string(Escape(string(b)))
		checkArrayExtension(t, "["+quoted+"]", "["+quoted+",2]")
		for _, n := range []int{0, 7, 8, 16} {
			text := `"` + strings.Repeat("x", n) + string(b) + `y"`
			array := []byte("[" + text + "]")
			if json.Valid(array) || mutationPrefix(DefaultConfig, array, afterValue) {
				t.Fatalf("accepted raw control in %q", array)
			}
			if out, err := Append(array, []byte("2")); err != MalformedArrayError || out != nil {
				t.Fatalf("Append(%q) = %q, %v", array, out, err)
			}
			doc := `{"bad":` + text + `,"ok":[1]}`
			data := []byte(doc)
			checkScopedDeletion(t, doc, doc, false, "ok")
			if out, err := Set(data, []byte("2"), "missing"); err == nil || err == KeyPathNotFoundError || out != nil {
				t.Fatalf("created missing path through raw control in %q: %q, %v", doc, out, err)
			}
			if out, err := Set(data, []byte("2"), "ok"); err == nil || out != nil {
				t.Fatalf("Set(%q) = %q, %v", doc, out, err)
			}
			if out, found := DeleteFound(data, "ok"); found || string(out) != doc {
				t.Fatalf("DeleteFound(%q) = %q, %v", doc, out, found)
			}
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-110, SYS-REQ-051, SYS-REQ-068
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestAppendRequiresClosedArray(t *testing.T) {
	// Set must also locate the closing delimiter of an indexed array.
	if out, err := Set([]byte(`[[1]`), []byte("2"), "[0]"); out != nil || err != MalformedArrayError {
		t.Fatalf("Set through unfinished array: %q, %v", out, err)
	}
	if out, err := Set([]byte(`[[1]]`), []byte("2"), "[0]", "[1]"); err != nil || string(out) != "[[1,2]]" {
		t.Fatalf("Set at end of closed array: %q, %v", out, err)
	}
	for _, tc := range []struct {
		input string
		path  []string
	}{
		{`[{"a":]},1`, nil}, {`{"items":[{"a":]},1`, []string{"items"}},
		{`[[1]`, []string{"[0]"}}, {`[[1],{"a":[}]`, []string{"[0]"}},
		{`[1,  ]`, nil}, {`{"items":[1,]}`, []string{"items"}},
	} {
		data := []byte(tc.input)
		got, err := Append(data, []byte("2"), tc.path...)
		if err != MalformedArrayError || got != nil || string(data) != tc.input {
			t.Errorf("Append(%q, %q) returned %q, %v and left %q", tc.input, tc.path, got, err, data)
		}
	}
	// A local replacement still works before a later incomplete member.
	if got, err := Append([]byte(`{"a":["]"],"b":`), []byte("2"), "a"); err != nil || string(got) != `{"a":["]",2],"b":` {
		t.Fatalf("quoted bracket and suffix: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-110
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestInsertionReusesTrailingComma(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		path []string
		want string
	}{
		{`{"k":1,}`, []string{"b"}, `{"k":1,"b":2}`},
		{`{"a":{"k":1, }}`, []string{"a", "b"}, `{"a":{"k":1,"b":2}}`},
		{`{"a":[1, ]}`, []string{"a", "[2]"}, `{"a":[1,2]}`},
		{`{"a":[ , ]}`, []string{"a", "[2]"}, `{"a":[2]}`},
		{`{"a":{ , }}`, []string{"a", "b"}, `{"a":{"b":2}}`},
	} {
		got, err := Set([]byte(tc.doc), []byte("2"), tc.path...)
		if err != nil || string(got) != tc.want {
			t.Errorf("Set(%s)=%s, %v, want %s", tc.doc, got, err, tc.want)
		}
		got, err = Append([]byte(tc.doc), []byte("2"), tc.path...)
		want := strings.Replace(tc.want, "2", "[2]", 1)
		if err != nil || string(got) != want {
			t.Errorf("Append(%s)=%s, %v, want %s", tc.doc, got, err, want)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-110, SYS-REQ-111
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
// MCDC SYS-REQ-111: completes_without_panic_on_empty_key_component=T, handles_empty_member_in_context=T, path_component_is_empty_string=T => TRUE
func TestInsertionShapeFollowsFirstSelector(t *testing.T) {
	for _, tc := range []struct{ selector, want string }{
		{"[4]", `[{"v":2}]`},
		{"", `{"":{"v":2}}`},
	} {
		got, err := Set([]byte("{}"), []byte("2"), tc.selector, "v")
		if err != nil || string(got) != tc.want {
			t.Fatalf("Set selector %q produced %s, %v", tc.selector, got, err)
		}
	}
	// When building a new subtree an array selector takes precedence
	// over the enclosing object hint. Check the exact allocation too.
	for _, tc := range []struct {
		key    string
		object bool
		want   string
	}{
		{"[4]", true, `[{"v":2}]`},
		{"x", true, `{"x":{"v":2}}`},
		{"x", false, `"x":{"v":2}`},
	} {
		keys := []string{tc.key, "v"}
		size := calcAllocateSpace(keys, []byte("2"), false, tc.object)
		got := createInsertComponent(keys, []byte("2"), false, tc.object)
		if size != len(tc.want) || string(got) != tc.want {
			t.Errorf("selector %s object %v allocated %d and wrote %s", tc.key, tc.object, size, got)
		}
	}
}

// Verifies: SYS-REQ-048, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068
// MCDC SYS-REQ-048: delete_completes_without_panic_on_truncated_value=T, delete_input_is_truncated_at_value_boundary=T, delete_returns_original_input_on_truncated_value=T => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestEditsRejectCrossedObjectDelimiters(t *testing.T) {
	const crossed = `{"items":1]`
	if out, found := DeleteFound([]byte(crossed), "items"); found || string(out) != crossed {
		t.Fatalf("deleted value before wrong close: %q, %v", out, found)
	}
	const doc = `{"items":{"x":]}}`
	if got, err := Set([]byte(doc), []byte("1"), "items"); got != nil || err != MalformedObjectError {
		t.Errorf("replaced damaged object with %q, %v", got, err)
	}
	if got, found := DeleteFound([]byte(doc), "items"); found || string(got) != doc {
		t.Errorf("deleted damaged object with %q, %v", got, found)
	}
	if got, err := Set([]byte(`{"x":]}`), []byte("1"), "y"); got != nil || err != MalformedObjectError {
		t.Errorf("extended damaged root with %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestMutationChecksSkippedPrefix(t *testing.T) {
	// A broken sibling also invalidates the containing array, even when
	// the selected item itself is complete.
	const arr = `[{"bad":[},2]`
	if out, found := DeleteFound([]byte(arr), "[1]"); found || string(out) != arr {
		t.Fatalf("deleted through broken sibling: %q, %v", out, found)
	}
	if out, err := Set([]byte(arr), []byte("9"), "[2]"); out != nil || err != MalformedArrayError {
		t.Fatalf("inserted into broken array: %q, %v", out, err)
	}
	for _, prefix := range []string{`{"bad":{"x":[},`, `{"bad":{"x":]},`, `{"bad":],`, `{"bad":[},`, `}{`, `{"bad":[1]},`} {
		doc := prefix + `"ok":[1]}`
		data := []byte(doc)
		if got, err := Set(data, []byte("2"), "ok"); got != nil || err == nil {
			t.Errorf("Set(%s)=%s, %v", doc, got, err)
		}
		if got, err := Append(data, []byte("2"), "ok"); got != nil || err == nil {
			t.Errorf("Append(%s)=%s, %v", doc, got, err)
		}
		if got, found := DeleteFound(data, "ok"); found || string(got) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%s)=%s, %v", doc, got, found)
		}
	}
}

// Verifies: SYS-REQ-051, SYS-REQ-056, SYS-REQ-068, SYS-REQ-115 [property]
// reqproof:proptest parser.mutationEnd
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestMutationEndAtEveryDepth(t *testing.T) {
	for _, quote := range []string{`"`, "'"} {
		cfg := Config{AllowSingleQuotes: quote == "'"}
		if quote == "'" {
			if got, err := cfg.GetString([]byte("'[}]'")); got != "[}]" || err != nil {
				t.Fatalf("configured quote: %q, %v", got, err)
			}
			if _, err := GetString([]byte("'[}]'")); err == nil {
				t.Fatal("default accepted single quotes")
			}
		}
		doc := quote + `[}\` + quote + `]{` + quote
		for depth := 0; depth < 48; depth++ {
			if depth%2 == 0 {
				doc = "[" + doc + "]"
			} else {
				doc = `{"x":` + doc + "}"
			}
			partial := `{"v":` + doc[:len(doc)-1]
			if got, err := cfg.Set([]byte(partial), []byte("0"), "v"); got != nil || err == nil {
				t.Fatalf("depth %d replaced incomplete value: %q, %v", depth, got, err)
			}
			if got, err := cfg.Set([]byte(partial), []byte("0"), "v", "missing"); got != nil || err == nil {
				t.Fatalf("depth %d inserted into incomplete parent: %q, %v", depth, got, err)
			}
			if got := cfg.Delete([]byte(partial), "v"); string(got) != partial {
				t.Fatalf("depth %d deleted incomplete value: %q", depth, got)
			}
			if got := mutationEnd(cfg, []byte(doc+",42")); got != len(doc) {
				t.Fatalf("depth %d end=%d for %s", depth, got, doc)
			}
			for _, end := range []string{"", "]", "}"} {
				if end != doc[len(doc)-1:] && mutationEnd(cfg, []byte(doc[:len(doc)-1]+end)) != -1 {
					t.Fatalf("depth %d accepted %q instead of %q", depth, end, doc[len(doc)-1:])
				}
			}
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-051, SYS-REQ-056
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestMutationStopsAtDamagedDuplicate(t *testing.T) {
	const doc = `{"x":{"bad":]},"x":{"ok":[1]}}`
	if out, found := DeleteFound([]byte(doc), "x"); found || string(out) != doc {
		t.Fatalf("removed damaged duplicate: %q, %v", out, found)
	}
	if out, err := Set([]byte(doc), []byte("2"), "x"); out != nil || err != MalformedObjectError {
		t.Fatalf("replaced damaged duplicate: %q, %v", out, err)
	}
	keys := []string{"x", "ok", "[0]"}
	if got, err := Set([]byte(doc), []byte("2"), keys...); got != nil || err == nil {
		t.Fatalf("Set = %s, %v", got, err)
	}
	if got, found := DeleteFound([]byte(doc), keys...); found || string(got) != doc {
		t.Fatalf("DeleteFound = %s, %v", got, found)
	}
	// A read can still extract a complete later field.
	if got, err := GetInt([]byte(doc), keys...); err != nil || got != 1 {
		t.Fatalf("GetInt = %d, %v", got, err)
	}
}

// Verifies: SYS-REQ-118 [boundary]
// SYS-REQ-118:malformed_input:nominal
// SYS-REQ-118:malformed_input:negative
// SYS-REQ-118:boundary:nominal
// SYS-REQ-118:boundary:negative
// SYS-REQ-118:no_input_mutation:nominal
// SYS-REQ-118:no_input_mutation:negative
// MCDC SYS-REQ-118: append_extends_array=F, append_rejects_edit=T, append_target_damaged=T => TRUE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=F, append_target_damaged=F => TRUE
func TestAppendBoundaryContract(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		keys     []string
	}{
		{`[]`, `[2]`, nil},
		{`[,]`, "", nil},
		{`{"k":[1],"r":3}`, `{"k":[1,2],"r":3}`, []string{"k"}},
		{`[["]"],1]`, `[["]",2],1]`, []string{"[0]"}},
		{`[[1]`, "", []string{"[0]"}},
		{`{"k":[1, ]}`, "", []string{"k"}},
		{`[{"a":[}]`, "", nil},
		{`[1`, "", nil},
	} {
		const tail = "next record"
		storage := []byte(tc.in + tail)
		got, err := Append(storage[:len(tc.in)], []byte("2"), tc.keys...)
		if tc.want == "" {
			if err != MalformedArrayError || got != nil {
				t.Errorf("Append(%s) returned %q, %v", tc.in, got, err)
			}
		} else if err != nil || string(got) != tc.want {
			t.Errorf("Append(%s) returned %q, %v, want %s", tc.in, got, err, tc.want)
		}
		if len(got) != 0 {
			got[0] = '!'
		}
		if string(storage) != tc.in+tail {
			t.Errorf("Append(%s) changed input or spare capacity", tc.in)
		}
	}
}

// Verifies: SYS-REQ-118
// Reject each one-bit change to the observed success row. The two output
// predicates are independently observed on separate calls, so even the
// impossible pair (success and rejection) tests the contract's exclusion.
// MCDC SYS-REQ-118: append_extends_array=F, append_rejects_edit=F, append_target_damaged=F => FALSE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=F, append_target_damaged=T => FALSE
// MCDC SYS-REQ-118: append_extends_array=T, append_rejects_edit=T, append_target_damaged=F => FALSE
func TestAppendRejectsContradictoryObservations(t *testing.T) {
	valid, damaged := []byte("[1]"), []byte("[1,]")
	out, err := Append(valid, []byte("2"))
	extended := string(out) == "[1,2]" && err == nil && string(valid) == "[1]"
	refused := out == nil && err == MalformedArrayError
	failed, failErr := Append(damaged, []byte("2"))
	rejected := failed == nil && failErr == MalformedArrayError && string(damaged) == "[1,]"
	if !extended || refused || !rejected {
		t.Fatalf("calls returned %q %v and %q %v", out, err, failed, failErr)
	}
	accept := func(extended, refused, damaged bool) bool {
		return extended != damaged && refused == damaged
	}
	if !accept(extended, refused, false) || !accept(false, rejected, true) {
		t.Fatal("contract rejected an observed result")
	}
	if accept(false, refused, false) || accept(extended, refused, true) || accept(extended, rejected, false) {
		t.Fatal("contract accepted a one-bit contradiction")
	}
}

// Verifies: SYS-REQ-010 [boundary]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestStress_Delete_TokenEndBoundary(t *testing.T) {
	checkScopedDeletion(t, `{"a":1,"b":2}`, `{"a":1}`, true, "b")
	// Test Delete where tokenEnd reaches the sentinel (returns len(data))
	// This exercises the new `endOffset+tokEnd >= len(data)` guard
	result := Delete([]byte(`{"a":1,"b":2}`), "b")
	val, _, _, err := Get(result, "a")
	if err != nil {
		t.Fatalf("after delete, failed to get 'a': %v", err)
	}
	if string(val) != "1" {
		t.Fatalf("after delete, 'a' = %q, want '1'", val)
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

// Confirm both deletion APIs agree on the target and leave even spare
// capacity untouched. A missing path must preserve every input byte.
func checkScopedDeletion(t *testing.T, doc, want string, removed bool, path ...string) {
	t.Helper()
	source := []byte(doc + "spare")
	data := source[:len(doc)]
	if out := Delete(data, path...); string(out) != want || string(source) != doc+"spare" {
		t.Fatalf("Delete(%s, %q) = %q, source %q", doc, path, out, source)
	}
	if out, found := DeleteFound(data, path...); found != removed || string(out) != want || string(source) != doc+"spare" {
		t.Fatalf("DeleteFound(%s, %q) = %q, %t, source %q", doc, path, out, found, source)
	}
}

// Verifies: SYS-REQ-016, SYS-REQ-034, SYS-REQ-010
// SYS-REQ-016:missing_path:negative
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestScopedArrayLookupPreservesSiblings(t *testing.T) {
	const doc = `{"a":1,"b":[7]}`
	checkScopedDeletion(t, doc, doc, false, "a", "[0]")
	value, typ, offset, err := Get([]byte(doc), "a", "[0]")
	if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
		t.Errorf("Get = %s, %v, %d, %v", value, typ, offset, err)
	}
	got, found := DeleteFound([]byte(doc), "a", "[0]")
	if found || string(got) != doc {
		t.Errorf("DeleteFound = %s, %v", got, found)
	}
	updated, err := Set([]byte(doc), []byte("99"), "a", "[0]")
	// The established scalar replacement policy must leave b untouched.
	if err != nil || string(updated) != `{"a":[99],"b":[7]}` {
		t.Errorf("Set = %s, %v", updated, err)
	}
}

// Verifies: SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-114
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestDeleteBracketKeysByParent(t *testing.T) {
	for _, tc := range []struct {
		name, doc, path, want string
		found                 bool
	}{
		{"only", `{"a":{"[tag]":4}}`, `$.a."[tag]"`, `{"a":{}}`, true},
		{"first", " \n" + `{"[0]":1,"keep":2}`, `$."[0]"`, " \n" + `{"keep":2}`, true},
		{"middle", `{"a":{"x":1,"[prefix":2,"y":3}}`, `$.a."[prefix"`, `{"a":{"x":1,"y":3}}`, true},
		{"last", `[{"keep":1,"\u005b0]":2},3]`, `$[0]."[0]"`, `[{"keep":1},3]`, true},
		{"missing", `{"a":{"keep":1},"b":[7]}`, `$.a."[0]"`, `{"a":{"keep":1},"b":[7]}`, false},
		{"array", `{"a":[1,2],"keep":3}`, `$.a[0]`, `{"a":[2],"keep":3}`, true},
		{"nested array", `[[1,2],[3,4]]`, `$[1][1]`, `[[1,2],[3]]`, true},
		{"root array", " \n[1,2]", `$[0]`, " \n[2]", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, err := CompilePath(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			data := []byte(tc.doc)
			checkScopedDeletion(t, tc.doc, tc.want, tc.found, path.Parts()...)
			got, found := DeleteFound(data, path.Parts()...)
			if found != tc.found || string(got) != tc.want {
				t.Errorf("DeleteFound = %s, %v, want %s, %v", got, found, tc.want, tc.found)
			}
			if got := path.Delete(data); string(got) != tc.want {
				t.Errorf("compiled Delete = %s, want %s", got, tc.want)
			}
			if string(data) != tc.doc {
				t.Errorf("input mutated to %s", data)
			}
		})
	}
}

// Verifies: SYS-REQ-033, SYS-REQ-115
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestLenientDeleteBracketKey(t *testing.T) {
	if got := Lenient.Delete([]byte(`{'a':{'[0]':1,'keep':2}}`), "a", "[0]"); string(got) != `{'a':{'keep':2}}` {
		t.Errorf("Lenient.Delete = %s", got)
	}
	const quoted = `{'a':{'[0]':1,'keep':'two'}}`
	out := Lenient.Delete([]byte(quoted), "a", "[0]")
	if got, err := Lenient.GetString(out, "a", "keep"); got != "two" || err != nil {
		t.Fatalf("surviving member = %q, %v", got, err)
	}
	if _, err := GetString(out, "a", "keep"); err == nil {
		t.Fatal("strict getter accepted single quotes")
	}
	checkScopedDeletion(t, `{"a":{"[0]":1,"keep":"two"}}`, `{"a":{"keep":"two"}}`, true, "a", "[0]")
}

// Verifies: SYS-REQ-001, SYS-REQ-010, SYS-REQ-033
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
func TestDeleteArrayInDuplicateMember(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{`{"a":1,"a":[7]}`, `{"a":1,"a":[]}`},
		{`{"a":{},"a":[7,8],"b":9}`, `{"a":{},"a":[8],"b":9}`},
		{`{"a":[7],"a":[8]}`, `{"a":[],"a":[8]}`},
		{`{"a":{"[0]" : 7,"keep":1},"a":[8]}`, `{"a":{"keep":1},"a":[8]}`},
	} {
		data := []byte(tc.doc)
		if got, typ, end, err := Get(data, "a", "[0]"); err != nil || typ != Number || string(got) != "7" || cap(got) != len(got) || end != bytes.IndexByte(data, '7')+1 {
			t.Fatalf("selected element in %s = %q, %v, %d, %v", data, got, typ, end, err)
		}
		checkScopedDeletion(t, tc.doc, tc.want, true, "a", "[0]")
		if v, _, _, err := Get(data, "a", "[0]"); err != nil || string(v) != "7" {
			t.Fatalf("Get(%s) = %s, %v", data, v, err)
		}
		if got, found := DeleteFound(data, "a", "[0]"); !found || string(got) != tc.want {
			t.Errorf("DeleteFound(%s) = %s, %v, want %s, true", data, got, found, tc.want)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-010
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestMutateArrayIndexInLaterDuplicateMember(t *testing.T) {
	const doc = `{"token":[],"token":["s3cret"]}`
	checkScopedDeletion(t, doc, `{"token":[],"token":[]}`, true, "token", "[0]")

	got, found := DeleteFound([]byte(doc), "token", "[0]")
	if !found || string(got) != `{"token":[],"token":[]}` {
		t.Errorf("DeleteFound = %s, %v", got, found)
	}

	updated, err := Set([]byte(doc), []byte(`"redacted"`), "token", "[0]")
	if err != nil || string(updated) != `{"token":[],"token":["redacted"]}` {
		t.Errorf("Set = %s, %v", updated, err)
	}
}

// A map decoder would silently collapse repeated names. Each fixture instead
// specifies the exact occurrence to change and the siblings to preserve.
// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-010, SYS-REQ-033, SYS-REQ-024
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
func TestFirstCompletePathAcrossDuplicateParents(t *testing.T) {
	for _, tc := range []struct {
		name, doc        string
		path             []string
		updated, deleted string
	}{
		{"literal index before array", `{"a":{"[0]":0},"a":[{"c":1}]}`, []string{"a", "[0]", "c"},
			`{"a":{"[0]":0},"a":[{"c":9}]}`, `{"a":{"[0]":0},"a":[{}]}`},
		{"two levels before array", `{"a":{"b":{"[0]":false}},"a":{"b":[{"c":3}]}}`, []string{"a", "b", "[0]", "c"},
			`{"a":{"b":{"[0]":false}},"a":{"b":[{"c":9}]}}`, `{"a":{"b":{"[0]":false}},"a":{"b":[{}]}}`},
		{"earlier complete array", `{"a":{"[0]":0},"a":[{"c":1}],"a":{"[0]":{"c":2}}}`, []string{"a", "[0]", "c"},
			`{"a":{"[0]":0},"a":[{"c":9}],"a":{"[0]":{"c":2}}}`, `{"a":{"[0]":0},"a":[{}],"a":{"[0]":{"c":2}}}`},
		{"array element", `{"a":[{"x":1}],"a":[{"b":2}]}`, []string{"a", "[0]", "b"},
			`{"a":[{"x":1}],"a":[{"b":9}]}`, `{"a":[{"x":1}],"a":[{}]}`},
		{"object", `{"a":{},"a":{"b":2,"x":1},"a":{"b":3}}`, []string{"a", "b"},
			`{"a":{},"a":{"b":9,"x":1},"a":{"b":3}}`, `{"a":{},"a":{"x":1},"a":{"b":3}}`},
		{"nested escaped names", `[[{"a":{"b":1},"\u0061":{"b":2}}]]`, []string{"[0]", "[0]", "a", "b"},
			`[[{"a":{"b":9},"\u0061":{"b":2}}]]`, `[[{"a":{},"\u0061":{"b":2}}]]`},
		{"bracket name", `{"a":[],"a":{"x":1,"\u005b1]":2}}`, []string{"a", "[1]"},
			`{"a":[],"a":{"x":1,"\u005b1]":9}}`, `{"a":[],"a":{"x":1}}`},
		{"inner arrays", `{"a":[[]],"a":[[{"x":1,"b":2}]]}`, []string{"a", "[0]", "[0]", "b"},
			`{"a":[[]],"a":[[{"x":1,"b":9}]]}`, `{"a":[[]],"a":[[{"x":1}]]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := []byte(tc.doc)
			// Each expected replacement contains one new digit 9 in place
			// of a single original digit, exposing the exact selected offset.
			pos := bytes.IndexByte([]byte(tc.updated), '9')
			if v, typ, end, err := Get(doc, tc.path...); err != nil || typ != Number || end != pos+1 || cap(v) != len(v) || string(v) != tc.doc[pos:pos+1] {
				t.Fatalf("Get(%s) = %q, %v, %d, %v, want digit at %d", doc, v, typ, end, err, pos)
			}
			checkScopedDeletion(t, tc.doc, tc.deleted, true, tc.path...)
			got, err := Set(doc, []byte("9"), tc.path...)
			if err != nil || string(got) != tc.updated {
				t.Errorf("Set = %s, %v, want %s", got, err, tc.updated)
			}
			got, found := DeleteFound(doc, tc.path...)
			if !found || string(got) != tc.deleted {
				t.Errorf("DeleteFound = %s, %v, want %s", got, found, tc.deleted)
			}
			if string(doc) != tc.doc {
				t.Errorf("input mutated to %s", doc)
			}
		})
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-009, SYS-REQ-010, SYS-REQ-016, SYS-REQ-033, SYS-REQ-116
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestDuplicateMemberRestoresOnlyEnclosingPath(t *testing.T) {
	// A map would erase the duplicates. Keep the original byte layout in
	// the oracle and vary the member that ends the unsuccessful first path.
	for _, prefix := range []string{`"[0]"`, `"\u005b0]"`} {
		for _, leaf := range []string{"0", "false", "null", `""`, `"x"`, "[]", "{}"} {
			for _, sibling := range []string{"", `,"other":[{"c":8}]`} {
				left := `{"root":{"a":{` + prefix + ":" + leaf + "}" + sibling
				path := []string{"root", "a", "[0]", "c"}
				absent := []byte(left + `}}`)
				if v, k, end, err := Get(absent, path...); v != nil || k != NotExist || end != -1 || err != KeyPathNotFoundError {
					t.Fatalf("%s: incomplete path returned %v", absent, err)
				}
				before := left + `,"\u0061":[{`
				after := `}],"a":[{"c":3}]}}`
				doc := []byte(before + `"c":2` + after)
				wantEnd := len(before) + len(`"c":2`)
				if v, k, end, err := Get(doc, path...); err != nil || string(v) != "2" || k != Number || end != wantEnd || cap(v) != len(v) {
					t.Fatalf("%s: got %q, %v, %d, %v, want 2 at end %d", doc, v, k, end, err, wantEnd)
				}
				source := bytes.NewReader(doc)
				if v, k, err := NewReaderParser(source, Config{MaxBufferSize: 1}).Get(path...); err != nil || k != Number || string(v) != "2" || source.Len() == 0 {
					t.Fatalf("%s: stream got %q, %v, %v", doc, v, k, err)
				}
				if out, err := Set(doc, []byte("4"), path...); err != nil || string(out) != before+`"c":4`+after {
					t.Fatalf("%s: replacement %q, %v", doc, out, err)
				}
				checkScopedDeletion(t, string(doc), before+after, true, path...)
				if out, found := DeleteFound(doc, path...); !found || string(out) != before+after {
					t.Fatalf("%s: deletion %q, %t", doc, out, found)
				}
			}
		}
	}
}

// An unterminated child cannot contain another member of its parent.
// Verifies: SYS-REQ-010, SYS-REQ-035, SYS-REQ-046, SYS-REQ-056
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
// MCDC SYS-REQ-046: blockEnd_returns_negative_one=T, caller_handles_blockEnd_sentinel=T => TRUE
// MCDC SYS-REQ-056: delete_completes_without_panic_on_truncated_structure=T, delete_input_is_truncated_mid_structure=T, delete_returns_original_input_on_truncated_structure=T => TRUE
func TestDeleteUnterminatedChild(t *testing.T) {
	for _, doc := range []string{`{"other":["test":1}`, `{"other":{"test":1`, `,{"test":1{}`} {
		if offset, err := findKeyStart([]byte(doc), "test"); offset != -1 || err != KeyPathNotFoundError {
			t.Errorf("findKeyStart(%q) = %d, %v", doc, offset, err)
		}
		data := []byte(doc)
		if got, found := DeleteFound(data, "test"); found || string(got) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%q) = %q, %v", doc, got, found)
		}
	}
	if v, _, _, err := Get([]byte(`{"other":{"test":1`), "other"); err != MalformedObjectError || v != nil {
		t.Fatalf("unclosed child: %q, %v", v, err)
	}
}

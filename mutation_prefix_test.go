package jsonparser

import (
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

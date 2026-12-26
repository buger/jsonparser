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

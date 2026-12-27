package jsonparser

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009 [example]
// SYS-REQ-009:malformed_input:nominal
//
//	Nominal witness for SYS-REQ-009's malformed_input obligation: a
//	well-formed Set call (valid path, valid value, parent matches the path
//	component kind) returns a parseable mutated JSON document with nil
//	error. The full setTests corpus below covers the happy-path partition
//	symmetric to the KI-3 negative tripwire
//	(TestSetArrayIndexUnderObjectMalformedJSON_KI3).
//
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func TestSet(t *testing.T) {
	runSetTests(t, "Set()", setTests,
		func(test SetTest) (value interface{}, dataType ValueType, err error) {
			value, err = Set([]byte(test.json), []byte(test.setData), test.path...)
			return
		},
		func(test SetTest, value interface{}) (bool, interface{}) {
			expected := []byte(test.data.(string))
			return bytes.Equal(expected, value.([]byte)), expected
		},
	)
}

// Verifies: SYS-REQ-009
// FALSE rows below are counterexamples fed to the same result checks as Set.
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=T, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
func TestSetUnusableRoot(t *testing.T) {
	rejected := func(data, out []byte, err error) bool {
		return string(data) == "1" && out == nil && err == KeyPathNotFoundError
	}
	data, snapshot := inputWithSpareCapacity("1")
	out, err := Set(data, []byte("9"), "x")
	assertBackingArrayUnchanged(t, data, snapshot)
	if !rejected(data, out, err) {
		t.Fatalf("Set through scalar root = %s, %v", out, err)
	}
	if rejected(data, nil, nil) || rejected(data, []byte{}, KeyPathNotFoundError) ||
		rejected([]byte(`{"x":9}`), nil, KeyPathNotFoundError) {
		t.Fatal("missing error, non-nil output or in-place creation escaped the rejection check")
	}
}

// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
func TestSetRejectsMalformedPrefix(t *testing.T) {
	rejected := func(out []byte, err error) bool {
		return out == nil && err == MalformedJsonError
	}
	// The same malformed sibling precedes a missing key and an existing
	// one. Neither insertion nor replacement may turn this into a miss.
	for _, doc := range []string{`{"bad":[1 2]}`, `{"bad":[1 2],"x":1}`} {
		data, snapshot := inputWithSpareCapacity(doc)
		out, err := Set(data, []byte("9"), "x")
		assertBackingArrayUnchanged(t, data, snapshot)
		if !rejected(out, err) {
			t.Fatalf("Set(%s) = %q, %v, want nil and MalformedJsonError", doc, out, err)
		}
	}
	if rejected(nil, nil) || rejected(nil, KeyPathNotFoundError) ||
		rejected([]byte{}, MalformedJsonError) || rejected([]byte(`{"x":9}`), MalformedJsonError) {
		t.Fatal("missing or misclassified error, or returned bytes, escaped the prefix check")
	}
}

// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func TestSetReplaceExistingLeaf(t *testing.T) {
	out, err := Set([]byte(`{"a":[1,2],"b":[7]}`), []byte("9"), "a", "[0]")
	if err != nil || string(out) != `{"a":[9,2],"b":[7]}` {
		t.Fatalf("replacing one element = %s, %v", out, err)
	}
}

// Verifies: SYS-REQ-009
// SYS-REQ-009:nested_mutation:nominal
// SYS-REQ-009:nested_mutation:negative
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=F, set_returns_not_found_error=T, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=F, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=F, set_target_exists=F => FALSE
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetCreatePreservesUnrelatedMembers(t *testing.T) {
	const doc = `{"a":1,"b":[7]}`
	accepts := func(out []byte, err error) bool {
		return err == nil && string(out) == `{"a":[9],"b":[7]}`
	}
	out, err := Set([]byte(doc), []byte("9"), "a", "[0]")
	if !accepts(out, err) {
		t.Fatalf("nested creation = %s, %v", out, err)
	}
	// A usable path cannot be rejected, silently ignored, written in a
	// sibling array, or created with a missing or incorrect value.
	if accepts(nil, KeyPathNotFoundError) {
		t.Fatal("accepted rejection of a usable path")
	}
	for _, bad := range []string{doc, `{"a":9,"b":[7]}`, `{"a":1,"b":[9]}`, `{"a":[9],"b":[]}`, `{"a":[null],"b":[7]}`} {
		if accepts([]byte(bad), nil) {
			t.Fatalf("accepted corrupt creation: %s", bad)
		}
	}
}

// Verifies: SYS-REQ-009 [boundary]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetCreatesMissingEntryInExistingArray(t *testing.T) {
	value, err := Set(
		[]byte(`{"top":[{"middle":[{"present":true}]}]}`),
		[]byte(`{"bottom":"value"}`),
		"top", "[0]", "middle", "[1]",
	)
	if err != nil {
		t.Fatalf("Set returned error: %v", err)
	}

	expected := `{"top":[{"middle":[{"present":true},{"bottom":"value"}]}]}`
	if string(value) != expected {
		t.Fatalf("Set result mismatch: expected %s, got %s", expected, string(value))
	}
}

// Verifies: SYS-REQ-009 [boundary]
// reqproof:proptest:skip targeted regression test; not a property-test subject
//
// Set writes the key path into the document when it creates a missing path,
// so a key byte that JSON requires escaped has to be escaped on the way out.
// A quotation mark used to close the key string early: the result did not
// parse, and a caller-supplied key could splice extra members into the
// object (the "member injection" case below adds a second "role" that a
// last-wins parser reads as "admin").
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetEscapesObjectKeys(t *testing.T) {
	tests := []struct {
		name string
		json string
		key  string
		want string
	}{
		{"quotation mark", `{}`, `a"b`, `{"a\"b":1}`},
		{"lone quotation mark", `{}`, `"`, `{"\"":1}`},
		{"backslash", `{}`, `a\b`, `{"a\\b":1}`},
		{"control byte", `{}`, "a\nb", `{"a\nb":1}`},
		{
			"member injection",
			`{"role":"user"}`,
			`a":1,"role":"admin","x`,
			`{"role":"user","a\":1,\"role\":\"admin\",\"x":1}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := Set([]byte(test.json), []byte(`1`), test.key)
			if err != nil {
				t.Fatalf("Set returned error: %v", err)
			}
			if string(got) != test.want {
				t.Fatalf("Set result = %s; want %s", got, test.want)
			}
			if !json.Valid(got) {
				t.Fatalf("Set produced invalid JSON: %s", got)
			}

			var members map[string]json.RawMessage
			if err := json.Unmarshal(got, &members); err != nil {
				t.Fatalf("json.Unmarshal(%s) failed: %v", got, err)
			}
			if _, ok := members[test.key]; !ok {
				t.Fatalf("key %q missing from %s", test.key, got)
			}

			value, dataType, _, err := Get(got, test.key)
			if err != nil {
				t.Fatalf("Get(%q) returned error: %v", test.key, err)
			}
			if dataType != Number || string(value) != "1" {
				t.Fatalf("Get(%q) = (%s, %v); want (1, Number)", test.key, value, dataType)
			}
		})
	}
}

// Verifies: SYS-REQ-009 [boundary]
// reqproof:proptest:skip targeted regression test; not a property-test subject
//
// The second emit site: an inner path component of a multi-level path that
// Set has to create from scratch.
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetEscapesNestedObjectKeys(t *testing.T) {
	got, err := Set([]byte(`{}`), []byte(`1`), "outer", `in"er`)
	if err != nil {
		t.Fatalf("Set returned error: %v", err)
	}

	want := `{"outer":{"in\"er":1}}`
	if string(got) != want {
		t.Fatalf("Set result = %s; want %s", got, want)
	}
	if !json.Valid(got) {
		t.Fatalf("Set produced invalid JSON: %s", got)
	}

	value, dataType, _, err := Get(got, "outer", `in"er`)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if dataType != Number || string(value) != "1" {
		t.Fatalf("Get = (%s, %v); want (1, Number)", value, dataType)
	}
}

// Verifies: SYS-REQ-009 [fuzz]
// MCDC SYS-REQ-009: N/A
func TestFuzzSetHarnessCoverage(t *testing.T) {
	if got := FuzzSet([]byte(`{"test":"input"}`)); got != 1 {
		t.Fatalf("expected FuzzSet success path to return 1, got %d", got)
	}
	if got := FuzzSet([]byte(``)); got != 0 {
		t.Fatalf("expected FuzzSet failure path to return 0, got %d", got)
	}
}

// TestSetArrayIndexUnderObjectMalformedJSON_KI3 is the class witness for the
// failure mode tracked as KnownIssue KI-3 / DEFECT-260726-MFPA. Historically,
// when Set received a key path whose [N] component addressed an OBJECT-typed
// parent, the output was malformed JSON (encoding/json rejected it) while Set
// returned nil error. KI-3 is now FIXED via auto-coerce (parser.go:Set): the
// mismatched container is replaced with a fresh container of the type the
// path expects, so the output is always valid JSON.
//
// SYS-REQ-009:malformed_input:negative
//
//	This witness previously asserted the bug (output was NOT valid JSON). It
//	now asserts the fix: every cross-type (array-index under object / object
//	key under array) Set call returns nil error and parseable JSON output.
//
// Verifies: SYS-REQ-009
//
// Reproduces: KI-3 (fixed)
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetArrayIndexUnderObjectMalformedJSON_KI3(t *testing.T) {
	cases := []struct {
		name string
		in   string
		keys []string
	}{
		{"array_index_under_object_nested", `{"a":{"b":1}}`, []string{"a", "[5]"}},
		{"array_index_under_object_deeper", `{"a":{"b":1}}`, []string{"a", "[0]", "x"}},
		{"array_index_under_object_root", `{"a":1}`, []string{"[0]"}},
		{"empty_brackets_under_object_root", `{"a":1}`, []string{"[]"}},
		{"empty_brackets_after_object_key", `{"a":{"b":1}}`, []string{"a", "[]"}},
		{"empty_brackets_after_array_idx", `{"a":[{"":0}]}`, []string{"a", "[0]", "[]"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := Set([]byte(c.in), []byte(`9`), c.keys...)
			if err != nil {
				t.Fatalf("KI-3 Set(%s,%v) returned error after fix: %v", c.in, c.keys, err)
			}
			if c.name == "array_index_under_object_nested" && string(out) != `{"a":[9]}` {
				t.Fatalf("unexpected nested replacement %s", out)
			}
			// KI-3 fix invariant: the returned bytes MUST be valid JSON.
			if !json.Valid(out) {
				t.Fatalf("KI-3 regressed: Set(%s,%v) -> %s (invalid JSON)", c.in, c.keys, string(out))
			}
			t.Logf("KI-3 fixed: Set(%s,%v) -> %s (valid JSON)", c.in, c.keys, string(out))
		})
	}
}

// TestSetAutoCoerce_KI3 locks the auto-coerce semantics that fix KI-3. When a
// path component expects one container type but the existing structure is the
// other, Set replaces the mismatched container with a fresh container of the
// path's expected type and then performs a normal insertion. Each case asserts
// no error, json.Valid(result), and that re-Get yields the set value.
//
// Verifies: SYS-REQ-009
//
// Reproduces: KI-3 (fixed)
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetAutoCoerce_KI3(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		setValue string
		keys     []string
		getPath  []string
		expected string
	}{
		{"object_root_to_array", `{}`, `9`, []string{"[5]"}, []string{"[0]"}, `[9]`},
		{"array_root_to_object", `[]`, `9`, []string{"key"}, []string{"key"}, `{"key":9}`},
		{"nested_object_to_array", `{"a":{}}`, `9`, []string{"a", "[5]"}, []string{"a", "[0]"}, `{"a":[9]}`},
		{"nested_array_to_object", `{"a":[]}`, `9`, []string{"a", "key"}, []string{"a", "key"}, `{"a":{"key":9}}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := Set([]byte(c.in), []byte(c.setValue), c.keys...)
			if err != nil {
				t.Fatalf("Set(%s,%v) returned error: %v", c.in, c.keys, err)
			}
			if !json.Valid(out) {
				t.Fatalf("Set(%s,%v) -> %s: invalid JSON (KI-3 malformed-output regression)", c.in, c.keys, string(out))
			}
			if string(out) != c.expected {
				t.Fatalf("Set(%s,%v) = %s; expected %s", c.in, c.keys, string(out), c.expected)
			}
			got, _, _, gErr := Get(out, c.getPath...)
			if gErr != nil {
				t.Fatalf("Get(%s,%v) returned error: %v", string(out), c.getPath, gErr)
			}
			if string(got) != c.setValue {
				t.Fatalf("Get(%s,%v) = %q; expected %q", string(out), c.getPath, string(got), c.setValue)
			}
		})
	}
}

// TestDeleteMalformedJSONRegression_SYS_REQ_010 is the Go-level witness for
// SYS-REQ-010's malformed_input obligation. The four FuzzPathMutation corpus
// seeds under testdata/fuzz/FuzzPathMutation/{ed0b39400500dd8f,
// 798e17d6cde9ba4b,7095d73632e4979e,19be37bd98e5d687} exercise the same
// shapes through the fuzz harness; this test makes the obligation-evidence
// triple visible to the audit on stable test names.
//
// SYS-REQ-010:malformed_input:nominal
//
//	Positive witness: Delete on a well-formed array/object with whitespace
//	in canonical positions returns valid JSON.
//
// SYS-REQ-010:malformed_input:negative
//
//	Negative witness (now fixed): Delete on the four adversarial whitespace
//	shapes from DEFECT-260726-3PSJ would have produced invalid JSON before
//	the parser.go fix; the same inputs now produce valid JSON (this asserts
//	the fix, NOT the bug — the bug is locked by the fuzz corpus seeds).
func TestDeleteMalformedJSONRegression_SYS_REQ_010(t *testing.T) {
	// Nominal: canonical whitespace, well-formed output.
	t.Run("nominal_canonical_whitespace", func(t *testing.T) {
		out := Delete([]byte(`[0, 1, 2]`), "[1]")
		if !json.Valid(out) {
			t.Fatalf("nominal Delete output invalid: %s", out)
		}
	})

	// Adversarial shapes from DEFECT-260726-3PSJ — all MUST produce valid JSON.
	adversarial := []struct {
		name string
		in   string
	}{
		{"trailing_space_then_close", `[0,0 ]`},
		{"space_comma_middle", `[0,0 ,0]`},
		{"newline_comma_middle", "[0,0\n,0]"},
		{"multi_space_comma_middle", `[0,0  ,0]`},
	}
	for _, c := range adversarial {
		t.Run("adversarial_"+c.name, func(t *testing.T) {
			out := Delete([]byte(c.in), "[1]")
			if !json.Valid(out) {
				t.Errorf("Delete(%q, [1]) -> %q: invalid JSON (DEFECT-260726-3PSJ regressed)", c.in, out)
			}
		})
	}
}

// Verifies: SYS-REQ-009
// SYS-REQ-009:no_input_mutation:nominal
// SYS-REQ-009:no_input_mutation:negative
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetKeepsStorageAcrossArrayGrowth(t *testing.T) {
	doc, snapshot := inputWithSpareCapacity(`{"a":[1,2],"b":[3]}`)
	result, err := Set(doc, []byte("4"), "a", "[7]")
	if err != nil || string(result) != `{"a":[1,2,4],"b":[3]}` {
		t.Fatalf("Set = %s, %v", result, err)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
	result[0] = '!'
	assertBackingArrayUnchanged(t, doc, snapshot)
	if _, err := Set(doc, []byte("0")); err != KeyPathNotFoundError {
		t.Fatalf("Set without path = %v", err)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
}

// Verifies: SYS-REQ-010
// SYS-REQ-010:no_input_mutation:nominal
// SYS-REQ-010:no_input_mutation:negative
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestDeleteKeepsStorageAcrossArrayRemoval(t *testing.T) {
	doc, snapshot := inputWithSpareCapacity(`{"a":[1,2],"b":[3]}`)
	removed, found := DeleteFound(doc, "a", "[0]")
	result := Delete(doc, "a", "[0]")
	if !found || !bytes.Equal(result, removed) {
		t.Fatalf("DeleteFound = %s,%v, Delete = %s", removed, found, result)
	}
	if string(result) != `{"a":[2],"b":[3]}` {
		t.Fatalf("Delete = %s", result)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
	result[0] = '!'
	assertBackingArrayUnchanged(t, doc, snapshot)
	if result := Delete(doc, "a", "[7]"); !bytes.Equal(result, doc) {
		t.Fatalf("missing index = %s", result)
	}
	assertBackingArrayUnchanged(t, doc, snapshot)
}

func inputWithSpareCapacity(data string) ([]byte, []byte) {
	input := make([]byte, len(data), len(data)+100)
	copy(input, data)

	backing := input[:cap(input)]
	for i := len(input); i < len(backing); i++ {
		backing[i] = 0xa5
	}

	snapshot := append([]byte(nil), backing...)
	return input, snapshot
}

func assertBackingArrayUnchanged(t *testing.T, input, snapshot []byte) {
	t.Helper()

	if got := input[:cap(input)]; !bytes.Equal(got, snapshot) {
		t.Fatalf("input backing array changed:\n got: %v\nwant: %v", got, snapshot)
	}
}

// Verifies: SYS-REQ-009 [regression, issues #209 and #141]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetDoesNotMutateInputBackingArrayWhenGrowing(t *testing.T) {
	tests := []struct {
		name     string
		document string
		value    string
		path     []string
		want     string
	}{
		{
			name:     "insert top-level key",
			document: `{"a":1}`,
			value:    `2`,
			path:     []string{"b"},
			want:     `{"a":1,"b":2}`,
		},
		{
			name:     "grow missing nested path",
			document: `{"a":{}}`,
			value:    `"value"`,
			path:     []string{"a", "b", "c"},
			want:     `{"a":{"b":{"c":"value"}}}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input, snapshot := inputWithSpareCapacity(tc.document)

			result, err := Set(input, []byte(tc.value), tc.path...)
			if err != nil {
				t.Fatalf("Set returned error: %v", err)
			}
			if got := string(result); got != tc.want {
				t.Fatalf("Set result = %s, want %s", got, tc.want)
			}
			assertBackingArrayUnchanged(t, input, snapshot)

			result[0] ^= 0xff
			assertBackingArrayUnchanged(t, input, snapshot)
		})
	}
}

// Verifies: SYS-REQ-010 [regression, issues #209 and #141]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestDeleteDoesNotAliasInputBackingArray(t *testing.T) {
	t.Run("delete existing key", func(t *testing.T) {
		input, snapshot := inputWithSpareCapacity(`{"a":1,"b":2}`)

		removed, found := DeleteFound(input, "a")
		result := Delete(input, "a")
		if !found || !bytes.Equal(removed, result) {
			t.Fatalf("DeleteFound = %s,%v, Delete = %s", removed, found, result)
		}
		if got, want := string(result), `{"b":2}`; got != want {
			t.Fatalf("Delete result = %s, want %s", got, want)
		}
		assertBackingArrayUnchanged(t, input, snapshot)

		result[0] ^= 0xff
		assertBackingArrayUnchanged(t, input, snapshot)
	})

	t.Run("delete root with empty path", func(t *testing.T) {
		input, snapshot := inputWithSpareCapacity(`{"a":1}`)

		result := Delete(input)
		if len(result) != 0 {
			t.Fatalf("Delete result = %q, want an empty document", result)
		}
		assertBackingArrayUnchanged(t, input, snapshot)

		result = append(result, 'x')
		assertBackingArrayUnchanged(t, input, snapshot)
	})
}

// SYS-REQ-007:boundary:negative
// Verifies: SYS-REQ-007 [regression, issues #209 and #141]
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func TestObjectEachKeyDoesNotAliasInputBackingArray(t *testing.T) {
	input, snapshot := inputWithSpareCapacity(`{"user":"alice","ro\u006ce":"guest"}`)

	var pairs []string
	err := ObjectEach(input, func(key, value []byte, dataType ValueType, offset int) error {
		if got, want := cap(key), len(key); got != want {
			t.Errorf("cap(key) for %q = %d, want %d", key, got, want)
		}
		if got, want := cap(value), len(value); got != want {
			t.Errorf("cap(value) for %q = %d, want %d", key, got, want)
		}

		line := append(key, '=')
		line = append(line, value...)
		pairs = append(pairs, string(line))
		return nil
	})
	if err != nil {
		t.Fatalf("ObjectEach returned error: %v", err)
	}

	if got, want := strings.Join(pairs, " "), "user=alice role=guest"; got != want {
		t.Fatalf("ObjectEach pairs = %q, want %q", got, want)
	}
	assertBackingArrayUnchanged(t, input, snapshot)
}

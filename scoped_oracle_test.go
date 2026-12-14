package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"
)

// TestScopedMutationTreeOracle builds the input and each expected tree directly
// from Go containers. Reading a mutation back through Get alone could confirm
// the wrong sibling if the lookup and mutation share a traversal bug.
//
// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-009, SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-110
// SYS-REQ-009:nested_mutation:nominal
// SYS-REQ-033:nested_mutation:nominal
// SYS-REQ-034:edge_case:nominal
// SYS-REQ-016:missing_path:nominal
// SYS-REQ-034:missing_path:nominal
func TestScopedMutationTreeOracle(t *testing.T) {
	type object = map[string]interface{}
	type array = []interface{}
	replacement := object{"new": array{true, 9}}
	keep := array{json.Number("9007199254740993"), "unchanged"}

	// Cross every leaf shape with root, object, and array-of-object paths.
	// The outer siblings carry plausible matches at the wrong depth.
	for _, scope := range []struct {
		prefix []string
		wrap   func(interface{}) interface{}
	}{
		{nil, func(v interface{}) interface{} { return v }},
		{[]string{"[0]"}, func(v interface{}) interface{} {
			return object{"[0]": v, "a": array{73}, "z": keep}
		}},
		{[]string{"[1]", `a\b`}, func(v interface{}) interface{} {
			return array{object{`a\b`: keep}, object{`a\b`: v, "z": array{74}}, keep}
		}},
	} {
		check := func(before, afterSet, afterDelete interface{}, suffix ...string) {
			t.Helper()
			path := append(scope.prefix, suffix...)
			// Derive the required case names from the actual fixture. Removing
			// the decoy sibling or changing the key must also remove its credit.
			name := fmt.Sprintf("%q", path)
			if len(scope.prefix) == 2 && len(suffix) > 0 {
				fields, _ := before.(object)
				sibling, _ := fields["b"].(array)
				switch {
				case len(suffix) == 2 && suffix[0] == "a" && suffix[1] == "[0]" && len(sibling) > 0:
					switch parent := fields["a"].(type) {
					case int:
						name = "scalar_with_sibling_array"
					case object:
						if _, ok := parent["[0]"]; !ok {
							name = "missing_bracket_key_with_sibling_array"
						}
					}
				case len(suffix) == 1 && fields[suffix[0]] == "old" && fields[`"q`] == 1:
					switch suffix[0] {
					case "[0]":
						name = "literal_bracket_key"
					case `a\b`:
						name = "backslash_after_escaped_key"
					}
				}
			}
			t.Run(name, func(t *testing.T) {
				checkScopedTree(t, path, scope.wrap(before), scope.wrap(afterSet), scope.wrap(afterDelete), replacement)
			})
		}

		// An escaped key before the target catches accidental reuse of a
		// scratch buffer when matching a literal backslash (PR #293).
		for _, key := range []string{"[0]", "[tag]", "[prefix", "a.b", `a\b`, `x"y`, "x\ny", "北京"} {
			member := func(value interface{}) object {
				return object{`"q`: 1, "Z": keep, key: value, "z": array{71, 72}}
			}
			check(member("old"), member(replacement), object{`"q`: 1, "Z": keep, "z": array{71, 72}}, key)
		}

		// A missing index below a scalar must never select a sibling's
		// array (PR #300). Set builds the array at the requested member.
		member := func(v interface{}) object {
			return object{"a": v, "b": array{71, 72}, "keep": keep}
		}
		for _, scalar := range []interface{}{nil, false, 1, "[7]"} {
			for _, idx := range []string{"[0]", "[1]"} {
				check(member(scalar), member(array{replacement}), member(scalar), "a", idx)
			}
		}
		check(member(array{3, 410, 5}), member(array{3, replacement, 5}), member(array{3, 5}), "a", "[1]")
		check(member(array{nil, 4}), member(array{replacement, 4}), member(array{4}), "a", "[0]")
		check(member(array{3, 4}), member(array{3, 4, replacement}), member(array{3, 4}), "a", "[99]")
		missing := member(object{"keep": keep})
		check(missing, member(object{"keep": keep, "new": replacement}), missing, "a", "new")
		check(missing, member(array{replacement}), missing, "a", "[0]")
	}
}

func checkScopedTree(t *testing.T, path []string, before, afterSet, afterDelete, replacement interface{}) {
	t.Helper()
	encode := func(v interface{}) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// Include surrounding and interior whitespace. Missing deletions
	// preserve these bytes exactly, even when re-encoding would be valid.
	var spaced bytes.Buffer
	spaced.WriteByte('\n')
	if err := json.Indent(&spaced, encode(before), "", "  "); err != nil {
		t.Fatal(err)
	}
	spaced.WriteByte('\t')
	doc := spaced.Bytes()
	want, exists := oraclePathLookup(before, path)
	checkOutput := func(op string, got []byte, expected interface{}) {
		t.Helper()
		// Compact instead of decoding into a map. This checks the order
		// of surviving members, duplicate insertions and exact integer
		// values. The one newly inserted member sorts last in its object.
		var compact bytes.Buffer
		if json.Compact(&compact, got) != nil || !bytes.Equal(compact.Bytes(), encode(expected)) {
			t.Fatalf("%s(%s, %q) = %s, want %s", op, doc, path, got, encode(expected))
		}
	}

	assertInputUnchanged(t, doc, func() {
		value, typ, offset, err := Get(doc, path...)
		if !exists {
			if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
				t.Fatalf("missing Get(%s, %q) = %q, %v, %d, %v", doc, path, value, typ, offset, err)
			}
		} else {
			// Each generated target has a unique encoded token in the input.
			token := encode(want)
			wantEnd := bytes.Index(doc, token) + len(token)
			wantType := Number
			switch want.(type) {
			case string:
				wantType = String
				token = token[1 : len(token)-1]
			case nil:
				wantType = Null
			}
			if err != nil || typ != wantType || offset != wantEnd || !bytes.Equal(value, token) {
				t.Fatalf("Get(%s, %q) = %q, %v, %d, %v, want %q, %v, %d", doc, path, value, typ, offset, err, token, wantType, wantEnd)
			}
		}

		updated, err := Set(doc, encode(replacement), path...)
		if err != nil {
			t.Fatalf("Set(%s, %q): %v", doc, path, err)
		}
		checkOutput("Set", updated, afterSet)

		deleted, found := DeleteFound(doc, path...)
		if found != exists {
			t.Fatalf("DeleteFound(%s, %q) found = %v, want %v", doc, path, found, exists)
		}
		checkOutput("DeleteFound", deleted, afterDelete)
		plain := Delete(doc, path...)
		checkOutput("Delete", plain, afterDelete)
		if !exists && (!bytes.Equal(deleted, doc) || !bytes.Equal(plain, doc)) {
			t.Fatalf("deletion changed bytes on missing path %q in %s", path, doc)
		}
	})
}

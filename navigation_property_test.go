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

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-051, SYS-REQ-068 [property]
// reqproof:proptest parser.lookupValue
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestPropertyReadAndWriteLocations(t *testing.T) {
	for i := 0; i < 1024; i++ {
		pad := strings.Repeat(" \t\r\n", i%19)
		key := "k" + strconv.Itoa(i)
		raw := strconv.Itoa(i) + `\n`
		prefix := `{"` + key + `":` + pad
		doc := []byte(prefix + `"` + raw + `"}`)
		if got, typ, end, err := Get(doc, key); err != nil || typ != String || end != len(doc)-1 || cap(got) != len(got) || string(got) != raw {
			t.Fatalf("Get(%s, %q) = %q, %v, %d, %v", doc, key, got, typ, end, err)
		}
		if got, typ, end, err := Get(doc, "absent"); got != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
			t.Fatalf("missing member on complete document = %q, %v, %d, %v", got, typ, end, err)
		}
		if got, err := Set(doc[:len(doc)-1], []byte("1"), "absent"); got != nil || err != MalformedJsonError {
			t.Fatalf("missing member without parent close = %q, %v", got, err)
		}
		for _, write := range []bool{false, true} {
			v, k, start, end, err := lookupValue(DefaultConfig, doc, []string{key}, write)
			if err != nil || k != String || start != len(prefix) || end != start+len(raw)+2 || string(v) != raw || cap(v) != len(v) {
				t.Fatalf("location %d write=%t: %d..%d, %q %v", i, write, start, end, v, err)
			}
			_, k, start, end, err = lookupValue(DefaultConfig, doc[:len(doc)-1], []string{"absent"}, write)
			if k != NotExist || start != -1 || end != -1 || err == nil || (err == KeyPathNotFoundError) == write {
				t.Fatalf("unfinished object %d write=%t: %d..%d %v", i, write, start, end, err)
			}
		}
	}
}

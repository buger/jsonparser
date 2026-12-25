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
// reqproof:proptest path_compiler.CompiledPath, path_compiler.CompilePath, path_compiler.ParsePath, path_compiler.Parts, path_compiler.pathHintCap
// reqproof:proptest path_compiler.parseQuotedPathKey, path_compiler.parseBracketPathComponent
// reqproof:proptest path_compiler.Get, path_compiler.GetString, path_compiler.GetInt, path_compiler.Set, path_compiler.Delete, path_compiler.ArrayEach, path_compiler.EachKey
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
func TestPropertyReadAndWriteLocations(t *testing.T) {
	for i := 0; i < 1024; i++ {
		pad := strings.Repeat(" \t\r\n", i%19)
		key := "k" + strconv.Itoa(i)
		raw := strconv.Itoa(i) + `\n`
		prefix := `{"` + key + `":` + pad
		doc := []byte(prefix + `"` + raw + `"}`)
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

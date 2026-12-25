package jsonparser

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// orderedPathExists independently checks a complete path without erasing
// duplicate names. The second result excludes malformed input, ambiguous
// replacement runes in decoded keys and path depths beyond the test budget.
// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-033, SYS-REQ-034
func orderedPathExists(data []byte, path []string) (exists bool, supported bool) {
	if len(path) > 128 || !utf8.Valid(data) || !json.Valid(data) {
		return false, false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var visit func([]string) (bool, bool)
	visit = func(rest []string) (bool, bool) {
		if len(rest) == 0 {
			return true, true
		}
		first, err := decoder.Token()
		if err != nil {
			return false, false
		}
		open, ok := first.(json.Delim)
		if !ok {
			return false, true
		}
		index := -1
		key := rest[0]
		if open == '[' && len(key) >= 3 && key[0] == '[' && key[len(key)-1] == ']' {
			if n, err := strconv.Atoi(key[1 : len(key)-1]); err == nil {
				index = n
			}
		}
		for i := 0; decoder.More(); i++ {
			match := index == i
			if open == '{' {
				tok, err := decoder.Token()
				member, ok := tok.(string)
				if err != nil || !ok || strings.ContainsRune(member, utf8.RuneError) {
					return false, false
				}
				match = member == key
			}
			if match {
				if found, ok := visit(rest[1:]); found || !ok {
					return found, ok
				}
			} else {
				var skip json.RawMessage
				if err := decoder.Decode(&skip); err != nil {
					return false, false
				}
			}
		}
		_, err = decoder.Token()
		return false, err == nil
	}
	return visit(path)
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-033, SYS-REQ-034
func TestOrderedPathExists(t *testing.T) {
	const doc = `{"a":[],"\u0061":[{"b":4}],"a":[{"x":5}],"y":{"[0]":null}}`
	for _, tc := range []struct {
		path []string
		want bool
	}{
		{[]string{"a", "[0]", "b"}, true},
		{[]string{"a", "[0]", "x"}, true},
		{[]string{"a", "[1]", "b"}, false},
		{[]string{"a", "[0]", "y"}, false},
		{[]string{"y", "[0]"}, true},
	} {
		found, ok := orderedPathExists([]byte(doc), tc.path)
		if !ok || found != tc.want {
			t.Fatalf("path %q = %v, supported %v", tc.path, found, ok)
		}
	}
}

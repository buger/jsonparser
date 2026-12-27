package jsonparser

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// Verifies: STK-REQ-001 [malformed]
// MCDC STK-REQ-001: N/A
// Verifies: STK-REQ-005 [malformed]
// MCDC STK-REQ-005: N/A
func TestInternalSearchHelperEdges(t *testing.T) {
	if got := findTokenStart(nil, ','); got != 0 {
		t.Fatalf("findTokenStart(nil, ',') = %d, want 0", got)
	}
	if got := lastToken(nil); got != -1 {
		t.Fatalf("lastToken(nil) = %d, want -1", got)
	}

	t.Run("findKeyStart", func(t *testing.T) {
		cases := []struct {
			name      string
			data      string
			key       string
			wantFound bool
			wantErr   error
		}{
			{name: "whitespace only", data: "   \n\t", key: "a", wantErr: KeyPathNotFoundError},
			{name: "array root branch is tolerated", data: `[{"a":1}]`, key: "a", wantErr: KeyPathNotFoundError},
			{name: "escaped key is decoded", data: `{"a\nb":1}`, key: "a\nb", wantFound: true},
			{name: "malformed escaped key is rejected", data: `{"\uD800":1}`, key: "x", wantErr: KeyPathNotFoundError},
			{name: "missing value after key", data: `{"a"`, key: "a", wantErr: KeyPathNotFoundError},
			{name: "requested key has malformed escape", data: `{"a":1}`, key: `\uD800`, wantErr: KeyPathNotFoundError},
			{name: "unterminated key string", data: `{"a`, key: "a", wantErr: KeyPathNotFoundError},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				offset, err := findKeyStart([]byte(tc.data), tc.key)
				if tc.wantErr != nil {
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("findKeyStart(%q, %q) error = %v, want %v", tc.data, tc.key, err, tc.wantErr)
					}
					if offset != -1 {
						t.Fatalf("findKeyStart(%q, %q) offset = %d, want -1", tc.data, tc.key, offset)
					}
					return
				}

				if err != nil {
					t.Fatalf("findKeyStart(%q, %q) returned error: %v", tc.data, tc.key, err)
				}
				if !tc.wantFound || offset < 0 {
					t.Fatalf("findKeyStart(%q, %q) offset = %d, want found offset", tc.data, tc.key, offset)
				}
			})
		}
	})

	t.Run("searchKeys", func(t *testing.T) {
		cases := []struct {
			name string
			data string
			keys []string
			want bool
		}{
			{name: "missing value after key", data: `{"a"`, keys: []string{"a"}, want: false},
			{name: "malformed escaped key", data: `{"\uD800":1}`, keys: []string{"x"}, want: false},
			{name: "nested mismatch still finds later path", data: `{"x":{"b":1},"a":{"b":2}}`, keys: []string{"a", "b"}, want: true},
			{name: "short array key rejected", data: `{"arr":[1]}`, keys: []string{"arr", "["}, want: false},
			{name: "array key without opening bracket rejected", data: `{"arr":[1]}`, keys: []string{"arr", "1]"}, want: false},
			{name: "array key without closing bracket rejected", data: `{"arr":[1]}`, keys: []string{"arr", "[1"}, want: false},
			{name: "non numeric array index rejected", data: `{"arr":[1]}`, keys: []string{"arr", "[x]"}, want: false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got := searchKeys([]byte(tc.data), tc.keys...)
				if tc.want && got < 0 {
					t.Fatalf("searchKeys(%q, %v) = %d, want found offset", tc.data, tc.keys, got)
				}
				if !tc.want && got != -1 {
					t.Fatalf("searchKeys(%q, %v) = %d, want -1", tc.data, tc.keys, got)
				}
			})
		}
	})
}

// Verifies: SYS-REQ-003 [boundary]
// MCDC SYS-REQ-003: N/A
// Verifies: SYS-REQ-004 [boundary]
// MCDC SYS-REQ-004: N/A
// Verifies: SYS-REQ-005 [boundary]
// MCDC SYS-REQ-005: N/A
func TestTypedGetterEdgeErrors(t *testing.T) {
	if _, err := GetInt([]byte(`{"a":1}`), "missing"); !errors.Is(err, KeyPathNotFoundError) {
		t.Fatalf("GetInt missing path error = %v, want %v", err, KeyPathNotFoundError)
	}
	if _, err := GetFloat([]byte(`{"a":1.5}`), "missing"); !errors.Is(err, KeyPathNotFoundError) {
		t.Fatalf("GetFloat missing path error = %v, want %v", err, KeyPathNotFoundError)
	}
	if _, err := GetBoolean([]byte(`{"a":1}`), "a"); err == nil {
		t.Fatal("GetBoolean on a numeric token should fail")
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: N/A
func TestEachKeySupplementalCoverage(t *testing.T) {
	t.Run("supports more than stack sized path sets", func(t *testing.T) {
		var doc strings.Builder
		var paths [][]string
		doc.WriteByte('{')
		for i := 0; i < 129; i++ {
			if i > 0 {
				doc.WriteByte(',')
			}
			fmt.Fprintf(&doc, `"k%d":%d`, i, i)
			paths = append(paths, []string{fmt.Sprintf("k%d", i)})
		}
		doc.WriteByte('}')

		var count int
		EachKey([]byte(doc.String()), func(idx int, value []byte, vt ValueType, err error) {
			if err != nil {
				t.Fatalf("EachKey large path set callback error: %v", err)
			}
			count++
		}, paths...)
		if count != 129 {
			t.Fatalf("EachKey large path set count = %d, want 129", count)
		}
	})

	t.Run("supports deeper than stack sized paths", func(t *testing.T) {
		var doc strings.Builder
		var path []string
		for i := 0; i < 129; i++ {
			key := fmt.Sprintf("k%d", i)
			path = append(path, key)
			fmt.Fprintf(&doc, `{"%s":`, key)
		}
		doc.WriteString(`1`)
		for i := 0; i < 129; i++ {
			doc.WriteByte('}')
		}

		var got string
		EachKey([]byte(doc.String()), func(idx int, value []byte, vt ValueType, err error) {
			if err != nil {
				t.Fatalf("EachKey deep path callback error: %v", err)
			}
			got = string(value)
		}, path)
		if got != "1" {
			t.Fatalf("EachKey deep path value = %q, want %q", got, "1")
		}
	})

	t.Run("supports more than stack sized indexed array requests", func(t *testing.T) {
		var doc strings.Builder
		var paths [][]string
		doc.WriteByte('[')
		for i := 0; i < 129; i++ {
			if i > 0 {
				doc.WriteByte(',')
			}
			fmt.Fprintf(&doc, `{"v":%d}`, i)
			paths = append(paths, []string{fmt.Sprintf("[%d]", i), "v"})
		}
		doc.WriteByte(']')

		var count int
		EachKey([]byte(doc.String()), func(idx int, value []byte, vt ValueType, err error) {
			if err != nil {
				t.Fatalf("EachKey indexed path callback error: %v", err)
			}
			count++
		}, paths...)
		if count != 129 {
			t.Fatalf("EachKey indexed path count = %d, want 129", count)
		}
	})

	t.Run("skips unrelated arrays and unmatched objects", func(t *testing.T) {
		var values []string
		ret := EachKey([]byte(`{"skip":{"a":1},"arr":[1,2],"want":3}`), func(idx int, value []byte, vt ValueType, err error) {
			if err != nil {
				t.Fatalf("EachKey skip callback error: %v", err)
			}
			values = append(values, string(value))
		}, []string{"want"})
		if ret < 0 {
			t.Fatalf("EachKey skip case returned %d, want non-negative", ret)
		}
		if len(values) != 1 || values[0] != "3" {
			t.Fatalf("EachKey skip case values = %#v, want [\"3\"]", values)
		}
	})

	t.Run("reports malformed escaped key", func(t *testing.T) {
		if got := EachKey([]byte(`{"\uD800":1}`), func(int, []byte, ValueType, error) {}, []string{"x"}); got != -1 {
			t.Fatalf("EachKey malformed escaped key = %d, want -1", got)
		}
	})

	t.Run("reports unterminated key and missing value", func(t *testing.T) {
		if got := EachKey([]byte(`{"a`), func(int, []byte, ValueType, error) {}, []string{"a"}); got != -1 {
			t.Fatalf("EachKey unterminated key = %d, want -1", got)
		}
		if got := EachKey([]byte(`{"a"`), func(int, []byte, ValueType, error) {}, []string{"a"}); got != -1 {
			t.Fatalf("EachKey missing value = %d, want -1", got)
		}
	})

	t.Run("reports malformed unmatched array", func(t *testing.T) {
		if got := EachKey([]byte(`{"arr":[1,2}`), func(int, []byte, ValueType, error) {}, []string{"want"}); got != -1 {
			t.Fatalf("EachKey malformed unmatched array = %d, want -1", got)
		}
	})

	t.Run("reports negative nesting through callback", func(t *testing.T) {
		var cbErr error
		got := EachKey([]byte(`][1]`), func(idx int, value []byte, vt ValueType, err error) {
			cbErr = err
		}, []string{"[0]"})
		if got != -1 {
			t.Fatalf("EachKey negative nesting = %d, want -1", got)
		}
		if !errors.Is(cbErr, MalformedJsonError) {
			t.Fatalf("EachKey negative nesting callback error = %v, want %v", cbErr, MalformedJsonError)
		}
	})
}

// Verifies: SYS-REQ-006 [malformed]
// MCDC SYS-REQ-006: N/A
func TestArrayEachSupplementalErrors(t *testing.T) {
	noop := func([]byte, ValueType, int, error) {}

	cases := []struct {
		name    string
		data    string
		keys    []string
		wantErr error
	}{
		{name: "empty input", data: ``, wantErr: MalformedObjectError},
		{name: "missing path", data: `{"a":[1]}`, keys: []string{"missing"}, wantErr: KeyPathNotFoundError},
		{name: "target is not an array", data: `{"a":1}`, keys: []string{"a"}, wantErr: MalformedArrayError},
		{name: "missing value after key", data: `{"a":`, keys: []string{"a"}, wantErr: MalformedJsonError},
		{name: "missing comma between array elements", data: `[1 2]`, wantErr: MalformedArrayError},
		{name: "trailing comma in array", data: `[1,`, wantErr: MalformedJsonError},
		{name: "unterminated array without closing bracket", data: `[1`, wantErr: MalformedArrayError},
		{name: "malformed array element", data: `[1, nope]`, wantErr: UnknownValueTypeError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ArrayEach([]byte(tc.data), noop, tc.keys...)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ArrayEach(%q, %v) error = %v, want %v", tc.data, tc.keys, err, tc.wantErr)
			}
		})
	}
}

// Verifies: SYS-REQ-007 [malformed]
// MCDC SYS-REQ-007: N/A
func TestObjectEachSupplementalErrors(t *testing.T) {
	noop := func([]byte, []byte, ValueType, int) error { return nil }

	cases := []struct {
		name    string
		data    string
		wantErr error
	}{
		{name: "whitespace only", data: `   `, wantErr: MalformedObjectError},
		{name: "unterminated object", data: `{`, wantErr: MalformedJsonError},
		{name: "invalid escaped key", data: `{"\uD800\u":1}`, wantErr: MalformedStringEscapeError},
		{name: "missing value after key", data: `{"a"`, wantErr: MalformedJsonError},
		{name: "malformed value token", data: `{"a":u}`, wantErr: UnknownValueTypeError},
		{name: "missing closing brace after value", data: `{"a":1 `, wantErr: MalformedObjectError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ObjectEach([]byte(tc.data), noop)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ObjectEach(%q) error = %v, want %v", tc.data, err, tc.wantErr)
			}
		})
	}

	t.Run("missing key path", func(t *testing.T) {
		err := ObjectEach([]byte(`{"a":1}`), noop, "missing")
		if !errors.Is(err, KeyPathNotFoundError) {
			t.Fatalf("ObjectEach missing path error = %v, want %v", err, KeyPathNotFoundError)
		}
	})

	t.Run("trailing comma without closing brace", func(t *testing.T) {
		err := ObjectEach([]byte(`{"a":1, `), noop)
		if !errors.Is(err, MalformedObjectError) {
			t.Fatalf("ObjectEach trailing comma error = %v, want %v", err, MalformedObjectError)
		}
	})
}

// Verifies: SYS-REQ-035 [boundary]
// MCDC SYS-REQ-035: delete_path_is_provided=T, delete_input_is_unusable_for_requested_path=T, delete_returns_original_input_on_unusable_input=T, delete_completes_without_panic=T => TRUE
func TestDeleteSupplementalEdgeCases(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
		want string
	}{
		{name: "delete last object field", data: `{"a":1,"b":2}`, keys: []string{"b"}, want: `{"a":1}`},
		{name: "delete first object field with space comma", data: `{"a":1 ,"b":2}`, keys: []string{"a"}, want: `{"b":2}`},
		{name: "delete first array element", data: `[1,2]`, keys: []string{"[0]"}, want: `[2]`},
		{name: "delete last array element", data: `[1,2]`, keys: []string{"[1]"}, want: `[1]`},
		{name: "malformed input is returned unchanged", data: `{"a":`, keys: []string{"a"}, want: `{"a":`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(Delete([]byte(tc.data), tc.keys...)); got != tc.want {
				t.Fatalf("Delete(%q, %v) = %q, want %q", tc.data, tc.keys, got, tc.want)
			}
		})
	}
}

// Verifies: SYS-REQ-009 [boundary]
// MCDC SYS-REQ-009: N/A
func TestSetSupplementalArrayInsertionCoverage(t *testing.T) {
	t.Run("append into existing top level array path", func(t *testing.T) {
		// SYS-REQ-110: setting an index beyond the current array length
		// must append at the end, preserving existing elements. The
		// previous behavior (overwrite with [value]) was a silent data
		// loss bug for scalar arrays — fixed by correcting the
		// `data[subObjOff] == '{'` guard to `!= ']'` in parser.go:Set.
		got, err := Set([]byte(`{"top":[1]}`), []byte(`2`), "top", "[1]")
		if err != nil {
			t.Fatalf("Set array append returned error: %v", err)
		}
		if string(got) != `{"top":[1,2]}` {
			t.Fatalf("Set array append result = %s, want %s (SYS-REQ-110: append-at-end preserves existing scalar elements)", string(got), `{"top":[1,2]}`)
		}
	})

	t.Run("append object into nested existing array", func(t *testing.T) {
		got, err := Set([]byte(`{"top":[{"middle":[{"present":true}]}]}`), []byte(`{"bottom":"value"}`), "top", "[0]", "middle", "[1]")
		if err != nil {
			t.Fatalf("Set nested array append returned error: %v", err)
		}
		if string(got) != `{"top":[{"middle":[{"present":true},{"bottom":"value"}]}]}` {
			t.Fatalf("Set nested array append result = %s", string(got))
		}
	})
}

// Verifies: SYS-REQ-014 [malformed]
// MCDC SYS-REQ-014: N/A
func TestParseStringAndEscapeSupplementalCoverage(t *testing.T) {
	t.Run("decodeSingleUnicodeEscape rejects bad hex in each leading position", func(t *testing.T) {
		inputs := []string{`\ux234`, `\u1x34`, `\u12x4`}
		for _, in := range inputs {
			if _, ok := decodeSingleUnicodeEscape([]byte(in)); ok {
				t.Fatalf("decodeSingleUnicodeEscape(%q) unexpectedly succeeded", in)
			}
		}
	})

	t.Run("unescapeToUTF8 rejects non backslash prefix", func(t *testing.T) {
		if inLen, outLen := unescapeToUTF8([]byte("x1"), make([]byte, 8)); inLen != -1 || outLen != -1 {
			t.Fatalf("unescapeToUTF8(non-escape) = (%d, %d), want (-1, -1)", inLen, outLen)
		}
	})
}

// Verifies: SYS-REQ-014 [fuzz]
// MCDC SYS-REQ-014: N/A
func TestFuzzParseStringHarnessCoverage(t *testing.T) {
	if got := FuzzParseString([]byte(`abc`)); got != 1 {
		t.Fatalf("FuzzParseString success path = %d, want 1", got)
	}
	if got := FuzzParseString([]byte(``)); got != 0 {
		t.Fatalf("FuzzParseString empty string path = %d, want 0", got)
	}
	// Per DEFECT-260727-SNGT a lone high surrogate now substitutes U+FFFD (no
	// error), so \uD800 is no longer malformed. Use a truncated low-surrogate
	// escape (\uD800\u) to exercise the genuine malformed-escape path.
	if got := FuzzParseString([]byte(`\uD800\u`)); got != 0 {
		t.Fatalf("FuzzParseString malformed escape path = %d, want 0", got)
	}
}

// Verifies: STK-REQ-001 [malformed]
// MCDC STK-REQ-001: N/A
func TestGetTypeMalformedCompositeTokens(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		wantErr error
	}{
		{name: "unterminated string token", data: `"unterminated`, wantErr: MalformedStringError},
		{name: "unterminated array token", data: `[1,2`, wantErr: MalformedArrayError},
		{name: "unterminated object token", data: `{"a":1`, wantErr: MalformedObjectError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, err := getType([]byte(tc.data), 0)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("getType(%q) error = %v, want %v", tc.data, err, tc.wantErr)
			}
		})
	}
}

// Verifies: SYS-REQ-002 [fuzz]
// MCDC SYS-REQ-002: N/A
// Verifies: SYS-REQ-003 [fuzz]
// MCDC SYS-REQ-003: N/A
// Verifies: SYS-REQ-004 [fuzz]
// MCDC SYS-REQ-004: N/A
// Verifies: SYS-REQ-005 [fuzz]
// MCDC SYS-REQ-005: N/A
// Verifies: SYS-REQ-011 [fuzz]
// MCDC SYS-REQ-011: N/A
// Verifies: SYS-REQ-012 [fuzz]
// MCDC SYS-REQ-012: N/A
// Verifies: SYS-REQ-015 [fuzz]
// MCDC SYS-REQ-015: N/A
func TestAdditionalFuzzHarnessCoverage(t *testing.T) {
	if got := FuzzParseInt([]byte(`12`)); got != 1 {
		t.Fatalf("FuzzParseInt success path = %d, want 1", got)
	}
	if got := FuzzParseInt([]byte(`1.2`)); got != 0 {
		t.Fatalf("FuzzParseInt failure path = %d, want 0", got)
	}

	if got := FuzzParseBool([]byte(`true`)); got != 1 {
		t.Fatalf("FuzzParseBool success path = %d, want 1", got)
	}
	if got := FuzzParseBool([]byte(`truthy`)); got != 0 {
		t.Fatalf("FuzzParseBool failure path = %d, want 0", got)
	}

	if got := FuzzGetString([]byte(`{"test":"value"}`)); got != 1 {
		t.Fatalf("FuzzGetString success path = %d, want 1", got)
	}
	if got := FuzzGetString([]byte(`{"other":"value"}`)); got != 0 {
		t.Fatalf("FuzzGetString failure path = %d, want 0", got)
	}

	if got := FuzzGetFloat([]byte(`{"test":1.5}`)); got != 1 {
		t.Fatalf("FuzzGetFloat success path = %d, want 1", got)
	}
	if got := FuzzGetFloat([]byte(`{"test":"value"}`)); got != 0 {
		t.Fatalf("FuzzGetFloat failure path = %d, want 0", got)
	}

	if got := FuzzGetInt([]byte(`{"test":2}`)); got != 1 {
		t.Fatalf("FuzzGetInt success path = %d, want 1", got)
	}
	if got := FuzzGetInt([]byte(`{"test":2.5}`)); got != 0 {
		t.Fatalf("FuzzGetInt failure path = %d, want 0", got)
	}

	if got := FuzzGetBoolean([]byte(`{"test":true}`)); got != 1 {
		t.Fatalf("FuzzGetBoolean success path = %d, want 1", got)
	}
	if got := FuzzGetBoolean([]byte(`{"test":1}`)); got != 0 {
		t.Fatalf("FuzzGetBoolean failure path = %d, want 0", got)
	}

	if got := FuzzGetUnsafeString([]byte(`{"test":"value"}`)); got != 1 {
		t.Fatalf("FuzzGetUnsafeString success path = %d, want 1", got)
	}
	if got := FuzzGetUnsafeString([]byte(`{"other":"value"}`)); got != 0 {
		t.Fatalf("FuzzGetUnsafeString failure path = %d, want 0", got)
	}
}

// =============================================================================
// Code MC/DC gap closure tests
// =============================================================================

// Verifies: SYS-REQ-035 [boundary]
// Code MC/DC gap: parser.go:810 Delete
// Drive nextToken(remainedValue) > -1 to TRUE so all three terms in the
// conjunction are evaluated. This requires deleting the last field in an
// object where a trailing comma precedes the closing brace.
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestCodeMCDC_DeleteTrailingCommaRemoval(t *testing.T) {
	const unfinished = `{"a":1,"b":2,`
	if got := Delete([]byte(unfinished), "b"); string(got) != unfinished {
		t.Fatalf("Delete changed unfinished input: %q", got)
	}
	// Delete the last key "b" from {"a":1,"b":2}.
	// After removing "b":2, remainedValue starts with "}", nextToken > -1,
	// remainedValue[nextToken] == '}', and data[prevTok] == ','.
	// This exercises the TRUE branch of the conjunction at line 810.
	got := string(Delete([]byte(`{"a":1,"b":2}`), "b"))
	if got != `{"a":1}` {
		t.Fatalf("Delete trailing comma removal = %q, want %q", got, `{"a":1}`)
	}

	// Also test deleting a middle key so the conjunction is FALSE
	// (nextToken > -1 is TRUE but remainedValue[nextToken] != '}').
	got2 := string(Delete([]byte(`{"a":1,"b":2,"c":3}`), "b"))
	if got2 != `{"a":1,"c":3}` {
		t.Fatalf("Delete middle key = %q, want %q", got2, `{"a":1,"c":3}`)
	}
}

// Verifies: SYS-REQ-001 [boundary]
// Code MC/DC gap: parser.go:325 searchKeys
// Drive keyLen >= 3 so the second and third terms of the disjunction
// (keys[level][0] != '[' and keys[level][keyLen-1] != ']') are evaluated.
// A key like "abc" has keyLen=3, starts with 'a' != '[', so the second
// term is TRUE and short-circuits. A key like "[ab" has keyLen=3, starts
// with '[', but does not end with ']', so the third term is TRUE.
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_SearchKeysArrayKeyValidation(t *testing.T) {
	// Key "abc" has keyLen=3, keys[level][0]='a' != '[' => TRUE (second term)
	_, _, _, err := Get([]byte(`[1,2,3]`), "abc")
	if err == nil {
		t.Fatal("Get with non-bracket array key should return error")
	}

	// Key "[ab" has keyLen=3, starts with '[', ends with 'b' != ']' => third term TRUE
	_, _, _, err = Get([]byte(`[1,2,3]`), "[ab")
	if err == nil {
		t.Fatal("Get with malformed bracket key should return error")
	}

	// Key "[0]" has keyLen=3, starts with '[', ends with ']' => all three terms FALSE
	// This is the valid path.
	val, typ, end, err := Get([]byte(`[10,20,30]`), "[0]")
	if err != nil {
		t.Fatalf("Get with valid array index error: %v", err)
	}
	if string(val) != "10" || typ != Number || end != 3 || cap(val) != len(val) {
		t.Fatalf("Get [0] = %q, want %q", string(val), "10")
	}
}

// Verifies: SYS-REQ-001 [boundary]
// Code MC/DC gap: parser.go:287 searchKeys keyLevel == level-1
// Drive keyLevel == level-1 to TRUE. This happens during normal nested key
// lookup where the first key matches and we descend into a nested object.
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_SearchKeysKeyLevelMatch(t *testing.T) {
	// Two-level path: first key matches at level 1 (keyLevel becomes 1),
	// then at level 2, keyLevel == level-1 == 1 is TRUE for the second key.
	data := []byte(`{"a":{"b":42}}`)
	val, typ, end, err := Get(data, "a", "b")
	if err != nil {
		t.Fatalf("Get nested path error: %v", err)
	}
	if string(val) != "42" || typ != Number || end != 12 || cap(val) != len(val) {
		t.Fatalf("Get nested path = %q, want %q", string(val), "42")
	}
}

// Verifies: SYS-REQ-008 [boundary]
// Code MC/DC gap: parser.go:491 EachKey data[i] == '{'
// Drive data[i] == '{' to FALSE after an unmatched key. This happens when
// the value after an unmatched key is NOT an object (e.g., a number, string,
// array, or boolean).
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestCodeMCDC_EachKeyNonObjectUnmatchedValue(t *testing.T) {
	// The key "skip" has a number value (not '{'), so data[i] == '{' is FALSE.
	checkEachKeyWithMissingPath(t, []byte(`{"skip":123,"want":"yes"}`), [][]string{{"want"}}, false)
	var found bool
	EachKey([]byte(`{"skip":123,"want":"yes"}`), func(idx int, value []byte, vt ValueType, err error) {
		if string(value) == "yes" {
			found = true
		}
	}, []string{"want"})
	if !found {
		t.Fatal("EachKey should find 'want' after skipping non-object value")
	}

	// Also test with array value (not '{')
	var found2 bool
	EachKey([]byte(`{"skip":[1,2],"want":"yes"}`), func(idx int, value []byte, vt ValueType, err error) {
		if string(value) == "yes" {
			found2 = true
		}
	}, []string{"want"})
	if !found2 {
		t.Fatal("EachKey should find 'want' after skipping array value")
	}
}

// Verifies: SYS-REQ-001 [boundary]
// Code MC/DC gap: parser.go:945 getType end == -1
// Drive end == -1 to FALSE. tokenEnd returns -1 only when the data is
// empty. For a non-empty numeric/boolean/null value with a proper delimiter,
// end > 0. This is exercised by normal Get on a properly terminated value.
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_GetTypeTokenEndNotNegative(t *testing.T) {
	// A normal number with a comma delimiter makes tokenEnd return a positive value.
	val, dt, end, err := Get([]byte(`{"a":42,"b":1}`), "a")
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if dt != Number || end != 7 || cap(val) != len(val) {
		t.Fatalf("Get type = %v, want Number", dt)
	}
	if string(val) != "42" {
		t.Fatalf("Get value = %q, want %q", string(val), "42")
	}

	// A boolean with closing brace delimiter
	val2, dt2, _, err2 := Get([]byte(`{"a":true}`), "a")
	if err2 != nil {
		t.Fatalf("Get boolean error: %v", err2)
	}
	if dt2 != Boolean {
		t.Fatalf("Get boolean type = %v, want Boolean", dt2)
	}
	if string(val2) != "true" {
		t.Fatalf("Get boolean value = %q, want %q", string(val2), "true")
	}
}

// Verifies: SYS-REQ-006 [boundary]
// Code MC/DC gap: parser.go:1073 ArrayEach o == 0 (FALSE branch)
// and parser.go:1077 ArrayEach t != NotExist (TRUE branch)
// Normal ArrayEach iteration has o > 0 and t != NotExist.
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestCodeMCDC_ArrayEachNormalIteration(t *testing.T) {
	var values []string
	_, err := ArrayEach([]byte(`[1,2,3]`), func(value []byte, dataType ValueType, offset int, err error) {
		if err != nil || dataType != Number || offset != 1+2*len(values) {
			t.Fatalf("array callback %d: %v at %d, %v", len(values), dataType, offset, err)
		}
		values = append(values, string(value))
	})
	if err != nil {
		t.Fatalf("ArrayEach error: %v", err)
	}
	if len(values) != 3 {
		t.Fatalf("ArrayEach count = %d, want 3", len(values))
	}
	if values[0] != "1" || values[1] != "2" || values[2] != "3" {
		t.Fatalf("ArrayEach values = %v, want [1 2 3]", values)
	}
}

// Verifies: SYS-REQ-006 [boundary]
// Code MC/DC gap: parser.go:1081 ArrayEach e != nil (FALSE branch)
// Normal iteration where Get returns no error has e == nil.
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestCodeMCDC_ArrayEachNoError(t *testing.T) {
	var gotErr bool
	calls := 0
	_, err := ArrayEach([]byte(`["a","b"]`), func(value []byte, dataType ValueType, offset int, err error) {
		if calls >= 2 || dataType != String || string(value) != []string{"a", "b"}[calls] || offset != 3+4*calls {
			t.Fatalf("callback %d: %q %v at %d", calls, value, dataType, offset)
		}
		calls++
		if err != nil {
			gotErr = true
		}
	})
	if err != nil {
		t.Fatalf("ArrayEach error: %v", err)
	}
	if calls != 2 {
		t.Fatalf("got %d callbacks", calls)
	}
	if gotErr {
		t.Fatal("ArrayEach callback should not receive error for valid input")
	}
}

// Verifies: SYS-REQ-001 [boundary]
// Code MC/DC gap: parser.go:61 findKeyStart ln > 0 with data[i] == '['
// Drive the branch where data starts with '[' (array root).
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_FindKeyStartArrayRoot(t *testing.T) {
	// When data starts with '[', findKeyStart enters the array branch.
	// This drives data[i] == '[' to TRUE.
	offset, err := findKeyStart([]byte(`[{"a":1}]`), "a")
	if err == nil && offset < 0 {
		t.Fatalf("successful lookup with negative offset %d", offset)
	}
	if v, typ, end, err := Get([]byte(`[{"a":1}]`), "[0]", "a"); string(v) != "1" || typ != Number || end != 7 || err != nil || cap(v) != len(v) {
		t.Fatalf("indexed array member: %s %v %d %v", v, typ, end, err)
	}
}

// Verifies: SYS-REQ-035 [boundary]
// Code MC/DC gap: parser.go:800 Delete data[endOffset+tokEnd] == ']'
// Drive data[endOffset+tokEnd] == ']' to FALSE in the array-element
// deletion branch. This happens when deleting the first element of an array
// where the next delimiter is a comma, not ']'.
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestCodeMCDC_DeleteArrayFirstElement(t *testing.T) {
	const unfinished = `[1,2,`
	if got := Delete([]byte(unfinished), "[0]"); string(got) != unfinished {
		t.Fatalf("Delete changed unfinished input: %q", got)
	}
	// Delete [0] from [1,2,3] -- the delimiter after "1" is ',' not ']'
	got := string(Delete([]byte(`[1,2,3]`), "[0]"))
	if got != `[2,3]` {
		t.Fatalf("Delete array first element = %q, want %q", got, `[2,3]`)
	}

	// Delete [1] from [1,2,3] -- the delimiter after "2" is ',' not ']'
	got2 := string(Delete([]byte(`[1,2,3]`), "[1]"))
	if got2 != `[1,3]` {
		t.Fatalf("Delete array middle element = %q, want %q", got2, `[1,3]`)
	}
}

// Verifies: SYS-REQ-014 [boundary]
// Code MC/DC gap: escape.go:149 Unescape for len(in) > 0
// Drive the loop body. A string with an escape sequence enters the loop.
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func TestCodeMCDC_UnescapeLoopEntry(t *testing.T) {
	// A string with a backslash-n escape forces the Unescape loop
	result, err := Unescape([]byte(`hello\nworld`), make([]byte, 32))
	if err != nil {
		t.Fatalf("Unescape error: %v", err)
	}
	if string(result) != "hello\nworld" {
		t.Fatalf("Unescape = %q, want %q", string(result), "hello\nworld")
	}

	// Also test with multiple escapes to exercise loop re-entry
	result2, err2 := Unescape([]byte(`a\tb\nc`), make([]byte, 32))
	if err2 != nil {
		t.Fatalf("Unescape multiple escapes error: %v", err2)
	}
	checkEscapedBodyRoundTrip(t, string(result2))
	if string(result2) != "a\tb\nc" {
		t.Fatalf("Unescape multiple = %q, want %q", string(result2), "a\tb\nc")
	}
}

// Verifies: SYS-REQ-007 [boundary]
// Code MC/DC gap: parser.go:1138 ObjectEach offset < len(data)
// Normal ObjectEach iteration has offset < len(data) TRUE.
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func TestCodeMCDC_ObjectEachLoopEntry(t *testing.T) {
	var keys []string
	err := ObjectEach([]byte(`{"a":1,"b":2}`), func(key []byte, value []byte, dataType ValueType, offset int) error {
		if len(keys) >= 2 || string(key) != []string{"a", "b"}[len(keys)] || dataType != Number || string(value) != []string{"1", "2"}[len(keys)] {
			t.Fatalf("unexpected object entry: %q = %q (%v)", key, value, dataType)
		}
		keys = append(keys, string(key))
		return nil
	})
	if err != nil {
		t.Fatalf("ObjectEach error: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("ObjectEach key count = %d, want 2", len(keys))
	}
}

// Verifies: SYS-REQ-035 [boundary]
// Code MC/DC gap: parser.go:778 Delete space-comma handling
// Drive the case where data[endOffset+tokEnd] == ' ' and
// len(data) > endOffset+tokEnd+1 but data[endOffset+tokEnd+1] != ','
// (the third condition is FALSE).
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestCodeMCDC_DeleteSpaceBeforeComma(t *testing.T) {
	const unfinished = `{"a":1 ,`
	if got := Delete([]byte(unfinished), "a"); string(got) != unfinished {
		t.Fatalf("Delete changed unfinished input: %q", got)
	}
	// Delete "a" from {"a":1 ,"b":2} where there's a space before the comma.
	got := string(Delete([]byte(`{"a":1 ,"b":2}`), "a"))
	if got != `{"b":2}` {
		t.Fatalf("Delete space-comma = %q, want %q", got, `{"b":2}`)
	}

	// Delete "a" from {"a":1 } where space is followed by '}' not ','
	// This makes data[endOffset+tokEnd+1] == '}' != ','
	got2 := string(Delete([]byte(`{"a":1 }`), "a"))
	// With only one key and space before closing brace, the space-comma
	// branch is entered but the comma check is FALSE, so it falls through.
	if got2 != `{ }` {
		t.Fatalf("Delete trailing space = %q", got2)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// Code MC/DC gap: parser.go:497 EachKey i < ln
// Normal EachKey iteration has i < ln TRUE.
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestCodeMCDC_EachKeyLoopBound(t *testing.T) {
	checkEachKeyWithMissingPath(t, []byte(`{"a":1,"b":2}`), [][]string{{"a"}, {"b"}}, false)
	var count int
	EachKey([]byte(`{"a":1,"b":2}`), func(idx int, value []byte, vt ValueType, err error) {
		count++
	}, []string{"a"}, []string{"b"})
	if count != 2 {
		t.Fatalf("EachKey loop count = %d, want 2", count)
	}
}

// =============================================================================
// Code MC/DC gap closure tests — round 2 (100% target)
// =============================================================================

// Verifies: SYS-REQ-035 [boundary]
// Exercise trailing-comma cleanup and the empty-remainder guard separately.
// The array counterpart is covered by TestDeleteClosedArrayWithTrailingComma.
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestCodeMCDC_DeleteConjunctionFullMCDC(t *testing.T) {
	t.Run("TTT: trailing comma malformed JSON", func(t *testing.T) {
		// {"a":1,"b":2,} — after deleting "b", the comma after "2" advances
		// endOffset past it, so remainedValue = "}". prevTok is the comma
		// before "b" key. All three conditions TRUE => trailing comma removed.
		got := string(Delete([]byte(`{"a":1,"b":2,}`), "b"))
		if got != `{"a":1}` {
			t.Fatalf("Delete TTT = %q, want %q", got, `{"a":1}`)
		}
	})

	t.Run("F: malformed whitespace-only remainder", func(t *testing.T) {
		const doc = `{"a":1,  `
		if got := string(Delete([]byte(doc), "a")); got != doc {
			t.Fatalf("truncated object changed to %q", got)
		}
	})

	t.Run("TF: delete middle key", func(t *testing.T) {
		// {"a":1,"b":2,"c":3} — after deleting "b", remainder starts
		// with "c":3}, nextToken finds '"' not '}'. Second condition FALSE.
		got := string(Delete([]byte(`{"a":1,"b":2,"c":3}`), "b"))
		if got != `{"a":1,"c":3}` {
			t.Fatalf("Delete TF = %q, want %q", got, `{"a":1,"c":3}`)
		}
	})

	t.Run("TTF: delete single key", func(t *testing.T) {
		// {"a":1} — after deleting "a", remainder = "}",
		// remainedValue[0]=='}'=TRUE, but prevTok is '{' not ','. Third FALSE.
		got := string(Delete([]byte(`{"a":1}`), "a"))
		if got != `{}` {
			t.Fatalf("Delete TTF = %q, want %q", got, `{}`)
		}
	})
}

// Verifies: SYS-REQ-001 [boundary]
// Code MC/DC gap: parser.go:289 searchKeys keyLevel == level-1
// Drive keyLevel != level-1 (FALSE branch).
// Use duplicate keys so keyLevel advances past the expected level.
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_SearchKeysKeyLevelMismatch(t *testing.T) {
	// In {"a":1,"a":{"b":2}}, searching for ["a","b"]:
	// First "a" at level 1 matches keys[0], keyLevel becomes 1.
	// Second "a" at level 1: equalStr matches keys[0]="a", but
	// keyLevel(1) != level-1(0) — FALSE branch exercised.
	// Then we descend into {"b":2} and find "b".
	val, typ, end, err := Get([]byte(`{"a":1,"a":{"b":2}}`), "a", "b")
	if err != nil {
		t.Fatalf("Get duplicate-key path error: %v", err)
	}
	if string(val) != "2" || typ != Number || end != 17 || cap(val) != len(val) {
		t.Fatalf("Get duplicate-key path = %q, want %q", string(val), "2")
	}
}

// Verifies: SYS-REQ-001 [boundary]
// Code MC/DC gap: parser.go:327 searchKeys keys[level][0] != '['
// Drive keys[level][0] != '[' to TRUE independently.
// Use a key with keyLen >= 3 that does NOT start with '['.
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_SearchKeysArrayKeyNotBracket(t *testing.T) {
	// Key "abc" has keyLen=3 (>= 3 so first term is FALSE),
	// and keys[level][0]='a' != '[' (second term is TRUE).
	_, _, _, err := Get([]byte(`[1,2,3]`), "abc")
	if err == nil {
		t.Fatal("Get with non-bracket key on array should fail")
	}

	// Key "a[0" has keyLen=3 (>= 3), keys[level][0]='a' != '[' (TRUE).
	_, _, _, err = Get([]byte(`[1,2,3]`), "a[0")
	if err == nil {
		t.Fatal("Get with malformed key should fail")
	}

	// Drive keys[level][0] == '[' (FALSE) with keyLen >= 3
	// AND keys[level][keyLen-1] != ']' (TRUE): key "[ab"
	_, _, _, err = Get([]byte(`[1,2,3]`), "[ab")
	if err == nil {
		t.Fatal("Get with bracket key without closing bracket should fail")
	}

	// All three terms FALSE: valid index "[0]"
	val, typ, end, err := Get([]byte(`[10,20,30]`), "[1]")
	if err != nil {
		t.Fatalf("Get valid array index error: %v", err)
	}
	if string(val) != "20" || typ != Number || end != 6 || cap(val) != len(val) {
		t.Fatalf("Get [1] = %q, want %q", string(val), "20")
	}
}

// Verifies: SYS-REQ-035 [boundary]
// Code MC/DC gap: parser.go:801 Delete data[endOffset+tokEnd] == ']' && data[tokStart] == ','
// Full MC/DC for the array-branch elif at line 801.
// Need (T,T) => T and (F,?) => F:
//
//	(T,T): delete last element from [1,2] — delimiter is ']' and preceding comma exists.
//	(F):   delete from [1 ] — the next byte is whitespace, not ']'.
//
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestCodeMCDC_DeleteArrayElifMCDC(t *testing.T) {
	const unfinished = `[1,2 `
	if got := Delete([]byte(unfinished), "[1]"); string(got) != unfinished {
		t.Fatalf("Delete changed unfinished input: %q", got)
	}
	t.Run("TT: delete last array element", func(t *testing.T) {
		// Delete [1] from [1,2]: delimiter after "2" is ']', comma before "2" exists.
		got := string(Delete([]byte(`[1,2]`), "[1]"))
		if got != `[1]` {
			t.Fatalf("Delete [1] from [1,2] = %q, want %q", got, `[1]`)
		}
	})

	t.Run("F: whitespace before array close", func(t *testing.T) {
		// The delimiter at the token end is whitespace. The later scan
		// finds no comma and the direct ']' comparison is false.
		got := string(Delete([]byte(`[1 ]`), "[0]"))
		if got != `[ ]` {
			t.Fatalf("Delete [0] from [1 ] = %q, want %q", got, `[ ]`)
		}
	})

	t.Run("F: multi-element first", func(t *testing.T) {
		// Delete [0] from [1,2,3]: delimiter after "1" is ',' not ']'.
		// First if catches comma, elif not reached.
		got := string(Delete([]byte(`[1,2,3]`), "[0]"))
		if got != `[2,3]` {
			t.Fatalf("Delete [0] from [1,2,3] = %q, want %q", got, `[2,3]`)
		}
	})
}

// =============================================================================
// Code-level MC/DC supplement tests.
// =============================================================================
//
// These tests drive specific branch combinations reported as gaps by
// `proof mcdc report --view hotspots`. They target:
//   - lastToken / tokenStart / tokenEnd whitespace branches
//   - createInsertComponent / calcAllocateSpace (len(keys[i]) > 0)

// -----------------------------------------------------------------------------
// tokenStart / tokenEnd — direct unit tests to drive the short-circuit gaps.
// These helpers are reachable from the parser but the short-circuit operands
// only fire under very specific trailing/leading byte patterns, so we drive
// them directly here.
// -----------------------------------------------------------------------------

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartDirect(t *testing.T) {
	// Each input ends with the targeted delimiter byte, so tokenStart's
	// for-loop returns that index with the corresponding c != <delim>
	// operand as the independent flipper.
	cases := map[byte]int{
		'\n': tokenStart([]byte("abc\n")), // 10
		'\r': tokenStart([]byte("abc\r")), // 13
		'\t': tokenStart([]byte("abc\t")), // 9
	}
	for delim, got := range cases {
		doc := []byte(`{"a":` + string(delim) + `123}`)
		if v, k, end, e := Get(doc, "a"); e != nil || string(v) != "123" || k != Number || end != len(doc)-1 || cap(v) != len(v) {
			t.Errorf("%q: %q, %v, %d, %v", doc, v, k, end, e)
		}
		if got != 3 {
			t.Errorf("tokenStart with trailing %q returned %d, want 3", delim, got)
		}
	}
	// Baseline row: no delimiter present, falls through to return 0.
	if got := tokenStart([]byte("abc")); got != 0 {
		t.Errorf("tokenStart(abc) = %d, want 0", got)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenEndDirect(t *testing.T) {
	// tokenEnd scans forward looking for a delimiter. Drive the c != 9
	// (TAB) operand as the independent flipper.
	if got := tokenEnd([]byte("abc\t")); got != 3 {
		t.Errorf("tokenEnd(abc\\t) = %d, want 3", got)
	}
	doc := []byte("{\"a\":123\t}")
	if v, k, end, e := Get(doc, "a"); e != nil || string(v) != "123" || k != Number || end != len(doc)-2 || cap(v) != len(v) {
		t.Errorf("%q: %q, %v, %d, %v", doc, v, k, end, e)
	}
}

// -----------------------------------------------------------------------------
// lastToken / tokenStart / tokenEnd — drive each whitespace branch.
// `lastToken` is reached via Set on a top-level key of a non-empty object that
// has trailing whitespace; `tokenStart`/`tokenEnd` are reached via Get on
// inputs whose first/last bytes are the targeted whitespace.
// -----------------------------------------------------------------------------

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenNewline(t *testing.T) {
	// Set a top-level key on an object with trailing '\n' whitespace forces
	// lastToken to walk past '\n' (c == '\n' = T branch).
	if got, err := Set([]byte("{\"a\":1}\n"), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42}\n" {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenCarriageReturn(t *testing.T) {
	if got, err := Set([]byte("{\"a\":1}\r"), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42}\r" {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenTab(t *testing.T) {
	if got, err := Set([]byte("{\"a\":1}\t"), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42}\t" {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_LastTokenSpace(t *testing.T) {
	// Space is the already-covered T branch; keep it as the baseline row.
	if got, err := Set([]byte("{\"a\":1} "), []byte(`42`), "b"); err != nil || string(got) != "{\"a\":1,\"b\":42} " {
		t.Fatalf("insertion: %q, %v", got, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartNewline(t *testing.T) {
	// Leading '\n' before the value exercises the c != 10 short-circuit gap
	// in tokenStart (parser.go:173).
	if v, k, end, err := Get([]byte("\n{\"a\":1}"), "a"); err != nil || k != Number || string(v) != "1" || end != 7 || cap(v) != len(v) {
		t.Fatalf("selection: %q, %v, %d, %v", v, k, end, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartCarriageReturn(t *testing.T) {
	if v, k, end, err := Get([]byte("\r{\"a\":1}"), "a"); err != nil || k != Number || string(v) != "1" || end != 7 || cap(v) != len(v) {
		t.Fatalf("selection: %q, %v, %d, %v", v, k, end, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenStartTab(t *testing.T) {
	if v, k, end, err := Get([]byte("\t{\"a\":1}"), "a"); err != nil || k != Number || string(v) != "1" || end != 7 || cap(v) != len(v) {
		t.Fatalf("selection: %q, %v, %d, %v", v, k, end, err)
	}
}

// Verifies: SYS-REQ-001 [mcdc]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func TestCodeMCDC_TokenEndTab(t *testing.T) {
	// A bare scalar terminated by TAB drives the c != 9 branch in tokenEnd
	// (parser.go:53).
	if _, _, _, err := Get([]byte("1\t")); err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	doc := []byte("{\"a\":1\t}")
	if v, k, end, e := Get(doc, "a"); e != nil || string(v) != "1" || k != Number || end != len(doc)-2 || cap(v) != len(v) {
		t.Errorf("%q: %q, %v, %d, %v", doc, v, k, end, e)
	}
}

// -----------------------------------------------------------------------------
// createInsertComponent / calcAllocateSpace — direct call to drive the
// `len(keys[i]) > 0` short-circuit gap with an empty intermediate key.
// -----------------------------------------------------------------------------

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_CreateInsertComponentEmptyKey(t *testing.T) {
	// Direct invocation with an empty-string intermediate key drives the
	// `len(keys[i]) > 0` operand to F.
	keys := []string{"a", "", "b"}
	got := createInsertComponent(keys, []byte(`42`), false, false)
	if len(got) == 0 {
		t.Fatal("expected non-empty result from createInsertComponent")
	}
	if out, err := Set([]byte(`{"keep":1}`), []byte("42"), keys...); err != nil || string(out) != `{"keep":1,"a":{"":{"b":42}}}` {
		t.Fatalf("empty key insertion: %q, %v", out, err)
	}
}

// Verifies: SYS-REQ-009 [mcdc]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCodeMCDC_CalcAllocateSpaceEmptyKey(t *testing.T) {
	keys := []string{"a", "", "b"}
	if got := calcAllocateSpace(keys, []byte(`42`), false, false); got <= 0 {
		t.Fatalf("expected positive allocation, got %d", got)
	}
	if out, err := Set([]byte(`{"keep":1}`), []byte("42"), keys...); err != nil || string(out) != `{"keep":1,"a":{"":{"b":42}}}` {
		t.Fatalf("empty key insertion: %q, %v", out, err)
	}
}

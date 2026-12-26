package jsonparser

import (
	"encoding/json"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-048, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068
func TestEditRequiresMemberBoundary(t *testing.T) {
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
func TestDeleteRequiresClosedParent(t *testing.T) {
	for _, doc := range []string{`{"a":1,`, `{"a":1,"b":]}`, `{"a":1, "b":[}`} {
		if out, found := DeleteFound([]byte(doc), "a"); found || string(out) != doc {
			t.Errorf("DeleteFound(%s)=%q,%v", doc, out, found)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-051, SYS-REQ-068
func TestMissingLeafChecksAncestorDelimiters(t *testing.T) {
	for _, doc := range []string{`{"a":{"b":{}, "x":]}}`, `{"a":{"b":1,"x":[}}`, `{"a":{"b":{}`} {
		if out, err := Set([]byte(doc), []byte("2"), "a", "b", "c"); err == nil || out != nil {
			t.Errorf("Set(%s)=%q,%v", doc, out, err)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-115 [property]
// reqproof:proptest parser.mutationPrefix
func TestEditAfterCompleteSibling(t *testing.T) {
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
func TestEmptyMutationBoundary(t *testing.T) {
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
	for _, doc := range []string{`{"a":true{}}`, `{"a":1 2}`, `{"a":1,,}`, `{"a":false,"b"}`, `{"a":[1 2]}`} {
		if out, err := Set([]byte(doc), []byte("2"), "new"); err == nil || out != nil {
			t.Errorf("inserted after malformed sibling %q -> %q, %v", doc, out, err)
		}
	}
	if mutationPrefix(DefaultConfig, []byte("true"), beforeInsertion) {
		t.Error("scalar is not an open parent")
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-118
func TestEditStaysInFirstRoot(t *testing.T) {
	for _, doc := range []string{`{"a":1}{{"ok":[1]}}`, `123{"a":{"ok":[1]}}`, `"str"{"a":{"ok":[1]}}`, `{"a":{"bad","ok":[1]}}`, `{"a":{:"ok":[1]}}`} {
		data := []byte(doc)
		path := []string{"a", "ok"}
		if out, err := Set(data, []byte("2"), path...); err == nil || out != nil {
			t.Errorf("Set(%s) = %q, %v", doc, out, err)
		}
		if out, err := Append(data, []byte("2"), path...); err == nil || out != nil {
			t.Errorf("Append(%s) = %q, %v", doc, out, err)
		}
		if out, found := DeleteFound(data, path...); found || string(out) != doc || string(data) != doc {
			t.Errorf("DeleteFound(%s) = %q, %t", doc, out, found)
		}
	}
}

// Verifies: SYS-REQ-035, SYS-REQ-048, SYS-REQ-050, SYS-REQ-056
func TestDeleteRequiresEveryEnclosingClose(t *testing.T) {
	for _, tc := range []struct {
		doc, key string
	}{
		{`{"outer":{"a":1}`, "a"},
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
// reqproof:proptest parser.mutationPrefix
func TestControlBytesCannotAuthorizeEdits(t *testing.T) {
	for b := byte(0); b < 32; b++ {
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
			if out, err := Set(data, []byte("2"), "ok"); err == nil || out != nil {
				t.Fatalf("Set(%q) = %q, %v", doc, out, err)
			}
			if out, found := DeleteFound(data, "ok"); found || string(out) != doc {
				t.Fatalf("DeleteFound(%q) = %q, %v", doc, out, found)
			}
		}
	}
}

package jsonparser

import (
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-035, SYS-REQ-048, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068
func TestEditRequiresMemberBoundary(t *testing.T) {
	for _, doc := range []string{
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
// reqproof:proptest parser.mutationMemberBoundary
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
	for _, prefix := range []string{"", " ", ",", " \t, "} {
		if mutationMemberBoundary([]byte(prefix)) {
			t.Errorf("accepted empty prefix %q", prefix)
		}
	}
	if mutationEnd(DefaultConfig, nil) != -1 {
		t.Fatal("empty input has no composite end")
	}
}

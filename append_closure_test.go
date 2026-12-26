package jsonparser

import (
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-110, SYS-REQ-051, SYS-REQ-068
func TestAppendRequiresClosedArray(t *testing.T) {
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
func TestInsertionShapeFollowsFirstSelector(t *testing.T) {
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
func TestEditsRejectCrossedObjectDelimiters(t *testing.T) {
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

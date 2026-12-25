// Run a single case by name with go test on this file. It uses only APIs
// shared by the historical pre-fix revisions and the current package.
package regression_test

import (
	"github.com/buger/jsonparser"
	"testing"
)

// Verifies: SYS-REQ-016, SYS-REQ-009
func TestKI1EmptyComponent(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("empty path component panicked: %v", p)
		}
	}()
	v, typ, end, err := jsonparser.Get([]byte(`[1]`), "")
	if v != nil || typ != jsonparser.NotExist || end != -1 || err != jsonparser.KeyPathNotFoundError {
		t.Fatalf("empty component on array: (%q, %v, %d, %v)", v, typ, end, err)
	}
	got, err := jsonparser.Set([]byte(`{}`), []byte("1"), "")
	if err != nil || string(got) != `{"":1}` {
		t.Fatalf("empty member creation: (%s, %v)", got, err)
	}
}

// Verifies: SYS-REQ-015, SYS-REQ-039
func TestKI2SignOnly(t *testing.T) {
	if got, err := jsonparser.ParseInt([]byte("-")); got != 0 || err != jsonparser.MalformedValueError {
		t.Fatalf("sign alone yielded (%d, %v), want zero and MalformedValueError", got, err)
	}
}

// Verifies: SYS-REQ-009
func TestKI3ContainerMismatch(t *testing.T) {
	got, err := jsonparser.Set([]byte(`{"a":{"b":1},"keep":2}`), []byte("9"), "a", "[5]")
	if err != nil || string(got) != `{"a":[9],"keep":2}` {
		t.Fatalf("nested array creation: (%s, %v)", got, err)
	}
}

// Verifies: SYS-REQ-110
func TestKI4RootAppend(t *testing.T) {
	got, err := jsonparser.Set([]byte(`[1,2]`), []byte("9"), "[5]")
	if err != nil || string(got) != `[1,2,9]` {
		t.Fatalf("out-of-range root append: (%s, %v)", got, err)
	}
}

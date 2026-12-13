package jsonparser_test

import (
	"testing"

	jp "github.com/buger/jsonparser"
)

// Keep these declarations assignable to the original function types.
var (
	_ func([]byte) (float64, error)            = jp.ParseFloat
	_ func([]byte, ...string) (float64, error) = jp.GetFloat
)

// Verifies: SYS-REQ-117 [boundary]
func TestFloatOverflowCompatibility(t *testing.T) {
	for _, token := range []string{"1e400", "-1e400", "1.7976931348623159e308"} {
		if v, err := jp.ParseFloat([]byte(token)); v != 0 || err != jp.MalformedValueError {
			t.Errorf("ParseFloat(%s) = %v, %v, want zero and MalformedValueError", token, v, err)
		}
		doc := []byte(`{"values":[` + token + `]}`)
		if v, err := jp.GetFloat(doc, "values", "[0]"); v != 0 || err != jp.MalformedValueError {
			t.Errorf("GetFloat(%s) = %v, %v, want zero and MalformedValueError", doc, v, err)
		}
	}
}

// Verifies: SYS-REQ-004, SYS-REQ-117 [boundary]
func TestFloatLookupErrors(t *testing.T) {
	doc := []byte(`{"v":[null,true,"1e400",{},[]]}`)
	for _, key := range []string{"[0]", "[1]", "[2]", "[3]", "[4]", "[5]"} {
		want, wantErr := jp.GetFloat(doc, "v", key)
		got, err := jp.GetFloatWithRangeError(doc, "v", key)
		if wantErr == nil || err == nil || got != want || err.Error() != wantErr.Error() {
			t.Errorf("lookup %s = %v, %v, want %v, %v", key, got, err, want, wantErr)
		}
		if (wantErr == jp.NullValueError || wantErr == jp.KeyPathNotFoundError) && err != wantErr {
			t.Errorf("lookup %s lost the original error sentinel", key)
		}
	}
}

package jsonparser_test

import (
	"math"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Keep these declarations assignable to the original function types.
var (
	_ func([]byte) (float64, error)            = jp.ParseFloat
	_ func([]byte, ...string) (float64, error) = jp.GetFloat
)

// Verifies: SYS-REQ-117 [boundary]
// MCDC SYS-REQ-117: float_token_overflows=T, preserves_legacy_float_overflow=T, returns_signed_infinity_and_overflow_error=T => TRUE
func TestFloatOverflowCompatibility(t *testing.T) {
	for _, token := range []string{"1e400", "-1e400", "1.7976931348623159e308"} {
		if v, err := jp.ParseFloat([]byte(token)); v != 0 || err != jp.MalformedValueError {
			t.Errorf("ParseFloat(%s) = %v, %v, want zero and MalformedValueError", token, v, err)
		}
		doc := []byte(`{"values":[` + token + `]}`)
		sign := 1
		if token[0] == '-' {
			sign = -1
		}
		if v, err := jp.GetFloatWithRangeError(doc, "values", "[0]"); err != jp.OverflowFloatError || !math.IsInf(v, sign) {
			t.Fatalf("range result for %s = %g, %v", token, v, err)
		}
		if v, err := jp.ParseFloatWithRangeError([]byte(token)); err != jp.OverflowFloatError || !math.IsInf(v, sign) {
			t.Fatalf("range parse for %s = %g, %v", token, v, err)
		}
		if v, err := jp.GetFloat(doc, "values", "[0]"); v != 0 || err != jp.MalformedValueError {
			t.Errorf("GetFloat(%s) = %v, %v, want zero and MalformedValueError", doc, v, err)
		}
	}
}

// Verifies: SYS-REQ-004, SYS-REQ-117 [boundary]
// MCDC SYS-REQ-004: addressed_value_is_number=T, raw_number_token_is_float_parseable=T, returns_getfloat_value=T => TRUE
// MCDC SYS-REQ-117: float_token_overflows=F, preserves_legacy_float_overflow=F, returns_signed_infinity_and_overflow_error=F => TRUE [no-action: finite input returns its exact value without a range error]
func TestFloatLookupErrors(t *testing.T) {
	if legacy, err := jp.GetFloat([]byte("1.25")); err != nil || legacy != 1.25 {
		t.Fatalf("legacy = %g, %v", legacy, err)
	}
	if strict, err := jp.GetFloatWithRangeError([]byte("1.25")); err != nil || strict != 1.25 {
		t.Fatalf("range checked = %g, %v", strict, err)
	}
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

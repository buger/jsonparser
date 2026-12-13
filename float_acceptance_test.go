package jsonparser_test

import (
	"math"
	"testing"

	"github.com/buger/jsonparser"
)

// Verifies: STK-REQ-003, STK-REQ-007
// STK-REQ-003:AC-2:acceptance
// STK-REQ-007:AC-2:acceptance
func TestFloatAccessFromDocument(t *testing.T) {
	doc := []byte(`{"a":1e400,"b":-1e400,"c":1e-400,"d":1.5}`)
	for _, tc := range []struct {
		key  string
		want float64
		err  error
	}{
		{"a", math.Inf(1), jsonparser.OverflowFloatError},
		{"b", math.Inf(-1), jsonparser.OverflowFloatError},
		{"c", 0, nil},
		{"d", 1.5, nil},
	} {
		raw, kind, _, err := jsonparser.Get(doc, tc.key)
		if err != nil || kind != jsonparser.Number {
			t.Fatalf("Get(%q) returned type %v and error %v", tc.key, kind, err)
		}
		want, wantErr := tc.want, tc.err
		if wantErr == jsonparser.OverflowFloatError {
			want, wantErr = 0, jsonparser.MalformedValueError
		}
		if got, err := jsonparser.ParseFloat(raw); got != want || err != wantErr {
			t.Errorf("ParseFloat(%s) = %v, %v, want %v, %v", raw, got, err, want, wantErr)
		}
		if got, err := jsonparser.GetFloat(doc, tc.key); got != want || err != wantErr {
			t.Errorf("GetFloat(%q) = %v, %v, want %v, %v", tc.key, got, err, want, wantErr)
		}
		if got, err := jsonparser.ParseFloatWithRangeError(raw); got != tc.want || err != tc.err {
			t.Errorf("ParseFloatWithRangeError(%s) = %v, %v, want %v, %v", raw, got, err, tc.want, tc.err)
		}
		if got, err := jsonparser.GetFloatWithRangeError(doc, tc.key); got != tc.want || err != tc.err {
			t.Errorf("GetFloatWithRangeError(%q) = %v, %v, want %v, %v", tc.key, got, err, tc.want, tc.err)
		}
	}
	if _, err := jsonparser.ParseFloatWithRangeError([]byte("1e+")); err != jsonparser.MalformedValueError {
		t.Errorf("malformed exponent returned %v", err)
	}
	if _, err := jsonparser.GetFloatWithRangeError(doc, "missing"); err != jsonparser.KeyPathNotFoundError {
		t.Errorf("missing field returned %v", err)
	}
}

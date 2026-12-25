package jsonparser_test

import (
	"errors"
	"testing"

	"github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-031, SYS-REQ-028
func TestObjectEachReportsUnterminatedObject(t *testing.T) {
	inputs := []string{
		`{"a":1`,
		`{"a":1,"b":2`,
		`{"a":1,`,
		`{"a":{"b":1}`,
	}
	for _, in := range inputs {
		err := jsonparser.ObjectEach([]byte(in), func(key, value []byte, dataType jsonparser.ValueType, offset int) error {
			return nil
		})
		if !errors.Is(err, jsonparser.MalformedObjectError) {
			t.Errorf("ObjectEach(%q) error = %v, want %v", in, err, jsonparser.MalformedObjectError)
		}
	}

	// Arrays keep reporting the array delimiter.
	for _, in := range []string{`[1,2`} {
		_, err := jsonparser.ArrayEach([]byte(in), func(value []byte, dataType jsonparser.ValueType, offset int, err error) {})
		if !errors.Is(err, jsonparser.MalformedArrayError) {
			t.Errorf("ArrayEach(%q) error = %v, want %v", in, err, jsonparser.MalformedArrayError)
		}
	}
}

package jsonparser_test

import (
	"errors"
	"testing"

	"github.com/buger/jsonparser"
)

// An unterminated object must be reported as a malformed object, not a
// malformed array: the delimiter the parser was looking for is '}'.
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

// A well-formed number that is not an integer is not a malformed value:
// the token is complete, it just does not fit int64.
func TestParseIntReportsNonIntegerNumbers(t *testing.T) {
	notIntegers := []string{"1.9", "1.0", "-1.9", "1e3", "1E3", "1e-3", "0.5", "1.9e2"}
	for _, in := range notIntegers {
		if _, err := jsonparser.ParseInt([]byte(in)); !errors.Is(err, jsonparser.NotIntegerError) {
			t.Errorf("ParseInt(%q) error = %v, want %v", in, err, jsonparser.NotIntegerError)
		}
		if _, err := jsonparser.GetInt([]byte(`{"a":`+in+`}`), "a"); !errors.Is(err, jsonparser.NotIntegerError) {
			t.Errorf("GetInt(%q) error = %v, want %v", in, err, jsonparser.NotIntegerError)
		}
	}

	// Tokens that are not JSON numbers at all keep the malformed-value error.
	malformed := []string{"", "-", "12x", "1.2.3", "+1", "NaN", "0x10", "1e", "1e+", ".5", "1."}
	for _, in := range malformed {
		if _, err := jsonparser.ParseInt([]byte(in)); !errors.Is(err, jsonparser.MalformedValueError) {
			t.Errorf("ParseInt(%q) error = %v, want %v", in, err, jsonparser.MalformedValueError)
		}
	}

	// Integers and overflow keep their existing behaviour.
	if v, err := jsonparser.ParseInt([]byte("-12")); err != nil || v != -12 {
		t.Errorf("ParseInt(-12) = %d, %v; want -12, nil", v, err)
	}
	if _, err := jsonparser.ParseInt([]byte("9223372036854775808")); !errors.Is(err, jsonparser.OverflowIntegerError) {
		t.Errorf("ParseInt(overflow) error = %v, want %v", err, jsonparser.OverflowIntegerError)
	}
}

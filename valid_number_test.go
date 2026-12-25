package jsonparser

import "testing"

// validJSONNumber decides whether a value inside a container is a number, and
// it had no test at all: only 30% of its statements ran, and the untested ones
// are the rules that make it a JSON number rather than "something that starts
// with a digit". The cases below are the grammar from RFC 8259 section 6,
// including the ones a lenient parser would wave through.
// Verifies: SYS-REQ-112
func TestValidJSONNumber(t *testing.T) {
	valid := []string{
		"0", "-0", "1", "-1", "10", "-10", "1234567890",
		"0.5", "-0.5", "1.0", "0.0",
		"1e5", "1E5", "1e+5", "1e-5", "1.5e-10", "-1.5E+10", "0e0",
	}
	for _, s := range valid {
		if !validJSONNumber([]byte(s)) {
			t.Errorf("validJSONNumber(%q) = false, want true", s)
		}
	}

	invalid := []string{
		"-", "--1", "+1", ".5", "-.5", "1.", "1..2",
		"01", "00", "-01",
		"1e", "1e+", "1e-", "1.e5",
		"0x10", "1x", "1_000", "Infinity", "NaN",
		" 1", "1 ", "\t1",
	}
	for _, s := range invalid {
		if validJSONNumber([]byte(s)) {
			t.Errorf("validJSONNumber(%q) = true, want false", s)
		}
	}
}

// validContainerPrimitive trims trailing whitespace only, which is not
// symmetric and is easy to "fix" into something that accepts a leading space
// too. Empty and whitespace-only values are rejected rather than passed on to
// validJSONNumber, which expects at least one byte.
// Verifies: SYS-REQ-112
func TestValidContainerPrimitive(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"true", true},
		{"false", true},
		{"null", true},
		{"truex", false},
		{"1", true},
		{"1.5", true},
		{"-0", true},
		{"1 ", true},
		{"1\t", true},
		{" true ", false},
		{" true", false},
		{"", false},
		{" ", false},
		{"  ", false},
	}

	for _, tc := range tests {
		if got := validContainerPrimitive([]byte(tc.in)); got != tc.want {
			t.Errorf("validContainerPrimitive(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

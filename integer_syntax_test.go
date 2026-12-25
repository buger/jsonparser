package jsonparser

import "testing"

// SYS-REQ-040, SYS-REQ-076, SYS-REQ-109
func TestIntegerSyntaxAfterOverflow(t *testing.T) {
	for _, digits := range []string{"18446744073709551616", "999999999999999999999999", "9223372036854775809"} {
		for _, sign := range []string{"", "-"} {
			for _, suffix := range []string{"", "00", ".0", "e-24", "000E+1"} {
				token := sign + digits + suffix
				want := MalformedValueError
				if suffix == "" || suffix == "00" {
					want = OverflowIntegerError
				}
				if v, err := ParseInt([]byte(token)); v != 0 || err != want {
					t.Errorf("ParseInt(%s) = %v, %v, want 0, %v", token, v, err, want)
				}
				if v, err := GetInt([]byte(token)); v != 0 || err != want {
					t.Errorf("GetInt(%s) = %v, %v, want 0, %v", token, v, err, want)
				}
			}
		}
	}
}

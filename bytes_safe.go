// +build appengine appenginevm tinygo

package jsonparser

import (
	"strconv"
)

// SYS-REQ-013, SYS-REQ-117
func parseFloat(b *[]byte) (float64, error) {
	return strconv.ParseFloat(string(*b), 64)
}

// SYS-REQ-001, SYS-REQ-008, SYS-REQ-011
func bytesToString(b *[]byte) string {
	return string(*b)
}

// StringToBytes returns the bytes of s. Treat the result as read-only
// because some builds share the underlying storage with s.
// SYS-REQ-011
func StringToBytes(s string) []byte {
	return []byte(s)
}

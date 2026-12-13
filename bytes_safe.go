// +build appengine appenginevm tinygo

// SYS-REQ-001, SYS-REQ-013, SYS-REQ-014: safe build-tag byte utilities
package jsonparser

import (
	"strconv"
)

func parseFloat(b *[]byte) (float64, error) {
	return strconv.ParseFloat(string(*b), 64)
}

func bytesToString(b *[]byte) string {
	return string(*b)
}

func StringToBytes(s string) []byte {
	return []byte(s)
}

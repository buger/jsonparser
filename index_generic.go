//go:build (!amd64 && !arm64) || purego || appengine || appenginevm || tinygo || race || msan || asan
// +build !amd64,!arm64 purego appengine appenginevm tinygo race msan asan

package jsonparser

// SYS-REQ-046, SYS-REQ-115
func scanBlockStart(config Config, data []byte, open, close byte, stack []byte) int {
	return scanBlockFrom(config, data, open, close, stack)
}

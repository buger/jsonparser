//go:build (!amd64 && !arm64) || purego || appengine || appenginevm || tinygo || race || msan || asan
// +build !amd64,!arm64 purego appengine appenginevm tinygo race msan asan

package jsonparser

import "encoding/binary"

// SYS-REQ-046, SYS-REQ-115
func scanBlockStart(config Config, data []byte, open, close byte, stack []byte) int {
	return scanBlockFrom(config, data, open, close, stack)
}

// Match eight bytes at a time without carries between lanes. Adding 127
// to a seven-bit byte sets its high bit unless the byte was zero. Adding
// 118 does the same for bytes larger than nine. Keep the original high
// bits to reject non-ASCII bytes. The multiplier packs the eight flags.
// SYS-REQ-006, SYS-REQ-055, SYS-REQ-112, SYS-REQ-116
func integerBlock(data []byte) (commas, digits, zeroes uint64) {
	const pack = 0x0102040810204080
	for i := 0; i < 64; i += 8 {
		w := binary.LittleEndian.Uint64(data[i:])
		c := w ^ (',' * swarLsb)
		d := w ^ ('0' * swarLsb)
		comma := ^(c | ((c &^ swarMsb) + 127*swarLsb)) & swarMsb
		digit := ^(d | ((d &^ swarMsb) + 118*swarLsb)) & swarMsb
		zero := ^(d | ((d &^ swarMsb) + 127*swarLsb)) & swarMsb
		commas |= ((comma >> 7) * pack >> 56) << i
		digits |= ((digit >> 7) * pack >> 56) << i
		zeroes |= ((zero >> 7) * pack >> 56) << i
	}
	return
}

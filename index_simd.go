//go:build (amd64 || arm64) && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build amd64 arm64
// +build !purego
// +build !appengine
// +build !appenginevm
// +build !tinygo
// +build !race
// +build !msan
// +build !asan

package jsonparser

import "math/bits"

// SYS-REQ-045, SYS-REQ-046, SYS-REQ-115
// The field order is shared with classify64. Bit i describes byte i.
type blockMasks struct{ quotes, brackets, controls, slashes uint64 }

// classify64 reads exactly count*64 bytes and writes count mask sets.
//
//go:noescape
func classify64(src *byte, dst *blockMasks, count int)

// integerMasks reads exactly 64 bytes. Bit i marks a comma, an ASCII
// digit (including zero), or the character '0' in the corresponding mask.
// SYS-REQ-055, SYS-REQ-112
//
//go:noescape
func integerMasks(src *byte) (commas, digits, zeroes uint64)

// The caller supplies at least 64 bytes.
// SYS-REQ-006, SYS-REQ-055, SYS-REQ-112, SYS-REQ-116
func integerBlock(data []byte) (uint64, uint64, uint64) {
	return integerMasks(&data[0])
}

// Keep the portable path for short inputs and configurable quoting.
// SYS-REQ-046, SYS-REQ-115
func scanBlockStart(config Config, data []byte, open, close byte, stack []byte) int {
	if len(data) < 512 || config.AllowSingleQuotes {
		return scanBlockFrom(config, data, open, close, stack)
	}
	return indexedEnd(data, open, close, stack)
}

// For each bit, compute the parity of all quotes up through that byte.
func parity(q uint64) uint64 {
	q ^= q << 1
	q ^= q << 2
	q ^= q << 4
	q ^= q << 8
	q ^= q << 16
	return q ^ q<<32
}

// Return a mask of structural delimiters and raw controls within strings.
// Only the latter need to be reported as errors. The caller may stop early.
func slowMask(d []byte, inside, escaped bool) (uint64, bool, bool) {
	var mask uint64
	for i, c := range d {
		if inside {
			if c < 32 {
				mask |= 1 << uint(i)
			}
			if !escaped && c == '"' {
				inside = false
			}
			escaped = !escaped && c == '\\'
		} else if c == '"' {
			inside = true
		} else if c == '[' || c == ']' || c == '{' || c == '}' {
			mask |= 1 << uint(i)
		}
	}
	return mask, inside, escaped
}

// Adding the first bit of each run carries into the first non-slash.
// An odd-length run ends on the opposite parity from its first byte.
func unescaped(q, slash uint64, carry bool) (uint64, bool) {
	if carry {
		q &^= 1
		slash &^= 1
	}
	const even = 0x5555555555555555
	starts := slash &^ (slash << 1)
	ends := ((slash + (starts & even)) &^ even) | ((slash + (starts &^ even)) & even)
	return q &^ ends, bits.LeadingZeros64(^slash)&1 != 0
}

// SYS-REQ-017, SYS-REQ-026, SYS-REQ-042, SYS-REQ-046, SYS-REQ-115
// Bound speculative work and scratch space even when data is the suffix
// of a larger array. Stack presence determines which closers must match.
func indexedEnd(data []byte, open, close byte, stack []byte) int {
	selected := stack != nil
	level := 0
	inside, escaped := false, false
	var index [4]blockMasks
	for base := 0; base < len(data); {
		n := (len(data) - base) / 64
		if n > len(index) {
			n = len(index)
		}
		if n != 0 {
			classify64(&data[base], &index[0], n)
		} else {
			n = 1
			index[0] = blockMasks{}
		}
		for _, m := range index[:n] {
			var hits uint64
			q, next := m.quotes, false
			if m.slashes != 0 || escaped {
				q, next = unescaped(q, m.slashes, escaped)
			}
			strings := parity(q)
			if inside {
				strings = ^strings
			}
			if len(data)-base < 64 || m.slashes&^strings != 0 {
				// A slash outside a string is ignored by the legacy scanner.
				end := base + 64
				if end > len(data) {
					end = len(data)
				}
				hits, inside, escaped = slowMask(data[base:end], inside, escaped)
			} else {
				inside, escaped = strings>>63 != 0, next
				hits = (m.brackets &^ strings) | (m.controls & strings)
			}
			for ; hits != 0; hits &= hits - 1 {
				i := base + bits.TrailingZeros64(hits)
				c := data[i]
				if c < 32 {
					return -1
				}
				if selected {
					if c == '[' || c == '{' {
						stack = append(stack, c+2)
						continue
					}
					if len(stack) == 0 || stack[len(stack)-1] != c {
						return -1
					}
					stack = stack[:len(stack)-1]
					if len(stack) == 0 {
						return i + 1
					}
				} else if c == open {
					level++
				} else if c == close {
					level--
					if level == 0 {
						return i + 1
					}
				}
			}
			base += 64
		}
	}
	return -1
}

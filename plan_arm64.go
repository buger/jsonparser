//go:build arm64 && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build arm64,!purego,!appengine,!appenginevm,!tinygo,!race,!msan,!asan

package jsonparser

import "math/bits"

// The ARM64 classifier packs quotes and a superset of structural bytes.
// OR with 32 maps [] to {}, but also maps backslash to a vertical bar.
// Keep both as candidates so one range comparison includes all delimiters.
type planMask struct{ quotes, events uint64 }

//go:noescape
func planMasks(src *byte, dst *planMask, count int)

// The next skipped suffix often starts in an already classified block.
// Keep the masks private to one Each call and discard them at the end.
type planScan struct {
	masks     [32]planMask
	base, end int
}

func (s *planScan) tail(d []byte, start int) int {
	base := start
	if start < s.end {
		base = s.base + ((start - s.base) &^ 63)
	}
	// Sentinel followed by one closing bit per container, outer object first.
	stack := uint64(3)
	var inside uint64
	for base <= len(d)-64 {
		if base >= s.end {
			n := (len(d) - base) / 64
			if n > len(s.masks) {
				n = len(s.masks)
			}
			planMasks(&d[base], &s.masks[0], n)
			s.base, s.end = base, base+64*n
		}
		m := s.masks[(base-s.base)/64]
		// Each suffix starts on a comma outside strings. Ignore the part
		// of the block before that comma, including any previous escapes.
		if base < start {
			keep := ^uint64(0) << uint(start-base)
			m.quotes &= keep
			m.events &= keep
		}
		strings := parity(m.quotes) ^ inside
		for b := m.events; b != 0; b &= b - 1 {
			j := bits.TrailingZeros64(b)
			i := base + j
			c := d[i]
			if c == '\\' {
				// An escaped quote removes one parity flip, even when
				// the quote is in the following block. Let the ordinary
				// scanner handle slash runs and ambiguous escapes.
				if i+1 >= len(d) || d[i+1] == '\\' || strings>>uint(j)&1 == 0 {
					return planTail(d, start)
				}
				if d[i+1] == '"' {
					strings ^= ^uint64(0) << uint(j)
				}
				continue
			}
			if strings>>uint(j)&1 != 0 {
				if c < 32 {
					return -1
				}
				continue
			}
			if c < 32 || c == '|' {
				continue
			}
			bit := uint64((c >> 5) & 1)
			if c == '{' || c == '[' {
				if stack>>63 != 0 {
					return planTail(d, start)
				}
				stack = stack<<1 | bit
				continue
			}
			if stack&1 != bit {
				return -1
			}
			stack >>= 1
			if stack == 1 {
				return i + 1 - start
			}
		}
		inside = uint64(0) - (strings >> 63)
		base += 64
	}
	return planTail(d, start)
}

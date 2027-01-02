package jsonparser

import "testing"

// Verifies: SYS-REQ-112 [property]
// reqproof:proptest index_simd.integerBlock, index_generic.integerBlock
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestIntegerMaskLanes(t *testing.T) {
	// Every possible byte at every lane and every alignment mod 64.
	var buf [128]byte
	for off := 0; off < 64; off++ {
		block := buf[off : off+64]
		for shift := 0; shift < 256; shift++ {
			var commas, digits, zeroes uint64
			for i := range block {
				c := byte(shift + i)
				block[i] = c
				bit := uint64(1) << uint(i)
				if c == ',' {
					commas |= bit
				}
				if c >= '0' && c <= '9' {
					digits |= bit
				}
				if c == '0' {
					zeroes |= bit
				}
			}
			a, b, c := integerBlock(block)
			if a != commas || b != digits || c != zeroes {
				t.Fatalf("offset %d shift %d: got %016x %016x %016x, want %016x %016x %016x",
					off, shift, a, b, c, commas, digits, zeroes)
			}
		}
	}

	// Check the count when every other lane is a comma and every
	// digit is also a zero, including at the block boundaries.
	var data [513]byte
	for i := 1; i < len(data); i += 2 {
		data[i], data[i+1] = '0', ','
	}
	data[0], data[len(data)-1] = '[', ']'
	if n, err := GetArrayLen(data[:]); err != nil || n != 256 {
		t.Fatalf("got %d, %v, want 256 elements", n, err)
	}
}

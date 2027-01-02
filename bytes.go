// SYS-REQ-015, SYS-REQ-058, SYS-REQ-059, SYS-REQ-064: integer parsing internals
package jsonparser

import "encoding/binary"

const absMinInt64 = 1 << 63
const maxInt64 = 1<<63 - 1
const maxUint64 = 1<<64 - 1

// About 2x faster then strconv.ParseInt because it only supports base 10, which is enough for JSON
// SYS-REQ-015, SYS-REQ-058, SYS-REQ-059, SYS-REQ-064, SYS-REQ-109, SYS-REQ-040, SYS-REQ-076
func parseInt(bytes []byte) (v int64, ok bool, overflow bool) {
	l := len(bytes)
	if l == 0 {
		return 0, false, false
	}

	var neg bool = false
	i := 0
	if bytes[0] == '-' {
		neg = true
		i = 1
	}
	if i == l {
		return 0, false, false
	}

	if l-i < 16 {
		for ; i < l; i++ {
			d := bytes[i] - '0'
			if d > 9 {
				return 0, false, false
			}
			v = 10*v + int64(d)
		}

		if neg {
			return -v, true, false
		}
		return v, true, false
	}

	bytes = bytes[i:]
	v, ok = firstSixteen(bytes[:16])
	if !ok {
		return 0, false, false
	}
	n := uint64(v)
	for _, c := range bytes[16:] {
		if c < '0' || c > '9' {
			return 0, false, false
		}
		// Keep checking syntax after overflow. A fraction or exponent
		// following a long digit prefix is not an integer.
		digit := uint64(c - '0')
		if n > maxUint64/10 || (n == maxUint64/10 && digit > maxUint64%10) {
			overflow = true
			continue
		}
		n = n*10 + digit
	}
	if overflow {
		return 0, false, true
	}

	if n > maxInt64 {
		if neg && n == absMinInt64 {
			return -absMinInt64, true, false
		}
		return 0, false, true
	}

	if neg {
		return -int64(n), true, false
	} else {
		return int64(n), true, false
	}
}

// SYS-REQ-015, SYS-REQ-058, SYS-REQ-059, SYS-REQ-064
func firstSixteen(bytes []byte) (v int64, ok bool) {
	// Two groups fit in 16 decimal digits, below both signed limits.
	// The first non-digit sets a high bit in one of the range checks.
	// Merge adjacent digits into pairs, then pairs into four-digit groups.
	for i := 0; i < 16; i += 8 {
		w := binary.LittleEndian.Uint64(bytes[i : i+8])
		digits := w - '0'*swarLsb
		if (digits|(w+(127-'9')*swarLsb))&swarMsb != 0 {
			return 0, false
		}
		pairs := (digits*10 + (digits >> 8)) & 0x00ff00ff00ff00ff
		groups := (pairs*100 + (pairs >> 16)) & 0x0000ffff0000ffff
		v = v*100000000 + int64(uint32(groups))*10000 + int64(groups>>32)
	}
	return v, true
}

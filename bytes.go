package jsonparser

import "encoding/binary"

const absMinInt64 = 1 << 63
const maxInt64 = 1<<63 - 1
const maxUint64 = 1<<64 - 1

// About 2x faster then strconv.ParseInt because it only supports base 10, which is enough for JSON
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

	if l-i < 19 {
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

	if neg {
		bytes = bytes[1:]
	}

	var n uint64 = 0
	for _, c := range bytes {
		if c < '0' || c > '9' {
			return 0, false, false
		}
		if n > maxUint64/10 {
			return 0, false, true
		}
		n *= 10
		n1 := n + uint64(c-'0')
		if n1 < n {
			return 0, false, true
		}
		n = n1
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

// hasControlChar reports whether b contains a byte below 0x20. RFC 8259
// section 7 requires those to be escaped inside a JSON string. Bytes of a
// multi-byte UTF-8 sequence are always 0x80 or above, so a byte test is exact.
func hasControlChar(b []byte) bool {
	const swarLsb = 0x0101010101010101
	const swarMsb = 0x8080808080808080
	const broadcast20 = 0x2020202020202020

	i := 0
	n := len(b)
	for ; i+8 <= n; i += 8 {
		w := binary.LittleEndian.Uint64(b[i : i+8])
		// A byte below 0x20 borrows in (b-0x20) and has its own high bit clear.
		// A borrow can only start at such a byte, so a false hit on a later byte
		// of the same word still means the word holds a control character.
		if ((w - broadcast20) &^ w & swarMsb) != 0 {
			return true
		}
	}
	for ; i < n; i++ {
		if b[i] < 0x20 {
			return true
		}
	}
	return false
}

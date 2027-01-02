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

import (
	"bytes"
	"math/rand"
	"testing"
)

// Verifies: SYS-REQ-045, SYS-REQ-046, SYS-REQ-115 [property]
// reqproof:proptest index_simd.blockMasks
func TestClassifierLanes(t *testing.T) {
	checkClassifier(t, classify64)
}

func checkClassifier(t *testing.T, classify func(*byte, *blockMasks, int)) {
	var buf [257]byte
	var got, want [4]blockMasks
	for shift := 0; shift < 256; shift++ {
		want = [4]blockMasks{}
		for i := 0; i < 256; i++ {
			c := byte(shift + i)
			buf[i+1] = c
			m := &want[i/64]
			bit := uint64(1) << uint(i%64)
			switch c {
			case '"':
				m.quotes |= bit
			case '\\':
				m.slashes |= bit
			case '[', ']', '{', '}':
				m.brackets |= bit
			default:
				if c < 32 {
					m.controls |= bit
				}
			}
		}
		classify(&buf[1], &got[0], 4)
		if got != want {
			t.Fatalf("shift %d: got %+v want %+v", shift, got, want)
		}
	}
}

// Verifies: SYS-REQ-017, SYS-REQ-026, SYS-REQ-042, SYS-REQ-046, SYS-REQ-115 [property]
// reqproof:proptest index_simd.indexedEnd
func TestIndexedEndMatchesScanner(t *testing.T) {
	check := func(d []byte) {
		t.Helper()
		for _, selected := range []bool{true, false} {
			var a, b []byte
			if selected {
				a = []byte{}
				b = []byte{}
			}
			want := scanBlockFrom(DefaultConfig, d, d[0], d[0]+2, a)
			if got := indexedEnd(d, d[0], d[0]+2, b); got != want {
				t.Fatalf("selected %t got %d want %d on %q", selected, got, want, d)
			}
		}
	}
	for off := 0; off < 128; off++ {
		for n := 0; n <= 130; n++ {
			d := append([]byte{'[', '"'}, bytes.Repeat([]byte("a"), off+192)...)
			d = append(d, bytes.Repeat([]byte{'\\'}, n)...)
			d = append(d, `"]}"]`...)
			d = append(d, bytes.Repeat([]byte{0}, 256)...)
			check(d)
		}
	}
	rng := rand.New(rand.NewSource(482))
	alphabet := []byte("a\\\\\\\"\"[]{}\x00\n\t\xff")
	for n := 0; n < 10000; n++ {
		d := bytes.Repeat([]byte("a"), 2+rng.Intn(1100))
		d[0], d[len(d)-1] = '{', '}'
		for i := 1; i < len(d)-1; i += 1 + rng.Intn(47) {
			d[i] = alphabet[rng.Intn(len(alphabet))]
		}
		check(d)
	}
}

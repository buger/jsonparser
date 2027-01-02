//go:build arm64 && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build arm64,!purego,!appengine,!appenginevm,!tinygo,!race,!msan,!asan

package jsonparser

import (
	"strings"
	"testing"
)

func TestPlanMasks(t *testing.T) {
	for align := 0; align < 16; align++ {
		var in [64*4 + 16]byte
		var ms [4]planMask
		for j := 0; j < 256; j++ {
			for i := 0; i < 256; i++ {
				in[i+align] = byte(i + j)
			}
			planMasks(&in[align], &ms[0], 4)
			for i := 0; i < 256; i++ {
				c := in[i+align]
				if (ms[i/64].quotes>>(i%64)&1 != 0) != (c == '"') || (ms[i/64].events>>(i%64)&1 != 0) != (c < 32 || c == '[' || c == ']' || c == '{' || c == '}' || c == '\\' || c == '|') {
					t.Fatalf("mask mismatch %#x at %d", c, i)
				}
			}
		}
	}
}

func TestPlanArmTail(t *testing.T) {
	const pad = 64 * 4
	p := Compile([]string{"[*]", "id"})
	for n := 0; n < 64; n++ {
		row := `{"id":1,
"body":"` + strings.Repeat("a", n) + `\"{]}|[\u00df","extra":[{},{"s":42}]}`
		data := "[" + strings.Repeat(row+",", 40) + `{"id":2}]`
		count := 0
		err := p.Each([]byte(data), func(m Match) error { count++; return nil })
		if err != nil || count != 41 {
			t.Fatalf("padding %d, matches %d, error %v", n, count, err)
		}
	}
	nested := strings.Repeat("[", 70) + "1" + strings.Repeat("]", 70)
	planResults(t, p, `[{"id":1,"tail":`+nested+`},{"id":2}]`+strings.Repeat(" ", pad), "0=1", "0=2")
	for _, bad := range []string{`[{"id":1,"tail":[}]`, "[{\"id\":1,\"bad\":\"\n\"}]", `[{"id":1,"bad":\`} {
		if p.Each([]byte(bad+strings.Repeat(" ", pad)), nil) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

package jsonparser

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

// The same numeric payload exercises both structural skips and paths that
// must validate individual tokens. Keep construction out of the timed loop.
func BenchmarkSharedScans(b *testing.B) {
	var nums strings.Builder
	nums.WriteByte('[')
	for i := 0; i < 5600; i++ {
		if i > 0 {
			nums.WriteByte(',')
		}
		nums.WriteString(strconv.Itoa(i))
	}
	nums.WriteByte(']')
	array := []byte(nums.String())
	object := []byte(`{"drop":1,"items":` + nums.String() + `,"id":7}`)
	nested := []byte("[" + nums.String() + ",0]")
	dense := []byte("[" + strings.Repeat(`{"x":1},`, 999) + `{"x":1}]`)
	quoted := []byte(`{"skip":"` + strings.Repeat("a", 28000) + `","id":7}`)
	for _, tc := range []struct {
		name string
		d    []byte
		run  func([]byte) bool
	}{
		{"length-numbers", array, func(d []byte) bool { n, e := GetArrayLen(d); return e == nil && n == 5600 }},
		{"length-nested", nested, func(d []byte) bool { n, e := GetArrayLen(d); return e == nil && n == 2 }},
		{"length-dense", dense, func(d []byte) bool { n, e := GetArrayLen(d); return e == nil && n == 1000 }},
		{"length-object", object, func(d []byte) bool { n, e := GetObjectLen(d); return e == nil && n == 3 }},
		{"each", array, func(d []byte) bool {
			n := 0
			_, e := ArrayEach(d, func(v []byte, _ ValueType, _ int, _ error) { n += len(v) })
			return e == nil && n == len(d)-5601
		}},
		{"each-err", array, func(d []byte) bool {
			n, e := ArrayEachErr(d, func([]byte, ValueType, int, error) error { return nil })
			return e == nil && n == 5600
		}},
		{"sum", array, func(d []byte) bool {
			var sum int64
			_, err := ArrayEach(d, func(v []byte, _ ValueType, _ int, _ error) {
				n, err := ParseInt(v)
				if err != nil {
					b.Fatal(err)
				}
				sum += n
			})
			return err == nil && sum == 15677200
		}},
		{"index", array, func(d []byte) bool {
			v, e := GetInt(d, "[5599]")
			return e == nil && v == 5599
		}},
		{"reader-each", array, func(d []byte) bool {
			n := 0
			err := NewReaderParser(bytes.NewReader(d)).ArrayEach(func(v []byte, _ ValueType, _ error) { n += len(v) })
			return err == nil && n == len(d)-5601
		}},
		{"reader-index", array, func(d []byte) bool {
			v, t, e := NewReaderParser(bytes.NewReader(d)).Get("[5599]")
			return e == nil && t == Number && string(v) == "5599"
		}},
		{"set", object, func(d []byte) bool { out, e := Set(d, []byte("22"), "id"); return e == nil && len(out) == len(d)+1 }},
		{"delete", object, func(d []byte) bool { out, ok := DeleteFound(d, "drop"); return ok && len(out) == len(d)-9 }},
		{"append", object, func(d []byte) bool {
			out, e := Append(d, []byte("1234"), "items")
			return e == nil && len(out) == len(d)+5
		}},
		{"reader-array", object, readID},
		{"reader-string", quoted, readID},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if !tc.run(tc.d) {
					b.Fatal("unexpected scan result")
				}
			}
		})
	}
}

func readID(d []byte) bool {
	v, t, e := NewReaderParser(bytes.NewReader(d)).Get("id")
	return e == nil && t == Number && string(v) == "7"
}

// Control inputs should quickly fall back to scalar number parsing.
func BenchmarkIntegerControls(b *testing.B) {
	for _, tc := range []struct {
		name, token string
		count       int
	}{
		{"small", "12", 8},
		{"ones", "1", 5600},
		{"wide", "12345678901234567890", 1280},
		{"decimal", "1.25", 5600},
		{"signed", "-123", 5600},
		{"spaces", " 123", 5600},
		{"mixed", `"x",1,null,true`, 1400},
	} {
		d := []byte("[" + strings.Repeat(tc.token+",", tc.count-1) + tc.token + "]")
		want := tc.count * (strings.Count(tc.token, ",") + 1)
		b.Run(tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				n := 0
				_, err := ArrayEach(d, func([]byte, ValueType, int, error) { n++ })
				if err != nil || n != want {
					b.Fatal(n, err)
				}
			}
		})
	}
}

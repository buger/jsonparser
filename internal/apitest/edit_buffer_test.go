package apitest

import (
	"bytes"
	"os"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-009, SYS-REQ-110, SYS-REQ-111, SYS-REQ-118
// reqproof:proptest:skip deterministic result allocation and aliasing witnesses
func TestSingleBufferEdits(t *testing.T) {
	const doc = `{"id":0,"items":[1]}`
	store := []byte(doc + "untouched")
	input := store[:len(doc)]
	raw := input[6:7] // Borrow the replacement from the input.
	for _, tc := range []struct {
		name, want string
		edit       func() ([]byte, error)
	}{
		{"insert", `{"id":0,"items":[1],"user":{"name":0}}`, func() ([]byte, error) {
			return jp.Set(input, raw, "user", "name")
		}},
		{"replace text", `{"id":"a\"\n\u0000","items":[1]}`, func() ([]byte, error) {
			return jp.SetString(input, "a\"\n\x00", "id")
		}},
		{"insert text", `{"id":0,"items":[1],"a\"":[{"b":"x\t\\y"}]}`, func() ([]byte, error) {
			return jp.SetString(input, "x\t\\y", `a"`, "[2]", "b")
		}},
		{"create array", `{"id":0,"items":[1],"a\n":{"b":[0]}}`, func() ([]byte, error) {
			return jp.Append(input, raw, "a\n", "b")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out []byte
			var err error
			allocs := testing.AllocsPerRun(10, func() { out, err = tc.edit() })
			if err != nil || string(out) != tc.want || string(store) != doc+"untouched" {
				t.Fatalf("got %q, %v; input now %q", out, err, store)
			}
			// MC/DC probes allocate while recording branches. Keep output checks active.
			if allocs > 1 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
				t.Fatalf("got %.0f allocations, want just the output", allocs)
			}
		})
	}
	if got, err := jp.SetString(input, "name"); got != nil || err != jp.KeyPathNotFoundError {
		t.Fatalf("no path: got %q, %v", got, err)
	}
}

func BenchmarkEditBuffers(b *testing.B) {
	input := []byte(`{"id":0,"items":[1]}`)
	raw := []byte("1")
	long := strings.Repeat("a\t", 512)
	for _, tc := range []struct {
		name, want string
		edit       func() ([]byte, error)
	}{
		{"replace", `{"id":1,"items":[1]}`, func() ([]byte, error) { return jp.Set(input, raw, "id") }},
		{"create", `{"id":0,"items":[1],"user":{"new":1}}`, func() ([]byte, error) { return jp.Set(input, raw, "user", "new") }},
		{"string", `{"id":"abc","items":[1]}`, func() ([]byte, error) { return jp.SetString(input, "abc", "id") }},
		{"escaped", `{"id":"` + strings.Repeat(`a\t`, 512) + `","items":[1]}`, func() ([]byte, error) { return jp.SetString(input, long, "id") }},
		{"string-new", `{"id":0,"items":[1],"user":{"new":"abc"}}`, func() ([]byte, error) { return jp.SetString(input, "abc", "user", "new") }},
		{"append", `{"id":0,"items":[1,1]}`, func() ([]byte, error) { return jp.Append(input, raw, "items") }},
		{"append-new", `{"id":0,"items":[1],"user":[1]}`, func() ([]byte, error) { return jp.Append(input, raw, "user") }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; n < b.N; n++ {
				got, err := tc.edit()
				if err != nil || !bytes.Equal(got, []byte(tc.want)) {
					b.Fatalf("got %q, %v", got, err)
				}
			}
		})
	}
}

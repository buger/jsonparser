package jsonparser

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-116 (incremental stream access)
// reqproof:proptest:skip deterministic retained-buffer growth witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserRetainedBufferGrowth(t *testing.T) {
	for _, chunkSize := range []int{1024, defaultReaderBufferSize} {
		t.Run(fmt.Sprint(chunkSize), func(t *testing.T) {
			// A loose bound rejects per-chunk reallocation without pinning an
			// exact geometric growth factor.
			const reads = 128
			payload := bytes.Repeat([]byte{'x'}, reads*chunkSize)
			captured, typ, err := NewReaderParser(io.MultiReader(strings.NewReader(`"`), bytes.NewReader(payload), strings.NewReader(`"`)), Config{MaxBufferSize: chunkSize}).Get()
			if err != nil || typ != String || !bytes.Equal(captured, payload) {
				t.Fatalf("retained token = %d bytes, %v, %v", len(captured), typ, err)
			}
			source := bytes.NewReader(payload)
			rp := NewReaderParser(source, Config{MaxBufferSize: chunkSize})
			growths := 0
			for source.Len() > 0 {
				before := cap(rp.buf)
				if err := rp.readMore(); err != nil {
					t.Fatal(err)
				}
				if cap(rp.buf) != before {
					growths++
				}
			}
			if len(rp.buf) != reads*chunkSize {
				t.Fatalf("retained %d bytes", len(rp.buf))
			}
			if !bytes.Equal(rp.buf, bytes.Repeat([]byte{'x'}, reads*chunkSize)) {
				t.Fatal("retained data changed")
			}
			if growths > 32 {
				t.Fatalf("buffer grew %d times across %d reads; retained values need amortized growth", growths, reads)
			}
		})
	}
}

func BenchmarkReaderParserRetainedValue(b *testing.B) {
	for _, size := range []int{1 << 20, 8 << 20} {
		for _, chunkSize := range []int{1024, defaultReaderBufferSize} {
			if size == 8<<20 && chunkSize == 1024 {
				continue
			}
			data := `{"target":"` + strings.Repeat("x", size) + `"}`
			b.Run(fmt.Sprintf("bytes=%d/chunk=%d", size, chunkSize), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(data)))
				for i := 0; i < b.N; i++ {
					value, vt, err := NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: chunkSize}).Get("target")
					if err != nil || vt != String || len(value) != size {
						b.Fatalf("len=%d type=%v err=%v", len(value), vt, err)
					}
				}
			})
		}
	}
}

// Verifies: SYS-REQ-116 (incremental stream access)
// reqproof:proptest:skip retained-value compatibility witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserGrowthPreservesCapturedValues(t *testing.T) {
	payload := strings.Repeat("escaped\\\"value", 32768)
	for _, window := range []int{1024, defaultReaderBufferSize} {
		t.Run(fmt.Sprint(window), func(t *testing.T) {
			for _, data := range []string{`"` + payload + `"`, `{"target":"` + payload + `"}`, `{"target":{"nested":["` + payload + `",2]}}`} {
				path := []string(nil)
				if data[0] == '{' {
					path = []string{"target"}
				}
				want, wt, _, we := Get([]byte(data), path...)
				got, gt, ge := NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: window}).Get(path...)
				if we != nil || ge != nil || wt != gt || !bytes.Equal(want, got) {
					t.Fatalf("captured value differs: types %v/%v errors %v/%v lengths %d/%d", wt, gt, we, ge, len(want), len(got))
				}
			}
			key := strings.Repeat("long-key", 32768)
			value, err := NewReaderParser(strings.NewReader(`{"`+key+`":"found"}`), Config{MaxBufferSize: window}).GetString(key)
			if err != nil || value != "found" {
				t.Fatalf("long key lookup = (%q, %v)", value, err)
			}
			data := `["` + payload + `",{"second":true},3]`
			var want, got []string
			_, err = ArrayEach([]byte(data), func(v []byte, _ ValueType, _ int, e error) {
				if e != nil {
					t.Error(e)
				}
				want = append(want, string(v))
			})
			if err != nil {
				t.Fatal(err)
			}
			err = NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: window}).ArrayEach(func(v []byte, _ ValueType, e error) {
				if e != nil {
					t.Error(e)
				}
				got = append(got, string(v))
			})
			if err != nil || strings.Join(want, "|") != strings.Join(got, "|") {
				t.Fatalf("array differs: err=%v elements=%d/%d", err, len(want), len(got))
			}
		})
	}
}

// Verifies: SYS-REQ-116 (stream error propagation)
// reqproof:proptest:skip injected reader-error witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderParserGrowthReadError(t *testing.T) {
	sentinel := fmt.Errorf("reader stopped")
	data := `{"target":"` + strings.Repeat("x", 8*1024)
	rp := NewReaderParser(io.MultiReader(strings.NewReader(data), readerGrowthError{sentinel}), Config{MaxBufferSize: 1024})
	if _, _, err := rp.Get("target"); err != sentinel {
		t.Fatalf("Get error = %v, want original reader error", err)
	}
}

type readerGrowthError struct{ err error }

func (r readerGrowthError) Read([]byte) (int, error) { return 0, r.err }

// Verifies: SYS-REQ-111, SYS-REQ-116
// MCDC SYS-REQ-111: completes_without_panic_on_empty_key_component=T, handles_empty_member_in_context=T, path_component_is_empty_string=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserComparesWholeNameBeforeSkipping(t *testing.T) {
	// Compare through the common prefix and across the final escape, even
	// when each read supplies just one byte. Then select the empty name.
	prefix := strings.Repeat("a", 2048)
	doc := `{"` + prefix + `\u0062":1,"":2,"` + prefix + `c":3}`
	for _, tc := range []struct{ key, want string }{{prefix + "b", "1"}, {"", "2"}, {prefix + "c", "3"}} {
		rp := NewReaderParser(strings.NewReader(doc), Config{MaxBufferSize: 1})
		got, kind, err := rp.Get(tc.key)
		if err != nil || kind != Number || string(got) != tc.want {
			t.Fatalf("key length %d: got %q, %v, %v", len(tc.key), got, kind, err)
		}
	}
}

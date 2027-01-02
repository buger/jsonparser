package jsonparser

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-008
// reqproof:proptest:skip deterministic array index reset and callback order
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_value_scan_failed=F => TRUE
func TestEachKeySiblingIndexes(t *testing.T) {
	// The first array can't supply a[2]. Neither the unrelated array nor
	// b[2] may satisfy it. The second a can, after reporting both b[1]s.
	doc := []byte(`{"a":[0],"skip":[1,2,3],"b":[4,5,6],"a":[7,8,9]}`)
	paths := [][]string{{"a", "[2]"}, {"b", "[1]"}, {"a", "[0]"}, {"b", "[1]"}}
	want := []int{2, 1, 3, 0}
	stop := errors.New("stop at b")
	for _, tc := range []struct {
		name          string
		useErr        bool
		stop, wantErr error
		count         int
	}{
		{"all", false, nil, nil, 4},
		{"allErr", true, nil, nil, 4},
		{"early", true, io.EOF, nil, 2},
		{"abort", true, stop, stop, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			visit := func(i int, v []byte, typ ValueType, err error) {
				if n >= len(want) || i != want[n] || len(v) != 1 || v[0] != "0559"[n] || typ != Number || err != nil {
					t.Fatalf("callback %d = %d, %s, %v, %v", n, i, v, typ, err)
				}
				n++
				// Nested scans must not overwrite the outer index or links.
				if EachKey([]byte("[0]"), func(int, []byte, ValueType, error) {}, []string{"[0]"}) < 0 {
					t.Fatal("nested lookup failed")
				}
			}
			if tc.useErr {
				err := EachKeyErr(doc, func(i int, v []byte, typ ValueType, err error) error {
					visit(i, v, typ, err)
					if n == 2 {
						return tc.stop
					}
					return nil
				}, paths...)
				if err != tc.wantErr {
					t.Fatalf("got error %v, want %v", err, tc.wantErr)
				}
			} else if end := EachKey(doc, visit, paths...); end != strings.LastIndex(string(doc), "[") {
				t.Fatalf("completion offset %d", end)
			}
			if n != tc.count {
				t.Fatalf("%d callbacks, want %d", n, tc.count)
			}
		})
	}
}

// Verifies: SYS-REQ-008
// reqproof:proptest:skip deterministic index storage budget across sibling arrays
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyReusesIndexStorage(t *testing.T) {
	doc := []byte("{" + strings.Repeat(`"a":[0],`, 128) + `"a":[0,1]}`)
	path := []string{"a", "[1]"}
	n := 0
	cb := func(_ int, v []byte, _ ValueType, err error) {
		if string(v) != "1" || err != nil {
			t.Fatalf("value %q, error %v", v, err)
		}
		n++
	}
	cbErr := func(i int, v []byte, typ ValueType, e error) error { cb(i, v, typ, e); return nil }
	allocs := testing.AllocsPerRun(5, func() {
		n = 0
		if EachKey(doc, cb, path) < 0 || EachKeyErr(doc, cbErr, path) != nil || n != 2 {
			t.Fatal("missed last array")
		}
	})
	// The MC/DC probes add their own allocations.
	if allocs > 16 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
		t.Fatalf("%.0f allocations across two scans of 129 arrays", allocs)
	}
}

func BenchmarkEachKeySiblingArrays(b *testing.B) {
	for _, size := range []int{1, 16, 64, 256} {
		var sb strings.Builder
		sb.WriteByte('{')
		paths := make([][]string, size)
		for i := range paths {
			if i > 0 {
				sb.WriteByte(',')
			}
			fmt.Fprintf(&sb, `"k%d":[0,1,2,3]`, i)
			paths[i] = []string{"k" + strconv.Itoa(i), "[" + strconv.Itoa(i%4) + "]"}
		}
		sb.WriteByte('}')
		data := []byte(sb.String())
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				n := 0
				pos := EachKey(data, func(j int, v []byte, t ValueType, e error) {
					if e != nil || t != Number || n != j || len(v) != 1 || v[0] != byte('0'+j%4) {
						b.Fatal("bad callback", n, j, v, e)
					}
					n++
				}, paths...)
				if n != size || pos < 0 {
					b.Fatal(n, pos)
				}
			}
		})
	}
}

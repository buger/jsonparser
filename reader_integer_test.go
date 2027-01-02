package jsonparser

import (
	"io"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-116 [property]
// reqproof:proptest reader_parser.bufferedIntegers, reader_parser.ArrayEach, reader_parser.findArrayValue
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderIntegerWindows(t *testing.T) {
	// The first 32 integers exactly fill a 64-byte block with their
	// commas. Include a decimal run, then resume with wider integers.
	var tokens []string
	for i := 0; i < 160; i++ {
		switch {
		case i < 32:
			tokens = append(tokens, strconv.Itoa(i%10))
		case i >= 64 && i < 80:
			tokens = append(tokens, strconv.Itoa(i)+".25")
		default:
			tokens = append(tokens, strconv.Itoa(i))
		}
	}
	doc := "[" + strings.Join(tokens, ",") + "]"
	for _, width := range []int{1, 63, 64, 65, 66, 127, 128, 129, 1024} {
		cfg := Config{MaxBufferSize: width}
		rp := NewReaderParser(strings.NewReader(doc), cfg)
		count := 0
		err := rp.ArrayEach(func(v []byte, kind ValueType, err error) {
			if err != nil || kind != Number || count >= len(tokens) || string(v) != tokens[count] || cap(v) != len(v) {
				t.Fatalf("window %d item %d: %q, %v, %v, cap %d", width, count, v, kind, err, cap(v))
			}
			count++
		})
		if err != nil || count != len(tokens) || rp.bufStart+int64(rp.pos) != int64(len(doc)) {
			t.Fatalf("window %d: count %d, error %v, position %d", width, count, err, rp.bufStart+int64(rp.pos))
		}
		for _, i := range []int{31, 32, 33, 64, 79, 80, 159} {
			reader := NewReaderParser(strings.NewReader(doc), cfg)
			v, kind, err := reader.Get("[" + strconv.Itoa(i) + "]")
			if err != nil || kind != Number || string(v) != tokens[i] {
				t.Fatalf("window %d index %d: %q, %v, %v", width, i, v, kind, err)
			}
		}
	}
}

// Verifies: SYS-REQ-116 [property]
// reqproof:proptest reader_parser.bufferedIntegers, reader_parser.ArrayEach
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderIntegerRunFailure(t *testing.T) {
	for _, tc := range []struct {
		tail     string
		want     error
		callback bool
	}{
		{"", io.ErrUnexpectedEOF, false},
		{"]", MalformedArrayError, false},
		{"01,2]", MalformedArrayError, true},
		{"1e,2]", MalformedArrayError, true},
		{",2]", MalformedJsonError, true},
	} {
		for i := 32; i <= 65; i++ {
			doc := "[" + strings.Repeat("0,", i) + tc.tail
			rp := readerWithFinalError(doc, io.ErrUnexpectedEOF)
			rp.config.MaxBufferSize = len(doc)
			count, failures := 0, 0
			err := rp.ArrayEach(func(v []byte, kind ValueType, err error) {
				if err != nil {
					if err != tc.want || kind != Unknown || v != nil || count != i {
						t.Fatalf("tail %q after %d items: callback %q, %v, %v", tc.tail, count, v, kind, err)
					}
					failures++
					return
				}
				if kind != Number || string(v) != "0" {
					t.Fatalf("tail %q at %d: unexpected value %q, %v", tc.tail, count, v, kind)
				}
				count++
			})
			if err != tc.want || count != i || failures > 1 || (failures == 1) != tc.callback {
				t.Fatalf("tail %q after %d: count %d, failures %d, error %v", tc.tail, i, count, failures, err)
			}
		}
	}
}

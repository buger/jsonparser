package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-116 [property]
// reqproof:proptest reader_parser.NewReaderParser, reader_parser.Get, reader_parser.GetString, reader_parser.ArrayEach
// reqproof:proptest reader_parser.findValue, reader_parser.findObjectValue, reader_parser.findArrayValue, reader_parser.parseReaderArrayIndex, reader_parser.readObjectKey
// reqproof:proptest reader_parser.captureValue, reader_parser.skipValue, reader_parser.scanValue, reader_parser.scanString, reader_parser.scanComposite, reader_parser.closingDelimiter
// reqproof:proptest reader_parser.scanScalar, reader_parser.isReaderValueDelimiter, reader_parser.skipWhitespace, reader_parser.peekByte, reader_parser.readMore, reader_parser.discardConsumed
// reqproof:proptest reader_parser.valueTypeError, reader_parser.Error
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestPropertyStreamingAcrossWindows(t *testing.T) {
	r := newRNG(jsonSeed + 55)
	for i := 0; i < 1024; i++ {
		// Force splits within multibyte runes, escapes, keys and delimiters.
		width := 1 + i%31
		reader := func(data []byte) *ReaderParser {
			return NewReaderParser(bytes.NewReader(data), Config{MaxBufferSize: width})
		}
		key := fmt.Sprintf("k\t\\%d", i)
		number := r.Int63()
		text := strings.Repeat("雪\n\"}]", r.Intn(25)) + strconv.Itoa(i)
		quoted, _ := json.Marshal(text)
		// Run both names through the same boundaries for each generated value.
		for _, key := range []string{key, ""} {
			items := []interface{}{nil, true, number, map[string]interface{}{key: text}, []string{text}}
			array, _ := json.Marshal(items)
			// An earlier namesake does not match the complete path.
			doc := []byte(" \t" + `{"skip":[{},[2],"\"]"],"a":[],"a":` + string(array) + "}")
			path := []string{"a", "[3]", key}
			raw, kind, err := reader(doc).Get(path...)
			if err != nil || kind != String || !bytes.Equal(raw, quoted[1:len(quoted)-1]) {
				t.Fatalf("window %d Get(%q) = %q, %v, %v, want %s", width, path, raw, kind, err, quoted)
			}
			if got, err := reader(doc).GetString(path...); err != nil || got != text {
				t.Fatalf("window %d GetString = %q, %v, want %q", width, got, err, text)
			}
			if _, err := reader(doc).GetString("a", "[2]"); err == nil ||
				err.Error() != fmt.Sprintf("Value is not a string: %d", number) {
				t.Fatalf("window %d, number %d returned %v", width, number, err)
			}

			kinds := []ValueType{Null, Boolean, Number, Object, Array}
			count := 0
			err = reader(array).ArrayEach(func(value []byte, kind ValueType, err error) {
				if count >= len(items) {
					t.Fatal("unexpected streaming callback")
				}
				want, _ := json.Marshal(items[count])
				if err != nil || kind != kinds[count] || !bytes.Equal(value, want) {
					t.Fatalf("window %d element %d = %s, %v, %v, want %s, %v", width, count, value, kind, err, want, kinds[count])
				}
				count++
			})
			if err != nil || count != len(items) {
				t.Fatalf("window %d returned %d elements, %v", width, count, err)
			}
		}
	}
}

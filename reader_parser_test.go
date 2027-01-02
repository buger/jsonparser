package jsonparser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

// Verifies: SYS-REQ-116 (incremental path lookup)
// SYS-REQ-116:nominal:nominal
// reqproof:proptest:skip targeted streaming witness; not a property-test subject
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserGet(t *testing.T) {
	tests := []struct {
		name     string
		data     string
		keys     []string
		want     string
		wantType ValueType
	}{
		{
			name:     "nested number",
			data:     `{"person":{"name":"Ada","age":37}}`,
			keys:     []string{"person", "age"},
			want:     "37",
			wantType: Number,
		},
		{
			name:     "object",
			data:     `{"person":{"name":"Ada","age":37}}`,
			keys:     []string{"person"},
			want:     `{"name":"Ada","age":37}`,
			wantType: Object,
		},
		{
			name:     "array index",
			data:     `{"people":[{"name":"Ada"},{"name":"Grace"}]}`,
			keys:     []string{"people", "[1]", "name"},
			want:     "Grace",
			wantType: String,
		},
		{
			name:     "root value",
			data:     ` [1,{"ok":true}] trailing bytes are not needed`,
			want:     `[1,{"ok":true}]`,
			wantType: Array,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rp := NewReaderParser(bytes.NewReader([]byte(tt.data)))
			value, vt, err := rp.Get(tt.keys...)
			if err != nil {
				t.Fatalf("Get returned error: %v", err)
			}
			if vt != tt.wantType {
				t.Fatalf("Get type = %v, want %v", vt, tt.wantType)
			}
			if got := string(value); got != tt.want {
				t.Fatalf("Get value = %q, want %q", got, tt.want)
			}
		})
	}

	rp := NewReaderParser(strings.NewReader(`{"present":1}`))
	if _, vt, err := rp.Get("missing"); !errors.Is(err, KeyPathNotFoundError) || vt != NotExist {
		t.Fatalf("missing Get = type %v, error %v; want NotExist, KeyPathNotFoundError", vt, err)
	}
}

// Verifies: SYS-REQ-116 (streaming string decoding)
// SYS-REQ-116:nominal:nominal
// reqproof:proptest:skip targeted streaming witness; not a property-test subject
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserGetString(t *testing.T) {
	rp := NewReaderParser(strings.NewReader(`{"message":"hello\n\u263a"}`))
	got, err := rp.GetString("message")
	if err != nil {
		t.Fatalf("GetString returned error: %v", err)
	}
	if want := "hello\n☺"; got != want {
		t.Fatalf("GetString = %q, want %q", got, want)
	}

	rp = NewReaderParser(strings.NewReader(`{"message":42}`))
	if _, err := rp.GetString("message"); err == nil {
		t.Fatal("GetString accepted a non-string value")
	}
}

// Verifies: SYS-REQ-116 (incremental array iteration)
// SYS-REQ-116:nominal:nominal
// reqproof:proptest:skip targeted streaming witness; not a property-test subject
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserArrayEach(t *testing.T) {
	const elements = 20000
	var source strings.Builder
	source.WriteByte('[')
	for i := 0; i < elements; i++ {
		if i > 0 {
			source.WriteByte(',')
		}
		source.WriteString(strconv.Itoa(i))
	}
	source.WriteByte(']')

	rp := NewReaderParser(strings.NewReader(source.String()))
	count := 0
	err := rp.ArrayEach(func(value []byte, vt ValueType, err error) {
		if err != nil {
			t.Errorf("callback %d returned error: %v", count, err)
			return
		}
		if vt != Number {
			t.Errorf("callback %d type = %v, want Number", count, vt)
			return
		}
		if got, want := string(value), strconv.Itoa(count); got != want {
			t.Errorf("callback %d value = %q, want %q", count, got, want)
		}
		count++
	})
	if err != nil {
		t.Fatalf("ArrayEach returned error: %v", err)
	}
	if count != elements {
		t.Fatalf("ArrayEach callbacks = %d, want %d", count, elements)
	}
	if len(rp.buf) > defaultReaderBufferSize {
		t.Fatalf("sliding buffer retained %d bytes after iteration, want at most %d", len(rp.buf), defaultReaderBufferSize)
	}
}

// Verifies: SYS-REQ-116 (bounded window over a large stream)
// SYS-REQ-116:boundary:nominal
// reqproof:proptest:skip deterministic 100 MiB streaming boundary witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserLargeFile(t *testing.T) {
	const paddingSize = int64(100 * 1024 * 1024)
	const maxBufferSize = 32 * 1024

	source := io.MultiReader(
		strings.NewReader(`{"padding":"`),
		&repeatedByteReader{remaining: paddingSize, value: 'x'},
		strings.NewReader(`","target":"found"}`),
	)
	rp := NewReaderParser(source, Config{MaxBufferSize: maxBufferSize})

	value, vt, err := rp.Get("target")
	if err != nil {
		t.Fatalf("Get after 100 MiB field returned error: %v", err)
	}
	if vt != String || string(value) != "found" {
		t.Fatalf("Get after 100 MiB field = (%q, %v), want (found, String)", value, vt)
	}
	if rp.bufStart < paddingSize {
		t.Fatalf("sliding buffer discarded through offset %d, want at least %d", rp.bufStart, paddingSize)
	}
	if cap(rp.buf) > 2*maxBufferSize {
		t.Fatalf("sliding buffer capacity = %d, want <= %d", cap(rp.buf), 2*maxBufferSize)
	}
}

// Verifies: SYS-REQ-116 (malformed and truncated streams)
// SYS-REQ-116:malformed_input:nominal
// reqproof:proptest:skip targeted malformed-stream witness
// SYS-REQ-116:malformed_input:negative
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderParserMalformed(t *testing.T) {
	rp := NewReaderParser(strings.NewReader(`{"message":"unterminated`))
	if _, _, err := rp.Get("message"); !errors.Is(err, MalformedStringError) {
		t.Fatalf("truncated string error = %v, want MalformedStringError", err)
	}

	rp = NewReaderParser(strings.NewReader(`[1,{"open":true}`))
	if err := rp.ArrayEach(func([]byte, ValueType, error) {}); !errors.Is(err, MalformedArrayError) {
		t.Fatalf("truncated array error = %v, want MalformedArrayError", err)
	}
}

// Verifies: SYS-REQ-116 (tokens crossing read boundaries)
// SYS-REQ-116:boundary:nominal
// reqproof:proptest:skip targeted chunk-boundary witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserChunkBoundary(t *testing.T) {
	source := &fixedChunkReader{
		data:  []byte(`{"prefix":0,"message":"a value crossing many tiny chunks","suffix":1}`),
		chunk: 3,
	}
	rp := NewReaderParser(source)
	value, vt, err := rp.Get("message")
	if err != nil {
		t.Fatalf("chunked Get returned error: %v", err)
	}
	if vt != String || string(value) != "a value crossing many tiny chunks" {
		t.Fatalf("chunked Get = (%q, %v)", value, vt)
	}
}

// Verifies: SYS-REQ-116 (config-aware streaming)
// SYS-REQ-116:nominal:nominal
// reqproof:proptest:skip targeted config witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserConfig(t *testing.T) {
	rp := NewReaderParser(
		strings.NewReader(`{'message':'it\'s\q'}`),
		Config{
			AllowSingleQuotes:   true,
			AllowUnknownEscapes: true,
			MaxBufferSize:       8,
		},
	)

	got, err := rp.GetString("message")
	if err != nil {
		t.Fatalf("lenient GetString returned error: %v", err)
	}
	if want := "it'sq"; got != want {
		t.Fatalf("lenient GetString = %q, want %q", got, want)
	}
}

// Verifies: SYS-REQ-116 (empty input)
// SYS-REQ-116:empty_input:nominal
// reqproof:proptest:skip targeted empty-stream witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderParserEmpty(t *testing.T) {
	rp := NewReaderParser(bytes.NewReader(nil))
	if _, vt, err := rp.Get("key"); !errors.Is(err, KeyPathNotFoundError) || vt != NotExist {
		t.Fatalf("empty Get = type %v, error %v; want NotExist, KeyPathNotFoundError", vt, err)
	}
}

type repeatedByteReader struct {
	remaining int64
	value     byte
}

func (r *repeatedByteReader) Read(p []byte) (int, error) {
	if r.remaining == 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	for i := range p {
		p[i] = r.value
	}
	r.remaining -= int64(len(p))
	return len(p), nil
}

type fixedChunkReader struct {
	data  []byte
	pos   int
	chunk int
}

func (r *fixedChunkReader) Read(p []byte) (int, error) {
	if r.pos == len(r.data) {
		return 0, io.EOF
	}
	if len(p) > r.chunk {
		p = p[:r.chunk]
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

// A bounded reader turns an accidental retry loop into a test failure.
type pauseReader struct {
	empty int
	calls int
}

func (r *pauseReader) Read(p []byte) (int, error) {
	r.calls++
	if r.calls > maxConsecutiveEmptyReads+1 {
		return 0, io.ErrUnexpectedEOF
	}
	if r.calls <= r.empty {
		return 0, nil
	}
	return copy(p, `"ok"`), io.EOF
}

// Verifies: SYS-REQ-116
// SYS-REQ-116:empty_input:negative
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderNoProgressLimit(t *testing.T) {
	r := &pauseReader{empty: maxConsecutiveEmptyReads + 1}
	if v, e := NewReaderParser(r).GetString(); e != io.ErrNoProgress || v != "" || r.calls != maxConsecutiveEmptyReads {
		t.Fatal(v, e, r.calls)
	}
	r = &pauseReader{empty: maxConsecutiveEmptyReads - 1}
	if v, e := NewReaderParser(r).GetString(); e != nil || v != "ok" || r.calls != maxConsecutiveEmptyReads {
		t.Fatal(v, e, r.calls)
	}
}

// Verifies: SYS-REQ-116, SYS-REQ-111
// SYS-REQ-111:missing_path:nominal
// SYS-REQ-116:boundary:nominal
// MCDC SYS-REQ-111: completes_without_panic_on_empty_key_component=T, handles_empty_member_in_context=T, path_component_is_empty_string=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserEmptyKey(t *testing.T) {
	tests := []struct {
		data string
		keys []string
	}{
		{`{"":1}`, []string{""}},
		{`{"a":0,"":{"b":"x"}}`, []string{"", "b"}},
		{`{"a":{"":[7,8]}}`, []string{"a", "", "[1]"}},
		{`{"":{"":true}}`, []string{"", ""}},
		{`[{"":1}]`, []string{"[0]", ""}},
		{`[{"":"first"},{"":"second"}]`, []string{"[1]", ""}},
		{`{"\"":0,"":1}`, []string{""}},
		{`{"":""}`, []string{""}},
		{`{"":null}`, []string{""}},
		{`{"a":1}`, []string{""}},
		{`{"a":1}`, []string{"a", ""}},
		{`[1,2]`, []string{""}},
		{`{}`, []string{""}},
		{``, []string{""}},
	}
	for _, tt := range tests {
		want, wantType, _, wantErr := Get([]byte(tt.data), tt.keys...)
		got, gotType, err := NewReaderParser(iotest.OneByteReader(strings.NewReader(tt.data))).Get(tt.keys...)
		if (got == nil) != (want == nil) || !bytes.Equal(got, want) || gotType != wantType || err != wantErr {
			t.Errorf("Get(%q) in %s = %q, %v, %v; package-level Get returns %q, %v, %v",
				tt.keys, tt.data, got, gotType, err, want, wantType, wantErr)
		}
	}
}

// Verifies: SYS-REQ-116, SYS-REQ-111
// SYS-REQ-116:empty_input:negative
// SYS-REQ-111:no_path_provided:nominal
// MCDC SYS-REQ-111: completes_without_panic_on_empty_key_component=T, handles_empty_member_in_context=T, path_component_is_empty_string=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderEmptyNameIsNotTheRoot(t *testing.T) {
	const data = `{"":"a\u0062","tail":true}`
	reader := func() *ReaderParser {
		return NewReaderParser(iotest.OneByteReader(strings.NewReader(data)))
	}
	if got, kind, err := reader().Get(); err != nil || kind != Object || string(got) != data {
		t.Fatalf("root = %q, %v, %v", got, kind, err)
	}
	var typeErr *readerTypeError
	if got, err := reader().GetString(); got != "" || err == nil {
		t.Fatalf("expected object type error, got %q, %v", got, err)
	} else if !errors.As(err, &typeErr) || typeErr.want != "string" || typeErr.value != data {
		t.Fatalf("unexpected type error %v", err)
	}
	oneByte := func(doc string) *ReaderParser {
		return NewReaderParser(iotest.OneByteReader(strings.NewReader(doc)))
	}
	if got, err := oneByte(`null`).GetString(); got != "" || err != NullValueError {
		t.Fatalf("null root = %q, %v", got, err)
	}
	if got, err := oneByte(`{"a":"wrong"}`).GetString("a", ""); got != "" || err != KeyPathNotFoundError {
		t.Fatalf("empty member below scalar = %q, %v", got, err)
	}
	if got, err := oneByte(`{"a":{"":"ab"}}`).GetString("a", ""); got != "ab" || err != nil {
		t.Fatalf("nested empty name = %q, %v", got, err)
	}
	if got, err := oneByte(`"r\u006fot"`).GetString(); err != nil || got != "root" {
		t.Fatalf("root string = %q, %v", got, err)
	}
	if got, err := NewReaderParser(strings.NewReader(`"root"`)).GetString(""); got != "" || err != KeyPathNotFoundError {
		t.Fatalf("member of string = %q, %v", got, err)
	}
	if got, err := reader().GetString(""); err != nil || got != "ab" {
		t.Fatalf("empty name = %q, %v", got, err)
	}
	if got, err := NewReaderParser(strings.NewReader(`{'':'x'}`), Lenient).GetString(""); err != nil || got != "x" {
		t.Fatalf("single quotes = %q, %v", got, err)
	}
	if got, err := NewReaderParser(strings.NewReader(`{"":null}`)).GetString(""); got != "" || err != NullValueError {
		t.Fatalf("null = %q, %v", got, err)
	}
	if got, err := NewReaderParser(strings.NewReader(`{"":""}`)).GetString(""); got != "" || err != nil {
		t.Fatalf("empty string = %q, %v", got, err)
	}
	if _, _, err := NewReaderParser(iotest.ErrReader(io.ErrUnexpectedEOF)).Get(""); err != io.ErrUnexpectedEOF {
		t.Fatalf("empty name must not hide transport error: %v", err)
	}
}

// End the last read with either EOF or an underlying I/O error, including
// when that read delivered data. The parser must consume those bytes first.
func readerWithFinalError(prefix string, err error) *ReaderParser {
	r := io.MultiReader(strings.NewReader(prefix), readerGrowthError{err})
	return NewReaderParser(iotest.DataErrReader(r), Config{MaxBufferSize: 2})
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderGetTruncationAndReadFailure(t *testing.T) {
	for _, tc := range []struct {
		prefix string
		key    string
		atEOF  error
	}{
		{`{`, "x", MalformedObjectError},
		{`{"`, "", MalformedStringError},
		{`{"\`, "", MalformedStringError},
		{`{""`, "", MalformedJsonError},
		{`{"" `, "", MalformedJsonError},
		{`{"x" `, "x", MalformedJsonError},
		{`{"x": `, "x", MalformedJsonError},
		{`{"":`, "", MalformedJsonError},
		{`{"a":`, "", MalformedJsonError},
		{`{"a": `, "x", MalformedJsonError},
		{`{"a":"v" `, "x", MalformedObjectError},
		{`{"a":0, `, "x", MalformedObjectError},
		{`{"a":["x`, "x", MalformedStringError},
		{`[`, "[1]", MalformedArrayError},
		{`[true `, "[1]", MalformedArrayError},
		{`[true, `, "[1]", MalformedArrayError},
		{`["open`, "[1]", MalformedStringError},
		{`[{}`, "x", MalformedArrayError},
		{`{"x":{`, "x", MalformedObjectError},
		{`{"x":[1`, "x", MalformedArrayError},
		{`"open`, "x", MalformedStringError},
	} {
		for _, terminal := range []error{io.EOF, io.ErrUnexpectedEOF} {
			want := terminal
			if terminal == io.EOF {
				want = tc.atEOF
			}
			v, typ, err := readerWithFinalError(tc.prefix, terminal).Get(tc.key)
			if v != nil || typ != NotExist || err != want {
				t.Errorf("Get(%q, %q) ending in %v = (%q, %v, %v), want no value and %v", tc.prefix, tc.key, terminal, v, typ, err, want)
			}
		}
	}

	// An unquoted scalar needs a delimiter or EOF. A genuine read error
	// could hide more digits, so it must never finalize a partial number.
	for _, tc := range []struct {
		input    string
		terminal error
		want     string
		typ      ValueType
		err      error
	}{
		{"42", io.EOF, "42", Number, nil},
		{"42", io.ErrUnexpectedEOF, "", NotExist, io.ErrUnexpectedEOF},
		{"42 ", io.ErrUnexpectedEOF, "42", Number, nil},
	} {
		v, typ, err := readerWithFinalError(tc.input, tc.terminal).Get()
		if string(v) != tc.want || typ != tc.typ || err != tc.err {
			t.Errorf("Get(%q) ending in %v = (%q, %v, %v), want (%q, %v, %v)", tc.input, tc.terminal, v, typ, err, tc.want, tc.typ, tc.err)
		}
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderMalformedPathAndDelimiter(t *testing.T) {
	for _, tc := range []struct {
		input, key string
		want       error
	}{
		{`{"x":1}`, "", KeyPathNotFoundError},
		{`{"":1}`, "x", KeyPathNotFoundError},
		{`{}`, "x", KeyPathNotFoundError},
		{`42`, "x", KeyPathNotFoundError},
		{`{"\u0061":0}`, "x", KeyPathNotFoundError},
		{`{"\q":0}`, "x", MalformedStringEscapeError},
		{`{x:1}`, "x", MalformedJsonError},
		{`{'x':1}`, "x", MalformedJsonError},
		{`{"x" 1}`, "x", MalformedJsonError},
		{`{"" 1}`, "", MalformedJsonError},
		{`{"\q":0,"":1}`, "", MalformedStringEscapeError},
		{"{\"\n\":1}", "\n", UnescapedControlCharacterError},
		{`{:1}`, "", MalformedJsonError},
		{`{'':1}`, "", MalformedJsonError},
		{`{""}`, "", MalformedJsonError},
		{`{"a":0 "x":1}`, "x", MalformedObjectError},
		{`{"a":0,}`, "x", MalformedObjectError},
		{`[0 1]`, "[1]", MalformedArrayError},
		{`[0,]`, "[1]", MalformedArrayError},
		{`[0]`, "[18446744073709551616]", KeyPathNotFoundError},
		{`[0,}`, "[1]", MalformedJsonError},
		{`{"x":[{]}`, "x", MalformedJsonError},
	} {
		v, typ, err := NewReaderParser(strings.NewReader(tc.input)).Get(tc.key)
		if v != nil || typ != NotExist || err != tc.want {
			t.Errorf("Get(%q, %q) = (%q, %v, %v), want no value and %v", tc.input, tc.key, v, typ, err, tc.want)
		}
	}
	if v, typ, err := NewReaderParser(nil).Get(); v != nil || typ != NotExist || err != KeyPathNotFoundError {
		t.Errorf("nil reader = (%q, %v, %v)", v, typ, err)
	}
}

// Verifies: SYS-REQ-116, SYS-REQ-115
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderQuotedAndNullValues(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  error
	}{
		{`null`, NullValueError},
		{`"\q"`, MalformedValueError},
		{`'text'`, UnknownValueTypeError},
	} {
		s, err := NewReaderParser(strings.NewReader(tc.input)).GetString()
		if s != "" || err != tc.want {
			t.Errorf("GetString(%q) = (%q, %v), want empty and %v", tc.input, s, err, tc.want)
		}
	}
	// In lenient mode a closing bracket inside single quotes belongs to
	// the string, even across a one-byte read boundary.
	src := `{"a":['x]y'],"b":1}`
	rp := NewReaderParser(iotest.OneByteReader(strings.NewReader(src)), Lenient)
	if v, typ, err := rp.Get("b"); err != nil || typ != Number || string(v) != "1" {
		t.Errorf("lenient lookup = (%q, %v, %v)", v, typ, err)
	}
	rp = NewReaderParser(strings.NewReader(src))
	if v, typ, err := rp.Get("b"); err != MalformedObjectError || typ != NotExist || v != nil {
		t.Errorf("strict lookup = (%q, %v, %v)", v, typ, err)
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderArrayEachErrorDelivery(t *testing.T) {
	for _, tc := range []struct {
		input         string
		terminal      error
		want          error
		values        int
		errorCallback bool
	}{
		{"", io.EOF, MalformedObjectError, 0, false},
		{"", io.ErrUnexpectedEOF, io.ErrUnexpectedEOF, 0, false},
		{"{}", io.EOF, MalformedArrayError, 0, false},
		{"[", io.EOF, MalformedArrayError, 0, false},
		{"[", io.ErrUnexpectedEOF, io.ErrUnexpectedEOF, 0, false},
		{"[ ]", io.EOF, nil, 0, false},
		{"[1 ", io.ErrUnexpectedEOF, io.ErrUnexpectedEOF, 1, false},
		{"[1 2]", io.EOF, MalformedArrayError, 1, false},
		{"[1,", io.EOF, MalformedArrayError, 1, false},
		{"[1,", io.ErrUnexpectedEOF, io.ErrUnexpectedEOF, 1, false},
		{"[1,]", io.EOF, MalformedArrayError, 1, false},
		{`[1,"open`, io.EOF, MalformedStringError, 1, true},
		{`[1,"open`, io.ErrUnexpectedEOF, io.ErrUnexpectedEOF, 1, true},
		{"[1,bad,3]", io.EOF, UnknownValueTypeError, 1, true},
	} {
		values, failures := 0, 0
		err := readerWithFinalError(tc.input, tc.terminal).ArrayEach(func(v []byte, typ ValueType, err error) {
			if err != nil {
				failures++
				if err != tc.want || typ != Unknown || v != nil || values != tc.values {
					t.Errorf("%q error callback after %d values = (%q, %v, %v)", tc.input, values, v, typ, err)
				}
				return
			}
			values++
			if failures != 0 || typ != Number || string(v) != "1" {
				t.Errorf("%q unexpected callback (%q, %v)", tc.input, v, typ)
			}
		})
		if err != tc.want || values != tc.values || failures > 1 || (failures == 1) != tc.errorCallback {
			t.Errorf("%q ending in %v = %d values, %d failures, %v, want %d values, error callback %t, %v", tc.input, tc.terminal, values, failures, err, tc.values, tc.errorCallback, tc.want)
		}
	}
}

// Verifies: SYS-REQ-116
// MCDC SYS-REQ-116: reader_can_supply_requested_value=F, reader_parser_provides_incremental_stream_access=F, reader_reports_input_error=T => TRUE
func TestReaderScannersRequireAFirstByte(t *testing.T) {
	if v, typ, err := readerWithFinalError("", io.ErrUnexpectedEOF).Get(); v != nil || typ != NotExist || err != io.ErrUnexpectedEOF {
		t.Fatalf("empty failed read = %q, %v, %v", v, typ, err)
	}
	// Compare an empty stream to one interrupted before it could deliver
	// a token. In particular, EOF may terminate a number only when at
	// least one byte of that number was read.
	for _, terminal := range []error{io.EOF, io.ErrUnexpectedEOF} {
		parser := func() *ReaderParser { return readerWithFinalError("", terminal) }
		want := terminal
		if terminal == io.EOF {
			want = MalformedJsonError
		}
		if raw, err := parser().captureValue(); raw != nil || err != want {
			t.Errorf("capture on %v = %q, %v, want no value and %v", terminal, raw, err, want)
		}
		if err := parser().skipValue(); err != want {
			t.Errorf("skip on %v = %v, want %v", terminal, err, want)
		}
		if err := parser().scanScalar(true); err != want {
			t.Errorf("scalar on %v = %v, want %v", terminal, err, want)
		}
		if err := parser().scanString(true); err != terminal {
			t.Errorf("string on %v = %v", terminal, err)
		}
		if matched, err := parser().readObjectKey("x"); matched || err != terminal {
			t.Errorf("key on %v = %v, %v", terminal, matched, err)
		}
	}
}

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

// Verifies: SYS-REQ-116 (bounded window over a skipped value)
// reqproof:proptest:skip deterministic read-window reuse witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserSkippedValueReusesWindow(t *testing.T) {
	const chunkSize = 1024
	data := `{"skip":"` + strings.Repeat("x", 128*chunkSize) + `","target":"found"}`
	allocs := testing.AllocsPerRun(3, func() {
		value, err := NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: chunkSize}).GetString("target")
		if err != nil || value != "found" {
			t.Fatalf("GetString after skipped value = %q, %v", value, err)
		}
	})
	// Allow for setup and the result, but not a new buffer for each read.
	// MC/DC probes allocate while recording branches. Keep output checks active.
	if allocs > 32 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
		t.Fatalf("%.0f allocations while skipping 128 chunks", allocs)
	}
}

func BenchmarkReaderParserSkippedValue(b *testing.B) {
	data := `{"skip":"` + strings.Repeat("x", 1<<20) + `","target":"found"}`
	for _, chunkSize := range []int{1024, defaultReaderBufferSize} {
		b.Run(fmt.Sprintf("chunk=%d", chunkSize), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				value, err := NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: chunkSize}).GetString("target")
				if err != nil || value != "found" {
					b.Fatalf("GetString after skipped value = %q, %v", value, err)
				}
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

// Verifies: SYS-REQ-116 (retain only the current key or array element)
// reqproof:proptest:skip deterministic sliding-window allocation witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderParserReusesWindowAcrossSplitTokens(t *testing.T) {
	const count = 2048
	// The unaligned window repeatedly splits member names and numbers.
	config := Config{MaxBufferSize: 31}
	object := "{" + strings.Repeat(`"skip":0,`, count) + `"target":"value"}`
	array := "[" + strings.Repeat("1234,", count-1) + "1234]"
	allocs := testing.AllocsPerRun(3, func() {
		value, vt, err := NewReaderParser(strings.NewReader(object), config).Get("target")
		if err != nil || vt != String || string(value) != "value" {
			t.Fatalf("Get = %q, %v, %v", value, vt, err)
		}
		seen := 0
		err = NewReaderParser(strings.NewReader(array), config).ArrayEach(func(value []byte, vt ValueType, err error) {
			if err != nil || vt != Number || string(value) != "1234" {
				t.Fatalf("element %d = %q, %v, %v", seen, value, vt, err)
			}
			seen++
		})
		if err != nil || seen != count {
			t.Fatalf("ArrayEach = %d elements, %v", seen, err)
		}
	})
	// MC/DC probes allocate while recording branches. Keep output checks active.
	if allocs > 32 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
		t.Fatalf("%.0f allocations across many split keys and array elements", allocs)
	}
}

func BenchmarkReaderParserSplitTokens(b *testing.B) {
	const count = 8192
	config := Config{MaxBufferSize: 1024}
	for _, size := range []int{1, count} {
		object := "{" + strings.Repeat(`"skip":0,`, size) + `"target":1}`
		array := "[" + strings.Repeat("1234,", size-1) + "1234]"
		b.Run(fmt.Sprintf("keys=%d", size), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(object)))
			for n := 0; n < b.N; n++ {
				value, vt, err := NewReaderParser(strings.NewReader(object), config).Get("target")
				if err != nil || vt != Number || string(value) != "1" {
					b.Fatalf("Get = %q, %v, %v", value, vt, err)
				}
			}
		})
		b.Run(fmt.Sprintf("numbers=%d", size), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(array)))
			for n := 0; n < b.N; n++ {
				sum := int64(0)
				err := NewReaderParser(strings.NewReader(array), config).ArrayEach(func(v []byte, _ ValueType, err error) {
					value, e := ParseInt(v)
					if err != nil || e != nil {
						b.Fatalf("ParseInt(%q) = %v, %v", v, err, e)
					}
					sum += value
				})
				if err != nil || sum != int64(size*1234) {
					b.Fatalf("sum = %d, %v", sum, err)
				}
			}
		})
	}
}

// Verifies: SYS-REQ-116, SYS-REQ-115
// reqproof:proptest:skip deterministic escaped-key and read-window boundaries
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestReaderEscapedKeyBoundaries(t *testing.T) {
	prefix := strings.Repeat("x", 96)
	// The same decoded name occurs twice. The first lacks the requested
	// child, so the second must still be discoverable in the unread suffix.
	name := prefix + "b🐈\n"
	raw := `{"\u006b":"\u0062"}`
	doc := `{"` + prefix + `\u0062\ud83d\udc08\n":{},"` + prefix + `b🐈\n":{"\u0061":` + raw + `}}`
	for _, width := range []int{1, 7, 101, 1024} {
		input := []byte(doc)
		cfg := Config{MaxBufferSize: width}
		rp := NewReaderParser(bytes.NewReader(input), cfg)
		got, kind, err := rp.Get(name, "a")
		if err != nil || kind != Object || string(got) != raw || string(input) != doc {
			t.Fatalf("window %d: got %q, %v, %v or source changed", width, got, kind, err)
		}
		wantEnd := int64(len(doc) - 2)
		if end := rp.bufStart + int64(rp.pos); end != wantEnd {
			t.Fatalf("window %d: end = %d, want %d", width, end, wantEnd)
		}

		unknown := `{"` + prefix + `\u0062\q":"\u0063"}`
		if _, _, err := NewReaderParser(strings.NewReader(unknown), cfg).Get(prefix + "bq"); err != MalformedStringEscapeError {
			t.Fatalf("window %d: unknown escape error = %v", width, err)
		}
		cfg.AllowUnknownEscapes = true
		s, err := NewReaderParser(strings.NewReader(unknown), cfg).GetString(prefix + "bq")
		if err != nil || s != "c" {
			t.Fatalf("window %d: lenient lookup = %q, %v", width, s, err)
		}
		broken := `{"` + prefix + `\u0062\u00ZZ":1,"target":2}`
		if _, _, err := NewReaderParser(strings.NewReader(broken), cfg).Get("target"); err != MalformedStringEscapeError {
			t.Fatalf("window %d: invalid Unicode escape in skipped key = %v", width, err)
		}
	}
}

// Verifies: SYS-REQ-116
// reqproof:proptest:skip deterministic long-key allocation witness
// MCDC SYS-REQ-116: reader_can_supply_requested_value=T, reader_parser_provides_incremental_stream_access=T, reader_reports_input_error=F => TRUE
func TestReaderLongEscapedKeyAllocations(t *testing.T) {
	data := "{" + strings.Repeat(`"`+strings.Repeat("x", 96)+`\u0062":0,`, 256) + `"target":1}`
	allocs := testing.AllocsPerRun(3, func() {
		got, kind, err := NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: 1024}).Get("target")
		if err != nil || kind != Number || string(got) != "1" {
			t.Fatalf("Get = %q, %v, %v", got, kind, err)
		}
	})
	// MC/DC probes allocate while recording branches. Keep output checks active.
	if allocs > 32 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
		t.Fatalf("%.0f allocations while skipping 256 escaped keys", allocs)
	}
}

func BenchmarkReaderParserEscapedKeys(b *testing.B) {
	prefix := strings.Repeat("x", 96)
	for _, tc := range []struct{ label, key string }{
		{"short", `x\u0062`},
		{"plain", prefix + "b"},
		{"escaped", prefix + `\u0062`},
	} {
		data := "{" + strings.Repeat(`"`+tc.key+`":0,`, 256) + `"target":1}`
		b.Run(tc.label, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for i := 0; i < b.N; i++ {
				got, kind, err := NewReaderParser(strings.NewReader(data), Config{MaxBufferSize: 1024}).Get("target")
				if err != nil || kind != Number || string(got) != "1" {
					b.Fatalf("Get = %q, %v, %v", got, kind, err)
				}
			}
		})
	}
}

package jsonparser

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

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

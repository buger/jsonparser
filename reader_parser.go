package jsonparser

import (
	"bytes"
	"io"
	"math/bits"
	"strconv"
)

const (
	defaultReaderBufferSize    = 64 * 1024
	defaultReaderMaxBufferSize = 64 * 1024 * 1024
	maxConsecutiveEmptyReads   = 100
)

// ReaderParser provides path-based access to a JSON stream. It is intended for
// one operation per stream: call Get, GetString, or ArrayEach after creating
// the parser. ReaderParser is not safe for concurrent use.
//
// Config.MaxBufferSize limits individual reads. The parser retains the
// complete member name during comparison, including names that do not match.
// A name, returned value or ArrayEach element can exceed the read window.
// Documents: SYS-REQ-116
type ReaderParser struct {
	reader   io.Reader
	window   []byte
	buf      []byte
	bufStart int64
	pos      int
	config   Config

	readErr    error
	emptyReads int
}

// NewReaderParser creates a streaming parser. If opts contains a Config, the
// first Config controls lenient parsing and the sliding-window size.
// SYS-REQ-116
func NewReaderParser(r io.Reader, opts ...Config) *ReaderParser {
	config := DefaultConfig
	if len(opts) > 0 {
		config = opts[0]
	}
	return &ReaderParser{
		reader: r,
		config: config,
	}
}

// Get returns the value addressed by keys without loading the whole document.
// As with the package-level Get, string values are returned without quotes but
// retain their JSON escapes. An empty key selects an empty object name.
// With no keys, Get reads the root value.
// SYS-REQ-116, SYS-REQ-111
func (rp *ReaderParser) Get(keys ...string) (value []byte, vt ValueType, err error) {
	if _, err := rp.skipWhitespace(); err != nil {
		if err == io.EOF {
			return nil, NotExist, KeyPathNotFoundError
		}
		return nil, NotExist, err
	}

	var raw []byte
	if len(keys) == 0 {
		raw, err = rp.captureValue()
	} else {
		var found bool
		found, raw, err = rp.findValue(keys, 0)
		if err == nil && !found {
			err = KeyPathNotFoundError
		}
	}
	if err != nil {
		return nil, NotExist, err
	}

	value, vt, _, err = rp.config.Get(raw)
	if err != nil {
		return value, vt, err
	}
	return value, vt, nil
}

// GetString returns and decodes the string addressed by keys.
// SYS-REQ-116
func (rp *ReaderParser) GetString(keys ...string) (string, error) {
	value, vt, err := rp.Get(keys...)
	if err != nil {
		return "", err
	}
	if vt != String {
		if vt == Null {
			return "", NullValueError
		}
		return "", valueTypeError("string", value)
	}
	if bytes.IndexByte(value, '\\') == -1 {
		return string(value), nil
	}

	var stackbuf [unescapeStackBufSize]byte
	unescaped, err := unescapeConfig(rp.config, value, stackbuf[:])
	if err != nil {
		return "", MalformedValueError
	}
	return string(unescaped), nil
}

// ArrayEach incrementally iterates a root JSON array. Callback value slices are
// valid for the duration of the callback and must be copied if retained.
// Memory use is bounded by the largest element plus the sliding read window.
// SYS-REQ-116
func (rp *ReaderParser) ArrayEach(cb func(value []byte, vt ValueType, err error)) error {
	b, err := rp.skipWhitespace()
	if err != nil {
		if err == io.EOF {
			return MalformedObjectError
		}
		return err
	}
	if b != '[' {
		return MalformedArrayError
	}
	rp.pos++

	b, err = rp.skipWhitespace()
	if err != nil {
		if err == io.EOF {
			return MalformedArrayError
		}
		return err
	}
	if b == ']' {
		rp.pos++
		return nil
	}

	var retryAt int64
	for {
		if run, commas := rp.bufferedIntegers(&retryAt); commas != 0 {
			start := 0
			for ; commas != 0; commas &= commas - 1 {
				end := bits.TrailingZeros64(commas)
				cb(run[start:end:end], Number, nil)
				start = end + 1
			}
		} else {
			raw, captureErr := rp.captureValue()
			if captureErr != nil {
				cb(nil, Unknown, captureErr)
				return captureErr
			}

			value, vt, _, valueErr := arrayElement(rp.config, raw)
			if vt == Number && valueErr != nil {
				cb(nil, Unknown, MalformedArrayError)
				return MalformedArrayError
			}
			cb(value, vt, valueErr)
			if valueErr != nil {
				return valueErr
			}
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return MalformedArrayError
			}
			return err
		}
		switch b {
		case ']':
			rp.pos++
			return nil
		case ',':
			rp.pos++
		default:
			return MalformedArrayError
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return MalformedArrayError
			}
			return err
		}
		if b == ']' {
			return MalformedArrayError
		}
	}
}

// Only consume whole integers already in the read window. Leave the last
// comma for the caller's ordinary separator, refill and error handling.
// SYS-REQ-116
func (rp *ReaderParser) bufferedIntegers(retryAt *int64) ([]byte, uint64) {
	data := rp.buf[rp.pos:]
	if len(data) < 64 || data[0]-'0' > 9 {
		return nil, 0
	}
	pos := rp.bufStart + int64(rp.pos)
	if pos < *retryAt {
		return nil, 0
	}
	commas, n := integerRun(data)
	if n == 0 {
		// Avoid rescanning the same bytes for every decimal or mixed value.
		*retryAt = pos + 64
		return nil, 0
	}
	rp.pos += n - 1
	return data[:n], commas
}

// findValue resolves keys[depth:] against the value at rp.pos. A not-found
// result consumes the current value so a containing object can continue past a
// duplicate key. A found result leaves the final value in the sliding buffer.
// SYS-REQ-116
func (rp *ReaderParser) findValue(keys []string, depth int) (bool, []byte, error) {
	b, err := rp.skipWhitespace()
	if err != nil {
		if err == io.EOF {
			return false, nil, MalformedJsonError
		}
		return false, nil, err
	}
	if depth == len(keys) {
		raw, err := rp.captureValue()
		return err == nil, raw, err
	}
	switch b {
	case '{':
		return rp.findObjectValue(keys, depth)
	case '[':
		return rp.findArrayValue(keys, depth)
	default:
		if err := rp.skipValue(); err != nil {
			return false, nil, err
		}
		return false, nil, nil
	}
}

// SYS-REQ-116
func (rp *ReaderParser) findObjectValue(keys []string, depth int) (bool, []byte, error) {
	rp.pos++ // opening {

	b, err := rp.skipWhitespace()
	if err != nil {
		if err == io.EOF {
			return false, nil, MalformedObjectError
		}
		return false, nil, err
	}
	if b == '}' {
		rp.pos++
		return false, nil, nil
	}

	for {
		matches, err := rp.readObjectKey(keys[depth])
		if err != nil {
			return false, nil, err
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return false, nil, MalformedJsonError
			}
			return false, nil, err
		}
		if b != ':' {
			return false, nil, MalformedJsonError
		}
		rp.pos++

		if matches {
			found, raw, err := rp.findValue(keys, depth+1)
			if err != nil || found {
				return found, raw, err
			}
		} else {
			if _, err := rp.skipWhitespace(); err != nil {
				if err == io.EOF {
					return false, nil, MalformedJsonError
				}
				return false, nil, err
			}
			if err := rp.skipValue(); err != nil {
				return false, nil, err
			}
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return false, nil, MalformedObjectError
			}
			return false, nil, err
		}
		switch b {
		case '}':
			rp.pos++
			return false, nil, nil
		case ',':
			rp.pos++
		default:
			return false, nil, MalformedObjectError
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return false, nil, MalformedObjectError
			}
			return false, nil, err
		}
		if b == '}' {
			return false, nil, MalformedObjectError
		}
	}
}

// SYS-REQ-116
func (rp *ReaderParser) findArrayValue(keys []string, depth int) (bool, []byte, error) {
	wanted, ok := parseReaderArrayIndex(keys[depth])
	if !ok {
		if err := rp.skipValue(); err != nil {
			return false, nil, err
		}
		return false, nil, nil
	}

	rp.pos++ // opening [
	b, err := rp.skipWhitespace()
	if err != nil {
		if err == io.EOF {
			return false, nil, MalformedArrayError
		}
		return false, nil, err
	}
	if b == ']' {
		rp.pos++
		return false, nil, nil
	}

	var retryAt int64
	for index := 0; ; index++ {
		if index == wanted {
			found, raw, err := rp.findValue(keys, depth+1)
			if err != nil || found {
				return found, raw, err
			}
		} else {
			// A 64-byte run can cover at most 32 integers and their
			// commas. Never skip the requested element.
			var commas uint64
			if wanted-index >= 32 {
				_, commas = rp.bufferedIntegers(&retryAt)
			}
			if commas != 0 {
				index += bits.OnesCount64(commas) - 1
			} else if err := rp.skipValue(); err != nil {
				return false, nil, err
			}
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return false, nil, MalformedArrayError
			}
			return false, nil, err
		}
		switch b {
		case ']':
			rp.pos++
			return false, nil, nil
		case ',':
			rp.pos++
		default:
			return false, nil, MalformedArrayError
		}

		b, err = rp.skipWhitespace()
		if err != nil {
			if err == io.EOF {
				return false, nil, MalformedArrayError
			}
			return false, nil, err
		}
		if b == ']' {
			return false, nil, MalformedArrayError
		}
	}
}

// SYS-REQ-116
func parseReaderArrayIndex(key string) (int, bool) {
	if !isIndexComponent(key) {
		return 0, false
	}
	index, err := strconv.Atoi(key[1 : len(key)-1])
	// isIndexComponent admits only unsigned decimal digits.
	return index, err == nil
}

// SYS-REQ-116
func (rp *ReaderParser) readObjectKey(wanted string) (bool, error) {
	b, err := rp.peekByte(false)
	if err != nil {
		return false, err
	}
	if b != '"' && !(b == '\'' && rp.config.AllowSingleQuotes) {
		return false, MalformedJsonError
	}

	// The parent prefix is no longer needed. Discarding it before retaining the
	// key ensures that an arbitrarily late key does not grow the window.
	rp.discardConsumed()
	start := rp.pos
	if err := rp.scanString(true); err != nil {
		return false, err
	}
	token := rp.buf[start:rp.pos]
	body := token[1 : len(token)-1]
	if bytes.IndexByte(body, '\\') == -1 {
		return string(body) == wanted, nil
	}

	// We have consumed the whole key in the reader's private buffer.
	// Every escape shrinks on decode. Reusing the body leaves the
	// unread suffix and stream offsets intact, even across refills.
	unescaped, err := unescapeConfig(rp.config, body, body)
	if err != nil {
		return false, err
	}
	return string(unescaped) == wanted, nil
}

// SYS-REQ-116
func (rp *ReaderParser) captureValue() ([]byte, error) {
	if _, err := rp.skipWhitespace(); err != nil {
		if err == io.EOF {
			return nil, MalformedJsonError
		}
		return nil, err
	}

	// Retain only this value and any already-read suffix. The suffix is at most
	// one read chunk; prefixes consumed while locating the value are released.
	rp.discardConsumed()
	start := rp.pos
	if err := rp.scanValue(true); err != nil {
		return nil, err
	}
	return rp.buf[start:rp.pos], nil
}

// SYS-REQ-116
func (rp *ReaderParser) skipValue() error {
	return rp.scanValue(false)
}

// SYS-REQ-116
func (rp *ReaderParser) scanValue(retain bool) error {
	b, err := rp.peekByte(retain)
	if err != nil {
		if err == io.EOF {
			return MalformedJsonError
		}
		return err
	}

	switch {
	case b == '"' || (b == '\'' && rp.config.AllowSingleQuotes):
		return rp.scanString(retain)
	case b == '[' || b == '{':
		return rp.scanComposite(retain, b)
	default:
		return rp.scanScalar(retain)
	}
}

// SYS-REQ-116
func (rp *ReaderParser) scanString(retain bool) error {
	quote, err := rp.peekByte(retain)
	if err != nil {
		return err
	}
	rp.pos++
	escaped := false

	for {
		// Consume ordinary bytes directly from this window. A trailing
		// backslash must still reach the state machine before a refill.
		if !escaped && len(rp.buf)-rp.pos >= 8 {
			end, ok := unescapedQuote(rp.buf, rp.pos, uint64(quote)*swarLsb)
			rp.pos = end
			if ok {
				rp.pos++
				return nil
			}
		}
		b, err := rp.peekByte(retain)
		if err != nil {
			if err == io.EOF {
				return MalformedStringError
			}
			return err
		}
		rp.pos++

		if b < 0x20 {
			return UnescapedControlCharacterError
		}
		if escaped {
			escaped = false
			continue
		}
		if b == '\\' {
			escaped = true
			continue
		}
		if b == quote {
			return nil
		}
	}
}

// SYS-REQ-116
func (rp *ReaderParser) scanComposite(retain bool, opening byte) error {
	// A complete buffered value needs no per-byte reader calls. On
	// truncation or bad input use the streaming scanner for refills,
	// exact error reporting and the original position on failure.
	if data := rp.buf[rp.pos:]; len(data) >= 64 {
		if n := scanBlock(rp.config, data, opening, closingDelimiter(opening), true); n > 0 {
			rp.pos += n
			return nil
		}
	}
	stack := []byte{closingDelimiter(opening)}
	rp.pos++

	for len(stack) > 0 {
		b, err := rp.peekByte(retain)
		if err != nil {
			if err == io.EOF {
				if opening == '[' {
					return MalformedArrayError
				}
				return MalformedObjectError
			}
			return err
		}

		if b == '"' || (b == '\'' && rp.config.AllowSingleQuotes) {
			if err := rp.scanString(retain); err != nil {
				return err
			}
			continue
		}

		switch b {
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if b != stack[len(stack)-1] {
				return MalformedJsonError
			}
			stack = stack[:len(stack)-1]
		}
		rp.pos++
	}
	return nil
}

// SYS-REQ-116
func closingDelimiter(opening byte) byte {
	if opening == '[' {
		return ']'
	}
	return '}'
}

// SYS-REQ-116
func (rp *ReaderParser) scanScalar(retain bool) error {
	consumed := false
	for {
		_, err := rp.peekByte(retain)
		if err != nil {
			if err == io.EOF && consumed {
				return nil
			}
			if err == io.EOF {
				return MalformedJsonError
			}
			return err
		}
		// Leave the delimiter in the buffer for the enclosing container.
		n := tokenEnd(rp.buf[rp.pos:])
		if n == 0 && !consumed {
			return MalformedJsonError
		}
		rp.pos += n
		if rp.pos < len(rp.buf) {
			return nil
		}
		consumed = true
	}
}

// SYS-REQ-116
//
//	reqproof:lemma delim_spec func(b byte) bool {
//	  return isReaderValueDelimiter(b) == ((b >= 9 && b <= 10) || b == 13 || b == 32 || b == 44 || b == 93 || b == 125)
//	}
func isReaderValueDelimiter(b byte) bool {
	return isJSONWhitespace(b) || b == ',' || b == '}' || b == ']'
}

// skipWhitespace leaves the first non-space byte in the window and returns
// it to the caller. The next read of that byte cannot require more input.
// SYS-REQ-116
func (rp *ReaderParser) skipWhitespace() (byte, error) {
	for {
		b, err := rp.peekByte(false)
		if err != nil {
			return 0, err
		}
		if !isJSONWhitespace(b) {
			return b, nil
		}
		rp.pos = skipJSONSpace(rp.buf, rp.pos+1)
	}
}

// peekByte returns the next byte. When retain is false, fully consumed chunks
// are discarded before reading more data.
// SYS-REQ-116
func (rp *ReaderParser) peekByte(retain bool) (byte, error) {
	for rp.pos >= len(rp.buf) {
		if !retain {
			rp.discardConsumed()
		}
		if err := rp.readMore(); err != nil {
			return 0, err
		}
	}
	return rp.buf[rp.pos], nil
}

// SYS-REQ-116
func (rp *ReaderParser) readMore() error {
	if rp.readErr != nil {
		return rp.readErr
	}
	if rp.reader == nil {
		rp.readErr = io.EOF
		return rp.readErr
	}

	readSize := defaultReaderBufferSize
	maxBufferSize := rp.config.MaxBufferSize
	if maxBufferSize <= 0 {
		maxBufferSize = defaultReaderMaxBufferSize
	}
	if readSize > maxBufferSize {
		readSize = maxBufferSize
	}

	oldLen := len(rp.buf)
	if oldLen <= readSize {
		// Reclaim the consumed prefix only on refill. A split key or
		// element can leave a partial token before the next full read.
		// Keep at most two chunks for reuse, even after a large capture.
		if len(rp.window) < oldLen+readSize {
			size := readSize
			if oldLen != 0 {
				size *= 2
			}
			rp.window = make([]byte, size)
		}
		copy(rp.window, rp.buf)
		rp.buf = rp.window[:oldLen]
	} else if cap(rp.buf)-oldLen < readSize {
		// The active value already exceeds one chunk, so doubling
		// always leaves room for the next read. Keep this allocation
		// separate from the reusable window.
		grown := make([]byte, oldLen, 2*cap(rp.buf))
		copy(grown, rp.buf)
		rp.buf = grown
	}
	rp.buf = rp.buf[:oldLen+readSize]
	n, err := rp.reader.Read(rp.buf[oldLen:])
	rp.buf = rp.buf[:oldLen+n]

	if n > 0 {
		rp.emptyReads = 0
		if err != nil {
			rp.readErr = err
		}
		return nil
	}
	if err != nil {
		rp.readErr = err
		return err
	}

	rp.emptyReads++
	if rp.emptyReads >= maxConsecutiveEmptyReads {
		rp.readErr = io.ErrNoProgress
		return rp.readErr
	}
	return nil
}

// SYS-REQ-116
func (rp *ReaderParser) discardConsumed() {
	if rp.pos == 0 {
		return
	}
	rp.bufStart += int64(rp.pos)
	rp.buf = rp.buf[rp.pos:]
	rp.pos = 0
}

// SYS-REQ-116
func valueTypeError(want string, value []byte) error {
	return &readerTypeError{want: want, value: string(value)}
}

type readerTypeError struct {
	want  string
	value string
}

// SYS-REQ-116
func (e *readerTypeError) Error() string {
	return "Value is not a " + e.want + ": " + e.value
}

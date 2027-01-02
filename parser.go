package jsonparser

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"strconv"
)

// Errors
var (
	KeyPathNotFoundError           = errors.New("Key path not found")
	UnknownValueTypeError          = errors.New("Unknown value type")
	MalformedJsonError             = errors.New("Malformed JSON error")
	MalformedStringError           = errors.New("Value is string, but can't find closing '\"' symbol")
	MalformedArrayError            = errors.New("Value is array, but can't find closing ']' symbol")
	MalformedObjectError           = errors.New("Value looks like object, but can't find closing '}' symbol")
	MalformedValueError            = errors.New("Value looks like Number/Boolean/None, but can't find its end: ',' or '}' symbol")
	OverflowIntegerError           = errors.New("Value is number, but overflowed while parsing")
	OverflowFloatError             = errors.New("Value is number, but out of float64 range")
	MalformedStringEscapeError     = errors.New("Encountered an invalid escape sequence in a string")
	UnescapedControlCharacterError = errors.New("Value is string, but contains an unescaped control character")
	NullValueError                 = errors.New("Value is null")
)

// How much stack space to allocate for unescaping JSON strings; if a string longer
// than this needs to be escaped, it will result in a heap allocation
const unescapeStackBufSize = 64

// SYS-REQ-044
//
//	reqproof:lemma tokenEnd_in_range func(data []byte) bool {
//	  r := tokenEnd(data)
//	  return r >= 0 && r <= len(data)
//	}
//
//	reqproof:lemma tokenEnd_nonneg func(data []byte) bool {
//	  // tokenEnd never signals via a negative sentinel — the empty-input
//	  // path returns len(data)==0 (still nonneg), and any hit returns the
//	  // loop index (also nonneg).
//	  return tokenEnd(data) >= 0
//	}
//
//	reqproof:lemma tokenEnd_empty_zero func(data []byte) bool {
//	  return !(len(data) == 0) || tokenEnd(data) == 0
//	}
//
//	reqproof:lemma tokenEnd_path_indexable_implies_nonneg func(data []byte) bool {
//	  r := tokenEnd(data)
//	  if r < len(data) {
//	    return r >= 0
//	  }
//	  return true
//	}
func tokenEnd(data []byte) int {
	for i, c := range data {
		// reqproof:invariant 0 <= i
		// reqproof:invariant i <= len(data)
		if c != 32 && c != 10 && c != 13 && c != 9 && c != 44 && c != 125 && c != 93 {
			continue
		}
		return i
	}

	return len(data)
}

// isJSONWhitespace reports whether b is one of the four JSON whitespace bytes
// (space 0x20, tab 0x09, LF 0x0A, CR 0x0D) per RFC 8259 §2. Used by Delete's
// trailing-comma cleanup to decide whether the byte at endOffset+tokEnd is
// whitespace preceding a comma, so the cleanup advances past both. The byte
// set mirrors tokenEnd's whitespace classification above.
// SYS-REQ-010, SYS-REQ-034, SYS-REQ-035
//
//	reqproof:lemma space_spec func(b byte) bool {
//	  return isJSONWhitespace(b) == ((b >= 9 && b <= 10) || b == 13 || b == 32)
//	}
func isJSONWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// SYS-REQ-001
// NOTE: findTokenStart's two-conditional-return body shape exposes
// the translator's __early_val scoping bug; we leave it without an
// in-range lemma. (Documented as a Phase S.2c.4 follow-up.)
func findTokenStart(data []byte, token byte) int {
	for i := len(data) - 1; i >= 0; i-- {
		switch data[i] {
		case token:
			return i
		case '[', '{':
			return 0
		}
	}

	return 0
}

// SYS-REQ-033, SYS-REQ-035, SYS-REQ-046, SYS-REQ-056, SYS-REQ-115
func findKeyStartConfig(config Config, data []byte, key string) (int, error) {
	i := nextTokenConfig(config, data)
	if i == -1 {
		return i, KeyPathNotFoundError
	}
	ln := len(data)
	// Note: nextToken returning non-negative (checked above) guarantees ln > 0,
	// so the former ln > 0 guard was tautological and has been removed.
	if data[i] == '{' || data[i] == '[' {
		i += 1
	}
	// key is compared as is against the unescaped JSON keys, the same way
	// searchKeys matches the path for Get, Set and EachKey. It must not be
	// unescaped itself, and must not share stackbuf with the JSON keys.
	var stackbuf [unescapeStackBufSize]byte // stack-allocated array for allocation-free unescaping of small strings

	for i < ln {
		switch data[i] {
		case '"', '\'':
			quote := data[i]
			if quote == '\'' && !config.AllowSingleQuotes {
				break
			}
			i++
			keyBegin := i

			strEnd, keyEscaped := stringEndConfig(config, data[i:], quote)
			if strEnd == -1 {
				break
			}
			i += strEnd
			keyEnd := i - 1

			valueOffset := nextTokenConfig(config, data[i:])
			if valueOffset == -1 {
				break
			}

			i += valueOffset

			// if string is a key, and key level match
			k := data[keyBegin:keyEnd]
			// for unescape: if there are no escape sequences, this is cheap; if there are, it is a
			// bit more expensive, but causes no allocations unless len(key) > unescapeStackBufSize
			if keyEscaped {
				if ku, err := unescapeConfig(config, k, stackbuf[:]); err != nil {
					break
				} else {
					k = ku
				}
			}

			if data[i] == ':' && len(key) == len(k) && bytesToString(&k) == key {
				return keyBegin - 1, nil
			}

		case '[':
			end := blockEndConfig(config, data[i:], data[i], ']')
			if end == -1 {
				return -1, KeyPathNotFoundError
			}
			i += end
		case '{':
			end := blockEndConfig(config, data[i:], data[i], '}')
			if end == -1 {
				return -1, KeyPathNotFoundError
			}
			i += end
		}
		i++
	}

	return -1, KeyPathNotFoundError
}

// SYS-REQ-001
//
//	reqproof:lemma tokenStart_in_range func(data []byte) bool {
//	  r := tokenStart(data)
//	  return r >= 0 && r <= len(data)
//	}
//
//	reqproof:lemma tokenStart_nonneg func(data []byte) bool {
//	  return tokenStart(data) >= 0
//	}
//
//	reqproof:lemma tokenStart_empty_zero func(data []byte) bool {
//	  return !(len(data) == 0) || tokenStart(data) == 0
//	}
//
//	reqproof:lemma tokenStart_path_indexable_when_nonempty func(data []byte) bool {
//	  r := tokenStart(data)
//	  if len(data) > 0 {
//	    return r >= 0 && r < len(data)
//	  }
//	  return r == 0
//	}
func tokenStart(data []byte) int {
	for i := len(data) - 1; i >= 0; i-- {
		// reqproof:invariant -1 <= i
		// reqproof:invariant i < len(data)
		c := data[i]
		if c != 10 && c != 13 && c != 9 && c != 44 && c != 123 && c != 91 {
			continue
		}
		return i
	}

	return 0
}

// SYS-REQ-001
// Find position of next character which is not whitespace
//
//	reqproof:lemma nextToken_in_range func(data []byte) bool {
//	  r := nextToken(data)
//	  return r >= -1 && r < len(data)
//	}
//
//	reqproof:lemma nextToken_empty_neg func(data []byte) bool {
//	  return !(len(data) == 0) || nextToken(data) == -1
//	}
//
//	reqproof:lemma nextToken_signed_disjoint func(data []byte) bool {
//	  r := nextToken(data)
//	  // Result is either -1 (sentinel) or a non-negative index — never -2 or below
//	  return r == -1 || r >= 0
//	}
//
//	reqproof:lemma nextToken_path_indexable_implies_lt_len func(data []byte) bool {
//	  r := nextToken(data)
//	  if r >= 0 {
//	    return r < len(data)
//	  }
//	  return true
//	}
func nextToken(data []byte) int {
	return nextTokenConfig(DefaultConfig, data)
}

// SYS-REQ-115
func nextTokenConfig(_ Config, data []byte) int {
	for i, c := range data {
		// reqproof:invariant 0 <= i
		// reqproof:invariant i <= len(data)
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			continue
		}
		return i
	}

	return -1
}

// SYS-REQ-001
// Find position of last character which is not whitespace
//
//	reqproof:lemma lastToken_in_range func(data []byte) bool {
//	  r := lastToken(data)
//	  return r >= -1 && r < len(data)
//	}
//
//	reqproof:lemma lastToken_empty_neg func(data []byte) bool {
//	  return !(len(data) == 0) || lastToken(data) == -1
//	}
//
//	reqproof:lemma lastToken_signed_disjoint func(data []byte) bool {
//	  r := lastToken(data)
//	  // Result is either -1 (sentinel) or a non-negative index — never -2 or below
//	  return r == -1 || r >= 0
//	}
//
//	reqproof:lemma lastToken_path_indexable_implies_lt_len func(data []byte) bool {
//	  r := lastToken(data)
//	  if r >= 0 {
//	    return r < len(data)
//	  }
//	  return true
//	}
func lastToken(data []byte) int {
	for i := len(data) - 1; i >= 0; i-- {
		// reqproof:invariant -1 <= i
		// reqproof:invariant i < len(data)
		c := data[i]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			continue
		}
		return i
	}

	return -1
}

// SYS-REQ-045
// Tries to find the end of string
// Support if string contains escaped quote symbols.
func stringEnd(data []byte) (int, bool) {
	return stringEndConfig(DefaultConfig, data, '"')
}

// SYS-REQ-115
func stringEndConfig(config Config, data []byte, quote byte) (int, bool) {
	// Delimiter-only callers use the malformed-string sentinel for any
	// unusable token. Get and ObjectEach report the specific cause.
	end, escaped, control := stringEndControl(config, data, quote)
	if control {
		return -1, escaped
	}
	return end, escaped
}

// Replicated bytes for word-at-a-time string scans.
const (
	swarLsb            = 0x0101010101010101
	swarMsb            = 0x8080808080808080
	broadcastBackslash = uint64('\\') * swarLsb
	broadcast20        = uint64(0x20) * swarLsb
)

// stringEndControl is stringEndConfig plus a report of whether the string
// content holds a byte below 0x20, which RFC 8259 section 7 requires to be
// escaped. The check rides along in the existing word-at-a-time scan.
// SYS-REQ-045, SYS-REQ-115
func stringEndControl(_ Config, data []byte, quote byte) (int, bool, bool) {
	i, plain := unescapedQuote(data, 0, uint64(quote)*swarLsb)
	if plain {
		return i + 1, false, false
	}
	return stringTail(data, i, quote)
}

// Resume at the first unchecked word. Skip one byte after each escape,
// including a quote, but still flag raw controls in that position.
// SYS-REQ-045, SYS-REQ-115
func stringTail(data []byte, i int, quote byte) (int, bool, bool) {
	n := len(data)
	escaped, control := false, false
	// Wait for a run of ordinary bytes before trying another word.
	// Dense escapes stay in the scalar loop.
	resume := i + 8
	for ; i < n; i++ {
		c := data[i]
		if c == quote {
			return i + 1, escaped, control
		}
		if c == '\\' {
			escaped = true
			i++
			if i == n {
				break
			}
			c = data[i]
			resume = i + 8
		} else if i == resume {
			j, ok := unescapedQuote(data, i, uint64(quote)*swarLsb)
			if ok {
				return j + 1, escaped, control
			}
			resume = j + 8
			// Revisit the first unchecked byte, which may be a delimiter.
			i = j - 1
			continue
		}
		if c < 0x20 {
			control = true
		}
	}
	return -1, escaped, control
}

// SYS-REQ-046
// Find end of the data structure, array or object.
// For array openSym and closeSym will be '[' and ']', for object '{' and '}'
func blockEnd(data []byte, openSym byte, closeSym byte) int {
	return blockEndConfig(DefaultConfig, data, openSym, closeSym)
}

var structural = [256]bool{'"': true, '\'': true, '[': true, ']': true, '{': true, '}': true}

// keyScanStop marks the bytes that scanKeyScope handles. A stray
// closing bracket has to reach the mutation check even during a key scan.
var keyScanStop = [256]bool{'"': true, '\'': true, '[': true, ']': true, '{': true, '}': true, ':': true}

// SYS-REQ-115
func blockEndConfig(config Config, data []byte, openSym byte, closeSym byte) int {
	return scanBlock(config, data, openSym, closeSym, false)
}

// When locating a path we may skip a damaged sibling using its outer
// delimiters. When returning a value every nested delimiter must match.
// SYS-REQ-017, SYS-REQ-026, SYS-REQ-042, SYS-REQ-046, SYS-REQ-115
func scanBlock(config Config, data []byte, openSym, closeSym byte, selected bool) int {
	// Reject a large unfinished container before growing a stack for
	// every opener. Complete documents usually end on their closer.
	// A possible match (even inside a string) still needs the full scan.
	if len(data) >= 64<<10 {
		close := closingDelimiter(data[0])
		if data[len(data)-1] != close && bytes.IndexByte(data, close) < 0 {
			return -1
		}
	}
	var local [32]byte
	var stack []byte
	if selected {
		stack = local[:0]
	}
	return scanBlockStart(config, data, openSym, closeSym, stack)
}

// unescapedQuote starts just after the opening quote. The delimiter
// is broadcast across all eight lanes. Return the closing index on success.
// Otherwise resume at the first unchecked word or tail. No escape can
// straddle the resume point.
// SYS-REQ-045, SYS-REQ-115, SYS-REQ-116
func unescapedQuote(data []byte, i int, q uint64) (int, bool) {
	for ; i <= len(data)-8; i += 8 {
		w := binary.LittleEndian.Uint64(data[i:])
		// All three masks preserve the high bits. Only the earliest
		// matching byte is reliable after a borrow.
		quotes := ((w ^ q) - swarLsb) &^ w & swarMsb
		special := (((w ^ broadcastBackslash) - swarLsb) | (w - broadcast20)) &^ w & swarMsb
		if quotes|special != 0 {
			qbit := bits.TrailingZeros64(quotes)
			if qbit < bits.TrailingZeros64(special) {
				return i + qbit/8, true
			}
			break
		}
	}
	return i, false
}

// Outside strings only quotes and brackets can change the nesting.
// OR each byte with the bits that differ within each group. This may
// stop early (e.g. on '#'), but cannot miss a delimiter. The caller
// rechecks the entire candidate word, including configured quote rules.
// SYS-REQ-046, SYS-REQ-115
func skipArrayRun(data []byte, i int) int {
	for ; i <= len(data)-8; i += 8 {
		w := binary.LittleEndian.Uint64(data[i:])
		brackets := (w | (0x26 * swarLsb)) ^ (0x7f * swarLsb) // [ ] { }
		quotes := (w | (0x05 * swarLsb)) ^ (0x27 * swarLsb)   // " '
		if ((brackets-swarLsb)|(quotes-swarLsb))&^w&swarMsb != 0 {
			break
		}
	}
	return i
}

// A non-nil stack checks both kinds of delimiter and can resume a
// checked prefix. With a nil stack only count the requested delimiter.
// SYS-REQ-017, SYS-REQ-026, SYS-REQ-042, SYS-REQ-046, SYS-REQ-056, SYS-REQ-115
func scanBlockFrom(config Config, data []byte, openSym, closeSym byte, stack []byte) int {
	selected := stack != nil
	level := 0
	i := 0
	ln := len(data)

	for i < ln {
		// Fast-skip non-structural bytes before dispatching to the switch.
		for ; i < ln; i++ {
			if structural[data[i]] {
				break
			}
		}
		if i >= ln {
			break
		}
		switch data[i] {
		case '"', '\'': // If inside a configured string, skip it
			quote := data[i]
			if quote == '\'' && !config.AllowSingleQuotes {
				break
			}
			j, ok := unescapedQuote(data, i+1, uint64(quote)*swarLsb)
			if ok {
				i = j
				break
			}
			end, _, control := stringTail(data, j, quote)
			if end == -1 || control {
				return -1
			}
			i = end - 1
		case '[', '{':
			if selected {
				stack = append(stack, closingDelimiter(data[i]))
			} else if data[i] == openSym {
				level++
			}
			// Enter the word scan only for likely numeric arrays.
			if data[i] == '[' && i+1 < ln && data[i+1]-'0' <= 9 {
				i = skipArrayRun(data, i+1) - 1
			}
		case ']', '}':
			if selected {
				if len(stack) == 0 || data[i] != stack[len(stack)-1] {
					return -1
				}
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					return i + 1
				}
			} else if data[i] == closeSym {
				level--
				if level == 0 {
					return i + 1
				}
			}
		}
		i++
	}

	return -1
}

// SYS-REQ-001, SYS-REQ-020, SYS-REQ-021, SYS-REQ-022, SYS-REQ-023, SYS-REQ-047, SYS-REQ-111
func searchKeys(data []byte, keys ...string) int {
	return searchKeysConfig(DefaultConfig, data, keys...)
}

// SYS-REQ-115
func searchKeysConfig(config Config, data []byte, keys ...string) int {
	offset, _, _ := searchKeyLocation(config, data, keys, false)
	return offset
}

// Edits require the same matching nested delimiters as selected reads.
// In-memory input needs no streaming buffer or per-byte reader calls.
// SYS-REQ-051, SYS-REQ-056, SYS-REQ-068, SYS-REQ-115
func mutationEnd(config Config, data []byte) int {
	return scanBlock(config, data, 0, 0, true)
}

type mutationBoundary byte

const (
	beforeValue mutationBoundary = iota
	afterValue
	beforeInsertion
	oneComposite
)

// mutationPrefix checks the grammar up to the next value, without inspecting
// unrelated bytes after that value. Complete mode checks one entire value.
// Keep traversal iterative so a deeply nested sibling cannot exhaust the Go
// call stack. The stack holds only the expected closing delimiters.
// SYS-REQ-009, SYS-REQ-035, SYS-REQ-048, SYS-REQ-051, SYS-REQ-068, SYS-REQ-115, SYS-REQ-118
func mutationPrefix(config Config, data []byte, boundary mutationBoundary) bool {
	_, ok := scanMutation(config, data, boundary, nil)
	return ok
}

// mutationString returns the closing quote's absolute index or -1.
// Only the unchecked suffix can contain escapes that need validation.
// SYS-REQ-009, SYS-REQ-035, SYS-REQ-115, SYS-REQ-118
func mutationString(config Config, data []byte, start int, c byte) int {
	start, ok := unescapedQuote(data, start, uint64(c)*swarLsb)
	if ok {
		return start
	}
	end, escaped, control := stringTail(data, start, c)
	if end < 0 || control {
		return -1
	}
	end--
	if escaped {
		var scratch [unescapeStackBufSize]byte
		if _, err := unescapeConfig(config, data[start:end], scratch[:]); err != nil {
			return -1
		}
	}
	return end
}

// scanMutation returns the checked length in oneComposite mode, stopping
// at the next non-space byte. Other modes only need the validity result.
// If a deletion supplies the remaining bytes, finish the structural check
// from the same delimiter stack. Only the prefix needs full grammar checks.
// SYS-REQ-009, SYS-REQ-035, SYS-REQ-048, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068, SYS-REQ-115, SYS-REQ-118
func scanMutation(config Config, data []byte, boundary mutationBoundary, remaining []byte) (int, bool) {
	const (
		value = iota
		firstValue
		firstKey
		key
		delimiter
	)
	state := value
	var local [32]byte
	stack := local[:0]
	i := 0
	for {
		i = skipJSONSpace(data, i)
		if i == len(data) {
			break
		}
		c := data[i]
		if state == delimiter {
			if len(stack) == 0 {
				return i, boundary == oneComposite
			}
			close := stack[len(stack)-1]
			if c == close {
				stack = stack[:len(stack)-1]
				i++
				continue
			}
			if c != ',' {
				return 0, false
			}
			// After a comma the next entry is mandatory, even in
			// a container whose first entry was optional.
			state = value
			if close == '}' {
				state = key
			}
			i = skipJSONSpace(data, i+1)
			if i == len(data) {
				break
			}
			c = data[i]
		} else if state == firstKey || state == firstValue {
			if c == stack[len(stack)-1] {
				state = delimiter
				stack = stack[:len(stack)-1]
				i++
				continue
			}
		}
		// Consume the key and colon together. A prefix may stop
		// after the colon, but never between the key and colon.
		if state == key || state == firstKey {
			if c != '"' && !(c == '\'' && config.AllowSingleQuotes) {
				return 0, false
			}
			end := mutationString(config, data, i+1, c)
			if end < 0 {
				return 0, false
			}
			i = skipJSONSpace(data, end+1)
			if i == len(data) || data[i] != ':' {
				return 0, false
			}
			state = value
			i = skipJSONSpace(data, i+1)
			if i == len(data) {
				break
			}
			c = data[i]
		}
		state = delimiter
		switch c {
		case '{':
			stack = append(stack, '}')
			state = firstKey
			i++
		case '[':
			stack = append(stack, ']')
			state = firstValue
			i++
			if len(data)-i >= 64 && data[i]-'0' <= 9 {
				var n int
				i, n = integerPrefix(data, i)
				if n != 0 {
					state = value
				}
			}
		case '"', '\'':
			if c == '\'' && !config.AllowSingleQuotes {
				return 0, false
			}
			end := mutationString(config, data, i+1, c)
			if end < 0 {
				return 0, false
			}
			i = end + 1
		default:
			n := primitiveEnd(data[i:])
			if n < 0 {
				return 0, false
			}
			i += n
		}
	}
	if boundary == beforeInsertion {
		// A nonempty parent needs exactly one pending close.
		return 0, len(stack) == 1 && state == delimiter
	}
	if boundary == afterValue || boundary == oneComposite {
		return i, len(stack) == 0 && state == delimiter
	}
	if state != value && state != firstValue {
		return 0, false
	}
	// Array roots have already been checked during indexing.
	if remaining != nil && len(stack) != 0 && stack[0] == '}' {
		return 0, scanBlockStart(config, remaining, 0, 0, stack) >= 0
	}
	return 0, true
}

// A keyScope bounds one indexed element or the original document.
// All positions refer to the original input. On a suffix miss, resume
// the enclosing scope after the array to try later duplicate members.
type keyScope struct {
	end, firstKey              int
	cursor, level, objectStart int
}

// searchKeyLocation returns the value offset and the opening brace of its
// immediate object parent. An indexed array element has no object parent
// (-1). Carry the chosen location back through indexed arrays so deletion
// never resolves a shorter path against an earlier duplicate member.
// A negative offset with a nil error means an absent path. If scanning
// stopped at an incomplete token or container, Set needs the error to
// avoid guessing where a new member belongs. Get still treats it as a miss.
//
// SYS-REQ-001, SYS-REQ-016, SYS-REQ-017, SYS-REQ-021, SYS-REQ-033, SYS-REQ-034, SYS-REQ-050, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068, SYS-REQ-115, SYS-REQ-020, SYS-REQ-022, SYS-REQ-023, SYS-REQ-024, SYS-REQ-047, SYS-REQ-089, SYS-REQ-111
func searchKeyLocation(config Config, data []byte, keys []string, forMutation bool) (int, int, error) {
	if len(keys) == 0 {
		return 0, -1, nil
	}

	// Keep shallow lookups allocation-free. Only indexed descent needs
	// saved state. Ordinary object traversal uses a depth counter.
	var local [4]keyScope
	stack := local[:1]
	stack[0] = keyScope{end: len(data), objectStart: -1}
	for {
		scope := &stack[len(stack)-1]
		var child keyScope
		offset, parent, err := scanKeyScope(config, data, keys[scope.firstKey:], forMutation, scope, &child)
		if child.cursor != 0 {
			stack = append(stack, child)
			continue
		}
		if offset >= 0 || len(stack) == 1 || (forMutation && err != nil) {
			return offset, parent, err
		}
		stack = stack[:len(stack)-1]
	}
}

// scanKeyScope stops at a complete match, a failed lookup, or an indexed
// child with selectors still to resolve. The last case fills child and
// records where to resume if the child misses. An element always starts
// after its opening bracket, so a zero child cursor means no descent.
// SYS-REQ-001, SYS-REQ-016, SYS-REQ-017, SYS-REQ-020, SYS-REQ-021, SYS-REQ-022, SYS-REQ-023, SYS-REQ-024, SYS-REQ-033, SYS-REQ-034, SYS-REQ-047, SYS-REQ-050, SYS-REQ-051, SYS-REQ-056, SYS-REQ-068, SYS-REQ-089, SYS-REQ-111, SYS-REQ-115
func scanKeyScope(config Config, input []byte, keys []string, forMutation bool, scope, child *keyScope) (int, int, error) {
	if scope.cursor < 0 {
		// A complete child of an unfinished array was readable, but did
		// not match. There is no closing bracket to resume past.
		return -1, -1, MalformedArrayError
	}
	data := input[:scope.end]
	i, ln, lk := scope.cursor, scope.end, len(keys)
	objectStart, level := scope.objectStart, scope.level
	// Descent requires both of these conditions, so they also hold
	// when scanning resumes at the next sibling.
	keyLevel, lastMatched := level, true

	for i < ln {
		// Fast-skip every byte that the switch below does not handle.
		// The table also skips digits, commas, '-' and '.', which the
		// old range check sent to the switch one byte at a time.
		for ; i < ln; i++ {
			if keyScanStop[data[i]] {
				break
			}
		}
		if i >= ln {
			break
		}
		switch data[i] {
		case '"', '\'':
			quote := data[i]
			if quote == '\'' && !config.AllowSingleQuotes {
				break
			}
			i++
			keyBegin := i

			// Resume at the first unchecked word for escapes, controls
			// and short tails. keyBegin still anchors the complete key.
			keyEnd, plain := unescapedQuote(data, i, uint64(quote)*swarLsb)
			keyEscaped := false
			if !plain {
				end, escaped, control := stringTail(data, keyEnd, quote)
				if end == -1 || control {
					return -1, -1, MalformedStringError
				}
				keyEscaped = escaped
				keyEnd = end - 1
			}
			i = keyEnd + 1

			// Scan the gap after the closing quote without reslicing.
			i = skipJSONSpace(data, i)
			if i == ln {
				if level == 0 {
					return -1, -1, nil
				}
				return -1, -1, MalformedJsonError
			}
			if data[i] == ':' {
				if level < 1 {
					return -1, -1, MalformedJsonError
				}

				key := data[keyBegin:keyEnd]

				if keyEscaped {
					var stackbuf [unescapeStackBufSize]byte
					decoded, err := unescapeConfig(config, key, stackbuf[:])
					if err != nil {
						return -1, -1, MalformedStringEscapeError
					}
					key = decoded
				}
				if level > lk {
					return -1, -1, MalformedJsonError
				}
				lastMatched = string(key) == keys[level-1]
				if lastMatched && keyLevel == level-1 {
					keyLevel++
					if keyLevel == lk {
						return i + 1, objectStart, nil
					}
				}
			} else {
				i--
			}
		case '{':

			// in case parent key is matched then only we will increase the level otherwise can directly
			// can move to the end of this block
			if !lastMatched {
				var end int
				if forMutation {
					end = mutationEnd(config, data[i:])
				} else {
					end = blockEndConfig(config, data[i:], '{', '}')
				}
				if end == -1 {
					return -1, -1, MalformedObjectError
				}
				i += end - 1
			} else {
				level++
				if level == lk {
					objectStart = i
				}
			}
		case '}':
			if forMutation && level == 0 {
				return -1, -1, MalformedObjectError
			}
			level--
			// Leaving an object ends any partial match inside it.
			// Keep only the enclosing path, so a duplicate
			// sibling can match a different container (e.g. an array after
			// an object with a literal "[0]" key).
			// At the root there is no sibling scope to restore. Preserve
			// the existing handling of trailing and malformed input.
			if keyLevel == level || (level > 0 && keyLevel > level) {
				keyLevel = level - 1
			}
		case ']':
			// Array walks consume their own closing bracket.
			if forMutation {
				return -1, -1, MalformedObjectError
			}
		case '[':
			// A scalar match can leave keyLevel at this depth while we scan
			// siblings. Only index a matched member's array (lastMatched is
			// initially true for a root array). An object may have a literal
			// key such as "[0]", so decide here, not at the preceding colon.
			arraySkip := -1
			if forMutation {
				// A read can use a complete element of an unfinished array.
				// Edits must match both kinds of delimiter, even if iteration
				// succeeded. A bracket in a damaged object cannot close this
				// array. With no reader, the scan stays inside the input.
				arraySkip = mutationEnd(config, data[i:])
				if arraySkip < 0 {
					return -1, -1, MalformedArrayError
				}
			}
			if level >= 0 && level < lk && lastMatched && keyLevel == level && isIndexComponent(keys[level]) {
				keyLen := len(keys[level])
				if aIdx, err := strconv.Atoi(keys[level][1 : keyLen-1]); err == nil {
					var curIdx int
					var valueFound []byte
					var valueOffset int
					curI := i
					arrayEnd, arrayErr := walkArray(config, data[i:], true, func(value []byte, dataType ValueType, offset int, err error) {
						// A failed scan reports the error position, not a token
						// start. Never reconstruct a quoted span from that offset.
						if curIdx == aIdx && err == nil {
							valueFound = value
							valueOffset = offset
							if dataType == String {
								valueOffset = valueOffset - 2
								valueFound = data[curI+valueOffset : curI+valueOffset+len(value)+2]
							}
						}
						curIdx += 1
					})

					if arrayErr == nil {
						arraySkip = arrayEnd + 1
					}
					if valueFound != nil {
						start := i + valueOffset
						if level+1 == lk {
							return start, -1, nil
						}
						if arraySkip < 0 {
							arraySkip = blockEndConfig(config, data[i:], '[', ']')
						}
						scope.cursor = -1
						if arraySkip >= 0 {
							scope.cursor = i + arraySkip
						}
						scope.level, scope.objectStart = level, objectStart
						*child = keyScope{
							end:      start + len(valueFound),
							firstKey: scope.firstKey + level + 1,
							cursor:   start, objectStart: -1,
						}
						return -1, -1, nil
					}
				}
			}

			// Either the path does not address this array, or it does and the
			// index (or the rest of the path under it) is not in it. Both cases
			// skip the array and carry on scanning: returning -1 here abandons
			// the whole document, so a later member of the same name that does
			// satisfy the path is never reached, even though ReaderParser.Get
			// and EachKey both resolve it. Keys are still never searched for
			// inside the array itself.
			if arraySkip == -1 {
				arraySkip = blockEndConfig(config, data[i:], '[', ']')
			}
			if arraySkip == -1 {
				return -1, -1, MalformedArrayError
			}
			i += arraySkip - 1
		case ':': // If encountered, JSON data is malformed
			return -1, -1, MalformedJsonError
		}

		i++
	}

	if level > 0 {
		return -1, -1, MalformedObjectError
	}
	return -1, -1, nil
}

// SYS-REQ-008
func sameTree(p1, p2 []string) bool {
	minLen := len(p1)
	if len(p2) < minLen {
		minLen = len(p2)
	}

	for pi_1, p_1 := range p1[:minLen] {
		if p2[pi_1] != p_1 {
			return false
		}
	}

	return true
}

const stackArraySize = 128

// SYS-REQ-008
func hasArrayPath(paths [][]string) bool {
	for _, path := range paths {
		for _, component := range path {
			if len(component) > 0 && component[0] == '[' {
				return true
			}
		}
	}
	return false
}

// Data types available in valid JSON data.
type ValueType int

const (
	NotExist = ValueType(iota)
	String
	Number
	Object
	Array
	Boolean
	Null
	Unknown
)

// SYS-REQ-001
func (vt ValueType) String() string {
	switch vt {
	case NotExist:
		return "non-existent"
	case String:
		return "string"
	case Number:
		return "number"
	case Object:
		return "object"
	case Array:
		return "array"
	case Boolean:
		return "boolean"
	case Null:
		return "null"
	default:
		return "unknown"
	}
}

var (
	trueLiteral  = []byte("true")
	falseLiteral = []byte("false")
	nullLiteral  = []byte("null")
)

// Only a complete [digits] component creates an array. Existing object
// members have already been resolved by lookup. Expansion of [*] belongs
// to SetWildcard, so Set treats a literal [*] like any other object key.
//
// SYS-REQ-009, SYS-REQ-022
//
//	reqproof:lemma no_signed func(s string) bool {
//	  if len(s) < 3 { return true }
//	  return !(s[1] == '+' || s[1] == '-') || !isIndexComponent(s)
//	}
func isIndexComponent(key string) bool {
	if len(key) < 3 || key[0] != '[' || key[len(key)-1] != ']' {
		return false
	}
	inner := key[1 : len(key)-1]
	for i := 0; i < len(inner); i++ {
		// reqproof:invariant 0 <= i
		// reqproof:invariant i <= len(inner)
		if inner[i] < '0' || inner[i] > '9' {
			return false
		}
	}
	return true
}

// SYS-REQ-009, SYS-REQ-110, SYS-REQ-111
func createInsertComponent(keys []string, setValue []byte, comma, object bool) []byte {
	buffer := make([]byte, calcAllocateSpace(keys, setValue, comma, object))
	copy(insertSlot(buffer, keys, len(setValue), comma, object), setValue)
	return buffer
}

// Write directly into the final document, including missing ancestors.
// SYS-REQ-009, SYS-REQ-110, SYS-REQ-111, SYS-REQ-113
func insertSlot(buffer []byte, keys []string, size int, comma, object bool) []byte {
	isIndex := isIndexComponent(keys[0])
	offset := 0
	if comma {
		offset += WriteToBuffer(buffer[offset:], ",")
	}
	if isIndex && !comma {
		offset += WriteToBuffer(buffer[offset:], "[")
	} else {
		if object {
			offset += WriteToBuffer(buffer[offset:], "{")
		}
		if !isIndex {
			offset += writeJSONKey(buffer[offset:], keys[0])
			offset += WriteToBuffer(buffer[offset:], ":")
		}
	}

	for i := 1; i < len(keys); i++ {
		if isIndexComponent(keys[i]) {
			offset += WriteToBuffer(buffer[offset:], "[")
		} else {
			offset += WriteToBuffer(buffer[offset:], "{")
			offset += writeJSONKey(buffer[offset:], keys[i])
			offset += WriteToBuffer(buffer[offset:], ":")
		}
	}
	slot := buffer[offset : offset+size]
	offset += size
	for i := len(keys) - 1; i > 0; i-- {
		if isIndexComponent(keys[i]) {
			offset += WriteToBuffer(buffer[offset:], "]")
		} else {
			offset += WriteToBuffer(buffer[offset:], "}")
		}
	}
	if isIndex && !comma {
		offset += WriteToBuffer(buffer[offset:], "]")
	}
	if object && !isIndex {
		offset += WriteToBuffer(buffer[offset:], "}")
	}
	return slot
}

// SYS-REQ-009, SYS-REQ-111
func calcAllocateSpace(keys []string, setValue []byte, comma, object bool) int {
	isIndex := isIndexComponent(keys[0])
	lk := 0
	if comma {
		// ,
		lk += 1
	}
	if isIndex && !comma {
		// []
		lk += 2
	} else {
		if object {
			// {
			lk += 1
		}
		if !isIndex {
			// "keys[0]":
			lk += jsonKeyLen(keys[0]) + 1
		}
	}

	lk += len(setValue)
	for i := 1; i < len(keys); i++ {
		if isIndexComponent(keys[i]) {
			// []
			lk += 2
		} else {
			// {"keys[i]":value}
			lk += jsonKeyLen(keys[i]) + 3
		}
	}

	if object && !isIndex {
		// }
		lk += 1
	}

	return lk
}

// WriteToBuffer copies as many bytes as fit and returns len(str), even for a short buffer.
// SYS-REQ-009
func WriteToBuffer(buffer []byte, str string) int {
	copy(buffer, str)
	return len(str)
}

/*

Del - Receives existing data structure, path to delete.

Returns:
`data` - return modified data

*/
// SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-035, SYS-REQ-048, SYS-REQ-049, SYS-REQ-050, SYS-REQ-056, SYS-REQ-101, SYS-REQ-102
func Delete(data []byte, keys ...string) []byte {
	result, _ := deleteFoundConfig(DefaultConfig, data, keys...)
	return result
}

// DeleteFound removes the value addressed by keys and reports whether the
// value was found and removed. When found is false, result is data unchanged.
// SYS-REQ-010
func DeleteFound(data []byte, keys ...string) (result []byte, found bool) {
	return deleteFoundConfig(DefaultConfig, data, keys...)
}

// SYS-REQ-115
func deleteFoundConfig(config Config, data []byte, keys ...string) (result []byte, found bool) {
	lk := len(keys)
	if lk == 0 {
		// Deleting the root produces an empty document whose backing array
		// must not alias the caller's input.
		return make([]byte, 0), true
	}

	keyStart, offset := plainMember(config, data, keys)
	if offset >= 0 && keyStart < 0 {
		return data, false
	}
	parentStart := 0
	if offset < 0 {
		offset, parentStart, _ = searchKeyLocation(config, data, keys, true)
	}
	if offset < 0 {
		return data, false
	}
	_, _, start, end, err := lookupValue(config, data[offset:], nil, true)
	if err != nil {
		return data, false
	}
	keyOffset, endOffset := offset+start, offset+end
	if keyStart >= 0 {
		keyOffset = keyStart
	} else if parentStart >= 0 {
		// A bracketed name is still an object key when the matching
		// container is an object.
		keySearchStart := parentStart
		if lk == 1 {
			// Keep the root scanner's handling of malformed prefixes.
			keySearchStart = 0
		}
		key, err := findKeyStartConfig(config, data[keySearchStart:offset], keys[lk-1])
		if err != nil {
			return data, false
		}
		keyOffset = keySearchStart + key
	}

	// Object members and array elements share the same delimiter rule.
	// Whitespace on its own does not close a truncated document.
	nextTokIdx := endOffset
	for nextTokIdx < len(data) && isJSONWhitespace(data[nextTokIdx]) {
		nextTokIdx++
	}
	if nextTokIdx == len(data) {
		return data, false
	}
	if data[nextTokIdx] == ',' {
		endOffset = nextTokIdx + 1
	} else {
		close := byte(']')
		if parentStart >= 0 {
			close = '}'
		}
		if data[nextTokIdx] != close {
			return data, false
		}
		tokStart := findTokenStart(data[:keyOffset], ',')
		// Keep padding before the close. The cleanup below removes
		// the preceding comma in that case.
		if endOffset == nextTokIdx && data[tokStart] == ',' {
			keyOffset = tokStart
		}
	}

	// We need to remove remaining trailing comma if we delete last element in the object.
	// Extract nextToken once to avoid the redundant double call in the original code.
	prevTok := lastToken(data[:keyOffset])
	if prevTok < 0 {
		return data, false
	}
	remainedValue := data[endOffset:]
	remainedTok := nextTokenConfig(config, remainedValue)
	if remainedTok < 0 {
		return data, false
	}
	// Even a complete member can be inside an unfinished root. Reuse the
	// checked prefix, including its open delimiters, instead of rescanning it.
	if keyStart >= 0 {
		// Each matched key was inside an object, never an array.
		var stack [32]byte
		open := stack[:0]
		for range keys {
			open = append(open, '}')
		}
		if scanBlockStart(config, data[offset:], 0, 0, open) < 0 {
			return data, false
		}
	} else if _, ok := scanMutation(config, data[:offset], beforeValue, data[offset:]); !ok {
		return data, false
	}

	var newOffset int
	// Cleanup must remove the trailing comma both for objects (close '}') and
	// arrays (close ']'). The original check only handled '}', so deleting
	// the last array element left a dangling ',]' / ', ]' sequence and
	// produced malformed JSON output (found by FuzzPathMutation,
	// e.g. Delete("[0,0 ]", "[1]") -> "[0, ]"). The array close is now
	// covered symmetrically with the object close.
	if (remainedValue[remainedTok] == '}' || remainedValue[remainedTok] == ']') && data[prevTok] == ',' {
		newOffset = prevTok
	} else {
		newOffset = prevTok + 1
	}

	// Allocate the exact result size so neither the copy operation nor later
	// appends to the returned slice can write into the input backing array.
	result = make([]byte, newOffset+len(data)-endOffset)
	copy(result, data[:newOffset])
	copy(result[newOffset:], data[endOffset:])

	return result, true
}

/*

Set - Receives existing data structure, path to set, and data to set at that key.

Returns:
`value` - modified byte array
`err` - On any parsing error

*/
// SYS-REQ-009, SYS-REQ-051, SYS-REQ-068, SYS-REQ-069, SYS-REQ-070, SYS-REQ-100, SYS-REQ-101, SYS-REQ-102, SYS-REQ-110
func Set(data []byte, setValue []byte, keys ...string) (value []byte, err error) {
	return setConfig(nil, DefaultConfig, data, setValue, keys, false)
}

// SYS-REQ-068, SYS-REQ-069, SYS-REQ-070, SYS-REQ-100, SYS-REQ-101, SYS-REQ-102, SYS-REQ-110, SYS-REQ-111, SYS-REQ-115
func setConfig(dst []byte, config Config, data, value []byte, keys []string, indexed bool) (out []byte, err error) {
	var slot []byte
	out, slot, err = setSlot(dst, config, data, keys, len(value), indexed)
	copy(slot, value) // An error leaves both slices nil.
	return
}

// Reserve the replacement inside the completed document. Set and SetString
// fill this span directly. A wildcard already resolved the leading index.
// SYS-REQ-009, SYS-REQ-068, SYS-REQ-110, SYS-REQ-111, SYS-REQ-113, SYS-REQ-115
func setSlot(dst []byte, config Config, data []byte, keys []string, size int, indexed bool) ([]byte, []byte, error) {
	if len(keys) == 0 {
		return nil, nil, KeyPathNotFoundError
	}
	_, _, start, end, err := lookupValue(config, data, keys, true)
	if err == KeyPathNotFoundError {
		return missingSlot(dst, config, data, keys, size, indexed, end)
	}
	if err != nil {
		return nil, nil, err
	}
	out, slot := spliceSlot(dst, data, start, end, size)
	return out, slot, nil
}

// Append can reuse its failed lookup, including a fully checked root.
// An indexed element is a nested parent even if it is a scalar.
// SYS-REQ-009, SYS-REQ-068, SYS-REQ-110, SYS-REQ-111, SYS-REQ-113, SYS-REQ-115, SYS-REQ-118
func missingSlot(dst []byte, config Config, data []byte, keys []string, size int, indexed bool, endOffset int) ([]byte, []byte, error) {
	var startOffset int
	var err error
	// Find the longest existing parent. An absent prefix can be
	// created, but a broken one must never become an insertion point.
	depth := len(keys) - 1
	checkedRoot := endOffset > 0
	if checkedRoot {
		// The first key is absent and the entire root has been checked.
		depth = 0
	} else {
		for {
			if depth == 0 {
				if indexed {
					startOffset, endOffset, err = 0, len(data), nil
					break
				}
				first := nextTokenConfig(config, data)
				if first < 0 || (data[first] != '{' && data[first] != '[') {
					return nil, nil, KeyPathNotFoundError
				}
				if data[first] == '[' && keys[0] == "" {
					return nil, nil, KeyPathNotFoundError
				}
			}
			_, _, startOffset, endOffset, err = lookupValue(config, data, keys[:depth], true)
			if err != KeyPathNotFoundError {
				break
			}
			// An empty path reads the root and cannot report a missing key.
			depth--
		}
		if err != nil {
			return nil, nil, err
		}
	}
	pathIsIndex := isIndexComponent(keys[depth])

	// Replace a scalar or incompatible container in full. Otherwise
	// insert just before the close, preserving the surrounding siblings.
	depthOffset := endOffset
	comma := false
	object := !pathIsIndex
	open := byte('{')
	if pathIsIndex {
		open = '['
	}
	if data[startOffset] == open {
		interior := data[startOffset+1 : endOffset-1]
		last := lastToken(interior)
		insert := endOffset - 1
		if last >= 0 && interior[last] == ',' {
			// An existing final comma supplies the separator. Replace
			// it with the normal insertion prefix, including for Set
			// calls that create a missing path on behalf of Append.
			insert = startOffset + 1 + last
			last = lastToken(interior[:last])
		}
		if last >= 0 {
			if !checkedRoot && !mutationPrefix(config, data[startOffset:insert], beforeInsertion) {
				return nil, nil, MalformedJsonError
			}
			comma, object = true, false
			startOffset, depthOffset = insert, endOffset-1
		} else if depth == 0 && object && !indexed {
			// Preserve the original padding inside an empty root object.
			object = false
			startOffset, depthOffset = insert, endOffset-1
		}
	}
	rest := keys[depth:]
	total := calcAllocateSpace(rest, nil, comma, object) + size
	out, component := spliceSlot(dst, data, startOffset, depthOffset, total)
	return out, insertSlot(component, rest, size, comma, object), nil
}

// Build a new document in one allocation or append a wildcard element
// to its caller's output. Never write into the input's spare capacity.
// SYS-REQ-009, SYS-REQ-113, SYS-REQ-115, SYS-REQ-118
func spliceSlot(dst, data []byte, start, end, size int) ([]byte, []byte) {
	n := len(dst)
	extra := start + size + len(data) - end
	if dst == nil {
		dst = make([]byte, extra)
	} else if cap(dst)-n >= extra {
		dst = dst[:n+extra]
	} else {
		dst = append(dst, make([]byte, extra)...)
	}
	copy(dst[n:], data[:start])
	copy(dst[n+start+size:], data[end:])
	return dst, dst[n+start : n+start+size : n+start+size]
}

// SYS-REQ-001, SYS-REQ-027, SYS-REQ-115
func getTypeConfig(config Config, data []byte, offset int) ([]byte, ValueType, int, error) {
	var dataType ValueType
	endOffset := offset

	// if string value
	if data[offset] == '"' || (config.AllowSingleQuotes && data[offset] == '\'') {
		dataType = String
		idx, _, control := stringEndControl(config, data[offset+1:], data[offset])
		if idx == -1 {
			return nil, dataType, offset, MalformedStringError
		}
		endOffset += idx + 1
		if control {
			return nil, dataType, offset, UnescapedControlCharacterError
		}
	} else if data[offset] == '[' { // if array value
		dataType = Array
		endOffset = scanBlock(config, data[offset:], '[', ']', true)

		if endOffset == -1 {
			return nil, dataType, offset, MalformedArrayError
		}

		endOffset += offset
	} else if data[offset] == '{' { // if object value
		dataType = Object
		endOffset = scanBlock(config, data[offset:], '{', '}', true)

		if endOffset == -1 {
			return nil, dataType, offset, MalformedObjectError
		}

		endOffset += offset
	} else {
		// Number, Boolean or None
		// tokenEnd returns len(data) when no delimiter is found, never -1,
		// so the old end == -1 guard was dead code and has been removed.
		end := tokenEnd(data[endOffset:])

		value := data[offset : endOffset+end]

		switch data[offset] {
		case 't', 'f': // true or false
			if bytes.Equal(value, trueLiteral) || bytes.Equal(value, falseLiteral) {
				dataType = Boolean
			} else {
				return nil, Unknown, offset, UnknownValueTypeError
			}
		case 'u', 'n': // undefined or null
			if bytes.Equal(value, nullLiteral) {
				dataType = Null
			} else {
				return nil, Unknown, offset, UnknownValueTypeError
			}
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '-':
			dataType = Number
		default:
			return nil, Unknown, offset, UnknownValueTypeError
		}

		endOffset += end
	}
	return data[offset:endOffset], dataType, endOffset, nil
}

/*
Get - Receives data structure, and key path to extract value from.

Returns:
`value` - Pointer to original data structure containing key value, or just empty slice if nothing found or error
`dataType` -    Can be: `NotExist`, `String`, `Number`, `Object`, `Array`, `Boolean` or `Null`
`offset` - Offset from provided data structure where key value ends. Used mostly internally, for example for `ArrayEach` helper.
`err` - If key not found or any other parsing issue it should return error. If key not found it also sets `dataType` to `NotExist`

Accept multiple keys to specify path to JSON value (in case of quering nested structures).
If no keys provided it will try to extract closest JSON value (simple ones or object/array), useful for reading streams or arrays, see `ArrayEach` implementation.
*/
// SYS-REQ-001, SYS-REQ-016, SYS-REQ-017, SYS-REQ-018, SYS-REQ-019, SYS-REQ-025, SYS-REQ-026, SYS-REQ-041, SYS-REQ-042, SYS-REQ-043, SYS-REQ-086, SYS-REQ-087, SYS-REQ-088, SYS-REQ-089
func Get(data []byte, keys ...string) (value []byte, dataType ValueType, offset int, err error) {
	a, b, _, d, e := internalGet(data, keys...)
	return a, b, d, e
}

// SYS-REQ-001
func internalGet(data []byte, keys ...string) (value []byte, dataType ValueType, offset, endOffset int, err error) {
	return internalGetConfig(DefaultConfig, data, keys...)
}

// SYS-REQ-115
func internalGetConfig(config Config, data []byte, keys ...string) (value []byte, dataType ValueType, offset, endOffset int, err error) {
	return lookupValue(config, data, keys, false)
}

// plainMember follows a nonempty path through double-quoted object keys,
// validating skipped siblings on the way. A match returns the opening
// quote and the byte after the colon. A checked, nonempty root with no
// matching first key returns (-1, end). Otherwise return (-1, -1) so
// the general scanner handles escapes, indexes, duplicates and errors.
// SYS-REQ-009, SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-035, SYS-REQ-051, SYS-REQ-068, SYS-REQ-115, SYS-REQ-118
func plainMember(config Config, data []byte, keys []string) (int, int) {
	if len(data) == 0 || data[0] != '{' {
		return -1, -1
	}
	depth := 0
	for i := 1; ; i++ {
		i = skipJSONSpace(data, i)
		if i == len(data) || data[i] != '"' {
			return -1, -1
		}
		start := i
		n, escaped := stringEndConfig(config, data[i+1:], '"')
		if n < 0 || escaped {
			return -1, -1
		}
		name := data[i+1 : i+n]
		i = skipJSONSpace(data, i+n+1)
		if i == len(data) || data[i] != ':' {
			return -1, -1
		}
		if string(name) == keys[depth] {
			depth++
			if depth == len(keys) {
				return start, i + 1
			}
			i = skipJSONSpace(data, i+1)
			if i == len(data) || data[i] != '{' {
				return -1, -1
			}
			continue
		}
		i = skipJSONSpace(data, i+1)
		if i == len(data) {
			return -1, -1
		}
		switch data[i] {
		case '"':
			n, escaped = stringEndConfig(config, data[i+1:], '"')
			if n < 0 || escaped {
				return -1, -1
			}
			i += n + 1
		case '{', '[':
			size, ok := scanMutation(config, data[i:], oneComposite, nil)
			if !ok {
				return -1, -1
			}
			i += size
		default:
			n = primitiveEnd(data[i:])
			if n < 0 {
				return -1, -1
			}
			i += n
		}
		i = skipJSONSpace(data, i)
		if i == len(data) {
			return -1, -1
		}
		if data[i] == '}' && depth == 0 && skipJSONSpace(data, i+1) == len(data) {
			return -1, i + 1
		}
		if data[i] != ',' {
			return -1, -1
		}
	}
}

// SYS-REQ-001, SYS-REQ-016, SYS-REQ-017, SYS-REQ-051, SYS-REQ-068, SYS-REQ-086, SYS-REQ-087, SYS-REQ-088, SYS-REQ-115
func lookupValue(config Config, data []byte, keys []string, forMutation bool) (value []byte, dataType ValueType, offset, endOffset int, err error) {
	prefixChecked := false
	if forMutation && len(keys) != 0 {
		start, after := plainMember(config, data, keys)
		if after >= 0 {
			if start < 0 {
				// An edit may use this complete root as its insertion parent.
				return nil, NotExist, 0, after, KeyPathNotFoundError
			}
			offset, prefixChecked = after, true
		}
	}
	if len(keys) > 0 && !prefixChecked {
		offset, _, err = searchKeyLocation(config, data, keys, forMutation)
		if forMutation && err != nil {
			return nil, NotExist, -1, -1, err
		}
		if offset == -1 {
			return nil, NotExist, -1, -1, KeyPathNotFoundError
		}
	}

	// Go to closest value
	nO := nextTokenConfig(config, data[offset:])
	if nO == -1 {
		return nil, NotExist, offset, -1, MalformedJsonError
	}

	offset += nO
	if forMutation && !prefixChecked && !mutationPrefix(config, data[:offset], beforeValue) {
		return nil, NotExist, offset, -1, MalformedJsonError
	}
	value, dataType, endOffset, err = getTypeConfig(config, data, offset)
	if err != nil {
		return value, dataType, offset, endOffset, err
	}

	// Strip quotes from string values
	if dataType == String {
		value = value[1 : len(value)-1]
	}

	return value[:len(value):len(value)], dataType, offset, endOffset, nil
}

// integerRun consumes only complete, comma-terminated unsigned integers.
// The first byte and every byte after a comma start a number. Reject
// adjacent commas and a zero followed by another digit at those positions.
// The last partial token is always rechecked, including a zero in lane 63.
// SYS-REQ-006, SYS-REQ-055, SYS-REQ-112, SYS-REQ-116
func integerRun(data []byte) (uint64, int) {
	_ = data[63] // The native classifier reads exactly 64 bytes.
	commas, digits, zeroes := integerBlock(data)
	starts := (commas << 1) | 1
	if commas|digits != ^uint64(0) || starts&(commas|(zeroes&(digits>>1))) != 0 {
		return 0, 0
	}
	return commas, bits.Len64(commas)
}

// Count the compact prefix of an array without constructing its values.
// On return the next element is still required, even after a final comma.
// SYS-REQ-009, SYS-REQ-055, SYS-REQ-112, SYS-REQ-118
func integerPrefix(data []byte, i int) (int, int) {
	count := 0
	for len(data)-i >= 64 && data[i]-'0' <= 9 {
		commas, n := integerRun(data[i:])
		if n == 0 {
			break
		}
		count += bits.OnesCount64(commas)
		i += n
	}
	return i, count
}

// arrayElement advances past whitespace after a comma. Numeric syntax and
// its boundary must be checked before delivery. Other parse errors are
// reported through the callback just as they are by Get.
// SYS-REQ-006, SYS-REQ-029, SYS-REQ-055, SYS-REQ-115
func arrayElement(config Config, data []byte) ([]byte, ValueType, int, error) {
	i := skipJSONSpace(data, 0)
	if i == len(data) {
		return nil, NotExist, -1, MalformedJsonError
	}
	if c := data[i]; c == '-' || c-'0' <= 9 {
		n := numberToken(data[i:])
		if n < 0 {
			return nil, Number, 0, MalformedArrayError
		}
		return data[i : i+n : i+n], Number, i + n, nil
	}
	v, t, n, err := getTypeConfig(config, data, i)
	if t == String && err == nil {
		v = v[1 : len(v)-1]
	}
	return v[:len(v):len(v)], t, n, err
}

// SYS-REQ-006, SYS-REQ-028, SYS-REQ-029, SYS-REQ-052, SYS-REQ-053, SYS-REQ-055, SYS-REQ-083, SYS-REQ-097, SYS-REQ-098, SYS-REQ-099
// ArrayEach calls cb for each element of the array at keys. On success it
// returns the byte index of the closing bracket in data.
//
// Callback offsets are zero-based byte positions in data, even for nested
// arrays. On success, offset marks the start of the element except for
// strings. For compatibility, a string's offset is the opening quote's
// index plus two. The raw contents start at offset-1 and retain escapes.
// For an empty string, offset is just past the closing quote.
// For example, in [12, "x"] the callback offsets are 1 and 7.
//
// After checking that err is nil, recover the callback value from data.
//
//	start := offset
//	if dataType == String {
//		start--
//	}
//	end := start + len(value)
//	raw := data[start:end:end]
//
// If cb receives a parse error, offset marks the malformed token's start.
// Do not adjust it for strings.
func ArrayEach(data []byte, cb func(value []byte, dataType ValueType, offset int, err error), keys ...string) (offset int, err error) {
	return arrayEachConfig(DefaultConfig, data, cb, keys...)
}

// SYS-REQ-083, SYS-REQ-097, SYS-REQ-098, SYS-REQ-115, SYS-REQ-055, SYS-REQ-006, SYS-REQ-052, SYS-REQ-053
func arrayEachConfig(config Config, data []byte, cb func(value []byte, dataType ValueType, offset int, err error), keys ...string) (offset int, err error) {
	return walkArray(config, data, false, cb, keys...)
}

// SYS-REQ-006, SYS-REQ-026, SYS-REQ-052, SYS-REQ-053, SYS-REQ-055, SYS-REQ-083, SYS-REQ-097, SYS-REQ-098, SYS-REQ-115
func walkArray(config Config, data []byte, locating bool, cb func(value []byte, dataType ValueType, offset int, err error), keys ...string) (offset int, err error) {
	if len(data) == 0 {
		return -1, MalformedObjectError
	}

	nT := nextTokenConfig(config, data)
	if nT == -1 {
		return -1, MalformedJsonError
	}

	// Guard: when ArrayEach is called without a key path, the addressed
	// root value must be an array. Without this guard, the main loop below
	// happily parses the first token of a non-array value (e.g. the opening
	// key of an object, or a bare number) as if it were an array element,
	// invoking the callback once with bogus data before eventually returning
	// MalformedArrayError. A caller performing side effects in the callback
	// would observe a spurious invocation on input that is not an array at
	// all. (SYS-REQ-029 partition: non-array root, no key path.)
	// When a key path IS provided, the keys block below already enforces the
	// same contract via its own `data[offset] != '['` check after resolving
	// the path, so the guard is only needed for the no-keys case.
	if len(keys) == 0 && data[nT] != '[' {
		return -1, MalformedArrayError
	}

	offset = nT + 1

	if len(keys) > 0 {
		if offset = searchKeysConfig(config, data, keys...); offset == -1 {
			return offset, KeyPathNotFoundError
		}

		// Go to closest value
		nO := nextTokenConfig(config, data[offset:])
		if nO == -1 {
			return offset, MalformedJsonError
		}

		offset += nO

		if data[offset] != '[' {
			return offset, MalformedArrayError
		}

		offset++
	}

	nO := nextTokenConfig(config, data[offset:])
	if nO == -1 {
		return offset, MalformedJsonError
	}

	offset += nO

	if data[offset] == ']' {
		return offset, nil
	}

	for len(data)-offset >= 64 && data[offset]-'0' <= 9 {
		commas, n := integerRun(data[offset:])
		if n == 0 {
			break
		}
		base := offset
		for ; commas != 0; commas &= commas - 1 {
			end := base + bits.TrailingZeros64(commas)
			cb(data[offset:end:end], Number, offset, nil)
			offset = end + 1
		}
	}
	for {
		v, t, o, e := arrayElement(config, data[offset:])
		// Path lookup only needs spans here. A malformed child may still
		// contain a complete target or precede a later requested index.
		// The final lookup checks the selected value before returning it.
		if locating && e != nil && (t == Array || t == Object) {
			start := offset + o
			open := data[start]
			if size := blockEndConfig(config, data[start:], open, closingDelimiter(open)); size >= 0 {
				end := start + size
				v, o, e = data[start:end:end], end-offset, nil
			}
		}

		// A missing or malformed numeric token has no callback.
		if e != nil && (t == Number || t == NotExist || data[offset+o] == ']' || data[offset+o] == ',') {
			return offset, e
		}

		// Pass the error to the callback — the callback signature declares
		// an err parameter, so callers who check it should see real errors.
		cb(v, t, offset+o-len(v), e)

		if e != nil {
			return offset, e
		}

		offset += o
		if offset < len(data) && data[offset] == ',' {
			offset++
			continue
		}

		skipToToken := nextTokenConfig(config, data[offset:])
		if skipToToken == -1 {
			return offset, MalformedArrayError
		}
		offset += skipToToken

		if data[offset] == ']' {
			break
		}

		if data[offset] != ',' {
			return offset, MalformedArrayError
		}

		offset++
	}

	return offset, nil
}

// ArrayEachErr is used when iterating arrays and allows the callback to stop
// iteration by returning an error. io.EOF stops iteration without returning an
// error. The returned count includes the element whose callback stopped the
// iteration. Callback offsets follow [ArrayEach], including the adjustment
// for successful string values.
// SYS-REQ-006
func ArrayEachErr(data []byte, cb func(value []byte, dataType ValueType, offset int, err error) error, keys ...string) (count int, err error) {
	_, count, err = arrayEachErr(data, cb, keys...)
	return count, err
}

// arrayEachErr also returns ArrayEach's closing-bracket offset for use by
// EachKeyErr while traversing array-index paths.
// SYS-REQ-006, SYS-REQ-055, SYS-REQ-052, SYS-REQ-053
func arrayEachErr(data []byte, cb func(value []byte, dataType ValueType, offset int, err error) error, keys ...string) (offset, count int, err error) {
	if len(data) == 0 {
		return -1, 0, MalformedObjectError
	}

	nT := nextToken(data)
	if nT == -1 {
		return -1, 0, MalformedJsonError
	}

	if len(keys) == 0 && data[nT] != '[' {
		return -1, 0, MalformedArrayError
	}

	offset = nT + 1

	if len(keys) > 0 {
		if offset = searchKeys(data, keys...); offset == -1 {
			return offset, 0, KeyPathNotFoundError
		}

		nO := nextToken(data[offset:])
		if nO == -1 {
			return offset, 0, MalformedJsonError
		}

		offset += nO

		if data[offset] != '[' {
			return offset, 0, MalformedArrayError
		}

		offset++
	}

	nO := nextToken(data[offset:])
	if nO == -1 {
		return offset, 0, MalformedJsonError
	}

	offset += nO

	if data[offset] == ']' {
		return offset, 0, nil
	}

	for len(data)-offset >= 64 && data[offset]-'0' <= 9 {
		commas, n := integerRun(data[offset:])
		if n == 0 {
			break
		}
		base := offset
		for ; commas != 0; commas &= commas - 1 {
			end := base + bits.TrailingZeros64(commas)
			count++
			if err := cb(data[offset:end:end], Number, offset, nil); err != nil {
				if errors.Is(err, io.EOF) {
					return offset, count, nil
				}
				return offset, count, err
			}
			offset = end + 1
		}
	}
	for {
		v, t, o, parseErr := arrayElement(DefaultConfig, data[offset:])
		if parseErr != nil && (t == Number || t == NotExist || data[offset+o] == ']' || data[offset+o] == ',') {
			return offset, count, parseErr
		}

		count++
		if callbackErr := cb(v, t, offset+o-len(v), parseErr); callbackErr != nil {
			if errors.Is(callbackErr, io.EOF) {
				return offset, count, nil
			}
			return offset, count, callbackErr
		}

		if parseErr != nil {
			return offset, count, parseErr
		}

		offset += o
		if offset < len(data) && data[offset] == ',' {
			offset++
			continue
		}

		skipToToken := nextToken(data[offset:])
		if skipToToken == -1 {
			return offset, count, MalformedArrayError
		}
		offset += skipToToken

		if data[offset] == ']' {
			break
		}

		if data[offset] != ',' {
			return offset, count, MalformedArrayError
		}

		offset++
	}

	return offset, count, nil
}

// SYS-REQ-007, SYS-REQ-030, SYS-REQ-031, SYS-REQ-032, SYS-REQ-054, SYS-REQ-084, SYS-REQ-097, SYS-REQ-098, SYS-REQ-099
// ObjectEach invokes the callback for each member in document order.
// Each slice is read-only and capped at its length so appending allocates
// a separate backing array. Copy the slices before retaining them.
func ObjectEach(data []byte, callback func(key []byte, value []byte, dataType ValueType, offset int) error, keys ...string) (err error) {
	return objectEachConfig(DefaultConfig, data, callback, keys...)
}

var jsonSpace = [256]bool{' ': true, '\n': true, '\r': true, '\t': true}

// skipJSONSpace returns an absolute offset, or len(data) at end of input.
// SYS-REQ-007, SYS-REQ-008, SYS-REQ-115
func skipJSONSpace(data []byte, offset int) int {
	for offset < len(data) && jsonSpace[data[offset]] {
		offset++
		// Skip runs of indentation after a newline or initial space.
		for offset <= len(data)-4 && binary.LittleEndian.Uint32(data[offset:]) == 0x20202020 {
			offset += 4
		}
	}
	return offset
}

// SYS-REQ-084, SYS-REQ-097, SYS-REQ-098, SYS-REQ-115, SYS-REQ-007, SYS-REQ-031
func objectEachConfig(config Config, data []byte, callback func(key []byte, value []byte, dataType ValueType, offset int) error, keys ...string) (err error) {
	offset := 0

	// Descend to the desired key, if requested
	if len(keys) > 0 {
		if off := searchKeysConfig(config, data, keys...); off == -1 {
			return KeyPathNotFoundError
		} else {
			offset = off
		}
	}

	offset = skipJSONSpace(data, offset)
	if offset == len(data) || data[offset] != '{' {
		return MalformedObjectError
	}
	offset = skipJSONSpace(data, offset+1)
	if offset == len(data) {
		return MalformedJsonError
	}
	if data[offset] == '}' {
		return nil
	}

	// After a comma, require another key even if the next token is '}'.
	for {
		var key []byte

		// A closing brace here would follow a trailing comma.
		switch data[offset] {
		case '"':
			offset++ // accept as string and skip opening quote
		case '\'':
			if !config.AllowSingleQuotes {
				return MalformedObjectError
			}
			offset++ // accept as string and skip opening quote
		default:
			return MalformedObjectError
		}

		// Find the end of the key string
		var keyEscaped bool
		quote := data[offset-1]
		if off, esc, control := stringEndControl(config, data[offset:], quote); off == -1 {
			return MalformedJsonError
		} else if control {
			return UnescapedControlCharacterError
		} else {
			key, keyEscaped = data[offset:offset+off-1], esc
			offset += off
		}

		// Unescape the string if needed
		if keyEscaped {
			var stackbuf [unescapeStackBufSize]byte // stack-allocated array for allocation-free unescaping of small strings
			if keyUnescaped, err := unescapeConfig(config, key, stackbuf[:]); err != nil {
				return MalformedStringEscapeError
			} else {
				key = keyUnescaped
			}
		}

		// Cap the key at its own length before handing it to the callback.
		// Uncapped, it runs on into the rest of data (or into the unescape
		// scratch buffer), so an append inside the callback overwrites the
		// caller's document. Cap the value at the callback below as well.
		key = key[:len(key):len(key)]

		offset = skipJSONSpace(data, offset)
		if offset == len(data) || data[offset] != ':' {
			return MalformedJsonError
		}
		offset = skipJSONSpace(data, offset+1)
		if offset == len(data) {
			return MalformedJsonError
		}

		// The member is already located. Read it at its absolute offset
		// without asking Get to look up an empty path for each callback.
		var value []byte
		var valueType ValueType
		c := data[offset]
		if c == '-' || c-'0' <= 9 {
			// Locate and validate a numeric token in one pass.
			n := numberToken(data[offset:])
			if n < 0 {
				return MalformedObjectError
			}
			end := offset + n
			value = data[offset:end]
			valueType = Number
			offset = end
		} else {
			value, valueType, offset, err = getTypeConfig(config, data, offset)
			if err != nil {
				return err
			}
			if valueType == String {
				value = value[1 : len(value)-1]
			}
		}
		if err := callback(key, value[:len(value):len(value)], valueType, offset); err != nil {
			return err
		}
		offset = skipJSONSpace(data, offset)
		if offset == len(data) {
			return MalformedObjectError
		}
		switch data[offset] {
		case '}':
			return nil
		case ',':
			offset = skipJSONSpace(data, offset+1)
			if offset == len(data) {
				return MalformedObjectError
			}
		default:
			return MalformedObjectError
		}
	}
}

// SYS-REQ-011, SYS-REQ-080, SYS-REQ-081, SYS-REQ-082, SYS-REQ-103, SYS-REQ-104, SYS-REQ-105
// GetUnsafeString returns raw bytes as a string without decoding escapes.
// The string shares input storage except on App Engine and TinyGo builds.
func GetUnsafeString(data []byte, keys ...string) (val string, err error) {
	v, _, _, e := Get(data, keys...)

	if e != nil {
		return "", e
	}

	return bytesToString(&v), nil
}

// SYS-REQ-002, SYS-REQ-071, SYS-REQ-072, SYS-REQ-073, SYS-REQ-074, SYS-REQ-090, SYS-REQ-091, SYS-REQ-092, SYS-REQ-093
// GetString returns the value retrieved by `Get`, cast to a string if possible, trying to properly handle escape and utf8 symbols
// If key data type do not match, it will return an error.
func GetString(data []byte, keys ...string) (val string, err error) {
	v, t, _, e := Get(data, keys...)

	if e != nil {
		return "", e
	}

	if t != String {
		if t == Null {
			return "", NullValueError
		}
		return "", fmt.Errorf("Value is not a string: %s", string(v))
	}

	// If no escapes return raw content
	if bytes.IndexByte(v, '\\') == -1 {
		return string(v), nil
	}

	return decodeString(v)
}

// GetFloat returns the number at keys as a float64.
// Overflow returns zero and MalformedValueError. Use GetFloatWithRangeError
// to distinguish overflow from malformed input.
// SYS-REQ-004, SYS-REQ-094, SYS-REQ-095, SYS-REQ-117
func GetFloat(data []byte, keys ...string) (val float64, err error) {
	v, err := getFloatToken(data, keys...)
	if err != nil {
		return 0, err
	}
	return ParseFloat(v)
}

// GetFloatWithRangeError behaves like GetFloat except that overflow returns
// signed infinity and OverflowFloatError.
// SYS-REQ-004, SYS-REQ-117
func GetFloatWithRangeError(data []byte, keys ...string) (float64, error) {
	v, err := getFloatToken(data, keys...)
	if err != nil {
		return 0, err
	}
	return ParseFloatWithRangeError(v)
}

// SYS-REQ-004, SYS-REQ-117
func getFloatToken(data []byte, keys ...string) ([]byte, error) {
	v, t, _, err := Get(data, keys...)
	if err != nil {
		return nil, err
	}
	switch t {
	case Number:
		return v, nil
	case Null:
		return nil, NullValueError
	default:
		return nil, fmt.Errorf("Value is not a number: %s", string(v))
	}
}

// GetInt returns the value retrieved by `Get`, cast to a int64 if possible.
// If key data type do not match, it will return an error.
// SYS-REQ-003, SYS-REQ-075, SYS-REQ-076, SYS-REQ-077, SYS-REQ-078, SYS-REQ-094, SYS-REQ-095, SYS-REQ-096
func GetInt(data []byte, keys ...string) (val int64, err error) {
	v, t, _, e := Get(data, keys...)

	if e != nil {
		return 0, e
	}

	if t != Number {
		if t == Null {
			return 0, NullValueError
		}
		return 0, fmt.Errorf("Value is not a number: %s", string(v))
	}

	return ParseInt(v)
}

// GetBoolean returns the value retrieved by `Get`, cast to a bool if possible.
// If key data type do not match, it will return error.
// SYS-REQ-005, SYS-REQ-079, SYS-REQ-094, SYS-REQ-095
func GetBoolean(data []byte, keys ...string) (val bool, err error) {
	v, t, _, e := Get(data, keys...)

	if e != nil {
		return false, e
	}

	if t != Boolean {
		if t == Null {
			return false, NullValueError
		}
		return false, fmt.Errorf("Value is not a boolean: %s", string(v))
	}

	return ParseBoolean(v)
}

// ParseBoolean parses a Boolean ValueType into a Go bool (not particularly useful, but here for completeness)
// SYS-REQ-012, SYS-REQ-036, SYS-REQ-057, SYS-REQ-066, SYS-REQ-106, SYS-REQ-107
func ParseBoolean(b []byte) (bool, error) {
	switch {
	case bytes.Equal(b, trueLiteral):
		return true, nil
	case bytes.Equal(b, falseLiteral):
		return false, nil
	default:
		return false, MalformedValueError
	}
}

// ParseString parses a String ValueType into a Go string (the main parsing work is unescaping the JSON string)
// SYS-REQ-014, SYS-REQ-038, SYS-REQ-060, SYS-REQ-063, SYS-REQ-067, SYS-REQ-106, SYS-REQ-107
func ParseString(b []byte) (string, error) {
	// Direct callers can provide raw string bodies without a prior Get.
	// Check the encoded bytes, since escapes may decode to valid controls.
	// As in stringEndControl, test eight lanes at once. Here every byte
	// belongs to the body, so there is no closing quote to mask off.
	var escaped uint64
	rest := b
	for len(rest) >= 8 {
		w := binary.LittleEndian.Uint64(rest)
		if (w-broadcast20) & ^w & swarMsb != 0 {
			return "", MalformedValueError
		}
		x := w ^ broadcastBackslash
		escaped |= (x - swarLsb) & ^x & swarMsb
		rest = rest[8:]
	}
	for _, c := range rest {
		if c < 0x20 {
			return "", MalformedValueError
		}
		if c == '\\' {
			escaped = 1
		}
	}
	if escaped == 0 {
		return string(b), nil
	}
	return decodeString(b)
}

// SYS-REQ-014, SYS-REQ-038
func decodeString(b []byte) (string, error) {
	var stackbuf [unescapeStackBufSize]byte // stack-allocated array for allocation-free unescaping of small strings
	if bU, err := Unescape(b, stackbuf[:]); err != nil {
		return "", MalformedValueError
	} else {
		return string(bU), nil
	}
}

// ParseFloat converts a Number token to a float64.
// Malformed tokens and overflow both return zero and MalformedValueError.
// Use ParseFloatWithRangeError to distinguish overflow from malformed input.
// SYS-REQ-013, SYS-REQ-037, SYS-REQ-065, SYS-REQ-106, SYS-REQ-107, SYS-REQ-117
func ParseFloat(b []byte) (float64, error) {
	v, err := parseFloat(&b)
	if err != nil {
		return 0, MalformedValueError
	}
	return v, nil
}

// ParseFloatWithRangeError behaves like ParseFloat except that overflow
// returns signed infinity and OverflowFloatError.
// SYS-REQ-013, SYS-REQ-037, SYS-REQ-065, SYS-REQ-117
func ParseFloatWithRangeError(b []byte) (float64, error) {
	v, err := parseFloat(&b)
	if err == nil {
		return v, nil
	}
	// Both parseFloat implementations delegate to strconv.ParseFloat.
	if err.(*strconv.NumError).Err == strconv.ErrRange {
		return v, OverflowFloatError
	}
	return 0, MalformedValueError
}

// ParseInt parses a Number ValueType into a Go int64
// SYS-REQ-015, SYS-REQ-039, SYS-REQ-040, SYS-REQ-058, SYS-REQ-059, SYS-REQ-064, SYS-REQ-106, SYS-REQ-107
func ParseInt(b []byte) (int64, error) {
	if v, ok, overflow := parseInt(b); !ok {
		if overflow {
			return 0, OverflowIntegerError
		}
		return 0, MalformedValueError
	} else {
		return v, nil
	}
}

// GetArrayLen returns the number of elements in the addressed JSON array.
// It scans the array without invoking a callback.
// SYS-REQ-112
func GetArrayLen(data []byte, keys ...string) (int, error) {
	offset, err := containerStart(data, '[', keys...)
	if err != nil {
		return 0, err
	}

	return scanContainerLen(data, offset, '[')
}

// GetObjectLen returns the number of key-value pairs in the addressed JSON
// object. It scans the object without invoking a callback.
// SYS-REQ-112
func GetObjectLen(data []byte, keys ...string) (int, error) {
	offset, err := containerStart(data, '{', keys...)
	if err != nil {
		return 0, err
	}

	return scanContainerLen(data, offset, '{')
}

// GetUint64 returns the value retrieved by internalGet, cast to a uint64 if
// possible. Negative values and malformed integers return MalformedValueError;
// values larger than uint64 return OverflowIntegerError.
// SYS-REQ-003
func GetUint64(data []byte, keys ...string) (uint64, error) {
	v, t, _, _, err := internalGet(data, keys...)
	if err != nil {
		return 0, err
	}

	if t != Number {
		if t == Null {
			return 0, NullValueError
		}
		return 0, fmt.Errorf("Value is not a number: %s", string(v))
	}

	if n, ok, overflow := parseInt(v); ok {
		if n < 0 {
			return 0, MalformedValueError
		}
		return uint64(n), nil
	} else if !overflow {
		return 0, MalformedValueError
	}

	n, parseErr := strconv.ParseUint(string(v), 10, 64)
	if parseErr == nil {
		return n, nil
	}

	// strconv.ParseUint returns a *NumError on every failure.
	if parseErr.(*strconv.NumError).Err == strconv.ErrRange {
		return 0, OverflowIntegerError
	}
	return 0, MalformedValueError
}

// SYS-REQ-112
func containerStart(data []byte, open byte, keys ...string) (int, error) {
	offset := 0
	if len(keys) > 0 {
		offset = searchKeys(data, keys...)
		if offset == -1 {
			return -1, KeyPathNotFoundError
		}
	}

	tokenOffset := nextToken(data[offset:])
	if tokenOffset == -1 {
		return -1, KeyPathNotFoundError
	}
	offset += tokenOffset

	if data[offset] != open {
		return -1, KeyPathNotFoundError
	}
	return offset, nil
}

// SYS-REQ-112
func scanContainerLen(data []byte, offset int, open byte) (int, error) {
	close := closingDelimiter(open)
	malformedErr := MalformedArrayError
	if open == '{' {
		malformedErr = MalformedObjectError
	}

	// Reuse one checked delimiter stack across siblings.
	var stack [32]byte
	i := skipJSONSpace(data, offset+1)
	if i < len(data) && data[i] == close {
		return 0, nil
	}
	count := 1
	if open == '[' && len(data)-i >= 64 && data[i]-'0' <= 9 {
		var n int
		i, n = integerPrefix(data, i)
		i = skipJSONSpace(data, i)
		count += n
	}
	for ; i < len(data); count++ {
		if open == '{' {
			if data[i] != '"' {
				return 0, malformedErr
			}
			n, _ := stringEnd(data[i+1:])
			if n < 0 {
				return 0, malformedErr
			}
			i = skipJSONSpace(data, i+1+n)
			if i == len(data) || data[i] != ':' {
				return 0, malformedErr
			}
			i = skipJSONSpace(data, i+1)
			if i == len(data) {
				return 0, malformedErr
			}
		}

		// Only direct primitives require grammar checks. Nested values
		// count once and must have matching delimiters.
		switch c := data[i]; c {
		case '"':
			n, _ := stringEnd(data[i+1:])
			if n < 0 {
				return 0, malformedErr
			}
			i += n + 1
		case '[', '{':
			child := data[i:]
			close := closingDelimiter(c)
			var n int
			// A long suffix can consist of many tiny children. The
			// nearby closer is only a hint. Both paths check nesting.
			if len(child) >= 16 && bytes.IndexByte(child[:16], close) >= 0 {
				stack[0] = close
				n = 1 + scanBlockFrom(Config{}, child[1:], 0, 0, stack[:1])
			} else {
				n = scanBlockStart(Config{}, child, c, close, stack[:0])
			}
			if n <= 0 {
				return 0, malformedErr
			}
			i += n
		default:
			n := primitiveEnd(data[i:])
			if n < 0 {
				return 0, malformedErr
			}
			i += n
		}
		i = skipJSONSpace(data, i)
		if i == len(data) {
			break
		}
		if data[i] == close {
			return count, nil
		}
		if data[i] != ',' {
			return 0, malformedErr
		}
		i = skipJSONSpace(data, i+1)
	}
	return 0, malformedErr
}

// primitiveEnd consumes a single primitive. The enclosing scanner checks
// the next separator, including whether another value may follow.
// SYS-REQ-009, SYS-REQ-035, SYS-REQ-112, SYS-REQ-118
func primitiveEnd(data []byte) int {
	switch data[0] {
	case 't', 'f', 'n':
		n := tokenEnd(data)
		if validContainerPrimitive(data[:n]) {
			return n
		}
		return -1
	}
	return jsonNumberEnd(data)
}

// SYS-REQ-112
//
//	reqproof:lemma space_consistent func(b byte) bool {
//	  return isJSONWhitespace(b) == isContainerWhitespace(b)
//	}
func isContainerWhitespace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t'
}

// SYS-REQ-112
func validContainerPrimitive(value []byte) bool {
	for len(value) > 0 && isContainerWhitespace(value[len(value)-1]) {
		value = value[:len(value)-1]
	}
	if len(value) == 0 {
		return false
	}

	if bytes.Equal(value, trueLiteral) || bytes.Equal(value, falseLiteral) || bytes.Equal(value, nullLiteral) {
		return true
	}
	return validJSONNumber(value)
}

// SYS-REQ-031, SYS-REQ-055, SYS-REQ-112, SYS-REQ-116
func validJSONNumber(value []byte) bool {
	return jsonNumberEnd(value) == len(value)
}

// Match tokenEnd's delimiter set. Joined tokens such as 1;2 must
// fail before an array or object callback sees the numeric prefix.
// SYS-REQ-007, SYS-REQ-031, SYS-REQ-055, SYS-REQ-084
func numberToken(data []byte) int {
	n := jsonNumberEnd(data)
	if n >= 0 && n < len(data) && !isReaderValueDelimiter(data[n]) {
		return -1
	}
	return n
}

// jsonNumberEnd returns the length of a number prefix, or -1 on
// malformed numeric syntax. The caller checks the following delimiter.
// SYS-REQ-007, SYS-REQ-031, SYS-REQ-055, SYS-REQ-112, SYS-REQ-116
func jsonNumberEnd(value []byte) int {
	if len(value) == 0 {
		return -1
	}
	i := 0
	if value[i] == '-' {
		i++
		if i == len(value) {
			return -1
		}
	}

	first := value[i]
	if first-'0' > 9 {
		return -1
	}
	i++
	if i == len(value) || value[i] == ',' || value[i] == '}' || value[i] == ']' {
		return i
	}
	if value[i]-'0' <= 9 {
		if first == '0' {
			return -1
		}
		i++
		for i < len(value) && value[i]-'0' <= 9 {
			i++
		}
	}

	if i < len(value) && value[i] == '.' {
		i++
		start := i
		for i < len(value) && value[i]-'0' <= 9 {
			i++
		}
		if i == start {
			return -1
		}
	}

	if i < len(value) && (value[i] == 'e' || value[i] == 'E') {
		i++
		if i < len(value) && (value[i] == '+' || value[i] == '-') {
			i++
		}
		start := i
		for i < len(value) && value[i]-'0' <= 9 {
			i++
		}
		if i == start {
			return -1
		}
	}

	return i
}

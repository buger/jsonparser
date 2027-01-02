package jsonparser

import (
	"io"
	"strconv"
)

const wildcardPathComponent = "[*]"

// EachKeyWildcard resolves a path that may contain [*] components. A wildcard
// requires an array at that position and fans out over its elements before
// resolving the rest of the path. Multiple wildcards produce one callback for
// every matching combination, in document order. An element that does not
// contain the rest of the path is not a match and is skipped; a missing
// array before the first wildcard is still an error.
//
// idx is the zero-based order in which matches are reported.
//
// SYS-REQ-113
func EachKeyWildcard(data []byte, cb func(idx int, value []byte, vt ValueType, err error), path ...string) error {
	nextMatch := 0
	return eachKeyWildcard(data, cb, &nextMatch, path)
}

// SYS-REQ-113
func eachKeyWildcard(data []byte, cb func(idx int, value []byte, vt ValueType, err error), nextMatch *int, path []string) error {
	wildcard := wildcardIndex(path)
	if wildcard == -1 {
		value, valueType, _, err := Get(data, path...)
		if err != nil {
			// A missing path has no value to report. Parsing errors for a
			// located terminal value, however, follow EachKey's convention
			// and are delivered to the callback as well as returned.
			if err != KeyPathNotFoundError {
				cb(*nextMatch, value, valueType, err)
				(*nextMatch)++
			}
			return err
		}

		cb(*nextMatch, value, valueType, nil)
		(*nextMatch)++
		return nil
	}

	array, valueType, _, err := Get(data, path[:wildcard]...)
	if err != nil {
		return err
	}
	if valueType != Array {
		return MalformedArrayError
	}

	remaining := path[wildcard+1:]
	_, err = ArrayEachErr(array, func(value []byte, elementType ValueType, _ int, parseErr error) error {
		if parseErr != nil {
			cb(*nextMatch, value, elementType, parseErr)
			(*nextMatch)++
			return parseErr
		}

		if len(remaining) == 0 {
			cb(*nextMatch, value, elementType, nil)
			(*nextMatch)++
			return nil
		}

		// The callback receives unquoted string contents. Never interpret
		// such bytes as a nested document, even when they look like JSON.
		if remaining[0] == wildcardPathComponent && elementType != Array {
			return MalformedArrayError
		}
		if elementType != Array && elementType != Object {
			return nil
		}

		// An element that does not hold the rest of the path is simply not a
		// match. Returning KeyPathNotFoundError from here would stop
		// ArrayEachErr and hide every later element, so only real parse errors
		// end the fan-out. A non-array at a wildcard position still reports
		// MalformedArrayError.
		if err := eachKeyWildcard(value, cb, nextMatch, remaining); err != nil && err != KeyPathNotFoundError {
			return err
		}
		return nil
	})
	return err
}

// ArrayEachWildcard works like [ArrayEachErr] and accepts an optional
// terminal [*] to select all elements. The callback receives a zero-based
// element index. Its byte offset follows [ArrayEach], including the string
// offset convention.
// SYS-REQ-113
func ArrayEachWildcard(data []byte, cb func(idx int, value []byte, vt ValueType, offset int, err error) error, keys ...string) (int, error) {
	if len(keys) > 0 && keys[len(keys)-1] == wildcardPathComponent {
		keys = keys[:len(keys)-1]
	}

	index := 0
	return ArrayEachErr(data, func(value []byte, valueType ValueType, offset int, err error) error {
		current := index
		index++
		return cb(current, value, valueType, offset, err)
	}, keys...)
}

// SetWildcard applies Set to every concrete path matched by [*]. Wildcards
// may appear at any array position and may be repeated. If a wildcard matches
// an empty array, data is returned unchanged. An element that does not
// contain a later wildcard's array is skipped; a missing array before the
// first wildcard is still an error. Once a wildcard selects an array, writes
// stay inside that array even if a later duplicate key has a matching suffix.
//
// SYS-REQ-113
func SetWildcard(data []byte, setValue []byte, keys ...string) ([]byte, error) {
	wildcard := wildcardIndex(keys)
	if wildcard == -1 {
		return Set(data, setValue, keys...)
	}

	var arrays []wildcardArray
	if err := expandWildcardPaths(data, 0, keys, wildcard, &arrays); err != nil {
		return nil, err
	}
	if len(arrays) == 0 {
		return data, nil
	}

	// The last wildcard selects disjoint arrays. Splice all edits into
	// one document, retaining only offsets into the original input.
	result := make([]byte, 0, len(data))
	cursor := 0
	for _, target := range arrays {
		array := data[target.start:target.end]
		result = append(result, data[cursor:target.start]...)
		base := len(result)
		written, index := 0, 0
		// Expansion already checked every element and the closing bracket.
		_, err := ArrayEachErr(array, func(value []byte, vt ValueType, offset int, _ error) error {
			start, end := offset, offset+len(value)
			if vt == String {
				// The offset includes both quotes, but value omits them.
				start -= 2
			}
			result = append(result, array[written:start]...)
			begin := len(result)
			if len(target.suffix) == 0 {
				result = append(result, setValue...)
			} else {
				var err error
				result, err = appendSet(result, DefaultConfig, array[start:end], setValue, target.suffix, true)
				if err != nil {
					return err
				}
			}
			written = end
			index++
			// The next indexed Set would validate this element as part of
			// its prefix. Check each completed sibling just once. If an
			// edit damaged the prefix, resume the original indexed lookup
			// to preserve its exact errors and recovery on malformed input.
			if index < target.count && (index == 1 || len(target.suffix) != 0) &&
				!mutationPrefix(DefaultConfig, result[begin:], afterValue) {
				return io.EOF
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if index == target.count {
			result = append(result, array[written:]...)
		} else {
			// Only an invalid intermediate value can stop the walk early.
			array = append(result[base:], array[written:]...)
			array, err = target.resume(array, setValue, index)
			if err != nil {
				return nil, err
			}
			result = append(result[:base], array...)
		}
		cursor = target.end
	}
	return append(result, data[cursor:]...), nil
}

type wildcardArray struct {
	start, end, count int
	suffix            []string
}

// A malformed edit can change the number and location of subsequent
// elements. Resolve the remaining concrete paths against the edited
// array, exactly as sequential Set calls would.
// SYS-REQ-113
func (target wildcardArray) resume(array, setValue []byte, index int) ([]byte, error) {
	path := make([]string, 1+len(target.suffix))
	copy(path[1:], target.suffix)
	for ; index < target.count; index++ {
		path[0] = "[" + strconv.Itoa(index) + "]"
		var err error
		array, err = Set(array, setValue, path...)
		if err != nil {
			return nil, err
		}
	}
	return array, nil
}

// SYS-REQ-113
func expandWildcardPaths(data []byte, base int, path []string, wildcard int, arrays *[]wildcardArray) error {
	prefix, remaining := path[:wildcard], path[wildcard+1:]
	array, valueType, start, end, err := internalGet(data, prefix...)
	if err != nil {
		return err
	}
	if valueType != Array {
		return MalformedArrayError
	}

	before := len(*arrays)
	next := wildcardIndex(remaining)
	count, err := ArrayEachErr(array, func(value []byte, typ ValueType, offset int, parseErr error) error {
		if parseErr != nil || next == -1 {
			return parseErr
		}

		// Descend through the selected element, just as EachKeyWildcard
		// does. A string callback supplies unquoted bytes, never a subtree.
		if next == 0 && typ != Array {
			return MalformedArrayError
		}
		if typ != Array && typ != Object {
			return nil
		}
		err := expandWildcardPaths(value, base+start+offset, remaining, next, arrays)
		if err == KeyPathNotFoundError {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	if next == -1 && count > 0 {
		*arrays = append(*arrays, wildcardArray{base + start, base + end, count, remaining})
	}

	// Reads may recover a value from an unfinished array. When a prefix
	// indexes an enclosing array, retain Set's stricter mutation check
	// before writing into a slice that no longer includes that ancestor.
	if len(*arrays) > before {
		for _, part := range prefix {
			if len(part) > 0 && part[0] == '[' {
				_, _, err = searchKeyLocation(DefaultConfig, data, prefix, true)
				return err
			}
		}
	}
	return nil
}

// SYS-REQ-113
func wildcardIndex(path []string) int {
	for i, component := range path {
		if component == wildcardPathComponent {
			return i
		}
	}
	return -1
}

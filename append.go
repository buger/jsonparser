package jsonparser

// Append adds value to the end of the JSON array addressed by keys.
//
// When keys is empty, Append addresses the top-level value. If a keyed path
// does not exist, Append creates it as a single-element array using Set's
// auto-vivification behavior.
//
// SYS-REQ-009, SYS-REQ-110, SYS-REQ-118
func Append(data []byte, value []byte, keys ...string) ([]byte, error) {
	_, dataType, startOffset, endOffset, err := lookupValue(DefaultConfig, data, keys, true)
	if err == MalformedJsonError {
		return nil, MalformedArrayError
	}
	if err != nil {
		if err != KeyPathNotFoundError {
			return nil, err
		}

		out, slot, err := missingSlot(nil, DefaultConfig, data, keys, len(value)+2, false, endOffset)
		if err != nil {
			return nil, err
		}
		slot[0], slot[len(slot)-1] = '[', ']'
		copy(slot[1:], value)
		return out, nil
	}

	if dataType != Array || !mutationPrefix(DefaultConfig, data[startOffset:endOffset], afterValue) {
		return nil, MalformedArrayError
	}

	closeOffset := endOffset - 1
	// The complete array check excludes a final comma.
	hasElements := lastToken(data[startOffset+1:closeOffset]) >= 0
	extraSpace := len(value)
	if hasElements {
		extraSpace++
	}

	result := make([]byte, len(data)+extraSpace)
	offset := copy(result, data[:closeOffset])
	if hasElements {
		offset += WriteToBuffer(result[offset:], ",")
	}
	offset += copy(result[offset:], value)
	copy(result[offset:], data[closeOffset:])

	return result, nil
}

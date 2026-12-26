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
	if err != nil {
		if err != KeyPathNotFoundError {
			return nil, err
		}

		arrayValue := make([]byte, len(value)+2)
		offset := WriteToBuffer(arrayValue, "[")
		offset += copy(arrayValue[offset:], value)
		WriteToBuffer(arrayValue[offset:], "]")

		return Set(data, arrayValue, keys...)
	}

	if dataType != Array {
		return nil, MalformedArrayError
	}

	closeOffset := endOffset - 1
	// Mutation lookup has matched both delimiters. An existing final
	// comma is not an element and adding another would corrupt the array.
	interior := data[startOffset+1 : closeOffset]
	last := lastToken(interior)
	hasElements := last >= 0
	if hasElements && interior[last] == ',' {
		return nil, MalformedArrayError
	}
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

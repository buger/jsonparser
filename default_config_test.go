package jsonparser

// These helpers exercise the same implementations as configurable calls.
func findKeyStart(data []byte, key string) (int, error) {
	return findKeyStartConfig(DefaultConfig, data, key)
}

func getType(data []byte, offset int) ([]byte, ValueType, int, error) {
	return getTypeConfig(DefaultConfig, data, offset)
}

func unescapeToUTF8(in, out []byte) (inLen int, outLen int) {
	return unescapeToUTF8Config(DefaultConfig, in, out)
}

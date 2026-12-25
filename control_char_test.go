package jsonparser_test

import (
	"errors"
	"testing"

	"github.com/buger/jsonparser"
)

// RFC 8259 section 7: characters below 0x20 must be escaped inside a string.
// They are accepted by every accessor before this check existed.
func TestUnescapedControlCharactersRejected(t *testing.T) {
	for c := 0; c < 0x20; c++ {
		doc := []byte(`{"k":"a` + string(rune(c)) + `b"}`)
		if _, err := jsonparser.GetString(doc, "k"); !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("GetString with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
		if _, _, _, err := jsonparser.Get(doc, "k"); !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("Get with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
		if _, err := jsonparser.GetUnsafeString(doc, "k"); !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("GetUnsafeString with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
		_, err := jsonparser.ArrayEach([]byte(`["a`+string(rune(c))+`b"]`), func(value []byte, dataType jsonparser.ValueType, offset int, err error) {})
		if !errors.Is(err, jsonparser.UnescapedControlCharacterError) {
			t.Errorf("ArrayEach with raw %#x: error = %v, want %v", c, err, jsonparser.UnescapedControlCharacterError)
		}
	}

	// Legal string content keeps working: 0x20, DEL, non-ASCII, and escapes.
	ok := []string{
		`{"k":"a b"}`,
		`{"k":"a` + "\x7f" + `b"}`,
		`{"k":"aé😀b"}`,
		`{"k":"a\u0001b"}`,
		`{"k":"a\nb"}`,
		`{"k":"a\tb"}`,
		`{"k":""}`,
	}
	for _, doc := range ok {
		if _, err := jsonparser.GetString([]byte(doc), "k"); err != nil {
			t.Errorf("GetString(%q) error = %v, want nil", doc, err)
		}
	}
	if v, err := jsonparser.GetString([]byte(`{"k":"a\u0001b"}`), "k"); err != nil || v != "a\x01b" {
		t.Errorf("escaped control character = %q, %v; want \"a\\x01b\", nil", v, err)
	}
}

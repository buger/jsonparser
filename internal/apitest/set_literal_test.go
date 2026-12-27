package apitest

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: STK-REQ-005, SYS-REQ-009 [boundary]
// STK-REQ-005:input_domain:negative
// SYS-REQ-009:input_domain:negative
// reqproof:proptest parser.Set, escape.SetString
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetLiteralKeyCreation(t *testing.T) {
	// Read ordered tokens. A map would hide a second "b" created by
	// misinterpreting the literal backslash in the key \u0062.
	check := func(key string, out []byte, err error, want ...json.Token) {
		t.Helper()
		if err != nil {
			t.Fatalf("key %q: %v", key, err)
		}
		d := json.NewDecoder(bytes.NewReader(out))
		d.UseNumber()
		for i, token := range want {
			got, err := d.Token()
			if err != nil || got != token {
				t.Fatalf("key %q, token %d: got %#v, %v, want %#v in %q", key, i, got, err, token, out)
			}
		}
		if extra, err := d.Token(); err != io.EOF {
			t.Fatalf("key %q: trailing token %#v, %v in %q", key, extra, err, out)
		}
	}

	keys := []string{
		"", `"`, `\`, `\u0062`, `b":1,"b":2,"x`, "雪", "[typescript]",
		"[*]", "[", "[]", "[x]", "[-1]", "[1x]", "[1]suffix", "[\"\n]",
		strings.Repeat("雪\n\"\\", 128),
	}
	for c := byte(0); c < 0x20; c++ {
		keys = append(keys, string(c))
	}

	open, close := json.Delim('{'), json.Delim('}')
	for _, key := range keys {
		out, err := jp.Set([]byte(`{"b":0}`), []byte("1"), key)
		check(key, out, err, open, "b", json.Number("0"), key, json.Number("1"), close)

		// Both the first missing component and the inner component must
		// be literal. The unrelated siblings must survive at both depths.
		path := []string{"a", key, key}
		out, err = jp.SetString([]byte(`{"a":{"b":0},"z":2}`), "v", path...)
		check(key, out, err, open, "a", open, "b", json.Number("0"),
			key, open, key, "v", close, close, "z", json.Number("2"), close)
		if got, err := jp.GetString(out, path...); err != nil || got != "v" {
			t.Fatalf("GetString(%q, %q) = %q, %v", out, path, got, err)
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-110 [boundary]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestSetIndexCreationAndLiteralReplacement(t *testing.T) {
	for _, tc := range []struct {
		input string
		path  []string
		want  string
	}{
		{`{"[0]":0,"b":2}`, []string{"[0]"}, `{"[0]":1,"b":2}`},
		{`{"[*]":0,"b":2}`, []string{"[*]"}, `{"[*]":1,"b":2}`},
		{`{"a":{},"b":2}`, []string{"a", "[0]"}, `{"a":[1],"b":2}`},
		{`{"a":[0],"b":2}`, []string{"a", "[99]", "[*]"}, `{"a":[0,{"[*]":1}],"b":2}`},
	} {
		got, err := jp.Set([]byte(tc.input), []byte("1"), tc.path...)
		if err != nil || string(got) != tc.want {
			t.Errorf("Set(%s, 1, %q) = %s, %v, want %s", tc.input, tc.path, got, err, tc.want)
		}
	}
}

package jsonparser

import (
	"bytes"
	"encoding/json"
	"strconv"
	"testing"
)

// A malformed selected string is distinct from a valid empty string. The
// low-level APIs need not validate unrelated parts of a document.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007
// STK-REQ-001:encoding_aware:negative
// STK-REQ-001:malformed_recovers_or_errors_loudly:negative
// STK-REQ-002:encoding_aware:negative
// STK-REQ-002:malformed_recovers_or_errors_loudly:negative
// STK-REQ-003:encoding_aware:negative
// STK-REQ-003:malformed_recovers_or_errors_loudly:negative
// STK-REQ-004:encoding_aware:negative
// STK-REQ-004:malformed_recovers_or_errors_loudly:negative
// STK-REQ-005:encoding_aware:negative
// STK-REQ-005:malformed_recovers_or_errors_loudly:negative
// STK-REQ-006:encoding_aware:negative
// STK-REQ-006:malformed_recovers_or_errors_loudly:negative
// STK-REQ-007:encoding_aware:negative
// STK-REQ-007:malformed_recovers_or_errors_loudly:negative
func TestIncompleteEncodedMember(t *testing.T) {
	doc := []byte(`{"\u00e9":"unfinished`)
	if v, _, _, err := Get(doc, "é"); err == nil || v != nil {
		t.Fatalf("Get accepted incomplete string: %q, %v", v, err)
	}
	for _, read := range []func([]byte, ...string) (string, error){GetString, GetUnsafeString} {
		if value, err := read(doc, "é"); value != "" || err == nil {
			t.Fatalf("read accepted incomplete string: %q, %v", value, err)
		}
	}
	if _, err := GetInt([]byte(`{"\u00e9":１}`), "é"); err == nil {
		t.Fatal("accepted non-ASCII decimal digit")
	}
	if _, err := GetBoolean([]byte(`{"\u00e9":tru}`), "é"); err == nil {
		t.Fatal("accepted partial boolean")
	}
	if err := ObjectEach(doc, func(k, v []byte, kind ValueType, offset int) error {
		t.Errorf("reported unfinished %q = %q", k, v)
		return nil
	}); err == nil {
		t.Fatal("iteration did not report unfinished member")
	}
	if out, err := Set([]byte(`{"\u00e9":`), []byte("1"), "é"); err == nil || out != nil {
		t.Fatalf("edit of unfinished member returned %q, %v", out, err)
	}
	if _, err := ParseString([]byte(`abc\u00`)); err == nil {
		t.Fatal("accepted unfinished scalar escape")
	}
}

// Exercise the same encoded body through the path, scalar, callback and
// mutation APIs. This measures progress on the generated examples only.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007
// STK-REQ-001:denial_of_service_resistant:fuzz
// STK-REQ-002:denial_of_service_resistant:fuzz
// STK-REQ-003:denial_of_service_resistant:fuzz
// STK-REQ-004:denial_of_service_resistant:fuzz
// STK-REQ-005:denial_of_service_resistant:fuzz
// STK-REQ-006:denial_of_service_resistant:fuzz
// STK-REQ-007:denial_of_service_resistant:fuzz
func FuzzEncodedMemberAgreement(f *testing.F) {
	for _, s := range []string{"", "é", "日本語", "a\n\"b", string(bytes.Repeat([]byte("🌲"), 1024))} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		quoted, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var want string
		if err := json.Unmarshal(quoted, &want); err != nil {
			t.Fatal(err)
		}
		body := quoted[1 : len(quoted)-1]
		doc := []byte(`{"\u00e9":` + string(quoted) + `,"length":` + strconv.Itoa(len(body)) + `}`)
		raw, kind, _, err := Get(doc, "é")
		if err != nil || kind != String || !bytes.Equal(raw, body) {
			t.Fatalf("body mismatch: %q, %v, %v", raw, kind, err)
		}
		if val, err := GetString(doc, "é"); err != nil || val != want {
			t.Fatalf("decoded %q, %v, expected %q", val, err, want)
		}
		if val, err := GetUnsafeString(doc, "é"); err != nil || val != string(body) {
			t.Fatalf("raw %q, %v, expected %q", val, err, body)
		}
		if val, err := ParseString(raw); err != nil || val != want {
			t.Fatalf("parsed %q, %v, expected %q", val, err, want)
		}
		if n, err := GetInt(doc, "length"); err != nil || n != int64(len(body)) {
			t.Fatalf("length %d, %v, expected %d", n, err, len(body))
		}
		count := 0
		EachKey(doc, func(i int, v []byte, k ValueType, e error) {
			count++
			if i != 0 || k != String || e != nil || !bytes.Equal(v, body) {
				t.Errorf("callback %d, %q, %v, %v", i, v, k, e)
			}
		}, []string{"é"})
		if count != 1 {
			t.Fatalf("got %d callbacks", count)
		}
		out, err := Set(doc, []byte("0"), "length")
		var after map[string]json.RawMessage
		if err != nil || json.Unmarshal(out, &after) != nil || len(after) != 2 || string(after["length"]) != "0" || !bytes.Equal(after["é"], quoted) {
			t.Fatalf("edit changed sibling or failed: %q, %v", out, err)
		}
	})
}

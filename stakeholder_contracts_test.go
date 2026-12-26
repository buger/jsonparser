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
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017, SYS-REQ-031, SYS-REQ-038, SYS-REQ-071, SYS-REQ-079, SYS-REQ-080
// SYS-REQ-001:encoding_aware:negative
// SYS-REQ-002:encoding_aware:negative
// SYS-REQ-003:encoding_aware:negative
// SYS-REQ-007:encoding_aware:negative
// SYS-REQ-009:encoding_aware:negative
// SYS-REQ-011:encoding_aware:negative
// SYS-REQ-014:encoding_aware:negative
// SYS-REQ-017:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-071:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-079:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-031:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-009:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-080:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-038:malformed_recovers_or_errors_loudly:negative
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
// Verifies: SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017
// SYS-REQ-017:denial_of_service_resistant:fuzz
// SYS-REQ-002:denial_of_service_resistant:fuzz
// SYS-REQ-003:denial_of_service_resistant:fuzz
// SYS-REQ-007:denial_of_service_resistant:fuzz
// SYS-REQ-009:denial_of_service_resistant:fuzz
// SYS-REQ-011:denial_of_service_resistant:fuzz
// SYS-REQ-014:denial_of_service_resistant:fuzz
func FuzzEncodedMemberAgreement(f *testing.F) {
	for _, s := range []string{"", "é", "日本語", "a\n\"b", "🌲"} {
		f.Add(s)
	}
	f.Fuzz(checkEncodedMember)
}

// Keep large examples deterministic and separate from native fuzz mutations.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017
// SYS-REQ-017:denial_of_service_resistant:nominal
// SYS-REQ-002:denial_of_service_resistant:nominal
// SYS-REQ-003:denial_of_service_resistant:nominal
// SYS-REQ-007:denial_of_service_resistant:nominal
// SYS-REQ-009:denial_of_service_resistant:nominal
// SYS-REQ-011:denial_of_service_resistant:nominal
// SYS-REQ-014:denial_of_service_resistant:nominal
// STK-REQ-001:denial_of_service_resistant:nominal
// STK-REQ-002:denial_of_service_resistant:nominal
// STK-REQ-003:denial_of_service_resistant:nominal
// STK-REQ-004:denial_of_service_resistant:nominal
// STK-REQ-005:denial_of_service_resistant:nominal
// STK-REQ-006:denial_of_service_resistant:nominal
// STK-REQ-007:denial_of_service_resistant:nominal
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017, SYS-REQ-031, SYS-REQ-038, SYS-REQ-071, SYS-REQ-079, SYS-REQ-080
// SYS-REQ-001:encoding_aware:nominal
// SYS-REQ-002:encoding_aware:nominal
// SYS-REQ-003:encoding_aware:nominal
// SYS-REQ-007:encoding_aware:nominal
// SYS-REQ-009:encoding_aware:nominal
// SYS-REQ-011:encoding_aware:nominal
// SYS-REQ-014:encoding_aware:nominal
// SYS-REQ-017:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-071:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-079:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-031:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-009:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-080:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-038:malformed_recovers_or_errors_loudly:nominal
func TestEncodedMemberAgreementAcrossBufferSizes(t *testing.T) {
	if value, err := GetBoolean([]byte(`{"\u00e9":true}`), "é"); err != nil || !value {
		t.Fatalf("complete boolean = %v, %v", value, err)
	}
	for _, size := range []int{63, 64, 65, 4096, 65537} {
		checkEncodedMember(t, string(bytes.Repeat([]byte("🌲"), size)))
	}
}

func checkEncodedMember(t *testing.T, s string) {
	t.Helper()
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
	members := 0
	err = ObjectEach(doc, func(key, value []byte, kind ValueType, offset int) error {
		switch members {
		case 0:
			if string(key) != "é" || kind != String || !bytes.Equal(value, body) {
				t.Errorf("first member %q = %q (%v)", key, value, kind)
			}
		case 1:
			if string(key) != "length" || kind != Number || string(value) != strconv.Itoa(len(body)) {
				t.Errorf("second member %q = %q (%v)", key, value, kind)
			}
		}
		members++
		return nil
	})
	if err != nil || members != 2 {
		t.Fatalf("object callbacks %d, %v", members, err)
	}
	out, err := Set(doc, []byte("0"), "length")
	var after map[string]json.RawMessage
	if err != nil || json.Unmarshal(out, &after) != nil || len(after) != 2 || string(after["length"]) != "0" || !bytes.Equal(after["é"], quoted) {
		t.Fatalf("edit changed sibling or failed: %q, %v", out, err)
	}
}

// Verifies: SYS-REQ-009
// SYS-REQ-009:boundary:nominal
// SYS-REQ-009:nested_mutation:nominal
func TestSetAppendsOneNestedElementAtBoundary(t *testing.T) {
	input := []byte(`{"rows":[{"id":1}],"keep":"yes"}`)
	got, err := Set(input, []byte("2"), "rows", "[1]", "id")
	if err != nil || string(got) != `{"rows":[{"id":1},{"id":2}],"keep":"yes"}` {
		t.Fatalf("append at length: %s, %v", got, err)
	}
}

// Verifies: SYS-REQ-029
// SYS-REQ-029:non_array_root_no_callback:nominal
func TestArrayEachDistinguishesRootKind(t *testing.T) {
	calls := 0
	visit := func(value []byte, kind ValueType, offset int, err error) {
		calls++
		if string(value) != `\u0061` || kind != String || err != nil {
			t.Errorf("unexpected array element %q, %v, %v", value, kind, err)
		}
	}
	if _, err := ArrayEach([]byte(`"\u0061"`), visit); err != MalformedArrayError || calls != 0 {
		t.Fatalf("string root: %d callbacks, %v", calls, err)
	}
	if _, err := ArrayEach([]byte(`["\u0061"]`), visit); err != nil || calls != 1 {
		t.Fatalf("array root: %d callbacks, %v", calls, err)
	}
}

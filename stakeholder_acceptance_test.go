package jsonparser_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	jp "github.com/buger/jsonparser"
)

// Verifies: STK-REQ-001, STK-REQ-002
// STK-REQ-001:AC-002:acceptance
// STK-REQ-002:AC-002:acceptance
func TestReadProfileAcrossBuffers(t *testing.T) {
	const doc = `{"profiles":[{"name":"other"},{"name":"Alice\n\u263A"}]}`
	const rawName = `Alice\n\u263A`
	const decoded = "Alice\n☺"
	path := []string{"profiles", "[1]", "name"}
	plan, err := jp.CompilePath("$.profiles[1].name")
	if err != nil {
		t.Fatal(err)
	}
	raw, kind, end, err := jp.Get([]byte(doc), path...)
	if string(raw) != rawName || kind != jp.String || err != nil {
		t.Fatalf("Get = %q, %v, %v", raw, kind, err)
	}
	if v, k, n, err := plan.Get([]byte(doc)); !bytes.Equal(v, raw) || k != kind || n != end || err != nil {
		t.Errorf("compiled = %q, %v, %d, %v", v, k, n, err)
	}
	reader := func(data string) *jp.ReaderParser {
		return jp.NewReaderParser(iotest.OneByteReader(strings.NewReader(data)))
	}
	if v, k, err := reader(doc).Get(path...); !bytes.Equal(v, raw) || k != kind || err != nil {
		t.Errorf("stream = %q, %v, %v", v, k, err)
	}
	if v, err := jp.GetString([]byte(doc), path...); v != decoded || err != nil {
		t.Errorf("name = %q, %v", v, err)
	}
	if v, err := reader(doc).GetString(path...); v != decoded || err != nil {
		t.Errorf("stream name = %q, %v", v, err)
	}
	invalid := strings.Replace(doc, `\n`, "\n", 1)
	// A path through an array may fail while scanning the malformed
	// parent, before Get can classify the selected string.
	if _, err := jp.GetString([]byte(invalid), path...); err != jp.UnescapedControlCharacterError && err != jp.KeyPathNotFoundError {
		t.Errorf("raw newline = %v", err)
	}
	if _, err := jp.GetString([]byte("\"Alice\nname\"")); err != jp.UnescapedControlCharacterError {
		t.Errorf("direct raw newline = %v", err)
	}
	if _, err := reader(invalid).GetString(path...); err != jp.UnescapedControlCharacterError {
		t.Errorf("stream raw newline = %v", err)
	}
}

// Verifies: STK-REQ-003
// STK-REQ-003:AC-004:acceptance
func TestReadUnsignedCounter(t *testing.T) {
	doc := []byte(`{"total":18446744073709551615,"next":18446744073709551616,"debt":-1}`)
	if n, err := jp.GetUint64(doc, "total"); n != ^uint64(0) || err != nil {
		t.Fatalf("total = %d, %v", n, err)
	}
	if _, err := jp.GetInt(doc, "total"); err != jp.OverflowIntegerError {
		t.Errorf("signed total = %v", err)
	}
	if _, err := jp.GetUint64(doc, "next"); err != jp.OverflowIntegerError {
		t.Errorf("next = %v", err)
	}
	if _, err := jp.GetUint64(doc, "debt"); err != jp.MalformedValueError {
		t.Errorf("debt = %v", err)
	}
}

// Verifies: STK-REQ-004
// STK-REQ-004:AC-004:acceptance
func TestExportObjectFields(t *testing.T) {
	const original = `{"name":"Al","r\u006fle":"guest"}`
	doc := []byte(original)
	var fields []string
	err := jp.ObjectEach(doc, func(key, value []byte, _ jp.ValueType, _ int) error {
		if cap(key) != len(key) || cap(value) != len(value) {
			t.Fatalf("uncapped key %q or value %q", key, value)
		}
		line := append(key, '=')
		fields = append(fields, string(append(line, append(value, ';')...)))
		return nil
	})
	if err != nil || string(doc) != original || strings.Join(fields, "") != "name=Al;role=guest;" {
		t.Errorf("export = %v, %v, document %s", fields, err, doc)
	}
	n := 0
	err = jp.ObjectEach([]byte(`{"name":"Al",}`), func([]byte, []byte, jp.ValueType, int) error { n++; return nil })
	if err != jp.MalformedObjectError || n != 1 {
		t.Errorf("trailing comma = %d fields, %v", n, err)
	}
}

// Verifies: STK-REQ-004
// STK-REQ-004:AC-005:acceptance
// STK-REQ-004:api_consistency:nominal
// STK-REQ-004:api_consistency:negative
func TestSelectSparseContacts(t *testing.T) {
	doc := []byte(`{"team":[{"id":7},{"name":"no id"},"{\"id\":9}",{"id":11}]}`)
	paths := [][]string{{"team", "[0]", "id"}, {"team", "[1]", "id"}, {"team", "[2]", "id"}, {"team", "[3]", "id"}}
	found := map[int]string{}
	jp.EachKey(doc, func(i int, v []byte, k jp.ValueType, err error) {
		if i < 0 || i >= len(paths) || err != nil || k != jp.Number {
			t.Fatalf("unexpected contact %d = %q, %v, %v", i, v, k, err)
		}
		if _, dup := found[i]; dup {
			t.Fatalf("duplicate contact %d", i)
		}
		found[i] = string(v)
	}, paths...)
	if !reflect.DeepEqual(found, map[int]string{0: "7", 3: "11"}) {
		t.Fatalf("contact ids = %v", found)
	}
	for i, p := range paths {
		v, k, _, err := jp.Get(doc, p...)
		if want, ok := found[i]; ok {
			if err != nil || string(v) != want || k != jp.Number {
				t.Errorf("Get %d = %q, %v, %v", i, v, k, err)
			}
		} else if err != jp.KeyPathNotFoundError {
			t.Errorf("missing id %d = %q, %v", i, v, err)
		}
	}
	var ids []string
	err := jp.EachKeyWildcard(doc, func(i int, v []byte, k jp.ValueType, err error) {
		if i != len(ids) || err != nil || k != jp.Number {
			t.Fatalf("wildcard %d = %q, %v, %v", i, v, k, err)
		}
		ids = append(ids, string(v))
	}, "team", "[*]", "id")
	if err != nil || !reflect.DeepEqual(ids, []string{"7", "11"}) {
		t.Errorf("wildcard ids = %v, %v", ids, err)
	}
}

// Verifies: STK-REQ-005
// STK-REQ-005:AC-003:acceptance
// STK-REQ-005:no_input_mutation:nominal
// STK-REQ-005:no_input_mutation:negative
func TestEditNamedSetting(t *testing.T) {
	const key = "setting\"\\\n☃"
	const value = "save \"this\"\t☃"
	const original = `{"keep":"safe"}`
	const neighboringRecord = `{"next":true}`
	backing := []byte(original + neighboringRecord)
	doc := backing[:len(original)]
	updated, err := jp.SetString(doc, value, key)
	if err != nil || string(backing) != original+neighboringRecord {
		t.Fatalf("SetString = %q, %v, original storage %q", updated, err, backing)
	}
	var parsed map[string]string
	if err = json.Unmarshal(updated, &parsed); err != nil || !reflect.DeepEqual(parsed, map[string]string{key: value, "keep": "safe"}) {
		t.Fatalf("saved settings = %q, %v", updated, err)
	}
	saved := string(updated)
	restored, found := jp.DeleteFound(updated, key)
	if !found || string(restored) != original || string(updated) != saved {
		t.Fatalf("DeleteFound = %q, %v, source %q", restored, found, updated)
	}
	if got, found := jp.DeleteFound(doc, key); found || string(got) != original || string(backing) != original+neighboringRecord {
		t.Fatalf("absent setting = %q, %v, storage %q", got, found, backing)
	}
}

// Verifies: STK-REQ-006
// STK-REQ-006:AC-002:acceptance
func TestReadRawMessageBytes(t *testing.T) {
	const body = "1234567\\n\xff"
	if v, err := jp.GetUnsafeString([]byte(`{"msg":"`+body+`"}`), "msg"); v != body || err != nil {
		t.Fatalf("raw message = %q, %v", v, err)
	}
	if _, err := jp.GetUnsafeString([]byte("{\"msg\":\"1234567\nabcdefgh\"}"), "msg"); err != jp.UnescapedControlCharacterError {
		t.Errorf("raw newline = %v", err)
	}
	if _, err := jp.GetUnsafeString([]byte(`{"msg":"unfinished`), "msg"); err != jp.MalformedStringError {
		t.Errorf("truncated message = %v", err)
	}
}

// Verifies: STK-REQ-007
// STK-REQ-007:AC-005:acceptance
func TestTransportQuotedMessage(t *testing.T) {
	const message = "line\n\"quoted\"\\\x00☃😀"
	wire := jp.Escape(message)
	var decoded string
	if err := json.Unmarshal(wire, &decoded); err != nil || decoded != message {
		t.Fatalf("receiver = %q, %v from %q", decoded, err, wire)
	}
	if v, err := jp.ParseString(wire[1 : len(wire)-1]); v != message || err != nil {
		t.Errorf("round trip = %q, %v", v, err)
	}
	for _, bad := range []string{"raw\nline", `\u00`, "truncated\\"} {
		if _, err := jp.ParseString([]byte(bad)); err != jp.MalformedValueError {
			t.Errorf("ParseString(%q) = %v", bad, err)
		}
	}
}

// Verifies: STK-REQ-005
// STK-REQ-005:AC-004:acceptance
func TestAppendToEventLog(t *testing.T) {
	const original = `{"events":["start"],"seq":7}`
	doc := []byte(original)
	out, err := jp.Append(doc, []byte(`"done"`), "events")
	var log struct {
		Events []string
		Seq    int
	}
	if err != nil || json.Unmarshal(out, &log) != nil || !reflect.DeepEqual(log.Events, []string{"start", "done"}) || log.Seq != 7 || string(doc) != original {
		t.Fatalf("append event = %s, %v, input %s", out, err, doc)
	}
	for _, broken := range []string{`{"events":["start"`, `{"events":["start",]}`} {
		doc := []byte(broken)
		if out, err := jp.Append(doc, []byte(`"done"`), "events"); out != nil || err != jp.MalformedArrayError || string(doc) != broken {
			t.Errorf("partial log = %s, %v, input %s", out, err, doc)
		}
	}
}

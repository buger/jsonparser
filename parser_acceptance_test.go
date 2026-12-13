package jsonparser_test

import (
	"errors"
	"reflect"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-006, STK-REQ-007
// STK-REQ-001:AC-1:acceptance
// STK-REQ-002:AC-1:acceptance
// STK-REQ-006:AC-1:acceptance
// STK-REQ-007:AC-3:acceptance
func TestReadEscapedProfile(t *testing.T) {
	doc := []byte(`{"user":{"name":"Alice\n\u263A","id":42},"other":[7]}`)
	path := []string{"user", "name"}
	raw, kind, _, err := jp.Get(doc, path...)
	if err != nil || kind != jp.String || string(raw) != `Alice\n\u263A` {
		t.Fatalf("name = %q, %v, %v", raw, kind, err)
	}
	if got, err := jp.GetUnsafeString(doc, path...); err != nil || got != string(raw) {
		t.Errorf("raw name = %q, %v", got, err)
	}
	const want = "Alice\n☺"
	if got, err := jp.GetString(doc, path...); err != nil || got != want {
		t.Errorf("decoded name = %q, %v", got, err)
	}
	if got, err := jp.ParseString(raw); err != nil || got != want {
		t.Errorf("parsed name = %q, %v", got, err)
	}
	if _, err := jp.ParseString([]byte(`bad\q`)); err != jp.MalformedValueError {
		t.Errorf("invalid escape = %v", err)
	}
	if _, err := jp.GetString(doc, "user", "id"); err == nil {
		t.Error("read numeric id as a string")
	}
	if _, err := jp.GetUnsafeString(doc, "user", "missing"); err != jp.KeyPathNotFoundError {
		t.Errorf("missing raw field = %v", err)
	}
	if _, _, _, err := jp.Get(doc, "user", "id", "[0]"); err != jp.KeyPathNotFoundError {
		t.Errorf("indexed numeric id = %v", err)
	}
	if _, _, _, err := jp.Get([]byte(`{"user":{"name":"unfinished`), path...); err != jp.MalformedStringError {
		t.Errorf("truncated name = %v", err)
	}
}

// Verifies: STK-REQ-003, STK-REQ-007
// STK-REQ-003:AC-1:acceptance
// STK-REQ-003:AC-3:acceptance
// STK-REQ-007:AC-1:acceptance
// STK-REQ-007:AC-4:acceptance
func TestReadTypedSettings(t *testing.T) {
	doc := []byte(`{"count":42,"enabled":true,"oversize":9223372036854775808}`)
	if n, err := jp.GetInt(doc, "count"); n != 42 || err != nil {
		t.Errorf("count = %d, %v", n, err)
	}
	if ok, err := jp.GetBoolean(doc, "enabled"); !ok || err != nil {
		t.Errorf("enabled = %v, %v", ok, err)
	}
	if _, err := jp.GetBoolean(doc, "count"); err == nil {
		t.Error("accepted count as a boolean")
	}
	if _, err := jp.GetInt(doc, "oversize"); err != jp.OverflowIntegerError {
		t.Errorf("oversize count = %v", err)
	}
	token := func(key string) []byte {
		t.Helper()
		raw, _, _, err := jp.Get(doc, key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if n, err := jp.ParseInt(token("count")); n != 42 || err != nil {
		t.Errorf("parsed count = %d, %v", n, err)
	}
	if ok, err := jp.ParseBoolean(token("enabled")); !ok || err != nil {
		t.Errorf("parsed flag = %v, %v", ok, err)
	}
	if _, err := jp.ParseInt(token("oversize")); err != jp.OverflowIntegerError {
		t.Errorf("parsed oversize = %v", err)
	}
	if _, err := jp.ParseInt([]byte("4x")); err != jp.MalformedValueError {
		t.Errorf("malformed count = %v", err)
	}
	if _, err := jp.ParseBoolean([]byte("truex")); err != jp.MalformedValueError {
		t.Errorf("malformed flag = %v", err)
	}
}

// Verifies: STK-REQ-004
// STK-REQ-004:AC-1:acceptance
// STK-REQ-004:AC-2:acceptance
// STK-REQ-004:AC-3:acceptance
func TestIterateAndSelectEntries(t *testing.T) {
	doc := []byte(`{"rows":[3,1],"meta":{"tag":"a"},"empty":[],"blank":{}}`)
	var items []string
	onItem := func(v []byte, kind jp.ValueType, _ int, err error) {
		if err != nil || kind != jp.Number {
			t.Fatalf("item = %q, %v, %v", v, kind, err)
		}
		items = append(items, string(v))
	}
	for _, key := range []string{"rows", "empty"} {
		if _, err := jp.ArrayEach(doc, onItem, key); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(items, []string{"3", "1"}) {
		t.Fatalf("items = %v", items)
	}
	if _, err := jp.ArrayEach([]byte(`{"rows":[`), onItem, "rows"); err == nil {
		t.Fatal("accepted truncated array")
	}
	calls := 0
	onMember := func(key, v []byte, kind jp.ValueType, _ int) error {
		calls++
		if string(key) != "tag" || string(v) != "a" || kind != jp.String {
			t.Fatalf("member = %q, %q, %v", key, v, kind)
		}
		return nil
	}
	for _, key := range []string{"meta", "blank"} {
		if err := jp.ObjectEach(doc, onMember, key); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("member calls = %d", calls)
	}
	stop := errors.New("stop")
	if err := jp.ObjectEach(doc, func([]byte, []byte, jp.ValueType, int) error { return stop }, "meta"); err != stop {
		t.Errorf("callback error = %v", err)
	}
	if err := jp.ObjectEach([]byte(`{"meta":{`), onMember, "meta"); err == nil {
		t.Fatal("accepted truncated object")
	}
	var indexes []int
	paths := [][]string{{"rows", "[1]"}, {"rows", "[5]"}, {"rows", "[0]"}, {"rows", "[0]"}}
	jp.EachKey(doc, func(i int, value []byte, kind jp.ValueType, err error) {
		indexes = append(indexes, i)
		if i < 0 || i >= len(paths) || err != nil || kind != jp.Number || string(value) != []string{"1", "", "3", "3"}[i] {
			t.Fatalf("match %d = %q, %v, %v", i, value, kind, err)
		}
	}, paths...)
	if !reflect.DeepEqual(indexes, []int{2, 3, 0}) {
		t.Errorf("matched paths = %v", indexes)
	}
}

// Verifies: STK-REQ-005
// STK-REQ-005:AC-1:acceptance
// STK-REQ-005:AC-2:acceptance
func TestUpdateAndDeleteDocument(t *testing.T) {
	doc := []byte(`{"rows":[1,2],"keep":0,"a\\b":4}`)
	updated, err := jp.Set(doc, []byte("7"), "rows", "[0]")
	if err != nil {
		t.Fatal(err)
	}
	appended, err := jp.Set(updated, []byte("9"), "rows", "[99]")
	if err != nil || string(appended) != `{"rows":[7,2,9],"keep":0,"a\\b":4}` {
		t.Fatalf("updated = %s, %v", appended, err)
	}
	if _, err := jp.Set(doc, []byte("0")); err != jp.KeyPathNotFoundError {
		t.Fatalf("empty path = %v", err)
	}
	deleted := jp.Delete(appended, `a\b`)
	if string(deleted) != `{"rows":[7,2,9],"keep":0}` {
		t.Fatalf("deleted = %s", deleted)
	}
	for _, input := range []string{string(deleted), `{"a\\b":`} {
		if got := jp.Delete([]byte(input), `a\b`); string(got) != input {
			t.Errorf("delete changed %s to %s", input, got)
		}
	}
}

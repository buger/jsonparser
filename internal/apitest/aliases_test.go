package apitest

import (
	"errors"
	"reflect"
	"testing"

	jp "github.com/buger/jsonparser"
)

type arrayAliasObservation struct {
	value    string
	dataType jp.ValueType
	offset   int
	err      string
}

type objectAliasObservation struct {
	key      string
	value    string
	dataType jp.ValueType
	offset   int
}

type wildcardAliasObservation struct {
	index    int
	value    string
	dataType jp.ValueType
	offset   int
	err      string
}

func aliasErrorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Verifies: SYS-REQ-006 (array iteration alias)
// reqproof:proptest:skip parity test for a thin compatibility wrapper
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestEachArrayAlias(t *testing.T) {
	data := []byte(`{"payload":{"items":[1,"two",true,null]}}`)
	var original, alias []arrayAliasObservation

	_, originalErr := jp.ArrayEach(data, func(value []byte, dataType jp.ValueType, offset int, err error) {
		original = append(original, arrayAliasObservation{
			value:    string(value),
			dataType: dataType,
			offset:   offset,
			err:      aliasErrorString(err),
		})
	}, "payload", "items")
	if originalErr != nil {
		t.Fatalf("ArrayEach() error = %v, want nil", originalErr)
	}

	jp.EachArray(data, func(value []byte, dataType jp.ValueType, offset int, err error) {
		alias = append(alias, arrayAliasObservation{
			value:    string(value),
			dataType: dataType,
			offset:   offset,
			err:      aliasErrorString(err),
		})
	}, "payload", "items")

	if !reflect.DeepEqual(alias, wantAliasItems()) {
		t.Fatalf("unexpected items: %+v", alias)
	}
	if !reflect.DeepEqual(alias, original) {
		t.Fatalf("EachArray() observations = %#v, ArrayEach() observations = %#v", alias, original)
	}
}

// Verifies: SYS-REQ-007 (object iteration alias)
// reqproof:proptest:skip parity test for a thin compatibility wrapper
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func TestEachObjectAlias(t *testing.T) {
	data := []byte(`{"payload":{"first":1,"second":"two","third":true}}`)
	stop := errors.New("stop")
	var original, alias []objectAliasObservation

	originalErr := jp.ObjectEach(data, func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		original = append(original, objectAliasObservation{
			key:      string(key),
			value:    string(value),
			dataType: dataType,
			offset:   offset,
		})
		if len(original) == 2 {
			return stop
		}
		return nil
	}, "payload")

	aliasErr := jp.EachObject(data, func(key []byte, value []byte, dataType jp.ValueType, offset int) error {
		alias = append(alias, objectAliasObservation{
			key:      string(key),
			value:    string(value),
			dataType: dataType,
			offset:   offset,
		})
		if len(alias) == 2 {
			return stop
		}
		return nil
	}, "payload")

	if !errors.Is(aliasErr, originalErr) {
		t.Fatalf("EachObject() error = %v, ObjectEach() error = %v", aliasErr, originalErr)
	}
	if aliasErr != stop || len(alias) != 2 || alias[0].key != "first" || alias[0].value != "1" || alias[0].dataType != jp.Number || alias[1].key != "second" || alias[1].value != "two" || alias[1].dataType != jp.String {
		t.Fatalf("unexpected object entries %v, %v", alias, aliasErr)
	}
	if !reflect.DeepEqual(alias, original) {
		t.Fatalf("EachObject() observations = %#v, ObjectEach() observations = %#v", alias, original)
	}
}

// Verifies: SYS-REQ-006 (error-returning array iteration alias)
// reqproof:proptest:skip parity test for a thin compatibility wrapper
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=T, array_visitor_requests_stop=T => TRUE
func TestEachArrayErrAlias(t *testing.T) {
	data := []byte(`{"payload":{"items":[1,"two",true,null]}}`)
	stop := errors.New("stop")
	var original, alias []arrayAliasObservation

	originalCount, originalErr := jp.ArrayEachErr(data, func(value []byte, dataType jp.ValueType, offset int, err error) error {
		original = append(original, arrayAliasObservation{
			value:    string(value),
			dataType: dataType,
			offset:   offset,
			err:      aliasErrorString(err),
		})
		if len(original) == 3 {
			return stop
		}
		return nil
	}, "payload", "items")

	aliasCount, aliasErr := jp.EachArrayErr(data, func(value []byte, dataType jp.ValueType, offset int, err error) error {
		alias = append(alias, arrayAliasObservation{
			value:    string(value),
			dataType: dataType,
			offset:   offset,
			err:      aliasErrorString(err),
		})
		if len(alias) == 3 {
			return stop
		}
		return nil
	}, "payload", "items")

	if aliasCount != originalCount {
		t.Fatalf("EachArrayErr() count = %d, ArrayEachErr() count = %d", aliasCount, originalCount)
	}
	if !errors.Is(aliasErr, originalErr) {
		t.Fatalf("EachArrayErr() error = %v, ArrayEachErr() error = %v", aliasErr, originalErr)
	}
	if aliasErr != stop || aliasCount != 3 || !reflect.DeepEqual(alias, wantAliasItems()[:3]) {
		t.Fatalf("stopped after %d: %+v, %v", aliasCount, alias, aliasErr)
	}
	if !reflect.DeepEqual(alias, original) {
		t.Fatalf("EachArrayErr() observations = %#v, ArrayEachErr() observations = %#v", alias, original)
	}
}

// Verifies: SYS-REQ-113 (wildcard array iteration alias)
// reqproof:proptest:skip parity test for a thin compatibility wrapper
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestEachArrayWildcardAlias(t *testing.T) {
	data := []byte(`{"payload":{"items":[1,"two",true,null]}}`)
	var original, alias []wildcardAliasObservation

	originalCount, originalErr := jp.ArrayEachWildcard(data, func(index int, value []byte, dataType jp.ValueType, offset int, err error) error {
		original = append(original, wildcardAliasObservation{
			index:    index,
			value:    string(value),
			dataType: dataType,
			offset:   offset,
			err:      aliasErrorString(err),
		})
		return nil
	}, "payload", "items", "[*]")

	aliasCount, aliasErr := jp.EachArrayWildcard(data, func(index int, value []byte, dataType jp.ValueType, offset int, err error) error {
		alias = append(alias, wildcardAliasObservation{
			index:    index,
			value:    string(value),
			dataType: dataType,
			offset:   offset,
			err:      aliasErrorString(err),
		})
		return nil
	}, "payload", "items", "[*]")

	if aliasCount != originalCount {
		t.Fatalf("EachArrayWildcard() count = %d, ArrayEachWildcard() count = %d", aliasCount, originalCount)
	}
	if !errors.Is(aliasErr, originalErr) {
		t.Fatalf("EachArrayWildcard() error = %v, ArrayEachWildcard() error = %v", aliasErr, originalErr)
	}
	if aliasErr != nil || aliasCount != 4 || len(alias) != 4 {
		t.Fatalf("wildcard callbacks: %+v, count %d, %v", alias, aliasCount, aliasErr)
	}
	for i, want := range wantAliasItems() {
		got := alias[i]
		if got.index != i || got.value != want.value || got.dataType != want.dataType || got.err != "" {
			t.Fatalf("wildcard callback %d: %+v", i, got)
		}
	}
	if !reflect.DeepEqual(alias, original) {
		t.Fatalf("EachArrayWildcard() observations = %#v, ArrayEachWildcard() observations = %#v", alias, original)
	}
}

// The string offset is two bytes past its opening quote.
func wantAliasItems() []arrayAliasObservation {
	const start = len(`{"payload":{"items":[`)
	return []arrayAliasObservation{
		{"1", jp.Number, start, ""},
		{"two", jp.String, start + len("1,") + 2, ""},
		{"true", jp.Boolean, start + len(`1,"two",`), ""},
		{"null", jp.Null, start + len(`1,"two",true,`), ""},
	}
}

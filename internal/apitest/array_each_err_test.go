package apitest

import (
	"errors"
	"io"
	"reflect"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-006 (ArrayEach)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestArrayEachErr(t *testing.T) {
	t.Run("normal iteration", func(t *testing.T) {
		var values []string
		count, err := jp.ArrayEachErr([]byte(`[1, "two", true, null]`), func(value []byte, dataType jp.ValueType, offset int, err error) error {
			wantOffsets := [...]int{1, 6, 11, 17}
			wantTypes := [...]jp.ValueType{jp.Number, jp.String, jp.Boolean, jp.Null}
			i := len(values)
			if i >= len(wantOffsets) || offset != wantOffsets[i] || dataType != wantTypes[i] {
				t.Fatalf("element %d = %v at %d", i, dataType, offset)
			}
			if err != nil {
				t.Fatalf("callback error = %v, want nil", err)
			}
			values = append(values, string(value))
			return nil
		})

		if err != nil {
			t.Fatalf("ArrayEachErr() error = %v, want nil", err)
		}
		if count != 4 {
			t.Fatalf("ArrayEachErr() count = %d, want 4", count)
		}
		if want := []string{"1", "two", "true", "null"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("ArrayEachErr() values = %q, want %q", values, want)
		}
	})

	t.Run("callback error stops iteration", func(t *testing.T) {
		wantErr := errors.New("stop after third element")
		var values []string
		count, err := jp.ArrayEachErr([]byte(`[1, 2, 3, 4, 5]`), func(value []byte, dataType jp.ValueType, offset int, err error) error {
			values = append(values, string(value))
			if len(values) == 3 {
				return wantErr
			}
			return nil
		})

		if !errors.Is(err, wantErr) {
			t.Fatalf("ArrayEachErr() error = %v, want %v", err, wantErr)
		}
		if count != 3 {
			t.Fatalf("ArrayEachErr() count = %d, want 3", count)
		}
		if want := []string{"1", "2", "3"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("ArrayEachErr() values = %q, want %q", values, want)
		}
	})

	t.Run("io EOF stops gracefully", func(t *testing.T) {
		var values []string
		count, err := jp.ArrayEachErr([]byte(`[1, 2, 3, 4]`), func(value []byte, dataType jp.ValueType, offset int, err error) error {
			values = append(values, string(value))
			if len(values) == 2 {
				return io.EOF
			}
			return nil
		})

		if err != nil {
			t.Fatalf("ArrayEachErr() error = %v, want nil", err)
		}
		if count != 2 {
			t.Fatalf("ArrayEachErr() count = %d, want 2", count)
		}
		if want := []string{"1", "2"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("ArrayEachErr() values = %q, want %q", values, want)
		}
	})

	t.Run("empty array", func(t *testing.T) {
		count, err := jp.ArrayEachErr([]byte(`[]`), func(value []byte, dataType jp.ValueType, offset int, err error) error {
			t.Fatal("callback invoked for empty array")
			return nil
		})

		if err != nil {
			t.Fatalf("ArrayEachErr() error = %v, want nil", err)
		}
		if count != 0 {
			t.Fatalf("ArrayEachErr() count = %d, want 0", count)
		}
	})

	t.Run("nested key path", func(t *testing.T) {
		data := []byte(`{"outer":{"items":["first","second","third"]}}`)
		var values []string
		count, err := jp.ArrayEachErr(data, func(value []byte, dataType jp.ValueType, offset int, err error) error {
			values = append(values, string(value))
			return nil
		}, "outer", "items")

		if err != nil {
			t.Fatalf("ArrayEachErr() error = %v, want nil", err)
		}
		if count != 3 {
			t.Fatalf("ArrayEachErr() count = %d, want 3", count)
		}
		if want := []string{"first", "second", "third"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("ArrayEachErr() values = %q, want %q", values, want)
		}
	})

	t.Run("parser error is passed to callback", func(t *testing.T) {
		var callbackErr error
		count, err := jp.ArrayEachErr([]byte(`[1, nope, 3]`), func(value []byte, dataType jp.ValueType, offset int, err error) error {
			if err != nil {
				callbackErr = err
				return err
			}
			return nil
		})

		if callbackErr == nil {
			t.Fatal("callback did not receive malformed element error")
		}
		if err != callbackErr {
			t.Fatalf("ArrayEachErr() error = %v, want callback error %v", err, callbackErr)
		}
		if count != 2 {
			t.Fatalf("ArrayEachErr() count = %d, want 2", count)
		}
	})
}

// Verifies: SYS-REQ-008 (EachKey)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyErr(t *testing.T) {
	t.Run("normal iteration", func(t *testing.T) {
		data := []byte(`{"first":1,"nested":{"second":"two"},"third":true}`)
		paths := [][]string{{"first"}, {"nested", "second"}, {"third"}, {"missing"}}
		var indices []int
		var values []string

		err := jp.EachKeyErr(data, func(idx int, value []byte, vt jp.ValueType, err error) error {
			indices = append(indices, idx)
			values = append(values, string(value))
			return nil
		}, paths...)

		if err != nil {
			t.Fatalf("EachKeyErr() error = %v, want nil", err)
		}
		if want := []int{0, 1, 2}; !reflect.DeepEqual(indices, want) {
			t.Fatalf("EachKeyErr() indices = %v, want %v", indices, want)
		}
		if want := []string{"1", "two", "true"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("EachKeyErr() values = %q, want %q", values, want)
		}
	})

	t.Run("callback error stops iteration", func(t *testing.T) {
		wantErr := errors.New("stop after second key")
		data := []byte(`{"first":1,"second":2,"third":3}`)
		paths := [][]string{{"first"}, {"second"}, {"third"}}
		var calls int

		err := jp.EachKeyErr(data, func(idx int, value []byte, vt jp.ValueType, err error) error {
			calls++
			if calls == 2 {
				return wantErr
			}
			return nil
		}, paths...)

		if !errors.Is(err, wantErr) {
			t.Fatalf("EachKeyErr() error = %v, want %v", err, wantErr)
		}
		if calls != 2 {
			t.Fatalf("EachKeyErr() callbacks = %d, want 2", calls)
		}
	})

	t.Run("io EOF stops gracefully", func(t *testing.T) {
		data := []byte(`{"first":1,"second":2}`)
		paths := [][]string{{"first"}, {"second"}}
		var calls int

		err := jp.EachKeyErr(data, func(idx int, value []byte, vt jp.ValueType, err error) error {
			calls++
			return io.EOF
		}, paths...)

		if err != nil {
			t.Fatalf("EachKeyErr() error = %v, want nil", err)
		}
		if calls != 1 {
			t.Fatalf("EachKeyErr() callbacks = %d, want 1", calls)
		}
	})

	t.Run("stops within array path iteration", func(t *testing.T) {
		wantErr := errors.New("stop in array")
		data := []byte(`{"items":[{"id":1},{"id":2}],"after":3}`)
		paths := [][]string{{"items", "[0]", "id"}, {"items", "[1]", "id"}, {"after"}}
		var indices []int

		err := jp.EachKeyErr(data, func(idx int, value []byte, vt jp.ValueType, err error) error {
			indices = append(indices, idx)
			return wantErr
		}, paths...)

		if !errors.Is(err, wantErr) {
			t.Fatalf("EachKeyErr() error = %v, want %v", err, wantErr)
		}
		if want := []int{0}; !reflect.DeepEqual(indices, want) {
			t.Fatalf("EachKeyErr() indices = %v, want %v", indices, want)
		}
	})

	t.Run("parser error is passed to callback", func(t *testing.T) {
		var callbackErr error
		err := jp.EachKeyErr([]byte(`{"broken":nope}`), func(idx int, value []byte, vt jp.ValueType, err error) error {
			callbackErr = err
			return err
		}, []string{"broken"})

		if callbackErr == nil {
			t.Fatal("callback did not receive malformed value error")
		}
		if err != callbackErr {
			t.Fatalf("EachKeyErr() error = %v, want callback error %v", err, callbackErr)
		}
	})
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=F, array_callback_receives_elements_in_order=F, array_callback_offsets_locate_values=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE [no-action: wrong target gives zero callbacks]
func TestMCDC_SYS_REQ_006_WrongType(t *testing.T) {
	n, e := jp.ArrayEachErr([]byte("false"), func([]byte, jp.ValueType, int, error) error { t.Fatal("not an array"); return nil })
	if n != 0 || e != jp.MalformedArrayError {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_receives_elements_in_order=F, array_callback_offsets_locate_values=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => FALSE
func TestMCDC_SYS_REQ_006_SingleEmptyBody(t *testing.T) {
	calls := 0
	_, e := jp.ArrayEach([]byte(`[""]`), func(v []byte, k jp.ValueType, offset int, e error) {
		calls++
		if offset != 3 || len(v) != 0 || cap(v) != 0 || k != jp.String || e != nil {
			t.Fatal(v, k, e)
		}
	})
	if e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_receives_elements_in_order=T, array_callback_offsets_locate_values=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
func TestMCDC_SYS_REQ_006_AllValues(t *testing.T) {
	var got string
	n, e := jp.EachArrayErr([]byte(`[2,1,3]`), func(v []byte, k jp.ValueType, offset int, e error) error {
		if offset != 1+2*len(got) || k != jp.Number || len(v) != cap(v) || e != nil {
			t.Fatal(k, e)
		}
		got += string(v)
		return nil
	})
	if got != "213" || e != nil || n != 3 {
		t.Fatal(got, n, e)
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_receives_elements_in_order=T, array_callback_offsets_locate_values=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=T => FALSE
func TestMCDC_SYS_REQ_006_RejectExtraCallbacks(t *testing.T) {
	stop := errors.New("cancel")
	calls := 0
	n, e := jp.ArrayEachErr([]byte(`[1,2,3]`), func(v []byte, _ jp.ValueType, offset int, _ error) error {
		calls++
		if offset != 1 || string(v) != "1" {
			t.Fatal(v)
		}
		return stop
	})
	if e != stop || n != 1 || calls != 1 {
		t.Fatal(n, e, calls)
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_receives_elements_in_order=T, array_callback_offsets_locate_values=T, array_stop_count_and_error_correct=T, array_visitor_requests_stop=T => TRUE
func TestMCDC_SYS_REQ_006_LastElementEOF(t *testing.T) {
	calls := 0
	n, e := jp.EachArrayErr([]byte(`[true,false]`), func(v []byte, _ jp.ValueType, offset int, _ error) error {
		if offset != 1+5*calls {
			t.Fatalf("offset %d at %d", offset, calls)
		}
		calls++
		if string(v) == "false" {
			return io.EOF
		}
		return nil
	})
	if e != nil || n != 2 || calls != 2 {
		t.Fatal(n, e, calls)
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=T, addressed_array_is_well_formed=T, array_callback_receives_elements_in_order=F, array_callback_offsets_locate_values=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE [no-action: empty array gives zero callbacks]
func TestMCDC_SYS_REQ_006_NoValues(t *testing.T) {
	n, e := jp.ArrayEachErr([]byte(" [ ]"), func([]byte, jp.ValueType, int, error) error { t.Fatal("empty array"); return nil })
	if n != 0 || e != nil {
		t.Fatal(n, e)
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_receives_elements_in_order=T, array_callback_offsets_locate_values=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => FALSE
func TestMCDC_SYS_REQ_006_OffsetWithoutReordering(t *testing.T) {
	// A callback can deliver the expected bytes in order even when the
	// offset points at the wrong occurrence. Check both identical values.
	data := []byte(`["x", "x"]`)
	for _, stopOnError := range []bool{false, true} {
		calls := 0
		check := func(v []byte, k jp.ValueType, offset int, err error) {
			want := 3 + 5*calls
			if calls >= 2 || err != nil || k != jp.String || string(v) != "x" || offset != want || &v[0] != &data[want-1] {
				t.Fatalf("callback %d: %q %v at %d, err %v", calls, v, k, offset, err)
			}
			calls++
		}
		var err error
		if stopOnError {
			var count int
			count, err = jp.ArrayEachErr(data, func(v []byte, k jp.ValueType, offset int, e error) error { check(v, k, offset, e); return nil })
			if count != 2 {
				t.Fatalf("count %d", count)
			}
		} else {
			_, err = jp.ArrayEach(data, check)
		}
		if err != nil || calls != 2 {
			t.Fatal(err, calls)
		}
	}
}

// Verifies: SYS-REQ-006
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=F, array_callback_receives_elements_in_order=F, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => FALSE
func TestMCDC_SYS_REQ_006_RejectReorderedPositions(t *testing.T) {
	data := []byte(`["a",12]`)
	type item struct {
		raw    []byte
		kind   jp.ValueType
		offset int
	}
	located := func(v item) bool {
		start := v.offset
		if v.kind == jp.String {
			start--
		}
		return len(v.raw) > 0 && start >= 0 && start <= len(data)-len(v.raw) && &v.raw[0] == &data[start]
	}
	for _, stoppable := range []bool{false, true} {
		var got []item
		record := func(v []byte, k jp.ValueType, off int, e error) {
			if e != nil {
				t.Fatal(e)
			}
			got = append(got, item{v, k, off})
		}
		var err error
		if stoppable {
			_, err = jp.ArrayEachErr(data, func(v []byte, k jp.ValueType, off int, e error) error {
				record(v, k, off, e)
				return nil
			})
		} else {
			_, err = jp.ArrayEach(data, record)
		}
		if err != nil || len(got) != 2 {
			t.Fatal(err, got)
		}
		check := func(a, b item, wantOrder, wantPositions bool) {
			t.Helper()
			order := a.kind == jp.String && string(a.raw) == "a" && b.kind == jp.Number && string(b.raw) == "12"
			positions := located(a) && located(b)
			if order != wantOrder || positions != wantPositions {
				t.Fatalf("stoppable=%t: %+v %+v: order=%t, positions=%t; want %t, %t", stoppable, a, b, order, positions, wantOrder, wantPositions)
			}
		}
		a, b := got[0], got[1]
		check(a, b, true, true)
		// Whole records retain their origins even when delivered out of order.
		check(b, a, false, true)
		a.offset, b.offset = b.offset, a.offset
		check(a, b, true, false)
		check(b, a, false, false)
	}
}

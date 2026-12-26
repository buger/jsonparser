package jsonparser

import (
	"fmt"
	"strings"
	"testing"
)

var testPaths = [][]string{
	[]string{"test"},
	[]string{"these"},
	[]string{"keys"},
	[]string{"please"},
}

// Test helper for SYS-REQ-008.
func testIter(data []byte) (err error) {
	EachKey(data, func(idx int, value []byte, vt ValueType, iterErr error) {
		if iterErr != nil {
			err = fmt.Errorf("Error parsing json: %s", iterErr.Error())
		}
	}, testPaths...)
	return err
}

// Verifies: SYS-REQ-001 [malformed]
// MCDC SYS-REQ-001: N/A
// Verifies: SYS-REQ-008 [malformed]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestPanickingErrors(t *testing.T) {
	if err := testIter([]byte(`{"test":`)); err == nil {
		t.Error("Expected error...")
	}

	if err := testIter([]byte(`{"test":0}some":[{"these":[{"keys":"some"}]}]}some"}]}],"please":"some"}`)); err == nil {
		t.Error("Expected error...")
	}

	if _, _, _, err := Get([]byte(`{"test":`), "test"); err == nil {
		t.Error("Expected error...")
	}

	if _, _, _, err := Get([]byte(`{"some":0}some":[{"some":[{"some":"some"}]}]}some"}]}],"some":"some"}`), "x"); err == nil {
		t.Error("Expected error...")
	}
	calls := 0
	EachKey([]byte(`{"test":bad}`), func(i int, v []byte, k ValueType, e error) {
		calls++
		if e != UnknownValueTypeError || v != nil {
			t.Fatalf("selected token error: %d, %q, %v, %v", i, v, k, e)
		}
	}, []string{"test"})
	if calls != 1 {
		t.Fatalf("selected token produced %d callbacks", calls)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=F, multipath_value_scan_failed=F => TRUE
func TestEachKeyNoRequests(t *testing.T) {
	called := false
	EachKey([]byte(`{"a":1}`), func(idx int, value []byte, vt ValueType, err error) {
		called = true
	})
	if called {
		t.Fatal("EachKey should not invoke the callback when no paths are requested")
	}
}

// check having a very deep key depth
// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestKeyDepth(t *testing.T) {
	var sb strings.Builder
	var keys []string
	//build data
	sb.WriteString("{")
	for i := 0; i < 128; i++ {
		fmt.Fprintf(&sb, `"key%d": %dx,`, i, i)
		keys = append(keys, fmt.Sprintf("key%d", i))
	}
	sb.WriteString("}")

	data := []byte(sb.String())
	EachKey(data, func(offset int, value []byte, dt ValueType, err error) {
		return
	}, keys)
	doc := "7"
	for i := len(keys) - 1; i >= 0; i-- {
		doc = `{"` + keys[i] + `":` + doc + "}"
	}
	assertMatchedAndMissing(t, []byte(doc), keys, []string{"other"}, "7")
}

// check having a bunch of keys in a call to EachKey
// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestKeyCount(t *testing.T) {
	var sb strings.Builder
	var keys [][]string
	//build data
	sb.WriteString("{")
	for i := 0; i < 128; i++ {
		fmt.Fprintf(&sb, `"key%d":"%d"`, i, i)
		if i < 127 {
			sb.WriteString(",")
		}
		keys = append(keys, []string{fmt.Sprintf("key%d", i)})
	}
	sb.WriteString("}")

	data := []byte(sb.String())
	seen := make([]bool, len(keys))
	EachKey(data, func(idx int, value []byte, k ValueType, e error) {
		if idx < 0 || idx >= len(keys) || seen[idx] || e != nil || k != String || string(value) != fmt.Sprint(idx) {
			t.Fatalf("request %d: %q, %v, %v", idx, value, k, e)
		}
		seen[idx] = true
	}, append(keys, []string{"missing"})...)
	for idx, ok := range seen {
		if !ok {
			t.Fatalf("request %d missed", idx)
		}
	}
}

// try pulling lots of keys out of a big array
// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestKeyDepthArray(t *testing.T) {
	var sb strings.Builder
	var keys []string
	//build data
	sb.WriteString("[")
	for i := 0; i < 128; i++ {
		fmt.Fprintf(&sb, `{"key": %d},`, i)
		keys = append(keys, fmt.Sprintf("[%d].key", i))
	}
	sb.WriteString("]")

	data := []byte(sb.String())
	EachKey(data, func(offset int, value []byte, dt ValueType, err error) {
		return
	}, keys)
	for i := range keys {
		keys[i] = "[0]"
	}
	doc := strings.Repeat("[", len(keys)) + "7" + strings.Repeat("]", len(keys))
	assertMatchedAndMissing(t, []byte(doc), keys, []string{"[1]"}, "7")
}

// check having a bunch of keys
// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestKeyCountArray(t *testing.T) {
	var sb strings.Builder
	var keys [][]string
	//build data
	sb.WriteString("[")
	for i := 0; i < 128; i++ {
		fmt.Fprintf(&sb, `{"key":"%d"}`, i)
		if i < 127 {
			sb.WriteString(",")
		}
		keys = append(keys, []string{fmt.Sprintf("[%d]", i), "key"})
	}
	sb.WriteString("]")

	data := []byte(sb.String())
	seen := make([]bool, len(keys))
	EachKey(data, func(idx int, value []byte, k ValueType, e error) {
		if idx < 0 || idx >= len(keys) || seen[idx] || e != nil || k != String || string(value) != fmt.Sprint(idx) {
			t.Fatalf("request %d: %q, %v, %v", idx, value, k, e)
		}
		seen[idx] = true
	}, append(keys, []string{"missing"})...)
	for idx, ok := range seen {
		if !ok {
			t.Fatalf("request %d missed", idx)
		}
	}
}

// check having a bunch of keys in a super deep array
// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyArray(t *testing.T) {
	var sb strings.Builder
	var keys [][]string
	//build data
	sb.WriteString(`[`)
	for i := 0; i < 127; i++ {
		fmt.Fprintf(&sb, `%d`, i)
		if i < 127 {
			sb.WriteString(",")
		}
		if i < 32 {
			keys = append(keys, []string{fmt.Sprintf("[%d]", 128+i)})
		}
	}
	sb.WriteString(`]`)

	data := []byte(sb.String())
	EachKey(data, func(offset int, value []byte, dt ValueType, err error) {
		return
	}, keys...)
	complete := []byte(strings.TrimSuffix(sb.String(), ",]") + "]")
	paths := append(keys, []string{"[126]"})
	count := 0
	EachKey(complete, func(i int, v []byte, k ValueType, e error) {
		count++
		if i != len(keys) || string(v) != "126" || k != Number || e != nil {
			t.Errorf("last element: %d, %s, %v, %v", i, v, k, e)
		}
	}, paths...)
	if count != 1 {
		t.Fatalf("expected only the final requested match, got %d", count)
	}
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestLargeArray(t *testing.T) {
	var sb strings.Builder
	//build data
	sb.WriteString(`[`)
	for i := 0; i < 127; i++ {
		fmt.Fprintf(&sb, `%d`, i)
		if i < 127 {
			sb.WriteString(",")
		}
	}
	sb.WriteString(`]`)
	keys := [][]string{[]string{`[1]`}}

	data := []byte(sb.String())
	EachKey(data, func(offset int, value []byte, dt ValueType, err error) {
		return
	}, keys...)
	complete := []byte(strings.TrimSuffix(sb.String(), ",]") + "]")
	assertMatchedAndMissing(t, complete, keys[0], []string{"[127]"}, "1")
}

// Verifies: SYS-REQ-008 [boundary]
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestArrayOutOfBounds(t *testing.T) {
	var sb strings.Builder
	//build data
	sb.WriteString(`[`)
	for i := 0; i < 61; i++ {
		fmt.Fprintf(&sb, `%d`, i)
		if i < 61 {
			sb.WriteString(",")
		}
	}
	sb.WriteString(`]`)
	keys := [][]string{[]string{`[128]`}}

	data := []byte(sb.String())
	EachKey(data, func(offset int, value []byte, dt ValueType, err error) {
		return
	}, keys...)
	complete := []byte(strings.TrimSuffix(sb.String(), ",]") + "]")
	assertMatchedAndMissing(t, complete, []string{"[60]"}, keys[0], "60")
}

// The absent request comes first, so the matching callback must retain index one.
func assertMatchedAndMissing(t *testing.T, data []byte, path, missing []string, want string) {
	t.Helper()
	calls := 0
	EachKey(data, func(i int, v []byte, k ValueType, e error) {
		calls++
		if i != 1 || string(v) != want || k != Number || e != nil {
			t.Fatalf("lookup %q: %d, %q, %v, %v", path, i, v, k, e)
		}
	}, missing, path)
	if calls != 1 {
		t.Fatalf("%q got %d callbacks", path, calls)
	}
}

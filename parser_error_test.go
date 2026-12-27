package jsonparser

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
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

// Verifies: SYS-REQ-004, SYS-REQ-005, SYS-REQ-013, SYS-REQ-020, SYS-REQ-021, SYS-REQ-024, SYS-REQ-032 [property]
// SYS-REQ-004:nominal:nominal
// SYS-REQ-005:nominal:nominal
// SYS-REQ-013:nominal:nominal
// reqproof:proptest parser.Get, parser.GetFloat, parser.ParseFloat, parser.GetBoolean, parser.ObjectEach
// MCDC SYS-REQ-004: addressed_value_is_number=T, raw_number_token_is_float_parseable=T, returns_getfloat_value=T => TRUE
// MCDC SYS-REQ-005: addressed_value_is_boolean=T, raw_boolean_token_is_well_formed=T, returns_getboolean_value=T => TRUE
// MCDC SYS-REQ-013: float_token_overflows=F, raw_float_token_is_well_formed=T, returns_parsefloat_value=T => TRUE
// MCDC SYS-REQ-020: path_segment_is_object_key=T, returns_value_from_current_scope_object_key=T, segment_is_evaluated_at_current_scope=T => TRUE
// MCDC SYS-REQ-021: array_index_is_in_bounds=T, array_index_segment_is_valid=T, path_segment_is_array_index=T, returns_value_from_in_bounds_array_index=T => TRUE
// MCDC SYS-REQ-024: decoded_path_segment_matches_escaped_key=T, escaped_json_object_key_is_present=T, returns_value_from_decoded_escaped_key=T => TRUE
// MCDC SYS-REQ-032: addressed_object_is_well_formed=T, object_callback_error_is_returned=T, object_callback_returns_error=T => TRUE
func TestNominalPathValuesAndCallbackStops(t *testing.T) {
	stop := errors.New("selected member reached")
	r := newRNG(jsonSeed + 61)
	for i := 0; i < 1024; i++ {
		// Use exact binary fractions so no tolerance can hide a wrong read.
		number := float64(r.Intn(200000)-100000) + 0.5
		token := strconv.FormatFloat(number, 'f', 1, 64)
		flag := i%2 == 0
		name := []string{"x\ny", `x\ny`, `"quoted"`, "雪\t"}[(i/2)%4]
		key, _ := json.Marshal(name)
		index := (i / 8) % 3
		items := make([]string, 3)
		for j := range items {
			items[j] = fmt.Sprintf(`{"n":0,"flag":%t,"tail":-1}`, !flag)
		}
		items[index] = fmt.Sprintf(`{"n":%s,"flag":%t,"tail":7}`, token, flag)
		// Both surrounding objects contain plausible matches at the wrong depth.
		doc := []byte(fmt.Sprintf(`{"n":2,%s:[%s,%s,%s],"flag":%t}`, key, items[0], items[1], items[2], !flag))
		slot := fmt.Sprintf("[%d]", index)
		if got, typ, _, err := Get(doc, name, slot, "n"); err != nil || typ != Number || string(got) != token {
			t.Fatalf("case %d Get = %q, %v, %v, want %s", i, got, typ, err, token)
		}
		if got, err := ParseFloat([]byte(token)); err != nil || got != number {
			t.Fatalf("case %d ParseFloat(%s) = %g, %v, want %g", i, token, got, err, number)
		}
		if got, err := GetFloat(doc, name, slot, "n"); err != nil || got != number {
			t.Fatalf("case %d GetFloat = %g, %v, want %g", i, got, err, number)
		}
		if got, err := GetBoolean(doc, name, slot, "flag"); err != nil || got != flag {
			t.Fatalf("case %d GetBoolean = %t, %v, want %t", i, got, err, flag)
		}

		names := []string{"n", "flag", "tail"}
		values := []string{token, strconv.FormatBool(flag), "7"}
		types := []ValueType{Number, Boolean, Number}
		limit := 1 + (i/24)%3
		count := 0
		err := ObjectEach(doc, func(k, v []byte, typ ValueType, _ int) error {
			if count >= limit || string(k) != names[count] || string(v) != values[count] || typ != types[count] {
				t.Fatalf("case %d unexpected callback %d for %q = %q (%v)", i, count, k, v, typ)
			}
			count++
			if count == limit {
				return stop
			}
			return nil
		}, name, slot)
		if err != stop || count != limit {
			t.Fatalf("case %d ObjectEach called %d times and returned %v, want %d and stop", i, count, err, limit)
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-007, SYS-REQ-115 [property]
// reqproof:proptest config.Get, config.GetString, config.Set, config.Delete
// reqproof:proptest config.ArrayEach, config.ObjectEach, parser.arrayEachConfig, parser.objectEachConfig, aliases.EachArray, aliases.EachObject
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=F, array_visitor_requests_stop=F => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
// MCDC SYS-REQ-115: config_lenient_modes_are_opt_in_and_default_remains_strict=T, string_extension_is_rejected=F, string_extension_permitted=T => TRUE
func TestPropertyConfigAndTraversal(t *testing.T) {
	r := newRNG(jsonSeed + 59)
	for i := 0; i < 1024; i++ {
		n := strconv.Itoa(r.Intn(100000))
		key := "k" + strconv.Itoa(i)
		for mode, cfg := range []Config{DefaultConfig, Lenient} {
			lenient := mode == 1
			quote, body := `"`, `x\n`+n
			if lenient {
				quote, body = "'", `\x\n`+n
			}
			name := quote + key + quote
			array := "[" + n + ",0]"
			tail := quote + "a" + quote + ":" + array + "}"
			doc := []byte("{" + name + ":" + quote + body + quote + "," + tail)
			if lenient {
				if _, err := DefaultConfig.GetString(doc, key); err == nil {
					t.Fatalf("default parser accepted single quotes and an unknown escape in %s", doc)
				}
			}
			raw, kind, _, err := cfg.Get(doc, key)
			if err != nil || kind != String || string(raw) != body {
				t.Fatalf("Get(%s) = %q, %v, %v", doc, raw, kind, err)
			}
			if got, err := cfg.GetString(doc, key); err != nil || got != "x\n"+n {
				t.Fatalf("GetString(%s) = %q, %v", doc, got, err)
			}
			if got, err := cfg.Set(doc, []byte("false"), key); err != nil || string(got) != "{"+name+":false,"+tail {
				t.Fatalf("Set(%s) = %s, %v", doc, got, err)
			}
			if got := cfg.Delete(doc, key); string(got) != "{"+tail {
				t.Fatalf("Delete(%s) = %s", doc, got)
			}
			count := 0
			visit := func(value []byte, kind ValueType, off int, err error) {
				wantOff := len(doc) - len(array)
				if count == 1 {
					wantOff += len(n) + 1
				}
				if off != wantOff {
					t.Fatalf("element %d offset %d, want %d", count, off, wantOff)
				}
				if err != nil || count >= 2 || kind != Number || string(value) != []string{n, "0"}[count] {
					t.Fatalf("array element %d in %s = %q, %v, %v", count, doc, value, kind, err)
				}
				count++
			}
			if _, err := cfg.ArrayEach(doc, visit, "a"); err != nil || count != 2 {
				t.Fatalf("ArrayEach(%s) called %d times, %v", doc, count, err)
			}
			count = 0
			member := func(k, value []byte, kind ValueType, _ int) error {
				if len(k) != cap(k) || len(value) != cap(value) || count >= 2 || string(k) != []string{key, "a"}[count] ||
					kind != []ValueType{String, Array}[count] || string(value) != []string{body, array}[count] {
					t.Fatalf("object member %d in %s = %q, %q, %v", count, doc, k, value, kind)
				}
				count++
				return nil
			}
			if err := cfg.ObjectEach(doc, member); err != nil || count != 2 {
				t.Fatalf("ObjectEach(%s) called %d times, %v", doc, count, err)
			}
			if !lenient {
				count = 0
				EachArray(doc, visit, "a")
				if count != 2 {
					t.Fatalf("EachArray(%s) called %d times", doc, count)
				}
				count = 0
				if err := EachObject(doc, member); err != nil || count != 2 {
					t.Fatalf("EachObject(%s) called %d times, %v", doc, count, err)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-008, SYS-REQ-113 [property]
// reqproof:proptest aliases.EachArrayErr, parser.ArrayEachErr, parser.arrayEachErr, aliases.EachArrayWildcard, wildcard.ArrayEachWildcard
// reqproof:proptest eachkey.EachKeyErr, parser.hasArrayPath
// MCDC SYS-REQ-006: addressed_array_is_empty=F, addressed_array_is_well_formed=T, array_callback_offsets_locate_values=T, array_callback_receives_elements_in_order=T, array_stop_count_and_error_correct=T, array_visitor_requests_stop=T => TRUE
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestPropertyCallbackStops(t *testing.T) {
	r := newRNG(jsonSeed + 60)
	stop := errors.New("stop")
	for i := 0; i < 1024; i++ {
		items := make([]int, 1+r.Intn(10))
		paths := make([][]string, len(items))
		for j := range items {
			items[j] = r.Intn(100000)
			paths[j] = []string{"a", fmt.Sprintf("[%d]", j)}
		}
		raw, _ := json.Marshal(map[string][]int{"a": items})
		limit := 1 + r.Intn(len(items))
		signal, wantErr := stop, stop
		if i%2 == 0 {
			signal, wantErr = io.EOF, nil
		}
		seen := 0
		visit := func(idx int, value []byte, kind ValueType, err error) error {
			if idx != seen || seen >= limit || kind != Number || string(value) != strconv.Itoa(items[seen]) || err != nil {
				t.Fatalf("visit %d on %s = %d, %q, %v, %v", seen, raw, idx, value, kind, err)
			}
			seen++
			if seen == limit {
				return signal
			}
			return nil
		}
		next := len(`{"a":[`)
		count, err := EachArrayErr(raw, func(value []byte, kind ValueType, off int, err error) error {
			if off != next {
				t.Fatalf("element %d offset %d, want %d", seen, off, next)
			}
			next += len(value) + 1
			return visit(seen, value, kind, err)
		}, "a")
		if err != wantErr || seen != limit || count != limit {
			t.Fatalf("EachArrayErr(%s) = count %d, visits %d, %v, want %d, %v", raw, count, seen, err, limit, wantErr)
		}
		seen = 0
		count, err = EachArrayWildcard(raw, func(idx int, value []byte, kind ValueType, _ int, err error) error {
			return visit(idx, value, kind, err)
		}, "a", "[*]")
		if err != wantErr || seen != limit || count != limit {
			t.Fatalf("EachArrayWildcard(%s) = count %d, visits %d, %v, want %d, %v", raw, count, seen, err, limit, wantErr)
		}
		seen = 0
		if err := EachKeyErr(raw, visit, paths...); err != wantErr || seen != limit {
			t.Fatalf("EachKeyErr(%s) = %d visits, %v, want %d, %v", raw, seen, err, limit, wantErr)
		}
	}
	// With no cancellation the scan reaches the final requested match.
	assertMatchedAndMissing(t, []byte(`{"a":[3]}`), []string{"a", "[0]"}, []string{"a", "[1]"}, "3")
}

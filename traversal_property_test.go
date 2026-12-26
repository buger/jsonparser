package jsonparser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-110, SYS-REQ-112 [property]
// reqproof:proptest append.Append, parser.GetArrayLen, parser.GetObjectLen, parser.containerStart, parser.scanContainerLen
// reqproof:proptest parser.isContainerWhitespace, parser.validContainerPrimitive, parser.validJSONNumber
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
// MCDC SYS-REQ-112: addressed_container_is_array_or_object=T, container_count_reports_error=F, returns_container_element_count=T => TRUE
func TestPropertyContainerSizesAndAppend(t *testing.T) {
	r := newRNG(jsonSeed + 58)
	for i := 0; i < 1024; i++ {
		items := make([]interface{}, r.Intn(12))
		obj := map[string]interface{}{"items": items}
		for j := range items {
			items[j] = oracleRandomJSONValue(r, 2)
			obj[fmt.Sprintf("k\t%d", j)] = items[j]
		}
		raw, _ := json.MarshalIndent(obj, "", "\t")
		if got, err := GetObjectLen(raw); err != nil || got != len(obj) {
			t.Fatalf("GetObjectLen(%s) = %d, %v, want %d", raw, got, err, len(obj))
		}
		if got, err := GetArrayLen(raw, "items"); err != nil || got != len(items) {
			t.Fatalf("GetArrayLen(%s) = %d, %v, want %d", raw, got, err, len(items))
		}
		// Exercise append and creation, including empty existing arrays.
		name := "items"
		if i%3 == 0 {
			name, items = "missing", nil
		}
		value := oracleRandomJSONValue(r, 1)
		token, _ := json.Marshal(value)
		obj[name] = append(items, value)
		want, _ := json.Marshal(obj) // "missing" sorts last, matching insertion order
		got, err := Append(raw, token, name)
		var compact bytes.Buffer
		if err != nil || json.Compact(&compact, got) != nil || !bytes.Equal(compact.Bytes(), want) {
			t.Fatalf("Append(%s, %s, %s) = %s, %v, want %s", raw, token, name, got, err, want)
		}

		if name == "items" {
			atEnd, e := Set(raw, token, name, fmt.Sprintf("[%d]", len(items)))
			compact.Reset()
			if e != nil || json.Compact(&compact, atEnd) != nil || !bytes.Equal(compact.Bytes(), want) {
				t.Fatalf("Set at length: %s, %v, want %s", atEnd, e, want)
			}
		}
		// Compare malformed and valid primitive spellings independently.
		digits := strconv.Itoa(r.Intn(10000) + 1)
		for _, s := range []string{digits, "-" + digits + ".1E+3", "0" + digits, digits + ".", digits + "e-"} {
			doc := []byte("[ \t" + s + "\r\n]")
			n, err := GetArrayLen(doc)
			if valid := json.Valid(doc); (valid && (err != nil || n != 1)) || (!valid && err != MalformedArrayError) {
				t.Fatalf("GetArrayLen(%q) = %d, %v, valid %v", doc, n, err, valid)
			}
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

package jsonparser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-114 [property]
// reqproof:proptest path_compiler.CompilePath, path_compiler.ParsePath, path_compiler.Parts, path_compiler.pathHintCap
// reqproof:proptest path_compiler.parseQuotedPathKey, path_compiler.parseBracketPathComponent
// reqproof:proptest path_compiler.Get, path_compiler.GetString, path_compiler.GetInt, path_compiler.Set, path_compiler.Delete, path_compiler.ArrayEach, path_compiler.EachKey
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-114: compiled_jsonpath_resolves_to_same_result_as_equivalent_key_path=T, invalid_path_fails_compilation=F, path_syntax_is_valid=T => TRUE
func TestPropertyCompiledPaths(t *testing.T) {
	r := newRNG(jsonSeed + 56)
	for i := 0; i < 1024; i++ {
		key := []string{"a.b", "[typescript]", "雪\t", `"\\`, strings.Repeat(".[", 32)}[i%5] + strconv.Itoa(i)
		quoted, _ := json.Marshal(key)
		index := r.Intn(8)
		bracket := fmt.Sprintf("[%d]", index)
		expr := "$." + string(quoted) + bracket
		// Many separators inside one quoted key must not reserve more
		// components than a path of the same byte length could contain.
		parts, err := ParsePath(expr)
		if err != nil || len(parts) != 2 || cap(parts) > len(expr)/2+1 {
			t.Fatalf("ParsePath(%q) = %q, capacity %d, %v", expr, parts, cap(parts), err)
		}
		p, err := CompilePath(expr)
		if err != nil || !reflect.DeepEqual(p.Parts(), []string{key, bracket}) {
			t.Fatalf("CompilePath(%q) = %q, %v", expr, p.Parts(), err)
		}
		p.Parts()[0] = "unexpected alias"
		if _, err := ParsePath(expr[:len(expr)-1]); err == nil {
			t.Fatalf("accepted unterminated path %q", expr[:len(expr)-1])
		}

		// Construct the prefix, addressed slot and suffix independently.
		prefix := "{" + string(quoted) + ":[" + strings.Repeat("null,", index)
		suffix := `,false],"z":2}`
		doc := []byte(prefix + string(quoted) + suffix)
		if direct, err := GetString(doc, key, bracket); err != nil || direct != key {
			t.Fatalf("direct read of %q = %q, %v", expr, direct, err)
		}
		if got, err := p.GetString(doc); err != nil || got != key {
			t.Fatalf("GetString(%q) = %q, %v, want %q", expr, got, err, key)
		}
		n := r.Int63()
		token := strconv.FormatInt(n, 10)
		updated, err := p.Set(doc, []byte(token))
		if err != nil || string(updated) != prefix+token+suffix {
			t.Fatalf("Set(%q) = %q, %v", expr, updated, err)
		}
		if got, err := p.GetInt(updated); err != nil || got != n {
			t.Fatalf("GetInt(%q) = %d, %v, want %d", expr, got, err, n)
		}
		if got, kind, off, err := p.Get(updated); err != nil || kind != Number ||
			string(got) != token || off != len(prefix)+len(token) {
			t.Fatalf("Get(%q) = %q, %v, %d, %v", expr, got, kind, off, err)
		}
		if got := p.Delete(doc); string(got) != prefix+suffix[1:] {
			t.Fatalf("Delete(%q) = %q, want %q", expr, got, prefix+suffix[1:])
		}
		seen := 0
		err = p.EachKey(updated, func(idx int, value []byte, kind ValueType, err error) {
			if idx != 0 || string(value) != token || kind != Number || err != nil {
				t.Fatalf("EachKey(%q) = %d, %q, %v, %v", expr, idx, value, kind, err)
			}
			seen++
		})
		if err != nil || seen != 1 {
			t.Fatalf("EachKey(%q) called %d times, error %v", expr, seen, err)
		}
		seen = 0
		arrayDoc := []byte(prefix + "[" + token + "]" + suffix)
		_, err = p.ArrayEach(arrayDoc, func(value []byte, kind ValueType, _ int, err error) {
			if string(value) != token || kind != Number || err != nil {
				t.Fatalf("ArrayEach(%q) = %q, %v, %v", expr, value, kind, err)
			}
			seen++
		})
		if err != nil || seen != 1 {
			t.Fatalf("ArrayEach(%q) called %d times, error %v", expr, seen, err)
		}
	}
}

// Verifies: SYS-REQ-113 [property]
// reqproof:proptest wildcard.EachKeyWildcard, wildcard.eachKeyWildcard, wildcard.wildcardIndex, wildcard.SetWildcard, wildcard.expandWildcardPaths
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestPropertySparseWildcards(t *testing.T) {
	r := newRNG(jsonSeed + 57)
	for i := 0; i < 1024; i++ {
		// Construct two independent trees. The flattened list contains only
		// child elements of actual groups, in original array order.
		groups := make([]interface{}, r.Intn(8))
		updated := make([]interface{}, len(groups))
		var expected []int
		for j := range groups {
			switch r.Intn(4) {
			case 0:
				groups[j], updated[j] = `{"items":[99]}`, `{"items":[99]}`
			case 1:
				groups[j], updated[j] = map[string]int{"id": j}, map[string]int{"id": j}
			default:
				items := make([]int, r.Intn(5))
				after := make([]int, len(items))
				for k := range items {
					items[k] = r.Intn(10000)
					expected = append(expected, items[k])
					after[k] = -1
				}
				groups[j] = map[string][]int{"items": items}
				updated[j] = map[string][]int{"items": after}
			}
		}
		doc, _ := json.Marshal(groups)
		want, _ := json.Marshal(updated)
		path := []string{"[*]", "items", "[*]"}
		seen := 0
		err := EachKeyWildcard(doc, func(idx int, value []byte, kind ValueType, err error) {
			if err != nil || idx != seen || kind != Number || seen >= len(expected) || string(value) != strconv.Itoa(expected[seen]) {
				t.Fatalf("EachKeyWildcard(%s) = %d, %s, %v, %v, want %v", doc, idx, value, kind, err, expected)
			}
			seen++
		}, path...)
		if err != nil || seen != len(expected) {
			t.Fatalf("EachKeyWildcard(%s) emitted %d values, %v, want %v", doc, seen, err, expected)
		}
		got, err := SetWildcard(doc, []byte("-1"), path...)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("SetWildcard(%s) = %s, %v, want %s", doc, got, err, want)
		}
	}
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-051, SYS-REQ-068 [property]
// reqproof:proptest parser.lookupValue
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-051: set_input_is_truncated=T, set_returns_error_for_truncated_input=T => TRUE
// MCDC SYS-REQ-068: set_path_points_beyond_eof=T, set_returns_error_for_path_beyond_eof=T => TRUE
func TestPropertyReadAndWriteLocations(t *testing.T) {
	for i := 0; i < 1024; i++ {
		pad := strings.Repeat(" \t\r\n", i%19)
		key := "k" + strconv.Itoa(i)
		raw := strconv.Itoa(i) + `\n`
		prefix := `{"` + key + `":` + pad
		doc := []byte(prefix + `"` + raw + `"}`)
		if got, typ, end, err := Get(doc, key); err != nil || typ != String || end != len(doc)-1 || cap(got) != len(got) || string(got) != raw {
			t.Fatalf("Get(%s, %q) = %q, %v, %d, %v", doc, key, got, typ, end, err)
		}
		if got, typ, end, err := Get(doc, "absent"); got != nil || typ != NotExist || end != -1 || err != KeyPathNotFoundError {
			t.Fatalf("missing member on complete document = %q, %v, %d, %v", got, typ, end, err)
		}
		if got, err := Set(doc[:len(doc)-1], []byte("1"), "absent"); got != nil || err != MalformedJsonError {
			t.Fatalf("missing member without parent close = %q, %v", got, err)
		}
		for _, write := range []bool{false, true} {
			v, k, start, end, err := lookupValue(DefaultConfig, doc, []string{key}, write)
			if err != nil || k != String || start != len(prefix) || end != start+len(raw)+2 || string(v) != raw || cap(v) != len(v) {
				t.Fatalf("location %d write=%t: %d..%d, %q %v", i, write, start, end, v, err)
			}
			_, k, start, end, err = lookupValue(DefaultConfig, doc[:len(doc)-1], []string{"absent"}, write)
			if k != NotExist || start != -1 || end != -1 || err == nil || (err == KeyPathNotFoundError) == write {
				t.Fatalf("unfinished object %d write=%t: %d..%d %v", i, write, start, end, err)
			}
		}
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

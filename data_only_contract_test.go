package jsonparser_test

import (
	"fmt"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// These are finite examples of ordinary JSON lookup. They check literal data
// at the listed sizes and depths, without asserting a general resource bound.
//
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-004
// STK-REQ-001:polymorphic_type_whitelist:nominal
// STK-REQ-001:reference_cycle_safe:nominal
// STK-REQ-001:recursion_depth_bounded:nominal
// STK-REQ-001:untrusted_input_bounded:nominal
// STK-REQ-002:polymorphic_type_whitelist:nominal
// STK-REQ-002:reference_cycle_safe:nominal
// STK-REQ-002:recursion_depth_bounded:nominal
// STK-REQ-002:untrusted_input_bounded:nominal
// STK-REQ-004:polymorphic_type_whitelist:nominal
// STK-REQ-004:reference_cycle_safe:nominal
// STK-REQ-004:recursion_depth_bounded:nominal
// STK-REQ-004:untrusted_input_bounded:nominal
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-007, SYS-REQ-089, SYS-REQ-099
// SYS-REQ-001:polymorphic_type_whitelist:nominal
// SYS-REQ-002:polymorphic_type_whitelist:nominal
// SYS-REQ-007:polymorphic_type_whitelist:nominal
// SYS-REQ-001:reference_cycle_safe:nominal
// SYS-REQ-002:reference_cycle_safe:nominal
// SYS-REQ-007:reference_cycle_safe:nominal
// SYS-REQ-089:recursion_depth_bounded:nominal
// SYS-REQ-002:recursion_depth_bounded:nominal
// SYS-REQ-099:recursion_depth_bounded:nominal
// SYS-REQ-001:untrusted_input_bounded:nominal
// SYS-REQ-002:untrusted_input_bounded:nominal
// SYS-REQ-007:untrusted_input_bounded:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
// MCDC SYS-REQ-089: get_handles_deep_nesting_safely=T, get_input_is_deeply_nested=T => TRUE
// MCDC SYS-REQ-099: json_input_is_well_formed=T, traversal_handles_deep_nesting_safely=T, traversal_input_is_deeply_nested=T, traversal_preserves_outer_entries=T => TRUE
func TestLiteralDataAtNestedPaths(t *testing.T) {
	for _, tc := range []struct{ depth, size int }{{0, 0}, {3, 31}, {16, 4096}, {65, 65537}} {
		t.Run(fmt.Sprintf("depth%d/size%d", tc.depth, tc.size), func(t *testing.T) {
			text := strings.Repeat("a", tc.size)
			item := `{"$type":"Book","$ref":"#","title":"` + text + `\u2603"}`
			doc := strings.Repeat(`{"child":`, tc.depth) +
				`{"items":[{"$type":"Other"},` + item + `]}` + strings.Repeat("}", tc.depth)
			data := []byte(doc)
			array := make([]string, tc.depth+1)
			for i := 0; i < tc.depth; i++ {
				array[i] = "child"
			}
			array[tc.depth] = "items"
			object := append(array, "[1]")
			names := []string{"$type", "$ref", "title"}
			raw := []string{"Book", "#", text + `\u2603`}
			decoded := []string{"Book", "#", text + "☃"}
			var paths [][]string
			for i, name := range names {
				path := append(append([]string(nil), object...), name)
				paths = append(paths, path)
				value, kind, end, err := jp.Get(data, path...)
				wantEnd := strings.Index(doc, `"`+name+`":"`+raw[i]+`"`) + len(name) + len(raw[i]) + 5
				if end != wantEnd || cap(value) != len(value) {
					t.Fatalf("member %q end = %d, want %d, cap = %d, len = %d", name, end, wantEnd, cap(value), len(value))
				}
				if err != nil || kind != jp.String || string(value) != raw[i] {
					t.Fatalf("Get %s returned %d bytes of type %v, %v", name, len(value), kind, err)
				}
				s, err := jp.GetString(data, path...)
				if err != nil || s != decoded[i] {
					t.Fatalf("GetString %s returned %d bytes, %v", name, len(s), err)
				}
			}

			seen := make([]bool, len(paths))
			jp.EachKey(data, func(i int, value []byte, kind jp.ValueType, err error) {
				if i < 0 || i >= len(paths) || seen[i] || err != nil || kind != jp.String || string(value) != raw[i] {
					t.Fatalf("unexpected EachKey result at index %d, %v", i, err)
				}
				seen[i] = true
			}, paths...)
			for i, ok := range seen {
				if !ok {
					t.Fatalf("EachKey missed %s", names[i])
				}
			}
			count := 0
			err := jp.ObjectEach(data, func(key, value []byte, kind jp.ValueType, _ int) error {
				if count >= len(names) || string(key) != names[count] || kind != jp.String || string(value) != raw[count] {
					t.Fatalf("unexpected object member %q at index %d", key, count)
				}
				count++
				return nil
			}, object...)
			if err != nil || count != len(names) {
				t.Fatalf("ObjectEach returned %d members, %v", count, err)
			}
			items := []string{`{"$type":"Other"}`, item}
			count = 0
			_, err = jp.ArrayEach(data, func(value []byte, kind jp.ValueType, _ int, err error) {
				if count >= len(items) || err != nil || kind != jp.Object || string(value) != items[count] {
					t.Fatalf("unexpected array element %d, %v", count, err)
				}
				count++
			}, array...)
			if err != nil || count != len(items) {
				t.Fatalf("ArrayEach returned %d elements, %v", count, err)
			}
		})
	}
}

package apitest

import (
	"errors"
	"testing"

	jp "github.com/buger/jsonparser"
)

// An empty component names a literal object member. These tests cover
// missing members and invalid array selectors. Check the length before
// indexing a path component, including during a failed lookup.
// TestReaderParserEmptyKey covers successful lookups with both parsers.

// runNoPanic executes fn and fails the test if it panics, returning the
// recovered value so callers can also assert on the post-fix result.
func runNoPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked (empty-key regression): %v", name, r)
		}
	}()
	fn()
}

// =============================================================================
// Get family — missing empty member gives KeyPathNotFoundError (SYS-REQ-016)
// =============================================================================

// Verifies: SYS-REQ-016 [boundary]
// None of these documents contains the requested empty member.
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
func TestGetEmptyKeyPathComponent(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "empty component on array root", data: `[1,2,3]`, keys: []string{""}},
		{name: "empty component on object root", data: `{"a":1}`, keys: []string{""}},
		{name: "empty component after valid key", data: `{"a":[1]}`, keys: []string{"a", ""}},
		{name: "empty component before valid key", data: `{"a":1}`, keys: []string{"", "a"}},
		{name: "two empty components", data: `{"a":1}`, keys: []string{"", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				val []byte
				dt  jp.ValueType
				off int
				err error
			)
			runNoPanic(t, tc.name, func() {
				val, dt, off, err = jp.Get([]byte(tc.data), tc.keys...)
			})
			if !errors.Is(err, jp.KeyPathNotFoundError) {
				t.Fatalf("Get(%q,%v) err = %v, want KeyPathNotFoundError", tc.data, tc.keys, err)
			}
			if dt != jp.NotExist {
				t.Fatalf("Get(%q,%v) type = %v, want NotExist", tc.data, tc.keys, dt)
			}
			if off != -1 {
				t.Fatalf("Get(%q,%v) offset = %d, want -1", tc.data, tc.keys, off)
			}
			if val != nil {
				t.Fatalf("Get(%q,%v) value = %v, want nil", tc.data, tc.keys, val)
			}
		})
	}
}

// Verifies: SYS-REQ-016 [boundary]
// Typed getters propagate KeyPathNotFoundError for an absent empty name.
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
func TestTypedGetEmptyKeyPathComponent(t *testing.T) {
	if v, typ, end, err := jp.Get([]byte(`{"a":"x"}`), ""); v != nil || typ != jp.NotExist || end != -1 || err != jp.KeyPathNotFoundError {
		t.Fatalf("untyped lookup = %q, %v, %d, %v", v, typ, end, err)
	}
	t.Run("GetString", func(t *testing.T) {
		var err error
		runNoPanic(t, "GetString", func() {
			_, err = jp.GetString([]byte(`{"a":"x"}`), "")
		})
		if !errors.Is(err, jp.KeyPathNotFoundError) {
			t.Fatalf("GetString empty-key err = %v, want KeyPathNotFoundError", err)
		}
	})
	t.Run("GetInt", func(t *testing.T) {
		var err error
		runNoPanic(t, "GetInt", func() {
			_, err = jp.GetInt([]byte(`{"a":1}`), "")
		})
		if !errors.Is(err, jp.KeyPathNotFoundError) {
			t.Fatalf("GetInt empty-key err = %v, want KeyPathNotFoundError", err)
		}
	})
	t.Run("GetFloat", func(t *testing.T) {
		var err error
		runNoPanic(t, "GetFloat", func() {
			_, err = jp.GetFloat([]byte(`{"a":1.5}`), "")
		})
		if !errors.Is(err, jp.KeyPathNotFoundError) {
			t.Fatalf("GetFloat empty-key err = %v, want KeyPathNotFoundError", err)
		}
	})
	t.Run("GetBoolean", func(t *testing.T) {
		var err error
		runNoPanic(t, "GetBoolean", func() {
			_, err = jp.GetBoolean([]byte(`{"a":true}`), "")
		})
		if !errors.Is(err, jp.KeyPathNotFoundError) {
			t.Fatalf("GetBoolean empty-key err = %v, want KeyPathNotFoundError", err)
		}
	})
	t.Run("GetUnsafeString", func(t *testing.T) {
		var err error
		runNoPanic(t, "GetUnsafeString", func() {
			_, err = jp.GetUnsafeString([]byte(`{"a":"x"}`), "")
		})
		if !errors.Is(err, jp.KeyPathNotFoundError) {
			t.Fatalf("GetUnsafeString empty-key err = %v, want KeyPathNotFoundError", err)
		}
	})
}

// =============================================================================
// EachKey — missing empty member emits no callback (SYS-REQ-008)
// =============================================================================

// Verifies: SYS-REQ-008 [boundary]
// An empty-string path component cannot address an array index, so EachKey
// must skip the path (missing-request => no callback) and must not panic on
// the `p[level][0]` dereference.
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyEmptyKeyPathComponent(t *testing.T) {
	cases := []struct {
		name  string
		data  string
		paths [][]string
	}{
		{name: "single empty path on array root", data: `[1,2,3]`, paths: [][]string{{""}}},
		{name: "empty path mixed with valid path", data: `{"a":1,"b":2}`, paths: [][]string{{""}, {"a"}}},
		{name: "empty leading component", data: `{"a":1}`, paths: [][]string{{"", "a"}}},
		{name: "empty trailing component", data: `{"a":[1]}`, paths: [][]string{{"a", ""}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			runNoPanic(t, tc.name, func() {
				jp.EachKey([]byte(tc.data), func(idx int, val []byte, dt jp.ValueType, err error) {
					if len(tc.paths) != 2 || idx != 1 || dt != jp.Number || string(val) != "1" || err != nil {
						t.Fatalf("unexpected callback %d for %q = %q, %v, %v", idx, tc.paths, val, dt, err)
					}
					calls++
				}, tc.paths...)
			})
			if calls != len(tc.paths)-1 {
				t.Fatalf("got %d callbacks for %q", calls, tc.paths)
			}
		})
	}
}

// =============================================================================
// Set — empty key component produces a defined document, no panic (SYS-REQ-009)
// =============================================================================

// Verifies: SYS-REQ-009 [boundary]
// Set with an empty-string key component must not panic in
// createInsertComponent / calcAllocateSpace. The empty key is treated as an
// object property name (not an array index) and produces a defined document.
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestSetEmptyKeyPathComponent(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		setData string
		keys    []string
	}{
		{name: "single empty key on empty object", data: `{}`, setData: `"v"`, keys: []string{""}},
		{name: "single empty key on populated object", data: `{"a":1}`, setData: `"v"`, keys: []string{""}},
		{name: "empty key leading", data: `{}`, setData: `"v"`, keys: []string{"", "a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var (
				val []byte
				err error
			)
			runNoPanic(t, tc.name, func() {
				val, err = jp.Set([]byte(tc.data), []byte(tc.setData), tc.keys...)
			})
			if err != nil {
				t.Fatalf("Set(%q,%q,%v) returned unexpected error: %v", tc.data, tc.setData, tc.keys, err)
			}
			if tc.data == `{"a":1}` && string(val) != `{"a":1,"":"v"}` {
				t.Fatalf("empty member lost sibling: %s", val)
			}
			if val == nil {
				t.Fatalf("Set(%q,%q,%v) returned nil document", tc.data, tc.setData, tc.keys)
			}
		})
	}
}

// =============================================================================
// Delete — empty key component leaves the payload unchanged, no panic
// (SYS-REQ-034 / SYS-REQ-035)
// =============================================================================

// Verifies: SYS-REQ-034 [boundary]
// Verifies: SYS-REQ-035 [boundary]
// Each input either lacks the empty name or ends before its value.
// The two cases have different causes but neither permits removal.
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestDeleteEmptyKeyPathComponent(t *testing.T) {
	cases := []struct {
		name string
		data string
		keys []string
	}{
		{name: "unfinished empty member", data: `{"":`, keys: []string{""}},
		{name: "single empty key", data: `{"a":1,"b":2}`, keys: []string{""}},
		{name: "empty key trailing", data: `{"a":1}`, keys: []string{"a", ""}},
		{name: "empty key leading", data: `{"a":1}`, keys: []string{"", "a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if out, found := jp.DeleteFound([]byte(tc.data), tc.keys...); found || string(out) != tc.data {
				t.Fatalf("DeleteFound on %s returned %s, %t", tc.data, out, found)
			}
			var got []byte
			runNoPanic(t, tc.name, func() {
				got = jp.Delete([]byte(tc.data), tc.keys...)
			})
			want := []byte(tc.data)
			if string(got) != string(want) {
				t.Fatalf("Delete(%q,%v) = %q, want original payload %q (unchanged)",
					tc.data, tc.keys, string(got), tc.data)
			}
		})
	}
}

// Native Go fuzz wrappers around the OSS-Fuzz targets in fuzz.go so they can
// be driven by `go test -fuzz` locally. Panics are recovered and recorded
// (deduplicated by panic msg + innermost parser frame) under
// fuzz_results/crashes/, so a single fuzz run keeps exploring after the first
// crash instead of stopping. See run_fuzz_campaign.sh for batch usage.
package jsonparser

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
)

var nativeFuzzSeeds = []string{
	"{}",
	"[]",
	`{"test":1}`,
	`{"test":"hello","other":2}`,
	`{"a":{"test":[1,2,3]},"test":null}`,
	`{"test":{"nested":{"test":true}}}`,
	`[1,2,3,4]`,
	`{"test":}`,
	`{"x":"test"}`,
	`{"test":"\""}`,
	`{"test":1.5e10}`,
	`{"test":-0.0}`,
	`{"test":true,"a":false,"b":null}`,
	`,{"test":1{}`,
	`,""{"test":0}`,
	`{"name":"x","order":1,"nested":{"a":1,"b":2,"nested3":{"b":3}},"nested2":{"a":4},"arr":[{"b":5},{"b":6}],"arrInt":[0,1,2,3,4,5,6]}`,
	"",
	// --- Deeply-nested seeds (closes Dimension 5 for the OSS-Fuzz harness) ---
	// The previous seed set had ZERO deeply-nested inputs, so the native
	// fuzz harnesses never exercised stack-overflow / runaway-recursion
	// paths on the OSS-Fuzz surface. These seeds target that blind spot.
	strings.Repeat("[", 10000),                       // unclosed deep array
	strings.Repeat("[", 1)+strings.Repeat("]", 1),    // minimal closed array
	strings.Repeat("[", 1000) + "1" + strings.Repeat("]", 1000), // closed deep array
	strings.Repeat("{", 100) + `"a":1` + strings.Repeat("}", 100), // closed deep object
	strings.Repeat("[", 100000),                      // very deep unclosed
	`{"a":"` + strings.Repeat("x", 100000) + `"}`,   // very long string value
	`{"\u`,                                          // truncated unicode escape
}

func addSeeds(f *testing.F) {
	for _, s := range nativeFuzzSeeds {
		f.Add([]byte(s))
	}
}

var fuzzCrashDir = func() string {
	d := os.Getenv("FUZZ_CRASH_DIR")
	if d == "" {
		d = "fuzz_results/crashes"
	}
	_ = os.MkdirAll(d, 0o755)
	return d
}()

func crashSignature(panicMsg string, stack []byte) string {
	var key strings.Builder
	key.WriteString(panicMsg)
	for _, line := range strings.Split(string(stack), "\n") {
		if strings.Contains(line, "github.com/buger/jsonparser/") &&
			!strings.Contains(line, "fuzz_native_test.go") &&
			!strings.Contains(line, "/fuzz.go:") {
			key.WriteString("|")
			key.WriteString(strings.TrimSpace(line))
			break
		}
	}
	sum := sha256.Sum256([]byte(key.String()))
	return hex.EncodeToString(sum[:])[:12]
}

func recordCrash(target string, panicVal interface{}, stack, input []byte) {
	panicMsg := fmt.Sprintf("%v", panicVal)
	sig := crashSignature(panicMsg, stack)
	fname := filepath.Join(fuzzCrashDir, target+"_"+sig+".json")
	f, err := os.OpenFile(fname, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	inputCopy := make([]byte, len(input))
	copy(inputCopy, input)
	_ = json.NewEncoder(f).Encode(map[string]interface{}{
		"target":    target,
		"sig":       sig,
		"panic":     panicMsg,
		"stack":     string(stack),
		"input_b64": base64.StdEncoding.EncodeToString(inputCopy),
	})
}

func runWithCapture(target string, data []byte, fn func([]byte)) {
	defer func() {
		if r := recover(); r != nil {
			recordCrash(target, r, debug.Stack(), data)
		}
	}()
	fn(data)
}

// Keep the original fuzz targets on every input. The additional oracles
// use bounded inputs so checking a constructed document stays inexpensive.
// Verifies: SYS-REQ-035
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func FuzzDeleteNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzDeleteNative", data, func(d []byte) { _ = FuzzDelete(d) })
		if len(data) <= 256 {
			// Omit the closing brace after a complete string value.
			doc := `{"test":` + string(Escape(string(data)))
			if got := Delete([]byte(doc), "test"); string(got) != doc {
				t.Fatalf("deleted from unfinished object: %q", got)
			}
		}
	})
}

// Verifies: SYS-REQ-014
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
func FuzzParseStringNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzParseStringNative", data, func(d []byte) { _ = FuzzParseString(d) })
		if len(data) <= 256 {
			checkEscapedBodyRoundTrip(t, string(data))
		}
	})
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func FuzzEachKeyNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzEachKeyNative", data, func(d []byte) { _ = FuzzEachKey(d) })
		if len(data) <= 256 {
			doc := []byte(`{"name":` + string(Escape(string(data))) + `,"order":1}`)
			checkEachKeyWithMissingPath(t, doc, [][]string{{"order"}, {"name"}}, false)
		}
	})
}

// Verifies: SYS-REQ-009
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func FuzzSetNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzSetNative", data, func(d []byte) { _ = FuzzSet(d) })
		if len(data) <= 256 {
			prefix := `{"keep":` + string(Escape(string(data)))
			doc := prefix + `,"test":null}`
			got, err := Set([]byte(doc), []byte(`"new value"`), "test")
			if err != nil || string(got) != prefix+`,"test":"new value"}` {
				t.Fatalf("replacement changed sibling: %q, %v", got, err)
			}
		}
	})
}

// Verifies: SYS-REQ-007
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
func FuzzObjectEachNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzObjectEachNative", data, func(d []byte) { _ = FuzzObjectEach(d) })
		if len(data) <= 256 {
			token := Escape(string(data))
			doc := []byte(`{"test":` + string(token) + "}")
			calls := 0
			err := ObjectEach(doc, func(k, v []byte, typ ValueType, _ int) error {
				calls++
				if string(k) != "test" || typ != String || string(v) != string(token[1:len(token)-1]) {
					t.Fatalf("member %q = %q (%v)", k, v, typ)
				}
				return nil
			})
			if calls != 1 || err != nil {
				t.Fatalf("expected one member, got %d, %v", calls, err)
			}
		}
	})
}

// Verifies: SYS-REQ-013
// MCDC SYS-REQ-013: float_token_overflows=F, raw_float_token_is_well_formed=T, returns_parsefloat_value=T => TRUE
func FuzzParseFloatNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("-2.5e3"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzParseFloatNative", data, func(d []byte) { _ = FuzzParseFloat(d) })
		if len(data) <= 64 && json.Valid(data) {
			if want, err := strconv.ParseFloat(string(data), 64); err == nil {
				if got, err := ParseFloat(data); got != want || err != nil {
					t.Fatalf("token %q = %v, %v, want %v", data, got, err, want)
				}
			}
		}
	})
}

// Verifies: SYS-REQ-015
// MCDC SYS-REQ-015: raw_int_token_is_well_formed=T, returns_parseint_value=T => TRUE
func FuzzParseIntNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("-42"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzParseIntNative", data, func(d []byte) { _ = FuzzParseInt(d) })
		if len(data) <= 64 && json.Valid(data) {
			if want, err := strconv.ParseInt(string(data), 10, 64); err == nil {
				if got, err := ParseInt(data); got != want || err != nil {
					t.Fatalf("token %q = %v, %v, want %v", data, got, err, want)
				}
			}
		}
	})
}

// Verifies: SYS-REQ-012
// MCDC SYS-REQ-012: raw_boolean_literal_is_valid=T, returns_parseboolean_value=T => TRUE
func FuzzParseBoolNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("true"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzParseBoolNative", data, func(d []byte) { _ = FuzzParseBool(d) })
		if string(data) == "true" || string(data) == "false" {
			if got, err := ParseBoolean(data); got != (string(data) == "true") || err != nil {
				t.Fatalf("token %q = %t, %v", data, got, err)
			}
		}
	})
}

// Verifies: SYS-REQ-001
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
func FuzzTokenStartNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzTokenStartNative", data, func(d []byte) { _ = FuzzTokenStart(d) })
		if len(data) <= 256 {
			doc := []byte("[" + string(Escape(string(data))) + ",42]")
			comma := tokenStart(doc)
			v, typ, end, err := Get(doc, "[1]")
			if comma != len(doc)-4 || end != comma+3 || string(v) != "42" || cap(v) != len(v) || typ != Number || err != nil {
				t.Fatalf("delimiter %d, value %q %v at %d, %v", comma, v, typ, end, err)
			}
		}
	})
}

// Verifies: SYS-REQ-002
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
func FuzzGetStringNative(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzGetStringNative", data, func(d []byte) { _ = FuzzGetString(d) })
		if len(data) <= 256 {
			doc := []byte(`{"test":` + string(Escape(string(data))) + "}")
			if got, err := GetString(doc, "test"); got != string(data) || err != nil {
				t.Fatalf("quoted value = %q, %v, want %q", got, err, data)
			}
		}
	})
}

// Verifies: SYS-REQ-004
// MCDC SYS-REQ-004: addressed_value_is_number=T, raw_number_token_is_float_parseable=T, returns_getfloat_value=T => TRUE
func FuzzGetFloatNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("3.25"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzGetFloatNative", data, func(d []byte) { _ = FuzzGetFloat(d) })
		if len(data) <= 64 && json.Valid(data) {
			if want, err := strconv.ParseFloat(string(data), 64); err == nil {
				if got, err := GetFloat([]byte(`{"test":`+string(data)+"}"), "test"); got != want || err != nil {
					t.Fatalf("token %q = %v, %v, want %v", data, got, err, want)
				}
			}
		}
	})
}

// Verifies: SYS-REQ-003
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
func FuzzGetIntNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("42"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzGetIntNative", data, func(d []byte) { _ = FuzzGetInt(d) })
		if len(data) <= 64 && json.Valid(data) {
			if want, err := strconv.ParseInt(string(data), 10, 64); err == nil {
				if got, err := GetInt([]byte(`{"test":`+string(data)+"}"), "test"); got != want || err != nil {
					t.Fatalf("token %q = %v, %v, want %v", data, got, err, want)
				}
			}
		}
	})
}

// Verifies: SYS-REQ-005
// MCDC SYS-REQ-005: addressed_value_is_boolean=T, raw_boolean_token_is_well_formed=T, returns_getboolean_value=T => TRUE
func FuzzGetBooleanNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("true"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzGetBooleanNative", data, func(d []byte) { _ = FuzzGetBoolean(d) })
		if string(data) == "true" || string(data) == "false" {
			if got, err := GetBoolean([]byte(`{"test":`+string(data)+"}"), "test"); got != (string(data) == "true") || err != nil {
				t.Fatalf("token %q = %t, %v", data, got, err)
			}
		}
	})
}

// Verifies: SYS-REQ-011
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
func FuzzGetUnsafeStringNative(f *testing.F) {
	addSeeds(f)
	f.Add([]byte("\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithCapture("FuzzGetUnsafeStringNative", data, func(d []byte) { _ = FuzzGetUnsafeString(d) })
		if len(data) == 1 && data[0] < 0x20 {
			doc := []byte("{\"test\":\"" + string(data) + "\"}")
			if got, err := GetUnsafeString(doc, "test"); got != "" || err != UnescapedControlCharacterError {
				t.Fatalf("literal control %#x returned %q, %v", data[0], got, err)
			}
		}
	})
}

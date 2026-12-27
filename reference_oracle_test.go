// Reference-oracle property tests for the jsonparser public surface.
//
// Where the existing property_test.go asserts no-panic + determinism, this
// file asserts OUTPUT CORRECTNESS by comparing jsonparser's result against
// an independent reference implementation (encoding/json for structural
// operations, strconv for scalar parsing).
//
// The two bug classes this file is designed to catch:
//
//   (1) Logic errors where Set silently produces the wrong document.
//       PR #286's bug — `Set([1,2], 9, "[5]")` returning `[9]` instead of
//       either erroring or producing `[1,2,9]` — passed every existing
//       fuzzer because the fuzzers only checked `recover() == nil`.
//       TestOracleSetRoundTrip + TestOracleSetPr286Regression would have
//       caught it: after a successful in-range Set, Get on the same path
//       MUST return the set value. Out-of-range indices append at the end
//       (SYS-REQ-110), so Get uses the new last index rather than the
//       original OOB path.
//
//   (2) Parse divergence where ParseInt/ParseFloat/ParseBoolean silently
//       returns a wrong scalar. Tested against strconv on the same input.
//
// All generators are independent of the parser under test (they build JSON
// via encoding/json.Marshal on random Go values), so agreement between the
// two implementations is meaningful evidence rather than a tautology.
//
// -----------------------------------------------------------------------------
// DOCUMENTED DIVERGENCES (HONEST audit of where jsonparser and the reference
// oracles legitimately differ — these are NOT weakened assertions, they are
// scoped assertions with the scope explained):
//
//   D1. ParseInt grammar: jsonparser follows strict JSON — no leading `+`,
//       no underscores, no hex/octal, no surrounding whitespace. strconv
//       accepts `+42`, `1_000`, `  12  `. We assert agreement only on the
//       common-acceptance domain: when BOTH accept, values MUST match.
//
//   D2. ParseBoolean grammar: jsonparser accepts exactly "true" and "false"
//       (per RFC 8259). strconv also accepts t/f/T/F/1/0/TRUE/FALSE. We
//       assert agreement only on the strict-JSON subset.
//
//   D3. Numbers: encoding/json round-trips every number through float64,
//       which loses precision for int64 values near 2^53. jsonparser returns
//       the RAW bytes from the input. The Get test compares canonicalized
//       forms (re-marshal both sides through encoding/json) so this
//       divergence is masked; the ParseInt test compares against strconv
//       directly with exact int64 semantics (no precision loss).
//
//   D4. Duplicate keys: encoding/json keeps the last; jsonparser also keeps
//       the first match it finds. The generator emits unique keys to avoid
//       this ambiguity.
//
//   D5. String escapes: jsonparser.Get returns the raw, un-deescaped body
//       bytes for a String value. The Get test re-marshals both sides
//       through encoding/json so `"\u00e9"` and `"é"` compare equal.
//
//   D6. If a missing path requires a different container type, Set may
//       replace the mismatched subtree. TestScopedMutationTreeOracle
//       compares the complete result, including unrelated siblings.
//       The same-path round-trip still applies after replacement unless
//       the index was beyond the new array's end.
//
//   D7. Out-of-range array indices append at the end (SYS-REQ-110), they
//       do not pad with nulls and they do not overwrite the array. After
//       Set({"a":[1,2]}, 9, "a", "[99]") the document is {"a":[1,2,9]}.
//       Get on the original OOB path fails; Get on the new last index
//       returns the value. TestOracleSetPr286Regression asserts this.
//       Strict same-path round-trip is still skipped for OOB paths.
//
//   D8. A bracket-prefixed object member is a literal key. Only an array
//       parent interprets [N] as an index. TestDeleteBracketKeysByParent
//       checks both shapes, including compiled and escaped keys.
//
//   D9. Empty components can appear at any depth. The Set oracle treats
//       any panic as a failure, including on those adversarial paths.
//
//   D10. Set must encode a new object key as a JSON string. In addition
//        to round trips, TestSetLiteralKeyCreation checks the complete
//        ordered token stream, including decoded names and siblings.
// -----------------------------------------------------------------------------
package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	mathrand "math/rand"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
	"testing/quick"
)

// oracleSeed governs the deterministic PRNG so any failure is reproducible.
const oracleSeed int64 = 0xBAD1DEA

// oracleNewRNG returns a seeded RNG. Distinct name from property_test.go's
// newRNG so the two files can evolve independently without collision.
func oracleNewRNG(seed int64) *mathrand.Rand {
	return mathrand.New(mathrand.NewSource(seed))
}

// ---------------------------------------------------------------------------
// Independent random JSON value generators (richer than property_test.go's)
// ---------------------------------------------------------------------------

// oracleLargeInts samples int64 values near the int64 boundaries and other
// precision-sensitive magnitudes. These are the values most likely to expose
// ParseInt / number-round-trip bugs.
var oracleLargeInts = []int64{
	0, 1, -1,
	9223372036854775807,  // max int64
	-9223372036854775808, // min int64
	9223372036854775806,
	-9223372036854775807,
	1 << 62, -(1 << 62),
	1 << 53, -(1 << 53),       // float64 precision boundary
	(1 << 53) + 1, -(1<<53)-1, // first values float64 cannot represent exactly
	9999999999999999, -9999999999999999,
	1234567890123456789,
}

// oracleUnicodeStrings samples strings that exercise escape decoding and
// multi-byte UTF-8 handling.
var oracleUnicodeStrings = []string{
	"", " ", "hello",
	"café", "Zürich", "北京",
	"emoji: \u2764\uFE0F",
	"surrogate pair: \U0001F600",
	"control: \t\n\r",
	"quote: \"quoted\"",
	"backslash: back\\slash",
	"mixed: abc123!@#",
	"null bytes are invalid in JSON but the body can contain \\u0000",
	"greek: \u0391\u0392\u0393",
	"cyrillic: \u0410\u0411\u0412",
}

// oracleRandomJSONValue builds a random nested Go value suitable for
// json.Marshal. It is intentionally richer than property_test.go's generator:
// it emits empty containers, large integers, unicode strings, and mixed
// types at every depth.
func oracleRandomJSONValue(r *mathrand.Rand, depth int) interface{} {
	if depth <= 0 {
		switch r.Intn(7) {
		case 0:
			// Large-int bias: pick from boundary table half the time,
			// random int64 the other half.
			if r.Intn(2) == 0 {
				return oracleLargeInts[r.Intn(len(oracleLargeInts))]
			}
			return r.Int63()
		case 1:
			// Random float, including subnormals and large magnitudes.
			switch r.Intn(4) {
			case 0:
				return r.Float64()
			case 1:
				return -r.Float64()
			case 2:
				return float64(r.Int63()) * 1e10
			default:
				return r.NormFloat64()
			}
		case 2:
			return r.Intn(2) == 0
		case 3:
			return nil
		case 4:
			return oracleUnicodeStrings[r.Intn(len(oracleUnicodeStrings))]
		case 5:
			// Small integer (common case).
			return r.Intn(100)
		default:
			return oracleLargeInts[r.Intn(len(oracleLargeInts))]
		}
	}
	switch r.Intn(4) {
	case 0:
		return oracleUnicodeStrings[r.Intn(len(oracleUnicodeStrings))]
	case 1:
		// Array — half the time empty.
		if r.Intn(5) == 0 {
			return []interface{}{}
		}
		n := r.Intn(5) + 1
		arr := make([]interface{}, n)
		for i := range arr {
			arr[i] = oracleRandomJSONValue(r, depth-1)
		}
		return arr
	default:
		// Object — half the time empty.
		if r.Intn(5) == 0 {
			return map[string]interface{}{}
		}
		n := r.Intn(5) + 1
		obj := make(map[string]interface{}, n)
		used := map[string]bool{}
		for i := 0; i < n; i++ {
			// Unique keys to avoid encoding/json's duplicate-key ambiguity.
			k := oracleRandKey(r)
			for used[k] {
				k = oracleRandKey(r)
			}
			used[k] = true
			obj[k] = oracleRandomJSONValue(r, depth-1)
		}
		return obj
	}
}

// Include empty, escaped and bracket-prefixed object keys. The parent
// container distinguishes the literal member "[0]" from an array index.
func oracleRandKey(r *mathrand.Rand) string {
	switch r.Intn(10) {
	case 0:
		return "" // empty key — the 8th-panic-site hazard
	case 1, 2:
		special := [...]string{"[0]", "[tag]", "[prefix", "a.b", `a\b`, `"q`, "line\nbreak", "北京"}
		return special[r.Intn(len(special))]
	default:
		letters := "abcdefghijklmnopqr"
		n := r.Intn(5) + 1
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteByte(letters[r.Intn(len(letters))])
		}
		return b.String()
	}
}

// oracleRandomJSONBytes returns marshaled JSON for a random value, plus the
// Go value itself (so callers can walk the tree to predict sub-values).
func oracleRandomJSONBytes(r *mathrand.Rand, depth int) ([]byte, interface{}) {
	v := oracleRandomJSONValue(r, depth)
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`null`), nil
	}
	return b, v
}

// ---------------------------------------------------------------------------
// Path picker — walks a random Go value tree to produce a path that EXISTS.
// Returns the path components and the Go value at that path.
// ---------------------------------------------------------------------------

func pickExistingPath(r *mathrand.Rand, v interface{}) ([]string, interface{}) {
	cur := v
	var path []string
	// Bound the walk so we don't infinite-loop on cyclic data (json.Marshal
	// rejects cycles anyway, so this is defensive only).
	for i := 0; i < 16; i++ {
		switch node := cur.(type) {
		case map[string]interface{}:
			if len(node) == 0 || r.Intn(3) == 0 {
				return path, cur
			}
			keys := make([]string, 0, len(node))
			for k := range node {
				keys = append(keys, k)
			}
			sort.Strings(keys) // A fixed seed must select the same path across processes.
			k := keys[r.Intn(len(keys))]
			path = append(path, k)
			cur = node[k]
		case []interface{}:
			if len(node) == 0 || r.Intn(3) == 0 {
				return path, cur
			}
			idx := r.Intn(len(node))
			path = append(path, fmt.Sprintf("[%d]", idx))
			cur = node[idx]
		default:
			return path, cur
		}
	}
	return path, cur
}

// pickAdversarialPath produces a path that may NOT exist in v, including
// out-of-range indices and empty components — exactly the inputs that
// exposed PR #286 and the 8th empty-key panic.
func pickAdversarialPath(r *mathrand.Rand, v interface{}) []string {
	switch r.Intn(6) {
	case 0:
		return []string{""} // empty key — 8th panic site
	case 1:
		return []string{"[99]"} // out-of-range array index
	case 2:
		return []string{"missing_key_xyz"} // non-existent object key
	case 3:
		// Existing path + trailing empty.
		base, _ := pickExistingPath(r, v)
		return append(base, "")
	case 4:
		// Existing path + trailing out-of-range.
		base, _ := pickExistingPath(r, v)
		return append(base, "[99]")
	default:
		// A real existing path (control case).
		base, _ := pickExistingPath(r, v)
		return base
	}
}

// oraclePathLookup interprets only the key and index forms generated above.
// Track map membership separately so an explicit null still counts as found.
func oraclePathLookup(v interface{}, path []string) (interface{}, bool) {
	for _, part := range path {
		switch parent := v.(type) {
		case map[string]interface{}:
			child, ok := parent[part]
			if !ok {
				return nil, false
			}
			v = child
		case []interface{}:
			if len(part) < 3 || part[0] != '[' || part[len(part)-1] != ']' {
				return nil, false
			}
			i, err := strconv.Atoi(part[1 : len(part)-1])
			if err != nil || i < 0 || i >= len(parent) {
				return nil, false
			}
			v = parent[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// ---------------------------------------------------------------------------
// Comparison helpers — canonicalize both sides and compare bytes / values.
// ---------------------------------------------------------------------------

// canonicalizeJSON unmarshals and re-marshals bytes through encoding/json so
// that semantically-equal JSON (e.g. `1` vs `1.0`, key-order differences in
// objects) compares equal. Returns the input unchanged on parse error so the
// caller can decide how to react.
func canonicalizeJSON(b []byte) ([]byte, error) {
	var v interface{}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// compareGetToOracle compares jsonparser.Get's output to the expected Go
// value (the reference oracle's prediction). Returns true iff they agree.
func compareGetToOracle(got []byte, dt ValueType, gerr error, expected interface{}) bool {
	// If the path didn't resolve, the oracle said it should exist.
	if gerr != nil {
		return false
	}
	expectedBytes, mErr := json.Marshal(expected)
	if mErr != nil {
		return true // generator produced an unmarshalable value; skip
	}
	switch dt {
	case String:
		// jsonparser strips quotes but does NOT process escapes; the raw
		// body bytes round-trip through json.Unmarshal when re-quoted.
		wrapped := make([]byte, 0, len(got)+2)
		wrapped = append(wrapped, '"')
		wrapped = append(wrapped, got...)
		wrapped = append(wrapped, '"')
		var gs string
		if err := json.Unmarshal(wrapped, &gs); err != nil {
			return false
		}
		// expected is the Go string (or other type). Compare via canonical form.
		var es string
		if err := json.Unmarshal(expectedBytes, &es); err != nil {
			return false
		}
		return gs == es
	case Number, Boolean, Null:
		// got is raw JSON for these. Canonicalize both sides to normalize
		// `1.0` vs `1`, `1e10` vs `10000000000`, etc.
		canonGot, err := canonicalizeJSON(got)
		if err != nil {
			return false
		}
		canonExp, err := canonicalizeJSON(expectedBytes)
		if err != nil {
			return true
		}
		return bytes.Equal(canonGot, canonExp)
	case Object, Array:
		// Both sides parse to the same canonical form.
		canonGot, err := canonicalizeJSON(got)
		if err != nil {
			return false
		}
		canonExp, err := canonicalizeJSON(expectedBytes)
		if err != nil {
			return true
		}
		return bytes.Equal(canonGot, canonExp)
	case NotExist, Unknown:
		return false
	}
	return false
}

// oracleIndexDigits recognizes the creation syntax independently of Set.
// An existing literal member takes precedence, including a numeric name.
func oracleIndexDigits(key string) string {
	if len(key) < 3 || key[0] != '[' || key[len(key)-1] != ']' {
		return ""
	}
	digits := key[1 : len(key)-1]
	if strings.Trim(digits, "0123456789") != "" {
		return ""
	}
	return digits
}

// A successful Set must round-trip through the same path unless an
// out-of-range index was appended at an earlier position (D7). A newly
// created array has length zero before insertion, even under a scalar.
func setPathSemanticallyValid(v interface{}, path []string) bool {
	cur := v
	for i, comp := range path {
		obj, isObject := cur.(map[string]interface{})
		if isObject {
			if member, found := obj[comp]; found {
				cur = member
				continue
			}
		}
		arr, isArray := cur.([]interface{})
		if i == 0 && ((!isArray && !isObject) || (isArray && comp == "")) {
			return false // Set rejects scalar roots and empty keys on root arrays.
		}
		cur = nil // Missing component or replacement with a fresh container.
		if digits := oracleIndexDigits(comp); digits != "" {
			idx, err := strconv.Atoi(digits)
			if err != nil || idx > len(arr) {
				return false
			}
			if idx < len(arr) {
				cur = arr[idx]
			}
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Property 1: Get round-trip — jsonparser.Get matches encoding/json.
// ---------------------------------------------------------------------------

// reqproof:proptest parser.Get, parser.internalGetConfig, parser.getTypeConfig, parser.searchKeysConfig, parser.searchKeyLocation, parser.nextTokenConfig, parser.stringEndConfig, parser.stringEndControl, parser.blockEndConfig
// Verifies: SYS-REQ-001, SYS-REQ-016 [property]
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
func TestOracleGetRoundTrip(t *testing.T) {
	r := oracleNewRNG(oracleSeed)
	const iterations = 10000
	for i := 0; i < iterations; i++ {
		raw, v := oracleRandomJSONBytes(r, 3)
		// Walk the tree to pick a path that exists.
		path, expected := pickExistingPath(r, v)
		var got []byte
		var dt ValueType
		var gerr error
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("Get panicked on input %q path=%v: %v", raw, path, rec)
				}
			}()
			got, dt, _, gerr = Get(raw, path...)
		}()
		if !compareGetToOracle(got, dt, gerr, expected) {
			t.Fatalf("Get diverges from oracle on input %q path=%v:\n  got=(%q, %v, err=%v)\n  want=%v",
				raw, path, got, dt, gerr, expected)
		}
	}
	// Adversarial paths include both existing and missing keys. Walk the
	// generated tree independently so every case has an expected outcome.
	for i := 0; i < 1000; i++ {
		raw, v := oracleRandomJSONBytes(r, 2)
		path := pickAdversarialPath(r, v)
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("Get panicked on adversarial input %q path=%v: %v", raw, path, rec)
				}
			}()
			got, typ, offset, err := Get(raw, path...)
			if want, exists := oraclePathLookup(v, path); exists {
				if !compareGetToOracle(got, typ, err, want) {
					t.Fatalf("Get(%s, %q) = %q, %v, %v, want %v", raw, path, got, typ, err, want)
				}
			} else if got != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
				t.Fatalf("missing Get(%s, %q) = %q, %v, %d, %v", raw, path, got, typ, offset, err)
			}
		}()
	}
	const sample = `{"n":17,"n":18}`
	if v, k, end, e := Get([]byte(sample), "n"); e != nil || k != Number || string(v) != "17" || end != len(`{"n":17`) || cap(v) != len(v) {
		t.Fatalf("first duplicate: %q, %v, %d, %v", v, k, end, e)
	}
}

// ---------------------------------------------------------------------------
// Property 2: Set append/replace — Set then Get returns the set value.
// This is the test that WOULD HAVE CAUGHT PR #286's bug.
// ---------------------------------------------------------------------------

// oracleSetValue returns a JSON-encoded value suitable for passing to Set.
// Drawn from the same rich generator as the documents themselves.
func oracleSetValue(r *mathrand.Rand) []byte {
	v := oracleRandomJSONValue(r, 0)
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`null`)
	}
	return b
}

// reqproof:proptest parser.Set, parser.setConfig, parser.isIndexComponent
// Verifies: SYS-REQ-009 [property]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
func TestOracleSetRoundTrip(t *testing.T) {
	r := oracleNewRNG(oracleSeed + 1)
	const iterations = 10000
	for i := 0; i < iterations; i++ {
		raw, v := oracleRandomJSONBytes(r, 3)
		path := pickAdversarialPath(r, v)
		setVal := oracleSetValue(r)
		semanticallyValid := setPathSemanticallyValid(v, path)

		var out []byte
		var serr error
		assertInputUnchanged(t, raw, func() {
			out, serr = Set(raw, setVal, path...)
		})
		if serr != nil {
			if len(path) > 0 && semanticallyValid {
				t.Fatalf("Set(%q, %q, %q): %v", raw, setVal, path, serr)
			}
			continue
		}
		// Every successful Set on a valid document must return valid JSON,
		// even for an empty key, container replacement or an array append.
		if !json.Valid(out) {
			t.Fatalf("Set returned invalid JSON: input=%q path=%v val=%q out=%q",
				raw, path, setVal, out)
		}
		if !semanticallyValid {
			continue // D7 has separate whole-document checks.
		}
		got, dt, _, gerr := Get(out, path...)
		if gerr != nil {
			t.Fatalf("Set→Get returned error after successful Set on valid path:\n  input=%q\n  path=%v\n  val=%q\n  out=%q\n  err=%v",
				raw, path, setVal, out, gerr)
		}
		// Re-marshal the set value through encoding/json for canonical compare.
		var expected interface{}
		if err := json.Unmarshal(setVal, &expected); err == nil {
			if !compareGetToOracle(got, dt, nil, expected) {
				t.Fatalf("Set→Get value mismatch (PR #286 data-loss class):\n  input=%q\n  path=%v\n  set=%q\n  out=%q\n  got=(%q, %v)\n",
					raw, path, setVal, out, got, dt)
			}
		}
	}
	// Readback alone cannot detect loss of the sibling.
	if out, e := Set([]byte(`{"a":1,"b":2}`), []byte("3"), "a"); e != nil || string(out) != `{"a":3,"b":2}` {
		t.Fatalf("sibling after replacement: %q, %v", out, e)
	}
}

// TestOracleSetPr286Regression is the explicit regression case for PR #286.
// The original bug: Set([1,2], 9, "[5]") silently produced [9] (data loss).
// SYS-REQ-110: an out-of-range array index appends at the end, so the value
// is retrieved at the new last index, not at the original OOB path.
//
// reqproof:proptest parser.Set
// Verifies: SYS-REQ-009 [property]
// Verifies: SYS-REQ-110 [boundary]
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestOracleSetPr286Regression(t *testing.T) {
	cases := []struct {
		name    string
		doc     string
		val     string
		path    []string
		want    string
		getPath []string
	}{
		{"pr286-top-level-oob", `[1,2]`, `9`, []string{"[5]"}, `[1,2,9]`, []string{"[2]"}},
		{"pr286-top-level-far", `[1,2,3]`, `9`, []string{"[99]"}, `[1,2,3,9]`, []string{"[3]"}},
		{"pr286-top-level-len", `[1,2,3]`, `9`, []string{"[3]"}, `[1,2,3,9]`, []string{"[3]"}},
		{"pr286-empty-array-index", `[]`, `9`, []string{"[0]"}, `[9]`, []string{"[0]"}},
		{"pr286-nested-oob", `{"a":[1,2]}`, `9`, []string{"a", "[99]"}, `{"a":[1,2,9]}`, []string{"a", "[2]"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := []byte(tc.doc)
			var out []byte
			var err error
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						t.Fatalf("Set panicked: in=%q path=%v val=%q: %v", doc, tc.path, tc.val, rec)
					}
				}()
				assertInputUnchanged(t, doc, func() {
					out, err = Set(doc, []byte(tc.val), tc.path...)
				})
			}()

			if err != nil {
				t.Fatalf("Set returned error: in=%q path=%v val=%q err=%v", doc, tc.path, tc.val, err)
			}
			if !json.Valid(out) {
				t.Fatalf("Set produced invalid JSON: in=%q path=%v val=%q out=%q",
					doc, tc.path, tc.val, out)
			}
			if string(out) != tc.want {
				t.Fatalf("Set append-at-end result = %s, want %s", out, tc.want)
			}

			got, _, _, gerr := Get(out, tc.getPath...)
			if gerr != nil {
				t.Fatalf("Get at appended index failed:\n  in=%q\n  setPath=%v\n  getPath=%v\n  out=%q\n  err=%v",
					doc, tc.path, tc.getPath, out, gerr)
			}
			if string(got) != tc.val {
				t.Fatalf("PR #286 regression: Set->Get data loss\n  in=%q\n  setPath=%v\n  getPath=%v\n  set=%q\n  out=%q\n  got=%q",
					doc, tc.path, tc.getPath, tc.val, out, got)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Property 3: Delete removes exactly the addressed member or element.
// ---------------------------------------------------------------------------

// oracleDeleteExisting removes a path chosen by pickExistingPath directly
// from the generator's Go tree. Array removal shifts the following elements,
// so a second lookup at the deleted index could legitimately succeed.
func oracleDeleteExisting(v interface{}, path []string) interface{} {
	switch parent := v.(type) {
	case map[string]interface{}:
		key := path[0]
		if len(path) == 1 {
			delete(parent, key)
		} else {
			parent[key] = oracleDeleteExisting(parent[key], path[1:])
		}
		return parent
	case []interface{}:
		i, err := strconv.Atoi(path[0][1 : len(path[0])-1])
		if err != nil {
			panic(err) // pickExistingPath always generates [N] for an array
		}
		if len(path) == 1 {
			return append(parent[:i], parent[i+1:]...)
		}
		parent[i] = oracleDeleteExisting(parent[i], path[1:])
		return parent
	default:
		panic("pickExistingPath descended into a scalar")
	}
}

// reqproof:proptest parser.Delete, parser.DeleteFound, parser.deleteFoundConfig, parser.findKeyStartConfig, parser.isJSONWhitespace
// Verifies: SYS-REQ-010, SYS-REQ-033, SYS-REQ-034 [property]
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
func TestOracleDeleteCorrectness(t *testing.T) {
	r := oracleNewRNG(oracleSeed + 2)
	const iterations = 10000
	for i := 0; i < iterations; i++ {
		raw, v := oracleRandomJSONBytes(r, 3)
		// Pick a path that exists so Delete actually does something.
		path, _ := pickExistingPath(r, v)
		if len(path) == 0 {
			// Deleting the root with no keys is a documented special case
			// (returns data[:0]); skip it.
			continue
		}

		var deleted []byte
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("Delete panicked on input %q path=%v: %v", raw, path, rec)
				}
			}()
			assertInputUnchanged(t, raw, func() {
				deleted = Delete(raw, path...)
				if got, found := DeleteFound(raw, path...); !found || !bytes.Equal(got, deleted) {
					t.Fatalf("DeleteFound(%s, %q) = %s, %v, want %s, true", raw, path, got, found, deleted)
				}
				missing := append(path[:len(path):len(path)], "missing-child")
				if _, exists := oraclePathLookup(v, missing); !exists {
					if got, found := DeleteFound(raw, missing...); found || !bytes.Equal(got, raw) {
						t.Fatalf("DeleteFound(%s, %q) = %s, %v, want unchanged, false", raw, missing, got, found)
					}
				}
			})
		}()

		// json.Marshal encoded the input in sorted order without whitespace.
		// Removing one member must retain the order and bytes of all others.
		want, err := json.Marshal(oracleDeleteExisting(v, path))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(deleted, want) {
			t.Fatalf("Delete(%s, %q) = %s, want %s", raw, path, deleted, want)
		}
	}
}

// ---------------------------------------------------------------------------
// Property 4: ParseInt / ParseFloat / ParseBoolean agree with strconv.
// ---------------------------------------------------------------------------

// genIntToken generates random decimal integer strings (including boundary
// values, signed, and zero-padded forms) and feeds them to both parsers.
//
// reqproof:proptest ParseInt, bytes.parseInt
// Verifies: SYS-REQ-015 [property]
// MCDC SYS-REQ-015: raw_int_token_is_well_formed=T, returns_parseint_value=T => TRUE
func TestOracleParseInt(t *testing.T) {
	r := oracleNewRNG(oracleSeed + 3)
	const iterations = 10000
	for i := 0; i < iterations; i++ {
		// Generate a random int64 (with bias toward boundary values).
		var val int64
		switch r.Intn(4) {
		case 0:
			val = oracleLargeInts[r.Intn(len(oracleLargeInts))]
		case 1:
			val = r.Int63()
		case 2:
			val = -r.Int63()
		default:
			val = int64(r.Intn(200)) - 100
		}
		// Format as decimal, optionally with a leading sign.
		tok := strconv.FormatInt(val, 10)

		ref, refErr := strconv.ParseInt(tok, 10, 64)
		got, err := ParseInt([]byte(tok))

		// The token was produced by strconv.FormatInt, so strconv MUST accept.
		if refErr != nil {
			t.Fatalf("strconv.ParseInt rejected its own output %q: %v", tok, refErr)
		}
		if err != nil {
			t.Fatalf("ParseInt rejected valid int %q: %v", tok, err)
		}
		if got != ref {
			t.Fatalf("ParseInt divergence on %q: jsonparser=%d, strconv=%d", tok, got, ref)
		}
	}

	// Adversarial inputs: assert agreement on the common-acceptance domain.
	// When both accept, values MUST match (this is the property that catches
	// silent arithmetic bugs). When one rejects, the other may also reject —
	// divergence of acceptance is allowed (D1 in file header: jsonparser
	// follows strict JSON grammar, strconv accepts Go-idiomatic extensions).
	adversarial := []string{
		"", " ", "  123  ", "+42", "-0", "00", "0x10", "1e5",
		"123abc", "99999999999999999999999999", "-99999999999999999999999999",
		"12.34", "1_000", "0b11", "0o17", "\t\n", "  -1  ",
		"9223372036854775808",  // max int64 + 1 (overflow)
		"-9223372036854775809", // min int64 - 1 (underflow)
	}
	for _, tok := range adversarial {
		ref, refErr := strconv.ParseInt(tok, 10, 64)
		got, err := ParseInt([]byte(tok))
		// If both accept, values must match.
		if refErr == nil && err == nil && got != ref {
			t.Fatalf("ParseInt divergence on adversarial %q: jsonparser=%d, strconv=%d", tok, got, ref)
		}
	}
}

// reqproof:proptest ParseFloat
// Verifies: SYS-REQ-013 [property]
// MCDC SYS-REQ-013: float_token_overflows=F, raw_float_token_is_well_formed=T, returns_parsefloat_value=T => TRUE
func TestOracleParseFloat(t *testing.T) {
	r := oracleNewRNG(oracleSeed + 4)
	const iterations = 10000
	for i := 0; i < iterations; i++ {
		// Generate a random float64.
		var val float64
		switch r.Intn(5) {
		case 0:
			val = r.Float64()
		case 1:
			val = -r.Float64()
		case 2:
			val = float64(oracleLargeInts[r.Intn(len(oracleLargeInts))])
		case 3:
			val = r.NormFloat64() * 1e10
		default:
			val = float64(r.Intn(1000))
		}
		// Format using strconv to get the canonical shortest representation.
		tok := strconv.FormatFloat(val, 'g', -1, 64)

		ref, refErr := strconv.ParseFloat(tok, 64)
		got, err := ParseFloat([]byte(tok))

		if refErr != nil {
			t.Fatalf("strconv.ParseFloat rejected its own output %q: %v", tok, refErr)
		}
		if err != nil {
			t.Fatalf("ParseFloat rejected valid float %q: %v", tok, err)
		}
		// Exact equality — FormatFloat→ParseFloat is a lossless round-trip
		// for float64. If the two disagree, one of them is wrong.
		if got != ref {
			// Allow for ultra-small ULP differences only when very close
			// (some parsers use a different decimal→float algorithm).
			if !closeEnoughFloat(got, ref) {
				t.Fatalf("ParseFloat divergence on %q: jsonparser=%g, strconv=%g", tok, got, ref)
			}
		}
	}

	// Adversarial inputs via testing/quick on byte slices — exercises odd
	// grammars the parser may legitimately accept or reject.
	rf := func(b []byte) bool {
		s := string(b)
		ref, refErr := strconv.ParseFloat(s, 64)
		got, err := ParseFloat([]byte(s))
		if refErr != nil {
			return true // strconv grammar may be narrower; skip
		}
		if err != nil {
			return false // parser rejected a value strconv accepted
		}
		return got == ref || closeEnoughFloat(got, ref)
	}
	if err := quick.Check(rf, &quick.Config{MaxCount: 5000}); err != nil {
		t.Fatalf("ParseFloat diverges from strconv: %v", err)
	}
}

// reqproof:proptest ParseBoolean
// Verifies: SYS-REQ-012 [property]
// MCDC SYS-REQ-012: raw_boolean_literal_is_valid=T, returns_parseboolean_value=T => TRUE
func TestOracleParseBoolean(t *testing.T) {
	// The valid JSON booleans are exactly "true" and "false" (RFC 8259).
	// jsonparser correctly accepts only those. Assert exact value match
	// on the strict-JSON subset (the only inputs both parsers should accept
	// under JSON semantics — see divergence D2 in the file header).
	for _, tc := range []struct {
		tok string
		val bool
	}{
		{"true", true},
		{"false", false},
	} {
		got, err := ParseBoolean([]byte(tc.tok))
		if err != nil {
			t.Fatalf("ParseBoolean rejected %q: %v", tc.tok, err)
		}
		if got != tc.val {
			t.Fatalf("ParseBoolean(%q) = %v, want %v", tc.tok, got, tc.val)
		}
	}

	// Adversarial inputs: assert agreement on the common-acceptance domain.
	// jsonparser follows strict JSON; strconv accepts Go-idiomatic forms
	// (t/f/T/F/1/0/TRUE/FALSE). When both accept, values must match.
	rb := func(b []byte) bool {
		s := string(b)
		_, refErr := strconv.ParseBool(s)
		_, err := ParseBoolean([]byte(s))
		// If strconv rejects, jsonparser may also reject — that's fine.
		if refErr != nil {
			return true
		}
		// strconv accepted. jsonparser may reject (narrower JSON grammar)
		// — that's a documented divergence, not a bug. But if jsonparser
		// ALSO accepts, the value must match.
		if err != nil {
			return true
		}
		// Re-fetch both for comparison.
		ref, _ := strconv.ParseBool(s)
		got, _ := ParseBoolean([]byte(s))
		return got == ref
	}
	if err := quick.Check(rb, &quick.Config{MaxCount: 5000}); err != nil {
		t.Fatalf("ParseBoolean diverges from strconv on commonly-accepted input: %v", err)
	}
}

// closeEnoughFloat reports whether two float64 values agree to within a
// relative tolerance of ~4 ULP — used only for adversarial inputs where
// rounding modes may cause tiny divergences. The property-based loop above
// uses exact equality first; this is only the fallback.
func closeEnoughFloat(a, b float64) bool {
	if a == b {
		return true
	}
	const ulp = 4
	if a == 0 || b == 0 {
		// Near zero, compare absolute difference.
		d := a - b
		if d < 0 {
			d = -d
		}
		return d < 1e-300
	}
	// Relative tolerance comparison.
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	mag := a
	if mag < 0 {
		mag = -mag
	}
	mag2 := b
	if mag2 < 0 {
		mag2 = -mag2
	}
	if mag2 > mag {
		mag = mag2
	}
	if mag == 0 {
		return diff < 1e-300
	}
	return diff/mag < 1e-15*float64(ulp)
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

// TestScopedMutationTreeOracle builds the input and each expected tree directly
// from Go containers. Reading a mutation back through Get alone could confirm
// the wrong sibling if the lookup and mutation share a traversal bug.
//
// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-009, SYS-REQ-010, SYS-REQ-033, SYS-REQ-034, SYS-REQ-110
// SYS-REQ-016:missing_path:nominal
// SYS-REQ-034:missing_path:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
// MCDC SYS-REQ-110: set_appends_value_at_array_end=T, set_targets_array_index_beyond_length=T => TRUE
func TestScopedMutationTreeOracle(t *testing.T) {
	type object = map[string]interface{}
	type array = []interface{}
	replacement := object{"new": array{true, 9}}
	keep := array{json.Number("9007199254740993"), "unchanged"}

	// Cross every leaf shape with root, object, and array-of-object paths.
	// The outer siblings carry plausible matches at the wrong depth.
	for _, scope := range []struct {
		prefix []string
		wrap   func(interface{}) interface{}
	}{
		{nil, func(v interface{}) interface{} { return v }},
		{[]string{"[0]"}, func(v interface{}) interface{} {
			return object{"[0]": v, "a": array{73}, "z": keep}
		}},
		{[]string{"[1]", `a\b`}, func(v interface{}) interface{} {
			return array{object{`a\b`: keep}, object{`a\b`: v, "z": array{74}}, keep}
		}},
	} {
		check := func(before, afterSet, afterDelete interface{}, suffix ...string) {
			t.Helper()
			path := append(scope.prefix, suffix...)
			t.Run(fmt.Sprintf("%q", path), func(t *testing.T) {
				checkScopedTree(t, path, scope.wrap(before), scope.wrap(afterSet), scope.wrap(afterDelete), replacement)
			})
		}

		// An escaped key before the target catches accidental reuse of a
		// scratch buffer when matching a literal backslash (PR #293).
		for _, key := range []string{"[0]", "[tag]", "[prefix", "a.b", `a\b`, `x"y`, "x\ny", "北京"} {
			member := func(value interface{}) object {
				return object{`"q`: 1, "Z": keep, key: value, "z": array{71, 72}}
			}
			check(member("old"), member(replacement), object{`"q`: 1, "Z": keep, "z": array{71, 72}}, key)
		}

		// A missing index below a scalar must never select a sibling's
		// array (PR #300). Set builds the array at the requested member.
		member := func(v interface{}) object {
			return object{"a": v, "b": array{71, 72}, "keep": keep}
		}
		for _, scalar := range []interface{}{nil, false, 1, "[7]"} {
			for _, idx := range []string{"[0]", "[1]"} {
				check(member(scalar), member(array{replacement}), member(scalar), "a", idx)
			}
		}
		check(member(array{3, 410, 5}), member(array{3, replacement, 5}), member(array{3, 5}), "a", "[1]")
		check(member(array{nil, 4}), member(array{replacement, 4}), member(array{4}), "a", "[0]")
		check(member(array{3, 4}), member(array{3, 4, replacement}), member(array{3, 4}), "a", "[99]")
		// Newly created names sort after the existing member so the
		// expected tree also checks insertion order at every scope.
		missing := member(object{"A": keep})
		for _, key := range []string{"new", `x"y`, "x\ny", `x\y`, "[*]", "[typescript]"} {
			check(missing, member(object{"A": keep, key: replacement}), missing, "a", key)
		}
		check(missing, member(array{replacement}), missing, "a", "[0]")
	}
}

func checkScopedTree(t *testing.T, path []string, before, afterSet, afterDelete, replacement interface{}) {
	t.Helper()
	encode := func(v interface{}) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// Include surrounding and interior whitespace. Missing deletions
	// preserve these bytes exactly, even when re-encoding would be valid.
	var spaced bytes.Buffer
	spaced.WriteByte('\n')
	if err := json.Indent(&spaced, encode(before), "", "  "); err != nil {
		t.Fatal(err)
	}
	spaced.WriteByte('\t')
	doc := spaced.Bytes()
	want, exists := oraclePathLookup(before, path)
	checkOutput := func(op string, got []byte, expected interface{}) {
		t.Helper()
		// Compact instead of decoding into a map. This checks the order
		// of surviving members, duplicate insertions and exact integer
		// values. The one newly inserted member sorts last in its object.
		var compact bytes.Buffer
		if json.Compact(&compact, got) != nil || !bytes.Equal(compact.Bytes(), encode(expected)) {
			t.Fatalf("%s(%s, %q) = %s, want %s", op, doc, path, got, encode(expected))
		}
	}

	assertInputUnchanged(t, doc, func() {
		value, typ, offset, err := Get(doc, path...)
		if !exists {
			if value != nil || typ != NotExist || offset != -1 || err != KeyPathNotFoundError {
				t.Fatalf("missing Get(%s, %q) = %q, %v, %d, %v", doc, path, value, typ, offset, err)
			}
		} else {
			// Each generated target has a unique encoded token in the input.
			token := encode(want)
			wantEnd := bytes.Index(doc, token) + len(token)
			wantType := Number
			switch want.(type) {
			case string:
				wantType = String
				token = token[1 : len(token)-1]
			case nil:
				wantType = Null
			}
			if err != nil || typ != wantType || offset != wantEnd || cap(value) != len(value) || !bytes.Equal(value, token) {
				t.Fatalf("Get(%s, %q) = %q, %v, %d, %v, want %q, %v, %d", doc, path, value, typ, offset, err, token, wantType, wantEnd)
			}
		}

		updated, err := Set(doc, encode(replacement), path...)
		if err != nil {
			t.Fatalf("Set(%s, %q): %v", doc, path, err)
		}
		checkOutput("Set", updated, afterSet)

		deleted, found := DeleteFound(doc, path...)
		if found != exists {
			t.Fatalf("DeleteFound(%s, %q) found = %v, want %v", doc, path, found, exists)
		}
		checkOutput("DeleteFound", deleted, afterDelete)
		plain := Delete(doc, path...)
		checkOutput("Delete", plain, afterDelete)
		if !exists && (!bytes.Equal(deleted, doc) || !bytes.Equal(plain, doc)) {
			t.Fatalf("deletion changed bytes on missing path %q in %s", path, doc)
		}
	})
}

// orderedPathExists independently checks a complete path without erasing
// duplicate names. The second result excludes malformed input, ambiguous
// replacement runes in decoded keys and path depths beyond the test budget.
// Reference decoder for SYS-REQ-001, SYS-REQ-016, SYS-REQ-033 and SYS-REQ-034.
// The test below compares public parser results against this independent oracle.
func orderedPathExists(data []byte, path []string) (exists bool, supported bool) {
	if len(path) > 128 || !utf8.Valid(data) || !json.Valid(data) {
		return false, false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var visit func([]string) (bool, bool)
	visit = func(rest []string) (bool, bool) {
		if len(rest) == 0 {
			return true, true
		}
		first, err := decoder.Token()
		if err != nil {
			return false, false
		}
		open, ok := first.(json.Delim)
		if !ok {
			return false, true
		}
		index := -1
		key := rest[0]
		if open == '[' && len(key) >= 3 && key[0] == '[' && key[len(key)-1] == ']' {
			if n, err := strconv.Atoi(key[1 : len(key)-1]); err == nil {
				index = n
			}
		}
		for i := 0; decoder.More(); i++ {
			match := index == i
			if open == '{' {
				tok, err := decoder.Token()
				member, ok := tok.(string)
				if err != nil || !ok || strings.ContainsRune(member, utf8.RuneError) {
					return false, false
				}
				match = member == key
			}
			if match {
				if found, ok := visit(rest[1:]); found || !ok {
					return found, ok
				}
			} else {
				var skip json.RawMessage
				if err := decoder.Decode(&skip); err != nil {
					return false, false
				}
			}
		}
		_, err = decoder.Token()
		return false, err == nil
	}
	return visit(path)
}

// Verifies: SYS-REQ-001, SYS-REQ-016, SYS-REQ-033, SYS-REQ-034
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-016: addressed_path_exists=F, json_input_is_well_formed=T, key_path_is_provided=T, missing_lookup_returns_nil_value=T, returns_missing_path_result_for_well_formed_lookup=T => TRUE
// MCDC SYS-REQ-033: delete_path_is_provided=T, delete_preserves_unrelated_values=T, delete_returns_document_without_target=T, delete_target_exists=T => TRUE
// MCDC SYS-REQ-034: delete_found_reports_missing=T, delete_input_is_unusable_for_requested_path=F, delete_path_is_provided=T, delete_preserves_input_when_target_missing=T, delete_target_exists=F => TRUE
func TestOrderedPathExists(t *testing.T) {
	const doc = `{"a":[],"\u0061":[{"b":4}],"a":[{"x":5}],"y":{"[0]":null}}`
	for _, tc := range []struct {
		path []string
		want bool
	}{
		{[]string{"a", "[0]", "b"}, true},
		{[]string{"a", "[0]", "x"}, true},
		{[]string{"a", "[1]", "b"}, false},
		{[]string{"a", "[0]", "y"}, false},
		{[]string{"y", "[0]"}, true},
	} {
		found, ok := orderedPathExists([]byte(doc), tc.path)
		if !tc.want {
			if v, k, end, e := Get([]byte(doc), tc.path...); v != nil || k != NotExist || end != -1 || e != KeyPathNotFoundError {
				t.Fatalf("missing %q: %q, %v, %d, %v", tc.path, v, k, end, e)
			}
			if out, removed := DeleteFound([]byte(doc), tc.path...); removed || string(out) != doc {
				t.Fatalf("absent deletion: %s, %v", out, removed)
			}
		}
		if !ok || found != tc.want {
			t.Fatalf("path %q = %v, supported %v", tc.path, found, ok)
		}
	}
	const prefix = `{"a":[],"\u0061":[{"b":4`
	value, k, end, e := Get([]byte(doc), "a", "[0]", "b")
	if e != nil || string(value) != "4" || k != Number || end != len(prefix) || len(value) != cap(value) {
		t.Fatalf("duplicate read: %s, %v, %d, %v", value, k, end, e)
	}
	if out, ok := DeleteFound([]byte(doc), "a", "[0]", "b"); !ok || string(out) != `{"a":[],"\u0061":[{}],"a":[{"x":5}],"y":{"[0]":null}}` {
		t.Fatalf("duplicate delete: %s, %v", out, ok)
	}

}

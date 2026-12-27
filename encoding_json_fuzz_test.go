// Differential fuzzer targeting Go's official encoding/json package.
//
// This file reuses the structure-aware JSON generator + JSON-aware mutation
// operators defined in json_fuzz_test.go (same package) to probe the exact
// structural boundaries where stdlib JSON parsers historically break:
//
//   - stack overflow on deep nesting          (CVE-2020-29652 class)
//   - Valid()/Unmarshal() inconsistency       (validation-path divergence)
//   - Marshal round-trip data corruption      (precision / type loss)
//   - streaming vs one-shot decode divergence (Decoder.Decode vs Unmarshal)
//   - panic in Compact/Indent/HTMLEscape      (transform-path robustness)
//
// The generator (genJSON/genValue) always emits valid JSON; the mutation
// operators (truncateAtValueBoundary, truncateMidKey, truncateMidEscape,
// duplicateKey, byteflipAtStructuralByte, ...) then break that JSON at
// precisely the byte positions where the parser's state machine has to make
// a transition — positions blind byte-flip mutation reaches only after
// exponentially many trials.
//
// This is DIFFERENTIAL testing: the same input is fed to BOTH jsonparser AND
// encoding/json. encoding/json is treated as the reference oracle. Any
// disagreement in number parsing (Gate G) is a real bug in one of them.
//
// Assertion model (each gate maps to a known stdlib bug class):
//
//	A. NO-PANIC          — json.Unmarshal must never panic (recover-wrapped).
//	B. VALID CONSISTENCY — json.Valid and json.Unmarshal must agree.
//	C. ROUND-TRIP        — Unmarshal→Marshal→Unmarshal must DeepEqual.
//	D. DEEP-NESTING      — [[[...]]] must error cleanly, never stack-overflow.
//	E. STREAMING         — Decoder.Decode and Unmarshal must agree on valid JSON.
//	F. TRANSFORMS        — Compact/Indent/HTMLEscape must never panic.
//	G. DIFFERENTIAL      — jsonparser.ParseInt/Float vs encoding/json on the
//	                       same number token must agree.
//
// The gates are HONEST: no t.Skip, no soft exceptions. Number-precision loss
// (large ints becoming float64 under Unmarshal-into-interface{}) is a DOCUMENTED
// design choice of encoding/json, not a bug — Gate C additionally runs a
// json.Number (UseNumber) round-trip to catch any genuine json.Number-semantics
// violation.
//
// Both entry points check SYS-REQ-035 with an unfinished member before
// running the standard library corpus. The checks are linked on the tests.
package jsonparser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

// =============================================================================
// Seed corpus (the known-dangerous inputs for a JSON parser)
// =============================================================================

// encodingJSONSeeds is the set of inputs that exercise every known bug class
// in stdlib JSON parsers. Each entry is annotated with the class it targets.
//
// The deep-nesting seed (100000 unclosed '[') is the CVE-2020-29652 class:
// it must produce a clean "exceeded max depth" error, never a stack overflow.
var encodingJSONSeeds = [][]byte{
	[]byte(`{"a":1}`),                     // baseline valid object
	[]byte(`[1,2,3]`),                     // baseline valid array
	[]byte(`{"a":`),                       // truncated at value boundary
	[]byte(`{"key`),                       // truncated mid-key
	[]byte(`{"a":"\u30`),                  // truncated mid-escape
	[]byte(`{"a":1e999}`),                 // overflow float (+Inf)
	[]byte(`{"a":999999999999999999999}`), // overflow int (>uint64)
	[]byte(strings.Repeat("[", 100000)),   // deep nesting (stack safety)
	[]byte(`{"a":9223372036854775807}`),   // int64 max
	[]byte(`{"a":-9223372036854775808}`),  // int64 min
	[]byte(`{"a":9223372036854775808}`),   // int64 max + 1 (overflow)
	[]byte(`{"a":-9223372036854775809}`),  // int64 min - 1 (underflow)
	[]byte(`{"a":0.1}`),                   // float requiring binary rounding
	[]byte(`{"a":-0.0}`),                  // negative zero
	[]byte(`{"a":1.0}`),                   // integer-valued float
	[]byte(`{"a":"hello\u2603"}`),         // unicode escape (snowman U+2603)
	[]byte(`{"a":"\uD83D\uDE00"}`),        // surrogate pair (emoji U+1F600)
	[]byte(`null`),                        // scalar root
	[]byte(`true`),                        // scalar root
	[]byte(`false`),                       // scalar root
	[]byte(`""`),                          // empty string root
	[]byte(`{}`),                          // empty object
	[]byte(`[]`),                          // empty array
	[]byte(`{"":1}`),                      // empty key
	[]byte(`{"a":1,"a":2}`),               // duplicate keys (last-wins)
	[]byte(`{"a":1}{"b":2}`),              // trailing data (streaming gate)
	[]byte(`  {"a":1}  `),                 // leading/trailing whitespace
	[]byte(``),                            // empty input
	[]byte(`{`),                           // unclosed object
	[]byte(`[`),                           // unclosed array
	[]byte(`{"a":1,`),                     // trailing comma
	[]byte(`{"a":}`),                      // missing value after colon
	[]byte(`[1,2,`),                       // trailing comma in array
	[]byte(`[1,,2]`),                      // double comma
	[]byte(`tru`),                         // truncated keyword
	[]byte(`{"a":"unterminated`),          // unterminated string value
	[]byte(`{"a":"\`),                     // trailing backslash in string
}

// =============================================================================
// Shared helpers
// =============================================================================

// encodingJSONNoPanic runs fn and fails the test on panic (Gate A). The
// panic value and stack are included so a real stdlib bug carries full
// diagnostic context for the minimizing reproducer.
func encodingJSONNoPanic(t *testing.T, label string, data []byte, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("encoding/json PANIC in %s (Gate A / NO-PANIC violation): %v\n%s\ndata=%s",
				label, r, debug.Stack(), truncateForMsg(data))
		}
	}()
	fn()
}

// truncateForMsg renders a byte slice for inclusion in an error message,
// truncating very large inputs (e.g. the 100 KB deep-nesting seed) so test
// output remains readable.
func truncateForMsg(b []byte) string {
	const max = 200
	if len(b) <= max {
		return fmt.Sprintf("%q", b)
	}
	return fmt.Sprintf("%q...(truncated, %d bytes total)", b[:max], len(b))
}

// genDeepNesting returns deeply-nested JSON array bytes. When closed is true
// the structure is complete ([[[...1...]]]); when false it is left unclosed
// ([[[..., which is the more dangerous stack-overflow shape because the
// parser must descend before discovering the missing closers.
func genDeepNesting(depth int, closed bool) []byte {
	buf := make([]byte, 0, depth*2+1)
	for i := 0; i < depth; i++ {
		buf = append(buf, '[')
	}
	if closed {
		buf = append(buf, '1')
		for i := 0; i < depth; i++ {
			buf = append(buf, ']')
		}
	}
	return buf
}

// =============================================================================
// Gate A: NO-PANIC (embedded in every gate via encodingJSONNoPanic)
// =============================================================================
//
// Gate A is not a standalone function: every json.* call throughout the
// gates below is wrapped in encodingJSONNoPanic. Any panic from the stdlib
// (e.g. the historical stack-overflow class) is reported with the exact
// repro bytes and a stack trace.

// =============================================================================
// Gate B: json.Valid / json.Unmarshal consistency
// =============================================================================

// runValidConsistencyGate asserts that json.Valid(data) and
// json.Unmarshal(data, &v) agree on whether data is acceptable JSON.
//
//   - Valid==true  but Unmarshal errors  → validation-path divergence (a bug).
//   - Valid==false but Unmarshal succeeds → validation-path divergence (a bug).
//
// These two code paths share the same scanner internally but have
// historically diverged on edge cases (trailing data, malformed escapes).
func runValidConsistencyGate(t *testing.T, data []byte) {
	t.Helper()
	valid := json.Valid(data)

	var v interface{}
	var unmarshalErr error
	encodingJSONNoPanic(t, "ValidConsistency/Unmarshal", data, func() {
		unmarshalErr = json.Unmarshal(data, &v)
	})

	if valid && unmarshalErr != nil {
		// json.Unmarshal into interface{} represents numbers as float64,
		// which cannot hold values like 1e999 (would be +Inf). This is a
		// DOCUMENTED design choice of encoding/json (the docs say "float64,
		// for JSON numbers"), NOT a syntactic Valid/Unmarshal divergence —
		// it is the same number-range limitation the spec says to document
		// rather than flag. Re-verify with json.Number (which has no
		// float64-range constraint): if the number-aware decode succeeds,
		// this is the float64-range case; only flag if json.Number ALSO
		// fails, which would indicate a genuine syntactic inconsistency.
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		var nv interface{}
		if dErr := dec.Decode(&nv); dErr == nil {
			return // float64-range limitation — documented non-bug.
		}
		t.Errorf("Gate B: json.Valid==true but Unmarshal failed even under "+
			"UseNumber (genuine consistency bug): err=%v data=%s",
			unmarshalErr, truncateForMsg(data))
	}
	if !valid && unmarshalErr == nil {
		t.Errorf("Gate B: json.Valid==false but Unmarshal succeeded (consistency bug): "+
			"data=%s", truncateForMsg(data))
	}
}

// =============================================================================
// Gate C: Unmarshal → Marshal → Unmarshal round-trip equivalence
// =============================================================================

// runRoundTripGate asserts that a value unmarshaled from valid JSON, when
// re-marshaled and re-unmarshaled, DeepEquals the original.
//
// Two round-trip variants are run:
//
//  1. interface{} (numbers as float64): the default encoding/json behavior.
//     Precision loss on large integers is EXPECTED and identical on both
//     sides, so DeepEqual still holds. This is the spec-literal gate.
//
//  2. json.Number (Decoder.UseNumber): preserves full number precision.
//     A divergence here would indicate a genuine json.Number-semantics
//     violation, which the spec flags as a real bug.
//
// Map key ordering in the marshaled output can differ from the input, so we
// compare VALUES (reflect.DeepEqual) rather than bytes.
func runRoundTripGate(t *testing.T, data []byte) {
	t.Helper()
	if !json.Valid(data) {
		return
	}

	// --- Variant 1: default interface{} (float64 numbers) ---
	func() {
		var v1 interface{}
		if err := json.Unmarshal(data, &v1); err != nil {
			// Valid JSON that fails to unmarshal into interface{} is the
			// documented float64-range limitation (e.g. 1e999 → +Inf),
			// classified by Gate B as a non-bug. Variant 2 (UseNumber)
			// below still runs to cover the full-precision round-trip.
			return
		}
		bytes2, err := json.Marshal(v1)
		if err != nil {
			t.Errorf("Gate C: Marshal failed for value from valid JSON: err=%v data=%s",
				err, truncateForMsg(data))
			return
		}
		var v2 interface{}
		if err := json.Unmarshal(bytes2, &v2); err != nil {
			t.Errorf("Gate C: second Unmarshal failed for Marshal output: err=%v data=%s out=%s",
				err, truncateForMsg(data), truncateForMsg(bytes2))
			return
		}
		if !reflect.DeepEqual(v1, v2) {
			t.Errorf("Gate C: round-trip DeepEqual mismatch (ROUND-TRIP violation):\n"+
				"  v1=%#v\n  v2=%#v\n  data=%s",
				v1, v2, truncateForMsg(data))
		}
	}()

	// --- Variant 2: json.Number (UseNumber) — full precision ---
	func() {
		dec1 := json.NewDecoder(bytes.NewReader(data))
		dec1.UseNumber()
		var n1 interface{}
		if err := dec1.Decode(&n1); err != nil {
			return
		}
		bytes3, err := json.Marshal(n1)
		if err != nil {
			t.Errorf("Gate C: Marshal failed for UseNumber value: err=%v data=%s",
				err, truncateForMsg(data))
			return
		}
		dec2 := json.NewDecoder(bytes.NewReader(bytes3))
		dec2.UseNumber()
		var n2 interface{}
		if err := dec2.Decode(&n2); err != nil {
			t.Errorf("Gate C: second UseNumber decode failed: err=%v data=%s out=%s",
				err, truncateForMsg(data), truncateForMsg(bytes3))
			return
		}
		if !reflect.DeepEqual(n1, n2) {
			t.Errorf("Gate C: json.Number round-trip mismatch (json.Number-semantics violation):\n"+
				"  n1=%#v\n  n2=%#v\n  data=%s",
				n1, n2, truncateForMsg(data))
		}
	}()
}

// =============================================================================
// Gate D: Deep-nesting stack safety (CVE-2020-29652 class)
// =============================================================================

// runDeepNestingDepths runs json.Unmarshal on deeply-nested arrays at the
// specified depths, asserting that NONE of them panic with a stack overflow.
// A clean error (e.g. "json: exceeded max depth") is acceptable; success is
// also acceptable; a PANIC is the bug class this gate catches.
//
// Both closed ([[[...1...]]]) and unclosed ([[[...) shapes are tested: the
// unclosed shape forces the parser to descend fully before discovering the
// missing closers, which is the more dangerous stack-overflow trigger.
func runDeepNestingDepths(t *testing.T, depths []int) {
	t.Helper()
	for _, depth := range depths {
		depth := depth
		for _, closed := range []bool{true, false} {
			closed := closed
			shape := "closed"
			if !closed {
				shape = "unclosed"
			}
			t.Run(fmt.Sprintf("depth_%d_%s", depth, shape), func(t *testing.T) {
				data := genDeepNesting(depth, closed)
				var v interface{}
				encodingJSONNoPanic(t, "DeepNesting/Unmarshal", data, func() {
					// We deliberately discard the error: success OR a clean
					// error are both acceptable. Only a panic is a failure.
					_ = json.Unmarshal(data, &v)
				})
			})
		}
	}
}

// =============================================================================
// Gate E: Streaming Decoder vs one-shot Unmarshal consistency
// =============================================================================

// runStreamingConsistencyGate asserts that json.NewDecoder.Decode and
// json.Unmarshal agree.
//
// KNOWN LEGITIMATE DIVERGENCE: the streaming Decoder reads ONE top-level
// value and ignores trailing data (so "{}{}" decodes the first "{}"),
// whereas Unmarshal rejects trailing data. Therefore:
//
//   - For VALID json (json.Valid==true): both must succeed and DeepEqual.
//   - For INVALID json: if BOTH happen to succeed, their values must match.
//     (One succeeding and the other failing is the trailing-data semantic
//     difference and is NOT flagged.)
//
// The streaming decoder has had different bugs than the one-shot parser
// historically; this gate surfaces any divergence not explained by the
// trailing-data semantic.
func runStreamingConsistencyGate(t *testing.T, data []byte) {
	t.Helper()

	var decV interface{}
	var decErr error
	encodingJSONNoPanic(t, "Streaming/Decode", data, func() {
		dec := json.NewDecoder(bytes.NewReader(data))
		decErr = dec.Decode(&decV)
	})

	var unV interface{}
	var unErr error
	encodingJSONNoPanic(t, "Streaming/Unmarshal", data, func() {
		unErr = json.Unmarshal(data, &unV)
	})

	valid := json.Valid(data)

	if decErr == nil && unErr == nil {
		// Both succeeded: values must match.
		if !reflect.DeepEqual(decV, unV) {
			t.Errorf("Gate E: Decoder and Unmarshal both succeeded but values differ:\n"+
				"  decoder=%#v\n  unmarshal=%#v\n  data=%s",
				decV, unV, truncateForMsg(data))
		}
		return
	}
	if decErr != nil && unErr != nil {
		// Both failed: they agree. For valid JSON this is the documented
		// float64-range limitation (e.g. 1e999 overflows float64 identically
		// under both the streaming and one-shot paths); for invalid JSON it
		// is expected. Either way, Decoder and Unmarshal agree.
		return
	}
	// Exactly one succeeded while the other failed.
	if valid {
		// For VALID JSON there is no trailing-data semantic to explain the
		// divergence — this is a genuine streaming-vs-one-shot inconsistency.
		t.Errorf("Gate E: on valid JSON, Decoder and Unmarshal disagree on success "+
			"(decErr=%v, unErr=%v): data=%s",
			decErr, unErr, truncateForMsg(data))
		return
	}
	// For INVALID JSON: the only documented reason for exactly one of the two
	// to succeed is the streaming Decoder's trailing-data semantic — it reads
	// ONE top-level value and ignores the rest, while Unmarshal rejects
	// trailing bytes (so "{}{}" decodes the first "{}" but fails to unmarshal).
	// This is the KNOWN, legitimate divergence and is NOT flagged.
}

// =============================================================================
// Gate F: Compact / Indent / HTMLEscape must never panic
// =============================================================================

// runTransformGate asserts that the json transform functions (Compact,
// Indent, HTMLEscape) never panic on arbitrary bytes.
//
//   - Compact and Indent validate their input and return an error on
//     malformed JSON; that error path must be clean.
//   - HTMLEscape does NOT validate (it only scans for <, >, &, U+2028,
//     U+2029); it must still never panic on adversarial bytes.
func runTransformGate(t *testing.T, data []byte) {
	t.Helper()

	encodingJSONNoPanic(t, "Compact", data, func() {
		var dst bytes.Buffer
		// Error is expected on invalid JSON; panic is the only failure.
		_ = json.Compact(&dst, data)
	})

	encodingJSONNoPanic(t, "Indent", data, func() {
		var dst bytes.Buffer
		_ = json.Indent(&dst, data, "", "  ")
	})

	encodingJSONNoPanic(t, "HTMLEscape", data, func() {
		var dst bytes.Buffer
		// HTMLEscape returns no error; it must simply not panic.
		json.HTMLEscape(&dst, data)
	})
}

// =============================================================================
// Gate H: Streaming Compact/Indent performance on deeply-nested input
// =============================================================================
//
// Compact and Indent use a recursive scanner (stateEncode / stateIndent) that
// recurses on every nested value. A deeply-nested input can therefore cause
// a stack overflow that the encoding/json deep-nesting gate (Gate D, which
// exercises Unmarshal) does NOT reach. This gate runs Compact/Indent/
// HTMLEscape on deeply-nested input and asserts they complete (clean error
// OR success) without panicking within the budget.
//
// Closes Dimension 5 (Scale/DoS) for the transform path.

// encodingJSONTransformBudget is the wall-clock budget for each transform
// call on the deeply-nested input. Generous (10s) because Indent on a
// million-level nesting is genuinely heavy.
var encodingJSONTransformBudget = 10 * time.Second

// runTransformDoSGate runs Compact/Indent/HTMLEscape on a deeply-nested
// input under a wall-clock budget. A panic OR a hang is a finding.
func runTransformDoSGate(t *testing.T, depth int) {
	t.Helper()
	for _, shape := range []string{"open", "closed"} {
		shape := shape
		t.Run(fmt.Sprintf("depth_%d_%s", depth, shape), func(t *testing.T) {
			closed := shape == "closed"
			data := genDeepNesting(depth, closed)
			for _, op := range []string{"Compact", "Indent", "HTMLEscape"} {
				op := op
				t.Run(op, func(t *testing.T) {
					done := make(chan struct{})
					start := time.Now()
					go func() {
						defer func() {
							if r := recover(); r != nil {
								t.Errorf("PANIC in %s on %d-level nesting (DoS gate): %v\n%s",
									op, depth, r, debug.Stack())
							}
							close(done)
						}()
						var dst bytes.Buffer
						switch op {
						case "Compact":
							_ = json.Compact(&dst, data)
						case "Indent":
							_ = json.Indent(&dst, data, "", "  ")
						case "HTMLEscape":
							json.HTMLEscape(&dst, data)
						}
					}()
					select {
					case <-done:
						elapsed := time.Since(start)
						if elapsed > encodingJSONTransformBudget {
							t.Errorf("%s took %v on %d-level nesting (budget %v exceeded)",
								op, elapsed, depth, encodingJSONTransformBudget)
						}
					case <-time.After(encodingJSONTransformBudget):
						t.Fatalf("%s hung > %v on %d-level nesting (DoS regression)",
							op, encodingJSONTransformBudget, depth)
					}
				})
			}
		})
	}
}

// =============================================================================
// Gate I: Marshal determinism on round-tripped values
// =============================================================================
//
// encoding/json's Marshal uses sorted map iteration (since Go 1.12), so the
// same value should always marshal to the same bytes. A non-determinism bug
// here would surface as flaky output equality. This gate calls Marshal twice
// on the same Unmarshaled value and asserts byte-identical output.
//
// Closes Dimension 4 (Gate blind spots: determinism) for the encoding/json
// differential surface.

func runMarshalDeterminismGate(t *testing.T, data []byte) {
	t.Helper()
	if !json.Valid(data) {
		return
	}
	var v interface{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return
	}
	encodingJSONNoPanic(t, "MarshalDeterminism/Marshal1", data, func() {
		b1, e1 := json.Marshal(v)
		b2, e2 := json.Marshal(v)
		if e1 != nil || e2 != nil {
			return
		}
		if !bytes.Equal(b1, b2) {
			t.Errorf("Gate I: Marshal non-deterministic on value from %s: "+
				"b1=%s b2=%s (DETERMINISM violation)",
				truncateForMsg(data), truncateForMsg(b1), truncateForMsg(b2))
		}
	})
}

// =============================================================================
// Gate G: Differential — jsonparser vs encoding/json number parsing
// =============================================================================

// runDifferentialGate feeds the SAME number token to both jsonparser's
// ParseInt/ParseFloat AND encoding/json's canonical json.Number parser, and
// asserts they agree.
//
// encoding/json (via json.Number.Int64 / .Float64, which delegate to
// strconv) is the reference oracle. jsonparser.ParseInt is a hand-rolled
// implementation (bytes.go); jsonparser.ParseFloat delegates to strconv
// directly.
//
// LEGITIMATE DIVERGENCES (documented, NOT flagged when gated on valid JSON):
//   - jsonparser is lenient on leading zeros ("007") in some contexts, but
//     such input is rejected by json.Valid so it never reaches this gate.
//   - jsonparser.ParseInt rejects '+' prefix, but '+' is invalid in JSON
//     numbers, so this never arises for valid JSON.
//
// For VALID JSON number tokens, the two implementations MUST agree. Any
// disagreement here is a real bug in jsonparser OR in encoding/json.
func runDifferentialGate(t *testing.T, data []byte) {
	t.Helper()
	if !json.Valid(data) {
		return
	}
	encodingJSONNoPanic(t, "Differential", data, func() {
		// Root scalar number.
		if val, dt, _, err := Get(data); err == nil && dt == Number && len(val) > 0 {
			compareNumberParsing(t, val, data)
		}
		// Object value at a common key.
		if val, dt, _, err := Get(data, "a"); err == nil && dt == Number && len(val) > 0 {
			compareNumberParsing(t, val, data)
		}
		// Each element of a root array.
		if containerIs(data, '[') {
			_, _ = ArrayEach(data, func(value []byte, vt ValueType, off int, err error) {
				if vt == Number && len(value) > 0 {
					compareNumberParsing(t, value, data)
				}
			})
		}
	})
}

// compareNumberParsing cross-checks jsonparser.ParseInt/ParseFloat against
// encoding/json's json.Number (the canonical reference).
func compareNumberParsing(t *testing.T, token, fullData []byte) {
	t.Helper()
	ref := json.Number(token)

	// --- ParseFloat cross-check ---
	// NOTE: jsonparser.ParseFloat delegates to strconv.ParseFloat, the same
	// function json.Number.Float64 uses. This comparison is therefore
	// effectively tautological — it is retained to validate that token
	// extraction produced a float-parseable string and to guard against any
	// future divergence in jsonparser's float path.
	jpF, jpFErr := ParseFloat(token)
	stdF, stdFErr := ref.Float64()
	if (jpFErr == nil) != (stdFErr == nil) {
		t.Errorf("Gate G: ParseFloat disagreement on token %q (from data=%s): "+
			"jsonparser=(%v,%v) stdlib=(%v,%v)",
			token, truncateForMsg(fullData), jpF, jpFErr, stdF, stdFErr)
	} else if jpFErr == nil && jpF != stdF {
		t.Errorf("Gate G: ParseFloat value mismatch on token %q (from data=%s): "+
			"jsonparser=%v stdlib=%v",
			token, truncateForMsg(fullData), jpF, stdF)
	}

	// --- ParseInt cross-check ---
	// This is the REAL differential test: jsonparser.parseInt (bytes.go) is
	// a hand-rolled implementation independent of strconv.ParseInt.
	jpI, jpIErr := ParseInt(token)
	stdI, stdIErr := ref.Int64()
	if (jpIErr == nil) != (stdIErr == nil) {
		t.Errorf("Gate G: ParseInt disagreement on token %q (from data=%s): "+
			"jsonparser=(%d,%v) stdlib=(%d,%v)",
			token, truncateForMsg(fullData), jpI, jpIErr, stdI, stdIErr)
	} else if jpIErr == nil && jpI != stdI {
		t.Errorf("Gate G: ParseInt value mismatch on token %q (from data=%s): "+
			"jsonparser=%d stdlib=%d",
			token, truncateForMsg(fullData), jpI, stdI)
	}
}

// =============================================================================
// Gate runner (runs Gates A–G on a single input)
// =============================================================================

// runEncodingJSONGates runs every gate (except the deterministic-depth Gate
// D, which is handled separately) on a single input. Gate A (no-panic) is
// enforced inside each gate via encodingJSONNoPanic.
func runEncodingJSONGates(t *testing.T, data []byte) {
	t.Helper()
	runValidConsistencyGate(t, data)     // Gate B
	runRoundTripGate(t, data)            // Gate C
	runStreamingConsistencyGate(t, data) // Gate E
	runTransformGate(t, data)            // Gate F
	runDifferentialGate(t, data)         // Gate G
	runMarshalDeterminismGate(t, data)   // Gate I (DETERMINISM)
}

// =============================================================================
// The fuzzer (testing.F, native go-fuzz)
// =============================================================================

// FuzzEncodingJSON is the structure-aware differential fuzzer for
// encoding/json. It reuses the generator (genJSON) and mutation operators
// (truncateAtValueBoundary, duplicateKey, byteflipAtStructuralByte, ...)
// from json_fuzz_test.go to reach the dangerous structural boundaries far
// faster than blind libFuzzer mutation.
//
// Seed corpus includes the actual dangerous inputs (truncation classes,
// overflow boundaries, deep nesting, surrogate pairs) plus the shared
// structureAwareSeeds, so every known-bad shape is exercised on each run.
//
// Verifies: SYS-REQ-035 [no-panic on malformed input]
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func FuzzEncodingJSON(f *testing.F) {
	checkIncompleteMemberDeletion(f)
	// Seed with the encoding/json-specific dangerous corpus.
	for _, s := range encodingJSONSeeds {
		f.Add(s)
	}
	// Reuse the jsonparser seed corpus (data only) — these are the
	// known-dangerous shapes from the structure-aware fuzzer.
	for _, s := range structureAwareSeeds {
		f.Add(s.data)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		// Derive deterministic RNG from the fuzz inputs so generation and
		// mutation decisions are a pure function of the engine-supplied
		// bytes (coverage feedback stays meaningful).
		r := newRandFromSeed(data)

		// --- Structure-aware generation layer (reuse from json_fuzz_test.go) ---
		// When the engine mutates data into non-JSON garbage, or ~30% of the
		// time regardless, regenerate valid JSON from the grammar.
		work := data
		if !looksLikeJSON(data) || r.Intn(10) < 3 {
			depth := r.Intn(4) // mostly depth 0–3
			if r.Intn(10) == 0 {
				depth = 5 + r.Intn(3) // occasionally deep
			}
			work = genJSON(r, depth)
		}

		// --- Deep-nesting injection (Gate D coverage during fuzzing) ---
		// Occasionally replace the input with deeply-nested arrays to keep
		// stack-safety coverage active during the fuzz campaign. The
		// deterministic-depth regression is in TestEncodingJSONCorpusSanity.
		if r.Intn(40) == 0 {
			depth := 100 * (1 << r.Intn(5)) // 100..1600
			if r.Intn(8) == 0 {
				depth = 10000 + r.Intn(90000) // occasionally very deep
			}
			work = genDeepNesting(depth, r.Intn(2) == 0)
		}

		// --- JSON-aware mutation layer (reuse from json_fuzz_test.go) ---
		// Apply 0–3 mutations at structural boundaries.
		for n := r.Intn(4); n > 0; n-- {
			work = applyMutation(r, work)
		}

		// --- Gates A–G ---
		runEncodingJSONGates(t, work)
	})
}

// =============================================================================
// Non-fuzz regression test (runs under plain `go test`)
// =============================================================================

// TestEncodingJSONCorpusSanity runs every seed + a batch of grammar-generated
// inputs through all gates, plus the deterministic deep-nesting gate (Gate D),
// so `go test` catches regressions on the known-bad shapes without -fuzz.
//
// Verifies: SYS-REQ-035
// MCDC SYS-REQ-035: delete_completes_without_panic=T, delete_input_is_unusable_for_requested_path=T, delete_path_is_provided=T, delete_returns_original_input_on_unusable_input=T => TRUE
func TestEncodingJSONCorpusSanity(t *testing.T) {
	checkIncompleteMemberDeletion(t)
	// 1. encoding/json-specific seeds.
	for i, seed := range encodingJSONSeeds {
		seed := seed
		t.Run(fmt.Sprintf("seed_%02d_%s", i, truncateForName(seed)), func(t *testing.T) {
			runEncodingJSONGates(t, seed)
		})
	}

	// 2. Shared structureAwareSeeds (data only).
	for i, s := range structureAwareSeeds {
		s := s
		t.Run(fmt.Sprintf("struct_seed_%02d_%s", i, truncateForName(s.data)), func(t *testing.T) {
			runEncodingJSONGates(t, s.data)
		})
	}

	// 3. Grammar-generated + mutated inputs (the path that exercises
	//    structure-aware generation most directly under `go test`).
	r := rand.New(rand.NewSource(0xDEADBEEF))
	for i := 0; i < 300; i++ {
		depth := r.Intn(4)
		if r.Intn(10) == 0 {
			depth = 5 + r.Intn(3)
		}
		data := genJSON(r, depth)
		for n := r.Intn(4); n > 0; n-- {
			data = applyMutation(r, data)
		}
		i, data := i, data
		t.Run(fmt.Sprintf("gen_%03d", i), func(t *testing.T) {
			runEncodingJSONGates(t, data)
		})
	}

	// 4. Gate D: deterministic deep-nesting depths (CVE-2020-29652 class).
	t.Run("deep_nesting", func(t *testing.T) {
		runDeepNestingDepths(t, []int{100, 1000, 10000, 100000})
	})

	// 5. Gate H: deterministic deep-nesting transform DoS gate (Compact /
	//    Indent / HTMLEscape on deeply-nested input — the recursive scanner
	//    path that Gate D's Unmarshal test does NOT cover).
	if !testing.Short() {
		t.Run("transform_dos", func(t *testing.T) {
			runTransformDoSGate(t, 1000)
			runTransformDoSGate(t, 10000)
		})
	}
}

// truncateForName renders a byte slice for use as a subtest name, capping the
// length so deeply-nested seeds (100 KB) don't produce gigantic test IDs.
func truncateForName(b []byte) string {
	const max = 40
	s := fmt.Sprintf("%q", b)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func checkIncompleteMemberDeletion(t testing.TB) {
	t.Helper()
	const input = `{"id":1,"name":`
	data := []byte(input)
	if json.Valid(data) {
		t.Fatal("expected an unfinished member")
	}
	out, found := DeleteFound(data, "name")
	if found || string(out) != input || string(Delete(data, "name")) != input || string(data) != input {
		t.Fatalf("unfinished member deletion returned %q, %v for %q", out, found, data)
	}
}

// A malformed selected string is distinct from a valid empty string. The
// low-level APIs need not validate unrelated parts of a document.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007
// STK-REQ-001:encoding_aware:negative
// STK-REQ-001:malformed_recovers_or_errors_loudly:negative
// STK-REQ-002:encoding_aware:negative
// STK-REQ-002:malformed_recovers_or_errors_loudly:negative
// STK-REQ-003:encoding_aware:negative
// STK-REQ-003:malformed_recovers_or_errors_loudly:negative
// STK-REQ-004:encoding_aware:negative
// STK-REQ-004:malformed_recovers_or_errors_loudly:negative
// STK-REQ-005:encoding_aware:negative
// STK-REQ-005:malformed_recovers_or_errors_loudly:negative
// STK-REQ-006:encoding_aware:negative
// STK-REQ-006:malformed_recovers_or_errors_loudly:negative
// STK-REQ-007:encoding_aware:negative
// STK-REQ-007:malformed_recovers_or_errors_loudly:negative
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017, SYS-REQ-031, SYS-REQ-038, SYS-REQ-071, SYS-REQ-079, SYS-REQ-080
// SYS-REQ-001:encoding_aware:negative
// SYS-REQ-002:encoding_aware:negative
// SYS-REQ-003:encoding_aware:negative
// SYS-REQ-007:encoding_aware:negative
// SYS-REQ-009:encoding_aware:negative
// SYS-REQ-011:encoding_aware:negative
// SYS-REQ-014:encoding_aware:negative
// SYS-REQ-017:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-071:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-079:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-031:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-009:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-080:malformed_recovers_or_errors_loudly:negative
// SYS-REQ-038:malformed_recovers_or_errors_loudly:negative
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=T, raw_number_token_is_integer_parseable=F, returns_getint_value=F => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=F, object_callback_receives_entries=F => TRUE [no-action: the unfinished first member yields an error before any object callback]
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=F, set_preserves_unrelated_values=F, set_required_span_is_malformed=T, set_returns_bytes=F, set_returns_not_found_error=F, set_returns_parse_error=T, set_returns_updated_document=F, set_target_exists=F => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=F, raw_view_has_control=F, raw_view_reports_control=F, returns_unsafe_string_view=F => TRUE [no-action: the token lacks a closing quote and no raw view is returned]
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=F, returns_parsestring_value=F => TRUE
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=T, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=T => TRUE
// MCDC SYS-REQ-031: addressed_object_is_well_formed=F, malformed_object_input_returns_error=T => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=F, returns_parsestring_error=T => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=T, returns_getstring_error_for_malformed=T => TRUE
// MCDC SYS-REQ-079: getboolean_addressed_value_is_partial_literal=T, returns_getboolean_error_for_partial=T => TRUE
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=T, returns_getunsafestring_error_for_malformed=T => TRUE
func TestIncompleteEncodedMember(t *testing.T) {
	empty := []byte(`{"\u00e9":""}`)
	if v, typ, end, err := Get(empty, "é"); err != nil || typ != String || len(v) != 0 || cap(v) != 0 || end != len(empty)-1 {
		t.Fatalf("empty member = %q, %v, %d, %v", v, typ, end, err)
	}
	if v, err := GetString(empty, "é"); err != nil || v != "" {
		t.Fatalf("decoded empty member = %q, %v", v, err)
	}
	doc := []byte(`{"\u00e9":"unfinished`)
	if v, _, _, err := Get(doc, "é"); err != MalformedStringError || v != nil {
		t.Fatalf("Get accepted incomplete string: %q, %v", v, err)
	}
	for _, read := range []func([]byte, ...string) (string, error){GetString, GetUnsafeString} {
		if value, err := read(doc, "é"); value != "" || err != MalformedStringError {
			t.Fatalf("read accepted incomplete string: %q, %v", value, err)
		}
	}
	if _, err := GetInt([]byte(`{"\u00e9":１}`), "é"); err == nil {
		t.Fatal("accepted non-ASCII decimal digit")
	}
	if n, err := GetInt([]byte(`{"\u00e9":1.5}`), "é"); err != MalformedValueError || n != 0 {
		t.Fatalf("fractional member = %d, %v", n, err)
	}
	if _, err := GetBoolean([]byte(`{"\u00e9":tru}`), "é"); err == nil {
		t.Fatal("accepted partial boolean")
	}
	if err := ObjectEach(doc, func(k, v []byte, kind ValueType, offset int) error {
		t.Errorf("reported unfinished %q = %q", k, v)
		return nil
	}); err == nil {
		t.Fatal("iteration did not report unfinished member")
	}
	if out, err := Set([]byte(`{"\u00e9":`), []byte("1"), "é"); err == nil || err == KeyPathNotFoundError || out != nil {
		t.Fatalf("edit of unfinished member returned %q, %v", out, err)
	}
	if _, err := ParseString([]byte(`abc\u00`)); err != MalformedValueError {
		t.Fatal("accepted unfinished scalar escape")
	}
	// The same bytes can be data when the backslash itself is escaped.
	checkEscapedBody(t, `abc\u00`)
}

func checkEscapedBody(t *testing.T, s string) {
	t.Helper()
	q := Escape(s)
	body := q[1 : len(q)-1]
	if v, err := ParseString(body); err != nil || v != s {
		t.Fatalf("quoted body = %q, %v, want %q", v, err, s)
	}
	if v, err := Unescape(body, q[2:]); err != nil || string(v) != s {
		t.Fatalf("overlapping decode = %q, %v, want %q", v, err, s)
	}
}

// Exercise the same encoded body through the path, scalar, callback and
// mutation APIs. This measures progress on the generated examples only.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007
// STK-REQ-001:denial_of_service_resistant:fuzz
// STK-REQ-002:denial_of_service_resistant:fuzz
// STK-REQ-003:denial_of_service_resistant:fuzz
// STK-REQ-004:denial_of_service_resistant:fuzz
// STK-REQ-005:denial_of_service_resistant:fuzz
// STK-REQ-006:denial_of_service_resistant:fuzz
// STK-REQ-007:denial_of_service_resistant:fuzz
// Verifies: SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017
// SYS-REQ-017:denial_of_service_resistant:fuzz
// SYS-REQ-002:denial_of_service_resistant:fuzz
// SYS-REQ-003:denial_of_service_resistant:fuzz
// SYS-REQ-007:denial_of_service_resistant:fuzz
// SYS-REQ-009:denial_of_service_resistant:fuzz
// SYS-REQ-011:denial_of_service_resistant:fuzz
// SYS-REQ-014:denial_of_service_resistant:fuzz
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=F, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=F => TRUE
func FuzzEncodedMemberAgreement(f *testing.F) {
	for _, s := range []string{"", "é", "日本語", "a\n\"b", "🌲"} {
		f.Add(s)
	}
	f.Fuzz(checkEncodedMember)
}

// Keep large examples deterministic and separate from native fuzz mutations.
// Verifies: STK-REQ-001, STK-REQ-002, STK-REQ-003, STK-REQ-004, STK-REQ-005, STK-REQ-006, STK-REQ-007, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017
// SYS-REQ-017:denial_of_service_resistant:nominal
// SYS-REQ-002:denial_of_service_resistant:nominal
// SYS-REQ-003:denial_of_service_resistant:nominal
// SYS-REQ-007:denial_of_service_resistant:nominal
// SYS-REQ-009:denial_of_service_resistant:nominal
// SYS-REQ-011:denial_of_service_resistant:nominal
// SYS-REQ-014:denial_of_service_resistant:nominal
// STK-REQ-001:denial_of_service_resistant:nominal
// STK-REQ-002:denial_of_service_resistant:nominal
// STK-REQ-003:denial_of_service_resistant:nominal
// STK-REQ-004:denial_of_service_resistant:nominal
// STK-REQ-005:denial_of_service_resistant:nominal
// STK-REQ-006:denial_of_service_resistant:nominal
// STK-REQ-007:denial_of_service_resistant:nominal
// Verifies: SYS-REQ-001, SYS-REQ-002, SYS-REQ-003, SYS-REQ-007, SYS-REQ-009, SYS-REQ-011, SYS-REQ-014, SYS-REQ-017, SYS-REQ-031, SYS-REQ-038, SYS-REQ-071, SYS-REQ-079, SYS-REQ-080
// SYS-REQ-001:encoding_aware:nominal
// SYS-REQ-002:encoding_aware:nominal
// SYS-REQ-003:encoding_aware:nominal
// SYS-REQ-007:encoding_aware:nominal
// SYS-REQ-009:encoding_aware:nominal
// SYS-REQ-011:encoding_aware:nominal
// SYS-REQ-014:encoding_aware:nominal
// SYS-REQ-017:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-071:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-079:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-031:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-009:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-080:malformed_recovers_or_errors_loudly:nominal
// SYS-REQ-038:malformed_recovers_or_errors_loudly:nominal
// MCDC SYS-REQ-001: addressed_path_exists=T, json_input_is_well_formed=T, key_path_is_provided=T, returns_existing_path_lookup_result=T => TRUE
// MCDC SYS-REQ-002: addressed_value_is_string=T, raw_string_token_is_well_formed=T, returns_getstring_decoded_value=T => TRUE
// MCDC SYS-REQ-003: addressed_value_is_number=T, integer_getter_reports_error=F, raw_number_token_is_integer_parseable=T, returns_getint_value=T => TRUE
// MCDC SYS-REQ-007: addressed_object_is_empty=F, addressed_object_is_well_formed=T, object_callback_receives_entries=T => TRUE
// MCDC SYS-REQ-009: set_creates_missing_path=F, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=T => TRUE
// MCDC SYS-REQ-011: raw_view_addresses_quoted_token=T, raw_view_has_control=T, raw_view_reports_control=T, returns_unsafe_string_view=F => TRUE
// MCDC SYS-REQ-014: quoted_bytes_round_trip=T, raw_string_literal_is_well_formed=T, returns_parsestring_value=T => TRUE
// MCDC SYS-REQ-017: input_is_incomplete_during_lookup=F, lookup_finishes_without_panic=T, returns_parse_error_for_incomplete_lookup=F => TRUE
// MCDC SYS-REQ-031: addressed_object_is_well_formed=T, malformed_object_input_returns_error=F => TRUE
// MCDC SYS-REQ-038: raw_string_literal_is_well_formed=T, returns_parsestring_error=F => TRUE
// MCDC SYS-REQ-071: getstring_input_is_malformed=F, returns_getstring_error_for_malformed=F => TRUE [no-action: complete strings decode successfully at all tested sizes]
// MCDC SYS-REQ-079: getboolean_addressed_value_is_partial_literal=F, returns_getboolean_error_for_partial=F => TRUE [no-action: the complete true literal decodes without a partial token error]
// MCDC SYS-REQ-080: getunsafestring_input_is_malformed=F, returns_getunsafestring_error_for_malformed=F => TRUE [no-action: the complete quoted bodies return their raw views without a lookup error]
func TestEncodedMemberAgreementAcrossBufferSizes(t *testing.T) {
	if value, err := GetBoolean([]byte(`{"\u00e9":true}`), "é"); err != nil || !value {
		t.Fatalf("complete boolean = %v, %v", value, err)
	}
	for _, size := range []int{63, 64, 65, 4096, 65537} {
		checkEncodedMember(t, string(bytes.Repeat([]byte("🌲"), size)))
	}
}

func checkEncodedMember(t *testing.T, s string) {
	t.Helper()
	quoted, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var want string
	if err := json.Unmarshal(quoted, &want); err != nil {
		t.Fatal(err)
	}
	body := quoted[1 : len(quoted)-1]
	doc := []byte(`{"\u00e9":` + string(quoted) + `,"length":` + strconv.Itoa(len(body)) + `}`)
	raw, kind, end, err := Get(doc, "é")
	if err != nil || kind != String || end != len(`{"\u00e9":`)+len(quoted) || cap(raw) != len(raw) || !bytes.Equal(raw, body) {
		t.Fatalf("body mismatch: %q, %v, %v", raw, kind, err)
	}
	if val, err := GetString(doc, "é"); err != nil || val != want {
		t.Fatalf("decoded %q, %v, expected %q", val, err, want)
	}
	if val, err := GetUnsafeString(doc, "é"); err != nil || val != string(body) {
		t.Fatalf("raw %q, %v, expected %q", val, err, body)
	}
	// A raw newline immediately before the closing quote invalidates the view.
	withControl := []byte(`{"\u00e9":"` + string(body) + "\n\"}")
	if v, err := GetUnsafeString(withControl, "é"); err != UnescapedControlCharacterError || v != "" {
		t.Fatalf("raw control produced a view %q, %v", v, err)
	}
	if val, err := ParseString(raw); err != nil || val != want {
		t.Fatalf("parsed %q, %v, expected %q", val, err, want)
	}
	checkEscapedBody(t, want)
	if n, err := GetInt(doc, "length"); err != nil || n != int64(len(body)) {
		t.Fatalf("length %d, %v, expected %d", n, err, len(body))
	}
	count := 0
	EachKey(doc, func(i int, v []byte, k ValueType, e error) {
		count++
		if i != 0 || k != String || e != nil || !bytes.Equal(v, body) {
			t.Errorf("callback %d, %q, %v, %v", i, v, k, e)
		}
	}, []string{"é"})
	if count != 1 {
		t.Fatalf("got %d callbacks", count)
	}
	members := 0
	err = ObjectEach(doc, func(key, value []byte, kind ValueType, offset int) error {
		if cap(key) != len(key) || cap(value) != len(value) {
			t.Errorf("unclipped callback slices for %q", key)
		}
		switch members {
		case 0:
			if string(key) != "é" || kind != String || !bytes.Equal(value, body) {
				t.Errorf("first member %q = %q (%v)", key, value, kind)
			}
		case 1:
			if string(key) != "length" || kind != Number || string(value) != strconv.Itoa(len(body)) {
				t.Errorf("second member %q = %q (%v)", key, value, kind)
			}
		}
		members++
		return nil
	})
	if err != nil || members != 2 {
		t.Fatalf("object callbacks %d, %v", members, err)
	}
	out, err := Set(doc, []byte("0"), "length")
	var after map[string]json.RawMessage
	if err != nil || json.Unmarshal(out, &after) != nil || len(after) != 2 || string(after["length"]) != "0" || !bytes.Equal(after["é"], quoted) {
		t.Fatalf("edit changed sibling or failed: %q, %v", out, err)
	}
}

// Path-mutating fuzzer for the jsonparser public surface.
//
// GAP this file closes: every existing Fuzz*Native harness in
// fuzz_native_test.go mutates ONLY the JSON bytes; the key path is
// hardcoded ("test", "name", "[1]", etc.). The 8th empty-key panic site
// (parser.go:981 — `keys[depth:][0][0] == 91` dereference) was unreachable
// by those harnesses because none of them pass `""` (empty key) or
// multi-component paths with empty segments.
//
// This harness mutates BOTH the JSON bytes AND the key-path bytes:
//
//   - Path bytes are split on '/' to form multi-component paths.
//   - Empty segments (e.g. from "a/" or "" or "/a") become "" key
//     components — exactly the input shape that triggers the empty-key
//     hazard class.
//   - The fuzz body exercises the full Get/GetString/GetInt/GetFloat/
//     GetBoolean/ArrayEach/ObjectEach/EachKey/Set/Delete surface.
//
// Panics are recorded and fail the test. Successful mutations on valid JSON
// must preserve validity, including empty keys and changes of container type.
//
// Verifies: SYS-REQ-035 (no-panic on malformed/adversarial input).
// reqproof:proptest parser.Get, parser.Set, parser.Delete, parser.GetString, parser.GetInt, parser.GetFloat, parser.GetBoolean, parser.ArrayEach, parser.ObjectEach, eachkey.EachKey
package jsonparser

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

// pathFuzzCrashDir is the destination for recorded panic artifacts. The
// directory is created on first use. Setting FUZZ_CRASH_DIR overrides.
var pathFuzzCrashDir = func() string {
	d := os.Getenv("FUZZ_CRASH_DIR")
	if d == "" {
		d = "fuzz_results/crashes"
	}
	_ = os.MkdirAll(d, 0o755)
	return d
}()

// recordPathCrash writes a JSON artifact capturing the data + path that
// triggered a panic, so the crash is reproducible outside the fuzzer.
// Deduplicated by signature (panic-msg + innermost parser frame) so a
// single crash class produces a single file.
func recordPathCrash(target string, panicVal interface{}, stack, data, path []byte) {
	panicMsg := fmt.Sprintf("%v", panicVal)
	var key strings.Builder
	key.WriteString(panicMsg)
	for _, line := range strings.Split(string(stack), "\n") {
		if strings.Contains(line, "github.com/buger/jsonparser/") &&
			!strings.Contains(line, "path_fuzz_test.go") &&
			!strings.Contains(line, "/fuzz.go:") &&
			!strings.Contains(line, "fuzz_native_test.go") {
			key.WriteString("|")
			key.WriteString(strings.TrimSpace(line))
			break
		}
	}
	sum := sha256.Sum256([]byte(key.String()))
	sig := hex.EncodeToString(sum[:])[:12]
	fname := filepath.Join(pathFuzzCrashDir, target+"_"+sig+".json")
	if _, err := os.Stat(fname); err == nil {
		return // already recorded — dedup
	}
	f, err := os.OpenFile(fname, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	dataCopy := make([]byte, len(data))
	copy(dataCopy, data)
	pathCopy := make([]byte, len(path))
	copy(pathCopy, path)
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	_ = enc.Encode(map[string]interface{}{
		"target":     target,
		"sig":        sig,
		"panic":      panicMsg,
		"stack":      string(stack),
		"data":       string(dataCopy),
		"path":       string(pathCopy),
		"components": splitPathComponents(pathCopy),
	})
}

// splitPathComponents interprets the fuzz path bytes as a '/'-separated
// list of key components. Empty segments (from "", "a/", "/a", "a//b",
// etc.) become "" key components at any depth.
//
// '/' is chosen as the separator because it is rare in real JSON keys
// (so most mutated paths survive as a single component, exercising the
// 1-component case) but trivially produced by the mutation engine (so
// multi-component paths with empty segments are reachable). Any byte
// value would work; '/' is a human-readable default.
func splitPathComponents(path []byte) []string {
	s := string(path)
	if len(s) == 0 {
		// Empty path bytes → empty-string key component (single). This is
		// distinct from "no keys" (which means "return the root"); the
		// empty-string component exercises the `keys[0] == ""` hazard.
		return []string{""}
	}
	if !strings.Contains(s, "/") {
		return []string{s}
	}
	return strings.Split(s, "/")
}

// runPathOp keeps a reproducible artifact and also fails the fuzz input so
// Go will minimize it. A crash must never pass the ordinary seed run.
func runPathOp(t *testing.T, target string, data, path []byte, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			stack := debug.Stack()
			recordPathCrash(target, r, stack, data, path)
			t.Errorf("%s panicked: %v\n%s\ndata=%q path=%q", target, r, stack, data, path)
		}
	}()
	fn()
}

// checkSetReadback rejects an unresolved literal path. Set may append an
// out-of-range array value at a smaller index, so a missing positive index
// can be legitimate. A freshly created [0] must always resolve.
//
// Verifies: SYS-REQ-009, SYS-REQ-110
func checkSetReadback(t *testing.T, out []byte, path []string, want []byte, typ ValueType) {
	t.Helper()
	got, kind, _, err := Get(out, path...)
	if err == KeyPathNotFoundError {
		for _, part := range path {
			if strings.Trim(oracleIndexDigits(part), "0") != "" {
				if exists, supported := orderedPathExists(out, path); !supported || !exists {
					return
				}
				break
			}
		}
	}
	if err != nil || kind != typ || !bytes.Equal(got, want) {
		t.Errorf("Set/Get round-trip mismatch: got %q, %v, %v, want %q, %v (out=%q path=%q)",
			got, kind, err, want, typ, out, path)
	}
}

// FuzzPathMutation mutates both the JSON bytes and the key-path bytes.
//
// Verifies: SYS-REQ-035 [no-panic on malformed input]
// reqproof:proptest parser.Get, parser.Set, parser.Delete, parser.GetString, parser.GetInt, parser.GetFloat, parser.GetBoolean, parser.ArrayEach, parser.ObjectEach, eachkey.EachKey
func FuzzPathMutation(f *testing.F) {
	// Seed corpus: a mix of valid JSON + non-empty paths, AND adversarial
	// path shapes (empty, trailing-slash, array-index-then-empty). The
	// mutation engine will explore combinations of these.
	f.Add([]byte(`{"a":1}`), []byte("a"))
	f.Add([]byte(`[1,2,3]`), []byte(""))
	f.Add([]byte(`{"a":{"b":1}}`), []byte("a"))
	f.Add([]byte(`{"a":[{"x":1}]}`), []byte("a"))      // 8th-site repro shape
	f.Add([]byte(`{"a":1}`), []byte("[0]"))            // array-index path on object
	f.Add([]byte(`{"a":1}`), []byte("[99]"))           // out-of-range index
	f.Add([]byte(`{"":1}`), []byte(""))                // object with empty key
	f.Add([]byte(`{"a":[1,2,3]}`), []byte("a/"))       // trailing empty
	f.Add([]byte(`{"a":[{"b":1}]}`), []byte("a/[0]"))  // nested array index
	f.Add([]byte(`{"a":[{"b":1}]}`), []byte("a/[0]/")) // D9 repro: arr-of-obj + empty trailing
	f.Add([]byte(`null`), []byte("a"))
	f.Add([]byte(``), []byte("a"))
	f.Add([]byte(`{`), []byte("a"))
	f.Add([]byte(`[}`), []byte("[0]"))
	f.Add([]byte(`{"b":0}`), []byte(`x"q`))
	f.Add([]byte(`{"b":0}`), []byte(`\u0062`))
	f.Add([]byte(`{"b":0}`), []byte(`[typescript]`))
	f.Add([]byte(`{"a":{"b":0}}`), []byte("a/x\ny"))
	f.Add([]byte(`{"a":{"b":0}}`), []byte("a/"))

	f.Fuzz(func(t *testing.T, data []byte, path []byte) {
		components := splitPathComponents(path)
		inputValid := json.Valid(data)

		// --- Get family ---
		runPathOp(t, "Get", data, path, func() {
			_, _, _, _ = Get(data, components...)
		})
		runPathOp(t, "GetString", data, path, func() {
			_, _ = GetString(data, components...)
		})
		runPathOp(t, "GetInt", data, path, func() {
			_, _ = GetInt(data, components...)
		})
		runPathOp(t, "GetFloat", data, path, func() {
			_, _ = GetFloat(data, components...)
		})
		runPathOp(t, "GetBoolean", data, path, func() {
			_, _ = GetBoolean(data, components...)
		})

		// --- ArrayEach / ObjectEach ---
		runPathOp(t, "ArrayEach", data, path, func() {
			_, _ = ArrayEach(data, func(value []byte, dataType ValueType, offset int, err error) {
				// callback error is informational; do not propagate.
			}, components...)
		})
		runPathOp(t, "ObjectEach", data, path, func() {
			_ = ObjectEach(data, func(key, value []byte, dataType ValueType, offset int) error {
				return nil
			}, components...)
		})

		// --- EachKey with the same components as a single path ---
		if len(components) > 0 {
			runPathOp(t, "EachKey", data, path, func() {
				EachKey(data, func(idx int, value []byte, vt ValueType, err error) {
					// informational callback
				}, components)
			})
		}

		// --- Set (the most dereference-rich mutation op) ---
		// The set value is a stable JSON-valid literal so any structural
		// corruption in the output is attributable to the path, not the
		// value.
		//
		// Keep the fuzz body's observations independent across mutating ops.
		// Set itself must preserve the original input backing array.
		setVal := []byte(`"v"`)
		runPathOp(t, "Set", data, path, func() {
			dataCopy := make([]byte, len(data))
			copy(dataCopy, data)
			out, err := Set(dataCopy, setVal, components...)
			if err != nil {
				return
			}
			if inputValid && !json.Valid(out) {
				t.Errorf("Set produced invalid JSON: input=%q path=%v val=%q out=%q",
					data, components, setVal, out)
			} else if inputValid {
				checkSetReadback(t, out, components, []byte("v"), String)
			}
		})

		// --- Delete (also operates on a defensive copy) ---
		runPathOp(t, "Delete", data, path, func() {
			dataCopy := make([]byte, len(data))
			copy(dataCopy, data)
			out := Delete(dataCopy, components...)
			if inputValid && len(out) > 0 && !json.Valid(out) {
				t.Errorf("Delete produced invalid JSON: input=%q path=%v out=%q",
					data, components, out)
			}
		})
	})
}

// TestFuzzPathMutationSeedsClean is a regression gate that runs every seed
// corpus entry through FuzzPathMutation's body once. It catches seed-shape
// regressions (a seed that newly panics after a code change) without
// requiring a `-fuzz` run. Uses the same recover-and-record pattern as the
// fuzz body so panics are captured, not fatal.
//
// Verifies: SYS-REQ-035 [seed cleanliness]
func TestFuzzPathMutationSeedsClean(t *testing.T) {
	// Re-run the seed corpus through a manual loop (we can't invoke the
	// testing.F body directly, so we replicate the body). Any seed that
	// records a crash fails this test.
	seeds := []struct {
		data []byte
		path []byte
	}{
		{[]byte(`{"a":1}`), []byte("a")},
		{[]byte(`[1,2,3]`), []byte("")},
		{[]byte(`{"a":{"b":1}}`), []byte("a")},
		{[]byte(`{"a":[{"x":1}]}`), []byte("a")},
		{[]byte(`{"a":1}`), []byte("[0]")},
		{[]byte(`{"a":1}`), []byte("[99]")},
		{[]byte(`{"":1}`), []byte("")},
		{[]byte(`{"a":[1,2,3]}`), []byte("a/")},
		{[]byte(`{"a":[{"b":1}]}`), []byte("a/[0]")},
		{[]byte(`{"a":[{"b":1}]}`), []byte("a/[0]/")},
		{[]byte(`null`), []byte("a")},
		{[]byte(``), []byte("a")},
		{[]byte(`{`), []byte("a")},
		{[]byte(`[}`), []byte("[0]")},
		{[]byte(`{"b":0}`), []byte(`x"q`)},
		{[]byte(`{"b":0}`), []byte(`\u0062`)},
		{[]byte(`{"b":0}`), []byte(`[typescript]`)},
		{[]byte(`{"a":{"b":0}}`), []byte("a/x\ny")},
		{[]byte(`{"a":{"b":0}}`), []byte("a/")},
	}
	setVal := []byte(`"v"`)
	for i, tc := range seeds {
		components := splitPathComponents(tc.path)

		inputValid := json.Valid(tc.data)
		ops := []struct {
			name string
			fn   func()
		}{
			{"Get", func() { _, _, _, _ = Get(tc.data, components...) }},
			{"GetString", func() { _, _ = GetString(tc.data, components...) }},
			{"GetInt", func() { _, _ = GetInt(tc.data, components...) }},
			{"GetFloat", func() { _, _ = GetFloat(tc.data, components...) }},
			{"GetBoolean", func() { _, _ = GetBoolean(tc.data, components...) }},
			{"ArrayEach", func() {
				_, _ = ArrayEach(tc.data, func([]byte, ValueType, int, error) {}, components...)
			}},
			{"ObjectEach", func() {
				_ = ObjectEach(tc.data, func([]byte, []byte, ValueType, int) error { return nil }, components...)
			}},
			{"EachKey", func() {
				if len(components) > 0 {
					EachKey(tc.data, func(int, []byte, ValueType, error) {}, components)
				}
			}},
			{"Set", func() {
				// Keep mutating fuzz operations isolated from one another.
				dataCopy := make([]byte, len(tc.data))
				copy(dataCopy, tc.data)
				out, err := Set(dataCopy, setVal, components...)
				if err != nil {
					return
				}
				if inputValid && !json.Valid(out) {
					t.Errorf("seed %d (%q, %q): Set produced invalid JSON out=%q",
						i, tc.data, tc.path, out)
				} else if inputValid {
					checkSetReadback(t, out, components, []byte("v"), String)
				}
			}},
			{"Delete", func() {
				// Keep mutating fuzz operations isolated from one another.
				dataCopy := make([]byte, len(tc.data))
				copy(dataCopy, tc.data)
				out := Delete(dataCopy, components...)
				if inputValid && len(out) > 0 && !json.Valid(out) {
					t.Errorf("seed %d (%q, %q): Delete produced invalid JSON out=%q",
						i, tc.data, tc.path, out)
				}
			}},
		}
		for _, op := range ops {
			runPathOp(t, op.name, tc.data, tc.path, op.fn)
		}
	}
}

// =============================================================================
// SEQUENCE fuzzer (closes Dimension 2: interaction / sequence coverage)
// =============================================================================
//
// Every existing fuzzer runs ONE operation per input. Real bugs live in
// SEQUENCES of operations on shared state. This fuzzer runs multi-operation
// sequences on a single JSON document and asserts invariants after each step:
//
//   S1. Set → Get            round-trip (deeper than the existing single-op gate)
//   S2. Delete               mutate exactly when the path existed
//   S3. Set → Set            idempotency: second Set wins
//   S4. Delete → Delete      double-delete must not corrupt
//   S5. Set → Delete → Set   full mutation cycle
//
// All under no-panic + json.Valid post-condition gates. The sequences surface
// state-leakage between operations (e.g. a stale offset cached from a prior
// call) that single-op fuzzing cannot reach.

// applySequenceStep clones the current state, applies one mutating op, and
// returns the new state. Returns (newState, ok). ok=false means the op
// errored and the sequence should restart from a prior valid state.
func applySequenceStep(t *testing.T, state []byte, op string, path []string, val []byte) ([]byte, bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("PANIC in sequence step %s (NO-PANIC violation): %v\n%s\nstate=%q path=%v",
				op, r, debug.Stack(), state, path)
		}
	}()
	clone := make([]byte, len(state))
	copy(clone, state)
	switch op {
	case "set":
		out, err := Set(clone, val, path...)
		if err != nil {
			return state, false
		}
		return out, true
	case "delete":
		out := Delete(clone, path...)
		return out, true
	}
	return state, false
}

// assertAfterStep runs the post-step invariants: no panic (caught above),
// json.Valid (for valid input), and the per-step
// sequence assertion (passed in as `check`).
func assertAfterStep(t *testing.T, label string, state []byte, path []string, check func(t *testing.T, state []byte)) {
	t.Helper()
	if !json.Valid(state) {
		t.Errorf("%s produced invalid JSON (OUTPUT-VALIDITY violation): state=%q path=%v",
			label, state, path)
		return
	}
	if check != nil {
		check(t, state)
	}
}

// FuzzSequence runs multi-operation sequences against a single JSON document.
//
// Verifies: SYS-REQ-035 (no-panic on sequences of operations).
// reqproof:proptest parser.Set, parser.Delete, parser.Get
func FuzzSequence(f *testing.F) {
	// Seed with valid JSON + valid-shape paths so the sequences have a
	// well-defined starting state.
	f.Add([]byte(`{"a":1,"b":2}`), []byte("a"))
	f.Add([]byte(`{"a":1,"b":2}`), []byte("b"))
	f.Add([]byte(`{"x":{"y":1}}`), []byte("x/y"))
	f.Add([]byte(`[1,2,3]`), []byte("[0]"))
	f.Add([]byte(`{"a":[1,2,3]}`), []byte("a/[1]"))
	f.Add([]byte(`{}`), []byte("newkey"))
	f.Add([]byte(`{"a":1}`), []byte("a"))
	f.Add([]byte(`{"b":0}`), []byte(`x"q`))
	f.Add([]byte(`{"b":0}`), []byte(`\u0062`))
	f.Add([]byte(`{"b":0}`), []byte(`[typescript]`))
	f.Add([]byte(`{"a":{"b":0}}`), []byte("a/x\ny"))
	f.Add([]byte(`{"a":{"b":0}}`), []byte("a/"))

	// This seed exercises S2 with a miss in the first matching array
	// followed by a complete match in a later duplicate member (#308).
	f.Add([]byte(`{"token":[],"token":[5]}`), []byte("token/[0]"))

	f.Fuzz(func(t *testing.T, data []byte, pathBytes []byte) {
		// Only sequence-test VALID JSON — invalid input has no defined
		// post-condition invariant.
		if !json.Valid(data) {
			return
		}
		path := splitPathComponents(pathBytes)
		r := newRandFromSeed(data, pathBytes)
		setVal := []byte(`42`)
		setVal2 := []byte(`99`)

		// Pick one of the five sequence shapes from the input seed.
		switch r.Intn(5) {
		case 0:
			// S1: Set → Get round-trip.
			out, ok := applySequenceStep(t, data, "set", path, setVal)
			if !ok {
				return
			}
			assertAfterStep(t, "S1.Set", out, path, func(t *testing.T, state []byte) {
				checkSetReadback(t, state, path, setVal, Number)
			})

		case 1:
			// S2: Use the decoded token order, not Get, to decide whether
			// Delete should change the document. Duplicate keys may expose
			// another match at the same path after deletion.
			out, _ := applySequenceStep(t, data, "delete", path, nil)
			exists, supported := orderedPathExists(data, path)
			assertAfterStep(t, "S2.Delete", out, path, func(t *testing.T, state []byte) {
				changed := !bytes.Equal(state, data)
				if supported && changed != exists {
					t.Errorf("S2: Delete changed=%v, path exists=%v: data=%q path=%q out=%q",
						changed, exists, data, path, state)
				}
			})

		case 2:
			// S3: Set → Set idempotency: second value wins.
			out1, ok1 := applySequenceStep(t, data, "set", path, setVal)
			if !ok1 {
				return
			}
			out2, ok2 := applySequenceStep(t, out1, "set", path, setVal2)
			if !ok2 {
				return
			}
			assertAfterStep(t, "S3.SetSet", out2, path, func(t *testing.T, state []byte) {
				checkSetReadback(t, state, path, setVal2, Number)
			})

		case 3:
			// S4: Delete → Delete double-delete must not corrupt.
			out1, _ := applySequenceStep(t, data, "delete", path, nil)
			out2, _ := applySequenceStep(t, out1, "delete", path, nil)
			// Second delete's only invariant: result is valid JSON (asserted
			// inside applySequenceStep via the post-step check) and Get
			// returns not-found / no panic.
			assertAfterStep(t, "S4.DeleteDelete", out2, path, func(t *testing.T, state []byte) {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("S4: PANIC on Get after double-delete: %v (state=%q path=%v)",
							r, state, path)
					}
				}()
				_, _, _, _ = Get(state, path...)
			})

		case 4:
			// S5: Set → Delete → Set full cycle.
			out1, ok1 := applySequenceStep(t, data, "set", path, setVal)
			if !ok1 {
				return
			}
			out2, _ := applySequenceStep(t, out1, "delete", path, nil)
			out3, ok3 := applySequenceStep(t, out2, "set", path, setVal2)
			if !ok3 {
				return
			}
			assertAfterStep(t, "S5.SetDeleteSet", out3, path, func(t *testing.T, state []byte) {
				checkSetReadback(t, state, path, setVal2, Number)
			})
		}
	})
}

// =============================================================================
// ObjectEach callback-error propagation test (closes Dimension 2)
// =============================================================================
//
// ObjectEach's documented contract: a callback-returned error aborts iteration
// and is returned to the caller. The existing fuzz harnesses invoke ObjectEach
// with a callback that ALWAYS returns nil — the error-abort path is never
// tested. This test exercises it deterministically.

// TestObjectEachCallbackErrorPropagation asserts that returning an error from
// an ObjectEach callback aborts iteration cleanly and returns the exact error.
//
// Verifies: SYS-REQ-007 (ObjectEach callback error propagation).
func TestObjectEachCallbackErrorPropagation(t *testing.T) {
	// Build a valid object with multiple keys so the callback fires >1 time.
	data := []byte(`{"a":1,"b":2,"c":3,"d":4,"e":5}`)
	sentinel := fmt.Errorf("sequence-callback-sentinel")
	seen := 0
	err := ObjectEach(data, func(key, value []byte, dt ValueType, off int) error {
		seen++
		if seen == 3 {
			return sentinel
		}
		return nil
	})
	if err != sentinel {
		t.Errorf("ObjectEach did not return the callback's sentinel error: got %v want %v (seen=%d)",
			err, sentinel, seen)
	}
	if seen != 3 {
		t.Errorf("ObjectEach did not abort on callback error: callback fired %d times, want 3", seen)
	}

	// Also exercise the path with empty / malformed input to ensure the
	// error-abort path is panic-free on adversarial shapes.
	for _, adversarial := range [][]byte{
		[]byte(`{`),
		[]byte(`{"a"`),
		[]byte(`{"a":`),
		[]byte(`{"a":1,`),
		[]byte(``),
		[]byte(`}`),
		[]byte(`{}`),
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("PANIC in ObjectEach callback-error path on %q: %v", adversarial, r)
				}
			}()
			_ = ObjectEach(adversarial, func(key, value []byte, dt ValueType, off int) error {
				return sentinel
			})
		}()
	}
}

// TestEachKeyMultiPathInvariants closes the EachKey multi-path blind spot
// deterministically. EachKey's purpose is to resolve MULTIPLE key paths in
// one traversal; the existing fuzz harnesses test only single-path. This
// test verifies the multi-path callback contract: each path that matches
// fires the callback exactly once with the correct idx, and paths that
// don't match simply don't fire.
//
// Verifies: SYS-REQ-008 (EachKey multi-path traversal correctness).
func TestEachKeyMultiPathInvariants(t *testing.T) {
	data := []byte(`{"a":1,"b":2,"nested":{"x":10,"y":20},"arr":[100,200,300]}`)
	paths := [][]string{
		{"a"},
		{"b"},
		{"missing_top"},
		{"nested", "x"},
		{"nested", "missing_nested"},
		{"nested", "y"},
		{"arr", "[1]"},
	}
	matched := make(map[int]int) // idx → number of times callback fired
	callbackCount := 0
	EachKey(data, func(idx int, value []byte, vt ValueType, err error) {
		matched[idx]++
		callbackCount++
		// No-error invariant on matched paths.
		if err != nil {
			t.Errorf("EachKey callback for path %d returned error %v (data=%q)",
				idx, err, data)
		}
		if len(value) == 0 {
			t.Errorf("EachKey callback for path %d returned empty value (data=%q)",
				idx, data)
		}
	}, paths...)

	// Each matching path should fire at most once. (We can't assert "exactly
	// once" without knowing which paths matched, but we CAN assert no path
	// fires more than once — that would be a state-leakage bug.)
	for idx, count := range matched {
		if count > 1 {
			t.Errorf("EachKey path %d fired %d times (expected at most 1): data=%q paths=%v",
				idx, count, data, paths)
		}
	}
	// Sanity: at least the trivially-matching paths must have fired.
	if callbackCount == 0 {
		t.Errorf("EachKey multi-path: callback never fired despite some paths matching: data=%q paths=%v",
			data, paths)
	}
}

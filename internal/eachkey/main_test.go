package main

import (
	"bytes"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Check both the compiled scanner on padded documents and the template on padded input.
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestGeneratorIgnoresLeadingWhitespace(t *testing.T) {
	templateBytes, err := ioutil.ReadFile("eachkey.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	// The source tree can contain instrumented Go. Compare the rendered
	// variants with the unmodified template here. The test-full target
	// separately checks the checked-in file against fresh generation.
	var want []byte
	root, err := ioutil.TempDir("", "eachkey-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "internal", "eachkey")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	// Leading whitespace must neither change the formatted code nor
	// accumulate across repeated writes to the same file.
	for i := 0; i < 16; i++ {
		calls := 0
		doc := append(bytes.Repeat([]byte(" \t\n"), i), []byte(`{"a":1}`)...)
		if end := jp.EachKey(doc, func(idx int, v []byte, typ jp.ValueType, err error) {
			calls++
			if err != nil || idx != 0 || string(v) != "1" || typ != jp.Number {
				t.Fatalf("padding %d, callback %d %q %v %v", i, idx, v, typ, err)
			}
		}, []string{"a"}, []string{"missing"}); end != -1 || calls != 1 {
			t.Fatalf("padding %d, end %d calls %d", i, end, calls)
		}
		src := append(bytes.Repeat([]byte(" \t\n"), i), templateBytes...)
		if err := ioutil.WriteFile(filepath.Join(dir, "eachkey.go.tmpl"), src, 0644); err != nil {
			t.Fatal(err)
		}
		run(root, t.Fatal)
		got, err := ioutil.ReadFile(filepath.Join(root, "eachkey.go"))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if !bytes.Contains(got, []byte("func EachKey(")) || !bytes.Contains(got, []byte("func EachKeyErr(")) {
				t.Fatal("missing callback variant")
			}
			want = got
		}
		if !bytes.Equal(want, got) {
			t.Fatal("extra whitespace changed the formatted scanner")
		}
	}
}

// Check error delivery by the existing scanner and preservation of its source on failed regeneration.
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestGeneratorRejectsInvalidTemplate(t *testing.T) {
	calls := 0
	jp.EachKey([]byte(`{"x":"`), func(idx int, v []byte, typ jp.ValueType, err error) {
		calls++
		if idx != 0 || v != nil || typ != jp.String || err != jp.MalformedStringError {
			t.Fatalf("callback %d %q %v %v", idx, v, typ, err)
		}
	}, []string{"x"})
	if calls != 1 {
		t.Fatalf("callbacks = %d", calls)
	}
	root, err := ioutil.TempDir("", "eachkey-invalid-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	out := filepath.Join(root, "eachkey.go")
	if err := ioutil.WriteFile(out, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "eachkey")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"", "{{", "{{.InvalidField}}", "package jsonparser\nfunc ("} {
		if src != "" {
			if err := ioutil.WriteFile(filepath.Join(dir, "eachkey.go.tmpl"), []byte(src), 0644); err != nil {
				t.Fatal(err)
			}
		}
		var reported []interface{}
		run(root, func(args ...interface{}) { reported = args })
		if len(reported) != 1 {
			t.Fatalf("invalid input %q produced diagnostic %v", src, reported)
		}
		if _, ok := reported[0].(error); !ok {
			t.Fatalf("expected a generation error, got %v", reported)
		}
		got, err := ioutil.ReadFile(out)
		if err != nil || string(got) != "previous" {
			t.Fatalf("input %q changed previous output to %q (%v)", src, got, err)
		}
	}
}

// Check the signatures and the different return conventions of the two variants.
// reqproof:proptest generate, run
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestGeneratorBindsCallbackVariants(t *testing.T) {
	data := []byte(`{"a":7}`)
	paths := [][]string{{"a"}, {"missing"}}
	calls := 0
	check := func(i int, v []byte, typ jp.ValueType, err error) {
		calls++
		if i != 0 || string(v) != "7" || typ != jp.Number || err != nil {
			t.Fatalf("callback %d %q %v %v", i, v, typ, err)
		}
	}
	if end := jp.EachKey(data, check, paths...); end != -1 || calls != 1 {
		t.Fatalf("EachKey end %d, calls %d", end, calls)
	}
	if err := jp.EachKeyErr(data, func(i int, v []byte, typ jp.ValueType, e error) error { check(i, v, typ, e); return nil }, paths...); err != nil || calls != 2 {
		t.Fatalf("EachKeyErr %v, calls %d", err, calls)
	}
	root, err := ioutil.TempDir("", "eachkey-variants-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "internal", "eachkey")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 32; i++ {
		name := string(bytes.Repeat([]byte("x"), i))
		src := "package jsonparser\n{{range .}}func " + name + "{{.Name}}(i int) {{.ResultType}} {return {{.MatchedResult}}}\n{{end}}"
		if err := ioutil.WriteFile(filepath.Join(dir, "eachkey.go.tmpl"), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
		run(root, t.Fatal)
		got, err := ioutil.ReadFile(filepath.Join(root, "eachkey.go"))
		if err != nil {
			t.Fatal(err)
		}
		compact := string(bytes.Join(bytes.Fields(got), nil))
		want := "packagejsonparserfunc" + name + "EachKey(iint)int{returni}func" + name + "EachKeyErr(iint)error{returnnil}"
		if compact != want {
			t.Fatalf("unexpected callbacks for %q: %s", name, got)
		}
	}
}

// Checks output file equivalence for the generator that produces the SYS-REQ-008 scanner.
// reqproof:proptest main
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=F, eachkey_completes_requested_scan=F, eachkey_malformed_input_returns_error=T, missing_multipath_request_does_not_emit_callback=F, multipath_requests_are_provided=T, multipath_value_scan_failed=T => TRUE
func TestGeneratorCommandMatchesDirectGeneration(t *testing.T) {
	calls := 0
	err := jp.EachKeyErr([]byte(`{"a":unknown}`), func(i int, v []byte, typ jp.ValueType, e error) error {
		calls++
		if i != 0 || v != nil || typ != jp.Unknown || e != jp.UnknownValueTypeError {
			t.Fatalf("callback %d %q %v %v", i, v, typ, e)
		}
		return e
	}, []string{"a"})
	if err != jp.UnknownValueTypeError || calls != 1 {
		t.Fatalf("EachKeyErr %v, calls %d", err, calls)
	}
	// Go 1.13 has no t.Chdir. Keep the process-wide directory change in
	// this sequential test, with the real template validated before main.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	src, err := ioutil.ReadFile("eachkey.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	root, err := ioutil.TempDir("", "eachkey-command-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "internal", "eachkey")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(dir, "eachkey.go.tmpl"), src, 0644); err != nil {
		t.Fatal(err)
	}
	run(root, t.Fatal)
	out := filepath.Join(root, "eachkey.go")
	want, err := ioutil.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
	}()
	main()
	got, err := ioutil.ReadFile(out)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("command did not reproduce generated source: %v", err)
	}
}

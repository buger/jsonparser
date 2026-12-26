package main

import (
	"bytes"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

// Formatting the template exercises generation only. The generated scanner implements SYS-REQ-008, SYS-REQ-085, SYS-REQ-097, SYS-REQ-098 and SYS-REQ-111.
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

// Tests preservation of generator output on invalid input before the SYS-REQ-008 scanner can run.
func TestGeneratorRejectsInvalidTemplate(t *testing.T) {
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

// Checks the generator substitutions for SYS-REQ-008. Runtime callback checks live in the parser tests.
// reqproof:proptest generate, run
func TestGeneratorBindsCallbackVariants(t *testing.T) {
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
func TestGeneratorCommandMatchesDirectGeneration(t *testing.T) {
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

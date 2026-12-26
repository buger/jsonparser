package main

import (
	"bytes"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

// Verifies: SYS-REQ-008, SYS-REQ-085, SYS-REQ-097, SYS-REQ-098, SYS-REQ-111
// reqproof:proptest main.generate, main.run
func TestGeneratedCallbacksMatchSource(t *testing.T) {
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
		if status := run(root); status != 0 {
			t.Fatalf("generator exited %d", status)
		}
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
			t.Fatal("scanner differs from generated output, run go generate .")
		}
	}
}

// Verifies: SYS-REQ-008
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
		if status := run(root); status != 1 {
			t.Fatalf("accepted invalid input %q", src)
		}
		got, err := ioutil.ReadFile(out)
		if err != nil || string(got) != "previous" {
			t.Fatalf("input %q changed previous output to %q (%v)", src, got, err)
		}
	}
}

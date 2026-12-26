package main

import (
	"bytes"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
)

// Verifies: SYS-REQ-008, SYS-REQ-085, SYS-REQ-097, SYS-REQ-098, SYS-REQ-111
func TestGeneratedCallbacksMatchSource(t *testing.T) {
	templateBytes, err := ioutil.ReadFile("eachkey.go.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	want, err := ioutil.ReadFile(filepath.Join("..", "..", "eachkey.go"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := ioutil.TempDir("", "eachkey-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "internal", "eachkey")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	// The test only writes to a private tree. A second generation must
	// produce the same file even when there is already an output file.
	for _, src := range [][]byte{templateBytes, append([]byte(" \n"), templateBytes...)} {
		if err := ioutil.WriteFile(filepath.Join(dir, "eachkey.go.tmpl"), src, 0644); err != nil {
			t.Fatal(err)
		}
		if err := generate(root); err != nil {
			t.Fatal(err)
		}
		got, err := ioutil.ReadFile(filepath.Join(root, "eachkey.go"))
		if err != nil {
			t.Fatal(err)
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
		if err := generate(root); err == nil {
			t.Fatalf("accepted invalid input %q", src)
		}
		got, err := ioutil.ReadFile(out)
		if err != nil || string(got) != "previous" {
			t.Fatalf("input %q changed previous output to %q (%v)", src, got, err)
		}
	}
}

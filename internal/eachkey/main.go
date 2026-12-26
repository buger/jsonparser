// Command eachkey generates the two callback variants from a shared scanner.
package main

import (
	"bytes"
	"go/format"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"text/template"
)

type callbackVariant struct {
	Name          string
	Requirements  string
	ResultType    string
	MissingResult string
	MatchedResult string
	ErrorCallback bool
	ArrayCall     string
}

// Generate both implementations of the multi-path callback contract.
// SYS-REQ-008
// reqproof:proptest:skip Reads the template from disk and writes eachkey.go, exiting with the generator status. The generated callbacks are tested against decoded paths.
func main() {
	os.Exit(run("."))
}

// SYS-REQ-008
func run(root string) int {
	if err := generate(root); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

// generate reads the shared scanner and writes the two traced functions only
// after both variants have rendered and the result is valid Go.
// Implements: SYS-REQ-008, SYS-REQ-085, SYS-REQ-097, SYS-REQ-098, SYS-REQ-111
func generate(root string) error {
	source, err := ioutil.ReadFile(filepath.Join(root, "internal", "eachkey", "eachkey.go.tmpl"))
	if err != nil {
		return err
	}
	tmpl, err := template.New("eachkey").Parse(string(source))
	if err != nil {
		return err
	}
	variants := []callbackVariant{
		{Name: "EachKey", Requirements: "SYS-REQ-008, SYS-REQ-085, SYS-REQ-097, SYS-REQ-098, SYS-REQ-111", ResultType: "int", MissingResult: "-1", MatchedResult: "i", ArrayCall: "arrOff, _ := ArrayEach"},
		{Name: "EachKeyErr", Requirements: "SYS-REQ-008", ResultType: "error", MissingResult: "nil", MatchedResult: "nil", ErrorCallback: true, ArrayCall: "arrOff, _, _ := arrayEachErr"},
	}
	var output bytes.Buffer
	if err := tmpl.Execute(&output, variants); err != nil {
		return err
	}
	formatted, err := format.Source(output.Bytes())
	if err != nil {
		return err
	}
	return ioutil.WriteFile(filepath.Join(root, "eachkey.go"), formatted, 0644)
}

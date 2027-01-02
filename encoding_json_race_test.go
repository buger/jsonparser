//go:build race
// +build race

package jsonparser

import "time"

func init() {
	// Two spaces per level produce about 200 MB at depth 10,000.
	// Instrumenting those writes can take over 10s on Linux ARM64.
	// Keep the full input, panic checks and a bounded timeout under -race.
	deepIndentBudget = 30 * time.Second
}

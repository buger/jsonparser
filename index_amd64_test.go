//go:build amd64 && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build amd64,!purego,!appengine,!appenginevm,!tinygo,!race,!msan,!asan

package jsonparser

import "testing"

// Verifies: SYS-REQ-045, SYS-REQ-046, SYS-REQ-115
func TestAMD64Classifier(t *testing.T) {
	t.Logf("AVX2 enabled: %t", hasAVX2)
	checkClassifier(t, classify64SSE2)
}

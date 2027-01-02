//go:build amd64 && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build amd64,!purego,!appengine,!appenginevm,!tinygo,!race,!msan,!asan

package jsonparser

import "testing"

func TestAMD64Classifier(t *testing.T) {
	t.Logf("AVX2 enabled: %t", hasAVX2)
	checkClassifier(t, classify64SSE2)
}

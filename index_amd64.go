//go:build amd64 && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build amd64,!purego,!appengine,!appenginevm,!tinygo,!race,!msan,!asan

package jsonparser

// Probe once. Baseline amd64 binaries also run on CPUs without AVX2.
var hasAVX2 = supportsAVX2()

func supportsAVX2() bool

//go:noescape
func classify64SSE2(src *byte, dst *blockMasks, count int)

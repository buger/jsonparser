//go:build !arm64 || purego || appengine || appenginevm || tinygo || race || msan || asan
// +build !arm64 purego appengine appenginevm tinygo race msan asan

package jsonparser

type planScan struct{}

func (s *planScan) tail(d []byte, i int) int { return planTail(d, i) }

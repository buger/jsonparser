//go:build go1.18
// +build go1.18

package jsonparser

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// Use tokens rather than a map to preserve duplicate names and source order.
// The decoder supplies the decoded keys and byte offsets. The original document
// supplies the exact spelling of strings, numbers and empty containers.
func automaticPlanOracle(t *testing.T, doc []byte) []Match {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	token := func() json.Token {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("reference token at %d: %v in %.512q", dec.InputOffset(), err, doc)
		}
		return tok
	}
	var matches []Match
	var visit func([]string)
	visit = func(path []string) {
		before := dec.InputOffset()
		var kind ValueType
		switch tok := token().(type) {
		case json.Delim:
			kind = Array
			if tok == '{' {
				kind = Object
			}
			n := 0
			for dec.More() {
				var key string
				if kind == Object {
					key = token().(string)
				} else {
					key = "[" + strconv.Itoa(n) + "]"
				}
				visit(append(path, key))
				n++
			}
			token() // closing delimiter
			if n != 0 {
				return
			}
		case string:
			kind = String
		case json.Number:
			kind = Number
		case bool:
			kind = Boolean
		case nil:
			kind = Null
		}
		end := dec.InputOffset()
		raw := bytes.TrimLeft(doc[before:end], " \r\t\n,:")
		if kind == String {
			raw = raw[1 : len(raw)-1]
		}
		matches = append(matches, Match{
			Index: -1, Path: append([]string(nil), path...),
			Type: kind, Value: raw, Offset: int(end),
		})
	}
	visit(nil)
	return matches
}

func checkAutomaticPlan(t *testing.T, sample []byte, docs ...[]byte) {
	t.Helper()
	// A caller may refill the same buffer immediately after Learn or Each.
	buf := append([]byte(nil), sample...)
	plan, err := Learn(buf)
	if err != nil || !bytes.Equal(buf, sample) {
		t.Fatalf("Learn(%.512q): err=%v, input modified=%v", sample, err, !bytes.Equal(buf, sample))
	}
	for step, doc := range docs {
		buf = append(buf[:0], doc...)
		want := automaticPlanOracle(t, doc)
		n := 0
		err := plan.Each(buf, func(got Match) error {
			if n == len(want) {
				t.Fatalf("step %d: extra match %+v in %.512q", step, got, doc)
			}
			w := want[n]
			if got.Index != w.Index || got.Type != w.Type || got.Offset != w.Offset ||
				!bytes.Equal(got.Value, w.Value) || len(got.Path) != len(w.Path) {
				t.Fatalf("step %d, match %d: got %+v, want %+v in %.512q", step, n, got, w, doc)
			}
			for i, part := range w.Path {
				if got.Path[i] != part {
					t.Fatalf("step %d, match %d: got path %q, want %q in %.512q", step, n, got.Path, w.Path, doc)
				}
			}
			n++
			return nil
		})
		if err != nil || n != len(want) || !bytes.Equal(buf, doc) {
			t.Fatalf("step %d: err=%v, got %d/%d matches, input modified=%v in %.512q",
				step, err, n, len(want), !bytes.Equal(buf, doc), doc)
		}
	}
}

func TestAutomaticPlanDifferential(t *testing.T) {
	sample := []byte(`{"rows":[{"id":1,"name":"a","tags":["x"]}]}`)
	checkAutomaticPlan(t, sample,
		[]byte(`{"news":[{"ix":2,"code":"b","meta":["y"]}]}`),
		sample,
		[]byte(`{"rows":[{"name":"z","tags":[],"id":1e1234},{"id":0,"tags":{},"id":-0.5,"new":true}]}`),
		[]byte(`{"rows":[{"\u0069d":null,"name":{"":"雪"},"tags":[[1,false],[ ],{"[0]":42}]}]}`),
		[]byte(`{"rows":[{"*":1,"[*]":2,"a.b":"\"","\ud83d\ude00":"\\","\u0000":"\u0000"}]}`),
		[]byte(" \n {  \t} \r"), []byte(` "root\n" `), []byte(` null `),
		[]byte("["+strings.Repeat(`{"id":1},`, 300)+"[]]"),
		[]byte(strings.Repeat("[", 128)+"0"+strings.Repeat("]", 128)),
		sample)

	// Keep the same outer keys while varying the type and width of nested
	// values. Repeat each document to exercise newly learned layouts too.
	rng := rand.New(rand.NewSource(322))
	for i := 0; i < 128; i++ {
		next := []byte(`{"rows":[{"id":` + strconv.Itoa(i) + `,"name":"changed","tags":` +
			string(randomJSONBytes(rng, 5)) + `},{"new":` + string(randomJSONBytes(rng, 4)) + `}]}`)
		checkAutomaticPlan(t, sample, next, next, sample)
		sample = next
	}
}

func FuzzAutomaticPlanDifferential(f *testing.F) {
	f.Add([]byte(`[{"id":1},{"id":2}]`), []byte(`[{"id":{}},{"id":null,"k":5}]`))
	f.Add([]byte(`{"x":1,"y":2}`), []byte(`{"y":1,"x":2,"x":3}`))
	f.Add([]byte(`[]`), []byte(`{"":false,"a\"b":"c\\d","y":[{}]}`))
	f.Fuzz(func(t *testing.T, sample, doc []byte) {
		// Bound the memory used by the oracle's copies of every path.
		if len(sample)+len(doc) > 2048 || !utf8.Valid(sample) || !utf8.Valid(doc) ||
			!json.Valid(sample) || !json.Valid(doc) {
			return
		}
		checkAutomaticPlan(t, sample, doc, doc, sample)
	})
}

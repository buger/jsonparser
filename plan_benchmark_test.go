package jsonparser

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"regexp"
	"testing"
)

// Use the exact benchmark/history fixture without pulling the dependencies
// of the separate benchmark module into the library.
func planBenchInputs(b *testing.B) ([]byte, []byte, []byte) {
	src, err := ioutil.ReadFile("benchmark/benchmark.go")
	if err != nil {
		b.Fatal(err)
	}
	m := regexp.MustCompile("var largeFixture .*?`([^`]+)`").FindSubmatch(src)
	if m == nil || len(m[1]) != 28123 || !json.Valid(m[1]) {
		b.Fatal("unexpected Discourse fixture")
	}
	data := m[1]

	// Move id to the end of each user and exchange title and fancy_title
	// in every topic. Preserve all original string escapes and whitespace.
	const quoted = `"(?:[^"\\]|\\.)*"`
	users := regexp.MustCompile(`\{("id":-?[0-9]+),("username":` + quoted + `,"avatar_template":` + quoted + `)\}`)
	titles := regexp.MustCompile(`("title":` + quoted + `),("fancy_title":` + quoted + `)`)
	if len(users.FindAllIndex(data, -1)) != 32 || len(titles.FindAllIndex(data, -1)) != 30 {
		b.Fatal("unexpected layout")
	}
	reordered := users.ReplaceAll(data, []byte(`{${2},${1}}`))
	reordered = titles.ReplaceAll(reordered, []byte(`${2},${1}`))
	if len(reordered) != len(data) || !json.Valid(reordered) {
		b.Fatal("failed to reorder fixture")
	}
	// Keep the selected answers but change one skipped key in every row.
	churn := append([]byte(nil), data...)
	for i, row := range users.FindAllIndex(churn, -1) {
		copy(churn[row[0]+2:], fmt.Sprintf("%02d", i))
	}
	for i, row := range titles.FindAllSubmatchIndex(churn, -1) {
		copy(churn[row[4]+1:], fmt.Sprintf("other_%05d", i))
	}
	if !json.Valid(churn) {
		b.Fatal("failed to vary unused names")
	}
	return data, reordered, churn
}

// Match the rolling checksum in benchmark/history/main.go.in.
func planBenchAdd(h int64, text []byte) int64 {
	for _, c := range text {
		h = h*31 + int64(c)
	}
	return h*31 + 256
}

func planBenchCheck(err error) {
	if err != nil {
		panic(err)
	}
}

func planBenchStock(data []byte) int64 {
	var h int64
	_, err := ArrayEach(data, func(row []byte, _ ValueType, _ int, err error) {
		planBenchCheck(err)
		name, _, _, err := Get(row, "username")
		planBenchCheck(err)
		h = planBenchAdd(h, name)
	}, "users")
	planBenchCheck(err)
	_, err = ArrayEach(data, func(row []byte, _ ValueType, _ int, err error) {
		planBenchCheck(err)
		id, err := GetInt(row, "id")
		planBenchCheck(err)
		slug, _, _, err := Get(row, "slug")
		planBenchCheck(err)
		h = planBenchAdd(h*31+id, slug)
	}, "topics", "topics")
	planBenchCheck(err)
	return h
}

// A non-learning, all-values baseline. The public iterators deliver the
// same leaves but do not need to construct a concrete path for each one.
func planBenchLeaves(h int64, data []byte, kind ValueType) int64 {
	empty := true
	switch kind {
	case Object:
		planBenchCheck(ObjectEach(data, func(_ []byte, v []byte, t ValueType, _ int) error {
			empty = false
			h = planBenchLeaves(h, v, t)
			return nil
		}))
	case Array:
		_, err := ArrayEach(data, func(v []byte, t ValueType, _ int, err error) {
			planBenchCheck(err)
			empty = false
			h = planBenchLeaves(h, v, t)
		})
		planBenchCheck(err)
	}
	if empty {
		h = planBenchAdd(h*31+int64(kind), data)
	}
	return h
}

func planBenchEach(p *Plan, data []byte) int64 {
	var h int64
	planBenchCheck(p.Each(data, func(m Match) error {
		switch m.Index {
		case -1: // Automatic traversal hashes the type and raw value of every leaf.
			h = planBenchAdd(h*31+int64(m.Type), m.Value)
		case 1: // Topic IDs are converted to integers in the history benchmark.
			n, err := ParseInt(m.Value)
			if err != nil {
				return err
			}
			h = h*31 + n
		default:
			h = planBenchAdd(h, m.Value)
		}
		return nil
	}))
	return h
}

func BenchmarkPlan(b *testing.B) {
	original, reordered, churn := planBenchInputs(b)
	paths := [][]string{
		{"users", "[*]", "username"},
		{"topics", "topics", "[*]", "id"},
		{"topics", "topics", "[*]", "slug"},
	}
	const want int64 = 3104594136428344231 // Independent Python result for all 92 answers.
	for _, input := range []struct {
		name string
		data []byte
	}{{"original", original}, {"reordered", reordered}, {"churn", churn}} {
		b.Run(input.name, func(b *testing.B) {
			docs := [2][]byte{input.data, append([]byte(nil), input.data...)}
			run := func(name string, expected int64, query func([]byte) int64) {
				b.Run(name, func(b *testing.B) {
					if got := query(docs[0]); got != expected {
						b.Fatalf("digest = %d, want %d", got, expected)
					}
					b.ReportAllocs()
					b.ResetTimer()
					var sum int64
					for i := 0; i < b.N; i++ {
						sum += query(docs[i&1])
					}
					if sum != int64(b.N)*expected {
						b.Fatal("wrong accumulated digest")
					}
				})
			}
			compiled := Compile(paths...)
			run("selected/stock", want, planBenchStock)
			run("selected/warm", want, func(d []byte) int64 { return planBenchEach(compiled, d) })
			run("selected/compile+each", want, func(d []byte) int64 { return planBenchEach(Compile(paths...), d) })

			leaves := func(d []byte) int64 { return planBenchLeaves(0, d, Object) }
			all := leaves(input.data)
			learned, err := Learn(input.data)
			planBenchCheck(err)
			run("all/iterators", all, leaves)
			run("all/warm", all, func(d []byte) int64 { return planBenchEach(learned, d) })
			run("all/learn+each", all, func(d []byte) int64 {
				p, err := Learn(d)
				planBenchCheck(err)
				return planBenchEach(p, d)
			})
		})
	}
}

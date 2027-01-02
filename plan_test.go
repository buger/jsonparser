package jsonparser

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func ExampleLearn() {
	plan, err := Learn([]byte(`{"rows":[{"id":1}]}`))
	if err != nil {
		panic(err)
	}
	err = plan.Each([]byte(`{"rows":[{"id":219,"new":true},{}]}`), func(m Match) error {
		fmt.Println(m.Path, string(m.Value))
		return nil
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// [rows [0] id] 219
	// [rows [0] new] true
	// [rows [1]] {}
}

func ExampleCompile() {
	p := Compile([]string{"rows", "[*]", "id"}, []string{"rows", "[*]", "name"})
	err := p.Each([]byte(`{"rows":[{"name":"Ana","id":9},{"id":18}]}`), func(m Match) error {
		fmt.Println(m.Index, m.Path, string(m.Value))
		return nil
	})
	if err != nil {
		panic(err)
	}
	// Output:
	// 1 [rows [0] name] Ana
	// 0 [rows [0] id] 9
	// 0 [rows [1] id] 18
}

func planResults(t *testing.T, p *Plan, doc string, want ...string) {
	t.Helper()
	var got []string
	err := p.Each([]byte(doc), func(m Match) error {
		if cap(m.Path) != len(m.Path) || cap(m.Value) != len(m.Value) {
			t.Fatalf("unbounded match %+v", m)
		}
		raw := string(m.Value)
		if m.Type == String {
			raw = `"` + raw + `"`
		}
		if !strings.HasSuffix(doc[:m.Offset], raw) {
			t.Fatalf("bad offset %d for %s", m.Offset, raw)
		}
		got = append(got, strconv.Itoa(m.Index)+"="+raw)
		return nil
	})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%.180s: got %q, %v, want %q", doc, got, err, want)
	}
}

func TestPlanSelectors(t *testing.T) {
	path := []string{"a", "[1]", "id"}
	p := Compile(path, []string{"a", "[*]", "id"}, path, []string{"a", "[1]"}, []string{"a", "[2]", "name"}, []string{"missing"})
	path[0] = "mutated"
	for i := 0; i < 2; i++ {
		planResults(t, p, `{"a":[{},{"id":3,"id":4},{"name":"n","id":5}]}`, "0=3", "1=3", "2=3", `3={"id":3,"id":4}`, `4="n"`, "1=5")
	}
	planResults(t, p, `{"a":null,"a":[{"id":1}]}`)
	planResults(t, Compile(nil, []string{"x"}, []string{"x", "a"}), `{"x":{"a":[1]}}`, "2=[1]", `1={"a":[1]}`, `0={"x":{"a":[1]}}`)
	planResults(t, Compile([]string{"[0]"}), `[{"x":3},{}]`, `0={"x":3}`)
	planResults(t, Compile([]string{"[0]"}), `{"[0]":5}`, "0=5")
	planResults(t, Compile([]string{"*"}, []string{"[*]"}), `{"*":1,"[*]":null}`, "0=1", "1=null")
	planResults(t, Compile([]string{""}, []string{"a.b"}), `{"a\u002eb":"x\n","":true}`, `1="x\n"`, "0=true")
	planResults(t, Compile([]string{"id"}, []string{"k"}), `{"id":1,"id":2,"k":3}`, "0=1", "1=3")
	planResults(t, Compile([]string{"x"}), `{"other":{"x":1},"skip":"a\"b","text":"hello","x":false}`, "0=false")
	planResults(t, Compile(), `{"a":[],"b":{},"v":"\u0041\t"}`, "-1=[]", "-1={}", `-1="\u0041\t"`)
	var paths [][]string
	for i := 0; i < 80; i++ {
		paths = append(paths, []string{strconv.Itoa(i)})
	}
	planResults(t, Compile(paths...), `{"65":1,"65":2,"79":0}`, "65=1", "79=0")
}

func TestPlanErrorsAndRecovery(t *testing.T) {
	p := Compile()
	for _, s := range []string{"", "  ", "{", "[", `{a:0}`, `{"abc`, `{"x"}`, `{"\z":1}`, `{"x":`, `{"x": `, `{"x":1`, `{"x":1 "y":0}`, `{"x":1,}`, `[1,]`, `[0`, `[1 2]`, `[0,`, `"a"0`, `true false`, `null{}`, `1e`, `tru`, `"`, "\"a\n\"", `"\u00zz"`, `"\x"`, `"\z"`, `"\u0001\n\q"`, `{"x":1;3}`, `[true9]`, `{} {}`} {
		if err := p.Each([]byte(s), nil); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	if _, err := Learn([]byte(`{"a":[1 2]}`)); err == nil {
		t.Fatal("accepted malformed sample")
	}
	planResults(t, p, `{"x":"recovered"}`, `-1="recovered"`)
	selected := Compile([]string{"id"})
	for _, bad := range []string{`{"x":[}`, `{"id":1,"tail":[]`, `{"id":1,"tail":[}`} {
		if err := selected.Each([]byte(bad), nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	stop := errors.New("stop")
	calls := 0
	for _, p := range []*Plan{p, selected, Compile(nil)} {
		if err := p.Each([]byte(`{"id":1,"next":2}`), func(m Match) error { calls++; return stop }); err != stop {
			t.Fatal(err)
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
	deep := strings.Repeat("[", planMaxDepth+1) + strings.Repeat("]", planMaxDepth+1)
	if err := p.Each([]byte(deep), nil); err == nil {
		t.Fatal("depth limit")
	}
}

func TestPlanBoundedMemory(t *testing.T) {
	p := Compile()
	doc := []byte("[" + strings.Repeat("0,", planMaxIndexes+1) + "0]")
	if err := p.Each(doc, nil); err != nil {
		t.Fatal(err)
	}
	if len(p.cache.indexes) > planMaxIndexes {
		t.Fatal("unbounded indexes")
	}
	for i := 0; i < planMaxHints*5; i++ {
		if err := p.Each([]byte(`{"`+strconv.Itoa(i)+`":null}`), nil); err != nil {
			t.Fatal(err)
		}
	}
	if p.cache.hints > planMaxHints || p.cache.bytes > planMaxBytes {
		t.Fatal("unbounded layout")
	}
	planResults(t, p, `{"after":{"new":"x"}}`, `-1="x"`)
	planResults(t, Compile(), `{"`+strings.Repeat("x", planMaxBytes)+`":1,"a":2}`, "-1=1", "-1=2")
}

func TestPlanReentrant(t *testing.T) {
	p := Compile([]string{"[*]", "id"})
	doc := []byte(`[{"id":11},{"id":42}]`)
	err := p.Each(doc, func(m Match) error {
		path := strings.Join(m.Path, ".")
		planResults(t, p, `[{"b":[],"id":9}]`, "0=9")
		if strings.Join(m.Path, ".") != path {
			t.Fatal("path changed under callback")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 64; i++ {
				sum := 0
				err := p.Each(doc, func(m Match) error {
					v, err := ParseInt(m.Value)
					sum += int(v)
					return err
				})
				if sum != 53 || err != nil {
					t.Errorf("sum=%d err=%v", sum, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestPlanIndexedScopes(t *testing.T) {
	p := Compile([]string{"[1]", "id"}, []string{"[*]", "name"})
	for i := 0; i < 2; i++ {
		planResults(t, p, `[{"id":1,"name":"a"},{"id":2,"name":"b"},{"id":3,"name":"c"}]`, `1="a"`, "0=2", `1="b"`, `1="c"`)
	}
	err := p.Each([]byte(`[{},{"id":1}]`), func(m Match) error {
		planResults(t, p, `[{"id":1},{"id":2}]`, "0=2")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The two buffers have different widths, different key spellings at
// each position, and different values. Repeating either after warming
// both should neither retain a document nor accumulate layout entries.
func TestPlanReuse(t *testing.T) {
	a := []byte(`[{"id":1,"tag":"a"},{"id":2,"tag":"b"}]`)
	b := []byte(`[{"tag":null,"\u0069d":302},{"tag":"long","id":-2}]`)
	for _, p := range []*Plan{Compile(), Compile([]string{"[*]", "id"})} {
		var sum int64
		read := func(m Match) error {
			if m.Type == Number {
				n, err := ParseInt(m.Value)
				sum += n
				return err
			}
			return nil
		}
		run := func() {
			sum = 0
			if err := p.Each(a, read); err != nil {
				panic(err)
			}
			if err := p.Each(b, read); err != nil {
				panic(err)
			}
			if sum != 303 {
				panic("incorrect result")
			}
		}
		run()
		hints := p.cache.hints
		// MC/DC probes can allocate independently of the reader.
		n := testing.AllocsPerRun(100, run)
		if p.cache.hints != hints || hints == 0 || (n != 0 && os.Getenv("REQPROOF_MCDC_MODE") == "") {
			t.Fatalf("warm scan has %g allocations, hints changed from %d to %d", n, hints, p.cache.hints)
		}
	}
}

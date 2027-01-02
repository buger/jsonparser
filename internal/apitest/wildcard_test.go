package apitest

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	jp "github.com/buger/jsonparser"
)

// Verifies: SYS-REQ-113 (wildcard path support)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// SYS-REQ-113:nominal:nominal
// SYS-REQ-113:boundary:nominal
// SYS-REQ-113:malformed_input:nominal
// SYS-REQ-113:malformed_input:negative
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestEachKeyWildcard(t *testing.T) {
	t.Run("single wildcard at end", func(t *testing.T) {
		data := []byte(`{"values":[1,"two",true,null]}`)
		var indices []int
		var values []string
		var types []jp.ValueType

		err := jp.EachKeyWildcard(data, func(idx int, value []byte, vt jp.ValueType, err error) {
			if err != nil {
				t.Fatalf("callback error = %v, want nil", err)
			}
			indices = append(indices, idx)
			values = append(values, string(value))
			types = append(types, vt)
		}, "values", "[*]")

		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if want := []int{0, 1, 2, 3}; !reflect.DeepEqual(indices, want) {
			t.Fatalf("indices = %v, want %v", indices, want)
		}
		if want := []string{"1", "two", "true", "null"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("values = %q, want %q", values, want)
		}
		if want := []jp.ValueType{jp.Number, jp.String, jp.Boolean, jp.Null}; !reflect.DeepEqual(types, want) {
			t.Fatalf("types = %v, want %v", types, want)
		}
	})

	t.Run("wildcard in middle", func(t *testing.T) {
		data := []byte(`{"users":[{"name":"Alice"},{"name":"Bob"}]}`)
		var names []string

		err := jp.EachKeyWildcard(data, func(_ int, value []byte, _ jp.ValueType, err error) {
			if err != nil {
				t.Fatalf("callback error = %v, want nil", err)
			}
			names = append(names, string(value))
		}, "users", "[*]", "name")

		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if want := []string{"Alice", "Bob"}; !reflect.DeepEqual(names, want) {
			t.Fatalf("names = %q, want %q", names, want)
		}
	})

	t.Run("multiple wildcards in nested arrays", func(t *testing.T) {
		data := []byte(`{"matrix":[[1,2],[3,4]]}`)
		var values []string

		err := jp.EachKeyWildcard(data, func(_ int, value []byte, _ jp.ValueType, err error) {
			if err != nil {
				t.Fatalf("callback error = %v, want nil", err)
			}
			values = append(values, string(value))
		}, "matrix", "[*]", "[*]")

		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if want := []string{"1", "2", "3", "4"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("values = %q, want %q", values, want)
		}
	})

	t.Run("wildcard requires array", func(t *testing.T) {
		calls := 0
		err := jp.EachKeyWildcard([]byte(`{"users":{"name":"Alice"}}`), func(_ int, _ []byte, _ jp.ValueType, _ error) {
			calls++
		}, "users", "[*]", "name")

		if !errors.Is(err, jp.MalformedArrayError) {
			t.Fatalf("EachKeyWildcard() error = %v, want %v", err, jp.MalformedArrayError)
		}
		if calls != 0 {
			t.Fatalf("callback calls = %d, want 0", calls)
		}
	})

	t.Run("empty array", func(t *testing.T) {
		calls := 0
		err := jp.EachKeyWildcard([]byte(`{"users":[]}`), func(_ int, _ []byte, _ jp.ValueType, _ error) {
			calls++
		}, "users", "[*]", "name")

		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if calls != 0 {
			t.Fatalf("callback calls = %d, want 0", calls)
		}
	})
}

// Verifies: SYS-REQ-113 (wildcard path support)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// SYS-REQ-113:nominal:nominal
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestArrayEachWildcard(t *testing.T) {
	data := []byte(`{"values":[10,20,30]}`)
	var indices []int
	var values []string
	var offsets []int

	count, err := jp.ArrayEachWildcard(data, func(idx int, value []byte, _ jp.ValueType, offset int, err error) error {
		if err != nil {
			return err
		}
		indices = append(indices, idx)
		values = append(values, string(value))
		offsets = append(offsets, offset)
		return nil
	}, "values", "[*]")

	if err != nil {
		t.Fatalf("ArrayEachWildcard() error = %v, want nil", err)
	}
	if count != 3 {
		t.Fatalf("ArrayEachWildcard() count = %d, want 3", count)
	}
	if want := []int{0, 1, 2}; !reflect.DeepEqual(indices, want) {
		t.Fatalf("indices = %v, want %v", indices, want)
	}
	if want := []string{"10", "20", "30"}; !reflect.DeepEqual(values, want) {
		t.Fatalf("values = %q, want %q", values, want)
	}
	if !(offsets[0] < offsets[1] && offsets[1] < offsets[2]) {
		t.Fatalf("offsets = %v, want strictly increasing offsets", offsets)
	}
}

// Verifies: SYS-REQ-113 (wildcard path support)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// SYS-REQ-113:nominal:nominal
// SYS-REQ-113:malformed_input:nominal
// SYS-REQ-113:malformed_input:negative
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestSetWildcard(t *testing.T) {
	t.Run("sets field on every item", func(t *testing.T) {
		data := []byte(`{"items":[{"id":1},{"id":2}]}`)
		got, err := jp.SetWildcard(data, []byte(`true`), "items", "[*]", "flag")
		if err != nil {
			t.Fatalf("SetWildcard() error = %v, want nil", err)
		}

		want := `{"items":[{"id":1,"flag":true},{"id":2,"flag":true}]}`
		if string(got) != want {
			t.Fatalf("SetWildcard() = %s, want %s", got, want)
		}
	})

	t.Run("multiple wildcards", func(t *testing.T) {
		data := []byte(`{"groups":[{"items":[{"flag":false},{"flag":false}]},{"items":[{"flag":false}]}]}`)
		got, err := jp.SetWildcard(data, []byte(`true`), "groups", "[*]", "items", "[*]", "flag")
		if err != nil {
			t.Fatalf("SetWildcard() error = %v, want nil", err)
		}

		want := `{"groups":[{"items":[{"flag":true},{"flag":true}]},{"items":[{"flag":true}]}]}`
		if string(got) != want {
			t.Fatalf("SetWildcard() = %s, want %s", got, want)
		}
	})

	t.Run("empty array is unchanged", func(t *testing.T) {
		data := []byte(`{"items":[]}`)
		got, err := jp.SetWildcard(data, []byte(`true`), "items", "[*]", "flag")
		if err != nil {
			t.Fatalf("SetWildcard() error = %v, want nil", err)
		}
		if string(got) != string(data) {
			t.Fatalf("SetWildcard() = %s, want unchanged %s", got, data)
		}
	})

	t.Run("wildcard requires array", func(t *testing.T) {
		_, err := jp.SetWildcard([]byte(`{"items":{"flag":false}}`), []byte(`true`), "items", "[*]", "flag")
		if !errors.Is(err, jp.MalformedArrayError) {
			t.Fatalf("SetWildcard() error = %v, want %v", err, jp.MalformedArrayError)
		}
	})
}

// Verifies: SYS-REQ-113 (wildcard path support)
// reqproof:proptest:skip targeted regression test; not a property-test subject
// SYS-REQ-113:boundary:nominal
//
// An element that does not contain the rest of the path is not a match, so
// it must be skipped rather than aborting the fan-out before later
// elements that do match are reported.
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestEachKeyWildcardSkipsMissing(t *testing.T) {
	t.Run("missing key in middle element", func(t *testing.T) {
		data := []byte(`{"items":[{"id":1},{"name":"x"},{"id":3}]}`)
		var values []string
		err := jp.EachKeyWildcard(data, func(_ int, value []byte, _ jp.ValueType, err error) {
			if err != nil {
				t.Fatalf("callback error = %v, want nil", err)
			}
			values = append(values, string(value))
		}, "items", "[*]", "id")
		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if want := []string{"1", "3"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("values = %q, want %q", values, want)
		}
	})

	t.Run("missing inner array in middle element", func(t *testing.T) {
		data := []byte(`{"groups":[{"items":[{"id":1}]},{"name":"x"},{"items":[{"id":2},{"id":3}]}]}`)
		var values []string
		err := jp.EachKeyWildcard(data, func(_ int, value []byte, _ jp.ValueType, err error) {
			if err != nil {
				t.Fatalf("callback error = %v, want nil", err)
			}
			values = append(values, string(value))
		}, "groups", "[*]", "items", "[*]", "id")
		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if want := []string{"1", "2", "3"}; !reflect.DeepEqual(values, want) {
			t.Fatalf("values = %q, want %q", values, want)
		}
	})

	t.Run("no element matches", func(t *testing.T) {
		data := []byte(`{"items":[{"name":"x"},{"name":"y"}]}`)
		calls := 0
		err := jp.EachKeyWildcard(data, func(_ int, _ []byte, _ jp.ValueType, _ error) {
			calls++
		}, "items", "[*]", "id")
		if err != nil {
			t.Fatalf("EachKeyWildcard() error = %v, want nil", err)
		}
		if calls != 0 {
			t.Fatalf("callback calls = %d, want 0", calls)
		}
	})

	t.Run("missing array before wildcard still errors", func(t *testing.T) {
		err := jp.EachKeyWildcard([]byte(`{}`), func(_ int, _ []byte, _ jp.ValueType, _ error) {
			t.Fatal("callback called for missing array")
		}, "items", "[*]", "id")
		if !errors.Is(err, jp.KeyPathNotFoundError) {
			t.Fatalf("EachKeyWildcard() error = %v, want %v", err, jp.KeyPathNotFoundError)
		}
	})
}

// Verifies: SYS-REQ-113 (wildcard path support)
// reqproof:proptest:skip targeted regression test; not a property-test subject
// SYS-REQ-113:boundary:nominal
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestSetWildcardSkipsMissingInnerArray(t *testing.T) {
	data := []byte(`{"groups":[{"items":[{"flag":false}]},{"name":"x"},{"items":[{"flag":false}]}]}`)
	got, err := jp.SetWildcard(data, []byte(`true`), "groups", "[*]", "items", "[*]", "flag")
	if err != nil {
		t.Fatalf("SetWildcard() error = %v, want nil", err)
	}
	want := `{"groups":[{"items":[{"flag":true}]},{"name":"x"},{"items":[{"flag":true}]}]}`
	if string(got) != want {
		t.Fatalf("SetWildcard() = %s, want %s", got, want)
	}
}

// Verifies: SYS-REQ-113
// SYS-REQ-113:malformed_input:negative
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestNestedWildcardRequiresActualArray(t *testing.T) {
	for _, doc := range []string{`[[1],"[2]",[3]]`, `[[1], "",[3]]`, `[[1],null,[3]]`, `[[1],{},[3]]`} {
		calls := 0
		err := jp.EachKeyWildcard([]byte(doc), func(idx int, value []byte, typ jp.ValueType, err error) {
			if idx != 0 || string(value) != "1" || typ != jp.Number || err != nil {
				t.Errorf("callback for %s = %d %q %v %v", doc, idx, value, typ, err)
			}
			calls++
		}, "[*]", "[*]")
		if err != jp.MalformedArrayError || calls != 1 {
			t.Errorf("EachKeyWildcard(%s) = %v, calls %d", doc, err, calls)
		}
		if _, err := jp.SetWildcard([]byte(doc), []byte("9"), "[*]", "[*]"); err != jp.MalformedArrayError {
			t.Errorf("SetWildcard(%s) = %v", doc, err)
		}
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestSparseWildcardPreservesTypesAndIndices(t *testing.T) {
	doc := []byte(`[{"a":[1]}, {}, "[2]", null, {"a":[]},{"a":[false,"v"]}]`)
	var got []string
	err := jp.EachKeyWildcard(doc, func(idx int, value []byte, typ jp.ValueType, err error) {
		if idx != len(got) || err != nil {
			t.Fatalf("callback index %d error %v", idx, err)
		}
		got = append(got, typ.String()+" "+string(value))
	}, "[*]", "a", "[*]")
	if err != nil || !reflect.DeepEqual(got, []string{"number 1", "boolean false", "string v"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

// Verifies: SYS-REQ-113
// SYS-REQ-113:boundary:nominal
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestSetWildcardKeepsSelectedArray(t *testing.T) {
	for _, tc := range []struct {
		name    string
		doc     string
		path    []string
		matches []string
		want    string
	}{
		{
			"absent inner array",
			`{"a":[{}],"a":[{"x":[1]}]}`,
			[]string{"a", "[*]", "x", "[*]"},
			nil,
			`{"a":[{}],"a":[{"x":[1]}]}`,
		},
		{
			"create missing field in first duplicate",
			`{"a":[{},{"x":2}],"a":[{"x":1},{"x":3}]}`,
			[]string{"a", "[*]", "x"},
			[]string{"2"},
			`{"a":[{"x":true},{"x":true}],"a":[{"x":1},{"x":3}]}`,
		},
		{
			"nested duplicates and sparse branches",
			` {"a":[ {"\u0078": [ {} , {"v":12345} ],"x":[{"v":4}]}, {}, {"x":[{"v":0}]} ],"a":[{},{"x":[{"v":1}]}]} `,
			[]string{"a", "[*]", "x", "[*]", "v"},
			[]string{"12345", "0"},
			` {"a":[ {"\u0078": [ {"v":true} , {"v":true} ],"x":[{"v":4}]}, {}, {"x":[{"v":true}]} ],"a":[{},{"x":[{"v":1}]}]} `,
		},
		{
			"first complete prefix",
			`{"a":{},"a":{"b":[false,null]},"a":{"b":[1,2]}}`,
			[]string{"a", "b", "[*]"},
			[]string{"false", "null"},
			`{"a":{},"a":{"b":[true,true]},"a":{"b":[1,2]}}`,
		},
		{
			"indexed parent and literal duplicate",
			` [ {"[1]":[{"v":0}],"[1]":[{"v":1}]} ] `,
			[]string{"[0]", "[1]", "[*]", "v"},
			[]string{"0"},
			` [ {"[1]":[{"v":true}],"[1]":[{"v":1}]} ] `,
		},
		{
			"scalar coercion stays local",
			`{"a":[1,"s",null],"a":[{"x":1}]}`,
			[]string{"a", "[*]", "x"},
			nil,
			`{"a":[{"x":true},{"x":true},{"x":true}],"a":[{"x":1}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.doc)
			var matches []string
			err := jp.EachKeyWildcard(data, func(i int, v []byte, _ jp.ValueType, err error) {
				if i != len(matches) || err != nil {
					t.Fatalf("callback %d: %v", i, err)
				}
				matches = append(matches, string(v))
			}, tc.path...)
			if err != nil || !reflect.DeepEqual(matches, tc.matches) {
				t.Fatalf("read %q, %v, want %q", matches, err, tc.matches)
			}
			got, err := jp.SetWildcard(data, []byte("true"), tc.path...)
			if err != nil || string(got) != tc.want || string(data) != tc.doc {
				t.Fatalf("write %s, %v, want %s; input now %s", got, err, tc.want, data)
			}
		})
	}
}

// Verifies: SYS-REQ-113
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestSetWildcardRejectsUnclosedArrayAncestor(t *testing.T) {
	const doc = `[{"a":[1]}`
	data := []byte(doc)
	got, err := jp.SetWildcard(data, []byte("2"), "[0]", "a", "[*]")
	if got != nil || err != jp.MalformedArrayError || string(data) != doc {
		t.Fatalf("write %q, %v, input now %q", got, err, data)
	}
	// Completing the ancestor allows the identical expansion.
	if out, e := jp.SetWildcard([]byte(doc+"]"), []byte("2"), "[0]", "a", "[*]"); e != nil || string(out) != `[{"a":[2]}]` {
		t.Fatalf("closed ancestor: %s, %v", out, e)
	}
}

// Verifies: SYS-REQ-113
// SYS-REQ-113:malformed_input:negative
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=F, wildcard_path_resolves_to_every_matched_element=F, wildcard_reports_target_error=T => TRUE
func TestSetWildcardExpansionErrors(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		want error
	}{
		{`{"b":[]}`, jp.KeyPathNotFoundError},
		{`{"a":[{"x":[1]},{"x":false}],"a":[{"x":[]}]}`, jp.MalformedArrayError},
		{`{"a":[{"x":[1]},{"x":[nope]}]}`, jp.UnknownValueTypeError},
	} {
		data := []byte(tc.doc)
		got, err := jp.SetWildcard(data, []byte("2"), "a", "[*]", "x", "[*]")
		if got != nil || err != tc.want || string(data) != tc.doc {
			t.Fatalf("SetWildcard(%s) = %q, %v, want nil, %v, input now %q", tc.doc, got, err, tc.want, data)
		}
	}
}

// Verifies: SYS-REQ-113
// reqproof:proptest:skip targeted regression test; not a property-test subject
// SYS-REQ-113:nominal:nominal
// MCDC SYS-REQ-113: wildcard_expansion_is_resolvable=T, wildcard_path_resolves_to_every_matched_element=T, wildcard_reports_target_error=F => TRUE
func TestSetWildcardAllocatesPerDocumentNotPerElement(t *testing.T) {
	const elements = 512
	data := []byte(`{"a":[` + strings.Repeat("0,", elements-1) + `0]}`)
	want := `{"a":[` + strings.Repeat("1,", elements-1) + `1]}`

	var got []byte
	var err error
	allocs := testing.AllocsPerRun(3, func() {
		got, err = jp.SetWildcard(data, []byte("1"), "a", "[*]")
	})
	if err != nil || string(got) != want {
		t.Fatalf("SetWildcard() = %s, %v, want %s", got, err, want)
	}
	// MC/DC probes allocate while recording branches. Keep output checks active.
	if allocs > 8 && os.Getenv("REQPROOF_MCDC_MODE") == "" {
		t.Fatalf("SetWildcard() allocated %.0f times for %d elements", allocs, elements)
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-113
// reqproof:proptest:skip targeted comparisons with concrete indexed Set calls
// SYS-REQ-113:malformed_input:negative
// SYS-REQ-113:boundary:nominal
func TestWildcardIndexedSetParity(t *testing.T) {
	for _, tc := range []struct {
		doc, value string
		count      int
		suffix     []string
	}{
		{`[{"x":0{}},{}]`, "1", 2, []string{"x"}},
		{`[[1,],{}]`, "1", 2, []string{"[0]"}},
		{`[0,0,0]`, "}", 3, nil},
		// Even a malformed replacement can change the next index.
		{`[0,0,0]`, "1,2", 3, nil},
		{`[{},{"x":0{}}]`, "1", 2, []string{"x"}},
		{`[ {  }, null, "s", 1, [] ]`, "true", 5, []string{""}},
		{`[ {"x":0}, {"x":1,"x":2}, {  }, "s", null ]`, `[0,1]`, 5, []string{"x"}},
		{`[ "", "x\n", "🦋", [],{} ]`, `"y"`, 5, nil},
		{`[{"[1]":0},[0,1],null]`, "7", 3, []string{"[1]"}},
	} {
		checkWildcardIndexes(t, tc.doc, tc.value, tc.count, tc.suffix)
	}
}

func checkWildcardIndexes(t *testing.T, doc, value string, count int, suffix []string) {
	t.Helper()
	want := []byte(doc)
	var wantErr error
	for i := 0; i < count; i++ {
		path := append([]string{"[" + strconv.Itoa(i) + "]"}, suffix...)
		want, wantErr = jp.Set(want, []byte(value), path...)
		if wantErr != nil {
			break
		}
	}
	raw := []byte(doc + "sentinel")
	got, err := jp.SetWildcard(raw[:len(doc)], []byte(value), append([]string{"[*]"}, suffix...)...)
	if err != wantErr || !bytes.Equal(got, want) || (got == nil) != (want == nil) || string(raw) != doc+"sentinel" {
		t.Errorf("SetWildcard(%q, %q, %q) = %q, %v, want %q, %v; input now %q", doc, value, suffix, got, err, want, wantErr, raw)
	}
}

func BenchmarkWildcardEdits(b *testing.B) {
	for _, n := range []int{16, 256, 1024} {
		for _, w := range []struct {
			name, before, after string
			path                []string
		}{
			{"replace", `{"id":0}`, `{"id":1}`, []string{"items", "[*]", "id"}},
			{"insert", `{}`, `{"id":1}`, []string{"items", "[*]", "id"}},
			{"scalar", "0", "1", []string{"items", "[*]"}},
		} {
			doc := func(v string) []byte { return []byte(`{"items":[` + strings.Repeat(v+",", n-1) + v + "]}") }
			in, want := doc(w.before), doc(w.after)
			b.Run(w.name+"/"+strconv.Itoa(n), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					got, err := jp.SetWildcard(in, []byte("1"), w.path...)
					if err != nil || !bytes.Equal(got, want) {
						b.Fatalf("unexpected output %q, %v", got, err)
					}
				}
			})
		}
	}
}

// Verifies: SYS-REQ-009, SYS-REQ-113 [property]
// reqproof:proptest wildcard.SetWildcard, wildcard.resume, parser.setConfig, parser.setSlot, parser.insertSlot, parser.missingSlot, parser.spliceSlot
// Compare the bulk write with concrete Set calls, including intermediate
// results that change later indexes or damage the mutation prefix.
func TestPropertyWildcardConcretePaths(t *testing.T) {
	elements := []string{`{"x":0}`, `{ }`, `{"x":0,"x":1}`, `"text"`, `[0,1]`, `null`, `{"x":0{}}`}
	for _, a := range elements {
		for _, b := range elements {
			for _, suffix := range [][]string{nil, {"x"}, {""}, {"[1]"}, {"a", "b"}} {
				for _, v := range []string{"7", `"x\n"`, "[0,1]", "1,2", "}"} {
					checkWildcardIndexes(t, "["+a+", "+b+", {}]", v, 3, suffix)
				}
			}
		}
	}
}

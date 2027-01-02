//go:build go1.18
// +build go1.18

package jsonparser

import (
	"encoding/json"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestSelectedPlanDifferential(t *testing.T) {
	paths := [][]string{
		{"rows", "[1]", "items", "*", "id"},
		{"rows", "[*]", "items", "[0]", "id"},
		{"rows", "*", "id"},
		{"rows", "[*]", "items", "[*]", "id"},
		{"rows", "[1]", "items", "[0]", "id"},
		{"rows", "*", "items", "*", "new"},
		{"rows", "[2]", "new"},
	}
	p := Compile(paths...)
	if err := p.Each([]byte(`{"rows":[{"id":0,"items":[]}]}`), nil); err != nil {
		t.Fatal(err)
	}

	// Filter the independent token stream in path argument order. In these
	// generated documents all targets are leaves and only indexes start with [.
	rng := rand.New(rand.NewSource(322))
	for round := 0; round < 128; round++ {
		rows := make([]interface{}, rng.Intn(8)+2)
		for i := range rows {
			items := make([]interface{}, rng.Intn(5)+1)
			for j := range items {
				options := []interface{}{nil, false, map[string]int{"new": j}, map[string]interface{}{
					"id": rng.Int63(), "new": randJSONString(rng),
				}}
				items[j] = options[rng.Intn(len(options))]
			}
			row := map[string]interface{}{"items": items, "id": i}
			switch rng.Intn(4) {
			case 0:
				delete(row, "id")
			case 1:
				row["new"] = true
			case 2:
				row["items"] = nil
			}
			rows[i] = row
		}
		doc, err := json.Marshal(map[string]interface{}{"rows": rows})
		if err != nil {
			t.Fatal(err)
		}
		var want, got []Match
		for _, leaf := range automaticPlanOracle(t, doc) {
		nextPath:
			for id, query := range paths {
				if len(query) != len(leaf.Path) {
					continue
				}
				for i, key := range query {
					if (key == "*" || key == "[*]") && strings.HasPrefix(leaf.Path[i], "[") {
						continue
					}
					if key != leaf.Path[i] {
						continue nextPath
					}
				}
				leaf.Index = id
				want = append(want, leaf)
			}
		}
		err = p.Each(doc, func(m Match) error {
			m.Path = append([]string(nil), m.Path...)
			m.Value = append([]byte{}, m.Value...)
			got = append(got, m)
			return nil
		})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: %v, got %+v, want %+v for %s", round, err, got, want, doc)
		}
	}
}

func TestSelectedPlanSkippedSuffix(t *testing.T) {
	p := Compile([]string{"[*]", "id"})
	// Slide odd and even backslash runs across every lane, including the
	// end of the classification batch. Later rows must be visited just once.
	for _, base := range []int{0, 960, 1984} {
		for n := base; n < base+128; n++ {
			tail := strings.Repeat("x", n) + `\\\"}][{\t\n\u0000\\`
			doc := []byte(`[{"id":0,"pad":"` + tail + `","more":[{}]},
				{"id":1,"pad":"[}]"},{"id":2,"pad":"` + tail + `"},{"id":3}]`)
			if !json.Valid(doc) {
				t.Fatal("invalid test data")
			}
			count := 0
			err := p.Each(doc, func(m Match) error {
				if string(m.Value) != strconv.Itoa(count) {
					t.Fatalf("padding %d: got %q at row %d", n, m.Value, count)
				}
				count++
				return nil
			})
			if err != nil || count != 4 {
				t.Fatalf("padding %d: got %d rows, err=%v", n, count, err)
			}
		}
	}
}

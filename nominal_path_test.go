package jsonparser

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"
)

// Verifies: SYS-REQ-004, SYS-REQ-005, SYS-REQ-013, SYS-REQ-020, SYS-REQ-021, SYS-REQ-024, SYS-REQ-032 [property]
// SYS-REQ-004:nominal:nominal
// SYS-REQ-005:nominal:nominal
// SYS-REQ-013:nominal:nominal
// reqproof:proptest parser.Get, parser.GetFloat, parser.ParseFloat, parser.GetBoolean, parser.ObjectEach
func TestNominalPathValuesAndCallbackStops(t *testing.T) {
	stop := errors.New("selected member reached")
	r := newRNG(jsonSeed + 61)
	for i := 0; i < 1024; i++ {
		// Use exact binary fractions so no tolerance can hide a wrong read.
		number := float64(r.Intn(200000)-100000) + 0.5
		token := strconv.FormatFloat(number, 'f', 1, 64)
		flag := i%2 == 0
		name := []string{"x\ny", `x\ny`, `"quoted"`, "雪\t"}[(i/2)%4]
		key, _ := json.Marshal(name)
		index := (i / 8) % 3
		items := make([]string, 3)
		for j := range items {
			items[j] = fmt.Sprintf(`{"n":0,"flag":%t,"tail":-1}`, !flag)
		}
		items[index] = fmt.Sprintf(`{"n":%s,"flag":%t,"tail":7}`, token, flag)
		// Both surrounding objects contain plausible matches at the wrong depth.
		doc := []byte(fmt.Sprintf(`{"n":2,%s:[%s,%s,%s],"flag":%t}`, key, items[0], items[1], items[2], !flag))
		slot := fmt.Sprintf("[%d]", index)
		if got, typ, _, err := Get(doc, name, slot, "n"); err != nil || typ != Number || string(got) != token {
			t.Fatalf("case %d Get = %q, %v, %v, want %s", i, got, typ, err, token)
		}
		if got, err := ParseFloat([]byte(token)); err != nil || got != number {
			t.Fatalf("case %d ParseFloat(%s) = %g, %v, want %g", i, token, got, err, number)
		}
		if got, err := GetFloat(doc, name, slot, "n"); err != nil || got != number {
			t.Fatalf("case %d GetFloat = %g, %v, want %g", i, got, err, number)
		}
		if got, err := GetBoolean(doc, name, slot, "flag"); err != nil || got != flag {
			t.Fatalf("case %d GetBoolean = %t, %v, want %t", i, got, err, flag)
		}

		names := []string{"n", "flag", "tail"}
		values := []string{token, strconv.FormatBool(flag), "7"}
		types := []ValueType{Number, Boolean, Number}
		limit := 1 + (i/24)%3
		count := 0
		err := ObjectEach(doc, func(k, v []byte, typ ValueType, _ int) error {
			if count >= limit || string(k) != names[count] || string(v) != values[count] || typ != types[count] {
				t.Fatalf("case %d unexpected callback %d for %q = %q (%v)", i, count, k, v, typ)
			}
			count++
			if count == limit {
				return stop
			}
			return nil
		}, name, slot)
		if err != stop || count != limit {
			t.Fatalf("case %d ObjectEach called %d times and returned %v, want %d and stop", i, count, err, limit)
		}
	}
}

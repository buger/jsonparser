package jsonparser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"testing"
)

// Verifies: SYS-REQ-009, SYS-REQ-110, SYS-REQ-112 [property]
// reqproof:proptest append.Append, parser.GetArrayLen, parser.GetObjectLen, parser.containerStart, parser.scanContainerLen
// reqproof:proptest parser.isContainerWhitespace, parser.validContainerPrimitive, parser.validJSONNumber
func TestPropertyContainerSizesAndAppend(t *testing.T) {
	r := newRNG(jsonSeed + 58)
	for i := 0; i < 1024; i++ {
		items := make([]interface{}, r.Intn(12))
		obj := map[string]interface{}{"items": items}
		for j := range items {
			items[j] = oracleRandomJSONValue(r, 2)
			obj[fmt.Sprintf("k\t%d", j)] = items[j]
		}
		raw, _ := json.MarshalIndent(obj, "", "\t")
		if got, err := GetObjectLen(raw); err != nil || got != len(obj) {
			t.Fatalf("GetObjectLen(%s) = %d, %v, want %d", raw, got, err, len(obj))
		}
		if got, err := GetArrayLen(raw, "items"); err != nil || got != len(items) {
			t.Fatalf("GetArrayLen(%s) = %d, %v, want %d", raw, got, err, len(items))
		}
		// Exercise append and creation, including empty existing arrays.
		name := "items"
		if i%3 == 0 {
			name, items = "missing", nil
		}
		value := oracleRandomJSONValue(r, 1)
		token, _ := json.Marshal(value)
		obj[name] = append(items, value)
		want, _ := json.Marshal(obj) // "missing" sorts last, matching insertion order
		got, err := Append(raw, token, name)
		var compact bytes.Buffer
		if err != nil || json.Compact(&compact, got) != nil || !bytes.Equal(compact.Bytes(), want) {
			t.Fatalf("Append(%s, %s, %s) = %s, %v, want %s", raw, token, name, got, err, want)
		}

		// Compare malformed and valid primitive spellings independently.
		digits := strconv.Itoa(r.Intn(10000) + 1)
		for _, s := range []string{digits, "-" + digits + ".1E+3", "0" + digits, digits + ".", digits + "e-"} {
			doc := []byte("[ \t" + s + "\r\n]")
			n, err := GetArrayLen(doc)
			if valid := json.Valid(doc); (valid && (err != nil || n != 1)) || (!valid && err != MalformedArrayError) {
				t.Fatalf("GetArrayLen(%q) = %d, %v, valid %v", doc, n, err, valid)
			}
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-007, SYS-REQ-115 [property]
// reqproof:proptest config.Config, config.Lenient, config.DefaultConfig, config.Get, config.GetString, config.Set, config.Delete
// reqproof:proptest config.ArrayEach, config.ObjectEach, parser.arrayEachConfig, parser.objectEachConfig, aliases.EachArray, aliases.EachObject
func TestPropertyConfigAndTraversal(t *testing.T) {
	r := newRNG(jsonSeed + 59)
	for i := 0; i < 1024; i++ {
		n := strconv.Itoa(r.Intn(100000))
		key := "k" + strconv.Itoa(i)
		for mode, cfg := range []Config{DefaultConfig, Lenient} {
			lenient := mode == 1
			quote, body := `"`, `x\n`+n
			if lenient {
				quote, body = "'", `\x\n`+n
			}
			name := quote + key + quote
			array := "[" + n + ",0]"
			tail := quote + "a" + quote + ":" + array + "}"
			doc := []byte("{" + name + ":" + quote + body + quote + "," + tail)
			if lenient {
				if _, err := DefaultConfig.GetString(doc, key); err == nil {
					t.Fatalf("default parser accepted single quotes and an unknown escape in %s", doc)
				}
			}
			raw, kind, _, err := cfg.Get(doc, key)
			if err != nil || kind != String || string(raw) != body {
				t.Fatalf("Get(%s) = %q, %v, %v", doc, raw, kind, err)
			}
			if got, err := cfg.GetString(doc, key); err != nil || got != "x\n"+n {
				t.Fatalf("GetString(%s) = %q, %v", doc, got, err)
			}
			if got, err := cfg.Set(doc, []byte("false"), key); err != nil || string(got) != "{"+name+":false,"+tail {
				t.Fatalf("Set(%s) = %s, %v", doc, got, err)
			}
			if got := cfg.Delete(doc, key); string(got) != "{"+tail {
				t.Fatalf("Delete(%s) = %s", doc, got)
			}
			count := 0
			visit := func(value []byte, kind ValueType, _ int, err error) {
				if err != nil || count >= 2 || kind != Number || string(value) != []string{n, "0"}[count] {
					t.Fatalf("array element %d in %s = %q, %v, %v", count, doc, value, kind, err)
				}
				count++
			}
			if _, err := cfg.ArrayEach(doc, visit, "a"); err != nil || count != 2 {
				t.Fatalf("ArrayEach(%s) called %d times, %v", doc, count, err)
			}
			count = 0
			member := func(k, value []byte, kind ValueType, _ int) error {
				if count >= 2 || string(k) != []string{key, "a"}[count] ||
					kind != []ValueType{String, Array}[count] || string(value) != []string{body, array}[count] {
					t.Fatalf("object member %d in %s = %q, %q, %v", count, doc, k, value, kind)
				}
				count++
				return nil
			}
			if err := cfg.ObjectEach(doc, member); err != nil || count != 2 {
				t.Fatalf("ObjectEach(%s) called %d times, %v", doc, count, err)
			}
			if !lenient {
				count = 0
				EachArray(doc, visit, "a")
				if count != 2 {
					t.Fatalf("EachArray(%s) called %d times", doc, count)
				}
				count = 0
				if err := EachObject(doc, member); err != nil || count != 2 {
					t.Fatalf("EachObject(%s) called %d times, %v", doc, count, err)
				}
			}
		}
	}
}

// Verifies: SYS-REQ-006, SYS-REQ-008, SYS-REQ-113 [property]
// reqproof:proptest aliases.EachArrayErr, parser.ArrayEachErr, parser.arrayEachErr, aliases.EachArrayWildcard, wildcard.ArrayEachWildcard
// reqproof:proptest eachkey.EachKeyErr, parser.hasArrayPath
func TestPropertyCallbackStops(t *testing.T) {
	r := newRNG(jsonSeed + 60)
	stop := errors.New("stop")
	for i := 0; i < 1024; i++ {
		items := make([]int, 1+r.Intn(10))
		paths := make([][]string, len(items))
		for j := range items {
			items[j] = r.Intn(100000)
			paths[j] = []string{"a", fmt.Sprintf("[%d]", j)}
		}
		raw, _ := json.Marshal(map[string][]int{"a": items})
		limit := 1 + r.Intn(len(items))
		signal, wantErr := stop, stop
		if i%2 == 0 {
			signal, wantErr = io.EOF, nil
		}
		seen := 0
		visit := func(idx int, value []byte, kind ValueType, err error) error {
			if idx != seen || seen >= limit || kind != Number || string(value) != strconv.Itoa(items[seen]) || err != nil {
				t.Fatalf("visit %d on %s = %d, %q, %v, %v", seen, raw, idx, value, kind, err)
			}
			seen++
			if seen == limit {
				return signal
			}
			return nil
		}
		count, err := EachArrayErr(raw, func(value []byte, kind ValueType, _ int, err error) error {
			return visit(seen, value, kind, err)
		}, "a")
		if err != wantErr || seen != limit || count != limit {
			t.Fatalf("EachArrayErr(%s) = count %d, visits %d, %v, want %d, %v", raw, count, seen, err, limit, wantErr)
		}
		seen = 0
		count, err = EachArrayWildcard(raw, func(idx int, value []byte, kind ValueType, _ int, err error) error {
			return visit(idx, value, kind, err)
		}, "a", "[*]")
		if err != wantErr || seen != limit || count != limit {
			t.Fatalf("EachArrayWildcard(%s) = count %d, visits %d, %v, want %d, %v", raw, count, seen, err, limit, wantErr)
		}
		seen = 0
		if err := EachKeyErr(raw, visit, paths...); err != wantErr || seen != limit {
			t.Fatalf("EachKeyErr(%s) = %d visits, %v, want %d, %v", raw, seen, err, limit, wantErr)
		}
	}
}

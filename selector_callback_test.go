package jsonparser

import (
	"strings"
	"testing"
)

// SYS-REQ-008, SYS-REQ-022, SYS-REQ-047, SYS-REQ-116
func TestSignedSelectors(t *testing.T) {
	for _, key := range []string{"[+1]", "[-0]", "[+0]", "[-1]"} {
		const doc = "[7,8]"
		if v, typ, off, err := Get([]byte(doc), key); err != KeyPathNotFoundError || v != nil || typ != NotExist || off != -1 {
			t.Errorf("Get %s returned %s, %s, %d, %v", key, v, typ, off, err)
		}
		if _, _, err := NewReaderParser(strings.NewReader(doc)).Get(key); err != KeyPathNotFoundError {
			t.Errorf("reader %s returned %v", key, err)
		}
		EachKey([]byte(doc), func(int, []byte, ValueType, error) { t.Errorf("EachKey matched %s", key) }, []string{key})
		if err := EachKeyErr([]byte(doc), func(int, []byte, ValueType, error) error { t.Errorf("EachKeyErr matched %s", key); return nil }, []string{key}); err != nil {
			t.Fatal(err)
		}
		if _, found := DeleteFound([]byte(doc), key); found {
			t.Errorf("DeleteFound matched %s", key)
		}
		obj := []byte(`{"` + key + `":7}`)
		if n, err := GetInt(obj, key); err != nil || n != 7 {
			t.Errorf("literal %s = %d, %v", key, n, err)
		}
	}
}

// SYS-REQ-006, SYS-REQ-008, SYS-REQ-052
func TestIndexedErrorDelivery(t *testing.T) {
	for _, prefix := range []string{"", "1,"} {
		for _, space := range []string{"", " ", "\r\n\t"} {
			raw := []byte("[" + prefix + space + "tru]")
			path := []string{"[0]"}
			want := 1
			if prefix != "" {
				path[0] = "[1]"
				want++
			}
			calls := 0
			var last error
			check := func(v []byte, typ ValueType, off int, err error) {
				calls++
				last = err
				if err != nil && (v != nil || off != len(raw)-4) {
					t.Errorf("bad token %q value %q at %d", raw, v, off)
				}
			}
			_, err := ArrayEach(raw, check)
			if calls != want || err != UnknownValueTypeError || last != err {
				t.Errorf("ArrayEach %q calls %d errors %v/%v", raw, calls, last, err)
			}
			calls, last = 0, nil
			count, err := ArrayEachErr(raw, func(v []byte, typ ValueType, off int, e error) error { check(v, typ, off, e); return nil })
			if calls != want || count != want || err != UnknownValueTypeError || last != err {
				t.Errorf("ArrayEachErr %q calls %d count %d errors %v/%v", raw, calls, count, last, err)
			}
			for _, withErr := range []bool{false, true} {
				calls = 0
				cb := func(i int, v []byte, typ ValueType, e error) {
					calls++
					if i != 0 || v != nil || e != UnknownValueTypeError {
						t.Errorf("EachKey %q: %d %s %v", raw, i, v, e)
					}
				}
				if withErr {
					if e := EachKeyErr(raw, func(i int, v []byte, typ ValueType, e error) error { cb(i, v, typ, e); return nil }, path); e != nil {
						t.Error(e)
					}
				} else {
					EachKey(raw, cb, path)
				}
				if calls != 1 {
					t.Errorf("EachKey %q error callback=%t calls=%d", raw, withErr, calls)
				}
			}
		}
	}
}

// SYS-REQ-006, SYS-REQ-052, SYS-REQ-055
func TestMissingArrayElementHasNoCallback(t *testing.T) {
	for _, doc := range []string{"[1,", "[1, ", "[1,]", "[1, ]", "[1,,2]", "[1, ,2]"} {
		cb := func(v []byte, typ ValueType, off int, err error) {
			if string(v) != "1" || typ != Number || off != 1 || err != nil {
				t.Fatalf("spurious callback for %q: %q %s %d %v", doc, v, typ, off, err)
			}
		}
		if _, err := ArrayEach([]byte(doc), cb); err == nil {
			t.Errorf("ArrayEach accepted %q", doc)
		}
		n, err := ArrayEachErr([]byte(doc), func(v []byte, typ ValueType, off int, e error) error { cb(v, typ, off, e); return nil })
		if n != 1 || err == nil {
			t.Errorf("ArrayEachErr(%q) count %d error %v", doc, n, err)
		}
	}
}

// SYS-REQ-112
func TestContainerCountValidationScope(t *testing.T) {
	for _, tc := range []struct {
		raw string
		n   int
		err error
	}{
		{"[1e]", 0, MalformedArrayError},
		{"[[1e]]", 1, nil},
		{"[[1e}]", 0, MalformedArrayError},
		{"[[1e]", 0, MalformedArrayError},
	} {
		if n, err := GetArrayLen([]byte(tc.raw)); n != tc.n || err != tc.err {
			t.Errorf("GetArrayLen(%s) = %d, %v", tc.raw, n, err)
		}
	}
	for _, tc := range []struct {
		raw string
		n   int
		err error
	}{
		{`{"a":1e}`, 0, MalformedObjectError},
		{`{"a":[1e],"a":2}`, 2, nil},
		{`{"a":[1e}}`, 0, MalformedObjectError},
	} {
		if n, err := GetObjectLen([]byte(tc.raw)); n != tc.n || err != tc.err {
			t.Errorf("GetObjectLen(%s) = %d, %v", tc.raw, n, err)
		}
	}
}

// SYS-REQ-008, SYS-REQ-055
func TestIndexedNumberRejectedBeforeDelivery(t *testing.T) {
	for _, tc := range []struct{ raw, key string }{{"[1e]", "[0]"}, {"[1, 1e]", "[1]"}, {"[1,1;2]", "[1]"}} {
		cb := func(_ int, v []byte, _ ValueType, e error) { t.Fatalf("%s delivered %q, %v", tc.raw, v, e) }
		EachKey([]byte(tc.raw), cb, []string{tc.key})
		err := EachKeyErr([]byte(tc.raw), func(i int, v []byte, typ ValueType, e error) error { cb(i, v, typ, e); return nil }, []string{tc.key})
		if err != nil {
			t.Errorf("unexpected callback error %v", err)
		}
	}
}

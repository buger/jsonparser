package jsonparser

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

// Verifies: SYS-REQ-010 (Delete)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-010: delete_found_matches_removal=T, delete_leaves_source_intact=T, delete_path_is_provided=T, delete_returns_empty_document_without_path=F => TRUE
func TestDeleteFound(t *testing.T) {
	tests := []struct {
		name  string
		data  string
		keys  []string
		want  string
		found bool
	}{
		{
			name:  "object key",
			data:  `{"a":1,"b":2}`,
			keys:  []string{"a"},
			want:  `{"b":2}`,
			found: true,
		},
		{
			name:  "nested key",
			data:  `{"a":{"b":1}}`,
			keys:  []string{"a", "b"},
			want:  `{"a":{}}`,
			found: true,
		},
		{
			name:  "array element",
			data:  `[1,2,3]`,
			keys:  []string{"[1]"},
			want:  `[1,3]`,
			found: true,
		},
		{
			name:  "missing key",
			data:  `{"a":1}`,
			keys:  []string{"b"},
			want:  `{"a":1}`,
			found: false,
		},
		{
			name:  "malformed value",
			data:  `{"a":`,
			keys:  []string{"a"},
			want:  `{"a":`,
			found: false,
		},
		{
			name:  "root",
			data:  `{"a":1}`,
			want:  ``,
			found: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data := []byte(test.data)
			original := append([]byte(nil), data...)

			got, found := DeleteFound(data, test.keys...)
			if found != test.found {
				t.Fatalf("DeleteFound found = %v; want %v", found, test.found)
			}
			if string(got) != test.want {
				t.Fatalf("DeleteFound result = %q; want %q", got, test.want)
			}
			if !bytes.Equal(data, original) {
				t.Fatalf("DeleteFound mutated input: got %q; want %q", data, original)
			}

			if !found && len(data) > 0 && &got[0] != &data[0] {
				t.Fatal("DeleteFound returned a copy when the key was not found")
			}
			if deleteResult := Delete(data, test.keys...); !bytes.Equal(deleteResult, got) {
				t.Fatalf("Delete result = %q; DeleteFound result = %q", deleteResult, got)
			}
		})
	}
}

// Verifies: SYS-REQ-008 (EachKey)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyPathWith100Components(t *testing.T) {
	testEachKeyPathDepth(t, 100)
}

// Verifies: SYS-REQ-008 (EachKey)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func TestEachKeyPathBeyondStackCapacity(t *testing.T) {
	testEachKeyPathDepth(t, stackArraySize+1)
}

func testEachKeyPathDepth(t *testing.T, depth int) {
	t.Helper()
	path := make([]string, depth)
	var data strings.Builder
	for i := range path {
		path[i] = "key" + strconv.Itoa(i)
		data.WriteString(`{"`)
		data.WriteString(path[i])
		data.WriteString(`":`)
	}
	data.WriteString(`"found"`)
	for range path {
		data.WriteByte('}')
	}

	checkEachKeyWithMissingPath(t, []byte(data.String()), [][]string{path}, false)
	callbacks := 0
	offset := EachKey([]byte(data.String()), func(idx int, value []byte, valueType ValueType, err error) {
		callbacks++
		if err != nil {
			t.Errorf("EachKey callback returned error: %v", err)
		}
		if idx != 0 {
			t.Errorf("EachKey callback index = %d; want 0", idx)
		}
		if valueType != String {
			t.Errorf("EachKey value type = %v; want %v", valueType, String)
		}
		if string(value) != "found" {
			t.Errorf("EachKey value = %q; want %q", value, "found")
		}
	}, path)

	if offset < 0 {
		t.Fatalf("EachKey did not find the %d-component path", depth)
	}
	if callbacks != 1 {
		t.Fatalf("EachKey callbacks = %d; want 1", callbacks)
	}
}

// Verifies: SYS-REQ-009 (Set)
// reqproof:proptest:skip targeted witness/regression test; not a property-test subject
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func TestCreateInsertComponentUsesCalculatedCapacity(t *testing.T) {
	tests := []struct {
		name     string
		keys     []string
		setValue string
		comma    bool
		object   bool
		want     string
	}{
		{
			name:     "object key",
			keys:     []string{"key"},
			setValue: `1`,
			object:   true,
			want:     `{"key":1}`,
		},
		{
			name:     "nested object key",
			keys:     []string{"a", "b"},
			setValue: `true`,
			comma:    true,
			want:     `,"a":{"b":true}`,
		},
		{
			name:     "array root",
			keys:     []string{"[3]"},
			setValue: `"value"`,
			want:     `["value"]`,
		},
		{
			name:     "nested array",
			keys:     []string{"items", "[2]"},
			setValue: `null`,
			object:   true,
			want:     `{"items":[null]}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setValue := []byte(test.setValue)
			size := calcAllocateSpace(test.keys, setValue, test.comma, test.object)
			got := createInsertComponent(test.keys, setValue, test.comma, test.object)

			if string(got) != test.want {
				t.Fatalf("createInsertComponent result = %q; want %q", got, test.want)
			}
			if test.object {
				out, err := Set([]byte("{}"), setValue, test.keys...)
				if err != nil || !bytes.Equal(out, got) {
					t.Fatalf("Set produced %q, %v for component %q", out, err, got)
				}
			}
			if len(got) != size {
				t.Fatalf("createInsertComponent length = %d; calculated size = %d", len(got), size)
			}
			if cap(got) != size {
				t.Fatalf("createInsertComponent capacity = %d; calculated size = %d", cap(got), size)
			}
		})
	}
}

// Check the component against a public Set call before measuring its cost.
// The raw benchmark payload is a string body, so quote it for the document.
func checkSetBenchmark(b *testing.B, keys []string, value []byte, build func([]string, []byte, bool, bool) []byte) {
	b.Helper()
	token := Escape(string(value))
	want := build(keys, token, false, true)
	out, err := Set([]byte("{}"), token, keys...)
	if err != nil || !bytes.Equal(out, want) {
		b.Fatalf("Set and component disagree: %q, %v, want %q", out, err, want)
	}
	if got, err := GetString(out, keys...); err != nil || got != string(value) {
		b.Fatalf("inserted leaf = %q, %v", got, err)
	}
}

var benchmarkSetInsertResult []byte

// BenchmarkSet models Set's former incrementally-grown bytes.Buffer.
//
// Verifies: SYS-REQ-009 (Set)
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func BenchmarkSet(b *testing.B) {
	keys := make([]string, 100)
	for i := range keys {
		keys[i] = "key" + strconv.Itoa(i)
	}
	setValue := bytes.Repeat([]byte("value"), 100)

	checkSetBenchmark(b, keys, setValue, createInsertComponentBuffered)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkSetInsertResult = createInsertComponentBuffered(keys, setValue, false, true)
	}
}

// BenchmarkSetPreAllocated measures Set's calcAllocateSpace-backed component
// construction.
//
// Verifies: SYS-REQ-009 (Set)
// MCDC SYS-REQ-009: set_creates_missing_path=T, set_path_is_provided=T, set_path_is_usable=T, set_preserves_unrelated_values=T, set_required_span_is_malformed=F, set_returns_bytes=T, set_returns_not_found_error=F, set_returns_parse_error=F, set_returns_updated_document=T, set_target_exists=F => TRUE
func BenchmarkSetPreAllocated(b *testing.B) {
	keys := make([]string, 100)
	for i := range keys {
		keys[i] = "key" + strconv.Itoa(i)
	}
	setValue := bytes.Repeat([]byte("value"), 100)

	checkSetBenchmark(b, keys, setValue, createInsertComponent)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkSetInsertResult = createInsertComponent(keys, setValue, false, true)
	}
}

func createInsertComponentBuffered(keys []string, setValue []byte, comma, object bool) []byte {
	var buffer bytes.Buffer
	isIndex := len(keys[0]) > 0 && keys[0][0] == '['

	if comma {
		buffer.WriteByte(',')
	}
	if isIndex && !comma {
		buffer.WriteByte('[')
	} else {
		if object {
			buffer.WriteByte('{')
		}
		if !isIndex {
			buffer.WriteByte('"')
			buffer.WriteString(keys[0])
			buffer.WriteString(`":`)
		}
	}

	for i := 1; i < len(keys); i++ {
		if len(keys[i]) > 0 && keys[i][0] == '[' {
			buffer.WriteByte('[')
		} else {
			buffer.WriteString(`{"`)
			buffer.WriteString(keys[i])
			buffer.WriteString(`":`)
		}
	}
	buffer.Write(setValue)
	for i := len(keys) - 1; i > 0; i-- {
		if len(keys[i]) > 0 && keys[i][0] == '[' {
			buffer.WriteByte(']')
		} else {
			buffer.WriteByte('}')
		}
	}
	if isIndex && !comma {
		buffer.WriteByte(']')
	}
	if object && !isIndex {
		buffer.WriteByte('}')
	}

	return buffer.Bytes()
}

// Verify the actual workload once outside the timed loop. The extra miss
// checks that completing the scan does not emit a spurious callback.
func checkEachKeyWithMissingPath(t testing.TB, data []byte, paths [][]string, useErr bool) {
	t.Helper()
	requests := append(paths[:len(paths):len(paths)], []string{"absent"})
	seen := make([]bool, len(paths))
	visit := func(i int, value []byte, typ ValueType, err error) {
		if i < 0 || i >= len(paths) || seen[i] {
			t.Fatalf("unexpected or duplicate callback %d", i)
		}
		seen[i] = true
		want, kind, _, e := Get(data, paths[i]...)
		if err != nil || e != nil || typ != kind || !bytes.Equal(value, want) {
			t.Fatalf("callback %d = %q, %v, %v, Get = %q, %v, %v", i, value, typ, err, want, kind, e)
		}
	}
	if useErr {
		if err := EachKeyErr(data, func(i int, value []byte, typ ValueType, err error) error {
			visit(i, value, typ, err)
			return nil
		}, requests...); err != nil {
			t.Fatal(err)
		}
	} else if end := EachKey(data, visit, requests...); end != -1 {
		t.Fatalf("scan with missing path ended at %d", end)
	}
	for i, found := range seen {
		if !found {
			t.Fatalf("no callback for path %d", i)
		}
	}
}

var benchmarkEachKeyResult int
var benchmarkEachKeyValue []byte

func benchDenseArrayFixture(n int) ([]byte, [][]string) {
	var buf bytes.Buffer
	buf.WriteString(`{"array":[`)
	paths := make([][]string, n)
	for i := 0; i < n; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(`{"v":`)
		buf.WriteString(strconv.Itoa(i))
		buf.WriteByte('}')
		paths[i] = []string{"array", "[" + strconv.Itoa(i) + "]", "v"}
	}
	buf.WriteString(`]}`)
	return buf.Bytes(), paths
}

func benchIdleArraysFixture(fields int) ([]byte, [][]string) {
	var buf bytes.Buffer
	buf.WriteString(`{"o":{`)
	paths := make([][]string, fields)
	for i := 0; i < fields; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(`"k`)
		buf.WriteString(strconv.Itoa(i))
		buf.WriteString(`":[1,2,3,4,5]`)
		paths[i] = []string{"o", "k" + strconv.Itoa(i)}
	}
	buf.WriteString(`}}`)
	return buf.Bytes(), paths
}

func benchSharedTerminalFixture(n int) ([]byte, [][]string) {
	paths := make([][]string, n)
	for i := range paths {
		paths[i] = []string{"array", "[0]"}
	}
	return []byte(`{"array":["x"]}`), paths
}

// BenchmarkEachKeyDenseArray measures bulk extraction of every element of an
// array of objects by index, the core EachKey workload.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeyDenseArray128(b *testing.B) {
	data, paths := benchDenseArrayFixture(128)
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeyDenseArray1024(b *testing.B) {
	data, paths := benchDenseArrayFixture(1024)
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// BenchmarkEachKeySparseArray measures two wanted indexes inside a large array.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeySparseArray(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i := 0; i < 16384; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(strconv.Itoa(i))
	}
	buf.WriteByte(']')
	data := buf.Bytes()
	paths := [][]string{{"[3]"}, {"[16380]"}}
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// BenchmarkEachKeyIdleArrays measures array-heavy documents whose paths never
// target an array: every array must be skipped at minimal cost.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeyIdleArrays62(b *testing.B) {
	data, paths := benchIdleArraysFixture(62)
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeyIdleArrays128(b *testing.B) {
	data, paths := benchIdleArraysFixture(128)
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// BenchmarkEachKeySharedTerminal measures many identical terminal paths
// requesting one index of a one-element array, the worst case for grouping
// registration.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeySharedTerminal128(b *testing.B) {
	data, paths := benchSharedTerminalFixture(128)
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeySharedTerminal1024(b *testing.B) {
	data, paths := benchSharedTerminalFixture(1024)
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// BenchmarkEachKeyFlatObject measures the object branch alone, which must be
// unaffected by array bookkeeping.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeyFlatObject62(b *testing.B) {
	data, paths := benchIdleArraysFixture(0)
	var buf bytes.Buffer
	buf.WriteString(`{`)
	paths = paths[:0]
	for i := 0; i < 62; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(`"k`)
		buf.WriteString(strconv.Itoa(i))
		buf.WriteString(`":`)
		buf.WriteString(strconv.Itoa(i))
		paths = append(paths, []string{"k" + strconv.Itoa(i)})
	}
	buf.WriteByte('}')
	data = buf.Bytes()
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

// BenchmarkEachKeyErrDenseArray mirrors the dense workload for the erroring
// variant.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeyErrDenseArray128(b *testing.B) {
	data, paths := benchDenseArrayFixture(128)
	checkEachKeyWithMissingPath(b, data, paths, true)
	cb := func(i int, v []byte, vt ValueType, e error) error { benchmarkEachKeyValue = v; return nil }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := EachKeyErr(data, cb, paths...); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkEachKeySparseArrayObjects mirrors the sparse workload with object
// elements, the shape real payloads use.
//
// Verifies: SYS-REQ-008
// MCDC SYS-REQ-008: eachkey_callback_receives_found_values=T, eachkey_completes_requested_scan=T, eachkey_malformed_input_returns_error=F, missing_multipath_request_does_not_emit_callback=T, multipath_requests_are_provided=T, multipath_value_scan_failed=F => TRUE
func BenchmarkEachKeySparseArrayObjects(b *testing.B) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	for i := 0; i < 16384; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(`{"i":`)
		buf.WriteString(strconv.Itoa(i))
		buf.WriteString(`,"s":"value"}`)
	}
	buf.WriteByte(']')
	data := buf.Bytes()
	paths := [][]string{{"[3]", "i"}, {"[16380]", "i"}}
	checkEachKeyWithMissingPath(b, data, paths, false)
	cb := func(i int, v []byte, vt ValueType, e error) { benchmarkEachKeyValue = v }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchmarkEachKeyResult = EachKey(data, cb, paths...)
	}
}

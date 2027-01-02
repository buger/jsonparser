# jsonparser

The [**fastest JSON parser for Go**](https://blog.reqproof.com/p/celebrating-ten-years-of-jsonparser) in our field extraction benchmarks. **Zero dependencies. No cgo required.**

[![Go Report Card](https://goreportcard.com/badge/github.com/buger/jsonparser)](https://goreportcard.com/report/github.com/buger/jsonparser)
[![Go Reference](https://pkg.go.dev/badge/github.com/buger/jsonparser.svg)](https://pkg.go.dev/github.com/buger/jsonparser)
[MIT license](LICENSE)

Read and update individual JSON fields in Go without defining a struct.
Pass a path to `Get` to read a slice of the original input, use `EachKey`
for several paths, or use `ReaderParser` to read from an `io.Reader`.

[Read plans](#reusing-a-read-plan) · [Reference](#reference) · [Benchmarks](#benchmarks) · [Blood](#blood) · [C11](#c11) · [Formal verification](#formal-verification) · [Changelog](CHANGELOG.md)

The library keeps Go 1.13 as its minimum. [CI](.github/workflows/go.yml)
builds the package at that minimum and runs native, portable and race tests
on ARM64 and AMD64 with both [supported Go release lines](https://go.dev/doc/devel/release#policy).
The benchmark module and verification tools have separate requirements.

## Example

```sh
go get github.com/buger/jsonparser
```

Use one argument per path component. An array index such as `"[0]"` selects
the first element.

```go
package main

import (
    "fmt"
    "log"

    "github.com/buger/jsonparser"
)

func main() {
    data := []byte(`{
        "person": {
            "name": {"fullName": "Leonid Bugaev"},
            "github": {"followers": 109},
            "avatars": [{"url": "https://example.com/avatar.png"}]
        }
    }`)

    name, err := jsonparser.GetString(data, "person", "name", "fullName")
    if err != nil {
        log.Fatal(err)
    }
    followers, err := jsonparser.GetInt(data, "person", "github", "followers")
    if err != nil {
        log.Fatal(err)
    }
    avatar, err := jsonparser.GetString(data, "person", "avatars", "[0]", "url")
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(name, followers, avatar)
    // Leonid Bugaev 109 https://example.com/avatar.png
}
```

## Lenient Parsing

The package-level functions disable parsing extensions by default.
For inputs with single-quoted strings or non-standard escapes, use a `Config`.

```go
data := []byte(`{'name':'Ada','role':'engineer'}`)

name, err := jsonparser.Lenient.GetString(data, "name")
// name == "Ada"
```

`Lenient` enables both compatibility options. You can also enable only the
extension your input requires:

```go
config := jsonparser.Config{AllowUnknownEscapes: true}
data := []byte("{\"path\":\"docs\\`draft\\x\"}")

path, err := config.GetString(data, "path")
// path == "docs`draftx"
```

The config-aware `Get`, `GetString`, `Set`, `Delete`, `ArrayEach`, and
`ObjectEach` methods share the same signatures and behavior as their
package-level counterparts apart from the enabled parsing extensions.
`jsonparser.DefaultConfig` disables both extensions. `jsonparser.Lenient` enables
`AllowSingleQuotes` and `AllowUnknownEscapes`.

## Reusing a read plan

When you want **every field**, give `Learn` a sample. It learns the key
order in nested objects and arrays. The sample can be discarded immediately.
New keys, reordered fields and changed value types are picked up as they arrive.

```go
plan, err := jsonparser.Learn([]byte(`{"rows":[{"id":1}]}`))
if err != nil {
    return err
}
next := []byte(`{"rows":[{"id":219,"new":true},{}]}`)
err = plan.Each(next, func(m jsonparser.Match) error {
    fmt.Println(m.Path, string(m.Value))
    return nil
})
if err != nil {
    return err
}
// [rows [0] id] 219
// [rows [0] new] true
// [rows [1]] {}
```

Automatic traversal visits every scalar and empty container, including
duplicate keys, in document order. `m.Index` is −1. With no sample, start
with `jsonparser.Compile()` and the first call to `Each` learns as it reads.

When you only need **selected fields**, compile the paths once. The plan
shares their common prefixes, checks the observed key order on each row
and can skip the rest of an object once all requested names have been seen.

```go
plan := jsonparser.Compile(
    []string{"users", "[*]", "username"},
    []string{"topics", "topics", "[*]", "id"},
    []string{"topics", "topics", "[*]", "slug"},
)
for _, doc := range documents {
    if err := plan.Each(doc, func(m jsonparser.Match) error {
        fmt.Println(m.Index, m.Path, m.Type, string(m.Value))
        return nil
    }); err != nil {
        return err
    }
}
```

- `Index` identifies the requested path, starting at zero. A missing path
  has no callback. The first occurrence of each object name wins. In arrays,
  `[*]` or `*` matches every element and `[2]` selects the third. In objects
  these components are literal keys. An empty path selects the root.
- `Path` has decoded keys and concrete indexes such as `[3]`. `Value` follows
  `Get` and preserves escapes inside strings without the surrounding quotes.
  `Offset` is the byte position after the full token. Both slices are
  read-only and borrowed for the callback. Copy them to retain the result.
- Matches arrive by ending offset. Children precede a selected parent.
  Overlapping requests for the same value run in argument order. Returning
  an error stops the walk immediately. Earlier callbacks are never replayed.
- Plans support concurrent calls. Reuse one per worker to get the most
  benefit from learning. For valid in-memory JSON only. Traversal stops
  beyond 10,000 nested containers. Skipped data may go unchecked. The plan
  has no effect on ordinary lookups, streaming readers or edits.

See the [plan measurements](benchmark/PLANS.md) for cold starts, repeated
reads and inputs with changing layouts.

## Streaming

`ReaderParser` provides the same path-based lookup model for JSON read from an
`io.Reader`, so a large document does not need to be loaded into a single byte
slice:

```go
file, err := os.Open("large.json")
if err != nil {
	log.Fatal(err)
}
defer file.Close()

parser := jsonparser.NewReaderParser(file)
name, err := parser.GetString("person", "name", "fullName")
```

To process a root array incrementally, use `ArrayEach`. Each callback value is
valid for the duration of the callback. Copy it if it must be retained.

```go
parser := jsonparser.NewReaderParser(file)
err := parser.ArrayEach(func(value []byte, valueType jsonparser.ValueType, err error) {
	if err != nil {
		return
	}
	process(value, valueType)
})
```

The parser reuses a 64 KiB read buffer by default. To limit each read
further, use `jsonparser.Config{MaxBufferSize: size}`. A token split
across reads can grow the reusable buffer to two chunks. A complete
member name, selected value or array element can require more space.
The parser handles those larger captures separately. Create a new
`ReaderParser` for each lookup or array traversal.
`Get()` reads the root. `Get("")` selects the member with an empty name.
For example, `GetString("packages", "", "name")` reads the root package name
in `{"packages":{"":{"name":"demo"}}}`.

`ReaderParser` also honors `AllowSingleQuotes` and `AllowUnknownEscapes`.

## Reference

See the [package documentation](https://pkg.go.dev/github.com/buger/jsonparser) for the full API.

### **`Get`**

```go
func Get(data []byte, keys ...string) (value []byte, dataType ValueType, offset int, err error)
```

`Get` returns the bytes of the selected value, its type and the offset just
past the value. Without keys it reads the first value. A missing path returns
`nil`, `NotExist`, offset `-1` and `KeyPathNotFoundError`. For example,
`"a", "[0]"` is missing in `{"a":1,"b":[7]}`. The index applies only to
`a`. Check the error before using the result.

The returned slice shares memory with `data`. Copy it if you plan to reuse
the input buffer. For strings, `Get` removes the surrounding quotes and leaves
escape sequences intact.

### **`GetString`**

```go
func GetString(data []byte, keys ...string) (string, error)
```

Use `GetString` for a decoded Go string, including Unicode escapes.

### **`GetUnsafeString`**

```go
s, err := jsonparser.GetUnsafeString(data, "person", "name", "fullName")
```

`GetUnsafeString` returns the raw value as a string without decoding escapes.
The string may share memory with the input. Leave the buffer unchanged for
as long as you use the string. App Engine and TinyGo builds copy the bytes.

A raw control byte in a directly selected string now returns
`UnescapedControlCharacterError`. Encode a newline as `\n`, for example.
`ParseString` returns `MalformedValueError` for a raw control in a token body.
A malformed container can prevent a path from resolving at all. A successful
read of one field does not validate the entire document. A selected array or
object must have matching nested delimiters. When locating a field, the
parser can still skip damaged siblings or read a complete child of an
unfinished parent.

`Get` classifies a token starting with a digit or minus sign as `Number`.
For example, `1e` has that tag, but `GetFloat` returns `MalformedValueError`.
An unrecognized token such as `truex` gives `Unknown` and `UnknownValueTypeError`.

### **`GetBoolean`**, **`GetInt`** and **`GetFloat`**
```go
func GetBoolean(data []byte, keys ...string) (bool, error)
func GetFloat(data []byte, keys ...string) (float64, error)
func GetInt(data []byte, keys ...string) (int64, error)
```
These helpers return an error if the field has the wrong type.

### Raw token conversion

Pass the token body to `ParseInt`, `ParseFloat` or `ParseBoolean` without
surrounding whitespace. Empty input returns zero or false with
`MalformedValueError`. A lone sign is not an integer. Out-of-range signed
integers give `OverflowIntegerError`. Only the lowercase literals `true`
and `false` are booleans. Raw floating-point conversion uses Go's
`strconv.ParseFloat` grammar, which also accepts `+1` and `NaN`.
Use a JSON validator if you need to enforce the document grammar.

`ParseString` takes the bytes between the quotes. An empty body is valid.
Malformed hex escapes and an unfinished escape give `MalformedValueError`.
A lone escaped surrogate decodes to U+FFFD. Literal high bytes, including
invalid UTF-8, pass through unchanged. `Escape` adds quotes and escapes
control bytes, quotes and backslashes.

### **`GetFloatWithRangeError`** and **`ParseFloatWithRangeError`**

<!-- Documents: SYS-REQ-013, SYS-REQ-117 -->
```go
func GetFloatWithRangeError(data []byte, keys ...string) (float64, error)
func ParseFloatWithRangeError(b []byte) (float64, error)
```

When conversion succeeds, `ParseFloat` returns the rounded `float64` value.
`GetFloat` and `ParseFloat` continue to return zero and `MalformedValueError`
when a number overflows `float64`. To distinguish overflow from invalid syntax,
use `GetFloatWithRangeError` for a field or `ParseFloatWithRangeError` for a raw token.

```go
doc := []byte(`{"amount":1e400}`)
value, err := jsonparser.GetFloatWithRangeError(doc, "amount")
// value is +Inf and err == jsonparser.OverflowFloatError
```

Both helpers return infinity with the sign of the number on overflow.
Check the error before using the value. A malformed token such as `1e+`
still returns zero and `MalformedValueError`. A tiny number such as
`1e-400` rounds to zero without an error.

### **`EachArray`**
```go
func EachArray(data []byte, cb func(value []byte, dataType ValueType, offset int, err error), keys ...string)
```
`EachArray` calls the callback for each array element and discards the final
offset and error. Use `ArrayEach` to check both return values. Use `EachArrayErr` to
stop early or `EachArrayWildcard` for wildcard paths. The aliases `ArrayEach`,
`ArrayEachErr` and `ArrayEachWildcard` remain available.

For a successful array callback, the offset counts bytes from the start of
the original input. It points to the first byte of a non-string value.
For strings, the offset is two bytes after the opening quote, even for
an empty string. Subtract one to locate the raw string content. For example,
in `[12, "x"]` the offsets are 1 and 7. The byte `x` is at index 6.

```go
// Inside the callback, after checking err.
start := offset
if dataType == jsonparser.String {
    start--
}
end := start + len(value)
raw := data[start:end:end] // Same bytes as value, including any escapes.
```

This convention applies to the array callback aliases and wildcard variants.
On a malformed token the error callback reports the token start. The offset
returned by `ArrayEach` itself locates the closing bracket on success.

### **`EachObject`**

```go
func EachObject(data []byte, callback func(key []byte, value []byte, dataType ValueType, offset int) error, keys ...string) error
```

Return an error from the callback to stop iteration. `ObjectEach` remains
available as an alias. Treat the key and value as borrowed, read-only bytes.
Each slice has capacity equal to its length, so appending allocates separate
storage. Keys are decoded. String values retain their escapes without the
surrounding quotes. Call `ParseString` to decode them.

If the input ends just after `{` and optional whitespace, iteration returns
`MalformedJsonError` before the first callback. A trailing comma, a missing
closing brace after a complete member or an invalid number returns
`MalformedObjectError`. Earlier callbacks may already have run.

```go
err := jsonparser.EachObject(data, func(key, value []byte, _ jsonparser.ValueType, _ int) error {
    fmt.Printf("%s = %s\n", key, value)
    return nil
}, "person", "name")
```

### **`EachKey`**

```go
func EachKey(data []byte, cb func(idx int, value []byte, dataType ValueType, err error), paths ...[]string) int
```

Read several paths in one traversal. Use `idx` to identify the requested path
instead of relying on callback order. Leave the path slices and their contents
unchanged until `EachKey` or `EachKeyErr` returns.

```go
paths := [][]string{
    {"person", "name", "fullName"},
    {"person", "avatars", "[0]", "url"},
}
jsonparser.EachKey(data, func(idx int, value []byte, _ jsonparser.ValueType, err error) {
    if err == nil {
        fmt.Printf("%v = %s\n", paths[idx], value)
    }
}, paths...)
```

### **`Set`**

```go
func Set(data []byte, setValue []byte, keys ...string) ([]byte, error)
```

<!-- Documents: SYS-REQ-009 -->
Use the returned document after an update. Pass a complete JSON value,
including quotes for a string, or use `SetString`. An index past the end
of an existing array appends one element. This API is experimental.

Pass decoded member names to `Set`. The library escapes quotes, backslashes
and control bytes in new names. A missing key such as `[typescript]` or
`[*]` is an ordinary object member. A numeric component such as `[0]`
can create an array. An existing object member with that name takes
precedence. When names repeat, `Get`, `Set` and `Delete` select the first
occurrence that satisfies the complete path.

Creating a path can replace a value with a different container type.
For example, setting `"a", "[0]"` to `9` in `{"a":1,"b":[7]}` produces
`{"a":[9],"b":[7]}`. Fields outside the replaced subtree stay unchanged.
If the root itself needs a different container type, the entire root can
be replaced.

```go
updated, err := jsonparser.Set(data, []byte(`"https://example.com/new.png"`), "person", "avatars", "[0]", "url")
```

### **`Delete`**

```go
func Delete(data []byte, keys ...string) []byte
```

<!-- Documents: SYS-REQ-033, SYS-REQ-034 -->
`Delete` removes only the selected member or element. Other members and
elements retain their values and relative order. A path component such
as `"[0]"` selects a literal member in an object and an index in an array.
Pass decoded key names, including literal backslashes. A missing path
returns the original bytes, including whitespace, and `DeleteFound`
reports false. With no keys, deletion removes the entire document.
Deletion also leaves the input unchanged when the selected member ends at
EOF with only whitespace after it, or its enclosing array never closes.
This API is experimental.

```go
updated := jsonparser.Delete(data, "person", "avatars", "[0]", "url")
```

### **`GetUint64`**
```go
func GetUint64(data []byte, keys ...string) (uint64, error)
```
Like `GetInt` but returns `uint64`. Use for large IDs, timestamps, or counters that exceed `int64`.

### **`GetArrayLen`** and **`GetObjectLen`**
```go
func GetArrayLen(data []byte, keys ...string) (int, error)
func GetObjectLen(data []byte, keys ...string) (int, error)
```
Returns the number of elements in the addressed array or object without invoking a callback. The count includes duplicate object names. A missing path or wrong container
type returns zero and `KeyPathNotFoundError`. An invalid number in a container
returns the corresponding container error. Iterators also reject numeric
tokens joined by an invalid separator before reporting a successful value.

### **`EachKeyErr`**
```go
func EachKeyErr(data []byte, cb func(idx int, value []byte, vt ValueType, err error) error, paths ...[]string) error
```
Like `EachKey` but the callback returns an `error`. Return `io.EOF` for graceful stop, any other error to abort iteration immediately.

### **`DeleteFound`**
```go
func DeleteFound(data []byte, keys ...string) (result []byte, found bool)
```
Like `Delete` but also returns whether the key was found and removed.

### **`Escape`** and **`SetString`**
```go
func Escape(in string) []byte
func SetString(data []byte, val string, keys ...string) ([]byte, error)
```
`Escape` produces a JSON-quoted, RFC 8259-escaped string literal (the inverse of `Unescape`).
`SetString` is a convenience wrapper that calls `Set` with the value pre-escaped and quoted — so you never get invalid JSON from forgetting quotes:
```go
// Instead of: Set(data, []byte("hello"), "key")  // produces invalid JSON
data, _ = jsonparser.SetString(data, "hello", "key")  // produces {"key":"hello"}
```

### **`EachKeyWildcard`**, **`EachArrayWildcard`** and **`SetWildcard`**
```go
func EachKeyWildcard(data []byte, cb func(idx int, value []byte, vt ValueType, err error), path ...string) error
func EachArrayWildcard(data []byte, cb func(idx int, value []byte, vt ValueType, offset int, err error) error, keys ...string) (int, error)
func SetWildcard(data []byte, setValue []byte, keys ...string) ([]byte, error)
```
`EachKeyWildcard` visits complete matches in document order. A missing field
in one element does not hide later matches. `SetWildcard` skips absent inner
arrays and can create the final field on each matching element. A string
containing array text is still a string. A wildcard applied to a non-array
returns `MalformedArrayError`.

For example, this sets a flag on every user.
```go
// Set "active" on every user in the array
jsonparser.SetWildcard(data, []byte("true"), "users", "[*]", "active")
```


### **`Append`**
```go
func Append(data []byte, value []byte, keys ...string) ([]byte, error)
```
<!-- Documents: SYS-REQ-118 -->
Appends `value` to the end of the JSON array addressed by `keys`. When `keys` is
empty, `Append` addresses the top-level value. If a keyed path does not exist,
`Append` creates it as a single-element array using `Set`'s auto-vivification
behavior. Returns `MalformedArrayError` if the addressed value is not an array.

For an existing array, pass one encoded JSON value. The returned document
keeps earlier elements and leaves the input buffer unchanged. An unfinished
array on the indexed path, crossed delimiters in the target, or a final
comma in that array returns `MalformedArrayError` with no output.
The edit does not validate the entire document.

```go
// Append to an array without knowing its length
data, _ = jsonparser.Append(data, []byte(`"new_item"`), "items")
```

### **`ParsePath`** and **`CompilePath`**
```go
func ParsePath(jsonPath string) ([]string, error)
func CompilePath(jsonPath string) (CompiledPath, error)
```
Parse JSONPath-style strings into jsonparser's `[]string` path format:
```go
path, _ := jsonparser.ParsePath("$.person.name.fullName")
// path == []string{"person", "name", "fullName"}
```
`CompilePath` pre-compiles for reuse with `Get`, `Set`, `Delete`, etc:
```go
cp, _ := jsonparser.CompilePath("$.person.avatars[0].url")
url, _, _, err := cp.Get(data)
updated, err := cp.Set(data, []byte(`"https://example.com/new.png"`))
```

## Benchmarks

In a side-by-side run on an Apple M4 Max, extracting usernames, topic
IDs and slugs from the 28 KB fixture took 12.36 µs on this branch and
26.69 µs with v1.8.0. Results depend on the operation, CPU and machine
load. See the [release comparison](benchmark/README.md) for the full
workloads, regressions, allocation counts and reproduction commands.

For larger container scans and compact arrays of nonnegative integers,
Go uses NEON on ARM64 and selects AVX2 or SSE2 at runtime on AMD64.
Other architectures use the portable Go scanner. The [integer benchmarks](benchmark/README.md#integer-arrays)
cover iteration, summing, counting, indexed reads, streaming and edits.
Use `-tags purego` to disable the assembly paths. The public API and input
format are the same across targets.

The [streaming and edit benchmarks](benchmark/REUSE.md) compare the
original patches in [#319](https://github.com/buger/jsonparser/pull/319)
and [#323](https://github.com/buger/jsonparser/pull/323) with their
extensions in Go and Blood. In Go, updating 256 IDs with `SetWildcard`
now takes two allocations for the whole document on that fixture.
The [follow-up measurements](benchmark/REUSE.md#further-reuse-in-go-and-blood)
cover sibling arrays, escaped strings, streaming keys and optional Blood
syntax, including cases that got slower.

## Blood

The experimental [Blood](https://blood-lang.org/) package supports lookups, edits,
multi-key and wildcard queries, compiled paths, and incremental parsing.
Go users need no extra tools or dependencies.

To try it with Blood 0.0.27, create a project and install this revision:

```sh
blood new demo
cd demo
blood pkg add github:buger/jsonparser@956f1741a4cd9098f32a6428ffb70dce342cf007 --path blood --name jsonparser
```

Replace `main.blood` with the following code and run `blood run`. Pass
the path as a list, using `"[0]"` for the first array element.

```blood
namespace demo

pub fn main() needs { std.sys.Stdio }
    fails { jsonparser.LookupError, std.sys.IoError } {
    let data = r#"{"users":[{"name":"Ada","id":7}]}"#
    let updated = jsonparser.set_string(data, "Grace", ["users", "[0]", "name"])?
    let name = jsonparser.get_string(updated, ["users", "[0]", "name"])?
    let id = jsonparser.get_int(updated, ["users", "[0]", "id"])?
    std.sys.Stdio.write_out("$name has ID $id\n")?
    // Grace has ID 7
}
```

Edits return a new byte vector and preserve the input. Use `jsonparser.get`
for a borrowed token or `jsonparser.get_string` for decoded text.
[Strict reads](blood/README.md#strict-reads) are the default. They check
the syntax, UTF-8 and nesting of values read or skipped. Lookups can stop
before the end of the input. For [nested reads](blood/README.md#reading-fields-from-array-elements),
pass the iterator value’s `raw` slice to the same getters.

### Blood jsonparser vs the official Blood parser

Both Blood readers borrow raw bytes and validate the values they consume.
The [Pull adapter](blood/pull_tests.blood) uses the standard library directly.
Go can skip malformed subtrees, so its timings cover less validation.
All runners agreed on checksums. Times are **median nanoseconds per
operation** over 12 rotating rounds on an Apple M4 Max with Go 1.26.3
and Blood 0.0.27. These measurements predate integer batching in both iterators.
See the [updated array comparison](benchmark/README.md#comparing-with-blood-on-the-same-array)
for results with both new iterators. Lower is better.

| Workload | Go | Blood jsonparser | Blood std.json.Pull | Pull / jsonparser |
| --- | ---: | ---: | ---: | ---: |
| Four lookups, 189 B | 516.3 | 338.6 | 618.9 | 1.83× |
| ObjectEach / fields, 189 B | 214.1 | 157.0 | 212.8 | 1.36× |
| Nested fields and avatars, 2,329 B | 1,831.7 | 2,453.3 | 4,925.3 | 2.01× |
| Users and topics, 28,123 B | 12,363.5 | 18,232.9 | 38,166.0 | 2.09× |
| Root span, 28,123 B | 3,215.4 | 8,910.9 | 18,721.8 | 2.10× |

The last column divides Pull time by the Blood port time. Reading a
whole array as a slice and summing its numbers exercise different paths.
On the compact array of 5,600 integers, the [latest run](benchmark/README.md#comparing-with-blood-on-the-same-array)
measured **13.92 µs** for the sum in Blood jsonparser, 39.14 µs in Pull
and 40.23 µs in Go. Go returned the root span fastest. See the [original experiment](benchmark/blood/UPSTREAM.md#one-array-three-answers),
[validation differences](blood/README.md#validation-differences) and
[full comparison with v1.8.0](benchmark/README.md).
Reproduce the [raw samples](benchmark/blood/results/release-samples.txt) with
`GOMAXPROCS=1 python3 -B benchmark/blood/simd_compare.py --release` in a checkout
with the branch history and release tag.

## C11

The experimental [C reader](c/README.md) has a standalone source file
and header. Use `jp_get` for a path or a forward cursor for ordered
reads and integer batches. Both borrow the input. Call `jp_validate`
first when the whole document must be valid. This is a read-only API.
The Go package still builds without a C compiler or cgo.

For records with stable layouts, `jp_apply` checks the full input and
reuses learned field positions. On an Apple M4 Max the 92-field query
took 41.48 µs to learn and read with workspace allocated, then 2.39 µs
per matching document.
The ordinary cursor took 5.80 µs and C++ simdjson On-Demand took 7.59 µs.
Simdjson still led the cursor on both smaller queries. On mixed signed
integers, C batches took 12.64 µs versus 29.35 µs for Blood. The
[C comparison](benchmark/c/README.md) includes Go, yyjson, changing
layouts, portable builds and all timing samples.

## Formal Verification

<!-- Documents: SYS-REQ-001, SYS-REQ-016, SYS-REQ-017, SYS-REQ-018, SYS-REQ-019, SYS-REQ-020, SYS-REQ-021, SYS-REQ-022, SYS-REQ-023, SYS-REQ-024, SYS-REQ-025, SYS-REQ-026, SYS-REQ-027 -->

[ReqProof](https://reqproof.com) links requirements to implementations and
tests. The local review for v1.8.0 covered 7 stakeholder and 118 system
requirements. The two modified condition/decision coverage (MC/DC)
measurements answer different questions.

| Check | Result |
|---|---|
| Requirement MC/DC | Tests covered 466 of 466 witness rows across 118 system requirements |
| Go code MC/DC | 730 of 730 decisions and 935 of 935 conditions covered |

A covered row links a test to a Boolean case in the specification. Some
forbidden cases use a neighboring successful example. This count alone
cannot establish that a failure is unreachable for every JSON input.
The [evidence benchmark](proof/benchmarks/README.md) compares selected
tests against historical defects and isolated changes to the parser.

Scanner callers treat `tokenEnd` returning the input length as the end of
the token. That position is outside the input. A result of `-1` from
`stringEnd` or `blockEnd` marks an incomplete string or container. Callers
must stop extracting that value before using the result as an index.

Run `proof audit` for the current checkout. See the [verification workflow](docs/verification.md)
for the regression suite, hazard review and defect review process.

[Project verification report](https://portal.reqproof.com/projects/jsonparser-real/card) · [Root-cause analysis of earlier parser bugs](docs/proof-gap-root-cause.md)

## Questions and support

Please report bugs and suggestions in [GitHub Issues](https://github.com/buger/jsonparser/issues).

## Contributing

1. Fork it
2. Create your feature branch (git checkout -b my-new-feature)
3. Commit your changes (git commit -am 'Added some feature')
4. Push to the branch (git push origin my-new-feature)
5. Create new Pull Request

## Development

Use `go test ./...` for the package tests and `make test-full` for the full
suite with the race detector. Run `go generate .` after editing the shared
`EachKey` scanner in `internal/eachkey`. The [benchmark module](benchmark/README.md)
has its own dependencies and commands. Its [experiment index](benchmark/README.md#find-an-experiment)
links to the raw results, historical comparisons and migration notes.
The [Blood guide](blood/README.md) covers its API and compatibility tests.

Run `make check-portability` to test the portable Go scanner locally and
cross-compile the library for a selection of other targets.

For the Docker development environment, run `make build` and then `make bash`.

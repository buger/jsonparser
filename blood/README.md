# jsonparser for Blood

The Blood package reads and edits JSON, follows paths and processes
incremental input. It has no runtime dependencies outside the standard library.

- **Use the package** · [Read and edit](#read-and-edit-a-document) · [Paths and wildcards](docs/PATHS.md) · [Streaming](docs/STREAMING.md) · [Go API map](#go-api-map)
- **Check compatibility** · [Consumer tests](#compatibility-checks) · [Shared specifications](docs/PACKAGING.md) · [Differential fuzzing](differential/README.md)
- **Test the parser** · [Properties and allocation budgets](docs/PROPERTIES.md) · [Model checking](verification/README.md)
- **Compare implementations** · [Official Blood parser](#blood-jsonparser-vs-the-official-blood-parser) · [Benchmark guide](../benchmark/blood/README.md) · [Release comparison](../benchmark/README.md)

## Read and edit a document

Install the package using the [root README](../README.md#blood). The following
example belongs inside a function that propagates `jsonparser.LookupError`.

```blood
let original = r#"{"user":{"id":7},"tags":["a"]}"#
let named = jsonparser.set_string(original, "Ada", ["user", "name"])?
let tagged = jsonparser.append(named, r#""b""#, ["tags"])?
let updated = jsonparser.set(tagged, "8", ["user", "id"])?
let (result, removed) = jsonparser.delete_found(updated, ["tags", "[0]"])
assert removed
assert jsonparser.get_int(original, ["user", "id"])? == 7
assert jsonparser.get_int(result, ["user", "id"])? == 8
assert jsonparser.get_string(result, ["tags", "[0]"])? == "b"
```

Reads borrow the input. Edits return a new `Vec<u8>` and leave the source
untouched. Pass an encoded JSON value to `set`, `append` and `set_wildcard`.
Use `set_string` for unquoted text. A missing path can create intermediate
containers. An index beyond the end appends one element without padding.
An empty path selects the root for reads and array append. It fails for
`set` and deletes the whole document for `delete`.

### Strict reads

`get`, the typed getters, compiled paths and iterators check the syntax,
UTF-8 and nesting depth of the values they consume, including skipped
siblings. Replace the experimental `strict_get`, `strict_get_int`,
`strict_elements` and `strict_fields` names with their unprefixed forms.
There is no switch to bypass validation on arbitrary input.

A lookup stops at the first complete path. To check a whole document,
read the root and check the suffix for non-whitespace bytes.

```blood
let root = jsonparser.get(data, [])?
for b in data[root.end..] {
    if !std.json.is_ws(b) { fail jsonparser.LookupError.Malformed }
}
```

### Reading fields from array elements

Call `next()` to borrow the next element and pass its `raw` bytes to
the same getters you use on a document.

```blood
let data = r#"{"users":[{"id":7,"name":"Ada"}]}"#
let users = jsonparser.elements(data, ["users"])?
loop {
    let .Some(user) = users.next()? else { break }
    let id = jsonparser.get_int(user.raw, ["id"])?
    let name = jsonparser.get_string(user.raw, ["name"])?
    assert id == 7 && name == "Ada"
}
```

`user.end` is relative to the original input. A call to
`jsonparser.get(user.raw, ["name"])` returns an offset relative to
`user.raw`. Each lookup checks the bytes it consumes.

## Go API map

| Go | Blood |
| --- | --- |
| Get, ValueType.String | `get` returns a `Value` with `raw`, `kind`, `end`, `bytes()` and `type_name()` |
| GetString, GetUnsafeString | `get_string` decodes UTF-8 text. `get_unsafe_string` borrows unquoted bytes with escapes intact. |
| GetBoolean, GetInt, GetUint64 | `get_boolean`, `get_int`, `get_uint64` |
| GetFloat, GetFloatWithRangeError | `get_float`, `get_float_with_range_error` |
| ParseString, ParseBoolean, ParseInt, ParseFloat, ParseFloatWithRangeError | `parse_string`, `parse_boolean`, `parse_int`, `parse_float`, `parse_float_with_range_error` on raw token bodies |
| GetArrayLen, GetObjectLen | `get_array_len`, `get_object_len` |
| ArrayEach, EachArray, ArrayEachErr, EachArrayErr | `elements` and `next()?`. Use `value.array_offset()` for the Go callback offset and `it.offset()` for the closing bracket. |
| ObjectEach, EachObject | `fields` with `next_decoded()?` for decoded keys or `next()?` for borrowed raw keys |
| EachKey, EachKeyErr | [`each_key` and `offset()`](docs/PATHS.md) |
| ParsePath, CompilePath, CompiledPath methods | [`parse_path`, `compile_path` and compiled operations](docs/PATHS.md) |
| EachKeyWildcard, ArrayEachWildcard, EachArrayWildcard, SetWildcard | [`each_key_wildcard`, `array_each_wildcard`, `set_wildcard`](docs/PATHS.md) |
| Set, SetString, Append, Delete, DeleteFound | [`set`, `set_string`, `append`, `delete`, `delete_found`](mutation.blood) |
| Escape, Unescape | `escape` adds quotes. `unescape` takes a string body. `unescape_into` reuses a separate destination vector. |
| StringToBytes, WriteToBuffer | `string_to_bytes`, `write_to_buffer` |
| Config, DefaultConfig, Lenient | [`Config`, `DEFAULT_CONFIG`, `LENIENT`](docs/STREAMING.md) |
| NewReaderParser, ReaderParser.Get, GetString, ArrayEach | [`ReaderParser.new`, `get`, `get_string` and `ReaderParser.array`](docs/STREAMING.md) |

Blood uses fallible iterators for callback APIs. Count each yielded value
before processing it, break for a graceful stop, or propagate your own error.
Callers supply chunks and handle I/O errors for streams. A compiled path
lends a read-only view of its parts. Go's exported fuzz harnesses are
test infrastructure. Blood uses [generated tests](docs/PROPERTIES.md) instead.

Errors use `LookupError` and `PathError`. Typed reads distinguish `NullValue`
from `WrongType`. Float overflow maps to `Malformed` by default. The range
variants fail with `FloatOverflow(negative)`, and `e.infinity()` recovers
the signed infinity. Input slices can contain arbitrary bytes.
Strict string reads require UTF-8, even for a borrowed raw token. The Go and Blood error types, exact malformed
input recovery and allocation behavior can differ.

## Scanner layout

All public reads use the optimized scanner in `jsonparser`. If you tried
the earlier experiment, replace `jsonparser.fast.get` with `jsonparser.get`
and drop the same prefix from the other calls. The getters and iterators
report `jsonparser.LookupError`. Callers can remove `std.json.Bad` from
their failure sets if they only used it for these reads.

| Source | Responsibility |
| --- | --- |
| [parser.blood](parser.blood) | Decoded strings, booleans and floating-point values |
| [common.blood](common.blood) | Borrowed values, typed errors and index syntax shared with Pull |
| [custom/scanner.blood](custom/scanner.blood) | Object member offsets for reads and edits |
| [custom/strict.blood](custom/strict.blood) | Strict lookup, UTF-8, grammar and depth checks |
| [custom/duplicates.blood](custom/duplicates.blood) | Retry incomplete multi-component paths with duplicate keys |
| [custom/integer_runs.blood](custom/integer_runs.blood) | Validated signed integer batches for iteration, counts and indexed reads |
| [custom/iterators.blood](custom/iterators.blood) | Borrowed array and object traversal |
| [custom/tokens.blood](custom/tokens.blood) | Scalar tokens and structural spans for edits and wildcard arrays |
| [custom/numbers.blood](custom/numbers.blood) | Number grammar and checked signed conversion |
| [custom/strings.blood](custom/strings.blood) | String termination, escapes and key comparison |
| [custom/config.blood](custom/config.blood) | Compile-time choice among four scanner implementations |

## Implementations

[The original Blood port](pull_tests.blood) uses `std.json.Pull` and runs only in tests and comparison benchmarks. The
[custom parser](custom/scanner.blood) implements traversal, string scanning,
structural skipping, number grammar and signed integer conversion directly
in Blood. It shares the [borrowed token representation](common.blood) with
the original port. It uses `std.json.Kind` for types and `std.json.key_eq`
for escaped keys and the four-key benchmark. It also uses Blood’s inline
whitespace, simple escape and byte comparison helpers.

```blood
let data = r#"{"users":[{"name":"Ada","id":7}]}"#
let id = jsonparser.get_int(data, ["users", "[0]", "id"])?
let name = jsonparser.get(data, ["users", "[0]", "name"])?
assert std.bytes.cmp(name.bytes(), "Ada") is .Equal
```

The scanner borrows raw values and returns exclusive end offsets.
It packs up to 128 array or object choices into two 64-bit words.
Opening an object consumes a key and colon before its first value.
After a value, the scanner consumes a delimiter and any consecutive
closing brackets without recursive calls.

Short strings use eight-byte SWAR masks. After 24 ordinary ASCII bytes,
the scanner switches to 16 SIMD lanes. For escapes or non-ASCII bytes
it checks the remaining string and uses Blood’s range-based UTF-8
validator. Number scanning switches to vector comparisons after five
digits. Integer conversion handles both signed limits in one pass.
The compiler can inline literal paths. Blood’s `std.json.key_eq` already
uses packed short-key comparisons. A fallback preserves Go’s replacement
character for unpaired surrogates in keys.

Edits use their own traversal and do not validate the whole input or
replacement. The older [scanner variants](custom/variants) remain useful
for string tails, edits and traversal of wildcard arrays.

## Blood jsonparser vs the official Blood parser

See the [current comparisons](../benchmark/README.md#fixed-driver-comparison-across-languages)
for the optimized implementations. The following table predates the SIMD changes.

Both Blood readers borrow raw bytes and validate the values they consume.
The [Pull adapter](pull_tests.blood) uses the standard library directly.
Go can skip malformed subtrees, so its timings cover less validation.
All runners agreed on checksums. Times are **median nanoseconds per
operation** over 12 rotating rounds on an Apple M4 Max with Go 1.26.3
and Blood 0.0.27. Lower is better.

| Workload | Go | Blood jsonparser | Blood std.json.Pull | Pull / jsonparser |
| --- | ---: | ---: | ---: | ---: |
| Four separate lookups, 189 B | 325.2 | 245.4 | 388.1 | 1.58× |
| Four fields in one pass, 189 B | 159.2 | 114.7 | 153.8 | 1.34× |
| Nested fields and avatars, 2,329 B | 2,225.5 | 1,964.6 | 3,620.5 | 1.84× |
| Usernames and topics, 28,123 B | 14,439.7 | 13,021.5 | 20,414.8 | 1.57× |
| Root span, 28,123 B | 8,598.7 | 9,015.2 | 13,552.6 | 1.50× |

The last column divides Pull time by the default Blood port time.
For the 28 KB root, the port took 5% longer than Go and 33% less time
than Pull. These lookups differ from the [upstream GSoC traversal](../benchmark/blood/UPSTREAM.md).
See [validation differences](#validation-differences) and
[additional inputs and compiler profiles](../benchmark/blood/README.md#extended-benchmarks).
Reproduce the [raw samples](../benchmark/blood/results/readme-samples.txt) with
`python3 -B benchmark/blood/compare.py --extended` from the repository root.

### What happens when the caller needs the integers?

For the compact array `[0,1,…,5599]` the port originally lost to
`std.json.Pull` on the integer sum. After reusing validated commas,
the same public loop took **13.92 µs** on the M4 Max. The previous port
took 56.33 µs, Pull took 39.14 µs and Go took 40.23 µs in the same run.

```blood
let it = jsonparser.elements(data, [])?
let sum = 0i64
loop {
    let .Some(v) = it.next()? else { break }
    sum += jsonparser.parse_int(v.raw)?
}
```

This example assumes the sum fits in an `i64`. Each conversion still
checks its input. See the [current comparison](../benchmark/README.md#comparing-with-blood-on-the-same-array)
for counts, indexed reads and controls, or the [original experiment](../benchmark/blood/UPSTREAM.md#one-array-three-answers)
for the checksums and why a root-span benchmark answers a different question.

### Validation differences

For `{"bad":[1,],"ok":7}`, both the Blood port and Pull reject a lookup
of `bad`, a lookup of `ok`, and a root read. Go can skip the bad array
and return `7`. Move `ok` first and all three readers return `7`.

| Input or operation | Blood jsonparser and the Pull adapter |
| --- | --- |
| Read or skip `[1 2]`, `[01]`, `[{]` or `{"x":}` | Reject |
| Read a quoted byte `0xFF`, an invalid escape or an unescaped newline | Reject |
| Read `"\ud800"` as a raw token | Accept |
| Read 128 / 129 nested arrays at the root | Accept 128, reject 129 |
| Read the root of `{} trailing` | Return `{}` |

The nesting limit includes enclosing containers. Indexed reads can stop
before the enclosing array or object closes. Duplicate keys are a deliberate
difference. For `{"a":{},"a":{"b":7}}` and path `["a","b"]`, jsonparser
finds the first complete path and returns `7`. Our Pull adapter stops at
the first `a`. The readers also expose different error types.

Run [validation tests](validation_tests.blood) and
[strict reader tests](strict_tests.blood) from this directory.

```sh
blood test --release -k validation
blood test --release --guard -k strict
blood test --engine vm -k "strict differential" --fuzz 10000
blood test --release -k "strict differential" --seeds 0:10000
```

The differential property compares acceptance, raw spans, kinds, offsets
and integer values on mutations of one nested document. Agreement on
these examples does not imply equivalence on every input.

## Compatibility checks

Run these from the repository root with Go, Python 3 and Blood on PATH.

```sh
(cd blood && blood check && blood test --release)
python3 -B blood/compat/contracts.py
python3 -B blood/compat/read_parity.py
python3 -B blood/compat/mutation_parity.py
python3 -B blood/compat/paths_parity.py
python3 -B blood/verification/check.py
go test ./...
```

The read and edit scripts use a temporary Go test overlay to access the
original test tables. The port matches 149 of 151 Go read cases. Two
assertions check that Blood rejects the extra colon in `{"a":"b":"c"}`
where Go returns a value for either key. All 119 mutation cases match,
including exact bytes, success flags, and applicable kinds and offsets.
The path script compares 27 downstream scenarios. The 17 shared consumer
examples are separately tied to requirement IDs. These tests do not
establish identical error identities or exhaustive behavior on malformed input.

## Development history

The original port used [Go master at `cd57c9a`](https://github.com/buger/jsonparser/tree/cd57c9a).
The [migration story](../benchmark/notes/JOURNEY.md) and [Codex field notes](../benchmark/notes/CODEX-NOTES.md)
cover the first implementation and the [scanner experiments](../benchmark/blood/SIMD.md).

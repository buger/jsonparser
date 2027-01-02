# jsonparser for Blood

The original port used the Go library at `cd57c9a`, verified against the
[upstream master branch](https://github.com/buger/jsonparser/tree/cd57c9a).
The later [simdjson experiment](SIMD.md) changes both implementations
and measures each against its own earlier revision. See the
[release comparison](../benchmark/README.md) for measurements on this
branch against jsonparser v1.8.0 and the earlier Blood implementation.

## Start here

- [Differential fuzzing](differential/README.md) covers 15 operations and includes replayable differences.
- [Upstream JSON benchmarks](UPSTREAM.md) compares the website workloads with a local GSoC run.
- [Migration story and blog draft](JOURNEY.md) follows the experiments in order.
- [Streaming and edit benchmarks](../benchmark/REUSE.md) cover key comparisons, split input and wildcard writes.
- [Property tests and allocation budgets](PROPERTIES.md) exercise the real parser.
- [Model checking](verification/README.md) explains the finite proof, a counterexample and an incomplete search.
- [Extended benchmarks](#extended-benchmarks) cover the earlier scanner, document shapes and PGO.
- [Package and shared specifications](PACKAGING.md) explains the Go and Blood consumer checks.
- [Codex field notes](CODEX-NOTES.md) records syntax, diagnostics and the retry ledger.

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
| EachKey, EachKeyErr | [`each_key` and `offset()`](PATHS.md) |
| ParsePath, CompilePath, CompiledPath methods | [`parse_path`, `compile_path` and compiled operations](PATHS.md) |
| EachKeyWildcard, ArrayEachWildcard, EachArrayWildcard, SetWildcard | [`each_key_wildcard`, `array_each_wildcard`, `set_wildcard`](PATHS.md) |
| Set, SetString, Append, Delete, DeleteFound | [`set`, `set_string`, `append`, `delete`, `delete_found`](mutation.blood) |
| Escape, Unescape | `escape` adds quotes. `unescape` takes a string body. `unescape_into` reuses a separate destination vector. |
| StringToBytes, WriteToBuffer | `string_to_bytes`, `write_to_buffer` |
| Config, DefaultConfig, Lenient | [`Config`, `DEFAULT_CONFIG`, `LENIENT`](STREAMING.md) |
| NewReaderParser, ReaderParser.Get, GetString, ArrayEach | [`ReaderParser.new`, `get`, `get_string` and `ReaderParser.array`](STREAMING.md) |

Blood uses fallible iterators for callback APIs. Count each yielded value
before processing it, break for a graceful stop, or propagate your own error.
Callers supply chunks and handle I/O errors for streams. A compiled path
lends a read-only view of its parts. Go's exported fuzz harnesses are
test infrastructure. Blood uses [generated tests](PROPERTIES.md) instead.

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
than Pull. These lookups differ from the [upstream GSoC traversal](UPSTREAM.md).
See [validation differences](#validation-differences) and
[additional inputs and compiler profiles](#extended-benchmarks).
Reproduce the [raw samples](readme-samples.txt) with
`python3 -B blood/compare.py --extended` from the repository root.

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
for counts, indexed reads and controls, or the [original experiment](UPSTREAM.md#one-array-three-answers)
for the checksums and why a root-span benchmark answers a different question.

### Extended benchmarks

These measurements and the five-row table above describe the
[pre-SIMD PR snapshot](https://github.com/buger/jsonparser/tree/2b7de063b276c6ff9abfcf00344b1ae28369f197).
The [current run](release-samples.txt) uses the same driver on both
revisions and reports all samples, including slower workloads.

The following medians are from the same run, in ns/op. Rows after
the first five measure a complete root value. `swar` in the samples
identifies the default hybrid scanner. `pgo` uses profile-guided
optimization trained on [separate synthetic inputs](native.py).
Reproduction requires a compatible `llvm-profdata`. The compiler
reported no stale functions and 195 unprofiled live functions. For the
five original workloads without PGO, run `python3 -B blood/compare.py --readme`.

| Input | Bytes | Go | Blood jsonparser | Blood std.json.Pull | Blood jsonparser with PGO |
| --- | ---: | ---: | ---: | ---: | ---: |
| Four separate lookups | 189 | 325.2 | 245.4 | 388.1 | 210.6 |
| Four fields in one pass | 189 | 159.2 | 114.7 | 153.8 | 90.8 |
| Nested fields and avatars | 2,329 | 2,225.5 | 1,964.6 | 3,620.5 | 1,869.6 |
| Usernames and topics | 28,123 | 14,439.7 | 13,021.5 | 20,414.8 | 11,466.0 |
| Root span | 28,123 | 8,598.7 | 9,015.2 | 13,552.6 | 8,495.4 |
| Pretty-printed root | 41,020 | 12,516.6 | 13,565.0 | 22,502.4 | 12,252.9 |
| Multilingual strings | 30,701 | 2,759.4 | 3,481.8 | 4,454.6 | 3,469.0 |
| Short integers | 26,891 | 9,146.3 | 23,718.4 | 25,478.7 | 17,237.8 |
| Decimals with exponents | 24,001 | 7,395.0 | 5,799.7 | 5,787.8 | 7,489.6 |
| Long ASCII strings | 26,731 | 2,526.1 | 1,366.2 | 2,019.3 | 1,344.7 |
| Escaped strings | 31,451 | 21,903.2 | 26,601.5 | 36,246.8 | 25,463.1 |
| 120 nested arrays | 241 | 442.0 | 247.9 | 433.9 | 246.1 |

The default had a lower median than Pull on 11 of 12 workloads.
The two medians were within 0.3% on decimals.
PGO brought the 28 KB root down to 8.50 µs, close to Go's 8.60 µs, and
slowed decimal parsing by 29%. We keep the ordinary release build as the
default. For integer arrays, Go can skip runs that both Blood readers
check digit by digit or in SIMD batches.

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

## Reproduce

Install [Blood 0.0.27](https://github.com/anomalyco/blood/releases/tag/v0.0.27)
on PATH alongside Go and Python 3. Run `python3 blood/compare.py` from the
repository root. For just the Blood tests, run `blood test --release` here.

[compare.py](compare.py) copies the source into temporary build directories,
chooses the implementation and string scanner at build time, and runs
the tests for each build. The [Go](baseline.go.in) and [Blood](main.blood.in)
runners use the same literals from [benchmark.go](../benchmark/benchmark.go).
Each process reads its fixture and runs once before timing. The inner loop
alternates between two identical in-memory copies. An initial shorter round
is discarded. Runners rotate positions over 12 measured rounds.

- **Small** reads uuid, tz, ua and st separately.
- **Each** and **Object** read the same four values in source order.
  Go uses EachKey with prebuilt paths and ObjectEach with early exit,
  respectively. Both rows repeat the same fixed four-key Blood loop.
  ObjectEach is the closer comparison because Go EachKey also supports
  arbitrary nested paths.
- **Medium** reads full name, GitHub followers, company and every avatar URL.
- **Large** reads 32 usernames and 30 topic IDs and slugs.
- **Document** reads the entire large root token. Its checksum covers
  length and end offset only. The Blood readers validate the root. Go finds its span.

Timed work includes checksumming each extracted string byte and integer.
Python independently verifies single and accumulated results using
`json.loads` and the fixture schema. The extracted strings in the lookup fixtures contain no escapes. Unit tests cover escaped quotes and keys, lane and tail positions,
integer limits, malformed tokens, iterator spans and deep nesting.

## Historical experiments

The following experiments through the writes table predate strict reads
as the default. For the older scanner and drivers, see
[the previous revision](https://github.com/buger/jsonparser/tree/ef3269a/blood).

## Original scanner comparison before the escape-path split

Apple M4 Max, macOS 26.5 arm64, Go 1.26.3 default build, Blood 0.0.27
with `--release --opt 3 --lto full`. Values are median nanoseconds per
iteration. Lower is better. [Raw samples](samples.txt) include counts and
ratios to Go.

| Workload | Go | Pull | Scalar | SWAR | SIMD | Hybrid |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Small | 356.9 | 449.9 | 345.4 | 277.5 | 331.3 | 286.4 |
| Each | 260.5 | 172.7 | 157.8 | 134.3 | 137.8 | 138.8 |
| Object | 215.3 | 199.6 | 182.8 | 159.8 | 155.4 | 146.2 |
| Medium | 2778.2 | 4415.4 | 3512.7 | 2556.0 | 3217.1 | 2793.0 |
| Large | 17486.1 | 24109.6 | 22682.2 | 15402.9 | 17633.3 | 17534.6 |
| Document | 9847.2 | 16800.6 | 15528.4 | 10494.1 | 12712.0 | 12137.7 |

SWAR had the lowest median on all three separate-lookup fixtures, taking
22%, 8% and 12% less time than Go respectively. Go had the lowest median
for the root scan. SIMD improved on the custom scalar scanner in every
row. It trailed SWAR on all four original workloads. Inspection of the
ARM64 binary with `otool -tvV` confirmed 16-byte comparisons and mask
narrowing (`cmeq.16b`, `cmhi.16b`, `shrn.8b`).

Treat small differences cautiously. Timings varied even for identical
Blood work in the Each and Object rows. These are hot-input measurements
on one machine with differing parser semantics. They cannot establish
a general language advantage or reproduce the [Blood website's](https://blood-lang.org/)
jq and simdjson comparisons. The [earlier two-runner samples](pull-original.txt)
are preserved separately.

## Native compiler experiment

Run `python3 -B blood/native.py` from the repository root with a matching
`llvm-profdata` on PATH or available through `xcrun`. This uses the same
fixtures, checksums, builds and timing rules as the original comparison.
With four executables, each occupies every position three times.

The custom scanner now separates escape handling from the common unescaped
path. The control build (unhinted) uses that same split with a plain
`@inline` hint on `quoted`. SWAR forces that short check inline with
`@inline(always)` and places the escape loop in an `@cold` helper. PGO
adds profile-guided optimization to SWAR. The runner instruments Blood with
`--pgo generate`, trains on synthetic inputs with the same query shapes,
merges the counters and rebuilds with `--pgo use`. Training excludes the
benchmark documents. All builds use the same CPU defaults.

Blood reported zero stale functions and 191 unprofiled live functions
across 11 of 32 units. The merged profile contained nonzero escape-path
counters. An exploratory `BLOOD_CPU=native` build produced an ignored
ARM feature warning, so this comparison omits that setting.

Median ns per iteration across 12 rounds on the same Apple M4 Max.
[Native samples and executable sizes](native-samples.txt).

| Workload | Go | Unhinted | SWAR | SWAR + PGO | PGO time change vs SWAR |
| --- | ---: | ---: | ---: | ---: | ---: |
| Small | 364.4 | 259.6 | 260.7 | 253.9 | -2.6% |
| Each | 264.2 | 130.6 | 130.7 | 108.7 | -16.8% |
| Object | 183.4 | 133.8 | 130.1 | 114.8 | -11.8% |
| Medium | 2599.7 | 2429.7 | 2277.9 | 2337.3 | +2.6% |
| Large | 17249.1 | 15447.0 | 15344.8 | 14350.3 | -6.5% |
| Document | 9747.7 | 10487.0 | 10504.9 | 10733.6 | +2.2% |

PGO improved the fixed four-key Blood loop in all 12 rounds of each
comparison. It won 8 of 12 large extraction rounds, but only 5 of 12 for
medium and root scans. The first row includes large timing outliers.
Keep PGO optional and train on representative data before deployment.
The placement hints alone had little effect outside the medium fixture.
These comparisons isolate the annotations and PGO on the split code.
Timing differences from the original session also reflect system load.

## After the refactor

These runs use the shared member parser, the corrected separator handling,
the compile-time scanner enum and the new module layout. All 16 tests passed
in each staged source configuration. The PGO binary uses the tested SWAR
sources and is checked against the fixture oracle. Median times are in ns
per iteration. The runs below are independent. Compare within each table.

[Scanner samples](refactor-samples.txt) from `python3 -B blood/compare.py`

| Workload | Go | Pull | Scalar | SWAR | SIMD | Hybrid |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Small | 422.2 | 549.7 | 339.8 | 311.8 | 339.1 | 320.7 |
| Each | 247.5 | 164.7 | 141.8 | 119.9 | 123.6 | 119.8 |
| Object | 176.5 | 159.4 | 139.7 | 122.5 | 124.1 | 116.8 |
| Medium | 2295.4 | 3796.3 | 2692.7 | 2115.9 | 2580.8 | 2217.5 |
| Large | 15964.9 | 21238.0 | 19499.7 | 13132.9 | 16585.6 | 15404.4 |
| Document | 9744.7 | 14484.4 | 14111.7 | 10188.3 | 12404.3 | 12157.4 |

[Compiler samples](refactor-pgo-samples.txt) from `python3 -B blood/native.py`

| Workload | Go | Unhinted | SWAR | SWAR + PGO |
| --- | ---: | ---: | ---: | ---: |
| Small | 333.4 | 259.1 | 245.9 | 227.1 |
| Each | 259.8 | 132.4 | 123.1 | 102.8 |
| Object | 167.5 | 133.8 | 125.8 | 105.5 |
| Medium | 2435.6 | 2361.0 | 2145.5 | 2177.3 |
| Large | 15083.7 | 14075.7 | 13390.5 | 12716.8 |
| Document | 8712.8 | 9229.6 | 8942.8 | 8970.3 |

The SWAR median was lower than Go for the three separate-lookup fixtures
in both runs. Go retained a small lead on the root scan. Small-fixture
times were particularly variable. They do not establish a stable percentage
gain, or isolate how much time any refactoring saved. The PGO build again
reported 191 unprofiled functions and zero stale functions.

### Measuring short and long strings

From `blood/`, run `blood bench --samples 20 --min-ms 20 --warmup-ms 100`.
The [benchmark](custom/micro_tests.blood) uses the preceding result to choose
the next offset, cycling through eight starting positions. The remaining
payload allows full-width loads. [Measured medians](micro-samples.txt)
for 4–11 plain bytes before a quote were 4.45 ns for SWAR and 6.44 ns
for SIMD. For 100–107 bytes they were 10.10 ns and 8.95 ns respectively.
These measure a dependent chain of string scans rather than JSON parsing.

## Whole-document optimization

Run `python3 -B blood/document.py` for [the latest comparison](document-samples.txt).
The test asks for a root span and checks its length and end offset. The
scanner may skip scalar runs within containers without validating their
grammar. It does **not** decode numeric values or build a DOM. The last
two rows check field extraction and consume the selected values.

- **Merged** uses the earlier single stop mask, then reads the byte at
  the resulting offset. It is a control compiled from the current tree.
- **Split** keeps the quote and special-byte masks separate in container
  strings. Comparing the first set bit in each mask tells us which appeared
  first. The closing quote can be consumed without the dependent byte load.
- **Default** adds a short scalar check for clustered escapes and uses SIMD
  on array entry to reach the next structural byte. The SIMD scan begins
  outside a string and stops at any quote or bracket of either kind. The
  normal scanner handles the tail and still checks selected delimiters.

Twelve samples per executable, rotating order, median ns per iteration on
the same M4 Max. That run used the original Go library. Both Blood
controls use the same package layout and duplicate-key handling as the
default. Earlier tables are historical runs with different code.

| Workload | Go | Merged | Split | Default |
| --- | ---: | ---: | ---: | ---: |
| Document | 8466.8 | 8764.2 | 7551.6 | 7765.0 |
| Pretty | 12491.1 | 13956.3 | 11946.9 | 12074.3 |
| Short | 8398.5 | 5833.1 | 5689.3 | 5664.5 |
| Long | 2625.4 | 2130.9 | 2120.8 | 2141.1 |
| Escapes | 20659.5 | 25977.4 | 26256.4 | 12286.9 |
| Numbers | 8536.1 | 11142.4 | 12218.3 | 868.3 |
| Medium | 2241.4 | 2067.4 | 1910.2 | 1893.0 |
| Large | 14573.9 | 12473.1 | 11281.2 | 11618.3 |

The main document is the original 28,123-byte fixture. Pretty is a
reformatted copy. The next four are synthetic arrays of short strings,
long strings, escaped strings and integers. Those shapes isolate different
work. The numeric result is a best case for skipping a long scalar run.
The default traded a little performance against Split on the original
document and large extraction to improve the two synthetic stress cases.
Do not infer a general language speedup from these measurements.

[The duplicate-path fallback](custom/duplicates.blood) retries failed
multi-component lookups using a stack that can allocate on misses.
The original Pull implementation still selects the first matching key
at each step. The [shared tests](contracts.py) target the custom parser.
They do not claim complete Go compatibility.

## Writes and general multi-key lookup

Run `python3 -B blood/writes.py` from the repository root. The [raw samples](write-samples.txt)
show all 12 rotating rounds after warm-up, in nanoseconds per operation.
The same Apple M4 Max ran Go 1.26.3 and Blood 0.0.27 with full LTO.

| Operation | Input | Go median | Blood median |
| --- | ---: | ---: | ---: |
| Replace user.id | 60 B | 71.8 | 54.7 |
| Append to items | 60 B | 133.9 | 102.8 |
| Delete user.id | 60 B | 92.7 | 78.2 |
| Four fields with EachKey / each_key | 189 B | 236.0 | 207.0 |

The edit runs include hashing every output byte. Both runners receive the
same input with no preparatory copy. Python computes the expected checksum
from a separately edited object. The multi-key run uses the general public
iterator, unlike the specialized loop in the historical read benchmarks.
The fixtures are small and hot in cache. Larger edits may be dominated by
copying the unchanged regions.

## Compatibility checks

Run these from the repository root with Go, Python 3 and Blood on PATH.

```sh
(cd blood && blood check && blood test --release)
python3 -B blood/contracts.py
python3 -B blood/read_parity.py
python3 -B blood/mutation_parity.py
python3 -B blood/paths_parity.py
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

# jsonparser for Blood

The Go baseline is the local library at `cd57c9a`, verified against the
[upstream master branch](https://github.com/buger/jsonparser/tree/cd57c9a).
No changes to the Go library are required.

## Start here

- [Differential fuzzing](differential/README.md) covers 15 operations and includes replayable differences.
- [Upstream JSON benchmarks](UPSTREAM.md) compares the website workloads with a local GSoC run.
- [Migration story and blog draft](JOURNEY.md) follows the experiments in order.
- [Property tests and allocation budgets](PROPERTIES.md) exercise the real parser.
- [Model checking](verification/README.md) explains the finite proof, a counterexample and an incomplete search.
- [Whole-document experiment](#whole-document-optimization) gives the latest results and matched controls.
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

Use `strict_get`, `strict_get_int`, `strict_elements` and `strict_fields`
when skipped siblings and returned values must pass the same checks as
Blood's Pull reader. The original APIs keep their Go-compatible behavior.

```blood
let data = r#"{"ignored":[1,2],"user":{"id":7}}"#
let id = jsonparser.strict_get_int(data, ["user", "id"])?
assert id == 7
let user = jsonparser.strict_get(data, ["user"])?
assert std.bytes.eq(user.raw, r#"{"id":7}"#)
```

Strict lookup takes the first matching key at each level, even if a later
duplicate would complete the path. Iterators validate each item as you
request it. To check a complete input, call `strict_get(data, [])` and
check that all bytes after `value.end` are JSON whitespace. A lookup can
finish before a malformed suffix, and a root read can leave a second
document unread.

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
the signed infinity. Raw bytes can contain arbitrary data. Conversion to
a Blood `str` requires UTF-8. The Go and Blood error types, exact malformed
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
| [custom/scanner.blood](custom/scanner.blood) | Direct lookup and the shared object member parser |
| [custom/strict.blood](custom/strict.blood) | Strict lookup, UTF-8, grammar and depth checks |
| [custom/strict_iterators.blood](custom/strict_iterators.blood) | Incremental strict array and object traversal |
| [custom/duplicates.blood](custom/duplicates.blood) | Retry incomplete multi-component paths with duplicate keys |
| [custom/iterators.blood](custom/iterators.blood) | Borrowed array and object traversal |
| [custom/tokens.blood](custom/tokens.blood) | Token spans and selected versus skipped container handling |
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

The custom parser borrows raw values, returns exclusive end offsets and
exposes `elements` and `fields` iterators. It follows the first complete
path in ordinary valid documents, skips unrelated siblings and stops at the requested value. It shares
these optimization strategies with [Go](../parser.go).

| Go read path | Blood equivalent |
| --- | --- |
| `stringEndControl`, `unescapedQuote` | Fast scan to the first quote, backslash or control byte. Only escapes enter the slower decoder path. |
| `scanBlockFrom` | Count the outer delimiter for skipped containers. Check mixed delimiters for selected ones, packing 64 levels into a word before spilling. |
| `scanKeyScope`, `skipJSONSpace` | Traverse paths by offset. Compare plain key bytes directly. Skip unrelated containers without constructing a tree. |
| `parseInt` in [bytes.go](../bytes.go) | Accumulate up to 18 digits before checking overflow. Support both signed limits. |
| `walkArray`, `ObjectEach`, flat `EachKey` | Iterate borrowed spans once. The four-key benchmark tracks outstanding keys with a mask and exits early. |

The original four [custom variants](custom/variants) differed only in how they found the
first special byte in a string. The current SWAR build also has the container
optimizations described below. Scalar checks one byte at a time. SWAR
checks eight bytes in a little-endian integer with Go's subtraction masks.
SIMD compares 16 bytes at once, then counts trailing zeros in a lane mask.
Hybrid checks one SWAR word before switching to SIMD. All use a scalar tail
and bounded loads. The default `jsonparser` implementation uses SWAR for strings and a SIMD scan on array entry.

Lookup skips unrelated subtrees and can stop before the end of the document.
It does not validate all nested grammar or UTF-8. For compatibility with Go,
a read can even find `b` in the malformed input `{"a":"b":"c"}`. Edits use a
separate traversal that checks the prefix before writing.

## Blood jsonparser vs the official Blood parser

We compared the Blood port with [an adapter](pull_tests.blood) that uses
Blood’s standard `std.json.Pull` reader for the same queries. All four
implementations returned matching checksums. Times are **median nanoseconds
per operation** over 12 rotating rounds on an Apple M4 Max with Go 1.26.3
and Blood 0.0.27. Lower is better.

| Workload | Go | Blood default | Blood strict | Blood std.json.Pull | Pull / strict |
| --- | ---: | ---: | ---: | ---: | ---: |
| Four separate lookups, 189 B | 319.8 | 250.2 | 250.3 | 382.5 | 1.53× |
| Four fields in one pass, 189 B | 162.1 | 118.1 | 131.5 | 156.0 | 1.19× |
| Nested fields and avatars, 2,329 B | 2,236.4 | 1,871.6 | 2,111.7 | 3,684.6 | 1.74× |
| Usernames and topics, 28,123 B | 14,863.0 | 11,913.5 | 14,598.3 | 21,950.0 | 1.50× |
| Root value span, 28,123 B | 8,806.5 | 7,934.3 | 9,976.2 | 13,899.4 | 1.39× |

Compare Go with the default port for selective reads. Compare strict with
Pull for checks on nested syntax, UTF-8 and depth in values read or skipped.
Both strict readers borrow bytes and stop when they find the requested
value. The last column divides Pull time by strict time. See the
[validation tests and limits](#validation-differences).
The [upstream GSoC benchmark](UPSTREAM.md) does a full traversal.
Reproduce this table with `python3 -B blood/compare.py --readme` from
the repository root. [View raw samples](readme-samples.txt).

### Validation differences

For `{"bad":[1,],"ok":7}`, our `get` returns the raw array for `bad`, the
number `7` for `ok`, and the entire object for the empty path. Both `strict_get`
and the Pull adapter reject all three queries. Move `ok` first and both return `7`
before reaching the error.

| Input or operation | Default Blood port | Strict port and Blood 0.0.27 Pull adapter |
| --- | --- | --- |
| Read `01`, `1e` or `tru` directly | Rejects | Rejects |
| Read or skip `[01]`, `[1 2]` or `{"x":}` | Returns the span or continues | Rejects |
| Read `[{]` directly | Rejects | Rejects |
| Skip `[{]` to reach a later field | Continues | Rejects |
| Read a quoted byte `0xFF` | Returns raw bytes, `get_string` rejects | Rejects |
| Read `["\q"]`, malformed hex escapes or an unescaped newline in a string | Rejects | Rejects |
| Read `"\ud800"` as a raw token | Accepts | Accepts |
| Read 128 / 129 nested arrays at the root | Accepts both | Accepts 128, rejects 129 |
| Read the root of `{} trailing` | Returns `{}` | Returns `{}` |

The depth limit counts enclosing containers. Neither benchmark lookup
checks for trailing input after the root value. Run the
[comparison tests](validation_tests.blood) with
`blood test --release -k validation` from this directory.
Run `blood test --engine vm -k strict` for the [strict tests](strict_tests.blood)
and `blood test --engine vm -k "strict differential" --fuzz 10000` for
mutations. These compare acceptance, raw spans, kinds, offsets and integer
values. The parsers expose different error types.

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
is discarded. The six executables rotate positions over 12 measured rounds
so each runs twice in every position.

- **Small** reads uuid, tz, ua and st separately.
- **Each** and **Object** read the same four values in source order.
  Go uses EachKey with prebuilt paths and ObjectEach with early exit,
  respectively. Both rows repeat the same fixed four-key Blood loop.
  ObjectEach is the closer comparison because Go EachKey also supports
  arbitrary nested paths.
- **Medium** reads full name, GitHub followers, company and every avatar URL.
- **Large** reads 32 usernames and 30 topic IDs and slugs.
- **Document** reads the entire large root token. Its checksum covers
  length and end offset only. It does not measure full JSON validation.

Timed work includes checksumming each extracted string byte and integer.
Python independently verifies single and accumulated results using
`json.loads` and the fixture schema. The measured strings contain no
escapes. Unit tests cover escaped quotes and keys, lane and tail positions,
integer limits, malformed tokens, iterator spans and deep nesting.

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
the same M4 Max. The Go runner uses the unchanged library. Both Blood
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
original test tables. They check 151 read cases and 119 mutation cases,
including exact bytes, success flags, and applicable kinds and offsets.
The path script compares 27 downstream scenarios. The 17 shared consumer
examples are separately tied to requirement IDs. These tests do not
establish identical error identities or exhaustive behavior on malformed input.

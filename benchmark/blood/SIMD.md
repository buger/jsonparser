# Which simdjson techniques helped jsonparser?

The [bounded index follow-up](#bounded-indexes) measures the next revision.

In the first experiment the largest improvement came from recognizing compact runs of integers.
The 28 KB users and topics query still took about 14 µs in Go and 13 µs
in Blood. The earlier C++ On-Demand measurement was about 5.4 µs.
It used ordered access and could leave parts of skipped values unchecked.
That last number is context from a separate run.

## Method

For this first experiment run `python3 -B blood/simd_compare.py` at
revision `614748f` in a checkout containing
[the baseline commit](https://github.com/buger/jsonparser/tree/2b7de063b276c6ff9abfcf00344b1ae28369f197).
The script extracts that revision into a temporary directory, builds both
revisions with the same benchmark drivers and checks each checksum against
Python. All inputs are in memory. The program alternates between two copies,
warms up once, then rotates the four executables for 12 timed rounds.

These are medians in nanoseconds on an Apple M4 Max, Go 1.26.3 and Blood
0.0.27 with release, opt 3 and full LTO. Lower is better. Compare each
language with its own baseline. The ratios in the [raw samples](results/simd-samples.txt)
all use the old Go executable as their denominator. Small differences can
move with code layout and machine load.

## Results

| Workload | Go before | Go after | Blood before | Blood after |
|---|---:|---:|---:|---:|
| small | 318.8 | 296.8 | 241.6 | 226.6 |
| object | 160.5 | 160.2 | 115.2 | 110.8 |
| medium | 2171.7 | 2126.9 | 1940.3 | 1963.7 |
| large | 14160.9 | 13923.3 | 12847.4 | 12923.8 |
| document | 8537.5 | 8470.5 | 8896.6 | 8951.2 |
| pretty | 12583.1 | 12637.4 | 13628.2 | 13478.8 |
| unicode | 2751.6 | 2718.4 | 3488.7 | 3477.2 |
| numbers | 8492.5 | 3088.3 | 22974.5 | 2030.5 |
| decimals | 7673.7 | 2808.5 | 5701.2 | 4140.9 |
| long | 2441.1 | 2430.2 | 1329.2 | 1338.9 |
| escaped | 21553.8 | 20950.6 | 25635.1 | 26504.3 |
| deep | 427.1 | 434.0 | 246.6 | 247.8 |
| short-fractions | 4025.8 | 1414.3 | 12234.1 | 9921.5 |
| signed | 5507.5 | 3960.0 | 12194.9 | 9159.9 |
| zeros | 2337.1 | 714.9 | 9901.5 | 489.6 |
| int2 | 4.1 | 4.3 | 3.5 | 3.4 |
| int7 | 5.4 | 5.6 | 5.8 | 4.0 |
| int8 | 5.7 | 5.9 | 6.6 | 3.8 |
| int12 | 7.4 | 7.9 | 10.1 | 5.9 |
| int16 | 9.7 | 6.8 | 13.1 | 4.1 |
| int19 | 14.7 | 8.5 | 16.0 | 5.9 |

The first four rows extract fields. The next eleven return the root span.
The numbers fixture contains 5,600 consecutive integers starting at zero.
The zeros case repeats one value 3,000 times and is especially favorable
to the vector loop. Neither workload converts each element to an integer.
The last six rows call `ParseInt` or `parse_int` directly on a decimal
string, including the driver overhead. Blood's fused `get_int` still has
its own conversion loop.

Go took 0.2–0.5 ns longer on short standalone integers. Blood took 3.4%
longer on the escape-heavy document. The signed array starts with a minus
sign, bypassing both new array loops. Its change shows why attribution
from an end-to-end comparison alone is risky.

## What changed

- [Go](../../parser.go) folds bracket types together and checks eight bytes
  for quotes or brackets after an array starts with a digit. Its existing
  structural scan resumes at the first potentially interesting word.
  Key lookup now reuses the existing plain-string scan with an escape
  fallback that retains the original key start.
- [Blood](../../blood/custom/strict.blood) checks digit, comma and zero masks across
  16 lanes. Only complete unsigned integer prefixes are consumed. Decimal
  points, signs, whitespace, uncertain leading zeros and invalid separators
  return control to the normal strict parser. Scalar reads can finish
  before entering the container loop.
- [Go](../../bytes.go) starts word conversion at 16 digits. [Blood](../../blood/custom/numbers.blood)
  starts at eight and uses a vector range check for longer fractions.
  Both combine up to 16 decimal digits before resuming checked arithmetic.
  Syntax errors after overflow still take priority.

These are local adaptations of ideas from the [simdjson paper](https://arxiv.org/abs/1902.08318)
and [number parser](https://github.com/simdjson/simdjson/blob/v5.6.1/include/simdjson/generic/numberparsing.h).
That revision used no external dependency, input padding, assembly,
public API change or full-document structural index.

The [Go tests](../../bytes_test.go) and [Blood tests](../../blood/strict_tests.blood)
exercise every byte in every position of a 16-digit input. The Blood
tests also compare array boundaries against Pull, both at the root and
when skipping a sibling. The finite scanner model covers nesting and
delimiters. It does not prove the new arithmetic or SIMD masks.

## Bounded indexes

Run `python3 -B benchmark/blood/simd_compare.py --index` with `614748f` available
locally. The old binaries already include the numeric optimizations.
The [raw samples](results/index-samples.txt) use the same host, flags and
12-round protocol. Every operation builds its own masks in the timed
loop. The first two short workloads overlapped part of a race test run.
Treat small differences as noise.

| Workload | Go before | Go after | Blood before | Blood after |
|---|---:|---:|---:|---:|
| small | 296.3 | 297.3 | 226.3 | 230.4 |
| object | 166.9 | 167.0 | 117.6 | 118.4 |
| medium | 2136.3 | 1340.3 | 1979.7 | 1815.2 |
| large | 14087.7 | 8053.4 | 13036.4 | 10275.1 |
| document | 8540.9 | 2302.5 | 9099.2 | 6236.0 |
| pretty | 12438.9 | 3206.8 | 13376.2 | 12033.2 |
| unicode | 2735.5 | 2238.7 | 3458.9 | 3439.6 |
| numbers | 3082.6 | 1900.5 | 2015.9 | 2028.7 |
| decimals | 2745.7 | 1702.9 | 4167.4 | 4066.6 |
| long | 2388.3 | 1935.1 | 1327.0 | 810.4 |
| escaped | 21078.9 | 2359.8 | 26565.2 | 27587.7 |
| deep | 442.4 | 444.5 | 246.7 | 245.7 |

The large extraction took 43% less time in Go and 21% less in Blood.
Blood spent about 4% more time on escape-heavy strings. On the root span
Go checks delimiter matching and raw controls. Blood also validates
grammar, escapes and UTF-8, so the two root timings cover different work.

### Portability and checks

- [ARM64 NEON](../../index_arm64.s) and [AMD64 AVX2 or SSE2](../../index_amd64.s)
  classify up to four complete 64-byte blocks. [Shared Go code](../../index_simd.go)
  resolves quote parity, carries escapes across blocks and consumes the
  bracket masks. The portable path handles input slices under 512 bytes,
  single quotes, other architectures, `purego`, App Engine, TinyGo, race
  and sanitizer builds.
- [Blood](../../blood/custom/strict.blood) uses native `std.simd.u8x64` and a rolling
  string-stop index in the strict container walker. The index lives for
  one traversal. UTF-8, escapes and short tails use existing routines.
  There is no new target-specific source or public API.
- [SIMD differential tests](../../index_simd_test.go) check every classifier
  lane, long escape runs and randomized inputs in both delimiter modes.
  Race tests exercise the portable fallback. The [Blood tests](../../blood/strict_tests.blood)
  compare indexed reads against Pull across vector boundaries, including
  invalid UTF-8. Both suites test the shipped code. The finite models
  do not cover register-level masks or the assembly implementation.
- All timings here are native macOS ARM64. Linux AMD64, 386 and ARM64
  builds of the Go package were cross-compiled only.

### AMD64 dispatch and portable builds

The Go AMD64 binary checks CPUID and the operating system's enabled
register state once. It uses AVX2 only when YMM state is available and
the CPU advertises AVX2. Otherwise it uses baseline SSE2. Both return
the same four masks as the ARM64 classifier. No CPU package or higher
minimum GOAMD64 setting is required.

On this ARM64 Mac I ran Darwin AMD64 v1 tests under Rosetta with
`ROSETTA_ADVERTISE_AVX` set to 0 and 1. The same test binary reported
AVX2 disabled and enabled respectively. Both configurations passed the
full tests and the repository's statement coverage check. The tests
also call SSE2 directly so it runs even on AVX2 hosts. Go coverage does
not instrument assembly. The twelve paired benchmark workloads returned
the expected checksums in both modes and in a pure Go build.

Run `make check-portability` to test the host's portable scanner and
cross-compile the library. All eleven listed targets built with Go 1.26.3.
Separately, six tests ran under Node's WebAssembly runtime, covering
integer lanes, structural stops, Get, ArrayEach, Set and Delete. The
other cross-builds provide compilation evidence only. The native x86-64 follow-up is below.

### Native AMD64 on Miso

A Linux KVM guest exposed eight AMD EPYC 7R13 vCPUs and AVX2. Go 1.26.3
built Linux AMD64 v1 binaries with cgo disabled. GCC 11.5.0 built
simdjson 5.6.1 with C++20, `-O3 -DNDEBUG -march=native`. The MinIO adapter
used simdjson-go v0.4.5, reused its parsed document storage, and extracted
fields from the tape with FindKey. Parsing was timed on every iteration.

The original AVX2 routine mixed legacy MOVD instructions with YMM
broadcasts. Changing six MOVD instructions to VMOVD in the AVX2 setup
reduced the large extraction from 91.26 µs to 18.12 µs in a short paired
comparison. This is consistent with AVX/SSE transition costs. We did not
measure hardware counters. The SSE2 code kept its original instructions.

The table shows the subsequent 12-round medians in µs on CPU 2 with
GOMAXPROCS=1. All drivers alternated between two copies of the same bytes,
rotated execution order and checked both single and aggregate results
against Python. [Raw samples](results/epyc-samples.txt) include a second run with
two distinct cores available. The multiplexed VM is a single test host.

| Operation | Portable | SSE2 | AVX2 | MinIO | C++ On-Demand | C++ DOM |
|---|---:|---:|---:|---:|---:|---:|
| Four fields, 189 B | 0.311 | 0.313 | 0.330 | 1.099 | 0.123 | 0.182 |
| Medium, 2,329 B | 4.147 | 2.852 | 2.505 | — | — | — |
| Users and topics, 28,123 B | 27.704 | 21.357 | 17.582 | 57.035 | 9.169 | 14.652 |
| Root span, 28,123 B | 16.552 | 6.081 | 4.420 | — | — | — |
| Pretty root span | 24.693 | 8.845 | 6.621 | — | — | — |
| Escape-heavy root span | 42.800 | 7.632 | 5.905 | — | — | — |

The portable build used `-tags purego`. The SSE2 binary forced the feature
flag off in a temporary copy. AVX2 was selected automatically. The small
query never enters the indexed path. Its timing difference cannot be
attributed to AVX2 instructions. Go returns the root span without fully
validating grammar. No rival root-scan timings are implied.

On CPUs 2 and 3 with GOMAXPROCS=2 the large query took 17.37 µs in Go
and 59.97 µs in MinIO. MinIO builds a full tape even when the caller
needs only three columns. C++ On-Demand uses direct field access in input
order. These comparisons measure the cost of retrieving the same data
with different APIs and validation guarantees.

## Following the scanner through the library

These tests compare [5ad76c6](https://github.com/buger/jsonparser/commit/5ad76c6f4655c76c36f22a9a39cda248db54104d)
with the [next scanner](https://github.com/buger/jsonparser/commit/bf4fb13).
The starting point **already includes** NEON, AVX2 and SSE2. See the
[release comparison](../README.md) for the older Go baseline.

### Why did the portable build win on a small object?

All three 189-byte queries completed in a disposable build that panics
at the entry to `scanBlock`. They cannot reach the SIMD selector, even
to compare the length with 512. They read flat fields.

With Go 1.26.3 on the EPYC, the old default build took 330.0 ns for
`ObjectEach`. Inserting an out-of-line function into the benchmark and
calling it once **before timing** moved the callback. Five placements
measured 307.7–308.3 ns and one measured 502.6 ns. The parser stayed
fixed. We compared addresses and instruction bytes from `go tool objdump`
for `objectEachConfig`, `stringEndControl`, `parseInt`, `jsonNumberEnd`
and `getTypeConfig` across all seven executables. They matched exactly.
The callback and other driver code moved together. This demonstrates
layout sensitivity without identifying a particular hardware cause.
No padding or benchmark-specific choice went into the library.

### Native AMD64 results

AMD EPYC 7R13, Linux, pinned to vCPU 2 with GOMAXPROCS=1. The first
table uses Go 1.26.3, GOAMD64=v1, cgo disabled, `-trimpath`, one warm-up
and 12 timed rounds in rotating order. Each revision uses the same
historical driver. Times are median ns/op. Compare old and new **within
one build mode**. [All samples](results/scanner-samples.txt) include an eight-round
cross-check with Go 1.27.4. That compiler measured 297.2 → 286.9 ns on
the one-pass object query.

| Workload | Old portable | New portable | Old default | New default |
|---|---:|---:|---:|---:|
| Four lookups | 581.1 | 562.5 | 580.7 | 557.5 |
| EachKey | 491.5 | 479.8 | 498.1 | 483.8 |
| ObjectEach | 309.7 | 301.7 | 327.5 | 294.5 |
| Nested lookup | 4136.0 | 4000.0 | 2496.7 | 2479.1 |
| Users and topics | 27605.4 | 26857.9 | 17568.0 | 14897.4 |
| Root span | 16512.1 | 16161.4 | 4402.3 | 4403.9 |
| Pretty root | 24559.6 | 24425.7 | 6609.8 | 6662.8 |
| Unicode root | 8951.0 | 8902.9 | 4412.2 | 4394.9 |
| Integer array span | 7450.5 | 6469.7 | 3784.2 | 3777.3 |
| Decimal array span | 6724.5 | 5807.5 | 3354.2 | 3360.5 |
| Long strings | 8031.1 | 7962.6 | 3855.1 | 3859.5 |
| Escaped strings | 42641.6 | 39161.1 | 5912.8 | 5912.9 |
| Deep nesting | 907.7 | 937.5 | 980.2 | 939.4 |
| Minified ObjectEach | 295.3 | 288.6 | 296.3 | 284.1 |

The default build improved on small reads and large extraction. It barely
moved on root spans, which already used the same vector loop. A 3% loss
on the 241-byte deeply nested portable case is also visible.

The next table uses Go 1.27.4 on the same VM. Each executable ran six
times in alternating order, 100 ms per benchmark. These are **µs/op**.
The [benchmark source](../../scan_benchmark_test.go) builds a compact array
of 5,600 integers, then embeds it as a child or a sibling. The dense
case contains 1,000 tiny objects. The string case skips 28,000 ordinary
bytes. Both reader cases fit in one window.

| Workload | Before | After | Allocations per operation in both |
|---|---:|---:|---:|
| Count direct numbers | 147.73 | 52.79 | 0 |
| Count two elements including a large nested array | 30.10 | 2.98 | 0 |
| Count 1,000 tiny objects | 19.04 | 19.32 | 0 |
| Count object members | 30.15 | 3.01 | 0 |
| ArrayEach and sum raw lengths | 132.81 | 76.24 | 0 |
| ArrayEachErr with an empty callback | 129.70 | 71.57 | 0 |
| Set after the array | 133.27 | 66.78 | 1 |
| Delete before the array | 9.25 | 5.59 | 1 |
| Append to the array | 134.57 | 68.04 | 1 |
| Reader lookup past the array | 104.22 | 9.01 | 2 |
| Reader lookup past the string | 84.75 | 11.22 | 2 |

### What changed and where it stops

* String scans share the word test for closing quotes, escapes and
  controls. Dense escapes stay scalar. Indentation skips groups of
  spaces. Number scanning checks syntax and the callback boundary
  before delivering a token. Both array callback APIs and the stream
  iterator share the element reader.
* Length queries validate direct primitives and skip balanced children.
  A nearby closer suggests a small child in a long suffix. The scalar
  scanner still checks strings and nesting. A first version that indexed
  every long suffix took 29 µs on the dense case.
* Set and Append still require full syntax checks on the relevant
  prefix. They use the one-pass primitive scanner. Delete can continue
  the structural scan with pending closers from the checked prefix.
* A complete buffered composite can use the shared container scanner.
  An incomplete or damaged window falls back to the streaming state
  machine for the correct error, refill and offset. The string scanner
  leaves an escape crossing the edge of the window to that state machine.
* Blood skips runs of spaces and uses its existing quote scanner to
  copy or skip ordinary string bytes in the reader. Unknown UTF-8
  boundaries fall back to byte validation. Only an inactive array
  may skip proven integer runs without counting indexes. Configured
  reads and edits avoid a normalization buffer when there are no
  extension markers. [Allocation tests](../../blood/custom/budgets_tests.blood)
  cover ordinary lenient reads. Extending the rolling string index
  to every cursor increased cursor size without a reliable improvement.

To reproduce, use a checkout with the PR history and run the following
commands on the same host. The scripts default to the installed toolchain.
For the shared scans, copy the same benchmark file into a clean checkout
of 5ad76c6 and alternate the two test binaries.

```sh
export GOMAXPROCS=1 CGO_ENABLED=0
python3 -B benchmark/blood/scan_compare.py --layout
python3 -B benchmark/blood/scan_compare.py
go test -run '^$' -bench '^BenchmarkSharedScans$' -benchtime=100ms -benchmem .
```

In the final regression run we compared each implementation with its
own previous version on 10,000 generated inputs and 40,000 mutations,
seed 42. All 15 observed operations matched their respective baselines.
Go and Blood also agreed with each other across the valid generation
run. The [known differences on malformed input](../../blood/differential/README.md)
still apply.

## How Blood fits 64 bytes into NEON

We inspected the ARM64 executable from the standard benchmark runner on
the M4 Max. Blood 0.0.27 (`fcb6d629`) compiled the actual
[`stop_mask`](../../blood/custom/strict.blood#L56) with release mode, optimization
level 3 and full LTO. A `u8x64` describes 64 byte lanes. Each
[NEON register](https://developer.arm.com/-/media/Arm%20Developer%20Community/PDF/Neon%20Programmers%20Guide/102159_0104_01_CodingForNeon.pdf#page=10)
holds 16 of them. In the inlined loop, `otool -tvV` showed these loads
and the first comparison with the quote byte in `v20`.

```asm
ldp       q0, q1, [x10]
ldp       q2, q3, [x10, #0x20]
cmeq.16b  v4, v3, v20
cmeq.16b  v5, v2, v20
cmeq.16b  v6, v1, v20
cmeq.16b  v7, v0, v20
```

The next comparisons flag backslashes and bytes outside 32–127.
The compiler combines the results, assigns a bit weight to each lane
with `and.16b`, then uses four `addp.16b` instructions to pack one
64-bit mask. `rbit` and `clz` locate the first flagged byte. The
scanner reuses the remaining bits for later strings in the same block.
The last partial block goes through the short-string scanner. This
sequence describes the binary we measured. Other compiler versions
and targets may select other instructions.

## Validating batches of integers in Go

Blood's [integer loop](../../blood/custom/strict.blood#L247) uses 16 lanes to validate
compact unsigned integers. We adapted the algorithm to Go's 64-byte
blocks and kept the comma positions so we can hand out individual tokens.
The string scan above and this number scan answer different questions.

[Go](../../parser.go) builds one mask each for digits, commas and zeroes.
Shifting the commas left and setting bit zero marks every number start.
A comma at a start means a missing element. A zero at a start followed
by another digit means a leading zero. Either case, or any byte other
than a digit or comma, sends the block to the normal parser. A valid
block advances only through the last comma. The next value is mandatory.
A number ending at the block boundary may still be followed by a decimal
point, an exponent or an invalid character.

* `ArrayEach` and `ArrayEachErr` visit comma positions in order and
  pass capped views into the original input. The latter can stop at any
  callback. The usual parser handles the remaining suffix.
* `GetArrayLen` counts the set bits. Set and Append can skip a validated
  prefix while retaining the requirement for a value after each comma.
* [ReaderParser](../../reader_parser.go) only uses bytes already in its
  window. It leaves the final separator for normal refill and error
  handling. A block holds at most 32 complete integers with commas,
  so a lookup can skip a batch when its target is at least 32 items away.
* A root span still uses the structural scanner. `ParseInt` still does
  the conversion and overflow check when a caller asks for the number.

The implementations use [NEON](../../index_arm64.s), [AVX2 or SSE2](../../index_amd64.s)
and [portable Go](../../index_generic.go). The [mask test](../../integer_masks_test.go)
checks all 256 possible bytes at every lane and 64 starting offsets.
Both x86 paths ran under Rosetta with AVX2 advertised and hidden. The
earlier native EPYC results predate this change.

The [new measurements](../README.md#integer-arrays) include
iteration, integer sums, counts, reads through a stream and edits.

## Returning integer boundaries to Blood

The original Blood scanner already used 16-byte vectors to skip a run of
unsigned integers. That loop only needs a safe position to resume parsing.
Returning each element requires every boundary along the way. Replacing
the skip loop with the iterator classifier slowed the root-span trial
from about 2.8 to 3.9 µs, so the two loops have different jobs.

[The batch classifier](../../blood/custom/integer_runs.blood) uses `std.simd.u8x64`
to locate digits, minus signs, zeros and commas. A second check handles
a space after every comma. With 16–63 bytes left, it tries compact input
in 16-byte blocks. Other layouts go through the usual strict reader.
After a miss the iterator waits 64 bytes before probing again.

* Bit zero and the positions after each separator are the only places
  where a sign is legal. The first digit can be a zero only when the
  next byte is not another digit. Empty fields and bare signs fail the
  batch check.
* A comma in the mask ends a complete number. The last partial token
  stays unread. Even a zero or a minus at the edge of a block has to be
  inspected again. The reader still requires another value after a comma.
* `Elements.next` uses the lowest set bit to return a borrowed slice and
  clears that bit. The iterator retains three machine words for the
  offset, remaining mask and separator width. Configured reads translate
  offsets back to the original bytes. Wildcards keep one batch per frame.
* `get_array_len` counts remaining bits in a batch. For a distant index,
  path lookup skips complete batches while the target is beyond them.
  A failed batch never rejects a valid prefix or validates an unread sibling.
* `parse_int` still accepts standalone decimal strings with leading zeros.
  For four through seven digits it checks four bytes at once, forms two
  decimal pairs, and finishes the tail one digit at a time. Longer numbers
  keep the existing overflow checks. No new CPU-specific assembly is needed.

The [array tests](../../blood/array_runs_tests.blood) cover separator boundaries,
negative zero, malformed inputs, overflow, original offsets and a
zero-allocation sum. The [comparison](../README.md#comparing-with-blood-on-the-same-array)
includes signed inputs and comma-space separators.

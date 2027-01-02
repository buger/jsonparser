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
language with its own baseline. The ratios in the [raw samples](simd-samples.txt)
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

- [Go](../parser.go) folds bracket types together and checks eight bytes
  for quotes or brackets after an array starts with a digit. Its existing
  structural scan resumes at the first potentially interesting word.
  Key lookup now reuses the existing plain-string scan with an escape
  fallback that retains the original key start.
- [Blood](custom/strict.blood) checks digit, comma and zero masks across
  16 lanes. Only complete unsigned integer prefixes are consumed. Decimal
  points, signs, whitespace, uncertain leading zeros and invalid separators
  return control to the normal strict parser. Scalar reads can finish
  before entering the container loop.
- [Go](../bytes.go) starts word conversion at 16 digits. [Blood](custom/numbers.blood)
  starts at eight and uses a vector range check for longer fractions.
  Both combine up to 16 decimal digits before resuming checked arithmetic.
  Syntax errors after overflow still take priority.

These are local adaptations of ideas from the [simdjson paper](https://arxiv.org/abs/1902.08318)
and [number parser](https://github.com/simdjson/simdjson/blob/v5.6.1/include/simdjson/generic/numberparsing.h).
That revision used no external dependency, input padding, assembly,
public API change or full-document structural index.

The [Go tests](../bytes_test.go) and [Blood tests](strict_tests.blood)
exercise every byte in every position of a 16-digit input. The Blood
tests also compare array boundaries against Pull, both at the root and
when skipping a sibling. The finite scanner model covers nesting and
delimiters. It does not prove the new arithmetic or SIMD masks.

## Bounded indexes

Run `python3 -B blood/simd_compare.py --index` with `614748f` available
locally. The old binaries already include the numeric optimizations.
The [raw samples](index-samples.txt) use the same host, flags and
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

- [ARM64 NEON](../index_arm64.s) and [AMD64 AVX2 or SSE2](../index_amd64.s)
  classify up to four complete 64-byte blocks. [Shared Go code](../index_simd.go)
  resolves quote parity, carries escapes across blocks and consumes the
  bracket masks. The portable path handles input slices under 512 bytes,
  single quotes, other architectures, `purego`, App Engine, TinyGo, race
  and sanitizer builds.
- [Blood](custom/strict.blood) uses native `std.simd.u8x64` and a rolling
  string-stop index in the strict container walker. The index lives for
  one traversal. UTF-8, escapes and short tails use existing routines.
  There is no new target-specific source or public API.
- [SIMD differential tests](../index_simd_test.go) check every classifier
  lane, long escape runs and randomized inputs in both delimiter modes.
  Race tests exercise the portable fallback. The [Blood tests](strict_tests.blood)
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
against Python. [Raw samples](epyc-samples.txt) include a second run with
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

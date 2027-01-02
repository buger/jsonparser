# How much of the speedup comes from C?

On an Apple M4 Max, the [C11 reader](../../c/README.md) took less time
than native C++ simdjson On-Demand to extract 92 fields from the Discourse
fixture in **14 of 18 rounds**. On the smaller log and profile it lost
all 18 rounds. Switching from compact integers to mixed signed values
changed the winner from C to Blood.

The most useful control was running the same C library three ways.
Repeated path lookups took **10.27 µs** for the 92 fields. A forward
cursor took **8.38 µs**. Validating the entire document first and then
running that cursor took **23.75 µs**. The APIs do different work.
None of these measurements establishes a universal speed record.

## Selecting and consuming values

All times below are **µs per document**, lower is better. Each cell is
the median of 18 samples from two nine-round sessions. We kept the
[full output from both sessions](results/m4.txt), including a rise in
machine load during the repeat. Compare implementations within a row.
See the [historical workloads](../history/README.md#what-the-queries-return)
for the field names and checksums.

| Input and operation | C cursor | Go paths | Go plan | Blood | C++ simdjson | C yyjson |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 189 B log, four fields | 0.185 | 0.503 | — | 0.369 | **0.097** | 0.147 |
| 2,329 B profile, nested fields and URLs | 1.03 | 2.25 | — | 3.10 | **0.58** | 1.08 |
| 28,123 B Discourse, 92 fields | **8.38** | 13.03 | 9.88 | 18.08 | 9.24 | 14.55 |
| Change all 92 answers | **9.69** | 14.68 | 11.79 | 20.81 | 10.73 | 17.78 |
| Reorder fields within rows | **8.81** | 15.43 | 10.64 | 19.02 | 10.31 | 18.14 |
| 26,891 B compact array, sum 5,600 integers | **12.30** | 57.76 | — | 19.95 | 32.32 | 30.36 |
| 55,512 B mixed signed array, sum 5,600 integers | 49.93 | 195.94 | — | **45.11** | 49.50 | 56.44 |

Both Discourse controls preserve the document size. The first changes
string lengths, contents and IDs. The second moves each user's ID to
the end and exchanges the title fields of each topic. The requested
fields still occur in the order the cursor expects. A caller that cannot
rely on that order can use `jp_key` or independent `jp_get` searches.

For each pair we divided the C cursor time by the competitor's time
in the same round, then took the median of the 18 ratios. The 92-field
query used 9.2% less time than simdjson and 18.3% less than the warmed
Go plan. The C cursor also beat simdjson in 15/18 rounds with changed
values and 17/18 after reordering. The compact array used 61.5% less
time than simdjson and 33.2% less than Blood, winning all 18 pairs
against each. On mixed signed integers it took 19.7% longer than Blood.
Ratios of separately computed medians can differ, especially when
the host is busy. A small difference on this host is weak evidence.

## What the benchmark pays for

| Workload | C repeated paths or single integers | C cursor or batches | C validation only | C validation then query | Go `json.Valid` | yyjson DOM only |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Log | 0.443 | 0.185 | 0.152 | 0.345 | 0.244 | 0.109 |
| Profile | 1.65 | 1.03 | 1.10 | 2.35 | 1.86 | 0.81 |
| Discourse | 10.27 | 8.38 | 17.25 | 23.75 | 32.15 | 16.02 |
| Changed values | 11.72 | 9.69 | 16.42 | 27.06 | 31.54 | 15.18 |
| Reordered | 11.56 | 8.81 | 18.37 | 27.11 | 35.18 | 16.88 |
| Compact integers | 62.35 | 12.30 | 6.39 | 16.61 | 52.68 | 28.00 |
| Mixed signed integers | 104.84 | 49.93 | 40.68 | 92.17 | 116.42 | 44.97 |

All columns were timed directly. In particular, the combined column
measures two passes in the same call. The timings needn't add exactly.

- [C](query.c) uses a forward cursor in source order and borrows raw
  strings. `CPaths` restarts field searches and borrows complete rows,
  or reads integers individually. `CChecked` validates first. The cursor
  itself can skip malformed syntax in unused subtrees.
- [Go](../history/paths.go.in) uses `Get` and `ArrayEach`. The [Go plan](plan.go.in)
  reuses a compiled, warmed selection for Discourse. The [Blood reader](../blood/main.blood.in)
  checks the grammar of the values it consumes. Go and Blood use their
  existing standalone runners. The baseline Go program can skip invalid
  subtrees. Go's `json.Valid` and `jp_validate` have different Unicode
  acceptance rules. These fixtures are valid in both.
- [simdjson v5.6.1 On-Demand](../history/ondemand.cpp.in) traverses in source
  order, reuses a parser and reads two pre-padded inputs. Its work includes
  structural indexing. The C reader requires no preliminary index or padding.
- [yyjson 0.13.0](yy.c) parses a full DOM for every call and releases it
  inside the timer, using a pool allocated before timing. It leaves the
  input intact. The DOM-only column omits result selection. The reader
  also converts numbers and builds a tree, so this is a different workload
  from checking syntax alone.

Each executable warms up on one input and alternates between two copies
in memory. The [driver](compare.py) rotates process order each round,
discards an extra warmup round and verifies both the single result and
the accumulated digest against Python. String fields selected by these
queries have no JSON escapes. Both summing and hashing use wrapping
64-bit arithmetic. A validation-only run must report success each time.
Setup, compilation, reading the file and process startup are excluded.

## What changed while building the reader

The first implementation spent around half of its Discourse query
skipping the unneeded ends of records. A profile of those 62 suffixes
covered 21,811 bytes. We changed the scanner to classify 64 bytes per
block and keep one mask for quotes and one for brackets and escapes.
Quote parity tells us whether a bracket is part of a string. A backslash
can cancel a quote even across a block boundary. Apple Clang generated
NEON comparisons from those C loops. There is no handwritten assembly.

The first integer experiment accelerated four-digit numbers. That was
a poor test of generality because 4,600 of the 5,600 compact values have
four digits. The library now detects widths, processes up to 16 digits
with word operations and checks every digit before reusing a previous
width. Longer numbers, spaces and array ends use checked scalar parsing.
The validator shares that scan and skips numeric conversion. The signed
control uses seed 322 and cycles through 16 different magnitude ranges.
That control is why we kept the slower result in the first table.

## Reproduce

Run from the repository root. For a quick output check with C and Go,
use `python3 -B benchmark/c/compare.py --quick --validate`. For the full
comparison, use Blood 0.0.27 and supply the source directories from
[yyjson 0.13.0](https://github.com/ibireme/yyjson/tree/0.13.0/src)
and [simdjson v5.6.1](https://github.com/simdjson/simdjson/tree/v5.6.1/singleheader).
The driver checks file hashes. Neither dependency is part of the library.
Run the following twice for two sessions.

```sh
make test-c
GOTOOLCHAIN=go1.27.5 python3 -B benchmark/c/compare.py --rounds 9 --validate \
  --blood --simdjson /path/to/simdjson/singleheader --yyjson /path/to/yyjson/src
```

The recorded runs used macOS arm64, an Apple M4 Max, Apple Clang 21.0.0
with `-O3 -DNDEBUG -march=native`, C11 and C++20. The C reader and its
caller are separate translation units without LTO. Go used 1.27.5 with
`GOMAXPROCS=1`. Blood used `--release --opt 3 --lto full`. The Go and Blood
sources match [7946778](https://github.com/buger/jsonparser/tree/794677817c14e697838b20be2d15af7121e3f37c).
These numbers cover one machine and a small set of hot inputs. Allocation
patterns, field order, size, and the cost of validating unrequested values
can all change the outcome.

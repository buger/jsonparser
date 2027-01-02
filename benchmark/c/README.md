# How much of the speedup comes from C?

The [first C run](https://github.com/buger/jsonparser/blob/75d851641b550bd9472f6027e11d7e979d857217/benchmark/c/README.md)
lost both small queries to simdjson and the mixed signed sum to Blood.
The [original samples](results/m4.txt) are still here. For this follow-up we
recompiled that reader alongside the new one, on the same machine and in
the same rounds.

On the Apple M4 Max, **reusing a checked layout** won all five original
object queries. **Converting integers in batches** won both original
array sums, without any learned layout. Against the quickest other library
for each workload, the median paired speedups ranged from **2.14× to
3.52×**. Each won all 18 paired rounds. The ordinary cursor still lost
both small queries to simdjson. Building a fresh plan on every call was
slower than the cursor on every object query.

## Selecting and consuming values

All tables use **µs per document**, lower is better. Each cell is the
median of 18 samples across two nine-round sessions unless marked
otherwise. The [raw output](results/m4-layouts.txt) includes every
sample and digest. Each speedup uses the median of the 18 ratios of
peer time to C time from the same round. This differs from dividing
column medians, especially for the log during a rise in host load in
session two. The peer is the fastest by median among Go, Blood,
simdjson and yyjson. See the [query definitions](../history/README.md#what-the-queries-return).

| Workload | C cursor or batch | C warm plan | Go paths | Go plan | Blood | C++ simdjson | C yyjson |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 189 B log, four fields | 0.154 | **0.038** | 0.411 | — | 0.325 | 0.092 | 0.129 |
| 2,329 B profile and URLs | 0.797 | **0.140** | 1.864 | — | 2.534 | 0.490 | 0.906 |
| 28,123 B Discourse, 92 fields | 5.802 | **2.393** | 10.775 | 8.580 | 15.010 | 7.588 | 12.942 |
| Change all 92 answers | 5.724 | **2.402** | 10.723 | 8.623 | 14.852 | 7.559 | 12.984 |
| Reorder unused fields | 5.456 | **2.392** | 10.560 | 7.981 | 14.555 | 7.576 | 12.877 |
| 26,891 B compact sum | **4.810** | — | 43.548 | — | 13.873 | 23.407 | 24.992 |
| 55,512 B signed sum | **12.644** | — | 143.785 | — | 29.355 | 31.301 | 40.755 |
| 9,580 B synthetic, 203 fields | 7.530 | **2.377** | 20.719 | 11.642 | 20.553 | 4.554 | 6.756 |
| 65,087 B wide signed sum | **13.020** | — | 150.181 | — | 33.698 | 31.006 | 43.338 |

The first two Discourse controls are timed **separately**, each warmed
on its own layout. One changes string widths, contents and IDs. The
other moves each user's ID to the end and exchanges topic title fields.
Both preserve file size and the order of the requested fields. The
last two rows test different data. The synthetic document has 57 users,
73 topics and skipped fields containing escaped strings and UTF-8. The
wide array varies magnitude randomly from 1 to 19 digits. All three
sums convert and add 5,600 integers.

## Does learning pay for itself?

[The selector](plan.c) uses ordinary cursor calls to specify the query.
The library learns the layout from one valid document. Each new input
must satisfy every byte constraint. Keys, punctuation and escapes are
fixed. Plain ASCII contents and digits can vary within the same widths.
We borrow spans from the **current** input, convert numbers and hash
strings on every call. No scalar result is cached. This is a narrower
form of reuse than the Go plan's wildcard path selection.

| Workload | Previous cursor | Current cursor | C paths or single integers | C validate then query | C learn and query | C warm plan |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 189 B log, four fields | 0.155 | 0.154 | 0.353 | 0.306 | 0.470 | 0.038 |
| 2,329 B profile and URLs | 0.861 | 0.797 | 1.196 | 1.901 | 3.768 | 0.140 |
| 28,123 B Discourse, 92 fields | 6.879 | 5.802 | 7.197 | 18.567 | 41.484 | 2.393 |
| Change all 92 answers | 6.839 | 5.724 | 7.148 | 18.377 | 41.210 | 2.402 |
| Reorder unused fields | 6.521 | 5.456 | 6.884 | 18.076 | 40.954 | 2.392 |
| 26,891 B compact sum | 8.953 | 4.810 | 52.014 | 6.823 | — | — |
| 55,512 B signed sum | 35.657 | 12.644 | 75.054 | 16.681 | — | — |
| 9,580 B synthetic, 203 fields | 8.009 | 7.530 | 15.732 | 14.473 | 25.427 | 2.377 |
| 65,087 B wide signed sum | 78.089 | 13.020 | 97.165 | 17.648 | — | — |

`CCold` resets and learns on every invocation after allocating space up
front. The result measures first-use work with hot code and input.
`CPlan` excludes one initial binding. A plan reserves two bytes per input
byte plus a slot per result. For Discourse that is 56,246 bytes plus
92 slots. The benchmark reserves 256 slots per plan for all queries.
The library does no heap allocation.

On Discourse one bind costs 41.484 µs. A subsequent match costs 2.393 µs
and simdjson takes 7.588 µs. Solving
`cold + (n - 1) × warm ≤ n × peer` gives an estimated break-even at
**8 records** against simdjson and **12** against the ordinary cursor.
The same estimate against simdjson is 9 records on the log and 11 on
the profile. These estimates use column medians, assume one layout,
and exclude allocation. For a single record, use a cursor.

## What if the input changes every call?

In these runs the two buffers hold **different** documents in the same
process. The driver checks both the first result and a total computed
from both reference digests. The first three pairs keep widths stable
and change ASCII contents and numbers. The last two alternate the
original Discourse document with one of the two controls above.

| Workload | C cursor | C validate then query | One plan | Four-plan pool | C++ simdjson | C yyjson |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Log values | 0.157 | 0.291 | 0.037 | 0.037 | 0.077 | 0.130 |
| Profile values | 0.779 | 1.870 | 0.140 | 0.141 | 0.480 | 0.924 |
| Discourse values | 5.769 | 18.583 | 2.392 | 2.400 | 7.535 | 13.222 |
| Alternate string widths | 6.062 | 18.781 | 41.605 | 2.513 | 7.601 | 13.358 |
| Alternate field orders | 5.706 | 18.520 | 41.641 | 2.485 | 7.623 | 13.264 |

One plan constantly relearned the last two pairs. The benchmark also
tries a bounded pool of four independent plans with FIFO replacement
via `jp_try_apply`. Only two layouts occur in these pairs. Timing
includes binding the second layout. Four plans reserve four times the
workspace and an unsuccessful search can check four layouts. A stream
of unique layouts can still lose badly. If key order is unpredictable,
use `jp_key` or independent `jp_get` searches. A selector using `jp_find`
still expects the requested fields to appear in source order.

## Validation alone

| Workload | Previous C | C | Go `json.Valid` | yyjson DOM only |
| --- | ---: | ---: | ---: | ---: |
| 189 B log, four fields | 0.140 | 0.138 | 0.230 | 0.103 |
| 2,329 B profile and URLs | 1.111 | 1.103 | 1.793 | 0.790 |
| 28,123 B Discourse, 92 fields | 12.709 | 12.723 | 24.384 | 11.969 |
| Change all 92 answers | 12.610 | 12.602 | 24.179 | 11.718 |
| Reorder unused fields | 12.614 | 12.588 | 23.883 | 11.708 |
| 26,891 B compact sum | 5.001 | 1.969 | 39.224 | 21.429 |
| 55,512 B signed sum | 31.673 | 4.033 | 80.426 | 33.826 |
| 9,580 B synthetic, 203 fields | 6.740 | 7.050 | 12.580 | 5.333 |
| 65,087 B wide signed sum | 46.039 | 4.758 | 79.207 | 36.342 |

Object validation alone barely changed on Discourse and was slower
on the synthetic document. yyjson can construct its whole DOM faster
than C checks some object inputs. Compact numeric validation shares
the integer scanner and skips conversion.

## What changed inside the reader

The large query skipped 21,811 bytes in 62 record suffixes. We kept
the two masks for quotes and structural events, packed 64 input bytes
at a time with NEON on little-endian ARM64, and deferred quote parity
until a bracket, escape or tail needs it. Three attempts to accelerate
whitespace skipping slowed the small query, so we left that loop alone.

Of the 5,600 compact integers, 4,600 have four digits. Tuning that case
alone hid the loss on signed data. The new ARM64 implementation checks
signs, commas and leading zeros across block boundaries, aligns varying
widths, and reduces digits in pairs. It checks the 64-bit limits for long
magnitudes. A separate loop handles runs of eight unsigned numbers with
a detected width from one to four digits. It verifies each digit and
comma before committing the batch. Whitespace, short tails and unusual
tokens can return to scalar conversion.

A separate nine-round run on this same ARM64 host compares the default
build with `-DJP_PORTABLE`. That flag disables explicit NEON and compiler
bit-counting builtins. The compiler can still vectorize ordinary C loops.
These measurements do not predict x86-64 timings.

| Workload | Default cursor or batch | Portable cursor or batch | Default warm plan | Portable warm plan |
| --- | ---: | ---: | ---: | ---: |
| 189 B log, four fields | 0.150 | 0.169 | 0.037 | 0.043 |
| 2,329 B profile and URLs | 0.763 | 0.959 | 0.139 | 0.167 |
| 28,123 B Discourse, 92 fields | 5.708 | 11.045 | 2.377 | 2.638 |
| 26,891 B compact sum | 4.743 | 9.007 | — | — |
| Change all 92 answers | 5.660 | 10.945 | 2.384 | 2.647 |
| Reorder unused fields | 5.386 | 10.699 | 2.375 | 2.643 |
| 55,512 B signed sum | 12.536 | 41.813 | — | — |
| 9,580 B synthetic, 203 fields | 7.494 | 12.224 | 2.368 | 2.400 |
| 65,087 B wide signed sum | 12.941 | 78.035 | — | — |

## What each runner does

- [CPlan](plan.c) checks the full input against the rules learned from a
  validated sample. It uses `jp_capture` to remember offsets. On a miss
  the plan validates the entire new document before binding the selector.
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
  structural indexing. The C cursor requires no preliminary index or padding.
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

## Reproduce

Run from the repository root. For an output check with C and Go use
`python3 -B benchmark/c/compare.py --quick --validate --layouts`.
For full timings, supply [yyjson 0.13.0](https://github.com/ibireme/yyjson/tree/0.13.0/src)
and [simdjson v5.6.1](https://github.com/simdjson/simdjson/tree/v5.6.1/singleheader).
The driver checks their hashes. Neither is a runtime dependency.
The previous C checkout is optional. Remove `--previous-c` if you do
not have that commit. Run the cross-language command twice.

```sh
make test-c
old=$(mktemp -d)
git show 75d8516:c/jsonparser.c > "$old/jsonparser.c"
git show 75d8516:c/jsonparser.h > "$old/jsonparser.h"
GOTOOLCHAIN=go1.27.5 python3 -B benchmark/c/compare.py --rounds 9 --validate   --layouts --previous-c "$old" --blood --simdjson /path/to/simdjson/singleheader   --yyjson /path/to/yyjson/src
python3 -B benchmark/c/compare.py --rounds 9 --validate --layouts --portable
```

Apple M4 Max, macOS arm64, Apple Clang 21.0.0, `-O3 -DNDEBUG -march=native`,
C11 and C++20. No LTO between the C reader and its caller. Go used 1.27.5
with `GOMAXPROCS=1`. Blood 0.0.27 used `--release --opt 3 --lto full`.
These are hot in-memory queries on one machine. The timings cover only
the implementations, validation contracts and input distributions shown.

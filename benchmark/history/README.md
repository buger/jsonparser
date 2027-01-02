# Ten years of jsonparser on the same three documents

The [July 2026 anniversary post](https://blog.reqproof.com/p/celebrating-ten-years-of-jsonparser)
compared several APIs and reported the quickest jsonparser method for
each workload. We ran two separate experiments on an Apple M4 Max
(macOS arm64, Go 1.26.3, `GOMAXPROCS=1`).

1. [Check the selected values](#the-same-results-on-the-same-machine) across old and new implementations. This includes Blood and native C++.
2. [Replay the Go benchmarks](#replaying-the-anniversary-benchmarks) exactly as written to see what changed since the article. Many of those functions discard results.

## The same results on the same machine

Each cell is the median time to answer one query on a hot input, including
a checksum over the requested results. **Lower is better.** The first
column uses nanoseconds. All others use microseconds. The fourth workload
is a new control. See [all samples and paired changes](checked.txt).

| Implementation | Small, ns | Medium, µs | Large, µs | Sum 5,600 integers, µs |
|---|---:|---:|---:|---:|
| Go [March 20, 2016](https://github.com/buger/jsonparser/tree/faf14254f6280583071671db199ed1c696488021) | 208 | wrong company | 60.41 | 319.87 |
| Go [March 22, 2016](https://github.com/buger/jsonparser/commit/fa30cd8cc294289f9117eedcd747f025cddd6b92) | 667 | 7.12 | missed topics | 353.14 |
| Go [v1.0.0](https://github.com/buger/jsonparser/tree/v1.0.0), first tag, 2020 | 547 | 6.28 | 39.45 | 144.49 |
| Go [v1.6.1](https://github.com/buger/jsonparser/tree/v1.6.1), anniversary | 589 | 4.79 | 31.05 | 132.37 |
| Go [v1.8.0](https://github.com/buger/jsonparser/tree/v1.8.0) | 456 | 3.26 | 20.04 | 181.02 |
| **Go [PR #322](https://github.com/buger/jsonparser/tree/4e0026d6818b0cdbe6f0706aeba6257fd1f3eb0e)** | **398** | **1.90** | **10.93** | **58.69** |
| GJSON v1.19.0, `GetBytes` | 590 | 3.30 | 34.26 | 231.51 |
| easyjson, corrected benchmark adapter | 484 | 4.06 | 50.22 | — |
| Sonic v1.15.2, `Unmarshal` | 737 | 4.09 | 61.37 | 65.53 |
| Go `encoding/json` | 2,098 | 15.56 | 195.66 | 722.14 |
| **Blood jsonparser, PR #322** | **309** | **2.63** | **15.04** | **18.76** |
| Blood `std.json.Pull` | 540 | 5.26 | 28.03 | 55.90 |
| Native C++ simdjson v5.6.1 On-Demand | 80 | 0.49 | 7.53 | 30.82 |

![Time to select the same 92 values, by release and implementation](ten-years.svg)

The March 2016 source and the first tagged release are four years apart.
We compiled each checkout with the same modern compiler and left the
parser sources intact. The [Go workload](paths.go.in) uses direct paths
and array iteration throughout. The [legacy adapter](legacy.go.in) gets
the array first, adapts the callback and recognizes the old empty slice
with JSON null type. `GetNumber` used floating point. The benchmark values
fit exactly and the adapter checks the conversion. For raw array elements
it uses `strconv.ParseFloat`, as the old helper did. The [later adapter](modern.go.in)
uses `GetInt` and `ParseInt`. No single-pass API was backported to 2016.

### What the queries return

The runner compares the actual [fixture literals](../benchmark.go)
byte for byte in all six checkouts before timing.

| Input | Requested result |
|---|---|
| 189-byte log | `uuid` and `ua` strings, `tz` and `st` integers |
| 2,329-byte profile | Full name, GitHub follower count, top-level `company` and every avatar URL (one here) |
| 28,123-byte Discourse response | 32 usernames, 30 numeric topic IDs and 30 slugs, in array order |
| 26,891-byte array | Convert and add every integer from 0 through 5,599. The result is 15,677,200. |

The driver feeds every selected byte and integer into the [same rolling
checksum](main.go.in). Strings in these selected fields have no JSON
escapes. There is a separator after each string. A null contributes
the literal `null`. The integer control returns a sum. Each executable
reports one result and the accumulated result of all timed iterations.
Both have to agree with [Python's independent reference](../../blood/compare.py).
Matching these valid inputs says nothing about error handling on other data.

**Three results are deliberately excluded.**

- On March 20 the original [search](https://github.com/buger/jsonparser/blob/faf14254f6280583071671db199ed1c696488021/parser.go#L128-L162)
  found `person.github.company`, which is `"Granify"`, before the requested
  top-level `company`, which is `null`. The archived benchmark ignored
  the returned value. The driver checks the specific wrong checksum.
- The March 22 change made that profile query pass. Looking up
  `topics.topics` on the large document returned a missing-path error.
  The runner checks for that error separately.
- Our [archived easyjson decoder](https://github.com/buger/jsonparser/blob/v1.6.1/benchmark/benchmark_easyjson.go#L469-L488)
  expected `full_name`. The fixture contains `fullName`. The runner
  reproduces the empty name and times a copy with the spelling corrected.
  This was a problem in our benchmark adapter. The archived package has
  no generated decoder for the standalone integer array.

### Which costs count?

The [Go competitors](peers.go.in) use the [anniversary module versions](https://github.com/buger/jsonparser/blob/v1.6.1/benchmark/go.mod),
including easyjson at `1ea4449da983`. GJSON reads byte slices and returns
owned results. Go jsonparser can borrow them. Sonic and `encoding/json`
decode into fresh plain structs, or fresh integer slices for the sum.
The generated easyjson code uses the benchmark's other payload types.
The drivers exclude ffjson methods.

Both Blood programs use Blood 0.0.27 with `--release --opt 3 --lto full`.
One runs the shipped strict parser. The other uses the [Pull adapter](../../blood/pull_tests.blood)
to answer the same path queries with the standard library. The sum calls
Pull's `read_i64` for each item. The [C++ program](ondemand.cpp.in)
uses a forward cursor in source order and feeds results into the checksum
in the agreed order. It reuses parser storage, a vector of URL views and
two already padded inputs. Apple Clang 21.0.0 compiled it with C++20,
`-O3 -DNDEBUG -march=native`. MinIO's Go port is a different implementation.
Its [earlier x86-64 numbers](../../blood/SIMD.md#native-amd64-on-miso)
come from a different machine and are excluded here.

Each program warms up once, then the starting position rotates by one
every round. Each implementation occupies every position once, giving 13
rounds for small and 12 for each other workload. The timer includes parsing,
selection, conversion, result consumption and any per-query allocations.
Reading the file, preparing the two alternating input copies, first-use
setup and process startup are outside the timer. Validation, ownership,
order of access and materialization differ. These timings describe the cost of answering the queries. They do not
establish that each parser validates an entire document.

The host had other work running. In particular, integer timings varied.
For paired changes we compute `new_time / old_time - 1` within each round
and take the median. These differ from ratios of the displayed medians.
On the large query PR #322 took less time in all 12 rounds against the
2016 launch, v1.6.1, v1.8.0, GJSON and Blood jsonparser. On the integer
sum, Blood jsonparser took less time than the Go PR in all 12 rounds.

![Comparing extraction and integer conversion at similar input sizes](two-workloads.svg)

### When the input is already a string

The [GJSON v1.19.0 byte adapter](https://github.com/tidwall/gjson/blob/v1.19.0/gjson.go#L3302-L3344)
views the input as a string for lookup and copies the selected results.
A caller that already owns a string can use `Get`. We measured both in a
[separate run](strings.txt) against the same Go PR and Sonic v1.16.0's
`ast.NewSearcher` with its default validation. String preparation was
outside the timer. A fresh search started on each query.

| Workload | GJSON bytes → string, allocations/op | GJSON string vs bytes, time | Go PR vs GJSON string, time | Go PR vs Sonic search, time |
|---|---:|---:|---:|---:|
| Log | 3 → 0 | −15.3% | −19.1% | −60.8% |
| Profile | 4 → 0 | −7.6% | −38.7% | −35.3% |
| Users and topics | 2 → 0 | −5.8% | −65.8% | −88.1% |

Go jsonparser and GJSON on strings both measured 0 B/op across all
three queries. GJSON on bytes allocated 64, 168 and 28,672 B/op.
The machine was busier here, so these are comparisons within this run
only. The time changes are medians of 12 paired rounds. In particular
the GJSON string API won only seven of 12 pairs against its byte API
on the profile. A separate 200-iteration allocation check reused the
same queries.

## Replaying the anniversary benchmarks

The [first README table](https://github.com/buger/jsonparser/blob/cb845b93bb86e4ff07130603ee70763e9f65845c/README.md#benchmarks)
reported 714, 11,442 and 193,601 for the three jsonparser queries in
March 2016. The launch medium result has the scope problem described above.
The original medium benchmark fetched `person` up front. The checked
comparison starts all paths at the root. The old numbers provide historical
context only.

The first numeric column below reproduces the [v1.6.1 README](https://github.com/buger/jsonparser/blob/v1.6.1/README.md#benchmarks).
The two middle columns rerun the unchanged Go benchmark functions from
each revision. The final column compares only those two reruns, using
median paired changes. All times here are **ns/op**.

| Go benchmark | Published July 2026 | v1.6.1 rerun | PR #322 rerun | Paired change |
|---|---:|---:|---:|---:|
| Small, direct paths | 339 | 471.7 | 375.2 | −21.3% |
| Small, `EachKey` | 227 | 314.9 | 300.0 | −4.3% |
| Small, `ObjectEach` into a struct | 205 | 289.0 | 225.2 | −22.1% |
| Medium, direct paths | 3,141 | 4,357 | 1,791 | −58.7% |
| Medium, `EachKey` | 1,657 | 2,314 | 2,088 | −9.4% |
| Large, paths and array traversal | 20,114 | 28,591 | 9,841 | −65.1% |

The PR used less time in nine of nine pairs in every row. The two small
`ObjectEach` runs allocated 64 B in two allocations per operation. The
other five rows reported zero allocations for both builds. In July the
nearest other libraries were easyjson on small (237 ns) and GJSON on
medium (2,241 ns) and large (22,756 ns). The best jsonparser method
changed on medium. In the rerun direct paths took 1,791 ns versus 2,088 ns
for `EachKey`.

The July results were five-run medians. Our [replay](replay.py) alternates
the two revisions for nine rounds after a discarded warmup, using
`go test -cpu=1 -benchmem` with an 80 ms target. It runs the competitor
controls after each pair. [All samples](replay.txt) include the old invalid
easyjson medium result. The original functions often discard values, so
keep these times separate from the result-checked table.

## Reproduce

Run from a full Git checkout with the listed commits available. Use Python
3, Go 1.26.3 and Blood 0.0.27. The launch parser's disabled debug code
imports `goterm`. Only its temporary module adds `goterm` v1.0.4.

```sh
python3 -B benchmark/history/replay.py
python3 -B benchmark/history/strings.py
python3 -B benchmark/history/run.py --simdjson /path/to/simdjson/singleheader
```

The third command verifies the [v5.6.1 single-header sources](https://github.com/simdjson/simdjson/tree/v5.6.1/singleheader)
by SHA-256. Omit `--simdjson` to run without the C++ column. Use `--quick`
to check outputs without collecting publishable timings.

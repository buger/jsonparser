# Ten years of jsonparser on the same three documents

The [July 2026 anniversary post](https://blog.reqproof.com/p/celebrating-ten-years-of-jsonparser)
compared several APIs and reported the quickest jsonparser method for
each workload. We ran the first two experiments on an Apple M4 Max
(macOS arm64, Go 1.26.3, `GOMAXPROCS=1`). The third also uses Linux x86-64.
The fourth revisits the Mac with a newer Go release.

1. [Check the selected values](#the-same-results-on-the-same-machine) across old and new implementations. This includes Blood and native C++.
2. [Replay the Go benchmarks](#replaying-the-anniversary-benchmarks) exactly as written to see what changed since the article. Many of those functions discard results.
3. [Change Go versions and machines](#what-did-go-and-the-machine-change) with the parser held fixed, then measure what the parser contributed.
4. [Upgrade to Go 1.27.5](#go-1275-on-the-m4-max) and isolate the effect of the new standard library JSON decoder.

## The same results on the same machine

Each cell is the median time to answer one query on a hot input, including
a checksum over the requested results. **Lower is better.** The first
column uses nanoseconds. All others use microseconds. The fourth workload
is a new control. See [all samples and paired changes](results/checked.txt).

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

![Time to select the same 92 values, by release and implementation](charts/ten-years.svg)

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
Both have to agree with [Python's independent reference](../blood/compare.py).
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
Its [earlier x86-64 numbers](../blood/SIMD.md#native-amd64-on-miso)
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

![Comparing extraction and integer conversion at similar input sizes](charts/two-workloads.svg)

### When the input is already a string

The [GJSON v1.19.0 byte adapter](https://github.com/tidwall/gjson/blob/v1.19.0/gjson.go#L3302-L3344)
views the input as a string for lookup and copies the selected results.
A caller that already owns a string can use `Get`. We measured both in a
[separate run](results/strings.txt) against the same Go PR and Sonic v1.16.0's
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

## What did Go and the machine change?

The [first README](https://github.com/buger/jsonparser/blob/cb845b93bb86e4ff07130603ee70763e9f65845c/README.md#benchmarks)
gives times and allocations. It leaves out the CPU and OS. The
[Dockerfile](https://github.com/buger/jsonparser/blob/faf14254f6280583071671db199ed1c696488021/Dockerfile#L1)
and [a comment from that week](https://github.com/buger/jsonparser/pull/24#issuecomment-201993148)
both say Go 1.6. [Go 1.6.1 came out in April](https://go.dev/doc/devel/release#go1.6).
The [March 24 change](https://github.com/buger/jsonparser/commit/f2c2b8b2735d22420811aa89a96701839920b79a)
mentions a Linode 1024 and replaces all three numbers. We can't assign that
machine to the March 20 results.

### The same source under two Go toolchains

Go 1.6 predates [native Go on Apple silicon](https://go.dev/doc/go1.16).
We ran it alongside Go 1.26.3 on one virtual CPU of an AMD EPYC 7R13
Linux VM. We also repeated the modern builds on the M4 Max. Here are the
medians from the [x86-64](results/toolchains-x86.txt) and [arm64](results/toolchains-m4.txt)
runs of this separate control. Both check every result. The launch
parser fails the profile query, so we omitted that query from the checked runs.

| Parser | Go | AMD log, ns | AMD users and topics, µs | M4 log, ns | M4 users and topics, µs |
|---|---|---:|---:|---:|---:|
| March 20, 2016 | 1.6 | 425 | 64.14 | — | — |
| March 20, 2016 | 1.26.3 | 262 | 48.68 | 203 | 58.94 |
| v1.6.1, anniversary | 1.26.3 | 688 | 37.43 | 499 | 30.10 |
| PR #322 | 1.26.3 | 574 | 15.03 | 395 | 10.90 |
| `encoding/json` into structs | 1.6 | 4,245 | 641.78 | — | — |
| `encoding/json` into structs | 1.26.3 | 2,654 | 235.16 | 1,945 | 193.53 |

![Changing Go and then changing jsonparser on one AMD VM](charts/go-toolchain.svg)

On the **same AMD VM**, the checked large query shows two effects, using
ratios of medians.

1. **Change Go alone.** The unmodified launch source took 24.1% less time
   (1.32× throughput). For the small log it took 38.4% less time. This
   includes the compiler, runtime and standard library. Typed
   `encoding/json` itself gained 2.73× on the large input.
2. **Keep Go 1.26.3 and change jsonparser.** The PR took 69.1% less time
   than the launch version (3.24× throughput) and 59.8% less than v1.6.1.
   This includes the API differences described above. The launch code
   still won the flat log.

Together the large-query changes gave 4.27× throughput on this VM. The
two factors multiply. Both improvements held in 12 of 12 rounds. This
measures one upgrade sequence. We did not compile the modern PR on Go 1.6.

**Change environments.** Under Go 1.26.3 the PR's advantage over launch
was 3.24× on the AMD VM and 5.41× in this M4 retest. Even the direction
of the machine difference flipped between releases. The launch parser
took less time on AMD and the PR took less time on the M4. CPU, code
generation for each architecture, OS, load and virtualization can all
matter. These measurements cannot tell us how much the 2016 hardware
contributed. The larger comparison above is a different run on the M4,
with more competitors and a different build setup.

### Thirty allocations that went away

We also ran just the [original Go benchmark functions](https://github.com/buger/jsonparser/blob/faf14254f6280583071671db199ed1c696488021/benchmark/benchmark_large_payload_test.go#L17-L32)
with the original fixtures. These functions discard the answers. The
old profile benchmark fetches `person` once up front. The checked driver
starts each path at the root. Times are **ns/op**. Each rerun column
shows the median of eight samples.

| Original benchmark | Published March 20 | AMD, Go 1.6 | AMD, Go 1.26.3 | M4, Go 1.26.3 | AMD allocs/op, old → new Go |
|---|---:|---:|---:|---:|---:|
| Log | 714 | 331 | 213.2 | 171.95 | 2 → 0 |
| Profile, wrong company | 11,442 | 4,089.5 | 3,562.5 | 3,788 | 2 → 1 |
| Users and topics | 193,601 | 54,719 | 46,852.5 | 56,145 | 32 → 2 |

On the large input the same source and Go release took **54.72 µs** on
the VM versus the published **193.60 µs**. All three Go 1.6 allocation
counts and byte counts matched the README. We lack the original host,
build flags and run conditions, so this gap stays unassigned.

The [2016 `GetNumber`](https://github.com/buger/jsonparser/blob/faf14254f6280583071671db199ed1c696488021/parser.go#L253-L266)
called `strconv.ParseFloat(string(v), 64)`. Go 1.6 reported that
`string(v)` escaped to the heap. Go 1.26.3 reported that it did not.
The [allocation probe](allocations.go.in) collects the 30 topics once,
then reads all 30 IDs 1,000 times with each method. [Raw results](results/allocations.txt)
show zero allocations per pass for `Get` on either toolchain. `GetNumber`
went from 30 to zero, accounting for the entire 32 → 2 difference.
This identifies the allocation change. We have no breakdown of how
much of the time change came from it.

## Replaying the anniversary benchmarks

Both the anniversary post and this rerun used Go 1.26.3 on an M4 Max.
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
controls after each pair. [All samples](results/replay.txt) include the old invalid
easyjson medium result. The original functions often discard values, so
keep these times separate from the result-checked table.

## Go 1.27.5 on the M4 Max

What happens if you keep the PR source and only upgrade Go? We rebuilt
the same checkouts under Go 1.26.3 and [Go 1.27.5](https://go.dev/dl/#go1.27.5).
Each row uses fresh runs of both versions. The last two columns compare
the versions **within each of 12 pairs**, reversing their order each round.
The change is the median percentage change in time. Negative means faster.

| Checked PR #322 workload | Go 1.26.3 | Go 1.27.5 | Paired change | Go 1.27.5 faster |
|---|---:|---:|---:|---:|
| Log | 398 ns | 406 ns | +2.0% | 2/12 |
| Profile | 1.852 µs | 1.855 µs | +0.3% | 4/12 |
| Users and topics | 10.95 µs | 10.85 µs | −1.0% | 10/12 |
| Sum 5,600 integers | 44.24 µs | 44.22 µs | +0.7% | 5/12 |

The two PR builds were close. The small query usually got a little slower
and the large query a little faster. Both builds summed the integers in about 44 µs
in this run. Comparing the new build with the earlier 58.69 µs result
would have overstated the benefit of upgrading Go. The median paired
change can have a different sign from the change in medians. The
[raw samples](results/go127.txt) include the original six Go benchmarks too.
Those timings were noisier. Allocation medians were unchanged, at zero
for the direct and `EachKey` benchmarks and 64 B in two allocations for
`ObjectEach` into a struct.

Here are the **Go 1.27.5** results alongside the other binaries timed in
the same rounds. The query and API differences above still apply.

| Implementation | Log, ns | Profile, µs | Users and topics, µs | Sum, µs |
|---|---:|---:|---:|---:|
| Go launch | 206 | wrong company | 59.24 | 240.80 |
| Go v1.6.1 | 504 | 4.48 | 30.58 | 93.48 |
| Go v1.8.0 | 442 | 3.02 | 19.91 | 138.37 |
| **Go PR #322** | **406** | **1.86** | **10.85** | **44.22** |
| GJSON `GetBytes` | 562 | 3.05 | 31.84 | 190.36 |
| easyjson, corrected adapter | 447 | 3.83 | 48.64 | — |
| Go `encoding/json` | 1,139 | 6.83 | 116.88 | 204.20 |
| Blood jsonparser | 305 | 2.49 | 15.01 | 13.22 |
| Blood `std.json.Pull` | 534 | 5.01 | 28.05 | 41.16 |
| C++ simdjson On-Demand | 80 | 0.49 | 7.60 | 23.42 |

We omitted Sonic because the pinned v1.15.2 selects
[its standard library fallback](https://github.com/bytedance/sonic/blob/v1.15.2/compat.go)
on Go 1.27. The log records the files selected by `go list` on each build.

### Why the standard library gained more

On the large query `encoding/json.Unmarshal` went from 187.62 to
116.88 µs. The PR's throughput relative to that baseline went from 17.1×
to 10.8×. The standard library fills fresh structs while jsonparser
selects individual values. Both answer the same query.

[Go 1.27 routes the original API through the v2 implementation](https://go.dev/doc/go1.27#jsonv2).
We repeated the standard library measurements on **Go 1.27.5 only**,
changing the build setting to `GOEXPERIMENT=nojsonv2` for one binary.
We checked the selected decoder files and kept the same calls, types
and checksum. The default won all 12 pairs on each input.

| `encoding/json` query | Old implementation | Default | Paired time change |
|---|---:|---:|---:|
| Log | 2,234 ns | 1,374 ns | −40.7% |
| Profile | 16.71 µs | 8.06 µs | −52.0% |
| Users and topics | 210.22 µs | 129.63 µs | −38.5% |
| Sum 5,600 integers | 567.93 µs | 246.48 µs | −56.4% |

Use [this run's samples](results/jsonv2.txt) for the backend comparison. Host
load changed between runs. [The runner](upgrade.py) uses `GOMAXPROCS=1`,
rotates the first parser each round and runs both builds of each Go
parser consecutively. It uses the same iteration counts as `run.py`
except for `encoding/json`, which runs one fifth as many iterations.
The original `go test` benchmarks use an 80 ms target. All timings
exclude warmup.

```sh
python3 -B benchmark/history/upgrade.py --simdjson /path/to/simdjson/singleheader
python3 -B benchmark/history/upgrade.py --stdlib
```

The first command uses Blood 0.0.27. Omit `--simdjson` to skip C++.
The second needs only Python and Go. Both select Go via `GOTOOLCHAIN`
in child processes and leave the installed default alone.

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

### Reproduce the toolchain comparison

Use the [official Go archives](https://go.dev/dl/) for Linux amd64,
extracted into separate GOROOTs. We verified SHA-256 against the
[Go release manifest](https://go.dev/dl/?mode=json&include=all).

| Go archive | SHA-256 |
|---|---|
| `go1.6.linux-amd64.tar.gz` | `5470eac05d273c74ff8bac7bef5bad0b5abbd1c4052efbdbc8db45332e836b0b` |
| `go1.26.3.linux-amd64.tar.gz` | `2b2cfc7148493da5e73981bffbf3353af381d5f93e789c82c79aff64962eb556` |

[The script](toolchains.py) builds isolated GOPATH trees because Go 1.6
predates modules. It pins the [March 21 goterm source](https://github.com/buger/goterm/commit/45c1d39fe6b92d222144a46a24b526a452082f0f)
that provides the launch parser's debug helper. It uses `ioutil.ReadFile`
and `interface{}` in the drivers for compatibility. The parser files are
unchanged. The 2016 Go test binary includes only the three jsonparser
benchmarks, their empty helper and their original fixture file.

```sh
work=$(mktemp -d)
curl -fsSL https://codeload.github.com/buger/goterm/tar.gz/45c1d39fe6b92d222144a46a24b526a452082f0f -o "$work/goterm.tgz"
python3 -B benchmark/history/toolchains.py prepare "$work/case" "$work/goterm.tgz"
cd "$work/case"
# Replace these with your Go roots and select an available virtual CPU.
old=/opt/go1.6
new=/opt/go1.26.3
taskset -c 2 python3 -B toolchains.py run "$new" --legacy "$old"

export GOPATH="$PWD/launch" GO111MODULE=off CGO_ENABLED=0 GOMAXPROCS=1
for GOROOT in "$old" "$new"; do
    export GOROOT
    "$GOROOT/bin/go" version
    "$GOROOT/bin/go" build -gcflags=-m github.com/buger/jsonparser 2>&1 | grep 'parser.go:264'
    "$GOROOT/bin/go" run probe.go large.json
done
```

The prepared directory is portable. On the M4 we ran
`python3 -B toolchains.py run "$(go env GOROOT)"` with Go 1.26.3.
Use Python 3.9 or newer. Each checked run rotates the starting program
over 12 rounds after warmup. Each round runs 140,000 small queries and
1,400 large ones per parser, one fifth as many for the slower
`encoding/json` control. The unchecked benchmark alternates the two Go
versions over eight rounds after warmup with a 100 ms target.

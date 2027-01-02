# jsonparser benchmarks

[Ten years of jsonparser](history/README.md) compares the March 2016
release, the anniversary version and PR #322 on the same inputs. It also
includes GJSON, easyjson, Sonic, Go's standard library, Blood and C++
simdjson. The historical Go benchmarks and the result-checked queries
are reported separately.

## Find an experiment

| Topic | Method and results |
| --- | --- |
| Go lookups and edits | [v1.8.0 comparison](#comparing-the-scanner-changes-with-v180) · [Read plans](PLANS.md) · [Streaming and wildcard edits](REUSE.md) |
| Scanning and iteration | [Integer arrays](#integer-arrays) · [SIMD and portable code](blood/SIMD.md) |
| Pure C | [Cursor, learned layouts, integer batches, simdjson and yyjson](c/README.md) · [Timings](c/results/m4-layouts.txt) · [First run](c/results/m4.txt) |
| Blood and the official parser | [Workloads and commands](blood/README.md) · [Blood website benchmarks](blood/UPSTREAM.md) |
| Historical comparisons | [Releases, competitors and Go toolchains](history/README.md) · [Charts](history/charts/) |
| Migration notes | [Blog draft](notes/JOURNEY.md) · [Codex field notes and retries](notes/CODEX-NOTES.md) |

The raw measurements live next to the corresponding reports in
[results/](results/), [blood/results/](blood/results/) and
[history/results/](history/results/). They retain the original commands
and filenames. Use the commands in the guides for the current checkout.

## Integer arrays

This follow-up compares [v1.8.0](https://github.com/buger/jsonparser/releases/tag/v1.8.0),
the [earlier PR](https://github.com/buger/jsonparser/tree/6cad271961ff7e4487e6a2f2f2af45709e316206)
and the [integer scanner](https://github.com/buger/jsonparser/tree/ee8519214eb0ce649c615e2c68de973fb7f686e6).
The array contains the integers 0 through 5,599, occupies 26,891 bytes
and sums to 15,677,200. The [Go benchmarks](../scan_benchmark_test.go)
use the same inputs in all three builds. The [scanner notes](blood/SIMD.md#validating-batches-of-integers-in-go)
describe which operations can consume many values at once.

Times are **median ns/op** on an Apple M4 Max, macOS arm64, Go 1.26.3,
one logical CPU. Each case ran back to back on all three builds for
12 rounds, 60 ms per benchmark. We shuffled workload order with seed 42
and cycled through the six build orders twice. **Paired change** is the
median of each round's time change from 6cad271 to ee85192. **Faster in**
counts rounds with less time than 6cad271. Different machine load across
rounds means the change can differ from dividing the two column medians.
Median allocations and bytes allocated stayed the same. See the
[raw samples](results/integer-samples.txt).

| Workload | v1.8.0 | 6cad271 | ee85192 | Paired change | Faster in |
|---|---:|---:|---:|---:|---:|
| Count 5,600 integers | 218,216.5 | 75,593 | 12,719 | -81.7% | 12/12 |
| ArrayEach, add raw lengths | 192,185 | 103,882.5 | 23,681 | -75.9% | 11/12 |
| ArrayEachErr, count | 201,847.5 | 96,016.5 | 23,387.5 | -76.6% | 12/12 |
| ArrayEach and ParseInt, sum | 276,638 | 155,924 | 78,399.5 | -53.9% | 11/12 |
| GetInt at index 5,599 | 195,757 | 107,438.5 | 33,495.5 | -70.4% | 12/12 |
| Reader ArrayEach, add raw lengths | 434,453 | 309,858 | 48,337.5 | -86.2% | 12/12 |
| Reader Get at index 5,599 | 198,670 | 167,592 | 37,632.5 | -81.0% | 12/12 |
| Set after array | 199,534 | 102,085 | 18,107 | -81.4% | 12/12 |
| Append to array | 184,288 | 107,943.5 | 22,302.5 | -77.8% | 12/12 |

### Other inputs and operations

The first seven rows count callbacks with ArrayEach. The remaining rows
include operations that skip the array structurally. In the compact
integer rows every value is visited. Spaces, signs, decimal points and
mixed types send a block to the ordinary parser. Each of the decimal,
signed and whitespace controls won six of twelve pairs. The largest
paired slowdown was 1.3% on the small-object count. Membership in a
fast path matters more here than the overall document size.

| Workload | v1.8.0 | 6cad271 | ee85192 | Paired change | Faster in |
|---|---:|---:|---:|---:|---:|
| 8 two-digit integers | 321.65 | 159.65 | 144.85 | -6.2% | 8/12 |
| 5,600 single digits | 145,309.5 | 90,847.5 | 17,961 | -76.5% | 12/12 |
| 1,280 twenty-digit integers | 86,566.5 | 38,171.5 | 13,946.5 | -62.3% | 12/12 |
| Decimals | 204,238 | 101,612.5 | 105,977.5 | -1.3% | 6/12 |
| Negative integers | 197,857 | 109,567 | 108,266 | -0.3% | 6/12 |
| Space before each integer | 180,739.5 | 105,594 | 114,167.5 | -0.2% | 6/12 |
| Strings, numbers, nulls and booleans | 159,673 | 123,763 | 117,058.5 | -9.8% | 9/12 |
| Count two entries, one nested | 62,865.5 | 6,380 | 5,504 | -0.9% | 7/12 |
| Count 1,000 tiny objects | 22,902 | 21,001 | 21,411.5 | +1.3% | 4/12 |
| Count object members | 65,925.5 | 4,937 | 5,752 | -3.8% | 8/12 |
| Delete before array | 30,460.5 | 14,095.5 | 13,183.5 | -3.0% | 6/12 |
| Reader past array | 134,269 | 14,604 | 16,532 | -6.8% | 8/12 |
| Reader past string | 141,232.5 | 19,402 | 17,772.5 | -13.7% | 8/12 |

### Portable Go and NEON

Both builds here use ee85192. The portable build uses `-tags purego`.
The default build uses NEON. This is a separate comparison, eight rounds
in alternating order, 60 ms per benchmark. The paired change uses the
portable build as the baseline. Both builds use the new batching logic.

| Workload | purego | ee85192 | Paired change | Faster in |
|---|---:|---:|---:|---:|
| Count 5,600 integers | 24,378 | 13,751.5 | -47.3% | 7/8 |
| ArrayEach, add raw lengths | 36,819 | 25,247 | -26.9% | 7/8 |
| ArrayEachErr, count | 41,885 | 27,472 | -40.0% | 6/8 |
| ArrayEach and ParseInt, sum | 103,446.5 | 76,576.5 | -21.7% | 7/8 |
| Reader ArrayEach, add raw lengths | 61,260.5 | 57,743 | -14.9% | 5/8 |
| Reader Get at index 5,599 | 53,977.5 | 23,549 | -50.6% | 7/8 |
| Set after array | 30,470.5 | 14,695 | -53.1% | 8/8 |
| Append to array | 33,742.5 | 22,701 | -33.7% | 7/8 |

To reproduce, use a clean tree per revision and copy
`scan_benchmark_test.go` from ee85192 into each. Build each binary once.
For each workload run the same named benchmark on all builds before
moving to the next. For example, to measure counting, run the following
from each tree.

```sh
go test -c -o scans.test .
./scans.test -test.run '^$' -test.cpu 1 -test.benchmem -test.benchtime 60ms -test.bench '^BenchmarkSharedScans$/^length-numbers$'
```

### Comparing with Blood on the same array

**Blood now wins the integer sum.** The [updated port](https://github.com/buger/jsonparser/tree/e5ec6cb74b45ac26800b4c0fc2fecea141c1ece6/blood)
keeps the validated comma positions between calls to `next()`.
It still yields a borrowed slice for every element, and the caller
still uses `parse_int`. The [scanner notes](blood/SIMD.md#returning-integer-boundaries-to-blood)
explain the signed, comma-space and short-input paths.

The [driver](blood/simd_compare.py) built Go, the previous Blood
implementation at `a6394e2`, the new one and `std.json.Pull`.
All programs checked the same answers against Python. These are
**median µs per document** over 12 rotating rounds after a warm-up.
The host was an M4 Max on macOS arm64, Go 1.26.3 with `GOMAXPROCS=1`
and Blood 0.0.27 release, opt 3 and full LTO. The first five rows
use identical input bytes. Go checks less grammar for the root span.
Pull uses `read_i64` for sums and skips values to count or locate them.

| Work per document | Go | Previous Blood | New Blood | std.json.Pull |
|---|---:|---:|---:|---:|
| Root span, 26,891 bytes | 2.63 | 2.82 | 2.82 | 34.57 |
| Add token widths, 21,290 bytes | 18.40 | 44.63 | 8.71 | 49.36 |
| Add integers, 15,677,200 | 40.23 | 56.33 | 13.92 | 39.14 |
| Count 5,600 elements | 7.30 | 42.94 | 4.34 | 44.19 |
| Read integer at index 5,599 | 18.39 | 28.71 | 3.92 | 45.08 |
| Sum ten integers, 0–9 | 0.128 | 0.092 | 0.040 | 0.043 |
| Sum 5,600 single digits | 30.15 | 47.41 | 12.67 | 19.02 |
| Sum 5,600 mixed widths | 48.74 | 65.48 | 16.71 | 39.98 |
| Sum −2,800 through 2,799 | 81.93 | 58.07 | 14.51 | 36.85 |
| Sum 0–5,599 with a space after each comma | 120.26 | 81.43 | 20.60 | 51.48 |
| Add widths of 3,000 `1.25` tokens | 47.34 | 32.78 | 36.57 | 49.35 |
| Four fields, 189 bytes | 1.05 | 0.65 | 0.62 | 1.25 |
| Nested fields and avatars, 2,329 bytes | 3.24 | 4.26 | 4.32 | 7.87 |
| Users and topics, 28,123 bytes | 21.48 | 27.89 | 32.40 | 52.79 |

The new Blood loop beat all three other programs in 12/12 rounds
for the compact array's widths, sum, count and indexed read. Dividing
medians, the sum was 4.05× as fast as the previous Blood code, 2.89×
as fast as Go and 2.81× as fast as Pull. Go still won the root span
and the larger two object workloads. These are single-machine results.

Machine load rose during the later rows. Compare programs within each
row. A second 12-round run on a subset confirmed the gains for integer
sums and widths. Decimal token widths changed direction, from 32.78 to
36.57 µs in the first run and 40.63 to 36.60 µs in the repeat. The
large object median rose in both runs, by 16% and 6% respectively.
Treat that as a possible regression. The [raw samples](blood/results/iteration-samples.txt)
include both runs and their spread.

Run `GOMAXPROCS=1 python3 -B benchmark/blood/simd_compare.py --iteration` from the
repository root with `a6394e2` in local Git history. For just the
[three original questions](blood/UPSTREAM.md#one-array-three-answers)
at the current checkout, run `GOMAXPROCS=1 python3 -B benchmark/blood/compare.py --arrays`.

#### Before Blood adopted integer batches

A separate run of the [cross-language driver](blood/compare.py)
kept all 26,891 bytes identical and checked every result against Python.
The table gives **µs per document** as medians over 12 rounds on the same M4 Max
with Go 1.26.3, GOMAXPROCS=1, Blood 0.0.27 release, opt 3 and full LTO.
The programs ran in rotating order. Machine load was high and varied
considerably in this separate run. Use the table for broad differences
within a row. The times include each API's work.
Both Blood parsers check more grammar than Go on the first row.

| Result | Go 6cad271 | Go ee85192 | Blood port | std.json.Pull |
|---|---:|---:|---:|---:|
| Root span | 4.92 | 4.72 | 4.82 | 94.98 |
| Sum of token widths, 21,290 | 153.23 | 35.94 | 108.32 | 109.43 |
| Sum of integers, 15,677,200 | 198.70 | 86.62 | 113.88 | 72.34 |

Go can now reuse the positions of validated commas to deliver slices.
Converting a slice to an integer still requires a second look at the digits.
Pull's `read_i64` converts directly. Its median was the lowest for the sum,
with some overlap across samples. See the [raw timings](results/integer-samples.txt)
for both Go revisions. Run `GOMAXPROCS=1 python3 -B benchmark/blood/compare.py --arrays`
for the current Go checkout and both Blood implementations.

## Other performance PRs

[The follow-up comparison](REUSE.md) includes both original commits,
the fixes for the two examples below, and the results of extending the
same ideas to Go and Blood. The following measurements are from the
initial review, before that integration.

I applied each contributor's patch separately to an archive of `a6394e2`.
They address independent Go costs. Neither patch is included in the
integer batch changes. These are exploratory medians on an M4 Max with
Go 1.26.3 and `GOMAXPROCS=1`, five alternating runs of five operations
per version. Each contributor's added regression test failed on the
unpatched branch and passed with their patch. Each patch independently
passed `go test ./...` on a fresh copy of this branch.

| Change | Operation | Before → patched, µs | Allocations/op |
|---|---|---:|---:|
| [#323](https://github.com/buger/jsonparser/pull/323) by xiex16070-jpg, `4873f65` | Skip 1 MiB, 1 KiB window | 277.9 → 163.1 | 1,027 → 3 |
| #323 | Same skip, 64 KiB window | 219.3 → 147.8 | 19 → 3 |
| [#319](https://github.com/buger/jsonparser/pull/319) by danish293, `2ddb184` | Update 32 IDs | 42.45 → 7.77 | 67 → 37 |
| #319 | Update 256 IDs | 2,704 → 54.0 | 671 → 261 |

**Initial reader experiment.** The contributor's `BenchmarkReaderParserSkippedValue`
skips a large string and checks that `GetString("target")` returns
`"found"`. Retaining the initial read window costs one slice header
and keeps that window alive. With 1 KiB windows it reduced allocation
volume from about 1 MiB to 1 KiB. Retaining part of a token across reads
still requires separate handling. In a streaming sum of 8,192 one-digit
integers, both versions allocated 18 times. Blood's feed API already
borrows the caller's chunk.

**Initial wildcard experiment.** The local benchmark used
`{"items":[{"id":0},…]}`, called `SetWildcard` with `1` at
`items.[*].id` and compared every output byte. At 256 elements, the
patch cut allocation volume from 692,556 to 6,905 B/op. The previous
Go loop repeatedly located an index and copied the enclosing array.
Blood already writes disjoint spans into a single output.

Two cases needed extra handling. The original patch returned invalid
bytes with a nil error. Both calls again return `MalformedArrayError`
in the integrated version. The Go API already accepts some
malformed inputs, so these witnesses describe specific changed outcomes.

| Document | Path | Replacement | Patched output |
|---|---|---|---|
| `[{"x":0{}},{}]` | `[*].x` | `1` | `[{"x":1}},{"x":1}]` |
| `[0,0,0]` | `[*]` | `}` | `[},},}]` |

## Comparing the scanner changes with v1.8.0

The [12-round follow-up](results/v1.8-vs-6cad271.txt) preserves all 276
timing pairs from the comparison of v1.8.0 with `6cad271`. The tables
below report the earlier six-round run.

[Version 1.8.0](https://github.com/buger/jsonparser/releases/tag/v1.8.0)
(`a415de6`) is the last published Go release. Its production Go sources
match the PR base `cd57c9a`. The candidate libraries are at
[134406b](https://github.com/buger/jsonparser/tree/134406b06f270b8a22015ff6e3beef056f2655f3).
There was no released Blood package. The independent Blood baseline is
[2b7de06](https://github.com/buger/jsonparser/tree/2b7de063b276c6ff9abfcf00344b1ae28369f197/blood),
the PR snapshot before the SIMD experiments.

These timings refer to the measured snapshot. Later commits adjusted
Go verification and added an early rejection for containers of at least
64 KiB with no closing byte. The largest fixture in these tables is
41,020 bytes. Rebuilding can also change code layout, which affects small
queries even when the extra check never fires.

### Go benchmarks

The first 12 rows repeat the previous release's suite. The remaining
11 use [shared scanner benchmarks](../scan_benchmark_test.go) with a
26,891-byte array or a long string. All measurements were taken on an
Apple M4 Max, macOS arm64, Go 1.26.3. We built each binary once. The
two revisions ran in alternating order for six rounds, 180 ms per case,
one logical CPU. Negative changes mean less time per operation. Median
allocation counts and bytes allocated were the same for both versions.
[Samples for every round](results/v1.8-comparison.txt) include regressions.

| Workload | v1.8.0 ns/op | PR ns/op | Time change | B/op | Allocs/op |
|---|---:|---:|---:|---:|---:|
| Large array traversal | 24,205 | 14,036 | -42.0% | 0 | 0 |
| Medium lookup | 3,787 | 2,645.5 | -30.1% | 0 | 0 |
| Medium Delete ×3 | 6,583 | 6,085.5 | -7.6% | 9983 | 3 |
| Medium EachKey | 2,984.5 | 3,087 | +3.4% | 0 | 0 |
| Medium EachKey into struct | 3,229.5 | 3,553.5 | +10.0% | 272 | 9 |
| Medium ObjectEach into struct | 3,878.5 | 2,733.5 | -29.5% | 272 | 9 |
| Small Get and GetInt | 530.85 | 556.3 | +4.8% | 0 | 0 |
| Small EachKey | 375.3 | 452.9 | +20.7% | 0 | 0 |
| Small EachKey into struct | 507.9 | 552.9 | +8.9% | 64 | 2 |
| Small ObjectEach into struct | 317.45 | 330.75 | +4.2% | 64 | 2 |
| Small Set ×4 | 793.3 | 828.65 | +4.5% | 768 | 4 |
| Small Delete ×4 | 991.25 | 1,094 | +10.4% | 591 | 3 |
| Count 5,600 numbers | 146,788 | 48,888.5 | -66.7% | 0 | 0 |
| Count two elements, one nested | 38,290.5 | 3,390.5 | -91.1% | 0 | 0 |
| Count 1,000 tiny objects | 14,923 | 15,786 | +5.8% | 0 | 0 |
| Count object members | 41,009.5 | 3,604.5 | -91.2% | 0 | 0 |
| ArrayEach and sum lengths | 123,553.5 | 62,166.5 | -49.7% | 0 | 0 |
| ArrayEachErr | 111,026 | 60,047 | -45.9% | 0 | 0 |
| Set after array | 111,294 | 54,572 | -51.0% | 27264 | 1 |
| Delete before array | 17,551.5 | 6,241 | -64.4% | 27264 | 1 |
| Append to array | 126,498 | 57,106 | -54.9% | 27264 | 1 |
| Reader past array | 86,620.5 | 9,150.5 | -89.4% | 65584 | 2 |
| Reader past string | 101,523.5 | 8,812.5 | -91.3% | 65584 | 2 |

**Paired follow-up.** The first sweep was noisy. To shorten the gap between measurements we ran each original workload on the two binaries back to back, with 12 pairs, 85 ms per case, shuffled workload order (seed 42) and alternating revision order. The median within-pair change for large traversal was **−46.6%** (faster in 12/12 pairs). Small EachKey was **+2.0%** (faster in 4/12), versus +20.7% in the first sweep. Small Get and GetInt changed from +4.8% in the first sweep to −7.1% paired. The small-input results do not support a blanket speedup claim.

| Benchmark | Median paired time change | PR faster in |
|---|---:|---:|
| `Large` | -46.6% | 12/12 |
| `Medium` | -39.1% | 12/12 |
| `DeleteMedium` | -21.1% | 12/12 |
| `EachKeyManualMedium` | +1.7% | 5/12 |
| `EachKeyStructMedium` | -1.1% | 9/12 |
| `ObjectEachStructMedium` | -36.2% | 12/12 |
| `Small` | -7.1% | 11/12 |
| `EachKeyManualSmall` | +2.0% | 4/12 |
| `EachKeyStructSmall` | -0.6% | 8/12 |
| `ObjectEachStructSmall` | -4.1% | 12/12 |
| `SetSmall` | -7.1% | 11/12 |
| `DelSmall` | -4.1% | 10/12 |

For the paired check, run only the exact selected benchmark name in
each process and change the duration to `-test.benchtime=85ms`. The
paired column takes the median of the twelve PR/release ratios.

To reproduce, use two clean checkouts and copy the candidate's
`scan_benchmark_test.go` into the release checkout. The benchmark module
uses the local library through its `replace` directive. Its benchmark
sources are identical on both revisions. From each root, alternate runs
of the two corresponding executables. Use unique output paths per build.

```sh
(cd benchmark && go test -c -o ../payload.test .)
go test -c -o ./scans.test .
./payload.test -test.run '^$' -test.cpu=1 -test.benchmem -test.benchtime=180ms -test.bench '^BenchmarkJsonParser.*$'
./scans.test -test.run '^$' -test.cpu=1 -test.benchmem -test.benchtime=180ms -test.bench '^BenchmarkSharedScans$'
```

### Fixed-driver comparison across languages

These measurements use a separate harness. The programs return checksums
rather than filling the structs used by some of the Go benchmarks above.
Use each row for its own comparison. CPU load varied, especially on the
small fixture. We used Go 1.26.3 with GOMAXPROCS=1 and Blood 0.0.27 with
release, opt 3 and full LTO. Each runner warms up before 12 timed rounds
in rotating order. Numbers are median **ns/op**. The [raw samples](blood/results/release-samples.txt)
include input sizes, counts and every timed round.

| Workload | Go v1.8.0 | Go PR | Blood before SIMD | Blood PR | std.json.Pull |
|---|---:|---:|---:|---:|---:|
| Four lookups | 570.9 | 516.3 | 366.6 | 338.6 | 618.9 |
| ObjectEach / fields | 225.2 | 214.1 | 168.3 | 157.0 | 212.8 |
| Nested fields and avatars | 2,977.8 | 1,831.7 | 2,668.8 | 2,453.3 | 4,925.3 |
| Users and topics | 26,693.7 | 12,363.5 | 24,169.8 | 18,232.9 | 38,166.0 |
| Root span | 11,807.8 | 3,215.4 | 12,497.7 | 8,910.9 | 18,721.8 |
| Pretty root | 17,331.6 | 4,614.4 | 18,827.3 | 14,977.3 | 31,106.6 |
| Unicode root | 3,821.4 | 3,087.9 | 4,795.0 | 4,766.2 | 6,165.8 |
| Integer array span | 12,523.1 | 2,647.7 | 31,726.0 | 2,835.5 | 34,195.9 |
| Decimals root | 10,245.1 | 2,339.3 | 7,773.1 | 5,782.3 | 8,069.8 |
| Long strings root | 3,412.6 | 2,703.7 | 1,862.1 | 1,147.0 | 2,709.0 |
| Escaped strings root | 29,811.7 | 3,263.5 | 36,279.3 | 36,732.2 | 49,496.4 |
| Deep root | 606.2 | 594.1 | 343.5 | 341.5 | 587.5 |
| Add raw lengths | 107,362.3 | 60,422.1 | 43,386.0 | 45,486.7 | 49,796.9 |
| Sum integers | 131,422.1 | 84,341.4 | 60,319.8 | 56,909.2 | 40,315.9 |
| Set | 99.4 | 97.0 | 71.0 | 72.4 | — |
| Append | 186.4 | 168.6 | 138.9 | 138.2 | — |
| Delete | 142.7 | 138.9 | 112.0 | 108.6 | — |
| Multi-key iterator | 342.6 | 334.6 | 324.9 | 270.0 | — |

The first two rows read four fields from 189 bytes. The second uses
Go ObjectEach and Blood field iteration with early termination. Medium
and large queries fetch fields from 2,329 and 28,123 bytes respectively.
Rows from root span through deep root request a single raw value.
Go can return a balanced value without validating all nested grammar.
Both Blood readers check the values they consume.

The integer array span, raw lengths and sum use identical data. Only
the last row of those three converts integers. The edits hash the entire
output from the same 60-byte document. The last row compares Go EachKey
with Blood's general multi-key iterator. We omit Pull for the edit and
multi-key rows because the driver has no independent Pull implementation
of those operations.

Run `GOMAXPROCS=1 python3 -B benchmark/blood/simd_compare.py --release` from a
checkout containing both baseline commits. It uses `git archive` to build
the older code in temporary directories with the same benchmark programs.
The candidate is the current checkout. For the measured parser sources
and the exact driver, start from this PR and use a separate worktree.

```sh
dir=$(mktemp -d)
git worktree add --detach "$dir/candidate" 134406b
git archive 9a5b679 blood | tar -x -C "$dir/candidate"
(cd "$dir/candidate" && GOMAXPROCS=1 python3 -B blood/simd_compare.py --release)
git worktree remove --force "$dir/candidate"
rmdir "$dir"
```

[CPU-specific comparisons](blood/SIMD.md#following-the-scanner-through-the-library)
use a different starting point that already includes the vectorized
scanner. [The array experiment](blood/UPSTREAM.md#one-array-three-answers)
explains why the ranking changes when the caller needs integers.

## Lookups, iteration and edits in v1.8.0

Three deletions from the medium profile took about 22% less time than
in the previous draft (`56fc402`) in both runs. Compared with v1.7.0,
the change varied with machine load. Deletion still checks preceding
members and verifies that enclosing delimiters match.

We ran two sets of six rounds on an Apple M4 Max with macOS arm64,
Go 1.26.3 and one logical CPU. Times and allocation counts are medians
from the first set. The two change columns compare each set with its own
v1.7.0 baseline. Negative changes mean less time. The second set ran
under heavier load. Both medium struct benchmarks previously allocated
400 bytes in ten allocations. Other median allocation counts were unchanged.

| Payload and operation | v1.7.0 ns/op | v1.8.0 ns/op | Change | Change under load | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|---:|
| Small · `Get` and `GetInt` | 337.2 | 292.35 | −13.3% | −8.0% | 0 | 0 |
| Small · `EachKey` | 228.3 | 222.45 | −2.6% | +7.1% | 0 | 0 |
| Small · `EachKey` into struct | 283.1 | 281.2 | −0.7% | +1.1% | 64 | 2 |
| Small · `ObjectEach` into struct | 214.7 | 180 | −16.2% | −9.5% | 64 | 2 |
| Small · four `Set` calls | 488.15 | 423.25 | −13.3% | +8.3% | 768 | 4 |
| Small · four `Delete` calls | 786.15 | 534.45 | −32.0% | −24.4% | 591 | 3 |
| Medium · field lookup | 2,610 | 2,115.5 | −18.9% | −13.1% | 0 | 0 |
| Medium · `EachKey` | 1,631.5 | 1,479.5 | −9.3% | −9.8% | 0 | 0 |
| Medium · `EachKey` into struct | 1,956 | 1,806.5 | −7.6% | +1.6% | 272 | 9 |
| Medium · `ObjectEach` into struct | 2,541.5 | 2,019 | −20.6% | −20.8% | 272 | 9 |
| Medium · three `Delete` calls | 3,756.5 | 3,519.5 | −6.3% | +9.6% | 9,983 | 3 |
| Large · array traversal | 16,552.5 | 13,503 | −18.4% | −5.5% | 0 | 0 |

For the three medium deletions, the first set went from 4.50 µs in
`56fc402` to 3.52 µs. Under load the same comparison went from 8.42 µs
to 6.59 µs, versus 6.02 µs for v1.7.0. A separate check ran all three
versions in one process, randomizing their order for each batch of 800
iterations. After 60 warm-up batches, the median of 600 paired time
ratios showed a 21.4% reduction against `56fc402` and a 3.1% reduction
against v1.7.0. The results support a clear improvement over the draft.
The difference from v1.7.0 is small compared with the observed variation.

Each deletion benchmark resets the fixture once per iteration. The small
workload removes three fields and looks up one absent key (`stt`). The
large benchmark walks two arrays in a 28,123-byte document. These results
compare all changes since v1.7.0 and do not isolate the lookup table in #318.

We used the same benchmark files from [5d2086b](https://github.com/buger/jsonparser/commit/5d2086be73123ec3b35af1e13b95426684d0388c)
in separate checkouts of v1.7.0, 56fc402 and the optimized parser. To
repeat the comparison, copy that revision's `benchmark` directory into
each clean checkout. Run the following command from each root, reversing
the order on alternate rounds and rotating the starting version every
two rounds.

```sh
(cd benchmark && GOTOOLCHAIN=go1.26.3 go test -run '^$' -cpu=1 -benchmem -count=1 -benchtime=180ms \
  -bench '^BenchmarkJsonParser.*$' .)
```

## Historical results for v1.7.0

These results compare the parser in [7e5c2da](https://github.com/buger/jsonparser/commit/7e5c2da656e53eb9857868c95f72f34312fe6d4e)
with v1.6.1 on an Apple M4 Max, macOS arm64, Go 1.26.3 and `-cpu=1`.
We alternated the two versions and reversed the order on alternate runs.
Times and allocations are medians. The payload and array tests used five
samples each. The streaming test used three samples of three iterations each.

### Selecting fields

The [small fixture](benchmark_small_payload_test.go) is a 189-byte log record.
The [medium fixture](benchmark_medium_payload_test.go) is a 2,329-byte profile
with an array of avatars. The [large fixture](benchmark_large_payload_test.go)
contains 28,123 bytes and two arrays of users and topics.

The table shows **ns/op · B/op · allocs/op**. The libraries do different
amounts of work. For example, the small `EachKey` benchmark reads two integers
and leaves two strings as byte slices. The `ObjectEach` benchmark decodes the
strings into a struct. The struct decoders also materialize Go values.
Compare rows that match how you use the result.

| Implementation | Small | Medium | Large |
|---|---:|---:|---:|
| jsonparser v1.6.1 · Get and array traversal | 347.6 · 0 · 0 | 3,135 · 0 · 0 | 19,997 · 0 · 0 |
| jsonparser v1.7.0 · Get and array traversal | 334.5 · 0 · 0 | 2,573 · 0 · 0 | 16,352 · 0 · 0 |
| jsonparser v1.6.1 · EachKey | 229.6 · 0 · 0 | 1,663 · 0 · 0 | — |
| jsonparser v1.7.0 · EachKey | 226.9 · 0 · 0 | 1,559 · 0 · 0 | — |
| jsonparser v1.6.1 · ObjectEach | 214.1 · 64 · 2 | — | — |
| jsonparser v1.7.0 · ObjectEach | 210.2 · 64 · 2 | — | — |
| encoding/json · struct | 1,555 · 416 · 9 | 10,529 · 616 · 18 | 138,413 · 4,432 · 147 |
| sonic | 493.9 · 400 · 4 | 2,861 · 2,960 · 14 | 41,727 · 30,625 · 71 |
| gjson | 430.5 · 64 · 3 | 2,349 · 168 · 4 | 24,286 · 28,672 · 2 |
| ffjson | 681.3 · 520 · 10 | 3,815 · 736 · 15 | 60,833 · 4,816 · 144 |
| easyjson | 350.6 · 80 · 4 | 2,543 · 216 · 7 | 37,601 · 4,016 · 134 |

A dash means the combination was omitted. [go.mod](go.mod) pins the comparison libraries.

### Array indexes

The [dense array benchmark](../issues_56_107_229_test.go) requests the field
`v` from each object by index. The repeated lookup requests `array[0]` many
times in one call to `EachKey`. Each cell shows **v1.6.1 → v1.7.0**.

| Paths | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| 128 distinct | 49,855 → 10,927 | 9,352 → 10,056 | 11 → 14 |
| 1,024 distinct | 2,579,347 → 90,544 | 76,312 → 79,576 | 22 → 24 |
| 128 repeated | 1,945 → 2,495 | 0 → 704 | 0 → 3 |
| 1,024 repeated | 16,770 → 20,811 | 2,048 → 5,312 | 2 → 4 |

### Streaming

The [reader benchmark](../reader_parser_test.go) reads one large string with
`ReaderParser.Get`. B/op counts all bytes allocated during a lookup. Peak
memory use depends on when the garbage collector reclaims earlier buffers.

| String size / MaxBufferSize | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| 1 MiB / 1 KiB | 30,853,028 → 2,232,875 | 542,026,016 → 4,185,120 | 1,026 → 13 |
| 1 MiB / 64 KiB | 2,527,403 → 2,069,500 | 10,027,040 → 4,128,800 | 18 → 7 |
| 8 MiB / 64 KiB | 32,998,806 → 16,044,445 | 549,519,392 → 33,488,928 | 130 → 10 |

### Reproduce

Run these commands from the repository root. To reproduce the historical
comparison, extract v1.6.1 and v1.7.0 into separate directories. Copy
`issues_56_107_229_test.go` and `reader_growth_test.go` from the v1.7.0
root into the v1.6.1 root so both versions use the same benchmarks.

```sh
export GOTOOLCHAIN=go1.26.3
(cd benchmark && go test -run '^$' -cpu=1 -benchmem -count=5 -benchtime=300ms \
  -bench '^Benchmark((JsonParser|EncodingJsonStruct|Gjson|Sonic|FFJson|EasyJson)(Small|Medium|Large)|JsonParserEachKeyManual(Small|Medium)|JsonParserObjectEachStructSmall)$' .)
go test -run '^$' -cpu=1 -benchmem -count=5 -benchtime=250ms \
  -bench '^BenchmarkEachKey(DenseArray|SharedTerminal)(128|1024)$' .
go test -run '^$' -cpu=1 -benchmem -count=3 -benchtime=3x \
  -bench '^BenchmarkReaderParserRetainedValue$' .
```

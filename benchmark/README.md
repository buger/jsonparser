# jsonparser benchmarks

## Key lookups and iteration since v1.7.0

We compared v1.7.0 with [8dedff3](https://github.com/buger/jsonparser/commit/8dedff387b150b9501f6488519774009c3a21e31)
on an Apple M4 Max running macOS arm64 and Go 1.26.3. Both builds used
the same benchmark files. We measured each workload five times per
version, reversing the version order on alternate rounds. The table shows
medians. The allocation counts and bytes per operation were identical
for both versions in each workload.

| Payload and operation | v1.7.0 ns/op | 8dedff3 ns/op | Time change | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|
| Small · `Get` and `GetInt` | 341.2 | 352.5 | +3.3% | 0 | 0 |
| Small · `EachKey` | 232.1 | 249.9 | +7.7% | 0 | 0 |
| Small · `ObjectEach` | 219.1 | 257.6 | +17.6% | 64 | 2 |
| Medium · field lookup | 2,565 | 2,845 | +10.9% | 0 | 0 |
| Medium · `EachKey` | 1,614 | 1,710 | +5.9% | 0 | 0 |
| Large · array traversal | 16,555 | 18,730 | +13.1% | 0 | 0 |

The large fixture contains 28,123 bytes. The benchmark walks two arrays
and reads fields from their elements. These timings include all parser
changes since v1.7.0 and do not isolate the lookup table in #318.

To reproduce, use separate checkouts of the two revisions and copy the
`benchmark` directory from 8dedff3 into each checkout. Run this command
from each root once per round, alternating which version runs first.

```sh
(cd benchmark && GOTOOLCHAIN=go1.26.3 go test -run '^$' -cpu=1 -benchmem -count=1 -benchtime=300ms \
  -bench '^Benchmark(JsonParser(Small|Medium|Large)|JsonParserEachKeyManual(Small|Medium)|JsonParserObjectEachStructSmall)$' .)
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

The [reader benchmark](../reader_growth_test.go) reads one large string with
`ReaderParser.Get`. B/op counts all bytes allocated during a lookup. Peak
memory use depends on when the garbage collector reclaims earlier buffers.

| String size / MaxBufferSize | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| 1 MiB / 1 KiB | 30,853,028 → 2,232,875 | 542,026,016 → 4,185,120 | 1,026 → 13 |
| 1 MiB / 64 KiB | 2,527,403 → 2,069,500 | 10,027,040 → 4,128,800 | 18 → 7 |
| 8 MiB / 64 KiB | 32,998,806 → 16,044,445 | 549,519,392 → 33,488,928 | 130 → 10 |

### Reproduce

Run these commands from the repository root. To compare v1.6.1, extract that
tag into a separate directory and copy `issues_56_107_229_test.go` and
`reader_growth_test.go` from this version into its root. This gives both
versions the same array and streaming benchmarks.

```sh
export GOTOOLCHAIN=go1.26.3
(cd benchmark && go test -run '^$' -cpu=1 -benchmem -count=5 -benchtime=300ms \
  -bench '^Benchmark((JsonParser|EncodingJsonStruct|Gjson|Sonic|FFJson|EasyJson)(Small|Medium|Large)|JsonParserEachKeyManual(Small|Medium)|JsonParserObjectEachStructSmall)$' .)
go test -run '^$' -cpu=1 -benchmem -count=5 -benchtime=250ms \
  -bench '^BenchmarkEachKey(DenseArray|SharedTerminal)(128|1024)$' .
go test -run '^$' -cpu=1 -benchmem -count=3 -benchtime=3x \
  -bench '^BenchmarkReaderParserRetainedValue$' .
```

# jsonparser benchmarks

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

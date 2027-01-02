# Learning JSON layouts in Go

I reached 2× throughput on one Discourse query in an experiment that generated Go source from a sample. That program knew the query before compilation. It could also restart a disposable checksum if an assumption failed. A library callback might already have written a record to a database.

The public [read plans](../README.md#reusing-a-read-plan) take a different approach. They learn while the program runs, accept changing documents and resume at the current field on a miss. The caller chooses between selecting paths and discovering all leaves. Neither mode generates Go code. The 2× result belongs to the earlier experiment.

## Selecting 92 values

For each document I read 32 usernames, convert 30 topic IDs to integers and read 30 slugs. The existing loop uses two `ArrayEach` calls with `Get` and `GetInt` on each row. The new loop compiles three paths with `[*]`. Both feed the same rolling checksum and must return `3104594136428344231`, the [independent reference result](history/README.md).

| Input | Existing loop | Reused plan | Recompile and read | Reused throughput |
|---|---:|---:|---:|---:|
| Original response | 10.51 µs | 8.49 µs | 13.12 µs | 1.24× |
| Reorder keys within each row | 10.38 µs | 7.89 µs | 12.64 µs | 1.32× |
| Change one unused name per row | 10.56 µs | 9.52 µs | 22.85 µs | 1.11× |

For a single document, the existing loop won all three cases. Reuse mattered. On the original input a new plan and first read allocated 6,848 bytes in 120 allocations. The warmed scan used zero heap allocations.

## Discovering all fields without paths

`Learn(sample)` walks the sample once. Its `Each` callback receives every scalar and empty container with its concrete path, even when the field first appears after training. This benchmark hashes each type and raw value. The reference recursively calls `ObjectEach` and `ArrayEach` to visit the same leaves. It doesn't have to build concrete paths. This is a different workload from extracting the 92 values above.

| Input | Recursive iterators | Reused automatic plan | Learn sample and read again | Reused throughput |
|---|---:|---:|---:|---:|
| Original response | 44.23 µs | 39.89 µs | 82.88 µs | 1.11× |
| Reordered keys | 44.52 µs | 40.12 µs | 82.13 µs | 1.11× |
| Changing unused names | 43.93 µs | 40.84 µs | 93.87 µs | 1.08× |

Learning and rereading the original input allocated 10,920 bytes in 193 allocations. To process the first document immediately, call `Compile()` with no arguments and use `Each` on that document. It discovers keys during the first read.

## What the reader remembers

- [Compile](../plan.go) builds a tree of requested names, array indexes and wildcards. A wildcard and a specific index can both select the same element. Only overlapping branches need to combine their destinations. Explicit selectors can skip object tails after matching every requested name. Automatic plans visit all members.
- The [walker](../plan_walk.go) checks each learned key through its colon. A longer string or a different value type changes how the walker finds the next boundary. No row bytes, value widths or absolute offsets are reused. An alternate name is decoded once and can be recognized again. The first implementation tried two names per position. The changing-name case still allocated 58 times per warmed document. A bounded table for alternate spellings brought that down to zero on this workload.
- A plan keeps up to 2,048 layout entries and 128 KiB of encoded key syntax and separately decoded names. Index labels are cached through `[1023]`. These are cache limits. Later keys and larger array indexes still reach the callback and may allocate. A stream of unique names can exhaust the cache. Use a new plan when changing datasets. Concurrent and nested calls use private scratch space while the main cache is busy.
- On eligible ARM64 builds, a [NEON routine](../plan_arm64.s) classifies up to 32 blocks of 64 bytes across object boundaries. The [scanner](../plan_arm64.go) discards bits before the current comma and can hand a deep tail or a run of escapes to the ordinary structural scanner. This handoff never repeats a callback. Other targets use the existing scanner, including the existing AMD64 acceleration where available. Disabling assembly on the M4 Max gave 19.49 vs 15.46 µs for selective reads and 68.93 vs 39.80 µs for all leaves.

## Reproduce

[BenchmarkPlan](../plan_benchmark_test.go) uses the 28,123-byte Discourse fixture. Reordering moves user IDs to the end and swaps the two title keys in each topic. The last case gives each user ID key and each topic's `fancy_title` key a unique name of equal length. Those names repeat across documents. This test does not model an unbounded stream of new keys.

[Raw samples](results/plans-m4.txt) were recorded on an Apple M4 Max with Go 1.27.5 on macOS ARM64. The tables use the median of nine sequential samples per case, with throughput calculated as the ratio of medians. Each timed loop alternates two in-memory copies. I check the first result and the accumulated checksum. The build with `purego` used five samples. These numbers include the callback but exclude file I/O. The plans handle valid in-memory JSON. Skipping unrelated subtrees gives different guarantees from whole-document validation.

```sh
GOTOOLCHAIN=go1.27.5 GOMAXPROCS=1 go test -run '^$' -bench '^BenchmarkPlan$' -benchmem -benchtime=95ms -count=9 .
GOTOOLCHAIN=go1.27.5 GOMAXPROCS=1 go test -tags=purego -run '^$' -bench '^BenchmarkPlan$/original/(selected|all)/(stock|iterators|warm)$' -benchmem -benchtime=100ms -count=5 .
go test -run 'Plan|Example(Learn|Compile)' .
go test -run '^$' -fuzz '^FuzzAutomaticPlanDifferential$' -fuzztime=30s .
```

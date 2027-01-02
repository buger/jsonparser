# Two places where jsonparser copied the same bytes again

[danish293's #319](https://github.com/buger/jsonparser/pull/319) removed
a whole-array rewrite from each wildcard edit.
[xiex16070-jpg's #323](https://github.com/buger/jsonparser/pull/323)
reused the Go reader's buffer after a skipped chunk. Both commits are
in the branch history. The next question was how much work remained
when an edit created a field or a read ended partway through a key.

## Go

We compared the preceding PR revision (`d0dfa39`), that same revision
with both submitted diffs (`2ddb184` and `4873f65`), and the integrated
implementation (`3339c95`). The [original review](README.md#other-performance-prs)
used a different baseline and shorter runs. Each row here uses the same
fixture and output check across all three programs.

| Operation | Before, µs | With submitted patches, µs | Integrated, µs | Allocations per operation, in order |
|---|---:|---:|---:|---:|
| Replace 256 IDs | 3,646.47 | 67.57 | 38.12 | 670 → 260 → 2 |
| Insert IDs into 256 empty objects | 5,734.45 | 87.77 | 45.10 | 927 → 518 → 5 |
| Replace 1,024 IDs | 62,568.17 | 286.23 | 162.26 | 2,974 → 1,028 → 2 |
| Replace 1,024 scalar elements | 5,979.40 | 120.91 | 23.16 | 2,974 → 1,027 → 2 |
| Skip 1 MiB, 1 KiB reads | 444.46 | 207.62 | 230.26 | 1,027 → 3 → 3 |
| Skip 1 MiB, 64 KiB reads | 334.88 | 186.73 | 201.26 | 19 → 3 → 3 |
| Read past 8,192 keys | 354.55 | 343.37 | 288.20 | 74 → 42 → 3 |
| Stream and sum 8,192 integers | 123.45 | 111.70 | 99.20 | 42 → 34 → 3 |

**Wildcard writes.** To set `items.[*].id`, the old loop located each
index from the start of the array and built a fresh array for the next
iteration. The submitted patch did most of the work of fixing that.
It still constructed a temporary array around each element and called
`Set`. The integrated version resolves the disjoint target arrays, then
writes each replacement into one growing result in source order. A
missing suffix uses the element's depth when constructing parents.
For 1,024 existing IDs this reduced allocation volume from 9,716,832 to
25,928 to 9,520 B/op. Growing outputs and multiple target arrays can
still allocate more than twice.

**Compatibility.** Repeated indexed writes also checked each prior edit
as part of the next lookup. The [two counterexamples](README.md#other-performance-prs)
now both return `MalformedArrayError` again. We check each completed
element that the next edit would need. When every element is replaced
by the same raw value, a single check suffices. A malformed intermediate
result can even change which index comes next. In that case we resume
concrete indexed writes against the intermediate array. That fallback
can still take quadratic time. Raw values should be valid JSON. This
preserves Go's existing behavior on malformed inputs without adding
whole-document validation to every edit.

**Other writes.** `Set`, `Config.Set` and `CompiledPath.Set` share the
same code for reserving space in the output. `SetString` writes escaped
text into that space. `Append` uses its failed lookup to create a missing
array there. Deletion and appending to an existing array already build
one result. Neither needs the wildcard machinery.

| Single edit | Before → integrated, ns | Bytes/op | Allocations/op |
|---|---:|---:|---:|
| Replace `id` | 61.8 → 59.6 | 24 → 24 | 1 → 1 |
| Create `user.new` | 184.2 → 157.3 | 72 → 48 | 2 → 1 |
| Set `"abc"` | 67.3 → 71.8 | 24 → 24 | 1 → 1 |
| Set 1 KiB of text containing tabs | 4,284 → 4,259 | 7,040 → 1,792 | 7 → 1 |
| Append to existing array | 99.8 → 109.7 | 24 → 24 | 1 → 1 |
| Create array with first element | 201.2 → 134.6 | 48 → 32 | 2 → 1 |

Counting escaped bytes costs a pass. The long-string case saved space
with very little change in time. Small timings varied even for the
unchanged existing-array code.

**Streaming.** All three public operations use `readMore`. Refill
reuses a drained chunk. A partial key or value can use a second chunk of
capacity, allocated on demand. A larger capture grows separately so a
single huge token cannot permanently inflate the reusable window.
A callback still has to copy bytes it wants to keep. Pure skips were
faster in the submitted patch in this run. The extension helped where
there was live data at a boundary. With 1 KiB reads, `ArrayEach` and
`ParseInt` processed every `1234` and checked the sum of 10,108,928.
Allocation volume was 46,112 → 37,920 → 3,104 B/op. The one-number
control used two allocations throughout and took 268 → 261 → 317 ns.

## Blood

The Blood reader already borrowed the caller's input. The avoidable work
was converting each member name to a separate string. Now a plain key
can be validated and compared in place. A split or escaped key uses
retained storage, with normalization when the configuration requires it.
A reader still validates keys inside skipped objects.

The wildcard implementation already copied disjoint spans. It now uses
the enclosing array's strict validation and emits missing parents and
escaped names into the result. Ordinary writes, configured writes,
`set_string` and `append` on a missing path use the same insertion plan.
The output vector may grow when escaping expands the text.

| Operation | `d0dfa39`, µs | `d4c144a`, µs | Faster pairs |
|---|---:|---:|---:|
| Replace 256 IDs | 32.070 | 23.172 | 12/12 |
| Insert IDs into 256 empty objects | 30.370 | 20.207 | 12/12 |
| Insert IDs into 256 objects with another field | 45.402 | 36.085 | 12/12 |
| Find `target` after 256 keys, 1 KiB feeds | 20.180 | 12.471 | 12/12 |
| Same lookup, seven-byte feeds | 33.673 | 22.275 | 12/12 |
| Skip a 1 MiB string, 1 KiB feeds | 170.653 | 182.961 | 5/12 |
| Create `missing.child` | 0.162 | 0.131 | 11/12 |
| Append to `missing.child` | 0.164 | 0.131 | 12/12 |

An earlier version required eight bytes to start scanning a run.
Seven-byte feeds got slower twice. In a separate four-way trial,
the original reader took 32.97 µs and thresholds of eight, four and two
bytes took 38.13, 23.98 and 20.71 µs respectively. The scanner already
has a scalar tail for short input, so the final version starts at two.
The 1 MiB skip was about even in the threshold trial and slower in the
final run. There is little key work to remove in that fixture.

## What was checked

- The deterministic [Go wildcard test](../internal/apitest/wildcard_test.go)
  compares 1,225 combinations with sequential indexed `Set` calls. It
  includes duplicate names, scalars, broken siblings and replacements
  that change the next index. Allocation tests cover spare input capacity,
  escaping, many wildcard edits and repeated split tokens.
- In a separate generated comparison (seed 319), the submitted wildcard
  patch agreed with the original on 121,920 valid cases. It differed on
  756 of 86,084 mutated documents and 64,058 of 107,540 malformed
  replacements. The integrated implementation matched the preceding PR
  on all 315,544 cases, checking nil results, exact bytes, errors and
  input preservation. These were deliberately stressful distributions.
- A separate reader comparison used 30,000 streams (seed 73) with `Get`,
  `GetString` and `ArrayEach`, including short reads and injected errors.
  Results, callbacks and read boundaries agreed across all three versions.
- The Blood checks include every split of escaped and invalid keys, a
  warmed key-buffer allocation budget, and one- through eight-byte
  windows with split UTF-8. A separate before/after comparison matched
  61,352 cases across 17 operations. The shared Go/Blood differential
  runner matched 100,000 valid cases across 15 operations (seed 319323).
  These are sampled checks. The four bounded models cover a smaller
  [set of properties](../blood/verification/README.md).

## Reproduce

Apple M4 Max, macOS arm64. Go 1.26.3, one logical processor, nine
rounds rotating the three builds after warmup, 40 ms benchmark target.
Blood 0.0.27, release, optimization level 3, full LTO, twelve alternating
rounds after warmup. The tables show per-version medians. See
[all samples](reuse-samples.txt) for variation. Compare versions within
each language. Go compares full edit bytes and Blood times a hash of all
output bytes. The streaming fixtures and reader interfaces also differ.

From a full checkout with the contributor commits in history, run the
following commands. The Go script copies the same benchmark files to
each revision and runs the reader and edit packages separately. The
recorded Go run combined the same four functions in one external test
binary per revision. A repeat using the script reproduced two allocations
for 256 IDs and three for summing 8,192 streamed values. The short string
write again got slightly slower. The one-number and existing-array
controls changed direction. Both Go runs are in the sample file.
The Blood runner checks both the expected value
and the accumulated digest for every invocation.

```sh
python3 -B benchmark/reuse_go.py
python3 -B blood/reuse.py
python3 -B blood/differential/run.py --seed 319323 --cases 100000 --output "$(mktemp -d)"
```

For a quick Go check on the working tree, run the following command.

```sh
go test -run '^$' -cpu 1 -benchmem -bench '^(BenchmarkEditBuffers|BenchmarkWildcardEdits|BenchmarkReaderParser(SkippedValue|SplitTokens))$' . ./internal/apitest
```

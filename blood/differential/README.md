# Comparing Go and Blood on generated inputs

From the repository root, install Go, Blood and Python 3 on PATH. Use a
fresh output directory per campaign. These commands use Python 3.14.7,
Blood 0.0.27 and Go 1.26.3 on macOS ARM64.

```sh
python3 -B blood/differential/run.py --seed 42 --cases 250000 --output /tmp/jp-valid
python3 -B blood/differential/run.py --seed 42 --cases 50000 --mutate --shrink --output /tmp/jp-mut
python3 -B blood/differential/run.py --seed 20261230 --cases 100000 --mutate --shrink --output /tmp/jp-other
```

The process exits 1 if it finds any difference. Both mutation campaigns
currently do. Each output directory contains every disagreeing input in
`mismatches.jsonl`. The smaller `examples.jsonl` records one witness per
document validity, operation and outcome pair. With `--shrink` the reducer
tries simpler parameters and removes spans while preserving that class.
It has a limited search budget and can change the underlying cause.
Failed batches are saved for debugging if a runner exits abnormally or times out.

Replay one of the checked-in reduced corpora or point `--replay` at the
full mismatch log. Each row has hex-encoded document bytes, path components,
a replacement token, a path expression and a stream window size. The optional
`go` and `blood` fields are hex-encoded observations from the recorded run.
Replay compares both implementations afresh.

```sh
python3 -B blood/differential/run.py --replay blood/differential/seed42.jsonl --output /tmp/jp-replay
```

## Method

[The driver](run.py) builds two native executables in a temporary directory.
[Go](oracle.go.in) imports the checkout directly. [Blood](runner.blood.in)
uses the parser sources through their public namespace. No fuzz driver or
I/O capability is added to the library. Length-prefixed binary messages
preserve malformed bytes and whitespace. A batch holds up to 512 cases.

The generator chooses an existing path through a tree, sometimes adds a
missing component, and varies duplicate keys, Unicode, escaped keys, numeric
boundaries, wildcard depth, array lengths and whitespace. Extra nested
arrays exercise depths on both sides of 64. Mutation adds truncations,
byte substitutions, insertions, arbitrary bytes, single quotes and damaged
path expressions. Python's UTF-8 decoder and JSON loader classify **documents**
after generation. This label excludes the path expression. A mutation can
leave a valid document. This is seeded generative testing without coverage feedback.

Each case compares 15 operations. Get checks kind, bytes and exclusive end.
String reads check decoded text in strict and lenient modes. Signed integers
distinguish null and overflow. Floats compare IEEE-754 bits and range errors.
Set, Append, SetWildcard and DeleteFound compare bytes, including deletion
flags. Also checked are container lengths, a streamed lookup with windows
of 1–63 bytes, parsed path parts, wildcard matches and three simultaneous
EachKey requests. EachKey includes match order and completion position.
Most failures are grouped together. The harness does not compare every
error identity, intermediate callback or allocation. Counts are case
executions, which may repeat the same document.

## Results with strict reads by default

A new seed 42 run on 10,000 generated valid cases found no differences
across the 15 operations. With `--mutate` on another 10,000 cases from
the same seed, 1,557 valid documents still matched. Of 8,443 malformed
documents, 1,840 differed in at least one operation. The mutation command
exits 1 by design when it finds such differences. The strict reader checks syntax and UTF-8 of
skipped siblings but can finish an indexed path before its enclosing
container closes. The malformed-input counts below belong to the earlier
scanner. Replay the corpora to observe current differences.

## Historical results

| Seed and mode | Cases | Valid documents | Differences on valid | Invalid documents | Differences on invalid |
| --- | ---: | ---: | ---: | ---: | ---: |
| 42 generated | 250,000 | 250,000 | 0 | 0 | 0 |
| 42 mutated | 50,000 | 7,948 | 0 | 42,052 | 6,499 |
| 20261230 mutated | 100,000 | 15,483 | 0 | 84,517 | 13,322 |

The first mutation run had 6,749 differing cases before the fixes. At that revision an
indexed child had to close before a nested lookup, including on the
duplicate-key retry. Lenient decoding preserves a broken Unicode escape for
rejection. Wildcard suffix writes check the selected element's grammar
before editing it. These cases have direct regression tests.

The remaining disagreements are real. Go can return a raw number for
`-`, recover after an invalid prefix, or edit malformed inputs Blood
rejects. Blood text conversion requires UTF-8. In the second seed there was
also a reverse difference, where Blood found a later duplicate after a
damaged subtree that stopped Go. See [seed 42](seed42.jsonl) and
[seed 20261230](seed20261230.jsonl). Keep these results separate from
valid-document comparisons. Neither implementation is a whole-input validator.

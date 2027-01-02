# What Blood's JSON benchmarks measure

[Blood's homepage](https://blood-lang.org/) mentions two different tasks.

- The jq comparison measures a command-line filter. The [v0.0.16 CLI results](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/results/v0.0.16/cli-suite.json)
  report 28.343 ms for bjq 0.1.2 and 418.840 ms for jq 1.7 on
  `array15m.json`. The filter prints the IDs of records with status at
  least 500. The ratio rounds to 15×. We did not rerun this comparison.
- The [streaming benchmark](https://github.com/anomalyco/blood-benchmarks/tree/510e46f8465c8fdc10e6c19ef990510a5fadd637/benches/json)
  uses `std.json.Pull` and simdjson On-Demand with parser reuse. Each
  process traverses the 3,327,831-byte GSoC 2018 corpus 20 times. The
  [v0.0.17 results](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/results/v0.0.17/json.json)
  give medians of 17.68 ms for release, 17.57 ms for ThinLTO and 25.14 ms
  for simdjson. Release gives approximately 1.42× and ThinLTO 1.43×.

Our [original read experiment](results/pull-original.txt) used the same standard
Pull API through [a path adapter](../../blood/pull_tests.blood) with different data
and work. Root-span lookup stops at the end of a value. The upstream
benchmark visits every member and decodes strings. Blood also has a
[separate serde_json comparison](https://github.com/anomalyco/blood/tree/v0.0.27/bench/jsonbench).

## Local GSoC run

We ran the current upstream drivers at commit
`510e46f8465c8fdc10e6c19ef990510a5fadd637` on an Apple M4 Max. The
[upstream build notes](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/benches/json/BUILD.md)
explain the change since v0.0.17. Both drivers now hash every decoded key
and string in addition to counting bytes. The published results used an
older compiler and x86-64 Linux. This local comparison uses the same corpus
and iteration count with the updated checksum.

| Mode | Median wall time for 20 traversals |
| --- | ---: |
| Blood std.json.Pull | 62.677 ms |
| simdjson On-Demand with reuse | 65.029 ms |
| Blood std.json.Doc | 69.572 ms |
| Blood std.json.Value | 88.355 ms |

[Raw samples](results/gsoc-samples.txt) include one common checksum. All outputs
matched. The difference between Pull and On-Demand was about 1.04×, with
overlapping samples. It would be premature to call that a general win.
The corpus has many strings and no numeric values or arrays.

To repeat, use the corpus and simdjson 5.4.1 single headers pinned in
[run.sh](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/benches/json/run.sh).
We verified all three SHA-256 digests. Build the upstream Blood driver with
Blood 0.0.27 and its jsonbench schema and codecs, using the installed
standard library, a local path dependency on jsonbench, Fs/Env/Stdio
capabilities and `--release --lto thin`. Compile the C++ driver and
simdjson.cpp with Apple Clang 21, `-O3 -mcpu=native -flto=thin -std=c++17
-DSIMDJSON_EXCEPTIONS=0`. Confirm the driver reports arm64 for both
the active and builtin implementations. With binaries named pull and simd,
run these commands in rotating order, discarding one warm-up per mode.

```sh
./pull pull gsoc-2018.json 20
./simd ondemand-reuse gsoc-2018.json 20
./pull dom gsoc-2018.json 20
./pull value gsoc-2018.json 20
```

Measure elapsed wall time around each process call, including startup and
file I/O. Compare stdout byte for byte, rotate the starting mode by one
position each round and record 20 timed rounds.

## What disappears behind one ratio?

The GSoC file has 3,793 objects, 18,960 member names and 15,168 string
values per traversal. It has no arrays, numbers, booleans or nulls.
The total counters in [the original output](results/gsoc-samples.txt) cover 20
passes. A digit inside a quoted project ID contributes to string handling.
It never exercises numeric conversion.

The omission is specific to this file. Here are **all four streaming
comparisons** in the [v0.0.17 results](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/results/v0.0.17/json.json).
The two columns use `blood-pull-rel` and `simdjson-od-reuse` from
`runs.stream_*`. Each value is the median process time for the stated
pass count. Compare within a row. The authors marked this run exploratory.

| Input | Passes | Pull release, ms | On-Demand reuse, ms | On-Demand time / Pull time |
|---|---:|---:|---:|---:|
| GSoC | 20 | 17.68 | 25.14 | 1.42 |
| CITM catalog | 30 | 29.47 | 35.56 | 1.21 |
| Canada | 20 | 66.21 | 79.19 | 1.20 |
| Twitter | 80 | 28.63 | 31.01 | 1.08 |

The published medians favor Pull on all four inputs. The sizes, iteration
counts and mix of tokens differ, so this table cannot isolate integer
conversion. The [build notes](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/benches/json/BUILD.md)
also distinguish a streaming traversal from building a tree or decoding
a particular schema.

## One array, three answers

The table below records the original comparison before either iterator
used integer batches. The [follow-up](../README.md#comparing-with-blood-on-the-same-array)
holds the answers fixed and measures the updated Go and Blood code.

Run `python3 -B benchmark/blood/compare.py --arrays` from the repository root. The
[Go driver](baseline.go.in), [Blood driver](main.blood.in) and
[Python reference](compare.py) all operate on the same compact JSON
encoding of `list(range(5600))`. This synthetic input favors an unsigned
integer scanner. It contains no whitespace, signs, fractions or exponents.

These are median µs per 26,891-byte document on an Apple M4 Max, Go 1.26.3
and Blood 0.0.27 (release, opt 3, full LTO). Each driver reads the file
once outside the timer and alternates two copies in memory. One warm-up
precedes 12 rounds in rotating order. Python checks both the answer for
one pass and the accumulated answer after timing. See [raw samples](results/array-samples.txt).

| Work per document | Repetitions per sample | Go jsonparser | Blood jsonparser | std.json.Pull |
|---|---:|---:|---:|---:|
| Return root span | 2,500 | 3.18 | 3.10 | 40.33 |
| Add raw token lengths | 1,000 | 59.13 | 43.46 | 49.28 |
| Convert and add the integers | 1,000 | 82.10 | 55.45 | 39.91 |

* **Span.** Get the raw value and end offset. The checksum is
  `31 × 26891 + 26891 = 860512`. Go checks balanced delimiters and raw
  string controls. Both Blood readers also check grammar. The port
  recognizes runs of valid unsigned integers in blocks. A matching span
  checksum alone cannot establish equivalent malformed-input behavior.
* **Raw.** Retrieve each token through Go's `ArrayEach`, Blood's
  `elements().next()` or Pull's `next_elem_kind()` and `read_raw()`.
  Return 21,290 bytes, excluding commas and brackets.
* **Sum.** Return 15,677,200. Go and the port convert each delivered
  token with `ParseInt` and `parse_int` respectively. Pull reads
  integers directly using `read_i64()`. Pull can finish this task faster
  than handing out raw slices. These are independent programs, so the
  difference between their times does not measure a single conversion.

### Rechecking the upstream drivers with numbers

We also fed the integer fixture to the same upstream
[Blood](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/benches/json/blood/main.blood#L133-L182)
and [C++](https://github.com/anomalyco/blood-benchmarks/blob/510e46f8465c8fdc10e6c19ef990510a5fadd637/benches/json/cpp/simdjson_bench.cpp#L126-L205)
drivers from the local GSoC experiment. They recursively visit array
elements, convert each number to a double and add the floating-point
bit patterns modulo 2⁶⁴. Neither driver sums signed integers here.

Using the executables from [the local run](#local-gsoc-run), generate
the additional files in a scratch directory.

```sh
python3 - <<'PY'
import json
from pathlib import Path
for name, copies in (("ints", 1), ("ints124", 124)):
    values = list(range(5600)) * copies
    Path(name + ".json").write_text(json.dumps(values, separators=(",", ":")))
PY
```

Time `./pull pull FILE PASSES` and `./simd ondemand-reuse FILE PASSES`
as whole processes, including startup and file reads. We discarded one
warm-up per runner and used 20 pairs with each runner going first 10
times in shuffled order. The [samples](results/array-samples.txt) include file
digests, order, counts and output checksums.

| Input | Bytes | Passes | Pull, ms | On-Demand, ms |
|---|---:|---:|---:|---:|
| GSoC control | 3,327,831 | 20 | 91.62 | 97.85 |
| 5,600 integers | 26,891 | 2,480 | 146.37 | 150.67 |
| 694,400 integers | 3,334,361 | 20 | 112.69 | 113.68 |

Both numeric runs convert 13,888,000 numbers per process and produce
`num_bits_sum=d46b000000000000`. Both drivers matched an independent
Python walk of the fixtures. On a per-pass basis the smaller array took
59.02 µs and 60.75 µs. The numeric samples overlap. An earlier run under
heavy load also had wide variation. Even the GSoC control changed
substantially from the original local run. These timings give no clear
evidence of a general slowdown for Pull on arrays.

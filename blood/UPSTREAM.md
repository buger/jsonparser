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

Our [original read experiment](pull-original.txt) used the same standard
Pull API through [a path adapter](pull_tests.blood) with different data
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

[Raw samples](gsoc-samples.txt) include one common checksum. All outputs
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

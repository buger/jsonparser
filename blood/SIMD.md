# Which simdjson techniques helped jsonparser?

The largest improvement came from recognizing compact runs of integers.
The 28 KB users and topics query still took about 14 µs in Go and 13 µs
in Blood. The earlier C++ On-Demand measurement was about 5.4 µs.
It used ordered access and could leave parts of skipped values unchecked.
That last number is context from a separate run.

## Method

Run `python3 -B blood/simd_compare.py` in a checkout containing
[the baseline commit](https://github.com/buger/jsonparser/tree/2b7de063b276c6ff9abfcf00344b1ae28369f197).
The script extracts that revision into a temporary directory, builds both
revisions with the same benchmark drivers and checks each checksum against
Python. All inputs are in memory. The program alternates between two copies,
warms up once, then rotates the four executables for 12 timed rounds.

These are medians in nanoseconds on an Apple M4 Max, Go 1.26.3 and Blood
0.0.27 with release, opt 3 and full LTO. Lower is better. Compare each
language with its own baseline. The ratios in the [raw samples](simd-samples.txt)
all use the old Go executable as their denominator. Small differences can
move with code layout and machine load.

## Results

| Workload | Go before | Go after | Blood before | Blood after |
|---|---:|---:|---:|---:|
| small | 318.8 | 296.8 | 241.6 | 226.6 |
| object | 160.5 | 160.2 | 115.2 | 110.8 |
| medium | 2171.7 | 2126.9 | 1940.3 | 1963.7 |
| large | 14160.9 | 13923.3 | 12847.4 | 12923.8 |
| document | 8537.5 | 8470.5 | 8896.6 | 8951.2 |
| pretty | 12583.1 | 12637.4 | 13628.2 | 13478.8 |
| unicode | 2751.6 | 2718.4 | 3488.7 | 3477.2 |
| numbers | 8492.5 | 3088.3 | 22974.5 | 2030.5 |
| decimals | 7673.7 | 2808.5 | 5701.2 | 4140.9 |
| long | 2441.1 | 2430.2 | 1329.2 | 1338.9 |
| escaped | 21553.8 | 20950.6 | 25635.1 | 26504.3 |
| deep | 427.1 | 434.0 | 246.6 | 247.8 |
| short-fractions | 4025.8 | 1414.3 | 12234.1 | 9921.5 |
| signed | 5507.5 | 3960.0 | 12194.9 | 9159.9 |
| zeros | 2337.1 | 714.9 | 9901.5 | 489.6 |
| int2 | 4.1 | 4.3 | 3.5 | 3.4 |
| int7 | 5.4 | 5.6 | 5.8 | 4.0 |
| int8 | 5.7 | 5.9 | 6.6 | 3.8 |
| int12 | 7.4 | 7.9 | 10.1 | 5.9 |
| int16 | 9.7 | 6.8 | 13.1 | 4.1 |
| int19 | 14.7 | 8.5 | 16.0 | 5.9 |

The first four rows extract fields. The next eleven return the root span.
The numbers fixture contains 5,600 consecutive integers starting at zero.
The zeros case repeats one value 3,000 times and is especially favorable
to the vector loop. Neither workload converts each element to an integer.
The last six rows call `ParseInt` or `parse_int` directly on a decimal
string, including the driver overhead. Blood's fused `get_int` still has
its own conversion loop.

Go took 0.2–0.5 ns longer on short standalone integers. Blood took 3.4%
longer on the escape-heavy document. The signed array starts with a minus
sign, bypassing both new array loops. Its change shows why attribution
from an end-to-end comparison alone is risky.

## What changed

- [Go](../parser.go) folds bracket types together and checks eight bytes
  for quotes or brackets after an array starts with a digit. Its existing
  structural scan resumes at the first potentially interesting word.
  Key lookup now reuses the existing plain-string scan with an escape
  fallback that retains the original key start.
- [Blood](custom/strict.blood) checks digit, comma and zero masks across
  16 lanes. Only complete unsigned integer prefixes are consumed. Decimal
  points, signs, whitespace, uncertain leading zeros and invalid separators
  return control to the normal strict parser. Scalar reads can finish
  before entering the container loop.
- [Go](../bytes.go) starts word conversion at 16 digits. [Blood](custom/numbers.blood)
  starts at eight and uses a vector range check for longer fractions.
  Both combine up to 16 decimal digits before resuming checked arithmetic.
  Syntax errors after overflow still take priority.

These are local adaptations of ideas from the [simdjson paper](https://arxiv.org/abs/1902.08318)
and [number parser](https://github.com/simdjson/simdjson/blob/v5.6.1/include/simdjson/generic/numberparsing.h).
There is no external dependency, required input padding, assembly, public API
change or full-document structural index. The last idea remains open. Its
construction cost would have to count even when the first field matches.

The [Go tests](../bytes_test.go) and [Blood tests](strict_tests.blood)
exercise every byte in every position of a 16-digit input. The Blood
tests also compare array boundaries against Pull, both at the root and
when skipping a sibling. The finite scanner model covers nesting and
delimiters. It does not prove the new arithmetic or SIMD masks.

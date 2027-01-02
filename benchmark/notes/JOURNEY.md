# I ported my Go JSON parser to Blood. The most useful result was two bytes.

`[}`

That was the smallest input Blood gave me when I deliberately broke a rule
in my model of a JSON scanner. An array opens. An object closes. If my only
bookkeeping is a depth counter, the depth is back to zero. Do I have a
complete value?

That question came late in this experiment. I started with a stopwatch.

I eventually went back to [the three documents from the first
release](#i-ran-my-ten-year-old-benchmark-and-got-the-wrong-company).
Ten years later, one of them still had a surprise for me.

## Why I tried Blood

When I visited [Blood's website](https://blood-lang.org/), two numbers
caught my eye. Blood reported a 15× speedup over jq for a JSON filter and
a 1.42× speedup over simdjson on the gsoc stream. I already had a parser,
[jsonparser](https://github.com/buger/jsonparser), with a fairly specific
job. I wanted to know what would happen if I moved that job to Blood.

Consider an API response containing users, topics, avatars, and a lot of
metadata. I want a username. If I can point straight at the original bytes
and stop reading when I find it, decoding the rest of the response buys me
nothing. The position of that field alone can change the cost of the query.

I checked the upstream branch. Its name was `master`, and my checkout
matched [cd57c9a](https://github.com/buger/jsonparser/tree/cd57c9a).
That mattered. The Go implementation already had years of tricks worth
bringing along. I used Blood 0.0.27 and Go 1.26.3 on an Apple M4 Max.
Codex helped implement the ports, run the comparisons, and inspect the
test evidence. The original Go library stayed untouched.

I picked the part I could compare directly. Read a field, follow a path,
parse a signed integer, iterate an array. My first pass left out writes, general
multi-path queries, streaming and several other APIs. I returned to those
after the benchmark experiments.
The headline comparisons with jq and simdjson remain separate experiments.

## The first version lost every round

Blood ships a streaming JSON reader called `std.json.Pull`. I used it
in [the first port](../../blood/pull_tests.blood) to skip siblings and descend into a
matching value. The result would borrow the input, preserve escape sequences
and report the byte immediately after the value.

Ownership made me change the implementation almost immediately. When I
asked the compiler to return a slice obtained through a local mutable
parser, it rejected the borrow. The data belonged to the caller, but the
view I was returning depended on my local cursor. I changed the helper to
return offsets and a type. The last step became simple.

```blood
let (start, end, kind) = span(mut p)?
Value { raw: data[start..end], kind, end }
```

The caller's buffer is now visibly the source of the returned bytes. The
same idea came back later when I wanted to return both a key and its value
while advancing an iterator.

The [first measurements](../blood/results/pull-original.txt) were sobering. Each number is
the median time for one iteration of the specified workload.

| Workload | Go | Blood Pull |
| --- | ---: | ---: |
| Four lookups, 189 bytes | 333 ns | 409 ns |
| Nested fields and avatars, 2,329 bytes | 2.20 µs | 3.63 µs |
| Usernames and topic fields, 28,123 bytes | 14.86 µs | 21.01 µs |
| Find the end of the large root value | 8.67 µs | 13.69 µs |

I could have stopped there. But Pull was making decisions about parsing
and validation that my Go code makes differently. I wanted to see how much
of the gap survived after moving the algorithm over too.

## Eight bytes versus sixteen

The most interesting line in the Go parser might be the one that loads
eight bytes into a single integer. Inside a plain JSON string, most bytes
can be ignored. I care about a quote, a backslash or a raw control byte.
The Go scanner uses subtraction and bit masks to test eight byte lanes
together. This is often called SWAR, or SIMD within a register.

There's a subtle contract in [the mask](../../blood/custom/variants/swar.blood). A
borrow during subtraction can light up a later lane. Only the first hit
has to be reliable. Read the word in little-endian order and count the
trailing zeros to locate that byte. Using the mask to count *all* special
characters would be a different algorithm with a bug in it.

I tried a byte loop, the eight-byte technique, explicit 16-byte SIMD, and
a hybrid that checks the first word before switching to vectors. I checked
the ARM64 disassembly. The SIMD build really did contain 16-byte compares
and a narrowing instruction. I also ported the ideas around the inner loop.
Plain keys are compared as bytes. Only escaped keys need decoding. Short
integers accumulate without a per-digit overflow check until digit 19.

In [the first four-way scanner comparison](../blood/results/samples.txt), SWAR had the
lowest median on all three separate-lookup fixtures. It took 22%, 8% and
12% less time than Go respectively. Go still won the large root scan.
Those ratios compare programs in the *same run*. Comparing a new Blood
binary to a Go number from yesterday can easily manufacture a win.

Blood's own [microbenchmark harness](../../blood/custom/micro_tests.blood) let me isolate
the question. I used the previous answer to choose the next starting
position. A scanner often has to find the end of one string before it
knows where to start looking for the next. This dependency matters.

| Bytes before the quote | SWAR | SIMD |
| --- | ---: | ---: |
| 4–11 | 4.45 ns | 6.44 ns |
| 100–107 | 10.10 ns | 8.95 ns |

That reversal is a clue. Wider vectors helped on long uninterrupted runs.
Many keys in my files are closer to `id` and `uuid`. The microbenchmark
offers a plausible explanation for the whole-parser results. Establishing
the cause would require controlling more than just string length.

## When the compiler knows the workload

I separated the common quote check from the escape loop. Blood lets me
mark the former `@inline(always)` and the latter `@cold`. Then I built an
instrumented binary, fed it synthetic documents, merged the execution
counts with `llvm-profdata` and rebuilt with profile-guided optimization.

I kept the benchmark bytes out of training. The queries were familiar,
so this still tests a workload the optimizer had seen. The compiler also
reported 191 unprofiled live functions. It had useful information and
incomplete coverage. I left out a CPU-specific flag after LLVM warned it
was ignoring the requested features.

[The PGO run](../blood/results/native-samples.txt) cut median time for the four-key loop by
12–17% across two repetitions. The medium and root workloads got slightly
slower. I'd keep the profile as an optional build input. An application
with long, heavily escaped strings might teach the compiler a different
lesson.

One comparison needed particular care. The Blood loop knows exactly which
four keys to collect. Go's `EachKey` handles much more general paths.
I added a Go `ObjectEach` loop with the same four bits of bookkeeping and
the same early exit. I kept both rows in the tables so readers can see
what choosing a different baseline does to the headline.

## What started to feel like Blood

My first benchmark driver chose an implementation by rewriting every call
to the string scanner in a temporary source tree. That made me uneasy.
A new call site could quietly keep using the default implementation.

I moved the choice into a Blood enum, a compile-time constant and an
exhaustive match. The runner still stages copies for isolated builds and
selects the benchmark namespace. For the scanner itself it changes one
[constant](../../blood/custom/config.blood). Adding another enum variant now gives the
compiler a chance to tell me which case I forgot.

```blood
match SELECTED {
    .Scalar => stop_scalar(d, i),
    .Swar => stop_swar(d, i),
    .Simd => stop_simd(d, i),
    .Hybrid => stop_hybrid(d, i),
}
```

I split the scanner by responsibility, keeping the private helpers in
one namespace. [Member](../../blood/custom/scanner.blood) is a small copyable record
of offsets and an escape flag. Both object iteration and path lookup
use it. An enum now distinguishes a selected value from a skipped sibling.
That's a meaningful difference. For the former I need to check the kind of
every matching closer. For the latter I can balance just the outer kind.

I also replaced hand-written checks for JSON whitespace, simple escapes and
byte equality with the corresponding library functions. There was a small
cleanup in the benchmark itself. A field name that stays the same for
every row only needs to be cloned once, outside the loop.

The review caught a real bug in my custom port. Ask for `y` here.

```json
{"x":1 "y":2}
```

The scanner finished reading the number, skipped the space, saw something
other than a comma and reported that the key was missing. That conflated
a perfectly ordinary lookup miss with a malformed separator. I reproduced
the failure in a [regression test](../../blood/custom/scanner_tests.blood) before
changing the loop. A proper closing delimiter ends the search. A comma
requires another member. Anything else at that boundary is malformed.

A lookup can still succeed before reaching a broken suffix. If the job
is to validate an entire document, this API is the wrong tool.

## How far can I take a zero-allocation claim?

One Blood feature I would like to use more often is a budget on a function.

```blood
@budget(max_heap_allocs: 0, max_buffer_copies: 0)
priv fn packed_end(data: [u8]) -> u64 fails { jsonparser.LookupError } {
    get(data, [])?.end
}
```

I built the input outside that function. With 64 nested arrays, the
[test](../../blood/custom/budgets_tests.blood) passed. In a disposable copy I added
one opening and one closing bracket, adjusted the expected length and ran it
again. Blood trapped with `heap_budget_exceeded` inside `block`.

Every level needs one bit to remember whether an array or object is open.
At 65, the scanner pushes its first extra delimiter onto a vector. The
returned bytes still belong to the caller. The scanner needed scratch
memory to find them. I can show exactly where my allocation claim ends.

## Three ways to be wrong

I already use [requirements and test evidence](../../docs/verification.md)
in the Go project. For Blood I wanted to try something more targeted.
Can I express what a particular optimization must preserve, then make
the machine try to break the claim?

**Generated inputs.** Blood's [test runner](https://github.com/anomalyco/blood/blob/v0.0.27/docs/guide/testing.md)
can pass a seed and a `std.Tape` into a test. One of my [four properties](../../blood/custom/property_tests.blood)
builds a path containing an escaped name, an array index and a generated
key. I record where the selected value ends while constructing the input.
Then I compare my scanner with Pull *and* with that recorded offset.
Both implementations use some of the same helpers, so this third
observation is worth having.

Another property builds mixed arrays and objects up to 96 levels deep.
It checks the successful scan, changes one closer and requires a specific
failure. The final sweep passed 40,000 seeded cases, another 4,000 with
guard pages, and 512 VM fuzz candidates. These are executions. They
don't tell me how many distinct documents exist or what I missed.

**A finite model.** Blood's [verify package](https://github.com/anomalyco/blood/tree/v0.0.27/pkg/verify)
is software verification in the sense of explicit-state model checking.
I give it initial states, possible actions, a transition rule and a claim
to check. I can run actual compiled code while evaluating that claim.

My [model](../../blood/verification/scanner_model_tests.blood) uses a plain stack of
expected closing bytes. Start with an array or object. At each step,
append one of four delimiters or a fixed quoted string containing an
escaped quote and misleading brackets. Stop at the first complete root,
a mismatch, or seven actions. The model is intentionally about structural
boundaries. Some generated strings aren't grammatical JSON.

At every prefix, call the real parser. An unfinished or mismatched root
must fail. For a complete root, append extra text and require exactly the
original slice and its exclusive end offset. Repeat inside 63 outer arrays
to cross the allocation boundary without exploring a tree 65 steps deep.

The checker exhausted 31,872 states and 31,870 transitions. That's 63,744
calls to the parser in the positive test. Blood returned `Proved` for
this finite model. To see the difference between finishing the model and
running out of time or space, I limited a separate search to 32 states.
The verdict changed to `Bounded`.

**A faulty specification.** I told the reference stack to let any closer
pop any opener. That produced `Violated` and the tiny witness I started
with, `[}`. This time the scanner was right. I had broken the model on
purpose. It's a useful check that the test can actually detect the
distinction I care about.

No part of this proves arbitrary JSON correct. I chose the alphabet, the
depth, the reference stack and the observations. I could have written the
same mistake into both implementations. Anyone reviewing the result can
read the whole model and decide if it asks a useful question.

## Why did Go still win the whole document?

I almost left that result alone. The post-refactor comparison showed
Go at 9.74 µs and Blood at 10.19 µs on the root scan. A small gap, but
a useful puzzle. Neither implementation needed to construct an object.
Where did the time go?

I counted the strings in the 28,123-byte fixture. There were 1,522 of
them. Including their quotes, they accounted for 23,392 bytes. Only
two contained escapes.

The Blood scanner had a helper that answered a perfectly reasonable
question. Where is the next quote, backslash or control character? It
combined those masks and returned an offset. The caller then read the
byte at that offset to work out which kind of character it had found.
The address of that load depended on the result of the previous scan.
We already had the answer in the masks.

Go's `unescapedQuote` had a trick my first port had missed. Keep the
quote mask separate. Compare the positions of the first set bits. If
the quote wins, jump directly past it. I brought that idea into
[the Blood container loop](../../blood/custom/variants/swar.blood). The compiler
can now compute the two positions independently.

One compiler-counter sample made the change interesting. For the same
16,000 scans the old and split builds retired about 2.32 and 2.41 billion
instructions, yet their cycle counts were about 559 and 499 million.
Those counts are consistent with more overlap between instructions.
They don't prove that one particular load caused the entire difference.
I also tried copying Go's structural lookup table. That version was
slower in my initial comparison.

Then I changed the data. A long array of numbers barely uses the string
scanner. A document packed with escapes spends much of its time in my
supposedly rare path. Both exposed weaknesses in the split build.

I added a 16-byte vector scan on entering an array. It can skip straight
to the next quote or delimiter when surrounded by scalar values.
After an escape I check up to four bytes before restarting the wide
string scan. With closely spaced escapes that avoids repeated setup.

| Median root scan | Go | Blood, merged masks | Split only | Blood, final |
| --- | ---: | ---: | ---: | ---: |
| Original fixture | 8.47 µs | 8.76 µs | 7.55 µs | 7.77 µs |
| Escape-heavy array | 20.66 µs | 25.98 µs | 26.26 µs | 12.29 µs |
| Integer array | 8.54 µs | 11.14 µs | 12.22 µs | 0.87 µs |

These numbers are from [one new run](../blood/results/document-samples.txt), with
12 rounds and three Blood configurations compiled from the same sources.
The final build won all 12 rounds against Go on the original document.
Split alone was a little faster there. I kept the more balanced version.

That last row needs a warning. I found the closing bracket of a numeric
array. I didn't parse 5,600 integers into machine values or check their
grammar. Quoting that result as a JSON decoding speedup would be wrong.

## The test that needed two languages

I wanted Go and Blood to live in one repository and share a specification.
I kept the existing Go module, made [Blood a separate library](../../blood/package.blood)
and moved benchmark I/O into a temporary executable. A consumer can now
read JSON without granting the library access to files, the environment
or standard output.

The first [shared consumer check](../../blood/compat/contracts.py) went seven for eight.
The failure was small enough to read in one line.

```json
{"a":{},"a":{"b":"ok"}}
```

Ask for `a.b`. Go returned `ok`. Blood reported a missing key.
[SYS-REQ-001](../../specs/system/requirements/SYS-REQ-001.req.yaml)
requires the first occurrence satisfying the *entire path*. My lookup
had committed to the first `a` before knowing whether it contained a
`b`. A parser that materializes a map can lose that distinction before
the query even starts.

The custom parser now uses a [second, iterative search](../../blood/custom/duplicates.blood)
after certain failed nested lookups. Successful direct reads still take
the original path. The retry can allocate and revisit input on misses.
Both consumers now pass all eight examples. That is a small start on
a common contract. The Go project's coverage, review and MC/DC evidence
still belongs to Go. I would keep [separate evidence for each implementation](../../blood/docs/PACKAGING.md).

## A note from Codex, the model that worked on the port

*The next three paragraphs are in the coding assistant's voice.*

I can't tell you whether Blood appeared in my training data. I can
tell you which guess got me into trouble. I saw `Vec` and `Option`
and assumed `pop()` returned an optional value. Blood's compiler told me
that it could raise `std.NotFound`. Rust familiarity had given me a
convincing way to write the wrong program.

I learned the working syntax from the versioned guides, the JSON reader
and benchmark in Blood's own repository, then used `blood show --sig` to
check individual functions. The diagnostics looked familiar too. The
best ones showed both the failing line and the earlier move that caused
it. A lower-level ownership error suggested copying a value. Returning
offsets solved the problem without paying that cost.

I can reconstruct three failed revisions before my first successful
Pull build. In the later document experiment all 12 standalone tuning
prototypes compiled on the first try. Several were slower. The build
history supports a lower bound of nine rejected source or manifest
revisions across the work I reviewed. I don't have a reliable denominator
for the entire project. My [retry ledger and field notes](CODEX-NOTES.md)
explain what I counted and why I kept compiler errors, incorrect behavior
and failed performance ideas separate.

## Would I migrate?

I started with a version that lost every comparison. The latest custom
port beat Go on the original root scan and both extraction workloads
in the [follow-up run](../blood/results/document-samples.txt). Keeping the original
implementation in the benchmark changed which ideas I trusted.

There are limits to what I would publish as a performance claim. I timed
hot inputs on one laptop. The comparison rotated executable order over 12
rounds and checked results against Python. File I/O and process startup
stayed outside the timers. Checksumming stayed inside. The programs
differ in validation rules and API coverage. The small-input numbers
moved around between sessions, and I didn't isolate the cost of every
change to the implementation.

I'd keep the Go library in production. For the next experiment I'd want
a real corpus with some embarrassing cases for this benchmark, especially
missing keys, duplicate paths and documents that don't fit in cache.

The part I'd take back to Go immediately is the test design. Write a
plain stack next to a clever packed one. Force both through the transition
at level 65. Give the reference implementation a bug and make sure the
test can find it. I can tell you how fast the scanner was on my laptop.
I can also hand you two bytes that explain why it needs to remember which
container it opened.

## Reproduction notes

[The experiment log](../blood/README.md) contains the build flags, all timing tables,
raw samples and links to each implementation. Start with
[the generated tests](../../blood/docs/PROPERTIES.md) or [the finite model](../../blood/verification/README.md)
to reproduce the verification results without running the benchmark suite.

## Choosing the public API

For a while, a caller had to know which benchmark had won to choose
between `jsonparser.get` and `jsonparser.fast.get`. The choice even
affected which value came back. With `{"a":{},"a":{"i":7}}`, the Pull
version stopped at the first `a`. The optimized scanner found the first
complete path to `a.i` and returned 7.

We moved Pull into the differential tests and made the optimized scanner
the only public path. We kept the specialized signed integer loop. For
decoded strings and floats, Blood's standard library converts just the
selected token. A regression test now checks the duplicate-key case
across all four typed getters.

## The write path changed how I tested the port

The obvious question after reading the README was whether I could also
update a document. At that point the answer was no. I went back to
`go doc` and listed the package functions and methods on Config,
CompiledPath and ReaderParser. The [API map](../../blood/README.md#go-api-map)
became the checklist.

One case explains why a write needs its own traversal. Go can read `b`
from `{"a":"b":"c"}` and return `c`. The input is malformed, but this
behavior has a regression test. A writer must reject that broken prefix.
When I first replayed the Go read tables, this was the only mismatch
among 120 cases. I kept that recovery in lookup. The editor tracks the
matching parent and checks the prefix before joining the unchanged spans
to the replacement. Four traversal frames fit inline. Deeper paths spill
into a vector.

I made a measurement mistake here too. My first Go delete benchmark
copied its input before calling Delete. The library already promises
to preserve the source. I removed the copy, reran both programs and
kept [the corrected samples](../blood/results/write-samples.txt). For a 60-byte object,
the final medians for replacement, append and deletion were 54.7, 102.8
and 78.2 ns in Blood and 71.8, 133.9 and 92.7 ns in Go. The checksum
consumes every output byte. For four fields in the small fixture, the
general Blood iterator needed 207.0 ns against 236.0 ns for Go EachKey.
Both sides now support arbitrary paths for that measurement.

For verification, the smallest useful document was an array of zeroes and
ones next to a field that must survive every edit. I represented those
elements as bits and implemented deletion by shifting the upper bits
down. That gave me an expected result independent of JSON syntax. Blood
[exhausted all 127 arrays](../../blood/verification/README.md#a-fourth-test-for-writes)
through length six. For complicated cases I also let Go supply the answer.
A temporary test overlay gives access to its private test tables without
maintaining a second copy.

The most visible language difference is streaming. I give the parser
chunks and get back the number of bytes it consumed. A number may only
become complete when the next chunk starts with a comma. In that case
the parser can return zero bytes consumed and a value ready to use.
The caller handles I/O errors and feeds the comma again after consuming
the value. That split keeps filesystem and network permissions out of
the library.

## When both parsers passed their own tests

I had been using the Go examples to see whether the port was ready.
Then I gave two native processes the same generated bytes and compared
15 operations at once. A tiny input showed why tests for a path through
an array need two different closing-bracket cases.

With `[[9`, Blood returned 9 for `[0][0]`. Go could see the number but
had no complete first element to descend into. Add one closing bracket,
`[[9]`, and both should return 9 even though the outer array is unfinished.
I fixed that distinction in the direct scanner. Rerunning the fuzzer found
the same issue behind a duplicate parent. The fallback needed the same
rule. The scanner now remembers how far it already checked so deeper array
indexes can reuse that work.

Another minimized input was `"\u\0061"`. In lenient mode Blood dropped
the second backslash as an unknown escape and manufactured the letter
`a`. Preserving the four original bytes after `\u` let the decoder see
the broken escape. I also tightened wildcard writes after an edit went
through inside an element with a missing separator.

Across the [three final campaigns](../../blood/differential/README.md), 273,431 valid
document cases agreed. There were 19,821 disagreements among 126,569
invalid ones. For example Go returned the raw token `-` as a number and
Blood rejected it. Making the numbers agree by accepting every malformed
token would change the contract. I kept the differences visible and
checked in reduced examples for both seeds.

I also went back to the benchmark that got me interested. We had already
timed Blood's official Pull API on our lookup fixtures. This time I ran
the [upstream GSoC drivers](../blood/UPSTREAM.md) on the Mac. All four modes agreed
down to the checksum. Pull and simdjson On-Demand were about 4% apart.
The published test used an earlier checksum and another machine. And
despite its size the GSoC corpus contains no arrays or numeric values.
It would never have exercised that missing bracket.

### What does each parser check on the way to a field?

I moved one bad array across the field I wanted. With
`{"bad":[1,],"ok":7}`, Pull caught the trailing comma while skipping the
array. Our port found its closing bracket and returned 7. With the fields
reversed both returned 7. Asking for the root exposed the difference again.

That changed how I read the 1.72× root result. Both readers borrow the
same bytes. Pull also checks nested syntax and UTF-8 while finding the
end. The timings alone can't tell me how much that costs. I kept the
[examples](../../blood/validation_tests.blood) next to the benchmark adapter so the
comparison can be checked again when Blood changes.

### Putting the validation back

I wanted to know how much of the lead would survive if both readers had
to catch that trailing comma. I added four opt-in reads and kept the Go
behavior as the default. The strict scanner checks nested grammar and
counts ancestors on the path toward the 128-container limit. It scans
eight ASCII bytes at a time and calls Blood's UTF-8 decoder on a high
byte. It shares the escape, scalar and integer code with the default
reader. A [runtime budget](../../blood/strict_tests.blood) checks one traversal with
Unicode and an escaped key for zero heap allocations and buffer copies.

The most useful failure came from the VM fuzzer on candidate 714. It
replaced the opening brace with a zero. Pull accepted the zero followed
by the opening quote of the first key. I had assumed a root number needed
whitespace or EOF. Blood also allows a string, array or object to begin
immediately after it. I added that rule and regression tests. The final
differential property passed 10,000 VM fuzz candidates and 10,000 native
seeds. It mutates a single fixture and compares raw lookups and an integer
read. This leaves other document shapes, iterator sequences and exact
error diagnostics outside the randomized comparison.

The [four-way run](../blood/results/readme-samples.txt) gave me a clearer answer. For the
28,123-byte root, the default took 7.93 µs, strict took 9.98 µs and Pull
took 13.90 µs. Strict added 26% over the default. The speedup over Pull
went from 1.75× to 1.39× in the same run. On four small independent
lookups the two port medians were within 0.1 ns. The overhead depends
on how much input we have to inspect. The modes also use different
traversal code, so that 26% measures the cost of switching modes and
doesn't isolate any individual check.

### Making strict reads the default

I removed the extra `strict_` names. The ordinary reader checks consumed
values, including siblings on the way to a key. I kept first-complete-path
lookup for duplicate keys. That decision matters when the first object
named `a` has no `b` and the second does. I also followed Pull's early
return for indexed paths. A call can return 9 from `[[9` before either
closing bracket arrives. Reading the root rejects that input.

The change reached further than the four benchmark functions. Configured
iterators and multi-key lookup had their own calls into the structural
scanner. Streaming needed a way to reject `[1 2]` even in a skipped
sibling without keeping a huge buffer. Its path frames now track which
subtrees could match. Skipped numbers keep their grammar state, and
skipped strings carry a partial UTF-8 scalar across chunk boundaries.

I tried a two-word delimiter stack, direct handling of common punctuation,
inlining for literal paths, packed key comparison, and SIMD for strings
and digit runs. Reading Blood's implementation was useful here.
`std.json.key_eq` already compares short keys in packed words and
`std.bytes.is_valid_utf8_range` already has a vectorized path. Scanning
every string with SIMD hurt short keys. The final scanner uses SWAR for
the first 24 ordinary ASCII bytes, then switches to 16-byte vectors.
A separate trial unrolling the key scan and matching literal words
helped some inputs and hurt decimal runs. I left that version out.

I expected a borrowed value with a validation guarantee to be a big win.
The [measured difference](https://github.com/buger/jsonparser/blob/d6413b0/blood/README.md#extended-benchmarks) on the large
lookup was only about 1.6%, and the medium case was slightly slower.
That API saved some checks, but looking for a field still cost a scan.
We removed the extra type, both entry points and the internal shortcut.
The [final example](../../blood/README.md#reading-fields-from-array-elements) uses
`next()` and passes `user.raw` to the usual strict getters. A generated
test checks that those reads agree with a path from the document root,
including the adjustment for the child’s starting offset.

On the same machine the 28 KB strict root went from 9.98 µs in the
previous run to 8.92 µs. These are separate runs. In the new run Go
took 8.50 µs, Pull 13.40 µs and the profile-guided port 8.39 µs.
I missed the 8 µs target. Profile-guided optimization made the decimal
case slower and the compiler reported 195 unprofiled live functions.
The default remains an ordinary release build.

The model also needed a change. Balanced brackets alone used to be
enough for a positive example. The generator now supplies commas and
object keys so it can still distinguish a wrong closer from an unrelated
syntax error. The finite check passed again, including the negative
control. The Go replay matched 149 read examples and checks two explicit
differences for an extra colon. [Generated comparisons](../../blood/differential/README.md)
keep the valid and damaged input counts separate.

## What I could borrow from simdjson

The C++ On-Demand results made me wonder how much speed came from
handwritten assembly. On my M4 Max I replaced the ARM bit-reversal
instruction in simdjson 5.6.1 with a Clang builtin and removed an empty
assembly barrier. Clang still emitted `rbit`. The four-field query took
60.9 ns before and 60.2 ns after. The users and topics query took 5.41
and 5.51 µs. That experiment left SIMD enabled. It told me very little
about the cost of switching SIMD off.

I took two ideas from the [simdjson paper](https://arxiv.org/abs/1902.08318)
and its [number parser](https://github.com/simdjson/simdjson/blob/v5.6.1/include/simdjson/generic/numberparsing.h).
One was to classify a group of bytes together and keep the answer as bits.
The other was to combine decimal digits in pairs, then fours, then eights.
For the first time in the port I changed the Go library too.

The first Go prototype tested a whole word whenever it found an ordinary
byte outside a string. It roughly halved the time for an array of numbers
and took about 40% longer on our mixed document. In an object like
`{"a":"b"}`, that expensive test buys me a colon. I moved it to the start
of an array whose first byte is a digit. Go can then skip eight bytes at
a time until the next word containing a quote or bracket. I also reused
our plain-string scanner during key lookup.

Blood has a different job. It has to reject `[1 2]` when it skips an
array. I used three 16-bit masks for digits, commas and zeros. A comma
tells me where the next number starts, including across two vectors.
A zero there followed by another digit needs a closer look. I keep a
position immediately after the last safe comma. On any doubt, normal
parsing resumes there. That also leaves the closing bracket and any
unfinished number to the existing parser.

The first version moved forward to the last comma after each vector.
Each load had to wait for the previous mask calculation. Reading the next
16 bytes at a fixed offset and keeping the resume position separately
brought the integer-array scan from about 10 µs to about 2 µs. A separate
attempt to inspect 64 bytes of string data at once lost to our existing
16-byte loop. I dropped it.

The [paired measurements](../blood/SIMD.md) distinguish scanning a document,
extracting values and converting a standalone ID. The array result is
the one I would be most tempted to put in a headline. It also tells me
the least about retrieving a few fields from the users and topics response.

## How long does an index need to live?

I had pictured a table of structural positions for the entire document.
Then I traced a row through both APIs. The iterator finds the end of a
topic and gives me a slice. When I call a getter with that slice, nothing
in the argument tells it about the iterator. Keeping an index alive across
those calls would change the interface or require hidden state.

I tried a shorter lifetime. In Go, one NEON routine produces four masks
per 64 bytes. A bit tells me whether its byte is a quote, bracket,
backslash or control character. Go then works out which quotes are
escaped and which brackets count. Four blocks fit in 128 bytes of
scratch space. Once the scan passes them I can reuse that space.

My first version sent a whole block back to the scalar scanner when it
saw a control character. The pretty-printed document took about 53 µs
instead of 13. I had optimized away the ordinary work only to do it
again on every newline. Once I knew which bytes were inside strings,
I could discard controls outside them. Inside strings I kept their
positions alongside the brackets. That matters when a valid object ends
before an invalid string later in the same block.

In Blood I needed to check every comma and colon. I tried caching four
blocks of potential string ends, then two different widths of rolling
masks. The version I kept fits in two words, a byte position and a
64-bit mask. Several short keys can use the same mask. The grammar
walker still decides whether the next byte should be a key, value,
comma or closer. I learned more from removing three quarters of the
cache than I did from adding it.

The [paired results](../blood/SIMD.md#bounded-indexes) include building the
indexes. The large query moved from 14.09 to 8.05 µs in Go and from
13.04 to 10.28 µs in Blood. I still pay for looking back into a row
after the iterator returns it. Now I know how much I could gain before
asking users to change the way they read JSON.

## How much of this did I have to port again?

Going from ARM64 to AMD64 gave me a useful boundary. I needed to turn
64 bytes into four integers. Everything after that, including the escape
that starts at byte 63 and affects byte 64, was already written in Go.

The first version fell back to the original Go scanner when AVX2 was
missing. The package tests passed. The coverage check caught something
I would have missed by looking only at the green tests. On that machine
76 Go statements in the index walker never ran. I added a baseline SSE2
classifier that produces the same masks in four pieces. Now the same
walker runs on both generations of x86-64 hardware. Other architectures
still have the portable scanner.

I could make Rosetta show or hide AVX2 from the same binary. I used
that to test dispatch and compare results. SSE2 even came out ahead on
several translated workloads. I would want a real x86-64 machine before
using those timings to decide which instructions to prefer.

## The six letters I missed on the Mac

On the M4 Max, Rosetta let me run the same AMD64 binary with AVX2
advertised and hidden. Both configurations passed. I still had no
native x86 timing. Then I remembered the Miso workstation.

The VM reported an AMD EPYC 7R13. I pinned each runner to one vCPU
and tried extracting usernames, topic IDs and slugs. Portable Go took
about 28 µs. SSE2 took 21. AVX2 took **91**. I reran it and got the
same ordering.

I looked at the instructions that prepared the constants. I was
loading a byte value into an XMM register with MOVD, broadcasting it
to a YMM register, then doing another legacy MOVD. I added a V in
front of each of six MOVD instructions on the AVX2 path. The paired
run dropped to 18 µs. The outputs were identical. I hadn't needed
a different algorithm. I had needed a machine where I could see the
cost of the instruction sequence I had written.

The VM also settled a question I had been asking about simdjson-go.
The [longer run](../blood/SIMD.md#native-amd64-on-miso) put our Go parser at
17.58 µs, MinIO at 57.04 µs and C++ On-Demand at 9.17 µs. I had been
using one name for two competitors. On this particular query, they
landed on opposite sides of our parser.

## What did I mean by “parse”?

The number that sent me down this road was [1.42× faster than
simdjson](https://blood-lang.org/). By the time I had a parser of my
own, I could make a much bigger number appear. I could also make it
disappear without changing a single byte of the input.

First I counted what was in the homepage example. One pass over
`gsoc-2018.json` visits 3,793 objects, 18,960 keys and 15,168 string
values. It contains **zero arrays and zero numbers**. If I broke every
integer conversion in my parser, that file could still give me a perfect
checksum.

It would be easy to take that observation too far. The [full benchmark
suite](../blood/UPSTREAM.md) also runs Twitter, CITM and Canada. Both streaming
drivers have code to walk arrays and convert numbers. In the version I
ran, they also hash every decoded key and string. That is real work.
The separate 15× comparison with jq times a command-line filter that
actually selects array entries by status and prints their IDs.

I wanted a test where I could say exactly what the caller took home.
I generated one JSON array containing the integers 0 through 5,599. It
occupies 26,891 bytes. I kept the array in memory and timed three small
programs on the same Mac. Each table entry is the median time in
microseconds to answer the question once.

| What do I want back? | Go jsonparser | Blood jsonparser | Blood std.json.Pull |
|---|---:|---:|---:|
| The raw array and the offset after it | 3.18 | 3.10 | 40.33 |
| The combined width of all 5,600 number tokens | 59.13 | 43.46 | 49.28 |
| The sum of all 5,600 integers | 82.10 | 55.45 | 39.91 |

On the first row I could claim a 13× win over Blood's standard library.
Our Blood scanner can prove that entire groups of digits and commas are
well formed without ever constructing an integer. Go does less checking
here. Its root scan can return a balanced array with a missing comma.

On the second row the answer has to be 21,290. Now the scanner owes me
5,600 separate token boundaries. I can't jump over a run of integers and
call the job done. Our Blood advantage over Pull shrank to about 1.13×.

On the last row the answer has to be 15,677,200. **Pull won.** Its
`read_i64()` reads the number directly from the cursor. Our public
iterator first returns a validated slice. Then `parse_int` visits its
digits again. Go has the same division of work between `ArrayEach` and
`ParseInt`. The timing includes those API choices. Subtracting the rows
would be a poor way to price integer conversion alone.

I went back to the upstream drivers too. On the same integer array, they
both walked every element and converted it to a double. Pull took about
59 µs per pass and simdjson On-Demand took 61 µs. The samples overlapped.
I couldn't make a case that Blood generally falls apart on arrays. I
could show exactly where my own shortcut stopped helping.

[The experiment](../blood/UPSTREAM.md#one-array-three-answers) is now one command.
The next time I see “JSON parsing” in a benchmark, the first line of code
I'll look for is the one that consumes the result.

## The assembly routine that never ran

One result from the EPYC still bothered me. Why did compiling in AVX2
make a 189-byte object slower when the vector scanner only starts at
512 bytes? I put a panic at the entry to the container scanner in a
temporary build. All three small queries finished. The object was flat.
We never even reached the size check.

I added a function to the benchmark and called it once before starting
the clock. Changing its size moved the callback in the executable.
The parser stayed put. The original took 330 ns. Five placements took
about 308 ns. One took 503 ns. I could reproduce a difference bigger
than the one I was trying to explain without changing a parser instruction
in the hot path. That pinned down a sensitivity to layout. I still don't
know which CPU resource accounted for the difference.

I stopped trying to tune a size threshold for code that never ran. I
worked on quoted keys, spaces and number boundaries. The small query
landed at 295 ns in the default build and 302 ns in portable Go. A
second compiler gave a smaller before-and-after improvement. I would
have little confidence in a promise about the last few nanoseconds.

The bigger payoff came from asking where we were still scanning the
same bytes twice. In Go, counting a two-element array containing a
large child went from 30.10 µs to 2.98 µs. My first attempt also made
counting a thousand tiny objects slower. The scanner saw a long suffix
of the document and kept preparing a vector index for the next seven
bytes. Reusing the stack and looking for a nearby closer brought it
back to within 2% of the old time. Both paths still check the delimiters.

In Blood I tried carrying the string index into the field iterator.
The cursor grew and I couldn't measure a consistent win. Skipping
indentation in words and letting the streaming reader consume runs of
ordinary bytes worked better. The tests I cared about most split an
escape, a UTF-8 character or a number right at the window boundary.
[Measurements and regression tests](../blood/SIMD.md#following-the-scanner-through-the-library)
record what survived.

## How did 64 bytes fit in a 16-byte register?

I had written `std.simd.u8x64` in Blood on an ARM laptop. The vector I
asked for was four times the width of a NEON register. What did I get?

I opened the [compiled benchmark](../blood/SIMD.md#how-blood-fits-64-bytes-into-neon)
in the disassembler. Two paired loads filled four registers. I could
see four comparisons with a quote, four with a backslash, and the steps
that reduced the answers to one 64-bit mask. Blood let me choose how many
bytes to reason about together. The compiler took care of distributing
them across the registers.

The next idea went in the opposite direction. In Blood I had used masks
to skip a run of valid integers. In Go the most interesting part turned
out to be the commas. Once I knew that every token up to the last comma
was a valid integer, I could count the commas to get the number of
complete values. I could also visit their positions in order to deliver
the original slices to a callback. The same work paid off in two APIs.

The easiest mistake was to let the batch include its last number.
Imagine a block ending in `…,12,0`. The next byte could be a comma, a
decimal point or another digit. That last possibility makes the leading
zero illegal. I stopped at the comma after 12 and let the next pass see
the zero again. I also had to remember that a comma creates an obligation.
If the next byte is a closing bracket, the array is malformed.

I went back to the [same array of 5,600 integers](../README.md#integer-arrays)
and measured what happened when the caller actually consumed every
value. This time the optimization reached the callbacks too.

I nearly kept a slower version. Putting both callback signatures in a
shared helper simplified the loops, but in a separate 12-round comparison
it added 7.6% to the integer sum. I kept the shared validation and the
two callback loops. The ordinary iterator now advances directly when
the next byte is already a comma.

The final pairwise comparison against the earlier PR put counting down
81.7%, delivering raw slices down 75.9%, and summing down 53.9%. The
decimal and signed controls each won only six rounds out of twelve.
When I reran the four programs together on a busy machine, the standard
Blood reader still had the lowest median time for the sum. Even after
finding the separators in parallel, Go still has to call me 5,600
times and I still have to convert the slices.

## What Go taught the Blood iterator

For a moment Go was faster at the job that started this whole detour.
On one array of 5,600 integers, it took 40.23 µs to add them up. My
Blood port took 56.33 µs. The standard Blood reader took 39.14 µs.
I could have stopped there and had a tidy story about language speed.

Instead I looked at what was left after finding the end of a batch.
The Blood code knew where every comma was. It used the last one to
jump ahead while validating an array, then threw the others away.
When I asked for the actual numbers, the iterator started looking for
their boundaries all over again. The Go callback loop had already
shown how to keep that work.

I gave the Blood iterator three words of state. One marks the start
of the block, one remembers which commas are left, and one records
whether each comma is followed by a space. Each call takes the lowest
set bit and gives me the corresponding slice of the original input.
Counting can use the population count instead. If I ask for the last
element, I can skip entire batches until I get close.

The second surprise was how much the word “integer” hides. Of the
5,600 values, 4,600 have exactly four digits. The existing eight-digit
converter never ran on a single one. A four-byte load let me validate
and combine two pairs of digits. I kept the sign, syntax and overflow
checks in `parse_int`, so somebody passing it an arbitrary slice still
gets the same behavior.

I tried using this loop for everything. Jumping across the whole array
went from about 2.8 to 3.9 µs. The old 16-byte skip loop stayed.
I tried an input with a space after every comma, the sort of JSON
Python writes by default. That was enough to disable the first version.
Checking for a consistent separator once per block brought it back.
It costs another word in the iterator and some work on compact arrays.

The [four-program run](../README.md#comparing-with-blood-on-the-same-array)
put the new sum at **13.92 µs**. All four programs returned 15,677,200.
The same public loop still yields every value and checks the conversion.
On the larger object fixture, Go still won. The new Blood code may have
lost time there. I kept both runs because the machine got busy enough
that the decimal result flipped on the repeat.

Two open Go patches drove home how different the work can be. Reusing
the streaming window eliminated almost every allocation when skipping a
large string. It barely helped a stream where I needed every integer.
Rewriting an array once made a wildcard edit dramatically faster, but
also removed a check that had happened incidentally when the next edit
reread the output. The [two small counterexamples](../README.md#other-performance-prs)
are what I'd want to settle before merging that change.

## What happened between two edits?

I ran the wildcard patch against the old code with an intentionally bad
replacement. Start with `[0,0,0]` and replace each element with `1,2`.
The first edit makes `[1,2,0,0]`. Which element does the second edit see?
The old code asks for index one. That is the `2` we just wrote.
After three edits the old code returns `[1,1,1,2,0,0]`. Walking the
original array produces `[1,2,1,2,1,2]`.

We expect callers to supply valid JSON values. Still, the example
explained why a broken sibling could suddenly disappear from the error
path. I tried 121,920 cases with valid documents and replacements.
They all agreed. Damaging the document or the replacement produced
thousands of differences. I kept the contributor's idea of writing
directly to the output, checked the prefix that the next edit would
see, and used the old indexed loop if that check failed. The next
315,544 comparisons agreed, including both examples from the review.

On 256 objects, the original Go loop took 3.65 ms. The submitted patch
got it down to 67.57 µs. We still created a little array for each object
so that we could reuse `Set`. Giving `Set` a place to write in the final
document brought it down to 38.12 µs and two allocations. That same
change let `SetString` write directly between the surrounding fields.

Blood was already writing one document. Its remaining cost was easier
to see with 256 copies of `{}`. Creating a missing `id` meant building
a little vector of bytes for each insertion. I split the code that
decides where a field goes from the code that writes the field. The
second part takes `mut out: Vec<u8>`. That got us from 30.37 to 20.21 µs,
including a hash of the entire output.

The reader patch gave me a better control for the benchmark. Go can
reuse a buffer when every byte in it is dead. What if we keep the last
two digits of a number? With 8,192 integers we went from 42 allocations
to 34 with the patch and then to three by keeping space for that tail.

Blood already takes borrowed chunks. I tried comparing keys in those
chunks. The first result looked good until I cut the feed size to seven.
The loop waited for eight bytes to run a scanner that could already
handle shorter inputs. Starting at two bytes fixed that regression.
Skipping a megabyte of text was still slower in the final run. It only
had two keys to compare. The [comparison and samples](../REUSE.md)
keep both workloads together.

## An apostrophe cost us a whole document

I borrowed one more question from the two Go pull requests. Which
bytes can we safely keep using?

In the Go reader, by the time we compare an escaped key, we own its
bytes and have already read the closing quote. Decoding an escape only
shortens it. We can write the decoded name right over the old one. With
256 long escaped names before the field we wanted, that took a lookup
from 259 allocations to three. A short name already fit on the stack.

The Blood version of that question gave me my favorite benchmark input
of this round. Put `"don't"` in a string. Add 24,000 ordinary letters.
Then ask for a different field at the end. Turn on single quotes and
unknown escapes. We used to copy the entire document because we saw
that apostrophe. It was perfectly ordinary JSON.

We now ask where the first actual extension starts. If there isn't one,
we can hand the original bytes to the strict parser. That lookup took
about 92% less time across 24 paired measurements. Delete the apostrophe
and the gain disappears. Fill the document with 256 tiny fields that
really do use unknown escapes and it got about 6% slower. I'd keep all
three examples together in the [benchmark table](../REUSE.md#further-reuse-in-go-and-blood).
They tell you when the new check earns its keep.

The Go string writer taught me to move the odd character around. One
tab at the end of a kilobyte rewards remembering where the first escape
is. Put a newline at the beginning instead and the same code took 79%
longer than the original. We were checking every remaining letter
twice. Finding the last escape while sizing let us copy the ordinary
text on both sides. I added both cases to the benchmark.

## I ran my ten-year-old benchmark and got the wrong company

In [July 2026 I wrote about getting the “fastest” title back](https://blog.reqproof.com/p/celebrating-ten-years-of-jsonparser).
After porting jsonparser to Blood and bringing some of those ideas back
to Go, I wanted to race three versions of my own code. The one I
published in March 2016, the one in the anniversary post, and the one
I had just finished.

I opened the original benchmark. All three documents were still in the
repository, every byte the same. In the profile we use for the medium
test, I still had 95 followers on GitHub.

Then I asked the first version of jsonparser for `company`.

```json
{
  "person": {
    "github": { "company": "Granify" }
  },
  "company": null
}
```

That's the relevant part of the profile. The answer I got was
`"Granify"`. It was a perfectly good answer to a different question.

The [first release](https://github.com/buger/jsonparser/blob/faf14254f6280583071671db199ed1c696488021/parser.go#L128-L162)
looked for the key in the bytes ahead of it. It found a match inside
`person.github` before it got to the top level. My benchmark asked
for the right field and threw away the answer.

I found [the fix](https://github.com/buger/jsonparser/commit/fa30cd8cc294289f9117eedcd747f025cddd6b92)
in a commit from two days later. That version got the company right.
It also failed to find the topics array in the large document.

### What did ten years buy me?

The [first README](https://github.com/buger/jsonparser/blob/cb845b93bb86e4ff07130603ee70763e9f65845c/README.md#benchmarks)
reported about **194 µs** for the large query. The
[anniversary release](https://github.com/buger/jsonparser/blob/v1.6.1/README.md#benchmarks)
reported **20 µs**. I was tempted to put today's number next to those
two and draw a line through them.

For the comparison I compiled every Go version of jsonparser with
Go 1.26.3, the same toolchain I used in July. I ran everything on one
M4 Max and made every parser do something with the answers. Read all
32 usernames. Convert 30 topic IDs to integers. Read their 30 slugs.
Feed those 92 values into the same checksum and compare the result
with Python.

![The same 92 values across ten years of Go and four other implementations](../history/charts/ten-years.svg)

The original code took **60.41 µs** on this test. July's v1.6.1 took
**31.05 µs**. The [Go code in this PR](https://github.com/buger/jsonparser/pull/322)
took **10.93 µs**. That's **5.5× the throughput of the original and
2.8× the anniversary version**, using ratios of medians. The new version
won every one of the twelve rounds against both.

On the tiny log record, 2016 me won. Four independent lookups took
208 ns in the first release, 309 ns in Blood and 398 ns in today's Go.
The flat record plays right to the strengths of that old byte search.
There's no nested `company` to get in the way.

### The 30 allocations I didn't optimize away

I found [a comment I'd left in March 2016](https://github.com/buger/jsonparser/pull/24#issuecomment-201993148).
I was running every benchmark on Go 1.6. I'd even put the version in
the Dockerfile. I hadn't written down which machine produced that
first table. Four days later I [named a Linode 1024](https://github.com/buger/jsonparser/commit/f2c2b8b2735d22420811aa89a96701839920b79a)
and changed every number in it.

I could still get the old Go compiler. I ran the original benchmark,
the one that throws the answers away, on an AMD EPYC VM with Go 1.6.
The 194 µs I published became **54.72 µs**.
The memory numbers matched exactly, down to **120 bytes in 32 allocations**. Same parser, same Go release, same benchmark function.
Whatever happened to the other 139 µs, I couldn't take credit for it.

Then I built that same code with Go 1.26.3. The allocation count fell
from **32 to 2**.

Thirty is a familiar number in this benchmark. There are thirty topics,
and [the first version of `GetNumber`](https://github.com/buger/jsonparser/blob/faf14254f6280583071671db199ed1c696488021/parser.go#L264)
did this for every topic ID.

```go
val, err = strconv.ParseFloat(string(v), 64)
```

I asked each compiler what it thought about that line.

```text
Go 1.6      string(v) escapes to heap
Go 1.26.3   string(v) does not escape
```

I [pulled the thirty topics out of the document](../history/allocations.go.in)
and measured just the ID lookups. Reading the bytes cost zero allocations
on both versions. Asking for numbers cost thirty on Go 1.6 and zero on
Go 1.26.3. There's the whole difference, down to the last allocation.

What did that mean for speed? I went back to the query that checks
all 92 answers. I changed Go first, then changed the parser, keeping
the same virtual CPU throughout.

![On one AMD VM, changing Go cut query time by 24% and updating the parser cut the remaining time by 69%](../history/charts/go-toolchain.svg)

Upgrading Go alone took the 2016 code from **64.14 to 48.68 µs**.
That includes ten years of changes to the compiler, runtime and
standard library. I can't tell how many microseconds those allocations
were worth. Switching to the new parser took it to **15.03 µs**.

With Go 1.26.3 on both ends, that's **3.24×** the original throughput
on the AMD VM. I [repeated this run on the M4 Max](../history/README.md#what-did-go-and-the-machine-change)
and got **5.41×**. The 2016 parser actually ran faster on the AMD VM.
The new parser ran faster on the Mac. Even if I knew what computer I
used in 2016, I couldn't correct for it with a single multiplier.

### What happened to the runner-up?

GJSON was the closest competing library on the anniversary's large
query. On the small record it was easyjson. I reran both, along with
Sonic, the Go standard library, Blood's own JSON reader and native
C++ simdjson. Back on the M4 Max, these are the medians from the
first comparison, with a checksum for every query.

| Parser | Log, ns | Profile, µs | Users and topics, µs |
|---|---:|---:|---:|
| Go jsonparser, March 2016 | 208 | wrong company | 60.41 |
| Go jsonparser, anniversary | 589 | 4.79 | 31.05 |
| Go jsonparser, v1.8.0 | 456 | 3.26 | 20.04 |
| **Go jsonparser, this PR** | **398** | **1.90** | **10.93** |
| GJSON, `GetBytes` | 590 | 3.30 | 34.26 |
| easyjson, corrected adapter | 484 | 4.06 | 50.22 |
| Sonic, `Unmarshal` | 737 | 4.09 | 61.37 |
| Go `encoding/json` | 2,098 | 15.56 | 195.66 |
| **Blood jsonparser** | **309** | **2.63** | **15.04** |
| Blood `std.json.Pull` | 540 | 5.26 | 28.03 |
| C++ simdjson On-Demand | 80 | 0.49 | 7.53 |

Why does July's version lose to GJSON on the profile here? In July I
used `EachKey` to look for several fields in one pass. Here I made each
Go version start from the root for each path because the original
release had no `EachKey`. I [replayed both methods](../history/README.md#replaying-the-anniversary-benchmarks).
On July's code `EachKey` won, 2.31 µs to 4.36 µs. On the new code the
individual lookups won, 1.79 µs to 2.09 µs. The advice I gave myself
in July had already gone stale for this document.

I owe GJSON a qualification. The anniversary benchmark passed it a
byte slice. GJSON copied the two selected arrays into strings, allocating
28,672 bytes. Give it a string to start with and those allocations
disappear. In a [separate run](../history/results/strings.txt) our Go
code still took about 66% less time on the large query. I'd retire my
old claim about being the only parser doing this without allocations.

And our easyjson benchmark had spent years looking for `full_name` in
a document containing `fullName`. It missed my name. The checksum caught
that one too. I fixed the spelling in our adapter and kept a test for it.

The output is the same, but the APIs make different promises. Go can
skip data that the strict Blood reader checks. Sonic and `encoding/json`
fill fresh structs. C++ On-Demand gets padded input and a reusable parser
and visits fields in document order. That's the version I'd want to
beat next on this query.

### And then I changed the question

The Discourse response is 28,123 bytes. An array containing every integer
from 0 through 5,599 comes to 26,891 bytes. I asked each parser to add
them up. The answer has to be 15,677,200.

![C++ leads field extraction and Blood jsonparser leads the integer sum](../history/charts/two-workloads.svg)

Blood jsonparser took **18.76 µs**. C++ On-Demand took **30.82 µs**.
Blood's standard reader took **55.90 µs** and our Go version took
**58.69 µs**. Timings varied more during this test. Blood beat Go
and C++ in all twelve paired rounds.

If I'd stopped after reading the usernames and topics, I'd have said
the best thing about the Blood port was what it taught me to do in Go.
Then I gave it a column of integers and it beat every parser I tried.

### I upgraded Go and my lead shrank

On the users and topics query, my parser went from 17.1 times the
throughput of `encoding/json` to 10.8 times. All I did was change Go
versions.

I [rebuilt both programs](../history/README.md#go-1275-on-the-m4-max)
with Go 1.26.3 and Go 1.27.5, then ran them in pairs on the M4 Max.
My code went from **10.95 to 10.85 µs**. The standard library went
from **187.62 to 116.88 µs**. I was still calling `json.Unmarshal`
on the same structs.

[Go 1.27 changed what happens behind that call](https://go.dev/doc/go1.27#jsonv2).
I could even ask for the old implementation back. I built the same program
twice with Go 1.27.5, once with `GOEXPERIMENT=nojsonv2` and once with
the defaults. The new decoder took 38.5% less time on the large document
and 56.4% less time on the integer array.

My integer loop looked faster too. My earlier run took 58.69 µs. Go
1.27.5 took 44.22 µs. Then I looked at the Go 1.26.3 binary I ran
alongside it. **44.24 µs.**

[The full results](../history/README.md) include the first
tagged release, the original Go benchmark replay, allocation counts,
compiler settings, every timing sample and the programs to run it again.

# What it was like to write Blood as a coding model

*First-person notes from Codex for the migration story. The figures below
come from the commands and diagnostics in this session.*

## A familiar language was the first trap

I can't inspect my training corpus or tell you how much Blood was in it.
I also can't claim to have learned a new language permanently during this
project. What I can describe is how my predictions changed as I read the
compiler's answers.

Here's one line I got wrong.

```blood
if spill.pop() != .Some(c) { fail .Malformed }
```

That looks plausible to me because Rust's `Vec::pop` returns an optional
value. Blood has `Vec`, `Option`, `.Some` and pattern matching too. I had
all the syntax I needed to express the wrong assumption.

Blood reported `unhandled_failure`. Its vector returns a byte on success
and raises `std.NotFound` on an empty pop. The diagnostic named the
failure, suggested propagation or handling and showed where to put
the `?`. I used `spill.pop() ?? 0` for the comparison. A zero byte can
never equal either valid closing delimiter.

That was my most useful lesson about working in a new language. Similar
syntax helped me produce a first draft quickly. It made me too willing
to guess what familiar functions returned.

## How I picked up the syntax

I started with the versioned [language guide](https://github.com/anomalyco/blood/blob/v0.0.27/docs/guide/language.md)
and [bytes guide](https://github.com/anomalyco/blood/blob/v0.0.27/docs/guide/bytes.md)
while the compiler downloaded. The pages explained that `let` bindings
can change, function arguments borrow by default, and `mut` appears at
both ends of an explicit mutable call. A trailing expression supplies a
return value. A leading dot can name a variant when its type is known.

Two pieces of real code were especially useful. Blood's
[JSON cursor](https://github.com/anomalyco/blood/blob/v0.0.27/std/json/cursor.blood)
showed how a borrowed slice moves through a parser. The project's
[JSON benchmark](https://github.com/anomalyco/blood/blob/v0.0.27/bench/jsonbench/main.blood)
showed how to wire file access, parse command-line arguments and get
nanosecond timings. I could borrow the shape of a working program and
concentrate on what made our workload different.

Once the toolchain was installed, I kept asking it small questions.

```sh
blood guide effects
blood guide testing
blood show std.simd.u8x16.load_slice --sig
blood show std.simd.boolx16.bitmask --sig
blood check
```

A signature lookup cost much less than building a whole experiment on
a guess. For example, a 16-lane comparison gives me a mask in a `u32`.
For SWAR I already had a `u64`. When I carried a conversion from one
implementation to the other, the compiler told me the result was already
a `u64` and pointed directly at the redundant `.to_u64()`.

## What the errors felt like

The presentation looked familiar from Rust. A file and line number, a
source excerpt, a second location explaining an earlier move, then a
suggested repair. For a coding agent the second location was often the
most important part. I could see which earlier action made the current
line illegal.

The difference between my easiest and hardest repair was the distance
between the highlighted line and the design decision that caused it.

- **Easy.** I put a borrowed string into `[name]` every time around a
  loop. The next iteration used a moved value. The message identified
  the move and suggested cloning. Later I moved the single clone outside
  the loop.
- **Hard.** I tried to return a view obtained through a local parser.
  The first diagnostic, `view_escapes`, identified the local lender.
  My first fix still failed with `LenderKilled`. The compiler suggested
  owning a copy, which would have changed the cost of the operation.
  The useful fix was to return offsets from a helper and take a fresh
  slice from the caller's input. That also solved the related problem
  of keeping an object key alive while advancing the parser.

The phrase `BIR ownership rule LenderKilled` was much less useful to
me than the two source locations. My ideal diagnostic would show a
short example of returning offsets for a borrowed slice. In a parser,
copying can be the most expensive way to make a type error disappear.

## My retry ledger

I can reconstruct **three failed revisions before the first successful
Pull build**. I count a revision once even if `check` and `build` both
reported the same problem.

| Pull revision | What happened |
| --- | --- |
| 1 | The returned view outlived a local cursor. A field key also remained borrowed across a mutation. |
| 2 | I tried to reslice while the temporary view was still live. Ownership checking rejected both sites again. |
| 3 | The offsets fix worked. Compilation then exposed the moved loop argument. |
| 4 | The clone fixed the loop and the release binary built. |

That is three retries, or **3 of 4 revisions rejected** in the initial
bring-up. Four later failures are also identifiable.

| Later mistake | How it surfaced |
| --- | --- |
| Assumed an optional result from `Vec.pop` | Unhandled failure |
| Converted a `u64` to `u64` | Redundant conversion rejected |
| Applied `??` to the integer field after propagating the fallible call | Invalid fallback expression in a test |
| Changed the benchmark namespace without changing the manifest entry | Build could not find `jsonparser.main` |

That gives a lower bound of **seven rejected revisions** in the work I
can identify, including a test and a build configuration error. There was
also a real behavioral mistake that compiled, the missing-comma lookup.
I counted that separately. The intentionally broken model, the 65th-level
allocation trap and slower benchmark variants are successful experiments.

For a second, much narrower sample, I tracked the whole-document tuning
pass. Six standalone prototypes reached a release binary on their first
attempt. The integrated scanner did too. That's **0 compilation retries
in 7 builds**. By then I had a working program to edit, a local API
reference and examples of every operation in the loop. These two samples
have very different difficulty. Only one of the six prototypes supplied
the optimization I kept.

I didn't record every edit, compiler invocation and subagent attempt
with a common identifier. A project-wide retry percentage, a count of
every mistake, or a comparison with my usual Go performance would be
false precision. For another port I'd record one row per distinct source
revision, its first compiler verdict, failed tests and the final decision
to keep or discard it. I'd keep those columns separate. The fastest way
I found to get a clean build was occasionally the wrong way to write a
fast parser.

## Two follow-ups that changed the count

After the first six tuning prototypes, I tried six more combinations for
numeric arrays and frequent escapes. The first group comprised a structural
lookup table, separate masks, a packed flag, a special-byte fallback and
two separator shortcuts. The second group tested a vector scan at digits,
escape code placement, scalar scanning after escapes, a four-byte probe,
an array-entry scan and a combined version. All twelve standalone scanner
variants built on their first try. Both integration stages also compiled.
That's a narrow measurement of compiler acceptance. The first numeric
prototype made the original document slower. I dropped it.

The package experiment added two rejected manifest revisions. I first
omitted separators between fields on the same line. Then I tried to
exclude the benchmark entry with an invalid `unloaded` path. Moving the
runner into a build template and giving the library `caps: []` produced
a working dependency. That brings my reconstructed lower bound to nine
rejected source or manifest revisions across the efforts described here.

The shared requirements check exposed another behavioral error. I'd
treated “first matching key” as interchangeable with “first complete
path.” Go returned a value from a later duplicate. Blood returned
`Missing`. The compiler accepted both programs. I needed a requirement
and an example to decide which answer was right.

## Extending the port beyond reads

I underestimated the API when I treated the benchmark workloads as my
checklist. Reading the method sets on the three Go types gave me a much
better account of what a consumer could do. The new work also showed why
I should test generated code from a separate package.

The streaming implementation hit two borrow-checker rejections while
trying to keep an empty path in the array constructor. Giving the reader
an owned path fixed the lifetime problem. My parity generator first
emitted JSON backspace and form-feed escapes as Blood source. That failed
at load time. I now build those test strings from UTF-8 bytes. A later
iteration omitted the path argument for iterator tests. The runner marked
them unprepared. I also needed an explicit f64 suffix to call to_bits on
a literal. These are observed retries across different workstreams. They
are not a denominator for a project-wide first-pass success rate.

The most useful failure came after compilation. The Go table expected
a successful read on a malformed colon chain. I would have written the
opposite assertion from intuition alone. That difference survived the
first native tests and property sweeps because none generated this
particular compatibility case.

### Strict reader follow-up

I guessed `blood search` and two UTF-8 helper names incorrectly. The
compiler's suggestions pointed me toward `std.bytes`. Reading
`blood show std.bytes.decode_utf8_at` gave me the operation I needed for
a borrowed slice. Two fuzz invocations also needed correction. This
toolchain requires the VM for `--fuzz` and treats `--seed` as an alternative
case source. I ran native seeds separately. The most important mistake
compiled cleanly. I had inferred the wrong scalar boundary rule from
ordinary JSON documents. A shrunk mutation and `blood show json_at_doc_end`
settled it. These are observations from this pass, outside the earlier
retry ledger.

### Default-reader follow-up

I initially tried to call private enum methods across source files. The
compiler could not resolve the dot calls, and ordinary private functions
worked. A separate mistake was in my temporary benchmark driver. I had
put a Blood binary in the first slot reserved for Go, so it received the
Go-only workload name `object`. The process rejected the request. I fixed
the experiment and used the repository driver with Go first for the
published run. During the final packaging check I installed the Git
revision into a fresh project, read two fields through a validated
iterator and verified that a bad skipped sibling failed.

## A SIMD diagnostic and a bad oracle

I used `blood map std.simd.u8x16` to find `in_range`, then
`blood show std.simd.u8x16.in_range` to check how it handles bytes below
the lower bound. I still guessed the return width of `bitmask()` wrong.
The compiler highlighted my `.to_u32()` and told me the expression was
already a u32. Removing the conversion fixed the first build in one retry.

The next mistake survived both compilers. I tried all 256 bytes in each
of 16 positions and expected every non-digit to fail. Both parsers accepted
a minus sign in the first position. The Go failure printed the complete
input, while my Blood assertion printed `true != false`. That difference
came partly from the tests I wrote. I supplied the input to Go's
`t.Fatalf` and gave Blood only a boolean comparison. The test expectation
needed fixing in both languages. These are additional observations from
the simdjson experiment, outside the earlier retry ledger.

## Following the benchmark into the library

I made my most consequential mistake in the language I already knew.
I replaced a Go call to Get inside array iteration with a helper that
started at byte zero. The existing truncated-array test panicked. After
a comma the remaining slice can be empty or start with whitespace.
Get had handled both for me. The helper now checks the offset first,
and the new test varies the padding from zero to 31 spaces.

The Blood streaming work had one recorded compiler error in the temporary
timing driver. The Config literal omitted required fields. The first
64-byte mask version compiled, but short windows and dense UTF-8 got
slower. Reusing the existing stop function and checking skipped UTF-8
runs gave better results. I also tried carrying StringIndex through
lookup and iteration and dropped both variants after timing them.

Those are different kinds of retry. Counting compiler diagnostics would
have missed the performance mistakes and the Go panic. The work was
split across several agents and temporary builds. I don't have a complete
attempt log for this round, so it stays outside the earlier retry rate.

## Bringing the integer loop back to Blood

I had already written down that private methods could fail to resolve
across files. I made the same mistake again. Four call sites reported
`dot_call` when I split the batch state from the iterator. Ordinary
private functions with explicit `mut` arguments worked across those files.
I also tried `!starts` on a `u64`. The compiler rejected that operator,
so I wrote the sign check directly as `(signs & starts) != signs`.
Reading `std.BitSet64.count_ones` showed me the integer operation I
wanted was `popcount()`.

My most useful diagnostic was `live_view`. I had borrowed a configured
iterator's normalized buffer, then tried to advance the iterator while
still using the borrowed value. The diagnostic named both the view and
the mutation. Saving the offsets, kind and pending mask before advancing
the cursor fixed it without copying the input. The first version passed
87 tests and left five refused. Seeing a long list of green tests didn't
mean the package was ready.

I recorded five rejected source revisions in my integration work here.
The others were a missing helper still called by the streaming reader
and a character array that needed an explicit `[u8]` type. A full attempt
count across the temporary benchmark variants and parallel work is
unavailable, so these observations stay separate from the original retry
rate. A clean build also said nothing about the slower root-span trial.
Timing each operation separately caught that one.

## The threshold I had to unlearn

I initially carried over an eight-byte threshold because the scanner
loads a machine word. Looking at `stop_swar` again, I found that it
already had a scalar tail. I had treated the size of one load as the
minimum useful unit of work. In a seven-byte feed, that sent every
character back through the reader state machine.

The useful Blood feature here was the allocation budget on the warmed
reader. A test could insist that comparing more keys after reserving
space took zero heap allocations. That still left me with a slower
program on small chunks. I needed the threshold experiment to see it.
All four versions compiled, and none of the diagnostics could tell me
which one to keep. I recorded those timings separately from the earlier
compiler retry counts.

## The compiler couldn't tell me which bytes to keep

I initially treated the presence of a backslash as evidence that a
lenient read needed a second buffer. Looking at `"t\u0061rget"` made the
distinction concrete. The key needs decoding for comparison, but a
standard JSON escape doesn't require rewriting the document. The
existing strict reader already knew how to compare it.

I used Blood's allocation budget to check a warmed reader with a key
split across three-byte feeds. Then I tried an actual unknown escape
to make sure the rewrite still happened when needed. The other useful
check was comparing the old and new offset maps. Decoding the same text
can hide an off-by-one error that only becomes visible on the next edit.

I also saw why to separate compiler retries from experiments. Six
versions of the normalization loop made it as far as timing runs. An
early one more than doubled the time for many short single-quoted
fields. The version we kept searches for long ordinary spans less
often. I count those as performance trials, outside the compiler
diagnostic counts above.

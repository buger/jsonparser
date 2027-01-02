# Checking the delimiter stack and writes with Blood

Can a closing brace end an array, or can a bracket inside a quoted string
end its enclosing object? The custom scanner packs 128 delimiter choices
into two 64-bit integers. The model uses a
plain stack of expected closing bytes and compares its answer to the
actual `jsonparser.get(data, [])` at every reachable prefix.

Run from the repository root with Python 3 and Blood 0.0.27 on PATH.

```sh
python3 blood/verification/check.py
```

The [runner](check.py) copies the production Blood sources into
a disposable package. Use the runner so the test compiles against the
current code. The production benchmark has no verification dependency.
The first run needs access to the [pinned verify package](https://github.com/anomalyco/blood/tree/v0.0.27/pkg/verify)
if it isn't already cached. No solver or external proof assistant is needed.

## Three delimiter tests

1. **Proved.** The [model](scanner_model_tests.blood) starts with either
   `[` or `{`. Each step supplies any required comma and object key,
   then appends one of four delimiters or the fixed
   quoted fragment `"0123456\"]}[[{"`. The fragment includes an escaped
   quote and misleading delimiters. A branch ends at the first mismatch,
   complete root, or seventh action. For every prefix, incomplete and
   mismatched roots must give `Malformed`. Completed roots must return
   exactly the original bytes and exclusive end offset even with
   `,trailing` appended. We repeat each check inside 63 outer arrays,
   so the first nested container crosses the 64-level boundary.
2. **Violated.** A deliberately incorrect model allows either closer
   to pop any opening delimiter. The checker finds a one-step witness
   starting at `[` and appending `}`. The scanner rejects `[}` while
   the faulty model expects success. This is a negative control, not
   a discovered parser bug.
3. **Bounded.** Limiting exploration to 32 states makes the engine stop
   early. The test explicitly requires `Bounded`, preventing a budget
   cutoff from being mistaken for a proof.

Blood 0.0.27 passed all three release tests. Exact breadth-first
exploration returned `Proved` for 31,872 states and 31,870 edges at
graph depth 7. The positive test checks these counts and evaluates
63,744 scanner calls. The seven-action bound defines the finite model.
The checker exhausts that model without a search cutoff.

The result concerns the **structural span of a selected root** for these
inputs. The model intentionally includes sequences outside the JSON grammar.
It does not establish full JSON validity, all possible strings or depths,
the correctness of key lookup or skipped siblings, or memory safety of the
compiler. The engine executes compiled code and compares observations to
a specification. A mistake shared by both can escape detection.

## A fourth test for writes

The [edit model](edit_model_tests.blood) enumerates every binary array of
length zero through six inside `{"a":[...],"keep":true}`. The independent
state consists of a length and an integer. Bit operations compute the
expected result without using the parser. Each state exercises append,
replacement, extension, deletion with a found flag, and wildcard replacement.
The index range includes two positions past the last element. The test
compares the entire document, including the untouched sibling, and
rechecks the input.

The checker returned `Proved` for all 127 states and 126 edges at depth 6.
The result only covers this object shape, compact spelling, binary values
and bounded lengths. It says nothing about arbitrary nested edits, escaping,
duplicate names or malformed prefixes.

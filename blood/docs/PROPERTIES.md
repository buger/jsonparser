# Testing the scanner with generated inputs

A 64-bit word holds the first 64 array and object nesting decisions in
the custom parser. What happens on the 65th opening delimiter? One test
builds a chain of arrays and objects with a string at its center. The
string contains an escaped quote and brackets that should never affect
the delimiter stack. The scanner must find the end of that chain. Then
the test flips one closing bracket to a brace or vice versa. The same
lookup must now fail with `LookupError.Malformed`.

The [four properties](../custom/property_tests.blood) run against the actual
custom parser. Each test accepts a seed and a mutable `std.Tape`. The
tape supplies repeatable choices for the generator. No extra package is
needed. The VM can shrink failing assertions and issue a replay token.

| Property | Inputs and checks |
| --- | --- |
| Mixed delimiters | Depth 1–96, with successful and deliberately corrupted inputs as described above. |
| Nested lookup | Generate a key, a string, a signed integer and an index from 0 to 8. Navigate an escaped key and skipped siblings. Compare kind, bytes, exclusive end and integer with the Pull port. Also check the generated value and the end recorded during construction. |
| Array iteration | Mix 0–19 numbers, booleans, nulls, strings and containers. Compare every type, byte slice, end offset and final exhaustion with Pull. |
| Arbitrary bytes | Wrap up to 128 bytes in varying token prefixes and a closing suffix. Allow a malformed result. Every successful lookup must return a nonempty slice within the input matching the reported end. |

The [integer batch property](../array_runs_tests.blood) generates 32–111
numbers, with and without spaces after commas. It compares the count,
an indexed lookup and every borrowed span with Pull. It then replaces
one byte and compares the resulting count or rejection with Pull.
Separate tests move malformed values across vector boundaries and check
that callers still see every valid sibling before the error.

Seven additional properties exercise [mutation](../mutation_tests.blood)
(round trips and arbitrary input), [paths](../paths_properties_tests.blood)
(quoted keys and wildcard updates), [UTF-8 string round trips](../bytes_tests.blood)
[chunk boundaries](../reader_tests.blood) and [lookups on raw child slices](../strict_tests.blood). The mutation tests include an
allocation budget for planning a shallow edit before constructing its output.

## Reproduce

From `blood/` with Blood 0.0.27 on PATH, run the commands below.
`BLOOD_NO_VERDICT_CACHE=1` forces fresh runs.

```sh
export BLOOD_NO_VERDICT_CACHE=1
blood test --release -k property --seeds 0:10000
blood test --release --guard -k property --seeds 10000:1000
blood test --engine vm -k property --fuzz 128
```

The release sweep passed 120,000 cases. A second sweep with guard pages
passed 12,000 cases on separate seeds. The VM ran 128 fuzz candidates per
property, 1,536 total. The counts describe executions. Different draws
can produce identical inputs.

For one interesting seed, use `blood test --engine vm -k property --seed 65`.
If the VM prints a replay token, pass it alone to `blood test --replay TOKEN`.
A seed identifies a run and does not specify a nesting depth.

These checks sample a subset of the possible inputs. Pull and the custom
parser share some helpers, including escaped-key comparison. Agreement
cannot rule out shared bugs. The arbitrary-byte property checks spans
on accepted input and deliberately makes no claim of complete JSON
validation. The separate model-checking experiment addresses a different
question about a finite model.

## An allocation budget with a boundary

[The budget tests](../custom/budgets_tests.blood) put Blood's
`@budget(max_heap_allocs: 0, max_buffer_copies: 0)` on small wrappers
around the actual reads. One walks an array and reads an escaped key.
The other scans a selected root at depth 128. Input construction is outside
the wrappers. The limit is enforced at runtime for these calls.

At depth 65 the strict reader saves the first word and continues with a
second word. Depth 129 fails with `Malformed`. The older structural
scanner used a vector beyond 64 levels. The [strict tests](../strict_tests.blood)
also check an array traversal with Unicode, an escaped key and an integer
under the same zero-allocation and zero-copy budget.

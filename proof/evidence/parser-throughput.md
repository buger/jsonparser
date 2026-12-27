# Functional review of the parser optimizations

The first optimization used `5d2086b` as its baseline. The follow-up for
medium deletions used `56fc402`. The [benchmark comparison](../../benchmark/README.md)
uses the same benchmark sources for every revision. Each behavior comparison
uses the preceding draft because v1.7.0 predates the stricter error contracts.

## What the optimizations preserve

- **Quoted text.** The first quote hit in a little-endian word limits which
  lanes contribute control and backslash bits. A subtraction can propagate
  a borrow only into higher lanes. The first hit is therefore real. Earlier
  backslashes still send the candidate quote through the parity check.
  `ParseString` receives an entire body, so every lane participates. It
  sends the original body to the decoder if any escape was detected.
- **Iteration.** A numeric prefix alone cannot authorize an object callback.
  The following byte must be a token delimiter or the input must end.
  Container grammar then determines whether the member was followed by
  the right separator. Both callback slices end at their own capacities.
  Both generated multi-key loops check the leaf separately before
  comparing its ancestors.
- **Edits.** The direct object path validates preceding siblings and
  descends only through matched objects. It certifies a miss only if the
  first component was absent and the entire root was checked. An
  incomplete nested match goes back to the general resolver so a later
  duplicate can still satisfy the path. Deletion resumes the delimiter
  check with one close per matched object, or with the grammar scanner's
  pending delimiters. A complete inner value does not establish that
  the enclosing object closes.

## Evidence and limits

The first 112 affected requirement sessions shared 13 distinct Go files. Four
Codex reviewers divided the source by function, covering 156 functions
and recording 63 distinct questions. Each session includes only the
findings for its staged files and an assessment of its own contract.
The same question appears in multiple sessions when they share a file.
Each recorded dismissal includes the reason the suspected behavior
does not follow from the implementation. These reviews had access to
previous fixes and were conducted through Proof's agent-review route.

The [scanner tests](../../scan_reuse_test.go) check word positions,
absolute callback offsets, nested edits, missed names and shared leaves.
The local comparison against the release draft covered 612,720 public
operation results. Separate comparisons covered 92,520 callback sequences
and 3,515,968 string scans. They give evidence over those cases and do
not prove equivalence for every possible input.

## Follow-up on medium deletions

The delimiter scan and mutation grammar scan can skip full eight-byte
words inside a double-quoted string. The first quote must precede every
backslash and raw control. Otherwise both scans resume at the beginning
of the first unchecked word or the short tail. No skipped byte can begin
an escape. The grammar scan validates escapes in the remaining suffix.
It consumes a key and colon together, keeping separate states for an
optional first entry and a required entry after a comma.

We checked the prior ledgers and source hashes, retained the evidence for
unchanged conversion and auxiliary functions, and reviewed the scanners,
edits and callbacks again. The 111 affected sessions share 76 distinct
questions, including 13 new ones. The reviewers could see previous fixes.

Against `56fc402`, 612,720 public operation results and 1,029,932
structural spans matched. Across 2,574,830 mutation boundary checks,
acceptance and all successful lengths agreed. A prefix that ends after a
key without a colon can now return zero instead of its length on failure.
Callers discard the length on failure. A separate scalar check compared
4,194,304 adjacent byte pairs across word positions and starting offsets.
The [permanent regression test](../../scan_reuse_test.go) covers all
256 byte values at 24 positions, escaped quotes and incomplete tails.

Run `make test-full` for the generator check, statement coverage in four
build configurations and race tests. Run `proof audit` for the contract,
trace, review and MC/DC checks. The two Go fuzz targets used for this
review can be run separately from the repository root.

```sh
go test -run '^$' -parallel=2 -fuzz '^FuzzJSONStructureAware$' -fuzztime=20s .
go test -run '^$' -parallel=2 -fuzz '^FuzzEncodedMemberAgreement$' -fuzztime=20s .
```

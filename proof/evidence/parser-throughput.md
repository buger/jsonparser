# Functional review of the parser optimizations

The baseline is `5d2086b`. The [benchmark comparison](../../benchmark/README.md)
uses the same benchmark sources for every revision. The behavior comparison
uses the release draft as its reference because v1.7.0 predates the stricter
error contracts.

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

The 112 affected requirement sessions share 13 distinct Go files. Four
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

Run `make test-full` for the generator check, statement coverage in four
build configurations and race tests. Run `proof audit` for the contract,
trace, review and MC/DC checks. The two Go fuzz targets used for this
review can be run separately from the repository root.

```sh
go test -run '^$' -parallel=2 -fuzz '^FuzzJSONStructureAware$' -fuzztime=20s .
go test -run '^$' -parallel=2 -fuzz '^FuzzEncodedMemberAgreement$' -fuzztime=20s .
```

# Verifying jsonparser

Run the following from the repository root with Go and Proof on PATH.
Use Go's normal build cache. The Proof test job needs at least 2 GiB free.

```sh
proof version
proof audit
```

The audit reads the requirements under `specs/`, runs Go tests, checks the
implementation links and reports stale evidence. A change to a common scanner
can reopen many requirements. Keep the warning threshold in CI. Run
`make test-full` for the independent race build and `go test -tags tinygo ./...`
for the copying conversions.

## Where tests live

Put tests that use only the public API in [internal/apitest](../internal/apitest).
Keep tests that need private helpers, benchmarks and native fuzz targets in
the root package. Use `go test ./...` to run both suites. A bare `go test`
in the root runs only that package.

Run `make check-coverage` for exact statement counts. Each build uses
`-coverpkg=./...` so a call from the API tests counts toward the parser's
coverage. The check combines hits for the same source block across test
binaries within that build. It checks each build tag separately.

## Reproduce a failure

| Symptom | Focused test | Contract |
|---|---|---|
| Inserting a name creates a second key | TestSetLiteralKeyCreation | SYS-REQ-009 |
| An incomplete first occurrence hides the target | TestFirstCompletePathAcrossDuplicateParents | SYS-REQ-001, SYS-REQ-033 |
| A sparse array loses later matches | TestSparseWildcardPreservesTypesAndIndices | SYS-REQ-113 |
| A string turns into a nested array | TestEachKeyDoesNotReparseArrayStrings | SYS-REQ-008 |
| A callback append changes the next member | TestExportObjectFields | SYS-REQ-007 |
| Raw controls pass a word boundary | TestStringControlWordBoundaries | SYS-REQ-038, SYS-REQ-071 |
| Adjacent numbers appear as one token | TestRejectJoinedArrayPrimitives | SYS-REQ-055, SYS-REQ-112 |
| A truncated edit invents an insertion point | TestSetMissingPathNeedsCompleteParent | SYS-REQ-051, SYS-REQ-068 |
| An incomplete object loses its final member | TestDeleteRequiresDelimiterAfterWhitespace | SYS-REQ-048 |
| An unsigned suffix changes the error | TestUnsignedSyntaxAfterOverflow | SYS-REQ-003 |
| A signed selector reads a real element | TestSignedSelectors | SYS-REQ-022, SYS-REQ-047 |
| A space changes callback delivery | TestIndexedErrorDelivery | SYS-REQ-008, SYS-REQ-052 |
| A wildcard writes through a later duplicate | TestSetWildcardKeepsSelectedArray | SYS-REQ-113 |
| Output overwrites unread escape bytes | TestUnescapeOverlappingBuffers | SYS-REQ-014 |
| A reader repeatedly returns no bytes | TestReaderNoProgressLimit | SYS-REQ-116 |

Use `go test -count=1 -run '^TestSetLiteralKeyCreation$' ./...` to run one row.
The [issue review](issue-review-2026-12.md) maps earlier reports to their
contracts and records which cases received separate replay.

## Review hazards after a change

```sh
proof role show hazard-analysis
proof req show SYS-REQ-009
proof mcdc show SYS-REQ-009
proof audit --check spec_lint_hazard_review_current,spec_lint_hazard_consequence,obligation_decomposition_complete,obligation_evidence_complete
proof known-issue check
proof problem-report validate
```

Start with the [surface map](../proof/surfaces/threat-surface.yaml). An
ordered decoder keeps duplicate members visible. A map hides them. Compare
decoded keys for lookup, exact bytes for failed mutations and callback order
for traversal. Check the returned error as well as any callbacks that ran
before it. A complete match in a damaged document can still be useful.

For each changed requirement review the input partitions, properties,
structural assumptions and domain rules. Use `proof req edit --help` to record
the applicable classes, consequence and evidence. Re-evaluate a changed
basis before confirming a grade. Request an independent review of any
unchanged formula after a wording edit.

## Reopen a defect review

```sh
proof audit --check defect_review_current
proof role show defect-reviewer
proof claims plan --spec SYS-REQ-009
proof claims status
```

Planning stages the implementation, extracted claims, tests and contract in
a local review cell. It does not submit the code to a provider. For a local
review follow the cell prompt, record candidate findings before trying to
disprove them and keep the function inventory. Check the session id and
the artifact paths before running the next step.

```sh
proof claims run --session "$session" --dry-run
```

Only proceed locally when the complete artifacts qualify for resume.
Otherwise the runner can dispatch to an external backend. After a local
review, fold the ledger with `proof claims run --session "$session"`, then
use `proof claims finalize --session "$session" --via agent-review`. Examine
each surviving finding before recording its disposition. A new code or
contract fingerprint requires fresh review.

## Why the earlier checks missed defects

The previous wildcard rule had one boolean outcome. A dense array could
satisfy its test even when a missing field stopped traversal. The new tests
put a match after a gap and distinguish a nested array from string data.
The old mutation checks could agree with a faulty lookup or lose duplicates
in a map. The ordered tests now assert the full output, including siblings.
Raw control tests cover every byte below space on both sides of a scanner
word boundary.

Requirement MC/DC counts logical decisions. A forbidden row names the
observation an assertion must catch. Its presence alone does not prove
that a faulty implementation would fail the test. Inspect the concrete
assertions and the [evidence benchmark](../proof/benchmarks/README.md).

## December review record

The first pass identified four behavior changes. Each row below links the
original observation to a new test. To check the earlier behavior, use
a disposable checkout of `c3372e2` and copy in the named test file from
this revision, preserving its relative path. Create `internal/apitest` in
that checkout if needed. Run the indicated test with `go test -count=1 -run NAME ./...`
on both revisions. These tests do not require the Proof runtime directory.

| Report | Test file | Name | Observable difference |
|---|---|---|---|
| DEFECT-261225-QTXK | internal/apitest/selector_callback_test.go | TestSignedSelectors | A signed selector previously selected an array element |
| DEFECT-261225-H1BJ | internal/apitest/selector_callback_test.go | TestIndexedErrorDelivery | The first malformed token previously produced no error callback |
| DEFECT-261225-TZTF | escape_test.go | TestUnescapeOverlappingBuffers | Moving the destination one byte forward previously damaged an escape |
| DEFECT-261225-9D8C | internal/apitest/wildcard_test.go | TestSetWildcardKeepsSelectedArray | A matching suffix under a later duplicate previously received a write |

The second pass covered 117 system requirements. Many requirements point
to the same file. Reviewers shared a function inspection when the staged
source bytes matched and kept the contract, function list and decision
records in each cell. They checked the changed branches again, including
the missing-token guard before offset indexing and the original input
coordinates used for nested wildcard writes.

The 3,358 entries across the final cells represent 66 distinct candidate
IDs. Each entry has a reason for dismissal on the corrected revision.
The four confirmed regressions above have separate problem reports.
These are local agent reviews. The CLI records its default backend in the
plan even when no external dispatch occurs. Use `proof claims status` to
inspect the route. Source comments identify earlier reports, so these
reviews were not blind. Git stores the session summaries and requirement
stamps. The detailed ledgers live in the local review cells. Plan a new
session to review the next revision.

## Library trace recheck

The module contains a generator with a main function. The public entry points
are the exported Go library functions. The component declarations in
`proof.yaml` distinguish the two. Run the following after moving a trace.

```sh
proof audit --check implementation_reachable,suspect_clean,authored_delta_expected,defect_review_current
```

The production lookup path uses `searchKeyLocation` and `getTypeConfig`.
The string decoder uses `unescapeToUTF8Config`. The default wrappers
`findKeyStart`, `getType` and `unescapeToUTF8` have test callers only.
Trace the code that runs when a caller uses the package. A file-level
template link or ambiguous symbol can still have unknown static reachability.

Correcting four source comments after the second review invalidated 113
sessions. We compared their staged contracts, source files, extracted claims,
and candidate locations with the previous review. The executable lines and
all candidate locations were unchanged. We carried forward the 3,339
applicable decisions and recorded the recheck through the claims CLI.
The other four sessions remained current. This was a trace recheck of the
same cases. It added no new discovery pass.

The orphan-code check then identified those same wrappers in the production
build. The lookup wrappers now live in `scan_reuse_test.go` and the
unescape wrapper in `escape_test.go`. The property annotations
name the production functions exercised by the wrappers. A second incremental
review compared all three helper bodies, checked that the public call paths
still use the same implementations and verified every candidate location
against the shifted source lines. Both rechecks retain the same candidate
identities. Repeated decisions do not increase the number of distinct cases.

## Editing incomplete containers

<!-- Documents: SYS-REQ-118 -->

The caller supplies an encoded value. Before editing, the parser checks
the prefix through the selected value's start. This includes earlier
siblings, escapes, commas and nested delimiters. TestEditRequiresMemberBoundary
exercises concatenated tokens and TestEditStaysInFirstRoot checks that a
later document cannot supply a missing nested match.

Append checks the grammar of an existing target array. Each array used
for indexing must have a matching close. A final comma in the target gives
MalformedArrayError and no output. Set can reuse a single trailing separator
when it creates a missing member. Delete needs matching closes for every
enclosing container even if a comma follows the selected value. A complete local replacement
can still precede a later, unrelated error. These operations do not
validate the entire document.

TestAppendToEventLog decodes the successful result as an external caller.
TestAppendBoundaryContract checks exact bytes and writes to the result
to test aliasing. TestAppendRejectsContradictoryObservations tests the
formal predicate with three deliberately inconsistent observations.
These negative rows test the predicate. They do not represent results
observed on a correct run.

Run the full race suite and generator comparison with `make test-full`.
Run the comparison alone with `make check-generated`. The Go tests for
the generator vary whitespace and the template itself. Proof can instrument
the checked-in scanners, so the comparison runs before instrumentation.

## Checking Go helpers with two solvers

The standard audit runs the Go lemma suite on the working tree and records
JUnit evidence. It needs Python 3, Go 1.25 or later and a Proof CLI with
Go loop induction. Proof resolves Z3 and cvc5 and can download missing
solvers. Set `REQPROOF_NO_DOWNLOAD=1` to require local solvers.

To replay a trusted commit with its own contracts and Go test fixtures,
run the command below. Use a revision that includes the replay files.
Use `--proof /path/to/proof` to select a specific executable.

```sh
python3 proof/evidence/go-smt/test_go_smt.py --revision HEAD
```

The replay runs `proof verify-lemma` on the package in a temporary directory.
It checks all declared lemmas with each solver and requires the 29 named
properties and 10 loop invariant annotations in
`proof/evidence/go-smt/contracts.txt`. This file records the reviewed
statements so that replacing a property with `return true` fails before
solver execution. The replay then
compares small helpers with independent predicates for hexadecimal digits,
whitespace, stream delimiters and signed array selectors. The copied selector
functions, contracts and loop invariants must match the selected Go source.
Go tests check each byte against the independent oracle where applicable.

The replay also requires concrete counterexamples for reversed uppercase
hex digits, an omitted carriage return, a plus sign and a wrong UTF-8 length.
An audit removes its temporary reports on success. Separate replays
retain reports and print their location. Missing answers, unknown
results and marked approximations fail the replay. The results cover selected
helper properties. The replay does not prove full JSON grammar agreement,
mutation correctness, or equivalence with another parser.

## December 26 review

Six reports cover crossed delimiters, incomplete arrays, duplicate
separators, deletion without a member delimiter, unsafe edits across
a damaged prefix or parent and deletion inside an unclosed outer object. Each report records a failing example on an
earlier revision and the tests that now cover it.

The first incremental review examined 112 changed requirement bundles
and one new bundle. The 4,129 entries refer to 77 distinct challenges
because many requirements share implementation files. The grammar change
superseded the next 110 plans before finalization. Three more cells were
replanned when the prefix requirements changed. The grammar pass examined
111 bundles with 5,484 entries covering 90 distinct challenges. These are
local agent reviews with prior reports visible. Abandoned plans contribute
no evidence.

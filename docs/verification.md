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

## Reproduce a failure

| Symptom | Focused test | Contract |
|---|---|---|
| Inserting a name creates a second key | TestSetLiteralKeyCreation | SYS-REQ-009 |
| An incomplete first occurrence hides the target | TestFirstCompletePathAcrossDuplicateParents | SYS-REQ-001, 033 |
| A sparse array loses later matches | TestSparseWildcardPreservesTypesAndIndices | SYS-REQ-113 |
| A string turns into a nested array | TestEachKeyDoesNotReparseArrayStrings | SYS-REQ-008 |
| A callback append changes the next member | TestExportObjectFields | SYS-REQ-007 |
| Raw controls pass a word boundary | TestStringControlWordBoundaries | SYS-REQ-038, 071 |
| Adjacent numbers appear as one token | TestRejectJoinedArrayPrimitives | SYS-REQ-055, 112 |
| A truncated edit invents an insertion point | TestSetMissingPathNeedsCompleteParent | SYS-REQ-051, 068 |
| An incomplete object loses its final member | TestDeleteRequiresDelimiterAfterWhitespace | SYS-REQ-048 |
| A reader repeatedly returns no bytes | TestReaderNoProgressLimit | SYS-REQ-116 |

Use `go test -count=1 -run '^TestSetLiteralKeyCreation$' .` to run one row.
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

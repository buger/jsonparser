# Do the selected tests detect incorrect parser behavior?

<!-- Documents: SYS-REQ-009, SYS-REQ-010, SYS-REQ-016, SYS-REQ-033, SYS-REQ-034, SYS-REQ-035, SYS-REQ-110, SYS-REQ-114, SYS-REQ-116, SYS-REQ-117 -->

The [experiment plan](effectiveness.json) pins the source revisions,
test revisions, selected tests, requirement links and explanations.
Run `proof audit` at the repository root. Look for `evidence_effectiveness`
under verification. The audit reads this plan automatically. It requires
a Proof build with this check, Go and local Git history including the
feature branches merged into v1.7.0 and the strengthened evidence commit
`5f55559`. Review the pinned revisions before executing their tests.

For detailed observations, use the normal audit JSON output. The
`check_done` event for `evidence_effectiveness` includes the selected tests,
source changes and individual results under `metadata.effectiveness`.
A focused run during development can use `proof audit --check evidence_effectiveness`.

The first run takes a few minutes on macOS arm64 with Go 1.26.3.
The check uses fresh archives, the standard Go build cache and the
existing audit cache. It leaves the working tree and audit credit unchanged.
Review inconclusive counts separately. See `proof help evidence_effectiveness`
for supported adapters and controls.

## Historical replay

Each product case has four observations. The original tests run on the
before tree and again with just the listed production files replaced from
the fix. The regression tests then run on the same two variants with
their test files overlaid. These are selected tests from repository history.
They cannot establish the result of every historical test or CI job.

| Case | Primary gap | What was missing |
|---|---|---|
| Escaped key deletion | Oracle | A valid result could lose unrelated fields |
| Sibling array lookup and mutation | Evidence | A simple missing key had no decoy array |
| Bracket key deletion | Evidence | Key generation omitted literal brackets |
| Unterminated child | Oracle | The tests ignored the returned bytes |
| Quoted bracket lookup during integration | Evidence | A selector-like object key exercised a different branch |
| Duplicate parent during integration | Modeling | Maps with unique keys could not represent the input |
| Reader buffer growth | Specification | No budget limited repeated copying |
| Path capacity | Specification | No budget constrained reservation for quoted separators |

In the recorded run, the selected original tests passed on both variants
of each of these eight cases. The later regression tests failed on the
before variants and passed on the fixed variants. Four cases concern
released functionality, two appeared during integration, and two check
resource budgets. These cases were selected because we knew the faults.
The results do not estimate detection rates on unseen changes.

The ninth case is a control. The array append implementation stays fixed.
The old oracle looked up the requested out-of-range index and failed twice.
The corrected oracle checked the actual appended index and passed twice.

The classification and requirement links are review judgments. The tool
measures outcomes. We excluded the new opt-in float API from historical
replay because an absent API would cause a build error. The build-tag fix
needs a tagged build. Performance-only optimizations need separate timing
or allocation criteria.

## Mutation results

The release and strengthened selections use identical `parser.go` bytes.
The first five selections below exercise the same five mutations of the
array guard on line 536. Each row counts changes for that selection only.

| Selection | Killed | Survived | Inconclusive |
|---|---:|---:|---:|
| v1.7.0 missing lookup | 0 | 5 | 0 |
| v1.7.0 missing deletion | 0 | 5 | 0 |
| Strengthened missing lookup | 2 | 3 | 0 |
| Strengthened missing deletion | 2 | 3 | 0 |
| Independent tree oracle | 1 | 3 | 1 |
| Literal key and duplicate-parent deletion, line 798 | 1 | 2 | 0 |
| Legacy overflow compatibility, line 1711 | 1 | 0 | 0 |

For the clearest comparison, find `mu-b51c31347b82` in each array
guard selection. It replaces the `lastMatched` condition with `true`.
The release tests still passed. Both strengthened tests and the independent
oracle failed. Negating the entire guard caused an abnormal exit in the
tree oracle run, which earned no detection credit.

The 29 comparisons cover nine distinct source changes. A surviving
candidate may be equivalent, unreachable or outside the selected tests'
responsibility. Inspect the diff before adding a requirement or changing
a test. Shared observations appear under each linked requirement.
No result here establishes logical row reachability.

## How coverage relates to these results

Running `proof audit --check mcdc_coverage,mcdc_witness_drives_code` in
separate release archives credited 388 of 388 specification rows on v1.6.1
and 394 of 394 on v1.7.0. Both archives also produced 54 groups of identical
test bodies claiming opposite outcomes. These measurements use the local
development CLI and do not reconstruct historical CI.

When adding cases, freeze the original tests before inspecting a new fix.
Record which branches were released, keep test-only corrections separate,
and include a passing fixed variant. An unavailable, skipped or failing
baseline cannot demonstrate mutation sensitivity.

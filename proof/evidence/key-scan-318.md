# Key scan equivalence for #318

The comparison starts at `5069011`. Commit `5179cf0` changes the scan loop
in `scanKeyScope` and adds the private table `keyScanStop`. The switch
body and the code following it are byte-identical.

## Why the cursor stays the same

The original loop skipped control bytes, spaces and bytes above `]` other
than the two braces. That leaves all seven switch inputs reachable.
The table stops on double and single quotes, opening and closing braces,
opening and closing brackets, and colon. Each of the other 249 bytes
previously advanced the cursor once, either in the fast loop or after the
switch with no matching case. Neither path changed any other state.

Repeating that one-byte step reaches the same next handler at the same
offset or ends the scan at the same boundary. This applies to a resumed
parent scope as well as a new search. The single-quote option still belongs
to the quote handler. The closing bracket still reaches the mutation check.
The argument assumes the private table retains its initial contents.

## Review scope

The file-level fingerprint changed for 111 requirements. Each incremental
review checked the previous ledger hash, requirement fingerprint, staged
source files and statements at the prior entry and decision citations.
In parser.go, old lines 389 through 647 moved forward four lines and lines
667 onward moved back seven. No previous candidate cited a replaced line.
The other staged files matched byte for byte.

These sessions reuse 2,170 prior questions and their supporting analysis
with the original revision identified. They apply one shared additional
question (K318) about scanner dispatch to every affected session. The 111
records reflect this common argument. They do not represent 111 independent
reviews of the algorithm. The unchanged requirements retain their previous
scope and assumptions.

## Reproduction

Run the table and public API regressions, then the full suite and audit
with the project Proof build.

```sh
go test . -count=1 -run 'Test(KeyScanStops|MissingLeafChecksAncestorDelimiters|EditAfterCompleteSibling)$'
make test-full
proof audit
```

TestKeyScanStops checks every byte and the observable missing-path and
mutation results after a number with a decimal exponent.

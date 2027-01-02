# Two implementations, one repository

Keep the existing Go module at the root. Give Blood a separate package at
[`blood/package.blood`](../package.blood), a separate release tag series and
its own verification results. Sharing a commit makes it possible to review
a specification change and both implementations together. It doesn't force
their release dates, APIs or supported platforms to coincide.

## What works now

- Go consumers still import `github.com/buger/jsonparser`. The Go scanner
  selects optimized ARM64 and AMD64 paths with a portable fallback.
  The [benchmark module](../../benchmark/go.mod) has its own dependencies.
  Go excludes that module, including the [timing driver](../../benchmark/blood/baseline.go.in),
  results and migration notes, from the library download. The Blood
  source, tests and package guides remain in the library archive.
- The Blood package has `caps: []` and no external runtime dependencies.
  Its API includes `jsonparser.get` and `jsonparser.get_int`.
  The benchmark entry point is a [template](../../benchmark/blood/main.blood.in) staged only
  for timing runs. Only the disposable executable package receives the
  filesystem, environment and standard I/O capabilities.
- [The consumer check](../compat/contracts.py) builds a separate Go module with a
  local replace and a separate Blood workspace member with a path dependency.
  Both import the library through its public API. This tests the checkout.
  The [root README](../../README.md#blood) also shows a tested Git install.
  The package has no release tag yet.
- The [model checker](../verification/package.blood) depends on `verify` only
  in tests. Its lockfile pins a specific upstream commit and package hash.
  Fetched libraries don't transfer their test dependencies to consumers.

## How Blood 0.0.27 resolves packages

The [versioned package guide](https://github.com/anomalyco/blood/blob/v0.0.27/docs/guide/packages.md)
describes the Git, workspace and first-party sources. The
[release notes](https://github.com/anomalyco/blood/releases/tag/v0.0.27)
also illustrate why the toolchain version matters.

1. For a local checkout, use a workspace containing the consumer and
   `blood/`. From a sibling consumer directory use `blood pkg add ../blood`.
   The equivalent dependency is
   `Dep { name: "jsonparser", source: .Path { path: "../blood" }, caps: [] }`.
2. For first-party libraries, `blood pkg search` queries the compiler's
   catalog. `blood pkg add verify --test` selects the package at the
   compiler's release tag and adds a test dependency.
3. For a third-party package, publish its source in Git. Blood supports
   selecting a package by subdirectory. There is no central publish step.
   Use a release tag or full commit SHA for repeatability. A Git dependency
   can also track a branch, which can move.
4. Review proposed permissions with `--dry-run`. The app must allow the
   required capabilities. Indirect dependencies may require grants.
   Commit the consuming project's `package.lock`, use `blood pkg fetch`
   to populate the cache, and update deliberately with `blood pkg update`.
   Pin the tested compiler in the consuming workspace or standalone project
   with `toolchain: "0.0.27"` if that version is required.

For a Git dependency, set `COMMIT_SHA` to a full commit ID containing the
package, then run the following in the consuming project.

```sh
blood pkg add "github:buger/jsonparser@${COMMIT_SHA}" --path blood --name jsonparser --dry-run
blood pkg add "github:buger/jsonparser@${COMMIT_SHA}" --path blood --name jsonparser
```

For independent releases I would reserve `v1.x.y` for the existing Go
module and use a tag such as `blood-v0.1.0` for Blood. Existing Go tags
predate this package. While Blood is pre-alpha, test the consumer against
each compiler upgrade. The public Blood API already exposes Blood standard
library types and error conventions. Backward compatibility needs testing
on both axes, package version and compiler version.

## Reusing ReqProof specifications

The current [project configuration](../../proof.yaml) names Go components.
The [verification workflow](../../docs/verification.md) describes the Go
test, coverage and MC/DC evidence. Keep that audit independent of Blood
until the second implementation has equivalent tooling and reviewed links.

Run `python3 -B blood/compat/contracts.py` from the repository root. The script
checks each referenced requirement ID against the authored YAML and
compiles separate tests from one set of hand-written examples. The expected
answer comes from the examples. Go and Blood both need to meet it.

| Shared source | Examples exercised | Scope still open |
| --- | --- | --- |
| [SYS-REQ-001](../../specs/system/requirements/SYS-REQ-001.req.yaml) | Escaped key and raw string, array path, first complete duplicate path, type and exclusive end | Recovery from malformed prefixes, all duplicate shapes, Go slice capacity |
| [SYS-REQ-003](../../specs/system/requirements/SYS-REQ-003.req.yaml) | Negative signed integer and maximum signed value | Unsigned API, detailed overflow and syntax error mapping |
| [SYS-REQ-045](../../specs/system/requirements/SYS-REQ-045.req.yaml) | Unterminated root string | Every caller of the internal string scanner |
| [SYS-REQ-046](../../specs/system/requirements/SYS-REQ-046.req.yaml) | Truncated array and object | Every caller and recovery rule |

The suite now has 17 examples. The nine additional workflows cover
SYS-REQ-009 and 010 (string edits and deletion), and 112 through 118
(counting, wildcards, compiled paths, optional syntax, streaming, float
overflow and append). Each workflow calls the public API of both packages.

These are example witnesses. The script neither interprets FRETish nor
submits verification credit. Existing requirements include Go-specific
clauses such as slice capacity, sentinel errors and callback behavior.
Retain those obligations for Go. Extract portable outcomes into shared
requirements as they are reviewed, and link each implementation's tests
and language-specific obligations separately. Keep a matrix keyed by
requirement revision, implementation, commit, toolchain and verdict.
No green Go result should turn an untested Blood cell green.

A practical next CI gate is to run the Go audit unchanged, then run Blood
tests, the shared consumer check and the finite model in a separate job
with a pinned toolchain. Preserve the outputs independently. Before feeding
Blood results into ReqProof, confirm the installed version can discover
the relevant test declarations and map their results to the intended
component. A JUnit file by itself doesn't establish those links. Blood's
model verdict also covers only its stated finite domain.

# jsonparser issue review • 25 December 2026

Read **141 issues** (1 open, 140 closed) from [buger/jsonparser](https://github.com/buger/jsonparser/issues). Of the **108 in scope**, 107 have requirement coverage, 1 maps to a fixed known issue and 0 await specification changes. The remaining 33 concern withdrawn proposals, non-JSON features, support, benchmarking or project administration. Each issue counts once, including overlapping reports.

The read-only query was `gh api 'repos/buger/jsonparser/issues?state=all&per_page=100' --paginate`. Excluding records with `pull_request` left 141 unique issue numbers. The corresponding `issues/comments?per_page=100` query returned all 387 issue comments after filtering by issue number. I checked the reported behavior and consulted discussion for context, including maintainer replies. GitHub closure does not establish correctness.

## Results and limits

- **#311 was the only open issue.** A local compiled-path update for the missing literal `[typescript]` member preserved `editor.tabSize` and read back boolean true. See SYS-REQ-009, SYS-REQ-114 and DEFECT-261225-K8QA.
- Local Go probes on `80badd8` also checked #55, #57, #121, #148, #165, #177 and #232. All matched the reported intent. The remaining mappings compare issue expectations to the working specifications, without claiming a separate execution of every historic input.
- **Expectation conflicts.** #212 suggests a nonexistent compiled SetString method. Use `p.Set(data, jsonparser.Escape(value))`. #251 asked for a map of named paths and #253 asked for a pull iterator. Compiled paths and error-returning callbacks do not implement those proposals. Neither feature is part of the current documented API.
- #264 lacked a usable screenshot and #143 lacked a payload. Their mappings address the behavior class only. The advisory rows describe parser outcomes and do not independently verify publication dates, affected releases or vulnerability identifiers.
- #42 surfaced the safe-build copy exception in STK-REQ-006. #237 prompted an explicit Append contract in SYS-REQ-009. The issue review also identified the following points for the integration requirements.
- **Authored** for #94, #100, #127, #143, #163, #178, #210 in SYS-REQ-017. Guaranteed termination and panic freedom on malformed lookup, including tokens after the root.
- **Authored** for #199 in SYS-REQ-001 and SYS-REQ-006. Cap borrowed Get and array callback slices at their lengths.
- **Authored** for #66 in SYS-REQ-006 and SYS-REQ-007. Bind the alternate EachArray and EachObject names to their original contracts.
- **Authored** for #177 in SYS-REQ-008. EachKey must reject malformed array selectors without panicking.

## Issue dispositions

Requirement IDs refer to `specs/system/requirements`. The KI entry refers to `proof/known-issues`. A queued ID identifies the intended requirement edit.

| GitHub | Disposition | Expected behavior or scope decision |
|---|---|---|
| [#311](https://github.com/buger/jsonparser/issues/311) | SYS-REQ-009, SYS-REQ-114 | A missing quoted [typescript] key must create an object member without deleting editor settings. Replayed successfully. DEFECT-261225-K8QA. |
| [#296](https://github.com/buger/jsonparser/issues/296) | SYS-REQ-117 | Distinguish overflow via the range-aware helpers. Preserve legacy errors. DEFECT-261213-J6R1. |
| [#288](https://github.com/buger/jsonparser/issues/288) | SYS-REQ-110 | After Set appends successfully, read at the former array length. DEFECT-261213-ZMEG concerns the oracle. KI-4 covers an earlier failure inside Set. |
| [#279](https://github.com/buger/jsonparser/issues/279) | SYS-REQ-035, SYS-REQ-044, SYS-REQ-048 | Malformed deletion must reject invalid offsets. Same impact as #275. Advisory chronology is separate from parser behavior. |
| [#278](https://github.com/buger/jsonparser/issues/278) | SYS-REQ-035, SYS-REQ-048 | The advisory tracking request concerns a malformed Delete panic, also reported in #275. |
| [#277](https://github.com/buger/jsonparser/issues/277) | Out of scope | Project maintenance and fork recommendations are governance questions. |
| [#275](https://github.com/buger/jsonparser/issues/275) | SYS-REQ-035, SYS-REQ-049 | A failed Delete lookup cannot supply a negative slice bound. |
| [#274](https://github.com/buger/jsonparser/issues/274) | SYS-REQ-044, SYS-REQ-048 | A root object ending after a number must survive Delete unchanged. |
| [#273](https://github.com/buger/jsonparser/issues/273) | Out of scope | Reporter withdrew the trailing-comma request as belonging to another library. No lenient flag follows. |
| [#271](https://github.com/buger/jsonparser/issues/271) | SYS-REQ-003 | GetUint64 accepts the unsigned range and reports overflow. |
| [#270](https://github.com/buger/jsonparser/issues/270) | SYS-REQ-009, SYS-REQ-014 | Set takes JSON bytes. SetString quotes application text. |
| [#267](https://github.com/buger/jsonparser/issues/267) | SYS-REQ-009, SYS-REQ-110 | Preserve prior entries when setting [1] or later. A past-end index appends. |
| [#266](https://github.com/buger/jsonparser/issues/266) | SYS-REQ-007, SYS-REQ-021 | Obtain an array value by index or enumerate object names in order. No positional object-key accessor. |
| [#265](https://github.com/buger/jsonparser/issues/265) | Out of scope | Historical time from patch to release is a release-process question. |
| [#264](https://github.com/buger/jsonparser/issues/264) | SYS-REQ-033 | Preserve unrelated fields and valid separators across whitespace. Maintainer reports lost screenshot, so the exact input cannot be verified. |
| [#262](https://github.com/buger/jsonparser/issues/262) | SYS-REQ-006 | ArrayEachErr accepts a callback error. The original callback has no error return. |
| [#261](https://github.com/buger/jsonparser/issues/261) | SYS-REQ-112 | GetArrayLen counts members of a selected array. |
| [#260](https://github.com/buger/jsonparser/issues/260) | SYS-REQ-007 | ObjectEach supplies each field value to the callback. Nested iteration starts at that value. |
| [#259](https://github.com/buger/jsonparser/issues/259) | Out of scope | Request for a release date. |
| [#258](https://github.com/buger/jsonparser/issues/258) | SYS-REQ-035, SYS-REQ-111 | Delete must finish on malformed bytes and an empty path component. Same termination concern as #188. |
| [#257](https://github.com/buger/jsonparser/issues/257) | SYS-REQ-029, SYS-REQ-116 | Streaming can retain one value at a time. A truncated array gives an error. No fixed maximum file size guarantee. |
| [#255](https://github.com/buger/jsonparser/issues/255) | SYS-REQ-006, SYS-REQ-052 | ArrayEach reports element failures. ArrayEachErr adds caller-controlled cancellation. |
| [#253](https://github.com/buger/jsonparser/issues/253) | Out of scope | A pull iterator is a separate API proposal. SYS-REQ-006 provides early stop by callback, not iter.Seq. |
| [#251](https://github.com/buger/jsonparser/issues/251) | Out of scope | A named map of paths is a separate API proposal. SYS-REQ-114 compiles individual paths and does not implement this map. |
| [#247](https://github.com/buger/jsonparser/issues/247) | KI-1 (fixed) | Empty segments on arrays must fail safely. See SYS-REQ-111 for the literal object-name exception. |
| [#242](https://github.com/buger/jsonparser/issues/242) | SYS-REQ-009, SYS-REQ-069 | Nested Set supports an array element. Calling Error on nil in the example panics in caller code. |
| [#240](https://github.com/buger/jsonparser/issues/240) | SYS-REQ-006 | Returning normally from the callback lets iteration continue. |
| [#238](https://github.com/buger/jsonparser/issues/238) | SYS-REQ-006 | ArrayEachErr can stop on a caller error or io.EOF. |
| [#237](https://github.com/buger/jsonparser/issues/237) | SYS-REQ-009, SYS-REQ-110 | Append one array element. Avoid constructing a synthetic comma-separated replacement. |
| [#236](https://github.com/buger/jsonparser/issues/236) | Out of scope | Default branch naming is repository administration. |
| [#234](https://github.com/buger/jsonparser/issues/234) | SYS-REQ-114 | ParsePath and CompilePath accept dotted selectors. |
| [#233](https://github.com/buger/jsonparser/issues/233) | Out of scope | Comparison with fastjson requires a benchmark workload, not a lookup outcome. |
| [#232](https://github.com/buger/jsonparser/issues/232) | SYS-REQ-008, SYS-REQ-021 | EachKey must agree with Get at a terminal array index. Replayed. |
| [#230](https://github.com/buger/jsonparser/issues/230) | SYS-REQ-006, SYS-REQ-008 | Error-returning callback variants propagate stop reasons. |
| [#229](https://github.com/buger/jsonparser/issues/229) | SYS-REQ-010, SYS-REQ-034 | DeleteFound explicitly distinguishes a miss from a removal. Copy before writing a returned source view. |
| [#224](https://github.com/buger/jsonparser/issues/224) | Out of scope | Historical Travis compiler matrix. |
| [#222](https://github.com/buger/jsonparser/issues/222) | Out of scope | Allocation profile of a particular EachKey workload. No project-wide zero-allocation guarantee for EachKey. |
| [#219](https://github.com/buger/jsonparser/issues/219) | SYS-REQ-022, SYS-REQ-071 | Incomplete array selector must give a lookup error without panicking. |
| [#218](https://github.com/buger/jsonparser/issues/218) | SYS-REQ-009, SYS-REQ-014 | Use SetString for a nested text value. Set expects an encoded token. |
| [#212](https://github.com/buger/jsonparser/issues/212) | SYS-REQ-009, SYS-REQ-114 | Build nested objects with parsed paths and encoded values. Use p.Set(data, Escape(value)). A historical reply incorrectly names p.SetString. |
| [#211](https://github.com/buger/jsonparser/issues/211) | SYS-REQ-033 | Delete must handle whitespace beside the removed comma. |
| [#210](https://github.com/buger/jsonparser/issues/210) | SYS-REQ-017, SYS-REQ-041, SYS-REQ-043 | Bound malformed lookups. Related to #143. The trace alone cannot establish the original input. |
| [#209](https://github.com/buger/jsonparser/issues/209) | SYS-REQ-009, SYS-REQ-010, SYS-REQ-033 | Delete followed by insertion must preserve unrelated bytes and caller storage. |
| [#203](https://github.com/buger/jsonparser/issues/203) | Out of scope | Passing Go packages as values is a language and application design question. |
| [#202](https://github.com/buger/jsonparser/issues/202) | SYS-REQ-007 | Enumerate ordered object names with ObjectEach to obtain a name at a specific position. |
| [#199](https://github.com/buger/jsonparser/issues/199) | SYS-REQ-001, SYS-REQ-006, SYS-REQ-009 | Bound the returned token capacity so append and Set cannot overwrite a neighboring array element. |
| [#198](https://github.com/buger/jsonparser/issues/198) | Out of scope | Comparative fastjson and gjson benchmarks. |
| [#188](https://github.com/buger/jsonparser/issues/188) | SYS-REQ-035, SYS-REQ-111 | Malformed Delete with an empty path segment must finish without panic or data loss. |
| [#187](https://github.com/buger/jsonparser/issues/187) | SYS-REQ-021, SYS-REQ-020 | Index the root array before traversing the object. Predicate queries are outside the path grammar. |
| [#185](https://github.com/buger/jsonparser/issues/185) | SYS-REQ-009, SYS-REQ-110 | Respect addressed array positions and preserve earlier entries. |
| [#184](https://github.com/buger/jsonparser/issues/184) | SYS-REQ-007, SYS-REQ-009 | Editing the callback value must not damage the object being traversed. |
| [#183](https://github.com/buger/jsonparser/issues/183) | Out of scope | Reporter replaced the issue text with a closure notice. No observable behavior remains. |
| [#182](https://github.com/buger/jsonparser/issues/182) | Out of scope | Fetching a URL is the caller's HTTP responsibility. SYS-REQ-116 accepts a supplied reader. |
| [#179](https://github.com/buger/jsonparser/issues/179) | SYS-REQ-042, SYS-REQ-046 | An unclosed container must end the scan, never loop. |
| [#178](https://github.com/buger/jsonparser/issues/178) | SYS-REQ-017, SYS-REQ-041 | Malformed nested input must fail without dereferencing a missing token. |
| [#177](https://github.com/buger/jsonparser/issues/177) | SYS-REQ-008, SYS-REQ-022 | Invalid array selector must not panic in EachKey. Replayed. |
| [#176](https://github.com/buger/jsonparser/issues/176) | SYS-REQ-006 | ArrayEachErr supports callback failure and early exit. |
| [#175](https://github.com/buger/jsonparser/issues/175) | SYS-REQ-112 | Count object members or array elements directly. |
| [#174](https://github.com/buger/jsonparser/issues/174) | SYS-REQ-008, SYS-REQ-021 | Keep matching nested paths through array positions. |
| [#172](https://github.com/buger/jsonparser/issues/172) | Out of scope | Combining two documents by a merge policy is outside the parser API. |
| [#171](https://github.com/buger/jsonparser/issues/171) | Out of scope | Structural diff and shape comparison require a separate document analysis API. |
| [#170](https://github.com/buger/jsonparser/issues/170) | SYS-REQ-001, SYS-REQ-018 | Root lookup returns the value type without a path. |
| [#169](https://github.com/buger/jsonparser/issues/169) | SYS-REQ-116 | Supply a file as io.Reader for incremental parsing. File ownership stays with the caller. |
| [#165](https://github.com/buger/jsonparser/issues/165) | SYS-REQ-008, SYS-REQ-024 | Preserve escaped ancestor names while resolving a descendant. Replayed. |
| [#164](https://github.com/buger/jsonparser/issues/164) | SYS-REQ-042, SYS-REQ-045, SYS-REQ-071 | A malformed string must end lookup with an error instead of an infinite scan. |
| [#163](https://github.com/buger/jsonparser/issues/163) | SYS-REQ-017, SYS-REQ-020 | Unusable input after a closing brace cannot justify indexing outside the object. |
| [#161](https://github.com/buger/jsonparser/issues/161) | Out of scope | The caller creates the goroutines and owns HTTP response lifecycle. The report does not isolate a parser worker. |
| [#160](https://github.com/buger/jsonparser/issues/160) | SYS-REQ-115 | Enable single-quoted JSON explicitly. Default decoding stays strict. |
| [#159](https://github.com/buger/jsonparser/issues/159) | SYS-REQ-006 | Skip valid whitespace before a root array. |
| [#158](https://github.com/buger/jsonparser/issues/158) | SYS-REQ-009, SYS-REQ-014 | Store URL text with SetString or a quoted JSON token. |
| [#157](https://github.com/buger/jsonparser/issues/157) | Out of scope | Treating all pathless data as an arbitrary string conflicts with SYS-REQ-018 root type detection. SYS-REQ-011 exposes the raw string body. |
| [#150](https://github.com/buger/jsonparser/issues/150) | SYS-REQ-006 | Leading JSON whitespace must not change iteration results. |
| [#148](https://github.com/buger/jsonparser/issues/148) | SYS-REQ-016, SYS-REQ-020 | A scalar parent cannot resolve a descendant in a sibling. Replayed. |
| [#147](https://github.com/buger/jsonparser/issues/147) | SYS-REQ-006, SYS-REQ-007 | Dynamic names are available through object callbacks under array elements. |
| [#146](https://github.com/buger/jsonparser/issues/146) | Out of scope | Obtaining the HTTP request body is transport I/O. SYS-REQ-018 addresses an already supplied root. |
| [#145](https://github.com/buger/jsonparser/issues/145) | SYS-REQ-010, SYS-REQ-033 | Delete must leave the caller's input intact. |
| [#144](https://github.com/buger/jsonparser/issues/144) | SYS-REQ-014 | Escape supplies a quoted JSON string literal. |
| [#143](https://github.com/buger/jsonparser/issues/143) | SYS-REQ-017, SYS-REQ-041, SYS-REQ-043 | Truncated lookup must not panic. No input survived in this historical report. |
| [#142](https://github.com/buger/jsonparser/issues/142) | SYS-REQ-003, SYS-REQ-015 | Use integer conversion for an exact int64. Display notation belongs to the caller. |
| [#141](https://github.com/buger/jsonparser/issues/141) | SYS-REQ-006, SYS-REQ-009 | Mutation of one borrowed array element cannot overwrite a neighboring element. |
| [#140](https://github.com/buger/jsonparser/issues/140) | SYS-REQ-002, SYS-REQ-021 | Read a URL string under an indexed element with the matching accessor. |
| [#138](https://github.com/buger/jsonparser/issues/138) | SYS-REQ-039, SYS-REQ-058, SYS-REQ-059 | Detect out-of-range integers and accept both int64 endpoints. |
| [#136](https://github.com/buger/jsonparser/issues/136) | Out of scope | The requester withdrew the dedicated Move proposal. SYS-REQ-009 and SYS-REQ-033 remain separate operations. |
| [#135](https://github.com/buger/jsonparser/issues/135) | Out of scope | Third-party licensing inquiry. |
| [#132](https://github.com/buger/jsonparser/issues/132) | SYS-REQ-116 | ReaderParser permits incremental reads without loading the complete document. |
| [#130](https://github.com/buger/jsonparser/issues/130) | Out of scope | Compiler escape analysis and ObjectEach allocation count require profiling. No allocation budget for object callbacks. |
| [#129](https://github.com/buger/jsonparser/issues/129) | SYS-REQ-006 | ArrayEachErr propagates callback errors. |
| [#128](https://github.com/buger/jsonparser/issues/128) | Out of scope | Version tagging policy. |
| [#127](https://github.com/buger/jsonparser/issues/127) | SYS-REQ-017, SYS-REQ-043 | Malformed structure and unfinished key scans must not panic. |
| [#126](https://github.com/buger/jsonparser/issues/126) | Out of scope | Generated codec benchmark methodology. |
| [#125](https://github.com/buger/jsonparser/issues/125) | Out of scope | Building a historical benchmarking harness. |
| [#123](https://github.com/buger/jsonparser/issues/123) | SYS-REQ-020, SYS-REQ-033 | Delete the requested root member without touching an identically named child. |
| [#122](https://github.com/buger/jsonparser/issues/122) | Out of scope | Android Studio installation is a platform integration question. |
| [#121](https://github.com/buger/jsonparser/issues/121) | SYS-REQ-008, SYS-REQ-085 | Report a failed selected value without scanning past the document. Replayed. |
| [#120](https://github.com/buger/jsonparser/issues/120) | SYS-REQ-009, SYS-REQ-033 | Edits over successive returned documents preserve siblings and separators. |
| [#117](https://github.com/buger/jsonparser/issues/117) | SYS-REQ-009, SYS-REQ-069, SYS-REQ-110 | Create missing indexed paths with array structure. |
| [#116](https://github.com/buger/jsonparser/issues/116) | SYS-REQ-016, SYS-REQ-020 | A scalar cannot satisfy a longer path through an unrelated object. |
| [#115](https://github.com/buger/jsonparser/issues/115) | SYS-REQ-115 | Unknown escapes require explicit opt-in. Decoding preserves the escaped byte and drops the backslash. |
| [#114](https://github.com/buger/jsonparser/issues/114) | SYS-REQ-112 | GetObjectLen and GetArrayLen expose counts. |
| [#113](https://github.com/buger/jsonparser/issues/113) | SYS-REQ-006, SYS-REQ-007 | Traverse object names and types in order. No standalone schema generator. |
| [#112](https://github.com/buger/jsonparser/issues/112) | SYS-REQ-113 | SetWildcard updates matching array elements using [*]. |
| [#108](https://github.com/buger/jsonparser/issues/108) | SYS-REQ-004, SYS-REQ-040 | Exponent notation is a floating-point input. GetInt requires integer syntax. |
| [#107](https://github.com/buger/jsonparser/issues/107) | Out of scope | Set preallocation is an implementation optimization without a contractual allocation count. |
| [#105](https://github.com/buger/jsonparser/issues/105) | SYS-REQ-002, SYS-REQ-092 | Decode upper basic multilingual plane escapes. |
| [#101](https://github.com/buger/jsonparser/issues/101) | SYS-REQ-001 | Get returns bytes, type, end offset and error. |
| [#100](https://github.com/buger/jsonparser/issues/100) | SYS-REQ-017, SYS-REQ-020 | Malformed input after an object boundary must not panic. Same shape as #163. |
| [#94](https://github.com/buger/jsonparser/issues/94) | SYS-REQ-017, SYS-REQ-042 | A malformed multi-level lookup must fail without panic. |
| [#93](https://github.com/buger/jsonparser/issues/93) | SYS-REQ-002, SYS-REQ-021 | Index both arrays to retrieve a nested Wikipedia response string. |
| [#91](https://github.com/buger/jsonparser/issues/91) | SYS-REQ-002, SYS-REQ-108 | GetString decodes an escaped slash. Get preserves raw escapes. |
| [#90](https://github.com/buger/jsonparser/issues/90) | SYS-REQ-016, SYS-REQ-020 | Exact member names matter. The maintainer and respondent found a mismatch in the requested path. |
| [#88](https://github.com/buger/jsonparser/issues/88) | SYS-REQ-008, SYS-REQ-021 | Index into a top-level array and then select an object member. |
| [#85](https://github.com/buger/jsonparser/issues/85) | Out of scope | Separate integer and float ValueType tags were declined. SYS-REQ-003 and SYS-REQ-004 cover typed conversion. |
| [#83](https://github.com/buger/jsonparser/issues/83) | SYS-REQ-052 | Return an element parse error to the ArrayEach caller. |
| [#81](https://github.com/buger/jsonparser/issues/81) | SYS-REQ-016, SYS-REQ-021 | Missing child of an indexed object returns a miss, not its parent. |
| [#80](https://github.com/buger/jsonparser/issues/80) | SYS-REQ-021 | Lookup by numeric array index. |
| [#79](https://github.com/buger/jsonparser/issues/79) | SYS-REQ-028 | A whitespace-only array contains no values and triggers no callbacks. |
| [#75](https://github.com/buger/jsonparser/issues/75) | Out of scope | Additional third-party benchmark target. |
| [#74](https://github.com/buger/jsonparser/issues/74) | SYS-REQ-001, SYS-REQ-007 | Public ValueType distinguishes tokens in lookup and callback results. |
| [#73](https://github.com/buger/jsonparser/issues/73) | SYS-REQ-006, SYS-REQ-021 | Select an object at a known array position. A callback byte offset is not an ordinal. |
| [#71](https://github.com/buger/jsonparser/issues/71) | Out of scope | MessagePack is a different wire format. |
| [#70](https://github.com/buger/jsonparser/issues/70) | SYS-REQ-006, SYS-REQ-021 | Iterate a top-level array or look up its first element. |
| [#69](https://github.com/buger/jsonparser/issues/69) | Out of scope | Throughput comparison lacks a reproducible corpus or contracted threshold. |
| [#67](https://github.com/buger/jsonparser/issues/67) | SYS-REQ-005, SYS-REQ-021 | Use two index selectors before reading the nested boolean. |
| [#66](https://github.com/buger/jsonparser/issues/66) | SYS-REQ-006, SYS-REQ-007, SYS-REQ-008 | Keep the original iteration APIs and compatible Each-prefixed aliases. Error-returning variants remain distinct. |
| [#65](https://github.com/buger/jsonparser/issues/65) | SYS-REQ-021 | Direct array index lookup. |
| [#61](https://github.com/buger/jsonparser/issues/61) | SYS-REQ-009 | Set updates the addressed field with an encoded JSON value. |
| [#57](https://github.com/buger/jsonparser/issues/57) | SYS-REQ-008 | Report all requested matching fields in one pass. Replayed. |
| [#56](https://github.com/buger/jsonparser/issues/56) | SYS-REQ-008 | A large valid paths list must not overflow a fixed scratch array. |
| [#55](https://github.com/buger/jsonparser/issues/55) | SYS-REQ-008 | Resolve identical leaf names under distinct parents. Replayed. |
| [#53](https://github.com/buger/jsonparser/issues/53) | SYS-REQ-006, SYS-REQ-008 | Stop the error-returning array and multi-key callbacks without changing the legacy signatures. |
| [#49](https://github.com/buger/jsonparser/issues/49) | SYS-REQ-002, SYS-REQ-108 | Decode the escaped newline while preserving raw lookup semantics. |
| [#42](https://github.com/buger/jsonparser/issues/42) | SYS-REQ-011 and STK-REQ-006 | Safe builds avoid unsafe string mapping. Returning identical bytes can require a copy. |
| [#34](https://github.com/buger/jsonparser/issues/34) | SYS-REQ-024 | Escaped member names must match their decoded keys. |
| [#26](https://github.com/buger/jsonparser/issues/26) | SYS-REQ-016 | A missing key gives NotExist and KeyPathNotFoundError. Reporter accepted typed errors. |
| [#16](https://github.com/buger/jsonparser/issues/16) | SYS-REQ-003 | Provide direct int64 lookup. |
| [#10](https://github.com/buger/jsonparser/issues/10) | SYS-REQ-005, SYS-REQ-025, SYS-REQ-036, SYS-REQ-092 | Reject invalid boolean tokens. Use the decoded string accessor for Unicode. |
| [#9](https://github.com/buger/jsonparser/issues/9) | Out of scope | Benchmark time-unit labeling. |
| [#6](https://github.com/buger/jsonparser/issues/6) | Out of scope | Project license selection. |
| [#5](https://github.com/buger/jsonparser/issues/5) | SYS-REQ-020 | Object lookup must stay within the selected scope. |
| [#4](https://github.com/buger/jsonparser/issues/4) | SYS-REQ-004, SYS-REQ-005 | Reading a boolean and numeric field must not panic. Old accessor names have changed. |
| [#3](https://github.com/buger/jsonparser/issues/3) | SYS-REQ-001, SYS-REQ-018, SYS-REQ-026 | Test well-formed JSON lookup. Selective extraction is not whole-document validation. |

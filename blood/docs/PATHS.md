# Paths, multiple lookups and wildcard edits

These examples are function bodies. Propagate `jsonparser.PathError` from
path parsing and `jsonparser.LookupError` from operations on a document.

## Reuse one path

```blood
let data = r#"{"people":[{"full.name":"Ada","age":36}]}"#
let name = jsonparser.compile_path(r#"$.people[0]."full.name""#)?
assert name.get_string(data)? == "Ada"
let edited = name.set(data, r#""Grace""#)?
assert name.get_string(edited)? == "Grace"
assert std.bytes.eq(name.delete(data), r#"{"people":[{"age":36}]}"#)
```

`parse_path` returns an owned `Vec<str>`. A `CompiledPath` keeps that vector
and lends its components through `parts()`. The same components work with
any function taking a path, including the wildcard functions. The compiled
methods are `get`, `get_string`, `get_int`, `set`, `delete`, `elements` and
`each_key`. As in Go, wildcard expansion requires a wildcard operation.

A single `$` selects the root. The optional root prefix, dots, bracketed
decimal indices, `[*]` and JSON-quoted keys follow Go's ParsePath grammar.
Quoting a key protects dots and brackets during parsing. Array traversal
interprets index components according to the current container.

## Look up several paths

```blood
let data = r#"{"id":3,"people":[{"name":"Ada"}]}"#
let hits = jsonparser.each_key(data, [["people", "[0]", "name"], ["id"]])
loop {
    let .Some((requested, value)) = hits.next()? else { break }
    if requested == 0 { assert std.bytes.eq(value.bytes(), "Ada") }
    if requested == 1 { assert std.bytes.eq(value.raw, "3") }
}
```

The index refers to the requested path. Object members are visited in
document order. For a selected array element, requests are processed in
caller order. Missing paths produce no hit. Repeating a request produces
a hit for each copy. Each hit borrows the original token, including an
exclusive `end` offset. The iterator’s `offset()` returns Go’s EachKey
completion position once every path has matched, and `.None` otherwise. To stop early, break out of the loop or propagate
your own error. This covers Go's EachKey and EachKeyErr callback use cases.

## Expand arrays and update all matching elements

```blood
let data = r#"{"groups":[{"ids":[7,8]}, {}, {"ids":[9]}]}"#
let path = jsonparser.parse_path("groups[*].ids[*]")?
let values = jsonparser.each_key_wildcard(data, path)?
let expected = [7i64, 8i64, 9i64]
loop {
    let .Some((index, value)) = values.next()? else { break }
    assert jsonparser.get_int(value.raw, [])? == expected[index]
}
let updated = jsonparser.set_wildcard(data, "0", path)?
assert std.bytes.eq(updated, r#"{"groups":[{"ids":[0,0]}, {}, {"ids":[0]}]}"#)
```

Here the index counts matches. `array_each_wildcard` accepts an optional
terminal `[*]` on a single array path. Use `each_key_wildcard` for repeated
wildcards. An absent initial array fails. Missing inner arrays are skipped.
Applying a wildcard to a selected non-array fails with `WrongType`.

A wildcard write can create a missing suffix inside each selected element.
It cannot jump to a later duplicate key to find an existing suffix. The
implementation appends unchanged spans and edits to an owned vector as it
walks the original input.

## Check the Go and Blood consumers

Run `python3 -B blood/compat/paths_parity.py` from the repository root. It calls
the local Go package to derive path components, ordered matches and edited
bytes, then checks them from a separate Blood package. Its 27 scenarios
include duplicate keys, sparse branches, escaped names, scalar replacement
and 68 requests for two array indices. They supplement the generated
tests in [paths_properties_tests.blood](../paths_properties_tests.blood).

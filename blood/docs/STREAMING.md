# Streaming and optional JSON syntax

## Reading in chunks

Use `ReaderParser.new(path, config)` for a single lookup or
`ReaderParser.array(config)` for the elements of a top-level array.
The caller handles files, sockets and read errors. This lets the parser
run without filesystem or network capabilities.

```blood
let path = ["person", "name"]
let r = jsonparser.ReaderParser.new(path, jsonparser.DEFAULT_CONFIG)
assert r.feed(r#"{"person":{"name":"Ad"#)? == 21
assert !r.ready()
let used = r.feed(r#"a"}}"#)?
assert used == 2
assert r.get_string()? == "Ada"
```

`feed` returns the number of bytes consumed. Pass any remaining suffix
to the next call. A number may end at the first delimiter in a new chunk,
so a return of zero can mean a value just became ready. `get()` borrows
the selected bytes until the next mutation. Its `end` is the absolute
exclusive offset, including bytes from previous chunks. `get_string()`
decodes a string. A lookup stops on its first complete match, even if the
rest of the input has yet to arrive.

For arrays, process each ready value and then call `advance()`. A function
like this can process successive chunks and return any unused suffix to
the caller via the consumed byte count.

```blood
priv fn consume(mut r: jsonparser.ReaderParser, chunk: [u8], mut total: i64)
    -> u64 fails { jsonparser.LookupError } {
    let i = 0u64
    while i < chunk.len() && !r.done() {
        i += r.feed(chunk[i..])?
        if r.ready() {
            let item = r.get()?
            total += jsonparser.get_int(item.raw, [])?
            r.advance()?
        }
    }
    i
}

test "streaming sum" {
    let r = jsonparser.ReaderParser.array(jsonparser.DEFAULT_CONFIG)
    let total = 0i64
    assert consume(mut r, "[1,2", mut total)? == 4
    assert consume(mut r, "0,3] extra", mut total)? == 4
    r.finish()?
    assert total == 24
}
```

A hundred consecutive empty chunks fail with `LookupError.NoProgress`.
Call `finish()` at EOF to complete a final scalar, detect a truncated
document or report a missing path. On a successful lookup, retrieve
the ready value before advancing. An array is complete when `done()`
becomes true. A missing path also stops a lookup and `get()` reports
`LookupError.Missing`.

Each call consumes at most 64 KiB or a smaller nonzero
`Config.max_buffer_size`. The reader compares plain member names directly in
the supplied chunk when possible. Split or escaped names use a reusable
buffer. The reader keeps its path, nesting stack and the current key or
selected value between calls. Large names and values may exceed the read
window. The [benchmarks](../../benchmark/REUSE.md) include seven-byte feeds.

The reader checks skipped containers with the same frame stack used for
path descent. It validates skipped numbers and literals incrementally and
retains at most four bytes of a skipped string for a UTF-8 scalar. The
depth limit of 128 includes enclosing frames. A string or container can
be ready as soon as its closing byte arrives, before a following separator
is available.

## Optional syntax

`DEFAULT_CONFIG` disables both syntax extensions. `LENIENT` enables both.
Set `allow_single_quotes` and `allow_unknown_escapes` independently on a
`Config` to enable just one. Unknown escapes lose the backslash when
decoded. Invalid Unicode escapes and unescaped controls still fail string
decoding.

```blood
let data = r#"{'name':'A\qda','visits':1}"#
assert jsonparser.LENIENT.get_string(data, ["name"])? == "Aqda"
let edited = jsonparser.LENIENT.set(data, "2", ["visits"])?
assert std.bytes.eq(edited, r#"{'name':'A\qda','visits':2}"#)
```

The configuration also exposes `get`, `elements`, `fields` and `delete`.
Use `next_decoded()` to decode field names and `next()` to borrow raw keys.
With optional syntax enabled, ordinary JSON still uses the original input.
An apostrophe in `"don't"` or a standard escape such as `\n` needs no
rewrite. When a field uses an enabled extension, the parser copies the
unchanged prefix, rewrites the rest in scratch space and maps offsets back
to the original bytes. Edits preserve untouched escapes and quote styles.

The reader only normalizes individual keys and values. Split keys can use
its retained buffer, even with ordinary JSON escapes. The package-level
functions skip the optional syntax scan entirely. See the [measurements](../../benchmark/REUSE.md#further-reuse-in-go-and-blood)
for long strings and documents with many short fields.

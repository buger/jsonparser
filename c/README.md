# jsonparser for C11

The experimental C reader consists of [jsonparser.c](jsonparser.c) and
[jsonparser.h](jsonparser.h). Compile the source with your program.
It uses the C standard library, takes a pointer and byte count, and
borrows the input. The parser allocates no heap memory. It needs neither
a terminating zero nor padding. No Go runtime, Blood compiler, C++ or
assembly files are involved.

## Read a value

Save this as `example.c` in the repository root.

```c
#include "jsonparser.h"
#include <inttypes.h>
#include <stdio.h>

int main(void) {
    const char data[] = "{\"users\":[{\"id\":7,\"name\":\"Ada\"}]}";
    const char *path[] = {"users", "[0]", "id"};
    jp_value v;
    if (jp_validate(data, sizeof data - 1) != JP_OK) return 1;
    if (jp_get(data, sizeof data - 1, path, 3, &v) != JP_OK) return 1;

    jp_cursor c;
    int64_t id;
    jp_init(&c, v.data, v.len);
    if (jp_i64(&c, &id) != JP_OK) return 1;
    printf("User %" PRId64 "\n", id);
    return 0;
}
```

```sh
cc -O3 -std=c11 -Ic example.c c/jsonparser.c -o example
./example
```

**Validation is explicit.** `jp_validate` checks one complete JSON value,
its grammar, number spelling, UTF-8 and escapes. It rejects unpaired
surrogates, trailing data and depths above 128 containers. Inline numbers
can exceed the signed 64-bit range. `jp_i64` checks the range at conversion.

`jp_get` and the cursor stop when they can return a result. While skipping
a container they track nesting and quotes but can pass over malformed
interior syntax. For example, on `{"skip":[1 2],"answer":7}` a search for
`answer` can succeed while validation fails. Validate first if acceptance
of the whole document matters.

`jp_get` restarts from the root. It uses the first occurrence of each key,
even if a later duplicate would complete a longer path. Array components
are zero-based. The same `"[0]"` is a literal key inside an object.
Pass `NULL, 0` for the path and component count to borrow the root.
String spans **include the quotes**. Use `jp_unescape` for decoded UTF-8,
including embedded zeros. Pass a null destination to measure its byte count.

## Traverse once

Use a cursor for fields in source order. For the same input, this reads
every user ID without looking up `users` for each row.

```c
int print_users(const char *data, size_t len) {
    jp_cursor c;
    jp_init(&c, data, len);
    if (jp_object(&c) != JP_OK || jp_find(&c, "users", 5) != JP_OK ||
        jp_array(&c) != JP_OK) return 1;
    jp_status s;
    while ((s = jp_next(&c)) == JP_OK) {
        int64_t id;
        if (jp_object(&c) != JP_OK || jp_find(&c, "id", 2) != JP_OK ||
            jp_i64(&c, &id) != JP_OK || jp_close(&c) != JP_OK) return 1;
        printf("%" PRId64 "\n", id);
    }
    return s == JP_DONE ? 0 : 1;
}
```

- Enter a container with `jp_object` or `jp_array`. For each `jp_key`,
  `jp_find` or `jp_next` success, consume the pending value with `jp_read`,
  `jp_i64` or a nested traversal. Keys passed to `jp_find` are decoded,
  length-delimited bytes and may contain zeros.
- `jp_next` and `jp_key` close the current container on `JP_DONE`.
  `jp_find` searches only the remaining fields and closes the object on
  `JP_MISSING`. `jp_close` skips the remainder between items.
- After `jp_array`, call `jp_ints` for batches of signed 64-bit integers.
  Consume each successful batch before the next call. `JP_DONE` ends the
  array. A failed batch can partially overwrite the output buffer.
- Keep input alive and unchanged while using any borrowed result. Discard
  the cursor on a parse error. Use separate cursors for concurrent readers.

## Reuse a layout

For repeated records, describe the traversal once with a selector. This
prints `12` and `34`. The first call learns the byte ranges to check and
the position of the result. The second checks all nine bytes and borrows
the new ID from the current record.

```c
#include "jsonparser.h"
#include <stdio.h>

static jp_status select_id(jp_cursor *c, jp_plan *plan) {
    jp_status s = jp_object(c);
    if (s == JP_OK) s = jp_find(c, "id", 2);
    if (s == JP_OK) s = jp_capture(c, plan);
    return s;
}

int main(void) {
    unsigned char rules[128];  /* inputs up to 64 bytes */
    jp_slot slots[1];
    jp_plan plan;
    jp_plan_init(&plan, select_id, rules, sizeof rules, slots, 1);
    const char records[][10] = {"{\"id\":12}", "{\"id\":34}"};
    for (size_t i = 0; i < 2; ++i) {
        jp_value id;
        if (jp_apply(&plan, records[i], sizeof records[i] - 1) != JP_OK ||
            jp_result(&plan, 0, &id) != JP_OK) return 1;
        fwrite(id.data, 1, id.len, stdout);
        putchar('\n');
    }
    return 0;
}
```

- `jp_apply` validates the **complete** input, including fields the selector
  ignores. On a new layout it calls the selector and records one span per
  `jp_capture`. Read results at indices `0` through `plan.count - 1` after
  success. An error clears the results. Keep the input unchanged while
  using those spans.
- Use only the supplied cursor inside the selector. Base the traversal
  on field names, kinds and array positions. The selector can be skipped
  on any matching input, so keep side effects, filtering by value and
  numeric conversion outside it. Use `jp_i64` on a fresh cursor over a
  number span to check the current value's range.
- Matching permits plain ASCII string contents and digits to vary within
  their existing positions. Quotes, escapes, UTF-8 sequences, keys,
  punctuation, signs, whitespace and literals must match exactly. A
  change in field width or order triggers a new traversal. The selector
  must still handle the new order. For arbitrary key order use `jp_key`.
- Provide scratch of twice the maximum document length, plus one `jp_slot`
  per captured value. Check for overflow before doubling a runtime size.
  Insufficient room returns `JP_SPACE`. Keep both buffers alive,
  unmodified and separate from the input. Scratch retains literal bytes
  from earlier records. Use a separate plan per concurrent reader.
- For a few recurring layouts, `jp_try_apply` tests one plan without
  replacing it. Only `1` permits reading this input's results. On `0`
  try another plan or call `jp_apply` to validate and learn. The
  [benchmark](../benchmark/c/plan.c) shows a bounded pool. For one-off
  inputs or constantly changing layouts, use the cursor directly.

This experimental C implementation covers reads and validation. Writes,
incremental I/O, wildcard queries and floating-point conversion remain
outside the C API. A floating-point token is available as a raw number span.

## Tests and measurements

Run `make test-c` from the repository root with Python 3 and a C11
compiler. The target tests normal builds and `-DJP_PORTABLE`, which
disables optional bit-counting builtins and the little-endian ARM64
NEON paths for skipping, integer batches and layout checks. Other
architectures use the same C11 fallback for those paths. The
[differential test](differential.py) compares raw spans, types, decoded
strings and integer conversions with generated Python data.

The [benchmark report](../benchmark/c/README.md) separates repeated paths,
forward traversal, first and repeated plan reads, validation and integer conversion.

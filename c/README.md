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

This first C implementation covers reads and validation. Writes, incremental
I/O, wildcard queries, learned plans and floating-point conversion remain
outside the C API. A floating-point token is available as a raw number span.

## Tests and measurements

Run `make test-c` from the repository root with Python 3 and a C11
compiler. The target tests normal builds and `-DJP_PORTABLE`, which
disables the optional compiler builtins for bit counting. The
[differential test](differential.py) compares raw spans, types, decoded
strings and integer conversions with generated Python data.

The [benchmark report](../benchmark/c/README.md) separates repeated paths,
forward traversal, validation and integer conversion.

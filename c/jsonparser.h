#ifndef JSONPARSER_H
#define JSONPARSER_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef enum {
    JP_OK, JP_DONE, JP_MISSING, JP_TYPE, JP_INVALID, JP_RANGE, JP_DEPTH, JP_SPACE
} jp_status;

typedef enum { JP_STRING, JP_NUMBER, JP_OBJECT, JP_ARRAY, JP_BOOL, JP_NULL } jp_kind;

/* Pass valid cursor and output pointers unless a function explicitly allows
 * NULL. Input can be unaligned and does not need a sentinel or padding.
 * Results are usable only on JP_OK, except for documented counts. */

/* Borrowed input. String spans include their quotes, containers their brackets. */
typedef struct {
    const char *data;
    size_t len;
    jp_kind kind;
} jp_value;

#define JP_MAX_DEPTH 128

/* Validate one complete document, including UTF-8 and trailing whitespace. */
jp_status jp_validate(const char *data, size_t len);

/* Read a path from the start. Array components use "[0]", "[1]", etc.
 * Object components are NUL-terminated decoded keys. First occurrence wins.
 * A path of length zero returns the root. This is selective extraction.
 * To check the grammar of every byte, call jp_validate separately. */
jp_status jp_get(const char *data, size_t len, const char *const *path,
                 size_t count, jp_value *out);

/* Decode a quoted string to UTF-8. No terminating NUL is added.
 * Use a separate buffer or decode in place at the start of a writable value.
 * Use dst == NULL to measure. On JP_SPACE, *written is the required size. */
jp_status jp_unescape(jp_value value, char *dst, size_t capacity, size_t *written);

/* Forward-only traversal. Initialize with jp_init. Treat fields as private.
 * After an error other than JP_DONE or JP_MISSING, discard the cursor. */
typedef struct {
    const char *p, *end;
    unsigned depth;
    char stack[JP_MAX_DEPTH];
} jp_cursor;

void jp_init(jp_cursor *c, const char *data, size_t len);
jp_status jp_object(jp_cursor *c);
jp_status jp_array(jp_cursor *c);
/* On success, consume the value with jp_read, jp_i64 or a nested traversal.
 * JP_DONE closes the container. Keys are returned as quoted JSON strings. */
jp_status jp_key(jp_cursor *c, jp_value *key);
jp_status jp_next(jp_cursor *c);
/* Search remaining object members. JP_MISSING closes the object. */
jp_status jp_find(jp_cursor *c, const char *key, size_t len);
/* Skip remaining members/elements and consume the closing delimiter. */
jp_status jp_close(jp_cursor *c);
jp_status jp_read(jp_cursor *c, jp_value *out);
jp_status jp_i64(jp_cursor *c, int64_t *out);
/* After jp_array, consume up to capacity integers. JP_DONE returns zero
 * items and closes the array. Pass a positive capacity. */
jp_status jp_ints(jp_cursor *c, int64_t *dst, size_t capacity, size_t *count);

#ifdef __cplusplus
}
#endif
#endif

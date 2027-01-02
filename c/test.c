#include "jsonparser.h"

#include <inttypes.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define CHECK(expr) do { \
    if (!(expr)) { \
        fprintf(stderr, "%s:%d: %s\n", __FILE__, __LINE__, #expr); \
        exit(EXIT_FAILURE); \
    } \
} while (0)
#define LIT(s) (s), (sizeof(s) - 1)
#define COUNT(a) (sizeof(a) / sizeof((a)[0]))

static void span(jp_value v, jp_kind kind, const char *raw) {
    CHECK(v.kind == kind && v.len == strlen(raw));
    CHECK(memcmp(v.data, raw, v.len) == 0);
}

static void decoded(jp_value v, const char *expected, size_t len) {
    size_t n;
    char buf[80];
    CHECK(len < sizeof(buf));
    CHECK(jp_unescape(v, NULL, 0, &n) == JP_OK && n == len);
    if (len) {
        CHECK(jp_unescape(v, buf, len - 1, &n) == JP_SPACE && n == len);
    }
    memset(buf, '?', sizeof(buf));
    CHECK(jp_unescape(v, buf, len, &n) == JP_OK && n == len);
    CHECK(memcmp(buf, expected, n) == 0 && buf[n] == '?');
}

static void validation(void) {
    static const char *const valid[] = {
        " \n null\t ", "true", "-0.12e+34", "\"\"", "[]", "{}",
        "[false, 1, {\"\":\"\\u0000\",\"x\":\"\\ud83d\\ude00\"}]",
        "\"\xc2\xa2\xe2\x82\xac\xf0\x9f\x98\x80\""
    };
    static const char *const invalid[] = {
        "", " ", "[", "[1 2]", "[1,]", "{\"a\" 1}", "{\"a\":1,}", "[] {}",
        "true null", "01", "+1", "1.", "-.5", "1e+", "\"\\x20\"", "\"\n\"",
        "\"\\ud800\"", "\"\\udfff\"", "\"\\ud83d\\u0042\"", "\"\\u0\"",
        "\"\x80\"", "\"\xc0\xaf\"", "\"\xe2\x82\"", "\"\xed\xa0\x80\"",
        "\"\xf4\x90\x80\x80\"", "{\"\xff\":true}"
    };
    for (size_t i = 0; i < COUNT(valid); i++)
        CHECK(jp_validate(valid[i], strlen(valid[i])) == JP_OK);
    for (size_t i = 0; i < COUNT(invalid); i++)
        CHECK(jp_validate(invalid[i], strlen(invalid[i])) != JP_OK);
    CHECK(jp_validate(LIT("true\0")) != JP_OK);

    char nested[2 * (JP_MAX_DEPTH + 1) + 1];
    size_t n = JP_MAX_DEPTH + 1;
    memset(nested, '[', n);
    nested[n] = '0';
    memset(nested + n + 1, ']', n);
    CHECK(jp_validate(nested + 1, sizeof(nested) - 2) == JP_OK);
    CHECK(jp_validate(nested, sizeof(nested)) != JP_OK);
}

static void paths(void) {
    const char doc[] = " \n{\"\\u0061\":[{\"[0]\":{\"\":\"first\"}}],\"a\":0,"
                       "\"\\ud83d\\ude00\":\"\\u0000\\ud83d\\ude00\\/\\b\\f\\n\\r\\t\\\"\\\\\"}\t";
    const char *const keys[] = {"a", "[0]", "[0]", ""};
    const char *const emoji[] = {"\xf0\x9f\x98\x80"};
    const char *const missing[] = {"a", "[1]"};
    jp_value v;
    CHECK(jp_validate(LIT(doc)) == JP_OK);
    CHECK(jp_get(LIT(doc), NULL, 0, &v) == JP_OK);
    CHECK(v.kind == JP_OBJECT && v.data == doc + 2 && v.len == sizeof(doc) - 4);
    CHECK(jp_get(LIT(doc), keys, 1, &v) == JP_OK);
    span(v, JP_ARRAY, "[{\"[0]\":{\"\":\"first\"}}]");
    CHECK(jp_get(LIT(doc), keys, COUNT(keys), &v) == JP_OK);
    span(v, JP_STRING, "\"first\"");
    CHECK(v.data == strstr(doc, "\"first\""));
    CHECK(jp_get(LIT(doc), missing, COUNT(missing), &v) != JP_OK);
    CHECK(jp_get(LIT(doc), emoji, 1, &v) == JP_OK);
    decoded(v, LIT("\0\xf0\x9f\x98\x80/\b\f\n\r\t\"\\"));
    CHECK(jp_get(LIT("\"\""), NULL, 0, &v) == JP_OK);
    decoded(v, LIT(""));
}

static void traversal(void) {
    const char doc[] = "[{\"x\":[],\"a\":1,\"a\\u0000b\":2,\"last\":true},"
                       "{\"\\u03bb\":[{\"nested\":\"[}]\"},null,3.5]},[],{}]";
    jp_cursor c;
    jp_value v;
    int64_t number;
    jp_init(&c, LIT(doc));
    CHECK(jp_array(&c) == JP_OK);
    CHECK(jp_next(&c) == JP_OK && jp_object(&c) == JP_OK);
    CHECK(jp_find(&c, LIT("a\0b")) == JP_OK);
    CHECK(jp_i64(&c, &number) == JP_OK && number == 2);
    CHECK(jp_find(&c, LIT("a")) == JP_MISSING); /* cannot search backwards */
    CHECK(jp_next(&c) == JP_OK && jp_object(&c) == JP_OK);
    CHECK(jp_key(&c, &v) == JP_OK);
    span(v, JP_STRING, "\"\\u03bb\"");
    decoded(v, LIT("\xce\xbb"));
    CHECK(jp_array(&c) == JP_OK && jp_next(&c) == JP_OK);
    CHECK(jp_read(&c, &v) == JP_OK);
    span(v, JP_OBJECT, "{\"nested\":\"[}]\"}");
    CHECK(jp_next(&c) == JP_OK && jp_read(&c, &v) == JP_OK);
    span(v, JP_NULL, "null");
    CHECK(jp_close(&c) == JP_OK);
    CHECK(jp_key(&c, &v) == JP_DONE);
    CHECK(jp_next(&c) == JP_OK && jp_array(&c) == JP_OK);
    CHECK(jp_next(&c) == JP_DONE);
    CHECK(jp_next(&c) == JP_OK && jp_object(&c) == JP_OK);
    CHECK(jp_close(&c) == JP_OK);
    CHECK(jp_next(&c) == JP_DONE);
}

static void integers(void) {
    const char *const invalid[] = {
        "9223372036854775808", "-9223372036854775809", "18446744073709551616",
        "0.1", "\"12\"", "null"
    };
    jp_cursor c;
    int64_t value;
    for (size_t i = 0; i < COUNT(invalid); i++) {
        jp_init(&c, invalid[i], strlen(invalid[i]));
        CHECK(jp_i64(&c, &value) != JP_OK);
    }
    size_t count;
    jp_init(&c, LIT("[9223372036854775808]"));
    CHECK(jp_array(&c) == JP_OK);
    jp_status status = jp_ints(&c, &value, 1, &count);
    CHECK(status != JP_OK && status != JP_DONE);
    jp_init(&c, LIT("-9223372036854775808"));
    CHECK(jp_i64(&c, &value) == JP_OK && value == INT64_MIN);
    jp_init(&c, LIT(" 9223372036854775807 "));
    CHECK(jp_i64(&c, &value) == JP_OK && value == INT64_MAX);

    /* Across batch boundaries the concatenated stream must exactly equal
       the original sequence, including the parent value after the array. */
    const size_t widths[] = {1, 2, 7, 8, 15, 16, 31, 32, 63, 64, 65, 128};
    int64_t expect[257], batch[128];
    char doc[8192] = "[[";
    size_t used = 2;
    for (size_t i = 0; i < COUNT(expect); i++) {
        expect[i] = i == 0 ? INT64_MIN : i == 256 ? INT64_MAX :
                    i % 5 == 0 ? -(int64_t)i : (int64_t)(i * i);
        int n = snprintf(doc + used, sizeof(doc) - used, "%s%" PRId64,
                         i == 0 ? "" : i % 17 ? "," : ",\n ", expect[i]);
        CHECK(n > 0 && (size_t)n < sizeof(doc) - used);
        used += (size_t)n;
    }
    CHECK(used + 8 <= sizeof(doc));
    memcpy(doc + used, "],[],42]", 8);
    for (size_t j = 0; j < COUNT(widths); j++) {
        jp_init(&c, doc, used + 8);
        CHECK(jp_array(&c) == JP_OK && jp_next(&c) == JP_OK && jp_array(&c) == JP_OK);
        size_t pos = 0;
        for (;;) {
            status = jp_ints(&c, batch, widths[j], &count);
            if (status == JP_DONE) break;
            CHECK(status == JP_OK && count > 0 && count <= widths[j]);
            CHECK(pos + count <= COUNT(expect));
            for (size_t i = 0; i < count; i++) CHECK(batch[i] == expect[pos++]);
        }
        CHECK(pos == COUNT(expect) && count == 0);
        CHECK(jp_next(&c) == JP_OK && jp_array(&c) == JP_OK);
        CHECK(jp_ints(&c, batch, widths[j], &count) == JP_DONE && count == 0);
        CHECK(jp_next(&c) == JP_OK && jp_i64(&c, &value) == JP_OK && value == 42);
        CHECK(jp_next(&c) == JP_DONE);
    }
}

/* Slide quotes, escapes and real closers across both word and block edges. */
static void boundaries(void) {
    char doc[512];
    for (int i = 0; i < 192; ++i) {
        int n = snprintf(doc, sizeof doc,
            "{\"skip\":[{\"key\":\"%0*d\\\"[}\\\\|]\",\"b\":[{},true]}],\"after\":7}", i+1, 1);
        CHECK(n > 0 && (size_t)n < sizeof doc);
        const char *const path[] = {"after"};
        jp_value v;
        CHECK(jp_validate(doc, (size_t)n) == JP_OK);
        CHECK(jp_get(doc, (size_t)n, path, 1, &v) == JP_OK);
        span(v, JP_NUMBER, "7");
        CHECK(jp_get(doc, (size_t)n, NULL, 0, &v) == JP_OK);
        CHECK(v.kind == JP_OBJECT && v.len == (size_t)n);
        for (int j = 0; j < n; ++j) {
            CHECK(jp_validate(doc, (size_t)j) != JP_OK);
            CHECK(jp_get(doc, (size_t)j, NULL, 0, &v) != JP_OK);
        }
    }
    const char *const key[] = {"\\u0061"};
    jp_value v;
    CHECK(jp_get(LIT("{\"\\u0061\":1,\"\\\\u0061\":2}"), key, 1, &v) == JP_OK);
    span(v, JP_NUMBER, "2");
    CHECK(jp_get(LIT("{\"x\":1,\"x\":2}"), (const char *[]){"x"}, 1, &v) == JP_OK);
    span(v, JP_NUMBER, "1");
    char escaped[] = "\"ok\\u0021\"";
    CHECK(jp_get(LIT(escaped), NULL, 0, &v) == JP_OK);
    size_t n;
    CHECK(jp_unescape(v, escaped, sizeof escaped, &n) == JP_OK);
    CHECK(n == 3 && !memcmp(escaped, "ok!", 3));
}

static void decimal_runs(void) {
    char doc[2048];
    size_t len = 1;
    doc[0] = '[';
    int64_t want[64], got[64], v = 1;
    for (size_t i = 0; i < COUNT(want); ++i) {
        if (i && i % 4 == 0) v *= 10;
        want[i] = i % 4 == 3 ? -v : v;
        int added = snprintf(doc + len, sizeof(doc) - len, "%" PRId64 "%c",
                             want[i], i == COUNT(want) - 1 ? ']' : ',');
        CHECK(added > 0 && (size_t)added < sizeof(doc) - len);
        len += (size_t)added;
    }
    jp_cursor c;
    size_t n;
    CHECK(jp_validate(doc, len) == JP_OK);
    jp_init(&c, doc, len);
    CHECK(jp_array(&c) == JP_OK);
    CHECK(jp_ints(&c, got, COUNT(got), &n) == JP_OK && n == COUNT(got));
    for (size_t i = 0; i < n; ++i) CHECK(want[i] == got[i]);
    CHECK(jp_ints(&c, got, COUNT(got), &n) == JP_DONE && n == 0);
    const char *const bad[] = {"-0.1", "12e4", "-", "01", "00", "+1", "1 2", "1,", "123a"};
    for (size_t i = 0; i < COUNT(bad); ++i) {
        int size = snprintf(doc, sizeof(doc), "[1234,5678,%s,2222,3333,4444,5555,6666]", bad[i]);
        CHECK(size > 0 && (size_t)size < sizeof(doc));
        if (i >= 2) CHECK(jp_validate(doc, (size_t)size) != JP_OK);
        else CHECK(jp_validate(doc, (size_t)size) == JP_OK);
        jp_init(&c, doc, (size_t)size);
        CHECK(jp_array(&c) == JP_OK);
        CHECK(jp_ints(&c, got, COUNT(got), &n) != JP_OK);
    }
}

int main(void) {
    boundaries();
    decimal_runs();
    validation();
    paths();
    traversal();
    integers();
    puts("C parser tests passed");
    return 0;
}

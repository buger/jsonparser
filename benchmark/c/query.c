#include "timing.h"
#include "jsonparser.h"

static void setup(size_t len) { (void)len; }
static void finish(void) {}

static void check(jp_status s) {
    require(s == JP_OK, "C cursor failed");
}

#define FIND(key) check(jp_find(&c, key, sizeof(key) - 1))

static int64_t number(jp_cursor *c) {
    int64_t n;
    check(jp_i64(c, &n));
    return n;
}

/* Like Go Get, hash the borrowed body. The fixtures have no JSON escapes
 * in the requested strings. */
static uint64_t text(uint64_t h, jp_cursor *c) {
    jp_value v;
    check(jp_read(c, &v));
    require(v.kind == JP_STRING, "expected string");
    return add(h, v.data + 1, v.len - 2);
}

/* Restart the search for each named path, just as the historical Go
 * loop does. Use a separate cursor for each array and borrow its rows. */
#ifdef C_PATHS
static jp_value lookup(jp_value v, const char *const keys[], size_t n) {
    jp_value result;
    check(jp_get(v.data, v.len, keys, n, &result));
    return result;
}

#define GET(v, ...) lookup(v, (const char *[]){__VA_ARGS__}, \
    sizeof((const char *[]){__VA_ARGS__}) / sizeof(const char *))

static uint64_t hash(uint64_t h, jp_value v) {
    if (v.kind == JP_NULL) return add(h, v.data, v.len);
    require(v.kind == JP_STRING, "expected string");
    return add(h, v.data + 1, v.len - 2);
}

static uint64_t as_int(jp_value v) {
    jp_cursor c;
    jp_init(&c, v.data, v.len);
    return (uint64_t)number(&c);
}

static uint64_t paths(char *data, size_t len, enum mode mode) {
    jp_value root = {data, len, JP_OBJECT}, row;
    uint64_t h = 0;
    jp_cursor c;
    jp_status s;
    if (mode == SMALL) {
        h = hash(0, GET(root, "uuid")) * 31 + as_int(GET(root, "tz"));
        return hash(h, GET(root, "ua")) * 31 + as_int(GET(root, "st"));
    }
    jp_init(&c, data, len);
    if (mode == ARRAY_INT) {
        check(jp_array(&c));
        while ((s = jp_next(&c)) == JP_OK) h += (uint64_t)number(&c);
        require(s == JP_DONE, "expected array");
        return h;
    }
    check(jp_object(&c));
    if (mode == MEDIUM) {
        h = hash(h, GET(root, "person", "name", "fullName"));
        h = h * 31 + as_int(GET(root, "person", "github", "followers"));
        h = hash(h, GET(root, "company"));
        FIND("person");
        check(jp_object(&c));
        FIND("gravatar");
        check(jp_object(&c));
        FIND("avatars");
    } else {
        FIND("users");
    }
    check(jp_array(&c));
    while ((s = jp_next(&c)) == JP_OK) {
        check(jp_read(&c, &row));
        h = hash(h, GET(row, mode == MEDIUM ? "url" : "username"));
    }
    require(s == JP_DONE, "expected array");
    if (mode == MEDIUM) return h;
    jp_init(&c, data, len);
    check(jp_object(&c));
    FIND("topics");
    check(jp_object(&c));
    FIND("topics");
    check(jp_array(&c));
    while ((s = jp_next(&c)) == JP_OK) {
        check(jp_read(&c, &row));
        h = hash(h * 31 + as_int(GET(row, "id")), GET(row, "slug"));
    }
    require(s == JP_DONE, "expected topics");
    return h;
}
#endif

static uint64_t once(char *data, size_t len, enum mode mode) {
    if (mode == VALIDATE) return jp_validate(data, len) == JP_OK;
#ifdef C_PATHS
    return paths(data, len, mode);
#endif
#ifdef C_VALIDATE_FIRST
    check(jp_validate(data, len));
#endif
    jp_cursor c;
    jp_init(&c, data, len);
    jp_status s;
    uint64_t h = 0;
    if (mode == ARRAY_INT) {
        int64_t values[128];
        size_t n;
        check(jp_array(&c));
        while ((s = jp_ints(&c, values, 128, &n)) == JP_OK) {
            for (size_t i = 0; i < n; ++i) h += (uint64_t)values[i];
        }
        require(s == JP_DONE, "expected integer array");
        return h;
    }
    check(jp_object(&c));
    if (mode == SMALL) {
        FIND("st");
        int64_t st = number(&c);
        FIND("uuid");
        h = text(h, &c);
        FIND("ua");
        jp_value ua;
        check(jp_read(&c, &ua));
        require(ua.kind == JP_STRING, "expected ua");
        FIND("tz");
        h = h * 31 + (uint64_t)number(&c);
        return add(h, ua.data + 1, ua.len - 2) * 31 + (uint64_t)st;
    }
    if (mode == MEDIUM) {
        FIND("person");
        check(jp_object(&c));
        FIND("name");
        check(jp_object(&c));
        FIND("fullName");
        h = text(h, &c);
        check(jp_close(&c));
        FIND("github");
        check(jp_object(&c));
        FIND("followers");
        h = h * 31 + (uint64_t)number(&c);
        check(jp_close(&c));
        /* The checksum puts company before URLs. Verify null below. */
        h = add(h, "null", 4);
        FIND("gravatar");
        check(jp_object(&c));
        FIND("avatars");
        check(jp_array(&c));
        while ((s = jp_next(&c)) == JP_OK) {
            check(jp_object(&c));
            FIND("url");
            h = text(h, &c);
            check(jp_close(&c));
        }
        require(s == JP_DONE, "expected avatars");
        check(jp_close(&c));
        check(jp_close(&c));
        FIND("company");
        jp_value company;
        check(jp_read(&c, &company));
        require(company.kind == JP_NULL, "expected null company");
        return h;
    }
    FIND("users");
    check(jp_array(&c));
    while ((s = jp_next(&c)) == JP_OK) {
        check(jp_object(&c));
        FIND("username");
        h = text(h, &c);
        check(jp_close(&c));
    }
    require(s == JP_DONE, "expected users");
    FIND("topics");
    check(jp_object(&c));
    FIND("topics");
    check(jp_array(&c));
    while ((s = jp_next(&c)) == JP_OK) {
        check(jp_object(&c));
        FIND("id");
        h = h * 31 + (uint64_t)number(&c);
        FIND("slug");
        h = text(h, &c);
        check(jp_close(&c));
    }
    require(s == JP_DONE, "expected topics");
    return h;
}

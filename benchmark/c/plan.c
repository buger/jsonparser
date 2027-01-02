#include "timing.h"
#include "jsonparser.h"

#ifdef C_POOL
#define LAYOUTS 4
#else
#define LAYOUTS 1
#endif

/* The benchmark scenarios request at most 256 fields. */
static jp_slot slots[LAYOUTS][256];
static jp_plan plans[LAYOUTS], *current;
static unsigned char *rules[LAYOUTS];
static size_t next;

static void setup(size_t len) {
    for (size_t i = 0; i < LAYOUTS; ++i) {
        rules[i] = malloc(len * 2);
        require(rules[i], "cannot allocate plan");
    }
}

static void finish(void) {
    for (size_t i = 0; i < LAYOUTS; ++i) {
        free(rules[i]);
    }
}

#define CHECK(call) do { jp_status status = (call); if (status != JP_OK) return status; } while (0)
#define FIND(key) CHECK(jp_find(c, key, sizeof(key) - 1))
#define TAKE(key, kind) do { FIND(key); CHECK(capture(c, p, kind)); } while (0)

static jp_status capture(jp_cursor *c, jp_plan *p, jp_kind kind) {
    CHECK(jp_capture(c, p));
    jp_value v;
    CHECK(jp_result(p, p->count - 1, &v));
    return v.kind == kind ? JP_OK : JP_TYPE;
}

static jp_status small(jp_cursor *c, jp_plan *p) {
    CHECK(jp_object(c));
    TAKE("st", JP_NUMBER);
    TAKE("uuid", JP_STRING);
    TAKE("ua", JP_STRING);
    TAKE("tz", JP_NUMBER);
    return JP_OK;
}

static jp_status medium(jp_cursor *c, jp_plan *p) {
    CHECK(jp_object(c));
    FIND("person");
    CHECK(jp_object(c));
    FIND("name");
    CHECK(jp_object(c));
    TAKE("fullName", JP_STRING);
    CHECK(jp_close(c));
    FIND("github");
    CHECK(jp_object(c));
    TAKE("followers", JP_NUMBER);
    CHECK(jp_close(c));
    FIND("gravatar");
    CHECK(jp_object(c));
    FIND("avatars");
    CHECK(jp_array(c));
    jp_status s;
    while ((s = jp_next(c)) == JP_OK) {
        CHECK(jp_object(c));
        TAKE("url", JP_STRING);
        CHECK(jp_close(c));
    }
    if (s != JP_DONE) return s;
    CHECK(jp_close(c));
    CHECK(jp_close(c));
    TAKE("company", JP_NULL);
    return JP_OK;
}

static jp_status large(jp_cursor *c, jp_plan *p) {
    CHECK(jp_object(c));
    FIND("users");
    CHECK(jp_array(c));
    jp_status s;
    while ((s = jp_next(c)) == JP_OK) {
        CHECK(jp_object(c));
        TAKE("username", JP_STRING);
        CHECK(jp_close(c));
    }
    if (s != JP_DONE) return s;
    FIND("topics");
    CHECK(jp_object(c));
    FIND("topics");
    CHECK(jp_array(c));
    while ((s = jp_next(c)) == JP_OK) {
        CHECK(jp_object(c));
        TAKE("id", JP_NUMBER);
        TAKE("slug", JP_STRING);
        CHECK(jp_close(c));
    }
    return s == JP_DONE ? JP_OK : s;
}

static jp_value get(size_t index) {
    jp_value v;
    require(jp_result(current, index, &v) == JP_OK, "missing result");
    return v;
}

/* Like query.c, consume each returned span and convert integers on every
 * call. Selected strings have no escapes in any of the benchmark inputs. */
static uint64_t text(uint64_t h, jp_value v) {
    return add(h, v.data + 1, v.len - 2);
}

static uint64_t number(jp_value v) {
    int64_t i;
    jp_cursor c;
    jp_init(&c, v.data, v.len);
    require(jp_i64(&c, &i) == JP_OK, "expected integer");
    return (uint64_t)i;
}

/* A bounded FIFO of caller-owned plans. Every probe checks the actual
 * bytes. An input address or checksum never identifies a layout. */
static jp_plan *apply(char *data, size_t len, enum mode mode) {
#ifndef C_COLD
    for (size_t i = 0; i < LAYOUTS; ++i) {
        if (jp_try_apply(&plans[i], data, len)) return &plans[i];
    }
#endif
    jp_selector select = mode == SMALL ? small : mode == MEDIUM ? medium : large;
    size_t i = next;
    next = (next + 1) % LAYOUTS;
    jp_plan_init(&plans[i], select, rules[i], len * 2, slots[i], sizeof(slots[i]) / sizeof(jp_slot));
    require(jp_apply(&plans[i], data, len) == JP_OK, "plan failed");
    return &plans[i];
}

static uint64_t once(char *data, size_t len, enum mode mode) {
    current = apply(data, len, mode);
    if (mode == SMALL) {
        uint64_t h = text(0, get(1)) * 31 + number(get(3));
        return text(h, get(2)) * 31 + number(get(0));
    }
    if (mode == MEDIUM) {
        uint64_t h = text(0, get(0)) * 31 + number(get(1));
        jp_value company = get(current->count - 1);
        h = add(h, company.data, company.len);
        for (size_t i = 2; i + 1 < current->count; ++i) h = text(h, get(i));
        return h;
    }
    uint64_t h = 0;
    for (size_t i = 0; i < current->count; ++i) {
        jp_value v = get(i);
        h = v.kind == JP_NUMBER ? h * 31 + number(v) : text(h, v);
    }
    return h;
}

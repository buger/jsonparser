// yyjson 0.13.0 reads a fresh DOM on every call. The reusable allocator
// and the two immutable input copies are prepared outside the timed loop.
#include "timing.h"
#include "yyjson.h"

static yyjson_alc alc;
static void *pool;

static void setup(size_t len) {
    size_t size = yyjson_read_max_memory_usage(len, 0);
    pool = malloc(size);
    require(pool && yyjson_alc_pool_init(&alc, pool, size), "yyjson pool setup failed");
}

static void finish(void) {
    free(pool);
}

static uint64_t number(yyjson_val *v) {
    require(yyjson_is_int(v) && (!yyjson_is_uint(v) || yyjson_get_uint(v) <= INT64_MAX),
            "expected a signed 64-bit integer");
    return (uint64_t)yyjson_get_sint(v);
}

static uint64_t text(uint64_t h, yyjson_val *v) {
    require(yyjson_is_str(v), "expected string");
    return add(h, yyjson_get_str(v), yyjson_get_len(v));
}

static yyjson_val *array(yyjson_val *v) {
    require(yyjson_is_arr(v), "expected array");
    return v;
}

static uint64_t once(char *data, size_t len, enum mode mode) {
    yyjson_doc *doc = yyjson_read_opts(data, len, 0, &alc, NULL);
    if (!doc && mode == VALIDATE) return 0;
    require(doc != NULL, "yyjson parse failed");
    yyjson_val *root = yyjson_doc_get_root(doc), *row;
    uint64_t h = 0;
    size_t i, n;
    if (mode == SMALL) {
        h = text(0, yyjson_obj_get(root, "uuid")) * 31 + number(yyjson_obj_get(root, "tz"));
        h = text(h, yyjson_obj_get(root, "ua")) * 31 + number(yyjson_obj_get(root, "st"));
    } else if (mode == MEDIUM) {
        yyjson_val *p = yyjson_obj_get(root, "person");
        h = text(0, yyjson_obj_get(yyjson_obj_get(p, "name"), "fullName"));
        h = h * 31 + number(yyjson_obj_get(yyjson_obj_get(p, "github"), "followers"));
        require(yyjson_is_null(yyjson_obj_get(root, "company")), "expected null company");
        h = add(h, "null", 4);
        yyjson_val *avatars = array(yyjson_obj_get(yyjson_obj_get(p, "gravatar"), "avatars"));
        yyjson_arr_foreach(avatars, i, n, row) h = text(h, yyjson_obj_get(row, "url"));
    } else if (mode == LARGE) {
        yyjson_val *users = array(yyjson_obj_get(root, "users"));
        yyjson_arr_foreach(users, i, n, row) h = text(h, yyjson_obj_get(row, "username"));
        yyjson_val *topics = array(yyjson_obj_get(yyjson_obj_get(root, "topics"), "topics"));
        yyjson_arr_foreach(topics, i, n, row) {
            h = h * 31 + number(yyjson_obj_get(row, "id"));
            h = text(h, yyjson_obj_get(row, "slug"));
        }
    } else if (mode == ARRAY_INT) {
        array(root);
        yyjson_arr_foreach(root, i, n, row) h += number(row);
    } else {
        h = 1; // VALIDATE still includes the entire DOM parse and disposal.
    }
    yyjson_doc_free(doc);
    return h;
}

#include "jsonparser.h"

#include <limits.h>
#include <string.h>

_Static_assert(CHAR_BIT == 8, "jsonparser requires 8-bit bytes");

#define JP_ONES UINT64_C(0x0101010101010101)
#define JP_HIGH (JP_ONES * 128)

/* Load without alignment requirements, with the earliest byte in the
 * low lane. The byte-order check is a compile-time constant. */
static uint64_t load_word(const char *p) {
    const uint16_t one = 1;
    uint64_t x;
    if (*(const unsigned char *)&one) {
        memcpy(&x, p, sizeof x);
        return x;
    }
    x = 0;
    for (unsigned i = 0; i < 8; ++i) x |= (uint64_t)(unsigned char)p[i] << (8 * i);
    return x;
}

/* Count whole bytes before the lowest set high bit. */
static unsigned first_byte(uint64_t mask) {
#if !defined(JP_PORTABLE) && (defined(__GNUC__) || defined(__clang__))
    return mask ? (unsigned)__builtin_ctzll(mask) / 8 : 8;
#else
    return (unsigned)((((mask - 1) & ~mask & JP_HIGH) >> 7) * JP_ONES >> 56);
#endif
}

static uint32_t jp_hex_quad(const unsigned char *p) {
    uint32_t v = 0;
    for (int i = 0; i < 4; ++i) {
        unsigned c = p[i], lower = c | 0x20u;
        if (c - '0' <= 9) v = v * 16 + (c - '0');
        else if (lower - 'a' <= 5) v = v * 16 + (lower - 'a' + 10);
        else return UINT32_MAX;
    }
    return v;
}

/* p starts just past a backslash. Zero output bytes signals a bad escape. */
static size_t jp_string_escape(const unsigned char **p, const unsigned char *end,
                               unsigned char out[4]) {
    const unsigned char *s = *p;
    if (s == end) return 0;
    unsigned c = *s++;
    if (c != 'u') {
        static const unsigned char simple[256] = {
            ['"'] = '"', ['\\'] = '\\', ['/'] = '/', ['b'] = '\b',
            ['f'] = '\f', ['n'] = '\n', ['r'] = '\r', ['t'] = '\t'
        };
        *p = s;
        out[0] = simple[c];
        return out[0] != 0;
    }

    if (end - s < 4) return 0;
    uint32_t v = jp_hex_quad(s);
    if (v == UINT32_MAX) return 0;
    s += 4;
    if (v >= 0xd800 && v <= 0xdfff) {
        if (v >= 0xdc00 || end - s < 6 || s[0] != '\\' || s[1] != 'u') return 0;
        uint32_t low = jp_hex_quad(s + 2);
        if (low < 0xdc00 || low > 0xdfff) return 0;
        v = 0x10000 + ((v - 0xd800) << 10) + (low - 0xdc00);
        s += 6;
    }
    *p = s;
    size_t n = v < 0x80 ? 1 : v < 0x800 ? 2 : v < 0x10000 ? 3 : 4;
    for (size_t i = n - 1; i > 0; --i) {
        out[i] = (unsigned char)(0x80 | (v & 63));
        v >>= 6;
    }
    static const unsigned char prefix[] = {0, 0, 0xc0, 0xe0, 0xf0};
    out[0] = (unsigned char)(prefix[n] | v);
    return n;
}

/* Validate a non-ASCII scalar, rejecting overlong encodings, surrogate code
 * points and values above U+10FFFF via the second byte's allowed range. */
static size_t jp_utf8_width(const unsigned char *s, const unsigned char *end) {
    unsigned lead = s[0];
    if (lead < 0xc2 || lead > 0xf4) return 0;
    size_t n = lead < 0xe0 ? 2 : lead < 0xf0 ? 3 : 4;
    if ((size_t)(end - s) < n) return 0;
    if ((lead == 0xe0 && s[1] < 0xa0) || (lead == 0xed && s[1] > 0x9f) ||
        (lead == 0xf0 && s[1] < 0x90) || (lead == 0xf4 && s[1] > 0x8f)) return 0;
    for (size_t i = 1; i < n; ++i)
        if ((s[i] & 0xc0) != 0x80) return 0;
    return n;
}

/* With no target the caller only needs validation. Otherwise each decoded
 * span contributes to a count, an in-place copy or a key comparison. */
typedef struct {
    char *dst;
    const char *key;
    size_t len, used;
    int equal;
} jp_string_target;

static const char *jp_scan_quoted(const char *p, const char *end, jp_string_target *target) {
    if (p == end || *p++ != '"') return NULL;
    const unsigned char *s = (const unsigned char *)p;
    const unsigned char *limit = (const unsigned char *)end;
    while (s < limit) {
        const unsigned char *span = s;
        unsigned char decoded[4];
        size_t n;
        if (*s == '"') return (const char *)(s + 1);
        if (*s == '\\') {
            ++s;
            n = jp_string_escape(&s, limit, decoded);
            if (!n) return NULL;
            span = decoded;
        } else {
            /* Skip eight plain ASCII bytes. A high bit, control, quote or
             * backslash sends the candidate word back to the scalar loop. */
            const uint64_t ones = UINT64_C(0x0101010101010101);
            while (limit - s >= 8) {
                uint64_t w;
                memcpy(&w, s, sizeof w);
                uint64_t mask = w | (w - 0x20 * ones) |
                    ((w ^ ('"' * ones)) - ones) | ((w ^ ('\\' * ones)) - ones);
                if (mask & (0x80 * ones)) break;
                s += 8;
            }
            while (s < limit && *s != '"' && *s != '\\') {
                if (*s < 0x20) return NULL;
                if (*s < 0x80) ++s;
                else {
                    size_t width = jp_utf8_width(s, limit);
                    if (!width) return NULL;
                    s += width;
                }
            }
            n = (size_t)(s - span);
        }
        /* Leave room for the closing quote before copying to a buffer
         * sized for the body. A truncated string may fill the input. */
        if (s == limit) return NULL;
        if (target) {
            if (target->dst) memmove(target->dst + target->used, span, n);
            if (target->equal && (n > target->len - target->used ||
                memcmp(target->key + target->used, span, n) != 0)) target->equal = 0;
            target->used += n;
        }
    }
    return NULL;
}

/* Return the end of a plain ASCII string, or leave it to the full
 * decoder for escapes, UTF-8, controls and the last few bytes. */
static const char *plain(const char *q, const char *end) {
    if (q == end || *q++ != '"') return NULL;
    while (end - q >= 8) {
        uint64_t w = load_word(q);
        uint64_t stop = (w | (w - 32 * JP_ONES) |
            ((w ^ ('"' * JP_ONES)) - JP_ONES) |
            ((w ^ ('\\' * JP_ONES)) - JP_ONES)) & JP_HIGH;
        if (stop) {
            q += first_byte(stop);
            return *q == '"' ? q + 1 : NULL;
        }
        q += 8;
    }
    return NULL;
}

static jp_status jp_check_string(const char **p, const char *end) {
    const char *next = plain(*p, end);
    if (!next) next = jp_scan_quoted(*p, end, NULL);
    if (!next) return JP_INVALID;
    *p = next;
    return JP_OK;
}

static jp_status jp_decode_quoted(jp_value v, jp_string_target *target) {
    if (v.kind != JP_STRING) return JP_TYPE;
    if (!v.data || v.len < 2 || v.len > PTRDIFF_MAX) return JP_INVALID;
    const char *end = v.data + v.len;
    return jp_scan_quoted(v.data, end, target) == end ? JP_OK : JP_INVALID;
}

static jp_status jp_equal_key(jp_value quoted, const char *key, size_t len, int *equal) {
    if (!equal || (!key && len)) return JP_INVALID;
    jp_string_target target = {.key = key, .len = len, .equal = 1};
    jp_status status = jp_decode_quoted(quoted, &target);
    *equal = status == JP_OK && target.equal && target.used == len;
    return status;
}

jp_status jp_unescape(jp_value value, char *dst, size_t capacity, size_t *written) {
    if (!written) return JP_INVALID;
    *written = 0;
    /* Decoding never expands the body. Only tight buffers need a sizing pass
     * before writing, so a JP_SPACE result also permits an in-place retry. */
    jp_string_target target = {0};
    if (dst && value.len >= 2 && capacity < value.len - 2) {
        jp_status status = jp_decode_quoted(value, &target);
        if (status != JP_OK) return status;
        if (target.used > capacity) {
            *written = target.used;
            return JP_SPACE;
        }
        target.used = 0;
    }
    target.dst = dst;
    jp_status status = jp_decode_quoted(value, &target);
    if (status == JP_OK) *written = target.used;
    return status;
}

static int space(unsigned char b) {
    return b == ' ' || b == '\n' || b == '\t' || b == '\r';
}

static const char *ws(const char *p, const char *end) {
    if (p < end && (unsigned char)*p <= ' ') {
        while (p < end && space((unsigned char)*p)) ++p;
    }
    return p;
}

static int digit(char ch) {
    return (unsigned)(ch - '0') < 10;
}

static int boundary(const char *p, const char *end) {
    return p == end || *p == ',' || *p == '}' || *p == ']' || space((unsigned char)*p);
}

/* Validate the spelling of a JSON number without converting its magnitude. */
static jp_status number(const char **pos, const char *end) {
    const char *p = *pos;
    if (*p == '-') ++p;
    if (p == end || !digit(*p)) return JP_INVALID;
    if (*p == '0') ++p;
    else do { ++p; } while (p < end && digit(*p));
    if (p < end && *p == '.') {
        ++p;
        if (p == end || !digit(*p)) return JP_INVALID;
        do { ++p; } while (p < end && digit(*p));
    }
    if (p < end && (*p == 'e' || *p == 'E')) {
        ++p;
        if (p < end && (*p == '-' || *p == '+')) ++p;
        if (p == end || !digit(*p)) return JP_INVALID;
        do { ++p; } while (p < end && digit(*p));
    }
    *pos = p;
    return JP_OK;
}

/* p points to a non-container token. */
static jp_status scalar(const char **pos, const char *end, jp_kind *kind) {
    const char *p = *pos;
    switch (*p) {
    case '"':
        *kind = JP_STRING;
        return jp_check_string(pos, end);
    case 't':
        if (end - p < 4 || memcmp(p, "true", 4)) return JP_INVALID;
        *kind = JP_BOOL;
        *pos = p + 4;
        return JP_OK;
    case 'f':
        if (end - p < 5 || memcmp(p, "false", 5)) return JP_INVALID;
        *kind = JP_BOOL;
        *pos = p + 5;
        return JP_OK;
    case 'n':
        if (end - p < 4 || memcmp(p, "null", 4)) return JP_INVALID;
        *kind = JP_NULL;
        *pos = p + 4;
        return JP_OK;
    default:
        *kind = JP_NUMBER;
        return number(pos, end);
    }
}

/* Eight validated digit bytes, least significant lane first. Combine
 * adjacent lanes by 10, then 100 and 10000. The three multipliers are
 * 1 + (10 << 8), 1 + (100 << 16) and 1 + (10000 << 32), respectively. */
static unsigned digits8(uint64_t x) {
    x = ((x * 2561) >> 8) & UINT64_C(0x00ff00ff00ff00ff);
    x = ((x * 6553601) >> 16) & UINT64_C(0x0000ffff0000ffff);
    return (unsigned)((x * UINT64_C(42949672960001)) >> 32);
}

/* After XOR with ASCII zero, the first lane outside 0..9 either has
 * its high bit set already or sets it when we add 118. */
static unsigned prefix8(uint64_t x) {
    return first_byte((x | (x + JP_ONES * 118)) & JP_HIGH);
}

/* Consume complete compact integer/comma pairs. Validation only needs
 * their boundaries. A full output batch leaves the comma for jp_next.
 * Otherwise the caller must parse the following element, even at EOF. */
static inline const char *integer_run(const char *p, const char *end, int64_t *dst,
                                      size_t capacity, size_t *count) {
    size_t n = 0;
    unsigned previous = 0;
    /* Skip the first byte for the two word loads so a sign doesn't delay
     * finding the comma. Check that first byte and leading zeros separately.
     * Up to 16 digits always fit. Longer values use checked conversion. */
    while (n < capacity && end - p >= 18) {
        unsigned negative = *p == '-';
        uint64_t lo = load_word(p + 1) ^ (JP_ONES * '0');
        uint64_t hi = load_word(p + 9) ^ (JP_ONES * '0');
        unsigned a = prefix8(lo);
        unsigned nbytes = a == 8 ? 9 + prefix8(hi) : 1 + a;
        unsigned width = nbytes - negative;
        if (p[nbytes] != ',' || !width || width > 16 ||
            (!negative && !digit(*p)) || (p[negative] == '0' && width > 1)) break;
        if (dst) {
            const char *d = p + negative;
            lo = load_word(d) ^ (JP_ONES * '0');
            hi = load_word(d + 8) ^ (JP_ONES * '0');
            unsigned first = width > 8 ? 8 : width;
            unsigned extra = width - first;
            static const unsigned scale[] = {
                1, 10, 100, 1000, 10000, 100000, 1000000, 10000000, 100000000
            };
            uint64_t v = digits8(lo << ((8 - first) * 8));
            /* Mask the count to avoid shifting by 64 when extra is zero. */
            unsigned second = digits8(hi << ((64 - extra * 8) & 63));
            v = v * scale[extra] + (extra ? second : 0);
            dst[n] = negative ? -(int64_t)v : (int64_t)v;
        }
        ++n;
        p += nbytes;
        /* Repeated widths let us look directly at the next delimiter.
         * Verify every digit before committing a value to the output. */
        if (width == previous && width <= 8) {
            while (n < capacity && end - p >= 10 && p[width + 1] == ',') {
                if (width != 1 && p[1] == '0') break;
                uint64_t x = (load_word(p + 1) ^ (JP_ONES * '0')) << (64 - 8 * width);
                if ((x | (x + JP_ONES * 118)) & JP_HIGH) break;
                if (dst) dst[n] = digits8(x);
                ++n;
                p += width + 1;
            }
        }
        previous = width;
        if (n == capacity) break;
        ++p;
    }
    *count = n;
    return p;
}

/* Once a value ends, every parent accepts only a comma or its own closer.
 * Keep those closers on a bounded stack instead of recursing in C. */
jp_status jp_validate(const char *data, size_t len) {
    if (!data || !len || len > PTRDIFF_MAX) return JP_INVALID;
    const char *end = data + len, *p = ws(data, end);
    char stack[JP_MAX_DEPTH];
    unsigned depth = 0;
    jp_kind kind;
    for (;;) {
        if (p == end) return JP_INVALID;
        if (*p == '[' || *p == '{') {
            if (depth == JP_MAX_DEPTH) return JP_DEPTH;
            stack[depth++] = *p == '[' ? ']' : '}';
            p = ws(p + 1, end);
            if (p == end) return JP_INVALID;
            if (*p != stack[depth - 1]) goto member;
            ++p;
            --depth;
        } else if (*p == '"') {
            if (jp_check_string(&p, end) != JP_OK) return JP_INVALID;
        } else if (scalar(&p, end, &kind) != JP_OK) {
            return JP_INVALID;
        }
        for (;;) {
            p = ws(p, end);
            if (!depth) return p == end ? JP_OK : JP_INVALID;
            if (p == end) return JP_INVALID;
            if (*p != stack[depth - 1]) break;
            ++p;
            --depth;
        }
        if (*p != ',') return JP_INVALID;
        p = ws(p + 1, end);
    member:
        if (stack[depth - 1] == '}') {
            if (p == end || *p != '"' || jp_check_string(&p, end) != JP_OK)
                return JP_INVALID;
            p = ws(p, end);
            if (p == end || *p != ':') return JP_INVALID;
            p = ws(p + 1, end);
        } else if (end - p >= 18 && (digit(*p) || *p == '-')) {
            size_t ignored;
            p = ws(integer_run(p, end, NULL, SIZE_MAX, &ignored), end);
        }
    }
}

/* Each input lane holds zero or a distinct power of two within its group
 * of eight. Multiplication sums those bytes into the top byte. The sum
 * never carries and is independent of the host's byte order. */
static uint64_t pack(const unsigned char bytes[64]) {
    uint64_t result = 0;
    for (unsigned group = 0; group < 8; ++group) {
        uint64_t word;
        memcpy(&word, bytes + 8 * group, 8);
        result |= ((word * JP_ONES) >> 56) << (group * 8);
    }
    return result;
}

static unsigned bit_index(uint64_t x) {
#if !defined(JP_PORTABLE) && (defined(__GNUC__) || defined(__clang__))
    return (unsigned)__builtin_ctzll(x);
#else
    unsigned bit = 0;
    while (!(x & 1)) { ++bit; x >>= 1; }
    return bit;
#endif
}

static unsigned odd(uint64_t x) {
#if !defined(JP_PORTABLE) && (defined(__GNUC__) || defined(__clang__))
    return (unsigned)__builtin_parityll(x);
#else
    x ^= x >> 32;
    x ^= x >> 16;
    x ^= x >> 8;
    x ^= x >> 4;
    return (0x6996u >> (x & 15)) & 1;
#endif
}

/* Skip from outside a string to the matching closer. This checks balance,
 * quote state and nesting limits, without decoding unused members. */
static jp_status tail(jp_cursor *c, const char *p, char closer) {
    const char *end = c->end;
    unsigned depth = c->depth;
    if (depth == JP_MAX_DEPTH) return JP_DEPTH;
    c->stack[depth++] = closer;
    unsigned inside = 0;
    while (end - p >= 64) {
        /* An independent test per byte lets compilers use SIMD. Folding
         * bit 5 maps both bracket pairs and backslash into '{' through '}'.
         * This also selects '|', which the event loop ignores. */
        unsigned char q[64], e[64];
        for (unsigned i = 0; i < 64; ++i) {
            unsigned char b = (unsigned char)p[i];
            unsigned flag = 1u << (i % 8);
            q[i] = b == '"' ? flag : 0;
            e[i] = (unsigned char)((b | 32) - '{') < 3 ? flag : 0;
        }
        uint64_t quotes = pack(q), events = pack(e);
        /* Count only quotes before the current event. An escape removes
         * the following byte from both masks, even across a block edge. */
        while (events) {
            unsigned i = bit_index(events);
            unsigned quoted = inside ^ odd(quotes & ((UINT64_C(1) << i) - 1));
            events &= events - 1;
            char ch = p[i];
            if (quoted && ch == '\\') {
                if (i == 63) {
                    if (end - p == 64) return JP_INVALID;
                    ++p;
                    break;
                }
                quotes &= ~(UINT64_C(2) << i);
                events &= ~(UINT64_C(2) << i);
            } else if (!quoted && (ch == '[' || ch == '{')) {
                if (depth == JP_MAX_DEPTH) return JP_DEPTH;
                c->stack[depth++] = ch == '{' ? '}' : ']';
            } else if (!quoted && (ch == ']' || ch == '}')) {
                if (c->stack[--depth] != ch) return JP_INVALID;
                if (depth == c->depth) {
                    c->p = p + i + 1;
                    return JP_OK;
                }
            }
        }
        inside ^= odd(quotes);
        p += 64;
    }
    while (p < end) {
        char ch = *p++;
        if (ch == '"') inside ^= 1;
        else if (inside) {
            if (ch == '\\') {
                if (p == end) return JP_INVALID;
                ++p;
            }
        } else if (ch == '{' || ch == '[') {
            if (depth == JP_MAX_DEPTH) return JP_DEPTH;
            c->stack[depth++] = ch == '{' ? '}' : ']';
        } else if (ch == '}' || ch == ']') {
            if (c->stack[--depth] != ch) return JP_INVALID;
            if (depth == c->depth) {
                c->p = p;
                return JP_OK;
            }
        }
    }
    return JP_INVALID;
}

void jp_init(jp_cursor *c, const char *data, size_t len) {
    if (!data || len > PTRDIFF_MAX) {
        data = "";
        len = 0;
    }
    c->p = data;
    c->end = data + len;
    c->depth = 0;
}

static jp_status enter(jp_cursor *c, char open) {
    const char *p = ws(c->p, c->end);
    if (p == c->end) return JP_INVALID;
    if (*p != open) return JP_TYPE;
    if (c->depth == JP_MAX_DEPTH) return JP_DEPTH;
    c->stack[c->depth++] = open;
    c->p = p + 1;
    return JP_OK;
}

jp_status jp_object(jp_cursor *c) { return enter(c, '{'); }
jp_status jp_array(jp_cursor *c) { return enter(c, '['); }

/* The opener means an empty container is still possible. Once we have
 * seen an item the stack holds the closer and the next item needs a comma. */
static jp_status advance(jp_cursor *c, char open, char close) {
    if (!c->depth) return JP_TYPE;
    char *frame = &c->stack[c->depth - 1];
    if (*frame != open && *frame != close) return JP_TYPE;
    const char *p = ws(c->p, c->end);
    if (p == c->end) return JP_INVALID;
    if (*p == close) {
        --c->depth;
        c->p = p + 1;
        return JP_DONE;
    }
    if (*frame == close) {
        if (*p != ',') return JP_INVALID;
        p = ws(p + 1, c->end);
        if (p == c->end || *p == close) return JP_INVALID;
    }
    *frame = close;
    c->p = p;
    return JP_OK;
}

jp_status jp_next(jp_cursor *c) { return advance(c, '[', ']'); }

jp_status jp_key(jp_cursor *c, jp_value *key) {
    jp_status s = advance(c, '{', '}');
    if (s != JP_OK) return s;
    const char *start = c->p, *p = start;
    if (*p != '"' || jp_check_string(&p, c->end) != JP_OK) return JP_INVALID;
    *key = (jp_value){start, (size_t)(p - start), JP_STRING};
    p = ws(p, c->end);
    if (p == c->end || *p != ':') return JP_INVALID;
    p = ws(p + 1, c->end);
    if (p == c->end) return JP_INVALID;
    c->p = p;
    return JP_OK;
}

jp_status jp_read(jp_cursor *c, jp_value *out) {
    const char *start = ws(c->p, c->end);
    if (start == c->end) return JP_INVALID;
    jp_kind kind;
    jp_status s;
    if (*start == '{' || *start == '[') {
        kind = *start == '{' ? JP_OBJECT : JP_ARRAY;
        s = tail(c, start + 1, *start == '{' ? '}' : ']');
    } else {
        c->p = start;
        s = scalar(&c->p, c->end, &kind);
    }
    if (s != JP_OK) return s;
    if (!boundary(c->p, c->end)) return JP_INVALID;
    *out = (jp_value){start, (size_t)(c->p - start), kind};
    return JP_OK;
}

jp_status jp_close(jp_cursor *c) {
    if (!c->depth) return JP_TYPE;
    char top = c->stack[--c->depth];
    char close = top == '{' || top == '}' ? '}' : ']';
    const char *p = ws(c->p, c->end);
    if (p == c->end) return JP_INVALID;
    if (*p == close) {
        c->p = p + 1;
        return JP_OK;
    }
    if (top == close && *p != ',') return JP_INVALID;
    return tail(c, p, close);
}

jp_status jp_find(jp_cursor *c, const char *key, size_t len) {
    if (!key && len) return JP_INVALID;
    const char *end = c->end;
    jp_status s = advance(c, '{', '}');
    if (s != JP_OK) return s == JP_DONE ? JP_MISSING : s;
    const char *p = c->p;
    for (;;) {
        const char *start = p;
        int hit;
        p = plain(start, end);
        if (p) {
            hit = (size_t)(p - start - 2) == len && (!len || !memcmp(start + 1, key, len));
        } else {
            p = jp_scan_quoted(start, end, NULL);
            if (!p) return JP_INVALID;
            jp_value k = {start, (size_t)(p - start), JP_STRING};
            if (jp_equal_key(k, key, len, &hit) != JP_OK) return JP_INVALID;
        }
        p = ws(p, end);
        if (p == end || *p != ':') return JP_INVALID;
        p = ws(p + 1, end);
        if (p == end) return JP_INVALID;
        if (hit) {
            c->p = p;
            return JP_OK;
        }
        if (*p == '"') {
            if (jp_check_string(&p, end) != JP_OK) return JP_INVALID;
        } else if (*p == '{' || *p == '[') {
            s = tail(c, p + 1, *p == '{' ? '}' : ']');
            if (s != JP_OK) return s;
            p = c->p;
        } else {
            jp_kind kind;
            if (scalar(&p, end, &kind) != JP_OK) return JP_INVALID;
        }
        p = ws(p, end);
        if (p == end) return JP_INVALID;
        if (*p == '}') {
            c->p = p + 1;
            --c->depth;
            return JP_MISSING;
        }
        if (*p != ',') return JP_INVALID;
        p = ws(p + 1, end);
    }
}

static jp_status index_key(const char *k, size_t *index) {
    if (*k++ != '[' || !digit(*k)) return JP_TYPE;
    size_t n = 0;
    do {
        unsigned d = (unsigned)(*k++ - '0');
        if (n > (SIZE_MAX - d) / 10) return JP_RANGE;
        n = n * 10 + d;
    } while (digit(*k));
    if (*k != ']' || k[1]) return JP_TYPE;
    *index = n;
    return JP_OK;
}

jp_status jp_get(const char *data, size_t len, const char *const *path,
                 size_t count, jp_value *out) {
    jp_cursor c;
    jp_init(&c, data, len);
    if ((!path && count) || !out) return JP_INVALID;
    for (size_t i = 0; i < count; ++i) {
        if (!path[i]) return JP_INVALID;
        c.p = ws(c.p, c.end);
        if (c.p == c.end) return JP_INVALID;
        if (*c.p == '[') {
            size_t index;
            jp_status s = index_key(path[i], &index);
            if (s != JP_OK) return s;
            s = jp_array(&c);
            if (s != JP_OK) return s;
            for (;;) {
                s = jp_next(&c);
                if (s == JP_DONE) return JP_MISSING;
                if (s != JP_OK) return s;
                if (!index) break;
                --index;
                jp_value unused;
                s = jp_read(&c, &unused);
                if (s != JP_OK) return s;
            }
        } else {
            jp_status s = jp_object(&c);
            if (s != JP_OK) return s;
            s = jp_find(&c, path[i], strlen(path[i]));
            if (s != JP_OK) return s;
        }
    }
    return jp_read(&c, out);
}

static jp_status integer(const char **pos, const char *end, int64_t *out) {
    const char *p = *pos;
    if (p == end) return JP_INVALID;
    int negative = *p == '-';
    p += negative;
    if (p == end) return JP_INVALID;
    if (!digit(*p)) return negative ? JP_INVALID : JP_TYPE;
    if (*p == '0' && end - p > 1 && digit(p[1])) return JP_INVALID;
    uint64_t value = 0;
    do {
        unsigned d = (unsigned)(*p++ - '0');
        if (value >= UINT64_C(922337203685477580) &&
            (value > UINT64_C(922337203685477580) || d > 7u + (unsigned)negative))
            return JP_RANGE;
        value = value * 10 + d;
    } while (p < end && digit(*p));
    if (!boundary(p, end)) return *p == '.' || *p == 'e' || *p == 'E' ? JP_TYPE : JP_INVALID;
    *out = value > INT64_MAX ? INT64_MIN : negative ? -(int64_t)value : (int64_t)value;
    *pos = p;
    return JP_OK;
}

jp_status jp_i64(jp_cursor *c, int64_t *out) {
    c->p = ws(c->p, c->end);
    return integer(&c->p, c->end, out);
}

jp_status jp_ints(jp_cursor *c, int64_t *dst, size_t capacity, size_t *count) {
    if (!capacity || !dst || !count) return JP_INVALID;
    *count = 0;
    jp_status s = jp_next(c);
    if (s != JP_OK) return s;
    const char *p = c->p, *end = c->end;
    size_t n;
    p = integer_run(p, end, dst, capacity, &n);
    /* Handle whitespace, long integers and the end of the array. */
    while (n < capacity) {
        p = ws(p, end);
        s = integer(&p, end, dst + n);
        if (s != JP_OK) return s;
        ++n;
        p = ws(p, end);
        if (p == end || (*p != ']' && *p != ',')) return JP_INVALID;
        if (n == capacity || *p == ']') break;
        ++p;
    }
    c->p = p;
    *count = n;
    return JP_OK;
}

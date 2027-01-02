// Shared benchmark entry point. Include first for clock_gettime.
#ifdef __APPLE__
#define _DARWIN_C_SOURCE
#else
#define _POSIX_C_SOURCE 200809L
#endif
#include <inttypes.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

enum mode { SMALL, MEDIUM, LARGE, ARRAY_INT, VALIDATE };
static void setup(size_t len);
static uint64_t once(char *data, size_t len, enum mode mode);
static void finish(void);

static void require(bool ok, const char *message) {
    if (!ok) {
        fprintf(stderr, "%s\n", message);
        exit(2);
    }
}

// Same wrapping polynomial as benchmark/history/main.go.in.
static uint64_t add(uint64_t h, const void *bytes, size_t len) {
    const unsigned char *p = bytes;
    for (size_t i = 0; i < len; i++) h = h * 31 + p[i];
    return h * 31 + 256;
}

static uint64_t nanos(void) {
    struct timespec ts;
    // Darwin's CLOCK_MONOTONIC can round to microseconds.
#ifdef CLOCK_MONOTONIC_RAW
    const clockid_t clock = CLOCK_MONOTONIC_RAW;
#else
    const clockid_t clock = CLOCK_MONOTONIC;
#endif
    require(clock_gettime(clock, &ts) == 0, "clock_gettime failed");
    return (uint64_t)ts.tv_sec * 1000000000 + ts.tv_nsec;
}

int main(int argc, char **argv) {
    require(argc == 4 || argc == 5, "usage: runner file mode iterations [alternate]");
    const char *names[] = {"small", "medium", "large", "array-int", "validate"};
    int m = 0;
    while (m <= VALIDATE && strcmp(argv[2], names[m]) != 0) m++;
    require(m <= VALIDATE, "unknown mode");
    char *end;
    long n = strtol(argv[3], &end, 10);
    require(n > 0 && n <= INT32_MAX && *end == '\0', "bad iteration count");

    FILE *file = fopen(argv[1], "rb");
    require(file && fseek(file, 0, SEEK_END) == 0, "cannot open input");
    long size = ftell(file);
    require(size > 0 && (uintmax_t)size <= SIZE_MAX / 2, "bad input size");
    size_t len = (size_t)size;
    rewind(file);
    char *data = malloc(len * 2);
    require(data && fread(data, 1, len, file) == len, "cannot read input");
    fclose(file);
    if (argc == 5) {
        file = fopen(argv[4], "rb");
        require(file && fread(data + len, 1, len, file) == len && fgetc(file) == EOF &&
                !ferror(file), "expected equal-length alternate input");
        fclose(file);
    } else {
        memcpy(data + len, data, len);
    }

    setup(len);
    uint64_t first = once(data, len, (enum mode)m), sum = 0;
    uint64_t start = nanos();
    for (long i = 0; i < n; i++)
        sum += once(data + (i & 1) * len, len, (enum mode)m);
    uint64_t elapsed = nanos() - start;
    finish();
    free(data);
    printf("%" PRIu64 " %" PRId64 " %" PRId64 "\n", elapsed, (int64_t)first, (int64_t)sum);
    return 0;
}

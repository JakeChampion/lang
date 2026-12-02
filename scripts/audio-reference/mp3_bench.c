#define MINIMP3_IMPLEMENTATION
#define MINIMP3_FLOAT_OUTPUT
#define MINIMP3_ONLY_MP3
#ifndef FERN_MP3_BENCH_SIMD
#define MINIMP3_NO_SIMD
#endif
#include "minimp3_ex.h"
#include <stdio.h>
#include <inttypes.h>
#include <string.h>
#include <time.h>

static int64_t now_ns(void) {
    struct timespec t;
    if (clock_gettime(CLOCK_MONOTONIC, &t)) exit(1);
    return (int64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

int main(int argc, char **argv) {
    if (argc != 2 && argc != 3) return 1;
    int timed = argc == 3 && !strcmp(argv[1], "--time-decode");
    FILE *file = fopen(argv[timed ? 2 : 1], "rb");
    if (!file || fseek(file, 0, SEEK_END)) return 1;
    long size = ftell(file);
    if (size < 4 || size > 16777216 || fseek(file, 0, SEEK_SET)) return 1;
    unsigned char *input = malloc(size);
    if (!input || fread(input, 1, size, file) != (size_t)size) return 1;
    fclose(file);
    uint64_t samples = 0;
    uint32_t checksum = 0;
    int64_t start = timed ? now_ns() : 0;
    for (int i = 0; i < 100; i++) {
        mp3dec_t state;
        mp3dec_init(&state);
        mp3dec_file_info_t info = {0};
        if (mp3dec_load_buf(&state, input, size, &info, NULL, NULL) || !info.samples) return 2;
        if (argc == 3 && !timed) {
            FILE *out = fopen(argv[2], "wb");
            if (!out || fwrite(info.buffer, sizeof(float), info.samples, out) != info.samples || fclose(out)) return 3;
            free(info.buffer);
            free(input);
            return 0;
        }
        samples += info.samples;
        size_t positions[3] = {0, info.samples / 2, info.samples - 1};
        for (int j = 0; j < 3; j++) checksum += (uint32_t)(int32_t)(info.buffer[positions[j]] * 1024.0f);
        free(info.buffer);
    }
    int64_t elapsed = timed ? now_ns() - start : 0;
    printf("%" PRIu64 " %u", samples, checksum);
    if (timed) printf(" %" PRId64, elapsed);
    putchar('\n');
    free(input);
    return 0;
}

/* Decodes an ADTS file with the libavcodec AAC decoder. Usage: aac_bench FILE ROUNDS [PCM]. */
#include <libavcodec/avcodec.h>
#include <libavutil/channel_layout.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

static uint64_t now_ns(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (uint64_t)t.tv_sec * 1000000000u + (uint64_t)t.tv_nsec;
}

/* Linux keeps ru_maxrss across execve, so read the high-water mark of this image. */
static long peak_rss_kb(void) {
    FILE *status = fopen("/proc/self/status", "r");
    char line[256];
    long value = 0;
    while (status && fgets(line, sizeof(line), status)) {
        if (sscanf(line, "VmHWM: %ld", &value) == 1) break;
    }
    if (status) fclose(status);
    return value;
}

/* Returns the byte length of the ADTS frame at at, or 0 when no frame starts there. */
static unsigned int adts_length(const unsigned char *input, long size, long at) {
    if (size - at < 7 || input[at] != 0xff || (input[at + 1] & 0xf0) != 0xf0) return 0;
    unsigned int length = ((input[at + 3] & 3u) << 11) | ((unsigned)input[at + 4] << 3) | (input[at + 5] >> 5);
    return length >= 7 && length <= size - at ? length : 0;
}

struct state {
    AVCodecContext *context;
    AVPacket *packet;
    AVFrame *frame;
    long long frames;
    long packets;
    int observed;
    FILE *dump;
};

/* Write planar PCM in sample order, including the last partial block. */
static int dump_pcm(FILE *output, const AVFrame *frame) {
    float block[1024];
    size_t used = 0;
    for (int i = 0; i < frame->nb_samples; i++) {
        for (int c = 0; c < frame->ch_layout.nb_channels; c++) {
            block[used++] = ((const float *)frame->extended_data[c])[i];
            if (used == sizeof(block) / sizeof(block[0])) {
                if (fwrite(block, sizeof(block[0]), used, output) != used) return -1;
                used = 0;
            }
        }
    }
    if (used && fwrite(block, sizeof(block[0]), used, output) != used) return -1;
    return 0;
}

/* Sends one packet and receives every frame it produces. Returns -1 on a decoder error. */
static int decode(struct state *s, const unsigned char *data, unsigned int length) {
    s->packet->data = (uint8_t *)data;
    s->packet->size = (int)length;
    if (avcodec_send_packet(s->context, s->packet) < 0) return -1;
    for (;;) {
        int status = avcodec_receive_frame(s->context, s->frame);
        if (status == AVERROR(EAGAIN)) return 0;
        if (status < 0) return -1;
        if (s->frame->format != AV_SAMPLE_FMT_FLTP) return -1;
        s->frames += s->frame->nb_samples;
        s->observed ^= *(const int32_t *)s->frame->extended_data[0];
        if (s->dump && dump_pcm(s->dump, s->frame)) return -1;
    }
}

/* Decodes every frame of the file. With times, it records the time of each packet decode. */
static int pass(struct state *s, const unsigned char *input, long size, uint64_t *times, long count) {
    long at = 0;
    while (at < size) {
        uint64_t started = times ? now_ns() : 0;
        unsigned int length = adts_length(input, size, at);
        if (!length) return -1;
        if (decode(s, input + at, length)) return -1;
        if (times && s->packets < count) times[s->packets] = now_ns() - started;
        s->packets++;
        at += length;
    }
    return 0;
}

static int compare(const void *a, const void *b) {
    uint64_t x = *(const uint64_t *)a, y = *(const uint64_t *)b;
    return (x > y) - (x < y);
}

/* Returns the nearest-rank value at per_mille thousandths of the sorted times. */
static uint64_t rank(const uint64_t *sorted, long count, long per_mille) {
    long at = (count * per_mille + 999) / 1000 - 1;
    return sorted[at < 0 ? 0 : at];
}

int main(int argc, char **argv) {
    if (argc != 3 && argc != 4) return 1;
    int rounds = atoi(argv[2]);
    if (rounds < 1 || rounds > 100000) return 1;
    FILE *file = fopen(argv[1], "rb");
    if (!file || fseek(file, 0, SEEK_END)) return 2;
    long size = ftell(file);
    if (size < 7 || size > 268435456 || fseek(file, 0, SEEK_SET)) return 2;
    unsigned char *input = malloc(size);
    if (!input || fread(input, 1, size, file) != (size_t)size) return 2;
    fclose(file);
    const AVCodec *codec = avcodec_find_decoder_by_name("aac");
    struct state s = {0};
    if (!codec || !(s.context = avcodec_alloc_context3(codec)) || avcodec_open2(s.context, codec, NULL) < 0) return 3;
    s.packet = av_packet_alloc();
    s.frame = av_frame_alloc();
    if (!s.packet || !s.frame) return 3;
    if (argc == 4) {
        s.dump = fopen(argv[3], "wb");
        if (!s.dump || pass(&s, input, size, NULL, 0) || fclose(s.dump)) return 6;
        return 0;
    }
    for (int i = 0; i < 4; i++) {
        if (pass(&s, input, size, NULL, 0)) return 4;
    }
    long long expected = s.frames / 4;
    long packets = s.packets / 4;
    s.frames = 0;
    s.packets = 0;
    uint64_t started = now_ns();
    for (int i = 0; i < rounds; i++) {
        if (pass(&s, input, size, NULL, 0)) return 4;
    }
    uint64_t elapsed = now_ns() - started;
    if (s.frames != expected * rounds || s.packets != packets * rounds) return 5;
    long long samples = s.frames * s.context->ch_layout.nb_channels;
    long count = packets * rounds;
    long decode_peak = peak_rss_kb();
    uint64_t *times = malloc(sizeof(uint64_t) * count);
    if (!times) return 4;
    s.packets = 0;
    for (int i = 0; i < rounds; i++) {
        if (pass(&s, input, size, times, count)) return 4;
    }
    if (s.packets != count) return 4;
    qsort(times, count, sizeof(uint64_t), compare);
    printf("samples=%lld\n", samples);
    printf("frames=%lld\n", expected);
    printf("packets=%ld\n", packets);
    printf("wall_ns=%llu\n", (unsigned long long)elapsed);
    printf("frame_p50_ns=%llu\n", (unsigned long long)rank(times, count, 500));
    printf("frame_p90_ns=%llu\n", (unsigned long long)rank(times, count, 900));
    printf("frame_p99_ns=%llu\n", (unsigned long long)rank(times, count, 990));
    printf("frame_max_ns=%llu\n", (unsigned long long)rank(times, count, 1000));
    printf("decode_peak_rss_kb=%ld\n", decode_peak);
    printf("peak_rss_kb=%ld\n", peak_rss_kb());
    printf("observed=%d\n", s.observed);
    free(times);
    av_frame_free(&s.frame);
    av_packet_free(&s.packet);
    avcodec_free_context(&s.context);
    free(input);
    return 0;
}

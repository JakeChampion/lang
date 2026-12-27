/* Checksums of the packets that unmodified libopus makes from a synthetic voice.
 * Each stream changes its bitrate, duration and loss every five packets.
 * tests/stdlib/opus_encoder_test.fern makes the same signal and choices. */
#include <opus.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define PACKETS 20
#define PERIOD 5

static uint32_t choice;
static unsigned choose(unsigned count) {
  choice = choice * UINT32_C(1664525) + UINT32_C(1013904223);
  return (choice >> 16) % count;
}

/* Voiced sounds, noise and pauses of 200 ms through two resonators, in
 * integer arithmetic. The second channel is a delayed copy with noise. */
static uint32_t noise_state;
static int32_t clock_, phase, y1, y2, z1, z2, past[16];
static int noise(void) {
  noise_state = noise_state * UINT32_C(1664525) + UINT32_C(1013904223);
  return (int)(noise_state >> 20) - 2048;
}
static void sample(int32_t *left, int32_t *right) {
  int part = clock_ / 9600 % 5, x = noise() / 256;
  phase += 160 + clock_ / 480 % 100;
  if (phase >= 48000) {
    phase -= 48000;
    if (part < 3) x += 6000;
  }
  if (part == 3) x = noise() / 2;
  int32_t y = x + (32100 * y1 - 15950 * y2) / 16384;
  y2 = y1; y1 = y;
  int32_t z = y / 16 + (30500 * z1 - 15700 * z2) / 16384;
  z2 = z1; z1 = z;
  int32_t value = z / 2;
  if (value > 30000) value = 30000;
  if (value < -30000) value = -30000;
  *left = value;
  *right = past[clock_ % 16] / 2 + noise() / 64;
  past[clock_ % 16] = value;
  ++clock_;
}

static uint32_t update(uint32_t c, unsigned byte) {
  c ^= byte;
  for (int b = 0; b < 8; ++b) c = (c >> 1) ^ ((c & 1U) ? UINT32_C(0xedb88320) : 0U);
  return c;
}

int main(int argc, char **argv) {
  static const int applications[] = {OPUS_APPLICATION_VOIP, OPUS_APPLICATION_AUDIO, OPUS_APPLICATION_RESTRICTED_LOWDELAY};
  static const int rates[] = {7000, 9000, 12000, 16000, 20000, 28000, 40000, 64000};
  static const int sizes[] = {120, 240, 480, 960, 960, 960, 1920, 2880};
  if (argc != 6) return 2;
  int channels = atoi(argv[2]), constant = atoi(argv[3]), most = atoi(argv[5]), error, size = 960;
  OpusEncoder *st = opus_encoder_create(48000, channels, applications[atoi(argv[1])], &error);
  if (error) return 3;
  choice = (uint32_t)atoi(argv[4]);
  noise_state = 1;
  opus_encoder_ctl(st, OPUS_SET_COMPLEXITY(5));
  opus_encoder_ctl(st, OPUS_SET_VBR(!constant));
  uint32_t c = UINT32_MAX;
  for (int k = 0; k < PACKETS; ++k) {
    if (k % PERIOD == 0) {
      /* The macro evaluates its argument twice. */
      int bitrate = rates[choose(8)];
      opus_encoder_ctl(st, OPUS_SET_BITRATE(bitrate));
      size = sizes[choose(8)];
      int loss = (int)choose(4) * 10;
      opus_encoder_ctl(st, OPUS_SET_INBAND_FEC(loss > 0));
      opus_encoder_ctl(st, OPUS_SET_PACKET_LOSS_PERC(loss));
    }
    float pcm[2 * 2880];
    for (int i = 0; i < size; ++i) {
      int32_t left, right;
      sample(&left, &right);
      pcm[i * channels] = (float)left / 32768.f;
      if (channels == 2) pcm[2 * i + 1] = (float)right / 32768.f;
    }
    unsigned char packet[1500];
    opus_uint32 range;
    int length = opus_encode_float(st, pcm, size, packet, most);
    if (length < 0) return 4;
    opus_encoder_ctl(st, OPUS_GET_FINAL_RANGE(&range));
    for (int i = 0; i < length; ++i) c = update(c, packet[i]);
    for (int i = 0; i < 4; ++i) c = update(c, range >> (8 * i) & 255);
    if (k % PERIOD == PERIOD - 1) printf("%u\n", ~c);
  }
  opus_encoder_destroy(st);
  return 0;
}

/* The FDK AAC encoder driver of scripts/gen-aac-sbr-vectors.py.
 * encode AOT RATE CHANNELS BITRATE TRANSPORT IN OUT
 * IN holds raw interleaved s16le samples. TRANSPORT 2 writes ADTS. */
#include <stdio.h>
#include <stdlib.h>
#include "aacenc_lib.h"

int main(int argc, char **argv) {
  if (argc != 8) {
    fprintf(stderr, "usage: encode AOT RATE CHANNELS BITRATE TRANSPORT IN OUT\n");
    return 2;
  }
  int aot = atoi(argv[1]), rate = atoi(argv[2]), channels = atoi(argv[3]);
  int bitrate = atoi(argv[4]), transport = atoi(argv[5]);
  CHANNEL_MODE mode = channels == 1 ? MODE_1 : channels == 2 ? MODE_2 : channels == 6 ? MODE_1_2_2_1 : MODE_INVALID;
  HANDLE_AACENCODER encoder;
  if (aacEncOpen(&encoder, 0, channels) != AACENC_OK) {
    return 1;
  }
  if (aacEncoder_SetParam(encoder, AACENC_AOT, aot) || aacEncoder_SetParam(encoder, AACENC_SAMPLERATE, rate) ||
      aacEncoder_SetParam(encoder, AACENC_CHANNELMODE, mode) || aacEncoder_SetParam(encoder, AACENC_CHANNELORDER, 1) ||
      aacEncoder_SetParam(encoder, AACENC_BITRATE, bitrate) || aacEncoder_SetParam(encoder, AACENC_TRANSMUX, transport) ||
      aacEncoder_SetParam(encoder, AACENC_AFTERBURNER, 1)) {
    fprintf(stderr, "encoder parameter refused\n");
    return 1;
  }
  if (aacEncEncode(encoder, NULL, NULL, NULL, NULL) != AACENC_OK) {
    return 1;
  }
  AACENC_InfoStruct info;
  aacEncInfo(encoder, &info);
  FILE *in = fopen(argv[6], "rb"), *out = fopen(argv[7], "wb");
  if (!in || !out) {
    return 1;
  }
  int frame = info.frameLength * channels;
  short *pcm = malloc(frame * sizeof *pcm);
  unsigned char bytes[20000];
  for (;;) {
    int n = fread(pcm, sizeof *pcm, frame, in);
    AACENC_BufDesc input = {0}, output = {0};
    AACENC_InArgs in_args = {0};
    AACENC_OutArgs out_args = {0};
    void *in_buffer = pcm, *out_buffer = bytes;
    int in_id = IN_AUDIO_DATA, out_id = OUT_BITSTREAM_DATA;
    int in_size = n * (int)sizeof *pcm, out_size = sizeof bytes, in_element = sizeof *pcm, out_element = 1;
    input.numBufs = 1;
    input.bufs = &in_buffer;
    input.bufferIdentifiers = &in_id;
    input.bufSizes = &in_size;
    input.bufElSizes = &in_element;
    output.numBufs = 1;
    output.bufs = &out_buffer;
    output.bufferIdentifiers = &out_id;
    output.bufSizes = &out_size;
    output.bufElSizes = &out_element;
    in_args.numInSamples = n > 0 ? n : -1;
    AACENC_ERROR error = aacEncEncode(encoder, n > 0 ? &input : NULL, &output, &in_args, &out_args);
    if (error == AACENC_ENCODE_EOF) {
      break;
    }
    if (error != AACENC_OK) {
      fprintf(stderr, "encode error %d\n", error);
      return 1;
    }
    fwrite(bytes, 1, out_args.numOutBytes, out);
  }
  fclose(out);
  fclose(in);
  free(pcm);
  aacEncClose(&encoder);
  return 0;
}

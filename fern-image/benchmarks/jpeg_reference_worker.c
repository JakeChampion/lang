/* Offline JPEG reference benchmark. No Fern runtime links to this file.
 * It compiles against libjpeg-turbo, or against MozJPEG with -DMOZJPEG. */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <jpeglib.h>

static unsigned char *read_all(const char *path, unsigned long *length) {
    FILE *file = fopen(path, "rb");
    if (!file || fseek(file, 0, SEEK_END)) exit(2);
    long size = ftell(file);
    if (size <= 0 || fseek(file, 0, SEEK_SET)) exit(2);
    unsigned char *data = malloc((size_t)size);
    if (!data || fread(data, 1, (size_t)size, file) != (size_t)size || fclose(file)) exit(2);
    *length = (unsigned long)size;
    return data;
}

static long long nanos(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts)) exit(2);
    return (long long)ts.tv_sec * 1000000000LL + ts.tv_nsec;
}

/* "encode" is baseline 4:2:0 with optimal Huffman tables, as std/jpeg writes.
 * "encode-progressive" adds the default scan script.
 * "encode-moz" is the default profile of MozJPEG: progressive with trellis. */
static unsigned char *encode(const char *op, const unsigned char *input, int width, int height,
                             int quality, unsigned long *length) {
    struct jpeg_compress_struct cinfo;
    struct jpeg_error_mgr errors;
    unsigned char *output = NULL;
    *length = 0;
    cinfo.err = jpeg_std_error(&errors);
    jpeg_create_compress(&cinfo);
    jpeg_mem_dest(&cinfo, &output, length);
    cinfo.image_width = (JDIMENSION)width;
    cinfo.image_height = (JDIMENSION)height;
    cinfo.input_components = 3;
    cinfo.in_color_space = JCS_RGB;
#ifdef MOZJPEG
    if (strcmp(op, "encode-moz")) jpeg_c_set_int_param(&cinfo, JINT_COMPRESS_PROFILE, JCP_FASTEST);
#else
    if (!strcmp(op, "encode-moz")) exit(1);
#endif
    jpeg_set_defaults(&cinfo);
    jpeg_set_quality(&cinfo, quality, TRUE);
    cinfo.optimize_coding = TRUE;
    cinfo.dct_method = JDCT_ISLOW;
    if (!strcmp(op, "encode-progressive")) jpeg_simple_progression(&cinfo);
    jpeg_start_compress(&cinfo, TRUE);
    while (cinfo.next_scanline < cinfo.image_height) {
        JSAMPROW row = (JSAMPROW)(input + (size_t)cinfo.next_scanline * (size_t)width * 3);
        jpeg_write_scanlines(&cinfo, &row, 1);
    }
    jpeg_finish_compress(&cinfo);
    jpeg_destroy_compress(&cinfo);
    return output;
}

/* "decode" replicates chroma samples, as std/jpeg does. "decode-smooth" uses
 * the default triangle filter. Both write RGBA. */
static unsigned char *decode(const char *op, const unsigned char *input, unsigned long size,
                             int width, int height, unsigned long *length) {
    struct jpeg_decompress_struct cinfo;
    struct jpeg_error_mgr errors;
    cinfo.err = jpeg_std_error(&errors);
    jpeg_create_decompress(&cinfo);
    jpeg_mem_src(&cinfo, input, size);
    if (jpeg_read_header(&cinfo, TRUE) != JPEG_HEADER_OK) exit(4);
    if ((int)cinfo.image_width != width || (int)cinfo.image_height != height) exit(4);
    cinfo.out_color_space = JCS_EXT_RGBA;
    cinfo.dct_method = JDCT_ISLOW;
    cinfo.do_fancy_upsampling = !strcmp(op, "decode-smooth");
    jpeg_start_decompress(&cinfo);
    size_t stride = (size_t)width * 4;
    *length = (unsigned long)(stride * (size_t)height);
    unsigned char *output = malloc(*length);
    if (!output) exit(2);
    while (cinfo.output_scanline < cinfo.output_height) {
        JSAMPROW row = output + cinfo.output_scanline * stride;
        jpeg_read_scanlines(&cinfo, &row, 1);
    }
    jpeg_finish_decompress(&cinfo);
    if (errors.num_warnings) exit(5);
    jpeg_destroy_decompress(&cinfo);
    return output;
}

int main(int argc, char **argv) {
    if (argc != 8) return 1;
    int width = atoi(argv[4]), height = atoi(argv[5]), quality = atoi(argv[6]), count = atoi(argv[7]);
    if (width <= 0 || height <= 0 || count < 0) return 1;
    unsigned long size, length;
    unsigned char *input = read_all(argv[2], &size);
    int encoding = !strncmp(argv[1], "encode", 6);
    if (encoding && size != (unsigned long)width * (unsigned long)height * 3) return 1;
#define RUN() (encoding ? encode(argv[1], input, width, height, quality, &length) \
                        : decode(argv[1], input, size, width, height, &length))
    unsigned char *output = RUN();
    FILE *file = fopen(argv[3], "wb");
    if (!output || !file || fwrite(output, 1, length, file) != length || fclose(file)) return 2;
    unsigned long first = length;
    unsigned char middle = output[length / 2];
    free(output);
    for (int i = 0; i < count; ++i) {
        long long start = nanos();
        output = RUN();
        long long elapsed = nanos() - start;
        if (!output || length != first || output[length / 2] != middle) return 6;
        free(output);
        printf("%lld\n", elapsed);
    }
    free(input);
    return 0;
}

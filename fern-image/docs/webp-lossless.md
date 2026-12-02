# Lossless WebP literal pixels

`vp8l.decode_simple` reads a complete VP8L chunk payload, starting at its
0x2f signature and ending before any RIFF padding byte. It returns a
tightly packed RGBA8 image. The caller supplies pixel and byte limits and
a cancellation callback. The decoder checks the layout before it allocates
output. It checks each bit read against the end of the payload. It checks
cancellation on entry and before every row.

For a complete file, use `webp.decode_simple` with an additional input byte limit.
It validates the RIFF and WEBP identifiers, file length, single VP8L chunk extent,
and zero padding for an odd-sized chunk before passing the payload to the decoder.

| Feature | Current coverage |
|---|---|
| Lossless pixel data | One prefix-code group and literal green, red, blue and alpha samples. Each channel can select its value independently. |
| Prefix codes | Simple codes with one or two symbols, and normal codes with code lengths up to 15 bits. A normal code can use the repeat codes 16, 17 and 18 and an explicit `max_symbol` bound. The decoder refuses an empty, over-subscribed or incomplete code with `InvalidCode`, as libwebp does. A code with one symbol reads zero bits. A simple code ignores a symbol outside its alphabet and merges a repeated symbol, as libwebp does. |
| Alpha | The alpha tree yields straight 8-bit alpha, including partially transparent samples. RGB values under zero alpha are preserved. The header's alpha hint has no effect on decoding. |
| Subtract-green transform | Reconstructs red and blue by adding green modulo 256, including for fully transparent pixels. |
| Color-indexing transform | One to 256 delta-coded RGBA entries, including packed 1-, 2- and 4-bit indices. The palette and the image data can each use simple or normal codes. Color indexing can appear before or after subtract-green. The decoder applies the inverse transforms in reverse stream order. |
| Other VP8L tools | Predictor and cross-color transforms, color caches, multiple groups and LZ77 copies are outside this entry point. A green symbol of 256 or more starts an LZ77 copy and gives `Unsupported`. |
| Container | Single-chunk RIFF/WEBP files containing a supported VP8L payload. Extended WebP, metadata chunks and animation require separate admission and validation. |
| Lossy WebP | VP8 frames and separate ALPH streams require their own codecs. |
| Encoding | `writer.encode_simple` emits a single VP8L chunk for RGB8 or RGBA8 images when each channel has at most two distinct values. It also accepts images where green, alpha, red minus green and blue minus green each have at most two values, with subtraction modulo 256. |

The writer validates the source layout, skips row padding and preserves RGB samples under transparent alpha. It measures the exact encoded length before allocating the file, including the RIFF pad byte. It tries direct channels first, then scans for subtract-green values if a direct channel needs a third symbol. Channel scans and literal emission check for cancellation at row boundaries.

The checked-in tests compare exact RGBA bytes from libwebp for a two-row
mixed-color image and a constant image. They also exercise every truncated
prefix, trailing data, a transform flag, cancellation and the output byte
limit. The mixed fixture declares its green values in descending order so
that reading a bit as a symbol-list index would swap the green samples.

`tests/fixtures/generate_webp_prefix.py` builds streams with normal prefix
codes and decodes each one with libwebp through the pinned Pillow. It writes
`tests/fixtures/webp_prefix.fern`, and `--check` compares that file with a new
copy. The accepted streams cover multi-length codes, 256 symbols of length 8,
`max_symbol`, single-symbol normal codes, a palette and simple-code merges.
The refused streams cover incomplete, over-subscribed and empty codes and an
LZ77 copy. They also cover a repeat or a `max_symbol` past the alphabet.
`tests/webp_prefix_test.fern` compares the RGBA bytes and the error of each
stream. It also refuses every truncated prefix, a trailing byte, cancellation
and a byte limit one byte too small.

[WebP lossless bitstream specification](https://developers.google.com/speed/webp/docs/webp_lossless_bitstream_specification)

# JPEG support and reference comparison

This page is the summary of JPEG milestone M5 (#13216).
Two pure Fern modules read or write JPEG files.
No external codec enters the Fern runtime.

## Two modules

`std/jpeg` is the general module.
It decodes baseline, extended and progressive files, and encodes baseline files at a quality from 1 to 100.
It ignores EXIF and ICC metadata.
Its contracts are in `internal/stdlib/std/jpeg.fern.md`.

`fern-image/packages/codecs/jpeg` is the restricted module.
It decodes one-scan baseline files and gives an explicit error for each file that it refuses.
It has limits for input, header, segments, blocks, pixels and planned bytes, and it polls for cancellation.
It reads EXIF orientation and applies restricted ICC profiles.

The two modules do not share code. `fern-image` does not import `std/jpeg`.

| Feature | `std/jpeg` | `fern-image` |
|---|---|---|
| Baseline decode | Yes | One scan, one or three components |
| Progressive decode | Yes | `Unsupported` |
| Restart markers | Yes | Yes, with sequence checks |
| Chroma filter | Nearest | [Nearest or bilinear](jpeg-chroma.md) |
| EXIF orientation | No | [Yes](jpeg-oriented.md) |
| ICC profile to sRGB | No | [RGB matrix/TRC profiles](jpeg-managed.md) |
| Limits | Pixels | Input, header, segments, blocks, pixels, planned bytes |
| Cancellation | No | Yes |
| Encode from RGB pixels | Baseline, quality 1 to 100, 4:4:4 or 4:2:0 | No |
| Encode from component planes | No | [Internal writer](jpeg-component-planes.md) with explicit tables |

Neither module supports progressive encode, arithmetic codes, 12-bit samples, lossless files or CMYK files.

## Separate slices

Each slice of the milestone has its own checks.

| Slice | Implementation | Checks |
|---|---|---|
| Markers and tables | [Header parser](jpeg-headers.md) | Reference corpus, each prefix, malformed segments |
| Huffman decode | [Coefficient fold](jpeg-coefficients.md) | All coefficients against libjpeg |
| Inverse DCT | [Scalar transform](jpeg-idct.md) | 90-digit direct sum, libjpeg |
| Forward DCT | [Block transform](jpeg-dct.md) | High-precision direct sum |
| Quantization | [Quantizer](jpeg-quantization.md) | Ties, each quantizer, coefficient limits |
| Encode | [Component planes](jpeg-component-planes.md), `std/jpeg` | libjpeg reads each file |
| Quality | `std/jpeg` | `tests/stdlib/jpeg_test.fern`, the comparison below |
| Progressive decode | `std/jpeg` | `tests/stdlib/jpeg_test.fern`, the comparison below |
| Hostile input | Both modules | Malformed corpora, `FuzzSelfHostStdJPEG` against the decoder of Go |

## Comparison with libjpeg-turbo and MozJPEG

`tests/benchmark_jpeg.py` compiles the Fern codecs and the two C libraries as separate worker processes.
It times only the codec calls. File access and process startup are outside the timer.
All workers use one thread on the same processor, and the order of the workers reverses on every other trial.

The four images are the text screenshot of the QOI tests (160 by 48) and three photographs from scikit-image 0.25.2.
The photographs are `astronaut` (512 by 512), `chelsea` (451 by 300) and `coffee` (600 by 400).

The options agree between the implementations:

- The decoders read the same 4:2:0 files of quality 75, repeat chroma samples and use the accurate integer transform.
  `std/jpeg` and the C libraries write RGBA. `fern-image` writes RGB and uses its nearest filter.
- The encoders write baseline 4:2:0 files with optimal Huffman tables and the tables of Annex K.
  The `mozjpeg` column uses the `JCP_FASTEST` profile, which is this same mode.
- `mozjpeg-default` is the default profile of MozJPEG: progressive scans, trellis quantization and its own tables.
- `libjpeg-turbo-scalar` is libjpeg-turbo with `JSIMD_FORCENONE=1`, which disables its SIMD code.

The pixels of `std/jpeg` must be the same as those of libjpeg-turbo.
Each channel of `fern-image` must be within 4 of libjpeg-turbo. This is the limit of the earlier [RGB campaign](jpeg-rgb.md).
The largest observed difference of `fern-image` is 3. The run fails if a difference is larger than the limit.
libjpeg-turbo must read each encoded file and must not report a problem in the data.

### Results

These are median milliseconds of one call.
The host is a shared Intel Xeon virtual machine at 2.30 GHz, with libjpeg-turbo 2.1.5 and MozJPEG 5.0.0.
Each median has 80 calls in 4 processes. `fern-image` and `mozjpeg-default` have 16 calls.

| Decode | Image | `std/jpeg` | `fern-image` | libjpeg-turbo | libjpeg-turbo-scalar | mozjpeg |
|---|---|---:|---:|---:|---:|---:|
| Baseline | ulc-readme | 0.05 | 0.56 | 0.05 | 0.03 | 0.05 |
| Baseline | astronaut | 1.88 | 11.43 | 0.77 | 1.07 | 0.77 |
| Baseline | chelsea | 1.02 | 6.15 | 0.46 | 0.56 | 0.45 |
| Baseline | coffee | 1.96 | 11.91 | 0.76 | 1.09 | 0.75 |
| Progressive | ulc-readme | 0.13 | refused | 0.09 | 0.11 | 0.10 |
| Progressive | astronaut | 3.40 | refused | 2.00 | 2.27 | 2.03 |
| Progressive | chelsea | 1.81 | refused | 1.04 | 1.18 | 1.02 |
| Progressive | coffee | 3.41 | refused | 2.16 | 2.28 | 2.09 |

| Encode, quality 75 | `std/jpeg` | libjpeg-turbo | libjpeg-turbo-scalar | mozjpeg | mozjpeg-default |
|---|---:|---:|---:|---:|---:|
| ulc-readme | 0.08 | 0.06 | 0.12 | 0.05 | 1.40 |
| astronaut | 1.51 | 1.45 | 4.16 | 1.71 | 17.55 |
| chelsea | 0.82 | 0.83 | 2.27 | 0.90 | 8.89 |
| coffee | 1.49 | 1.48 | 4.02 | 1.72 | 17.85 |

The next table gives the file size in bytes and the PSNR in dB at quality 75.
libjpeg-turbo decodes each file with its default chroma filter for the PSNR.

| Encode, quality 75 | `std/jpeg` | libjpeg-turbo | mozjpeg-default |
|---|---:|---:|---:|
| ulc-readme | 2581 / 33.16 | 2597 / 33.16 | 2074 / 27.34 |
| astronaut | 39568 / 34.00 | 39713 / 34.00 | 32943 / 33.56 |
| chelsea | 20089 / 35.97 | 20142 / 35.97 | 15927 / 35.42 |
| coffee | 40912 / 32.43 | 40865 / 32.43 | 33174 / 31.77 |

The [raw record](../benchmarks/results/jpeg-reference-comparison-x86-64.json) also has qualities 50 and 90.

### What the results show

- On the photographs, `std/jpeg` takes 2.22 to 2.57 times as long as libjpeg-turbo to decode a baseline file.
  It takes 1.58 to 1.74 times as long for a progressive file.
- On the photographs, `std/jpeg` takes 0.77 to 1.05 times as long as libjpeg-turbo to encode.
  It takes 1.14 to 1.26 times as long for the small screenshot.
- `fern-image` takes 13.42 to 15.65 times as long as libjpeg-turbo to decode a baseline file.
- `std/jpeg` writes files of the same size and PSNR as libjpeg-turbo at the same quality.
  The sizes differ by less than 1 percent, and the PSNR by less than 0.05 dB.
- MozJPEG in its default profile writes smaller files. Its PSNR is also lower at the same quality number.
  At the PSNR of its quality 75 files, the photographs are 8 to 13 percent smaller than those of `std/jpeg`.
  This uses a linear interpolation between the sizes of `std/jpeg` at qualities 50, 75 and 90.

`std/jpeg` encodes photographs at about the speed of libjpeg-turbo. Its decoder is not yet as fast.
The production qualification milestone M9 (#13220) owns the work on speed and the larger image sets.

### Limits of the comparison

The run covers x86-64 Linux, four images and one thread on a shared host.
Do not use these times as a regression limit.
The run does not measure memory, large images or perceptual quality.

### Run the comparison

Install the libjpeg development package, CMake, NASM and Pillow.
Get the two pinned packages into an empty directory. The program checks their hashes.

```sh
pip download --no-deps --no-binary :all: mozjpeg-lossless-optimization==1.3.3
pip download --no-deps --only-binary :all: --python-version 3.12 \
  --platform manylinux2014_x86_64 --platform manylinux_2_17_x86_64 scikit-image==0.25.2
```

The first package holds the MozJPEG sources. The second package holds the photographs.
Then run the comparison from the repository root:

```sh
python3 fern-image/tests/benchmark_jpeg.py --fern bin/fern --output NEW_DIRECTORY \
  --photographs scikit_image-0.25.2-*.whl --mozjpeg mozjpeg_lossless_optimization-1.3.3.tar.gz
```

Without the two packages, the program compares the screenshot with libjpeg-turbo only.
CI runs this short form with `--quick`. It checks the pixels and the files, not the times.

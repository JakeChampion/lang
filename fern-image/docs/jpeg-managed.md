# ICC-managed JFIF decode to sRGB

`packages/codecs/jpeg/managed.fern` decodes a restricted JFIF YCbCr JPEG that can carry an ICC profile in APP2 segments.
It transforms the decoded device RGB8 pixels to encoded 8-bit sRGB.
It is step 4 of [decision 0003](decisions/0003-icc-srgb-destination.md) under #13659.

This entry point composes qualified parts and adds no new pixel arithmetic:
the [JFIF profile](jpeg-jfif.md), the [APP2 assembler](jpeg-icc-app2.md), the [RGB8 assembly](jpeg-rgb.md),
the [matrix/TRC model reader](icc-matrix-model.md), and the [sRGB image transform](icc-srgb-image.md).

## Metadata policy

`jfif.inspect_icc(input, limits, exif_limits, app2_limits, cancelled)` returns `Result[IccProfile, JfifError]`.
`IccProfile.icc` is `Some(bytes)` with the assembled profile bytes, or `None` when the file has no APP2 segment.
The profile bytes stay uninterpreted.

This profile has the rules of `jfif.inspect_exif`, with one more rule.
Each APP2 segment after the JFIF segment is an ICC fragment, in each position and order.
COM segments and other marker segments can come between the fragments.

`icc_app2.assemble` joins the fragments with the caller's `AssemblyLimits`.
An APP2 segment with another identifier, a missing or duplicate fragment, and a limit error return `JfifError.Icc(error)` with the cause.
Each other APP0 through APP15 segment returns `Metadata`, as in the Exif profile.
This includes Adobe APP14, JFXX, and XMP segments.

`jfif.inspect` and `jfif.inspect_exif` keep their policy and reject each APP2 segment with `Metadata`.
`rgb.inspect`, `rgb.decode`, `rgb.inspect_exif`, and `rgb.decode_exif` also keep their policy.

## API

`rgb.inspect_icc` and `rgb.decode_icc` use the profile of `jfif.inspect_icc`.
They are otherwise the same as `rgb.inspect_exif` and `rgb.decode_exif`.
Their pixels are device RGB in the stored orientation, and their results contain the optional profile bytes.

`managed.inspect(input, intent, limits, cancelled)` returns `Result[ManagedPlan, ManagedError]`.
`ManagedPlan.rgb` is the `RgbPlan` of the decode, and `ManagedPlan.exif` is the optional Exif description.
`ManagedPlan.source` is the `ForwardData` of the profile, and `ManagedPlan.transform` is the `ImagePlan` of the transform.
Both are `None` when the file has no profile.

`managed.decode(input, filter, intent, limits, cancelled)` returns `Result[ManagedImage, ManagedError]`.
`ManagedImage.image` is an owned packed RGB8 image in the stored orientation.
`ManagedImage.managed` is true when the pixels are encoded sRGB from the transform.
It is false when the file has no profile and the pixels are device RGB without a transform.
`ManagedImage.exif` is the optional Exif description.
The caller can give it to `orientation.apply`, because orientation comes after the color transform (decision step 10).

`ManagedLimits` contains the limits of each part: `rgb`, `exif`, `app2`, `model`, `eval`, `max_table_bytes`, and `image`.
`managed.default_limits()` uses the defaults of each part, and `max_table_bytes` is `srgb_image.table_bytes()`.

## Admission and errors

The caller must request `Relative` intent.
Each other intent returns `Model(Intent)` before the first callback, also for a file with no profile.

| Error | Cause |
|---|---|
| `Decode(error)` | The JFIF profile, APP2 assembly, plane decode, chroma, or conversion error of `rgb` |
| `Model(error)` | The intent, or a profile that `matrix_model.read` does not admit |
| `Transform(error)` | A table or image limit, or an error of the scalar composition at a device byte |
| `Cancelled` | A cancellation request from each stage |

The decoder never removes a profile and then decodes the samples as sRGB.
A profile that the envelope, the tag readers, or the forward-model rules reject returns `Model(error)`.
A forward LUT tag returns `Model(UnsupportedTag)` without a matrix fallback.
A one-component JPEG with a profile returns `Decode(Unsupported)`.

The plan reads the profile and checks the transform limits before the entropy decode.
The decode plan and the transform plan are separate logical byte sums.
The APP2 segments count as input bytes of the decode plan.
The transform plan adds the decoded image, the output image, and the 6,180 table bytes.
These sums exclude capacity, metadata, temporary values, and allocator overhead.
They do not establish a physical or process memory bound.

The decoder parses the header one time for the plan and one time for the decode.
Cancellation is cooperative and provides no hard deadline.
Each stage keeps its own poll points.
A cancellation result releases private storage and returns no partial image.

## Local checks

`tests/jpeg_managed_test.fern` has ten TAP groups.
`scripts/test.sh` and `scripts/test-wasm.sh` run it.
`scripts/test-icc-arm64.sh` runs it on ARM64 with the ICC TAP programs.

The reference for each managed result is a composition of qualified parts.
The test decodes the same file without the APP2 segments with `rgb.decode`.
It reads the profile with `matrix_model.read`, prepares tables, and calls `srgb_image.apply`.
The managed decoder must give the same layout and the same bytes, without a tolerance.

The groups cover these cases:

- Four layouts of chroma subsamples, both chroma filters, two profiles, and one, two, or three fragments in reverse order.
- The frozen sRGB profile, and the same profile with wide colorants that change the pixels.
- A file with no profile, which gives the bytes of `rgb.decode`.
- An Exif segment with ICC fragments, and COM segments between the fragments.
- The strict and Exif profile rejections of an APP2 segment, and the profile bytes of `rgb.decode_icc`.
- Missing, duplicate, and foreign APP2 fragments, an Adobe segment, empty and truncated profiles, a forward LUT, and a grayscale file.
- Each intent other than `Relative`, with and without a profile, before callbacks.
- Exact and one-less admission of the APP2, profile, table, and image limits.
- Each truncated prefix of the stream.
- A cancellation at each poll of a complete decode.

The ten groups pass on native x86-64 Linux, on Wasm with wasmtime 51.0.0, and on ARM64 with qemu-aarch64 8.2.2.
Each run uses `-sanitize` and reports balanced allocations with zero live bytes.

These checks are finite.
The parts keep their own campaigns, and this composition adds no new numerical path.

No independent decoder checked the managed output, and no three-target campaign with raw records ran.
The profiles are the frozen sRGB profile and a changed copy, not profiles from camera files.
This slice does not establish broad ICC compatibility, photographs, performance, or production acceptance.
Adobe, CMYK, LUT-based, and grayscale profiles remain unsupported.
M5 and epic acceptance remain open.

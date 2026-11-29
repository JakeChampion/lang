# Exif-oriented JFIF RGB8 decode

`packages/codecs/jpeg/oriented.fern` decodes a restricted JFIF YCbCr JPEG that can carry one Exif APP1 segment.
It applies the Exif orientation to the decoded RGB8 image.
Row 0 of the result is the visual top, and column 0 is the visual left side.
The implementation uses Fern without an external runtime codec dependency.

This entry point composes four parts and adds no new pixel arithmetic:
the [restricted JFIF profile](jpeg-jfif.md), the [Exif reader](jpeg-exif.md),
the [RGB8 assembly](jpeg-rgb.md), and the [orientation operation](jpeg-orientation.md).

## Metadata policy

`jfif.inspect(input, limits, cancelled)` keeps its strict policy and rejects each Exif segment with `Metadata`.
`rgb.inspect` and `rgb.decode` also keep that policy.

`jfif.inspect_exif(input, limits, exif_limits, cancelled)` returns `Result[ExifProfile, JfifError]`.
`ExifProfile.info` is the `JfifInfo` record of the strict profile.
`ExifProfile.exif` is `Some(ExifInfo)` when the file has an Exif segment, and `None` when it has none.

The wider profile changes one rule of the strict profile.
The segment directly after the first JFIF APP0 segment can be an APP1 segment whose payload starts with `Exif\0\0`.
All other rules stay the same:

- The first segment must be the JFIF APP0 segment.
- A second Exif segment returns `Metadata`.
- An Exif segment in another position returns `Metadata`, also when only a COM segment comes before it.
- An APP1 segment with another identifier, for example XMP, returns `Metadata`.
- Each other APP0 through APP15 segment returns `Metadata`. This includes JFXX, ICC, and Adobe segments.
- COM segments are permitted after the JFIF segment and after the Exif segment.

`exif.inspect` reads the admitted payload with the caller's `ExifLimits`.
An Exif error returns `JfifError.Exif(error)` with the cause from the Exif reader.
An Exif cancellation returns `JfifError.Cancelled`.
The profile reads the primary orientation only.
It does not read the Exif color space, the `YCbCrPositioning` tag, or the thumbnail.
The component positions stay centered, as in the strict profile.

## API

`rgb.inspect_exif(input, limits, exif_limits, cancelled)` returns `Result[ExifRgbPlan, RgbError]`.
`rgb.decode_exif(input, filter, limits, exif_limits, cancelled)` returns `Result[ExifRgb, RgbError]`.
These two functions use the wider profile and are otherwise the same as `rgb.inspect` and `rgb.decode`.
Their pixels keep the stored orientation, and their result contains the optional `ExifInfo`.

`oriented.inspect(input, limits, cancelled)` returns `Result[OrientedPlan, OrientedError]`.
`OrientedPlan.layout` is the layout of the oriented result.
`OrientedPlan.stored` is the orientation that the file declares.
`OrientedPlan.rgb` is the `RgbPlan` of the stored image.

`oriented.decode(input, filter, limits, cancelled)` returns `Result[OrientedImage, OrientedError]`.
`OrientedImage.image` is an owned packed RGB8 image.
`OrientedImage.stored` is the orientation that the file declares.

`OrientedLimits` contains three limit records: `rgb`, `exif`, and `orient`.
`oriented.default_limits()` uses the defaults of each record.

## Absent orientation

Tag 274 is optional in Exif, and its default value is 1, `TopLeft`.
A file without an Exif segment, and an Exif segment without tag 274, give `stored: None`.
The decoder then keeps the stored rows, as it does for a declared `TopLeft`.
The caller can read `stored` to tell an absent orientation from a declared one.

For `None` and `TopLeft` the decoder returns the stored image and makes no second image.
The `orient` limits apply only to the other seven orientations.

## Admission, errors, and cancellation

`oriented.inspect` makes the decode plan first and the orientation plan second.
`oriented.decode` calls `oriented.inspect` before it decodes a pixel.
Thus an orientation limit error comes before the entropy decode and before each pixel allocation.

The decode plan and the orientation plan are separate logical byte sums.
The decode sum is the `RgbPlan.planned_bytes` value, and the Exif segment counts in its input bytes.
The orientation sum is the stored image plus the oriented image.
The planes of the decode are released before the orientation copy starts.
The sums exclude capacity, metadata, compiler temporaries, allocator overhead, and caller retention.
They do not establish physical or process memory bounds.

`OrientedError.Decode(error)` contains an `RgbError`.
A profile error is `Decode(Profile(error))`, and an Exif error is `Decode(Profile(Exif(error)))`.
A grayscale file returns `Decode(Unsupported)`, as `rgb.decode` does.
`OrientedError.Orient(error)` contains an `OrientError`.
`OrientedError.Cancelled` reports a cancellation request from each stage.

The decoder parses the header one time for the plan and one time for the decode.
Cancellation is cooperative and provides no hard deadline.
Each stage keeps its own poll points.
A cancellation result releases private storage and returns no partial image.

## Local checks

`tests/jpeg_oriented_test.fern` has ten TAP groups.
`scripts/test.sh` and `scripts/test-wasm.sh` run it.

The reference for each oriented result is a composition of two qualified parts.
The test decodes the same file without the Exif segment with `rgb.decode`.
It then applies `orientation.apply` with the expected orientation.
The oriented decoder must give the same layout and the same bytes, without a tolerance.

The groups cover these cases:

- Eight orientations, both TIFF byte orders, both chroma filters, and four sampling layouts.
- A file without Exif, an Exif directory without tag 274, and a declared `TopLeft`.
- The strict `jfif.inspect` and `rgb.decode` rejections of the same Exif file.
- Each metadata rule in the list above, and a grayscale file with Exif.
- Exif byte order, version, value, truncation, and limit errors with their cause.
- Exact and one-less admission for the decode sum and the orientation sum.
- The equality of `orientation.plan` and `orientation.inspect`.
- Each truncated prefix of the stream, a byte after EOI, and a changed EOI.
- Callback updates of the input and updates of a returned image.
- A cancellation at each poll of a complete decode.

The ten groups pass on native x86-64 Linux, on Wasm with wasmtime, and on ARM64 Linux with QEMU.
Each of the three runs uses `-sanitize` and reports balanced allocations with zero live bytes.

These checks are finite.
No independent decoder checked the oriented output, and no three-target campaign with raw records ran.
The Exif test payloads come from a generator in the test, not from camera files.
This slice does not establish broad Exif compatibility, color management, or production acceptance.
ICC, Adobe, JFXX, XMP, and grayscale files with Exif remain unsupported.
M5 and epic acceptance remain open.

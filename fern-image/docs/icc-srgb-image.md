# sRGB row and image transform

The `codecs/icc/srgb_image` package converts RGB8 and RGBA8 device bytes to encoded 8-bit sRGB.
It is step 3 of [decision 0003](decisions/0003-icc-srgb-destination.md) under #13659.
It has no JPEG entry point and no change to encoded JPEG admission. Those are step 4.

## Prepared tables

`prepare(data, limits, max_table_bytes, cancelled)` accepts `matrix_model.ForwardData` and returns `Tables`.
`Tables` holds the source matrix and 256 linear values for each channel.
The function calls `matrix_trc_eval.evaluate` one time for each device byte `v`, with `v / 255` on all three channels.
It keeps the three linear values of each result.
Each table value is therefore equal, bit for bit, to the linear value of the [scalar transform](icc-srgb-transform.md) for that byte.
The function adds no arithmetic of its own after the division.

`table_bytes()` returns 6,180, which is 768 binary64 values and nine `i32` numerators.
A `max_table_bytes` value below that count returns `Limit` before the first callback.
An error of an evaluation returns `Source(..)` with the error of the scalar composition.
The tables are complete or absent.
A curve that fails at one device byte gives no tables.
The scalar transform fails for that byte.

Each evaluation polls as the scalar composition does.
Three identity, gamma, or parametric curves give ten polls for each byte, which is 2,560 polls on success.

## Rows and images

`transform_row(tables, input, format, max_output_bytes, cancelled)` accepts a borrowed view of packed pixels.
The result owns a byte array with the same length and the same format.

`apply(tables, source, limits, cancelled)` accepts a `pixels.Image` and returns a new packed `pixels.Image`.
The output has the format, width, and height of the source.
Output rows have no padding, and source padding does not go into the output.
`inspect(source, limits)` returns the `ImagePlan` without a callback or an output buffer.
`plan(layout, limits)` returns the same plan from a source layout, before the source image exists.

Each pixel does these steps of the decision in order:

1. It reads the three linear values from the tables (steps 4 and 5, source curves).
2. It calls `matrix_eval.evaluate` with the source matrix (step 5, matrix).
3. It calls `srgb_destination.encode` for the solve, the clip, the encoding, and the byte (steps 6 to 9).

These are the calls of the scalar transform after its curves.
Each output pixel is therefore equal to the scalar result for the same device bytes.
A table is an optimization of that composition, not a different numerical path.

The transform changes only the three color channels.
An RGBA8 pixel keeps its alpha byte without change, at the same position.
The color channels are straight, not premultiplied.
A transparent pixel gets the same color transform as an opaque pixel.

## Admission and errors

Public records can contain invalid fields.
Each function checks its records before the first callback, the output allocation, and pixel access.

| Error | Cause |
|---|---|
| `Tables` | A table does not have 256 values, or the matrix does not have nine values |
| `Shape` | A row is empty, or its length is not a multiple of the channel count |
| `Image(..)` | The source layout, the declared bytes, the data length, or `ImageLimits.output` |
| `Limit` | The row limit, the planned byte limit, or the table byte limit |
| `Source(..)` | An error of the scalar composition in `prepare` |
| `Destination(Unsupported)` | A pixel with a source XYZ channel outside `[-2, 2]` |
| `Cancelled` | A poll returned true |

`apply` checks the tables first, then the source, then the limits.
`ImagePlan.planned_bytes` is the source storage length plus the packed output length plus `table_bytes()`.
It must fit the positive `max_planned_bytes` and the 64 MiB logical ceiling.
The row output must fit the positive `max_output_bytes` and the same ceiling.
The byte sums do not include capacity, metadata, temporary values, or allocator overhead.
They do not establish a physical or process memory bound.

The transform does not clip XYZ, and a range error does not change a value to fit the domain.
The range error depends on the pixel values, so it can occur after the output allocation.
The function then returns the error and releases its private output.

A row polls before and after the allocation, at each group of 64 pixels, and before success.
An image polls before and after the allocation, at each group of 64 pixels of each row, and before success.
The kernels of each pixel get a callback that does not cancel.
The callback remains trusted code, and its polls do not establish a hard CPU deadline.

## Reference and criteria

The generator `tests/generate_icc_srgb_image.py` defines 237 cases: 81 byte results and 156 expected errors.
The byte results contain 16,497 pixels.
The corpus has these parts:

- 10 exact controls from the frozen profile and a linear model with the sRGB colorants. Each model gives the 256 gray levels as an image and as a row. Each gives them as an RGBA8 image with all 256 alpha values. Each also gives the primaries, the secondaries, and white as a row and an image.
- 25 cases from the five profile models of the scalar campaign. Each model has an image with all 256 levels of each channel, seeded RGB8 and RGBA8 images, and seeded rows.
- 12 cases from the six explicit models of the scalar campaign.
- 24 geometry cases with widths next to the groups of 64 pixels.
- 36 limit and layout cases, with the exact limits and each limit one below them.
- 41 errors for limits, intent, matrix shape, curves, and the sample limit.
- 17 cases at the edge of the solve domain, with the range error at different pixel positions.
- 72 cancellation cases, which stop at polls of the tables and at each poll of an image and a row.

The exact reference for each pixel is the reference of the [scalar transform](icc-srgb-transform.md).
It is independent of the engine.
It uses `Fraction` arithmetic for the curve branches, both matrices, the solve, and the clip.
It uses 90-digit `Decimal` arithmetic for each power.
The generator computes layout admission, byte counts, and poll counts from `i32` rules of its own.
The criteria are the criteria of decision 0003:

1. Each color byte must equal the exact byte. A difference of one is permitted only when `255e` is within `1e-9` of a boundary between two bytes. The record keeps each such case.
2. Offline LittleCMS 2.19, from the pinned Pillow 12.3.0 wheel, must give a byte within one code value. It converts `TYPE_RGB_8` to `TYPE_RGB_8` with the frozen profile as the destination, `Relative` intent, and flags 324. It applies to the byte cases of the profile models.
3. Each control must give the exact byte, with no boundary allowance.
4. Each alpha byte must equal the source alpha byte.
5. The three target sample records must be equal. Each worker must report a nonzero balanced heap with zero live bytes.

The worker format is `FSI1`, sixteen `i32` fields, an optional explicit model, and the pixel bytes.
The worker writes the output bytes to a file, and the collector compares each byte.
This protocol is test infrastructure, not a runtime API.

The collector starts a fresh process for each group of at most eight cases.
`qualify_icc_srgb_image_test.py` rejects wrong color bytes, changed alpha bytes, and a difference of one away from a boundary.
It also rejects a LittleCMS difference above one, wrong storage lengths, and wrong layouts, errors, or polls.
It also rejects malformed output, bad references, process faults, and unbalanced heaps.

The TAP suite compares the tables with the scalar composition bit for bit.
It also compares each pixel of rows and images with `srgb_transform.transform` on the same target.

## Limits

There is no JPEG entry point. That is step 4.
The functions do not read a profile, and they do not certify profile conformance.
There is no compatibility, performance, physical/process bound, hard-deadline, or production claim.
The finite observations do not establish a universal precision bound.

## Recorded finite campaign

Source `66448bfc7bc9596286cfb8541080eb23bf1f01cc` precedes all three campaigns, with a clean worktree.
The compiler is `bin/fern` from main `975776d10cbb`, built while only `fern-image/` files had changes.
Its SHA-256 is `e921f4438fd08454fa8a0d7ccffd87de1a15205b5ad571b006d144b91c7b4245`.
The reference bundle SHA-256 is `86eab3ebfeb9206f0bfa3a8ffd5f2892bca9b144855f9656759fab890af135b2`, and the generator reproduces it.

Native x86-64, Wasm under wasmtime 51.0.0, and ARM64 under qemu-aarch64 8.2.2 each pass all 237 cases.
Each target uses 30 fresh workers.
All 90 workers report nonzero balanced heaps and zero live bytes.
The three target sample records are equal.
The 1,857 native and 1,858 runner source and tool hashes did not change during the campaigns.

Each color byte equals the exact byte, and no case uses the boundary allowance.
Each alpha byte of the 36 RGBA8 byte cases equals the source alpha byte.
Of the 28,785 LittleCMS channels, 28,772 are equal and 13 differ by one.
The TAP suite passes its six groups on all three targets with balanced heaps.

The records are `benchmarks/results/icc-srgb-image-{native,wasm,arm64}.json`.

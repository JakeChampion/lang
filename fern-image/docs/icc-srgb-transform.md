# Scalar sRGB transform

The `codecs/icc/srgb_transform` package converts one device RGB byte triple to encoded 8-bit sRGB.
It is step 2 of [decision 0003](decisions/0003-icc-srgb-destination.md) under #13659.
It has no row or image API, no alpha channel, and no change to encoded JPEG admission.

## Public contract

`transform(data, input, limits, cancelled)` accepts `matrix_model.ForwardData` and a `DeviceRgb8` value.
It returns `srgb_destination.Srgb8`.
The function does these steps of the decision in order:

1. It divides each device byte by 255 in binary64 (step 4).
2. It calls `matrix_trc_eval.evaluate` for the source curves and matrix (step 5).
3. It calls `srgb_destination.encode` for the solve, the clip, the encoding, and the byte (steps 6 to 9).

The function adds no arithmetic of its own after the division.
It applies no adaptation, no scale for media white, and no black-point compensation.

The caller supplies the forward data, usually from `matrix_model.read`.
The function does not read a profile, and it does not certify profile conformance.

Each device byte gives an input in `[0, 1]`, so `matrix_trc_eval.EvalError.Input` cannot occur.
The other errors keep their source:

| Error | Cause | Polls before the error |
|---|---|---|
| `Source(Limit)`, `Source(Intent)`, `Source(Shape)` | The limits, the requested intent, or the matrix length | 0 |
| `Source(Curve(..))`, `Source(Parametric(..))` | A curve outside the admitted domain of its evaluator | The polls of the earlier stages |
| `Destination(Unsupported)` | A source XYZ channel outside `[-2, 2]` | All source polls |
| `Cancelled` | A poll returned true | The number of that poll |

The transform does not clip XYZ, and a range error does not change a value to fit the domain.
The source polls are the polls of `matrix_trc_eval.evaluate`.
The destination adds two polls.
Three identity, gamma, or parametric curves give twelve polls on success.

## Reference and criteria

The generator `tests/generate_icc_srgb_transform.py` defines 7,111 cases: 7,017 byte results and 94 expected errors.
The corpus has these parts:

- 554 exact controls. The frozen profile and a linear model with the sRGB colorants each give 256 gray levels. Each also gives three levels of each nonempty set of channels, which cover the primaries, the secondaries, and white.
- 4,789 cases from five profile models. Each model has channel sweeps, a grid of six levels, and 384 seeded triples. The four models that follow also have 256 gray levels.
- 1,668 cases from six explicit models. These models have gamma, sampled, and parametric curves, a raised black point, and negative colorant values.
- 3 cases at the edge of the solve domain and 15 range errors.
- 41 errors for limits, intent, matrix shape, curves, and the sample limit.
- 41 cancellation cases, which stop at each poll of three models.

The first profile model is the frozen sRGB profile.
The other four are copies of it with new colorant numerators or new coefficients for the shared `para` curve.
Three have wide colorants, and one has a curve with a linear segment.
They are synthetic profiles. They do not represent a standard color space.

The worker reads each profile with `matrix_model.read`, so LittleCMS and the engine get the same bytes.

The exact reference is independent of the engine.
It uses `Fraction` arithmetic for the curve branches, both matrices, the solve, and the clip.
It uses 90-digit `Decimal` arithmetic for each power.
The criteria are the criteria of decision 0003:

1. Each byte must equal the exact byte. A difference of one is permitted only when `255e` is within `1e-9` of a boundary between two bytes. The record keeps each such case.
2. Offline LittleCMS 2.19, from the pinned Pillow 12.3.0 wheel, must give a byte within one code value. It converts `TYPE_RGB_8` to `TYPE_RGB_8` with the frozen profile as the destination, `Relative` intent, and flags 324. It applies to the 5,067 byte cases of the profile models.
3. Each control must give the exact byte, with no boundary allowance.
4. The three target sample records must be equal. Each worker must report a nonzero balanced heap with zero live bytes.

Criterion 4 of the decision is about alpha bytes. This function has no alpha channel.
The explicit models have no profile bytes, so criterion 2 does not apply to them.
Criterion 1 applies to each byte case.

The worker format is `FST1`, an intent, a sample limit, a cancellation index, a profile index, and three device bytes.
A case with no profile index also carries a matrix and three curves.
This protocol is test infrastructure, not a runtime API.

The collector starts a fresh process for each group of at most eight cases.
`qualify_icc_srgb_transform_test.py` rejects wrong bytes and a difference of one away from a boundary.
It also rejects a LittleCMS difference above one, and wrong errors or polls.
It also rejects malformed output, bad references, process faults, and unbalanced heaps.

## Limits

The function transforms one value. It has no row or image API and no prepared tables. Those are step 3.
It has no JPEG entry point. That is step 4.

There is no compatibility, performance, physical/process bound, hard-deadline, or production claim.
The finite observations do not establish a universal precision bound.

## Recorded finite campaign

Source `df21025b0a062c3bab561c0397e4800c0e4027fc` precedes all three campaigns, with a clean worktree.
The compiler is `bin/fern` from main `c89cf485a64e`.
Its SHA-256 is `e0823bd192d784397448e920f69207662b171dbd7e14b489be43a2269ceda0b6`.
The reference bundle SHA-256 is `ad73c99ffee36f8309cfd62a3cb1a2fd3e89f9991ad037169093131dd83ed9fa`, and the generator reproduces it.

Native x86-64, Wasm under wasmtime 51.0.0, and ARM64 under qemu-aarch64 8.2.2 each pass all 7,111 cases.
Each target uses 889 fresh workers.
All 2,667 workers report nonzero balanced heaps and zero live bytes.
The three target sample records are equal.
The 1,854 native and 1,855 runner source and tool hashes did not change during the campaigns.

Each byte equals the exact byte, and no case uses the boundary allowance.
Of the 15,201 LittleCMS channels, 15,192 are equal and 9 differ by one.
The TAP suite passes its six groups on all three targets with balanced heaps.

The records are `benchmarks/results/icc-srgb-transform-{native,wasm,arm64}.json`.

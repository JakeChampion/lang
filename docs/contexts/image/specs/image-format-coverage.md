# Image format coverage

**Status:** In progress. No format-wide completion or performance claim.
**Date:** 2026-11-08.

The user requires complete decode and encode support in pure Fern.
This inventory keeps restricted delivery stages separate from the final acceptance scope.
Each row needs independent inputs, explicit errors, resource checks and evidence for both directions.

## PNG

The [PNG third edition](https://www.w3.org/TR/2025/REC-png-3-20250624/) defines static images, animation and color declarations.

| Feature group | Current coverage | Remaining work |
| --- | --- | --- |
| Sample representation | RGB8/RGBA8 output, packed grayscale and indexed input | Sixteen-bit precision and corresponding output modes |
| Grayscale | Decode at depths 1/2/4/8, grayscale-alpha8 | Sixteen-bit input and grayscale output options |
| Reconstruction | Five filters, eager Adam7 and noninterlaced input, packed sample expansion | Adam7 row/progressive contracts, wider output modes and filter selection |
| Transparency | Explicit alpha, palette alpha and grayscale/RGB keys | Complete precision and output options |
| Color | Restricted admission | Standard color declarations, profiles and HDR interpretation |
| Metadata | Most data is discarded or rejected | Defined ancillary chunks and explicit preservation policies |
| Animation | Unsupported | Frame control, composition, disposal, timing and output |

The final PNG audit must enumerate each defined chunk and every legal color/depth combination.
Ancillary data requires an explicit handling rule even when it does not affect pixels.

## JPEG

[ITU-T T.81](https://www.w3.org/Graphics/JPEG/itu-t81.pdf) defines sequential DCT, progressive DCT, lossless and hierarchical processes.
It includes Huffman and arithmetic entropy methods, with precision rules for each process.

| Feature group | Current coverage | Remaining work |
| --- | --- | --- |
| Image input | Restricted baseline component and JFIF decode, `std/jpeg` baseline and progressive decode | Full process, precision, component and scan combinations |
| Image output | Internal baseline frames from direct blocks and explicit component planes, `std/jpeg` baseline encode with quality and 4:2:0 options | Bounded image encoder in `fern-image`, other JPEG processes |
| Transform | Inverse DCT, forward DCT and explicit quantization | Qualify complete encode/decode paths for each applicable process |
| Stream control | Restricted baseline checks, complete single-scan DCT MCU geometry and direct baseline component frame output | Full scan scripts, other entropy methods and table forms |
| Image interpretation | Explicit forward and inverse sample kernels, separate restricted color/metadata modules | Integrate complete color, profile, orientation and metadata behavior |

The [JPEG summary](../../../../fern-image/docs/jpeg.md) compares both modules with libjpeg-turbo and MozJPEG.
The first baseline writer does not complete JPEG support.
The final audit must map every supported process to its normative conformance requirements.

## JPEG XL

The [pinned reference overview](https://github.com/libjxl/libjxl/blob/v0.12.0/doc/format_overview.md) describes the codestream and container separately.
The implementation must follow ISO/IEC 18181 and its conformance requirements.
Internal preparation covers bounded box envelopes, raw fields, unsigned integer codes and dimension headers.
Sample-precision preparation covers exact integer and floating-point declarations.

Finite F16 metadata preparation preserves exact read values and the original writer's truncation rules.
These internal fields do not set the numeric policy for raw image samples.

Complete tone descriptors add luminance bounds and display-relative threshold metadata.
Their writer preserves finite explicit values and rejects unreadable zero-intensity output.

Pixel coding and complete container semantics remain unfinished.

The inventory includes Modular and VarDCT, lossless and lossy operation, color and extra channels, and progressive groups.
It also includes frames, animation, blending, orientation, profiles, patches, splines, noise and reconstruction filters.
Container coverage includes complete and partial codestream boxes, metadata, compressed boxes, frame indexes and exact JPEG bitstream reconstruction.

The [edition-three preview](https://www.iso.org/obp/ui?_escaped_fragment_=iso:std:iso-iec:18181:-2:ed-3:v1:en) also defines the jhgm HDR gain map box.
Its gain-map interpretation remains part of the complete format requirement.
Precision and extension limits require a normative field-by-field audit before implementation.
All required entropy, compression and color operations must use Fern.

## QOI

Merged QOI support implements RGB8/RGBA8 decode and encode, all six operations and both color declarations.
It validates exact pixel count, termination, dimensions, limits, cancellation and caller ownership.
Independent bidirectional cases cover the published QOI reference.
The maintainer merged QOI and expanded PNG while PR CI was incomplete.
Their local evidence remains separate from full GitHub CI qualification.

## Shared contracts and performance

The current RGB8/RGBA8 pixel model cannot express every required sample, metadata and frame form.
The user selected explicit integer and floating-point formats in the shared pixel model.
Retain the existing RGB8/RGBA8 APIs.
Specify precision, frames and metadata contracts before new public interfaces.
Preserve existing callers while these interfaces develop.

Benchmark decode and encode separately with exact tool versions and input hashes.
Record native hardware, compiler, options, quality, compressed size, elapsed time and memory.
Use equal feature coverage and correctness criteria for each comparison.
Keep setup and process overhead separate from codec execution.
Run a small campaign before larger inputs or repeat counts.
The fastest-in-the-world objective remains open until measurements establish a specific result.

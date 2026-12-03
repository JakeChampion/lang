# PNG differential and mutation qualification

## Sample transparency extension

The current corpus adds grayscale and RGB tRNS, including packed depths and nonzero unused key bits.
Every accepted file checks eager pixels, sequential and incremental rows, providers, cropped tiles and re-encoded pixels.
Malformed keys check lengths, duplicate chunks, order, late filters and checksum error precedence.

The Pillow adapter normalizes the sample key before conversion to RGBA.
Pillow 12.3.0 expands packed grayscale pixels but retains unscaled tRNS metadata at depths two and four.
It also normalizes one-bit metadata before the adapter can mask the original key.
The adapter reads original key bytes, masks unused bits and scales the key to the decoded sample depth.
This correction applies to reference metadata only. Fern compares original samples.

An additional offline libpng executable checks canonical keys without a color transform.
It verifies exact RGB and alpha for all packed key values and selected eight-bit keys.
The generator uses canonical inputs for this comparison. Fern additionally checks nonzero unused key bits.
Run `bash fern-image/scripts/test-png-transparency-reference.sh` with libpng development files and pkg-config.
The collector records the executable, source, shared library and input hashes.
Neither reference executable nor library is a runtime dependency of the Fern codec.

Historical measurements below retain their original source and corpus scope.

Issue #13338 belongs to PNG milestone #13214 and cross-cutting suite #13223.
Historical records below contain 964 generated inputs for the restricted RGB8/RGBA8 codec.
The current collector also accepts eight-bit grayscale and grayscale with alpha.
The packed extension adds one, two and four-bit grayscale inputs.
Its fixtures cover byte boundaries, every filter and nonzero row padding.
Historical corpus counts below describe the earlier eight-bit checkpoint.
It compares their expanded RGB8/RGBA8 bytes through every existing row and graph check.
Historical records retain their original inputs and results.
It does not qualify photographs, broad PNG compatibility, or production safety.

## Grayscale extension

The extended collector checks 1100 generated inputs against Pillow 12.3.0.
Of these, 280 inputs decode successfully and 820 produce explicit codec errors.
The valid set includes 138 grayscale and grayscale-alpha files.
Each target uses 69 fresh processes.
Every accepted eager image, row sequence, selected row sequence, graph output and cropped tile matches the reference bytes.
Pillow also checks the re-encoded image.

Local Darwin ARM64 and Wasm campaigns pass with identical samples and zero final live bytes.
The targeted grayscale suite covers all five filters, alpha preservation, exact limits, malformed rows, cancellation and aliases.
Its wide rows cross DEFLATE history and output-chunk boundaries.
The full native image suite passes 335 TAP cases across 45 programs.
The complete Wasm image script passes 348 TAP cases across 48 suites and its other probes.
These observations do not establish performance, physical memory bounds or production readiness.

The compiler uses the clean e8033eac sources and reaches a four-stage fixed point.
Its SHA-256 is `421bbb7046157b87d2b21cdd18efe123631bb7053d2bf73a157eec8794595a08`.
The corpus script writes raw records to `fern-image/build/png-corpus-{mode}.json`.
Each record includes exact source, compiler, runner and reference hashes.
Current-head GitHub CI remains a separate gate.

## Corpus and references

The corpus uses gradients and deterministic noise with seed `0xF3A123`.
It includes one-pixel dimensions, odd dimensions, alpha bytes, and compression levels 0, 1, 6, and 9.
Pillow generates 128 valid files across RGB and RGBA modes.
Ten additional files force all five scanline filters at a larger width than the small golden fixtures.
Pillow independently verifies every forced-filter fixture before the campaign starts.

Three files split IDAT into consecutive pieces, with empty IDAT chunks at both ends.
One file contains an allowed ancillary chunk.

The negative corpus includes unsupported modes, header fields, metadata, and invalid dimensions.
It includes duplicate or missing chunks, nonconsecutive IDAT, trailing bytes, wrong scanline lengths, and an expansion payload.
The corpus tests every truncated prefix of one seeded PNG and one bit change at every byte position.
Another 128 mutations change compressed bytes and repair the PNG chunk CRC.
These mutations reach the native compressed-stream validator.
Python zlib checks their strict frame and output length before Pillow classifies a valid decoded result.

Each accepted Fern decode must match the independent reference in dimensions, channel count, and every pixel byte.
The Fern worker also encodes that image.
Pillow must decode the result to exactly the same bytes.
Every negative case must return an explicit codec error.
A crash, a timeout, an unexpected error, or an unexpected success fails the campaign.

Pillow 12.3.0 is an offline reference dependency.
The requirement file pins its CPython 3.12 Linux x86-64 wheel by SHA-256.
Native image processing does not call Pillow or Python zlib.
The generated patterns use no external artwork.
This work does not assign a dataset license to the repository.
External photographs and their license records remain unfinished under #13223.

## Limits and records

Each input is at most 65536 bytes.
The worker admits at most 65536 pixels and 262144 decoded bytes.
Its encoded output limit is 1048576 bytes.
Each process accepts at most sixteen files, and each subprocess has a twenty-second deadline.
The collector runs one process at a time.
These limits do not establish an aggregate process memory bound or a production CPU budget.

The corpus uses 61 fresh batches per target.
Each batch must exit successfully and report balanced allocations with zero final live bytes.
Native and ARM64 executables use heap sanitization.
Wasm enables the leak census without the native use-after-free detectors.
The ARM64 record uses QEMU on an x86-64 host.
It does not qualify native ARM hardware performance.

All three recorded campaigns pass 964 cases across 61 fresh batches each.
Each target accepts 142 files and rejects 822 files.
Every batch reports zero final live bytes.
Accepted pixel bytes and error classes agree across the three targets.
The separate existing 76 image TAP cases also pass natively and in Wasm with this compiler.

The recorded compiler reports `b54ed262ae03-dirty` after integration of upstream main `407ba9a0d3de11b4d76e123ec414815fb3a55bad`.
The collector was the only modified file during that build.
Compiler and stdlib sources did not change between that integration and recorded source commit `dce2906c7ef4170f763d9868d8ce9c0fb780ed10`.
Each record hashes all 162 workspace stdlib sources, including literate modules.
The raw hashes identify the exact compiler binary and test executable.
Full current-head GitHub CI remains a separate gate.

The record includes each case name, input hash, expected outcome, observed error, and accepted output hashes.
It also records compiler, executable, collector, source, stdlib, Python, Pillow, and reference-library hashes.
Wasm and ARM64 records include their runner hash and version.
The collector checks source and tool immutability before and after execution.
Input files must also remain unchanged.
On failure, the collector preserves the current batch and its case manifest beside the requested output record.

The raw records reside in `benchmarks/results/png-corpus-native.json`, `png-corpus-wasm.json`, and `png-corpus-arm64.json`.
They preserve observations from the compiler and reference versions inside each record.
Input hashes can change with a different Pillow or zlib implementation.
No wall-time, throughput, RSS, visual-quality, or performance-parity claim follows from these records.

## Sequential row campaign

Issue #13341 extends the same 964 inputs to the sequential row API.
Each accepted file must produce exact reference bytes through eager decode, a full row fold, and a middle row selection.
The selected range starts at half the image height and contains at most two rows.
Each rejected file must return the same codec error class through eager decode and the row API.

All three targets pass 964 inputs across 61 fresh batches each.
Each target accepts 142 inputs and rejects 822 inputs. All 183 batches report zero final live bytes.
Case outcomes and output hashes agree across native Linux, Wasm, and ARM64/QEMU.
The filtered frame remains eager and complete before the row consumer runs.

The source commit is `4de281eca`, and the compiler reports `2105e9e82250`.
The records hash the exact compiler, worker, collector, package sources, reference libraries, and all 163 workspace stdlib sources.
The complete 84 image TAP cases also pass on these three targets.
The native and Wasm scripts additionally pass their allocator and cache smoke checks.
The ARM64 run covers portable TAP cases rather than Linux process RSS workloads.

The new raw records reside in `benchmarks/results/png-rows-native.json`, `png-rows-wasm.json`, and `png-rows-arm64.json`.
The earlier `png-corpus` records retain their historical source and compiler hashes.
The campaign limits and qualification exclusions above apply to both sets of records.
Full current-head CI remains a separate gate.

## PNG provider campaign

Issue #13414 adds fresh decoder sessions to the graph provider API.
The same 964 inputs exercise the adapter after the sequential row refactor.
Each accepted file passes two identity nearest nodes before graph row and cropped tile output.
Legacy and fused execution must both match independent Pillow bytes.
The crop starts at the middle row and column and contains at most two rows and two columns.
Each negative input must preserve its eager codec error class through the provider.

The collector records the full graph and crop hashes for both APIs.
It retains outputs for comparison, outside the logical graph payload plan.
The filtered frame remains eager. These checks do not qualify an incremental inflater or a process memory bound.
The new raw records use the names `png-provider-native.json`, `png-provider-wasm.json`, and `png-provider-arm64.json`.
Earlier corpus and row records retain their historical observations and hashes.

All three provider campaigns pass 964 inputs across 61 fresh batches each.
Each target accepts 142 inputs and rejects 822 inputs. All 183 batches report zero final live bytes.
Case outcomes and pixel hashes agree exactly across the three targets.

The source commit is `20b4a7ae11311f0df811092f7b30cb2a977711f5`. The compiler reports `6964c5998912`.
The records hash all 163 workspace stdlib sources, package sources, the collector, reference libraries, compiler, and worker.
Wasm and ARM64 records also hash the runner. The collector verifies all hashes again after each campaign.

The complete 118 image TAP cases pass on native Linux, Wasm, and ARM64/QEMU with this compiler.
Full current-head CI remains a separate gate.

## Shared inflater regression

Issue #13428 factors Huffman table construction for eager and resumable DEFLATE output.
The PNG implementation continues to use the eager filtered frame.
The same 964 inputs qualify the shared change on native Linux, Wasm, and ARM64/QEMU.
Each target accepts 142 inputs and rejects 822 inputs across 61 fresh processes.
All 183 processes report balanced allocations and zero final live bytes.
All three targets produce identical sample records.

The new records use `benchmarks/results/png-inflate-native.json`, `png-inflate-wasm.json`, and `png-inflate-arm64.json`.
Source `eb2ab979dd9cbbe14a9905bf014ebdfcab5c6bce` uses clean compiler `eb2ab979dd9c`.
Its SHA-256 is `0639c3d5362211d38bd16f386037770fd91a6f71a64dd2669ea963c5b3e4b8c5`.
The records hash all 163 stdlib sources, packages, collector, tools, and reference libraries.
The collector verifies those hashes again after each campaign.
The ARM64 record identifies QEMU 10.0.13 and its binary hash.

Earlier corpus, row, and provider records preserve their historical hashes and observations.
The existing corpus limits and qualification exclusions apply to these regressions.
No incremental PNG API or production claim follows from this shared inflater change.

## Incremental PNG campaign

Issue #13459 adds an opt-in two-pass decoder that avoids retention of the complete filtered frame.
The first pass validates the whole stream before callbacks. The second pass reconstructs forward row prefixes.
The encoded input remains owned, and the extra pass costs decode work.
The eager decoder and its existing row/provider budgets remain unchanged.

The same 964 inputs now compare both APIs with the pinned Pillow reference.
Accepted cases check full rows, a middle selection, and legacy/fused graph rows and cropped tiles for both providers.
Negative cases require the same codec error class from every API.
All three targets pass 142 accepted images and 822 negative inputs across 183 fresh batches, with zero final live bytes.

The new records are `benchmarks/results/png-incremental-native.json`, `png-incremental-wasm.json`, and `png-incremental-arm64.json`.
They use source `a296f8a8fd690a4a10e068a4965a964e210dcf2d` and clean compiler `a296f8a8fd69`.
Each record checks all 163 workspace stdlib sources before and after execution.
Older records preserve their historical compiler and scope.
See [incremental PNG](incremental-png.md) for exact compiler hashes, logical costs, cancellation behavior, and exclusions.

## Reproduce

Use CPython 3.12 on Linux x86-64 for the pinned reference wheel.
Run these commands from the repository root:

```sh
python3 -m venv /tmp/png-reference
/tmp/png-reference/bin/python -m pip install --require-hashes -r fern-image/tests/requirements-reference.txt
PYTHON=/tmp/png-reference/bin/python FERN="$PWD/bin/fern" ./fern-image/scripts/test-png-corpus.sh native
PYTHON=/tmp/png-reference/bin/python FERN="$PWD/bin/fern" ./fern-image/scripts/test-png-corpus.sh wasm
QEMU_AARCH64=/path/to/qemu-aarch64 PYTHON=/tmp/png-reference/bin/python \
  FERN="$PWD/bin/fern" ./fern-image/scripts/test-png-corpus.sh arm64
```

Use the repository's pinned Wasmtime version for the Wasm command.
The scripts write fresh records below `fern-image/build/`.
The native and Wasm CI image jobs run the same campaigns and upload their records.
No missing dependency produces a skipped qualification.
The existing seven PNG TAP cases and the wider image suites remain separate checks.

### Matched libvips PNG workload

Run the collector with `--libvips-real-images` to compare the 32×32 NASA
portrait and the 160×48 ULC2 browser screenshot. Each source has a license,
provenance record and SHA-256 digest in `tests/fixtures`. Pillow and libvips
each encode the original RGB pixels. Both libraries decode those PNGs and
the PNGs re-encoded by Fern. The collector checks dimensions, channels and
every pixel, including Fern’s incremental rows and cropped tiles. The native
decoder accepts smaller advertised zlib windows and rejects back-references beyond the
advertised history, including when a filtered image spans many windows.

Use the sanitized worker built by `scripts/test-png-corpus.sh native` and
install pyvips in the reference Python environment. The following invocation
uses pyvips 3.2.0 and libvips 8.18.8. The result records both versions.
Run from `fern-image`.

```sh
python3 -m pip install pyvips==3.2.0 pyvips-binary==8.18.8
python3 tests/qualify_png.py build/png-corpus-native "$(command -v fern)" \
  build/png-libvips-native.json --libvips-real-images
```

# Audio codecs

Status: [reference] — Initial implementation, 2026-11-07.

The codecs use Fern code on every target. They need no C library, process, or platform codec at runtime.
The Opus packet API reuses the Fern CELT implementation.

| Format | Decode | Encode | Current scope |
| --- | --- | --- | --- |
| WAVE | Yes | Integer PCM | Integer PCM at 8/16/24/32 bits and IEEE float at 32/64 bits, one through eight channels. Ordinary and extensible subformats. |
| AIFF/AIFC | Yes | No | Signed integer PCM at 1 through 32 bits, NONE/twos/sowt, IEEE float at 32 or 64 bits, and G.711 A-law/mu-law. Exact frame ranges from byte views and seekable Readers. |
| AU | Yes | No | Big-endian signed integer PCM at 8/16/24/32 bits, IEEE float at 32 or 64 bits, and G.711 A-law/mu-law. Known and unknown data sizes. |
| FLAC | Yes | Fixed and LPC | Native FLAC, 4 through 32 bits, one through eight channels. All predictor types, Rice/Rice2, wasted bits, and stereo assignments. |
| QOA | Yes | Yes | Static files, signed 16-bit PCM, one through eight channels. Independent frame APIs also accept individual frames. |
| ULC2 | Yes | Yes | Example library under `examples/ulc`, with block APIs, transient windows, and VBR/CBR/ABR encoding. |
| Opus | Yes | Yes | SILK, hybrid, and CELT packets, multistream channel maps, loss concealment, and forward error correction. Ogg files decode at 48 kHz with gain and exact sample boundaries. The encoder takes 48 kHz mono or stereo, and writes SILK, hybrid, and CELT packets of 2.5 through 60 ms. |
| Ogg | Pages | No | Incremental pages and packets, checksums, interleaved streams, and chained streams. The Opus and Vorbis layers supply file playback. |
| MP3 | Yes | Partial | Indexed-bitrate and free-format MPEG-1/2/2.5 Layer III, mono/stereo, long/short/mixed blocks, bit reservoir, and recognized Xing/LAME gapless metadata. The encoder writes MPEG-1, MPEG-2 and MPEG-2.5 constant-bitrate long-block frames, with mid-side stereo and the bit reservoir, after an Info frame with gapless fields. |
| MP1 | Yes | No | Indexed-bitrate and free-format MPEG-1/2 Layer I raw streams, all six sample rates and four channel modes, with protected-frame CRC checks. |
| MP2 | Yes | No | Indexed-bitrate and free-format MPEG-1/2 Layer II at all six sample rates. Mono, stereo, dual channel, joint stereo, and protected frames. Raw frames and complete compatible streams. |
| AAC-LC | Yes | No | Raw access units and ADTS with or without CRC protection, 1024 samples per block, all 13 ADTS rates, and declared channel configurations 1 through 7. |
| MP4/M4A | AAC-LC, ALAC | No | Self-contained audio tracks, sample tables, decoder configuration, track selection, and edit-list trimming. Byte-view playback and indexed packet reads from seekable files. |
| Vorbis | Yes | No | Version one, one through eight channels, both floor types, all residue types, and standard block sizes. Incremental Ogg files and borrowed readers apply initial and final sample boundaries. |
| ALAC | Yes | No | Version zero, 16/20/24/32-bit integer PCM, one through eight channels, raw and compressed packets, and standard layouts. CAF and M4A supply file playback. Compressed stereo requires at most 32 predictor bits. |
| CAF | ALAC, PCM, float, G.711 | No | Version-one files, packet tables, bounded playback, exact sample seeks, and initial and final trim. Immutable byte views and seekable Readers. |
| WavPack | Yes | No | Native lossless blocks, 1 through 32 integer bits, exact IEEE float, and one through eight channels. Bounded byte-view, sequential source, and indexed file playback with exact seeks. APE and ID3v1 trailing tags. Hybrid, correction files, and DSD remain unsupported. |
| HE-AAC | v1, v2 | No | Spectral band replication at twice the core rate, and parametric stereo from a core of one channel. The decoder finds both in the fill elements of ADTS frames or raw access units, or an AudioSpecificConfig declares them. An MP4 track decodes when its AudioSpecificConfig declares each tool that it uses. Downsampled SBR and 960-sample SBR frames return `Unsupported`. |

QOA is Quite OK Audio, the audio counterpart of QOI.
It uses approximately 3.2 bits per sample plus frame headers.
The codec favors simple, fast decode over the compression efficiency of Opus.
It is lossy. FLAC and integer PCM WAVE preserve every sample.

The WavPack reader uses `std/audio/wavpack`.
Its sequential source reader uses `std/audio/wavpack/input`.
Its file index and exact source seeks use `std/audio/wavpack/file`.
Both source readers retain one encoded group and reusable PCM storage.
They validate group checksums before sample output and trailing tags before completion.
Its index retains metadata and byte offsets without an encoded input copy.

The reader reuses caller output and one packet scratch array.
Integer samples exclude padding in their source containers.
Raw float reads preserve every source bit, including signed zero and NaN payloads.
The `f32` convenience API follows [Fern's float contract](FLOAT-SEMANTICS.md) and can quiet signaling NaNs.

The frozen WavPack corpus checks 132 files against WavPack 5.8.1.
FFmpeg also agrees on 130 files.
FFmpeg differs on the two files with the newer integer extension optimization.
Fern matches WavPack on both files.
The [sequential file benchmarks](benchmarks/wavpack-source-2026-11-21/README.md) compare first-output latency and complete playback against WavPack 5.8.1. The [byte-view measurements](benchmarks/wavpack-decode-2026-11-09/README.md) cover repeated decode after setup.

The [ULC2 example library](../examples/ulc/README.md) has its own block API and WAV tools.
Its documentation includes reference checks and a separate performance report.

## Use

```fern
import "std/audio/pcm";
import "std/audio/flac";
import "std/audio/wav";

function convert(input: [u8]): Result[u8[], pcm.AudioError] {
  let limits = pcm.default_limits();
  let block = flac.decode(input, limits)?;
  return wav.encode(block.samples, block.format, limits);
}
```

`examples/audio-convert.fern` converts AAC-LC ADTS, M4A, MP3, WAVE, native FLAC, or QOA input to WAVE, FLAC, or QOA output.
Integer input retains its bit depth. QOA output from integer input requires 16-bit samples.
AAC and MP3 input use float PCM. The example quantizes them to 32-bit WAVE or 16-bit QOA.

The example does not preserve container tags or custom channel layout metadata.
It rejects AAC configurations 4 and 7 because its output API cannot describe those speaker maps.
The convenience example uses the default allocation limits. It does not implement a complete player.

```sh
fern -target x86-64-linux -o audio-convert examples/audio-convert.fern
./audio-convert wav input.flac output.wav
./audio-convert wav input.mp3 output.wav
./audio-convert wav input.m4a output.wav
./audio-convert wav input.aac output.wav
./audio-convert qoa input16.wav output.qoa
./audio-convert flac input24.wav output.flac
```

## Incremental AAC M4A reads

`std/audio/mp4/cursor` reads bounded native AAC presentation blocks from a borrowed seekable source.
It reuses packet windows, decoder state, and the same presentation plan as whole-track decode.
Each step performs at most one source operation or one packet decode.
The caller reuses float PCM storage, and each output declares its valid prefix.
Exact seeks replay overlap history. Silence and repeated or backward edits retain bounded frame storage.

## Lossless M4A playback

`std/audio/mp4/alac` indexes self-contained ALAC tracks and decodes exact integer PCM.
`mp4.decode_alac(input, limits)` supplies the same complete-file operation through the main MP4 module.
The result includes the source bit depth, sample rate, channel count, speaker mask, track identifier, and sample count.
The existing `mp4.decode` API continues to return AAC float PCM.

ALAC uses the same packet tables, clock conversion, edit planning, and encoded-input budgets as AAC.
The decoder reuses packet scratch and a PCM buffer. Normal edits trim samples. Empty edits insert silence.
Configuration limits bound the nominal ALAC frame length before scratch allocation.
The index retains metadata and offsets, without PCM or a copy of the input.

A retained index applies to the same immutable input bytes used during inspection.

The reference bank contains 44 files with Apple-verified packet PCM.
FFmpeg independently checks the supported packet cases after channel-order normalization.
The bank also covers short-packet sequences, exact edit trimming, fast-start files, version-one entries, wide offsets, and duplicate identical descriptions.
The manifest identifies cases outside the FFmpeg decoder's packet support.

Both the byte-view and seekable-file indexes accept ALAC packets from movie fragments on a continuous decode timeline.
Encryption, external references, configuration changes, and ALAC compressed stereo with 33 predictor bits are unsupported.
For packet playback from a seekable Reader, call `std/audio/mp4/file.inspect_alac`,
open the selected track with `index.stream`, and pass its packet number and an owned
PCM buffer to `read_alac_packet_into`. Each call reads only that packet under the
file, byte-window, and operation limits. The returned frame gives the valid sample
count as `frames * channels`. Packet numbers refer to media before presentation edits.
For edited seeks on the same immutable Reader, pass the file index to `file.alac_seek_index`, then call `file.read_alac_range_into` with a position and count in presentation frames. Index construction reads each packet into a bounded window to determine its exact decoded length. Later calls read only packets needed by the requested range.
For byte-view input, `seek_index` and `read_into` provide sample-accurate seeks on the edited presentation. The index locates the first requested edit and packet by binary search.

## Native FLAC encoding

`flac.encode(samples, format, limits)` emits a complete lossless FLAC stream.
`std/audio/flac/encoder` also supplies block settings, independent frames, and STREAMINFO construction.
The encoder supports every sample depth from 4 through 32, one through eight channels, and sample rates from 1 through 1,048,575 Hz.
It compares stereo assignments and uses constant, verbatim, fixed, or LPC predictors with Rice/Rice2 residual partitions.
It writes frame checksums, the total sample count, and the PCM MD5.

The default block size is 4096 frames. The encoded byte budget is `max_input_bytes`.
`encode_frame` bounds each block and accepts a fixed frame number or a variable sample position.
For incremental output, `encoder.writer` returns a `Writer` and a STREAMINFO block with no total count and no PCM MD5.
`push` takes PCM in chunks of whole frames. It appends the frames of each complete block to an output buffer.
The writer keeps less than one block of PCM between calls.
`finish` appends the final short block and returns the STREAMINFO block with the total count and PCM MD5.
To complete the stream, write that block over the first 42 bytes. A stream with the first STREAMINFO block also decodes.
`max_samples` bounds each chunk, and `max_input_bytes` bounds the complete stream.
The complete-stream API uses the same writer. It requires at least one frame.

The default `max_lpc_order` is zero and preserves fixed-only output.
An explicit order from 1 through 32 enables Welch-window autocorrelation and stable Levinson-Durbin analysis.
The encoder quantizes predictor coefficients to signed 15-bit integers, with nonnegative shifts through 15.
It computes every residual with exact wide integer arithmetic and retains every PCM bit.
Complete bit costs include coefficient metadata, warm-up samples, residual partitions, and wasted bits.
LPC cannot increase the output size relative to the fixed-only options for the same block settings.

LPC analysis uses bounded temporary arrays and can substantially increase CPU work.
The encoder shares folded-residual sums and widths across partition orders while preserving exact Rice costs.
The [partition planning measurements](benchmarks/flac-partition-tree-2026-11-21/README.md) compare fixed-only and LPC encoding against the prior planner and libFLAC.
For 33-bit stereo transforms, the coefficient sums fit within signed 64-bit arithmetic.
Residuals that exceed the permitted signed 32-bit range retain a fixed or verbatim fallback.
Further encoder work and matched performance qualification remain open in #14688 and #14515.
No compression, speed, or memory lead is claimed.

The frozen bank contains 81 bitstreams independently decoded by FFmpeg and libFLAC 1.5.0 with MD5 verification.
A separate exhaustive oracle checks 147 predictor, partition, Rice, escape-code, and wasted-bit cost minima.
Regenerate the banks with `scripts/gen-flac-encoder-vectors.py --encoder PATH` and `scripts/gen-flac-encoder-costs.py`.
The encoder executable comes from `scripts/audio-reference/flac-encode.fern`.

An additional bank contains 70 LPC streams with the same independent decode and MD5 checks.
It covers every sample depth, all eight channel counts, selected orders through 32, short blocks, and 33-bit stereo transforms.
Regenerate it with `scripts/gen-flac-lpc-vectors.py --encoder PATH`.
The reference executable accepts an optional final LPC order.

## PCM and memory

`std/audio/pcm.Format` declares the sample rate, channel count, and bit depth.
Integer samples are interleaved, signed, right-aligned `i32` values.
For example, a 24-bit sample retains its full signed 24-bit value.
A frame contains one sample per channel.

`pcm.quantize` converts normalized `f32` samples to the declared integer bit depth.
It clips to the integer range, rounds ties away from zero, and rejects non-finite values.
It does not add dither.

`pcm.Limits.max_samples` counts samples across all channels.
The default permits 1,048,576 output samples and 16 MiB of encoded input.

The encoders also use `max_input_bytes` as their encoded output budget.
The decoder checks output counts before allocation. FLAC also checks the cumulative count when STREAMINFO omits the total.
Limits bound output storage. They do not specify a peak RSS budget.

Use frame APIs for long tracks:

- `qoa.decode_frame_into` consumes a reusable `i32[]` output buffer. A frame needs at most `5120 * channels` entries.
- `flac.decode_frame_into` consumes a reusable output buffer. STREAMINFO supplies the maximum block size, at most 65,535 frames.
- `flac.decode_frame_with` also consumes and returns a `flac.Workspace` that holds the subframes. The workspace grows to the largest frame and is then reused.
- `mp3.Decoder.decode_frame_into` consumes a reusable `f32[]` buffer of at most 2304 required entries. The decoder retains bounded history between frames.
- Each result declares its valid frame count and consumed byte count. Buffer entries after the valid samples retain their previous values.
- QOA frame state permits independent decode and seek. FLAC frame decode uses the format from STREAMINFO.
- Without a workspace, FLAC allocates bounded channel scratch space for each frame. With one, a frame allocates only the boxes of its bit cursor (#18402). These APIs do not promise zero allocations.

The frame APIs need one complete encoded frame. They can return `Truncated` when a caller supplies an incomplete frame.
They do not own a file reader or retain encoded input between calls.
The WAVE range API borrows a complete WAVE byte view and decodes only the requested sample range.

QOA verifies static frame lengths, byte counts, format consistency, and total samples.
FLAC verifies CRC-8, CRC-16, sample bounds, frame sequence, and alignment bits.
Whole-stream FLAC decode verifies a supplied MD5. Individual frame calls cannot verify a complete stream digest.

## AIFF, AIFF-C, and AU

`std/audio/aiff.inspect` and `std/audio/au.inspect` return an opaque `std/audio/linear.Index`.
The index retains scalar format and range metadata. It retains no encoded input or PCM.
The caller must preserve the input bytes after inspection.
Frame ranges permit exact seeks without earlier decode.
Multichannel samples retain their stored order.

`read_integer_into` consumes reusable `i32[]` storage and preserves its suffix after the valid sample prefix.
Integer samples retain their declared right-aligned depth. G.711 expands to signed 16-bit PCM.
Float input returns `Unsupported` through integer APIs.

`read_float_into` consumes reusable `f64[]` storage and preserves finite float values without clipping.
It normalizes integer samples to their signed full scale.
Non-finite float input returns `Sample`.

`information` supplies the sample format and frame count.
Each read checks the selected frame range, input extent, output capacity, and sample budget.
Inspection permits tracks longer than the output budget because each range has its own limit.
AIFF inspection also checks a chunk budget, sound offsets, and integral 80-bit sample rates.
For block-aligned sound, the declared frames determine the playable extent.
AIFF-C also accepts unsigned 8-bit PCM with the four-byte tag `raw `. Its samples decode to integers from −128 through 127.

The 60 independent FFmpeg references cover every channel count from one through eight, byte order, partial sample bytes, and sample depths.
They include float values outside unity and every G.711 code word.
Tests compare all integer samples and normalized float bit patterns exactly.
Repeated frame ranges check suffix preservation and live buffer aliases.
The generator records the reference version and SHA-256 values for encoded bytes and both PCM representations.

```sh
python3 scripts/gen-linear-audio-vectors.py --check
```

For a seekable file, `std/audio/linear/file` provides `inspect_aiff` (including AIFC),
`inspect_au`, `inspect_caf`, and `inspect_wav`. These functions read the format headers
and skip over sample data and unknown chunks. Pass the index and the same borrowed
Reader to `read_integer_into` or `read_float_into` for an exact frame range.
The byte budget applies to the whole file at inspection and the requested range at playback.
An empty range leaves the file position unchanged. The caller closes the Reader.

`std/audio/caf/linear` supplies CAF integer PCM, IEEE float, and G.711 playback through the same linear index.
Integer PCM uses 8, 16, 24, or 32 bits in either byte order.
Float PCM uses 32 or 64 bits in either byte order.
Constant packet tables can declare initial and final trim without an extra PCM copy.
The opaque index contains only the playable range.
ALAC playback retains its packet API in the parent CAF module.

The 36 additional CAF references retain every integer sample and normalized float bit pattern.
They cover all eight channel counts, both byte orders, float values outside unity, every G.711 code word, and unknown data size.
The trim case compares the playable slice of independent FFmpeg PCM.
Seven CAF boundary groups check descriptions, signed table fields, trim, empty presentations, limits, float errors, and every-byte mutations.

`std/audio/wav.inspect_linear` supplies the same range APIs for integer and IEEE float WAVE.
It accepts ordinary and extensible float subformats at 32 and 64 bits.
The existing integer header, decode, range, and encoder APIs retain their contracts.
`wav.decode_float` decodes complete files to normalized `f64` PCM without integer quantization.
The index also exposes the encoded data offset and byte count.

Thirty additional WAVE references compare every sample and float bit pattern exactly.
They cover all eight channel counts, integer depths, both float widths, and canonical extensible channel masks.
Six boundary groups cover float payloads, live aliases, GUIDs, masks, prefixes, range limits, empty files, and mutations.

## ALAC

`std/audio/alac.create` reads a 24-byte configuration or its 48-byte form with an explicit channel layout.
`information` declares sample depth, frame capacity, and the WAVE speaker mask.
Packets decode independently and need no earlier packet history.
State retains two channel scratch arrays, or one array for mono.
Low sample bits remain in the borrowed input during prediction.

`decode_packet_into` consumes a reusable integer output buffer and preserves its suffix after the valid samples.
`packet_frames` reads the first audio-element header and checks the declared output budget without residual decode.
`decode_packet` allocates exactly the required sample prefix. Full decode checks every channel, the end marker, and padding.
Integer PCM retains its declared right-aligned bit depth. It uses no float conversion or quantization.

The 38 independent cases cover all eight channel layouts, sample depths, special predictor modes, low bits, and raw packets.
Apple's pinned ALAC decoder supplies exact PCM. FFmpeg supplies a second reference for its supported cases.
The reference adapters explicitly reorder surround channels to the documented WAVE speaker order.
Source provenance and licenses are in `licenses/alac/NOTICE.txt`.

A compressed stereo element with 32-bit samples and no shifted bytes returns `Unsupported`.
The stereo transform adds one bit, so its predictor needs 33 bits.
Apple's encoder always shifts 16 bits off 32-bit stereo, and so it never writes this case.
Apple's decoder and FFmpeg also do not decode it, so no reference defines its output.

`scripts/bench-alac` compares packet decode with Apple's pinned decoder on the same packets.
Its 20-bit stereo music and noise cases pack signed samples into the high 20 bits of each three-byte input word. Both decoders must reproduce the checksum of the original signed samples.
The [2026-11-25 report](benchmarks/alac-decode-2026-11-25/README.md) measures x86-64.
Fern takes 0.61–0.85 times the time of Apple's decoder on its six inputs.

The reference build verifies pinned Git blob hashes before compilation:

```sh
python3 scripts/build-alac-reference.py --source-dir /tmp/apple-alac --output /tmp/alac-reference
python3 scripts/gen-alac-vectors.py --apple-reference /tmp/alac-reference --check
```

Compressed stereo with 33 predictor bits returns `Unsupported`.
The two references do not decode this case, so no independent PCM can verify it.
FFmpeg refuses a packet with more than 32 bits.
Apple's decoder reads at most 32 residual bits.
Apple's encoder shifts two bytes from each 32-bit stereo sample, so it does not write this case.

The byte-view M4A decoder in `std/audio/mp4/alac` supports sample-accurate reads on the edited presentation timeline. Build a `seek_index` once from the file, then use `read_into` with the same file bytes and a caller-owned interleaved PCM buffer.
A seekable Reader supports packet playback and edited presentation reads, as "Lossless M4A playback" describes.
Native, WASI, and Android compilation checks do not establish physical Android performance or power use.

`std/audio/caf` supplies CAF playback and exact byte-view seeks for ALAC.
Inspection retains packet offsets, sizes, positions, and configuration. It retains no encoded bytes or PCM.
The logical packet arrays use sixteen bytes per packet and an eight-byte terminal position, before capacity and runtime overhead.
Each cursor step decodes at most one packet. Seeks reuse decoder storage and need no earlier packet.

CAF audio events retain the original packet buffer and declare the playable range with `start` and `frames`.
Both values count frames. This avoids an extra PCM buffer for initial and final trim.
The channel mask and WAVE channel order follow supported explicit CAF layouts.
The complete-file convenience method checks a cumulative PCM budget.

The index checks packet headers and extents. Reads validate the selected audio payloads.
The playable end respects partial ALAC packets when a CAF packet table describes nominal full-packet capacity.

`std/audio/caf/file` supplies bounded ALAC playback over a borrowed seekable source.
Its cooperative builder scans 64-bit chunk extents and skips unknown payloads without reads.
It shares metadata, layout, packet-header, and presentation checks with the byte-view API.
The builder retains scalar packet locations and sample positions, small metadata, and bounded byte windows.
It retains no complete encoded file or PCM.

The source index uses 20 logical bytes per packet and an eight-byte terminal position.
An `i32[]` element uses 4 bytes, so the payload also uses 20 bytes per packet before capacity and allocator overhead.
Each cursor reuses ALAC scratch and caller-owned PCM storage.
Audio events preserve the byte-view `start` and `frames` trim contract and output-buffer suffixes.
Each step performs at most one seek, one bounded read, or one packet operation.
The caller supplies the same immutable source and closes it after success or failure.

The file budget covers the complete source. The audio input budget applies to one packet.
The default source window holds at most 1 MiB, and the packet-table window normally holds 16 KiB.
Both windows can coexist during index construction.
Linear CAF Readers preserve stored channel order and check channel counts for layout tags, bitmaps, and explicit descriptions. The ALAC path supports its documented speaker layouts.

## Vorbis

`std/audio/vorbis.create` reads the identification and setup packets.
`std/audio/vorbis/headers` reads the separate comment packet and preserves its exact bytes.
The decoder checks version, framing, codebook completeness, setup references, and shared allocation budgets.
The single-entry codebook rule follows Vorbis Errata 20150226.

`Decoder.decode_packet` returns interleaved float PCM in WAVE speaker order.
The first packet primes overlap storage and returns zero frames.
Later packets produce one quarter of the sum of the previous and current block lengths.
Container code must use granule positions to trim initial and final PCM.

`std/audio/vorbisfile` decodes incremental Ogg files, including sequential chains and changes of rate or channel count.
It validates page checksums, sequence numbers, continuation flags, header placement, and granule progression.
The first nonfinal audio page can trim initial samples or establish a timestamp offset.
The final page can trim trailing samples. Positions count playable frames within each logical stream.

A sample event contains at most one packet of PCM. Complete-file PCM budgets belong to the caller.

`std/audio/vorbisfile/input` connects this decoder to a borrowed `Reader` or a byte-source callback.
Each cooperative step performs at most one source read and one decoder feed.
Pending events drain before another source read. Empty successful reads mean permanent EOF.
The caller retains and closes the reader. The adapter retains one bounded input chunk and codec state.

`std/audio/vorbisfile/seek` indexes an immutable byte view and returns exact PCM after a sample seek.
It retains packet locations and sample positions, with 32 logical bytes per packet before capacity and runtime overhead.
Seeks use binary search and one preceding packet for overlap. Seeks within a link reuse decoder configuration and scratch.

Each `step` performs at most one setup parse, one packet decode, or one link transition.
The index validates container structure, setup, mode headers, and sample boundaries. Reads validate the spectral payload.

Input bytes must remain unchanged after inspection. The default index permits 16 MiB and 1,048,576 packets across selected links.
For a seekable file, `std/audio/vorbisfile/file.inspect` indexes a borrowed Reader from byte zero. After positioning the cursor with `seek`, call `file.step` with the same immutable file. Each step loads the indexed header or packet range under the caller’s chunk and window limits. A range spanning several pages may require a larger window. The caller closes the Reader. On native x86-64 or ARM64 Linux, run `scripts/bench-vorbis-file` to measure a fresh open, index and complete decode of each pinned reference file. Its JSON records elapsed nanoseconds, allocation events, fresh heap bytes, process peak RSS in KiB, output counts and a PCM checksum for each trial. The [native benchmark results](benchmarks/vorbis-file-2026-11-21/README.md#verified-playback-on-native-x86-64-and-arm64) include seven trials per decoder and fixture on each architecture.

`decode_packet_into` consumes a reusable PCM buffer. Entries after the valid prefix retain their values.
`packet_frames` checks the mode and computes the required output frame count without decode.
Packet errors consume the decoder. `reset` clears overlap history and retains configuration and scratch storage.

Legal early residue endings preserve complete values and leave the remaining values zero.
An incomplete floor becomes unused. Packet type and mode fields must be complete.

The decoder supports blocks from 64 through 8,192 samples.
State retains at most 4,096 overlap entries per channel, plus bounded spectral, floor, and transform scratch.
Codebooks and Bark maps are prepared once. Packet syntax and classification arrays still allocate.
The API does not promise an allocation-free audio callback.

Independent float PCM fixtures use the public synthesis API from Xiph libvorbis 1.3.7.
They cover rate and channel changes between streams, quality settings, transients, and synthetic type-zero floors.
Complete-file fixtures use libvorbisfile's seekable public float API and include split headers, continued comments, both trim boundaries, timestamp offsets, and chains.
Separate transform fixtures use the defining cosine equation and whole-timeline overlap accumulation in binary64 C.
The native implementation derives from pinned Symphonia source under MPL-2.0.
See [the notice](../licenses/vorbis/NOTICE.txt) for attribution, reference scope, and license terms.

## AAC-LC

`std/audio/aac.decode` decodes a complete ADTS byte view to interleaved `f32` samples.
It checks cumulative input and output limits. A format change returns `Unsupported` in this whole-file API.

`std/audio/aac/config.inspect` reads an MPEG-4 AudioSpecificConfig.
Create a decoder with `aac.create`, then call `Decoder.decode_packet` for each raw access unit.
The packet API is suitable for a container demuxer that supplies complete access units.
`std/audio/mp4` supplies complete-view MP4/M4A demux and playback.

`Decoder.decode_adts` reads one complete ADTS frame at a byte offset.
It supports one through four raw data blocks and both MPEG identifiers.
A configuration change resets overlap state before decode.
Both packet methods have an `_into` form that consumes a reusable PCM buffer.
The valid sample prefix has `frames * channels` entries. The remaining buffer entries retain their values.

Decoder state retains channel overlap, window shapes, element tags, and a noise seed.
Each coupling channel keeps its window shape. An independent coupling channel also keeps its own overlap and transform storage.
The transform scratch uses 5,184 float entries. Channel overlap uses 1,024 entries per channel.
Channel syntax and spectral arrays still allocate during decode. The API does not promise an allocation-free audio callback.

Output uses WAVE speaker order for the declared AAC configuration.
Configuration 7 places its extra front pair after the back pair.
Some encoders use configuration 7 for a side pair instead. ADTS cannot distinguish these interpretations.
An application must retain layout knowledge from its source when it needs an exact speaker map.

The decoder supports long and grouped short windows, sine and Kaiser-Bessel windows, all spectral codebooks, escapes, and pulse data.
It also supports mid-side stereo, intensity stereo, noise substitution, and temporal noise shaping.
Packet errors consume the decoder. The caller can create a new one from its retained configuration.
`Decoder.reset` clears overlap and noise state while retaining transform storage.

HE-AAC v1 adds spectral band replication (SBR) to an AAC-LC core. `std/audio/aac/sbr` decodes it.
The decoder detects SBR from its first fill element, or from object type 5 or an SBR sync extension in the AudioSpecificConfig.
From then on, each raw data block gives 2048 samples per channel at twice the core rate, and `Frame.sample_rate` gives that rate.
The QMF banks are the direct complex sums of ISO/IEC 14496-3, 4.6.18.4, with no FFT. Each channel takes about 700,000 multiply-adds per frame.
The encoders on the build hosts do not write SBR, so `scripts/gen-aac-sbr-vectors.py` writes SBR payloads into FFmpeg AAC-LC streams.
FFmpeg decodes the streams to give the reference PCM.
The decoded samples are within 0.002 of the reference, with an RMS difference below 0.0001.
The filter banks sum in a different order from FFmpeg, and the inverse filter of the high band amplifies that rounding.
The decoder checks the CRC of a protected SBR payload. A mismatch returns `Checksum`.

HE-AAC v2 adds parametric stereo to HE-AAC v1. `std/audio/aac/ps` makes two channels from the QMF samples of one.
It decodes 10, 20 and 34 bands of intensity and coherence, each mixing mode, and the phase parameters.
The decoder detects parametric stereo from its first header, or from object type 29 or a sync extension in the AudioSpecificConfig.

From then on, each raw data block gives two channels, and `Frame.channels` gives that count.
`aac.decode` returns `Unsupported` when the rate or the channel count changes after the first frame. The frame API gives each frame.
Parametric stereo over a core of two channels returns `Header`.

`scripts/gen-aac-ps-vectors.py` writes the parameters into the same streams, and FFmpeg decodes the reference PCM.
Samples with no phase parameters are within 0.00005 of the reference.
Samples with phase parameters are within 0.002, because FFmpeg does not follow the standard for the phases of a few low subbands.

An HE-AAC track in an MP4 file decodes when its AudioSpecificConfig declares SBR, and parametric stereo if it is present.
`tests/stdlib/mp4_sbr_test.fern` checks both forms of each declaration.
The decoder applies coupling channel elements, dependent and independent, at the end of each raw data block.
No common encoder writes them. `scripts/gen-aac-cce-vectors.py` puts them into FFmpeg streams, and FFmpeg decodes the reference PCM.
A raw access unit can hold 960 samples per channel when its AudioSpecificConfig sets `frameLengthFlag`.
The inverse transform of that frame is a 15-point DFT for each block, then radix-2 stages.
FFmpeg decodes FFmpeg-encoded access units as 960-sample frames to give the reference PCM (`scripts/gen-aac-960-vectors.py`).
An MP4 track of 960-sample frames decodes and seeks when each packet lasts 960 ticks of a clock at the sample rate (`scripts/gen-mp4-960-vectors.py`).
The decoder accepts a program configuration element in a raw data block when it describes the declared layout and its element tags.

Channel configuration 0 takes its layout from a program configuration element.
The AudioSpecificConfig holds it, or the first raw data block of an ADTS stream holds it.
Each element of the layout must have one WAVE speaker position, and output is in WAVE speaker order.
The front section can hold one single channel and two pairs, and the side section can hold one pair.
The first front pair is front left and right. The second is front left and right of centre, as in configuration 7.
The back section can hold one pair and one single channel, and the LFE section can hold one channel.
Another layout returns `Unsupported`.
The elements of a raw data block match the layout by kind and tag, in any order.

Protected ADTS frames verify the header CRC and the CRC of each raw data block. A mismatch returns `Checksum`.
FDK AAC writes the protected test frames and their CRCs (`scripts/gen-aac-crc-vectors.py`).
FFmpeg writes the test streams of configuration 0 and decodes them (`scripts/gen-aac-pce-vectors.py`).

The AAC implementation derives from pinned Symphonia source under MPL-2.0.
See [the notice](../licenses/aac/NOTICE.txt) for attribution, source revision, and license scope.

## MP4 and M4A

`std/audio/mp4.inspect` indexes self-contained AAC tracks from a complete byte view.
The index retains configuration, packet ranges, packet times, and edit lists. It retains no encoded media bytes.

`Track.specific_configs` keeps the unchanged AudioSpecificConfig bytes of each sample description, in the order of `configurations`.
A platform decoder can use these bytes as its codec-specific data. They keep extensions, such as an SBR sync extension.

Use the same immutable file bytes when calling `decode_track` with a retained index.
Track numbers select entries in the audio-track array. Track identifiers preserve the container identifiers.

`mp4.decode` selects the first enabled audio track. `mp4.decode_track` selects an explicit audio track.
Both call the native AAC-LC packet decoder. The packet API also lets callers supply their own encoded-frame reader.
Packet offsets use signed 64-bit counts. The complete-view API still needs the encoded file in memory during inspection and decode.

The parser supports ordinary and extended box lengths, parent-to-end boxes, and metadata before or after media data.
It reads fixed and per-sample `stsz` sizes, all three `stz2` widths, `stco`, `co64`, `stsc`, and `stts`.
Each packet must fit within a declared `mdat` payload.
Sample descriptions must identify self-contained `mp4a` data and a bounded MPEG-4 decoder configuration.
QuickTime version-one sample headers and a `wave` wrapper for `esds` are also accepted.

Movie and media clocks retain their distinct units.
Normal-rate edit lists remove encoder delay and final padding. Empty edits produce silence, and repeated edits reuse the requested media range.
Cumulative clock conversion prevents a rounding error at each edit from changing the total track length.
Decode allocates the final presentation buffer and one reusable AAC frame buffer.
It does not allocate a second full-track PCM buffer before trimming.

Limits bound input bytes, boxes, tracks, packet records, sample descriptions, edits, and output samples.
The packet-record budget applies across all audio tracks.
Defaults permit 65,536 boxes, 32 tracks, 1,048,576 packet records, 64 descriptions per track, and 64 edits per track.
The audio limits also bound each decoded AAC frame and the complete presentation output.

AAC tracks can also use movie fragments with explicit or movie-fragment-relative data offsets.
Encryption, external data references, other audio codecs, format-changing descriptions, and nonzero composition offsets return `Unsupported`.
For a seekable AAC file, use `std/audio/mp4/file.inspect(reader, limits)` to index the metadata, then pass the index and track number to `std/audio/mp4/cursor.create`.
Call `cursor.seek(position)` with a presentation frame offset and pass the same reader to `cursor.step_into` to read PCM. Keep the reader open while stepping the cursor.
Decode timeline gaps and nonzero composition offsets remain open under [#14518](https://github.com/JakeChampion/lang/issues/14518).

Eighteen independent fixtures compare complete trimmed PCM with FFmpeg at an absolute tolerance of 0.000001.
They cover fast-start files, multiple audio tracks, a video track, compact sizes, extended boxes, and 64-bit chunk offsets.
The reference generator uses the independently reported container duration to exclude final codec padding from FFmpeg output.
Boundary tests cover incomplete prefixes, malformed tables, media ranges, budgets, track selection, and edit-clock rounding.
They also check 64-bit packet ranges beyond eight GiB without allocating a large file.

## MP2

`std/audio/mp2` decodes indexed and free-format MPEG-1 and MPEG-2 Layer II frames to interleaved float PCM.
It supports all six sample rates and all four channel modes.
Protected frames validate the MPEG CRC over the header, allocation fields, and scale-factor selection.
`decode_frame_into` reuses caller-owned PCM storage and preserves the unused suffix on success.
Each frame contains 1,152 PCM frames per channel.

The decoder retains 960 float values for synthesis history and two format fields.
Frame scratch does not remain in decoder state.
Header, budget, and output-size errors preserve history.
Payload and checksum errors reset history.
A rate or channel-count change also resets history.

`decode_raw` accepts consecutive frames with one sample rate and channel count.
It applies a cumulative output budget.
Frame APIs require a header at the supplied byte offset.
`decode` and `seek_index` accept leading ID3v2 tags and trailing APE or ID3v1 tags.
MPEG-2.5 remains outside this module.

Free-format Layer I and II frames use the bounded discovery of `std/audio/mp3/framing`.
A fresh free-format frame needs a compatible header after it, or a second complete frame at the input end.
The decoder keeps the unpadded extent, so later frames need no lookahead.
A Layer I extent must be a whole number of four-byte slots.
Free-format MPEG-1 Layer II uses the allocation tables for 192 kbit/s per channel, as ISO 11172-3 Table B.2 specifies.

The free-format fixtures include five synthetic Layer I streams and seven libtwolame Layer II streams without a bitrate index.
The Layer I streams cover all four channel modes and all four joint-stereo bounds.
The Layer II streams cover all four channel modes, including a protected stream that switches from joint stereo to stereo.
Fern output matches pinned scalar minimp3 bit for bit.
The generator also checks that each Layer II stream decodes in minimp3 to the same PCM as its indexed original.

`std/audio/mp1.decode_raw` decodes consecutive indexed-bitrate or free-format Layer I frames. The MPEG-1 and MPEG-2 fixtures cover mono, stereo, dual channel and all four joint-stereo boundaries. Each fixture mixes protected and unprotected frames and compares the complete interleaved output with pinned scalar minimp3. The incremental Layer I API accepts one frame at a time with a reusable PCM buffer and preserves its synthesis history on input or buffer errors. `std/audio/mp1.decode` and `seek_index` accept the same tags as Layer II. The Layer I API does not apply de-emphasis filtering. A boundary test covers each reserved header field, and it checks that each defined emphasis value leaves the PCM unchanged.

For sequential Layer I and II playback, construct a bounded reader with `std/audio/mpeg/input.layer1` or `layer2`. Call `next` with a borrowed Reader and a reusable PCM buffer until it returns `None`. Both codecs also expose `seek_index` over a byte view. Its `read_into` method reconstructs synthesis history before the requested sample and writes the requested range.

The independent reference bank contains 66 streams from FFmpeg and TwoLAME.
It covers tones, transients, deterministic noise, silence, all rates and channel modes, and 24 protected streams.
Fern output matches pinned scalar minimp3 bit for bit.
The generator also compares every stream with the FFmpeg float decoder and enables CRC checks.
The FFmpeg input uses a WAVE wrapper with unchanged MPEG payload bytes.
This wrapper avoids raw-demux rejection of valid short streams with channel-mode changes.
The four corpus shards also flip eight seeded bits in each stream.
A mutated frame or stream must decode to finite PCM in its declared limits, or return an error.
After the mutations, the same decoder and workspace decode each clean stream to the reference PCM.

```sh
python3 scripts/gen-mp2-tables.py --source /path/to/minimp3.h --check
python3 scripts/gen-mp2-vectors.py --minimp3 /path/to/minimp3.h --check
python3 scripts/gen-mpeg12-freeformat-vectors.py --minimp3 /path/to/minimp3.h --check
```

Native Linux tests include strict IR checks, sanitizers, and balanced allocation counts.
WASI executes the same corpus and boundary tests.
Android ARM64 shared libraries compile successfully.
Native ARM64 CI verified the allocation reductions and measured the combined workspace and synthesis changes. Device latency and power measurements remain open.
These checks do not establish a speed or quality lead over other codecs.

The [MP2 measurements](benchmarks/mp2-2026-11-09/README.md) retain seven-trial CPU comparisons, state probes, and all target results.
Frame scratch reuse reduces decode time by 8.5 to 10.7 percent and allocation counts by 30 to 43 percent.
The [scratch measurements](benchmarks/mp2-scratch-2026-11-09/README.md) retain the paired trials and unchanged decoder-state probes.
That checksum-inclusive campaign measured 3.08 to 3.52 times the decode time of SIMD minimp3. The [same-library workspace comparison](benchmarks/mp2-workspace-2026-11-21/README.md) measures frame allocations, idle decoder memory, and decode time separately from complete PCM export.

A Layer II frame seeds the synthesis history one time, not three times.
The decoder scales each band in four-lane groups and divides grouped samples by a reciprocal multiplication.
The measurements below are callgrind instruction counts on x86-64, with identical PCM bytes.
A 48 kHz stereo stream at 192 kbit/s uses 21% fewer instructions.
A 32 kHz mono stream at 96 kbit/s uses 25% fewer instructions.

The paired window loop also decreases the MP3 instruction count by 2.7% on a 48 kHz stereo stream.
These counts do not include a new comparison with minimp3.

## MP3

`std/audio/mp3` provides native Layer III decode with normalized float output.
Samples can exceed the device range. Apply gain or `pcm.quantize` at the conversion boundary.
The decoder supports indexed bitrates and free-format Layer III in MPEG-1, MPEG-2, and MPEG-2.5 streams. Free-format discovery uses repeated compatible headers or two complete frames at physical EOF. After discovery, the decoder retains the unpadded frame length for subsequent frames.

`decode_raw` retains all coded samples and codec delay.
`decode` skips a Xing or Info metadata frame and applies recognized LAME delay and padding.
`inspect_track` exposes those boundaries. It skips ID3v2.2 through ID3v2.4, ID3v1, and bounded trailing APE tags.
The module does not expose tag contents. `std/audio/mp3/seek` supplies a separate seek index.

Zero-padding stream-copy tags are valid. Adjusted padding has a minimum of zero.

The whole-file APIs require a constant output format.
`decode` validates the frame chain and raw sample budget before output allocation.
`decode_raw` checks cumulative limits at each frame boundary.
The raw budget includes samples that gapless metadata will remove.

The frame API accepts a complete frame at a known byte offset.
It reports the sample rate, channel count, and consumed byte count.
A sample-rate or MPEG-version change resets state. Channel-mode changes retain state.

A result with `needs_history` consumes the frame and retains reservoir data but supplies zero valid PCM frames.
Use that result for decoder warmup after a seek. A decode error resets decoder state.

Decoder history contains at most 511 reservoir bytes, 576 overlap floats, and 960 synthesis floats.
MPEG-1 shares synthesis scratch across both granules in a frame. The decoder keeps that scratch, the spectrum and the transform array between frames. The [synthesis comparison](benchmarks/mp3-synthesis-2026-11-21/README.md) records the allocation savings and peak memory cost.
Frame decode still allocates bounded scratch arrays. It is not an allocation-free audio callback.
The frame API does not scan damaged input for synchronization.

## Native MP3 encoding

`std/audio/mp3/encoder` encodes normalized `f32` PCM as MPEG Layer III frames at a constant bitrate, with one or two channels.
At 32000, 44100 and 48000 Hz it writes MPEG-1 frames at the bitrates from 32 to 320 kbit/s.
At 16000, 22050 and 24000 Hz it writes MPEG-2 frames of one granule at the bitrates from 8 to 160 kbit/s.
At 8000, 11025 and 12000 Hz it writes MPEG-2.5 frames, with the frame layout and the bitrates of MPEG-2.
An MPEG-2 or MPEG-2.5 frame has no scalefactor bits and a reservoir of at most 255 bytes.
At a low bitrate the Info frame takes the smallest larger bitrate that holds the LAME tag.
`encode` codes a complete input. `encoder` creates bounded state, and `push` appends each complete frame to an output buffer.
The state keeps less than one frame of PCM. `finish` codes the remaining PCM and the silence that flushes the codec delay.
The state also keeps each coded frame until the main data of the next frames fills its bytes. This is less than one frame of main data.

The encoder uses the ISO 11172-3 analysis filterbank and the long-block MDCT.
The window comes from public-domain PDMP3 through `scripts/gen-mp3-window.py`.
The Huffman codes come from the decoder trees of `std/audio/mp3/tables`, so the encoder and the decoder share one source.
For each granule, a binary search selects the smallest global gain whose code fits the granule's bits.
The table and region selection compares the exact bit cost of each region split.
The encoder uses the bit reservoir. The main data of a frame starts in the bytes that earlier frames did not use, up to 511 bytes before the frame.
Silent and simple frames thus give their bytes to the frames after them.

This is a first encoder with a limited scope:

- No psychoacoustic model, scalefactors, or short blocks. The quantization noise follows the spectrum, and a transient can spread before its attack.
- No intensity stereo. A stereo frame uses mid-side stereo when that halves the product of the two channel energies. Otherwise it uses left and right.
- No ID3 tag.

The stream starts with an Info frame. Its LAME tag gives the encoder delay (`encoder.DELAY`, 1057 samples) and the final padding.
`std/audio/mp3.decode` and FFmpeg then give exactly the input samples.
`decode_raw` decodes the Info frame as one frame of silence, 1152 or 576 samples, before the delay.
`tag` gives the Info frame of a streamed encode after `finish`. The tag also holds the frame count, the byte count, and the CRC-16 of the audio frames.

`tests/stdlib/mp3_encoder_test.fern` decodes each supported rate with `std/audio/mp3`.
It checks the frame headers, the frame sizes, the signal-to-noise ratio of two tones, and the bit counts of the Huffman plan.
`scripts/check-mp3-encoder-interop` decodes the same streams and two mid-side streams with FFmpeg 6.1. Both decoders give each input sample and no other, and they agree to better than 120 dB.

On x86-64, 30 seconds of 44.1 kHz stereo at 128 kbit/s encode in 1.3 s.
FFmpeg 6.1 takes 0.5 s with libmp3lame and 0.24 s with libshine for the same input.
No quality or speed lead is claimed. The remaining encoder work is in #14688.

## Sequential MP3 input

`std/audio/mp3/input` accepts a borrowed `Reader` or a bounded source callback.
It decodes a track without retaining all encoded bytes or decoded samples.
The caller closes the reader after success or failure.

`step` performs at most one source read or one frame decode.
`next` continues until `Begin`, `Samples`, `End`, or completion.
Sample events identify their playable position after recognized Xing/LAME delay and padding.

Input limits bound the encoded window and individual frames.
The metadata budget covers skipped ID3 payloads and trailing tags.
The reader retains at most 192 metadata bytes for trailing ID3v1 and APE validation.
An APE payload that starts with complete MP3 frames needs a Xing frame count on non-seekable input.

Empty source reads mean permanent EOF. I/O errors retain their own error category.
Checksums, declared counts, and trailing metadata can fail after earlier PCM events.
`End` confirms complete validation. Completion performs no further source reads.

The tests use all 16 reference tracks with three input chunk sizes.
They also cover large metadata, one-byte reads, gapless output, limits, and late I/O failures.
The independent interpreter smoke uses the pinned scalar minimp3 PCM fixture.
Native and WASI file tests verify caller ownership of the open reader.

## Sequential FLAC input

`std/audio/flac/input` accepts a borrowed `Reader` or bounded source callback.
It emits positioned integer PCM without retaining the complete track.
The default encoded window is 4 MiB. Source reads use at most 16 KiB.
PCM and encoded frame limits apply to each frame. Metadata has a separate cumulative budget.

Each `step` performs at most one source read or frame decode attempt.
Short reads increase the decode threshold geometrically.
The reader checks fixed and variable frame sequences, sample counts, and frame checksums.
It computes the STREAMINFO MD5 incrementally when the stream supplies one.

`End` confirms complete validation at physical EOF.
A late MD5 mismatch or source error can follow earlier PCM events.
The caller retains and closes the source on success or failure.
Unknown sample counts and large metadata do not require complete-track storage.

## Indexed MP3 and FLAC playback

`std/audio/mp3/seek` and `std/audio/flac/seek` build bounded frame indexes.
Each cursor returns at most one codec frame of PCM per `next` call.
The output declares its playable position and frame count.
The caller supplies the same immutable encoded input view to each call.
These APIs do not perform file I/O.

MP3 index construction scans frame headers without decoding PCM.
The cursor applies recognized Xing/LAME delay and padding once.
A seek restores up to 511 bytes of reservoir history before two complete frames warm the overlap and synthesis filters.
FLAC index construction decodes frames to verify checksums, lengths, and sequence, without retaining their PCM.
FLAC seeks use a binary search of sample positions and need no codec history.

The logical MP3 index stores four bytes per audio frame.
The logical FLAC index stores twelve bytes per frame.
Array capacity, headers, and allocator overhead add to those counts.
Input and index limits bound separate storage. The sample limit applies to each decoded frame.
FLAC index construction needs an output budget for the STREAMINFO maximum block size.

Tests compare repeated forward and backward seeks with slices of complete reference-qualified decode.
They cover frame interiors, boundaries, the exact track end, MP3 gapless metadata, and fixed and variable FLAC blocks.
Every compiled sample matches exactly.
The independent MP3 interpreter smoke uses a float slice from hash-pinned scalar minimp3.
Regenerate it with `scripts/gen-mp3-seek-smoke.py`.

## Indexed MP3 files

`std/audio/mp3/file` builds a validated index from a bounded seekable source.
It retains a logical 16-byte entry for each audio frame, plus array and allocator overhead.
Each entry supplies a 64-bit file offset, an encoded byte count, and a reservoir payload count.
Index construction decodes one frame at a time without retaining complete input or PCM.

Tail inspection uses at most 160 final bytes and an optional 32-byte APE header.
It excludes trailing tags before audio decode, even when their payload begins with complete MP3 frames.
The metadata limit covers leading and trailing tags together.

Playback restores reservoir history and warms two complete frames before output.
Recognized Xing/LAME delay and padding apply once.
Each cooperative step performs at most one seek, bounded source read, or frame decode.
The caller supplies the same immutable file and preserves its position during pending reads.

## Indexed FLAC files

`std/audio/flac/file` builds an index through a bounded seekable source.
Index construction decodes each frame and verifies the complete-stream MD5 when supplied.
It retains offsets and sample positions, without retaining encoded input or PCM.
The logical index uses 24 bytes per frame. Capacity and allocator overhead add to this count.

Playback seeks directly to one indexed frame and reads only its encoded range.
File offsets and track positions use 64-bit counts.
Each cooperative step performs at most one seek, source read, or frame decode.
Index construction also has a cooperative step API.

The caller owns the reader and supplies the same immutable file for all calls.
Do not reposition it during a pending window read.
An end-of-track seek completes without source operations.
The shared `std/audio/file` helper reads bounded windows, including ranges beyond 32-bit offsets.

## Ogg

`std/audio/ogg` reads bounded pages and packets from partial input.
Each `Decoder.feed` call returns the next decoder, the consumed byte count, and an optional completed page.
Call it again with the unconsumed bytes. Call `finish` after the final input.
An error requires a new decoder.

The reader checks capture bytes, version, flags, checksums, stream sequences, and continuation flags.
It tracks byte offsets and signed granule positions.
It supports packets across pages, interleaved logical streams, and sequential chains.
Its limits bound active streams, individual packets, and aggregate incomplete packet storage.
The page buffer holds at most 65,307 bytes. A page returns at most 255 completed packets.

The reference corpus uses unmodified libogg revision `be05b13e98b048f0b5a0f5fa8ce514d56db5f822`.
It contains 56 pages and 48 packets, with 471,404 encoded bytes across five cases.
The tests compare page fields, every packet checksum, packet lengths, and first-byte and first-page offsets.
Each case runs with complete input and partial input. Small pages also run one byte at a time.
Separate tests cover malformed headers, truncation, sequence errors, continuation errors, integer overflow, and storage limits.

Regenerate the corpus and the checksum table with these commands:

```sh
python3 scripts/gen-ogg-vectors.py
python3 scripts/gen-ogg-tables.py
```

The reference generator needs cc and CMake. It verifies the pinned archive hash before the build.
Normal tests need no libogg library or network access.

`std/audio/opusfile/headers` reads Opus identification packets and bounded comment packets.
It accepts channel mapping families 0, 1, and 255, with explicit stream and channel counts.
Comments retain raw bytes and binary suffix data. Field lookup ignores ASCII case.
The reference corpus checks 514 identification headers and 2,295 comment packets against pinned libopusfile.
Private channel mappings and the 255-channel bound have separate RFC checks.

`std/opus/packet.parse_delimited` reads one stream from a multistream packet.
It returns a normal Opus packet and the consumed byte count.
Its 1,896 reference cases compare boundaries, frame lengths, padding, and packet bytes with pinned libopus.

```sh
python3 scripts/gen-opus-headers-vectors.py
python3 scripts/gen-opus-delimited-vectors.py
```

## Ogg Opus files

`std/audio/opusfile` decodes complete files from incremental input.
It emits identification, comment, sample, and end events.
It selects the first Opus logical stream, then accepts subsequent chains, including changes in channel count.
Other interleaved streams remain subject to Ogg validation and storage limits.

Call `feed` with the unconsumed input until it is consumed.
Events can consume zero bytes. After the last input, drain events with `feed([])` until no event remains, then call `finish`.
An error requires a new decoder.

Output uses interleaved float samples at 48 kHz and the declared channel map.
The file decoder applies header gain, pre-skip, initial granule offsets, and final sample trimming.
The input sample rate remains metadata. Output can exceed the device sample range.
Each sample event reports its playable position and absolute granule timestamp.
Each end event reports the playable frame count for that logical stream.

The decoder retains one page of completed packets, bounded partial packets, and codec state.
A packet can span pages. Each sample event contains at most one packet of decoded output.
The default limits allow eight coded streams, 46,080 raw output samples per packet, and 1 MiB per encoded packet.
Separate limits bound comments, active Ogg streams, partial packet storage, and the number of logical links.
Output limits include samples that pre-skip or final trimming removes.

The complete-file corpus compares 139,814 float samples across ten files and twelve logical links with pinned libopusfile.
It covers mono through eight-channel surround, positive and negative gain, large comment packets, continued audio packets, and changing chain formats.
It also covers initial granule offsets, several packets per page, a single audio page, and a track with zero playable frames.
Each case runs with complete and partial input. Sample differences must not exceed 0.000001.

Separate tests check malformed pages, truncation, limits, pending output, and signed 64-bit timing boundaries.
An independent complete file checks the self-host interpreter.

Regenerate the file corpus with `scripts/gen-opus-file-vectors.py`.
The generator verifies pinned libopusfile, libopus, and libogg archive hashes.
Normal tests need no reference library or network access.
The bounded byte-source adapter supplies sequential file reads.

### Bounded Opus byte sources

`std/audio/opusfile/input` connects the incremental file decoder to a byte source.
It retains one input chunk, bounded container state, and codec state.
It does not retain the complete encoded track or collect PCM output.
The chunk size accepts one byte through 1 MiB.

`create(file_limits, chunk_size)` creates the input state.
`step(reader)` borrows a Fern `Reader` and returns the next state and one read event.
`step_with(callback)` supports custom byte sources with the same bounded read contract.
A callback returns at most the requested bytes. An empty successful read means permanent end of input.

I/O errors remain distinct from codec errors through `ReadIo` and `ReadAudio`.

Each step performs at most one source read and one decoder feed.
Pending output drains before another source read, including audio that a completed page queues without an immediate event.
`Pending` gives control to the application between steps. `Output` contains a file event.
`Finished` confirms complete validation at physical end of input.
Subsequent calls return the end without another source read.

`next(reader)` and `next_with(callback)` continue through pending steps until an event or the end.
Source reads can block. A source needs appropriate deadlines when the application requires bounded latency.
The caller retains and closes the reader, including after a decode error.
An application cancels further work when it discards the input state. This releases its buffers.

The adapter supplies sequential reads. Indexed file seeks remain separate work.

Tests compare the complete independent file corpus through short source reads.
They check read counts, backpressure, EOF validation, source-size violations, and late I/O errors.
The interpreter smoke suite compares independent PCM through one-byte reads and the `next_with` API.
Real-file tests check both APIs, exact PCM, reader ownership, truncated files, and missing files on native and WASI targets.

### Indexed Opus seeks

`inspect_seek` validates the complete immutable encoded input and builds an index without PCM decode.
For a file-backed source, `inspect_seek_with(size, read, limits)` builds the index
from short reads at absolute byte offsets.
Each packet contributes three 32-bit location fields, a 64-bit sample position,
a 32-bit duration and a 32-bit end offset. That totals 28 logical bytes per
packet, before spare array capacity and per-link metadata.
The default limits allow 16 MiB of encoded input and 1,048,576 packets.
The file, codec, comment, link, and per-packet output limits also apply before decode.

`seek_reader(index)` consumes the index and creates a cursor.
`seek(link, position)` selects a playable frame and resets codec state.
It uses at least 80 ms of preroll when that history exists.
The preroll limit accepts 80 ms through ten seconds at 48 kHz.
Finite preroll can produce different PCM from a decode that starts at the beginning.
This is also true for libopusfile.

`seek_exact(link, position)` replays the full history of the selected link.
Its PCM matches a complete decode, with no retained PCM or decoder checkpoints.
Its decode cost increases with the target position.
Both methods accept the end position and continue into subsequent links on the next read.
Output preserves gain, pre-skip, final sample boundaries, absolute timestamps, and channel maps.

`step(input)` decodes at most one packet or advances one link.
It returns `SeekPending`, `SeekSamples`, or `SeekEnd` with the next cursor.
This API lets an application cancel or apply backpressure between packet decodes.
`next(input)` continues until samples or the end.
The input view must contain the same unchanged bytes that created the index.
Each sample result contains at most one packet of PCM.
For windowed playback, `cursor.want()` gives the offset and byte count for the
next step. Pass a view covering that range and its absolute starting offset to
`step_view`. A zero count lets the cursor advance without reading the file.

For a seekable Reader, `std/audio/opusfile/file.inspect` builds the index from
byte zero. After `seek` or `seek_exact`, call `file.step` with the same Reader
and the desired chunk and window limits. The caller closes the Reader.

The seek corpus compares 90 cold seeks and 760,044 float samples with independent libopusfile output.
Separate exact seeks compare full-history PCM at the same 0.000001 tolerance.
Tests cover repeated forward and backward seeks, chains, gain, trimming, continued packets, zero output, and invalid limits or positions.
Packet extraction also matches the sequential Ogg decoder.
The interpreter smoke corpus retains independent PCM checks for both seek policies.

Regenerate the seek corpus with `scripts/gen-opus-seek-vectors.py`.
The generator verifies all three reference archive hashes and checks the complete-file fixtures before it freezes seek results.

### Seeking and track boundaries in Tune

Tune uses one 48 kHz timeline for a chained Opus file. Its duration is the sum
of the playable frames of all links. A seek selects the link that contains the
requested frame, including when playback has already reached the end. A mix of
mono and stereo links plays in stereo, with each mono sample sent to both
channels. The engine accepts one or two channels. An Ogg decode step can
produce no samples while working through preroll.

The Tune engine regression concatenates 48,000 mono frames and 6,000 stereo
frames. It checks both copies of every mono sample, all 108,000 output samples,
and the 3,375 stereo frames remaining after a seek to frame 50,625. The same
suite checks an 8,000-frame Opus pre-skip against the FFmpeg output length.

The following measurements are maxima across the checked-in file-seek fixtures.
For MP3 and FLAC, the window measurement is the greatest length of
`builder.decoder.buffer.bytes` observed after an indexing step. For Opus it
is the largest encoded packet window requested by `SeekCursor.want()` during
the source-backed seek tests. Index payload is the number of entries in the
completed index multiplied by the logical entry sizes documented above.
Buffer and index maxima may come from different files. Decoder state, spare
array capacity and allocator metadata are additional costs.

| Native x86-64 suite | Largest index (entries) | Index payload (bytes) | Largest observed encoded window (bytes) |
|---|---:|---:|---:|
| `mp3_file_test.fern` | 20 | 320 | 4,096 |
| `flac_file_test.fern` | 3 | 72 | 3,559 |
| `opus_seek_test.fern` | 18 | 504 | 65,569 |

## Opus and Android

`std/opus` provides stateful SILK, hybrid, and CELT packet decode, plus CELT packet encode.
The packet API handles multi-frame packets and padding.
The decoder accepts all five Opus output rates and mono or stereo output.
`decode_lost` conceals missing packets. `decode_fec` recovers a preceding packet when the next packet contains redundancy.
Decode that next packet normally after the FEC call.

`std/opus/multistream` combines coupled and mono streams with explicit channel maps.
It supports repeated channels, silent channels, and decoded channels that the output omits.
Its limits bound input bytes, stream count, and output samples.

The `decode_into`, `decode_lost_into`, and `decode_fec_into` methods consume reusable output buffers.
Each result declares the valid frame count. Entries after the valid samples retain their values.
Codec scratch space still allocates within bounded limits.

The multistream corpus compares 972,000 float samples across 605 steps with pinned libopus.
It covers all five output rates, mono through eight-channel surround, custom maps, loss, FEC, and reset.
Every final entropy range matches. Sample differences must not exceed 0.000001.
An independent six-step subset also checks the self-host interpreter.
Regenerate both corpora with `scripts/gen-opus-multistream-vectors.py`.

The encoder follows libopus 1.5.2 at complexity 5, without its signal analysis.
`std/opus/packet_encoder` selects the mode, the bandwidth, and the coded channels.
`std/opus/silk_encoder` codes SILK packets, and `std/opus/celt_encoder` codes CELT frames.
An unmodified scalar build gives the reference packets, without the optional float approximations.
The packet corpus has ten streams of 20 packets with synthetic voice.
Each stream changes its bitrate, duration, and loss after five packets.
Every packet and every final range is the same as that of libopus.
The test also decodes each packet and compares the final range of the decoder.

The encoder differs from libopus in three cases, which `std/opus/packet_encoder` describes.

Its transform tables, rotation angle, and stereo-energy epsilon stay separate from the current decoder reference.
A scalar C helper gives the checksums of the encoder-frame, signal, rate, and band-analysis traces.
The default MDCT and VQ kernel tests continue to check the current reference.
The additional encoder table data contains 7,240 logical bytes, before array and allocator overhead.

Regenerate the encoder tables and trace fixtures with these commands:

```sh
python3 scripts/gen-opus-encoder-modes.py
python3 scripts/gen-opus-encoder-vectors.py
```

`std/opus/silk/math` supplies fixed-point arithmetic. `std/opus/silk/predict` reconstructs stable prediction filters.
`std/opus/silk/entropy` decodes frame parameters. `std/opus/silk/core` reconstructs integer PCM for one coded channel.

The entropy and predictor tables come from pinned Pion Opus sources.
`std/opus/silk` decodes internal-rate packets, including stereo and redundant frames.
`std/opus/silk/resample` converts one channel to each Opus output rate and retains the reference input delay.
`std/opus/silk/output` combines internal-rate packets, persistent resamplers, and output channel conversion.
`silk.decode_lost` and `output.decode_lost` retain fixed-point concealment and comfort noise state across missing packets.
The public Opus facade combines these modules with CELT and retains state through codec mode transitions.

SILK reads implicit zero bits at the end of the entropy stream, as the reference decoder requires.
Payload truncation is not always detectable. The container or transport must supply the encoded frame boundaries.

The reference tests cover signed arithmetic boundaries, division, saturation, filter stability, and spectral frequency spacing.
They compare exact integer results with Pion Opus revision `e7b8aa55508cfd30a968dbc695d4272a8e04f2f2`.
The prediction corpus includes 64 narrowband and wideband filters and nine separate stability cases.
Regenerate the tables and vectors with a clone of that revision:

```sh
make selfhost-cli
python3 scripts/gen-silk-tables.py --source-dir /path/to/pion-opus/internal/silk
python3 scripts/gen-silk-math-vectors.py --source-dir /path/to/pion-opus/internal/silk
python3 scripts/gen-silk-predict-vectors.py --source-dir /path/to/pion-opus
python3 scripts/gen-silk-frame-vectors.py --source-dir /path/to/pion-opus
python3 scripts/gen-silk-packet-vectors.py --source-dir /path/to/pion-opus
python3 scripts/gen-silk-resample-vectors.py --source-dir /path/to/pion-opus
python3 scripts/gen-silk-output-vectors.py --source-dir /path/to/pion-opus
python3 scripts/gen-silk-output-vectors.py --source-dir /path/to/pion-opus --loss
# Requires cc, CMake, and the pinned archive or network access.
python3 scripts/gen-silk-loss-vectors.py
```

The table and arithmetic generators verify source hashes. The prediction generator reads the pinned Git objects.
The generated test vectors need no Go runtime or network access when tests run.
The frame corpus compares all decoded parameters, final range, and PCM with 36 sequential Pion reference frames.
It covers all three internal sample rates, both frame durations, and changes in predictor history.
A separate frame matches the pinned libopus parameters and PCM exactly.

The packet corpus compares final range and complete PCM for 24 sequential packets with the pinned Pion reference.
It covers stereo, redundant frames, 10/20/40/60 ms packets, channel conversion, and internal-rate changes.

The resampler corpus checks all 15 rate pairs with saturation, impulses, ramps, noise, and continuous delay history.
Each case compares a checksum of all output samples and explicit boundary samples.
A separate libopus frame verifies the input delay.

The complete output path matches PCM checksums, boundary samples, and final range for 150 received libopus packets.
These are prefixes before packet loss from 50 review-corpus cases, with all output rates and mono/stereo channels.
The complete playback corpus separately checks packet loss recovery and mode transitions.

The loss path matches PCM checksums, boundary samples, and entropy range for all 600 steps of those 50 cases.
The cases include loss bursts, recovery, comfort noise, output-rate conversion, and internal-rate changes.
A separate 54-step corpus uses an unmodified C decoder with an observation-only resampler wrapper.
It covers startup loss, 10/20 ms duration changes, stereo changes, and mediumband excitation history.
The generator verifies the pinned libopus archive before it builds the reference.

The public decoder corpus compares 212,220 float samples across 290 steps with pinned libopus.
It checks all output rates, both channel counts, codec modes, transitions, loss, FEC, and final entropy ranges.
The maximum permitted absolute sample difference is 0.000001.
Separate kernel traces match complete CELT, MDCT, vector quantization, and band results bit for bit.
Regenerate these corpora with `scripts/gen-opus-playback-vectors.py` and `scripts/gen-opus-kernel-vectors.py`.

The public decoder passes all 12 streams of the RFC 8251 test vector archive.
Every packet gives the final entropy range of the stream.
At 48 kHz stereo, the quality of `opus_compare` is 99.8% or more for each stream.
RFC 8251 corrected hybrid folding. Thus the original RFC 6716 references of streams 05, 06 and 12 do not agree with a current decoder.
libopus 1.5.2 fails those three original references with the same error.

`scripts/check-opus-rfc-vectors` repeats the check. It downloads the vectors and the libopus source, and it verifies their hashes.
Use `--all` to check the five output rates in mono and stereo.

```sh
make selfhost-cli
scripts/check-opus-rfc-vectors
```

`std/opus` does not read Ogg containers, apply pre-skip or gain, or trim the final packet.
`std/audio/opusfile` applies those rules to `.opus` files.

Opus samples use interleaved `f32` values.
The encoder accepts finite values between -1 and 1.
Decoder output can exceed that interval. A device conversion must apply clipping.
The encoder has a delay of 120 samples at 48 kHz for `LowDelay`, and 312 samples for `Voice` and `Audio`.
A container must account for the delay and final padding.

Before the codec layers, the encoder removes DC with a 3 Hz filter. `Voice` uses a higher cutoff that follows the pitch.

`scripts/bench-opus` compares 48 kHz mono voice at 24 kbit/s with the system libopus.
The [2026-12-27 report](benchmarks/opus-2026-12-27/README.md) measures speech encode at 2.3 times the libopus time, and speech decode at 3.0 times.
Its 500 speech packets are the same as the libopus packets.
With CELT only, encode takes 4.2 times and decode takes 6.2 times the libopus time.

These modules compile for `arm64-android`, as shared libraries.
The tests verify that build. They do not measure an Android device or its audio callback.
`std/android/audio` plays mono and stereo, signed 16-bit samples stored in `i32` values.
Its `Buffered` stream takes the samples through the data callback of the device, and `write` gives the number of samples that it took.
`disconnected` tells that the device of a stream went away, and `Buffered.reopen` moves the sound to the new device.
`examples/android/tune` is a player on this stream: it moves in a track and follows the change of the device.

## Verification

```sh
# Requires the pinned wasmtime and WASI adapter from scripts/toolchain-env.
scripts/test-audio

# Requires libopus. Compares every sample of 24 packets with the system decoder.
scripts/check-audio-interop

# Requires cc, FFmpeg, and network access to pinned reference sources.
scripts/check-mp3-interop --iso
python3 scripts/gen-mp3-vectors.py
scripts/bench-mp3

# Requires cc and libopus. Compares Opus voice encode and decode with libopus.
scripts/bench-opus

# Requires FFmpeg. Decodes native MP3 encoder output with FFmpeg and std/audio/mp3.
scripts/check-mp3-encoder-interop

# Offline table checks use the exact pinned source file.
python3 scripts/gen-mp3-tables.py --check --source /path/to/minimp3.h
python3 scripts/gen-mp3-window.py --check --source /path/to/pdmp3.c
python3 -m unittest discover -s scripts -p test_gen_mp3_tables.py

# AAC reference packets and complete decoded PCM use FFmpeg.
python3 scripts/gen-aac-vectors.py --check
# AAC transforms use an independent C double-precision equation.
python3 scripts/gen-aac-kernel-vectors.py --check
python3 scripts/gen-aac-tables.py --check
python3 scripts/gen-mp4-vectors.py --check

# Requires cc, FFmpeg, and network access to the pinned QOA source.
python3 scripts/gen-audio-fixtures.py

# Requires cc and network access to the pinned QOA source.
scripts/bench-audio
```

The checked-in vectors need no external decoder during normal tests.
The generator independently verifies its synthetic FLAC vectors with FFmpeg.
It also produces FLAC vectors through FFmpeg and QOA vectors through the pinned C reference.
The QOA tests seek backwards through stereo and six-channel frames and compare every interleaved sample with the checked whole-file decode.
The vectors cover frame boundaries, signed extrema, predictor orders, residual methods, and stereo reconstruction.
The suites also cover truncated input, invalid headers, checksums, forbidden subframes, and allocation limits.
The standard compiler differential suite includes the audio, Opus, MP3, and AAC test programs.

The AAC tests compare every decoded sample with frozen FFmpeg PCM at an absolute tolerance of 0.000001.
The 44 fixtures cover all 13 ADTS rates, seven channel configurations, silence, transients, intensity stereo, and noise substitution.
Directly written syntax fixtures cover all 11 spectral codebooks, escape values through 8,191, pulse data, and eight TNS combinations.
An independent C double-precision oracle checks both inverse-transform sizes and all window sequences and shapes.
The Huffman tests check all 1,362 pinned raw codewords and their incomplete byte prefixes.
Boundary tests check raw packets, multi-block ADTS, reset, buffer reuse, truncated input, invalid syntax, and resource limits.

A separate test checks the correlated-PNS same-vector rule from ISO/IEC 14496-3 section 4.6.13.3.
FDK AAC v2.0.3 independently confirms equal, nonzero channels for that directly written packet.
Its source pin is `716f4394641d53f0d79c9ddac3fa93b03a49f278`.
The helper is `scripts/audio-reference/aac-pns.cpp`. It links FDK AAC only as a reference tool.

PNS permits different random generators. This check compares the channel relationship, not random sample phase.

FFmpeg 7.1.5 generates independent channels for that correlated packet.
Its PCM is therefore unsuitable as the oracle for this particular same-vector test.

These tests establish the measured AAC-LC scope. They do not establish complete AAC conformance or performance leadership.

The initial local checks also decoded 36 WAVE files and 54 FFmpeg FLAC files with exact PCM equality.
Nine additional QOA files matched the C encoder byte for byte.
The native sanitizer reported zero live bytes after both suites.
The audio, Opus, and MP3 suites passed under WASI and built as ARM64 Android shared libraries.

System libopus 1.5.2 decoded the 24 interoperability packets with a maximum absolute difference of 0.00005078.
The largest RMS difference was 0.00001836.
This comparison uses a tolerance. It is not a claim of bit-exact output or complete Opus conformance.
The CELT tests retain their separate libopus reference checks.

The MP3 suite has 16 golden vectors from a pinned scalar minimp3 reference.
They cover all nine sample rates, bit reservoir history, mixed blocks, intensity stereo, gapless output, stream-copy tags, and protected frames.
An additional 8 kHz mixed-block vector compares every sample with FFmpeg.
It verifies scalefactor and Huffman region boundaries independently of the scalar reference.
The tests also cover metadata, private bits, buffer reuse, malformed input, and reservoir warmup.
The table generator tests verify the implicit zero padding of C array rows.

`scripts/check-mp3-interop --iso` checks 90 generated files and 14 pinned conformance streams.
All 90 files match scalar minimp3 float output bit for bit, including gapless output.
Their FFmpeg comparison has a maximum absolute sample difference of 0.00000238.
The script also checks 36 files with distinct Huffman tables across switched regions.
They cover all nine sample rates and long, short, and mixed transitions against FFmpeg.

The 14 conformance streams also match scalar minimp3 float output bit for bit.
Integer conversion differs from the supplied ISO PCM by at most one integer step.
Each stream exceeds the 96 dB PSNR criterion. The lowest measured result is 109.81 dB.

Some ISO PCM files omit the final encoded frame. The test compares every supplied reference sample.
The complete output still has a separate scalar reference check.

FFmpeg differs from the ISO reference on two MPEG-2 intensity-stereo vectors.
Those cases use the ISO PCM reference as their quality oracle.
These tests establish the measured conformance scope. They do not establish complete support for every MP3 file.

## Performance baseline

`scripts/bench-audio` compares QOA frame decode with the pinned C reference.
Both decoders write each frame into one reusable buffer. The timed region excludes the process start and the file read.
The script measures silence, impulse, speech, music, and noise inputs, and records time, allocations per frame, and peak RSS.
It also records the percentiles of the time for each frame decode, in a second pass after the throughput region.

The [2026-11-26 report](benchmarks/qoa-decode-2026-11-26/README.md) measures 2.12 to 2.40 times the C time on x86-64.
The [2026-11-27 report](benchmarks/qoa-frame-latency-2026-11-27/README.md) measures 1.8 to 2.8 times the C time for one frame at the 99th percentile.
The [multichannel measurements](benchmarks/qoa-multichannel-2026-11-28/README.md) compare complete stereo, six-channel and eight-channel music against the same C decoder.

`scripts/bench-aac` compares AAC-LC ADTS frame decode with the libavcodec AAC decoder.
It decodes the same five signals, encoded by FFmpeg, and stops if one sample differs by more than 1e-5.
Two more inputs add spectral band replication and parametric stereo.
The [2026-12-27 report](benchmarks/aac-replication-2026-12-27/README.md) measures 8 to 17 times the libavcodec time for AAC-LC on x86-64, and 18 to 28 times for HE-AAC.

The MP3 benchmark uses a one-second, 48 kHz stereo track and normalized float output.
Each process decodes the complete track 100 times. Five trials alternate implementation order.
The C builds use `cc -O3 -ffp-contract=off` and the pinned minimp3 source.

| MP3 decoder | Median elapsed time |
| --- | ---: |
| Fern with four-lane DCT and synthesis | 0.7134 s |
| C with explicit SIMD disabled | 0.1063 s |
| C with SIMD enabled | 0.07454 s |

The first scalar Fern implementation took 1.374 s on this workload.
The vector kernels reduce that time by approximately 48 percent and retain the scalar reference PCM bits.

That result takes approximately 6.7 times the scalar C time and 9.6 times the SIMD C time.

Use `scripts/bench-mp3` to reproduce the comparison. Its report records the input and compiler SHA-256 values.
These timings include allocation and process startup. They are local baselines, not Android device measurements.

These measurements do not establish the best speed, memory use, or perceptual quality.
The performance goal requires improvements against measured reference implementations.
Quality comparisons also require speech and music corpora, listening tests, and equal bitrate and latency settings.
Android qualification requires device measurements of decode time, allocations, battery use, and underruns.

`tests/android/audio/emulator_check.py` runs the Android playback harness and writes `run.json`.
For each stream, the record has the device format, the device ID, timestamps and underruns.
For a `Stream` or a `Music` stream, it also has the frames that the stream did not play yet.
For each Buffered stream, it also has the calls of the data callback and the largest frames of one call.
It also has the largest time between two calls, which the callback measures with `CLOCK_MONOTONIC`.
The last Buffered stream plays QOA blocks that the app decodes on the device.

For this stream, the record has the decode time of each block as a count, p50, p95 and maximum.
It also has the allocations of the first decode and the largest count of one later decode.
QOA frame decode does not promise zero allocations, so the check records this count and does not judge it.

The check requires each field in the correct form. It does not judge the values, because emulator time measurements are not device evidence.

### Device runs of sustained playback

`tests/android/audio/README.md` is the procedure for a phone. One command plays decoded sound for ten minutes or more.
It records the underruns, the decode time, the allocations, the battery, the temperature and the power that Android estimates for the app.
The command prints the row of the run. Add it to this table, and keep `run.json` of the run with the report that uses it.

| Date | Phone (SoC) | Android, patch | Commit | Seconds | Underruns | Decode p95 / max (µs) | Allocations for each decode | Largest callback gap (ms) | Battery level (%) | App power (mAh) | Battery temperature (°C), start to max | Largest thermal status |
|---|---|---|---|---|---|---|---|---|---|---|---|---|

No run is recorded yet. The stream of the run is QOA. Runs with the other codecs, and a comparison with a reference player, are not done.

#### Runs of the app with a screen

`sustained_screen.fern` plays the same stream for three minutes or less and shows the result. It has no battery or thermal reading.
These runs do not fill the table above.

| Date | Phone (SoC) | Android | Seconds | Underruns | Blocks | Longest decode (ms) | Allocations for each decode | Largest callback gap (ms) | Device changes | New streams |
|---|---|---|---|---|---|---|---|---|---|---|
| 2026-12-16 | OnePlus Open (CPH2551), Snapdragon 8 Gen 2 | API 37, ColorOS 17.0 | 120 | 0 | 5853 | 2.5 | 0 | 570.0 | Not recorded | 0 |
| 2026-12-16 | OnePlus Open (CPH2551), Snapdragon 8 Gen 2 | API 37, ColorOS 17.0 | 180 | 0 | 8949 | 4.6 | 0 | 405.3 | 2 to 957 at 5 s, 957 to 2 at 37 s | 0 |

In the two runs the person connected Bluetooth earphones and removed them again. Android moved the stream with no disconnect, and the sound continued on each device.
The largest callback gap of each run is more than the 100 ms limit of the procedure, with no underrun. The runs do not show if the gap is at the start of the stream or at a change of the device.
The two runs were of builds before this file was in the repository. Those builds had the same playback code, and the second one also opened a new stream after two seconds with no callback, which did not occur.

The [2026-11-18 report](benchmarks/audio-decode-2026-11-18/README.md) records fresh measurements after compact arrays and compiler ownership fixes.
MP2 workspace reuse reduces frame allocations by 31–34% on the tested streams.
The combined MP2 changes reduce decode time by 7–13% locally and 7–12% on native ARM64.

The [MP3 long-block report](benchmarks/audio-decode-2026-11-18/MP3-LONG-BLOCKS.md) isolates another SIMD change with no temporary transform arrays.
It reduces decode time by 21–26% locally, with 4–10% fewer allocations.
Native ARM64 measures 18–26% less time for the combined MP3 changes against main.
These results preserve exact scalar-reference PCM and do not establish world-leading performance.

## Remaining codec work

Each line names the issue that owns the work.

- MPEG Layers I and II: decoder CPU performance ([#14689](https://github.com/JakeChampion/lang/issues/14689)).
- MP3: damaged-stream synchronization and more tag formats. No issue owns this work.
- AAC: downsampled SBR and 960-sample SBR frames. No issue owns this work.
- MP4/M4A: decode timeline gaps, composition offsets, and further codecs ([#14518](https://github.com/JakeChampion/lang/issues/14518)).
- ALAC: native ARM64 and Android measurements, and ARM64 Android qualification ([#14685](https://github.com/JakeChampion/lang/issues/14685)).
- Encoders: AAC and Vorbis have no encoder. The MP3 encoder has no psychoacoustic model, scalefactors, short blocks, or intensity stereo. The Opus encoder is partial, and further FLAC encoder work remains ([#14688](https://github.com/JakeChampion/lang/issues/14688)).
- Conformance: independent corpora and malformed-stream qualification for each decoder ([#14520](https://github.com/JakeChampion/lang/issues/14520)).
- Performance: reference baselines ([#14515](https://github.com/JakeChampion/lang/issues/14515)) and the measured CPU and allocation gaps ([#14516](https://github.com/JakeChampion/lang/issues/14516), [#16437](https://github.com/JakeChampion/lang/issues/16437)).
- Android: the playback and measurement harness, with physical-device memory, power, thermal, and sustained-playback measurements ([#14514](https://github.com/JakeChampion/lang/issues/14514)).

Additional formats need their own reference vectors and benchmarks before the support matrix changes.
No metadata inspector or unsupported-format placeholder counts as a codec implementation.

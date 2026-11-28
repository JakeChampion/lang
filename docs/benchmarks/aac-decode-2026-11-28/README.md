# AAC-LC decode measurements, 2026-11-28

This report compares the native AAC-LC decoder with the libavcodec AAC decoder.
It is the first AAC baseline for [#14515](https://github.com/JakeChampion/lang/issues/14515).
Fern takes 25 to 54 times the libavcodec time on the five inputs.
The result does not establish ARM64 or Android performance.

## Method

`scripts/bench-aac` makes the five signals of `scripts/bench-audio` at 48 kHz, with 262,144 frames each.
The FFmpeg native AAC encoder writes each signal as AAC-LC ADTS.
It uses 96 kbit/s for mono and 128 kbit/s for stereo.
Each file has 257 ADTS frames, because the encoder adds a delay of 1,024 samples.
Both decoders read the same file.

`scripts/audio-reference/aac_bench.c` drives libavcodec 60.31.102 from FFmpeg 6.1.1.
It sends each ADTS frame as one packet and receives planar `f32` samples.
`bench/audio/aac_decode.fern` calls `Decoder.decode_adts_into` with one reusable buffer.

Each trial decodes every frame 16 times after four warmup passes.
The timed region excludes the process start, the file read, and the decoder setup.
A second pass after the timed region records the time of each frame decode.
Each value is the median of seven trials, in alternate order, on one pinned CPU.

Before the trials, a fresh decoder on each side decodes the file once and writes its PCM.
The script stops if one sample differs by more than 1e-5.

```sh
scripts/bench-aac --cpu 0 --trials 7 --rounds 16 --output x86-64.json
```

The host is an x86-64 Intel Xeon at 2.10 GHz, shared with other work.
Fern uses `-O` and the stage0 compiler of `bootstrap/stage0.lock`, `84426d4a`.
The C reference uses `cc -O2`.
The JSON file holds every trial, the input hashes, the source hashes, and the binary hashes.

## Results

Times are nanoseconds per decoded sample. The ratio is Fern time divided by C time in the same run.

| Input | Channels | ADTS bytes | Fern | C | Fern / C | Fern allocations per frame | Largest difference |
|---|---:|---:|---:|---:|---:|---:|---:|
| silence | 2 | 3,375 | 98.4 | 1.81 | 54.4 | 23 | 0 |
| impulse | 2 | 30,438 | 99.3 | 2.03 | 49.0 | 110 | 6.0e-8 |
| speech | 1 | 67,639 | 125.4 | 4.96 | 25.3 | 362 | 1.8e-7 |
| music | 2 | 89,313 | 129.9 | 3.78 | 34.4 | 436 | 1.8e-7 |
| noise | 2 | 89,104 | 123.2 | 3.99 | 30.9 | 459 | 4.8e-7 |

The 99th percentile of one frame decode, in microseconds:

| Input | Fern | C |
|---|---:|---:|
| silence | 308.8 | 4.3 |
| impulse | 322.0 | 10.0 |
| speech | 200.0 | 9.8 |
| music | 371.0 | 21.1 |
| noise | 338.9 | 21.6 |

The peak RSS of Fern is 572 to 660 KiB. The peak RSS of libavcodec is 19,900 to 19,988 KiB.
The Fern binary is static. The C binary links libavcodec and its dependencies dynamically, which accounts for most of its peak.

The free list supplies all Fern allocations, so the fresh heap bytes in the timed region are zero.
The allocation count increases with the spectral content of the input.
The decoder documentation says that channel syntax and spectral arrays allocate during decode.

## Analysis

Silence costs Fern 98.4 ns for each sample, and noise costs 123.2 ns.
Thus most of the Fern time is a fixed cost for each frame, not the spectral decode.
The filter bank and the overlap run for each channel of each frame, whatever the content.
libavcodec spends 1.81 ns for each sample on silence.
The work to decrease these costs belongs to [#14516](https://github.com/JakeChampion/lang/issues/14516).

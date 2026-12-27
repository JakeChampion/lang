# AAC-LC and HE-AAC decode measurements, 2026-12-27

This report compares the native AAC decoder with the libavcodec AAC decoder.
It is the first report with spectral band replication (`he-aac`) and parametric stereo (`he-aac-v2`).
Fern takes 8 to 17 times the libavcodec time on the AAC-LC inputs, and 18 to 28 times on the HE-AAC inputs.
The result does not establish ARM64 or Android performance.

## Method

The [first AAC report](../aac-decode-2026-11-28/README.md) gives the method and the five AAC-LC signals.
Each HE-AAC input adds SBR payloads to an FFmpeg AAC-LC stream at 22.05 kHz, for output at 44.1 kHz.
`he-aac` has a core of two channels.
`he-aac-v2` has a core of one channel and 20 parameter bands, and both decoders make two channels from it.
The generators of the test vectors write the payloads from a seeded source.

The script stops if one AAC-LC sample differs by more than 1e-5, or one HE-AAC sample by more than 0.002.
The high band of SBR amplifies the rounding of the filter banks.

```sh
FERN=bin/fern scripts/bench-aac --cpu 0 --trials 7 --rounds 16 --output x86-64.json
```

The host is an x86-64 Intel Xeon at 2.30 GHz, shared with other work.
Fern uses `-O`. The C reference uses `cc -O2` and libavcodec from FFmpeg 6.1.1.
The JSON file holds every trial, the input hashes, the source hashes, and the binary hashes.

## Results

Times are nanoseconds per decoded sample. The ratio is Fern time divided by C time in the same run.

| Input | Channels | ADTS bytes | Fern | C | Fern / C | Fern allocations per frame | Largest difference |
|---|---:|---:|---:|---:|---:|---:|---:|
| silence | 2 | 3,375 | 21.5 | 1.23 | 17.5 | 23 | 0 |
| impulse | 2 | 30,438 | 21.7 | 1.76 | 12.4 | 28 | 6.0e-08 |
| speech | 1 | 67,639 | 33.3 | 4.26 | 7.8 | 24 | 1.8e-07 |
| music | 2 | 89,313 | 29.5 | 3.42 | 8.6 | 43 | 1.8e-07 |
| noise | 2 | 89,104 | 30.2 | 3.31 | 9.1 | 43 | 4.8e-07 |
| he-aac | 2 | 78,742 | 220.6 | 7.83 | 28.2 | 116 | 6.8e-04 |
| he-aac-v2 | 2 | 48,184 | 211.1 | 11.88 | 17.8 | 82 | 1.7e-03 |

The 99th percentile of one frame decode, in microseconds, and the peak RSS of the process through the timed decode, in KiB:

| Input | Fern | C | Fern RSS | C RSS |
|---|---:|---:|---:|---:|
| silence | 71.5 | 3.4 | 700 | 19,784 |
| impulse | 67.0 | 8.5 | 736 | 19,792 |
| speech | 52.4 | 7.1 | 724 | 19,836 |
| music | 81.0 | 10.9 | 792 | 19,844 |
| noise | 82.7 | 9.4 | 792 | 19,872 |
| he-aac | 1001.3 | 49.8 | 1,224 | 20,100 |
| he-aac-v2 | 1440.6 | 72.0 | 1,236 | 20,208 |

An HE-AAC frame lasts 46.4 ms, so Fern decodes both inputs at approximately 50 times real time.
The Fern binary is static. The C binary links libavcodec dynamically, which accounts for most of its peak.

## Analysis

The QMF banks of SBR are direct sums, and libavcodec uses a fast transform.
The banks run for each slot of each channel, whatever the content.
The work to decrease these costs belongs to [#14516](https://github.com/JakeChampion/lang/issues/14516).

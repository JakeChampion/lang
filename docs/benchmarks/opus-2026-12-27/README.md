# Opus voice measurements, 2026-12-27

For speech, `std/opus` encodes 2.3 times slower than libopus 1.4 on this x86-64 host.
Every one of the 500 packets is the same as the libopus packet.
With CELT only, it encodes 4.2 times slower.
This result does not show the best speed in the world.

## Case

The input is that of the [2026-11-24 report](../opus-2026-11-24/README.md): 10 seconds of synthetic speech, 48 kHz mono, 20 ms frames, 24 kbit/s, VBR, complexity 5.
`Voice` lets the encoder select SILK and hybrid packets, as `OPUS_APPLICATION_VOIP` does.
`LowDelay` selects CELT only.

Each run codes the input 4 times, for 40 seconds of audio.
The table gives the median of 5 trials. The trials alternate the order of the two programs.
Each decoder reads the libopus packets of its row.

| Application | Operation | `std/opus` | libopus 1.4 | Ratio | Same packets |
|---|---|---:|---:|---:|---:|
| `Voice` | Encode | 0.778 s | 0.335 s | 2.3 | 500 of 500 |
| `Voice` | Decode | 0.209 s | 0.070 s | 3.0 | |
| `LowDelay` | Encode | 0.669 s | 0.161 s | 4.2 | 478 of 500 |
| `LowDelay` | Decode | 0.363 s | 0.059 s | 6.2 | |

The largest difference between the decoded samples is 0.00000016.
Every final entropy range is the same.
The system libopus uses SIMD kernels, which `std/opus` does not follow in CELT.
The 22 other packets are those of the previous report.

## Reproduction

```sh
FERN=bin/fern-selfhost scripts/bench-opus --voice --iterations 4 --trials 5
FERN=bin/fern-selfhost scripts/bench-opus --iterations 4 --trials 5
```

`voice.json` and `lowdelay.json` hold the complete output.

# Multichannel QOA decode on x86-64

On this host, Fern decoded stereo, six-channel and eight-channel music at 5.29–5.35 ns per interleaved PCM sample. The pinned QOA C decoder took 2.99–3.01 ns. Both produced identical complete PCM checksums for each input.

| Channels | Fern ns/sample | C ns/sample | Fern p99 µs/frame | C p99 µs/frame | Fern peak KiB | C peak KiB |
|---:|---:|---:|---:|---:|---:|---:|
| 2 | 5.29 | 2.99 | 125 | 85 | 528 | 968 |
| 6 | 5.35 | 3.01 | 291 | 176 | 1,020 | 1,420 |
| 8 | 5.35 | 3.01 | 427 | 251 | 1,268 | 1,648 |

Each file contains 262,144 sample frames of synthetic music at 48 kHz. The generator varies the phase by channel. The timed loop reuses its output buffer and recorded zero Fern allocations for all three layouts. Peak resident memory includes input, output and process setup. Fern writes 32-bit samples and the reference writes 16-bit samples.

The run used the repository's pinned stage0 compiler on an Intel Xeon Platinum 8573C. Each of seven trials timed 64 passes over 52 QOA frames after warmup. Timing ran on one logical CPU of a shared Linux host. The p99 values are medians across trials of per-trial frame percentiles measured in a separate pass. The raw measurements include every trial, the input and executable hashes, and the reference revision. [Raw measurements](x86-64.json)

```sh
scripts/bench-audio --cpu 4 --case music --case music-6ch --case music-8ch \
  --frames 262144 --rounds 64 --trials 7 --output x86-64.json
```

# WavPack reference allocation sizes

On x86-64 Linux, each 8,192-frame input was decoded by libwavpack 5.8.1 and Fern. The warm run measures four complete decodes with a reusable output buffer after four warmups. The source run measures one file open through verified end of stream. Both verify every output sample by checksum and independently compare the PCM bytes.

The separate C profiling process counts successful external glibc allocation calls. Bytes are the sizes requested by those calls. A successful realloc contributes its full new size, including when it reuses the existing storage. Peak resident memory and fresh Fern heap storage are separate fields in the raw results.

| Input | Warm calls | Warm bytes | Source calls | Source bytes |
|---|---:|---:|---:|---:|
| Stereo music | 12 | 120,912 | 8 | 66,524 |
| Eight-channel music | 116 | 773,272 | 34 | 327,918 |
| Stereo noise | 12 | 216,656 | 8 | 90,460 |
| Stereo silence | 12 | 17,280 | 8 | 40,616 |
| 32-bit integer | 12 | 282,304 | 8 | 106,872 |
| Float | 12 | 143,376 | 8 | 72,140 |

Two independent collections gave the same counts and byte totals for all twelve cases. The compressed JSON records the raw timed trials, binary and input hashes, checksums and allocation profiles. An isolated counter check measured 211 requested bytes for malloc(13), calloc(5, 17) and realloc(p, 113), including two additional failed requests in the interval.

```sh
scripts/bench-wavpack --compiler "$FERN" --allocation-profile --frames 8192 --trials 3 --rounds 4 --output warm.json
scripts/bench-wavpack --compiler "$FERN" --allocation-profile --frames 8192 --trials 3 --source --output source.json
```

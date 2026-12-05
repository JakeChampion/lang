# Layer III decode on x86-64 Linux

At `4b02100fc4`, raw free-format whole-track decoding took 3.7–4.1 times as long as SIMD minimp3 on the three measured streams. Fern produced the same PCM bytes as scalar minimp3 for both indexed and free-format inputs. All SIMD outputs stayed within the harness tolerance of 0.00002 per sample. These measurements cover the raw and reusable frame APIs on one host.

Each row gives the median elapsed milliseconds per free-format stream. The last two columns count Fern heap allocations per stream. The prior library is `18b5b74be3`, before the frame header and raw PCM reuse changes. Both libraries used the same optimized compiler build.

| Stream | API | Prior ms | Current ms | Scalar C ms | SIMD C ms | Prior allocations | Current allocations |
|---|---|---:|---:|---:|---:|---:|---:|
| 48 kHz, 2 ch | Raw whole track | 3.223 | 3.156 | 1.140 | 0.773 | 1541 | 1370 |
| 48 kHz, 2 ch | Reusable frame | 3.158 | 3.139 | 1.047 | 0.689 | 1406 | 1363 |
| 24 kHz, 1 ch | Raw whole track | 0.900 | 0.868 | 0.423 | 0.237 | 760 | 585 |
| 24 kHz, 1 ch | Reusable frame | 0.870 | 0.863 | 0.405 | 0.242 | 622 | 578 |
| 8 kHz, 1 ch | Raw whole track | 0.401 | 0.411 | 0.166 | 0.109 | 301 | 238 |
| 8 kHz, 1 ch | Reusable frame | 0.400 | 0.430 | 0.160 | 0.106 | 249 | 233 |

The host was an AMD EPYC 9V74 with the workers pinned to logical CPU 0. Each trial ran two warmups followed by 20 timed decodes of the same one-second source signal. The harness alternated execution order across seven trials. The timed loop checks one sample per file or frame. The harness compares the full PCM output after timing. The reports include indexed controls, all trial values, process CPU time, peak RSS and input, library and binary hashes. [48 kHz stereo](48000.json) · [24 kHz mono](24000.json) · [8 kHz mono](8000.json)

To repeat, extract `internal/stdlib` at `18b5b74be3` into a separate directory and run the following on `4b02100fc4`. Repeat with `24000 1` and `8000 1` for sample rate and channels, using a separate output directory for each run.

```sh
scripts/bench-mp3-freeformat --compiler bin/fern --baseline-stdlib "$prior/internal/stdlib" \
  --baseline-free-format --sample-rate 48000 --channels 2 --rounds 20 --trials 7 \
  --output "$out/48000"
```

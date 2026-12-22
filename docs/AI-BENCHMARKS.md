# Benchmarks of model inference

Status: [reference] the record of a model measurement, the harness, and the baseline of 2026-12-22.

This document tells how to measure a model that runs in `std/ai`, and it has
the baseline that later work compares with. `CLAUDE.md` requires repeatable
comparisons for a claim about speed. [AI-RUNTIME.md](AI-RUNTIME.md) has the
design of the modules.

## The measurements of one run

Each tool prints one line that starts with `stats: `. The line has
`KEY=NUMBER` parts with one space between them. A time is in milliseconds
of the monotonic clock. A size is in units of 1024 bytes.

`examples/ai/ask.fern` with `--stats` gives these keys for a language model:

| Key | Meaning |
| --- | --- |
| `load_ms` | The time to read the configuration, the tokenizer and the weights. The check of the SHA-256 sums is not in this time. |
| `prompt_tokens` | The number of tokens of the prompt. |
| `prompt_ms` | The time for the model to read the prompt. |
| `prompt_per_s` | The tokens of the prompt for each second. |
| `first_token_ms` | The time from the end of the load to the first token of the answer. |
| `answer_tokens` | The number of tokens of the answer. |
| `answer_ms` | The time from the end of the prompt to the end of the answer. |
| `answer_per_s` | The tokens of the answer for each second. |
| `cache_kb` | The memory of the cache of the keys and the values. |
| `peak_kb` | The peak resident memory of the process, on Linux. |

`examples/android/dictate/moonshine_tool.fern` gives these keys for the
speech model:

| Key | Meaning |
| --- | --- |
| `load_ms` | The time to read the weights. |
| `audio_ms` | The length of the recording. |
| `encode_ms` | The time of the encoder. |
| `decode_ms` | The time of the decoder. |
| `tokens` | The number of tokens of the text. |
| `real_time_factor` | The time of the encoder and the decoder, divided by the length of the recording. |
| `peak_kb` | The peak resident memory of the process, on Linux. |

## The record

`examples/ai/bench.fern` is the harness. It runs one command many times and
prints one record as one line of JSON.

```
bench [--runs N] [--warm N] [--fact KEY=VALUE]... COMMAND [ARGUMENT]...
```

| Field | Content |
| --- | --- |
| `facts` | Text values that identify the run. See the list below. |
| `command` | The command and its arguments. |
| `warm` | The number of runs before the measured runs. The harness discards their numbers. The default is 1. |
| `runs` | The number of measured runs. The default is 5. |
| `measures` | For each key of the `stats: ` line: the median, the least value and the most value of the measured runs. |

On Linux, the harness writes these facts itself: `arch`, `kernel`, `cpu`,
`cores` and `ram`. The person who measures gives the other facts with
`--fact`. A complete record has these:

- `commit`: the commit of this repository.
- `model`, `revision` and `dtype`: the model, the commit of its files, and the dtype of the weights in the file.
- `date`: the day of the measurement.
- For a phone: `device` (the model of the device) and `android` (the build).

The prompt, the limit of the answer and the room of the cache are in
`command`. The length of the context is `prompt_tokens` plus
`answer_tokens`.

The harness stops with an error when a run fails, when a run prints no
`stats: ` line, and when two runs print different keys.

### Rules for a measurement

1. Build the tools with no `-g` flag.
2. Use one warm-up run or more. The first run reads the files from the disk.
3. Use five measured runs or more, and give the median and the spread.
4. Do not run other work on the computer during the measurement.
5. Compare two changes on the same computer, on the same day.

## The workloads

| Model | Command | Result |
| --- | --- | --- |
| SmolLM2-360M-Instruct at `a10cc1512eabd3dde888204e902eca88bddb4951` | `./ask --limit 32 --stats smollm2 "Explain what a fern is."` | A prompt of 36 tokens with the chat template, and an answer of 32 tokens that stops at the limit. |
| Moonshine streaming tiny | `./moonshine_tool model.safetensors tokenizer.json 1.f32` | 43 tokens. |

The recording `1.f32` is the file `1.flac` of the dataset
`Narsil/asr_dummy` on Hugging Face, a sample of LibriSpeech with a length of
10.4 s. Its SHA-256 is
`30885601173f96b0d8ddd020dc959b055c6c1582b85a33e3fcab8c4b08ed94c2`. The
samples become 32-bit floats in little-endian order, with no other change.
The model gives this text:

```
He hoped there would be stew for dinner, turnips and carrots and bruised potatoes and fat mutton pieces to be ladled out in thick peppered flower fattened sauce.
```

The files of the models and the recording are not in the repository.

## The baseline of 2026-12-22

The computer is an x86-64 virtual machine with 4 cores of an Intel Xeon at
2.3 GHz and 16 GB of RAM. The code of the models is the commit `f21935d0`.
The model uses one core.

### x86-64 Linux

Each cell has the least and the most of the medians of three records of
five runs each.

| SmolLM2-360M-Instruct | Value |
| --- | --- |
| Load | 623 to 662 ms |
| Prompt of 36 tokens | 3.34 to 3.37 s, 10.6 to 10.7 tokens for each second |
| Time to the first token | Equal to the time of the prompt |
| Answer of 32 tokens | 7.71 to 7.99 s, 4.0 to 4.1 tokens for each second |
| Cache for 68 tokens | 5,440 KiB |
| Peak resident memory | 1,510 MiB |

| Moonshine streaming tiny | Value |
| --- | --- |
| Load | 78 to 89 ms |
| Encoder, 10.4 s of audio | 2.15 to 2.19 s |
| Decoder, 43 tokens | 1.16 to 1.22 s |
| Real-time factor | 0.32 to 0.33 |
| Peak resident memory | 222 MiB |

One complete record for each model:

```
{"facts":{"arch":"x86_64","kernel":"6.18.44-fc-v4990","cpu":"Intel(R) Xeon(R) Processor @ 2.30GHz","cores":"4","ram":"16473164 kB","commit":"f21935d0","model":"SmolLM2-360M-Instruct","revision":"a10cc1512eabd3dde888204e902eca88bddb4951","dtype":"BF16","date":"2026-12-22"},"command":"./ask --limit 32 --stats smollm2 Explain what a fern is.","warm":1,"runs":5,"measures":{"load_ms":{"median":623,"least":612,"most":629},"prompt_tokens":{"median":36,"least":36,"most":36},"prompt_ms":{"median":3343,"least":3325,"most":3374},"prompt_per_s":{"median":10.7,"least":10.6,"most":10.8},"first_token_ms":{"median":3343,"least":3325,"most":3374},"answer_tokens":{"median":32,"least":32,"most":32},"answer_ms":{"median":7707,"least":7400,"most":7795},"answer_per_s":{"median":4.1,"least":4.1,"most":4.3},"cache_kb":{"median":5440,"least":5440,"most":5440},"peak_kb":{"median":1546624,"least":1546624,"most":1546628}}}
```

```
{"facts":{"arch":"x86_64","kernel":"6.18.44-fc-v4990","cpu":"Intel(R) Xeon(R) Processor @ 2.30GHz","cores":"4","ram":"16473164 kB","commit":"f21935d0","model":"moonshine-streaming-tiny","dtype":"F32","date":"2026-12-22"},"command":"./moonshine_tool model.safetensors tokenizer.json 1.f32","warm":1,"runs":5,"measures":{"load_ms":{"median":78,"least":77,"most":81},"audio_ms":{"median":10435,"least":10435,"most":10435},"encode_ms":{"median":2145,"least":2137,"most":2147},"decode_ms":{"median":1163,"least":1147,"most":1240},"tokens":{"median":43,"least":43,"most":43},"real_time_factor":{"median":0.317,"least":0.314,"most":0.323},"peak_kb":{"median":227380,"least":227376,"most":227380}}}
```

### The prompt before the commit `f21935d0`

Before that commit, the model read a prompt one token at a time. Each
token read each matrix from memory again, and the prompt of 36 tokens took
9.6 to 11.2 s. Now the tokens of a prompt go through each block together,
and each matrix is read one time. The answer is one token at a time, so
the speed of memory sets its time: the weights are 1,380 MiB for each
token.

### How well the times repeat

The issue of this baseline (#21038) has an aim: a second record has medians
within 5% of the first. The three records above meet the aim for the time
of the prompt (0.8% apart), of the answer (3.6%) and of the encoder (2.2%).
They do not meet it for the load (6% and 14%), and the decoder of the
speech model is at 5%.

Four earlier records on the same day did not meet the aim: their medians
were as much as 22% apart. The computer is a virtual machine that shares
its processor, so a record is good only when the computer has no other
work. Make two records, and use them only if they agree.

The memory numbers repeat to 8 KiB. The instruction counts of the profile below repeat
exactly. For a change of the kernels, compare those counts.

### arm64

No record. The only arm64 system on this computer is qemu, and a time under
an emulator is not a measurement of arm64 hardware. The tool gives the
tokens of the reference under qemu. A record from arm64 hardware and a
record from a phone (#21039) are open work.

## Memory for each length of the context

The cache of SmolLM2-360M has 81,924 bytes for each token of room: two
arrays of 32 blocks, 5 key-value heads and 64 values, and one score, each
of 4 bytes. `ask --room N` makes a cache for `N` tokens. The first row is the workload
above. Each other row is one run with a prompt of 31 tokens and an answer
of 4 tokens.

| Room | Cache | Peak resident memory |
| --- | --- | --- |
| 68 tokens | 5 MiB | 1,510 MiB |
| 512 tokens | 40 MiB | 1,548 MiB |
| 2,048 tokens | 160 MiB | 1,668 MiB |
| 8,192 tokens, the full context | 640 MiB | 2,148 MiB |

The weights as F32 are 1,380 MiB. The model allocates the full cache at the
start, and a step allocates no memory that stays.

## The profile

The instrument is callgrind of valgrind 3.22.0, which counts the
instructions (`Ir`) of each function. The profile is of the commit
`b93f27ae`, before the change to the prompt. The binary is a `-g` build, as
[LOCAL-DEV-LOOP.md](LOCAL-DEV-LOOP.md) requires. A `-g` build is not the
code of a build with no `-g`. Use the shares to find the function, and
take the times from the tables above.

valgrind 3.22.0 stops at the SHA instructions of x86-64. Thus the profile of
the language model is a program that does the work of `ask --raw --limit 3`
on "The capital of France is" with no check of the sums: a load, a prompt
of 5 tokens and 3 tokens of answer.

| Language model: 16,502,829,577 instructions | Share |
| --- | --- |
| `tensor.dot` | 65.3% |
| `files.load`, with the conversion of BF16 to F32 inside it | 30.7% |
| `__fern_alloc_u32`, which fills each new array with zeros | 1.1% |

| Speech model, the workload above: 40,461,426,100 instructions | Share |
| --- | --- |
| `tensor.dot` | 85.0% |
| `attend` of `moonshine/model.fern` | 7.2% |
| `f64.exp` | 2.0% |

The load is one time for each start of a program. For an answer of more
than a few tokens, `tensor.dot` is the cost: it is the product of two rows
of 32-bit floats, and the matrix products and the attention call it. Work
on speed starts there.

## How to make a record

```
fern -o ask examples/ai/ask.fern
fern -o bench examples/ai/bench.fern
./bench --runs 7 --fact commit=$(git rev-parse --short=8 HEAD) \
  --fact model=SmolLM2-360M-Instruct \
  --fact revision=a10cc1512eabd3dde888204e902eca88bddb4951 \
  --fact dtype=BF16 --fact date=$(date +%F) \
  ./ask --limit 32 --stats smollm2 "Explain what a fern is."
```

`examples/ai/README.md` tells how to get the files of the checkpoint.
`TestAIBench` in `internal/testing/e2e` runs the harness on the small
checkpoint of `examples/ai/testdata/tiny` and checks the record. It does
not check a time.

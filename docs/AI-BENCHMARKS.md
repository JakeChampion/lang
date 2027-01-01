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
| `picture_ms` | With `--picture`: the time to decode the picture, to change its size, and to run the encoder and the connector. `first_token_ms` includes it. |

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

## The baseline of 2026-12-23

The computer is an x86-64 virtual machine with 4 cores of an Intel Xeon at
2.3 GHz and 16 GB of RAM. The code of the models and of the compiler is the
commit `870bf3b4`. The model uses one core.

### x86-64 Linux

Each cell has the least and the most of the medians of three records of
five runs each.

| SmolLM2-360M-Instruct | Value |
| --- | --- |
| Load | 639 to 656 ms |
| Prompt of 36 tokens | 1.20 to 1.22 s, 29.6 to 29.9 tokens for each second |
| Time to the first token | Equal to the time of the prompt |
| Answer of 32 tokens | 3.58 to 3.82 s, 8.3 to 8.9 tokens for each second |
| Cache for 68 tokens | 5,440 KiB |
| Peak resident memory | 1,510 MiB |

| Moonshine streaming tiny | Value |
| --- | --- |
| Load | 81 to 90 ms |
| Encoder, 10.4 s of audio | 1.26 to 1.29 s |
| Decoder, 43 tokens | 0.55 to 0.56 s |
| Real-time factor | 0.17 to 0.18 |
| Peak resident memory | 222 MiB |

One complete record for each model:

```
{"facts":{"arch":"x86_64","kernel":"6.18.44-fc-v4990","cpu":"Intel(R) Xeon(R) Processor @ 2.30GHz","cores":"4","ram":"16473164 kB","commit":"870bf3b4","model":"SmolLM2-360M-Instruct","revision":"a10cc1512eabd3dde888204e902eca88bddb4951","dtype":"BF16","date":"2026-12-23"},"command":"./ask --limit 32 --stats smollm2 Explain what a fern is.","warm":1,"runs":5,"measures":{"load_ms":{"median":656,"least":571,"most":677},"prompt_tokens":{"median":36,"least":36,"most":36},"prompt_ms":{"median":1203,"least":1159,"most":1210},"prompt_per_s":{"median":29.9,"least":29.7,"most":31},"first_token_ms":{"median":1203,"least":1159,"most":1210},"answer_tokens":{"median":32,"least":32,"most":32},"answer_ms":{"median":3576,"least":3029,"most":3828},"answer_per_s":{"median":8.9,"least":8.3,"most":10.5},"cache_kb":{"median":5440,"least":5440,"most":5440},"peak_kb":{"median":1546688,"least":1546688,"most":1546688}}}
```

```
{"facts":{"arch":"x86_64","kernel":"6.18.44-fc-v4990","cpu":"Intel(R) Xeon(R) Processor @ 2.30GHz","cores":"4","ram":"16473164 kB","commit":"870bf3b4","model":"moonshine-streaming-tiny","dtype":"F32","date":"2026-12-23"},"command":"./moonshine_tool model.safetensors tokenizer.json 1.f32","warm":1,"runs":5,"measures":{"load_ms":{"median":81,"least":71,"most":94},"audio_ms":{"median":10435,"least":10435,"most":10435},"encode_ms":{"median":1280,"least":1133,"most":1328},"decode_ms":{"median":558,"least":483,"most":593},"tokens":{"median":43,"least":43,"most":43},"real_time_factor":{"median":0.179,"least":0.154,"most":0.182},"peak_kb":{"median":227380,"least":227376,"most":227380}}}
```

### Qwen3-0.6B

One run of each command on 2026-12-25, on the same computer, with the
change that added the model. The values are not medians.

| Qwen3-0.6B | Value |
| --- | --- |
| Load | 1.1 s |
| Prompt of 19 tokens | 2.0 s, 9.3 tokens for each second |
| Answer of 9 tokens, with no thoughts | 4.6 tokens for each second |
| Answer of 189 tokens, with thoughts | 4.8 tokens for each second |
| Cache for 512 tokens | 60 MiB |
| Peak resident memory | 1,447 MiB |

The model has 2.1 times the parameters of SmolLM2-360M, and it writes
about half the tokens for each second.

### Qwen3-0.6B with weights of 8 bits

Three runs of each command on 2026-12-26, on the same computer, at
`6b377e58` with the changes that added `std/ai/gguf` and the kernel
`__block_rows`. Each cell has the
least and the most of the three runs. The Q8_0 file is
`Qwen3-0.6B-Q8_0.gguf` of `Qwen/Qwen3-0.6B-GGUF`.

| Qwen3-0.6B | BF16 | Q8_0 |
| --- | --- | --- |
| File of the weights | 1,503 MB | 639 MB |
| Load | 0.46 to 0.52 s | 0.28 to 0.30 s |
| Prompt of 19 tokens | 18.9 to 21.7 tokens for each second | 23.5 to 24.0 tokens for each second |
| Answer of 9 tokens | 5.8 to 6.3 tokens for each second | 9.9 to 10.0 tokens for each second |
| Peak resident memory | 1,444 MiB | 801 MiB |

The Q8_0 form uses 55% of the memory, and it writes 1.6 times the tokens
for each second. Each backend has the kernel as hand-written code
("Weights of 8 bits" in [AI-RUNTIME.md](AI-RUNTIME.md)). The same build with
the kernel as Fern code on integer lanes wrote 3.0 to 3.1 tokens for each
second. #21222 has the measurement on a phone.

### Qwen3-1.7B with weights of 8 bits

Three runs on 2026-12-26, on the same computer and with the same build. The
file is `Qwen3-1.7B-Q8_0.gguf` of `Qwen/Qwen3-1.7B-GGUF`, and the question
is "What is the capital of France?".

| Qwen3-1.7B | Q8_0 |
| --- | --- |
| File of the weights | 1,834 MB |
| Load | 0.60 to 0.65 s |
| Prompt of 19 tokens | 7.3 to 7.8 tokens for each second |
| Answer of 7 tokens | 3.3 to 3.4 tokens for each second |
| Peak resident memory | 2,053 MiB |

The model has 2.9 times the weights of Qwen3-0.6B, and it writes one third
of the tokens for each second. Thus the time for a token follows the size of
the weights.

### More than one core

Three runs of each model on 2026-12-26, on the same computer, with the
helper threads of the kernel `__block_rows` ("Threads of the matrix kernel"
in [BACKEND-PARITY.md](BACKEND-PARITY.md)). The tokens are the same as with
one core.

| Q8_0 | One core | Four cores |
| --- | --- | --- |
| Qwen3-0.6B, prompt of 19 tokens | 23.5 to 24.0 tokens for each second | 56.2 to 62.7 tokens for each second |
| Qwen3-0.6B, answer of 9 tokens | 9.9 to 10.0 tokens for each second | 23.7 to 28.4 tokens for each second |
| Qwen3-0.6B, peak resident memory | 801 MiB | 801 MiB |
| Qwen3-1.7B, prompt of 19 tokens | 7.3 to 7.8 tokens for each second | 22.6 to 24.2 tokens for each second |
| Qwen3-1.7B, answer of 7 tokens | 3.3 to 3.4 tokens for each second | 9.2 to 9.7 tokens for each second |
| Qwen3-1.7B, peak resident memory | 2,053 MiB | 2,053 MiB |

Qwen3-1.7B writes 5.0 tokens for each second on two cores and 7.0 on three.
#21309 has the measurement on a phone.

### A long prompt

The attention reads each key and each value of the cache for each token.
Thus a long conversation is slower than a short one (#21385). This record
is for a prompt of 1,010 tokens: a system message of 40 rules, and one
question. The computer is the x86-64 container with 4 cores, on
2026-12-26. Each figure is tokens for each second, from one run.

| Model | Prompt of 19 tokens, answer | Prompt of 1,010 tokens | Its answer |
| --- | --- | --- | --- |
| Qwen3-0.6B Q8_0, before | 27.3 | 13.2 | 5.1 |
| Qwen3-0.6B Q8_0, after | 26.8 | 22.6 | 8.2 |
| Qwen3-1.7B Q8_0, before | 11.6 | 9.1 | 4.6 |
| Qwen3-1.7B Q8_0, after | 11.8 | 12.1 | 6.2 |

"After" has `tensor.add_weighted`, which adds the values of a head with 4
lanes for 32 keys at a time. The tokens of each answer did not change.
The attention still uses one core, and two query heads each read the keys
that they share.

The next record is from 2026-12-27, on the same computer, with the same
prompt and an answer of 24 tokens. Each cell has the two runs of the
smaller model, or the one run of the larger model.

| Model | Prompt of 1,010 tokens | Its answer |
| --- | --- | --- |
| Qwen3-0.6B Q8_0, before | 20.2 and 20.7 | 6.6 and 5.9 |
| Qwen3-0.6B Q8_0, after | 28.8 and 26.5 | 9.2 and 9.2 |
| Qwen3-1.7B Q8_0, before | 12.1 | 4.6 |
| Qwen3-1.7B Q8_0, after | 15.5 | 5.9 |

"After" has two changes, and the tokens of each answer did not change.
The cache keeps the keys of one head together, so a head reads memory
in sequence. Before, a head read 256 bytes from each 2 KB. Also,
`tensor.add_weighted` reads 32 values of a run in each pass, not 16.

The next record is from 2026-12-28, on the same computer, with one run of
each. It is the page of `examples/android/ask` on the host with
Qwen3-0.6B Q8_0, and the first question of a conversation. The prompt has
1,233 tokens, of which 1,217 are the functions of the model and the date.

| The page | Time from the question to the first token |
| --- | --- |
| The model reads the prompt after the question | 18.5 s |
| The model read the start of the prompt before the question | 0.3 s |

The worker writes the cache of those 1,217 tokens to a file of 359 MB.
This table has the time from the start of the app to the end of the
reading. It has one run of each with Qwen3-4B Q4_0.

| The start of the app | Time |
| --- | --- |
| With no file | 94.1 s |
| With the file | 2.3 s, of which 1.7 s are the load of the model |

A OnePlus Open wrote an answer of 480 tokens with an earlier build, on
the same day. The first token came after 127.5 s, the speed was 5.5
tokens for each second, and the peak was 4,077 MB. The model was Qwen3-4B:
the file of Qwen3-1.7B and a cache of 4,096 tokens are 2,646 MB.

The reading before the question with Qwen3-0.6B took 19.7 s. The worker reads 16 tokens
of a prompt together. This table has the time of the full prompt for
other sizes of that part, from one run of each.

| Tokens together | Time |
| --- | --- |
| 8 | 18.8 s |
| 16 | 16.6 s |
| 32 | 16.6 s |
| 64 | 15.3 s |

A stop waits for the end of a part, so the worker does not use 64.

With an empty cache the smaller model writes 21 to 22 tokens for each
second. A build whose attention reads only 2 keys writes 23 with the
long prompt, so the attention is all of the difference. The speed of the
memory is its limit: a second pass through the same keys adds a third of
the time of the first pass. Thus the next step is a cache with fewer
bytes, or more than one core.

The record of the kernels of the attention is from 2026-12-27, later on
the same day. The computer was faster then, so "before" is a new run of
the build of the record above. The prompt and the answer of 24 tokens are
the same. Each cell has the two runs of the smaller model, or the one run
of the larger model.

| Model | Prompt of 1,010 tokens | Its answer | Answer, empty cache |
| --- | --- | --- | --- |
| Qwen3-0.6B Q8_0, before | 38.2 and 38.2 | 12.7 and 12.5 | 27.9 and 29.0 |
| Qwen3-0.6B Q8_0, after | 54.3 and 55.1 | 23.6 and 23.6 | 31.4 and 31.3 |
| Qwen3-1.7B Q8_0, before | 20.7 | 7.5 | 10.6 |
| Qwen3-1.7B Q8_0, after | 24.5 | 9.8 | 10.9 |

"After" has the builtins `__attend_dots` and `__attend_sums`
("The kernels of the attention" in
[BACKEND-PARITY.md](BACKEND-PARITY.md)). A helper thread takes one head
of the attention, so the 4 cores read the cache together. The speed with
1,010 tokens in the cache is a part of the speed with an empty cache. It
is 75% for the smaller model and 90% for the larger model.

A sum of a query with a key now has 16 parts, not 4 sums of 4 lanes. Thus
the last bits of the scores changed. The answer of the smaller model has
the same first 9 tokens, and then other words. The answer of the larger
model has the same first 10 tokens. The scores of the two test
fixtures stay within 5e-5 of the `transformers` library.

### Qwen3-1.7B with weights of 4 bits

Two runs of each file on 2026-12-27, one after the other, on the x86-64
container with 4 cores. The build is the same, and it has the kernel
`__nibble_rows` ("CPU baseline" in [BACKEND-PARITY.md](BACKEND-PARITY.md)).
The Q4_0 file is `Qwen3-1.7B-Q4_0.gguf` of `unsloth/Qwen3-1.7B-GGUF`. The
question is "Write three sentences about ferns.", and the answer stops at
48 tokens.

| Qwen3-1.7B | Q8_0 | Q4_0 |
| --- | --- | --- |
| File of the weights | 1,834 MB | 1,057 MB |
| Load | 0.59 and 0.61 s | 2.66 and 2.70 s |
| Prompt of 19 tokens | 24.9 and 25.5 tokens for each second | 26.7 and 27.1 |
| Answer of 48 tokens | 10.7 and 10.7 tokens for each second | 12.7 and 12.8 |
| Peak resident memory | 2,053 MB | 1,319 MB |
| Largest difference of a score from the reference | 0.38 | 1.24 |

The two files give the same 48 tokens for this question. With the prompt
of 1,010 tokens of "A long prompt", the Q4_0 file reads the prompt at 25.5
and 25.9 tokens for each second and writes at 11.5. The Q8_0 file reads
it at 24.7 and 25.5 and writes at 9.4 and 9.8.

The load is longer because the embedding of the file has the type Q6_K.
`std/ai` makes blocks of 8 bits from its 311 million values
("Weights of 4 bits" in [AI-RUNTIME.md](AI-RUNTIME.md)).

Qwen3-4B has 36 layers of 2,560 values, which is 2.3 times the weights of
Qwen3-1.7B. Two runs of `Qwen3-4B-Q4_0.gguf` of `unsloth/Qwen3-4B-GGUF`
with the same question, on the same day and computer:

| Qwen3-4B | Q4_0 |
| --- | --- |
| File of the weights | 2,376 MB |
| Load | 3.83 and 3.85 s |
| Prompt of 19 tokens | 11.9 and 12.0 tokens for each second |
| Answer of 48 tokens | 6.0 and 6.0 tokens for each second |
| Peak resident memory | 2,704 MB |

An answer of 400 tokens with thoughts ran at 5.5 tokens for each second,
with 2,815 MB at the peak. No phone has run this model. The app offers it
on a phone with 12 GB of memory or more.

The answer of Qwen3-1.7B with the Q4_0 file is 19% faster, not 2 times
faster, because the kernel is not the only cost. The processor reads less memory for each token. But it
does the same count of multiplications, and the attention and the Fern
code between the kernels do not change.

### The kernels of 4 and 8 bits, and the load of Q4_0

The record of #21449 is from 2026-12-27, on the x86-64 container with
4 cores. "Before" and "after" are two builds that ran one after the other,
three times each. The question is "Write three sentences about ferns.",
and the answer stops at 48 tokens. The tokens of each answer did not
change.

| Qwen3-1.7B | Q4_0, before | Q4_0, after | Q8_0, before | Q8_0, after |
| --- | --- | --- | --- | --- |
| Load, the median | 2.83 s | 0.88 s | 0.79 s | 0.86 s |
| Prompt of 19 tokens | 23.6 to 25.0 | 35.7 to 41.5 | 22.2 to 23.1 | 31.3 to 34.6 |
| Answer | 11.1 to 11.9 | 12.1 to 12.7 | 10.1 to 10.3 | 9.9 to 11.1 |
| Peak resident memory | 1,319 MB | 1,256 MB | 2,053 MB | 2,053 MB |

The prompt and answer rows are tokens for each second. The computer had
other work. Thus the load of the Q8_0 file differs by 0.24 s between runs
of one build.

- The load reads the values of Q6_K and of Q4_1 with lanes, and
  `tensor.with_blocks` makes the blocks with lanes. The blocks have the
  same bytes. A value takes 1.1 ns, and it took 6.4 ns.

- The two kernels on x86-64 stored the scales of 4 blocks as 4 values of 2
  bytes and loaded them as 8 bytes. That load waited for each store. The
  kernels now collect the scales in a register.

- `__nibble_rows` changes a row of the matrix to bytes one time for all
  the rows of the input, on x86-64 and arm64.

### A small model that drafts for a large model

With a draft, Qwen3-0.6B writes some tokens, and Qwen3-4B reads all of
them in one pass. The large model keeps each token with the correct
probability, so the answers have the same distribution. #21714 asked if
this makes the answers of the app faster. It does not.

The record is from 2026-12-29, on the x86-64 container with 4 cores. The
large model has the Q4_0 file, and the small model has the Q8_0 file. The
answers have the sampling options of the app. At each token, the two
models read the same text, and the large model wrote the token.

| Question | Mode | Tokens | Part of the drafts that the large model keeps |
| --- | --- | --- | --- |
| What is a fern? | Thinks | 200 | 0.70 |
| How do I cook rice for four people? | Thinks | 200 | 0.68 |
| What is a fern? | Fast | 200 | 0.68 |
| Write a short email that asks for a day off. | Fast | 100 | 0.70 |

A token of the small model takes 32 ms. The next table has the median of
seven passes of the large model. The two columns after it are calculated
with a part of 0.69.

| Drafts | One pass of the large model | Tokens for each pass | Time for each token |
| --- | --- | --- | --- |
| None | 167 ms | 1 | 167 ms |
| 1 | 269 ms | 1.69 | 178 ms |
| 3 | 441 ms | 2.49 | 216 ms |
| 7 | 782 ms | 3.06 | 329 ms |

One more token in a pass costs 91 ms, which is more than half of a full
pass. Three drafts give a gain only if that cost is less than 51 ms. The
phone has almost the same ratio: it read a prompt of 1,211 tokens at
10.5 tokens for each second, and it wrote 5.3. Thus the kernel for more
than one row must be about 2 times as fast before a draft is useful. No
code of a draft is in `std/ai`.

### The weights as BF16 in memory

`std/ai` keeps each matrix of a BF16 checkpoint as the bytes of the file
(#21053). The table compares two builds of `ask` from one session on
2026-12-23. Each cell has the least and the most of the medians of three
records of five runs. A record of one build ran between two records of the
other.

| SmolLM2-360M-Instruct | Values as F32, main at `1e72b3de` | Matrices as BF16 |
| --- | --- | --- |
| Load | 791 to 887 ms | 258 to 300 ms |
| Prompt of 36 tokens | 1.31 to 1.62 s | 1.57 to 1.60 s |
| Answer of 32 tokens | 6.2 to 6.5 tokens for each second | 8.1 to 8.4 tokens for each second |
| Peak resident memory | 1,510 MiB | 769 MiB |

The computer had other work in this session: the F32 build was slower than
in the baseline above, and so was the speech model, which this change does
not touch (a real-time factor of 0.20 to 0.31). Compare the two columns with
each other only. The memory and the instruction counts repeat.

| Profile program of the language model | Values as F32 | Matrices as BF16 |
| --- | --- | --- |
| All the instructions | 10,227,448,113 | 5,341,411,549 |
| The load | 5,065,645,782 | Below 1% |
| The kernel of the matrix products | 4,493,493,342 | 4,909,506,684 |

The BF16 kernel has 9% more instructions than `tensor.dot` and reads half
the bytes. When the speed of memory is the limit, it is faster. When the
values are in the cache, as for the 8 tokens of a part of a prompt, it is
slower by the instructions.

### BF16 matrices in a kernel of the runtime

The code above for a BF16 matrix was Fern code on one core. From
2026-12-28, `linear` gives a BF16 matrix to the kernel `__bf16_rows`, on
as many as 4 cores (#21488, "CPU baseline" in
[BACKEND-PARITY.md](BACKEND-PARITY.md)). The table has one run of each
build of `ask` on the x86-64 container with 4 cores, one after the other.
The prompt and answer cells are tokens for each second.

| Model, BF16 weights | Prompt before | Prompt after | Answer before | Answer after |
| --- | --- | --- | --- | --- |
| SmolLM2-360M-Instruct, 36 and 32 tokens | 27.9 | 218.1 | 9.4 | 41.7 |
| Qwen3-0.6B, 19 and 48 tokens | 19.0 | 136.6 | 5.4 | 26.8 |
| SmolVLM-256M-Instruct, 81 and 29 tokens | 78 | 513 | 25 | 79 |

Each answer has the same tokens before and after. The peak memory does
not change. The encoder of SmolVLM reads one picture in 2.8 s, and it
took 19.5 s.

Two later changes of the same day make the attention faster: 64 rows of
queries go to the kernels together, and a lane loop makes its float
constants one time (#21495). The table has the median of five runs of each
build of `ask` on the same container.

| Work | Before | After |
| --- | --- | --- |
| SmolVLM-256M-Instruct, one picture | 2,665 ms | 1,784 ms |
| SmolLM2-360M-Instruct, a prompt of 803 tokens | 181.6 tokens/s | 216.5 tokens/s |
| SmolLM2-360M-Instruct, 32 tokens after that prompt | 36.8 tokens/s | 38.4 tokens/s |
| SmolLM2-360M-Instruct, peak memory | 904 MB | 914 MB |

The next table is from the `record` job of the `ai-checkpoints` workflow
on 2026-12-28, on computers of GitHub with 4 cores. Each cell is the median
of five runs. The build before is the commit `425f4cfa`, and the build
after is `d25e3571`. The cells are tokens for each second.

| Computer | Model, BF16 weights | Prompt before | Prompt after | Answer before | Answer after |
| --- | --- | --- | --- | --- | --- |
| arm64 | SmolLM2-360M-Instruct | 28.5 | 167.4 | 23.5 | 56.0 |
| arm64 | Qwen3-0.6B | 19.7 | 105.5 | 13.6 | 35.3 |
| arm64 | SmolVLM-256M-Instruct | none | 433.1 | none | 109.4 |
| x86-64 | SmolLM2-360M-Instruct | 39.5 | 109.4 | 34.2 | 35.3 |
| x86-64 | Qwen3-0.6B | 27.4 | 71.4 | 20.3 | 21.0 |
| x86-64 | SmolVLM-256M-Instruct | none | 288.2 | none | 76.5 |

The encoder of SmolVLM reads one picture in 3.6 s on arm64 and in 4.7 s on
x86-64. The answer on the x86-64 computer of GitHub is almost as fast
before as after, so more cores do not help it there.

### Qwen3-VL-2B with one picture

This record is from the x86-64 container with 4 cores on 2026-12-30. It has
the median of three runs of `ask` with weights of 8 bits, for
`examples/ai/checkpoints/house.png` and the question "What is in this
picture?" (#21690).

| Work | Value |
| --- | --- |
| The load of the two files | 0.8 s |
| The encoder, with 1,024 squares | 8.8 s |
| The prompt of 272 tokens | 7.2 s, 37.9 tokens/s |
| The first token | 16.0 s |
| The answer | 15.3 tokens/s |
| The peak memory | 2,691 MB |

No phone has a figure for this model.

One complete record of the BF16 build:

```
{"facts":{"arch":"x86_64","kernel":"6.18.44-fc-v5705","cpu":"Intel(R) Xeon(R) Processor @ 2.30GHz","cores":"4","ram":"16473132 kB","commit":"the change of #21053","model":"SmolLM2-360M-Instruct","revision":"a10cc1512eabd3dde888204e902eca88bddb4951","dtype":"BF16","date":"2026-12-23"},"command":"./ask_h --limit 32 --stats smollm2 Explain what a fern is.","warm":1,"runs":5,"measures":{"load_ms":{"median":291,"least":220,"most":319},"prompt_tokens":{"median":36,"least":36,"most":36},"prompt_ms":{"median":1577,"least":1267,"most":1743},"prompt_per_s":{"median":22.8,"least":20.6,"most":28.4},"first_token_ms":{"median":1578,"least":1267,"most":1743},"answer_tokens":{"median":32,"least":32,"most":32},"answer_ms":{"median":3920,"least":3638,"most":4569},"answer_per_s":{"median":8.1,"least":7,"most":8.7},"cache_kb":{"median":5440,"least":5440,"most":5440},"peak_kb":{"median":787272,"least":787272,"most":787284}}}
```

### The earlier baselines

| Commit | Change | Prompt of 36 tokens | Answer | Real-time factor of the speech model |
| --- | --- | --- | --- | --- |
| `b93f27ae` | The first baseline | 9.6 to 11.2 s | 2.7 to 3.3 tokens for each second | 0.35 to 0.38 |
| `f21935d0` | The tokens of a prompt go through each block together | 3.34 to 3.37 s | 4.0 to 4.1 tokens for each second | 0.32 to 0.33 |
| `870bf3b4` | The compiler removes the bounds checks of the loop of `tensor.dot` (#21052) | 1.20 to 1.22 s | 8.3 to 8.9 tokens for each second | 0.17 to 0.18 |

Before the commit `f21935d0`, the model read a prompt one token at a time,
and each token read each matrix from memory again. The answer is one token
at a time. The weights are 1,380 MiB for each token, so the speed of memory
limits the answer (#21053).

### How well the times repeat

The issue of this baseline (#21038) has an aim: a second record has medians
within 5% of the first. The three records above meet the aim for the time
of the prompt (1.0% apart), of the encoder (1.9%) and of the decoder (1.1%).
They do not meet it for the answer (6.7%) and for the load of the speech
model (11%).

Four records of the first baseline did not meet the aim: their medians
were as much as 22% apart. The computer is a virtual machine that shares
its processor, so a record is good only when the computer has no other
work. Make two records, and use them only if they agree.

The memory numbers repeat to 8 KiB. The instruction counts of the profile
below repeat exactly. For a change of the kernels, compare those counts.

### The turns of a conversation

`std/ai/session` keeps its cache between two answers (#21108). The table
has the time to the first token of each turn of a conversation of four
questions, with answers of 48 tokens at most. `examples/ai/turns.fern`
makes it. The text of each answer is the same with the two caches. The
code is the commit `52609381` with the change of #21108.

| Turn | Tokens of the prompt | New cache | Kept cache | Tokens that the model read |
| --- | --- | --- | --- | --- |
| 1 | 35 | 1,265 ms | 1,263 ms | 35 |
| 2 | 99 | 3,637 ms | 695 ms | 17 |
| 3 | 159 | 5,993 ms | 772 ms | 18 |
| 4 | 224 | 8,717 ms | 814 ms | 18 |

This is one run, so the times are not medians.

### arm64

The record of 2026-12-27 is from the job `record` of the workflow
`ai-checkpoints.yml`. The job runs `scripts/ai-checkpoints record` on an
arm64 computer and on an x86-64 computer of GitHub. Each computer has
4 cores and 16 GB of RAM. The arm64 computer has a Neoverse N2, and the
x86-64 computer has an AMD EPYC 9V45.

The code is the commit `54b07a84`. Each cell is the median of five runs. The
summary of the job has the full records.

| Model | Weights | Load arm64 | Load x86-64 | Prompt arm64 | Prompt x86-64 | Answer arm64 | Answer x86-64 | Peak memory |
|---|---|---|---|---|---|---|---|---|
| SmolLM2-360M-Instruct | BF16 | 158 ms | 116 ms | 25.5 | 38.1 | 20.5 | 33.1 | 787 MB |
| Qwen3-0.6B | BF16 | 322 ms | 242 ms | 16.9 | 26.8 | 12.3 | 19.2 | 1,430 MB |
| Qwen3-0.6B | Q8_0 | 220 ms | 185 ms | 123.3 | 125.0 | 48.9 | 48.5 | 771 MB |
| Qwen3-1.7B | Q8_0 | 330 ms | 288 ms | 44.2 | 43.5 | 21.0 | 19.5 | 2,053 MB |
| Qwen3-1.7B | Q4_0 | 854 ms | 485 ms | 45.0 | 52.9 | 23.7 | 26.9 | 1,256 MB |
| Qwen3-4B | Q4_0 | 1,267 ms | 723 ms | 18.0 | 21.4 | 10.9 | 12.4 | 2,669 MB |

The prompt and answer columns are tokens for each second. The prompt has
36 tokens for SmolLM2 and 19 tokens for the Qwen3 models. The answer has
32 tokens for SmolLM2 and 48 tokens for the Qwen3 models. The peak memory
is the same on the two computers to 3 MB.

The commit `64e751dc` is before the kernels and the load of #21449. Its
record on the arm64 computer had these figures for the Q4_0 file of
Qwen3-1.7B: a load of 2,710 ms, 35.5 for the prompt, and 23.6 for the
answer. Weights of 4 bits do not make the prompt slower than weights of
8 bits now.

Moonshine reads the 10.4 s of `1.flac`. Its real-time factor is 0.051 on
the arm64 computer and 0.048 on the x86-64 computer. The peak memory is
about 164 MB. The decoder took 346 ms on arm64, and the record of
`64e751dc` had 263 ms. The cause is not known. The inner loops did not get
longer, and the new program takes less time in qemu.

### A phone

One run on 2026-12-24, on a OnePlus Open: a Snapdragon 8 Gen 2 with
ColorOS 17.0, build `CPH2551_17.0.0.100(EX01B50P02)`. The owner did the
run with `examples/android/ask` at the commit `a074568d`. The app
downloaded SmolLM2-360M-Instruct, checked it, loaded it, and answered a
conversation of three questions.

| Measurement | Value |
| --- | --- |
| Load | 0.6 s |
| Third turn, time to the first token | 1.5 s |
| Third turn, answer | 256 tokens, 9.7 tokens for each second |
| Third turn, cause of the end | The token limit |

Two more runs on 2026-12-25 on the same phone, with the same three
questions. The first is the commit `d74c2f53`. The second is the commit
`a9475951`, whose worker tells its own memory.

| Third turn | `d74c2f53` | `a9475951` |
| --- | --- | --- |
| Time to the first token | 1.0 s | 1.1 s |
| Answer of 113 tokens | 14.8 tokens for each second | 15.5 tokens for each second |
| Cause of the end | The stop token | The stop token |
| Most resident memory of the worker | No figure | 805 MB |

The worker has the weights and the cache. Each figure is
one run, from a picture of the page.

Four answers of Qwen3-4B with Q4_0 weights on 2026-12-28, on the same
phone, had 480 to 553 tokens. The speed was 5.1 to 5.8 tokens for each
second. The target of #21367 was 6.

For each token, the model reads all its weights, which are 2,376 MB. At 5.5 tokens for each second, the phone
reads 13 GB for each second. The arm64 computer in the table of all
models reads 26 GB for each second with this model. Thus the speed of the
memory is probably the limit, but no measurement on the phone shows it.

### The speech models on a phone

One run of the test of the voice keyboard on 2026-12-28, on the same phone.
The speech has 11 seconds. `examples/android/dictate/README.md` tells what
the test does.

| Moonshine streaming medium | Value |
| --- | --- |
| Load | 0.1 s |
| Embedder of the encoder | 0.44 s |
| Layers of the encoder | 0.68 s |
| Set-up of the decoder | 0.15 s |
| Tokens | 0.44 s |
| Full time of the text | 1.8 s, a real-time factor of 0.16 |
| Longest wait from a sound to its text | 2.65 s |
| Wait from the end of the speech to the last text | 0.95 s |

One more run on 2027-01-01, at the commit `d2008dd2`, had a full time of
2.0 s. The longest wait was 2.83 s, and the wait from the end of the speech
was 0.88 s. The text with the longest wait needed 1.36 s, and 1.01 s of that
was for its tokens.

The cause was a text of 82 tokens that the model makes after 8.3 seconds of
this recording. That text repeats the same words, and the decoder now stops
such a text. A run with this change on the same day had a longest wait of
1.28 s, for the first text. The wait from the end of the speech was 0.51 s.
The full time of that run was 1.5 s, so the phone was also faster then.

In the next run on that day, the first text waited for 0.6 seconds of speech
and not for one second of sound. The wait started at the speech and not at
the quiet time before it. The longest wait was 0.98 s, at 3.3 seconds of the
recording. The wait from the end of the speech was 0.51 s, and the full time
was 1.6 s.

There is no figure for the battery or for the temperature.

Two runs of the same test with Parakeet TDT 0.6B v3 (Q8_0) on 2026-12-28,
on the same phone:

| Parakeet | First run | Second run |
| --- | --- | --- |
| Load | 0.2 s | 0.3 s |
| Sound and first convolutions | 0.38 s | 0.43 s |
| Layers of the encoder | 2.40 s | 2.26 s |
| Tokens | 0.03 s | 0.03 s |
| Full time of the text | 2.9 s | 2.8 s |
| Longest wait from a sound to its text | 4.50 s | 4.40 s |
| Wait from the end of the speech to the last text | 3.99 s | 3.84 s |

One more run on 2027-01-01 had a full time of 2.6 s. The longest wait was
4.27 s, and the wait after the end of the speech was 3.46 s.

Parakeet reads all the sound of a part again for each text, so its waits
are longer than those of Moonshine medium.

### The errors of the speech models

The recordings are the 73 utterances of
`hf-internal-testing/librispeech_asr_dummy` on Hugging Face: 481 seconds
and 1,150 words of one speaker of LibriSpeech `dev-clean`. The keyboard
code of 2026-12-28 made each text on x86-64, with the weights of Moonshine
as F32. The
count ignores capitals and punctuation. It reads "Mr." and "mister" as the
same word, and it reads a digit as its word.

| Model | Wrong words | Word error rate | Utterances with no error |
| --- | --- | --- | --- |
| Tiny | 125 | 10.9% | 29 |
| Small | 71 | 6.2% | 33 |
| Medium | 56 | 4.9% | 42 |
| Parakeet TDT 0.6B v3 (Q8_0) | 44 | 3.8% | 46 |

The reference implementation of Parakeet, with the weights as F32, has the
same 44 errors. The text is the same for 72 of the 73 utterances, and the
other one has a different full stop.

Two runs of each model read the clip of 11 seconds two times on 2026-12-28,
on the x86-64 container with 4 cores. The times are the least and the most
of the four texts.

| Model | Time of the full text | Peak resident memory |
| --- | --- | --- |
| Moonshine streaming medium (F32) | 3.5 to 3.6 s | 1,014 MiB |
| Parakeet TDT 0.6B v3 (Q8_0) | 1.8 to 2.0 s | 892 MiB |

One speaker who reads a book is a small set. It does not have UK English,
background sound or the microphone of the phone.

## Memory for each length of the context

The cache of SmolLM2-360M has 81,920 bytes for each token of room: two
arrays of 32 blocks, 5 key-value heads and 64 values, each of 4 bytes. `ask --room N` makes a cache for `N` tokens. The first row is the workload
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
instructions (`Ir`) of each function. The binary is a `-g` build, as
[LOCAL-DEV-LOOP.md](LOCAL-DEV-LOOP.md) requires. A `-g` build is not the
code of a build with no `-g`. Use the shares to find the function, and
take the times from the tables above.

valgrind 3.22.0 stops at the SHA instructions of x86-64. Thus the profile of
the language model is a program that does the work of `ask --raw --limit 3`
on "The capital of France is" with no check of the sums: a load, a prompt
of 5 tokens and 3 tokens of answer.

| Language model, commit `870bf3b4`: 10,227,448,113 instructions | Count | Share |
| --- | --- | --- |
| `files.load`, with the conversion of BF16 to F32 inside it | 5,065,645,782 | 49.5% |
| `tensor.dot` | 4,493,493,342 | 43.9% |
| `__fern_alloc_u32`, which fills each new array with zeros | 182,234,529 | 1.8% |

At the first baseline, the commit `b93f27ae`, the same program had
16,502,829,577 instructions, and `tensor.dot` had 65.3% of them: 10.8
billion. The compiler change of #21052 removed the bounds checks of its
loop.

The profile of the speech model is of the commit `b93f27ae`.

| Speech model, the workload above: 40,461,426,100 instructions | Share |
| --- | --- |
| `tensor.dot` | 85.0% |
| `attend` of `moonshine/model.fern` | 7.2% |
| `f64.exp` | 2.0% |

The load is one time for each start of a program. For an answer of more
than a few tokens, `tensor.dot` is the cost: it is the product of two rows
of 32-bit floats, and the matrix products and the attention call it. In
this short program, the load has the larger share: it changes each BF16
value to an F32 value (#21053).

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

`scripts/ai-checkpoints record DIR` downloads the files of each
checkpoint into `DIR` and prints one record for each model. `RUNS` is the
number of runs of a record.

`examples/ai/README.md` tells how to get the files of the checkpoint.
`TestAIBench` in `internal/testing/e2e` runs the harness on the small
checkpoint of `examples/ai/testdata/tiny` and checks the record. It does
not check a time.

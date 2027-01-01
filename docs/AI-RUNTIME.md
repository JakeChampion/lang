# Model inference in Fern

Status: [plan] — accepted 2026-12-22. Tracking issue: [#21021](https://github.com/JakeChampion/lang/issues/21021).

This document gives the design of the inference code of the standard
library: its layers, its modules, its tensor value, its errors and its first
language model. The Moonshine speech model of
`examples/android/dictate/moonshine/` is the code that this design starts
from.

## Scope

The first milestone is one small language model. A Fern program loads a
pinned local checkpoint and generates a short answer on the desktop. The
logits agree with the reference implementation. Then one Android device runs
the same code, and the run is measured.

These items are not in the first milestone:

- Quantized weights.
- A GPU backend.
- Embedding models and vision models.
- A complete assistant app.

## Layers

Each layer imports only the layers below it.

| Layer | Contents |
| --- | --- |
| Apps | The Android UI, the services, the permissions, and the flow of an app. |
| Model modules | One module for each model family: its configuration, its blocks and its forward pass. |
| Generation | The token loop, the samplers, the stop conditions, and the model worker. |
| Text | The tokenizer and the chat template. |
| Tensors and weights | The tensor value, the kernels, the safetensors reader, and the install of model files. |

No module below the app layer imports a module of `std/android`. Each module
below the app layer runs on each target of the compiler.

## Modules

The owner decided on 2026-12-22 that the shared code goes under `std/ai` from
the first change. Each module is a literate document, as
`docs/LITERATE-STDLIB.md` describes.

| Module | Contents | Issue |
| --- | --- | --- |
| `std/ai/safetensors` | The header of a safetensors file, the read of one tensor, and all the tensors of a file in memory. | #21024 |
| `std/ai/gguf` | The header of a GGUF file, the values of its tensors, and the names of a checkpoint for its tensors. | #21222 |
| `std/ai/tensor` | The tensor value and the kernels. | #21026 |
| `std/ai/files` | The load of the tensors of a safetensors file or of a GGUF file at a path, and the load of a checkpoint in a directory. | #21025 |
| `std/ai/install` | The manifest of a model, and the install of its files with their sizes and their SHA-256 sums. | #21027 |
| `std/ai/tokenizer` | The byte-level BPE tokenizer and its `tokenizer.json` reader. | #21031 |
| `std/ai/decoder` | The decoder-only transformer: configuration, blocks, forward pass and cache. | #21029, #21030 |
| `std/ai/chat` | The chat template of each supported checkpoint. | #21032 |
| `std/ai/generate` | The token loop and the stop conditions. | #21033 |
| `std/ai/sample` | The choice of a token: temperature, top-k, top-p, a repetition penalty and a seed. | #21034 |
| `std/ai/session` | The model worker: a model in its own process that gives each token when it is ready. | #21035 |
| `std/ai/picture` | The encoder of a picture and its connector: the rows that a language model reads for a picture. | #21447 |
| `std/ai/scene` | The encoder of Qwen3-VL, which keeps the shape of a picture. It gives the rows of the picture and the places of the rows for the language model. | #21690 |
| `std/ai/clip` | The two encoders of a CLIP model: a row of numbers for a picture and for a text, which are near when the text describes the picture. | #20887 |

Only `std/ai/files` and `std/ai/install` open files, and only `std/ai/session` starts a process. The
other modules reach no part of the host, so a program with no file system can
use them. A test of the platform package
checks this (`TestStdPartitionIsDerivedNotAsserted`).

`examples/ai/ask.fern` is a tool that uses these modules: it gives a
question to a model on the computer and prints the answer (#21036).

The Moonshine model stays in `examples/android/dictate/moonshine/` until
[#21013](https://github.com/JakeChampion/lang/pull/21013) merges, because
that change edits the same files. It uses `std/ai/safetensors` and
`std/ai/tensor`. It moves to `std/ai/moonshine` in a change of its own.

A module is public from its first change. Thus each public function has a
doctest or a unit test before it merges. A change to a public signature
needs a reason in its commit message.

## The tensor value

A tensor is a shape and its values in row-major order. The values are a
flat array of 32-bit floats, or the bytes of BF16 values for a matrix that a
file has as BF16:

```fern
pub struct Tensor { shape: i32[], data: f32[], half: u8[] }
```

`tensor.of` and `tensor.of_half` make the two forms. `linear` reads the two
forms, and `Tensor.at` gives one value.

The kernels do not take a `Tensor`. A kernel takes a view `[f32]`, a start
index and a count, as `kernel.dot` of Moonshine does. Thus one kernel reads a
row of a matrix, a head of an attention row, or a row of a cache, with no
copy. The model code owns the arithmetic of the indexes.

`std/ndarray` is not the tensor of the hot path. Its operations take a closure
for each element, and its value has strides and an offset that the models do
not need. It stays the correct module for general array algebra.

### The measurement

The program multiplies one row of 960 values by a matrix of 960 by 960, 300
times. That is the shape of `o_proj` of the first language model. The machine
is an x86-64 container with 4 cores (Intel Xeon, 2.30 GHz). The compiler is
main at `53a81426`. Each figure is the median of 3 runs.

| Form | Time |
| --- | --- |
| Flat `f32[]`, `kernel.dot` on `f32x4` | 84 ms |
| Flat `f32[]`, a scalar loop | 1218 ms |
| `std/ndarray` `inner` with closures | 1299 ms |

The vector kernel is 14 times faster than the two other forms. The scalar loop
and `inner` have almost the same time, so the cost is the loop without
vectors, not the closures.

The scalar loop needs 4.4 ns for each product. That is slow for a loop of two
loads, a multiply and an add. It is a question for the compiler, and the
profile of #21038 examines it.

## Ownership and mutation

- A function that makes a new buffer returns it. The caller owns it.
- A function that changes a buffer takes it with `own` and returns it. It
  writes with `with`, so the write is in place when the caller has the only
  reference.
- A kernel borrows its inputs as views and allocates nothing.
- The weights are never changed after the load.
- The cache of the decoder allocates one time, at its largest length.

A function that returns a new buffer builds it one time. The count of the
allocations of a step of the decoder does not change with the number of
earlier tokens. A test counts the allocations of one step (#21030). The
attention of a block allocates one array of scores and frees it in the
same step. The array has `4 * heads` bytes for each token in the cache.

## Errors

No public function of `std/ai` returns a `string` as its error, and none
traps on bad input. Each module has one error enum. The enum of a higher
layer has a case that holds the enum of the layer below it.

| Module | Cases |
| --- | --- |
| `std/ai/safetensors` | The file is too short. The header is too long. The header is not JSON. An entry has a missing field. A dtype is not supported. A byte range is outside the file. A byte range is not the size of the shape. Two byte ranges overlap. A shape is too large. |
| `std/ai/tensor` | A shape is not the shape that the function needs. |
| `std/ai/decoder` | A tensor is missing. A tensor has a wrong shape. A token is outside the vocabulary. The context is full. An error of `std/ai/safetensors`. |
| `std/ai/tokenizer` | The file is not JSON. A part of the file is missing. A part of the file has a type that the module does not support. |

Each case that names a tensor or a part of a file holds that name. Each enum
has a `message` method for the text that a person reads.

An index outside an array is a bug of the module, and it stops the program,
as `docs/ARRAY-BOUNDS.md` says. A bad file and a bad argument are errors.

## Dtypes

| Place | Dtypes in the first milestone |
| --- | --- |
| In memory | F32, and BF16 for a matrix |
| In a safetensors file | F32 and BF16 |

"Weights of 8 bits" has the type Q8_0 of a GGUF file, which came after the
first milestone.

A BF16 value is the high 16 bits of an F32 value. A matrix of BF16 stays as
the bytes of the file. Its kernel reads four bytes as a `u32`: a shift of 16
bits makes the F32 bits of the first value, and the high half is the F32
bits of the second (`__f32x4_from_bits`).

The reader makes the F32 values of each other BF16 tensor with one shift. F16 comes when a selected checkpoint needs it. An
unknown dtype is an error that names it.

Offsets and sizes in a file are `i32` after a range check, because an array
has an `i32` length. A file of 2 GiB or more is an error in the first
milestone.

## Kernels

- A kernel is Fern code on the vector types of the language (`f32x4` and the
  others). The compiler selects the instructions of each target.
- There is one implementation of each kernel. There is no runtime dispatch
  and no library that Fern did not compile.
- When a kernel is slow because of the code that the compiler emits, the fix
  is in the compiler.
- The lanes of a vector sum change the order of the additions. Thus each
  kernel documents its tolerance against a sum in order, and its test uses
  that tolerance.
- A change for speed cites a measurement in the format of #21038.

## Workers

A worker of `std/worker` is a process, and a value crosses its boundary by
copy (`docs/WORKERS.md`). Thus the process that loads the model is the
process that runs it. The app process does not hold the weights.

`std/ai/session` is the model worker (#21035). It uses a service of
`std/worker` (#21048): one process that makes its state one time and then
serves request after request.

| Need | How the session meets it |
| --- | --- |
| The weights load one time | The state of the service is the checkpoint. `start` of the service loads it in the worker. |
| Text shows while the model writes it | The worker sends one part for each token, with the text of the token. The loop of the app calls `poll`, which does not wait. |
| The app shows that the model is ready | `check` gives one `Loaded` event after the load, or `Failed` with the cause. |
| A cancel | The app sends a cancel. The worker looks for it before each 16 tokens of the prompt and after each token of the answer. Thus it stops in one step, and it is ready for the next prompt. |
| A worker that the system stops | The app reads `Gone` with the status of the process. It closes the session and starts a new one. |
| A worker that does not answer | `stop` ends the process. |

`examples/android/ask` is an Android app on this worker: one text field,
the answer while the model writes it, and a Stop button. Its model is
Qwen3-0.6B or Qwen3-1.7B with weights of 8 bits, which thinks and can
search the web. The app can download the files of the model. Its README has the
states of its page, the search, and the ways to give it the files of the
model.

`session.scripted` gives a session with no model. Its worker writes the
text that a test gives for each prompt. Thus a test of an app does not
need the weights of a model that can call a function.

A request is the limit of the answer, the options of `std/ai/sample` with
their seed, and the text of the prompt. The worker
has the tokenizer, so the app process holds no vocabulary. An answer is a
list of `Token` events and then one `Ended` event with its cause, or one
`Failed` event with a message.

The worker keeps its cache between two answers (#21108). A conversation
gives its full text for each answer, and the model reads only the tokens
after the tokens that the cache has. `docs/AI-BENCHMARKS.md` has the
times.

One limit stays. A session has one answer at work at a time.

## The check of the real checkpoints

The pull request lanes use small checkpoints with random weights. They
prove the arithmetic. They do not prove that the names, the shapes and the
tokenizer of a real checkpoint load, or that real weights stay in the
tolerance. `scripts/ai-checkpoints` proves that (#21037).

```
scripts/ai-checkpoints check
```

The script downloads the files of `examples/ai/checkpoints/manifest.tsv`
from Hugging Face, with no login, into `~/.cache/fern-ai`. The manifest has
the repository, the revision, the licence and the SHA-256 of each file. A
file with a different sum stops the script. The repository does not have
the files: they are 10.6 GB, and the project does not distribute them.

The script then builds the tools and makes these comparisons:

| Comparison | Reference |
| --- | --- |
| The tokens of the answer of SmolLM2-360M to a chat question | Greedy generation of `transformers` 4.46.3 |
| The tokens after a text, with no chat template | The same |
| The eight largest scores after each of three prompts, within 0.001 | `scripts/gen-ai-logits.py`, in `examples/ai/checkpoints/smollm2.logits.tsv` |
| The tokens of the answer of Qwen3-0.6B to a chat question, with no thoughts | Greedy generation of `transformers` 4.53.2 |
| The tokens of Qwen3-0.6B after a text, with no chat template | The same |
| The eight largest scores of Qwen3-0.6B after each of three prompts, within 0.001 | `scripts/gen-ai-logits.py`, in `examples/ai/checkpoints/qwen3.logits.tsv` |
| The tokens of the answer of Qwen3-1.7B with weights of 8 bits to a chat question | Greedy generation of `transformers` 5.27.1 with the BF16 weights |
| The eight largest scores of Qwen3-1.7B with weights of 8 bits, within 1 | `scripts/gen-ai-logits.py` with the BF16 weights, in `examples/ai/checkpoints/qwen3-1.7b.logits.tsv` |
| The tokens of the answer of Qwen3-1.7B with weights of 4 bits to a chat question | Greedy generation of `transformers` 5.27.1 with the BF16 weights |
| The eight largest scores of Qwen3-1.7B with weights of 4 bits, within 2 | The same file |
| The tokens of the answer of SmolVLM-256M to a question about `examples/ai/checkpoints/house.png` | Greedy generation of `transformers` 4.46.3, with one picture of 512 pixels on each side |
| The first 17 tokens of the answer of Qwen3-VL-2B with weights of 8 bits to a question about the same picture | Greedy generation of `transformers` 5.27.1 with the weights of the two GGUF files |
| The tokens of Moonshine for one LibriSpeech recording of 10.4 s | Greedy generation of `transformers` 5.27.1 |

The largest difference of a score was 1.6e-5 for SmolLM2 on 2026-12-22, and
7.2e-6 for Qwen3 on 2026-12-25. The workflow
`ai-checkpoints.yml` runs the script one time each week and on demand. It
downloads the files each time. The script also measures
Qwen3 in the steps of `examples/android/ask`, and "Functions and
thoughts" has the scores.

## The first language model

The owner selected the checkpoint on 2026-12-22.

| Field | Value |
| --- | --- |
| Repository | `HuggingFaceTB/SmolLM2-360M-Instruct` on Hugging Face |
| Commit | `a10cc1512eabd3dde888204e902eca88bddb4951` |
| Licence | Apache-2.0, from the metadata of the model card. The repository has no licence file. |
| Reference class | `LlamaForCausalLM` of the `transformers` library |
| Parameters | 361,821,120, all BF16 |
| Layers | 32 |
| Hidden size | 960 |
| Query heads | 15, each of 64 values |
| Key and value heads | 5 |
| Width of the MLP | 2560, with a SiLU gate |
| Epsilon of the RMS norm | 1e-5 |
| Base of the rotary positions | 100,000 |
| Vocabulary | 49,152 |
| Longest context | 8,192 tokens |
| First token, last token | 1, 2 |

The output matrix is the embedding matrix. The file has no separate tensor
for it.

### Files

| File | Bytes | SHA-256 |
| --- | --- | --- |
| `model.safetensors` | 723,674,912 | `e6bffe7435d7ddc10fd3b9a9efd429dafbacb1cb17015fb5562664e7532bf86e` |
| `tokenizer.json` | 2,104,556 | `9ca9acddb6525a194ec8ac7a87f24fbba7232a9a15ffa1af0c1224fcd888e47c` |
| `tokenizer_config.json` | 3,764 | `4ec77d44f62efeb38d7e044a1db318f6a939438425312dfa333b8382dbad98df` |
| `config.json` | 846 | `224f72354f10d617a359cc82ad15a3c96e866b9b2ffadb81997eeea9e88e22ee` |
| `generation_config.json` | 132 | `87b916edaaab66b3899b9d0dd0752727dff6666686da0504d89ae0a6e055a013` |

The repository does not get these files. A script downloads them and checks
each checksum (#21037).

### Tensors

The file has 290 tensors, with no space between them. `N` is the number of a
layer, from 0 to 31.

| Name | Shape |
| --- | --- |
| `model.embed_tokens.weight` | 49152, 960 |
| `model.layers.N.input_layernorm.weight` | 960 |
| `model.layers.N.self_attn.q_proj.weight` | 960, 960 |
| `model.layers.N.self_attn.k_proj.weight` | 320, 960 |
| `model.layers.N.self_attn.v_proj.weight` | 320, 960 |
| `model.layers.N.self_attn.o_proj.weight` | 960, 960 |
| `model.layers.N.post_attention_layernorm.weight` | 960 |
| `model.layers.N.mlp.gate_proj.weight` | 2560, 960 |
| `model.layers.N.mlp.up_proj.weight` | 2560, 960 |
| `model.layers.N.mlp.down_proj.weight` | 960, 2560 |
| `model.norm.weight` | 960 |

No tensor is a bias.

### Tokenizer

- The model is BPE with 49,152 pieces and 48,900 merges. 17 tokens are added
  tokens.
- There is no normalizer.
- The pre-tokenizer first puts each digit apart. Then the byte-level step
  splits the text with the regex of GPT-2, and it does not add a space at the
  start.
- The regex has a negative look-ahead, which `std/regex` does not support.
  #21031 owns that.
- The chat template uses the marks `<|im_start|>` and `<|im_end|>`. When
  the conversation has no system message, the template adds one: "You are a
  helpful AI assistant named SmolLM, trained by Hugging Face".
- `generation_config.json` sets no sampling. The reference generation is
  greedy.

### Memory

| Item | Bytes |
| --- | --- |
| The weights in memory, as BF16 | 0.72 GB |
| The file | 0.72 GB |
| The cache for each token | 81,920 (32 layers, keys and values, 320 values, 4 bytes) |
| The cache for 2,048 tokens | 168 MB |

### The load

`files.load` reads the file in order. It reads a matrix of BF16 in one
piece and keeps its bytes. It reads each other tensor one part of 1 MiB at a
time and converts each part to F32. Thus the process does not hold the bytes
and the values of such a tensor together. It makes the array of each tensor
one time, with its full length (`__alloc_f32`, #21045).

The table has the peak resident memory and the time of a load, as the
median of three runs. The machine is an x86-64 container with 4 cores, and
the base is main at `53a81426`.

| Load | File | Values as F32 | Read all the file, then convert | `files.load` |
| --- | --- | --- | --- | --- |
| Moonshine tiny (F32) | 168 MiB | 168 MiB | 468 MiB, 181 ms | 186 MiB, 109 ms |
| SmolLM2-360M (BF16) | 690 MiB | 1,380 MiB | 2,470 MiB, 1,106 ms | 1,484 MiB, 698 ms |

The table is from before #21053. With the matrices of SmolLM2 as BF16, its
load has a peak of 769 MiB and takes 258 to 300 ms.

For the loads of the table, the peak is 1.1 times the F32 values for the
two models. An array that
`append` makes has more capacity than values: with such arrays, the same
load had a peak of 300 MiB for Moonshine and 1,912 MiB for SmolLM2.

The load does not map the file. A mapped file counts in the resident memory
while its pages are in use. The kernels read `f32[]`, so a map puts the F32
file of Moonshine in memory two times. A map is correct only with kernels
that read the bytes of the file (#21038 measures them).

A file that becomes shorter during the load gives `Truncated`. The load does
not read bytes that a file gets after its last tensor.

## The second language model

`Qwen/Qwen3-0.6B` at the commit `c1899de289a04d12100db370d81485cdf75e47ca`
is the second model. Its licence is Apache-2.0, and the repository has the
licence file. The owner asked for it on 2026-12-25, for a model that can
call functions.

| Field | Value |
| --- | --- |
| Reference class | `Qwen3ForCausalLM` of the `transformers` library |
| Layers | 28 |
| Hidden size | 1024 |
| Heads | 16 for the queries and 8 for the keys and the values, each of 128 values |
| Vocabulary | 151,936 tokens |
| `model.safetensors` | 1,503,300,328 bytes, all BF16 |

It has these parts that the first model does not have:

- An RMS norm of the queries and of the keys of each head (`q_norm.weight`
  and `k_norm.weight`, each of 128 values), before the rotary positions.
- A query width of 2048 (16 heads of 128 values) with a hidden size of
  1024, from the `head_dim` field.
- `lm_head.weight` and `model.embed_tokens.weight` in the file, which are
  the same matrix of 151936 by 1024.
- A tokenizer with the NFC normalizer and a Split step with one pattern, in
  place of the byte-level split of GPT-2.
- A chat template with thoughts and with functions.

`files.open` does not read `lm_head.weight`, so the peak memory of a load
is 1,447 MiB and not 1,703 MiB. `std/ai/tokenizer` refuses each other
pattern of a Split step. `chat.qwen3` gives the same bytes as the template
for 108 prompts of the reference.

### Functions and thoughts

A program gives the model a list of functions with `prompt_with`. The model
writes a call as JSON between `<tool_call>` and `</tool_call>`, and
`chat.calls` reads it. The program runs the function and adds the result as
a message of the role `Tool`.

A model of this size does not call a function each time that it must. The
table is one measurement with the reference library on 2026-12-25, with
greedy generation.

Each question has one correct choice: half of them need a search of the
web. The system message tells the date and tells the model when to search.

| Prompt | Correct choices |
| --- | --- |
| No system message, no thoughts | 7 of 12 |
| The system message, no thoughts | 7 of 12 |
| The system message, with thoughts | 12 of 12 |

Thus a program that gives functions to Qwen3-0.6B lets the model think.
The thoughts cost tokens: 139 tokens before an answer of two sentences in
one run.

A second measurement had 18 questions, of which 9 need a search. Examples
of calls in the system message, without thoughts, gave 12 correct
choices: the model then searched for a joke and for the capital of
France. The system message with thoughts gave 17 correct choices: it searched for the age of the Eiffel Tower.

`examples/android/ask` uses this system message, with one function that
searches the web. The model can give an answer that the results of a
search do not have.

The model card tells not to use greedy generation, and the app uses the
options of the card: a temperature of 0.6, top-k 20 and top-p 0.95. A
third measurement on 2026-12-25 used those options with one seed, through
`examples/android/ask/talk_tool.fern`. Each search got the same saved
results, which are about the weather of one city. The 18 questions gave
16 correct choices: the model searched for a haiku and for the tallest
mountain.

In 4 of the 18 runs, the model stopped in its thoughts and wrote no
answer. The app then gives the model its text again with the thoughts
closed, and the model writes the answer. After the last search that a
question can have, the model reads that it cannot search again. With
these two steps, each of the 4 runs gave an answer.

A fourth measurement on 2026-12-25 was about the text of a page. Six
questions about recent facts each got the saved results of a live search.
One run gave the model the results only. A second run also gave 220 words
of the main text of the page of the first result. The options and the
seed were those of the third measurement. For one question, no page gave
a text, so its two runs had the same text.

| Measure | Results only | With the page text |
| --- | --- | --- |
| Questions where the model searched | 5 | 5 |
| Answers that agree fully with the results | 3 | 4 |
| Words of the text for the model, mean | 245 | 436 |

The page text put right a wrong date and a wrong name of a product. It
made one answer wrong. One question was about the newest version of a system. The first result
was an article about the version before it, and results below it named
the newer one. The model gave the version of the article.

A note in the text that a page can be old did not change that answer.
The page text before the results did not change it.

Thus the search of `examples/android/ask` gives the model the results
only. The app reads a page only when a person gives its link in a
question.

A fifth measurement on 2026-12-25 was about the choice of a function.
The model got 16 questions: 3 of arithmetic, 3 conversions of units, 2
about the weather, 2 about the time, 3 about recent facts, and 3 that
need no function. The run had three texts of the prompt:

- Text 1 tells the model when to call each of four functions.
- Text 2 adds "always call calculate: do not calculate it yourself".
- Text 3 also has `convert_units`, a fifth function with three arguments.

| Measure | Text 1 | Text 2 | Text 3 |
| --- | --- | --- | --- |
| Questions with the correct decision to call a function | 12 | 14 | 15 |
| Arithmetic and conversions through a function, of 6 | 3 | 5 | 6 |
| Arithmetic and conversions with the correct value, of 6 | 5 | 5 | 6 |

With each text the model made the correct decision for the weather, the
time, the recent facts, and two questions that need no function. With
each text it called the calculator for a poem.

The wrong values came from a conversion of a temperature. With text 1
the model calculated it without a function. With text 2 the model wrote
a formula without its parentheses for the calculator. With text 3 the
model called `convert_units` for 1 of the 3 conversions, and wrote a
correct formula for the other 2.

The app has text 3.

`examples/android/ask/measure.fern` makes this measurement again with one
command (#21229). Its questions are in `measure/cases.tsv`, with saved
results whose names are not real, so the model cannot know the facts
without the results. `scripts/ai-checkpoints check` runs it each week, and
the summary of the job has the scores. The check fails below 12 correct
functions or 11 correct answers.

| Date | Weights | Seed | Correct function | Answer with its facts |
| --- | --- | --- | --- | --- |
| 2026-12-25 | BF16 | 1 | 14 of 15 | 13 of 14 |
| 2026-12-26 | Q8_0 | 1 | 16 of 18 | 13 of 14 |

In the first row, the wrong function was the calculator for a poem. The
wrong answer gave the temperature now as the highest temperature of the
day.

The second row has the function `save_fact` (#21359) and three questions
that tell a fact about the person. The model did not save the question
with a name and a town. It searched for the capital of France, and it then
gave no answer. Before the three questions, the same build had 14 of 15
and 13 of 14.

A third record is for the five functions of `actions.fern` (#21360): a
timer, an alarm, a map, a call and a message. `measure/cases.tsv` has one
question for each. Each row is Qwen3-0.6B with Q8_0 weights on 2026-12-27.
"Before" is the build without the five functions and without their
questions.

| Build | Seed | Correct function | Answer with its facts |
| --- | --- | --- | --- |
| Before | 1 | 16 of 18 | 13 of 14 |
| Before | 2 | 15 of 18 | 14 of 14 |
| With the five functions | 1 | 23 of 23 | 11 of 14 |
| With the five functions | 2 | 20 of 23 | 12 of 14 |

The model chose the correct function for each of the five new questions
with the two seeds. For the 18 earlier questions, the count of correct
functions was 31 of 36 before and 33 of 36 after. The count of correct
answers was 27 of 28 before and 23 of 28 after. One of the five wrong
answers gave the time as "2:05 PM", which is correct, and the case wants
"14:05". The scores change by two or three between two seeds. Thus these
records do not show if the longer list of functions has a cost for the
answers.

Qwen3-1.7B chose the correct function for 9 of 9 questions that had the
five new ones.

The first name of the message function was `write_message`. Qwen3-0.6B
then did not find a function for a question that starts with "Text" and
a number, and it called `dial_number`. With the name `send_text` it calls
the function.

A fourth record is for `change_fact` and `delete_fact` (#21450). The four
questions are in `measure/cases.tsv`, each with two facts that the model
knows. Each row is a run of those four questions on 2026-12-27.

| Model | Seed | Correct function |
| --- | --- | --- |
| Qwen3-0.6B, Q8_0 | 1 | 3 of 4 |
| Qwen3-0.6B, Q8_0 | 2 | 4 of 4 |
| Qwen3-0.6B, Q8_0 | 3 | 4 of 4 |
| Qwen3-1.7B, Q4_0 | 1 | 4 of 4 |

In the first text for these functions, the message still told the model to
call `save_fact` first for each thing about the person. Qwen3-0.6B then
gave no call for "I moved from York to Leeds.", and Qwen3-1.7B saved a
second home. The message now has one rule for a known fact and for a new
one. The result of `save_fact` also lists the facts that the app has, so
the model can delete one that is not true now. With no known fact, the
prompt has the same bytes as before.

The first name of the function was `remember`. Qwen3-0.6B then wrote the
fact in a tag of that name, and not as a call. With the name `save_fact`
it writes a call. Qwen3-1.7B saved each of the three facts.

A fifth record is for the place of the text that changes. The template of
Qwen3 puts the first message before the functions. A date in that message
thus makes the model read the functions again each day. Three texts had
the seven questions of `measure/cases.tsv` about the memory, and three
questions about the date and the known facts. Each row is Qwen3-0.6B with
Q8_0 weights and the seeds 1 to 4 on 2026-12-29.

| Text | Correct function | Answer with its facts |
| --- | --- | --- |
| All in the first message | 27 of 40 | 10 of 12 |
| The date and the person in a second message, after the functions | 30 of 40 | 12 of 12 |
| Also the text that tells when to save a fact | 38 of 40 | 12 of 12 |

The app has the third text. With it, the model called the correct
function for 27 of the 28 questions about the memory. With the first text
it was 19 of 28. For the other 20 questions of `measure/cases.tsv` and the
seed 1, the first text gave 18 correct functions and 11 of 14 answers. The
third text gave 17 and 13.

A sixth record is for `get_events` and `add_event`, the two functions of
the calendar (#21718). `measure/cases.tsv` has five new questions for
them. Each row is Qwen3-0.6B with Q8_0 weights on 2026-12-29. "Before" is
the build without the two functions, with its 27 questions.

| Build | Seed | Correct function | Answer with its facts |
| --- | --- | --- | --- |
| Before | 1 | 24 of 27 | 13 of 14 |
| Before | 2 | 22 of 27 | 11 of 14 |
| With the calendar | 1 | 29 of 32 | 14 of 16 |
| With the calendar | 2 | 26 of 32 | 11 of 16 |

For the 27 earlier questions, the count of correct functions was 46 of 54
before and 48 of 54 after. The count of correct answers was 24 of 28
before and 23 of 28 after. The change is not larger than the change
between two seeds.

Qwen3-0.6B chose the correct function for 7 of 10 new questions. With the
two seeds it did not look at the calendar for "When is my dentist
appointment?". One time it wrote a date that it did not read. One run had
Qwen3-1.7B with Q4_0 weights and the seed 1. It chose the correct function
for the five new questions, and for 8 of 9 earlier ones.

A seventh record is for the files of a folder (#21721). The person has the
four files of `measure/files`. The model is Qwen3-0.6B with Q8_0 weights
and the seed 1, on 2026-12-29. In the first design, the model had only the
function `search_files` and a rule for it in the system message. For six
questions such as "What is the code of my boiler?", three texts of that
rule gave 0, 2 and 0 correct answers.

In the design of the app, the app searches the files and gives the part
that fits with the question. The answers to the same six questions were
all correct. For the 32 questions of `measure/cases.tsv`, a person with
these files got 30 correct functions and 13 of 16 answers. Without files it
was 29 and 14.

An eighth record is for the automatic choice of the model (#21719), on
2026-12-29 with the seed 1. An easy question has one sentence of less than
15 words. Each other question is hard, for example a question with a
calculation or with an order of persons.

Each cell of the table has the correct answers.
The rule came from the first 20 questions. The other 11 questions were then
written to examine it. `measure/easy.tsv` and `measure/hard.tsv` of Fern
Ask have all of them, in this sequence.

| Model | Easy, first | Hard, first | Easy, second | Hard, second |
| --- | --- | --- | --- | --- |
| Qwen3-0.6B Q8_0 | 10 of 10 | 7 of 10 | 4 of 5 | 4 of 6 |
| Qwen3-1.7B Q4_0 | 10 of 10 | 8 of 10 | Not measured | Not measured |
| Qwen3-4B Q4_0 | 10 of 10 | 10 of 10 | 5 of 5 | 6 of 6 |

The length of a question thus shows if the smallest model is sufficient. The
x86-64 machine of the tests needed 192 s for the first ten easy questions
with the 0.6B model. It needed 1343 s with the 4B model. Other work ran beside a
part of the measurement of the 4B model.

A change of the model has the cost of the time to the first token. A model
that the app starts for the first time reads the full system message. After
that, the app has the saved start of the conversation.

| Model | First start | Later starts |
| --- | --- | --- |
| Qwen3-0.6B Q8_0 | 35.1 s | 2.2 s, 2.0 s |
| Qwen3-1.7B Q4_0 | 70.6 s | 4.6 s, 4.2 s |
| Qwen3-4B Q4_0 | 181.0 s | 8.8 s, 7.9 s |

These times are also from that x86-64 machine. No phone has a figure for a
change of the model. The app thus selects the model only for the first
question of a conversation.

## Weights of 8 bits

A larger model needs smaller weights (#21222). A phone reads each weight of
a matrix one time for each token. Thus the size of the weights is a limit
on the speed. It is also the memory that the model needs.

`std/ai/gguf` reads a GGUF file, and `std/ai/tensor` keeps a matrix of the
type Q8_0 as the bytes of the file. The type has blocks of 32 values: a
scale as an F16 value, then one signed byte for each value. A value is its
byte times the scale of its block. A matrix thus has 8.5 bits for each
value, and BF16 has 16.

The files come from the repositories that the owner of the model publishes,
for example `Qwen/Qwen3-0.6B-GGUF`. The project does not make them and does
not distribute them. `files.open` reads the weights from `model.gguf` when
the directory has that file. The configuration, the tokenizer and the stop
tokens come from the files of the checkpoint, as before.

| Qwen3 | BF16 file | Q8_0 file | Q4_0 file |
| --- | --- | --- | --- |
| 0.6B | 1,503 MB | 639 MB | Not in use |
| 1.7B | 3,443 MB, more than the reader takes | 1,834 MB | 1,057 MB |
| 4B | About 8 GB, in three files | Not in use | 2,376 MB |

### Weights of 4 bits

A Q4_0 file has blocks of 18 bytes for 32 values: a scale as an F16 value,
then 4 bits for each value. A matrix uses 4.5 bits for each value.
`tensor.Tensor.nibbles` keeps such a matrix as the bytes of the file, and
`linear` gives it to the builtin `__nibble_rows`. That kernel has the
arithmetic of `__block_rows`, so the steps of the input have the same
bound.

The repository of Qwen has no Q4_0 file. The pinned file is
`Qwen3-1.7B-Q4_0.gguf` of `unsloth/Qwen3-1.7B-GGUF`, with the Apache-2.0
licence of the model. It has matrices of three types:

| Type | Matrices | What `std/ai` does |
| --- | --- | --- |
| Q4_0 | 193 | Keeps the blocks of the file |
| Q4_1 | 3 | Makes blocks of 8 bits |
| Q6_K | 1, the embedding | Makes blocks of 8 bits |

A Q4_1 block has a scale and a least value. A Q6_K block has 256 values of
6 bits, with a scale for each 16 values. `std/ai/gguf` reads the two
types, and it gives the bits that the `gguf` library of `llama.cpp`
gives. `files.load_blocks` then makes blocks of 8 bits from one part of
the file at a time (`gguf.fill_blocks`). A value moves by 1/254 of the
largest value of its 32 values at most, which is much less than a step
of the file. The embedding has 311 million values, so the load of this
file takes 0.9 s on the x86-64 container, and the Q8_0 file takes 0.6 s.

`Qwen3-4B-Q4_0.gguf` of `unsloth/Qwen3-4B-GGUF` has the same three types.
The file is larger than 2 GB. `files.load_blocks` reads it in parts with
64-bit places, and no tensor of it is larger than 2 GB, so no change was
necessary for its size. The check has no reference for the scores of this
model: its weights as 32-bit floats are 16 GB, which is more than the
memory of the computer of the check. `scripts/ai-checkpoints` has the
tokens of two answers of the weights in Fern. The same reader and the
same kernel have the reference of Qwen3-1.7B.

### The kernel

`linear` makes blocks of the input also. For each 32 values of a row, the
scale is the largest absolute value divided by 127, and each value becomes
a signed byte. The block keeps the scale as an F16 value. The products of
two bytes are whole numbers, so their sum for a block has no error. The
kernel multiplies that sum by the product of the two scales, and it adds the
blocks of a row in four sums. `llama.cpp` has the same arithmetic for this
type.

The kernel is the builtin `__block_rows`, which each backend has as
hand-written code ("CPU baseline" in
[BACKEND-PARITY.md](BACKEND-PARITY.md)). On arm64 it makes the sum of a
block with two `sdot` instructions, and on x86-64 with `vpmaddwd`. Each
target and both interpreters give the same bits.

On Linux and Android, a large product uses as many as 4 processors. The
runtime starts helper threads that run only the loop of the kernel
("Threads of the matrix kernel" in
[BACKEND-PARITY.md](BACKEND-PARITY.md)). No Fern code runs on a helper, and
the result has the same bits for each count of threads. `__half_rows`, the
kernel for F16 weights, and `__bf16_rows`, the kernel for BF16 weights,
have the same threads (#21488).

The attention has two kernels with the same threads
("The kernels of the attention" in
[BACKEND-PARITY.md](BACKEND-PARITY.md)). `__attend_dots` gives the sums
of a row of queries with the keys of the cache. `__attend_sums` gives the
sums of the values with their weights. `tensor.head_dots` and
`tensor.head_sums` are their names in `std/ai`. A helper thread takes one
head at a time, so a long conversation uses as many as 4 processors.

### The error

`scripts/ai-checkpoints` compares each Q8_0 file with the scores of the
reference for the BF16 weights of the same model. The figures are from
2026-12-26.

| Weights | Largest difference of a score |
| --- | --- |
| Qwen3-0.6B, BF16 | 7.2e-6 |
| Qwen3-0.6B, Q8_0 as 32-bit floats, with the exact input | 0.42 |
| Qwen3-0.6B, Q8_0 with the kernel | 0.42 |
| Qwen3-1.7B, Q8_0 with the kernel | 0.45 |
| Qwen3-1.7B, Q4_0 with the kernel | 1.24 |

The steps of the weights make the largest difference, and the steps of the
input do not make it larger. The scores of Qwen3-0.6B are between -20 and
20, and the scores of Qwen3-1.7B are between -30 and 30. For each model, the
best token is the token of the reference after each of the three prompts.
The answer to the chat question has the tokens of the reference. A text
with no chat template gets a different sixth token. For Qwen3-0.6B, the
exact input gives that token also.

## A model that reads a picture

SmolVLM-256M-Instruct is the first model that reads a picture (#21447). It
is an Idefics3 checkpoint: a SigLIP vision encoder of 93 million
parameters, a connector, and a language model of the Llama family of 135
million parameters. Its licence is Apache-2.0, and the weights are 513 MB
of BF16. `examples/ai/README.md` has the commit and the download.

`std/ai/picture` runs the encoder and the connector. A picture is a square
of 512 pixels on each side. The encoder cuts it into 1,024 squares of 16
pixels and gives one row of 768 values for each square, through 12 blocks.
The connector joins each group of 4 by 4 squares into one row. A matrix
then gives the row the 576 values of the language model. Thus a picture
is 64 rows.

The prompt has one `<image>` token for each row. `picture.mixed` puts the
rows in the place of the embeddings of those tokens, and
`decoder.Model.advance_rows` reads the result. The language model then
writes the answer as for text.

Three parts of `std/ai/decoder` changed for this model:

- A model without tied embeddings reads the `lm_head.weight` matrix for
  its scores (`Model.out`). Before, the configuration was an error.
- `model_at` reads the tensors of the blocks under a prefix. The language
  model of the checkpoint has its tensors under `model.text_model.`.
- `advance_rows` reads rows that are not the embeddings of tokens.

### A picture in the model worker

`session.start_viewer` makes a worker for such a model, and `look` gives
it the file of a picture with a prompt. `picture.asked` makes the prompt
from the earlier turns and the question. The picture is in the first
question only.

The worker keeps the rows of its last picture, with the SHA-256 of the
file. For a second question about that picture, the encoder does not run,
and the model reads only the new tokens. A different picture does not use
the cache, because its tokens are equal and its rows are not.

`picture.square` reads a PNG or JPEG file. A phone writes many photographs
on their side with an EXIF orientation, so the function turns the square
upright. `picture.preview` gives a small picture with its shape kept, for a
screen.

`examples/android/ask` uses this worker for its questions about a photo.

### One picture, with no parts

The reference processor of the model cuts a large picture into parts of
512 pixels. It gives each part and the full picture to the encoder.
A picture of 2,048 pixels on each side is then 17 pictures and 1,088
rows. `std/ai/picture` gives only the full picture, as 64 rows. The time
for a picture is then the same for each size, and it is 17 times less
than for the largest size. The cost is that the model does not read small
text in a large picture. The reference tokens of
`scripts/ai-checkpoints` come from the reference library with the same
one picture.

`picture.sized` changes a picture to the square. It has the Lanczos filter
of the reference processor, in each direction. For four pictures of the
test, each byte is equal to the byte that Pillow gives.

### The speed

The encoder has 87 GFLOP of matrix products for one picture, so the
kernel of the matrices decides the time. The weights of the checkpoint
are BF16, and `linear` gives them to the kernel `__bf16_rows` on as many
as 4 processors (#21488). `files.open_viewer` reads the weights into
memory, as `files.open` does for a language model.

On the x86-64 container of 4 processors, on 2026-12-28, for
`examples/ai/checkpoints/house.png`:

| Code | Picture | Prompt, 81 tokens | Answer | Peak memory |
| --- | --- | --- | --- | --- |
| BF16 matrices in Fern code on one processor | 19.5 s | 78 tokens/s | 25 tokens/s | 1,071 MB |
| The kernel `__bf16_rows` | 2.7 s | 513 tokens/s | 79 tokens/s | 623 MB |
| 64 rows of attention together, and the loops of #21495 | 1.8 s | 551 tokens/s | 86 tokens/s | 627 MB |

The answer has the tokens of the reference with each. The last form takes
5.3 s on one processor of that container, 3.0 s on two, and 1.8 s on four.

The keys of one head of the encoder are 256 KB, and the keys of its 12
heads are 3 MB. For one row at a time, a processor reads the 3 MB again
for each row. For 64 rows together, `tensor.attend` gives the rows of one
head to the kernels in sequence. The keys of that head then stay in the
L2 cache. The kernels did not change: a row is one more query head that
shares the keys of its head.

The softmax and the GELU run on one thread. Their loops are 1.7 times
faster because the compiler makes a splat of a float constant one time,
in front of the loop (#21495).

## A stronger model for pictures

SmolVLM-256M sees the full picture as a square and does not know the
persons or the text in it. Qwen3-VL-2B-Instruct is the second model that
reads a picture (#21690). Its licence is Apache-2.0. The weights of 8 bits
are two GGUF files of 2.28 GB: `eyes.gguf` for the encoder and `model.gguf`
for the language model.

`std/ai/scene` runs the encoder. These parts are different from
`std/ai/picture`:

- The picture keeps its shape. The encoder cuts it into squares of 16
  pixels, and the sides are multiples of 32 pixels.
- A square has its place from a learned table, which the encoder reads
  between the entries, and from a turn by its row and its column.
- The connector joins 2 by 2 squares into one row for the language model.
- Three blocks of the encoder also give rows. The language model adds them
  to its own rows after its first three blocks.
- The language model turns the rows of the picture by row and by column,
  not only by their place in the text (`Config.turns` and
  `decoder.Picture`).

The name of a file selects the encoder: `files.open_viewer` reads the
configuration and gives a `files.Eyes`. The worker of `session` then works
the same for each model.

### The answers

The reference library ran the model with its float weights on seven
pictures. SmolVLM-256M gave no useful answer about three of them.

| Picture | Qwen3-VL-2B |
| --- | --- |
| A photo of the Teletubbies | It gives their name. |
| A comic about programming | It connects the comic with async functions. It counts 6 panels, and the comic has 8. |
| A street | It reads the word on the stop sign. |
| Two cats on a sofa | It counts two cats and two remote controls. |
| A bear | It says that it is a brown bear. |

### The largest picture

`files.MOST_PIXELS` is 262,144, which is a square of 512 pixels. A larger
picture becomes smaller and keeps its shape. The answers were almost as
good as with 640 and 1,024 pixels on each side. The time of the encoder
increases faster than the number of the squares. The language model then
reads 256 rows at most.

### The reference

`scripts/gen-ai-scene-vectors.py` and `examples/ai/testdata/make_scene.py`
make small models with random weights and the values of the reference
library. With the real weights of 8 bits, Fern and the reference gave equal
tokens until the reference had two scores that were almost equal. The differences of those scores were 0.01, 0.04 and 0.11.
[AI-BENCHMARKS.md](AI-BENCHMARKS.md) has the times.

## Pictures and words in one space

A CLIP model finds pictures by words (`std/ai/clip`, #20887). It has an
encoder for pictures and an encoder for texts. Each gives a row of 512
values with the length 1, and the product of two rows is their score.

The first model is TinyCLIP-ViT-8M-16-Text-3M-YFCC15M. Its licence is MIT,
and its weights are 94 MB of F32. Its encoder of pictures has 10 blocks of
256 values and reads 196 squares of 16 pixels. TinyCLIP has larger models
of the same form, and the module reads their sizes from `config.json`.

The blocks are those of `std/ai/picture` (`picture.Stack`). Three things
are different: the exact form of the GELU, a layer norm before the first
block, and texts whose tokens read only the tokens before them.

`files.open_finder` maps the weights and gives 8 bits to the matrices of
the blocks (`clip.Model.in_blocks`). On one x86-64 container, on
2026-12-31, for one picture:

| Matrices | Time for a picture | Time for a text of 7 tokens |
| --- | --- | --- |
| F32 in the mapped file | 186 ms | 3 ms |
| Blocks of 8 bits | 68 ms | 1 ms |

The two rows of a picture had a cosine of 0.9996. The rows of the F32
matrices are within 0.00001 of the `transformers` library.

The tokenizer has the form of CLIP: small letters, and pieces with `</w>`
at the end of a word. `std/ai/tokenizer` gives the tokens of the reference
library for 240 texts with the tokenizer of the model.

`examples/ai/find.fern` is a tool that puts pictures in the order of their
scores for a text. `scripts/ai-checkpoints check` compares two scores of
the model with the reference.

## Tests

- A fixture is small and has random weights. A script in the repository
  makes it with the reference implementation, and the script records the
  versions of its libraries. `moonshine/testdata/make.py` is the pattern.
- A parity test compares the hidden state after each layer and the logits,
  not only the text.
- The pull request lanes need no download. The check of a real checkpoint is
  an optional lane (#21037).
- No change puts model weights in the repository.

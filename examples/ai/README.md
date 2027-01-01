# A language model on this computer

`ask.fern` gives a question to a language model and prints the answer while
the model writes it. The model runs in the process of the tool. The tool
does not use the network.

The code of the model is in the standard library: `std/ai/files`, `std/ai/safetensors`,
`std/ai/tensor`, `std/ai/tokenizer`, `std/ai/decoder`, `std/ai/chat`,
`std/ai/generate` and `std/ai/picture`. `docs/AI-RUNTIME.md` has the design.

## Build

```sh
fern -o ask examples/ai/ask.fern
```

The tool builds for x86-64 Linux, arm64 Linux and arm64 Darwin.

## The checkpoint

The tool runs SmolLM2-360M-Instruct. The model is
`HuggingFaceTB/SmolLM2-360M-Instruct` on Hugging Face, at the commit
`a10cc1512eabd3dde888204e902eca88bddb4951`. Its model card gives the
licence as Apache-2.0. The repository does not have the weights: the file
is 724 MB.

```sh
base=https://huggingface.co/HuggingFaceTB/SmolLM2-360M-Instruct/resolve/a10cc1512eabd3dde888204e902eca88bddb4951
mkdir smollm2
for name in config.json generation_config.json tokenizer.json model.safetensors; do
  curl -sSL --fail -o smollm2/$name $base/$name
done
```

| File | SHA-256 |
| --- | --- |
| `config.json` | `224f72354f10d617a359cc82ad15a3c96e866b9b2ffadb81997eeea9e88e22ee` |
| `generation_config.json` | `87b916edaaab66b3899b9d0dd0752727dff6666686da0504d89ae0a6e055a013` |
| `model.safetensors` | `e6bffe7435d7ddc10fd3b9a9efd429dafbacb1cb17015fb5562664e7532bf86e` |
| `tokenizer.json` | `9ca9acddb6525a194ec8ac7a87f24fbba7232a9a15ffa1af0c1224fcd888e47c` |

The tool has these sums. It reads each file and compares its SHA-256 before
it loads the model. For a file that is different, it prints the name of the
file and the two sums, and it stops.

The tool also runs Qwen3-0.6B with `--checkpoint qwen3`. The model is
`Qwen/Qwen3-0.6B` on Hugging Face, at the commit
`c1899de289a04d12100db370d81485cdf75e47ca`, and its licence is Apache-2.0.
The weights are 1.5 GB. The tool has the sums of its four files, and
`examples/ai/checkpoints/manifest.tsv` has them too.

```sh
./ask --checkpoint qwen3 qwen3 "What is the capital of France?"
```

`--checkpoint qwen3-q8` runs the same model with weights of 8 bits. The
directory has `config.json`, `generation_config.json` and `tokenizer.json`
of `Qwen/Qwen3-0.6B`. It has the file `Qwen3-0.6B-Q8_0.gguf` of
`Qwen/Qwen3-0.6B-GGUF`, at the commit
`23749fefcc72300e3a2ad315e1317431b06b590a`, with the name `model.gguf`. That
file is 639 MB, and the model uses about half the memory.

```sh
./ask --checkpoint qwen3-q8 qwen3-q8 "What is the capital of France?"
```

`--checkpoint qwen3-1.7b-q8` runs Qwen3-1.7B, which has 2.9 times the
weights of Qwen3-0.6B. The directory has the three small files of
`Qwen/Qwen3-1.7B` at the commit
`70d244cc86ccca08cf5af4e1e306ecf908b1ad5e`. It has the file
`Qwen3-1.7B-Q8_0.gguf` of `Qwen/Qwen3-1.7B-GGUF`, at the commit
`90862c4b9d2787eaed51d12237eafdfe7c5f6077`, with the name `model.gguf`. That
file is 1,834 MB.

```sh
./ask --checkpoint qwen3-1.7b-q8 qwen3-1.7b-q8 "What is the capital of France?"
```

`--checkpoint qwen3-1.7b-q4` runs Qwen3-1.7B with weights of 4 bits. The
directory has the same three small files. Its `model.gguf` is the file
`Qwen3-1.7B-Q4_0.gguf` of `unsloth/Qwen3-1.7B-GGUF`, at the commit
`d7f544eead698dbd1f15126ef60b45a1e1933222`. The repository of Qwen has no file
of this type. That file is 1,057 MB, and the model uses about two thirds of
the memory of the weights of 8 bits.

```sh
./ask --checkpoint qwen3-1.7b-q4 qwen3-1.7b-q4 "What is the capital of France?"
```

`--checkpoint qwen3-4b-q4` runs Qwen3-4B with weights of 4 bits. The
directory has the three small files of `Qwen/Qwen3-4B` at the commit
`1cfa9a7208912126459214e8b04321603b3df60c`. Its `model.gguf` is the file
`Qwen3-4B-Q4_0.gguf` of `unsloth/Qwen3-4B-GGUF`, at the commit
`22c9fc8a8c7700b76a1789366280a6a5a1ad1120`. That file is 2,376 MB, and the
process uses 2.7 GB of memory.

```sh
./ask --checkpoint qwen3-4b-q4 qwen3-4b-q4 "What is the capital of France?"
```

## Use

```sh
./ask smollm2 "What is the capital of France?"
```

```
The capital of France is Paris.
```

| Option | Effect |
| --- | --- |
| `--limit N` | The answer has `N` tokens at most. The default is 256. |
| `--temperature T` | Draw each token, with the scores divided by `T`. The default, 0, takes the token with the largest score. |
| `--top-k K` | Draw from the `K` largest scores. The default, 0, is all the tokens. |
| `--top-p P` | Draw from the most probable tokens with probabilities that add to `P`. The default is 1. |
| `--repeat R` | The penalty for a token that the model read or wrote. The default, 1, is no penalty. |
| `--seed S` | The seed of the draws. One seed gives the same answer each time. The default is 0. |
| `--system TEXT` | The system message is `TEXT`, not the message of the checkpoint. |
| `--checkpoint NAME` | The checkpoint of the directory: `smollm2`, `smolvlm`, `qwen3-vl-2b-q8`, `qwen3`, `qwen3-q8`, `qwen3-1.7b-q8`, `qwen3-1.7b-q4` or `qwen3-4b-q4`. It gives the chat template and the sums. The default is `smollm2`, or `smolvlm` with a picture. |
| `--picture FILE` | The question is about the picture in `FILE`, a PNG or JPEG file. The directory has a checkpoint that reads pictures. |
| `--think` | A Qwen3 model writes its thoughts before the answer, between `<think>` and `</think>`. |
| `--raw` | The model reads the question with no chat template. |
| `--sums FILE` | The sums of the files come from `FILE`, in the form of `sha256sum`. Use it for a checkpoint that the tool does not have the sums of. |
| `--room N` | The cache has room for `N` tokens. The default is the prompt and the limit. |
| `--stats` | After the answer, print the cause of the stop, then one line of measurements. |
| `--tokens` | After the answer, print the token numbers of the answer. |

The tool supports a checkpoint of the Llama family or of the Qwen3 family
with a byte-level BPE tokenizer and the ChatML template. For a part that it does not support, it
prints the name of the part and stops.

## A question about a picture

`--picture FILE` gives a picture to SmolVLM-256M-Instruct with the
question. The model is `HuggingFaceTB/SmolVLM-256M-Instruct` on Hugging
Face, at the commit `d039ab0d4b9311b617e8ffec1d06c8464364aeb3`. Its model
card gives the licence as Apache-2.0. The weights are 513 MB.

```sh
base=https://huggingface.co/HuggingFaceTB/SmolVLM-256M-Instruct/resolve/d039ab0d4b9311b617e8ffec1d06c8464364aeb3
mkdir smolvlm
for name in config.json generation_config.json tokenizer.json model.safetensors; do
  curl -sSL --fail -o smolvlm/$name $base/$name
done
./ask --picture checkpoints/house.png smolvlm "What is in this picture?"
```

```
 A simple red house with a white door. The house is on a flat green surface. The sun is in the upper right of the image.
```

The tool changes the picture to a square of 512 pixels on each side. The
model reads it as 64 rows between the tokens of the question
(`std/ai/picture`). The tool does not cut a large picture into parts, so
the model does not read small text in a large picture.

Qwen3-VL-2B-Instruct is a stronger model for pictures (`std/ai/scene`). It
keeps the shape of a picture, reads text in it, and knows many persons and
places. Its files are 2.3 GB, and it uses 2.7 GB of memory.
`checkpoints/manifest.tsv` has the repositories, the commits and the sums.

```sh
hf=https://huggingface.co/Qwen
base=$hf/Qwen3-VL-2B-Instruct/resolve/89644892e4d85e24eaac8bacfd4f463576704203
blocks=$hf/Qwen3-VL-2B-Instruct-GGUF/resolve/52d6c8ffea26cc873ac5ad116f8631268d7eb503
mkdir qwen3-vl
for name in config.json generation_config.json tokenizer.json; do
  curl -sSL --fail -o qwen3-vl/$name $base/$name
done
curl -sSL --fail -o qwen3-vl/model.gguf $blocks/Qwen3VL-2B-Instruct-Q8_0.gguf
curl -sSL --fail -o qwen3-vl/eyes.gguf $blocks/mmproj-Qwen3VL-2B-Instruct-Q8_0.gguf
./ask --checkpoint qwen3-vl-2b-q8 --picture checkpoints/house.png qwen3-vl "Where is the sun?"
```

## Pictures by words

`find.fern` puts pictures in the order of their scores for a text
(`std/ai/clip`). The model is `wkcn/TinyCLIP-ViT-8M-16-Text-3M-YFCC15M` on
Hugging Face, at the commit `a2a8c6eaa2549ad66eb7c31b85022bf58273a26c`. Its
model card gives the licence as MIT. The weights are 94 MB, and
`checkpoints/manifest.tsv` has the sums of the files.

```sh
base=https://huggingface.co/wkcn/TinyCLIP-ViT-8M-16-Text-3M-YFCC15M/resolve/a2a8c6eaa2549ad66eb7c31b85022bf58273a26c
mkdir tinyclip
for name in config.json tokenizer.json model.safetensors; do
  curl -sSL --fail -o tinyclip/$name $base/$name
done
fern -o find examples/ai/find.fern
./find tinyclip "a red house" checkpoints/house.png holiday.jpg
```

Each line has a score and the name of a file, with the best file first. The
score is 1000 times the cosine of the angle between the two rows. It is not
a probability: a picture that agrees with the text can have the score 250.

## The reference

With the checkpoint above, the answer is equal to greedy generation of the
`transformers` library (4.46.3), token for token.

| Call | Tokens of the answer |
| --- | --- |
| `./ask --tokens smollm2 "What is the capital of France?"` | `504 3575 282 4649 314 7042 30`, then the stop token 2 |
| `./ask --raw --limit 8 --tokens smollm2 "The capital of France is"` | `7042 30 198 198 38634 314 260 3575` |
| `./ask --tokens --picture checkpoints/house.png smolvlm "What is in this picture?"` | `330 2232 2382 2291 351 253 2537 6644 30 378 2291 314 335 253 5562 2654 2376 30 378 2388 314 281 260 5060 1048 282 260 2443 30`, then the stop token 49279 |

The reference of the picture has one picture of 512 pixels on each side
for the model, as the tool gives it. It has no parts of the picture.

`scripts/ai-checkpoints check` downloads the checkpoint, checks the sums,
and compares the tokens and the scores with the reference. `logits.fern`
makes the comparison of the scores. `docs/AI-RUNTIME.md` has the details.

## The measurements

With `--stats`, the last line starts with `stats: ` and has `KEY=NUMBER`
parts. `bench.fern` runs a command many times and prints one record with
the median and the spread of each number:

```
fern -o bench bench.fern
./bench --runs 5 --fact model=SmolLM2-360M-Instruct ./ask --limit 32 --stats smollm2 "Explain what a fern is."
```

`turns.fern` measures the time to the first token of each turn of a
conversation. It measures each turn with the cache of the turn before it,
and with a new cache.

`docs/AI-BENCHMARKS.md` has the meaning of each key, the format of the
record, and the baseline.

## The test

`testdata/tiny` has a checkpoint with random weights: a model of two blocks
and a tokenizer of 491 tokens. Its text has no sense. `testdata/make.py`
makes it with the `transformers` library, and it writes the tokens of the
reference to `testdata/expected.txt`.

`TestAIAsk` in `internal/testing/e2e` builds the tool and runs it on that
checkpoint. The answers must have the tokens of the reference, with the
chat template and with `--raw`. The test also checks the stop token, the
usage message and the message for a file with a wrong sum. `TestAIBench`
runs `bench.fern` on the same checkpoint and checks the record.

`session_test.fern` checks `std/ai/session`, the model in its own process,
with the same checkpoint. One worker serves prompt after prompt, the worker
stops in one step, a cancel ends an answer, and a failure gives a message.
`TestAISession` builds and runs it.

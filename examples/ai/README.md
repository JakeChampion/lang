# A language model on this computer

`ask.fern` gives a question to a language model and prints the answer while
the model writes it. The model runs in the process of the tool. The tool
does not use the network.

The code of the model is in the standard library: `std/ai/files`, `std/ai/safetensors`,
`std/ai/tensor`, `std/ai/tokenizer`, `std/ai/decoder`, `std/ai/chat` and
`std/ai/generate`. `docs/AI-RUNTIME.md` has the design.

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
| `--system TEXT` | The system message is `TEXT`, not the message of the checkpoint. |
| `--raw` | The model reads the question with no chat template. |
| `--sums FILE` | The sums of the files come from `FILE`, in the form of `sha256sum`. Use it for a different checkpoint. |
| `--stats` | After the answer, print the times and the peak memory. |
| `--tokens` | After the answer, print the token numbers of the answer. |

The tool supports a checkpoint of the Llama family with a byte-level BPE
tokenizer and the ChatML template. For a part that it does not support, it
prints the name of the part and stops.

## The reference

With the checkpoint above, the answer is equal to greedy generation of the
`transformers` library (4.46.3), token for token.

| Call | Tokens of the answer |
| --- | --- |
| `./ask --tokens smollm2 "What is the capital of France?"` | `504 3575 282 4649 314 7042 30`, then the stop token 2 |
| `./ask --raw --limit 8 --tokens smollm2 "The capital of France is"` | `7042 30 198 198 38634 314 260 3575` |

A run with `--stats` on an x86-64 container with 4 cores, on 2026-12-22:
the load takes 1.0 s, a prompt of 37 tokens takes 8.2 s, and each token of
the answer takes 0.3 s. The peak memory is 1.9 GB.

## The test

`testdata/tiny` has a checkpoint with random weights: a model of two blocks
and a tokenizer of 491 tokens. Its text has no sense. `testdata/make.py`
makes it with the `transformers` library, and it writes the tokens of the
reference to `testdata/expected.txt`.

`TestAIAsk` in `internal/testing/e2e` builds the tool and runs it on that
checkpoint. The answers must have the tokens of the reference, with the
chat template and with `--raw`. The test also checks the stop token, the
usage message and the message for a file with a wrong sum.

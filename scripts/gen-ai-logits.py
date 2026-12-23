#!/usr/bin/env python3
"""Write the largest scores of a language model after each prompt.

    gen-ai-logits.py DIR PROMPT... > REFERENCE

DIR has the files of a checkpoint. The reference is the transformers
library, with the tokens of the tokenizers library. Each line of the output has a prompt, a tab, and the eight largest
scores after the prompt as TOKEN:SCORE parts, the largest first.
examples/ai/logits.fern compares a model in Fern with the output.
"""
import sys

import torch
from safetensors.torch import load_file
from tokenizers import Tokenizer
from transformers import AutoConfig, AutoModelForCausalLM


def loaded(directory):
    """The model of the directory, with its weights as 32-bit floats."""
    model = AutoModelForCausalLM.from_config(AutoConfig.from_pretrained(directory))
    state = {name: value.float() for name, value in load_file(directory + "/model.safetensors").items()}
    result = model.load_state_dict(state, strict=False)
    # The output layer shares the weights of the embedding.
    if result.unexpected_keys or [k for k in result.missing_keys if k != "lm_head.weight"]:
        sys.exit(f"the weights do not fit the model: {result}")
    model.tie_weights()
    return model.float().eval()


def main():
    directory, prompts = sys.argv[1], sys.argv[2:]
    if not prompts:
        sys.exit(__doc__)
    tokenizer = Tokenizer.from_file(directory + "/tokenizer.json")
    model = loaded(directory)
    for prompt in prompts:
        if "\t" in prompt or "\n" in prompt:
            sys.exit("a prompt must have no tab and no line break")
        ids = tokenizer.encode(prompt, add_special_tokens=False).ids
        with torch.no_grad():
            scores = model(torch.tensor([ids])).logits[0, -1]
        top = torch.topk(scores, 8)
        parts = [f"{token}:{score:.6f}" for score, token in zip(top.values.tolist(), top.indices.tolist())]
        print(prompt + "\t" + " ".join(parts))


if __name__ == "__main__":
    main()

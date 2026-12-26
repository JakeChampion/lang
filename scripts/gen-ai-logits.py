#!/usr/bin/env python3
"""Write the largest scores of a language model after each prompt.

    gen-ai-logits.py DIR PROMPT... > REFERENCE

DIR has the files of a checkpoint. The reference is the transformers
library, with the tokens of the tokenizers library. Each line of the output has a prompt, a tab, and the eight largest
scores after the prompt as TOKEN:SCORE parts, the largest first.
examples/ai/logits.fern compares a model in Fern with the output.
"""
import glob
import sys

import torch
from safetensors import safe_open
from tokenizers import Tokenizer
from transformers import AutoConfig, AutoModelForCausalLM


def loaded(directory):
    """The model of the directory, with its weights as 32-bit floats."""
    model = AutoModelForCausalLM.from_config(AutoConfig.from_pretrained(directory)).float()
    state = model.state_dict()
    found = set()
    # A large checkpoint has its weights in more than one file. One tensor
    # at a time keeps the memory near the size of the model.
    for path in sorted(glob.glob(glob.escape(directory) + "/model*.safetensors")):
        with safe_open(path, framework="pt") as file:
            names = file.keys()
            for name in names:
                if name not in state:
                    sys.exit(f"the model has no tensor {name}")
                with torch.no_grad():
                    state[name].copy_(file.get_tensor(name).float())
                found.add(name)
    # The output layer shares the weights of the embedding.
    missing = [name for name in state if name not in found and name != "lm_head.weight"]
    if missing:
        sys.exit(f"the files do not have the tensors {missing}")
    model.tie_weights()
    return model.eval()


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

# Makes the checkpoint of examples/ai/testdata/tiny and the tokens that the
# transformers library gives for it.
#
#   python3 examples/ai/testdata/make.py
#
# The model is a Llama model of two blocks with random weights. The
# tokenizer is the small tokenizer of scripts/gen-ai-tokenizer-vectors.py.
# The text of the model has no sense. The test needs only that the tool
# gives the tokens of the reference.
#
# It was run with torch 2.16.0, transformers 4.46.3 and tokenizers 0.21.4.
import hashlib
import importlib.util
import json
import os

import torch
from safetensors.torch import save_file
from transformers import LlamaConfig, LlamaForCausalLM

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "tiny")
END = 2
STEPS = 24
QUESTION = "What is a fern?"
SYSTEM = "You are a helpful AI assistant named SmolLM, trained by Hugging Face"


def tokenizer():
    path = os.path.join(HERE, "..", "..", "..", "scripts", "gen-ai-tokenizer-vectors.py")
    spec = importlib.util.spec_from_file_location("tokenizer_vectors", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.trained()


def greedy(model, ids):
    """The tokens with the largest score, to STEPS tokens or to the token END."""
    out = []
    with torch.no_grad():
        while len(out) < STEPS:
            row = model(torch.tensor([ids + out])).logits[0, -1]
            top = torch.topk(row, 2).values
            assert float(top[0] - top[1]) > 1e-3, "two scores are too near for a stable fixture"
            token = int(torch.argmax(row))
            if token == END:
                break
            out.append(token)
    return out


def main():
    os.makedirs(OUT, exist_ok=True)
    tok = tokenizer()
    tok.save(os.path.join(OUT, "tokenizer.json"))
    config = dict(vocab_size=tok.get_vocab_size(), hidden_size=24, num_hidden_layers=2, num_attention_heads=6, num_key_value_heads=2, intermediate_size=40, rms_norm_eps=1e-5, rope_theta=100000.0,
                  max_position_embeddings=256, hidden_act="silu", tie_word_embeddings=True, bos_token_id=1, eos_token_id=END, attention_bias=False, mlp_bias=False)
    torch.manual_seed(20261223)
    model = LlamaForCausalLM(LlamaConfig(**config))
    with torch.no_grad():
        for name, p in model.named_parameters():
            if "norm" in name:
                p.copy_(1.0 + 0.2 * torch.randn_like(p))
            else:
                p.copy_(0.3 * torch.randn_like(p))
    model.eval()
    state = {k: v.contiguous() for k, v in model.state_dict().items() if k != "lm_head.weight"}
    save_file(state, os.path.join(OUT, "model.safetensors"))
    with open(os.path.join(OUT, "config.json"), "w") as f:
        json.dump(dict(config, model_type="llama", architectures=["LlamaForCausalLM"]), f, indent=2)
        f.write("\n")
    with open(os.path.join(OUT, "generation_config.json"), "w") as f:
        json.dump(dict(bos_token_id=1, eos_token_id=END), f, indent=2)
        f.write("\n")
    names = ["config.json", "generation_config.json", "model.safetensors", "tokenizer.json"]
    with open(os.path.join(OUT, "SHA256SUMS"), "w") as f:
        for name in names:
            f.write(hashlib.sha256(open(os.path.join(OUT, name), "rb").read()).hexdigest() + "  " + name + "\n")
    chat = f"<|im_start|>system\n{SYSTEM}<|im_end|>\n<|im_start|>user\n{QUESTION}<|im_end|>\n<|im_start|>assistant\n"
    lines = []
    for label, text in (("chat", chat), ("raw", QUESTION)):
        ids = tok.encode(text, add_special_tokens=False).ids
        out = greedy(model, ids)
        lines.append(f"{label} prompt {len(ids)} tokens: " + " ".join(map(str, out)))
    with open(os.path.join(HERE, "expected.txt"), "w") as f:
        f.write("\n".join(lines) + "\n")
    print("\n".join(lines))


main()

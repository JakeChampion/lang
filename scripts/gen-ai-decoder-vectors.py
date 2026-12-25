# Makes tests/stdlib/ai_decoder_vectors.fern: a small Llama model and a
# small Qwen3 model with random weights, and the values that the
# transformers library gives for them.
#
#   python3 scripts/gen-ai-decoder-vectors.py > tests/stdlib/ai_decoder_vectors.fern
#   fern -fmt -w tests/stdlib/ai_decoder_vectors.fern
#
# It was run with torch 2.16.0, transformers 4.53.2 and safetensors.
import json

import torch
from safetensors.torch import save
from transformers import LlamaConfig, LlamaForCausalLM, Qwen3Config, Qwen3ForCausalLM

CONFIG = dict(vocab_size=64, hidden_size=24, num_hidden_layers=2, num_attention_heads=6, num_key_value_heads=2, intermediate_size=40, rms_norm_eps=1e-5, rope_theta=100000.0, max_position_embeddings=64, hidden_act="silu",
              tie_word_embeddings=True, bos_token_id=1, eos_token_id=2, attention_bias=False, mlp_bias=False)

# A head of the Qwen3 model has 8 values, which is not the hidden size
# divided by the heads. Qwen3-0.6B is such a model.
QWEN = dict(vocab_size=64, hidden_size=24, num_hidden_layers=2, num_attention_heads=6, num_key_value_heads=2, head_dim=8, intermediate_size=40, rms_norm_eps=1e-6, rope_theta=1000000, max_position_embeddings=64, hidden_act="silu",
            tie_word_embeddings=True, bos_token_id=1, eos_token_id=2, attention_bias=False)

TOKENS = [[1, 17, 5, 63, 0, 17, 42, 9, 2], [33]]

PROMPT = [1, 17, 5]

STEPS = 40


def floats(values):
    return "[" + ", ".join(repr(float(v)) + "f32" for v in values) + "]"


def randomized(model):
    with torch.no_grad():
        for name, p in model.named_parameters():
            # The norms start at 1. Random gains make the test see them.
            if "norm" in name:
                p.copy_(1.0 + 0.2 * torch.randn_like(p))
            else:
                p.copy_(0.3 * torch.randn_like(p))
    model.eval()
    return model


def emit(prefix, note, model, text):
    """The Fern functions of one model. Each name starts with `prefix`."""
    state = {k: v.contiguous() for k, v in model.state_dict().items() if k != "lm_head.weight"}
    print(f"// The config.json file of {note}.\npub function {prefix}config(): string {{\n  return \"" + text.replace("\\", "\\\\").replace('"', '\\"') + "\";\n}\n")
    print(f"// The safetensors file of {note}, in hexadecimal.\npub function {prefix}weights(): string {{\n  return \"" + save(state).hex() + "\";\n}\n")
    print(f"pub function {prefix}cases(): Case[] {{\n  return [")
    for tokens in TOKENS:
        # The library gives its last hidden state after the last norm, so
        # hooks take the rows after each block.
        rows = []
        hooks = [model.model.embed_tokens.register_forward_hook(lambda _m, _i, out: rows.append(out))]
        hooks += [layer.register_forward_hook(lambda _m, _i, out: rows.append(out[0] if isinstance(out, tuple) else out)) for layer in model.model.layers]
        with torch.no_grad():
            out = model(torch.tensor([tokens]))
        for hook in hooks:
            hook.remove()
        hidden = ", ".join(floats(h[0].flatten().tolist()) for h in rows)
        print(f"    Case {{ tokens: {tokens}, hidden: [{hidden}], logits: {floats(out.logits[0].flatten().tolist())} }},")
    print("  ];\n}\n")
    # The token with the largest score at each step. For equal scores,
    # torch.argmax and the Fern loop can give different tokens, so the
    # script refuses a step where the two largest scores are near.
    tokens = list(PROMPT)
    with torch.no_grad():
        for _ in range(STEPS):
            row = model(torch.tensor([tokens])).logits[0, -1]
            top = torch.topk(row, 2).values
            assert float(top[0] - top[1]) > 1e-3, "two scores are too near for a stable fixture"
            tokens.append(int(torch.argmax(row)))
    print(f"pub function {prefix}greedy(): Greedy {{\n  return Greedy {{ prompt: {PROMPT}, tokens: {tokens[len(PROMPT):]} }};\n}}\n")


def main():
    print("// Two small models with random weights, and the values that the\n// transformers library gives for them. scripts/gen-ai-decoder-vectors.py\n// makes this file. Do not edit it.\n")
    print("// One list of tokens, the rows after the embeddings and after each block,\n// and the scores.\npub struct Case { tokens: i32[], hidden: f32[][], logits: f32[] }\n")
    print("// The tokens with the largest score after `prompt`, one for each step.\npub struct Greedy { prompt: i32[], tokens: i32[] }\n")
    torch.manual_seed(20261222)
    llama = randomized(LlamaForCausalLM(LlamaConfig(**CONFIG)))
    emit("", "the Llama model", llama, json.dumps(dict(CONFIG, model_type="llama", architectures=["LlamaForCausalLM"]), separators=(",", ":")))
    torch.manual_seed(20261225)
    qwen = randomized(Qwen3ForCausalLM(Qwen3Config(**QWEN)))
    emit("qwen_", "the Qwen3 model", qwen, json.dumps(dict(QWEN, model_type="qwen3", architectures=["Qwen3ForCausalLM"]), separators=(",", ":")))


main()

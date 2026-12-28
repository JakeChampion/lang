# Makes the checkpoint of examples/ai/testdata/tiny-viewer and the tokens
# that the transformers library gives for it.
#
#   python3 examples/ai/testdata/make_viewer.py
#
# The model is an Idefics3 model with random weights: a vision encoder of
# two blocks, a connector, and a Llama model of two blocks. The tokenizer
# is the small tokenizer of scripts/gen-ai-tokenizer-vectors.py with the
# special tokens of a picture. The text of the model has no sense. The
# test needs only that std/ai/session gives the tokens of the reference.
#
# It was run with torch 2.16.0, transformers 4.46.3, tokenizers 0.21.4 and
# Pillow.
import hashlib
import importlib.util
import json
import os

import numpy as np
import torch
from PIL import Image
from safetensors.torch import save_file
from transformers import Idefics3Config, Idefics3ForConditionalGeneration

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "tiny-viewer")
PICTURE = os.path.join(HERE, "..", "checkpoints", "house.png")
STEPS = 12
SIDE = 16
ROWS = 4
FIRST = "What is in this picture?"
SAID = "A fern."
SECOND = "Why?"


def tokenizer():
    path = os.path.join(HERE, "..", "..", "..", "scripts", "gen-ai-tokenizer-vectors.py")
    spec = importlib.util.spec_from_file_location("tokenizer_vectors", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    tok = module.trained()
    tok.add_special_tokens(["<fake_token_around_image>", "<global-img>", "<image>", "<end_of_utterance>"])
    return tok


def shown(text):
    """The text with the marks of one picture in the place of <image>."""
    return text.replace("<image>", "<fake_token_around_image><global-img>" + "<image>" * ROWS + "<fake_token_around_image>")


def pixels_of(rgb):
    return ((torch.from_numpy(rgb.copy()).permute(2, 0, 1).float() * 0.00392156862745098 - 0.5) / 0.5)[None, None]


def greedy(model, ids, pixels, end, mark):
    """The tokens with the largest score, to STEPS tokens or to the token `end`."""
    out = []
    with torch.no_grad():
        while len(out) < STEPS:
            tokens = torch.tensor([ids + out])
            row = (model(input_ids=tokens, pixel_values=pixels) if pixels is not None else model(input_ids=tokens)).logits[0, -1]
            top = torch.topk(row, 2).values
            assert float(top[0] - top[1]) > 1e-3, "two scores are too near for a stable fixture"
            token = int(torch.argmax(row))
            assert token != mark, "the model wrote a mark"
            if token == end:
                break
            out.append(token)
    assert len(out) >= 4, "the fixture has too few steps"
    return out


def main():
    os.makedirs(OUT, exist_ok=True)
    tok = tokenizer()
    tok.save(os.path.join(OUT, "tokenizer.json"))
    mark = tok.token_to_id("<image>")
    end = tok.token_to_id("<end_of_utterance>")
    text = dict(model_type="llama", vocab_size=tok.get_vocab_size(), hidden_size=24, num_hidden_layers=2, num_attention_heads=6, num_key_value_heads=2,
                intermediate_size=40, rms_norm_eps=1e-5, rope_theta=100000.0, max_position_embeddings=256, hidden_act="silu", tie_word_embeddings=False,
                bos_token_id=1, eos_token_id=end, pad_token_id=2, attention_bias=False, mlp_bias=False)
    vision = dict(hidden_size=16, num_hidden_layers=2, num_attention_heads=2, intermediate_size=24, image_size=SIDE, patch_size=4, num_channels=3,
                  layer_norm_eps=1e-6, hidden_act="gelu_pytorch_tanh")
    config = dict(model_type="idefics3", image_token_id=mark, scale_factor=2, text_config=text, vision_config=vision)
    torch.manual_seed(20261229)
    model = Idefics3ForConditionalGeneration(Idefics3Config(**config))
    with torch.no_grad():
        for name, p in model.named_parameters():
            if "norm" in name and name.endswith("weight"):
                p.copy_(1.0 + 0.2 * torch.randn_like(p))
            else:
                p.copy_(0.3 * torch.randn_like(p))
        # A low score for the mark, so that the model does not write it.
        model.lm_head.weight[mark].zero_()
    model.eval()
    save_file({k: v.contiguous() for k, v in model.state_dict().items()}, os.path.join(OUT, "model.safetensors"))
    with open(os.path.join(OUT, "config.json"), "w") as f:
        json.dump(config, f, indent=2)
        f.write("\n")
    with open(os.path.join(OUT, "generation_config.json"), "w") as f:
        json.dump(dict(bos_token_id=1, eos_token_id=end), f, indent=2)
        f.write("\n")
    names = ["config.json", "generation_config.json", "model.safetensors", "tokenizer.json"]
    with open(os.path.join(OUT, "SHA256SUMS"), "w") as f:
        for name in names:
            f.write(hashlib.sha256(open(os.path.join(OUT, name), "rb").read()).hexdigest() + "  " + name + "\n")
    house = pixels_of(np.asarray(Image.open(PICTURE).convert("RGB").resize((SIDE, SIDE), Image.LANCZOS)))
    # A second picture, which the test makes with the same numbers.
    y, x = np.mgrid[0:SIDE, 0:SIDE]
    other = pixels_of(np.stack([x * 16, y * 16, (x + y) * 8], axis=-1).astype(np.uint8))
    first = "<|im_start|>User:<image>" + FIRST + "<end_of_utterance>\nAssistant:"
    second = "<|im_start|>User:<image>" + FIRST + "<end_of_utterance>\nAssistant: " + SAID + "<end_of_utterance>\nUser: " + SECOND + "<end_of_utterance>\nAssistant:"
    plain = "<|im_start|>User: " + FIRST + "<end_of_utterance>\nAssistant:"
    lines = []
    for label, prompt, pixels in (("first", shown(first), house), ("second", shown(second), house), ("other", shown(first), other), ("plain", plain, None)):
        ids = tok.encode(prompt, add_special_tokens=False).ids
        out = greedy(model, ids, pixels, end, mark)
        lines.append(f"{label} prompt {len(ids)} tokens: " + " ".join(map(str, out)))
    with open(os.path.join(HERE, "viewer-expected.txt"), "w") as f:
        f.write("\n".join(lines) + "\n")
    print("\n".join(lines))


main()

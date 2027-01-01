# Makes the checkpoint of examples/ai/testdata/tiny-finder and the scores
# that the transformers library gives for it.
#
#   python3 examples/ai/testdata/make_finder.py
#
# The model is a CLIP model with random weights, and the tokenizer is the
# small tokenizer of scripts/gen-ai-tokenizer-vectors.py with the form of
# CLIP. The scores have no sense. The test needs only that the files of a
# checkpoint give the scores of the reference.
#
# It was run with torch 2.16.0, transformers 5.27.1, tokenizers 0.23.3 and
# Pillow.
import importlib.util
import json
import os

import numpy as np
import torch
from PIL import Image
from safetensors.torch import save_file
from transformers import CLIPConfig, CLIPModel

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "tiny-finder")
PICTURE = os.path.join(HERE, "..", "checkpoints", "house.png")
SIDE = 16
TEXTS = ["A red house", "the quick brown fox", ""]


def tokenizer():
    path = os.path.join(HERE, "..", "..", "..", "scripts", "gen-ai-tokenizer-vectors.py")
    spec = importlib.util.spec_from_file_location("tokenizer_vectors", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.clip_form()


def randomized(model):
    with torch.no_grad():
        for name, p in model.named_parameters():
            if "norm" in name and name.endswith("weight"):
                p.copy_(1.0 + 0.2 * torch.randn_like(p))
            else:
                p.copy_(0.3 * torch.randn_like(p))
    model.eval()
    return model


def unit(row):
    return row / row.norm()


def main():
    torch.manual_seed(20261231)
    tok = tokenizer()
    vision = dict(model_type="clip_vision_model", hidden_size=32, num_hidden_layers=2, num_attention_heads=2, intermediate_size=64, image_size=SIDE, patch_size=8,
                  num_channels=3, layer_norm_eps=1e-5, hidden_act="gelu")
    text = dict(model_type="clip_text_model", vocab_size=tok.get_vocab_size(), hidden_size=16, num_hidden_layers=1, num_attention_heads=2, intermediate_size=24,
                layer_norm_eps=1e-5, max_position_embeddings=24, hidden_act="gelu")
    config = dict(model_type="clip", projection_dim=16, vision_config=vision, text_config=text)
    model = randomized(CLIPModel(CLIPConfig(**config)))
    os.makedirs(OUT, exist_ok=True)
    with open(os.path.join(OUT, "config.json"), "w") as f:
        json.dump(config, f, indent=1)
        f.write("\n")
    tok.save(os.path.join(OUT, "tokenizer.json"), pretty=False)
    state = {k: v.contiguous() for k, v in model.state_dict().items()}
    # Many checkpoints have this tensor of whole numbers, which the model
    # does not use.
    state["text_model.embeddings.position_ids"] = torch.arange(24)[None]
    save_file(state, os.path.join(OUT, "model.safetensors"), metadata={"format": "pt"})

    image = Image.open(PICTURE).convert("RGB").resize((SIDE, SIDE), Image.BICUBIC)
    pixels = torch.from_numpy(np.asarray(image).copy()).permute(2, 0, 1).float() / 255
    pixels = (pixels - torch.tensor([0.48145466, 0.4578275, 0.40821073])[:, None, None]) / torch.tensor([0.26862954, 0.26130258, 0.27577711])[:, None, None]
    with open(os.path.join(HERE, "finder-expected.txt"), "w") as f, torch.no_grad():
        seen = unit(model.visual_projection(model.vision_model(pixel_values=pixels[None]).pooler_output)[0])
        for words in TEXTS:
            ids = tok.encode(words).ids
            hidden = model.text_model(input_ids=torch.tensor([ids]), attention_mask=torch.ones(1, len(ids), dtype=torch.long)).last_hidden_state
            f.write(f"{1000 * float(unit(model.text_projection(hidden[0, -1])) @ seen):.2f}\t{words}\n")


main()

# Makes tests/stdlib/ai_clip_vectors.fern: a small CLIP model with random
# weights, the rows that the transformers library gives for it, and
# pictures that Pillow changed in size and cut.
#
#   python3 scripts/gen-ai-clip-vectors.py > tests/stdlib/ai_clip_vectors.fern
#   fern -fmt -w tests/stdlib/ai_clip_vectors.fern
#
# It was run with torch 2.16.0, transformers 5.27.1, Pillow and safetensors.
import json

import numpy as np
import torch
from PIL import Image
from safetensors.torch import save
from transformers import CLIPConfig, CLIPModel

MEAN = [0.48145466, 0.4578275, 0.40821073]
SPREAD = [0.26862954, 0.26130258, 0.27577711]

# A width of 32, so that `in_blocks` changes the matrices of the pictures.
VISION = dict(model_type="clip_vision_model", hidden_size=32, num_hidden_layers=2, num_attention_heads=4, intermediate_size=32, image_size=16, patch_size=4,
              num_channels=3, layer_norm_eps=1e-5, hidden_act="gelu")

TEXT = dict(model_type="clip_text_model", vocab_size=40, hidden_size=16, num_hidden_layers=2, num_attention_heads=2, intermediate_size=24, layer_norm_eps=1e-5,
            max_position_embeddings=8, hidden_act="gelu", bos_token_id=38, eos_token_id=39, pad_token_id=1)

TEXTS = [[38, 39], [38, 5, 39], [38, 7, 1, 7, 30, 2, 11, 39]]

# The width and the height of a picture, and the side of its square.
SIZES = [(23, 17, 8), (5, 7, 16), (16, 40, 16), (9, 9, 9)]


def floats(values):
    return "[" + ", ".join(repr(float(v)) + "f32" for v in values) + "]"


def quoted(text):
    return '"' + text.replace("\\", "\\\\").replace('"', '\\"') + '"'


def randomized(model):
    with torch.no_grad():
        for name, p in model.named_parameters():
            # The norms start at 1. Random gains make the test see them.
            if "norm" in name and name.endswith("weight"):
                p.copy_(1.0 + 0.2 * torch.randn_like(p))
            else:
                p.copy_(0.3 * torch.randn_like(p))
    model.eval()
    return model


def model_parts(rng):
    config = dict(model_type="clip", projection_dim=12, vision_config=VISION, text_config=TEXT)
    model = randomized(CLIPModel(CLIPConfig(**config)))
    side = VISION["image_size"]
    rgb = rng.integers(0, 256, size=(side, side, 3), dtype=np.uint8)
    pixels = torch.from_numpy(rgb).permute(2, 0, 1).float() / 255
    pixels = (pixels - torch.tensor(MEAN)[:, None, None]) / torch.tensor(SPREAD)[:, None, None]
    print("// The config.json file of the model.\npub function config(): string {\n  " + quoted(json.dumps(config, separators=(",", ":"))) + "\n}\n")
    state = {k: v.contiguous() for k, v in model.state_dict().items()}
    print("// The safetensors file of the model, in hexadecimal.\npub function weights(): string {\n  \"" + save(state).hex() + "\"\n}\n")
    print("// A picture of 16 by 16 pixels, three bytes for each pixel, in hexadecimal.\npub function picture(): string {\n  \"" + rgb.tobytes().hex() + "\"\n}\n")
    with torch.no_grad():
        row = model.visual_projection(model.vision_model(pixel_values=pixels[None]).pooler_output)[0]
        print("// The row of the picture, with the length 1.\npub function row(): f32[] {\n  " + floats((row / row.norm()).tolist()) + "\n}\n")
        print("// The tokens of a text and its row, with the length 1.\npub struct Text { ids: i32[], row: f32[] }\n\npub function texts(): Text[] {\n  [")
        for ids in TEXTS:
            hidden = model.text_model(input_ids=torch.tensor([ids]), attention_mask=torch.ones(1, len(ids), dtype=torch.long)).last_hidden_state
            row = model.text_projection(hidden[0, -1])
            print(f"    Text {{ ids: {ids}, row: {floats((row / row.norm()).tolist())} }},")
        print("  ]\n}\n")


def sizes(rng):
    print("// A picture of `width` by `height` pixels, and the square of `side`\n// pixels from its middle, after Pillow gave its shorter side `side` pixels\n// with the cubic filter. The two pictures are in hexadecimal.\npub struct Cut { width: i32, height: i32, side: i32, from: string, to: string }\n")
    print("pub function cuts(): Cut[] {\n  [")
    for width, height, side in SIZES:
        # A smooth picture with noise, as a photograph is.
        y, x = np.mgrid[0:height, 0:width]
        base = np.stack([x * 255 / width, y * 255 / height, (x + y) * 255 / (width + height)], axis=-1)
        rgb = np.clip(base + rng.normal(0, 40, size=base.shape), 0, 255).astype(np.uint8)
        short = min(width, height)
        wide, high = side * width // short, side * height // short
        left, top = (wide - side) // 2, (high - side) // 2
        to = np.asarray(Image.fromarray(rgb, "RGB").resize((wide, high), Image.BICUBIC).crop((left, top, left + side, top + side)))
        print(f"    Cut {{ width: {width}, height: {height}, side: {side}, from: \"{rgb.tobytes().hex()}\", to: \"{to.tobytes().hex()}\" }},")
    print("  ]\n}")


def main():
    print("// A small CLIP model with random weights, and the rows that the\n// transformers library gives for it. scripts/gen-ai-clip-vectors.py makes\n// this file. Do not edit it.\n")
    torch.manual_seed(20261231)
    rng = np.random.default_rng(20261231)
    model_parts(rng)
    sizes(rng)


main()

# Makes tests/stdlib/ai_picture_vectors.fern: a small Idefics3 model with
# random weights, the values that the transformers library gives for it,
# and pictures that Pillow changed in size.
#
#   python3 scripts/gen-ai-picture-vectors.py > tests/stdlib/ai_picture_vectors.fern
#   fern -fmt -w tests/stdlib/ai_picture_vectors.fern
#
# It was run with torch 2.16.0, transformers 4.46.3, Pillow and safetensors.
import json

import numpy as np
import torch
from PIL import Image
from safetensors.torch import save
from transformers import Idefics3Config, Idefics3ForConditionalGeneration

MARK = 60

TEXT = dict(model_type="llama", vocab_size=64, hidden_size=24, num_hidden_layers=2, num_attention_heads=6, num_key_value_heads=2, intermediate_size=40,
            rms_norm_eps=1e-5, rope_theta=100000.0, max_position_embeddings=64, hidden_act="silu", tie_word_embeddings=False, bos_token_id=1, eos_token_id=2,
            pad_token_id=2, attention_bias=False, mlp_bias=False)

VISION = dict(hidden_size=16, num_hidden_layers=2, num_attention_heads=2, intermediate_size=24, image_size=16, patch_size=4, num_channels=3,
              layer_norm_eps=1e-6, hidden_act="gelu_pytorch_tanh")

# The 4 marks are the 4 rows of the picture.
TOKENS = [1, 5, MARK, MARK, MARK, MARK, 7, 9]

STEPS = 12

# The width and the height of a picture, and the side of its square.
SIZES = [(23, 17, 8), (5, 7, 16), (16, 40, 16), (64, 16, 16)]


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
    config = dict(model_type="idefics3", image_token_id=MARK, scale_factor=2, text_config=TEXT, vision_config=VISION)
    model = randomized(Idefics3ForConditionalGeneration(Idefics3Config(**config)))
    # A score of 0 for the mark, so that the model does not write it often.
    with torch.no_grad():
        model.lm_head.weight[MARK].zero_()
    side = VISION["image_size"]
    rgb = rng.integers(0, 256, size=(side, side, 3), dtype=np.uint8)
    pixels = (torch.from_numpy(rgb).permute(2, 0, 1).float() * 0.00392156862745098 - 0.5) / 0.5
    with torch.no_grad():
        seen = model.model.vision_model(pixel_values=pixels[None]).last_hidden_state
        rows = model.model.connector(seen)
    print("// The config.json file of the model.\npub function config(): string {\n  return " + quoted(json.dumps(config, separators=(",", ":"))) + ";\n}\n")
    state = {k: v.contiguous() for k, v in model.state_dict().items()}
    print("// The safetensors file of the model, in hexadecimal.\npub function weights(): string {\n  return \"" + save(state).hex() + "\";\n}\n")
    print("// A picture of 16 by 16 pixels, three bytes for each pixel, in hexadecimal.\npub function picture(): string {\n  return \"" + rgb.tobytes().hex() + "\";\n}\n")
    print("// The rows of the encoder for the picture.\npub function seen(): f32[] {\n  return " + floats(seen.flatten().tolist()) + ";\n}\n")
    print("// The rows of the connector for the picture.\npub function rows(): f32[] {\n  return " + floats(rows.flatten().tolist()) + ";\n}\n")
    # The token with the largest score at each step, up to STEPS steps. The
    # script refuses a step where the two largest scores are near.
    tokens = list(TOKENS)
    first = None
    with torch.no_grad():
        for _ in range(STEPS):
            row = model(input_ids=torch.tensor([tokens]), pixel_values=pixels[None, None]).logits[0, -1]
            if first is None:
                first = row
            top = torch.topk(row, 2).values
            assert float(top[0] - top[1]) > 1e-3, "two scores are too near for a stable fixture"
            # A mark that the model writes has no row of the picture.
            if int(torch.argmax(row)) == MARK:
                break
            tokens.append(int(torch.argmax(row)))
    assert len(tokens) >= len(TOKENS) + 6, "the fixture has too few steps"
    print(f"// The tokens of a question, with one mark for each row of the picture.\npub function tokens(): i32[] {{\n  return {TOKENS};\n}}\n")
    print("// The scores after the tokens.\npub function scores(): f32[] {\n  return " + floats(first.tolist()) + ";\n}\n")
    print(f"// The tokens with the largest score, one for each step.\npub function greedy(): i32[] {{\n  return {tokens[len(TOKENS):]};\n}}\n")


def sizes(rng):
    print("// A picture of `width` by `height` pixels, and the square of `side`\n// pixels that Pillow makes from it with its Lanczos filter. The two\n// pictures are in hexadecimal.\npub struct Sized { width: i32, height: i32, side: i32, from: string, to: string }\n")
    print("pub function sized(): Sized[] {\n  return [")
    for width, height, side in SIZES:
        # A smooth picture with noise, as a photograph is.
        y, x = np.mgrid[0:height, 0:width]
        base = np.stack([x * 255 / width, y * 255 / height, (x + y) * 255 / (width + height)], axis=-1)
        rgb = np.clip(base + rng.normal(0, 40, size=base.shape), 0, 255).astype(np.uint8)
        to = np.asarray(Image.fromarray(rgb, "RGB").resize((side, side), Image.LANCZOS))
        print(f"    Sized {{ width: {width}, height: {height}, side: {side}, from: \"{rgb.tobytes().hex()}\", to: \"{to.tobytes().hex()}\" }},")
    print("  ];\n}")


def main():
    print("// A small model that reads pictures, with random weights, and the values\n// that the transformers library gives for it. scripts/gen-ai-picture-vectors.py\n// makes this file. Do not edit it.\n")
    torch.manual_seed(20261228)
    rng = np.random.default_rng(20261228)
    model_parts(rng)
    sizes(rng)


main()

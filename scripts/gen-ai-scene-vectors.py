# Makes tests/stdlib/ai_scene_vectors.fern: a small Qwen3-VL model with
# random weights, the values that the transformers library gives for it,
# and pictures that Pillow changed in size.
#
#   python3 scripts/gen-ai-scene-vectors.py > tests/stdlib/ai_scene_vectors.fern
#   fern -fmt -w tests/stdlib/ai_scene_vectors.fern
#
# It was run with torch 2.16.0, transformers 5.27.1, Pillow and safetensors.
import json

import numpy as np
import torch
from PIL import Image
from safetensors.torch import save
from transformers import Qwen3VLConfig, Qwen3VLForConditionalGeneration

MARK = 60
PATCH = 4
GROUP = 2
# The rows and the columns of the squares of the picture.
HIGH, WIDE = 4, 6
STEPS = 10

TEXT = dict(model_type="qwen3_vl_text", vocab_size=64, hidden_size=24, head_dim=12, num_hidden_layers=3, num_attention_heads=4, num_key_value_heads=2,
            intermediate_size=40, rms_norm_eps=1e-6, rope_theta=10000.0, max_position_embeddings=64, hidden_act="silu", tie_word_embeddings=True,
            bos_token_id=1, eos_token_id=2, attention_bias=False, rope_scaling=dict(mrope_interleaved=True, mrope_section=[2, 2, 2], rope_type="default"))

VISION = dict(model_type="qwen3_vl", hidden_size=16, depth=3, num_heads=2, intermediate_size=24, patch_size=PATCH, spatial_merge_size=GROUP, temporal_patch_size=2,
              in_channels=3, num_position_embeddings=9, out_hidden_size=24, deepstack_visual_indexes=[0, 2], hidden_act="gelu_pytorch_tanh")

ROWS = HIGH * WIDE // GROUP // GROUP
TOKENS = [1, 5] + [MARK] * ROWS + [7, 9, 11]

# The width and the height of a picture, and those of the picture that
# Pillow makes with its cubic filter.
SIZES = [(23, 17, 16, 8), (5, 7, 8, 16), (40, 16, 16, 16)]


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
    return model.float().eval()


def squares(rgb):
    """The values of the squares as the image processor gives them: a group of squares together, and each square two times."""
    x = (torch.from_numpy(rgb.copy()).permute(2, 0, 1).float() * 0.00392156862745098 - 0.5) / 0.5
    high, wide = x.shape[1] // PATCH, x.shape[2] // PATCH
    x = x[None].expand(2, -1, -1, -1).reshape(2, 3, high // GROUP, GROUP, PATCH, wide // GROUP, GROUP, PATCH)
    return x.permute(2, 5, 3, 6, 1, 0, 4, 7).reshape(high * wide, 3 * 2 * PATCH * PATCH)


def model_parts(rng):
    config = dict(model_type="qwen3_vl", image_token_id=MARK, vision_start_token_id=61, vision_end_token_id=62, video_token_id=63, tie_word_embeddings=True,
                  text_config=TEXT, vision_config=VISION)
    model = randomized(Qwen3VLForConditionalGeneration(Qwen3VLConfig(**json.loads(json.dumps(config)))))
    rgb = rng.integers(0, 256, size=(HIGH * PATCH, WIDE * PATCH, 3), dtype=np.uint8)
    pixels = squares(rgb)
    grid = torch.tensor([[1, HIGH, WIDE]])
    with torch.no_grad():
        view = model.model.visual(pixels, grid_thw=grid)
    print("// The config.json file of the model.\npub function config(): string {\n  return " + quoted(json.dumps(config, separators=(",", ":"))) + ";\n}\n")
    state = {k: v.contiguous().clone() for k, v in model.state_dict().items() if k != "lm_head.weight"}
    print("// The safetensors file of the model, in hexadecimal.\npub function weights(): string {\n  return \"" + save(state).hex() + "\";\n}\n")
    print(f"// A picture of {WIDE * PATCH} by {HIGH * PATCH} pixels, three bytes for each pixel, in hexadecimal.\npub function picture(): string {{\n  return \"" + rgb.tobytes().hex() + "\";\n}\n")
    print("// The rows of the last merger for the picture.\npub function rows(): f32[] {\n  return " + floats(view.pooler_output.flatten().tolist()) + ";\n}\n")
    print("// The rows of each merger of a block for the picture.\npub function more(): f32[][] {\n  return [" + ", ".join(floats(m.flatten().tolist()) for m in view.deepstack_features) + "];\n}\n")
    tokens = list(TOKENS)
    first = None
    with torch.no_grad():
        for _ in range(STEPS):
            ids = torch.tensor([tokens])
            # The library must see one picture only, so a mark that the
            # model wrote is text.
            kinds = torch.zeros_like(ids)
            kinds[0, 2:2 + ROWS] = 1
            row = model(input_ids=ids, pixel_values=pixels, image_grid_thw=grid, mm_token_type_ids=kinds).logits[0, -1]
            if first is None:
                first = row
            top = torch.topk(row, 2).values
            assert float(top[0] - top[1]) > 1e-3, "two scores are too near for a stable fixture"
            if int(torch.argmax(row)) == MARK:
                break
            tokens.append(int(torch.argmax(row)))
    assert len(tokens) >= len(TOKENS) + 6, "the fixture has too few steps"
    print(f"// The tokens of a question, with one mark for each row of the picture.\npub function tokens(): i32[] {{\n  return {TOKENS};\n}}\n")
    print("// The scores after the tokens.\npub function scores(): f32[] {\n  return " + floats(first.tolist()) + ";\n}\n")
    print(f"// The tokens with the largest score, one for each step.\npub function greedy(): i32[] {{\n  return {tokens[len(TOKENS):]};\n}}\n")


def sizes(rng):
    print("// A picture of `width` by `height` pixels, and the picture of `wide` by\n// `high` pixels that Pillow makes from it with its cubic filter. The two\n// pictures are in hexadecimal.\npub struct Resized { width: i32, height: i32, wide: i32, high: i32, from: string, to: string }\n")
    print("pub function resized(): Resized[] {\n  return [")
    for width, height, wide, high in SIZES:
        y, x = np.mgrid[0:height, 0:width]
        base = np.stack([x * 255 / width, y * 255 / height, (x + y) * 255 / (width + height)], axis=-1)
        rgb = np.clip(base + rng.normal(0, 40, size=base.shape), 0, 255).astype(np.uint8)
        to = np.asarray(Image.fromarray(rgb, "RGB").resize((wide, high), Image.BICUBIC))
        print(f"    Resized {{ width: {width}, height: {height}, wide: {wide}, high: {high}, from: \"{rgb.tobytes().hex()}\", to: \"{to.tobytes().hex()}\" }},")
    print("  ];\n}")


def main():
    print("// A small model that reads pictures of any shape, with random weights, and\n// the values that the transformers library gives for it.\n// scripts/gen-ai-scene-vectors.py makes this file. Do not edit it.\n")
    torch.manual_seed(20261230)
    rng = np.random.default_rng(20261230)
    model_parts(rng)
    sizes(rng)


main()

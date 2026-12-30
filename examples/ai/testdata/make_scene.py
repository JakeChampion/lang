# Makes the checkpoint of examples/ai/testdata/tiny-scene and the tokens
# that the transformers library gives for it.
#
#   python3 examples/ai/testdata/make_scene.py
#
# The model is a Qwen3-VL model with random weights: a vision encoder of
# two blocks and a language model of two blocks. The tokenizer is the small
# tokenizer of scripts/gen-ai-tokenizer-vectors.py with the special tokens
# of a picture. The text of the model has no sense. The test needs only
# that std/ai/session gives the tokens of the reference.
#
# It was run with torch 2.16.0, transformers 5.27.1, tokenizers and Pillow.
import hashlib
import importlib.util
import json
import os

import torch
from PIL import Image
from safetensors.torch import save_file
from transformers import Qwen3VLConfig, Qwen3VLForConditionalGeneration
from transformers.models.qwen2_vl.image_processing_pil_qwen2_vl import Qwen2VLImageProcessorPil

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "tiny-scene")
PICTURE = os.path.join(HERE, "..", "checkpoints", "house.png")
STEPS = 12
FIRST = "What is in this picture?"
SAID = "A fern."
SECOND = "Why?"
# The most pixels of `files.MOST_PIXELS`.
MOST = 262144


def tokenizer():
    path = os.path.join(HERE, "..", "..", "..", "scripts", "gen-ai-tokenizer-vectors.py")
    spec = importlib.util.spec_from_file_location("tokenizer_vectors", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    tok = module.trained()
    tok.add_special_tokens(["<|vision_start|>", "<|vision_end|>", "<|image_pad|>"])
    return tok


def main():
    os.makedirs(OUT, exist_ok=True)
    tok = tokenizer()
    tok.save(os.path.join(OUT, "tokenizer.json"))
    mark = tok.token_to_id("<|image_pad|>")
    end = tok.token_to_id("<|im_end|>")
    text = dict(model_type="qwen3_vl_text", vocab_size=tok.get_vocab_size(), hidden_size=24, head_dim=12, num_hidden_layers=2, num_attention_heads=4,
                num_key_value_heads=2, intermediate_size=40, rms_norm_eps=1e-6, rope_theta=10000.0, max_position_embeddings=512, hidden_act="silu",
                tie_word_embeddings=False, bos_token_id=1, eos_token_id=end, attention_bias=False,
                rope_scaling=dict(mrope_interleaved=True, mrope_section=[2, 2, 2], rope_type="default"))
    vision = dict(model_type="qwen3_vl", hidden_size=8, depth=2, num_heads=2, intermediate_size=16, patch_size=16, spatial_merge_size=2, temporal_patch_size=2,
                  in_channels=3, num_position_embeddings=16, out_hidden_size=24, deepstack_visual_indexes=[0], hidden_act="gelu_pytorch_tanh")
    config = dict(model_type="qwen3_vl", image_token_id=mark, vision_start_token_id=tok.token_to_id("<|vision_start|>"),
                  vision_end_token_id=tok.token_to_id("<|vision_end|>"), tie_word_embeddings=False, text_config=text, vision_config=vision)
    torch.manual_seed(20261230)
    model = Qwen3VLForConditionalGeneration(Qwen3VLConfig(**json.loads(json.dumps(config))))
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
    for name, value in (("config.json", config), ("generation_config.json", dict(bos_token_id=1, eos_token_id=end))):
        with open(os.path.join(OUT, name), "w") as f:
            json.dump(value, f, indent=2)
            f.write("\n")
    with open(os.path.join(OUT, "SHA256SUMS"), "w") as f:
        for name in ("config.json", "generation_config.json", "model.safetensors", "tokenizer.json"):
            f.write(hashlib.sha256(open(os.path.join(OUT, name), "rb").read()).hexdigest() + "  " + name + "\n")
    images = Qwen2VLImageProcessorPil(patch_size=16, merge_size=2, temporal_patch_size=2, size=dict(shortest_edge=65536, longest_edge=MOST), image_mean=[0.5] * 3, image_std=[0.5] * 3)
    seen = dict(images(images=[Image.open(PICTURE).convert("RGB")], return_tensors="pt"))
    rows = int(seen["image_grid_thw"].prod()) // 4
    first = "<|im_start|>user\n<|vision_start|>" + "<|image_pad|>" * rows + "<|vision_end|>" + FIRST + "<|im_end|>\n<|im_start|>assistant\n"
    second = first + SAID + "<|im_end|>\n<|im_start|>user\n" + SECOND + "<|im_end|>\n<|im_start|>assistant\n"
    lines = []
    for label, prompt in (("first", first), ("second", second)):
        ids = tok.encode(prompt, add_special_tokens=False).ids
        out = []
        with torch.no_grad():
            while len(out) < STEPS:
                tokens = torch.tensor([ids + out])
                row = model(input_ids=tokens, mm_token_type_ids=(tokens == mark).long(), **seen).logits[0, -1]
                top = torch.topk(row, 2).values
                assert float(top[0] - top[1]) > 1e-3, "two scores are too near for a stable fixture"
                token = int(torch.argmax(row))
                assert token != mark, "the model wrote a mark"
                if token == end:
                    break
                out.append(token)
        assert len(out) >= 4, "the fixture has too few steps"
        lines.append(f"{label} prompt {len(ids)} tokens: " + " ".join(map(str, out)))
    with open(os.path.join(HERE, "scene-expected.txt"), "w") as f:
        f.write("\n".join(lines) + "\n")
    print("\n".join(lines))


main()

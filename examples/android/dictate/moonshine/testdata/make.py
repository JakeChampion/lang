# Makes the files of moonshine_test.fern with the reference implementation
# of the Moonshine streaming model. Each model is small and has random
# weights. Each JSON file has the values that the reference gives for one
# piece of audio.
#
# - tiny.safetensors and golden.json: an encoder and a decoder of one size.
# - uneven.safetensors and uneven.json: an encoder that is not the size of
#   the decoder, as in the small and the medium models.
#
#   python make.py OUT_DIR
#
# It was run with torch 2.16.0 and transformers 5.28.0.dev0.
import sys, json, math, torch
from transformers import MoonshineStreamingForConditionalGeneration, MoonshineStreamingConfig
from safetensors.torch import save_file
out = sys.argv[1]

def make(weights, golden, seed, ears, heads):
    torch.manual_seed(seed)
    enc = dict(hidden_size=ears, intermediate_size=48, num_hidden_layers=2, num_attention_heads=heads, num_key_value_heads=heads,
               head_dim=8, sliding_windows=[[4, 2], [4, 0]], max_position_embeddings=64)
    cfg = MoonshineStreamingConfig(encoder_config=enc, hidden_size=24, intermediate_size=48, num_hidden_layers=2,
                                   num_attention_heads=3, num_key_value_heads=3, head_dim=8, vocab_size=48,
                                   max_position_embeddings=64, encoder_hidden_size=ears, bos_token_id=1, eos_token_id=2, pad_token_id=0, decoder_start_token_id=1)
    m = MoonshineStreamingForConditionalGeneration(cfg).eval()
    with torch.no_grad():
        for n, p in m.named_parameters():
            p.copy_(torch.randn_like(p) * 0.35)
    save_file({k: v.contiguous() for k, v in m.state_dict().items()}, out + "/" + weights)
    n = 80 * 24
    audio = torch.tensor([[((i * 37 % 201) - 100) / 250.0 * math.sin(i / 9.0) for i in range(n)]], dtype=torch.float32)
    mask = torch.ones(1, n, dtype=torch.long)
    with torch.no_grad():
        e = m.model.encoder(audio, attention_mask=mask)
        h = e.last_hidden_state
        ids = [1]
        first = None
        for step in range(10):
            d = m.model.decoder(input_ids=torch.tensor([ids]), encoder_hidden_states=h.clone(), encoder_attention_mask=e.attention_mask)
            lg = m.proj_out(d.last_hidden_state)[0, -1]
            if first is None: first = lg
            ids.append(int(lg.argmax()))
    json.dump({"encoder_shape": list(h.shape), "encoder": [round(float(x), 6) for x in h.flatten()],
               "first_logits": [round(float(x), 5) for x in first], "last_logits": [round(float(x), 5) for x in lg], "ids": ids}, open(out + "/" + golden, "w"))
    print(weights, h.shape, ids, [k for k in m.state_dict() if "decoder.proj" in k])

make("tiny.safetensors", "golden.json", 7, 24, 3)
make("uneven.safetensors", "uneven.json", 11, 20, 2)

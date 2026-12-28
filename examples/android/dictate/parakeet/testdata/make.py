# Makes the files of parakeet_test.fern with the reference implementation of
# the Parakeet TDT model. The model is small and has random weights.
#
# - tiny.gguf: the weights, with the names of the GGUF file of NVIDIA.
# - golden.json: the values that the reference gives for one sound.
#
#   python make.py OUT_DIR
#
# It was run with torch 2.16.0 and transformers 5.28.0.dev0.
import json, math, struct, sys
import torch
from transformers import ParakeetFeatureExtractor, ParakeetForTDT, ParakeetTDTConfig

out = sys.argv[1]
torch.manual_seed(100)
encoder = dict(hidden_size=24, intermediate_size=32, num_hidden_layers=2, num_attention_heads=3, num_key_value_heads=3,
               conv_kernel_size=5, subsampling_conv_channels=6, num_mel_bins=16, scale_input=False, attention_bias=False,
               convolution_bias=False, max_position_embeddings=64)
config = ParakeetTDTConfig(encoder_config=encoder, decoder_hidden_size=20, num_decoder_layers=2, vocab_size=13,
                           blank_token_id=12, durations=[0, 1, 2, 3, 4], pad_token_id=2)
m = ParakeetForTDT(config).eval()
with torch.no_grad():
    for name, p in m.named_parameters():
        # The strong last matrices make the tokens change with the sound.
        strong = name in ("encoder_projector.weight", "joint.head.weight") or name.startswith("decoder.lstm.weight")
        p.copy_(torch.randn_like(p) * (1.5 if strong else 0.1 if name.startswith(("joint", "encoder_projector")) else 0.3))
    for name, b in m.named_buffers():
        if name.endswith("running_var"):
            b.copy_(torch.rand_like(b) + 0.5)
        if name.endswith("running_mean"):
            b.copy_(torch.randn_like(b) * 0.2)

NAMES = [("encoder.subsampling.layers.", "encoder.pre_encode.conv."), ("encoder.subsampling.linear.", "encoder.pre_encode.out."),
         (".conv.norm.", ".conv.batch_norm."), (".bias_u", ".pos_bias_u"), (".bias_v", ".pos_bias_v"),
         (".relative_k_proj.", ".linear_pos."), (".q_proj.", ".linear_q."), (".k_proj.", ".linear_k."), (".v_proj.", ".linear_v."),
         (".o_proj.", ".linear_out."), ("decoder.embedding.", "decoder.prediction.embed."),
         ("decoder.decoder_projector.", "joint.pred."), ("encoder_projector.", "joint.enc."), ("joint.head.", "joint.joint_net.2.")]

def named(name):
    if name.startswith("decoder.lstm."):
        kind, gate = name[len("decoder.lstm."):].split("_", 1)
        return "decoder.prediction.dec_rnn.lstm." + gate + "." + kind
    for one, other in NAMES:
        if one in name:
            return name.replace(one, other)
    return name

def text(s):
    return struct.pack("<Q", len(s)) + s.encode()

tensors = {named(k): v.contiguous() for k, v in m.state_dict().items() if "num_batches" not in k}
head, data = b"GGUF" + struct.pack("<IQQ", 3, len(tensors), 1) + text("general.architecture") + struct.pack("<I", 8) + text("asr"), b""
for name, t in tensors.items():
    head += text(name) + struct.pack("<I", t.dim()) + b"".join(struct.pack("<Q", d) for d in reversed(t.shape)) + struct.pack("<IQ", 0, len(data))
    data += t.numpy().astype("<f4").tobytes()
    data += b"\0" * (-len(data) % 32)
open(out + "/tiny.gguf", "wb").write(head + b"\0" * (-len(head) % 32) + data)

n = 160 * 101 + 37
sound = torch.tensor([((i * 37 % 201) - 100) / 250.0 * math.sin(i / 900.0) + 0.2 * math.sin(i * i / 90000.0) for i in range(n)])
f = ParakeetFeatureExtractor(feature_size=16)(sound.numpy(), sampling_rate=16000, return_tensors="pt")
with torch.no_grad():
    rows = m.encoder(**f).last_hidden_state[0]
    made = m.generate(**f, decoder_start_token_id=12, suppress_tokens=[13, 14, 15, 16, 17], return_dict_in_generate=True)
count = int(f["attention_mask"].sum())
values = lambda t: [round(float(x), 6) for x in t.flatten()]
json.dump({"mel": values(f["input_features"][0, :count]), "encoder": values(rows[:(count + 7) // 8]),
           "ids": [i for i in made.sequences[0].tolist()[1:] if i != 12]}, open(out + "/golden.json", "w"))
print(count, rows.shape, made.sequences, made.durations)

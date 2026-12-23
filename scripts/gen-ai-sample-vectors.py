# Makes tests/stdlib/ai_sample_vectors.fern: the tokens that the
# transformers library can draw from fixed scores, and their
# probabilities, for the options of std/ai/sample.
#
#   python3 scripts/gen-ai-sample-vectors.py > tests/stdlib/ai_sample_vectors.fern
#   fern -fmt -w tests/stdlib/ai_sample_vectors.fern
#
# The processors run in the order of `generate`: the repetition penalty,
# the temperature, top-k, top-p.
#
# It was run with transformers 4.46.3 and torch 2.16.0.
import torch
from transformers import (
    RepetitionPenaltyLogitsProcessor,
    TemperatureLogitsWarper,
    TopKLogitsWarper,
    TopPLogitsWarper,
)

COUNT = 48
SEEN = [3, 7, 7, 11, 40]

# temperature, top_k, top_p, repeat
CASES = [
    (1.0, 0, 1.0, 1.0),
    (0.7, 0, 1.0, 1.0),
    (1.0, 1, 1.0, 1.0),
    (1.0, 5, 1.0, 1.0),
    (1.0, 6, 1.0, 1.0),
    (1.0, 20, 1.0, 1.0),
    (1.0, 48, 1.0, 1.0),
    (1.0, 0, 0.5, 1.0),
    (1.0, 0, 0.9, 1.0),
    (0.6, 0, 0.95, 1.0),
    (1.0, 0, 1.0, 1.3),
    (1.0, 0, 1.0, 0.8),
    (0.6, 20, 0.95, 1.0),
    (0.7, 20, 0.8, 1.1),
    (1.5, 10, 0.3, 2.0),
]


def scores():
    g = torch.Generator().manual_seed(21034)
    s = (torch.randn(COUNT, generator=g) * 1.2).round(decimals=2)
    # Equal scores at the edge of top-k 5, and an equal pair in `SEEN`.
    order = torch.argsort(s, descending=True)
    s[order[5]] = s[order[4]]
    s[11] = s[3]
    return s


def reference(s, case):
    temperature, top_k, top_p, repeat = case
    x = s.clone().unsqueeze(0)
    ids = torch.tensor([SEEN])
    if repeat != 1.0:
        x = RepetitionPenaltyLogitsProcessor(repeat)(ids, x)
    if temperature != 1.0:
        x = TemperatureLogitsWarper(temperature)(ids, x)
    if top_k > 0:
        x = TopKLogitsWarper(top_k)(ids, x)
    if top_p < 1.0:
        x = TopPLogitsWarper(top_p)(ids, x)
    p = torch.softmax(x.double(), dim=-1)[0]
    kept = [i for i in range(COUNT) if x[0, i] != float("-inf")]
    return kept, [p[i].item() for i in kept]


def f32(v):
    return f"{v!r}f32"


def main():
    s = scores()
    print("// The tokens that the transformers library can draw from fixed scores,\n// and their probabilities. scripts/gen-ai-sample-vectors.py makes this\n// file. Do not edit it.\n")
    print("pub function scores(): f32[] {\n  return [" + ", ".join(f32(round(v.item(), 2)) for v in s) + "];\n}\n")
    print("// The tokens that the model read and wrote.\npub function seen(): i32[] {\n  return [" + ", ".join(map(str, SEEN)) + "];\n}\n")
    print("// The options of one case, the tokens that can come next in the order of\n// their numbers, and the probability of each.\npub struct Case { temperature: f32, top_k: i32, top_p: f32, repeat: f32, ids: i32[], weights: f64[] }\n")
    print("pub function cases(): Case[] {\n  return [")
    for case in CASES:
        kept, weights = reference(s, case)
        t, k, p, r = case
        print(f"    Case {{ temperature: {f32(t)}, top_k: {k}, top_p: {f32(p)}, repeat: {f32(r)}, ids: [{', '.join(map(str, kept))}], weights: [{', '.join(repr(w) for w in weights)}] }},")
    print("  ];\n}")


if __name__ == "__main__":
    main()

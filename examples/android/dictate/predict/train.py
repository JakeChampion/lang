"""Makes the network that finds the letters of a swipe.

    python3 train.py swipe.safetensors MINUTES train.jsonl [more.jsonl ...]

It needs torch and numpy. The input is the swipes of swipe.futo.org (FUTO,
MIT licence), which volunteers made on their phones in 12,307 sessions:
https://huggingface.co/datasets/futo-org/swipe.futo.org
Use `train.jsonl`, `swipe-2/swipe2.jsonl`, `swipe-3/swipe3.jsonl` and
`swipe-4/swipe4.jsonl`. No session of `dev.jsonl` or `test.jsonl` is in them.

`finger.fern` runs the network. The two must make the same input from a
path, so a change of `places` or `features` here needs the same change
there.
"""

import json
import math
import re
import struct
import sys
import time

import numpy
import torch
from torch import nn
from torch.nn import functional

ROWS = [("qwertyuiop", 0.5), ("asdfghjkl", 1.0), ("zxcvbnm", 2.0)]
PLACES = 64
WIDTH = 128
BLOCKS = 4
BATCH = 512
RATE = 3e-3
BLANK = 26

CENTRES = numpy.zeros((26, 2), numpy.float32)
for row, (letters, left) in enumerate(ROWS):
    for k, letter in enumerate(letters):
        CENTRES[ord(letter) - 97] = (left + k, row + 0.5)


def places(swipe):
    """PLACES places at equal distances: x in key widths, y in rows, seconds."""
    points = numpy.array([(p["x"] * 10, p["y"] * 3, p["t"]) for p in swipe["data"]], numpy.float64)
    tall = (swipe["canvas_height"] / 3) / (swipe["canvas_width"] / 10)
    steps = numpy.hypot(numpy.diff(points[:, 0]), numpy.diff(points[:, 1]) * tall)
    gone = numpy.r_[0, numpy.cumsum(steps)]
    if gone[-1] < 0.3:
        return None
    at = numpy.linspace(0, gone[-1], PLACES)
    seconds = (points[:, 2] - points[0, 2]) / 1000
    return numpy.stack([numpy.interp(at, gone, line) for line in (points[:, 0], points[:, 1], seconds)], 1).astype(numpy.float16)


def signs(word):
    """The letters that the finger goes to: a double letter is there one time."""
    out = []
    for c in word:
        if not out or out[-1] != ord(c) - 97:
            out.append(ord(c) - 97)
    return out


def read(paths):
    swipes, words = [], []
    for path in paths:
        with open(path, encoding="utf-8") as lines:
            for line in lines:
                swipe = json.loads(line)
                word = re.sub(r"[^a-z]", "", swipe["word"].lower())
                if len(set(word)) < 2 or len(word) > 22 or re.search(r"[0-9-]", swipe["word"]):
                    continue
                if len(swipe["data"]) < 3 or not swipe.get("canvas_width") or swipe["canvas_height"] <= 0 or swipe.get("potentially_invalid_sentence"):
                    continue
                at = places(swipe)
                if at is not None:
                    swipes.append(at)
                    words.append(signs(word))
    return torch.tensor(numpy.array(swipes)), words


def features(x):
    at = x[..., :2]
    near = torch.exp(-((at[:, :, None] - torch.tensor(CENTRES)) ** 2).sum(-1))
    step = torch.zeros_like(at)
    step[:, 1:] = at[:, 1:] - at[:, :-1]
    wait = torch.zeros_like(x[..., 2])
    wait[:, 1:] = (x[:, 1:, 2] - x[:, :-1, 2]).clamp(0, 0.5)
    return torch.cat([near, at * torch.tensor([0.2, 0.667]) - 1, step * 4, (wait * 10)[..., None]], -1)


class Block(nn.Module):
    def __init__(self):
        super().__init__()
        self.wide = nn.Conv1d(WIDTH, WIDTH, 5, padding=2)
        self.flat = nn.Linear(WIDTH, WIDTH)
        self.flat.weight.data *= 0.3

    def forward(self, x):
        return x + self.flat(functional.relu(self.wide(x.transpose(1, 2)).transpose(1, 2)))


class Net(nn.Module):
    def __init__(self):
        super().__init__()
        self.first = nn.Linear(62, WIDTH)
        self.blocks = nn.ModuleList(Block() for _ in range(BLOCKS))
        self.last = nn.Linear(WIDTH, BLANK + 1)

    def forward(self, x):
        h = self.first(features(x).reshape(len(x), PLACES // 2, 62))
        for block in self.blocks:
            h = block(h)
        return self.last(functional.relu(h))


def trained(x, words, minutes):
    """The mean of the weights of the second half of the training."""
    sizes = torch.tensor([len(w) for w in words])
    targets = torch.zeros(len(words), int(sizes.max()), dtype=torch.long)
    for k, word in enumerate(words):
        targets[k, : len(word)] = torch.tensor(word)
    torch.manual_seed(1)
    net = Net()
    optimizer = torch.optim.AdamW(net.parameters(), lr=RATE, weight_decay=1e-3)
    mean = {}
    begin = time.time()
    step = 0
    while True:
        part = (time.time() - begin) / 60 / minutes
        if part >= 1:
            return mean
        for group in optimizer.param_groups:
            group["lr"] = RATE * min(1, step / 200) * (0.5 + 0.5 * math.cos(math.pi * part)) + 1e-5
        pick = torch.randint(len(words), (BATCH,))
        batch = x[pick].float()
        # Each finger lands a little to one side, on keys of a little other size.
        batch[..., 0] = batch[..., 0] * (1 + 0.02 * torch.randn(BATCH, 1)) + 0.08 * torch.randn(BATCH, 1)
        batch[..., 1] = batch[..., 1] * (1 + 0.03 * torch.randn(BATCH, 1)) + 0.06 * torch.randn(BATCH, 1)
        batch[..., 2] *= torch.exp(0.2 * torch.randn(BATCH, 1))
        out = net(batch).log_softmax(-1).transpose(0, 1)
        each = functional.ctc_loss(out, targets[pick], torch.full((BATCH,), len(out)), sizes[pick], blank=BLANK, reduction="none", zero_infinity=True)
        # Some swipes are not the word that they claim to be.
        loss = each.mean() if step < 1000 else each.clamp(max=30).mean()
        optimizer.zero_grad()
        loss.backward()
        nn.utils.clip_grad_norm_(net.parameters(), 1.0)
        optimizer.step()
        step += 1
        if part > 0.5:
            for name, value in net.state_dict().items():
                mean[name] = mean[name].lerp(value, 0.002) if name in mean else value.clone()
        if step % 500 == 0:
            print(step, "%.0f%%" % (100 * part), "%.3f" % loss.item(), flush=True)


def write(path, weights):
    tensors = {}
    for name, value in weights.items():
        parts = name.split(".")
        if parts[0] == "blocks":
            # blocks.K.wide.weight is wide.K.weight, with each row the values
            # of the 5 parts in sequence.
            if parts[2] == "wide" and parts[3] == "weight":
                value = value.permute(0, 2, 1).reshape(len(value), -1)
            name = ".".join([parts[2], parts[1], parts[3]])
        tensors[name] = value
    head, body = {}, b""
    for name, value in tensors.items():
        data = value.numpy().astype("<f2").tobytes()
        head[name] = {"dtype": "F16", "shape": list(value.shape), "data_offsets": [len(body), len(body) + len(data)]}
        body += data
    text = json.dumps(head, separators=(",", ":")).encode()
    text += b" " * (-len(text) % 8)
    with open(path, "wb") as out:
        out.write(struct.pack("<Q", len(text)) + text + body)


if __name__ == "__main__":
    swipes, words = read(sys.argv[3:])
    print(len(words), "swipes", flush=True)
    write(sys.argv[1], trained(swipes, words, float(sys.argv[2])))

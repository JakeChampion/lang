# Makes tests/stdlib/ai_tensor_vectors.fern: the values that NumPy gives for the kernels
# of std/ai/tensor. The sums are in 64-bit floats, in order.
#
#   python3 scripts/gen-ai-tensor-vectors.py > tests/stdlib/ai_tensor_vectors.fern
#   fern -fmt -w tests/stdlib/ai_tensor_vectors.fern
#
# It was run with numpy 2.5.3.
import math
import numpy as np


def values(n, seed):
    return np.array([((i * 37 + seed) % 201 - 100) / 250.0 for i in range(n)], dtype=np.float32)


def emit(name, xs, note):
    body = ", ".join(repr(np.float32(x).item()) + "f32" for x in np.asarray(xs, dtype=np.float64).ravel())
    print(f"// {note}\npub function {name}(): f32[] {{\n  return [{body}];\n}}\n")


print("// The values that NumPy gives for the kernels of std/ai/tensor.\n// scripts/gen-ai-tensor-vectors.py makes this file. Do not edit it.\n")

DOTS = [(0, 0, 0), (1, 0, 0), (3, 2, 5), (4, 1, 0), (5, 0, 3), (16, 0, 0), (17, 3, 1), (19, 0, 7), (35, 4, 4), (64, 0, 0)]
a = values(80, 3).astype(np.float64)
b = values(80, 11).astype(np.float64)
emit("dots", [np.sum(a[i:i + n] * b[j:j + n]) for n, i, j in DOTS], "dot of values(80, 3) and values(80, 11) for each count and pair of starts of the test.")
emit("dot_sizes", [np.sum(np.abs(a[i:i + n] * b[j:j + n])) for n, i, j in DOTS], "The sum of the absolute products of each dot.")

x = values(3 * 19, 5).astype(np.float64).reshape(3, 19)
w = values(5 * 19, 23).astype(np.float64).reshape(5, 19)
bias = values(5, 41).astype(np.float64)
emit("linear_plain", x @ w.T, "3 rows of 19 values through a matrix of 5 by 19.")
emit("linear_biased", x @ w.T + bias, "The same, plus a bias of 5 values.")

x = values(3 * 7, 9).astype(np.float64).reshape(3, 7)
gain = values(7, 50).astype(np.float64)
shift = values(7, 77).astype(np.float64)
normed = (x - x.mean(axis=1, keepdims=True)) / np.sqrt(x.var(axis=1, keepdims=True) + 1e-5)
emit("layer_plain", normed * gain, "layer_norm of 3 rows of 7 values with a gain and eps 1e-5.")
emit("layer_biased", normed * gain + shift, "The same, plus a bias.")

x = values(2 * 20, 13).astype(np.float64).reshape(2, 20)
gain = values(20, 60).astype(np.float64)
emit("rms", x / np.sqrt((x * x).mean(axis=1, keepdims=True) + 1e-5) * gain, "rms_norm of 2 rows of 20 values with a gain and eps 1e-5.")

x = values(12, 29).astype(np.float64) * 8.0
e = np.exp(x[3:10] - x[3:10].max())
soft = x.copy()
soft[3:10] = e / e.sum()
emit("soft", soft, "softmax of the 7 values from the index 3 of values(12, 29) times 8.")

xs = np.array([-6.0, -3.0, -1.5, -0.5, -0.1, 0.0, 0.1, 0.5, 1.0, 2.0, 4.0, 8.0])
emit("acts", xs, "The inputs of silu and gelu.")
emit("silus", xs / (1.0 + np.exp(-xs)), "silu of each input.")
emit("gelus", [0.5 * v * (1.0 + math.erf(v / math.sqrt(2.0))) for v in xs], "gelu of each input.")

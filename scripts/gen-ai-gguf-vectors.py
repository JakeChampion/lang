# Makes tests/stdlib/ai_gguf_vectors.fern: blocks of the types Q4_0, Q4_1
# and Q6_K of a GGUF file, and the values that the gguf library of
# llama.cpp reads from them.
#
#   python3 scripts/gen-ai-gguf-vectors.py > tests/stdlib/ai_gguf_vectors.fern
#   fern -fmt -w tests/stdlib/ai_gguf_vectors.fern
#
# It was run with gguf 0.17.1 and numpy 2.5.3.
import numpy as np
from gguf.constants import GGML_QUANT_SIZES, GGMLQuantizationType
from gguf.quants import dequantize

# The blocks of each type. The last block of a type has the least and the
# largest bits in each byte of its values.
BLOCKS = 3


def scale(rng):
    # A scale between 2^-6 and 2^-2 with any sign, as the bytes of an F16.
    return np.array([rng.choice([-1, 1]) * rng.uniform(1 / 64, 1 / 4)], dtype=np.float16).tobytes()


def block(kind, rng, fill):
    values = lambda n: bytes(rng.integers(0, 256, n, dtype=np.uint8)) if fill is None else bytes([fill] * n)
    if kind == GGMLQuantizationType.Q4_0:
        return scale(rng) + values(16)
    if kind == GGMLQuantizationType.Q4_1:
        return scale(rng) + scale(rng) + values(16)
    return values(128) + values(64) + values(16) + scale(rng)


def numbers(xs, suffix=""):
    return "[" + ", ".join(str(int(x)) + suffix for x in xs) + "]"


def main():
    rng = np.random.default_rng(21367)
    print("// Blocks of the types Q4_0, Q4_1 and Q6_K of a GGUF file, and the bits of")
    print("// the f32 values that the gguf library of llama.cpp reads from them.")
    print("// scripts/gen-ai-gguf-vectors.py makes this file. Do not edit it.")
    for name, kind in [("q4", GGMLQuantizationType.Q4_0), ("q4_least", GGMLQuantizationType.Q4_1), ("q6", GGMLQuantizationType.Q6_K)]:
        count, size = GGML_QUANT_SIZES[kind]
        data = b"".join(block(kind, rng, fill) for fill in [None] * (BLOCKS - 2) + [0, 255])
        assert len(data) == BLOCKS * size
        values = dequantize(np.frombuffer(data, dtype=np.uint8), kind).astype(np.float32)
        assert values.size == BLOCKS * count
        print()
        print("pub function " + name + "_bytes(): u8[] {")
        print("  return " + numbers(data, "u8") + ";")
        print("}")
        print()
        print("pub function " + name + "_bits(): i32[] {")
        print("  return " + numbers(values.view(np.int32)) + ";")
        print("}")


main()

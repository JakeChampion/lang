"""IEEE 754 binary32 and binary64 operations in exact rational arithmetic.

Each operation takes and gives the bits of a value. `python3 reference.py`
compares the operations with the floats of the processor.
"""
import math
import random
import struct
from fractions import Fraction


class Format:
    def __init__(self, bits, precision):
        self.bits, self.p = bits, precision
        self.ebits = bits - precision
        self.bias = (1 << (self.ebits - 1)) - 1
        self.frac = precision - 1
        self.inf = ((1 << self.ebits) - 1) << self.frac
        self.sign = 1 << (bits - 1)
        self.nan = self.inf | 1 << (self.frac - 1)
        self.emin = 1 - self.bias - self.frac

    def is_nan(self, b):
        return b & ~self.sign > self.inf

    def is_inf(self, b):
        return b & ~self.sign == self.inf

    def value(self, b):
        """The exact value of finite bits."""
        m, e = b & (1 << self.frac) - 1, (b & ~self.sign) >> self.frac
        if e:
            m, e = m | 1 << self.frac, e - 1
        v = Fraction(m) * Fraction(2) ** (e + self.emin)
        return -v if b & self.sign else v

    def round(self, v, negative_zero=False):
        """The nearest bits to the exact value v, ties to even."""
        if v == 0:
            return self.sign if negative_zero else 0
        s, v = (self.sign, -v) if v < 0 else (0, v)
        e = v.numerator.bit_length() - v.denominator.bit_length()
        if v < Fraction(2) ** e:
            e -= 1
        q = max(e - self.frac, self.emin)
        scaled = v / Fraction(2) ** q
        m = scaled.numerator // scaled.denominator
        rest = scaled - m
        if rest > Fraction(1, 2) or rest == Fraction(1, 2) and m & 1:
            m += 1
        b = m + (q - self.emin << self.frac)
        return s | min(b, self.inf)


F32, F64 = Format(32, 24), Format(64, 53)


def add(f, a, b):
    if f.is_nan(a) or f.is_nan(b):
        return f.nan
    if f.is_inf(a):
        return f.nan if f.is_inf(b) and a != b else a
    if f.is_inf(b):
        return b
    return f.round(f.value(a) + f.value(b), bool(a & b & f.sign))


def sub(f, a, b):
    return f.nan if f.is_nan(b) else add(f, a, b ^ f.sign)


def mul(f, a, b):
    if f.is_nan(a) or f.is_nan(b):
        return f.nan
    s = (a ^ b) & f.sign
    if f.is_inf(a) or f.is_inf(b):
        return f.nan if (a & ~f.sign) == 0 or (b & ~f.sign) == 0 else s | f.inf
    return f.round(f.value(a) * f.value(b), bool(s)) | s


def div(f, a, b):
    if f.is_nan(a) or f.is_nan(b):
        return f.nan
    s = (a ^ b) & f.sign
    if f.is_inf(a):
        return f.nan if f.is_inf(b) else s | f.inf
    if f.is_inf(b):
        return s
    if b & ~f.sign == 0:
        return f.nan if a & ~f.sign == 0 else s | f.inf
    return f.round(f.value(a) / f.value(b), bool(s)) | s


def sqrt(f, a):
    if f.is_nan(a):
        return f.nan
    if a & ~f.sign == 0:
        return a
    if a & f.sign:
        return f.nan
    if f.is_inf(a):
        return a
    v = f.value(a)
    shift = 2 * (f.p + 4) + 2 * f.bits * 20
    n = (v.numerator << 2 * shift) // v.denominator
    r = math.isqrt(n)
    exact = r * r == n and (v.numerator << 2 * shift) % v.denominator == 0
    return f.round(Fraction(2 * r + (0 if exact else 1), 2 << shift))


def fma(f, a, b, c):
    if f.is_nan(a) or f.is_nan(b) or f.is_nan(c):
        return f.nan
    s = (a ^ b) & f.sign
    if f.is_inf(a) or f.is_inf(b):
        if (a & ~f.sign) == 0 or (b & ~f.sign) == 0:
            return f.nan
        return f.nan if f.is_inf(c) and (c & f.sign) != s else s | f.inf
    if f.is_inf(c):
        return c
    return f.round(f.value(a) * f.value(b) + f.value(c), bool(s and c & f.sign))


def to_int(f, a, bits, signed):
    """Truncate toward zero and saturate. NaN gives 0."""
    low, high = (-(1 << bits - 1), (1 << bits - 1) - 1) if signed else (0, (1 << bits) - 1)
    if f.is_nan(a):
        return 0
    if f.is_inf(a):
        return low if a & f.sign else high
    return max(low, min(high, math.trunc(f.value(a))))


def convert(f, g, a):
    s = a & f.sign and g.sign
    if f.is_nan(a):
        return g.nan
    if f.is_inf(a):
        return s | g.inf
    return g.round(f.value(a), bool(s))


def compare(f, a, b):
    """The bits of ==, !=, <, <=, > and >=."""
    if f.is_nan(a) or f.is_nan(b):
        return 0b000010
    x = math.inf if f.is_inf(a) else f.value(a)
    y = math.inf if f.is_inf(b) else f.value(b)
    x = -x if f.is_inf(a) and a & f.sign else x
    y = -y if f.is_inf(b) and b & f.sign else y
    return (x == y) | (x != y) << 1 | (x < y) << 2 | (x <= y) << 3 | (x > y) << 4 | (x >= y) << 5


def boundaries(f):
    one = f.bias << f.frac
    pos = [0, 1, 2, (1 << f.frac) - 1, 1 << f.frac, (1 << f.frac) + 1, one - 1, one, one + 1,
           one + (1 << f.frac - 1), one + (1 << f.frac), f.inf - 1, f.inf, f.nan]
    return pos + [p | f.sign for p in pos[:-1]]


def near_int_limits(f):
    """Floats at and next to each limit of an integer type."""
    out = []
    for k in (7, 8, 15, 16, 31, 32, 63, 64):
        for v in ((1 << k), (1 << k) - 1, (1 << k) - Fraction(1, 2), (1 << k) + Fraction(1, 2)):
            b = f.round(Fraction(v))
            out += [b - 1, b, b + 1]
    out += [f.round(Fraction(n, 2)) for n in range(1, 8)]
    return sorted(set(out + [b | f.sign for b in out]))


def draw(f, r):
    """Random bits: any, near one, subnormal, or with few set bits."""
    k = r.randrange(5)
    s = r.getrandbits(1) << f.bits - 1
    if k == 0:
        return r.getrandbits(f.bits)
    if k == 1:
        return s | (f.bias + r.randrange(-3, 4)) << f.frac | r.getrandbits(f.frac)
    if k == 2:
        return s | r.getrandbits(f.frac)
    if k == 3:
        return s | r.randrange(1, (1 << f.ebits) - 1) << f.frac | 1 << r.randrange(f.frac)
    return s | (f.bias + r.randrange(-f.p - 2, f.p + 3)) << f.frac | ((1 << f.frac) - 1) ^ r.getrandbits(3)


def halfway_ints(f, r, bits, signed, n):
    """Integers at, and next to, the middle of two floats."""
    out = [0, 1, (1 << bits) - 1, 1 << bits - 1, (1 << bits - 1) - 1, (1 << bits - 1) + 1]
    for _ in range(n):
        w = r.randrange(min(f.p + 1, bits), bits + 1)
        cut = max(w - f.p, 1)
        out.append(((1 << w - 1 | r.getrandbits(w - 1)) >> cut << cut | 1 << cut - 1) + r.randrange(-1, 2) & (1 << bits) - 1)
        out.append(r.getrandbits(bits))
    return [v - (1 << bits) if signed and v >> bits - 1 else v for v in out]


def host_check(n):
    """Compare each operation with the processor, for n random inputs.

    Python computes in binary64. For binary32 a second rounding of the
    binary64 result of these five operations gives the correct result.
    """
    r = random.Random(1)
    codes = {32: ("<f", "<I"), 64: ("<d", "<Q")}

    def load(f, b):
        return struct.unpack(codes[f.bits][0], struct.pack(codes[f.bits][1], b))[0]

    def store(f, x):
        try:
            return struct.unpack(codes[f.bits][1], struct.pack(codes[f.bits][0], x))[0]
        except OverflowError:
            return f.inf | (f.sign if x < 0 else 0)

    for f in (F32, F64):
        edges = boundaries(f)
        pairs = [(a, b) for a in edges for b in edges] + [(draw(f, r), draw(f, r)) for _ in range(n)]
        for a, b in pairs:
            x, y = load(f, a), load(f, b)
            got = [(add(f, a, b), x + y), (sub(f, a, b), x - y), (mul(f, a, b), x * y)]
            if y != 0:
                got.append((div(f, a, b), x / y))
            if not a & f.sign:
                got.append((sqrt(f, a), math.sqrt(x)))
            for want, value in got:
                have = store(f, value)
                assert want == have or f.is_nan(want) and f.is_nan(have), (f.bits, hex(a), hex(b), hex(want), hex(have))
            bits = (x == y) | (x != y) << 1 | (x < y) << 2 | (x <= y) << 3 | (x > y) << 4 | (x >= y) << 5
            assert compare(f, a, b) == bits, (f.bits, hex(a), hex(b))
        for v in halfway_ints(F64, r, 64, True, n):
            assert F64.round(Fraction(v)) == store(F64, float(v)), v


if __name__ == "__main__":
    host_check(20000)

#!/usr/bin/env python3
# gen-p256.py: the generated region of std/crypto/p256: the limb arithmetic
# mod p and mod n as straight-line code, the curve's constants in Montgomery
# form, BASE, the affine j * 16^i * G for i in 0..63 and j in 1..15, and
# ODD_G, the affine G, 3G, ..., 127G. Run
# it after changing anything below; it rewrites the region in place, and
# checks the formulas it emits against Python's integers first.
import os, random, sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from limbgen import M64, Gen, fe_return, limbs, lit, run, write_region

P = 2**256 - 2**224 + 2**192 + 2**96 - 1
N = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551
B = 0x5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b
GX = 0x6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296
GY = 0x4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5
R = 2**256
# The Montgomery product a * b / R mod p, CIOS. Each row is one carry chain
# for its four products, one chain that adds the row to t, and one chain that
# adds the multiple of p that clears the low limb.
def mont_mul(name, p, n0, special):
    g = Gen()
    pl = limbs(p)
    av = g.params("a")
    bv = g.params("b")
    t = None
    for i in range(4):
        r = row(g, av[i], bv)
        t = r + [None] if t is None else add_chain(g, t, r)
        t = clear_low(g, t, pl, n0, special)
    # t < 2p: subtract p, keep t when that borrows past the top limb.
    return finish(g, name, "a: Fe, b: Fe", t, pl)

# The limbs of x * y for the limbs y, one more limb than y has.
def row(g, x, y):
    lo = []
    hi = []
    for v in y:
        lo.append(g.let("%s * %s" % (x, v), "lo"))
        hi.append(g.let("__mulhi_u64(%s, %s)" % (x, v), "hi"))
    r = [lo[0]]
    k = None
    for j in range(1, len(y)):
        s, k = g.add(lo[j], hi[j - 1], k)
        r.append(s)
    # The product has no limb above this one, so it takes the carry.
    r.append(hi[-1] if k is None else g.let("%s + %s" % (hi[-1], k), "hi"))
    return r

# The limbs of t + r and the carry out of the top limb.
def add_chain(g, t, r):
    out = []
    k = None
    for j in range(len(r)):
        s, k = g.add(t[j], r[j], k)
        out.append(s)
    return out + [k]

# (t + m * p) / 2^64 for the m that makes the low limb zero: five limbs from
# the six of t. A limb of t that is None is zero.
def clear_low(g, t, pl, n0, special):
    out = []
    if special:
        # For P-256's p, m is the low limb, and the limbs of m * p above the
        # low one are m << 32, m >> 32, and the two limbs of m * pl[3]. That
        # product is m * 2^64 + m - m * 2^32, which one borrow chain gives.
        m = t[0]
        q = [g.let("%s << 32u64" % m, "lo"), g.let("%s >> 32u64" % m, "hi")]
        d, b = g.sub(m, q[0])
        q.append(d)
        q.append(g.sub(m, q[1], b)[0])
        k = None
        for j in range(4):
            if t[j + 1] is None:
                out.append(g.let("%s + %s" % (q[j], k), "hi"))
                k = None
            else:
                s, k = g.add(t[j + 1], q[j], k)
                out.append(s)
    else:
        # Each product goes into t when it is made. A chain for the row keeps
        # more values alive than the registers hold.
        m = g.let("%s * %s" % (t[0], lit(n0)), "m")
        c, _ = g.mac(t[0], m, lit(pl[0]), None)
        for j in range(1, 4):
            c, s = g.mac(t[j], m, lit(pl[j]), c)
            out.append(s)
        if t[4] is None:
            out.append(c)
            k = None
        else:
            s, k = g.add(t[4], c)
            out.append(s)
    out.append(k if t[5] is None else g.let("%s + %s" % (t[5], k)))
    return out

# The Montgomery square a * a / R mod p: the eight limbs of a * a with each
# cross product once, doubled, plus the squares of the limbs. Four rounds
# then clear the low half, and one chain adds the high half.
def mont_sq(name, p, n0, special):
    g = Gen()
    pl = limbs(p)
    a = g.params("a")
    w = [None] * 8
    for i in range(3):
        r = row(g, a[i], a[i + 1:])
        # Row i starts at limb 2i + 1. Its top limb is above each limb so far.
        k = None
        for j in range(len(r)):
            at = 2 * i + 1 + j
            if w[at] is None:
                w[at] = r[j] if k is None else g.let("%s + %s" % (r[j], k), "hi")
                k = None
            else:
                w[at], k = g.add(w[at], r[j], k)
    # w[0] is zero and w[7] has no cross product: the doubled sum starts at
    # w[1], and its carry out is the top limb.
    t = [None]
    k = None
    for j in range(1, 7):
        s, k = g.add(w[j], w[j], k)
        t.append(s)
    t.append(k)
    # The square is below 2^512, so the last carry is zero.
    k = None
    for i in range(4):
        lo = g.let("%s * %s" % (a[i], a[i]), "lo")
        hi = g.let("__mulhi_u64(%s, %s)" % (a[i], a[i]), "hi")
        if i == 0:
            t[0] = lo
        else:
            t[2 * i], k = g.add(t[2 * i], lo, k)
        t[2 * i + 1], k = g.add(t[2 * i + 1], hi, k)
    r = t[:4]
    for i in range(4):
        r = clear_low(g, r + [None, None], pl, n0, special)[:4]
    return finish(g, name, "a: Fe", add_chain(g, r, t[4:]), pl)

def finish(g, name, params, t, pl):
    d = []
    bo = None
    for j in range(4):
        x, bo = g.sub(t[j], lit(pl[j]), bo)
        d.append(x)
    # keep is all ones when t - p went below zero.
    under, _ = g.sub(t[4], bo)
    keep = g.let("0u64 - (%s & 1u64)" % under, "keep")
    out = ["%s ^ (%s ^ %s) & %s" % (d[j], d[j], t[j], keep) for j in range(4)]
    body = "\n".join(g.lines)
    return "function %s(%s): Fe {\n%s\n  return Fe { l0: %s, l1: %s, l2: %s, l3: %s };\n}\n" % (name, params, body, out[0], out[1], out[2], out[3])

def mod_add(name, p):
    g = Gen()
    pl = limbs(p)
    a = g.params("a")
    b = g.params("b")
    t = []
    c = None
    for j in range(4):
        s, c = g.add(a[j], b[j], c)
        t.append(s)
    t.append(c)
    return finish(g, name, "a: Fe, b: Fe", t, pl)

def mod_sub(name, p):
    g = Gen()
    pl = limbs(p)
    a = g.params("a")
    b = g.params("b")
    d = []
    bo = None
    for j in range(4):
        x, bo = g.sub(a[j], b[j], bo)
        d.append(x)
    mask = g.let("0u64 - %s" % bo, "mask")
    out = []
    c = None
    for j in range(4):
        s, c = g.add(d[j], g.let("%s & %s" % (lit(pl[j]), mask), "q"), c)
        out.append(s)
    body = "\n".join(g.lines)
    return "function %s(a: Fe, b: Fe): Fe {\n%s\n  return Fe { l0: %s, l1: %s, l2: %s, l3: %s };\n}\n" % (name, body, out[0], out[1], out[2], out[3])

def n0_of(p):
    return (-pow(p, -1, 2**64)) % 2**64

def borrow_fn():
    g = Gen()
    a = g.params("a")
    b = g.params("b")
    bo = None
    for j in range(4):
        _, bo = g.sub(a[j], b[j], bo)
    return "// __borrow returns 1 when `a < b` and 0 otherwise.\nfunction __borrow(a: Fe, b: Fe): u64 {\n%s\n  return %s;\n}\n" % ("\n".join(g.lines), bo)

def fe_fn(name, v):
    l = limbs(v)
    return "function %s(): Fe {\n  return Fe { l0: %s, l1: %s, l2: %s, l3: %s };\n}\n" % (name, lit(l[0]), lit(l[1]), lit(l[2]), lit(l[3]))

def ec_add(a, b):
    if a is None:
        return b
    if b is None:
        return a
    (x1, y1), (x2, y2) = a, b
    if x1 == x2:
        if (y1 + y2) % P == 0:
            return None
        lam = (3 * x1 * x1 - 3) * pow(2 * y1, -1, P) % P
    else:
        lam = (y2 - y1) * pow(x2 - x1, -1, P) % P
    x3 = (lam * lam - x1 - x2) % P
    return (x3, (lam * (x1 - x3) - y1) % P)

def base_table():
    words = []
    unit = (GX, GY)
    for i in range(64):
        acc = None
        for j in range(1, 16):
            acc = ec_add(acc, unit)
            words += limbs(acc[0] * R % P) + limbs(acc[1] * R % P)
        for _ in range(4):
            unit = ec_add(unit, unit)
    lines = []
    for at in range(0, len(words), 4):
        lines.append("  " + ", ".join(lit(w) for w in words[at:at + 4]) + ",")
    return "// BASE stores `j * 16^i * G` at `((i * 15 + j - 1) * 8)`.\n// Each point stores x before y, with four Montgomery limbs per coordinate.\nconst BASE: u64[] = [\n" + "\n".join(lines) + "\n];\n"

def odd_g_table():
    words = []
    twice = ec_add((GX, GY), (GX, GY))
    acc = (GX, GY)
    for _ in range(64):
        words += limbs(acc[0] * R % P) + limbs(acc[1] * R % P)
        acc = ec_add(acc, twice)
    lines = []
    for at in range(0, len(words), 4):
        lines.append("  " + ", ".join(lit(w) for w in words[at:at + 4]) + ",")
    return "// ODD_G stores `(2 j + 1) * G` at `j * 8`, for the width-8 NAF of verification.\nconst ODD_G: u64[] = [\n" + "\n".join(lines) + "\n];\n"

def check(fns):
    rnd = random.Random(1)
    rinv = pow(R, -1, P)
    rninv = pow(R, -1, N)
    edge = [0, 1, P - 1, P - 2, N - 1, 2**255, 2**64 - 1]
    for k in range(3000):
        a = edge[k % len(edge)] if k < 49 else rnd.randrange(P)
        b = edge[k // len(edge) % len(edge)] if k < 49 else rnd.randrange(P)
        assert run(fns["__fp_mul"], {"a": a, "b": b}) == a * b * rinv % P
        assert run(fns["__fp_sqr"], {"a": a}) == a * a * rinv % P
        assert run(fns["__fp_add"], {"a": a, "b": b}) == (a + b) % P
        assert run(fns["__fp_sub"], {"a": a, "b": b}) == (a - b) % P
        assert run(fns["__borrow"], {"a": a, "b": b}) == (1 if a < b else 0)
        an, bn = a % N, b % N
        assert run(fns["__fn_mul"], {"a": an, "b": bn}) == an * bn * rninv % N
        assert run(fns["__fn_sqr"], {"a": an}) == an * an * rninv % N
        assert run(fns["__fn_add"], {"a": an, "b": bn}) == (an + bn) % N
        # One operand below the modulus is enough for the product.
        assert run(fns["__fn_mul"], {"a": a, "b": bn}) == a * bn * rninv % N

def region():
    fns = {
        "__fp_mul": mont_mul("__fp_mul", P, n0_of(P), True),
        "__fp_sqr": mont_sq("__fp_sqr", P, n0_of(P), True),
        "__fp_add": mod_add("__fp_add", P),
        "__fp_sub": mod_sub("__fp_sub", P),
        "__fn_mul": mont_mul("__fn_mul", N, n0_of(N), False),
        "__fn_sqr": mont_sq("__fn_sqr", N, n0_of(N), False),
        "__fn_add": mod_add("__fn_add", N),
        "__borrow": borrow_fn(),
    }
    check(fns)
    parts = [fns[k] for k in ("__fp_mul", "__fp_sqr", "__fp_add", "__fp_sub", "__fn_mul", "__fn_sqr", "__fn_add", "__borrow")]
    parts.append(fe_fn("__fp_one", R % P))
    parts.append(fe_fn("__fp_r2", R * R % P))
    parts.append(fe_fn("__fp_b", B * R % P))
    parts.append(fe_fn("__n", N))
    parts.append(fe_fn("__n_minus2", N - 2))
    parts.append(fe_fn("__fn_one", R % N))
    parts.append(fe_fn("__fn_r2", R * R % N))
    parts.append(base_table())
    parts.append(odd_g_table())
    return "\n".join(parts)

if __name__ == "__main__":
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "stdlib", "std", "crypto", "p256.fern.md")
    write_region(path, "P-256 ARITHMETIC", "gen-p256.py", region())

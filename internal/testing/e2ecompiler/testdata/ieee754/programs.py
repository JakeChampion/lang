"""Write Fern programs that compare float operations with reference.py.

usage: programs.py {code|constants|patterns|loops|lanes} COUNT [--fault]

Each program prints a line for each of the first wrong results of a case, and
then "bad N". COUNT is the count of random inputs of a case. --fault makes one
expected result wrong, so that a run must print a line.
"""
import math
import random
import sys
from fractions import Fraction

import reference as ref

F32, F64 = ref.F32, ref.F64
NAME = {32: "f32", 64: "f64"}
INTS = ((32, True), (32, False), (64, True), (64, False))
ARITHMETIC = (("add", "+", ref.add), ("sub", "-", ref.sub), ("mul", "*", ref.mul), ("div", "/", ref.div))
COMPARISONS = ("==", "!=", "<", "<=", ">", ">=")

PRELUDE = """import "std/f32";
import "std/f64";
import "std/i32";
import "std/i64";
import "std/u32";
import "std/u64";
import "std/array";
import "std/simd";

function nan32(w: i64): bool { (w & 0x7fffffffi64) > 0x7f800000i64 }
function nan64(w: i64): bool { (w & 0x7fffffffffffffffi64) > 0x7ff0000000000000i64 }
function hex(v: i64): string {
  let digits = ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "a", "b", "c", "d", "e", "f"];
  let out = "";
  for k in 0..16 {
    out += digits[(v >> (60 - 4 * k) as i64 & 15i64) as i32];
  }
  out
}
function wrong(name: string, k: i32, got: i64, want: i64): i32 {
  print(name + " " + k.to_string() + " got " + hex(got) + " want " + hex(want));
  1
}"""


def word(v):
    """An i64 literal with the low 64 bits of v."""
    v &= (1 << 64) - 1
    if v >> 63:
        v -= 1 << 64
    return f"{v}i64" if v != -1 << 63 else "-9223372036854775807i64 - 1i64"


def from_word(t, e):
    """An expression for the value of the type t with the bits of the i64 e."""
    if t == "f32":
        return f"f32_from_bits({e} as i32)"
    return f"f64_from_bits({e})" if t == "f64" else f"{e} as {t}"


def to_word(t, e):
    if t in ("f32", "f64"):
        return f"{t}_bits({e}) as i64"
    return f"(if {e} {{ 1i64 }} else {{ 0i64 }})" if t == "bool" else f"{e} as i64"


def literal(t, b):
    """A literal that the constant folder reads, for the bits b."""
    if t[0] != "f":
        if b == -1 << int(t[1:]) - 1:
            return f"({b + 1}{t} - 1{t})"
        return f"({b}{t})"
    f = F32 if t == "f32" else F64
    suffix, sign = "f32" if t == "f32" else "", "-" if b & f.sign else ""
    if f.is_nan(b):
        return f"(0.0{suffix} / 0.0{suffix})"
    if f.is_inf(b):
        return f"({sign}1.0{suffix} / 0.0{suffix})"
    text = repr(abs(float(f.value(b))))
    return f"({sign}{text if '.' in text else text.replace('e', '.0e')}{suffix})"


def integer(bits, signed):
    return ("i" if signed else "u") + str(bits)


def vector(t):
    return t + ("x2" if t == "f64" else "x4")


def from_int(f, v):
    return f.round(Fraction(v))


def negate(f, a):
    return a if f.is_nan(a) else a ^ f.sign


def masked(v, bits, signed):
    """The low bits of v, as a value of an integer type."""
    v &= (1 << bits) - 1
    return v - (1 << bits) if signed and v >> bits - 1 else v


def integral(f, a, how):
    if f.is_nan(a) or f.is_inf(a):
        return a
    return f.round(Fraction(how(f.value(a)))) | a & f.sign


def least(f, a, b):
    """`a.min(b)`: a NaN stays, and two zeros give b."""
    return a if f.is_nan(a) or ref.compare(f, a, b) & 4 else b


def most(f, a, b):
    return a if f.is_nan(a) or ref.compare(f, a, b) & 16 else b


class Inputs:
    def __init__(self, f, r, n):
        self.f, self.r, self.n = f, r, n
        self.edges = ref.boundaries(f)
        self.pairs = [(a, b) for a in self.edges for b in self.edges] + [self.draw(2) for _ in range(n)]
        self.ones = self.edges + ref.near_int_limits(f) + [self.draw(1)[0] for _ in range(n)]
        self.threes = []
        for _ in range(n):
            a, b, c = self.draw(3)
            # A sum that cancels the product shows a second rounding.
            self.threes += [(a, b, c), (a, b, negate(f, ref.mul(f, a, b)))]

    def draw(self, n):
        return tuple(ref.draw(self.f, self.r) for _ in range(n))

    def ints(self, bits, signed):
        return ref.halfway_ints(self.f, self.r, bits, signed, self.n // 2 + 1)

    def f32_halves(self):
        """f64 values halfway between two values of f32, and the values beside them."""
        return [ref.convert(F32, F64, ref.draw(F32, self.r)) + d for _ in range(self.n) for d in (1 << 28, (1 << 28) + 1, (1 << 28) - 1)]


class Case:
    """The expression `text` of x0, x1, ... with the types `types`."""

    def __init__(self, name, types, text, result, inputs, want):
        self.name, self.types, self.text, self.result = name, types, text, result
        self.rows = [(x if isinstance(x, tuple) else (x,)) for x in inputs]
        self.want = [want(*x) for x in self.rows]


def operations(f, x):
    """Each basic operation, conversion and comparison."""
    t, g = NAME[f.bits], F64 if f is F32 else F32
    for name, op, fn in ARITHMETIC:
        yield Case(f"{t}_{name}", [t, t], f"x0 {op} x1", t, x.pairs, lambda a, b, fn=fn: fn(f, a, b))
    for k, op in enumerate(COMPARISONS):
        yield Case(f"{t}_cmp{k}", [t, t], f"x0 {op} x1", "bool", x.pairs, lambda a, b, k=k: ref.compare(f, a, b) >> k & 1)
    yield Case(f"{t}_sqrt", [t], "x0.sqrt()", t, x.ones, lambda a: ref.sqrt(f, a))
    yield Case(f"{t}_neg", [t], "-x0", t, x.ones, lambda a: negate(f, a))
    yield Case(f"{t}_abs", [t], "x0.abs()", t, x.ones, lambda a: a & ~f.sign)
    for name, how in (("trunc", math.trunc), ("floor", math.floor), ("ceil", math.ceil)):
        yield Case(f"{t}_{name}", [t], f"x0.{name}()", t, x.ones, lambda a, how=how: integral(f, a, how))
    yield Case(f"{t}_min", [t, t], "x0.min(x1)", t, x.pairs, lambda a, b: least(f, a, b))
    yield Case(f"{t}_max", [t, t], "x0.max(x1)", t, x.pairs, lambda a, b: most(f, a, b))
    yield Case(f"{t}_mul_add", [t] * 3, "x0.mul_add(x1, x2)", t, x.threes, lambda a, b, c: ref.fma(f, a, b, c))
    yield Case(f"{t}_to_{NAME[g.bits]}", [t], f"x0 as {NAME[g.bits]}", NAME[g.bits], x.ones + ([] if f is F32 else x.f32_halves()), lambda a: ref.convert(f, g, a))
    for bits, signed in INTS:
        i = integer(bits, signed)
        yield Case(f"{t}_to_{i}", [t], f"x0 as {i}", i, x.ones, lambda a, b=bits, s=signed: ref.to_int(f, a, b, s))
        yield Case(f"{i}_to_{t}", [i], f"x0 as {t}", t, x.ints(bits, signed), lambda v: from_int(f, v))
    for bits, signed in ((8, False), (16, True), (16, False)):
        i = integer(bits, signed)
        yield Case(f"{t}_to_{i}", [t], f"x0 as {i}", i, x.ones, lambda a, b=bits, s=signed: masked(ref.to_int(f, a, 32, s), b, s))


def patterns(f, x, literal=literal):
    """Expressions that an optimizer can rewrite."""
    t, g = NAME[f.bits], F64 if f is F32 else F32
    wide = NAME[g.bits]
    one = f.bias << f.frac
    ones = x.edges + [x.draw(1)[0] for _ in range(x.n)]
    powers = [f.bias + k << f.frac for k in (-1, 1, 2, -2, 10, -10, 30, -30, f.bias, 1 - f.bias)]
    others = [f.round(v) for v in (Fraction(-3, 2), Fraction(3), Fraction(1, 3), Fraction(10), Fraction(1, 10))]
    for n, c in enumerate(sorted(set(x.edges + powers + others))):
        text = literal(t, c)
        for name, op, fn in ARITHMETIC:
            yield Case(f"{t}_{name}_c{n}", [t], f"x0 {op} {text}", t, ones, lambda a, fn=fn, c=c: fn(f, a, c))
            yield Case(f"{t}_c{n}_{name}", [t], f"{text} {op} x0", t, ones, lambda a, fn=fn, c=c: fn(f, c, a))
        for k, op in enumerate(COMPARISONS):
            yield Case(f"{t}_cmp{k}_c{n}", [t], f"x0 {op} {text}", "bool", ones, lambda a, k=k, c=c: ref.compare(f, a, c) >> k & 1)
            yield Case(f"{t}_not{k}_c{n}", [t], f"!({text} {op} x0)", "bool", ones, lambda a, k=k, c=c: 1 - (ref.compare(f, c, a) >> k & 1))
    for k, op in enumerate(COMPARISONS):
        holds = lambda a, b, k=k: ref.compare(f, a, b) >> k & 1
        yield Case(f"{t}_select{k}", [t, t], f"if x0 {op} x1 {{ x0 }} else {{ x1 }}", t, x.pairs, lambda a, b, h=holds: a if h(a, b) else b)
        yield Case(f"{t}_swapped{k}", [t, t], f"if x0 {op} x1 {{ x1 }} else {{ x0 }}", t, x.pairs, lambda a, b, h=holds: b if h(a, b) else a)
        yield Case(f"{t}_not{k}", [t, t], f"!(x0 {op} x1)", "bool", x.pairs, lambda a, b, h=holds: 1 - h(a, b))
        yield Case(f"{t}_and{k}", [t, t], f"x0 {op} x1 && x1 {op} x0", "bool", x.pairs, lambda a, b, h=holds: h(a, b) & h(b, a))
        yield Case(f"{t}_or{k}", [t, t], f"x0 {op} x1 || x1 {op} x0", "bool", x.pairs, lambda a, b, h=holds: h(a, b) | h(b, a))
    add, sub, mul, div = (lambda a, b, fn=fn: fn(f, a, b) for _, _, fn in ARITHMETIC)
    neg, root = (lambda a: negate(f, a)), (lambda a: ref.sqrt(f, a))
    for name, text, want in (
        ("sub_self", "x0 - x0", lambda a: sub(a, a)),
        ("div_self", "x0 / x0", lambda a: div(a, a)),
        ("double", "x0 + x0", lambda a: add(a, a)),
        ("neg_neg", "-(-x0)", lambda a: a),
        ("zero_sub", f"{literal(t, 0)} - x0", lambda a: sub(0, a)),
        ("root_square", "x0.sqrt() * x0.sqrt()", lambda a: mul(root(a), root(a))),
        ("square_root", "(x0 * x0).sqrt()", lambda a: root(mul(a, a))),
        ("there_and_back", f"(x0 as {wide}) as {t}", lambda a: ref.convert(g, f, ref.convert(f, g, a))),
    ):
        yield Case(f"{t}_{name}", [t], text, t, ones, want)
    yield Case(f"{t}_eq_self", [t], "x0 == x0", "bool", ones, lambda a: int(not f.is_nan(a)))
    yield Case(f"{t}_ne_self", [t], "x0 != x0", "bool", ones, lambda a: int(f.is_nan(a)))
    for name, text, want in (
        ("neg_sub", "-(x0 - x1)", lambda a, b: neg(sub(a, b))),
        ("add_neg", "x0 + (-x1)", sub),
        ("sub_neg", "x0 - (-x1)", add),
        ("mul_neg", "(-x0) * (-x1)", mul),
        ("neg_mul", "-(x0 * x1)", lambda a, b: neg(mul(a, b))),
        ("add_sub", "(x0 + x1) - x1", lambda a, b: sub(add(a, b), b)),
        ("mul_div", "x0 * x1 / x1", lambda a, b: div(mul(a, b), b)),
        ("common", "x0 * x1 + x0 * x0", lambda a, b: add(mul(a, b), mul(a, a))),
    ):
        yield Case(f"{t}_{name}", [t, t], text, t, x.pairs, want)
    for name, text, want in (
        ("mul_then_add", "x0 * x1 + x2", lambda a, b, c: add(mul(a, b), c)),
        ("mul_then_sub", "x0 * x1 - x2", lambda a, b, c: sub(mul(a, b), c)),
        ("sub_mul", "x2 - x0 * x1", lambda a, b, c: sub(c, mul(a, b))),
        ("left_sum", "x0 + x1 + x2", lambda a, b, c: add(add(a, b), c)),
        ("right_sum", "x0 + (x1 + x2)", lambda a, b, c: add(a, add(b, c))),
        ("clamp", "if x0 < x1 { x1 } else if x0 > x2 { x2 } else { x0 }",
         lambda a, b, c: b if ref.compare(f, a, b) & 4 else c if ref.compare(f, a, c) & 16 else a),
    ):
        yield Case(f"{t}_{name}", [t] * 3, text, t, x.threes, want)
    for bits, signed in INTS:
        i, values = integer(bits, signed), x.ints(bits, signed)
        yield Case(f"{t}_{i}_{t}", [t], f"(x0 as {i}) as {t}", t, x.ones, lambda a, b=bits, s=signed: from_int(f, ref.to_int(f, a, b, s)))
        yield Case(f"{i}_{t}_{i}", [i], f"(x0 as {t}) as {i}", i, values, lambda v, b=bits, s=signed: ref.to_int(f, from_int(f, v), b, s))
        yield Case(f"{i}_{wide}_{t}", [i], f"(x0 as {wide}) as {t}", t, values, lambda v: ref.convert(g, f, from_int(g, v)))
    if f is F32:
        up = lambda a: ref.convert(F32, F64, a)
        for name, op, fn in ARITHMETIC:
            yield Case(f"wide_{name}", [t, t], f"((x0 as f64) {op} (x1 as f64)) as f32", t, x.pairs,
                       lambda a, b, fn=fn: ref.convert(F64, F32, fn(F64, up(a), up(b))))


def lanes(f, x):
    """The operations and the patterns that lanes have, and the other lane operations."""
    t = NAME[f.bits]
    splat = lambda u, b: f"__{vector(u)}_splat({literal(u, b)})"
    for case in (*operations(f, x), *patterns(f, x, splat)):
        if set(case.types) == {case.result} == {t} and not any(w in case.text for w in (" as ", "if ", "trunc", "ceil")):
            yield case
    for name, text, want in (
        ("lt", "x0.lt(x1)", lambda a, b: ref.compare(f, a, b) >> 2 & 1),
        ("ne", "x0.ne(x1)", lambda a, b: ref.compare(f, a, b) >> 1 & 1),
    ):
        yield Case(f"{t}_{name}", [t, t], text, t, x.pairs, lambda a, b, want=want: want(a, b) * (f.bias << f.frac))
    yield Case(f"{t}_select", [t] * 3, f"{vector(t)}.select(x0, x1, x2)", t, x.threes, lambda a, b, c: b if a & ~f.sign else c)
    yield Case(f"{t}_builtin_min", [t, t], f"__{vector(t)}_min(x0, x1)", t, x.pairs, lambda a, b: b if ref.compare(f, b, a) & 4 else a)
    yield Case(f"{t}_builtin_max", [t, t], f"__{vector(t)}_max(x0, x1)", t, x.pairs, lambda a, b: b if ref.compare(f, b, a) & 16 else a)
    if f is F32:
        yield Case("f32_to_i32", ["f32"], "__f32x4_to_i32(x0)", "i32", x.ones, lambda a: ref.to_int(f, a, 32, True))
        yield Case("i32_to_f32", ["i32"], "__f32x4_from_i32(x0)", "f32", x.ints(32, True), lambda v: from_int(f, v))
    else:
        # The low lanes and the high lanes of the result. The test reads the first two.
        for name, text in (("low", "simd.pack_f32x4(x0, __f64x2_splat(0.0))"), ("high", "simd.swap_halves_f32x4(simd.pack_f32x4(__f64x2_splat(0.0), x0))")):
            yield Case(f"pack_{name}", ["f64"], text, "f32", x.ones + x.f32_halves(), lambda a: ref.convert(F64, F32, a))


class Program:
    def __init__(self, fault):
        self.parts, self.calls, self.checks, self.fault = [PRELUDE], [], set(), fault

    def words(self, name, values):
        self.parts.append(f"const {name}: i64[] = [{', '.join(map(word, values))}];")

    def wanted(self, values):
        """The expected bits. For a fault, the first of them is wrong."""
        if self.fault:
            self.fault, values = False, [int(values[0] == 0)] + values[1:]
        return values

    def check(self, t):
        """The name of the function that compares a value of the type t."""
        if t not in self.checks:
            self.checks.add(t)
            want = to_word(t, from_word(t, "want")) if t != "bool" else "want"
            nan = f" && !(nan{t[1:]}(got) && nan{t[1:]}(w))" if t[0] == "f" else ""
            self.parts.append(f"function check_{t}(name: string, k: i32, v: {t}, want: i64): i32 {{\n"
                              f"  let got = {to_word(t, 'v')};\n  let w = {want};\n"
                              f"  if got != w{nan} {{ wrong(name, k, got, w) }} else {{ 0 }}\n}}")
        return f"check_{t}"

    def code(self, case):
        """The case as a function of values that the compiler does not know."""
        size, check = len(case.types) + 1, self.check(case.result)
        table = [w for row, want in zip(case.rows, self.wanted(case.want)) for w in (*row, want)]
        self.words(f"T_{case.name}", table)
        params = ", ".join(f"x{k}: {t}" for k, t in enumerate(case.types))
        args = ", ".join(from_word(t, f"T_{case.name}[k * {size} + {n}]") for n, t in enumerate(case.types))
        self.parts.append(f"@noinline function op_{case.name}({params}): {case.result} {{ {case.text} }}")
        self.parts.append(f"function run_{case.name}(): i32 {{\n  let bad = 0;\n  for k in 0..T_{case.name}.len() / {size} {{\n"
                          f"    if bad < 4 {{ bad += {check}(\"{case.name}\", k, op_{case.name}({args}), T_{case.name}[k * {size} + {size - 1}]); }}\n"
                          "  }\n  bad\n}")
        self.calls.append(f"run_{case.name}()")

    def lanes(self, case):
        """The case as a function of lanes. Each lane has a different row.

        Rows after the first fill the last group, because the first can have the fault."""
        size, width, check = len(case.types) + 1, int(vector(case.types[0])[-1]), self.check(case.result)
        rows, want = case.rows, self.wanted(case.want)
        extra = -len(rows) % width
        self.words(f"T_{case.name}", [w for row, v in zip(rows + rows[1:][:extra], want + want[1:][:extra]) for w in (*row, v)])
        cell = lambda n, lane: f"T_{case.name}[(k + {lane}) * {size} + {n}]"
        args = ", ".join(f"__{vector(t)}_of({', '.join(from_word(t, cell(n, lane)) for lane in range(width))})" for n, t in enumerate(case.types))
        params = ", ".join(f"x{k}: {vector(t)}" for k, t in enumerate(case.types))
        self.parts.append(f"@noinline function op_{case.name}({params}): {vector(case.result)} {{ {case.text} }}")
        tests = "".join(f"      bad += {check}(\"{case.name}\", k + {lane}, __{vector(case.result)}_lane(got, {lane}), {cell(size - 1, lane)});\n" for lane in range(width))
        self.parts.append(f"function run_{case.name}(): i32 {{\n  let bad = 0;\n  for group in 0..T_{case.name}.len() / {size * width} {{\n    let k = group * {width};\n"
                          f"    if bad < 4 {{\n      let got = op_{case.name}({args});\n{tests}    }}\n  }}\n  bad\n}}")
        self.calls.append(f"run_{case.name}()")

    def constants(self, case, r, count):
        """The case as expressions of literals. Some are in a `const`."""
        check, pick = self.check(case.result), sorted(r.sample(range(len(case.rows)), min(count, len(case.rows))))
        want = self.wanted([case.want[k] for k in pick])
        for start in range(0, len(pick), 50):
            lines = []
            for n, k in enumerate(pick[start:start + 50], start):
                text = case.text
                for m, t in enumerate(case.types):
                    text = text.replace(f"x{m}", literal(t, case.rows[k][m]))
                if n % 4 == 0 and "." not in case.text and " as " not in case.text:
                    self.parts.append(f"const C_{case.name}_{n}: {case.result} = {text};")
                    text = f"C_{case.name}_{n}"
                lines.append(f"  bad += {check}(\"{case.name}\", {n}, {text}, {word(want[n])});")
            self.parts.append(f"function run_{case.name}_{start}(): i32 {{\n  let bad = 0;\n" + "\n".join(lines) + "\n  bad\n}")
            self.calls.append(f"run_{case.name}_{start}()")

    def loop(self, name, params, t, body, args, want):
        """A function that gives an array of the type t."""
        check = self.check(t)
        self.words(f"W_{name}", self.wanted(want))
        self.parts.append(f"@noinline function loop_{name}({params}): {t}[] {{ {body} }}")
        self.parts.append(f"function run_{name}(): i32 {{\n  let got = loop_{name}({args});\n"
                          f"  if got.len() != W_{name}.len() {{ return wrong(\"{name} length\", 0, got.len() as i64, W_{name}.len() as i64); }}\n"
                          f"  let bad = 0;\n  for k in 0..got.len() {{\n    if bad < 4 {{ bad += {check}(\"{name}\", k, got[k], W_{name}[k]); }}\n  }}\n  bad\n}}")
        self.calls.append(f"run_{name}()")

    def text(self):
        main = "".join(f"  bad += {call};\n" for call in self.calls)
        return "\n".join(self.parts) + f"\nfunction main(): i32 {{\n  let bad = 0;\n{main}  print(\"bad \" + bad.to_string());\n  if bad == 0 {{ 0 }} else {{ 1 }}\n}}\n"


def loops(p, f, r, n):
    """Loops over arrays of n values, which can use the lanes of a vector."""
    t, g = NAME[f.bits], F64 if f is F32 else F32
    wide, tag = NAME[g.bits], f"{NAME[f.bits]}_{n}"
    add, sub, mul, div = (lambda a, b, fn=fn: fn(f, a, b) for _, _, fn in ARITHMETIC)
    edges = ref.boundaries(f)
    draw = lambda: [r.choice(edges) if r.random() < 0.4 else ref.draw(f, r) for _ in range(n)]
    a, b, c = draw(), draw(), draw()
    for name, values in zip("ABC", (a, b, c)):
        p.words(f"{name}_{tag}", values)
    params, args = ", ".join(f"{v}: {t}[]" for v in "abc"), ", ".join(f"read_{t}({v}_{tag})" for v in "ABC")
    each = lambda u, e: f"let out: {u}[] = []; for i in 0..a.len() {{ out = out.append({e}); }} out"
    half = f.round(Fraction(3, 2))
    for name, text, want in (
        ("add", "a[i] + b[i]", lambda x, y, z: add(x, y)),
        ("sub", "a[i] - b[i]", lambda x, y, z: sub(x, y)),
        ("mul", "a[i] * b[i]", lambda x, y, z: mul(x, y)),
        ("div", "a[i] / b[i]", lambda x, y, z: div(x, y)),
        ("mul_add", "a[i] * b[i] + c[i]", lambda x, y, z: add(mul(x, y), z)),
        ("scaled", "a[i] + 1.5 * b[i]", lambda x, y, z: add(x, mul(half, y))),
        ("sqrt", "a[i].sqrt()", lambda x, y, z: ref.sqrt(f, x)),
        ("neg", "-a[i]", lambda x, y, z: negate(f, x)),
        ("abs", "a[i].abs()", lambda x, y, z: x & ~f.sign),
        ("max", "if a[i] > b[i] { a[i] } else { b[i] }", lambda x, y, z: x if ref.compare(f, x, y) & 16 else y),
        ("min", "if a[i] < b[i] { a[i] } else { b[i] }", lambda x, y, z: x if ref.compare(f, x, y) & 4 else y),
        ("there_and_back", f"(a[i] as {wide}) as {t}", lambda x, y, z: ref.convert(g, f, ref.convert(f, g, x))),
    ):
        p.loop(f"{name}_{tag}", params, t, each(t, text), args, [want(*row) for row in zip(a, b, c)])
    p.loop(f"less_{tag}", params, "bool", each("bool", "a[i] < b[i]"), args, [ref.compare(f, x, y) >> 2 & 1 for x, y in zip(a, b)])
    p.loop(f"convert_{tag}", params, wide, each(wide, f"a[i] as {wide}"), args, [ref.convert(f, g, x) for x in a])
    for bits, signed in INTS:
        i = integer(bits, signed)
        p.loop(f"to_{i}_{tag}", params, i, each(i, f"a[i] as {i}"), args, [ref.to_int(f, x, bits, signed) for x in a])
        values = ref.halfway_ints(f, r, bits, signed, n // 2 + 1)[:n]
        p.words(f"I_{i}_{tag}", values)
        p.loop(f"from_{i}_{tag}", f"a: {i}[]", t, each(t, f"a[i] as {t}"), f"read_{i}(I_{i}_{tag})", [from_int(f, v) for v in values])
    # A sum keeps the order of the source. The values are near one, so that
    # a different order gives a different sum.
    near = [r.getrandbits(1) << f.bits - 1 | f.bias + r.randrange(-12, 12) << f.frac | r.getrandbits(f.frac) for _ in range(2 * n)]
    a, b = near[:n], near[n:]
    p.words(f"N_{tag}", a)
    p.words(f"M_{tag}", b)
    total = dot = 0
    most = a[0]
    for x, y in zip(a, b):
        total, dot = add(total, x), add(dot, mul(x, y))
        most = x if ref.compare(f, x, most) & 16 else most
    params, args = f"a: {t}[], b: {t}[]", f"read_{t}(N_{tag}), read_{t}(M_{tag})"
    fold = lambda first, e: f"let s: {t} = {first}; for i in 0..a.len() {{ s = {e}; }} [s]"
    p.loop(f"sum_{tag}", params, t, fold("0.0", "s + a[i]"), args, [total])
    p.loop(f"dot_{tag}", params, t, fold("0.0", "s + a[i] * b[i]"), args, [dot])
    p.loop(f"most_{tag}", params, t, fold("a[0]", "if a[i] > s { a[i] } else { s }"), args, [most])
    p.loop(f"fold_{tag}", params, t, f"[a.fold(0.0, (s: {t}, x: {t}) => s + x)]", args, [total])


def main():
    kind, count = sys.argv[1], int(sys.argv[2])
    p, r = Program("--fault" in sys.argv), random.Random(754)
    if kind == "loops":
        for t in ("f32", "f64", "i32", "u32", "i64", "u64"):
            p.parts.append(f"function read_{t}(words: i64[]): {t}[] {{ words.map((w: i64) => {from_word(t, 'w')}) }}")
    for f in (F32, F64):
        if kind == "loops":
            for n in sorted({1, 7, 64, count}):
                loops(p, f, r, n)
            continue
        x = Inputs(f, r, count)
        for case in {"patterns": patterns, "lanes": lanes}.get(kind, operations)(f, x):
            if kind == "lanes":
                p.lanes(case)
            elif kind == "constants":
                p.constants(case, r, count)
            else:
                p.code(case)
    sys.stdout.write(p.text())


main()

# Reed-Solomon codes

This module adds check symbols to a block of data, and corrects the errors of a block. It is the error correction of the QR code, Data Matrix and Aztec symbologies.

## Model

A *symbol* is a number of `bits` bits, and a *block* is an array of symbols. The symbols are the elements of a `Field` with `2^bits` elements. `field(bits, polynomial)` makes the field. Bit `i` of `polynomial` is the coefficient of `x^i` of the field polynomial. For example, the field of QR code has 8 bits and the polynomial `x^8 + x^4 + x^3 + x^2 + 1`, which is 285.

A `Code` adds a fixed number of check symbols to a block. `code(f, checks, first)` makes the code whose generator polynomial has the roots `a^first` to `a^(first + checks - 1)`. `a` is the element 2 of the field. QR code has `first` 0. Data Matrix and Aztec have `first` 1.

`c.checks(data)` gives the check symbols of the data symbols. A block is the data symbols and then the check symbols. `c.repair(block)` corrects a block that has errors.

## Contracts

- `bits` is 2 to 12, and `polynomial` is a primitive polynomial of degree `bits`. `primitive(bits, polynomial)` tells if it is. `field` does not examine its arguments.
- Each symbol is in 0 to `f.order`, which is `2^bits - 1`.
- A block has at most `f.order` symbols, with its check symbols.
- `repair` corrects at most `checks / 2` errors. It gives None for a block with more errors that it can find. A block with many more errors can look like a different block with few errors. Then `repair` gives that block.
- `repair` gives the full block and the number of the symbols that it changed.
- `checks` and `repair` take time in proportion to the length of the block times the number of check symbols.

## Executable example

```fern test name=std-reedsolomon-example
import "std/option";
import "std/reedsolomon";

function main(): i32 {
  // The first block of the symbol of figure 1 of ISO/IEC 18004 annex I.
  let c = reedsolomon.code(reedsolomon.field(8, 285), 10, 0);
  let data = [16, 32, 12, 86, 97, 128, 236, 17, 236, 17, 236, 17, 236, 17, 236, 17];
  let checks = c.checks(data);
  if (checks != [165, 36, 212, 193, 237, 54, 199, 135, 44, 85]) { return 1; }
  let block = data;
  for s in checks {
    block = block.append(s);
  }
  let damaged = block.with(0, 99).with(7, 0).with(20, 1);
  let Some(r) = c.repair(damaged) else { return 2; };
  if (r.block != block || r.errors != 3) { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<field>>

<<code>>

<<checks>>

<<repair>>
```

### Introduction

```fern
<<introduction>>=
// Reed-Solomon codes over a field of 2^bits elements: the check symbols of
// a block, and the correction of its errors.

import "std/i32";
import "std/option";
```

### Field

The field keeps the powers of `a` and the logarithm of each element. The product of two elements is the power of the sum of their logarithms. The table of the powers has each power two times, so that this sum needs no reduction.

```fern
<<field>>=
// A field of `order + 1` elements. `exp[i]` is `a^i` for `i` in 0 to
// `2 * order - 1`, and `log[x]` is the logarithm of the element `x`.
pub struct Field { order: i32, exp: i32[], log: i32[] }

// True when the powers of 2 with the polynomial `polynomial` give each
// element of the field of `bits` bits but 0.
pub function primitive(bits: i32, polynomial: i32): boolean {
  // A polynomial with no constant term has the factor x.
  if (bits < 2 || bits > 12 || polynomial >> bits != 1 || (polynomial & 1) == 0) {
    return false;
  }
  let order = (1 << bits) - 1;
  let x = 1;
  for i in 1..order {
    x <<= 1;
    if (x > order) {
      x ^= polynomial;
    }
    if (x == 1) {
      return false;
    }
  }
  return true;
}

pub function field(bits: i32, polynomial: i32): Field {
  let order = (1 << bits) - 1;
  let exp = __alloc_i32(2 * order);
  let log = __alloc_i32(order + 1);
  let x = 1;
  for i in 0..order {
    exp = exp.with(i, x);
    exp = exp.with(i + order, x);
    log = log.with(x, i);
    x <<= 1;
    if (x > order) {
      x ^= polynomial;
    }
  }
  return Field { order: order, exp: exp, log: log };
}

pub function (f: Field) mul(x: i32, y: i32): i32 {
  if (x == 0 || y == 0) {
    return 0;
  }
  return f.exp[f.log[x] + f.log[y]];
}

// `x` divided by `y`, which is not 0.
pub function (f: Field) div(x: i32, y: i32): i32 {
  if (x == 0) {
    return 0;
  }
  return f.exp[f.log[x] + f.order - f.log[y]];
}

// The power `i` of `a`, for an `i` that is not negative.
pub function (f: Field) power(i: i32): i32 {
  return f.exp[i % f.order];
}
```

### Code

The generator polynomial is the product of `x - a^i` for each root `a^i`. In a field of `2^bits` elements, a difference is the same as a sum, and a sum is the XOR of the two numbers.

```fern
<<code>>=
// A code with `generator.len()` check symbols. `generator` has the
// coefficients of the generator polynomial from the highest power down,
// with no leading coefficient, which is 1.
pub struct Code { field: Field, first: i32, generator: i32[] }

pub function code(f: Field, checks: i32, first: i32): Code {
  let n = checks.max(0);
  let g = __alloc_i32(n);
  if (n > 0) {
    g = g.with(n - 1, 1);
  }
  for i in 0..n {
    // The logarithm of the root.
    let root = (first + i) % f.order;
    // The coefficients before this one are 0.
    for j in (n - 2 - i).max(0)..n {
      let c = if (g[j] == 0) { 0 } else { f.exp[f.log[g[j]] + root] };
      if (j + 1 < n) {
        c ^= g[j + 1];
      }
      g = g.with(j, c);
    }
  }
  return Code { field: f, first: first, generator: g };
}
```

### Check symbols

The check symbols are the remainder of the data polynomial times `x^checks`, divided by the generator polynomial. The first data symbol is the coefficient of the highest power.

```fern
<<checks>>=
// The logarithm of each coefficient of the generator, or -1 for a
// coefficient that is 0.
function (c: Code) logs(): i32[] {
  let n = c.generator.len();
  let out = __alloc_i32(n);
  for j in 0..n {
    out = out.with(j, if (c.generator[j] == 0) { -1 } else { c.field.log[c.generator[j]] });
  }
  return out;
}

pub function (c: Code) checks(data: [i32]): i32[] {
  let f = c.field;
  let g = c.logs();
  let n = g.len();
  // The last entry is always 0. Thus each step has the same form.
  let r = __alloc_i32(n + 1);
  for i in 0..data.len() {
    let factor = data[i] ^ r[0];
    if (factor == 0) {
      for j in 0..n {
        r = r.with(j, r[j + 1]);
      }
    } else {
      let log = f.log[factor];
      for j in 0..n {
        r = r.with(j, r[j + 1] ^ (if (g[j] < 0) { 0 } else { f.exp[g[j] + log] }));
      }
    }
  }
  return r.slice(0, n);
}
```

### Repair

A code with `n` check symbols gives `n` syndromes for a block. They are the values of the block polynomial at the roots of the generator. When each syndrome is 0, the block has no error.

The Berlekamp-Massey algorithm gives the error locator polynomial from the syndromes. The roots of that polynomial give the places of the errors, and the Forney algorithm gives the value of each error. A block with more than `n / 2` errors does not decode: its locator has too many roots, or has a root that is not a place in the block.

```fern
<<repair>>=
// A block after its correction, and the number of the symbols that the
// correction changed.
pub struct Repair { block: i32[], errors: i32 }

// The value at `x` of the polynomial `p`, which has its lowest power first
// and `len` coefficients.
function (f: Field) eval(p: i32[], len: i32, x: i32): i32 {
  let acc = 0;
  let i = len - 1;
  while (i >= 0) {
    acc = f.mul(acc, x) ^ p[i];
    i -= 1;
  }
  return acc;
}

// The `n` syndromes of the block `b`, which has its highest power first.
function (c: Code) syndromes(b: [i32], n: i32): i32[] {
  let f = c.field;
  let s = __alloc_i32(n);
  // Each symbol adds one step to each syndrome. Thus the steps of the
  // different syndromes do not wait for one another.
  for i in 0..b.len() {
    // The logarithm of the root of the syndrome `j`.
    let root = c.first % f.order;
    for j in 0..n {
      let acc = s[j];
      s = s.with(j, if (acc == 0) { b[i] } else { f.exp[f.log[acc] + root] ^ b[i] });
      root = if (root + 1 == f.order) { 0 } else { root + 1 };
    }
  }
  return s;
}

function all_zero(s: i32[]): boolean {
  for x in s {
    if (x != 0) {
      return false;
    }
  }
  return true;
}

// The error locator polynomial of the syndromes `s`, lowest power first,
// and its degree (Berlekamp-Massey).
function locator(f: Field, s: i32[]): (i32[], i32) {
  let n = s.len();
  let c = __alloc_i32(n + 1).with(0, 1);
  let prev = __alloc_i32(n + 1).with(0, 1);
  let degree = 0;
  let shift = 1;
  let last = 1;
  for r in 0..n {
    let d = s[r];
    for i in 1..degree + 1 {
      d ^= f.mul(c[i], s[r - i]);
    }
    if (d == 0) {
      shift += 1;
    } else {
      let scale = f.div(d, last);
      let next = c.clone();
      for i in 0..n + 1 - shift {
        next = next.with(i + shift, next[i + shift] ^ f.mul(scale, prev[i]));
      }
      if (2 * degree <= r) {
        degree = r + 1 - degree;
        prev = c;
        last = d;
        shift = 1;
      } else {
        shift += 1;
      }
      c = next;
    }
  }
  return (c, degree);
}

// The value at `x` of the derivative of the locator `p` of degree
// `degree`. In a field of characteristic 2, only the odd powers stay.
function (f: Field) slope(p: i32[], degree: i32, x: i32): i32 {
  let square = f.mul(x, x);
  let acc = 0;
  let i = if (degree % 2 == 1) { degree } else { degree - 1 };
  while (i >= 1) {
    acc = f.mul(acc, square) ^ p[i];
    i -= 2;
  }
  return acc;
}

// The error evaluator polynomial: the product of the syndromes and the
// locator `lambda`, without the powers from `s.len()`.
function evaluator(f: Field, s: i32[], lambda: i32[], degree: i32): i32[] {
  let n = s.len();
  let omega = __alloc_i32(n);
  for i in 0..n {
    let acc = 0;
    for j in 0..(i + 1).min(degree + 1) {
      acc ^= f.mul(lambda[j], s[i - j]);
    }
    omega = omega.with(i, acc);
  }
  return omega;
}

// The block `b` with its errors corrected. `b` has its highest power
// first, and its last symbols are the check symbols. None when the block
// has more errors than half of the number of its check symbols.
pub function (c: Code) repair(b: [i32]): Option[Repair] {
  let f = c.field;
  let n = c.generator.len();
  let out = __alloc_i32(b.len());
  for i in 0..b.len() {
    out = out.with(i, b[i]);
  }
  let s = c.syndromes(b, n);
  if (all_zero(s)) {
    return Some(Repair { block: out, errors: 0 });
  }
  let (lambda, degree) = locator(f, s);
  if (degree * 2 > n) {
    return None;
  }
  let omega = evaluator(f, s, lambda, degree);
  // The value of the error at the place `a^power` has the factor
  // `a^(power * (1 - first))`.
  let turn = ((1 - c.first) % f.order + f.order) % f.order;
  let found = 0;
  for power in 0..b.len().min(f.order) {
    let inverse = f.exp[(f.order - power) % f.order];
    if (f.eval(lambda, degree + 1, inverse) == 0) {
      let below = f.slope(lambda, degree, inverse);
      if (below == 0) {
        return None;
      }
      let at = b.len() - 1 - power;
      let scale = f.exp[(power as i64 * (turn as i64) % (f.order as i64)) as i32];
      out = out.with(at, out[at] ^ f.mul(scale, f.div(f.eval(omega, n, inverse), below)));
      found += 1;
    }
  }
  if (found != degree) {
    return None;
  }
  return Some(Repair { block: out, errors: degree });
}
```

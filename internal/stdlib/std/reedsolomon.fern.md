# Reed-Solomon codes

This module adds check symbols to a block of data, and corrects the errors of a block. It is the error correction of the QR code, Data Matrix, Aztec and PDF417 symbologies.

## Model

A *symbol* is a number of `bits` bits, and a *block* is an array of symbols. The symbols are the elements of a `Field` with `2^bits` elements. `field(bits, polynomial)` makes the field. Bit `i` of `polynomial` is the coefficient of `x^i` of the field polynomial. For example, the field of QR code has 8 bits and the polynomial `x^8 + x^4 + x^3 + x^2 + 1`, which is 285.

A `Code` adds a fixed number of check symbols to a block. `code(f, checks, first)` makes the code whose generator polynomial has the roots `a^first` to `a^(first + checks - 1)`. `a` is the element 2 of the field. QR code has `first` 0. Data Matrix and Aztec have `first` 1.

`c.checks(data)` gives the check symbols of the data symbols. A block is the data symbols and then the check symbols. `c.repair(block)` corrects a block that has errors.

A `PrimeCode` is a code whose symbols are the integers modulo a prime. `prime_code(prime, root, checks, first)` makes the code whose generator polynomial has the roots `root^first` to `root^(first + checks - 1)`. It has `checks` and `repair` too. PDF417 has the prime 929, the root 3 and `first` 1.

`c.repair_with(block, erasures)` of a `PrimeCode` also takes the places of the symbols that the caller could not read.

## Contracts

- `bits` is 2 to 12, and `polynomial` is a primitive polynomial of degree `bits`. `primitive(bits, polynomial)` tells if it is. `field` does not examine its arguments.
- Each symbol is in 0 to `f.order`, which is `2^bits - 1`.
- A block has at most `f.order` symbols, with its check symbols.
- `repair` corrects at most `checks / 2` errors. It gives None for a block with more errors that it can find. A block with many more errors can look like a different block with few errors. Then `repair` gives that block.
- `repair` gives the full block and the number of the symbols that it changed.
- `checks` and `repair` take time in proportion to the length of the block times the number of check symbols.
- `prime` is a prime in 3 to 46337, and the powers of `root` give each element but 0. `primitive_root(prime, root)` tells if they do. `prime_code` does not examine its arguments.
- Each symbol of a `PrimeCode` is in 0 to `prime - 1`, and a block has at most `prime - 1` symbols.
- `repair_with` corrects a block when two times the number of its errors plus the number of its erasures is at most `checks`. The number of errors that it gives does not include the erasures. A `Code` has no `repair_with`.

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

<<prime code>>
```

### Introduction

```fern
<<introduction>>=
// Reed-Solomon codes over a field of 2^bits elements and over the integers
// modulo a prime: the check symbols of a block, and the correction of its
// errors.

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

### Codes over a prime field

The integers modulo a prime are a field too. A sum is the sum of the two numbers modulo the prime, and a difference is not the same as a sum. Thus the generator, the check symbols and the correction each have a sign that the code above does not need.

The powers of a primitive element give each element but 0, so the tables of a `Field` hold the products of a prime field too. The check symbols are the remainder with its sign changed. The block is then a multiple of the generator, and each syndrome of a block with no error is 0.

The value of the error at the place `X` is `-X^(1 - first) * omega(1 / X) / lambda'(1 / X)`. `lambda` is the error locator, `lambda'` is its derivative, and `omega` is the error evaluator.

An *erasure* is a symbol whose place is known and whose value is not. A reader has one where it could not read a symbol. An erasure uses one check symbol, and an error uses two.

The erasures have their own locator, which the places give directly. The product of that locator and the syndromes has the erasures removed: its higher coefficients are the syndromes of the errors only. Berlekamp-Massey finds the error locator from them. The product of the two locators then gives the value at each place, with the same formula.

```fern
<<prime code>>=
// True when `prime` is a prime in 3 to 46337, and the powers of `root`
// give each element of the integers modulo `prime` but 0.
pub function primitive_root(prime: i32, root: i32): boolean {
  if (prime < 3 || prime > 46337 || root < 2 || root >= prime) {
    return false;
  }
  let d = 2;
  while (d * d <= prime) {
    if (prime % d == 0) {
      return false;
    }
    d += 1;
  }
  let x = root;
  for i in 1..prime - 1 {
    if (x == 1) {
      return false;
    }
    x = x * root % prime;
  }
  return x == 1;
}

// The products of the integers modulo `prime`, as the powers and the
// logarithms of the primitive element `root`. `order` is `prime - 1`.
pub function prime_field(prime: i32, root: i32): Field {
  let order = prime - 1;
  let exp = __alloc_i32(2 * order);
  let log = __alloc_i32(prime);
  let x = 1;
  for i in 0..order {
    exp = exp.with(i, x);
    exp = exp.with(i + order, x);
    log = log.with(x, i);
    x = x * root % prime;
  }
  return Field { order: order, exp: exp, log: log };
}

// A code over the integers modulo `prime`, with `generator.len()` check
// symbols. `generator` has the coefficients of the generator polynomial
// from the highest power down, with no leading coefficient, which is 1.
pub struct PrimeCode { field: Field, prime: i32, first: i32, generator: i32[] }

// The code whose generator polynomial has the roots `root^first` to
// `root^(first + checks - 1)`.
pub function prime_code(prime: i32, root: i32, checks: i32, first: i32): PrimeCode {
  let f = prime_field(prime, root);
  let n = checks.max(0);
  let g = __alloc_i32(n);
  for i in 0..n {
    let r = f.power(first + i);
    // The product of the polynomial of degree `i` and `x - r`. The
    // coefficients before `n - 1 - i` are 0.
    for j in n - 1 - i..n {
      // The leading coefficient is 1, and it is not in `g`.
      let old = if (j == n - 1 - i) { 1 } else { g[j] };
      let c = (prime - f.mul(old, r)) % prime;
      if (j + 1 < n) {
        c = (c + g[j + 1]) % prime;
      }
      g = g.with(j, c);
    }
  }
  return PrimeCode { field: f, prime: prime, first: first, generator: g };
}

pub function (c: PrimeCode) checks(data: [i32]): i32[] {
  let f = c.field;
  let p = c.prime;
  let n = c.generator.len();
  // The last entry is always 0. Thus each step has the same form.
  let r = __alloc_i32(n + 1);
  for i in 0..data.len() {
    let factor = (data[i] + r[0]) % p;
    for j in 0..n {
      r = r.with(j, (r[j + 1] + p - f.mul(factor, c.generator[j])) % p);
    }
  }
  for j in 0..n {
    r = r.with(j, (p - r[j]) % p);
  }
  return r.slice(0, n);
}

// The `n` syndromes of the block `b`, which has its highest power first.
function (c: PrimeCode) syndromes(b: [i32], n: i32): i32[] {
  let f = c.field;
  let s = __alloc_i32(n);
  for i in 0..b.len() {
    // The logarithm of the root of the syndrome `j`.
    let root = c.first % f.order;
    for j in 0..n {
      let acc = s[j];
      s = s.with(j, ((if (acc == 0) { 0 } else { f.exp[f.log[acc] + root] }) + b[i]) % c.prime);
      root = if (root + 1 == f.order) { 0 } else { root + 1 };
    }
  }
  return s;
}

// The error locator polynomial of the syndromes `s`, lowest power first,
// and its degree (Berlekamp-Massey).
function (c: PrimeCode) locator(s: i32[]): (i32[], i32) {
  let f = c.field;
  let p = c.prime;
  let n = s.len();
  let lambda = __alloc_i32(n + 1).with(0, 1);
  let prev = __alloc_i32(n + 1).with(0, 1);
  let degree = 0;
  let shift = 1;
  let last = 1;
  for r in 0..n {
    let d = s[r];
    for i in 1..degree + 1 {
      d = (d + f.mul(lambda[i], s[r - i])) % p;
    }
    if (d == 0) {
      shift += 1;
    } else {
      let scale = f.div(d, last);
      let next = lambda.clone();
      for i in 0..n + 1 - shift {
        next = next.with(i + shift, (next[i + shift] + p - f.mul(scale, prev[i])) % p);
      }
      if (2 * degree <= r) {
        degree = r + 1 - degree;
        prev = lambda;
        last = d;
        shift = 1;
      } else {
        shift += 1;
      }
      lambda = next;
    }
  }
  return (lambda, degree);
}

// The value at `x` of the polynomial `q`, which has its lowest power first
// and `len` coefficients.
function (c: PrimeCode) eval(q: i32[], len: i32, x: i32): i32 {
  let acc = 0;
  let i = len - 1;
  while (i >= 0) {
    acc = (c.field.mul(acc, x) + q[i]) % c.prime;
    i -= 1;
  }
  return acc;
}

// The value at `x` of the derivative of the locator `q` of degree
// `degree`.
function (c: PrimeCode) slope(q: i32[], degree: i32, x: i32): i32 {
  let acc = 0;
  let i = degree;
  while (i >= 1) {
    acc = (c.field.mul(acc, x) + i % c.prime * q[i]) % c.prime;
    i -= 1;
  }
  return acc;
}

// The error evaluator polynomial: the product of the syndromes and the
// locator `lambda`, without the powers from `s.len()`.
function (c: PrimeCode) evaluator(s: i32[], lambda: i32[], degree: i32): i32[] {
  let n = s.len();
  let omega = __alloc_i32(n);
  for i in 0..n {
    let acc = 0;
    for j in 0..(i + 1).min(degree + 1) {
      acc = (acc + c.field.mul(lambda[j], s[i - j])) % c.prime;
    }
    omega = omega.with(i, acc);
  }
  return omega;
}

// The polynomial whose roots are `1 / X` for the place `X` of each entry
// of `erasures`, lowest power first: the product of `1 - X * x`. `len` is
// the length of the block.
function (c: PrimeCode) erasure_locator(len: i32, erasures: [i32]): i32[] {
  let f = c.field;
  let gamma = __alloc_i32(erasures.len() + 1).with(0, 1);
  for k in 0..erasures.len() {
    let x = f.exp[(len - 1 - erasures[k]) % f.order];
    let i = k + 1;
    while (i >= 1) {
      gamma = gamma.with(i, (gamma[i] + c.prime - f.mul(x, gamma[i - 1])) % c.prime);
      i -= 1;
    }
  }
  return gamma;
}

// The syndromes `s` without the effect of the erasures of the locator
// `gamma`: the coefficients from the power `gamma.len() - 1` of the
// product of the two polynomials. They are the syndromes of the errors
// only, and there is one fewer for each erasure.
function (c: PrimeCode) without_erasures(s: i32[], gamma: i32[]): i32[] {
  let e = gamma.len() - 1;
  let t = __alloc_i32(s.len() - e);
  for r in e..s.len() {
    let acc = 0;
    for i in 0..e + 1 {
      acc = (acc + c.field.mul(gamma[i], s[r - i])) % c.prime;
    }
    t = t.with(r - e, acc);
  }
  return t;
}

// The product of the polynomial `a` of degree `da` and the polynomial `b`
// of degree `db`, lowest power first.
function (c: PrimeCode) product(a: i32[], da: i32, b: i32[], db: i32): i32[] {
  let out = __alloc_i32(da + db + 1);
  for i in 0..da + 1 {
    for j in 0..db + 1 {
      out = out.with(i + j, (out[i + j] + c.field.mul(a[i], b[j])) % c.prime);
    }
  }
  return out;
}

// True when each entry of `erasures` is a place of a block of `len`
// symbols.
function places(erasures: [i32], len: i32): boolean {
  for at in erasures {
    if (at < 0 || at >= len) {
      return false;
    }
  }
  return true;
}

// The block `b` with its errors corrected. `b` has its highest power
// first, and its last symbols are the check symbols. None when the block
// has more errors than half of the number of its check symbols.
pub function (c: PrimeCode) repair(b: [i32]): Option[Repair] {
  return c.repair_with(b, []);
}

// The block `b` with its errors and its erasures corrected. Each entry of
// `erasures` is the index of a symbol of `b` whose value is not known.
// `errors` of the result does not count the erasures. None when two times
// the errors plus the erasures is more than the number of check symbols,
// or when `erasures` has an index two times or an index that is not in
// `b`.
pub function (c: PrimeCode) repair_with(b: [i32], erasures: [i32]): Option[Repair] {
  let f = c.field;
  let p = c.prime;
  let n = c.generator.len();
  let out = __alloc_i32(b.len());
  for i in 0..b.len() {
    out = out.with(i, b[i]);
  }
  let s = c.syndromes(b, n);
  if (all_zero(s)) {
    return Some(Repair { block: out, errors: 0 });
  }
  let known = erasures.len();
  if (known > n || !places(erasures, b.len().min(f.order))) {
    return None;
  }
  let gamma = c.erasure_locator(b.len(), erasures);
  let (errors, count) = c.locator(c.without_erasures(s, gamma));
  if (count * 2 > n - known) {
    return None;
  }
  // The roots of `lambda` are the places of the errors and of the erasures.
  let lambda = c.product(errors, count, gamma, known);
  let degree = count + known;
  let omega = c.evaluator(s, lambda, degree);
  let turn = ((1 - c.first) % f.order + f.order) % f.order;
  let found = 0;
  for power in 0..b.len().min(f.order) {
    let inverse = f.exp[(f.order - power) % f.order];
    if (c.eval(lambda, degree + 1, inverse) == 0) {
      let below = c.slope(lambda, degree, inverse);
      if (below == 0) {
        return None;
      }
      let at = b.len() - 1 - power;
      let scale = f.exp[(power as i64 * (turn as i64) % (f.order as i64)) as i32];
      // The symbol less the error, which has a minus sign.
      out = out.with(at, (out[at] + f.mul(scale, f.div(c.eval(omega, n, inverse), below))) % p);
      found += 1;
    }
  }
  if (found != degree) {
    return None;
  }
  return Some(Repair { block: out, errors: count });
}
```

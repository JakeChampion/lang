# The functions of PDF files

This module reads the functions of a PDF file and gives their values. A function takes one or more numbers and gives one or more numbers. `std/pdf/render` uses a function for the tint of a `Separation` or a `DeviceN` colour, and for the colours of a shading.

## Model

A PDF file has four types of function. A function of type 0 has a table of *samples*, and its value is between the samples near its inputs. A function of type 2 has one input `x`. Each output goes from a first number to a second number with a power of `x`.

A function of type 3 has one input and a list of functions with one input. Each function of the list has a part of the domain. A function of type 4 is a *program* in a small part of the PostScript language.

`function_of(d, o, budget)` reads the function object `o` of the document `d`. `eval(x)` gives the outputs of a function for the inputs `x`. `steps()` gives a number in proportion to the work of one `eval`. A program with a budget of work uses that number.

Each function has a *domain*: the least value and the largest value of each input. `eval` moves an input outside the domain to the nearest value in it. A function can also have a *range*, which does the same to each output.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- `function_of` gives `None` for an object that is not a function of the types 0, 2, 3 and 4. It also gives `None` for a function with no domain, with more than `MAX_INPUTS` inputs or with more than `MAX_OUTPUTS` outputs.
- `function_of` takes the cost of its work from the budget, and gives the budget that stays. Each read of an indirect object uses the cost that `std/pdf/read` gives for it. The bytes of a table and of a program also use the budget. A read that starts with a budget below 0 gives `None`.
- A function of type 0 has 8 inputs at most, and 67108864 samples at most. A sample has 1, 2, 4, 8, 12, 16, 24 or 32 bits. The module gives `None` when the stream has fewer samples than the sizes tell. The value is linear between the samples for each `Order`.
- A function of type 2 gives the number 0 for a power that is not a finite number.
- A function of type 3 can have functions of type 3 in it, 8 deep at most. Each function of its list must have one input, and the same count of outputs.
- A program of type 4 has the operators of the PDF standard, and `if` and `ifelse` with their blocks, 32 deep at most. A program with a different word, with a block in a different place, or with more than 65536 steps gives `None`.
- The stack of a program holds 100 values. A program that needs more, or that takes a value from an empty stack, gives the number 0 for each output.
- A program does not stop for the type of a value. An operator that needs integers removes the fraction of each number. `not` of a boolean gives the other boolean, and `not` of a number changes each bit of its integer.
- A division by 0 gives 0. So does the square root of a negative number, and the logarithm of a number that is not positive. So does each result that is not a finite number.
- `eval` reads the number 0 for an input that `x` does not have. An input that is not a number has the least value of its domain.

## Executable example

```fern test name=std-pdf-func-example
import "std/option";
import "std/pdf";
import "std/pdf/func";
import "std/pdf/read";
import "std/result";

function main(): i32 {
  let program = "{ dup mul 1 exch sub }";
  let file = "%PDF-1.4\n"
    + "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
    + "2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n"
    + "3 0 obj\n<< /FunctionType 2 /Domain [0 1] /C0 [1 0 0] /C1 [0 0 1] /N 1 >>\nendobj\n"
    + "4 0 obj\n<< /FunctionType 4 /Domain [0 1] /Range [0 1] /Length " + program.len().to_string() + " >>\nstream\n" + program + "\nendstream\nendobj\n"
    + "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else { return 1; };
  let (first, left) = func.function_of(d, d.object(3), 100000i64);
  let Some(blend) = first else { return 2; };
  let mid = blend.eval([0.25]);
  if (blend.inputs != 1 || blend.outputs != 3 || mid[0] != 0.75 || mid[1] != 0.0 || mid[2] != 0.25) {
    return 3;
  }
  // The second function is a stream, so the read needs its reference.
  let (second, _) = func.function_of(d, pdf.Ref(4), left);
  let Some(curve) = second else { return 4; };
  return if (curve.eval([0.5])[0] == 0.75 && curve.eval([7.0])[0] == 0.0) { 0 } else { 5 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads and evaluates the functions of PDF files.
import "std/f64";
import "std/i32";
import "std/i64";
import "std/option";
import "std/pdf";
import "std/pdf/read";
import "std/result";

<<functions>>

<<tables>>

<<programs>>

<<the stack>>

<<the read>>

<<pub function eval>>
```

### Functions

```fern
<<functions>>=
// The most inputs and the most outputs of a function.
pub const MAX_INPUTS: i32 = 32;

pub const MAX_OUTPUTS: i32 = 32;

// The most functions of type 3 in a function of type 3.
const DEPTH: i32 = 8;

// The samples of a function of type 0. `size` has the count of the samples
// for each input. Each number of `data` has `bits` bits. `encode` gives
// the places in the table of the ends of the domain of each input.
// `decode` gives the outputs of the least sample and of the largest
// sample.
struct Table { size: i32[], bits: i32, encode: f64[], decode: f64[], data: u8[] }

// The program of a function of type 4. An item of `code` has an operator
// in its low 8 bits. The other bits have the index of a number in
// `numbers`, or the index of the item after a jump.
struct Program { code: i32[], numbers: f64[] }

// What gives the outputs of a function.
enum Law {
  Sampled(Table),
  // The outputs for the input 0, the outputs for the input 1, and the
  // power.
  Exponential(f64[], f64[], f64),
  // The functions, and the input at which each function after the first
  // starts. The last array has the two inputs that each function gets
  // for the ends of its part.
  Stitching(Function[], f64[], f64[]),
  Calculator(Program),
}

// A function. `domain` has two numbers for each input: its least value and
// its largest value. `range` has the same for each output, or it is
// empty.
pub struct Function { inputs: i32, outputs: i32, domain: f64[], range: f64[], law: Law }

// `x` in the range from `lo` to `hi`. A value that is not a number gives
// `lo`.
@inline
function clipped(x: f64, lo: f64, hi: f64): f64 {
  if (!(x > lo)) {
    return lo;
  }
  return if (x > hi) { hi } else { x };
}

// The place of `x` in the range from `c` to `d`, when `x` is in the range
// from `a` to `b`.
@inline
function moved(x: f64, a: f64, b: f64, c: f64, d: f64): f64 {
  if (a == b) {
    return c;
  }
  return c + (x - a) * (d - c) / (b - a);
}

// `x`, or 0 for a value that is not a finite number.
@inline
function finite(x: f64): f64 {
  return if (x.is_finite()) { x } else { 0.0 };
}
```

### Tables

A table has one sample for each point of a grid, and the grid has one direction for each input. The first input changes most quickly in the data. `sampled` finds the cell of the grid that has the inputs. The value is the sum of the samples at the corners of that cell, each with a weight. A corner with the weight 0 is not read.

```fern
<<tables>>=
// The most inputs of a function of type 0.
const TABLE_INPUTS: i32 = 8;

// The most samples of a table.
const SAMPLES: i64 = 67108864i64;

// The number `i` of the data of `t`.
function (t: Table) number(i: i64): f64 {
  let first = i * (t.bits as i64);
  let at = (first >> 3i64) as i32;
  let need = (first & 7i64) as i32 + t.bits;
  let value = 0i64;
  let have = 0;
  while (have < need) {
    value = value << 8i64 | t.data[at + have / 8] as i64;
    have += 8;
  }
  return (value >> (have - need) as i64 & (1i64 << t.bits as i64) - 1i64) as f64;
}

// The place in the table of the input `x` of the direction `k`: the index
// of the sample before it, and the part of the way to the next sample.
function (t: Table) place(x: f64, k: i32, domain: [f64]): (i32, f64) {
  let last = (t.size[k] - 1) as f64;
  let e = clipped(moved(x, domain[2 * k], domain[2 * k + 1], t.encode[2 * k], t.encode[2 * k + 1]), 0.0, last);
  let cell = e as i32;
  return (cell, e - cell as f64);
}

// The outputs of the table `t` for the inputs `v`, before the range.
function (t: Table) sampled(v: [f64], domain: [f64], outputs: i32): f64[] {
  let m = t.size.len();
  let cells = __alloc_i32(m);
  let parts = __alloc_f64(m);
  for k in 0..m {
    let (cell, part) = t.place(v[k], k, domain);
    cells = cells.with(k, cell);
    parts = parts.with(k, part);
  }
  let out = __alloc_f64(outputs);
  for corner in 0..1 << m {
    let weight = 1.0;
    let index = 0i64;
    let stride = 1i64;
    for k in 0..m {
      let up = corner >> k & 1;
      weight *= if (up == 1) { parts[k] } else { 1.0 - parts[k] };
      index += (cells[k] + up) as i64 * stride;
      stride *= t.size[k] as i64;
    }
    if (weight != 0.0) {
      for j in 0..outputs {
        out = out.with(j, out[j] + weight * t.number(index * (outputs as i64) + j as i64));
      }
    }
  }
  let most = ((1i64 << t.bits as i64) - 1i64) as f64;
  for j in 0..outputs {
    out = out.with(j, moved(out[j], 0.0, most, t.decode[2 * j], t.decode[2 * j + 1]));
  }
  return out;
}
```

### Programs

A program is a block: `{`, then numbers, operators and blocks, then `}`. A block in a block is for `if` or `ifelse` only. `{ a } if` takes a boolean from the stack and does `a` when it is true. `{ a } { b } ifelse` does `a` or `b`.

The module changes a program into a list of steps with jumps. `JUMP_IF_NOT` is before the first block of a choice, and it goes to the end of that block. `JUMP` is between the two blocks of `ifelse`, and it goes to the end of the second block. A jump always goes forward, so a program does each step one time at most.

```fern
<<programs>>=
const PUSH: i32 = 0;

const JUMP_IF_NOT: i32 = 3;

const JUMP: i32 = 4;

// The operators in the order of their numbers. The operator `NAMES[k]`
// has the number `CODES[k]`. The tens of a number tell the group of the
// operator.
const NAMES: string[] = [
  "true", "false",
  "abs", "neg", "ceiling", "floor", "round", "truncate", "cvi", "cvr",
  "sqrt", "sin", "cos", "ln", "log", "not",
  "add", "sub", "mul", "div", "idiv", "mod", "exp", "atan",
  "eq", "ne", "gt", "ge", "lt", "le",
  "and", "or", "xor", "bitshift",
  "pop", "exch", "dup", "copy", "index", "roll",
];

const CODES: i32[] = [
  1, 2,
  10, 11, 12, 13, 14, 15, 16, 17,
  20, 21, 22, 23, 24, 25,
  30, 31, 32, 33, 34, 35, 36, 37,
  40, 41, 42, 43, 44, 45,
  50, 51, 52, 53,
  60, 61, 62, 63, 64, 65,
];

// The most blocks in a block.
const BLOCKS: i32 = 32;

// The most steps of a program.
const STEPS: i32 = 65536;

// A program that the module makes from the bytes of a stream. `at` is the
// index of the next byte. `bad` is true after a part that is not a
// program.
struct Maker { code: i32[], numbers: f64[], at: i32, bad: boolean }

function (own m: Maker) failed(): Maker {
  return Maker { ...m, bad: true };
}

// `m` with one more step.
function (own m: Maker) step(operator: i32, more: i32): Maker {
  let Maker { code, numbers, at, bad } = m;
  let full = code.len() >= STEPS;
  return Maker { code: code.append(more << 8 | operator), numbers: numbers, at: at, bad: bad || full };
}

// `m` with the jump at the index `jump` to the end of the steps.
function (own m: Maker) landed(jump: i32): Maker {
  let Maker { code, numbers, at, bad } = m;
  let step = code.len() << 8 | code[jump] & 255;
  return Maker { code: code.with(jump, step), numbers: numbers, at: at, bad: bad };
}

@inline
function is_space(c: u8): boolean {
  return c == 32u8 || c == 10u8 || c == 13u8 || c == 9u8 || c == 12u8 || c == 0u8;
}

// The index of the first byte from `at` that is not white space and not
// in a comment.
function after_space(b: [u8], at: i32): i32 {
  let comment = false;
  while (at < b.len()) {
    let c = b[at];
    if (comment) {
      comment = c != 10u8 && c != 13u8;
    } else if (c == 37u8) {
      comment = true;
    } else if (!is_space(c)) {
      return at;
    }
    at += 1;
  }
  return at;
}

// The index after the word that starts at `at`.
function word_end(b: [u8], at: i32): i32 {
  while (at < b.len() && !is_space(b[at]) && b[at] != 123u8 && b[at] != 125u8 && b[at] != 37u8) {
    at += 1;
  }
  return at;
}

// The index after the digits from `at`.
function digits_end(b: [u8], at: i32): i32 {
  while (at < b.len() && b[at] >= 48u8 && b[at] <= 57u8) {
    at += 1;
  }
  return at;
}

// The value of the digits of `b` from `from` to before `to`, as a whole
// number.
function digits(b: [u8], from: i32, to: i32): f64 {
  let n = 0.0;
  for i in from..to {
    n = n * 10.0 + (b[i] - 48u8) as f64;
  }
  return n;
}

@inline
function is_sign(c: u8): boolean {
  return c == 43u8 || c == 45u8;
}

// 10 to the power `n`.
function ten_to(n: i32): f64 {
  let scale = 1.0;
  for i in 0..n.min(400) {
    scale *= 10.0;
  }
  return scale;
}

// The digits and the fraction of `w` from the index `start`: their value,
// the index after them, and the count of the digits.
function decimal(w: [u8], start: i32): (f64, i32, i32) {
  let whole = digits_end(w, start);
  if (whole >= w.len() || w[whole] != 46u8) {
    return (digits(w, start, whole), whole, whole - start);
  }
  let end = digits_end(w, whole + 1);
  return (digits(w, start, whole) + digits(w, whole + 1, end) / ten_to(end - whole - 1), end, end - start - 1);
}

// The power of 10 that the exponent of `w` at the index `at` gives, and
// the index after the exponent. A word with no exponent there gives 1.
function exponent(w: [u8], at: i32): (f64, i32) {
  if (at >= w.len() || w[at] != 101u8 && w[at] != 69u8) {
    return (1.0, at);
  }
  let start = if (at + 1 < w.len() && is_sign(w[at + 1])) { at + 2 } else { at + 1 };
  let end = digits_end(w, start);
  if (end == start) {
    return (1.0, at);
  }
  let scale = ten_to(digits(w, start, end.min(start + 4)) as i32);
  return (if (w[at + 1] == 45u8) { 1.0 / scale } else { scale }, end);
}

// The number that the word `w` writes, or `None`. A number has a sign,
// digits, a point, digits and an exponent. It has one digit or more
// before its exponent.
function number_of(w: [u8]): Option[f64] {
  let start = if (w.len() > 0 && is_sign(w[0])) { 1 } else { 0 };
  let (value, after, count) = decimal(w, start);
  let (scale, end) = exponent(w, after);
  if (end != w.len() || count < 1) {
    return None;
  }
  let x = finite(value * scale);
  return Some(if (w[0] == 45u8) { -x } else { x });
}

// True when the bytes of `b` from `from` to before `to` are `name`.
function is_word(b: [u8], from: i32, to: i32, name: string): boolean {
  let n = name.as_bytes();
  if (to - from != n.len()) {
    return false;
  }
  for k in 0..n.len() {
    if (b[from + k] != n[k]) {
      return false;
    }
  }
  return true;
}

// The number of the operator whose name is the bytes of `b` from `from`
// to before `to`, or -1.
function operator_of(b: [u8], from: i32, to: i32): i32 {
  for k in 0..NAMES.len() {
    if (is_word(b, from, to, NAMES[k])) {
      return CODES[k];
    }
  }
  return -1;
}

// `m` with the step of the word of `b` from `m.at` to before `end`.
function (own m: Maker) word(b: [u8], end: i32): Maker {
  if let Some(n) = number_of(b[m.at:end]) {
    let Maker { code, numbers, at: _, bad } = m;
    let index = numbers.len();
    let next = Maker { code: code, numbers: numbers.append(n), at: end, bad: bad };
    return next.step(PUSH, index);
  }
  let operator = operator_of(b, m.at, end);
  if (operator < 0) {
    return m.failed();
  }
  let next = Maker { ...m, at: end };
  return next.step(operator, 0);
}

// True when the word `name` is at the index `at` of `b`.
function has_word(b: [u8], at: i32, name: string): boolean {
  return is_word(b, at, word_end(b, at), name);
}

// `m` with the steps of a choice. `m.at` is after the `{` of its first
// block, and it ends after `if` or `ifelse`.
function (own m: Maker) choice(b: [u8], depth: i32): Maker {
  if (depth >= BLOCKS) {
    return m.failed();
  }
  let first = m.code.len();
  m = m.step(JUMP_IF_NOT, 0).block(b, depth + 1);
  let at = after_space(b, m.at);
  if (m.bad || at >= b.len() || b[at] != 123u8) {
    let ok = !m.bad && has_word(b, at, "if");
    let done = Maker { ...m, at: at + 2, bad: !ok };
    return done.landed(first);
  }
  let second = m.code.len();
  m = m.step(JUMP, 0).landed(first);
  m = Maker { ...m, at: at + 1 };
  m = m.block(b, depth + 1);
  let end = after_space(b, m.at);
  let ok = !m.bad && has_word(b, end, "ifelse");
  let done = Maker { ...m, at: end + 6, bad: !ok };
  return done.landed(second);
}

// `m` with the steps of a block. `m.at` is after the `{` of the block, and
// it ends after its `}`.
function (own m: Maker) block(b: [u8], depth: i32): Maker {
  while (!m.bad) {
    let at = after_space(b, m.at);
    if (at >= b.len()) {
      return m.failed();
    }
    if (b[at] == 125u8) {
      return Maker { ...m, at: at + 1 };
    }
    m = Maker { ...m, at: if (b[at] == 123u8) { at + 1 } else { at } };
    m = if (b[at] == 123u8) { m.choice(b, depth) } else { m.word(b, word_end(b, at)) };
  }
  return m;
}

// The program of the bytes `b`, or `None`.
function program_of(b: [u8]): Option[Program] {
  let at = after_space(b, 0);
  if (at >= b.len() || b[at] != 123u8) {
    return None;
  }
  let start = Maker { code: [], numbers: [], at: at + 1, bad: false };
  let m = start.block(b, 0);
  if (m.bad) {
    return None;
  }
  return Some(Program { code: m.code, numbers: m.numbers });
}
```

### The stack

A value of the stack is a number or a boolean. The stack keeps a boolean as the number 1 or 0, and `logic` tells which values are booleans.

```fern
<<the stack>>=
// The most values of the stack.
const STACK: i32 = 100;

// The stack of a program: the first `n` of `v`. `bad` is true after a
// step that the stack cannot do.
struct Stack { v: f64[], logic: u8[], n: i32, bad: boolean }

// The integer of `x`, in the range of 32 bits.
function whole(x: f64): i32 {
  if (!(x > -2147483648.0)) {
    return if (x == x) { -2147483648 } else { 0 };
  }
  return if (x >= 2147483647.0) { 2147483647 } else { x as i32 };
}

@inline
function truth(b: boolean): f64 {
  return if (b) { 1.0 } else { 0.0 };
}

// The result of an operator from 10 to 17 for the number `a`.
function shaped(operator: i32, a: f64): f64 {
  if (operator == 10) {
    return a.abs();
  }
  if (operator == 11) {
    return -a;
  }
  if (operator == 12) {
    return a.ceil();
  }
  if (operator == 13) {
    return a.floor();
  }
  if (operator == 14) {
    return (a + 0.5).floor();
  }
  return if (operator == 17) { a } else { a.trunc() };
}

// The result of an operator from 20 to 24 for the number `a`. The result
// is not a finite number when the operator has no result for `a`.
function curved(operator: i32, a: f64): f64 {
  if (operator == 20) {
    return a.sqrt();
  }
  if (operator == 21) {
    return a.to_radians().sin();
  }
  if (operator == 22) {
    return a.to_radians().cos();
  }
  return if (operator == 23) { a.log() } else { a.log10() };
}

// The angle in degrees from 0 to 360 whose tangent is `a / b`.
function angle(a: f64, b: f64): f64 {
  let degrees = a.atan2(b).to_degrees();
  return if (degrees < 0.0) { degrees + 360.0 } else { degrees };
}

// The result of `idiv`, which is the operator 34, or of `mod` for the
// integers `i` and `j`.
function divided(operator: i32, i: i32, j: i32): f64 {
  if (j == 0) {
    return 0.0;
  }
  if (j == -1) {
    return if (operator == 34) { -(i as f64) } else { 0.0 };
  }
  return (if (operator == 34) { i / j } else { i % j }) as f64;
}

// The result of an operator from 30 to 37 for the numbers `a` and `b`.
// The result is not a finite number when the operator has no result for
// them.
function joined(operator: i32, a: f64, b: f64): f64 {
  if (operator == 30) {
    return a + b;
  }
  if (operator == 31) {
    return a - b;
  }
  if (operator == 32) {
    return a * b;
  }
  if (operator == 36) {
    return a.pow(b);
  }
  if (operator == 37) {
    return angle(a, b);
  }
  if (operator == 33) {
    return a / b;
  }
  return divided(operator, whole(a), whole(b));
}

// The result of an operator from 40 to 45 for the numbers `a` and `b`.
function compared(operator: i32, a: f64, b: f64): boolean {
  if (operator == 40) {
    return a == b;
  }
  if (operator == 41) {
    return a != b;
  }
  if (operator == 42) {
    return a > b;
  }
  if (operator == 43) {
    return a >= b;
  }
  return if (operator == 44) { a < b } else { a <= b };
}

// The integer `i` after a shift of `by` bits to the left. A negative
// count is a shift to the right, which keeps the sign.
function shifted(i: i32, by: i32): i32 {
  if (by >= 32) {
    return 0;
  }
  if (by >= 0) {
    return i << by;
  }
  return i >> (-by).min(31);
}

// The result of an operator from 50 to 53 for the integers of `a` and
// `b`.
function bits_of(operator: i32, a: f64, b: f64): f64 {
  let (i, j) = (whole(a), whole(b));
  if (operator == 50) {
    return (i & j) as f64;
  }
  if (operator == 51) {
    return (i | j) as f64;
  }
  return (if (operator == 52) { i ^ j } else { shifted(i, j) }) as f64;
}

// `s` with the result of an operator with one operand. A result that is
// not a finite number is 0.
function (own s: Stack) one(operator: i32): Stack {
  let Stack { v, logic, n, bad } = s;
  if (n < 1) {
    return Stack { v: v, logic: logic, n: n, bad: true };
  }
  let a = v[n - 1];
  if (operator != 25) {
    let x = if (operator < 20) { shaped(operator, a) } else { curved(operator, a) };
    return Stack { v: v.with(n - 1, finite(x)), logic: logic.with(n - 1, 0u8), n: n, bad: bad };
  }
  let x = if (logic[n - 1] == 1u8) { 1.0 - a } else { (whole(a) ^ -1) as f64 };
  return Stack { v: v.with(n - 1, x), logic: logic, n: n, bad: bad };
}

// `s` with the result of an operator with two operands.
function (own s: Stack) two(operator: i32): Stack {
  let Stack { v, logic, n, bad } = s;
  if (n < 2) {
    return Stack { v: v, logic: logic, n: n, bad: true };
  }
  let (a, b) = (v[n - 2], v[n - 1]);
  let both = logic[n - 2] & logic[n - 1];
  if (operator < 40) {
    return Stack { v: v.with(n - 2, finite(joined(operator, a, b))), logic: logic.with(n - 2, 0u8), n: n - 1, bad: bad };
  }
  if (operator < 50) {
    return Stack { v: v.with(n - 2, truth(compared(operator, a, b))), logic: logic.with(n - 2, 1u8), n: n - 1, bad: bad };
  }
  return Stack { v: v.with(n - 2, bits_of(operator, a, b)), logic: logic.with(n - 2, if (operator == 53) { 0u8 } else { both }), n: n - 1, bad: bad };
}

// `s` with one more value.
function (own s: Stack) push(x: f64, kind: u8): Stack {
  let Stack { v, logic, n, bad } = s;
  if (n >= STACK) {
    return Stack { v: v, logic: logic, n: n, bad: true };
  }
  return Stack { v: v.with(n, x), logic: logic.with(n, kind), n: n + 1, bad: bad };
}

// `s` with its top `count` values again.
function (own s: Stack) copied(count: i32): Stack {
  if (count < 0 || count > s.n || s.n + count > STACK) {
    return Stack { ...s, bad: true };
  }
  let Stack { v, logic, n, bad } = s;
  for k in 0..count {
    v = v.with(n + k, v[n - count + k]);
    logic = logic.with(n + k, logic[n - count + k]);
  }
  return Stack { v: v, logic: logic, n: n + count, bad: bad };
}

// `s` with its top `count` values moved up by `by` places. A value that
// goes off the top comes back at the bottom of them.
function (own s: Stack) rolled(count: i32, by: i32): Stack {
  if (count < 0 || count > s.n) {
    return Stack { ...s, bad: true };
  }
  if (count < 2) {
    return s;
  }
  let Stack { v, logic, n, bad } = s;
  let base = n - count;
  let shift = (by % count + count) % count;
  let values = __alloc_f64(count);
  let kinds = __alloc_u8(count);
  for k in 0..count {
    values = values.with((k + shift) % count, v[base + k]);
    kinds = kinds.with((k + shift) % count, logic[base + k]);
  }
  for k in 0..count {
    v = v.with(base + k, values[k]);
    logic = logic.with(base + k, kinds[k]);
  }
  return Stack { v: v, logic: logic, n: n, bad: bad };
}

// `s` after `copy`, `index` or `roll`, which take their counts from the
// stack.
function (own s: Stack) counted(operator: i32): Stack {
  let need = if (operator == 65) { 2 } else { 1 };
  if (s.n < need) {
    return Stack { ...s, bad: true };
  }
  let top = whole(s.v[s.n - 1]);
  let below = if (need == 2) { whole(s.v[s.n - 2]) } else { 0 };
  let rest = Stack { ...s, n: s.n - need };
  if (operator == 63) {
    return rest.copied(top);
  }
  if (operator == 65) {
    return rest.rolled(below, top);
  }
  if (top < 0 || top >= rest.n) {
    return Stack { ...rest, bad: true };
  }
  let at = rest.n - 1 - top;
  let (x, kind) = (rest.v[at], rest.logic[at]);
  return rest.push(x, kind);
}

// `s` after an operator from 60 to 65.
function (own s: Stack) arranged(operator: i32): Stack {
  if (operator >= 63) {
    return s.counted(operator);
  }
  if (s.n < 1) {
    return Stack { ...s, bad: true };
  }
  if (operator == 60) {
    return Stack { ...s, n: s.n - 1 };
  }
  if (operator == 62) {
    let (x, kind) = (s.v[s.n - 1], s.logic[s.n - 1]);
    return s.push(x, kind);
  }
  return s.rolled(2, 1);
}

// `s` after the operator `operator`, which is not a jump.
function (own s: Stack) after(operator: i32): Stack {
  if (operator < 10) {
    return s.push(truth(operator == 1), 1u8);
  }
  if (operator < 30) {
    return s.one(operator);
  }
  return if (operator < 60) { s.two(operator) } else { s.arranged(operator) };
}

// The stack of the program `p` after its steps, with the inputs `v` on
// the stack at the start.
function (p: Program) run(v: [f64]): Stack {
  let s = Stack { v: __alloc_f64(STACK), logic: __alloc_u8(STACK), n: 0, bad: false };
  for x in v {
    s = s.push(x, 0u8);
  }
  let at = 0;
  while (at < p.code.len() && !s.bad) {
    let operator = p.code[at] & 255;
    let more = p.code[at] >> 8;
    at += 1;
    if (operator == PUSH) {
      s = s.push(p.numbers[more], 0u8);
    } else if (operator == JUMP) {
      at = more;
    } else if (operator == JUMP_IF_NOT) {
      if (s.n < 1) {
        return Stack { ...s, bad: true };
      }
      at = if (s.v[s.n - 1] == 0.0) { more } else { at };
      s = Stack { ...s, n: s.n - 1 };
    } else {
      s = s.after(operator);
    }
  }
  return s;
}

// The outputs of the program `p` for the inputs `v`, before the range.
function (p: Program) outputs_for(v: [f64], outputs: i32): f64[] {
  let out = __alloc_f64(outputs);
  let s = p.run(v);
  if (s.bad || s.n < outputs) {
    return out;
  }
  for j in 0..outputs {
    out = out.with(j, s.v[s.n - outputs + j]);
  }
  return out;
}
```

### The read

```fern
<<the read>>=
// The numbers of the array at the key `key` of `dict`, and the budget
// that stays. A key with no array gives no numbers.
function numbers(d: read.Document, dict: pdf.Object, key: string, budget: i64): (f64[], i64) {
  let out: f64[] = [];
  let (value, cost) = d.get_with_cost(dict, key);
  budget -= cost;
  if let pdf.List(items) = value {
    budget -= items.len() as i64;
    for item in items {
      if (budget >= 0i64) {
        let (number, more) = d.resolved_with_cost(item);
        out = out.append(read.real(number));
        budget -= more;
      }
    }
  }
  return (out, budget);
}

// The bytes of the stream `number`, or `None`, and the budget that stays.
function bytes_of(d: read.Document, number: i32, budget: i64): (Option[u8[]], i64) {
  if (number < 0 || budget < 0i64) {
    return (None, budget);
  }
  let most = if (budget < d.limit as i64) { budget as i32 } else { d.limit };
  let (stream, cost) = d.stream_with_cost(number, most);
  let Ok(data) = stream else {
    return (None, budget - cost);
  };
  if (data.codec != "") {
    return (None, budget - cost);
  }
  return (Some(data.bytes), budget - cost - data.bytes.len() as i64);
}

// The count of the samples of a table with the sizes `size`, or -1 for
// sizes that the module does not read.
function grid(size: [f64]): i64 {
  let count = 1i64;
  for s in size {
    if (!(s >= 1.0) || s > SAMPLES as f64) {
      return -1i64;
    }
    count *= s as i64;
    if (count > SAMPLES) {
      return -1i64;
    }
  }
  return count;
}

const BITS: i32[] = [1, 2, 4, 8, 12, 16, 24, 32];

// The numbers `given`, or `otherwise` when `given` has fewer than `count`
// numbers.
function or_else(given: f64[], otherwise: f64[], count: i32): f64[] {
  return if (given.len() >= count) { given } else { otherwise };
}

// The law of the function of type 0 in the stream `number`, and the
// budget that stays. `inputs` and `range` are those of the function.
function table_of(d: read.Document, number: i32, dict: pdf.Object, inputs: i32, range: f64[], budget: i64): (Option[Law], i64) {
  let (size, first) = numbers(d, dict, "Size", budget);
  let (encode, second) = numbers(d, dict, "Encode", first);
  let (decode, third) = numbers(d, dict, "Decode", second);
  let bits = read.int_of(d.get(dict, "BitsPerSample"), 0);
  let count = grid(size);
  let outputs = range.len() / 2;
  if (size.len() != inputs || inputs > TABLE_INPUTS || count < 0i64 || !BITS.contains(bits)) {
    return (None, third);
  }
  let (stream, left) = bytes_of(d, number, third);
  let Some(data) = stream else {
    return (None, left);
  };
  if ((count * (outputs as i64) * (bits as i64) + 7i64) / 8i64 > data.len() as i64) {
    return (None, left);
  }
  let sizes: i32[] = [];
  let ends: f64[] = [];
  for s in size {
    sizes = sizes.append(s as i32);
    ends = ends.append(0.0).append((s as i32 - 1) as f64);
  }
  return (Some(Sampled(Table { size: sizes, bits: bits, encode: or_else(encode, ends, 2 * inputs), decode: or_else(decode, range, 2 * outputs), data: data })), left);
}

// The law of the function of type 2 with the dictionary `dict`, its count
// of outputs, and the budget that stays.
function power_of(d: read.Document, dict: pdf.Object, budget: i64): (Law, i32, i64) {
  let (c0, first) = numbers(d, dict, "C0", budget);
  let (c1, second) = numbers(d, dict, "C1", first);
  let (n, cost) = d.get_with_cost(dict, "N");
  let from = if (c0.len() == 0) { [0.0] } else { c0 };
  let to = if (c1.len() == 0) { [1.0] } else { c1 };
  let outputs = from.len().min(to.len()).min(MAX_OUTPUTS);
  return (Exponential(from, to, read.real(n)), outputs, second - cost);
}

// The functions of the array at the key `Functions` of `dict`, and the
// budget that stays. The array is empty when one of them is not a
// function with one input, or when two of them have different counts of
// outputs.
function list_of(d: read.Document, dict: pdf.Object, budget: i64, depth: i32): (Function[], i64) {
  let out: Function[] = [];
  let (value, cost) = d.get_with_cost(dict, "Functions");
  budget -= cost;
  let pdf.List(items) = value else {
    return (out, budget);
  };
  for item in items {
    let (part, left) = read_at(d, item, budget - 1i64, depth + 1);
    budget = left;
    let Some(f) = part else {
      return ([], budget);
    };
    if (f.inputs != 1 || out.len() > 0 && out[0].outputs != f.outputs) {
      return ([], budget);
    }
    out = out.append(f);
  }
  return (out, budget);
}

// The law of the function of type 3 with the dictionary `dict`, its count
// of outputs, and the budget that stays.
function chain_of(d: read.Document, dict: pdf.Object, budget: i64, depth: i32): (Option[Law], i32, i64) {
  let (parts, first) = list_of(d, dict, budget, depth);
  let (bounds, second) = numbers(d, dict, "Bounds", first);
  let (encode, third) = numbers(d, dict, "Encode", second);
  if (parts.len() == 0 || bounds.len() < parts.len() - 1 || encode.len() < 2 * parts.len()) {
    return (None, 0, third);
  }
  let outputs = parts[0].outputs;
  return (Some(Stitching(parts, bounds, encode)), outputs, third);
}

// The law of the function of type 4 in the stream `number`, and the
// budget that stays.
function steps_of(d: read.Document, number: i32, budget: i64): (Option[Law], i64) {
  let (stream, left) = bytes_of(d, number, budget);
  let Some(data) = stream else {
    return (None, left);
  };
  let Some(p) = program_of(data) else {
    return (None, left);
  };
  return (Some(Calculator(p)), left);
}

// The law of the function of the type `kind`, its count of outputs, and
// the budget that stays. `number` is the object number of a stream, or
// -1.
function law_of(d: read.Document, number: i32, dict: pdf.Object, kind: i32, inputs: i32, range: f64[], budget: i64, depth: i32): (Option[Law], i32, i64) {
  if (kind == 2) {
    let (law, outputs, left) = power_of(d, dict, budget);
    return (Some(law), outputs, left);
  }
  if (kind == 3 && depth < DEPTH) {
    return chain_of(d, dict, budget, depth);
  }
  if (kind == 0) {
    let (law, left) = table_of(d, number, dict, inputs, range, budget);
    return (law, range.len() / 2, left);
  }
  if (kind == 4) {
    let (law, left) = steps_of(d, number, budget);
    return (law, range.len() / 2, left);
  }
  return (None, 0, budget);
}

// The object number of the reference `o`, or -1.
function number_in(o: pdf.Object): i32 {
  if let pdf.Ref(n) = o {
    return n;
  }
  return -1;
}

// The function of the object `o`, and the budget that stays. `depth` is
// the count of the functions of type 3 that the function is in.
function read_at(d: read.Document, o: pdf.Object, budget: i64, depth: i32): (Option[Function], i64) {
  if (budget < 0i64) {
    return (None, budget);
  }
  let number = number_in(o);
  let (dict, cost) = d.resolved_with_cost(o);
  let (domain, first) = numbers(d, dict, "Domain", budget - cost);
  let (range, second) = numbers(d, dict, "Range", first);
  let kind = read.int_of(d.get(dict, "FunctionType"), -1);
  let inputs = domain.len() / 2;
  if (inputs < 1 || inputs > MAX_INPUTS || kind != 0 && kind != 4 && inputs != 1) {
    return (None, second);
  }
  let (found, outputs, left) = law_of(d, number, dict, kind, inputs, range, second, depth);
  let Some(law) = found else {
    return (None, left);
  };
  if (outputs < 1 || outputs > MAX_OUTPUTS) {
    return (None, left);
  }
  return (Some(Function { inputs: inputs, outputs: outputs, domain: domain, range: range, law: law }), left);
}

// The function of the object `o` of the document `d`, and the budget that
// stays. `o` is the dictionary of a function, or a reference to a
// function. A function of the types 0 and 4 is a stream, and the module
// reads it only from a reference.
pub function function_of(d: read.Document, o: pdf.Object, budget: i64): (Option[Function], i64) {
  return read_at(d, o, budget, 0);
}
```

### `eval`

```fern
<<pub function eval>>=
// The outputs of the functions `parts` for the input `x`. `bounds` has
// the input at which each function after the first starts.
function stitched(parts: [Function], bounds: [f64], encode: [f64], domain: [f64], x: f64): f64[] {
  let k = 0;
  while (k < parts.len() - 1 && x >= bounds[k]) {
    k += 1;
  }
  let lo = if (k == 0) { domain[0] } else { bounds[k - 1] };
  let hi = if (k < parts.len() - 1) { bounds[k] } else { domain[1] };
  return parts[k].eval([moved(x, lo, hi, encode[2 * k], encode[2 * k + 1])]);
}

// The outputs of a function of type 2 for the input `x`.
function powered(c0: [f64], c1: [f64], n: f64, x: f64, outputs: i32): f64[] {
  let p = if (n == 1.0) { x } else { finite(x.pow(n)) };
  let out = __alloc_f64(outputs);
  for j in 0..outputs {
    out = out.with(j, c0[j] + p * (c1[j] - c0[j]));
  }
  return out;
}

// The most steps of one `eval` of `f`: a number in proportion to the work
// of the function.
pub function (f: Function) steps(): i64 {
  match (f.law) {
    Sampled(t) => {
      return f.outputs as i64 << t.size.len() as i64;
    },
    Exponential(_, _, _) => {
      return f.outputs as i64;
    },
    Stitching(parts, _, _) => {
      let most = 0i64;
      for part in parts {
        most = most.max(part.steps());
      }
      return most + 1i64;
    },
    Calculator(p) => {
      return p.code.len() as i64 + 1i64;
    }
  }
}

// The outputs of `f` for the inputs `x`.
pub function (f: Function) eval(x: [f64]): f64[] {
  let v = __alloc_f64(f.inputs);
  for k in 0..f.inputs {
    v = v.with(k, clipped(if (k < x.len()) { x[k] } else { 0.0 }, f.domain[2 * k], f.domain[2 * k + 1]));
  }
  let out = match (f.law) {
    Sampled(t) => t.sampled(v, f.domain, f.outputs),
    Exponential(c0, c1, n) => powered(c0, c1, n, v[0], f.outputs),
    Stitching(parts, bounds, encode) => stitched(parts, bounds, encode, f.domain, v[0]),
    Calculator(p) => p.outputs_for(v, f.outputs),
  };
  for j in 0..f.outputs.min(f.range.len() / 2) {
    out = out.with(j, clipped(out[j], f.range[2 * j], f.range[2 * j + 1]));
  }
  return out;
}
```

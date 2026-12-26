# Aztec Code

This module encodes bytes as an Aztec Code symbol, and reads the data from the modules of a symbol. The symbols are those of ISO/IEC 24778.

## Model

A symbol is a square of dark and light modules. A `Code` holds the modules row by row. The middle of a symbol is the *finder*: squares of dark modules, one in the other. The *mode message* is around the finder. It gives the number of layers and the number of data codewords.

The data is in *layers* around the mode message. Each layer is 2 modules thick. A *compact* symbol has a small finder and 1 to 4 layers. A *full* symbol has a larger finder and 1 to 32 layers. A full symbol also has a *reference grid*: lines of alternate dark and light modules, 16 modules apart.

The layers hold *codewords* of 6, 8, 10 or 12 bits. The first codewords are the data, and all the others are the check symbols of `std/reedsolomon`. Thus a symbol that has more space than its data needs gets more error correction.

`encode(data)` gives the smallest symbol for the data. `encode_with(data, options)` selects the shape and the quantity of error correction.

`data_bits(data)` gives the data bits of `encode`, and `encode_bits(bits, options)` makes a symbol from data bits. With the two, a caller can put codes before the data, for example an FNC1 character.

A *reader initialization symbol* holds commands for the reader, not data for the application. `Options.reader_init` makes one, and `Reading.reader_init` is true for one.

`decode(size, modules)` reads a symbol. A `Reading` has the data as one or more parts, because a symbol can change the character set of its bytes with an ECI. `Reading.bytes()` gives the data of all the parts.

`layers(compact, core)` reads only the mode message, from the modules in the middle of a symbol. A scanner knows the finder first. The number of layers gives it the size of the symbol.

## Contracts

- A symbol holds at most 1914 bytes of binary data, or 3832 digits, with the error correction that `encode` selects.
- `encode` selects the character sets and the binary shifts that give the fewest bits. It does not write an ECI, an FNC1 character or a structured append header. `decode` reads them.
- The bits of `data_bits` start in the upper set. Codes that a caller puts before them must end in that set.
- `encode` gives a symbol in which the check symbols are 23% of the codewords plus 3 codewords, or more. `Options.checks` changes the 23.
- `decode` requires the full symbol in its usual position, and no quiet zone. It does not examine the finder or the reference grid.
- `decode` corrects the errors of the mode message and of the codewords, up to half of the number of the check symbols.
- The reader gives the byte 0x1D for an FNC1 character that is not at the start of the data. An FNC1 at the start sets `Reading.fnc1`.
- A reader initialization symbol is a compact symbol of 1 layer or a full symbol of 1 to 22 layers. `encode_with` gives `TooLong` when the data needs a larger symbol.
- The reader does not read an Aztec rune.

## Executable example

```fern test name=std-aztec-example
import "std/aztec";
import "std/result";
import "std/utf8";

function main(): i32 {
  let Ok(c) = aztec.encode("Fern 2026".as_bytes()) else { return 1; };
  if (c.size != 15 || !c.compact || c.layers != 1) { return 2; }
  // The middle of a symbol is a dark module.
  if (!c.dark(7, 7)) { return 3; }
  // Two modules that are wrong do not change the data.
  let m = c.modules.with(3, !c.modules[3]).with(200, !c.modules[200]);
  let Ok(r) = aztec.decode(c.size, m) else { return 4; };
  if (utf8.from_bytes_lossy(r.bytes()) != "Fern 2026") { return 5; }
  if (r.corrected != 2) { return 6; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<layout>>

<<bits>>

<<codewords>>

<<mode message>>

<<character sets>>

<<plan>>

<<encode>>

<<data stream>>

<<decode>>
```

### Introduction

```fern
<<introduction>>=
// Encode bytes as an Aztec Code symbol (ISO/IEC 24778), and read the data
// from the modules of a symbol.

import "core/cmp";
import "core/error";
import "std/i32";
import "std/option";
import "std/reedsolomon";
import "std/result";
```

### Types

```fern
<<types>>=
// A symbol of `size` by `size` modules. `modules` holds the modules row by
// row, and true is a dark module.
pub struct Code { size: i32, compact: boolean, layers: i32, modules: boolean[] }

// The shapes that `encode_with` selects from.
pub enum Shape { Any, Compact, Full }

// `checks` is the smallest part of the codewords that are check symbols, in
// percent. The symbol has 3 more check symbols than that part. `reader_init`
// makes a reader initialization symbol.
pub struct Options { shape: Shape, checks: i32, reader_init: boolean }

// Bytes of the data in one character set. `eci` is the number of the ECI
// assignment for the bytes, or -1 when the symbol gives none.
pub struct Part { eci: i32, bytes: u8[] }

// The FNC1 mode of a symbol. `Gs1` is FNC1 in the first position, for GS1
// data. `Application` is FNC1 after an application indicator of one letter
// or of two digits.
@derive(cmp.Eq)
pub enum Fnc1 { Off, Gs1, Application }

// The place of a symbol in a structured append sequence of `total` symbols,
// from 2 to 26. `index` counts from 0. `id` is the identification of the
// sequence, and it can be empty.
pub struct Append { index: i32, total: i32, id: u8[] }

// What `decode` reads from a symbol. `corrected` is the number of
// codewords that the error correction changed. `reader_init` is true for a
// reader initialization symbol.
pub struct Reading { compact: boolean, layers: i32, parts: Part[], fnc1: Fnc1, append: Option[Append], corrected: i32, reader_init: boolean }

pub enum AztecError {
  // No symbol of the shape holds the data. The payload is the length of the data.
  TooLong(i32),
  // Aztec Code has no symbol of this size, or the number of modules is not
  // the size times the size.
  BadSize,
  // The mode message or the codewords have more errors than the check
  // symbols correct.
  Damaged,
  // The data has a value or a sequence that ISO/IEC 24778 does not permit.
  BadData,
}

impl error.Error for AztecError {}

impl cmp.Display for AztecError {}

pub function (e: AztecError) message(): string {
  return match (e) {
    TooLong(n) => "no symbol holds " + n.to_string() + " bytes",
    BadSize => "not the size of an Aztec Code symbol",
    Damaged => "too many errors",
    BadData => "data that the standard does not permit",
  };
}

pub function (e: AztecError) to_string(): string {
  return "aztec: " + e.message();
}

// The options of `encode`: each shape, and the error correction that the
// standard recommends.
pub function options(): Options {
  return Options { shape: Any, checks: 23, reader_init: false };
}

// The data of all the parts.
pub function (r: Reading) bytes(): u8[] {
  let out: u8[] = [];
  for p in r.parts {
    for b in p.bytes {
      out = out.append(b);
    }
  }
  return out;
}

pub function (c: Code) dark(x: i32, y: i32): boolean {
  if (x < 0 || y < 0 || x >= c.size || y >= c.size) {
    return false;
  }
  return c.modules[y * c.size + x];
}
```

### Layout

The finder of a compact symbol is 9 by 9 modules, and that of a full symbol is 13 by 13. The ring of modules around the finder holds the mode message. Its corners have the *orientation marks*: three dark modules at the top left, two at the top right, and one at the bottom right.

A layer goes around the symbol in four parts. Each part is 2 modules thick, and it starts at a corner of the layer. The first layer is the outer one. The first part goes down the left side, and the second goes along the bottom. The third goes up the right side, and the last goes along the top.

In a full symbol, the lines of the reference grid are not part of the layers. `coordinates` gives the row or the column of the symbol for each row or column of the layers.

```fern
<<layout>>=
// The side of a symbol, in modules.
pub function size_of(compact: boolean, layers: i32): i32 {
  if (compact) {
    return 11 + 4 * layers;
  }
  let base = 14 + 4 * layers;
  return base + 1 + 2 * ((base / 2 - 1) / 15);
}

// The number of the layers of the symbol of `size` modules, or 0.
function layers_of(compact: boolean, size: i32): i32 {
  let most = if (compact) { 4 } else { 32 };
  for layers in 1..most + 1 {
    if (size_of(compact, layers) == size) {
      return layers;
    }
  }
  return 0;
}

// The number of the modules of the layers.
function capacity(compact: boolean, layers: i32): i32 {
  return ((if (compact) { 88 } else { 112 }) + 16 * layers) * layers;
}

// The number of the bits of a codeword.
function word_bits(layers: i32): i32 {
  return if (layers <= 2) { 6 } else if (layers <= 8) { 8 } else if (layers <= 22) { 10 } else { 12 };
}

// The row or the column of the symbol for each row or column of the layers.
function coordinates(compact: boolean, layers: i32): i32[] {
  let base = (if (compact) { 11 } else { 14 }) + 4 * layers;
  let out = __alloc_i32(base);
  if (compact) {
    for i in 0..base {
      out = out.with(i, i);
    }
    return out;
  }
  let half = base / 2;
  let middle = size_of(false, layers) / 2;
  for i in 0..half {
    let offset = i + i / 15;
    out = out.with(half - i - 1, middle - offset - 1);
    out = out.with(half + i, middle + offset + 1);
  }
  return out;
}

// The module of each bit of the layers.
function places(compact: boolean, layers: i32): i32[] {
  let map = coordinates(compact, layers);
  let size = size_of(compact, layers);
  let out = __alloc_i32(capacity(compact, layers));
  let at = 0;
  for i in 0..layers {
    let row = (layers - i) * 4 + (if (compact) { 9 } else { 12 });
    let low = i * 2;
    let high = map.len() - 1 - low;
    for j in 0..row {
      for k in 0..2 {
        let n = at + j * 2 + k;
        out = out.with(n, map[low + j] * size + map[low + k]);
        out = out.with(n + 2 * row, map[high - k] * size + map[low + j]);
        out = out.with(n + 4 * row, map[high - j] * size + map[high - k]);
        out = out.with(n + 6 * row, map[low + k] * size + map[high - j]);
      }
    }
    at += row * 8;
  }
  return out;
}

// The module of each bit of the mode message. The message goes around the
// finder from the top left corner, in the direction of a clock.
function mode_places(compact: boolean, size: i32): i32[] {
  let c = size / 2;
  let side = if (compact) { 7 } else { 10 };
  let r = if (compact) { 5 } else { 7 };
  let out = __alloc_i32(side * 4);
  for i in 0..side {
    // A full symbol has a line of the reference grid through its middle.
    let offset = if (compact) { c - 3 + i } else { c - 5 + i + i / 5 };
    out = out.with(i, (c - r) * size + offset);
    out = out.with(side + i, offset * size + c + r);
    out = out.with(3 * side - 1 - i, (c + r) * size + offset);
    out = out.with(4 * side - 1 - i, offset * size + c - r);
  }
  return out;
}

// The modules of a symbol with no data: the finder, the orientation marks
// and the reference grid.
function pattern(compact: boolean, layers: i32): boolean[] {
  let size = size_of(compact, layers);
  let c = size / 2;
  let r = if (compact) { 5 } else { 7 };
  let out = __alloc_bool(size * size);
  for y in 1 - r..r {
    for x in 1 - r..r {
      if (x.abs().max(y.abs()) % 2 == 0) {
        out = out.with((c + y) * size + c + x, true);
      }
    }
  }
  for (x, y) in [(-r, -r), (1 - r, -r), (-r, 1 - r), (r, -r), (r, 1 - r), (r, r - 1)] {
    out = out.with((c + y) * size + c + x, true);
  }
  if (compact) {
    return out;
  }
  let j = 0;
  while (j <= c) {
    let k = c % 2;
    while (k < size) {
      out = out.with((c - j) * size + k, true).with((c + j) * size + k, true);
      out = out.with(k * size + c - j, true).with(k * size + c + j, true);
      k += 2;
    }
    j += 16;
  }
  return out;
}
```

### Bits

```fern
<<bits>>=
// `bits` with the `n` low bits of `value`, the most significant bit first.
function put(own bits: boolean[], value: i32, n: i32): boolean[] {
  for i in 0..n {
    bits = bits.append((value >> n - 1 - i & 1) == 1);
  }
  return bits;
}

// The number that the `n` bits of `bits` from `at` make.
function take(bits: [boolean], at: i32, n: i32): i32 {
  let v = 0;
  for i in 0..n {
    v = v << 1 | (if (bits[at + i]) { 1 } else { 0 });
  }
  return v;
}
```

### Codewords

A codeword does not have all its bits equal. When the first bits of a codeword are equal and only one bit stays, the encoder adds a bit that is different. The reader removes that bit. Bits of 1 fill the last codeword.

Each field has the polynomial that the standard gives for it.

```fern
<<codewords>>=
// The polynomial of the field of the codewords of `w` bits. The field of
// 4 bits is that of the mode message.
function polynomial(w: i32): i32 {
  return if (w == 4) { 19 } else if (w == 6) { 67 } else if (w == 8) { 301 } else if (w == 10) { 1033 } else { 4201 };
}

// The data codewords of `w` bits for the bits `bits`.
function words_of(bits: [boolean], w: i32): i32[] {
  let out: i32[] = [];
  let mask = (1 << w) - 2;
  let at = 0;
  while (at < bits.len() || out.len() == 0) {
    let word = 0;
    for j in 0..w {
      if (at + j >= bits.len() || bits[at + j]) {
        word |= 1 << w - 1 - j;
      }
    }
    if ((word & mask) == mask) {
      out = out.append(mask);
      at += w - 1;
    } else if ((word & mask) == 0) {
      out = out.append(1);
      at += w - 1;
    } else {
      out = out.append(word);
      at += w;
    }
  }
  return out;
}

// The bits of the first `count` codewords of `words`, or None when a
// codeword has all its bits equal.
function bits_of(words: [i32], count: i32, w: i32): Option[boolean[]] {
  let ones = (1 << w) - 1;
  let out: boolean[] = [];
  for i in 0..count {
    let word = words[i];
    if (word == 0 || word == ones) {
      return None;
    }
    if (word == 1 || word == ones - 1) {
      for j in 0..w - 1 {
        out = out.append(word > 1);
      }
    } else {
      out = put(out, word, w);
    }
  }
  return Some(out);
}
```

### Mode message

The mode message of a compact symbol has 2 bits for the number of layers and 6 bits for the number of data codewords. That of a full symbol has 5 bits and 11 bits. Each number is 1 less than the quantity. The message is 2 or 4 symbols of 4 bits, with 5 or 6 check symbols.

A compact symbol of 1 layer has 17 codewords at most, and a full symbol of 22 layers has 1020. Thus the most significant bit of the number of data codewords is 0 in each such symbol. A reader initialization symbol has a 1 there, and the other bits give the number.

```fern
<<mode message>>=
// The number of the check symbols of a mode message.
function mode_checks(compact: boolean): i32 {
  return if (compact) { 5 } else { 6 };
}

function mode_code(compact: boolean): reedsolomon.Code {
  return reedsolomon.code(reedsolomon.field(4, polynomial(4)), mode_checks(compact), 1);
}

// The most layers of a reader initialization symbol.
function init_layers(compact: boolean): i32 {
  return if (compact) { 1 } else { 22 };
}

// The bit of the number of data codewords that is 1 in the mode message of
// a reader initialization symbol.
function init_bit(compact: boolean): i32 {
  return if (compact) { 32 } else { 1024 };
}

// The bits of the mode message for a symbol with `data` data codewords.
// `init` makes the message of a reader initialization symbol.
function mode_bits(compact: boolean, layers: i32, data: i32, init: boolean): boolean[] {
  let bits: boolean[] = [];
  let count = data - 1 | (if (init) { init_bit(compact) } else { 0 });
  bits = if (compact) { put(put(bits, layers - 1, 2), count, 6) } else { put(put(bits, layers - 1, 5), count, 11) };
  let symbols: i32[] = [];
  for i in 0..bits.len() / 4 {
    symbols = symbols.append(take(bits, i * 4, 4));
  }
  for s in mode_code(compact).checks(symbols) {
    bits = put(bits, s, 4);
  }
  return bits;
}

// The number of layers and the number of data codewords that the mode
// message of a symbol gives, and true for a reader initialization symbol.
function mode_of(compact: boolean, size: i32, modules: [boolean]): Option[(i32, i32, boolean)] {
  let at = mode_places(compact, size);
  let symbols: i32[] = [];
  for i in 0..at.len() / 4 {
    let s = 0;
    for b in 0..4 {
      s = s << 1 | (if (modules[at[i * 4 + b]]) { 1 } else { 0 });
    }
    symbols = symbols.append(s);
  }
  let good = mode_code(compact).repair(symbols)?;
  let b = good.block;
  let (layers, count) = if (compact) { ((b[0] >> 2) + 1, (b[0] & 3) << 4 | b[1]) } else { ((b[0] << 1 | b[1] >> 3) + 1, (b[1] & 7) << 8 | b[2] << 4 | b[3]) };
  let init = layers <= init_layers(compact) && (count & init_bit(compact)) != 0;
  return Some((layers, (if (init) { count - init_bit(compact) } else { count }) + 1, init));
}

// The number of the layers that the mode message of a symbol gives. `core`
// holds the middle modules of the symbol row by row: 11 by 11 modules of a
// compact symbol, or 15 by 15 modules of a full symbol.
pub function layers(compact: boolean, core: [boolean]): Option[i32] {
  let side = if (compact) { 11 } else { 15 };
  if (core.len() != side * side) {
    return None;
  }
  let (count, _, _) = mode_of(compact, side, core)?;
  return Some(count);
}
```

### Character sets

The data bits are codes of 5 bits in one of four character sets, or codes of 4 bits in the digit set. A *latch* code changes the set. A *shift* code changes the set for one code only. The data starts in the upper set.

| Set | Characters |
|---|---|
| Upper | The space and the letters `A` to `Z` |
| Lower | The space and the letters `a` to `z` |
| Mixed | The space, the control characters 1 to 13 and 27 to 31, the characters ``@\^_`|~`` and the character 127 |
| Punctuation | The carriage return, the other punctuation characters, and four pairs of characters |
| Digit | The space, the digits, the comma and the full stop |

The punctuation set has four pairs, and one code holds a pair. One pair is the carriage return with the line feed. The others are the full stop, the comma and the colon, each with a space after it.

A *binary shift* holds bytes of 8 bits. It has a length of 5 bits for 1 to 31 bytes. A length of 0 has 11 more bits, which give the number of bytes minus 31.

```fern
<<character sets>>=
const UPPER: i32 = 0;

const LOWER: i32 = 1;

const MIXED: i32 = 2;

const PUNCT: i32 = 3;

const DIGIT: i32 = 4;

// Not a character set: the bytes of a binary shift.
const BINARY: i32 = 5;

// The number of the bits of a code of the set `m`.
function width(m: i32): i32 {
  return if (m == DIGIT) { 4 } else { 5 };
}

// The characters of the codes 20 to 27 of the mixed set.
const MIXED_LAST: u8[] = [64u8, 92u8, 94u8, 95u8, 96u8, 124u8, 126u8, 127u8];

function mixed_code(c: i32): i32 {
  if (c >= 1 && c <= 13) {
    return c + 1;
  }
  if (c >= 27 && c <= 31) {
    return c - 12;
  }
  for i in 0..MIXED_LAST.len() {
    if (MIXED_LAST[i] as i32 == c) {
      return 20 + i;
    }
  }
  return -1;
}

// The character of the code `code` of the mixed set, from 2 to 27.
function mixed_char(code: i32): i32 {
  return if (code <= 14) { code - 1 } else if (code <= 19) { code + 12 } else { MIXED_LAST[code - 20] as i32 };
}

// The characters of the codes 27 to 30 of the punctuation set.
const PUNCT_LAST: u8[] = [91u8, 93u8, 123u8, 125u8];

function punct_code(c: i32): i32 {
  if (c == 13) {
    return 1;
  }
  if (c >= 33 && c <= 47) {
    return c - 27;
  }
  if (c >= 58 && c <= 63) {
    return c - 37;
  }
  for i in 0..PUNCT_LAST.len() {
    if (PUNCT_LAST[i] as i32 == c) {
      return 27 + i;
    }
  }
  return -1;
}

function digit_code(c: i32): i32 {
  if (c >= 48 && c <= 57) {
    return c - 46;
  }
  return if (c == 44) { 12 } else if (c == 46) { 13 } else { -1 };
}

// The character of the code `code` of the digit set, from 2 to 13.
function digit_char(code: i32): i32 {
  return if (code <= 11) { code + 46 } else if (code == 12) { 44 } else { 46 };
}

// The code of the character `c` in the set `m`, or -1.
function code_of(m: i32, c: i32): i32 {
  if (m == PUNCT) {
    return punct_code(c);
  }
  if (c == 32) {
    return 1;
  }
  if (m == UPPER || m == LOWER) {
    let first = if (m == UPPER) { 65 } else { 97 };
    return if (c >= first && c < first + 26) { c - first + 2 } else { -1 };
  }
  return if (m == MIXED) { mixed_code(c) } else { digit_code(c) };
}

// The code of the two characters at `i` in the punctuation set, or -1.
function pair_code(data: [u8], i: i32): i32 {
  if (i + 1 >= data.len()) {
    return -1;
  }
  let a = data[i] as i32;
  let b = data[i + 1] as i32;
  if (a == 13 && b == 10) {
    return 2;
  }
  if (b != 32) {
    return -1;
  }
  return if (a == 46) { 3 } else if (a == 44) { 4 } else if (a == 58) { 5 } else { -1 };
}

// The sets that have a code for each byte: the bit `m` is for the set `m`.
const SETS: i32[] = [0, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4, 4, 4, 4, 4, 23, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 24, 8, 24, 8, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 8, 8, 8, 8, 8, 8, 4, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 8, 4, 8, 4, 4, 4, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 8, 4, 8, 4, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0];

// The code of the latch from the set `m` to the set `to` is the entry
// `m * 5 + to`. It is 0 when no code makes that change.
const LATCH_CODE: i32[] = [0, 28, 29, 0, 30, 0, 0, 29, 0, 30, 29, 28, 0, 30, 0, 31, 0, 0, 0, 0, 14, 0, 0, 0, 0];
```

### Plan

`plan` finds the codes with the fewest bits for the data. It goes from the end of the data to the start. For each position and each set, it keeps the fewest bits for the data from that position, and the selection that gives them. The selections for a character are these:

- The code of the character in the set.
- A shift to the punctuation set or to the upper set, and then the code.
- A binary shift for the character and for some of the characters after it.
- A latch to a different set. The bits are those of the latch plus those of the same position in that set.

A binary shift of `n` bytes from the position `i` has the bits of its code and of its length, and then the bytes. The bits after the position `i + n` follow. A length to 31 has 5 bits, and a longer length has 16 bits. Thus there are two *windows* of positions at which the binary shift can end: the next 31 positions, and the 2047 positions after them. The plan needs the best position of each window, and a loop for each length is too slow.

Each window has *parts* of as many positions as the window, and the last part ends at the end of the data. For each position, `suffix` holds the best position from it to the end of its part. `prefix` holds the best position from the start of its part to it. A window starts in one part and ends in the next part. Thus the best position of the window is one of two: the `suffix` of its first position, and the `prefix` of its last position.

A binary shift does not start at a character that the set has. The code of that character and a binary shift for the other bytes have fewer bits.

```fern
<<plan>>=
const NEVER: i32 = 1 << 28;

// The selections of the plan. A latch is LATCH plus the set, and a binary
// shift is BYTES plus the number of bytes.
const CHAR: i32 = 1;

const PAIR: i32 = 2;

const PUNCT_SHIFT: i32 = 3;

const PUNCT_SHIFT_PAIR: i32 = 4;

const UPPER_SHIFT: i32 = 5;

const LATCH: i32 = 10;

const BYTES: i32 = 100;

// The most bytes of a binary shift with a short length, and the number of
// the longer lengths.
const SHORT: i32 = 31;

const LONG: i32 = 2047;

// The fewest bits and the selection for one character in the set `m`, with
// no latch and no binary shift. `sets` are the sets of the character, and
// `after` is the number of the bits after it.
function one(sets: i32, m: i32, after: i32): (i32, i32) {
  let w = width(m);
  if ((sets >> m & 1) == 1) {
    return (w + after, CHAR);
  }
  if (m != PUNCT && (sets >> PUNCT & 1) == 1) {
    return (w + 5 + after, PUNCT_SHIFT);
  }
  if ((m == LOWER || m == DIGIT) && (sets >> UPPER & 1) == 1) {
    return (w + 5 + after, UPPER_SHIFT);
  }
  return (NEVER, 0);
}

// The plan `t` with the position `i` for each set, with no latch and no
// binary shift. The entry `i * 10 + m` of `t` is the fewest bits from the
// position `i` in the set `m`, and the entry `i * 10 + 5 + m` is the
// selection. `pair` is true when the punctuation set has a code for the
// character and the next one.
function characters(own t: i32[], i: i32, sets: i32, pair: boolean): i32[] {
  for m in 0..5 {
    let (cost, pick) = one(sets, m, t[i * 10 + 10 + m]);
    if (pair) {
      let two = (if (m == PUNCT) { 5 } else { width(m) + 5 }) + t[i * 10 + 20 + m];
      if (two < cost) {
        cost = two;
        pick = if (m == PUNCT) { PAIR } else { PUNCT_SHIFT_PAIR };
      }
    }
    t = t.with(i * 10 + m, cost).with(i * 10 + 5 + m, pick);
  }
  return t;
}

// The bits of the bytes before the position `k`, and the fewest bits from
// `k` in the set `m`. A binary shift that ends at the position with the
// smallest value has the fewest bits.
function reach(t: [i32], k: i32, m: i32): i32 {
  return 8 * k + t[k * 10 + m];
}

// The windows `w` with the position `k` for each set. `suffix` is the index
// of the suffix part of the window, and the prefix part is `3 * room`
// entries after it. The entry of the position `k` and the set `m` is
// `k * 3 + m`. `phase` is the number of the positions after `k` in its
// part. The window has `span` positions.
function slide(own w: i32[], t: [i32], suffix: i32, room: i32, k: i32, phase: i32, span: i32): i32[] {
  for m in 0..3 {
    let at = suffix + k * 3 + m;
    if (phase > 0) {
      let other = w[at + 3];
      w = w.with(at, if (reach(t, k, m) <= reach(t, other, m)) { k } else { other });
    } else {
      w = w.with(at, k);
    }
  }
  if (phase > 0 || k + span > room - 2) {
    return w;
  }
  // The part after `k` is complete.
  for m in 0..3 {
    let at = k + 1;
    for j in k + 1..k + span + 1 {
      if (reach(t, j, m) < reach(t, at, m)) {
        at = j;
      }
      w = w.with(suffix + (room + j) * 3 + m, at);
    }
  }
  return w;
}

// The best position of the window that starts at `lo`, for the set `m`.
function end_of(w: [i32], t: [i32], suffix: i32, room: i32, lo: i32, m: i32, phase: i32, span: i32): i32 {
  let a = w[suffix + lo * 3 + m];
  // The window ends at the end of the data, or it is one part.
  if (lo + span > room - 2 || phase == span - 1) {
    return a;
  }
  let b = w[suffix + (room + lo + span - 1) * 3 + m];
  return if (reach(t, a, m) <= reach(t, b, m)) { a } else { b };
}

// The plan `t` with the binary shifts at the position `i`, where they have
// fewer bits. `near` and `far` are the phases of the two windows.
function shifts(own t: i32[], w: [i32], i: i32, sets: i32, near: i32, far: i32): i32[] {
  let room = t.len() / 10 + 1;
  for m in 0..3 {
    if ((sets >> m & 1) == 0) {
      let k = end_of(w, t, 0, room, i + 1, m, near, SHORT);
      let cost = 10 + reach(t, k, m) - 8 * i;
      if (i + SHORT < room - 2) {
        let long = end_of(w, t, 6 * room, room, i + SHORT + 1, m, far, LONG);
        let more = 21 + reach(t, long, m) - 8 * i;
        if (more < cost) {
          k = long;
          cost = more;
        }
      }
      if (cost < t[i * 10 + m]) {
        t = t.with(i * 10 + m, cost).with(i * 10 + 5 + m, BYTES + k - i);
      }
    }
  }
  return t;
}

// The plan `t` with the latches from the mixed set and from the upper set
// at the position `i`, where they have fewer bits. The sequence of the
// latches lets one of them go before a different one.
function latches_from_upper(own t: i32[], i: i32): i32[] {
  let r = i * 10;
  let upper = t[r];
  let mixed = t[r + 2];
  let to_upper = -1;
  let to_mixed = -1;
  if (t[r + LOWER] + 5 < mixed) {
    mixed = t[r + LOWER] + 5;
    to_mixed = LOWER;
  }
  if (t[r + PUNCT] + 5 < mixed) {
    mixed = t[r + PUNCT] + 5;
    to_mixed = PUNCT;
  }
  if (t[r + LOWER] + 5 < upper) {
    upper = t[r + LOWER] + 5;
    to_upper = LOWER;
  }
  if (mixed + 5 < upper) {
    upper = mixed + 5;
    to_upper = MIXED;
  }
  if (t[r + DIGIT] + 5 < upper) {
    upper = t[r + DIGIT] + 5;
    to_upper = DIGIT;
  }
  if (upper + 5 < mixed) {
    mixed = upper + 5;
    to_mixed = UPPER;
  }
  if (to_upper >= 0) {
    t = t.with(r, upper).with(r + 5, LATCH + to_upper);
  }
  if (to_mixed >= 0) {
    t = t.with(r + MIXED, mixed).with(r + 5 + MIXED, LATCH + to_mixed);
  }
  return t;
}

// The plan `t` with the latches from the other three sets at the position
// `i`, where they have fewer bits.
function latches_to_upper(own t: i32[], i: i32): i32[] {
  let r = i * 10;
  let upper = t[r];
  if (upper + 5 < t[r + PUNCT]) {
    t = t.with(r + PUNCT, upper + 5).with(r + 5 + PUNCT, LATCH + UPPER);
  }
  if (upper + 4 < t[r + DIGIT]) {
    t = t.with(r + DIGIT, upper + 4).with(r + 5 + DIGIT, LATCH + UPPER);
  }
  if (t[r + MIXED] + 5 < t[r + LOWER]) {
    t = t.with(r + LOWER, t[r + MIXED] + 5).with(r + 5 + LOWER, LATCH + MIXED);
  }
  if (t[r + DIGIT] + 5 < t[r + LOWER]) {
    t = t.with(r + LOWER, t[r + DIGIT] + 5).with(r + 5 + LOWER, LATCH + DIGIT);
  }
  return t;
}

// The plan for the data: for each position and each set, the fewest bits
// and the selection.
function plan(data: [u8]): i32[] {
  let n = data.len();
  let t = __alloc_i32((n + 1) * 10);
  let room = n + 2;
  let w = __alloc_i32(room * 12);
  let near = 0;
  let far = 0;
  let i = n - 1;
  while (i >= 0) {
    w = slide(w, t, 0, room, i + 1, near, SHORT);
    if (i + SHORT < n) {
      w = slide(w, t, 6 * room, room, i + SHORT + 1, far, LONG);
    }
    let sets = SETS[data[i] as i32];
    t = shifts(characters(t, i, sets, pair_code(data, i) >= 0), w, i, sets, near, far);
    t = latches_to_upper(latches_from_upper(t, i), i);
    near = if (near + 1 == SHORT) { 0 } else { near + 1 };
    if (i + SHORT < n) {
      far = if (far + 1 == LONG) { 0 } else { far + 1 };
    }
    i -= 1;
  }
  return t;
}

// `bits` with a binary shift for the `len` bytes of `data` from `i`.
function put_bytes(own bits: boolean[], data: [u8], i: i32, len: i32): boolean[] {
  bits = put(bits, 31, 5);
  bits = if (len <= 31) { put(bits, len, 5) } else { put(put(bits, 0, 5), len - 31, 11) };
  for k in 0..len {
    bits = put(bits, data[i + k] as i32, 8);
  }
  return bits;
}

// `bits` with the codes of the selection `p` for the characters at `i` in
// the set `m`. The selection is not a latch and not a binary shift.
function put_codes(own bits: boolean[], data: [u8], i: i32, m: i32, p: i32): boolean[] {
  let w = width(m);
  let c = data[i] as i32;
  if (p == CHAR) {
    return put(bits, code_of(m, c), w);
  }
  if (p == PAIR) {
    return put(bits, pair_code(data, i), 5);
  }
  if (p == UPPER_SHIFT) {
    return put(put(bits, if (m == LOWER) { 28 } else { 15 }, w), code_of(UPPER, c), 5);
  }
  return put(put(bits, 0, w), if (p == PUNCT_SHIFT) { punct_code(c) } else { pair_code(data, i) }, 5);
}

// The data bits of `data`: the codes with the fewest bits, from the upper
// set.
pub function data_bits(data: [u8]): boolean[] {
  let t = plan(data);
  let bits: boolean[] = [];
  let m = UPPER;
  let i = 0;
  while (i < data.len()) {
    let p = t[i * 10 + 5 + m];
    if (p >= BYTES) {
      bits = put_bytes(bits, data, i, p - BYTES);
      i += p - BYTES;
    } else if (p >= LATCH) {
      bits = put(bits, LATCH_CODE[m * 5 + p - LATCH], width(m));
      m = p - LATCH;
    } else {
      bits = put_codes(bits, data, i, m, p);
      i += if (p == PAIR || p == PUNCT_SHIFT_PAIR) { 2 } else { 1 };
    }
  }
  return bits;
}
```

### Encode

The first bits of the layers are 0 when the number of the modules is not a multiple of the size of a codeword. The codewords follow, each with its most significant bit first.

A compact symbol is smaller than the full symbol with the same number of layers. It also holds more data than the full symbol of its size. Thus `Any` selects from the 4 compact symbols and then from the full symbols of 4 or more layers.

```fern
<<encode>>=
// `modules` with the bits of the codewords `words` at the places of `at`
// from `from`.
function lay(own modules: boolean[], at: [i32], from: i32, words: [i32], w: i32): boolean[] {
  for i in 0..words.len() {
    for b in 0..w {
      if ((words[i] >> w - 1 - b & 1) == 1) {
        modules = modules.with(at[from + i * w + b], true);
      }
    }
  }
  return modules;
}

// The symbol with the data codewords `words` of `w` bits.
function symbol(compact: boolean, layers: i32, words: i32[], w: i32, init: boolean): Code {
  let size = size_of(compact, layers);
  let space = capacity(compact, layers);
  let code = reedsolomon.code(reedsolomon.field(w, polynomial(w)), space / w - words.len(), 1);
  let at = places(compact, layers);
  let modules = lay(pattern(compact, layers), at, space % w, words, w);
  modules = lay(modules, at, space % w + words.len() * w, code.checks(words), w);
  let mode = mode_bits(compact, layers, words.len(), init);
  let mode_at = mode_places(compact, size);
  for i in 0..mode.len() {
    if (mode[i]) {
      modules = modules.with(mode_at[i], true);
    }
  }
  return Code { size: size, compact: compact, layers: layers, modules: modules };
}

// True when the symbol holds `data` data codewords of `w` bits with the
// check symbols of the options.
function holds(compact: boolean, layers: i32, data: i32, w: i32, o: Options): boolean {
  if (o.reader_init && layers > init_layers(compact)) {
    return false;
  }
  let total = capacity(compact, layers) / w;
  let checks = (total * o.checks.max(0) + 99) / 100 + 3;
  // The mode message of a compact symbol has 6 bits for this number.
  return data + checks <= total && (!compact || data <= 64);
}

// The smallest symbol with the data `data`.
pub function encode(data: [u8]): Result[Code, AztecError] {
  return encode_with(data, options());
}

// The smallest symbol of the options `o` with the data `data`.
pub function encode_with(data: [u8], o: Options): Result[Code, AztecError] {
  let made = encode_bits(data_bits(data), o);
  return if (made.is_err()) { Err(TooLong(data.len())) } else { made };
}

// The smallest symbol of the options `o` with the data bits `bits`, for a
// caller that makes the codes of the character sets. The length in
// `TooLong` is the number of bits.
pub function encode_bits(bits: [boolean], o: Options): Result[Code, AztecError] {
  let (compact_to, full_from) = match (o.shape) {
    Any => (4, 4),
    Compact => (4, 33),
    Full => (0, 1),
  };
  let w = 0;
  let words: i32[] = [];
  for k in 1..compact_to + 33 - full_from + 1 {
    let compact = k <= compact_to;
    let layers = if (compact) { k } else { k - compact_to - 1 + full_from };
    let size = word_bits(layers);
    // Bit stuffing does not make the codewords fewer. Thus a symbol that
    // does not hold the bits does not hold the codewords.
    if (holds(compact, layers, (bits.len() + size - 1) / size, size, o)) {
      if (size != w) {
        w = size;
        words = words_of(bits, w);
      }
      if (holds(compact, layers, words.len(), w, o)) {
        return Ok(symbol(compact, layers, words, w, o.reader_init));
      }
    }
  }
  return Err(TooLong(bits.len()));
}
```

### Data stream

After a shift code and its character, the data continues in the set of the last latch. A latch code or a shift code that comes after a shift code makes the set of that shift the set of the last latch.

The code 0 of the punctuation set is a flag with 3 more bits. The value 0 is an FNC1 character. The values 1 to 6 give the number of the digits of an ECI assignment, which follow in codes of the digit set.

The reader ignores bits at the end that are not a full code.

A symbol of a structured append sequence starts with a latch to the mixed set and a latch back to the upper set. Its data starts with an optional identification between two spaces, and then two letters. The first letter is the position of the symbol, and the second is the number of symbols.

```fern
<<data stream>>=
// The state of the reader of the data bits. `latch` is the set of the last
// latch, and `set` is the set of the next code.
struct Stream {
  bits: boolean[],
  at: i32,
  latch: i32,
  set: i32,
  parts: Part[],
  eci: i32,
  bytes: u8[],
  fnc1: Fnc1,
  bad: boolean,
}

// The number of bits that stay.
function (s: Stream) left(): i32 {
  return s.bits.len() - s.at;
}

function (own s: Stream) put(c: i32): Stream {
  return Stream { ...s, bytes: s.bytes.append(c as u8) };
}

// The parts with the bytes that the stream has now.
function (s: Stream) flushed(): Part[] {
  return if (s.bytes.len() > 0) { s.parts.append(Part { eci: s.eci, bytes: s.bytes }) } else { s.parts };
}

// The stream at its end.
function (own s: Stream) ended(): Stream {
  return Stream { ...s, at: s.bits.len() };
}

// The next `n` bits as a number. The caller makes sure that they stay.
function (s: Stream) peek(n: i32): i32 {
  return take(s.bits, s.at, n);
}

// The stream after the bytes of a binary shift.
function binary(own s: Stream): Stream {
  if (s.left() < 5) {
    return s.ended();
  }
  let len = s.peek(5);
  s = Stream { ...s, at: s.at + 5 };
  if (len == 0) {
    if (s.left() < 11) {
      return s.ended();
    }
    len = s.peek(11) + 31;
    s = Stream { ...s, at: s.at + 11 };
  }
  for i in 0..len {
    if (s.left() < 8) {
      return s.ended();
    }
    let b = s.peek(8);
    s = Stream { ...s, at: s.at + 8 }.put(b);
  }
  return Stream { ...s, set: s.latch };
}

// True when the bytes are an application indicator: one letter or two
// digits.
function indicator(b: [u8]): boolean {
  if (b.len() == 1) {
    let c = b[0] as i32 | 32;
    return c >= 97 && c <= 122;
  }
  return b.len() == 2 && b[0] >= 48u8 && b[0] <= 57u8 && b[1] >= 48u8 && b[1] <= 57u8;
}

// The stream after an FNC1 character.
function fnc1(own s: Stream): Stream {
  let first = s.parts.len() == 0 && s.fnc1 == Off;
  if (first && s.bytes.len() == 0) {
    return Stream { ...s, fnc1: Gs1 };
  }
  if (first && indicator(s.bytes)) {
    return Stream { ...s, fnc1: Application };
  }
  return s.put(29);
}

// The stream after the `n` digits of an ECI assignment.
function eci(own s: Stream, n: i32): Stream {
  if (s.left() < 4 * n) {
    return s.ended();
  }
  let value = 0;
  for i in 0..n {
    let d = s.peek(4);
    s = Stream { ...s, at: s.at + 4 };
    if (d < 2 || d > 11) {
      return Stream { ...s, bad: true };
    }
    value = value * 10 + d - 2;
  }
  return Stream { ...s, parts: s.flushed(), bytes: [], eci: value };
}

// The stream after the 3 bits of a flag and what follows them.
function flag(own s: Stream): Stream {
  if (s.left() < 3) {
    return s.ended();
  }
  let n = s.peek(3);
  s = Stream { ...s, at: s.at + 3, set: s.latch };
  if (n == 7) {
    return Stream { ...s, bad: true };
  }
  return if (n == 0) { fnc1(s) } else { eci(s, n) };
}

// The sets that the codes 28 to 31 of the upper, the lower and the mixed
// sets start. A latch has 8 added.
const UPPER_CONTROL: i32[] = [8 + LOWER, 8 + MIXED, 8 + DIGIT, BINARY];

const LOWER_CONTROL: i32[] = [UPPER, 8 + MIXED, 8 + DIGIT, BINARY];

const MIXED_CONTROL: i32[] = [8 + LOWER, 8 + UPPER, 8 + PUNCT, BINARY];

// The set that the control code `code` of the set `m` starts, or -1 when
// the code is a character. A latch has 8 added.
function control(m: i32, code: i32): i32 {
  if (m == PUNCT) {
    return if (code == 31) { 8 + UPPER } else { -1 };
  }
  if (code == 0) {
    return PUNCT;
  }
  if (m == DIGIT) {
    return if (code == 14) { 8 + UPPER } else if (code == 15) { UPPER } else { -1 };
  }
  if (code < 28) {
    return -1;
  }
  return (if (m == UPPER) { UPPER_CONTROL } else if (m == LOWER) { LOWER_CONTROL } else { MIXED_CONTROL })[code - 28];
}

// The stream with the characters of the code `code` of the punctuation
// set.
function punct(own s: Stream, code: i32): Stream {
  if (code == 1) {
    return s.put(13);
  }
  if (code <= 5) {
    return s.put([13, 46, 44, 58][code - 2]).put(if (code == 2) { 10 } else { 32 });
  }
  if (code <= 20) {
    return s.put(code + 27);
  }
  return s.put(if (code <= 26) { code + 37 } else { PUNCT_LAST[code - 27] as i32 });
}

// The stream with the character of the code `code` of the set `m`. The
// code is not a control code.
function character(own s: Stream, m: i32, code: i32): Stream {
  if (m == PUNCT) {
    return punct(s, code);
  }
  if (code == 1) {
    return s.put(32);
  }
  if (m == UPPER || m == LOWER) {
    return s.put(code + (if (m == UPPER) { 63 } else { 95 }));
  }
  return s.put(if (m == DIGIT) { digit_char(code) } else { mixed_char(code) });
}

// The stream after one code of a character set.
function code(own s: Stream): Stream {
  let m = s.set;
  let w = width(m);
  if (s.left() < w) {
    return s.ended();
  }
  let value = s.peek(w);
  s = Stream { ...s, at: s.at + w };
  if (m == PUNCT && value == 0) {
    return flag(s);
  }
  let to = control(m, value);
  if (to < 0) {
    let latch = s.latch;
    return Stream { ...character(s, m, value), set: latch };
  }
  return Stream { ...s, latch: if (to >= 8) { to - 8 } else { m }, set: to & 7 };
}

// What the data bits `bits` hold.
function parse(bits: boolean[]): Result[Stream, AztecError] {
  let s = Stream { bits: bits, at: 0, latch: UPPER, set: UPPER, parts: [], eci: -1, bytes: [], fnc1: Off, bad: false };
  while (s.left() > 0 && !s.bad) {
    s = if (s.set == BINARY) { binary(s) } else { code(s) };
  }
  return if (s.bad) { Err(BadData) } else { Ok(s) };
}

// The number of the bytes of the identification at the start of `b`, with
// its two spaces. It is 0 when `b` does not start with a space.
function id_len(b: [u8]): i32 {
  if (b.len() == 0 || b[0] != 32u8) {
    return 0;
  }
  let at = 1;
  while (at < b.len() && b[at] != 32u8) {
    at += 1;
  }
  return at + 1;
}

// The position in the alphabet of the upper letter at `at`, from 0, or -1.
function letter(b: [u8], at: i32): i32 {
  return if (at < b.len() && b[at] >= 65u8 && b[at] <= 90u8) { b[at] as i32 - 65 } else { -1 };
}

// The header of a structured append sequence at the start of `b`, and the
// number of the bytes of the header.
function header(b: [u8]): Option[(Append, i32)] {
  let at = id_len(b);
  let index = letter(b, at);
  let total = letter(b, at + 1) + 1;
  if (index < 0 || total < 2 || index >= total) {
    return None;
  }
  let id: u8[] = [];
  for i in 1..at - 1 {
    id = id.append(b[i]);
  }
  return Some((Append { index: index, total: total, id: id }, at + 2));
}

// The parts `parts` with no structured append header, and the header.
function split(parts: Part[]): (Part[], Option[Append]) {
  if (parts.len() == 0) {
    return (parts, None);
  }
  let Some((a, n)) = header(parts[0].bytes) else {
    return (parts, None);
  };
  let rest: u8[] = [];
  for i in n..parts[0].bytes.len() {
    rest = rest.append(parts[0].bytes[i]);
  }
  let out: Part[] = [];
  if (rest.len() > 0) {
    out = out.append(Part { eci: parts[0].eci, bytes: rest });
  }
  for i in 1..parts.len() {
    out = out.append(parts[i]);
  }
  return (out, Some(a));
}
```

### Decode

Some sizes of symbol are the size of a compact symbol and of a full symbol. The reader tries the mode message of the compact symbol first. The ring of that message is light in a full symbol, which gives a mode message for a symbol of a different size.

```fern
<<decode>>=
// The codewords of `w` bits that the layers of a symbol hold.
function codewords(compact: boolean, layers: i32, w: i32, modules: [boolean]): i32[] {
  let space = capacity(compact, layers);
  let at = places(compact, layers);
  let words = __alloc_i32(space / w);
  for i in 0..space / w {
    let word = 0;
    for b in 0..w {
      word = word << 1 | (if (modules[at[space % w + i * w + b]]) { 1 } else { 0 });
    }
    words = words.with(i, word);
  }
  return words;
}

// The reading of the symbol whose mode message gives `data` data codewords.
// `init` is true for a reader initialization symbol.
function read(compact: boolean, layers: i32, data: i32, init: boolean, modules: [boolean]): Result[Reading, AztecError] {
  let w = word_bits(layers);
  let words = codewords(compact, layers, w, modules);
  if (data >= words.len()) {
    return Err(Damaged);
  }
  let code = reedsolomon.code(reedsolomon.field(w, polynomial(w)), words.len() - data, 1);
  let Some(good) = code.repair(words) else {
    return Err(Damaged);
  };
  let Some(bits) = bits_of(good.block, data, w) else {
    return Err(BadData);
  };
  let s = parse(bits)?;
  let marked = bits.len() >= 10 && take(bits, 0, 5) == 29 && take(bits, 5, 5) == 29;
  let (parts, append) = if (marked) { split(s.flushed()) } else { (s.flushed(), None) };
  return Ok(Reading { compact: compact, layers: layers, parts: parts, fnc1: s.fnc1, append: append, corrected: good.errors, reader_init: init });
}

// The data of the symbol of `size` by `size` modules. `modules` holds the
// modules row by row, and true is a dark module.
pub function decode(size: i32, modules: [boolean]): Result[Reading, AztecError] {
  if (modules.len() != size * size) {
    return Err(BadSize);
  }
  let known = false;
  for compact in [true, false] {
    let layers = layers_of(compact, size);
    if (layers > 0) {
      known = true;
      if let Some((l, data, init)) = mode_of(compact, size, modules) {
        if (l == layers) {
          return read(compact, layers, data, init, modules);
        }
      }
    }
  }
  return Err(if (known) { Damaged } else { BadSize });
}

// The data of the symbol.
pub function (c: Code) read(): Result[Reading, AztecError] {
  return decode(c.size, c.modules);
}
```

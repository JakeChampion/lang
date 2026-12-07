# QR code encoder

This module encodes bytes as a QR code symbol, as ISO/IEC 18004 specifies. It writes the data in byte mode, in versions 1 to 40, at the four error correction levels. It does not decode a symbol.

## Model

`encode(data, ecc)` gives the smallest symbol that holds `data` at the level `ecc`, with the mask that has the lowest penalty. `encode_with` sets the range of versions and can set the mask.

A `Code` holds the version, the level, the mask and the size of the symbol in modules. `modules` holds the modules row by row, and true is a dark module. `dark(x, y)` reads one module. A module outside the symbol is light, so a caller can read the quiet zone with the same function.

`text(border, invert)` draws the symbol with Unicode half blocks. Each character shows two rows of modules.

`capacity(version, ecc)` gives the greatest number of bytes that a version holds at a level.

## Contracts

- A version is in 1 to 40. A mask is in 0 to 7, or -1, which selects the mask with the lowest penalty.
- When no permitted version holds the data, `encode` gives `TooLong` with the length of the data.
- The penalty rules are the four rules of ISO/IEC 18004, section 7.8.3. For the finder-like pattern, a module outside the symbol is light. When two masks have the same penalty, the lower mask wins.
- The level is the level that the caller gives. The encoder does not raise the level when the symbol has space for a higher level.
- `text` does not draw the quiet zone unless `border` is more than 0. A scanner needs a quiet zone of four modules.

## Executable example

```fern test name=std-qr-example
import "std/qr";

function main(): i32 {
  let Ok(code) = qr.encode("hello".as_bytes(), qr.Ecc.Medium) else { return 1; };
  if (code.version != 1 || code.size != 21) { return 2; }
  // The top left corner of a finder pattern is dark, and the separator next to it is light.
  if (!code.dark(0, 0) || code.dark(7, 0)) { return 3; }
  if (qr.capacity(40, qr.Ecc.Low) != 2953) { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<dependencies>>

<<types>>

<<tables>>

<<capacity>>

<<encode>>

<<data codewords>>

<<error correction>>

<<function patterns>>

<<placement>>

<<masks>>

<<penalty>>

<<rendering>>
```

### Introduction

```fern
<<introduction>>=
// Encode bytes as a QR code symbol (ISO/IEC 18004), in byte mode.
```

### Dependencies

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/i32";
```

### Types

```fern
<<types>>=
// The four error correction levels. A symbol at each level can restore
// about 7, 15, 25 and 30 percent of its codewords.
pub enum Ecc { Low, Medium, Quartile, High }

// A QR code symbol of `size` by `size` modules. `modules` holds the modules
// row by row, and true is a dark module.
pub struct Code { version: i32, ecc: Ecc, mask: i32, size: i32, modules: boolean[] }

pub enum QrError {
  // No permitted version holds the data. The payload is the length of the data.
  TooLong(i32),
  // A version is not in 1 to 40, or the smallest version is more than the largest.
  BadVersion(i32),
  // The mask is not in -1 to 7.
  BadMask(i32),
}

pub function (e: QrError) to_string(): string {
  return e.message();
}

pub function (e: QrError) message(): string {
  match (e) {
    TooLong(len) => {
      return "qr: no permitted version holds " + len.to_string() + " bytes";
    },
    BadVersion(version) => {
      return "qr: the version " + version.to_string() + " is not in 1 to 40, or the smallest version is more than the largest";
    },
    BadMask(mask) => {
      return "qr: the mask " + mask.to_string() + " is not in -1 to 7";
    }
  }
}

impl error.Error for QrError {}

impl cmp.Display for QrError {}
```

### Tables

Table 9 of ISO/IEC 18004 gives the error correction codewords of each block and the number of blocks, for each version and level. Each table holds the 40 versions of level L, then of M, Q and H.

```fern
<<tables>>=
const ECC_PER_BLOCK: i32[] = [
  7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28,
  28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30,
  10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26,
  26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28,
  13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30,
  28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30,
  17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28,
  30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30,
];

const BLOCKS: i32[] = [
  1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8,
  8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25,
  1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16,
  17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49,
  1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20,
  23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68,
  1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25,
  25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81,
];

// The row of a level in the tables.
function level_row(ecc: Ecc): i32 {
  return match (ecc) { Low => 0, Medium => 1, Quartile => 2, High => 3 };
}

// The two bits of a level in the format information, by its row.
const FORMAT_LEVEL: i32[] = [1, 0, 3, 2];
```

### Capacity

A symbol of version `v` has `4v + 17` modules on each side. The function patterns, the format information and the version information take some of them. The other modules hold codewords and up to seven remainder bits.

```fern
<<capacity>>=
// The modules that hold codewords and remainder bits.
function raw_modules(v: i32): i32 {
  let n = (16 * v + 128) * v + 64;
  if (v >= 2) {
    let a = v / 7 + 2;
    n -= (25 * a - 10) * a - 55;
    if (v >= 7) {
      n -= 36;
    }
  }
  return n;
}

// The data codewords of version `v` at the level in row `e`.
function data_codewords(v: i32, e: i32): i32 {
  let k = e * 40 + v - 1;
  return raw_modules(v) / 8 - ECC_PER_BLOCK[k] * BLOCKS[k];
}

// The bits of the character count in byte mode.
function count_bits(v: i32): i32 {
  return if (v < 10) { 8 } else { 16 };
}

// The greatest number of bytes that `version` holds at the level `ecc`.
pub function capacity(version: i32, ecc: Ecc): i32 {
  return (data_codewords(version, level_row(ecc)) * 8 - 4 - count_bits(version)) / 8;
}
```

### Encode

```fern
<<encode>>=
// The smallest symbol that holds `data` at the level `ecc`, with the mask
// that has the lowest penalty.
pub function encode(data: [u8], ecc: Ecc): Result[Code, QrError] {
  return encode_with(data, ecc, 1, 40, -1);
}

// The smallest symbol from `min_version` to `max_version` that holds `data`
// at the level `ecc`. A `mask` of -1 selects the mask with the lowest penalty.
pub function encode_with(data: [u8], ecc: Ecc, min_version: i32, max_version: i32, mask: i32): Result[Code, QrError] {
  if (min_version < 1 || min_version > 40) {
    return Err(BadVersion(min_version));
  }
  if (max_version < min_version || max_version > 40) {
    return Err(BadVersion(max_version));
  }
  if (mask < -1 || mask > 7) {
    return Err(BadMask(mask));
  }
  let v = min_version;
  while (capacity(v, ecc) < data.len()) {
    if (v == max_version) {
      return Err(TooLong(data.len()));
    }
    v += 1;
  }
  let e = level_row(ecc);
  let size = v * 4 + 17;
  let grid = place(function_patterns(v, size), size, interleave(data_codewords_of(data, v, e), v, e));
  let m = mask;
  if (m < 0) {
    m = best_mask(grid, size, e);
  }
  grid = draw_format(apply_mask(grid, size, m), size, format_bits(e, m));
  let modules = __alloc_bool(size * size);
  for i in 0..size * size {
    if ((grid[i] & 1) != 0) {
      modules = modules.with(i, true);
    }
  }
  return Ok(Code { version: v, ecc: ecc, mask: m, size: size, modules: modules });
}
```

### Data codewords

The data bit stream is the mode indicator `0100`, the character count, and the bytes. A terminator of up to four zero bits and zero bits to the next byte boundary come after it. The pad codewords `0xEC` and `0x11` fill the rest, in turn.

```fern
<<data codewords>>=
// Writes the low `len` bits of `value` at bit `at` of `out`, most significant bit first.
function put_bits(own out: u8[], at: i32, value: i32, len: i32): u8[] {
  for i in 0..len {
    if ((value >> len - 1 - i & 1) != 0) {
      let p = at + i;
      out = out.with(p >> 3, out[p >> 3] | (128 >> (p & 7)) as u8);
    }
  }
  return out;
}

// The data codewords of `data` in version `v` at the level in row `e`.
function data_codewords_of(data: [u8], v: i32, e: i32): u8[] {
  let total = data_codewords(v, e);
  let out = __alloc_u8(total);
  out = put_bits(out, 0, 4, 4);
  out = put_bits(out, 4, data.len(), count_bits(v));
  let p = 4 + count_bits(v);
  for i in 0..data.len() {
    out = put_bits(out, p, data[i] as i32, 8);
    p += 8;
  }
  let k = ((p + 4 + 7) / 8).min(total);
  let pad = 236 as u8;
  while (k < total) {
    out = out.with(k, pad);
    pad = if (pad == 236 as u8) { 17 as u8 } else { 236 as u8 };
    k += 1;
  }
  return out;
}
```

### Error correction

The data codewords go in blocks, as table 9 gives. The short blocks come first, and a long block has one more data codeword. Each block gets Reed-Solomon codewords over GF(256), with the field polynomial `x^8 + x^4 + x^3 + x^2 + 1`. The generator polynomial of `n` codewords has the roots `a^0` to `a^(n-1)`.

The symbol holds the first data codeword of each block, then the second of each block, and so on. The error correction codewords follow in the same order.

```fern
<<error correction>>=
// The powers of the generator `a = 2` (twice, so that a sum of two logarithms
// needs no reduction) and the logarithms.
struct Field { exp: i32[], log: i32[] }

function field(): Field {
  let exp = __alloc_i32(512);
  let log = __alloc_i32(256);
  let x = 1;
  for i in 0..255 {
    exp = exp.with(i, x);
    exp = exp.with(i + 255, x);
    log = log.with(x, i);
    x <<= 1;
    if (x >= 256) {
      x ^= 285;
    }
  }
  return Field { exp: exp, log: log };
}

function (f: Field) mul(x: i32, y: i32): i32 {
  if (x == 0 || y == 0) {
    return 0;
  }
  return f.exp[f.log[x] + f.log[y]];
}

// The coefficients of the generator polynomial of degree `n`, from the
// highest power down. The leading coefficient, 1, is left out.
function generator(f: Field, n: i32): i32[] {
  let g = __alloc_i32(n);
  g = g.with(n - 1, 1);
  let root = 1;
  for i in 0..n {
    for j in 0..n {
      let c = f.mul(g[j], root);
      if (j + 1 < n) {
        c ^= g[j + 1];
      }
      g = g.with(j, c);
    }
    root = f.mul(root, 2);
  }
  return g;
}

// The remainder of the block `data[start..start + len]` times `x^n`, divided
// by the generator `g` of degree `n`.
function remainder(f: Field, data: u8[], start: i32, len: i32, g: i32[]): i32[] {
  let n = g.len();
  let r = __alloc_i32(n);
  for i in 0..len {
    let factor = data[start + i] as i32 ^ r[0];
    for j in 0..n - 1 {
      r = r.with(j, r[j + 1] ^ f.mul(g[j], factor));
    }
    r = r.with(n - 1, f.mul(g[n - 1], factor));
  }
  return r;
}

// All the codewords of version `v` at the level in row `e`, in the order of the symbol.
function interleave(data: u8[], v: i32, e: i32): u8[] {
  let k = e * 40 + v - 1;
  let blocks = BLOCKS[k];
  let ecc_len = ECC_PER_BLOCK[k];
  let raw = raw_modules(v) / 8;
  let short = blocks - raw % blocks;
  let short_len = raw / blocks - ecc_len;
  let f = field();
  let g = generator(f, ecc_len);
  let out = __alloc_u8(raw);
  let start = 0;
  for b in 0..blocks {
    let len = if (b < short) { short_len } else { short_len + 1 };
    for i in 0..len {
      let at = if (i < short_len) { i * blocks + b } else { short_len * blocks + b - short };
      out = out.with(at, data[start + i]);
    }
    let r = remainder(f, data, start, len, g);
    for j in 0..ecc_len {
      out = out.with(data.len() + j * blocks + b, r[j] as u8);
    }
    start += len;
  }
  return out;
}
```

### Function patterns

A grid holds one byte for each module, row by row. Bit 0 is the color, and bit 1 is set on a module of a function pattern. The data does not go on such a module, and the mask does not change it.

The function patterns are the three finder patterns with their separators, the two timing patterns and the alignment patterns. The format information, the dark module and, from version 7, the version information are also function patterns. The format information is reserved here and written after the mask is known.

```fern
<<function patterns>>=
// Sets the module at column `x` and row `y` as part of a function pattern.
function fix(own g: u8[], size: i32, x: i32, y: i32, dark: boolean): u8[] {
  return g.with(y * size + x, if (dark) { 3 as u8 } else { 2 as u8 });
}

function function_patterns(v: i32, size: i32): u8[] {
  let g = __alloc_u8(size * size);
  for i in 0..size {
    g = fix(g, size, 6, i, i % 2 == 0);
    g = fix(g, size, i, 6, i % 2 == 0);
  }
  g = finder(g, size, 3, 3);
  g = finder(g, size, size - 4, 3);
  g = finder(g, size, 3, size - 4);
  let pos = alignment_positions(v, size);
  let n = pos.len();
  for i in 0..n {
    for j in 0..n {
      let corner = i == 0 && j == 0 || i == 0 && j == n - 1 || i == n - 1 && j == 0;
      if (!corner) {
        g = alignment(g, size, pos[i], pos[j]);
      }
    }
  }
  g = draw_format(g, size, 0);
  if (v >= 7) {
    g = draw_version(g, size, v);
  }
  return g;
}

// The distance from (0, 0) in the maximum norm.
function ring(dx: i32, dy: i32): i32 {
  return dx.abs().max(dy.abs());
}

// A finder pattern centered at (`cx`, `cy`), with its separator.
function finder(own g: u8[], size: i32, cx: i32, cy: i32): u8[] {
  for dy in -4..5 {
    for dx in -4..5 {
      let x = cx + dx;
      let y = cy + dy;
      if (x >= 0 && x < size && y >= 0 && y < size) {
        let d = ring(dx, dy);
        g = fix(g, size, x, y, d != 2 && d != 4);
      }
    }
  }
  return g;
}

// An alignment pattern centered at (`cx`, `cy`).
function alignment(own g: u8[], size: i32, cx: i32, cy: i32): u8[] {
  for dy in -2..3 {
    for dx in -2..3 {
      g = fix(g, size, cx + dx, cy + dy, ring(dx, dy) != 1);
    }
  }
  return g;
}

// The centers of the alignment patterns on each axis (annex E). The spaces
// between centers are equal and even, and a larger space can come only first.
function alignment_positions(v: i32, size: i32): i32[] {
  if (v == 1) {
    return [];
  }
  let n = v / 7 + 2;
  let step = (v * 8 + n * 3 + 5) / (n * 4 - 4) * 2;
  let out = __alloc_i32(n);
  out = out.with(0, 6);
  let pos = size - 7;
  let i = n - 1;
  while (i >= 1) {
    out = out.with(i, pos);
    pos -= step;
    i -= 1;
  }
  return out;
}

// The 15 bits of the format information: the level and the mask, with a
// BCH (15, 5) code, and the mask pattern `101010000010010` on top.
function format_bits(e: i32, mask: i32): i32 {
  let data = FORMAT_LEVEL[e] << 3 | mask;
  let rem = data;
  for i in 0..10 {
    rem = rem << 1 ^ (rem >> 9) * 1335;
  }
  return (data << 10 | rem & 1023) ^ 21522;
}

function bit(x: i32, i: i32): boolean {
  return (x >> i & 1) != 0;
}

// The two copies of the format information, and the dark module.
function draw_format(own g: u8[], size: i32, bits: i32): u8[] {
  for i in 0..6 {
    g = fix(g, size, 8, i, bit(bits, i));
  }
  g = fix(g, size, 8, 7, bit(bits, 6));
  g = fix(g, size, 8, 8, bit(bits, 7));
  g = fix(g, size, 7, 8, bit(bits, 8));
  for i in 9..15 {
    g = fix(g, size, 14 - i, 8, bit(bits, i));
  }
  for i in 0..8 {
    g = fix(g, size, size - 1 - i, 8, bit(bits, i));
  }
  for i in 8..15 {
    g = fix(g, size, 8, size - 15 + i, bit(bits, i));
  }
  return fix(g, size, 8, size - 8, true);
}

// The two copies of the version information: the version with a BCH (18, 6) code.
function draw_version(own g: u8[], size: i32, v: i32): u8[] {
  let rem = v;
  for i in 0..12 {
    rem = rem << 1 ^ (rem >> 11) * 7973;
  }
  let bits = v << 12 | rem & 4095;
  for i in 0..18 {
    let a = size - 11 + i % 3;
    let b = i / 3;
    g = fix(g, size, a, b, bit(bits, i));
    g = fix(g, size, b, a, bit(bits, i));
  }
  return g;
}
```

### Placement

The codewords go in columns of two modules, from the right edge of the symbol to the left. The first column pair goes up, the next goes down, and so on. In each row of a pair, the right module comes first. The vertical timing pattern in column 6 is not part of a pair. The modules that are left after the last codeword are the remainder bits, and they are light.

```fern
<<placement>>=
function place(own g: u8[], size: i32, words: u8[]): u8[] {
  let total = words.len() * 8;
  let i = 0;
  let right = size - 1;
  while (right >= 1) {
    if (right == 6) {
      right = 5;
    }
    let upward = (right + 1 & 2) == 0;
    for step in 0..size {
      let y = if (upward) { size - 1 - step } else { step };
      for j in 0..2 {
        let at = y * size + right - j;
        if ((g[at] & 2) == 0 && i < total) {
          if ((words[i >> 3] >> 7 - (i & 7) & 1) != 0) {
            g = g.with(at, 1 as u8);
          }
          i += 1;
        }
      }
    }
    right -= 2;
  }
  return g;
}
```

### Masks

A mask changes the color of each module that is not part of a function pattern, where its condition is true. Table 10 of ISO/IEC 18004 gives the eight conditions, for row `y` and column `x`.

```fern
<<masks>>=
function mask_hit(mask: i32, x: i32, y: i32): boolean {
  return match (mask) {
    0 => (x + y) % 2 == 0,
    1 => y % 2 == 0,
    2 => x % 3 == 0,
    3 => (x + y) % 3 == 0,
    4 => (x / 3 + y / 2) % 2 == 0,
    5 => x * y % 2 + x * y % 3 == 0,
    6 => (x * y % 2 + x * y % 3) % 2 == 0,
    _ => ((x + y) % 2 + x * y % 3) % 2 == 0,
  };
}

function apply_mask(own g: u8[], size: i32, mask: i32): u8[] {
  for y in 0..size {
    for x in 0..size {
      let at = y * size + x;
      if ((g[at] & 2) == 0 && mask_hit(mask, x, y)) {
        g = g.with(at, g[at] ^ 1 as u8);
      }
    }
  }
  return g;
}

// The mask with the lowest penalty. The penalty counts the format
// information that goes with each mask.
function best_mask(g: u8[], size: i32, e: i32): i32 {
  let best = 0;
  let lowest = -1;
  for m in 0..8 {
    let p = penalty(draw_format(apply_mask(g.clone(), size, m), size, format_bits(e, m)), size);
    if (lowest < 0 || p < lowest) {
      best = m;
      lowest = p;
    }
  }
  return best;
}
```

### Penalty

The four rules of section 7.8.3 of ISO/IEC 18004:

1. A run of five or more modules of one color in a row or a column costs 3. Each module after the fifth costs 1 more.
2. Each 2 by 2 block of one color costs 3. The blocks can overlap.
3. Each finder-like pattern `1011101` in a row or a column, with four light modules on one side or the other, costs 40.
4. Each full 5 percent by which the proportion of dark modules differs from 50 percent costs 10.

```fern
<<penalty>>=
function penalty(g: u8[], size: i32): i32 {
  let p = 0;
  for k in 0..size {
    p += line_penalty(g, size, k * size, 1);
    p += line_penalty(g, size, k, size);
  }
  for y in 0..size - 1 {
    for x in 0..size - 1 {
      let at = y * size + x;
      let c = g[at] & 1;
      if (c == (g[at + 1] & 1) && c == (g[at + size] & 1) && c == (g[at + size + 1] & 1)) {
        p += 3;
      }
    }
  }
  let dark = 0;
  for i in 0..size * size {
    dark += (g[i] & 1) as i32;
  }
  let total = size * size;
  return p + (dark * 2 - total).abs() * 10 / total * 10;
}

// Rules 1 and 3 on the line of `size` modules from `start`, `stride` apart.
function line_penalty(g: u8[], size: i32, start: i32, stride: i32): i32 {
  let p = 0;
  let run = 0;
  let color = 2 as u8;
  for i in 0..size {
    let c = g[start + i * stride] & 1;
    if (c == color) {
      run += 1;
    } else {
      if (run >= 5) {
        p += run - 2;
      }
      color = c;
      run = 1;
    }
  }
  if (run >= 5) {
    p += run - 2;
  }
  for i in 0..size - 6 {
    if (finder_like(g, size, start, stride, i)) {
      if (light_run(g, size, start, stride, i - 4) || light_run(g, size, start, stride, i + 7)) {
        p += 40;
      }
    }
  }
  return p;
}

// The modules `1011101` from position `i` of the line.
function finder_like(g: u8[], size: i32, start: i32, stride: i32, i: i32): boolean {
  for k in 0..7 {
    let want = k != 1 && k != 5;
    if ((g[start + (i + k) * stride] & 1) != 0 != want) {
      return false;
    }
  }
  return true;
}

// Four light modules from position `i` of the line. A module outside the symbol is light.
function light_run(g: u8[], size: i32, start: i32, stride: i32, i: i32): boolean {
  for k in i..i + 4 {
    if (k >= 0 && k < size && (g[start + k * stride] & 1) != 0) {
      return false;
    }
  }
  return true;
}
```

### Rendering

```fern
<<rendering>>=
// The module at column `x` and row `y`. A module outside the symbol is light.
pub function (c: Code) dark(x: i32, y: i32): boolean {
  if (x < 0 || y < 0 || x >= c.size || y >= c.size) {
    return false;
  }
  return c.modules[y * c.size + x];
}

// The symbol as lines of Unicode half blocks, with a quiet zone of `border`
// modules on each side. Each character shows two rows. A dark module is a
// block. With `invert`, a light module is a block: use it on a terminal with
// light text on a dark background.
pub function (c: Code) text(border: i32, invert: boolean): string {
  let out = "";
  let y = -border;
  while (y < c.size + border) {
    for x in -border..c.size + border {
      let top = c.dark(x, y) != invert;
      let bottom = if (y + 1 < c.size + border) { c.dark(x, y + 1) != invert } else { false };
      out += if (top && bottom) { "█" } else if (top) { "▀" } else if (bottom) { "▄" } else { " " };
    }
    out += "\n";
    y += 2;
  }
  return out;
}
```

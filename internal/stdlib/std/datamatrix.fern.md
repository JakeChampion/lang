# Data Matrix

This module encodes bytes as a Data Matrix symbol, and reads the data from the modules of a symbol. The symbols are those of ECC 200 in ISO/IEC 16022, and the rectangular extension of ISO/IEC 21471.

## Model

A symbol is a rectangle of dark and light modules. A `Code` holds the modules row by row. `encode(data)` gives the smallest square symbol for the data, and `encode_with(data, shape)` can give a symbol that is not square. `encode_codewords(words, shape)` makes a symbol from data codewords that the caller made.

A symbol has one or more *regions*. Each region has a solid dark line on its left side and on its bottom side. Its other two sides have alternate dark and light modules. The modules inside the regions hold the *codewords*, of 8 modules each. The first codewords are the data, and the others are the check symbols of `std/reedsolomon`.

`decode(rows, cols, modules)` reads a symbol. A `Reading` has the data as one or more parts, because a symbol can change the character set of its bytes with an ECI. `Reading.bytes()` gives the data of all the parts.

`sizes()` gives each size of symbol, with the size of its regions and the number of its data codewords.

`std/datamatrix/scan` finds the symbols in a picture.

## Contracts

- A symbol holds at most 1555 bytes of binary data, or 3116 digits.
- `encode` selects the ASCII encodation or the base 256 encodation, whichever gives fewer codewords. It does not use the C40, Text, X12 and EDIFACT encodations. `decode` reads each encodation.
- `decode` requires the full symbol with its finder lines, and no quiet zone. It does not examine the finder lines.
- `decode` corrects the errors of each block, up to half of the number of its check symbols.
- `encode` gives the symbol of 144 by 144 modules with the sequence of check symbols that the standard gives. `decode` also reads that symbol with the sequence of some other encoders.
- The reader gives the byte 0x1D for an FNC1 character that is not at the start of the data. An FNC1 at the start sets `Reading.fnc1`.
- For a symbol with a macro codeword, the reader gives the full text: the header, the data and the trailer.
- The reader does not read the symbols of ECC 000 to ECC 140, which have an odd number of rows.

## Executable example

```fern test name=std-datamatrix-example
import "std/datamatrix";
import "std/result";
import "std/utf8";

function main(): i32 {
  let Ok(c) = datamatrix.encode("Fern 2026".as_bytes()) else { return 1; };
  if (c.rows != 14 || c.cols != 14) { return 2; }
  // The left side of a symbol is a solid dark line.
  for y in 0..c.rows {
    if (!c.dark(0, y)) { return 3; }
  }
  // Two modules that are wrong do not change the data.
  let m = c.modules.with(30, !c.modules[30]).with(100, !c.modules[100]);
  let Ok(r) = datamatrix.decode(c.rows, c.cols, m) else { return 4; };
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

<<sizes>>

<<placement>>

<<blocks>>

<<data codewords>>

<<encode>>

<<data stream>>

<<decode>>
```

### Introduction

```fern
<<introduction>>=
// Encode bytes as a Data Matrix symbol (ISO/IEC 16022, ECC 200), and read
// the data from the modules of a symbol.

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
// A symbol of `rows` by `cols` modules. `modules` holds the modules row by
// row, and true is a dark module.
pub struct Code { rows: i32, cols: i32, modules: boolean[] }

// The shapes that `encode_with` selects from. `Rectangle` is the 6 symbols
// of ISO/IEC 16022 that are not square, and `Any` is each symbol of that
// standard. `Extended` adds the 18 symbols of ISO/IEC 21471 to `Rectangle`.
pub enum Shape { Square, Rectangle, Any, Extended }

// Bytes of the data in one character set. `eci` is the number of the ECI
// assignment for the bytes, or -1 when the symbol gives none.
pub struct Part { eci: i32, bytes: u8[] }

// The FNC1 mode of a symbol. `Gs1` is FNC1 in the first position, for GS1
// data. `Application` is FNC1 in the second position, after an application
// indicator.
pub enum Fnc1 { Off, Gs1, Application }

// The place of a symbol in a structured append sequence of `total` symbols,
// from 2 to 16. `index` counts from 0. `file` is the identification of the
// sequence, two bytes.
pub struct Append { index: i32, total: i32, file: i32 }

// What `decode` reads from a symbol. `corrected` is the number of
// codewords that the error correction changed. `programming` is true for a
// symbol that programs a reader.
pub struct Reading { rows: i32, cols: i32, parts: Part[], fnc1: Fnc1, append: Option[Append], programming: boolean, corrected: i32 }

pub enum DataMatrixError {
  // No symbol of the shape holds the data. The payload is the length of the data.
  TooLong(i32),
  // ECC 200 has no symbol of this number of rows and columns, or the number
  // of modules is not the rows times the columns.
  BadSize,
  // A block has more errors than its check symbols correct.
  Damaged,
  // The data codewords have a value or a sequence that ISO/IEC 16022 does not permit.
  BadData,
}

impl error.Error for DataMatrixError {}

impl cmp.Display for DataMatrixError {}

pub function (e: DataMatrixError) message(): string {
  return match (e) {
    TooLong(n) => "no symbol holds " + n.to_string() + " bytes",
    BadSize => "not the size of a Data Matrix symbol",
    Damaged => "too many errors",
    BadData => "data that the standard does not permit",
  };
}

pub function (e: DataMatrixError) to_string(): string {
  return "datamatrix: " + e.message();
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
  if (x < 0 || y < 0 || x >= c.cols || y >= c.rows) {
    return false;
  }
  return c.modules[y * c.cols + x];
}
```

### Sizes

ECC 200 has 24 square symbols and 6 symbols that are not square. The tables have one entry for each, in the sequence of table 7 of the standard. The 18 symbols of ISO/IEC 21471 follow. A symbol has regions of equal size. A region of `h` by `w` data modules takes `h + 2` by `w + 2` modules of the symbol.

The codewords of a symbol go in one or more blocks. Each block has the same number of check symbols. In the symbol of 144 by 144 modules, the first 8 blocks have one more data codeword than the last 2 blocks.

```fern
<<sizes>>=
const ROWS: i32[] = [10, 12, 14, 16, 18, 20, 22, 24, 26, 32, 36, 40, 44, 48, 52, 64, 72, 80, 88, 96, 104, 120, 132, 144, 8, 8, 12, 12, 16, 16, 8, 8, 8, 8, 8, 8, 12, 12, 16, 20, 20, 20, 22, 24, 24, 26, 26, 26];

const COLS: i32[] = [10, 12, 14, 16, 18, 20, 22, 24, 26, 32, 36, 40, 44, 48, 52, 64, 72, 80, 88, 96, 104, 120, 132, 144, 18, 32, 26, 36, 36, 48, 48, 64, 80, 96, 120, 144, 64, 88, 64, 36, 44, 64, 48, 48, 64, 40, 48, 64];

// The rows and the columns of data modules in one region.
const REGION_ROWS: i32[] = [8, 10, 12, 14, 16, 18, 20, 22, 24, 14, 16, 18, 20, 22, 24, 14, 16, 18, 20, 22, 24, 18, 20, 22, 6, 6, 10, 10, 14, 14, 6, 6, 6, 6, 6, 6, 10, 10, 14, 18, 18, 18, 20, 22, 22, 24, 24, 24];

const REGION_COLS: i32[] = [8, 10, 12, 14, 16, 18, 20, 22, 24, 14, 16, 18, 20, 22, 24, 14, 16, 18, 20, 22, 24, 18, 20, 22, 16, 14, 24, 16, 16, 22, 22, 14, 18, 22, 18, 22, 14, 20, 14, 16, 20, 14, 22, 22, 14, 18, 22, 14];

// The data codewords of the symbol.
const DATA: i32[] = [3, 5, 8, 12, 18, 22, 30, 36, 44, 62, 86, 114, 144, 174, 204, 280, 368, 456, 576, 696, 816, 1050, 1304, 1558, 5, 10, 16, 22, 32, 49, 18, 24, 32, 38, 49, 63, 43, 64, 62, 44, 56, 84, 72, 80, 108, 70, 90, 118];

// The check symbols of one block, and the number of blocks.
const CHECKS: i32[] = [5, 7, 10, 12, 14, 18, 20, 24, 28, 36, 42, 48, 56, 68, 42, 56, 36, 48, 56, 68, 56, 68, 62, 62, 7, 11, 14, 18, 24, 28, 15, 18, 22, 28, 32, 36, 27, 36, 36, 28, 34, 42, 38, 41, 46, 38, 42, 50];

const BLOCKS: i32[] = [1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 4, 4, 4, 4, 6, 6, 8, 10, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1];

// The first entry of the tables that is not a square, and the first entry
// of ISO/IEC 21471.
const FIRST_RECTANGLE: i32 = 24;

const FIRST_EXTENDED: i32 = 30;

// The field polynomial, x^8 + x^5 + x^3 + x^2 + 1.
const FIELD: i32 = 301;

// The entry of the symbol of `rows` by `cols` modules, or -1.
function size_of(rows: i32, cols: i32): i32 {
  for k in 0..ROWS.len() {
    if (ROWS[k] == rows && COLS[k] == cols) {
      return k;
    }
  }
  return -1;
}

// The rows and the columns of all the data modules of entry `k`.
function data_rows(k: i32): i32 {
  return ROWS[k] / (REGION_ROWS[k] + 2) * REGION_ROWS[k];
}

function data_cols(k: i32): i32 {
  return COLS[k] / (REGION_COLS[k] + 2) * REGION_COLS[k];
}

// The place in the symbol of the data module at (`col`, `row`) of entry `k`.
function symbol_at(k: i32, col: i32, row: i32): i32 {
  let x = col + 1 + 2 * (col / REGION_COLS[k]);
  let y = row + 1 + 2 * (row / REGION_ROWS[k]);
  return y * COLS[k] + x;
}

// A size of symbol: its rows and columns of modules, the rows and columns
// of data modules in one region, and its number of data codewords.
pub struct Size { rows: i32, cols: i32, region_rows: i32, region_cols: i32, data: i32 }

// Each size of symbol: the squares, then the rectangles of ISO/IEC 16022,
// then the rectangles of ISO/IEC 21471.
pub function sizes(): Size[] {
  let out: Size[] = [];
  for k in 0..ROWS.len() {
    out = out.append(Size { rows: ROWS[k], cols: COLS[k], region_rows: REGION_ROWS[k], region_cols: REGION_COLS[k], data: DATA[k] });
  }
  return out;
}
```

### Placement

The data modules of all the regions make one rectangle. Annex F of the standard gives the place of each bit of each codeword in that rectangle. A codeword usually has the shape of the state of Utah: a square of 3 by 3 modules without its top right module. The shapes go along diagonals, and a shape that crosses a side continues on the opposite side. Four special shapes fill the corners.

A rectangle with 4 modules that no codeword fills has a fixed pattern in its bottom right corner.

```fern
<<placement>>=
// The row and the column of each bit of the usual shape, from the module
// at the bottom right.
const UTAH: i32[] = [-2, -2, -2, -1, -1, -2, -1, -1, -1, 0, 0, -2, 0, -1, 0, 0];

// The row and the column of each bit of the four corner shapes. A value
// that is not negative counts from the top or from the left side. A
// negative value counts from the bottom or from the right side.
const CORNERS: i32[] = [
  -1, 0, -1, 1, -1, 2, 0, -2, 0, -1, 1, -1, 2, -1, 3, -1,
  -3, 0, -2, 0, -1, 0, 0, -4, 0, -3, 0, -2, 0, -1, 1, -1,
  -3, 0, -2, 0, -1, 0, 0, -2, 0, -1, 1, -1, 2, -1, 3, -1,
  -1, 0, -1, -1, 0, -3, 0, -2, 0, -1, 1, -3, 1, -2, 1, -1,
];

// A fixed dark module in the array of `places`.
const FIXED: i32 = 1;

// `a` with the 8 modules of the usual shape of codeword `chr` at (`row`,
// `col`). A module outside the rectangle goes to the opposite side.
function utah(own a: i32[], nrow: i32, ncol: i32, row: i32, col: i32, chr: i32): i32[] {
  for bit in 0..8 {
    let r = row + UTAH[2 * bit];
    let c = col + UTAH[2 * bit + 1];
    if (r < 0) {
      r += nrow;
      c += 4 - (nrow + 4) % 8;
    }
    if (c < 0) {
      c += ncol;
      r += 4 - (ncol + 4) % 8;
    }
    // Only some rectangles of ISO/IEC 21471 go below the last row here.
    if (r >= nrow) {
      r -= nrow;
    }
    a = a.with(r * ncol + c, chr * 8 + bit);
  }
  return a;
}

// `a` with the 8 modules of corner shape `which` of codeword `chr`.
function corner(own a: i32[], nrow: i32, ncol: i32, which: i32, chr: i32): i32[] {
  for bit in 0..8 {
    let r = CORNERS[which * 16 + 2 * bit];
    let c = CORNERS[which * 16 + 2 * bit + 1];
    let row = if (r < 0) { nrow + r } else { r };
    let col = if (c < 0) { ncol + c } else { c };
    a = a.with(row * ncol + col, chr * 8 + bit);
  }
  return a;
}

// The corner shape that starts at row `row` of the first column, or -1.
function left_corner(nrow: i32, ncol: i32, row: i32): i32 {
  if (row == nrow) {
    return 0;
  }
  if (row != nrow - 2) {
    return -1;
  }
  if (ncol % 4 != 0) {
    return 1;
  }
  return if (ncol % 8 == 4) { 2 } else { -1 };
}

// The corner shape that starts at (`row`, `col`), or -1.
function corner_at(nrow: i32, ncol: i32, row: i32, col: i32): i32 {
  if (col == 0) {
    return left_corner(nrow, ncol, row);
  }
  return if (row == nrow + 4 && col == 2 && ncol % 8 == 0) { 3 } else { -1 };
}

// The array of the places, the next codeword, and the place of the next
// shape.
struct Walk { a: i32[], chr: i32, row: i32, col: i32 }

// The walk with the usual shape at its place, when the place is in the
// rectangle and is free.
function (own w: Walk) shape(nrow: i32, ncol: i32): Walk {
  if (w.row < 0 || w.row >= nrow || w.col < 0 || w.col >= ncol || w.a[w.row * ncol + w.col] != 0) {
    return w;
  }
  return Walk { a: utah(w.a, nrow, ncol, w.row, w.col, w.chr), chr: w.chr + 1, row: w.row, col: w.col };
}

// The walk after one diagonal. `step` is -1 for the diagonal up and to the
// right, and 1 for the diagonal down and to the left. The first place can
// be outside the rectangle.
function (own w: Walk) diagonal(nrow: i32, ncol: i32, step: i32): Walk {
  let inside = true;
  while (inside) {
    w = w.shape(nrow, ncol);
    w = Walk { ...w, row: w.row + 2 * step, col: w.col - 2 * step };
    inside = if (step < 0) { w.row >= 0 && w.col < ncol } else { w.row < nrow && w.col >= 0 };
  }
  return w;
}

// What each module of a rectangle of `nrow` by `ncol` data modules holds.
// The value `8 * n + b` is bit `b` of codeword `n - 1`, and bit 0 is the
// most significant bit. FIXED is a fixed dark module, and 0 is a fixed
// light module.
function places(nrow: i32, ncol: i32): i32[] {
  let w = Walk { a: __alloc_i32(nrow * ncol), chr: 1, row: 4, col: 0 };
  while (w.row < nrow || w.col < ncol) {
    let which = corner_at(nrow, ncol, w.row, w.col);
    if (which >= 0) {
      w = Walk { ...w, a: corner(w.a, nrow, ncol, which, w.chr), chr: w.chr + 1 };
    }
    w = w.diagonal(nrow, ncol, -1);
    w = Walk { ...w, row: w.row + 1, col: w.col + 3 };
    w = w.diagonal(nrow, ncol, 1);
    w = Walk { ...w, row: w.row + 3, col: w.col + 1 };
  }
  let a = w.a;
  if (a[nrow * ncol - 1] == 0) {
    a = a.with(nrow * ncol - 1, FIXED);
    a = a.with(nrow * ncol - ncol - 2, FIXED);
  }
  return a;
}

// The modules of a symbol of entry `k` with its finder lines only.
function finder_lines(k: i32): boolean[] {
  let rows = ROWS[k];
  let cols = COLS[k];
  let m = __alloc_bool(rows * cols);
  let h = REGION_ROWS[k] + 2;
  let w = REGION_COLS[k] + 2;
  for y in 0..rows {
    for x in 0..cols {
      // The left side and the bottom side of a region are solid. The top
      // side and the right side alternate, and their corner is light.
      let solid = x % w == 0 || y % h == h - 1;
      let top = y % h == 0 && x % 2 == 0;
      let right = x % w == w - 1 && y % 2 == 1;
      if (solid || top || right) {
        m = m.with(y * cols + x, true);
      }
    }
  }
  return m;
}

// The symbol of entry `k` with the codewords `words`.
function symbol(k: i32, words: u8[]): Code {
  let m = finder_lines(k);
  let nrow = data_rows(k);
  let ncol = data_cols(k);
  let a = places(nrow, ncol);
  for row in 0..nrow {
    for col in 0..ncol {
      let v = a[row * ncol + col];
      let dark = v == FIXED || v >= 8 && (words[v / 8 - 1] as i32 >> 7 - v % 8 & 1) == 1;
      m = m.with(symbol_at(k, col, row), dark);
    }
  }
  return Code { rows: ROWS[k], cols: COLS[k], modules: m };
}

// The codewords of the modules `m` of a symbol of entry `k`.
function codewords(k: i32, m: [boolean]): i32[] {
  let nrow = data_rows(k);
  let ncol = data_cols(k);
  let a = places(nrow, ncol);
  let words = __alloc_i32(DATA[k] + CHECKS[k] * BLOCKS[k]);
  for row in 0..nrow {
    for col in 0..ncol {
      let v = a[row * ncol + col];
      if (v >= 8 && m[symbol_at(k, col, row)]) {
        words = words.with(v / 8 - 1, words[v / 8 - 1] | 128 >> v % 8);
      }
    }
  }
  return words;
}
```

### Blocks

The symbol holds the first data codeword of each block, then the second of each block, and so on. The check symbols follow in the same sequence: codeword `i` of the symbol is in block `i` modulo the number of blocks. In the symbol of 144 by 144 modules, the last 2 blocks have one data codeword less. Thus the first check symbol of that symbol is in block 8.

Some encoders give the first check symbol of that symbol to block 0. The reader tries the sequence of the standard first, and then the other sequence.

```fern
<<blocks>>=
// The data codewords of block `b` of entry `k`.
function block_len(k: i32, b: i32): i32 {
  let blocks = BLOCKS[k];
  return DATA[k] / blocks + (if (b < DATA[k] % blocks) { 1 } else { 0 });
}

// The block that has check symbol `i` of the check symbols of entry `k`.
// `standard` is false for the sequence of the encoders that give the first
// check symbol to the first block.
function check_block(k: i32, i: i32, standard: boolean): i32 {
  let blocks = BLOCKS[k];
  let ahead = if (standard) { DATA[k] % blocks } else { 0 };
  return (i % blocks + ahead) % blocks;
}

// All the codewords of entry `k` for the data codewords `data`.
function interleave(k: i32, data: u8[]): u8[] {
  let blocks = BLOCKS[k];
  let checks = CHECKS[k];
  let code = reedsolomon.code(reedsolomon.field(8, FIELD), checks, 1);
  let out = __alloc_u8(DATA[k] + checks * blocks);
  for i in 0..DATA[k] {
    out = out.with(i, data[i]);
  }
  for b in 0..blocks {
    let len = block_len(k, b);
    let block = __alloc_i32(len);
    for i in 0..len {
      block = block.with(i, data[i * blocks + b] as i32);
    }
    let r = code.checks(block);
    for i in 0..blocks * checks {
      if (check_block(k, i, true) == b) {
        out = out.with(DATA[k] + i, r[i / blocks] as u8);
      }
    }
  }
  return out;
}

// The data codewords of the codewords `words` of entry `k`, with each
// block corrected, and the number of codewords that the correction changed.
// `standard` selects the sequence of the check symbols.
function correct(k: i32, words: i32[], standard: boolean): Result[(u8[], i32), DataMatrixError] {
  let blocks = BLOCKS[k];
  let checks = CHECKS[k];
  let code = reedsolomon.code(reedsolomon.field(8, FIELD), checks, 1);
  let out = __alloc_u8(DATA[k]);
  let changed = 0;
  for b in 0..blocks {
    let len = block_len(k, b);
    let block = __alloc_i32(len + checks);
    for i in 0..len {
      block = block.with(i, words[i * blocks + b]);
    }
    for i in 0..blocks * checks {
      if (check_block(k, i, standard) == b) {
        block = block.with(len + i / blocks, words[DATA[k] + i]);
      }
    }
    let Some(good) = code.repair(block) else {
      return Err(Damaged);
    };
    for i in 0..len {
      out = out.with(i * blocks + b, good.block[i] as u8);
    }
    changed += good.errors;
  }
  return Ok((out, changed));
}
```

### Data codewords

In the ASCII encodation, a codeword is the value of a character plus 1. Two digits make one codeword, from 130. A byte from 128 takes the codeword 235 and then the codeword of the byte minus 128.

In the base 256 encodation, the codeword 231 comes first, then the length of the data, then one codeword for each byte. The length is one codeword up to 249, and two codewords from 250. Each of these codewords but 231 is in disguise: it has a number added that follows from its position.

The pad codeword 129 ends the data. The pad codewords after the first one are in disguise also.

```fern
<<data codewords>>=
const PAD: i32 = 129;

const LATCH_C40: i32 = 230;

const LATCH_BASE256: i32 = 231;

const FNC1_WORD: i32 = 232;

const APPEND_WORD: i32 = 233;

const PROGRAMMING: i32 = 234;

const UPPER_SHIFT: i32 = 235;

const MACRO_05: i32 = 236;

const MACRO_06: i32 = 237;

const LATCH_X12: i32 = 238;

const LATCH_TEXT: i32 = 239;

const LATCH_EDIFACT: i32 = 240;

const ECI_WORD: i32 = 241;

// The codeword that ends the C40, the Text and the X12 encodations.
const UNLATCH: i32 = 254;

function digit(b: u8): boolean {
  return b >= 48u8 && b <= 57u8;
}

// The number that disguises the codeword at `position`, which counts from
// 1, in a sequence of `states` numbers.
function disguise(position: i32, states: i32): i32 {
  return 149 * position % states + 1;
}

// The codewords of `data` in the ASCII encodation.
function ascii_words(data: [u8]): u8[] {
  let out: u8[] = [];
  let i = 0;
  while (i < data.len()) {
    let b = data[i];
    if (i + 1 < data.len() && digit(b) && digit(data[i + 1])) {
      out = out.append((130 + (b as i32 - 48) * 10 + (data[i + 1] as i32 - 48)) as u8);
      i += 2;
    } else {
      if (b >= 128u8) {
        out = out.append(UPPER_SHIFT as u8);
        out = out.append((b as i32 - 127) as u8);
      } else {
        out = out.append((b as i32 + 1) as u8);
      }
      i += 1;
    }
  }
  return out;
}

// `out` with the value `v` in disguise at the next position.
function base256_word(own out: u8[], v: i32): u8[] {
  return out.append(((v + disguise(out.len() + 1, 255)) % 256) as u8);
}

// The codewords of `data` in the base 256 encodation.
function base256_words(data: [u8]): u8[] {
  let out: u8[] = [LATCH_BASE256 as u8];
  let n = data.len();
  if (n >= 250) {
    out = base256_word(out, n / 250 + 249);
    out = base256_word(out, n % 250);
  } else {
    out = base256_word(out, n);
  }
  for b in data {
    out = base256_word(out, b as i32);
  }
  return out;
}

// `words` with the pad codewords that fill `total` codewords.
function padded(own words: u8[], total: i32): u8[] {
  if (words.len() < total) {
    words = words.append(PAD as u8);
  }
  while (words.len() < total) {
    let v = PAD + disguise(words.len() + 1, 253);
    words = words.append((if (v > 254) { v - 254 } else { v }) as u8);
  }
  return words;
}
```

### Encode

```fern
<<encode>>=
// The entry of the symbol of the shape that holds `n` data codewords in
// the fewest data codewords, or -1. The first of two such entries wins.
function smallest(n: i32, shape: Shape): i32 {
  let (from, to) = match (shape) {
    Square => (0, FIRST_RECTANGLE),
    Rectangle => (FIRST_RECTANGLE, FIRST_EXTENDED),
    Any => (0, FIRST_EXTENDED),
    Extended => (FIRST_RECTANGLE, ROWS.len()),
  };
  let best = -1;
  for k in from..to {
    if (DATA[k] >= n && (best < 0 || DATA[k] < DATA[best])) {
      best = k;
    }
  }
  return best;
}

// The smallest square symbol with the data `data`.
pub function encode(data: [u8]): Result[Code, DataMatrixError] {
  return encode_with(data, Square);
}

// The smallest symbol of the shape `shape` with the data `data`.
pub function encode_with(data: [u8], shape: Shape): Result[Code, DataMatrixError] {
  let ascii = ascii_words(data);
  // The length of base 256 data has at most the value 1555 in its two
  // codewords.
  let base256 = data.len() + (if (data.len() < 250) { 2 } else { 3 });
  let words = if (data.len() <= 1555 && base256 < ascii.len()) { base256_words(data) } else { ascii };
  let made = encode_codewords(words, shape);
  return if (made.is_err()) { Err(TooLong(data.len())) } else { made };
}

// The smallest symbol of the shape `shape` with the data codewords `words`,
// for a caller that makes the codewords of an encodation. The function adds
// the pad codewords. The length in `TooLong` is the number of codewords.
pub function encode_codewords(words: [u8], shape: Shape): Result[Code, DataMatrixError] {
  let k = smallest(words.len(), shape);
  if (k < 0) {
    return Err(TooLong(words.len()));
  }
  let all = __alloc_u8(words.len());
  for i in 0..words.len() {
    all = all.with(i, words[i]);
  }
  return Ok(symbol(k, interleave(k, padded(all, DATA[k]))));
}
```

### Data stream

The data codewords start in the ASCII encodation. A latch codeword starts a different encodation.

The C40 and the Text encodations put three values of 0 to 39 in two codewords. The values 0 to 2 are shifts to one of three more sets of characters, for one character. The X12 encodation puts three characters in two codewords, with no shift. The codeword 254 goes back to the ASCII encodation. One codeword that stays at the end of the symbol is in the ASCII encodation.

The EDIFACT encodation puts four characters of 6 bits in three codewords. The value 31 goes back to the ASCII encodation, at the start of the next codeword.

```fern
<<data stream>>=
// The state of the reader of the data codewords. `at` is the next
// codeword. `upper` is true after an upper shift, which adds 128 to the
// next character.
struct Stream {
  words: u8[],
  at: i32,
  done: boolean,
  parts: Part[],
  eci: i32,
  bytes: u8[],
  upper: boolean,
  fnc1: Fnc1,
  append: Option[Append],
  programming: boolean,
  // The codeword position where an FNC1 sets the FNC1 mode of the symbol.
  first: i32,
  trailer: boolean,
}

function (own s: Stream) put(v: i32): Stream {
  let b = if (s.upper) { v + 128 } else { v };
  return Stream { ...s, bytes: s.bytes.append(b as u8), upper: false };
}

function (own s: Stream) put_text(text: string): Stream {
  for b in text.as_bytes() {
    s = s.put(b as i32);
  }
  return s;
}

// The parts with the bytes that the stream has now.
function (s: Stream) flushed(): Part[] {
  return if (s.bytes.len() > 0) { s.parts.append(Part { eci: s.eci, bytes: s.bytes }) } else { s.parts };
}

// The codeword at `s.at + i`, or -1 after the last codeword.
function (s: Stream) peek(i: i32): i32 {
  return if (s.at + i < s.words.len()) { s.words[s.at + i] as i32 } else { -1 };
}

// The stream after an FNC1 character. In the first position it sets the
// GS1 mode, and in the second position it sets the mode with an
// application indicator. In another position it is the byte 0x1D.
function fnc1(own s: Stream): Stream {
  if (s.at - 1 == s.first) {
    return Stream { ...s, fnc1: Gs1 };
  }
  if (s.at - 1 == s.first + 1) {
    return Stream { ...s, fnc1: Application };
  }
  return s.put(29);
}

function structured_append(own s: Stream): Result[Stream, DataMatrixError] {
  if (s.at != 1 || s.peek(2) < 0) {
    return Err(BadData);
  }
  let place = s.peek(0);
  let file = s.peek(1) * 256 + s.peek(2);
  return Ok(Stream { ...s, at: s.at + 3, first: 4, append: Some(Append { index: place >> 4, total: 17 - (place & 15), file: file }) });
}

// The stream after an ECI codeword: the bytes from here have the
// assignment that the next 1 to 3 codewords give.
function eci(own s: Stream): Result[Stream, DataMatrixError] {
  let a = s.peek(0);
  let (value, used) = if (a < 128) {
    (a - 1, 1)
  } else if (a < 192) {
    ((a - 128) * 254 + 127 + s.peek(1) - 1, 2)
  } else {
    ((a - 192) * 64516 + 16383 + (s.peek(1) - 1) * 254 + s.peek(2) - 1, 3)
  };
  if (a < 1 || s.peek(used - 1) < 1 || value > 999999) {
    return Err(BadData);
  }
  return Ok(Stream { ...s, at: s.at + used, parts: s.flushed(), bytes: [], eci: value });
}

// The stream after the header of macro `number`.
function macro(own s: Stream, number: string): Stream {
  return Stream { ...s.put_text("[)>\x1e" + number + "\x1d"), trailer: true };
}

// The characters of the second set of shifted values, which the C40 and
// the Text encodations share.
const SHIFT_2: string = "!\"#$%&'()*+,-./:;<=>?@[\\]^_";

// The stream after the value `v` of the second shifted set.
function shifted_2(own s: Stream, v: i32): Result[Stream, DataMatrixError] {
  if (v < SHIFT_2.len()) {
    return Ok(s.put(SHIFT_2.as_bytes()[v] as i32));
  }
  if (v == 27) {
    return Ok(fnc1(s));
  }
  return if (v == 30) { Ok(Stream { ...s, upper: true }) } else { Err(BadData) };
}

// The stream after a value of a shifted set. `text` selects the Text
// encodation.
function shifted(own s: Stream, set: i32, v: i32, text: boolean): Result[Stream, DataMatrixError] {
  if (set == 2) {
    return shifted_2(s, v);
  }
  if (v >= 32) {
    return Err(BadData);
  }
  if (set == 1) {
    return Ok(s.put(v));
  }
  // The third set of the Text encodation has the capital letters in the
  // place of the small letters.
  return Ok(s.put(if (text && v >= 1 && v <= 26) { v + 64 } else { v + 96 }));
}

// The stream after a value of the basic set, and the set that a shift
// selects for the next value.
function basic(own s: Stream, v: i32, text: boolean): (Stream, i32) {
  if (v < 3) {
    return (s, v + 1);
  }
  if (v == 3) {
    return (s.put(32), 0);
  }
  if (v < 14) {
    return (s.put(v + 44), 0);
  }
  return (s.put(v + (if (text) { 83 } else { 51 })), 0);
}

// The three values of the two codewords `a` and `b`.
function triple(a: i32, b: i32): i32[] {
  let v = a * 256 + b - 1;
  return [v / 1600, v / 40 % 40, v % 40];
}

// The stream after the codewords of the C40 encodation, or of the Text
// encodation.
function c40(own s: Stream, text: boolean): Result[Stream, DataMatrixError] {
  let set = 0;
  while (s.peek(1) >= 0) {
    let a = s.peek(0);
    if (a == UNLATCH) {
      return Ok(Stream { ...s, at: s.at + 1 });
    }
    let values = triple(a, s.peek(1));
    s = Stream { ...s, at: s.at + 2 };
    for v in values {
      if (v >= 40) {
        return Err(BadData);
      }
      if (set == 0) {
        let (next, shift) = basic(s, v, text);
        s = next;
        set = shift;
      } else {
        s = shifted(s, set, v, text)?;
        set = 0;
      }
    }
  }
  return Ok(s);
}

// The characters of the values 0 to 3 of the X12 encodation.
const X12_FIRST: string = "\r*> ";

function x12(own s: Stream): Result[Stream, DataMatrixError] {
  while (s.peek(1) >= 0) {
    let a = s.peek(0);
    if (a == UNLATCH) {
      return Ok(Stream { ...s, at: s.at + 1 });
    }
    let values = triple(a, s.peek(1));
    s = Stream { ...s, at: s.at + 2 };
    for v in values {
      if (v >= 40) {
        return Err(BadData);
      }
      s = s.put(if (v < 4) { X12_FIRST.as_bytes()[v] as i32 } else if (v < 14) { v + 44 } else { v + 51 });
    }
  }
  return Ok(s);
}

function edifact(own s: Stream): Stream {
  while (s.peek(2) >= 0) {
    let bits = s.peek(0) << 16 | s.peek(1) << 8 | s.peek(2);
    for i in 0..4 {
      let v = bits >> 18 - 6 * i & 63;
      if (v == 31) {
        // The ASCII encodation starts at the codeword after this value.
        return Stream { ...s, at: s.at + (6 * i + 13) / 8 };
      }
      s = s.put(if ((v & 32) == 0) { v | 64 } else { v });
    }
    s = Stream { ...s, at: s.at + 3 };
  }
  return s;
}

// The value of the codeword at `s.at` of the base 256 encodation, without
// its disguise.
function (s: Stream) plain(): i32 {
  return (s.peek(0) - disguise(s.at + 1, 255) + 256) % 256;
}

function base256(own s: Stream): Result[Stream, DataMatrixError] {
  if (s.peek(0) < 0) {
    return Err(BadData);
  }
  let count = s.plain();
  s = Stream { ...s, at: s.at + 1 };
  if (count == 0) {
    // The data fills the symbol.
    count = s.words.len() - s.at;
  } else if (count >= 250) {
    if (s.peek(0) < 0) {
      return Err(BadData);
    }
    count = 250 * (count - 249) + s.plain();
    s = Stream { ...s, at: s.at + 1 };
  }
  if (s.at + count > s.words.len()) {
    return Err(BadData);
  }
  let bytes = s.bytes;
  for i in 0..count {
    bytes = bytes.append(s.plain() as u8);
    s = Stream { ...s, at: s.at + 1 };
  }
  return Ok(Stream { ...s, bytes: bytes });
}

// The stream after the codeword `w`, which starts a different encodation.
function latch(own s: Stream, w: i32): Result[Stream, DataMatrixError] {
  return match (w) {
    LATCH_C40 => c40(s, false),
    LATCH_BASE256 => base256(s),
    LATCH_X12 => x12(s),
    LATCH_TEXT => c40(s, true),
    LATCH_EDIFACT => Ok(edifact(s)),
    // Some encoders end the data with the codeword 254.
    _ => if (w == UNLATCH && s.at == s.words.len()) { Ok(s) } else { Err(BadData) },
  };
}

// The stream after the control codeword `w` of the ASCII encodation.
function control(own s: Stream, w: i32): Result[Stream, DataMatrixError] {
  return match (w) {
    PAD => Ok(Stream { ...s, done: true }),
    FNC1_WORD => Ok(fnc1(s)),
    APPEND_WORD => structured_append(s),
    PROGRAMMING => Ok(Stream { ...s, programming: true }),
    UPPER_SHIFT => Ok(Stream { ...s, upper: true }),
    MACRO_05 => Ok(macro(s, "05")),
    MACRO_06 => Ok(macro(s, "06")),
    ECI_WORD => eci(s),
    _ => latch(s, w),
  };
}

// What the data codewords `words` hold.
function parse(words: u8[]): Result[Stream, DataMatrixError] {
  let s = Stream { words: words, at: 0, done: false, parts: [], eci: -1, bytes: [], upper: false, fnc1: Off, append: None, programming: false, first: 0, trailer: false };
  while (!s.done && s.at < s.words.len()) {
    let w = s.peek(0);
    s = Stream { ...s, at: s.at + 1 };
    if (w == 0) {
      return Err(BadData);
    }
    if (w <= 128) {
      s = s.put(w - 1);
    } else if (w >= 130 && w <= 229) {
      s = s.put(48 + (w - 130) / 10).put(48 + (w - 130) % 10);
    } else {
      s = control(s, w)?;
    }
  }
  if (s.trailer) {
    s = s.put_text("\x1e\x04");
  }
  return Ok(s);
}
```

### Decode

```fern
<<decode>>=
// The data of the symbol of `rows` by `cols` modules. `modules` holds the
// modules row by row, and true is a dark module.
pub function decode(rows: i32, cols: i32, modules: [boolean]): Result[Reading, DataMatrixError] {
  let k = size_of(rows, cols);
  if (k < 0 || modules.len() != rows * cols) {
    return Err(BadSize);
  }
  let words = codewords(k, modules);
  let fixed = correct(k, words, true);
  // Only the symbol of 144 by 144 modules has a second sequence.
  let (data, corrected) = (if (fixed.is_err() && DATA[k] % BLOCKS[k] != 0) { correct(k, words, false) } else { fixed })?;
  let s = parse(data)?;
  return Ok(Reading { rows: rows, cols: cols, parts: s.flushed(), fnc1: s.fnc1, append: s.append, programming: s.programming, corrected: corrected });
}

// The data of the symbol.
pub function (c: Code) read(): Result[Reading, DataMatrixError] {
  return decode(c.rows, c.cols, c.modules);
}
```

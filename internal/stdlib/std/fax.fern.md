# Fax data: the codes of Group 3 and Group 4

This module decodes the rows of a black-and-white picture that has the codes of ITU-T T.4 (Group 3) or ITU-T T.6 (Group 4). A TIFF file and the `CCITTFaxDecode` filter of a PDF file hold such data. The module also encodes rows in the scheme of Group 4.

## Model

A row is a sequence of runs. A run is a count of pixels of one color, and the colors alternate. The first run of a row is white, and its length can be 0. Each length has a code of 2 to 13 bits. A length of 64 pixels or more has make-up codes for its multiple of 64 before the code of the remainder.

The data have one of three schemes:

- `OneD` is the one-dimensional scheme of Group 3. Each row has the codes of its runs.
- `TwoD` is the scheme of Group 4. Each row has codes that compare it with the row before it. A change of color can be at most 3 pixels to the left or to the right of a change in the row before. A pass code skips two changes of the row before. A horizontal code has two runs. The row before the first row is white.
- `Mixed` is the two-dimensional scheme of Group 3. One bit before each row tells if the row has the codes of `OneD` or of `TwoD`.

A row can start with an end-of-line code: 11 or more 0 bits, and a 1 bit. The data of Group 4 end with two such codes. The data of Group 3 can end with six.

## Contracts

- `decode` gives the rows before the first error, and the error. `Decoded.rows` is the count of the rows. `Decoded.out` has `(columns + 7) / 8` bytes for each row. The first pixel of a row is the high bit of its first byte.
- A white pixel is a 1 bit, and a black pixel is a 0 bit. With `Options.black_one`, a black pixel is a 1 bit. The bits after the last pixel of a row are white.
- The decode stops after `Options.rows` rows. With 0 rows, it stops at the end of the data or at two end-of-line codes with no row between them. Data that end before `Options.rows` rows are not an error.
- With `Options.aligned`, each row starts at the first bit of a byte.
- `Decoded.end` is the bit of the data after the codes of the last row. The end-of-line codes that end the data are after that bit.
- `decode_with_limit` refuses output above a limit of bytes: the error is `OutputLimit`.
- The module does not read the uncompressed mode of T.6: the error is `Unsupported`.
- A row can have at most 1048576 pixels, and the data at most 268435455 bytes. The error is `BadSize`.
- `encode_group4` gives the data of rows in the scheme `TwoD`, with the two end-of-line codes after the last row. A row has `(columns + 7) / 8` bytes, and a 1 bit is a white pixel. The function does not read the bits after the last pixel of a row. Rows that are not a whole count of such rows are the error `BadSize`.
- A decode of the data of `encode_group4` gives the same rows, with white bits after the last pixel of each row.

## Executable example

```fern test name=std-fax-example
import "std/fax";

function main(): i32 {
  // Two rows of 8 pixels in the scheme of Group 4. The first row has 3
  // white pixels and 5 black pixels. The second row is the same.
  let d = fax.decode([0x30u8, 0x78u8], fax.options(fax.TwoD, 8));
  if (d.error.is_some() || d.rows != 2) { return 1; }
  if (d.out.len() != 2 || d.out[0] != 0xe0u8 || d.out[1] != 0xe0u8) { return 2; }
  // The encoder gives the same codes, and the two end-of-line codes.
  let Ok(data) = fax.encode_group4(d.out, 8) else { return 3; };
  if (data.len() != 5 || data[0] != 0x30u8 || data[1] != 0x78u8 || data[4] != 0x08u8) { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module decodes fax data: the codes of ITU-T T.4 and ITU-T T.6. It
// encodes rows in the scheme of ITU-T T.6.

<<errors>>

<<codes>>

<<tables>>

<<bits>>

<<a row>>

<<the rows>>

<<the encoder>>
```

### Errors

```fern
<<errors>>=
import "core/cmp";
import "core/error";
import "std/i32";
import "std/i64";
import "std/option";

// The errors of fax data. `BadSize` is a size that the module does not
// read. `BadCode` is a code that is not valid. `BadRun` is a run that ends
// after the end of its row. `Truncated` is data that end in a row.
// `Unsupported` is a mode that the module does not read, and `OutputLimit`
// is output above the limit of the caller.
pub enum FaxError { BadSize, BadCode, BadRun, Truncated, Unsupported, OutputLimit }

pub function (e: FaxError) message(): string {
  return match (e) {
    BadSize => "the row or the data are too large",
    BadCode => "a code is not valid",
    BadRun => "a run ends after the end of its row",
    Truncated => "the data end in a row",
    Unsupported => "the uncompressed mode is not supported",
    OutputLimit => "the output is larger than the limit",
  };
}

impl error.Error for FaxError {}

impl cmp.Display for FaxError {}

pub function (e: FaxError) to_string(): string {
  return e.message();
}

// The scheme of the data: the one-dimensional scheme of Group 3, the
// two-dimensional scheme of Group 3, or the scheme of Group 4.
pub enum Scheme { OneD, Mixed, TwoD }

// How to decode. `columns` is the count of the pixels of a row. `rows` is
// the count of the rows, or 0. `aligned` tells that each row starts at the
// first bit of a byte. `black_one` tells that a black pixel is a 1 bit of
// the output.
pub struct Options { scheme: Scheme, columns: i32, rows: i32, aligned: boolean, black_one: boolean }

// The options for data in the scheme `scheme` with rows of `columns`
// pixels: the rows end with the data, a row can start at each bit, and a
// black pixel is a 0 bit.
pub function options(scheme: Scheme, columns: i32): Options {
  return Options { scheme: scheme, columns: columns, rows: 0, aligned: false, black_one: false };
}

// The rows before an error, and the error. `end` is the bit of the data
// after the codes of the last row.
pub struct Decoded { rows: i32, out: u8[], end: i32, error: Option[FaxError] }

// The largest count of the pixels of a row.
pub const MAX_COLUMNS: i32 = 1048576;

// The largest count of the bytes of the data.
pub const MAX_BYTES: i32 = 268435455;
```

### Codes

Each code has a 1 bit before its first bit, so that the number tells the length of the code. `WHITE_END` and `BLACK_END` have the codes of the runs of 0 to 63 pixels. `WHITE_MORE` and `BLACK_MORE` have the make-up codes of 64 to 1728 pixels, in steps of 64. `MORE` has the make-up codes of 1792 to 2560 pixels, which the two colors share.

```fern
<<codes>>=
const WHITE_END: i32[] = [
  0b100110101, 0b1000111, 0b10111, 0b11000, 0b11011, 0b11100, 0b11110, 0b11111,
  0b110011, 0b110100, 0b100111, 0b101000, 0b1001000, 0b1000011, 0b1110100, 0b1110101,
  0b1101010, 0b1101011, 0b10100111, 0b10001100, 0b10001000, 0b10010111, 0b10000011, 0b10000100,
  0b10101000, 0b10101011, 0b10010011, 0b10100100, 0b10011000, 0b100000010, 0b100000011, 0b100011010,
  0b100011011, 0b100010010, 0b100010011, 0b100010100, 0b100010101, 0b100010110, 0b100010111, 0b100101000,
  0b100101001, 0b100101010, 0b100101011, 0b100101100, 0b100101101, 0b100000100, 0b100000101, 0b100001010,
  0b100001011, 0b101010010, 0b101010011, 0b101010100, 0b101010101, 0b100100100, 0b100100101, 0b101011000,
  0b101011001, 0b101011010, 0b101011011, 0b101001010, 0b101001011, 0b100110010, 0b100110011, 0b100110100,
];

const WHITE_MORE: i32[] = [
  0b111011, 0b110010, 0b1010111, 0b10110111, 0b100110110, 0b100110111, 0b101100100, 0b101100101, 0b101101000,
  0b101100111, 0b1011001100, 0b1011001101, 0b1011010010, 0b1011010011, 0b1011010100, 0b1011010101, 0b1011010110, 0b1011010111,
  0b1011011000, 0b1011011001, 0b1011011010, 0b1011011011, 0b1010011000, 0b1010011001, 0b1010011010, 0b1011000, 0b1010011011,
];

const BLACK_END: i32[] = [
  0b10000110111, 0b1010, 0b111, 0b110, 0b1011, 0b10011, 0b10010, 0b100011,
  0b1000101, 0b1000100, 0b10000100, 0b10000101, 0b10000111, 0b100000100, 0b100000111, 0b1000011000,
  0b10000010111, 0b10000011000, 0b10000001000, 0b100001100111, 0b100001101000, 0b100001101100, 0b100000110111, 0b100000101000,
  0b100000010111, 0b100000011000, 0b1000011001010, 0b1000011001011, 0b1000011001100, 0b1000011001101, 0b1000001101000, 0b1000001101001,
  0b1000001101010, 0b1000001101011, 0b1000011010010, 0b1000011010011, 0b1000011010100, 0b1000011010101, 0b1000011010110, 0b1000011010111,
  0b1000001101100, 0b1000001101101, 0b1000011011010, 0b1000011011011, 0b1000001010100, 0b1000001010101, 0b1000001010110, 0b1000001010111,
  0b1000001100100, 0b1000001100101, 0b1000001010010, 0b1000001010011, 0b1000000100100, 0b1000000110111, 0b1000000111000, 0b1000000100111,
  0b1000000101000, 0b1000001011000, 0b1000001011001, 0b1000000101011, 0b1000000101100, 0b1000001011010, 0b1000001100110, 0b1000001100111,
];

const BLACK_MORE: i32[] = [
  0b10000001111, 0b1000011001000, 0b1000011001001, 0b1000001011011, 0b1000000110011, 0b1000000110100, 0b1000000110101, 0b10000001101100, 0b10000001101101,
  0b10000001001010, 0b10000001001011, 0b10000001001100, 0b10000001001101, 0b10000001110010, 0b10000001110011, 0b10000001110100, 0b10000001110101, 0b10000001110110,
  0b10000001110111, 0b10000001010010, 0b10000001010011, 0b10000001010100, 0b10000001010101, 0b10000001011010, 0b10000001011011, 0b10000001100100, 0b10000001100101,
];

const MORE: i32[] = [
  0b100000001000, 0b100000001100, 0b100000001101, 0b1000000010010, 0b1000000010011, 0b1000000010100, 0b1000000010101,
  0b1000000010110, 0b1000000010111, 0b1000000011100, 0b1000000011101, 0b1000000011110, 0b1000000011111,
];

// The codes of the modes of a row of the two-dimensional schemes: pass,
// horizontal, the extension to another mode, and vertical with a change 3
// pixels to the left to 3 pixels to the right.
const MODES: i32[] = [0b10001, 0b1001, 0b10000001, 0b10000010, 0b1000010, 0b1010, 0b11, 0b1011, 0b1000011, 0b10000011];

// The kinds of the modes, in the sequence of `MODES`. A vertical mode with
// a change `d` pixels to the right has the kind `VERTICAL + d`.
const PASS: i32 = 1;

const HORIZONTAL: i32 = 2;

const EXTENSION: i32 = 3;

const VERTICAL: i32 = 7;
```

### Tables

A table has an entry for each sequence of 13 bits, or of 7 bits for the modes. An entry has the length of the code that starts the sequence in its low 4 bits, and the value of the code above them. An entry of 0 tells that no code starts the sequence. The value of a run code is its run for 0 to 63 pixels, and 64 plus the multiple of 64 for a make-up code. The table of the runs has the white codes first, and the black codes from the index 8192.

```fern
<<tables>>=
// The count of the bits of an index in the table of the runs of one color.
const RUN_BITS: i32 = 13;

// The count of the bits of an index in the table of the modes.
const MODE_BITS: i32 = 7;

// The tables of the codes.
struct Codes { runs: u16[], modes: u16[] }

// `table` with the code `code`, which has a 1 bit before its first bit, for
// the value `value`. The entries of the color start at `base`, and an index
// has `bits` bits.
function with_code(own table: u16[], base: i32, bits: i32, code: i32, value: i32): u16[] {
  let width = 31 - code.leading_zeros();
  let from = base + (code - (1 << width) << bits - width);
  let entry = (value << 4 | width) as u16;
  for i in from..from + (1 << bits - width) {
    table = table.with(i, entry);
  }
  return table;
}

// `table` with the codes of the runs of one color, whose entries start at
// `base`.
function with_runs(own table: u16[], base: i32, ends: [i32], more: [i32]): u16[] {
  for run in 0..64 {
    table = with_code(table, base, RUN_BITS, ends[run], run);
  }
  for k in 0..27 {
    table = with_code(table, base, RUN_BITS, more[k], 65 + k);
  }
  for k in 0..13 {
    table = with_code(table, base, RUN_BITS, MORE[k], 92 + k);
  }
  return table;
}

function codes(): Codes {
  let runs = with_runs(__alloc_u16(2 << RUN_BITS), 0, WHITE_END, WHITE_MORE);
  let modes = __alloc_u16(1 << MODE_BITS);
  for k in 0..MODES.len() {
    modes = with_code(modes, 0, MODE_BITS, MODES[k], k + 1);
  }
  return Codes { runs: with_runs(runs, 1 << RUN_BITS, BLACK_END, BLACK_MORE), modes: modes };
}
```

### Bits

The module decodes a copy of the data with 8 bytes of 0 after them. A read of 32 bits can start at each byte of the data, and at the byte where the last code ends. Each such read is in the copy.

```fern
<<bits>>=
// The count of the bytes of 0 after the data.
const PAD: i32 = 8;

// A copy of `data` with `PAD` bytes of 0 after them.
function padded(data: [u8]): u8[] {
  return __bytes_into(__alloc_u8(data.len() + PAD), 0, data, 0, data.len());
}

// The count of the bits of the data of the copy `d`.
function end_of(d: [u8]): i32 {
  return (d.len() - PAD) * 8;
}

// The `n` bits of `d` from the bit `pos`, for `n` to 17.
function bits(d: [u8], pos: i32, n: i32): i32 {
  let i = pos >> 3;
  let word = d[i] as i32 << 16 | d[i + 1] as i32 << 8 | d[i + 2] as i32;
  return word >> 24 - (pos & 7) - n & (1 << n) - 1;
}

// The bit after the 0 bits from the bit `pos` of `d`, or the count of the
// bits of the data.
function after_zeros(d: [u8], pos: i32): i32 {
  let end = end_of(d);
  while (pos < end && bits(d, pos, 1) == 0) {
    pos += if ((pos & 7) == 0 && d[pos >> 3] == 0u8) { 8 } else { 1 };
  }
  return pos.min(end);
}

// The bit after an end-of-line code at the bit `pos` of `d`, and whether
// the code is there. Data with only 0 bits from `pos` have no code, and the
// bit is the count of the bits of the data.
function after_eol(d: [u8], pos: i32): (i32, boolean) {
  if (bits(d, pos, 11) != 0) {
    return (pos, false);
  }
  let one = after_zeros(d, pos + 11);
  if (one >= end_of(d)) {
    return (end_of(d), false);
  }
  return (one + 1, true);
}
```

### A row

`runs` has the changes of a row: the positions of the pixels that do not have the color of the pixel before them. The pixel before the first pixel is white. The changes with an even index start a black run. Thus the next run is black when the count of the changes is odd. After the changes, the array has the count of the columns three times.

`a0` is the position after the last pixel that has its color: -1 at the start of a two-dimensional row. `at` is the index of a change of the row before. That change is the first one to the right of `a0` that starts a run of the other color.

```fern
<<a row>>=
// A row: its changes, their count, the bit after its codes, and its error.
struct Row { runs: i32[], changes: i32, pos: i32, error: Option[FaxError] }

function bad(own runs: i32[], pos: i32, e: FaxError): Row {
  return Row { runs: runs, changes: 0, pos: pos, error: Some(e) };
}

// The row of `d` with the `n` changes `runs` and the bit `pos` after its
// codes.
function good(d: [u8], own runs: i32[], n: i32, columns: i32, pos: i32): Row {
  let ended = runs.with(n, columns).with(n + 1, columns).with(n + 2, columns);
  if (pos > end_of(d)) {
    return bad(ended, pos, Truncated);
  }
  return Row { runs: ended, changes: n, pos: pos, error: None };
}

// The error for the bit `pos` of `d`, where no code starts.
function no_code(d: [u8], pos: i32): FaxError {
  return if (pos + RUN_BITS > end_of(d)) { Truncated } else { BadCode };
}

// The 32 bits of `d` from the byte `i`.
function word_at(d: [u8], i: i32): i64 {
  return d[i] as i64 << 24i64 | d[i + 1] as i64 << 16i64 | d[i + 2] as i64 << 8i64 | d[i + 3] as i64;
}

// The run of the codes at the start of the low `have` bits of `word`, and
// the new values of `word`, `have` and `next`. `word` has the bits of the
// data before the byte `next`, and its low `have` bits are the bits that the
// row did not read. The entries of the color of the run start at `base` in
// `table`. A run of -1 tells that no code starts at the bits. A run can be
// longer than `columns`, and the function reads no more codes then.
@inline
function run_of(d: [u8], table: [u16], base: i32, word: i64, have: i32, next: i32, columns: i32): (i32, i64, i32, i32) {
  let run = 0;
  while (run <= columns) {
    if (have < RUN_BITS) {
      word = word << 32i64 | word_at(d, next);
      have += 32;
      next += 4;
    }
    let entry = table[base + ((word >> (have - RUN_BITS) as i64) as i32 & 8191)] as i32;
    if (entry == 0) {
      return (-1, word, have, next);
    }
    have -= entry & 15;
    if (entry < 1024) {
      return (run + (entry >> 4), word, have, next);
    }
    run += (entry >> 4) - 64 << 6;
  }
  return (run, word, have, next);
}

// The one-dimensional row at the bit `start` of `d`, in the array `runs`.
// `last` is the pixel of the last change, or -1 when the row has no change
// at the pixel `a0`. Two changes at one pixel are no change.
function row_1d(d: [u8], table: [u16], own runs: i32[], columns: i32, start: i32): Row {
  let next = (start >> 3) + 4;
  let word = word_at(d, next - 4);
  let have = 32 - (start & 7);
  let n = 0;
  let a0 = 0;
  let last = -1;
  while (a0 < columns) {
    let (run, w, h, x) = run_of(d, table, (n & 1) << RUN_BITS, word, have, next, columns);
    word = w;
    have = h;
    next = x;
    if (run < 0) {
      return bad(runs, next * 8 - have, no_code(d, next * 8 - have));
    }
    a0 += run;
    if (a0 > columns) {
      return bad(runs, next * 8 - have, BadRun);
    }
    if (a0 == last) {
      n -= 1;
      last = -1;
    } else if (a0 < columns) {
      runs = runs.with(n, a0);
      n += 1;
      last = a0;
    }
  }
  return good(d, runs, n, columns, next * 8 - have);
}

// The error of a mode of the kind `kind` that is not a mode of a row. The
// bit `pos` is after its code.
function no_mode(d: [u8], kind: i32, pos: i32): FaxError {
  return if (kind == EXTENSION) { Unsupported } else { no_code(d, pos) };
}

// The two-dimensional row at the bit `start` of `d`, in the array `runs`.
// `before` has the changes of the row before. `word`, `have` and `next` are
// those of `run_of`, and `word` has 32 bits or more at each code of a mode. `top` has the next bit as its sign.
//
// A 1 bit is a vertical code with no shift: the change `at` of `before` is
// a change of the row, and the next change of `before` is the new `at`. The
// loop for such codes reads no table. After each other code, `at` moves in
// steps of 2 to the first change that is to the right of `a0`.
// fern-lint: allow cyclomatic-complexity
function row_2d(d: [u8], modes: [u16], table: [u16], before: [i32], own runs: i32[], columns: i32, start: i32): Row {
  let next = (start >> 3) + 4;
  let word = word_at(d, next - 4);
  let have = 32 - (start & 7);
  let n = 0;
  let a0 = -1;
  let at = 0;
  while (a0 < columns) {
    if (have < 32) {
      word = word << 32i64 | word_at(d, next);
      have += 32;
      next += 4;
    }
    let top = word << (64 - have) as i64;
    if (top < 0i64) {
      let end = have - (top ^ -1i64).leading_zeros();
      while (have > end && a0 < columns) {
        a0 = before[at];
        if (a0 < columns) {
          runs = runs.with(n, a0);
          n += 1;
          at += 1;
        }
        have -= 1;
      }
    } else {
      let entry = modes[(top >> 57i64) as i32] as i32;
      let kind = entry >> 4;
      have -= entry & 15;
      if (kind > EXTENSION) {
        let to = before[at] + kind - VERTICAL;
        if (to <= a0 || to > columns) {
          return bad(runs, next * 8 - have, BadRun);
        }
        if (to < columns) {
          runs = runs.with(n, to);
          n += 1;
        }
        a0 = to;
        at = if (at > 0) { at - 1 } else { 1 };
      } else if (kind == PASS) {
        a0 = before[at + 1];
      } else if (kind == HORIZONTAL) {
        let n0 = n;
        a0 = a0.max(0);
        for k in 0..2 {
          let (run, w, h, x) = run_of(d, table, (n0 + k & 1) << RUN_BITS, word, have, next, columns);
          word = w;
          have = h;
          next = x;
          if (run < 0) {
            return bad(runs, next * 8 - have, no_code(d, next * 8 - have));
          }
          a0 += run;
          if (a0 > columns) {
            return bad(runs, next * 8 - have, BadRun);
          }
          if (a0 < columns) {
            if (n > 0 && runs[n - 1] == a0) {
              n -= 1;
            } else {
              runs = runs.with(n, a0);
              n += 1;
            }
          }
        }
      } else {
        return bad(runs, next * 8 - have, no_mode(d, kind, next * 8 - have));
      }
      while (before[at] <= a0 && before[at] < columns) {
        at += 2;
      }
    }
  }
  return good(d, runs, n, columns, next * 8 - have);
}
```

### The rows

A row of the output is white before the module paints its black runs. `painted` changes each bit of a run, so one function paints the two polarities.

```fern
<<the rows>>=
// `out` with the other color in the pixels `from` to `to` of the row
// whose bytes start at `base`. `ink` is the byte of 8 black pixels.
function painted(own out: u8[], base: i32, from: i32, to: i32, ink: u8): u8[] {
  let first = base + (from >> 3);
  let last = base + (to - 1 >> 3);
  let head = (255 >> (from & 7)) as u8;
  let foot = (255 << 7 - (to - 1 & 7) & 255) as u8;
  if (first == last) {
    return out.with(first, out[first] ^ head & foot);
  }
  out = out.with(first, out[first] ^ head);
  for i in first + 1..last {
    out = out.with(i, ink);
  }
  return out.with(last, out[last] ^ foot);
}

// `out` with the black runs of the changes `runs` in the row whose bytes
// start at `base`.
function with_row(own out: u8[], base: i32, runs: [i32], columns: i32, ink: u8): u8[] {
  let k = 0;
  while (runs[k] < columns) {
    out = painted(out, base, runs[k], runs[k + 1], ink);
    k += 2;
  }
  return out;
}

// `out` with the row of the changes `runs` in the bytes from `base`. The
// function makes each byte from the changes in its 8 pixels, so it is for
// a row with many changes. `paper` is the byte of 8 white pixels, and
// `color` is the byte of 8 pixels of the color at the pixel `stop`.
function with_dense_row(own out: u8[], base: i32, runs: [i32], columns: i32, paper: u8): u8[] {
  let k = 0;
  let color = paper as i32;
  for i in 0..(columns + 7) / 8 {
    let x = color;
    let stop = (i * 8 + 8).min(columns);
    while (runs[k] < stop) {
      x ^= 255 >> (runs[k] & 7);
      color ^= 255;
      k += 1;
    }
    out = out.with(base + i, x as u8);
  }
  if (color == paper as i32 || (columns & 7) == 0) {
    return out;
  }
  let last = base + (columns >> 3);
  return out.with(last, out[last] ^ (255 >> (columns & 7)) as u8);
}

// `out` with space for `bytes` bytes. The new bytes are `paper`.
function grown(own out: u8[], bytes: i32, paper: u8): u8[] {
  if (bytes <= out.len()) {
    return out;
  }
  let size = bytes.max(out.len().min(1073741823) * 2);
  let next = __bytes_into(__alloc_u8(size), 0, out, 0, out.len());
  for i in out.len()..size {
    next = next.with(i, paper);
  }
  return next;
}

// The state of a decode: the rows, their count, the changes of the last
// row, the bit after the codes of that row, and whether the data ended.
struct State { out: u8[], rows: i32, before: i32[], spare: i32[], pos: i32, done: boolean, error: Option[FaxError] }

// The start of the next row of `d` from the bit `pos`: the bit of its
// codes, and whether the row has the codes of the one-dimensional scheme.
// The last value tells that the data ended there.
function row_start(d: [u8], o: Options, pos: i32): (i32, boolean, boolean) {
  let from = if (o.aligned) { pos + 7 & -8 } else { pos };
  let (start, eol) = after_eol(d, from);
  if (start >= end_of(d)) {
    return (start, false, true);
  }
  match (o.scheme) {
    TwoD => {
      return (start, false, eol);
    },
    OneD => {
      return (start, true, eol && bits(d, start, 12) == 1);
    },
    Mixed => {
      let flat = bits(d, start, 1) == 1;
      return (start + 1, flat, eol && flat && bits(d, start + 1, 12) == 1);
    }
  }
}

// `s` after the next row of `d`.
function (own s: State) next(d: [u8], c: Codes, o: Options, limit: i32): State {
  let (pos, flat, done) = row_start(d, o, s.pos);
  if (done) {
    return State { ...s, done: true };
  }
  let width = (o.columns + 7) / 8;
  if (limit - s.rows * width < width) {
    return State { ...s, error: Some(OutputLimit) };
  }
  let r = if (flat) { row_1d(d, c.runs, s.spare, o.columns, pos) } else { row_2d(d, c.modes, c.runs, s.before, s.spare, o.columns, pos) };
  if let Some(e) = r.error {
    return State { ...s, spare: r.runs, error: Some(e) };
  }
  let paper = if (o.black_one) { 0u8 } else { 255u8 };
  let space = grown(s.out, (s.rows + 1) * width, paper);
  let out = if (r.changes > width) { with_dense_row(space, s.rows * width, r.runs, o.columns, paper) } else { with_row(space, s.rows * width, r.runs, o.columns, ~paper) };
  return State { out: out, rows: s.rows + 1, before: r.runs, spare: s.before, pos: r.pos, done: false, error: None };
}

// An array of the changes of a white row of `columns` pixels, with space
// for the changes of each row.
function white(columns: i32): i32[] {
  let runs = __alloc_i32(columns + 4);
  return runs.with(0, columns).with(1, columns).with(2, columns);
}

// decode_with_limit gives the rows that `decode` gives, up to `limit`
// bytes. Output above the limit is the error `OutputLimit`.
pub function decode_with_limit(data: [u8], o: Options, limit: i32): Decoded {
  let width = (o.columns + 7) / 8;
  if (o.columns < 1 || o.columns > MAX_COLUMNS || o.rows < 0 || data.len() > MAX_BYTES) {
    return Decoded { rows: 0, out: [], end: 0, error: Some(BadSize) };
  }
  let c = codes();
  let d = padded(data);
  let s = State { out: [], rows: 0, before: white(o.columns), spare: white(o.columns), pos: 0, done: false, error: None };
  while (!s.done && s.error.is_none() && (o.rows == 0 || s.rows < o.rows)) {
    s = s.next(d, c, o, limit);
  }
  return Decoded { rows: s.rows, out: s.out.truncate(s.rows * width), end: s.pos, error: s.error };
}

// decode gives the rows of the fax data `data` before the first error, and
// the error.
pub function decode(data: [u8], o: Options): Decoded {
  return decode_with_limit(data, o, 2147483647);
}
```

### The encoder

The encoder makes the changes of each row from its bits, 32 pixels at a time. A row and the row before it then give the codes. A pass code is for two changes of the row before that are to the left of the next change of the row. A vertical code is for a change of the row before that is at most 3 pixels away. A horizontal code with two runs is for each other change.

The codes go into `acc`, whose low `have` bits are not in the output. The output gets 4 bytes when `acc` has 32 bits or more. A row of `columns` pixels has at most 6 bits of codes for each pixel, so `columns + 16` bytes are sufficient space for a row.

```fern
<<the encoder>>=
// The end-of-line code, with a 1 bit before its first bit.
const EOL: i32 = 0b1000000000001;

// The most bytes of output before the encoder stops.
const MOST: i32 = 1073741824;

// The `n` bytes of `rows` from the byte `i` as the first bytes of 32 bits.
// The other bits are 0.
function part_at(rows: [u8], i: i32, n: i32): i64 {
  let word = 0i64;
  for j in 0..n {
    word |= rows[i + j] as i64 << (24 - 8 * j) as i64;
  }
  return word;
}

// The changes of the row of `rows` whose bytes start at `base`, in the
// array `runs`, as a decode makes them. A 1 bit is a white pixel. `word`
// has 32 pixels, and `white` is the bit of the pixel before them. `turns`
// has a 1 bit for each pixel that does not have the color of the pixel
// before it.
function changes_of(rows: [u8], base: i32, own runs: i32[], columns: i32): i32[] {
  let width = (columns + 7) / 8;
  let n = 0;
  let white = 1i64;
  let i = 0;
  while (i < width) {
    let word = if (i + 4 <= width) { word_at(rows, base + i) } else { part_at(rows, base + i, width - i) };
    let turns = word ^ (word >> 1i64 | white << 31i64);
    white = word & 1i64;
    while (turns != 0i64) {
      let k = turns.leading_zeros() - 32;
      turns ^= 1i64 << (31 - k) as i64;
      if (i * 8 + k < columns) {
        runs = runs.with(n, i * 8 + k);
        n += 1;
      }
    }
    i += 4;
  }
  return runs.with(n, columns).with(n + 1, columns).with(n + 2, columns);
}

// The output with the code `code`, which has a 1 bit before its first bit:
// the bytes, the count of them, and the new values of `acc` and `have`.
@inline
function put(own out: u8[], at: i32, acc: i64, have: i32, code: i32): (u8[], i32, i64, i32) {
  let width = 31 - code.leading_zeros();
  acc = acc << width as i64 | (code - (1 << width)) as i64;
  have += width;
  if (have < 32) {
    return (out, at, acc, have);
  }
  let word = acc >> (have - 32) as i64;
  let next = out.with(at, (word >> 24i64 & 255i64) as u8).with(at + 1, (word >> 16i64 & 255i64) as u8).with(at + 2, (word >> 8i64 & 255i64) as u8).with(at + 3, (word & 255i64) as u8);
  return (next, at + 4, acc, have - 32);
}

// The output with the codes of a run of `run` pixels. `black` is 1 for a
// black run.
@inline
function put_run(own out: u8[], at: i32, acc: i64, have: i32, run: i32, black: i32): (u8[], i32, i64, i32) {
  while (run >= 2560) {
    let (o, a, c, h) = put(out, at, acc, have, MORE[12]);
    out = o;
    at = a;
    acc = c;
    have = h;
    run -= 2560;
  }
  if (run >= 64) {
    let more = if (run >= 1792) { MORE[(run >> 6) - 28] } else if (black == 1) { BLACK_MORE[(run >> 6) - 1] } else { WHITE_MORE[(run >> 6) - 1] };
    let (o, a, c, h) = put(out, at, acc, have, more);
    out = o;
    at = a;
    acc = c;
    have = h;
  }
  return put(out, at, acc, have, if (black == 1) { BLACK_END[run & 63] } else { WHITE_END[run & 63] });
}

// The index in `MODES` of the mode for the change `a1` of a row. `b1` and
// `b2` are the next two changes of the row before.
function mode_of(a1: i32, b1: i32, b2: i32): i32 {
  let near = a1 - b1;
  return if (b2 < a1) { 0 } else if (near >= -3 && near <= 3) { 6 + near } else { 1 };
}

// The output with the codes of the row with the changes `row`. `before`
// has the changes of the row before. `k` is the index of the next change
// of `row`, and `a0` and `at` are those of a decode.
function with_codes(own out: u8[], at0: i32, acc0: i64, have0: i32, row: [i32], before: [i32], columns: i32): (u8[], i32, i64, i32) {
  let at = at0;
  let acc = acc0;
  let have = have0;
  let a0 = -1;
  let k = 0;
  let b = 0;
  while (a0 < columns) {
    let mode = mode_of(row[k], before[b], before[b + 1]);
    let (o, a, c, h) = put(out, at, acc, have, MODES[mode]);
    out = o;
    at = a;
    acc = c;
    have = h;
    if (mode == 0) {
      a0 = before[b + 1];
    } else if (mode > 1) {
      a0 = row[k];
      k += 1;
      b = if (b > 0) { b - 1 } else { 1 };
    } else {
      let from = a0.max(0);
      for j in 0..2 {
        let (o2, a2, c2, h2) = put_run(out, at, acc, have, row[k + j] - from, k + j & 1);
        out = o2;
        at = a2;
        acc = c2;
        have = h2;
        from = row[k + j];
      }
      a0 = from;
      k += 2;
    }
    while (before[b] <= a0 && before[b] < columns) {
      b += 2;
    }
  }
  return (out, at, acc, have);
}

// The output with two end-of-line codes, and with the bits of `acc` that
// are not in it. The last byte has 0 bits after the codes.
function ended(own out: u8[], at0: i32, acc0: i64, have0: i32): u8[] {
  let (o, a, c, h) = put(grown(out, at0 + 16, 0u8), at0, acc0, have0, EOL);
  let (next, at, acc, have) = put(o, a, c, h, EOL);
  let word = acc << (32 - have) as i64;
  let bytes = (have + 7) / 8;
  for j in 0..bytes {
    next = next.with(at + j, (word >> (24 - 8 * j) as i64 & 255i64) as u8);
  }
  return next.truncate(at + bytes);
}

// encode_group4 gives the fax data of `rows` in the scheme of Group 4. A
// row has `columns` pixels, and a 1 bit is a white pixel.
pub function encode_group4(rows: [u8], columns: i32): Result[u8[], FaxError] {
  let width = (columns + 7) / 8;
  if (columns < 1 || columns > MAX_COLUMNS || rows.len() % width != 0) {
    return Err(BadSize);
  }
  let out: u8[] = [];
  let at = 0;
  let acc = 0i64;
  let have = 0;
  let row = white(columns);
  let before = white(columns);
  for y in 0..rows.len() / width {
    if (at > MOST) {
      return Err(OutputLimit);
    }
    row = changes_of(rows, y * width, row, columns);
    let (o, a, c, h) = with_codes(grown(out, at + columns + 16, 0u8), at, acc, have, row, before, columns);
    out = o;
    at = a;
    acc = c;
    have = h;
    let last = before;
    before = row;
    row = last;
  }
  return Ok(ended(out, at, acc, have));
}
```

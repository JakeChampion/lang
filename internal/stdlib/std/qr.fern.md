# QR code encoder and decoder

This module encodes a message as a QR code symbol and reads a message from the modules of a symbol, as ISO/IEC 18004 specifies. It has versions 1 to 40, the four error correction levels, and the numeric, alphanumeric, byte and kanji modes. It also has ECI, the two FNC1 modes and structured append. It does not find a symbol in a picture, and it does not have Micro QR codes.

## Model

`encode(data, ecc)` gives the smallest symbol that holds `data` in byte mode at the level `ecc`, with the mask that has the lowest penalty. `encode_with` sets the range of versions and can set the mask.

A `Message` is a sequence of segments with two headers. A `Segment` has a mode, an ECI assignment and bytes. `segment(mode, bytes)` makes a segment with no assignment, and `plain(segments)` makes a message with no header. `encode_message` encodes a message, and the caller selects the mode of each segment.

A `Code` holds the version, the level, the mask and the size of the symbol in modules. `modules` holds the modules row by row, and true is a dark module. `dark(x, y)` reads one module. A module outside the symbol is light, so a caller can read the quiet zone with the same function.

`decode(size, modules)` reads a symbol that a caller sampled from a picture, one boolean for each module. `read()` does the same for a `Code`. A `Reading` holds the message, the version, the level and the mask. It also holds the number of codewords that the reader corrected, and it tells if the symbol was in a mirror.

`text(border, invert)` draws the symbol with Unicode half blocks. Each character shows two rows of modules.

`capacity(version, ecc)` gives the greatest number of bytes that a version holds at a level in byte mode.

## Contracts

- A version is in 1 to 40. A mask is in 0 to 7, or -1, which selects the mask with the lowest penalty.
- When no permitted version holds the message, the encoder gives `TooLong` with the number of bytes in the segments.
- The penalty rules are the four rules of ISO/IEC 18004, section 7.8.3. For the finder-like pattern, a module outside the symbol is light. When two masks have the same penalty, the lower mask wins.
- The level is the level that the caller gives. The encoder does not raise the level when the symbol has space for a higher level.
- `text` does not draw the quiet zone unless `border` is more than 0. A scanner needs a quiet zone of four modules.

The bytes of a segment must fit its mode, or the encoder gives `BadSegment` with the index of the segment.

- Numeric mode takes the ASCII digits.
- Alphanumeric mode takes the digits, the capital letters and the nine marks `space $ % * + - . / :`.
- Kanji mode takes two bytes for each character, which are a Shift JIS code in 0x8140 to 0x9FFC or in 0xE040 to 0xEBBF.
- An ECI assignment is in 0 to 999999, or -1 for none. This module does not change the bytes to or from the character set that the assignment names.
- In an FNC1 mode, alphanumeric mode also takes the byte 0x1D (GS), but not before `%` and not before a second GS.

The reader has these contracts.

- The side of the symbol gives the version, so `size` must be `4v + 17` and `modules` must have `size * size` items. If not, `decode` gives `BadSize`.
- The reader corrects each block up to half of its error correction codewords. A block with more errors gives `Damaged`.
- When no format information is within three errors of a valid codeword, `decode` gives `NoFormat`.
- A data stream that is not valid gives `BadData`. Hanzi mode, which is not in ISO/IEC 18004, also gives `BadData`.
- The reader gives the segments as the symbol has them. It does not join segments, and it does not join the symbols of a structured append sequence.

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

The reader gives back the segments of a message.

```fern test name=std-qr-read-example
import "std/qr";
import "std/utf8";

function main(): i32 {
  let ticket = qr.plain([qr.segment(qr.Mode.Alphanumeric, "FERN-".as_bytes()), qr.segment(qr.Mode.Numeric, "20885".as_bytes())]);
  let Ok(code) = qr.encode_message(ticket, qr.Ecc.Quartile, 1, 40, -1) else { return 1; };
  // Numeric mode and alphanumeric mode need less space than byte mode.
  if (code.version != 1) { return 2; }
  let Ok(reading) = code.read() else { return 3; };
  if (reading.message.segments.len() != 2 || reading.corrected != 0) { return 4; }
  if (utf8.from_bytes_lossy(reading.message.bytes()) != "FERN-20885") { return 5; }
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

<<decode>>

<<correction>>

<<data stream>>

<<rendering>>
```

### Introduction

```fern
<<introduction>>=
// Encode a message as a QR code symbol (ISO/IEC 18004), and read a
// message from the modules of a symbol.
```

### Dependencies

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/i32";
import "std/option";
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

// The four modes of the data. A mode sets the characters that a segment can
// hold and the bits that each character takes.
pub enum Mode { Numeric, Alphanumeric, Byte, Kanji }

// A run of the data in one mode. `bytes` holds ASCII digits in numeric mode,
// and ASCII characters of the 45 that ISO/IEC 18004 permits in alphanumeric
// mode. In kanji mode it holds the Shift JIS code of each character, in two
// bytes. `eci` is the number of the ECI assignment for the bytes, or -1 when
// the symbol gives none.
pub struct Segment { mode: Mode, eci: i32, bytes: u8[] }

// The FNC1 mode of a symbol. `Gs1` is FNC1 in the first position, for GS1
// data. `Application` is FNC1 in the second position, with its application
// indicator of 8 bits.
pub enum Fnc1 { Off, Gs1, Application(i32) }

// The place of a symbol in a structured append sequence of `total` symbols,
// from 1 to 16. `index` counts from 0. `parity` is the XOR of each byte of
// the data of the sequence.
pub struct Append { index: i32, total: i32, parity: i32 }

// The data of a symbol.
pub struct Message { segments: Segment[], fnc1: Fnc1, append: Option[Append] }

pub enum QrError {
  // No permitted version holds the data. The payload is the length of the data.
  TooLong(i32),
  // A version is not in 1 to 40, or the smallest version is more than the largest.
  BadVersion(i32),
  // The mask is not in -1 to 7.
  BadMask(i32),
  // The bytes of the segment with this index do not fit its mode, or its
  // ECI assignment is not in -1 to 999999.
  BadSegment(i32),
  // The structured append header or the application indicator is out of range.
  BadHeader,
  // The side of the symbol is not 21 to 177 modules in steps of 4, or the
  // number of modules is not the square of the side.
  BadSize(i32),
  // The two copies of the format information have more than three errors each.
  NoFormat,
  // A block has more errors than its error correction codewords correct.
  Damaged,
  // The data bit stream has a mode or a value that ISO/IEC 18004 does not permit.
  BadData,
}

// What `decode` reads from a symbol. `corrected` is the number of
// codewords that the error correction changed. `mirrored` is true when the
// symbol has its rows and its columns exchanged.
pub struct Reading { version: i32, ecc: Ecc, mask: i32, message: Message, corrected: i32, mirrored: boolean }

impl error.Error for QrError {}

impl cmp.Display for QrError {}

pub function (e: QrError) message(): string {
  return match (e) {
    TooLong(n) => "qr: no permitted version holds " + n.to_string() + " bytes",
    BadVersion(v) => "qr: version " + v.to_string() + " is not permitted",
    BadMask(m) => "qr: mask " + m.to_string() + " is not in -1 to 7",
    BadSegment(k) => "qr: segment " + k.to_string() + " does not fit its mode",
    BadHeader => "qr: the structured append header or the application indicator is out of range",
    BadSize(n) => "qr: a symbol cannot have a side of " + n.to_string() + " modules",
    NoFormat => "qr: the format information is not readable",
    Damaged => "qr: the symbol has more errors than its level corrects",
    BadData => "qr: the data of the symbol is not valid",
  };
}

pub function (e: QrError) to_string(): string {
  return e.message();
}

// A segment in `mode` with no ECI assignment.
pub function segment(mode: Mode, bytes: [u8]): Segment {
  let copy: u8[] = [];
  for b in bytes {
    copy = copy.append(b);
  }
  return Segment { mode: mode, eci: -1, bytes: copy };
}

// A message of `segments` with no FNC1 mode and no structured append.
pub function plain(segments: Segment[]): Message {
  return Message { segments: segments, fnc1: Off, append: None };
}

// The bytes of each segment of the message, in sequence.
pub function (m: Message) bytes(): u8[] {
  let out: u8[] = [];
  for s in m.segments {
    out = out.concat(s.bytes);
  }
  return out;
}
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

// The bits of the character count of each mode, for versions 1 to 9, 10 to
// 26 and 27 to 40 (table 3).
const COUNT_BITS: i32[] = [10, 12, 14, 9, 11, 13, 8, 16, 16, 8, 10, 12];

function mode_row(mode: Mode): i32 {
  return match (mode) { Numeric => 0, Alphanumeric => 1, Byte => 2, Kanji => 3 };
}

// The bits of the character count of `mode` in version `v`.
function count_bits(mode: Mode, v: i32): i32 {
  let class = if (v < 10) { 0 } else if (v < 27) { 1 } else { 2 };
  return COUNT_BITS[mode_row(mode) * 3 + class];
}

// The greatest number of bytes that `version` holds at the level `ecc`, in
// one segment in byte mode.
pub function capacity(version: i32, ecc: Ecc): i32 {
  return (data_codewords(version, level_row(ecc)) * 8 - 4 - count_bits(Byte, version)) / 8;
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
  return encode_message(plain([segment(Byte, data)]), ecc, min_version, max_version, mask);
}

// The error for a range of versions or a mask that is not permitted.
function bad_range(min_version: i32, max_version: i32, mask: i32): Option[QrError] {
  if (min_version < 1 || min_version > 40) {
    return Some(BadVersion(min_version));
  }
  if (max_version < min_version || max_version > 40) {
    return Some(BadVersion(max_version));
  }
  if (mask < -1 || mask > 7) {
    return Some(BadMask(mask));
  }
  return None;
}

// The smallest symbol from `min_version` to `max_version` that holds the
// message at the level `ecc`. A `mask` of -1 selects the mask with the
// lowest penalty.
pub function encode_message(m: Message, ecc: Ecc, min_version: i32, max_version: i32, mask: i32): Result[Code, QrError] {
  if let Some(e) = bad_range(min_version, max_version, mask) {
    return Err(e);
  }
  if (!header_fits(m)) {
    return Err(BadHeader);
  }
  let all = units_of(m)?;
  let e = level_row(ecc);
  let v = min_version;
  while (!holds(m, all, v, e)) {
    if (v == max_version) {
      return Err(TooLong(m.bytes().len()));
    }
    v += 1;
  }
  let size = v * 4 + 17;
  let grid = place(function_patterns(v, size), size, interleave(message_codewords(m, all, v, e), v, e));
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

The data bit stream starts with the headers of the message: the structured append header, then the FNC1 mode. Each segment follows as its mode indicator, its character count and its characters. A segment with an ECI assignment that is not the assignment in effect gets an ECI header first. A segment with no assignment writes no ECI header, so the assignment of the segment before it stays in effect.

Numeric mode writes three digits in 10 bits. Alphanumeric mode writes two characters in 11 bits. Kanji mode writes each character in 13 bits. A terminator of up to four zero bits and zero bits to the next byte boundary come after the last segment. The pad codewords `0xEC` and `0x11` fill the space that is left.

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

// A bit stream in `data`, with `at` bits written.
struct Bits { data: u8[], at: i32 }

function push(own b: Bits, value: i32, len: i32): Bits {
  let at = b.at;
  return Bits { data: put_bits(b.data, at, value, len), at: at + len };
}

// The nine characters of alphanumeric mode after the digits and the
// letters, in the sequence of their values from 36: space and `$%*+-./:`.
const ALNUM_MARKS: i32[] = [32, 36, 37, 42, 43, 45, 46, 47, 58];

// The value of a character in alphanumeric mode, or -1.
function alnum_value(b: u8): i32 {
  let c = b as i32;
  if (c >= 48 && c <= 57) {
    return c - 48;
  }
  if (c >= 65 && c <= 90) {
    return c - 55;
  }
  for i in 0..9 {
    if (ALNUM_MARKS[i] == c) {
      return 36 + i;
    }
  }
  return -1;
}

function digit_units(bytes: u8[]): Option[i32[]] {
  let out = __alloc_i32(bytes.len());
  for i in 0..bytes.len() {
    let d = bytes[i] as i32 - 48;
    if (d < 0 || d > 9) {
      return None;
    }
    out = out.with(i, d);
  }
  return Some(out);
}

// In an FNC1 mode, alphanumeric mode writes `%` as `%%`, and writes the
// byte 0x1D (GS) as `%`. A reader takes `%%` first, so a GS before a `%`
// or before a second GS has no encoding.
function alnum_units(bytes: u8[], fnc1: boolean): Option[i32[]] {
  let out: i32[] = [];
  let after_gs = false;
  for b in bytes {
    let gs = fnc1 && b == 29 as u8;
    let v = if (gs) { 38 } else { alnum_value(b) };
    if (v < 0 || after_gs && v == 38) {
      return None;
    }
    out = out.append(v);
    if (fnc1 && b == 37 as u8) {
      out = out.append(38);
    }
    after_gs = gs;
  }
  return Some(out);
}

function byte_units(bytes: u8[]): i32[] {
  let out = __alloc_i32(bytes.len());
  for i in 0..bytes.len() {
    out = out.with(i, bytes[i] as i32);
  }
  return out;
}

// The 13-bit value of each Shift JIS code from 0x8140 to 0x9FFC and from
// 0xE040 to 0xEBBF. The low byte of a code is 0x40 or more.
function kanji_units(bytes: u8[]): Option[i32[]] {
  if (bytes.len() % 2 != 0) {
    return None;
  }
  let out = __alloc_i32(bytes.len() / 2);
  for i in 0..bytes.len() / 2 {
    let c = bytes[i * 2] as i32 << 8 | bytes[i * 2 + 1] as i32;
    let base = if (c >= 0x8140 && c <= 0x9ffc) { 0x8140 } else if (c >= 0xe040 && c <= 0xebbf) { 0xc140 } else { 0x10000 };
    let rest = c - base;
    if (rest < 0 || (rest & 255) >= 192) {
      return None;
    }
    out = out.with(i, (rest >> 8) * 192 + (rest & 255));
  }
  return Some(out);
}

// The values that a segment writes, one for each character, or None when
// its bytes do not fit its mode.
function units(s: Segment, fnc1: boolean): Option[i32[]] {
  return match (s.mode) {
    Numeric => digit_units(s.bytes),
    Alphanumeric => alnum_units(s.bytes, fnc1),
    Byte => Some(byte_units(s.bytes)),
    Kanji => kanji_units(s.bytes),
  };
}

function fnc1_on(f: Fnc1): boolean {
  return match (f) {
    Off => false,
    _ => true,
  };
}

// The values of each segment of the message.
function units_of(m: Message): Result[i32[][], QrError] {
  let fnc1 = fnc1_on(m.fnc1);
  let all: i32[][] = [];
  for k in 0..m.segments.len() {
    let s = m.segments[k];
    if (s.eci < -1 || s.eci > 999999) {
      return Err(BadSegment(k));
    }
    let Some(u) = units(s, fnc1) else {
      return Err(BadSegment(k));
    };
    all = all.append(u);
  }
  return Ok(all);
}

function header_fits(m: Message): boolean {
  if let Application(n) = m.fnc1 {
    if (n < 0 || n > 255) {
      return false;
    }
  }
  if let Some(a) = m.append {
    return a.total >= 1 && a.total <= 16 && a.index >= 0 && a.index < a.total && a.parity >= 0 && a.parity <= 255;
  }
  return true;
}

// The bits of the last one or two digits of a numeric segment.
const DIGIT_TAIL: i32[] = [0, 4, 7];

// The bits of `n` characters of `mode`.
function data_bits(mode: Mode, n: i32): i32 {
  return match (mode) {
    Numeric => n / 3 * 10 + DIGIT_TAIL[n % 3],
    Alphanumeric => n / 2 * 11 + n % 2 * 6,
    Byte => n * 8,
    Kanji => n * 13,
  };
}

// The bits of an ECI assignment number: one, two or three bytes.
function eci_bits(n: i32): i32 {
  return if (n < 128) { 8 } else if (n < 16384) { 16 } else { 24 };
}

// True when version `v` at the level in row `e` holds the message. `all`
// has the values of each segment.
function holds(m: Message, all: i32[][], v: i32, e: i32): boolean {
  let bits = match (m.fnc1) {
    Off => 0,
    Gs1 => 4,
    Application(_) => 12,
  };
  if (m.append.is_some()) {
    bits += 20;
  }
  let eci = -1;
  for k in 0..all.len() {
    let s = m.segments[k];
    let n = all[k].len();
    let width = count_bits(s.mode, v);
    if (n >= 1 << width) {
      return false;
    }
    if (s.eci >= 0 && s.eci != eci) {
      bits += 4 + eci_bits(s.eci);
      eci = s.eci;
    }
    bits += 4 + width + data_bits(s.mode, n);
  }
  return bits <= data_codewords(v, e) * 8;
}

function write_header(own b: Bits, m: Message): Bits {
  if let Some(a) = m.append {
    b = push(push(push(push(b, 3, 4), a.index, 4), a.total - 1, 4), a.parity, 8);
  }
  return match (m.fnc1) {
    Off => b,
    Gs1 => push(b, 5, 4),
    Application(n) => push(push(b, 9, 4), n, 8),
  };
}

// The first bits of the designator give its length: `0`, `10` or `110`.
function write_eci(own b: Bits, n: i32): Bits {
  let len = eci_bits(n);
  // The bits at the top of the designator give its length.
  let top = if (len == 8) { 0 } else if (len == 16) { 0x8000 } else { 0xc00000 };
  return push(push(b, 7, 4), top | n, len);
}

function write_digits(own b: Bits, u: i32[]): Bits {
  let i = 0;
  while (i + 3 <= u.len()) {
    b = push(b, u[i] * 100 + u[i + 1] * 10 + u[i + 2], 10);
    i += 3;
  }
  if (u.len() - i == 2) {
    return push(b, u[i] * 10 + u[i + 1], 7);
  }
  if (u.len() - i == 1) {
    return push(b, u[i], 4);
  }
  return b;
}

function write_pairs(own b: Bits, u: i32[]): Bits {
  let i = 0;
  while (i + 2 <= u.len()) {
    b = push(b, u[i] * 45 + u[i + 1], 11);
    i += 2;
  }
  if (i < u.len()) {
    return push(b, u[i], 6);
  }
  return b;
}

function write_each(own b: Bits, u: i32[], len: i32): Bits {
  for x in u {
    b = push(b, x, len);
  }
  return b;
}

function write_units(own b: Bits, mode: Mode, u: i32[]): Bits {
  return match (mode) {
    Numeric => write_digits(b, u),
    Alphanumeric => write_pairs(b, u),
    Byte => write_each(b, u, 8),
    Kanji => write_each(b, u, 13),
  };
}

// The data codewords of the message in version `v` at the level in row
// `e`. `all` has the values of each segment.
function message_codewords(m: Message, all: i32[][], v: i32, e: i32): u8[] {
  let total = data_codewords(v, e);
  let b = write_header(Bits { data: __alloc_u8(total), at: 0 }, m);
  let eci = -1;
  for k in 0..all.len() {
    let s = m.segments[k];
    if (s.eci >= 0 && s.eci != eci) {
      b = write_eci(b, s.eci);
      eci = s.eci;
    }
    b = push(push(b, 1 << mode_row(s.mode), 4), all[k].len(), count_bits(s.mode, v));
    b = write_units(b, s.mode, all[k]);
  }
  let k = ((b.at + 4 + 7) / 8).min(total);
  let out = b.data;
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

// `x` divided by `y`, which is not 0.
function (f: Field) div(x: i32, y: i32): i32 {
  if (x == 0) {
    return 0;
  }
  return f.exp[f.log[x] + 255 - f.log[y]];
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

// The blocks of a version at a level: the number of blocks, the number of
// short blocks, the data codewords of a short block, and the error
// correction codewords of each block.
struct Layout { blocks: i32, short: i32, short_len: i32, ecc_len: i32 }

function layout(v: i32, e: i32): Layout {
  let k = e * 40 + v - 1;
  let raw = raw_modules(v) / 8;
  return Layout { blocks: BLOCKS[k], short: BLOCKS[k] - raw % BLOCKS[k], short_len: raw / BLOCKS[k] - ECC_PER_BLOCK[k], ecc_len: ECC_PER_BLOCK[k] };
}

// The data codewords of block `b`.
function (l: Layout) len(b: i32): i32 {
  return if (b < l.short) { l.short_len } else { l.short_len + 1 };
}

// The place in the symbol of data codeword `i` of block `b`.
function (l: Layout) data_at(b: i32, i: i32): i32 {
  return if (i < l.short_len) { i * l.blocks + b } else { l.short_len * l.blocks + b - l.short };
}

// The place in the symbol of error correction codeword `j` of block `b`,
// in a symbol with `data` data codewords.
function (l: Layout) ecc_at(data: i32, b: i32, j: i32): i32 {
  return data + j * l.blocks + b;
}

// All the codewords of version `v` at the level in row `e`, in the order of the symbol.
function interleave(data: u8[], v: i32, e: i32): u8[] {
  let l = layout(v, e);
  let f = field();
  let g = generator(f, l.ecc_len);
  let out = __alloc_u8(raw_modules(v) / 8);
  let start = 0;
  for b in 0..l.blocks {
    let len = l.len(b);
    for i in 0..len {
      out = out.with(l.data_at(b, i), data[start + i]);
    }
    let r = remainder(f, data, start, len, g);
    for j in 0..l.ecc_len {
      out = out.with(l.ecc_at(data.len(), b, j), r[j] as u8);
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

// The column and the row of bit `i` of the format information, in the
// copy at the top left finder pattern.
function format_near(i: i32): (i32, i32) {
  if (i < 6) {
    return (8, i);
  }
  if (i < 8) {
    return (8, i + 1);
  }
  if (i == 8) {
    return (7, 8);
  }
  return (14 - i, 8);
}

// The column and the row of bit `i` of the format information, in the
// copy that the other two finder patterns share.
function format_far(size: i32, i: i32): (i32, i32) {
  if (i < 8) {
    return (size - 1 - i, 8);
  }
  return (8, size - 15 + i);
}

// The two copies of the format information, and the dark module.
function draw_format(own g: u8[], size: i32, bits: i32): u8[] {
  for i in 0..15 {
    let (x, y) = format_near(i);
    g = fix(g, size, x, y, bit(bits, i));
    let (fx, fy) = format_far(size, i);
    g = fix(g, size, fx, fy, bit(bits, i));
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
// The index in the grid of the module of each bit of the codewords, in
// the sequence of the bits. `g` has the function patterns.
function data_places(g: u8[], size: i32): i32[] {
  let out = __alloc_i32(raw_modules((size - 17) / 4));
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
        if ((g[at] & 2) == 0) {
          out = out.with(i, at);
          i += 1;
        }
      }
    }
    right -= 2;
  }
  return out;
}

function place(own g: u8[], size: i32, words: u8[]): u8[] {
  let places = data_places(g, size);
  for i in 0..words.len() * 8 {
    if ((words[i >> 3] >> 7 - (i & 7) & 1) != 0) {
      g = g.with(places[i], 1 as u8);
    }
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

### Decode

`decode` reads a symbol from its modules. The side of the symbol gives the version. The format information gives the level and the mask. It has two copies, and each copy is a codeword of a BCH (15, 5) code. The reader takes the valid codeword that is nearest to a copy, with three errors at most.

The reader then takes the mask off the modules that hold codewords, and reads the codewords in the sequence of the placement. When the symbol does not decode, the reader tries the symbol with its rows and its columns exchanged, which is the symbol in a mirror.

```fern
<<decode>>=
// The data of the symbol of `size` by `size` modules. `modules` holds the
// modules row by row, and true is a dark module.
pub function decode(size: i32, modules: [boolean]): Result[Reading, QrError] {
  if (size < 21 || size > 177 || (size - 17) % 4 != 0 || modules.len() != size * size) {
    return Err(BadSize(size));
  }
  match (read_symbol(size, copy(size, modules, false), false)) {
    Ok(r) => {
      return Ok(r);
    },
    Err(e) => {
      if let Ok(r) = read_symbol(size, copy(size, modules, true), true) {
        return Ok(r);
      }
      return Err(e);
    }
  }
}

// The modules of the symbol. With `turned`, the rows and the columns are
// exchanged.
function copy(size: i32, modules: [boolean], turned: boolean): boolean[] {
  let out = __alloc_bool(size * size);
  for y in 0..size {
    for x in 0..size {
      if (modules[y * size + x]) {
        out = out.with(if (turned) { x * size + y } else { y * size + x }, true);
      }
    }
  }
  return out;
}

// The data of the symbol.
pub function (c: Code) read(): Result[Reading, QrError] {
  return decode(c.size, c.modules);
}

function read_symbol(size: i32, m: boolean[], mirrored: boolean): Result[Reading, QrError] {
  let v = (size - 17) / 4;
  let Some(format) = read_format(size, m) else {
    return Err(NoFormat);
  };
  let e = format >> 3;
  let mask = format & 7;
  let words = read_codewords(function_patterns(v, size), size, m, mask);
  let (data, corrected) = correct(words, v, e)?;
  let message = parse(data, v)?;
  return Ok(Reading { version: v, ecc: level_of(e), mask: mask, message: message, corrected: corrected, mirrored: mirrored });
}

function level_of(e: i32): Ecc {
  return match (e) {
    0 => Low,
    1 => Medium,
    2 => Quartile,
    _ => High,
  };
}

// The row of the level times 8, plus the mask, of the valid format
// information that is nearest to `raw`, and the number of bits that are
// different.
function nearest_format(raw: i32): (i32, i32) {
  let best = 0;
  let least = 16;
  for k in 0..32 {
    let d = (format_bits(k >> 3, k & 7) ^ raw).count_ones();
    if (d < least) {
      best = k;
      least = d;
    }
  }
  return (best, least);
}

// The row of the level times 8, plus the mask, from the copy of the format
// information with the fewest errors. None when each copy has more than
// three errors.
function read_format(size: i32, m: boolean[]): Option[i32] {
  let near = 0;
  let far = 0;
  for i in 0..15 {
    let (x, y) = format_near(i);
    if (m[y * size + x]) {
      near |= 1 << i;
    }
    let (fx, fy) = format_far(size, i);
    if (m[fy * size + fx]) {
      far |= 1 << i;
    }
  }
  let (a, da) = nearest_format(near);
  let (b, db) = nearest_format(far);
  if (da.min(db) > 3) {
    return None;
  }
  return Some(if (da <= db) { a } else { b });
}

// The codewords of the symbol, in the sequence of the placement, with the
// mask off. `g` has the function patterns.
function read_codewords(g: u8[], size: i32, m: boolean[], mask: i32): u8[] {
  let places = data_places(g, size);
  let out = __alloc_u8(places.len() / 8);
  for i in 0..out.len() * 8 {
    let at = places[i];
    if (m[at] != mask_hit(mask, at % size, at / size)) {
      out = out.with(i >> 3, out[i >> 3] | (128 >> (i & 7)) as u8);
    }
  }
  return out;
}
```

### Correction

The reader puts the codewords back in their blocks and corrects each block. A block with `n` error correction codewords has `n` syndromes. They are the values of the block at the powers 0 to `n - 1` of the generator. When each syndrome is 0, the block has no error.

The Berlekamp-Massey algorithm gives the error locator polynomial from the syndromes. The roots of that polynomial give the places of the errors, and the Forney algorithm gives the value of each error. A block with more than `n / 2` errors does not decode: its locator has too many roots, or has a root that is not a place in the block.

```fern
<<correction>>=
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

// The syndromes of the block `c`, which has its highest power first.
function syndromes(f: Field, c: i32[], n: i32): i32[] {
  let s = __alloc_i32(n);
  for j in 0..n {
    let acc = 0;
    for i in 0..c.len() {
      acc = f.mul(acc, f.exp[j]) ^ c[i];
    }
    s = s.with(j, acc);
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

// The block `c` with its errors corrected, and the number of errors. `c`
// has its highest power first, and its last `n` codewords are the error
// correction codewords. None when the block has more than `n / 2` errors.
function repair(f: Field, c: i32[], n: i32): Option[(i32[], i32)] {
  let s = syndromes(f, c, n);
  if (all_zero(s)) {
    return Some((c, 0));
  }
  let (lambda, degree) = locator(f, s);
  if (degree * 2 > n) {
    return None;
  }
  let omega = __alloc_i32(n);
  for i in 0..n {
    let acc = 0;
    for j in 0..(i + 1).min(degree + 1) {
      acc ^= f.mul(lambda[j], s[i - j]);
    }
    omega = omega.with(i, acc);
  }
  let out = c.clone();
  let found = 0;
  for power in 0..c.len() {
    let inverse = f.exp[(255 - power) % 255];
    if (f.eval(lambda, degree + 1, inverse) == 0) {
      let below = f.slope(lambda, degree, inverse);
      if (below == 0) {
        return None;
      }
      let at = c.len() - 1 - power;
      out = out.with(at, out[at] ^ f.mul(f.exp[power], f.div(f.eval(omega, n, inverse), below)));
      found += 1;
    }
  }
  if (found != degree) {
    return None;
  }
  return Some((out, degree));
}

// The data codewords of the symbol, with each block corrected, and the
// number of codewords that the correction changed.
function correct(words: u8[], v: i32, e: i32): Result[(u8[], i32), QrError] {
  let l = layout(v, e);
  let total = words.len() - l.ecc_len * l.blocks;
  let f = field();
  let out = __alloc_u8(total);
  let changed = 0;
  let start = 0;
  for b in 0..l.blocks {
    let len = l.len(b);
    let block = __alloc_i32(len + l.ecc_len);
    for i in 0..len {
      block = block.with(i, words[l.data_at(b, i)] as i32);
    }
    for j in 0..l.ecc_len {
      block = block.with(len + j, words[l.ecc_at(total, b, j)] as i32);
    }
    let Some((good, errors)) = repair(f, block, l.ecc_len) else {
      return Err(Damaged);
    };
    for i in 0..len {
      out = out.with(start + i, good[i] as u8);
    }
    changed += errors;
    start += len;
  }
  return Ok((out, changed));
}
```

### Data stream

The reader takes the mode indicators from the data bit stream until the terminator or the end of the data. The pad codewords after the terminator are not data. A mode indicator that this module does not know gives `BadData`. So does a value that its mode does not permit, such as a group of three digits above 999.

In an FNC1 mode, alphanumeric mode gives `%%` as `%`, and gives a `%` that is alone as the byte 0x1D (GS). The reader takes `%%` first.

```fern
<<data stream>>=
// The `len` bits at bit `at` of `data`, most significant bit first.
function take(data: u8[], at: i32, len: i32): i32 {
  let v = 0;
  for i in 0..len {
    let p = at + i;
    v = v << 1 | (data[p >> 3] >> 7 - (p & 7) & 1) as i32;
  }
  return v;
}

// The state of the reader: the bit after the last one that it read, the
// ECI assignment in effect, and the parts of the message so far.
struct Stream { at: i32, end: i32, eci: i32, fnc1: Fnc1, append: Option[Append], segments: Segment[] }

function parse(data: u8[], v: i32): Result[Message, QrError] {
  let s = Stream { at: 0, end: data.len() * 8, eci: -1, fnc1: Off, append: None, segments: [] };
  while (s.end - s.at >= 4) {
    let mode = take(data, s.at, 4);
    if (mode == 0) {
      break;
    }
    let Some(next) = read_part(Stream { ...s, at: s.at + 4 }, data, mode, v) else {
      return Err(BadData);
    };
    s = next;
  }
  return Ok(Message { segments: s.segments, fnc1: s.fnc1, append: s.append });
}

// The stream after the part with the mode indicator `mode`.
function read_part(own s: Stream, data: u8[], mode: i32, v: i32): Option[Stream] {
  return match (mode) {
    1 => read_segment(s, data, Numeric, v),
    2 => read_segment(s, data, Alphanumeric, v),
    4 => read_segment(s, data, Byte, v),
    8 => read_segment(s, data, Kanji, v),
    3 => read_append(s, data),
    5 => Some(Stream { ...s, fnc1: Gs1 }),
    7 => read_eci(s, data),
    9 => read_application(s, data),
    _ => None,
  };
}

function read_append(own s: Stream, data: u8[]): Option[Stream] {
  if (s.end - s.at < 16) {
    return None;
  }
  let a = Append { index: take(data, s.at, 4), total: take(data, s.at + 4, 4) + 1, parity: take(data, s.at + 8, 8) };
  return Some(Stream { ...s, at: s.at + 16, append: Some(a) });
}

function read_application(own s: Stream, data: u8[]): Option[Stream] {
  if (s.end - s.at < 8) {
    return None;
  }
  return Some(Stream { ...s, at: s.at + 8, fnc1: Application(take(data, s.at, 8)) });
}

function read_eci(own s: Stream, data: u8[]): Option[Stream] {
  if (s.end - s.at < 8) {
    return None;
  }
  let first = take(data, s.at, 8);
  let len = if (first < 128) { 8 } else if (first < 192) { 16 } else if (first < 224) { 24 } else { 0 };
  if (len == 0 || s.end - s.at < len) {
    return None;
  }
  // The bits of the length are at the top of the designator.
  let n = take(data, s.at, len) & (1 << len - len / 8) - 1;
  return Some(Stream { ...s, at: s.at + len, eci: n });
}

function read_segment(own s: Stream, data: u8[], mode: Mode, v: i32): Option[Stream] {
  let width = count_bits(mode, v);
  if (s.end - s.at < width) {
    return None;
  }
  let n = take(data, s.at, width);
  let at = s.at + width;
  if (s.end - at < data_bits(mode, n)) {
    return None;
  }
  let bytes = match (mode) {
    Numeric => read_digits(data, at, n),
    Alphanumeric => read_pairs(data, at, n, fnc1_on(s.fnc1)),
    Byte => read_bytes(data, at, n),
    Kanji => read_kanji(data, at, n),
  }?;
  let part = Segment { mode: mode, eci: s.eci, bytes: bytes };
  return Some(Stream { ...s, at: at + data_bits(mode, n), segments: s.segments.append(part) });
}

// The digits of `value`, which has `count` of them, as ASCII.
function with_digits(own out: u8[], value: i32, count: i32): u8[] {
  let scale = if (count == 3) { 100 } else if (count == 2) { 10 } else { 1 };
  while (scale >= 1) {
    out = out.append((48 + value / scale % 10) as u8);
    scale /= 10;
  }
  return out;
}

function read_digits(data: u8[], start: i32, n: i32): Option[u8[]] {
  let out: u8[] = [];
  let at = start;
  let left = n;
  while (left > 0) {
    let count = left.min(3);
    let len = if (count == 3) { 10 } else { DIGIT_TAIL[count] };
    let value = take(data, at, len);
    if (value >= (if (count == 3) { 1000 } else if (count == 2) { 100 } else { 10 })) {
      return None;
    }
    out = with_digits(out, value, count);
    at += len;
    left -= count;
  }
  return Some(out);
}

// The character of a value of alphanumeric mode.
function alnum_char(v: i32): u8 {
  if (v < 10) {
    return (48 + v) as u8;
  }
  if (v < 36) {
    return (55 + v) as u8;
  }
  return ALNUM_MARKS[v - 36] as u8;
}

function read_pairs(data: u8[], start: i32, n: i32, fnc1: boolean): Option[u8[]] {
  let values: i32[] = [];
  let at = start;
  let left = n;
  while (left >= 2) {
    let pair = take(data, at, 11);
    if (pair >= 2025) {
      return None;
    }
    values = values.append(pair / 45).append(pair % 45);
    at += 11;
    left -= 2;
  }
  if (left == 1) {
    let one = take(data, at, 6);
    if (one >= 45) {
      return None;
    }
    values = values.append(one);
  }
  return Some(alnum_bytes(values, fnc1));
}

function alnum_bytes(values: i32[], fnc1: boolean): u8[] {
  let out: u8[] = [];
  let i = 0;
  while (i < values.len()) {
    if (fnc1 && values[i] == 38) {
      let twice = i + 1 < values.len() && values[i + 1] == 38;
      out = out.append(if (twice) { 37 as u8 } else { 29 as u8 });
      i += if (twice) { 2 } else { 1 };
    } else {
      out = out.append(alnum_char(values[i]));
      i += 1;
    }
  }
  return out;
}

function read_bytes(data: u8[], start: i32, n: i32): Option[u8[]] {
  let out = __alloc_u8(n);
  for i in 0..n {
    out = out.with(i, take(data, start + i * 8, 8) as u8);
  }
  return Some(out);
}

function read_kanji(data: u8[], start: i32, n: i32): Option[u8[]] {
  let out = __alloc_u8(n * 2);
  for i in 0..n {
    let value = take(data, start + i * 13, 13);
    let rest = value / 192 << 8 | value % 192;
    let code = rest + (if (rest < 0x1f00) { 0x8140 } else { 0xc140 });
    // The codes 0x9FFD to 0x9FFF are in neither range of kanji mode.
    if (code > 0x9ffc && code < 0xe040) {
      return None;
    }
    out = out.with(i * 2, (code >> 8) as u8);
    out = out.with(i * 2 + 1, (code & 255) as u8);
  }
  return Some(out);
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

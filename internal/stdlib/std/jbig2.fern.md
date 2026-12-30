# JBIG2 images

This module decodes a JBIG2 image: a picture of black and white pixels. A PDF file holds such an image with the `JBIG2Decode` filter, and a scan of a page of text is the usual content.

## Model

The data is a sequence of segments. Each segment has a header with its number, its type, the segments that it refers to, its page and the length of its data. A page information segment gives the size of the page. A region segment gives a rectangle of pixels and its place on the page. The decoder paints each region on the page with the operator of the region: OR, AND, XOR, XNOR or REPLACE.

A generic region holds the pixels of its rectangle. It has one of two codes:

- The arithmetic code. The decoder reads one bit for each pixel. The context of the bit is the pixels near it that the decoder knows: the pixels to its left, and some pixels of the two rows above. A template gives the places of those pixels. Each context keeps an estimate of the more probable bit, and the estimate changes with each bit.
- The MMR code. That is the two-dimensional code of fax data of Group 4, and `std/fax` decodes it.

With typical prediction, one bit before each row tells if the row is a copy of the row above.

A scan of text has the same shapes many times. A symbol dictionary holds each shape one time as a small bitmap. A text region gives the number of a symbol and its place for each letter of the page.

Two letters of a scan are almost the same shape. A refinement makes a bitmap from a bitmap that the decoder has, with one bit for each pixel. The context of the bit also has the pixels of the old bitmap near the pixel.

A symbol dictionary can make a symbol from other symbols with a refinement. A text region can change a symbol for one letter, and a refinement region changes the pixels of the page.

The numbers of a symbol dictionary and of a text region have one of two codes also: the arithmetic code or a Huffman code. A Huffman code has a table of codes for each kind of number. The standard has 15 tables, and a table of codes segment brings a table of the file.

A scan of a photograph has dots of different sizes. A pattern dictionary holds small bitmaps of one size: the patterns. A halftone region has a grid, and the grid can be at an angle. The region gives the number of a pattern for each place of the grid.

## Contracts

`decode` gives the first page of the data as a `Bitmap`. `data` is the segments of the page, and `globals` is the segments that some pages share, or no bytes. A PDF file gives them as the stream of the image and as the stream of `JBIG2Globals`. `data` can also be a JBIG2 file with its file header, in the sequential organization or in the random-access organization.

A row of a `Bitmap` has `stride` bytes, and the first pixel of a row is the high bit of its first byte. A 1 bit is a black pixel. The bits after the last pixel of a row are 0. The `JBIG2Decode` filter of a PDF file gives the opposite bits.

`max_pixels` is the limit of the caller for data from a stranger. The page has that many pixels at most. More pixels give `TooLarge`.

The segments of a page have a budget of work: four times `max_pixels`. A pixel of a region is one unit of work, because the regions of a page can cover each other. A pixel of a refinement region is two units. More work gives `TooLarge`.

A pixel of a symbol is one unit, and each symbol of a dictionary and of a text region is 64 units more. A copy of a symbol is the same work as the symbol.

With the Huffman code, a dictionary has the symbols of one height together in one bitmap. A pixel of that bitmap is one unit more. Each symbol that a text region can use is 64 units for its code. Each line of a table of codes is 64 units.

A pixel of a pattern is two units, and each pattern is 64 units more. A halftone region has the work of its pixels, of the search for its dictionary, and of each place of its grid. A place of the grid is one unit for each bit of its number, and one unit for each byte of its pattern.

`decode_with_work` also gives the work of the decoder in those units, for a caller that has a budget of its own. An error gives the whole budget, because the decoder does not keep the work of a segment that it stops in.

The module reads these segments in this version:

- the page information
- the immediate generic regions
- the symbol dictionaries
- the immediate text regions
- the immediate refinement regions
- the pattern dictionaries
- the immediate halftone regions
- the tables of codes
- the end of a stripe, the end of the page and the end of the file

It ignores the profiles and the extensions. An intermediate region gives `Unsupported`. So does a generic region with the extended template. So does a symbol dictionary that starts with the contexts of a different dictionary. So does a refinement region that refers to a different region.

The reference of a refinement region is the pixels of the page at the place of the region.

A segment refers to a dictionary by its number. The first dictionary with a number is the dictionary of that number. A text region uses no symbols for a number that is not the number of a symbol dictionary.

A segment with the Huffman code takes the tables of the file in the order of the table segments that it refers to. A field of its flags that is not valid, and a field that needs more tables than those, give `BadSegment`. A table of codes whose lower limit is above its upper limit gives `BadSegment` also.

A code of a table has 32 bits at most, and so do the bits after a code. A table of more bits gives `BadData`. So do a sequence of bits that is no code of its table, and a code after the end of the segment.

A symbol dictionary with the Huffman code gives the count of the bytes of the MMR data of the symbols of one height. The pixels of a refinement have such a count also, and the next code starts after those bytes.

A halftone region refers to one pattern dictionary. A different count, and a number that is not the number of a pattern dictionary, give `BadSegment`. A number above the last pattern paints the last pattern. The number of a pattern has one bit at least, and the region has the data of that bit for a dictionary of one pattern.

The MMR data of a halftone region has one part for each bit. A part can end with the two end-of-line codes of fax data, and it ends at the end of a byte.

A page with an unknown height gets its height from the ends of its stripes and from its regions. A generic region with an unknown length ends at the bytes that end its code.

Data that ends in a segment gives `Truncated`. A segment header that is not valid, a segment of an unknown type, and a region before the page information give `BadSegment`. MMR data that is not valid gives `BadData`. Data with no page information gives `NoPage`.

Each sequence of bytes gives some pixels in the arithmetic code, so the pixels of a generic region have no error. The numbers of a symbol dictionary and of a text region can be not valid, and they give `BadData`. Examples are a size that is negative and more symbols than the count of the header. Other examples are the number of a symbol that the region does not have, and a symbol of no instances.

## Executable example

```fern test name=std-jbig2-example
import "std/jbig2";

function main(): i32 {
  // A page of 8 by 2 pixels, and a generic region with MMR data: each
  // row has 3 white pixels and 5 black pixels.
  let data: u8[] = [
    0, 0, 0, 0, 48, 0, 1, 0, 0, 0, 19, 0, 0, 0, 8, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    0, 0, 0, 1, 38, 0, 1, 0, 0, 0, 20, 0, 0, 0, 8, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0x30, 0x78,
  ];
  let Ok(page) = jbig2.decode(data, [], 1000i64) else { return 1; };
  if (page.width != 8 || page.height != 2 || page.stride != 1) { return 2; }
  if (page.bits.len() != 2 || page.bits[0] != 0x1fu8 || page.bits[1] != 0x1fu8) { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module decodes JBIG2 images.
import "core/cmp";
import "core/error";
import "std/fax";
import "std/i32";

<<the bitmap and the errors>>

<<the painting>>

<<the arithmetic decoder>>

<<the integers>>

<<the tables of codes>>

<<the generic region>>

<<the refinement>>

<<the segments>>

<<the symbols>>

<<the text region>>

<<the halftone region>>

<<the page>>
```

### `the bitmap and the errors`

```fern
<<the bitmap and the errors>>=
// A picture of black and white pixels. A row has `stride` bytes, and
// the first pixel of a row is the high bit of its first byte. A 1 bit
// is a black pixel.
pub struct Bitmap { width: i32, height: i32, stride: i32, bits: u8[] }

pub enum DecodeError { Truncated, BadSegment, BadData, Unsupported, TooLarge, NoPage }

pub function (e: DecodeError) message(): string {
  match (e) {
    Truncated => {
      return "jbig2: the data ends early";
    },
    BadSegment => {
      return "jbig2: a segment is not valid";
    },
    BadData => {
      return "jbig2: the data of a segment is not valid";
    },
    Unsupported => {
      return "jbig2: the module does not read a segment of this type";
    },
    TooLarge => {
      return "jbig2: the image is larger than the limit";
    },
    NoPage => {
      return "jbig2: the data has no page";
    }
  }
}

pub function (e: DecodeError) to_string(): string {
  return e.message();
}

impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}

// A bitmap of `width` by `height` pixels, each with the value `value`.
function blank(width: i32, height: i32, value: i32): Bitmap {
  let stride = (width + 7) / 8;
  return Bitmap { width: width, height: height, stride: stride, bits: rows_of(width, 0, height, value, __alloc_u8(stride * height)) };
}

// `bits` with the value `value` in each pixel of the rows from `from`
// to `to`. A row has `width` pixels.
function rows_of(width: i32, from: i32, to: i32, value: i32, own bits: u8[]): u8[] {
  if (value == 0 || width == 0) {
    return bits;
  }
  let stride = (width + 7) / 8;
  let last = (0xff00 >> (width + 7) % 8 + 1 & 0xff) as u8;
  for y in from..to {
    for k in 0..stride - 1 {
      bits = bits.with(y * stride + k, 0xffu8);
    }
    bits = bits.with(y * stride + stride - 1, last);
  }
  return bits;
}

// The pixel of the column `x` and the row `y` of rows of `width`
// pixels, or 0 for a place that is not in the rows above the row
// `height`.
function pixel(bits: [u8], stride: i32, width: i32, x: i32, y: i32): i32 {
  if (x < 0 || x >= width || y < 0) {
    return 0;
  }
  return bits[y * stride + (x >> 3)] as i32 >> 7 - (x & 7) & 1;
}
```

### `the painting`

A region paints its pixels on the page, and a text region paints each symbol on the region. The painted pixels can start at each column, and a part of them can be outside the target.

```fern
<<the painting>>=
// The operators that paint pixels on other pixels. Each other number is
// the operator REPLACE.
const OP_OR: i32 = 0;

const OP_AND: i32 = 1;

const OP_XOR: i32 = 2;

const OP_XNOR: i32 = 3;

// The byte `a` of the target after the bits `d` paint it with the
// operator `op`. `mask` has the bits of the byte that get a pixel, and
// `d` has 0 bits in the other places.
function mixed(a: i32, d: i32, mask: i32, op: i32): i32 {
  if (op == OP_OR) {
    return a | d;
  }
  if (op == OP_AND) {
    return a & (d | 0xff ^ mask);
  }
  if (op == OP_XOR) {
    return a ^ d;
  }
  return if (op == OP_XNOR) { a ^ (d ^ mask) } else { a & (0xff ^ mask) | d };
}

// A rectangle of pixels in an array of rows: the offset of its first
// row, its width and its height.
struct Shape { at: i32, width: i32, height: i32 }

// The 8 pixels from the column `x` of the row at `from`, which has
// `width` pixels. `x` is -7 at least. A pixel that is not in the row
// is 0.
function eight(rows: [u8], from: i32, width: i32, x: i32): i32 {
  if (x < 0) {
    return rows[from] as i32 >> -x;
  }
  let i = from + (x >> 3);
  let second = if (8 * (x >> 3) + 8 < width) { rows[i + 1] as i32 } else { 0 };
  return (rows[i] as i32 << 8 | second) >> 8 - (x & 7) & 0xff;
}

// A row of `rows` on a row of `out`. The row of `rows` is at `from`
// and has `width` pixels, and its first pixel is at the column `x` of
// the row of `out`, which is at `to`. The columns from `left` up to
// `right` get a pixel.
struct Span { to: i32, from: i32, width: i32, x: i32, left: i32, right: i32 }

// `out` with the pixels of `s` in its bytes from `k` up to `end`. Some
// pixels of each such byte can be outside the columns of `s`.
function drawn_edge(own out: u8[], rows: [u8], s: Span, k: i32, end: i32, op: i32): u8[] {
  for i in k..end {
    let first = s.left.max(8 * i) - 8 * i;
    let last = s.right.min(8 * i + 8) - 8 * i;
    let mask = 0xff >> first & 0xff00 >> last & 0xff;
    let d = eight(rows, s.from, s.width, 8 * i - s.x) & mask;
    out = out.with(s.to + i, mixed(out[s.to + i] as i32, d, mask, op) as u8);
  }
  return out;
}

// `out` with the pixels of `s` in its bytes from `k` up to `end`. Each
// pixel of each such byte is in the columns of `s`.
function drawn_whole(own out: u8[], rows: [u8], s: Span, k: i32, end: i32, op: i32): u8[] {
  let shift = -s.x & 7;
  let from = s.from - (s.x + shift >> 3);
  if (shift == 0) {
    for i in k..end {
      out = out.with(s.to + i, mixed(out[s.to + i] as i32, rows[from + i] as i32, 0xff, op) as u8);
    }
    return out;
  }
  for i in k..end {
    let d = (rows[from + i] as i32 << 8 | rows[from + i + 1] as i32) >> 8 - shift & 0xff;
    out = out.with(s.to + i, mixed(out[s.to + i] as i32, d, 0xff, op) as u8);
  }
  return out;
}

// `out` with the row of `s`.
function drawn_row(own out: u8[], rows: [u8], s: Span, op: i32): u8[] {
  let end = s.right + 7 >> 3;
  let whole = (s.left + 7 >> 3).min(end);
  let rest = (s.right >> 3).max(whole);
  let head = drawn_edge(out, rows, s, s.left >> 3, whole, op);
  return drawn_edge(drawn_whole(head, rows, s, whole, rest, op), rows, s, rest, end, op);
}

// `out` with the pixels `shape` of `rows` at its column `x` and its row
// `y`. `out` has `height` rows of `width` pixels. The pixels that are
// not in `out` are not painted.
function drawn(own out: u8[], width: i32, height: i32, rows: [u8], shape: Shape, x: i64, y: i64, op: i32): u8[] {
  let left = x.max(0i64);
  let right = (x + shape.width as i64).min(width as i64);
  let top = y.max(0i64);
  let bottom = (y + shape.height as i64).min(height as i64);
  if (left >= right || top >= bottom) {
    return out;
  }
  let stride = (width + 7) / 8;
  let from = (shape.width + 7) / 8;
  let first = top as i32;
  let end = bottom as i32;
  for row in first..end {
    out = drawn_row(out, rows, Span { to: row * stride, from: shape.at + (row - y as i32) * from, width: shape.width, x: x as i32, left: left as i32, right: right as i32 }, op);
  }
  return out;
}
```

### `the arithmetic decoder`

The decoder keeps an interval and a code register. For each bit it divides the interval in two parts. The size of the smaller part comes from the state of the context. The part that the code register is in gives the bit. When the interval becomes small, the decoder doubles it and takes more bits of the data.

A context is one byte: twice the number of its state, and the more probable bit.

```fern
<<the arithmetic decoder>>=
// For each context byte, the size of the smaller part of the interval.
const QE: i32[] = [
  0x5601, 0x5601, 0x3401, 0x3401, 0x1801, 0x1801, 0x0ac1, 0x0ac1, 0x0521, 0x0521, 0x0221, 0x0221, 0x5601, 0x5601, 0x5401, 0x5401,
  0x4801, 0x4801, 0x3801, 0x3801, 0x3001, 0x3001, 0x2401, 0x2401, 0x1c01, 0x1c01, 0x1601, 0x1601, 0x5601, 0x5601, 0x5401, 0x5401,
  0x5101, 0x5101, 0x4801, 0x4801, 0x3801, 0x3801, 0x3401, 0x3401, 0x3001, 0x3001, 0x2801, 0x2801, 0x2401, 0x2401, 0x2201, 0x2201,
  0x1c01, 0x1c01, 0x1801, 0x1801, 0x1601, 0x1601, 0x1401, 0x1401, 0x1201, 0x1201, 0x1101, 0x1101, 0x0ac1, 0x0ac1, 0x09c1, 0x09c1,
  0x08a1, 0x08a1, 0x0521, 0x0521, 0x0441, 0x0441, 0x02a1, 0x02a1, 0x0221, 0x0221, 0x0141, 0x0141, 0x0111, 0x0111, 0x0085, 0x0085,
  0x0049, 0x0049, 0x0025, 0x0025, 0x0015, 0x0015, 0x0009, 0x0009, 0x0005, 0x0005, 0x0001, 0x0001, 0x5601, 0x5601,
];

// For each context byte, the context byte after the more probable bit.
const AFTER_MORE: u8[] = [
  2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 76, 77, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 58, 59, 30, 31, 32, 33,
  34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 64, 65,
  66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81, 82, 83, 84, 85, 86, 87, 88, 89, 90, 91, 90, 91, 92, 93,
];

// For each context byte, the context byte after the less probable bit.
const AFTER_LESS: u8[] = [
  3, 2, 12, 13, 18, 19, 24, 25, 58, 59, 66, 67, 13, 12, 28, 29, 28, 29, 28, 29, 34, 35, 36, 37, 40, 41, 42, 43, 29, 28, 28, 29,
  30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59,
  60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81, 82, 83, 84, 85, 86, 87, 92, 93,
];

// The state of the decoder: the code register, the interval, the count
// of the bits before the next byte, the offset of the byte that the
// decoder took last, the end of the data, the last bit, and the
// contexts. `pos` is the bit of the data that the next Huffman code
// starts at.
struct Coder { c: i64, a: i32, ct: i32, at: i32, end: i32, bit: i32, cx: u8[], pos: i64 }

function byte_at(data: [u8], at: i32, end: i32): i64 {
  return if (at < end) { data[at] as i64 } else { 0xffi64 };
}

// The code register `c` with the byte after the byte at `at`, the count
// of the new bits, and the offset of that byte. After the byte 0xFF, a
// byte above 0x8F is a marker: that is the end of the code, and the
// decoder takes 1 bits.
function fed(data: [u8], c: i64, at: i32, end: i32): (i64, i32, i32) {
  let next = byte_at(data, at + 1, end);
  if (byte_at(data, at, end) != 0xffi64) {
    return (c + (next << 8), 8, at + 1);
  }
  if (next > 0x8fi64) {
    return (c + 0xff00i64, 8, at);
  }
  return (c + (next << 9), 7, at + 1);
}

// A decoder for the bytes of `data` from `at` to `end`, with `count`
// contexts.
function coder(data: [u8], at: i32, end: i32, count: i32): Coder {
  let (c, ct, next) = fed(data, byte_at(data, at, end) << 16, at, end);
  return Coder { c: c << 7, a: 0x8000, ct: ct - 7, at: next, end: end, bit: 0, cx: __alloc_u8(count), pos: 8i64 * (at as i64) };
}

// `s` with the arithmetic decoder at its start for the bytes of `data`
// from `at`. The contexts stay.
function (own s: Coder) restarted(data: [u8], at: i32): Coder {
  let Coder { end, cx, pos, .. } = s;
  let (c, ct, next) = fed(data, byte_at(data, at, end) << 16, at, end);
  return Coder { c: c << 7, a: 0x8000, ct: ct - 7, at: next, end: end, bit: 0, cx: cx, pos: pos };
}

// `s` with its next Huffman code at the bit `pos` of the data.
function (own s: Coder) at_bit(pos: i64): Coder {
  return Coder { ...s, pos: pos };
}

// The registers of the decoder, a context byte and a bit.
struct Step { c: i64, a: i32, ct: i32, at: i32, v: u8, bit: i32 }

// The registers after a bit that makes the interval smaller than its
// least size, and the context byte after the bit. `a` is the interval
// less `qe`, and `v` is the context byte of the bit.
function step(data: [u8], code: i64, a: i32, count: i32, place: i32, end: i32, v: i32, qe: i32): Step {
  let lower = code >> 16 < qe as i64;
  let c = if (lower) { code } else { code - (qe as i64 << 16) };
  let less = lower != a < qe;
  let size = if (lower) { qe } else { a };
  let ct = count;
  let at = place;
  while ((size & 0x8000) == 0) {
    if (ct == 0) {
      let (more, bits, next) = fed(data, c, at, end);
      c = more;
      ct = bits;
      at = next;
    }
    size <<= 1;
    c <<= 1;
    ct -= 1;
  }
  return Step { c: c, a: size, ct: ct, at: at, v: if (less) { AFTER_LESS[v] } else { AFTER_MORE[v] }, bit: if (less) { 1 - (v & 1) } else { v & 1 } };
}

// `s` after one bit with the context `k`. The bit is `bit`.
function (own s: Coder) next(data: [u8], k: i32): Coder {
  let Coder { c, a, ct, at, end, cx, pos, .. } = s;
  let v = cx[k] as i32;
  let qe = QE[v];
  a -= qe;
  if (c >> 16 >= qe as i64 && (a & 0x8000) != 0) {
    return Coder { c: c - (qe as i64 << 16), a: a, ct: ct, at: at, end: end, bit: v & 1, cx: cx, pos: pos };
  }
  let n = step(data, c, a, ct, at, end, v, qe);
  return Coder { c: n.c, a: n.a, ct: n.ct, at: n.at, end: end, bit: n.bit, cx: cx.with(k, n.v), pos: pos };
}
```

### `the integers`

A symbol dictionary and a text region have numbers in the arithmetic code: the size of a symbol, the place of a symbol, and the number of a symbol. Each kind of number has its own contexts. The bits that the decoder read so far for a number give the context of the next bit.

An integer has a sign, a prefix that gives the count of the bits of its value, and those bits. The value -0 is the value "out of band": it ends a list of numbers.

```fern
<<the integers>>=
// For each prefix of an integer, the count of the bits of its value.
const INT_BITS: i32[] = [2, 4, 6, 8, 12, 32];

// For each prefix of an integer, the value when those bits are 0.
const INT_FIRST: i32[] = [0, 4, 20, 84, 340, 4436];

// `s` after one bit of an integer with its contexts at `base`, and the
// index of the context of the next bit. `prev` is the index of the
// context of the bit.
function int_bit(data: [u8], own s: Coder, base: i32, prev: i32): (Coder, i32) {
  let after = s.next(data, base + prev);
  let d = after.bit;
  return (after, if (prev < 256) { prev << 1 | d } else { (prev << 1 | d) & 511 | 256 });
}

// `s` after an integer with its 512 contexts at `base`, and the
// integer. `None` is the value "out of band".
function integer(data: [u8], own s: Coder, base: i32): (Coder, Option[i64]) {
  let (first, start) = int_bit(data, s, base, 1);
  let sign = first.bit;
  let prev = start;
  s = first;
  let group = 0;
  let more = true;
  while (more) {
    let (after, next) = int_bit(data, s, base, prev);
    s = after;
    prev = next;
    more = s.bit == 1 && group < 4;
    group += s.bit;
  }
  let v = 0i64;
  for _ in 0..INT_BITS[group] {
    let (after, next) = int_bit(data, s, base, prev);
    s = after;
    prev = next;
    v = v << 1 | s.bit as i64;
  }
  v += INT_FIRST[group] as i64;
  if (sign == 0) {
    return (s, Some(v));
  }
  return (s, if (v > 0i64) { Some(-v) } else { None });
}

// `s` after the number of a symbol in `length` bits, and the number.
// The contexts are at `base`, and there is one for each number.
function identifier(data: [u8], own s: Coder, base: i32, length: i32): (Coder, i64) {
  let prev = 1;
  for _ in 0..length {
    s = s.next(data, base + prev);
    prev = prev << 1 | s.bit;
  }
  return (s, (prev - (1 << length)) as i64);
}

// The work `used` and `more`, which is `limit` at most. Each part of a
// page that takes time or memory adds to the work, as a count of
// pixels.
function spent(used: i64, more: i64, limit: i64): Result[i64, DecodeError] {
  return if (used + more > limit) { Err(TooLarge) } else { Ok(used + more) };
}

// The work of a symbol of `width` by `height` pixels: its rows, and the
// numbers that give its size or its place.
function symbol_work(width: i32, height: i32): i64 {
  return 64i64 + (width as i64 + 7i64) / 8i64 * 8i64 * (height as i64);
}
```

### `the tables of codes`

A symbol dictionary and a text region can have their numbers in a Huffman code in place of the arithmetic code. Each kind of number has a table of codes. The standard has 15 tables, and a file can bring its own tables in segments.

A line of a table has a code and a range of values. The bits after the code give the place of a value in the range. The lengths of the codes give the codes. The codes of one length are consecutive numbers in the order of the lines. A shorter code is not the start of a longer code.

```fern
<<the tables of codes>>=
// A table of codes. For each line, `low` is the first value of its
// range, and `range` is the count of the bits after its code. The
// values of the line `lower` go down from its first value, and the
// line `oob` is the value "out of band". Each of the two is -1 for a
// table with no such line.
//
// `order` has the lines with a code, by the length of the code. For
// each length, `first` is the first code, `count` is the count of the
// codes, and `start` is the place of the first line in `order`.
struct Codes { low: i64[], range: i32[], lower: i32, oob: i32, order: i32[], first: i64[], count: i32[], start: i32[] }

// The table of the lines whose codes have the lengths `lengths`. A
// length of 0 is a line with no code, and a code has 32 bits at most.
function codes_of(lengths: [i32], own low: i64[], own range: i32[], lower: i32, oob: i32): Result[Codes, DecodeError] {
  let count = __alloc_i32(33);
  for n in lengths {
    if (n < 0 || n > 32) {
      return Err(BadData);
    }
    count = count.with(n, count[n] + 1);
  }
  count = count.with(0, 0);
  let first: i64[] = [0i64];
  let start: i32[] = [0];
  for n in 1..33 {
    first = first.append((first[n - 1] + count[n - 1] as i64 << 1).min(0x200000000i64));
    start = start.append(start[n - 1] + count[n - 1]);
  }
  let next = __alloc_i32(33);
  let order = __alloc_i32(start[32] + count[32]);
  for k in 0..lengths.len() {
    let n = lengths[k];
    if (n > 0) {
      order = order.with(start[n] + next[n], k);
      next = next.with(n, next[n] + 1);
    }
  }
  return Ok(Codes { low: low, range: range, lower: lower, oob: oob, order: order, first: first, count: count, start: start });
}

// The 32 bits of `data` from the bit `pos`. A bit at the byte `end` or
// after it is 0.
function bits_32(data: [u8], pos: i64, end: i32): i64 {
  let at = (pos >> 3) as i32;
  let out = 0i64;
  for k in 0..5 {
    out = out << 8 | (if (at + k < end) { data[at + k] as i64 } else { 0i64 });
  }
  return out >> 8i64 - (pos & 7i64) & 0xffffffffi64;
}

// `s` after `n` bits of the data, and their value. `n` is 32 at most.
function (own s: Coder) raw(data: [u8], n: i32): Result[(Coder, i64), DecodeError] {
  let after = s.pos + n as i64;
  if (after > 8i64 * (s.end as i64)) {
    return Err(BadData);
  }
  let v = bits_32(data, s.pos, s.end) >> 32 - n;
  return Ok((s.at_bit(after), v));
}

// `s` after the bits of the line `k` of `t`, and the value of the
// line. The code of the line has `n` bits.
function (own s: Coder) valued(data: [u8], t: Codes, k: i32, n: i32): Result[(Coder, Option[i64]), DecodeError] {
  let from = s.pos + n as i64;
  let (after, v) = s.at_bit(from).raw(data, t.range[k])?;
  if (k == t.oob) {
    return Ok((after, None));
  }
  return Ok((after, Some(if (k == t.lower) { t.low[k] - v } else { t.low[k] + v })));
}

// `s` after a value in the code of the table `t`, and the value.
// `None` is the value "out of band".
function (own s: Coder) coded(data: [u8], t: Codes): Result[(Coder, Option[i64]), DecodeError] {
  let bits = bits_32(data, s.pos, s.end);
  for n in 1..t.first.len() {
    let k = (bits >> 32 - n) - t.first[n];
    if (k >= 0i64 && k < t.count[n] as i64) {
      return s.valued(data, t, t.order[t.start[n] + k as i32], n);
    }
  }
  return Err(BadData);
}

// A table of codes of `n` bits. Each code is its value.
function plain(n: i32): Result[Codes, DecodeError] {
  let lengths: i32[] = [];
  let low: i64[] = [];
  let range: i32[] = [];
  let lines = 1 << n;
  for k in 0..lines {
    lengths = lengths.append(n);
    low = low.append(k as i64);
    range = range.append(0);
  }
  return codes_of(lengths, low, range, -1, -1);
}

// The lines of the standard tables B.1 to B.15. A line has four
// numbers: the length of its code, the count of the bits after its
// code, its first value, and its type. The type 1 is the line whose
// values go down, and the type 2 is the value "out of band".
const STANDARD: i32[] = [
  // B.1
  1, 4, 0, 0, 2, 8, 16, 0, 3, 16, 272, 0, 3, 32, 65808, 0,
  // B.2
  1, 0, 0, 0, 2, 0, 1, 0, 3, 0, 2, 0, 4, 3, 3, 0, 5, 6, 11, 0, 6, 32, 75, 0, 6, 0, 0, 2,
  // B.3
  8, 8, -256, 0, 1, 0, 0, 0, 2, 0, 1, 0, 3, 0, 2, 0, 4, 3, 3, 0, 5, 6, 11, 0, 8, 32, -257, 1, 7, 32, 75, 0,
  6, 0, 0, 2,
  // B.4
  1, 0, 1, 0, 2, 0, 2, 0, 3, 0, 3, 0, 4, 3, 4, 0, 5, 6, 12, 0, 5, 32, 76, 0,
  // B.5
  7, 8, -255, 0, 1, 0, 1, 0, 2, 0, 2, 0, 3, 0, 3, 0, 4, 3, 4, 0, 5, 6, 12, 0, 7, 32, -256, 1, 6, 32, 76, 0,
  // B.6
  5, 10, -2048, 0, 4, 9, -1024, 0, 4, 8, -512, 0, 4, 7, -256, 0, 5, 6, -128, 0, 5, 5, -64, 0, 4, 5, -32, 0,
  2, 7, 0, 0, 3, 7, 128, 0, 3, 8, 256, 0, 4, 9, 512, 0, 4, 10, 1024, 0, 6, 32, -2049, 1, 6, 32, 2048, 0,
  // B.7
  4, 9, -1024, 0, 3, 8, -512, 0, 4, 7, -256, 0, 5, 6, -128, 0, 5, 5, -64, 0, 4, 5, -32, 0, 4, 5, 0, 0, 5, 5, 32, 0,
  5, 6, 64, 0, 4, 7, 128, 0, 3, 8, 256, 0, 3, 9, 512, 0, 3, 10, 1024, 0, 5, 32, -1025, 1, 5, 32, 2048, 0,
  // B.8
  8, 3, -15, 0, 9, 1, -7, 0, 8, 1, -5, 0, 9, 0, -3, 0, 7, 0, -2, 0, 4, 0, -1, 0, 2, 1, 0, 0, 5, 0, 2, 0, 6, 0, 3, 0,
  3, 4, 4, 0, 6, 1, 20, 0, 4, 4, 22, 0, 4, 5, 38, 0, 5, 6, 70, 0, 5, 7, 134, 0, 6, 7, 262, 0, 7, 8, 390, 0,
  6, 10, 646, 0, 9, 32, -16, 1, 9, 32, 1670, 0, 2, 0, 0, 2,
  // B.9
  8, 4, -31, 0, 9, 2, -15, 0, 8, 2, -11, 0, 9, 1, -7, 0, 7, 1, -5, 0, 4, 1, -3, 0, 3, 1, -1, 0, 3, 1, 1, 0,
  5, 1, 3, 0, 6, 1, 5, 0, 3, 5, 7, 0, 6, 2, 39, 0, 4, 5, 43, 0, 4, 6, 75, 0, 5, 7, 139, 0, 5, 8, 267, 0, 6, 8, 523, 0,
  7, 9, 779, 0, 6, 11, 1291, 0, 9, 32, -32, 1, 9, 32, 3339, 0, 2, 0, 0, 2,
  // B.10
  7, 4, -21, 0, 8, 0, -5, 0, 7, 0, -4, 0, 5, 0, -3, 0, 2, 2, -2, 0, 5, 0, 2, 0, 6, 0, 3, 0, 7, 0, 4, 0, 8, 0, 5, 0,
  2, 6, 6, 0, 5, 5, 70, 0, 6, 5, 102, 0, 6, 6, 134, 0, 6, 7, 198, 0, 6, 8, 326, 0, 6, 9, 582, 0, 6, 10, 1094, 0,
  7, 11, 2118, 0, 8, 32, -22, 1, 8, 32, 4166, 0, 2, 0, 0, 2,
  // B.11
  1, 0, 1, 0, 2, 1, 2, 0, 4, 0, 4, 0, 4, 1, 5, 0, 5, 1, 7, 0, 5, 2, 9, 0, 6, 2, 13, 0, 7, 2, 17, 0, 7, 3, 21, 0,
  7, 4, 29, 0, 7, 5, 45, 0, 7, 6, 77, 0, 7, 32, 141, 0,
  // B.12
  1, 0, 1, 0, 2, 0, 2, 0, 3, 1, 3, 0, 5, 0, 5, 0, 5, 1, 6, 0, 6, 1, 8, 0, 7, 0, 10, 0, 7, 1, 11, 0, 7, 2, 13, 0,
  7, 3, 17, 0, 7, 4, 25, 0, 8, 5, 41, 0, 8, 32, 73, 0,
  // B.13
  1, 0, 1, 0, 3, 0, 2, 0, 4, 0, 3, 0, 5, 0, 4, 0, 4, 1, 5, 0, 3, 3, 7, 0, 6, 1, 15, 0, 6, 2, 17, 0, 6, 3, 21, 0,
  6, 4, 29, 0, 6, 5, 45, 0, 7, 6, 77, 0, 7, 32, 141, 0,
  // B.14
  3, 0, -2, 0, 3, 0, -1, 0, 1, 0, 0, 0, 3, 0, 1, 0, 3, 0, 2, 0,
  // B.15
  7, 4, -24, 0, 6, 2, -8, 0, 5, 1, -4, 0, 4, 0, -2, 0, 3, 0, -1, 0, 1, 0, 0, 0, 3, 0, 1, 0, 4, 0, 2, 0, 5, 1, 3, 0,
  6, 2, 5, 0, 7, 4, 9, 0, 7, 32, -25, 1, 7, 32, 25, 0,
];

// For each standard table, the place of its first line in `STANDARD`.
const STANDARD_AT: i32[] = [0, 4, 11, 20, 26, 34, 48, 63, 84, 106, 127, 140, 153, 166, 171, 184];

// The standard table of the number `n`, from 1 to 15.
function standard(n: i32): Result[Codes, DecodeError] {
  let lengths: i32[] = [];
  let low: i64[] = [];
  let range: i32[] = [];
  let lower = -1;
  let oob = -1;
  for k in STANDARD_AT[n - 1]..STANDARD_AT[n] {
    if (STANDARD[4 * k + 3] == 1) {
      lower = lengths.len();
    }
    if (STANDARD[4 * k + 3] == 2) {
      oob = lengths.len();
    }
    lengths = lengths.append(STANDARD[4 * k]);
    range = range.append(STANDARD[4 * k + 1]);
    low = low.append(STANDARD[4 * k + 2] as i64);
  }
  return codes_of(lengths, low, range, lower, oob);
}

// The table of each field of the flags `flags` of a segment with the
// Huffman code. `choice` has six numbers for each field: its first
// bit, its mask, and the standard table of each of its four values.
// The table 0 is the next table of `user`, which has the tables of the
// file that the segment refers to. The table -1 is a value that is not
// valid.
function chosen(flags: i32, choice: [i32], user: [Codes]): Result[Codes[], DecodeError] {
  let out: Codes[] = [];
  let used = 0;
  for k in 0..choice.len() / 6 {
    let n = choice[6 * k + 2 + (flags >> choice[6 * k] & choice[6 * k + 1])];
    if (n < 0 || used + (if (n == 0) { 1 } else { 0 }) > user.len()) {
      return Err(BadSegment);
    }
    if (n == 0) {
      out = out.append(user[used]);
      used += 1;
    } else {
      out = out.append(standard(n)?);
    }
  }
  return Ok(out);
}

// The table of codes of the segment whose data is the bytes of `b`
// from `at` to `end`. The data has the two limits of the values, and
// then a line for each range between them. After those lines are the
// line of the values below the lower limit and the line of the values
// from the upper limit. The value "out of band" has the last line.
function table_of(b: [u8], at: i32, end: i32): Result[Codes, DecodeError] {
  if (end - at < 9) {
    return Err(BadSegment);
  }
  let flags = b[at] as i32;
  let prefix = (flags >> 1 & 7) + 1;
  let high = i32_at(b, at + 5);
  let cur = i32_at(b, at + 1);
  if (cur > high) {
    return Err(BadSegment);
  }
  let c = coder(b, at + 9, end, 0);
  let lengths: i32[] = [];
  let low: i64[] = [];
  let range: i32[] = [];
  let more = true;
  while (more) {
    let (c1, n) = c.raw(b, prefix)?;
    let (c2, bits) = c1.raw(b, (flags >> 4 & 7) + 1)?;
    c = c2;
    if (bits > 32i64) {
      return Err(BadData);
    }
    lengths = lengths.append(n as i32);
    low = low.append(cur);
    range = range.append(bits as i32);
    cur += 1i64 << bits;
    more = cur < high;
  }
  let lower = lengths.len();
  let (c3, below) = c.raw(b, prefix)?;
  let (c4, above) = c3.raw(b, prefix)?;
  lengths = lengths.append(below as i32).append(above as i32);
  low = low.append(i32_at(b, at + 1) - 1i64).append(high);
  range = range.append(32).append(32);
  if ((flags & 1) == 0) {
    return codes_of(lengths, low, range, lower, -1);
  }
  let (_, last) = c4.raw(b, prefix)?;
  return codes_of(lengths.append(last as i32), low.append(0i64), range.append(0), lower, lower + 2);
}
```

### `the generic region`

The context of a pixel has three groups of bits. The pixels to its left are in the low bits. The pixels of the row above come next, and then the pixels of the second row above. In each group, the pixel at the right is the low bit. With the usual places of the adaptive pixels, each group is a run of pixels with no gap. Thus the decoder moves the context one pixel for each pixel of the row, and each group gets one new pixel.

An adaptive pixel in a different place replaces one bit of the context.

```fern
<<the generic region>>=
// For each template, the count of the pixels of the context in the row
// of the pixel.
const LEFT: i32[] = [4, 3, 2, 4];

// For each template, the count of the pixels of the context in the row
// above.
const ABOVE: i32[] = [7, 6, 5, 6];

// For each template, the column of the last of those pixels. A column
// is relative to the pixel.
const ABOVE_LAST: i32[] = [3, 3, 2, 2];

// For each template, the count of the pixels of the context in the
// second row above.
const TOP: i32[] = [5, 4, 3, 0];

// For each template, the column of the last of those pixels.
const TOP_LAST: i32[] = [2, 2, 1, 0];

// For each template, the context of the bit that tells if a row is a
// copy of the row above.
const SAME_ROW: i32[] = [0x9b25, 0x0795, 0x00e5, 0x0195];

// The count of the adaptive pixels of each template.
const AT_COUNT: i32[] = [4, 1, 1, 1];

// For each template, the index of its first adaptive pixel in `AT_BIT`
// and in `AT_USUAL`.
const AT_FIRST: i32[] = [0, 4, 5, 6];

// The bit of the context of each adaptive pixel.
const AT_BIT: i32[] = [4, 10, 11, 15, 3, 2, 4];

// The usual column and row of each adaptive pixel, relative to the
// pixel.
const AT_USUAL: i32[] = [3, -1, -3, -1, 2, -2, -2, -2, 3, -1, 2, -1, 2, -1];

// A generic region for the arithmetic decoder: its size, its template,
// the typical prediction, and the column and the row of each adaptive
// pixel. Its contexts are the first 65536 contexts of the decoder.
struct Generic { width: i32, height: i32, template: i32, typical: boolean, at: i32[] }

// The usual column and row of each adaptive pixel of a template.
function usual_places(template: i32): i32[] {
  let out: i32[] = [];
  for k in 0..2 * AT_COUNT[template] {
    out = out.append(AT_USUAL[2 * AT_FIRST[template] + k]);
  }
  return out;
}

// The adaptive pixels are in their usual places.
function is_usual(g: Generic): boolean {
  let first = 2 * AT_FIRST[g.template];
  for k in 0..g.at.len() {
    if (g.at[k] != AT_USUAL[first + k]) {
      return false;
    }
  }
  return true;
}

// The context `k` of the pixel of the column `x` and the row `y`, with
// each adaptive pixel of `g` from its place.
function moved(k: i32, bits: [u8], g: Generic, x: i32, y: i32): i32 {
  let stride = (g.width + 7) / 8;
  let out = k;
  for i in 0..AT_COUNT[g.template] {
    let bit = AT_BIT[AT_FIRST[g.template] + i];
    out = out & (0xffff ^ 1 << bit) | pixel(bits, stride, g.width, x + g.at[2 * i], y + g.at[2 * i + 1]) << bit;
  }
  return out;
}

// The pixels of the row `y` from the column 0 to the column `last`, as
// the bits of a number. The pixel of the column `last` is the low bit.
// A window of no pixels is 0.
function window(bits: [u8], stride: i32, width: i32, y: i32, last: i32, count: i32): i32 {
  let out = 0;
  for x in 0..(last + 1).min(count) {
    out = out << 1 | pixel(bits, stride, width, x, y);
  }
  return out;
}

// Two bytes of the row `y` from the byte `k`, as a number of 16 bits. A
// byte that is not in the rows is 0.
function pair(bits: [u8], stride: i32, y: i32, k: i32): i32 {
  if (y < 0) {
    return 0;
  }
  let second = if (k + 1 < stride) { bits[y * stride + k + 1] as i32 } else { 0 };
  return bits[y * stride + k] as i32 << 8 | second;
}

// `bits` with the row `y` of the region `g`, and the decoder after the
// row. The loop has the decode of a bit that does not make the interval
// too small, and `step` has the decode of each other bit.
//
// The context moves one pixel to the left for each pixel. `keep` has
// the bits of the context that stay after the move: the low bit of each
// of the three groups gets a new pixel. `near` and `far` have the next
// pixels of the two rows above, and the bit 15 of each is the pixel
// that the context gets.
function generic_row(data: [u8], own s: Coder, own bits: u8[], g: Generic, y: i32, usual: boolean): (u8[], Coder) {
  let t = g.template;
  let stride = (g.width + 7) / 8;
  let Coder { c, a, ct, at, end, cx, pos, .. } = s;
  let low = LEFT[t];
  let high = LEFT[t] + ABOVE[t];
  let keep = (1 << high + TOP[t]) - 1 & (0xfffe ^ 1 << low ^ 1 << high);
  let far_row = if (TOP[t] > 0) { y - 2 } else { -1 };
  let context = window(bits, stride, g.width, far_row, TOP_LAST[t], TOP[t]) << high | window(bits, stride, g.width, y - 1, ABOVE_LAST[t], ABOVE[t]) << low;
  let d = 0;
  for k in 0..stride {
    let near = pair(bits, stride, y - 1, k) << ABOVE_LAST[t] + 1;
    let far = pair(bits, stride, far_row, k) << TOP_LAST[t] + 1;
    let count = 8.min(g.width - 8 * k);
    let byte = 0;
    for j in 0..count {
      let i = if (usual) { context } else { moved(context, bits, g, 8 * k + j, y) };
      let v = cx[i] as i32;
      let qe = QE[v];
      a -= qe;
      if (c >> 16 >= qe as i64 && (a & 0x8000) != 0) {
        c -= qe as i64 << 16;
        d = v & 1;
      } else {
        let n = step(data, c, a, ct, at, end, v, qe);
        c = n.c;
        a = n.a;
        ct = n.ct;
        at = n.at;
        d = n.bit;
        cx = cx.with(i, n.v);
      }
      byte = byte << 1 | d;
      context = context << 1 & keep | d | (near >> 15 & 1) << low | (far >> 15 & 1) << high;
      near <<= 1;
      far <<= 1;
      if (!usual) {
        bits = bits.with(y * stride + k, (byte << 7 - j) as u8);
      }
    }
    bits = bits.with(y * stride + k, (byte << 8 - count) as u8);
  }
  return (bits, Coder { c: c, a: a, ct: ct, at: at, end: end, bit: d, cx: cx, pos: pos });
}

// `bits` with a copy of the row `y - 1` in the row `y`. The row 0 stays
// white.
function copied_row(own bits: u8[], stride: i32, y: i32): u8[] {
  if (y == 0) {
    return bits;
  }
  for k in 0..stride {
    bits = bits.with(y * stride + k, bits[(y - 1) * stride + k]);
  }
  return bits;
}

// The rows of the region `g`, and the decoder after them.
function generic_rows(data: [u8], own s: Coder, g: Generic): (u8[], Coder) {
  let stride = (g.width + 7) / 8;
  let bits = __alloc_u8(stride * g.height);
  let usual = is_usual(g);
  let same = 0;
  for y in 0..g.height {
    if (g.typical) {
      s = s.next(data, SAME_ROW[g.template]);
      same ^= s.bit;
    }
    if (same != 0) {
      bits = copied_row(bits, stride, y);
    } else {
      let (more, after) = generic_row(data, s, bits, g, y, usual);
      bits = more;
      s = after;
    }
  }
  return (bits, s);
}
```

### `the refinement`

A refinement region makes a bitmap from a bitmap that the decoder has: the reference. The context of a pixel has pixels of the region before it, and pixels of the reference around its place. A text region and a symbol dictionary use this code to make a symbol from a symbol that is almost the same. A refinement region segment changes pixels of the page.

With the typical prediction, a bit before each row tells that the row is typical. The nine pixels of the reference around a pixel can be the same. A pixel of a typical row then has their value, and the code has no bit for it.

```fern
<<the refinement>>=
// A refinement region. `typical` turns on the typical prediction. `at`
// has the column and the row of the two adaptive pixels of the
// template 0: the first is in the region, and the second is in the
// reference. The pixel of the column `x` and the row `y` is on the
// pixel `x - dx`, `y - dy` of the reference. The contexts are at `cx`.
struct Refine { width: i32, height: i32, template: i32, typical: boolean, at: i32[], dx: i64, dy: i64, cx: i32 }

// The count of the contexts of a refinement region.
const REFINE_CX: i32 = 8192;

// For each template, the context of the bit that tells that a row is
// typical: only the pixel of the reference at the place of the pixel
// is 1.
const REFINE_SAME: i32[] = [0x10, 0x08];

// The usual places of the two adaptive pixels.
const REFINE_USUAL: i32[] = [-1, -1, -1, -1];

// The column and the row of the two adaptive pixels of a refinement
// with the template `template`, from the signed bytes at `at`. The
// template 1 has no such bytes. The first pixel is in the region. A
// row below the pixel, and a place at the pixel or to its right in its
// row, are thus not valid for it.
function refine_places(b: [u8], at: i32, template: i32): Result[i32[], DecodeError] {
  if (template != 0) {
    return Ok(REFINE_USUAL);
  }
  let out: i32[] = [];
  for k in 0..4 {
    out = out.append((b[at + k] as i32 ^ 128) - 128);
  }
  if (out[1] > 0 || out[1] == 0 && out[0] >= 0) {
    return Err(BadSegment);
  }
  return Ok(out);
}

// The adaptive pixels of `g` are in their usual places.
function refine_is_usual(g: Refine): boolean {
  for k in 0..4 {
    if (g.at[k] != REFINE_USUAL[k]) {
      return false;
    }
  }
  return true;
}

// The pixel of the column `x` and the row `y` of the rectangle `shape`
// of `rows`. A pixel that is not in the rectangle is 0.
function shape_pixel(rows: [u8], shape: Shape, x: i64, y: i64): i32 {
  if (x < 0i64 || x >= shape.width as i64 || y < 0i64 || y >= shape.height as i64) {
    return 0;
  }
  let column = x as i32;
  return rows[shape.at + y as i32 * ((shape.width + 7) / 8) + (column >> 3)] as i32 >> 7 - (column & 7) & 1;
}

// `old` has three pixels of each of three rows of the reference: the
// row below a pixel in the bits 0 to 2, its row in the bits 3 to 5,
// and the row above in the bits 6 to 8. The low bit of a group is the
// pixel one column to the right of the pixel. The result is `old`
// after a move of one column to the right: the pixels of the column
// `x` are the low bits. `y` is the row of the middle group.
function refine_slid(old: i32, rows: [u8], shape: Shape, x: i64, y: i64): i32 {
  return old << 1 & 0x1b6 | shape_pixel(rows, shape, x, y - 1i64) << 6 | shape_pixel(rows, shape, x, y) << 3 | shape_pixel(rows, shape, x, y + 1i64);
}

// The context of a pixel. `old` has the pixels of the reference.
// `near` has three pixels of the row above in the region in the bits 0
// to 2, with the same order, and the pixel to the left in the bit 3.
// `first` and `second` are the two adaptive pixels.
function refine_context(template: i32, old: i32, near: i32, first: i32, second: i32): i32 {
  if (template == 0) {
    return old & 0xff | second << 8 | (near & 3) << 9 | (near & 8) << 8 | first << 12;
  }
  return old & 3 | (old >> 3 & 7) << 2 | (old >> 7 & 1) << 5 | (near & 15) << 6;
}

// The two adaptive pixels of the pixel of the column `x` and the row
// `y`, from their places.
function refine_moved(bits: [u8], rows: [u8], shape: Shape, g: Refine, x: i32, y: i32): (i32, i32) {
  let first = pixel(bits, (g.width + 7) / 8, g.width, x + g.at[0], y + g.at[1]);
  return (first, shape_pixel(rows, shape, x as i64 - g.dx + g.at[2] as i64, y as i64 - g.dy + g.at[3] as i64));
}

// `bits` with the row `y` of the region `g`, and the decoder after the
// row. `rows` has the reference at `shape`. `typical` tells that the
// row is typical, and `usual` tells that the adaptive pixels are in
// their usual places.
function refined_row(data: [u8], own s: Coder, own bits: u8[], rows: [u8], shape: Shape, g: Refine, y: i32, typical: boolean, usual: boolean): (u8[], Coder) {
  let stride = (g.width + 7) / 8;
  let ry = y as i64 - g.dy;
  let old = refine_slid(refine_slid(0, rows, shape, -1i64 - g.dx, ry), rows, shape, -g.dx, ry);
  let up = pixel(bits, stride, g.width, 0, y - 1);
  let left = 0;
  for x in 0..g.width {
    old = refine_slid(old, rows, shape, x as i64 + 1i64 - g.dx, ry);
    up = (up << 1 | pixel(bits, stride, g.width, x + 1, y - 1)) & 7;
    let d = old >> 4 & 1;
    if (!typical || old != 0 && old != 0x1ff) {
      let (first, second) = if (usual) { (up >> 2, old >> 8) } else { refine_moved(bits, rows, shape, g, x, y) };
      s = s.next(data, g.cx + refine_context(g.template, old, up | left << 3, first, second));
      d = s.bit;
    }
    left = d;
    if (d != 0) {
      let i = y * stride + (x >> 3);
      bits = bits.with(i, bits[i] | (0x80 >> (x & 7)) as u8);
    }
  }
  return (bits, s);
}

// The rows of the region `g`, and the decoder after them. `rows` has
// the reference at `shape`.
function refined_rows(data: [u8], own s: Coder, rows: [u8], shape: Shape, g: Refine): (u8[], Coder) {
  let bits = __alloc_u8((g.width + 7) / 8 * g.height);
  let usual = refine_is_usual(g);
  let same = 0;
  for y in 0..g.height {
    if (g.typical) {
      s = s.next(data, g.cx + REFINE_SAME[g.template]);
      same ^= s.bit;
    }
    let (more, after) = refined_row(data, s, bits, rows, shape, g, y, same != 0, usual);
    bits = more;
    s = after;
  }
  return (bits, s);
}
```

### `the segments`

```fern
<<the segments>>=
function u32_at(b: [u8], at: i32): i64 {
  return b[at] as i64 << 24 | b[at + 1] as i64 << 16 | b[at + 2] as i64 << 8 | b[at + 3] as i64;
}

struct Kinds { symbols: i32, text: i32, text_lossless: i32, patterns: i32, halftone: i32, halftone_lossless: i32, generic: i32, generic_lossless: i32, tables: i32, refinement: i32, refinement_lossless: i32, page: i32, end_of_page: i32, end_of_stripe: i32, end_of_file: i32, profiles: i32, extension: i32 }

// The type of each segment that the module reads or ignores.
const KINDS: Kinds = Kinds { symbols: 0, text: 6, text_lossless: 7, patterns: 16, halftone: 22, halftone_lossless: 23, generic: 38, generic_lossless: 39, tables: 53, refinement: 42, refinement_lossless: 43, page: 48, end_of_page: 49, end_of_stripe: 50, end_of_file: 51, profiles: 52, extension: 62 };

// The types of the segments that the module does not read: the
// intermediate text region, the intermediate halftone region, the
// intermediate generic region, the intermediate refinement region and
// the table of codes.
const NOT_READ: i32[] = [4, 20, 36, 40];

// A segment: its number, its type, the numbers of the segments that it
// refers to, its page, and the offset and the length of its data. A
// length of -1 is an unknown length. `open` tells that the header gave
// an unknown length.
struct Segment { number: i64, kind: i32, refers: i64[], page: i64, at: i32, length: i32, open: boolean }

// The count of the segments that a segment refers to, and the offset
// of their numbers from `at`. The count is in the high 3 bits of the
// byte at `at`, or in 4 bytes when those bits are 7. One bit for each
// segment, and one more, come after a count of 4 bytes.
function refers_count(b: [u8], at: i32): Result[(i32, i32), DecodeError] {
  let short = b[at] as i32 >> 5;
  if (short < 7) {
    return Ok((short, 1));
  }
  if (at + 4 > b.len()) {
    return Err(Truncated);
  }
  let count = u32_at(b, at) & 0x1fffffffi64;
  if (count > b.len() as i64) {
    return Err(Truncated);
  }
  return Ok((count as i32, 4 + (count as i32 + 8) / 8));
}

// The numbers of the segments that the segment `number` refers to, and
// the length of that part of the header at `at`.
function refers_at(b: [u8], at: i32, number: i64): Result[(i64[], i32), DecodeError] {
  let (count, first) = refers_count(b, at)?;
  let size = number_size(number);
  if (at as i64 + first as i64 + count as i64 * (size as i64) > b.len() as i64) {
    return Err(Truncated);
  }
  let out: i64[] = [];
  for k in 0..count {
    let p = at + first + k * size;
    out = out.append(if (size == 1) { b[p] as i64 } else if (size == 2) { b[p] as i64 << 8 | b[p + 1] as i64 } else { u32_at(b, p) });
  }
  return Ok((out, first + count * size));
}

// The count of the bytes of the number of a segment that the segment
// `number` refers to.
function number_size(number: i64): i32 {
  return if (number <= 256i64) { 1 } else if (number <= 65536i64) { 2 } else { 4 };
}

// The segment whose header is at `at`, with no offset of its data, and
// the offset after the header.
function header_at(b: [u8], at: i32): Result[(Segment, i32), DecodeError] {
  if (at + 6 > b.len()) {
    return Err(Truncated);
  }
  let number = u32_at(b, at);
  let flags = b[at + 4] as i32;
  let (refers, size) = refers_at(b, at + 5, number)?;
  let wide = (flags & 64) != 0;
  let page_at = at + 5 + size;
  let length_at = page_at + (if (wide) { 4 } else { 1 });
  if (length_at + 4 > b.len()) {
    return Err(Truncated);
  }
  let page = if (wide) { u32_at(b, page_at) } else { b[page_at] as i64 };
  let length = u32_at(b, length_at);
  if (length != 0xffffffffi64 && length > b.len() as i64) {
    return Err(Truncated);
  }
  let open = length == 0xffffffffi64;
  return Ok((Segment { number: number, kind: flags & 63, refers: refers, page: page, at: 0, length: if (open) { -1 } else { length as i32 }, open: open }, length_at + 4));
}

// The length of the data at `at` of a generic region with an unknown
// length. The code ends at the bytes FF AC, or at two 0 bytes for MMR
// data. The count of the rows is in the 4 bytes after them.
function open_length(b: [u8], at: i32): Result[i32, DecodeError] {
  if (at + 18 > b.len()) {
    return Err(Truncated);
  }
  let mmr = (b[at + 17] & 1u8) != 0u8;
  let first = if (mmr) { 0u8 } else { 0xffu8 };
  let second = if (mmr) { 0u8 } else { 0xacu8 };
  for p in at + 18..b.len() - 5 {
    if (b[p] == first && b[p + 1] == second) {
      return Ok(p + 6 - at);
    }
  }
  return Err(Truncated);
}

// `s` with the offset `at` of its data and with a known length.
function placed(b: [u8], s: Segment, at: i32): Result[Segment, DecodeError] {
  if (s.length >= 0) {
    return if (at + s.length > b.len()) { Err(Truncated) } else { Ok(Segment { ...s, at: at }) };
  }
  if (s.kind != KINDS.generic && s.kind != KINDS.generic_lossless) {
    return Err(BadSegment);
  }
  let length = open_length(b, at)?;
  return Ok(Segment { ...s, at: at, length: length });
}

const FILE_ID: u8[] = [0x97, 0x4a, 0x42, 0x32, 0x0d, 0x0a, 0x1a, 0x0a];

// `b` starts with the 8 bytes that start a JBIG2 file.
function is_file(b: [u8]): boolean {
  if (b.len() < 9) {
    return false;
  }
  for k in 0..8 {
    if (b[k] != FILE_ID[k]) {
      return false;
    }
  }
  return true;
}

// The segments of `b` from `at`, where the data of each segment follows
// its header.
function in_sequence(b: [u8], at: i32): Result[Segment[], DecodeError] {
  let out: Segment[] = [];
  let p = at;
  while (p < b.len()) {
    let (s, body) = header_at(b, p)?;
    let whole = placed(b, s, body)?;
    p = whole.at + whole.length;
    out = out.append(whole);
    if (whole.kind == KINDS.end_of_file) {
      break;
    }
  }
  return Ok(out);
}

// The segments of `b` from `at`, where the headers of all the segments
// come before the data of all the segments.
function headers_first(b: [u8], at: i32): Result[Segment[], DecodeError] {
  let heads: Segment[] = [];
  let p = at;
  while (heads.len() == 0 || heads[heads.len() - 1].kind != KINDS.end_of_file) {
    let (s, after) = header_at(b, p)?;
    heads = heads.append(s);
    p = after;
  }
  let out: Segment[] = [];
  for s in heads {
    let whole = placed(b, s, p)?;
    p += whole.length;
    out = out.append(whole);
  }
  return Ok(out);
}

// The segments of `b`: the data of a PDF stream, or a JBIG2 file. The
// byte after the 8 bytes that start a file has two flags: the bit 0 is
// the sequential organization, and the bit 1 is an unknown count of
// pages. A known count is in the next 4 bytes.
function segments_of(b: [u8]): Result[Segment[], DecodeError] {
  if (!is_file(b)) {
    return in_sequence(b, 0);
  }
  let flags = b[8] as i32;
  let at = if ((flags & 2) != 0) { 9 } else { 13 };
  return if ((flags & 1) != 0) { in_sequence(b, at) } else { headers_first(b, at) };
}
```

### `the symbols`

A symbol dictionary holds small bitmaps: usually one for each shape of a letter of the page. The symbols come in groups of one height, and each symbol of a group gives its width as a difference from the symbol before it. The pixels of a symbol have the code of a generic region, and all the symbols of a dictionary use the same contexts.

A dictionary can refer to other dictionaries. After the new symbols, runs of numbers tell which of all those symbols the dictionary exports.

A dictionary with refinement makes each new symbol from the symbols before it: the symbols of the dictionaries that it refers to, and its new symbols so far. A new symbol is a refinement of one symbol, or it is a small text region of some symbols.

```fern
<<the symbols>>=
// The symbols of a dictionary: the width, the height and the offset of
// the rows of each symbol in `bits`.
struct Symbols { width: i32[], height: i32[], at: i32[], bits: u8[] }

// What a later segment can refer to, and the number of its segment.
// `kind` is the type of the segment. A symbol dictionary has the
// symbols that it exports. The symbols of a pattern dictionary are its
// patterns, and a table of codes has its one table in `codes`.
struct Dictionary { number: i64, symbols: Symbols, kind: i32, codes: Codes[] }

function no_symbols(): Symbols {
  return Symbols { width: [], height: [], at: [], bits: [] };
}

// `g` with one more symbol.
function (own g: Symbols) with_symbol(width: i32, height: i32, rows: [u8]): Symbols {
  let Symbols { width: widths, height: heights, at, bits } = g;
  let start = bits.len();
  return Symbols { width: widths.append(width), height: heights.append(height), at: at.append(start), bits: bits.concat(rows) };
}

// `g` with the symbols of `more` after its symbols.
function (own g: Symbols) with_all(more: Symbols): Symbols {
  let Symbols { width, height, at, bits } = g;
  let start = bits.len();
  for k in 0..more.at.len() {
    at = at.append(start + more.at[k]);
  }
  return Symbols { width: width.concat(more.width), height: height.concat(more.height), at: at, bits: bits.concat(more.bits) };
}

// The rectangle of the symbol `k` in the rows of `g`.
function (g: Symbols) shape(k: i32): Shape {
  return Shape { at: g.at[k], width: g.width[k], height: g.height[k] };
}

// `g` with the pixels of each symbol from the symbol `first`. `rows` has
// those symbols side by side in rows of `total` pixels.
function (own g: Symbols) with_cut(rows: [u8], first: i32, total: i32): Symbols {
  let Symbols { width, height, at, bits } = g;
  let x = 0;
  for k in first..at.len() {
    let stride = (width[k] + 7) / 8;
    for y in 0..height[k] {
      for i in 0..stride {
        let keep = 0xff00 >> (width[k] - 8 * i).min(8) & 0xff;
        bits = bits.with(at[k] + y * stride + i, (eight(rows, y * ((total + 7) / 8), total, x + 8 * i) & keep) as u8);
      }
    }
    x += width[k];
  }
  return Symbols { width: width, height: height, at: at, bits: bits };
}

// The work of a copy of the symbols `g`.
function (g: Symbols) work(): i64 {
  return 64i64 * (g.at.len() as i64) + 8i64 * (g.bits.len() as i64);
}

struct SymbolContexts { height: i32, width: i32, run: i32, instances: i32, text: i32 }

// The offsets of the contexts of a symbol dictionary after the
// contexts of the pixels: the contexts of a difference of height, of a
// difference of width, of a run of the exports, and of the count of
// the instances of a symbol. A dictionary with refinement has the
// contexts of a text region at `text`. A dictionary with no refinement
// has no contexts from `instances`.
const SYMBOL_CX: SymbolContexts = SymbolContexts { height: 65536, width: 66048, run: 66560, instances: 67072, text: 67584 };

// The fields of the flags of a symbol dictionary with the Huffman
// code, for `chosen`: the tables of a difference of height, of a
// difference of width, of the size of a bitmap, and of the count of
// the instances of a symbol.
const SYMBOL_CHOICE: i32[] = [2, 3, 4, 5, -1, 0, 4, 3, 2, 3, -1, 0, 6, 1, 1, 0, -1, -1, 7, 1, 1, 0, -1, -1];

// The place of the table of the size of a bitmap in the tables of a
// symbol dictionary.
const BITMAP_CODES: i32 = 4;

// The header of a symbol dictionary. `template` and `at` are for the
// pixels of its symbols. `refined` tells that the dictionary makes
// each symbol from other symbols, and `change` and `places` are the
// template and the adaptive pixels of its refinements. `inputs` is the
// count of the symbols of the dictionaries that it refers to.
// `exported` and `fresh` are the count of the symbols that it exports
// and the count of its new symbols. The number of a symbol has
// `length` bits. The code starts at `from`.
//
// A dictionary with the Huffman code has its tables in `codes`, in the
// order of the contexts from `SYMBOL_CX.height`, and then the table at
// `BITMAP_CODES`. `joined` has the tables of the text region that
// makes a symbol.
struct SymbolHead { template: i32, at: i32[], refined: boolean, change: i32, places: i32[], inputs: i64, exported: i64, fresh: i64, length: i32, from: i32, codes: Codes[], joined: Codes[] }

// The tables of a symbol dictionary with the flags `flags`, and the
// tables of the text region that makes a symbol. A dictionary with the
// arithmetic code has no tables.
function symbol_tables(flags: i32, user: [Codes]): Result[(Codes[], Codes[]), DecodeError] {
  if ((flags & 1) == 0) {
    return Ok(([], []));
  }
  let f = chosen(flags, SYMBOL_CHOICE, user)?;
  let codes = [f[0], f[1], standard(1)?, f[3], f[2]];
  if ((flags & 2) == 0) {
    return Ok((codes, []));
  }
  let move = standard(15)?;
  return Ok((codes, [standard(11)?, standard(6)?, standard(8)?, plain(0)?, plain(1)?, move, move, move, move, standard(1)?]));
}

// The header of the symbol dictionary `s`, which refers to
// dictionaries with `inputs` symbols and to the tables `user`. The
// module does not read a dictionary that starts with the contexts of a
// different dictionary. A dictionary with the Huffman code has no
// template and no adaptive pixels for its symbols.
function symbol_head(b: [u8], s: Segment, inputs: i64, user: [Codes]): Result[SymbolHead, DecodeError] {
  if (s.length < 2) {
    return Err(BadSegment);
  }
  let flags = b[s.at] as i32 << 8 | b[s.at + 1] as i32;
  if ((flags & 0x0100) != 0) {
    return Err(Unsupported);
  }
  let coded = flags & 1;
  let template = (flags >> 10 & 3) * (1 - coded);
  let refined = (flags & 2) != 0;
  let change = if (refined) { flags >> 12 & 1 } else { 1 };
  let places = s.at + 2 + 2 * AT_COUNT[template] * (1 - coded);
  let from = places + 4 * (1 - change);
  if (from + 8 > s.at + s.length) {
    return Err(BadSegment);
  }
  let fresh = u32_at(b, from + 4);
  if (refined && inputs + fresh > 0x3fffffffi64) {
    return Err(TooLarge);
  }
  let at = if (coded == 0) { adaptive(b, s.at + 2, template)? } else { usual_places(0) };
  let (codes, joined) = symbol_tables(flags, user)?;
  return Ok(SymbolHead { template: template, at: at, refined: refined, change: change, places: refine_places(b, places, change)?, inputs: inputs, exported: u32_at(b, from), fresh: fresh, length: id_length(inputs + fresh).max(coded), from: from + 8, codes: codes, joined: joined });
}

// `s` after a number of the symbol dictionary of `head`, and the
// number. `cx` is the offset of the contexts of the number in the
// arithmetic code.
function dictionary_number(b: [u8], own s: Coder, head: SymbolHead, cx: i32): Result[(Coder, Option[i64]), DecodeError] {
  if (head.codes.len() == 0) {
    return Ok(integer(b, s, cx));
  }
  return s.coded(b, head.codes[cx - SYMBOL_CX.height >> 9]);
}

// The text region that makes a symbol of `width` by `height` pixels
// from `count` instances of the symbols so far.
function joined_text(head: SymbolHead, width: i32, height: i32, count: i64): Text {
  return Text { width: width, height: height, strips: 1, corner: 1, transposed: false, op: OP_OR, fill: 0, offset: 0i64, count: count, length: head.length, from: 0, refined: true, change: head.change, places: head.places, cx: SYMBOL_CX.text, ids: SYMBOL_CX.text + TEXT_CX.id, codes: head.joined };
}

// The decoder, the symbols so far and the work so far.
struct Making { s: Coder, out: Symbols, used: i64 }

// The rows of a symbol of `width` by `height` pixels, and the decoder
// after them. A symbol of no pixels has no rows. With the Huffman
// code, the pixels of a symbol come after all the symbols of its
// height, and the rows are white until then.
function symbol_rows(b: [u8], own s: Coder, head: SymbolHead, width: i32, height: i32): (u8[], Coder) {
  if (width == 0 || height == 0 || head.codes.len() > 0) {
    return (__alloc_u8((width + 7) / 8 * height), s);
  }
  return generic_rows(b, s, Generic { width: width, height: height, template: head.template, typical: false, at: head.at });
}

// `m` with a symbol of `width` by `height` pixels that is a refinement
// of one symbol. The code has the number of that symbol, and the place
// of the new symbol on it.
function with_refined(b: [u8], own m: Making, head: SymbolHead, width: i32, height: i32): Result[Making, DecodeError] {
  let Making { s, out, used } = m;
  let t = joined_text(head, width, height, 1i64);
  let (c1, id) = symbol_id(b, s, t)?;
  let (c2, x) = c1.number(b, t, TEXT_CX.dx)?;
  let (c3, y) = c2.number(b, t, TEXT_CX.dy)?;
  let Some(dx) = x else {
    return Err(BadData);
  };
  let Some(dy) = y else {
    return Err(BadData);
  };
  if (id >= out.at.len() as i64) {
    return Err(BadData);
  }
  let (c4, after) = sized(b, c3, t.codes)?;
  let g = Refine { width: width, height: height, template: head.change, typical: false, at: head.places, dx: dx, dy: dy, cx: t.cx + TEXT_CX.pixels };
  let (rows, c5) = refined_rows(b, c4, out.bits, out.shape(id as i32), g);
  return Ok(Making { s: c5.at_bit(after), out: out.with_symbol(width, height, rows), used: used });
}

// `m` with a symbol of `width` by `height` pixels that is a text
// region of `count` instances of the symbols so far.
function with_joined(b: [u8], own m: Making, head: SymbolHead, width: i32, height: i32, count: i64, limit: i64): Result[Making, DecodeError] {
  let Making { s, out, used } = m;
  let (rows, after, work) = text_strips(b, s, joined_text(head, width, height, count), out, used, limit)?;
  return Ok(Making { s: after, out: out.with_symbol(width, height, rows), used: work });
}

// `m` with a symbol of a dictionary with refinement. The count of the
// instances of the symbol is first in the code. One instance is a
// refinement of a symbol, and more instances are a text region.
function with_made(b: [u8], own m: Making, head: SymbolHead, width: i32, height: i32, limit: i64): Result[Making, DecodeError] {
  let Making { s, out, used } = m;
  let (after, n) = dictionary_number(b, s, head, SYMBOL_CX.instances)?;
  let Some(count) = n else {
    return Err(BadData);
  };
  if (count < 1i64) {
    return Err(BadData);
  }
  let next = Making { s: after, out: out, used: used };
  if (count == 1i64) {
    return with_refined(b, next, head, width, height);
  }
  return with_joined(b, next, head, width, height, count, limit);
}

// `m` with one more symbol of `width` by `height` pixels.
function with_new(b: [u8], own m: Making, head: SymbolHead, width: i32, height: i32, limit: i64): Result[Making, DecodeError] {
  if (head.refined) {
    return with_made(b, m, head, width, height, limit);
  }
  let Making { s, out, used } = m;
  let (rows, next) = symbol_rows(b, s, head, width, height);
  return Ok(Making { s: next, out: out.with_symbol(width, height, rows), used: used });
}

// `m` after the bitmap of the symbols of the height `height` from the
// symbol `first`, for a dictionary with the Huffman code and no
// refinement. The bitmap has those symbols side by side, and it starts
// at a byte. The count of its bytes is before it. The count 0 is a
// bitmap with no compression, and a different count is MMR data.
function with_class(b: [u8], own m: Making, head: SymbolHead, first: i32, height: i32, limit: i64): Result[Making, DecodeError] {
  let Making { s, out, used } = m;
  let (c, v) = s.coded(b, head.codes[BITMAP_CODES])?;
  let Some(size) = v else {
    return Err(BadData);
  };
  let total = 0i64;
  for k in first..out.at.len() {
    total += out.width[k] as i64;
  }
  let work = spent(used, total * (height as i64), limit)?;
  let from = c.pos + 7i64 >> 3;
  let length = if (size == 0i64) { (total + 7i64) / 8i64 * (height as i64) } else { size };
  if (size < 0i64 || from + length > c.end as i64) {
    return Err(BadData);
  }
  if (total > 0x7fffffffi64) {
    return Err(TooLarge);
  }
  let after = c.at_bit(8i64 * (from + length));
  if (size == 0i64) {
    return Ok(Making { s: after, out: out.with_cut(b[from as i32:(from + length) as i32], first, total as i32), used: work });
  }
  let (rows, _) = mmr_rows(b, from as i32, (from + length) as i32, total as i32, height)?;
  return Ok(Making { s: after, out: out.with_cut(rows, first, total as i32), used: work });
}

// `m` after the symbols of the height `height`. The value "out of
// band" ends them.
function class_symbols(b: [u8], own m: Making, head: SymbolHead, height: i32, limit: i64): Result[Making, DecodeError] {
  let width = 0i64;
  let first = m.out.at.len();
  let more = true;
  while (more) {
    let Making { s, out, used } = m;
    let (after, delta) = dictionary_number(b, s, head, SYMBOL_CX.width)?;
    match (delta) {
      Some(d) => {
        width += d;
        if (width < 0i64 || width > 0x7fffffffi64 || out.at.len() as i64 >= head.inputs + head.fresh) {
          return Err(BadData);
        }
        let work = spent(used, symbol_work(width as i32, height), limit)?;
        m = with_new(b, Making { s: after, out: out, used: work }, head, width as i32, height, limit)?;
      },
      None => {
        more = false;
        m = Making { s: after, out: out, used: used };
      }
    }
  }
  if (head.codes.len() > 0 && !head.refined) {
    return with_class(b, m, head, first, height, limit);
  }
  return Ok(m);
}

// The count of the contexts of the dictionary of `head`. A dictionary
// with the Huffman code has contexts for the pixels of a refinement
// only.
function symbol_contexts(head: SymbolHead): i32 {
  let coded = head.codes.len() > 0;
  if (!head.refined) {
    return if (coded) { 0 } else { SYMBOL_CX.instances };
  }
  return SYMBOL_CX.text + TEXT_CX.id + (if (coded) { 0 } else { 1 << head.length });
}

// The symbols `inputs` and then the new symbols of the dictionary `s`,
// the decoder after them, and the work after them.
function new_symbols(b: [u8], s: Segment, head: SymbolHead, inputs: Symbols, used: i64, limit: i64): Result[Making, DecodeError] {
  let count = symbol_contexts(head);
  let start = spent(used, inputs.work() + (count - SYMBOL_CX.instances).max(0) as i64, limit)?;
  let m = Making { s: coder(b, head.from, s.at + s.length, count), out: no_symbols().with_all(inputs), used: start };
  let height = 0i64;
  while (m.out.at.len() as i64 < head.inputs + head.fresh) {
    let Making { s: c, out, used: before } = m;
    let (after, delta) = dictionary_number(b, c, head, SYMBOL_CX.height)?;
    let Some(d) = delta else {
      return Err(BadData);
    };
    height += d;
    if (height < 0i64 || height > 0x7fffffffi64) {
      return Err(BadData);
    }
    let work = spent(before, symbol_work(0, 0), limit)?;
    m = class_symbols(b, Making { s: after, out: out, used: work }, head, height as i32, limit)?;
  }
  return Ok(m);
}

// `m` with a copy of each symbol of `all` from the number `from` up to
// the number `to`.
function with_copies(own m: Making, all: Symbols, from: i64, to: i64, limit: i64): Result[Making, DecodeError] {
  let Making { s, out, used } = m;
  let id = from;
  while (id < to) {
    let k = id as i32;
    used = spent(used, symbol_work(all.width[k], all.height[k]), limit)?;
    let at = all.at[k];
    out = out.with_symbol(all.width[k], all.height[k], all.bits[at:at + (all.width[k] + 7) / 8 * all.height[k]]);
    id += 1i64;
  }
  return Ok(Making { s: s, out: out, used: used });
}

// The symbols that a dictionary exports, and the work after them.
// `all` has the symbols of the dictionaries that the segment refers
// to, and then its new symbols. Runs of symbols alternate: the
// dictionary does not export the symbols of the first run, and it
// exports the symbols of the second run.
function exported(b: [u8], own s: Coder, all: Symbols, head: SymbolHead, used: i64, limit: i64): Result[(Symbols, i64), DecodeError] {
  let total = all.at.len() as i64;
  let m = Making { s: s, out: no_symbols(), used: used };
  let index = 0i64;
  let keep = false;
  while (index < total) {
    let Making { s: c, out, used: before } = m;
    let (after, run) = dictionary_number(b, c, head, SYMBOL_CX.run)?;
    let Some(n) = run else {
      return Err(BadData);
    };
    if (n < 0i64 || index + n > total) {
      return Err(BadData);
    }
    let work = spent(before, symbol_work(0, 0), limit)?;
    m = with_copies(Making { s: after, out: out, used: work }, all, index, if (keep) { index + n } else { index }, limit)?;
    index += n;
    keep = !keep;
  }
  let Making { out: symbols, used: work, .. } = m;
  if (symbols.at.len() as i64 > head.exported) {
    return Err(BadData);
  }
  return Ok((symbols, work));
}
```

### `the text region`

A text region puts symbols on a rectangle. The symbols come in strips: rows of the region, or columns for a transposed region. Each symbol gives its place along the strip as a difference from the symbol before it. The size of that symbol moves the place also. The number of a symbol counts through the symbols of each dictionary that the segment refers to.

In a region with refinement, an instance can paint a refinement of its symbol. The code then has the change of the size of the symbol and the move of its place, and then the pixels.

```fern
<<the text region>>=
struct TextContexts { strip: i32, first: i32, next: i32, row: i32, refined: i32, dw: i32, dh: i32, dx: i32, dy: i32, pixels: i32, id: i32 }

// The offsets of the contexts of a text region. The first three are
// for the place of a strip, of its first symbol and of each other
// symbol. `row` is for the row in a strip. `refined` is for the number
// that tells that an instance refines its symbol. The next four are
// for the change of the size of that symbol and for the move of its
// place. `pixels` is for the pixels of a refinement, and `id` is for
// the number of a symbol. A region with no refinement has the contexts
// of the number of a symbol at `refined`.
const TEXT_CX: TextContexts = TextContexts { strip: 0, first: 512, next: 1024, row: 1536, refined: 2048, dw: 2560, dh: 3072, dx: 3584, dy: 4096, pixels: 4608, id: 12800 };

// The fields of the flags of a text region with the Huffman code, for
// `chosen`: the tables of the place of the first symbol of a strip, of
// each other symbol and of a strip, the four tables of a refinement,
// and the table of the size of the pixels of a refinement.
const TEXT_CHOICE: i32[] = [
  0, 3, 6, 7, -1, 0, 2, 3, 8, 9, 10, 0, 4, 3, 11, 12, 13, 0, 6, 3, 14, 15, -1, 0, 8, 3, 14, 15, -1, 0, 10, 3, 14, 15, -1, 0,
  12, 3, 14, 15, -1, 0, 14, 1, 1, 0, -1, -1,
];

// The place of the table of the size of the pixels of a refinement in
// the tables of a text region, and the place of the table of the
// numbers of the symbols.
const SIZE_CODES: i32 = 9;

const ID_CODES: i32 = 10;

// A text region. `strips` is the count of the rows of a strip, and
// `corner` is the corner of a symbol that its place gives. `op` paints
// a symbol, and `fill` is the value of the pixels at the start. Each
// difference between two symbols gets `offset`. `count` is the count
// of the symbols, and the number of a symbol has `length` bits. The
// code starts at `from`.
//
// `refined` tells that an instance can refine its symbol, and `change`
// and `places` are the template and the adaptive pixels of such a
// refinement. The contexts are at `cx`, and the contexts of the number
// of a symbol are at `ids`.
//
// A region with the Huffman code has its tables in `codes`. The table
// of a number is at the offset of its contexts divided by 512, and the
// last two tables are at `SIZE_CODES` and at `ID_CODES`. With no table
// at `ID_CODES`, the number of a symbol is `length` bits of the data.
struct Text { width: i32, height: i32, strips: i32, corner: i32, transposed: boolean, op: i32, fill: i32, offset: i64, count: i64, length: i32, from: i32, refined: boolean, change: i32, places: i32[], cx: i32, ids: i32, codes: Codes[] }

// The count of the bits of the number of a symbol, for `count` symbols.
function id_length(count: i64): i32 {
  let n = 0;
  let most = 1i64;
  while (most < count) {
    most <<= 1;
    n += 1;
  }
  return n;
}

// The tables of a text region with the Huffman code and the flags
// `flags`, with no table of the numbers of the symbols. A strip has
// `1 << log` rows. The row in a strip and the bit that tells that an
// instance refines its symbol have no code: they are bits of the data.
function text_tables(flags: i32, log: i32, user: [Codes]): Result[Codes[], DecodeError] {
  let f = chosen(flags, TEXT_CHOICE, user)?;
  return Ok([f[2], f[0], f[1], plain(log)?, plain(1)?, f[3], f[4], f[5], f[6], f[7]]);
}

// The header of the text region `s` at the place `p`, for `symbols`
// symbols. `user` has the tables of codes that the segment refers to.
// A region with the Huffman code has two more bytes of flags, and the
// table of the numbers of its symbols is at the start of its code.
function text_head(b: [u8], s: Segment, p: Place, symbols: i64, user: [Codes]): Result[Text, DecodeError] {
  if (s.length < 23) {
    return Err(BadSegment);
  }
  let flags = b[s.at + 17] as i32 << 8 | b[s.at + 18] as i32;
  if (symbols > 0x3fffffffi64) {
    return Err(TooLarge);
  }
  let coded = flags & 1;
  let refined = (flags & 2) != 0;
  let change = if (refined) { flags >> 15 } else { 1 };
  let places = s.at + 19 + 2 * coded;
  let count = places + 4 * (1 - change);
  if (count + 4 > s.at + s.length) {
    return Err(BadSegment);
  }
  let codes: Codes[] = [];
  if (coded == 1) {
    codes = text_tables(b[s.at + 19] as i32 << 8 | b[s.at + 20] as i32, flags >> 2 & 3, user)?;
  }
  let offset = ((flags >> 10 & 31 ^ 16) - 16) as i64;
  return Ok(Text { width: p.width, height: p.height, strips: 1 << (flags >> 2 & 3), corner: flags >> 4 & 3, transposed: (flags & 64) != 0, op: flags >> 7 & 3, fill: flags >> 9 & 1, offset: offset, count: u32_at(b, count), length: id_length(symbols), from: count + 4, refined: refined, change: change, places: refine_places(b, places, change)?, cx: 0, ids: if (refined) { TEXT_CX.id } else { TEXT_CX.refined }, codes: codes });
}

// `s` after a number of the text region `t`, and the number. `cx` is
// the offset of the contexts of the number in the arithmetic code.
function (own s: Coder) number(b: [u8], t: Text, cx: i32): Result[(Coder, Option[i64]), DecodeError] {
  if (t.codes.len() == 0) {
    return Ok(integer(b, s, t.cx + cx));
  }
  return s.coded(b, t.codes[cx >> 9]);
}

// `s` after the number of a symbol of the text region `t`, and the
// number.
function symbol_id(b: [u8], own s: Coder, t: Text): Result[(Coder, i64), DecodeError] {
  if (t.codes.len() == 0) {
    return Ok(identifier(b, s, t.ids, t.length));
  }
  if (t.codes.len() == ID_CODES) {
    return s.raw(b, t.length);
  }
  let (after, v) = s.coded(b, t.codes[ID_CODES])?;
  return Ok((after, v.unwrap_or(0i64)));
}

// For the codes from 31 that give the lengths of the codes of the
// symbols: the count of the bits after the code, and the least count of
// the symbols that the code gives a length to.
const RUN_BITS: i32[] = [0, 2, 3, 7];

const RUN_FIRST: i32[] = [1, 3, 3, 11];

// `s` after the lengths of the codes of `count` symbols, and the
// lengths. The table `runs` has 35 codes. A code up to 31 is the
// length of one symbol. The code 32 gives the length before it to 3
// symbols or more. The codes 33 and 34 give the length 0 to a run of
// symbols: such a symbol has no code.
function run_lengths(b: [u8], own s: Coder, runs: Codes, count: i32): Result[(Coder, i32[]), DecodeError] {
  let out: i32[] = [];
  while (out.len() < count) {
    let (c1, v) = s.coded(b, runs)?;
    let code = v.unwrap_or(0i64) as i32;
    let (c2, more) = c1.raw(b, RUN_BITS[(code - 31).max(0)])?;
    s = c2;
    let n = RUN_FIRST[(code - 31).max(0)] + more as i32;
    if (out.len() + n > count || code == 32 && out.len() == 0) {
      return Err(BadData);
    }
    let length = if (code < 32) { code } else if (code == 32) { out[out.len() - 1] } else { 0 };
    for _ in 0..n {
      out = out.append(length);
    }
  }
  return Ok((s, out));
}

// `s` after the table of the numbers of `count` symbols, which is at
// the start of the code of a text region with the Huffman code, and
// the table. First are the lengths of the 35 codes of `run_lengths` in
// 4 bits each. The code of the region starts at the next byte.
function symbol_codes(b: [u8], own s: Coder, count: i32): Result[(Coder, Codes), DecodeError] {
  let sizes: i32[] = [];
  let low: i64[] = [];
  for k in 0..35 {
    let (after, n) = s.raw(b, 4)?;
    s = after;
    sizes = sizes.append(n as i32);
    low = low.append(k as i64);
  }
  let (c, lengths) = run_lengths(b, s, codes_of(sizes, low, __alloc_i32(35), -1, -1)?, count)?;
  let ids: i64[] = [];
  for k in 0..count {
    ids = ids.append(k as i64);
  }
  let from = c.pos + 7i64 >> 3 << 3;
  return Ok((c.at_bit(from), codes_of(lengths, ids, __alloc_i32(count), -1, -1)?));
}

// The decoder `s` at the start of the pixels of a refinement, and the
// bit of the data after them. With the Huffman code, the count of the
// bytes of the pixels is before them. The pixels start at a byte, and
// the arithmetic decoder starts again there.
function sized(b: [u8], own s: Coder, codes: [Codes]): Result[(Coder, i64), DecodeError] {
  if (codes.len() == 0) {
    let pos = s.pos;
    return Ok((s, pos));
  }
  let (c, v) = s.coded(b, codes[SIZE_CODES])?;
  let Some(size) = v else {
    return Err(BadData);
  };
  let from = c.pos + 7i64 >> 3;
  if (size < 0i64 || from + size > c.end as i64) {
    return Err(BadData);
  }
  return Ok((c.restarted(b, from as i32), 8i64 * (from + size)));
}

// The decoder, the rows of the region and the work so far. `placed`
// is the count of the symbols so far. `top` is the row of the strip,
// and `first` is the place of the first symbol of the strip.
struct Writing { s: Coder, bits: u8[], used: i64, placed: i64, top: i64, first: i64 }

// `w` after a number of the text region `t`, and the number. `cx` is
// the offset of the contexts of the number.
function (own w: Writing) read(b: [u8], t: Text, cx: i32): Result[(Writing, Option[i64]), DecodeError] {
  let Writing { s, bits, used, placed, top, first } = w;
  let (after, v) = s.number(b, t, cx)?;
  return Ok((Writing { s: after, bits: bits, used: used, placed: placed, top: top, first: first }, v));
}

// The place of a symbol is the place of its far side along the strip:
// its right side, or its bottom side for a transposed region.
function from_far_side(t: Text): boolean {
  return if (t.transposed) { (t.corner & 1) == 0 } else { (t.corner & 2) != 0 };
}

// The column and the row of a symbol of `width` by `height` pixels. Its
// place is `along` the strip and `across` it. The bit 1 of the corner
// is the right side, and the bit 0 is the top side.
function corner_of(t: Text, width: i32, height: i32, along: i64, across: i64): (i64, i64) {
  let x = if (t.transposed) { across } else { along };
  let y = if (t.transposed) { along } else { across };
  let left = if ((t.corner & 2) != 0) { x - width as i64 + 1i64 } else { x };
  return (left, if ((t.corner & 1) == 0) { y - height as i64 + 1i64 } else { y });
}

// The column and the row of a symbol of `width` by `height` pixels at
// the place `cur` along the strip and `across` it, and the place after
// the symbol.
function place_of(t: Text, width: i32, height: i32, cur: i64, across: i64): (i64, i64, i64) {
  let extent = (if (t.transposed) { height } else { width }) as i64 - 1i64;
  let (x, y) = corner_of(t, width, height, if (from_far_side(t)) { cur + extent } else { cur }, across);
  return (x, y, cur + extent);
}

// How an instance refines its symbol: the difference of the width and
// of the height, and the move of the place.
struct Change { dw: i64, dh: i64, dx: i64, dy: i64 }

// The change of the four numbers. The value "out of band" is not valid
// for them.
function change_from(dw: Option[i64], dh: Option[i64], dx: Option[i64], dy: Option[i64]): Result[Change, DecodeError] {
  let Some(w) = dw else {
    return Err(BadData);
  };
  let Some(h) = dh else {
    return Err(BadData);
  };
  let Some(x) = dx else {
    return Err(BadData);
  };
  let Some(y) = dy else {
    return Err(BadData);
  };
  return Ok(Change { dw: w, dh: h, dx: x, dy: y });
}

// `s` after the numbers that tell how an instance refines its symbol,
// and the change. `None` is an instance that paints its symbol as it
// is.
function change_of(b: [u8], own s: Coder, t: Text): Result[(Coder, Option[Change]), DecodeError] {
  if (!t.refined) {
    return Ok((s, None));
  }
  let (c0, v) = s.number(b, t, TEXT_CX.refined)?;
  let Some(flag) = v else {
    return Err(BadData);
  };
  if (flag == 0i64) {
    return Ok((c0, None));
  }
  let (c1, dw) = c0.number(b, t, TEXT_CX.dw)?;
  let (c2, dh) = c1.number(b, t, TEXT_CX.dh)?;
  let (c3, dx) = c2.number(b, t, TEXT_CX.dx)?;
  let (c4, dy) = c3.number(b, t, TEXT_CX.dy)?;
  return Ok((c4, Some(change_from(dw, dh, dx, dy)?)));
}

// The refinement that makes the symbol of an instance from the symbol
// `k` of `all`, with the change `g`. The reference moves by half of
// each difference of the size, and by the move of `g`.
function refine_of(t: Text, all: Symbols, k: i32, g: Change): Result[Refine, DecodeError] {
  let width = all.width[k] as i64 + g.dw;
  let height = all.height[k] as i64 + g.dh;
  if (width < 0i64 || width > 0x7fffffffi64 || height < 0i64 || height > 0x7fffffffi64) {
    return Err(BadData);
  }
  return Ok(Refine { width: width as i32, height: height as i32, template: t.change, typical: false, at: t.places, dx: (g.dw >> 1) + g.dx, dy: (g.dh >> 1) + g.dy, cx: t.cx + TEXT_CX.pixels });
}

// `w` with the symbol `k` of `all` after the refinement of the change
// `g`, at the place `cur` along the strip and `across` it, and the
// place after the symbol.
function with_changed(b: [u8], own w: Writing, t: Text, all: Symbols, k: i32, g: Change, cur: i64, across: i64, limit: i64): Result[(Writing, i64), DecodeError] {
  let Writing { s, bits, used, placed, top, first } = w;
  let r = refine_of(t, all, k, g)?;
  let work = spent(used, symbol_work(r.width, r.height), limit)?;
  let (c, next) = sized(b, s, t.codes)?;
  let (rows, after) = refined_rows(b, c, all.bits, all.shape(k), r);
  let (x, y, end) = place_of(t, r.width, r.height, cur, across);
  let out = drawn(bits, t.width, t.height, rows, Shape { at: 0, width: r.width, height: r.height }, x, y, t.op);
  return Ok((Writing { s: after.at_bit(next), bits: out, used: work, placed: placed + 1i64, top: top, first: first }, end));
}

// `w` with the symbol `k` of `all` at the place `cur` along the strip
// and `across` it, and the place after the symbol.
function with_plain(own w: Writing, t: Text, all: Symbols, k: i32, cur: i64, across: i64, limit: i64): Result[(Writing, i64), DecodeError] {
  let Writing { s, bits, used, placed, top, first } = w;
  let work = spent(used, symbol_work(all.width[k], all.height[k]), limit)?;
  let (x, y, end) = place_of(t, all.width[k], all.height[k], cur, across);
  let out = drawn(bits, t.width, t.height, all.bits, all.shape(k), x, y, t.op);
  return Ok((Writing { s: s, bits: out, used: work, placed: placed + 1i64, top: top, first: first }, end));
}

// `w` with one symbol at the place `cur` along the strip, and the place
// after the symbol.
function with_instance(b: [u8], own w: Writing, t: Text, all: Symbols, cur: i64, limit: i64): Result[(Writing, i64), DecodeError] {
  let (w1, v) = if (t.strips > 1) { w.read(b, t, TEXT_CX.row)? } else { (w, Some(0i64)) };
  let Some(row) = v else {
    return Err(BadData);
  };
  let Writing { s, bits, used, placed, top, first } = w1;
  let (c1, id) = symbol_id(b, s, t)?;
  if (id >= all.at.len() as i64) {
    return Err(BadData);
  }
  let (c2, how) = change_of(b, c1, t)?;
  let next = Writing { s: c2, bits: bits, used: used, placed: placed, top: top, first: first };
  match (how) {
    Some(g) => {
      return with_changed(b, next, t, all, id as i32, g, cur, top + row, limit);
    },
    None => {
      return with_plain(next, t, all, id as i32, cur, top + row, limit);
    }
  }
}

// `w` after one strip. The value "out of band" ends the symbols of a
// strip. The code has a number after the last symbol of the region
// also.
function with_strip(b: [u8], own w: Writing, t: Text, all: Symbols, limit: i64): Result[Writing, DecodeError] {
  let (w1, dt) = w.read(b, t, TEXT_CX.strip)?;
  let Some(down) = dt else {
    return Err(BadData);
  };
  let (w2, df) = w1.read(b, t, TEXT_CX.first)?;
  let Some(along) = df else {
    return Err(BadData);
  };
  let cur = w2.first + along;
  let top = w2.top + down * (t.strips as i64);
  let now = Writing { ...w2, top: top, first: cur };
  let more = true;
  while (more) {
    let (next, end) = with_instance(b, now, t, all, cur, limit)?;
    let (after, gap) = next.read(b, t, TEXT_CX.next)?;
    now = after;
    more = gap.is_some() && now.placed < t.count;
    cur = end + gap.unwrap_or(0i64) + t.offset;
  }
  return Ok(now);
}

// The rows of the text region `t` from the code of the decoder `c`,
// the decoder after them, and the work after them.
function text_strips(b: [u8], own c: Coder, t: Text, all: Symbols, used: i64, limit: i64): Result[(u8[], Coder, i64), DecodeError] {
  let (first, v) = c.number(b, t, TEXT_CX.strip)?;
  let Some(start) = v else {
    return Err(BadData);
  };
  let Bitmap { bits: rows, .. } = blank(t.width, t.height, t.fill);
  let w = Writing { s: first, bits: rows, used: used, placed: 0i64, top: -(start * (t.strips as i64)), first: 0i64 };
  while (w.placed < t.count) {
    w = with_strip(b, w, t, all, limit)?;
  }
  let Writing { s, bits, used: work, .. } = w;
  return Ok((bits, s, work));
}
```

### `the halftone region`

A pattern dictionary has one bitmap with its patterns from left to right. The first adaptive pixel of that bitmap is one pattern to the left of the pixel.

The numbers of the patterns of a halftone region are a picture with a number of some bits for each place of the grid. The data has one bitmap for each bit, from the high bit. Each bitmap after the first one is the XOR of two bits: its bit and the bit above.

```fern
<<the halftone region>>=
// The header of a pattern dictionary: its code, its template, the size
// of a pattern and the count of the patterns.
struct PatternHead { mmr: boolean, template: i32, width: i32, height: i32, count: i32 }

// The header of the pattern dictionary `s`.
function pattern_head(b: [u8], s: Segment): Result[PatternHead, DecodeError] {
  if (s.length < 7 || b[s.at + 1] == 0u8 || b[s.at + 2] == 0u8) {
    return Err(BadSegment);
  }
  let flags = b[s.at] as i32;
  let width = b[s.at + 1] as i32;
  let count = u32_at(b, s.at + 3) + 1i64;
  if (count * (width as i64) > 0x7fffffffi64) {
    return Err(TooLarge);
  }
  return Ok(PatternHead { mmr: (flags & 1) != 0, template: flags >> 1 & 3, width: width, height: b[s.at + 2] as i32, count: count as i32 });
}

// The bitmap of the pattern dictionary `s`.
function pattern_bits(b: [u8], s: Segment, h: PatternHead): Result[u8[], DecodeError] {
  let end = s.at + s.length;
  if (h.mmr) {
    let (rows, _) = mmr_rows(b, s.at + 7, end, h.count * h.width, h.height)?;
    return Ok(rows);
  }
  let at = usual_places(h.template).with(0, -h.width).with(1, 0);
  let (bits, _) = generic_rows(b, coder(b, s.at + 7, end, 65536), Generic { width: h.count * h.width, height: h.height, template: h.template, typical: false, at: at });
  return Ok(bits);
}

// The patterns of the bitmap `all` of a pattern dictionary.
function patterns_of(all: [u8], h: PatternHead): Symbols {
  let white = __alloc_u8((h.width + 7) / 8 * h.height);
  let out = no_symbols();
  for _ in 0..h.count {
    out = out.with_symbol(h.width, h.height, white);
  }
  return out.with_cut(all, 0, h.count * h.width);
}

// A halftone region of `width` by `height` pixels. Its grid has `rows`
// rows of `columns` patterns. The first pattern is at `x` and `y`, and
// `dx` and `dy` are the vector from a pattern to the next pattern of
// its row. Those four numbers are in units of 1/256 of a pixel. The
// number of a pattern has `planes` bits, and the code is from `from`
// to `end`. `skip` tells that the arithmetic code has no bit for a
// pattern with no pixel in the region.
struct Halftone { width: i32, height: i32, mmr: boolean, template: i32, skip: boolean, op: i32, fill: i32, columns: i32, rows: i32, x: i64, y: i64, dx: i64, dy: i64, planes: i32, from: i32, end: i32 }

// The signed number of 32 bits at `at`.
function i32_at(b: [u8], at: i32): i64 {
  return (u32_at(b, at) ^ 0x80000000i64) - 0x80000000i64;
}

// The header of the halftone region `s` at the place `p`, with
// `patterns` patterns.
function halftone_head(b: [u8], s: Segment, p: Place, patterns: i32): Result[Halftone, DecodeError] {
  let flags = b[s.at + 17] as i32;
  let columns = u32_at(b, s.at + 18);
  let rows = u32_at(b, s.at + 22);
  if ((flags >> 4 & 7) > 4) {
    return Err(BadSegment);
  }
  if (columns > 0x7fffffffi64 || rows > 0x7fffffffi64) {
    return Err(TooLarge);
  }
  let dx = b[s.at + 34] as i64 << 8 | b[s.at + 35] as i64;
  let dy = b[s.at + 36] as i64 << 8 | b[s.at + 37] as i64;
  return Ok(Halftone { width: p.width, height: p.height, mmr: (flags & 1) != 0, template: flags >> 1 & 3, skip: (flags & 8) != 0, op: flags >> 4 & 7, fill: flags >> 7, columns: columns as i32, rows: rows as i32, x: i32_at(b, s.at + 26), y: i32_at(b, s.at + 30), dx: dx, dy: dy, planes: id_length(patterns as i64).max(1), from: s.at + 38, end: s.at + s.length });
}

// The work of the halftone region `h` with patterns of the size of
// `pattern`: the pixels of the region, the bits of each number, and
// the bytes of each pattern on the region. A row of the grid is one
// unit more. The fax decoder makes a copy of the MMR data for each
// bit.
function halftone_work(h: Halftone, pattern: Shape): i64 {
  let places = (h.columns as i64 * (h.rows as i64)).min(1i64 << 44);
  let paint = pattern.height as i64 * ((pattern.width as i64 + 7i64) / 8i64 + 1i64);
  let copies = if (h.mmr) { h.planes as i64 * ((h.end - h.from) as i64) } else { 0i64 };
  return h.width as i64 * (h.height as i64) + places * (h.planes as i64 + 1i64 + paint) + h.rows as i64 + copies;
}

// The column and the row of the pattern of the row `m` and the column
// `n` of the grid of `h`.
function cell(h: Halftone, m: i32, n: i32): (i64, i64) {
  return (h.x + m as i64 * h.dy + n as i64 * h.dx >> 8, h.y + m as i64 * h.dx - n as i64 * h.dy >> 8);
}

// A bitmap of the grid of `h`. A 1 is a pattern with no pixel in the
// region.
function hidden(h: Halftone, pattern: Shape): u8[] {
  let stride = (h.columns + 7) / 8;
  let out = __alloc_u8(stride * h.rows);
  for m in 0..h.rows {
    for n in 0..h.columns {
      let (x, y) = cell(h, m, n);
      if (x + pattern.width as i64 <= 0i64 || x >= h.width as i64 || y + pattern.height as i64 <= 0i64 || y >= h.height as i64) {
        let k = m * stride + (n >> 3);
        out = out.with(k, out[k] | (0x80 >> (n & 7)) as u8);
      }
    }
  }
  return out;
}

// `bits` with the row `y` of the region `g`, and the decoder after the
// row. The code has no bit for a pixel with a 1 in `skip`, and that
// pixel is white. The adaptive pixels of `g` are in their usual
// places.
function skipping_row(data: [u8], own s: Coder, own bits: u8[], g: Generic, y: i32, skip: [u8]): (u8[], Coder) {
  let t = g.template;
  let stride = (g.width + 7) / 8;
  let low = LEFT[t];
  let high = LEFT[t] + ABOVE[t];
  let keep = (1 << high + TOP[t]) - 1 & (0xfffe ^ 1 << low ^ 1 << high);
  let far_row = if (TOP[t] > 0) { y - 2 } else { -1 };
  let context = window(bits, stride, g.width, far_row, TOP_LAST[t], TOP[t]) << high | window(bits, stride, g.width, y - 1, ABOVE_LAST[t], ABOVE[t]) << low;
  for x in 0..g.width {
    let d = 0;
    if (pixel(skip, stride, g.width, x, y) == 0) {
      s = s.next(data, context);
      d = s.bit;
      let k = y * stride + (x >> 3);
      bits = bits.with(k, bits[k] | (d << 7 - (x & 7)) as u8);
    }
    let near = pixel(bits, stride, g.width, x + ABOVE_LAST[t] + 1, y - 1);
    let far = pixel(bits, stride, g.width, x + TOP_LAST[t] + 1, far_row);
    context = context << 1 & keep | d | near << low | far << high;
  }
  return (bits, s);
}

// The rows of the region `g`, and the decoder after them. An empty
// `skip` gives each pixel a bit of the code.
function plane_rows(data: [u8], own s: Coder, g: Generic, skip: [u8]): (u8[], Coder) {
  if (skip.len() == 0) {
    return generic_rows(data, s, g);
  }
  let bits = __alloc_u8((g.width + 7) / 8 * g.height);
  for y in 0..g.height {
    let (more, after) = skipping_row(data, s, bits, g, y, skip);
    bits = more;
    s = after;
  }
  return (bits, s);
}

// `all` with one more bitmap of `size` bytes after its bitmaps. The
// bitmap is the XOR of `plane` and the last bitmap of `all`.
function with_plane(own all: u8[], own plane: u8[], size: i32): u8[] {
  let from = all.len() - size;
  if (from >= 0) {
    for k in 0..size {
      plane = plane.with(k, plane[k] ^ all[from + k]);
    }
  }
  return all.concat(plane);
}

// The numbers of the patterns of the grid of `h`: one bitmap for each
// bit of a number, from the high bit. `pattern` is the size of a
// pattern.
function numbers(b: [u8], h: Halftone, pattern: Shape): Result[u8[], DecodeError] {
  let size = (h.columns + 7) / 8 * h.rows;
  let out: u8[] = [];
  if (h.mmr) {
    let at = h.from;
    for _ in 0..h.planes {
      let (plane, next) = mmr_rows(b, at, h.end, h.columns, h.rows)?;
      at = next;
      out = with_plane(out, plane, size);
    }
    return Ok(out);
  }
  let g = Generic { width: h.columns, height: h.rows, template: h.template, typical: false, at: usual_places(h.template) };
  let skip: u8[] = if (h.skip) { hidden(h, pattern) } else { [] };
  let s = coder(b, h.from, h.end, 65536);
  for _ in 0..h.planes {
    let (plane, after) = plane_rows(b, s, g, skip);
    s = after;
    out = with_plane(out, plane, size);
  }
  return Ok(out);
}

// The pixels of the halftone region `h`. `planes` has the numbers of
// the grid, and each number paints its pattern of `patterns`. A number
// above the last pattern paints the last pattern.
function halftone_rows(h: Halftone, planes: [u8], patterns: Symbols): u8[] {
  let stride = (h.columns + 7) / 8;
  let last = patterns.at.len() - 1;
  let out = rows_of(h.width, 0, h.height, h.fill, __alloc_u8((h.width + 7) / 8 * h.height));
  for m in 0..h.rows {
    for n in 0..h.columns {
      let v = 0;
      for j in 0..h.planes {
        v = v << 1 | pixel(planes, stride, h.columns, n, m + j * h.rows);
      }
      let (x, y) = cell(h, m, n);
      out = drawn(out, h.width, h.height, patterns.bits, patterns.shape(v.min(last)), x, y, h.op);
    }
  }
  return out;
}
```

### `the page`

```fern
<<the page>>=
// The page, and what the segments so far tell about it: a page
// information segment was read, the height of the page is not known,
// the value of a pixel that no region paints, and the end of the page
// was read.
// `used` is the work of the segments so far, and `dictionaries` has
// the symbol dictionaries so far.
struct Reading { page: Bitmap, seen: boolean, grows: boolean, fill: i32, done: boolean, used: i64, dictionaries: Dictionary[] }

// The most work of the segments of a page, for a caller with the limit
// `most`: four times the pixels of the limit.
function budget(most: i64): i64 {
  return 4i64 * most.min(1i64 << 40);
}

// The rectangle of a region on the page, and the operator that paints
// it.
struct Place { width: i32, height: i32, x: i64, y: i64, op: i32 }

// The place of the region whose data is at `at`. `most` is the limit of
// the pixels.
function place_at(b: [u8], s: Segment, most: i64): Result[Place, DecodeError] {
  if (s.length < 18) {
    return Err(BadSegment);
  }
  let width = u32_at(b, s.at);
  let height = u32_at(b, s.at + 4);
  if (width > 0x7fffffffi64 || height > 0x7fffffffi64 || width * height > most) {
    return Err(TooLarge);
  }
  return Ok(Place { width: width as i32, height: height as i32, x: u32_at(b, s.at + 8), y: u32_at(b, s.at + 12), op: b[s.at + 16] as i32 & 7 });
}

// `r` with a page of `height` rows at least, when the height of the
// page is not known. `most` is the limit of the pixels.
function grown(own r: Reading, height: i64, most: i64): Result[Reading, DecodeError] {
  if (!r.grows || height <= r.page.height as i64) {
    return Ok(r);
  }
  if (height * (r.page.width as i64) > most) {
    return Err(TooLarge);
  }
  let Reading { page, seen, grows, fill, done, used, dictionaries } = r;
  let Bitmap { width, height: old, stride, bits } = page;
  let more = rows_of(width, old, height as i32, fill, bits.concat(__alloc_u8(stride * (height as i32 - old))));
  return Ok(Reading { page: Bitmap { width: width, height: height as i32, stride: stride, bits: more }, seen: seen, grows: grows, fill: fill, done: done, used: used, dictionaries: dictionaries });
}

// `r` with the region `bits` at the place `p` on its page. The part of
// the region that is not on the page is not painted.
function painted(own r: Reading, bits: [u8], p: Place, most: i64): Result[Reading, DecodeError] {
  let tall = grown(r, p.y + p.height as i64, most)?;
  let Reading { page, seen, grows, fill, done, used, dictionaries } = tall;
  let Bitmap { width, height, stride, bits: out } = page;
  let after = drawn(out, width, height, bits, Shape { at: 0, width: p.width, height: p.height }, p.x, p.y, p.op);
  return Ok(Reading { page: Bitmap { width: width, height: height, stride: stride, bits: after }, seen: seen, grows: grows, fill: fill, done: done, used: used, dictionaries: dictionaries });
}

// The rows of `width` by `height` pixels from the MMR data of `b` from
// `at` to `end`, and the byte after the data. Data with fewer rows
// gives white rows after them. The data can end with the two
// end-of-line codes of fax data, and it ends at the end of a byte.
function mmr_rows(b: [u8], at: i32, end: i32, width: i32, height: i32): Result[(u8[], i32), DecodeError] {
  let size = (width + 7) / 8 * height;
  if (width == 0 || height == 0) {
    return Ok((__alloc_u8(size), at));
  }
  let d = fax.decode_with_limit(b[at:end], fax.Options { scheme: fax.TwoD, columns: width, rows: height, aligned: false, black_one: true }, size);
  if (d.error.is_some()) {
    return Err(BadData);
  }
  let out: u8[] = d.out;
  let after = d.end + (if (bits_32(b, 8i64 * (at as i64) + d.end as i64, end) >> 8 == 0x001001i64) { 24 } else { 0 });
  return Ok((out.concat(__alloc_u8(size - out.len())), (at + (after + 7) / 8).min(end)));
}

// The column and the row of each adaptive pixel of a template, from the
// signed bytes at `at`. A row below the pixel, and a place at the pixel
// or to its right in its row, are not valid.
function adaptive(b: [u8], at: i32, template: i32): Result[i32[], DecodeError] {
  let out: i32[] = [];
  for k in 0..AT_COUNT[template] {
    let x = (b[at + 2 * k] as i32 ^ 128) - 128;
    let y = (b[at + 2 * k + 1] as i32 ^ 128) - 128;
    if (y > 0 || y == 0 && x >= 0) {
      return Err(BadSegment);
    }
    out = out.append(x).append(y);
  }
  return Ok(out);
}

// The rows of the generic region `s` at the place `p`.
function generic_bits(b: [u8], s: Segment, p: Place): Result[u8[], DecodeError] {
  let flags = b[s.at + 17] as i32;
  let end = s.at + s.length - (if (s.open) { 4 } else { 0 });
  if ((flags & 1) != 0) {
    let (rows, _) = mmr_rows(b, s.at + 18, end, p.width, p.height)?;
    return Ok(rows);
  }
  if ((flags & 16) != 0) {
    return Err(Unsupported);
  }
  let template = flags >> 1 & 3;
  let from = s.at + 18 + 2 * AT_COUNT[template];
  if (from > end) {
    return Err(BadSegment);
  }
  let g = Generic { width: p.width, height: p.height, template: template, typical: (flags & 8) != 0, at: adaptive(b, s.at + 18, template)? };
  let (bits, _) = generic_rows(b, coder(b, from, end, 65536), g);
  return Ok(bits);
}

// `r` with the page of the page information segment `s`. A second page
// ends the first page.
function with_page(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (r.seen) {
    return Ok(Reading { ...r, done: true });
  }
  if (s.length < 19) {
    return Err(BadSegment);
  }
  let width = u32_at(b, s.at);
  let height = u32_at(b, s.at + 4);
  let grows = height == 0xffffffffi64;
  let rows = if (grows) { 0i64 } else { height };
  if (width > 0x7fffffffi64 || rows > 0x7fffffffi64 || width * rows > most) {
    return Err(TooLarge);
  }
  let fill = b[s.at + 16] as i32 >> 2 & 1;
  let Reading { used, dictionaries, .. } = r;
  return Ok(Reading { page: blank(width as i32, rows as i32, fill), seen: true, grows: grows, fill: fill, done: false, used: used, dictionaries: dictionaries });
}

// `r` with the generic region `s`. A region with an unknown length has
// the count of its rows in its last 4 bytes. A region of no pixels
// paints nothing.
function with_generic(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (!r.seen) {
    return Err(BadSegment);
  }
  let whole = place_at(b, s, most)?;
  let p = if (s.open) { Place { ...whole, height: u32_at(b, s.at + s.length - 4).min(whole.height as i64) as i32 } } else { whole };
  let used = r.used + p.width as i64 * (p.height as i64);
  if (p.width == 0 || p.height == 0) {
    return Ok(r);
  }
  if (used > budget(most)) {
    return Err(TooLarge);
  }
  let bits = generic_bits(b, s, p)?;
  return painted(Reading { ...r, used: used }, bits, p, most);
}

// The places in `all` of the dictionaries that a segment refers to, in
// the order of `numbers`. The first dictionary with a number is the
// dictionary of that number. `kind` is the type of the segments that
// the caller uses, and a dictionary of a different type has no place.
function referred_at(all: [Dictionary], numbers: [i64], kind: i32): i32[] {
  let out: i32[] = [];
  for n in numbers {
    for k in 0..all.len() {
      if (all[k].number == n) {
        if (all[k].kind == kind) {
          out = out.append(k);
        }
        break;
      }
    }
  }
  return out;
}

// The symbols of each dictionary of `all` that a segment refers to, and
// the work after the search. One dictionary gives its symbols with no
// copy.
function referred(all: [Dictionary], numbers: [i64], used: i64, limit: i64): Result[(Symbols, i64), DecodeError] {
  let work = spent(used, symbol_work(0, 0) + all.len() as i64 * (numbers.len() as i64), limit)?;
  let places = referred_at(all, numbers, KINDS.symbols);
  if (places.len() == 1) {
    return Ok((all[places[0]].symbols, work));
  }
  let out = no_symbols();
  for k in places {
    work = spent(work, all[k].symbols.work(), limit)?;
    if (out.bits.len() as i64 + all[k].symbols.bits.len() as i64 > 0x3fffffffi64) {
      return Err(TooLarge);
    }
    out = out.with_all(all[k].symbols);
  }
  return Ok((out, work));
}

// The tables of codes of `all` that a segment refers to, in the order
// of `numbers`, and the work after the search.
function tables_of(all: [Dictionary], numbers: [i64], used: i64, limit: i64): Result[(Codes[], i64), DecodeError] {
  let work = spent(used, all.len() as i64 * (numbers.len() as i64), limit)?;
  let out: Codes[] = [];
  for k in referred_at(all, numbers, KINDS.tables) {
    out = out.append(all[k].codes[0]);
  }
  return Ok((out, work));
}

// `r` with one more thing that a later segment can refer to, and the
// work `used`.
function (own r: Reading) with_dictionary(d: Dictionary, used: i64): Reading {
  let Reading { page, seen, grows, fill, done, dictionaries, .. } = r;
  return Reading { page: page, seen: seen, grows: grows, fill: fill, done: done, used: used, dictionaries: dictionaries.append(d) };
}

// `r` with the symbol dictionary `s`.
function with_symbols(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  let limit = budget(most);
  let (inputs, looked) = referred(r.dictionaries, s.refers, r.used, limit)?;
  let (user, found) = tables_of(r.dictionaries, s.refers, looked, limit)?;
  let head = symbol_head(b, s, inputs.at.len() as i64, user)?;
  let Making { s: c, out: all, used } = new_symbols(b, s, head, inputs, found, limit)?;
  let (symbols, work) = exported(b, c, all, head, used, limit)?;
  return Ok(r.with_dictionary(Dictionary { number: s.number, symbols: symbols, kind: KINDS.symbols, codes: [] }, work));
}

// `r` with the table of codes `s`. Each line of the table is 64 units
// of work.
function with_table(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  let table = table_of(b, s.at, s.at + s.length)?;
  let used = spent(r.used, 64i64 * (table.low.len() as i64), budget(most))?;
  return Ok(r.with_dictionary(Dictionary { number: s.number, symbols: no_symbols(), kind: KINDS.tables, codes: [table] }, used));
}

// The decoder at the code of the text region `t`, whose segment ends
// at `end`, and the region with all its tables. `symbols` is the count
// of the symbols of the region.
function text_start(b: [u8], own t: Text, end: i32, symbols: i32): Result[(Coder, Text), DecodeError] {
  if (t.codes.len() == 0) {
    return Ok((coder(b, t.from, end, t.ids + (1 << t.length)), t));
  }
  let (c, ids) = symbol_codes(b, coder(b, t.from, end, TEXT_CX.id), symbols)?;
  let codes = t.codes.append(ids);
  return Ok((c, Text { ...t, codes: codes }));
}

// `r` with the text region `s`.
function with_text(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (!r.seen) {
    return Err(BadSegment);
  }
  let p = place_at(b, s, most)?;
  let limit = budget(most);
  let (all, looked) = referred(r.dictionaries, s.refers, r.used, limit)?;
  let (user, found) = tables_of(r.dictionaries, s.refers, looked, limit)?;
  let head = text_head(b, s, p, all.at.len() as i64, user)?;
  let numbers = if (head.codes.len() == 0) { 1i64 << head.length } else { 64i64 * (all.at.len() as i64) };
  let work = spent(found, p.width as i64 * (p.height as i64) + numbers, limit)?;
  let (c, t) = text_start(b, head, s.at + s.length, all.at.len())?;
  let (rows, _, used) = text_strips(b, c, t, all, work, limit)?;
  return painted(Reading { ...r, used: used }, rows, p, most);
}

// `r` with the refinement region `s`. The reference is the pixels of
// the page at the place of the region. The module does not read a
// refinement region that refers to a different region.
function with_refinement(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (!r.seen) {
    return Err(BadSegment);
  }
  if (s.refers.len() > 0) {
    return Err(Unsupported);
  }
  let p = place_at(b, s, most)?;
  let template = b[s.at + 17] as i32 & 1;
  let from = s.at + 22 - 4 * template;
  if (from > s.at + s.length) {
    return Err(BadSegment);
  }
  if (p.width == 0 || p.height == 0) {
    return Ok(r);
  }
  let used = spent(r.used, 2i64 * (p.width as i64) * (p.height as i64), budget(most))?;
  let g = Refine { width: p.width, height: p.height, template: template, typical: (b[s.at + 17] as i32 & 2) != 0, at: refine_places(b, s.at + 18, template)?, dx: 0i64, dy: 0i64, cx: 0 };
  let tall = grown(Reading { ...r, used: used }, p.y + p.height as i64, most)?;
  let under = drawn(__alloc_u8((p.width + 7) / 8 * p.height), p.width, p.height, tall.page.bits, Shape { at: 0, width: tall.page.width, height: tall.page.height }, -p.x, -p.y, OP_OR);
  let (bits, _) = refined_rows(b, coder(b, from, s.at + s.length, REFINE_CX), under, Shape { at: 0, width: p.width, height: p.height }, g);
  return painted(tall, bits, p, most);
}

// `r` with the pattern dictionary `s`. A pixel of a pattern is two
// units of work: the pixel of the bitmap of the segment, and its copy
// in the pattern.
function with_patterns(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  let head = pattern_head(b, s)?;
  let pixels = head.count as i64 * ((head.width * head.height) as i64);
  let used = spent(r.used, 2i64 * pixels + 64i64 * (head.count as i64), budget(most))?;
  if (pixels > 0x3fffffffi64) {
    return Err(TooLarge);
  }
  let symbols = patterns_of(pattern_bits(b, s, head)?, head);
  return Ok(r.with_dictionary(Dictionary { number: s.number, symbols: symbols, kind: KINDS.patterns, codes: [] }, used));
}

// `r` with the halftone region `s`, which refers to one pattern
// dictionary.
function with_halftone(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (!r.seen || s.length < 38 || s.refers.len() != 1) {
    return Err(BadSegment);
  }
  let looked = spent(r.used, r.dictionaries.len() as i64, budget(most))?;
  let places = referred_at(r.dictionaries, s.refers, KINDS.patterns);
  if (places.len() != 1) {
    return Err(BadSegment);
  }
  let p = place_at(b, s, most)?;
  let patterns = r.dictionaries[places[0]].symbols;
  let h = halftone_head(b, s, p, patterns.at.len())?;
  let used = spent(looked, halftone_work(h, patterns.shape(0)), budget(most))?;
  if (h.planes as i64 * ((h.columns as i64 + 7i64) / 8i64) * (h.rows as i64) > 0x3fffffffi64) {
    return Err(TooLarge);
  }
  let rows = halftone_rows(h, numbers(b, h, patterns.shape(0))?, patterns);
  return painted(Reading { ...r, used: used }, rows, p, most);
}

// `r` after the end of a stripe: the 4 bytes of the segment are the
// last row of the stripe.
function with_stripe(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (s.length < 4 || !r.seen) {
    return Err(BadSegment);
  }
  return grown(r, u32_at(b, s.at) + 1i64, most);
}

// `r` after the segment `s`.
function with_segment(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (s.kind == KINDS.page) {
    return with_page(r, b, s, most);
  }
  if (s.kind == KINDS.generic || s.kind == KINDS.generic_lossless) {
    return with_generic(r, b, s, most);
  }
  if (s.kind == KINDS.symbols) {
    return with_symbols(r, b, s, most);
  }
  if (s.kind == KINDS.text || s.kind == KINDS.text_lossless) {
    return with_text(r, b, s, most);
  }
  return with_other(r, b, s, most);
}

// `r` after a segment that is not a page, a generic region, a text
// region or a symbol dictionary.
function with_other(own r: Reading, b: [u8], s: Segment, most: i64): Result[Reading, DecodeError] {
  if (s.kind == KINDS.end_of_stripe) {
    return with_stripe(r, b, s, most);
  }
  if (s.kind == KINDS.refinement || s.kind == KINDS.refinement_lossless) {
    return with_refinement(r, b, s, most);
  }
  if (s.kind == KINDS.patterns) {
    return with_patterns(r, b, s, most);
  }
  if (s.kind == KINDS.tables) {
    return with_table(r, b, s, most);
  }
  if (s.kind == KINDS.halftone || s.kind == KINDS.halftone_lossless) {
    return with_halftone(r, b, s, most);
  }
  if (s.kind == KINDS.end_of_page || s.kind == KINDS.end_of_file) {
    return Ok(Reading { ...r, done: r.seen });
  }
  if (s.kind == KINDS.profiles || s.kind == KINDS.extension) {
    return Ok(r);
  }
  return Err(if (NOT_READ.contains(s.kind)) { Unsupported } else { BadSegment });
}

// `r` after the segments of `b`, up to the end of the first page.
function read(own r: Reading, b: [u8], most: i64): Result[Reading, DecodeError] {
  for s in segments_of(b)? {
    if (!r.done) {
      r = with_segment(r, b, s, most)?;
    }
  }
  return Ok(r);
}

// The segments of `globals` and then of `data`, up to the end of the
// first page.
function read_all(data: [u8], globals: [u8], most: i64): Result[Reading, DecodeError] {
  let start = Reading { page: blank(0, 0, 0), seen: false, grows: false, fill: 0, done: false, used: 0i64, dictionaries: [] };
  return read(read(start, globals, most)?, data, most);
}

// The first page as `decode` gives it, and the work of the decoder in
// the units of its budget. An error gives the whole budget.
pub function decode_with_work(data: [u8], globals: [u8], max_pixels: i64): (Result[Bitmap, DecodeError], i64) {
  match (read_all(data, globals, max_pixels)) {
    Ok(r) => {
      let Reading { page, seen, used, .. } = r;
      return (if (seen) { Ok(page) } else { Err(NoPage) }, used);
    },
    Err(e) => {
      return (Err(e), budget(max_pixels));
    }
  }
}

// The first page of the JBIG2 data `data`, with `max_pixels` pixels at
// most. `globals` is the segments that pages share, or no bytes.
pub function decode(data: [u8], globals: [u8], max_pixels: i64): Result[Bitmap, DecodeError] {
  let (page, _) = decode_with_work(data, globals, max_pixels);
  return page;
}
```

# JBIG2 images

This module decodes a JBIG2 image: a picture of black and white pixels. A PDF file holds such an image with the `JBIG2Decode` filter, and a scan of a page of text is the usual content.

## Model

The data is a sequence of segments. Each segment has a header with its number, its type, the segments that it refers to, its page and the length of its data. A page information segment gives the size of the page. A region segment gives a rectangle of pixels and its place on the page. The decoder paints each region on the page with the operator of the region: OR, AND, XOR, XNOR or REPLACE.

A generic region holds the pixels of its rectangle. It has one of two codes:

- The arithmetic code. The decoder reads one bit for each pixel. The context of the bit is the pixels near it that the decoder knows: the pixels to its left, and some pixels of the two rows above. A template gives the places of those pixels. Each context keeps an estimate of the more probable bit, and the estimate changes with each bit.
- The MMR code. That is the two-dimensional code of fax data of Group 4, and `std/fax` decodes it.

With typical prediction, one bit before each row tells if the row is a copy of the row above.

## Contracts

`decode` gives the first page of the data as a `Bitmap`. `data` is the segments of the page, and `globals` is the segments that some pages share, or no bytes. A PDF file gives them as the stream of the image and as the stream of `JBIG2Globals`. `data` can also be a JBIG2 file with its file header, in the sequential organization or in the random-access organization.

A row of a `Bitmap` has `stride` bytes, and the first pixel of a row is the high bit of its first byte. A 1 bit is a black pixel. The bits after the last pixel of a row are 0. The `JBIG2Decode` filter of a PDF file gives the opposite bits.

`max_pixels` is the limit of the caller for data from a stranger. The page has that many pixels at most. The regions of the page have four times that many pixels at most together, because the regions of a page can cover each other. More pixels give `TooLarge`.

The module reads these segments in this version: the page information, the immediate generic regions, the end of a stripe, the end of the page and the end of the file. It ignores the profiles and the extensions. A symbol dictionary, a text region, a pattern dictionary, a halftone region, a refinement region, an intermediate region and a table of codes give `Unsupported`. So does a generic region with the extended template.

A page with an unknown height gets its height from the ends of its stripes and from its regions. A generic region with an unknown length ends at the bytes that end its code.

Data that ends in a segment gives `Truncated`. A segment header that is not valid, a segment of an unknown type, and a region before the page information give `BadSegment`. MMR data that is not valid gives `BadData`. Data with no page information gives `NoPage`. Arithmetic data that is not valid has no error: each sequence of bytes gives some pixels.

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

<<the arithmetic decoder>>

<<the generic region>>

<<the segments>>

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
      return "jbig2: the data of a region is not valid";
    },
    Unsupported => {
      return "jbig2: the module does not read a segment of this type";
    },
    TooLarge => {
      return "jbig2: the image has more pixels than the limit";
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
// contexts.
struct Coder { c: i64, a: i32, ct: i32, at: i32, end: i32, bit: i32, cx: u8[] }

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
  return Coder { c: c << 7, a: 0x8000, ct: ct - 7, at: next, end: end, bit: 0, cx: __alloc_u8(count) };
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
  let Coder { c, a, ct, at, end, cx, .. } = s;
  let v = cx[k] as i32;
  let qe = QE[v];
  a -= qe;
  if (c >> 16 >= qe as i64 && (a & 0x8000) != 0) {
    return Coder { c: c - (qe as i64 << 16), a: a, ct: ct, at: at, end: end, bit: v & 1, cx: cx };
  }
  let n = step(data, c, a, ct, at, end, v, qe);
  return Coder { c: n.c, a: n.a, ct: n.ct, at: n.at, end: end, bit: n.bit, cx: cx.with(k, n.v) };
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
// pixel. `base` is the offset of its contexts in the contexts of the
// decoder.
struct Generic { width: i32, height: i32, template: i32, typical: boolean, at: i32[], base: i32 }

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
  let Coder { c, a, ct, at, end, cx, .. } = s;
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
      let i = g.base + (if (usual) { context } else { moved(context, bits, g, 8 * k + j, y) });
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
  return (bits, Coder { c: c, a: a, ct: ct, at: at, end: end, bit: d, cx: cx });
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
      s = s.next(data, g.base + SAME_ROW[g.template]);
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

### `the segments`

```fern
<<the segments>>=
function u32_at(b: [u8], at: i32): i64 {
  return b[at] as i64 << 24 | b[at + 1] as i64 << 16 | b[at + 2] as i64 << 8 | b[at + 3] as i64;
}

struct Kinds { generic: i32, generic_lossless: i32, page: i32, end_of_page: i32, end_of_stripe: i32, end_of_file: i32, profiles: i32, extension: i32 }

// The type of each segment that the module reads or ignores.
const KINDS: Kinds = Kinds { generic: 38, generic_lossless: 39, page: 48, end_of_page: 49, end_of_stripe: 50, end_of_file: 51, profiles: 52, extension: 62 };

// The types of the segments that the module does not read: the symbol
// dictionary, the text regions, the pattern dictionary, the halftone
// regions, the intermediate generic region, the refinement regions and
// the table of codes.
const NOT_READ: i32[] = [0, 4, 6, 7, 16, 20, 22, 23, 36, 40, 42, 43, 53];

// A segment: its number, its type, its page, and the offset and the
// length of its data. A length of -1 is an unknown length. `open` tells
// that the header gave an unknown length.
struct Segment { number: i64, kind: i32, page: i64, at: i32, length: i32, open: boolean }

// The length of a segment header from the count of the segments that
// the segment refers to: the count is in the high 3 bits of the byte at
// `at`, or in 4 bytes when those bits are 7.
function refers_length(b: [u8], at: i32, number: i64): Result[i32, DecodeError] {
  let short = b[at] as i32 >> 5;
  if (short < 7) {
    return Ok(1 + short * number_size(number));
  }
  if (at + 4 > b.len()) {
    return Err(Truncated);
  }
  let count = u32_at(b, at) & 0x1fffffffi64;
  if (count > b.len() as i64) {
    return Err(Truncated);
  }
  return Ok(4 + (count as i32 + 8) / 8 + count as i32 * number_size(number));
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
  let refers = refers_length(b, at + 5, number)?;
  let wide = (flags & 64) != 0;
  let page_at = at + 5 + refers;
  let length_at = page_at + (if (wide) { 4 } else { 1 });
  if (refers > b.len() || length_at + 4 > b.len()) {
    return Err(Truncated);
  }
  let page = if (wide) { u32_at(b, page_at) } else { b[page_at] as i64 };
  let length = u32_at(b, length_at);
  if (length != 0xffffffffi64 && length > b.len() as i64) {
    return Err(Truncated);
  }
  let open = length == 0xffffffffi64;
  return Ok((Segment { number: number, kind: flags & 63, page: page, at: 0, length: if (open) { -1 } else { length as i32 }, open: open }, length_at + 4));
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

### `the page`

```fern
<<the page>>=
// The page, and what the segments so far tell about it: a page
// information segment was read, the height of the page is not known,
// the value of a pixel that no region paints, and the end of the page
// was read.
// `used` is the count of the pixels of the regions so far.
struct Reading { page: Bitmap, seen: boolean, grows: boolean, fill: i32, done: boolean, used: i64 }

// The regions of a page can have this many times the pixels of the
// limit of the caller.
const REGIONS: i64 = 4i64;

// The rectangle of a region on the page, and the operator that paints
// it.
struct Place { width: i32, height: i32, x: i64, y: i64, op: i32 }

// The operators that paint a region on the page. Each other number is
// the operator REPLACE.
const OP_OR: i32 = 0;

const OP_AND: i32 = 1;

const OP_XOR: i32 = 2;

const OP_XNOR: i32 = 3;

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

// The byte `a` of the page after the bits `d` of a region paint it with
// the operator `op`. `mask` has the bits of the byte that are in the
// region, and `d` has 0 bits in the other places.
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

// `page` with the row `row` of the region `bits` on its row `y`. The
// region is at the column `p.x` of the page, and `shown` is the count
// of its columns that are on the page. A byte of the region paints two
// bytes of the page when the column is not a multiple of 8.
function with_row(own page: u8[], stride: i32, y: i32, bits: [u8], p: Place, row: i32, shown: i32): u8[] {
  let from = (p.width + 7) / 8 * row;
  let to = y * stride + (p.x as i32 >> 3);
  let shift = p.x as i32 & 7;
  for k in 0..(shown + 7) / 8 {
    let mask = 0xff00 >> 8.min(shown - 8 * k) & 0xff;
    let d = bits[from + k] as i32 & mask;
    page = page.with(to + k, mixed(page[to + k] as i32, d >> shift, mask >> shift, p.op) as u8);
    let rest = mask << 8 - shift & 0xff;
    if (rest != 0) {
      page = page.with(to + k + 1, mixed(page[to + k + 1] as i32, d << 8 - shift & 0xff, rest, p.op) as u8);
    }
  }
  return page;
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
  let Reading { page, seen, grows, fill, done, used } = r;
  let Bitmap { width, height: old, stride, bits } = page;
  let more = rows_of(width, old, height as i32, fill, bits.concat(__alloc_u8(stride * (height as i32 - old))));
  return Ok(Reading { page: Bitmap { width: width, height: height as i32, stride: stride, bits: more }, seen: seen, grows: grows, fill: fill, done: done, used: used });
}

// `r` with the region `bits` at the place `p` on its page. The part of
// the region that is not on the page is not painted.
function painted(own r: Reading, bits: [u8], p: Place, most: i64): Result[Reading, DecodeError] {
  let tall = grown(r, p.y + p.height as i64, most)?;
  let Reading { page, seen, grows, fill, done, used } = tall;
  let Bitmap { width, height, stride, bits: out } = page;
  if (p.x < width as i64) {
    let shown = p.width.min(width - p.x as i32);
    for row in 0..p.height {
      if (p.y + row as i64 < height as i64) {
        out = with_row(out, stride, p.y as i32 + row, bits, p, row, shown);
      }
    }
  }
  return Ok(Reading { page: Bitmap { width: width, height: height, stride: stride, bits: out }, seen: seen, grows: grows, fill: fill, done: done, used: used });
}

// The rows of a region of `p` from the MMR data of `b` from `at` to
// `end`. Data with fewer rows gives white rows after them.
function mmr_rows(b: [u8], at: i32, end: i32, p: Place): Result[u8[], DecodeError] {
  let size = (p.width + 7) / 8 * p.height;
  if (p.width == 0 || p.height == 0) {
    return Ok(__alloc_u8(size));
  }
  let d = fax.decode_with_limit(b[at:end], fax.Options { scheme: fax.TwoD, columns: p.width, rows: p.height, aligned: false, black_one: true }, size);
  if (d.error.is_some()) {
    return Err(BadData);
  }
  let out: u8[] = d.out;
  return Ok(out.concat(__alloc_u8(size - out.len())));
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
    return mmr_rows(b, s.at + 18, end, p);
  }
  if ((flags & 16) != 0) {
    return Err(Unsupported);
  }
  let template = flags >> 1 & 3;
  let from = s.at + 18 + 2 * AT_COUNT[template];
  if (from > end) {
    return Err(BadSegment);
  }
  let g = Generic { width: p.width, height: p.height, template: template, typical: (flags & 8) != 0, at: adaptive(b, s.at + 18, template)?, base: 0 };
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
  return Ok(Reading { page: blank(width as i32, rows as i32, fill), seen: true, grows: grows, fill: fill, done: false, used: 0i64 });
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
  if (used > REGIONS * most) {
    return Err(TooLarge);
  }
  let bits = generic_bits(b, s, p)?;
  return painted(Reading { ...r, used: used }, bits, p, most);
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
  if (s.kind == KINDS.end_of_stripe) {
    return with_stripe(r, b, s, most);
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

// The first page of the JBIG2 data `data`, with `max_pixels` pixels at
// most for the page and for each region. `globals` is the segments that
// pages share, or no bytes.
pub function decode(data: [u8], globals: [u8], max_pixels: i64): Result[Bitmap, DecodeError] {
  let start = Reading { page: blank(0, 0, 0), seen: false, grows: false, fill: 0, done: false, used: 0i64 };
  let shared = read(start, globals, max_pixels)?;
  let r = read(shared, data, max_pixels)?;
  return if (r.seen) { Ok(r.page) } else { Err(NoPage) };
}
```

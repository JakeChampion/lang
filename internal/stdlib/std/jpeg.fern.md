# JPEG images

This module decodes baseline and progressive JPEG images, and encodes baseline JPEG images.

## Model

`decode_image` reads the segments of a JPEG file: the quantization tables, the Huffman tables, the frame and each scan.

A scan of a baseline file has all the coefficients of a block together. The decoder multiplies them by the quantization table. The inverse discrete cosine transform then gives the samples of the block of 8 by 8. A scan of a progressive file has one band and some bits of the coefficients. The decoder keeps the coefficients of the whole image, and transforms the blocks after the last scan.

The samples of a component are in a plane. A baseline scan with all the components needs the planes of only one row of blocks: the decoder writes the pixels of each row before it decodes the next one. The decoder changes the YCbCr samples to RGB. A chroma component with fewer samples gives each pixel its nearest sample.

`decode_pixels` gives the pixels with the channels of the file. A file with one component gives one gray byte for each pixel. A file with three components gives a red, a green and a blue byte for each pixel.

A file with four components has the inks of a print: cyan, magenta, yellow and black. `decode_pixels` gives the four levels of each pixel as the file has them. `decode_image` gives the red, the green and the blue that the inks make on white paper.

Adobe software writes an APP14 segment with a *colour transform*. The transform 0 tells that the components are the colours: red, green and blue, or the four inks. The transform 1 is YCbCr. The transform 2 is YCCK: the first three components are the YCbCr form of the complements of cyan, magenta and yellow.

`decode_smaller` gives an image that is 2, 4 or 8 times smaller in each direction. The transform of a block then gives 4 by 4, 2 by 2 or 1 by 1 samples from the low frequencies. This is less work than a decode of the full image.

The transform and the conversion are the integer forms of the Independent JPEG Group code. The pixels of a valid file are the same as those of libjpeg-turbo with `JDCT_ISLOW` and without its fancy chroma filter, at each size.

`encode_rgb8` and `encode_rgba8` do these steps in the opposite order, for a baseline file. The section "Encoding" tells how.

## Contracts

The decoder accepts 8-bit Huffman-coded files with one, three or four components: baseline (SOF0), extended (SOF1) and progressive (SOF2), with any sampling factors and with restart intervals. It refuses lossless and arithmetic-coded files with `Unsupported`. It also refuses with `Unsupported` a frame with more pixels than the limit, before it allocates for the image. `decode_image_limit`, `decode_pixels` and `decode_smaller` take the limit, which is for the pixels of the frame at its full size. `decode_image` uses `MAX_PIXELS`, the most pixels that the buffers of an image can hold.

Data that ends early gives `Truncated`. The decoder does not read the data after a baseline scan that has all the components, so a fault there is not an error. A scan with corrupt data gives an image with wrong pixels in the blocks after the fault, not an error. A scan that uses a Huffman table that the file does not define is corrupt data in the same way. The pixels of `decode_image` are RGBA, and each alpha is 255.

A side of a smaller image is the side of the frame divided by 2, 4 or 8, rounded up.

A file with three components is YCbCr, unless its Adobe segment has the transform 0. A file with four components is YCCK when its Adobe segment has the transform 2, and its components are the inks if not.

In a file with four components, a level of 255 is no ink and a level of 0 is all of the ink. Adobe software writes the levels in this form. `decode_pixels` does not change the levels. For `decode_image`, a level is the light that the ink lets through. Each of the red, the green and the blue is the product of the light of its ink and the light of the black.

`size_of` gives the width and the height of the frame, and does not read the scans. It gives None for a file that the decoder refuses because of its frame.

The decoder does not turn the image. `orientation` gives the EXIF orientation of a file, a number from 1 to 8, and 1 is an upright image. A camera writes a different number when it holds the sensor on its side. A file with no EXIF segment, and a segment that the function cannot read, give 1.

`encode_rgb8` and `encode_rgba8` write no EXIF segment and no colour profile. `with_details` puts those of a first file in a file that a program made from its pixels.

The encoder accepts a width and a height from 1 to 65535, and pixels with three or four bytes each. Other dimensions give `InvalidDimensions`, and pixels of a different length give `InvalidBufferLength`. A quality below 1 is 1, and a quality above 100 is 100.

## Executable example

```fern test name=std-jpeg-example
import "std/jpeg";

function main(): i32 {
  match (jpeg.decode_image([0 as u8, 1 as u8])) {
    Ok(_) => {
      return 1;
    },
    Err(e) => {
      if (e.message() != "jpeg: not a JPEG file") {
        return 2;
      }
    }
  }
  let red: u8[] = [255, 0, 0, 255, 255, 0, 0, 255];
  let Ok(file) = jpeg.encode_rgba8(2, 1, red, jpeg.options()) else { return 3; };
  let Ok(img) = jpeg.decode_image(file) else { return 4; };
  if (img.width != 2 || img.pixels[0] < 240u8 || img.pixels[1] > 15u8) { return 5; }
  let Ok(small) = jpeg.decode_smaller(file, 100i64, 2) else { return 6; };
  if (small.width != 1 || small.channels != 3 || small.bytes.len() != 3) { return 7; }
  return 0;
}
```

## Module assembly

The root chunk keeps the order of the declarations.

```fern
<<*>>=
<<module introduction>>

<<images and errors>>

<<Huffman tables and bits>>

<<segments>>

<<scans>>

<<the pixels>>

<<encoding options>>

<<encoding>>

<<quantization>>

<<the samples>>

<<the tokens>>

<<optimal Huffman tables>>

<<the file>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module decodes baseline and progressive JPEG images, and encodes
// baseline JPEG images.
import "core/cmp";
import "core/error";
import "std/array";
import "std/f64";
```

### `images and errors`

```fern
<<images and errors>>=
// An image of `width` by `height` pixels, row by row: red, green, blue and
// alpha for each pixel. A JPEG image is opaque, so each alpha is 255.
pub struct Image { width: i32, height: i32, pixels: u8[] }

// The pixels of an image of `width` by `height` pixels, row by row, with
// `channels` bytes for each pixel. One channel is a gray level. Three
// channels are red, green and blue. Four channels are cyan, magenta,
// yellow and black.
pub struct Pixels { width: i32, height: i32, channels: i32, bytes: u8[] }

pub enum DecodeError { NotJpeg, Unsupported(string), Truncated, Corrupt(string) }

pub function (e: DecodeError) message(): string {
  match e {
    NotJpeg => {
      return "jpeg: not a JPEG file";
    },
    Unsupported(what) => {
      return "jpeg: unsupported: " + what;
    },
    Truncated => {
      return "jpeg: the data ends early";
    },
    Corrupt(what) => {
      return "jpeg: corrupt data: " + what;
    }
  }
}

pub function (e: DecodeError) to_string(): string {
  e.message()
}

impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}
```

### `Huffman tables and bits`

```fern
<<Huffman tables and bits>>=
// The order of the coefficients of a block in the data: zigzag.
function zigzag(): i32[] {
  [0, 1, 8, 16, 9, 2, 3, 10, 17, 24, 32, 25, 18, 11, 4, 5, 12, 19, 26, 33, 40, 48, 41, 34, 27, 20, 13, 6, 7, 14, 21, 28, 35, 42, 49, 56, 57, 50, 43, 36, 29, 22, 15, 23, 30, 37, 44, 51, 58, 59, 52, 45, 38, 31, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63]
}

// A Huffman table. The first `1 << STEP_BITS` of `steps` have the step for
// each number of STEP_BITS bits that starts with a code. Where a longer code
// starts, the number is less than zero, and less it is the index of a second
// table for the LONG_BITS bits after them.
struct Huffman { steps: i32[], ok: bool }

// A table with only the end of block, which has no bits.
function no_table(): Huffman {
  Huffman { steps: __filled(1 << STEP_BITS, step_of(0, 0)), ok: false }
}

const STEP_BITS: i32 = 11;

// A code has 16 bits at most.
const LONG_BITS: i32 = 5;

// The step of a scan for the symbol `rs` with a code of `len` bits. Its fields
// from bit 0 are the count of the bits of the code and of the value after it,
// the distance to the coefficient of the value (from bit 8), the count of the
// bits of the value (from bit 16), and the symbol (from bit 20). An end of
// block has the distance 64.
function step_of(len: i32, rs: i32): i32 {
  let n = rs & 15;
  let distance = if n > 0 || rs == 240 { (rs >> 4) + 1 } else { 64 };
  rs << 20 | n << 16 | distance << 8 | len + n
}

function __filled(n: i32, v: i32): i32[] {
  let out = __alloc_i32(n);
  for i in 0..n {
    out = out.with(i, v);
  }
  out
}

// The table for `counts`, the count of the codes of each length from 1 to 16.
// Bits that are not a code are an end of block. A table with too many codes is
// corrupt, and the codes that do not fit have no step.
function huffman(counts: i32[], symbols: i32[]): Huffman {
  let none = step_of(16, 0);
  let steps = __filled(1 << STEP_BITS, none);
  let code = 0;
  let k = 0;
  for len in 1..17 {
    for j in 0..counts[len - 1] {
      let step = step_of(len, if k < symbols.len() { symbols[k] } else { 0 });
      let word = code << 16 - len;
      let slot = word >> LONG_BITS;
      if slot < 1 << STEP_BITS {
        if len <= STEP_BITS {
          for i in slot..slot + (1 << STEP_BITS - len) {
            steps = steps.with(i, step);
          }
        } else {
          if steps[slot] >= 0 {
            steps = steps.with(slot, -steps.len());
            for i in 0..1 << LONG_BITS {
              steps = steps.append(none);
            }
          }
          let from = (word & (1 << LONG_BITS) - 1) - steps[slot];
          for i in from..from + (1 << 16 - len) {
            steps = steps.with(i, step);
          }
        }
      }
      code += 1;
      k += 1;
    }
    code <<= 1;
  }
  Huffman { steps: steps, ok: true }
}

// A component of the frame: its sampling factors, its quantization table,
// its size in blocks, and the offset of its blocks, 64 coefficients each,
// in the coefficients of the image. The transform of a block gives `size` by
// `size` samples. They are in the planes from `at`, with `stride` samples in a
// row.
struct Component { id: i32, h: i32, v: i32, tq: i32, bw: i32, bh: i32, off: i32, size: i32, at: i32, stride: i32 }

// The entropy-coded bits: the next byte at `pos`, and the bits not used yet
// in `buf`, the first of them at bit `cnt - 1`.
struct Bits { pos: i32, buf: u64, cnt: i32 }

struct Decoder {
  data: u8[],
  width: i32,
  height: i32,
  progressive: bool,
  comps: Component[],
  quant: i32[][],
  dc_tables: Huffman[],
  ac_tables: Huffman[],
  restart: i32,
  hmax: i32,
  vmax: i32,
  mcux: i32,
  mcuy: i32,
  frame: bool,
  max_pixels: i64,
  // The samples of the image in one row of one MCU, for each factor of 1: 8,
  // 4, 2 or 1.
  size: i32,
  // The colour transform of the Adobe segment, or -1 for a file with no
  // such segment. With 0, the components are the colours. With 1, they
  // are YCbCr, and with 2 they are YCCK.
  adobe: i32,
  // The pixels of the result are RGBA.
  opaque: bool,
}

// The size of the image that the decoder gives.
function (d: Decoder) out_width(): i32 {
  (d.width * d.size + 7) / 8
}

function (d: Decoder) out_height(): i32 {
  (d.height * d.size + 7) / 8
}

// The bytes of each pixel, which are four in an `opaque` decoder.
function (d: Decoder) channels(): i32 {
  if d.opaque { 4 } else { d.comps.len() }
}

// The buffer for the pixels of the image, before the decoder writes them.
function (d: Decoder) no_pixels(): u8[] {
  __alloc_u8(d.out_width() * d.out_height() * d.channels())
}

function (d: Decoder) pixels(own bytes: u8[]): Pixels {
  Pixels { width: d.out_width(), height: d.out_height(), channels: d.channels(), bytes: bytes }
}

function u16_at(b: [u8], at: i32): i32 {
  b[at] as i32 << 8 | b[at + 1] as i32
}

// The most bits that one symbol and its value take: a code of 16 bits, and
// 16 more.
const SYMBOL_BITS: i32 = 32;

// Adds bytes to `s` until it has more than 48 bits. A marker ends the data of
// the scan: the bits after it are zero, and `pos` stays at the marker.
function fill(b: [u8], own s: Bits): Bits {
  let pos = s.pos;
  let buf = s.buf;
  let cnt = s.cnt;
  while cnt <= 48 {
    let byte = 0;
    if pos < b.len() {
      byte = b[pos] as i32;
      if byte != 255 {
        pos += 1;
      } else if pos + 1 >= b.len() || b[pos + 1] == 0u8 {
        pos += 2;
      } else {
        byte = 0;
      }
    }
    buf = buf << 8u64 | byte as u64;
    cnt += 8;
  }
  Bits { pos: pos, buf: buf, cnt: cnt }
}

// `s` with at least SYMBOL_BITS bits.
@inline
function ready(b: [u8], own s: Bits): Bits {
  if s.cnt >= SYMBOL_BITS {
    return s;
  }
  fill(b, s)
}

// The next `n` bits of `s`, at most 16, which stay in `s`.
@inline
function peek(s: Bits, n: i32): i32 {
  (s.buf >> (s.cnt - n) as u64) as i32 & (1 << n) - 1
}

@inline
function skip(own s: Bits, n: i32): Bits {
  Bits { ...s, cnt: s.cnt - n }
}

// Reads `n` bits of the data, as a number.
@inline
function bits(b: [u8], own s: Bits, n: i32): (Bits, i32) {
  let st = ready(b, s);
  let v = peek(st, n);
  (skip(st, n), v)
}

// The value of `n` bits `v` that the data codes by its first bit.
function extend(v: i32, n: i32): i32 {
  if n == 0 {
    return 0;
  }
  if v < 1 << n - 1 {
    return v - (1 << n) + 1;
  }
  v
}

// Reads the next symbol. The bits that stay in `s` hold its value.
@inline
function decode(b: [u8], own s: Bits, t: Huffman): (Bits, i32) {
  if !t.ok {
    return (s, 0);
  }
  let st = ready(b, s);
  let word = peek(st, 16);
  let step = t.steps[word >> LONG_BITS];
  if step < 0 {
    step = t.steps[(word & (1 << LONG_BITS) - 1) - step];
  }
  (skip(st, (step & 255) - (step >> 16 & 15)), step >> 20)
}
```

### `segments`

```fern
<<segments>>=
// The most pixels that the four bytes of each pixel of an image can hold.
pub const MAX_PIXELS: i64 = 536870911i64;

// The image in the JPEG file `data`, or an error.
pub function decode_image(data: [u8]): Result[Image, DecodeError] {
  decode_image_limit(data, MAX_PIXELS)
}

// The image in the JPEG file `data`, or an error for a frame of more than
// `max_pixels` pixels.
pub function decode_image_limit(data: [u8], max_pixels: i64): Result[Image, DecodeError] {
  let Pixels { width, height, channels: _, bytes } = decode_file(data, max_pixels, 8, true)?;
  Ok(Image { width: width, height: height, pixels: bytes })
}

// As `decode_image_limit`, for an image `shrink` times smaller in each
// direction. `shrink` is 1, 2, 4 or 8. A different number gives the next
// one of these that is smaller, or 1.
pub function decode_image_smaller(data: [u8], max_pixels: i64, shrink: i32): Result[Image, DecodeError] {
  let Pixels { width, height, channels: _, bytes } = decode_file(data, max_pixels, block_size(shrink), true)?;
  Ok(Image { width: width, height: height, pixels: bytes })
}

// The pixels of the JPEG file `data` with the channels of the file, or an
// error for a frame of more than `max_pixels` pixels. A file with one
// component gives one gray byte for each pixel. A file with three
// components gives a red, a green and a blue byte for each pixel. A file
// with four components gives the levels of its four inks.
pub function decode_pixels(data: [u8], max_pixels: i64): Result[Pixels, DecodeError] {
  decode_file(data, max_pixels, 8, false)
}

// As `decode_pixels`, for an image `shrink` times smaller in each direction.
// `shrink` is 1, 2, 4 or 8. A different number gives the next one of these
// that is smaller, or 1.
pub function decode_smaller(data: [u8], max_pixels: i64, shrink: i32): Result[Pixels, DecodeError] {
  decode_file(data, max_pixels, block_size(shrink), false)
}

// The samples of a block of 8 in each direction for an image `shrink`
// times smaller.
function block_size(shrink: i32): i32 {
  if shrink >= 8 { 1 } else if shrink >= 4 { 2 } else if shrink >= 2 { 4 } else { 8 }
}

// The width and the height of the frame of the JPEG file `data`, or None
// for data with no frame that the decoder accepts. The function does not
// read the scans.
pub function size_of(data: [u8]): Option[(i32, i32)] {
  if !starts_jpeg(data) {
    return None;
  }
  let at = next_marker(data, 2);
  while at >= 0 {
    let end = at + 2 + u16_at(data, at + 2);
    let marker = data[at + 1] as i32;
    if end > data.len() || marker == 218 || other_frame(marker) {
      return None;
    }
    if huffman_frame(marker) {
      return frame_size(data, at + 4, end);
    }
    at = next_marker(data, end);
  }
  None
}

// The width and the height in the frame segment from `seg` to `end`.
function frame_size(b: [u8], seg: i32, end: i32): Option[(i32, i32)] {
  if end - seg < 6 || b[seg] != 8u8 {
    return None;
  }
  let (height, width, n) = (u16_at(b, seg + 1), u16_at(b, seg + 3), b[seg + 5] as i32);
  if width == 0 || height == 0 || n != 1 && n != 3 && n != 4 {
    return None;
  }
  Some((width, height))
}

// The image in `data`, with `size` samples for each 8 of the frame. With
// `opaque`, it has four bytes for each pixel.
function decode_file(data: [u8], max_pixels: i64, size: i32, opaque: bool): Result[Pixels, DecodeError] {
  let b = copy(data);
  if !starts_jpeg(b) {
    return Err(NotJpeg);
  }
  let d = Decoder { data: b, width: 0, height: 0, progressive: false, comps: [], quant: [[], [], [], []], dc_tables: [no_table(), no_table(), no_table(), no_table()], ac_tables: [no_table(), no_table(), no_table(), no_table()], restart: 0, hmax: 1, vmax: 1, mcux: 0, mcuy: 0, frame: false, max_pixels: max_pixels, size: size, adobe: -1, opaque: opaque };
  let coef: i32[] = [];
  let planes: u8[] = [];
  let scanned = false;
  let at = next_marker(d.data, 2);
  while at >= 0 {
    let marker = d.data[at + 1] as i32;
    let seg = at + 4;
    let end = at + 2 + u16_at(d.data, at + 2);
    if end > d.data.len() {
      return Err(Truncated);
    }
    if end < seg {
      return Err(Corrupt("a segment shorter than its length field"));
    }
    if marker == 218 {
      if !d.frame {
        return Err(Corrupt("a scan before the frame"));
      }
      if let Some(e) = scan_header_fault(d.data, seg, end) {
        return Err(e);
      }
      if !scanned {
        // A sequential scan with all the components has the whole image. No
        // scan after it has a component that is new.
        let direct = !d.progressive && d.data[seg] as i32 == d.comps.len();
        let rows = if direct { 1 } else { d.mcuy };
        d = laid_out(d, rows);
        planes = empty_planes(d);
        if direct {
          let (_, pixels, _) = sequential_scan(d, seg, planes, d.no_pixels(), d.channels(), true);
          return Ok(d.pixels(pixels));
        }
        if d.progressive {
          coef = __alloc_i32(total_blocks(d) * 64);
        }
        scanned = true;
      }
      if d.progressive {
        let (next, after) = scan(d, seg, coef);
        coef = next;
        at = next_marker(d.data, after);
      } else {
        let (samples, _, after) = sequential_scan(d, seg, planes, [], 0, false);
        planes = samples;
        at = next_marker(d.data, after);
      }
      continue;
    }
    match segment(d, marker, seg, end) {
      Ok(next) => {
        d = next;
      },
      Err(e) => {
        return Err(e);
      }
    }
    at = next_marker(d.data, end);
  }
  if !d.frame {
    return Err(Corrupt("no frame"));
  }
  if !scanned {
    return Err(Corrupt("no scan"));
  }
  if d.progressive {
    planes = transformed(d, coef, planes);
  }
  let pixels = put_rows(d.no_pixels(), d, planes, d.channels(), 0, d.out_height());
  Ok(d.pixels(pixels))
}

function copy(data: [u8]): u8[] {
  let b: u8[] = [];
  b.concat(data)
}

function starts_jpeg(b: [u8]): bool {
  b.len() >= 4 && b[0] == 255u8 && b[1] == 216u8
}

// A marker with no segment after it: SOI, TEM and the restart markers.
function standalone(marker: i32): bool {
  marker == 216 || marker == 1 || marker >= 208 && marker <= 215
}

// The offset of the next marker from `at` that has a segment, or -1 at the
// end of the image.
function next_marker(b: [u8], at: i32): i32 {
  let p = at;
  while p + 4 <= b.len() {
    let marker = b[p + 1] as i32;
    if b[p] != 255u8 || marker == 255 {
      p += 1;
    } else if marker == 217 {
      return -1;
    } else if standalone(marker) {
      p += 2;
    } else {
      return p;
    }
  }
  -1
}

function exif16(data: [u8], at: i32, little: bool): i32 {
  if little { data[at] as i32 + data[at + 1] as i32 * 256 } else { data[at] as i32 * 256 + data[at + 1] as i32 }
}

function exif32(data: [u8], at: i32, little: bool): i32 {
  if little { exif16(data, at, true) + exif16(data, at + 2, true) * 65536 } else { exif16(data, at, false) * 65536 + exif16(data, at + 2, false) }
}

// The first directory of the TIFF data of an EXIF segment, which is the
// bytes of `data` from `from` to `to`: the index of its first entry, and
// how many of its entries the data has. An entry has 12 bytes.
function tiff_entries(data: [u8], from: i32, to: i32): (i32, i32) {
  if to - from < 14 {
    return (from, 0);
  }
  let little = data[from] == 73u8;
  let dir = exif32(data, from + 4, little);
  if dir < 8 || dir > to - from - 2 {
    return (from, 0);
  }
  let first = from + dir + 2;
  (first, exif16(data, from + dir, little).min((to - first) / 12))
}

// The index of the entry of the orientation in that TIFF data.
function orientation_entry(data: [u8], from: i32, to: i32): Option[i32] {
  let (first, count) = tiff_entries(data, from, to);
  for i in 0..count {
    if exif16(data, first + i * 12, data[from] == 73u8) == 0x0112 {
      return Some(first + i * 12);
    }
  }
  None
}

// True when the segment at the index `at` of `data` has the marker `marker`
// and its data starts with `name`.
function is_named(data: [u8], at: i32, marker: i32, name: string): bool {
  if data[at + 1] as i32 != marker || at + 4 + name.len() > data.len() {
    return false;
  }
  for i in 0..name.len() {
    if data[at + 4 + i] != name[i] {
      return false;
    }
  }
  true
}

function is_exif(data: [u8], at: i32): bool {
  is_named(data, at, 225, "Exif") && at + 10 <= data.len()
}

// The start and the end of each segment of `data` before the first scan.
function first_segments(data: [u8]): (i32, i32)[] {
  let out: (i32, i32)[] = [];
  let at = 2;
  while at + 4 <= data.len() && data[at] == 255u8 && data[at + 1] != 218u8 {
    let end = at + 2 + exif16(data, at + 2, false);
    if end < at + 4 {
      return out;
    }
    out = out.append((at, end.min(data.len())));
    at = end;
  }
  out
}

// The EXIF orientation of the JPEG file `data`: a number from 1 to 8. A
// file that has none gives 1, which is an upright picture.
pub function orientation(data: [u8]): i32 {
  for (at, end) in first_segments(data) {
    if is_exif(data, at) {
      let Some(entry) = orientation_entry(data, at + 10, end) else {
        return 1;
      };
      let value = exif16(data, entry + 8, data[at + 10] == 73u8);
      return if value >= 1 && value <= 8 { value } else { 1 };
    }
  }
  1
}

// The EXIF segment `seg` for an upright picture that changed: with the
// orientation 1, and with no small picture. The second directory of the
// TIFF data has the small picture, and the four bytes after the first
// directory tell where the second one is.
function exif_of_upright(own seg: u8[]): u8[] {
  let to = seg.len();
  if let Some(entry) = orientation_entry(seg, 10, to) {
    let little = seg[10] == 73u8;
    seg = seg.with(entry + 8, if little { 1u8 } else { 0u8 }).with(entry + 9, if little { 0u8 } else { 1u8 });
  }
  let (first, count) = tiff_entries(seg, 10, to);
  let next = first + count * 12;
  if count > 0 && next + 4 <= to {
    for i in next..next + 4 {
      seg = seg.with(i, 0u8);
    }
  }
  seg
}

// The JPEG file `file` with the EXIF data and the colour profile of the
// JPEG file `from`. `file` is an upright picture that a program made from
// the pixels of `from`, for example after an edit. Thus the file keeps the
// date and the place of the photo, and its colours keep their meaning. The
// EXIF data gets the orientation 1, and it loses its small picture, which
// would show the photo before the edit.
pub function with_details(file: [u8], from: [u8]): u8[] {
  let out = part_of(file, 0, 2);
  for (at, end) in first_segments(from) {
    if is_exif(from, at) {
      out = out.concat(exif_of_upright(part_of(from, at, end)));
    } else if is_named(from, at, 226, "ICC_PROFILE") {
      out = out.concat(part_of(from, at, end));
    }
  }
  out.concat(part_of(file, 2, file.len()))
}

function part_of(data: [u8], from: i32, to: i32): u8[] {
  let out: u8[] = [];
  for i in from..to.min(data.len()) {
    out = out.append(data[i]);
  }
  out
}

// The frame markers that this module decodes: baseline, extended and
// progressive Huffman coding.
function huffman_frame(marker: i32): bool {
  marker == 192 || marker == 193 || marker == 194
}

// The frame markers of lossless and arithmetic coding.
function other_frame(marker: i32): bool {
  marker == 195 || marker >= 197 && marker <= 207 && marker != 200 && marker != 204
}

// The decoder after the segment of `marker` from `seg` to `end`.
function segment(own d: Decoder, marker: i32, seg: i32, end: i32): Result[Decoder, DecodeError] {
  if marker == 219 {
    return quant_tables(d, seg, end);
  }
  if marker == 196 {
    return Ok(huffman_tables(d, seg, end));
  }
  if marker == 221 {
    if end - seg < 2 {
      return Err(Truncated);
    }
    let restart = u16_at(d.data, seg);
    return Ok(Decoder { ...d, restart: restart });
  }
  if huffman_frame(marker) {
    return frame(d, seg, end, marker == 194);
  }
  if other_frame(marker) {
    return Err(Unsupported("lossless or arithmetic coding"));
  }
  if marker == 238 {
    let transform = adobe_transform(d.data, seg, end, d.adobe);
    return Ok(Decoder { ...d, adobe: transform });
  }
  Ok(d)
}

// The colour transform of the APP14 segment from `seg` to `end`, or
// `otherwise` for a segment that is not from Adobe software. The segment
// has the text `Adobe`, six bytes, and then the transform.
function adobe_transform(b: [u8], seg: i32, end: i32, otherwise: i32): i32 {
  let name = [65u8, 100u8, 111u8, 98u8, 101u8];
  if end - seg < 12 {
    return otherwise;
  }
  for i in 0..name.len() {
    if b[seg + i] != name[i] {
      return otherwise;
    }
  }
  b[seg + 11] as i32
}

function zeros(n: i32): i32[] {
  let out: i32[] = [];
  for i in 0..n {
    out = out.append(0);
  }
  out
}

function total_blocks(d: Decoder): i32 {
  let n = 0;
  for c in d.comps {
    n += c.bw * c.bh;
  }
  n
}

function quant_tables(own d: Decoder, seg: i32, end: i32): Result[Decoder, DecodeError] {
  let p = seg;
  let tables = d.quant;
  let zz = zigzag();
  while p < end {
    let pq = d.data[p] as i32 >> 4;
    let tq = d.data[p] as i32 & 3;
    p += 1;
    let width = if pq == 0 { 1 } else { 2 };
    if p + 64 * width > end {
      return Err(Truncated);
    }
    let t: i32[] = [];
    for k in 0..64 {
      t = t.append(0);
    }
    for k in 0..64 {
      let v = 0;
      if pq == 0 {
        v = d.data[p] as i32;
        p += 1;
      } else {
        v = u16_at(d.data, p);
        p += 2;
      }
      t = t.with(zz[k], v);
    }
    tables = tables.with(tq, t);
  }
  Ok(Decoder { ...d, quant: tables })
}

function huffman_tables(own d: Decoder, seg: i32, end: i32): Decoder {
  let p = seg;
  let dcs = d.dc_tables;
  let acs = d.ac_tables;
  while p + 17 <= end {
    let class = d.data[p] as i32 >> 4;
    let id = d.data[p] as i32 & 3;
    let counts: i32[] = [];
    let total = 0;
    for i in 0..16 {
      let n = d.data[p + 1 + i] as i32;
      counts = counts.append(n);
      total += n;
    }
    p += 17;
    let symbols: i32[] = [];
    for i in 0..total {
      if p + i < end {
        symbols = symbols.append(d.data[p + i] as i32);
      }
    }
    p += total;
    if class == 0 {
      dcs = dcs.with(id, huffman(counts, symbols));
    } else {
      acs = acs.with(id, huffman(counts, symbols));
    }
  }
  Decoder { ...d, dc_tables: dcs, ac_tables: acs }
}

function frame(own d: Decoder, seg: i32, end: i32, progressive: bool): Result[Decoder, DecodeError] {
  let b = d.data;
  if d.frame {
    return Err(Corrupt("a second frame"));
  }
  if end - seg < 6 || end - seg < 6 + 3 * (b[seg + 5] as i32) {
    return Err(Truncated);
  }
  if b[seg] != 8u8 {
    return Err(Unsupported("a precision other than 8 bits"));
  }
  let height = u16_at(b, seg + 1);
  let width = u16_at(b, seg + 3);
  let n = b[seg + 5] as i32;
  if width <= 0 || height <= 0 || n != 1 && n != 3 && n != 4 {
    return Err(Unsupported("this size or count of components"));
  }
  let (hmax, vmax) = max_sampling(b, seg, n);
  let mcux = (width + 8 * hmax - 1) / (8 * hmax);
  let mcuy = (height + 8 * vmax - 1) / (8 * vmax);
  let Some(comps) = components(b, seg, n, mcux, mcuy, d.size, hmax, vmax) else {
    return Err(Corrupt("a sampling factor of 0"));
  };
  if width as i64 * (height as i64) > min_i64(d.max_pixels, MAX_PIXELS) || samples_of(comps) + ROW_SLACK as i64 > 2147483647i64 {
    return Err(Unsupported("an image of more pixels than the limit"));
  }
  Ok(Decoder { ...d, width: width, height: height, progressive: progressive, comps: comps, hmax: hmax, vmax: vmax, mcux: mcux, mcuy: mcuy, frame: true })
}

// The samples of all the blocks of `comps` at the size of the frame, with
// the slack of each row. The number can be more than an i32 holds.
function samples_of(comps: [Component]): i64 {
  let n = 0i64;
  for c in comps {
    n += (c.bw * 8 + ROW_SLACK) as i64 * (c.bh as i64) * 8i64;
  }
  n
}

function min_i64(a: i64, b: i64): i64 {
  if a < b {
    return a;
  }
  b
}

// The largest horizontal and vertical sampling factors of the frame.
function max_sampling(b: [u8], seg: i32, n: i32): (i32, i32) {
  let hmax = 1;
  let vmax = 1;
  for i in 0..n {
    let f = b[seg + 7 + 3 * i] as i32;
    if f >> 4 > hmax {
      hmax = f >> 4;
    }
    if (f & 15) > vmax {
      vmax = f & 15;
    }
  }
  (hmax, vmax)
}

// The components of the frame, with the offset of the blocks of each, or
// None when a sampling factor is 0. An MCU of the image has `size`
// pixels for each sampling factor. A component with fewer
// samples than pixels gets a larger transform when the image is smaller than
// its frame.
function components(b: [u8], seg: i32, n: i32, mcux: i32, mcuy: i32, size: i32, hmax: i32, vmax: i32): Option[Component[]] {
  let comps: Component[] = [];
  let off = 0;
  for i in 0..n {
    let c = seg + 6 + 3 * i;
    let h = b[c + 1] as i32 >> 4;
    let v = b[c + 1] as i32 & 15;
    if h < 1 || v < 1 {
      return None;
    }
    let side = size;
    while side < 8 && hmax * size % (2 * h * side) == 0 && vmax * size % (2 * v * side) == 0 {
      side *= 2;
    }
    let stride = mcux * h * side + ROW_SLACK;
    comps = comps.append(Component { id: b[c] as i32, h: h, v: v, tq: b[c + 2] as i32 & 3, bw: mcux * h, bh: mcuy * v, off: off, size: side, at: 0, stride: stride });
    off += mcux * h * mcuy * v * 64;
  }
  Some(comps)
}
```

### `scans`

```fern
<<scans>>=
// The parameters of a scan: its components, by their index in the frame,
// with their DC and AC tables, the band of coefficients from ss to se, and
// the bit positions ah and al.
struct Scan { comps: i32[], td: i32[], ta: i32[], ss: i32, se: i32, ah: i32, al: i32 }

// Decodes the scan whose header starts at `seg` into `coef`. It gives the
// coefficients and the offset of the marker after the data of the scan.
function scan(d: Decoder, seg: i32, own coef: i32[]): (i32[], i32) {
  let b = d.data;
  let (sc, start) = scan_header(d, seg);
  let st = Bits { pos: start, buf: 0u64, cnt: 0 };
  let zz = zigzag();
  let c = coef;
  let n = sc.comps.len();
  let dc = zeros(n);
  let eob = 0;
  let (units, ubw) = scan_units(d, sc);
  for u in 0..units {
    if d.restart > 0 && u > 0 && u % d.restart == 0 {
      st = restart(b, st);
      dc = zeros(n);
      eob = 0;
    }
    for k in 0..n {
      let comp = d.comps[sc.comps[k]];
      let (bx, by, nx, ny) = (u % ubw, u / ubw, 1, 1);
      if n > 1 {
        bx = u % d.mcux * comp.h;
        by = u / d.mcux * comp.v;
        nx = comp.h;
        ny = comp.v;
      }
      for yy in 0..ny {
        for xx in 0..nx {
          let idx = (by + yy) * comp.bw + bx + xx;
          let (c1, s1, p1, e1) = block(d, sc, k, comp.off + idx * 64, c, st, dc[k], eob, zz);
          c = c1;
          st = s1;
          dc = dc.with(k, p1);
          eob = e1;
        }
      }
    }
  }
  (c, data_end(b, st.pos))
}

// The bytes of `work` for a block: the coefficients of the block as i32
// values, 16 bytes that a value after the last coefficient goes to, and 256
// bytes for the transform.
const WORK: i32 = 528;

const SCRATCH: i32 = 272;

// The state of a sequential scan: the bits, the DC prediction of the
// component, and the places of the coefficients of the last block after its
// first one: the bits of all their offsets in `work`.
struct Reader { pos: i32, buf: u64, cnt: i32, dc: i32, seen: i32 }

// The bits of the places of the coefficients in the columns and in the rows
// from 4 to 7.
const HIGH_COLUMNS: i32 = 16;

const HIGH_ROWS: i32 = 128;

@inline
function put_i32(own work: u8[], at: i32, v: i32): u8[] {
  work.with(at, v as u8).with(at + 1, (v >> 8) as u8).with(at + 2, (v >> 16) as u8).with(at + 3, (v >> 24) as u8)
}

// The 32 bits of `b` from `at`, the first byte highest.
@inline
function word_at(b: [u8], at: i32): u32 {
  b[at] as u32 << 24 | b[at + 1] as u32 << 16 | b[at + 2] as u32 << 8 | b[at + 3] as u32
}

// True when a byte of `w` is 255.
@inline
function has_marker(w: u32): bool {
  (w & (w + 0x01010101u32 ^ w) & 0x80808080u32) != 0u32
}

// The value of the last `n` of the first `total` bits of `buf`, which has
// `cnt` bits. The data codes the sign by the first bit of the value.
@inline
function value_of(buf: u64, cnt: i32, step: i32): i32 {
  let one = 1u64 << (step >> 16 & 15) as u64;
  let raw = buf >> (cnt - (step & 255)) as u64 & one - 1u64;
  // All ones for a value whose first bit is zero.
  let negative = (raw as i64 - (one >> 1u64) as i64 >> 63i64) as u64;
  (raw + (negative & 1u64 - one)) as i32
}

@inline
function refill(b: [u8], own s: Reader): Reader {
  if s.cnt >= SYMBOL_BITS {
    return s;
  }
  if s.pos + 4 <= b.len() {
    let word = word_at(b, s.pos);
    if !has_marker(word) {
      return Reader { ...s, pos: s.pos + 4, buf: s.buf << 32u64 | word as u64, cnt: s.cnt + 32 };
    }
  }
  let Bits { pos, buf, cnt } = fill(b, Bits { pos: s.pos, buf: s.buf, cnt: s.cnt });
  Reader { ...s, pos: pos, buf: buf, cnt: cnt }
}

@inline
function next_step(s: Reader, steps: i32[]): i32 {
  let step = steps[(s.buf >> (s.cnt - STEP_BITS) as u64) as i32 & (1 << STEP_BITS) - 1];
  if step < 0 {
    return steps[((s.buf >> (s.cnt - 16) as u64) as i32 & (1 << LONG_BITS) - 1) - step];
  }
  step
}

// What a scan needs for a component: the steps of its DC and AC codes, and
// its `places`.
struct Coder { dc: i32[], ac: i32[], places: i32[] }

// Decodes a block of a sequential scan. `work`, which is zero, gets the
// coefficients, multiplied by their factors. It stays zero when the block has
// only its first coefficient, or with `only_first`.
@noinline
function read_block(b: u8[], own r: Reader, own work: u8[], c: Coder, only_first: bool): (Reader, u8[]) {
  if work.len() < WORK {
    return (r, work);
  }
  let s = refill(b, r);
  let first = next_step(s, c.dc);
  s = refill(b, Reader { ...s, cnt: s.cnt - (first & 255), dc: s.dc + value_of(s.buf, s.cnt, first) });
  let steps = c.ac;
  let step = next_step(s, steps);
  if (step >> 8 & 255) == 64 {
    return (Reader { ...s, cnt: s.cnt - (step & 255), seen: 0 }, work);
  }
  let k = 0;
  if only_first {
    while true {
      s = Reader { ...s, cnt: s.cnt - (step & 255) };
      k += step >> 8 & 255;
      if k >= 63 {
        return (Reader { ...s, seen: 0 }, work);
      }
      s = refill(b, s);
      step = next_step(s, steps);
    }
  }
  let places = c.places;
  work = put_i32(work, 0, s.dc * (places[0] >> 9));
  let seen = 0;
  while true {
    let value = value_of(s.buf, s.cnt, step);
    s = Reader { ...s, cnt: s.cnt - (step & 255) };
    k += step >> 8 & 255;
    let place = places[k & 127];
    seen |= place;
    // The mask keeps the four bytes in the length that the test above gives,
    // so they are one store.
    let at = place & 511;
    let v = value * (place >> 9);
    work = work.with(at, v as u8).with(at + 1, (v >> 8) as u8).with(at + 2, (v >> 16) as u8).with(at + 3, (v >> 24) as u8);
    if k >= 63 {
      break;
    }
    s = refill(b, s);
    step = next_step(s, steps);
  }
  // The bit keeps `seen` above zero when the only coefficients are zeros.
  (Reader { ...s, seen: seen | 256 }, work)
}

// The place in `work` of each coefficient of `c` in the order of the data, in
// the low 9 bits, and its quantization factor in the bits above them. The
// indexes after 63 are those of a step that goes past the end of a block. A
// quantization table that the file does not define has only the factor 1.
function places(d: Decoder, c: Component): i32[] {
  let q = d.quant[c.tq];
  let zz = zigzag();
  let out = __filled(128, 256);
  for i in 0..64 {
    out = out.with(i, (if q.len() == 64 { q[zz[i]] } else { 1 }) << 9 | 4 * zz[i]);
  }
  out
}

// Decodes the scan of a sequential file whose header starts at `seg` into
// `planes`. With `direct`, the scan has all the components. The planes then
// have one row of MCUs, and each row goes to `image` before the next one
// replaces it, so that the samples stay in the cache. The function gives the
// planes, the image, and the offset of the marker after the data of the scan.
function sequential_scan(d: Decoder, seg: i32, own planes: u8[], own image: u8[], channels: i32, direct: bool): (u8[], u8[], i32) {
  let b = d.data;
  let (sc, start) = scan_header(d, seg);
  let r = Reader { pos: start, buf: 0u64, cnt: 0, dc: 0, seen: 0 };
  let n = sc.comps.len();
  let dc = zeros(n);
  let work = __alloc_u8(WORK);
  let coders: Coder[] = [];
  for k in 0..n {
    coders = coders.append(Coder { dc: d.dc_tables[sc.td[k]].steps, ac: d.ac_tables[sc.ta[k]].steps, places: places(d, d.comps[sc.comps[k]]) });
  }
  let (units, ubw) = scan_units(d, sc);
  let left = d.restart;
  let column = 0;
  let row = 0;
  let y = 0;
  let height = if n > 1 { d.vmax * d.size } else { d.size };
  for u in 0..units {
    if d.restart > 0 && left == 0 {
      let Bits { pos, buf, cnt } = restart(b, Bits { pos: r.pos, buf: r.buf, cnt: r.cnt });
      r = Reader { pos: pos, buf: buf, cnt: cnt, dc: 0, seen: 0 };
      dc = zeros(n);
      left = d.restart;
    }
    left -= 1;
    for k in 0..n {
      let c = d.comps[sc.comps[k]];
      let (nx, ny) = if n > 1 { (c.h, c.v) } else { (1, 1) };
      r = Reader { ...r, dc: dc[k] };
      for by in 0..ny {
        let to = c.at + ((row * ny + by) * c.stride + column * nx) * c.size;
        for x in 0..nx {
          let (next, coefs) = read_block(b, r, work, coders[k], c.size == 1);
          r = next;
          let (scratch, samples) = transform(coefs, planes, to + x * c.size, c, r.dc * (coders[k].places[0] >> 9), r.seen);
          work = scratch;
          planes = samples;
        }
      }
      dc = dc.with(k, r.dc);
    }
    column += 1;
    if column == ubw {
      column = 0;
      if direct {
        image = put_rows(image, d, planes, channels, y, height);
        y += height;
      } else {
        row += 1;
      }
    }
  }
  (planes, image, data_end(b, r.pos))
}

// The fault of the scan header at `seg`, a segment that ends at `end`: a
// header longer than its segment, a table selector past the four tables of
// each class, or a spectral selection outside the 64 coefficients.
function scan_header_fault(b: [u8], seg: i32, end: i32): Option[DecodeError] {
  if end - seg < 1 {
    return Some(Truncated);
  }
  let n = b[seg] as i32;
  if end - seg < 1 + 2 * n + 3 {
    return Some(Truncated);
  }
  for i in 0..n {
    let tables = b[seg + 2 + 2 * i] as i32;
    if tables >> 4 > 3 || (tables & 15) > 3 {
      return Some(Corrupt("a Huffman table selector past 3"));
    }
  }
  let ss = b[seg + 1 + 2 * n] as i32;
  let se = b[seg + 2 + 2 * n] as i32;
  if ss > 63 || se > 63 || ss > se {
    return Some(Corrupt("a spectral selection outside 0 to 63"));
  }
  None
}

// The parameters of the scan whose header starts at `seg`, and the offset
// of its data.
function scan_header(d: Decoder, seg: i32): (Scan, i32) {
  let b = d.data;
  let n = b[seg] as i32;
  let ids: i32[] = [];
  let tds: i32[] = [];
  let tas: i32[] = [];
  for i in 0..n {
    let id = b[seg + 1 + 2 * i] as i32;
    let tables = b[seg + 2 + 2 * i] as i32;
    for k in 0..d.comps.len() {
      if d.comps[k].id == id {
        ids = ids.append(k);
        tds = tds.append(tables >> 4);
        tas = tas.append(tables & 15);
      }
    }
  }
  let p = seg + 1 + 2 * n;
  (Scan { comps: ids, td: tds, ta: tas, ss: b[p] as i32, se: b[p + 1] as i32, ah: b[p + 2] as i32 >> 4, al: b[p + 2] as i32 & 15 }, p + 3)
}

// The units of a scan, and the width of a row of them in blocks. A scan of
// one component has its blocks in order, as far as the image reaches. A
// scan of more has interleaved MCUs, each with the h by v blocks of each
// component.
function scan_units(d: Decoder, sc: Scan): (i32, i32) {
  if sc.comps.len() != 1 {
    return (d.mcux * d.mcuy, d.mcux);
  }
  let comp = d.comps[sc.comps[0]];
  let ubw = ((d.width * comp.h + d.hmax - 1) / d.hmax + 7) / 8;
  let ubh = ((d.height * comp.v + d.vmax - 1) / d.vmax + 7) / 8;
  (ubw * ubh, ubw)
}

// The offset of the next marker from `at` that is not a restart marker:
// the end of the data of a scan.
function data_end(b: [u8], at: i32): i32 {
  let q = at;
  while q + 1 < b.len() && !(b[q] == 255u8 && b[q + 1] != 0u8 && !(b[q + 1] >= 208u8 && b[q + 1] <= 215u8)) {
    q += 1;
  }
  q
}

// The bits after the next restart marker.
function restart(b: [u8], s: Bits): Bits {
  let q = s.pos;
  while q + 1 < b.len() && !(b[q] == 255u8 && b[q + 1] >= 208u8 && b[q + 1] <= 215u8) {
    q += 1;
  }
  Bits { pos: q + 2, buf: 0u64, cnt: 0 }
}

// Decodes the part of the block at `base` that the scan holds, for the
// `k`th component of the scan. It gives the coefficients, the bits, the DC
// prediction and the end-of-band run.
function block(d: Decoder, sc: Scan, k: i32, base: i32, own coef: i32[], own s: Bits, pred: i32, eob: i32, zz: i32[]): (i32[], Bits, i32, i32) {
  let b = d.data;
  if base < 0 || base + 64 > coef.len() {
    return (coef, s, pred, eob);
  }
  let st = s;
  let c = coef;
  let dc = pred;
  let dct = d.dc_tables[sc.td[k]];
  let act = d.ac_tables[sc.ta[k]];
  if sc.ss == 0 {
    if sc.ah == 0 {
      let (s1, t) = decode(b, st, dct);
      let (s2, v) = bits(b, s1, t);
      st = s2;
      dc += extend(v, t);
      c = c.with(base, dc << sc.al);
    } else {
      let (s1, bit) = bits(b, st, 1);
      st = s1;
      if bit != 0 {
        let old = c[base];
        c = c.with(base, old | 1 << sc.al);
      }
    }
    if sc.se == 0 {
      return (c, st, dc, eob);
    }
  }
  let ss = sc.ss;
  if ss == 0 {
    ss = 1;
  }
  if sc.ah == 0 {
    let (s4, band) = ac_first(b, st, act, c, base, ss, sc.se, sc.al, eob, zz);
    return (band.coef, s4, dc, band.eobrun);
  }
  let (s5, band) = ac_refine(b, st, act, c, base, ss, sc.se, sc.al, eob, zz);
  (band.coef, s5, dc, band.eobrun)
}

struct Band { coef: i32[], eobrun: i32 }

// The first bits of the AC coefficients from ss to se, at bit `al`.
function ac_first(b: [u8], own s: Bits, t: Huffman, own coef: i32[], base: i32, ss: i32, se: i32, al: i32, eobrun: i32, zz: i32[]): (Bits, Band) {
  if eobrun > 0 {
    return (s, Band { coef: coef, eobrun: eobrun - 1 });
  }
  let st = s;
  let c = coef;
  let k = ss;
  let run = 0;
  while k <= se {
    let (s1, rs) = decode(b, st, t);
    st = s1;
    let r = rs >> 4;
    let n = rs & 15;
    if n == 0 {
      if r < 15 {
        run = (1 << r) - 1;
        if r > 0 {
          let (s2, extra) = bits(b, st, r);
          st = s2;
          run += extra;
        }
        break;
      }
      k += 16;
      continue;
    }
    k += r;
    let (s3, v) = bits(b, st, n);
    st = s3;
    if k <= 63 {
      c = c.with(base + zz[k], extend(v, n) << al);
    }
    k += 1;
  }
  (st, Band { coef: c, eobrun: run })
}

// Adds one bit at `al` to a coefficient that is not zero.
function refine(b: [u8], own s: Bits, own coef: i32[], at: i32, al: i32): (Bits, i32[]) {
  let (s1, bit) = bits(b, s, 1);
  let v = coef[at];
  if bit != 0 && (v & 1 << al) == 0 {
    if v >= 0 {
      return (s1, coef.with(at, v + (1 << al)));
    }
    return (s1, coef.with(at, v - (1 << al)));
  }
  (s1, coef)
}

// The next bit of each AC coefficient from ss to se: a bit for each that is
// not zero yet, and the new coefficients of 1 or -1 at bit `al`.
function ac_refine(b: [u8], own s: Bits, t: Huffman, own coef: i32[], base: i32, ss: i32, se: i32, al: i32, eobrun: i32, zz: i32[]): (Bits, Band) {
  let st = s;
  let c = coef;
  let k = ss;
  let run = eobrun;
  if run == 0 {
    while k <= se {
      let (s1, rs) = decode(b, st, t);
      st = s1;
      let r = rs >> 4;
      let n = rs & 15;
      let value = 0;
      if n != 0 {
        let (s2, bit) = bits(b, st, 1);
        st = s2;
        value = 2 * bit - 1 << al;
      } else if r != 15 {
        let (s3, extra) = bits(b, st, r);
        st = s3;
        run = (1 << r) + extra;
        break;
      }
      let (s4, c4, at) = advance(b, st, c, base, k, se, r, al, zz);
      st = s4;
      c = c4;
      k = at;
      if value != 0 && k <= se {
        c = c.with(base + zz[k], value);
      }
      k += 1;
    }
  }
  if run > 0 {
    let (s5, c5, at) = advance(b, st, c, base, k, se, 64, al, zz);
    return (s5, Band { coef: c5, eobrun: run - 1 });
  }
  (st, Band { coef: c, eobrun: run })
}

// Refines each coefficient from k that is not zero, and passes `r` zero
// coefficients. It stops at the zero coefficient after them, or after se.
// It gives the bits, the coefficients and the place where it stopped.
function advance(b: [u8], own s: Bits, own coef: i32[], base: i32, k0: i32, se: i32, r0: i32, al: i32, zz: i32[]): (Bits, i32[], i32) {
  let st = s;
  let c = coef;
  let k = k0;
  let r = r0;
  while k <= se {
    let at = base + zz[k];
    if c[at] != 0 {
      let (s1, nc) = refine(b, st, c, at, al);
      st = s1;
      c = nc;
    } else if r == 0 {
      return (st, c, k);
    } else {
      r -= 1;
    }
    k += 1;
  }
  (st, c, k)
}
```

### `the pixels`

```fern
<<the pixels>>=
// The bytes after the samples of each row of a component. The lanes read and
// write them.
const ROW_SLACK: i32 = 32;

// `d` with places in the planes for `rows` rows of MCUs of each component.
function laid_out(own d: Decoder, rows: i32): Decoder {
  let comps: Component[] = [];
  let at = 0;
  for c in d.comps {
    comps = comps.append(Component { ...c, at: at, bh: rows * c.v });
    at += c.stride * rows * c.v * c.size;
  }
  Decoder { ...d, comps: comps }
}

// The planes of the components of `d` before the first scan. Each sample is
// 128, which is the sample of a block with no data. A component has no data
// when its scan is missing.
function empty_planes(d: Decoder): u8[] {
  let n = 0;
  for c in d.comps {
    n += c.stride * c.bh * c.size;
  }
  let out = __alloc_u8(n + ROW_SLACK);
  let at = 0;
  while at < n {
    out = __u8x16_with(out, at, __u8x16_splat(128u8));
    at += 16;
  }
  out
}

// One pass of the integer transform of the Independent JPEG Group code, with
// 13 fraction bits, on four columns. The eight values of a column are 32 bytes
// apart in `work` from `from`, and the results go to `to` in the same order.
@inline
function pass(own work: u8[], from: i32, to: i32, bias: i32, shift: i32): u8[] {
  let c2 = __i32x4_load(work, from + 64);
  let c6 = __i32x4_load(work, from + 192);
  let e = (c2 + c6) * __i32x4_splat(4433);
  let e2 = e - c6 * __i32x4_splat(15137);
  let e3 = e + c2 * __i32x4_splat(6270);
  let c0 = __i32x4_load(work, from);
  let c4 = __i32x4_load(work, from + 128);
  let e0 = __i32x4_shl(c0 + c4, 13) + __i32x4_splat(bias);
  let e1 = __i32x4_shl(c0 - c4, 13) + __i32x4_splat(bias);
  let a0 = e0 + e3;
  let a1 = e1 + e2;
  let a2 = e1 - e2;
  let a3 = e0 - e3;
  let c1 = __i32x4_load(work, from + 32);
  let c3 = __i32x4_load(work, from + 96);
  let c5 = __i32x4_load(work, from + 160);
  let c7 = __i32x4_load(work, from + 224);
  let z5 = (c7 + c3 + c5 + c1) * __i32x4_splat(9633);
  let z1 = (c7 + c1) * __i32x4_splat(7373);
  let z2 = (c5 + c3) * __i32x4_splat(20995);
  let z3 = z5 - (c7 + c3) * __i32x4_splat(16069);
  let z4 = z5 - (c5 + c1) * __i32x4_splat(3196);
  let o0 = c1 * __i32x4_splat(12299) - z1 + z4;
  let o1 = c3 * __i32x4_splat(25172) - z2 + z3;
  let o2 = c5 * __i32x4_splat(16819) - z2 + z4;
  let o3 = c7 * __i32x4_splat(2446) - z1 + z3;
  work = __i32x4_with(work, to, __i32x4_shr(a0 + o0, shift));
  work = __i32x4_with(work, to + 32, __i32x4_shr(a1 + o1, shift));
  work = __i32x4_with(work, to + 64, __i32x4_shr(a2 + o2, shift));
  work = __i32x4_with(work, to + 96, __i32x4_shr(a3 + o3, shift));
  work = __i32x4_with(work, to + 128, __i32x4_shr(a3 - o3, shift));
  work = __i32x4_with(work, to + 160, __i32x4_shr(a2 - o2, shift));
  work = __i32x4_with(work, to + 192, __i32x4_shr(a1 - o1, shift));
  __i32x4_with(work, to + 224, __i32x4_shr(a0 - o0, shift))
}

// Turns the 4 by 4 values at `from`, so that each row becomes a column at
// `to`. The rows are 32 bytes apart.
@inline
function turn(own work: u8[], from: i32, to: i32): u8[] {
  let r0 = __f32x4_load_bytes(work, from);
  let r1 = __f32x4_load_bytes(work, from + 32);
  let r2 = __f32x4_load_bytes(work, from + 64);
  let r3 = __f32x4_load_bytes(work, from + 96);
  let a = __f32x4_zip_lo(r0, r2);
  let b = __f32x4_zip_lo(r1, r3);
  let c = __f32x4_zip_hi(r0, r2);
  let d = __f32x4_zip_hi(r1, r3);
  work = __f32x4_with_bytes(work, to, __f32x4_zip_lo(a, b));
  work = __f32x4_with_bytes(work, to + 32, __f32x4_zip_hi(a, b));
  work = __f32x4_with_bytes(work, to + 64, __f32x4_zip_lo(c, d));
  __f32x4_with_bytes(work, to + 96, __f32x4_zip_hi(c, d))
}

// `pass` for columns whose last four values are zero.
@inline
function low_pass(own work: u8[], from: i32, to: i32, bias: i32, shift: i32): u8[] {
  let c0 = __i32x4_shl(__i32x4_load(work, from), 13) + __i32x4_splat(bias);
  let c1 = __i32x4_load(work, from + 32);
  let c2 = __i32x4_load(work, from + 64);
  let c3 = __i32x4_load(work, from + 96);
  let e2 = c2 * __i32x4_splat(4433);
  let e3 = c2 * __i32x4_splat(10703);
  let a0 = c0 + e3;
  let a1 = c0 + e2;
  let a2 = c0 - e2;
  let a3 = c0 - e3;
  let z = (c1 + c3) * __i32x4_splat(9633);
  let o0 = z + c1 * __i32x4_splat(1730);
  let o1 = z - c3 * __i32x4_splat(11892);
  let o2 = c1 * __i32x4_splat(6437) - c3 * __i32x4_splat(11362);
  let o3 = c1 * __i32x4_splat(2260) - c3 * __i32x4_splat(6436);
  work = __i32x4_with(work, to, __i32x4_shr(a0 + o0, shift));
  work = __i32x4_with(work, to + 32, __i32x4_shr(a1 + o1, shift));
  work = __i32x4_with(work, to + 64, __i32x4_shr(a2 + o2, shift));
  work = __i32x4_with(work, to + 96, __i32x4_shr(a3 + o3, shift));
  work = __i32x4_with(work, to + 128, __i32x4_shr(a3 - o3, shift));
  work = __i32x4_with(work, to + 160, __i32x4_shr(a2 - o2, shift));
  work = __i32x4_with(work, to + 192, __i32x4_shr(a1 - o1, shift));
  __i32x4_with(work, to + 224, __i32x4_shr(a0 - o0, shift))
}

// The second pass for the four rows of SCRATCH at `from`, whose samples go to
// `out` from `at`. Each write of a row also changes the 8 samples after it.
// `low` is true when the last four values of each row are zero.
@inline
function four_rows(own work: u8[], from: i32, low: bool, own out: u8[], at: i32, w: i32): (u8[], u8[]) {
  work = turn(work, from, 0);
  // The bias rounds the result, and moves the samples from -128 up to 0.
  if low {
    work = low_pass(work, 0, 0, 33685504, 18);
  } else {
    work = pass(turn(work, from + 16, 128), 0, 0, 33685504, 18);
  }
  let left = __i16x8_narrow_u(
    __i32x4_narrow(__i32x4_load(work, 0), __i32x4_load(work, 32)),
    __i32x4_narrow(__i32x4_load(work, 64), __i32x4_load(work, 96)),
  );
  let right = __i16x8_narrow_u(
    __i32x4_narrow(__i32x4_load(work, 128), __i32x4_load(work, 160)),
    __i32x4_narrow(__i32x4_load(work, 192), __i32x4_load(work, 224)),
  );
  let rows = __u8x16_of(0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14, 3, 7, 11, 15);
  work = __u8x16_with(__u8x16_with(work, 0, __u8x16_swizzle(left, rows)), 16, __u8x16_swizzle(right, rows));
  let l = __f32x4_load_bytes(work, 0);
  let r = __f32x4_load_bytes(work, 16);
  let upper = __f32x4_zip_lo(l, r);
  let lower = __f32x4_zip_hi(l, r);
  out = __f32x4_with_bytes(out, at, upper);
  out = __f32x4_with_bytes(out, at + w, __f32x4_swap_halves(upper));
  out = __f32x4_with_bytes(out, at + 2 * w, lower);
  (work, __f32x4_with_bytes(out, at + 3 * w, __f32x4_swap_halves(lower)))
}

// The 8 by 8 samples of the block in `work`, written to `out` from `at`, with
// `w` samples in a row. The 8 samples after each row of the block change, so
// the blocks of a row go from left to right. `seen` has the places of the
// coefficients.
function whole(own work: u8[], own out: u8[], at: i32, w: i32, seen: i32): (u8[], u8[]) {
  if work.len() < WORK {
    return (work, out);
  }
  let low = (seen & HIGH_COLUMNS) == 0;
  if (seen & HIGH_ROWS) == 0 {
    work = low_pass(work, 0, SCRATCH, 1024, 11);
    if !low {
      work = low_pass(work, 16, SCRATCH + 16, 1024, 11);
    }
  } else {
    work = pass(work, 0, SCRATCH, 1024, 11);
    if !low {
      work = pass(work, 16, SCRATCH + 16, 1024, 11);
    }
  }
  let (w1, o1) = four_rows(work, SCRATCH, low, out, at, w);
  four_rows(w1, SCRATCH + 128, low, o1, at + 4 * w, w)
}

function clamp255(v: i32): u8 {
  if v < 0 {
    return 0u8;
  }
  if v > 255 {
    return 255u8;
  }
  v as u8
}

function i32_at(work: [u8], at: i32): i32 {
  work[at] as i32 | work[at + 1] as i32 << 8 | work[at + 2] as i32 << 16 | work[at + 3] as i32 << 24
}

// One pass of the transform of 8 coefficients to 4 values, on four columns.
// The coefficient of the middle frequency has no part in it.
@inline
function half_pass(own work: u8[], from: i32, to: i32, bias: i32, shift: i32): u8[] {
  let c1 = __i32x4_load(work, from + 32);
  let c3 = __i32x4_load(work, from + 96);
  let c5 = __i32x4_load(work, from + 160);
  let c7 = __i32x4_load(work, from + 224);
  let c0 = __i32x4_shl(__i32x4_load(work, from), 14) + __i32x4_splat(bias);
  let e = __i32x4_load(work, from + 64) * __i32x4_splat(15137) - __i32x4_load(work, from + 192) * __i32x4_splat(6270);
  let a0 = c0 + e;
  let a1 = c0 - e;
  let o1 = c5 * __i32x4_splat(11893) - c7 * __i32x4_splat(1730) - c3 * __i32x4_splat(17799) + c1 * __i32x4_splat(8697);
  let o0 = c3 * __i32x4_splat(7373) - c7 * __i32x4_splat(4176) - c5 * __i32x4_splat(4926) + c1 * __i32x4_splat(20995);
  work = __i32x4_with(work, to, __i32x4_shr(a0 + o0, shift));
  work = __i32x4_with(work, to + 32, __i32x4_shr(a1 + o1, shift));
  work = __i32x4_with(work, to + 64, __i32x4_shr(a1 - o1, shift));
  __i32x4_with(work, to + 96, __i32x4_shr(a0 - o0, shift))
}

// The 4 by 4 samples of the block in `work`.
function half(own work: u8[], own out: u8[], at: i32, w: i32): (u8[], u8[]) {
  if work.len() < WORK {
    return (work, out);
  }
  work = half_pass(work, 0, SCRATCH, 2048, 12);
  work = half_pass(work, 16, SCRATCH + 16, 2048, 12);
  work = turn(work, SCRATCH, 0);
  work = turn(work, SCRATCH + 16, 128);
  work = half_pass(work, 0, SCRATCH, 67371008, 19);
  let samples = __i16x8_narrow_u(
    __i32x4_narrow(__i32x4_load(work, SCRATCH), __i32x4_load(work, SCRATCH + 32)),
    __i32x4_narrow(__i32x4_load(work, SCRATCH + 64), __i32x4_load(work, SCRATCH + 96)),
  );
  work = __u8x16_with(work, 0, __u8x16_swizzle(samples, __u8x16_of(0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14, 3, 7, 11, 15)));
  for y in 0..4 {
    out = put_i32(out, at + y * w, i32_at(work, 4 * y));
  }
  (work, out)
}

// The part of the odd frequencies in the transform of the row of `work` at `at`
// to 2 values.
@inline
function odd_part(work: u8[], at: i32): i32 {
  i32_at(work, at + 4) * 29692 - i32_at(work, at + 12) * 10426 + i32_at(work, at + 20) * 6967 - i32_at(work, at + 28) * 5906
}

// The first pass of the transform to 2 values, on the four columns at `from`.
@inline
function quarter_pass(own work: u8[], from: i32): u8[] {
  let even = __i32x4_shl(__i32x4_load(work, from), 15) + __i32x4_splat(4096);
  let odd = __i32x4_load(work, from + 32) * __i32x4_splat(29692) - __i32x4_load(work, from + 96) * __i32x4_splat(10426)
    + __i32x4_load(work, from + 160) * __i32x4_splat(6967) - __i32x4_load(work, from + 224) * __i32x4_splat(5906);
  work = __i32x4_with(work, SCRATCH + from, __i32x4_shr(even + odd, 13));
  __i32x4_with(work, SCRATCH + 32 + from, __i32x4_shr(even - odd, 13))
}

// The 2 by 2 samples of the block in `work`.
function quarter(own work: u8[], own out: u8[], at: i32, w: i32): (u8[], u8[]) {
  if work.len() < WORK {
    return (work, out);
  }
  work = quarter_pass(work, 0);
  work = quarter_pass(work, 16);
  for y in 0..2 {
    let row = SCRATCH + 32 * y;
    // The bias rounds the result, and moves the samples from -128 up to 0.
    let even = (i32_at(work, row) << 15) + 134742016;
    let odd = odd_part(work, row);
    out = out.with(at + y * w, clamp255(even + odd >> 20)).with(at + y * w + 1, clamp255(even - odd >> 20));
  }
  (work, out)
}

// The samples of a block with only its first coefficient.
function flat(own out: u8[], at: i32, c: Component, first: i32): u8[] {
  let sample = clamp255((first + 4 >> 3) + 128);
  if c.size == 8 {
    let row = __u8x16_splat(sample);
    for y in 0..8 {
      out = __u8x16_with(out, at + y * c.stride, row);
    }
    return out;
  }
  for y in 0..c.size {
    for x in 0..c.size {
      out = out.with(at + y * c.stride + x, sample);
    }
  }
  out
}

// `work` with a block of zeros.
@inline
function cleared(own work: u8[]): u8[] {
  if work.len() < WORK {
    return work;
  }
  let zero = __i32x4_splat(0);
  for i in 0..16 {
    work = __i32x4_with(work, 16 * i, zero);
  }
  work
}

// Writes the samples of the block in `work` to `out` from `at`, and sets the
// block to zero again. `seen` has the places of the coefficients. It is zero
// when the block has only its first coefficient, `first`, and `work` is zero.
function transform(own work: u8[], own out: u8[], at: i32, c: Component, first: i32, seen: i32): (u8[], u8[]) {
  if seen == 0 {
    return (work, flat(out, at, c, first));
  }
  let (scratch, samples) = if c.size == 8 { whole(work, out, at, c.stride, seen) } else if c.size == 4 { half(work, out, at, c.stride) } else { quarter(work, out, at, c.stride) };
  (cleared(scratch), samples)
}

// The samples of the coefficients `coef` of a progressive file.
function transformed(d: Decoder, coef: [i32], own planes: u8[]): u8[] {
  let work = __alloc_u8(WORK);
  for c in d.comps {
    let q = d.quant[c.tq];
    if q.len() < 64 {
      q = __filled(64, 1);
    }
    for i in 0..c.bw * c.bh {
      let base = c.off + 64 * i;
      let seen = 0;
      if c.size > 1 {
        for k in 1..64 {
          if coef[base + k] != 0 {
            seen |= 4 * k;
          }
        }
      }
      if seen != 0 {
        for k in 0..64 {
          work = put_i32(work, 4 * k, coef[base + k] * q[k]);
        }
      }
      let (scratch, samples) = transform(work, planes, c.at + (i / c.bw * c.stride + i % c.bw) * c.size, c, coef[base] * q[0], seen);
      work = scratch;
      planes = samples;
    }
  }
  planes
}

// One row of `width` pixels from the samples from `row`: each pixel gets its
// nearest sample, `num` samples for each `den` pixels. `line` has room for 32
// samples after the row.
function spread(own line: u8[], samples: [u8], row: i32, num: i32, den: i32, width: i32): u8[] {
  let x = 0;
  if num * 2 == den {
    while x < width {
      let s = __u8x16_load_view(samples, row + x / 2);
      line = __u8x16_with(line, x, __u8x16_swizzle(s, __u8x16_of(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7)));
      line = __u8x16_with(line, x + 16, __u8x16_swizzle(s, __u8x16_of(8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15)));
      x += 32;
    }
    return line;
  }
  if num == den {
    while x < width {
      line = __u8x16_with(line, x, __u8x16_load_view(samples, row + x));
      x += 16;
    }
    return line;
  }
  for i in 0..width {
    line = line.with(i, samples[row + i * num / den]);
  }
  line
}

// Writes 8 pixels of `channels` bytes to `out` from `to`. Their samples start
// at `ly`, `lcb` and `lcr`. With 3 channels, the 4 bytes after the pixels also
// change.
// The factors are those of the Independent JPEG Group code, with 16 fraction
// bits. The product of a sample and a factor has two parts, for the high and
// the low byte of the factor, so that each part is in 16 bits. The other
// constants round each result, and hold it above zero until the subtract that
// stops at zero.
@inline
function put_pixels(own out: u8[], to: i32, channels: i32, y: [u8], ly: i32, cb: [u8], lcb: i32, cr: [u8], lcr: i32): u8[] {
  let luma = __u8x16_widen_lo(__u8x16_load_view(y, ly));
  let b = __u8x16_widen_lo(__u8x16_load_view(cb, lcb));
  let r = __u8x16_widen_lo(__u8x16_load_view(cr, lcr));
  // 1.402 is 1 and 26345 / 65536. 1.772 is 1 and 50594 / 65536.
  let red = r + __u16x8_shr(r * __u16x8_splat(102) + __u16x8_shr(r * __u16x8_splat(233) + __u16x8_splat(128), 8) + __u16x8_splat(11), 8);
  let blue = b + __u16x8_shr(b * __u16x8_splat(197) + __u16x8_shr(b * __u16x8_splat(162), 8) + __u16x8_splat(175), 8);
  // 0.344 is 22554 / 65536. 0.714 is 1 less 18734 / 65536.
  let low = __u16x8_shr(r * __u16x8_splat(46) - b * __u16x8_splat(26) + __u16x8_splat(6912), 8);
  let green = __u16x8_shr(r * __u16x8_splat(73) - b * __u16x8_splat(88) + low + __u16x8_splat(22491), 8) - r + __u16x8_splat(256);
  let rg = __u16x8_narrow(__u16x8_sub_sat(luma + red, __u16x8_splat(179)), __u16x8_sub_sat(luma + green, __u16x8_splat(208)));
  let ba = __u16x8_narrow(__u16x8_sub_sat(luma + blue, __u16x8_splat(227)), __u16x8_splat(255));
  let first = __u8x16_or(
    __u8x16_swizzle(rg, __u8x16_of(0, 8, 128, 128, 1, 9, 128, 128, 2, 10, 128, 128, 3, 11, 128, 128)),
    __u8x16_swizzle(ba, __u8x16_of(128, 128, 0, 8, 128, 128, 1, 9, 128, 128, 2, 10, 128, 128, 3, 11)),
  );
  let second = __u8x16_or(
    __u8x16_swizzle(rg, __u8x16_of(4, 12, 128, 128, 5, 13, 128, 128, 6, 14, 128, 128, 7, 15, 128, 128)),
    __u8x16_swizzle(ba, __u8x16_of(128, 128, 4, 12, 128, 128, 5, 13, 128, 128, 6, 14, 128, 128, 7, 15)),
  );
  if channels == 4 {
    return __u8x16_with(__u8x16_with(out, to, first), to + 16, second);
  }
  let opaque = __u8x16_of(0, 1, 2, 4, 5, 6, 8, 9, 10, 12, 13, 14, 128, 128, 128, 128);
  __u8x16_with(__u8x16_with(out, to, __u8x16_swizzle(first, opaque)), to + 12, __u8x16_swizzle(second, opaque))
}

// Writes a row of `width` pixels of `channels` bytes to `out` from `to`.
function color_row(own out: u8[], to: i32, width: i32, channels: i32, y: [u8], ly: i32, cb: [u8], lcb: i32, cr: [u8], lcr: i32): u8[] {
  let x = 0;
  while x + 8 <= width && to + channels * x + 32 <= out.len() {
    out = put_pixels(out, to + channels * x, channels, y, ly + x, cb, lcb + x, cr, lcr + x);
    x += 8;
  }
  while x < width {
    let last = put_pixels(__alloc_u8(32), 0, channels, y, ly + x, cb, lcb + x, cr, lcr + x);
    let n = channels * (if width - x < 8 { width - x } else { 8 });
    for i in 0..n {
      out = out.with(to + channels * x + i, last[i]);
    }
    x += 8;
  }
  out
}

// Writes a row of `width` gray samples to `out` from `to`, with `channels`
// bytes for each pixel.
function gray_row(own out: u8[], to: i32, width: i32, channels: i32, samples: [u8], row: i32): u8[] {
  let x = 0;
  if channels == 1 {
    for i in 0..width {
      out = out.with(to + i, samples[row + i]);
    }
    return out;
  }
  let alpha = __u8x16_of(0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255);
  while x + 16 <= width {
    let s = __u8x16_load_view(samples, row + x);
    let at = to + 4 * x;
    out = __u8x16_with(out, at, __u8x16_or(alpha, __u8x16_swizzle(s, __u8x16_of(0, 0, 0, 128, 1, 1, 1, 128, 2, 2, 2, 128, 3, 3, 3, 128))));
    out = __u8x16_with(out, at + 16, __u8x16_or(alpha, __u8x16_swizzle(s, __u8x16_of(4, 4, 4, 128, 5, 5, 5, 128, 6, 6, 6, 128, 7, 7, 7, 128))));
    out = __u8x16_with(out, at + 32, __u8x16_or(alpha, __u8x16_swizzle(s, __u8x16_of(8, 8, 8, 128, 9, 9, 9, 128, 10, 10, 10, 128, 11, 11, 11, 128))));
    out = __u8x16_with(out, at + 48, __u8x16_or(alpha, __u8x16_swizzle(s, __u8x16_of(12, 12, 12, 128, 13, 13, 13, 128, 14, 14, 14, 128, 15, 15, 15, 128))));
    x += 16;
  }
  for i in x..width {
    let at = to + 4 * i;
    let g = samples[row + i];
    out = out.with(at, g).with(at + 1, g).with(at + 2, g).with(at + 3, 255u8);
  }
  out
}

// The offset in the planes of the row of `c` for the row `y` of the image.
function row_of(d: Decoder, c: Component, y: i32): i32 {
  c.at + y * c.v * c.size / (d.vmax * d.size) * c.stride
}

// The row `y` of the component `c` in `line`, with one sample for each
// pixel of the image.
function full_row(own line: u8[], d: Decoder, planes: [u8], c: Component, y: i32): u8[] {
  spread(line, planes, row_of(d, c, y), c.h * c.size, d.hmax * d.size, d.out_width())
}

// Writes `rows` rows of an image whose three components are red, green
// and blue. The Adobe segment of such a file has the transform 0.
function plain_rows(own out: u8[], d: Decoder, planes: [u8], channels: i32, first: i32, rows: i32): u8[] {
  let width = d.out_width();
  let (red, green, blue) = (__alloc_u8(width + ROW_SLACK), __alloc_u8(width + ROW_SLACK), __alloc_u8(width + ROW_SLACK));
  for y in 0..rows {
    red = full_row(red, d, planes, d.comps[0], y);
    green = full_row(green, d, planes, d.comps[1], y);
    blue = full_row(blue, d, planes, d.comps[2], y);
    let to = (first + y) * width * channels;
    for x in 0..width {
      let at = to + channels * x;
      out = out.with(at, red[x]).with(at + 1, green[x]).with(at + 2, blue[x]);
      if channels == 4 {
        out = out.with(at + 3, 255u8);
      }
    }
  }
  out
}

// The product of two levels, where 255 is 1.
function scaled(a: i32, b: i32): u8 {
  ((a * b + 127) / 255) as u8
}

// Writes a row of `width` pixels of four inks to `out` from `to`. `inks`
// has the cyan, the magenta and the yellow of each pixel, and `key` has
// the black. A decoder that is not `opaque` writes the four levels. An
// `opaque` decoder writes the red, the green and the blue: the level of
// an ink is the light that the ink lets through.
function ink_row(own out: u8[], to: i32, width: i32, opaque: bool, inks: [u8], key: [u8]): u8[] {
  for x in 0..width {
    let at = to + 4 * x;
    let k = key[x];
    if opaque {
      let light = k as i32;
      out = out.with(at, scaled(inks[3 * x] as i32, light)).with(at + 1, scaled(inks[3 * x + 1] as i32, light));
      out = out.with(at + 2, scaled(inks[3 * x + 2] as i32, light)).with(at + 3, 255u8);
    } else {
      out = out.with(at, inks[3 * x]).with(at + 1, inks[3 * x + 1]).with(at + 2, inks[3 * x + 2]).with(at + 3, k);
    }
  }
  out
}

// Writes `rows` rows of an image with four components. The components
// are cyan, magenta, yellow and black. With the Adobe transform 2, the
// first three are the YCbCr form of the complements of the three inks.
function ink_rows(own out: u8[], d: Decoder, planes: [u8], first: i32, rows: i32): u8[] {
  let width = d.out_width();
  let (l0, l1, l2, key) = (__alloc_u8(width + ROW_SLACK), __alloc_u8(width + ROW_SLACK), __alloc_u8(width + ROW_SLACK), __alloc_u8(width + ROW_SLACK));
  let inks = __alloc_u8(3 * width + ROW_SLACK);
  for y in 0..rows {
    l0 = full_row(l0, d, planes, d.comps[0], y);
    l1 = full_row(l1, d, planes, d.comps[1], y);
    l2 = full_row(l2, d, planes, d.comps[2], y);
    key = full_row(key, d, planes, d.comps[3], y);
    if d.adobe == 2 {
      inks = color_row(inks, 0, width, 3, l0, 0, l1, 0, l2, 0);
      for i in 0..3 * width {
        inks = inks.with(i, 255u8 - inks[i]);
      }
    } else {
      for x in 0..width {
        inks = inks.with(3 * x, l0[x]).with(3 * x + 1, l1[x]).with(3 * x + 2, l2[x]);
      }
    }
    out = ink_row(out, (first + y) * width * 4, width, d.opaque, inks, key);
  }
  out
}

// Writes `count` rows of the image to `out` from the row `first`. The first of
// them is the first row of `planes`. The image can end before the last one.
function put_rows(own out: u8[], d: Decoder, planes: [u8], channels: i32, first: i32, count: i32): u8[] {
  let width = d.out_width();
  let rows = if count < d.out_height() - first { count } else { d.out_height() - first };
  if d.comps.len() == 1 {
    for y in 0..rows {
      out = gray_row(out, (first + y) * width * channels, width, channels, planes, row_of(d, d.comps[0], y));
    }
    return out;
  }
  if d.comps.len() == 4 {
    return ink_rows(out, d, planes, first, rows);
  }
  if d.adobe == 0 {
    return plain_rows(out, d, planes, channels, first, rows);
  }
  let (c0, c1, c2) = (d.comps[0], d.comps[1], d.comps[2]);
  let full = d.hmax * d.size;
  let line0 = __alloc_u8(width + ROW_SLACK);
  let line1 = __alloc_u8(width + ROW_SLACK);
  let line2 = __alloc_u8(width + ROW_SLACK);
  let luma = c0.h * c0.size == full;
  let chroma = c1.h * c1.size == full && c2.h * c2.size == full;
  for y in 0..rows {
    let to = (first + y) * width * channels;
    let row0 = row_of(d, c0, y);
    let row1 = row_of(d, c1, y);
    let row2 = row_of(d, c2, y);
    if luma && chroma {
      out = color_row(out, to, width, channels, planes, row0, planes, row1, planes, row2);
      continue;
    }
    line1 = spread(line1, planes, row1, c1.h * c1.size, full, width);
    line2 = spread(line2, planes, row2, c2.h * c2.size, full, width);
    if luma {
      out = color_row(out, to, width, channels, planes, row0, line1, 0, line2, 0);
    } else {
      line0 = spread(line0, planes, row0, c0.h * c0.size, full, width);
      out = color_row(out, to, width, channels, line0, 0, line1, 0, line2, 0);
    }
  }
  out
}
```

## Encoding

`encode_rgb8` and `encode_rgba8` write a baseline JPEG file with three components: Y, Cb and Cr of JFIF. The quality of `Options` scales the quantization tables of Annex K of the standard. The scale is the scale of the Independent JPEG Group code. With `S420`, each chroma sample is the mean of a block of 2 by 2 pixels. With `S444`, each pixel has its own chroma samples.

The encoder makes the file in two passes. The first pass transforms and quantizes each block, and keeps the symbols of the blocks as tokens. It also counts how often each symbol comes.

Then the encoder makes the Huffman tables for these counts, by the method of Annex K.2. These tables give the shortest data. The second pass writes the codes of the tokens. The file is smaller than a file with the tables of Annex K.3, and the pixels are the same.

### `encoding options`

```fern
<<encoding options>>=
// The chroma samples of a JPEG file: one for each pixel (4:4:4), or one
// for each block of 2 by 2 pixels (4:2:0).
pub enum Subsampling { S444, S420 }

// The quality is from 1, the smallest file, to 100, the best image.
pub struct Options { quality: i32, subsampling: Subsampling }

// Quality 75 with 4:2:0 chroma.
pub function options(): Options {
  Options { quality: 75, subsampling: S420 }
}

pub enum EncodeError { InvalidDimensions, InvalidBufferLength }

pub function (e: EncodeError) message(): string {
  match e {
    InvalidDimensions => {
      return "jpeg: the width and the height must be from 1 to 65535";
    },
    InvalidBufferLength => {
      return "jpeg: the length of the pixels does not agree with the dimensions";
    }
  }
}

pub function (e: EncodeError) to_string(): string {
  e.message()
}

impl error.Error for EncodeError {}

impl cmp.Display for EncodeError {}
```

### `encoding`

The edges of the image repeat to fill the last blocks. The encoder ignores the alpha of RGBA pixels.

```fern
<<encoding>>=
// The baseline JPEG file of `pixels`, which have red, green and blue for
// each pixel.
pub function encode_rgb8(width: i32, height: i32, pixels: [u8], opts: Options): Result[u8[], EncodeError] {
  encode(width, height, pixels, opts, 3)
}

// The baseline JPEG file of `pixels`, which have red, green, blue and
// alpha for each pixel. The encoder ignores the alpha.
pub function encode_rgba8(width: i32, height: i32, pixels: [u8], opts: Options): Result[u8[], EncodeError] {
  encode(width, height, pixels, opts, 4)
}

function encode(width: i32, height: i32, pixels: [u8], opts: Options, bpp: i32): Result[u8[], EncodeError] {
  if width <= 0 || height <= 0 || width > 65535 || height > 65535 {
    return Err(InvalidDimensions);
  }
  if pixels.len() as i64 != width as i64 * (height as i64) * (bpp as i64) {
    return Err(InvalidBufferLength);
  }
  let quality = clamp_quality(opts.quality);
  let half = match opts.subsampling {
    S444 => false,
    S420 => true,
  };
  let lq = scaled_table(luma_table(), quality);
  let cq = scaled_table(chroma_table(), quality);
  let src = Source { pixels: pixels, width: width, height: height, bpp: bpp };
  let mcu = if half { 16 } else { 8 };
  let mcux = (width + mcu - 1) / mcu;
  let mcuy = (height + mcu - 1) / mcu;
  let (tokens, counts) = tokenize(planes(src, mcux, mcuy, half), mcux, mcuy, half, multipliers(lq), multipliers(cq));
  let tables: Table[] = [];
  for t in 0..4 {
    tables = tables.append(optimal_table(counts, t));
  }
  let out = headers(width, height, half, lq, cq, tables);
  out = scan_bytes(out, tokens, tables);
  Ok(out.append(255u8).append(217u8))
}

function clamp_quality(q: i32): i32 {
  if q < 1 {
    return 1;
  }
  if q > 100 {
    return 100;
  }
  q
}

// The pixels of the image, `bpp` bytes each.
struct Source { pixels: [u8], width: i32, height: i32, bpp: i32 }
```

### `quantization`

The AAN transform gives each coefficient times a scale factor. The multiplier of each coefficient removes the scale and divides by the quantizer, so the quantization is one multiplication.

The transform leaves its result turned: the coefficient of row `r` and column `c` is at `c * 8 + r`. The multipliers and the zigzag order of the encoder use the same places, so nothing has to turn the block back.

```fern
<<quantization>>=
// The quantization tables of Annex K of the JPEG standard, for quality 50,
// in natural order.
function luma_table(): i32[] {
  [16, 11, 10, 16, 24, 40, 51, 61, 12, 12, 14, 19, 26, 58, 60, 55, 14, 13, 16, 24, 40, 57, 69, 56, 14, 17, 22, 29, 51, 87, 80, 62, 18, 22, 37, 56, 68, 109, 103, 77, 24, 35, 55, 64, 81, 104, 113, 92, 49, 64, 78, 87, 103, 121, 120, 101, 72, 92, 95, 98, 112, 100, 103, 99]
}

function chroma_table(): i32[] {
  [17, 18, 24, 47, 99, 99, 99, 99, 18, 21, 26, 66, 99, 99, 99, 99, 24, 26, 56, 99, 99, 99, 99, 99, 47, 66, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99]
}

// The table `base` for `quality`, with the scale of the Independent JPEG
// Group: 5000 / quality below 50, and 200 - 2 * quality from 50.
function scaled_table(base: [i32], quality: i32): i32[] {
  let scale = if quality < 50 { 5000 / quality } else { 200 - quality * 2 };
  let out: i32[] = [];
  for v in base {
    let q = (v * scale + 50) / 100;
    if q < 1 {
      q = 1;
    } else if q > 255 {
      q = 255;
    }
    out = out.append(q);
  }
  out
}

// The scale factors of the AAN transform: cos(k pi / 16) * sqrt(2) for k
// from 1, and 1 for k = 0.
function aan_scale(): f64[] {
  [1.0, 1.387039845, 1.306562965, 1.175875602, 1.0, 0.785694958, 0.5411961, 0.275899379]
}

// The factor for each coefficient of the AAN transform that divides it by
// its quantizer and removes the scale of the transform.
function multipliers(q: [i32]): f32[] {
  let aan = aan_scale();
  let out = __alloc_f32(64);
  for r in 0..8 {
    for c in 0..8 {
      out = out.with(c * 8 + r, (1.0 / (q[r * 8 + c] as f64 * aan[r] * aan[c] * 8.0)) as f32);
    }
  }
  out
}

function at_most(v: i32, most: i32): i32 {
  if v > most {
    return most;
  }
  v
}
```

### `the samples`

The conversion uses the coefficients of JFIF in fixed point with 16 fraction bits. The Independent JPEG Group code does the same. One pass over the image makes the three planes, 8 pixels at a time.

```fern
<<the samples>>=
// The samples of the three components. Each row of a plane ends with PAD
// bytes, because the lane loads and stores run past the last sample.
struct Planes { y: u8[], cb: u8[], cr: u8[], y_stride: i32, c_stride: i32 }

const PAD: i32 = 16;

// The lane selectors that collect one channel of 8 pixels from two loads of 16
// bytes: 32 bytes for each of red, green and blue. The even pixels come first,
// then the odd pixels, so that the sum of the halves joins the pixel pairs.
function selectors(bpp: i32): u8[] {
  let out: u8[] = [];
  for channel in 0..3 {
    for load in 0..2 {
      for i in 0..16 {
        let pixel = if i < 4 { 2 * i } else { 2 * i - 7 };
        let at = pixel * bpp + channel;
        let from = load * second_load(bpp);
        // The first load gives the bytes that both loads have.
        let mine = i < 8 && at >= from && at < from + 16 && (load == 0 || at >= 16);
        out = out.append(if mine { (at - from) as u8 } else { 128u8 });
      }
    }
  }
  out
}

// The second load of 16 bytes ends with the last byte of the 8 pixels.
function second_load(bpp: i32): i32 {
  8 * bpp - 16
}

// The samples of one channel of 8 pixels, from their two loads and the two
// selectors of the channel.
@inline
function channel_of(first: u8x16, last: u8x16, sel: u8x16, sel_last: u8x16): u16x8 {
  __u8x16_widen_lo(__u8x16_or(__u8x16_swizzle(first, sel), __u8x16_swizzle(last, sel_last)))
}

@inline
function luma(r: u32x4, g: u32x4, b: u32x4): u32x4 {
  __u32x4_shr(r * __u32x4_splat(19595u32) + g * __u32x4_splat(38470u32) + b * __u32x4_splat(7471u32) + __u32x4_splat(32768u32), 16)
}

// The Cb samples from sums of 1 << (shift - 16) pixels. `round` keeps the sum
// above zero.
@inline
function blue_chroma(r: u32x4, g: u32x4, b: u32x4, round: u32x4, shift: i32): u32x4 {
  __u32x4_shr(__u32x4_shl(b, 15) + round - r * __u32x4_splat(11059u32) - g * __u32x4_splat(21709u32), shift)
}

@inline
function red_chroma(r: u32x4, g: u32x4, b: u32x4, round: u32x4, shift: i32): u32x4 {
  __u32x4_shr(__u32x4_shl(r, 15) + round - g * __u32x4_splat(27439u32) - b * __u32x4_splat(5329u32), shift)
}

// The bytes of two groups of samples, in the order of the pixels.
@inline
function in_order(even: u32x4, odd: u32x4): u8x16 {
  let bytes = __u16x8_narrow(__u32x4_narrow(even, odd), __u16x8_splat(0));
  __u8x16_swizzle(bytes, __u8x16_of(0, 4, 1, 5, 2, 6, 3, 7, 128, 128, 128, 128, 128, 128, 128, 128))
}

// Adds `groups` groups of 8 pixels to the planes, for one row of a 4:4:4
// image. The pixels start at byte `at`, and their samples at `to`.
function row_444(own p: Planes, px: [u8], at: i32, groups: i32, to: i32, bpp: i32, sel: [u8]): Planes {
  let (y, cb, cr) = (p.y, p.cb, p.cr);
  let second = second_load(bpp);
  let red = __u8x16_load_view(sel, 0);
  let red_last = __u8x16_load_view(sel, 16);
  let green = __u8x16_load_view(sel, 32);
  let green_last = __u8x16_load_view(sel, 48);
  let blue = __u8x16_load_view(sel, 64);
  let blue_last = __u8x16_load_view(sel, 80);
  let round = __u32x4_splat(8421375u32);
  for i in 0..groups {
    let from = at + i * 8 * bpp;
    let first = __u8x16_load_view(px, from);
    let last = __u8x16_load_view(px, from + second);
    let r = channel_of(first, last, red, red_last);
    let g = channel_of(first, last, green, green_last);
    let b = channel_of(first, last, blue, blue_last);
    let r0 = __u16x8_widen_lo(r);
    let r1 = __u16x8_widen_hi(r);
    let g0 = __u16x8_widen_lo(g);
    let g1 = __u16x8_widen_hi(g);
    let b0 = __u16x8_widen_lo(b);
    let b1 = __u16x8_widen_hi(b);
    y = __u8x16_with(y, to + i * 8, in_order(luma(r0, g0, b0), luma(r1, g1, b1)));
    cb = __u8x16_with(cb, to + i * 8, in_order(blue_chroma(r0, g0, b0, round, 16), blue_chroma(r1, g1, b1, round, 16)));
    cr = __u8x16_with(cr, to + i * 8, in_order(red_chroma(r0, g0, b0, round, 16), red_chroma(r1, g1, b1, round, 16)));
  }
  Planes { ...p, y: y, cb: cb, cr: cr }
}

// The same for two rows of a 4:2:0 image, whose pixels start at `at` and
// `below`. Each chroma sample is the mean of 2 by 2 pixels.
function rows_420(own p: Planes, px: [u8], at: i32, below: i32, groups: i32, to: i32, cto: i32, bpp: i32, sel: [u8]): Planes {
  let (y, cb, cr) = (p.y, p.cb, p.cr);
  let second = second_load(bpp);
  let under = to + p.y_stride;
  let red = __u8x16_load_view(sel, 0);
  let red_last = __u8x16_load_view(sel, 16);
  let green = __u8x16_load_view(sel, 32);
  let green_last = __u8x16_load_view(sel, 48);
  let blue = __u8x16_load_view(sel, 64);
  let blue_last = __u8x16_load_view(sel, 80);
  let round = __u32x4_splat(33685503u32);
  for i in 0..groups {
    let from = at + i * 8 * bpp;
    let first = __u8x16_load_view(px, from);
    let last = __u8x16_load_view(px, from + second);
    let r = channel_of(first, last, red, red_last);
    let g = channel_of(first, last, green, green_last);
    let b = channel_of(first, last, blue, blue_last);
    y = __u8x16_with(y, to + i * 8, in_order(
      luma(__u16x8_widen_lo(r), __u16x8_widen_lo(g), __u16x8_widen_lo(b)),
      luma(__u16x8_widen_hi(r), __u16x8_widen_hi(g), __u16x8_widen_hi(b)),
    ));
    let next = below + i * 8 * bpp;
    let first2 = __u8x16_load_view(px, next);
    let last2 = __u8x16_load_view(px, next + second);
    let r2 = channel_of(first2, last2, red, red_last);
    let g2 = channel_of(first2, last2, green, green_last);
    let b2 = channel_of(first2, last2, blue, blue_last);
    y = __u8x16_with(y, under + i * 8, in_order(
      luma(__u16x8_widen_lo(r2), __u16x8_widen_lo(g2), __u16x8_widen_lo(b2)),
      luma(__u16x8_widen_hi(r2), __u16x8_widen_hi(g2), __u16x8_widen_hi(b2)),
    ));
    let rs = r + r2;
    let gs = g + g2;
    let bs = b + b2;
    let r4 = __u16x8_widen_lo(rs) + __u16x8_widen_hi(rs);
    let g4 = __u16x8_widen_lo(gs) + __u16x8_widen_hi(gs);
    let b4 = __u16x8_widen_lo(bs) + __u16x8_widen_hi(bs);
    let zero = __u32x4_splat(0u32);
    let cbs = __u32x4_narrow(blue_chroma(r4, g4, b4, round, 18), zero);
    let crs = __u32x4_narrow(red_chroma(r4, g4, b4, round, 18), zero);
    cb = __u8x16_with(cb, cto + i * 4, __u16x8_narrow(cbs, cbs));
    cr = __u8x16_with(cr, cto + i * 4, __u16x8_narrow(crs, crs));
  }
  Planes { ...p, y: y, cb: cb, cr: cr }
}

// The pixels of row `y` from column `from` to column `to`. A pixel past the
// edge of the image repeats the last column. `out` gets them at `at`.
function edge(own out: u8[], at: i32, s: Source, y: i32, from: i32, to: i32): u8[] {
  for x in from..to {
    let pixel = (y * s.width + at_most(x, s.width - 1)) * s.bpp;
    for i in 0..s.bpp {
      out = out.with(at + (x - from) * s.bpp + i, s.pixels[pixel + i]);
    }
  }
  out
}

// The samples of the image, for `mcux` by `mcuy` units. A row past the edge of
// the image repeats the last row.
function planes(s: Source, mcux: i32, mcuy: i32, half: bool): Planes {
  let cw = mcux * 8;
  let w = if half { cw * 2 } else { cw };
  let h = if half { mcuy * 16 } else { mcuy * 8 };
  let ys = w + PAD;
  let cs = cw + PAD;
  let p = Planes { y: __alloc_u8(ys * h), cb: __alloc_u8(cs * mcuy * 8), cr: __alloc_u8(cs * mcuy * 8), y_stride: ys, c_stride: cs };
  let sel = selectors(s.bpp);
  let whole = s.width / 8;
  let rest = w / 8 - whole;
  let last = s.height - 1;
  let row = s.width * s.bpp;
  // The pixels of two rows from the last whole group of 8.
  let side = rest * 8 * s.bpp;
  let tail = __alloc_u8(side * 2);
  let y = 0;
  while y < h {
    let y0 = at_most(y, last);
    tail = edge(tail, 0, s, y0, whole * 8, w);
    if half {
      let y1 = at_most(y + 1, last);
      tail = edge(tail, side, s, y1, whole * 8, w);
      let cto = y / 2 * cs;
      p = rows_420(p, s.pixels, y0 * row, y1 * row, whole, y * ys, cto, s.bpp, sel);
      p = rows_420(p, tail, 0, side, rest, y * ys + whole * 8, cto + whole * 4, s.bpp, sel);
      y += 2;
    } else {
      p = row_444(p, s.pixels, y0 * row, whole, y * ys, s.bpp, sel);
      p = row_444(p, tail, 0, rest, y * ys + whole * 8, s.bpp, sel);
      y += 1;
    }
  }
  p
}
```

### `the tokens`

A token keeps a symbol and the extra bits of its value in one i32. The DC symbol is the count of bits of the difference from the DC value of the block before. An AC symbol is the count of zero coefficients before the value, then the count of bits of the value. The symbol 240 is a run of 16 zero coefficients, and 0 ends a block.

```fern
<<the tokens>>=
// The four Huffman tables: the DC and AC tables of Y, then of Cb and Cr.
const DC_LUMA: i32 = 0;

const AC_LUMA: i32 = 1;

const DC_CHROMA: i32 = 2;

const AC_CHROMA: i32 = 3;

// The symbols of each table, 256 for the symbols and one for the code
// point that Annex K keeps free, so that no code is all ones.
const SYMBOLS: i32 = 257;

// The tokens of the blocks so far, and the count of each symbol of each table.
struct Tokens { list: i32[], counts: i32[] }

// Each block of each component, in the order of the scan, as tokens. A
// token is the table << 28, the symbol << 16 and the extra bits of the
// value. The counts give how often each symbol of each table comes.
function tokenize(p: Planes, mcux: i32, mcuy: i32, half: bool, lq: [f32], cq: [f32]): (i32[], i32[]) {
  let zz = turned_zigzag();
  let places = places_of(zz);
  let out = Tokens { list: [], counts: __alloc_i32(4 * SYMBOLS) };
  let work = __alloc_u8(512);
  let py = 0;
  let pb = 0;
  let pr = 0;
  let blocks = if half { 4 } else { 1 };
  let unit = if half { 16 } else { 8 };
  for my in 0..mcuy {
    for mx in 0..mcux {
      let at = my * unit * p.y_stride + mx * unit;
      for k in 0..blocks {
        work = forward(work, p.y, at + k % 2 * 8 + k / 2 * 8 * p.y_stride, p.y_stride);
        let (w, mask) = quantize(work, lq);
        work = w;
        out = encode_block(out, work, mask, zz, places, py, DC_LUMA);
        py = coefficient(work, 0);
      }
      let cat = (my * p.c_stride + mx) * 8;
      work = forward(work, p.cb, cat, p.c_stride);
      let (w1, mask1) = quantize(work, cq);
      work = w1;
      out = encode_block(out, work, mask1, zz, places, pb, DC_CHROMA);
      pb = coefficient(work, 0);
      work = forward(work, p.cr, cat, p.c_stride);
      let (w2, mask2) = quantize(work, cq);
      work = w2;
      out = encode_block(out, work, mask2, zz, places, pr, DC_CHROMA);
      pr = coefficient(work, 0);
    }
  }
  (out.list, out.counts)
}

// The place of each coefficient in the zigzag order, for a turned block.
function turned_zigzag(): i32[] {
  let out: i32[] = [];
  for k in zigzag() {
    out = out.append(k % 8 * 8 + k / 8);
  }
  out
}

// The place in the zigzag order of each coefficient of a turned block.
function places_of(zz: [i32]): i32[] {
  let out = __alloc_i32(64);
  for i in 0..64 {
    out = out.with(zz[i], i);
  }
  out
}

// The f32 lanes of `v`, less 256. The bits of a small integer plus those of
// 2^23 are the value 2^23 plus the integer.
@inline
function centered(v: u32x4): f32x4 {
  __f32x4_from_bits(v + __u32x4_splat(1258291200u32)) - __f32x4_splat(8388864.0f32)
}

// The AAN forward transform of the block of `plane` at `at`: the columns, then
// the rows. The coefficients go to `work` from byte 256, as turned f32 values.
function forward(own work: u8[], plane: [u8], at: i32, stride: i32): u8[] {
  let d0 = __u8x16_widen_lo(__u8x16_load_view(plane, at));
  let d1 = __u8x16_widen_lo(__u8x16_load_view(plane, at + stride));
  let d2 = __u8x16_widen_lo(__u8x16_load_view(plane, at + 2 * stride));
  let d3 = __u8x16_widen_lo(__u8x16_load_view(plane, at + 3 * stride));
  let d4 = __u8x16_widen_lo(__u8x16_load_view(plane, at + 4 * stride));
  let d5 = __u8x16_widen_lo(__u8x16_load_view(plane, at + 5 * stride));
  let d6 = __u8x16_widen_lo(__u8x16_load_view(plane, at + 6 * stride));
  let d7 = __u8x16_widen_lo(__u8x16_load_view(plane, at + 7 * stride));
  // A sum of two samples has the level 256. A difference gets the same level,
  // which keeps it above zero.
  let level = __u16x8_splat(256);
  let s0 = d0 + d7;
  let s1 = d1 + d6;
  let s2 = d2 + d5;
  let s3 = d3 + d4;
  let t4 = d3 + level - d4;
  let t5 = d2 + level - d5;
  let t6 = d1 + level - d6;
  let t7 = d0 + level - d7;
  work = even(centered(__u16x8_widen_lo(s0)), centered(__u16x8_widen_lo(s1)), centered(__u16x8_widen_lo(s2)), centered(__u16x8_widen_lo(s3)), work, 0);
  work = even(centered(__u16x8_widen_hi(s0)), centered(__u16x8_widen_hi(s1)), centered(__u16x8_widen_hi(s2)), centered(__u16x8_widen_hi(s3)), work, 16);
  work = odd(centered(__u16x8_widen_lo(t4)), centered(__u16x8_widen_lo(t5)), centered(__u16x8_widen_lo(t6)), centered(__u16x8_widen_lo(t7)), work, 0);
  work = odd(centered(__u16x8_widen_hi(t4)), centered(__u16x8_widen_hi(t5)), centered(__u16x8_widen_hi(t6)), centered(__u16x8_widen_hi(t7)), work, 16);
  rows(rows(work, 0), 1)
}

// The second pass, for rows 0 to 3 or rows 4 to 7. The zips turn each group of
// 4 by 4 lanes, so that each lane holds one row.
function rows(own work: u8[], half: i32): u8[] {
  let o = half * 128;
  let a0 = __f32x4_load_bytes(work, o);
  let a1 = __f32x4_load_bytes(work, o + 32);
  let a2 = __f32x4_load_bytes(work, o + 64);
  let a3 = __f32x4_load_bytes(work, o + 96);
  let b0 = __f32x4_load_bytes(work, o + 16);
  let b1 = __f32x4_load_bytes(work, o + 48);
  let b2 = __f32x4_load_bytes(work, o + 80);
  let b3 = __f32x4_load_bytes(work, o + 112);
  let a02 = __f32x4_zip_lo(a0, a2);
  let a13 = __f32x4_zip_lo(a1, a3);
  let a46 = __f32x4_zip_hi(a0, a2);
  let a57 = __f32x4_zip_hi(a1, a3);
  let b02 = __f32x4_zip_lo(b0, b2);
  let b13 = __f32x4_zip_lo(b1, b3);
  let b46 = __f32x4_zip_hi(b0, b2);
  let b57 = __f32x4_zip_hi(b1, b3);
  let d0 = __f32x4_zip_lo(a02, a13);
  let d1 = __f32x4_zip_hi(a02, a13);
  let d2 = __f32x4_zip_lo(a46, a57);
  let d3 = __f32x4_zip_hi(a46, a57);
  let d4 = __f32x4_zip_lo(b02, b13);
  let d5 = __f32x4_zip_hi(b02, b13);
  let d6 = __f32x4_zip_lo(b46, b57);
  let d7 = __f32x4_zip_hi(b46, b57);
  let to = 256 + half * 16;
  work = even(d0 + d7, d1 + d6, d2 + d5, d3 + d4, work, to);
  odd(d3 - d4, d2 - d5, d1 - d6, d0 - d7, work, to)
}

// The coefficients 0, 2, 4 and 6 of four transforms, from the sums of the
// values 0 and 7, 1 and 6, 2 and 5, and 3 and 4. Coefficient `k` goes to byte
// at + 32 * k.
function even(s0: f32x4, s1: f32x4, s2: f32x4, s3: f32x4, own work: u8[], at: i32): u8[] {
  let e10 = s0 + s3;
  let e13 = s0 - s3;
  let e11 = s1 + s2;
  let e12 = s1 - s2;
  let z1 = (e12 + e13) * __f32x4_splat(0.707106781f32);
  work = __f32x4_with_bytes(work, at, e10 + e11);
  work = __f32x4_with_bytes(work, at + 64, e13 + z1);
  work = __f32x4_with_bytes(work, at + 128, e10 - e11);
  __f32x4_with_bytes(work, at + 192, e13 - z1)
}

// The coefficients 1, 3, 5 and 7, from the differences of the values 3 and 4,
// 2 and 5, 1 and 6, and 0 and 7.
function odd(t4: f32x4, t5: f32x4, t6: f32x4, t7: f32x4, own work: u8[], at: i32): u8[] {
  let o10 = t4 + t5;
  let o12 = t6 + t7;
  let z5 = (o10 - o12) * __f32x4_splat(0.382683433f32);
  let z2 = o10 * __f32x4_splat(0.5411961f32) + z5;
  let z4 = o12 * __f32x4_splat(1.306562965f32) + z5;
  let z3 = (t5 + t6) * __f32x4_splat(0.707106781f32);
  let z11 = t7 + z3;
  let z13 = t7 - z3;
  work = __f32x4_with_bytes(work, at + 32, z11 + z4);
  work = __f32x4_with_bytes(work, at + 96, z13 - z2);
  work = __f32x4_with_bytes(work, at + 160, z13 + z2);
  __f32x4_with_bytes(work, at + 224, z11 - z4)
}

// Four coefficients at `at` of `work` times `factor`, rounded, plus 32768. The
// low bits of the sum with 1.5 * 2^23 are the integer, also below zero.
@inline
function rounded(work: u8[], at: i32, factor: f32x4): u32x4 {
  let sum = __f32x4_load_bytes(work, at) * factor + __f32x4_splat(12582912.0f32);
  __f32x4_to_bits(sum) - __u32x4_splat(1262452736u32)
}

// Divides the coefficients at byte 256 of `work` by their quantizers. The results, plus
// 32768, take 16 bits each at the start of `work`. Bit k of the mask is set
// when coefficient k is not zero.
function quantize(own work: u8[], factors: [f32]): (u8[], u64) {
  let mask = 0u64;
  let zero = __u16x8_splat(32768);
  for row in 0..8 {
    let v = __u32x4_narrow(
      rounded(work, 256 + row * 32, __f32x4_load_view(factors, row * 8)),
      rounded(work, 272 + row * 32, __f32x4_load_view(factors, row * 8 + 4)),
    );
    work = __u16x8_with(work, row * 16, v);
    mask |= __u16x8_bitmask(__u16x8_ne(v, zero)) as u64 << (row * 8) as u64;
  }
  (work, mask)
}

// Coefficient `k` from the results of `quantize`.
@inline
function coefficient(work: [u8], k: i32): i32 {
  (work[2 * k] as i32 | work[2 * k + 1] as i32 << 8) - 32768
}

// The count of bits of the magnitude of `v`.
@inline
function magnitude(v: i32): i32 {
  let a = if v < 0 { -v } else { v };
  32 - __clz32(a as u32)
}

// Adds the token of `symbol` in `table` with the value `v` of `size` bits.
@inline
function add_token(own t: Tokens, table: i32, symbol: i32, v: i32, size: i32): Tokens {
  let bits = if v < 0 { v + (1 << size) - 1 } else { v };
  let at = table * SYMBOLS + symbol;
  Tokens { list: t.list.append(table << 28 | symbol << 16 | bits & 65535), counts: t.counts.with(at, t.counts[at] + 1) }
}

// Adds the tokens of the quantized block `work`. `pred` is the DC value of the
// block before it in the component.
function encode_block(own t: Tokens, work: [u8], mask: u64, zz: [i32], places: [i32], pred: i32, dc_table: i32): Tokens {
  let ac_table = dc_table + 1;
  let diff = coefficient(work, 0) - pred;
  let size = magnitude(diff);
  t = add_token(t, dc_table, size, diff, size);
  // The mask of the AC coefficients in the zigzag order.
  let natural = mask >> 1 << 1;
  let order = 0u64;
  while natural != 0u64 {
    order |= 1u64 << places[__ctz64(natural)] as u64;
    natural &= natural - 1u64;
  }
  let before = 0;
  while order != 0u64 {
    let i = __ctz64(order);
    order &= order - 1u64;
    let run = i - before - 1;
    before = i;
    while run > 15 {
      t = add_token(t, ac_table, 240, 0, 0);
      run -= 16;
    }
    let v = coefficient(work, zz[i]);
    let s = magnitude(v);
    t = add_token(t, ac_table, run << 4 | s, v, s);
  }
  if before < 63 {
    t = add_token(t, ac_table, 0, 0, 0);
  }
  t
}
```

### `optimal Huffman tables`

Annex K.2 joins the two least frequent symbols until one tree is left. The joined codes can be longer than the 16 bits that a JPEG table holds. Then the method moves codes to shorter lengths: two codes of the longest length and one shorter code at a time. The extra code point gets the longest code, so that no symbol has a code of only one bits.

```fern
<<optimal Huffman tables>>=
// A Huffman table: the count of codes of each length from 1 to 16, the
// symbols in the order of their codes, and the code and the length of
// each symbol.
struct Table { bits: i32[], values: i32[], codes: i32[], sizes: i32[] }

// The Huffman table for the counts of table `t`, with no code longer than
// 16 bits, by the method of Annex K.2.
function optimal_table(counts: [i32], t: i32): Table {
  let freq: i32[] = [];
  for i in 0..SYMBOLS - 1 {
    freq = freq.append(counts[t * SYMBOLS + i]);
  }
  freq = freq.append(1);
  let size: i32[] = [];
  let others: i32[] = [];
  for i in 0..SYMBOLS {
    size = size.append(0);
    others = others.append(-1);
  }
  while true {
    let c1 = least(freq, -1);
    let c2 = least(freq, c1);
    if c2 < 0 {
      break;
    }
    freq = freq.with(c1, freq[c1] + freq[c2]).with(c2, 0);
    size = size.with(c1, size[c1] + 1);
    while others[c1] >= 0 {
      c1 = others[c1];
      size = size.with(c1, size[c1] + 1);
    }
    others = others.with(c1, c2);
    size = size.with(c2, size[c2] + 1);
    while others[c2] >= 0 {
      c2 = others[c2];
      size = size.with(c2, size[c2] + 1);
    }
  }
  let bits: i32[] = [];
  for i in 0..33 {
    bits = bits.append(0);
  }
  for i in 0..SYMBOLS {
    if size[i] > 0 {
      bits = bits.with(size[i], bits[size[i]] + 1);
    }
  }
  let i = 32;
  while i > 16 {
    while bits[i] > 0 {
      let j = i - 2;
      while bits[j] == 0 {
        j -= 1;
      }
      bits = bits.with(i, bits[i] - 2);
      bits = bits.with(i - 1, bits[i - 1] + 1);
      bits = bits.with(j + 1, bits[j + 1] + 2);
      bits = bits.with(j, bits[j] - 1);
    }
    i -= 1;
  }
  // The longest code goes to the free code point, which no symbol uses.
  let longest = 16;
  while bits[longest] == 0 {
    longest -= 1;
  }
  bits = bits.with(longest, bits[longest] - 1);
  let values: i32[] = [];
  for len in 1..33 {
    for v in 0..SYMBOLS - 1 {
      if size[v] == len {
        values = values.append(v);
      }
    }
  }
  codes_of(bits, values)
}

// The index of the symbol with the smallest count that is not 0, other
// than `not`, with the last one of equal counts; or -1 when there is none.
function least(freq: [i32], not: i32): i32 {
  let best = -1;
  let v = 2147483647;
  for i in 0..freq.len() {
    if freq[i] > 0 && freq[i] <= v && i != not {
      v = freq[i];
      best = i;
    }
  }
  best
}

// The canonical codes of Annex C for the lengths `bits` and the symbols
// `values`.
function codes_of(bits: i32[], values: i32[]): Table {
  let codes = __alloc_i32(256);
  let sizes = __alloc_i32(256);
  let code = 0;
  let k = 0;
  for len in 1..17 {
    for i in 0..bits[len] {
      codes = codes.with(values[k], code);
      sizes = sizes.with(values[k], len);
      code += 1;
      k += 1;
    }
    code <<= 1;
  }
  Table { bits: bits.truncate(17), values: values, codes: codes, sizes: sizes }
}
```

### `the file`

```fern
<<the file>>=
function put_u16(own out: u8[], v: i32): u8[] {
  out.append((v >> 8) as u8).append((v & 255) as u8)
}

function marker(own out: u8[], m: i32, length: i32): u8[] {
  put_u16(out.append(255u8).append(m as u8), length)
}

// The markers before the data of the scan: the start of the image, the
// JFIF header, the quantization tables, the frame, the Huffman tables and
// the header of the scan.
function headers(width: i32, height: i32, half: bool, lq: [i32], cq: [i32], tables: [Table]): u8[] {
  let zz = zigzag();
  let out: u8[] = [255u8, 216u8];
  out = marker(out, 224, 16);
  for c in [74, 70, 73, 70, 0, 1, 1, 0, 0, 1, 0, 1, 0, 0] {
    out = out.append(c as u8);
  }
  out = marker(out, 219, 132);
  out = out.append(0u8);
  for k in 0..64 {
    out = out.append(lq[zz[k]] as u8);
  }
  out = out.append(1u8);
  for k in 0..64 {
    out = out.append(cq[zz[k]] as u8);
  }
  out = marker(out, 192, 17).append(8u8);
  out = put_u16(put_u16(out, height), width).append(3u8);
  let luma = if half { 34u8 } else { 17u8 };
  out = out.append(1u8).append(luma).append(0u8);
  out = out.append(2u8).append(17u8).append(1u8);
  out = out.append(3u8).append(17u8).append(1u8);
  let length = 2;
  for t in tables {
    length += 17 + t.values.len();
  }
  out = marker(out, 196, length);
  for t in 0..4 {
    out = out.append((t % 2 << 4 | t / 2) as u8);
    for len in 1..17 {
      out = out.append(tables[t].bits[len] as u8);
    }
    for v in tables[t].values {
      out = out.append(v as u8);
    }
  }
  out = marker(out, 218, 12).append(3u8);
  out = out.append(1u8).append(0u8).append(2u8).append(17u8).append(3u8).append(17u8);
  out.append(0u8).append(63u8).append(0u8)
}

// The entropy-coded data of the tokens: each code, then its extra bits.
// A byte 255 takes a 0 after it, and the last byte ends with one bits.
function scan_bytes(own out: u8[], tokens: [i32], tables: [Table]): u8[] {
  // For the table and the symbol of a token: the code << 10, the count of
  // extra bits << 5, and the count of bits of the code and the extra bits.
  let entries = __alloc_i32(1024);
  for t in 0..4 {
    for symbol in 0..256 {
      let extra = if t % 2 == 0 { symbol } else { symbol & 15 };
      if tables[t].sizes[symbol] > 0 {
        entries = entries.with(t * 256 + symbol, tables[t].codes[symbol] << 10 | extra << 5 | tables[t].sizes[symbol] + extra);
      }
    }
  }
  // The low `n` bits of `acc` wait for the output. The bits above them are
  // already written.
  let acc = 0u64;
  let n = 0;
  for tk in tokens {
    let entry = entries[tk >> 28 << 8 | tk >> 16 & 255];
    let extra = entry >> 5 & 31;
    let size = entry & 31;
    acc = acc << size as u64 | (entry >> 10 << extra | tk & (1 << extra) - 1) as u64;
    n += size;
    if n >= 32 {
      n -= 32;
      let word = (acc >> n as u64) as u32;
      if (~word - 16843009u32 & word & 2155905152u32) == 0u32 {
        out = out.append((word >> 24) as u8).append((word >> 16) as u8).append((word >> 8) as u8).append(word as u8);
      } else {
        out = put_stuffed(put_stuffed(put_stuffed(put_stuffed(out, word >> 24), word >> 16), word >> 8), word);
      }
    }
  }
  while n >= 8 {
    n -= 8;
    out = put_stuffed(out, (acc >> n as u64) as u32);
  }
  if n > 0 {
    out = put_stuffed(out, acc as u32 << (8 - n) as u32 | (1 << 8 - n) as u32 - 1u32);
  }
  out
}

// Adds the low byte of `v`, and a 0 after a byte 255.
function put_stuffed(own out: u8[], v: u32): u8[] {
  out = out.append(v as u8);
  if v as u8 == 255u8 {
    out = out.append(0u8);
  }
  out
}
```

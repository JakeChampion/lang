# JPEG images

This module decodes baseline and progressive JPEG images, and encodes baseline JPEG images.

## Model

`decode_image` reads the segments of a JPEG file: the quantization tables, the Huffman tables, the frame and each scan. A scan adds its part of the coefficients of each block: all of them in a baseline file, or one band and some bits of them in a progressive file.

The decoder multiplies the coefficients of a block by the quantization tables. The inverse discrete cosine transform then gives the 8 by 8 samples of the block. A block of a baseline file gets its samples immediately after its coefficients. The blocks of a progressive file get their samples after the last scan. The decoder then changes the YCbCr samples to RGB. A chroma component with fewer samples gives each pixel its nearest sample.

The transform and the conversion are the integer forms of the Independent JPEG Group code. The pixels of a valid file are the same as those of libjpeg-turbo with `JDCT_ISLOW` and without its fancy chroma filter.

`encode_rgb8` and `encode_rgba8` do these steps in the opposite order, for a baseline file. The section "Encoding" tells how.

## Contracts

The decoder accepts 8-bit Huffman-coded files with one or three components: baseline (SOF0), extended (SOF1) and progressive (SOF2), with any sampling factors and with restart intervals. It refuses lossless and arithmetic-coded files with `Unsupported`. It also refuses with `Unsupported` a frame with more pixels than the limit, before it allocates for the image. `decode_image_limit` takes the limit, and `decode_image` uses `MAX_PIXELS`, the most pixels that the buffers of an image can hold.

Data that ends early gives `Truncated`. A scan with corrupt data gives an image with wrong pixels in the blocks after the fault, not an error. A scan that uses a Huffman table that the file does not define is corrupt data in the same way. The pixels of `decode_image` are RGBA, and each alpha is 255.

`decode_pixels` gives the pixels with the channels of the file. A file with one component gives one gray byte for each pixel. A file with three components gives a red, a green and a blue byte for each pixel. The function has the limit, the errors and the colours of `decode_image_limit`.

The decoder does not turn the image. `orientation` gives the EXIF orientation of a file, a number from 1 to 8, and 1 is an upright image. A camera writes a different number when it holds the sensor on its side. A file with no EXIF segment, and a segment that the function cannot read, give 1.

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
// channels are red, green and blue.
pub struct Pixels { width: i32, height: i32, channels: i32, bytes: u8[] }

pub enum DecodeError { NotJpeg, Unsupported(string), Truncated, Corrupt(string) }

pub function (e: DecodeError) message(): string {
  match (e) {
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
  return e.message();
}

impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}
```

### `Huffman tables and bits`

```fern
<<Huffman tables and bits>>=
// The order of the coefficients of a block in the data: zigzag.
function zigzag(): i32[] {
  return [0, 1, 8, 16, 9, 2, 3, 10, 17, 24, 32, 25, 18, 11, 4, 5, 12, 19, 26, 33, 40, 48, 41, 34, 27, 20, 13, 6, 7, 14, 21, 28, 35, 42, 49, 56, 57, 50, 43, 36, 29, 22, 15, 23, 30, 37, 44, 51, 58, 59, 52, 45, 38, 31, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63];
}

// The count of the bits of an index of the prefix table of a Huffman
// table.
const PREFIX: i32 = 10;

// The bit of an entry of the prefix table that shows a value.
const VALUE: i32 = 8192;

// A Huffman table in canonical form. `offset` has, for each code length,
// the index of the first symbol of the length minus its first code.
// `limit` has, for each length, the first 16 bits of data that are above
// each code of the length.
//
// The prefix table has an entry for each PREFIX bits of data. The low 8
// bits of an entry are the symbol of the code at the start of the bits.
// The length of the code is above them. A zero entry continues the
// search at the next length. The low 4 bits of a symbol are the count of
// the bits of a value after the code. When the PREFIX bits have all of
// them, the entry has the bit VALUE, and the value from its bit 16.
struct Huffman { prefix: i32[], limit: i32[], offset: i32[], symbols: i32[], ok: boolean }

function no_table(): Huffman {
  return Huffman { prefix: [], limit: [], offset: [], symbols: [], ok: false };
}

// The entries of the codes of 8 bits at most, by the first 8 bits of the
// data. `counts` has the count of the codes of each length.
function short_codes(counts: [i32], symbols: [i32]): i32[] {
  let out = __alloc_i32(256);
  let code = 0;
  let k = 0;
  for len in 0..8 {
    let n = counts[len];
    let shift = 7 - len;
    for j in 0..n {
      let start = code + j << shift;
      if (start >= 256) {
        break;
      }
      let symbol = if (k + j < symbols.len()) { symbols[k + j] } else { 0 };
      for slot in start..start + (1 << shift) {
        out = out.with(slot, len + 1 << 8 | symbol);
      }
    }
    code = code + n << 1;
    k += n;
  }
  return out;
}

// The entry of the prefix table for the PREFIX bits `i` of data. `short`
// has the entries of the codes of 8 bits at most.
function prefix_entry(i: i32, short: [i32], maxcode: [i32], offset: [i32], symbols: [i32]): i32 {
  let entry = short[i >> PREFIX - 8];
  for len in 8..PREFIX {
    let code = i >> PREFIX - 1 - len;
    if (entry == 0 && code <= maxcode[len]) {
      let at = code + offset[len];
      entry = len + 1 << 8 | (if (at >= 0 && at < symbols.len()) { symbols[at] } else { 0 });
    }
  }
  let size = entry & 15;
  let rest = PREFIX - (entry >> 8);
  if (entry == 0 || size == 0 || size > rest) {
    return entry;
  }
  return extend(i >> rest - size & (1 << size) - 1, size) << 16 | VALUE | entry;
}

function huffman(counts: i32[], symbols: i32[]): Huffman {
  let maxcode: i32[] = [];
  let offset: i32[] = [];
  let code = 0;
  let k = 0;
  for len in 0..16 {
    let n = counts[len];
    offset = offset.append(k - code);
    code += n;
    k += n;
    maxcode = maxcode.append(if (n > 0) { code - 1 } else { -1 });
    code <<= 1;
  }
  let short = short_codes(counts, symbols);
  let prefix = __alloc_i32(1 << PREFIX);
  for i in 0..1 << PREFIX {
    prefix = prefix.with(i, prefix_entry(i, short, maxcode, offset, symbols));
  }
  let limit: i32[] = [];
  for len in 0..16 {
    limit = limit.append(maxcode[len] + 1 << 15 - len);
  }
  return Huffman { prefix: prefix, limit: limit, offset: offset, symbols: symbols, ok: true };
}

// A component of the frame: its sampling factors, its quantization table,
// and its size in blocks. `off` is the offset of its blocks, 64
// coefficients each, in the coefficients of the image. `at` is the offset
// of its samples in the samples of the image.
struct Component { id: i32, h: i32, v: i32, tq: i32, bw: i32, bh: i32, off: i32, at: i32 }

// The entropy-coded bits: the next byte at `pos`, and the bits not used yet
// in `buf`, the first of them at bit `cnt - 1`.
struct Bits { pos: i32, buf: i64, cnt: i32 }

struct Decoder {
  data: u8[],
  width: i32,
  height: i32,
  progressive: boolean,
  comps: Component[],
  quant: i32[][],
  dc_tables: Huffman[],
  ac_tables: Huffman[],
  restart: i32,
  hmax: i32,
  vmax: i32,
  mcux: i32,
  mcuy: i32,
  frame: boolean,
  max_pixels: i64,
}

function u16_at(b: [u8], at: i32): i32 {
  return b[at] as i32 << 8 | b[at + 1] as i32;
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
  while (cnt <= 48) {
    let byte = 0;
    if (pos < b.len()) {
      byte = b[pos] as i32;
      if (byte != 255) {
        pos += 1;
      } else if (pos + 1 >= b.len() || b[pos + 1] == 0u8) {
        pos += 2;
      } else {
        byte = 0;
      }
    }
    buf = buf << 8 | byte as i64;
    cnt += 8;
  }
  return Bits { pos: pos, buf: buf, cnt: cnt };
}

// `s` with at least SYMBOL_BITS bits.
@inline
function ready(b: [u8], own s: Bits): Bits {
  if (s.cnt >= SYMBOL_BITS) {
    return s;
  }
  return fill(b, s);
}

// The next `n` bits of `s`, at most 16, which stay in `s`.
@inline
function peek(s: Bits, n: i32): i32 {
  return (s.buf >> s.cnt - n) as i32 & (1 << n) - 1;
}

@inline
function skip(own s: Bits, n: i32): Bits {
  return Bits { ...s, cnt: s.cnt - n };
}

// Reads `n` bits of the data, as a number.
@inline
function bits(b: [u8], own s: Bits, n: i32): (Bits, i32) {
  let st = ready(b, s);
  let v = peek(st, n);
  return (skip(st, n), v);
}

// The value of `n` bits `v` that the data codes by its first bit.
function extend(v: i32, n: i32): i32 {
  if (n == 0) {
    return 0;
  }
  if (v < 1 << n - 1) {
    return v - (1 << n) + 1;
  }
  return v;
}

// Reads the next symbol. The bits that stay in `s` hold its value.
@inline
function decode(b: [u8], own s: Bits, t: Huffman): (Bits, i32) {
  if (!t.ok) {
    return (s, 0);
  }
  let st = ready(b, s);
  let entry = t.prefix[peek(st, PREFIX)];
  return symbol(st, t, entry);
}

// The symbol of the code at the start of the bits of `s`. `entry` is the
// entry of the prefix table of `t` for these bits.
@inline
function symbol(own s: Bits, t: Huffman, entry: i32): (Bits, i32) {
  if (entry != 0) {
    return (skip(s, entry >> 8 & 31), entry & 255);
  }
  return long_code(s, t);
}

// The symbol of a code of more than PREFIX bits.
function long_code(own s: Bits, t: Huffman): (Bits, i32) {
  let next = peek(s, 16);
  for len in PREFIX..16 {
    if (next < t.limit[len]) {
      let i = (next >> 15 - len) + t.offset[len];
      let symbol = if (i >= 0 && i < t.symbols.len()) { t.symbols[i] } else { 0 };
      return (skip(s, len + 1), symbol);
    }
  }
  return (skip(s, 16), 0);
}
```

### `segments`

```fern
<<segments>>=
// The most pixels that the four bytes of each pixel of an image can hold.
pub const MAX_PIXELS: i64 = 536870911i64;

// The image in the JPEG file `data`, or an error.
pub function decode_image(data: [u8]): Result[Image, DecodeError] {
  return decode_image_limit(data, MAX_PIXELS);
}

// The image in the JPEG file `data`, or an error for a frame of more than
// `max_pixels` pixels.
pub function decode_image_limit(data: [u8], max_pixels: i64): Result[Image, DecodeError] {
  let (d, samples) = decoded(data, max_pixels)?;
  if (d.comps.len() == 1) {
    return Ok(Image { width: d.width, height: d.height, pixels: gray_pixels(d, d.comps[0], samples) });
  }
  return Ok(Image { width: d.width, height: d.height, pixels: color_pixels(d, samples, 4) });
}

// The pixels of the JPEG file `data` with the channels of the file, or an
// error for a frame of more than `max_pixels` pixels. A file with one
// component gives one gray byte for each pixel. A file with three
// components gives a red, a green and a blue byte for each pixel.
pub function decode_pixels(data: [u8], max_pixels: i64): Result[Pixels, DecodeError] {
  let (d, samples) = decoded(data, max_pixels)?;
  if (d.comps.len() == 1) {
    return Ok(Pixels { width: d.width, height: d.height, channels: 1, bytes: gray_levels(d, d.comps[0], samples) });
  }
  return Ok(Pixels { width: d.width, height: d.height, channels: 3, bytes: color_pixels(d, samples, 3) });
}

// The frame of the JPEG file `data` and the samples of its components, or
// an error.
function decoded(data: [u8], max_pixels: i64): Result[(Decoder, u8[]), DecodeError] {
  let b = copy(data);
  if (!starts_jpeg(b)) {
    return Err(NotJpeg);
  }
  let d = Decoder { data: b, width: 0, height: 0, progressive: false, comps: [], quant: [[], [], [], []], dc_tables: [no_table(), no_table(), no_table(), no_table()], ac_tables: [no_table(), no_table(), no_table(), no_table()], restart: 0, hmax: 1, vmax: 1, mcux: 0, mcuy: 0, frame: false, max_pixels: max_pixels };
  let work = Work { coef: [], samples: [], scanned: 0 };
  let started = false;
  let at = next_marker(d.data, 2);
  while (at >= 0) {
    let marker = d.data[at + 1] as i32;
    let seg = at + 4;
    let end = segment_end(d.data, at)?;
    if (marker != 218) {
      d = segment(d, marker, seg, end)?;
      at = next_marker(d.data, end);
      continue;
    }
    if let Some(e) = scan_fault(d, seg, end) {
      return Err(e);
    }
    if (!started) {
      work = started_work(d);
      started = true;
    }
    let (next, after) = scanned(d, seg, work);
    work = next;
    at = next_marker(d.data, after);
  }
  if (!d.frame) {
    return Err(Corrupt("no frame"));
  }
  if (!started) {
    return Err(Corrupt("no scan"));
  }
  let samples = samples_of(d, work);
  return Ok((d, samples));
}

function copy(data: [u8]): u8[] {
  let b: u8[] = [];
  for x in data {
    b = b.append(x);
  }
  return b;
}

// The offset of the end of the segment whose marker is at `at`.
function segment_end(data: [u8], at: i32): Result[i32, DecodeError] {
  let end = at + 2 + u16_at(data, at + 2);
  if (end > data.len()) {
    return Err(Truncated);
  }
  if (end < at + 4) {
    return Err(Corrupt("a segment shorter than its length field"));
  }
  return Ok(end);
}

// The fault of the scan whose header is from `seg` to `end`, if it has
// one.
function scan_fault(d: Decoder, seg: i32, end: i32): Option[DecodeError] {
  if (!d.frame) {
    return Some(Corrupt("a scan before the frame"));
  }
  return scan_header_fault(d.data, seg, end);
}

function starts_jpeg(b: [u8]): boolean {
  return b.len() >= 4 && b[0] == 255u8 && b[1] == 216u8;
}

// A marker with no segment after it: SOI, TEM and the restart markers.
function standalone(marker: i32): boolean {
  return marker == 216 || marker == 1 || marker >= 208 && marker <= 215;
}

// The offset of the next marker from `at` that has a segment, or -1 at the
// end of the image.
function next_marker(b: [u8], at: i32): i32 {
  let p = at;
  while (p + 4 <= b.len()) {
    let marker = b[p + 1] as i32;
    if (b[p] != 255u8 || marker == 255) {
      p += 1;
    } else if (marker == 217) {
      return -1;
    } else if (standalone(marker)) {
      p += 2;
    } else {
      return p;
    }
  }
  return -1;
}

function exif16(data: [u8], at: i32, little: boolean): i32 {
  return if (little) { data[at] as i32 + data[at + 1] as i32 * 256 } else { data[at] as i32 * 256 + data[at + 1] as i32 };
}

function exif32(data: [u8], at: i32, little: boolean): i32 {
  return if (little) { exif16(data, at, true) + exif16(data, at + 2, true) * 65536 } else { exif16(data, at, false) * 65536 + exif16(data, at + 2, false) };
}

// The orientation in the TIFF data of an EXIF segment, or 1. The data is
// the bytes of `data` from `from` to `to`.
function tiff_orientation(data: [u8], from: i32, to: i32): i32 {
  if (to - from < 14) {
    return 1;
  }
  let little = data[from] == 73u8;
  let dir = exif32(data, from + 4, little);
  if (dir < 8 || dir > to - from - 2) {
    return 1;
  }
  let count = exif16(data, from + dir, little);
  for i in 0..count {
    let at = from + dir + 2 + i * 12;
    if (at + 12 > to) {
      return 1;
    }
    if (exif16(data, at, little) == 0x0112) {
      return exif16(data, at + 8, little);
    }
  }
  return 1;
}

// True when the segment at the index `at` of `data` is an EXIF segment.
function is_exif(data: [u8], at: i32): boolean {
  if (data[at + 1] != 225u8 || at + 10 > data.len()) {
    return false;
  }
  let name = [69u8, 120u8, 105u8, 102u8];
  for i in 0..4 {
    if (data[at + 4 + i] != name[i]) {
      return false;
    }
  }
  return true;
}

// The EXIF orientation of the JPEG file `data`: a number from 1 to 8. A
// file that has none gives 1, which is an upright picture.
pub function orientation(data: [u8]): i32 {
  let at = 2;
  while (at + 4 <= data.len() && data[at] == 255u8) {
    let end = at + 2 + exif16(data, at + 2, false);
    if (data[at + 1] == 218u8 || end < at + 4) {
      return 1;
    }
    if (is_exif(data, at)) {
      let value = tiff_orientation(data, at + 10, if (end < data.len()) { end } else { data.len() });
      return if (value >= 1 && value <= 8) { value } else { 1 };
    }
    at = end;
  }
  return 1;
}

// The frame markers that this module decodes: baseline, extended and
// progressive Huffman coding.
function huffman_frame(marker: i32): boolean {
  return marker == 192 || marker == 193 || marker == 194;
}

// The frame markers of lossless and arithmetic coding.
function other_frame(marker: i32): boolean {
  return marker == 195 || marker >= 197 && marker <= 207 && marker != 200 && marker != 204;
}

// The decoder after the segment of `marker` from `seg` to `end`.
function segment(own d: Decoder, marker: i32, seg: i32, end: i32): Result[Decoder, DecodeError] {
  if (marker == 219) {
    return quant_tables(d, seg, end);
  }
  if (marker == 196) {
    return Ok(huffman_tables(d, seg, end));
  }
  if (marker == 221) {
    if (end - seg < 2) {
      return Err(Truncated);
    }
    let restart = u16_at(d.data, seg);
    return Ok(Decoder { ...d, restart: restart });
  }
  if (huffman_frame(marker)) {
    return frame(d, seg, end, marker == 194);
  }
  if (other_frame(marker)) {
    return Err(Unsupported("lossless or arithmetic coding"));
  }
  return Ok(d);
}

function total_blocks(d: Decoder): i32 {
  let n = 0;
  for c in d.comps {
    n += c.bw * c.bh;
  }
  return n;
}

function quant_tables(own d: Decoder, seg: i32, end: i32): Result[Decoder, DecodeError] {
  let p = seg;
  let tables = d.quant;
  let zz = zigzag();
  while (p < end) {
    let pq = d.data[p] as i32 >> 4;
    let tq = d.data[p] as i32 & 3;
    p += 1;
    let width = if (pq == 0) { 1 } else { 2 };
    if (p + 64 * width > end) {
      return Err(Truncated);
    }
    let t: i32[] = [];
    for k in 0..64 {
      t = t.append(0);
    }
    for k in 0..64 {
      let v = 0;
      if (pq == 0) {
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
  return Ok(Decoder { ...d, quant: tables });
}

function huffman_tables(own d: Decoder, seg: i32, end: i32): Decoder {
  let p = seg;
  let dcs = d.dc_tables;
  let acs = d.ac_tables;
  while (p + 17 <= end) {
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
      if (p + i < end) {
        symbols = symbols.append(d.data[p + i] as i32);
      }
    }
    p += total;
    if (class == 0) {
      dcs = dcs.with(id, huffman(counts, symbols));
    } else {
      acs = acs.with(id, huffman(counts, symbols));
    }
  }
  return Decoder { ...d, dc_tables: dcs, ac_tables: acs };
}

function frame(own d: Decoder, seg: i32, end: i32, progressive: boolean): Result[Decoder, DecodeError] {
  let b = d.data;
  if (d.frame) {
    return Err(Corrupt("a second frame"));
  }
  if (end - seg < 6 || end - seg < 6 + 3 * (b[seg + 5] as i32)) {
    return Err(Truncated);
  }
  if (b[seg] != 8u8) {
    return Err(Unsupported("a precision other than 8 bits"));
  }
  let height = u16_at(b, seg + 1);
  let width = u16_at(b, seg + 3);
  let n = b[seg + 5] as i32;
  if (width <= 0 || height <= 0 || n != 1 && n != 3) {
    return Err(Unsupported("this size or count of components"));
  }
  let (hmax, vmax) = max_sampling(b, seg, n);
  let mcux = (width + 8 * hmax - 1) / (8 * hmax);
  let mcuy = (height + 8 * vmax - 1) / (8 * vmax);
  let Some(comps) = components(b, seg, n, mcux, mcuy) else {
    return Err(Corrupt("a sampling factor of 0"));
  };
  if (width as i64 * (height as i64) > min_i64(d.max_pixels, MAX_PIXELS) || coefficients(comps) > 2147483647i64) {
    return Err(Unsupported("an image of more pixels than the limit"));
  }
  return Ok(Decoder { ...d, width: width, height: height, progressive: progressive, comps: comps, hmax: hmax, vmax: vmax, mcux: mcux, mcuy: mcuy, frame: true });
}

// The count of the coefficients of all the blocks of `comps`, which can be
// more than an i32 holds.
function coefficients(comps: [Component]): i64 {
  let n = 0i64;
  for c in comps {
    n += c.bw as i64 * (c.bh as i64) * 64i64;
  }
  return n;
}

function min_i64(a: i64, b: i64): i64 {
  if (a < b) {
    return a;
  }
  return b;
}

// The largest horizontal and vertical sampling factors of the frame.
function max_sampling(b: [u8], seg: i32, n: i32): (i32, i32) {
  let hmax = 1;
  let vmax = 1;
  for i in 0..n {
    let f = b[seg + 7 + 3 * i] as i32;
    if (f >> 4 > hmax) {
      hmax = f >> 4;
    }
    if ((f & 15) > vmax) {
      vmax = f & 15;
    }
  }
  return (hmax, vmax);
}

// The components of the frame, with the offset of the blocks of each, or
// None when a sampling factor is 0.
function components(b: [u8], seg: i32, n: i32, mcux: i32, mcuy: i32): Option[Component[]] {
  let comps: Component[] = [];
  let off = 0;
  let at = 0;
  for i in 0..n {
    let c = seg + 6 + 3 * i;
    let h = b[c + 1] as i32 >> 4;
    let v = b[c + 1] as i32 & 15;
    if (h < 1 || v < 1) {
      return None;
    }
    let made = Component { id: b[c] as i32, h: h, v: v, tq: b[c + 2] as i32 & 3, bw: mcux * h, bh: mcuy * v, off: off, at: at };
    comps = comps.append(made);
    off += mcux * h * mcuy * v * 64;
    at += plane_bytes(made);
  }
  return Some(comps);
}
```

### `scans`

```fern
<<scans>>=
// The parameters of a scan: its components, by their index in the frame,
// with their DC and AC tables, the band of coefficients from ss to se, and
// the bit positions ah and al.
struct Scan { comps: i32[], td: i32[], ta: i32[], ss: i32, se: i32, ah: i32, al: i32 }

// What the scans of a file make. A progressive file has the coefficients
// of each block in `coef`, because a scan has only a part of them. Each
// other file has the samples of each block in `samples`. `scanned` has the
// bit `k` for the component `k` when a scan gave samples to it.
struct Work { coef: i32[], samples: u8[], scanned: i32 }

// The work of a file before its first scan.
function started_work(d: Decoder): Work {
  if (d.progressive) {
    return Work { coef: __alloc_i32(total_blocks(d) * 64), samples: [], scanned: 0 };
  }
  return Work { coef: [], samples: __alloc_u8(sample_bytes(d)), scanned: 0 };
}

// `w` after the scan whose header starts at `seg`, and the offset of the
// marker after the data of the scan.
function scanned(d: Decoder, seg: i32, own w: Work): (Work, i32) {
  let Work { coef, samples, scanned } = w;
  if (d.progressive) {
    let (next, after) = scan(d, seg, coef);
    return (Work { coef: next, samples: samples, scanned: scanned }, after);
  }
  let (sc, start) = scan_header(d, seg);
  let seen = scanned;
  for k in sc.comps {
    seen |= 1 << k;
  }
  let (next, after) = scan_samples(d, sc, start, samples);
  return (Work { coef: coef, samples: next, scanned: seen }, after);
}

// The samples of each component after the last scan.
function samples_of(d: Decoder, own w: Work): u8[] {
  if (d.progressive) {
    return transformed(d, w.coef);
  }
  let Work { coef, samples, scanned } = w;
  for k in 0..d.comps.len() {
    if ((scanned >> k & 1) == 0) {
      samples = no_scan(samples, d.comps[k]);
    }
  }
  return samples;
}

// `samples` with the level 128 in each sample of `c`, which is the level
// of a block with no coefficients.
function no_scan(own samples: u8[], c: Component): u8[] {
  for i in c.at..c.at + plane_bytes(c) {
    samples = samples.with(i, 128u8);
  }
  return samples;
}

// What a scan of a file that is not progressive needs of one of its
// components: the offset of its samples, the samples in a row, the count
// of its blocks in a unit across and down, and its tables.
struct Part { at: i32, w: i32, nx: i32, ny: i32, dct: Huffman, act: Huffman, quant: i32[] }

// The parts of the scan `sc`. A component with no quantization table has
// a table of ones. A scan of one component has one block in a unit.
function scan_parts(d: Decoder, sc: Scan): Part[] {
  let out: Part[] = [];
  let n = sc.comps.len();
  for k in 0..n {
    let c = d.comps[sc.comps[k]];
    let (nx, ny) = if (n > 1) { (c.h, c.v) } else { (1, 1) };
    out = out.append(Part { at: c.at, w: stride(c), nx: nx, ny: ny, dct: d.dc_tables[sc.td[k]], act: d.ac_tables[sc.ta[k]], quant: quant_of(d, c) });
  }
  return out;
}

// Decodes a scan of a file that is not progressive into `samples`. `sc`
// is the header of the scan, and its data starts at `start`. Each block
// has all its coefficients in the scan, so the transform of a block
// follows its coefficients at once. The result is the samples and the
// offset of the marker after the data of the scan.
function scan_samples(d: Decoder, sc: Scan, start: i32, own samples: u8[]): (u8[], i32) {
  let b = d.data;
  let st = Bits { pos: start, buf: 0i64, cnt: 0 };
  let zz = zigzag();
  let basis = basis_bytes();
  let parts = scan_parts(d, sc);
  let dc = __alloc_i32(parts.len());
  let blk = __alloc_i32(64);
  let tmp = __alloc_u8(256);
  let (units, across) = scan_units(d, sc);
  // The column and the row of the unit.
  let (ux, uy) = (0, 0);
  for u in 0..units {
    if (d.restart > 0 && u > 0 && u % d.restart == 0) {
      st = restart(b, st);
      dc = __alloc_i32(parts.len());
    }
    for k in 0..parts.len() {
      let p = parts[k];
      let first = p.at + uy * p.ny * 8 * p.w + ux * p.nx * 8;
      for i in 0..p.nx * p.ny {
        let at = if (i == 0) { first } else { first + i / p.nx * 8 * p.w + i % p.nx * 8 };
        let (s1, read, value, last) = baseline_block(b, st, p.dct, p.act, blk, dc[k], zz);
        st = s1;
        dc = dc.with(k, value);
        let (cleared, columns, next) = block_samples(read, last, p.quant, basis, tmp, samples, at, p.w, zz);
        blk = cleared;
        tmp = columns;
        samples = next;
      }
    }
    ux += 1;
    if (ux == across) {
      ux = 0;
      uy += 1;
    }
  }
  return (samples, data_end(b, st.pos));
}

// Reads the coefficients of one block of a file that is not progressive
// into `blk`, in the order of the transform. `blk` has only zeros after
// its first coefficient before the read. The result is the bits, the
// block and the DC value. The last result is the largest index in the
// zigzag order of a coefficient that the read set, or 0.
function baseline_block(b: [u8], own s: Bits, dct: Huffman, act: Huffman, own blk: i32[], pred: i32, zz: [i32]): (Bits, i32[], i32, i32) {
  let (s1, diff) = dc_change(b, s, dct);
  let st = s1;
  let dc = pred + diff;
  blk = blk.with(0, dc);
  if (!act.ok) {
    return (st, blk, dc, 0);
  }
  let k = 1;
  let last = 0;
  while (k <= 63) {
    st = ready(b, st);
    let entry = act.prefix[peek(st, PREFIX)];
    if ((entry & VALUE) != 0) {
      k += entry >> 4 & 15;
      st = skip(st, (entry >> 8 & 31) + (entry & 15));
      if (k <= 63) {
        blk = blk.with(zz[k], entry >> 16);
        last = k;
      }
      k += 1;
      continue;
    }
    let (s2, rs) = symbol(st, act, entry);
    let (s3, v) = bits(b, s2, rs & 15);
    st = s3;
    if ((rs & 15) == 0) {
      if (rs == 240) {
        k += 16;
        continue;
      }
      // An end-of-band run is not a code of such a file. Its bits go.
      let (s4, extra) = bits(b, st, rs >> 4);
      st = s4;
      break;
    }
    k += rs >> 4;
    if (k <= 63) {
      blk = blk.with(zz[k], extend(v, rs & 15));
      last = k;
    }
    k += 1;
  }
  return (st, blk, dc, last);
}

// Reads the change of the DC value of a block from the data.
@inline
function dc_change(b: [u8], own s: Bits, t: Huffman): (Bits, i32) {
  if (!t.ok) {
    return (s, 0);
  }
  let st = ready(b, s);
  let entry = t.prefix[peek(st, PREFIX)];
  if ((entry & VALUE) != 0 && (entry & 240) == 0) {
    return (skip(st, (entry >> 8 & 31) + (entry & 15)), entry >> 16);
  }
  let (s1, size) = symbol(st, t, entry);
  let (s2, v) = bits(b, s1, size);
  return (s2, extend(v, size));
}

// Writes the 64 samples of the block `blk` to `out` from `at`, with `w`
// samples in a row. `last` is the largest index in the zigzag order of a
// coefficient of the block that is not zero. The result is the block with
// zeros after its first coefficient, `tmp`, and the samples. A place
// outside `out` gets no samples.
function block_samples(own blk: i32[], last: i32, q: [i32], basis: [u8], own tmp: u8[], own out: u8[], at: i32, w: i32, zz: [i32]): (i32[], u8[], u8[]) {
  if (at < 0 || at + 7 * w + 16 > out.len()) {
    for i in 1..last + 1 {
      blk = blk.with(zz[i], 0);
    }
    return (blk, tmp, out);
  }
  if (last == 0) {
    let sample = __u8x16_splat(clamp255((blk[0] * q[0] + 4 >> 3) + 128));
    for y in 0..8 {
      out = __u8x16_with(out, at + y * w, sample);
    }
    return (blk, tmp, out);
  }
  let (columns, samples) = idct(blk, 0, q, basis, tmp, out, at, w);
  for i in 1..last + 1 {
    blk = blk.with(zz[i], 0);
  }
  return (blk, columns, samples);
}

// Decodes the scan of a progressive file whose header starts at `seg`
// into `coef`. It gives the coefficients and the offset of the marker
// after the data of the scan.
function scan(d: Decoder, seg: i32, own coef: i32[]): (i32[], i32) {
  let b = d.data;
  let (sc, start) = scan_header(d, seg);
  let st = Bits { pos: start, buf: 0i64, cnt: 0 };
  let zz = zigzag();
  let c = coef;
  let n = sc.comps.len();
  let dc = __alloc_i32(n);
  let eob = 0;
  let (units, ubw) = scan_units(d, sc);
  for u in 0..units {
    if (d.restart > 0 && u > 0 && u % d.restart == 0) {
      st = restart(b, st);
      dc = __alloc_i32(n);
      eob = 0;
    }
    for k in 0..n {
      let comp = d.comps[sc.comps[k]];
      let (bx, by, nx, ny) = (u % ubw, u / ubw, 1, 1);
      if (n > 1) {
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
  return (c, data_end(b, st.pos));
}

// The parameters of the scan whose header starts at `seg`, and the offset
// of its data.
// The fault of the scan header at `seg`, a segment that ends at `end`: a
// header longer than its segment, a table selector past the four tables of
// each class, or a spectral selection outside the 64 coefficients.
function scan_header_fault(b: [u8], seg: i32, end: i32): Option[DecodeError] {
  if (end - seg < 1) {
    return Some(Truncated);
  }
  let n = b[seg] as i32;
  if (end - seg < 1 + 2 * n + 3) {
    return Some(Truncated);
  }
  for i in 0..n {
    let tables = b[seg + 2 + 2 * i] as i32;
    if (tables >> 4 > 3 || (tables & 15) > 3) {
      return Some(Corrupt("a Huffman table selector past 3"));
    }
  }
  let ss = b[seg + 1 + 2 * n] as i32;
  let se = b[seg + 2 + 2 * n] as i32;
  if (ss > 63 || se > 63 || ss > se) {
    return Some(Corrupt("a spectral selection outside 0 to 63"));
  }
  return None;
}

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
      if (d.comps[k].id == id) {
        ids = ids.append(k);
        tds = tds.append(tables >> 4);
        tas = tas.append(tables & 15);
      }
    }
  }
  let p = seg + 1 + 2 * n;
  return (Scan { comps: ids, td: tds, ta: tas, ss: b[p] as i32, se: b[p + 1] as i32, ah: b[p + 2] as i32 >> 4, al: b[p + 2] as i32 & 15 }, p + 3);
}

// The units of a scan, and the width of a row of them in blocks. A scan of
// one component has its blocks in order, as far as the image reaches. A
// scan of more has interleaved MCUs, each with the h by v blocks of each
// component.
function scan_units(d: Decoder, sc: Scan): (i32, i32) {
  if (sc.comps.len() != 1) {
    return (d.mcux * d.mcuy, d.mcux);
  }
  let comp = d.comps[sc.comps[0]];
  let ubw = ((d.width * comp.h + d.hmax - 1) / d.hmax + 7) / 8;
  let ubh = ((d.height * comp.v + d.vmax - 1) / d.vmax + 7) / 8;
  return (ubw * ubh, ubw);
}

// The offset of the next marker from `at` that is not a restart marker:
// the end of the data of a scan.
function data_end(b: [u8], at: i32): i32 {
  let q = at;
  while (q + 1 < b.len() && !(b[q] == 255u8 && b[q + 1] != 0u8 && !(b[q + 1] >= 208u8 && b[q + 1] <= 215u8))) {
    q += 1;
  }
  return q;
}

// The bits after the next restart marker.
function restart(b: [u8], s: Bits): Bits {
  let q = s.pos;
  while (q + 1 < b.len() && !(b[q] == 255u8 && b[q + 1] >= 208u8 && b[q + 1] <= 215u8)) {
    q += 1;
  }
  return Bits { pos: q + 2, buf: 0i64, cnt: 0 };
}

// Decodes the part of the block at `base` that the scan holds, for the
// `k`th component of the scan. It gives the coefficients, the bits, the DC
// prediction and the end-of-band run.
function block(d: Decoder, sc: Scan, k: i32, base: i32, own coef: i32[], own s: Bits, pred: i32, eob: i32, zz: i32[]): (i32[], Bits, i32, i32) {
  let b = d.data;
  if (base < 0 || base + 64 > coef.len()) {
    return (coef, s, pred, eob);
  }
  let st = s;
  let c = coef;
  let dc = pred;
  let dct = d.dc_tables[sc.td[k]];
  let act = d.ac_tables[sc.ta[k]];
  if (sc.ss == 0) {
    if (sc.ah == 0) {
      let (s1, t) = decode(b, st, dct);
      let (s2, v) = bits(b, s1, t);
      st = s2;
      dc += extend(v, t);
      c = c.with(base, dc << sc.al);
    } else {
      let (s1, bit) = bits(b, st, 1);
      st = s1;
      if (bit != 0) {
        let old = c[base];
        c = c.with(base, old | 1 << sc.al);
      }
    }
    if (sc.se == 0) {
      return (c, st, dc, eob);
    }
  }
  let ss = sc.ss;
  if (ss == 0) {
    ss = 1;
  }
  if (sc.ah == 0) {
    let (s4, band) = ac_first(b, st, act, c, base, ss, sc.se, sc.al, eob, zz);
    return (band.coef, s4, dc, band.eobrun);
  }
  let (s5, band) = ac_refine(b, st, act, c, base, ss, sc.se, sc.al, eob, zz);
  return (band.coef, s5, dc, band.eobrun);
}

struct Band { coef: i32[], eobrun: i32 }

// The first bits of the AC coefficients from ss to se, at bit `al`.
function ac_first(b: [u8], own s: Bits, t: Huffman, own coef: i32[], base: i32, ss: i32, se: i32, al: i32, eobrun: i32, zz: i32[]): (Bits, Band) {
  if (eobrun > 0) {
    return (s, Band { coef: coef, eobrun: eobrun - 1 });
  }
  let st = s;
  let c = coef;
  let k = ss;
  let run = 0;
  while (k <= se) {
    let (s1, rs) = decode(b, st, t);
    st = s1;
    let r = rs >> 4;
    let n = rs & 15;
    if (n == 0) {
      if (r < 15) {
        run = (1 << r) - 1;
        if (r > 0) {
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
    if (k <= 63) {
      c = c.with(base + zz[k], extend(v, n) << al);
    }
    k += 1;
  }
  return (st, Band { coef: c, eobrun: run });
}

// Adds one bit at `al` to a coefficient that is not zero.
function refine(b: [u8], own s: Bits, own coef: i32[], at: i32, al: i32): (Bits, i32[]) {
  let (s1, bit) = bits(b, s, 1);
  let v = coef[at];
  if (bit != 0 && (v & 1 << al) == 0) {
    if (v >= 0) {
      return (s1, coef.with(at, v + (1 << al)));
    }
    return (s1, coef.with(at, v - (1 << al)));
  }
  return (s1, coef);
}

// The next bit of each AC coefficient from ss to se: a bit for each that is
// not zero yet, and the new coefficients of 1 or -1 at bit `al`.
function ac_refine(b: [u8], own s: Bits, t: Huffman, own coef: i32[], base: i32, ss: i32, se: i32, al: i32, eobrun: i32, zz: i32[]): (Bits, Band) {
  let st = s;
  let c = coef;
  let k = ss;
  let run = eobrun;
  if (run == 0) {
    while (k <= se) {
      let (s1, rs) = decode(b, st, t);
      st = s1;
      let r = rs >> 4;
      let n = rs & 15;
      let value = 0;
      if (n != 0) {
        let (s2, bit) = bits(b, st, 1);
        st = s2;
        value = 2 * bit - 1 << al;
      } else if (r != 15) {
        let (s3, extra) = bits(b, st, r);
        st = s3;
        run = (1 << r) + extra;
        break;
      }
      let (s4, c4, at) = advance(b, st, c, base, k, se, r, al, zz);
      st = s4;
      c = c4;
      k = at;
      if (value != 0 && k <= se) {
        c = c.with(base + zz[k], value);
      }
      k += 1;
    }
  }
  if (run > 0) {
    let (s5, c5, at) = advance(b, st, c, base, k, se, 64, al, zz);
    return (s5, Band { coef: c5, eobrun: run - 1 });
  }
  return (st, Band { coef: c, eobrun: run });
}

// Refines each coefficient from k that is not zero, and passes `r` zero
// coefficients. It stops at the zero coefficient after them, or after se.
// It gives the bits, the coefficients and the place where it stopped.
function advance(b: [u8], own s: Bits, own coef: i32[], base: i32, k0: i32, se: i32, r0: i32, al: i32, zz: i32[]): (Bits, i32[], i32) {
  let st = s;
  let c = coef;
  let k = k0;
  let r = r0;
  while (k <= se) {
    let at = base + zz[k];
    if (c[at] != 0) {
      let (s1, nc) = refine(b, st, c, at, al);
      st = s1;
      c = nc;
    } else if (r == 0) {
      return (st, c, k);
    } else {
      r -= 1;
    }
    k += 1;
  }
  return (st, c, k);
}
```

### `the pixels`

```fern
<<the pixels>>=
// The integer transform of the Independent JPEG Group code, with 13 fraction
// bits: the factors of the 8 samples for each frequency, in a row.
const BASIS: i32[] = [
  8192, 8192, 8192, 8192, 8192, 8192, 8192, 8192,
  11363, 9633, 6437, 2260, -2260, -6437, -9633, -11363,
  10703, 4433, -4433, -10703, -10703, -4433, 4433, 10703,
  9633, -2259, -11362, -6436, 6436, 11362, 2259, -9633,
  8192, -8192, -8192, 8192, 8192, -8192, -8192, 8192,
  6437, -11362, 2261, 9633, -9633, -2261, 11362, -6437,
  4433, -10704, 10704, -4433, -4433, 10704, -10704, 4433,
  2260, -6436, 9633, -11363, 11363, -9633, 6436, -2260,
];

// BASIS as the bytes that the lanes load.
function basis_bytes(): u8[] {
  let out = __alloc_u8(256);
  for i in 0..16 {
    out = __i32x4_with(out, 16 * i, __i32x4_of(BASIS[4 * i], BASIS[4 * i + 1], BASIS[4 * i + 2], BASIS[4 * i + 3]));
  }
  return out;
}

// The transform of the columns of the block at `base`, after dequantizing with
// `q`. `tmp` gets the 8 values of each column in a row, with 2 fraction bits.
// The second result is true when all the coefficients after the first are zero.
function idct_columns(coef: [i32], base: i32, q: [i32], basis: [u8], own tmp: u8[]): (u8[], boolean) {
  let flat = true;
  let block = coef[base:base + 64];
  for u in 0..8 {
    let first = block[u] * q[u];
    if ((block[u + 8] | block[u + 16] | block[u + 24] | block[u + 32] | block[u + 40] | block[u + 48] | block[u + 56]) == 0) {
      flat = flat && (u == 0 || first == 0);
      let s = __i32x4_splat(first << 2);
      tmp = __i32x4_with(__i32x4_with(tmp, u * 32, s), u * 32 + 16, s);
      continue;
    }
    flat = false;
    let s0 = __i32x4_splat(1024);
    let s1 = s0;
    for v in 0..8 {
      let k = v * 8 + u;
      let value = block[k];
      if (value != 0) {
        let c = __i32x4_splat(value * q[k]);
        s0 += c * __i32x4_load_view(basis, v * 32);
        s1 += c * __i32x4_load_view(basis, v * 32 + 16);
      }
    }
    tmp = __i32x4_with(__i32x4_with(tmp, u * 32, __i32x4_shr(s0, 11)), u * 32 + 16, __i32x4_shr(s1, 11));
  }
  return (tmp, flat);
}

// The transform of the four rows that start at byte `at` of `tmp`. It writes
// their samples to `out` from `to`, with `w` samples in a row.
function idct_rows(tmp: [u8], at: i32, own out: u8[], to: i32, w: i32): u8[] {
  let c2 = __i32x4_load_view(tmp, at + 64);
  let c6 = __i32x4_load_view(tmp, at + 192);
  let e = (c2 + c6) * __i32x4_splat(4433);
  let e2 = e - c6 * __i32x4_splat(15137);
  let e3 = e + c2 * __i32x4_splat(6270);
  // The bias rounds the result, and moves the samples from -128 up to 0.
  let c0 = __i32x4_load_view(tmp, at) + __i32x4_splat(4112);
  let c4 = __i32x4_load_view(tmp, at + 128);
  let e0 = __i32x4_shl(c0 + c4, 13);
  let e1 = __i32x4_shl(c0 - c4, 13);
  let c1 = __i32x4_load_view(tmp, at + 32);
  let c3 = __i32x4_load_view(tmp, at + 96);
  let c5 = __i32x4_load_view(tmp, at + 160);
  let c7 = __i32x4_load_view(tmp, at + 224);
  let z5 = (c7 + c3 + c5 + c1) * __i32x4_splat(9633);
  let z1 = (c7 + c1) * __i32x4_splat(7373);
  let z2 = (c5 + c3) * __i32x4_splat(20995);
  let z3 = z5 - (c7 + c3) * __i32x4_splat(16069);
  let z4 = z5 - (c5 + c1) * __i32x4_splat(3196);
  let o0 = c1 * __i32x4_splat(12299) - z1 + z4;
  let o1 = c3 * __i32x4_splat(25172) - z2 + z3;
  let o2 = c5 * __i32x4_splat(16819) - z2 + z4;
  let o3 = c7 * __i32x4_splat(2446) - z1 + z3;
  let a0 = e0 + e3;
  let a1 = e1 + e2;
  let a2 = e1 - e2;
  let a3 = e0 - e3;
  let rows = __u8x16_of(0, 4, 8, 12, 1, 5, 9, 13, 2, 6, 10, 14, 3, 7, 11, 15);
  let left = __i16x8_narrow_u(__i32x4_narrow(__i32x4_shr(a0 + o0, 18), __i32x4_shr(a1 + o1, 18)), __i32x4_narrow(__i32x4_shr(a2 + o2, 18), __i32x4_shr(a3 + o3, 18)));
  let right = __i16x8_narrow_u(__i32x4_narrow(__i32x4_shr(a3 - o3, 18), __i32x4_shr(a2 - o2, 18)), __i32x4_narrow(__i32x4_shr(a1 - o1, 18), __i32x4_shr(a0 - o0, 18)));
  return put_rows(out, to, w, __u8x16_swizzle(left, rows), __u8x16_swizzle(right, rows));
}

// Writes the four rows of `left` and `right` to `out` from `at`, `w` apart.
// Each write also puts 8 zero bytes after the row.
@inline
function put_rows(own out: u8[], at: i32, w: i32, left: u8x16, right: u8x16): u8[] {
  let step = __u8x16_splat(4);
  let l = __u8x16_of(0, 1, 2, 3, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128);
  let r = __u8x16_of(128, 128, 128, 128, 0, 1, 2, 3, 128, 128, 128, 128, 128, 128, 128, 128);
  for y in 0..4 {
    out = __u8x16_with(out, at + y * w, __u8x16_or(__u8x16_swizzle(left, l), __u8x16_swizzle(right, r)));
    l += step;
    r += step;
  }
  return out;
}

// The 64 samples of the block at `base`, written to `out` from `at`, with `w`
// samples in a row. `tmp` holds the transform of the columns. The 8 samples
// after each row of the block change, so the blocks of a row go from left
// to right, and `w` has 8 samples more than the blocks.
function idct(coef: [i32], base: i32, q: [i32], basis: [u8], own tmp: u8[], own out: u8[], at: i32, w: i32): (u8[], u8[]) {
  let (columns, flat) = idct_columns(coef, base, q, basis, tmp);
  tmp = columns;
  if (flat) {
    let sample = __u8x16_splat(clamp255((coef[base] * q[0] + 4 >> 3) + 128));
    for y in 0..8 {
      out = __u8x16_with(out, at + y * w, sample);
    }
    return (tmp, out);
  }
  out = idct_rows(tmp, 0, out, at, w);
  out = idct_rows(tmp, 16, out, at + 4 * w, w);
  return (tmp, out);
}

// The samples in a row of the plane of `c`.
@inline
function stride(c: Component): i32 {
  return c.bw * 8 + 8;
}

// The count of the bytes of the samples of `c`: its size in blocks times
// 8, with 8 more samples after each row and 8 after the last.
function plane_bytes(c: Component): i32 {
  return stride(c) * c.bh * 8 + 8;
}

// The count of the bytes of the samples of each component of `d`.
function sample_bytes(d: Decoder): i32 {
  let n = 0;
  for c in d.comps {
    n += plane_bytes(c);
  }
  return n;
}

// The quantization table of `c`, or a table of ones when the file has no
// such table.
function quant_of(d: Decoder, c: Component): i32[] {
  let q = d.quant[c.tq];
  if (q.len() >= 64) {
    return q;
  }
  let ones: i32[] = [];
  for i in 0..64 {
    ones = ones.append(1);
  }
  return ones;
}

// The samples of each component of a progressive file from the
// coefficients `coef` of its blocks.
function transformed(d: Decoder, coef: [i32]): u8[] {
  let basis = basis_bytes();
  let out = __alloc_u8(sample_bytes(d));
  let tmp = __alloc_u8(256);
  for c in d.comps {
    let q = quant_of(d, c);
    let w = stride(c);
    for by in 0..c.bh {
      for bx in 0..c.bw {
        let (columns, samples) = idct(coef, c.off + (by * c.bw + bx) * 64, q, basis, tmp, out, c.at + by * 8 * w + bx * 8, w);
        tmp = columns;
        out = samples;
      }
    }
  }
  return out;
}

function clamp255(v: i32): u8 {
  if (v < 0) {
    return 0u8;
  }
  if (v > 255) {
    return 255u8;
  }
  return v as u8;
}

// One row of the image from the samples of `c` that start at `row`: each pixel
// gets its nearest sample. `line` has room for 32 samples after the row.
function spread(own line: u8[], samples: [u8], row: i32, c: Component, d: Decoder): u8[] {
  if (c.h * 2 == d.hmax) {
    let x = 0;
    while (x < d.width) {
      let s = __u8x16_load_view(samples, row + x / 2);
      line = __u8x16_with(line, x, __u8x16_swizzle(s, __u8x16_of(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7)));
      line = __u8x16_with(line, x + 16, __u8x16_swizzle(s, __u8x16_of(8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15)));
      x += 32;
    }
    return line;
  }
  for x in 0..d.width {
    line = line.with(x, samples[row + x * c.h / d.hmax]);
  }
  return line;
}

// The 8 reds and then the 8 greens of 8 pixels whose samples start at
// `ly`, `lcb` and `lcr`.
// The factors have 16 fraction bits, as in the Independent JPEG Group code.
// Each sum has a bias of 256 that keeps it above zero, and the subtract that
// stops at zero removes it.
@inline
function red_green(y: [u8], ly: i32, cb: [u8], lcb: i32, cr: [u8], lcr: i32): u8x16 {
  let bias = __u16x8_splat(256);
  let luma = __u8x16_widen_lo(__u8x16_load_view(y, ly));
  let b = __u8x16_widen_lo(__u8x16_load_view(cb, lcb));
  let r = __u8x16_widen_lo(__u8x16_load_view(cr, lcr));
  let b0 = __u16x8_widen_lo(b);
  let b1 = __u16x8_widen_hi(b);
  let r0 = __u16x8_widen_lo(r);
  let r1 = __u16x8_widen_hi(r);
  // 256.5 less 128 times the factor, with 16 fraction bits.
  let red_base = __u32x4_splat(16809984u32 - 128u32 * 91881u32);
  let green_base = __u32x4_splat(16809984u32 + 128u32 * 69356u32);
  let red_factor = __u32x4_splat(91881u32);
  let green_cb = __u32x4_splat(22554u32);
  let green_cr = __u32x4_splat(46802u32);
  let reds = __u32x4_narrow(__u32x4_shr(red_base + r0 * red_factor, 16), __u32x4_shr(red_base + r1 * red_factor, 16));
  let greens = __u32x4_narrow(__u32x4_shr(green_base - b0 * green_cb - r0 * green_cr, 16), __u32x4_shr(green_base - b1 * green_cb - r1 * green_cr, 16));
  return __u16x8_narrow(__u16x8_sub_sat(luma + reds, bias), __u16x8_sub_sat(luma + greens, bias));
}

// The 8 blues of 8 pixels whose samples start at `ly` and `lcb`, and
// then 8 bytes of 255.
@inline
function blue_alpha(y: [u8], ly: i32, cb: [u8], lcb: i32): u8x16 {
  let luma = __u8x16_widen_lo(__u8x16_load_view(y, ly));
  let b = __u8x16_widen_lo(__u8x16_load_view(cb, lcb));
  let blue_base = __u32x4_splat(16809984u32 - 128u32 * 116130u32);
  let blue_factor = __u32x4_splat(116130u32);
  let blues = __u32x4_narrow(__u32x4_shr(blue_base + __u16x8_widen_lo(b) * blue_factor, 16), __u32x4_shr(blue_base + __u16x8_widen_hi(b) * blue_factor, 16));
  return __u16x8_narrow(__u16x8_sub_sat(luma + blues, __u16x8_splat(256)), __u16x8_splat(255));
}

// Writes the 32 RGBA bytes of 8 pixels to `out` from `to`. Their samples start
// at `ly`, `lcb` and `lcr`.
@inline
function rgba(own out: u8[], to: i32, y: [u8], ly: i32, cb: [u8], lcb: i32, cr: [u8], lcr: i32): u8[] {
  let rg = red_green(y, ly, cb, lcb, cr, lcr);
  let ba = blue_alpha(y, ly, cb, lcb);
  let first = __u8x16_or(
    __u8x16_swizzle(rg, __u8x16_of(0, 8, 128, 128, 1, 9, 128, 128, 2, 10, 128, 128, 3, 11, 128, 128)),
    __u8x16_swizzle(ba, __u8x16_of(128, 128, 0, 8, 128, 128, 1, 9, 128, 128, 2, 10, 128, 128, 3, 11)),
  );
  let second = __u8x16_or(
    __u8x16_swizzle(rg, __u8x16_of(4, 12, 128, 128, 5, 13, 128, 128, 6, 14, 128, 128, 7, 15, 128, 128)),
    __u8x16_swizzle(ba, __u8x16_of(128, 128, 4, 12, 128, 128, 5, 13, 128, 128, 6, 14, 128, 128, 7, 15)),
  );
  return __u8x16_with(__u8x16_with(out, to, first), to + 16, second);
}

// Writes the 24 RGB bytes of 8 pixels to `out` from `to`, and 8 zero
// bytes after them. Their samples start at `ly`, `lcb` and `lcr`.
@inline
function rgb(own out: u8[], to: i32, y: [u8], ly: i32, cb: [u8], lcb: i32, cr: [u8], lcr: i32): u8[] {
  let rg = red_green(y, ly, cb, lcb, cr, lcr);
  let ba = blue_alpha(y, ly, cb, lcb);
  let first = __u8x16_or(
    __u8x16_swizzle(rg, __u8x16_of(0, 8, 128, 1, 9, 128, 2, 10, 128, 3, 11, 128, 4, 12, 128, 5)),
    __u8x16_swizzle(ba, __u8x16_of(128, 128, 0, 128, 128, 1, 128, 128, 2, 128, 128, 3, 128, 128, 4, 128)),
  );
  let second = __u8x16_or(
    __u8x16_swizzle(rg, __u8x16_of(13, 128, 6, 14, 128, 7, 15, 128, 128, 128, 128, 128, 128, 128, 128, 128)),
    __u8x16_swizzle(ba, __u8x16_of(128, 5, 128, 128, 6, 128, 128, 7, 128, 128, 128, 128, 128, 128, 128, 128)),
  );
  return __u8x16_with(__u8x16_with(out, to, first), to + 16, second);
}

// Writes the 64 RGBA bytes of 16 gray pixels to `out` from `to`. Their
// samples start at `at`.
@inline
function gray_rgba(own out: u8[], to: i32, samples: [u8], at: i32): u8[] {
  let s = __u8x16_load_view(samples, at);
  let opaque = __u8x16_of(0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255);
  out = __u8x16_with(out, to, __u8x16_or(__u8x16_swizzle(s, __u8x16_of(0, 0, 0, 128, 1, 1, 1, 128, 2, 2, 2, 128, 3, 3, 3, 128)), opaque));
  out = __u8x16_with(out, to + 16, __u8x16_or(__u8x16_swizzle(s, __u8x16_of(4, 4, 4, 128, 5, 5, 5, 128, 6, 6, 6, 128, 7, 7, 7, 128)), opaque));
  out = __u8x16_with(out, to + 32, __u8x16_or(__u8x16_swizzle(s, __u8x16_of(8, 8, 8, 128, 9, 9, 9, 128, 10, 10, 10, 128, 11, 11, 11, 128)), opaque));
  return __u8x16_with(out, to + 48, __u8x16_or(__u8x16_swizzle(s, __u8x16_of(12, 12, 12, 128, 13, 13, 13, 128, 14, 14, 14, 128, 15, 15, 15, 128)), opaque));
}

// One byte for each pixel of a frame with the one component `c`, which
// has a sample for each pixel.
function gray_levels(d: Decoder, c: Component, samples: [u8]): u8[] {
  let out = __alloc_u8(d.width * d.height);
  let w = stride(c);
  for y in 0..d.height {
    let (from, to) = (c.at + y * w, y * d.width);
    for x in 0..d.width {
      out = out.with(to + x, samples[from + x]);
    }
  }
  return out;
}

// The RGBA bytes of a frame with the one component `c`, which has a
// sample for each pixel.
function gray_pixels(d: Decoder, c: Component, samples: [u8]): u8[] {
  let out = __alloc_u8(d.width * d.height * 4);
  let w = stride(c);
  for y in 0..d.height {
    let x = 0;
    while (x + 16 <= d.width) {
      out = gray_rgba(out, 4 * (y * d.width + x), samples, c.at + y * w + x);
      x += 16;
    }
    while (x < d.width) {
      let g = samples[c.at + y * w + x];
      let at = 4 * (y * d.width + x);
      out = out.with(at, g).with(at + 1, g).with(at + 2, g).with(at + 3, 255u8);
      x += 1;
    }
  }
  return out;
}

// Writes a row of `width` pixels of `n` bytes to `out` from `to`: 3 bytes
// are red, green and blue, and 4 bytes have an alpha of 255 also.
function color_row(own out: u8[], to: i32, width: i32, n: i32, y: [u8], ly: i32, cb: [u8], lcb: i32, cr: [u8], lcr: i32): u8[] {
  let x = 0;
  if (n == 4) {
    while (x + 8 <= width) {
      out = rgba(out, to + 4 * x, y, ly + x, cb, lcb + x, cr, lcr + x);
      x += 8;
    }
  } else {
    while (x + 8 <= width && to + 3 * x + 32 <= out.len()) {
      out = rgb(out, to + 3 * x, y, ly + x, cb, lcb + x, cr, lcr + x);
      x += 8;
    }
  }
  while (x < width) {
    let last = rgba(__alloc_u8(32), 0, y, ly + x, cb, lcb + x, cr, lcr + x);
    let i = 0;
    while (i < 8 && x < width) {
      for k in 0..n {
        out = out.with(to + n * x + k, last[4 * i + k]);
      }
      i += 1;
      x += 1;
    }
  }
  return out;
}

// The pixels of a frame with three components from the samples `samples`
// of the components, with `n` bytes for each pixel.
function color_pixels(d: Decoder, samples: [u8], n: i32): u8[] {
  let out = __alloc_u8(d.width * d.height * n);
  let (c0, c1, c2) = (d.comps[0], d.comps[1], d.comps[2]);
  let full = c0.h == d.hmax;
  let line0 = __alloc_u8(d.width + 32);
  let line1 = __alloc_u8(d.width + 32);
  let line2 = __alloc_u8(d.width + 32);
  let shared = c1.h == d.hmax && c2.h == d.hmax;
  for y in 0..d.height {
    let row0 = c0.at + y * c0.v / d.vmax * stride(c0);
    let row1 = c1.at + y * c1.v / d.vmax * stride(c1);
    let row2 = c2.at + y * c2.v / d.vmax * stride(c2);
    let to = n * y * d.width;
    if (full && shared) {
      out = color_row(out, to, d.width, n, samples, row0, samples, row1, samples, row2);
      continue;
    }
    line1 = spread(line1, samples, row1, c1, d);
    line2 = spread(line2, samples, row2, c2, d);
    if (full) {
      out = color_row(out, to, d.width, n, samples, row0, line1, 0, line2, 0);
    } else {
      line0 = spread(line0, samples, row0, c0, d);
      out = color_row(out, to, d.width, n, line0, 0, line1, 0, line2, 0);
    }
  }
  return out;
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
  return Options { quality: 75, subsampling: S420 };
}

pub enum EncodeError { InvalidDimensions, InvalidBufferLength }

pub function (e: EncodeError) message(): string {
  match (e) {
    InvalidDimensions => {
      return "jpeg: the width and the height must be from 1 to 65535";
    },
    InvalidBufferLength => {
      return "jpeg: the length of the pixels does not agree with the dimensions";
    }
  }
}

pub function (e: EncodeError) to_string(): string {
  return e.message();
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
  return encode(width, height, pixels, opts, 3);
}

// The baseline JPEG file of `pixels`, which have red, green, blue and
// alpha for each pixel. The encoder ignores the alpha.
pub function encode_rgba8(width: i32, height: i32, pixels: [u8], opts: Options): Result[u8[], EncodeError] {
  return encode(width, height, pixels, opts, 4);
}

function encode(width: i32, height: i32, pixels: [u8], opts: Options, bpp: i32): Result[u8[], EncodeError] {
  if (width <= 0 || height <= 0 || width > 65535 || height > 65535) {
    return Err(InvalidDimensions);
  }
  if (pixels.len() as i64 != width as i64 * (height as i64) * (bpp as i64)) {
    return Err(InvalidBufferLength);
  }
  let quality = clamp_quality(opts.quality);
  let half = match (opts.subsampling) {
    S444 => false,
    S420 => true,
  };
  let lq = scaled_table(luma_table(), quality);
  let cq = scaled_table(chroma_table(), quality);
  let src = Source { pixels: pixels, width: width, height: height, bpp: bpp };
  let mcu = if (half) { 16 } else { 8 };
  let mcux = (width + mcu - 1) / mcu;
  let mcuy = (height + mcu - 1) / mcu;
  let (tokens, counts) = tokenize(planes(src, mcux, mcuy, half), mcux, mcuy, half, multipliers(lq), multipliers(cq));
  let tables: Table[] = [];
  for t in 0..4 {
    tables = tables.append(optimal_table(counts, t));
  }
  let out = headers(width, height, half, lq, cq, tables);
  out = scan_bytes(out, tokens, tables);
  return Ok(out.append(255u8).append(217u8));
}

function clamp_quality(q: i32): i32 {
  if (q < 1) {
    return 1;
  }
  if (q > 100) {
    return 100;
  }
  return q;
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
  return [16, 11, 10, 16, 24, 40, 51, 61, 12, 12, 14, 19, 26, 58, 60, 55, 14, 13, 16, 24, 40, 57, 69, 56, 14, 17, 22, 29, 51, 87, 80, 62, 18, 22, 37, 56, 68, 109, 103, 77, 24, 35, 55, 64, 81, 104, 113, 92, 49, 64, 78, 87, 103, 121, 120, 101, 72, 92, 95, 98, 112, 100, 103, 99];
}

function chroma_table(): i32[] {
  return [17, 18, 24, 47, 99, 99, 99, 99, 18, 21, 26, 66, 99, 99, 99, 99, 24, 26, 56, 99, 99, 99, 99, 99, 47, 66, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99, 99];
}

// The table `base` for `quality`, with the scale of the Independent JPEG
// Group: 5000 / quality below 50, and 200 - 2 * quality from 50.
function scaled_table(base: [i32], quality: i32): i32[] {
  let scale = if (quality < 50) { 5000 / quality } else { 200 - quality * 2 };
  let out: i32[] = [];
  for v in base {
    let q = (v * scale + 50) / 100;
    if (q < 1) {
      q = 1;
    } else if (q > 255) {
      q = 255;
    }
    out = out.append(q);
  }
  return out;
}

// The scale factors of the AAN transform: cos(k pi / 16) * sqrt(2) for k
// from 1, and 1 for k = 0.
function aan_scale(): f64[] {
  return [1.0, 1.387039845, 1.306562965, 1.175875602, 1.0, 0.785694958, 0.5411961, 0.275899379];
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
  return out;
}

function at_most(v: i32, most: i32): i32 {
  if (v > most) {
    return most;
  }
  return v;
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
        let pixel = if (i < 4) { 2 * i } else { 2 * i - 7 };
        let at = pixel * bpp + channel;
        let from = load * second_load(bpp);
        // The first load gives the bytes that both loads have.
        let mine = i < 8 && at >= from && at < from + 16 && (load == 0 || at >= 16);
        out = out.append(if (mine) { (at - from) as u8 } else { 128u8 });
      }
    }
  }
  return out;
}

// The second load of 16 bytes ends with the last byte of the 8 pixels.
function second_load(bpp: i32): i32 {
  return 8 * bpp - 16;
}

// The samples of one channel of 8 pixels, from their two loads and the two
// selectors of the channel.
@inline
function channel_of(first: u8x16, last: u8x16, sel: u8x16, sel_last: u8x16): u16x8 {
  return __u8x16_widen_lo(__u8x16_or(__u8x16_swizzle(first, sel), __u8x16_swizzle(last, sel_last)));
}

@inline
function luma(r: u32x4, g: u32x4, b: u32x4): u32x4 {
  return __u32x4_shr(r * __u32x4_splat(19595u32) + g * __u32x4_splat(38470u32) + b * __u32x4_splat(7471u32) + __u32x4_splat(32768u32), 16);
}

// The Cb samples from sums of 1 << (shift - 16) pixels. `round` keeps the sum
// above zero.
@inline
function blue_chroma(r: u32x4, g: u32x4, b: u32x4, round: u32x4, shift: i32): u32x4 {
  return __u32x4_shr(__u32x4_shl(b, 15) + round - r * __u32x4_splat(11059u32) - g * __u32x4_splat(21709u32), shift);
}

@inline
function red_chroma(r: u32x4, g: u32x4, b: u32x4, round: u32x4, shift: i32): u32x4 {
  return __u32x4_shr(__u32x4_shl(r, 15) + round - g * __u32x4_splat(27439u32) - b * __u32x4_splat(5329u32), shift);
}

// The bytes of two groups of samples, in the order of the pixels.
@inline
function in_order(even: u32x4, odd: u32x4): u8x16 {
  let bytes = __u16x8_narrow(__u32x4_narrow(even, odd), __u16x8_splat(0));
  return __u8x16_swizzle(bytes, __u8x16_of(0, 4, 1, 5, 2, 6, 3, 7, 128, 128, 128, 128, 128, 128, 128, 128));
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
  return Planes { ...p, y: y, cb: cb, cr: cr };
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
  return Planes { ...p, y: y, cb: cb, cr: cr };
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
  return out;
}

// The samples of the image, for `mcux` by `mcuy` units. A row past the edge of
// the image repeats the last row.
function planes(s: Source, mcux: i32, mcuy: i32, half: boolean): Planes {
  let cw = mcux * 8;
  let w = if (half) { cw * 2 } else { cw };
  let h = if (half) { mcuy * 16 } else { mcuy * 8 };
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
  while (y < h) {
    let y0 = at_most(y, last);
    tail = edge(tail, 0, s, y0, whole * 8, w);
    if (half) {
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
  return p;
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
function tokenize(p: Planes, mcux: i32, mcuy: i32, half: boolean, lq: [f32], cq: [f32]): (i32[], i32[]) {
  let zz = turned_zigzag();
  let places = places_of(zz);
  let out = Tokens { list: [], counts: __alloc_i32(4 * SYMBOLS) };
  let work = __alloc_u8(512);
  let py = 0;
  let pb = 0;
  let pr = 0;
  let blocks = if (half) { 4 } else { 1 };
  let unit = if (half) { 16 } else { 8 };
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
  return (out.list, out.counts);
}

// The place of each coefficient in the zigzag order, for a turned block.
function turned_zigzag(): i32[] {
  let out: i32[] = [];
  for k in zigzag() {
    out = out.append(k % 8 * 8 + k / 8);
  }
  return out;
}

// The place in the zigzag order of each coefficient of a turned block.
function places_of(zz: [i32]): i32[] {
  let out = __alloc_i32(64);
  for i in 0..64 {
    out = out.with(zz[i], i);
  }
  return out;
}

// The f32 lanes of `v`, less 256. The bits of a small integer plus those of
// 2^23 are the value 2^23 plus the integer.
@inline
function centered(v: u32x4): f32x4 {
  return __f32x4_from_bits(v + __u32x4_splat(1258291200u32)) - __f32x4_splat(8388864.0f32);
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
  return rows(rows(work, 0), 1);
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
  return odd(d3 - d4, d2 - d5, d1 - d6, d0 - d7, work, to);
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
  return __f32x4_with_bytes(work, at + 192, e13 - z1);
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
  return __f32x4_with_bytes(work, at + 224, z11 - z4);
}

// Four coefficients at `at` of `work` times `factor`, rounded, plus 32768. The
// low bits of the sum with 1.5 * 2^23 are the integer, also below zero.
@inline
function rounded(work: u8[], at: i32, factor: f32x4): u32x4 {
  let sum = __f32x4_load_bytes(work, at) * factor + __f32x4_splat(12582912.0f32);
  return __f32x4_to_bits(sum) - __u32x4_splat(1262452736u32);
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
  return (work, mask);
}

// Coefficient `k` from the results of `quantize`.
@inline
function coefficient(work: [u8], k: i32): i32 {
  return (work[2 * k] as i32 | work[2 * k + 1] as i32 << 8) - 32768;
}

// The count of bits of the magnitude of `v`.
@inline
function magnitude(v: i32): i32 {
  let a = if (v < 0) { -v } else { v };
  return 32 - __clz32(a as u32);
}

// Adds the token of `symbol` in `table` with the value `v` of `size` bits.
@inline
function add_token(own t: Tokens, table: i32, symbol: i32, v: i32, size: i32): Tokens {
  let bits = if (v < 0) { v + (1 << size) - 1 } else { v };
  let at = table * SYMBOLS + symbol;
  return Tokens { list: t.list.append(table << 28 | symbol << 16 | bits & 65535), counts: t.counts.with(at, t.counts[at] + 1) };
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
  while (natural != 0u64) {
    order |= 1u64 << places[__ctz64(natural)] as u64;
    natural &= natural - 1u64;
  }
  let before = 0;
  while (order != 0u64) {
    let i = __ctz64(order);
    order &= order - 1u64;
    let run = i - before - 1;
    before = i;
    while (run > 15) {
      t = add_token(t, ac_table, 240, 0, 0);
      run -= 16;
    }
    let v = coefficient(work, zz[i]);
    let s = magnitude(v);
    t = add_token(t, ac_table, run << 4 | s, v, s);
  }
  if (before < 63) {
    t = add_token(t, ac_table, 0, 0, 0);
  }
  return t;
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
  while (true) {
    let c1 = least(freq, -1);
    let c2 = least(freq, c1);
    if (c2 < 0) {
      break;
    }
    freq = freq.with(c1, freq[c1] + freq[c2]).with(c2, 0);
    size = size.with(c1, size[c1] + 1);
    while (others[c1] >= 0) {
      c1 = others[c1];
      size = size.with(c1, size[c1] + 1);
    }
    others = others.with(c1, c2);
    size = size.with(c2, size[c2] + 1);
    while (others[c2] >= 0) {
      c2 = others[c2];
      size = size.with(c2, size[c2] + 1);
    }
  }
  let bits: i32[] = [];
  for i in 0..33 {
    bits = bits.append(0);
  }
  for i in 0..SYMBOLS {
    if (size[i] > 0) {
      bits = bits.with(size[i], bits[size[i]] + 1);
    }
  }
  let i = 32;
  while (i > 16) {
    while (bits[i] > 0) {
      let j = i - 2;
      while (bits[j] == 0) {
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
  while (bits[longest] == 0) {
    longest -= 1;
  }
  bits = bits.with(longest, bits[longest] - 1);
  let values: i32[] = [];
  for len in 1..33 {
    for v in 0..SYMBOLS - 1 {
      if (size[v] == len) {
        values = values.append(v);
      }
    }
  }
  return codes_of(bits, values);
}

// The index of the symbol with the smallest count that is not 0, other
// than `not`, with the last one of equal counts; or -1 when there is none.
function least(freq: [i32], not: i32): i32 {
  let best = -1;
  let v = 2147483647;
  for i in 0..freq.len() {
    if (freq[i] > 0 && freq[i] <= v && i != not) {
      v = freq[i];
      best = i;
    }
  }
  return best;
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
  return Table { bits: bits.truncate(17), values: values, codes: codes, sizes: sizes };
}
```

### `the file`

```fern
<<the file>>=
function put_u16(own out: u8[], v: i32): u8[] {
  return out.append((v >> 8) as u8).append((v & 255) as u8);
}

function marker(own out: u8[], m: i32, length: i32): u8[] {
  return put_u16(out.append(255u8).append(m as u8), length);
}

// The markers before the data of the scan: the start of the image, the
// JFIF header, the quantization tables, the frame, the Huffman tables and
// the header of the scan.
function headers(width: i32, height: i32, half: boolean, lq: [i32], cq: [i32], tables: [Table]): u8[] {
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
  let luma = if (half) { 34u8 } else { 17u8 };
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
  return out.append(0u8).append(63u8).append(0u8);
}

// The entropy-coded data of the tokens: each code, then its extra bits.
// A byte 255 takes a 0 after it, and the last byte ends with one bits.
function scan_bytes(own out: u8[], tokens: [i32], tables: [Table]): u8[] {
  // For the table and the symbol of a token: the code << 10, the count of
  // extra bits << 5, and the count of bits of the code and the extra bits.
  let entries = __alloc_i32(1024);
  for t in 0..4 {
    for symbol in 0..256 {
      let extra = if (t % 2 == 0) { symbol } else { symbol & 15 };
      if (tables[t].sizes[symbol] > 0) {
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
    if (n >= 32) {
      n -= 32;
      let word = (acc >> n as u64) as u32;
      if ((~word - 16843009u32 & word & 2155905152u32) == 0u32) {
        out = out.append((word >> 24) as u8).append((word >> 16) as u8).append((word >> 8) as u8).append(word as u8);
      } else {
        out = put_stuffed(put_stuffed(put_stuffed(put_stuffed(out, word >> 24), word >> 16), word >> 8), word);
      }
    }
  }
  while (n >= 8) {
    n -= 8;
    out = put_stuffed(out, (acc >> n as u64) as u32);
  }
  if (n > 0) {
    out = put_stuffed(out, acc as u32 << (8 - n) as u32 | (1 << 8 - n) as u32 - 1u32);
  }
  return out;
}

// Adds the low byte of `v`, and a 0 after a byte 255.
function put_stuffed(own out: u8[], v: u32): u8[] {
  out = out.append(v as u8);
  if (v as u8 == 255u8) {
    out = out.append(0u8);
  }
  return out;
}
```

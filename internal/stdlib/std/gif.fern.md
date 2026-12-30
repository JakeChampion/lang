# GIF images

This module encodes GIF images, with one frame or with an animation. It also decodes GIF files to pixels.

## Model

A GIF file holds a palette of at most 256 colors. Each frame holds an index into the palette for each pixel. The encoder makes one palette for all the frames, by median cut. It divides the colors of the pixels into boxes, and the color of each box is the mean of its pixels. With `dither`, the encoder spreads the error of each pixel to its neighbors, as Floyd and Steinberg do. A pixel with an alpha below 128 takes a transparent index.

The indices of each frame go through LZW compression with codes of 3 to 12 bits. A file with more than one frame has the NETSCAPE2.0 extension, so it loops for ever.

## Contracts

The encoder accepts a width and a height from 1 to 65535. Each frame has RGBA pixels with four bytes each. Other dimensions give `InvalidDimensions`, and a frame with a different length gives `InvalidBufferLength`. No frames, or a count of delays that is not the count of frames, gives `NoFrames`. A count of colors below 2 is 2, and above 256 is 256. The delay of a frame is in milliseconds, and the file keeps it in hundredths of a second.

`size_of` gives the width and the height of the canvas of a file. `decode` gives the canvas after the first frame, with four bytes for each pixel: red, green, blue and alpha. `decode_animation` gives the canvas after each frame, the time to show it in milliseconds, and the loop count.

The decoder follows these rules:

- A graphic control extension applies to the next image only. An image with no such extension has no transparent index, a time of 0 and the disposal method 0.
- The canvas is transparent at the start. A pixel with the transparent index of its frame keeps the pixel of the canvas. An index with no color in the color table does the same.
- A frame uses its local color table, or else the global color table. The part of a frame that is not on the canvas is not painted.
- After a frame with the disposal method 2, the rectangle of the frame becomes transparent. After a frame with the disposal method 3, the canvas goes back to its pixels before the frame.
- A file can end with no trailer after one frame or more. The data of an image can have more indices than its rectangle, and the decoder does not use them.

A file that does not start as a GIF file gives `NotGif`. A file that ends in a block, and an image with fewer indices than its rectangle, give `Truncated`. A canvas with a width or a height of 0 gives `BadHeader`. A block of an unknown kind, and a literal of the codes that is not from 1 to 8 bits, also give `BadHeader`. A code that the table does not hold gives `BadCode`. A file with no image gives `NoImage`.

`max_pixels` is the limit of the caller for a file from a stranger. For `decode`, the canvas and the rectangle of the first frame each have that many pixels at most. For `decode_animation`, the canvases of the frames have that many pixels at most together, and each rectangle also. More pixels give `TooLarge`.

## Executable example

```fern test name=std-gif-example
import "std/gif";

function main(): i32 {
  let px: u8[] = [255, 0, 0, 255, 0, 0, 255, 255];
  let Ok(file) = gif.encode_rgba8(2, 1, px, gif.options()) else { return 1; };
  if (file[0] != 71u8 || file[file.len() - 1] != 59u8) { return 2; }
  let Ok(image) = gif.decode(file, 1000i64) else { return 3; };
  if (image.width != 2 || image.height != 1 || image.pixels != px) { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module encodes and decodes GIF images.
import "core/cmp";
import "core/error";
import "std/i32";
import "std/utf8";

<<frames and errors>>

<<the palette>>

<<the indices>>

<<LZW>>

<<the file>>

<<decoding>>
```

### `frames and errors`

```fern
<<frames and errors>>=
// The colors of the palette, from 2 to 256, and the error diffusion.
pub struct Options { colors: i32, dither: boolean }

// 256 colors with dithering.
pub function options(): Options {
  return Options { colors: 256, dither: true };
}

pub enum EncodeError { InvalidDimensions, InvalidBufferLength, NoFrames }

pub function (e: EncodeError) message(): string {
  match (e) {
    InvalidDimensions => {
      return "gif: the width and the height must be from 1 to 65535";
    },
    InvalidBufferLength => {
      return "gif: the length of the pixels of a frame does not agree with the dimensions";
    },
    NoFrames => {
      return "gif: an image needs one frame or more, and one delay for each frame";
    }
  }
}

pub function (e: EncodeError) to_string(): string {
  return e.message();
}

impl error.Error for EncodeError {}

impl cmp.Display for EncodeError {}

// The GIF file of one frame of RGBA pixels.
pub function encode_rgba8(width: i32, height: i32, pixels: u8[], opts: Options): Result[u8[], EncodeError] {
  return encode_frames(width, height, [pixels], [0], opts);
}

// The GIF file of the frames, RGBA pixels each, which loops for ever when
// there are two or more. Each frame shows for its delay in milliseconds.
pub function encode_frames(width: i32, height: i32, frames: [u8[]], delays_ms: [i32], opts: Options): Result[u8[], EncodeError] {
  if let Some(e) = checked(width, height, frames, delays_ms) {
    return Err(e);
  }
  let colors = opts.colors.max(2).min(256);
  let clear = has_transparency(frames);
  let palette = median_cut(histogram(frames), if (clear) { colors - 1 } else { colors });
  let count = palette.len() / 3 + (if (clear) { 1 } else { 0 });
  let bits = 1;
  while (1 << bits < count) {
    bits += 1;
  }
  let out = header(width, height, palette, bits, frames.len() > 1);
  let transparent = if (clear) { palette.len() / 3 } else { -1 };
  let cache = __alloc_i32(32768);
  for i in 0..frames.len() {
    let (indices, next_cache) = indexed(frames[i], width, height, palette, transparent, opts.dither, cache);
    cache = next_cache;
    out = frame(out, width, height, delays_ms[i], transparent, if (bits < 2) { 2 } else { bits }, indices);
  }
  return Ok(out.append(59u8));
}

function checked(width: i32, height: i32, frames: [u8[]], delays_ms: [i32]): Option[EncodeError] {
  if (width <= 0 || height <= 0 || width > 65535 || height > 65535) {
    return Some(InvalidDimensions);
  }
  if (frames.len() == 0 || delays_ms.len() != frames.len()) {
    return Some(NoFrames);
  }
  let n = width as i64 * (height as i64) * 4i64;
  for f in frames {
    if (f.len() as i64 != n) {
      return Some(InvalidBufferLength);
    }
  }
  return None;
}

function has_transparency(frames: [u8[]]): boolean {
  for px in frames {
    let i = 3;
    while (i < px.len()) {
      if (px[i] < 128u8) {
        return true;
      }
      i += 4;
    }
  }
  return false;
}
```

### `the palette`

A cell of the histogram has 5 bits of each channel. The histogram counts the pixels of each cell and keeps the sums of their channels. Thus the color of a box is the mean of its pixels, not of its cells. A box is a range of cells on each axis. The encoder splits the box with the most pixels that has more than one cell. The cut is on the longest axis of the box, where half of its pixels are on each side.

```fern
<<the palette>>=
// The count and the sums of red, green and blue of the opaque pixels of each
// cell.
struct Histogram { count: i64[], r: i64[], g: i64[], b: i64[] }

function cell(r: i32, g: i32, b: i32): i32 {
  return r >> 3 << 10 | g >> 3 << 5 | b >> 3;
}

function histogram(frames: [u8[]]): Histogram {
  let count = __alloc_i64(32768);
  let rs = __alloc_i64(32768);
  let gs = __alloc_i64(32768);
  let bs = __alloc_i64(32768);
  for px in frames {
    let i = 0;
    while (i + 3 < px.len()) {
      if (px[i + 3] >= 128u8) {
        let r = px[i] as i32;
        let g = px[i + 1] as i32;
        let b = px[i + 2] as i32;
        let c = cell(r, g, b);
        count = count.with(c, count[c] + 1i64);
        rs = rs.with(c, rs[c] + r as i64);
        gs = gs.with(c, gs[c] + g as i64);
        bs = bs.with(c, bs[c] + b as i64);
      }
      i += 4;
    }
  }
  return Histogram { count: count, r: rs, g: gs, b: bs };
}

// A box of cells: the first and the last cell on each axis.
struct Box { lo: i32[], hi: i32[] }

// The pixels of the box, and the smallest box that holds them.
function measured(h: Histogram, b: Box): (i64, Box) {
  let total = 0i64;
  let r0 = 31;
  let r1 = 0;
  let g0 = 31;
  let g1 = 0;
  let b0 = 31;
  let b1 = 0;
  for r in b.lo[0]..b.hi[0] + 1 {
    for g in b.lo[1]..b.hi[1] + 1 {
      for bl in b.lo[2]..b.hi[2] + 1 {
        let n = h.count[r << 10 | g << 5 | bl];
        if (n > 0i64) {
          total += n;
          r0 = r0.min(r);
          r1 = r1.max(r);
          g0 = g0.min(g);
          g1 = g1.max(g);
          b0 = b0.min(bl);
          b1 = b1.max(bl);
        }
      }
    }
  }
  if (total == 0i64) {
    return (0i64, b);
  }
  return (total, Box { lo: [r0, g0, b0], hi: [r1, g1, b1] });
}

// The pixels of the box on each plane of `axis`, from its low cell.
function planes(h: Histogram, b: Box, axis: i32): i64[] {
  let out = __alloc_i64(b.hi[axis] - b.lo[axis] + 1);
  for r in b.lo[0]..b.hi[0] + 1 {
    for g in b.lo[1]..b.hi[1] + 1 {
      for bl in b.lo[2]..b.hi[2] + 1 {
        let k = if (axis == 0) { r } else if (axis == 1) { g } else { bl };
        k -= b.lo[axis];
        out = out.with(k, out[k] + h.count[r << 10 | g << 5 | bl]);
      }
    }
  }
  return out;
}

// The box with the most pixels that has more than one cell, or -1.
function widest(boxes: [Box], totals: [i64]): i32 {
  let pick = -1;
  for i in 0..boxes.len() {
    let b = boxes[i];
    let wide = b.hi[0] > b.lo[0] || b.hi[1] > b.lo[1] || b.hi[2] > b.lo[2];
    if (wide && (pick < 0 || totals[i] > totals[pick])) {
      pick = i;
    }
  }
  return pick;
}

function longest_axis(b: Box): i32 {
  let axis = 0;
  for k in 1..3 {
    if (b.hi[k] - b.lo[k] > b.hi[axis] - b.lo[axis]) {
      axis = k;
    }
  }
  return axis;
}

// The planes of the low part of a cut: the first planes that hold at most
// half of `total`, and one plane at least.
function low_planes(ps: [i64], total: i64): i32 {
  let half = 0i64;
  let cut = 0;
  while (cut < ps.len() - 1 && (half + ps[cut]) * 2i64 <= total) {
    half += ps[cut];
    cut += 1;
  }
  return cut.max(1);
}

// The mean color of the pixels of the box, or none for an empty box.
function mean(h: Histogram, b: Box): u8[] {
  let n = 0i64;
  let sr = 0i64;
  let sg = 0i64;
  let sb = 0i64;
  for r in b.lo[0]..b.hi[0] + 1 {
    for g in b.lo[1]..b.hi[1] + 1 {
      for bl in b.lo[2]..b.hi[2] + 1 {
        let c = r << 10 | g << 5 | bl;
        n += h.count[c];
        sr += h.r[c];
        sg += h.g[c];
        sb += h.b[c];
      }
    }
  }
  if (n == 0i64) {
    return [];
  }
  return [((sr + n / 2i64) / n) as u8, ((sg + n / 2i64) / n) as u8, ((sb + n / 2i64) / n) as u8];
}

// The palette of at most `most` colors, three bytes each.
function median_cut(h: Histogram, most: i32): u8[] {
  let (first_total, first) = measured(h, Box { lo: [0, 0, 0], hi: [31, 31, 31] });
  if (first_total == 0i64) {
    return [0u8, 0u8, 0u8];
  }
  let boxes: Box[] = [first];
  let totals: i64[] = [first_total];
  while (boxes.len() < most) {
    let pick = widest(boxes, totals);
    if (pick < 0) {
      break;
    }
    let b = boxes[pick];
    let axis = longest_axis(b);
    let cut = low_planes(planes(h, b, axis), totals[pick]);
    let (ta, a) = measured(h, Box { lo: b.lo, hi: b.hi.with(axis, b.lo[axis] + cut - 1) });
    let (tb, c) = measured(h, Box { lo: b.lo.with(axis, b.lo[axis] + cut), hi: b.hi });
    boxes = boxes.with(pick, a).append(c);
    totals = totals.with(pick, ta).append(tb);
  }
  let out: u8[] = [];
  for b in boxes {
    for v in mean(h, b) {
      out = out.append(v);
    }
  }
  return out;
}
```

### `the indices`

A cache keeps the nearest color of the palette for each cell. Thus the search over the palette runs one time for each cell that the image uses. When `dither` is true, the encoder keeps the error of the row and of the next row for each channel.

```fern
<<the indices>>=
function nearest(palette: [u8], r: i32, g: i32, b: i32): i32 {
  let best = 0;
  let best_d = 2147483647;
  for i in 0..palette.len() / 3 {
    let dr = palette[i * 3] as i32 - r;
    let dg = palette[i * 3 + 1] as i32 - g;
    let db = palette[i * 3 + 2] as i32 - b;
    let d = dr * dr * 2 + dg * dg * 4 + db * db * 3;
    if (d < best_d) {
      best_d = d;
      best = i;
    }
  }
  return best;
}

function byte(v: i32): i32 {
  if (v < 0) {
    return 0;
  }
  if (v > 255) {
    return 255;
  }
  return v;
}

// The index of each pixel. A value of the cache is the color of the palette
// nearest to the middle of a cell, plus one, and 0 for a cell that the search
// did not see yet.
function indexed(px: [u8], width: i32, height: i32, palette: [u8], transparent: i32, dither: boolean, own cache: i32[]): (u8[], i32[]) {
  let out = __alloc_u8(width * height);
  let err = __alloc_i32((width + 2) * 6);
  for y in 0..height {
    let cur = (y & 1) * (width + 2) * 3;
    let nxt = (width + 2) * 3 - cur;
    for i in 0..(width + 2) * 3 {
      err = err.with(nxt + i, 0);
    }
    for x in 0..width {
      let at = (y * width + x) * 4;
      if (transparent >= 0 && px[at + 3] < 128u8) {
        out = out.with(y * width + x, transparent as u8);
        continue;
      }
      let e = cur + (x + 1) * 3;
      let r = px[at] as i32;
      let g = px[at + 1] as i32;
      let b = px[at + 2] as i32;
      if (dither) {
        r = byte(r + (err[e] + 8 >> 4));
        g = byte(g + (err[e + 1] + 8 >> 4));
        b = byte(b + (err[e + 2] + 8 >> 4));
      }
      let c = cell(r, g, b);
      let k = cache[c] - 1;
      if (k < 0) {
        k = nearest(palette, (r >> 3 << 3) + 4, (g >> 3 << 3) + 4, (b >> 3 << 3) + 4);
        cache = cache.with(c, k + 1);
      }
      out = out.with(y * width + x, k as u8);
      if (dither) {
        let qs = [r - palette[k * 3] as i32, g - palette[k * 3 + 1] as i32, b - palette[k * 3 + 2] as i32];
        for ch in 0..3 {
          let q = qs[ch];
          err = err.with(e + 3 + ch, err[e + 3 + ch] + q * 7);
          let below = nxt + (x + 1) * 3 + ch;
          err = err.with(below - 3, err[below - 3] + q * 3).with(below, err[below] + q * 5).with(below + 3, err[below + 3] + q);
        }
      }
    }
  }
  return (out, cache);
}
```

### `LZW`

The codes follow the LZW writer of Go, which `image/gif` uses. `hi` is the last code that the table holds. The codes get one bit wider when `hi` reaches `overflow`. The writer sends a clear code when the table is full. A key is a code and the next index. The table keeps the code of a key with the generation of the table, so a clear needs no pass over the table.

```fern
<<LZW>>=
const MAX_CODE: i32 = 4095;

struct Bits { out: u8[], acc: i32, n: i32 }

function emit(own b: Bits, code: i32, width: i32): Bits {
  let acc = b.acc | code << b.n;
  let n = b.n + width;
  let out = b.out;
  while (n >= 8) {
    out = out.append((acc & 255) as u8);
    acc >>= 8;
    n -= 8;
  }
  return Bits { out: out, acc: acc, n: n };
}

// The LZW codes of `indices`, with `lit` bits for a literal, as bytes.
function lzw(indices: [u8], lit: i32): u8[] {
  let clear = 1 << lit;
  let eof = clear + 1;
  let width = lit + 1;
  let hi = eof;
  let overflow = 1 << width;
  let codes = __alloc_i32(4096 * 256);
  let stamps = __alloc_i32(4096 * 256);
  let generation = 1;
  let bits = emit(Bits { out: [], acc: 0, n: 0 }, clear, width);
  let saved = indices[0] as i32;
  for i in 1..indices.len() {
    let c = indices[i] as i32;
    let key = saved * 256 + c;
    if (stamps[key] == generation) {
      saved = codes[key];
      continue;
    }
    bits = emit(bits, saved, width);
    saved = c;
    hi += 1;
    if (hi == overflow) {
      width += 1;
      overflow <<= 1;
    }
    if (hi == MAX_CODE) {
      bits = emit(bits, clear, width);
      width = lit + 1;
      hi = eof;
      overflow = 1 << width;
      generation += 1;
      continue;
    }
    codes = codes.with(key, hi);
    stamps = stamps.with(key, generation);
  }
  bits = emit(bits, saved, width);
  hi += 1;
  if (hi == overflow) {
    width += 1;
  }
  bits = emit(bits, eof, width);
  let out = bits.out;
  if (bits.n > 0) {
    out = out.append((bits.acc & 255) as u8);
  }
  return out;
}
```

### `the file`

```fern
<<the file>>=
function le16(own out: u8[], v: i32): u8[] {
  return out.append((v & 255) as u8).append((v >> 8 & 255) as u8);
}

// The header, the screen, the global palette of 2^bits colors, and the loop
// extension of an animation.
function header(width: i32, height: i32, palette: [u8], bits: i32, animated: boolean): u8[] {
  let out: u8[] = [71u8, 73u8, 70u8, 56u8, 57u8, 97u8];
  out = le16(le16(out, width), height);
  out = out.append((128 | 112 | bits - 1) as u8).append(0u8).append(0u8);
  for i in 0..(1 << bits) * 3 {
    out = out.append(if (i < palette.len()) { palette[i] } else { 0u8 });
  }
  if (animated) {
    out = out.append(33u8).append(255u8).append(11u8);
    for c in "NETSCAPE2.0".as_bytes() {
      out = out.append(c);
    }
    out = le16(out.append(3u8).append(1u8), 0).append(0u8);
  }
  return out;
}

// A frame: its control extension, its descriptor, and its LZW data in blocks
// of at most 255 bytes. A frame with transparent pixels clears to the
// background before the next frame.
function frame(own out: u8[], width: i32, height: i32, delay_ms: i32, transparent: i32, lit: i32, indices: [u8]): u8[] {
  let flags = if (transparent >= 0) { 2 << 2 | 1 } else { 1 << 2 };
  out = le16(out.append(33u8).append(249u8).append(4u8).append(flags as u8), (delay_ms + 5) / 10);
  out = out.append(if (transparent >= 0) { transparent as u8 } else { 0u8 }).append(0u8);
  out = le16(le16(le16(le16(out.append(44u8), 0), 0), width), height).append(0u8);
  out = out.append(lit as u8);
  let data = lzw(indices, lit);
  let at = 0;
  while (at < data.len()) {
    let n = if (data.len() - at > 255) { 255 } else { data.len() - at };
    out = out.append(n as u8);
    for k in at..at + n {
      out = out.append(data[k]);
    }
    at += n;
  }
  return out.append(0u8);
}
```

### `decoding`

A file is a screen and then blocks. The screen gives the size of the canvas and the global color table. An extension block starts with the byte 0x21, and an image block starts with the byte 0x2C. The byte 0x3B ends the file. The data of a block is in sub-blocks of 255 bytes at most, and a sub-block of 0 bytes ends the data.

The decoder joins the sub-blocks of an image and then reads its LZW codes. The table of the codes holds the code before each code, the last index of each code and the length of each code. Thus the decoder writes the indices of a code from the last one to the first one, with no stack.

```fern
<<decoding>>=
// The RGBA pixels of an image: four bytes for each pixel.
pub struct Image { width: i32, height: i32, pixels: u8[] }

// The canvas after a frame, and the time to show it in milliseconds.
pub struct Frame { image: Image, duration_ms: i32 }

// The frames of a GIF file on a canvas of `width` by `height`.
// `loop_count` is the count in the NETSCAPE2.0 extension: 0 for an
// animation that loops for ever, and -1 for a file with no such extension.
pub struct Animation { width: i32, height: i32, loop_count: i32, frames: Frame[] }

pub enum DecodeError { NotGif, BadHeader, BadCode, Truncated, TooLarge, NoImage }

pub function (e: DecodeError) message(): string {
  match (e) {
    NotGif => {
      return "gif: not a GIF file";
    },
    BadHeader => {
      return "gif: a block of the file is not valid";
    },
    BadCode => {
      return "gif: the data of an image has a code that is not valid";
    },
    Truncated => {
      return "gif: the data ends early";
    },
    TooLarge => {
      return "gif: the image has more pixels than the limit";
    },
    NoImage => {
      return "gif: the file has no image";
    }
  }
}

pub function (e: DecodeError) to_string(): string {
  return e.message();
}

impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}

function u16_at(b: [u8], at: i32): i32 {
  return b[at] as i32 | b[at + 1] as i32 << 8;
}

// The size of the canvas, the offset and the count of the colors of the
// global color table, and the offset of the first block.
struct Screen { width: i32, height: i32, table: i32, count: i32, at: i32 }

// The count of the colors of the color table that the flags `packed`
// give, or 0 for no table.
function colors_of(packed: i32): i32 {
  return if ((packed & 128) != 0) { 2 << (packed & 7) } else { 0 };
}

function is_gif(file: [u8]): boolean {
  if (file.len() < 6 || file[0] != 71u8 || file[1] != 73u8 || file[2] != 70u8) {
    return false;
  }
  return file[3] == 56u8 && (file[4] == 55u8 || file[4] == 57u8) && file[5] == 97u8;
}

function screen_of(file: [u8]): Result[Screen, DecodeError] {
  if (!is_gif(file)) {
    return Err(NotGif);
  }
  if (file.len() < 13) {
    return Err(Truncated);
  }
  let width = u16_at(file, 6);
  let height = u16_at(file, 8);
  if (width == 0 || height == 0) {
    return Err(BadHeader);
  }
  let count = colors_of(file[10] as i32);
  if (13 + 3 * count > file.len()) {
    return Err(Truncated);
  }
  return Ok(Screen { width: width, height: height, table: 13, count: count, at: 13 + 3 * count });
}

// The offset after the sub-blocks that start at `at`.
function after_blocks(file: [u8], at: i32): Result[i32, DecodeError] {
  let p = at;
  while (p < file.len()) {
    let n = file[p] as i32;
    if (n == 0) {
      return Ok(p + 1);
    }
    p += 1 + n;
  }
  return Err(Truncated);
}

// The bytes of the sub-blocks that start at `at`, and the offset after
// them.
function joined(file: [u8], at: i32): Result[(u8[], i32), DecodeError] {
  let end = after_blocks(file, at)?;
  let out = __alloc_u8((end - at - 1).max(0));
  let filled = 0;
  let p = at;
  while (file[p] != 0u8) {
    let n = file[p] as i32;
    for k in 0..n {
      out = out.with(filled + k, file[p + 1 + k]);
    }
    filled += n;
    p += 1 + n;
  }
  return Ok((out, end));
}

// What a graphic control extension gives to the next image: what the
// canvas does after the frame, the transparent index or -1, and the
// delay in hundredths of a second.
struct Control { dispose: i32, transparent: i32, delay: i32 }

const NO_CONTROL: Control = Control { dispose: 0, transparent: -1, delay: 0 };

// After a frame, the canvas becomes transparent in the rectangle of the
// frame.
const TO_BACKGROUND: i32 = 2;

// After a frame, the canvas goes back to its pixels before the frame.
const TO_PREVIOUS: i32 = 3;

// The control of the extension at `at`, or `otherwise` for a different
// extension.
function control_at(file: [u8], at: i32, otherwise: Control): Control {
  if (file[at + 1] != 249u8 || at + 8 > file.len() || file[at + 2] != 4u8) {
    return otherwise;
  }
  let packed = file[at + 3] as i32;
  return Control { dispose: packed >> 2 & 7, transparent: if ((packed & 1) != 0) { file[at + 6] as i32 } else { -1 }, delay: u16_at(file, at + 4) };
}

// The loop count of the extension at `at`, or `otherwise` for a
// different extension. The NETSCAPE2.0 extension and the ANIMEXTS1.0
// extension have it.
function loops_at(file: [u8], at: i32, otherwise: i32): i32 {
  if (file[at + 1] != 255u8 || at + 18 > file.len() || file[at + 2] != 11u8 || file[at + 14] != 3u8 || file[at + 15] != 1u8) {
    return otherwise;
  }
  let name = utf8.from_bytes_lossy(file[at + 3:at + 14]);
  return if (name == "NETSCAPE2.0" || name == "ANIMEXTS1.0") { u16_at(file, at + 16) } else { otherwise };
}

// The rectangle of an image, the offset and the count of the colors of
// its local color table, the bits of a literal of its codes, and the
// offset of its data.
struct Shape { left: i32, top: i32, width: i32, height: i32, interlaced: boolean, table: i32, count: i32, lit: i32, data: i32 }

function shape_at(file: [u8], at: i32): Result[Shape, DecodeError] {
  if (at + 10 > file.len()) {
    return Err(Truncated);
  }
  let packed = file[at + 9] as i32;
  let count = colors_of(packed);
  let lit_at = at + 10 + 3 * count;
  if (lit_at >= file.len()) {
    return Err(Truncated);
  }
  let lit = file[lit_at] as i32;
  if (lit < 1 || lit > 8) {
    return Err(BadHeader);
  }
  return Ok(Shape { left: u16_at(file, at + 1), top: u16_at(file, at + 3), width: u16_at(file, at + 5), height: u16_at(file, at + 7), interlaced: (packed & 64) != 0, table: at + 10, count: count, lit: lit, data: lit_at + 1 });
}

const MAX_CODES: i32 = 4096;

// The table of the codes: the code before each code, the last index of
// each code, its first index and its length. `next` is the next code
// that the table gets, and `width` is the bits of a code.
struct Codes { before: i32[], last: u8[], first: u8[], length: i32[], next: i32, width: i32 }

function codes_of(lit: i32): Codes {
  let last = __alloc_u8(MAX_CODES);
  let first = __alloc_u8(MAX_CODES);
  let length = __alloc_i32(MAX_CODES);
  for c in 0..1 << lit {
    last = last.with(c, c as u8);
    first = first.with(c, c as u8);
    length = length.with(c, 1);
  }
  return Codes { before: __alloc_i32(MAX_CODES), last: last, first: first, length: length, next: (1 << lit) + 2, width: lit + 1 };
}

// `t` with a new code: the indices of `old` and then the index `index`.
// A full table gets no code.
function (own t: Codes) with_code(old: i32, index: u8): Codes {
  let Codes { before, last, first, length, next, width } = t;
  if (next >= MAX_CODES) {
    return Codes { before: before, last: last, first: first, length: length, next: next, width: width };
  }
  let wider = next + 1 == 1 << width && width < 12;
  return Codes { before: before.with(next, old), last: last.with(next, index), first: first.with(next, first[old]), length: length.with(next, length[old] + 1), next: next + 1, width: if (wider) { width + 1 } else { width } };
}

// `out` with the indices of the code `code` from `at`. The indices past
// the end of `out` are not written.
function written(own out: u8[], t: Codes, code: i32, at: i32): u8[] {
  let p = at + t.length[code] - 1;
  let c = code;
  while (p >= at) {
    if (p < out.len()) {
      out = out.with(p, t.last[c]);
    }
    c = t.before[c];
    p -= 1;
  }
  return out;
}

// The bits of the data that the decoder did not use: `count` bits in
// `value`, and the offset of the next byte.
struct Taken { value: i32, count: i32, at: i32 }

// The next code of `width` bits and the bits after it, or -1 for data
// that ends before the code.
function code_of(data: [u8], b: Taken, width: i32): (i32, Taken) {
  let Taken { value, count, at } = b;
  while (count < width) {
    if (at >= data.len()) {
      return (-1, Taken { value: value, count: count, at: at });
    }
    value |= data[at] as i32 << count;
    count += 8;
    at += 1;
  }
  return (value & (1 << width) - 1, Taken { value: value >> width, count: count - width, at: at });
}

// The first `count` indices that the LZW data `data` gives, with `lit`
// bits for a literal.
function indices_of(data: [u8], lit: i32, count: i32): Result[u8[], DecodeError] {
  let clear = 1 << lit;
  let out = __alloc_u8(count);
  let filled = 0;
  let t = codes_of(lit);
  let old = -1;
  let bits = Taken { value: 0, count: 0, at: 0 };
  while (filled < count) {
    let (code, rest) = code_of(data, bits, t.width);
    bits = rest;
    if (code < 0 || code == clear + 1) {
      return Err(Truncated);
    }
    if (code == clear) {
      t = codes_of(lit);
      old = -1;
      continue;
    }
    if (code > t.next || code == t.next && (old < 0 || t.next >= MAX_CODES) || old < 0 && code >= clear) {
      return Err(BadCode);
    }
    if (old >= 0) {
      let index = if (code < t.next) { t.first[code] } else { t.first[old] };
      t = t.with_code(old, index);
    }
    out = written(out, t, code, filled);
    filled += t.length[code];
    old = code;
  }
  return Ok(out);
}

// The row of an interlaced image of `height` rows that the row `row` of
// its data has: each eighth row, then each eighth row from the row 4,
// then each fourth row from the row 2, then each second row from the
// row 1.
function line_of(row: i32, height: i32): i32 {
  let one = (height + 7) / 8;
  let two = (height + 3) / 8;
  let three = (height + 1) / 4;
  if (row < one) {
    return row * 8;
  }
  if (row < one + two) {
    return (row - one) * 8 + 4;
  }
  if (row < one + two + three) {
    return (row - one - two) * 4 + 2;
  }
  return (row - one - two - three) * 2 + 1;
}

// The colors of an image: the offset and the count of the colors of its
// color table, and its transparent index or -1.
struct Palette { table: i32, count: i32, transparent: i32 }

// `canvas` of `w` pixels in a row with the row `row` of the indices of
// the image `s` on its row `y`. A transparent index, and an index with
// no color, keep the pixel of the canvas.
function with_row(own canvas: u8[], w: i32, y: i32, file: [u8], s: Shape, indices: [u8], row: i32, p: Palette): u8[] {
  for x in 0..s.width.min(w - s.left).max(0) {
    let i = indices[row * s.width + x] as i32;
    if (i != p.transparent && i < p.count) {
      let o = 4 * (y * w + s.left + x);
      let c = p.table + 3 * i;
      canvas = canvas.with(o, file[c]).with(o + 1, file[c + 1]).with(o + 2, file[c + 2]).with(o + 3, 255u8);
    }
  }
  return canvas;
}

// `canvas` of `w` by `h` pixels with the image `s`. The part of the
// image that is not on the canvas is not painted.
function painted(own canvas: u8[], w: i32, h: i32, file: [u8], s: Shape, indices: [u8], p: Palette): u8[] {
  for row in 0..s.height {
    let y = s.top + (if (s.interlaced) { line_of(row, s.height) } else { row });
    if (y < h) {
      canvas = with_row(canvas, w, y, file, s, indices, row, p);
    }
  }
  return canvas;
}

// `canvas` of `w` by `h` pixels with transparent pixels in the rectangle
// of `s`.
function cleared(own canvas: u8[], w: i32, h: i32, s: Shape): u8[] {
  for y in s.top..(s.top + s.height).min(h) {
    for o in 4 * (y * w + s.left.min(w))..4 * (y * w + (s.left + s.width).min(w)) {
      canvas = canvas.with(o, 0u8);
    }
  }
  return canvas;
}

// The canvas, the control for the next image, the loop count and the
// frames so far. `used` is the pixels of the canvases of the frames.
struct Reading { canvas: u8[], control: Control, loops: i32, frames: Frame[], used: i64 }

// `r` after the image block at `at`, and the offset after the block.
// `most` is the limit of the pixels.
function with_image(own r: Reading, file: [u8], screen: Screen, at: i32, most: i64): Result[(Reading, i32), DecodeError] {
  let Reading { canvas, control, loops, frames, used } = r;
  let s = shape_at(file, at)?;
  let size = screen.width as i64 * (screen.height as i64);
  let pixels = s.width as i64 * (s.height as i64);
  if (pixels > most || used + size > most) {
    return Err(TooLarge);
  }
  let (data, next) = joined(file, s.data)?;
  let indices = indices_of(data, s.lit, pixels as i32)?;
  let local = s.count > 0;
  let p = Palette { table: if (local) { s.table } else { screen.table }, count: if (local) { s.count } else { screen.count }, transparent: control.transparent };
  let before = if (control.dispose == TO_PREVIOUS) { canvas } else { [] };
  let shown = painted(canvas, screen.width, screen.height, file, s, indices, p);
  let frame = Frame { image: Image { width: screen.width, height: screen.height, pixels: shown }, duration_ms: control.delay * 10 };
  let after = if (control.dispose == TO_PREVIOUS) { before } else if (control.dispose == TO_BACKGROUND) { cleared(shown, screen.width, screen.height, s) } else { shown };
  return Ok((Reading { canvas: after, control: NO_CONTROL, loops: loops, frames: frames.append(frame), used: used + size }, next));
}

// `r` after the block at `at`, and the offset after the block.
function with_block(own r: Reading, file: [u8], screen: Screen, at: i32, most: i64): Result[(Reading, i32), DecodeError] {
  if (file[at] == 44u8) {
    return with_image(r, file, screen, at, most);
  }
  if (file[at] != 33u8) {
    return Err(BadHeader);
  }
  if (at + 2 > file.len()) {
    return Err(Truncated);
  }
  let next = after_blocks(file, at + 2)?;
  let control = control_at(file, at, r.control);
  let loops = loops_at(file, at, r.loops);
  return Ok((Reading { ...r, control: control, loops: loops }, next));
}

// The frames of `file`, or its first frame only. `most` is the limit of
// the pixels of the canvases of the frames together.
function read(file: [u8], most: i64, all: boolean): Result[Animation, DecodeError] {
  let screen = screen_of(file)?;
  if (screen.width as i64 * (screen.height as i64) > most) {
    return Err(TooLarge);
  }
  let r = Reading { canvas: __alloc_u8(4 * screen.width * screen.height), control: NO_CONTROL, loops: -1, frames: [], used: 0i64 };
  let at = screen.at;
  while (at < file.len() && file[at] != 59u8 && (all || r.frames.len() == 0)) {
    let (next, after) = with_block(r, file, screen, at, most)?;
    r = next;
    at = after;
  }
  if (r.frames.len() == 0) {
    return Err(if (at < file.len()) { NoImage } else { Truncated });
  }
  return Ok(Animation { width: screen.width, height: screen.height, loop_count: r.loops, frames: r.frames });
}

// The width and the height of the canvas of the GIF file `file`. The
// function reads the screen only.
pub function size_of(file: [u8]): Result[(i32, i32), DecodeError] {
  let screen = screen_of(file)?;
  return Ok((screen.width, screen.height));
}

// The canvas of the GIF file `file` after its first frame, with
// `max_pixels` pixels at most.
pub function decode(file: [u8], max_pixels: i64): Result[Image, DecodeError] {
  let a = read(file, max_pixels, false)?;
  return Ok(a.frames[0].image);
}

// The frames of the GIF file `file`. The canvases of the frames have
// `max_pixels` pixels at most together.
pub function decode_animation(file: [u8], max_pixels: i64): Result[Animation, DecodeError] {
  return read(file, max_pixels, true);
}
```

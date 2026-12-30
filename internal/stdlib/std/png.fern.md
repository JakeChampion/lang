# PNG images

This module encodes RGB and RGBA PNG images with eight bits per channel and no interlace. It also decodes a PNG image to RGBA pixels.

## Model

The encoder accepts flat RGB or RGBA pixels with eight bits per channel. In RGBA pixels, the fourth byte of each pixel is the alpha, and 0 is transparent. It produces a noninterlaced PNG with image dimensions, compressed rows, and chunk checksums.

## Contracts

Dimensions and pixel-buffer length must agree. Filter and compression choices are explicit options. Invalid dimensions or buffer length return a concrete error.

`decode_rgba8` reads each color type of PNG: gray, RGB, a palette, gray with alpha, and RGBA. It reads each bit depth from 1 to 16. A sample of 16 bits gives its high byte, and a sample of less than 8 bits scales to the range from 0 to 255. The `tRNS` chunk gives the alpha of a palette, or the one color that is transparent. The alpha of the result is not premultiplied.

`decode_rgba8` checks the checksum of each chunk and of the compressed rows. It gives an error for an interlaced image, and for an image with more pixels than the caller permits. It does not read the chunks for color spaces, so the samples stay as the file has them.

## Executable example

```fern test name=std-png-example
import "std/png";

function main(): i32 {
  let pixels: u8[] = [255, 0, 0];
  let Ok(image) = png.encode_rgb8(1, 1, pixels[:]) else { return 1; };
  if (image.len() < 8 || image[0] != 137 as u8) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum EncodeError>>

<<4 pub function (e: EncodeError) message(): string>>

<<5 impl error.Error for EncodeError>>

<<6 pub function options(): Options>>

<<7 function filter_id(filter: Filter): i32>>

<<decode>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module encodes RGB and RGBA PNG images with eight bits per channel
// and no interlace, and decodes a PNG image to RGBA pixels.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/binary";
import "std/deflate";
import "std/hash/crc32";
import "core/cmp";
import "core/error";
```

### `3 pub enum EncodeError`

```fern
<<3 pub enum EncodeError>>=
pub enum EncodeError { InvalidDimensions, InvalidBufferLength, NoFrames }
```

### `4 pub function (e: EncodeError) message(): string`

```fern
<<4 pub function (e: EncodeError) message(): string>>=
pub function (e: EncodeError) message(): string {
  match e {
    InvalidDimensions => {
      return "PNG dimensions are invalid or exceed the buffer limit";
    },
    InvalidBufferLength => {
      return "RGB buffer length does not match the PNG dimensions";
    },
    NoFrames => {
      return "an animated PNG needs one frame or more, and one delay for each frame";
    }
  }
}

pub function (e: EncodeError) to_string(): string {
  return e.message();
}
```

### `5 impl error.Error for EncodeError`

```fern
<<5 impl error.Error for EncodeError>>=
impl error.Error for EncodeError {}

impl cmp.Display for EncodeError {}

pub enum Filter { Unfiltered, Sub, Up, Average, Paeth, Adaptive }

pub enum Compression { Balanced, Fast }

pub struct Options { filter: Filter, compression: Compression }
```

### `6 pub function options(): Options`

```fern
<<6 pub function options(): Options>>=
pub function options(): Options {
  return Options { filter: Filter.Unfiltered, compression: Compression.Balanced };
}

pub function encode_rgb8(width: i32, height: i32, pixels: [u8]): Result[u8[], EncodeError] {
  return encode_rgb8_with_options(width, height, pixels, options());
}

pub function encode_rgb8_with_options(width: i32, height: i32, pixels: [u8], opts: Options): Result[u8[], EncodeError] {
  return encode(width, height, pixels, opts, 3);
}

pub function encode_rgba8(width: i32, height: i32, pixels: [u8]): Result[u8[], EncodeError] {
  return encode(width, height, pixels, options(), 4);
}

pub function encode_rgba8_with_options(width: i32, height: i32, pixels: [u8], opts: Options): Result[u8[], EncodeError] {
  return encode(width, height, pixels, opts, 4);
}

// The PNG of `pixels` with `bpp` bytes for each pixel: 3 for RGB and 4 for
// RGBA.
function encode(width: i32, height: i32, pixels: [u8], opts: Options, bpp: i32): Result[u8[], EncodeError] {
  let data = match image_data(width, height, pixels, opts, bpp) {
    Ok(d) => d,
    Err(e) => {
      return Err(e);
    },
  };
  let output = chunk(signature_and_header(width, height, bpp), "IDAT", data);
  return Ok(chunk(output, "IEND", []));
}

// The signature and the IHDR chunk.
function signature_and_header(width: i32, height: i32, bpp: i32): u8[] {
  let output: u8[] = [137 as u8, 80 as u8, 78 as u8, 71 as u8, 13 as u8, 10 as u8, 26 as u8, 10 as u8];
  let header: u8[] = binary.append_u32_be([], width as u32);
  header = binary.append_u32_be(header, height as u32);
  let color_type: u8 = 2 as u8;
  if bpp == 4 {
    color_type = 6 as u8;
  }
  header = header.append(8 as u8).append(color_type).append(0 as u8).append(0 as u8).append(0 as u8);
  return chunk(output, "IHDR", header);
}

// The zlib stream of the filtered rows of `pixels`.
function image_data(width: i32, height: i32, pixels: [u8], opts: Options, bpp: i32): Result[u8[], EncodeError] {
  if width <= 0 || height <= 0 || width as i64 * (bpp as i64) + 1 > 2147483647 {
    return Err(InvalidDimensions);
  }
  let stride: i64 = width as i64 * (bpp as i64);
  let bytes: i64 = (stride + 1) * (height as i64);
  if bytes > 2147483647 {
    return Err(InvalidDimensions);
  }
  if pixels.len() as i64 != stride * (height as i64) {
    return Err(InvalidBufferLength);
  }
  let rows: u8[] = __alloc_u8(bytes as i32);
  let row = 0;
  while row < height {
    let filter: i32 = filter_id(opts.filter);
    if filter == 5 {
      filter = best_filter(pixels, row * (stride as i32), stride as i32, bpp);
    }
    rows = rows.with(row * (stride as i32 + 1), filter as u8);
    rows = write_row(rows, row * (stride as i32 + 1) + 1, pixels, row * (stride as i32), stride as i32, filter, bpp);
    row += 1;
  }
  let payload: u8[] = [];
  match opts.compression {
    Compression.Balanced => {
      payload = deflate.deflate(rows);
    },
    Compression.Fast => {
      payload = deflate.deflate_fast(rows);
    }
  }
  let compressed: u8[] = binary.append_bytes([120 as u8, 1 as u8], payload);
  compressed = binary.append_u32_be(compressed, deflate.adler32(rows));
  return Ok(compressed);
}

// The animated PNG of the frames, RGBA pixels each, which loops for ever.
// Each frame shows for its delay in milliseconds, from 0 to 65535.
pub function encode_animation_rgba8(width: i32, height: i32, frames: [u8[]], delays_ms: [i32], opts: Options): Result[u8[], EncodeError] {
  if frames.len() == 0 || delays_ms.len() != frames.len() {
    return Err(NoFrames);
  }
  let output = signature_and_header(width, height, 4);
  output = chunk(output, "acTL", binary.append_u32_be(binary.append_u32_be([], frames.len() as u32), 0 as u32));
  let sequence = 0;
  for i in 0..frames.len() {
    let data = match image_data(width, height, frames[i], opts, 4) {
      Ok(d) => d,
      Err(e) => {
        return Err(e);
      },
    };
    output = chunk(output, "fcTL", frame_control(sequence, width, height, delays_ms[i]));
    sequence += 1;
    if i == 0 {
      output = chunk(output, "IDAT", data);
    } else {
      output = chunk(output, "fdAT", binary.append_bytes(binary.append_u32_be([], sequence as u32), data));
      sequence += 1;
    }
  }
  return Ok(chunk(output, "IEND", []));
}

// The fcTL of a frame that covers the image, with no disposal and no
// blending.
function frame_control(sequence: i32, width: i32, height: i32, delay_ms: i32): u8[] {
  let delay = if delay_ms < 0 { 0 } else if delay_ms > 65535 { 65535 } else { delay_ms };
  let out: u8[] = binary.append_u32_be([], sequence as u32);
  out = binary.append_u32_be(binary.append_u32_be(out, width as u32), height as u32);
  out = binary.append_u32_be(binary.append_u32_be(out, 0 as u32), 0 as u32);
  out = out.append((delay >> 8) as u8).append((delay & 255) as u8).append(3u8).append(232u8);
  return out.append(0u8).append(0u8);
}
```

### `7 function filter_id(filter: Filter): i32`

```fern
<<7 function filter_id(filter: Filter): i32>>=
function filter_id(filter: Filter): i32 {
  match filter {
    Filter.Unfiltered => {
      return 0;
    },
    Filter.Sub => {
      return 1;
    },
    Filter.Up => {
      return 2;
    },
    Filter.Average => {
      return 3;
    },
    Filter.Paeth => {
      return 4;
    },
    Filter.Adaptive => {
      return 5;
    }
  }
}

function absolute(value: i32): i32 {
  if value < 0 {
    return -value;
  }
  return value;
}

function predictor(pixels: [u8], start: i32, at: i32, stride: i32, filter: i32, bpp: i32): i32 {
  let left = 0;
  let up = 0;
  let corner = 0;
  if at >= bpp {
    left = pixels[start + at - bpp] as i32;
  }
  if start >= stride {
    up = pixels[start + at - stride] as i32;
    if at >= bpp {
      corner = pixels[start + at - stride - bpp] as i32;
    }
  }
  if filter == 0 {
    return 0;
  }
  if filter == 1 {
    return left;
  }
  if filter == 2 {
    return up;
  }
  if filter == 3 {
    return (left + up) / 2;
  }
  let estimate: i32 = left + up - corner;
  let a: i32 = absolute(estimate - left);
  let b: i32 = absolute(estimate - up);
  let c: i32 = absolute(estimate - corner);
  if a <= b && a <= c {
    return left;
  }
  if b <= c {
    return up;
  }
  return corner;
}

function write_row(own output: u8[], dest: i32, pixels: [u8], start: i32, stride: i32, filter: i32, bpp: i32): u8[] {
  if filter == 0 || filter == 2 && start == 0 {
    return __bytes_into(output, dest, pixels, start, stride);
  }
  let at = 0;
  if filter == 1 {
    output = __bytes_into(output, dest, pixels, start, bpp);
    at = bpp;
    while at < stride {
      output = output.with(dest + at, (pixels[start + at] as i32 - pixels[start + at - bpp] as i32) as u8);
      at += 1;
    }
    return output;
  }
  if filter == 2 {
    while at < stride {
      output = output.with(dest + at, (pixels[start + at] as i32 - pixels[start + at - stride] as i32) as u8);
      at += 1;
    }
    return output;
  }
  while at < stride {
    output = output.with(dest + at, (pixels[start + at] as i32 - predictor(pixels, start, at, stride, filter, bpp)) as u8);
    at += 1;
  }
  return output;
}

function best_filter(pixels: [u8], start: i32, stride: i32, bpp: i32): i32 {
  let best = 0;
  let score: i64 = 9223372036854775807;
  let filter = 0;
  while filter <= 4 && score > 0 {
    let sum: i64 = 0;
    let at = 0;
    while at < stride && sum < score {
      let difference: i32 = pixels[start + at] as i32 - predictor(pixels, start, at, stride, filter, bpp) & 255;
      if difference >= 128 {
        difference -= 256;
      }
      sum = sum + absolute(difference) as i64;
      at += 1;
    }
    if sum < score {
      score = sum;
      best = filter;
    }
    filter += 1;
  }
  return best;
}

function chunk(own output: u8[], kind: string, data: u8[]): u8[] {
  let checksum: u32 = crc32.new().update(kind.as_bytes()).update(data).finish();
  output = binary.append_u32_be(output, data.len() as u32);
  output = binary.append_bytes(output, kind.as_bytes());
  output = binary.append_bytes(output, data);
  return binary.append_u32_be(output, checksum);
}
```

### `decode`

A PNG file is a signature and a sequence of chunks. Each chunk has a length, a type of four letters, its data and a checksum of the type and the data. The `IDAT` chunks together hold one zlib stream with the rows. Each row has one byte for its filter before its samples. A filter takes the bytes of the pixel at the left and of the row above.

```fern
<<decode>>=
pub enum DecodeError { NotPng, Truncated, BadChecksum, BadHeader, Interlaced, TooLarge, BadData }

pub function (e: DecodeError) message(): string {
  return match e {
    NotPng => "the data does not start with the signature of a PNG file",
    Truncated => "the PNG data stops in a chunk, or has no image data",
    BadChecksum => "a chunk of the PNG has a checksum that fails",
    BadHeader => "the PNG header has a size, a bit depth or a color type that is not valid",
    Interlaced => "the PNG is interlaced, which this decoder does not read",
    TooLarge => "the PNG has more pixels than the limit",
    BadData => "the rows of the PNG are not valid",
  };
}

pub function (e: DecodeError) to_string(): string {
  return e.message();
}

impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}

// The pixels of an image: four bytes for each pixel, red, green, blue and
// alpha, from the top row. The alpha is not premultiplied.
pub struct Image { width: i32, height: i32, rgba: u8[] }

const SIGNATURE: u8[] = [137u8, 80u8, 78u8, 71u8, 13u8, 10u8, 26u8, 10u8];

function be32(b: [u8], at: i32): i64 {
  return b[at] as i64 << 24 | b[at + 1] as i64 << 16 | b[at + 2] as i64 << 8 | b[at + 3] as i64;
}

function is_chunk(b: [u8], at: i32, name: string): bool {
  return b[at] == name[0] && b[at + 1] == name[1] && b[at + 2] == name[2] && b[at + 3] == name[3];
}

// The header of a PNG and the data of its chunks.
struct Parts { width: i32, height: i32, depth: i32, color: i32, palette: u8[], alpha: u8[], rows: u8[] }

// The number of samples of a pixel of each color type, or 0.
const SAMPLES: i32[] = [1, 0, 3, 1, 2, 0, 4];

// The number of samples of a pixel of the color type `color`, or 0 for a
// color type with a bit depth `depth` that PNG does not have.
function samples(color: i32, depth: i32): i32 {
  if color < 0 || color > 6 {
    return 0;
  }
  let low = depth == 1 || depth == 2 || depth == 4;
  let known = if color == 0 { low || depth == 8 || depth == 16 } else if color == 3 { low || depth == 8 } else { depth == 8 || depth == 16 };
  return if known { SAMPLES[color] } else { 0 };
}

function has_signature(b: [u8]): bool {
  if b.len() < 8 {
    return false;
  }
  for i in 0..8 {
    if b[i] != SIGNATURE[i] {
      return false;
    }
  }
  return true;
}

// The length of the data of the chunk at `at`, when the chunk is in `b`
// and its checksum is correct.
function chunk_len(b: [u8], at: i32): Result[i32, DecodeError] {
  let n = b.len();
  if at + 12 > n {
    return Err(Truncated);
  }
  let size = be32(b, at);
  if size > (n - at - 12) as i64 {
    return Err(Truncated);
  }
  let end = at + 8 + size as i32;
  if crc32.new().update(b[at + 4:end]).finish() as i64 != be32(b, end) {
    return Err(BadChecksum);
  }
  return Ok(size as i32);
}

// `parts` with the fields of the IHDR chunk, whose data is at `data`.
function with_header(parts: Parts, b: [u8], data: i32, len: i32, max_pixels: i32): Result[Parts, DecodeError] {
  if len != 13 {
    return Err(BadHeader);
  }
  let (w, h) = (be32(b, data), be32(b, data + 4));
  let (depth, color) = (b[data + 8] as i32, b[data + 9] as i32);
  let sized = w > 0i64 && h > 0i64 && w <= 2147483647i64 && h <= 2147483647i64;
  if !sized || samples(color, depth) == 0 || b[data + 10] != 0u8 || b[data + 11] != 0u8 || b[data + 12] > 1u8 {
    return Err(BadHeader);
  }
  if b[data + 12] == 1u8 {
    return Err(Interlaced);
  }
  if w * h > max_pixels as i64 {
    return Err(TooLarge);
  }
  return Ok(Parts { ...parts, width: w as i32, height: h as i32, depth: depth, color: color });
}

// `parts` with the data of the chunk at `at`, for a chunk after IHDR.
function with_chunk(parts: Parts, b: [u8], at: i32, len: i32): Result[Parts, DecodeError] {
  let data = at + 8;
  if is_chunk(b, at + 4, "PLTE") {
    if len % 3 != 0 || len > 768 {
      return Err(BadHeader);
    }
    return Ok(Parts { ...parts, palette: taken(b, data, len) });
  }
  if is_chunk(b, at + 4, "tRNS") {
    return Ok(Parts { ...parts, alpha: taken(b, data, len.min(256)) });
  }
  if is_chunk(b, at + 4, "IDAT") {
    let rows = parts.rows;
    for i in 0..len {
      rows = rows.append(b[data + i]);
    }
    return Ok(Parts { ...parts, rows: rows });
  }
  return Ok(parts);
}

function chunks(b: [u8], max_pixels: i32): Result[Parts, DecodeError] {
  if !has_signature(b) {
    return Err(NotPng);
  }
  let parts = Parts { width: 0, height: 0, depth: 0, color: 0, palette: [], alpha: [], rows: [] };
  let at = 8;
  while true {
    let len = chunk_len(b, at)?;
    let first = at == 8;
    if first != is_chunk(b, at + 4, "IHDR") {
      return Err(BadHeader);
    }
    if first {
      parts = with_header(parts, b, at + 8, len, max_pixels)?;
    } else if is_chunk(b, at + 4, "IEND") {
      return Ok(parts);
    } else {
      parts = with_chunk(parts, b, at, len)?;
    }
    at += len + 12;
  }
}

// The width and the height of the image in the PNG data `bytes`. The
// function reads only the IHDR chunk.
pub function size_of(bytes: [u8]): Result[(i32, i32), DecodeError] {
  if !has_signature(bytes) {
    return Err(NotPng);
  }
  let len = chunk_len(bytes, 8)?;
  if !is_chunk(bytes, 12, "IHDR") {
    return Err(BadHeader);
  }
  let empty = Parts { width: 0, height: 0, depth: 0, color: 0, palette: [], alpha: [], rows: [] };
  let p = with_header(empty, bytes, 16, len, 2147483647)?;
  return Ok((p.width, p.height));
}

function taken(b: [u8], at: i32, len: i32): u8[] {
  let out: u8[] = [];
  for i in 0..len {
    out = out.append(b[at + i]);
  }
  return out;
}

// `raw` with the filter of each row undone. Each row has `row` bytes after
// the byte of its filter, and a pixel has `step` bytes.
function unfiltered(own raw: u8[], height: i32, row: i32, step: i32): Result[u8[], DecodeError] {
  let out = raw;
  for y in 0..height {
    let at = y * (row + 1) + 1;
    let filter = out[at - 1] as i32;
    if filter > 4 {
      return Err(BadData);
    }
    if filter == 0 {
      continue;
    }
    for i in 0..row {
      let add = predictor(out[:], at, i, row + 1, filter, step);
      out = out.with(at + i, (out[at + i] as i32 + add & 255) as u8);
    }
  }
  return Ok(out);
}

// The sample `k` of a row at `at`, with `depth` bits for each sample.
function sample(raw: [u8], at: i32, k: i32, depth: i32): i32 {
  if depth == 8 {
    return raw[at + k] as i32;
  }
  if depth == 16 {
    return raw[at + 2 * k] as i32 << 8 | raw[at + 2 * k + 1] as i32;
  }
  let bit = k * depth;
  return raw[at + bit / 8] as i32 >> 8 - depth - bit % 8 & (1 << depth) - 1;
}

// The sample `v` of `depth` bits as a byte.
function byte_of(v: i32, depth: i32): u8 {
  if depth == 16 {
    return (v >> 8) as u8;
  }
  if depth == 8 {
    return v as u8;
  }
  return (v * 255 / ((1 << depth) - 1)) as u8;
}

// The value of 16 bits at `at` of the `tRNS` chunk `t`, or -1.
function clear_at(t: [u8], at: i32): i32 {
  if at + 2 > t.len() {
    return -1;
  }
  return t[at] as i32 << 8 | t[at + 1] as i32;
}

// `out` with the pixel of a gray image whose first sample is the sample
// `k` of the row at `at`.
function with_gray(own out: u8[], p: Parts, raw: [u8], at: i32, k: i32): u8[] {
  let v = sample(raw, at, k, p.depth);
  let g = byte_of(v, p.depth);
  let a = if p.color == 4 { byte_of(sample(raw, at, k + 1, p.depth), p.depth) } else if v == clear_at(p.alpha[:], 0) { 0u8 } else { 255u8 };
  return out.append(g).append(g).append(g).append(a);
}

// `out` with the pixel of an RGB image whose first sample is the sample
// `k` of the row at `at`.
function with_rgb(own out: u8[], p: Parts, raw: [u8], at: i32, k: i32): u8[] {
  let (r, g, b) = (sample(raw, at, k, p.depth), sample(raw, at, k + 1, p.depth), sample(raw, at, k + 2, p.depth));
  let t = p.alpha[:];
  let clear = r == clear_at(t, 0) && g == clear_at(t, 2) && b == clear_at(t, 4);
  let a = if p.color == 6 { byte_of(sample(raw, at, k + 3, p.depth), p.depth) } else if clear { 0u8 } else { 255u8 };
  return out.append(byte_of(r, p.depth)).append(byte_of(g, p.depth)).append(byte_of(b, p.depth)).append(a);
}

// The RGBA pixels of the rows `raw`, which have no filter. Each row has
// `row` bytes after the byte of its filter, and a pixel has `per` samples.
function pixels_of(p: Parts, raw: [u8], row: i32, per: i32): Result[u8[], DecodeError] {
  let out: u8[] = [];
  for y in 0..p.height {
    let at = y * (row + 1) + 1;
    for x in 0..p.width {
      if p.color == 0 || p.color == 4 {
        out = with_gray(out, p, raw, at, x * per);
      } else if p.color != 3 {
        out = with_rgb(out, p, raw, at, x * per);
      } else {
        let v = sample(raw, at, x, p.depth);
        if 3 * v + 2 >= p.palette.len() {
          return Err(BadData);
        }
        let a = if v < p.alpha.len() { p.alpha[v] } else { 255u8 };
        out = out.append(p.palette[3 * v]).append(p.palette[3 * v + 1]).append(p.palette[3 * v + 2]).append(a);
      }
    }
  }
  return Ok(out);
}

// The image in the PNG data `bytes`, as RGBA pixels of 8 bits for each
// sample. It gives `TooLarge` for an image of more than `max_pixels`
// pixels.
pub function decode_rgba8(bytes: [u8], max_pixels: i32): Result[Image, DecodeError] {
  let p = chunks(bytes, max_pixels)?;
  let per = samples(p.color, p.depth);
  let row = ((p.width as i64 * ((per * p.depth) as i64) + 7i64) / 8i64) as i32;
  let size = (row as i64 + 1i64) * (p.height as i64);
  if p.rows.len() == 0 {
    return Err(Truncated);
  }
  if size > 2147483647i64 {
    return Err(TooLarge);
  }
  let Ok(packed) = deflate.zlib_decode(p.rows[:], size as i32) else {
    return Err(BadData);
  };
  if packed.len() as i64 != size {
    return Err(BadData);
  }
  let raw = unfiltered(packed, p.height, row, (per * p.depth + 7) / 8)?;
  let rgba = pixels_of(p, raw[:], row, per)?;
  return Ok(Image { width: p.width, height: p.height, rgba: rgba });
}
```

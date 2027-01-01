# Drawing on an Android frame

This module draws rectangles, images and text on the pixels of an Android window.

## Model

A `Frame` holds the pixels of a window while the window is locked: 4 bytes for each pixel, in the order red, green, blue and alpha, and `stride` pixels for each row. `std/android` locks a window and gives its frame. The functions here only write into the pixels, so a test can make a frame from plain memory.

A color is a pixel word with an alpha from 0, for none, to 255, for opaque: `rgba` makes one, and `rgb` makes an opaque one. Each shape and each glyph blends its color over the pixels of the frame. The weight is the alpha times the part of each pixel that the shape covers. A shape over opaque pixels leaves them opaque.

Over transparent pixels, a shape gives premultiplied pixels: each channel holds its value times the alpha. So a frame from `offscreen` that starts transparent holds a premultiplied image, which a GPU can draw over other pixels. `store` writes pixel words as they are, so it can make transparent pixels, for example the corners of an icon.

An `Image` holds 4 bytes for each pixel, red, green, blue and alpha, row by row with no stride. `std/android/image` decodes one, and `image` copies a part of it into a frame. `cover_size` gives the size of an image scaled to fill a box with its shape kept. The box then shows the middle of the image. `upright` turns the image of a camera whose file has an EXIF orientation. `clip_corners` rounds the corners of an opaque image on a flat background.

`Lch` is a color in the OKLCH space: a lightness from 0 to 1, a chroma, and a hue. Equal steps of lightness look equal, so a theme can make its colors from one hue. `lch_of` and `color_of` change a pixel word to it and back. `key_color` gives the color that an image shows most, for example the color of an album cover.

Text uses the Fern raster of DejaVu Sans Mono in `std/android/font`. Each glyph pixel has a coverage from 0 to 15, and the text color blends over the frame by that coverage. `scale` draws each raster pixel as a square of `scale` by `scale` pixels.

`disc` finds the edge of its disc on each call. A program that draws many discs of one radius makes one `Dot` with `dot_of`, and draws it at each place with `stamp`. This is much faster for small discs.

## Contracts

The pixels of a frame are valid until the window is posted. A rectangle or text outside the frame is not drawn.

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<frames>>

<<images>>

<<colors>>

<<text>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module draws rectangles, discs, rings and text on the pixels of an
// Android window.
import "std/android/font";
import "std/f64";
import "std/i32";
import "std/i64";
import "std/string";
import "std/utf8";
```

### `frames`

```fern
<<frames>>=
pub opaque struct Frame { window: usize, buffer: usize, bits: usize, width: i32, height: i32, stride: i32 }

// A `Frame` from its parts. The caller makes sure that `bits` is the address
// of `stride` by `height` pixels of 4 bytes that stay live, and that `window`
// and `buffer` are the ANativeWindow and its buffer, or 0.
pub unsafe function frame_from_raw(window: usize, buffer: usize, bits: usize, width: i32, height: i32, stride: i32): Frame {
  Frame { window: window, buffer: buffer, bits: bits, width: width, height: height, stride: stride }
}

// The ANativeWindow pointer of the frame, or 0 for a frame in memory.
pub function (f: Frame) window(): usize {
  f.window
}

// The address of the buffer of the window, or 0 for a frame in memory.
pub function (f: Frame) buffer(): usize {
  f.buffer
}

// The address of the first pixel.
pub function (f: Frame) bits(): usize {
  f.bits
}

// The pixels in one row that the frame shows.
pub function (f: Frame) width(): i32 {
  f.width
}

// The count of the rows.
pub function (f: Frame) height(): i32 {
  f.height
}

// The pixels in one row of the memory, which is `width` or more.
pub function (f: Frame) stride(): i32 {
  f.stride
}

// The pixel word of an opaque color.
pub function rgb(r: i32, g: i32, b: i32): i32 {
  rgba(r, g, b, 255)
}

// The pixel word of a color with the alpha `a`, from 0 for none to 255 for
// opaque.
pub function rgba(r: i32, g: i32, b: i32, a: i32): i32 {
  (a & 255) << 24 | (b & 255) << 16 | (g & 255) << 8 | r & 255
}

// The pixel word of `color` drawn over the pixel word `under`. It is opaque
// when `under` is opaque.
pub function over(color: i32, under: i32): i32 {
  blend(color, under, weight(color, 15))
}

function alpha_of(color: i32): i32 {
  color >> 24 & 255
}

// The weight from 0 to 255 of `color` on a pixel that it covers by `a`, from
// 0 to 15.
function weight(color: i32, a: i32): i32 {
  a * 17 * alpha_of(color) / 255
}

function clamp(v: i32, lo: i32, hi: i32): i32 {
  if v < lo {
    return lo;
  }
  if v > hi {
    return hi;
  }
  v
}

// Fills the rectangle at x and y, of width w and height h, with `color`
// blended over the frame. The part outside the frame is not drawn.
pub function (f: Frame) fill(x: i32, y: i32, w: i32, h: i32, color: i32): () {
  if alpha_of(color) == 255 {
    f.store(x, y, w, h, color);
    return;
  }
  let x0 = clamp(x, 0, f.width);
  let x1 = clamp(x + w, 0, f.width);
  for row in clamp(y, 0, f.height)..clamp(y + h, 0, f.height) {
    cover_row(f.bits + ((row * f.stride + x0) * 4) as usize, x1 - x0, color);
  }
}

// `blend` of `color` over each of the `n` pixels at `to`, with the alpha of
// `color` as the weight w. A step does 4 pixels on lanes of 16 bits: each
// channel is `(s * w + d * (255 - w)) / 255`, with the alpha of `color` as
// 255.
function cover_row(to: usize, n: i32, color: i32): () {
  let w = alpha_of(color);
  let r = (color & 255) * w;
  let g = (color >> 8 & 255) * w;
  let b = (color >> 16 & 255) * w;
  let part = __u16x8_of(r, g, b, 255 * w, r, g, b, 255 * w);
  let keep = __u16x8_splat(255 - w);
  unsafe {
    for i in 0..n / 4 {
      let at = to + (i * 16) as usize;
      let d = __u8x16_load_ptr(at);
      let lo = by_255(__u8x16_widen_lo(d) * keep + part);
      let hi = by_255(__u8x16_widen_hi(d) * keep + part);
      __u8x16_store(at, __u16x8_narrow(lo, hi));
    }
    for i in n / 4 * 4..n {
      let at = to + (i * 4) as usize;
      __store_i32(at, blend(color, __load_i32(at), w));
    }
  }
}

// Each lane of `x` divided by 255, for a lane up to 255 * 255.
function by_255(x: u16x8): u16x8 {
  __u16x8_shr(x + __u16x8_shr(x, 8) + __u16x8_splat(1), 8)
}

// Writes the pixel word `color` into each pixel of the rectangle at x and y,
// of width w and height h, with no blend. The part outside the frame is not
// written.
pub function (f: Frame) store(x: i32, y: i32, w: i32, h: i32, color: i32): () {
  let x0 = clamp(x, 0, f.width);
  let y0 = clamp(y, 0, f.height);
  let x1 = clamp(x + w, 0, f.width);
  let y1 = clamp(y + h, 0, f.height);
  if x1 <= x0 || y1 <= y0 {
    return;
  }
  unsafe {
    let first = f.bits + ((y0 * f.stride + x0) * 4) as usize;
    for i in 0..x1 - x0 {
      __store_i32(first + (i * 4) as usize, color);
    }
    for row in y0 + 1..y1 {
      __memcpy(f.bits + ((row * f.stride + x0) * 4) as usize, first, (x1 - x0) * 4);
    }
  }
}

// Writes one opaque pixel for each word of `words`, row after row from the
// top. A word has red, green and blue as 0xRRGGBB. False, with no pixel
// written, when `words` does not have one word for each pixel of the frame.
pub function (f: Frame) store_words(words: [u32]): bool {
  if f.width <= 0 || f.height <= 0 || words.len() != f.width * f.height {
    return false;
  }
  for y in 0..f.height {
    let from = y * f.width;
    unsafe {
      let to = f.bits + (y * f.stride * 4) as usize;
      for x in 0..f.width {
        let w = words[from + x];
        __store_i32(to + (x * 4) as usize, (0xFF000000u32 | (w & 255u32) << 16u32 | w & 0xFF00u32 | w >> 16u32 & 255u32) as i32);
      }
    }
  }
  true
}

// Blends `color` over the pixel at x and y, which it covers by `a`, from 0
// for none to 255 for all of it. A pixel outside the frame is not drawn.
pub function (f: Frame) cover(x: i32, y: i32, color: i32, a: i32): () {
  if a <= 0 || x < 0 || y < 0 || x >= f.width || y >= f.height {
    return;
  }
  unsafe {
    let at = f.bits + ((y * f.stride + x) * 4) as usize;
    __store_i32(at, blend(color, __load_i32(at), clamp(a, 0, 255) * alpha_of(color) / 255));
  }
}

// A frame of w by h pixels in plain memory, for a layer that a program
// draws once and copies to the window with `blit`. Free it with `release`.
// Its pixels have no defined value until the program draws them.
pub function offscreen(w: i32, h: i32): Frame {
  unsafe {
    let n = w * h * 4;
    if w <= 0 || h <= 0 {
      return Frame { window: 0 as usize, buffer: 0 as usize, bits: 0 as usize, width: 0, height: 0, stride: 0 };
    }
    let bits = __alloc(n);
    return Frame { window: 0 as usize, buffer: 0 as usize, bits: bits, width: w, height: h, stride: w };
  }
}

// Frees a frame that `offscreen` gave. Do not give it the frame of a
// window.
pub function release(f: Frame): () {
  if f.bits == 0 as usize || f.window != 0 as usize {
    return;
  }
  unsafe {
    __free(f.bits, f.stride * f.height * 4);
  }
}

// The `h` rows of `f` from the row `y`, as a frame on the same pixels. A
// shape on it does not go out of those rows. A part outside `f` has no rows.
// Do not give the result to `release`.
pub function (f: Frame) rows(y: i32, h: i32): Frame {
  let y0 = clamp(y, 0, f.height);
  let y1 = clamp(y + h, y0, f.height);
  Frame { ...f, bits: f.bits + (y0 * f.stride * 4) as usize, height: y1 - y0 }
}

// Copies `src` with its top left corner at x and y, with no blend. The part
// outside the frame is not written.
pub function (f: Frame) blit(src: Frame, x: i32, y: i32): () {
  let x0 = x.max(0);
  let x1 = (x + src.width).min(f.width);
  let y0 = y.max(0);
  let y1 = (y + src.height).min(f.height);
  if x1 <= x0 || y1 <= y0 {
    return;
  }
  let to = f.bits + ((y0 * f.stride + x0) * 4) as usize;
  let from = src.bits + (((y0 - y) * src.stride + x0 - x) * 4) as usize;
  copy_rows(to, from, f.stride, src.stride, x1 - x0, y1 - y0);
}

function copy_rows(to: usize, from: usize, dst_stride: i32, src_stride: i32, width: i32, height: i32): () {
  for row in 0..height {
    unsafe {
      __memcpy(to, from, width * 4);
    }
    to += (dst_stride * 4) as usize;
    from += (src_stride * 4) as usize;
  }
}

// The pixel word of the opaque `src` over the premultiplied `dst` with the
// weight w, from 0 for none to 256 for all of `src`. Red and blue go in one
// 64-bit product.
function mix_word(src: i32, dst: i32, w: i32): i32 {
  let k = w as i64;
  let srb = (src & 16711935) as i64;
  let drb = (dst & 16711935) as i64;
  let rb = srb * k + drb * (256i64 - k) >> 8 & 16711935i64;
  let g = (src & 65280) * w + (dst & 65280) * (256 - w) >> 8 & 65280;
  let a = 255 * w + (dst >> 24 & 255) * (256 - w) >> 8;
  a << 24 | rb as i32 | g
}

// `mix_word` for each of the `n` pixels from `from` over the pixels at `to`.
// A step does 4 pixels on lanes of 16 bits: each channel is
// `(s * w + d * (256 - w)) >> 8`, with the alpha of `src` as 255.
function mix_row(to: usize, from: usize, n: i32, w: i32): () {
  let opaque = __u16x8_of(0, 0, 0, 255, 0, 0, 0, 255);
  let k = __u16x8_splat(w);
  let keep = __u16x8_splat(256 - w);
  unsafe {
    for i in 0..n / 4 {
      let at = (i * 16) as usize;
      let s = __u8x16_load_ptr(from + at);
      let d = __u8x16_load_ptr(to + at);
      let lo = __u16x8_or(__u8x16_widen_lo(s), opaque) * k + __u8x16_widen_lo(d) * keep;
      let hi = __u16x8_or(__u8x16_widen_hi(s), opaque) * k + __u8x16_widen_hi(d) * keep;
      __u8x16_store(to + at, __u16x8_narrow(__u16x8_shr(lo, 8), __u16x8_shr(hi, 8)));
    }
    for i in n / 4 * 4..n {
      let at = (i * 4) as usize;
      __store_i32(to + at, mix_word(__load_i32(from + at), __load_i32(to + at), w));
    }
  }
}

// Blends `src` over the frame with its top left corner at x and y, with the
// weight `alpha` from 0 to 255 for each pixel.
pub function (f: Frame) blend_frame(src: Frame, x: i32, y: i32, alpha: i32): () {
  if alpha <= 0 {
    return;
  }
  let x0 = x.max(0);
  let x1 = (x + src.width).min(f.width);
  let y0 = y.max(0);
  let y1 = (y + src.height).min(f.height);
  if x1 <= x0 || y1 <= y0 {
    return;
  }
  let to = f.bits + ((y0 * f.stride + x0) * 4) as usize;
  let from = src.bits + (((y0 - y) * src.stride + x0 - x) * 4) as usize;
  if alpha >= 255 {
    copy_rows(to, from, f.stride, src.stride, x1 - x0, y1 - y0);
    return;
  }
  let w = alpha + (alpha >> 7);
  for row in y0..y1 {
    mix_row(to, from, x1 - x0, w);
    to += (f.stride * 4) as usize;
    from += (src.stride * 4) as usize;
  }
}

// Blends `color` over the box of w by h at x and y, by the coverage of each
// pixel in `cov`, row by row, from 0 for none to 255 for all of it. Text
// that a program draws once into a coverage map goes on the frame this way.
pub function (f: Frame) mask(x: i32, y: i32, w: i32, h: i32, cov: [u8], color: i32): () {
  let ca = alpha_of(color);
  let x0 = clamp(x, 0, f.width);
  let x1 = clamp(x + w, 0, f.width);
  let y0 = clamp(y, 0, f.height);
  let y1 = clamp(y + h, 0, f.height);
  if x1 <= x0 || y1 <= y0 || cov.len() < w * h || ca == 0 {
    return;
  }
  for row in y0..y1 {
    mask_row(f.bits + ((row * f.stride + x0) * 4) as usize, cov, (row - y) * w + x0 - x, x1 - x0, color);
  }
}

// `mix_word` of `color` over each of the `n` pixels at `to`, by the coverage
// in `cov` from the index `from`. The weight of a coverage a is k + (k >> 7),
// with k = (a * ca * 257 + 32768) >> 16 for the alpha ca of `color`. It is
// 256 for a k of 255, so the pixel takes `color`. A load of `cov` gives up to
// 16 pixels, and a step does 4 of them.
function mask_row(to: usize, cov: [u8], from: i32, n: i32, color: i32): () {
  let ca = alpha_of(color);
  let r = color & 255;
  let g = color >> 8 & 255;
  let b = color >> 16 & 255;
  let part = __u16x8_of(r, g, b, 255, r, g, b, 255);
  let alpha = __u16x8_splat(ca);
  let four = __u8x16_splat(4 as u8);
  let first = __u8x16_of(0 as u8, 0 as u8, 0 as u8, 0 as u8, 1 as u8, 1 as u8, 1 as u8, 1 as u8, 2 as u8, 2 as u8, 2 as u8, 2 as u8, 3 as u8, 3 as u8, 3 as u8, 3 as u8);
  let blocks = n / 16;
  let whole = if cov.len() < 16 { 0 } else { n / 4 };
  unsafe {
    for j in 0..blocks {
      let c = __u8x16_load_view(cov, from + j * 16);
      let pick = first;
      for q in 0..4 {
        mask_four(to + (j * 64 + q * 16) as usize, __u8x16_swizzle(c, pick), part, alpha);
        pick += four;
      }
    }
    if blocks * 4 < whole {
      // The load ends at the end of `cov` when 16 bytes do not follow.
      let want = from + blocks * 16;
      let have = want.min(cov.len() - 16);
      let c = __u8x16_load_view(cov, have);
      let pick = first + __u8x16_splat((want - have) as u8);
      for q in blocks * 4..whole {
        mask_four(to + (q * 16) as usize, __u8x16_swizzle(c, pick), part, alpha);
        pick += four;
      }
    }
    for i in whole * 4..n {
      let at = to + (i * 4) as usize;
      let k = cov[from + i] as i32 * ca * 257 + 32768 >> 16;
      __store_i32(at, mix_word(color, __load_i32(at), k + (k >> 7)));
    }
  }
}

// Blends the color `part` over the 4 pixels at `at`, on lanes of 16 bits. `a`
// has the coverage of a pixel in each of its 4 bytes. The k of `mask_row` is
// (p + (p >> 8) + 128) >> 8 for p = a * alpha.
@inline
unsafe function mask_four(at: usize, a: u8x16, part: u16x8, alpha: u16x8): () {
  let half = __u16x8_splat(128);
  let all = __u16x8_splat(256);
  let d = unsafe { __u8x16_load_ptr(at) };
  let p = __u8x16_widen_lo(a) * alpha;
  let k = __u16x8_shr(p + __u16x8_shr(p, 8) + half, 8);
  let w = k + __u16x8_shr(k, 7);
  let lo = __u16x8_shr(part * w + __u8x16_widen_lo(d) * (all - w), 8);
  p = __u8x16_widen_hi(a) * alpha;
  k = __u16x8_shr(p + __u16x8_shr(p, 8) + half, 8);
  w = k + __u16x8_shr(k, 7);
  let hi = __u16x8_shr(part * w + __u8x16_widen_hi(d) * (all - w), 8);
  unsafe {
    __u8x16_store(at, __u16x8_narrow(lo, hi));
  }
}

// Draws the `w` by `h` premultiplied RGBA pixels of `rgba` over the frame,
// with their top left at (x, y).
pub function (f: Frame) blend(x: i32, y: i32, w: i32, h: i32, rgba: [u8]): () {
  f.blend_part(x, y, w, h, rgba, w, 0, 0);
}

// Draws a part of a picture over the frame, with its top left at (x, y).
// `rgba` has the premultiplied RGBA pixels of the picture, with `across`
// pixels in each row. The part has `w` by `h` pixels, and its top left is
// the pixel (left, top) of the picture. A part that is not all in the
// picture is not drawn.
pub function (f: Frame) blend_part(x: i32, y: i32, w: i32, h: i32, rgba: [u8], across: i32, left: i32, top: i32): () {
  let x0 = clamp(x, 0, f.width);
  let x1 = clamp(x + w, 0, f.width);
  let y0 = clamp(y, 0, f.height);
  let y1 = clamp(y + h, 0, f.height);
  let inside = left >= 0 && top >= 0 && left + w <= across && (top + h) as i64 * (across as i64) * 4i64 <= rgba.len() as i64;
  if x1 <= x0 || y1 <= y0 || !inside {
    return;
  }
  for row in y0..y1 {
    blend_row(f.bits + ((row * f.stride + x0) * 4) as usize, rgba, 4 * ((row - y + top) * across + x0 - x + left), x1 - x0);
  }
}

// `premultiplied_over` of each of the `n` pixels of `rgba` from the index
// `from` over the pixels at `to`. A pixel with an alpha of 0 leaves the pixel
// under it. A step does 4 pixels on lanes of 16 bits: each channel is
// `v + (d * (255 - a) + 127) / 255`, held to 255.
function blend_row(to: usize, rgba: [u8], from: i32, n: i32): () {
  let alphas = __u8x16_of(3 as u8, 3 as u8, 3 as u8, 3 as u8, 7 as u8, 7 as u8, 7 as u8, 7 as u8, 11 as u8, 11 as u8, 11 as u8, 11 as u8, 15 as u8, 15 as u8, 15 as u8, 15 as u8);
  let full = __u8x16_splat(255 as u8);
  let none = __u8x16_splat(0 as u8);
  let half = __u16x8_splat(127);
  unsafe {
    for i in 0..n / 4 {
      let at = to + (i * 16) as usize;
      let v = __u8x16_load_view(rgba, from + i * 16);
      let a = __u8x16_swizzle(v, alphas);
      let keep = full - a;
      let d = __u8x16_load_ptr(at);
      let lo = by_255(__u8x16_widen_lo(d) * __u8x16_widen_lo(keep) + half) + __u8x16_widen_lo(v);
      let hi = by_255(__u8x16_widen_hi(d) * __u8x16_widen_hi(keep) + half) + __u8x16_widen_hi(v);
      __u8x16_store(at, __u8x16_select(d, __u16x8_narrow(lo, hi), __u8x16_eq(a, none)));
    }
    for i in n / 4 * 4..n {
      let k = from + 4 * i;
      let a = rgba[k + 3] as i32;
      if a != 0 {
        let at = to + (i * 4) as usize;
        __store_i32(at, premultiplied_over(rgba[k] as i32, rgba[k + 1] as i32, rgba[k + 2] as i32, a, __load_i32(at)));
      }
    }
  }
}

// The premultiplied color (r, g, b, a) over the pixel word `under`.
function premultiplied_over(r: i32, g: i32, b: i32, a: i32, under: i32): i32 {
  let keep = 255 - a;
  let part = (v: i32, shift: i32): i32 => (v + ((under >> shift & 255) * keep + 127) / 255).min(255);
  rgba(part(r, 0), part(g, 8), part(b, 16), part(a, 24))
}

// The pixel word at x and y, or 0 outside the frame.
pub function (f: Frame) pixel(x: i32, y: i32): i32 {
  if x < 0 || y < 0 || x >= f.width || y >= f.height {
    return 0;
  }
  unsafe {
    return __load_i32(f.bits + ((y * f.stride + x) * 4) as usize);
  }
}

// The pixels of the frame, row by row with no padding: red, green, blue
// and alpha for each pixel, with the alpha multiplied in.
pub function (f: Frame) bytes(): u8[] {
  unsafe {
    let row = f.width * 4;
    let out = __alloc_u8(row * f.height);
    for y in 0..f.height {
      __memcpy(__bytes_data(out[y * row:(y + 1) * row]), f.bits + (y * f.stride * 4) as usize, row);
    }
    return out;
  }
}

// The coverage from 0 to 15 of a pixel whose centre is `d` pixels from the
// centre of a disc of radius `r`. The edge is one pixel wide.
function cover(d: f64, r: f64): i32 {
  let c = r - d + 0.5;
  if c <= 0.0 {
    return 0;
  }
  if c >= 1.0 {
    return 15;
  }
  (c * 15.0) as i32
}

// Blends `color` over the pixel at x and y with the coverage `a`.
function put(f: Frame, x: i32, y: i32, color: i32, a: i32): () {
  if a <= 0 || x < 0 || y < 0 || x >= f.width || y >= f.height {
    return;
  }
  unsafe {
    let at = f.bits + ((y * f.stride + x) * 4) as usize;
    __store_i32(at, blend(color, __load_i32(at), weight(color, a)));
  }
}

// Fills the disc of radius `r` around cx and cy. Each pixel of the edge
// takes the part of `color` that the disc covers.
pub function (f: Frame) disc(cx: i32, cy: i32, r: i32, color: i32): () {
  f.ring(cx, cy, r, r, color);
}

// A disc of one radius that a program draws at many places, for example the
// dots of a dotted line. `cover` has the coverage of each pixel of its box,
// which is `2 * r` pixels high and `wide` pixels wide. `wide` is a multiple of
// 4, which is the number of pixels of one step of `mask_row`.
pub opaque struct Dot { r: i32, wide: i32, cover: u8[] }

// The dot of radius `r`. It has no pixels for a radius below 1.
pub function dot_of(r: i32): Dot {
  let high = 2 * r.max(0);
  let wide = (high + 3) / 4 * 4;
  let out: u8[] = [];
  for y in 0..high {
    let dy = y as f64 + 0.5 - r as f64;
    for x in 0..wide {
      out = out.append((cover(squared_at(x, r, dy * dy).sqrt(), r as f64) * 17) as u8);
    }
  }
  Dot { r: r.max(0), wide: wide, cover: out }
}

// Draws `d` around cx and cy, as `disc` draws a disc of its radius.
pub function (f: Frame) stamp(d: Dot, cx: i32, cy: i32, color: i32): () {
  f.mask(cx - d.r, cy - d.r, d.wide, 2 * d.r, d.cover, color);
}

// Fills the band of `width` pixels inside the circle of radius `r` around cx
// and cy, with smooth edges.
pub function (f: Frame) ring(cx: i32, cy: i32, r: i32, width: i32, color: i32): () {
  if r <= 0 || width <= 0 || alpha_of(color) == 0 {
    return;
  }
  let outer = r as f64;
  let inner = outer - width as f64;
  // Squared radii separate the solid runs from the two antialiased edges.
  let full = (outer - 0.5) * (outer - 0.5);
  let hole = if inner < 0.5 { -1.0 } else { (inner - 0.5) * (inner - 0.5) };
  let band = if inner < 0.0 { -1.0 } else { (inner + 0.5) * (inner + 0.5) };
  let edge = (outer + 0.5) * (outer + 0.5);
  let x0 = (cx as i64 - r as i64).clamp(0i64, f.width as i64) as i32;
  let x1 = (cx as i64 + r as i64).clamp(0i64, f.width as i64) as i32;
  let y0 = (cy as i64 - r as i64).clamp(0i64, f.height as i64) as i32;
  let y1 = (cy as i64 + r as i64).clamp(0i64, f.height as i64) as i32;
  for y in y0..y1 {
    let dy = y as f64 + 0.5 - cy as f64;
    let dy2 = dy * dy;
    // A pixel is solid from `full` to `band`, and an edge out to `edge` and
    // in to `hole`.
    let (f0, f1) = span(cx, dy2, full, false, x0, x1);
    let (b0, b1) = if band < 0.0 { (f0, f0) } else { span(cx, dy2, band, true, x0, x1) };
    let (e0, e1) = span(cx, dy2, edge, true, x0, x1);
    let (h0, h1) = if hole < 0.0 { (b0, b0) } else { span(cx, dy2, hole, false, x0, x1) };
    if b0 >= b1 {
      solid(f, f0, f1, y, color);
    } else {
      solid(f, f0, b0, y, color);
      solid(f, b1, f1, y, color);
      ring_edge(f, b0, if h0 >= h1 { b1 } else { h0 }, y, cx, dy2, outer, inner, color);
      ring_edge(f, if h0 >= h1 { b1 } else { h1 }, b1, y, cx, dy2, outer, inner, color);
    }
    ring_edge(f, e0, f0, y, cx, dy2, outer, inner, color);
    ring_edge(f, f1, e1, y, cx, dy2, outer, inner, color);
  }
}

// The distance squared from the centre `cx` of pixel x of a row whose
// distance squared from the centre is `dy2`.
function squared_at(x: i32, cx: i32, dy2: f64): f64 {
  let dx = x as f64 + 0.5 - cx as f64;
  dx * dx + dy2
}

// The span [a, b) of the pixels within [lo, hi) of a row whose distance
// squared from the centre is at most `t`, or below `t` when `strict`. The
// distance falls to the pixel `cx` and rises after it, so the pixels are one
// span, and the ends of the span have the same distance. An empty span is at
// `cx` clamped to [lo, hi], which each span of the row reaches.
function span(cx: i32, dy2: f64, t: f64, strict: bool, lo: i32, hi: i32): (i32, i32) {
  let mid = clamp(cx, lo, hi);
  if !within(squared_at(cx, cx, dy2), t, strict) {
    return (mid, mid);
  }
  let room = t - dy2;
  let s = if room > 0.0 { room.sqrt() } else { 0.0 };
  let b = (cx as f64 - 0.5 + s).floor() as i64;
  if b < cx as i64 {
    b = cx as i64;
  }
  while b > cx as i64 && !within(squared_at(b as i32, cx, dy2), t, strict) {
    b -= 1i64;
  }
  while within(squared_at((b + 1i64) as i32, cx, dy2), t, strict) {
    b += 1i64;
  }
  let a = 2i64 * (cx as i64) - 1i64 - b;
  let first = a.clamp(lo as i64, hi as i64) as i32;
  let end = (b + 1i64).clamp(lo as i64, hi as i64) as i32;
  if first < end { (first, end) } else { (mid, mid) }
}

function within(v: f64, t: f64, strict: bool): bool {
  if strict { v < t } else { v <= t }
}

function solid(f: Frame, a: i32, b: i32, y: i32, color: i32): () {
  if a < b {
    f.fill(a, y, b - a, 1, color);
  }
}

// The pixels [a, b) of the edge of a ring, each with the part of `color` that
// the ring covers.
function ring_edge(f: Frame, a: i32, b: i32, y: i32, cx: i32, dy2: f64, outer: f64, inner: f64, color: i32): () {
  for x in a..b {
    let d = squared_at(x, cx, dy2).sqrt();
    put(f, x, y, color, cover(d, outer) - cover(d, inner));
  }
}

// Fills the rectangle at x and y, of width w and height h, with its corners
// rounded to radius `r` and smooth edges. A radius of half the height makes
// a pill.
pub function (f: Frame) round_rect(x: i32, y: i32, w: i32, h: i32, r0: i32, color: i32): () {
  if alpha_of(color) == 0 {
    return;
  }
  let r = r0;
  if r > w / 2 {
    r = w / 2;
  }
  if r > h / 2 {
    r = h / 2;
  }
  f.fill(x + r, y, w - 2 * r, h, color);
  f.fill(x, y + r, r, h - 2 * r, color);
  f.fill(x + w - r, y + r, r, h - 2 * r, color);
  corner(f, x + r, y + r, x, y, r, color, false);
  corner(f, x + w - r, y + r, x + w - r, y, r, color, false);
  corner(f, x + r, y + h - r, x, y + h - r, r, color, false);
  corner(f, x + w - r, y + h - r, x + w - r, y + h - r, r, color, false);
}

// Paints the part inside a quarter circle, or its complement for clipping
// an image. Each row has at most one solid span and one antialiased edge.
function corner(f: Frame, cx: i32, cy: i32, x0: i32, y0: i32, r: i32, color: i32, outside: bool): () {
  let x1 = (x0 as i64 + r as i64).clamp(0i64, f.width as i64) as i32;
  let y1 = (y0 as i64 + r as i64).clamp(0i64, f.height as i64) as i32;
  let left = clamp(x0, 0, f.width);
  if left >= x1 {
    return;
  }
  let radius = r as f64;
  let inner = (radius - 0.5) * (radius - 0.5);
  let outer = (radius + 0.5) * (radius + 0.5);
  for y in clamp(y0, 0, f.height)..y1 {
    let dy = y as f64 + 0.5 - cy as f64;
    let dy2 = dy * dy;
    // A pixel is inside to `inner`, an edge to `outer`, and outside after it.
    let (i0, i1) = span(cx, dy2, inner, false, left, x1);
    let (o0, o1) = span(cx, dy2, outer, true, left, x1);
    if outside {
      solid(f, left, o0, y, color);
      solid(f, o1, x1, y, color);
    } else {
      solid(f, i0, i1, y, color);
    }
    corner_edge(f, o0, i0, y, cx, dy2, radius, color, outside);
    corner_edge(f, i1, o1, y, cx, dy2, radius, color, outside);
  }
}

// The pixels [a, b) of the edge of a corner, each with the part of `color`
// that the corner covers, or that it leaves when `outside`.
function corner_edge(f: Frame, a: i32, b: i32, y: i32, cx: i32, dy2: f64, radius: f64, color: i32, outside: bool): () {
  for x in a..b {
    let c = cover(squared_at(x, cx, dy2).sqrt(), radius);
    put(f, x, y, color, if outside { 15 - c } else { c });
  }
}
```

### `images`

`image` copies rows with no blend, so an image overwrites the pixels under it, transparent pixels included.

```fern
<<images>>=
// An image of `width` by `height` pixels, row by row: red, green, blue and
// alpha for each pixel.
pub struct Image { width: i32, height: i32, pixels: u8[] }

// The image of w by h pixels of `argb`, which has one color for each pixel
// as Android gives it: alpha in the high byte, then red, green and blue.
pub function image_of_argb(w: i32, h: i32, argb: [i32]): Image {
  let pixels: u8[] = [];
  for v in argb {
    pixels = pixels.append((v >> 16 & 255) as u8).append((v >> 8 & 255) as u8).append((v & 255) as u8).append((v >> 24 & 255) as u8);
  }
  Image { width: w, height: h, pixels: pixels }
}

// The pixel word of pixel x, y of `img`, or 0 outside it.
pub function (img: Image) pixel(x: i32, y: i32): i32 {
  if x < 0 || y < 0 || x >= img.width || y >= img.height {
    return 0;
  }
  let at = (y * img.width + x) * 4;
  rgba(img.pixels[at] as i32, img.pixels[at + 1] as i32, img.pixels[at + 2] as i32, img.pixels[at + 3] as i32)
}

// The pixels of `img` in the rectangle x, y, w, h. The part of the
// rectangle outside the image gives no pixel.
pub function (img: Image) part(x: i32, y: i32, w: i32, h: i32): Image {
  let left = x.max(0);
  let top = y.max(0);
  let wide = (x + w).min(img.width) - left;
  let high = (y + h).min(img.height) - top;
  if wide <= 0 || high <= 0 || img.pixels.len() < img.width * img.height * 4 {
    return Image { width: 0, height: 0, pixels: [] };
  }
  let pixels: u8[] = [];
  for row in top..top + high {
    let from = (row * img.width + left) * 4;
    pixels = pixels.concat(img.pixels[from:from + wide * 4]);
  }
  Image { width: wide, height: high, pixels: pixels }
}

// The pixels of `img` with its top up, for a file whose EXIF orientation is
// `orientation`, a number from 1 to 8. From 5, the result has the width and
// the height the other way round. A different number changes nothing.
pub function (img: Image) upright(orientation: i32): Image {
  if orientation < 2 || orientation > 8 || img.width <= 0 || img.height <= 0 || img.pixels.len() < img.width * img.height * 4 {
    return img;
  }
  let turns = orientation >= 5;
  let w = if turns { img.height } else { img.width };
  let h = if turns { img.width } else { img.height };
  // The pixel of `img` for the first pixel of the result, and the steps to
  // the pixels for the next column and for the next row.
  let first = first_of(orientation, img.width, img.height);
  let (across, down) = steps_of(orientation, img.width);
  let n = w * h * 4;
  let out = __alloc_u8(n);
  unsafe {
    let from = __alloc(n);
    let to = __alloc(n);
    __memcpy(from, __bytes_data(img.pixels), n);
    for y in 0..h {
      for x in 0..w {
        let word = __load_i32(from + ((first + x * across + y * down) * 4) as usize);
        __store_i32(to + ((y * w + x) * 4) as usize, word);
      }
    }
    __memcpy(__bytes_data(out), to, n);
    __free(from, n);
    __free(to, n);
  }
  Image { width: w, height: h, pixels: out }
}

// The place in an image of w by h of the pixel at the top left of its
// upright picture.
function first_of(orientation: i32, w: i32, h: i32): i32 {
  match orientation {
    2 | 8 => w - 1,
    3 | 7 => w * h - 1,
    4 | 6 => w * (h - 1),
    _ => 0,
  }
}

// How far apart the pixels of two columns and of two rows of an upright
// picture are, in an image with rows of w pixels.
function steps_of(orientation: i32, w: i32): (i32, i32) {
  match orientation {
    2 => (-1, w),
    3 => (-1, -w),
    4 => (1, -w),
    5 => (w, 1),
    6 => (-w, 1),
    7 => (-w, -1),
    _ => (w, -1),
  }
}

// `img` at w by h pixels. Each pixel takes the four pixels of `img` nearest
// to its centre, weighed by how near they are. A weight has 8 bits.
pub function (img: Image) scaled(w: i32, h: i32): Image {
  if w <= 0 || h <= 0 || img.width <= 0 || img.height <= 0 || img.pixels.len() < img.width * img.height * 4 {
    return Image { width: 0, height: 0, pixels: [] };
  }
  let sx = img.width as f64 / (w as f64);
  let sy = img.height as f64 / (h as f64);
  let cols = __alloc_i32(3 * w);
  for x in 0..w {
    let (x0, x1, tx) = nearest(x, sx, img.width);
    cols = cols.with(3 * x, x0 * 4).with(3 * x + 1, x1 * 4).with(3 * x + 2, fixed(tx));
  }
  let out = __alloc_u8(w * h * 4);
  let across = img.width * 4;
  unsafe {
    // The two rows of `img` for a row of the result, and that row.
    let rows = __alloc(2 * across);
    let line = __alloc(w * 4);
    let held = -1;
    for y in 0..h {
      let (y0, y1, ty) = nearest(y, sy, img.height);
      if y0 != held {
        __memcpy(rows, __bytes_data(img.pixels[y0 * across:(y0 + 1) * across]), across);
        __memcpy(rows + across as usize, __bytes_data(img.pixels[y1 * across:(y1 + 1) * across]), across);
        held = y0;
      }
      scaled_row(rows, rows + across as usize, cols, line, fixed(ty) as i64);
      __memcpy(__bytes_data(out[y * w * 4:(y + 1) * w * 4]), line, w * 4);
    }
    __free(rows, 2 * across);
    __free(line, w * 4);
  }
  Image { width: w, height: h, pixels: out }
}

// Writes one row of `scaled` at `to`, from the rows of pixels at `up` and
// `down`. `wy` is the weight of `down`. `cols` has three numbers for each
// pixel: the places of its two pixels in a row, and the weight of the
// second.
function scaled_row(up: usize, down: usize, cols: [i32], to: usize, wy: i64): () {
  for x in 0..cols.len() / 3 {
    let left = cols[3 * x] as usize;
    let right = cols[3 * x + 1] as usize;
    let wx = cols[3 * x + 2] as i64;
    unsafe {
      let a = __load_i32(up + left);
      let b = __load_i32(up + right);
      let c = __load_i32(down + left);
      let d = __load_i32(down + right);
      let rb = mixed(pair(a, 0), pair(b, 0), pair(c, 0), pair(d, 0), wx, wy);
      let ga = mixed(pair(a, 8), pair(b, 8), pair(c, 8), pair(d, 8), wx, wy);
      __store_i32(to + (x * 4) as usize, (rb & 255i64 | (ga & 255i64) << 8 | rb >> 32 << 16 | ga >> 32 << 24) as i32);
    }
  }
}

// The weight `t`, from 0 to 1, as a number from 0 to 256.
function fixed(t: f64): i32 {
  clamp((t * 256.0 + 0.5) as i32, 0, 256)
}

// Two channels of the pixel word `p`, each in the low byte of one half of
// a 64-bit word. A shift of 0 gives red and blue, and 8 gives green and
// alpha.
function pair(p: i32, shift: i32): i64 {
  let v = (p >> shift) as i64;
  v & 255i64 | (v & 16711680i64) << 16
}

// The two channels of `pair` of four pixels: `a` and `b` on one row, `c`
// and `d` on the row below. `wx` is the weight of `b` and `d`, and `wy` the
// weight of the row below, each from 0 to 256.
function mixed(a: i64, b: i64, c: i64, d: i64, wx: i64, wy: i64): i64 {
  let top = a * (256i64 - wx) + b * wx;
  let bottom = c * (256i64 - wx) + d * wx;
  top * (256i64 - wy) + bottom * wy + 140737488388096i64 >> 16 & 1095216660735i64
}

// The two source pixels, of `n`, nearest to the centre of pixel `i` at
// scale `s`, and the weight of the second.
function nearest(i: i32, s: f64, n: i32): (i32, i32, f64) {
  let f = (i as f64 + 0.5) * s - 0.5;
  let i0 = clamp(f.floor() as i32, 0, n - 1);
  let i1 = clamp(i0 + 1, 0, n - 1);
  (i0, i1, (f - i0 as f64).max(0.0))
}

// The size of an image of w0 by h0 scaled to cover a box of w by h, with its
// shape kept: one side is the side of the box, and the other is at least as
// long.
pub function cover_size(w0: i32, h0: i32, w: i32, h: i32): (i32, i32) {
  if w0 <= 0 || h0 <= 0 {
    return (w, h);
  }
  if w0 as i64 * (h as i64) >= h0 as i64 * (w as i64) {
    return (((w0 as i64 * (h as i64) + h0 as i64 - 1i64) / (h0 as i64)) as i32, h);
  }
  (w, ((h0 as i64 * (w as i64) + w0 as i64 - 1i64) / (w0 as i64)) as i32)
}

// Copies the middle w by h part of `img` to x and y. A box larger than the
// image keeps the frame where the image does not reach. The part outside the
// frame is not written.
pub function (f: Frame) image(x: i32, y: i32, w: i32, h: i32, img: Image): () {
  let cw = w;
  if cw > img.width {
    cw = img.width;
  }
  let ch = h;
  if ch > img.height {
    ch = img.height;
  }
  let sx = (img.width - cw) / 2;
  let sy = (img.height - ch) / 2;
  let dx = x + (w - cw) / 2;
  let dy = y + (h - ch) / 2;
  let x0 = clamp(dx, 0, f.width);
  let x1 = clamp(dx + cw, 0, f.width);
  let y0 = clamp(dy, 0, f.height);
  let y1 = clamp(dy + ch, 0, f.height);
  if x1 <= x0 || y1 <= y0 || img.width as i64 * (img.height as i64) > (img.pixels.len() / 4) as i64 {
    return;
  }
  // Copy full contiguous rows in one pass. Clipped or padded rows each
  // need their own copy.
  let n = (x1 - x0) * 4;
  let end = y1;
  if x1 - x0 == img.width && x1 - x0 == f.stride {
    n *= y1 - y0;
    end = y0 + 1;
  }
  for row in y0..end {
    let from = ((sy + row - dy) * img.width + sx + x0 - dx) * 4;
    unsafe {
      __memcpy(f.bits + ((row * f.stride + x0) * 4) as usize, __bytes_data(img.pixels[from:from + n]), n);
    }
  }
}

// Paints `bg` over the corners of the box at x and y, of width w and height
// h, outside the quarter circles of radius `r`, with smooth edges. Over an
// opaque image it gives the image rounded corners.
pub function (f: Frame) clip_corners(x: i32, y: i32, w: i32, h: i32, r: i32, bg: i32): () {
  if alpha_of(bg) == 0 {
    return;
  }
  corner(f, x + r, y + r, x, y, r, bg, true);
  corner(f, x + w - r, y + r, x + w - r, y, r, bg, true);
  corner(f, x + r, y + h - r, x, y + h - r, r, bg, true);
  corner(f, x + w - r, y + h - r, x + w - r, y + h - r, r, bg, true);
}
```

### `colors`

`color_of` keeps the lightness and the hue of a color that no pixel word can show. It makes the chroma smaller until the color fits.

`key_color` looks at the image at 48 by 48 pixels at most. A pixel counts when a person sees it as a color, not as grey, black or white. It goes into one of 24 hues, by weight of its chroma. The key color is the mean of the pixels of the heaviest hue.

```fern
<<colors>>=
// A color in the OKLCH space: the lightness `l` from 0 to 1, the chroma
// `c` from 0, and the hue `h` in radians.
pub struct Lch { l: f64, c: f64, h: f64 }

const HUES: i32 = 24;

function linear(v: i32): f64 {
  let c = v as f64 / 255.0;
  if c <= 0.04045 {
    return c / 12.92;
  }
  ((c + 0.055) / 1.055).pow(2.4)
}

function encoded(c: f64): i32 {
  let v = c.max(0.0).min(1.0);
  if v <= 0.0031308 {
    return (v * 12.92 * 255.0).round() as i32;
  }
  ((1.055 * v.pow(1.0 / 2.4) - 0.055) * 255.0).round() as i32
}

// The OKLCH form of the pixel word `color`. The alpha is not part of it.
pub function lch_of(color: i32): Lch {
  let r = linear(color & 255);
  let g = linear(color >> 8 & 255);
  let b = linear(color >> 16 & 255);
  let l = (0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b).cbrt();
  let m = (0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b).cbrt();
  let s = (0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b).cbrt();
  let a = 1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s;
  let bb = 0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s;
  Lch { l: 0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s, c: (a * a + bb * bb).sqrt(), h: bb.atan2(a) }
}

// The linear red, green and blue of `lch`.
function linear_rgb(lch: Lch): (f64, f64, f64) {
  let a = lch.c * lch.h.cos();
  let b = lch.c * lch.h.sin();
  let l = lch.l + 0.3963377774 * a + 0.2158037573 * b;
  let m = lch.l - 0.1055613458 * a - 0.0638541728 * b;
  let s = lch.l - 0.0894841775 * a - 1.2914855480 * b;
  let l3 = l * l * l;
  let m3 = m * m * m;
  let s3 = s * s * s;
  (4.0767416621 * l3 - 3.3077115913 * m3 + 0.2309699292 * s3, -1.2684380046 * l3 + 2.6097574011 * m3 - 0.3413193965 * s3, -0.0041960863 * l3 - 0.7034186147 * m3 + 1.7076147010 * s3)
}

function fits(v: f64): bool {
  v >= -0.0005 && v <= 1.0005
}

// The opaque pixel word of `lch`.
pub function color_of(lch: Lch): i32 {
  let at = lch;
  for turn in 0..16 {
    let (r, g, b) = linear_rgb(at);
    if fits(r) && fits(g) && fits(b) || at.c < 0.001 {
      return rgb(encoded(r), encoded(g), encoded(b));
    }
    at = Lch { ...at, c: at.c * 0.85 };
  }
  let (r, g, b) = linear_rgb(at);
  rgb(encoded(r), encoded(g), encoded(b))
}

// The pixel word `color` with the alpha `a`.
pub function with_alpha(color: i32, a: i32): i32 {
  color & 16777215 | (a & 255) << 24
}

// The hue of a pixel that a person sees as a color, from 0 to HUES - 1, or
// -1 for a grey, a dark, a light or a transparent pixel.
function hue_of(color: i32): i32 {
  if alpha_of(color) < 128 {
    return -1;
  }
  let lch = lch_of(color);
  if lch.c < 0.03 || lch.l < 0.15 || lch.l > 0.95 {
    return -1;
  }
  let turn = (lch.h + 3.141592653589793) / (2.0 * 3.141592653589793);
  (turn * (HUES as f64)) as i32 % HUES
}

// The color that `img` shows most, or None when it shows no color.
pub function (img: Image) key_color(): Option[i32] {
  let small = img;
  if img.width > 48 || img.height > 48 {
    small = img.scaled(48.min(img.width), 48.min(img.height));
  }
  let weights: f64[] = [];
  let sums: i64[] = [];
  for k in 0..HUES {
    weights = weights.append(0.0);
    sums = sums.append(0i64).append(0i64).append(0i64).append(0i64);
  }
  for y in 0..small.height {
    for x in 0..small.width {
      let color = small.pixel(x, y);
      let hue = hue_of(color);
      if hue >= 0 {
        weights = weights.with(hue, weights[hue] + lch_of(color).c);
        let at = hue * 4;
        sums = sums.with(at, sums[at] + (color & 255) as i64).with(at + 1, sums[at + 1] + (color >> 8 & 255) as i64).with(at + 2, sums[at + 2] + (color >> 16 & 255) as i64).with(at + 3, sums[at + 3] + 1i64);
      }
    }
  }
  heaviest(weights, sums)
}

// The mean color of the heaviest hue of `weights`, or None.
function heaviest(weights: f64[], sums: i64[]): Option[i32] {
  let best = -1;
  for k in 0..weights.len() {
    if weights[k] > 0.0 && (best < 0 || weights[k] > weights[best]) {
      best = k;
    }
  }
  if best < 0 {
    return None;
  }
  let n = sums[best * 4 + 3];
  Some(rgb((sums[best * 4] / n) as i32, (sums[best * 4 + 1] / n) as i32, (sums[best * 4 + 2] / n) as i32))
}
```

### `text`

Text is UTF-8. Each code point takes one cell. The font has the printable ASCII, Latin-1 and Latin Extended-A glyphs, the dashes, the curly quotes, the bullet and the ellipsis. Each other code point, and each byte that does not start a valid sequence, draws as "?".

```fern
<<text>>=
// The width in pixels of `s` at `scale`.
pub function text_width(s: string, scale: i32): i32 {
  text_cells(s) * font.CELL_W * scale
}

// The count of cells of `s`: one for each code point.
pub function text_cells(s: string): i32 {
  let n = 0;
  let i = 0;
  while i < s.len() {
    n += 1;
    i += code_point(s, i).1;
  }
  n
}

// The height in pixels of a line of text at `scale`.
pub function text_height(scale: i32): i32 {
  font.CELL_H * scale
}

// One channel of `fg` over `bg`, with the coverage `a` from 0 to 15.
function mix(fg: i32, bg: i32, shift: i32, w: i32): i32 {
  let f = fg >> shift & 255;
  let b = bg >> shift & 255;
  (f * w + b * (255 - w)) / 255 << shift
}

// `fg` over the premultiplied `bg` with the weight `w` from 0 to 255. The
// result is opaque when `bg` is opaque.
function blend(fg: i32, bg: i32, w: i32): i32 {
  if w >= 255 {
    return fg | -16777216;
  }
  let a = (255 * w + (bg >> 24 & 255) * (255 - w)) / 255;
  a << 24 | mix(fg, bg, 16, w) | mix(fg, bg, 8, w) | mix(fg, bg, 0, w)
}

// Blends `color` over the square of `scale` pixels at x and y.
function dot(f: Frame, x: i32, y: i32, scale: i32, color: i32, a: i32): () {
  for dy in 0..scale {
    for dx in 0..scale {
      let px = x + dx;
      let py = y + dy;
      if px >= 0 && py >= 0 && px < f.width && py < f.height {
        unsafe {
          let at = f.bits + ((py * f.stride + px) * 4) as usize;
          __store_i32(at, blend(color, __load_i32(at), weight(color, a)));
        }
      }
    }
  }
}

function glyph(f: Frame, x: i32, y: i32, c: i32, scale: i32, color: i32): () {
  let right = x as i64 + font.CELL_W as i64 * (scale as i64);
  let bottom = y as i64 + font.CELL_H as i64 * (scale as i64);
  if scale <= 0 || right <= 0 || bottom <= 0 || x >= f.width || y >= f.height {
    return;
  }
  let x0 = if x < 0 { (-(x as i64) / (scale as i64)) as i32 } else { 0 };
  let y0 = if y < 0 { (-(y as i64) / (scale as i64)) as i32 } else { 0 };
  let x1 = if right > f.width as i64 { ((f.width as i64 - x as i64 - 1i64) / (scale as i64) + 1i64) as i32 } else { font.CELL_W };
  let y1 = if bottom > f.height as i64 { ((f.height as i64 - y as i64 - 1i64) / (scale as i64) + 1i64) as i32 } else { font.CELL_H };
  let g = font.glyph_index(c);
  for gy in y0..y1 {
    for gx in x0..x1 {
      let a = font.glyph_coverage(g, gx, gy);
      if a > 0 {
        let px = x + gx * scale;
        let py = y + gy * scale;
        if scale >= 4 {
          f.fill(px, py, scale, scale, with_alpha(color, weight(color, a)));
        } else {
          dot(f, px, py, scale, color, a);
        }
      }
    }
  }
}

// Draws `s` with the top-left corner of its first cell at x and y, in the
// pixel word `color`, at `scale`.
pub function (f: Frame) text(x: i32, y: i32, s: string, scale: i32, color: i32): () {
  if scale <= 0 || y >= f.height || y as i64 + font.CELL_H as i64 * (scale as i64) <= 0 {
    return;
  }
  let advance = font.CELL_W as i64 * (scale as i64);
  let at = x as i64;
  let i = 0;
  while i < s.len() && at < f.width as i64 {
    let (c, n) = code_point(s, i);
    glyph(f, at as i32, y, c, scale, color);
    at += advance;
    i += n;
  }
}

// The code point that starts at byte `i` of `s`, and its length in bytes. A
// byte that does not start a valid sequence is one code point that the font
// draws as "?".
function code_point(s: string, i: i32): (i32, i32) {
  if let Some(got) = utf8.decode_at(s, i) {
    return got;
  }
  (63, 1)
}
```

# Paint on pixels

This module puts colours and images over the pixels of a picture. The pictures of `std/pdf/render` and of `std/svg` come from it.

## Model

A *picture* is a `u8[]` with four bytes for each pixel: its red, its green, its blue and its alpha. The rows go down from the top, and the caller keeps the count of the pixels in a row. The three levels of a colour are multiplied by the alpha of the pixel. Thus a paint over a pixel does the same arithmetic on each of its four bytes. A new picture has the byte 0 in each place, and no paint.

A paint has a mask from `std/vector`, a colour and an alpha. `painted` puts the colour over each pixel of the mask. The part of the colour in a pixel is the product of three numbers: the coverage of the mask, the coverage of the clip and the alpha.

A *clip* is all the pixels of the picture, or a mask. The caller asks `std/vector` for the pixels in the rectangle of the clip only. Thus each pixel of a paint has a place in the mask of the clip. `narrowed` gives a clip with a mask more.

A paint with no clip does 4 pixels in a step, on lanes of 16 bits. The pixels are the same as those of one pixel in a step. 16 pixels with no coverage are one step. A step writes 4 pixels, and a pixel after the end of a row gets the coverage 0. Thus only the last 3 pixels of a picture can need a step of one pixel.

`image(out, w, h, clip, s, to, flat, alpha)` paints an image. The image fills the unit square, which the matrix `to` moves to the picture. The first row of the samples is at the side of the square where y is 1, as PDF has it. For each pixel of the square, the module finds the sample at the middle of the pixel. When the image has many more samples than the square has pixels, the module first makes a smaller image: each sample of the smaller image is the mean of a block of samples. It then takes the mean of four places in each pixel when the smaller image still has more samples than pixels.

An image with `smooth` that has fewer samples than pixels has a colour between the four samples about the middle of each pixel.

An image that the matrix does not turn has a faster paint for a row of pixels. The module first finds the colours of the row. It then writes 16 pixels in one step when these pixels have all their coverage. This paint is for an image with no alpha and a paint with no alpha, when the clip has each pixel of the picture.

## Contracts

- A mask of a paint is in the picture, and it is in the rectangle of the clip. The masks of `std/vector` for `region_of(clip, w, h)` are.
- The array of a picture has 4 * w * h bytes. The index of a pixel outside it ends the program.
- An alpha and the three levels of a `Color` are from 0 to 255.
- `Samples.data` has `parts` bytes for each sample, and `Samples.alpha` has one byte for each sample or is empty. `parts` is 0, 1 or 3.
- An image whose matrix has no inverse changes no pixel, and its mask is empty.

## Executable example

```fern test name=std-raster-example
import "std/raster";
import "std/vector";

function main(): i32 {
  let red = raster.Color { r: 255, g: 0, b: 0, none: false };
  // The square covers one half of its left column.
  let square = vector.path().rect(0.5, 0.0, 1.5, 2.0);
  let clip = raster.no_clip();
  let mask = vector.fill(square, vector.NonZero, raster.region_of(clip, 2, 2));
  let out = raster.painted(__alloc_u8(16), 2, mask, clip, red, 255);
  if out != [128u8, 0u8, 0u8, 128u8, 255u8, 0u8, 0u8, 255u8, 128u8, 0u8, 0u8, 128u8, 255u8, 0u8, 0u8, 255u8] {
    return 1;
  }
  // An image of one gray sample over the full picture.
  let gray = raster.Samples { width: 1, height: 1, parts: 1, data: [90u8], alpha: [], smooth: false };
  let (over, _) = raster.image(out, 2, 2, clip, gray, vector.scaling(2.0, 2.0), red, 255);
  return if over[12] == 90u8 && over[15] == 255u8 { 0 } else { 2 };
}
```

## Module assembly

```fern
<<*>>=
// This module puts colours and images over the pixels of a picture.

import "std/f64";
import "std/i32";
import "std/vector";

<<colours over pixels>>

<<images over pixels>>
```

### Colours over pixels

```fern
<<colours over pixels>>=
@inline
pub function black(): Color {
  Color { r: 0, g: 0, b: 0, none: false }
}

// A colour with three levels from 0 to 255. A paint with a colour whose
// `none` is true changes no pixel.
pub struct Color { r: i32, g: i32, b: i32, none: bool }

// The pixels that a paint can change. `all` is true for each pixel of the
// picture. If not, `mask` has the part of each pixel that a paint can
// change, and a paint changes no pixel outside the mask.
pub struct Clip { all: bool, mask: vector.Mask }

// The clip that has each pixel of the picture.
pub function no_clip(): Clip {
  Clip { all: true, mask: vector.Mask { left: 0, top: 0, width: 0, height: 0, coverage: [] } }
}

// The clip that has each pixel of the rectangle `box` and no other
// pixel.
pub function clip_of(box: vector.Region): Clip {
  let coverage = __alloc_u8(box.width * box.height);
  for i in 0..coverage.len() {
    coverage = coverage.with(i, 255u8);
  }
  Clip { all: false, mask: vector.Mask { left: box.left, top: box.top, width: box.width, height: box.height, coverage: coverage } }
}

// The rectangle of the clip `c` in a picture of `w` by `h` pixels.
pub function region_of(c: Clip, w: i32, h: i32): vector.Region {
  if c.all {
    return vector.Region { left: 0, top: 0, width: w, height: h };
  }
  vector.Region { left: c.mask.left, top: c.mask.top, width: c.mask.width, height: c.mask.height }
}

// The coverage of the clip `c` at the pixel (x, y) of its rectangle.
@inline
pub function clip_at(c: Clip, x: i32, y: i32): i32 {
  if c.all {
    return 255;
  }
  c.mask.coverage[(y - c.mask.top) * c.mask.width + x - c.mask.left] as i32
}

// The level `over` on the level `under`, with the alpha `a` from 0 to 255.
@inline
pub function mixed(under: u8, over: i32, a: i32): u8 {
  ((under as i32 * (255 - a) + over * a + 127) / 255) as u8
}

// `out` with the colour `c` over the pixel whose bytes start at `i`. The
// fourth byte of a pixel is the part of it that has paint.
@inline
pub function over(own out: u8[], i: i32, c: Color, a: i32): u8[] {
  if a == 255 {
    return out.with(i, c.r as u8).with(i + 1, c.g as u8).with(i + 2, c.b as u8).with(i + 3, 255u8);
  }
  let (r, g, b) = (mixed(out[i], c.r, a), mixed(out[i + 1], c.g, a), mixed(out[i + 2], c.b, a));
  out.with(i, r).with(i + 1, g).with(i + 2, b).with(i + 3, mixed(out[i + 3], 255, a))
}

// Each lane of `x` divided by 255, for a lane from 0 to 65152.
@inline
pub function by_255(x: u16x8): u16x8 {
  __u16x8_shr(x + __u16x8_shr(x, 8) + __u16x8_splat(1), 8)
}

// The 8 levels `under` with the levels `part` over them, as `mixed` gives
// them. Each lane of `cover` and of `alpha` is from 0 to 255, and the
// alpha of a level is their product divided by 255.
@inline
function mixed_lanes(under: u16x8, cover: u16x8, part: u16x8, alpha: u16x8): u16x8 {
  let half = __u16x8_splat(127);
  let a = by_255(cover * alpha + half);
  by_255(under * (__u16x8_splat(255) - a) + part * a + half)
}

// `out` with a colour over the 4 pixels whose bytes start at `i`. The
// first 4 lanes of `cover` have the coverage of the pixels. `part` has the
// three levels of the colour two times, each with 255 after them. The
// fourth byte of a pixel thus gets the part of the pixel that has paint.
@inline
function over_four(own out: u8[], i: i32, cover: u8x16, part: u16x8, alpha: u16x8): u8[] {
  let a = __u8x16_swizzle(cover, __u8x16_of(0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 2u8, 2u8, 2u8, 2u8, 3u8, 3u8, 3u8, 3u8));
  let d = __u8x16_load_view(out, i);
  let lo = mixed_lanes(__u8x16_widen_lo(d), __u8x16_widen_lo(a), part, alpha);
  let hi = mixed_lanes(__u8x16_widen_hi(d), __u8x16_widen_hi(a), part, alpha);
  __u8x16_with(out, i, __u16x8_narrow(lo, hi))
}

// The 16 bytes of `cov` from the index `i`, with 0 for a byte at or after
// `end`. `cov` has 16 bytes or more.
@inline
function window(cov: [u8], i: i32, end: i32): u8x16 {
  let places = __u8x16_of(0u8, 1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8, 8u8, 9u8, 10u8, 11u8, 12u8, 13u8, 14u8, 15u8);
  let back = (i + 16 - cov.len()).max(0);
  let bytes = __u8x16_swizzle(__u8x16_load_view(cov, i - back), places + __u8x16_splat(back as u8));
  __u8x16_and(bytes, __u8x16_lt(places, __u8x16_splat((end - i).min(16) as u8)))
}

// The part of a mask that a paint uses. The first pixel of the mask is
// the pixel (left, top) of the picture. The paint uses the rows from `row`
// to before `rows`, and the columns from `col` to before `cols`.
pub struct Part { left: i32, top: i32, row: i32, rows: i32, col: i32, cols: i32 }

// `out` with the colour `c` over the pixels of the row `row` of the part
// `p` of the mask `m`, from the column `first`.
function painted_pixels(own out: u8[], w: i32, m: vector.Mask, p: Part, clip: Clip, c: Color, alpha: i32, row: i32, first: i32): u8[] {
  let y = p.top + row;
  for col in first..p.cols {
    let cover = m.coverage[row * m.width + col] as i32;
    if cover != 0 {
      let x = p.left + col;
      let a = (cover * clip_at(clip, x, y) * alpha + 32512) / 65025;
      out = over(out, 4 * (y * w + x), c, a);
    }
  }
  out
}

// The last pixels of a row of `painted_fours`, from the pixel `x` to
// before the pixel `n`. The bytes of the pixel 0 start at `to`, and its
// coverage is at the index `from` of `cov`. A step writes 4 pixels, and a
// pixel after the row gets the coverage 0. The second result is the count
// of the pixels of the row that have their colour.
@inline
function painted_ends(own out: u8[], to: i32, cov: [u8], from: i32, x: i32, n: i32, part: u16x8, alpha: u16x8): (u8[], i32) {
  while x < n && cov.len() >= 16 && to + 4 * x + 16 <= out.len() {
    let cover = window(cov, from + x, from + n);
    if (__u8x16_bitmask(__u8x16_ne(cover, __u8x16_splat(0u8))) & 15) != 0 {
      out = over_four(out, to + 4 * x, cover, part, alpha);
    }
    x += 4;
  }
  (out, x.min(n))
}

// `painted_part` with no clip, 4 pixels at a time. 16 pixels with no
// coverage are one step. 16 pixels with all their coverage are one step for
// a colour with the alpha 255. Only the last 3 pixels of `out`, and a mask with
// less than 16 pixels, use `painted_pixels`.
function painted_fours(own out: u8[], w: i32, m: vector.Mask, p: Part, clip: Clip, c: Color, alpha: i32): u8[] {
  let part = __u16x8_of(c.r, c.g, c.b, 255, c.r, c.g, c.b, 255);
  let weight = __u16x8_splat(alpha);
  let solid = __u16x8_narrow(part, part);
  let n = p.cols - p.col;
  for row in p.row..p.rows {
    let to = 4 * ((p.top + row) * w + p.left + p.col);
    let from = row * m.width + p.col;
    let x = 0;
    while x + 4 <= n && from + x + 16 <= m.coverage.len() {
      let cover = __u8x16_load_view(m.coverage, from + x);
      let found = __u8x16_bitmask(__u8x16_ne(cover, __u8x16_splat(0u8)));
      if found == 0 && x + 16 <= n {
        x += 16;
        continue;
      }
      if found == 65535 && alpha == 255 && x + 16 <= n && sixteen_full(m.coverage, from + x) {
        let i = to + 4 * x;
        out = __u8x16_with(__u8x16_with(out, i, solid), i + 16, solid);
        out = __u8x16_with(__u8x16_with(out, i + 32, solid), i + 48, solid);
        x += 16;
        continue;
      }
      if (found & 15) != 0 {
        out = over_four(out, to + 4 * x, cover, part, weight);
      }
      x += 4;
    }
    let (o, done) = painted_ends(out, to, m.coverage, from, x, n, part, weight);
    out = o;
    if done < n {
      out = painted_pixels(out, w, m, p, clip, c, alpha, row, p.col + done);
    }
  }
  out
}

// `out` with the colour `c` over the pixels of the part `p` of the mask
// `m`, which is in the rectangle of `clip`. The picture has `w` pixels in
// a row, and `alpha` is from 0 to 255.
pub function painted_part(own out: u8[], w: i32, m: vector.Mask, p: Part, clip: Clip, c: Color, alpha: i32): u8[] {
  if clip.all {
    return painted_fours(out, w, m, p, clip, c, alpha);
  }
  for row in p.row..p.rows {
    out = painted_pixels(out, w, m, p, clip, c, alpha, row, p.col);
  }
  out
}

// `out` with the colour `c` over the pixels of the mask `m`, which is in
// the rectangle of `clip`. The picture has `w` pixels in a row, and
// `alpha` is from 0 to 255.
pub function painted(own out: u8[], w: i32, m: vector.Mask, clip: Clip, c: Color, alpha: i32): u8[] {
  let p = Part { left: m.left, top: m.top, row: 0, rows: m.height, col: 0, cols: m.width };
  painted_part(out, w, m, p, clip, c, alpha)
}

// The 4 pixels of `out` whose bytes start at `i`, with the 4 pixels
// `colours` over them. The fourth byte of a pixel of `colours` is its
// alpha. The first 4 lanes of `cover` have the coverage of the pixels.
@inline
function over_colours(own out: u8[], i: i32, colours: u8x16, cover: u8x16, weight: u16x8): u8[] {
  let full = __u8x16_of(0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8);
  let part = __u8x16_or(colours, full);
  let a = __u8x16_swizzle(colours, __u8x16_of(3u8, 3u8, 3u8, 3u8, 7u8, 7u8, 7u8, 7u8, 11u8, 11u8, 11u8, 11u8, 15u8, 15u8, 15u8, 15u8));
  let c = __u8x16_swizzle(cover, __u8x16_of(0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 2u8, 2u8, 2u8, 2u8, 3u8, 3u8, 3u8, 3u8));
  let half = __u16x8_splat(127);
  let d = __u8x16_load_view(out, i);
  let lo = mixed_lanes(__u8x16_widen_lo(d), __u8x16_widen_lo(a), __u8x16_widen_lo(part), by_255(__u8x16_widen_lo(c) * weight + half));
  let hi = mixed_lanes(__u8x16_widen_hi(d), __u8x16_widen_hi(a), __u8x16_widen_hi(part), by_255(__u8x16_widen_hi(c) * weight + half));
  __u8x16_with(out, i, __u16x8_narrow(lo, hi))
}

// Do the 4 pixels `four` hide the pixels below them? `cover` and `alpha`
// have the coverage of the pixels and the alpha of the paint.
@inline
function is_opaque(four: u8x16, cover: u8x16, alpha: i32): bool {
  let full = __u8x16_splat(255u8);
  alpha == 255 && (__u8x16_bitmask(__u8x16_eq(cover, full)) & 15) == 15 && (__u8x16_bitmask(__u8x16_eq(four, full)) & 34952) == 34952
}

// `out` with the pixels `colours` over the pixels of the row `row` of the
// mask `m`, which is in the rectangle of `clip`. `colours` has 4 bytes for
// each column of the mask: the red, the green, the blue and the alpha. The
// picture has `w` pixels in a row, and `alpha` is from 0 to 255.
pub function row_painted(own out: u8[], w: i32, m: vector.Mask, row: i32, colours: [u8], clip: Clip, alpha: i32): u8[] {
  let y = m.top + row;
  let to = 4 * (y * w + m.left);
  let from = row * m.width;
  let weight = __u16x8_splat(alpha);
  let col = 0;
  while clip.all && col + 4 <= m.width && from + col + 16 <= m.coverage.len() {
    let cover = __u8x16_load_view(m.coverage, from + col);
    if (__u8x16_bitmask(__u8x16_ne(cover, __u8x16_splat(0u8))) & 15) != 0 {
      let four = __u8x16_load_view(colours, 4 * col);
      if is_opaque(four, cover, alpha) {
        out = __u8x16_with(out, to + 4 * col, four);
      } else {
        out = over_colours(out, to + 4 * col, four, cover, weight);
      }
    }
    col += 4;
  }
  for x in col..m.width {
    let cover = m.coverage[from + x] as i32;
    if cover != 0 {
      let c = Color { r: colours[4 * x] as i32, g: colours[4 * x + 1] as i32, b: colours[4 * x + 2] as i32, none: false };
      out = sampled(out, w, m.left + x, y, c, colours[4 * x + 3] as i32, cover, clip, alpha);
    }
  }
  out
}

// A picture that repeats in the two directions. `pixels` has the 4 bytes
// of each pixel in one number, with the red in the low byte. The levels
// are multiplied by the alpha. Each row has its first pixel again at its
// end, and the first row is there again after the last one.
pub struct Tile { width: i32, height: i32, pixels: i32[] }

// The tile of the picture `rgba` with `width` by `height` pixels.
pub function tile(width: i32, height: i32, rgba: [u8]): Tile {
  let pixels = __alloc_i32((width + 1) * (height + 1));
  for row in 0..height + 1 {
    for col in 0..width + 1 {
      let i = 4 * (row % height * width + col % width);
      let p = rgba[i] as i32 | rgba[i + 1] as i32 << 8 | rgba[i + 2] as i32 << 16 | rgba[i + 3] as i32 << 24;
      pixels = pixels.with(row * (width + 1) + col, p);
    }
  }
  Tile { width: width, height: height, pixels: pixels }
}

// The place `u` in a side of `count` pixels that repeats, in parts of
// 1/65536 of a pixel.
function wrapped(u: f64, count: i32): i32 {
  let all = count << 16;
  (((u - (u / (count as f64)).floor() * (count as f64)) * 65536.0 + 0.5) as i32).max(0) % all
}

// The levels of the 4 pixels `a` and `b` in proportion: `part` of 256
// parts are of `b`.
@inline
function between(a: i32x4, b: i32x4, part: i32x4): i32x4 {
  let two = __i32x4_splat(16711935);
  let half = __i32x4_splat(8388736);
  let rest = __i32x4_splat(256) - part;
  let low = __i32x4_shr(__i32x4_and(a, two) * rest + __i32x4_and(b, two) * part + half, 8);
  let high = __i32x4_and(__i32x4_shr(a, 8), two) * rest + __i32x4_and(__i32x4_shr(b, 8), two) * part + half;
  __i32x4_or(__i32x4_and(low, two), __i32x4_and(high, __i32x4_splat(-16711936)))
}

// The 4 pixels of `t` that are `by` pixels after the pixels `k`.
@inline
function (t: Tile) pixels_at(k: i32x4, by: i32): i32x4 {
  __i32x4_of(t.pixels[__i32x4_lane(k, 0) + by], t.pixels[__i32x4_lane(k, 1) + by], t.pixels[__i32x4_lane(k, 2) + by], t.pixels[__i32x4_lane(k, 3) + by])
}

// The 4 pixels of `t` at the places (x, y) in parts of 1/65536 of a pixel.
// Each one is a mean of the 4 pixels around its place.
@inline
function (t: Tile) four(x: i32x4, y: i32x4): i32x4 {
  let next = t.width + 1;
  let first = __i32x4_shr(y, 16) * __i32x4_splat(next) + __i32x4_shr(x, 16);
  let part = __i32x4_splat(65535);
  let half = __i32x4_splat(128);
  let across = __i32x4_shr(__i32x4_and(x, part) + half, 8);
  let down = __i32x4_shr(__i32x4_and(y, part) + half, 8);
  if __i32x4_bitmask(__i32x4_ne(__i32x4_or(across, down), __i32x4_splat(0))) == 0 {
    return t.pixels_at(first, 0);
  }
  let upper = between(t.pixels_at(first, 0), t.pixels_at(first, 1), across);
  let lower = between(t.pixels_at(first, next), t.pixels_at(first, next + 1), across);
  between(upper, lower, down)
}

// The row of `t` at the place `y`, as `four` gives its pixels. The result
// has one row.
function (t: Tile) line(y: i32): Tile {
  let (first, next) = ((y >> 16) * (t.width + 1), t.width + 1);
  let down = __i32x4_splat((y & 65535) + 128 >> 8);
  let pixels = __alloc_i32((t.width + 4) / 4 * 4);
  for i in 0..pixels.len() / 4 {
    let col = __i32x4_of(4 * i, 4 * i + 1, 4 * i + 2, 4 * i + 3);
    let k = __i32x4_splat(first) + __i32x4_min(col, __i32x4_splat(t.width));
    pixels = __i32x4_with_elems(pixels, 4 * i, between(t.pixels_at(k, 0), t.pixels_at(k, next), down));
  }
  Tile { width: t.width, height: 1, pixels: pixels }
}

// The 4 pixels at the places `x` of the first row of `t`.
@inline
function (t: Tile) across(x: i32x4): i32x4 {
  let first = __i32x4_shr(x, 16);
  let part = __i32x4_shr(__i32x4_and(x, __i32x4_splat(65535)) + __i32x4_splat(128), 8);
  between(t.pixels_at(first, 0), t.pixels_at(first, 1), part)
}

// The places `x` after a step of `step` in a side of `all` parts.
@inline
function round_by(x: i32x4, step: i32x4, all: i32x4): i32x4 {
  let next = x + step;
  __i32x4_select(next, next - all, __i32x4_lt(next, all))
}

// `row` with the pixels of `t` from the place (u, v), where `m` moves a
// point of the picture to the tile. `row` has a count of pixels that is a
// multiple of 4. A row with a step of one pixel of the tile repeats.
function (t: Tile) row(own row: u8[], u: f64, v: f64, m: vector.Matrix): u8[] {
  let (w, h) = (t.width, t.height);
  let x = __i32x4_of(wrapped(u, w), wrapped(u + m.a, w), wrapped(u + 2.0 * m.a, w), wrapped(u + 3.0 * m.a, w));
  let y = __i32x4_of(wrapped(v, h), wrapped(v + m.b, h), wrapped(v + 2.0 * m.b, h), wrapped(v + 3.0 * m.b, h));
  let across = __i32x4_splat(wrapped(4.0 * m.a, w));
  let down = __i32x4_splat(wrapped(4.0 * m.b, h));
  let wide = __i32x4_splat(w << 16);
  let high = __i32x4_splat(h << 16);
  let repeats = w >= 4 && wrapped(m.a, w) == 65536 && wrapped(m.b, h) == 0;
  let end = if repeats { row.len().min(4 * w + 15) / 16 } else { row.len() / 16 };
  if m.b == 0.0 && w < 4 * end {
    let line = t.line(__i32x4_lane(y, 0));
    for i in 0..end {
      row = __i32x4_with(row, 16 * i, line.across(x));
      x = round_by(x, across, wide);
    }
  } else {
    for i in 0..end {
      row = __i32x4_with(row, 16 * i, t.four(x, y));
      x = round_by(x, across, wide);
      y = round_by(y, down, high);
    }
  }
  for i in end..row.len() / 16 {
    row = __u8x16_with(row, 16 * i, __u8x16_load_view(row, 16 * i - 4 * w));
  }
  row
}

// `out` with the tile `t` over the pixels of the mask `m`, which is in the
// rectangle of `clip`. `back` moves a point of the picture to the pixels of
// the tile. The picture has `w` pixels in a row, and `alpha` is from 0 to
// 255.
pub function tiled(own out: u8[], w: i32, m: vector.Mask, clip: Clip, t: Tile, back: vector.Matrix, alpha: i32): u8[] {
  let colours = __alloc_u8((4 * m.width + 15) / 16 * 16);
  for row in 0..m.height {
    let (u, v) = back.apply(m.left as f64 + 0.5, (m.top + row) as f64 + 0.5);
    colours = t.row(colours, u - 0.5, v - 0.5, back);
    out = row_layered(out, w, m, row, colours, clip, alpha);
  }
  out
}

// The clip `c` with only the pixels that are also in the rectangle `box`.
pub function within(c: Clip, box: vector.Region): Clip {
  if c.all {
    return clip_of(box);
  }
  let left = c.mask.left.max(box.left);
  let top = c.mask.top.max(box.top);
  let width = ((c.mask.left + c.mask.width).min(box.left + box.width) - left).max(0);
  let height = ((c.mask.top + c.mask.height).min(box.top + box.height) - top).max(0);
  narrowed(c, clip_of(vector.Region { left: left, top: top, width: width, height: height }).mask)
}

// `out` with the pixel of `layer` whose bytes start at `from` over the
// pixel whose bytes start at `i`. The part `a` of 255 parts of the pixel
// of `layer` has effect. Its levels are multiplied by its alpha.
@inline
function pixel_layered(own out: u8[], i: i32, layer: [u8], from: i32, a: i32): u8[] {
  if layer[from + 3] == 0u8 {
    return out;
  }
  let less = 255 - (layer[from + 3] as i32 * a + 127) / 255;
  for k in 0..4 {
    out = out.with(i + k, ((out[i + k] as i32 * less + layer[from + k] as i32 * a + 127) / 255).min(255) as u8);
  }
  out
}

// The 8 levels `under` with the levels `part` of a layer over them, as
// `pixel_layered` gives them. Each lane of `cover` has the alpha of the
// pixel of the level, and each lane of `a` has the part of the pixel.
@inline
function layered_lanes(under: u16x8, cover: u16x8, part: u16x8, a: u16x8): u16x8 {
  let half = __u16x8_splat(127);
  let less = __u16x8_splat(255) - by_255(cover * a + half);
  by_255(__u16x8_min(under * less + part * a + half, __u16x8_splat(65152)))
}

// `out` with the 4 pixels `layer` over the 4 pixels whose bytes start at
// `i`. The first 4 lanes of `cover` have the coverage of the pixels, and
// each lane of `weight` has the alpha of the layer.
@inline
function four_layered(own out: u8[], i: i32, layer: u8x16, cover: u8x16, weight: u16x8): u8[] {
  if __u8x16_bitmask(__u8x16_ne(layer, __u8x16_splat(0u8))) == 0 {
    return out;
  }
  let half = __u16x8_splat(127);
  let a = __u8x16_swizzle(layer, __u8x16_of(3u8, 3u8, 3u8, 3u8, 7u8, 7u8, 7u8, 7u8, 11u8, 11u8, 11u8, 11u8, 15u8, 15u8, 15u8, 15u8));
  let c = __u8x16_swizzle(cover, __u8x16_of(0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 2u8, 2u8, 2u8, 2u8, 3u8, 3u8, 3u8, 3u8));
  let d = __u8x16_load_view(out, i);
  let lo = layered_lanes(__u8x16_widen_lo(d), __u8x16_widen_lo(a), __u8x16_widen_lo(layer), by_255(__u8x16_widen_lo(c) * weight + half));
  let hi = layered_lanes(__u8x16_widen_hi(d), __u8x16_widen_hi(a), __u8x16_widen_hi(layer), by_255(__u8x16_widen_hi(c) * weight + half));
  __u8x16_with(out, i, __u16x8_narrow(lo, hi))
}

// `out` with the pixels `layer` over the pixels of the row `row` of the
// mask `m`. This is `row_painted` for pixels whose levels are multiplied
// by their alpha.
pub function row_layered(own out: u8[], w: i32, m: vector.Mask, row: i32, layer: [u8], clip: Clip, alpha: i32): u8[] {
  let y = m.top + row;
  let to = 4 * (y * w + m.left);
  let from = row * m.width;
  let weight = __u16x8_splat(alpha);
  let col = 0;
  while clip.all && col + 4 <= m.width && from + col + 16 <= m.coverage.len() {
    let cover = __u8x16_load_view(m.coverage, from + col);
    if (__u8x16_bitmask(__u8x16_ne(cover, __u8x16_splat(0u8))) & 15) != 0 {
      let four = __u8x16_load_view(layer, 4 * col);
      if is_opaque(four, cover, alpha) {
        out = __u8x16_with(out, to + 4 * col, four);
      } else {
        out = four_layered(out, to + 4 * col, four, cover, weight);
      }
    }
    col += 4;
  }
  for x in col..m.width {
    let a = ((m.coverage[from + x] as i32 * alpha + 127) / 255 * clip_at(clip, m.left + x, y) + 127) / 255;
    if a != 0 {
      out = pixel_layered(out, to + 4 * x, layer, 4 * x, a);
    }
  }
  out
}

// `out` with the picture `layer` over it, in the rectangle `box`. The two
// have `w` pixels in a row. `alpha` is the alpha of the layer, and `clip`
// has the part of each pixel of the box that the layer can change.
pub function layered(own out: u8[], layer: [u8], w: i32, box: vector.Region, clip: Clip, alpha: i32): u8[] {
  let full = __u8x16_splat(255u8);
  let weight = __u16x8_splat(alpha);
  for y in box.top..box.top + box.height {
    let first = box.left;
    let end = box.left + box.width;
    while clip.all && first + 4 <= end {
      let i = 4 * (y * w + first);
      out = four_layered(out, i, __u8x16_load_view(layer, i), full, weight);
      first += 4;
    }
    for x in first..end {
      let i = 4 * (y * w + x);
      out = pixel_layered(out, i, layer, i, (alpha * clip_at(clip, x, y) + 127) / 255);
    }
  }
  out
}

// The clip `c` with only the part of each pixel that is also in the mask
// `m`. The mask is in the rectangle of `c`.
pub function narrowed(c: Clip, m: vector.Mask): Clip {
  if c.all {
    return Clip { all: false, mask: m };
  }
  let coverage = m.coverage;
  for row in 0..m.height {
    for col in 0..m.width {
      let i = row * m.width + col;
      let both = (coverage[i] as i32 * clip_at(c, m.left + col, m.top + row) + 127) / 255;
      coverage = coverage.with(i, both as u8);
    }
  }
  Clip { all: false, mask: vector.Mask { left: m.left, top: m.top, width: m.width, height: m.height, coverage: coverage } }
}

// The circles on the way from one circle to an other. The circle at the
// place 0 has the center (x, y) and the radius `start`. `dx`, `dy` and
// `grow` are the changes to the circle at the place 1. `part` is 1 divided
// by `size`, the square of the distance of the centers without the square
// of `grow`.
pub struct Rings { x: f64, y: f64, start: f64, dx: f64, dy: f64, grow: f64, size: f64, part: f64 }

// The circles between two circles. `c` has the center and the radius of
// the circle at the place 0, and of the circle at the place 1.
pub function rings(c: [f64]): Rings {
  let (dx, dy, grow) = (c[3] - c[0], c[4] - c[1], c[5] - c[2]);
  let size = dx * dx + dy * dy - grow * grow;
  Rings { x: c[0], y: c[1], start: c[2], dx: dx, dy: dy, grow: grow, size: size, part: 1.0 / size }
}

// The radius of the circle at the place `t`.
@inline
pub function (r: Rings) radius(t: f64): f64 {
  r.start + t * r.grow
}

// True when the first circle is in the last circle. Each point is then on
// one circle only.
pub function (r: Rings) nested(): bool {
  r.size < 0.0 && r.grow > 0.0
}

// The places whose circles have the 2 points (u, v) on them, for circles
// that are nested.
@inline
function (r: Rings) pair(u: f64x2, v: f64x2): f64x2 {
  let px = u - __f64x2_splat(r.x);
  let py = v - __f64x2_splat(r.y);
  let b = px * __f64x2_splat(r.dx) + py * __f64x2_splat(r.dy) + __f64x2_splat(r.start * r.grow);
  let k = px * px + py * py - __f64x2_splat(r.start * r.start);
  (b - __f64x2_sqrt(b * b - __f64x2_splat(r.size) * k)) * __f64x2_splat(r.part)
}

// The places of 4 points in a row, for circles that are nested. The first
// point is (u, v), and (du, dv) is the way from each point to the next.
@inline
pub function (r: Rings) four(u: f64, v: f64, du: f64, dv: f64): f32x4 {
  let us = __f64x2_of(u, u + du);
  let vs = __f64x2_of(v, v + dv);
  __f32x4_pack(r.pair(us, vs), r.pair(us + __f64x2_splat(2.0 * du), vs + __f64x2_splat(2.0 * dv)))
}

// The places whose circles have the point (u, v) on them, with the greater
// place first. A place that does not exist is not a number.
@inline
pub function (r: Rings) at(u: f64, v: f64): (f64, f64) {
  let (px, py) = (u - r.x, v - r.y);
  // The point is on the circle of `t` when size * t * t - 2 * b * t + k is 0.
  let b = px * r.dx + py * r.dy + r.start * r.grow;
  let k = px * px + py * py - r.start * r.start;
  if r.size == 0.0 {
    let none = 0.0 / 0.0;
    return (if b == 0.0 { none } else { k / (2.0 * b) }, none);
  }
  let root = (b * b - r.size * k).sqrt();
  let (first, second) = ((b + root) * r.part, (b - root) * r.part);
  if r.size > 0.0 { (first, second) } else { (second, first) }
}
```

### Images over pixels

```fern
<<images over pixels>>=
// The samples of an image, row after row from its top. `data` has
// `parts` bytes for each sample: one gray level, or a red, a green and a
// blue. A stencil has 0 parts, and it paints the colour of the fill.
// `alpha` has one byte for each sample, and it is empty when each sample
// is opaque. `smooth` is true for an image with `Interpolate`.
pub struct Samples { width: i32, height: i32, parts: i32, data: u8[], alpha: u8[], smooth: bool }

@inline
pub function no_samples(): Samples {
  Samples { width: 0, height: 0, parts: 0, data: [], alpha: [], smooth: false }
}

// `sums` with the sums of the columns of `rows` rows of `plane`. A row has
// `count` bytes, and the first row starts at the byte `row`. `sums` gets a
// sum of 16 bits for each column, with the low byte of the sum first.
function columns_summed(own sums: u8[], plane: [u8], row: i32, count: i32, rows: i32): u8[] {
  for i in 0..count / 16 {
    let low = __u16x8_splat(0);
    let high = __u16x8_splat(0);
    for j in 0..rows {
      let v = __u8x16_load_view(plane, row + j * count + 16 * i);
      low += __u8x16_widen_lo(v);
      high += __u8x16_widen_hi(v);
    }
    sums = __u16x8_with(__u16x8_with(sums, 32 * i, low), 32 * i + 16, high);
  }
  for i in count / 16 * 16..count {
    let sum = 0;
    for j in 0..rows {
      sum += plane[row + j * count + i] as i32;
    }
    sums = sums.with(2 * i, (sum % 256) as u8).with(2 * i + 1, (sum / 256) as u8);
  }
  sums
}

// The sum of 16 bits at the place `i` of `sums`.
@inline
function sum_at(sums: [u8], i: i32): i32 {
  sums[2 * i] as i32 + sums[2 * i + 1] as i32 * 256
}

// The count of the bits of a shift that divides by `count`, or -1 when
// `count` is not a power of two.
function shift_of(count: i32): i32 {
  let bits = 0;
  while count > 1 && count % 2 == 0 {
    count /= 2;
    bits += 1;
  }
  if count == 1 { bits } else { -1 }
}

// The mean of `count` bytes with the sum `sum`, to the nearest number.
// `shift` is as `shift_of` gives it for `count`.
@inline
function mean_of(sum: i32, count: i32, shift: i32): u8 {
  let rounded = sum + count / 2;
  (if shift >= 0 { rounded >> shift } else { rounded / count }) as u8
}

// `out` with the means of the blocks from `first` to before `end` of one
// row, from the byte `to`. `sums` has the sums of `rows` rows of samples
// of `n` bytes. A block has `cols` samples, and the first sample of the
// block `x` is the sample `x * kx`.
function block_means(own out: u8[], to: i32, sums: [u8], n: i32, kx: i32, cols: i32, rows: i32, first: i32, end: i32): u8[] {
  let (count, shift) = (rows * cols, shift_of(rows * cols));
  for x in first..end {
    for k in 0..n {
      let sum = 0;
      for step in 0..cols {
        sum += sum_at(sums, n * (x * kx + step) + k);
      }
      out = out.with(to + n * x + k, mean_of(sum, count, shift));
    }
  }
  out
}

// `sums` with the sum of each two sums of its first `count` sums, at the
// place of the first of the two. `count` is a multiple of 16, and each new
// sum has 16 bits at most.
function pairs_summed(own sums: u8[], count: i32): u8[] {
  let low = __u32x4_splat(65535u32);
  for i in 0..count / 16 {
    let a = __u32x4_load_view(sums, 32 * i);
    let b = __u32x4_load_view(sums, 32 * i + 16);
    let front = __u32x4_and(a, low) + __u32x4_shr(a, 16);
    let back = __u32x4_and(b, low) + __u32x4_shr(b, 16);
    sums = __u16x8_with(sums, 16 * i, __u32x4_narrow(front, back));
  }
  sums
}

// `out` with the means of the first `count` sums of `sums`, from the byte
// `to`. A mean is a sum plus `half`, shifted right by `shift` bits.
// `count` is a multiple of 16.
function means_stored(own out: u8[], to: i32, sums: [u8], count: i32, half: i32, shift: i32): u8[] {
  let add = __u16x8_splat(half as u16);
  for i in 0..count / 16 {
    let a = __u16x8_shr(__u16x8_load_view(sums, 32 * i) + add, shift);
    let b = __u16x8_shr(__u16x8_load_view(sums, 32 * i + 16) + add, shift);
    out = __u8x16_with(out, to + 16 * i, __u16x8_narrow(a, b));
  }
  out
}

// The count of the first samples of a row whose means `wide_means` can
// make. `w` is the count of the samples of one byte of the row, and a
// block has `kx` samples of `rows` rows. The sum of a block must have 16
// bits at most, and its count of samples must be a power of two.
function wide_samples(n: i32, w: i32, kx: i32, rows: i32): i32 {
  if n != 1 || kx < 2 || rows * kx > 256 || shift_of(kx) < 0 || shift_of(rows) < 0 {
    return 0;
  }
  w / (16 * kx) * 16 * kx
}

// `out` with the means of the blocks of the first `count` sums of `sums`,
// from the byte `to`, and `sums` with other numbers at those sums. `count`
// is as `wide_samples` gives it.
function wide_means(own out: u8[], to: i32, own sums: u8[], count: i32, kx: i32, rows: i32): (u8[], u8[]) {
  let left = count;
  while left > count / kx {
    sums = pairs_summed(sums, left);
    left /= 2;
  }
  (means_stored(out, to, sums, left, rows * kx / 2, shift_of(rows * kx)), sums)
}

// `out` with one row of means from the byte `to`. `sums` has the sums of
// `rows` rows of `w` samples of `n` bytes, and each `kx` samples make one
// mean for each of the `n` bytes. The last block can have fewer samples.
// The result has `sums` too, with other numbers.
function row_means(own out: u8[], to: i32, own sums: u8[], n: i32, w: i32, kx: i32, rows: i32): (u8[], u8[]) {
  let (full, wide) = (w / kx, wide_samples(n, w, kx, rows));
  out = block_means(out, to, sums, n, kx, kx, rows, wide / kx, full);
  if w % kx != 0 {
    out = block_means(out, to, sums, n, kx, w % kx, rows, full, full + 1);
  }
  if wide == 0 { (out, sums) } else { wide_means(out, to, sums, wide, kx, rows) }
}

// The plane `plane` of `w` by `h` samples of `n` bytes, with one sample
// for each block of `kx` columns and `ky` rows: the mean of the block.
// `ky` is 64 at most, so the sum of a column of a block has 16 bits.
function reduced_plane(plane: [u8], n: i32, w: i32, h: i32, kx: i32, ky: i32): u8[] {
  let (width, height) = ((w + kx - 1) / kx, (h + ky - 1) / ky);
  let out = __alloc_u8(n * width * height);
  let sums = __alloc_u8(2 * n * w);
  for y in 0..height {
    let rows = ky.min(h - y * ky);
    sums = columns_summed(sums, plane, n * y * ky * w, n * w, rows);
    let (next, used) = row_means(out, n * y * width, sums, n, w, kx, rows);
    out = next;
    sums = used;
  }
  out
}

// The sums for the sample `x` of one row of blocks: the alpha, and each
// byte of colour times its alpha. `rows` is the count of the rows of the
// block, and its first row starts at the sample `at` of `s`.
function block_sums(s: Samples, at: i32, x: i32, kx: i32, rows: i32): i32[] {
  let sums = __alloc_i32(s.parts + 1);
  for j in 0..rows {
    for step in 0..kx.min(s.width - x * kx) {
      let i = at + j * s.width + x * kx + step;
      let a = s.alpha[i] as i32;
      sums = sums.with(s.parts, sums[s.parts] + a);
      for k in 0..s.parts {
        sums = sums.with(k, sums[k] + s.data[s.parts * i + k] as i32 * a);
      }
    }
  }
  sums
}

// The colours of `s`, which has an alpha, with one sample for each block
// of `kx` columns and `ky` rows. A sample with more alpha has more of the
// mean of the block.
function reduced_colors(s: Samples, kx: i32, ky: i32): u8[] {
  let (width, height) = ((s.width + kx - 1) / kx, (s.height + ky - 1) / ky);
  let out = __alloc_u8(s.parts * width * height);
  for y in 0..height {
    let rows = ky.min(s.height - y * ky);
    for x in 0..width {
      let sums = block_sums(s, y * ky * s.width, x, kx, rows);
      let all = sums[s.parts];
      for k in 0..s.parts {
        out = out.with(s.parts * (y * width + x) + k, (if all == 0 { 0 } else { (sums[k] + all / 2) / all }) as u8);
      }
    }
  }
  out
}

// `s` with one sample for each block of `kx` columns and `ky` rows.
function (s: Samples) reduced(kx: i32, ky: i32): Samples {
  let (width, height) = ((s.width + kx - 1) / kx, (s.height + ky - 1) / ky);
  if s.alpha.len() == 0 {
    return Samples { width: width, height: height, parts: s.parts, data: reduced_plane(s.data, s.parts, s.width, s.height, kx, ky), alpha: [], smooth: s.smooth };
  }
  let alpha = reduced_plane(s.alpha, 1, s.width, s.height, kx, ky);
  Samples { width: width, height: height, parts: s.parts, data: if s.parts == 0 { s.data } else { reduced_colors(s, kx, ky) }, alpha: alpha, smooth: s.smooth }
}

// The count of the samples of one block: the largest power of two that
// is not more than `ratio`, and 64 at most. `count` is the count of the
// samples of the image in that direction.
function block_of(ratio: f64, count: i32): i32 {
  let k = 1;
  while k < 64 && (2 * k) as f64 <= ratio && k < count {
    k = 2 * k;
  }
  k
}

// `s` with fewer samples: less than two columns and less than two rows
// for each pixel. `across` and `down` are the counts of the columns and
// of the rows of `s` for each pixel.
function shrunk(own s: Samples, across: f64, down: f64): Samples {
  while across >= 2.0 && s.width > 1 || down >= 2.0 && s.height > 1 {
    let (kx, ky) = (block_of(across, s.width), block_of(down, s.height));
    s = s.reduced(kx, ky);
    across /= kx as f64;
    down /= ky as f64;
  }
  s
}

// The number of the column of `count` columns at the place `u`. A place
// outside the image has the nearest column.
@inline
function column_at(u: f64, count: i32): i32 {
  if u > 0.0 { (u.min(16777216.0) as i32).min(count - 1) } else { 0 }
}

// How the module finds the sample of a pixel. `to` moves a point of the
// picture to a column and a row of `s`. `flat` is the colour of a
// stencil. `taps` is 1 for the sample at the middle of a pixel, and 2 for
// the mean of four places in the pixel. It is 4 for a colour between the
// four samples about the middle of the pixel.
struct Lookup { s: Samples, to: vector.Matrix, flat: Color, taps: i32 }

// The two samples about the place `u` of `count` samples, and the part of
// the second of them from 0 to 256. The middle of the sample `i` is at
// `i` + 0.5. A place that is not between two middles has the nearest
// sample two times.
@inline
function near(u: f64, count: i32): (i32, i32, i32) {
  let t = if u > 0.0 { u.min(count as f64) - 0.5 } else { 0.0 - 0.5 };
  let low = t.floor();
  let first = low as i32;
  (first.max(0), (first + 1).min(count - 1), ((t - low) * 256.0) as i32)
}

// The level between four levels. `a` and `b` are in one row, and `c` and
// `d` are below them. `wx` is the part of `b` and of `d` from 0 to 256,
// and `wy` is the part of `c` and of `d`.
@inline
function level_between(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): i32 {
  (a * (256 - wx) + b * wx) * (256 - wy) + (c * (256 - wx) + d * wx) * wy + 32768 >> 16
}

// The number of the sample of the image of `l` at the point (px, py) of
// the picture.
@inline
function (l: Lookup) at(px: f64, py: f64): i32 {
  let column = column_at(l.to.a * px + l.to.c * py + l.to.e, l.s.width);
  column_at(l.to.b * px + l.to.d * py + l.to.f, l.s.height) * l.s.width + column
}

// The colour of the sample `i` of the image of `l`.
@inline
function (l: Lookup) color(i: i32): Color {
  if l.s.parts == 1 {
    let v = l.s.data[i] as i32;
    return Color { r: v, g: v, b: v, none: false };
  }
  if l.s.parts == 0 {
    return l.flat;
  }
  Color { r: l.s.data[3 * i] as i32, g: l.s.data[3 * i + 1] as i32, b: l.s.data[3 * i + 2] as i32, none: false }
}

// The alpha of the sample `i` of the image of `l`.
@inline
function (l: Lookup) alpha(i: i32): i32 {
  if l.s.alpha.len() == 0 { 255 } else { l.s.alpha[i] as i32 }
}

// The colour and the alpha of the mean of the samples `a`, `b`, `c` and
// `d` of the image of `l`, which has an alpha. A sample with more alpha
// has more of the mean.
function (l: Lookup) weighted(a: i32, b: i32, c: i32, d: i32): (Color, i32) {
  let (red, green, blue, all) = (0, 0, 0, 0);
  for i in [a, b, c, d] {
    let (color, part) = (l.color(i), l.alpha(i));
    red += color.r * part;
    green += color.g * part;
    blue += color.b * part;
    all += part;
  }
  if all == 0 {
    return (black(), 0);
  }
  (Color { r: (red + all / 2) / all, g: (green + all / 2) / all, b: (blue + all / 2) / all, none: false }, (all + 2) / 4)
}

// The colour and the alpha of the mean of the samples `a`, `b`, `c` and
// `d` of the image of `l`.
@inline
function (l: Lookup) mean(a: i32, b: i32, c: i32, d: i32): (Color, i32) {
  if l.s.alpha.len() != 0 {
    return l.weighted(a, b, c, d);
  }
  let data = l.s.data;
  if l.s.parts == 1 {
    let v = (data[a] as i32 + data[b] as i32 + data[c] as i32 + data[d] as i32 + 2) / 4;
    return (Color { r: v, g: v, b: v, none: false }, 255);
  }
  let red = (data[3 * a] as i32 + data[3 * b] as i32 + data[3 * c] as i32 + data[3 * d] as i32 + 2) / 4;
  let green = (data[3 * a + 1] as i32 + data[3 * b + 1] as i32 + data[3 * c + 1] as i32 + data[3 * d + 1] as i32 + 2) / 4;
  let blue = (data[3 * a + 2] as i32 + data[3 * b + 2] as i32 + data[3 * c + 2] as i32 + data[3 * d + 2] as i32 + 2) / 4;
  (Color { r: red, g: green, b: blue, none: false }, 255)
}

// The colour between the samples `a`, `b`, `c` and `d` of the image of
// `l`, which has no alpha. `wx` and `wy` are as in `level_between`.
@inline
function (l: Lookup) blend(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): Color {
  let (p, q, r, s) = (l.color(a), l.color(b), l.color(c), l.color(d));
  Color { r: level_between(p.r, q.r, r.r, s.r, wx, wy), g: level_between(p.g, q.g, r.g, s.g, wx, wy), b: level_between(p.b, q.b, r.b, s.b, wx, wy), none: false }
}

// The mean of the levels `a`, `b`, `c` and `d`, where each level has a
// part. `all` is the sum of the parts, and it is not 0.
@inline
function parted(a: i32, b: i32, c: i32, d: i32, parts: [i32], all: i32): i32 {
  let sum = a as i64 * (parts[0] as i64) + b as i64 * (parts[1] as i64) + c as i64 * (parts[2] as i64) + d as i64 * (parts[3] as i64);
  ((sum + (all / 2) as i64) / (all as i64)) as i32
}

// `blend` for an image with an alpha, and the alpha between the samples.
// A sample with more alpha has more of the colour.
function (l: Lookup) blend_alpha(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): (Color, i32) {
  let parts = [(256 - wx) * (256 - wy) * l.alpha(a), wx * (256 - wy) * l.alpha(b), (256 - wx) * wy * l.alpha(c), wx * wy * l.alpha(d)];
  let all = parts[0] + parts[1] + parts[2] + parts[3];
  if all == 0 {
    return (black(), 0);
  }
  let (p, q, r, s) = (l.color(a), l.color(b), l.color(c), l.color(d));
  (Color { r: parted(p.r, q.r, r.r, s.r, parts, all), g: parted(p.g, q.g, r.g, s.g, parts, all), b: parted(p.b, q.b, r.b, s.b, parts, all), none: false }, all + 32768 >> 16)
}

// The colour and the alpha between the samples `a`, `b`, `c` and `d` of
// the image of `l`.
@inline
function (l: Lookup) four(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): (Color, i32) {
  if l.s.alpha.len() == 0 {
    return (l.blend(a, b, c, d, wx, wy), 255);
  }
  l.blend_alpha(a, b, c, d, wx, wy)
}

// The colour and the alpha between the samples about the point (px, py)
// of the picture.
function (l: Lookup) about(px: f64, py: f64): (Color, i32) {
  let (left, right, wx) = near(l.to.a * px + l.to.c * py + l.to.e, l.s.width);
  let (above, below, wy) = near(l.to.b * px + l.to.d * py + l.to.f, l.s.height);
  let w = l.s.width;
  l.four(above * w + left, above * w + right, below * w + left, below * w + right, wx, wy)
}

// The colour and the alpha of the image of `l` at the pixel (x, y).
function (l: Lookup) pixel(x: i32, y: i32): (Color, i32) {
  if l.taps == 4 {
    return l.about(x as f64 + 0.5, y as f64 + 0.5);
  }
  if l.taps == 1 {
    let i = l.at(x as f64 + 0.5, y as f64 + 0.5);
    return (l.color(i), l.alpha(i));
  }
  let (left, top) = (x as f64 + 0.25, y as f64 + 0.25);
  l.mean(l.at(left, top), l.at(left + 0.5, top), l.at(left, top + 0.5), l.at(left + 0.5, top + 0.5))
}

// `out` with the colour `c` over the pixel (x, y), with the alpha `a` of
// a sample. `cover` is the coverage of the mask at the pixel.
@inline
pub function sampled(own out: u8[], w: i32, x: i32, y: i32, c: Color, a: i32, cover: i32, clip: Clip, alpha: i32): u8[] {
  if cover == 255 && alpha == 255 && clip.all {
    return over(out, 4 * (y * w + x), c, a);
  }
  let part = (cover * clip_at(clip, x, y) * alpha + 32512) / 65025;
  over(out, 4 * (y * w + x), c, (part * a + 127) / 255)
}

// `out` with the image of `l` over the pixels of the mask `m`, which is
// in the rectangle of `clip`. The picture has `w` pixels in a row.
function pictured(own out: u8[], w: i32, m: vector.Mask, clip: Clip, l: Lookup, alpha: i32): u8[] {
  for row in 0..m.height {
    let y = m.top + row;
    for col in 0..m.width {
      let cover = m.coverage[row * m.width + col] as i32;
      if cover != 0 {
        let (c, a) = l.pixel(m.left + col, y);
        out = sampled(out, w, m.left + col, y, c, a, cover, clip, alpha);
      }
    }
  }
  out
}

// `columns_of` for a colour between samples: the two columns about the
// middle of each column of pixels, and the part of the second of them.
function columns_about(l: Lookup, m: vector.Mask): (i32[], i32[]) {
  let (out, parts) = (__alloc_i32(2 * m.width), __alloc_i32(m.width));
  for col in 0..m.width {
    let (left, right, wx) = near(l.to.a * ((m.left + col) as f64 + 0.5) + l.to.e, l.s.width);
    out = out.with(2 * col, left).with(2 * col + 1, right);
    parts = parts.with(col, wx);
  }
  (out, parts)
}

// The columns of the image of `l` for the columns of the mask `m`: two
// for each column of pixels, at 1/4 and at 3/4 of the pixel. An image
// with one place for each pixel has the column at the middle two times.
// The second result is empty when `l` has no colour between samples.
function columns_of(l: Lookup, m: vector.Mask): (i32[], i32[]) {
  if l.taps == 4 {
    return columns_about(l, m);
  }
  let out = __alloc_i32(2 * m.width);
  let half = if l.taps == 1 { 0.0 } else { 0.25 };
  for col in 0..m.width {
    let middle = (m.left + col) as f64 + 0.5;
    out = out.with(2 * col, column_at(l.to.a * (middle - half) + l.to.e, l.s.width)).with(2 * col + 1, column_at(l.to.a * (middle + half) + l.to.e, l.s.width));
  }
  (out, [])
}

// The rows of the samples for one row of pixels of `pictured_upright`:
// the first sample of the row at 1/4 of the pixel, and of the row at 3/4.
// `columns` and `parts` are as `columns_of` gives them. For a colour
// between samples, the rows are the two about the middle of the pixel,
// and `part` is the part of the second of them.
struct Rows { columns: i32[], parts: i32[], above: i32, below: i32, part: i32 }

// The first sample of each of the two rows of the image of `l` for a row
// of pixels with its middle at `middle`, and the `part` of `Rows`.
function (l: Lookup) rows_at(middle: f64): (i32, i32, i32) {
  if l.taps == 4 {
    let (above, below, wy) = near(l.to.d * middle + l.to.f, l.s.height);
    return (above * l.s.width, below * l.s.width, wy);
  }
  let half = if l.taps == 1 { 0.0 } else { 0.25 };
  (column_at(l.to.d * (middle - half) + l.to.f, l.s.height) * l.s.width, column_at(l.to.d * (middle + half) + l.to.f, l.s.height) * l.s.width, 0)
}

// The colour and the alpha of the image of `l` at the column `col` of a
// row of pixels.
@inline
function (l: Lookup) sample(at: Rows, col: i32): (Color, i32) {
  let (left, right) = (at.columns[2 * col], at.columns[2 * col + 1]);
  if l.taps == 1 {
    return (l.color(at.above + left), l.alpha(at.above + left));
  }
  if l.taps == 4 {
    return l.four(at.above + left, at.above + right, at.below + left, at.below + right, at.parts[col], at.part);
  }
  l.mean(at.above + left, at.above + right, at.below + left, at.below + right)
}

// A row of an image as the pixels of a row see it: for each byte of
// colour of each of the pixels, 256 times the level between its two
// columns, as two bytes with the low byte first. `row` is the first sample
// of the row of the image, or -1 for no row. `wide` has room for 8
// numbers more.
struct Wide { row: i32, wide: u8[] }

// `w` for the row of the image with the first sample `row`. `data` has
// the samples of a gray image, and the row has `width` pixels.
function widened(own w: Wide, data: [u8], at: Rows, row: i32, width: i32): Wide {
  if w.row == row {
    return w;
  }
  let Wide { row: _, wide } = w;
  for col in 0..width {
    let wx = at.parts[col];
    let v = data[row + at.columns[2 * col]] as i32 * (256 - wx) + data[row + at.columns[2 * col + 1]] as i32 * wx;
    wide = wide.with(2 * col, (v & 255) as u8).with(2 * col + 1, (v >> 8) as u8);
  }
  Wide { row: row, wide: wide }
}

// `widened` for an image with three bytes for each sample. A step reads
// 16 bytes at a sample and writes 8 numbers, of which the first three are
// those of the pixel. `data` thus has 16 bytes or more after each sample
// of the row.
function widened_colours(own w: Wide, data: [u8], at: Rows, row: i32, width: i32): Wide {
  if w.row == row {
    return w;
  }
  let Wide { row: _, wide } = w;
  for col in 0..width {
    let wx = at.parts[col];
    let a = __u8x16_widen_lo(__u8x16_load_view(data, 3 * (row + at.columns[2 * col])));
    let b = __u8x16_widen_lo(__u8x16_load_view(data, 3 * (row + at.columns[2 * col + 1])));
    wide = __u16x8_with(wide, 6 * col, a * __u16x8_splat((256 - wx) as u16) + b * __u16x8_splat(wx as u16));
  }
  Wide { row: row, wide: wide }
}

// `levels` with the level between the rows `above` and `below` for each
// of `width` numbers. `part` is the part of `below` from 0 to 256. Each
// level is the number that `level_between` gives. A step is 8 numbers,
// and `levels` has room for 16 bytes more than the numbers.
function rows_between(own levels: u8[], above: [u8], below: [u8], part: i32, width: i32): u8[] {
  let up = __u32x4_splat((256 - part) as u32);
  let down = __u32x4_splat(part as u32);
  let half = __u32x4_splat(32768u32);
  for step in 0..(width + 7) / 8 {
    let a = __u16x8_load_view(above, 16 * step);
    let b = __u16x8_load_view(below, 16 * step);
    let low = __u32x4_shr(__u16x8_widen_lo(a) * up + __u16x8_widen_lo(b) * down + half, 16);
    let high = __u32x4_shr(__u16x8_widen_hi(a) * up + __u16x8_widen_hi(b) * down + half, 16);
    let v = __u32x4_narrow(low, high);
    levels = __u8x16_with(levels, 8 * step, __u16x8_narrow(v, v));
  }
  levels
}

// The arrays that `plain_row` uses again for each row. `levels` has room
// for the bytes of colour of a row and 16 bytes more. `first` and
// `second` are for an image with a colour between samples.
struct Spare { levels: u8[], first: Wide, second: Wide }

// `s` with the levels of a row of `width` pixels of an image with a
// colour between samples. `data` has the samples of `parts` bytes: 1 or
// 3. The row of the image that was below is frequently the row above for
// the next row of pixels, and `s` then keeps its numbers.
function spare_between(own s: Spare, data: [u8], parts: i32, at: Rows, width: i32): Spare {
  let Spare { levels, first, second } = s;
  let turned = second.row == at.above;
  let (one, two) = if turned { (second, first) } else { (first, second) };
  let above = if parts == 1 { widened(one, data, at, at.above, width) } else { widened_colours(one, data, at, at.above, width) };
  let below = if parts == 1 { widened(two, data, at, at.below, width) } else { widened_colours(two, data, at, at.below, width) };
  let next = rows_between(levels, above.wide, below.wide, at.part, parts * width);
  Spare { levels: next, first: above, second: below }
}

// `levels` with the gray level of each of the `width` pixels of a row.
// `data` has the samples of a gray image, and `taps` is as in `Lookup`.
function gray_row(own levels: u8[], data: [u8], at: Rows, width: i32, taps: i32): u8[] {
  if taps == 1 {
    for col in 0..width {
      levels = levels.with(col, data[at.above + at.columns[2 * col]]);
    }
    return levels;
  }
  for col in 0..width {
    let (left, right) = (at.columns[2 * col], at.columns[2 * col + 1]);
    let sum = data[at.above + left] as i32 + data[at.above + right] as i32 + data[at.below + left] as i32 + data[at.below + right] as i32;
    levels = levels.with(col, ((sum + 2) / 4) as u8);
  }
  levels
}

// `levels` with the three bytes of colour of each of the `width` pixels
// of a row. `data` has the samples of an image with three bytes for each
// sample, and `taps` is 1 or 2 as in `Lookup`. A step reads 16 bytes at a
// sample and writes 16 bytes, of which the first three are those of the
// pixel. `data` thus has 16 bytes or more after each sample of the rows.
function colour_row(own levels: u8[], data: [u8], at: Rows, width: i32, taps: i32): u8[] {
  if taps == 1 {
    for col in 0..width {
      levels = __u8x16_with(levels, 3 * col, __u8x16_load_view(data, 3 * (at.above + at.columns[2 * col])));
    }
    return levels;
  }
  let round = __u16x8_splat(2u16);
  for col in 0..width {
    let (left, right) = (3 * at.columns[2 * col], 3 * at.columns[2 * col + 1]);
    let top = __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.above + left)) + __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.above + right));
    let bottom = __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.below + left)) + __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.below + right));
    let v = __u16x8_shr(top + bottom + round, 2);
    levels = __u8x16_with(levels, 3 * col, __u16x8_narrow(v, v));
  }
  levels
}

// `levels` with the three bytes of colour of each of the `width` pixels
// of a row of the image of `l`, one pixel after the other.
function colour_few(own levels: u8[], l: Lookup, at: Rows, width: i32): u8[] {
  for col in 0..width {
    let (c, _) = l.sample(at, col);
    levels = levels.with(3 * col, c.r as u8).with(3 * col + 1, c.g as u8).with(3 * col + 2, c.b as u8);
  }
  levels
}

// True when the image of `l` has 16 bytes or more after each sample of
// the two rows of `at`. The image has three bytes for each sample.
@inline
function (l: Lookup) roomy(at: Rows): bool {
  3 * (at.above.max(at.below) + l.s.width) + 16 <= l.s.data.len()
}

// `s` with the bytes of colour of a row of `width` pixels of an image
// with three bytes for each sample, in its `levels`.
function spare_colours(own s: Spare, l: Lookup, at: Rows, width: i32): Spare {
  if l.taps == 4 && l.roomy(at) {
    return spare_between(s, l.s.data, 3, at, width);
  }
  let Spare { levels, first, second } = s;
  let next = if l.roomy(at) { colour_row(levels, l.s.data, at, width, l.taps) } else { colour_few(levels, l, at, width) };
  Spare { levels: next, first: first, second: second }
}

// `s` with the bytes of colour of a row of `width` pixels in its
// `levels`. The image of `l` has no alpha. A pixel has one byte for a
// gray image, and three bytes for an other image.
function spare_row(own s: Spare, l: Lookup, at: Rows, width: i32): Spare {
  if l.s.parts != 1 {
    return spare_colours(s, l, at, width);
  }
  if l.taps == 4 {
    return spare_between(s, l.s.data, 1, at, width);
  }
  let Spare { levels, first, second } = s;
  let next = gray_row(levels, l.s.data, at, width, l.taps);
  Spare { levels: next, first: first, second: second }
}

// `out` with 16 pixels from the byte `to`. Each pixel has all its paint,
// and its colour is the `parts` bytes of `levels` from the byte `from`
// and after: 1 byte for a gray pixel, or 3 bytes.
function levels_stored(own out: u8[], to: i32, levels: [u8], from: i32, parts: i32): u8[] {
  let full = __u8x16_of(0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8);
  let gray = __u8x16_of(0u8, 0u8, 0u8, 128u8, 1u8, 1u8, 1u8, 128u8, 2u8, 2u8, 2u8, 128u8, 3u8, 3u8, 3u8, 128u8);
  let colours = __u8x16_of(0u8, 1u8, 2u8, 128u8, 3u8, 4u8, 5u8, 128u8, 6u8, 7u8, 8u8, 128u8, 9u8, 10u8, 11u8, 128u8);
  for q in 0..4 {
    let v = __u8x16_load_view(levels, from + 4 * parts * q);
    out = __u8x16_with(out, to + 16 * q, __u8x16_or(__u8x16_swizzle(v, if parts == 1 { gray } else { colours }), full));
  }
  out
}

// True when the 16 pixels from the index `i` of the coverage `cov` have
// all their coverage.
@inline
function sixteen_full(cov: [u8], i: i32): bool {
  __u8x16_bitmask(__u8x16_eq(__u8x16_load_view(cov, i), __u8x16_splat(255u8))) == 65535
}

// How `pictured_upright` paints: the picture has `w` pixels in a row, and
// `alpha` is the alpha of the paint. `plain` tells that a pixel with all
// its coverage gets the colour of the image with no blend.
struct Sheet { w: i32, clip: Clip, alpha: i32, plain: bool }

// `out` with the image of `l` in the pixels of the row `row` of the mask
// `m`, from the column `col` to before the column `end`.
function pictured_few(own out: u8[], k: Sheet, m: vector.Mask, l: Lookup, at: Rows, row: i32, col: i32, end: i32): u8[] {
  let y = m.top + row;
  for x in col..end {
    let cover = m.coverage[row * m.width + x] as i32;
    if cover != 0 {
      let (c, a) = l.sample(at, x);
      out = sampled(out, k.w, m.left + x, y, c, a, cover, k.clip, k.alpha);
    }
  }
  out
}

// `out` with the image of `l` in the pixels of the row `row` of the mask
// `m`, for a plain paint. A step is 16 pixels, and 16 pixels with all
// their coverage are 4 writes. The result has `spare` too.
function plain_row(own out: u8[], own spare: Spare, k: Sheet, m: vector.Mask, l: Lookup, at: Rows, row: i32): (u8[], Spare) {
  let Spare { levels, first: one, second: two } = spare_row(spare, l, at, m.width);
  let first = 4 * ((m.top + row) * k.w + m.left);
  for step in 0..(m.width + 15) / 16 {
    let col = 16 * step;
    if col + 16 <= m.width && sixteen_full(m.coverage, row * m.width + col) {
      out = levels_stored(out, first + 4 * col, levels, l.s.parts * col, l.s.parts);
    } else {
      out = pictured_few(out, k, m, l, at, row, col, (col + 16).min(m.width));
    }
  }
  (out, Spare { levels: levels, first: one, second: two })
}

// The arrays for the rows of a plain paint of the image of `l` in the
// mask `m`.
function spare_of(l: Lookup, m: vector.Mask): Spare {
  let wide = if l.taps == 4 { 2 * l.s.parts * m.width + 16 } else { 0 };
  Spare { levels: __alloc_u8(3 * m.width + 16), first: Wide { row: -1, wide: __alloc_u8(wide) }, second: Wide { row: -1, wide: __alloc_u8(wide) } }
}

// A `Spare` with no array, for a paint that is not plain.
function no_spare(): Spare {
  Spare { levels: [], first: Wide { row: -1, wide: [] }, second: Wide { row: -1, wide: [] } }
}

// `pictured` for an image that the matrix does not turn: each row of
// pixels has two rows of samples, and each column has two columns.
function pictured_upright(own out: u8[], w: i32, m: vector.Mask, clip: Clip, l: Lookup, alpha: i32): u8[] {
  let (columns, parts) = columns_of(l, m);
  let k = Sheet { w: w, clip: clip, alpha: alpha, plain: l.s.parts != 0 && l.s.alpha.len() == 0 && alpha == 255 && clip.all };
  let spare = if k.plain { spare_of(l, m) } else { no_spare() };
  for row in 0..m.height {
    let (above, below, part) = l.rows_at((m.top + row) as f64 + 0.5);
    let at = Rows { columns: columns, parts: parts, above: above, below: below, part: part };
    if k.plain {
      let (next, used) = plain_row(out, spare, k, m, l, at, row);
      out = next;
      spare = used;
    } else {
      out = pictured_few(out, k, m, l, at, row, 0, m.width);
    }
  }
  out
}

// `out` with the image `s` over the unit square, and the mask of the
// paint. `out` has `w` by `h` pixels. `to` moves a point of the square to
// the picture. The first row of the samples is at the side of the square
// where y is 1. `flat` is the colour of a stencil, and `alpha` is from 0
// to 255.
pub function image(own out: u8[], w: i32, h: i32, clip: Clip, own s: Samples, to: vector.Matrix, flat: Color, alpha: i32): (u8[], vector.Mask) {
  let Some(back) = to.inverse() else {
    return (out, vector.Mask { left: 0, top: 0, width: 0, height: 0, coverage: [] });
  };
  let across = s.width as f64 * (back.a * back.a + back.c * back.c).sqrt();
  let down = s.height as f64 * (back.b * back.b + back.d * back.d).sqrt();
  let (width, height) = (s.width, s.height);
  let small = shrunk(s, across, down);
  let (sw, sh) = (small.width as f64, small.height as f64);
  let place = vector.Matrix { a: sw * back.a, b: 0.0 - sh * back.b, c: sw * back.c, d: 0.0 - sh * back.d, e: sw * back.e, f: sh * (1.0 - back.f) };
  let fine = across * sw > width as f64 || down * sh > height as f64;
  let taps = if fine { 2 } else if small.smooth && (across < 1.0 || down < 1.0) { 4 } else { 1 };
  let m = vector.fill(vector.path().rect(0.0, 0.0, 1.0, 1.0).transformed(to), vector.NonZero, region_of(clip, w, h));
  let l = Lookup { s: small, to: place, flat: flat, taps: taps };
  let next = if place.b == 0.0 && place.c == 0.0 { pictured_upright(out, w, m, clip, l, alpha) } else { pictured(out, w, m, clip, l, alpha) };
  (next, m)
}
```

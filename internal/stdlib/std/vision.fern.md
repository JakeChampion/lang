# Image kernels for a scanner

This module has the image kernels that a scanner of codes and of documents needs. It has a grey picture, two thresholds that divide its pixels into dark and light, the perspective transform between two quadrilaterals, and a color picture.

## Model

A `Gray` is a picture with one byte for each pixel, row by row. 0 is black and 255 is white. The luma plane of a camera frame is a `Gray`. `gray(width, height, pixels)` makes one and checks the number of pixels.

A `Mask` has one byte for each pixel: 255 for a dark pixel and 0 for a light pixel. A kernel reads 16 of these bytes as one `u8x16` value. `at(x, y)` reads one pixel, and a pixel outside the picture is light. `run_end(x, y, dark)` gives the column where a run of pixels of one color ends.

A `Levels` has a level of brightness for each block of a picture. A pixel below the level of its block is dark. `levels(g)` calculates each level from the brightness of the area around the block. Thus a shadow or a gradient of light does not change the result. `levels_global(g)` gives one level for the full picture. It is the better kernel for a picture with even light and large shapes.

`mask(g)` gives the dark pixels of a picture for its levels. `sample(x, y)` reads the brightness at a point between pixels, which a scanner compares with the level of `at(x, y)`. `line(x0, y0, x1, y1)` reads the brightness along a line, one sample for each pixel of its length.

A `Transform` is a perspective transform of the plane. `quad_to_quad(from, to)` gives the transform that moves the four corners of one quadrilateral to the four corners of a second one. `map(x, y)` moves one point.

A `Color` is a color picture: three grey pictures of one size, for the red, the green and the blue of each pixel. A kernel for a grey picture thus works on each of them. `color(red, green, blue)` makes one and checks the sizes. `color_bt601(y, cb, cr)` makes one from the luma and the two chroma pictures of a camera frame. `rgb()` gives three bytes for each pixel, which is the form that an image encoder takes.

## Contracts

- A `Gray` has `width * height` pixels, and each dimension is 1 or more. `gray` gives `None` for other values.
- `levels` uses blocks of 8 by 8 pixels. A picture with a dimension below 40 pixels has too few blocks, and `levels` then gives the result of `levels_global`.
- `levels` starts from the hybrid binarizer of the ZXing library. A block with a small range of brightness has no edge. It takes the level of the blocks before it, so the middle of a large dark shape stays dark.
- The largest range of a block with no edge is 24 in a picture with no noise. It increases with the noise of the picture, to 96 at most.
- `levels` and `mask` do 16 pixels in one step with the lane type `u8x16` of `std/simd`.
- `levels` measures the noise from adjacent pixels, and a light area with that noise has no dark pixel. When the noise in a light area has a range above 96, some pixels of that area are dark.
- `levels_global` uses the method of Otsu: the level that best divides the histogram into two classes. When the histogram has a gap between the two classes, the level is the middle of the gap. A picture with one brightness has the level 0, and thus no dark pixel. A picture with more than 262144 pixels gives the level of a sample of its rows.
- The middle of the pixel in column `x` and row `y` is the point `(x + 0.5, y + 0.5)`. `sample` interpolates between the four pixels around a point, and a point outside the picture takes the nearest pixel. `line` gives the same brightness to the nearest whole number, and it calculates a position in parts of 1/256 of a pixel.
- `quad_to_quad` takes the corners of each quadrilateral in the same sequence around it. It gives `None` when a quadrilateral has three corners on one line.
- `map` gives a point far away when the point is on the line that the transform moves to infinity.
- `color` and `color_bt601` give `None` when the three pictures do not have one size.
- `color_bt601` reads the limited range of BT.601: the luma 16 is black and the luma 235 is white. The chroma pictures have the size of the luma, so a frame with less chroma is made larger first.
- `color_bt601` calculates with parts of 1/64, and 16 pixels in one step. Each result is within 1 of the exact number.

## Executable example

```fern test name=std-vision-example
import "std/vision";

function main(): i32 {
  // A picture of 64 by 64 pixels: a dark square on a light gradient.
  let pixels = __alloc_u8(64 * 64);
  for y in 0..64 {
    for x in 0..64 {
      let inside = x >= 14 && x < 50 && y >= 14 && y < 50;
      pixels = pixels.with(y * 64 + x, (if (inside) { 40 + x } else { 150 + x }) as u8);
    }
  }
  let Some(g) = vision.gray(64, 64, pixels) else { return 1; };
  let m = vision.levels(g).mask(g);
  if (!m.at(32, 32) || m.at(4, 4) || m.at(60, 60) || m.at(-1, 0)) { return 2; }
  // The point between a pixel of the square and the pixel above the square.
  if (g.sample(32.5, 14.0) != (72.0 + 182.0) / 2.0) { return 5; }
  // The unit square to a square of 10 pixels at (5, 5).
  let unit = [(0.0, 0.0), (1.0, 0.0), (1.0, 1.0), (0.0, 1.0)];
  let Some(t) = vision.quad_to_quad(unit, [(5.0, 5.0), (15.0, 5.0), (15.0, 15.0), (5.0, 15.0)]) else { return 3; };
  let (x, y) = t.map(0.5, 0.25);
  if (x != 10.0 || y != 7.5) { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<levels>>

<<global threshold>>

<<local threshold>>

<<picture>>

<<transform>>

<<color>>
```

### Introduction

```fern
<<introduction>>=
// Image kernels for a scanner: a grey picture, two thresholds, the
// perspective transform between two quadrilaterals, and a color picture.

import "std/f64";
import "std/i32";
import "std/option";
import "std/simd";
```

### Types

```fern
<<types>>=
// One byte for each pixel, row by row. 0 is black.
pub struct Gray { width: i32, height: i32, pixels: u8[] }

// One byte for each pixel, row by row. 255 is a dark pixel, and 0 is a
// light pixel.
pub struct Mask { width: i32, height: i32, dark: u8[] }

// None when a dimension is below 1, or when `pixels` does not have
// `width * height` items.
pub function gray(width: i32, height: i32, pixels: u8[]): Option[Gray] {
  if (width < 1 || height < 1 || pixels.len() / width != height || pixels.len() % width != 0) {
    return None;
  }
  return Some(Gray { width: width, height: height, pixels: pixels });
}

// The pixel at column `x` and row `y`. A pixel outside the picture is light.
pub function (m: Mask) at(x: i32, y: i32): boolean {
  if (x < 0 || y < 0 || x >= m.width || y >= m.height) {
    return false;
  }
  return m.dark[y * m.width + x] != 0u8;
}

// The first column from `x` of row `y` whose pixel is not `dark`. It is
// the width of the picture when the row has no such pixel. The pixel at
// column `x` of row `y` must be in the picture.
pub function (m: Mask) run_end(x: i32, y: i32, dark: boolean): i32 {
  let row = y * m.width;
  let same = simd.splat_u8x16(if (dark) { 255u8 } else { 0u8 });
  let at = x;
  while (at + 16 <= m.width) {
    let other = simd.bitmask_u8x16(simd.ne_u8x16(simd.load_u8x16(m.dark, row + at), same));
    if (other != 0) {
      return at + other.trailing_zeros();
    }
    at += 16;
  }
  while (at < m.width && m.dark[row + at] != 0u8 == dark) {
    at += 1;
  }
  return at;
}
```

### Levels

```fern
<<levels>>=
// The level of each block of a picture. A block has `block` pixels on each
// side, and the last block of a row or of a column has the pixels that are
// left. A pixel below the level of its block is dark, so a level of 0 gives
// no dark pixel.
pub struct Levels { width: i32, height: i32, block: i32, across: i32, down: i32, level: u8[] }

// The level for the pixel at column `x` and row `y`.
@inline
pub function (l: Levels) at(x: i32, y: i32): i32 {
  if (l.block == BLOCK) {
    // A shift takes less time than a division.
    return l.level[(y.max(0) >> 3).min(l.down - 1) * l.across + (x.max(0) >> 3).min(l.across - 1)] as i32;
  }
  let bx = (x.max(0) / l.block).min(l.across - 1);
  let by = (y.max(0) / l.block).min(l.down - 1);
  return l.level[by * l.across + bx] as i32;
}

// The dark pixels of `g`. The levels must be the levels of a picture with
// the dimensions of `g`.
pub function (l: Levels) mask(g: Gray): Mask {
  let dark = __alloc_u8(g.pixels.len());
  // A write has 16 lanes, so it can go 15 bytes after the end of a row.
  let levels = __alloc_u8(g.width + 16);
  let current = -1;
  for y in 0..g.height {
    let by = (y / l.block).min(l.down - 1);
    if (by != current) {
      levels = row_levels(l, by, g.width, levels);
      current = by;
    }
    dark = dark_row(g, y * g.width, levels, dark);
  }
  return Mask { width: g.width, height: g.height, dark: dark };
}

// The level of each pixel of a row of `width` pixels in row `by` of the
// blocks.
function row_levels(l: Levels, by: i32, width: i32, own out: u8[]): u8[] {
  for bx in 0..l.across {
    let level = simd.splat_u8x16(l.level[by * l.across + bx]);
    let end = if (bx == l.across - 1) { width } else { (bx + 1) * l.block };
    // A write also goes into the next block, and that block replaces it.
    let x = bx * l.block;
    while (x < end) {
      out = simd.with_u8x16(out, x, level);
      x += 16;
    }
  }
  return out;
}

// The dark pixels of the row of `g` that starts at pixel `row`, for the
// level of each pixel of the row.
function dark_row(g: Gray, row: i32, levels: u8[], own dark: u8[]): u8[] {
  if (g.width < 16) {
    for x in 0..g.width {
      if (g.pixels[row + x] < levels[x]) {
        dark = dark.with(row + x, 255u8);
      }
    }
    return dark;
  }
  let x = 0;
  while (x + 16 <= g.width) {
    dark = simd.with_u8x16(dark, row + x, simd.lt_u8x16(simd.load_u8x16(g.pixels, row + x), simd.load_u8x16(levels, x)));
    x += 16;
  }
  // The last 16 pixels of the row. Some of them can be done.
  let last = g.width - 16;
  return simd.with_u8x16(dark, row + last, simd.lt_u8x16(simd.load_u8x16(g.pixels, row + last), simd.load_u8x16(levels, last)));
}

// The brightness at the point (x, y), between the four pixels around it.
@inline
pub function (g: Gray) sample(x: f64, y: f64): f64 {
  let fx = (x - 0.5).max(0.0).min((g.width - 1) as f64);
  let fy = (y - 0.5).max(0.0).min((g.height - 1) as f64);
  let x0 = fx.floor() as i32;
  let y0 = fy.floor() as i32;
  let x1 = (x0 + 1).min(g.width - 1);
  let y1 = (y0 + 1).min(g.height - 1);
  let tx = fx - x0 as f64;
  let ty = fy - y0 as f64;
  let top = g.pixels[y0 * g.width + x0] as f64 * (1.0 - tx) + g.pixels[y0 * g.width + x1] as f64 * tx;
  let bottom = g.pixels[y1 * g.width + x0] as f64 * (1.0 - tx) + g.pixels[y1 * g.width + x1] as f64 * tx;
  return top * (1.0 - ty) + bottom * ty;
}

// The brightness along the line from (x0, y0) to (x1, y1): one sample at
// the first point, and then one sample for each pixel of the length. A
// sample is the nearest whole number to what `sample` gives.
pub function (g: Gray) line(x0: f64, y0: f64, x1: f64, y1: f64): u8[] {
  let length = ((x1 - x0) * (x1 - x0) + (y1 - y0) * (y1 - y0)).sqrt();
  let n = length.ceil() as i32 + 1;
  let out = __alloc_u8(n);
  // A position is in parts of 1/65536 of a pixel, from the middle of the
  // first pixel of a row or of a column.
  let step_x = if (length > 0.0) { ((x1 - x0) / length * 65536.0).round() as i32 } else { 0 };
  let step_y = if (length > 0.0) { ((y1 - y0) / length * 65536.0).round() as i32 } else { 0 };
  let x = ((x0 - 0.5) * 65536.0).round() as i32;
  let y = ((y0 - 0.5) * 65536.0).round() as i32;
  let far_x = g.width - 1 << 16;
  let far_y = g.height - 1 << 16;
  for i in 0..n {
    let cx = x.max(0).min(far_x);
    let cy = y.max(0).min(far_y);
    let tx = cx >> 8 & 255;
    let ty = cy >> 8 & 255;
    let at = (cy >> 16) * g.width + (cx >> 16);
    // The pixel on the right and the pixel below. A point on the last
    // column or on the last row has the fraction 0.
    let right = if (cx < far_x) { 1 } else { 0 };
    let down = if (cy < far_y) { g.width } else { 0 };
    let top = g.pixels[at] as i32 * (256 - tx) + g.pixels[at + right] as i32 * tx;
    let bottom = g.pixels[at + down] as i32 * (256 - tx) + g.pixels[at + down + right] as i32 * tx;
    out = out.with(i, (top * (256 - ty) + bottom * ty + 32768 >> 16) as u8);
    x += step_x;
    y += step_y;
  }
  return out;
}
```

### Global threshold

The method of Otsu divides the pixels into a dark class and a light class. It selects the level that gives the largest variance between the two classes. For a level, that variance is in proportion to `(total_sum * below - sum_below * count)^2 / (below * above)`, where `below` and `above` are the numbers of pixels in the two classes.

The level needs the share of each brightness, and a sample of the rows gives the same shares. A picture with more than 262144 pixels gives the counts of each row that is `step` rows from the one before. `step` keeps the sample at that size or below. For a frame of 1920 by 1080 pixels, the sample is each eighth row. The level then takes 0.11 ms and not 0.67 ms on an x86-64 desktop CPU.

```fern
<<global threshold>>=
// The most pixels that the level for the full picture reads.
const SAMPLE: i32 = 262144;

// The number of pixels of each brightness in each row that is `step` rows
// from the one before. Four tables count in turn. With one table, a row of
// pixels of one brightness makes each step wait for the step before it.
function brightness_counts(g: Gray, step: i32): i32[] {
  let h0 = __alloc_i32(256);
  let h1 = __alloc_i32(256);
  let h2 = __alloc_i32(256);
  let h3 = __alloc_i32(256);
  let pixels = g.pixels;
  let y = step / 2;
  while (y < g.height) {
    let i = y * g.width;
    let end = i + g.width;
    let groups = i + g.width / 4 * 4;
    while (i < groups) {
      let a = pixels[i] as i32;
      let b = pixels[i + 1] as i32;
      let c = pixels[i + 2] as i32;
      let d = pixels[i + 3] as i32;
      h0 = h0.with(a, h0[a] + 1);
      h1 = h1.with(b, h1[b] + 1);
      h2 = h2.with(c, h2[c] + 1);
      h3 = h3.with(d, h3[d] + 1);
      i += 4;
    }
    while (i < end) {
      let a = pixels[i] as i32;
      h0 = h0.with(a, h0[a] + 1);
      i += 1;
    }
    y += step;
  }
  for v in 0..256 {
    h0 = h0.with(v, h0[v] + h1[v] + h2[v] + h3[v]);
  }
  return h0;
}

// The level of the method of Otsu: a pixel below the level is dark. When a
// range of levels has the best score, the result is the middle of that
// range. It is 0 when each pixel has the same brightness. A picture with
// more than SAMPLE pixels gives the level of a sample of its rows.
function otsu_level(g: Gray): u8 {
  let histogram = brightness_counts(g, (g.pixels.len() + SAMPLE - 1) / SAMPLE);
  let count = 0.0;
  let total = 0.0;
  for v in 0..256 {
    count += histogram[v] as f64;
    total += (v * histogram[v]) as f64;
  }
  let first = -1;
  let last = -1;
  let best_score = 0.0;
  let below = 0.0;
  let sum_below = 0.0;
  for v in 0..255 {
    below += histogram[v] as f64;
    sum_below += (v * histogram[v]) as f64;
    let above = count - below;
    if (below > 0.0 && above > 0.0) {
      let d = total * below - sum_below * count;
      let score = d * d / (below * above);
      if (score > best_score) {
        first = v;
        best_score = score;
      }
      if (score == best_score) {
        last = v;
      }
    }
  }
  // Each level in a gap of the histogram has the same score. The pixels
  // with the brightness `v` or less are the dark class.
  return ((first + last) / 2 + 1) as u8;
}

// One level for the full picture.
pub function levels_global(g: Gray): Levels {
  return Levels { width: g.width, height: g.height, block: g.width.max(g.height), across: 1, down: 1, level: [otsu_level(g)] };
}
```

### Local threshold

The picture divides into blocks of 8 by 8 pixels. The last block of a row or of a column also has the pixels that are left. Its black point comes from its first 8 by 8 pixels.

Each block has a black point. For a block with an edge, the black point is the middle between its darkest pixel and its lightest pixel. The mean of the pixels is not as good, because it moves with the number of dark pixels in the block.

A block with no edge has no information of its own. Its black point is 12 below its darkest pixel, which makes the block light. When the blocks before it have a higher black point than its darkest pixel, the block takes their black point and stays dark. A block that is light after that does the same with the blocks after it. Thus a dark area with no edge is dark on each side of an edge, and also when it touches a side of the picture.

The level of a block is the mean of the black points of the 5 by 5 blocks around it.

Noise gives a block with no edge a range of brightness. `levels` takes the difference between two adjacent pixels at 4096 places at most, and finds the value that a quarter of these differences are below. The pairs in an area with no edge have the smallest differences, so this quartile follows the noise and not the edges. A block of 64 pixels of noise has a range of about 6.5 standard deviations at most. The quartile is about 0.4 standard deviations. Thus a block with a range of 17 times the quartile or less has no edge.

The ZXing library uses half of the darkest pixel for a block with no edge. That value pulls the level of the blocks near a light area far down. A symbol with low contrast on a light area is then not readable, because its dark modules are above the level.

```fern
<<local threshold>>=
const BLOCK: i32 = 8;

// A block with this range of brightness or less has no edge, in a picture
// with no noise.
const FLAT: i32 = 24;

// The largest range of brightness of a block with no edge.
const MOST_FLAT: i32 = 96;

// The range of brightness that a block with no edge can have in `g`.
function flat_range(g: Gray): i32 {
  let counts = __alloc_i32(256);
  // 64 rows and 64 columns at most.
  let down = (g.height + 63) / 64;
  let across = (g.width + 63) / 64;
  let total = 0;
  let y = down / 2;
  while (y < g.height) {
    let x = across / 2;
    while (x + 1 < g.width) {
      let d = (g.pixels[y * g.width + x] as i32 - g.pixels[y * g.width + x + 1] as i32).abs();
      counts = counts.with(d, counts[d] + 1);
      total += 1;
      x += across;
    }
    y += down;
  }
  // Two adjacent pixels of an area with no edge differ by the noise only.
  // More than a quarter of the pairs are in such an area.
  let quartile = 0;
  let below = counts[0];
  while (below * 4 < total) {
    quartile += 1;
    below += counts[quartile];
  }
  return (17 * quartile).clamp(FLAT, MOST_FLAT);
}

// The darkest pixel of each block of the row of blocks from row `top`, and
// after these `across` bytes, the lightest pixel of each block.
function block_ranges(g: Gray, top: i32, across: i32, own out: u8[]): u8[] {
  // For each lane: the other lane of its pair, the lane 2 away in its group
  // of 4, and the lane 4 away in its group of 8.
  let s1 = __u8x16_of(1 as u8, 0 as u8, 3 as u8, 2 as u8, 5 as u8, 4 as u8, 7 as u8, 6 as u8, 9 as u8, 8 as u8, 11 as u8, 10 as u8, 13 as u8, 12 as u8, 15 as u8, 14 as u8);
  let s2 = __u8x16_of(2 as u8, 3 as u8, 0 as u8, 1 as u8, 6 as u8, 7 as u8, 4 as u8, 5 as u8, 10 as u8, 11 as u8, 8 as u8, 9 as u8, 14 as u8, 15 as u8, 12 as u8, 13 as u8);
  let s4 = __u8x16_of(4 as u8, 5 as u8, 6 as u8, 7 as u8, 0 as u8, 1 as u8, 2 as u8, 3 as u8, 12 as u8, 13 as u8, 14 as u8, 15 as u8, 8 as u8, 9 as u8, 10 as u8, 11 as u8);
  let bx = 0;
  let done = false;
  while (!done) {
    // The last 2 blocks. One of them can be done.
    if (bx + 2 >= across) {
      bx = across - 2;
      done = true;
    }
    // Each lane has one column of 2 blocks.
    let at = top * g.width + bx * BLOCK;
    let least = simd.load_u8x16(g.pixels, at);
    let most = least;
    for y in 1..BLOCK {
      let p = simd.load_u8x16(g.pixels, at + y * g.width);
      least = simd.min_u8x16(least, p);
      most = simd.max_u8x16(most, p);
    }
    // Lane 0 and lane 8 get the result for the 8 lanes of their block.
    least = simd.min_u8x16(least, simd.swizzle_u8x16(least, s1));
    least = simd.min_u8x16(least, simd.swizzle_u8x16(least, s2));
    least = simd.min_u8x16(least, simd.swizzle_u8x16(least, s4));
    most = simd.max_u8x16(most, simd.swizzle_u8x16(most, s1));
    most = simd.max_u8x16(most, simd.swizzle_u8x16(most, s2));
    most = simd.max_u8x16(most, simd.swizzle_u8x16(most, s4));
    out = out.with(bx, __u8x16_lane(least, 0)).with(bx + 1, __u8x16_lane(least, 8));
    out = out.with(across + bx, __u8x16_lane(most, 0)).with(across + bx + 1, __u8x16_lane(most, 8));
    bx += 2;
  }
  return out;
}

// The black point of each block, row by row. A pixel at the black point or
// below it is dark.
function black_points(g: Gray, across: i32, down: i32): i32[] {
  let flat = flat_range(g);
  let out = __alloc_i32(across * down);
  // The darkest pixel of each block with no edge that the blocks before it
  // did not make dark, and 255 for each other block.
  let open = __alloc_u8(across * down);
  let ranges = __alloc_u8(2 * across);
  for by in 0..down {
    ranges = block_ranges(g, by * BLOCK, across, ranges);
    for bx in 0..across {
      let least = ranges[bx] as i32;
      let most = ranges[across + bx] as i32;
      let point = (least + most) / 2;
      let alone = 255;
      if (most - least <= flat) {
        point = (least - flat / 2).max(0);
        alone = least;
        if (bx > 0 && by > 0) {
          let at = by * across + bx;
          let before = (out[at - across] + 2 * out[at - 1] + out[at - across - 1]) / 4;
          if (least < before) {
            point = before;
            alone = 255;
          }
        }
      }
      out = out.with(by * across + bx, point);
      open = open.with(by * across + bx, alone as u8);
    }
  }
  return with_points_after(out, open, across, down);
}

// `points` where each block that is darker than the black point of the
// blocks after it has that black point. `open` has the darkest pixel of
// each block that can change, and 255 for each other block. A black point
// is 255 or less, so a block with 255 does not change.
function with_points_after(own points: i32[], open: u8[], across: i32, down: i32): i32[] {
  let at = (down - 1) * across - 2;
  for _ in 0..down - 1 {
    for _ in 0..across - 1 {
      let after = points[at + across] + 2 * points[at + 1] + points[at + across + 1] >> 2;
      let least = open[at] as i32;
      if (least < after) {
        points = points.with(at, after);
      }
      at -= 1;
    }
    // The last block of the row before has no block after it.
    at -= 1;
  }
  return points;
}

// For each block, the sum of its black point and of the 2 black points on
// each side of it in its row. A block with fewer than 2 blocks on a side
// has 0.
function row_sums(points: i32[], across: i32, down: i32): i32[] {
  let sums = __alloc_i32(across * down);
  for by in 0..down {
    let row = by * across;
    let sum = points[row] + points[row + 1] + points[row + 2] + points[row + 3] + points[row + 4];
    sums = sums.with(row + 2, sum);
    for cx in 3..across - 2 {
      sum += points[row + cx + 2] - points[row + cx - 3];
      sums = sums.with(row + cx, sum);
    }
  }
  return sums;
}

// The level of each block of `g`, by the brightness of the area around it.
pub function levels(g: Gray): Levels {
  if (g.width < BLOCK * 5 || g.height < BLOCK * 5) {
    return levels_global(g);
  }
  let across = g.width / BLOCK;
  let down = g.height / BLOCK;
  let sums = row_sums(black_points(g, across, down), across, down);
  let level = __alloc_u8(across * down);
  for by in 0..down {
    let cy = by.max(2).min(down - 3);
    for bx in 0..across {
      let at = cy * across + bx.max(2).min(across - 3);
      let sum = sums[at - 2 * across] + sums[at - across] + sums[at] + sums[at + across] + sums[at + 2 * across];
      // A pixel below a level is dark.
      level = level.with(by * across + bx, (sum / 25 + 1) as u8);
    }
  }
  return Levels { width: g.width, height: g.height, block: BLOCK, across: across, down: down, level: level };
}
```

### Picture

Each scanner of a matrix symbol reads the same two results: the levels of the picture, and its dark pixels. A `Picture` keeps them with the grey picture. A program that gives one frame to two or more scanners makes the picture one time.

```fern
<<picture>>=
// A grey picture, the level of each block, and its dark pixels.
pub struct Picture { gray: Gray, levels: Levels, mask: Mask }

// The picture of `g` for the levels `l`.
pub function (l: Levels) picture(g: Gray): Picture {
  return Picture { gray: g, levels: l, mask: l.mask(g) };
}

// The picture of `g` with the level of each block by the area around it.
pub function picture(g: Gray): Picture {
  return levels(g).picture(g);
}
```

### Transform

A perspective transform has nine numbers, and it moves the point `(x, y)` to `((a x + b y + c) / w, (d x + e y + f) / w)` with `w = g x + h y + i`. The transform from the unit square to a quadrilateral has a closed form (Heckbert, "Fundamentals of Texture Mapping and Image Warping", 1989). The transform from a quadrilateral to the unit square is the adjugate of that matrix. A transform between two quadrilaterals goes through the unit square.

```fern
<<transform>>=
pub struct Transform { a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, g: f64, h: f64, i: f64 }

// The point that `t` moves `(x, y)` to.
pub function (t: Transform) map(x: f64, y: f64): (f64, f64) {
  let w = t.g * x + t.h * y + t.i;
  return ((t.a * x + t.b * y + t.c) / w, (t.d * x + t.e * y + t.f) / w);
}

// The transform that moves the corners (0, 0), (1, 0), (1, 1) and (0, 1) of
// the unit square to the four points of `q`.
function from_unit(q: [(f64, f64)]): Transform {
  let (x0, y0) = q[0];
  let (x1, y1) = q[1];
  let (x2, y2) = q[2];
  let (x3, y3) = q[3];
  let sx = x0 - x1 + x2 - x3;
  let sy = y0 - y1 + y2 - y3;
  let g = 0.0;
  let h = 0.0;
  if (sx != 0.0 || sy != 0.0) {
    let dx1 = x1 - x2;
    let dx2 = x3 - x2;
    let dy1 = y1 - y2;
    let dy2 = y3 - y2;
    let below = dx1 * dy2 - dx2 * dy1;
    g = (sx * dy2 - dx2 * sy) / below;
    h = (dx1 * sy - sx * dy1) / below;
  }
  return Transform { a: x1 - x0 + g * x1, b: x3 - x0 + h * x3, c: x0, d: y1 - y0 + g * y1, e: y3 - y0 + h * y3, f: y0, g: g, h: h, i: 1.0 };
}

// The adjugate of `t`, which is its inverse times a constant.
function (t: Transform) adjugate(): Transform {
  return Transform {
    a: t.e * t.i - t.f * t.h,
    b: t.c * t.h - t.b * t.i,
    c: t.b * t.f - t.c * t.e,
    d: t.f * t.g - t.d * t.i,
    e: t.a * t.i - t.c * t.g,
    f: t.c * t.d - t.a * t.f,
    g: t.d * t.h - t.e * t.g,
    h: t.b * t.g - t.a * t.h,
    i: t.a * t.e - t.b * t.d,
  };
}

// The transform that does `first` and then `t`.
function (t: Transform) after(first: Transform): Transform {
  return Transform {
    a: t.a * first.a + t.b * first.d + t.c * first.g,
    b: t.a * first.b + t.b * first.e + t.c * first.h,
    c: t.a * first.c + t.b * first.f + t.c * first.i,
    d: t.d * first.a + t.e * first.d + t.f * first.g,
    e: t.d * first.b + t.e * first.e + t.f * first.h,
    f: t.d * first.c + t.e * first.f + t.f * first.i,
    g: t.g * first.a + t.h * first.d + t.i * first.g,
    h: t.g * first.b + t.h * first.e + t.i * first.h,
    i: t.g * first.c + t.h * first.f + t.i * first.i,
  };
}

// The transform that moves the four corners of `from` to the four corners
// of `to`. None when three corners of `from` are on one line.
pub function quad_to_quad(from: [(f64, f64)], to: [(f64, f64)]): Option[Transform] {
  if (from.len() != 4 || to.len() != 4) {
    return None;
  }
  let t = from_unit(to).after(from_unit(from).adjugate());
  // The determinant is 0, or it is not a number, when three corners of a
  // quadrilateral are on one line.
  let det = t.a * (t.e * t.i - t.f * t.h) - t.b * (t.d * t.i - t.f * t.g) + t.c * (t.d * t.h - t.e * t.g);
  if (det == 0.0 || det - det != 0.0) {
    return None;
  }
  return Some(t);
}
```

### Color

A camera gives the luma `y` and the chroma `cb` and `cr` of BT.601 in the limited range. These are the three colors, with `c` for `1.164 * (y - 16)`:

- red: `c + 1.596 * (cr - 128)`
- green: `c - 0.392 * (cb - 128) - 0.813 * (cr - 128)`
- blue: `c + 2.017 * (cb - 128)`

In parts of 1/64 the five numbers are 74.5, 102, 25, 52 and 129. The luma is thus the half of a product with 149. Each color is then a sum of products that are not below zero, minus a second such sum. A lane of 16 bits holds each sum, and a subtraction that stops at zero gives black for a color below zero. `simd.narrow_u16x8` gives 255 for a color above 255.

```fern
<<color>>=
// Three grey pictures of one size: the red, the green and the blue of each
// pixel.
pub struct Color { red: Gray, green: Gray, blue: Gray }

// None when the three pictures do not have one size.
pub function color(red: Gray, green: Gray, blue: Gray): Option[Color] {
  if (green.width != red.width || green.height != red.height || blue.width != red.width || blue.height != red.height) {
    return None;
  }
  return Some(Color { red: red, green: green, blue: blue });
}

// The red, the green and the blue byte of each pixel, row by row.
pub function (c: Color) rgb(): u8[] {
  let count = c.red.width * c.red.height;
  let out = __alloc_u8(count * 3);
  for n in 0..count {
    out = out.with(n * 3, c.red.pixels[n]);
    out = out.with(n * 3 + 1, c.green.pixels[n]);
    out = out.with(n * 3 + 2, c.blue.pixels[n]);
  }
  return out;
}

// The sum `a` minus the sum `b`, as a color: parts of 1/64 to the nearest
// whole number, and not below 0.
function color_part(a: u16x8, b: u16x8): u16x8 {
  return simd.shr_u16x8(simd.sub_sat_u16x8(a, b), 6);
}

// One color of one pixel, as `color_part` calculates it.
function color_part_one(a: i32, b: i32): u8 {
  return ((a - b).max(0) >> 6).min(255) as u8;
}

// The luma of 8 pixels in parts of 1/64, plus the half part that makes
// each color the nearest whole number.
function luma_parts(y: u16x8): u16x8 {
  return simd.shr_u16x8(y * simd.splat_u16x8(149) + simd.splat_u16x8(1), 1) + simd.splat_u16x8(32);
}

// The red of 8 pixels with the luma parts `c` and the chroma `cr`.
function red_parts(c: u16x8, cr: u16x8): u16x8 {
  return color_part(c + cr * simd.splat_u16x8(102), simd.splat_u16x8(14248));
}

// The green of 8 pixels with the luma parts `c` and the chroma `cb` and
// `cr`.
function green_parts(c: u16x8, cb: u16x8, cr: u16x8): u16x8 {
  return color_part(c + simd.splat_u16x8(9856), cb * simd.splat_u16x8(25) + cr * simd.splat_u16x8(52) + simd.splat_u16x8(1192));
}

// The blue of 8 pixels with the luma parts `c` and the chroma `cb`.
function blue_parts(c: u16x8, cb: u16x8): u16x8 {
  return color_part(c + cb * simd.splat_u16x8(129), simd.splat_u16x8(17704));
}

// The color picture of a luma picture and two chroma pictures of BT.601 in
// the limited range. None when the three pictures do not have one size.
pub function color_bt601(y: Gray, cb: Gray, cr: Gray): Option[Color] {
  if (cb.width != y.width || cb.height != y.height || cr.width != y.width || cr.height != y.height) {
    return None;
  }
  let count = y.width * y.height;
  let red = __alloc_u8(count);
  let green = __alloc_u8(count);
  let blue = __alloc_u8(count);
  let n = 0;
  while (n + 16 <= count) {
    let ys = simd.load_view_u8x16(y.pixels, n);
    let bs = simd.load_view_u8x16(cb.pixels, n);
    let rs = simd.load_view_u8x16(cr.pixels, n);
    let c0 = luma_parts(simd.widen_lo_u8x16(ys));
    let c1 = luma_parts(simd.widen_hi_u8x16(ys));
    red = simd.with_u8x16(red, n, simd.narrow_u16x8(red_parts(c0, simd.widen_lo_u8x16(rs)), red_parts(c1, simd.widen_hi_u8x16(rs))));
    green = simd.with_u8x16(green, n, simd.narrow_u16x8(green_parts(c0, simd.widen_lo_u8x16(bs), simd.widen_lo_u8x16(rs)), green_parts(c1, simd.widen_hi_u8x16(bs), simd.widen_hi_u8x16(rs))));
    blue = simd.with_u8x16(blue, n, simd.narrow_u16x8(blue_parts(c0, simd.widen_lo_u8x16(bs)), blue_parts(c1, simd.widen_hi_u8x16(bs))));
    n += 16;
  }
  while (n < count) {
    let c = (y.pixels[n] as i32 * 149 + 1 >> 1) + 32;
    let b = cb.pixels[n] as i32;
    let r = cr.pixels[n] as i32;
    red = red.with(n, color_part_one(c + r * 102, 14248));
    green = green.with(n, color_part_one(c + 9856, b * 25 + r * 52 + 1192));
    blue = blue.with(n, color_part_one(c + b * 129, 17704));
    n += 1;
  }
  return Some(Color { red: Gray { width: y.width, height: y.height, pixels: red }, green: Gray { width: y.width, height: y.height, pixels: green }, blue: Gray { width: y.width, height: y.height, pixels: blue } });
}
```

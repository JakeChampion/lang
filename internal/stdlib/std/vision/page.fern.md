# The page of a document in a picture

This module finds the page of a document in a grey picture of `std/vision`, or in the three planes of a picture with color. It makes a flat picture of the page, and it removes the shadows from a page, in grey or in color.

## Model

A `Quad` has the four corners of a page in a picture. `find(g)` gives the `Quad` of the page in the picture `g`, or `None`. `find_color(y, cb, cr)` does the same for a picture with color: its luma and its two chroma planes, as a camera gives them. Paper and a table can have one brightness and two colors, so the chroma shows sides that the luma does not.

`find` works in a *reduced picture*, whose largest dimension is 256 pixels or less. It does these steps:

1. It removes the thin dark marks, which are the text of the page. Each pixel becomes the lightest pixel near it, and then the darkest pixel near that. A page is then one light area.
2. It finds the *edges*: the pixels where the brightness or the color changes. Each edge has the direction across it.
3. Each edge votes for the lines through it. The table of the votes has one cell for each direction and each distance from the corner of the picture. The cells with the most votes are the long straight lines of the picture. This is the Hough transform.
4. It moves each line to the middle of the edges near it. The edges of a line do not vote for a second line.
5. It examines each group of four lines as the four sides of a page. A side must have edges along most of its length. The score of a group is its area times the part of each side that has edges. The page is the group with the largest score.
6. When no group is a page, it searches again for a page with an object on its sides. A side then needs edges along 35 percent of its length, and the color of the picture must change at the sides.

`flatten(g, q, width, height)` gives a picture of `width` by `height` pixels in which the page fills the rectangle. `Quad.size()` gives a width and a height for it from the lengths of the sides.

`clean(g)` makes the paper of a page white. It divides each pixel by the brightness of the paper near it, as a multiplication by a gain. Thus a shadow and a gradient of light go away, and the text stays dark.

`clean_color(c)` does the same for a color picture of `std/vision`. It also removes the color of the light from the paper, and each color of the page keeps its hue.

## Contracts

- `find` gives the corners in the direction of a clock, and the first corner is the nearest to the top left of the picture. The four corners are in the picture.
- A page fills 5 percent or more of the picture. Each of its sides is 15 percent or more of the smaller dimension of the picture.
- The brightness changes by about 10 or more between the page and what is behind it. In a picture with no dimension above 256 pixels, that is about 14.
- `find_color` also finds a side where a chroma plane changes by about 7 or more. A side needs only one of the two changes.
- A side of the page can be lighter than what is behind it, and a second side can be darker.
- `find_color` takes chroma planes with half the width and half the height of the luma. Half of an odd dimension can be the smaller or the larger number. `find_color` gives `None` for chroma planes of a different size.
- `find_color` gives the page of `find` when each chroma plane has one value.
- 70 percent or more of each side has an edge. When an object hides more of a side, `find` does a second search. In that search, 35 percent or more of each side has an edge. Each corner is from 70 to 110 degrees, and the page fills 10 percent or more of the picture.
- The second search can give a different thing with four sides and one color, such as a box with a color on a page. In a grey picture, it does not find a page with the brightness of the table. `find_color` finds such a page when one chroma plane changes by 3 or more.
- The second search takes more time than the first. A picture with no page always uses the two.
- The first search examines the 24 lines with the most votes, and the second search examines 64 lines. A pattern of many long lines behind the page can use all of them, and `find` then gives `None`.
- `find` gives `None` when a dimension of the reduced picture is below 24 pixels.
- A corner is correct to about one pixel of the reduced picture. In a picture of 4000 pixels, that is about 16 pixels.
- `flatten` interpolates between the four pixels around a point, and it calculates a position in parts of 1/256 of a pixel. A position is correct to 1/32 of a pixel. It gives `None` for a width or a height below 1, and for a `Quad` with three corners on one line.
- `clean` takes the paper of each block of the picture as the brightness that 90 percent of its pixels are below. A block is 1/48 of the larger dimension, and 8 pixels or more. A picture of 32 pixels or more in each dimension uses the mean of each 2 by 2 pixels as one pixel there.
- `clean` makes a pixel 128 times lighter at most.
- `clean` lets the paper become darker by 1/8 at most from one block to the next. A shadow with a soft border goes away. A dark figure has a sharp border, so it stays dark near its border, and a large one becomes lighter in its middle. A shadow with a sharp border leaves a mark along that border.
- `clean_color` finds the paper in the green, and it gives the three colors of a pixel one gain. One more factor for the red and one for the blue make the paper of the page white. Each is one number for the full page, so light of two colors on one page leaves a cast.
- `clean_color` gives paper with a color of its own the color white.

## Executable example

```fern test name=std-vision-page-example
import "std/option";
import "std/vision";
import "std/vision/page";

function main(): i32 {
  // A light page on a dark table. The page is a rectangle from (30, 20) to
  // (130, 100).
  let pixels = __alloc_u8(160 * 120);
  for y in 0..120 {
    for x in 0..160 {
      let inside = x >= 30 && x < 130 && y >= 20 && y < 100;
      pixels = pixels.with(y * 160 + x, (if (inside) { 230 } else { 60 }) as u8);
    }
  }
  let Some(picture) = vision.gray(160, 120, pixels) else { return 1; };
  let Some(q) = page.find(picture) else { return 2; };
  let (x, y) = q.corners[0];
  if ((x - 30.0).abs() > 1.5 || (y - 20.0).abs() > 1.5) { return 3; }
  let (width, height) = q.size();
  let Some(flat) = page.flatten(picture, q, width, height) else { return 4; };
  if (flat.pixels[flat.width * (flat.height / 2) + flat.width / 2] < 200u8) { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module finds the page of a document in a picture and makes it flat.

<<types>>

<<reduce>>

<<close>>

<<edges>>

<<lines>>

<<support>>

<<quadrilateral>>

<<hidden>>

<<find>>

<<flatten>>

<<clean>>

<<clean color>>
```

### Types

```fern
<<types>>=
import "std/f64";
import "std/i32";
import "std/i64";
import "std/option";
import "std/simd";
import "std/vision";

// The four corners of a page in a picture. They go around the page in the
// direction of a clock, and the first one is the nearest to the top left
// of the picture.
pub struct Quad { corners: (f64, f64)[] }

function distance(a: (f64, f64), b: (f64, f64)): f64 {
  let (ax, ay) = a;
  let (bx, by) = b;
  return ((bx - ax) * (bx - ax) + (by - ay) * (by - ay)).sqrt();
}

// A width and a height for the flat picture of the page: the longer of the
// top and the bottom side, and the longer of the left and the right side.
pub function (q: Quad) size(): (i32, i32) {
  let across = distance(q.corners[0], q.corners[1]).max(distance(q.corners[3], q.corners[2]));
  let down = distance(q.corners[0], q.corners[3]).max(distance(q.corners[1], q.corners[2]));
  return ((across.round() as i32).max(1), (down.round() as i32).max(1));
}
```

### The reduced picture

A pixel of the reduced picture is the mean of a square of pixels. A large picture first becomes half as wide and half as high, one or more times. That kernel makes 16 pixels from 32 pixels of two rows in one step, with the lane types of `std/simd`.

```fern
<<reduce>>=
// The largest dimension of the reduced picture.
const SMALL: i32 = 256;

// The mean of each 2 by 2 pixels of the row `y` of the result: 16 results
// from 32 pixels of two rows, as two groups of 8.
function half_8(p: [u8], top: i32, bottom: i32): u16x8 {
  let low = simd.splat_u16x8(255);
  let a = simd.load_view_u16x8(p, top);
  let b = simd.load_view_u16x8(p, bottom);
  // Each lane has two pixels of a row: one in its low byte and one in its
  // high byte.
  let sum = simd.add_sat_u16x8(simd.add_sat_u16x8(simd.and_u16x8(a, low), simd.shr_u16x8(a, 8)), simd.add_sat_u16x8(simd.and_u16x8(b, low), simd.shr_u16x8(b, 8)));
  return simd.shr_u16x8(simd.add_sat_u16x8(sum, simd.splat_u16x8(2)), 2);
}

// The picture with each 2 by 2 pixels as one pixel of their mean. Each
// dimension of `g` is 32 or more.
function halved(g: vision.Gray): vision.Gray {
  let w = g.width / 2;
  let h = g.height / 2;
  let out = __alloc_u8(w * h);
  for y in 0..h {
    let x = 0;
    while (x < w) {
      // The last 16 pixels of a row. Some of them can be done.
      let at = x.min(w - 16);
      let top = 2 * y * g.width + 2 * at;
      let first = half_8(g.pixels, top, top + g.width);
      let second = half_8(g.pixels, top + 16, top + g.width + 16);
      out = simd.with_u8x16(out, y * w + at, simd.narrow_u16x8(first, second));
      x += 16;
    }
  }
  return vision.Gray { width: w, height: h, pixels: out };
}

// The picture with each `k` by `k` pixels as one pixel of their mean. The
// kernel of `halved` does each factor of 2 of `k`.
function reduced(g: vision.Gray, k: i32): vision.Gray {
  if (k == 1) {
    return g;
  }
  if (k % 2 == 0 && g.width >= 32 && g.height >= 32) {
    return reduced(halved(g), k / 2);
  }
  let w = g.width / k;
  let h = g.height / k;
  let out = __alloc_u8(w * h);
  for y in 0..h {
    for x in 0..w {
      let sum = 0;
      for dy in 0..k {
        let from = (y * k + dy) * g.width + x * k;
        for dx in 0..k {
          sum += g.pixels[from + dx] as i32;
        }
      }
      out = out.with(y * w + x, (sum / (k * k)) as u8);
    }
  }
  return vision.Gray { width: w, height: h, pixels: out };
}

// The reduced picture of `g`, and the number of pixels of `g` along one
// pixel of it.
function small(g: vision.Gray): (vision.Gray, i32) {
  let now = g;
  let scale = 1;
  // The kernel of `halved` does 32 pixels in one step. It is used while
  // the smaller dimension stays large for a page.
  while (now.width.max(now.height) >= 4 * SMALL && now.width.min(now.height) >= 8 * 24) {
    now = halved(now);
    scale *= 2;
  }
  let k = (now.width.max(now.height) + SMALL - 1) / SMALL;
  return (reduced(now, k), scale * k);
}
```

### The text goes away

The lightest pixel of a window removes each dark mark that is narrower than the window. It also makes each light area larger, and the darkest pixel of the same window then makes the light area its first size again. The two steps are a *closing*. Each step does the rows and then the columns, which is the same as a square window. A kernel does 16 pixels in one step with the lane type `u8x16` of `std/simd`.

```fern
<<close>>=
// The width of the square of the closing is `2 * CLOSE + 1` pixels.
const CLOSE: i32 = 3;

// Each pixel as the lightest of the pixels at most `r` places from it along
// a row, or along a column when `step` is the length of a row. With
// `invert`, a result is 255 minus that. The picture has a band of `r` black
// pixels around it, and so has the result.
function lightest(p: [u8], w: i32, h: i32, r: i32, step: i32, invert: boolean): u8[] {
  let stride = w + 2 * r;
  let out = __alloc_u8(stride * (h + 2 * r));
  let flip = simd.splat_u8x16(if (invert) { 255u8 } else { 0u8 });
  for y in 0..h {
    let row = (y + r) * stride + r;
    let x = 0;
    while (x < w) {
      // The last 16 pixels of a row. Some of them can be done.
      let at = row + x.min(w - 16);
      let best = simd.load_view_u8x16(p, at - r * step);
      for d in 1..2 * r + 1 {
        best = simd.max_u8x16(best, simd.load_view_u8x16(p, at + (d - r) * step));
      }
      out = simd.with_u8x16(out, at, simd.xor_u8x16(best, flip));
      x += 16;
    }
  }
  return out;
}

// The picture with no dark mark narrower than `2 * r + 1` pixels. A pixel
// outside the picture does not count.
function closed(g: vision.Gray, r: i32): vision.Gray {
  let w = g.width;
  let h = g.height;
  let stride = w + 2 * r;
  let padded = __alloc_u8(stride * (h + 2 * r));
  for y in 0..h {
    let x = 0;
    while (x < w) {
      let at = x.min(w - 16);
      padded = simd.with_u8x16(padded, (y + r) * stride + r + at, simd.load_u8x16(g.pixels, y * w + at));
      x += 16;
    }
  }
  // The darkest pixel of a square is 255 minus the lightest pixel of the
  // inverted picture, so the two steps are the same kernel.
  let light = lightest(lightest(padded, w, h, r, 1, false), w, h, r, stride, true);
  let dark = lightest(lightest(light, w, h, r, 1, false), w, h, r, stride, true);
  let out = __alloc_u8(w * h);
  for y in 0..h {
    let x = 0;
    while (x < w) {
      let at = x.min(w - 16);
      out = simd.with_u8x16(out, y * w + at, simd.load_u8x16(dark, (y + r) * stride + r + at));
      x += 16;
    }
  }
  return vision.Gray { width: w, height: h, pixels: out };
}
```

### Edges

The Sobel operator gives the change of a plane across a pixel in the two directions of the picture. A grey picture has one plane. A picture with color has three: the luma and the two chroma planes.

The changes of the three planes can have different directions. The direction across the edge is the direction in which the sum of the squares of the three changes is largest. The strength of the edge is the square root of that sum, and a pixel is an edge when its strength is `EDGE` or more. For one plane, these are the direction and the length of its change.

A page can be lighter than the table along one side and darker along a second side. A magazine page can have a dark figure at one side. Thus an edge and its opposite are one direction, from 0 to 179 degrees.

An edge that goes up one pixel in each 6 pixels has steps. The Sobel operator gives the direction of a row to each step. The mean of the reduction removes the steps. A picture that is small has no reduction, so `smooth` first makes each of its pixels the mean of the pixels around it.

```fern
<<edges>>=
// The least strength of an edge. The Sobel operator gives 40 for a step
// of 10 between two flat areas.
const EDGE: i32 = 40;

// The weight of the square of a change of chroma. A change of luma has
// the weight 1.
const CHROMA: i32 = 2;

// Each pixel as the mean of 9 pixels: 4 parts of the pixel, 2 parts of each
// of the 4 pixels adjacent to it, and 1 part of each of the 4 pixels at its
// corners. A pixel outside the picture is the nearest pixel of the picture.
function smooth(g: vision.Gray): vision.Gray {
  let w = g.width;
  let h = g.height;
  let rows = __alloc_u8(w * h);
  for y in 0..h {
    let row = y * w;
    let x = 0;
    while (x < w - 2) {
      // The last 16 pixels before the last column. Some can be done.
      let at = row + 1 + x.min(w - 18);
      let sides = simd.avg_u8x16(simd.load_u8x16(g.pixels, at - 1), simd.load_u8x16(g.pixels, at + 1));
      rows = simd.with_u8x16(rows, at, simd.avg_u8x16(sides, simd.load_u8x16(g.pixels, at)));
      x += 16;
    }
    let first = g.pixels[row] as i32;
    let last = g.pixels[row + w - 1] as i32;
    rows = rows.with(row, ((3 * first + g.pixels[row + 1] as i32 + 2) / 4) as u8);
    rows = rows.with(row + w - 1, ((3 * last + g.pixels[row + w - 2] as i32 + 2) / 4) as u8);
  }
  let out = __alloc_u8(w * h);
  for y in 0..h {
    let up = (y - 1).max(0) * w;
    let down = (y + 1).min(h - 1) * w;
    let x = 0;
    while (x < w) {
      let at = x.min(w - 16);
      let sides = simd.avg_u8x16(simd.load_u8x16(rows, up + at), simd.load_u8x16(rows, down + at));
      out = simd.with_u8x16(out, y * w + at, simd.avg_u8x16(sides, simd.load_u8x16(rows, y * w + at)));
      x += 16;
    }
  }
  return vision.Gray { width: w, height: h, pixels: out };
}

// The edges of a picture. `xs`, `ys` and `turns` have the column and the
// row of each edge, and the direction across it in degrees, from 0 to
// 179. `number` has, for each pixel, 1 plus the
// position of its edge in those lists, or 0.
struct Edges { width: i32, height: i32, number: i32[], xs: i32[], ys: i32[], turns: i32[] }

// The change across the pixel at the column `x` of a plane, along a row
// and along a column, as the Sobel operator gives it. `up`, `row` and
// `down` are the places of the first pixel of three rows, and `left` and
// `right` are the columns on the two sides of `x`.
@inline
function change(p: [u8], up: i32, row: i32, down: i32, left: i32, x: i32, right: i32): (i32, i32) {
  let a = p[up + left] as i32;
  let c = p[up + right] as i32;
  let q = p[down + left] as i32;
  let r = p[down + right] as i32;
  return (c + 2 * (p[row + right] as i32) + r - a - 2 * (p[row + left] as i32) - q, q + 2 * (p[down + x] as i32) + r - a - 2 * (p[up + x] as i32) - c);
}

// The list of the edges of the picture `g` before the first scan.
function no_edges(g: vision.Gray): Edges {
  return Edges { width: g.width, height: g.height, number: __alloc_i32(g.width * g.height), xs: [], ys: [], turns: [] };
}

// `e` with the edges of a rectangle of the picture `g`: the columns from
// `x0` to `x1 - 1` of the rows from `y0` to `y1 - 1`. `cb` and `cr` are
// the chroma planes of the picture, or two empty planes.
function (own e: Edges) scan(g: vision.Gray, cb: [u8], cr: [u8], x0: i32, x1: i32, y0: i32, y1: i32): Edges {
  let w = g.width;
  let number = e.number;
  let xs = e.xs;
  let ys = e.ys;
  let turns = e.turns;
  let color = cb.len() > 0;
  for y in y0..y1 {
    // A pixel outside the picture is the nearest pixel of the picture.
    let up = (y - 1).max(0) * w;
    let row = y * w;
    let down = (y + 1).min(g.height - 1) * w;
    for x in x0..x1 {
      let left = (x - 1).max(0);
      let right = (x + 1).min(w - 1);
      let (gx, gy) = change(g.pixels, up, row, down, left, x, right);
      // The sums of the products of the changes of the planes: along a
      // row, along a column, and of the two.
      let xx = gx * gx;
      let yy = gy * gy;
      let xy = gx * gy;
      if (color) {
        let (bx, by) = change(cb, up, row, down, left, x, right);
        let (rx, ry) = change(cr, up, row, down, left, x, right);
        xx += CHROMA * (bx * bx + rx * rx);
        yy += CHROMA * (by * by + ry * ry);
        xy += CHROMA * (bx * by + rx * ry);
      }
      // The square of the strength is `xx + yy` at most.
      if (xx + yy >= EDGE * EDGE) {
        let half = (xx - yy) as f64 / 2.0;
        let cross = xy as f64;
        if ((xx + yy) as f64 / 2.0 + (half * half + cross * cross).sqrt() >= (EDGE * EDGE) as f64) {
          xs = xs.append(x);
          ys = ys.append(y);
          turns = turns.append(((cross.atan2(half) * 28.64788975654116).round() as i32 + 180) % 180);
          number = number.with(row + x, xs.len());
        }
      }
    }
  }
  return Edges { width: e.width, height: e.height, number: number, xs: xs, ys: ys, turns: turns };
}

// The edges of the picture `g`. The closing removes a narrow dark band
// between a page and the border of the picture, as it removes text. Thus
// a pixel at most `CLOSE` pixels from the border has the edges of `g`, and
// each other pixel has the edges of the picture after the closing.
function edges(g: vision.Gray, cb: [u8], cr: [u8]): Edges {
  let w = g.width;
  let h = g.height;
  let band = CLOSE + 1;
  let e = no_edges(g);
  e = e.scan(closed(g, CLOSE), cb, cr, band, w - band, band, h - band);
  e = e.scan(g, cb, cr, 0, w, 0, band);
  e = e.scan(g, cb, cr, 0, w, h - band, h);
  e = e.scan(g, cb, cr, 0, band, band, h - band);
  return e.scan(g, cb, cr, w - band, w, band, h - band);
}

// The angle between two directions in degrees, from 0 to 90. A direction
// and its opposite are one direction.
function between(a: i32, b: i32): i32 {
  let d = (a - b + 360) % 180;
  return d.min(180 - d);
}
```

### Lines

A line is the set of the points `(x, y)` with `x * cos + y * sin = far`. `(cos, sin)` is the direction across the line. `far` is the distance of the line from the corner `(0, 0)` in that direction, and it can be negative.

The table of the votes has one row for each degree of the direction and one column for each pixel of `far`. An edge votes only for the directions near its own direction, so the edges of a texture do not make lines.

After the votes, the line is moved to the edges near it: it goes through their middle point, along the direction in which they are longest. The edges of the line then take their votes out of the table. `Tops` has the best cell of each row, so the search for the next line reads only the rows that changed.

```fern
<<lines>>=
// The most lines that `find` examines.
const LINES: i32 = 24;

// The most lines that `find` examines for a page with hidden sides.
const MANY: i32 = 64;

// An edge votes for the directions this many degrees from its own.
const TURN: i32 = 4;

// A line: the direction across it, its distance from the corner (0, 0) in
// that direction, and the direction in degrees from 0 to 179.
struct Line { cos: f64, sin: f64, far: f64, degrees: i32 }

// Whether the edge `k` is on the line: at most `reach` pixels from it, and
// with its direction.
function (e: Edges) near(k: i32, l: Line, reach: f64): boolean {
  let far = (e.xs[k] as f64 + 0.5) * l.cos + (e.ys[k] as f64 + 0.5) * l.sin - l.far;
  return far.abs() <= reach && between(e.turns[k], l.degrees) <= 2 * TURN;
}

// The line through the middle of the edges that are on the line `l`. The
// same line when the edges are too few.
function fitted(e: Edges, l: Line, reach: f64): Line {
  let n = 0.0;
  let sx = 0.0;
  let sy = 0.0;
  let sxx = 0.0;
  let sxy = 0.0;
  let syy = 0.0;
  for k in 0..e.xs.len() {
    if (e.near(k, l, reach)) {
      let x = e.xs[k] as f64 + 0.5;
      let y = e.ys[k] as f64 + 0.5;
      n += 1.0;
      sx += x;
      sy += y;
      sxx += x * x;
      sxy += x * y;
      syy += y * y;
    }
  }
  if (n < 8.0) {
    return l;
  }
  let mx = sx / n;
  let my = sy / n;
  // The direction along the line is the direction in which the points
  // are longest. The direction across it is a quarter turn from that.
  let along = 0.5 * (2.0 * (sxy / n - mx * my)).atan2(sxx / n - mx * mx - (syy / n - my * my));
  let across = along + 1.5707963267948966;
  let degrees = ((across * 57.29577951308232).round() as i32 + 720) % 180;
  return Line { cos: across.cos(), sin: across.sin(), far: mx * across.cos() + my * across.sin(), degrees: degrees };
}

// The cosine and the sine of each degree from 0 to 179.
struct Turns { cosines: f64[], sines: f64[] }

function turns(): Turns {
  let cosines: f64[] = [];
  let sines: f64[] = [];
  for t in 0..180 {
    cosines = cosines.append((t as f64 * 0.017453292519943295).cos());
    sines = sines.append((t as f64 * 0.017453292519943295).sin());
  }
  return Turns { cosines: cosines, sines: sines };
}

// The table of the votes has a row for each degree and a column for each
// distance from `0 - reach` to `reach`. This gives the table after the
// edge `k` adds `by` to each of its cells.
function vote(own cells: i32[], e: Edges, k: i32, by: i32, reach: i32, of: Turns): i32[] {
  let x = e.xs[k] as f64 + 0.5;
  let y = e.ys[k] as f64 + 0.5;
  for dt in 0..2 * TURN + 1 {
    let t = (e.turns[k] + dt - TURN + 180) % 180;
    let cell = t * (2 * reach + 1) + (x * of.cosines[t] + y * of.sines[t]).round() as i32 + reach;
    cells = cells.with(cell, cells[cell] + by);
  }
  return cells;
}

// The cell with the most votes in each row of the table.
struct Tops { votes: i32[], cells: i32[] }

// `tops` with the row `t` of the table read again.
function (own tops: Tops) read(cells: [i32], t: i32, columns: i32): Tops {
  let best = 0;
  let cell = t * columns;
  for k in t * columns..(t + 1) * columns {
    if (cells[k] > best) {
      best = cells[k];
      cell = k;
    }
  }
  return Tops { votes: tops.votes.with(t, best), cells: tops.cells.with(t, cell) };
}

// The row with the most votes.
function (tops: Tops) best(): i32 {
  let row = 0;
  for t in 1..180 {
    if (tops.votes[t] > tops.votes[row]) {
      row = t;
    }
  }
  return row;
}

// The table with the votes of all the edges.
function table(e: Edges, reach: i32, of: Turns): i32[] {
  let cells = __alloc_i32(180 * (2 * reach + 1));
  for k in 0..e.xs.len() {
    cells = vote(cells, e, k, 1, reach, of);
  }
  return cells;
}

// The best cell of each row of the table.
function tops_of(cells: [i32], columns: i32): Tops {
  let tops = Tops { votes: __alloc_i32(180), cells: __alloc_i32(180) };
  for t in 0..180 {
    tops = tops.read(cells, t, columns);
  }
  return tops;
}

// The lines with the most votes, the best first: `most` lines at most. Each
// has votes from `least` edges or more.
function lines(e: Edges, most: i32, least: i32): Line[] {
  let reach = ((e.width * e.width + e.height * e.height) as f64).sqrt().ceil() as i32;
  let columns = 2 * reach + 1;
  let of = turns();
  let cells = table(e, reach, of);
  let tops = tops_of(cells, columns);
  let voted = __alloc_u8(e.xs.len());
  let out: Line[] = [];
  let tries = 0;
  while (out.len() < most && tries < 2 * most) {
    tries += 1;
    let t = tops.best();
    if (tops.votes[t] < least) {
      break;
    }
    let cell = tops.cells[t];
    let first = Line { cos: of.cosines[t], sin: of.sines[t], far: (cell % columns - reach) as f64, degrees: t };
    let l = fitted(e, fitted(e, first, 2.5), 1.5);
    // The edges of the line do not vote for a second line.
    let removed = 0;
    for k in 0..e.xs.len() {
      if (voted[k] == 0u8 && e.near(k, l, 2.5)) {
        cells = vote(cells, e, k, -1, reach, of);
        voted = voted.with(k, 1u8);
        removed += 1;
      }
    }
    if (removed >= least) {
      out = out.append(l);
    }
    // The cell has its votes when no edge of it was on the line.
    cells = cells.with(cell, 0);
    tops = tops.read(cells, t, columns);
    for dt in 0..6 * TURN + 1 {
      tops = tops.read(cells, (l.degrees + dt - 3 * TURN + 180) % 180, columns);
    }
  }
  return out;
}
```

### The edges along a line

A side of a page has edges along its length. For each line, `Track` counts the edges from one end of the line to each of its points. The number of the edges of a part of the line is then the difference of two counts.

A corner of a page can have a fold, and a finger can hide it. Thus the quarter of a side at each end needs only some edges.

```fern
<<support>>=
// The edges along a line. `sums[k]` is the number of the first `k` points
// of the line that have an edge. The point at the index `k` is `k - reach`
// pixels along the line from the point nearest to the corner (0, 0).
struct Track { line: Line, reach: i32, sums: i32[] }

// Whether the pixel of the point has an edge in the direction of `l`.
function edge_at(e: Edges, l: Line, x: f64, y: f64): boolean {
  let px = x.floor() as i32;
  let py = y.floor() as i32;
  if (px < 0 || px >= e.width || py < 0 || py >= e.height) {
    return false;
  }
  let k = e.number[py * e.width + px];
  return k > 0 && between(e.turns[k - 1], l.degrees) <= 20;
}

function track(e: Edges, l: Line): Track {
  let reach = ((e.width * e.width + e.height * e.height) as f64).sqrt().ceil() as i32;
  let sums = __alloc_i32(2 * reach + 2);
  for k in 0..2 * reach + 1 {
    let s = (k - reach) as f64;
    let x = l.far * l.cos - s * l.sin;
    let y = l.far * l.sin + s * l.cos;
    // An edge is 2 or 3 pixels wide, so the pixel on each side counts too.
    let hit = edge_at(e, l, x, y) || edge_at(e, l, x + l.cos, y + l.sin) || edge_at(e, l, x - l.cos, y - l.sin);
    sums = sums.with(k + 1, sums[k] + (if (hit) { 1 } else { 0 }));
  }
  return Track { line: l, reach: reach, sums: sums };
}

// The index of the point of the line that is nearest to (x, y).
function (t: Track) index(p: (f64, f64)): i32 {
  let (x, y) = p;
  return ((y * t.line.cos - x * t.line.sin).round() as i32 + t.reach).max(0).min(2 * t.reach);
}

// The part of the points from the index `from` to the index `to` that have
// an edge, from 0 to 1.
function (t: Track) part(from: i32, to: i32): f64 {
  let low = from.min(to);
  let high = from.max(to);
  return (t.sums[high + 1] - t.sums[low]) as f64 / ((high - low + 1) as f64);
}

// How well the side from `a` to `b` has edges: the part of its length with
// an edge, or 0 when one of its ends has too few edges. A side of a page
// has edges up to its two corners. A line that only goes through the
// corner of a page does not.
function (t: Track) side(a: (f64, f64), b: (f64, f64)): f64 {
  let from = t.index(a);
  let to = t.index(b);
  let low = from.min(to);
  let high = from.max(to);
  let end = ((high - low) / 4).max(2);
  if (t.part(low, low + end) < 0.3 || t.part(high - end, high) < 0.3) {
    return 0.0;
  }
  return t.part(low, high);
}

// How much the line has edges after the two ends of the side from `a` to
// `b`, from 0 to 2. The edges of a side of a page stop at its corners. A
// line of a pattern behind the page does not stop there.
function (t: Track) after(a: (f64, f64), b: (f64, f64)): f64 {
  let from = t.index(a);
  let to = t.index(b);
  let low = from.min(to);
  let high = from.max(to);
  let end = ((high - low) / 4).max(2);
  let last = 2 * t.reach;
  return t.part((low - 2 - end).max(0), (low - 3).max(0)) + t.part((high + 3).min(last), (high + 2 + end).min(last));
}
```

### Four lines as a page

Two lines are opposite sides, and the other two are the sides between them. The corners are the four points where a line of one pair meets a line of the other pair.

```fern
<<quadrilateral>>=
// The point where two lines meet, or `None` for two lines with less than
// 20 degrees between them.
function meet(a: Line, b: Line): Option[(f64, f64)] {
  let below = a.cos * b.sin - b.cos * a.sin;
  if (below.abs() < 0.34) {
    return None;
  }
  return Some(((a.far * b.sin - b.far * a.sin) / below, (a.cos * b.far - b.cos * a.far) / below));
}

// Twice the area of the triangle a, b, c. It is negative when the three
// points go in the direction of a clock in a picture.
function turn_of(a: (f64, f64), b: (f64, f64), c: (f64, f64)): f64 {
  let (ax, ay) = a;
  let (bx, by) = b;
  let (cx, cy) = c;
  return (bx - ax) * (cy - ay) - (by - ay) * (cx - ax);
}

// The area of the four corners when they are the corners of a convex shape
// in the picture, and 0 when they are not.
function area_of(c: [(f64, f64)], width: i32, height: i32): f64 {
  let sign = 0.0;
  for k in 0..4 {
    let (x, y) = c[k];
    if (x < -2.0 || y < -2.0 || x > width as f64 + 2.0 || y > height as f64 + 2.0) {
      return 0.0;
    }
    let turn = turn_of(c[k], c[(k + 1) % 4], c[(k + 2) % 4]);
    if (turn == 0.0 || turn * sign < 0.0) {
      return 0.0;
    }
    sign = turn;
  }
  return (turn_of(c[0], c[1], c[2]) + turn_of(c[0], c[2], c[3])).abs() / 2.0;
}

// A group of four lines as a page: its corners and how good it is.
struct Candidate { corners: (f64, f64)[], score: f64 }

// The four corners of the lines `i` and `j` as opposite sides, and `k` and
// `l` as the sides between them.
function corners_of(tracks: [Track], i: i32, j: i32, k: i32, l: i32): Option[(f64, f64)[]] {
  let Some(c0) = meet(tracks[i].line, tracks[k].line) else {
    return None;
  };
  let Some(c1) = meet(tracks[k].line, tracks[j].line) else {
    return None;
  };
  let Some(c2) = meet(tracks[j].line, tracks[l].line) else {
    return None;
  };
  let Some(c3) = meet(tracks[l].line, tracks[i].line) else {
    return None;
  };
  return Some([c0, c1, c2, c3]);
}

// Whether each side of the four corners is 15 percent or more of the
// smaller dimension of the picture.
function long_sides(c: [(f64, f64)], e: Edges): boolean {
  let least = 0.15 * (e.width.min(e.height) as f64);
  for n in 0..4 {
    if (distance(c[n], c[(n + 1) % 4]) < least) {
      return false;
    }
  }
  return true;
}

// The page of the lines `i` and `j` as opposite sides, and `k` and `l` as
// the sides between them. The score is 0 when they are not a page.
function candidate(e: Edges, tracks: [Track], i: i32, j: i32, k: i32, l: i32): Candidate {
  let none = Candidate { corners: [], score: 0.0 };
  let Some(corners) = corners_of(tracks, i, j, k, l) else {
    return none;
  };
  let area = area_of(corners, e.width, e.height);
  if (area < 0.05 * ((e.width * e.height) as f64) || !long_sides(corners, e)) {
    return none;
  }
  let c0 = corners[0];
  let c1 = corners[1];
  let c2 = corners[2];
  let c3 = corners[3];
  let sides = [tracks[k].side(c0, c1), tracks[j].side(c1, c2), tracks[l].side(c2, c3), tracks[i].side(c3, c0)];
  // A side that goes on after the end of a side of the page has less of
  // its length with an edge. The product makes the larger area of such a
  // group a smaller score.
  let score = area;
  for s in sides {
    if (s < 0.7) {
      return none;
    }
    score *= s;
  }
  let after = tracks[k].after(c0, c1) + tracks[j].after(c1, c2) + tracks[l].after(c2, c3) + tracks[i].after(c3, c0);
  return Candidate { corners: corners, score: score * (1.0 - 0.05 * after) };
}

// The best page of the lines, or `None`.
function best_page(e: Edges, found: [Line]): Option[(f64, f64)[]] {
  let tracks: Track[] = [];
  for l in found {
    tracks = tracks.append(track(e, l));
  }
  let best = Candidate { corners: [], score: 0.0 };
  let n = tracks.len();
  // The pair with the first line of the four is `i` and `j`, so each group
  // of two pairs comes one time.
  for i in 0..n {
    for j in i + 1..n {
      for k in i + 1..n {
        for l in k + 1..n {
          if (k != j && l != j) {
            let c = candidate(e, tracks, i, j, k, l);
            if (c.score > best.score) {
              best = c;
            }
          }
        }
      }
    }
  }
  if (best.score == 0.0) {
    return None;
  }
  return Some(best.corners);
}
```

### A page with hidden sides

A finger, a pen or a second sheet can hide a part of a side. The steps before this one then find no page. A second search accepts a side with edges along 35 percent of its length. Many groups of four lines pass that test: a block of text, a table of numbers, or the things on a desk. These tests select the page:

- Paper has one color near its sides, except where an object is on it. `paper` reads the pixels in a strip 4 pixels inside the four sides. A group needs 80 percent of the strip in that color.
- The color changes at the side of a page. It does not change at the side of a block of text. Thus 80 percent of a strip 4 pixels outside the four sides has a different color.
- Each corner of the page is from 70 to 110 degrees in the picture, and the page fills 10 percent or more of the picture.
- The edges of a side stop at its corners. An edge that goes on after a corner decreases the score more than in the first search.

The closing joins a sheet to the light objects near it. Thus this search reads the edges of the picture before the closing. The text gives more lines, so it examines 64 lines and not 24.

```fern
<<hidden>>=
// The least part of a side with edges, when an object can hide the side.
const SEEN: f64 = 0.35;

// The largest angle between two opposite sides, in degrees. Four corners from
// 70 to 110 degrees permit no larger one.
const TILT: i32 = 40;

// The largest cosine of the angle of a corner: 70 degrees.
const CORNER: f64 = 0.35;

// The least part of the picture that a page with hidden sides fills.
const FILLS: f64 = 0.1;

// The distance from a side to each of the two strips that `paper` reads, in
// pixels.
const STRIP: f64 = 4.0;

// The number of the points of a strip along one side.
const POINTS: i32 = 16;

// The least part of the strip inside the sides with the color of the paper,
// and the least part of the strip outside them with a different color.
const PAPER: f64 = 0.8;

// The largest difference between two pixels of one color: of the luma, and
// of a chroma plane.
struct Near { luma: i32, chroma: i32 }

// The places in a plane of `width` by `height` pixels of the points of the
// strip that is `inside` pixels inside the four sides of `c`. The strip is
// outside them for a negative number.
function strip(c: [(f64, f64)], inside: f64, width: i32, height: i32): i32[] {
  let out: i32[] = [];
  // The sides of a convex shape have its middle on one side.
  let sign = if (turn_of(c[0], c[1], c[2]) > 0.0) { inside } else { -inside };
  for n in 0..4 {
    let (px, py) = c[n];
    let (qx, qy) = c[(n + 1) % 4];
    let long = distance(c[n], c[(n + 1) % 4]);
    let inx = (py - qy) / long * sign;
    let iny = (qx - px) / long * sign;
    for k in 0..POINTS {
      let t = (k as f64 + 0.5) / (POINTS as f64) * 0.9 + 0.05;
      let x = (px + (qx - px) * t + inx).floor() as i32;
      let y = (py + (qy - py) * t + iny).floor() as i32;
      out = out.append(y.max(0).min(height - 1) * width + x.max(0).min(width - 1));
    }
  }
  return out;
}

// The middle value of the pixels of the plane `p` at the places `at`.
function median(p: [u8], at: [i32]): i32 {
  let seen = __alloc_i32(256);
  for k in at {
    seen = seen.with(p[k] as i32, seen[p[k] as i32] + 1);
  }
  let value = 0;
  let sum = seen[0];
  while (sum * 2 < at.len()) {
    value += 1;
    sum += seen[value];
  }
  return value;
}

// The part of the places `at` that have the color `color`, from 0 to 1.
// `planes` has the luma, and then the chroma planes of a picture with color.
function colored(planes: [vision.Gray], color: [i32], at: [i32], near: Near): f64 {
  let good = 0;
  for k in at {
    let same = true;
    for n in 0..planes.len() {
      let most = if (n == 0) { near.luma } else { near.chroma };
      same = same && (planes[n].pixels[k] as i32 - color[n]).abs() <= most;
    }
    if (same) {
      good += 1;
    }
  }
  return good as f64 / (at.len() as f64);
}

// How well the four sides are the sides of paper: the part of the strip
// inside them that has the color of the paper, or 0 when they are not. The
// color of the paper is the middle value of each plane on that strip.
function paper(planes: [vision.Gray], c: [(f64, f64)]): f64 {
  let inside = strip(c, STRIP, planes[0].width, planes[0].height);
  let color: i32[] = [];
  for p in planes {
    color = color.append(median(p.pixels, inside));
  }
  let good = colored(planes, color, inside, Near { luma: 20, chroma: 6 });
  if (good < PAPER) {
    return 0.0;
  }
  let outside = strip(c, -STRIP, planes[0].width, planes[0].height);
  if (colored(planes, color, outside, Near { luma: 8, chroma: 3 }) > 1.0 - PAPER) {
    return 0.0;
  }
  return good;
}

// Whether each corner is from 70 to 110 degrees.
function square(c: [(f64, f64)]): boolean {
  for n in 0..4 {
    let (ax, ay) = c[(n + 3) % 4];
    let (bx, by) = c[n];
    let (cx, cy) = c[(n + 1) % 4];
    let dot = (ax - bx) * (cx - bx) + (ay - by) * (cy - by);
    if (dot.abs() > CORNER * distance(c[n], c[(n + 3) % 4]) * distance(c[n], c[(n + 1) % 4])) {
      return false;
    }
  }
  return true;
}

// A line across two opposite sides: its index, the points where it meets
// them, and the part between these points that has an edge.
struct Cross { track: i32, a: (f64, f64), b: (f64, f64), part: f64 }

// Whether the point is in the picture, or 2 pixels or less from it.
function in_picture(e: Edges, p: (f64, f64)): boolean {
  let (x, y) = p;
  return x >= -2.0 && y >= -2.0 && x <= e.width as f64 + 2.0 && y <= e.height as f64 + 2.0;
}

// The lines that can be a side between the lines `i` and `j`.
function crossing(e: Edges, tracks: [Track], i: i32, j: i32): Cross[] {
  let out: Cross[] = [];
  for k in 0..tracks.len() {
    if (k == i || k == j) {
      continue;
    }
    let Some(a) = meet(tracks[i].line, tracks[k].line) else {
      continue;
    };
    let Some(b) = meet(tracks[j].line, tracks[k].line) else {
      continue;
    };
    if (in_picture(e, a) && in_picture(e, b)) {
      let part = tracks[k].part(tracks[k].index(a), tracks[k].index(b));
      if (part >= SEEN) {
        out = out.append(Cross { track: k, a: a, b: b, part: part });
      }
    }
  }
  return out;
}

// `best`, or the page of the lines `i` and `j` as opposite sides, and `u`
// and `v` as the sides between them, when that page has a larger score. The
// score decreases at each step, so the function stops when it is too small.
function better(e: Edges, tracks: [Track], planes: [vision.Gray], i: i32, j: i32, u: Cross, v: Cross, best: Candidate): Candidate {
  let c = [u.a, u.b, v.b, v.a];
  let area = area_of(c, e.width, e.height);
  if (area < FILLS * ((e.width * e.height) as f64) || area * u.part * v.part <= best.score || !square(c)) {
    return best;
  }
  let first = tracks[i].part(tracks[i].index(u.a), tracks[i].index(v.a));
  let second = tracks[j].part(tracks[j].index(u.b), tracks[j].index(v.b));
  let sides = area * u.part * v.part * first * second;
  if (first < SEEN || second < SEEN || sides <= best.score || !long_sides(c, e)) {
    return best;
  }
  let after = tracks[u.track].after(u.a, u.b) + tracks[j].after(u.b, v.b) + tracks[v.track].after(v.b, v.a) + tracks[i].after(v.a, u.a);
  // `after` is 8 at most. A line that goes on after both ends of each side
  // is not a side, and the score is then below 0.
  let score = sides * (1.0 - 0.2 * after);
  if (score <= best.score) {
    return best;
  }
  let white = paper(planes, c);
  if (score * white * white <= best.score) {
    return best;
  }
  return Candidate { corners: c, score: score * white * white };
}

// The best page of the lines when an object can hide a part of a side, or
// `None`.
function hidden_page(e: Edges, found: [Line], planes: [vision.Gray]): Option[(f64, f64)[]] {
  let tracks: Track[] = [];
  for l in found {
    tracks = tracks.append(track(e, l));
  }
  let best = Candidate { corners: [], score: 0.0 };
  for i in 0..tracks.len() {
    for j in i + 1..tracks.len() {
      if (between(tracks[i].line.degrees, tracks[j].line.degrees) > TILT) {
        continue;
      }
      let across = crossing(e, tracks, i, j);
      for k in 0..across.len() {
        for l in k + 1..across.len() {
          // The two pairs of a group come as `i` and `j` in turn. The pair
          // with the first line of the four is the one to examine.
          if (across[k].track > i) {
            best = better(e, tracks, planes, i, j, across[k], across[l], best);
          }
        }
      }
    }
  }
  if (best.score == 0.0) {
    return None;
  }
  return Some(best.corners);
}
```

### `find`

A camera gives each chroma plane with half the width and half the height of the luma. `chroma_small` gives a chroma plane the size of the reduced picture.

```fern
<<find>>=
// The corners in the direction of a clock, from the corner that is nearest
// to the top left. Each is `k` times as far from the corner (0, 0), and it
// is in a picture of `width` by `height` pixels.
function ordered(c: [(f64, f64)], k: f64, width: i32, height: i32): (f64, f64)[] {
  let step = if (turn_of(c[0], c[1], c[2]) > 0.0) { 1 } else { 3 };
  let first = 0;
  for n in 1..4 {
    let (x, y) = c[n];
    let (bx, by) = c[first];
    if (x + y < bx + by) {
      first = n;
    }
  }
  let out: (f64, f64)[] = [];
  for n in 0..4 {
    let (x, y) = c[(first + n * step) % 4];
    out = out.append(((x * k).max(0.0).min(width as f64), (y * k).max(0.0).min(height as f64)));
  }
  return out;
}

// The chroma plane `c` at the size of a reduced picture of `width` by
// `height` pixels. One pixel of the reduced picture is `k` pixels of the
// luma along a row, and `c` has one pixel for each 2 by 2 pixels of the
// luma.
function chroma_small(c: vision.Gray, width: i32, height: i32, k: i32): vision.Gray {
  if (k % 2 == 0 && c.width / (k / 2) == width && c.height / (k / 2) == height) {
    return reduced(c, k / 2);
  }
  let out = __alloc_u8(width * height);
  for y in 0..height {
    let y0 = (y * k / 2).min(c.height - 1);
    let y1 = ((y + 1) * k / 2).max(y0 + 1).min(c.height);
    for x in 0..width {
      let x0 = (x * k / 2).min(c.width - 1);
      let x1 = ((x + 1) * k / 2).max(x0 + 1).min(c.width);
      let sum = 0;
      for row in y0..y1 {
        for at in row * c.width + x0..row * c.width + x1 {
          sum += c.pixels[at] as i32;
        }
      }
      out = out.with(y * width + x, (sum / ((y1 - y0) * (x1 - x0))) as u8);
    }
  }
  return vision.Gray { width: width, height: height, pixels: out };
}

// The pixels of the chroma plane `n` of `chroma`, or none for a grey picture.
function chroma_pixels(chroma: [vision.Gray], n: i32): u8[] {
  if (chroma.len() == 0) {
    return [];
  }
  return chroma[n].pixels;
}

// The corners of a page with hidden sides in the reduced picture `luma`, with
// its chroma planes in `chroma`.
function second_search(luma: vision.Gray, chroma: [vision.Gray]): Option[(f64, f64)[]] {
  let e = no_edges(luma).scan(luma, chroma_pixels(chroma, 0), chroma_pixels(chroma, 1), 0, luma.width, 0, luma.height);
  let planes = [closed(luma, CLOSE)];
  for c in chroma {
    planes = planes.append(c);
  }
  return hidden_page(e, lines(e, MANY, luma.width.min(luma.height) / 12), planes);
}

// The page in the luma picture `g`. `chroma` has the two chroma planes of
// the picture, or it is empty.
function page_in(g: vision.Gray, chroma: [vision.Gray]): Option[Quad] {
  let (picture, k) = small(g);
  if (picture.width < 24 || picture.height < 24) {
    return None;
  }
  // The mean of the reduction removes the steps of an edge that is not
  // along a row or a column. A picture with no reduction has them.
  let luma = if (k == 1) { smooth(picture) } else { picture };
  let planes: vision.Gray[] = [];
  let even: vision.Gray[] = [];
  for c in chroma {
    let plane = chroma_small(c, picture.width, picture.height, k);
    planes = planes.append(plane);
    even = even.append(if (k == 1) { smooth(plane) } else { plane });
  }
  let e = edges(luma, chroma_pixels(even, 0), chroma_pixels(even, 1));
  let first = best_page(e, lines(e, LINES, luma.width.min(luma.height) / 6));
  let found = if (first.is_some()) { first } else { second_search(luma, planes) };
  let Some(corners) = found else {
    return None;
  };
  return Some(Quad { corners: ordered(corners, k as f64, g.width, g.height) });
}

// The page of a document in the picture, or `None`.
pub function find(g: vision.Gray): Option[Quad] {
  return page_in(g, []);
}

// Whether the plane `c` has one pixel for each 2 by 2 pixels of `g`.
function half_of(c: vision.Gray, g: vision.Gray): boolean {
  return c.width == (g.width + 1) / 2 && c.height == (g.height + 1) / 2 || c.width == g.width / 2 && c.height == g.height / 2;
}

// The page of a document in a picture with color: the luma `y` and the
// chroma planes `cb` and `cr`, which have half the width and half the
// height of `y`. `None` for no page, and for chroma planes of another
// size.
pub function find_color(y: vision.Gray, cb: vision.Gray, cr: vision.Gray): Option[Quad] {
  if (!half_of(cb, y) || !half_of(cr, y)) {
    return None;
  }
  return page_in(y, [cb, cr]);
}
```

### `flatten`

The transform moves a point of the flat picture to a point of the picture of the camera. Along one row of the flat picture, each of its three sums changes by the same step for each pixel. The position of a pixel is one division of two of these sums.

A division for each pixel is slow. Thus `flatten` divides only for a few pixels of each span of 64 pixels, and calculates the positions between them.

The true positions are on a curve. The derivatives of a position have simple formulas. Each is largest at one end of the row, where the page is nearest to the camera. Those limits give the largest error of a span, with one division for each row.

- A curved span is a parabola through the two ends and the middle of the 64 pixels. It has four straight parts of 16 pixels. A page that is a little nearer to the camera at one side needs this shape. A straight line of 64 pixels is then often more than 1/32 of a pixel from the curve.
- A straight span divides one time. A row whose error is above 1/32 of a pixel gets shorter straight spans, down to one pixel.

Each pixel of the flat picture is a mix of four pixels of the picture. `flatten` makes 8 pixels in one step when their positions are near to each other. This is true for a page that is almost upright in the picture. One step along a row of the flat picture is then less than 2 pixels along a row of the picture. It is less than 0.27 of a pixel across the rows. The 8 pixels then come from 16 columns and from 4 rows at most.

`flatten` reads 16 bytes of each of those rows, and a byte shuffle puts each pixel and the pixel to its right into lanes. A row is calm when each of its pixels has such positions, and when the 16 columns and the 4 rows are in the picture. Curved spans must also be correct for it. `flatten` makes the pixels of the other rows one at a time, with straight spans.

A page that is on its side in the picture has no calm rows: one step along a row of the flat picture is one pixel across the rows of the picture. The columns of its flat picture are calm. Thus `flatten` makes the columns of such a page as the rows of a second picture. `columns` then puts each row of that picture into a column.

```fern
<<flatten>>=
// The brightness at a position of the picture between four pixels. `px`
// and `py` are in parts of 1/256 of a pixel, from the middle of the first
// pixel of a row and of a column.
function mix(g: vision.Gray, px: i32, py: i32): u8 {
  let x0 = px >> 8;
  let tx = px & 255;
  let ty = py & 255;
  let x1 = (x0 + 1).min(g.width - 1);
  let above = (py >> 8) * g.width;
  let below = ((py >> 8) + 1).min(g.height - 1) * g.width;
  let top = g.pixels[above + x0] as i32 * (256 - tx) + g.pixels[above + x1] as i32 * tx + 128 >> 8;
  let bottom = g.pixels[below + x0] as i32 * (256 - tx) + g.pixels[below + x1] as i32 * tx + 128 >> 8;
  return (top * (256 - ty) + bottom * ty + 128 >> 8) as u8;
}

// The numbers 0 to 7, as 8 lanes of 16 bits.
function counts(): u8[] {
  let out = __alloc_u8(16);
  for k in 0..8 {
    out = out.with(k * 2, k as u8);
  }
  return out;
}

// The 8 pixels of a row and then the 8 pixels to their right, each mixed
// with the pixel to its right. `right` is the weight of that pixel, of 256,
// and `left` is 256 minus it.
@inline
function mixed(pairs: u8x16, left: u16x8, right: u16x8): u16x8 {
  return simd.shr_u16x8(simd.widen_lo_u8x16(pairs) * left + simd.widen_hi_u8x16(pairs) * right + simd.splat_u16x8(128), 8);
}

// The 16 bytes of the picture from `from`, at the places of `at`.
@inline
function picked(g: vision.Gray, from: i32, at: u8x16): u8x16 {
  return simd.swizzle_u8x16(simd.load_u8x16(g.pixels, from), at);
}

// The lane `k` of `m`, in the byte `k` and in the byte `k + 8`. Each lane
// is below 256.
@inline
function twice(m: u16x8): u8x16 {
  return simd.narrow_u16x8(m, m);
}

// 8 pixels of a row of the flat picture, as lanes of 16 bits. The pixel `k`
// shows the position (x, y) of the picture plus `k` steps, in parts of
// 1/4096 of a pixel. `rx` and `ry` have the steps: the lane `k` is `k` times
// the step. The last of the 8 pixels is (ex, ey) from the first. The row of
// these pixels is calm.
@inline
function eight(g: vision.Gray, rx: u16x8, ry: u16x8, x: i32, y: i32, ex: i32, ey: i32): u16x8 {
  let first = x.min(x + ex) >> 12;
  let above = y >> 12;
  let below = y + ey >> 12;
  let row = above.min(below);
  let px = simd.splat_u16x8(x - (first << 12)) + rx;
  let py = simd.splat_u16x8(y - (row << 12)) + ry;
  let part = simd.splat_u16x8(255);
  let col = simd.shr_u16x8(px, 12);
  // No pixel of a calm row is to the right of column 14, so the limit
  // changes no lane. With it, each index is below 16.
  let at = simd.narrow_u16x8(col, simd.min_u16x8(col + simd.splat_u16x8(1), simd.splat_u16x8(15)));
  let from = row * g.width + first;
  let top = picked(g, from, at);
  let bottom = picked(g, from + g.width, at);
  let rows = above.max(below) - row;
  if (rows > 0) {
    // The positions are in two or three rows, so the pixels come from
    // three or four rows.
    // The row of each pixel, from `row`: 0, 1 or 2.
    let line = twice(simd.shr_u16x8(py, 12));
    let first_row = simd.eq_u8x16(line, simd.splat_u8x16(0 as u8));
    let third = picked(g, from + 2 * g.width, at);
    top = simd.select_u8x16(top, bottom, first_row);
    bottom = simd.select_u8x16(bottom, third, first_row);
    if (rows > 1) {
      let last = simd.eq_u8x16(line, simd.splat_u8x16(2 as u8));
      top = simd.select_u8x16(third, top, last);
      bottom = simd.select_u8x16(picked(g, from + 3 * g.width, at), bottom, last);
    }
  }
  let right = simd.and_u16x8(simd.shr_u16x8(px, 4), part);
  let left = simd.splat_u16x8(256) - right;
  let down = simd.and_u16x8(simd.shr_u16x8(py, 4), part);
  return simd.shr_u16x8(mixed(top, left, right) * (simd.splat_u16x8(256) - down) + mixed(bottom, left, right) * down + simd.splat_u16x8(128), 8);
}

// A span has 2 to this power pixels at most.
const SPAN: i32 = 6;

// How far the straight line of a span can be from the true position, in
// parts of 1/65536 of a pixel: 1/32 of a pixel.
const NEAR: f64 = 2048.0;

// No position is farther than this from the first pixel, in parts of
// 1/65536 of a pixel.
const FAR: i64 = 1099511627776i64;

// A row of the flat picture. The pixel `x` of the row shows the point
// ((sx + ax * x) / (sw + aw * x), (sy + ay * x) / (sw + aw * x)) of the
// picture.
struct Row { sx: f64, sy: f64, sw: f64, ax: f64, ay: f64, aw: f64 }

// The position that the pixel `x` of the row shows, in parts of 1/65536 of
// a pixel, from the middle of the first pixel of a row and of a column. It
// can be very far from the picture.
@inline
function (r: Row) place(x: i32): (i64, i64) {
  let fx = x as f64;
  let scale = 65536.0 / (r.sw + r.aw * fx);
  return (((r.sx + r.ax * fx) * scale - 32767.5) as i64, ((r.sy + r.ay * fx) * scale - 32767.5) as i64);
}

// The position that the pixel `x` of the row shows, at most FAR from the
// first pixel.
function (r: Row) at(x: i32): (i64, i64) {
  let (px, py) = r.place(x);
  return (px.max(-FAR).min(FAR), py.max(-FAR).min(FAR));
}

// The limits of the positions of a row, in parts of 1/65536 of a pixel. No
// step from a pixel to the next is above `along` in a row of the picture or
// above `across` across the rows. `bend` and `twist` limit the second and
// the third derivative of a position.
struct Limits { along: f64, across: f64, bend: f64, twist: f64 }

// The limits of the first `width` pixels of the row. The derivative of
// (sx + ax * x) / w is (ax * sw - sx * aw) / w^2, where w is the divisor
// sw + aw * x. Each further derivative multiplies it by aw / w, by -2 and
// then by -3. The least divisor is at one end of the row. A row whose
// divisor goes through zero has no limits.
function (r: Row) limits(width: i32): Option[Limits] {
  let last = r.sw + r.aw * (width as f64);
  if (r.sw * last <= 0.0) {
    return None;
  }
  let least = r.sw.abs().min(last.abs());
  let scale = 65536.0 / (least * least);
  let along = (r.ax * r.sw - r.sx * r.aw).abs() * scale;
  let across = (r.ay * r.sw - r.sy * r.aw).abs() * scale;
  let turn = r.aw.abs() / least;
  let bend = 2.0 * turn * along.max(across);
  return Some(Limits { along: along, across: across, bend: bend, twist: 3.0 * turn * bend });
}

// The spans of the row have 2 to this power pixels: the largest power, at
// most SPAN, for which a span is straight. The straight line between the ends
// of a span of `n` pixels is at most n^2 / 8 times the second derivative from
// the true position.
function (l: Limits) span(): i32 {
  let power = SPAN;
  let far = l.bend * (((1 << 2 * SPAN) / 8) as f64);
  // A row with extreme numbers can have a limit that is not a number. It gets
  // spans of one pixel.
  while (power > 0 && !(far <= NEAR)) {
    far /= 4.0;
    power -= 1;
  }
  return power;
}

// True when curved spans of 64 pixels are near to the true positions. A
// curved span is a parabola through the true positions of its two ends and
// of its middle, as straight parts of 16 pixels. The parabola is at most
// n^3 / 124 times the third derivative from the true position.
function (l: Limits) curved(): boolean {
  return l.bend * 32.0 + l.twist * 2115.0 <= NEAR;
}

// `out` with `n` pixels from `to`, one pixel at a time. The first pixel
// shows the position (x, y) of the picture, and each pixel is (dx, dy) from
// the pixel before it, in parts of 1/65536 of a pixel. A position out of
// the picture shows the nearest pixel of the picture.
function one_by_one(own out: u8[], g: vision.Gray, to: i32, n: i32, x: i64, y: i64, dx: i64, dy: i64): u8[] {
  let last_x = (g.width - 1) * 256;
  let last_y = (g.height - 1) * 256;
  let ax = x;
  let ay = y;
  for k in 0..n {
    out = out.with(to + k, mix(g, ((ax >> 8) as i32).max(0).min(last_x), ((ay >> 8) as i32).max(0).min(last_y)));
    ax += dx;
    ay += dy;
  }
  return out;
}

// The largest step along a row of the picture for which `eight` reads its
// 8 pixels from 16 columns, and the largest step across the rows for which
// it reads them from 4 rows. Each is in parts of 1/65536 of a pixel.
const ALONG: f64 = 130000.0;

const ACROSS: f64 = 18000.0;

// True when `calm_row` can make a row of `width` pixels with the limits `l`:
// its curved spans are near to the true positions, and `eight` can make each
// pixel. The positions of a row are each between those of its two ends.
// At the two ends, the picture has 16 columns and 4 rows from the first
// pixel that `eight` reads, and the steps are not above ALONG and ACROSS.
function (r: Row) calm(l: Limits, g: vision.Gray, width: i32): boolean {
  if (width < 16 || !(l.along < ALONG && l.across < ACROSS && l.curved())) {
    return false;
  }
  let (ax, ay) = r.at(0);
  let (dx, dy) = r.at(width);
  let right = (g.width - 18) as i64 << 16i64;
  let bottom = (g.height - 5) as i64 << 16i64;
  return ax.min(dx) >= 65536i64 && ay.min(dy) >= 65536i64 && ax.max(dx) < right && ay.max(dy) < bottom;
}

// `out` with 16 pixels of a calm row, from `to`. The first pixel shows the
// position (x, y) of the picture, and the pixel after the last one is (dx,
// dy) from there, in parts of 1/65536 of a pixel. `count` has the numbers 0
// to 7.
@inline
function sixteen(own out: u8[], g: vision.Gray, count: u16x8, to: i32, x: i64, y: i64, dx: i64, dy: i64): u8[] {
  let sx = (dx >> 8i64) as i32;
  let sy = (dy >> 8i64) as i32;
  let rx = count * simd.splat_u16x8(sx & 65535);
  let ry = count * simd.splat_u16x8(sy & 65535);
  let ex = 7 * sx;
  let ey = 7 * sy;
  let low = eight(g, rx, ry, (x >> 4i64) as i32, (y >> 4i64) as i32, ex, ey);
  let high = eight(g, rx, ry, (x + (dx >> 1i64) >> 4i64) as i32, (y + (dy >> 1i64) >> 4i64) as i32, ex, ey);
  return simd.with_u8x16(out, to, simd.narrow_u16x8(low, high));
}

// `out` with the pixels of a calm row, which starts at `to`. The straight
// line of 16 pixels and a curved span of 64 pixels are near to the true
// positions.
function calm_row(own out: u8[], g: vision.Gray, steps: [u8], r: Row, to: i32, width: i32): u8[] {
  let count = simd.load_view_u16x8(steps, 0);
  let x = 0;
  let (px, py) = r.place(0);
  while (x + 64 <= width) {
    let (mx, my) = r.place(x + 32);
    let (qx, qy) = r.place(x + 64);
    // The first of the four parts is (dx, dy) long. Each other part is (cx,
    // cy) longer than the part before it.
    let cx = px + qx - 2i64 * mx >> 2i64;
    let cy = py + qy - 2i64 * my >> 2i64;
    let dx = mx - px - cx >> 1i64;
    let dy = my - py - cy >> 1i64;
    for part in 0..4 {
      out = sixteen(out, g, count, to + x, px, py, dx, dy);
      px += dx;
      py += dy;
      dx += cx;
      dy += cy;
      x += 16;
    }
    px = qx;
    py = qy;
  }
  while (x < width) {
    // The last 16 pixels end at the end of the row.
    let from = x.min(width - 16);
    let (fx, fy) = r.place(from);
    let (ex, ey) = r.place(from + 16);
    out = sixteen(out, g, count, to + from, fx, fy, ex - fx, ey - fy);
    x += 16;
  }
  return out;
}

// `out` with the pixels of one row, which starts at `to`. `steps` is
// `counts()`.
function flat_row(own out: u8[], g: vision.Gray, steps: [u8], r: Row, to: i32, width: i32): u8[] {
  let power = 0;
  if let Some(l) = r.limits(width) {
    if (r.calm(l, g, width)) {
      return calm_row(out, g, steps, r, to, width);
    }
    power = l.span();
  }
  let (px, py) = r.at(0);
  let x = 0;
  while (x < width) {
    let n = (1 << power).min(width - x);
    let (qx, qy) = r.at(x + n);
    // Only the last span of a row can be shorter.
    let whole = n == 1 << power;
    let dx = if (whole) { qx - px >> power as i64 } else { (qx - px) / (n as i64) };
    let dy = if (whole) { qy - py >> power as i64 } else { (qy - py) / (n as i64) };
    out = one_by_one(out, g, to + x, n, px, py, dx, dy);
    px = qx;
    py = qy;
    x += n;
  }
  return out;
}

// The row `y` of the flat picture that the transform `t` makes.
function row_of(t: vision.Transform, y: i32): Row {
  let fy = y as f64 + 0.5;
  return Row { sx: t.a * 0.5 + t.b * fy + t.c, sy: t.d * 0.5 + t.e * fy + t.f, sw: t.g * 0.5 + t.h * fy + t.i, ax: t.a, ay: t.d, aw: t.g };
}

// The pixels of the flat picture of `width` by `height` pixels that the
// transform `t` makes from `g`.
function flat_rows(g: vision.Gray, t: vision.Transform, width: i32, height: i32): u8[] {
  let out = __alloc_u8(width * height);
  let steps = counts();
  for y in 0..height {
    out = flat_row(out, g, steps, row_of(t, y), y * width, width);
  }
  return out;
}

// The transform from a rectangle of `width` by `height` to the corners
// `a`, `b`, `c` and `d`, clockwise from the corner at (0, 0).
function onto(width: i32, height: i32, a: (f64, f64), b: (f64, f64), c: (f64, f64), d: (f64, f64)): Option[vision.Transform] {
  let w = width as f64;
  let h = height as f64;
  return vision.quad_to_quad([(0.0, 0.0), (w, 0.0), (w, h), (0.0, h)], [a, b, c, d]);
}

// True when the row in the middle of the flat picture is calm.
function calm_middle(g: vision.Gray, t: vision.Transform, width: i32, height: i32): boolean {
  let r = row_of(t, height / 2);
  return match (r.limits(width)) { Some(l) => r.calm(l, g, width), None => false };
}

// The columns of a picture as rows. `from` has `height` rows of `width`
// pixels, and the result has `width` rows of `height` pixels. The loop goes
// through squares of 32 pixels, so that the pixels of a square stay in the
// cache.
function columns(from: [u8], width: i32, height: i32): u8[] {
  let out = __alloc_u8(width * height);
  let top = 0;
  while (top < height) {
    let rows = (top + 32).min(height);
    for x in 0..width {
      for y in top..rows {
        out = out.with(x * height + y, from[y * width + x]);
      }
    }
    top = rows;
  }
  return out;
}

// A picture of `width` by `height` pixels in which the page `q` of the
// picture `g` fills the rectangle.
pub function flatten(g: vision.Gray, q: Quad, width: i32, height: i32): Option[vision.Gray] {
  if (width < 1 || height < 1) {
    return None;
  }
  let Some(t) = onto(width, height, q.corners[0], q.corners[1], q.corners[2], q.corners[3]) else {
    return None;
  };
  // A page that is on its side in the picture has calm columns and no calm
  // rows. `across` makes its columns as rows.
  let Some(across) = onto(height, width, q.corners[0], q.corners[3], q.corners[2], q.corners[1]) else {
    return None;
  };
  if (!calm_middle(g, t, width, height) && calm_middle(g, across, height, width)) {
    let made = flat_rows(g, across, height, width);
    return Some(vision.Gray { width: width, height: height, pixels: columns(made, height, width) });
  }
  return Some(vision.Gray { width: width, height: height, pixels: flat_rows(g, t, width, height) });
}
```

### `clean`

The paper is the lightest part of a block, but the lightest pixel of a block can be noise. Thus the paper of a block is the brightness that 90 percent of its pixels are below.

A block that is full of text or of a dark figure has no paper. The light on a page changes slowly from place to place, and a figure has a sharp border. Thus no block has less than 7/8 of the paper of a block adjacent to it. `slow` goes through the grid two times, one time in each direction, and each block takes that part of the blocks before it.

The mean of 2 by 2 pixels has less noise than one pixel, and a picture of such means has a quarter of the pixels. Thus `papers` counts the means, when the picture is large enough for the kernel of `halved`.

The gain of a block is the quotient of 255 and its paper. Each pixel has the gain of its position between the middles of four blocks, and `clean` multiplies the pixel by its gain. Thus paper becomes 255. A multiplication is quicker than a division, and 16 pixels go through it in one step.

A gain is a number of 16 bits in parts of 1/256, and a lane of 16 bits holds a product of two bytes. Thus each multiplication by a gain is two products: one with its high byte and one with its low byte.

```fern
<<clean>>=
// The brightness that 90 percent of the pixels from (x0, y0) to before
// (x1, y1) are below.
function paper_of(g: vision.Gray, x0: i32, y0: i32, x1: i32, y1: i32): i32 {
  let seen = __alloc_i32(256);
  for y in y0..y1 {
    for x in x0..x1 {
      let v = g.pixels[y * g.width + x] as i32;
      seen = seen.with(v, seen[v] + 1);
    }
  }
  let above = (x1 - x0) * (y1 - y0) / 10;
  let level = 255;
  let sum = seen[255];
  while (level > 0 && sum <= above) {
    level -= 1;
    sum += seen[level];
  }
  return level;
}

// The cell at (x, y) of a grid times `part` / 64, or 0 for a cell outside
// the grid.
function part_of(grid: [i32], across: i32, down: i32, x: i32, y: i32, part: i32): i32 {
  if (x < 0 || x >= across || y < 0 || y >= down) {
    return 0;
  }
  return grid[y * across + x] * part / 64;
}

// The grid with no cell below 7/8 of a cell adjacent to it. `step` is 1
// for the cells from the first to the last, and each cell then takes the
// cells before it. `step` is -1 for the opposite direction.
function slow(own grid: i32[], across: i32, down: i32, step: i32): i32[] {
  for n in 0..across * down {
    let at = if (step == 1) { n } else { across * down - 1 - n };
    let x = at % across;
    let y = at / across;
    // A cell at a corner is 1.41 cells away, and 53/64 is 7/8 to that power.
    let side = part_of(grid, across, down, x - step, y, 56).max(part_of(grid, across, down, x, y - step, 56));
    let corner = part_of(grid, across, down, x - step, y - step, 53).max(part_of(grid, across, down, x + step, y - step, 53));
    grid = grid.with(at, grid[at].max(side).max(corner));
  }
  return grid;
}

// For each pixel of a row or of a column, the block whose middle is before
// it, and how far the pixel is to the next middle in parts of 1/256.
function places(length: i32, block: i32, cells: i32): (i32[], i32[]) {
  let first = __alloc_i32(length);
  let part = __alloc_i32(length);
  for p in 0..length {
    // The position in parts of 1/256 of a block, from the middle of block 0.
    let at = ((2 * p + 1) * 128 / block - 128).max(0).min((cells - 1) * 256);
    first = first.with(p, (at / 256).min((cells - 2).max(0)));
    part = part.with(p, at - first[p] * 256);
  }
  return (first, part);
}

// The number that makes paper of the brightness `paper` white, in parts of
// 1/256. It is below 128 times.
function gain_of(paper: i32): i32 {
  return ((65280 + paper.max(1) - 1) / paper.max(1)).min(32767);
}

// For each row of blocks, the gain at each pixel of a row through the
// middles of the blocks: two bytes for each pixel, the low byte first.
function gain_lines(gains: [i32], across: i32, down: i32, column: [i32], part: [i32]): u8[] {
  let width = column.len();
  let lines = __alloc_u8(down * width * 2);
  for by in 0..down {
    for x in 0..width {
      let left = gains[by * across + column[x]];
      let right = gains[by * across + (column[x] + 1).min(across - 1)];
      let gain = left * (256 - part[x]) + right * part[x] + 255 >> 8;
      let at = (by * width + x) * 2;
      lines = lines.with(at, (gain & 255) as u8);
      lines = lines.with(at + 1, (gain >> 8) as u8);
    }
  }
  return lines;
}

// The gains of 8 pixels between two lines of gains. `above` and `below`
// have the 8 gains of each line, and `part` of 256 is how far the pixels
// are from the first line to the second. Equal gains stay the same.
function gains_between(above: u16x8, below: u16x8, part: i32): u16x8 {
  let low = simd.splat_u16x8(255);
  let near = simd.splat_u16x8(256 - part);
  let far = simd.splat_u16x8(part);
  let whole = simd.shr_u16x8(above, 8) * near + simd.shr_u16x8(below, 8) * far;
  return whole + simd.shr_u16x8(simd.and_u16x8(above, low) * near + simd.and_u16x8(below, low) * far + low, 8);
}

// 8 pixels times their gains. A product above 255 is in the limits of a
// lane of `u8x16` after `simd.narrow_u16x8`.
function gained(pixels: u16x8, gains: u16x8): u16x8 {
  let part = pixels * simd.and_u16x8(gains, simd.splat_u16x8(255)) + simd.splat_u16x8(128);
  return pixels * simd.shr_u16x8(gains, 8) + simd.shr_u16x8(part, 8);
}

// One pixel times its gain between two lines, as `gains_between` and
// `gained` calculate it.
function gained_one(pixel: i32, above: i32, below: i32, part: i32): u8 {
  let gain = (above >> 8) * (256 - part) + (below >> 8) * part + ((above & 255) * (256 - part) + (below & 255) * part + 255 >> 8);
  return (pixel * (gain >> 8) + (pixel * (gain & 255) + 128 >> 8)).min(255) as u8;
}

// The gain of two bytes at `at` of the lines.
function gain_at(lines: [u8], at: i32): i32 {
  return lines[at] as i32 | lines[at + 1] as i32 << 8;
}

// `out` with one row of the clean picture. The row starts at `at` of the
// picture. `above` and `below` are the starts of its two lines of gains.
function clean_row(own out: u8[], g: vision.Gray, lines: [u8], at: i32, above: i32, below: i32, part: i32): u8[] {
  let x = 0;
  while (x + 16 <= g.width) {
    let pixels = simd.load_view_u8x16(g.pixels, at + x);
    let first = gained(simd.widen_lo_u8x16(pixels), gains_between(simd.load_view_u16x8(lines, above + x * 2), simd.load_view_u16x8(lines, below + x * 2), part));
    let second = gained(simd.widen_hi_u8x16(pixels), gains_between(simd.load_view_u16x8(lines, above + x * 2 + 16), simd.load_view_u16x8(lines, below + x * 2 + 16), part));
    out = simd.with_u8x16(out, at + x, simd.narrow_u16x8(first, second));
    x += 16;
  }
  while (x < g.width) {
    out = out.with(at + x, gained_one(g.pixels[at + x] as i32, gain_at(lines, above + x * 2), gain_at(lines, below + x * 2), part));
    x += 1;
  }
  return out;
}

// The first and the end of the pixels of a block along one dimension, in
// a picture that has `length` pixels there and one pixel for each `k`
// pixels of the block. The block starts at `from`, and it has one pixel or
// more in the picture.
function along(from: i32, block: i32, k: i32, length: i32): (i32, i32) {
  let first = (from / k).min(length - 1);
  return (first, ((from + block) / k).min(length).max(first + 1));
}

// The brightness of the paper in each block of the picture. A picture of
// 32 pixels or more in each dimension gives the brightness of the means of
// each 2 by 2 pixels, which is the same paper with less noise.
function papers(g: vision.Gray, block: i32, across: i32, down: i32): i32[] {
  let k = if (g.width.min(g.height) >= 32) { 2 } else { 1 };
  let from = if (k == 2) { halved(g) } else { g };
  let grid = __alloc_i32(across * down);
  for by in 0..down {
    let (y0, y1) = along(by * block, block, k, from.height);
    for bx in 0..across {
      let (x0, x1) = along(bx * block, block, k, from.width);
      grid = grid.with(by * across + bx, paper_of(from, x0, y0, x1, y1));
    }
  }
  return grid;
}

// The blocks of a picture: the side of a block in pixels, and the number
// of blocks across and down.
struct Blocks { block: i32, across: i32, down: i32 }

function blocks_of(width: i32, height: i32): Blocks {
  let block = (width.max(height) / 48).max(8);
  return Blocks { block: block, across: (width + block - 1) / block, down: (height + block - 1) / block };
}

// The grid with no cell below 7/8 of a cell adjacent to it, in each
// direction.
function slow_each_way(own grid: i32[], b: Blocks): i32[] {
  return slow(slow(grid, b.across, b.down, 1), b.across, b.down, -1);
}

// The picture with each pixel times its gain. `papers` has the brightness
// of the paper in each block.
function with_white(g: vision.Gray, papers: i32[], b: Blocks): vision.Gray {
  let gains = papers.map((paper: i32): i32 => gain_of(paper));
  let (column, column_part) = places(g.width, b.block, b.across);
  let (row, row_part) = places(g.height, b.block, b.down);
  let lines = gain_lines(gains, b.across, b.down, column, column_part);
  let out = __alloc_u8(g.width * g.height);
  for y in 0..g.height {
    let below = (row[y] + 1).min(b.down - 1);
    out = clean_row(out, g, lines, y * g.width, row[y] * g.width * 2, below * g.width * 2, row_part[y]);
  }
  return vision.Gray { width: g.width, height: g.height, pixels: out };
}

// The picture with white paper: no shadow and no gradient of light.
pub function clean(g: vision.Gray): vision.Gray {
  let b = blocks_of(g.width, g.height);
  return with_white(g, slow_each_way(papers(g, b.block, b.across, b.down), b), b);
}
```

### `clean_color`

A shadow makes the three colors of a pixel darker by one factor. Thus the gain of the green is correct for the red and the blue also, and a color keeps its hue. The green is the brightness here, because it is the largest part of the luma.

The light on a page has a color, and the paper then has a cast. In a block with paper, the paper of the red divided by the paper of the green is the cast of the red. A block has paper when `slow` did not change it. The cast of the page is the median of the casts of those blocks. Thus a figure with a color in some blocks does not change it. The paper of the red in each block is then the paper of the green times the cast.

A gain that changes with each color in each block makes the paper white also. But a block in the middle of a red figure has no paper. The three gains of that block are then wrong by different factors. The figure gets a different color in its middle.

```fern
<<clean color>>=
// The median of the paper of `plane` for each 256 of the paper of the
// green, in the blocks that have paper. `green` has the paper of each
// block of the green, and `slowed` is `green` after `slow_each_way`.
function cast_of(plane: [i32], green: [i32], slowed: [i32]): i32 {
  let seen = __alloc_i32(1024);
  let count = 0;
  for n in 0..green.len() {
    if (green[n] >= slowed[n] && green[n] > 0) {
      let cast = (plane[n] * 256 / green[n]).min(1023);
      seen = seen.with(cast, seen[cast] + 1);
      count += 1;
    }
  }
  let cast = 0;
  let below = seen[0];
  while (cast < 1023 && below * 2 <= count) {
    cast += 1;
    below += seen[cast];
  }
  return if (count == 0) { 256 } else { cast.max(1) };
}

// The color picture with white paper: no shadow, no gradient of light and
// no cast of the color of the light.
pub function clean_color(c: vision.Color): vision.Color {
  let b = blocks_of(c.green.width, c.green.height);
  let green = papers(c.green, b.block, b.across, b.down);
  let slowed = slow_each_way(green.clone(), b);
  let red = cast_of(papers(c.red, b.block, b.across, b.down), green, slowed);
  let blue = cast_of(papers(c.blue, b.block, b.across, b.down), green, slowed);
  return vision.Color {
    red: with_white(c.red, slowed.map((paper: i32): i32 => paper * red / 256), b),
    green: with_white(c.green, slowed, b),
    blue: with_white(c.blue, slowed.map((paper: i32): i32 => paper * blue / 256), b),
  };
}
```

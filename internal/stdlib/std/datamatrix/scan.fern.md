# Data Matrix scanner

This module finds the Data Matrix symbols in a picture and reads them. It finds the two solid sides of a symbol in the outline of a dark shape. Then it follows the two sides that have alternate modules, takes one sample for each module, and gives the modules to `std/datamatrix`.

## Model

`symbols(g)` takes a grey picture of `std/vision` and gives each symbol that it reads. `symbols_in(p)` takes a `vision.Picture`, for a program that gives one frame to two or more scanners.

A `Symbol` has the `Reading` of `std/datamatrix` and the four corners of the symbol in the picture. The corners are in the sequence top left, top right, bottom right and bottom left of the symbol, so a caller can draw the outline.

The scanner does these steps.

1. It makes the dark and light pixels with `vision.levels`.
2. It looks along rows of the picture for the start of a dark shape, and it follows the outline of the shape. The solid sides of a symbol and its other dark modules are one shape, because the solid sides touch each row and each column. The scanner does not follow a shape in a symbol that it read.
3. It makes the outline simpler: each part that is near a straight line becomes one side. Two long sides that meet at a corner are a candidate for the solid sides.
4. It puts a line through each of the two sides. The thickness of each solid side gives the size of a module.
5. It follows each of the two other sides from the end of a solid side. Such a side has alternate dark and light modules. The scanner puts a line through the outer edges of the dark modules.
6. The four lines cross at the four corners, and the corners give the perspective transform. The scanner counts the modules in the brightness along each alternate side, and the counts give the size of the symbol.
7. It examines the solid lines and the alternate lines of each region through the transform. A shape that is not a symbol stops here.
8. It reads the dark pixel or the light pixel at the middle of each module, and decodes the modules.

## Contracts

- A module must be 2 pixels wide or more. The symbol can have any rotation, and it can be in a mirror.
- The symbol must be dark on a light background, with a quiet zone of one module around it.
- When a candidate has four sides and `symbols` reads no symbol with `vision.levels`, it tries again with `vision.levels_global`. One level for the full picture is better for a picture with much noise. A dark shape with no alternate sides, for example a barcode, does not start the second pass.
- A corner of a `Symbol` is accurate to one module.
- A candidate that does not decode gives no symbol. The scanner gives no partial result and no error.
- One transform gives the position of each module. A symbol on a surface that is not flat can fail.
- The opposite sides of a symbol are parallel only in a picture from far away. The scanner reads a symbol whose opposite sides are at 40 degrees to each other.
- The scanner follows the outline of each dark shape that a row of its search crosses. It examines at most 64 candidates in one picture.

## Executable example

```fern test name=std-datamatrix-scan-example
import "std/datamatrix";
import "std/datamatrix/scan";
import "std/utf8";
import "std/vision";

function main(): i32 {
  let Ok(code) = datamatrix.encode("fern".as_bytes()) else { return 1; };
  // Draw the symbol with 4 pixels for each module and a border of 16 pixels.
  let side = code.rows * 4 + 32;
  let pixels = __alloc_u8(side * side);
  for y in 0..side {
    for x in 0..side {
      let dark = code.dark((x - 16) / 4, (y - 16) / 4) && x >= 16 && y >= 16;
      pixels = pixels.with(y * side + x, (if (dark) { 20 } else { 230 }) as u8);
    }
  }
  let Some(picture) = vision.gray(side, side, pixels) else { return 2; };
  let found = scan.symbols(picture);
  if (found.len() != 1) { return 3; }
  if (utf8.from_bytes_lossy(found[0].reading.bytes()) != "fern") { return 4; }
  let (x, y) = found[0].corners[0];
  if ((x - 16.0).abs() > 1.0 || (y - 16.0).abs() > 1.0) { return 5; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<introduction>>

<<types>>

<<outline>>

<<corners>>

<<solid sides>>

<<alternate sides>>

<<frame>>

<<read>>
```

### Introduction

```fern
<<introduction>>=
// Data Matrix scanner: finds the Data Matrix symbols in a grey picture and
// reads them.

import "std/datamatrix";
import "std/f64";
import "std/i32";
import "std/option";
import "std/result";
import "std/vision";
```

### Types

```fern
<<types>>=
// A symbol in a picture: what it holds, and its corners in the sequence
// top left, top right, bottom right, bottom left.
pub struct Symbol { reading: datamatrix.Reading, corners: (f64, f64)[] }

// A line as a point and a unit step.
struct Line { x: f64, y: f64, dx: f64, dy: f64 }
```

### Outline

The outline of a shape goes along the edges between its dark pixels and the light pixels around them. A point of the outline is a corner of a pixel. Thus the pixel in column `x` and row `y` has the points `(x, y)` and `(x + 1, y + 1)`. The scanner goes along the outline with the dark pixels on its right. At each point it looks at the two pixels ahead. Dark pixels that touch only at a corner are one shape.

The search starts an outline at the left edge of a run of dark pixels, on each row of the search. An outline can cross many rows of the search, so the scanner marks each such edge that it goes along. The outline of a hole in a shape goes around in the opposite direction, and the sign of the area shows it.

```fern
<<outline>>=
// The distance between the rows of the search.
const STEP: i32 = 8;

// A shape must have this number of pixels along each axis.
const LEAST: i32 = 14;

// The step of each direction. The direction 0 is up, 1 is right, 2 is down
// and 3 is left.
const DX: i32[] = [0, 1, 0, -1];

const DY: i32[] = [-1, 0, 1, 0];

// The pixel ahead on the left of a point, for each direction, as an offset
// from the pixel below and to the right of the point. The pixel ahead on
// the right is that of the next direction.
const AX: i32[] = [-1, 0, 0, -1];

const AY: i32[] = [-1, -1, 0, 0];

// The direction of the outline after the point (x, y), which it reached in
// the direction `d`.
function turn(m: vision.Mask, x: i32, y: i32, d: i32): i32 {
  if (m.at(x + AX[d], y + AY[d])) {
    return (d + 3) % 4;
  }
  let right = (d + 1) % 4;
  return if (m.at(x + AX[right], y + AY[right])) { d } else { right };
}

// The dimensions of an outline. `area` is more than 0 for the outline of a
// shape, and less than 0 for the outline of a hole.
struct Outline { left: i32, top: i32, right: i32, bottom: i32, area: i32 }

// True for the outline of a shape that is sufficiently large for a symbol.
function (o: Outline) large(): boolean {
  return o.area > 0 && o.right - o.left >= LEAST && o.bottom - o.top >= LEAST;
}

// The outline that goes up the left edge of the dark pixel (x, y). `seen`
// gets a mark for each left edge on a row of the search.
function measure(m: vision.Mask, own seen: u8[], x: i32, y: i32): (u8[], Outline) {
  let px = x;
  let py = y + 1;
  let d = 0;
  let left = x;
  let right = x;
  let top = y;
  let bottom = y + 1;
  let area = 0;
  let going = true;
  while (going) {
    if (d == 0) {
      area -= px;
      if ((py - 1) % STEP == 0) {
        seen = seen.with((py - 1) / STEP * m.width + px, 1u8);
      }
    } else if (d == 2) {
      area += px;
    }
    px += DX[d];
    py += DY[d];
    left = left.min(px);
    right = right.max(px);
    top = top.min(py);
    bottom = bottom.max(py);
    d = turn(m, px, py, d);
    going = px != x || py != y + 1 || d != 0;
  }
  return (seen, Outline { left: left, top: top, right: right, bottom: bottom, area: area });
}

// The points where the outline of `measure` changes its direction.
function vertices(m: vision.Mask, x: i32, y: i32): (i32[], i32[]) {
  let xs: i32[] = [];
  let ys: i32[] = [];
  let px = x;
  let py = y + 1;
  let d = 0;
  let going = true;
  while (going) {
    px += DX[d];
    py += DY[d];
    let next = turn(m, px, py, d);
    if (next != d) {
      xs = xs.append(px);
      ys = ys.append(py);
    }
    d = next;
    going = px != x || py != y + 1 || d != 0;
  }
  return (xs, ys);
}
```

### Corners

The outline of a symbol has two long straight parts: the outer edges of its two solid sides. The scanner divides the outline at the point that is farthest from a straight line. It does this again for each part, until each part is nearer than `FLAT` to its line. This is the method of Ramer, Douglas and Peucker. The points that stay are the corners of the shape.

The scanner goes around a shape with the dark pixels on its right, so the outline turns right at a corner of the shape. Thus the outline goes along the bottom side of a symbol and turns right at the corner of the two solid sides. Then it goes along the left side.

```fern
<<corners>>=
// A part of an outline is straight when each point is this near to the
// line between its ends.
const FLAT: f64 = 2.5;

// A solid side has this number of pixels or more.
const SIDE: f64 = 12.0;

// The square of the distance from the point `i` of an outline to the
// segment between its points `a` and `b`.
function off(xs: [i32], ys: [i32], i: i32, a: i32, b: i32): f64 {
  let n = xs.len();
  let ax = xs[a % n] as f64;
  let ay = ys[a % n] as f64;
  let px = xs[i % n] as f64 - ax;
  let py = ys[i % n] as f64 - ay;
  let bx = xs[b % n] as f64 - ax;
  let by = ys[b % n] as f64 - ay;
  let length = bx * bx + by * by;
  let t = if (length == 0.0) { 0.0 } else { ((px * bx + py * by) / length).clamp(0.0, 1.0) };
  let ex = px - t * bx;
  let ey = py - t * by;
  return ex * ex + ey * ey;
}

// The point between `a` and `b` that is farthest from their segment. It is
// -1 when each point is nearer than FLAT. `a` is less than `b`, and `b` can
// be the number of points, which is the point 0.
function bend(xs: [i32], ys: [i32], a: i32, b: i32): i32 {
  let ax = xs[a];
  let ay = ys[a];
  let bx = xs[b % xs.len()] - ax;
  let by = ys[b % xs.len()] - ay;
  let length = bx * bx + by * by;
  // Each distance is a square, times `scale`. Thus the loop has no division.
  let scale = length.max(1) as f64;
  let worst = -1;
  let most = FLAT * FLAT * scale;
  for i in a + 1..b {
    let px = xs[i] - ax;
    let py = ys[i] - ay;
    let along = px * bx + py * by;
    let d = 0.0;
    if (along <= 0) {
      d = (px * px + py * py) as f64 * scale;
    } else if (along >= length) {
      d = ((px - bx) * (px - bx) + (py - by) * (py - by)) as f64 * scale;
    } else {
      let across = (px * by - py * bx) as f64;
      d = across * across;
    }
    if (d > most) {
      most = d;
      worst = i;
    }
  }
  return worst;
}

// The point that is farthest from the point 0.
function farthest(xs: [i32], ys: [i32]): i32 {
  let far = 0;
  let most = 0;
  for i in 1..xs.len() {
    let dx = xs[i] - xs[0];
    let dy = ys[i] - ys[0];
    if (dx * dx + dy * dy > most) {
      most = dx * dx + dy * dy;
      far = i;
    }
  }
  return far;
}

// The corners of an outline, as indexes of its points in ascending
// sequence.
function corners_of(xs: [i32], ys: [i32]): i32[] {
  let n = xs.len();
  let far = farthest(xs, ys);
  let keep = __alloc_bool(n).with(0, true).with(far, true);
  // The parts that are not examined, as pairs of ends. The end `n` is the
  // point 0.
  let parts = __alloc_i32(2 * n + 4).with(1, far).with(2, far).with(3, n);
  let top = 4;
  while (top > 0) {
    top -= 2;
    let a = parts[top];
    let b = parts[top + 1];
    let k = bend(xs, ys, a, b);
    if (k >= 0) {
      keep = keep.with(k, true);
      parts = parts.with(top + 1, k).with(top + 2, k).with(top + 3, b);
      top += 4;
    }
  }
  let out: i32[] = [];
  for i in 0..n {
    if (keep[i]) {
      out = out.append(i);
    }
  }
  return out;
}

// `corners` with no corner that is near the line between the corner before
// it and the corner after it. The first division of an outline is at two
// points that can be in the middle of a side.
function straightened(xs: [i32], ys: [i32], corners: [i32]): i32[] {
  let k = corners.len();
  let out: i32[] = [];
  let before = corners[k - 1];
  for i in 0..k {
    if (off(xs, ys, corners[i], before, corners[(i + 1) % k]) > FLAT * FLAT) {
      out = out.append(corners[i]);
      before = corners[i];
    }
  }
  return out;
}

// Two long sides of an outline that meet: the indexes of the two ends of
// the first side, then those of the second side, and the length of the
// shorter side. A blur makes the corner round, and then the first side
// stops a small distance before the second side starts.
struct Corner { before: i32, at: i32, from: i32, after: i32, length: f64 }

// The largest distance between the end of a side and the start of the next
// side at a round corner.
const ROUND: f64 = 12.0;

// A side continues through a corner that is this near to its line.
const GROW: f64 = 4.0;

// True when each corner of `corners` between the positions `from` and `to`
// is nearer than GROW to the line between the two. `step` is 1 for the
// sequence of the outline and -1 for the opposite sequence.
function straight(xs: [i32], ys: [i32], corners: [i32], from: i32, to: i32, step: i32): boolean {
  let k = corners.len();
  let j = (from + step + k) % k;
  while (j != to) {
    if (off(xs, ys, corners[j], corners[from], corners[to]) > GROW * GROW) {
      return false;
    }
    j = (j + step + k) % k;
  }
  return true;
}

// The position in `corners` of the end of the side that starts at the
// position `from` and has its end at the position `end`. Noise can put a
// small shape on a side, and a blur can move the corner at its start. The
// side continues to a corner that is farther along it, when the corners
// before that corner are near the line to it.
function grown(xs: [i32], ys: [i32], corners: [i32], from: i32, end: i32, step: i32): i32 {
  let k = corners.len();
  let bx = xs[corners[from]];
  let by = ys[corners[from]];
  let at = end;
  let misses = 0;
  let j = (end + step + k) % k;
  while (misses < 4 && j != from) {
    let dx = (xs[corners[at]] - bx) as f64;
    let dy = (ys[corners[at]] - by) as f64;
    let length = (dx * dx + dy * dy).sqrt();
    let qx = (xs[corners[j]] - bx) as f64;
    let qy = (ys[corners[j]] - by) as f64;
    let farther = (qx * dx + qy * dy) / length > length + 1.0;
    if (farther && straight(xs, ys, corners, from, j, step)) {
      at = j;
      misses = 0;
    } else {
      misses += 1;
    }
    j = (j + step + k) % k;
  }
  return at;
}

// The corner of the sides from the point `a` to the point `b` and from
// the point `c` to the point `d`, when the sides can be the solid sides of a
// symbol.
function corner(xs: [i32], ys: [i32], a: i32, b: i32, c: i32, d: i32): Option[Corner] {
  let ix = (xs[b] - xs[a]) as f64;
  let iy = (ys[b] - ys[a]) as f64;
  let ox = (xs[d] - xs[c]) as f64;
  let oy = (ys[d] - ys[c]) as f64;
  let into = (ix * ix + iy * iy).sqrt();
  let out = (ox * ox + oy * oy).sqrt();
  // The outline turns right, and the angle is from 45 to 135 degrees.
  let right = ix * oy - iy * ox > 0.0;
  let square = (ix * ox + iy * oy).abs() <= 0.71 * into * out;
  if (into < SIDE || out < SIDE || !right || !square || into.max(out) > 24.0 * into.min(out)) {
    return None;
  }
  return Some(Corner { before: a, at: b, from: c, after: d, length: into.min(out) });
}

// The candidate whose first side stops at the position `i` of `corners`
// and whose second side starts at the position `j`.
function candidate(xs: [i32], ys: [i32], corners: [i32], i: i32, j: i32): Option[Corner] {
  let k = corners.len();
  let first = corner(xs, ys, corners[(i + k - 1) % k], corners[i], corners[j], corners[(j + 1) % k])?;
  let before = corners[grown(xs, ys, corners, i, (i + k - 1) % k, -1)];
  let after = corners[grown(xs, ys, corners, j, (j + 1) % k, 1)];
  return Some(corner(xs, ys, before, corners[i], corners[j], after).unwrap_or(first));
}

// `out` with the candidate `c`. The longest sides are first.
function with_candidate(own out: Corner[], c: Corner): Corner[] {
  let at = out.len();
  out = out.append(c);
  while (at > 0 && out[at - 1].length < c.length) {
    out = out.with(at, out[at - 1]).with(at - 1, c);
    at -= 1;
  }
  return out;
}

// The candidates of an outline, the longest sides first.
function candidates(xs: [i32], ys: [i32], corners: [i32]): Corner[] {
  let k = corners.len();
  let out: Corner[] = [];
  for i in 0..k {
    let next = (i + 1) % k;
    let dx = (xs[corners[next]] - xs[corners[i]]) as f64;
    let dy = (ys[corners[next]] - ys[corners[i]]) as f64;
    if let Some(c) = candidate(xs, ys, corners, i, i) {
      out = with_candidate(out, c);
    } else if (k > 4 && dx * dx + dy * dy <= ROUND * ROUND) {
      if let Some(c) = candidate(xs, ys, corners, i, next) {
        out = with_candidate(out, c);
      }
    }
  }
  return out;
}
```

### Solid sides

The scanner puts a line through the part of the outline between two corners. The line is the one with the smallest sum of the squares of the distances to the outline. Each piece of the outline counts by its length, so a long straight side with a round end gives the line of the straight part.

A solid side is one module thick. Where the module next to it is light, a walk into the symbol finds a light pixel after one module. Where that module is dark, the walk finds it later. Thus the smallest depth of many walks is the size of a module. A second walk must give almost the same depth, because noise can make one walk short.

```fern
<<solid sides>>=
// The sums of a line fit: the weight, the sums of x and y, and the sums of
// their products.
struct Sums { w: f64, x: f64, y: f64, xx: f64, yy: f64, xy: f64 }

// `s` with the piece of outline from (x0, y0) to (x1, y1), which is along
// one axis.
function (s: Sums) piece(x0: f64, y0: f64, x1: f64, y1: f64): Sums {
  let l = (x1 - x0).abs() + (y1 - y0).abs();
  let mx = (x0 + x1) / 2.0;
  let my = (y0 + y1) / 2.0;
  return Sums {
    w: s.w + l,
    x: s.x + l * mx,
    y: s.y + l * my,
    xx: s.xx + l * mx * mx + l * (x1 - x0) * (x1 - x0) / 12.0,
    yy: s.yy + l * my * my + l * (y1 - y0) * (y1 - y0) / 12.0,
    xy: s.xy + l * mx * my,
  };
}

// The line of the sums `s`, with its step in the direction (tx, ty).
function (s: Sums) line(tx: f64, ty: f64): Option[Line] {
  if (s.w == 0.0) {
    return None;
  }
  let cx = s.x / s.w;
  let cy = s.y / s.w;
  let xx = s.xx / s.w - cx * cx;
  let yy = s.yy / s.w - cy * cy;
  let xy = s.xy / s.w - cx * cy;
  let root = ((xx - yy) * (xx - yy) + 4.0 * xy * xy).sqrt();
  // The two forms are the same direction. Each is the accurate one for its
  // sign of `xx - yy`.
  let vx = if (xx >= yy) { xx - yy + root } else { 2.0 * xy };
  let vy = if (xx >= yy) { 2.0 * xy } else { yy - xx + root };
  let length = (vx * vx + vy * vy).sqrt();
  if (length == 0.0) {
    return None;
  }
  let sign = if (vx * tx + vy * ty < 0.0) { -1.0 } else { 1.0 };
  return Some(Line { x: cx, y: cy, dx: sign * vx / length, dy: sign * vy / length });
}

// The sums of the pieces of the outline from its point `from` to its point
// `to`.
function side_sums(xs: [i32], ys: [i32], from: i32, to: i32): Sums {
  let n = xs.len();
  let s = Sums { w: 0.0, x: 0.0, y: 0.0, xx: 0.0, yy: 0.0, xy: 0.0 };
  let count = (to - from + n) % n;
  for j in 0..count {
    let p = (from + j) % n;
    let q = (p + 1) % n;
    s = s.piece(xs[p] as f64, ys[p] as f64, xs[q] as f64, ys[q] as f64);
  }
  return s;
}

// The line through the outline from its point `from` to its point `to`.
function side(xs: [i32], ys: [i32], from: i32, to: i32): Option[Line] {
  let tx = (xs[to] - xs[from]) as f64;
  let ty = (ys[to] - ys[from]) as f64;
  let all = side_sums(xs, ys, from, to);
  if (all.w < SIDE / 2.0) {
    // The side has too few pieces, so the line is through its ends.
    let length = (tx * tx + ty * ty).sqrt();
    return Some(Line { x: xs[from] as f64, y: ys[from] as f64, dx: tx / length, dy: ty / length });
  }
  return all.line(tx, ty);
}

// The point where two lines cross.
function crossing(a: Line, b: Line): Option[(f64, f64)] {
  let below = a.dx * b.dy - a.dy * b.dx;
  if (below.abs() < 0.000001) {
    return None;
  }
  let t = ((b.x - a.x) * b.dy - (b.y - a.y) * b.dx) / below;
  return Some((a.x + t * a.dx, a.y + t * a.dy));
}

// True when the pixel that has the point (x, y) is dark.
function dark_at(m: vision.Mask, x: f64, y: f64): boolean {
  return m.at(x.floor() as i32, y.floor() as i32);
}

// The mean of the two smallest lengths that differ by a half pixel or less,
// from the number of runs of each length. The lengths are in half pixels.
function smallest_pair(counts: [i32]): Option[f64] {
  for k in 0..counts.len() - 1 {
    if (counts[k] > 1) {
      return Some(k as f64 / 2.0);
    }
    if (counts[k] == 1 && counts[k + 1] > 0) {
      return Some(k as f64 / 2.0 + 0.25);
    }
  }
  return None;
}

// The length of the run of dark pixels that starts near the point (x, y)
// and goes along the unit step (ux, uy). None when no run starts within 2
// pixels of the point, or the run is `limit` pixels or more.
function run_from(m: vision.Mask, x: f64, y: f64, ux: f64, uy: f64, limit: f64): Option[f64] {
  let start = -2.0;
  while (start <= 2.0 && !dark_at(m, x + start * ux, y + start * uy)) {
    start += 0.5;
  }
  let end = start + 0.5;
  while (end - start < limit && dark_at(m, x + end * ux, y + end * uy)) {
    end += 0.5;
  }
  // A module is 2 pixels or more, and a shorter run is noise.
  return if (start > 2.0 || end - start >= limit || end - start < 1.5) { None } else { Some(end - start) };
}

// The thickness of the solid side from (ax, ay) to (bx, by). (ux, uy) is
// the unit step into the symbol. None when the dark pixels continue for
// `limit` pixels along most of the side: the shape is not a symbol.
function thickness(m: vision.Mask, ax: f64, ay: f64, bx: f64, by: f64, ux: f64, uy: f64, limit: f64): Option[f64] {
  // The number of runs of each length, in half pixels.
  let counts = __alloc_i32((2.0 * limit) as i32 + 4);
  for k in 0..32 {
    let t = (k as f64 + 0.5) / 32.0;
    if let Some(d) = run_from(m, ax + t * (bx - ax), ay + t * (by - ay), ux, uy, limit) {
      let length = (2.0 * d) as i32;
      counts = counts.with(length, counts[length] + 1);
    }
  }
  return smallest_pair(counts);
}
```

### Alternate sides

The top side and the right side of a symbol have alternate dark and light modules. The scanner follows such a side from the end of a solid side, in steps of half a pixel. At each step it looks across the side for the outer edge of a dark module. A step with an edge is in a dark module, and a step with no edge is in a light module. A dark part of more than 3 modules shows a solid line, which is not a side of a symbol, and the walk stops.

The opposite solid side gives a direction for the walk. The perspective can change the direction, so the walk corrects its line with the edges that it finds. A walk that goes into the symbol finds the edges of data modules. A walk that goes out of the symbol finds no edge after the first module. Thus the scanner starts a walk in each of four directions, and the first one goes farthest out of the symbol. It keeps the first walk that finds a side.

Three of the directions are near that of the opposite solid side. The outline gives the fourth direction. The outer ends of the dark modules of an alternate side are on the outline, and no point of the outline is outside the side. Thus the scanner uses the line from the start of the side that has no point of the outline outside it. With a strong perspective, only this direction finds the side. This direction is incorrect when a blur divides the dark modules of the side from the shape.

The edges of data modules can move the line of a walk into the symbol. A step then starts in a dark module of the side. The outer edge of that module is before the start of the step, and the walk looks for it there. Thus the line moves back.

The first walk finds each edge to half a pixel. The second walk finds each edge to 1/16 pixel, because its edges give the line of the side. A symbol of 8 by 144 modules shows why. An error of a quarter of a pixel at a corner moves its middle columns by half a module.

The second walk uses the line of the first walk and a smaller distance across the side. The last light module of a side has the quiet zone after it, so the walk stops after a light part of almost two modules.

A blur makes the light modules of the side smaller in the dark pixels, and some of them go. Thus the scanner does not count the modules there. It counts them in the brightness along the middle of the side: the brightness goes below and above its local mean one time for each module.

```fern
<<alternate sides>>=
// The guess of a slope goes before a slope with less than this difference
// from it.
const NEAR: f64 = 0.15;

// The largest slope of a side from the direction of the opposite side:
// the distance across the side for a unit along it.
const STEEP: f64 = 1.5;

// An alternate side has 8 modules or more, so its last dark module starts
// at 6 modules or more. A walk must find an edge after this number of
// modules.
const REACH: f64 = 5.0;

// A side with a dark part of this number of modules or more is not an
// alternate side.
const SOLID: f64 = 3.5;

// The edge between a light pixel at the distance `light` from the point
// (x, y) along the unit step (nx, ny) and a dark pixel at the distance
// `dark`. The two are one pixel apart, and `probes` probes give the edge:
// 1 probe to half a pixel, and 4 probes to 1/16 pixel.
function between(m: vision.Mask, x: f64, y: f64, nx: f64, ny: f64, light: f64, dark: f64, probes: i32): f64 {
  for _ in 0..probes {
    let middle = (light + dark) / 2.0;
    if (dark_at(m, x + middle * nx, y + middle * ny)) {
      dark = middle;
    } else {
      light = middle;
    }
  }
  return (light + dark) / 2.0;
}

// The distance from the point (x, y) along the unit step (nx, ny) to the
// outer edge of the first dark pixel, from the distance `from` to the
// distance `to`. When the pixel at `from` is dark, its outer edge is before
// `from`, and at most the length of the window before it. None when no
// pixel is dark, or the dark part has no outer edge that near. `probes` is
// the number of probes for the edge between two pixels.
function edge(m: vision.Mask, x: f64, y: f64, nx: f64, ny: f64, from: f64, to: f64, probes: i32): Option[f64] {
  if (dark_at(m, x + from * nx, y + from * ny)) {
    let dark = from;
    while (dark > 2.0 * from - to) {
      let light = dark - 1.0;
      if (!dark_at(m, x + light * nx, y + light * ny)) {
        return Some(between(m, x, y, nx, ny, light, dark, probes));
      }
      dark = light;
    }
    return None;
  }
  let light = from;
  while (light < to) {
    let dark = (light + 1.0).min(to);
    if (dark_at(m, x + dark * nx, y + dark * ny)) {
      return Some(between(m, x, y, nx, ny, light, dark, probes));
    }
    light = dark;
  }
  return None;
}

// The line that best fits the distances `out[i]` at the positions
// `along[i]`: the distance at position 0, and the change of the distance
// for each unit of position. It uses the points that are nearer than
// `limit` to the line (at, slope).
function fit(along: [f64], out: [f64], at: f64, slope: f64, limit: f64): (f64, f64) {
  let n = 0.0;
  let sa = 0.0;
  let so = 0.0;
  let saa = 0.0;
  let sao = 0.0;
  for i in 0..along.len() {
    if ((out[i] - at - slope * along[i]).abs() <= limit) {
      n += 1.0;
      sa += along[i];
      so += out[i];
      saa += along[i] * along[i];
      sao += along[i] * out[i];
    }
  }
  let below = n * saa - sa * sa;
  if (n == 0.0) {
    return (at, slope);
  }
  if (below == 0.0) {
    return (so / n, 0.0);
  }
  let b = (n * sao - sa * so) / below;
  return ((so - b * sa) / n, b);
}

// A walk along a side: the position of each step that has an edge, and the
// distance of that edge across the side.
struct Walk { along: f64[], out: f64[] }

// True when the walk `w` found edges far along the path `p`.
function (w: Walk) long(p: Path): boolean {
  return w.along.len() > 0 && w.along[w.along.len() - 1] >= REACH * p.module;
}

// How a walk goes: the start, the unit step along the side, the unit step
// into the symbol, the size of a module along the side, and the largest
// length.
struct Path { x: f64, y: f64, ux: f64, uy: f64, nx: f64, ny: f64, module: f64, most: f64 }

// The edge at the position `s` of the path `p`. The walk looks for it
// from `before` outside the line (at, slope) to `after` inside it.
function edge_at(m: vision.Mask, p: Path, s: f64, at: f64, slope: f64, before: f64, after: f64, probes: i32): Option[f64] {
  let middle = at + slope * s;
  return edge(m, p.x + s * p.ux, p.y + s * p.uy, p.nx, p.ny, middle - before, middle + after, probes);
}

// The length of a dark part of a side that had the length `run`, after a
// step with an edge at the distance `e`. The step before it had its edge at
// the distance `last`.
function dark_part(run: f64, e: f64, last: f64): f64 {
  // The edge of a solid line at an angle to the path goes out of the symbol
  // in steps of 1 pixel. Such a step does not end the part.
  return if (e - last < 1.0) { run + 0.5 } else { 0.5 };
}

// The walk along the path `p`. It looks for an edge from `before` outside
// the line (at, slope) to `after` inside it. When `adapt` is set, the walk
// corrects that line with the edges that it finds.
function walk(m: vision.Mask, p: Path, at: f64, slope: f64, before: f64, after: f64, adapt: boolean): Walk {
  let along: f64[] = [];
  let out: f64[] = [];
  let gap = 0.0;
  let run = 0.0;
  let last = 0.0;
  // The sums of the line fit of the edges.
  let n = 0.0;
  let sa = 0.0;
  let so = 0.0;
  let saa = 0.0;
  let sao = 0.0;
  let s = 0.0;
  while (s <= p.most && gap <= 1.9 * p.module + 1.0) {
    // The first walk only finds the side. The second walk gives its line.
    if let Some(e) = edge_at(m, p, s, at, slope, before, after, if (adapt) { 1 } else { 4 }) {
      gap = 0.0;
      // A blur can join a light module with a dark module of the next row.
      // The edge is then farther in, and the dark part ends.
      run = dark_part(run, e, last);
      last = e;
      // A dark module of an alternate side has a light module after it.
      if (run > SOLID * p.module + 1.0) {
        return Walk { along: [], out: [] };
      }
      along = along.append(s);
      out = out.append(e);
      n += 1.0;
      sa += s;
      so += e;
      saa += s * s;
      sao += s * e;
      // A shorter part of the side gives no accurate direction.
      if (adapt && s >= 2.0 * p.module && n * saa != sa * sa) {
        slope = (n * sao - sa * so) / (n * saa - sa * sa);
        at = (so - slope * sa) / n;
      }
    } else {
      gap += 0.5;
      run = 0.0;
    }
    s += 0.5;
  }
  return Walk { along: along, out: out };
}

// The path `p` after a turn to the slope `slope`: the distance into the
// symbol for each unit along the path.
function (p: Path) turned(slope: f64): Path {
  let length = (1.0 + slope * slope).sqrt();
  return Path {
    ...p,
    ux: (p.ux + slope * p.nx) / length,
    uy: (p.uy + slope * p.ny) / length,
    nx: (p.nx - slope * p.ux) / length,
    ny: (p.ny - slope * p.uy) / length,
  };
}

// The slope of the line from the start of the path `p` that has no point
// of the outline outside it. This line goes along the outer ends of the
// dark modules of an alternate side. A point near the start gives no
// accurate slope, and `most` is 6 times the smallest distance.
function (p: Path) outer_slope(xs: [i32], ys: [i32]): f64 {
  let least = STEEP;
  for i in 0..xs.len() {
    let dx = xs[i] as f64 - p.x;
    let dy = ys[i] as f64 - p.y;
    let along = dx * p.ux + dy * p.uy;
    if (along >= p.most / 6.0) {
      least = least.min((dx * p.nx + dy * p.ny) / along);
    }
  }
  return least.max(-STEEP);
}

// The slopes of the first walks, from the one that is farthest out of the
// symbol. A walk outside the side finds only the quiet zone, and a walk
// inside it can find a row of data modules. `guess` is the slope from the
// outline. It is incorrect when the shape has more than the symbol, or
// less.
function starts(guess: f64): f64[] {
  let out: f64[] = [];
  let put = false;
  for s in [-0.3, 0.0, 0.3] {
    // The guess is more accurate than a slope that is near it.
    if (!put && guess < s + NEAR) {
      out = out.append(guess);
      put = true;
    }
    out = out.append(s);
  }
  return if (put) { out } else { out.append(guess) };
}

// The line of the outer edge of the alternate side along the path `p`.
// `deep` is the size of a module across the side, and `guess` is the slope
// of the side.
function dashes(m: vision.Mask, p: Path, deep: f64, guess: f64): Option[Line] {
  // The walk looks farther out of the symbol than into it. The quiet zone
  // has no dark pixel, and the data modules start one module into the
  // symbol.
  let before = (0.9 * deep).max(1.5);
  let after = (0.45 * deep).max(1.5).min(deep - 0.5);
  for start in starts(guess) {
    let q = p.turned(start);
    let first = walk(m, q, 0.0, 0.0, before, after, true);
    if (first.long(q)) {
      return Some(outer_line(m, q, deep, first));
    }
  }
  return None;
}

// The line of the alternate side along the path `p`, from the first walk
// `first`.
function outer_line(m: vision.Mask, p: Path, deep: f64, first: Walk): Line {
  let near = (0.25 * deep).max(1.0);
  let (a0, b0) = fit(first.along, first.out, 0.0, 0.0, 1000000.0);
  let (a1, b1) = fit(first.along, first.out, a0, b0, near);
  let reach = (0.3 * deep).max(1.0);
  let second = walk(m, p, a1, b1, reach, reach, false);
  let (a2, b2) = fit(second.along, second.out, a1, b1, 1000000.0);
  let (at, slope) = fit(second.along, second.out, a2, b2, near);
  let dx = p.ux + slope * p.nx;
  let dy = p.uy + slope * p.ny;
  let length = (dx * dx + dy * dy).sqrt();
  return Line { x: p.x + at * p.nx, y: p.y + at * p.ny, dx: dx / length, dy: dy / length };
}
```

### Frame

The four lines cross at the four corners of the symbol. The corners give a transform from the unit square to the symbol. The scanner reads the brightness along the middle of each alternate side through that transform. Thus the steps are equal on the symbol, and not in the picture.

The middle of a side is half a module from the edge of the symbol. Thus the scanner must know the number of modules of the other side. The thickness of the solid sides gives a first number, which a perspective makes incorrect. Thus the scanner counts the top side first, and that count gives the middle of the right side.

The lines of a shape that is not a symbol can cross at any point. The scanner continues only with four corners that make a convex shape. Each side must also be at most 4 times as long as the opposite side. The dark shapes of a QR code or of a PDF417 symbol give many candidates that fail these two conditions. The scanner does not count the sides of such a candidate.

```fern
<<frame>>=
// The corners of a symbol in the sequence top left, top right, bottom
// right, bottom left, and the numbers of modules that its alternate sides
// show.
struct Frame { corners: (f64, f64)[], rows: i32, cols: i32 }

// The number of times that `values` changes between less than its local
// mean and more than it, plus 1. The local mean is that of `window` values
// on each side. A change counts when the value is `least` or more from the
// mean.
function changes(values: [f64], window: i32, least: f64): i32 {
  let n = values.len();
  let sums = __alloc_f64(n + 1);
  for i in 0..n {
    sums = sums.with(i + 1, sums[i] + values[i]);
  }
  let count = 1;
  let below = true;
  for i in 0..n {
    // A window at an end of the values keeps its full length.
    let from = (i - window).max(0).min((n - 2 * window - 1).max(0));
    let to = (from + 2 * window + 1).min(n);
    let d = values[i] - (sums[to] - sums[from]) / ((to - from) as f64);
    if (below && d >= least || !below && d <= -least) {
      below = !below;
      count += 1;
    }
  }
  return count;
}

// The number of modules along an alternate side. The middle of the side
// goes from the point (u0, v0) to the point (u1, v1) of the unit square.
// `length` is its length in pixels, and `guess` is a first number of
// modules.
function modules(g: vision.Gray, t: vision.Transform, u0: f64, v0: f64, u1: f64, v1: f64, length: f64, guess: i32): i32 {
  let n = ((2.0 * length) as i32).max(16);
  let values = __alloc_f64(n);
  let least = 255.0;
  let most = 0.0;
  for i in 0..n {
    let k = (i as f64 + 0.5) / (n as f64);
    let (x, y) = t.map(u0 + k * (u1 - u0), v0 + k * (v1 - v0));
    let value = g.sample(x, y);
    values = values.with(i, value);
    least = least.min(value);
    most = most.max(value);
  }
  // The window is one module on each side. The second count uses the
  // module of the first count.
  let first = changes(values, (n / guess.max(1)).max(1), 0.1 * (most - least));
  return changes(values, (n / first).max(1), 0.1 * (most - least));
}

// The four lines of a symbol, and the lengths of its two solid sides in
// modules.
struct Sides { bottom: Line, left: Line, top: Line, right: Line, up: f64, across: f64 }

// The sides of the symbol whose solid sides meet at the corner `c` of an
// outline.
function sides(m: vision.Mask, xs: [i32], ys: [i32], c: Corner): Option[Sides] {
  let bottom = side(xs, ys, c.before, c.at)?;
  let left = side(xs, ys, c.from, c.after)?;
  let (blx, bly) = crossing(bottom, left)?;
  let tlx = xs[c.after] as f64;
  let tly = ys[c.after] as f64;
  let brx = xs[c.before] as f64;
  let bry = ys[c.before] as f64;
  let up = ((tlx - blx) * (tlx - blx) + (tly - bly) * (tly - bly)).sqrt();
  let across = ((brx - blx) * (brx - blx) + (bry - bly) * (bry - bly)).sqrt();
  // The unit steps from the bottom left corner to the bottom right corner,
  // and to the top left corner.
  let rx = -bottom.dx;
  let ry = -bottom.dy;
  let ux = left.dx;
  let uy = left.dy;
  let wide = thickness(m, blx, bly, tlx, tly, rx, ry, across / 4.0)?;
  let high = thickness(m, blx, bly, brx, bry, ux, uy, up / 4.0)?;
  // The step across a side into the symbol is at a right angle to the step
  // along it. The outline turns right at the corner of the solid sides, so
  // this step is on the right of the step along the top side.
  let over = Path { x: tlx, y: tly, ux: rx, uy: ry, nx: -ry, ny: rx, module: wide, most: 3.0 * across };
  let far = Path { x: brx, y: bry, ux: ux, uy: uy, nx: uy, ny: -ux, module: high, most: 3.0 * up };
  let top = dashes(m, over, high, over.outer_slope(xs, ys))?;
  let right = dashes(m, far, wide, far.outer_slope(xs, ys))?;
  return Some(Sides { bottom: bottom, left: left, top: top, right: right, up: up / high, across: across / wide });
}

// True when the four corners `c` make a convex shape: each turn from a side
// to the next side goes the same way.
function convex(c: [(f64, f64)]): boolean {
  let way = 0.0;
  for i in 0..4 {
    let (ax, ay) = c[i];
    let (bx, by) = c[(i + 1) % 4];
    let (cx, cy) = c[(i + 2) % 4];
    let cross = (bx - ax) * (cy - by) - (by - ay) * (cx - bx);
    if (cross == 0.0 || cross * way < 0.0) {
      return false;
    }
    way = cross;
  }
  return true;
}

// A side of a frame is at most this number of times as long as the side
// opposite it. A stronger perspective makes the modules at the short side
// too small to read.
const SHRINK: f64 = 4.0;

// True when the side from `a` to `b` and the side from `c` to `d` have
// lengths within the factor `SHRINK`.
function similar(a: (f64, f64), b: (f64, f64), c: (f64, f64), d: (f64, f64)): boolean {
  let first = (b.0 - a.0) * (b.0 - a.0) + (b.1 - a.1) * (b.1 - a.1);
  let second = (d.0 - c.0) * (d.0 - c.0) + (d.1 - c.1) * (d.1 - c.1);
  return first <= SHRINK * SHRINK * second && second <= SHRINK * SHRINK * first;
}

// The frame of the symbol whose solid sides meet at the corner `c` of an
// outline.
function frame(p: vision.Picture, xs: [i32], ys: [i32], c: Corner): Option[Frame] {
  let s = sides(p.mask, xs, ys, c)?;
  let tl = crossing(s.left, s.top)?;
  let tr = crossing(s.top, s.right)?;
  let br = crossing(s.bottom, s.right)?;
  let bl = crossing(s.bottom, s.left)?;
  let corners = [tl, tr, br, bl];
  // Two lines that are not the sides of one symbol can cross at any point.
  if (!convex(corners) || !similar(tl, tr, bl, br) || !similar(bl, tl, br, tr)) {
    return None;
  }
  let t = vision.quad_to_quad([(0.0, 0.0), (1.0, 0.0), (1.0, 1.0), (0.0, 1.0)], corners)?;
  let (lx, ly) = bl;
  let (rx, ry) = br;
  let (ux, uy) = tl;
  let up = ((ux - lx) * (ux - lx) + (uy - ly) * (uy - ly)).sqrt();
  let across = ((rx - lx) * (rx - lx) + (ry - ly) * (ry - ly)).sqrt();
  // The middle of the top side, from a first number of rows. A number that
  // is too large keeps the line in the side.
  let rows = s.up.max(8.0);
  let cols = modules(p.gray, t, 0.0, 0.5 / rows, 1.0, 0.5 / rows, across, s.across.max(8.0) as i32);
  // The middle of the right side, from the number of columns of the top
  // side.
  let right = 1.0 - 0.5 / (cols as f64);
  return Some(Frame { corners: corners, rows: modules(p.gray, t, right, 1.0, right, 0.0, up, rows as i32), cols: cols });
}
```

### Read

The counts of the alternate sides can be incorrect in a picture with noise. Thus the scanner tries each size of symbol that is near the counts, the nearest first. For each size it examines the solid lines and the alternate lines of each region before it reads the data modules.

A symbol in a mirror has its solid sides in the opposite sequence around the corner. The frame of such a symbol has the top left corner and the bottom right corner of the symbol in the opposite places. Its alternate sides are correct for the two sequences. Thus the scanner decodes a symbol in the first sequence and then in the second one.

```fern
<<read>>=
// The largest number of candidates that the scanner examines in a picture.
const TRIES: i32 = 64;

// Whether the module in column `u` and row `v`, which is on a side of a
// region, is dark.
function side_module(s: datamatrix.Size, u: i32, v: i32): boolean {
  let x = u % (s.region_cols + 2);
  let y = v % (s.region_rows + 2);
  if (x == 0 || y == s.region_rows + 1) {
    return true;
  }
  return if (y == 0) { u % 2 == 0 } else { v % 2 == 1 };
}

// Whether the pixel at the middle of the module in column `u` and row `v`
// is dark in the mask.
function dark_pixel(p: vision.Picture, t: vision.Transform, u: i32, v: i32): boolean {
  let (x, y) = t.map(u as f64 + 0.5, v as f64 + 0.5);
  return p.mask.at(x.floor() as i32, y.floor() as i32);
}

// The modules of a symbol of the size `s`.
function sample(p: vision.Picture, t: vision.Transform, s: datamatrix.Size): boolean[] {
  let out = __alloc_bool(s.rows * s.cols);
  for v in 0..s.rows {
    for u in 0..s.cols {
      if (dark_pixel(p, t, u, v)) {
        out = out.with(v * s.cols + u, true);
      }
    }
  }
  return out;
}

// 1 when the module in column `u` and row `v`, which is on a side of a
// region, is not as a symbol of the size `s` has it.
function side_error(p: vision.Picture, t: vision.Transform, s: datamatrix.Size, u: i32, v: i32): i32 {
  return if (dark_pixel(p, t, u, v) == side_module(s, u, v)) { 0 } else { 1 };
}

// True when the sides of the regions are those of a symbol of the size `s`.
// At most one module in five can be incorrect.
function shows_sides(p: vision.Picture, t: vision.Transform, s: datamatrix.Size): boolean {
  let wide = s.region_cols + 2;
  let high = s.region_rows + 2;
  let across = s.cols / wide;
  let down = s.rows / high;
  // Each region has 2 full rows, and 2 modules in each other row.
  let most = (2 * down * s.cols + 2 * across * (s.rows - 2 * down)) / 5;
  let errors = 0;
  for v in 0..s.rows {
    let y = v % high;
    if (y == 0 || y == high - 1) {
      for u in 0..s.cols {
        errors += side_error(p, t, s, u, v);
      }
    } else {
      let u = 0;
      while (u < s.cols) {
        errors += side_error(p, t, s, u, v) + side_error(p, t, s, u + wide - 1, v);
        u += wide;
      }
    }
    if (errors > most) {
      return false;
    }
  }
  return true;
}

// The sizes of symbol to try for the counts `rows` and `cols`, the nearest
// first.
function near_sizes(rows: i32, cols: i32): datamatrix.Size[] {
  let out: datamatrix.Size[] = [];
  let all = datamatrix.sizes();
  for far in 0..9 {
    for s in all {
      let dr = (s.rows - rows).abs();
      let dc = (s.cols - cols).abs();
      if (dr + dc == far && dr <= (rows / 8).max(2) && dc <= (cols / 8).max(2)) {
        out = out.append(s);
      }
    }
  }
  return out;
}

// The symbol with the corners `corners` and almost `rows` rows and `cols`
// columns.
function read_sizes(p: vision.Picture, corners: [(f64, f64)], rows: i32, cols: i32): Option[Symbol] {
  for s in near_sizes(rows, cols) {
    let w = s.cols as f64;
    let h = s.rows as f64;
    if let Some(t) = vision.quad_to_quad([(0.0, 0.0), (w, 0.0), (w, h), (0.0, h)], corners) {
      if (shows_sides(p, t, s)) {
        if let Ok(reading) = datamatrix.decode(s.rows, s.cols, sample(p, t, s)) {
          return Some(Symbol { reading: reading, corners: [corners[0], corners[1], corners[2], corners[3]] });
        }
      }
    }
  }
  return None;
}

// The symbol of the frame `f`.
function read_frame(p: vision.Picture, f: Frame): Option[Symbol] {
  let found = read_sizes(p, f.corners, f.rows, f.cols);
  if (found.is_some()) {
    return found;
  }
  // In a mirror, the frame has the rows of the symbol as its columns.
  return read_sizes(p, [f.corners[2], f.corners[1], f.corners[0], f.corners[3]], f.cols, f.rows);
}

// The result for one shape: its symbol, the number of candidates that the
// scanner examined, and the number of candidates that have four sides and
// no symbol.
struct Shape { found: Option[Symbol], tries: i32, frames: i32 }

// The symbol of the shape whose outline goes up the left edge of the pixel
// (x, y). It examines the 4 candidates with the longest sides.
function read_shape(p: vision.Picture, x: i32, y: i32): Shape {
  let (xs, ys) = vertices(p.mask, x, y);
  let tries = 0;
  let frames = 0;
  for c in candidates(xs, ys, straightened(xs, ys, corners_of(xs, ys))) {
    if (tries == 4) {
      break;
    }
    tries += 1;
    if let Some(f) = frame(p, xs, ys, c) {
      let found = read_frame(p, f);
      if (found.is_some()) {
        return Shape { found: found, tries: tries, frames: frames };
      }
      frames += 1;
    }
  }
  return Shape { found: None, tries: tries, frames: frames };
}

// True when the pixel (x, y) is in one of the symbols `found`. The shapes
// in a symbol are its modules.
function in_symbol(found: [Symbol], x: i32, y: i32): boolean {
  for s in found {
    let side = 0.0;
    let out = false;
    for i in 0..4 {
      let (ax, ay) = s.corners[i];
      let (bx, by) = s.corners[(i + 1) % 4];
      let cross = (bx - ax) * (y as f64 + 0.5 - ay) - (by - ay) * (x as f64 + 0.5 - ax);
      if (cross * side < 0.0) {
        out = true;
      }
      if (cross != 0.0) {
        side = cross;
      }
    }
    if (!out) {
      return true;
    }
  }
  return false;
}

// Each symbol of the picture, and the number of candidates that have four
// sides and no symbol.
function symbols_with(p: vision.Picture): (Symbol[], i32) {
  let g = p.gray;
  let seen = __alloc_u8((g.height / STEP + 1) * g.width);
  let out: Symbol[] = [];
  let tries = 0;
  let frames = 0;
  let y = 0;
  while (y < g.height) {
    let x = p.mask.run_end(0, y, false);
    while (x < g.width) {
      if (seen[y / STEP * g.width + x] == 0u8 && !in_symbol(out, x, y)) {
        let (marked, o) = measure(p.mask, seen, x, y);
        seen = marked;
        if (o.large() && tries < TRIES) {
          let shape = read_shape(p, x, y);
          tries += shape.tries;
          frames += shape.frames;
          if let Some(s) = shape.found {
            out = out.append(s);
          }
        }
      }
      x = p.mask.run_end(x, y, true);
      if (x < g.width) {
        x = p.mask.run_end(x, y, false);
      }
    }
    y += STEP;
  }
  return (out, frames);
}

// Each symbol of a picture that `vision.picture` made.
pub function symbols_in(p: vision.Picture): Symbol[] {
  let (out, frames) = symbols_with(p);
  // A small picture has one level, and that level is the global one.
  if (out.len() > 0 || frames == 0 || p.levels.across * p.levels.down == 1) {
    return out;
  }
  let (again, _) = symbols_with(vision.levels_global(p.gray).picture(p.gray));
  return again;
}

// Each symbol of a grey picture.
pub function symbols(g: vision.Gray): Symbol[] {
  return symbols_in(vision.picture(g));
}
```

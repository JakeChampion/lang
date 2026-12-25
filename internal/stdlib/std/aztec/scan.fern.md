# Aztec Code scanner

This module finds the Aztec Code symbols in a picture and reads them. It finds the finder of a symbol, which is in the middle, and calculates the perspective of the symbol from the rings of the finder. Then it takes one sample for each module and gives the modules to `std/aztec`.

## Model

`symbols(g)` takes a grey picture of `std/vision` and gives each symbol that it reads. `symbols_in(p)` takes a `vision.Picture`, for a program that gives one frame to two or more scanners.

A `Symbol` has the `Reading` of `std/aztec` and the four corners of the symbol in the picture. The corners are in the sequence top left, top right, bottom right and bottom left of the symbol, so a caller can draw the outline.

The scanner does these steps.

1. It makes the dark and light pixels with `vision.levels`.
2. It looks along each row of the picture for seven runs of the same width: light, dark, light, dark, light, dark, light. Each line through the middle of a finder has these runs. It examines each candidate again down the column and along the diagonals.
3. It follows the outline of the second light ring of the finder. The outline is a square of 7 modules. The scanner puts a line through each side, and the four lines cross at four corners. The corners give a first perspective transform. If damage changed that outline, the scanner uses the outline of the first light ring.
4. It makes the transform accurate with the brightness of the picture. Along the two edges of the second light ring, it finds where the brightness crosses the level between dark and light. Each place is accurate to a small part of a pixel.
5. It reads the rings of the finder through the transform. A shape that is not a finder stops here. Two more rings show a full symbol. For a full symbol, the scanner does step 4 again with the third light ring.
6. It reads the orientation marks at the corners of the finder. They give the rotation of the symbol, and they show a symbol in a mirror.
7. It reads the mode message, which gives the number of layers. That number gives the size of the symbol.
8. For a full symbol, it finds the position of the alternate modules of the reference grid. It starts near the finder and goes out. Each four places give a better transform.
9. It reads the brightness at the middle of each module, between the pixels, and decodes the modules.
10. If a small symbol does not decode, the scanner moves the corners of the transform in small steps. It keeps a step that moves the samples away from the edges of the modules. Then it decodes again.

## Contracts

- A module must be 2 pixels wide or more. The symbol can have any rotation, and it can be in a mirror.
- The symbol must be dark on a light background. It needs no quiet zone.
- A corner of a `Symbol` is accurate to one module.
- A finder whose symbol does not decode gives no symbol. The scanner gives no partial result and no error.
- The finder and the orientation marks have no check symbols. The scanner reads a symbol with damage to some modules of the rings, and with damage to two of the twelve orientation marks. Damage on the row or the column through the middle module usually prevents the read.
- One transform gives the position of each module. A symbol on a surface that is not flat can fail.
- The scanner has limits, so a picture with many shapes cannot use an unlimited time. It keeps 256 candidates at most, and it stops at an outline that is too long for a finder.

## Executable example

```fern test name=std-aztec-scan-example
import "std/aztec";
import "std/aztec/scan";
import "std/utf8";
import "std/vision";

function main(): i32 {
  let Ok(code) = aztec.encode("fern".as_bytes()) else { return 1; };
  // Draw the symbol with 4 pixels for each module and a border of 16 pixels.
  let side = code.size * 4 + 32;
  let pixels = __alloc_u8(side * side);
  for y in 0..side {
    for x in 0..side {
      let dark = x >= 16 && y >= 16 && code.dark((x - 16) / 4, (y - 16) / 4);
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

<<finder>>

<<outline>>

<<square>>

<<frame>>

<<reference grid>>

<<read>>
```

### Introduction

```fern
<<introduction>>=
// Aztec Code scanner: finds the Aztec Code symbols in a grey picture and
// reads them.

import "std/aztec";
import "std/f64";
import "std/i32";
import "std/option";
import "std/result";
import "std/vision";
```

### Types

A point of a symbol is in *module coordinates*. The middle of the finder is the point (0, 0), and the middle of each module has integer coordinates. Thus the module that is `u` columns and `v` rows from the middle has its edges at `u - 0.5` and `u + 0.5`, and at `v - 0.5` and `v + 0.5`.

A point of the picture is in pixel coordinates. The pixel in column `x` and row `y` has its edges at `x` and `x + 1`, and at `y` and `y + 1`.

```fern
<<types>>=
// A symbol in a picture: what it holds, and its corners in the sequence
// top left, top right, bottom right, bottom left.
pub struct Symbol { reading: aztec.Reading, corners: (f64, f64)[] }

// A candidate for the middle of a finder. `width` is the number of pixels
// of the seven runs, and `count` is the number of rows that gave the
// candidate.
struct Finder { x: f64, y: f64, width: f64, count: i32 }

// A line as a point and a step.
struct Line { x: f64, y: f64, dx: f64, dy: f64 }
```

### Finder

The finder of a symbol is a dark module in the middle and rings around it, each one module thick. The rings alternate: light, dark, light, dark. A compact symbol has four rings, and a full symbol has six. The last ring is dark.

Each line through the middle module crosses that module and three rings on each side. Then it gets to the last dark ring of a compact symbol. These are seven runs of the same width: light, dark, light, dark, light, dark, light. The scanner keeps the last seven runs of each row. When a light run ends and the seven runs have the same width, the run in the middle is a candidate.

A candidate must have the same runs down its column, along its row again, and along one of its two diagonals. The examinations of the column and the row also move the candidate to the middle of the pattern.

An examination stops at the first run that cannot be a run of a finder. A run is too long when it is longer than half of the seven runs of the row. A level that is not in the middle between dark and light makes each dark run wider or narrower than each light run. Thus the scanner compares a run with the run of the same color before it, and the two must be almost the same. Most shapes that are not finders stop at their first run, so a picture with many shapes does not take much time.

```fern
<<finder>>=
// True when `count` pixels are one module, for a module of `module / 256`
// pixels. The tolerance is half a module, and half a pixel for the edges
// of the run.
function wide(count: i32, module: i32): boolean {
  return count > 0 && ((count << 8) - module).abs() <= module / 2 + 128;
}

// True when seven runs have the same width. `sides` is the sum of the six
// runs that are not the middle run `r3`.
function rings(a: i32, b: i32, c: i32, r3: i32, d: i32, e: i32, f: i32): boolean {
  let total = a + b + c + r3 + d + e + f;
  if (total < 10) {
    return false;
  }
  let module = (total << 8) / 7;
  if (!wide(a, module) || !wide(b, module) || !wide(c, module)) {
    return false;
  }
  return wide(r3, module) && wide(d, module) && wide(e, module) && wide(f, module);
}

// The number of the steps of `d` from the place `at` to the edge of a
// picture with `size` pixels in that direction.
function steps(at: i32, d: i32, size: i32): i32 {
  if (d == 0) {
    return i32.MAX;
  }
  return if (d > 0) { size - at } else { at + 1 };
}

// The number of pixels with the color `dark` from (x, y) along the step
// (dx, dy). It stops at the edge of the picture, and at `most + 1`.
function run(m: vision.Mask, x: i32, y: i32, dx: i32, dy: i32, dark: boolean, most: i32): i32 {
  if (x < 0 || y < 0 || x >= m.width || y >= m.height) {
    return 0;
  }
  let room = (most + 1).min(steps(x, dx, m.width)).min(steps(y, dy, m.height));
  let at = y * m.width + x;
  let step = dy * m.width + dx;
  let want = if (dark) { 255u8 } else { 0u8 };
  let n = 0;
  while (n < room && m.dark[at] == want) {
    n += 1;
    at += step;
  }
  return n;
}

// True when two runs can be runs of the same color of one finder.
function alike(a: i32, b: i32): boolean {
  return 2 * (a - b).abs() <= a.min(b) + 3;
}

// The three runs light, dark, light after the middle run of `middle`
// pixels, which ends `skip` steps from (x, y) along the step (dx, dy). Each
// run is 0 when the runs cannot be runs of a finder. A shape that is not a
// finder usually stops at its first runs.
function three(m: vision.Mask, x: i32, y: i32, dx: i32, dy: i32, skip: i32, middle: i32, most: i32): (i32, i32, i32) {
  let a = run(m, x + skip * dx, y + skip * dy, dx, dy, false, most);
  // A level that is not in the middle makes the dark runs and the light
  // runs different.
  if (a == 0 || a > 3 * middle + 2 || middle > 3 * a + 2) {
    return (0, 0, 0);
  }
  let b = run(m, x + (skip + a) * dx, y + (skip + a) * dy, dx, dy, true, most);
  if (!alike(b, middle)) {
    return (0, 0, 0);
  }
  let c = run(m, x + (skip + a + b) * dx, y + (skip + a + b) * dy, dx, dy, false, most);
  return if (alike(c, a)) { (a, b, c) } else { (0, 0, 0) };
}

// Examines the finder through the dark pixel (x, y) along the step
// (dx, dy). `total` is the sum of the runs of the row that gave the
// candidate. The result is the distance in steps from (x, y) to the middle
// of the pattern. A row and a column through the middle of a finder have
// the same length, at each rotation. A diagonal does not, so its sum has
// no limit.
function cross(m: vision.Mask, x: i32, y: i32, dx: i32, dy: i32, total: i32): Option[f64] {
  // A run of a column can be two times as long as a run of the row, and a
  // run can be one and a half modules.
  let most = total / 2 + 2;
  let back = run(m, x, y, -dx, -dy, true, most);
  let ahead = run(m, x + dx, y + dy, dx, dy, true, most);
  if (back == 0 || back + ahead > most) {
    return None;
  }
  let (b1, b2, b3) = three(m, x, y, -dx, -dy, back, back + ahead, most);
  if (b1 == 0) {
    return None;
  }
  let (f1, f2, f3) = three(m, x, y, dx, dy, 1 + ahead, back + ahead, most);
  let sum = b3 + b2 + b1 + back + ahead + f1 + f2 + f3;
  if (dx * dy == 0 && (sum > 2 * total || total > 2 * sum)) {
    return None;
  }
  if (!rings(b3, b2, b1, back + ahead, f1, f2, f3)) {
    return None;
  }
  return Some((ahead - back + 2) as f64 / 2.0);
}

// The scanner keeps this number of candidates at most. A picture with more
// shapes than this cannot use an unlimited time.
const CANDIDATES: i32 = 256;

// Adds a candidate to `found`, or adds it to the candidate of `found` that
// is at the same place.
function merged(own found: Finder[], x: f64, y: f64, width: f64): Finder[] {
  // The middle module is half a module from its middle to its edge.
  let near = (width / 14.0).max(1.0);
  for i in 0..found.len() {
    let f = found[i];
    if ((f.x - x).abs() <= near && (f.y - y).abs() <= near) {
      let k = f.count as f64;
      return found.with(i, Finder { x: (f.x * k + x) / (k + 1.0), y: (f.y * k + y) / (k + 1.0), width: (f.width * k + width) / (k + 1.0), count: f.count + 1 });
    }
  }
  if (found.len() >= CANDIDATES) {
    return found;
  }
  return found.append(Finder { x: x, y: y, width: width, count: 1 });
}

// Examines the candidate with its middle run at column `x` of row `y`.
function confirm(m: vision.Mask, x: i32, y: i32, total: i32, own found: Finder[]): Finder[] {
  // The middle of a run through a square at an angle is not on the middle
  // of the square. Each examination moves the candidate nearer.
  let Some(down) = cross(m, x, y, 0, 1, total) else {
    return found;
  };
  let cy = y as f64 + down;
  let Some(along) = cross(m, x, cy as i32, 1, 0, total) else {
    return found;
  };
  let cx = x as f64 + along;
  if let None = cross(m, cx as i32, cy as i32, 1, 1, total) {
    // Damage to a corner of the finder changes one diagonal only.
    if let None = cross(m, cx as i32, cy as i32, 1, -1, total) {
      return found;
    }
  }
  return merged(found, cx, cy, total as f64);
}

// The candidates that row `y` crosses, added to `found`.
function scan_row(m: vision.Mask, y: i32, own found: Finder[]): Finder[] {
  let r0 = 0;
  let r1 = 0;
  let r2 = 0;
  let r3 = 0;
  let r4 = 0;
  let r5 = 0;
  // The row starts with a light run, which can have no pixels.
  let start = 0;
  let dark = false;
  while (start < m.width) {
    let end = m.run_end(start, y, dark);
    let r6 = end - start;
    if (!dark && rings(r0, r1, r2, r3, r4, r5, r6)) {
      found = confirm(m, end - r6 - r5 - r4 - (r3 + 1) / 2, y, r0 + r1 + r2 + r3 + r4 + r5 + r6, found);
    }
    r0 = r1;
    r1 = r2;
    r2 = r3;
    r3 = r4;
    r4 = r5;
    r5 = r6;
    start = end;
    dark = !dark;
  }
  return found;
}

// The candidates of the picture. Those that the most rows gave are first.
function finders(m: vision.Mask): Finder[] {
  let found: Finder[] = [];
  for y in 0..m.height {
    found = scan_row(m, y, found);
  }
  let out: Finder[] = [];
  for f in found {
    let at = out.len();
    out = out.append(f);
    while (at > 0 && out[at - 1].count < f.count) {
      out = out.with(at, out[at - 1]).with(at - 1, f);
      at -= 1;
    }
  }
  return out;
}
```

### Outline

The light rings of a finder are closed. Thus the outer edge of a light ring is the outline of a hole in the dark ring around it. That outline is a square in the symbol, and its sides are straight in the picture. The square of the second light ring is 3.5 modules from the middle.

The outline goes along the edges between the dark pixels and the light pixels. A point of the outline is a corner of a pixel. The scanner goes along the outline with the dark pixels on its right.

```fern
<<outline>>=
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
// the direction `d`. Two light pixels that touch at a corner are one
// shape: a thin light ring at an angle has such pixels.
function turn(m: vision.Mask, x: i32, y: i32, d: i32): i32 {
  let right = (d + 1) % 4;
  if (!m.at(x + AX[right], y + AY[right])) {
    return right;
  }
  return if (m.at(x + AX[d], y + AY[d])) { (d + 3) % 4 } else { d };
}

// The points of the outline that goes up the left edge of the dark pixel
// (x, y), one point for each step. None when the outline has more than
// `most` points.
function outline(m: vision.Mask, x: i32, y: i32, most: i32): Option[(i32[], i32[])] {
  let xs = __alloc_i32(most);
  let ys = __alloc_i32(most);
  let n = 0;
  let px = x;
  let py = y + 1;
  let d = 0;
  let going = true;
  while (going) {
    if (n == most) {
      return None;
    }
    xs = xs.with(n, px);
    ys = ys.with(n, py);
    n += 1;
    px += DX[d];
    py += DY[d];
    d = turn(m, px, py, d);
    going = px != x || py != y + 1 || d != 0;
  }
  return Some((xs.slice(0, n), ys.slice(0, n)));
}

// The dark pixel of the row of the finder `f` that has the outer edge of
// the light ring `ring` on its left. The edge is `ring + 0.5` modules to
// the right of the middle.
function ring_start(m: vision.Mask, f: Finder, ring: i32): Option[(i32, i32)] {
  let x = f.x as i32;
  let y = f.y as i32;
  if (!m.at(x, y)) {
    return None;
  }
  let most = (f.width / 3.0) as i32 + 2;
  let dark = true;
  for _ in 0..ring + 1 {
    let n = run(m, x, y, 1, 0, dark, most);
    if (n > most) {
      return None;
    }
    x += n;
    dark = !dark;
  }
  return if (m.at(x, y)) { Some((x, y)) } else { None };
}
```

### Square

The outline of a light ring has four sides. The scanner finds a point near each corner. The first point is farthest from the middle, and the second point is farthest from the first point. The other two points are farthest from the line between them, one on each side. A blur makes a corner round, so the scanner puts a line through the middle part of each side. Two lines cross at a corner.

A line through points is the line through their mean in the direction in which they are most spread.

```fern
<<square>>=
// The point of an outline that is farthest from (x, y).
function farthest(xs: [i32], ys: [i32], x: f64, y: f64): i32 {
  let far = 0;
  let most = -1.0;
  for i in 0..xs.len() {
    let dx = xs[i] as f64 - x;
    let dy = ys[i] as f64 - y;
    if (dx * dx + dy * dy > most) {
      most = dx * dx + dy * dy;
      far = i;
    }
  }
  return far;
}

// The two points of an outline that are farthest from the line through
// its points `a` and `c`, one on each side.
function sides_of(xs: [i32], ys: [i32], a: i32, c: i32): (i32, i32) {
  let bx = xs[c] - xs[a];
  let by = ys[c] - ys[a];
  let left = a;
  let right = a;
  let least = 0;
  let most = 0;
  for i in 0..xs.len() {
    let across = (xs[i] - xs[a]) * by - (ys[i] - ys[a]) * bx;
    if (across > most) {
      most = across;
      right = i;
    } else if (across < least) {
      least = across;
      left = i;
    }
  }
  return (left, right);
}

// The four points of an outline that are nearest to its corners, in the
// sequence of the outline. (x, y) is a point in the middle of the outline.
function corner_points(xs: [i32], ys: [i32], x: f64, y: f64): i32[] {
  let a = farthest(xs, ys, x, y);
  let c = farthest(xs, ys, xs[a] as f64, ys[a] as f64);
  let (b, d) = sides_of(xs, ys, a, c);
  let out = [a, b, c, d];
  for i in 1..4 {
    let v = out[i];
    let at = i;
    while (at > 0 && out[at - 1] > v) {
      out = out.with(at, out[at - 1]);
      at -= 1;
    }
    out = out.with(at, v);
  }
  return out;
}

// The line through points: through their mean, in the direction in which
// they are most spread.
function through(xs: [f64], ys: [f64]): Line {
  let count = xs.len() as f64;
  let mx = 0.0;
  let my = 0.0;
  for k in 0..xs.len() {
    mx += xs[k];
    my += ys[k];
  }
  mx /= count;
  my /= count;
  let sxx = 0.0;
  let sxy = 0.0;
  let syy = 0.0;
  for k in 0..xs.len() {
    let dx = xs[k] - mx;
    let dy = ys[k] - my;
    sxx += dx * dx;
    sxy += dx * dy;
    syy += dy * dy;
  }
  let half = (sxx - syy) / 2.0;
  let top = (sxx + syy) / 2.0 + (half * half + sxy * sxy).sqrt();
  if (sxx >= syy) {
    return Line { x: mx, y: my, dx: top - syy, dy: sxy };
  }
  return Line { x: mx, y: my, dx: sxy, dy: top - sxx };
}

// The line through the `count` points of an outline from the point `from`.
function fit(xs: [i32], ys: [i32], from: i32, count: i32): Line {
  let n = xs.len();
  let px: f64[] = [];
  let py: f64[] = [];
  for k in 0..count {
    px = px.append(xs[(from + k) % n] as f64);
    py = py.append(ys[(from + k) % n] as f64);
  }
  return through(px, py);
}

// The point where two lines cross. None for parallel lines.
function crossing(p: Line, q: Line): Option[(f64, f64)] {
  let det = p.dx * q.dy - p.dy * q.dx;
  if (det == 0.0 || det - det != 0.0) {
    return None;
  }
  let t = ((q.x - p.x) * q.dy - (q.y - p.y) * q.dx) / det;
  return Some((p.x + t * p.dx, p.y + t * p.dy));
}

// The four corners of the outline of a square, in the sequence of the
// outline. (x, y) is a point in the middle of the outline.
function square(xs: [i32], ys: [i32], x: f64, y: f64): Option[(f64, f64)[]] {
  let n = xs.len();
  let at = corner_points(xs, ys, x, y);
  let lines: Line[] = [];
  for i in 0..4 {
    let span = (at[(i + 1) % 4] - at[i] + n) % n;
    // A side has the middle three quarters of its points.
    if (span < 8) {
      return None;
    }
    lines = lines.append(fit(xs, ys, at[i] + span / 8, span - 2 * (span / 8)));
  }
  let out: (f64, f64)[] = [];
  for i in 0..4 {
    out = out.append(crossing(lines[(i + 3) % 4], lines[i])?);
  }
  return Some(out);
}
```

### Frame

A *frame* is a transform from the module coordinates to the pixels. The first frame moves the corners of the square that is 3.5 modules from the middle to the corners of the outline.

Damage to the second light ring, or to the dark ring around it, changes the outline. Then the rings of the finder are not correct through the frame, and the scanner uses the outline of the first light ring. That square is 1.5 modules from the middle, so its frame is less accurate.

The corners of an outline are accurate to approximately half a pixel, because a point of an outline is a corner of a pixel. That is not sufficient for a symbol with small modules: an error at the finder is three or more times larger at the edge of the symbol. Thus the scanner examines the brightness.

A light ring has two edges, and each edge is a square. At points along each side of a square, the scanner reads the brightness on a line across the edge. It finds the place where the brightness crosses the level. A line through the places of a side is accurate to a small part of a pixel. The four lines cross at the corners of the square.

A blur moves the two edges of a ring in opposite directions, and the square between them stays. Thus the frame moves the square in the middle of the ring to the mean of the two squares of the edges. Each symbol has the second light ring, 3 modules from the middle. A full symbol also has the third light ring, 5 modules from the middle, which gives a frame that is accurate farther from the middle.

The first frame can have each of the four rotations of the symbol, and it can be a mirror. The *orientation marks* are the twelve modules at the corners of the ring around the finder. Three of them are dark at the top left corner, two at the top right corner, and one at the bottom right corner. The scanner reads the twelve modules for each of the eight positions of the frame. It uses the position in which the most modules are correct.

```fern
<<frame>>=
// Whether the module point (u, v) is dark: the brightness at the point,
// through the frame `t`.
function dark_at(p: vision.Picture, t: vision.Transform, u: f64, v: f64): boolean {
  let (x, y) = t.map(u, v);
  // The pixels `level - 1` and `level` are on the two sides of a level.
  return p.gray.sample(x, y) < p.levels.at(x.floor() as i32, y.floor() as i32) as f64 - 0.5;
}

// The corners of the square that is `half` modules from the middle.
function corners_of(half: f64): (f64, f64)[] {
  return [(-half, -half), (half, -half), (half, half), (-half, half)];
}

// The corners in the picture of the outer edge of the light ring `ring`
// of the finder `f`: a square that is `ring + 0.5` modules from the middle.
function ring_corners(m: vision.Mask, f: Finder, ring: i32): Option[(f64, f64)[]] {
  let (x, y) = ring_start(m, f, ring)?;
  // The seven runs of the row are as long as a side of the largest
  // square, or longer. An outline with many more points is not that of
  // the ring.
  let (xs, ys) = outline(m, x, y, (f.width * 12.0) as i32 + 16)?;
  return square(xs, ys, f.x, f.y);
}

// The module point on the side `k` of the square that is `h` modules from
// the middle, `s` modules along the side from its middle. The sides are
// the top, right, bottom and left side.
function on_side(k: i32, h: f64, s: f64): (f64, f64) {
  let along = (k + 1) % 4;
  return (DX[k] as f64 * h + DX[along] as f64 * s, DY[k] as f64 * h + DY[along] as f64 * s);
}

// How much lighter than its level the picture is at the module point (u, v).
function above(p: vision.Picture, t: vision.Transform, u: f64, v: f64): f64 {
  let (x, y) = t.map(u, v);
  return p.gray.sample(x, y) - p.levels.at(x.floor() as i32, y.floor() as i32) as f64 + 0.5;
}

// The point of the picture where the brightness crosses its level on the
// line across the side `k` of the square `h`, at `s` modules along the
// side. The line goes three quarters of a module to each side of the
// frame `t`. None when the brightness does not cross the level there.
function edge_point(p: vision.Picture, t: vision.Transform, k: i32, h: f64, s: f64): Option[(f64, f64)] {
  // The ring on the inner side of the square is dark for an even ring.
  let sign = if (h as i32 % 2 == 0) { 1.0 } else { -1.0 };
  let (u0, v0) = on_side(k, h - 0.75, s);
  let before = sign * above(p, t, u0, v0);
  let best = f64.INFINITY;
  for j in 1..7 {
    let o = (j - 3) as f64 * 0.25;
    let (u, v) = on_side(k, h + o, s);
    let here = sign * above(p, t, u, v);
    if (before < 0.0 && here >= 0.0) {
      let at = o - 0.25 * here / (here - before);
      if (at.abs() < best.abs()) {
        best = at;
      }
    }
    before = here;
  }
  if (best == f64.INFINITY) {
    return None;
  }
  let (u, v) = on_side(k, h + best, s);
  return Some(t.map(u, v));
}

// The corners in the picture of the square that is `h` modules from the
// middle, from the brightness along its four sides. The frame `t` gives
// the area to examine.
function edge_square(p: vision.Picture, t: vision.Transform, h: f64): Option[(f64, f64)[]] {
  let lines: Line[] = [];
  for k in 0..4 {
    let xs: f64[] = [];
    let ys: f64[] = [];
    // The corners of a ring are round after a blur.
    let s = 1.0 - h;
    while (s <= h - 1.0) {
      if let Some((x, y)) = edge_point(p, t, k, h, s) {
        xs = xs.append(x);
        ys = ys.append(y);
      }
      s += 0.5;
    }
    if (xs.len() < 4) {
      return None;
    }
    lines = lines.append(through(xs, ys));
  }
  let out: (f64, f64)[] = [];
  for k in 0..4 {
    out = out.append(crossing(lines[(k + 3) % 4], lines[k])?);
  }
  return Some(out);
}

// The frame `t` made accurate with the two edges of the ring `ring`, which
// must be a light ring of the finder. A blur moves the two edges of a ring
// in opposite directions, and the square between them stays.
function sharper(p: vision.Picture, t: vision.Transform, ring: i32): Option[vision.Transform] {
  let outer = edge_square(p, t, ring as f64 + 0.5)?;
  let inner = edge_square(p, t, ring as f64 - 0.5)?;
  let between: (f64, f64)[] = [];
  for k in 0..4 {
    let (x, y) = outer[k];
    let (ix, iy) = inner[k];
    between = between.append(((x + ix) / 2.0, (y + iy) / 2.0));
  }
  return vision.quad_to_quad(corners_of(ring as f64), between);
}

// The number of the modules of the rings 0 to `last` that are not correct.
function ring_errors(p: vision.Picture, t: vision.Transform, first: i32, last: i32): i32 {
  let errors = 0;
  for v in -last..last + 1 {
    for u in -last..last + 1 {
      let ring = u.abs().max(v.abs());
      if (ring >= first && dark_at(p, t, u as f64, v as f64) != (ring % 2 == 0)) {
        errors += 1;
      }
    }
  }
  return errors;
}

// The module point (u, v) in the position `k` of a frame. The positions 0
// to 3 are the four rotations, and the positions 4 to 7 are their mirrors.
function placed(k: i32, u: i32, v: i32): (f64, f64) {
  let a = if (k >= 4) { v } else { u };
  let b = if (k >= 4) { u } else { v };
  for i in 0..k % 4 {
    let next = -b;
    b = a;
    a = next;
  }
  return (a as f64, b as f64);
}

// The number of the orientation marks that are correct in the position
// `k` of the frame `t`. `r` is the ring of the marks.
function marks(p: vision.Picture, t: vision.Transform, k: i32, r: i32): i32 {
  let dark = [(-r, -r), (1 - r, -r), (-r, 1 - r), (r, -r), (r, 1 - r), (r, r - 1)];
  let light = [(r - 1, -r), (r, r), (r - 1, r), (-r, r), (1 - r, r), (-r, r - 1)];
  let good = 0;
  for i in 0..6 {
    let (du, dv) = dark[i];
    let (x, y) = placed(k, du, dv);
    if (dark_at(p, t, x, y)) {
      good += 1;
    }
    let (lu, lv) = light[i];
    let (a, b) = placed(k, lu, lv);
    if (!dark_at(p, t, a, b)) {
      good += 1;
    }
  }
  return good;
}

// The frame `t` in the position that its orientation marks show. `r` is
// the ring of the marks. None when no position has ten correct marks.
function oriented(p: vision.Picture, t: vision.Transform, r: i32): Option[vision.Transform] {
  let best = 0;
  let most = 0;
  for k in 0..8 {
    let good = marks(p, t, k, r);
    if (good > most) {
      most = good;
      best = k;
    }
  }
  if (most < 10) {
    return None;
  }
  let to: (f64, f64)[] = [];
  for (u, v) in [(-1, -1), (1, -1), (1, 1), (-1, 1)] {
    let (x, y) = placed(best, u, v);
    to = to.append(t.map(x * 4.0, y * 4.0));
  }
  return vision.quad_to_quad(corners_of(4.0), to);
}
```

### Reference grid

A full symbol has a reference grid: lines of alternate dark and light modules, 16 modules apart. One line goes through the middle along each axis. Where two lines cross, the module is dark, and the four modules next to it on the lines are light.

A frame from a ring of the finder is accurate near the finder. An error of a small part of a pixel at the ring is many times larger at the edge of a large symbol. Thus the scanner makes the frame better with the reference grid, in steps that go out from the finder. Each frame must be accurate to less than one module at the places of the next step.

The brightness along a line of the grid is a wave: two modules are one turn. The scanner takes 16 samples along 4 modules and calculates the phase of that wave. The phase gives the distance to the middle of the nearest dark module. This is accurate after a blur also, because a blur makes the wave smaller and does not move it.

The first step uses the four crossings at 16 modules from the middle along the two axes. The next steps use those at 32, 48 and 64 modules.

```fern
<<reference grid>>=
// The cosine and the sine of a quarter of a module on a line of the
// reference grid, where two modules are one turn.
const WAVE_COS: f64[] = [1.0, 0.7071067811865476, 0.0, -0.7071067811865476, -1.0, -0.7071067811865476, 0.0, 0.7071067811865476];

const WAVE_SIN: f64[] = [0.0, 0.7071067811865476, 1.0, 0.7071067811865476, 0.0, -0.7071067811865476, -1.0, -0.7071067811865476];

// The distance in modules from the module point (u, v) to the middle of
// the dark module of a line of the reference grid. The line goes along the
// step (du, dv), and (u, v) is less than one module from that middle. The
// 16 samples are 4 modules of the line: 3 modules on the side of the
// middle of the symbol, and 1 module on the other side. None when the
// samples do not alternate.
function phase(p: vision.Picture, t: vision.Transform, u: f64, v: f64, du: f64, dv: f64): Option[f64] {
  let out = if (u * du + v * dv < 0.0) { -1.0 } else { 1.0 };
  let c = 0.0;
  let s = 0.0;
  let least = 255.0;
  let most = 0.0;
  for k in -12..4 {
    let d = out * (k as f64) / 4.0;
    let (x, y) = t.map(u + d * du, v + d * dv);
    let g = p.gray.sample(x, y);
    c += g * WAVE_COS[k & 7];
    s += g * WAVE_SIN[k & 7];
    least = least.min(g);
    most = most.max(g);
  }
  // The sum of 16 samples of a wave is 8 times the size of the wave.
  if (c * c + s * s < (most - least) * (most - least) * 4.0 || most - least < 8.0) {
    return None;
  }
  // The dark modules are the low part of the wave.
  return Some(out * (-s).atan2(-c) / 3.141592653589793);
}

// The pixel point of the middle of the dark module at the crossing (u, v)
// of the reference grid.
function crossing_at(p: vision.Picture, t: vision.Transform, u: f64, v: f64): Option[(f64, f64)] {
  let x = u + phase(p, t, u, v, 1.0, 0.0)?;
  return Some(t.map(x, v + phase(p, t, x, v, 0.0, 1.0)?));
}

// The frame `t` made better with the four crossings that are `at` modules
// from the middle along the two axes.
function at_crossings(p: vision.Picture, t: vision.Transform, at: f64): Option[vision.Transform] {
  let to: (f64, f64)[] = [];
  let from = corners_of(at);
  for (u, v) in from {
    to = to.append(crossing_at(p, t, u, v)?);
  }
  return vision.quad_to_quad(from, to);
}

// The frame `t` made better with the reference grid of a symbol that goes
// `reach` modules from its middle.
function refined(p: vision.Picture, own t: vision.Transform, reach: i32): vision.Transform {
  let at = 16;
  while (at <= reach) {
    let Some(next) = at_crossings(p, t, at as f64) else {
      return t;
    };
    t = next;
    at += 16;
  }
  return t;
}
```

### Read

The scanner reads the finder through the first frame. More than an eighth of incorrect modules shows a shape that is not a finder.

In a full symbol, the ring that is 5 modules from the middle is light and the next ring is dark. In a compact symbol, those two rings hold the mode message, the orientation marks and data.

A symbol with fewer than 16 modules from its middle to its edge has no place where two lines of the reference grid cross. When such a symbol does not decode, the scanner tunes the frame. The brightness between two modules is near the level, so the samples of an accurate frame are far from the level. The scanner moves each corner of a square a small distance along each axis. It keeps the move when the samples are farther from the level.

The scanner starts with the square that is 7 modules from the middle, where the frame of the finder is accurate. Each larger square starts from the frame of the square before.

```fern
<<read>>=
// The modules of the square that goes `reach` modules from the middle.
function sample(p: vision.Picture, t: vision.Transform, reach: i32): boolean[] {
  let size = 2 * reach + 1;
  let out = __alloc_bool(size * size);
  for v in 0..size {
    for u in 0..size {
      if (dark_at(p, t, (u - reach) as f64, (v - reach) as f64)) {
        out = out.with(v * size + u, true);
      }
    }
  }
  return out;
}

// How far the brightness at the middle of each module is from its level,
// as a sum for the symbol that goes `reach` modules from its middle. The
// brightness between two modules is near the level. Thus the sum is large
// when each sample is far from the edges of its module.
function clear(p: vision.Picture, t: vision.Transform, reach: i32): f64 {
  let sum = 0.0;
  for v in -reach..reach + 1 {
    for u in -reach..reach + 1 {
      let (x, y) = t.map(u as f64, v as f64);
      sum += (p.gray.sample(x, y) - p.levels.at(x.floor() as i32, y.floor() as i32) as f64).abs();
    }
  }
  return sum;
}

// The frame `t` with each corner of the symbol moved `step` modules along
// each axis in sequence, when that makes the samples clearer.
function moved(p: vision.Picture, own t: vision.Transform, reach: i32, step: f64): vision.Transform {
  let from = corners_of(reach as f64);
  let best = clear(p, t, reach);
  for i in 0..4 {
    for (du, dv) in [(step, 0.0), (-step, 0.0), (0.0, step), (0.0, -step)] {
      let to: (f64, f64)[] = [];
      for k in 0..4 {
        let (u, v) = from[k];
        to = to.append(if (k == i) { t.map(u + du, v + dv) } else { t.map(u, v) });
      }
      if let Some(trial) = vision.quad_to_quad(from, to) {
        let sum = clear(p, trial, reach);
        if (sum > best) {
          best = sum;
          t = trial;
        }
      }
    }
  }
  return t;
}

// The frame `t` made better for a symbol with no crossings of a reference
// grid.
function tuned(p: vision.Picture, own t: vision.Transform, reach: i32): vision.Transform {
  // The frame of the finder is accurate near the finder. Each larger
  // square starts from a frame that is accurate for the square before.
  let at = reach.min(7) - 2;
  while (at < reach) {
    at = reach.min(at + 2);
    for step in [0.25, 0.25, 0.125] {
      t = moved(p, t, at, step);
    }
  }
  return t;
}

// The frame of the finder `f` from the outline of its light ring `ring`.
// None when the rings of the finder are not correct through the frame.
function first_frame(p: vision.Picture, f: Finder, ring: i32): Option[vision.Transform] {
  let rough = vision.quad_to_quad(corners_of(ring as f64 + 0.5), ring_corners(p.mask, f, ring)?)?;
  let first = sharper(p, rough, 3).unwrap_or(rough);
  // An eighth of the 81 modules.
  return if (ring_errors(p, first, 0, 4) > 10) { None } else { Some(first) };
}

// The frame of the finder `f` in the position of its symbol, and true for
// a compact symbol.
function frame(p: vision.Picture, f: Finder): Option[(vision.Transform, boolean)] {
  // Damage to the second light ring, or to the dark ring around it,
  // changes the outline. The first light ring is smaller, thus its
  // outline gives a frame that is less accurate.
  let first = match (first_frame(p, f, 3)) {
    Some(t) => t,
    None => first_frame(p, f, 1)?,
  };
  // An eighth of the 88 modules of the two rings.
  if (ring_errors(p, first, 5, 6) > 11) {
    return Some((oriented(p, first, 5)?, true));
  }
  return Some((oriented(p, sharper(p, first, 5).unwrap_or(first), 7)?, false));
}

// The symbol of the finder `f`.
function read_one(p: vision.Picture, f: Finder): Option[Symbol] {
  let (first, compact) = frame(p, f)?;
  let layers = aztec.layers(compact, sample(p, first, if (compact) { 5 } else { 7 }))?;
  let size = aztec.size_of(compact, layers);
  let t = if (compact) { first } else { refined(p, first, size / 2) };
  let got = aztec.decode(size, sample(p, t, size / 2));
  if let Err(_) = got {
    if (size / 2 < 16) {
      t = tuned(p, t, size / 2);
      got = aztec.decode(size, sample(p, t, size / 2));
    }
  }
  let Ok(reading) = got else {
    return None;
  };
  let edge = size as f64 / 2.0;
  return Some(Symbol { reading: reading, corners: [t.map(-edge, -edge), t.map(edge, -edge), t.map(edge, edge), t.map(-edge, edge)] });
}

// True when the point (x, y) is in the symbol `s`.
function holds(s: Symbol, x: f64, y: f64): boolean {
  let (ax, ay) = s.corners[0];
  let (cx, cy) = s.corners[2];
  let mx = (ax + cx) / 2.0;
  let my = (ay + cy) / 2.0;
  return (x - mx) * (x - mx) + (y - my) * (y - my) < ((ax - mx) * (ax - mx) + (ay - my) * (ay - my)) / 2.0;
}

// Each symbol of a picture that `vision.picture` made.
pub function symbols_in(picture: vision.Picture): Symbol[] {
  let out: Symbol[] = [];
  for f in finders(picture.mask) {
    let known = false;
    for s in out {
      known = known || holds(s, f.x, f.y);
    }
    if (!known) {
      if let Some(s) = read_one(picture, f) {
        out = out.append(s);
      }
    }
  }
  return out;
}

// Each symbol of a grey picture.
pub function symbols(g: vision.Gray): Symbol[] {
  return symbols_in(vision.picture(g));
}
```

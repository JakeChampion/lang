# Triangles from polygons and lines

This module changes polygons, lines and blocks into triangles, for a GPU that can draw only triangles.

## Model

`fill` takes the rings of one or more polygons and gives the triangles that cover them. A triangle is three indexes of points. The points stay as they are, so the program can send them to the GPU with no change.

The method cuts ears. An ear is a triangle of three points in a row, with no other point of the ring in it. The method takes an ear away and looks at the ring that stays, until nothing stays. A hole first becomes a part of the outside ring through a bridge, which is a line that goes there and back.

Only a point with a turn to the outside can be in an ear, and there are few such points in most shapes. A grid holds them, so the test of an ear looks only at the points near it.

`stroke` gives the triangles of a line with a width. The width is not in the result. Each vertex has a point of the line and a direction, and the shader moves the vertex in that direction by half the width. So the program can change the width at each frame, and a map keeps the width of its roads while the user zooms.

## The vertices of a line

`Lines` has the vertices and the triangles of many lines. A vertex is three words of 32 bits, in the order of the memory of a GPU:

1. The x and the y of the point, with 16 bits each.
2. The x and the y of the direction, with 16 bits each. The number 4096 is one time half the width.
3. The distance from the start of the line, with 16 bits, and then the side and the tip, with 8 bits each. The distance stops at 32767. The side is -127 at one edge, 0 in the middle and 127 at the other edge. The tip is 0 in the line and 127 at the far end of a round end.

A round end or a round turn is a rectangle that goes past the point by half the width. The shader cuts the circle from it: a pixel is in the line where the length of (side, tip) is less than 127. So a round end needs only two more vertices, and it is a true circle at each width.

## The vertices of a block

`raise` makes a block from a polygon: a wall at each side of it, and a roof. A block has no floor. Thus a map can show its buildings with their height. `Blocks` has the vertices and the triangles of many blocks. A vertex is two words of 32 bits:

1. The x and the y of the point, with 16 bits each.
2. The height, with 16 bits, and then the x and the y of the direction that the wall faces, with 8 bits each. The number 127 is one. The direction of a roof is 0 and 0.

## Contracts

A ring with a positive area starts a polygon, and the rings after it with a negative area are its holes. The area is the sum of `x[i] * y[i + 1] - x[i + 1] * y[i]`. A ring is closed: its first point does not come again at its end. This is the order of the rings of a vector tile (`std/mvt`). A ring with no area gives nothing, and a hole with no polygon before it also gives nothing.

Each coordinate is between -536,870,912 and 536,870,912. All the tests of the ears are exact.

For rings that do not cross themselves or each other, the triangles cover the polygon exactly one time. For rings that cross, `fill` ends and gives triangles that are near the shape. The points of a ring that are on a straight line can stay without a triangle.

`fill` adds `base` to each index, so the points of many polygons can be in one buffer.

A line has points between -32,768 and 32,767. `stroke` goes past a point at the place of the point before it. A line with one point gives nothing. Two triangles of a line can cover the same place at a sharp turn, so a line that is not opaque is darker there.

## Complexity

The time is near linear for the shapes of a map. The worst case is quadratic.

## Executable example

```fern test name=std-tessellate-example
import "std/array";
import "std/tessellate";

function main(): i32 {
  // A square of 10 by 10 with a square hole of 2 by 2.
  let points = [0, 0, 10, 0, 10, 10, 0, 10, 4, 4, 4, 6, 6, 6, 6, 4];
  let triangles = tessellate.fill([], points, [0, 4], 0);
  if (triangles.len() != 3 * 8) { return 1; }
  // The same points as one ring: a polygon of 8 points has 6 triangles.
  if (tessellate.fill([], points, [0], 0).len() != 3 * 6) { return 2; }
  // A line with one small turn: two vertices at each point.
  let road = tessellate.stroke(tessellate.no_lines(), [0, 0, 100, 0, 200, 10], 0, 3, false, tessellate.Miter, tessellate.Butt);
  if (road.vertices.len() != 3 * 6 || road.indices.len() != 3 * 4) { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<nodes>>

<<rings>>

<<bridges>>

<<grid>>

<<ears>>

<<polygons>>

<<lines>>

<<blocks>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module changes polygons, lines and blocks into triangles.
import "core/cmp";
import "std/array";
import "std/f64";
import "std/i32";
import "std/i64";
```

### `nodes`

The points of a ring are nodes of a double list. All the nodes are in one array, so a change of a link is one write.

```fern
<<nodes>>=
// The words of a node: the place of the point, the nodes before and after it,
// the index of the point, the sign of the turn there, and the next node in
// its cell of the grid. The sign is -1 for a turn to the outside.
const X: i32 = 0;

const Y: i32 = 1;

const PREV: i32 = 2;

const NEXT: i32 = 3;

const POINT: i32 = 4;

const TURN: i32 = 5;

const CHAIN: i32 = 6;

const SIZE: i32 = 7;

// Two times the area of the triangle of the three places. It is positive
// when they turn to the inside of a ring with a positive area.
@inline
function cross(ax: i32, ay: i32, bx: i32, by: i32, cx: i32, cy: i32): i64 {
  (bx - ax) as i64 * ((cy - by) as i64) - (by - ay) as i64 * ((cx - bx) as i64)
}

// The turn at the node `b`.
function turn(n: [i32], b: i32): i64 {
  let a = n[b + PREV];
  let c = n[b + NEXT];
  cross(n[a + X], n[a + Y], n[b + X], n[b + Y], n[c + X], n[c + Y])
}

function add(own n: i32[], x: i32, y: i32, prev: i32, next: i32, point: i32): i32[] {
  n.append(x).append(y).append(prev).append(next).append(point).append(0).append(-1)
}

// Joins the node `a` to the node `b` after it.
function join(own n: i32[], a: i32, b: i32): i32[] {
  n.with(a + NEXT, b).with(b + PREV, a)
}
```

### `rings`

```fern
<<rings>>=
// Two times the area of the ring of the points from `from` to `to`.
function area(points: [i32], from: i32, to: i32): i64 {
  let sum = 0i64;
  let j = to - 1;
  for i in from..to {
    sum += points[2 * j] as i64 * (points[2 * i + 1] as i64) - points[2 * i] as i64 * (points[2 * j + 1] as i64);
    j = i;
  }
  sum
}

// Adds the ring of the points from `from` to `to` to the nodes. Its first
// node is the first node after the nodes of `n`.
function add_ring(own n: i32[], points: [i32], from: i32, to: i32): i32[] {
  let first = n.len();
  let last = first + (to - from - 1) * SIZE;
  let at = first;
  for i in from..to {
    let prev = if at == first { last } else { at - SIZE };
    let next = if at == last { first } else { at + SIZE };
    n = add(n, points[2 * i], points[2 * i + 1], prev, next, i);
    at += SIZE;
  }
  n
}
```

### `bridges`

A bridge goes from the leftmost point of a hole to a point of the ring that it can see. A ray to the left finds the edge that is nearest. The end of that edge can be behind a different part of the ring. Then the bridge goes to the point with the smallest angle from the ray, because nothing can hide that one.

A hole can touch the ring at one point. Then there is no bridge, and the ring goes through the hole from the node at that place that has the hole on its inside.

The sides of the ring are in bands of rows, so the search for a bridge looks only at the sides near the ray. A side is in a band as its first node. A node can be in a band two times, or in a band that its side left. So each search looks at the place of the side again.

The holes go into the ring from the left to the right, so a hole never hides an edge from a hole before it.

```fern
<<bridges>>=
// The leftmost node of the ring that has the node `first`.
function leftmost(n: [i32], first: i32): i32 {
  let best = first;
  let at = n[first + NEXT];
  while at != first {
    if n[at + X] < n[best + X] || n[at + X] == n[best + X] && n[at + Y] < n[best + Y] {
      best = at;
    }
    at = n[at + NEXT];
  }
  best
}

// The place where the edge from `p` to `q` crosses the row `y`.
function crossing(n: [i32], p: i32, q: i32, y: i32): f64 {
  let dy = (n[q + Y] - n[p + Y]) as f64;
  n[p + X] as f64 + (y - n[p + Y]) as f64 * ((n[q + X] - n[p + X]) as f64) / dy
}

// The top of the bands, the shift from a row to its band, the first entry of
// each band, and the entries. An entry is a node and the next entry.
struct Bands { top: i32, shift: i32, heads: i32[], entries: i32[] }

// The most bands.
const BANDS: i32 = 256;

// Empty bands for `count` nodes in the rows of the points from `from` to
// `to`.
function bands_of(points: [i32], from: i32, to: i32, count: i32): Bands {
  let (y0, y1) = (points[2 * from + 1], points[2 * from + 1]);
  for i in from..to {
    y0 = y0.min(points[2 * i + 1]);
    y1 = y1.max(points[2 * i + 1]);
  }
  let many = (count / 16).clamp(1, BANDS);
  let shift = 0;
  while y1 - y0 >> shift >= many {
    shift += 1;
  }
  Bands { top: y0, shift: shift, heads: empty_cells((y1 - y0 >> shift) + 1), entries: [] }
}

// `n` cells with no node.
function empty_cells(n: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..n {
    out = out.append(-1);
  }
  out
}

// The band of the row `y`. A row outside the polygon is in the band at the
// end.
function band(b: Bands, y: i32): i32 {
  (y - b.top >> b.shift).clamp(0, b.heads.len() - 1)
}

// Adds the side that starts at the node `p`.
function with_side(own b: Bands, n: [i32], p: i32): Bands {
  let i = band(b, n[p + Y]);
  let j = band(b, n[n[p + NEXT] + Y]);
  let Bands { top, shift, heads, entries } = b;
  for k in i.min(j)..i.max(j) + 1 {
    entries = entries.append(p).append(heads[k]);
    heads = heads.with(k, entries.len() - 2);
  }
  Bands { top: top, shift: shift, heads: heads, entries: entries }
}

// Adds the sides from the node `from` to the node `to` of the ring.
function with_sides(own b: Bands, n: [i32], from: i32, to: i32): Bands {
  let p = from;
  while true {
    b = with_side(b, n, p);
    p = n[p + NEXT];
    if p == to {
      break;
    }
  }
  b
}

// The node of the ring at the place of `m`, or -1. When there are more, it is
// the one that has the ring of `m` on its inside.
function touching(n: [i32], b: Bands, m: i32): i32 {
  let e = b.heads[band(b, n[m + Y])];
  while e >= 0 {
    let p = b.entries[e];
    if n[p + X] == n[m + X] && n[p + Y] == n[m + Y] && sees(n, p, n[m + NEXT]) && sees(n, p, n[m + PREV]) {
      return p;
    }
    e = b.entries[e + 1];
  }
  -1
}

// The end of the nearest side on the left of the node `m`, and the place on
// that side. The end is -1 when there is no side.
function nearest(n: [i32], b: Bands, m: i32): (i32, f64) {
  let (hx, hy) = (n[m + X], n[m + Y]);
  let best = -1;
  let place = -1073741824.0;
  let e = b.heads[band(b, hy)];
  while e >= 0 {
    let p = b.entries[e];
    let q = n[p + NEXT];
    if n[p + Y] >= hy && n[q + Y] <= hy && n[p + Y] != n[q + Y] {
      let x = crossing(n, p, q, hy);
      if x <= hx as f64 && x > place {
        place = x;
        best = if n[p + X] < n[q + X] { p } else { q };
      }
    }
    e = b.entries[e + 1];
  }
  (best, place)
}

// True when the node `m` is on the inside of the turn at the node `p`.
function sees(n: [i32], p: i32, m: i32): bool {
  let a = n[p + PREV];
  let c = n[p + NEXT];
  let (x, y) = (n[m + X], n[m + Y]);
  let before = cross(n[a + X], n[a + Y], n[p + X], n[p + Y], x, y) >= 0i64;
  let after = cross(n[p + X], n[p + Y], n[c + X], n[c + Y], x, y) >= 0i64;
  if turn(n, p) > 0i64 { before && after } else { before || after }
}

// The triangle in which a point can hide the end of a side from the node `m`.
// The ray goes to the left from `hx`, `hy` to `place`, and `ex`, `ey` is the
// end of the side.
struct Ray { m: i32, hx: i32, hy: i32, place: f64, ex: i32, ey: i32 }

function (r: Ray) has(x: i32, y: i32): bool {
  if x >= r.hx || x < r.ex || y < r.hy.min(r.ey) || y > r.hy.max(r.ey) {
    return false;
  }
  if r.ey == r.hy {
    return true;
  }
  let part = (y - r.hy) as f64 / ((r.ey - r.hy) as f64);
  let (left, right) = (r.place, r.hx as f64);
  let end = r.ex as f64;
  x as f64 >= left + (end - left) * part && x as f64 <= right + (end - right) * part
}

// The slope of the line from the start of the ray to the place x, y.
function (r: Ray) slope(x: i32, y: i32): f64 {
  (r.hy - y).abs() as f64 / ((r.hx - x) as f64)
}

// The node of the band `k` with the smallest slope below `slope`, and that
// slope. It is `to` when there is none.
function (r: Ray) least(n: [i32], b: Bands, k: i32, to: i32, slope: f64): (i32, f64) {
  let e = b.heads[k];
  while e >= 0 {
    let p = b.entries[e];
    let (x, y) = (n[p + X], n[p + Y]);
    if r.has(x, y) && sees(n, p, r.m) {
      let s = r.slope(x, y);
      if s < slope || s == slope && x > n[to + X] {
        slope = s;
        to = p;
      }
    }
    e = b.entries[e + 1];
  }
  (to, slope)
}

// The node of the ring to which the bridge from `m` goes, or -1.
function seen(n: [i32], b: Bands, m: i32): i32 {
  let (to, place) = nearest(n, b, m);
  if to < 0 {
    return -1;
  }
  let (hy, ey) = (n[m + Y], n[to + Y]);
  let r = Ray { m: m, hx: n[m + X], hy: hy, place: place, ex: n[to + X], ey: ey };
  let slope = if r.ex < r.hx && sees(n, to, m) { r.slope(r.ex, ey) } else { 1.0e30 };
  for k in band(b, hy.min(ey))..band(b, hy.max(ey)) + 1 {
    let (p, s) = r.least(n, b, k, to, slope);
    to = p;
    slope = s;
  }
  to
}

// Puts the hole with the leftmost node `m` into the ring.
function bridged(own n: i32[], own b: Bands, m: i32): (i32[], Bands) {
  let touch = touching(n, b, m);
  let p = if touch >= 0 { touch } else { seen(n, b, m) };
  if p < 0 {
    return (n, b);
  }
  let after = n[p + NEXT];
  let last = n[m + PREV];
  let second = n[m + NEXT];
  let p2 = n.len();
  let (px, py, pi) = (n[p + X], n[p + Y], n[p + POINT]);
  n = add(n, px, py, last, after, pi);
  if touch >= 0 {
    n = join(join(join(n, p, second), last, p2), p2, after);
  } else {
    let m2 = p2 + SIZE;
    let (mx, my, mi) = (n[m + X], n[m + Y], n[m + POINT]);
    n = add(n, mx, my, last, p2, mi);
    n = join(join(join(join(n, p, m), last, m2), m2, p2), p2, after);
  }
  b = with_sides(b, n, p, after);
  (n, b)
}
```

### `grid`

```fern
<<grid>>=
// The corner of the grid, the columns and the rows, and the shift from a
// distance to a cell.
struct Grid { x: i32, y: i32, across: i32, down: i32, shift: i32 }

// The most cells on a side.
const SIDE: i32 = 64;

// Writes the sign of each turn of the ring, and gives the count of the turns
// to the outside.
function marked(own n: i32[], ring: i32): (i32[], i32) {
  let count = 0;
  let p = ring;
  while true {
    let t = turn(n, p).signum() as i32;
    n = n.with(p + TURN, t);
    if t < 0 {
      count += 1;
    }
    p = n[p + NEXT];
    if p == ring {
      break;
    }
  }
  (n, count)
}

// A grid over the ring for `count` nodes.
function grid_of(n: [i32], ring: i32, count: i32): Grid {
  let (x0, y0) = (n[ring + X], n[ring + Y]);
  let (x1, y1) = (x0, y0);
  let p = n[ring + NEXT];
  while p != ring {
    let (x, y) = (n[p + X], n[p + Y]);
    x0 = if x < x0 { x } else { x0 };
    x1 = if x > x1 { x } else { x1 };
    y0 = if y < y0 { y } else { y0 };
    y1 = if y > y1 { y } else { y1 };
    p = n[p + NEXT];
  }
  let side = 1;
  while side < SIDE && side * side < count {
    side += side;
  }
  let shift = 0;
  while (x1 - x0 | y1 - y0) >> shift >= side {
    shift += 1;
  }
  Grid { x: x0, y: y0, across: (x1 - x0 >> shift) + 1, down: (y1 - y0 >> shift) + 1, shift: shift }
}

@inline
function cell(g: Grid, x: i32, y: i32): i32 {
  (y - g.y >> g.shift) * g.across + (x - g.x >> g.shift)
}

// Puts the nodes that turn to the outside in the cells. `heads` has the first node
// of each cell.
function placed(own n: i32[], ring: i32, g: Grid): (i32[], i32[]) {
  let heads = empty_cells(g.across * g.down);
  let p = ring;
  while true {
    if n[p + TURN] < 0 {
      let at = cell(g, n[p + X], n[p + Y]);
      n = n.with(p + CHAIN, heads[at]);
      heads = heads.with(at, p);
    }
    p = n[p + NEXT];
    if p == ring {
      break;
    }
  }
  (n, heads)
}
```

### `ears`

A ring can touch the ear from the inside of the polygon. A node on the third side of the ear does not stop it, because that side becomes a side of the ring that stays. A node on one of the other two sides, or at the tip, can stop the ear. It does so only when the ring goes from there into the ear.

A node with no turn goes away before the search takes an ear next to it. It is a point on a straight line, or the end of a line that goes there and back. Such a line has no inside, so an ear on one of its sides is wrong. So the first pass takes only these nodes, and the search looks at both ends of a new side.

A ring that crosses itself can have no ear. The last pass then takes the first corner that turns to the inside.

```fern
<<ears>>=
// The turn from the side with the nodes `a` and `b` to the node `p`.
@inline
function side(n: [i32], a: i32, b: i32, p: i32): i64 {
  cross(n[a + X], n[a + Y], n[b + X], n[b + Y], n[p + X], n[p + Y])
}

// True when the node `p` stops the ear of the nodes `a`, `b` and `c`.
@inline
function stops(n: [i32], p: i32, a: i32, b: i32, c: i32): bool {
  let first = side(n, a, b, p);
  let second = side(n, b, c, p);
  // One test for the three signs, because they are hard to predict.
  if (first | second | side(n, c, a, p) - 1i64) < 0i64 {
    return false;
  }
  first > 0i64 && second > 0i64 || goes_in(n, p, a, b, c, first, second)
}

// True when the ring goes from the node `p`, on a side of the ear, into the
// ear. `first` and `second` are the turns from the two sides to `p`.
function goes_in(n: [i32], p: i32, a: i32, b: i32, c: i32, first: i64, second: i64): bool {
  for q in [n[p + PREV], n[p + NEXT]] {
    if (first > 0i64 || side(n, a, b, q) > 0i64) && (second > 0i64 || side(n, b, c, q) > 0i64) {
      return true;
    }
  }
  false
}

@inline
function least_of(a: i32, b: i32, c: i32): i32 {
  let m = if a < b { a } else { b };
  if m < c { m } else { c }
}

@inline
function most_of(a: i32, b: i32, c: i32): i32 {
  let m = if a > b { a } else { b };
  if m > c { m } else { c }
}

// True when no node with a turn to the outside is in the triangle of the ear at `b`.
function clear(n: [i32], heads: [i32], g: Grid, b: i32): bool {
  let a = n[b + PREV];
  let c = n[b + NEXT];
  let left = least_of(n[a + X], n[b + X], n[c + X]) - g.x >> g.shift;
  let right = most_of(n[a + X], n[b + X], n[c + X]) - g.x >> g.shift;
  let top = least_of(n[a + Y], n[b + Y], n[c + Y]) - g.y >> g.shift;
  let bottom = most_of(n[a + Y], n[b + Y], n[c + Y]) - g.y >> g.shift;
  for row in top..bottom + 1 {
    for at in row * g.across + left..row * g.across + right + 1 {
      let p = heads[at];
      while p >= 0 {
        if n[p + TURN] < 0 && stops(n, p, a, b, c) {
          return false;
        }
        p = n[p + CHAIN];
      }
    }
  }
  true
}

// The node to look at after the side from `a` to `c` is new.
function after_side(n: [i32], a: i32, c: i32): i32 {
  if n[a + TURN] == 0 {
    return a;
  }
  // The node after the next one makes triangles that are less thin.
  if n[c + TURN] == 0 { c } else { n[c + NEXT] }
}

function is_ear(n: [i32], heads: [i32], g: Grid, b: i32, pass: i32): bool {
  n[b + TURN] > 0 && pass > 0 && (pass == 2 || clear(n, heads, g, b))
}

// Adds the triangles of the ring that has the node `ring`. Pass 0 takes the
// nodes with no turn, pass 1 the ears, and pass 2 each turn to the inside.
function clipped(own out: i32[], own n: i32[], heads: [i32], g: Grid, ring: i32, base: i32): i32[] {
  let b = ring;
  let stop = ring;
  let pass = 0;
  while pass < 3 {
    let a = n[b + PREV];
    let c = n[b + NEXT];
    if a == c || b == c {
      break;
    }
    let ear = is_ear(n, heads, g, b, pass);
    if ear || n[b + TURN] == 0 {
      if ear {
        out = out.append(n[a + POINT] + base).append(n[b + POINT] + base).append(n[c + POINT] + base);
      }
      n = join(n.with(b + TURN, 0), a, c);
      n = n.with(a + TURN, turn(n, a).signum() as i32);
      n = n.with(c + TURN, turn(n, c).signum() as i32);
      b = after_side(n, a, c);
      stop = b;
      pass = pass.min(1);
    } else {
      b = c;
      if b == stop {
        pass += 1;
      }
    }
  }
  out
}
```

### `polygons`

```fern
<<polygons>>=
// The index after the last point of the ring `k`.
function end_of(points: [i32], starts: [i32], k: i32): i32 {
  if k + 1 < starts.len() { starts[k + 1] } else { points.len() / 2 }
}

// Puts the holes into the first ring, which has the points from `from` to
// `to`.
function with_holes(own n: i32[], points: [i32], from: i32, to: i32, holes: i64[]): i32[] {
  let b = with_sides(bands_of(points, from, to, n.len() / SIZE), n, 0, 0);
  for m in cmp.sort(holes) {
    let (n1, b1) = bridged(n, b, m as i32);
    n = n1;
    b = b1;
  }
  n
}

// The triangles of the polygon with the rings from `first` to `last`. The
// first ring is the outside.
function polygon(own out: i32[], points: [i32], starts: [i32], first: i32, last: i32, base: i32): i32[] {
  let n = add_ring([], points, starts[first], end_of(points, starts, first));
  // The column of the leftmost node of each hole, and the node below it.
  let holes: i64[] = [];
  for k in first + 1..last {
    let (from, to) = (starts[k], end_of(points, starts, k));
    if area(points, from, to) == 0i64 {
      continue;
    }
    let at = n.len();
    n = add_ring(n, points, from, to);
    let m = leftmost(n, at);
    holes = holes.append(n[m + X] as i64 << 32 | m as i64);
  }
  if holes.len() > 0 {
    n = with_holes(n, points, starts[first], end_of(points, starts, first), holes);
  }
  let (marks, count) = marked(n, 0);
  let g = grid_of(marks, 0, count);
  let (ready, heads) = placed(marks, 0, g);
  clipped(out, ready, heads, g, 0, base)
}

// Adds the triangles of the polygons to `out`, and gives it. `points` has the
// x and the y of each point, in turn, and `starts` the index of the first
// point of each ring. `base` goes on each index.
pub function fill(own out: i32[], points: [i32], starts: [i32], base: i32): i32[] {
  let first = -1;
  for k in 0..starts.len() {
    if area(points, starts[k], end_of(points, starts, k)) > 0i64 {
      if first >= 0 {
        out = polygon(out, points, starts, first, k, base);
      }
      first = k;
    }
  }
  if first >= 0 { polygon(out, points, starts, first, starts.len(), base) } else { out }
}
```

### `lines`

At a turn that is not sharp, the two sides share one pair of vertices. The direction of the pair is the middle of the two sides, and it is longer than one, so the width stays the same. At a sharp turn each side has its own pair. Then the first side has a round end, or with `Miter` a triangle fills the gap on the outer side.

```fern
<<lines>>=
// The outside of a sharp turn. Miter lets the edges meet, up to a length of
// two times half the width, and it cuts the corner of a sharper turn.
pub enum Join { Miter, Round }

// The ends of a line.
pub enum Cap { Butt, RoundEnd }

// `vertices` has three words for each vertex, and `indices` three indexes of
// vertices for each triangle.
pub struct Lines { vertices: i32[], indices: i32[] }

pub function no_lines(): Lines {
  Lines { vertices: [], indices: [] }
}

// The words of a vertex, and the number of one time half the width.
const WORDS: i32 = 3;

const UNIT: f64 = 4096.0;

const EDGE: i32 = 127;

function pair(low: i32, high: i32): i32 {
  low & 65535 | high << 16
}

// A direction of the length 1 or more.
struct Way { x: f64, y: f64 }

// A point of the line and its distance from the start.
struct Stop { x: i32, y: i32, along: i32 }

// Adds the two vertices of `s` in the directions `a` and `b`, one for each
// edge.
function (own l: Lines) edges(s: Stop, a: Way, b: Way, tip: i32): Lines {
  let Lines { vertices, indices } = l;
  let at = pair(s.x, s.y);
  let out = vertices.append(at).append(a.word()).append(pair(s.along, EDGE | tip << 8));
  Lines { vertices: out.append(at).append(b.word()).append(pair(s.along, -EDGE & 255 | tip << 8)), indices: indices }
}

function (w: Way) word(): i32 {
  pair((w.x * UNIT).round() as i32, (w.y * UNIT).round() as i32)
}

function (l: Lines) count(): i32 {
  l.vertices.len() / WORDS
}

function (own l: Lines) triangle(a: i32, b: i32, c: i32): Lines {
  let Lines { vertices, indices } = l;
  Lines { vertices: vertices, indices: indices.append(a).append(b).append(c) }
}

// The two vertices on the sides of the point `s`.
function (own l: Lines) sides(s: Stop, w: Way): Lines {
  l.edges(s, w, Way { x: -w.x, y: -w.y }, 0)
}

// The two triangles from the pair of vertices `a` to the pair `b`.
function (own l: Lines) quad(a: i32, b: i32): Lines {
  l.triangle(a, a + 1, b).triangle(b, a + 1, b + 1)
}

// The least cosine of a turn that shares its vertices. Miter lets a point be
// at two times half the width, and Round at about 1.03 times.
const MITER: f64 = -0.5;

const SMOOTH: f64 = 0.88;

// Adds the vertices of the turn at `s` from the side with the direction `a`
// to the side with the direction `b`. The result also has the pair at the end
// of the first side, and the pair at the start of the second.
function (own l: Lines) turned(s: Stop, a: Way, b: Way, join: Join): (Lines, i32, i32) {
  let same = a.x * b.x + a.y * b.y;
  let least = match join {
    Miter => MITER,
    Round => SMOOTH,
  };
  let at = l.count();
  if same >= least {
    let k = 1.0 / (1.0 + same);
    return (l.sides(s, Way { x: (a.x + b.x) * k, y: (a.y + b.y) * k }), at, at);
  }
  let out = l.sides(s, a).sides(s, b);
  match join {
    Miter => (out.corner(s, at, a, b), at, at + 2),
    Round => (out.round_end(s, at, a, Way { x: -a.y, y: a.x }), at, at + 2),
  }
}

// The triangle on the outer side of a sharp turn. The vertices from `at` are
// the pair of the first side and the pair of the second side.
function (own l: Lines) corner(s: Stop, at: i32, a: Way, b: Way): Lines {
  let first = if a.x * b.y - a.y * b.x < 0.0 { at + 1 } else { at };
  let Lines { vertices, indices } = l;
  let middle = vertices.len() / WORDS;
  let out = vertices.append(pair(s.x, s.y)).append(0).append(pair(s.along, 0));
  Lines { vertices: out, indices: indices }.triangle(middle, first, first + 2)
}

// The round end of a line at the pair of vertices `at`. `w` is the direction
// to the edge, and `tip` goes away from the line.
function (own l: Lines) round_end(s: Stop, at: i32, w: Way, tip: Way): Lines {
  let next = l.count();
  l.edges(s, Way { x: tip.x + w.x, y: tip.y + w.y }, Way { x: tip.x - w.x, y: tip.y - w.y }, EDGE).quad(at, next)
}

function (own l: Lines) end(s: Stop, at: i32, w: Way, tip: Way, cap: Cap): Lines {
  match cap {
    Butt => l,
    RoundEnd => l.round_end(s, at, w, tip),
  }
}

// The points from `from` to `to` that are not at the place of the point before
// them, as pairs of an x and a y.
function apart(points: [i32], from: i32, to: i32, closed: bool): i32[] {
  let out: i32[] = [];
  for i in from..to {
    let (x, y) = (points[2 * i], points[2 * i + 1]);
    let n = out.len();
    if n == 0 || out[n - 2] != x || out[n - 1] != y {
      out = out.append(x).append(y);
    }
  }
  let n = out.len();
  // The side that closes a ring goes back to its first point.
  if closed && n > 2 && (out[0] != out[n - 2] || out[1] != out[n - 1]) { out.append(out[0]).append(out[1]) } else { out }
}

// The direction to the edge of the side from the point `i` to the next one,
// and the length of the side.
function way(p: [i32], i: i32): (Way, f64) {
  let (x, y) = ((p[2 * i + 2] - p[2 * i]) as f64, (p[2 * i + 3] - p[2 * i + 1]) as f64);
  let size = (x * x + y * y).sqrt();
  (Way { x: y / size, y: -x / size }, size)
}

// Adds the triangles of the line through the points from `from` to `to`, and
// gives the result. A closed line goes back to its first point and has no cap.
pub function stroke(own out: Lines, points: [i32], from: i32, to: i32, closed: bool, join: Join, cap: Cap): Lines {
  let p = apart(points, from, to, closed);
  let last = p.len() / 2 - 1;
  if last < 1 {
    return out;
  }
  let (w, size) = way(p, 0);
  let s = Stop { x: p[0], y: p[1], along: 0 };
  let start = out.count();
  if closed {
    let (o, _, next) = out.turned(s, way(p, last - 1).0, w, join);
    out = o;
    start = next;
  } else {
    out = out.sides(s, w).end(s, start, w, Way { x: w.y, y: -w.x }, cap);
  }
  let along = size;
  for i in 1..last {
    let (next, length) = way(p, i);
    let (o, a, b) = out.turned(Stop { x: p[2 * i], y: p[2 * i + 1], along: along.min(32767.0) as i32 }, w, next, join);
    out = o.quad(start, a);
    start = b;
    w = next;
    along += length;
  }
  finished(out, Stop { x: p[2 * last], y: p[2 * last + 1], along: along.min(32767.0) as i32 }, start, w, if closed { Some(way(p, 0).0) } else { None }, join, cap)
}

// The last side of a line, from the pair `start` to `s`. `first` is the
// direction of the first side of a closed line.
function finished(own out: Lines, s: Stop, start: i32, w: Way, first: Option[Way], join: Join, cap: Cap): Lines {
  if let Some(next) = first {
    let (o, a, _) = out.turned(s, w, next, join);
    return o.quad(start, a);
  }
  let at = out.count();
  out.sides(s, w).quad(start, at).end(s, at, w, Way { x: -w.y, y: w.x }, cap)
}
```

### `blocks`

Each wall has vertices of its own, because two walls at a corner face different directions. A wall of a hole faces into the hole, because the points of a hole go the other way round.

```fern
<<blocks>>=
// `vertices` has two words for each vertex, and `indices` three indexes of vertices for
// each triangle.
pub struct Blocks { vertices: i32[], indices: i32[] }

pub function no_blocks(): Blocks {
  Blocks { vertices: [], indices: [] }
}

// Adds the walls and the roofs of polygons, from the height `low` to the height `high`.
// `triangles` has the triangles of `fill` for the same polygons with the base `base`.
pub function raise(own out: Blocks, points: [i32], starts: [i32], triangles: [i32], base: i32, low: i32, high: i32): Blocks {
  let Blocks { vertices, indices } = out;
  let roof = vertices.len() / 2 - base;
  for i in 0..points.len() / 2 {
    vertices = vertices.append(pair(points[2 * i], points[2 * i + 1])).append(high & 65535);
  }
  for t in triangles {
    indices = indices.append(t + roof);
  }
  for k in 0..starts.len() {
    let end = end_of(points, starts, k);
    let a = end - 1;
    for b in starts[k]..end {
      let (w, length) = way([points[2 * a], points[2 * a + 1], points[2 * b], points[2 * b + 1]], 0);
      if length > 0.0 {
        let face = pair(0, (w.x * 127.0).round() as i32 & 255 | ((w.y * 127.0).round() as i32 & 255) << 8);
        let at = vertices.len() / 2;
        for p in [a, b] {
          let place = pair(points[2 * p], points[2 * p + 1]);
          vertices = vertices.append(place).append(low & 65535 | face).append(place).append(high & 65535 | face);
        }
        indices = indices.append(at).append(at + 1).append(at + 3).append(at).append(at + 3).append(at + 2);
      }
      a = b;
    }
  }
  Blocks { vertices: vertices, indices: indices }
}
```

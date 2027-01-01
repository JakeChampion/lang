# Mapbox Vector Tiles

This module reads the shapes and the attributes of a vector tile of a map.

## Model

A vector tile is a square part of a map with no pixels. It has layers, such as the water, the roads and the names. A layer has features, and a feature is a set of points, of lines or of polygons with attributes. The program draws the shapes in the style that it wants.

A tile is a message of Protocol Buffers. The coordinates are whole numbers in the grid of the layer. They go from 0 at the top left corner to `extent` at the bottom right corner. A shape can go out of the square a small distance.

A layer keeps each different key and each different value one time. The `tags` of a feature are pairs of indexes: a key, then its value. `Layer.value` finds the value of a key.

## Contracts

`points` has the x and the y of each point, in turn. `starts` has the index of the first point of each line, or of each ring of a polygon. A feature of points has no `starts`. A ring does not have its first point again at its end. A line from the last point to the first point closes the ring.

A ring with a positive `ring_area` is the outside of a polygon. The rings after it with a negative area are its holes. The next positive ring starts a new polygon.

`decode` gives `Damaged` for data that is not a tile. A key or a value that a feature names and that the layer does not have is not an error: `Layer.value` gives `None`. A feature with a shape that is not known has no points. Each coordinate is from -536,870,912 up to 536,870,912, and data with a point out of this range is `Damaged`.

`decode_some` reads only the layers that the caller wants, and it goes past the others in constant time.

## Complexity

The time and the memory are linear in the size of the tile.

## Executable example

```fern test name=std-mvt-example
import "std/array";
import "std/mvt";
import "std/option";
import "std/result";

function main(): i32 {
  // One layer `a` with one line from (2, 3) to (5, 3).
  let feature = [24u8, 2u8, 34u8, 6u8, 9u8, 4u8, 6u8, 10u8, 6u8, 0u8];
  let layer = [120u8, 2u8, 10u8, 1u8, 97u8, 18u8, 10u8].concat(feature);
  let tile = [26u8, layer.len() as u8].concat(layer);
  let layers = mvt.decode(tile).unwrap_or([]);
  if (layers.len() != 1 || layers[0].name != "a" || layers[0].extent != 4096) { return 1; }
  let f = layers[0].features[0];
  if (f.points != [2, 3, 5, 3] || f.starts != [0]) { return 2; }
  if (layers[0].value(f, "class").is_some()) { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<errors>>

<<tiles>>

<<numbers>>

<<geometry>>

<<features>>

<<values>>

<<layers>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the layers of a Mapbox Vector Tile.
import "core/cmp";
import "core/error";
import "std/array";
import "std/i32";
import "std/i64";
import "std/option";
import "std/protobuf";
import "std/utf8";
```

### `errors`

```fern
<<errors>>=
// Why a tile has no layers.
pub enum MvtError { Damaged }

pub function (e: MvtError) message(): string {
  match e {
    Damaged => "mvt: the data is not a vector tile, or it has damage",
  }
}

pub function (e: MvtError) to_string(): string {
  e.message()
}

impl error.Error for MvtError {}

impl cmp.Display for MvtError {}
```

### `tiles`

```fern
<<tiles>>=
pub enum Shape { UnknownShape, Points, Lines, Polygons }

pub enum Value { Text(string), Real(f64), Whole(i64), Flag(bool) }

// `points` has the x and the y of each point, in turn. `starts` has the index
// of the first point of each line or ring. `tags` has pairs of an index of a
// key and an index of a value. `id` is 0 when the feature has none.
pub struct Feature { id: i64, shape: Shape, tags: i32[], points: i32[], starts: i32[] }

// `extent` is the width and the height of the tile in the units of the
// points.
pub struct Layer { name: string, version: i32, extent: i32, keys: string[], values: Value[], features: Feature[] }

// The value of the key `key` of the feature `f` of this layer.
pub function (l: Layer) value(f: Feature, key: string): Option[Value] {
  for k in 0..f.tags.len() / 2 {
    let at = f.tags[2 * k];
    let v = f.tags[2 * k + 1];
    if at < l.keys.len() && v < l.values.len() && l.keys[at] == key {
      return Some(l.values[v]);
    }
  }
  None
}

// The value of the key `key` when it is a text, or an empty text.
pub function (l: Layer) text(f: Feature, key: string): string {
  match l.value(f, key) {
    Some(Text(s)) => s,
    Some(_) | None => "",
  }
}

// The number of the lines or the rings of the feature.
pub function (f: Feature) parts(): i32 {
  f.starts.len()
}

// The index of the first point of the line or ring `k`, and the index after
// its last point.
pub function (f: Feature) part(k: i32): (i32, i32) {
  (f.starts[k], if k + 1 < f.starts.len() { f.starts[k + 1] } else { f.points.len() / 2 })
}

// Two times the area of the ring `k`. It is positive for the outside of a
// polygon and negative for a hole.
pub function (f: Feature) ring_area(k: i32): i64 {
  let (from, to) = f.part(k);
  let sum = 0i64;
  for i in from..to {
    let j = if i + 1 < to { i + 1 } else { from };
    sum += f.points[2 * i] as i64 * (f.points[2 * j + 1] as i64) - f.points[2 * j] as i64 * (f.points[2 * i + 1] as i64);
  }
  sum
}
```

### `numbers`

Most numbers of a tile have one or two bytes, so these two come first. An index of -1 tells that the data has damage, and each reader gives it on.

```fern
<<numbers>>=
// The number at `at` with 7 bits in each byte, and the index after it.
@inline
function varint(data: [u8], at: i32, end: i32): (i64, i32) {
  if at >= 0 && at < end && data[at] < 128u8 {
    return (data[at] as i64, at + 1);
  }
  long_varint(data, at, end)
}

function long_varint(data: [u8], at: i32, end: i32): (i64, i32) {
  let out = 0i64;
  let shift = 0;
  let k = at;
  while k >= 0 && k < end && shift < 63 {
    let b = data[k] as i64;
    out |= (b & 127i64) << shift;
    k += 1;
    if b < 128i64 {
      return (out, k);
    }
    shift += 7;
  }
  // The tenth byte has only the highest of the 64 bits.
  if k >= 0 && k < end && data[k] < 2u8 {
    return (out | data[k] as i64 << 63, k + 1);
  }
  (0i64, -1)
}

function unzigzag(n: i64): i32 {
  let v = n as i32;
  v >> 1 & 2147483647 ^ -(v & 1)
}

// The index after the value of the wire type `wire` at `at`.
function past(data: [u8], at: i32, end: i32, wire: i32): i32 {
  if at < 0 {
    return -1;
  }
  match wire {
    0 => varint(data, at, end).1,
    1 => within(at + 8, end),
    2 => block(data, at, end).1,
    5 => within(at + 4, end),
    _ => -1,
  }
}

function within(at: i32, end: i32): i32 {
  if at <= end { at } else { -1 }
}

// The two ends of the bytes with their length at `at`. The second one is -1
// when the data does not have them all.
function block(data: [u8], at: i32, end: i32): (i32, i32) {
  let (len, from) = varint(data, at, end);
  if from < 0 || len < 0i64 || len > (end - from) as i64 { (0, -1) } else { (from, from + len as i32) }
}

function text_of(data: [u8], from: i32, to: i32): string {
  utf8.from_bytes_lossy(data[from:to])
}
```

### `geometry`

A shape is a list of commands. A command has its kind in three bits and a count in the others. A move and a line have one point for each count, as two distances from the point before it. The command that closes a ring has no point.

```fern
<<geometry>>=
const MOVE: i32 = 1;

const LINE: i32 = 2;

const CLOSE: i32 = 7;

// A coordinate is from -FAR up to FAR. `std/tessellate` can use all of them.
const FAR: i32 = 536870912;

// The points and the starts before the byte `at`. `x` and `y` are the last
// point, and `at` is -1 for damage.
struct Pen { at: i32, x: i32, y: i32, points: i32[], starts: i32[] }

// Goes over `count` points. With `apart`, each one starts a line. A count
// larger than the data ends at the end of the data.
function (own p: Pen) moved(data: [u8], end: i32, count: i64, apart: bool): Pen {
  let Pen { at, x, y, points, starts } = p;
  let left = count;
  while left > 0i64 && at >= 0 {
    let (dx, middle) = varint(data, at, end);
    let (dy, after) = varint(data, middle, end);
    at = after;
    if at >= 0 {
      x += unzigzag(dx);
      y += unzigzag(dy);
      if (x + FAR | y + FAR) >> 30 != 0 {
        at = -1;
      }
      if apart {
        starts = starts.append(points.len() / 2);
      }
      points = points.append(x).append(y);
    }
    left -= 1i64;
  }
  Pen { at: at, x: x, y: y, points: points, starts: starts }
}

// True for a kind of a command that can come next. A line without a move
// before it has no start.
function known(kind: i32, started: bool): bool {
  kind == MOVE || kind == CLOSE || kind == LINE && started
}

// The points and the starts of the commands between `from` and `end`, or
// None for damage. `single` is true for a shape of points.
function geometry(data: [u8], from: i32, end: i32, single: bool): Option[(i32[], i32[])] {
  let p = Pen { at: from, x: 0, y: 0, points: [], starts: [] };
  while p.at >= 0 && p.at < end {
    let (word, next) = varint(data, p.at, end);
    let kind = word as i32 & 7;
    p = Pen { ...p, at: if known(kind, single || p.starts.len() > 0) { next } else { -1 } };
    if kind != CLOSE {
      p = p.moved(data, end, word >> 3 & 536870911i64, kind == MOVE && !single);
    }
  }
  if p.at < 0 { None } else { Some((p.points, p.starts)) }
}
```

### `features`

```fern
<<features>>=
function shape_of(n: i64): Shape {
  match n as i32 {
    1 => Points,
    2 => Lines,
    3 => Polygons,
    _ => UnknownShape,
  }
}

// The indexes of the tags between `from` and `end`. An index that does not
// fit is the largest one, which no layer has.
function tags_of(data: [u8], from: i32, end: i32): Option[i32[]] {
  let out: i32[] = [];
  let at = from;
  while at < end {
    let (n, next) = varint(data, at, end);
    if next < 0 {
      return None;
    }
    at = next;
    out = out.append(if n < 0i64 || n > 2147483647i64 { 2147483647 } else { n as i32 });
  }
  Some(out)
}

// The shape with the kind `shape` and the commands between `from` and `end`.
function shaped(data: [u8], from: i32, end: i32, shape: Shape): Option[(i32[], i32[])] {
  match shape {
    UnknownShape => Some(([], [])),
    Points => geometry(data, from, end, true),
    Lines | Polygons => geometry(data, from, end, false),
  }
}

// The same feature with one block for its tags and one for its commands. An
// encoder can write each of the two in many blocks, or as numbers with the
// wire type 0.
function in_one_block(data: [u8], from: i32, end: i32): Option[u8[]] {
  let (rest, tags, commands) = ([] as u8[], [] as u8[], [] as u8[]);
  let at = from;
  while at < end {
    let start = at;
    let (key, value) = varint(data, at, end);
    let wire = key as i32 & 7;
    at = past(data, value, end, wire);
    if at < 0 {
      return None;
    }
    let (a, b) = if wire == 2 { block(data, value, end) } else { (value, at) };
    match key as i32 {
      16 | 18 => {
        tags = tags.concat(data[a:b]);
      },
      32 | 34 => {
        commands = commands.concat(data[a:b]);
      },
      _ => {
        rest = rest.concat(data[start:at]);
      }
    }
  }
  Some(rest.concat(protobuf.bytes_field(2, tags)).concat(protobuf.bytes_field(4, commands)))
}

// The feature between `from` and `end`. The kind of the shape can come after
// the commands, so the commands wait.
function feature(data: [u8], from: i32, end: i32): Option[Feature] {
  let id = 0i64;
  let shape = UnknownShape;
  let (tags, tags_end) = (0, 0);
  let (first, last) = (0, 0);
  // Not 0 when the tags or the commands are not one block.
  let more = 0;
  let at = from;
  while at < end {
    let (key, value) = varint(data, at, end);
    at = past(data, value, end, key as i32 & 7);
    if at < 0 {
      return None;
    }
    match key as i32 {
      8 => {
        id = varint(data, value, end).0;
      },
      18 => {
        more |= tags_end;
        let (a, b) = block(data, value, end);
        tags = a;
        tags_end = b;
      },
      24 => {
        shape = shape_of(varint(data, value, end).0);
      },
      34 => {
        more |= last;
        let (a, b) = block(data, value, end);
        first = a;
        last = b;
      },
      16 | 32 => {
        more = 1;
      },
      _ => {}
    }
  }
  if more != 0 {
    let one = in_one_block(data, from, end)?;
    return feature(one, 0, one.len());
  }
  let (points, starts) = shaped(data, first, last, shape)?;
  Some(Feature { id: id, shape: shape, tags: tags_of(data, tags, tags_end)?, points: points, starts: starts })
}
```

### `values`

```fern
<<values>>=
// The bits of `size` bytes at `at`, the lowest byte first.
function bits(data: [u8], at: i32, size: i32): i64 {
  let n = 0i64;
  for k in 0..size {
    n |= data[at + k] as i64 << 8 * k;
  }
  n
}

// The value between `from` and `end`. A value with no known part is an empty
// text.
function value_of(data: [u8], from: i32, end: i32): Option[Value] {
  let out = Text("");
  let at = from;
  while at < end {
    let (key, value) = varint(data, at, end);
    at = past(data, value, end, key as i32 & 7);
    if at < 0 {
      return None;
    }
    match key as i32 {
      10 => {
        let (a, b) = block(data, value, end);
        out = Text(text_of(data, a, b));
      },
      21 => {
        out = Real(f32_from_bits(bits(data, value, 4) as i32) as f64);
      },
      25 => {
        out = Real(f64_from_bits(bits(data, value, 8)));
      },
      32 | 40 => {
        out = Whole(varint(data, value, end).0);
      },
      48 => {
        let n = varint(data, value, end).0;
        out = Whole(n >> 1 & 9223372036854775807i64 ^ -(n & 1i64));
      },
      56 => {
        out = Flag(varint(data, value, end).0 != 0i64);
      },
      _ => {}
    }
  }
  Some(out)
}
```

### `layers`

```fern
<<layers>>=
// The name of the layer between `from` and `end`.
function name_of(data: [u8], from: i32, end: i32): Option[string] {
  let out = "";
  let at = from;
  while at < end {
    let (key, value) = varint(data, at, end);
    at = past(data, value, end, key as i32 & 7);
    if at < 0 {
      return None;
    }
    if key == 10i64 {
      let (a, b) = block(data, value, end);
      out = text_of(data, a, b);
      break;
    }
  }
  Some(out)
}

function positive(n: i32): Option[i32] {
  if n > 0 { Some(n) } else { None }
}

// fern-lint: allow cyclomatic-complexity
function layer(data: [u8], from: i32, end: i32, name: string): Option[Layer] {
  let version = 1;
  let extent = 4096;
  let keys: string[] = [];
  let values: Value[] = [];
  let features: Feature[] = [];
  let at = from;
  while at < end {
    let (key, value) = varint(data, at, end);
    at = past(data, value, end, key as i32 & 7);
    if at < 0 {
      return None;
    }
    match key as i32 {
      18 => {
        let (a, b) = block(data, value, end);
        features = features.append(feature(data, a, b)?);
      },
      26 => {
        let (a, b) = block(data, value, end);
        keys = keys.append(text_of(data, a, b));
      },
      34 => {
        let (a, b) = block(data, value, end);
        values = values.append(value_of(data, a, b)?);
      },
      40 => {
        extent = positive(varint(data, value, end).0 as i32)?;
      },
      120 => {
        version = varint(data, value, end).0 as i32;
      },
      _ => {}
    }
  }
  Some(Layer { name: name, version: version, extent: extent, keys: keys, values: values, features: features })
}

function layers_of(data: [u8], wanted: (string) => bool): Option[Layer[]] {
  let out: Layer[] = [];
  let at = 0;
  while at < data.len() {
    let (key, value) = varint(data, at, data.len());
    at = past(data, value, data.len(), key as i32 & 7);
    if at < 0 {
      return None;
    }
    if key == 26i64 {
      let (a, b) = block(data, value, data.len());
      let name = name_of(data, a, b)?;
      if wanted(name) {
        out = out.append(layer(data, a, b, name)?);
      }
    }
  }
  Some(out)
}

// The layers of a tile, which is not compressed.
pub function decode(data: [u8]): Result[Layer[], MvtError] {
  decode_some(data, (name: string): bool => true)
}

// The layers whose name `wanted` accepts.
pub function decode_some(data: [u8], wanted: (string) => bool): Result[Layer[], MvtError] {
  layers_of(data, wanted).ok_or(Damaged)
}
```

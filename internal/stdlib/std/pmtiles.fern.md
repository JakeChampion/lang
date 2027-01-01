# PMTiles archives

This module reads the tiles of a map from one PMTiles file of version 3. It also writes the parts of such a file that are not tiles.

## Model

A map in tiles has 4 to the power z squares at the zoom level z. A PMTiles file has the tiles of many levels, one after the other, and directories that tell where each tile is. A program reads only the bytes that it needs. Thus the file can be on a disk, or on an HTTP server that answers range requests.

Each tile has one number, its id. The ids go through all the tiles of level 0, then of level 1, and so on. In one level, they follow a Hilbert curve, so tiles that are near on the map are near in the file.

The header has 127 bytes, and the root directory is in the first 16,384 bytes of the file. An entry of a directory gives the offset and the length of a tile. It can also be for a run of equal tiles, or point to a leaf directory with more entries.

`open` takes a function that reads a part of the file, and so does `Archive.tile`. `Archive.tile` gives the bytes of one tile, and `None` when the archive does not have it. It also gives the archive back, with the directories that it read. An archive holds no function, so an app can keep it in a `Cell`.

`Archive.find` gives the place of a tile in the archive and does not read the tile. Thus a program can copy the tiles of one region out of a large archive on a server. `head` gives the bytes that a new archive has before its tiles. The tiles follow it, as they were in the old archive.

## Contracts

`head` takes the tiles as a `Directory`, in which the ids go up. It makes runs and leaf directories only from that directory: the caller joins equal tiles. It puts the directories and the metadata in the gzip format, and does not use the spans of the header that it gets.

A tile is not compressed when `Archive.tile` gives it. The archive keeps the last leaf directories, so tiles that are near need one read each. It keeps no tile.

`DIRECTORY_LIMIT` is the most bytes of a directory, and the caller of `open` gives the most bytes of a tile. Larger data gives `TooLarge`. When the length in the file is too large for the limit, the error comes before the read.

A file with damage gives an error and no wrong read: each span that goes to the read function has an offset and a length that are not negative. A span can be after the end of the file, and the read function must then give fewer bytes, or an error.

## Complexity

A tile needs at most four levels of directories, and most archives have two. The search in a directory is binary.

## Executable example

```fern test name=std-pmtiles-example
import "std/pmtiles";

function main(): i32 {
  // The four tiles of level 1 have the ids 1 to 4.
  if (pmtiles.tile_id(0, 0, 0) != 0i64) { return 1; }
  if (pmtiles.tile_id(1, 1, 0) != 4i64) { return 2; }
  if (pmtiles.tile_id(1, 5, 0) != -1i64) { return 3; }
  let (z, x, y) = pmtiles.tile_of(3i64);
  if (z != 1 || x != 1 || y != 1) { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<errors>>

<<ids>>

<<header>>

<<directories>>

<<archives>>

<<new archives>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the tiles of a map from a PMTiles archive.
import "core/cmp";
import "core/error";
import "std/array";
import "std/brotli";
import "std/deflate";
import "std/f64";
import "std/i32";
import "std/i64";
import "std/option";
import "std/result";
import "std/zstd";
```

### `errors`

```fern
<<errors>>=
// Why an archive gives no tile. ReadIo has the error of the read function.
pub enum TileError { NotAnArchive, OldVersion(i32), Damaged, UnknownCompression, TooLarge, ReadIo(IoError) }

pub function (e: TileError) message(): string {
  match e {
    NotAnArchive => "pmtiles: the file is not a PMTiles archive",
    OldVersion(n) => f"pmtiles: the archive has the version {n}, and this module reads the version 3",
    Damaged => "pmtiles: the archive has damage",
    UnknownCompression => "pmtiles: the compression is not known",
    TooLarge => "pmtiles: a part is larger than the limit",
    ReadIo(io) => "pmtiles: " + io.message(),
  }
}

pub function (e: TileError) to_string(): string {
  e.message()
}

impl error.Error for TileError {}

impl cmp.Display for TileError {}
```

### `ids`

The curve goes from the square to its four quarters. Each step takes one bit of `x` and one bit of `y`, and turns the quarter. Thus the end of one quarter touches the start of the next one.

```fern
<<ids>>=
// The largest zoom level. An id of a deeper level does not fit in 63 bits.
pub const MAX_ZOOM: i32 = 30;

// The number of the tiles of all levels before `z`.
function before(z: i32): i64 {
  ((1i64 << 2 * z) - 1i64) / 3i64
}

// The id of the tile in the column `x` and the row `y` of the level `z`, or
// -1 when the level does not have that tile.
pub function tile_id(z: i32, x: i32, y: i32): i64 {
  if z < 0 || z > MAX_ZOOM || x < 0 || y < 0 || x >> z != 0 || y >> z != 0 {
    return -1i64;
  }
  let id = before(z);
  let (a, b) = (x, y);
  for k in 0..z {
    let bit = z - 1 - k;
    let s = 1 << bit;
    let right = a >> bit & 1;
    let below = b >> bit & 1;
    id += (3 * right ^ below) as i64 << 2 * bit;
    let (p, q) = turned(s, a & s - 1, b & s - 1, right, below);
    a = p;
    b = q;
  }
  id
}

// The place in a quarter of the side `s` after its turn.
function turned(s: i32, x: i32, y: i32, right: i32, below: i32): (i32, i32) {
  if below == 1 {
    return (x, y);
  }
  if right == 1 { (s - 1 - y, s - 1 - x) } else { (y, x) }
}

// The level, the column and the row of the tile with the id `id`, which is
// not negative.
pub function tile_of(id: i64): (i32, i32, i32) {
  let z = 0;
  while z < MAX_ZOOM && before(z + 1) <= id {
    z += 1;
  }
  let rest = id - before(z);
  let (x, y) = (0, 0);
  for bit in 0..z {
    let quarter = (rest >> 2 * bit & 3i64) as i32;
    let right = quarter >> 1;
    let below = (quarter ^ right) & 1;
    let s = 1 << bit;
    let (p, q) = turned(s, x, y, right, below);
    x = p + right * s;
    y = q + below * s;
  }
  (z, x, y)
}
```

### `header`

```fern
<<header>>=
// A part of the file.
pub struct Span { offset: i64, len: i64 }

pub enum Compression { UnknownKind, Plain, Gzip, Brotli, Zstd }

// What a tile is. Mvt is a Mapbox Vector Tile (`std/mvt`).
pub enum TileKind { OtherTile, Mvt, Png, Jpeg, Webp, Avif }

// The bounds and the centre are in degrees.
pub struct Header {
  root: Span,
  metadata: Span,
  leaves: Span,
  tiles: Span,
  directories: Compression,
  contents: Compression,
  kind: TileKind,
  min_zoom: i32,
  max_zoom: i32,
  west: f64,
  south: f64,
  east: f64,
  north: f64,
  center_zoom: i32,
  center_longitude: f64,
  center_latitude: f64,
}

pub const HEADER_LEN: i32 = 127;

function low_first(data: [u8], at: i32, size: i32): i64 {
  let n = 0i64;
  for k in 0..size {
    n |= data[at + k] as i64 << 8 * k;
  }
  n
}

function span(data: [u8], at: i32): Span {
  Span { offset: low_first(data, at, 8), len: low_first(data, at + 8, 8) }
}

// A span whose end fits in 62 bits.
function sound(s: Span): bool {
  let most = 1i64 << 61;
  s.offset >= 0i64 && s.offset < most && s.len >= 0i64 && s.len < most
}

function compression(b: u8): Compression {
  match b {
    1u8 => Plain,
    2u8 => Gzip,
    3u8 => Brotli,
    4u8 => Zstd,
    _ => UnknownKind,
  }
}

function tile_kind(b: u8): TileKind {
  match b {
    1u8 => Mvt,
    2u8 => Png,
    3u8 => Jpeg,
    4u8 => Webp,
    5u8 => Avif,
    _ => OtherTile,
  }
}

function degrees(data: [u8], at: i32): f64 {
  (low_first(data, at, 4) as i32) as f64 / 10000000.0
}

function has_magic(data: [u8]): bool {
  let magic = "PMTiles".bytes();
  for i in 0..magic.len() {
    if i >= data.len() || data[i] != magic[i] {
      return false;
    }
  }
  true
}

// The header in the first bytes of an archive.
pub function header(data: [u8]): Result[Header, TileError] {
  if !has_magic(data) {
    return Err(NotAnArchive);
  }
  if data.len() > 7 && data[7] != 3u8 {
    return Err(OldVersion(data[7] as i32));
  }
  if data.len() < HEADER_LEN {
    return Err(Damaged);
  }
  let h = Header {
    root: span(data, 8),
    metadata: span(data, 24),
    leaves: span(data, 40),
    tiles: span(data, 56),
    directories: compression(data[97]),
    contents: compression(data[98]),
    kind: tile_kind(data[99]),
    min_zoom: data[100] as i32,
    max_zoom: data[101] as i32,
    west: degrees(data, 102),
    south: degrees(data, 106),
    east: degrees(data, 110),
    north: degrees(data, 114),
    center_zoom: data[118] as i32,
    center_longitude: degrees(data, 119),
    center_latitude: degrees(data, 123),
  };
  if sound(h.root) && sound(h.metadata) && sound(h.leaves) && sound(h.tiles) { Ok(h) } else { Err(Damaged) }
}
```

### `directories`

A directory has the number of its entries, and then four columns of numbers: the ids, the runs, the lengths and the offsets. Each number has 7 bits in a byte, the lowest first. An id is the distance from the id before it. The offset 0 tells that the data follows the data of the entry before it, and a different offset is one too large.

```fern
<<directories>>=
// The most bytes of a directory that is not compressed.
pub const DIRECTORY_LIMIT: i32 = 16777216;

// Entry `k` is for `runs[k]` tiles from the id `ids[k]`. The run 0 tells that
// the entry is for a leaf directory.
pub struct Directory { ids: i64[], runs: i32[], lens: i32[], offsets: i64[] }

// What a directory has for an id. The offset of a tile is from the start of
// the tiles, and that of a leaf is from the start of the leaves.
pub enum Entry { NoEntry, TileAt(Span), LeafAt(Span) }

function from_gzip(data: u8[], most: i32): Result[u8[], TileError] {
  match deflate.gunzip(data, most) {
    Ok(out) => Ok(out),
    Err(deflate.OutputLimit) => Err(TooLarge),
    Err(_) => Err(Damaged),
  }
}

function from_brotli(data: u8[], most: i32): Result[u8[], TileError] {
  match brotli.decompress(data, most) {
    Ok(out) => Ok(out),
    Err(brotli.TooLarge) => Err(TooLarge),
    Err(_) => Err(Damaged),
  }
}

function from_zstd(data: u8[], most: i32): Result[u8[], TileError] {
  match zstd.decompress(data, most) {
    Ok(out) => Ok(out),
    Err(zstd.TooLarge) => Err(TooLarge),
    Err(_) => Err(Damaged),
  }
}

// The data `data` without its compression, `most` bytes at most.
function plain(data: u8[], c: Compression, most: i32): Result[u8[], TileError] {
  match c {
    Plain => if data.len() > most { Err(TooLarge) } else { Ok(data) },
    Gzip => from_gzip(data, most),
    Brotli => from_brotli(data, most),
    Zstd => from_zstd(data, most),
    UnknownKind => Err(UnknownCompression),
  }
}

// The numbers of a directory. `at` is -1 after a read of a number that is
// not there.
struct Numbers { data: u8[], at: Cell[i32] }

function (n: Numbers) next(): i64 {
  let at = n.at.get();
  let out = 0i64;
  let shift = 0;
  while at >= 0 && at < n.data.len() && shift < 63 {
    let b = n.data[at] as i64;
    out |= (b & 127i64) << shift;
    at += 1;
    if b < 128i64 {
      n.at.set(at);
      return out;
    }
    shift += 7;
  }
  n.at.set(-1);
  0i64
}

// Damage, when `good` is false.
function (n: Numbers) check(good: bool): () {
  if !good {
    n.at.set(-1);
  }
}

// The column of `count` numbers of 32 bits.
function (n: Numbers) column(count: i32): i32[] {
  let out: i32[] = [];
  for _ in 0..count {
    let v = n.next();
    n.check(v >= 0i64 && v <= 2147483647i64);
    out = out.append(v as i32);
  }
  out
}

// The column of the ids. Each one is larger than the one before it.
function (n: Numbers) ids(count: i32): i64[] {
  let out: i64[] = [];
  let id = 0i64;
  for k in 0..count {
    let step = n.next();
    id += step;
    n.check(id >= 0i64 && (step > 0i64 || k == 0));
    out = out.append(id);
  }
  out
}

// The column of the offsets of parts with the lengths `lens`.
function (n: Numbers) offsets(lens: [i32]): i64[] {
  let out: i64[] = [];
  let end = 0i64;
  for k in 0..lens.len() {
    let v = n.next();
    let offset = if v == 0i64 { end } else { v - 1i64 };
    n.check((v > 0i64 || k > 0) && offset >= 0i64 && offset < 1i64 << 61);
    end = offset + lens[k] as i64;
    out = out.append(offset);
  }
  out
}

// The directory in the bytes `data`, which are not compressed.
pub function directory(data: u8[]): Result[Directory, TileError] {
  let n = Numbers { data: data, at: cell_new(0) };
  let many = n.next();
  // Each entry has four numbers of one byte or more.
  if n.at.get() < 0 || many < 0i64 || many > data.len() as i64 / 4i64 {
    return Err(Damaged);
  }
  let count = many as i32;
  let ids = n.ids(count);
  let runs = n.column(count);
  let lens = n.column(count);
  let offsets = n.offsets(lens);
  if n.at.get() < 0 { Err(Damaged) } else { Ok(Directory { ids: ids, runs: runs, lens: lens, offsets: offsets }) }
}

// The entry of `d` for the tile with the id `id`.
pub function (d: Directory) find(id: i64): Entry {
  // The entries before `low` start at `id` or before it.
  let (low, high) = (0, d.ids.len());
  while low < high {
    let mid = low + (high - low) / 2;
    if d.ids[mid] <= id {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  if low == 0 {
    return NoEntry;
  }
  let k = low - 1;
  let place = Span { offset: d.offsets[k], len: d.lens[k] as i64 };
  if d.runs[k] == 0 {
    return LeafAt(place);
  }
  if id - d.ids[k] < d.runs[k] as i64 { TileAt(place) } else { NoEntry }
}
```

### `archives`

```fern
<<archives>>=
// A leaf directory that the archive keeps. `offset` is from the start of the
// leaves.
struct Leaf { offset: i64, entries: Directory }

// `most` is the bytes of the largest tile. An archive is plain data, so an app
// can keep it in its state. The functions that read the file take `read`, which
// gives the bytes of the file at an offset.
pub struct Archive { header: Header, root: Directory, most: i32, kept: Leaf[] }

// The most leaf directories that an archive keeps.
const KEPT: i32 = 16;

// The levels of leaf directories below the root.
const LEVELS: i32 = 3;

// The most bytes in the file for data of `most` bytes. Compressed data that
// does not get smaller is a little larger.
function most_in_file(c: Compression, most: i32): i64 {
  let n = most as i64;
  match c {
    Plain => n,
    _ => (n + n / 64i64 + 1024i64).min(2147483647i64),
  }
}

// The bytes of the part `s` of the block `all`, which must have the whole
// part. A part with more than `most` bytes gives an error before the read.
function part(read: (i64, i32) => Result[u8[], IoError], all: Span, s: Span, most: i64): Result[u8[], TileError] {
  if s.offset + s.len > all.len {
    return Err(Damaged);
  }
  if s.len > most {
    return Err(TooLarge);
  }
  match read(all.offset + s.offset, s.len as i32) {
    Ok(data) => if data.len() as i64 == s.len { Ok(data) } else { Err(Damaged) },
    Err(e) => Err(ReadIo(e)),
  }
}

// The data of a part, `most` bytes at most without its compression.
function unpacked(read: (i64, i32) => Result[u8[], IoError], all: Span, s: Span, c: Compression, most: i32): Result[u8[], TileError] {
  plain(part(read, all, s, most_in_file(c, most))?, c, most)
}

// The archive that `read` gives. A tile has at most `most` bytes.
pub function open(read: (i64, i32) => Result[u8[], IoError], most: i32): Result[Archive, TileError] {
  let head = match read(0i64, HEADER_LEN) {
    Ok(data) => header(data)?,
    Err(e) => {
      return Err(ReadIo(e));
    },
  };
  let whole = Span { offset: 0i64, len: head.root.offset + head.root.len };
  let root = directory(unpacked(read, whole, head.root, head.directories, DIRECTORY_LIMIT)?)?;
  Ok(Archive { header: head, root: root, most: most, kept: [] })
}

// The leaf directory at `at`, and the archive that keeps it.
function (a: Archive) leaf(read: (i64, i32) => Result[u8[], IoError], at: Span): (Archive, Result[Directory, TileError]) {
  if let Some(l) = a.kept.find((l: Leaf): bool => l.offset == at.offset) {
    return (a, Ok(l.entries));
  }
  match leaf_of(read, a.header, at) {
    Ok(entries) => {
      let old = if a.kept.len() >= KEPT { a.kept.drop(1) } else { a.kept };
      (Archive { ...a, kept: old.append(Leaf { offset: at.offset, entries: entries }) }, Ok(entries))
    },
    Err(e) => (a, Err(e)),
  }
}

function leaf_of(read: (i64, i32) => Result[u8[], IoError], h: Header, at: Span): Result[Directory, TileError] {
  directory(unpacked(read, h.leaves, at, h.directories, DIRECTORY_LIMIT)?)
}

function (a: Archive) contents(read: (i64, i32) => Result[u8[], IoError], at: Span): Result[Option[u8[]], TileError] {
  Ok(Some(unpacked(read, a.header.tiles, at, a.header.contents, a.most)?))
}

// The place of the tile with the id `id`, from the start of the tiles, or None
// when the archive does not have it. The place is that of the data as it is in
// the file. The archive that comes back keeps the directories that this call
// read.
pub function (a: Archive) find(read: (i64, i32) => Result[u8[], IoError], id: i64): (Archive, Result[Option[Span], TileError]) {
  let entries = a.root;
  let now = a;
  for _level in 0..LEVELS + 1 {
    match entries.find(id) {
      NoEntry => {
        return (now, Ok(None));
      },
      TileAt(at) => {
        return (now, Ok(Some(at)));
      },
      LeafAt(at) => {
        let (next, found) = now.leaf(read, at);
        now = next;
        match found {
          Ok(d) => {
            entries = d;
          },
          Err(e) => {
            return (now, Err(e));
          }
        }
      }
    }
  }
  (now, Err(Damaged))
}

// The bytes of a tile without their compression, or None when the archive
// does not have the tile. The archive that comes back keeps the directories
// that this call read.
pub function (a: Archive) tile(read: (i64, i32) => Result[u8[], IoError], z: i32, x: i32, y: i32): (Archive, Result[Option[u8[]], TileError]) {
  let (now, found) = a.find(read, tile_id(z, x, y));
  match found {
    Ok(Some(at)) => {
      let data = now.contents(read, at);
      (now, data)
    },
    Ok(None()) => (now, Ok(None)),
    Err(e) => (now, Err(e)),
  }
}

// The JSON text about the archive, `most` bytes at most. It has the names of
// the layers and the text about the owner of the data that an app must show.
pub function (a: Archive) metadata(read: (i64, i32) => Result[u8[], IoError], most: i32): Result[u8[], TileError] {
  let whole = Span { offset: 0i64, len: a.header.metadata.offset + a.header.metadata.len };
  unpacked(read, whole, a.header.metadata, a.header.directories, most)
}
```

### `new archives`

A reader gets the header and the root directory with one read of 16,384 bytes, so the root must fit in them. When it does not, the entries go to leaf directories, and the root has one entry for each leaf.

```fern
<<new archives>>=
// The most bytes of the header and the root directory together.
const FRONT: i32 = 16384;

// The entries of the first leaves that `head` tries.
const LEAF_ENTRIES: i32 = 4096;

// Adds a number with 7 bits in a byte, the lowest first.
function with_number(own out: u8[], n: i64): u8[] {
  let rest = n;
  while rest >= 128i64 {
    out = out.append((rest & 127i64 | 128i64) as u8);
    rest >>= 7;
  }
  out.append(rest as u8)
}

// The bytes of the entries from `from` to `to`, with no compression.
function encoded(d: Directory, from: i32, to: i32): u8[] {
  let out = with_number([], (to - from) as i64);
  let last = 0i64;
  for k in from..to {
    out = with_number(out, d.ids[k] - last);
    last = d.ids[k];
  }
  for k in from..to {
    out = with_number(out, d.runs[k] as i64);
  }
  for k in from..to {
    out = with_number(out, d.lens[k] as i64);
  }
  let end = -1i64;
  for k in from..to {
    out = with_number(out, if d.offsets[k] == end { 0i64 } else { d.offsets[k] + 1i64 });
    end = d.offsets[k] + d.lens[k] as i64;
  }
  out
}

// The root directory and the leaf directories of the entries `d`.
function divided(d: Directory): (u8[], u8[]) {
  let count = d.ids.len();
  let root = deflate.gzip(encoded(d, 0, count));
  let leaves: u8[] = [];
  let size = LEAF_ENTRIES;
  while root.len() > FRONT - HEADER_LEN {
    let tops = Directory { ids: [], runs: [], lens: [], offsets: [] };
    leaves = [];
    for k in 0..(count + size - 1) / size {
      let leaf = deflate.gzip(encoded(d, k * size, ((k + 1) * size).min(count)));
      let Directory { ids, runs, lens, offsets } = tops;
      tops = Directory { ids: ids.append(d.ids[k * size]), runs: runs.append(0), lens: lens.append(leaf.len()), offsets: offsets.append(leaves.len() as i64) };
      leaves = leaves.concat(leaf);
    }
    root = deflate.gzip(encoded(tops, 0, tops.ids.len()));
    size *= 2;
  }
  (root, leaves)
}

// Adds the lowest `size` bytes of `n`, the lowest first.
function with_low_first(own out: u8[], n: i64, size: i32): u8[] {
  for k in 0..size {
    out = out.append((n >> 8 * k & 255i64) as u8);
  }
  out
}

// How many tiles the entries have, how many parts of data, and whether the
// data is in the order of the entries. The number of parts is 0, which tells
// that it is not known, when the data is not in that order.
function counted(d: Directory): (i64, i64, bool) {
  let (tiles, parts, end, clustered) = (0i64, 0i64, 0i64, true);
  for k in 0..d.ids.len() {
    tiles += d.runs[k] as i64;
    if d.offsets[k] >= end {
      parts += 1i64;
      clustered = clustered && d.offsets[k] == end;
      end = d.offsets[k] + d.lens[k] as i64;
    }
  }
  (tiles, if clustered { parts } else { 0i64 }, clustered)
}

function compression_code(c: Compression): u8 {
  match c {
    Plain => 1u8,
    Gzip => 2u8,
    Brotli => 3u8,
    Zstd => 4u8,
    UnknownKind => 0u8,
  }
}

function kind_code(k: TileKind): u8 {
  match k {
    Mvt => 1u8,
    Png => 2u8,
    Jpeg => 3u8,
    Webp => 4u8,
    Avif => 5u8,
    OtherTile => 0u8,
  }
}

// The bytes of a new archive before its tiles. `h` gives the kind, the
// compression and the bounds of the tiles. `tiles` has the entries of all
// tiles, with offsets from the start of the tiles, and no leaf. `metadata` is
// the JSON text about the archive, with no compression.
pub function head(h: Header, tiles: Directory, metadata: u8[]): u8[] {
  let (root, leaves) = divided(tiles);
  let about = deflate.gzip(metadata);
  let size = tiles.lens.len();
  let (addressed, parts, clustered) = counted(tiles);
  let data = 0i64;
  for k in 0..size {
    data = data.max(tiles.offsets[k] + tiles.lens[k] as i64);
  }
  let out = "PMTiles".bytes().append(3u8);
  let at = HEADER_LEN as i64;
  for len in [root.len() as i64, about.len() as i64, leaves.len() as i64, data] {
    out = with_low_first(with_low_first(out, at, 8), len, 8);
    at += len;
  }
  for n in [addressed, size as i64, parts] {
    out = with_low_first(out, n, 8);
  }
  out = out.append(if clustered { 1u8 } else { 0u8 }).append(compression_code(Gzip)).append(compression_code(h.contents)).append(kind_code(h.kind)).append(h.min_zoom as u8).append(h.max_zoom as u8);
  for d in [h.west, h.south, h.east, h.north] {
    out = with_low_first(out, (d * 10000000.0).round() as i64, 4);
  }
  out = out.append(h.center_zoom as u8);
  for d in [h.center_longitude, h.center_latitude] {
    out = with_low_first(out, (d * 10000000.0).round() as i64, 4);
  }
  out.concat(root).concat(about).concat(leaves)
}
```

# WOFF fonts

This module gives the OpenType font of a WOFF file or a WOFF2 file. A web page and an EPUB book use these two formats for their fonts. `std/truetype` reads the font that this module gives.

## Model

A WOFF file is an OpenType font in a container. It has a header, a directory and the tables of the font. Each table is in the file as it is in the font, or in the zlib form.

A WOFF2 file has a header, a directory and one Brotli stream with the data of all the tables. A table can have a transform, which makes the Brotli stream smaller. The `glyf` table and the `loca` table have a transform together: the parts of each glyph are in seven streams, and the `loca` table has no bytes. The `hmtx` table has a transform that removes each left side bearing that is equal to the least x of its glyph.

`decode(bytes)` reads the two formats and gives the bytes of the font. `is_woff(bytes)` tells if the bytes start as one of the two formats. `decode_with_limit(bytes, limit)` gives a different limit for the length of the font.

The directory of the font is in the order of the tags, as the OpenType format tells. The tables of the font are in the order of the file. Each table starts at a multiple of 4 bytes.

The module makes the `glyf` table, the `loca` table and the `hmtx` table again from their transforms. A glyph in the new `glyf` table has the same contours, points, instructions and components as the glyph of the initial font. The bytes of the glyph can be different, because a glyph has more than one correct form.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array or loop without an end.
- The font has `limit` bytes at most, and `LIMIT` is 64 MiB. A larger font is an error. The module finds this from the directory, before it decompresses a table, for each table with no transform.
- The module calculates the checksum of each table and the checksum of the font in the `head` table. It does not use the checksums of the file.
- A `WoffError` has a reason and an offset. The offset is in the file. For an error in the data of a WOFF2 table, the offset is in the decompressed font data.
- A file with two tables of the same tag is an error. A file with more than 4096 tables is an error.
- The length in the header must be the length of the file.
- A `head` table of less than 12 bytes is an error. A font with no `head` table is not an error.
- A WOFF2 file of a font collection is an error.
- A transform number that the WOFF2 format does not have is an error. A `glyf` table and a `loca` table with different transforms are an error.
- A composite glyph with no bounding box is an error, as is a glyph with no outline that has one.
- The module does not read the metadata block or the private data block.
- The module does not validate the tables of the font. `std/truetype` does that when it reads them.

## Executable example

```fern test name=std-woff-example
import "std/result";
import "std/woff";

function main(): i32 {
  // A WOFF file with one table: the header, the directory and the 4 bytes
  // of the `name` table.
  let file: u8[] = [
    0x77, 0x4f, 0x46, 0x46, 0, 1, 0, 0, 0, 0, 0, 68, 0, 1, 0, 0, 0, 0, 0, 32, 0, 1, 0, 0,
    0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
    0x6e, 0x61, 0x6d, 0x65, 0, 0, 0, 64, 0, 0, 0, 4, 0, 0, 0, 4, 0, 0, 0, 0,
    0x61, 0x62, 0x63, 0x64,
  ];
  if (!woff.is_woff(file)) {
    return 1;
  }
  let Ok(font) = woff.decode(file) else {
    return 2;
  };
  // The font has a header of 12 bytes, one record of 16 bytes and the table.
  if (font.len() != 32 || font[12] != 0x6eu8 || font[28] != 0x61u8) {
    return 3;
  }
  // A limit of 31 bytes refuses the font.
  if let Ok(_) = woff.decode_with_limit(file, 31) {
    return 4;
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<pub struct WoffError>>

<<bytes>>

<<the font file>>

<<WOFF>>

<<the WOFF2 directory>>

<<glyph streams>>

<<one glyph>>

<<the points of a glyph>>

<<the glyph tables>>

<<WOFF2>>

<<pub function decode>>
```

### Module introduction

```fern
<<module introduction>>=
// This module gives the OpenType font of a WOFF or a WOFF2 file.
import "core/cmp";
import "core/error";
import "std/brotli";
import "std/deflate";
```

### Errors

An error has the offset of the bytes that are not correct, and the reason.

```fern
<<pub struct WoffError>>=
pub struct WoffError { offset: i32, reason: string }

impl error.Error for WoffError {}

impl cmp.Display for WoffError {}

pub function (e: WoffError) message(): string {
  return "woff: " + e.reason + " at byte " + e.offset.to_string();
}

pub function (e: WoffError) to_string(): string {
  return e.message();
}

function bad(offset: i32, reason: string): WoffError {
  return WoffError { offset: offset, reason: reason };
}
```

### Bytes

The two formats have their numbers with the high byte first.

```fern
<<bytes>>=
// The most tables that a font can have here.
const TABLES: i32 = 4096;

const WOFF: u32 = 0x774f4646u32;

const WOFF2: u32 = 0x774f4632u32;

const COLLECTION: u32 = 0x74746366u32;

const GLYF: u32 = 0x676c7966u32;

const LOCA: u32 = 0x6c6f6361u32;

const HMTX: u32 = 0x686d7478u32;

const HHEA: u32 = 0x68686561u32;

const HEAD: u32 = 0x68656164u32;

@inline
function be16(b: [u8], p: i32): i32 {
  return b[p] as i32 << 8 | b[p + 1] as i32;
}

// The signed 16-bit value at `p`.
@inline
function signed16(b: [u8], p: i32): i32 {
  return (be16(b, p) ^ 0x8000) - 0x8000;
}

@inline
function be32(b: [u8], p: i32): u32 {
  return b[p] as u32 << 24 | b[p + 1] as u32 << 16 | b[p + 2] as u32 << 8 | b[p + 3] as u32;
}

// The 32-bit value at `p` as a size. A value of 2 GiB or more is an error.
function size_at(b: [u8], p: i32): Result[i32, WoffError] {
  let v = be32(b, p);
  if (v > 0x7fffffffu32) {
    return Err(bad(p, "a size is 2 GiB or more"));
  }
  return Ok(v as i32);
}

function put16(own out: u8[], v: i32): u8[] {
  return out.append((v >> 8) as u8).append(v as u8);
}

function put32(own out: u8[], v: u32): u8[] {
  return out.append((v >> 24) as u8).append((v >> 16) as u8).append((v >> 8) as u8).append(v as u8);
}

// `out` with the 32-bit value `v` at `p`.
function set32(own out: u8[], p: i32, v: u32): u8[] {
  return out.with(p, (v >> 24) as u8).with(p + 1, (v >> 16) as u8).with(p + 2, (v >> 8) as u8).with(p + 3, v as u8);
}

// `out` with the bytes `from` to `from + count` of `b`.
function copied(own out: u8[], b: [u8], from: i32, count: i32): u8[] {
  let to = from + count;
  let i = from;
  while (i < to) {
    out = out.append(b[i]);
    i += 1;
  }
  return out;
}

// `out` with zero bytes up to a length that 4 divides.
function padded(own out: u8[]): u8[] {
  while ((out.len() & 3) != 0) {
    out = out.append(0u8);
  }
  return out;
}

// The big-endian 64-bit value at `p`.
@inline
function be64(b: [u8], p: i32): u64 {
  return b[p] as u64 << 56u64 | b[p + 1] as u64 << 48u64 | b[p + 2] as u64 << 40u64 | b[p + 3] as u64 << 32u64 | b[p + 4] as u64 << 24u64 | b[p + 5] as u64 << 16u64 | b[p + 6] as u64 << 8u64 | b[p + 7] as u64;
}

// The sum of the 32-bit words of `b` from `from` to `to`. 4 divides the
// two offsets. It reads two words at a time.
function sum_of(b: [u8], from: i32, to: i32): u32 {
  let high = 0u64;
  let low = 0u64;
  let p = from;
  while (p >= 0 && p <= to - 8) {
    let v = be64(b, p);
    high += v >> 32u64;
    low += v;
    p += 8;
  }
  let sum = (high + low) as u32;
  if (p < to) {
    sum += be32(b, p);
  }
  return sum;
}
```

### The font file

The two formats give the same font file: a header, a directory in the order of the tags, and the tables. `started` makes the header and room for the directory. `recorded` writes the record of a table after the bytes of the table are in the font. `finished` writes the checksum of the font.

```fern
<<the font file>>=
// One table of the font. `at` and `size` are the place of its bytes: in
// the file for WOFF, and in the font data for WOFF2. `full` is its length in
// the font, and `form` is the number of its transform.
struct Table { tag: u32, at: i32, size: i32, full: i32, form: i32 }

// The index of the table with the tag `tag`, or -1.
function table_of(tables: Table[], tag: u32): i32 {
  for i in 0..tables.len() {
    if (tables[i].tag == tag) {
      return i;
    }
  }
  return -1;
}

// The place of each table in a directory that is in the order of the tags,
// or an empty list when two tables have the same tag.
function ranks(tables: Table[]): i32[] {
  let out = __alloc_i32(tables.len());
  for i in 0..tables.len() {
    let below = 0;
    for j in 0..tables.len() {
      if (tables[j].tag < tables[i].tag) {
        below += 1;
      } else if (j != i && tables[j].tag == tables[i].tag) {
        return [];
      }
    }
    out = out.with(i, below);
  }
  return out;
}

// The largest power of 2 that is not more than `n`, as an exponent.
function log2(n: i32): i32 {
  let e = 0;
  while (2 << e <= n) {
    e += 1;
  }
  return e;
}

// The start of a font with `count` tables: its header, and a directory of
// zeros.
function started(flavor: u32, count: i32): u8[] {
  let e = log2(count);
  let out = put32(__alloc_u8(0), flavor);
  out = put16(put16(put16(put16(out, count), 16 << e), e), count * 16 - (16 << e));
  for i in 0..count * 16 {
    out = out.append(0u8);
  }
  return out;
}

// `out` with the record number `slot` of the directory, for the table whose
// bytes are `out[from:]`. The table gets its padding.
function recorded(own out: u8[], slot: i32, tag: u32, from: i32): u8[] {
  let size = out.len() - from;
  out = padded(out);
  let p = 12 + 16 * slot;
  let sum = sum_of(out, from, out.len());
  out = set32(out, p, tag);
  out = set32(out, p + 4, sum);
  out = set32(out, p + 8, from as u32);
  return set32(out, p + 12, size as u32);
}

// `out` with the checksum of the font in its `head` table. `head` is the
// record of that table in the directory, or -1.
function finished(own out: u8[], head: i32): Result[u8[], WoffError] {
  if (head < 0) {
    return Ok(out);
  }
  let p = 12 + 16 * head;
  let at = be32(out, p + 8) as i32;
  if (be32(out, p + 12) < 12u32) {
    return Err(bad(at, "the head table is too short"));
  }
  // The sum of the font is the sum of its header, its directory and its
  // tables. The directory has the sum of each table.
  let tables = be16(out, 4);
  let sum = sum_of(out, 0, 12 + 16 * tables);
  for i in 0..tables {
    sum += be32(out, 16 + 16 * i);
  }
  return Ok(set32(out, at + 8, 0xb1b0afbau32 - sum));
}
```

### WOFF

The directory of a WOFF file gives the place, the length in the file and the length in the font of each table. A table whose two lengths are equal has no compression.

```fern
<<WOFF>>=
// The table of the record at `p` of the directory of the WOFF file `b`.
// `room` is the count of the bytes that the font can have for the table
// and its padding.
function woff_record(b: [u8], p: i32, room: i32): Result[Table, WoffError] {
  let at = size_at(b, p + 4)?;
  let size = size_at(b, p + 8)?;
  let full = size_at(b, p + 12)?;
  if (size > full || at > b.len() || size > b.len() - at) {
    return Err(bad(p, "a table is not in the file"));
  }
  if (full > room || (-full & 3) > room - full) {
    return Err(bad(p, "the font is larger than the limit"));
  }
  return Ok(Table { tag: be32(b, p), at: at, size: size, full: full, form: 0 });
}

// The tables of the WOFF file `b`.
function woff_tables(b: [u8], limit: i32): Result[Table[], WoffError] {
  let count = be16(b, 12);
  if (count == 0 || count > TABLES || 44 + 20 * count > b.len()) {
    return Err(bad(12, "the count of the tables is not correct"));
  }
  let tables: Table[] = [];
  let total = 12 + 16 * count;
  for i in 0..count {
    let t = woff_record(b, 44 + 20 * i, limit - total)?;
    total += t.full + (-t.full & 3);
    tables = tables.append(t);
  }
  return Ok(tables);
}

// `out` with the bytes of the table `t` of the WOFF file `b`.
function woff_table(own out: u8[], b: [u8], t: Table): Result[u8[], WoffError] {
  if (t.size == t.full) {
    return Ok(copied(out, b, t.at, t.size));
  }
  match (deflate.zlib_decode(b[t.at:t.at + t.size], t.full)) {
    Ok(data) => {
      if (data.len() != t.full) {
        return Err(bad(t.at, "a table does not have the length of its record"));
      }
      return Ok(copied(out, data, 0, data.len()));
    },
    Err(_) => {
      return Err(bad(t.at, "the compressed data of a table is not correct"));
    }
  }
}

function woff(b: [u8], limit: i32): Result[u8[], WoffError] {
  if (b.len() < 44 || be32(b, 8) != b.len() as u32) {
    return Err(bad(8, "the file does not have the length of its header"));
  }
  let tables = woff_tables(b, limit)?;
  let slots = ranks(tables);
  if (slots.len() == 0) {
    return Err(bad(44, "two tables have the same tag"));
  }
  let out = started(be32(b, 4), tables.len());
  for i in 0..tables.len() {
    let from = out.len();
    out = woff_table(out, b, tables[i])?;
    if (tables[i].tag == HEAD && tables[i].full >= 12) {
      out = set32(out, from + 8, 0u32);
    }
    out = recorded(out, slots[i], tables[i].tag, from);
  }
  let head = table_of(tables, HEAD);
  return finished(out, if (head < 0) { -1 } else { slots[head] });
}
```

### The WOFF2 directory

A record of the WOFF2 directory starts with a byte of flags. A table with no number then has its tag. One or two lengths in the base 128 form follow. Bits 0 to 5 of the flags are the number of the tag, and bits 6 and 7 are the number of the transform. The record has no offset: the tables are in the font data one after the other.

```fern
<<the WOFF2 directory>>=
// The tags that a WOFF2 directory names with a number.
const KNOWN: string = "cmapheadhheahmtxmaxpnameOS/2postcvt fpgmglyflocaprepCFF VORGEBDTEBLCgasphdmxkernLTSHPCLTVDMXvheavmtxBASEGDEFGPOSGSUBEBSCJSTFMATHCBDTCBLCCOLRCPALSVG sbixacntavarbdatblocbslncvarfdscfeatfmtxfvargvarhstyjustlcarmortmorxopbdproptrakZapfSilfGlatGlocFeatSill";

// The number at `p` in the base 128 form, and the offset after it.
function base128(b: [u8], p: i32): Result[(i32, i32), WoffError] {
  let v = 0u32;
  for i in 0..5 {
    if (p + i >= b.len()) {
      return Err(bad(p, "the directory has no end"));
    }
    let c = b[p + i];
    if (i == 0 && c == 0x80u8 || (v & 0xfe000000u32) != 0u32) {
      return Err(bad(p, "a number of the directory is not correct"));
    }
    v = v << 7 | (c & 0x7fu8) as u32;
    if (c < 0x80u8) {
      if (v > 0x7fffffffu32) {
        return Err(bad(p, "a size is 2 GiB or more"));
      }
      return Ok((v as i32, p + i + 1));
    }
  }
  return Err(bad(p, "a number of the directory is not correct"));
}

// Does the table with the tag `tag` and the transform number `form` have a
// transform? An error for a transform that the format does not have.
function transformed(tag: u32, form: i32, p: i32): Result[boolean, WoffError] {
  if (tag == GLYF || tag == LOCA) {
    if (form == 0 || form == 3) {
      return Ok(form == 0);
    }
  } else if (form == 0 || tag == HMTX && form == 1) {
    return Ok(form != 0);
  }
  return Err(bad(p, "a table has a transform that the format does not have"));
}

// The tag of the record at `p`, and the offset after the tag.
function tag_at(b: [u8], p: i32): Result[(u32, i32), WoffError] {
  let known = b[p] as i32 & 63;
  if (known < 63) {
    return Ok((be32(KNOWN.as_bytes(), known * 4), p + 1));
  }
  if (p + 5 > b.len()) {
    return Err(bad(p, "the directory has no end"));
  }
  return Ok((be32(b, p + 1), p + 5));
}

// The table of the record at `p` of the directory of the WOFF2 file `b`,
// and the offset after the record. `total` is the offset of the table in
// the font data.
function woff2_record(b: [u8], p: i32, total: i32, limit: i32): Result[(Table, i32), WoffError] {
  if (p >= b.len()) {
    return Err(bad(p, "the directory has no end"));
  }
  let form = b[p] as i32 >> 6;
  let (tag, after) = tag_at(b, p)?;
  let (full, next) = base128(b, after)?;
  let size = full;
  if (transformed(tag, form, p)?) {
    let (packed, end) = base128(b, next)?;
    size = packed;
    next = end;
  }
  if (size > limit - total || full > limit) {
    return Err(bad(p, "the font is larger than the limit"));
  }
  return Ok((Table { tag: tag, at: total, size: size, full: full, form: form }, next));
}

// The tables of the WOFF2 file `b`, and the offset after its directory.
// `at` of each table is its offset in the font data.
function woff2_tables(b: [u8], limit: i32): Result[(Table[], i32), WoffError] {
  let count = be16(b, 12);
  if (count == 0 || count > TABLES) {
    return Err(bad(12, "the count of the tables is not correct"));
  }
  let tables: Table[] = [];
  let p = 48;
  let total = 0;
  for i in 0..count {
    let (t, next) = woff2_record(b, p, total, limit)?;
    tables = tables.append(t);
    total += t.size;
    p = next;
  }
  return Ok((tables, p));
}
```

### The streams of the glyph table

The `glyf` table with the transform has a header of 36 bytes, and then seven streams:

1. the count of the contours of each glyph
2. the count of the points of each contour
3. the flags of the points
4. the coordinates of the points
5. the composite glyphs
6. the bounding boxes
7. the instructions

A bitmap before the bounding boxes tells which glyphs have one. A second bitmap can follow the streams: it tells which glyphs have the overlap flag.

```fern
<<glyph streams>>=
// The parts of a `glyf` table with the transform. Each field is the offset
// of a stream in the font data. `count` is the count of the glyphs, and
// `long` tells that the `loca` table has 32-bit offsets. `end` is the end
// of the instruction stream. `overlap` is the bitmap of the overlap flags
// after it, or -1 for a table with none.
struct Streams { contours: i32, points: i32, flags: i32, glyphs: i32, composites: i32, bitmap: i32, boxes: i32, instructions: i32, overlap: i32, end: i32, count: i32, long: boolean }

// The streams of the table at `from` with `size` bytes.
function streams_of(t: [u8], from: i32, size: i32): Result[Streams, WoffError] {
  if (size < 36) {
    return Err(bad(from, "the glyph table is too short"));
  }
  let count = be16(t, from + 4);
  let starts = __alloc_i32(8);
  let p = from + 36;
  for i in 0..7 {
    let part = size_at(t, from + 8 + 4 * i)?;
    if (part > from + size - p) {
      return Err(bad(from, "a stream of the glyph table is not in the table"));
    }
    starts = starts.with(i, p);
    p += part;
  }
  starts = starts.with(7, p);
  let bitmap = count + 31 >> 5 << 2;
  let overlap = if ((be16(t, from + 2) & 1) != 0) { p } else { -1 };
  if (starts[1] - starts[0] < 2 * count || starts[6] - starts[5] < bitmap || overlap >= 0 && count + 7 >> 3 > from + size - p) {
    return Err(bad(from, "a stream of the glyph table is too short"));
  }
  return Ok(Streams {
    contours: starts[0],
    points: starts[1],
    flags: starts[2],
    glyphs: starts[3],
    composites: starts[4],
    bitmap: starts[5],
    boxes: starts[5] + bitmap,
    instructions: starts[6],
    overlap: overlap,
    end: starts[7],
    count: count,
    long: be16(t, from + 6) != 0,
  });
}
```

### The plan of a glyph

The module reads a glyph in two steps. The first step makes the plan of the glyph. It finds the place and the length of each part of the glyph in the streams. It makes sure that each part is in its stream. The second step writes the glyph with no more checks. The plan is a struct of numbers, so the first step allocates no memory.

```fern
<<one glyph>>=
// The positions in the streams, and the plan of the current glyph.
// `contours` is the count of its contours: 0 for a glyph with no outline
// and -1 for a composite glyph. `total` is the count of its points. `ends`,
// `marks` and `data` are the places of the counts of the points, the flags
// and the coordinates of a simple glyph. `parts` and `parts_size` are the
// place of the components of a composite glyph. `code` and `code_size` are
// the place of the instructions, and `code_size` is -1 for a composite
// glyph with none. `box` is the place of the bounding box, or -1. `fail` is
// not 0 after an error.
struct Cursor {
  points: i32,
  flags: i32,
  glyphs: i32,
  composites: i32,
  boxes: i32,
  instructions: i32,
  contours: i32,
  total: i32,
  ends: i32,
  marks: i32,
  data: i32,
  parts: i32,
  parts_size: i32,
  code: i32,
  code_size: i32,
  box: i32,
  first: i32,
  fail: i32,
}

const TRUNCATED: i32 = 1;

const NO_BOX: i32 = 2;

const BAD_COUNT: i32 = 3;

const MANY_POINTS: i32 = 4;

const EMPTY_BOX: i32 = 5;

function reason_of(fail: i32): string {
  if (fail == TRUNCATED) {
    return "a stream of the glyph table has no end";
  }
  if (fail == NO_BOX) {
    return "a glyph does not have the bounding box that it needs";
  }
  if (fail == BAD_COUNT) {
    return "the count of the contours of a glyph is not correct";
  }
  if (fail == EMPTY_BOX) {
    return "a glyph with no outline has a bounding box";
  }
  return "a glyph has more than 65535 points";
}

@noinline
function stopped(own c: Cursor, fail: i32): Cursor {
  return Cursor { ...c, fail: fail };
}

// The count of the bytes of the number at `p` in the 255UInt16 form.
@inline
function width255(t: [u8], p: i32): i32 {
  let c = t[p];
  return if (c < 253u8) { 1 } else if (c == 253u8) { 3 } else { 2 };
}

// The number at `p` in the 255UInt16 form.
@inline
function value255(t: [u8], p: i32): i32 {
  let c = t[p] as i32;
  if (c < 253) {
    return c;
  }
  if (c == 253) {
    return be16(t, p + 1);
  }
  return t[p + 1] as i32 + (if (c == 255) { 253 } else { 506 });
}

// The count of the bytes of the coordinates of a point with the flag `f`.
@inline
function span(f: u8): i32 {
  return (TRIPLETS[f as i32 & 0x7f] & 3i64) as i32 + 1;
}

// `c` after the instructions of its glyph: their count is the number at `p`
// of the glyph stream.
function with_code(own c: Cursor, t: [u8], s: Streams, p: i32): Cursor {
  if (p >= s.composites || p + width255(t, p) > s.composites) {
    return stopped(c, TRUNCATED);
  }
  let size = value255(t, p);
  if (size > s.end - c.instructions) {
    return stopped(c, TRUNCATED);
  }
  return Cursor { ...c, glyphs: p + width255(t, p), code: c.instructions, code_size: size, instructions: c.instructions + size };
}

// The plan of a simple glyph with `contours` contours.
function simple_plan(own c: Cursor, t: [u8], s: Streams, contours: i32): Cursor {
  let p = c.points;
  let total = 0;
  for k in 0..contours {
    if (p >= s.flags || p + width255(t, p) > s.flags) {
      return stopped(c, TRUNCATED);
    }
    total += value255(t, p);
    p += width255(t, p);
  }
  if (total > 65535) {
    return stopped(c, MANY_POINTS);
  }
  if (total > s.glyphs - c.flags) {
    return stopped(c, TRUNCATED);
  }
  let data = c.glyphs;
  let after = data;
  for i in 0..total {
    after += span(t[c.flags + i]);
  }
  if (after > s.composites) {
    return stopped(c, TRUNCATED);
  }
  return with_code(Cursor { ...c, contours: contours, total: total, ends: c.points, points: p, marks: c.flags, flags: c.flags + total, data: data }, t, s, after);
}

// The count of the bytes of the component at `p`, or 0 when it is not in
// the stream. The flags of the component are in the upper bits.
function component(t: [u8], p: i32, end: i32): i32 {
  if (p + 4 > end) {
    return 0;
  }
  let flags = be16(t, p);
  let size = 6 + (flags & 1) * 2;
  if ((flags & 0x08) != 0) {
    size += 2;
  } else if ((flags & 0x40) != 0) {
    size += 4;
  } else if ((flags & 0x80) != 0) {
    size += 8;
  }
  return if (p + size > end) { 0 } else { flags << 8 | size };
}

// The plan of a composite glyph.
function composite_plan(own c: Cursor, t: [u8], s: Streams): Cursor {
  let p = c.composites;
  let more = true;
  let code = false;
  while (more) {
    let part = component(t, p, s.bitmap);
    if (part == 0) {
      return stopped(c, TRUNCATED);
    }
    p += part & 0xff;
    code = code || (part & 0x10000) != 0;
    more = (part & 0x2000) != 0;
  }
  if (c.box < 0) {
    return stopped(c, NO_BOX);
  }
  let at = c.glyphs;
  let next = Cursor { ...c, contours: -1, total: 0, parts: c.composites, parts_size: p - c.composites, composites: p, code_size: -1 };
  return if (code) { with_code(next, t, s, at) } else { next };
}

// True when the bit number `index` of the bitmap at `at` is 1.
@inline
function bit_of(t: [u8], at: i32, index: i32): boolean {
  return (t[at + (index >> 3)] as i32 & 0x80 >> (index & 7)) != 0;
}

// The start of the first flag of the glyph number `index`: the overlap
// flag, or 0.
@inline
function first_flag(t: [u8], s: Streams, index: i32): i32 {
  return if (s.overlap >= 0 && bit_of(t, s.overlap, index)) { 0x40 } else { 0 };
}

// The plan of the glyph number `index`.
function planned(own c: Cursor, t: [u8], s: Streams, index: i32): Cursor {
  let contours = signed16(t, s.contours + 2 * index);
  let boxed = bit_of(t, s.bitmap, index);
  let first = first_flag(t, s, index);
  let box = if (boxed) { c.boxes } else { -1 };
  if (boxed && c.boxes + 8 > s.instructions) {
    return stopped(c, TRUNCATED);
  }
  let next = Cursor { ...c, box: box, boxes: if (boxed) { c.boxes + 8 } else { c.boxes }, first: first, contours: 0 };
  if (contours == 0) {
    return if (boxed) { stopped(next, EMPTY_BOX) } else { next };
  }
  if (contours == -1) {
    return composite_plan(next, t, s);
  }
  if (contours < 0) {
    return stopped(next, BAD_COUNT);
  }
  return simple_plan(next, t, s, contours);
}
```

### The points of a glyph

A point of the transform has a flag of 1 byte, and 1 to 4 bytes of coordinates. The low 7 bits of the flag give the form of the coordinates, and the table `TRIPLETS` has the form for each value. Thus the module reads a point without a branch for its form.

The `glyf` table has the flags of all the points of a glyph, then each step in x, then each step in y. The count of the bytes of the flags and of the steps in x is not known before the module reads the points. `put_points` writes the three parts in one pass, each part at the place where it starts when no flag repeats and each step is long. Then it moves the steps down.

```fern
<<the points of a glyph>>=
// The form of the coordinates of a point, for each value of the low 7 bits
// of its flag. Bits 0 and 1 are the count of the bytes less 1. Bits 2 to 6
// and bits 7 to 11 are the counts of the bits of x and of y. Bits 12 to 22
// and bits 23 to 33 are the values that x and y start from. Bit 34 and bit
// 35 tell that x and y are negative.
const TRIPLETS: i64[] = [
  51539608576, 17179870208, 53687092224, 19327353856, 55834575872, 21474837504, 57982059520, 23622321152,
  60129543168, 25769804800, 51539607584, 34359738400, 51540656160, 34360786976, 51541704736, 34361835552,
  51542753312, 34362884128, 51543801888, 34363932704, 51548000784, 34368131600, 17188262416, 8393232,
  51682218512, 34502349328, 17322480144, 142610960, 51816436240, 34636567056, 17456697872, 276828688,
  51950653968, 34770784784, 17590915600, 411046416, 51548066320, 34368197136, 17188327952, 8458768,
  51682284048, 34502414864, 17322545680, 142676496, 51816501776, 34636632592, 17456763408, 276894224,
  51950719504, 34770850320, 17590981136, 411111952, 51548131856, 34368262672, 17188393488, 8524304,
  51682349584, 34502480400, 17322611216, 142742032, 51816567312, 34636698128, 17456828944, 276959760,
  51950785040, 34770915856, 17591046672, 411177488, 51548197392, 34368328208, 17188459024, 8589840,
  51682415120, 34502545936, 17322676752, 142807568, 51816632848, 34636763664, 17456894480, 277025296,
  51950850576, 34770981392, 17591112208, 411243024, 51548001313, 34368132129, 17188262945, 8393761,
  53695484961, 36515615777, 19335746593, 2155877409, 55842968609, 38663099425, 21483230241, 4303361057,
  51549049889, 34369180705, 17189311521, 9442337, 53696533537, 36516664353, 19336795169, 2156925985,
  55844017185, 38664148001, 21484278817, 4304409633, 51550098465, 34370229281, 17190360097, 10490913,
  53697582113, 36517712929, 19337843745, 2157974561, 55845065761, 38665196577, 21485327393, 4305458209,
  51539609138, 34359739954, 17179870770, 1586, 51539609667, 34359740483, 17179871299, 2115,
];

// The 32-bit value at `p`, with zero bits for the bytes after the end of
// `t`.
@inline
function word(t: [u8], p: i32): i64 {
  if (p + 4 <= t.len()) {
    return be32(t, p) as i64;
  }
  let v = 0i64;
  for k in 0..4 {
    v = v << 8 | (if (p + k < t.len()) { t[p + k] as i64 } else { 0i64 });
  }
  return v;
}

// 1 if `v` is negative, or 0.
@inline
function negative(v: i32): i32 {
  return (v as u32 >> 31u32) as i32;
}

// `out` with the 16-bit value `v` at `p`.
@inline
function set16(own out: u8[], p: i32, v: i32): u8[] {
  return out.with(p, (v >> 8) as u8).with(p + 1, v as u8);
}

// `out` with the bytes `from` to `from + count` of `b` at `at`.
function stored(own out: u8[], at: i32, b: [u8], from: i32, count: i32): u8[] {
  let i = 0;
  while (i < count) {
    out = out.with(at + i, b[from + i]);
    i += 1;
  }
  return out;
}

// `out` with its `count` bytes at `from` moved down to `to`.
function moved(own out: u8[], to: i32, from: i32, count: i32): u8[] {
  if (to == from) {
    return out;
  }
  let i = 0;
  while (i < count) {
    out = out.with(to + i, out[from + i]);
    i += 1;
  }
  return out;
}

// `out` with the bounding box `box` at `at`: the least x, the least y, the
// largest x and the largest y, each in 16 bits.
function boxed(own out: u8[], at: i32, low_x: i32, low_y: i32, high_x: i32, high_y: i32): u8[] {
  return set16(set16(set16(set16(out, at, low_x), at + 2, low_y), at + 4, high_x), at + 6, high_y);
}

// `out` with the flags, the steps in x and the steps in y of the points of
// the glyph of `c`, from `at`. `head` is the start of the glyph. The second
// value is the offset after the steps. The steps are first written after
// room for each flag and for the longest steps in x, and then moved down. One
// more byte is before the steps in x, because each flag writes its repeat count
// also when it has none.
@noinline
function put_points(own out: u8[], at: i32, head: i32, t: [u8], c: Cursor): (u8[], i32) {
  let total = c.total;
  let kf = at - 1;
  let kx = at + total + 1;
  let ky = at + 3 * total + 1;
  let p = c.data;
  let marks = c.marks;
  let first = c.first;
  let last = 256;
  let repeat = 0;
  let x = 0;
  let y = 0;
  let low_x = 32767;
  let low_y = 32767;
  let high_x = -32768;
  let high_y = -32768;
  for i in 0..total {
    let mark = t[marks + i] as i32;
    let e = TRIPLETS[mark & 0x7f];
    let size = (e & 3i64) as i32 + 1;
    let v = word(t, p) >> (32 - 8 * size) as i64;
    let y_bits = e >> 7i64 & 31i64;
    let ax = ((v >> y_bits & (1i64 << (e >> 2i64 & 31i64)) - 1i64) + (e >> 12i64 & 2047i64)) as i32;
    let ay = ((v & (1i64 << y_bits) - 1i64) + (e >> 23i64 & 2047i64)) as i32;
    let sx = (e >> 34i64 & 1i64) as i32 - 1;
    let sy = (e >> 35i64 & 1i64) as i32 - 1;
    let dx = (ax ^ ~sx) - ~sx;
    let dy = (ay ^ ~sy) - ~sy;
    p += size;
    x += dx;
    y += dy;
    low_x = cmp.min(low_x, x);
    high_x = cmp.max(high_x, x);
    low_y = cmp.min(low_y, y);
    high_y = cmp.max(high_y, y);
    // The size of the next step is not a branch, because the processor cannot
    // predict it. A step of more than 255 is rare.
    let nx = negative(-ax);
    let ny = negative(-ay);
    let fx = nx << 1 | (sx | nx - 1) & 0x10;
    let fy = ny << 1 | (sy | ny - 1) & 0x10;
    let hx = ax;
    let hy = ay;
    if (ax > 255) {
      fx = 0;
      hx = dx >> 8;
      nx = 2;
    }
    if (ay > 255) {
      fy = 0;
      hy = dy >> 8;
      ny = 2;
    }
    let flag = mark >> 7 ^ 1 | fx | fy << 1 | first;
    first = 0;
    // 1 when the flag repeats the last one, whose count is not yet 255.
    let same = negative((flag ^ last | repeat + 1 >> 8) - 1);
    kf += 1 + (repeat + 255 >> 8) & same - 1;
    repeat = repeat + 1 & -same;
    out = out.with(kf, (flag | repeat + 255 >> 8 << 3) as u8).with(kf + 1, repeat as u8);
    last = flag;
    out = out.with(kx, hx as u8).with(kx + 1, dx as u8);
    kx += nx;
    out = out.with(ky, hy as u8).with(ky + 1, dy as u8);
    ky += ny;
  }
  kf += 1 + (repeat + 255 >> 8);
  if (c.box < 0 && total > 0) {
    out = boxed(out, head + 2, low_x, low_y, high_x, high_y);
  }
  let x_size = kx - at - total - 1;
  let y_size = ky - at - 3 * total - 1;
  out = moved(moved(out, kf, at + total + 1, x_size), kf + x_size, at + 3 * total + 1, y_size);
  return (out, kf + x_size + y_size);
}

// `out` with the end point of each contour at `at`.
function put_ends(own out: u8[], at: i32, t: [u8], c: Cursor): u8[] {
  let p = c.ends;
  let total = 0;
  for k in 0..c.contours {
    total += value255(t, p);
    p += width255(t, p);
    out = set16(out, at + 2 * k, total - 1);
  }
  return out;
}

// The most bytes that the glyph of `c` needs in the `glyf` table while the
// module writes it.
function room(c: Cursor): i32 {
  if (c.contours < 0) {
    return 16 + c.parts_size + cmp.max(c.code_size, 0);
  }
  return 16 + 2 * c.contours + c.code_size + 5 * c.total + 2;
}

// `out` with the glyph of `c` at `at`, in the form of the `glyf` table. The
// second value is the offset after the glyph and its padding.
function put_glyph(own out: u8[], at: i32, t: [u8], c: Cursor): (u8[], i32) {
  out = set16(out, at, c.contours);
  out = if (c.box >= 0) { stored(out, at + 2, t, c.box, 8) } else { boxed(out, at + 2, 0, 0, 0, 0) };
  let end = at + 10;
  if (c.contours < 0) {
    out = stored(out, end, t, c.parts, c.parts_size);
    end += c.parts_size;
    if (c.code_size >= 0) {
      out = stored(set16(out, end, c.code_size), end + 2, t, c.code, c.code_size);
      end += 2 + c.code_size;
    }
  } else {
    out = put_ends(out, end, t, c);
    end += 2 * c.contours;
    out = stored(set16(out, end, c.code_size), end + 2, t, c.code, c.code_size);
    let (with_points, after) = put_points(out, end + 2 + c.code_size, at, t, c);
    out = with_points;
    end = after;
  }
  while ((end & 3) != 0) {
    out = out.with(end, 0u8);
    end += 1;
  }
  return (out, end);
}
```

### The glyph tables

`glyphs_of` writes each glyph into one array that grows. It records the offset of each glyph for the `loca` table, and the least x of each glyph for the `hmtx` table.

```fern
<<the glyph tables>>=
// The first `size` bytes of `glyf` are the `glyf` table. `offsets` has the
// offset of each glyph in it, and `lows` has the least x of each glyph.
// `long` tells that the `loca` table has 32-bit offsets.
struct Glyphs { glyf: u8[], size: i32, offsets: i32[], lows: i32[], long: boolean }

// An array of `room` bytes with the first `size` bytes of `out`.
@noinline
function grown(out: u8[], size: i32, room: i32): u8[] {
  let next = __alloc_u8(room);
  let i = 0;
  while (i < size) {
    next = next.with(i, out[i]);
    i += 1;
  }
  return next;
}

// The glyph tables of the table with the transform at `from`. The `glyf`
// table has `limit` bytes at most.
function glyphs_of(t: [u8], from: i32, size: i32, limit: i32): Result[Glyphs, WoffError] {
  let s = streams_of(t, from, size)?;
  let out = __alloc_u8(cmp.max(size, 4096));
  let end = 0;
  let offsets = __alloc_i32(s.count + 1);
  let lows = __alloc_i32(s.count);
  let c = Cursor { points: s.points, flags: s.flags, glyphs: s.glyphs, composites: s.composites, boxes: s.boxes, instructions: s.instructions, contours: 0, total: 0, ends: 0, marks: 0, data: 0, parts: 0, parts_size: 0, code: 0, code_size: 0, box: -1, first: 0, fail: 0 };
  for index in 0..s.count {
    c = planned(c, t, s, index);
    if (c.fail != 0) {
      return Err(bad(from, reason_of(c.fail)));
    }
    offsets = offsets.with(index, end);
    if (c.contours != 0) {
      let need = end + room(c);
      if (need > limit) {
        return Err(bad(from, "the font is larger than the limit"));
      }
      if (need > out.len()) {
        out = grown(out, end, need + out.len());
      }
      let (written, after) = put_glyph(out, end, t, c);
      out = written;
      lows = lows.with(index, signed16(out, end + 2));
      end = after;
    }
  }
  offsets = offsets.with(s.count, end);
  return Ok(Glyphs { glyf: out, size: end, offsets: offsets, lows: lows, long: s.long });
}

// `out` with the `loca` table of `g`. `full` is the length that the
// directory gives the table.
function put_loca(own out: u8[], g: Glyphs, full: i32, at: i32): Result[u8[], WoffError] {
  let width = if (g.long) { 4 } else { 2 };
  if (full != g.offsets.len() * width) {
    return Err(bad(at, "the loca table does not have the length of its glyphs"));
  }
  if (!g.long && g.size > 0x1fffe) {
    return Err(bad(at, "the glyph table is too long for a loca table with short offsets"));
  }
  for offset in g.offsets {
    out = if (g.long) { put32(out, offset as u32) } else { put16(out, offset >> 1) };
  }
  return Ok(out);
}

// The length of an `hmtx` table with the transform and the flags `flags`,
// or -1 for flags that are not correct. `wide` of the `count` glyphs have
// an advance of their own.
function hmtx_size(flags: i32, wide: i32, count: i32): i32 {
  if ((flags & 0xfc) != 0 || (flags & 3) == 0) {
    return -1;
  }
  let first = if ((flags & 1) == 0) { 2 * wide } else { 0 };
  let rest = if ((flags & 2) == 0) { 2 * (count - wide) } else { 0 };
  return 1 + 2 * wide + first + rest;
}

// `out` with a left side bearing: the 2 bytes of `t` at `at` when the table
// has it, or the least x `low` of the glyph.
function put_side(own out: u8[], t: [u8], has: boolean, at: i32, low: i32): u8[] {
  return if (has) { copied(out, t, at, 2) } else { put16(out, low) };
}

// `out` with the `hmtx` table from the table with the transform at `from`.
// `wide` is the count of the glyphs with an advance of their own.
function put_hmtx(own out: u8[], t: [u8], from: i32, size: i32, g: Glyphs, wide: i32): Result[u8[], WoffError] {
  let count = g.lows.len();
  if (size < 1 || wide < 1 || wide > count) {
    return Err(bad(from, "the hmtx table is not correct"));
  }
  let flags = t[from] as i32;
  let need = hmtx_size(flags, wide, count);
  if (need < 0 || size < need) {
    return Err(bad(from, "the hmtx table is not correct"));
  }
  let first = (flags & 1) == 0;
  let sides = from + 1 + 2 * wide;
  let after = if (first) { sides + 2 * wide } else { sides };
  for i in 0..wide {
    out = copied(out, t, from + 1 + 2 * i, 2);
    out = put_side(out, t, first, sides + 2 * i, g.lows[i]);
  }
  for i in wide..count {
    out = put_side(out, t, (flags & 2) == 0, after + 2 * (i - wide), g.lows[i]);
  }
  return Ok(out);
}
```

### WOFF2

The font data is the output of one Brotli stream. It must have the sum of the lengths of the tables.

```fern
<<WOFF2>>=
// The glyph tables of the font data `t`, or tables with no glyph when the
// `glyf` table has no transform.
function woff2_glyphs(t: [u8], tables: Table[], limit: i32): Result[Glyphs, WoffError] {
  let glyf = table_of(tables, GLYF);
  let loca = table_of(tables, LOCA);
  let hmtx = table_of(tables, HMTX);
  let made = glyf >= 0 && tables[glyf].form == 0;
  if (glyf >= 0 != loca >= 0 || loca >= 0 && tables[loca].form == 0 != made) {
    return Err(bad(0, "the glyf table and the loca table do not have the same transform"));
  }
  if (!made) {
    if (hmtx >= 0 && tables[hmtx].form != 0) {
      return Err(bad(0, "the hmtx table has a transform, and the glyf table has none"));
    }
    return Ok(Glyphs { glyf: [], size: 0, offsets: [], lows: [], long: false });
  }
  if (tables[loca].size != 0) {
    return Err(bad(0, "the loca table with a transform has bytes"));
  }
  return glyphs_of(t, tables[glyf].at, tables[glyf].size, limit);
}

// The count of the glyphs with an advance of their own, from the `hhea`
// table of the font data `t`. 0 when the font has no such table.
function wide_of(t: [u8], tables: Table[]): i32 {
  let hhea = table_of(tables, HHEA);
  if (hhea < 0 || tables[hhea].form != 0 || tables[hhea].size < 36) {
    return 0;
  }
  return be16(t, tables[hhea].at + 34);
}

// True when `x` is the glyph table `tag` with its transform, which has the
// number 0.
function made_again(x: Table, tag: u32): boolean {
  return x.tag == tag && x.form == 0;
}

// `out` with the table `x` of the font data `t`.
function woff2_table(own out: u8[], t: [u8], x: Table, g: Glyphs, wide: i32): Result[u8[], WoffError] {
  if (made_again(x, GLYF)) {
    return Ok(copied(out, g.glyf, 0, g.size));
  }
  if (made_again(x, LOCA)) {
    return put_loca(out, g, x.full, x.at);
  }
  if (x.tag == HMTX && x.form == 1) {
    return put_hmtx(out, t, x.at, x.size, g, wide);
  }
  return Ok(copied(out, t, x.at, x.size));
}

// `out` with the table number `i` of the font data `t`, and with its
// record in the directory.
function woff2_part(own out: u8[], t: [u8], tables: Table[], slots: i32[], i: i32, g: Glyphs, wide: i32, limit: i32): Result[u8[], WoffError] {
  let from = out.len();
  out = woff2_table(out, t, tables[i], g, wide)?;
  if (tables[i].tag == HEAD && out.len() - from >= 12) {
    out = set32(out, from + 8, 0u32);
  }
  out = recorded(out, slots[i], tables[i].tag, from);
  if (out.len() > limit) {
    return Err(bad(48, "the font is larger than the limit"));
  }
  return Ok(out);
}

// The font of the tables `tables` of the font data `t`. The bytes of a
// `loca` table with the transform follow those of the `glyf` table.
function woff2_font(t: [u8], tables: Table[], flavor: u32, limit: i32): Result[u8[], WoffError] {
  let slots = ranks(tables);
  if (slots.len() == 0) {
    return Err(bad(48, "two tables have the same tag"));
  }
  let g = woff2_glyphs(t, tables, limit)?;
  let wide = wide_of(t, tables);
  let out = started(flavor, tables.len());
  for i in 0..tables.len() {
    if (made_again(tables[i], LOCA)) {
      continue;
    }
    out = woff2_part(out, t, tables, slots, i, g, wide, limit)?;
    if (made_again(tables[i], GLYF)) {
      out = woff2_part(out, t, tables, slots, table_of(tables, LOCA), g, wide, limit)?;
    }
  }
  let head = table_of(tables, HEAD);
  return finished(out, if (head < 0) { -1 } else { slots[head] });
}

function woff2(b: [u8], limit: i32): Result[u8[], WoffError] {
  if (b.len() < 48 || be32(b, 8) != b.len() as u32) {
    return Err(bad(8, "the file does not have the length of its header"));
  }
  if (be32(b, 4) == COLLECTION) {
    return Err(bad(4, "the file is a font collection, which the module does not read"));
  }
  let (tables, start) = woff2_tables(b, limit)?;
  let last = tables[tables.len() - 1];
  let total = last.at + last.size;
  let packed = size_at(b, 20)?;
  if (packed > b.len() - start) {
    return Err(bad(20, "the compressed data is not in the file"));
  }
  match (brotli.decompress(b[start:start + packed], total)) {
    Ok(data) => {
      if (data.len() != total) {
        return Err(bad(start, "the font data does not have the length of the tables"));
      }
      return woff2_font(data, tables, be32(b, 4), limit);
    },
    Err(_) => {
      return Err(bad(start, "the compressed data is not correct"));
    }
  }
}
```

### The decoder

The first 4 bytes of the file tell its format.

```fern
<<pub function decode>>=
// The most bytes of a font: 64 MiB.
pub const LIMIT: i32 = 67108864;

// Is `bytes` a WOFF file or a WOFF2 file?
pub function is_woff(bytes: [u8]): boolean {
  return bytes.len() >= 4 && (be32(bytes, 0) == WOFF || be32(bytes, 0) == WOFF2);
}

// The OpenType font of the WOFF or WOFF2 file `bytes`. The font data has
// `limit` bytes at most.
pub function decode_with_limit(bytes: [u8], limit: i32): Result[u8[], WoffError] {
  let most = cmp.max(limit, 0);
  if (bytes.len() >= 4 && be32(bytes, 0) == WOFF) {
    return woff(bytes, most);
  }
  if (bytes.len() >= 4 && be32(bytes, 0) == WOFF2) {
    return woff2(bytes, most);
  }
  return Err(bad(0, "the file is not a WOFF file"));
}

// The OpenType font of the WOFF or WOFF2 file `bytes`.
pub function decode(bytes: [u8]): Result[u8[], WoffError] {
  return decode_with_limit(bytes, LIMIT);
}
```

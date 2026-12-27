# GGUF files

This module reads the tensors of a GGUF file.

## Model

A GGUF file has four parts: a fixed start, the fields of its metadata, one entry for each tensor, and the data of the tensors. `header` reads the first three parts. It reads no tensor data. `tensors` gives all the tensors of a file that is in memory.

The module reads tensors of F32, of F16, of Q8_0, of Q4_0, of Q4_1 and of Q6_K. A Q8_0 tensor has blocks of 32 values: a scale as an F16 value, then one signed byte for each value. A value is its byte times the scale of its block.

A Q4_0 tensor has blocks of 18 bytes for 32 values: a scale as an F16 value, then 16 bytes. The low half of byte `k` is value `k`, and the high half is value `16 + k`. A value is its 4 bits less 8, times the scale. A Q4_1 block has 20 bytes: a scale, a least value as an F16 value, and the same 16 bytes. A value is its 4 bits times the scale, plus the least value.

A Q6_K tensor has blocks of 210 bytes for 256 values: 128 bytes of low halves, 64 bytes of high pairs of bits, 16 signed bytes that are the scales of 16 values each, and one scale as an F16 value. A value has 6 bits. It is those bits less 32, times the scale of its 16 values, times the scale of the block.

`tensors` keeps a matrix of Q8_0 or of Q4_0 in the type of the file: `tensor.Tensor.blocks` or `tensor.Tensor.nibbles` has its bytes. A matrix of Q8_0 uses 8.5 bits for each value, and a matrix of Q4_0 uses 4.5 bits. `Entry.keeps_blocks` tells these from the other tensors.

A matrix of Q4_1 or of Q6_K becomes blocks of 8 bits, with the bits that `tensor.blocks_of` gives for its values. `blocks_from` makes them 16 values at a time in lanes, and `blocks_into` writes them into an array that the program gives. The new step of a block is its largest absolute value divided by 127. Thus a value moves by half of that step at most, which is 1/254 of the largest value of its 32 values. `Entry.makes_blocks` tells these tensors. Each other tensor has its values in `data`.

The file gives the extents of a tensor with the last extent first. `Entry.shape` has them in row-major order, as the tensors of `std/ai/safetensors` have them.

The tools that write GGUF files give other names to the tensors of a model than the checkpoint has. `model_name` gives the name of the checkpoint for the name in the file.

## Contracts

`header` returns an error for bytes that are not correct, and it does not stop the program. It returns `TooShort` when the bytes end before the last entry. A caller that reads a file in parts then reads more bytes and calls again.

`header` does not know the length of the file. `parse` reads the header of a complete file, and it checks that the data of each tensor is inside the file. The data of two tensors must not overlap. The entries of a `Header` are in the order of their data.

The module reads version 3 of the format. It reads the alignment from the field `general.alignment`, and it ignores each other field of the metadata. A tensor of a different type gives `Unsupported` with the name of the type.

A tensor has not more values than an `i32` holds. The start of a tensor is an `i64`, so a file can be longer than 2 GiB. `tensors` needs the file in memory, so its file is shorter than that.

## Executable example

```fern test name=std-ai-gguf-example
import "std/ai/gguf";

function eight(n: i32): u8[] {
  return [n as u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
}

function main(): i32 {
  // Version 3, one tensor, no field of the metadata.
  let file: u8[] = [71u8, 71u8, 85u8, 70u8, 3u8, 0u8, 0u8, 0u8];
  file = file.concat(eight(1)).concat(eight(0));
  // The tensor "w": one extent of 2, the type F32, at the start of the data.
  file = file.concat(eight(1)).concat([119u8, 1u8, 0u8, 0u8, 0u8]).concat(eight(2)).concat([0u8, 0u8, 0u8, 0u8]).concat(eight(0));
  while (file.len() % 32 != 0) {
    file = file.append(0u8);
  }
  // 1.0 and -2.0, each as 4 bytes with the low byte first.
  file = file.concat([0u8, 0u8, 128u8, 63u8, 0u8, 0u8, 0u8, 192u8]);
  let Ok(all) = gguf.tensors(file) else { return 1; };
  let Some(w) = all.find("w") else { return 2; };
  if (!w.is_vector(2) || w.data[0] != 1.0f32 || w.data[1] != -2.0f32) { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<kinds>>

<<errors>>

<<header>>

<<numbers and texts>>

<<fields>>

<<entries>>

<<parse>>

<<read>>

<<names>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the tensors of a GGUF file.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "core/map";
import "std/array";
import "std/ai/safetensors";
import "std/ai/tensor";
import "std/i32";
import "std/utf8";
```

### `kinds`

```fern
<<kinds>>=
// The type of the values of a tensor in the file. `Q8` is the type Q8_0,
// `Q4` the type Q4_0, `Q4Least` the type Q4_1 and `Q6` the type Q6_K.
pub enum Kind { F32, F16, Q8, Q4, Q4Least, Q6 }

// The name of the type in the format.
pub function (k: Kind) name(): string {
  match (k) {
    F32 => {
      return "F32";
    },
    F16 => {
      return "F16";
    },
    Q8 => {
      return "Q8_0";
    },
    Q4 => {
      return "Q4_0";
    },
    Q4Least => {
      return "Q4_1";
    },
    Q6 => {
      return "Q6_K";
    }
  }
}

// The values of a block of the type, and the bytes of the block. A type
// with no blocks has one value in its bytes.
pub function (k: Kind) block(): (i32, i32) {
  match (k) {
    F32 => {
      return (1, 4);
    },
    F16 => {
      return (1, 2);
    },
    Q8 => {
      return (32, 34);
    },
    Q4 => {
      return (32, 18);
    },
    Q4Least => {
      return (32, 20);
    },
    Q6 => {
      return (256, 210);
    }
  }
}

// The names of the types of the format, at the number of each type.
const TYPES: string[] = ["F32", "F16", "Q4_0", "Q4_1", "4", "5", "Q5_0", "Q5_1", "Q8_0", "Q8_1", "Q2_K", "Q3_K", "Q4_K", "Q5_K", "Q6_K", "Q8_K"];

function type_name(number: i64): string {
  if (number >= 0i64 && number < TYPES.len() as i64) {
    return TYPES[number as i32];
  }
  return "type " + number.to_string();
}

function kind_of(number: i64): Option[Kind] {
  if (number == 0i64) {
    return Some(F32);
  }
  if (number == 1i64) {
    return Some(F16);
  }
  if (number == 8i64) {
    return Some(Q8);
  }
  if (number == 2i64) {
    return Some(Q4);
  }
  if (number == 3i64) {
    return Some(Q4Least);
  }
  if (number == 14i64) {
    return Some(Q6);
  }
  return None;
}
```

### `errors`

```fern
<<errors>>=
// Why bytes are not a GGUF file that this module reads. A case with one
// string has the name of the tensor.
pub enum Error {
  // The bytes end before the end of the header.
  TooShort,
  // The bytes do not start with the four letters of the format.
  NotGguf,
  // The file has the version of the number, which is not supported.
  Version(i64),
  // The header has no correct part with the name of the string.
  Bad(string),
  // The tensor has the type of the second string, which is not supported.
  Unsupported(string, string),
  // The shape of the tensor has too many values, or its rows are not
  // blocks.
  BadShape(string),
  // The data of the tensor is not inside the file.
  Outside(string),
  // The data of the two tensors overlap.
  Overlap(string, string),
}

pub function (e: Error) message(): string {
  match (e) {
    TooShort => {
      return "gguf: the bytes end before the end of the header";
    },
    NotGguf => {
      return "gguf: the file does not start with GGUF";
    },
    Version(n) => {
      return "gguf: the file has the version " + n.to_string() + ", which is not supported";
    },
    Bad(part) => {
      return "gguf: the header has no correct " + part;
    },
    Unsupported(name, kind) => {
      return "gguf: the tensor " + name + " has the type " + kind + ", which is not supported";
    },
    BadShape(name) => {
      return "gguf: the tensor " + name + " has a shape that is not correct";
    },
    Outside(name) => {
      return "gguf: the data of the tensor " + name + " is not inside the file";
    },
    Overlap(a, b) => {
      return "gguf: the data of the tensors " + a + " and " + b + " overlap";
    }
  }
}

pub function (e: Error) to_string(): string {
  return e.message();
}

impl error.Error for Error {}

impl cmp.Display for Error {}
```

### `header`

```fern
<<header>>=
// One tensor of a file. `start` is the index of its first byte in the
// file, and `count` is the number of its values.
pub struct Entry { name: string, kind: Kind, shape: i32[], start: i64, count: i32 }

// The number of bytes of the data of the tensor.
pub function (e: Entry) size(): i64 {
  let (values, bytes) = e.kind.block();
  return bytes as i64 * ((e.count / values) as i64);
}

// Whether `tensors` keeps the blocks of the tensor. It is a matrix of
// Q8_0 or of Q4_0 with values.
pub function (e: Entry) keeps_blocks(): boolean {
  match (e.kind) {
    Q8 => {
      return e.shape.len() == 2 && e.count > 0;
    },
    Q4 => {
      return e.shape.len() == 2 && e.count > 0;
    },
    _ => {
      return false;
    }
  }
}

// Whether `tensors` makes blocks of 8 bits from the values of the tensor.
// It is a matrix of Q4_1 or of Q6_K with values.
pub function (e: Entry) makes_blocks(): boolean {
  match (e.kind) {
    Q4Least => {
      return e.shape.len() == 2 && e.count > 0;
    },
    Q6 => {
      return e.shape.len() == 2 && e.count > 0;
    },
    _ => {
      return false;
    }
  }
}

// The tensor of the entry for the bytes `blocks`, which `keeps_blocks`
// keeps.
pub function (e: Entry) kept(blocks: u8[]): tensor.Tensor {
  match (e.kind) {
    Q4 => {
      return tensor.of_nibbles(e.shape, blocks);
    },
    _ => {
      return tensor.of_blocks(e.shape, blocks);
    }
  }
}

// The tensors of a file, in the order of their data.
pub struct Header { entries: Entry[], places: Map[string, i32] }

// The number of tensors.
pub function (h: Header) len(): i32 {
  return h.entries.len();
}

// The tensor with the name `name`.
pub function (h: Header) find(name: string): Option[Entry] {
  let Some(i) = h.places.get(name) else {
    return None;
  };
  return Some(h.entries[i]);
}
```

### `numbers and texts`

Each number of the header has its low byte first. A text is a length in 8 bytes, then its bytes.

```fern
<<numbers and texts>>=
// The number in the `width` bytes of `bytes` from `at`. `TooShort` when
// the bytes end before it. A number that an i64 does not hold gives
// `Bad` with `part`.
function number(bytes: [u8], at: i32, width: i32, part: string): Result[i64, Error] {
  if (at > bytes.len() - width) {
    return Err(TooShort);
  }
  if (width == 8 && bytes[at + 7] >= 128u8) {
    return Err(Bad(part));
  }
  let n = 0i64;
  for i in 0..width {
    n |= bytes[at + i] as i64 << (8 * i) as i64;
  }
  return Ok(n);
}

// The number of `number` when it is from 0 to `most`.
function small(bytes: [u8], at: i32, width: i32, most: i32, part: string): Result[i32, Error] {
  let n = number(bytes, at, width, part)?;
  if (n > most as i64) {
    return Err(Bad(part));
  }
  return Ok(n as i32);
}

// A header has less than 1 GiB, so a length in it is less than that.
const MOST: i32 = 1073741824;

// The first byte and the first byte after the text at `at`.
function text_span(bytes: [u8], at: i32, part: string): Result[(i32, i32), Error] {
  let size = small(bytes, at, 8, MOST, part)?;
  if (size > bytes.len() - at - 8) {
    return Err(TooShort);
  }
  return Ok((at + 8, at + 8 + size));
}

// The text at `at`, and the first byte after it.
function text(bytes: [u8], at: i32, part: string): Result[(string, i32), Error] {
  let (from, to) = text_span(bytes, at, part)?;
  let Ok(value) = utf8.from_bytes(bytes[from:to]) else {
    return Err(Bad(part));
  };
  return Ok((value, to));
}
```

### `fields`

A field of the metadata has a name, the number of its type, and a value. The module reads one field and steps over each other field.

```fern
<<fields>>=
// The bytes of a value of each type that has a fixed size, at the number
// of the type. 0 for a text and for an array.
const WIDTHS: i32[] = [1, 1, 2, 2, 4, 4, 4, 1, 0, 0, 8, 8, 8];

const TEXT: i32 = 8;

const ARRAY: i32 = 9;

// The first byte after the array at `at`. `depth` is the number of arrays
// that the array is in.
function after_array(bytes: [u8], at: i32, depth: i32): Result[i32, Error] {
  let kind = small(bytes, at, 4, 12, "type of an array")?;
  let count = small(bytes, at + 4, 8, MOST, "length of an array")?;
  let next = at + 12;
  if (WIDTHS[kind] > 0) {
    if (count > (bytes.len() - next) / WIDTHS[kind]) {
      return Err(TooShort);
    }
    return Ok(next + count * WIDTHS[kind]);
  }
  if (depth >= 4) {
    return Err(Bad("array"));
  }
  for i in 0..count {
    next = after_value(bytes, next, kind, depth + 1)?;
  }
  return Ok(next);
}

// The first byte after the value of the type `kind` at `at`.
function after_value(bytes: [u8], at: i32, kind: i32, depth: i32): Result[i32, Error] {
  if (kind == TEXT) {
    let (from, to) = text_span(bytes, at, "text")?;
    return Ok(to);
  }
  if (kind == ARRAY) {
    return after_array(bytes, at, depth);
  }
  if (at > bytes.len() - WIDTHS[kind]) {
    return Err(TooShort);
  }
  return Ok(at + WIDTHS[kind]);
}

// The alignment of the data when a file does not give one.
const ALIGNMENT: i32 = 32;

// The alignment of the data from the `count` fields at `at`, and the first
// byte after the fields.
function fields(bytes: [u8], at: i32, count: i32): Result[(i32, i32), Error] {
  let alignment = ALIGNMENT;
  let next = at;
  for i in 0..count {
    let (name, value) = text(bytes, next, "name of a field")?;
    let kind = small(bytes, value, 4, 12, "type of the field " + name)?;
    if (name == "general.alignment" && kind == 4) {
      alignment = small(bytes, value + 4, 4, 1048576, "alignment")?;
      if (alignment == 0) {
        return Err(Bad("alignment"));
      }
    }
    next = after_value(bytes, value + 4, kind, 0)?;
  }
  return Ok((alignment, next));
}
```

### `entries`

```fern
<<entries>>=
// The shape of a tensor with the `count` extents at `at`, and the number
// of its values. The file has the last extent first.
function shape_of(bytes: [u8], at: i32, count: i32, name: string): Result[(i32[], i32), Error] {
  let shape: i32[] = [];
  let values = 1;
  for i in 0..count {
    let extent = number(bytes, at + 8 * (count - 1 - i), 8, "shape")?;
    if (extent > 2147483647i64 || extent != 0i64 && values as i64 > 2147483647i64 / extent) {
      return Err(BadShape(name));
    }
    shape = shape.append(extent as i32);
    values *= extent as i32;
  }
  return Ok((shape, values));
}

// The entry at `at` with its start from the first byte of the data, and
// the first byte after the entry.
function entry(bytes: [u8], at: i32): Result[(Entry, i32), Error] {
  let (name, next) = text(bytes, at, "name of a tensor")?;
  let extents = small(bytes, next, 4, 4, "shape of the tensor " + name)?;
  let (shape, count) = shape_of(bytes, next + 4, extents, name)?;
  let after = next + 4 + 8 * extents;
  let number_of = number(bytes, after, 4, "type")?;
  let Some(kind) = kind_of(number_of) else {
    return Err(Unsupported(name, type_name(number_of)));
  };
  let start = number(bytes, after + 4, 8, "place of the tensor " + name)?;
  return Ok((in_blocks(Entry { name: name, kind: kind, shape: shape, start: start, count: count })?, after + 12));
}

// The entry `e` when each row of a tensor of blocks is a number of
// blocks, and its end is a number that an i64 holds.
function in_blocks(e: Entry): Result[Entry, Error] {
  let (values, _) = e.kind.block();
  if (values > 1 && (e.shape.len() == 0 || e.shape[e.shape.len() - 1] % values != 0)) {
    return Err(BadShape(e.name));
  }
  if (e.start > 9223372036854775807i64 - e.size()) {
    return Err(Outside(e.name));
  }
  return Ok(e);
}

// `entries` in the order of their data, with `data` added to each start.
function placed(entries: Entry[], data: i64): Result[Entry[], Error] {
  let out: Entry[] = [];
  for e in entries {
    if (e.start > 9223372036854775807i64 - data - e.size()) {
      return Err(Outside(e.name));
    }
    let moved = Entry { name: e.name, kind: e.kind, shape: e.shape, start: e.start + data, count: e.count };
    // The entries of a file are almost always in order, so the search for
    // the place starts at the end.
    let at = out.len();
    while (at > 0 && out[at - 1].start > moved.start) {
      at -= 1;
    }
    let before: Entry[] = [];
    out = before.concat(out[0:at]).append(moved).concat(out[at:out.len()]);
  }
  return Ok(out);
}

// The header with the entries `entries` in the order of their data.
// `length` is the length of the file.
function header_of(entries: Entry[], length: i64): Result[Header, Error] {
  let places: Map[string, i32] = Map { };
  for i in 0..entries.len() {
    let e = entries[i];
    if (places.contains(e.name)) {
      return Err(Bad("name for each tensor: two tensors have the name " + e.name));
    }
    if (e.start + e.size() > length) {
      return Err(Outside(e.name));
    }
    if (i > 0 && e.size() > 0i64 && entries[i - 1].start + entries[i - 1].size() > e.start) {
      return Err(Overlap(entries[i - 1].name, e.name));
    }
    places = places.insert(e.name, i);
  }
  return Ok(Header { entries: entries, places: places });
}
```

### `parse`

```fern
<<parse>>=
// The most tensors and the most fields of a file.
const MOST_PARTS: i32 = 1048576;

// The number of tensors and the number of fields, from the fixed start
// of a file.
function counts(bytes: [u8]): Result[(i32, i32), Error] {
  if (bytes.len() < 4) {
    return Err(TooShort);
  }
  if (bytes[0] != 71u8 || bytes[1] != 71u8 || bytes[2] != 85u8 || bytes[3] != 70u8) {
    return Err(NotGguf);
  }
  let version = number(bytes, 4, 4, "version")?;
  if (version != 3i64) {
    return Err(Version(version));
  }
  return Ok((small(bytes, 8, 8, MOST_PARTS, "number of tensors")?, small(bytes, 16, 8, MOST_PARTS, "number of fields")?));
}

// The header of a file of `length` bytes that starts with `bytes`.
function header_in(bytes: [u8], length: i64): Result[Header, Error] {
  let (tensors, count) = counts(bytes)?;
  let (alignment, next) = fields(bytes, 24, count)?;
  let entries: Entry[] = [];
  for i in 0..tensors {
    let (e, after) = entry(bytes, next)?;
    entries = entries.append(e);
    next = after;
  }
  let data = (next as i64 + alignment as i64 - 1i64) / (alignment as i64) * (alignment as i64);
  return header_of(placed(entries, data)?, length);
}

// The header of the file that starts with `bytes`. The function does not
// know the length of the file, so it does not check that the data of each
// tensor is inside the file.
pub function header(bytes: [u8]): Result[Header, Error] {
  return header_in(bytes, 9223372036854775807i64);
}

// The header of the file `bytes`. It reads no data of a tensor.
pub function parse(bytes: [u8]): Result[Header, Error] {
  return header_in(bytes, bytes.len() as i64);
}
```

### `read`

```fern
<<read>>=
// The number of bytes for `count` values of the type `kind`. `count` is a
// multiple of the values of a block of the type.
pub function (k: Kind) size(count: i32): i32 {
  let (values, bytes) = k.block();
  return count / values * bytes;
}

// The F16 value at the index `at` of `bytes`.
function half_at(bytes: [u8], at: i32): f32 {
  return tensor.half_value(bytes[at] as i32 | bytes[at + 1] as i32 << 8);
}

// `out` with the 32 values of the Q4_0 block at `from`, from the index
// `to`.
function fill_four(own out: f32[], to: i32, bytes: [u8], from: i32): f32[] {
  let scale = half_at(bytes, from);
  for i in 0..16 {
    let both = bytes[from + 2 + i] as i32;
    out = out.with(to + i, scale * (((both & 15) - 8) as f32));
    out = out.with(to + 16 + i, scale * (((both >> 4) - 8) as f32));
  }
  return out;
}

// `out` with the 32 values of the Q4_1 block at `from`, from the index
// `to`.
function fill_least(own out: f32[], to: i32, bytes: [u8], from: i32): f32[] {
  let scale = half_at(bytes, from);
  let least = half_at(bytes, from + 2);
  for i in 0..16 {
    let both = bytes[from + 4 + i] as i32;
    out = out.with(to + i, scale * ((both & 15) as f32) + least);
    out = out.with(to + 16 + i, scale * ((both >> 4) as f32) + least);
  }
  return out;
}

// `out` with the 256 values of the Q6_K block at `from`, from the index
// `to`. Each half of the block has 4 groups of 32 values. The value `l`
// of the group `g` has its low 4 bits in a half of the byte `l` or
// `32 + l` of the half, and its high 2 bits in the byte `l` of the high
// pairs. The scale of 16 values is a signed byte.
function fill_six(own out: f32[], to: i32, bytes: [u8], from: i32): f32[] {
  let d = half_at(bytes, from + 208);
  for half in 0..2 {
    let low = from + 64 * half;
    let high = from + 128 + 32 * half;
    let scales = from + 192 + 8 * half;
    for l in 0..32 {
      let pairs = bytes[high + l] as i32;
      for g in 0..4 {
        let both = bytes[low + l + 32 * (g % 2)] as i32;
        let four = if (g < 2) { both & 15 } else { both >> 4 };
        let six = (four | (pairs >> 2 * g & 3) << 4) - 32;
        let scale = (bytes[scales + l / 16 + 2 * g] as i32 ^ 128) - 128;
        out = out.with(to + 128 * half + 32 * g + l, d * (scale as f32) * (six as f32));
      }
    }
  }
  return out;
}

// The 2 bits of each byte of `v` from the bit 2 * `g`. Each count of a
// shift is a constant, which costs fewer instructions.
function pairs(v: i8x16, g: i32): i8x16 {
  let moved = match (g) {
    0 => v,
    1 => __i8x16_shr(v, 2),
    2 => __i8x16_shr(v, 4),
    _ => __i8x16_shr(v, 6),
  };
  return __i8x16_and(moved, __i8x16_splat(3));
}

// The 16 values of a half of a group of a Q6_K block, each from -32 to
// 31. `low` is the index of the bytes with their low 4 bits, in the high
// half of each byte when `upper`. `high` is the index of the bytes with
// their high 2 bits from the bit 2 * `g`.
function sixes(bytes: [u8], low: i32, upper: boolean, high: i32, g: i32): i8x16 {
  let lows = __i8x16_load_view(bytes, low);
  let four = __i8x16_and(if (upper) { __i8x16_shr(lows, 4) } else { lows }, __i8x16_splat(15));
  return __i8x16_or(four, __i8x16_shl(pairs(__i8x16_load_view(bytes, high), g), 4)) - __i8x16_splat(32);
}

// The largest of the 16 values `v`.
function largest(v: i8x16): i32 {
  let eight = __i16x8_max(__i8x16_widen_lo(v), __i8x16_widen_hi(v));
  let four = __i32x4_max(__i16x8_widen_lo(eight), __i16x8_widen_hi(eight));
  return __i32x4_lane(four, 0).max(__i32x4_lane(four, 1)).max(__i32x4_lane(four, 2).max(__i32x4_lane(four, 3)));
}

// The steps of the 4 numbers `r`: each as the nearest whole number, from
// -127 to 127. A lane that is not a number gives 0.
function steps(r: f32x4): i32x4 {
  let half = __f32x4_select(__f32x4_splat(-0.5f32), __f32x4_splat(0.5f32), __f32x4_lt(r, __f32x4_splat(0.0f32)));
  return __i32x4_max(__i32x4_min(__f32x4_to_i32(r + half), __i32x4_splat(127)), __i32x4_splat(-127));
}

// `out` with the 16 signed bytes of the steps `a`, `b`, `c` and `d` from
// the index `to`.
function with_steps(own out: u8[], to: i32, a: i32x4, b: i32x4, c: i32x4, d: i32x4): u8[] {
  return __i8x16_with(out, to, __i16x8_narrow(__i32x4_narrow(a, b), __i32x4_narrow(c, d)));
}

// `out` with one signed byte at each of the 16 indexes from `to`: the
// step of each value of `v` for the scale `ds` of the values and the
// inverse `inv` of the scale of the block, as `tensor.blocks_of` makes it.
function with_sixes(own out: u8[], to: i32, v: i8x16, ds: f32, inv: f32): u8[] {
  let d = __f32x4_splat(ds);
  let i = __f32x4_splat(inv);
  let lo = __i8x16_widen_lo(v);
  let hi = __i8x16_widen_hi(v);
  let a = steps(__f32x4_from_i32(__i16x8_widen_lo(lo)) * d * i);
  let b = steps(__f32x4_from_i32(__i16x8_widen_hi(lo)) * d * i);
  let c = steps(__f32x4_from_i32(__i16x8_widen_lo(hi)) * d * i);
  return with_steps(out, to, a, b, c, steps(__f32x4_from_i32(__i16x8_widen_hi(hi)) * d * i));
}

// The step of each of the 16 values `v` of a Q4_1 block with the scale
// `ds` and the least value `least`, as `with_sixes` gives it.
function with_leasts(own out: u8[], to: i32, v: i8x16, ds: f32, least: f32, inv: f32): u8[] {
  let d = __f32x4_splat(ds);
  let m = __f32x4_splat(least);
  let i = __f32x4_splat(inv);
  let lo = __i8x16_widen_lo(v);
  let hi = __i8x16_widen_hi(v);
  let a = steps((__f32x4_from_i32(__i16x8_widen_lo(lo)) * d + m) * i);
  let b = steps((__f32x4_from_i32(__i16x8_widen_hi(lo)) * d + m) * i);
  let c = steps((__f32x4_from_i32(__i16x8_widen_lo(hi)) * d + m) * i);
  return with_steps(out, to, a, b, c, steps((__f32x4_from_i32(__i16x8_widen_hi(hi)) * d + m) * i));
}

// `out` with the block of 8 bits from the index `to` for the Q4_1 block
// at `from`, with the bits that `tensor.blocks_of` gives for the values
// of `fill`. The value grows or falls with its 4 bits, so the largest
// absolute value is at the least or at the largest 4 bits of the block.
// The second result is the scale of the block, which the caller writes.
// A block whose scale or least value is not a finite number takes the
// path of `fill`, which writes the scale also: the second result is then
// below 0.
function least_block(own out: u8[], to: i32, bytes: [u8], from: i32): (u8[], f32) {
  let d = half_at(bytes, from);
  let least = half_at(bytes, from + 2);
  if (!(d.is_finite() && least.is_finite())) {
    let Ok(block) = tensor.blocks_of(fill_least(__alloc_f32(32), 0, bytes, from)) else {
      return (out, -1.0f32);
    };
    for i in 0..34 {
      out = out.with(to + i, block[i]);
    }
    return (out, -1.0f32);
  }
  let both = __i8x16_load_view(bytes, from + 4);
  let fifteen = __i8x16_splat(15);
  let low = __i8x16_and(both, fifteen);
  let high = __i8x16_and(__i8x16_shr(both, 4), fifteen);
  let top = (d * (largest(__i8x16_max(low, high)) as f32) + least).abs();
  let bottom = (d * ((15 - largest(fifteen - __i8x16_min(low, high))) as f32) + least).abs();
  let scale = (if (top > bottom) { top } else { bottom }) / 127.0f32;
  let inv = if (scale > 0.0f32) { 1.0f32 / scale } else { 0.0f32 };
  return (with_leasts(with_leasts(out, to + 2, low, d, least, inv), to + 18, high, d, least, inv), scale);
}

// `out` with the blocks of 8 bits from the index `to` for `count` values
// of Q4_1 that start at the index `at` of `bytes`.
function least_blocks(own out: u8[], to: i32, bytes: [u8], at: i32, count: i32): u8[] {
  let scales = __alloc_f32(count / 32);
  for b in 0..count / 32 {
    let (next, scale) = least_block(out, to + 34 * b, bytes, at + 20 * b);
    out = next;
    scales = scales.with(b, scale);
  }
  let halves = __half_of(scales);
  for b in 0..count / 32 {
    if (scales[b] >= 0.0f32) {
      out = out.with(to + 34 * b, halves[2 * b]).with(to + 34 * b + 1, halves[2 * b + 1]);
    }
  }
  return out;
}

// `out` with the blocks of 8 bits from the index `to` for `count` values
// of Q6_K that start at the index `at` of `bytes`. The blocks have the
// bits that `tensor.blocks_of` gives for the values of `fill`. Each group
// of 32 values of a Q6_K block is one block of 8 bits. The 16 values of a
// half of a group have one scale, so their largest absolute value is that
// of their 6 bits.
function six_blocks(own out: u8[], to: i32, bytes: [u8], at: i32, count: i32): u8[] {
  let scales = __alloc_f32(count / 32);
  for b in 0..count / 256 {
    let from = at + 210 * b;
    let d = half_at(bytes, from + 208);
    for group in 0..8 {
      let half = group / 4;
      let g = group % 4;
      let low = from + 64 * half + 32 * (g % 2);
      let high = from + 128 + 32 * half;
      let first = d * (((bytes[from + 192 + 8 * half + 2 * g] as i32 ^ 128) - 128) as f32);
      let second = d * (((bytes[from + 193 + 8 * half + 2 * g] as i32 ^ 128) - 128) as f32);
      let v = sixes(bytes, low, g >= 2, high, g);
      let w = sixes(bytes, low + 16, g >= 2, high + 16, g);
      // A size that is not a number is not above 0, as in `tensor.blocks_of`.
      let one = first.abs() * (largest(__i8x16_abs(v)) as f32);
      let other = second.abs() * (largest(__i8x16_abs(w)) as f32);
      let most = if (one > 0.0f32) { one } else { 0.0f32 };
      let scale = (if (other > most) { other } else { most }) / 127.0f32;
      let inv = if (scale > 0.0f32) { 1.0f32 / scale } else { 0.0f32 };
      let block = 8 * b + group;
      scales = scales.with(block, scale);
      out = with_sixes(out, to + 34 * block + 2, v, first, inv);
      out = with_sixes(out, to + 34 * block + 18, w, second, inv);
    }
  }
  let halves = __half_of(scales);
  for block in 0..count / 32 {
    out = out.with(to + 34 * block, halves[2 * block]).with(to + 34 * block + 1, halves[2 * block + 1]);
  }
  return out;
}

// `out` with `count` values from the index `to`: the values of the type
// `kind` that start at the index `at` of `bytes`. A caller that reads a
// file in parts uses it for each part. For a type with blocks, a part is
// a number of blocks.
pub function fill(own out: f32[], to: i32, bytes: [u8], at: i32, count: i32, kind: Kind): f32[] {
  match (kind) {
    F32 => {
      return safetensors.fill(out, to, bytes, at, count, safetensors.F32);
    },
    F16 => {
      return safetensors.fill(out, to, bytes, at, count, safetensors.F16);
    },
    Q8 => {
      for b in 0..count / 32 {
        let from = at + 34 * b;
        let scale = half_at(bytes, from);
        for i in 0..32 {
          out = out.with(to + 32 * b + i, scale * (((bytes[from + 2 + i] as i32 ^ 128) - 128) as f32));
        }
      }
      return out;
    },
    Q4 => {
      for b in 0..count / 32 {
        out = fill_four(out, to + 32 * b, bytes, at + 18 * b);
      }
      return out;
    },
    Q4Least => {
      for b in 0..count / 32 {
        out = fill_least(out, to + 32 * b, bytes, at + 20 * b);
      }
      return out;
    },
    Q6 => {
      for b in 0..count / 256 {
        out = fill_six(out, to + 256 * b, bytes, at + 210 * b);
      }
      return out;
    }
  }
}

// The blocks of 8 bits for `count` values of the type `kind` that start
// at the index `at` of `bytes`. `count` is a multiple of 32 and of the
// values of a block of the type.
pub function blocks_from(bytes: [u8], at: i32, count: i32, kind: Kind): Result[u8[], Error] {
  if (count < 0 || count % 32 != 0) {
    return Err(Bad("number of values"));
  }
  return blocks_into(__alloc_u8(count / 32 * 34), 0, bytes, at, count, kind);
}

// `out` with the blocks of `blocks_from` from the index `to`. A program
// that reads a tensor in parts gives one array for all the parts.
pub function blocks_into(own out: u8[], to: i32, bytes: [u8], at: i32, count: i32, kind: Kind): Result[u8[], Error] {
  if (count < 0 || count % 32 != 0 || to < 0 || to + count / 32 * 34 > out.len()) {
    return Err(Bad("number of values"));
  }
  if let Q6 = kind {
    return if (count % 256 == 0) { Ok(six_blocks(out, to, bytes, at, count)) } else { Err(Bad("number of values")) };
  }
  if let Q4Least = kind {
    return Ok(least_blocks(out, to, bytes, at, count));
  }
  let Ok(blocks) = tensor.blocks_of(fill(__alloc_f32(count), 0, bytes, at, count, kind)) else {
    return Err(Bad("number of values"));
  };
  for i in 0..blocks.len() {
    out = out.with(to + i, blocks[i]);
  }
  return Ok(out);
}

// All the tensors of the file `bytes`, with the names of the file.
pub function tensors(bytes: [u8]): Result[safetensors.Tensors, Error] {
  let h = parse(bytes)?;
  let all: tensor.Tensor[] = [];
  for e in h.entries {
    let start = e.start as i32;
    if (e.keeps_blocks()) {
      let blocks: u8[] = [];
      all = all.append(e.kept(blocks.concat(bytes[start:start + e.size() as i32])));
    } else if (e.makes_blocks()) {
      all = all.append(tensor.of_blocks(e.shape, blocks_from(bytes, start, e.count, e.kind)?));
    } else {
      all = all.append(tensor.of(e.shape, fill(__alloc_f32(e.count), 0, bytes, start, e.count, e.kind)));
    }
  }
  return Ok(safetensors.Tensors { places: h.places, tensors: all });
}
```

### `names`

The names of the file are the names of `llama.cpp`. The names of the checkpoint are the names of the `transformers` library, which `std/ai/decoder` reads.

```fern
<<names>>=
// The name in a file and the name in a checkpoint, for a tensor of the
// model and for a tensor of a block.
const WHOLE: string[] = ["token_embd.weight", "model.embed_tokens.weight", "output_norm.weight", "model.norm.weight", "output.weight", "lm_head.weight"];

const IN_BLOCK: string[] = ["attn_q.weight", "self_attn.q_proj.weight", "attn_k.weight", "self_attn.k_proj.weight", "attn_v.weight", "self_attn.v_proj.weight", "attn_output.weight", "self_attn.o_proj.weight", "attn_q_norm.weight", "self_attn.q_norm.weight", "attn_k_norm.weight", "self_attn.k_norm.weight", "attn_norm.weight", "input_layernorm.weight", "ffn_norm.weight", "post_attention_layernorm.weight", "ffn_gate.weight", "mlp.gate_proj.weight", "ffn_up.weight", "mlp.up_proj.weight", "ffn_down.weight", "mlp.down_proj.weight"];

// The second text of the pair of `pairs` that has `name` first.
function paired(pairs: string[], name: string): Option[string] {
  let i = 0;
  while (i + 1 < pairs.len()) {
    if (pairs[i] == name) {
      return Some(pairs[i + 1]);
    }
    i += 2;
  }
  return None;
}

// The name in a checkpoint of a decoder for the name `name` of a file.
// A name that the function does not know stays as it is.
pub function model_name(name: string): string {
  let Some(whole) = paired(WHOLE, name) else {
    let Some(rest) = name.strip_prefix("blk.") else {
      return name;
    };
    let Some((block, part)) = rest.split_once(".") else {
      return name;
    };
    let Some(known) = paired(IN_BLOCK, part) else {
      return name;
    };
    return "model.layers." + block + "." + known;
  };
  return whole;
}
```

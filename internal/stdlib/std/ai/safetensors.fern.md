# Safetensors files

This module reads the tensors of a safetensors file.

## Model

A safetensors file has three parts: the length of its header in 8 bytes, the header as JSON text, and the data of the tensors. `parse` reads the first two parts and checks each tensor entry against the length of the file. It reads no tensor data. `read` gives the values of one tensor as 32-bit floats. `tensors` and `load` give all the tensors.

The module reads tensors of F32 and of BF16. A BF16 value is the high 16 bits of an F32 value.

## Contracts

`parse` returns an error for a file that is not correct, and it does not stop the program. Each byte range must be inside the file, must have the size of its shape, and must not overlap a different range. The `__metadata__` entry is not a tensor.

`read` needs the bytes of the file that `parse` read. It returns `Truncated` when the view is shorter than the range of the entry.

`tensors` gives all the tensors of a file that is in memory. `load` gives all the tensors of a file at a path. `load` reads the file in order, one part at a time. Thus the process does not hold the bytes of the file and the values together. For a file that becomes shorter during the read, `load` returns `Truncated`. It does not read bytes that a file gets after its last tensor.

An offset is an `i32`. A tensor that starts or ends after 2 GiB gives `Outside`.

## Executable example

```fern test name=std-ai-safetensors-example
import "std/ai/safetensors";

function main(): i32 {
  let head = "{\"w\":{\"dtype\":\"F32\",\"shape\":[2],\"data_offsets\":[0,8]}}";
  let file: u8[] = [head.len() as u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
  file = file.concat(head.as_bytes());
  // 1.0 and -2.0, each as 4 bytes with the low byte first.
  file = file.concat([0u8, 0u8, 128u8, 63u8, 0u8, 0u8, 0u8, 192u8]);
  let Ok(header) = safetensors.parse(file) else { return 1; };
  let Some(w) = header.find("w") else { return 2; };
  if (w.shape.len() != 1 || w.shape[0] != 2) { return 3; }
  let Ok(values) = safetensors.read(file, w) else { return 4; };
  if (values.len() != 2 || values[0] != 1.0f32 || values[1] != -2.0f32) { return 5; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<dtypes>>

<<errors>>

<<header>>

<<entry fields>>

<<parse>>

<<read>>

<<tensors>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads the tensors of a safetensors file.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "core/map";
import "std/ai/tensor";
import "std/binary";
import "std/i32";
import "std/io";
import "std/json";
import "std/utf8";
```

### `dtypes`

```fern
<<dtypes>>=
// The type of the values of a tensor in the file.
pub enum Dtype { F32, BF16 }

// The number of bytes of one value.
pub function (d: Dtype) width(): i32 {
  match (d) {
    F32 => {
      return 4;
    },
    BF16 => {
      return 2;
    }
  }
}

// The name of the dtype in the header of a file.
pub function (d: Dtype) name(): string {
  match (d) {
    F32 => {
      return "F32";
    },
    BF16 => {
      return "BF16";
    }
  }
}

function dtype_of(name: string): Option[Dtype] {
  if (name == "F32") {
    return Some(F32);
  }
  if (name == "BF16") {
    return Some(BF16);
  }
  return None;
}
```

### `errors`

```fern
<<errors>>=
// Why a file is not a safetensors file that this module reads. A case with
// one string has the name of the tensor.
pub enum Error {
  // The file has fewer than 8 bytes.
  TooShort,
  // The length of the header is more than the length of the file.
  HeaderLength,
  // The header is not a JSON object.
  HeaderNotJson,
  // The tensor does not have the field of the second string, or the field
  // has a wrong type.
  BadField(string, string),
  // The tensor has the dtype of the second string, which is not supported.
  Unsupported(string, string),
  // The byte range of the tensor is not inside the file.
  Outside(string),
  // The byte range of the tensor does not have the size of its shape.
  WrongSize(string),
  // The byte ranges of the two tensors overlap.
  Overlap(string, string),
  // The shape of the tensor has a negative extent, or too many values.
  BadShape(string),
  // The bytes are shorter than the byte range of the tensor.
  Truncated(string),
  // The program cannot open the file at the path of the string.
  CannotOpen(string),
}

// One arm for each case.
// fern-lint: allow cyclomatic-complexity
pub function (e: Error) message(): string {
  match (e) {
    TooShort => {
      return "safetensors: the file has fewer than 8 bytes";
    },
    HeaderLength => {
      return "safetensors: the header is longer than the file";
    },
    HeaderNotJson => {
      return "safetensors: the header is not a JSON object";
    },
    BadField(name, field) => {
      return "safetensors: the tensor " + name + " has no correct " + field;
    },
    Unsupported(name, dtype) => {
      return "safetensors: the tensor " + name + " has the dtype " + dtype + ", which is not supported";
    },
    Outside(name) => {
      return "safetensors: the data of the tensor " + name + " is not inside the file";
    },
    WrongSize(name) => {
      return "safetensors: the data of the tensor " + name + " does not have the size of its shape";
    },
    Overlap(a, b) => {
      return "safetensors: the data of the tensors " + a + " and " + b + " overlap";
    },
    BadShape(name) => {
      return "safetensors: the tensor " + name + " has a shape that is not correct";
    },
    Truncated(name) => {
      return "safetensors: the bytes do not have the data of the tensor " + name;
    },
    CannotOpen(path) => {
      return "safetensors: the program cannot open " + path;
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
pub struct Entry { name: string, dtype: Dtype, shape: i32[], start: i32, count: i32 }

// The number of bytes of the tensor in the file.
pub function (e: Entry) size(): i32 {
  return e.count * e.dtype.width();
}

// The tensors of a file, in the order of their data.
pub struct Header { entries: Entry[], places: Map[string, i32] }

// The number of tensors.
pub function (h: Header) len(): i32 {
  return h.entries.len();
}

// The tensor with the name `name`.
pub function (h: Header) find(name: string): Option[Entry] {
  match (h.places.get(name)) {
    Some(at) => {
      return Some(h.entries[at]);
    },
    None => {
      return None;
    }
  }
}
```

### `entry fields`

```fern
<<entry fields>>=
function whole(v: json.JsonValue): Option[i32] {
  let json.JNumber(text) = v else {
    return None;
  };
  let Ok(n) = i32.parse_i32(text) else {
    return None;
  };
  return Some(n);
}

function wholes(v: json.JsonValue): Option[i32[]] {
  let json.JArray(items) = v else {
    return None;
  };
  let out: i32[] = [];
  for item in items {
    out = out.append(whole(item)?);
  }
  return Some(out);
}

// The number of values of the shape `shape`, when each value has `width`
// bytes. None for a negative extent, and for more bytes than an i32 holds.
function count_of(shape: i32[], width: i32): Option[i32] {
  let most = 2147483647 / width;
  let n = 1;
  for extent in shape {
    if (extent < 0 || extent != 0 && n > most / extent) {
      return None;
    }
    n *= extent;
  }
  return Some(n);
}

function dtype_field(name: string, fields: json.JsonObject): Result[Dtype, Error] {
  let Some(json.JString(kind)) = fields.get("dtype") else {
    return Err(BadField(name, "dtype"));
  };
  let Some(dtype) = dtype_of(kind) else {
    return Err(Unsupported(name, kind));
  };
  return Ok(dtype);
}

function shape_field(name: string, fields: json.JsonObject): Result[i32[], Error] {
  let Some(value) = fields.get("shape") else {
    return Err(BadField(name, "shape"));
  };
  let Some(shape) = wholes(value) else {
    return Err(BadField(name, "shape"));
  };
  return Ok(shape);
}

// An offset that an i32 does not hold is after the end of each file that a
// view can hold.
function offset(name: string, value: json.JsonValue): Result[i32, Error] {
  let json.JNumber(_) = value else {
    return Err(BadField(name, "data_offsets"));
  };
  let Some(n) = whole(value) else {
    return Err(Outside(name));
  };
  return Ok(n);
}

function span_field(name: string, fields: json.JsonObject): Result[(i32, i32), Error] {
  let Some(json.JArray(span)) = fields.get("data_offsets") else {
    return Err(BadField(name, "data_offsets"));
  };
  if (span.len() != 2) {
    return Err(BadField(name, "data_offsets"));
  }
  return Ok((offset(name, span[0])?, offset(name, span[1])?));
}

// The entry of the tensor `name`. `data` is the index of the first byte
// after the header, and `end` is the length of the file.
function entry_of(name: string, value: json.JsonValue, data: i32, end: i32): Result[Entry, Error] {
  let json.JObject(fields) = value else {
    return Err(BadField(name, "entry"));
  };
  let dtype = dtype_field(name, fields)?;
  let shape = shape_field(name, fields)?;
  let (from, to) = span_field(name, fields)?;
  let Some(count) = count_of(shape, dtype.width()) else {
    return Err(BadShape(name));
  };
  if (from < 0 || to < from || to > end - data) {
    return Err(Outside(name));
  }
  if (to - from != count * dtype.width()) {
    return Err(WrongSize(name));
  }
  return Ok(Entry { name: name, dtype: dtype, shape: shape, start: data + from, count: count });
}
```

### `parse`

```fern
<<parse>>=
function by_start(a: Entry, b: Entry): i32 {
  if (a.start != b.start) {
    return a.start - b.start;
  }
  return a.size() - b.size();
}

// The JSON object of the header bytes `head`.
function fields_of(head: [u8]): Result[json.JsonObject, Error] {
  let Ok(text) = utf8.from_bytes(head) else {
    return Err(HeaderNotJson);
  };
  let Ok(json.JObject(fields)) = json.parse(text) else {
    return Err(HeaderNotJson);
  };
  return Ok(fields);
}

// The header with the fields `fields`, for a file of `end` bytes whose
// data starts at the index `data`.
function header_of(fields: json.JsonObject, data: i32, end: i32): Result[Header, Error] {
  let found: Entry[] = [];
  for (name, value) in fields.entries() {
    if (name == "__metadata__") {
      continue;
    }
    found = found.append(entry_of(name, value, data, end)?);
  }
  let entries = cmp.sort_by(found, by_start);
  let places: Map[string, i32] = Map { };
  for i in 0..entries.len() {
    // A tensor with no values has an empty range, which overlaps nothing.
    if (i > 0 && entries[i].size() > 0 && entries[i - 1].start + entries[i - 1].size() > entries[i].start) {
      return Err(Overlap(entries[i - 1].name, entries[i].name));
    }
    places = places.insert(entries[i].name, i);
  }
  return Ok(Header { entries: entries, places: places });
}

// The header of the file `bytes`. It reads no data of a tensor.
pub function parse(bytes: [u8]): Result[Header, Error] {
  let Ok(size) = binary.read_u64_le(bytes, 0) else {
    return Err(TooShort);
  };
  if (size > (bytes.len() - 8) as u64) {
    return Err(HeaderLength);
  }
  let data = 8 + size as i32;
  let head: u8[] = [];
  for i in 8..data {
    head = head.append(bytes[i]);
  }
  return header_of(fields_of(head)?, data, bytes.len());
}
```

### `read`

```fern
<<read>>=
// `out` with `count` values from the index `to`: the values of the dtype
// `dtype` that start at the index `at` of `bytes`.
function filled(own out: f32[], to: i32, bytes: [u8], at: i32, count: i32, dtype: Dtype): f32[] {
  match (dtype) {
    F32 => {
      for i in 0..count {
        let b = at + 4 * i;
        out = out.with(to + i, f32_from_bits(bytes[b] as i32 | bytes[b + 1] as i32 << 8 | bytes[b + 2] as i32 << 16 | bytes[b + 3] as i32 << 24));
      }
    },
    BF16 => {
      for i in 0..count {
        let b = at + 2 * i;
        out = out.with(to + i, f32_from_bits(bytes[b] as i32 << 16 | bytes[b + 1] as i32 << 24));
      }
    }
  }
  return out;
}

// The values of the tensor `e` of the file `bytes`, in row-major order.
pub function read(bytes: [u8], e: Entry): Result[f32[], Error] {
  if (e.start < 0 || e.count < 0 || e.start > bytes.len() || e.size() > bytes.len() - e.start) {
    return Err(Truncated(e.name));
  }
  return Ok(filled(__alloc_f32(e.count), 0, bytes, e.start, e.count, e.dtype));
}
```

### `tensors`

`load` reads the file in order, one part of 1 MiB at a time. The process does not hold the bytes of the file and the values of the tensors together.

```fern
<<tensors>>=
// All the tensors of a file, with their values.
pub struct Tensors { places: Map[string, i32], tensors: tensor.Tensor[] }

// The number of tensors.
pub function (t: Tensors) len(): i32 {
  return t.tensors.len();
}

// The tensor with the name `name`.
pub function (t: Tensors) find(name: string): Option[tensor.Tensor] {
  let Some(i) = t.places.get(name) else {
    return None;
  };
  return Some(t.tensors[i]);
}

// The tensors of the file `bytes`.
pub function tensors(bytes: [u8]): Result[Tensors, Error] {
  let h = parse(bytes)?;
  let all: tensor.Tensor[] = [];
  for e in h.entries {
    all = all.append(tensor.Tensor { shape: e.shape, data: read(bytes, e)? });
  }
  return Ok(Tensors { places: h.places, tensors: all });
}

// The specification of the format has this limit for the header.
const HEADER_LIMIT: u64 = 100000000u64;

const PART: i32 = 1048576;

function part(r: Reader, count: i32, name: string): Result[u8[], Error] {
  match (io.read_up_to(r, count)) {
    Ok(bytes) => {
      if (bytes.len() < count) {
        return Err(Truncated(name));
      }
      return Ok(bytes);
    },
    Err(_) => {
      return Err(Truncated(name));
    }
  }
}

// The header of the file that `r` reads from its start, and the index of
// the first byte after the header.
function header_from(r: Reader): Result[(Header, i32), Error] {
  let Ok(first) = io.read_up_to(r, 8) else {
    return Err(TooShort);
  };
  let Ok(size) = binary.read_u64_le(first, 0) else {
    return Err(TooShort);
  };
  if (size > HEADER_LIMIT) {
    return Err(HeaderLength);
  }
  let Ok(head) = io.read_up_to(r, size as i32) else {
    return Err(HeaderLength);
  };
  if (head.len() < size as i32) {
    return Err(HeaderLength);
  }
  let data = 8 + size as i32;
  return Ok((header_of(fields_of(head)?, data, 2147483647)?, data));
}

// Reads and drops `count` bytes.
function skip(r: Reader, count: i32, name: string): Result[void, Error] {
  let left = count;
  while (left > 0) {
    let want = left.min(PART);
    part(r, want, name)?;
    left -= want;
  }
  return Ok(());
}

// The values of the tensor `e`, which starts where `r` is.
function values_from(r: Reader, e: Entry): Result[f32[], Error] {
  let out = __alloc_f32(e.count);
  let done = 0;
  while (done < e.count) {
    let count = (e.count - done).min(PART / e.dtype.width());
    let bytes = part(r, count * e.dtype.width(), e.name)?;
    out = filled(out, done, bytes, 0, count, e.dtype);
    done += count;
  }
  return Ok(out);
}

function tensors_from(r: Reader): Result[Tensors, Error] {
  let (h, data) = header_from(r)?;
  let at = data;
  let all: tensor.Tensor[] = [];
  for e in h.entries {
    if (e.size() > 0) {
      skip(r, e.start - at, e.name)?;
      at = e.start + e.size();
    }
    all = all.append(tensor.Tensor { shape: e.shape, data: values_from(r, e)? });
  }
  return Ok(Tensors { places: h.places, tensors: all });
}

// The tensors of the file at `path`. A file that becomes shorter during
// the read gives `Truncated`.
pub function load(path: string): Result[Tensors, Error] {
  let Ok(r) = open_reader(path) else {
    return Err(CannotOpen(path));
  };
  let out = tensors_from(r);
  r.close();
  return out;
}
```

# Fixed-width integer fields

This module reads and writes fixed-width integers in network byte order and in little-endian order.

## Model

The byte append helpers construct owned buffers. A `_be` function uses network byte order, with the most significant byte first. A `_le` function puts the least significant byte first, as x86-64, arm64 and most boot protocols do.

## Contracts

Readers borrow a byte view. The two kinds of reader differ at the end of the view.

- A `read_` function returns `OutOfBounds` for a field that is not complete. Use it when the caller does not know that the field is there.
- An `_at` function traps on such a field. Use it after one test of the length, for the fields of a fixed header. The compiler then reads each field as one word.

## Executable example

```fern test name=std-binary-example
import "std/binary";

function main(): i32 {
  let bytes = binary.append_u32_be([], 0x01020304 as u32);
  let Ok(value) = binary.read_u32_be(bytes, 0) else { return 1; };
  if (value != 0x01020304 as u32 || bytes[0] != 1 as u8) { return 2; }
  let little = binary.append_u32_le([], 0x01020304 as u32);
  let Ok(same) = binary.read_u32_le(little, 0) else { return 3; };
  if (same != value || little[0] != 4 as u8) { return 4; }
  if (bytes.len() < 4 || binary.u16_be_at(bytes, 2) != 0x0304 as u16) { return 5; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum DecodeError>>

<<4 pub function (e: DecodeError) message(): string>>

<<5 impl error.Error for DecodeError>>

<<6 pub function append_bytes(own output: u8[], bytes: [u8]): u8[]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes fixed-width integers in network byte order and
// in little-endian order.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
import "core/error";
import "std/array";
```

### `3 pub enum DecodeError`

```fern
<<3 pub enum DecodeError>>=
pub enum DecodeError { OutOfBounds }
```

### `4 pub function (e: DecodeError) message(): string`

```fern
<<4 pub function (e: DecodeError) message(): string>>=
pub function (e: DecodeError) message(): string {
  "integer field is outside the byte view"
}

pub function (e: DecodeError) to_string(): string {
  e.message()
}
```

### `5 impl error.Error for DecodeError`

```fern
<<5 impl error.Error for DecodeError>>=
impl error.Error for DecodeError {}

impl cmp.Display for DecodeError {}
```

### `6 pub function append_bytes(own output: u8[], bytes: [u8]): u8[]`

```fern
<<6 pub function append_bytes(own output: u8[], bytes: [u8]): u8[]>>=
pub function append_bytes(own output: u8[], bytes: [u8]): u8[] {
  output.concat(bytes)
}

pub function append_u32_be(own output: u8[], value: u32): u8[] {
  output = output.append((value >> 24) as u8);
  output = output.append((value >> 16 & 255) as u8);
  output = output.append((value >> 8 & 255) as u8);
  output.append((value & 255) as u8)
}

pub function append_u64_be(own output: u8[], value: u64): u8[] {
  output = append_u32_be(output, (value >> 32) as u32);
  append_u32_be(output, value as u32)
}

/// The integer in the two bytes from `at`, in network byte order.
/// Traps when a byte is outside the view.
pub function u16_be_at(input: [u8], at: i32): u16 {
  input[at] as u16 << 8 | input[at + 1] as u16
}

/// The integer in the four bytes from `at`, in network byte order.
/// Traps when a byte is outside the view.
pub function u32_be_at(input: [u8], at: i32): u32 {
  input[at] as u32 << 24 | input[at + 1] as u32 << 16 | input[at + 2] as u32 << 8 | input[at + 3] as u32
}

/// The integer in the eight bytes from `at`, in network byte order.
/// Traps when a byte is outside the view.
pub function u64_be_at(input: [u8], at: i32): u64 {
  input[at] as u64 << 56 | input[at + 1] as u64 << 48 | input[at + 2] as u64 << 40
    | input[at + 3] as u64 << 32 | input[at + 4] as u64 << 24 | input[at + 5] as u64 << 16
    | input[at + 6] as u64 << 8 | input[at + 7] as u64
}

/// The integer in the two bytes from `at`, in little-endian order.
/// Traps when a byte is outside the view.
pub function u16_le_at(input: [u8], at: i32): u16 {
  input[at + 1] as u16 << 8 | input[at] as u16
}

/// The integer in the four bytes from `at`, in little-endian order.
/// Traps when a byte is outside the view.
pub function u32_le_at(input: [u8], at: i32): u32 {
  input[at + 3] as u32 << 24 | input[at + 2] as u32 << 16 | input[at + 1] as u32 << 8 | input[at] as u32
}

/// The integer in the eight bytes from `at`, in little-endian order.
/// Traps when a byte is outside the view.
pub function u64_le_at(input: [u8], at: i32): u64 {
  input[at + 7] as u64 << 56 | input[at + 6] as u64 << 48 | input[at + 5] as u64 << 40
    | input[at + 4] as u64 << 32 | input[at + 3] as u64 << 24 | input[at + 2] as u64 << 16
    | input[at + 1] as u64 << 8 | input[at] as u64
}

pub function read_u32_be(input: [u8], offset: i32): Result[u32, DecodeError] {
  if offset < 0 || input.len() < 4 || offset > input.len() - 4 {
    return Err(OutOfBounds);
  }
  Ok(input[offset] as u32 << 24 | input[offset + 1] as u32 << 16
    | input[offset + 2] as u32 << 8 | input[offset + 3] as u32)
}

pub function read_u64_be(input: [u8], offset: i32): Result[u64, DecodeError] {
  if offset < 0 || input.len() < 8 || offset > input.len() - 8 {
    return Err(OutOfBounds);
  }
  let high: u32 = read_u32_be(input, offset)?;
  let low: u32 = read_u32_be(input, offset + 4)?;
  Ok(high as u64 << 32 | low as u64)
}

pub function append_u32_le(own output: u8[], value: u32): u8[] {
  output = output.append((value & 255) as u8);
  output = output.append((value >> 8 & 255) as u8);
  output = output.append((value >> 16 & 255) as u8);
  output.append((value >> 24) as u8)
}

pub function append_u64_le(own output: u8[], value: u64): u8[] {
  output = append_u32_le(output, value as u32);
  append_u32_le(output, (value >> 32) as u32)
}

pub function read_u32_le(input: [u8], offset: i32): Result[u32, DecodeError] {
  if offset < 0 || input.len() < 4 || offset > input.len() - 4 {
    return Err(OutOfBounds);
  }
  Ok(input[offset + 3] as u32 << 24 | input[offset + 2] as u32 << 16
    | input[offset + 1] as u32 << 8 | input[offset] as u32)
}

pub function read_u64_le(input: [u8], offset: i32): Result[u64, DecodeError] {
  if offset < 0 || input.len() < 8 || offset > input.len() - 8 {
    return Err(OutOfBounds);
  }
  let low: u32 = read_u32_le(input, offset)?;
  let high: u32 = read_u32_le(input, offset + 4)?;
  Ok(high as u64 << 32 | low as u64)
}

pub function append_u16_be(own output: u8[], value: u16): u8[] {
  output = output.append((value >> 8) as u8);
  output.append((value & 255) as u8)
}

pub function read_u16_be(input: [u8], offset: i32): Result[u16, DecodeError] {
  if offset < 0 || input.len() < 2 || offset > input.len() - 2 {
    return Err(OutOfBounds);
  }
  Ok(input[offset] as u16 << 8 | input[offset + 1] as u16)
}

pub function append_u16_le(own output: u8[], value: u16): u8[] {
  output = output.append((value & 255) as u8);
  output.append((value >> 8) as u8)
}

pub function read_u16_le(input: [u8], offset: i32): Result[u16, DecodeError] {
  if offset < 0 || input.len() < 2 || offset > input.len() - 2 {
    return Err(OutOfBounds);
  }
  Ok(input[offset + 1] as u16 << 8 | input[offset] as u16)
}
```

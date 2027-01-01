# The text and byte builder

This module gives a builder: a block of bytes that grows as a program appends to it.

## Model

`new` makes a `Builder`. Each `push` method appends to it in place, so a loop that appends many parts copies each byte one time. `take` and `take_bytes` give the contents and leave the builder empty, and the program can use the builder again.

A `Builder` is a reference to one block. A copy of the value is a second reference to the same block, so an append through one copy shows through the other.

## Contracts

The builder owns its memory and frees it when the last reference goes. A program cannot make a `Builder` from a number, cannot free it and cannot use it after the free.

A range is a pair of byte offsets, the first inclusive and the second exclusive. A range of text that is not in the text stops the program. A range of bytes gives the part of it that is in the bytes.

`take` gives the bytes as text. Text is UTF-8, so U+FFFD replaces a part that is not UTF-8. A program that appends such bytes uses `take_bytes` to keep them.

## Executable example

```fern test name=std-builder-example
import "std/builder";

function main(): i32 {
  let b = builder.new(16);
  b.push("id=");
  b.push_decimal(42 as u64);
  b.push_byte(59);
  if b.len() != 6 { return 1; }
  if b.take() != "id=42;" { return 2; }
  if b.len() != 0 { return 3; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module gives a builder of text and bytes that grows in place.

import "core/mem";

<<the builder>>

<<the appends>>

<<the appends through a table>>

<<the appends of base 64 and base 32>>

<<the contents>>
```

### The builder

```fern
<<the builder>>=
// A block of bytes that grows as a program appends to it. A copy of the
// value refers to the same block.
pub opaque struct Builder { handle: usize }

impl mem.Drop for Builder {
  function (self: Builder) drop(): () {
    buf_free(self.handle);
  }
}

// An empty builder with room for `capacity` bytes. The builder grows when
// the contents need more.
pub function new(capacity: i32): Builder {
  Builder { handle: buf_new(capacity) }
}

// The handle, for a builtin of the standard library that reads a builder.
pub(package) function (b: Builder) raw(): usize {
  b.handle
}
```

### The appends

```fern
<<the appends>>=
// Appends `text`.
pub function (b: Builder) push(text: string): () {
  buf_push(b.handle, text);
}

// Appends the bytes of `text` from `start` to `end`.
pub function (b: Builder) push_range(text: string, start: i32, end: i32): () {
  buf_push_range(b.handle, text, start, end);
}

// Appends one byte, the low 8 bits of `byte`.
pub function (b: Builder) push_byte(byte: i32): () {
  buf_push_byte(b.handle, byte);
}

// Appends each byte of `bytes`.
pub function (b: Builder) push_bytes(bytes: u8[]): () {
  buf_push_bytes_range(b.handle, bytes, 0, bytes.len());
}

// Appends the bytes of `bytes` from `start` to `end`. The range stops at
// the ends of `bytes`.
pub function (b: Builder) push_bytes_range(bytes: u8[], start: i32, end: i32): () {
  buf_push_bytes_range(b.handle, bytes, start, end);
}

// Appends the decimal digits of `n`.
pub function (b: Builder) push_decimal(n: u64): () {
  buf_push_decimal(b.handle, n);
}

// Appends the 8 bytes of `n`, the low byte first.
pub function (b: Builder) push_u64(n: u64): () {
  buf_push_u64(b.handle, n);
}
```

### The appends through a table

A table changes each byte as the builder appends it. One call does the work of a loop that appends one byte at a time.

```fern
<<the appends through a table>>=
// Appends `table[c]` for each byte `c` of `text`. A byte that `table` has no
// entry for is appended as it is.
pub function (b: Builder) push_mapped(text: string, table: u8[]): () {
  buf_push_mapped(b.handle, text, table);
}

// The same as `push_mapped`, for bytes.
pub function (b: Builder) push_bytes_mapped(bytes: u8[], table: u8[]): () {
  buf_push_bytes_mapped(b.handle, bytes, table);
}

// Appends each byte `c` of `text` for which `drop[c]` is 0. A byte that
// `drop` has no entry for is appended.
pub function (b: Builder) push_filtered(text: string, drop: u8[]): () {
  buf_push_filtered(b.handle, text, drop);
}

// The same as `push_filtered`, for bytes.
pub function (b: Builder) push_bytes_filtered(bytes: u8[], drop: u8[]): () {
  buf_push_bytes_filtered(b.handle, bytes, drop);
}

// Appends a sequence of 0 to 7 bytes for each byte `c` of `text`. The entry
// of `c` is the 8 bytes of `table` from `c * 8`: a count, then the sequence.
// A byte that `table` has no entry for is appended as it is.
pub function (b: Builder) push_expanded(text: string, table: u8[]): () {
  buf_push_expanded(b.handle, text, table);
}

// The same as `push_expanded`, for bytes.
pub function (b: Builder) push_bytes_expanded(bytes: [u8], table: u8[]): () {
  buf_push_bytes_expanded(b.handle, bytes, table);
}
```

### The appends of base 64 and base 32

These methods do each complete group of a range. A last group that is not complete stays for the caller. The range stops at the ends of `bytes`.

```fern
<<the appends of base 64 and base 32>>=
// Appends 4 characters of `alphabet` for each complete group of 3 bytes of
// `bytes` from `start` to `end`. An `alphabet` of less than 64 bytes stops
// the program.
pub function (b: Builder) push_base64(bytes: u8[], start: i32, end: i32, alphabet: u8[]): () {
  buf_push_base64(b.handle, bytes, start, end, alphabet);
}

// Appends 8 characters of `alphabet` for each complete group of 5 bytes of
// `bytes` from `start` to `end`. An `alphabet` of less than 32 bytes stops
// the program.
pub function (b: Builder) push_base32(bytes: u8[], start: i32, end: i32, alphabet: u8[]): () {
  buf_push_base32(b.handle, bytes, start, end, alphabet);
}

// Appends 5 bytes for each complete group of 8 characters of `bytes` from
// `start` to `end`. It stops at the first group that has a character of no
// value. The result is the offset after the last group that it decoded.
// `ranges` holds 4 bytes that give two runs of the alphabet. Bytes 0 and 1
// are the first character and the length of the run that starts at value 0.
// Bytes 2 and 3 are the same for the run of the values that follow.
pub function (b: Builder) decode_base32(bytes: u8[], start: i32, end: i32, ranges: u8[]): i32 {
  buf_decode_base32(b.handle, bytes, start, end, ranges)
}
```

### The contents

```fern
<<the contents>>=
// The number of bytes in the builder.
pub function (b: Builder) len(): i32 {
  buf_len(b.handle)
}

// The contents as text, with U+FFFD for each part that is not UTF-8. The
// builder is empty after the call.
pub function (b: Builder) take(): string {
  buf_take(b.handle)
}

// The contents as bytes. The builder is empty after the call.
pub function (b: Builder) take_bytes(): u8[] {
  buf_take_bytes(b.handle)
}

// Makes the builder empty and keeps its memory.
pub function (b: Builder) clear(): () {
  buf_clear(b.handle);
}
```

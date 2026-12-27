# AAC SBR codewords and checksum

This module reads the integer fields and the Huffman codewords of an SBR payload.
`sbr` and `ps` use it.

`checksum` is the 10-bit CRC of an SBR payload: polynomial x^10 + x^9 + x^5 + x^4 + x + 1, initial value 0.

```fern
<<*>>=
// The integer fields, the Huffman codewords and the checksum of an SBR payload.
import "std/audio/aac/bits";
import "std/audio/aac/sbr_tables" as tab;
import "std/audio/pcm" as audio;

pub function read(input: [u8], reader: bits.Reader, count: i32): Result[(bits.Reader, i32), audio.AudioError] {
  let (next, value) = bits.read(input, reader, count)?;
  return Ok((next, value as i32));
}

// Read a byte count: four bits, and eight more bits when those give 15.
pub function size(input: [u8], at: bits.Reader): Result[(bits.Reader, i32), audio.AudioError] {
  let (reader, count) = read(input, at, 4)?;
  if (count == 15) {
    let (next, more) = read(input, reader, 8)?;
    reader = next;
    count += more;
  }
  return Ok((reader, count));
}

pub function huffman(input: [u8], reader: bits.Reader, book: i32): Result[(bits.Reader, i32), audio.AudioError] {
  let node = tab.HUFF_STARTS[book];
  for _ in 0..24 {
    let (next, bit) = bits.read(input, reader, 1)?;
    reader = next;
    let child = tab.HUFF_CHILDREN[2 * node + bit as i32];
    if (child < 0) {
      return Ok((reader, -child - 1 + tab.HUFF_OFFSETS[book]));
    }
    node = child;
  }
  return Err(audio.Header);
}

pub function checksum(input: [u8], reader: bits.Reader, count: i32): Result[i32, audio.AudioError] {
  let value = 0;
  for _ in 0..count {
    let (next, bit) = read(input, reader, 1)?;
    reader = next;
    let feedback = value >> 9 ^ bit;
    value = value << 1 & 1023;
    if (feedback == 1) {
      value ^= 563;
    }
  }
  return Ok(value);
}
```

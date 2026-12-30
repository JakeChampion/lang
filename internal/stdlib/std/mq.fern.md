# The MQ arithmetic decoder

This module has the arithmetic decoder that JBIG2 images and JPEG 2000 images share: the MQ decoder. `std/jbig2` and `std/jpeg2000` decode each of their bits with it.

## Model

The decoder keeps an interval and a code register. For each bit it divides the interval in two parts. The size of the smaller part comes from the state of the context. The part that the code register is in gives the bit. Then the state of the context changes: it moves to a smaller part after the more probable bit, and to a larger part after the less probable bit.

A context is one byte: twice the number of its state, and the more probable bit. A state has a number from 0 to 46. A caller keeps one byte for each of its contexts, and the bytes start at 0 unless the format gives a different state.

The decode of a bit has two paths. On the first path, the code register is in the larger part, and that part stays large. Then the bit is the more probable bit, and the context does not change. `step` has the other path: it makes the interval large again, takes bytes from the data, and gives the new context byte.

## Contracts

`begun` gives the registers at the start of a sequence of bytes: the code register, the count of the bits before the next byte, and the offset of the byte that the decoder took last. The interval starts at 0x8000.

`decoded` decodes one bit with the context `k` of an array of context bytes. It gives the array, the registers and the bit.

A caller with one context byte `v` in a local does the first path in its own loop. It subtracts `QE[v]` from the interval. The first path applies if `c >> 16` is not less than `QE[v]`, and the interval is 0x8000 or more. Then the bit is `v & 1`, and the caller subtracts `QE[v] << 16` from the code register. If not, the caller calls `step` with the interval after the subtraction. The result has the registers, the context byte and the bit.

After the byte 0xFF, a byte above 0x8F is a marker. A marker and the end of the data are the end of the code: the decoder takes 1 bits from there. No sequence of bytes is an error.

## Executable example

```fern test name=std-mq-example
import "std/mq";

// The first `count` bits of `data` with one context, 8 bits in a byte.
function bits(data: [u8], count: i32): u8[] {
  let out = __alloc_u8(count / 8);
  let (c, ct, at) = mq.begun(data, 0, data.len());
  let a = 0x8000;
  let v = 0;
  for k in 0..count {
    let qe = mq.QE[v];
    let bit = v & 1;
    a -= qe;
    if (c >> 16 >= qe as i64 && (a & 0x8000) != 0) {
      c -= qe as i64 << 16;
    } else {
      let n = mq.step(data, c, a, ct, at, data.len(), v, qe);
      c = n.c;
      a = n.a;
      ct = n.ct;
      at = n.at;
      v = n.v as i32;
      bit = n.bit;
    }
    out = out.with(k / 8, (out[k / 8] as i32 << 1 | bit) as u8);
  }
  return out;
}

function main(): i32 {
  let data: u8[] = [
    0x84, 0xc7, 0x3b, 0xfc, 0xe1, 0xa1, 0x43, 0x04, 0x02, 0x20, 0x00, 0x00, 0x41, 0x0d, 0xbb, 0x86,
    0xf4, 0x31, 0x7f, 0xff, 0x88, 0xff, 0x37, 0x47, 0x1a, 0xdb, 0x6a, 0xdf, 0xff, 0xac,
  ];
  let want: u8[] = [
    0x00, 0x02, 0x00, 0x51, 0x00, 0x00, 0x00, 0xc0, 0x03, 0x52, 0x87, 0x2a, 0xaa, 0xaa, 0xaa, 0xaa,
    0x82, 0xc0, 0x20, 0x00, 0xfc, 0xd7, 0x9e, 0xf6, 0xbf, 0x7f, 0xed, 0x90, 0x4f, 0x46, 0xa3, 0xbf,
  ];
  let got = bits(data, 256);
  for k in 0..32 {
    if (got[k] != want[k]) { return 1 + k; }
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module has the MQ arithmetic decoder of JBIG2 and JPEG 2000.

<<the tables>>

<<the bytes>>

<<the step>>
```

### `the tables`

```fern
<<the tables>>=
// For each context byte, the size of the smaller part of the interval.
pub const QE: i32[] = [
  0x5601, 0x5601, 0x3401, 0x3401, 0x1801, 0x1801, 0x0ac1, 0x0ac1, 0x0521, 0x0521, 0x0221, 0x0221, 0x5601, 0x5601, 0x5401, 0x5401,
  0x4801, 0x4801, 0x3801, 0x3801, 0x3001, 0x3001, 0x2401, 0x2401, 0x1c01, 0x1c01, 0x1601, 0x1601, 0x5601, 0x5601, 0x5401, 0x5401,
  0x5101, 0x5101, 0x4801, 0x4801, 0x3801, 0x3801, 0x3401, 0x3401, 0x3001, 0x3001, 0x2801, 0x2801, 0x2401, 0x2401, 0x2201, 0x2201,
  0x1c01, 0x1c01, 0x1801, 0x1801, 0x1601, 0x1601, 0x1401, 0x1401, 0x1201, 0x1201, 0x1101, 0x1101, 0x0ac1, 0x0ac1, 0x09c1, 0x09c1,
  0x08a1, 0x08a1, 0x0521, 0x0521, 0x0441, 0x0441, 0x02a1, 0x02a1, 0x0221, 0x0221, 0x0141, 0x0141, 0x0111, 0x0111, 0x0085, 0x0085,
  0x0049, 0x0049, 0x0025, 0x0025, 0x0015, 0x0015, 0x0009, 0x0009, 0x0005, 0x0005, 0x0001, 0x0001, 0x5601, 0x5601,
];

// For each context byte, the context byte after the more probable bit.
pub const AFTER_MORE: u8[] = [
  2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 76, 77, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 58, 59, 30, 31, 32, 33,
  34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 64, 65,
  66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81, 82, 83, 84, 85, 86, 87, 88, 89, 90, 91, 90, 91, 92, 93,
];

// For each context byte, the context byte after the less probable bit.
pub const AFTER_LESS: u8[] = [
  3, 2, 12, 13, 18, 19, 24, 25, 58, 59, 66, 67, 13, 12, 28, 29, 28, 29, 28, 29, 34, 35, 36, 37, 40, 41, 42, 43, 29, 28, 28, 29,
  30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59,
  60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81, 82, 83, 84, 85, 86, 87, 92, 93,
];
```

### `the bytes`

```fern
<<the bytes>>=
// The byte at `at`, or 0xFF from `end`: after the end of the code, the
// decoder takes 1 bits.
pub function byte_at(data: [u8], at: i32, end: i32): i64 {
  return if (at < end) { data[at] as i64 } else { 0xffi64 };
}

// The code register `c` with the byte after the byte at `at`, the count
// of the new bits, and the offset of that byte. After the byte 0xFF, a
// byte above 0x8F is a marker: that is the end of the code, and the
// decoder takes 1 bits.
pub function fed(data: [u8], c: i64, at: i32, end: i32): (i64, i32, i32) {
  let next = byte_at(data, at + 1, end);
  if (byte_at(data, at, end) != 0xffi64) {
    return (c + (next << 8), 8, at + 1);
  }
  if (next > 0x8fi64) {
    return (c + 0xff00i64, 8, at);
  }
  return (c + (next << 9), 7, at + 1);
}

// The registers of a decoder at the byte `at` of `data`: the code
// register, the count of the bits before the next byte, and the offset
// of the byte that the decoder took last.
pub function begun(data: [u8], at: i32, end: i32): (i64, i32, i32) {
  let (c, ct, next) = fed(data, byte_at(data, at, end) << 16, at, end);
  return (c << 7, ct - 7, next);
}
```

### `the step`

```fern
<<the step>>=
// The registers of the decoder, a context byte and a bit.
pub struct Step { c: i64, a: i32, ct: i32, at: i32, v: u8, bit: i32 }

// The registers after a bit that makes the interval smaller than its
// least size, and the context byte after the bit. `a` is the interval
// less `qe`, and `v` is the context byte of the bit.
pub function step(data: [u8], code: i64, a: i32, count: i32, place: i32, end: i32, v: i32, qe: i32): Step {
  let lower = code >> 16 < qe as i64;
  let c = if (lower) { code } else { code - (qe as i64 << 16) };
  let less = lower != a < qe;
  let size = if (lower) { qe } else { a };
  let ct = count;
  let at = place;
  while ((size & 0x8000) == 0) {
    if (ct == 0) {
      let (more, bits, next) = fed(data, c, at, end);
      c = more;
      ct = bits;
      at = next;
    }
    size <<= 1;
    c <<= 1;
    ct -= 1;
  }
  return Step { c: c, a: size, ct: ct, at: at, v: if (less) { AFTER_LESS[v] } else { AFTER_MORE[v] }, bit: if (less) { 1 - (v & 1) } else { v & 1 } };
}

// The contexts, the registers and the bit after one decoded bit.
pub struct Bit { cx: u8[], c: i64, a: i32, ct: i32, at: i32, bit: i32 }

// What the decoder has after one bit with the context `k` of `cx`.
// `a` is the interval before the bit.
@inline
pub function decoded(data: [u8], own cx: u8[], k: i32, c: i64, a: i32, ct: i32, at: i32, end: i32): Bit {
  let v = cx[k] as i32;
  let qe = QE[v];
  let rest = a - qe;
  if (c >> 16 >= qe as i64 && (rest & 0x8000) != 0) {
    return Bit { cx: cx, c: c - (qe as i64 << 16), a: rest, ct: ct, at: at, bit: v & 1 };
  }
  let s = step(data, c, rest, ct, at, end, v, qe);
  return Bit { cx: cx.with(k, s.v), c: s.c, a: s.a, ct: s.ct, at: s.at, bit: s.bit };
}
```

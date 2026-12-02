# Digests, authentication codes, and key derivation

This module provides message digests, key derivation, and authentication codes.

MD5 and SHA-1, including the eight-lane `Sha1x8` API, have practical collisions. Use `sha256` or `sha256_new` when collision resistance is required.

## Model

Digest states are values. Every digest has the same surface: `<algorithm>_new()` builds a state, `update` borrows input bytes and returns the next state, and `finish` returns the owned digest bytes. The one-shot form is the algorithm's name, so `sha256(data)` is `sha256_new().update(data).finish()`. Generic code can use the `crypto.Digest` bound to update and finish any of these states. Hexadecimal text is `hex.encode` of the digest. `erase` consumes an owned array of any element type with a zero, such as `u8[]`, `u32[]` or `i64[]`, and zeroes its storage when that reference was the last one.

`hmac_sha256_key` and `hmac_sha384_key` return an `HmacKey`, which holds the hash state after each key pad. Use it when one key authenticates several messages or expands several HKDF outputs: `mac` and `hkdf_expand` then do not compress the key pads again.

## Contracts

PBKDF2-SHA256 requires at least one iteration and at least one output byte. Its error carries the rejected count or length. Before passing an iteration count from storage to `pbkdf2_sha256_verify`, the caller must enforce its own maximum work factor.

The one-shot SHAKE functions require a positive output length in bytes. They return `InvalidOutputLength` with the supplied length for lengths outside 1 through `MAX_OUTPUT_BYTES`. PBKDF2 uses the same output bound. For streaming SHAKE, `try_squeeze` accepts zero and returns a typed error for an invalid count. The tuple-returning `squeeze` returns empty output and preserves the reader position for an invalid count.

HKDF expansion and combined extraction/expansion return an error when the requested output is below one byte or above 255 hash blocks (8160 bytes for SHA-256 and 12240 for SHA-384). The error carries the requested length.

The same state must receive each returned update value. Authentication helpers compare codes without ordinary string equality. Generated digest cores remain in one generator-controlled chunk. `erase` takes an owned array, which the checker accepts only at its last use.

## Executable example

```fern test name=std-crypto-example
import "std/crypto";
import "std/hex";

function hash_parts[D: crypto.Digest](state: D, first: [u8], second: [u8]): u8[] {
  return state.update(first).update(second).finish();
}

function main(): i32 {
  let digest = hex.encode(hash_parts(crypto.sha256_new(), "a".as_bytes(), "bc".as_bytes()));
  if (digest != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<2 function __zero_u8(n: i32): u8[]>>

<<generated data 3>>

<<sha1 on eight lanes>>

<<sha256 on eight lanes>>

<<4 function __mac_digest(hlen: i32, msg: [u8]): u8[]>>

<<5 pub function hmac_sha256(key: [u8], msg: [u8]): u8[]>>

<<6 function __pbkdf2_core(pw: [u8], salt: [u8], iterations: i32, dk_len: i32): u8[]>>

<<7 pub function pbkdf2_sha256(password: [u8], salt: [u8], iterations: i32, dk_len: i32): Result[u8[], Pbkdf2Error]>>

<<8 function __hkdf_extract(hlen: i32, salt: [u8], ikm: [u8]): u8[]>>

<<9 pub function hkdf_sha256_extract(salt: [u8], ikm: [u8]): u8[]>>

<<10 pub struct Sha3>>

<<11 function __sponge(rate: i32, out_len: i32): Sha3>>

<<12 pub function sha3_224_new(): Sha3>>

<<13 function __sha3_blocks(st: Sha3, bs: [u8], from: i32, nblocks: i32): Sha3>>

<<14 function __lane_in(bs: [u8], at: i32, i: i32, lanes: i32): u64>>

<<15 pub function (h: Sha3) update(chunk: [u8]): Sha3>>

<<16 function __sha3_pad(h: Sha3, domain: u8): Sha3>>

<<17 pub function (h: Sha3) finish(): u8[]>>

<<18 function __sha3_out(st: Sha3, own out: u8[], n: i32): u8[]>>

<<19 pub function sha3_224(s: [u8]): u8[]>>

<<20 pub struct Shake>>

<<21 pub function shake128_new(): Shake>>

<<22 pub function erase[T: ops.Zero](own xs: T[]): void>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module provides message digests, key derivation, and authentication codes.
// MD5 and SHA-1 (including Sha1x8) have practical collisions.
// Use sha256 or sha256_new when collision resistance is required.
import "core/cmp";
import "core/error";
import "core/ops";

// An incremental message digest. Each update returns the next state.
pub trait Digest {
  function (self: Self) update(chunk: [u8]): Self;
  function (self: Self) finish(): u8[];
}

impl Digest for Md5 {}

impl Digest for Sha1 {}

impl Digest for Sha256 {}

impl Digest for Sha512 {}

impl Digest for Sm3 {}

impl Digest for Blake2b {}

impl Digest for Sha3 {}
```

### `2 function __zero_u8(n: i32): u8[]`

```fern
<<2 function __zero_u8(n: i32): u8[]>>=
function __zero_u8(n: i32): u8[] {
  let a = __alloc_u8(n);
  let i = 0;
  while (i < n) {
    a = a.with(i, 0 as u8);
    i += 1;
  }
  return a;
}

function __zero_u64(n: i32): u64[] {
  let a: u64[] = [];
  let i = 0;
  while (i < n) {
    a = a.append(0 as u64);
    i += 1;
  }
  return a;
}

function __put_be32(own d: u8[], at: i32, v: u32): u8[] {
  d = d.with(at, (v >> 24) as u8);
  d = d.with(at + 1, (v >> 16 & 255) as u8);
  d = d.with(at + 2, (v >> 8 & 255) as u8);
  d = d.with(at + 3, (v & 255) as u8);
  return d;
}

function __put_le32(own d: u8[], at: i32, v: u32): u8[] {
  d = d.with(at, (v & 255) as u8);
  d = d.with(at + 1, (v >> 8 & 255) as u8);
  d = d.with(at + 2, (v >> 16 & 255) as u8);
  d = d.with(at + 3, (v >> 24) as u8);
  return d;
}

function __get_le32(b: [u8], at: i32): u32 {
  return b[at] as u32 | b[at + 1] as u32 << 8 | b[at + 2] as u32 << 16 | b[at + 3] as u32 << 24;
}

function __put_be64(own d: u8[], at: i32, v: u64): u8[] {
  let i = 0;
  while (i < 8) {
    d = d.with(at + i, (v >> ((7 - i) * 8) as u64 & 255 as u64) as u8);
    i += 1;
  }
  return d;
}

function __put_le64(own d: u8[], at: i32, v: u64): u8[] {
  let i = 0;
  while (i < 8) {
    d = d.with(at + i, (v >> (i * 8) as u64 & 255 as u64) as u8);
    i += 1;
  }
  return d;
}
```

### `generated data 3`

The generator controls this chunk. Its boundary markers remain intact.

```fern
<<generated data 3>>=
// >>> generated by scripts/gen_digests.py — do not edit by hand

// === MD5 (RFC 1321) ===

// MD5 has practical collisions. Use SHA-256 when collision resistance is required.
pub struct Md5 {
  h0: u32,
  h1: u32,
  h2: u32,
  h3: u32,
  // The buffer holds 64 bytes. `buf_len` records the valid byte count.
  buf: u8[],
  buf_len: i32,
  total: u64,
  out_len: i32,
}

// MD5 has practical collisions. Use SHA-256 when collision resistance is required.
pub function md5_new(): Md5 {
  return Md5 {
    h0: 0x67452301, h1: 0xefcdab89, h2: 0x98badcfe, h3: 0x10325476,
    buf: __zero_u8(64), buf_len: 0, total: 0 as u64, out_len: 16,
  };
}

// __md5_blocks updates the state from `nblocks` blocks at byte `from`.
function __md5_blocks(st: Md5, bs: [u8], from: i32, nblocks: i32): Md5 {
  let a = st.h0;
  let b = st.h1;
  let c = st.h2;
  let d = st.h3;
  let x0 = 0;
  let x1 = 0;
  let x2 = 0;
  let x3 = 0;
  let x4 = 0;
  let x5 = 0;
  let x6 = 0;
  let x7 = 0;
  let x8 = 0;
  let x9 = 0;
  let x10 = 0;
  let x11 = 0;
  let x12 = 0;
  let x13 = 0;
  let x14 = 0;
  let x15 = 0;
  let off = from;
  let blk = 0;
  while (blk < nblocks) {
    x0 = bs[off] as u32 | bs[off + 1] as u32 << 8 | bs[off + 2] as u32 << 16 | bs[off + 3] as u32 << 24;
    x1 = bs[off + 4] as u32 | bs[off + 5] as u32 << 8 | bs[off + 6] as u32 << 16 | bs[off + 7] as u32 << 24;
    x2 = bs[off + 8] as u32 | bs[off + 9] as u32 << 8 | bs[off + 10] as u32 << 16 | bs[off + 11] as u32 << 24;
    x3 = bs[off + 12] as u32 | bs[off + 13] as u32 << 8 | bs[off + 14] as u32 << 16 | bs[off + 15] as u32 << 24;
    x4 = bs[off + 16] as u32 | bs[off + 17] as u32 << 8 | bs[off + 18] as u32 << 16 | bs[off + 19] as u32 << 24;
    x5 = bs[off + 20] as u32 | bs[off + 21] as u32 << 8 | bs[off + 22] as u32 << 16 | bs[off + 23] as u32 << 24;
    x6 = bs[off + 24] as u32 | bs[off + 25] as u32 << 8 | bs[off + 26] as u32 << 16 | bs[off + 27] as u32 << 24;
    x7 = bs[off + 28] as u32 | bs[off + 29] as u32 << 8 | bs[off + 30] as u32 << 16 | bs[off + 31] as u32 << 24;
    x8 = bs[off + 32] as u32 | bs[off + 33] as u32 << 8 | bs[off + 34] as u32 << 16 | bs[off + 35] as u32 << 24;
    x9 = bs[off + 36] as u32 | bs[off + 37] as u32 << 8 | bs[off + 38] as u32 << 16 | bs[off + 39] as u32 << 24;
    x10 = bs[off + 40] as u32 | bs[off + 41] as u32 << 8 | bs[off + 42] as u32 << 16 | bs[off + 43] as u32 << 24;
    x11 = bs[off + 44] as u32 | bs[off + 45] as u32 << 8 | bs[off + 46] as u32 << 16 | bs[off + 47] as u32 << 24;
    x12 = bs[off + 48] as u32 | bs[off + 49] as u32 << 8 | bs[off + 50] as u32 << 16 | bs[off + 51] as u32 << 24;
    x13 = bs[off + 52] as u32 | bs[off + 53] as u32 << 8 | bs[off + 54] as u32 << 16 | bs[off + 55] as u32 << 24;
    x14 = bs[off + 56] as u32 | bs[off + 57] as u32 << 8 | bs[off + 58] as u32 << 16 | bs[off + 59] as u32 << 24;
    x15 = bs[off + 60] as u32 | bs[off + 61] as u32 << 8 | bs[off + 62] as u32 << 16 | bs[off + 63] as u32 << 24;
    let aa = a;
    let bb = b;
    let cc = c;
    let dd = d;
    aa = bb + (aa + 0xd76aa478 + x0 + (dd ^ bb & (cc ^ dd)) >> 25 | aa + 0xd76aa478 + x0 + (dd ^ bb & (cc ^ dd)) << 7);
    dd = aa + (dd + 0xe8c7b756 + x1 + (cc ^ aa & (bb ^ cc)) >> 20 | dd + 0xe8c7b756 + x1 + (cc ^ aa & (bb ^ cc)) << 12);
    cc = dd + (cc + 0x242070db + x2 + (bb ^ dd & (aa ^ bb)) >> 15 | cc + 0x242070db + x2 + (bb ^ dd & (aa ^ bb)) << 17);
    bb = cc + (bb + 0xc1bdceee + x3 + (aa ^ cc & (dd ^ aa)) >> 10 | bb + 0xc1bdceee + x3 + (aa ^ cc & (dd ^ aa)) << 22);
    aa = bb + (aa + 0xf57c0faf + x4 + (dd ^ bb & (cc ^ dd)) >> 25 | aa + 0xf57c0faf + x4 + (dd ^ bb & (cc ^ dd)) << 7);
    dd = aa + (dd + 0x4787c62a + x5 + (cc ^ aa & (bb ^ cc)) >> 20 | dd + 0x4787c62a + x5 + (cc ^ aa & (bb ^ cc)) << 12);
    cc = dd + (cc + 0xa8304613 + x6 + (bb ^ dd & (aa ^ bb)) >> 15 | cc + 0xa8304613 + x6 + (bb ^ dd & (aa ^ bb)) << 17);
    bb = cc + (bb + 0xfd469501 + x7 + (aa ^ cc & (dd ^ aa)) >> 10 | bb + 0xfd469501 + x7 + (aa ^ cc & (dd ^ aa)) << 22);
    aa = bb + (aa + 0x698098d8 + x8 + (dd ^ bb & (cc ^ dd)) >> 25 | aa + 0x698098d8 + x8 + (dd ^ bb & (cc ^ dd)) << 7);
    dd = aa + (dd + 0x8b44f7af + x9 + (cc ^ aa & (bb ^ cc)) >> 20 | dd + 0x8b44f7af + x9 + (cc ^ aa & (bb ^ cc)) << 12);
    cc = dd + (cc + 0xffff5bb1 + x10 + (bb ^ dd & (aa ^ bb)) >> 15 | cc + 0xffff5bb1 + x10 + (bb ^ dd & (aa ^ bb)) << 17);
    bb = cc + (bb + 0x895cd7be + x11 + (aa ^ cc & (dd ^ aa)) >> 10 | bb + 0x895cd7be + x11 + (aa ^ cc & (dd ^ aa)) << 22);
    aa = bb + (aa + 0x6b901122 + x12 + (dd ^ bb & (cc ^ dd)) >> 25 | aa + 0x6b901122 + x12 + (dd ^ bb & (cc ^ dd)) << 7);
    dd = aa + (dd + 0xfd987193 + x13 + (cc ^ aa & (bb ^ cc)) >> 20 | dd + 0xfd987193 + x13 + (cc ^ aa & (bb ^ cc)) << 12);
    cc = dd + (cc + 0xa679438e + x14 + (bb ^ dd & (aa ^ bb)) >> 15 | cc + 0xa679438e + x14 + (bb ^ dd & (aa ^ bb)) << 17);
    bb = cc + (bb + 0x49b40821 + x15 + (aa ^ cc & (dd ^ aa)) >> 10 | bb + 0x49b40821 + x15 + (aa ^ cc & (dd ^ aa)) << 22);
    aa = bb + (aa + 0xf61e2562 + x1 + (cc & (dd ^ 0xffffffff)) + (dd & bb) >> 27 | aa + 0xf61e2562 + x1 + (cc & (dd ^ 0xffffffff)) + (dd & bb) << 5);
    dd = aa + (dd + 0xc040b340 + x6 + (bb & (cc ^ 0xffffffff)) + (cc & aa) >> 23 | dd + 0xc040b340 + x6 + (bb & (cc ^ 0xffffffff)) + (cc & aa) << 9);
    cc = dd + (cc + 0x265e5a51 + x11 + (aa & (bb ^ 0xffffffff)) + (bb & dd) >> 18 | cc + 0x265e5a51 + x11 + (aa & (bb ^ 0xffffffff)) + (bb & dd) << 14);
    bb = cc + (bb + 0xe9b6c7aa + x0 + (dd & (aa ^ 0xffffffff)) + (aa & cc) >> 12 | bb + 0xe9b6c7aa + x0 + (dd & (aa ^ 0xffffffff)) + (aa & cc) << 20);
    aa = bb + (aa + 0xd62f105d + x5 + (cc & (dd ^ 0xffffffff)) + (dd & bb) >> 27 | aa + 0xd62f105d + x5 + (cc & (dd ^ 0xffffffff)) + (dd & bb) << 5);
    dd = aa + (dd + 0x02441453 + x10 + (bb & (cc ^ 0xffffffff)) + (cc & aa) >> 23 | dd + 0x02441453 + x10 + (bb & (cc ^ 0xffffffff)) + (cc & aa) << 9);
    cc = dd + (cc + 0xd8a1e681 + x15 + (aa & (bb ^ 0xffffffff)) + (bb & dd) >> 18 | cc + 0xd8a1e681 + x15 + (aa & (bb ^ 0xffffffff)) + (bb & dd) << 14);
    bb = cc + (bb + 0xe7d3fbc8 + x4 + (dd & (aa ^ 0xffffffff)) + (aa & cc) >> 12 | bb + 0xe7d3fbc8 + x4 + (dd & (aa ^ 0xffffffff)) + (aa & cc) << 20);
    aa = bb + (aa + 0x21e1cde6 + x9 + (cc & (dd ^ 0xffffffff)) + (dd & bb) >> 27 | aa + 0x21e1cde6 + x9 + (cc & (dd ^ 0xffffffff)) + (dd & bb) << 5);
    dd = aa + (dd + 0xc33707d6 + x14 + (bb & (cc ^ 0xffffffff)) + (cc & aa) >> 23 | dd + 0xc33707d6 + x14 + (bb & (cc ^ 0xffffffff)) + (cc & aa) << 9);
    cc = dd + (cc + 0xf4d50d87 + x3 + (aa & (bb ^ 0xffffffff)) + (bb & dd) >> 18 | cc + 0xf4d50d87 + x3 + (aa & (bb ^ 0xffffffff)) + (bb & dd) << 14);
    bb = cc + (bb + 0x455a14ed + x8 + (dd & (aa ^ 0xffffffff)) + (aa & cc) >> 12 | bb + 0x455a14ed + x8 + (dd & (aa ^ 0xffffffff)) + (aa & cc) << 20);
    aa = bb + (aa + 0xa9e3e905 + x13 + (cc & (dd ^ 0xffffffff)) + (dd & bb) >> 27 | aa + 0xa9e3e905 + x13 + (cc & (dd ^ 0xffffffff)) + (dd & bb) << 5);
    dd = aa + (dd + 0xfcefa3f8 + x2 + (bb & (cc ^ 0xffffffff)) + (cc & aa) >> 23 | dd + 0xfcefa3f8 + x2 + (bb & (cc ^ 0xffffffff)) + (cc & aa) << 9);
    cc = dd + (cc + 0x676f02d9 + x7 + (aa & (bb ^ 0xffffffff)) + (bb & dd) >> 18 | cc + 0x676f02d9 + x7 + (aa & (bb ^ 0xffffffff)) + (bb & dd) << 14);
    bb = cc + (bb + 0x8d2a4c8a + x12 + (dd & (aa ^ 0xffffffff)) + (aa & cc) >> 12 | bb + 0x8d2a4c8a + x12 + (dd & (aa ^ 0xffffffff)) + (aa & cc) << 20);
    aa = bb + (aa + 0xfffa3942 + x5 + (bb ^ (cc ^ dd)) >> 28 | aa + 0xfffa3942 + x5 + (bb ^ (cc ^ dd)) << 4);
    dd = aa + (dd + 0x8771f681 + x8 + (aa ^ (bb ^ cc)) >> 21 | dd + 0x8771f681 + x8 + (aa ^ (bb ^ cc)) << 11);
    cc = dd + (cc + 0x6d9d6122 + x11 + (dd ^ (aa ^ bb)) >> 16 | cc + 0x6d9d6122 + x11 + (dd ^ (aa ^ bb)) << 16);
    bb = cc + (bb + 0xfde5380c + x14 + (cc ^ (dd ^ aa)) >> 9 | bb + 0xfde5380c + x14 + (cc ^ (dd ^ aa)) << 23);
    aa = bb + (aa + 0xa4beea44 + x1 + (bb ^ (cc ^ dd)) >> 28 | aa + 0xa4beea44 + x1 + (bb ^ (cc ^ dd)) << 4);
    dd = aa + (dd + 0x4bdecfa9 + x4 + (aa ^ (bb ^ cc)) >> 21 | dd + 0x4bdecfa9 + x4 + (aa ^ (bb ^ cc)) << 11);
    cc = dd + (cc + 0xf6bb4b60 + x7 + (dd ^ (aa ^ bb)) >> 16 | cc + 0xf6bb4b60 + x7 + (dd ^ (aa ^ bb)) << 16);
    bb = cc + (bb + 0xbebfbc70 + x10 + (cc ^ (dd ^ aa)) >> 9 | bb + 0xbebfbc70 + x10 + (cc ^ (dd ^ aa)) << 23);
    aa = bb + (aa + 0x289b7ec6 + x13 + (bb ^ (cc ^ dd)) >> 28 | aa + 0x289b7ec6 + x13 + (bb ^ (cc ^ dd)) << 4);
    dd = aa + (dd + 0xeaa127fa + x0 + (aa ^ (bb ^ cc)) >> 21 | dd + 0xeaa127fa + x0 + (aa ^ (bb ^ cc)) << 11);
    cc = dd + (cc + 0xd4ef3085 + x3 + (dd ^ (aa ^ bb)) >> 16 | cc + 0xd4ef3085 + x3 + (dd ^ (aa ^ bb)) << 16);
    bb = cc + (bb + 0x04881d05 + x6 + (cc ^ (dd ^ aa)) >> 9 | bb + 0x04881d05 + x6 + (cc ^ (dd ^ aa)) << 23);
    aa = bb + (aa + 0xd9d4d039 + x9 + (bb ^ (cc ^ dd)) >> 28 | aa + 0xd9d4d039 + x9 + (bb ^ (cc ^ dd)) << 4);
    dd = aa + (dd + 0xe6db99e5 + x12 + (aa ^ (bb ^ cc)) >> 21 | dd + 0xe6db99e5 + x12 + (aa ^ (bb ^ cc)) << 11);
    cc = dd + (cc + 0x1fa27cf8 + x15 + (dd ^ (aa ^ bb)) >> 16 | cc + 0x1fa27cf8 + x15 + (dd ^ (aa ^ bb)) << 16);
    bb = cc + (bb + 0xc4ac5665 + x2 + (cc ^ (dd ^ aa)) >> 9 | bb + 0xc4ac5665 + x2 + (cc ^ (dd ^ aa)) << 23);
    aa = bb + (aa + 0xf4292244 + x0 + (cc ^ (bb | dd ^ 0xffffffff)) >> 26 | aa + 0xf4292244 + x0 + (cc ^ (bb | dd ^ 0xffffffff)) << 6);
    dd = aa + (dd + 0x432aff97 + x7 + (bb ^ (aa | cc ^ 0xffffffff)) >> 22 | dd + 0x432aff97 + x7 + (bb ^ (aa | cc ^ 0xffffffff)) << 10);
    cc = dd + (cc + 0xab9423a7 + x14 + (aa ^ (dd | bb ^ 0xffffffff)) >> 17 | cc + 0xab9423a7 + x14 + (aa ^ (dd | bb ^ 0xffffffff)) << 15);
    bb = cc + (bb + 0xfc93a039 + x5 + (dd ^ (cc | aa ^ 0xffffffff)) >> 11 | bb + 0xfc93a039 + x5 + (dd ^ (cc | aa ^ 0xffffffff)) << 21);
    aa = bb + (aa + 0x655b59c3 + x12 + (cc ^ (bb | dd ^ 0xffffffff)) >> 26 | aa + 0x655b59c3 + x12 + (cc ^ (bb | dd ^ 0xffffffff)) << 6);
    dd = aa + (dd + 0x8f0ccc92 + x3 + (bb ^ (aa | cc ^ 0xffffffff)) >> 22 | dd + 0x8f0ccc92 + x3 + (bb ^ (aa | cc ^ 0xffffffff)) << 10);
    cc = dd + (cc + 0xffeff47d + x10 + (aa ^ (dd | bb ^ 0xffffffff)) >> 17 | cc + 0xffeff47d + x10 + (aa ^ (dd | bb ^ 0xffffffff)) << 15);
    bb = cc + (bb + 0x85845dd1 + x1 + (dd ^ (cc | aa ^ 0xffffffff)) >> 11 | bb + 0x85845dd1 + x1 + (dd ^ (cc | aa ^ 0xffffffff)) << 21);
    aa = bb + (aa + 0x6fa87e4f + x8 + (cc ^ (bb | dd ^ 0xffffffff)) >> 26 | aa + 0x6fa87e4f + x8 + (cc ^ (bb | dd ^ 0xffffffff)) << 6);
    dd = aa + (dd + 0xfe2ce6e0 + x15 + (bb ^ (aa | cc ^ 0xffffffff)) >> 22 | dd + 0xfe2ce6e0 + x15 + (bb ^ (aa | cc ^ 0xffffffff)) << 10);
    cc = dd + (cc + 0xa3014314 + x6 + (aa ^ (dd | bb ^ 0xffffffff)) >> 17 | cc + 0xa3014314 + x6 + (aa ^ (dd | bb ^ 0xffffffff)) << 15);
    bb = cc + (bb + 0x4e0811a1 + x13 + (dd ^ (cc | aa ^ 0xffffffff)) >> 11 | bb + 0x4e0811a1 + x13 + (dd ^ (cc | aa ^ 0xffffffff)) << 21);
    aa = bb + (aa + 0xf7537e82 + x4 + (cc ^ (bb | dd ^ 0xffffffff)) >> 26 | aa + 0xf7537e82 + x4 + (cc ^ (bb | dd ^ 0xffffffff)) << 6);
    dd = aa + (dd + 0xbd3af235 + x11 + (bb ^ (aa | cc ^ 0xffffffff)) >> 22 | dd + 0xbd3af235 + x11 + (bb ^ (aa | cc ^ 0xffffffff)) << 10);
    cc = dd + (cc + 0x2ad7d2bb + x2 + (aa ^ (dd | bb ^ 0xffffffff)) >> 17 | cc + 0x2ad7d2bb + x2 + (aa ^ (dd | bb ^ 0xffffffff)) << 15);
    bb = cc + (bb + 0xeb86d391 + x9 + (dd ^ (cc | aa ^ 0xffffffff)) >> 11 | bb + 0xeb86d391 + x9 + (dd ^ (cc | aa ^ 0xffffffff)) << 21);
    a += aa;
    b += bb;
    c += cc;
    d += dd;
    off += 64;
    blk += 1;
  }
  return Md5 { ...st, h0: a, h1: b, h2: c, h3: d };
}

function __md5_absorb(own h: Md5, bs: [u8]): Md5 {
  let n = bs.len();
  let pos = 0;
  let bl = h.buf_len;
  if (bl > 0) {
    let take = 64 - bl;
    if (take > n) {
      take = n;
    }
    h = Md5 { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    bl += take;
    pos = take;
    if (bl == 64) {
      h = __md5_blocks(h, h.buf, 0, 1);
      bl = 0;
    }
  }
  let nb = (n - pos) / 64;
  if (nb > 0) {
    h = __md5_blocks(h, bs, pos, nb);
    pos += nb * 64;
  }
  if (pos < n) {
    h = Md5 { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
    bl += n - pos;
  }
  return Md5 { ...h, buf_len: bl, total: h.total + n as u64 };
}

// Use the returned state for the next update.
// MD5 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Md5) update(chunk: [u8]): Md5 {
  h = __md5_absorb(h, chunk);
  return h;
}

// The padded last block holds the tail of the message, so it is zeroed
// before its release. The state's own buffer holds the same tail until the
// state is dropped.
// MD5 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Md5) finish(): u8[] {
  let bl = h.buf_len;
  let plen = 64;
  if (bl >= 56) {
    plen = 128;
  }
  let pad = __bytes_into(__zero_u8(plen), 0, h.buf, 0, bl);
  pad = pad.with(bl, 0x80 as u8);
  let bits = h.total << 3 as u64;
  pad = __put_le64(pad, plen - 8, bits);
  let st = __md5_blocks(h, pad, 0, plen / 64);
  erase(pad);
  let out = __alloc_u8(st.out_len);
  out = __put_le32(out, 0, st.h0);
  out = __put_le32(out, 4, st.h1);
  out = __put_le32(out, 8, st.h2);
  out = __put_le32(out, 12, st.h3);
  return out;
}

// The buffer of the state holds the tail of the message, so it is zeroed
// after the digest is made.
function __md5_last(own h: Md5): u8[] {
  let out = h.finish();
  erase(h.buf);
  return out;
}

// md5 calculates the digest of `s`.
// MD5 has practical collisions. Use SHA-256 when collision resistance is required.
pub function md5(s: [u8]): u8[] {
  let last = md5_new().update(s);
  return __md5_last(last);
}

// === SHA-1 (RFC 3174) ===

// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub struct Sha1 {
  h0: u32,
  h1: u32,
  h2: u32,
  h3: u32,
  h4: u32,
  // The buffer holds 64 bytes. `buf_len` records the valid byte count.
  buf: u8[],
  buf_len: i32,
  total: u64,
  out_len: i32,
}

// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function sha1_new(): Sha1 {
  return Sha1 {
    h0: 0x67452301, h1: 0xefcdab89, h2: 0x98badcfe, h3: 0x10325476, h4: 0xc3d2e1f0,
    buf: __zero_u8(64), buf_len: 0, total: 0 as u64, out_len: 20,
  };
}

// __sha1_blocks uses hardware instructions when the target supports them.
function __sha1_blocks(st: Sha1, bs: [u8], from: i32, nblocks: i32): Sha1 {
  if (!__sha1_hw()) {
    return __sha1_soft_blocks(st, bs, from, nblocks);
  }
  let words = __alloc_u8(20);
  words = __put_le32(words, 0, st.h0);
  words = __put_le32(words, 4, st.h1);
  words = __put_le32(words, 8, st.h2);
  words = __put_le32(words, 12, st.h3);
  words = __put_le32(words, 16, st.h4);
  let out = __sha1_hw_blocks(words, bs[from:from + nblocks * 64]);
  let next = Sha1 { ...st, h0: __get_le32(out, 0), h1: __get_le32(out, 4), h2: __get_le32(out, 8), h3: __get_le32(out, 12), h4: __get_le32(out, 16) };
  erase(words);
  erase(out);
  return next;
}

// __sha1_soft_blocks updates the state from `nblocks` blocks at byte `from`.
function __sha1_soft_blocks(st: Sha1, bs: [u8], from: i32, nblocks: i32): Sha1 {
  let a = st.h0;
  let b = st.h1;
  let c = st.h2;
  let d = st.h3;
  let e = st.h4;
  let w0 = 0;
  let w1 = 0;
  let w2 = 0;
  let w3 = 0;
  let w4 = 0;
  let w5 = 0;
  let w6 = 0;
  let w7 = 0;
  let w8 = 0;
  let w9 = 0;
  let w10 = 0;
  let w11 = 0;
  let w12 = 0;
  let w13 = 0;
  let w14 = 0;
  let w15 = 0;
  let off = from;
  let blk = 0;
  while (blk < nblocks) {
    w0 = bs[off] as u32 << 24 | bs[off + 1] as u32 << 16 | bs[off + 2] as u32 << 8 | bs[off + 3] as u32;
    w1 = bs[off + 4] as u32 << 24 | bs[off + 5] as u32 << 16 | bs[off + 6] as u32 << 8 | bs[off + 7] as u32;
    w2 = bs[off + 8] as u32 << 24 | bs[off + 9] as u32 << 16 | bs[off + 10] as u32 << 8 | bs[off + 11] as u32;
    w3 = bs[off + 12] as u32 << 24 | bs[off + 13] as u32 << 16 | bs[off + 14] as u32 << 8 | bs[off + 15] as u32;
    w4 = bs[off + 16] as u32 << 24 | bs[off + 17] as u32 << 16 | bs[off + 18] as u32 << 8 | bs[off + 19] as u32;
    w5 = bs[off + 20] as u32 << 24 | bs[off + 21] as u32 << 16 | bs[off + 22] as u32 << 8 | bs[off + 23] as u32;
    w6 = bs[off + 24] as u32 << 24 | bs[off + 25] as u32 << 16 | bs[off + 26] as u32 << 8 | bs[off + 27] as u32;
    w7 = bs[off + 28] as u32 << 24 | bs[off + 29] as u32 << 16 | bs[off + 30] as u32 << 8 | bs[off + 31] as u32;
    w8 = bs[off + 32] as u32 << 24 | bs[off + 33] as u32 << 16 | bs[off + 34] as u32 << 8 | bs[off + 35] as u32;
    w9 = bs[off + 36] as u32 << 24 | bs[off + 37] as u32 << 16 | bs[off + 38] as u32 << 8 | bs[off + 39] as u32;
    w10 = bs[off + 40] as u32 << 24 | bs[off + 41] as u32 << 16 | bs[off + 42] as u32 << 8 | bs[off + 43] as u32;
    w11 = bs[off + 44] as u32 << 24 | bs[off + 45] as u32 << 16 | bs[off + 46] as u32 << 8 | bs[off + 47] as u32;
    w12 = bs[off + 48] as u32 << 24 | bs[off + 49] as u32 << 16 | bs[off + 50] as u32 << 8 | bs[off + 51] as u32;
    w13 = bs[off + 52] as u32 << 24 | bs[off + 53] as u32 << 16 | bs[off + 54] as u32 << 8 | bs[off + 55] as u32;
    w14 = bs[off + 56] as u32 << 24 | bs[off + 57] as u32 << 16 | bs[off + 58] as u32 << 8 | bs[off + 59] as u32;
    w15 = bs[off + 60] as u32 << 24 | bs[off + 61] as u32 << 16 | bs[off + 62] as u32 << 8 | bs[off + 63] as u32;
    let aa = a;
    let bb = b;
    let cc = c;
    let dd = d;
    let ee = e;
    ee = ee + 0x5a827999 + w0 + (dd ^ bb & (cc ^ dd)) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    dd = dd + 0x5a827999 + w1 + (cc ^ aa & (bb ^ cc)) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    cc = cc + 0x5a827999 + w2 + (bb ^ ee & (aa ^ bb)) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    bb = bb + 0x5a827999 + w3 + (aa ^ dd & (ee ^ aa)) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    aa = aa + 0x5a827999 + w4 + (ee ^ cc & (dd ^ ee)) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    ee = ee + 0x5a827999 + w5 + (dd ^ bb & (cc ^ dd)) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    dd = dd + 0x5a827999 + w6 + (cc ^ aa & (bb ^ cc)) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    cc = cc + 0x5a827999 + w7 + (bb ^ ee & (aa ^ bb)) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    bb = bb + 0x5a827999 + w8 + (aa ^ dd & (ee ^ aa)) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    aa = aa + 0x5a827999 + w9 + (ee ^ cc & (dd ^ ee)) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    ee = ee + 0x5a827999 + w10 + (dd ^ bb & (cc ^ dd)) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    dd = dd + 0x5a827999 + w11 + (cc ^ aa & (bb ^ cc)) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    cc = cc + 0x5a827999 + w12 + (bb ^ ee & (aa ^ bb)) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    bb = bb + 0x5a827999 + w13 + (aa ^ dd & (ee ^ aa)) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    aa = aa + 0x5a827999 + w14 + (ee ^ cc & (dd ^ ee)) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    ee = ee + 0x5a827999 + w15 + (dd ^ bb & (cc ^ dd)) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w0 = (w0 ^ w2 ^ w8 ^ w13) >> 31 | (w0 ^ w2 ^ w8 ^ w13) << 1;
    dd = dd + 0x5a827999 + w0 + (cc ^ aa & (bb ^ cc)) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w1 = (w1 ^ w3 ^ w9 ^ w14) >> 31 | (w1 ^ w3 ^ w9 ^ w14) << 1;
    cc = cc + 0x5a827999 + w1 + (bb ^ ee & (aa ^ bb)) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w2 = (w2 ^ w4 ^ w10 ^ w15) >> 31 | (w2 ^ w4 ^ w10 ^ w15) << 1;
    bb = bb + 0x5a827999 + w2 + (aa ^ dd & (ee ^ aa)) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w3 = (w3 ^ w5 ^ w11 ^ w0) >> 31 | (w3 ^ w5 ^ w11 ^ w0) << 1;
    aa = aa + 0x5a827999 + w3 + (ee ^ cc & (dd ^ ee)) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w4 = (w4 ^ w6 ^ w12 ^ w1) >> 31 | (w4 ^ w6 ^ w12 ^ w1) << 1;
    ee = ee + 0x6ed9eba1 + w4 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w5 = (w5 ^ w7 ^ w13 ^ w2) >> 31 | (w5 ^ w7 ^ w13 ^ w2) << 1;
    dd = dd + 0x6ed9eba1 + w5 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w6 = (w6 ^ w8 ^ w14 ^ w3) >> 31 | (w6 ^ w8 ^ w14 ^ w3) << 1;
    cc = cc + 0x6ed9eba1 + w6 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w7 = (w7 ^ w9 ^ w15 ^ w4) >> 31 | (w7 ^ w9 ^ w15 ^ w4) << 1;
    bb = bb + 0x6ed9eba1 + w7 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w8 = (w8 ^ w10 ^ w0 ^ w5) >> 31 | (w8 ^ w10 ^ w0 ^ w5) << 1;
    aa = aa + 0x6ed9eba1 + w8 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w9 = (w9 ^ w11 ^ w1 ^ w6) >> 31 | (w9 ^ w11 ^ w1 ^ w6) << 1;
    ee = ee + 0x6ed9eba1 + w9 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w10 = (w10 ^ w12 ^ w2 ^ w7) >> 31 | (w10 ^ w12 ^ w2 ^ w7) << 1;
    dd = dd + 0x6ed9eba1 + w10 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w11 = (w11 ^ w13 ^ w3 ^ w8) >> 31 | (w11 ^ w13 ^ w3 ^ w8) << 1;
    cc = cc + 0x6ed9eba1 + w11 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w12 = (w12 ^ w14 ^ w4 ^ w9) >> 31 | (w12 ^ w14 ^ w4 ^ w9) << 1;
    bb = bb + 0x6ed9eba1 + w12 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w13 = (w13 ^ w15 ^ w5 ^ w10) >> 31 | (w13 ^ w15 ^ w5 ^ w10) << 1;
    aa = aa + 0x6ed9eba1 + w13 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w14 = (w14 ^ w0 ^ w6 ^ w11) >> 31 | (w14 ^ w0 ^ w6 ^ w11) << 1;
    ee = ee + 0x6ed9eba1 + w14 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w15 = (w15 ^ w1 ^ w7 ^ w12) >> 31 | (w15 ^ w1 ^ w7 ^ w12) << 1;
    dd = dd + 0x6ed9eba1 + w15 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w0 = (w0 ^ w2 ^ w8 ^ w13) >> 31 | (w0 ^ w2 ^ w8 ^ w13) << 1;
    cc = cc + 0x6ed9eba1 + w0 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w1 = (w1 ^ w3 ^ w9 ^ w14) >> 31 | (w1 ^ w3 ^ w9 ^ w14) << 1;
    bb = bb + 0x6ed9eba1 + w1 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w2 = (w2 ^ w4 ^ w10 ^ w15) >> 31 | (w2 ^ w4 ^ w10 ^ w15) << 1;
    aa = aa + 0x6ed9eba1 + w2 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w3 = (w3 ^ w5 ^ w11 ^ w0) >> 31 | (w3 ^ w5 ^ w11 ^ w0) << 1;
    ee = ee + 0x6ed9eba1 + w3 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w4 = (w4 ^ w6 ^ w12 ^ w1) >> 31 | (w4 ^ w6 ^ w12 ^ w1) << 1;
    dd = dd + 0x6ed9eba1 + w4 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w5 = (w5 ^ w7 ^ w13 ^ w2) >> 31 | (w5 ^ w7 ^ w13 ^ w2) << 1;
    cc = cc + 0x6ed9eba1 + w5 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w6 = (w6 ^ w8 ^ w14 ^ w3) >> 31 | (w6 ^ w8 ^ w14 ^ w3) << 1;
    bb = bb + 0x6ed9eba1 + w6 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w7 = (w7 ^ w9 ^ w15 ^ w4) >> 31 | (w7 ^ w9 ^ w15 ^ w4) << 1;
    aa = aa + 0x6ed9eba1 + w7 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w8 = (w8 ^ w10 ^ w0 ^ w5) >> 31 | (w8 ^ w10 ^ w0 ^ w5) << 1;
    ee = ee + 0x8f1bbcdc + w8 + ((bb ^ cc) & dd ^ bb & cc) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w9 = (w9 ^ w11 ^ w1 ^ w6) >> 31 | (w9 ^ w11 ^ w1 ^ w6) << 1;
    dd = dd + 0x8f1bbcdc + w9 + ((aa ^ bb) & cc ^ aa & bb) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w10 = (w10 ^ w12 ^ w2 ^ w7) >> 31 | (w10 ^ w12 ^ w2 ^ w7) << 1;
    cc = cc + 0x8f1bbcdc + w10 + ((ee ^ aa) & bb ^ ee & aa) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w11 = (w11 ^ w13 ^ w3 ^ w8) >> 31 | (w11 ^ w13 ^ w3 ^ w8) << 1;
    bb = bb + 0x8f1bbcdc + w11 + ((dd ^ ee) & aa ^ dd & ee) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w12 = (w12 ^ w14 ^ w4 ^ w9) >> 31 | (w12 ^ w14 ^ w4 ^ w9) << 1;
    aa = aa + 0x8f1bbcdc + w12 + ((cc ^ dd) & ee ^ cc & dd) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w13 = (w13 ^ w15 ^ w5 ^ w10) >> 31 | (w13 ^ w15 ^ w5 ^ w10) << 1;
    ee = ee + 0x8f1bbcdc + w13 + ((bb ^ cc) & dd ^ bb & cc) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w14 = (w14 ^ w0 ^ w6 ^ w11) >> 31 | (w14 ^ w0 ^ w6 ^ w11) << 1;
    dd = dd + 0x8f1bbcdc + w14 + ((aa ^ bb) & cc ^ aa & bb) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w15 = (w15 ^ w1 ^ w7 ^ w12) >> 31 | (w15 ^ w1 ^ w7 ^ w12) << 1;
    cc = cc + 0x8f1bbcdc + w15 + ((ee ^ aa) & bb ^ ee & aa) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w0 = (w0 ^ w2 ^ w8 ^ w13) >> 31 | (w0 ^ w2 ^ w8 ^ w13) << 1;
    bb = bb + 0x8f1bbcdc + w0 + ((dd ^ ee) & aa ^ dd & ee) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w1 = (w1 ^ w3 ^ w9 ^ w14) >> 31 | (w1 ^ w3 ^ w9 ^ w14) << 1;
    aa = aa + 0x8f1bbcdc + w1 + ((cc ^ dd) & ee ^ cc & dd) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w2 = (w2 ^ w4 ^ w10 ^ w15) >> 31 | (w2 ^ w4 ^ w10 ^ w15) << 1;
    ee = ee + 0x8f1bbcdc + w2 + ((bb ^ cc) & dd ^ bb & cc) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w3 = (w3 ^ w5 ^ w11 ^ w0) >> 31 | (w3 ^ w5 ^ w11 ^ w0) << 1;
    dd = dd + 0x8f1bbcdc + w3 + ((aa ^ bb) & cc ^ aa & bb) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w4 = (w4 ^ w6 ^ w12 ^ w1) >> 31 | (w4 ^ w6 ^ w12 ^ w1) << 1;
    cc = cc + 0x8f1bbcdc + w4 + ((ee ^ aa) & bb ^ ee & aa) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w5 = (w5 ^ w7 ^ w13 ^ w2) >> 31 | (w5 ^ w7 ^ w13 ^ w2) << 1;
    bb = bb + 0x8f1bbcdc + w5 + ((dd ^ ee) & aa ^ dd & ee) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w6 = (w6 ^ w8 ^ w14 ^ w3) >> 31 | (w6 ^ w8 ^ w14 ^ w3) << 1;
    aa = aa + 0x8f1bbcdc + w6 + ((cc ^ dd) & ee ^ cc & dd) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w7 = (w7 ^ w9 ^ w15 ^ w4) >> 31 | (w7 ^ w9 ^ w15 ^ w4) << 1;
    ee = ee + 0x8f1bbcdc + w7 + ((bb ^ cc) & dd ^ bb & cc) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w8 = (w8 ^ w10 ^ w0 ^ w5) >> 31 | (w8 ^ w10 ^ w0 ^ w5) << 1;
    dd = dd + 0x8f1bbcdc + w8 + ((aa ^ bb) & cc ^ aa & bb) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w9 = (w9 ^ w11 ^ w1 ^ w6) >> 31 | (w9 ^ w11 ^ w1 ^ w6) << 1;
    cc = cc + 0x8f1bbcdc + w9 + ((ee ^ aa) & bb ^ ee & aa) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w10 = (w10 ^ w12 ^ w2 ^ w7) >> 31 | (w10 ^ w12 ^ w2 ^ w7) << 1;
    bb = bb + 0x8f1bbcdc + w10 + ((dd ^ ee) & aa ^ dd & ee) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w11 = (w11 ^ w13 ^ w3 ^ w8) >> 31 | (w11 ^ w13 ^ w3 ^ w8) << 1;
    aa = aa + 0x8f1bbcdc + w11 + ((cc ^ dd) & ee ^ cc & dd) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w12 = (w12 ^ w14 ^ w4 ^ w9) >> 31 | (w12 ^ w14 ^ w4 ^ w9) << 1;
    ee = ee + 0xca62c1d6 + w12 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w13 = (w13 ^ w15 ^ w5 ^ w10) >> 31 | (w13 ^ w15 ^ w5 ^ w10) << 1;
    dd = dd + 0xca62c1d6 + w13 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w14 = (w14 ^ w0 ^ w6 ^ w11) >> 31 | (w14 ^ w0 ^ w6 ^ w11) << 1;
    cc = cc + 0xca62c1d6 + w14 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w15 = (w15 ^ w1 ^ w7 ^ w12) >> 31 | (w15 ^ w1 ^ w7 ^ w12) << 1;
    bb = bb + 0xca62c1d6 + w15 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w0 = (w0 ^ w2 ^ w8 ^ w13) >> 31 | (w0 ^ w2 ^ w8 ^ w13) << 1;
    aa = aa + 0xca62c1d6 + w0 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w1 = (w1 ^ w3 ^ w9 ^ w14) >> 31 | (w1 ^ w3 ^ w9 ^ w14) << 1;
    ee = ee + 0xca62c1d6 + w1 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w2 = (w2 ^ w4 ^ w10 ^ w15) >> 31 | (w2 ^ w4 ^ w10 ^ w15) << 1;
    dd = dd + 0xca62c1d6 + w2 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w3 = (w3 ^ w5 ^ w11 ^ w0) >> 31 | (w3 ^ w5 ^ w11 ^ w0) << 1;
    cc = cc + 0xca62c1d6 + w3 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w4 = (w4 ^ w6 ^ w12 ^ w1) >> 31 | (w4 ^ w6 ^ w12 ^ w1) << 1;
    bb = bb + 0xca62c1d6 + w4 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w5 = (w5 ^ w7 ^ w13 ^ w2) >> 31 | (w5 ^ w7 ^ w13 ^ w2) << 1;
    aa = aa + 0xca62c1d6 + w5 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w6 = (w6 ^ w8 ^ w14 ^ w3) >> 31 | (w6 ^ w8 ^ w14 ^ w3) << 1;
    ee = ee + 0xca62c1d6 + w6 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w7 = (w7 ^ w9 ^ w15 ^ w4) >> 31 | (w7 ^ w9 ^ w15 ^ w4) << 1;
    dd = dd + 0xca62c1d6 + w7 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w8 = (w8 ^ w10 ^ w0 ^ w5) >> 31 | (w8 ^ w10 ^ w0 ^ w5) << 1;
    cc = cc + 0xca62c1d6 + w8 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w9 = (w9 ^ w11 ^ w1 ^ w6) >> 31 | (w9 ^ w11 ^ w1 ^ w6) << 1;
    bb = bb + 0xca62c1d6 + w9 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w10 = (w10 ^ w12 ^ w2 ^ w7) >> 31 | (w10 ^ w12 ^ w2 ^ w7) << 1;
    aa = aa + 0xca62c1d6 + w10 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    w11 = (w11 ^ w13 ^ w3 ^ w8) >> 31 | (w11 ^ w13 ^ w3 ^ w8) << 1;
    ee = ee + 0xca62c1d6 + w11 + (bb ^ cc ^ dd) + (aa >> 27 | aa << 5);
    bb = bb >> 2 | bb << 30;
    w12 = (w12 ^ w14 ^ w4 ^ w9) >> 31 | (w12 ^ w14 ^ w4 ^ w9) << 1;
    dd = dd + 0xca62c1d6 + w12 + (aa ^ bb ^ cc) + (ee >> 27 | ee << 5);
    aa = aa >> 2 | aa << 30;
    w13 = (w13 ^ w15 ^ w5 ^ w10) >> 31 | (w13 ^ w15 ^ w5 ^ w10) << 1;
    cc = cc + 0xca62c1d6 + w13 + (ee ^ aa ^ bb) + (dd >> 27 | dd << 5);
    ee = ee >> 2 | ee << 30;
    w14 = (w14 ^ w0 ^ w6 ^ w11) >> 31 | (w14 ^ w0 ^ w6 ^ w11) << 1;
    bb = bb + 0xca62c1d6 + w14 + (dd ^ ee ^ aa) + (cc >> 27 | cc << 5);
    dd = dd >> 2 | dd << 30;
    w15 = (w15 ^ w1 ^ w7 ^ w12) >> 31 | (w15 ^ w1 ^ w7 ^ w12) << 1;
    aa = aa + 0xca62c1d6 + w15 + (cc ^ dd ^ ee) + (bb >> 27 | bb << 5);
    cc = cc >> 2 | cc << 30;
    a += aa;
    b += bb;
    c += cc;
    d += dd;
    e += ee;
    off += 64;
    blk += 1;
  }
  return Sha1 { ...st, h0: a, h1: b, h2: c, h3: d, h4: e };
}

function __sha1_absorb(own h: Sha1, bs: [u8]): Sha1 {
  let n = bs.len();
  let pos = 0;
  let bl = h.buf_len;
  if (bl > 0) {
    let take = 64 - bl;
    if (take > n) {
      take = n;
    }
    h = Sha1 { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    bl += take;
    pos = take;
    if (bl == 64) {
      h = __sha1_blocks(h, h.buf, 0, 1);
      bl = 0;
    }
  }
  let nb = (n - pos) / 64;
  if (nb > 0) {
    h = __sha1_blocks(h, bs, pos, nb);
    pos += nb * 64;
  }
  if (pos < n) {
    h = Sha1 { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
    bl += n - pos;
  }
  return Sha1 { ...h, buf_len: bl, total: h.total + n as u64 };
}

// Use the returned state for the next update.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Sha1) update(chunk: [u8]): Sha1 {
  h = __sha1_absorb(h, chunk);
  return h;
}

// The padded last block holds the tail of the message, so it is zeroed
// before its release. The state's own buffer holds the same tail until the
// state is dropped.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Sha1) finish(): u8[] {
  let bl = h.buf_len;
  let plen = 64;
  if (bl >= 56) {
    plen = 128;
  }
  let pad = __bytes_into(__zero_u8(plen), 0, h.buf, 0, bl);
  pad = pad.with(bl, 0x80 as u8);
  let bits = h.total << 3 as u64;
  pad = __put_be64(pad, plen - 8, bits);
  let st = __sha1_blocks(h, pad, 0, plen / 64);
  erase(pad);
  let out = __alloc_u8(st.out_len);
  out = __put_be32(out, 0, st.h0);
  out = __put_be32(out, 4, st.h1);
  out = __put_be32(out, 8, st.h2);
  out = __put_be32(out, 12, st.h3);
  out = __put_be32(out, 16, st.h4);
  return out;
}

// The buffer of the state holds the tail of the message, so it is zeroed
// after the digest is made.
function __sha1_last(own h: Sha1): u8[] {
  let out = h.finish();
  erase(h.buf);
  return out;
}

// sha1 calculates the digest of `s`.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function sha1(s: [u8]): u8[] {
  let last = sha1_new().update(s);
  return __sha1_last(last);
}

// === SHA-224 and SHA-256 (FIPS 180-4) ===

@secret
pub struct Sha256 {
  h0: u32,
  h1: u32,
  h2: u32,
  h3: u32,
  h4: u32,
  h5: u32,
  h6: u32,
  h7: u32,
  // The buffer holds 64 bytes. `buf_len` records the valid byte count.
  buf: u8[],
  buf_len: i32,
  total: u64,
  out_len: i32,
}

pub function sha256_new(): Sha256 {
  return __sha256_iv(__zero_u8(64));
}

function __sha256_iv(own buf: u8[]): Sha256 {
  return Sha256 {
    h0: 0x6a09e667, h1: 0xbb67ae85, h2: 0x3c6ef372, h3: 0xa54ff53a, h4: 0x510e527f, h5: 0x9b05688c, h6: 0x1f83d9ab, h7: 0x5be0cd19,
    buf: buf, buf_len: 0, total: 0 as u64, out_len: 32,
  };
}

pub function sha224_new(): Sha256 {
  return Sha256 {
    h0: 0xc1059ed8, h1: 0x367cd507, h2: 0x3070dd17, h3: 0xf70e5939, h4: 0xffc00b31, h5: 0x68581511, h6: 0x64f98fa7, h7: 0xbefa4fa4,
    buf: __zero_u8(64), buf_len: 0, total: 0 as u64, out_len: 28,
  };
}

// __sha256_blocks uses hardware instructions when the target supports them.
function __sha256_blocks(st: Sha256, bs: [u8], from: i32, nblocks: i32): Sha256 {
  if (!__sha256_hw()) {
    return __sha256_soft_blocks(st, bs, from, nblocks);
  }
  let words = __alloc_u8(32);
  words = __put_le32(words, 0, st.h0);
  words = __put_le32(words, 4, st.h1);
  words = __put_le32(words, 8, st.h2);
  words = __put_le32(words, 12, st.h3);
  words = __put_le32(words, 16, st.h4);
  words = __put_le32(words, 20, st.h5);
  words = __put_le32(words, 24, st.h6);
  words = __put_le32(words, 28, st.h7);
  let out = __sha256_hw_blocks(words, bs[from:from + nblocks * 64]);
  let next = Sha256 { ...st, h0: __get_le32(out, 0), h1: __get_le32(out, 4), h2: __get_le32(out, 8), h3: __get_le32(out, 12), h4: __get_le32(out, 16), h5: __get_le32(out, 20), h6: __get_le32(out, 24), h7: __get_le32(out, 28) };
  erase(words);
  erase(out);
  return next;
}

// __sha256_soft_blocks updates the state from `nblocks` blocks at byte `from`.
function __sha256_soft_blocks(st: Sha256, bs: [u8], from: i32, nblocks: i32): Sha256 {
  let a = st.h0;
  let b = st.h1;
  let c = st.h2;
  let d = st.h3;
  let e = st.h4;
  let f = st.h5;
  let g = st.h6;
  let h = st.h7;
  let w0 = 0;
  let w1 = 0;
  let w2 = 0;
  let w3 = 0;
  let w4 = 0;
  let w5 = 0;
  let w6 = 0;
  let w7 = 0;
  let w8 = 0;
  let w9 = 0;
  let w10 = 0;
  let w11 = 0;
  let w12 = 0;
  let w13 = 0;
  let w14 = 0;
  let w15 = 0;
  let off = from;
  let blk = 0;
  while (blk < nblocks) {
    w0 = bs[off] as u32 << 24 | bs[off + 1] as u32 << 16 | bs[off + 2] as u32 << 8 | bs[off + 3] as u32;
    w1 = bs[off + 4] as u32 << 24 | bs[off + 5] as u32 << 16 | bs[off + 6] as u32 << 8 | bs[off + 7] as u32;
    w2 = bs[off + 8] as u32 << 24 | bs[off + 9] as u32 << 16 | bs[off + 10] as u32 << 8 | bs[off + 11] as u32;
    w3 = bs[off + 12] as u32 << 24 | bs[off + 13] as u32 << 16 | bs[off + 14] as u32 << 8 | bs[off + 15] as u32;
    w4 = bs[off + 16] as u32 << 24 | bs[off + 17] as u32 << 16 | bs[off + 18] as u32 << 8 | bs[off + 19] as u32;
    w5 = bs[off + 20] as u32 << 24 | bs[off + 21] as u32 << 16 | bs[off + 22] as u32 << 8 | bs[off + 23] as u32;
    w6 = bs[off + 24] as u32 << 24 | bs[off + 25] as u32 << 16 | bs[off + 26] as u32 << 8 | bs[off + 27] as u32;
    w7 = bs[off + 28] as u32 << 24 | bs[off + 29] as u32 << 16 | bs[off + 30] as u32 << 8 | bs[off + 31] as u32;
    w8 = bs[off + 32] as u32 << 24 | bs[off + 33] as u32 << 16 | bs[off + 34] as u32 << 8 | bs[off + 35] as u32;
    w9 = bs[off + 36] as u32 << 24 | bs[off + 37] as u32 << 16 | bs[off + 38] as u32 << 8 | bs[off + 39] as u32;
    w10 = bs[off + 40] as u32 << 24 | bs[off + 41] as u32 << 16 | bs[off + 42] as u32 << 8 | bs[off + 43] as u32;
    w11 = bs[off + 44] as u32 << 24 | bs[off + 45] as u32 << 16 | bs[off + 46] as u32 << 8 | bs[off + 47] as u32;
    w12 = bs[off + 48] as u32 << 24 | bs[off + 49] as u32 << 16 | bs[off + 50] as u32 << 8 | bs[off + 51] as u32;
    w13 = bs[off + 52] as u32 << 24 | bs[off + 53] as u32 << 16 | bs[off + 54] as u32 << 8 | bs[off + 55] as u32;
    w14 = bs[off + 56] as u32 << 24 | bs[off + 57] as u32 << 16 | bs[off + 58] as u32 << 8 | bs[off + 59] as u32;
    w15 = bs[off + 60] as u32 << 24 | bs[off + 61] as u32 << 16 | bs[off + 62] as u32 << 8 | bs[off + 63] as u32;
    let aa = a;
    let bb = b;
    let cc = c;
    let dd = d;
    let ee = e;
    let ff = f;
    let gg = g;
    let hh = h;
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0x428a2f98 + w0;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0x71374491 + w1;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0xb5c0fbcf + w2;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0xe9b5dba5 + w3;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0x3956c25b + w4;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0x59f111f1 + w5;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0x923f82a4 + w6;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0xab1c5ed5 + w7;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0xd807aa98 + w8;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0x12835b01 + w9;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0x243185be + w10;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0x550c7dc3 + w11;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0x72be5d74 + w12;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0x80deb1fe + w13;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0x9bdc06a7 + w14;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0xc19bf174 + w15;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 7 | w1 << 25) ^ (w1 >> 18 | w1 << 14) ^ w1 >> 3) + w9 + ((w14 >> 17 | w14 << 15) ^ (w14 >> 19 | w14 << 13) ^ w14 >> 10);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0xe49b69c1 + w0;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 7 | w2 << 25) ^ (w2 >> 18 | w2 << 14) ^ w2 >> 3) + w10 + ((w15 >> 17 | w15 << 15) ^ (w15 >> 19 | w15 << 13) ^ w15 >> 10);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0xefbe4786 + w1;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 7 | w3 << 25) ^ (w3 >> 18 | w3 << 14) ^ w3 >> 3) + w11 + ((w0 >> 17 | w0 << 15) ^ (w0 >> 19 | w0 << 13) ^ w0 >> 10);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0x0fc19dc6 + w2;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 7 | w4 << 25) ^ (w4 >> 18 | w4 << 14) ^ w4 >> 3) + w12 + ((w1 >> 17 | w1 << 15) ^ (w1 >> 19 | w1 << 13) ^ w1 >> 10);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0x240ca1cc + w3;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 7 | w5 << 25) ^ (w5 >> 18 | w5 << 14) ^ w5 >> 3) + w13 + ((w2 >> 17 | w2 << 15) ^ (w2 >> 19 | w2 << 13) ^ w2 >> 10);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0x2de92c6f + w4;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 7 | w6 << 25) ^ (w6 >> 18 | w6 << 14) ^ w6 >> 3) + w14 + ((w3 >> 17 | w3 << 15) ^ (w3 >> 19 | w3 << 13) ^ w3 >> 10);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0x4a7484aa + w5;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 7 | w7 << 25) ^ (w7 >> 18 | w7 << 14) ^ w7 >> 3) + w15 + ((w4 >> 17 | w4 << 15) ^ (w4 >> 19 | w4 << 13) ^ w4 >> 10);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0x5cb0a9dc + w6;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 7 | w8 << 25) ^ (w8 >> 18 | w8 << 14) ^ w8 >> 3) + w0 + ((w5 >> 17 | w5 << 15) ^ (w5 >> 19 | w5 << 13) ^ w5 >> 10);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0x76f988da + w7;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 7 | w9 << 25) ^ (w9 >> 18 | w9 << 14) ^ w9 >> 3) + w1 + ((w6 >> 17 | w6 << 15) ^ (w6 >> 19 | w6 << 13) ^ w6 >> 10);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0x983e5152 + w8;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 7 | w10 << 25) ^ (w10 >> 18 | w10 << 14) ^ w10 >> 3) + w2 + ((w7 >> 17 | w7 << 15) ^ (w7 >> 19 | w7 << 13) ^ w7 >> 10);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0xa831c66d + w9;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 7 | w11 << 25) ^ (w11 >> 18 | w11 << 14) ^ w11 >> 3) + w3 + ((w8 >> 17 | w8 << 15) ^ (w8 >> 19 | w8 << 13) ^ w8 >> 10);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0xb00327c8 + w10;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 7 | w12 << 25) ^ (w12 >> 18 | w12 << 14) ^ w12 >> 3) + w4 + ((w9 >> 17 | w9 << 15) ^ (w9 >> 19 | w9 << 13) ^ w9 >> 10);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0xbf597fc7 + w11;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 7 | w13 << 25) ^ (w13 >> 18 | w13 << 14) ^ w13 >> 3) + w5 + ((w10 >> 17 | w10 << 15) ^ (w10 >> 19 | w10 << 13) ^ w10 >> 10);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0xc6e00bf3 + w12;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 7 | w14 << 25) ^ (w14 >> 18 | w14 << 14) ^ w14 >> 3) + w6 + ((w11 >> 17 | w11 << 15) ^ (w11 >> 19 | w11 << 13) ^ w11 >> 10);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0xd5a79147 + w13;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 7 | w15 << 25) ^ (w15 >> 18 | w15 << 14) ^ w15 >> 3) + w7 + ((w12 >> 17 | w12 << 15) ^ (w12 >> 19 | w12 << 13) ^ w12 >> 10);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0x06ca6351 + w14;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 7 | w0 << 25) ^ (w0 >> 18 | w0 << 14) ^ w0 >> 3) + w8 + ((w13 >> 17 | w13 << 15) ^ (w13 >> 19 | w13 << 13) ^ w13 >> 10);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0x14292967 + w15;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 7 | w1 << 25) ^ (w1 >> 18 | w1 << 14) ^ w1 >> 3) + w9 + ((w14 >> 17 | w14 << 15) ^ (w14 >> 19 | w14 << 13) ^ w14 >> 10);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0x27b70a85 + w0;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 7 | w2 << 25) ^ (w2 >> 18 | w2 << 14) ^ w2 >> 3) + w10 + ((w15 >> 17 | w15 << 15) ^ (w15 >> 19 | w15 << 13) ^ w15 >> 10);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0x2e1b2138 + w1;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 7 | w3 << 25) ^ (w3 >> 18 | w3 << 14) ^ w3 >> 3) + w11 + ((w0 >> 17 | w0 << 15) ^ (w0 >> 19 | w0 << 13) ^ w0 >> 10);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0x4d2c6dfc + w2;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 7 | w4 << 25) ^ (w4 >> 18 | w4 << 14) ^ w4 >> 3) + w12 + ((w1 >> 17 | w1 << 15) ^ (w1 >> 19 | w1 << 13) ^ w1 >> 10);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0x53380d13 + w3;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 7 | w5 << 25) ^ (w5 >> 18 | w5 << 14) ^ w5 >> 3) + w13 + ((w2 >> 17 | w2 << 15) ^ (w2 >> 19 | w2 << 13) ^ w2 >> 10);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0x650a7354 + w4;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 7 | w6 << 25) ^ (w6 >> 18 | w6 << 14) ^ w6 >> 3) + w14 + ((w3 >> 17 | w3 << 15) ^ (w3 >> 19 | w3 << 13) ^ w3 >> 10);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0x766a0abb + w5;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 7 | w7 << 25) ^ (w7 >> 18 | w7 << 14) ^ w7 >> 3) + w15 + ((w4 >> 17 | w4 << 15) ^ (w4 >> 19 | w4 << 13) ^ w4 >> 10);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0x81c2c92e + w6;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 7 | w8 << 25) ^ (w8 >> 18 | w8 << 14) ^ w8 >> 3) + w0 + ((w5 >> 17 | w5 << 15) ^ (w5 >> 19 | w5 << 13) ^ w5 >> 10);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0x92722c85 + w7;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 7 | w9 << 25) ^ (w9 >> 18 | w9 << 14) ^ w9 >> 3) + w1 + ((w6 >> 17 | w6 << 15) ^ (w6 >> 19 | w6 << 13) ^ w6 >> 10);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0xa2bfe8a1 + w8;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 7 | w10 << 25) ^ (w10 >> 18 | w10 << 14) ^ w10 >> 3) + w2 + ((w7 >> 17 | w7 << 15) ^ (w7 >> 19 | w7 << 13) ^ w7 >> 10);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0xa81a664b + w9;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 7 | w11 << 25) ^ (w11 >> 18 | w11 << 14) ^ w11 >> 3) + w3 + ((w8 >> 17 | w8 << 15) ^ (w8 >> 19 | w8 << 13) ^ w8 >> 10);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0xc24b8b70 + w10;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 7 | w12 << 25) ^ (w12 >> 18 | w12 << 14) ^ w12 >> 3) + w4 + ((w9 >> 17 | w9 << 15) ^ (w9 >> 19 | w9 << 13) ^ w9 >> 10);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0xc76c51a3 + w11;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 7 | w13 << 25) ^ (w13 >> 18 | w13 << 14) ^ w13 >> 3) + w5 + ((w10 >> 17 | w10 << 15) ^ (w10 >> 19 | w10 << 13) ^ w10 >> 10);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0xd192e819 + w12;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 7 | w14 << 25) ^ (w14 >> 18 | w14 << 14) ^ w14 >> 3) + w6 + ((w11 >> 17 | w11 << 15) ^ (w11 >> 19 | w11 << 13) ^ w11 >> 10);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0xd6990624 + w13;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 7 | w15 << 25) ^ (w15 >> 18 | w15 << 14) ^ w15 >> 3) + w7 + ((w12 >> 17 | w12 << 15) ^ (w12 >> 19 | w12 << 13) ^ w12 >> 10);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0xf40e3585 + w14;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 7 | w0 << 25) ^ (w0 >> 18 | w0 << 14) ^ w0 >> 3) + w8 + ((w13 >> 17 | w13 << 15) ^ (w13 >> 19 | w13 << 13) ^ w13 >> 10);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0x106aa070 + w15;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 7 | w1 << 25) ^ (w1 >> 18 | w1 << 14) ^ w1 >> 3) + w9 + ((w14 >> 17 | w14 << 15) ^ (w14 >> 19 | w14 << 13) ^ w14 >> 10);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0x19a4c116 + w0;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 7 | w2 << 25) ^ (w2 >> 18 | w2 << 14) ^ w2 >> 3) + w10 + ((w15 >> 17 | w15 << 15) ^ (w15 >> 19 | w15 << 13) ^ w15 >> 10);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0x1e376c08 + w1;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 7 | w3 << 25) ^ (w3 >> 18 | w3 << 14) ^ w3 >> 3) + w11 + ((w0 >> 17 | w0 << 15) ^ (w0 >> 19 | w0 << 13) ^ w0 >> 10);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0x2748774c + w2;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 7 | w4 << 25) ^ (w4 >> 18 | w4 << 14) ^ w4 >> 3) + w12 + ((w1 >> 17 | w1 << 15) ^ (w1 >> 19 | w1 << 13) ^ w1 >> 10);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0x34b0bcb5 + w3;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 7 | w5 << 25) ^ (w5 >> 18 | w5 << 14) ^ w5 >> 3) + w13 + ((w2 >> 17 | w2 << 15) ^ (w2 >> 19 | w2 << 13) ^ w2 >> 10);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0x391c0cb3 + w4;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 7 | w6 << 25) ^ (w6 >> 18 | w6 << 14) ^ w6 >> 3) + w14 + ((w3 >> 17 | w3 << 15) ^ (w3 >> 19 | w3 << 13) ^ w3 >> 10);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0x4ed8aa4a + w5;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 7 | w7 << 25) ^ (w7 >> 18 | w7 << 14) ^ w7 >> 3) + w15 + ((w4 >> 17 | w4 << 15) ^ (w4 >> 19 | w4 << 13) ^ w4 >> 10);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0x5b9cca4f + w6;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 7 | w8 << 25) ^ (w8 >> 18 | w8 << 14) ^ w8 >> 3) + w0 + ((w5 >> 17 | w5 << 15) ^ (w5 >> 19 | w5 << 13) ^ w5 >> 10);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0x682e6ff3 + w7;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 7 | w9 << 25) ^ (w9 >> 18 | w9 << 14) ^ w9 >> 3) + w1 + ((w6 >> 17 | w6 << 15) ^ (w6 >> 19 | w6 << 13) ^ w6 >> 10);
    hh = hh + ((ee >> 6 | ee << 26) ^ (ee >> 11 | ee << 21) ^ (ee >> 25 | ee << 7)) + (gg ^ ee & (ff ^ gg)) + 0x748f82ee + w8;
    dd += hh;
    hh = hh + ((aa >> 2 | aa << 30) ^ (aa >> 13 | aa << 19) ^ (aa >> 22 | aa << 10)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 7 | w10 << 25) ^ (w10 >> 18 | w10 << 14) ^ w10 >> 3) + w2 + ((w7 >> 17 | w7 << 15) ^ (w7 >> 19 | w7 << 13) ^ w7 >> 10);
    gg = gg + ((dd >> 6 | dd << 26) ^ (dd >> 11 | dd << 21) ^ (dd >> 25 | dd << 7)) + (ff ^ dd & (ee ^ ff)) + 0x78a5636f + w9;
    cc += gg;
    gg = gg + ((hh >> 2 | hh << 30) ^ (hh >> 13 | hh << 19) ^ (hh >> 22 | hh << 10)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 7 | w11 << 25) ^ (w11 >> 18 | w11 << 14) ^ w11 >> 3) + w3 + ((w8 >> 17 | w8 << 15) ^ (w8 >> 19 | w8 << 13) ^ w8 >> 10);
    ff = ff + ((cc >> 6 | cc << 26) ^ (cc >> 11 | cc << 21) ^ (cc >> 25 | cc << 7)) + (ee ^ cc & (dd ^ ee)) + 0x84c87814 + w10;
    bb += ff;
    ff = ff + ((gg >> 2 | gg << 30) ^ (gg >> 13 | gg << 19) ^ (gg >> 22 | gg << 10)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 7 | w12 << 25) ^ (w12 >> 18 | w12 << 14) ^ w12 >> 3) + w4 + ((w9 >> 17 | w9 << 15) ^ (w9 >> 19 | w9 << 13) ^ w9 >> 10);
    ee = ee + ((bb >> 6 | bb << 26) ^ (bb >> 11 | bb << 21) ^ (bb >> 25 | bb << 7)) + (dd ^ bb & (cc ^ dd)) + 0x8cc70208 + w11;
    aa += ee;
    ee = ee + ((ff >> 2 | ff << 30) ^ (ff >> 13 | ff << 19) ^ (ff >> 22 | ff << 10)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 7 | w13 << 25) ^ (w13 >> 18 | w13 << 14) ^ w13 >> 3) + w5 + ((w10 >> 17 | w10 << 15) ^ (w10 >> 19 | w10 << 13) ^ w10 >> 10);
    dd = dd + ((aa >> 6 | aa << 26) ^ (aa >> 11 | aa << 21) ^ (aa >> 25 | aa << 7)) + (cc ^ aa & (bb ^ cc)) + 0x90befffa + w12;
    hh += dd;
    dd = dd + ((ee >> 2 | ee << 30) ^ (ee >> 13 | ee << 19) ^ (ee >> 22 | ee << 10)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 7 | w14 << 25) ^ (w14 >> 18 | w14 << 14) ^ w14 >> 3) + w6 + ((w11 >> 17 | w11 << 15) ^ (w11 >> 19 | w11 << 13) ^ w11 >> 10);
    cc = cc + ((hh >> 6 | hh << 26) ^ (hh >> 11 | hh << 21) ^ (hh >> 25 | hh << 7)) + (bb ^ hh & (aa ^ bb)) + 0xa4506ceb + w13;
    gg += cc;
    cc = cc + ((dd >> 2 | dd << 30) ^ (dd >> 13 | dd << 19) ^ (dd >> 22 | dd << 10)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 7 | w15 << 25) ^ (w15 >> 18 | w15 << 14) ^ w15 >> 3) + w7 + ((w12 >> 17 | w12 << 15) ^ (w12 >> 19 | w12 << 13) ^ w12 >> 10);
    bb = bb + ((gg >> 6 | gg << 26) ^ (gg >> 11 | gg << 21) ^ (gg >> 25 | gg << 7)) + (aa ^ gg & (hh ^ aa)) + 0xbef9a3f7 + w14;
    ff += bb;
    bb = bb + ((cc >> 2 | cc << 30) ^ (cc >> 13 | cc << 19) ^ (cc >> 22 | cc << 10)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 7 | w0 << 25) ^ (w0 >> 18 | w0 << 14) ^ w0 >> 3) + w8 + ((w13 >> 17 | w13 << 15) ^ (w13 >> 19 | w13 << 13) ^ w13 >> 10);
    aa = aa + ((ff >> 6 | ff << 26) ^ (ff >> 11 | ff << 21) ^ (ff >> 25 | ff << 7)) + (hh ^ ff & (gg ^ hh)) + 0xc67178f2 + w15;
    ee += aa;
    aa = aa + ((bb >> 2 | bb << 30) ^ (bb >> 13 | bb << 19) ^ (bb >> 22 | bb << 10)) + ((bb ^ cc) & dd ^ bb & cc);
    a += aa;
    b += bb;
    c += cc;
    d += dd;
    e += ee;
    f += ff;
    g += gg;
    h += hh;
    off += 64;
    blk += 1;
  }
  return Sha256 { ...st, h0: a, h1: b, h2: c, h3: d, h4: e, h5: f, h6: g, h7: h };
}

function __sha256_absorb(own h: Sha256, bs: [u8]): Sha256 {
  let n = bs.len();
  let pos = 0;
  let bl = h.buf_len;
  if (bl > 0) {
    let take = 64 - bl;
    if (take > n) {
      take = n;
    }
    h = Sha256 { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    bl += take;
    pos = take;
    if (bl == 64) {
      h = __sha256_blocks(h, h.buf, 0, 1);
      bl = 0;
    }
  }
  let nb = (n - pos) / 64;
  if (nb > 0) {
    h = __sha256_blocks(h, bs, pos, nb);
    pos += nb * 64;
  }
  if (pos < n) {
    h = Sha256 { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
    bl += n - pos;
  }
  return Sha256 { ...h, buf_len: bl, total: h.total + n as u64 };
}

// Use the returned state for the next update.
pub function (h: Sha256) update(chunk: [u8]): Sha256 {
  h = __sha256_absorb(h, chunk);
  return h;
}

// The padded last block holds the tail of the message, so it is zeroed
// before its release. The state's own buffer holds the same tail until the
// state is dropped.
pub function (h: Sha256) finish(): u8[] {
  let bl = h.buf_len;
  let plen = 64;
  if (bl >= 56) {
    plen = 128;
  }
  let pad = __bytes_into(__zero_u8(plen), 0, h.buf, 0, bl);
  pad = pad.with(bl, 0x80 as u8);
  let bits = h.total << 3 as u64;
  pad = __put_be64(pad, plen - 8, bits);
  let st = __sha256_blocks(h, pad, 0, plen / 64);
  erase(pad);
  let out = __alloc_u8(st.out_len);
  out = __put_be32(out, 0, st.h0);
  out = __put_be32(out, 4, st.h1);
  out = __put_be32(out, 8, st.h2);
  out = __put_be32(out, 12, st.h3);
  out = __put_be32(out, 16, st.h4);
  out = __put_be32(out, 20, st.h5);
  out = __put_be32(out, 24, st.h6);
  if (st.out_len >= 32) {
    out = __put_be32(out, 28, st.h7);
  }
  return out;
}

// The buffer of the state holds the tail of the message, so it is zeroed
// after the digest is made.
function __sha256_last(own h: Sha256): u8[] {
  let out = h.finish();
  erase(h.buf);
  return out;
}

// sha256 calculates the digest of `s`.
pub function sha256(s: [u8]): u8[] {
  let last = sha256_new().update(s);
  return __sha256_last(last);
}

// sha224 calculates the digest of `s`.
pub function sha224(s: [u8]): u8[] {
  let last = sha224_new().update(s);
  return __sha256_last(last);
}

// === SHA-384 and SHA-512 (FIPS 180-4) ===

pub struct Sha512 {
  h0: u64,
  h1: u64,
  h2: u64,
  h3: u64,
  h4: u64,
  h5: u64,
  h6: u64,
  h7: u64,
  // The buffer holds 128 bytes. `buf_len` records the valid byte count.
  buf: u8[],
  buf_len: i32,
  total: u64,
  out_len: i32,
}

pub function sha512_new(): Sha512 {
  return Sha512 {
    h0: 0x6a09e667f3bcc908 as u64, h1: 0xbb67ae8584caa73b as u64, h2: 0x3c6ef372fe94f82b as u64, h3: 0xa54ff53a5f1d36f1 as u64, h4: 0x510e527fade682d1 as u64, h5: 0x9b05688c2b3e6c1f as u64, h6: 0x1f83d9abfb41bd6b as u64, h7: 0x5be0cd19137e2179 as u64,
    buf: __zero_u8(128), buf_len: 0, total: 0 as u64, out_len: 64,
  };
}

pub function sha384_new(): Sha512 {
  return __sha384_iv(__zero_u8(128));
}

function __sha384_iv(own buf: u8[]): Sha512 {
  return Sha512 {
    h0: 0xcbbb9d5dc1059ed8 as u64, h1: 0x629a292a367cd507 as u64, h2: 0x9159015a3070dd17 as u64, h3: 0x152fecd8f70e5939 as u64, h4: 0x67332667ffc00b31 as u64, h5: 0x8eb44a8768581511 as u64, h6: 0xdb0c2e0d64f98fa7 as u64, h7: 0x47b5481dbefa4fa4 as u64,
    buf: buf, buf_len: 0, total: 0 as u64, out_len: 48,
  };
}

// __sha512_blocks updates the state from `nblocks` blocks at byte `from`.
function __sha512_blocks(st: Sha512, bs: [u8], from: i32, nblocks: i32): Sha512 {
  let a = st.h0;
  let b = st.h1;
  let c = st.h2;
  let d = st.h3;
  let e = st.h4;
  let f = st.h5;
  let g = st.h6;
  let h = st.h7;
  let w0 = 0 as u64;
  let w1 = 0 as u64;
  let w2 = 0 as u64;
  let w3 = 0 as u64;
  let w4 = 0 as u64;
  let w5 = 0 as u64;
  let w6 = 0 as u64;
  let w7 = 0 as u64;
  let w8 = 0 as u64;
  let w9 = 0 as u64;
  let w10 = 0 as u64;
  let w11 = 0 as u64;
  let w12 = 0 as u64;
  let w13 = 0 as u64;
  let w14 = 0 as u64;
  let w15 = 0 as u64;
  let off = from;
  let blk = 0;
  while (blk < nblocks) {
    w0 = bs[off] as u64 << 56 as u64 | bs[off + 1] as u64 << 48 as u64 | bs[off + 2] as u64 << 40 as u64 | bs[off + 3] as u64 << 32 as u64 | bs[off + 4] as u64 << 24 as u64 | bs[off + 5] as u64 << 16 as u64 | bs[off + 6] as u64 << 8 as u64 | bs[off + 7] as u64;
    w1 = bs[off + 8] as u64 << 56 as u64 | bs[off + 9] as u64 << 48 as u64 | bs[off + 10] as u64 << 40 as u64 | bs[off + 11] as u64 << 32 as u64 | bs[off + 12] as u64 << 24 as u64 | bs[off + 13] as u64 << 16 as u64 | bs[off + 14] as u64 << 8 as u64 | bs[off + 15] as u64;
    w2 = bs[off + 16] as u64 << 56 as u64 | bs[off + 17] as u64 << 48 as u64 | bs[off + 18] as u64 << 40 as u64 | bs[off + 19] as u64 << 32 as u64 | bs[off + 20] as u64 << 24 as u64 | bs[off + 21] as u64 << 16 as u64 | bs[off + 22] as u64 << 8 as u64 | bs[off + 23] as u64;
    w3 = bs[off + 24] as u64 << 56 as u64 | bs[off + 25] as u64 << 48 as u64 | bs[off + 26] as u64 << 40 as u64 | bs[off + 27] as u64 << 32 as u64 | bs[off + 28] as u64 << 24 as u64 | bs[off + 29] as u64 << 16 as u64 | bs[off + 30] as u64 << 8 as u64 | bs[off + 31] as u64;
    w4 = bs[off + 32] as u64 << 56 as u64 | bs[off + 33] as u64 << 48 as u64 | bs[off + 34] as u64 << 40 as u64 | bs[off + 35] as u64 << 32 as u64 | bs[off + 36] as u64 << 24 as u64 | bs[off + 37] as u64 << 16 as u64 | bs[off + 38] as u64 << 8 as u64 | bs[off + 39] as u64;
    w5 = bs[off + 40] as u64 << 56 as u64 | bs[off + 41] as u64 << 48 as u64 | bs[off + 42] as u64 << 40 as u64 | bs[off + 43] as u64 << 32 as u64 | bs[off + 44] as u64 << 24 as u64 | bs[off + 45] as u64 << 16 as u64 | bs[off + 46] as u64 << 8 as u64 | bs[off + 47] as u64;
    w6 = bs[off + 48] as u64 << 56 as u64 | bs[off + 49] as u64 << 48 as u64 | bs[off + 50] as u64 << 40 as u64 | bs[off + 51] as u64 << 32 as u64 | bs[off + 52] as u64 << 24 as u64 | bs[off + 53] as u64 << 16 as u64 | bs[off + 54] as u64 << 8 as u64 | bs[off + 55] as u64;
    w7 = bs[off + 56] as u64 << 56 as u64 | bs[off + 57] as u64 << 48 as u64 | bs[off + 58] as u64 << 40 as u64 | bs[off + 59] as u64 << 32 as u64 | bs[off + 60] as u64 << 24 as u64 | bs[off + 61] as u64 << 16 as u64 | bs[off + 62] as u64 << 8 as u64 | bs[off + 63] as u64;
    w8 = bs[off + 64] as u64 << 56 as u64 | bs[off + 65] as u64 << 48 as u64 | bs[off + 66] as u64 << 40 as u64 | bs[off + 67] as u64 << 32 as u64 | bs[off + 68] as u64 << 24 as u64 | bs[off + 69] as u64 << 16 as u64 | bs[off + 70] as u64 << 8 as u64 | bs[off + 71] as u64;
    w9 = bs[off + 72] as u64 << 56 as u64 | bs[off + 73] as u64 << 48 as u64 | bs[off + 74] as u64 << 40 as u64 | bs[off + 75] as u64 << 32 as u64 | bs[off + 76] as u64 << 24 as u64 | bs[off + 77] as u64 << 16 as u64 | bs[off + 78] as u64 << 8 as u64 | bs[off + 79] as u64;
    w10 = bs[off + 80] as u64 << 56 as u64 | bs[off + 81] as u64 << 48 as u64 | bs[off + 82] as u64 << 40 as u64 | bs[off + 83] as u64 << 32 as u64 | bs[off + 84] as u64 << 24 as u64 | bs[off + 85] as u64 << 16 as u64 | bs[off + 86] as u64 << 8 as u64 | bs[off + 87] as u64;
    w11 = bs[off + 88] as u64 << 56 as u64 | bs[off + 89] as u64 << 48 as u64 | bs[off + 90] as u64 << 40 as u64 | bs[off + 91] as u64 << 32 as u64 | bs[off + 92] as u64 << 24 as u64 | bs[off + 93] as u64 << 16 as u64 | bs[off + 94] as u64 << 8 as u64 | bs[off + 95] as u64;
    w12 = bs[off + 96] as u64 << 56 as u64 | bs[off + 97] as u64 << 48 as u64 | bs[off + 98] as u64 << 40 as u64 | bs[off + 99] as u64 << 32 as u64 | bs[off + 100] as u64 << 24 as u64 | bs[off + 101] as u64 << 16 as u64 | bs[off + 102] as u64 << 8 as u64 | bs[off + 103] as u64;
    w13 = bs[off + 104] as u64 << 56 as u64 | bs[off + 105] as u64 << 48 as u64 | bs[off + 106] as u64 << 40 as u64 | bs[off + 107] as u64 << 32 as u64 | bs[off + 108] as u64 << 24 as u64 | bs[off + 109] as u64 << 16 as u64 | bs[off + 110] as u64 << 8 as u64 | bs[off + 111] as u64;
    w14 = bs[off + 112] as u64 << 56 as u64 | bs[off + 113] as u64 << 48 as u64 | bs[off + 114] as u64 << 40 as u64 | bs[off + 115] as u64 << 32 as u64 | bs[off + 116] as u64 << 24 as u64 | bs[off + 117] as u64 << 16 as u64 | bs[off + 118] as u64 << 8 as u64 | bs[off + 119] as u64;
    w15 = bs[off + 120] as u64 << 56 as u64 | bs[off + 121] as u64 << 48 as u64 | bs[off + 122] as u64 << 40 as u64 | bs[off + 123] as u64 << 32 as u64 | bs[off + 124] as u64 << 24 as u64 | bs[off + 125] as u64 << 16 as u64 | bs[off + 126] as u64 << 8 as u64 | bs[off + 127] as u64;
    let aa = a;
    let bb = b;
    let cc = c;
    let dd = d;
    let ee = e;
    let ff = f;
    let gg = g;
    let hh = h;
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0x428a2f98d728ae22 as u64 + w0;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0x7137449123ef65cd as u64 + w1;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0xb5c0fbcfec4d3b2f as u64 + w2;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0xe9b5dba58189dbbc as u64 + w3;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x3956c25bf348b538 as u64 + w4;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x59f111f1b605d019 as u64 + w5;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x923f82a4af194f9b as u64 + w6;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0xab1c5ed5da6d8118 as u64 + w7;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0xd807aa98a3030242 as u64 + w8;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0x12835b0145706fbe as u64 + w9;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0x243185be4ee4b28c as u64 + w10;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0x550c7dc3d5ffb4e2 as u64 + w11;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x72be5d74f27b896f as u64 + w12;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x80deb1fe3b1696b1 as u64 + w13;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x9bdc06a725c71235 as u64 + w14;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0xc19bf174cf692694 as u64 + w15;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 1 as u64 | w1 << 63 as u64) ^ (w1 >> 8 as u64 | w1 << 56 as u64) ^ w1 >> 7 as u64) + w9 + ((w14 >> 19 as u64 | w14 << 45 as u64) ^ (w14 >> 61 as u64 | w14 << 3 as u64) ^ w14 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0xe49b69c19ef14ad2 as u64 + w0;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 1 as u64 | w2 << 63 as u64) ^ (w2 >> 8 as u64 | w2 << 56 as u64) ^ w2 >> 7 as u64) + w10 + ((w15 >> 19 as u64 | w15 << 45 as u64) ^ (w15 >> 61 as u64 | w15 << 3 as u64) ^ w15 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0xefbe4786384f25e3 as u64 + w1;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 1 as u64 | w3 << 63 as u64) ^ (w3 >> 8 as u64 | w3 << 56 as u64) ^ w3 >> 7 as u64) + w11 + ((w0 >> 19 as u64 | w0 << 45 as u64) ^ (w0 >> 61 as u64 | w0 << 3 as u64) ^ w0 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0x0fc19dc68b8cd5b5 as u64 + w2;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 1 as u64 | w4 << 63 as u64) ^ (w4 >> 8 as u64 | w4 << 56 as u64) ^ w4 >> 7 as u64) + w12 + ((w1 >> 19 as u64 | w1 << 45 as u64) ^ (w1 >> 61 as u64 | w1 << 3 as u64) ^ w1 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0x240ca1cc77ac9c65 as u64 + w3;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 1 as u64 | w5 << 63 as u64) ^ (w5 >> 8 as u64 | w5 << 56 as u64) ^ w5 >> 7 as u64) + w13 + ((w2 >> 19 as u64 | w2 << 45 as u64) ^ (w2 >> 61 as u64 | w2 << 3 as u64) ^ w2 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x2de92c6f592b0275 as u64 + w4;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 1 as u64 | w6 << 63 as u64) ^ (w6 >> 8 as u64 | w6 << 56 as u64) ^ w6 >> 7 as u64) + w14 + ((w3 >> 19 as u64 | w3 << 45 as u64) ^ (w3 >> 61 as u64 | w3 << 3 as u64) ^ w3 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x4a7484aa6ea6e483 as u64 + w5;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 1 as u64 | w7 << 63 as u64) ^ (w7 >> 8 as u64 | w7 << 56 as u64) ^ w7 >> 7 as u64) + w15 + ((w4 >> 19 as u64 | w4 << 45 as u64) ^ (w4 >> 61 as u64 | w4 << 3 as u64) ^ w4 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x5cb0a9dcbd41fbd4 as u64 + w6;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 1 as u64 | w8 << 63 as u64) ^ (w8 >> 8 as u64 | w8 << 56 as u64) ^ w8 >> 7 as u64) + w0 + ((w5 >> 19 as u64 | w5 << 45 as u64) ^ (w5 >> 61 as u64 | w5 << 3 as u64) ^ w5 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x76f988da831153b5 as u64 + w7;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 1 as u64 | w9 << 63 as u64) ^ (w9 >> 8 as u64 | w9 << 56 as u64) ^ w9 >> 7 as u64) + w1 + ((w6 >> 19 as u64 | w6 << 45 as u64) ^ (w6 >> 61 as u64 | w6 << 3 as u64) ^ w6 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0x983e5152ee66dfab as u64 + w8;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 1 as u64 | w10 << 63 as u64) ^ (w10 >> 8 as u64 | w10 << 56 as u64) ^ w10 >> 7 as u64) + w2 + ((w7 >> 19 as u64 | w7 << 45 as u64) ^ (w7 >> 61 as u64 | w7 << 3 as u64) ^ w7 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0xa831c66d2db43210 as u64 + w9;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 1 as u64 | w11 << 63 as u64) ^ (w11 >> 8 as u64 | w11 << 56 as u64) ^ w11 >> 7 as u64) + w3 + ((w8 >> 19 as u64 | w8 << 45 as u64) ^ (w8 >> 61 as u64 | w8 << 3 as u64) ^ w8 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0xb00327c898fb213f as u64 + w10;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 1 as u64 | w12 << 63 as u64) ^ (w12 >> 8 as u64 | w12 << 56 as u64) ^ w12 >> 7 as u64) + w4 + ((w9 >> 19 as u64 | w9 << 45 as u64) ^ (w9 >> 61 as u64 | w9 << 3 as u64) ^ w9 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0xbf597fc7beef0ee4 as u64 + w11;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 1 as u64 | w13 << 63 as u64) ^ (w13 >> 8 as u64 | w13 << 56 as u64) ^ w13 >> 7 as u64) + w5 + ((w10 >> 19 as u64 | w10 << 45 as u64) ^ (w10 >> 61 as u64 | w10 << 3 as u64) ^ w10 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0xc6e00bf33da88fc2 as u64 + w12;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 1 as u64 | w14 << 63 as u64) ^ (w14 >> 8 as u64 | w14 << 56 as u64) ^ w14 >> 7 as u64) + w6 + ((w11 >> 19 as u64 | w11 << 45 as u64) ^ (w11 >> 61 as u64 | w11 << 3 as u64) ^ w11 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0xd5a79147930aa725 as u64 + w13;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 1 as u64 | w15 << 63 as u64) ^ (w15 >> 8 as u64 | w15 << 56 as u64) ^ w15 >> 7 as u64) + w7 + ((w12 >> 19 as u64 | w12 << 45 as u64) ^ (w12 >> 61 as u64 | w12 << 3 as u64) ^ w12 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x06ca6351e003826f as u64 + w14;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 1 as u64 | w0 << 63 as u64) ^ (w0 >> 8 as u64 | w0 << 56 as u64) ^ w0 >> 7 as u64) + w8 + ((w13 >> 19 as u64 | w13 << 45 as u64) ^ (w13 >> 61 as u64 | w13 << 3 as u64) ^ w13 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x142929670a0e6e70 as u64 + w15;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 1 as u64 | w1 << 63 as u64) ^ (w1 >> 8 as u64 | w1 << 56 as u64) ^ w1 >> 7 as u64) + w9 + ((w14 >> 19 as u64 | w14 << 45 as u64) ^ (w14 >> 61 as u64 | w14 << 3 as u64) ^ w14 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0x27b70a8546d22ffc as u64 + w0;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 1 as u64 | w2 << 63 as u64) ^ (w2 >> 8 as u64 | w2 << 56 as u64) ^ w2 >> 7 as u64) + w10 + ((w15 >> 19 as u64 | w15 << 45 as u64) ^ (w15 >> 61 as u64 | w15 << 3 as u64) ^ w15 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0x2e1b21385c26c926 as u64 + w1;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 1 as u64 | w3 << 63 as u64) ^ (w3 >> 8 as u64 | w3 << 56 as u64) ^ w3 >> 7 as u64) + w11 + ((w0 >> 19 as u64 | w0 << 45 as u64) ^ (w0 >> 61 as u64 | w0 << 3 as u64) ^ w0 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0x4d2c6dfc5ac42aed as u64 + w2;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 1 as u64 | w4 << 63 as u64) ^ (w4 >> 8 as u64 | w4 << 56 as u64) ^ w4 >> 7 as u64) + w12 + ((w1 >> 19 as u64 | w1 << 45 as u64) ^ (w1 >> 61 as u64 | w1 << 3 as u64) ^ w1 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0x53380d139d95b3df as u64 + w3;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 1 as u64 | w5 << 63 as u64) ^ (w5 >> 8 as u64 | w5 << 56 as u64) ^ w5 >> 7 as u64) + w13 + ((w2 >> 19 as u64 | w2 << 45 as u64) ^ (w2 >> 61 as u64 | w2 << 3 as u64) ^ w2 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x650a73548baf63de as u64 + w4;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 1 as u64 | w6 << 63 as u64) ^ (w6 >> 8 as u64 | w6 << 56 as u64) ^ w6 >> 7 as u64) + w14 + ((w3 >> 19 as u64 | w3 << 45 as u64) ^ (w3 >> 61 as u64 | w3 << 3 as u64) ^ w3 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x766a0abb3c77b2a8 as u64 + w5;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 1 as u64 | w7 << 63 as u64) ^ (w7 >> 8 as u64 | w7 << 56 as u64) ^ w7 >> 7 as u64) + w15 + ((w4 >> 19 as u64 | w4 << 45 as u64) ^ (w4 >> 61 as u64 | w4 << 3 as u64) ^ w4 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x81c2c92e47edaee6 as u64 + w6;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 1 as u64 | w8 << 63 as u64) ^ (w8 >> 8 as u64 | w8 << 56 as u64) ^ w8 >> 7 as u64) + w0 + ((w5 >> 19 as u64 | w5 << 45 as u64) ^ (w5 >> 61 as u64 | w5 << 3 as u64) ^ w5 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x92722c851482353b as u64 + w7;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 1 as u64 | w9 << 63 as u64) ^ (w9 >> 8 as u64 | w9 << 56 as u64) ^ w9 >> 7 as u64) + w1 + ((w6 >> 19 as u64 | w6 << 45 as u64) ^ (w6 >> 61 as u64 | w6 << 3 as u64) ^ w6 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0xa2bfe8a14cf10364 as u64 + w8;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 1 as u64 | w10 << 63 as u64) ^ (w10 >> 8 as u64 | w10 << 56 as u64) ^ w10 >> 7 as u64) + w2 + ((w7 >> 19 as u64 | w7 << 45 as u64) ^ (w7 >> 61 as u64 | w7 << 3 as u64) ^ w7 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0xa81a664bbc423001 as u64 + w9;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 1 as u64 | w11 << 63 as u64) ^ (w11 >> 8 as u64 | w11 << 56 as u64) ^ w11 >> 7 as u64) + w3 + ((w8 >> 19 as u64 | w8 << 45 as u64) ^ (w8 >> 61 as u64 | w8 << 3 as u64) ^ w8 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0xc24b8b70d0f89791 as u64 + w10;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 1 as u64 | w12 << 63 as u64) ^ (w12 >> 8 as u64 | w12 << 56 as u64) ^ w12 >> 7 as u64) + w4 + ((w9 >> 19 as u64 | w9 << 45 as u64) ^ (w9 >> 61 as u64 | w9 << 3 as u64) ^ w9 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0xc76c51a30654be30 as u64 + w11;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 1 as u64 | w13 << 63 as u64) ^ (w13 >> 8 as u64 | w13 << 56 as u64) ^ w13 >> 7 as u64) + w5 + ((w10 >> 19 as u64 | w10 << 45 as u64) ^ (w10 >> 61 as u64 | w10 << 3 as u64) ^ w10 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0xd192e819d6ef5218 as u64 + w12;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 1 as u64 | w14 << 63 as u64) ^ (w14 >> 8 as u64 | w14 << 56 as u64) ^ w14 >> 7 as u64) + w6 + ((w11 >> 19 as u64 | w11 << 45 as u64) ^ (w11 >> 61 as u64 | w11 << 3 as u64) ^ w11 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0xd69906245565a910 as u64 + w13;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 1 as u64 | w15 << 63 as u64) ^ (w15 >> 8 as u64 | w15 << 56 as u64) ^ w15 >> 7 as u64) + w7 + ((w12 >> 19 as u64 | w12 << 45 as u64) ^ (w12 >> 61 as u64 | w12 << 3 as u64) ^ w12 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0xf40e35855771202a as u64 + w14;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 1 as u64 | w0 << 63 as u64) ^ (w0 >> 8 as u64 | w0 << 56 as u64) ^ w0 >> 7 as u64) + w8 + ((w13 >> 19 as u64 | w13 << 45 as u64) ^ (w13 >> 61 as u64 | w13 << 3 as u64) ^ w13 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x106aa07032bbd1b8 as u64 + w15;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 1 as u64 | w1 << 63 as u64) ^ (w1 >> 8 as u64 | w1 << 56 as u64) ^ w1 >> 7 as u64) + w9 + ((w14 >> 19 as u64 | w14 << 45 as u64) ^ (w14 >> 61 as u64 | w14 << 3 as u64) ^ w14 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0x19a4c116b8d2d0c8 as u64 + w0;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 1 as u64 | w2 << 63 as u64) ^ (w2 >> 8 as u64 | w2 << 56 as u64) ^ w2 >> 7 as u64) + w10 + ((w15 >> 19 as u64 | w15 << 45 as u64) ^ (w15 >> 61 as u64 | w15 << 3 as u64) ^ w15 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0x1e376c085141ab53 as u64 + w1;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 1 as u64 | w3 << 63 as u64) ^ (w3 >> 8 as u64 | w3 << 56 as u64) ^ w3 >> 7 as u64) + w11 + ((w0 >> 19 as u64 | w0 << 45 as u64) ^ (w0 >> 61 as u64 | w0 << 3 as u64) ^ w0 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0x2748774cdf8eeb99 as u64 + w2;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 1 as u64 | w4 << 63 as u64) ^ (w4 >> 8 as u64 | w4 << 56 as u64) ^ w4 >> 7 as u64) + w12 + ((w1 >> 19 as u64 | w1 << 45 as u64) ^ (w1 >> 61 as u64 | w1 << 3 as u64) ^ w1 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0x34b0bcb5e19b48a8 as u64 + w3;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 1 as u64 | w5 << 63 as u64) ^ (w5 >> 8 as u64 | w5 << 56 as u64) ^ w5 >> 7 as u64) + w13 + ((w2 >> 19 as u64 | w2 << 45 as u64) ^ (w2 >> 61 as u64 | w2 << 3 as u64) ^ w2 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x391c0cb3c5c95a63 as u64 + w4;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 1 as u64 | w6 << 63 as u64) ^ (w6 >> 8 as u64 | w6 << 56 as u64) ^ w6 >> 7 as u64) + w14 + ((w3 >> 19 as u64 | w3 << 45 as u64) ^ (w3 >> 61 as u64 | w3 << 3 as u64) ^ w3 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x4ed8aa4ae3418acb as u64 + w5;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 1 as u64 | w7 << 63 as u64) ^ (w7 >> 8 as u64 | w7 << 56 as u64) ^ w7 >> 7 as u64) + w15 + ((w4 >> 19 as u64 | w4 << 45 as u64) ^ (w4 >> 61 as u64 | w4 << 3 as u64) ^ w4 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x5b9cca4f7763e373 as u64 + w6;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 1 as u64 | w8 << 63 as u64) ^ (w8 >> 8 as u64 | w8 << 56 as u64) ^ w8 >> 7 as u64) + w0 + ((w5 >> 19 as u64 | w5 << 45 as u64) ^ (w5 >> 61 as u64 | w5 << 3 as u64) ^ w5 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x682e6ff3d6b2b8a3 as u64 + w7;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 1 as u64 | w9 << 63 as u64) ^ (w9 >> 8 as u64 | w9 << 56 as u64) ^ w9 >> 7 as u64) + w1 + ((w6 >> 19 as u64 | w6 << 45 as u64) ^ (w6 >> 61 as u64 | w6 << 3 as u64) ^ w6 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0x748f82ee5defb2fc as u64 + w8;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 1 as u64 | w10 << 63 as u64) ^ (w10 >> 8 as u64 | w10 << 56 as u64) ^ w10 >> 7 as u64) + w2 + ((w7 >> 19 as u64 | w7 << 45 as u64) ^ (w7 >> 61 as u64 | w7 << 3 as u64) ^ w7 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0x78a5636f43172f60 as u64 + w9;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 1 as u64 | w11 << 63 as u64) ^ (w11 >> 8 as u64 | w11 << 56 as u64) ^ w11 >> 7 as u64) + w3 + ((w8 >> 19 as u64 | w8 << 45 as u64) ^ (w8 >> 61 as u64 | w8 << 3 as u64) ^ w8 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0x84c87814a1f0ab72 as u64 + w10;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 1 as u64 | w12 << 63 as u64) ^ (w12 >> 8 as u64 | w12 << 56 as u64) ^ w12 >> 7 as u64) + w4 + ((w9 >> 19 as u64 | w9 << 45 as u64) ^ (w9 >> 61 as u64 | w9 << 3 as u64) ^ w9 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0x8cc702081a6439ec as u64 + w11;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 1 as u64 | w13 << 63 as u64) ^ (w13 >> 8 as u64 | w13 << 56 as u64) ^ w13 >> 7 as u64) + w5 + ((w10 >> 19 as u64 | w10 << 45 as u64) ^ (w10 >> 61 as u64 | w10 << 3 as u64) ^ w10 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x90befffa23631e28 as u64 + w12;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 1 as u64 | w14 << 63 as u64) ^ (w14 >> 8 as u64 | w14 << 56 as u64) ^ w14 >> 7 as u64) + w6 + ((w11 >> 19 as u64 | w11 << 45 as u64) ^ (w11 >> 61 as u64 | w11 << 3 as u64) ^ w11 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0xa4506cebde82bde9 as u64 + w13;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 1 as u64 | w15 << 63 as u64) ^ (w15 >> 8 as u64 | w15 << 56 as u64) ^ w15 >> 7 as u64) + w7 + ((w12 >> 19 as u64 | w12 << 45 as u64) ^ (w12 >> 61 as u64 | w12 << 3 as u64) ^ w12 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0xbef9a3f7b2c67915 as u64 + w14;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 1 as u64 | w0 << 63 as u64) ^ (w0 >> 8 as u64 | w0 << 56 as u64) ^ w0 >> 7 as u64) + w8 + ((w13 >> 19 as u64 | w13 << 45 as u64) ^ (w13 >> 61 as u64 | w13 << 3 as u64) ^ w13 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0xc67178f2e372532b as u64 + w15;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w0 = w0 + ((w1 >> 1 as u64 | w1 << 63 as u64) ^ (w1 >> 8 as u64 | w1 << 56 as u64) ^ w1 >> 7 as u64) + w9 + ((w14 >> 19 as u64 | w14 << 45 as u64) ^ (w14 >> 61 as u64 | w14 << 3 as u64) ^ w14 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0xca273eceea26619c as u64 + w0;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w1 = w1 + ((w2 >> 1 as u64 | w2 << 63 as u64) ^ (w2 >> 8 as u64 | w2 << 56 as u64) ^ w2 >> 7 as u64) + w10 + ((w15 >> 19 as u64 | w15 << 45 as u64) ^ (w15 >> 61 as u64 | w15 << 3 as u64) ^ w15 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0xd186b8c721c0c207 as u64 + w1;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w2 = w2 + ((w3 >> 1 as u64 | w3 << 63 as u64) ^ (w3 >> 8 as u64 | w3 << 56 as u64) ^ w3 >> 7 as u64) + w11 + ((w0 >> 19 as u64 | w0 << 45 as u64) ^ (w0 >> 61 as u64 | w0 << 3 as u64) ^ w0 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0xeada7dd6cde0eb1e as u64 + w2;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w3 = w3 + ((w4 >> 1 as u64 | w4 << 63 as u64) ^ (w4 >> 8 as u64 | w4 << 56 as u64) ^ w4 >> 7 as u64) + w12 + ((w1 >> 19 as u64 | w1 << 45 as u64) ^ (w1 >> 61 as u64 | w1 << 3 as u64) ^ w1 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0xf57d4f7fee6ed178 as u64 + w3;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w4 = w4 + ((w5 >> 1 as u64 | w5 << 63 as u64) ^ (w5 >> 8 as u64 | w5 << 56 as u64) ^ w5 >> 7 as u64) + w13 + ((w2 >> 19 as u64 | w2 << 45 as u64) ^ (w2 >> 61 as u64 | w2 << 3 as u64) ^ w2 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x06f067aa72176fba as u64 + w4;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w5 = w5 + ((w6 >> 1 as u64 | w6 << 63 as u64) ^ (w6 >> 8 as u64 | w6 << 56 as u64) ^ w6 >> 7 as u64) + w14 + ((w3 >> 19 as u64 | w3 << 45 as u64) ^ (w3 >> 61 as u64 | w3 << 3 as u64) ^ w3 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x0a637dc5a2c898a6 as u64 + w5;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w6 = w6 + ((w7 >> 1 as u64 | w7 << 63 as u64) ^ (w7 >> 8 as u64 | w7 << 56 as u64) ^ w7 >> 7 as u64) + w15 + ((w4 >> 19 as u64 | w4 << 45 as u64) ^ (w4 >> 61 as u64 | w4 << 3 as u64) ^ w4 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x113f9804bef90dae as u64 + w6;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w7 = w7 + ((w8 >> 1 as u64 | w8 << 63 as u64) ^ (w8 >> 8 as u64 | w8 << 56 as u64) ^ w8 >> 7 as u64) + w0 + ((w5 >> 19 as u64 | w5 << 45 as u64) ^ (w5 >> 61 as u64 | w5 << 3 as u64) ^ w5 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x1b710b35131c471b as u64 + w7;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    w8 = w8 + ((w9 >> 1 as u64 | w9 << 63 as u64) ^ (w9 >> 8 as u64 | w9 << 56 as u64) ^ w9 >> 7 as u64) + w1 + ((w6 >> 19 as u64 | w6 << 45 as u64) ^ (w6 >> 61 as u64 | w6 << 3 as u64) ^ w6 >> 6 as u64);
    hh = hh + ((ee >> 14 as u64 | ee << 50 as u64) ^ (ee >> 18 as u64 | ee << 46 as u64) ^ (ee >> 41 as u64 | ee << 23 as u64)) + (gg ^ ee & (ff ^ gg)) + 0x28db77f523047d84 as u64 + w8;
    dd += hh;
    hh = hh + ((aa >> 28 as u64 | aa << 36 as u64) ^ (aa >> 34 as u64 | aa << 30 as u64) ^ (aa >> 39 as u64 | aa << 25 as u64)) + ((aa ^ bb) & cc ^ aa & bb);
    w9 = w9 + ((w10 >> 1 as u64 | w10 << 63 as u64) ^ (w10 >> 8 as u64 | w10 << 56 as u64) ^ w10 >> 7 as u64) + w2 + ((w7 >> 19 as u64 | w7 << 45 as u64) ^ (w7 >> 61 as u64 | w7 << 3 as u64) ^ w7 >> 6 as u64);
    gg = gg + ((dd >> 14 as u64 | dd << 50 as u64) ^ (dd >> 18 as u64 | dd << 46 as u64) ^ (dd >> 41 as u64 | dd << 23 as u64)) + (ff ^ dd & (ee ^ ff)) + 0x32caab7b40c72493 as u64 + w9;
    cc += gg;
    gg = gg + ((hh >> 28 as u64 | hh << 36 as u64) ^ (hh >> 34 as u64 | hh << 30 as u64) ^ (hh >> 39 as u64 | hh << 25 as u64)) + ((hh ^ aa) & bb ^ hh & aa);
    w10 = w10 + ((w11 >> 1 as u64 | w11 << 63 as u64) ^ (w11 >> 8 as u64 | w11 << 56 as u64) ^ w11 >> 7 as u64) + w3 + ((w8 >> 19 as u64 | w8 << 45 as u64) ^ (w8 >> 61 as u64 | w8 << 3 as u64) ^ w8 >> 6 as u64);
    ff = ff + ((cc >> 14 as u64 | cc << 50 as u64) ^ (cc >> 18 as u64 | cc << 46 as u64) ^ (cc >> 41 as u64 | cc << 23 as u64)) + (ee ^ cc & (dd ^ ee)) + 0x3c9ebe0a15c9bebc as u64 + w10;
    bb += ff;
    ff = ff + ((gg >> 28 as u64 | gg << 36 as u64) ^ (gg >> 34 as u64 | gg << 30 as u64) ^ (gg >> 39 as u64 | gg << 25 as u64)) + ((gg ^ hh) & aa ^ gg & hh);
    w11 = w11 + ((w12 >> 1 as u64 | w12 << 63 as u64) ^ (w12 >> 8 as u64 | w12 << 56 as u64) ^ w12 >> 7 as u64) + w4 + ((w9 >> 19 as u64 | w9 << 45 as u64) ^ (w9 >> 61 as u64 | w9 << 3 as u64) ^ w9 >> 6 as u64);
    ee = ee + ((bb >> 14 as u64 | bb << 50 as u64) ^ (bb >> 18 as u64 | bb << 46 as u64) ^ (bb >> 41 as u64 | bb << 23 as u64)) + (dd ^ bb & (cc ^ dd)) + 0x431d67c49c100d4c as u64 + w11;
    aa += ee;
    ee = ee + ((ff >> 28 as u64 | ff << 36 as u64) ^ (ff >> 34 as u64 | ff << 30 as u64) ^ (ff >> 39 as u64 | ff << 25 as u64)) + ((ff ^ gg) & hh ^ ff & gg);
    w12 = w12 + ((w13 >> 1 as u64 | w13 << 63 as u64) ^ (w13 >> 8 as u64 | w13 << 56 as u64) ^ w13 >> 7 as u64) + w5 + ((w10 >> 19 as u64 | w10 << 45 as u64) ^ (w10 >> 61 as u64 | w10 << 3 as u64) ^ w10 >> 6 as u64);
    dd = dd + ((aa >> 14 as u64 | aa << 50 as u64) ^ (aa >> 18 as u64 | aa << 46 as u64) ^ (aa >> 41 as u64 | aa << 23 as u64)) + (cc ^ aa & (bb ^ cc)) + 0x4cc5d4becb3e42b6 as u64 + w12;
    hh += dd;
    dd = dd + ((ee >> 28 as u64 | ee << 36 as u64) ^ (ee >> 34 as u64 | ee << 30 as u64) ^ (ee >> 39 as u64 | ee << 25 as u64)) + ((ee ^ ff) & gg ^ ee & ff);
    w13 = w13 + ((w14 >> 1 as u64 | w14 << 63 as u64) ^ (w14 >> 8 as u64 | w14 << 56 as u64) ^ w14 >> 7 as u64) + w6 + ((w11 >> 19 as u64 | w11 << 45 as u64) ^ (w11 >> 61 as u64 | w11 << 3 as u64) ^ w11 >> 6 as u64);
    cc = cc + ((hh >> 14 as u64 | hh << 50 as u64) ^ (hh >> 18 as u64 | hh << 46 as u64) ^ (hh >> 41 as u64 | hh << 23 as u64)) + (bb ^ hh & (aa ^ bb)) + 0x597f299cfc657e2a as u64 + w13;
    gg += cc;
    cc = cc + ((dd >> 28 as u64 | dd << 36 as u64) ^ (dd >> 34 as u64 | dd << 30 as u64) ^ (dd >> 39 as u64 | dd << 25 as u64)) + ((dd ^ ee) & ff ^ dd & ee);
    w14 = w14 + ((w15 >> 1 as u64 | w15 << 63 as u64) ^ (w15 >> 8 as u64 | w15 << 56 as u64) ^ w15 >> 7 as u64) + w7 + ((w12 >> 19 as u64 | w12 << 45 as u64) ^ (w12 >> 61 as u64 | w12 << 3 as u64) ^ w12 >> 6 as u64);
    bb = bb + ((gg >> 14 as u64 | gg << 50 as u64) ^ (gg >> 18 as u64 | gg << 46 as u64) ^ (gg >> 41 as u64 | gg << 23 as u64)) + (aa ^ gg & (hh ^ aa)) + 0x5fcb6fab3ad6faec as u64 + w14;
    ff += bb;
    bb = bb + ((cc >> 28 as u64 | cc << 36 as u64) ^ (cc >> 34 as u64 | cc << 30 as u64) ^ (cc >> 39 as u64 | cc << 25 as u64)) + ((cc ^ dd) & ee ^ cc & dd);
    w15 = w15 + ((w0 >> 1 as u64 | w0 << 63 as u64) ^ (w0 >> 8 as u64 | w0 << 56 as u64) ^ w0 >> 7 as u64) + w8 + ((w13 >> 19 as u64 | w13 << 45 as u64) ^ (w13 >> 61 as u64 | w13 << 3 as u64) ^ w13 >> 6 as u64);
    aa = aa + ((ff >> 14 as u64 | ff << 50 as u64) ^ (ff >> 18 as u64 | ff << 46 as u64) ^ (ff >> 41 as u64 | ff << 23 as u64)) + (hh ^ ff & (gg ^ hh)) + 0x6c44198c4a475817 as u64 + w15;
    ee += aa;
    aa = aa + ((bb >> 28 as u64 | bb << 36 as u64) ^ (bb >> 34 as u64 | bb << 30 as u64) ^ (bb >> 39 as u64 | bb << 25 as u64)) + ((bb ^ cc) & dd ^ bb & cc);
    a += aa;
    b += bb;
    c += cc;
    d += dd;
    e += ee;
    f += ff;
    g += gg;
    h += hh;
    off += 128;
    blk += 1;
  }
  return Sha512 { ...st, h0: a, h1: b, h2: c, h3: d, h4: e, h5: f, h6: g, h7: h };
}

function __sha512_absorb(own h: Sha512, bs: [u8]): Sha512 {
  let n = bs.len();
  let pos = 0;
  let bl = h.buf_len;
  if (bl > 0) {
    let take = 128 - bl;
    if (take > n) {
      take = n;
    }
    h = Sha512 { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    bl += take;
    pos = take;
    if (bl == 128) {
      h = __sha512_blocks(h, h.buf, 0, 1);
      bl = 0;
    }
  }
  let nb = (n - pos) / 128;
  if (nb > 0) {
    h = __sha512_blocks(h, bs, pos, nb);
    pos += nb * 128;
  }
  if (pos < n) {
    h = Sha512 { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
    bl += n - pos;
  }
  return Sha512 { ...h, buf_len: bl, total: h.total + n as u64 };
}

// Use the returned state for the next update.
pub function (h: Sha512) update(chunk: [u8]): Sha512 {
  h = __sha512_absorb(h, chunk);
  return h;
}

// The padded last block holds the tail of the message, so it is zeroed
// before its release. The state's own buffer holds the same tail until the
// state is dropped.
pub function (h: Sha512) finish(): u8[] {
  let bl = h.buf_len;
  let plen = 128;
  if (bl >= 112) {
    plen = 256;
  }
  let pad = __bytes_into(__zero_u8(plen), 0, h.buf, 0, bl);
  pad = pad.with(bl, 0x80 as u8);
  let bits = h.total << 3 as u64;
  pad = __put_be64(pad, plen - 8, bits);
  let st = __sha512_blocks(h, pad, 0, plen / 128);
  erase(pad);
  let out = __alloc_u8(st.out_len);
  out = __put_be64(out, 0, st.h0);
  out = __put_be64(out, 8, st.h1);
  out = __put_be64(out, 16, st.h2);
  out = __put_be64(out, 24, st.h3);
  out = __put_be64(out, 32, st.h4);
  out = __put_be64(out, 40, st.h5);
  if (st.out_len >= 56) {
    out = __put_be64(out, 48, st.h6);
  }
  if (st.out_len >= 64) {
    out = __put_be64(out, 56, st.h7);
  }
  return out;
}

// The buffer of the state holds the tail of the message, so it is zeroed
// after the digest is made.
function __sha512_last(own h: Sha512): u8[] {
  let out = h.finish();
  erase(h.buf);
  return out;
}

// sha512 calculates the digest of `s`.
pub function sha512(s: [u8]): u8[] {
  let last = sha512_new().update(s);
  return __sha512_last(last);
}

// sha384 calculates the digest of `s`.
pub function sha384(s: [u8]): u8[] {
  let last = sha384_new().update(s);
  return __sha512_last(last);
}

// === SM3 (GB/T 32905-2016) ===

pub struct Sm3 {
  h0: u32,
  h1: u32,
  h2: u32,
  h3: u32,
  h4: u32,
  h5: u32,
  h6: u32,
  h7: u32,
  // The buffer holds 64 bytes. `buf_len` records the valid byte count.
  buf: u8[],
  buf_len: i32,
  total: u64,
  out_len: i32,
}

pub function sm3_new(): Sm3 {
  return Sm3 {
    h0: 0x7380166f, h1: 0x4914b2b9, h2: 0x172442d7, h3: 0xda8a0600, h4: 0xa96f30bc, h5: 0x163138aa, h6: 0xe38dee4d, h7: 0xb0fb0e4e,
    buf: __zero_u8(64), buf_len: 0, total: 0 as u64, out_len: 32,
  };
}

// __sm3_blocks updates the state from `nblocks` blocks at byte `from`.
function __sm3_blocks(st: Sm3, bs: [u8], from: i32, nblocks: i32): Sm3 {
  let a = st.h0;
  let b = st.h1;
  let c = st.h2;
  let d = st.h3;
  let e = st.h4;
  let f = st.h5;
  let g = st.h6;
  let h = st.h7;
  let w0 = 0;
  let w1 = 0;
  let w2 = 0;
  let w3 = 0;
  let w4 = 0;
  let w5 = 0;
  let w6 = 0;
  let w7 = 0;
  let w8 = 0;
  let w9 = 0;
  let w10 = 0;
  let w11 = 0;
  let w12 = 0;
  let w13 = 0;
  let w14 = 0;
  let w15 = 0;
  let w16 = 0;
  let w17 = 0;
  let w18 = 0;
  let w19 = 0;
  let sw = 0;
  let tt = 0;
  let t12 = 0;
  let ss1 = 0;
  let off = from;
  let blk = 0;
  while (blk < nblocks) {
    w0 = bs[off] as u32 << 24 | bs[off + 1] as u32 << 16 | bs[off + 2] as u32 << 8 | bs[off + 3] as u32;
    w1 = bs[off + 4] as u32 << 24 | bs[off + 5] as u32 << 16 | bs[off + 6] as u32 << 8 | bs[off + 7] as u32;
    w2 = bs[off + 8] as u32 << 24 | bs[off + 9] as u32 << 16 | bs[off + 10] as u32 << 8 | bs[off + 11] as u32;
    w3 = bs[off + 12] as u32 << 24 | bs[off + 13] as u32 << 16 | bs[off + 14] as u32 << 8 | bs[off + 15] as u32;
    w4 = bs[off + 16] as u32 << 24 | bs[off + 17] as u32 << 16 | bs[off + 18] as u32 << 8 | bs[off + 19] as u32;
    w5 = bs[off + 20] as u32 << 24 | bs[off + 21] as u32 << 16 | bs[off + 22] as u32 << 8 | bs[off + 23] as u32;
    w6 = bs[off + 24] as u32 << 24 | bs[off + 25] as u32 << 16 | bs[off + 26] as u32 << 8 | bs[off + 27] as u32;
    w7 = bs[off + 28] as u32 << 24 | bs[off + 29] as u32 << 16 | bs[off + 30] as u32 << 8 | bs[off + 31] as u32;
    w8 = bs[off + 32] as u32 << 24 | bs[off + 33] as u32 << 16 | bs[off + 34] as u32 << 8 | bs[off + 35] as u32;
    w9 = bs[off + 36] as u32 << 24 | bs[off + 37] as u32 << 16 | bs[off + 38] as u32 << 8 | bs[off + 39] as u32;
    w10 = bs[off + 40] as u32 << 24 | bs[off + 41] as u32 << 16 | bs[off + 42] as u32 << 8 | bs[off + 43] as u32;
    w11 = bs[off + 44] as u32 << 24 | bs[off + 45] as u32 << 16 | bs[off + 46] as u32 << 8 | bs[off + 47] as u32;
    w12 = bs[off + 48] as u32 << 24 | bs[off + 49] as u32 << 16 | bs[off + 50] as u32 << 8 | bs[off + 51] as u32;
    w13 = bs[off + 52] as u32 << 24 | bs[off + 53] as u32 << 16 | bs[off + 54] as u32 << 8 | bs[off + 55] as u32;
    w14 = bs[off + 56] as u32 << 24 | bs[off + 57] as u32 << 16 | bs[off + 58] as u32 << 8 | bs[off + 59] as u32;
    w15 = bs[off + 60] as u32 << 24 | bs[off + 61] as u32 << 16 | bs[off + 62] as u32 << 8 | bs[off + 63] as u32;
    let aa = a;
    let bb = b;
    let cc = c;
    let dd = d;
    let ee = e;
    let ff = f;
    let gg = g;
    let hh = h;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x79cc4519 >> 25 | t12 + ee + 0x79cc4519 << 7;
    tt = (ee ^ ff ^ gg) + hh + ss1 + w0;
    dd = (aa ^ bb ^ cc) + dd + (ss1 ^ t12) + (w0 ^ w4);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0xf3988a32 >> 25 | t12 + hh + 0xf3988a32 << 7;
    tt = (hh ^ ee ^ ff) + gg + ss1 + w1;
    cc = (dd ^ aa ^ bb) + cc + (ss1 ^ t12) + (w1 ^ w5);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0xe7311465 >> 25 | t12 + gg + 0xe7311465 << 7;
    tt = (gg ^ hh ^ ee) + ff + ss1 + w2;
    bb = (cc ^ dd ^ aa) + bb + (ss1 ^ t12) + (w2 ^ w6);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xce6228cb >> 25 | t12 + ff + 0xce6228cb << 7;
    tt = (ff ^ gg ^ hh) + ee + ss1 + w3;
    aa = (bb ^ cc ^ dd) + aa + (ss1 ^ t12) + (w3 ^ w7);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x9cc45197 >> 25 | t12 + ee + 0x9cc45197 << 7;
    tt = (ee ^ ff ^ gg) + hh + ss1 + w4;
    dd = (aa ^ bb ^ cc) + dd + (ss1 ^ t12) + (w4 ^ w8);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x3988a32f >> 25 | t12 + hh + 0x3988a32f << 7;
    tt = (hh ^ ee ^ ff) + gg + ss1 + w5;
    cc = (dd ^ aa ^ bb) + cc + (ss1 ^ t12) + (w5 ^ w9);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x7311465e >> 25 | t12 + gg + 0x7311465e << 7;
    tt = (gg ^ hh ^ ee) + ff + ss1 + w6;
    bb = (cc ^ dd ^ aa) + bb + (ss1 ^ t12) + (w6 ^ w10);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xe6228cbc >> 25 | t12 + ff + 0xe6228cbc << 7;
    tt = (ff ^ gg ^ hh) + ee + ss1 + w7;
    aa = (bb ^ cc ^ dd) + aa + (ss1 ^ t12) + (w7 ^ w11);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xcc451979 >> 25 | t12 + ee + 0xcc451979 << 7;
    tt = (ee ^ ff ^ gg) + hh + ss1 + w8;
    dd = (aa ^ bb ^ cc) + dd + (ss1 ^ t12) + (w8 ^ w12);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x988a32f3 >> 25 | t12 + hh + 0x988a32f3 << 7;
    tt = (hh ^ ee ^ ff) + gg + ss1 + w9;
    cc = (dd ^ aa ^ bb) + cc + (ss1 ^ t12) + (w9 ^ w13);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x311465e7 >> 25 | t12 + gg + 0x311465e7 << 7;
    tt = (gg ^ hh ^ ee) + ff + ss1 + w10;
    bb = (cc ^ dd ^ aa) + bb + (ss1 ^ t12) + (w10 ^ w14);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x6228cbce >> 25 | t12 + ff + 0x6228cbce << 7;
    tt = (ff ^ gg ^ hh) + ee + ss1 + w11;
    aa = (bb ^ cc ^ dd) + aa + (ss1 ^ t12) + (w11 ^ w15);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w0 ^ w7 ^ (w13 >> 17 | w13 << 15);
    w16 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w3 >> 25 | w3 << 7) ^ w10;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xc451979c >> 25 | t12 + ee + 0xc451979c << 7;
    tt = (ee ^ ff ^ gg) + hh + ss1 + w12;
    dd = (aa ^ bb ^ cc) + dd + (ss1 ^ t12) + (w12 ^ w16);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w1 ^ w8 ^ (w14 >> 17 | w14 << 15);
    w17 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w4 >> 25 | w4 << 7) ^ w11;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x88a32f39 >> 25 | t12 + hh + 0x88a32f39 << 7;
    tt = (hh ^ ee ^ ff) + gg + ss1 + w13;
    cc = (dd ^ aa ^ bb) + cc + (ss1 ^ t12) + (w13 ^ w17);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w2 ^ w9 ^ (w15 >> 17 | w15 << 15);
    w18 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w5 >> 25 | w5 << 7) ^ w12;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x11465e73 >> 25 | t12 + gg + 0x11465e73 << 7;
    tt = (gg ^ hh ^ ee) + ff + ss1 + w14;
    bb = (cc ^ dd ^ aa) + bb + (ss1 ^ t12) + (w14 ^ w18);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w3 ^ w10 ^ (w16 >> 17 | w16 << 15);
    w19 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w6 >> 25 | w6 << 7) ^ w13;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x228cbce6 >> 25 | t12 + ff + 0x228cbce6 << 7;
    tt = (ff ^ gg ^ hh) + ee + ss1 + w15;
    aa = (bb ^ cc ^ dd) + aa + (ss1 ^ t12) + (w15 ^ w19);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w4 ^ w11 ^ (w17 >> 17 | w17 << 15);
    w0 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w7 >> 25 | w7 << 7) ^ w14;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x9d8a7a87 >> 25 | t12 + ee + 0x9d8a7a87 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w16;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w16 ^ w0);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w5 ^ w12 ^ (w18 >> 17 | w18 << 15);
    w1 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w8 >> 25 | w8 << 7) ^ w15;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x3b14f50f >> 25 | t12 + hh + 0x3b14f50f << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w17;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w17 ^ w1);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w6 ^ w13 ^ (w19 >> 17 | w19 << 15);
    w2 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w9 >> 25 | w9 << 7) ^ w16;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x7629ea1e >> 25 | t12 + gg + 0x7629ea1e << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w18;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w18 ^ w2);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w7 ^ w14 ^ (w0 >> 17 | w0 << 15);
    w3 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w10 >> 25 | w10 << 7) ^ w17;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xec53d43c >> 25 | t12 + ff + 0xec53d43c << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w19;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w19 ^ w3);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w8 ^ w15 ^ (w1 >> 17 | w1 << 15);
    w4 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w11 >> 25 | w11 << 7) ^ w18;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xd8a7a879 >> 25 | t12 + ee + 0xd8a7a879 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w0;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w0 ^ w4);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w9 ^ w16 ^ (w2 >> 17 | w2 << 15);
    w5 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w12 >> 25 | w12 << 7) ^ w19;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0xb14f50f3 >> 25 | t12 + hh + 0xb14f50f3 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w1;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w1 ^ w5);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w10 ^ w17 ^ (w3 >> 17 | w3 << 15);
    w6 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w13 >> 25 | w13 << 7) ^ w0;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x629ea1e7 >> 25 | t12 + gg + 0x629ea1e7 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w2;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w2 ^ w6);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w11 ^ w18 ^ (w4 >> 17 | w4 << 15);
    w7 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w14 >> 25 | w14 << 7) ^ w1;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xc53d43ce >> 25 | t12 + ff + 0xc53d43ce << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w3;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w3 ^ w7);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w12 ^ w19 ^ (w5 >> 17 | w5 << 15);
    w8 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w15 >> 25 | w15 << 7) ^ w2;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x8a7a879d >> 25 | t12 + ee + 0x8a7a879d << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w4;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w4 ^ w8);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w13 ^ w0 ^ (w6 >> 17 | w6 << 15);
    w9 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w16 >> 25 | w16 << 7) ^ w3;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x14f50f3b >> 25 | t12 + hh + 0x14f50f3b << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w5;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w5 ^ w9);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w14 ^ w1 ^ (w7 >> 17 | w7 << 15);
    w10 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w17 >> 25 | w17 << 7) ^ w4;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x29ea1e76 >> 25 | t12 + gg + 0x29ea1e76 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w6;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w6 ^ w10);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w15 ^ w2 ^ (w8 >> 17 | w8 << 15);
    w11 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w18 >> 25 | w18 << 7) ^ w5;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x53d43cec >> 25 | t12 + ff + 0x53d43cec << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w7;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w7 ^ w11);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w16 ^ w3 ^ (w9 >> 17 | w9 << 15);
    w12 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w19 >> 25 | w19 << 7) ^ w6;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xa7a879d8 >> 25 | t12 + ee + 0xa7a879d8 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w8;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w8 ^ w12);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w17 ^ w4 ^ (w10 >> 17 | w10 << 15);
    w13 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w0 >> 25 | w0 << 7) ^ w7;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x4f50f3b1 >> 25 | t12 + hh + 0x4f50f3b1 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w9;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w9 ^ w13);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w18 ^ w5 ^ (w11 >> 17 | w11 << 15);
    w14 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w1 >> 25 | w1 << 7) ^ w8;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x9ea1e762 >> 25 | t12 + gg + 0x9ea1e762 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w10;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w10 ^ w14);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w19 ^ w6 ^ (w12 >> 17 | w12 << 15);
    w15 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w2 >> 25 | w2 << 7) ^ w9;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x3d43cec5 >> 25 | t12 + ff + 0x3d43cec5 << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w11;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w11 ^ w15);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w0 ^ w7 ^ (w13 >> 17 | w13 << 15);
    w16 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w3 >> 25 | w3 << 7) ^ w10;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x7a879d8a >> 25 | t12 + ee + 0x7a879d8a << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w12;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w12 ^ w16);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w1 ^ w8 ^ (w14 >> 17 | w14 << 15);
    w17 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w4 >> 25 | w4 << 7) ^ w11;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0xf50f3b14 >> 25 | t12 + hh + 0xf50f3b14 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w13;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w13 ^ w17);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w2 ^ w9 ^ (w15 >> 17 | w15 << 15);
    w18 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w5 >> 25 | w5 << 7) ^ w12;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0xea1e7629 >> 25 | t12 + gg + 0xea1e7629 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w14;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w14 ^ w18);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w3 ^ w10 ^ (w16 >> 17 | w16 << 15);
    w19 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w6 >> 25 | w6 << 7) ^ w13;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xd43cec53 >> 25 | t12 + ff + 0xd43cec53 << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w15;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w15 ^ w19);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w4 ^ w11 ^ (w17 >> 17 | w17 << 15);
    w0 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w7 >> 25 | w7 << 7) ^ w14;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xa879d8a7 >> 25 | t12 + ee + 0xa879d8a7 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w16;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w16 ^ w0);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w5 ^ w12 ^ (w18 >> 17 | w18 << 15);
    w1 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w8 >> 25 | w8 << 7) ^ w15;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x50f3b14f >> 25 | t12 + hh + 0x50f3b14f << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w17;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w17 ^ w1);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w6 ^ w13 ^ (w19 >> 17 | w19 << 15);
    w2 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w9 >> 25 | w9 << 7) ^ w16;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0xa1e7629e >> 25 | t12 + gg + 0xa1e7629e << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w18;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w18 ^ w2);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w7 ^ w14 ^ (w0 >> 17 | w0 << 15);
    w3 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w10 >> 25 | w10 << 7) ^ w17;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x43cec53d >> 25 | t12 + ff + 0x43cec53d << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w19;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w19 ^ w3);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w8 ^ w15 ^ (w1 >> 17 | w1 << 15);
    w4 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w11 >> 25 | w11 << 7) ^ w18;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x879d8a7a >> 25 | t12 + ee + 0x879d8a7a << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w0;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w0 ^ w4);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w9 ^ w16 ^ (w2 >> 17 | w2 << 15);
    w5 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w12 >> 25 | w12 << 7) ^ w19;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x0f3b14f5 >> 25 | t12 + hh + 0x0f3b14f5 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w1;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w1 ^ w5);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w10 ^ w17 ^ (w3 >> 17 | w3 << 15);
    w6 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w13 >> 25 | w13 << 7) ^ w0;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x1e7629ea >> 25 | t12 + gg + 0x1e7629ea << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w2;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w2 ^ w6);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w11 ^ w18 ^ (w4 >> 17 | w4 << 15);
    w7 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w14 >> 25 | w14 << 7) ^ w1;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x3cec53d4 >> 25 | t12 + ff + 0x3cec53d4 << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w3;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w3 ^ w7);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w12 ^ w19 ^ (w5 >> 17 | w5 << 15);
    w8 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w15 >> 25 | w15 << 7) ^ w2;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x79d8a7a8 >> 25 | t12 + ee + 0x79d8a7a8 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w4;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w4 ^ w8);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w13 ^ w0 ^ (w6 >> 17 | w6 << 15);
    w9 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w16 >> 25 | w16 << 7) ^ w3;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0xf3b14f50 >> 25 | t12 + hh + 0xf3b14f50 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w5;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w5 ^ w9);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w14 ^ w1 ^ (w7 >> 17 | w7 << 15);
    w10 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w17 >> 25 | w17 << 7) ^ w4;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0xe7629ea1 >> 25 | t12 + gg + 0xe7629ea1 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w6;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w6 ^ w10);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w15 ^ w2 ^ (w8 >> 17 | w8 << 15);
    w11 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w18 >> 25 | w18 << 7) ^ w5;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xcec53d43 >> 25 | t12 + ff + 0xcec53d43 << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w7;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w7 ^ w11);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w16 ^ w3 ^ (w9 >> 17 | w9 << 15);
    w12 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w19 >> 25 | w19 << 7) ^ w6;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x9d8a7a87 >> 25 | t12 + ee + 0x9d8a7a87 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w8;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w8 ^ w12);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w17 ^ w4 ^ (w10 >> 17 | w10 << 15);
    w13 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w0 >> 25 | w0 << 7) ^ w7;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x3b14f50f >> 25 | t12 + hh + 0x3b14f50f << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w9;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w9 ^ w13);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w18 ^ w5 ^ (w11 >> 17 | w11 << 15);
    w14 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w1 >> 25 | w1 << 7) ^ w8;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x7629ea1e >> 25 | t12 + gg + 0x7629ea1e << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w10;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w10 ^ w14);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w19 ^ w6 ^ (w12 >> 17 | w12 << 15);
    w15 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w2 >> 25 | w2 << 7) ^ w9;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xec53d43c >> 25 | t12 + ff + 0xec53d43c << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w11;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w11 ^ w15);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w0 ^ w7 ^ (w13 >> 17 | w13 << 15);
    w16 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w3 >> 25 | w3 << 7) ^ w10;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xd8a7a879 >> 25 | t12 + ee + 0xd8a7a879 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w12;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w12 ^ w16);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w1 ^ w8 ^ (w14 >> 17 | w14 << 15);
    w17 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w4 >> 25 | w4 << 7) ^ w11;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0xb14f50f3 >> 25 | t12 + hh + 0xb14f50f3 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w13;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w13 ^ w17);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w2 ^ w9 ^ (w15 >> 17 | w15 << 15);
    w18 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w5 >> 25 | w5 << 7) ^ w12;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x629ea1e7 >> 25 | t12 + gg + 0x629ea1e7 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w14;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w14 ^ w18);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w3 ^ w10 ^ (w16 >> 17 | w16 << 15);
    w19 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w6 >> 25 | w6 << 7) ^ w13;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0xc53d43ce >> 25 | t12 + ff + 0xc53d43ce << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w15;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w15 ^ w19);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w4 ^ w11 ^ (w17 >> 17 | w17 << 15);
    w0 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w7 >> 25 | w7 << 7) ^ w14;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0x8a7a879d >> 25 | t12 + ee + 0x8a7a879d << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w16;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w16 ^ w0);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w5 ^ w12 ^ (w18 >> 17 | w18 << 15);
    w1 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w8 >> 25 | w8 << 7) ^ w15;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x14f50f3b >> 25 | t12 + hh + 0x14f50f3b << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w17;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w17 ^ w1);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w6 ^ w13 ^ (w19 >> 17 | w19 << 15);
    w2 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w9 >> 25 | w9 << 7) ^ w16;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x29ea1e76 >> 25 | t12 + gg + 0x29ea1e76 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w18;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w18 ^ w2);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w7 ^ w14 ^ (w0 >> 17 | w0 << 15);
    w3 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w10 >> 25 | w10 << 7) ^ w17;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x53d43cec >> 25 | t12 + ff + 0x53d43cec << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w19;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w19 ^ w3);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    sw = w8 ^ w15 ^ (w1 >> 17 | w1 << 15);
    w4 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w11 >> 25 | w11 << 7) ^ w18;
    t12 = aa >> 20 | aa << 12;
    ss1 = t12 + ee + 0xa7a879d8 >> 25 | t12 + ee + 0xa7a879d8 << 7;
    tt = (gg ^ ee & (ff ^ gg)) + hh + ss1 + w0;
    dd = ((aa ^ bb) & cc ^ aa & bb) + dd + (ss1 ^ t12) + (w0 ^ w4);
    hh = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    bb = bb >> 23 | bb << 9;
    ff = ff >> 13 | ff << 19;
    sw = w9 ^ w16 ^ (w2 >> 17 | w2 << 15);
    w5 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w12 >> 25 | w12 << 7) ^ w19;
    t12 = dd >> 20 | dd << 12;
    ss1 = t12 + hh + 0x4f50f3b1 >> 25 | t12 + hh + 0x4f50f3b1 << 7;
    tt = (ff ^ hh & (ee ^ ff)) + gg + ss1 + w1;
    cc = ((dd ^ aa) & bb ^ dd & aa) + cc + (ss1 ^ t12) + (w1 ^ w5);
    gg = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    aa = aa >> 23 | aa << 9;
    ee = ee >> 13 | ee << 19;
    sw = w10 ^ w17 ^ (w3 >> 17 | w3 << 15);
    w6 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w13 >> 25 | w13 << 7) ^ w0;
    t12 = cc >> 20 | cc << 12;
    ss1 = t12 + gg + 0x9ea1e762 >> 25 | t12 + gg + 0x9ea1e762 << 7;
    tt = (ee ^ gg & (hh ^ ee)) + ff + ss1 + w2;
    bb = ((cc ^ dd) & aa ^ cc & dd) + bb + (ss1 ^ t12) + (w2 ^ w6);
    ff = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    dd = dd >> 23 | dd << 9;
    hh = hh >> 13 | hh << 19;
    sw = w11 ^ w18 ^ (w4 >> 17 | w4 << 15);
    w7 = sw ^ (sw >> 17 | sw << 15) ^ (sw >> 9 | sw << 23) ^ (w14 >> 25 | w14 << 7) ^ w1;
    t12 = bb >> 20 | bb << 12;
    ss1 = t12 + ff + 0x3d43cec5 >> 25 | t12 + ff + 0x3d43cec5 << 7;
    tt = (hh ^ ff & (gg ^ hh)) + ee + ss1 + w3;
    aa = ((bb ^ cc) & dd ^ bb & cc) + aa + (ss1 ^ t12) + (w3 ^ w7);
    ee = tt ^ (tt >> 23 | tt << 9) ^ (tt >> 15 | tt << 17);
    cc = cc >> 23 | cc << 9;
    gg = gg >> 13 | gg << 19;
    a ^= aa;
    b ^= bb;
    c ^= cc;
    d ^= dd;
    e ^= ee;
    f ^= ff;
    g ^= gg;
    h ^= hh;
    off += 64;
    blk += 1;
  }
  return Sm3 { ...st, h0: a, h1: b, h2: c, h3: d, h4: e, h5: f, h6: g, h7: h };
}

function __sm3_absorb(own h: Sm3, bs: [u8]): Sm3 {
  let n = bs.len();
  let pos = 0;
  let bl = h.buf_len;
  if (bl > 0) {
    let take = 64 - bl;
    if (take > n) {
      take = n;
    }
    h = Sm3 { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    bl += take;
    pos = take;
    if (bl == 64) {
      h = __sm3_blocks(h, h.buf, 0, 1);
      bl = 0;
    }
  }
  let nb = (n - pos) / 64;
  if (nb > 0) {
    h = __sm3_blocks(h, bs, pos, nb);
    pos += nb * 64;
  }
  if (pos < n) {
    h = Sm3 { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
    bl += n - pos;
  }
  return Sm3 { ...h, buf_len: bl, total: h.total + n as u64 };
}

// Use the returned state for the next update.
pub function (h: Sm3) update(chunk: [u8]): Sm3 {
  h = __sm3_absorb(h, chunk);
  return h;
}

// The padded last block holds the tail of the message, so it is zeroed
// before its release. The state's own buffer holds the same tail until the
// state is dropped.
pub function (h: Sm3) finish(): u8[] {
  let bl = h.buf_len;
  let plen = 64;
  if (bl >= 56) {
    plen = 128;
  }
  let pad = __bytes_into(__zero_u8(plen), 0, h.buf, 0, bl);
  pad = pad.with(bl, 0x80 as u8);
  let bits = h.total << 3 as u64;
  pad = __put_be64(pad, plen - 8, bits);
  let st = __sm3_blocks(h, pad, 0, plen / 64);
  erase(pad);
  let out = __alloc_u8(st.out_len);
  out = __put_be32(out, 0, st.h0);
  out = __put_be32(out, 4, st.h1);
  out = __put_be32(out, 8, st.h2);
  out = __put_be32(out, 12, st.h3);
  out = __put_be32(out, 16, st.h4);
  out = __put_be32(out, 20, st.h5);
  out = __put_be32(out, 24, st.h6);
  out = __put_be32(out, 28, st.h7);
  return out;
}

// The buffer of the state holds the tail of the message, so it is zeroed
// after the digest is made.
function __sm3_last(own h: Sm3): u8[] {
  let out = h.finish();
  erase(h.buf);
  return out;
}

// sm3 calculates the digest of `s`.
pub function sm3(s: [u8]): u8[] {
  let last = sm3_new().update(s);
  return __sm3_last(last);
}

// === BLAKE2b (RFC 7693), unkeyed, digest length 1..64 bytes ===

@secret
pub struct Blake2b {
  h0: u64,
  h1: u64,
  h2: u64,
  h3: u64,
  h4: u64,
  h5: u64,
  h6: u64,
  h7: u64,
  // Keep the final block until more input arrives so the compressor can identify it.
  buf: u8[],
  buf_len: i32,
  total: u64,
  out_len: i32,
}

pub enum Blake2bError { InvalidDigestLength(i32) }

// blake2b_new constructs a digest state for `out_len` bytes, from 1 through 64.
// The default length for `b2sum` is 64 bytes. Its `-l` option accepts bits.
pub function blake2b_new(out_len: i32): Result[Blake2b, Blake2bError] {
  if (out_len < 1 || out_len > 64) {
    return Err(InvalidDigestLength(out_len));
  }
  let h: Blake2b = Blake2b {
    h0: 0x6a09e667f3bcc908 as u64, h1: 0xbb67ae8584caa73b as u64, h2: 0x3c6ef372fe94f82b as u64, h3: 0xa54ff53a5f1d36f1 as u64, h4: 0x510e527fade682d1 as u64, h5: 0x9b05688c2b3e6c1f as u64, h6: 0x1f83d9abfb41bd6b as u64, h7: 0x5be0cd19137e2179 as u64,
    buf: __zero_u8(128), buf_len: 0, total: 0 as u64, out_len: out_len,
  };
  // Parameter block word 0: digest length, key length 0, fanout 1, depth 1.
  return Ok(Blake2b { ...h, h0: h.h0 ^ 0x01010000 as u64 ^ out_len as u64 });
}

// __blake2b_blocks compresses `nblocks` blocks from byte `from`.
// `t` counts bytes after the first block. `last` identifies the final block.
function __blake2b_blocks(st: Blake2b, bs: [u8], from: i32, nblocks: i32, t: u64, last: boolean): Blake2b {
  let h0 = st.h0;
  let h1 = st.h1;
  let h2 = st.h2;
  let h3 = st.h3;
  let h4 = st.h4;
  let h5 = st.h5;
  let h6 = st.h6;
  let h7 = st.h7;
  let v0 = 0 as u64;
  let v1 = 0 as u64;
  let v2 = 0 as u64;
  let v3 = 0 as u64;
  let v4 = 0 as u64;
  let v5 = 0 as u64;
  let v6 = 0 as u64;
  let v7 = 0 as u64;
  let v8 = 0 as u64;
  let v9 = 0 as u64;
  let v10 = 0 as u64;
  let v11 = 0 as u64;
  let v12 = 0 as u64;
  let v13 = 0 as u64;
  let v14 = 0 as u64;
  let v15 = 0 as u64;
  let counter = t;
  let off = from;
  let blk = 0;
  while (blk < nblocks) {
    v0 = h0;
    v1 = h1;
    v2 = h2;
    v3 = h3;
    v4 = h4;
    v5 = h5;
    v6 = h6;
    v7 = h7;
    v8 = 0x6a09e667f3bcc908 as u64;
    v9 = 0xbb67ae8584caa73b as u64;
    v10 = 0x3c6ef372fe94f82b as u64;
    v11 = 0xa54ff53a5f1d36f1 as u64;
    v12 = 0x510e527fade682d1 as u64;
    v13 = 0x9b05688c2b3e6c1f as u64;
    v14 = 0x1f83d9abfb41bd6b as u64;
    v15 = 0x5be0cd19137e2179 as u64;
    v12 ^= counter;
    if (last && blk == nblocks - 1) {
      v14 ^= 0xffffffffffffffff as u64;
    }
    v0 = v0 + v4 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    v0 = v0 + v4 + (bs[off + 112] as u64 | bs[off + 113] as u64 << 8 as u64 | bs[off + 114] as u64 << 16 as u64 | bs[off + 115] as u64 << 24 as u64 | bs[off + 116] as u64 << 32 as u64 | bs[off + 117] as u64 << 40 as u64 | bs[off + 118] as u64 << 48 as u64 | bs[off + 119] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 32 as u64 | (v12 ^ v0) << 32 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 24 as u64 | (v4 ^ v8) << 40 as u64;
    v0 = v0 + v4 + (bs[off + 80] as u64 | bs[off + 81] as u64 << 8 as u64 | bs[off + 82] as u64 << 16 as u64 | bs[off + 83] as u64 << 24 as u64 | bs[off + 84] as u64 << 32 as u64 | bs[off + 85] as u64 << 40 as u64 | bs[off + 86] as u64 << 48 as u64 | bs[off + 87] as u64 << 56 as u64);
    v12 = (v12 ^ v0) >> 16 as u64 | (v12 ^ v0) << 48 as u64;
    v8 += v12;
    v4 = (v4 ^ v8) >> 63 as u64 | (v4 ^ v8) << 1 as u64;
    v1 = v1 + v5 + (bs[off + 32] as u64 | bs[off + 33] as u64 << 8 as u64 | bs[off + 34] as u64 << 16 as u64 | bs[off + 35] as u64 << 24 as u64 | bs[off + 36] as u64 << 32 as u64 | bs[off + 37] as u64 << 40 as u64 | bs[off + 38] as u64 << 48 as u64 | bs[off + 39] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 32 as u64 | (v13 ^ v1) << 32 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 24 as u64 | (v5 ^ v9) << 40 as u64;
    v1 = v1 + v5 + (bs[off + 64] as u64 | bs[off + 65] as u64 << 8 as u64 | bs[off + 66] as u64 << 16 as u64 | bs[off + 67] as u64 << 24 as u64 | bs[off + 68] as u64 << 32 as u64 | bs[off + 69] as u64 << 40 as u64 | bs[off + 70] as u64 << 48 as u64 | bs[off + 71] as u64 << 56 as u64);
    v13 = (v13 ^ v1) >> 16 as u64 | (v13 ^ v1) << 48 as u64;
    v9 += v13;
    v5 = (v5 ^ v9) >> 63 as u64 | (v5 ^ v9) << 1 as u64;
    v2 = v2 + v6 + (bs[off + 72] as u64 | bs[off + 73] as u64 << 8 as u64 | bs[off + 74] as u64 << 16 as u64 | bs[off + 75] as u64 << 24 as u64 | bs[off + 76] as u64 << 32 as u64 | bs[off + 77] as u64 << 40 as u64 | bs[off + 78] as u64 << 48 as u64 | bs[off + 79] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 32 as u64 | (v14 ^ v2) << 32 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 24 as u64 | (v6 ^ v10) << 40 as u64;
    v2 = v2 + v6 + (bs[off + 120] as u64 | bs[off + 121] as u64 << 8 as u64 | bs[off + 122] as u64 << 16 as u64 | bs[off + 123] as u64 << 24 as u64 | bs[off + 124] as u64 << 32 as u64 | bs[off + 125] as u64 << 40 as u64 | bs[off + 126] as u64 << 48 as u64 | bs[off + 127] as u64 << 56 as u64);
    v14 = (v14 ^ v2) >> 16 as u64 | (v14 ^ v2) << 48 as u64;
    v10 += v14;
    v6 = (v6 ^ v10) >> 63 as u64 | (v6 ^ v10) << 1 as u64;
    v3 = v3 + v7 + (bs[off + 104] as u64 | bs[off + 105] as u64 << 8 as u64 | bs[off + 106] as u64 << 16 as u64 | bs[off + 107] as u64 << 24 as u64 | bs[off + 108] as u64 << 32 as u64 | bs[off + 109] as u64 << 40 as u64 | bs[off + 110] as u64 << 48 as u64 | bs[off + 111] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 32 as u64 | (v15 ^ v3) << 32 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 24 as u64 | (v7 ^ v11) << 40 as u64;
    v3 = v3 + v7 + (bs[off + 48] as u64 | bs[off + 49] as u64 << 8 as u64 | bs[off + 50] as u64 << 16 as u64 | bs[off + 51] as u64 << 24 as u64 | bs[off + 52] as u64 << 32 as u64 | bs[off + 53] as u64 << 40 as u64 | bs[off + 54] as u64 << 48 as u64 | bs[off + 55] as u64 << 56 as u64);
    v15 = (v15 ^ v3) >> 16 as u64 | (v15 ^ v3) << 48 as u64;
    v11 += v15;
    v7 = (v7 ^ v11) >> 63 as u64 | (v7 ^ v11) << 1 as u64;
    v0 = v0 + v5 + (bs[off + 8] as u64 | bs[off + 9] as u64 << 8 as u64 | bs[off + 10] as u64 << 16 as u64 | bs[off + 11] as u64 << 24 as u64 | bs[off + 12] as u64 << 32 as u64 | bs[off + 13] as u64 << 40 as u64 | bs[off + 14] as u64 << 48 as u64 | bs[off + 15] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 32 as u64 | (v15 ^ v0) << 32 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 24 as u64 | (v5 ^ v10) << 40 as u64;
    v0 = v0 + v5 + (bs[off + 96] as u64 | bs[off + 97] as u64 << 8 as u64 | bs[off + 98] as u64 << 16 as u64 | bs[off + 99] as u64 << 24 as u64 | bs[off + 100] as u64 << 32 as u64 | bs[off + 101] as u64 << 40 as u64 | bs[off + 102] as u64 << 48 as u64 | bs[off + 103] as u64 << 56 as u64);
    v15 = (v15 ^ v0) >> 16 as u64 | (v15 ^ v0) << 48 as u64;
    v10 += v15;
    v5 = (v5 ^ v10) >> 63 as u64 | (v5 ^ v10) << 1 as u64;
    v1 = v1 + v6 + (bs[off] as u64 | bs[off + 1] as u64 << 8 as u64 | bs[off + 2] as u64 << 16 as u64 | bs[off + 3] as u64 << 24 as u64 | bs[off + 4] as u64 << 32 as u64 | bs[off + 5] as u64 << 40 as u64 | bs[off + 6] as u64 << 48 as u64 | bs[off + 7] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 32 as u64 | (v12 ^ v1) << 32 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 24 as u64 | (v6 ^ v11) << 40 as u64;
    v1 = v1 + v6 + (bs[off + 16] as u64 | bs[off + 17] as u64 << 8 as u64 | bs[off + 18] as u64 << 16 as u64 | bs[off + 19] as u64 << 24 as u64 | bs[off + 20] as u64 << 32 as u64 | bs[off + 21] as u64 << 40 as u64 | bs[off + 22] as u64 << 48 as u64 | bs[off + 23] as u64 << 56 as u64);
    v12 = (v12 ^ v1) >> 16 as u64 | (v12 ^ v1) << 48 as u64;
    v11 += v12;
    v6 = (v6 ^ v11) >> 63 as u64 | (v6 ^ v11) << 1 as u64;
    v2 = v2 + v7 + (bs[off + 88] as u64 | bs[off + 89] as u64 << 8 as u64 | bs[off + 90] as u64 << 16 as u64 | bs[off + 91] as u64 << 24 as u64 | bs[off + 92] as u64 << 32 as u64 | bs[off + 93] as u64 << 40 as u64 | bs[off + 94] as u64 << 48 as u64 | bs[off + 95] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 32 as u64 | (v13 ^ v2) << 32 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 24 as u64 | (v7 ^ v8) << 40 as u64;
    v2 = v2 + v7 + (bs[off + 56] as u64 | bs[off + 57] as u64 << 8 as u64 | bs[off + 58] as u64 << 16 as u64 | bs[off + 59] as u64 << 24 as u64 | bs[off + 60] as u64 << 32 as u64 | bs[off + 61] as u64 << 40 as u64 | bs[off + 62] as u64 << 48 as u64 | bs[off + 63] as u64 << 56 as u64);
    v13 = (v13 ^ v2) >> 16 as u64 | (v13 ^ v2) << 48 as u64;
    v8 += v13;
    v7 = (v7 ^ v8) >> 63 as u64 | (v7 ^ v8) << 1 as u64;
    v3 = v3 + v4 + (bs[off + 40] as u64 | bs[off + 41] as u64 << 8 as u64 | bs[off + 42] as u64 << 16 as u64 | bs[off + 43] as u64 << 24 as u64 | bs[off + 44] as u64 << 32 as u64 | bs[off + 45] as u64 << 40 as u64 | bs[off + 46] as u64 << 48 as u64 | bs[off + 47] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 32 as u64 | (v14 ^ v3) << 32 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 24 as u64 | (v4 ^ v9) << 40 as u64;
    v3 = v3 + v4 + (bs[off + 24] as u64 | bs[off + 25] as u64 << 8 as u64 | bs[off + 26] as u64 << 16 as u64 | bs[off + 27] as u64 << 24 as u64 | bs[off + 28] as u64 << 32 as u64 | bs[off + 29] as u64 << 40 as u64 | bs[off + 30] as u64 << 48 as u64 | bs[off + 31] as u64 << 56 as u64);
    v14 = (v14 ^ v3) >> 16 as u64 | (v14 ^ v3) << 48 as u64;
    v9 += v14;
    v4 = (v4 ^ v9) >> 63 as u64 | (v4 ^ v9) << 1 as u64;
    h0 = h0 ^ v0 ^ v8;
    h1 = h1 ^ v1 ^ v9;
    h2 = h2 ^ v2 ^ v10;
    h3 = h3 ^ v3 ^ v11;
    h4 = h4 ^ v4 ^ v12;
    h5 = h5 ^ v5 ^ v13;
    h6 = h6 ^ v6 ^ v14;
    h7 = h7 ^ v7 ^ v15;
    counter += 128 as u64;
    off += 128;
    blk += 1;
  }
  return Blake2b { ...st, h0: h0, h1: h1, h2: h2, h3: h3, h4: h4, h5: h5, h6: h6, h7: h7 };
}

function __blake2b_absorb(own h: Blake2b, bs: [u8]): Blake2b {
  let n = bs.len();
  if (n == 0) {
    return h;
  }
  let pos = 0;
  let bl = h.buf_len;
  let total = h.total;
  // Compress a full block only when more input follows. The final block
  // must have `last` set.
  if (bl + n > 128) {
    let take = 128 - bl;
    if (take > 0) {
      h = Blake2b { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    }
    total += 128 as u64;
    h = __blake2b_blocks(h, h.buf, 0, 1, total, false);
    bl = 0;
    pos = take;
    let nb = (n - pos - 1) / 128;
    if (nb > 0) {
      h = __blake2b_blocks(h, bs, pos, nb, total + 128 as u64, false);
      total += (nb * 128) as u64;
      pos += nb * 128;
    }
  }
  h = Blake2b { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
  return Blake2b { ...h, buf_len: bl + (n - pos), total: total };
}

// Use the returned state for the next update.
pub function (h: Blake2b) update(chunk: [u8]): Blake2b {
  h = __blake2b_absorb(h, chunk);
  return h;
}

// The padded last block and the full-width word buffer of a shorter digest
// are zeroed before their release.
pub function (h: Blake2b) finish(): u8[] {
  let bl = h.buf_len;
  let pad = __bytes_into(__zero_u8(128), 0, h.buf, 0, bl);
  let st = __blake2b_blocks(h, pad, 0, 1, h.total + bl as u64, true);
  erase(pad);
  let full = __alloc_u8(64);
  full = __put_le64(full, 0, st.h0);
  full = __put_le64(full, 8, st.h1);
  full = __put_le64(full, 16, st.h2);
  full = __put_le64(full, 24, st.h3);
  full = __put_le64(full, 32, st.h4);
  full = __put_le64(full, 40, st.h5);
  full = __put_le64(full, 48, st.h6);
  full = __put_le64(full, 56, st.h7);
  if (st.out_len == 64) {
    return full;
  }
  let out = __bytes_into(__alloc_u8(st.out_len), 0, full, 0, st.out_len);
  erase(full);
  return out;
}

// The buffer of the state holds the tail of the message, so it is zeroed
// after the digest is made.
function __blake2b_last(own h: Blake2b): u8[] {
  let out = h.finish();
  erase(h.buf);
  return out;
}

// blake2b calculates an `out_len`-byte digest of `s`.
pub function blake2b(s: [u8], out_len: i32): Result[u8[], Blake2bError] {
  let h = blake2b_new(out_len)?;
  let last = h.update(s);
  return Ok(__blake2b_last(last));
}

// <<< generated

impl error.Error for Blake2bError {}

impl cmp.Display for Blake2bError {}

pub function (e: Blake2bError) message(): string {
  return match (e) {
    InvalidDigestLength(n) => "BLAKE2b digest length must be 1 to 64 bytes, got " + n.to_string(),
  };
}

pub function (e: Blake2bError) to_string(): string {
  return e.message();
}
```

### `sha1 on eight lanes`

`Sha1x8` holds eight SHA-1 states, one for each lane. A step absorbs one block into each lane. A search that tries many messages with the same prefix uses it: the prefix makes one `Sha1`, and `x8` copies its chaining value into the eight lanes.

The state is word-major: word `w` of lane `k` is at byte `4 * (8 * w + k)`. A group of 512 bytes holds one block for each lane, and the block of lane `k` starts at byte `64 * k`. On x86-64 one call of the kernel runs the eight lanes in the 32-bit lanes of the AVX2 registers. On arm64 the kernel runs the lanes one after another on the SHA-1 instructions. Other engines run each lane through the block function of `Sha1`.

```fern
<<sha1 on eight lanes>>=
// Eight SHA-1 states. Word `w` of lane `k` is at byte `4 * (8 * w + k)`.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub struct Sha1x8 { state: u8[] }

// Eight copies of the chaining value of `h`. The bytes after the last whole
// block of `h` are not in the copies.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Sha1) x8(): Sha1x8 {
  let words: u32[] = [h.h0, h.h1, h.h2, h.h3, h.h4];
  let st = __zero_u8(160);
  for w in 0..5 {
    for k in 0..8 {
      st = __put_le32(st, 4 * (8 * w + k), words[w]);
    }
  }
  return Sha1x8 { state: st };
}

// Absorbs each whole group of 512 bytes of `bs`. A group holds the block of
// lane `k` at byte `64 * k`. The bytes after the last whole group are ignored.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Sha1x8) blocks(bs: [u8]): Sha1x8 {
  if (__sha1x8_hw()) {
    return Sha1x8 { state: __sha1x8_hw_blocks(h.state, bs) };
  }
  let st = __bytes_into(__zero_u8(160), 0, h.state, 0, 160);
  for k in 0..8 {
    let lane = Sha1 {
      ...sha1_new(),
      h0: h.word(0, k), h1: h.word(1, k), h2: h.word(2, k), h3: h.word(3, k), h4: h.word(4, k),
    };
    let g = 0;
    while (g + 512 <= bs.len()) {
      lane = __sha1_blocks(lane, bs, g + 64 * k, 1);
      g += 512;
    }
    let words: u32[] = [lane.h0, lane.h1, lane.h2, lane.h3, lane.h4];
    for w in 0..5 {
      st = __put_le32(st, 4 * (8 * w + k), words[w]);
    }
  }
  return Sha1x8 { state: st };
}

// Word `w` of the state of lane `lane`.
// SHA-1 has practical collisions. Use SHA-256 when collision resistance is required.
pub function (h: Sha1x8) word(w: i32, lane: i32): u32 {
  return __get_le32(h.state, 4 * (8 * w + lane));
}
```

### `sha256 on eight lanes`

`Sha256x8` holds eight SHA-256 states, one for each lane. A step absorbs one block into each lane. A search that tries many messages with the same prefix uses it: the prefix makes one `Sha256`, and `x8` copies its chaining value into the eight lanes.

The state has the layout of `Sha1x8`, with eight words for each lane: word `w` of lane `k` is at byte `4 * (8 * w + k)`. A group of 512 bytes holds one block for each lane, and the block of lane `k` starts at byte `64 * k`. On x86-64 and arm64 the kernel runs the lanes one after another on the SHA-256 instructions. Other engines run each lane through the block function of `Sha256`.

```fern
<<sha256 on eight lanes>>=
// Eight SHA-256 states. Word `w` of lane `k` is at byte `4 * (8 * w + k)`.
pub opaque struct Sha256x8 { state: u8[] }

function __sha256_words(h: Sha256): u32[] {
  return [h.h0, h.h1, h.h2, h.h3, h.h4, h.h5, h.h6, h.h7];
}

// Eight copies of the chaining value of `h`. The bytes after the last whole
// block of `h` are not in the copies.
pub function (h: Sha256) x8(): Sha256x8 {
  let words = __sha256_words(h);
  let st = __zero_u8(256);
  for w in 0..8 {
    for k in 0..8 {
      st = __put_le32(st, 4 * (8 * w + k), words[w]);
    }
  }
  return Sha256x8 { state: st };
}

// Absorbs each whole group of 512 bytes of `bs`. A group holds the block of
// lane `k` at byte `64 * k`. The bytes after the last whole group are ignored.
pub function (h: Sha256x8) blocks(bs: [u8]): Sha256x8 {
  if (__sha256x8_hw()) {
    return Sha256x8 { state: __sha256x8_hw_blocks(h.state, bs) };
  }
  let st = __bytes_into(__zero_u8(256), 0, h.state, 0, 256);
  for k in 0..8 {
    let lane = Sha256 {
      ...sha256_new(),
      h0: h.word(0, k), h1: h.word(1, k), h2: h.word(2, k), h3: h.word(3, k),
      h4: h.word(4, k), h5: h.word(5, k), h6: h.word(6, k), h7: h.word(7, k),
    };
    let g = 0;
    while (g + 512 <= bs.len()) {
      lane = __sha256_blocks(lane, bs, g + 64 * k, 1);
      g += 512;
    }
    let words = __sha256_words(lane);
    for w in 0..8 {
      st = __put_le32(st, 4 * (8 * w + k), words[w]);
    }
  }
  return Sha256x8 { state: st };
}

// Word `w` of the state of lane `lane`.
pub function (h: Sha256x8) word(w: i32, lane: i32): u32 {
  return __get_le32(h.state, 4 * (8 * w + lane));
}
```

### `4 function __mac_digest(hlen: i32, msg: [u8]): u8[]`

```fern
<<4 function __mac_digest(hlen: i32, msg: [u8]): u8[]>>=
function __mac_digest(hlen: i32, msg: [u8]): u8[] {
  if (hlen == 48) {
    return sha384(msg);
  }
  return sha256(msg);
}

function __mac_block(hlen: i32): i32 {
  if (hlen == 48) {
    return 128;
  }
  return 64;
}

function __pad_block(bs: i32, key: [u8], pad: i32): u8[] {
  let out = __alloc_u8(bs);
  let i = 0;
  while (i < bs) {
    let b = 0;
    if (i < key.len()) {
      b = key[i] as i32;
    }
    out = out.with(i, (b ^ pad) as u8);
    i += 1;
  }
  return out;
}

// Hashes the key pad and then `msg`. The pad becomes the buffer of the
// state, and the digest erases it.
function __mac_digest2(hlen: i32, own pad: u8[], msg: [u8]): u8[] {
  if (hlen == 48) {
    let st = __sha512_blocks(__sha384_iv([]), pad, 0, 1);
    let last = Sha512 { ...st, buf: pad, total: 128 as u64 }.update(msg);
    return __sha512_last(last);
  }
  let st = __sha256_blocks(__sha256_iv([]), pad, 0, 1);
  let last = Sha256 { ...st, buf: pad, total: 64 as u64 }.update(msg);
  return __sha256_last(last);
}

function __hmac(hlen: i32, key: [u8], msg: [u8]): u8[] {
  let bs = __mac_block(hlen);
  if (key.len() > bs) {
    let hashed = __mac_digest(hlen, key);
    let out = __hmac(hlen, hashed, msg);
    erase(hashed);
    return out;
  }
  let inner = __mac_digest2(hlen, __pad_block(bs, key, 0x36), msg);
  let out = __mac_digest2(hlen, __pad_block(bs, key, 0x5c), inner);
  erase(inner);
  return out;
}
```

### `5 pub function hmac_sha256(key: [u8], msg: [u8]): u8[]`

```fern
<<5 pub function hmac_sha256(key: [u8], msg: [u8]): u8[]>>=
pub function hmac_sha256(key: [u8], msg: [u8]): u8[] {
  return __hmac(32, key, msg);
}

pub function hmac_sha384(key: [u8], msg: [u8]): u8[] {
  return __hmac(48, key, msg);
}

// The two hash states after the key pads. A key that authenticates several
// messages compresses its pads one time.
pub enum HmacKey {
  HmacSha256Key(Sha256, Sha256),
  HmacSha384Key(Sha512, Sha512),
}

pub function hmac_sha256_key(key: [u8]): HmacKey {
  return __hmac_key(32, key);
}

pub function hmac_sha384_key(key: [u8]): HmacKey {
  return __hmac_key(48, key);
}

function __hmac_key(hlen: i32, key: [u8]): HmacKey {
  let bs = __mac_block(hlen);
  if (key.len() > bs) {
    let hashed = __mac_digest(hlen, key);
    let k = __hmac_key(hlen, hashed);
    erase(hashed);
    return k;
  }
  let ipad = __pad_block(bs, key, 0x36);
  let opad = __pad_block(bs, key, 0x5c);
  if (hlen == 48) {
    let inner = __sha512_blocks(__sha384_iv([]), ipad, 0, 1);
    let outer = __sha512_blocks(__sha384_iv([]), opad, 0, 1);
    erase(ipad);
    erase(opad);
    return HmacSha384Key(Sha512 { ...inner, total: 128 as u64 }, Sha512 { ...outer, total: 128 as u64 });
  }
  let inner = __sha256_blocks(__sha256_iv([]), ipad, 0, 1);
  let outer = __sha256_blocks(__sha256_iv([]), opad, 0, 1);
  erase(ipad);
  erase(opad);
  return HmacSha256Key(Sha256 { ...inner, total: 64 as u64 }, Sha256 { ...outer, total: 64 as u64 });
}

// The inner and the outer hash share one block buffer.
pub function (k: HmacKey) mac(msg: [u8]): u8[] {
  match (k) {
    HmacSha256Key(inner, outer) => {
      let st = Sha256 { ...inner, buf: __alloc_u8(64) }.update(msg);
      let digest = st.finish();
      let out = __sha256_last(Sha256 { ...outer, buf: st.buf }.update(digest));
      erase(digest);
      return out;
    },
    HmacSha384Key(inner, outer) => {
      let st = Sha512 { ...inner, buf: __alloc_u8(128) }.update(msg);
      let digest = st.finish();
      let out = __sha512_last(Sha512 { ...outer, buf: st.buf }.update(digest));
      erase(digest);
      return out;
    }
  }
}

// The key is the pseudorandom key of RFC 5869.
pub function (k: HmacKey) hkdf_expand(info: [u8], length: i32): Result[u8[], HkdfError] {
  let hlen = __hmac_len(k);
  if (length < 1 || length > 255 * hlen) {
    return Err(InvalidHkdfLength(length));
  }
  return Ok(__hkdf_expand_key(k, hlen, info, length));
}

function __hmac_len(k: HmacKey): i32 {
  match (k) {
    HmacSha256Key(_, _) => {
      return 32;
    },
    HmacSha384Key(_, _) => {
      return 48;
    }
  }
}

pub function consteq(a: [u8], b: [u8]): boolean {
  let la = a.len();
  let lb = b.len();
  let diff = la ^ lb;
  let n = la;
  if (lb < n) {
    n = lb;
  }
  let i = 0;
  while (i < n) {
    diff = diff | a[i] as i32 ^ b[i] as i32;
    i += 1;
  }
  return diff == 0;
}

pub function hmac_sha256_verify(key: [u8], msg: [u8], mac: [u8]): boolean {
  return consteq(hmac_sha256(key, msg), mac);
}
```

### `6 function __pbkdf2_core(pw: [u8], salt: [u8], iterations: i32, dk_len: i32): u8[]`

```fern
<<6 function __pbkdf2_core(pw: [u8], salt: [u8], iterations: i32, dk_len: i32): u8[]>>=
// Cache the eight chaining words after the HMAC key pad. The native SHA
// kernel takes words in little-endian order.
function __pbkdf2_pad_state(key: [u8], byte: i32): u8[] {
  let pad = __pad_block(64, key, byte);
  let st = __sha256_soft_blocks(sha256_new(), pad, 0, 1);
  erase(pad);
  let words = __alloc_u8(32);
  words = __put_le32(words, 0, st.h0);
  words = __put_le32(words, 4, st.h1);
  words = __put_le32(words, 8, st.h2);
  words = __put_le32(words, 12, st.h3);
  words = __put_le32(words, 16, st.h4);
  words = __put_le32(words, 20, st.h5);
  words = __put_le32(words, 24, st.h6);
  words = __put_le32(words, 28, st.h7);
  return words;
}

function __pbkdf2_start(words: [u8], own tail: u8[]): Sha256 {
  return Sha256 {
    h0: __get_le32(words, 0),
    h1: __get_le32(words, 4),
    h2: __get_le32(words, 8),
    h3: __get_le32(words, 12),
    h4: __get_le32(words, 16),
    h5: __get_le32(words, 20),
    h6: __get_le32(words, 24),
    h7: __get_le32(words, 28),
    buf: tail, buf_len: 0, total: 64 as u64, out_len: 32,
  };
}

// The pinned bootstrap compiler uses the allocating bulk kernel here.
// Native code generation replaces this standard-library helper with a
// single compression that writes the result directly into the owned block.
function __pbkdf2_hw_block(own block: u8[], words: [u8]): u8[] {
  let out = __sha256_hw_blocks(words, block);
  for i in 0..8 {
    block = __put_be32(block, 4 * i, __get_le32(out, 4 * i));
  }
  erase(out);
  return block;
}

// After the 64-byte pad, each 32-byte digest needs one more block.
// Replace its first 32 bytes with the next digest and keep the padding.
function __pbkdf2_digest_block(words: [u8], own block: u8[]): u8[] {
  if (__sha256_hw()) {
    return __pbkdf2_hw_block(block, words);
  }
  let st = __sha256_soft_blocks(__pbkdf2_start(words, []), block, 0, 1);
  block = __put_be32(block, 0, st.h0);
  block = __put_be32(block, 4, st.h1);
  block = __put_be32(block, 8, st.h2);
  block = __put_be32(block, 12, st.h3);
  block = __put_be32(block, 16, st.h4);
  block = __put_be32(block, 20, st.h5);
  block = __put_be32(block, 24, st.h6);
  block = __put_be32(block, 28, st.h7);
  return block;
}

function __pbkdf2_core(pw: [u8], salt: [u8], iterations: i32, dk_len: i32): u8[] {
  if (pw.len() > 64) {
    let hashed = sha256(pw);
    let dk = __pbkdf2_core(hashed, salt, iterations, dk_len);
    erase(hashed);
    return dk;
  }
  let inner = __pbkdf2_pad_state(pw, 0x36);
  let outer = __pbkdf2_pad_state(pw, 0x5c);
  // SHA-256 padding encodes (64 pad bytes + 32 digest bytes) * 8 bits.
  let block = __put_be64(__zero_u8(64).with(32, 128 as u8), 56, 768 as u64);
  let hLen = 32;
  let dk = __alloc_u8(dk_len);
  let offset = 0;
  let block_index = 1;
  while (offset < dk_len) {
    let msg = __bytes_into(__alloc_u8(salt.len() + 4), 0, salt, 0, salt.len());
    msg = __put_be32(msg, salt.len(), block_index as u32);
    let digest = __sha256_last(__pbkdf2_start(inner, __zero_u8(64)).update(msg));
    erase(msg);
    block = __bytes_into(block, 0, digest, 0, hLen);
    erase(digest);
    block = __pbkdf2_digest_block(outer, block);
    let t = __bytes_into(__alloc_u8(hLen), 0, block, 0, hLen);
    let c = 1;
    while (c < iterations) {
      block = __pbkdf2_digest_block(inner, block);
      block = __pbkdf2_digest_block(outer, block);
      for x in 0..32 {
        t = t.with(x, t[x] ^ block[x]);
      }
      c += 1;
    }
    let k = 0;
    while (k < hLen && k < dk_len - offset) {
      dk = dk.with(offset + k, t[k]);
      k += 1;
    }
    erase(t);
    offset += k;
    block_index += 1;
  }
  erase(block);
  erase(outer);
  erase(inner);
  return dk;
}
```

### `7 pub function pbkdf2_sha256(password: [u8], salt: [u8], iterations: i32, dk_len: i32): Result[u8[], Pbkdf2Error]`

```fern
<<7 pub function pbkdf2_sha256(password: [u8], salt: [u8], iterations: i32, dk_len: i32): Result[u8[], Pbkdf2Error]>>=
// Largest eight-byte-aligned payload with space for a 32-byte array header in i32.
pub const MAX_OUTPUT_BYTES: i32 = 2147483608;

pub enum Pbkdf2Error {
  InvalidSaltLength(i32),
  InvalidIterations(i32),
  InvalidKeyLength(i32),
}

impl error.Error for Pbkdf2Error {}

impl cmp.Display for Pbkdf2Error {}

pub function (e: Pbkdf2Error) message(): string {
  return match (e) {
    InvalidSaltLength(n) => "PBKDF2 salt is too long to append a block number, got " + n.to_string(),
    InvalidIterations(n) => "PBKDF2 iteration count must be positive, got " + n.to_string(),
    InvalidKeyLength(n) => if (n > MAX_OUTPUT_BYTES) { "PBKDF2 key length exceeds the array limit, got " + n.to_string() } else { "PBKDF2 key length must be positive, got " + n.to_string() },
  };
}

pub function (e: Pbkdf2Error) to_string(): string {
  return e.message();
}

pub function pbkdf2_sha256(password: [u8], salt: [u8], iterations: i32, dk_len: i32): Result[u8[], Pbkdf2Error] {
  if (iterations < 1) {
    return Err(InvalidIterations(iterations));
  }
  if (dk_len < 1 || dk_len > MAX_OUTPUT_BYTES) {
    return Err(InvalidKeyLength(dk_len));
  }
  if (salt.len() > MAX_OUTPUT_BYTES - 4) {
    return Err(InvalidSaltLength(salt.len()));
  }
  return Ok(__pbkdf2_core(password, salt, iterations, dk_len));
}

// Returns false for a stored hash shorter than 16 bytes or an iteration count below one.
pub function pbkdf2_sha256_verify(password: [u8], salt: [u8], iterations: i32, expected: [u8]): boolean {
  if (expected.len() < 16) {
    return false;
  }
  let Ok(key) = pbkdf2_sha256(password, salt, iterations, expected.len()) else {
    return false;
  };
  let matches = consteq(key, expected);
  erase(key);
  return matches;
}
```

### `8 function __hkdf_extract(hlen: i32, salt: [u8], ikm: [u8]): u8[]`

```fern
<<8 function __hkdf_extract(hlen: i32, salt: [u8], ikm: [u8]): u8[]>>=
function __hkdf_extract(hlen: i32, salt: [u8], ikm: [u8]): u8[] {
  if (salt.len() == 0) {
    return __hmac(hlen, __zero_u8(hlen), ikm);
  }
  return __hmac(hlen, salt, ikm);
}

pub enum HkdfError {
  InvalidHkdfLength(i32),
}

impl error.Error for HkdfError {}

impl cmp.Display for HkdfError {}

pub function (e: HkdfError) message(): string {
  return match (e) {
    InvalidHkdfLength(n) => "HKDF output length in bytes must be positive and at most 255 times the hash length, got " + n.to_string(),
  };
}

pub function (e: HkdfError) to_string(): string {
  return e.message();
}

// RFC 5869 section 2.3 encodes the block counter in one byte.
function __hkdf_expand(hlen: i32, prk: [u8], info: [u8], length: i32): Result[u8[], HkdfError] {
  if (length < 1 || length > 255 * hlen) {
    return Err(InvalidHkdfLength(length));
  }
  return Ok(__hkdf_expand_valid(hlen, prk, info, length));
}

// One block needs no keyed state: the one-shot HMAC uses its pads as its
// buffers.
function __hkdf_expand_valid(hlen: i32, prk: [u8], info: [u8], length: i32): u8[] {
  if (length > hlen) {
    return __hkdf_expand_key(__hmac_key(hlen, prk), hlen, info, length);
  }
  let msg = __alloc_u8(info.len() + 1);
  msg = __bytes_into(msg, 0, info, 0, info.len());
  msg = msg.with(info.len(), 1 as u8);
  let t = __hmac(hlen, prk, msg);
  erase(msg);
  if (length == hlen) {
    return t;
  }
  let okm = __bytes_into(__alloc_u8(length), 0, t, 0, length);
  erase(t);
  return okm;
}

function __hkdf_expand_key(k: HmacKey, hlen: i32, info: [u8], length: i32): u8[] {
  let okm = __alloc_u8(length);
  let t: u8[] = [];
  let offset = 0;
  let i = 1;
  while (offset < length) {
    let msg = __alloc_u8(t.len() + info.len() + 1);
    msg = __bytes_into(msg, 0, t, 0, t.len());
    msg = __bytes_into(msg, t.len(), info, 0, info.len());
    msg = msg.with(t.len() + info.len(), (i & 255) as u8);
    let nt = k.mac(msg);
    erase(msg);
    erase(t);
    t = nt;
    let n = hlen;
    if (length - offset < n) {
      n = length - offset;
    }
    okm = __bytes_into(okm, offset, t, 0, n);
    offset += hlen;
    i += 1;
  }
  erase(t);
  return okm;
}
```

### `9 pub function hkdf_sha256_extract(salt: [u8], ikm: [u8]): u8[]`

```fern
<<9 pub function hkdf_sha256_extract(salt: [u8], ikm: [u8]): u8[]>>=
pub function hkdf_sha256_extract(salt: [u8], ikm: [u8]): u8[] {
  return __hkdf_extract(32, salt, ikm);
}

// The first expand block is HMAC(PRK, info || 0x01).
pub function hkdf_sha256_expand_block(prk: [u8], info: [u8]): u8[] {
  return __hkdf_expand_valid(32, prk, info, 32);
}

pub function hkdf_sha256_expand(prk: [u8], info: [u8], length: i32): Result[u8[], HkdfError] {
  return __hkdf_expand(32, prk, info, length);
}

pub function hkdf_sha256(salt: [u8], ikm: [u8], info: [u8], length: i32): Result[u8[], HkdfError] {
  let prk = __hkdf_extract(32, salt, ikm);
  let okm = __hkdf_expand(32, prk, info, length);
  erase(prk);
  return okm;
}

pub function hkdf_sha384_extract(salt: [u8], ikm: [u8]): u8[] {
  return __hkdf_extract(48, salt, ikm);
}

pub function hkdf_sha384_expand(prk: [u8], info: [u8], length: i32): Result[u8[], HkdfError] {
  return __hkdf_expand(48, prk, info, length);
}

pub function hkdf_sha384(salt: [u8], ikm: [u8], info: [u8], length: i32): Result[u8[], HkdfError] {
  let prk = __hkdf_extract(48, salt, ikm);
  let okm = __hkdf_expand(48, prk, info, length);
  erase(prk);
  return okm;
}

// The truncated value is below 2^31, so it has at most 10 digits. A digit
// count outside 1 through 10 stops the program with status 134.
pub function hotp_sha256(key: [u8], counter: i64, digits: i32): i32 {
  if (digits < 1 || digits > 10) {
    exit(134);
  }
  let msg = __alloc_u8(8);
  let i = 0;
  while (i < 8) {
    let shift = ((7 - i) * 8) as i64;
    msg = msg.with(i, (counter >> shift & 255 as i64) as u8);
    i += 1;
  }
  let hs = __hmac(32, key, msg);
  let bin = __hotp_window(hs);
  let m: i64 = 1;
  let d = 0;
  while (d < digits) {
    m *= 10 as i64;
    d += 1;
  }
  return (bin as i64 % m) as i32;
}

// The dynamic truncation of RFC 4226 section 5.3. The offset comes from the
// MAC, so each of the 16 windows is read and a mask keeps the one at the
// offset. No index and no branch depends on the MAC.
function __hotp_window(hs: [u8]): i32 {
  let offset = hs[hs.len() - 1] as i32 & 15;
  let bin = 0;
  let at = 0;
  while (at < 16) {
    let window: i32 = (hs[at] as i32 & 127) << 24
      | hs[at + 1] as i32 << 16
      | hs[at + 2] as i32 << 8
      | hs[at + 3] as i32;
    let same = (at ^ offset) - 1 >> 31 & 1;
    bin |= window & -same;
    at += 1;
  }
  return bin;
}

// A period below 1 second stops the program with status 134.
pub function totp_sha256(key: [u8], unix_time: i64, period: i32, digits: i32): i32 {
  if (period < 1) {
    exit(134);
  }
  let counter = unix_time / (period as i64);
  return hotp_sha256(key, counter, digits);
}
```

### `10 pub struct Sha3`

```fern
<<10 pub struct Sha3>>=
pub struct Sha3 {
  s00: u64,
  s01: u64,
  s02: u64,
  s03: u64,
  s04: u64,
  s05: u64,
  s06: u64,
  s07: u64,
  s08: u64,
  s09: u64,
  s10: u64,
  s11: u64,
  s12: u64,
  s13: u64,
  s14: u64,
  s15: u64,
  s16: u64,
  s17: u64,
  s18: u64,
  s19: u64,
  s20: u64,
  s21: u64,
  s22: u64,
  s23: u64,
  s24: u64,
  buf: u8[],
  buf_len: i32,
  rate: i32,
  out_len: i32,
}
```

### `11 function __sponge(rate: i32, out_len: i32): Sha3`

```fern
<<11 function __sponge(rate: i32, out_len: i32): Sha3>>=
function __sponge(rate: i32, out_len: i32): Sha3 {
  return Sha3 { s00: 0 as u64, s01: 0 as u64, s02: 0 as u64, s03: 0 as u64, s04: 0 as u64, s05: 0 as u64, s06: 0 as u64, s07: 0 as u64, s08: 0 as u64, s09: 0 as u64, s10: 0 as u64, s11: 0 as u64, s12: 0 as u64, s13: 0 as u64, s14: 0 as u64, s15: 0 as u64, s16: 0 as u64, s17: 0 as u64, s18: 0 as u64, s19: 0 as u64, s20: 0 as u64, s21: 0 as u64, s22: 0 as u64, s23: 0 as u64, s24: 0 as u64, buf: __zero_u8(rate), buf_len: 0, rate: rate, out_len: out_len };
}

function __sha3_with(bits: i32): Sha3 {
  let bytes = bits / 8;
  return __sponge(200 - 2 * bytes, bytes);
}
```

### `12 pub function sha3_224_new(): Sha3`

```fern
<<12 pub function sha3_224_new(): Sha3>>=
pub function sha3_224_new(): Sha3 {
  return __sha3_with(224);
}

pub function sha3_256_new(): Sha3 {
  return __sha3_with(256);
}

pub function sha3_384_new(): Sha3 {
  return __sha3_with(384);
}

pub function sha3_512_new(): Sha3 {
  return __sha3_with(512);
}
```

### `13 function __sha3_blocks(st: Sha3, bs: [u8], from: i32, nblocks: i32): Sha3`

```fern
<<13 function __sha3_blocks(st: Sha3, bs: [u8], from: i32, nblocks: i32): Sha3>>=
function __sha3_blocks(st: Sha3, bs: [u8], from: i32, nblocks: i32): Sha3 {
  let a00 = st.s00;
  let a01 = st.s01;
  let a02 = st.s02;
  let a03 = st.s03;
  let a04 = st.s04;
  let a05 = st.s05;
  let a06 = st.s06;
  let a07 = st.s07;
  let a08 = st.s08;
  let a09 = st.s09;
  let a10 = st.s10;
  let a11 = st.s11;
  let a12 = st.s12;
  let a13 = st.s13;
  let a14 = st.s14;
  let a15 = st.s15;
  let a16 = st.s16;
  let a17 = st.s17;
  let a18 = st.s18;
  let a19 = st.s19;
  let a20 = st.s20;
  let a21 = st.s21;
  let a22 = st.s22;
  let a23 = st.s23;
  let a24 = st.s24;
  let c0 = 0 as u64;
  let c1 = 0 as u64;
  let c2 = 0 as u64;
  let c3 = 0 as u64;
  let c4 = 0 as u64;
  let d0 = 0 as u64;
  let d1 = 0 as u64;
  let d2 = 0 as u64;
  let d3 = 0 as u64;
  let d4 = 0 as u64;
  let b00 = 0 as u64;
  let b01 = 0 as u64;
  let b02 = 0 as u64;
  let b03 = 0 as u64;
  let b04 = 0 as u64;
  let b05 = 0 as u64;
  let b06 = 0 as u64;
  let b07 = 0 as u64;
  let b08 = 0 as u64;
  let b09 = 0 as u64;
  let b10 = 0 as u64;
  let b11 = 0 as u64;
  let b12 = 0 as u64;
  let b13 = 0 as u64;
  let b14 = 0 as u64;
  let b15 = 0 as u64;
  let b16 = 0 as u64;
  let b17 = 0 as u64;
  let b18 = 0 as u64;
  let b19 = 0 as u64;
  let b20 = 0 as u64;
  let b21 = 0 as u64;
  let b22 = 0 as u64;
  let b23 = 0 as u64;
  let b24 = 0 as u64;
  let rc = [0x0000000000000001 as u64, 0x0000000000008082 as u64, 0x800000000000808a as u64, 0x8000000080008000 as u64, 0x000000000000808b as u64, 0x0000000080000001 as u64, 0x8000000080008081 as u64, 0x8000000000008009 as u64, 0x000000000000008a as u64, 0x0000000000000088 as u64, 0x0000000080008009 as u64, 0x000000008000000a as u64, 0x000000008000808b as u64, 0x800000000000008b as u64, 0x8000000000008089 as u64, 0x8000000000008003 as u64, 0x8000000000008002 as u64, 0x8000000000000080 as u64, 0x000000000000800a as u64, 0x800000008000000a as u64, 0x8000000080008081 as u64, 0x8000000000008080 as u64, 0x0000000080000001 as u64, 0x8000000080008008 as u64];
  let lanes = st.rate / 8;
  let at = from;
  let blk = 0;
  while (blk < nblocks) {
    a00 ^= __lane_in(bs, at, 0, lanes);
    a01 ^= __lane_in(bs, at, 1, lanes);
    a02 ^= __lane_in(bs, at, 2, lanes);
    a03 ^= __lane_in(bs, at, 3, lanes);
    a04 ^= __lane_in(bs, at, 4, lanes);
    a05 ^= __lane_in(bs, at, 5, lanes);
    a06 ^= __lane_in(bs, at, 6, lanes);
    a07 ^= __lane_in(bs, at, 7, lanes);
    a08 ^= __lane_in(bs, at, 8, lanes);
    a09 ^= __lane_in(bs, at, 9, lanes);
    a10 ^= __lane_in(bs, at, 10, lanes);
    a11 ^= __lane_in(bs, at, 11, lanes);
    a12 ^= __lane_in(bs, at, 12, lanes);
    a13 ^= __lane_in(bs, at, 13, lanes);
    a14 ^= __lane_in(bs, at, 14, lanes);
    a15 ^= __lane_in(bs, at, 15, lanes);
    a16 ^= __lane_in(bs, at, 16, lanes);
    a17 ^= __lane_in(bs, at, 17, lanes);
    a18 ^= __lane_in(bs, at, 18, lanes);
    a19 ^= __lane_in(bs, at, 19, lanes);
    a20 ^= __lane_in(bs, at, 20, lanes);
    let r = 0;
    while (r < 24) {
      c0 = a00 ^ a05 ^ a10 ^ a15 ^ a20;
      c1 = a01 ^ a06 ^ a11 ^ a16 ^ a21;
      c2 = a02 ^ a07 ^ a12 ^ a17 ^ a22;
      c3 = a03 ^ a08 ^ a13 ^ a18 ^ a23;
      c4 = a04 ^ a09 ^ a14 ^ a19 ^ a24;
      d0 = c4 ^ (c1 << 1 as u64 | c1 >> 63 as u64);
      d1 = c0 ^ (c2 << 1 as u64 | c2 >> 63 as u64);
      d2 = c1 ^ (c3 << 1 as u64 | c3 >> 63 as u64);
      d3 = c2 ^ (c4 << 1 as u64 | c4 >> 63 as u64);
      d4 = c3 ^ (c0 << 1 as u64 | c0 >> 63 as u64);
      a00 ^= d0;
      a01 ^= d1;
      a02 ^= d2;
      a03 ^= d3;
      a04 ^= d4;
      a05 ^= d0;
      a06 ^= d1;
      a07 ^= d2;
      a08 ^= d3;
      a09 ^= d4;
      a10 ^= d0;
      a11 ^= d1;
      a12 ^= d2;
      a13 ^= d3;
      a14 ^= d4;
      a15 ^= d0;
      a16 ^= d1;
      a17 ^= d2;
      a18 ^= d3;
      a19 ^= d4;
      a20 ^= d0;
      a21 ^= d1;
      a22 ^= d2;
      a23 ^= d3;
      a24 ^= d4;
      b00 = a00;
      b10 = a01 << 1 as u64 | a01 >> 63 as u64;
      b20 = a02 << 62 as u64 | a02 >> 2 as u64;
      b05 = a03 << 28 as u64 | a03 >> 36 as u64;
      b15 = a04 << 27 as u64 | a04 >> 37 as u64;
      b16 = a05 << 36 as u64 | a05 >> 28 as u64;
      b01 = a06 << 44 as u64 | a06 >> 20 as u64;
      b11 = a07 << 6 as u64 | a07 >> 58 as u64;
      b21 = a08 << 55 as u64 | a08 >> 9 as u64;
      b06 = a09 << 20 as u64 | a09 >> 44 as u64;
      b07 = a10 << 3 as u64 | a10 >> 61 as u64;
      b17 = a11 << 10 as u64 | a11 >> 54 as u64;
      b02 = a12 << 43 as u64 | a12 >> 21 as u64;
      b12 = a13 << 25 as u64 | a13 >> 39 as u64;
      b22 = a14 << 39 as u64 | a14 >> 25 as u64;
      b23 = a15 << 41 as u64 | a15 >> 23 as u64;
      b08 = a16 << 45 as u64 | a16 >> 19 as u64;
      b18 = a17 << 15 as u64 | a17 >> 49 as u64;
      b03 = a18 << 21 as u64 | a18 >> 43 as u64;
      b13 = a19 << 8 as u64 | a19 >> 56 as u64;
      b14 = a20 << 18 as u64 | a20 >> 46 as u64;
      b24 = a21 << 2 as u64 | a21 >> 62 as u64;
      b09 = a22 << 61 as u64 | a22 >> 3 as u64;
      b19 = a23 << 56 as u64 | a23 >> 8 as u64;
      b04 = a24 << 14 as u64 | a24 >> 50 as u64;
      a00 = b00 ^ (b01 ^ 0xffffffffffffffff as u64) & b02;
      a01 = b01 ^ (b02 ^ 0xffffffffffffffff as u64) & b03;
      a02 = b02 ^ (b03 ^ 0xffffffffffffffff as u64) & b04;
      a03 = b03 ^ (b04 ^ 0xffffffffffffffff as u64) & b00;
      a04 = b04 ^ (b00 ^ 0xffffffffffffffff as u64) & b01;
      a05 = b05 ^ (b06 ^ 0xffffffffffffffff as u64) & b07;
      a06 = b06 ^ (b07 ^ 0xffffffffffffffff as u64) & b08;
      a07 = b07 ^ (b08 ^ 0xffffffffffffffff as u64) & b09;
      a08 = b08 ^ (b09 ^ 0xffffffffffffffff as u64) & b05;
      a09 = b09 ^ (b05 ^ 0xffffffffffffffff as u64) & b06;
      a10 = b10 ^ (b11 ^ 0xffffffffffffffff as u64) & b12;
      a11 = b11 ^ (b12 ^ 0xffffffffffffffff as u64) & b13;
      a12 = b12 ^ (b13 ^ 0xffffffffffffffff as u64) & b14;
      a13 = b13 ^ (b14 ^ 0xffffffffffffffff as u64) & b10;
      a14 = b14 ^ (b10 ^ 0xffffffffffffffff as u64) & b11;
      a15 = b15 ^ (b16 ^ 0xffffffffffffffff as u64) & b17;
      a16 = b16 ^ (b17 ^ 0xffffffffffffffff as u64) & b18;
      a17 = b17 ^ (b18 ^ 0xffffffffffffffff as u64) & b19;
      a18 = b18 ^ (b19 ^ 0xffffffffffffffff as u64) & b15;
      a19 = b19 ^ (b15 ^ 0xffffffffffffffff as u64) & b16;
      a20 = b20 ^ (b21 ^ 0xffffffffffffffff as u64) & b22;
      a21 = b21 ^ (b22 ^ 0xffffffffffffffff as u64) & b23;
      a22 = b22 ^ (b23 ^ 0xffffffffffffffff as u64) & b24;
      a23 = b23 ^ (b24 ^ 0xffffffffffffffff as u64) & b20;
      a24 = b24 ^ (b20 ^ 0xffffffffffffffff as u64) & b21;
      a00 ^= rc[r];
      r += 1;
    }
    at += st.rate;
    blk += 1;
  }
  return Sha3 { ...st, s00: a00, s01: a01, s02: a02, s03: a03, s04: a04, s05: a05, s06: a06, s07: a07, s08: a08, s09: a09, s10: a10, s11: a11, s12: a12, s13: a13, s14: a14, s15: a15, s16: a16, s17: a17, s18: a18, s19: a19, s20: a20, s21: a21, s22: a22, s23: a23, s24: a24 };
}
```

### `14 function __lane_in(bs: [u8], at: i32, i: i32, lanes: i32): u64`

```fern
<<14 function __lane_in(bs: [u8], at: i32, i: i32, lanes: i32): u64>>=
function __lane_in(bs: [u8], at: i32, i: i32, lanes: i32): u64 {
  if (i >= lanes) {
    return 0 as u64;
  }
  let o = at + i * 8;
  return bs[o] as u64 | bs[o + 1] as u64 << 8 as u64 | bs[o + 2] as u64 << 16 as u64 | bs[o + 3] as u64 << 24 as u64 | bs[o + 4] as u64 << 32 as u64 | bs[o + 5] as u64 << 40 as u64 | bs[o + 6] as u64 << 48 as u64 | bs[o + 7] as u64 << 56 as u64;
}

function __sha3_absorb(own h: Sha3, bs: [u8]): Sha3 {
  let n = bs.len();
  let pos = 0;
  let bl = h.buf_len;
  if (bl > 0) {
    let take = h.rate - bl;
    if (take > n) {
      take = n;
    }
    h = Sha3 { ...h, buf: __bytes_into(h.buf, bl, bs, 0, take) };
    bl += take;
    pos = take;
    if (bl == h.rate) {
      h = __sha3_blocks(h, h.buf, 0, 1);
      bl = 0;
    }
  }
  let nb = (n - pos) / h.rate;
  if (nb > 0) {
    h = __sha3_blocks(h, bs, pos, nb);
    pos += nb * h.rate;
  }
  if (pos < n) {
    h = Sha3 { ...h, buf: __bytes_into(h.buf, bl, bs, pos, n - pos) };
    bl += n - pos;
  }
  return Sha3 { ...h, buf_len: bl };
}
```

### `15 pub function (h: Sha3) update(chunk: [u8]): Sha3`

```fern
<<15 pub function (h: Sha3) update(chunk: [u8]): Sha3>>=
pub function (h: Sha3) update(chunk: [u8]): Sha3 {
  h = __sha3_absorb(h, chunk);
  return h;
}
```

### `16 function __sha3_pad(h: Sha3, domain: u8): Sha3`

```fern
<<16 function __sha3_pad(h: Sha3, domain: u8): Sha3>>=
function __sha3_pad(h: Sha3, domain: u8): Sha3 {
  let pad = __bytes_into(__zero_u8(h.rate), 0, h.buf, 0, h.buf_len);
  pad = pad.with(h.buf_len, domain);
  pad = pad.with(h.rate - 1, (pad[h.rate - 1] | 0x80) as u8);
  return __sha3_blocks(h, pad, 0, 1);
}
```

### `17 pub function (h: Sha3) finish(): u8[]`

```fern
<<17 pub function (h: Sha3) finish(): u8[]>>=
pub function (h: Sha3) finish(): u8[] {
  return __sha3_out(__sha3_pad(h, 0x06 as u8), __alloc_u8(h.out_len), h.out_len);
}
```

### `18 function __sha3_out(st: Sha3, own out: u8[], n: i32): u8[]`

```fern
<<18 function __sha3_out(st: Sha3, own out: u8[], n: i32): u8[]>>=
function __sha3_out(st: Sha3, own out: u8[], n: i32): u8[] {
  out = __put_lane(out, 0, st.s00, n);
  out = __put_lane(out, 8, st.s01, n);
  out = __put_lane(out, 16, st.s02, n);
  out = __put_lane(out, 24, st.s03, n);
  out = __put_lane(out, 32, st.s04, n);
  out = __put_lane(out, 40, st.s05, n);
  out = __put_lane(out, 48, st.s06, n);
  out = __put_lane(out, 56, st.s07, n);
  out = __put_lane(out, 64, st.s08, n);
  out = __put_lane(out, 72, st.s09, n);
  out = __put_lane(out, 80, st.s10, n);
  out = __put_lane(out, 88, st.s11, n);
  out = __put_lane(out, 96, st.s12, n);
  out = __put_lane(out, 104, st.s13, n);
  out = __put_lane(out, 112, st.s14, n);
  out = __put_lane(out, 120, st.s15, n);
  out = __put_lane(out, 128, st.s16, n);
  out = __put_lane(out, 136, st.s17, n);
  out = __put_lane(out, 144, st.s18, n);
  out = __put_lane(out, 152, st.s19, n);
  return __put_lane(out, 160, st.s20, n);
}

function __put_lane(own out: u8[], at: i32, lane: u64, n: i32): u8[] {
  let i = 0;
  while (i < 8 && at + i < n) {
    out = out.with(at + i, (lane >> (i * 8) as u64 & 255 as u64) as u8);
    i += 1;
  }
  return out;
}
```

### `19 pub function sha3_224(s: [u8]): u8[]`

```fern
<<19 pub function sha3_224(s: [u8]): u8[]>>=
pub function sha3_224(s: [u8]): u8[] {
  return sha3_224_new().update(s).finish();
}

pub function sha3_256(s: [u8]): u8[] {
  return sha3_256_new().update(s).finish();
}

pub function sha3_384(s: [u8]): u8[] {
  return sha3_384_new().update(s).finish();
}

pub function sha3_512(s: [u8]): u8[] {
  return sha3_512_new().update(s).finish();
}
```

### `20 pub struct Shake`

```fern
<<20 pub struct Shake>>=
pub struct Shake {
  sponge: Sha3,
}

pub struct ShakeReader {
  sponge: Sha3,
}
```

### `21 pub function shake128_new(): Shake`

```fern
<<21 pub function shake128_new(): Shake>>=
pub function shake128_new(): Shake {
  return Shake { sponge: __sponge(168, 0) };
}

pub function shake256_new(): Shake {
  return Shake { sponge: __sponge(136, 0) };
}

pub function (own x: Shake) update(chunk: [u8]): Shake {
  return Shake { ...x, sponge: __sha3_absorb(x.sponge, chunk) };
}

pub function (x: Shake) reader(): ShakeReader {
  let st = __sha3_pad(x.sponge, 0x1f as u8);
  return ShakeReader { sponge: Sha3 { ...st, buf: __sha3_out(st, __alloc_u8(st.rate), st.rate), buf_len: 0 } };
}

pub function (r: ShakeReader) squeeze(n: i32): (u8[], ShakeReader) {
  if (n < 0 || n > MAX_OUTPUT_BYTES) {
    return ([], r);
  }
  let st = r.sponge;
  let out = __alloc_u8(n);
  let at = 0;
  while (at < n) {
    if (st.buf_len == st.rate) {
      st = __sha3_blocks(st, __zero_u8(st.rate), 0, 1);
      st = Sha3 { ...st, buf: __sha3_out(st, __alloc_u8(st.rate), st.rate), buf_len: 0 };
    }
    let take = st.rate - st.buf_len;
    if (take > n - at) {
      take = n - at;
    }
    out = __bytes_into(out, at, st.buf, st.buf_len, take);
    st = Sha3 { ...st, buf_len: st.buf_len + take };
    at += take;
  }
  return (out, ShakeReader { sponge: st });
}

pub function (r: ShakeReader) try_squeeze(n: i32): Result[(u8[], ShakeReader), ShakeError] {
  if (n < 0 || n > MAX_OUTPUT_BYTES) {
    return Err(InvalidOutputLength(n));
  }
  return Ok(r.squeeze(n));
}

pub enum ShakeError {
  InvalidOutputLength(i32),
}

impl error.Error for ShakeError {}

impl cmp.Display for ShakeError {}

pub function (e: ShakeError) message(): string {
  return match (e) {
    InvalidOutputLength(n) => if (n > MAX_OUTPUT_BYTES) { "SHAKE output length exceeds the array limit, got " + n.to_string() } else { "SHAKE output length must be positive, got " + n.to_string() },
  };
}

pub function (e: ShakeError) to_string(): string {
  return e.message();
}

pub function shake128(data: [u8], out_len: i32): Result[u8[], ShakeError] {
  if (out_len < 1 || out_len > MAX_OUTPUT_BYTES) {
    return Err(InvalidOutputLength(out_len));
  }
  return Ok(shake128_new().update(data).reader().squeeze(out_len).0);
}

pub function shake256(data: [u8], out_len: i32): Result[u8[], ShakeError] {
  if (out_len < 1 || out_len > MAX_OUTPUT_BYTES) {
    return Err(InvalidOutputLength(out_len));
  }
  return Ok(shake256_new().update(data).reader().squeeze(out_len).0);
}
```

### `22 pub function erase[T: ops.Zero](own xs: T[]): void`

`with` writes the element type's zero in place when no other reference shares the array, so the block holds zeros when it returns to the allocator. A reference that another value still shares keeps its bytes for that value, and only this one ends. No compiler pass removes a store to an array, and `TestSelfHostEraseZeroesStorage` reads the released block back through a raw allocation to pin that.

```fern
<<22 pub function erase[T: ops.Zero](own xs: T[]): void>>=
pub function erase[T: ops.Zero](own xs: T[]): void {
  let n = xs.len();
  let i = 0;
  while (i < n) {
    xs = xs.with(i, T.zero());
    i += 1;
  }
}
```

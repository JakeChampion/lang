# The BLAKE2s digest

This module implements BLAKE2s of RFC 7693, with a key or without one. BLAKE2s works on 32-bit words, and its digest is at most 32 bytes. WireGuard and some Noise protocols use it. `std/crypto` has BLAKE2b, which works on 64-bit words.

## Model

`new` and `keyed` give a state for a digest of a given size. `update` adds bytes, and `finish` gives the digest. The state implements `crypto.Digest`.

A digest with a key authenticates a message: only a person who has the key can make it. This is a part of BLAKE2s itself, and it does not need HMAC. `hmac` is for a protocol whose specification asks for HMAC with BLAKE2s, as Noise does.

## Contracts

- The size of a digest is 1 to 32 bytes, or the result is `DigestLength`.
- The key of `keyed` and of `mac` is 1 to 32 bytes, or the result is `KeyLength`. The key of `hmac` has no limit.
- Compare a code with `crypto.consteq`, which takes the same time for each pair of the same length.

## Executable example

The two digests come from RFC 7693 and from the `hashlib` module of Python.

```fern test name=std-crypto-blake2s-example
import "std/crypto/blake2s";
import "std/hex";

function main(): i32 {
  if hex.encode(blake2s.digest("abc".as_bytes())) != "508c5e8c327c14e2e1a72ba34eeb452f37458b209ed63a294d999b4c86675982" {
    return 1;
  }
  let Ok(code) = blake2s.mac(16, "a key".as_bytes(), "a message".as_bytes()) else {
    return 2;
  };
  if hex.encode(code) != "a90f5f155f7703c60ee27758b7c4d925" {
    return 3;
  }
  0
}
```

## Module assembly

```fern
<<*>>=
// BLAKE2s of RFC 7693, with a key or without one.

<<dependencies>>

<<errors>>

<<state>>

<<compression>>

<<updates>>

<<one call>>
```

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "std/array";
import "std/crypto";
```

### `errors`

```fern
<<errors>>=
// The bytes of a block, and the most bytes of a digest and of a key.
pub const BLOCK: i32 = 64;

pub const LONGEST: i32 = 32;

@derive(cmp.Eq)
pub enum Blake2sError { DigestLength(i32), KeyLength(i32) }

pub function (e: Blake2sError) message(): string {
  match e {
    DigestLength(n) => f"blake2s: a digest of {n} bytes is not between 1 and 32",
    KeyLength(n) => f"blake2s: a key of {n} bytes is not between 1 and 32",
  }
}

pub function (e: Blake2sError) to_string(): string {
  e.message()
}

impl error.Error for Blake2sError {}

impl cmp.Display for Blake2sError {}
```

### `state`

`held` keeps the last block until more bytes arrive, because the compression of the last block has a mark. The block of a key goes before the message.

```fern
<<state>>=
// The chain value of the blocks so far.
struct Chain { h0: u32, h1: u32, h2: u32, h3: u32, h4: u32, h5: u32, h6: u32, h7: u32 }

// The state of a digest. `held` has the last bytes, 64 at most, because the
// last block needs a mark. `total` counts the bytes before them.
@secret
pub opaque struct Blake2s { chain: Chain, held: u8[], total: u64, size: i32 }

impl crypto.Digest for Blake2s {}
```

### `compression`

The ten rounds are written out. A loop that reads the order of the words from a table takes about twice the time.

```fern
<<compression>>=
const IV0: u32 = 0x6a09e667;

const IV1: u32 = 0xbb67ae85;

const IV2: u32 = 0x3c6ef372;

const IV3: u32 = 0xa54ff53a;

const IV4: u32 = 0x510e527f;

const IV5: u32 = 0x9b05688c;

const IV6: u32 = 0x1f83d9ab;

const IV7: u32 = 0x5be0cd19;

@inline
function word(data: [u8], at: i32): u32 {
  data[at] as u32 | data[at + 1] as u32 << 8 | data[at + 2] as u32 << 16 | data[at + 3] as u32 << 24
}

@inline
function turned(x: u32, n: i32): u32 {
  x >> n as u32 | x << (32 - n) as u32
}

// The chain after the block at `at`. `count` is the count of the bytes up to
// the end of the block.
function compressed(h: Chain, data: [u8], at: i32, count: u64, last: bool): Chain {
  let (v0, v1, v2, v3, v4, v5, v6, v7) = (h.h0, h.h1, h.h2, h.h3, h.h4, h.h5, h.h6, h.h7);
  let (v8, v9, v10, v11) = (IV0, IV1, IV2, IV3);
  let (v12, v13) = (IV4 ^ (count & 0xffffffff as u64) as u32, IV5 ^ (count >> 32) as u32);
  let (v14, v15) = (if last { ~IV6 } else { IV6 }, IV7);
  let m0 = word(data, at);
  let m1 = word(data, at + 4);
  let m2 = word(data, at + 8);
  let m3 = word(data, at + 12);
  let m4 = word(data, at + 16);
  let m5 = word(data, at + 20);
  let m6 = word(data, at + 24);
  let m7 = word(data, at + 28);
  let m8 = word(data, at + 32);
  let m9 = word(data, at + 36);
  let m10 = word(data, at + 40);
  let m11 = word(data, at + 44);
  let m12 = word(data, at + 48);
  let m13 = word(data, at + 52);
  let m14 = word(data, at + 56);
  let m15 = word(data, at + 60);
  v0 = v0 + v4 + m0;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m1;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m2;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m3;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m4;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m5;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m6;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m7;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m8;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m9;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m10;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m11;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m12;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m13;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m14;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m15;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m14;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m10;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m4;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m8;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m9;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m15;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m13;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m6;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m1;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m12;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m0;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m2;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m11;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m7;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m5;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m3;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m11;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m8;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m12;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m0;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m5;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m2;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m15;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m13;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m10;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m14;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m3;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m6;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m7;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m1;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m9;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m4;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m7;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m9;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m3;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m1;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m13;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m12;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m11;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m14;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m2;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m6;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m5;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m10;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m4;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m0;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m15;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m8;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m9;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m0;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m5;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m7;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m2;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m4;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m10;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m15;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m14;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m1;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m11;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m12;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m6;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m8;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m3;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m13;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m2;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m12;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m6;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m10;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m0;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m11;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m8;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m3;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m4;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m13;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m7;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m5;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m15;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m14;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m1;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m9;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m12;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m5;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m1;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m15;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m14;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m13;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m4;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m10;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m0;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m7;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m6;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m3;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m9;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m2;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m8;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m11;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m13;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m11;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m7;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m14;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m12;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m1;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m3;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m9;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m5;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m0;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m15;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m4;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m8;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m6;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m2;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m10;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m6;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m15;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m14;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m9;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m11;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m3;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m0;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m8;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m12;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m2;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m13;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m7;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m1;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m4;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m10;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m5;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  v0 = v0 + v4 + m10;
  v12 = turned(v12 ^ v0, 16);
  v8 += v12;
  v4 = turned(v4 ^ v8, 12);
  v0 = v0 + v4 + m2;
  v12 = turned(v12 ^ v0, 8);
  v8 += v12;
  v4 = turned(v4 ^ v8, 7);
  v1 = v1 + v5 + m8;
  v13 = turned(v13 ^ v1, 16);
  v9 += v13;
  v5 = turned(v5 ^ v9, 12);
  v1 = v1 + v5 + m4;
  v13 = turned(v13 ^ v1, 8);
  v9 += v13;
  v5 = turned(v5 ^ v9, 7);
  v2 = v2 + v6 + m7;
  v14 = turned(v14 ^ v2, 16);
  v10 += v14;
  v6 = turned(v6 ^ v10, 12);
  v2 = v2 + v6 + m6;
  v14 = turned(v14 ^ v2, 8);
  v10 += v14;
  v6 = turned(v6 ^ v10, 7);
  v3 = v3 + v7 + m1;
  v15 = turned(v15 ^ v3, 16);
  v11 += v15;
  v7 = turned(v7 ^ v11, 12);
  v3 = v3 + v7 + m5;
  v15 = turned(v15 ^ v3, 8);
  v11 += v15;
  v7 = turned(v7 ^ v11, 7);
  v0 = v0 + v5 + m15;
  v15 = turned(v15 ^ v0, 16);
  v10 += v15;
  v5 = turned(v5 ^ v10, 12);
  v0 = v0 + v5 + m11;
  v15 = turned(v15 ^ v0, 8);
  v10 += v15;
  v5 = turned(v5 ^ v10, 7);
  v1 = v1 + v6 + m9;
  v12 = turned(v12 ^ v1, 16);
  v11 += v12;
  v6 = turned(v6 ^ v11, 12);
  v1 = v1 + v6 + m14;
  v12 = turned(v12 ^ v1, 8);
  v11 += v12;
  v6 = turned(v6 ^ v11, 7);
  v2 = v2 + v7 + m3;
  v13 = turned(v13 ^ v2, 16);
  v8 += v13;
  v7 = turned(v7 ^ v8, 12);
  v2 = v2 + v7 + m12;
  v13 = turned(v13 ^ v2, 8);
  v8 += v13;
  v7 = turned(v7 ^ v8, 7);
  v3 = v3 + v4 + m13;
  v14 = turned(v14 ^ v3, 16);
  v9 += v14;
  v4 = turned(v4 ^ v9, 12);
  v3 = v3 + v4 + m0;
  v14 = turned(v14 ^ v3, 8);
  v9 += v14;
  v4 = turned(v4 ^ v9, 7);
  Chain { h0: h.h0 ^ v0 ^ v8, h1: h.h1 ^ v1 ^ v9, h2: h.h2 ^ v2 ^ v10, h3: h.h3 ^ v3 ^ v11, h4: h.h4 ^ v4 ^ v12, h5: h.h5 ^ v5 ^ v13, h6: h.h6 ^ v6 ^ v14, h7: h.h7 ^ v7 ^ v15 }
}
```

### `updates`

```fern
<<updates>>=
// The state for a digest of `size` bytes.
pub function new(size: i32): Result[Blake2s, Blake2sError] {
  checked(size, [])
}

// The state for a code of `size` bytes that only a person with `key` can make.
pub function keyed(size: i32, key: [u8]): Result[Blake2s, Blake2sError] {
  if key.len() < 1 || key.len() > LONGEST {
    return Err(KeyLength(key.len()));
  }
  checked(size, key)
}

function checked(size: i32, key: [u8]): Result[Blake2s, Blake2sError] {
  if size < 1 || size > LONGEST {
    return Err(DigestLength(size));
  }
  Ok(started(size, key))
}

// The state before the first byte. The size and the key are in their ranges.
function started(size: i32, key: [u8]): Blake2s {
  let chain = Chain { h0: IV0 ^ 0x01010000 as u32 ^ key.len() as u32 << 8 ^ size as u32, h1: IV1, h2: IV2, h3: IV3, h4: IV4, h5: IV5, h6: IV6, h7: IV7 };
  let held: u8[] = [];
  if key.len() > 0 {
    held = held.concat(key);
    while held.len() < BLOCK {
      held = held.append(0u8);
    }
  }
  Blake2s { chain: chain, held: held, total: 0 as u64, size: size }
}

pub function (s: Blake2s) update(data: [u8]): Blake2s {
  let Blake2s { chain, held, total, size } = s;
  let at = (BLOCK - held.len()).min(data.len());
  held = held.concat(data[0:at]);
  if at == data.len() {
    return Blake2s { chain: chain, held: held, total: total, size: size };
  }
  total += BLOCK as u64;
  chain = compressed(chain, held, 0, total, false);
  while data.len() - at > BLOCK {
    total += BLOCK as u64;
    chain = compressed(chain, data, at, total, false);
    at += BLOCK;
  }
  Blake2s { chain: chain, held: held.take(0).concat(data[at:data.len()]), total: total, size: size }
}

pub function (s: Blake2s) finish(): u8[] {
  let Blake2s { chain, held, total, size } = s;
  let count = total + held.len() as u64;
  while held.len() < BLOCK {
    held = held.append(0u8);
  }
  let h = compressed(chain, held, 0, count, true);
  let out: u8[] = [];
  for w in [h.h0, h.h1, h.h2, h.h3, h.h4, h.h5, h.h6, h.h7] {
    for k in 0..4 {
      if out.len() < size {
        out = out.append((w >> (8 * k) as u32 & 255 as u32) as u8);
      }
    }
  }
  out
}
```

### `one call`

HMAC is that of RFC 2104, with a block of 64 bytes. The blocks of the key are erased after use.

```fern
<<one call>>=
// The digest of `data`, with 32 bytes.
pub function digest(data: [u8]): u8[] {
  let s = started(LONGEST, []);
  s.update(data).finish()
}

// The code of `data` with a key, of `size` bytes.
pub function mac(size: i32, key: [u8], data: [u8]): Result[u8[], Blake2sError] {
  let s = keyed(size, key)?;
  Ok(s.update(data).finish())
}

// HMAC of `data` with BLAKE2s, of 32 bytes.
pub function hmac(key: [u8], data: [u8]): u8[] {
  if key.len() > BLOCK {
    let short = digest(key);
    let out = hmac(short, data);
    crypto.erase(short);
    return out;
  }
  let inner = padded(key, 0x36u8);
  let outer = padded(key, 0x5cu8);
  let first = started(LONGEST, []).update(inner).update(data).finish();
  let out = started(LONGEST, []).update(outer).update(first).finish();
  crypto.erase(inner);
  crypto.erase(outer);
  crypto.erase(first);
  out
}

// A block of the key with each byte changed by `mark`.
function padded(key: [u8], mark: u8): u8[] {
  let out: u8[] = [];
  for k in key {
    out = out.append(k ^ mark);
  }
  while out.len() < BLOCK {
    out = out.append(mark);
  }
  out
}
```

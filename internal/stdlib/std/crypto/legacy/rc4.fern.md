# The RC4 stream cipher

This module implements the RC4 stream cipher, as RFC 6229 gives its test vectors. It is for old formats that still use it, such as PDF files with the revisions 2, 3 and 4 of the standard security handler. Do not use RC4 for new data: RFC 7465 prohibits it for TLS, because the first bytes of its key stream show data about the key.

## Model

The cipher has a state of 256 bytes, which is a permutation of the values 0 to 255. The key schedule mixes the key into the state. Each step then swaps two bytes of the state and gives one byte of the key stream. The output is the XOR of the data and the key stream, so the same function encrypts and decrypts.

## Contracts

- A key of fewer than 1 byte or of more than 256 bytes gives `KeyLength`.
- `apply` starts at the first byte of the key stream. It does not drop bytes.
- The operations do not run in constant time: each step reads the state at an index that is secret.
- The module has no check of the integrity of the data.

## Executable example

```fern test name=std-crypto-rc4-example
import "std/crypto/legacy/rc4";

function main(): i32 {
  let key = "Key".as_bytes();
  let Ok(sealed) = rc4.apply(key, "Plaintext".as_bytes()) else { return 1; };
  if (sealed.len() != 9 || sealed[0] != 0xbbu8 || sealed[8] != 0xd3u8) { return 2; }
  let Ok(opened) = rc4.apply(key, sealed) else { return 3; };
  if (opened[0] != b'P' || opened[8] != b't') { return 4; }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module implements the RC4 stream cipher for old formats.

import "core/cmp";
import "core/error";

<<errors>>

<<the key schedule>>

<<the key stream>>
```

### Errors

```fern
<<errors>>=
// The error keeps the length that the caller gave.
pub enum Rc4Error {
  KeyLength(i32),
}

impl error.Error for Rc4Error {}

impl cmp.Display for Rc4Error {}

pub function (e: Rc4Error) to_string(): string {
  return e.message();
}

pub function (e: Rc4Error) message(): string {
  return match (e) {
    KeyLength(n) => "rc4: the key is " + n.to_string() + " bytes, want 1 to 256",
  };
}
```

### The key schedule

The state starts as the values 0 to 255 in order. For each index `i`, the schedule adds the byte at `i` and one byte of the key to `j`. It then swaps the bytes at `i` and at `j`.

```fern
<<the key schedule>>=
// The state of the cipher for the key `key`, one value for each byte.
function schedule(key: [u8]): i32[] {
  let s = __alloc_i32(256);
  for i in 0..256 {
    s = s.with(i, i);
  }
  let j = 0;
  let at = 0;
  for i in 0..256 {
    let a = s[i];
    j = j + a + key[at] as i32 & 255;
    s = s.with(i, s[j]).with(j, a);
    at += 1;
    if (at == key.len()) {
      at = 0;
    }
  }
  return s;
}
```

### The key stream

```fern
<<the key stream>>=
// The XOR of `data` and the key stream of the key `key`. The function
// encrypts plaintext and decrypts ciphertext.
pub function apply(key: [u8], data: [u8]): Result[u8[], Rc4Error] {
  if (key.len() < 1 || key.len() > 256) {
    return Err(KeyLength(key.len()));
  }
  let s = schedule(key);
  let out = __alloc_u8(data.len());
  let i = 0;
  let j = 0;
  for k in 0..data.len() {
    i = i + 1 & 255;
    let a = s[i];
    j = j + a & 255;
    let b = s[j];
    s = s.with(i, b).with(j, a);
    out = out.with(k, data[k] ^ s[a + b & 255] as u8);
  }
  return Ok(out);
}
```

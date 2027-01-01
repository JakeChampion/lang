# TLS cipher suites

This module names the cipher suites that a TLS hello can hold.

## Model

TLS 1.3 and TLS 1.2 share one code space, but a suite belongs to one version. `Suite` keeps the two apart, so a suite of one version cannot take the place of a suite of the other.

## Contracts

`Unlisted` holds a code that the module does not name, so each code from a peer keeps its number. This includes the reserved codes that a client sends to test a server.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Suite12>>

<<4 pub enum Suite>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module names the cipher suites that a TLS hello can hold.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/tls/keyschedule";
import "core/cmp";
```

### `3 pub enum Suite12`

The TLS 1.2 suites that the client takes: ECDHE with an AEAD (RFC 5289, RFC 7905).

```fern
<<3 pub enum Suite12>>=
@derive(cmp.Eq)
pub enum Suite12 {
  EcdsaAes128Gcm,
  RsaAes128Gcm,
  EcdsaAes256Gcm,
  RsaAes256Gcm,
  EcdsaChaCha20Poly1305,
  RsaChaCha20Poly1305,
}

pub function (s: Suite12) code(): i32 {
  match s {
    EcdsaAes128Gcm => 0xc02b,
    RsaAes128Gcm => 0xc02f,
    EcdsaAes256Gcm => 0xc02c,
    RsaAes256Gcm => 0xc030,
    EcdsaChaCha20Poly1305 => 0xcca9,
    RsaChaCha20Poly1305 => 0xcca8,
  }
}

// The TLS 1.3 suite with the AEAD and the hash of s.
pub function (s: Suite12) tls13(): keyschedule.CipherSuite {
  match s {
    EcdsaAes128Gcm | RsaAes128Gcm => keyschedule.Aes128GcmSha256,
    EcdsaAes256Gcm | RsaAes256Gcm => keyschedule.Aes256GcmSha384,
    EcdsaChaCha20Poly1305 | RsaChaCha20Poly1305 => keyschedule.ChaCha20Poly1305Sha256,
  }
}
```

### `4 pub enum Suite`

```fern
<<4 pub enum Suite>>=
// A suite in a hello. `Unlisted` holds a code that has no name here.
@derive(cmp.Eq)
pub enum Suite {
  Tls13(keyschedule.CipherSuite),
  Tls12(Suite12),
  Unlisted(i32),
}

pub function (s: Suite) code(): i32 {
  match s {
    Tls13(c) => c.code(),
    Tls12(c) => c.code(),
    Unlisted(n) => n,
  }
}

pub function from_code(n: i32): Suite {
  match n {
    0x1301 => Tls13(keyschedule.Aes128GcmSha256),
    0x1302 => Tls13(keyschedule.Aes256GcmSha384),
    0x1303 => Tls13(keyschedule.ChaCha20Poly1305Sha256),
    0xc02b => Tls12(EcdsaAes128Gcm),
    0xc02f => Tls12(RsaAes128Gcm),
    0xc02c => Tls12(EcdsaAes256Gcm),
    0xc030 => Tls12(RsaAes256Gcm),
    0xcca9 => Tls12(EcdsaChaCha20Poly1305),
    0xcca8 => Tls12(RsaChaCha20Poly1305),
    _ => Unlisted(n),
  }
}
```

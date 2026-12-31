# TLS signature schemes

This module names the signature schemes of TLS 1.2 and TLS 1.3.

## Model

A signature scheme joins the algorithm of a key and a hash. The two peers agree on one scheme, and a CertificateVerify or a ServerKeyExchange names it.

## Contracts

`Unlisted` holds a code that the module does not name, so each code from a peer keeps its number. No key makes such a signature.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum SignatureScheme>>

<<4 pub function (s: SignatureScheme) code(): i32>>

<<5 pub function from_code(n: i32): SignatureScheme>>

<<6 pub function (s: SignatureScheme) name(): string>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module names the signature schemes of TLS 1.2 and TLS 1.3.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
```

### `3 pub enum SignatureScheme`

```fern
<<3 pub enum SignatureScheme>>=
// The signature schemes of RFC 8446, section 4.2.3. In TLS 1.2 an ECDSA scheme
// names only the hash. `Unlisted` holds a code that has no name here.
@derive(cmp.Eq)
pub enum SignatureScheme {
  RsaPkcs1Sha256,
  RsaPkcs1Sha384,
  RsaPkcs1Sha512,
  EcdsaSha256,
  EcdsaSha384,
  EcdsaSha512,
  RsaPssSha256,
  RsaPssSha384,
  RsaPssSha512,
  Ed25519,
  Unlisted(i32),
}
```

### `4 pub function (s: SignatureScheme) code(): i32`

```fern
<<4 pub function (s: SignatureScheme) code(): i32>>=
// A table with one row for each scheme.
// fern-lint: allow cyclomatic-complexity
pub function (s: SignatureScheme) code(): i32 {
  match s {
    RsaPkcs1Sha256 => 0x0401,
    RsaPkcs1Sha384 => 0x0501,
    RsaPkcs1Sha512 => 0x0601,
    EcdsaSha256 => 0x0403,
    EcdsaSha384 => 0x0503,
    EcdsaSha512 => 0x0603,
    RsaPssSha256 => 0x0804,
    RsaPssSha384 => 0x0805,
    RsaPssSha512 => 0x0806,
    Ed25519 => 0x0807,
    Unlisted(n) => n,
  }
}
```

### `5 pub function from_code(n: i32): SignatureScheme`

```fern
<<5 pub function from_code(n: i32): SignatureScheme>>=
// A table with one row for each scheme.
// fern-lint: allow cyclomatic-complexity
pub function from_code(n: i32): SignatureScheme {
  match n {
    0x0401 => RsaPkcs1Sha256,
    0x0501 => RsaPkcs1Sha384,
    0x0601 => RsaPkcs1Sha512,
    0x0403 => EcdsaSha256,
    0x0503 => EcdsaSha384,
    0x0603 => EcdsaSha512,
    0x0804 => RsaPssSha256,
    0x0805 => RsaPssSha384,
    0x0806 => RsaPssSha512,
    0x0807 => Ed25519,
    _ => Unlisted(n),
  }
}
```

### `6 pub function (s: SignatureScheme) name(): string`

```fern
<<6 pub function (s: SignatureScheme) name(): string>>=
// The name of RFC 8446, or the number of a scheme that is not listed.
// A table with one row for each scheme.
// fern-lint: allow cyclomatic-complexity
pub function (s: SignatureScheme) name(): string {
  match s {
    RsaPkcs1Sha256 => "rsa_pkcs1_sha256",
    RsaPkcs1Sha384 => "rsa_pkcs1_sha384",
    RsaPkcs1Sha512 => "rsa_pkcs1_sha512",
    EcdsaSha256 => "ecdsa_secp256r1_sha256",
    EcdsaSha384 => "ecdsa_secp384r1_sha384",
    EcdsaSha512 => "ecdsa_secp521r1_sha512",
    RsaPssSha256 => "rsa_pss_rsae_sha256",
    RsaPssSha384 => "rsa_pss_rsae_sha384",
    RsaPssSha512 => "rsa_pss_rsae_sha512",
    Ed25519 => "ed25519",
    Unlisted(n) => n.to_string(),
  }
}
```

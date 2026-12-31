# TLS alerts

This module names the alerts of TLS 1.2 and TLS 1.3.

## Model

An alert tells the peer why a connection ends. `Alert` has a variant for each alert of RFC 5246 and RFC 8446 that these versions use.

## Contracts

`Unlisted` holds a code that the module does not name, so each code from a peer keeps its number.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Alert>>

<<4 pub function (a: Alert) code(): i32>>

<<5 pub function from_code(n: i32): Alert>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module names the alerts of TLS 1.2 and TLS 1.3.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
```

### `3 pub enum Alert`

```fern
<<3 pub enum Alert>>=
@derive(cmp.Eq)
pub enum Alert {
  CloseNotify,
  UnexpectedMessage,
  BadRecordMac,
  RecordOverflow,
  HandshakeFailure,
  BadCertificate,
  UnsupportedCertificate,
  CertificateRevoked,
  CertificateExpired,
  CertificateUnknown,
  IllegalParameter,
  UnknownCa,
  AccessDenied,
  DecodeError,
  DecryptError,
  ProtocolVersion,
  InsufficientSecurity,
  InternalError,
  InappropriateFallback,
  UserCanceled,
  NoRenegotiation,
  MissingExtension,
  UnsupportedExtension,
  UnrecognizedName,
  BadCertificateStatusResponse,
  UnknownPskIdentity,
  CertificateRequired,
  NoApplicationProtocol,
  Unlisted(i32),
}
```

### `4 pub function (a: Alert) code(): i32`

```fern
<<4 pub function (a: Alert) code(): i32>>=
/// The number of the alert in a record.
// A table with one row for each alert.
// fern-lint: allow cyclomatic-complexity
pub function (a: Alert) code(): i32 {
  match a {
    CloseNotify => 0,
    UnexpectedMessage => 10,
    BadRecordMac => 20,
    RecordOverflow => 22,
    HandshakeFailure => 40,
    BadCertificate => 42,
    UnsupportedCertificate => 43,
    CertificateRevoked => 44,
    CertificateExpired => 45,
    CertificateUnknown => 46,
    IllegalParameter => 47,
    UnknownCa => 48,
    AccessDenied => 49,
    DecodeError => 50,
    DecryptError => 51,
    ProtocolVersion => 70,
    InsufficientSecurity => 71,
    InternalError => 80,
    InappropriateFallback => 86,
    UserCanceled => 90,
    NoRenegotiation => 100,
    MissingExtension => 109,
    UnsupportedExtension => 110,
    UnrecognizedName => 112,
    BadCertificateStatusResponse => 113,
    UnknownPskIdentity => 115,
    CertificateRequired => 116,
    NoApplicationProtocol => 120,
    Unlisted(n) => n,
  }
}
```

### `5 pub function from_code(n: i32): Alert`

```fern
<<5 pub function from_code(n: i32): Alert>>=
/// The alert that has the number `n` in a record.
// A table with one row for each alert.
// fern-lint: allow cyclomatic-complexity
pub function from_code(n: i32): Alert {
  match n {
    0 => CloseNotify,
    10 => UnexpectedMessage,
    20 => BadRecordMac,
    22 => RecordOverflow,
    40 => HandshakeFailure,
    42 => BadCertificate,
    43 => UnsupportedCertificate,
    44 => CertificateRevoked,
    45 => CertificateExpired,
    46 => CertificateUnknown,
    47 => IllegalParameter,
    48 => UnknownCa,
    49 => AccessDenied,
    50 => DecodeError,
    51 => DecryptError,
    70 => ProtocolVersion,
    71 => InsufficientSecurity,
    80 => InternalError,
    86 => InappropriateFallback,
    90 => UserCanceled,
    100 => NoRenegotiation,
    109 => MissingExtension,
    110 => UnsupportedExtension,
    112 => UnrecognizedName,
    113 => BadCertificateStatusResponse,
    115 => UnknownPskIdentity,
    116 => CertificateRequired,
    120 => NoApplicationProtocol,
    _ => Unlisted(n),
  }
}
```

# TLS records and handshake messages

This module reads and writes TLS records and handshake messages.

## Model

Message helpers encode and decode the fields of TLS records and handshake messages. Constants retain their protocol-assigned wire values.

## Contracts

Message lengths and extension structure require validation. A decoded message is input to the handshake state machine rather than evidence of an authenticated peer.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<dependencies 1>>

<<2 pub enum HandshakeKind>>

<<3 pub function (e: MsgError) to_string(): string>>

<<4 impl error.Error for MsgError>>

<<5 pub function (e: MsgError) message(): string>>

<<6 pub struct Extension>>

<<7 pub function (m: Message) kind(): HandshakeKind>>

<<8 const RETRY_RANDOM: u8[]>>

<<9 pub function retry_random(): u8[]>>

<<10 function __u8(own out: u8[], v: i32): u8[]>>

<<11 pub function encode(m: Message): u8[]>>

<<12 struct VectorSpan>>

<<13 function __decode_error(what: string): MsgError>>

<<14 function __new_session_ticket(b: [u8]): Result[Message, MsgError]>>

<<15 pub struct Raw>>

<<16 pub function decode(r: Raw): Result[Message, MsgError]>>

<<17 pub struct Split>>

<<18 function __limit(kind: HandshakeKind): i32>>

<<19 pub function split(buf: [u8]): Result[Split, MsgError]>>

<<20 pub struct KeyShareEntry>>

<<21 function __entry(own out: u8[], e: KeyShareEntry): u8[]>>

<<22 pub function ext_key_shares(entries: KeyShareEntry[]): Extension>>

<<23 pub struct PskIdentity>>

<<24 pub function ext_pre_shared_key(offer: OfferedPsks): Extension>>

<<25 function __binders(binders: u8[][]): u8[]>>

<<26 pub function binders_length(binders: u8[][]): i32>>
```

### `dependencies 1`

```fern
<<dependencies 1>>=
// This module reads and writes TLS records and handshake messages.
import "std/tls/keyshare";
import "std/tls/sigscheme";
import "std/tls/suites";
import "std/utf8";
import "core/error";
import "core/cmp";
```

### `2 pub enum HandshakeKind`

```fern
<<2 pub enum HandshakeKind>>=
// The handshake messages of TLS 1.2 and TLS 1.3. HelloRequest, ServerKeyExchange, ServerHelloDone, ClientKeyExchange and
// CertificateStatus are TLS 1.2 messages: split and head frame them for the TLS 1.2 client, and decode refuses them.
@derive(cmp.Eq)
pub enum HandshakeKind {
  KindHelloRequest,
  KindClientHello,
  KindServerHello,
  KindNewSessionTicket,
  KindEndOfEarlyData,
  KindEncryptedExtensions,
  KindCertificate,
  KindServerKeyExchange,
  KindCertificateRequest,
  KindServerHelloDone,
  KindCertificateVerify,
  KindClientKeyExchange,
  KindFinished,
  KindCertificateStatus,
  KindKeyUpdate,
}

// A table with one row for each kind.
// fern-lint: allow cyclomatic-complexity
pub function (k: HandshakeKind) code(): i32 {
  match k {
    KindHelloRequest => 0,
    KindClientHello => 1,
    KindServerHello => 2,
    KindNewSessionTicket => 4,
    KindEndOfEarlyData => 5,
    KindEncryptedExtensions => 8,
    KindCertificate => 11,
    KindServerKeyExchange => 12,
    KindCertificateRequest => 13,
    KindServerHelloDone => 14,
    KindCertificateVerify => 15,
    KindClientKeyExchange => 16,
    KindFinished => 20,
    KindCertificateStatus => 22,
    KindKeyUpdate => 24,
  }
}

// The kind that has the code n, or None when no message has it.
// A table with one row for each kind.
// fern-lint: allow cyclomatic-complexity
pub function handshake_kind(n: i32): Option[HandshakeKind] {
  match n {
    0 => Some(KindHelloRequest),
    1 => Some(KindClientHello),
    2 => Some(KindServerHello),
    4 => Some(KindNewSessionTicket),
    5 => Some(KindEndOfEarlyData),
    8 => Some(KindEncryptedExtensions),
    11 => Some(KindCertificate),
    12 => Some(KindServerKeyExchange),
    13 => Some(KindCertificateRequest),
    14 => Some(KindServerHelloDone),
    15 => Some(KindCertificateVerify),
    16 => Some(KindClientKeyExchange),
    20 => Some(KindFinished),
    22 => Some(KindCertificateStatus),
    24 => Some(KindKeyUpdate),
    _ => None,
  }
}

// The kinds of extension that TLS 1.2, TLS 1.3 and QUIC use here. ExtUnlisted holds a code that has no name here.
@derive(cmp.Eq)
pub enum ExtensionKind {
  ExtServerName,
  ExtStatusRequest,
  ExtSupportedGroups,
  ExtEcPointFormats,
  ExtSignatureAlgorithms,
  ExtAlpn,
  ExtExtendedMasterSecret,
  ExtPreSharedKey,
  ExtEarlyData,
  ExtSupportedVersions,
  ExtCookie,
  ExtPskKeyExchangeModes,
  ExtKeyShare,
  ExtQuicTransportParameters,
  ExtRenegotiationInfo,
  ExtUnlisted(i32),
}

// A table with one row for each kind.
// fern-lint: allow cyclomatic-complexity
pub function (k: ExtensionKind) code(): i32 {
  match k {
    ExtServerName => 0,
    ExtStatusRequest => 5,
    ExtSupportedGroups => 10,
    ExtEcPointFormats => 11,
    ExtSignatureAlgorithms => 13,
    ExtAlpn => 16,
    ExtExtendedMasterSecret => 23,
    ExtPreSharedKey => 41,
    ExtEarlyData => 42,
    ExtSupportedVersions => 43,
    ExtCookie => 44,
    ExtPskKeyExchangeModes => 45,
    ExtKeyShare => 51,
    ExtQuicTransportParameters => 57,
    ExtRenegotiationInfo => 0xff01,
    ExtUnlisted(n) => n,
  }
}

// A table with one row for each kind.
// fern-lint: allow cyclomatic-complexity
pub function extension_kind(n: i32): ExtensionKind {
  match n {
    0 => ExtServerName,
    5 => ExtStatusRequest,
    10 => ExtSupportedGroups,
    11 => ExtEcPointFormats,
    13 => ExtSignatureAlgorithms,
    16 => ExtAlpn,
    23 => ExtExtendedMasterSecret,
    41 => ExtPreSharedKey,
    42 => ExtEarlyData,
    43 => ExtSupportedVersions,
    44 => ExtCookie,
    45 => ExtPskKeyExchangeModes,
    51 => ExtKeyShare,
    57 => ExtQuicTransportParameters,
    0xff01 => ExtRenegotiationInfo,
    _ => ExtUnlisted(n),
  }
}

pub const TLS13: i32 = 0x0304;

pub const LEGACY_VERSION: i32 = 0x0303;

pub enum MsgError {
  DecodeError(string),
  IllegalParameter(string),
  ProtocolVersion(i32),
  UnexpectedMessage(i32),
  TooLarge(HandshakeKind, i32),
}
```

### `3 pub function (e: MsgError) to_string(): string`

```fern
<<3 pub function (e: MsgError) to_string(): string>>=
pub function (e: MsgError) to_string(): string {
  e.message()
}
```

### `4 impl error.Error for MsgError`

```fern
<<4 impl error.Error for MsgError>>=
impl error.Error for MsgError {}

impl cmp.Display for MsgError {}
```

### `5 pub function (e: MsgError) message(): string`

```fern
<<5 pub function (e: MsgError) message(): string>>=
pub function (e: MsgError) message(): string {
  match e {
    DecodeError(what) => {
      return "tls message: malformed " + what;
    },
    IllegalParameter(what) => {
      return "tls message: illegal " + what;
    },
    ProtocolVersion(v) => {
      return "tls message: legacy_version " + v.to_string() + " is not TLS 1.2's";
    },
    UnexpectedMessage(t) => {
      return "tls message: unknown handshake message type " + t.to_string();
    },
    TooLarge(t, n) => {
      return "tls message: a type " + t.code().to_string() + " message of " + n.to_string() + " bytes is over the limit";
    }
  }
}
```

### `6 pub struct Extension`

```fern
<<6 pub struct Extension>>=
pub struct Extension { kind: ExtensionKind, data: u8[] }

pub struct ClientHello { random: u8[], session_id: u8[], cipher_suites: suites.Suite[], extensions: Extension[] }

pub struct ServerHello { random: u8[], session_id: u8[], cipher_suite: suites.Suite, extensions: Extension[] }

pub struct NewSessionTicket { lifetime: u32, age_add: u32, nonce: u8[], ticket: u8[], extensions: Extension[] }

pub struct CertificateRequest { context: u8[], extensions: Extension[] }

pub struct CertificateEntry { data: u8[], extensions: Extension[] }

pub struct Certificate { context: u8[], entries: CertificateEntry[] }

pub struct CertificateVerify { scheme: sigscheme.SignatureScheme, signature: u8[] }

pub enum Message {
  ClientHelloMsg(ClientHello),
  ServerHelloMsg(ServerHello),
  NewSessionTicketMsg(NewSessionTicket),
  EndOfEarlyData,
  EncryptedExtensions(Extension[]),
  CertificateRequestMsg(CertificateRequest),
  CertificateMsg(Certificate),
  CertificateVerifyMsg(CertificateVerify),
  Finished(u8[]),
  KeyUpdate(bool),
}
```

### `7 pub function (m: Message) kind(): HandshakeKind`

```fern
<<7 pub function (m: Message) kind(): HandshakeKind>>=
// fern-lint: allow cyclomatic-complexity
pub function (m: Message) kind(): HandshakeKind {
  match m {
    ClientHelloMsg(h) => {
      return KindClientHello;
    },
    ServerHelloMsg(h) => {
      return KindServerHello;
    },
    NewSessionTicketMsg(t) => {
      return KindNewSessionTicket;
    },
    EndOfEarlyData => {
      return KindEndOfEarlyData;
    },
    EncryptedExtensions(e) => {
      return KindEncryptedExtensions;
    },
    CertificateRequestMsg(r) => {
      return KindCertificateRequest;
    },
    CertificateMsg(c) => {
      return KindCertificate;
    },
    CertificateVerifyMsg(v) => {
      return KindCertificateVerify;
    },
    Finished(v) => {
      return KindFinished;
    },
    KeyUpdate(r) => {
      return KindKeyUpdate;
    }
  }
}
```

### `8 const RETRY_RANDOM: u8[]`

```fern
<<8 const RETRY_RANDOM: u8[]>>=
const RETRY_RANDOM: u8[] = [207, 33, 173, 116, 229, 154, 97, 17, 190, 29, 140, 2, 30, 101, 184, 145, 194, 162, 17, 22, 122, 187, 140, 94, 7, 158, 9, 226, 200, 168, 51, 156];
```

### `9 pub function retry_random(): u8[]`

```fern
<<9 pub function retry_random(): u8[]>>=
pub function retry_random(): u8[] {
  RETRY_RANDOM
}

pub function (s: ServerHello) is_retry(): bool {
  if s.random.len() != RETRY_RANDOM.len() {
    return false;
  }
  for i in 0..RETRY_RANDOM.len() {
    if s.random[i] != RETRY_RANDOM[i] {
      return false;
    }
  }
  true
}
```

### `10 function __u8(own out: u8[], v: i32): u8[]`

```fern
<<10 function __u8(own out: u8[], v: i32): u8[]>>=
function __u8(own out: u8[], v: i32): u8[] {
  out.append((v & 255) as u8)
}

function __u16(own out: u8[], v: i32): u8[] {
  out.append((v >> 8 & 255) as u8).append((v & 255) as u8)
}

function __u24(own out: u8[], v: i32): u8[] {
  out.append((v >> 16 & 255) as u8).append((v >> 8 & 255) as u8).append((v & 255) as u8)
}

function __u32(own out: u8[], v: u32): u8[] {
  out.append((v >> 24 & 255) as u8).append((v >> 16 & 255) as u8).append((v >> 8 & 255) as u8).append((v & 255) as u8)
}

function __bytes(own out: u8[], b: [u8]): u8[] {
  let i = 0;
  while i < b.len() {
    out = out.append(b[i]);
    i += 1;
  }
  out
}

function __vec8(own out: u8[], b: [u8]): u8[] {
  __bytes(__u8(out, b.len()), b)
}

function __vec16(own out: u8[], b: [u8]): u8[] {
  __bytes(__u16(out, b.len()), b)
}

function __vec24(own out: u8[], b: [u8]): u8[] {
  __bytes(__u24(out, b.len()), b)
}

function __u16s(v: i32[]): u8[] {
  let out: u8[] = [];
  let i = 0;
  while i < v.len() {
    out = __u16(out, v[i]);
    i += 1;
  }
  out
}

function __ext_list(exts: Extension[]): u8[] {
  let out: u8[] = [];
  let i = 0;
  while i < exts.len() {
    out = __vec16(__u16(out, exts[i].kind.code()), exts[i].data);
    i += 1;
  }
  out
}

function __client_hello_body(h: ClientHello): u8[] {
  let out = __bytes(__u16([], LEGACY_VERSION), h.random);
  out = __vec16(__vec8(out, h.session_id), __u16s(h.cipher_suites.map((c: suites.Suite): i32 => c.code())));
  __vec16(__vec8(out, [0 as u8]), __ext_list(h.extensions))
}

function __server_hello_body(h: ServerHello): u8[] {
  let out = __vec8(__bytes(__u16([], LEGACY_VERSION), h.random), h.session_id);
  __vec16(__u8(__u16(out, h.cipher_suite.code()), 0), __ext_list(h.extensions))
}

function __certificate_body(c: Certificate): u8[] {
  let list: u8[] = [];
  let i = 0;
  while i < c.entries.len() {
    list = __vec16(__vec24(list, c.entries[i].data), __ext_list(c.entries[i].extensions));
    i += 1;
  }
  __vec24(__vec8([], c.context), list)
}

// fern-lint: allow cyclomatic-complexity
function __body(m: Message): u8[] {
  match m {
    ClientHelloMsg(h) => {
      return __client_hello_body(h);
    },
    ServerHelloMsg(h) => {
      return __server_hello_body(h);
    },
    NewSessionTicketMsg(t) => {
      return __vec16(__vec16(__vec8(__u32(__u32([], t.lifetime), t.age_add), t.nonce), t.ticket), __ext_list(t.extensions));
    },
    EndOfEarlyData => {
      return [];
    },
    EncryptedExtensions(e) => {
      return __vec16([], __ext_list(e));
    },
    CertificateRequestMsg(r) => {
      return __vec16(__vec8([], r.context), __ext_list(r.extensions));
    },
    CertificateMsg(c) => {
      return __certificate_body(c);
    },
    CertificateVerifyMsg(v) => {
      return __vec16(__u16([], v.scheme.code()), v.signature);
    },
    Finished(v) => {
      return __bytes([], v);
    },
    KeyUpdate(r) => {
      if r {
        return [1 as u8];
      }
      return [0 as u8];
    }
  }
}
```

### `11 pub function encode(m: Message): u8[]`

```fern
<<11 pub function encode(m: Message): u8[]>>=
pub function encode(m: Message): u8[] {
  let body = __body(m);
  __bytes(__u24(__u8([], m.kind().code()), body.len()), body)
}
```

### `12 struct VectorSpan`

```fern
<<12 struct VectorSpan>>=
struct VectorSpan { from: i32, to: i32 }
```

### `13 function __decode_error(what: string): MsgError`

```fern
<<13 function __decode_error(what: string): MsgError>>=
function __decode_error(what: string): MsgError {
  DecodeError(what)
}

function __need(b: [u8], at: i32, n: i32, what: string): Result[i32, MsgError] {
  if at + n > b.len() {
    return Err(__decode_error(what));
  }
  Ok(at + n)
}

function __get16(b: [u8], at: i32): i32 {
  b[at] as i32 << 8 | b[at + 1] as i32
}

function __get24(b: [u8], at: i32): i32 {
  b[at] as i32 << 16 | b[at + 1] as i32 << 8 | b[at + 2] as i32
}

function __get32(b: [u8], at: i32): u32 {
  b[at] as u32 << 24 | b[at + 1] as u32 << 16 | b[at + 2] as u32 << 8 | b[at + 3] as u32
}

function __vec(b: [u8], at: i32, n: i32, min: i32, max: i32, what: string): Result[VectorSpan, MsgError] {
  let from = __need(b, at, n, what)?;
  let len = b[at] as i32;
  if n == 2 {
    len = __get16(b, at);
  }
  if n == 3 {
    len = __get24(b, at);
  }
  if len < min || len > max {
    return Err(__decode_error(what));
  }
  let to = __need(b, from, len, what)?;
  Ok(VectorSpan { from: from, to: to })
}

function __whole(b: [u8], n: i32, min: i32, max: i32, what: string): Result[VectorSpan, MsgError] {
  let s = __vec(b, 0, n, min, max, what)?;
  if s.to != b.len() {
    return Err(__decode_error(what));
  }
  Ok(s)
}

function __copy(b: [u8], from: i32, to: i32): u8[] {
  let out = __alloc_u8(to - from);
  let i = from;
  while i < to {
    out = out.with(i - from, b[i]);
    i += 1;
  }
  out
}

function __read_u16s(b: [u8], what: string): Result[i32[], MsgError] {
  if b.len() % 2 != 0 {
    return Err(__decode_error(what));
  }
  let out: i32[] = [];
  let at = 0;
  while at < b.len() {
    out = out.append(__get16(b, at));
    at += 2;
  }
  Ok(out)
}

function __read_exts(b: [u8]): Result[Extension[], MsgError] {
  let out: Extension[] = [];
  let at = 0;
  while at < b.len() {
    __need(b, at, 2, "extension")?;
    let kind = extension_kind(__get16(b, at));
    let s = __vec(b, at + 2, 2, 0, 65535, "extension")?;
    let i = 0;
    while i < out.len() {
      if out[i].kind == kind {
        return Err(IllegalParameter("repeated extension " + kind.code().to_string()));
      }
      i += 1;
    }
    out = out.append(Extension { kind: kind, data: __copy(b, s.from, s.to) });
    at = s.to;
  }
  Ok(out)
}

function __hello_head(b: [u8], what: string): Result[VectorSpan, MsgError] {
  __need(b, 0, 34, what)?;
  let v = __get16(b, 0);
  if v != LEGACY_VERSION {
    return Err(ProtocolVersion(v));
  }
  __vec(b, 34, 1, 0, 32, "legacy_session_id")
}

function __client_hello(b: [u8]): Result[Message, MsgError] {
  let sid = __hello_head(b, "ClientHello")?;
  let offered = __vec(b, sid.to, 2, 2, 65534, "cipher_suites")?;
  let comp = __vec(b, offered.to, 1, 1, 255, "legacy_compression_methods")?;
  if comp.to - comp.from != 1 || b[comp.from] != 0 {
    return Err(IllegalParameter("legacy_compression_methods"));
  }
  let ext = __vec(b, comp.to, 2, 8, 65535, "ClientHello extensions")?;
  if ext.to != b.len() {
    return Err(__decode_error("ClientHello"));
  }
  Ok(ClientHelloMsg(ClientHello { random: __copy(b, 2, 34), session_id: __copy(b, sid.from, sid.to), cipher_suites: __read_u16s(b[offered.from:offered.to], "cipher_suites")?.map(suites.from_code), extensions: __read_exts(b[ext.from:ext.to])? }))
}

function __server_hello(b: [u8]): Result[Message, MsgError] {
  let sid = __hello_head(b, "ServerHello")?;
  __need(b, sid.to, 3, "ServerHello")?;
  if b[sid.to + 2] != 0 {
    return Err(IllegalParameter("legacy_compression_method"));
  }
  let suite = suites.from_code(__get16(b, sid.to));
  // A TLS 1.2 ServerHello may leave out its extensions (RFC 5246 §7.4.1.3).
  if sid.to + 3 == b.len() {
    return Ok(ServerHelloMsg(ServerHello { random: __copy(b, 2, 34), session_id: __copy(b, sid.from, sid.to), cipher_suite: suite, extensions: [] }));
  }
  let ext = __vec(b, sid.to + 3, 2, 0, 65535, "ServerHello extensions")?;
  if ext.to != b.len() {
    return Err(__decode_error("ServerHello"));
  }
  Ok(ServerHelloMsg(ServerHello { random: __copy(b, 2, 34), session_id: __copy(b, sid.from, sid.to), cipher_suite: suite, extensions: __read_exts(b[ext.from:ext.to])? }))
}
```

### `14 function __new_session_ticket(b: [u8]): Result[Message, MsgError]`

```fern
<<14 function __new_session_ticket(b: [u8]): Result[Message, MsgError]>>=
function __new_session_ticket(b: [u8]): Result[Message, MsgError] {
  __need(b, 0, 8, "NewSessionTicket")?;
  let nonce = __vec(b, 8, 1, 0, 255, "ticket_nonce")?;
  let ticket = __vec(b, nonce.to, 2, 1, 65535, "ticket")?;
  let ext = __vec(b, ticket.to, 2, 0, 65534, "NewSessionTicket extensions")?;
  if ext.to != b.len() {
    return Err(__decode_error("NewSessionTicket"));
  }
  Ok(NewSessionTicketMsg(NewSessionTicket { lifetime: __get32(b, 0), age_add: __get32(b, 4), nonce: __copy(b, nonce.from, nonce.to), ticket: __copy(b, ticket.from, ticket.to), extensions: __read_exts(b[ext.from:ext.to])? }))
}

function __certificate_request(b: [u8]): Result[Message, MsgError] {
  let ctx = __vec(b, 0, 1, 0, 255, "certificate_request_context")?;
  let ext = __vec(b, ctx.to, 2, 2, 65535, "CertificateRequest extensions")?;
  if ext.to != b.len() {
    return Err(__decode_error("CertificateRequest"));
  }
  Ok(CertificateRequestMsg(CertificateRequest { context: __copy(b, ctx.from, ctx.to), extensions: __read_exts(b[ext.from:ext.to])? }))
}

function __certificate(b: [u8]): Result[Message, MsgError] {
  let ctx = __vec(b, 0, 1, 0, 255, "certificate_request_context")?;
  let list = __vec(b, ctx.to, 3, 0, 16777215, "certificate_list")?;
  if list.to != b.len() {
    return Err(__decode_error("Certificate"));
  }
  let entries: CertificateEntry[] = [];
  let at = list.from;
  while at < list.to {
    let l = b[0:list.to];
    let data = __vec(l, at, 3, 1, 16777215, "cert_data")?;
    let ext = __vec(l, data.to, 2, 0, 65535, "CertificateEntry extensions")?;
    entries = entries.append(CertificateEntry { data: __copy(b, data.from, data.to), extensions: __read_exts(b[ext.from:ext.to])? });
    at = ext.to;
  }
  Ok(CertificateMsg(Certificate { context: __copy(b, ctx.from, ctx.to), entries: entries }))
}

function __certificate_verify(b: [u8]): Result[Message, MsgError] {
  __need(b, 0, 2, "CertificateVerify")?;
  let sig = __vec(b, 2, 2, 0, 65535, "signature")?;
  if sig.to != b.len() {
    return Err(__decode_error("CertificateVerify"));
  }
  Ok(CertificateVerifyMsg(CertificateVerify { scheme: sigscheme.from_code(__get16(b, 0)), signature: __copy(b, sig.from, sig.to) }))
}

function __key_update(b: [u8]): Result[Message, MsgError] {
  if b.len() != 1 {
    return Err(__decode_error("KeyUpdate"));
  }
  if b[0] > 1 {
    return Err(IllegalParameter("request_update"));
  }
  Ok(KeyUpdate(b[0] == 1))
}
```

### `15 pub struct Raw`

```fern
<<15 pub struct Raw>>=
pub struct Raw { kind: HandshakeKind, bytes: u8[] }
```

### `16 pub function decode(r: Raw): Result[Message, MsgError]`

```fern
<<16 pub function decode(r: Raw): Result[Message, MsgError]>>=
// fern-lint: allow cyclomatic-complexity
pub function decode(r: Raw): Result[Message, MsgError] {
  let b = r.bytes[4:r.bytes.len()];
  match r.kind {
    KindClientHello => __client_hello(b),
    KindServerHello => __server_hello(b),
    KindNewSessionTicket => __new_session_ticket(b),
    KindEndOfEarlyData => if b.len() == 0 { Ok(EndOfEarlyData) } else { Err(__decode_error("EndOfEarlyData")) },
    KindEncryptedExtensions => __encrypted_extensions(b),
    KindCertificateRequest => __certificate_request(b),
    KindCertificate => __certificate(b),
    KindCertificateVerify => __certificate_verify(b),
    KindFinished => Ok(Finished(__copy(b, 0, b.len()))),
    KindKeyUpdate => __key_update(b),
    KindHelloRequest | KindServerKeyExchange | KindServerHelloDone | KindClientKeyExchange | KindCertificateStatus => Err(UnexpectedMessage(r.kind.code())),
  }
}

function __encrypted_extensions(b: [u8]): Result[Message, MsgError] {
  let ext = __whole(b, 2, 0, 65535, "EncryptedExtensions")?;
  Ok(EncryptedExtensions(__read_exts(b[ext.from:ext.to])?))
}
```

### `17 pub struct Split`

```fern
<<17 pub struct Split>>=
pub struct Split { messages: Raw[], rest: u8[] }
```

### `18 function __limit(kind: HandshakeKind): i32`

```fern
<<18 function __limit(kind: HandshakeKind): i32>>=
function __limit(kind: HandshakeKind): i32 {
  if kind == KindCertificate {
    return 262144;
  }
  65536
}
```

### `19 pub function split(buf: [u8]): Result[Split, MsgError]`

```fern
<<19 pub function split(buf: [u8]): Result[Split, MsgError]>>=
pub function split(buf: [u8]): Result[Split, MsgError] {
  let out: Raw[] = [];
  let at = 0;
  while at + 4 <= buf.len() {
    let Some(f) = __framed(buf, at)? else {
      break;
    };
    out = out.append(__raw(buf, at, f));
    at += f.size;
  }
  Ok(Split { messages: out, rest: __copy(buf, at, buf.len()) })
}

// The first whole message in buf, with every whole header checked as split checks it.
pub function head(buf: [u8]): Result[Option[Raw], MsgError] {
  let first: Option[Raw] = None;
  let at = 0;
  while at + 4 <= buf.len() {
    let Some(f) = __framed(buf, at)? else {
      break;
    };
    if at == 0 {
      first = Some(__raw(buf, 0, f));
    }
    at += f.size;
  }
  Ok(first)
}

struct Frame { kind: HandshakeKind, size: i32 }

function __raw(buf: [u8], at: i32, f: Frame): Raw {
  Raw { kind: f.kind, bytes: __copy(buf, at, at + f.size) }
}

// The header at `at`, or None when buf ends before its message does.
function __framed(buf: [u8], at: i32): Result[Option[Frame], MsgError] {
  let code = buf[at] as i32;
  let Some(kind) = handshake_kind(code) else {
    return Err(UnexpectedMessage(code));
  };
  let len = __get24(buf, at + 1);
  if len > __limit(kind) {
    return Err(TooLarge(kind, len));
  }
  if at + 4 + len > buf.len() {
    return Ok(None);
  }
  Ok(Some(Frame { kind: kind, size: 4 + len }))
}

pub function find(exts: Extension[], kind: ExtensionKind): Option[u8[]] {
  let i = 0;
  while i < exts.len() {
    if exts[i].kind == kind {
      return Some(exts[i].data);
    }
    i += 1;
  }
  None
}

pub function ext_server_name(host: string): Extension {
  let entry = __vec16(__u8([], 0), host.bytes());
  Extension { kind: ExtServerName, data: __vec16([], entry) }
}

pub function server_name(d: [u8]): Result[string, MsgError] {
  let list = __whole(d, 2, 1, 65535, "server_name")?;
  let at = list.from;
  while at < list.to {
    __need(d, at, 1, "server_name")?;
    let name = __vec(d, at + 1, 2, 1, 65535, "server_name")?;
    if d[at] == 0 {
      match utf8.from_bytes(__copy(d, name.from, name.to)) {
        Ok(s) => {
          return Ok(s);
        },
        Err(_) => {
          return Err(__decode_error("server_name"));
        }
      }
    }
    at = name.to;
  }
  Err(__decode_error("server_name"))
}

pub function ext_supported_versions(versions: i32[]): Extension {
  Extension { kind: ExtSupportedVersions, data: __vec8([], __u16s(versions)) }
}

pub function supported_versions(d: [u8]): Result[i32[], MsgError] {
  let s = __whole(d, 1, 2, 254, "supported_versions")?;
  __read_u16s(d[s.from:s.to], "supported_versions")
}

pub function ext_selected_version(v: i32): Extension {
  Extension { kind: ExtSupportedVersions, data: __u16([], v) }
}

pub function selected_version(d: [u8]): Result[i32, MsgError] {
  if d.len() != 2 {
    return Err(__decode_error("supported_versions"));
  }
  Ok(__get16(d, 0))
}

pub function ext_supported_groups(groups: keyshare.NamedGroup[]): Extension {
  Extension { kind: ExtSupportedGroups, data: __vec16([], __u16s(groups.map((g: keyshare.NamedGroup): i32 => g.code()))) }
}

pub function supported_groups(d: [u8]): Result[keyshare.NamedGroup[], MsgError] {
  let s = __whole(d, 2, 2, 65535, "supported_groups")?;
  Ok(__read_u16s(d[s.from:s.to], "supported_groups")?.map(keyshare.named_group))
}

pub function ext_signature_algorithms(schemes: sigscheme.SignatureScheme[]): Extension {
  Extension { kind: ExtSignatureAlgorithms, data: __vec16([], __u16s(schemes.map((s: sigscheme.SignatureScheme): i32 => s.code()))) }
}

pub function signature_algorithms(d: [u8]): Result[sigscheme.SignatureScheme[], MsgError] {
  let s = __whole(d, 2, 2, 65534, "signature_algorithms")?;
  Ok(__read_u16s(d[s.from:s.to], "signature_algorithms")?.map(sigscheme.from_code))
}
```

### `20 pub struct KeyShareEntry`

```fern
<<20 pub struct KeyShareEntry>>=
pub struct KeyShareEntry { group: keyshare.NamedGroup, key: u8[] }
```

### `21 function __entry(own out: u8[], e: KeyShareEntry): u8[]`

```fern
<<21 function __entry(own out: u8[], e: KeyShareEntry): u8[]>>=
function __entry(own out: u8[], e: KeyShareEntry): u8[] {
  __vec16(__u16(out, e.group.code()), e.key)
}
```

### `22 pub function ext_key_shares(entries: KeyShareEntry[]): Extension`

```fern
<<22 pub function ext_key_shares(entries: KeyShareEntry[]): Extension>>=
pub function ext_key_shares(entries: KeyShareEntry[]): Extension {
  let list: u8[] = [];
  let i = 0;
  while i < entries.len() {
    list = __entry(list, entries[i]);
    i += 1;
  }
  Extension { kind: ExtKeyShare, data: __vec16([], list) }
}

pub function key_shares(d: [u8]): Result[KeyShareEntry[], MsgError] {
  let list = __whole(d, 2, 0, 65535, "key_share")?;
  let out: KeyShareEntry[] = [];
  let at = list.from;
  while at < list.to {
    __need(d, at, 2, "key_share")?;
    let group = keyshare.named_group(__get16(d, at));
    let key = __vec(d, at + 2, 2, 1, 65535, "key_share")?;
    let i = 0;
    while i < out.len() {
      if out[i].group == group {
        return Err(IllegalParameter("repeated key share " + group.code().to_string()));
      }
      i += 1;
    }
    out = out.append(KeyShareEntry { group: group, key: __copy(d, key.from, key.to) });
    at = key.to;
  }
  Ok(out)
}

pub function ext_key_share(e: KeyShareEntry): Extension {
  Extension { kind: ExtKeyShare, data: __entry([], e) }
}

pub function key_share(d: [u8]): Result[KeyShareEntry, MsgError] {
  __need(d, 0, 2, "key_share")?;
  let key = __vec(d, 2, 2, 1, 65535, "key_share")?;
  if key.to != d.len() {
    return Err(__decode_error("key_share"));
  }
  Ok(KeyShareEntry { group: keyshare.named_group(__get16(d, 0)), key: __copy(d, key.from, key.to) })
}

pub function ext_retry_group(group: keyshare.Group): Extension {
  Extension { kind: ExtKeyShare, data: __u16([], group.code()) }
}

pub function retry_group(d: [u8]): Result[keyshare.NamedGroup, MsgError] {
  if d.len() != 2 {
    return Err(__decode_error("key_share"));
  }
  Ok(keyshare.named_group(__get16(d, 0)))
}

pub function ext_alpn(protocols: string[]): Extension {
  let list: u8[] = [];
  let i = 0;
  while i < protocols.len() {
    list = __vec8(list, protocols[i].bytes());
    i += 1;
  }
  Extension { kind: ExtAlpn, data: __vec16([], list) }
}

pub function alpn(d: [u8]): Result[string[], MsgError] {
  let list = __whole(d, 2, 2, 65535, "application_layer_protocol_negotiation")?;
  let out: string[] = [];
  let at = list.from;
  while at < list.to {
    let name = __vec(d, at, 1, 1, 255, "application_layer_protocol_negotiation")?;
    match utf8.from_bytes(__copy(d, name.from, name.to)) {
      Ok(s) => {
        out = out.append(s);
      },
      Err(_) => {
        return Err(__decode_error("application_layer_protocol_negotiation"));
      }
    }
    at = name.to;
  }
  Ok(out)
}
```

### `23 pub struct PskIdentity`

```fern
<<23 pub struct PskIdentity>>=
pub struct PskIdentity { identity: u8[], obfuscated_age: u32 }

pub struct OfferedPsks { identities: PskIdentity[], binders: u8[][] }
```

### `24 pub function ext_pre_shared_key(offer: OfferedPsks): Extension`

```fern
<<24 pub function ext_pre_shared_key(offer: OfferedPsks): Extension>>=
pub function ext_pre_shared_key(offer: OfferedPsks): Extension {
  let ids: u8[] = [];
  let i = 0;
  while i < offer.identities.len() {
    ids = __u32(__vec16(ids, offer.identities[i].identity), offer.identities[i].obfuscated_age);
    i += 1;
  }
  Extension { kind: ExtPreSharedKey, data: __vec16(__vec16([], ids), __binders(offer.binders)) }
}
```

### `25 function __binders(binders: u8[][]): u8[]`

```fern
<<25 function __binders(binders: u8[][]): u8[]>>=
function __binders(binders: u8[][]): u8[] {
  let out: u8[] = [];
  let i = 0;
  while i < binders.len() {
    out = __vec8(out, binders[i]);
    i += 1;
  }
  out
}
```

### `26 pub function binders_length(binders: u8[][]): i32`

```fern
<<26 pub function binders_length(binders: u8[][]): i32>>=
pub function binders_length(binders: u8[][]): i32 {
  2 + __binders(binders).len()
}

// Parse only the contents of the identities vector (RFC 8446 section 4.2.11).
function __psk_identities(data: [u8]): Result[PskIdentity[], MsgError] {
  let identities: PskIdentity[] = [];
  let at = 0;
  while at < data.len() {
    let id = __vec(data, at, 2, 1, 65535, "psk_identity")?;
    at = __need(data, id.to, 4, "obfuscated_ticket_age")?;
    identities = identities.append(PskIdentity { identity: __copy(data, id.from, id.to), obfuscated_age: __get32(data, id.to) });
  }
  Ok(identities)
}

pub function pre_shared_key(d: [u8]): Result[OfferedPsks, MsgError] {
  let ids = __vec(d, 0, 2, 7, 65535, "pre_shared_key identities")?;
  let binders = __vec(d, ids.to, 2, 33, 65535, "pre_shared_key binders")?;
  if binders.to != d.len() {
    return Err(__decode_error("pre_shared_key"));
  }
  let identities = __psk_identities(d[ids.from:ids.to])?;
  let out = OfferedPsks { identities: identities, binders: [] };
  let at = binders.from;
  while at < binders.to {
    let b = __vec(d, at, 1, 32, 255, "psk_binder")?;
    out = OfferedPsks { ...out, binders: out.binders.append(__copy(d, b.from, b.to)) };
    at = b.to;
  }
  if out.identities.len() != out.binders.len() {
    return Err(IllegalParameter("pre_shared_key binders"));
  }
  Ok(out)
}

pub function ext_selected_psk(index: i32): Extension {
  Extension { kind: ExtPreSharedKey, data: __u16([], index) }
}

pub function selected_psk(d: [u8]): Result[i32, MsgError] {
  if d.len() != 2 {
    return Err(__decode_error("pre_shared_key"));
  }
  Ok(__get16(d, 0))
}

// ext_early_data is the empty early_data extension of a ClientHello or
// EncryptedExtensions (RFC 8446 section 4.2.10).
pub function ext_early_data(): Extension {
  Extension { kind: ExtEarlyData, data: [] }
}

// ext_early_data_max is the early_data extension of a NewSessionTicket: the
// most early data the ticket allows. QUIC requires 0xffffffff (RFC 9001
// section 4.6.1).
pub function ext_early_data_max(max: u32): Extension {
  Extension { kind: ExtEarlyData, data: __u32([], max) }
}

pub function early_data_max(d: [u8]): Result[u32, MsgError] {
  if d.len() != 4 {
    return Err(__decode_error("early_data"));
  }
  Ok(__get32(d, 0))
}

// ext_status_request asks for an OCSP response with no responder IDs and no
// request extensions (RFC 6066 section 8).
pub function ext_status_request(): Extension {
  Extension { kind: ExtStatusRequest, data: [1u8, 0u8, 0u8, 0u8, 0u8] }
}

// asks_ocsp reads whether the status_request of a ClientHello asks for OCSP.
pub function asks_ocsp(d: [u8]): bool {
  d.len() >= 1 && d[0] == 1u8
}

// ext_certificate_status is a status_request of a TLS 1.3 CertificateEntry:
// a CertificateStatus that holds a DER OCSP response.
pub function ext_certificate_status(response: [u8]): Extension {
  Extension { kind: ExtStatusRequest, data: certificate_status(response) }
}

// certificate_status is the body of a CertificateStatus (RFC 6066 section 8).
pub function certificate_status(response: [u8]): u8[] {
  __vec24(__u8([], 1), response)
}

// ocsp_response reads the DER OCSP response of the body of a CertificateStatus.
pub function ocsp_response(d: [u8]): Result[u8[], MsgError] {
  if d.len() < 1 || d[0] != 1u8 {
    return Err(__decode_error("CertificateStatus"));
  }
  let r = __vec(d, 1, 3, 1, 16777215, "CertificateStatus")?;
  if r.to != d.len() {
    return Err(__decode_error("CertificateStatus"));
  }
  Ok(__copy(d, r.from, r.to))
}

pub function ext_psk_modes(modes: i32[]): Extension {
  let list: u8[] = [];
  let i = 0;
  while i < modes.len() {
    list = __u8(list, modes[i]);
    i += 1;
  }
  Extension { kind: ExtPskKeyExchangeModes, data: __vec8([], list) }
}

pub function psk_modes(d: [u8]): Result[i32[], MsgError] {
  let s = __whole(d, 1, 1, 255, "psk_key_exchange_modes")?;
  let out: i32[] = [];
  let i = s.from;
  while i < s.to {
    out = out.append(d[i] as i32);
    i += 1;
  }
  Ok(out)
}
```

An identity must fit entirely in its vector, including its length and ticket age.

```fern test name=tls-psk-identity-vector-boundaries
<<*>>

function main(): i32 {
  let identity = __u32(__vec16([], "ticket".as_bytes()), 123u32);
  for end in 1..identity.len() {
    if let Ok(_) = __psk_identities(identity[0:end]) { return 1; }
  }
  let Ok(ids) = __psk_identities(identity) else { return 2; };
  if (ids.len() != 1 || ids[0].obfuscated_age != 123u32) { return 3; }
  return 0;
}
```

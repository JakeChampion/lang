# TLS handshake state

This module implements TLS 1.3 handshake state without I/O, and the TLS 1.2 client handshake.

## Model

Handshake state coordinates message transcripts, key shares, authentication, and traffic secrets. Crypto flights identify the protocol level for output bytes.

A client whose configuration sets `tls12` also offers TLS 1.2, for a server that does not speak TLS 1.3. The server and QUIC speak only TLS 1.3. A TLS 1.2 connection cannot be saved, offloaded to the kernel or rekeyed.

## Contracts

The state machine performs no I/O. Its caller delivers flights and consumes events. Error values preserve the TLS alert associated with a failed step.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum HandshakeError>>

<<4 pub function (e: HandshakeError) to_string(): string>>

<<5 impl error.Error for HandshakeError>>

<<6 function __record_alert(e: record.RecordError): alert.Alert>>

<<7 pub function (e: HandshakeError) alert(): Option[alert.Alert]>>

<<8 pub enum Event>>

<<9 pub function certificate_verify_content(server: bool, transcript_hash: [u8]): u8[]>>

<<10 function __cat(own a: u8[], b: [u8]): u8[]>>

<<11 struct Conn>>

<<12 function __conn(): Conn>>

<<13 struct Flushed>>

<<14 function __plain_out(c: Conn, version: i32, bytes: u8[]): Wrote>>

<<15 struct Out>>

<<16 function __out(): Out>>

<<17 struct Wrote>>

<<18 function __write(c: Conn, t: record.ContentType, content: [u8]): Result[Wrote, HandshakeError]>>

<<19 struct Absorbed>>

<<20 function __absorb(c: Conn, own r: record.Record, ccs: bool, app: bool, out: Out): Result[Absorbed, H...>>

<<21 struct Next>>

<<22 function __next(c: Conn): Result[Next, HandshakeError]>>

<<23 pub struct KernelKeys>>

<<24 function __offload(c: Conn): Option[Offloaded]>>

<<25 struct Offloaded>>

<<26 pub function rekeyed(suite: keyschedule.CipherSuite, events: Event[]): KernelKeys>>

<<27 function __alert_record(c: Conn, e: HandshakeError): u8[]>>

<<28 pub struct ClientConfig>>

<<29 pub function client_config(server_name: string): ClientConfig>>

<<30 enum ClientState>>

<<31 function __client_step(c: Client, out: Out): ClientStep>>

<<32 pub function client_entropy(config: ClientConfig): i32>>

<<33 function __shares(config: ClientConfig): i32>>

<<34 pub function client_start(config: ClientConfig, entropy: [u8]): Result[ClientStep, HandshakeError]>>

<<35 function __offering(hello: message.ClientHello, resume: Option[Resumption]): Result[message.ClientHello, Ha...>>

<<36 struct ClientRun>>

<<37 function __server_hello(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError]>>

<<38 function __retry_group(c: Client, h: message.ServerHello): Result[i32, HandshakeError]>>

<<39 function __encrypted_extensions(c: Client, exts: message.Extension[]): Result[Client, HandshakeError]>>

<<40 function __client_message(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError]>>

<<40a the TLS 1.2 client>>

<<41 function __client_run(c: Client, wire: [u8], out: Out): Result[ClientStep, HandshakeError]>>

<<42 pub function (c: Client) read(input: [u8]): Result[ClientStep, HandshakeError]>>

<<43 pub struct ClientOffload>>

<<44 pub function (c: Client) offload(): Option[ClientOffload]>>

<<45 function __u32_to(own out: u8[], v: i32): u8[]>>

<<46 pub struct ServerConfig>>

<<47 pub function server_config(chain: u8[][], schemes: sigscheme.SignatureScheme[]): ServerConfig>>

<<48 const VERIFY_SCHEMES: sigscheme.SignatureScheme[]>>

<<49 pub function server_entropy(config: ServerConfig): i32>>

<<50 pub struct Server>>

<<51 function __server_step(s: Server, out: Out): ServerStep>>

<<52 pub function server_new(config: ServerConfig, entropy: [u8]): Result[Server, HandshakeError]>>

<<53 struct ServerRun>>

<<54 function __ext(exts: message.Extension[], kind: message.ExtensionKind, what: string): Result[u8[], HandshakeError]>>

<<55 struct Choice>>

<<56 function __client_shares(h: message.ClientHello): Result[message.KeyShareEntry[], HandshakeError]>>

<<57 function __pick_scheme(s: Server, h: message.ClientHello): Result[sigscheme.SignatureScheme, HandshakeError]>>

<<58 struct Negotiated>>

<<59 function __negotiate(s: Server, h: message.ClientHello): Result[Negotiated, HandshakeError]>>

<<60 function __retry_request(s: Server, raw: message.Raw, h: message.ClientHello, n: Negotiated, out: Out): Res...>>

<<61 function __server_run(s: Server, wire: [u8], out: Out): Result[ServerStep, HandshakeError]>>

<<62 pub function (s: Server) read(input: [u8]): Result[ServerStep, HandshakeError]>>

<<63 pub struct ServerOffload>>

<<64 pub function (s: Server) offload(): Option[ServerOffload]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module implements TLS 1.3 handshake state without I/O, and the TLS 1.2 client handshake.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/array";
import "std/crypto";
import "std/net";
import "std/tls/keyschedule";
import "std/tls/keyshare";
import "std/tls/message";
import "std/tls/alert";
import "std/tls/record";
import "std/tls/sigscheme";
import "std/tls/tls12";
import "std/utf8";
import "std/option";
import "std/result";
import "core/error";
import "core/cmp";
```

### `3 pub enum HandshakeError`

```fern
<<3 pub enum HandshakeError>>=
pub enum HandshakeError {
  Record(record.RecordError),
  Message(message.MsgError),
  KeyShare(keyshare.KeyShareError),
  OutOfOrder(message.HandshakeKind),
  UnexpectedRecord(record.ContentType),
  Level(KeyEpoch),
  Illegal(string),
  MissingExtension(string),
  UnsupportedExtension(message.ExtensionKind),
  NotTls13,
  HandshakeFailure(string),
  NoApplicationProtocol,
  BadCertificate,
  CertificateRevoked,
  BadCertificateStatus,
  CertificateRequired,
  DecryptError,
  PeerAlert(alert.Alert),
  Entropy(i32, i32),
  BadConfig(string),
  Misuse(string),
}
```

### `4 pub function (e: HandshakeError) to_string(): string`

```fern
<<4 pub function (e: HandshakeError) to_string(): string>>=
pub function (e: HandshakeError) to_string(): string {
  e.message()
}
```

### `5 impl error.Error for HandshakeError`

```fern
<<5 impl error.Error for HandshakeError>>=
impl error.Error for HandshakeError {}

impl cmp.Display for HandshakeError {}
```

### `6 function __record_alert(e: record.RecordError): alert.Alert`

```fern
<<6 function __record_alert(e: record.RecordError): alert.Alert>>=
function __record_alert(e: record.RecordError): alert.Alert {
  match e {
    record.RecordOverflow(n) => {
      return alert.RecordOverflow;
    },
    record.BadRecordMac => {
      return alert.BadRecordMac;
    },
    record.SequenceExhausted => {
      return alert.InternalError;
    },
    record.BadKeys(k, iv) => {
      return alert.InternalError;
    },
    _ => {
      return alert.UnexpectedMessage;
    }
  }
}

function __message_alert(e: message.MsgError): alert.Alert {
  match e {
    message.DecodeError(w) => {
      return alert.DecodeError;
    },
    message.IllegalParameter(w) => {
      return alert.IllegalParameter;
    },
    message.ProtocolVersion(v) => {
      return alert.ProtocolVersion;
    },
    _ => {
      return alert.UnexpectedMessage;
    }
  }
}
```

### `7 pub function (e: HandshakeError) alert(): Option[alert.Alert]`

```fern
<<7 pub function (e: HandshakeError) alert(): Option[alert.Alert]>>=
/// The alert that tells the peer of the error, or `None` for an error that sends no alert.
// fern-lint: allow cyclomatic-complexity
pub function (e: HandshakeError) alert(): Option[alert.Alert] {
  match e {
    Record(r) => {
      return Some(__record_alert(r));
    },
    Message(m) => {
      return Some(__message_alert(m));
    },
    KeyShare(k) => {
      return Some(alert.IllegalParameter);
    },
    Level(l) => {
      return Some(alert.UnexpectedMessage);
    },
    OutOfOrder(t) => {
      return Some(alert.UnexpectedMessage);
    },
    UnexpectedRecord(t) => {
      return Some(alert.UnexpectedMessage);
    },
    Illegal(w) => {
      return Some(alert.IllegalParameter);
    },
    MissingExtension(w) => {
      return Some(alert.MissingExtension);
    },
    UnsupportedExtension(k) => {
      return Some(alert.UnsupportedExtension);
    },
    NotTls13 => {
      return Some(alert.ProtocolVersion);
    },
    HandshakeFailure(w) => {
      return Some(alert.HandshakeFailure);
    },
    NoApplicationProtocol => {
      return Some(alert.NoApplicationProtocol);
    },
    BadCertificate => {
      return Some(alert.BadCertificate);
    },
    CertificateRevoked => {
      return Some(alert.CertificateRevoked);
    },
    BadCertificateStatus => {
      return Some(alert.BadCertificateStatusResponse);
    },
    CertificateRequired => {
      return Some(alert.CertificateRequired);
    },
    DecryptError => {
      return Some(alert.DecryptError);
    },
    PeerAlert(d) => {
      return None;
    },
    Entropy(n, want) => {
      return Some(alert.InternalError);
    },
    BadConfig(w) => {
      return Some(alert.InternalError);
    },
    Misuse(w) => {
      return Some(alert.InternalError);
    }
  }
}

// fern-lint: allow cyclomatic-complexity
pub function (e: HandshakeError) message(): string {
  match e {
    Record(r) => {
      return r.message();
    },
    Message(m) => {
      return m.message();
    },
    KeyShare(k) => {
      return k.message();
    },
    Level(l) => {
      return "tls handshake: handshake bytes at the " + l.name() + " encryption level out of turn";
    },
    OutOfOrder(t) => {
      return "tls handshake: unexpected handshake message " + t.code().to_string();
    },
    UnexpectedRecord(t) => {
      return "tls handshake: unexpected record of type " + t.code().to_string();
    },
    Illegal(w) => {
      return "tls handshake: illegal " + w;
    },
    MissingExtension(w) => {
      return "tls handshake: missing " + w;
    },
    UnsupportedExtension(k) => {
      return "tls handshake: extension " + k.code().to_string() + " was not offered";
    },
    NotTls13 => {
      return "tls handshake: the peer does not speak TLS 1.3";
    },
    HandshakeFailure(w) => {
      return "tls handshake: " + w;
    },
    NoApplicationProtocol => {
      return "tls handshake: no application protocol in common";
    },
    BadCertificate => {
      return "tls handshake: the peer's certificate was refused";
    },
    CertificateRevoked => {
      return "tls handshake: the peer's certificate is revoked";
    },
    BadCertificateStatus => {
      return "tls handshake: the peer's OCSP response was refused";
    },
    CertificateRequired => {
      return "tls handshake: a client certificate is required";
    },
    DecryptError => {
      return "tls handshake: the peer's Finished does not verify";
    },
    PeerAlert(d) => {
      return "tls handshake: the peer sent alert " + d.code().to_string();
    },
    Entropy(n, want) => {
      return "tls handshake: " + n.to_string() + " bytes of entropy, want " + want.to_string();
    },
    BadConfig(w) => {
      return "tls handshake: " + w;
    },
    Misuse(w) => {
      return "tls handshake: " + w + " called out of turn";
    }
  }
}
```

### `8 pub enum Event`

```fern
<<8 pub enum Event>>=
pub enum Event {
  VerifyServer(Verification),
  SignNeeded(Signing),
  VerifyClient(Option[Verification]),
  Connected,
  PeerClosed,
  Ticket(message.NewSessionTicket),
  ResumeOffered(Offer),
  Crypto(CryptoFlight),
  Secret(TrafficSecret),
}

// The keys that protect a flight or a record. InitialKeys is the state before
// the first secret: TLS records are then plain text, and QUIC uses its own
// Initial keys.
@derive(cmp.Eq)
pub enum KeyEpoch { InitialKeys, EarlyKeys, HandshakeKeys, ApplicationKeys }

pub function (k: KeyEpoch) name(): string {
  match k {
    InitialKeys => "initial",
    EarlyKeys => "early",
    HandshakeKeys => "handshake",
    ApplicationKeys => "application",
  }
}

pub struct CryptoFlight { level: KeyEpoch, bytes: u8[] }

// A secret of EarlyKeys is a write secret for the client and a read secret
// for the server.
pub struct TrafficSecret { level: KeyEpoch, write: bool, secret: u8[] }

pub struct Offer { identities: message.PskIdentity[], suite: keyschedule.CipherSuite, server_name: string }

// early says the ticket allows early data, and alpn is the protocol of the
// session it resumes.
// `client_chain` is the certificate chain that the client proved in the
// session the ticket came from, empty when it proved none.
pub struct Resumed { index: i32, psk: u8[], early: bool, alpn: string, client_chain: u8[][] }

// The early data of a client: none offered, offered and not yet answered,
// accepted, or rejected.
@derive(cmp.Eq)
pub enum EarlyData { NoEarlyData, EarlyOffered, EarlyAccepted, EarlyRejected }

pub function (e: EarlyData) name(): string {
  match e {
    NoEarlyData => "none",
    EarlyOffered => "offered",
    EarlyAccepted => "accepted",
    EarlyRejected => "rejected",
  }
}

pub struct Resumption { identity: u8[], psk: u8[], suite: keyschedule.CipherSuite, obfuscated_age: u32 }

// tls12 marks the signature of a TLS 1.2 ServerKeyExchange, whose schemes allow RSA-PKCS1 and any ECDSA curve.
// stapled is the DER OCSP response that the server stapled, empty when it stapled none.
pub struct Verification { chain: u8[][], scheme: sigscheme.SignatureScheme, signed: u8[], signature: u8[], tls12: bool, stapled: u8[] }

pub struct Signing { scheme: sigscheme.SignatureScheme, signed: u8[] }
```

### `9 pub function certificate_verify_content(server: bool, transcript_hash: [u8]): u8[]`

```fern
<<9 pub function certificate_verify_content(server: bool, transcript_hash: [u8]): u8[]>>=
pub function certificate_verify_content(server: bool, transcript_hash: [u8]): u8[] {
  let context = "TLS 1.3, client CertificateVerify";
  if server {
    context = "TLS 1.3, server CertificateVerify";
  }
  let out: u8[] = [];
  let i = 0;
  while i < 64 {
    out = out.append(0x20 as u8);
    i += 1;
  }
  out = __cat(out, context.bytes());
  out = out.append(0 as u8);
  __cat(out, transcript_hash)
}
```

### `10 function __cat(own a: u8[], b: [u8]): u8[]`

```fern
<<10 function __cat(own a: u8[], b: [u8]): u8[]>>=
function __cat(own a: u8[], b: [u8]): u8[] {
  if b.len() == 0 {
    return a;
  }
  if a.len() == 0 {
    return __bytes_owned(b);
  }
  a.concat(__bytes_owned(b))
}

function __copy(b: [u8]): u8[] {
  __bytes_owned(b)
}

function __join(a: [u8], b: [u8]): u8[] {
  __cat(__copy(a), b)
}

function __same(a: [u8], b: [u8]): bool {
  if a.len() != b.len() {
    return false;
  }
  let i = 0;
  while i < a.len() {
    if a[i] != b[i] {
      return false;
    }
    i += 1;
  }
  true
}

function __same_hash(a: keyschedule.Hash, b: keyschedule.Hash): bool {
  a.size() == b.size()
}

function __zeros(n: i32): u8[] {
  let out: u8[] = [];
  while out.len() < n {
    out = out.append(0 as u8);
  }
  out
}

function __binder(h: keyschedule.Hash, psk: [u8], before: [u8], truncated: [u8]): u8[] {
  let th = h.digest(__cat(__copy(before), truncated));
  keyschedule.finished_verify_data(h, keyschedule.early_secret(h, psk).binder_key(), th)
}

function __without(exts: message.Extension[], kind: message.ExtensionKind): message.Extension[] {
  let out: message.Extension[] = [];
  for e in exts {
    if e.kind != kind {
      out = out.append(e);
    }
  }
  out
}
```

### `11 struct Conn`

```fern
<<11 struct Conn>>=
struct Conn {
  held: record.Record[],
  inbox: u8[],
  pending: u8[],
  transcript: u8[],
  suite: keyschedule.CipherSuite,
  read: record.Protection,
  write: record.Protection,
  reading: KeyEpoch,
  writing: KeyEpoch,
  read_secret: u8[],
  write_secret: u8[],
  quic: bool,
  kernel: bool,
  crypto: CryptoFlight[],
  secrets: TrafficSecret[],
  tls12: bool,
  next_read: Option[record.Protection],
}
```

### `12 function __conn(): Conn`

```fern
<<12 function __conn(): Conn>>=
function __conn(): Conn {
  let none = record.Protection { suite: keyschedule.Aes128GcmSha256, key: [], iv: [], seq: 0 as u64, gcm: None, chacha: None };
  Conn { held: [], inbox: [], pending: [], transcript: [], suite: keyschedule.Aes128GcmSha256, read: none, write: none, reading: InitialKeys, writing: InitialKeys, read_secret: [], write_secret: [], quic: false, kernel: false, crypto: [], secrets: [], tls12: false, next_read: None }
}

function __conn_for(quic: bool): Conn {
  Conn { ...__conn(), quic: quic }
}

function __hash(c: Conn): u8[] {
  c.suite.hash().digest(c.transcript)
}

function __with_read(c: Conn, secret: u8[], level: KeyEpoch): Conn {
  let next = Conn { ...c, read: record.protection(c.suite, secret), reading: level, read_secret: secret };
  if c.quic || c.kernel {
    return Conn { ...next, secrets: next.secrets.append(TrafficSecret { level: level, write: false, secret: secret }) };
  }
  next
}

function __with_write(c: Conn, secret: u8[], level: KeyEpoch): Conn {
  let next = Conn { ...c, write: record.protection(c.suite, secret), writing: level, write_secret: secret };
  if c.quic || c.kernel {
    return Conn { ...next, secrets: next.secrets.append(TrafficSecret { level: level, write: true, secret: secret }) };
  }
  next
}

function __flushed(c: Conn, out: Out): Flushed {
  if !c.quic && !c.kernel {
    return Flushed { conn: c, out: out };
  }
  let events = out.events;
  for t in c.secrets {
    events = events.append(Secret(t));
  }
  for k in c.crypto {
    events = events.append(Crypto(k));
  }
  Flushed { conn: Conn { ...c, crypto: [], secrets: [] }, out: Out { ...out, events: events } }
}
```

### `13 struct Flushed`

```fern
<<13 struct Flushed>>=
struct Flushed { conn: Conn, out: Out }
```

### `14 function __plain_out(c: Conn, version: i32, bytes: u8[]): Wrote`

```fern
<<14 function __plain_out(c: Conn, version: i32, bytes: u8[]): Wrote>>=
function __plain_out(c: Conn, version: i32, bytes: u8[]): Wrote {
  if c.quic {
    return Wrote { conn: Conn { ...c, crypto: c.crypto.append(CryptoFlight { level: c.writing, bytes: bytes }) }, bytes: [] };
  }
  Wrote { conn: c, bytes: record.frame(record.Handshake, version, bytes) }
}
```

### `15 struct Out`

```fern
<<15 struct Out>>=
struct Out { output: u8[], data: u8[], events: Event[], closed: bool }
```

### `16 function __out(): Out`

```fern
<<16 function __out(): Out>>=
function __out(): Out {
  Out { output: [], data: [], events: [], closed: false }
}
```

### `17 struct Wrote`

```fern
<<17 struct Wrote>>=
struct Wrote { conn: Conn, bytes: u8[] }
```

### `18 function __write(c: Conn, t: record.ContentType, content: [u8]): Result[Wrote, HandshakeError]`

```fern
<<18 function __write(c: Conn, t: record.ContentType, content: [u8]): Result[Wrote, HandshakeError]>>=
// Keep negotiated record protection and completed-wire accounting in one write operation.
// fern-lint: allow cyclomatic-complexity
function __write(c: Conn, t: record.ContentType, content: [u8]): Result[Wrote, HandshakeError] {
  if c.quic {
    return __write_quic(c, t, content);
  }
  // A server can close a connection that gets many empty records.
  if content.len() == 0 {
    return Ok(Wrote { conn: c, bytes: [] });
  }
  if c.writing == InitialKeys || c.kernel {
    return Ok(Wrote { conn: c, bytes: record.frame(t, 0x0303, content) });
  }
  let out: u8[] = [];
  let p = c.write;
  let from = 0;
  while from < content.len() {
    let to = content.len();
    if to - from > 16384 {
      to = from + 16384;
    }
    match __seal(c.tls12, p, t, content[from:to]) {
      Ok(s) => {
        if out.len() == 0 {
          out = s.record;
        } else {
          out = out.concat(s.record);
        }
        p = s.next;
      },
      Err(e) => {
        return Err(Record(e));
      }
    }
    from = to;
  }
  Ok(Wrote { conn: Conn { ...c, write: p }, bytes: out })
}

function __seal(legacy: bool, p: record.Protection, t: record.ContentType, content: [u8]): Result[record.Sealed, record.RecordError] {
  if legacy {
    return tls12.seal(p, t, content);
  }
  p.seal(t, content, 0)
}

function __write_quic(c: Conn, t: record.ContentType, content: [u8]): Result[Wrote, HandshakeError] {
  if t.code() == 22 {
    return Ok(Wrote { conn: Conn { ...c, crypto: c.crypto.append(CryptoFlight { level: c.writing, bytes: __copy(content) }) }, bytes: [] });
  }
  if t.code() == 21 {
    return Ok(Wrote { conn: c, bytes: [] });
  }
  Err(Misuse("application data under QUIC"))
}
```

### `19 struct Absorbed`

```fern
<<19 struct Absorbed>>=
struct Absorbed { conn: Conn, out: Out }
```

### `20 function __absorb(c: Conn, own r: record.Record, ccs: bool, app: bool, out: Out): Result[Absorbed, H...`

```fern
<<20 function __absorb(c: Conn, own r: record.Record, ccs: bool, app: bool, out: Out): Result[Absorbed, H...>>=
// Dispatch record protection by version before the shared transcript and output updates.
// fern-lint: allow cyclomatic-complexity
function __absorb(c: Conn, own r: record.Record, ccs: bool, app: bool, out: Out): Result[Absorbed, HandshakeError] {
  if c.tls12 {
    return __absorb12(c, r, app, out);
  }
  if r.content_type == record.ChangeCipherSpec {
    // RFC 8446 section 5.1: no record comes between the parts of one handshake message.
    if ccs && c.pending.len() == 0 && r.fragment.len() == 1 && r.fragment[0] == 1 {
      return Ok(Absorbed { conn: c, out: out });
    }
    return Err(UnexpectedRecord(record.ChangeCipherSpec));
  }
  if c.reading == InitialKeys || c.kernel {
    return __content(c, r.content_type, r.fragment, app, out);
  }
  if r.content_type != record.ApplicationData {
    return Err(UnexpectedRecord(r.content_type));
  }
  match c.read.open(r) {
    Ok(o) => {
      return __opened(Conn { ...c, read: o.next }, o, app, out);
    },
    Err(e) => {
      return Err(Record(e));
    }
  }
}

// A TLS 1.2 record. The server's ChangeCipherSpec turns on the read protection that the client's flight armed,
// and each record after it is protected whatever its type.
function __absorb12(c: Conn, own r: record.Record, app: bool, out: Out): Result[Absorbed, HandshakeError] {
  if r.content_type == record.ChangeCipherSpec {
    let Some(p) = c.next_read else {
      return Err(UnexpectedRecord(record.ChangeCipherSpec));
    };
    if r.fragment.len() != 1 || r.fragment[0] != 1 {
      return Err(Message(message.DecodeError("change_cipher_spec")));
    }
    if c.pending.len() != 0 {
      return Err(UnexpectedRecord(record.ChangeCipherSpec));
    }
    return Ok(Absorbed { conn: Conn { ...c, read: p, reading: HandshakeKeys, next_read: None }, out: out });
  }
  if c.reading == InitialKeys {
    return __content(c, r.content_type, r.fragment, app, out);
  }
  match tls12.open(c.read, r) {
    Ok(o) => {
      return __opened(Conn { ...c, read: o.next }, o, app, out);
    },
    Err(e) => {
      return Err(Record(e));
    }
  }
}

function __opened(c: Conn, o: record.Opened, app: bool, out: Out): Result[Absorbed, HandshakeError] {
  if o.content_type == record.ApplicationData && app && c.reading == ApplicationKeys {
    if out.data.len() == 0 {
      return Ok(Absorbed { conn: c, out: Out { ...out, data: o.content } });
    }
    return Ok(Absorbed { conn: c, out: Out { ...out, data: __join(out.data, o.content) } });
  }
  __content(c, o.content_type, o.content, app, out)
}

function __content(c: Conn, t: record.ContentType, content: u8[], app: bool, out: Out): Result[Absorbed, HandshakeError] {
  if t == record.Handshake {
    return Ok(Absorbed { conn: Conn { ...c, pending: __join(c.pending, content) }, out: out });
  }
  if t == record.Alert {
    return __peer_alert(c, content, out);
  }
  if t == record.ApplicationData && app && c.reading == ApplicationKeys {
    return Ok(Absorbed { conn: c, out: Out { ...out, data: __join(out.data, content) } });
  }
  Err(UnexpectedRecord(t))
}

function __peer_alert(c: Conn, content: u8[], out: Out): Result[Absorbed, HandshakeError] {
  if content.len() != 2 {
    return Err(Message(message.DecodeError("alert")));
  }
  let a = alert.from_code(content[1] as i32);
  match a {
    alert.CloseNotify => Ok(Absorbed { conn: c, out: Out { ...out, events: out.events.append(PeerClosed), closed: true } }),
    alert.UserCanceled => Ok(Absorbed { conn: c, out: out }),
    _ => Err(PeerAlert(a)),
  }
}
```

### `21 struct Next`

```fern
<<21 struct Next>>=
struct Next { conn: Conn, raw: Option[message.Raw] }
```

### `22 function __next(c: Conn): Result[Next, HandshakeError]`

```fern
<<22 function __next(c: Conn): Result[Next, HandshakeError]>>=
function __next(c: Conn): Result[Next, HandshakeError] {
  match message.head(c.pending) {
    Ok(Some(raw)) => {
      let rest = __copy(c.pending[raw.bytes.len():c.pending.len()]);
      return Ok(Next { conn: Conn { ...c, pending: rest }, raw: Some(raw) });
    },
    Ok(None()) => {
      return Ok(Next { conn: c, raw: None });
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __decode(raw: message.Raw): Result[message.Message, HandshakeError] {
  match message.decode(raw) {
    Ok(m) => {
      return Ok(m);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __at_key_change(c: Conn): Result[bool, HandshakeError] {
  if c.pending.len() == 0 {
    return Ok(true);
  }
  let code = c.pending[0] as i32;
  match message.handshake_kind(code) {
    Some(kind) => Err(OutOfOrder(kind)),
    None => Err(Message(message.UnexpectedMessage(code))),
  }
}

function __key_update(c: Conn, request: bool, out: Out): Result[Absorbed, HandshakeError] {
  if c.quic {
    return Err(OutOfOrder(message.KindKeyUpdate));
  }
  __at_key_change(c)?;
  let h = c.suite.hash();
  let conn = __with_read(c, keyschedule.next_traffic_secret(h, c.read_secret), ApplicationKeys);
  if !request {
    return Ok(Absorbed { conn: conn, out: out });
  }
  let w = __update(conn, false)?;
  Ok(Absorbed { conn: w.conn, out: Out { ...out, output: __join(out.output, w.bytes) } })
}

function __update(c: Conn, request: bool): Result[Wrote, HandshakeError] {
  if c.quic {
    return Err(Illegal("KeyUpdate under QUIC"));
  }
  let w = __write(c, record.Handshake, message.encode(message.KeyUpdate(request)))?;
  let h = c.suite.hash();
  Ok(Wrote { conn: __with_write(w.conn, keyschedule.next_traffic_secret(h, w.conn.write_secret), ApplicationKeys), bytes: w.bytes })
}
```

### `23 pub struct KernelKeys`

```fern
<<23 pub struct KernelKeys>>=
pub struct KernelKeys { transmit: u8[], receive: u8[] }
```

### `24 function __offload(c: Conn): Option[Offloaded]`

```fern
<<24 function __offload(c: Conn): Option[Offloaded]>>=
function __offload(c: Conn): Option[Offloaded] {
  if c.quic || c.kernel || c.reading != ApplicationKeys || c.writing != ApplicationKeys || c.held.len() != 0 || c.inbox.len() != 0 || c.pending.len() != 0 {
    return None;
  }
  Some(Offloaded { conn: Conn { ...c, kernel: true }, keys: KernelKeys { transmit: c.write.kernel_info(), receive: c.read.kernel_info() } })
}
```

### `25 struct Offloaded`

```fern
<<25 struct Offloaded>>=
struct Offloaded { conn: Conn, keys: KernelKeys }
```

### `26 pub function rekeyed(suite: keyschedule.CipherSuite, events: Event[]): KernelKeys`

```fern
<<26 pub function rekeyed(suite: keyschedule.CipherSuite, events: Event[]): KernelKeys>>=
pub function rekeyed(suite: keyschedule.CipherSuite, events: Event[]): KernelKeys {
  let keys = KernelKeys { transmit: [], receive: [] };
  for e in events {
    if let Secret(t) = e {
      let info = record.protection(suite, t.secret).kernel_info();
      if t.write {
        keys = KernelKeys { ...keys, transmit: info };
      } else {
        keys = KernelKeys { ...keys, receive: info };
      }
    }
  }
  keys
}

pub function (earlier: KernelKeys) then(later: KernelKeys): KernelKeys {
  let keys = earlier;
  if later.transmit.len() > 0 {
    keys = KernelKeys { ...keys, transmit: later.transmit };
  }
  if later.receive.len() > 0 {
    keys = KernelKeys { ...keys, receive: later.receive };
  }
  keys
}
```

### `27 function __alert_record(c: Conn, e: HandshakeError): u8[]`

```fern
<<27 function __alert_record(c: Conn, e: HandshakeError): u8[]>>=
function __alert_record(c: Conn, e: HandshakeError): u8[] {
  __sealed_alert(c.write, c.writing == InitialKeys || c.kernel, c.quic, c.tls12, e)
}

function __sealed_alert(p: record.Protection, plain: bool, quic: bool, legacy: bool, e: HandshakeError): u8[] {
  let Some(a) = e.alert() else {
    return [];
  };
  if quic {
    return [];
  }
  let body = [2 as u8, a.code() as u8];
  if plain {
    return record.frame(record.Alert, 0x0303, body);
  }
  match __seal(legacy, p, record.Alert, body) {
    Ok(s) => {
      return s.record;
    },
    Err(_) => {
      return [];
    }
  }
}

function __has(v: i32[], x: i32): bool {
  let i = 0;
  while i < v.len() {
    if v[i] == x {
      return true;
    }
    i += 1;
  }
  false
}

function __has_string(v: string[], x: string): bool {
  let i = 0;
  while i < v.len() {
    if v[i] == x {
      return true;
    }
    i += 1;
  }
  false
}
```

### `28 pub struct ClientConfig`

```fern
<<28 pub struct ClientConfig>>=
pub struct ClientConfig { server_name: string, alpn: string[], suites: keyschedule.CipherSuite[], groups: keyshare.Group[], shares: i32, schemes: sigscheme.SignatureScheme[], resume: Option[Resumption], chain: u8[][], sign_schemes: sigscheme.SignatureScheme[], quic: bool, extensions: message.Extension[], tls12: bool, early_data: bool }
```

### `29 pub function client_config(server_name: string): ClientConfig`

```fern
<<29 pub function client_config(server_name: string): ClientConfig>>=
pub function client_config(server_name: string): ClientConfig {
  // RFC 6066 section 3 permits only DNS names in the host_name entry.
  let sni = server_name;
  if __sni(server_name).len() == 0 {
    sni = "";
  }
  ClientConfig { server_name: sni, alpn: [], suites: [keyschedule.Aes128GcmSha256, keyschedule.Aes256GcmSha384, keyschedule.ChaCha20Poly1305Sha256], groups: [keyshare.X25519MlKem768, keyshare.X25519, keyshare.Secp256r1, keyshare.Secp256r1MlKem768], shares: 1, schemes: [sigscheme.EcdsaSha256, sigscheme.EcdsaSha384, sigscheme.Ed25519, sigscheme.RsaPssSha256, sigscheme.RsaPssSha384, sigscheme.RsaPssSha512, sigscheme.RsaPkcs1Sha256, sigscheme.RsaPkcs1Sha384, sigscheme.RsaPkcs1Sha512], resume: None, chain: [], sign_schemes: [], quic: false, extensions: [], tls12: false, early_data: false }
}
```

### `30 enum ClientState`

```fern
<<30 enum ClientState>>=
// The step of a client. The states with 12 in the name are those of a
// TLS 1.2 handshake, after a ServerHello that picks TLS 1.2.
@derive(cmp.Eq)
enum ClientState {
  WaitServerHello,
  WaitEncryptedExtensions,
  WaitCertificateOrRequest,
  WaitCertificate,
  WaitCertificateVerify,
  WaitVerdict,
  WaitSignature,
  WaitFinished,
  Wait12Certificate,
  Wait12KeyExchange,
  Wait12HelloDone,
  Wait12Verdict,
  Wait12Signature,
  Wait12Finished,
  ClientConnected,
  ClientClosed,
}

pub struct Client {
  conn: Conn,
  state: ClientState,
  hello: message.ClientHello,
  alpn_offered: string[],
  share: keyshare.ClientShare,
  more_shares: keyshare.ClientShare[],
  spare: u8[],
  retry_suite: i32,
  hs: keyschedule.HandshakeSecret,
  client_hs: u8[],
  server_hs: u8[],
  chain: u8[][],
  alpn: string,
  requested: bool,
  request_context: u8[],
  resume: Option[Resumption],
  resumed: bool,
  res_master: u8[],
  own_chain: u8[][],
  sign_schemes: sigscheme.SignatureScheme[],
  request_schemes: sigscheme.SignatureScheme[],
  own_scheme: Option[sigscheme.SignatureScheme],
  flight: u8[],
  client_ap: u8[],
  server_ap: u8[],
  peer_extensions: message.Extension[],
  tls12: bool,
  suite12: i32,
  server_random: u8[],
  key_exchange: Option[tls12.KeyExchange],
  master12: u8[],
  early: EarlyData,
  stapled: u8[],
}

pub struct ClientStep { client: Client, output: u8[], data: u8[], events: Event[] }
```

### `31 function __client_step(c: Client, out: Out): ClientStep`

```fern
<<31 function __client_step(c: Client, out: Out): ClientStep>>=
function __client_step(c: Client, out: Out): ClientStep {
  let f = __flushed(c.conn, out);
  ClientStep { client: Client { ...c, conn: f.conn }, output: f.out.output, data: f.out.data, events: f.out.events }
}

function __offers(config: ClientConfig): i32[] {
  let out: i32[] = [];
  let i = 0;
  while i < config.suites.len() {
    out = out.append(config.suites[i].code());
    i += 1;
  }
  if config.tls12 {
    for code in tls12.SUITES {
      out = out.append(code);
    }
  }
  out
}

function __group_codes(config: ClientConfig): i32[] {
  let out: i32[] = [];
  let i = 0;
  while i < config.groups.len() {
    out = out.append(config.groups[i].code());
    i += 1;
  }
  out
}
```

### `32 pub function client_entropy(config: ClientConfig): i32`

```fern
<<32 pub function client_entropy(config: ClientConfig): i32>>=
pub function client_entropy(config: ClientConfig): i32 {
  let n = __shares(config);
  let sent = 0;
  let spare = 0;
  let i = 0;
  while i < config.groups.len() {
    let e = config.groups[i].client_entropy();
    if i < n {
      sent += e;
    } else if e > spare {
      spare = e;
    }
    i += 1;
  }
  32 + sent + spare
}
```

### `33 function __shares(config: ClientConfig): i32`

```fern
<<33 function __shares(config: ClientConfig): i32>>=
function __shares(config: ClientConfig): i32 {
  if config.shares < 1 {
    return 1;
  }
  if config.shares > config.groups.len() {
    return config.groups.len();
  }
  config.shares
}

// RFC 6066 section 3: the name goes on the wire with no trailing dot.
function __sni(name: string): string {
  let bare = name.strip_suffix(".").unwrap_or(name);
  let address = bare;
  if address.starts_with("[") && address.ends_with("]") {
    address = slice_unchecked(address, 1, address.len() - 1).to_owned();
  }
  if address.contains(":") {
    if let Some(zone) = address.index_of("%") {
      address = slice_unchecked(address, 0, zone).to_owned();
    }
  }
  if let Ok(_) = net.ip_parse(address) {
    return "";
  }
  bare
}

function __hello_extensions(config: ClientConfig, shares: keyshare.ClientShare[]): message.Extension[] {
  let entries: message.KeyShareEntry[] = [];
  for sh in shares {
    entries = entries.append(message.KeyShareEntry { group: sh.group.code(), key: sh.public });
  }
  let exts: message.Extension[] = [];
  let sni = __sni(config.server_name);
  if sni.len() > 0 {
    exts = exts.append(message.ext_server_name(sni));
  }
  let versions = [message.TLS13];
  if config.tls12 {
    versions = versions.append(tls12.VERSION);
  }
  exts = exts.append(message.ext_supported_versions(versions)).append(message.ext_supported_groups(__group_codes(config))).append(message.ext_key_shares(entries)).append(message.ext_signature_algorithms(config.schemes));
  if config.tls12 {
    for e in tls12.hello_extensions() {
      exts = exts.append(e);
    }
  }
  if config.alpn.len() > 0 {
    exts = exts.append(message.ext_alpn(config.alpn));
  }
  exts = exts.append(message.ext_psk_modes([1]));
  for extra in config.extensions {
    exts = exts.append(extra);
  }
  exts
}

function __made_shares(config: ClientConfig, entropy: [u8]): Result[(keyshare.ClientShare[], u8[]), HandshakeError] {
  let shares: keyshare.ClientShare[] = [];
  let at = 32;
  let i = 0;
  while i < __shares(config) {
    let g = config.groups[i];
    let end = at + g.client_entropy();
    match keyshare.client_share(g, entropy[at:end]) {
      Ok(share) => {
        shares = shares.append(share);
      },
      Err(e) => {
        return Err(KeyShare(e));
      }
    }
    at = end;
    i += 1;
  }
  Ok((shares, __copy(entropy[at:entropy.len()])))
}
```

### `34 pub function client_start(config: ClientConfig, entropy: [u8]): Result[ClientStep, HandshakeError]`

```fern
<<34 pub function client_start(config: ClientConfig, entropy: [u8]): Result[ClientStep, HandshakeError]>>=
pub function client_start(config: ClientConfig, entropy: [u8]): Result[ClientStep, HandshakeError] {
  if config.groups.len() == 0 || config.suites.len() == 0 {
    return Err(BadConfig("a client needs a group and a suite"));
  }
  if entropy.len() != client_entropy(config) {
    return Err(Entropy(entropy.len(), client_entropy(config)));
  }
  let (shares, spare) = __made_shares(config, entropy)?;
  let hello = message.ClientHello { random: __copy(entropy[0:32]), session_id: [], cipher_suites: __offers(config), extensions: __hello_extensions(config, shares) };
  let more: keyshare.ClientShare[] = [];
  let i = 1;
  while i < shares.len() {
    more = more.append(shares[i]);
    i += 1;
  }
  let step = __client_from_hello(__offering(__early_offered(hello, config), config.resume)?, shares[0], spare, config)?;
  Ok(ClientStep { ...step, client: Client { ...step.client, more_shares: more } })
}

pub function client_from_hello(hello: message.ClientHello, share: keyshare.ClientShare, spare: [u8]): Result[ClientStep, HandshakeError] {
  __client_from_hello(hello, share, spare, client_config(""))
}
```

### `35 function __offering(hello: message.ClientHello, resume: Option[Resumption]): Result[message.ClientHello, Ha...`

```fern
<<35 function __offering(hello: message.ClientHello, resume: Option[Resumption]): Result[message.ClientHello, Ha...>>=
function __offering(hello: message.ClientHello, resume: Option[Resumption]): Result[message.ClientHello, HandshakeError] {
  match resume {
    Some(r) => {
      if !__has(hello.cipher_suites, r.suite.code()) {
        return Err(BadConfig("the ticket's suite is not offered"));
      }
      return Ok(__bound(hello, r, []));
    },
    None => {
      return Ok(hello);
    }
  }
}

// __early_offered adds early_data to a QUIC ClientHello that resumes a
// session, when the config asks for it. Over TCP this handshake sends no
// early data, since it does not write EndOfEarlyData.
function __early_offered(hello: message.ClientHello, config: ClientConfig): message.ClientHello {
  if !config.early_data || !config.quic || config.resume.is_none() {
    return hello;
  }
  message.ClientHello { ...hello, extensions: hello.extensions.append(message.ext_early_data()) }
}

function __bound(hello: message.ClientHello, r: Resumption, before: [u8]): message.ClientHello {
  let h = r.suite.hash();
  let id = message.PskIdentity { identity: r.identity, obfuscated_age: r.obfuscated_age };
  let blank = [__zeros(h.size())];
  let draft = message.ClientHello { ...hello, extensions: __without(hello.extensions, message.ExtPreSharedKey).append(message.ext_pre_shared_key(message.OfferedPsks { identities: [id], binders: blank })) };
  let bytes = message.encode(message.ClientHelloMsg(draft));
  let binder = __binder(h, r.psk, before, bytes[0:bytes.len() - message.binders_length(blank)]);
  message.ClientHello { ...draft, extensions: __without(draft.extensions, message.ExtPreSharedKey).append(message.ext_pre_shared_key(message.OfferedPsks { identities: [id], binders: [binder] })) }
}

function __client_from_hello(hello: message.ClientHello, share: keyshare.ClientShare, spare: [u8], config: ClientConfig): Result[ClientStep, HandshakeError] {
  let alpn: string[] = [];
  match message.find(hello.extensions, message.ExtAlpn) {
    Some(d) => {
      match message.alpn(d) {
        Ok(p) => {
          alpn = p;
        },
        Err(e) => {
          return Err(Message(e));
        }
      }
    },
    None => {
      alpn = [];
    }
  }
  let bytes = message.encode(message.ClientHelloMsg(hello));
  let w = __plain_out(Conn { ...__conn_for(config.quic), transcript: bytes }, 0x0301, bytes);
  let hs = keyschedule.HandshakeSecret { hash: keyschedule.Sha256, secret: [] };
  let c = Client { conn: w.conn, state: WaitServerHello, hello: hello, alpn_offered: alpn, share: share, more_shares: [], spare: __copy(spare), retry_suite: 0, hs: hs, client_hs: [], server_hs: [], chain: [], alpn: "", requested: false, request_context: [], resume: config.resume, resumed: false, res_master: [], own_chain: config.chain, sign_schemes: config.sign_schemes, request_schemes: [], own_scheme: None, flight: [], client_ap: [], server_ap: [], peer_extensions: [], tls12: config.tls12, suite12: 0, server_random: [], key_exchange: None, master12: [], early: NoEarlyData, stapled: [] };
  match config.resume {
    Some(r) => {
      if message.find(hello.extensions, message.ExtEarlyData).is_some() {
        let h = r.suite.hash();
        let secret = keyschedule.early_secret(h, r.psk).client_early_traffic(h.digest(bytes));
        let ev = Secret(TrafficSecret { level: EarlyKeys, write: true, secret: secret });
        return Ok(__client_step(Client { ...c, early: EarlyOffered }, Out { ...__out(), output: w.bytes, events: [ev] }));
      }
    },
    None => {}
  }
  Ok(__client_step(c, Out { ...__out(), output: w.bytes }))
}
```

### `36 struct ClientRun`

```fern
<<36 struct ClientRun>>=
struct ClientRun { client: Client, out: Out }
```

### `37 function __server_hello(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError]`

```fern
<<37 function __server_hello(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError]>>=
// Validate the negotiated version before the version-specific ServerHello state transition.
// fern-lint: allow cyclomatic-complexity
function __server_hello(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError] {
  let h = message.ServerHello { random: [], session_id: [], cipher_suite: 0, extensions: [] };
  match __decode(raw)? {
    message.ServerHelloMsg(sh) => {
      h = sh;
    },
    _ => {
      return Err(OutOfOrder(raw.kind));
    }
  }
  if h.is_retry() {
    return __hello_retry(c, raw, h, out);
  }
  if c.tls12 && !__has_extension(h.extensions, message.ExtSupportedVersions) {
    return __server_hello12(c, raw, h, out);
  }
  let suite = __check_server_hello(c, h)?;
  if c.retry_suite != 0 && h.cipher_suite != c.retry_suite {
    return Err(Illegal("cipher suite after a HelloRetryRequest"));
  }
  let shared = __agree(c, h)?;
  let psk = __selected_psk(c, h, suite)?;
  let conn = Conn { ...c.conn, suite: suite, transcript: __join(c.conn.transcript, raw.bytes) };
  __at_key_change(conn)?;
  let hs = keyschedule.early_secret(suite.hash(), psk).handshake_secret(shared);
  let th = __hash(conn);
  let client_hs = hs.client_traffic(th);
  let server_hs = hs.server_traffic(th);
  conn = __with_write(__with_read(conn, server_hs, HandshakeKeys), client_hs, HandshakeKeys);
  Ok(ClientRun { client: Client { ...c, conn: conn, state: WaitEncryptedExtensions, hs: hs, client_hs: client_hs, server_hs: server_hs, resumed: psk.len() > 0 }, out: out })
}

function __selected_psk(c: Client, h: message.ServerHello, suite: keyschedule.CipherSuite): Result[u8[], HandshakeError] {
  match message.find(h.extensions, message.ExtPreSharedKey) {
    Some(d) => {
      match c.resume {
        Some(r) => {
          if __code(message.selected_psk(d))? != 0 || !__same_hash(r.suite.hash(), suite.hash()) {
            return Err(Illegal("pre_shared_key"));
          }
          return Ok(r.psk);
        },
        None => {
          return Err(UnsupportedExtension(message.ExtPreSharedKey));
        }
      }
    },
    None => {
      return Ok([]);
    }
  }
}

function __code(r: Result[i32, message.MsgError]): Result[i32, HandshakeError] {
  match r {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __check_server_hello(c: Client, h: message.ServerHello): Result[keyschedule.CipherSuite, HandshakeError] {
  match message.find(h.extensions, message.ExtSupportedVersions) {
    Some(d) => {
      if __version(d)? != message.TLS13 {
        return Err(Illegal("selected version"));
      }
    },
    None => {
      return Err(NotTls13);
    }
  }
  if !__same(h.session_id, c.hello.session_id) {
    return Err(Illegal("legacy_session_id_echo"));
  }
  __hello_extensions_only(c, h)?;
  __offered_suite(c, h.cipher_suite)
}

function __hello_retry(c: Client, raw: message.Raw, h: message.ServerHello, out: Out): Result[ClientRun, HandshakeError] {
  if c.retry_suite != 0 {
    return Err(OutOfOrder(raw.kind));
  }
  let suite = __check_server_hello(c, h)?;
  let share = __retry_share(c, h)?;
  let hello = message.ClientHello { ...c.hello, extensions: __without(__without(__retry_extensions(c.hello.extensions, h.extensions, share), message.ExtPreSharedKey), message.ExtEarlyData) };
  let digest = suite.hash().digest(c.conn.transcript);
  let before = __cat(__cat([254 as u8, 0 as u8, 0 as u8, digest.len() as u8], digest), raw.bytes);
  let resume: Option[Resumption] = None;
  match c.resume {
    Some(r) => {
      if __same_hash(r.suite.hash(), suite.hash()) {
        hello = __bound(hello, r, before);
        resume = Some(r);
      }
    },
    None => {}
  }
  let ch2 = message.encode(message.ClientHelloMsg(hello));
  let transcript = __cat(before, ch2);
  __at_key_change(c.conn)?;
  let w = __plain_out(Conn { ...c.conn, transcript: transcript }, 0x0303, ch2);
  let next = Client { ...c, conn: w.conn, hello: hello, share: share, more_shares: [], spare: [], retry_suite: h.cipher_suite, resume: resume, early: __early_answered(c.early, false) };
  Ok(ClientRun { client: next, out: Out { ...out, output: __join(out.output, w.bytes) } })
}

function __retry_share(c: Client, h: message.ServerHello): Result[keyshare.ClientShare, HandshakeError] {
  let code = __retry_group(c, h)?;
  match keyshare.group(code) {
    Some(g) => {
      if c.spare.len() < g.client_entropy() {
        return Err(Entropy(c.spare.len(), g.client_entropy()));
      }
      match keyshare.client_share(g, c.spare[0:g.client_entropy()]) {
        Ok(share) => {
          return Ok(share);
        },
        Err(e) => {
          return Err(KeyShare(e));
        }
      }
    },
    None => {
      return Err(HandshakeFailure("the server asks for a group this client cannot make"));
    }
  }
}
```

### `38 function __retry_group(c: Client, h: message.ServerHello): Result[i32, HandshakeError]`

```fern
<<38 function __retry_group(c: Client, h: message.ServerHello): Result[i32, HandshakeError]>>=
function __retry_group(c: Client, h: message.ServerHello): Result[i32, HandshakeError] {
  let offered = __codes(message.supported_groups(__ext(c.hello.extensions, message.ExtSupportedGroups, "supported_groups")?))?;
  match message.retry_group(__ext(h.extensions, message.ExtKeyShare, "key_share")?) {
    Ok(code) => {
      if __sends_share(c, code) || !__has(offered, code) {
        return Err(Illegal("HelloRetryRequest group"));
      }
      return Ok(code);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __retry_extensions(first: message.Extension[], retry: message.Extension[], share: keyshare.ClientShare): message.Extension[] {
  let out: message.Extension[] = [];
  for e in first {
    if e.kind == message.ExtKeyShare {
      out = out.append(message.ext_key_shares([message.KeyShareEntry { group: share.group.code(), key: share.public }]));
    } else {
      out = out.append(e);
    }
  }
  if let Some(cookie) = message.find(retry, message.ExtCookie) {
    out = out.append(message.Extension { kind: message.ExtCookie, data: cookie });
  }
  out
}

function __offered_suite(c: Client, code: i32): Result[keyschedule.CipherSuite, HandshakeError] {
  match keyschedule.cipher_suite(code) {
    Some(s) => {
      if __has(c.hello.cipher_suites, code) {
        return Ok(s);
      }
    },
    None => {
      return Err(Illegal("cipher suite"));
    }
  }
  Err(Illegal("cipher suite"))
}

function __hello_extensions_only(c: Client, h: message.ServerHello): Result[bool, HandshakeError] {
  let psk = false;
  match c.resume {
    Some(r) => {
      psk = !h.is_retry();
    },
    None => {}
  }
  let i = 0;
  while i < h.extensions.len() {
    let k = h.extensions[i].kind;
    if k != message.ExtSupportedVersions && k != message.ExtKeyShare && (k != message.ExtCookie || !h.is_retry()) && (k != message.ExtPreSharedKey || !psk) {
      return Err(UnsupportedExtension(k));
    }
    i += 1;
  }
  Ok(true)
}

function __version(d: u8[]): Result[i32, HandshakeError] {
  match message.selected_version(d) {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __sent_share(c: Client, code: i32): Option[keyshare.ClientShare] {
  if c.share.group.code() == code {
    return Some(c.share);
  }
  for sh in c.more_shares {
    if sh.group.code() == code {
      return Some(sh);
    }
  }
  None
}

function __sends_share(c: Client, code: i32): bool {
  match __sent_share(c, code) {
    Some(_) => {
      return true;
    },
    None => {
      return false;
    }
  }
}

function __agree(c: Client, h: message.ServerHello): Result[u8[], HandshakeError] {
  match message.key_share(__ext(h.extensions, message.ExtKeyShare, "key_share")?) {
    Ok(e) => {
      let Some(share) = __sent_share(c, e.group) else {
        return Err(Illegal("key share group"));
      };
      match share.shared_secret(e.key) {
        Ok(s) => {
          return Ok(s);
        },
        Err(err) => {
          return Err(KeyShare(err));
        }
      }
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

// RFC 8446 section 4.2: the extensions of this client that a server must
// not put in EncryptedExtensions.
function __not_encrypted(k: message.ExtensionKind): bool {
  if k == message.ExtPskKeyExchangeModes || k == message.ExtCookie {
    return true;
  }
  k == message.ExtKeyShare || k == message.ExtSupportedVersions || k == message.ExtPreSharedKey || k == message.ExtSignatureAlgorithms
}

// RFC 8446 section 4.2: CertificateRequest and NewSessionTicket each hold
// one of the extensions that this implementation knows. `extensions_placed`
// answers false when `exts` has another one of them. An extension that this
// implementation does not know is ignored.
pub function extensions_placed(exts: message.Extension[], allowed: message.ExtensionKind): bool {
  for e in exts {
    if e.kind != allowed && __known_extension(e.kind) {
      return false;
    }
  }
  true
}

function __known_extension(k: message.ExtensionKind): bool {
  if k == message.ExtServerName || k == message.ExtSupportedGroups || k == message.ExtSignatureAlgorithms || k == message.ExtAlpn {
    return true;
  }
  if k == message.ExtEarlyData || k == message.ExtQuicTransportParameters {
    return true;
  }
  __not_encrypted(k)
}

function __offered_kinds(c: Client): message.ExtensionKind[] {
  let offered: message.ExtensionKind[] = [];
  for e in c.hello.extensions {
    offered = offered.append(e.kind);
  }
  offered
}
```

### `39 function __encrypted_extensions(c: Client, exts: message.Extension[]): Result[Client, HandshakeError]`

```fern
<<39 function __encrypted_extensions(c: Client, exts: message.Extension[]): Result[Client, HandshakeError]>>=
function __encrypted_extensions(c: Client, exts: message.Extension[]): Result[Client, HandshakeError] {
  let offered = __offered_kinds(c);
  let alpn = "";
  let i = 0;
  while i < exts.len() {
    let k = exts[i].kind;
    if !__encrypted_ok(exts[i]) {
      return Err(Illegal("extension in EncryptedExtensions"));
    }
    if !offered.contains(k) {
      return Err(UnsupportedExtension(k));
    }
    if k == message.ExtAlpn {
      alpn = __chosen_alpn(c, exts[i].data)?;
    }
    i += 1;
  }
  if c.conn.quic {
    __quic_terms(exts, alpn)?;
  }
  let early = __early_in(c, exts)?;
  if c.resumed {
    return Ok(Client { ...c, alpn: alpn, peer_extensions: exts, state: WaitFinished, early: early });
  }
  Ok(Client { ...c, alpn: alpn, peer_extensions: exts, state: WaitCertificateOrRequest, early: early })
}

// RFC 8446 section 4.4.2.1: a TLS 1.3 server staples in the CertificateEntry.
function __encrypted_ok(e: message.Extension): bool {
  !__not_encrypted(e.kind) && !(e.kind == message.ExtServerName && e.data.len() > 0) && e.kind != message.ExtStatusRequest
}

// __early_in reads whether EncryptedExtensions accepts the early data. Only
// a resumed client that offered early data may see it accepted.
function __early_in(c: Client, exts: message.Extension[]): Result[EarlyData, HandshakeError] {
  let accepted = message.find(exts, message.ExtEarlyData).is_some();
  if accepted && (c.early != EarlyOffered || !c.resumed) {
    return Err(Illegal("early_data"));
  }
  Ok(__early_answered(c.early, accepted))
}

function __early_answered(early: EarlyData, accepted: bool): EarlyData {
  if early != EarlyOffered {
    return early;
  }
  if accepted {
    return EarlyAccepted;
  }
  EarlyRejected
}

function __quic_terms(exts: message.Extension[], alpn: string): Result[bool, HandshakeError] {
  match message.find(exts, message.ExtQuicTransportParameters) {
    Some(d) => {},
    None => {
      return Err(MissingExtension("quic_transport_parameters"));
    }
  }
  if alpn.len() == 0 {
    return Err(NoApplicationProtocol);
  }
  Ok(true)
}

function __chosen_alpn(c: Client, d: u8[]): Result[string, HandshakeError] {
  match message.alpn(d) {
    Ok(p) => {
      if p.len() != 1 || !__has_string(c.alpn_offered, p[0]) {
        return Err(Illegal("application protocol"));
      }
      return Ok(p[0]);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __offered_schemes(c: Client): sigscheme.SignatureScheme[] {
  match message.find(c.hello.extensions, message.ExtSignatureAlgorithms) {
    Some(d) => {
      match message.signature_algorithms(d) {
        Ok(s) => {
          return s;
        },
        Err(e) => {
          return [];
        }
      }
    },
    None => {
      return [];
    }
  }
}

function __server_finished(c: Client, raw: message.Raw, verify_data: u8[], out: Out): Result[ClientRun, HandshakeError] {
  let h = c.conn.suite.hash();
  if !keyschedule.verify_finished(h, c.server_hs, __hash(c.conn), verify_data) {
    return Err(DecryptError);
  }
  let conn = Conn { ...c.conn, transcript: __join(c.conn.transcript, raw.bytes) };
  __at_key_change(conn)?;
  let master = c.hs.master_secret();
  let th = __hash(conn);
  let keyed = Client { ...c, server_ap: master.server_traffic(th), client_ap: master.client_traffic(th) };
  if !c.requested {
    return __client_finish(keyed, conn, [], out);
  }
  let own = __own_scheme(c);
  let entries: message.CertificateEntry[] = [];
  if own.is_some() {
    for d in c.own_chain {
      entries = entries.append(message.CertificateEntry { data: d, extensions: [] });
    }
  }
  let cert = message.encode(message.CertificateMsg(message.Certificate { context: c.request_context, entries: entries }));
  conn = Conn { ...conn, transcript: __join(conn.transcript, cert) };
  let Some(scheme) = own else {
    return __client_finish(keyed, conn, cert, out);
  };
  let ev = SignNeeded(Signing { scheme: scheme, signed: certificate_verify_content(false, __hash(conn)) });
  Ok(ClientRun { client: Client { ...keyed, conn: conn, state: WaitSignature, own_scheme: Some(scheme), flight: cert }, out: Out { ...out, events: out.events.append(ev) } })
}

function __own_scheme(c: Client): Option[sigscheme.SignatureScheme] {
  if c.own_chain.len() == 0 {
    return None;
  }
  for scheme in c.sign_schemes {
    if c.request_schemes.contains(scheme) {
      return Some(scheme);
    }
  }
  None
}

function __client_finish(c: Client, conn: Conn, flight: u8[], out: Out): Result[ClientRun, HandshakeError] {
  let h = conn.suite.hash();
  let fin = message.encode(message.Finished(keyschedule.finished_verify_data(h, c.client_hs, __hash(conn))));
  let next = Conn { ...conn, transcript: __join(conn.transcript, fin) };
  let res_master = c.hs.master_secret().resumption(__hash(next));
  let w = __write(next, record.Handshake, __cat(__copy(flight), fin))?;
  next = __with_read(__with_write(w.conn, c.client_ap, ApplicationKeys), c.server_ap, ApplicationKeys);
  let done = Out { ...out, output: __join(out.output, w.bytes), events: out.events.append(Connected) };
  // The key shares and the handshake secrets have no use after this point.
  let spent = keyshare.ClientShare { ...c.share, scalar: [], decapsulation_key: [] };
  Ok(ClientRun { client: Client { ...c, conn: next, state: ClientConnected, res_master: res_master, flight: [], client_ap: [], server_ap: [], share: spent, more_shares: [], hs: keyschedule.HandshakeSecret { ...c.hs, secret: [] }, client_hs: [], server_hs: [] }, out: done })
}
```

### `40 function __client_message(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError]`

```fern
<<40 function __client_message(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError]>>=
// Dispatch the negotiated version before the shared client handshake message states.
// fern-lint: allow cyclomatic-complexity
function __client_message(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError] {
  if c.state == WaitServerHello {
    return __server_hello(c, raw, out);
  }
  if c.conn.tls12 {
    return __client_message12(c, raw, out);
  }
  let m = __decode(raw)?;
  if c.state == ClientConnected {
    return __client_after(c, raw.kind, m, out);
  }
  let next = Client { ...c, conn: Conn { ...c.conn, transcript: __join(c.conn.transcript, raw.bytes) } };
  if c.state == WaitEncryptedExtensions {
    return __on_encrypted_extensions(next, raw.kind, m, out);
  }
  if c.state == WaitCertificateOrRequest || c.state == WaitCertificate {
    return __on_certificate(next, raw.kind, m, out);
  }
  if c.state == WaitCertificateVerify {
    return __on_certificate_verify(c, next, raw.kind, m, out);
  }
  if c.state == WaitFinished {
    match m {
      message.Finished(verify_data) => {
        return __server_finished(c, raw, verify_data, out);
      },
      _ => {
        return Err(OutOfOrder(raw.kind));
      }
    }
  }
  Err(OutOfOrder(raw.kind))
}

function __on_encrypted_extensions(c: Client, kind: message.HandshakeKind, m: message.Message, out: Out): Result[ClientRun, HandshakeError] {
  match m {
    message.EncryptedExtensions(exts) => {
      return Ok(ClientRun { client: __encrypted_extensions(c, exts)?, out: out });
    },
    _ => {
      return Err(OutOfOrder(kind));
    }
  }
}

function __on_certificate(c: Client, kind: message.HandshakeKind, m: message.Message, out: Out): Result[ClientRun, HandshakeError] {
  match m {
    message.CertificateRequestMsg(r) => {
      if c.state == WaitCertificateOrRequest {
        if !extensions_placed(r.extensions, message.ExtSignatureAlgorithms) {
          return Err(Illegal("extension in CertificateRequest"));
        }
        let schemes = __codes(message.signature_algorithms(__ext(r.extensions, message.ExtSignatureAlgorithms, "signature_algorithms")?))?;
        return Ok(ClientRun { client: Client { ...c, requested: true, request_context: r.context, request_schemes: schemes, state: WaitCertificate }, out: out });
      }
    },
    message.CertificateMsg(cert) => {
      let (chain, stapled) = __chain(c, cert)?;
      return Ok(ClientRun { client: Client { ...c, chain: chain, stapled: stapled, state: WaitCertificateVerify }, out: out });
    },
    _ => {
      return Err(OutOfOrder(kind));
    }
  }
  Err(OutOfOrder(kind))
}

// The chain of a Certificate and the OCSP response stapled to its leaf.
function __chain(c: Client, cert: message.Certificate): Result[(u8[][], u8[]), HandshakeError] {
  if cert.context.len() != 0 {
    return Err(Illegal("certificate_request_context"));
  }
  if cert.entries.len() == 0 {
    return Err(Message(message.DecodeError("certificate_list")));
  }
  let asked = __has_extension(c.hello.extensions, message.ExtStatusRequest);
  let chain: u8[][] = [];
  let stapled: u8[] = [];
  let i = 0;
  while i < cert.entries.len() {
    // RFC 8446 section 4.4.2: an entry has only the extensions that the
    // ClientHello asked for. This client can ask only for status_request.
    for e in cert.entries[i].extensions {
      if e.kind != message.ExtStatusRequest || !asked {
        return Err(Illegal("certificate entry extension"));
      }
      let response = __status(message.ocsp_response(e.data))?;
      if i == 0 {
        stapled = response;
      }
    }
    chain = chain.append(cert.entries[i].data);
    i += 1;
  }
  Ok((chain, stapled))
}

function __status(r: Result[u8[], message.MsgError]): Result[u8[], HandshakeError] {
  match r {
    Ok(b) => {
      return Ok(b);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __on_certificate_verify(c: Client, next: Client, kind: message.HandshakeKind, m: message.Message, out: Out): Result[ClientRun, HandshakeError] {
  match m {
    message.CertificateVerifyMsg(v) => {
      if !__offered_schemes(c).contains(v.scheme) {
        return Err(Illegal("signature scheme"));
      }
      let signed = certificate_verify_content(true, __hash(c.conn));
      let ev = VerifyServer(Verification { chain: c.chain, scheme: v.scheme, signed: signed, signature: v.signature, tls12: false, stapled: c.stapled });
      return Ok(ClientRun { client: Client { ...next, state: WaitVerdict }, out: Out { ...out, events: out.events.append(ev) } });
    },
    _ => {
      return Err(OutOfOrder(kind));
    }
  }
}

function __client_after(c: Client, kind: message.HandshakeKind, m: message.Message, out: Out): Result[ClientRun, HandshakeError] {
  match m {
    message.NewSessionTicketMsg(t) => {
      if !extensions_placed(t.extensions, message.ExtEarlyData) {
        return Err(Illegal("extension in NewSessionTicket"));
      }
      return Ok(ClientRun { client: c, out: Out { ...out, events: out.events.append(Ticket(t)) } });
    },
    message.KeyUpdate(request) => {
      let a = __key_update(c.conn, request, out)?;
      return Ok(ClientRun { client: Client { ...c, conn: a.conn }, out: a.out });
    },
    _ => {
      return Err(OutOfOrder(kind));
    }
  }
}

// The match names each state, so that a new state does not compile without an answer.
// fern-lint: allow cyclomatic-complexity
function __client_parked(state: ClientState): bool {
  match state {
    WaitVerdict | WaitSignature | Wait12Verdict | Wait12Signature | ClientClosed => true,
    WaitServerHello | WaitEncryptedExtensions | WaitCertificateOrRequest | WaitCertificate | WaitCertificateVerify | WaitFinished | Wait12Certificate | Wait12KeyExchange | Wait12HelloDone | Wait12Finished | ClientConnected => false,
  }
}

// True in a TLS 1.3 handshake, where the client ignores the
// ChangeCipherSpec record of a middlebox (RFC 8446 section 5).
// fern-lint: allow cyclomatic-complexity
function __client_takes_ccs(state: ClientState): bool {
  match state {
    WaitServerHello | WaitEncryptedExtensions | WaitCertificateOrRequest | WaitCertificate | WaitCertificateVerify | WaitVerdict | WaitFinished => true,
    WaitSignature | Wait12Certificate | Wait12KeyExchange | Wait12HelloDone | Wait12Verdict | Wait12Signature | Wait12Finished | ClientConnected | ClientClosed => false,
  }
}

function __client_drain(c: Client, out: Out): Result[ClientRun, HandshakeError] {
  let client = c;
  while !__client_parked(client.state) {
    let n = __next(client.conn)?;
    let Some(raw) = n.raw else {
      break;
    };
    let r = __client_message(Client { ...client, conn: n.conn }, raw, out)?;
    client = r.client;
    out = r.out;
  }
  Ok(ClientRun { client: client, out: out })
}
```

### `40a the TLS 1.2 client`

A client whose configuration sets `tls12` offers TLS 1.2 beside TLS 1.3. A ServerHello with no `supported_versions` picks TLS 1.2, and the client then requires the extended master secret (RFC 7627) and follows RFC 5246 §7.3 with an ECDHE suite. The certificate chain and the signature of the ServerKeyExchange go to the caller in one `VerifyServer` event, marked `tls12`. The client answers a CertificateRequest with its certificate and a CertificateVerify when its identity has a scheme that the request names, and with an empty certificate otherwise. It ignores a HelloRequest after the handshake, so it does not renegotiate.

```fern
<<40a the TLS 1.2 client>>=
function __has_extension(exts: message.Extension[], kind: message.ExtensionKind): bool {
  match message.find(exts, kind) {
    Some(_) => {
      return true;
    },
    None => {
      return false;
    }
  }
}

// A HelloRetryRequest commits the server to TLS 1.3, and a server that speaks TLS 1.3 marks a downgrade in its random.
// Check the TLS 1.2 ServerHello extensions before the single committed state transition.
// fern-lint: allow cyclomatic-complexity
function __server_hello12(c: Client, raw: message.Raw, h: message.ServerHello, out: Out): Result[ClientRun, HandshakeError] {
  if c.retry_suite != 0 {
    return Err(Illegal("TLS 1.2 after a HelloRetryRequest"));
  }
  if tls12.downgraded(h.random) {
    return Err(Illegal("a downgrade to TLS 1.2"));
  }
  if !__has(c.hello.cipher_suites, h.cipher_suite) {
    return Err(Illegal("cipher suite"));
  }
  let Some(suite) = tls12.suite(h.cipher_suite) else {
    return Err(Illegal("cipher suite"));
  };
  let extended = false;
  let alpn = "";
  for e in h.extensions {
    if e.kind == message.ExtExtendedMasterSecret {
      if e.data.len() != 0 {
        return Err(Illegal("extended_master_secret"));
      }
      extended = true;
    } else if e.kind == message.ExtRenegotiationInfo {
      if e.data.len() != 1 || e.data[0] != 0 as u8 {
        return Err(Illegal("renegotiation_info"));
      }
    } else if e.kind == message.ExtAlpn {
      alpn = __chosen_alpn(c, e.data)?;
    } else if e.kind == message.ExtServerName {
      // RFC 6066 §3: an empty server_name says that the server used the name the client sent.
      if e.data.len() != 0 || !__has_extension(c.hello.extensions, message.ExtServerName) {
        return Err(UnsupportedExtension(e.kind));
      }
    } else if e.kind == message.ExtStatusRequest {
      // RFC 6066 section 8: an empty status_request says that a CertificateStatus can follow the Certificate.
      if e.data.len() != 0 || !__has_extension(c.hello.extensions, message.ExtStatusRequest) {
        return Err(UnsupportedExtension(e.kind));
      }
    } else if e.kind != message.ExtEcPointFormats {
      return Err(UnsupportedExtension(e.kind));
    }
  }
  if !extended {
    return Err(HandshakeFailure("TLS 1.2 requires extended_master_secret"));
  }
  let conn = Conn { ...c.conn, suite: suite, tls12: true, transcript: __join(c.conn.transcript, raw.bytes) };
  Ok(ClientRun { client: Client { ...c, conn: conn, state: Wait12Certificate, suite12: h.cipher_suite, alpn: alpn, server_random: h.random, peer_extensions: h.extensions }, out: out })
}

// Keep the ordered TLS 1.2 client message states and their transcript updates together.
// fern-lint: allow cyclomatic-complexity
function __client_message12(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError] {
  if c.state == ClientConnected {
    if raw.kind == message.KindHelloRequest && tls12.empty(raw.bytes) {
      return Ok(ClientRun { client: c, out: out });
    }
    return Err(OutOfOrder(raw.kind));
  }
  if c.state == Wait12Finished {
    return __server_finished12(c, raw, out);
  }
  let next = Client { ...c, conn: Conn { ...c.conn, transcript: __join(c.conn.transcript, raw.bytes) } };
  if c.state == Wait12Certificate && raw.kind == message.KindCertificate {
    match tls12.certificate_chain(raw.bytes) {
      Ok(chain) => {
        return Ok(ClientRun { client: Client { ...next, chain: chain, state: Wait12KeyExchange }, out: out });
      },
      Err(e) => {
        return Err(Message(e));
      }
    }
  }
  // A server can omit the CertificateStatus that its ServerHello announced.
  if c.state == Wait12KeyExchange && raw.kind == message.KindCertificateStatus && c.stapled.len() == 0 && __has_extension(c.peer_extensions, message.ExtStatusRequest) {
    return Ok(ClientRun { client: Client { ...next, stapled: __status(tls12.certificate_status(raw.bytes))? }, out: out });
  }
  if c.state == Wait12KeyExchange && raw.kind == message.KindServerKeyExchange {
    return __key_exchange12(next, raw, out);
  }
  if c.state == Wait12HelloDone && raw.kind == message.KindCertificateRequest && !c.requested {
    match tls12.request_schemes(raw.bytes) {
      Ok(schemes) => {
        return Ok(ClientRun { client: Client { ...next, requested: true, request_schemes: schemes }, out: out });
      },
      Err(e) => {
        return Err(Message(e));
      }
    }
  }
  if c.state == Wait12HelloDone && raw.kind == message.KindServerHelloDone {
    if !tls12.empty(raw.bytes) {
      return Err(Message(message.DecodeError("server_hello_done")));
    }
    return __client_flight12(next, out);
  }
  Err(OutOfOrder(raw.kind))
}

// The server's ECDHE parameters: an offered curve with no post-quantum part, signed with an offered scheme.
function __key_exchange12(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError] {
  let kx = tls12.key_exchange(raw.bytes).map_err((e: message.MsgError): HandshakeError => Message(e))?;
  let offered = __codes(message.supported_groups(__ext(c.hello.extensions, message.ExtSupportedGroups, "supported_groups")?))?;
  if !__has(offered, kx.group) || kx.group != keyshare.X25519.code() && kx.group != keyshare.Secp256r1.code() {
    return Err(Illegal("named_curve"));
  }
  if !__offered_schemes(c).contains(kx.scheme) || !tls12.allows_signature(c.suite12, kx.scheme) {
    return Err(Illegal("signature scheme"));
  }
  let signed = __cat(__join(c.hello.random, c.server_random), kx.params);
  let ev = VerifyServer(Verification { chain: c.chain, scheme: kx.scheme, signed: signed, signature: kx.signature, tls12: true, stapled: c.stapled });
  Ok(ClientRun { client: Client { ...c, key_exchange: Some(kx), state: Wait12Verdict }, out: Out { ...out, events: out.events.append(ev) } })
}

// The client's share on the server's curve: a sent share or the curve half of a sent hybrid, which the TLS 1.3
// handshake did not use, or a new one from the spare entropy.
function __share12(c: Client, group: i32): Result[keyshare.ClientShare, HandshakeError] {
  if c.share.classical().group.code() == group {
    return Ok(c.share.classical());
  }
  for sh in c.more_shares {
    if sh.classical().group.code() == group {
      return Ok(sh.classical());
    }
  }
  let Some(g) = keyshare.group(group) else {
    return Err(Illegal("named_curve"));
  };
  if c.spare.len() < g.client_entropy() {
    return Err(Entropy(c.spare.len(), g.client_entropy()));
  }
  match keyshare.client_share(g, c.spare[0:g.client_entropy()]) {
    Ok(sh) => {
      return Ok(sh);
    },
    Err(e) => {
      return Err(KeyShare(e));
    }
  }
}

// After the ServerHelloDone: the client's certificate when the server asked for one, the ClientKeyExchange, a
// CertificateVerify for a certificate that is not empty, the ChangeCipherSpec, and the Finished under the
// client's key. The certificate is empty when the client has no identity with a scheme that the server takes.
// The master secret comes before the CertificateVerify, because its session hash ends at the ClientKeyExchange.
function __client_flight12(c: Client, out: Out): Result[ClientRun, HandshakeError] {
  let Some(kx) = c.key_exchange else {
    return Err(Misuse("client key exchange"));
  };
  let share = __share12(c, kx.group)?;
  let pre_master: u8[] = [];
  match share.shared_secret(kx.public) {
    Ok(secret) => {
      pre_master = secret;
    },
    Err(e) => {
      return Err(KeyShare(e));
    }
  }
  let own = if c.requested { __own_scheme(c) } else { None };
  let flight: u8[] = [];
  if c.requested {
    flight = if own.is_some() { tls12.certificate(c.own_chain) } else { tls12.handshake_message(message.KindCertificate, [0 as u8, 0 as u8, 0 as u8]) };
  }
  flight = __cat(flight, tls12.client_key_exchange(share.public));
  let conn = Conn { ...c.conn, transcript: __join(c.conn.transcript, flight) };
  let master = tls12.master_secret(conn.suite.hash(), pre_master, true, __hash(conn), c.hello.random, c.server_random);
  let keyed = Client { ...c, conn: conn, master12: master };
  let Some(scheme) = own else {
    return __client_finish12(keyed, flight, out);
  };
  let ev = SignNeeded(Signing { scheme: scheme, signed: __copy(conn.transcript) });
  Ok(ClientRun { client: Client { ...keyed, state: Wait12Signature, own_scheme: Some(scheme), flight: flight }, out: Out { ...out, events: out.events.append(ev) } })
}

// The handshake messages `flight` of the client in plain records, the ChangeCipherSpec, and the Finished over
// the transcript under the client's key. The server's key waits for its ChangeCipherSpec.
function __client_finish12(c: Client, flight: u8[], out: Out): Result[ClientRun, HandshakeError] {
  let conn = c.conn;
  let h = conn.suite.hash();
  let keys = tls12.keys(conn.suite, c.master12, c.hello.random, c.server_random);
  let fin = tls12.handshake_message(message.KindFinished, tls12.verify_data(h, c.master12, "client finished", __hash(conn)));
  let plain = __write(conn, record.Handshake, flight)?;
  let ccs = __write(plain.conn, record.ChangeCipherSpec, [1 as u8])?;
  let sealed = __write(Conn { ...ccs.conn, write: keys.client, writing: ApplicationKeys, transcript: __join(ccs.conn.transcript, fin) }, record.Handshake, fin)?;
  let bytes = __cat(__cat(plain.bytes, ccs.bytes), sealed.bytes);
  let armed = Conn { ...sealed.conn, next_read: Some(keys.server) };
  Ok(ClientRun { client: Client { ...c, conn: armed, state: Wait12Finished, flight: [] }, out: Out { ...out, output: __join(out.output, bytes) } })
}

// The server's Finished, which must come under its key, over the transcript through the client's Finished.
function __server_finished12(c: Client, raw: message.Raw, out: Out): Result[ClientRun, HandshakeError] {
  if raw.kind != message.KindFinished || c.conn.reading == InitialKeys {
    return Err(OutOfOrder(raw.kind));
  }
  let got: u8[] = [];
  match tls12.finished(raw.bytes) {
    Ok(v) => {
      got = v;
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
  let want = tls12.verify_data(c.conn.suite.hash(), c.master12, "server finished", __hash(c.conn));
  if !crypto.consteq(got, want) {
    return Err(DecryptError);
  }
  let conn = Conn { ...c.conn, transcript: __join(c.conn.transcript, raw.bytes), reading: ApplicationKeys };
  Ok(ClientRun { client: Client { ...c, conn: conn, state: ClientConnected, master12: [] }, out: Out { ...out, events: out.events.append(Connected) } })
}
```

### `41 function __client_run(c: Client, wire: [u8], out: Out): Result[ClientStep, HandshakeError]`

```fern
<<41 function __client_run(c: Client, wire: [u8], out: Out): Result[ClientStep, HandshakeError]>>=
// Runs the held records, then the whole records of wire, each fragment copied once and opened where it sits;
// what the state leaves unread is held.
function __client_run(c: Client, wire: [u8], out: Out): Result[ClientStep, HandshakeError] {
  let whole = __whole(wire)?;
  let records = c.conn.held;
  let r = __client_drain(c, out)?;
  let i = 0;
  let at = 0;
  while !__client_parked(r.client.state) && (i < records.len() || at < whole) {
    let rec = __next_record(records, i, wire, at)?;
    if i < records.len() {
      i += 1;
    } else {
      at = record.record_end(wire, at);
    }
    let a = __absorb(r.client.conn, rec, __client_takes_ccs(r.client.state), r.client.state == ClientConnected, r.out)?;
    let state = r.client.state;
    if a.out.closed {
      // Before the handshake ends, a close_notify is an error.
      if state != ClientConnected {
        return Err(PeerAlert(alert.CloseNotify));
      }
      state = ClientClosed;
    }
    r = __client_drain(Client { ...r.client, conn: a.conn, state: state }, a.out)?;
  }
  let h = __held(r.client.conn.inbox, __rest(records, i), wire, at)?;
  Ok(__client_step(Client { ...r.client, conn: Conn { ...r.client.conn, held: h.held, inbox: h.inbox } }, r.out))
}

// The held record at i, copied so it is the open's own, or once they are run the whole record at wire[at].
function __next_record(records: record.Record[], i: i32, wire: [u8], at: i32): Result[record.Record, HandshakeError] {
  if i < records.len() {
    return Ok(records[i].owned());
  }
  match record.record_at(wire, at) {
    Ok(r) => {
      return Ok(r);
    },
    Err(e) => {
      return Err(Record(e));
    }
  }
}

function __rest(records: record.Record[], from: i32): record.Record[] {
  let out: record.Record[] = [];
  let i = from;
  while i < records.len() {
    out = out.append(records[i]);
    i += 1;
  }
  out
}

function __whole(wire: [u8]): Result[i32, HandshakeError] {
  match record.framed_end(wire) {
    Ok(n) => {
      return Ok(n);
    },
    Err(e) => {
      return Err(Record(e));
    }
  }
}

struct Held { held: record.Record[], inbox: u8[] }

// Holds rest and the records of wire[at:], and keeps a partial last record as the inbox; with no wire the inbox
// is left as it was.
function __held(inbox: u8[], rest: record.Record[], wire: [u8], at: i32): Result[Held, HandshakeError] {
  if wire.len() == 0 {
    return Ok(Held { held: rest, inbox: inbox });
  }
  if at == wire.len() {
    return Ok(Held { held: rest, inbox: [] });
  }
  match record.deframe(wire[at:wire.len()]) {
    Ok(d) => {
      let held = rest;
      for r in d.records {
        held = held.append(r);
      }
      return Ok(Held { held: held, inbox: d.rest });
    },
    Err(e) => {
      return Err(Record(e));
    }
  }
}

// The bytes a read runs: the partial record already held, then the input.
function __wire(c: Conn, input: [u8]): u8[] {
  __cat(__copy(c.inbox), input)
}
```

### `42 pub function (c: Client) read(input: [u8]): Result[ClientStep, HandshakeError]`

```fern
<<42 pub function (c: Client) read(input: [u8]): Result[ClientStep, HandshakeError]>>=
pub function (c: Client) read(input: [u8]): Result[ClientStep, HandshakeError] {
  if c.state == ClientClosed {
    return Err(Misuse("read after close"));
  }
  if c.conn.quic {
    return Err(Misuse("read under QUIC"));
  }
  if c.conn.inbox.len() == 0 {
    return __client_run(c, input, __out());
  }
  __client_run(c, __wire(c.conn, input), __out())
}

pub function (c: Client) read_crypto(level: KeyEpoch, bytes: [u8]): Result[ClientStep, HandshakeError] {
  if c.state == ClientClosed {
    return Err(Misuse("read_crypto after close"));
  }
  if !c.conn.quic {
    return Err(Misuse("read_crypto"));
  }
  if level != c.conn.reading {
    return Err(Level(level));
  }
  __client_run(Client { ...c, conn: Conn { ...c.conn, pending: __join(c.conn.pending, bytes) } }, [], __out())
}

pub function (c: Client) peer_extensions(): message.Extension[] {
  c.peer_extensions
}

pub function (c: Client) verdict(ok: bool): Result[ClientStep, HandshakeError] {
  if c.state != WaitVerdict && c.state != Wait12Verdict {
    return Err(Misuse("verdict"));
  }
  if !ok {
    return Err(BadCertificate);
  }
  if c.state == Wait12Verdict {
    return __client_run(Client { ...c, state: Wait12HelloDone }, [], __out());
  }
  __client_run(Client { ...c, state: WaitFinished }, [], __out())
}

pub function (c: Client) signature(sig: [u8]): Result[ClientStep, HandshakeError] {
  let Some(scheme) = c.own_scheme else {
    return Err(Misuse("signature"));
  };
  if c.state == Wait12Signature {
    let cv = tls12.certificate_verify(scheme, sig);
    let signed = Client { ...c, conn: Conn { ...c.conn, transcript: __join(c.conn.transcript, cv) } };
    let r12 = __client_finish12(signed, __cat(__copy(c.flight), cv), __out())?;
    return __client_run(r12.client, [], r12.out);
  }
  if c.state != WaitSignature {
    return Err(Misuse("signature"));
  }
  let cv = message.encode(message.CertificateVerifyMsg(message.CertificateVerify { scheme: scheme, signature: __copy(sig) }));
  let conn = Conn { ...c.conn, transcript: __join(c.conn.transcript, cv) };
  let r = __client_finish(c, conn, __cat(__copy(c.flight), cv), __out())?;
  __client_run(r.client, [], r.out)
}

pub function (c: Client) write(data: [u8]): Result[ClientStep, HandshakeError] {
  if c.state != ClientConnected {
    return Err(Misuse("write"));
  }
  let w = __write(c.conn, record.ApplicationData, data)?;
  Ok(__client_step(Client { ...c, conn: w.conn }, Out { ...__out(), output: w.bytes }))
}

pub function (c: Client) close(): Result[ClientStep, HandshakeError] {
  let w = __write(c.conn, record.Alert, [1 as u8, 0 as u8])?;
  Ok(__client_step(Client { ...c, conn: w.conn, state: ClientClosed }, Out { ...__out(), output: w.bytes }))
}

pub function (c: Client) alert(e: HandshakeError): u8[] {
  __alert_record(c.conn, e)
}

pub function (c: Client) connected(): bool {
  c.state == ClientConnected
}

pub function (c: Client) update_keys(request: bool): Result[ClientStep, HandshakeError] {
  if c.state != ClientConnected || c.conn.tls12 {
    return Err(Misuse("update_keys"));
  }
  let w = __update(c.conn, request)?;
  Ok(__client_step(Client { ...c, conn: w.conn }, Out { ...__out(), output: w.bytes }))
}

pub function (c: Client) offloaded(): bool {
  c.conn.kernel
}
```

### `43 pub struct ClientOffload`

```fern
<<43 pub struct ClientOffload>>=
pub struct ClientOffload { client: Client, keys: KernelKeys }
```

### `44 pub function (c: Client) offload(): Option[ClientOffload]`

```fern
<<44 pub function (c: Client) offload(): Option[ClientOffload]>>=
pub function (c: Client) offload(): Option[ClientOffload] {
  if c.state != ClientConnected || c.conn.tls12 {
    return None;
  }
  match __offload(c.conn) {
    Some(o) => {
      return Some(ClientOffload { client: Client { ...c, conn: o.conn }, keys: o.keys });
    },
    None => {}
  }
  None
}

pub function (c: Client) alpn(): string {
  c.alpn
}

pub function (c: Client) early_state(): EarlyData {
  c.early
}

pub function (c: Client) resumed(): bool {
  c.resumed
}

pub function (c: Client) cipher_suite(): keyschedule.CipherSuite {
  c.conn.suite
}

pub function (c: Client) resumption_psk(nonce: [u8]): Result[u8[], HandshakeError] {
  if c.res_master.len() == 0 {
    return Err(Misuse("resumption_psk"));
  }
  Ok(keyschedule.resumption_psk(c.conn.suite.hash(), c.res_master, nonce))
}

pub function (c: Client) save(): Result[u8[], HandshakeError] {
  if c.conn.quic {
    return Err(Misuse("save under QUIC"));
  }
  if c.conn.kernel {
    return Err(Misuse("save once offloaded"));
  }
  if c.conn.tls12 {
    return Err(Misuse("save of a TLS 1.2 session"));
  }
  if c.state != ClientConnected || c.conn.held.len() > 0 {
    return Err(Misuse("save"));
  }
  let out = __u32_to([1 as u8], c.conn.suite.code());
  out = __saved_direction(out, c.conn.read_secret, c.conn.read.seq);
  out = __saved_direction(out, c.conn.write_secret, c.conn.write.seq);
  out = __saved_field(out, c.conn.inbox);
  out = __saved_field(out, c.conn.pending);
  Ok(__saved_field(out, c.alpn.bytes()))
}

pub function client_restore(saved: [u8]): Result[Client, HandshakeError] {
  if saved.len() < 5 || saved[0] != 1 as u8 {
    return Err(Misuse("client_restore"));
  }
  let suite = keyschedule.Aes128GcmSha256;
  match keyschedule.cipher_suite(__u32_at(saved, 1)) {
    Some(s) => {
      suite = s;
    },
    None => {
      return Err(Misuse("client_restore"));
    }
  }
  let f = __saved_fields(saved, 5)?;
  let conn = Conn { ...__conn(), suite: suite, inbox: f[4], pending: f[5] };
  conn = __with_read(conn, f[0], ApplicationKeys);
  conn = __with_write(conn, f[2], ApplicationKeys);
  conn = Conn { ...conn, read: record.Protection { ...conn.read, seq: __u64_of(f[1]) }, write: record.Protection { ...conn.write, seq: __u64_of(f[3]) } };
  let none = message.ClientHello { random: [], session_id: [], cipher_suites: [], extensions: [] };
  let hs = keyschedule.HandshakeSecret { hash: suite.hash(), secret: [] };
  let share = keyshare.ClientShare { group: keyshare.X25519, public: [], scalar: [], decapsulation_key: [] };
  let alpn = "";
  match utf8.from_bytes(f[6]) {
    Ok(p) => {
      alpn = p;
    },
    Err(_) => {
      return Err(Misuse("client_restore"));
    }
  }
  Ok(Client { conn: conn, state: ClientConnected, hello: none, alpn_offered: [], share: share, more_shares: [], spare: [], retry_suite: 0, hs: hs, client_hs: [], server_hs: [], chain: [], alpn: alpn, requested: false, request_context: [], resume: None, resumed: false, res_master: [], own_chain: [], sign_schemes: [], request_schemes: [], own_scheme: None, flight: [], client_ap: [], server_ap: [], peer_extensions: [], tls12: false, suite12: 0, server_random: [], key_exchange: None, master12: [], early: NoEarlyData, stapled: [] })
}
```

### `45 function __u32_to(own out: u8[], v: i32): u8[]`

```fern
<<45 function __u32_to(own out: u8[], v: i32): u8[]>>=
function __u32_to(own out: u8[], v: i32): u8[] {
  out.append((v >> 24 & 255) as u8).append((v >> 16 & 255) as u8).append((v >> 8 & 255) as u8).append((v & 255) as u8)
}

function __u32_at(b: [u8], at: i32): i32 {
  b[at] as i32 << 24 | b[at + 1] as i32 << 16 | b[at + 2] as i32 << 8 | b[at + 3] as i32
}

function __saved_field(own out: u8[], b: [u8]): u8[] {
  __cat(__u32_to(out, b.len()), b)
}

function __saved_direction(own out: u8[], secret: [u8], seq: u64): u8[] {
  let s: u8[] = [];
  let i = 7;
  while i >= 0 {
    s = s.append((seq >> (8 * i) as u64 & 255 as u64) as u8);
    i -= 1;
  }
  __saved_field(__saved_field(out, secret), s)
}

function __u64_of(b: [u8]): u64 {
  let v = 0 as u64;
  for x in b {
    v = v << 8 as u64 | x as u64;
  }
  v
}

function __saved_fields(saved: [u8], from: i32): Result[u8[][], HandshakeError] {
  let out: u8[][] = [];
  let at = from;
  while at < saved.len() {
    if saved.len() - at < 4 {
      return Err(Misuse("client_restore"));
    }
    let n = __u32_at(saved, at);
    if n < 0 || n > saved.len() - at - 4 {
      return Err(Misuse("client_restore"));
    }
    out = out.append(__copy(saved[at + 4:at + 4 + n]));
    at = at + 4 + n;
  }
  if out.len() != 7 || out[1].len() != 8 || out[3].len() != 8 {
    return Err(Misuse("client_restore"));
  }
  Ok(out)
}
```

### `46 pub struct ServerConfig`

```fern
<<46 pub struct ServerConfig>>=
pub struct ServerConfig { chain: u8[][], schemes: sigscheme.SignatureScheme[], suites: keyschedule.CipherSuite[], groups: keyshare.Group[], alpn: string[], request_client_certificate: bool, quic: bool, extensions: message.Extension[], early_data: bool, ocsp_response: u8[] }
```

### `47 pub function server_config(chain: u8[][], schemes: sigscheme.SignatureScheme[]): ServerConfig`

```fern
<<47 pub function server_config(chain: u8[][], schemes: sigscheme.SignatureScheme[]): ServerConfig>>=
pub function server_config(chain: u8[][], schemes: sigscheme.SignatureScheme[]): ServerConfig {
  ServerConfig { chain: chain, schemes: schemes, suites: [keyschedule.Aes128GcmSha256, keyschedule.Aes256GcmSha384, keyschedule.ChaCha20Poly1305Sha256], groups: [keyshare.X25519MlKem768, keyshare.X25519, keyshare.Secp256r1, keyshare.Secp256r1MlKem768], alpn: [], request_client_certificate: false, quic: false, extensions: [], early_data: false, ocsp_response: [] }
}
```

### `48 const VERIFY_SCHEMES: sigscheme.SignatureScheme[]`

```fern
<<48 const VERIFY_SCHEMES: sigscheme.SignatureScheme[]>>=
const VERIFY_SCHEMES: sigscheme.SignatureScheme[] = [sigscheme.EcdsaSha256, sigscheme.EcdsaSha384, sigscheme.Ed25519, sigscheme.RsaPssSha256, sigscheme.RsaPssSha384, sigscheme.RsaPssSha512];

// The step of a server.
@derive(cmp.Eq)
enum ServerState {
  WaitClientHello,
  WaitResume,
  WaitFlightSignature,
  WaitClientCertificate,
  WaitClientVerify,
  WaitClientVerdict,
  WaitClientFinished,
  ServerConnected,
  ServerClosed,
}
```

### `49 pub function server_entropy(config: ServerConfig): i32`

```fern
<<49 pub function server_entropy(config: ServerConfig): i32>>=
pub function server_entropy(config: ServerConfig): i32 {
  let most = 0;
  for g in config.groups {
    if g.server_entropy() > most {
      most = g.server_entropy();
    }
  }
  32 + most
}
```

### `50 pub struct Server`

```fern
<<50 pub struct Server>>=
pub struct Server {
  conn: Conn,
  state: ServerState,
  config: ServerConfig,
  entropy: u8[],
  retry_group: i32,
  retry_suite: i32,
  scheme: Option[sigscheme.SignatureScheme],
  hs: keyschedule.HandshakeSecret,
  client_hs: u8[],
  server_hs: u8[],
  flight: u8[],
  server_name: string,
  alpn: string,
  parked: Option[message.Raw],
  resumed: bool,
  res_master: u8[],
  finished_hash: u8[],
  client_chain: u8[][],
  peer_extensions: message.Extension[],
  early: bool,
}

pub struct ServerStep { server: Server, output: u8[], data: u8[], events: Event[] }
```

### `51 function __server_step(s: Server, out: Out): ServerStep`

```fern
<<51 function __server_step(s: Server, out: Out): ServerStep>>=
function __server_step(s: Server, out: Out): ServerStep {
  let f = __flushed(s.conn, out);
  ServerStep { server: Server { ...s, conn: f.conn }, output: f.out.output, data: f.out.data, events: f.out.events }
}
```

### `52 pub function server_new(config: ServerConfig, entropy: [u8]): Result[Server, HandshakeError]`

```fern
<<52 pub function server_new(config: ServerConfig, entropy: [u8]): Result[Server, HandshakeError]>>=
pub function server_new(config: ServerConfig, entropy: [u8]): Result[Server, HandshakeError] {
  if config.chain.len() == 0 || config.schemes.len() == 0 || config.suites.len() == 0 || config.groups.len() == 0 {
    return Err(BadConfig("a server needs a certificate, a signature scheme, a suite and a group"));
  }
  if entropy.len() != server_entropy(config) {
    return Err(Entropy(entropy.len(), server_entropy(config)));
  }
  let hs = keyschedule.HandshakeSecret { hash: keyschedule.Sha256, secret: [] };
  Ok(Server { conn: __conn_for(config.quic), state: WaitClientHello, config: config, entropy: __copy(entropy), retry_group: 0, retry_suite: 0, scheme: None, hs: hs, client_hs: [], server_hs: [], flight: [], server_name: "", alpn: "", parked: None, resumed: false, res_master: [], finished_hash: [], client_chain: [], peer_extensions: [], early: false })
}
```

### `53 struct ServerRun`

```fern
<<53 struct ServerRun>>=
struct ServerRun { server: Server, out: Out }
```

### `54 function __ext(exts: message.Extension[], kind: message.ExtensionKind, what: string): Result[u8[], HandshakeError]`

```fern
<<54 function __ext(exts: message.Extension[], kind: message.ExtensionKind, what: string): Result[u8[], HandshakeError]>>=
function __ext(exts: message.Extension[], kind: message.ExtensionKind, what: string): Result[u8[], HandshakeError] {
  match message.find(exts, kind) {
    Some(d) => {
      return Ok(d);
    },
    None => {
      return Err(MissingExtension(what));
    }
  }
}

function __codes[T](r: Result[T[], message.MsgError]): Result[T[], HandshakeError] {
  match r {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}
```

### `55 struct Choice`

```fern
<<55 struct Choice>>=
struct Choice { group: keyshare.Group, key: u8[], retry: bool }
```

### `56 function __client_shares(h: message.ClientHello): Result[message.KeyShareEntry[], HandshakeError]`

```fern
<<56 function __client_shares(h: message.ClientHello): Result[message.KeyShareEntry[], HandshakeError]>>=
function __client_shares(h: message.ClientHello): Result[message.KeyShareEntry[], HandshakeError] {
  match message.key_shares(__ext(h.extensions, message.ExtKeyShare, "key_share")?) {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Message(e));
    }
  }
}

function __choose_share(s: Server, h: message.ClientHello): Result[Choice, HandshakeError] {
  let groups = __codes(message.supported_groups(__ext(h.extensions, message.ExtSupportedGroups, "supported_groups")?))?;
  let shares = __client_shares(h)?;
  let i = 0;
  while i < shares.len() {
    if !__has(groups, shares[i].group) {
      return Err(Illegal("key share for a group not in supported_groups"));
    }
    i += 1;
  }
  let g = 0;
  while g < s.config.groups.len() {
    let j = 0;
    while j < shares.len() {
      if shares[j].group == s.config.groups[g].code() {
        return Ok(Choice { group: s.config.groups[g], key: shares[j].key, retry: false });
      }
      j += 1;
    }
    g += 1;
  }
  __retry_choice(s, groups)
}

function __retry_choice(s: Server, groups: i32[]): Result[Choice, HandshakeError] {
  for want in s.config.groups {
    if __has(groups, want.code()) {
      return Ok(Choice { group: want, key: [], retry: true });
    }
  }
  Err(HandshakeFailure("no group in common"))
}

function __choose_alpn(s: Server, h: message.ClientHello): Result[string, HandshakeError] {
  match message.find(h.extensions, message.ExtAlpn) {
    Some(d) => {
      match message.alpn(d) {
        Ok(offered) => {
          if s.config.alpn.len() == 0 {
            return Ok("");
          }
          let i = 0;
          while i < s.config.alpn.len() {
            if __has_string(offered, s.config.alpn[i]) {
              return Ok(s.config.alpn[i]);
            }
            i += 1;
          }
          return Err(NoApplicationProtocol);
        },
        Err(e) => {
          return Err(Message(e));
        }
      }
    },
    None => {
      return Ok("");
    }
  }
}

function __server_name(h: message.ClientHello): Result[string, HandshakeError] {
  match message.find(h.extensions, message.ExtServerName) {
    Some(d) => {
      match message.server_name(d) {
        Ok(n) => {
          return Ok(n);
        },
        Err(e) => {
          return Err(Message(e));
        }
      }
    },
    None => {
      return Ok("");
    }
  }
}

function __as_client_hello(raw: message.Raw): Result[message.ClientHello, HandshakeError] {
  match __decode(raw)? {
    message.ClientHelloMsg(h) => {
      return Ok(h);
    },
    _ => {
      return Err(OutOfOrder(raw.kind));
    }
  }
}

function __offers_tls13(h: message.ClientHello): Result[bool, HandshakeError] {
  match message.find(h.extensions, message.ExtSupportedVersions) {
    Some(d) => {
      if __has(__codes(message.supported_versions(d))?, message.TLS13) {
        return Ok(true);
      }
    },
    None => {
      return Err(NotTls13);
    }
  }
  Err(NotTls13)
}

function __pick_suite(s: Server, h: message.ClientHello): Result[keyschedule.CipherSuite, HandshakeError] {
  let i = 0;
  while i < s.config.suites.len() {
    if __has(h.cipher_suites, s.config.suites[i].code()) {
      return Ok(s.config.suites[i]);
    }
    i += 1;
  }
  Err(HandshakeFailure("no cipher suite in common"))
}
```

### `57 function __pick_scheme(s: Server, h: message.ClientHello): Result[sigscheme.SignatureScheme, HandshakeError]`

```fern
<<57 function __pick_scheme(s: Server, h: message.ClientHello): Result[sigscheme.SignatureScheme, HandshakeError]>>=
function __pick_scheme(s: Server, h: message.ClientHello): Result[sigscheme.SignatureScheme, HandshakeError] {
  let schemes = __codes(message.signature_algorithms(__ext(h.extensions, message.ExtSignatureAlgorithms, "signature_algorithms")?))?;
  for scheme in s.config.schemes {
    if schemes.contains(scheme) {
      return Ok(scheme);
    }
  }
  Err(HandshakeFailure("no signature scheme in common"))
}

function __answer_share(s: Server, choice: Choice): Result[keyshare.ServerShare, HandshakeError] {
  match keyshare.server_share(choice.group, choice.key, s.entropy[32:32 + choice.group.server_entropy()]) {
    Ok(ss) => {
      return Ok(ss);
    },
    Err(e) => {
      return Err(KeyShare(e));
    }
  }
}

function __encrypted_extensions_msg(s: Server, alpn: string): u8[] {
  let ee: message.Extension[] = [];
  if alpn.len() > 0 {
    ee = ee.append(message.ext_alpn([alpn]));
  }
  if s.early {
    ee = ee.append(message.ext_early_data());
  }
  for extra in s.config.extensions {
    ee = ee.append(extra);
  }
  message.encode(message.EncryptedExtensions(ee))
}

function __server_flight(s: Server, alpn: string): u8[] {
  let out = __encrypted_extensions_msg(s, alpn);
  if s.config.request_client_certificate {
    out = __cat(out, message.encode(message.CertificateRequestMsg(message.CertificateRequest { context: [], extensions: [message.ext_signature_algorithms(VERIFY_SCHEMES)] })));
  }
  let entries: message.CertificateEntry[] = [];
  let i = 0;
  while i < s.config.chain.len() {
    // The leaf has the stapled OCSP response when the ClientHello asks for one.
    let exts: message.Extension[] = [];
    if i == 0 && s.config.ocsp_response.len() > 0 && message.asks_ocsp(message.find(s.peer_extensions, message.ExtStatusRequest).unwrap_or([])) {
      exts = [message.ext_certificate_status(s.config.ocsp_response)];
    }
    entries = entries.append(message.CertificateEntry { data: s.config.chain[i], extensions: exts });
    i += 1;
  }
  __cat(out, message.encode(message.CertificateMsg(message.Certificate { context: [], entries: entries })))
}
```

### `58 struct Negotiated`

```fern
<<58 struct Negotiated>>=
struct Negotiated { suite: keyschedule.CipherSuite, scheme: sigscheme.SignatureScheme, choice: Choice, alpn: string, name: string }
```

### `59 function __negotiate(s: Server, h: message.ClientHello): Result[Negotiated, HandshakeError]`

```fern
<<59 function __negotiate(s: Server, h: message.ClientHello): Result[Negotiated, HandshakeError]>>=
function __negotiate(s: Server, h: message.ClientHello): Result[Negotiated, HandshakeError] {
  __offers_tls13(h)?;
  Ok(Negotiated { suite: __pick_suite(s, h)?, scheme: __pick_scheme(s, h)?, choice: __choose_share(s, h)?, alpn: __choose_alpn(s, h)?, name: __server_name(h)? })
}

function __negotiated_terms(s: Server, h: message.ClientHello): Result[Negotiated, HandshakeError] {
  let n = __negotiate(s, h)?;
  if s.conn.quic {
    __quic_terms(h.extensions, n.alpn)?;
  }
  Ok(n)
}

function __client_hello(first: Server, raw: message.Raw, out: Out): Result[ServerRun, HandshakeError] {
  let h = __as_client_hello(raw)?;
  let s = Server { ...first, peer_extensions: h.extensions };
  let n = __negotiated_terms(s, h)?;
  if s.retry_group != 0 {
    __check_second_hello(s, n)?;
  } else if n.choice.retry {
    return __retry_request(s, raw, h, n, out);
  }
  match __offered_psks(h)? {
    Some(offer) => {
      let ev = ResumeOffered(Offer { identities: offer.identities, suite: n.suite, server_name: n.name });
      return Ok(ServerRun { server: Server { ...s, state: WaitResume, parked: Some(raw) }, out: Out { ...out, events: out.events.append(ev) } });
    },
    None => {}
  }
  __serve_hello(s, raw, h, n, [], 0, false, out)
}

function __offered_psks(h: message.ClientHello): Result[Option[message.OfferedPsks], HandshakeError] {
  match message.find(h.extensions, message.ExtPreSharedKey) {
    Some(d) => {
      if h.extensions[h.extensions.len() - 1].kind != message.ExtPreSharedKey {
        return Err(Illegal("pre_shared_key is not the last extension"));
      }
      let modes = __codes(message.psk_modes(__ext(h.extensions, message.ExtPskKeyExchangeModes, "psk_key_exchange_modes")?))?;
      if !__has(modes, 1) {
        return Err(HandshakeFailure("no psk_dhe_ke"));
      }
      match message.pre_shared_key(d) {
        Ok(o) => {
          return Ok(Some(o));
        },
        Err(e) => {
          return Err(Message(e));
        }
      }
    },
    None => {
      return Ok(None);
    }
  }
}

function __serve_hello(s: Server, raw: message.Raw, h: message.ClientHello, n: Negotiated, psk: [u8], index: i32, early: bool, out: Out): Result[ServerRun, HandshakeError] {
  let suite = n.suite;
  let share = __answer_share(s, n.choice)?;
  let exts = [message.ext_key_share(message.KeyShareEntry { group: n.choice.group.code(), key: share.public }), message.ext_selected_version(message.TLS13)];
  if psk.len() > 0 {
    exts = exts.append(message.ext_selected_psk(index));
  }
  let sh = message.ServerHello { random: __copy(s.entropy[0:32]), session_id: h.session_id, cipher_suite: suite.code(), extensions: exts };
  let sh_bytes = message.encode(message.ServerHelloMsg(sh));
  let conn = Conn { ...s.conn, suite: suite, transcript: __cat(__cat(__copy(s.conn.transcript), raw.bytes), sh_bytes) };
  __at_key_change(conn)?;
  let plain = __plain_out(conn, 0x0303, sh_bytes);
  conn = plain.conn;
  let output = __join(out.output, plain.bytes);
  if s.retry_group == 0 && !conn.quic {
    output = __compat_ccs(output, h);
  }
  let hs = keyschedule.early_secret(suite.hash(), psk).handshake_secret(share.shared_secret);
  let th = __hash(conn);
  let client_hs = hs.client_traffic(th);
  let server_hs = hs.server_traffic(th);
  conn = __with_write(__with_read(conn, client_hs, HandshakeKeys), server_hs, HandshakeKeys);
  let next = Server { ...s, conn: conn, scheme: Some(n.scheme), hs: hs, client_hs: client_hs, server_hs: server_hs, server_name: n.name, alpn: n.alpn, resumed: psk.len() > 0, early: early };
  let sent = Out { ...out, output: output };
  if early {
    let secret = keyschedule.early_secret(suite.hash(), psk).client_early_traffic(suite.hash().digest(raw.bytes));
    sent = Out { ...sent, events: sent.events.append(Secret(TrafficSecret { level: EarlyKeys, write: false, secret: secret })) };
  }
  if psk.len() > 0 {
    return __send_finished(next, [], __encrypted_extensions_msg(next, n.alpn), sent);
  }
  let flight = __server_flight(s, n.alpn);
  conn = Conn { ...conn, transcript: __join(conn.transcript, flight) };
  let ev = SignNeeded(Signing { scheme: n.scheme, signed: certificate_verify_content(true, __hash(conn)) });
  Ok(ServerRun { server: Server { ...next, conn: conn, state: WaitFlightSignature, flight: flight }, out: Out { ...sent, events: sent.events.append(ev) } })
}

function __send_finished(s: Server, before: [u8], tail: [u8], out: Out): Result[ServerRun, HandshakeError] {
  let h = s.conn.suite.hash();
  let conn = Conn { ...s.conn, transcript: __join(s.conn.transcript, tail) };
  let fin = message.encode(message.Finished(keyschedule.finished_verify_data(h, s.server_hs, __hash(conn))));
  conn = Conn { ...conn, transcript: __join(conn.transcript, fin) };
  let w = __write(conn, record.Handshake, __cat(__cat(__copy(before), tail), fin))?;
  let master = s.hs.master_secret();
  let finished_hash = __hash(w.conn);
  let next = __with_write(w.conn, master.server_traffic(finished_hash), ApplicationKeys);
  let state = WaitClientFinished;
  if s.config.request_client_certificate && !s.resumed {
    state = WaitClientCertificate;
  }
  Ok(ServerRun { server: Server { ...s, conn: next, state: state, flight: [], finished_hash: finished_hash }, out: Out { ...out, output: __join(out.output, w.bytes) } })
}

function __check_binder(s: Server, raw: message.Raw, h: message.ClientHello, suite: keyschedule.CipherSuite, c: Resumed): Result[bool, HandshakeError] {
  let offer = message.OfferedPsks { identities: [], binders: [] };
  match __offered_psks(h)? {
    Some(o) => {
      offer = o;
    },
    None => {
      return Err(Misuse("resume"));
    }
  }
  if c.index < 0 || c.index >= offer.identities.len() {
    return Err(Misuse("resume"));
  }
  let truncated: [u8] = raw.bytes[0:raw.bytes.len() - message.binders_length(offer.binders)];
  if !crypto.consteq(__binder(suite.hash(), c.psk, s.conn.transcript, truncated), offer.binders[c.index]) {
    return Err(DecryptError);
  }
  Ok(true)
}

function __compat_ccs(own output: u8[], h: message.ClientHello): u8[] {
  if h.session_id.len() > 0 {
    return __cat(output, [20 as u8, 3 as u8, 3 as u8, 0 as u8, 1 as u8, 1 as u8]);
  }
  output
}
```

### `60 function __retry_request(s: Server, raw: message.Raw, h: message.ClientHello, n: Negotiated, out: Out): Res...`

```fern
<<60 function __retry_request(s: Server, raw: message.Raw, h: message.ClientHello, n: Negotiated, out: Out): Res...>>=
function __retry_request(s: Server, raw: message.Raw, h: message.ClientHello, n: Negotiated, out: Out): Result[ServerRun, HandshakeError] {
  let hrr = message.ServerHello { random: message.retry_random(), session_id: h.session_id, cipher_suite: n.suite.code(), extensions: [message.ext_selected_version(message.TLS13), message.ext_retry_group(n.choice.group.code())] };
  let hrr_bytes = message.encode(message.ServerHelloMsg(hrr));
  let digest = n.suite.hash().digest(raw.bytes);
  let conn = Conn { ...s.conn, transcript: __cat(__cat([254 as u8, 0 as u8, 0 as u8, digest.len() as u8], digest), hrr_bytes) };
  __at_key_change(conn)?;
  let plain = __plain_out(conn, 0x0303, hrr_bytes);
  let output = __join(out.output, plain.bytes);
  if !conn.quic {
    output = __compat_ccs(output, h);
  }
  Ok(ServerRun { server: Server { ...s, conn: plain.conn, retry_group: n.choice.group.code(), retry_suite: n.suite.code() }, out: Out { ...out, output: output } })
}

function __check_second_hello(s: Server, n: Negotiated): Result[bool, HandshakeError] {
  if n.choice.retry || n.choice.group.code() != s.retry_group {
    return Err(Illegal("second ClientHello without the share asked for"));
  }
  if n.suite.code() != s.retry_suite {
    return Err(Illegal("second ClientHello changes the cipher suite"));
  }
  Ok(true)
}

function __client_finished(s: Server, raw: message.Raw, verify_data: u8[], out: Out): Result[ServerRun, HandshakeError] {
  let h = s.conn.suite.hash();
  if !keyschedule.verify_finished(h, s.client_hs, __hash(s.conn), verify_data) {
    return Err(DecryptError);
  }
  let conn = Conn { ...s.conn, transcript: __join(s.conn.transcript, raw.bytes) };
  __at_key_change(conn)?;
  let master = s.hs.master_secret();
  conn = __with_read(conn, master.client_traffic(s.finished_hash), ApplicationKeys);
  // The entropy and the handshake secrets have no use after this point.
  Ok(ServerRun { server: Server { ...s, conn: conn, state: ServerConnected, res_master: master.resumption(__hash(conn)), entropy: [], hs: keyschedule.HandshakeSecret { ...s.hs, secret: [] }, client_hs: [], server_hs: [] }, out: Out { ...out, events: out.events.append(Connected) } })
}

function __client_certificate(s: Server, raw: message.Raw, cert: message.Certificate, out: Out): Result[ServerRun, HandshakeError] {
  if cert.context.len() != 0 {
    return Err(Illegal("certificate_request_context"));
  }
  let conn = Conn { ...s.conn, transcript: __join(s.conn.transcript, raw.bytes) };
  if cert.entries.len() == 0 {
    let ev = VerifyClient(None);
    return Ok(ServerRun { server: Server { ...s, conn: conn, state: WaitClientVerdict }, out: Out { ...out, events: out.events.append(ev) } });
  }
  let chain: u8[][] = [];
  for e in cert.entries {
    chain = chain.append(e.data);
  }
  Ok(ServerRun { server: Server { ...s, conn: conn, state: WaitClientVerify, client_chain: chain }, out: out })
}

function __client_verify(s: Server, raw: message.Raw, v: message.CertificateVerify, out: Out): Result[ServerRun, HandshakeError] {
  if !VERIFY_SCHEMES.contains(v.scheme) {
    return Err(Illegal("signature scheme"));
  }
  let signed = certificate_verify_content(false, __hash(s.conn));
  let conn = Conn { ...s.conn, transcript: __join(s.conn.transcript, raw.bytes) };
  let ev = VerifyClient(Some(Verification { chain: s.client_chain, scheme: v.scheme, signed: signed, signature: v.signature, tls12: false, stapled: [] }));
  Ok(ServerRun { server: Server { ...s, conn: conn, state: WaitClientVerdict }, out: Out { ...out, events: out.events.append(ev) } })
}

function __server_message(s: Server, raw: message.Raw, out: Out): Result[ServerRun, HandshakeError] {
  if s.state == WaitClientHello {
    return __client_hello(s, raw, out);
  }
  let m = __decode(raw)?;
  if s.state == WaitClientCertificate || s.state == WaitClientVerify {
    return __client_auth_message(s, raw, m, out);
  }
  match m {
    message.Finished(verify_data) => {
      if s.state == WaitClientFinished {
        return __client_finished(s, raw, verify_data, out);
      }
    },
    message.KeyUpdate(request) => {
      if s.state == ServerConnected {
        let a = __key_update(s.conn, request, out)?;
        return Ok(ServerRun { server: Server { ...s, conn: a.conn }, out: a.out });
      }
    },
    _ => {
      return Err(OutOfOrder(raw.kind));
    }
  }
  Err(OutOfOrder(raw.kind))
}

function __client_auth_message(s: Server, raw: message.Raw, m: message.Message, out: Out): Result[ServerRun, HandshakeError] {
  match m {
    message.CertificateMsg(cert) => {
      if s.state == WaitClientCertificate {
        return __client_certificate(s, raw, cert, out);
      }
    },
    message.CertificateVerifyMsg(v) => {
      if s.state == WaitClientVerify {
        return __client_verify(s, raw, v, out);
      }
    },
    _ => {}
  }
  Err(OutOfOrder(raw.kind))
}

function __server_parked(state: ServerState): bool {
  match state {
    WaitResume | WaitFlightSignature | WaitClientVerdict | ServerClosed => true,
    WaitClientHello | WaitClientCertificate | WaitClientVerify | WaitClientFinished | ServerConnected => false,
  }
}

function __client_flight_due(state: ServerState): bool {
  match state {
    WaitClientCertificate | WaitClientVerify | WaitClientFinished => true,
    WaitClientHello | WaitResume | WaitFlightSignature | WaitClientVerdict | ServerConnected | ServerClosed => false,
  }
}

function __server_drain(s: Server, out: Out): Result[ServerRun, HandshakeError] {
  let server = s;
  while !__server_parked(server.state) {
    let n = __next(server.conn)?;
    let Some(raw) = n.raw else {
      break;
    };
    let r = __server_message(Server { ...server, conn: n.conn }, raw, out)?;
    server = r.server;
    out = r.out;
  }
  Ok(ServerRun { server: server, out: out })
}
```

### `61 function __server_run(s: Server, wire: [u8], out: Out): Result[ServerStep, HandshakeError]`

```fern
<<61 function __server_run(s: Server, wire: [u8], out: Out): Result[ServerStep, HandshakeError]>>=
function __server_run(s: Server, wire: [u8], out: Out): Result[ServerStep, HandshakeError] {
  let whole = __whole(wire)?;
  let records = s.conn.held;
  let r = __server_drain(s, out)?;
  let i = 0;
  let at = 0;
  while !__server_parked(r.server.state) && (i < records.len() || at < whole) {
    let rec = __next_record(records, i, wire, at)?;
    if i < records.len() {
      i += 1;
    } else {
      at = record.record_end(wire, at);
    }
    let ccs = __client_flight_due(r.server.state) || r.server.state == WaitClientHello && r.server.retry_group != 0;
    let a = __absorb(r.server.conn, rec, ccs, r.server.state == ServerConnected, r.out)?;
    let state = r.server.state;
    if a.out.closed {
      // Before the handshake ends, a close_notify is an error.
      if state != ServerConnected {
        return Err(PeerAlert(alert.CloseNotify));
      }
      state = ServerClosed;
    }
    r = __server_drain(Server { ...r.server, conn: a.conn, state: state }, a.out)?;
  }
  let h = __held(r.server.conn.inbox, __rest(records, i), wire, at)?;
  Ok(__server_step(Server { ...r.server, conn: Conn { ...r.server.conn, held: h.held, inbox: h.inbox } }, r.out))
}
```

### `62 pub function (s: Server) read(input: [u8]): Result[ServerStep, HandshakeError]`

```fern
<<62 pub function (s: Server) read(input: [u8]): Result[ServerStep, HandshakeError]>>=
pub function (s: Server) read(input: [u8]): Result[ServerStep, HandshakeError] {
  __server_read(s, input)
}

pub struct Refusal { error: HandshakeError, alert: u8[] }

// The alert is sealed under the write keys the read started with, kept apart so the read consumes the server alone.
pub function (s: Server) read_alerting(input: [u8]): Result[ServerStep, Refusal] {
  let keys = s.conn.write;
  let plain = s.conn.writing == InitialKeys || s.conn.kernel;
  let quic = s.conn.quic;
  match __server_read(s, input) {
    Ok(step) => {
      return Ok(step);
    },
    Err(e) => {
      return Err(Refusal { error: e, alert: __sealed_alert(keys, plain, quic, false, e) });
    }
  }
}

// The error of a record header that no record can have: a type that is not one, or a length over the limit.
// A caller that waits for the whole record asks this first, so that it does not wait for bytes that do not come.
pub function header_error(header: [u8]): Option[HandshakeError] {
  match record.framed_end(header) {
    Ok(_) => {
      return None;
    },
    Err(e) => {
      return Some(Record(e));
    }
  }
}

// header_error for a server, with the alert that it sends.
pub function (s: Server) header_refusal(header: [u8]): Option[Refusal] {
  if let Some(error) = header_error(header) {
    return Some(Refusal { error: error, alert: __sealed_alert(s.conn.write, s.conn.writing == InitialKeys || s.conn.kernel, s.conn.quic, false, error) });
  }
  None
}

function __server_read(s: Server, input: [u8]): Result[ServerStep, HandshakeError] {
  if s.state == ServerClosed {
    return Err(Misuse("read after close"));
  }
  if s.conn.quic {
    return Err(Misuse("read under QUIC"));
  }
  if s.conn.inbox.len() == 0 {
    return __server_run(s, input, __out());
  }
  __server_run(s, __wire(s.conn, input), __out())
}

pub function (s: Server) read_crypto(level: KeyEpoch, bytes: [u8]): Result[ServerStep, HandshakeError] {
  if s.state == ServerClosed {
    return Err(Misuse("read_crypto after close"));
  }
  if !s.conn.quic {
    return Err(Misuse("read_crypto"));
  }
  if level != s.conn.reading {
    return Err(Level(level));
  }
  __server_run(Server { ...s, conn: Conn { ...s.conn, pending: __join(s.conn.pending, bytes) } }, [], __out())
}

pub function (s: Server) peer_extensions(): message.Extension[] {
  s.peer_extensions
}

pub function (s: Server) signature(sig: [u8]): Result[ServerStep, HandshakeError] {
  let Some(scheme) = s.scheme else {
    return Err(Misuse("signature"));
  };
  if s.state != WaitFlightSignature {
    return Err(Misuse("signature"));
  }
  let cv = message.encode(message.CertificateVerifyMsg(message.CertificateVerify { scheme: scheme, signature: __copy(sig) }));
  let r = __send_finished(s, s.flight, cv, __out())?;
  __server_run(r.server, [], r.out)
}

pub function (s: Server) resume(choice: Option[Resumed]): Result[ServerStep, HandshakeError] {
  if s.state != WaitResume {
    return Err(Misuse("resume"));
  }
  let Some(raw) = s.parked else {
    return Err(Misuse("resume"));
  };
  let h = __as_client_hello(raw)?;
  let n = __negotiate(s, h)?;
  let server = Server { ...s, parked: None };
  match choice {
    Some(c) => {
      __check_binder(s, raw, h, n.suite, c)?;
      let known = Server { ...server, client_chain: c.client_chain };
      let r = __serve_hello(known, raw, h, n, c.psk, c.index, __takes_early(s, c, n.alpn, h), __out())?;
      return __server_run(r.server, [], r.out);
    },
    None => {
      let r = __serve_hello(server, raw, h, n, [], 0, false, __out())?;
      return __server_run(r.server, [], r.out);
    }
  }
}

// __takes_early says the server takes the early data the client offers:
// under QUIC, without a HelloRetryRequest, on the first PSK, with a ticket
// that allows it, for the same ALPN.
function __takes_early(s: Server, c: Resumed, alpn: string, h: message.ClientHello): bool {
  if !s.config.early_data || !s.conn.quic || s.retry_group != 0 {
    return false;
  }
  c.index == 0 && c.early && c.alpn == alpn && message.find(h.extensions, message.ExtEarlyData).is_some()
}

pub function (s: Server) verdict(ok: bool): Result[ServerStep, HandshakeError] {
  if s.state != WaitClientVerdict {
    return Err(Misuse("verdict"));
  }
  if !ok {
    return Err(BadCertificate);
  }
  __server_run(Server { ...s, state: WaitClientFinished }, [], __out())
}

pub function (s: Server) client_chain(): u8[][] {
  s.client_chain
}

pub function (s: Server) ticket(t: message.NewSessionTicket): Result[ServerStep, HandshakeError] {
  if s.state != ServerConnected {
    return Err(Misuse("ticket"));
  }
  let w = __write(s.conn, record.Handshake, message.encode(message.NewSessionTicketMsg(t)))?;
  Ok(__server_step(Server { ...s, conn: w.conn }, Out { ...__out(), output: w.bytes }))
}

// early_accepted says the server took the client's early data.
pub function (s: Server) early_accepted(): bool {
  s.early
}

pub function (s: Server) resumed(): bool {
  s.resumed
}

pub function (s: Server) cipher_suite(): keyschedule.CipherSuite {
  s.conn.suite
}

pub function (s: Server) resumption_psk(nonce: [u8]): Result[u8[], HandshakeError] {
  if s.res_master.len() == 0 {
    return Err(Misuse("resumption_psk"));
  }
  Ok(keyschedule.resumption_psk(s.conn.suite.hash(), s.res_master, nonce))
}

// buf holds the content at buf[FRAMED_HEAD:buf.len() - FRAMED_TAIL] with room around it, so one record is sealed
// where the content was written.
pub function (s: Server) write_framed(own buf: u8[]): Result[ServerStep, HandshakeError] {
  if s.state != ServerConnected {
    return Err(Misuse("write"));
  }
  let w = __write_framed(s.conn, buf)?;
  Ok(__server_step(Server { ...s, conn: w.conn }, Out { ...__out(), output: w.bytes }))
}

function __write_framed(c: Conn, own buf: u8[]): Result[Wrote, HandshakeError] {
  let n = buf.len() - record.FRAMED_HEAD - record.FRAMED_TAIL;
  if n < 0 {
    return Err(Record(record.EmptyFragment));
  }
  if c.quic || c.writing == InitialKeys || c.kernel || n == 0 || n > 16384 {
    return __write(c, record.ApplicationData, buf[record.FRAMED_HEAD:record.FRAMED_HEAD + n]);
  }
  match c.write.seal_framed(record.ApplicationData, buf) {
    Ok(s) => {
      return Ok(Wrote { conn: Conn { ...c, write: s.next }, bytes: s.record });
    },
    Err(e) => {
      return Err(Record(e));
    }
  }
}

pub function (s: Server) write(data: [u8]): Result[ServerStep, HandshakeError] {
  if s.state != ServerConnected {
    return Err(Misuse("write"));
  }
  let w = __write(s.conn, record.ApplicationData, data)?;
  Ok(__server_step(Server { ...s, conn: w.conn }, Out { ...__out(), output: w.bytes }))
}

pub function (s: Server) close(): Result[ServerStep, HandshakeError] {
  let w = __write(s.conn, record.Alert, [1 as u8, 0 as u8])?;
  Ok(__server_step(Server { ...s, conn: w.conn, state: ServerClosed }, Out { ...__out(), output: w.bytes }))
}

pub function (s: Server) alert(e: HandshakeError): u8[] {
  __alert_record(s.conn, e)
}

pub function (s: Server) connected(): bool {
  s.state == ServerConnected
}

pub function (s: Server) update_keys(request: bool): Result[ServerStep, HandshakeError] {
  if s.state != ServerConnected {
    return Err(Misuse("update_keys"));
  }
  let w = __update(s.conn, request)?;
  Ok(__server_step(Server { ...s, conn: w.conn }, Out { ...__out(), output: w.bytes }))
}

pub function (s: Server) offloaded(): bool {
  s.conn.kernel
}
```

### `63 pub struct ServerOffload`

```fern
<<63 pub struct ServerOffload>>=
pub struct ServerOffload { server: Server, keys: KernelKeys }
```

### `64 pub function (s: Server) offload(): Option[ServerOffload]`

```fern
<<64 pub function (s: Server) offload(): Option[ServerOffload]>>=
pub function (s: Server) offload(): Option[ServerOffload] {
  if s.state != ServerConnected {
    return None;
  }
  match __offload(s.conn) {
    Some(o) => {
      return Some(ServerOffload { server: Server { ...s, conn: o.conn }, keys: o.keys });
    },
    None => {}
  }
  None
}
```

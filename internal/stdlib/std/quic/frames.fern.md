# QUIC frames and variable-length integers

This module reads and writes QUIC frames and variable-length integers.

## Model

Wire helpers encode and decode QUIC frame fields. QUIC variable-length integers use one, two, four, or eight bytes with a two-bit size prefix.

## Contracts

A QUIC variable-length integer is at most 62 bits. Frame type determines the valid fields and whether a frame can appear in a packet context.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub const MAX_VARINT: i64>>

<<4 pub function varint_len(v: i64): i32>>

<<5 pub struct AckRange>>

<<6 pub function (e: FrameError) to_string(): string>>

<<7 impl error.Error for FrameError>>

<<8 pub function (e: FrameError) message(): string>>

<<9 function __bad(kind: i64, reason: string): FrameError>>

<<10 pub struct Reader>>

<<11 pub function reader(): Reader>>

<<12 pub function read(payload: u8[], at: i32): Result[(Frame, i32), FrameError]>>

<<13 function __frame(own r: Reader): Reader>>

<<14 function __stream_control(own r: Reader): Reader>>

<<15 function __close(own r: Reader): Reader>>

<<16 pub function encode(f: Frame): u8[]>>

<<17 function __put_rest(own out: u8[], f: Frame): u8[]>>

<<18 pub function put_stream_head(own out: u8[], stream: StreamId, offset: i64, len: i32, fin: bool): u8[]>>

<<19 function __put_ack(own out: u8[], a: Ack): u8[]>>

<<20 pub function (f: Frame) ack_eliciting(): bool>>

<<21 function __zero_rtt_ok(f: Frame): bool>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes QUIC frames and variable-length integers.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/int";
import "std/i64";
import "std/array";
import "std/option";
import "std/utf8";
import "std/tls/alert";
import "core/error";
import "core/cmp";
```

### `3 pub const MAX_VARINT: i64`

```fern
<<3 pub const MAX_VARINT: i64>>=
pub const MAX_VARINT: i64 = 4611686018427387903;

pub const PADDING: i64 = 0;

pub const PING: i64 = 1;

pub const ACK: i64 = 2;

pub const ACK_ECN: i64 = 3;

pub const RESET_STREAM: i64 = 4;

pub const STOP_SENDING: i64 = 5;

pub const CRYPTO: i64 = 6;

pub const NEW_TOKEN: i64 = 7;

pub const STREAM: i64 = 8;

pub const MAX_DATA: i64 = 16;

pub const MAX_STREAM_DATA: i64 = 17;

pub const MAX_STREAMS_BIDI: i64 = 18;

pub const MAX_STREAMS_UNI: i64 = 19;

pub const DATA_BLOCKED: i64 = 20;

pub const STREAM_DATA_BLOCKED: i64 = 21;

pub const STREAMS_BLOCKED_BIDI: i64 = 22;

pub const STREAMS_BLOCKED_UNI: i64 = 23;

pub const NEW_CONNECTION_ID: i64 = 24;

pub const RETIRE_CONNECTION_ID: i64 = 25;

pub const PATH_CHALLENGE: i64 = 26;

pub const PATH_RESPONSE: i64 = 27;

pub const CONNECTION_CLOSE: i64 = 28;

pub const CONNECTION_CLOSE_APP: i64 = 29;

pub const HANDSHAKE_DONE: i64 = 30;

/// Why QUIC itself ends a connection: the codes of RFC 9000 section 20.1.
/// `CryptoError` has the TLS alert of a handshake that fails. `Unlisted` is a
/// code that the RFC does not name.
@derive(cmp.Eq)
pub enum TransportError {
  NoError,
  InternalError,
  ConnectionRefused,
  FlowControlError,
  StreamLimitError,
  StreamStateError,
  FinalSizeError,
  FrameEncodingError,
  TransportParameterError,
  ConnectionIdLimitError,
  ProtocolViolation,
  InvalidToken,
  ApplicationError,
  CryptoBufferExceeded,
  KeyUpdateError,
  AeadLimitReached,
  NoViablePath,
  CryptoError(alert.Alert),
  Unlisted(i64),
}

/// The number of the error in a frame.
// A table with one row for each code.
// fern-lint: allow cyclomatic-complexity
pub function (e: TransportError) code(): i64 {
  match e {
    NoError => 0,
    InternalError => 1,
    ConnectionRefused => 2,
    FlowControlError => 3,
    StreamLimitError => 4,
    StreamStateError => 5,
    FinalSizeError => 6,
    FrameEncodingError => 7,
    TransportParameterError => 8,
    ConnectionIdLimitError => 9,
    ProtocolViolation => 10,
    InvalidToken => 11,
    ApplicationError => 12,
    CryptoBufferExceeded => 13,
    KeyUpdateError => 14,
    AeadLimitReached => 15,
    NoViablePath => 16,
    CryptoError(a) => 256 + a.code() as i64,
    Unlisted(n) => n,
  }
}

/// The name of the error, as RFC 9000 gives it.
// A table with one row for each code.
// fern-lint: allow cyclomatic-complexity
pub function (e: TransportError) message(): string {
  "quic: " + match e {
    NoError => "no error",
    InternalError => "internal error",
    ConnectionRefused => "connection refused",
    FlowControlError => "flow control error",
    StreamLimitError => "stream limit error",
    StreamStateError => "stream state error",
    FinalSizeError => "final size error",
    FrameEncodingError => "frame encoding error",
    TransportParameterError => "transport parameter error",
    ConnectionIdLimitError => "connection ID limit error",
    ProtocolViolation => "protocol violation",
    InvalidToken => "invalid token",
    ApplicationError => "application error",
    CryptoBufferExceeded => "crypto buffer exceeded",
    KeyUpdateError => "key update error",
    AeadLimitReached => "AEAD limit reached",
    NoViablePath => "no viable path",
    CryptoError(a) => "TLS alert " + a.code().to_string(),
    Unlisted(n) => "error " + n.to_string(),
  }
}

pub function (e: TransportError) to_string(): string {
  e.message()
}

impl error.Error for TransportError {}

impl cmp.Display for TransportError {}

/// The error that has the number `n` in a frame.
// A table with one row for each code.
// fern-lint: allow cyclomatic-complexity
pub function transport_error(n: i64): TransportError {
  match n {
    0 => NoError,
    1 => InternalError,
    2 => ConnectionRefused,
    3 => FlowControlError,
    4 => StreamLimitError,
    5 => StreamStateError,
    6 => FinalSizeError,
    7 => FrameEncodingError,
    8 => TransportParameterError,
    9 => ConnectionIdLimitError,
    10 => ProtocolViolation,
    11 => InvalidToken,
    12 => ApplicationError,
    13 => CryptoBufferExceeded,
    14 => KeyUpdateError,
    15 => AeadLimitReached,
    16 => NoViablePath,
    _ => if n >= 256 && n < 512 { CryptoError(alert.from_code((n - 256) as i32)) } else { Unlisted(n) },
  }
}

/// Why a connection closes. `TransportClose` is an error of QUIC.
/// `ApplicationClose` has a code of the protocol that QUIC carries.
@derive(cmp.Eq)
pub enum CloseCode { TransportClose(TransportError), ApplicationClose(i64) }

/// The number of the code in a CONNECTION_CLOSE frame.
pub function (c: CloseCode) code(): i64 {
  match c {
    TransportClose(e) => e.code(),
    ApplicationClose(n) => n,
  }
}

/// Whether the protocol that QUIC carries closed the connection.
pub function (c: CloseCode) from_app(): bool {
  match c {
    TransportClose(_) => false,
    ApplicationClose(_) => true,
  }
}

// The types of packet that carry frames (RFC 9000 section 12.4).
@derive(cmp.Eq)
pub enum PacketType { InitialPacket, ZeroRttPacket, HandshakePacket, OneRttPacket }
```

### `4 pub function varint_len(v: i64): i32`

```fern
<<4 pub function varint_len(v: i64): i32>>=
pub function varint_len(v: i64): i32 {
  if v < 64 {
    return 1;
  }
  if v < 16384 {
    return 2;
  }
  if v < 1073741824 {
    return 4;
  }
  8
}

pub function put_varint(own out: u8[], v: i64): u8[] {
  let n = varint_len(v);
  if n == 1 {
    return out.append(v as u8);
  }
  if n == 2 {
    return out.append((v >> 8 | 64) as u8).append((v & 255) as u8);
  }
  if n == 4 {
    return out.append((v >> 24 | 128) as u8).append((v >> 16 & 255) as u8).append((v >> 8 & 255) as u8).append((v & 255) as u8);
  }
  let i = 7;
  out = out.append((v >> 56 | 192) as u8);
  while i > 1 {
    i -= 1;
    out = out.append((v >> (i * 8) as i64 & 255) as u8);
  }
  out.append((v & 255) as u8)
}

pub function put_varint_n(own out: u8[], v: i64, n: i32): u8[] {
  let prefix: i64 = 0;
  if n == 2 {
    prefix = 64;
  } else if n == 4 {
    prefix = 128;
  } else if n == 8 {
    prefix = 192;
  }
  let i = n;
  while i > 0 {
    i -= 1;
    let b = v >> (i * 8) as i64 & 255;
    if i == n - 1 {
      b = b | prefix;
    }
    out = out.append(b as u8);
  }
  out
}

/// The integer at `at`, and the offset after it. `None` when the bytes end
/// before the integer does.
pub function varint_at(buf: [u8], at: i32): Option[(i64, i32)] {
  if at >= buf.len() {
    return None;
  }
  let first = buf[at] as i32;
  let n: i32 = 1 << (first >> 6);
  if at + n > buf.len() {
    return None;
  }
  let v = (first & 63) as i64;
  let i = 1;
  while i < n {
    v = v << 8 | buf[at + i] as i64;
    i += 1;
  }
  Some((v, at + n))
}
```

### `5 pub struct AckRange`

```fern
<<5 pub struct AckRange>>=
/// The name of a stream of a connection (RFC 9000 section 2.1). `number` is the
/// identifier that the frames carry. Bit 0 is set on a stream that the server
/// opens, and bit 1 on a unidirectional stream.
@derive(cmp.Eq)
pub struct StreamId { number: i64 }

/// Whether only the side that opened the stream sends on it.
pub function (id: StreamId) is_uni(): bool {
  (id.number & 2) != 0
}

/// The type of the stream: its two low bits.
pub function (id: StreamId) kind(): i32 {
  (id.number & 3) as i32
}

/// The place of the stream among the streams of its type, from 0.
pub function (id: StreamId) index(): i64 {
  id.number >> 2
}

/// The stream at place `index` among the streams of type `kind`.
pub function stream_at(kind: i32, index: i64): StreamId {
  StreamId { number: index * 4 + kind as i64 }
}

pub struct AckRange { low: i64, high: i64 }

pub struct Ecn { ect0: i64, ect1: i64, ce: i64 }

pub struct Ack { delay: i64, ranges: AckRange[], ecn: Option[Ecn] }

pub struct ResetStream { stream: StreamId, code: i64, final_size: i64 }

pub struct StreamData { stream: StreamId, offset: i64, data: u8[], fin: bool }

pub struct NewConnectionId { sequence: i64, retire_prior_to: i64, id: u8[], reset_token: u8[] }

pub struct ConnectionClose { code: CloseCode, frame_type: i64, reason: string }

pub enum Frame {
  Padding(i32),
  Ping,
  AckFrame(Ack),
  ResetStreamFrame(ResetStream),
  StopSending(StreamId, i64),
  Crypto(i64, u8[]),
  NewToken(u8[]),
  StreamFrame(StreamData),
  MaxData(i64),
  MaxStreamData(StreamId, i64),
  MaxStreams(bool, i64),
  DataBlocked(i64),
  StreamDataBlocked(StreamId, i64),
  StreamsBlocked(bool, i64),
  NewConnectionIdFrame(NewConnectionId),
  RetireConnectionId(i64),
  PathChallenge(u8[]),
  PathResponse(u8[]),
  ConnectionCloseFrame(ConnectionClose),
  HandshakeDone,
}

pub struct FrameError { code: TransportError, frame_type: i64, reason: string }
```

### `6 pub function (e: FrameError) to_string(): string`

```fern
<<6 pub function (e: FrameError) to_string(): string>>=
pub function (e: FrameError) to_string(): string {
  e.message()
}
```

### `7 impl error.Error for FrameError`

```fern
<<7 impl error.Error for FrameError>>=
impl error.Error for FrameError {}

impl cmp.Display for FrameError {}
```

### `8 pub function (e: FrameError) message(): string`

```fern
<<8 pub function (e: FrameError) message(): string>>=
pub function (e: FrameError) message(): string {
  "quic frame: error " + e.code.code().to_string() + " in frame type " + e.frame_type.to_string() + ": " + e.reason
}
```

### `9 function __bad(kind: i64, reason: string): FrameError`

```fern
<<9 function __bad(kind: i64, reason: string): FrameError>>=
function __bad(kind: i64, reason: string): FrameError {
  FrameError { code: FrameEncodingError, frame_type: kind, reason: reason }
}
```

### `10 pub struct Reader`

```fern
<<10 pub struct Reader>>=
// A Reader reads a payload's frames one at a time. A STREAM frame is left
// in `stream`, `offset`, `from`, `to` and `fin`, its data the payload's
// bytes from `from` to `to`; an ACK frame in `ack`, whose range list the
// next ACK reuses; any other frame in `frame`. `elicited` is whether any
// frame read since `started` elicits an ACK.
pub struct Reader {
  buf: u8[],
  at: i32,
  kind: i64,
  n: i64,
  bytes: u8[],
  frame: Frame,
  stream: StreamId,
  offset: i64,
  from: i32,
  to: i32,
  fin: bool,
  ack: Ack,
  elicited: bool,
  ok: bool,
  failed: Option[FrameError],
}
```

### `11 pub function reader(): Reader`

```fern
<<11 pub function reader(): Reader>>=
pub function reader(): Reader {
  __reader([], 0)
}

function __reader(payload: u8[], at: i32): Reader {
  Reader { buf: payload, at: at, kind: 0, n: 0, bytes: [], frame: Ping, stream: StreamId { number: 0 }, offset: 0, from: 0, to: 0, fin: false, ack: Ack { delay: 0, ranges: [], ecn: None }, elicited: false, ok: true, failed: None }
}

pub function (r: Reader) started(payload: u8[]): Reader {
  Reader { ...r, buf: payload, at: 0, kind: 0, elicited: false, ok: true, failed: None }
}

pub function (r: Reader) more(): bool {
  r.ok && r.at < r.buf.len()
}

pub function (r: Reader) next(): Reader {
  r = __frame(r);
  Reader { ...r, elicited: r.elicited || r.ok && r.eliciting() }
}

// done lets go of the payload and of the last frame's bytes.
pub function (r: Reader) done(): Reader {
  Reader { ...r, buf: [], bytes: [], frame: Ping }
}

pub function (r: Reader) is_stream(): bool {
  r.ok && r.kind >= STREAM && r.kind <= 15
}

pub function (r: Reader) is_ack(): bool {
  r.ok && (r.kind == ACK || r.kind == ACK_ECN)
}

// frame_read is the last frame read as a `Frame`.
pub function (r: Reader) frame_read(): Frame {
  if r.is_stream() {
    return StreamFrame(StreamData { stream: r.stream, offset: r.offset, data: __slice(r.buf, r.from, r.to), fin: r.fin });
  }
  if r.is_ack() {
    return AckFrame(r.ack);
  }
  r.frame
}

pub function (r: Reader) eliciting(): bool {
  if r.is_stream() {
    return true;
  }
  if r.is_ack() {
    return false;
  }
  r.frame.ack_eliciting()
}

pub function (r: Reader) permitted(packet: PacketType): bool {
  if r.is_stream() {
    return packet == OneRttPacket || packet == ZeroRttPacket;
  }
  if r.is_ack() {
    return packet != ZeroRttPacket;
  }
  r.frame.permitted(packet)
}

function __fail(own r: Reader, reason: string): Reader {
  Reader { ...r, ok: false, failed: Some(__bad(r.kind, reason)) }
}

function __int(own r: Reader, what: string): Reader {
  if !r.ok {
    return r;
  }
  let Some((v, end)) = varint_at(r.buf, r.at) else {
    return __fail(r, what + " cut short");
  };
  Reader { ...r, at: end, n: v }
}

function __take(own r: Reader, n: i64, what: string): Reader {
  r = __span(r, n, what);
  if !r.ok {
    return r;
  }
  let k = n as i32;
  Reader { ...r, at: r.at + k, bytes: __slice(r.buf, r.at, r.at + k) }
}

function __span(own r: Reader, n: i64, what: string): Reader {
  if !r.ok {
    return r;
  }
  if n < 0 || n > (r.buf.len() - r.at) as i64 {
    return __fail(r, what + " of " + n.to_string() + " bytes past the end of the packet");
  }
  r
}

function __done(own r: Reader, f: Frame): Reader {
  Reader { ...r, frame: f }
}
```

### `12 pub function read(payload: u8[], at: i32): Result[(Frame, i32), FrameError]`

```fern
<<12 pub function read(payload: u8[], at: i32): Result[(Frame, i32), FrameError]>>=
pub function read(payload: u8[], at: i32): Result[(Frame, i32), FrameError] {
  let r = __frame(__reader(payload, at));
  match r.failed {
    Some(e) => {
      return Err(e);
    },
    None => {}
  }
  Ok((r.frame_read(), r.at))
}

pub function read_all(payload: u8[]): Result[Frame[], FrameError] {
  if payload.len() == 0 {
    return Err(FrameError { code: ProtocolViolation, frame_type: 0, reason: "a packet with no frames" });
  }
  let r = __reader(payload, 0);
  let fs: Frame[] = [];
  while r.more() {
    r = __frame(r);
    if r.ok {
      fs = fs.append(r.frame_read());
    }
  }
  match r.failed {
    Some(e) => {
      return Err(e);
    },
    None => {}
  }
  Ok(fs)
}
```

### `13 function __frame(own r: Reader): Reader`

```fern
<<13 function __frame(own r: Reader): Reader>>=
function __frame(own r: Reader): Reader {
  let start = r.at;
  r = __int(Reader { ...r, kind: 0 }, "frame type");
  if !r.ok {
    return r;
  }
  r = Reader { ...r, kind: r.n };
  if r.kind == PADDING {
    return __padding(r, start);
  }
  if r.kind == PING {
    return __done(r, Ping);
  }
  if r.kind == HANDSHAKE_DONE {
    return __done(r, HandshakeDone);
  }
  if r.kind == ACK || r.kind == ACK_ECN {
    return __ack(r);
  }
  __carrying(r)
}

function __padding(own r: Reader, start: i32): Reader {
  let end = r.at;
  while end < r.buf.len() && r.buf[end] == 0 {
    end += 1;
  }
  __done(Reader { ...r, at: end }, Padding(end - start))
}

function __carrying(own r: Reader): Reader {
  if r.kind >= STREAM && r.kind <= 15 {
    return __stream(r);
  }
  if r.kind <= STOP_SENDING {
    return __stream_control(r);
  }
  if r.kind <= NEW_TOKEN {
    return __handshake_data(r);
  }
  if r.kind <= STREAMS_BLOCKED_UNI {
    return __limits(r);
  }
  __rest(r)
}

function __ack(own r: Reader): Reader {
  r = __int(r, "largest acknowledged");
  let largest = r.n;
  r = __int(r, "ack delay");
  let delay = r.n;
  r = __int(r, "ack range count");
  let count = r.n;
  r = __int(r, "first ack range");
  let first = r.n;
  if !r.ok {
    return r;
  }
  if first > largest {
    return __fail(r, "first ack range below packet 0");
  }
  r = Reader { ...r, ack: r.ack.__first(delay, largest - first, largest) };
  __ecn(__ack_ranges(r, count))
}

// __first starts the ACK over at one range, kept in the list's one slot
// when the last ACK had one range.
function (a: Ack) __first(delay: i64, low: i64, high: i64): Ack {
  if a.ranges.len() == 1 {
    return Ack { ...a, delay: delay, ranges: a.ranges.with(0, __spanned(a.ranges[0], low, high)), ecn: None };
  }
  Ack { ...a, delay: delay, ranges: [AckRange { low: low, high: high }], ecn: None }
}

function __spanned(r: AckRange, low: i64, high: i64): AckRange {
  AckRange { ...r, low: low, high: high }
}

function __ecn(own r: Reader): Reader {
  if !r.ok || r.kind == ACK {
    return r;
  }
  r = __int(r, "ECT(0) count");
  let e0 = r.n;
  r = __int(r, "ECT(1) count");
  let e1 = r.n;
  r = __int(r, "ECN-CE count");
  if !r.ok {
    return r;
  }
  Reader { ...r, ack: Ack { ...r.ack, ecn: Some(Ecn { ect0: e0, ect1: e1, ce: r.n }) } }
}

function __ack_ranges(own r: Reader, count: i64): Reader {
  for _ in 0..count {
    r = __int(r, "ack gap");
    let gap = r.n;
    r = __int(r, "ack range length");
    let len = r.n;
    if !r.ok {
      return r;
    }
    let high = r.ack.ranges[r.ack.ranges.len() - 1].low - gap - 2;
    if high < 0 || len > high {
      return __fail(r, "ack range below packet 0");
    }
    r = Reader { ...r, ack: Ack { ...r.ack, ranges: r.ack.ranges.append(AckRange { low: high - len, high: high }) } };
  }
  r
}

function __stream(own r: Reader): Reader {
  let kind = r.kind;
  r = __int(r, "stream id");
  let id = r.n;
  let offset: i64 = 0;
  if (kind & 4) != 0 {
    r = __int(r, "stream offset");
    offset = r.n;
  }
  let len = (r.buf.len() - r.at) as i64;
  if (kind & 2) != 0 {
    r = __int(r, "stream length");
    len = r.n;
  }
  if !r.ok {
    return r;
  }
  if offset + len > MAX_VARINT {
    return __fail(r, "stream data past 2^62-1");
  }
  r = __span(r, len, "stream data");
  if !r.ok {
    return r;
  }
  let to = r.at + len as i32;
  Reader { ...r, at: to, stream: StreamId { number: id }, offset: offset, from: r.at, to: to, fin: (kind & 1) != 0 }
}
```

### `14 function __stream_control(own r: Reader): Reader`

```fern
<<14 function __stream_control(own r: Reader): Reader>>=
function __stream_control(own r: Reader): Reader {
  r = __int(r, "stream id");
  let id = r.n;
  r = __int(r, "error code");
  let code = r.n;
  if r.kind == STOP_SENDING {
    if !r.ok {
      return r;
    }
    return __done(r, StopSending(StreamId { number: id }, code));
  }
  r = __int(r, "final size");
  if !r.ok {
    return r;
  }
  let size = r.n;
  __done(r, ResetStreamFrame(ResetStream { stream: StreamId { number: id }, code: code, final_size: size }))
}

function __handshake_data(own r: Reader): Reader {
  if r.kind == CRYPTO {
    r = __int(r, "crypto offset");
    let offset = r.n;
    r = __int(r, "crypto length");
    let len = r.n;
    if !r.ok {
      return r;
    }
    if offset + len > MAX_VARINT {
      return __fail(r, "crypto data past 2^62-1");
    }
    r = __take(r, len, "crypto data");
    if !r.ok {
      return r;
    }
    let data = r.bytes;
    return __done(r, Crypto(offset, data));
  }
  r = __int(r, "token length");
  if !r.ok {
    return r;
  }
  if r.n == 0 {
    return __fail(r, "an empty NEW_TOKEN");
  }
  let n = r.n;
  r = __take(r, n, "token");
  if !r.ok {
    return r;
  }
  let token = r.bytes;
  __done(r, NewToken(token))
}

function __limits(own r: Reader): Reader {
  r = __int(r, "value");
  if !r.ok {
    return r;
  }
  let v = r.n;
  if r.kind == MAX_DATA {
    return __done(r, MaxData(v));
  }
  if r.kind == DATA_BLOCKED {
    return __done(r, DataBlocked(v));
  }
  if r.kind == MAX_STREAM_DATA || r.kind == STREAM_DATA_BLOCKED {
    return __stream_limit(r, v);
  }
  __stream_count(r, v)
}

function __stream_limit(own r: Reader, id: i64): Reader {
  r = __int(r, "value");
  if !r.ok {
    return r;
  }
  let w = r.n;
  if r.kind == MAX_STREAM_DATA {
    return __done(r, MaxStreamData(StreamId { number: id }, w));
  }
  __done(r, StreamDataBlocked(StreamId { number: id }, w))
}

function __stream_count(own r: Reader, v: i64): Reader {
  if v > 1152921504606846976 {
    return __fail(r, "a stream count over 2^60");
  }
  let bidi = r.kind == MAX_STREAMS_BIDI || r.kind == STREAMS_BLOCKED_BIDI;
  if r.kind == MAX_STREAMS_BIDI || r.kind == MAX_STREAMS_UNI {
    return __done(r, MaxStreams(bidi, v));
  }
  __done(r, StreamsBlocked(bidi, v))
}

function __rest(own r: Reader): Reader {
  if r.kind == NEW_CONNECTION_ID {
    return __new_connection_id(r);
  }
  if r.kind == RETIRE_CONNECTION_ID {
    r = __int(r, "sequence number");
    if !r.ok {
      return r;
    }
    let seq = r.n;
    return __done(r, RetireConnectionId(seq));
  }
  if r.kind == PATH_CHALLENGE || r.kind == PATH_RESPONSE {
    return __path(r);
  }
  if r.kind == CONNECTION_CLOSE || r.kind == CONNECTION_CLOSE_APP {
    return __close(r);
  }
  __fail(r, "unknown frame type")
}

function __path(own r: Reader): Reader {
  r = __take(r, 8 as i64, "path data");
  if !r.ok {
    return r;
  }
  let data = r.bytes;
  if r.kind == PATH_CHALLENGE {
    return __done(r, PathChallenge(data));
  }
  __done(r, PathResponse(data))
}
```

### `15 function __close(own r: Reader): Reader`

```fern
<<15 function __close(own r: Reader): Reader>>=
function __close(own r: Reader): Reader {
  r = __int(r, "error code");
  let code = r.n;
  let frame_type: i64 = 0;
  if r.kind == CONNECTION_CLOSE {
    r = __int(r, "frame type");
    frame_type = r.n;
  }
  r = __int(r, "reason length");
  if !r.ok {
    return r;
  }
  let len = r.n;
  r = __take(r, len, "reason phrase");
  if !r.ok {
    return r;
  }
  let reason = utf8.from_bytes_lossy(r.bytes);
  let why = if r.kind == CONNECTION_CLOSE_APP { ApplicationClose(code) } else { TransportClose(transport_error(code)) };
  __done(r, ConnectionCloseFrame(ConnectionClose { code: why, frame_type: frame_type, reason: reason }))
}

function __new_connection_id(own r: Reader): Reader {
  r = __int(r, "sequence number");
  let seq = r.n;
  r = __int(r, "retire prior to");
  let prior = r.n;
  if !r.ok {
    return r;
  }
  if prior > seq {
    return __fail(r, "retire prior to " + prior.to_string() + " past sequence number " + seq.to_string());
  }
  if r.at >= r.buf.len() {
    return __fail(r, "connection id length cut short");
  }
  let n = r.buf[r.at] as i64;
  if n < 1 || n > 20 {
    return __fail(r, "a connection id of " + n.to_string() + " bytes");
  }
  r = __take(Reader { ...r, at: r.at + 1 }, n, "connection id");
  let id = r.bytes;
  r = __take(r, 16 as i64, "stateless reset token");
  if !r.ok {
    return r;
  }
  let token = r.bytes;
  __done(r, NewConnectionIdFrame(NewConnectionId { sequence: seq, retire_prior_to: prior, id: id, reset_token: token }))
}
```

### `16 pub function encode(f: Frame): u8[]`

```fern
<<16 pub function encode(f: Frame): u8[]>>=
pub function encode(f: Frame): u8[] {
  put(__alloc_empty(), f)
}

pub function put(own out: u8[], f: Frame): u8[] {
  match f {
    Padding(n) => {
      let i = 0;
      while i < n {
        out = out.append(0 as u8);
        i += 1;
      }
      return out;
    },
    Ping => {
      return out.append(1 as u8);
    },
    HandshakeDone => {
      return out.append(30 as u8);
    },
    AckFrame(a) => {
      return __put_ack(out, a);
    },
    StreamFrame(s) => {
      return put_stream_head(out, s.stream, s.offset, s.data.len(), s.fin).concat(s.data);
    },
    Crypto(offset, data) => {
      return put_varint(put_varint(put_varint(out, CRYPTO), offset), data.len() as i64).concat(data);
    },
    _ => {
      return __put_rest(out, f);
    }
  }
}
```

### `17 function __put_rest(own out: u8[], f: Frame): u8[]`

```fern
<<17 function __put_rest(own out: u8[], f: Frame): u8[]>>=
function __put_rest(own out: u8[], f: Frame): u8[] {
  match f {
    ResetStreamFrame(r) => {
      return put_varint(put_varint(put_varint(put_varint(out, RESET_STREAM), r.stream.number), r.code), r.final_size);
    },
    StopSending(id, code) => {
      return put_varint(put_varint(put_varint(out, STOP_SENDING), id.number), code);
    },
    NewToken(token) => {
      return put_varint(put_varint(out, NEW_TOKEN), token.len() as i64).concat(token);
    },
    MaxData(v) => {
      return put_varint(put_varint(out, MAX_DATA), v);
    },
    MaxStreamData(id, v) => {
      return put_varint(put_varint(put_varint(out, MAX_STREAM_DATA), id.number), v);
    },
    MaxStreams(bidi, v) => {
      return put_varint(put_varint(out, __pick(bidi, MAX_STREAMS_BIDI, MAX_STREAMS_UNI)), v);
    },
    DataBlocked(v) => {
      return put_varint(put_varint(out, DATA_BLOCKED), v);
    },
    StreamDataBlocked(id, v) => {
      return put_varint(put_varint(put_varint(out, STREAM_DATA_BLOCKED), id.number), v);
    },
    StreamsBlocked(bidi, v) => {
      return put_varint(put_varint(out, __pick(bidi, STREAMS_BLOCKED_BIDI, STREAMS_BLOCKED_UNI)), v);
    },
    _ => {
      return __put_ids(out, f);
    }
  }
}

function __put_ids(own out: u8[], f: Frame): u8[] {
  match f {
    NewConnectionIdFrame(n) => {
      out = put_varint(put_varint(put_varint(out, NEW_CONNECTION_ID), n.sequence), n.retire_prior_to);
      return out.append(n.id.len() as u8).concat(n.id).concat(n.reset_token);
    },
    RetireConnectionId(seq) => {
      return put_varint(put_varint(out, RETIRE_CONNECTION_ID), seq);
    },
    PathChallenge(data) => {
      return put_varint(out, PATH_CHALLENGE).concat(data);
    },
    PathResponse(data) => {
      return put_varint(out, PATH_RESPONSE).concat(data);
    },
    ConnectionCloseFrame(cc) => {
      let reason = cc.reason.bytes();
      out = match cc.code {
        ApplicationClose(n) => put_varint(put_varint(out, CONNECTION_CLOSE_APP), n),
        TransportClose(e) => put_varint(put_varint(put_varint(out, CONNECTION_CLOSE), e.code()), cc.frame_type),
      };
      return put_varint(out, reason.len() as i64).concat(reason);
    },
    _ => {
      return out;
    }
  }
}
```

### `18 pub function put_stream_head(own out: u8[], stream: StreamId, offset: i64, len: i32, fin: bool): u8[]`

```fern
<<18 pub function put_stream_head(own out: u8[], stream: StreamId, offset: i64, len: i32, fin: bool): u8[]>>=
pub function put_stream_head(own out: u8[], stream: StreamId, offset: i64, len: i32, fin: bool): u8[] {
  let kind = STREAM | 2;
  if offset > 0 {
    kind |= 4;
  }
  if fin {
    kind |= 1;
  }
  out = put_varint(put_varint(out, kind), stream.number);
  if offset > 0 {
    out = put_varint(out, offset);
  }
  put_varint(out, len as i64)
}

pub function stream_overhead(stream: StreamId, offset: i64, len: i32): i32 {
  let n = 1 + varint_len(stream.number) + varint_len(len as i64);
  if offset > 0 {
    n += varint_len(offset);
  }
  n
}
```

### `19 function __put_ack(own out: u8[], a: Ack): u8[]`

```fern
<<19 function __put_ack(own out: u8[], a: Ack): u8[]>>=
function __put_ack(own out: u8[], a: Ack): u8[] {
  let kind = ACK;
  if a.ecn.is_some() {
    kind = ACK_ECN;
  }
  out = __put_ack_ranges(out, kind, a.delay, a.ranges);
  match a.ecn {
    Some(e) => {
      return put_varint(put_varint(put_varint(out, e.ect0), e.ect1), e.ce);
    },
    None => {
      return out;
    }
  }
}
```

### `20 pub function (f: Frame) ack_eliciting(): bool`

```fern
<<20 pub function (f: Frame) ack_eliciting(): bool>>=
// put_ack writes an ACK frame without ECN counts, as put would write
// AckFrame(Ack { delay: delay, ranges: ranges, ecn: None }).
pub function put_ack(own out: u8[], delay: i64, ranges: AckRange[]): u8[] {
  __put_ack_ranges(out, ACK, delay, ranges)
}

// put_ack_ecn writes an ACK_ECN frame, as put would write
// AckFrame(Ack { delay: delay, ranges: ranges, ecn: Some(marks) }).
pub function put_ack_ecn(own out: u8[], delay: i64, ranges: AckRange[], marks: Ecn): u8[] {
  out = __put_ack_ranges(out, ACK_ECN, delay, ranges);
  put_varint(put_varint(put_varint(out, marks.ect0), marks.ect1), marks.ce)
}

function __put_ack_ranges(own out: u8[], kind: i64, delay: i64, ranges: AckRange[]): u8[] {
  let top = ranges[0];
  out = put_varint(put_varint(put_varint(put_varint(put_varint(out, kind), top.high), delay), (ranges.len() - 1) as i64), top.high - top.low);
  let i = 1;
  while i < ranges.len() {
    out = put_varint(put_varint(out, ranges[i - 1].low - ranges[i].high - 2), ranges[i].high - ranges[i].low);
    i += 1;
  }
  out
}

pub function (f: Frame) ack_eliciting(): bool {
  match f {
    AckFrame(_) => {
      return false;
    },
    Padding(_) => {
      return false;
    },
    ConnectionCloseFrame(_) => {
      return false;
    },
    _ => {
      return true;
    }
  }
}

pub function (f: Frame) permitted(packet: PacketType): bool {
  if packet == OneRttPacket {
    return true;
  }
  match f {
    Padding(_) => {
      return true;
    },
    Ping => {
      return true;
    },
    ConnectionCloseFrame(cc) => {
      return packet == ZeroRttPacket || !cc.code.from_app();
    },
    AckFrame(_) => {
      return packet != ZeroRttPacket;
    },
    Crypto(_, _) => {
      return packet != ZeroRttPacket;
    },
    _ => {
      return packet == ZeroRttPacket && __zero_rtt_ok(f);
    }
  }
}
```

### `21 function __zero_rtt_ok(f: Frame): bool`

```fern
<<21 function __zero_rtt_ok(f: Frame): bool>>=
function __zero_rtt_ok(f: Frame): bool {
  match f {
    HandshakeDone => {
      return false;
    },
    NewToken(_) => {
      return false;
    },
    PathResponse(_) => {
      return false;
    },
    RetireConnectionId(_) => {
      return false;
    },
    _ => {
      return true;
    }
  }
}

function __pick(cond: bool, a: i64, b: i64): i64 {
  if cond {
    return a;
  }
  b
}

function __alloc_empty(): u8[] {
  unsafe {
    let out = __alloc_u8(64);
    __arr_set_len(out, 0);
    return out;
  }
}

function __slice(buf: u8[], from: i32, to: i32): u8[] {
  __bytes_range(buf, from, to)
}
```

# HTTP/2 frame representations

This module reads and writes HTTP/2 frames under RFC 9113.

## Model

Frame helpers separate the fixed frame header from type-specific payloads. Public constants identify frame kinds and protocol limits. `ErrorCode` and `Setting` are the error codes and the settings.

## Contracts

Payload validation depends on frame kind, flags, and stream identifier. The nine-byte frame header carries the payload length separately from that payload.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub const DATA: i32>>

<<4 pub function preface(): u8[]>>

<<5 pub struct StreamId>>

<<6 pub function (e: FrameError) to_string(): string>>

<<7 impl error.Error for FrameError>>

<<8 pub function (e: FrameError) message(): string>>

<<9 function __connection(code: ErrorCode, reason: string): FrameError>>

<<10 pub enum Read>>

<<11 pub function read(buf: u8[], from: i32, max_frame: i32): Result[Read, FrameError]>>

<<12 function __frame(kind: i32, flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError]>>

<<13 function __setting(id: i32, value: i32): Result[Setting, FrameError]>>

<<14 pub function encode(f: Frame): u8[]>>

<<16 pub function header_into(own out: u8[], at: i32, kind: i32, flags: i32, stream: i32, len: i32): u8[]>>

<<17 pub const BLOCK_ROOM: i32>>

<<18 pub function headers_room(data_len: i32): u8[]>>

<<19 function __priority_bytes(p: Priority): u8[]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes HTTP/2 frames under RFC 9113.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/array";
import "std/option";
import "std/string";
import "core/error";
import "core/cmp";
```

### `3 pub const DATA: i32`

```fern
<<3 pub const DATA: i32>>=
pub const DATA: i32 = 0;

pub const HEADERS: i32 = 1;

pub const PRIORITY: i32 = 2;

pub const RST_STREAM: i32 = 3;

pub const SETTINGS: i32 = 4;

pub const PUSH_PROMISE: i32 = 5;

pub const PING: i32 = 6;

pub const GOAWAY: i32 = 7;

pub const WINDOW_UPDATE: i32 = 8;

pub const CONTINUATION: i32 = 9;

pub const MIN_FRAME_SIZE: i32 = 16384;

pub const MAX_FRAME_SIZE: i32 = 16777215;

pub const MAX_WINDOW: i32 = 2147483647;

pub const HEADER_LEN: i32 = 9;
```

### `4 pub function preface(): u8[]`

```fern
<<4 pub function preface(): u8[]>>=
pub function preface(): u8[] {
  "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n".bytes()
}
```

### `5 pub struct StreamId`

```fern
<<5 pub struct StreamId>>=
/// The name of a stream of a connection (RFC 9113 section 5.1.1). `number` is
/// the identifier that the frames carry. It is not 0, which names the
/// connection.
@derive(cmp.Eq)
pub struct StreamId { number: i32 }

/// Whether a client opened the stream. Its number is then odd.
pub function (id: StreamId) from_client(): bool {
  id.number % 2 != 0
}

// The stream that the number `n` of a frame names, or `None` for 0.
function __stream(n: i32): Option[StreamId] {
  if n == 0 { None } else { Some(StreamId { number: n }) }
}

// The number of `id` in a frame.
function __number(id: Option[StreamId]): i32 {
  match id {
    Some(s) => s.number,
    None => 0,
  }
}

/// The priority of a stream. `dependency` is `None` for a stream that depends
/// on no other stream.
pub struct Priority { exclusive: bool, dependency: Option[StreamId], weight: i32 }

/// Why a peer ends a stream or a connection: the codes of RFC 9113 section 7.
/// `Unlisted` is a code that the RFC does not name.
@derive(cmp.Eq)
pub enum ErrorCode {
  NoError,
  ProtocolError,
  InternalError,
  FlowControlError,
  SettingsTimeout,
  StreamClosed,
  FrameSizeError,
  RefusedStream,
  Cancel,
  CompressionError,
  ConnectError,
  EnhanceYourCalm,
  InadequateSecurity,
  Http11Required,
  Unlisted(i32),
}

/// The number of the code in a frame.
pub function (e: ErrorCode) code(): i32 {
  match e {
    NoError => 0,
    ProtocolError => 1,
    InternalError => 2,
    FlowControlError => 3,
    SettingsTimeout => 4,
    StreamClosed => 5,
    FrameSizeError => 6,
    RefusedStream => 7,
    Cancel => 8,
    CompressionError => 9,
    ConnectError => 10,
    EnhanceYourCalm => 11,
    InadequateSecurity => 12,
    Http11Required => 13,
    Unlisted(n) => n,
  }
}

/// The code that has the number `n` in a frame.
pub function error_code(n: i32): ErrorCode {
  match n {
    0 => NoError,
    1 => ProtocolError,
    2 => InternalError,
    3 => FlowControlError,
    4 => SettingsTimeout,
    5 => StreamClosed,
    6 => FrameSizeError,
    7 => RefusedStream,
    8 => Cancel,
    9 => CompressionError,
    10 => ConnectError,
    11 => EnhanceYourCalm,
    12 => InadequateSecurity,
    13 => Http11Required,
    _ => Unlisted(n),
  }
}

/// One setting of a SETTINGS frame. `OtherSetting` has the identifier and the
/// value of a setting that RFC 9113 does not name.
@derive(cmp.Eq)
pub enum Setting {
  HeaderTableSize(i32),
  EnablePush(bool),
  MaxConcurrentStreams(i32),
  InitialWindowSize(i32),
  MaxFrameSize(i32),
  MaxHeaderListSize(i32),
  OtherSetting(i32, i32),
}

/// The identifier and the value of the setting in a frame.
pub function (s: Setting) entry(): (i32, i32) {
  match s {
    HeaderTableSize(n) => (1, n),
    EnablePush(on) => (2, if on { 1 } else { 0 }),
    MaxConcurrentStreams(n) => (3, n),
    InitialWindowSize(n) => (4, n),
    MaxFrameSize(n) => (5, n),
    MaxHeaderListSize(n) => (6, n),
    OtherSetting(id, n) => (id, n),
  }
}

pub enum Frame {
  Data(DataFrame),
  Headers(HeadersFrame),
  PriorityFrame(StreamId, Priority),
  RstStream(StreamId, ErrorCode),
  Settings(bool, Setting[]),
  PushPromise(PushPromiseFrame),
  Ping(bool, u8[]),
  GoAway(GoAwayFrame),
  // The credit for the connection.
  ConnectionWindowUpdate(i32),
  // The credit for one stream.
  WindowUpdate(StreamId, i32),
  Continuation(StreamId, bool, u8[]),
  Unknown(UnknownFrame),
}

pub struct DataFrame { stream: StreamId, end_stream: bool, data: u8[], padding: i32 }

pub struct HeadersFrame { stream: StreamId, end_stream: bool, end_headers: bool, priority: Option[Priority], block: u8[], padding: i32 }

pub struct PushPromiseFrame { stream: StreamId, promised: StreamId, end_headers: bool, block: u8[] }

/// `last_stream` is the last stream that the sender processed, or `None` when it
/// processed none.
pub struct GoAwayFrame { last_stream: Option[StreamId], code: ErrorCode, debug: u8[] }

pub struct UnknownFrame { kind: i32, flags: i32, stream: Option[StreamId], payload: u8[] }

/// An error in a frame. `stream` is the stream that the error ends, or `None`
/// when it ends the connection.
pub struct FrameError { code: ErrorCode, stream: Option[StreamId], reason: string }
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
  let what = match e.stream {
    Some(id) => "stream " + id.number.to_string(),
    None => "connection",
  };
  "h2 frame: " + what + " error " + e.code.code().to_string() + ": " + e.reason
}
```

### `9 function __connection(code: ErrorCode, reason: string): FrameError`

```fern
<<9 function __connection(code: ErrorCode, reason: string): FrameError>>=
function __connection(code: ErrorCode, reason: string): FrameError {
  FrameError { code: code, stream: None, reason: reason }
}
```

### `10 pub enum Read`

```fern
<<10 pub enum Read>>=
pub enum Read { Got(Frame, i32), More }
```

### `11 pub function read(buf: u8[], from: i32, max_frame: i32): Result[Read, FrameError]`

```fern
<<11 pub function read(buf: u8[], from: i32, max_frame: i32): Result[Read, FrameError]>>=
pub function read(buf: u8[], from: i32, max_frame: i32): Result[Read, FrameError] {
  if buf.len() - from < HEADER_LEN {
    return Ok(More);
  }
  let len = __be24(buf, from);
  let kind = buf[from + 3] as i32;
  let flags = buf[from + 4] as i32;
  let stream = __be32(buf, from + 5) & MAX_WINDOW;
  if len > max_frame {
    return Err(__connection(FrameSizeError, "frame of " + len.to_string() + " bytes over the " + max_frame.to_string() + " allowed"));
  }
  if buf.len() - from - HEADER_LEN < len {
    return Ok(More);
  }
  let payload = __bytes_range(buf, from + HEADER_LEN, from + HEADER_LEN + len);
  Ok(Got(__frame(kind, flags, stream, payload)?, HEADER_LEN + len))
}

/// A HEADERS frame that has a full header block and no padding or priority.
/// `len` is the length of the block, which follows the frame header.
pub struct PlainHeaders { stream: StreamId, len: i32, end_stream: bool }

pub function plain_headers_at(buf: u8[], from: i32, max_frame: i32): Option[PlainHeaders] {
  if buf.len() - from < HEADER_LEN {
    return None;
  }
  let len = __be24(buf, from);
  let flags = buf[from + 4] as i32;
  if buf[from + 3] as i32 != HEADERS || len > max_frame || buf.len() - from - HEADER_LEN < len {
    return None;
  }
  let stream = __be32(buf, from + 5) & MAX_WINDOW;
  if (flags & 4) == 0 || (flags & 40) != 0 || stream == 0 {
    return None;
  }
  Some(PlainHeaders { stream: StreamId { number: stream }, len: len, end_stream: (flags & 1) != 0 })
}
```

### `12 function __frame(kind: i32, flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError]`

```fern
<<12 function __frame(kind: i32, flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError]>>=
function __frame(kind: i32, flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  if kind == DATA {
    return __data(flags, stream, payload);
  }
  if kind == HEADERS {
    return __headers(flags, stream, payload);
  }
  if kind == PRIORITY {
    return __priority_frame(stream, payload);
  }
  if kind == RST_STREAM {
    return __rst_stream(stream, payload);
  }
  if kind == SETTINGS {
    return __settings(flags, stream, payload);
  }
  __frame_rest(kind, flags, stream, payload)
}

function __frame_rest(kind: i32, flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  if kind == PUSH_PROMISE {
    return __push_promise(flags, stream, payload);
  }
  if kind == PING {
    return __ping(flags, stream, payload);
  }
  if kind == GOAWAY {
    return __goaway(stream, payload);
  }
  if kind == WINDOW_UPDATE {
    return __window_update(stream, payload);
  }
  if kind == CONTINUATION {
    return __continuation(flags, stream, payload);
  }
  Ok(Unknown(UnknownFrame { kind: kind, flags: flags, stream: __stream(stream), payload: payload }))
}

// The error of a frame of the kind `what` that names no stream.
function __no_stream(what: string): FrameError {
  __connection(ProtocolError, what + " on stream 0")
}

// A frame of the kind `what` applies to the connection, not to a stream.
function __on_connection(stream: i32, what: string): Option[FrameError] {
  if stream == 0 { None } else { Some(__connection(ProtocolError, what + " on stream " + stream.to_string())) }
}

function __unpadded(flags: i32, payload: u8[]): Result[u8[], FrameError] {
  if (flags & 8) == 0 {
    return Ok(payload);
  }
  if payload.len() == 0 {
    return Err(__connection(ProtocolError, "a PADDED frame with no pad length"));
  }
  let pad = payload[0] as i32;
  if pad >= payload.len() {
    return Err(__connection(ProtocolError, "padding of " + pad.to_string() + " bytes in a payload of " + payload.len().to_string()));
  }
  Ok(__bytes_range(payload, 1, payload.len() - pad))
}

function __data(flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  let Some(id) = __stream(stream) else {
    return Err(__no_stream("DATA"));
  };
  let n = payload.len();
  let body = __unpadded(flags, payload)?;
  Ok(Data(DataFrame { stream: id, end_stream: (flags & 1) != 0, padding: n - body.len(), data: body }))
}

function __headers(flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  let Some(id) = __stream(stream) else {
    return Err(__no_stream("HEADERS"));
  };
  let n = payload.len();
  let block = __unpadded(flags, payload)?;
  let padding = n - block.len();
  let priority: Option[Priority] = None;
  if (flags & 32) != 0 {
    if block.len() < 5 {
      return Err(__connection(FrameSizeError, "HEADERS with PRIORITY shorter than its priority"));
    }
    priority = Some(__priority(block, 0));
    block = __bytes_range(block, 5, block.len());
  }
  Ok(Headers(HeadersFrame { stream: id, end_stream: (flags & 1) != 0, end_headers: (flags & 4) != 0, priority: priority, block: block, padding: padding }))
}

function __priority(payload: u8[], at: i32): Priority {
  let word = __be32(payload, at);
  Priority { exclusive: word < 0, dependency: __stream(word & MAX_WINDOW), weight: payload[at + 4] as i32 + 1 }
}

function __priority_frame(stream: i32, payload: u8[]): Result[Frame, FrameError] {
  let Some(id) = __stream(stream) else {
    return Err(__no_stream("PRIORITY"));
  };
  if payload.len() != 5 {
    return Err(FrameError { code: FrameSizeError, stream: Some(id), reason: "PRIORITY of " + payload.len().to_string() + " bytes" });
  }
  Ok(PriorityFrame(id, __priority(payload, 0)))
}

function __rst_stream(stream: i32, payload: u8[]): Result[Frame, FrameError] {
  let Some(id) = __stream(stream) else {
    return Err(__no_stream("RST_STREAM"));
  };
  if payload.len() != 4 {
    return Err(__connection(FrameSizeError, "RST_STREAM of " + payload.len().to_string() + " bytes"));
  }
  Ok(RstStream(id, error_code(__be32(payload, 0))))
}

function __settings(flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  if let Some(e) = __on_connection(stream, "SETTINGS") {
    return Err(e);
  }
  let ack: bool = (flags & 1) != 0;
  if ack && payload.len() != 0 {
    return Err(__connection(FrameSizeError, "SETTINGS ACK with a payload"));
  }
  if payload.len() % 6 != 0 {
    return Err(__connection(FrameSizeError, "SETTINGS of " + payload.len().to_string() + " bytes"));
  }
  let settings: Setting[] = [];
  let at = 0;
  while at < payload.len() {
    settings = settings.append(__setting(payload[at] as i32 << 8 | payload[at + 1] as i32, __be32(payload, at + 2))?);
    at += 6;
  }
  Ok(Settings(ack, settings))
}
```

### `13 function __setting(id: i32, value: i32): Result[Setting, FrameError]`

```fern
<<13 function __setting(id: i32, value: i32): Result[Setting, FrameError]>>=
function __setting(id: i32, value: i32): Result[Setting, FrameError] {
  // A value above 2^31-1 is held as 2^31-1 in a setting with no upper limit.
  let most = if value < 0 { MAX_WINDOW } else { value };
  match id {
    1 => Ok(HeaderTableSize(most)),
    2 => match value {
      0 => Ok(EnablePush(false)),
      1 => Ok(EnablePush(true)),
      _ => Err(__connection(ProtocolError, "SETTINGS_ENABLE_PUSH of " + value.to_string())),
    },
    3 => Ok(MaxConcurrentStreams(most)),
    4 => if value < 0 { Err(__connection(FlowControlError, "SETTINGS_INITIAL_WINDOW_SIZE over 2^31-1")) } else { Ok(InitialWindowSize(value)) },
    5 => if value < MIN_FRAME_SIZE || value > MAX_FRAME_SIZE { Err(__connection(ProtocolError, "SETTINGS_MAX_FRAME_SIZE of " + value.to_string())) } else { Ok(MaxFrameSize(value)) },
    6 => Ok(MaxHeaderListSize(most)),
    _ => Ok(OtherSetting(id, most)),
  }
}

function __push_promise(flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  let Some(id) = __stream(stream) else {
    return Err(__no_stream("PUSH_PROMISE"));
  };
  let body = __unpadded(flags, payload)?;
  if body.len() < 4 {
    return Err(__connection(FrameSizeError, "PUSH_PROMISE shorter than its promised stream"));
  }
  let promised = __be32(body, 0) & MAX_WINDOW;
  Ok(PushPromise(PushPromiseFrame { stream: id, promised: StreamId { number: promised }, end_headers: (flags & 4) != 0, block: __bytes_range(body, 4, body.len()) }))
}

function __ping(flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  if let Some(e) = __on_connection(stream, "PING") {
    return Err(e);
  }
  if payload.len() != 8 {
    return Err(__connection(FrameSizeError, "PING of " + payload.len().to_string() + " bytes"));
  }
  Ok(Ping((flags & 1) != 0, payload))
}

function __goaway(stream: i32, payload: u8[]): Result[Frame, FrameError] {
  if let Some(e) = __on_connection(stream, "GOAWAY") {
    return Err(e);
  }
  if payload.len() < 8 {
    return Err(__connection(FrameSizeError, "GOAWAY of " + payload.len().to_string() + " bytes"));
  }
  Ok(GoAway(GoAwayFrame { last_stream: __stream(__be32(payload, 0) & MAX_WINDOW), code: error_code(__be32(payload, 4)), debug: __bytes_range(payload, 8, payload.len()) }))
}

function __window_update(stream: i32, payload: u8[]): Result[Frame, FrameError] {
  if payload.len() != 4 {
    return Err(__connection(FrameSizeError, "WINDOW_UPDATE of " + payload.len().to_string() + " bytes"));
  }
  let increment = __be32(payload, 0) & MAX_WINDOW;
  if increment == 0 {
    return Err(FrameError { code: ProtocolError, stream: __stream(stream), reason: "WINDOW_UPDATE of 0" });
  }
  Ok(if stream == 0 { ConnectionWindowUpdate(increment) } else { WindowUpdate(StreamId { number: stream }, increment) })
}

function __continuation(flags: i32, stream: i32, payload: u8[]): Result[Frame, FrameError] {
  let Some(id) = __stream(stream) else {
    return Err(__no_stream("CONTINUATION"));
  };
  Ok(Continuation(id, (flags & 4) != 0, payload))
}
```

### `14 pub function encode(f: Frame): u8[]`

```fern
<<14 pub function encode(f: Frame): u8[]>>=
// A table with one row for each frame.
// fern-lint: allow cyclomatic-complexity
pub function encode(f: Frame): u8[] {
  match f {
    Data(d) => data_bytes(d.stream, d.end_stream, d.data),
    Headers(h) => __encode_headers(h),
    PriorityFrame(id, p) => __framed(PRIORITY, 0, id.number, __priority_bytes(p)),
    RstStream(id, code) => __framed(RST_STREAM, 0, id.number, __be32_bytes([], code.code())),
    Settings(ack, settings) => __framed(SETTINGS, __flag(ack, 1), 0, __settings_bytes(settings)),
    PushPromise(p) => __framed(PUSH_PROMISE, __flag(p.end_headers, 4), p.stream.number, __be32_bytes([], p.promised.number).concat(p.block)),
    Ping(ack, data) => __framed(PING, __flag(ack, 1), 0, data),
    GoAway(g) => __framed(GOAWAY, 0, 0, __be32_bytes(__be32_bytes([], __number(g.last_stream)), g.code.code()).concat(g.debug)),
    ConnectionWindowUpdate(increment) => __framed(WINDOW_UPDATE, 0, 0, __be32_bytes([], increment)),
    WindowUpdate(id, increment) => __framed(WINDOW_UPDATE, 0, id.number, __be32_bytes([], increment)),
    Continuation(id, end_headers, block) => __framed(CONTINUATION, __flag(end_headers, 4), id.number, block),
    Unknown(u) => __framed(u.kind, u.flags, __number(u.stream), u.payload),
  }
}

function __encode_headers(h: HeadersFrame): u8[] {
  let flags = __flag(h.end_stream, 1) | __flag(h.end_headers, 4);
  match h.priority {
    Some(p) => {
      return __framed(HEADERS, flags | 32, h.stream.number, __priority_bytes(p).concat(h.block));
    },
    None => {
      return __framed(HEADERS, flags, h.stream.number, h.block);
    }
  }
}

function __flag(on: bool, bit: i32): i32 {
  if on {
    return bit;
  }
  0
}

function __framed(kind: i32, flags: i32, stream: i32, payload: u8[]): u8[] {
  let n = payload.len();
  let out = header_into(__alloc_u8(HEADER_LEN + n), 0, kind, flags, stream, n);
  if n == 0 {
    return out;
  }
  __bytes_into(out, HEADER_LEN, payload, 0, n)
}
```

### `16 pub function header_into(own out: u8[], at: i32, kind: i32, flags: i32, stream: i32, len: i32): u8[]`

```fern
<<16 pub function header_into(own out: u8[], at: i32, kind: i32, flags: i32, stream: i32, len: i32): u8[]>>=
pub function header_into(own out: u8[], at: i32, kind: i32, flags: i32, stream: i32, len: i32): u8[] {
  out = out.with(at, (len >> 16 & 255) as u8).with(at + 1, (len >> 8 & 255) as u8).with(at + 2, (len & 255) as u8).with(at + 3, kind as u8).with(at + 4, flags as u8);
  out.with(at + 5, (stream >> 24 & 255) as u8).with(at + 6, (stream >> 16 & 255) as u8).with(at + 7, (stream >> 8 & 255) as u8).with(at + 8, (stream & 255) as u8)
}
```

### `17 pub const BLOCK_ROOM: i32`

```fern
<<17 pub const BLOCK_ROOM: i32>>=
pub const BLOCK_ROOM: i32 = 128;
```

### `18 pub function headers_room(data_len: i32): u8[]`

```fern
<<18 pub function headers_room(data_len: i32): u8[]>>=
pub function headers_room(data_len: i32): u8[] {
  unsafe {
    let out = __alloc_u8(HEADER_LEN + BLOCK_ROOM + HEADER_LEN + data_len);
    __arr_set_len(out, HEADER_LEN);
    return out;
  }
}

// The DATA frame goes on by appends, which use the room headers_room left
// when the block still has it and grow the array when it does not.
pub function headers_data(own out: u8[], stream: StreamId, data: [u8], n: i32): u8[] {
  let block_len = out.len() - HEADER_LEN;
  if n == 0 {
    return header_into(out, 0, HEADERS, 5, stream.number, block_len);
  }
  out = header_into(out, 0, HEADERS, 4, stream.number, block_len);
  let at = out.len();
  let i = 0;
  while i < HEADER_LEN {
    out = out.append(0 as u8);
    i += 1;
  }
  out = header_into(out, at, DATA, 1, stream.number, n);
  i = 0;
  while i < n {
    out = out.append(data[i]);
    i += 1;
  }
  out
}

pub function headers_bytes(stream: StreamId, end_stream: bool, end_headers: bool, block: u8[]): u8[] {
  __framed(HEADERS, __flag(end_stream, 1) | __flag(end_headers, 4), stream.number, block)
}

pub function data_bytes(stream: StreamId, end_stream: bool, data: u8[]): u8[] {
  __framed(DATA, __flag(end_stream, 1), stream.number, data)
}
```

### `19 function __priority_bytes(p: Priority): u8[]`

```fern
<<19 function __priority_bytes(p: Priority): u8[]>>=
function __priority_bytes(p: Priority): u8[] {
  let out = __be32_bytes([], __number(p.dependency));
  if p.exclusive {
    out = out.with(0, (out[0] as i32 | 128) as u8);
  }
  out.append((p.weight - 1) as u8)
}

function __settings_bytes(settings: Setting[]): u8[] {
  let out: u8[] = [];
  for s in settings {
    let (id, value) = s.entry();
    out = __be32_bytes(out.append((id >> 8 & 255) as u8).append((id & 255) as u8), value);
  }
  out
}

function __be24(buf: u8[], at: i32): i32 {
  buf[at] as i32 << 16 | buf[at + 1] as i32 << 8 | buf[at + 2] as i32
}

function __be32(buf: u8[], at: i32): i32 {
  buf[at] as i32 << 24 | buf[at + 1] as i32 << 16 | buf[at + 2] as i32 << 8 | buf[at + 3] as i32
}

function __be32_bytes(out: u8[], v: i32): u8[] {
  out.append((v >> 24 & 255) as u8).append((v >> 16 & 255) as u8).append((v >> 8 & 255) as u8).append((v & 255) as u8)
}
```

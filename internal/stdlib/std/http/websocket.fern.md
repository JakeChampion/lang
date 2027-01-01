# WebSocket server sessions

This module implements WebSocket server sessions under RFC 6455.

## Model

A server session delivers text and binary messages through callbacks. A connection also exposes its negotiated protocol and output state.

## Contracts

A push producer can send events while the reader awaits client input. `flush` serializes concurrent writers.
The application must cancel its push producer when the connection closes.

`accept_with_push` attaches the producer as HTTP background work. The producer must await an open notification before its first flush.
A long-lived producer needs a suitable `serve.Config.background_deadline`. A zero deadline permits the full connection lifetime.

Message limits and output pressure have separate controls. Send results distinguish accepted data, backpressure, and dropped data. Upgrade errors retain their cause.

## Executable example

```fern test name=std-http-websocket-example
import "std/http/websocket";

function main(): i32 {
  // The key and the accept value of RFC 6455 section 1.3.
  if (websocket.accept_key("dGhlIHNhbXBsZSBub25jZQ==") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=") { return 1; }
  // A final text frame with no mask: the frame "Hello" of RFC 6455 section 5.7.
  let frame = websocket.frame(true, websocket.TextFrame, [72u8, 101u8, 108u8, 108u8, 111u8], []);
  if (frame != [129u8, 5u8, 72u8, 101u8, 108u8, 108u8, 111u8]) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub struct Options>>

<<4 pub function options(): Options>>

<<5 pub enum Message>>

<<6 pub function (e: UpgradeError) to_string(): string>>

<<7 impl error.Error for UpgradeError>>

<<8 pub function (e: UpgradeError) message(): string>>

<<9 impl http.ToResponse for UpgradeError>>

<<9a pub enum Opcode>>

<<10 pub function handlers(message: (Conn, Message)>>

<<11 pub struct Conn>>

<<12 pub function (c: Conn) send_text(s: string): SendResult>>

<<13 function __negotiated(req: HttpRequest, opts: Options): (i32, string)>>

<<14 pub function accept_key(key: string): string>>

<<15 function __frame(opcode: Opcode, payload: u8[]): u8[]>>

<<16 struct __Reading>>

<<17 function __run(i: i32, c: Conn, body: ByteStream, h: Handlers): Option[u8[]]>>

<<18 function __on_data(c: Conn, h: Handlers, r: __Reading, f: __Frame): (__Reading, bool)>>

<<19 function __utf8_lead(v: i32): (i32, i32, i32)>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module implements WebSocket server sessions under RFC 6455.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/builder";
import "std/http";
import "std/headers";
import "std/number_parse";
import "std/stream";
import "std/crypto";
import "std/base64";
import "std/string";
import "std/utf8";
import "std/array";
import "std/option";
import "std/result";
import "std/deflate";
import "core/error";
import "core/cmp";
```

### `3 pub struct Options`

```fern
<<3 pub struct Options>>=
pub struct Options { max_message: i32, backpressure: i32, max_backpressure: i32, protocols: string[], compression: bool }
```

### `4 pub function options(): Options`

```fern
<<4 pub function options(): Options>>=
pub function options(): Options {
  let none: string[] = [];
  Options { max_message: 1048576, backpressure: 65536, max_backpressure: 1048576, protocols: none, compression: false }
}
```

### `5 pub enum Message`

```fern
<<5 pub enum Message>>=
pub enum Message { Text(string), Binary(u8[]) }

pub enum SendResult { Sent, Backpressure, Dropped }

pub enum UpgradeError { NotWebSocket, WrongVersion, KeyMissing }
```

### `6 pub function (e: UpgradeError) to_string(): string`

```fern
<<6 pub function (e: UpgradeError) to_string(): string>>=
pub function (e: UpgradeError) to_string(): string {
  e.message()
}
```

### `7 impl error.Error for UpgradeError`

```fern
<<7 impl error.Error for UpgradeError>>=
impl error.Error for UpgradeError {}

impl cmp.Display for UpgradeError {}
```

### `8 pub function (e: UpgradeError) message(): string`

```fern
<<8 pub function (e: UpgradeError) message(): string>>=
pub function (e: UpgradeError) message(): string {
  match e {
    NotWebSocket => {
      return "websocket: the request is not an upgrade to websocket";
    },
    WrongVersion => {
      return "websocket: Sec-WebSocket-Version must be 13";
    },
    KeyMissing => {
      return "websocket: Sec-WebSocket-Key is missing or not 16 bytes in base64";
    }
  }
}
```

### `9 impl http.ToResponse for UpgradeError`

```fern
<<9 impl http.ToResponse for UpgradeError>>=
impl http.ToResponse for UpgradeError {
  function (self: UpgradeError) to_response(): HttpResponse {
    match self {
      KeyMissing => {
        return http.problem(400, "", self.message());
      },
      _ => {
        return http.problem(426, "", self.message()).with_header("Upgrade", "websocket").with_header("Sec-WebSocket-Version", "13");
      }
    }
  }
}

pub struct Handlers { open: (Conn) => (), message: (Conn, Message) => (), drain: (Conn) => (), close: (Conn, CloseCode, string) => () }
```

### `9a pub enum Opcode`

```fern
<<9a pub enum Opcode>>=
// The kind of a frame (RFC 6455 section 5.2).
@derive(cmp.Eq)
pub enum Opcode {
  Continuation,
  TextFrame,
  BinaryFrame,
  CloseFrame,
  PingFrame,
  PongFrame,
}

pub function (o: Opcode) code(): i32 {
  match o {
    Continuation => 0,
    TextFrame => 1,
    BinaryFrame => 2,
    CloseFrame => 8,
    PingFrame => 9,
    PongFrame => 10,
  }
}

function __opcode(n: i32): Option[Opcode] {
  match n {
    0 => Some(Continuation),
    1 => Some(TextFrame),
    2 => Some(BinaryFrame),
    8 => Some(CloseFrame),
    9 => Some(PingFrame),
    10 => Some(PongFrame),
    _ => None,
  }
}

function (o: Opcode) __is_control(): bool {
  match o {
    CloseFrame | PingFrame | PongFrame => true,
    Continuation | TextFrame | BinaryFrame => false,
  }
}

// Why a connection closes (RFC 6455 section 7.4). The peer never sends NoCode or AbnormalClosure: they tell the
// handler that the close frame had no code, or that no close frame came. AppCode holds a code from 3000 to 4999,
// which an application or a library defines. A close with another number in AppCode sends no code.
@derive(cmp.Eq)
pub enum CloseCode {
  NormalClosure,
  GoingAway,
  ProtocolFailure,
  UnsupportedData,
  NoCode,
  AbnormalClosure,
  InvalidPayload,
  PolicyViolation,
  MessageTooBig,
  MissingExtension,
  ServerFailure,
  ServiceRestart,
  TryAgainLater,
  BadGateway,
  AppCode(i32),
}

// A table with one row for each code.
// fern-lint: allow cyclomatic-complexity
pub function (c: CloseCode) code(): i32 {
  match c {
    NormalClosure => 1000,
    GoingAway => 1001,
    ProtocolFailure => 1002,
    UnsupportedData => 1003,
    NoCode => 1005,
    AbnormalClosure => 1006,
    InvalidPayload => 1007,
    PolicyViolation => 1008,
    MessageTooBig => 1009,
    MissingExtension => 1010,
    ServerFailure => 1011,
    ServiceRestart => 1012,
    TryAgainLater => 1013,
    BadGateway => 1014,
    AppCode(n) => n,
  }
}

// The close code that has the number n, or None when a close frame must not hold it.
// A table with one row for each code.
// fern-lint: allow cyclomatic-complexity
pub function close_code(n: i32): Option[CloseCode] {
  match n {
    1000 => Some(NormalClosure),
    1001 => Some(GoingAway),
    1002 => Some(ProtocolFailure),
    1003 => Some(UnsupportedData),
    1007 => Some(InvalidPayload),
    1008 => Some(PolicyViolation),
    1009 => Some(MessageTooBig),
    1010 => Some(MissingExtension),
    1011 => Some(ServerFailure),
    1012 => Some(ServiceRestart),
    1013 => Some(TryAgainLater),
    1014 => Some(BadGateway),
    _ => if n >= 3000 && n <= 4999 { Some(AppCode(n)) } else { None },
  }
}
```

### `10 pub function handlers(message: (Conn, Message)`

```fern
<<10 pub function handlers(message: (Conn, Message)>>=
pub function handlers(message: (Conn, Message) => ()): Handlers {
  Handlers { open: (c: Conn): () => {}, message: message, drain: (c: Conn): () => {}, close: (c: Conn, code: CloseCode, reason: string): () => {} }
}
```

### `11 pub struct Conn`

```fern
<<11 pub struct Conn>>=
// Closing: this side sent its close frame. Broken: a write failed.
@derive(cmp.Eq)
enum __State { Open, Closing, Broken }

pub struct Conn { protocol: string, path: string, window: i32, opts: Options, out: Cell[u8[]], state: Cell[__State], code: Cell[CloseCode], reason: Cell[string], pressured: Cell[bool], writing: Cell[bool], write: (u8[]) => i32 }
```

### `12 pub function (c: Conn) send_text(s: string): SendResult`

```fern
<<12 pub function (c: Conn) send_text(s: string): SendResult>>=
pub function (c: Conn) send_text(s: string): SendResult {
  __send(c, TextFrame, s.bytes())
}

pub function (c: Conn) send_binary(b: u8[]): SendResult {
  __send(c, BinaryFrame, b)
}

pub function (c: Conn) ping(payload: u8[]): SendResult {
  __send(c, PingFrame, payload.take(125))
}

pub function (c: Conn) close(code: CloseCode, reason: string): () {
  if c.state.get() != Open {
    return;
  }
  c.state.set(Closing);
  c.code.set(code);
  c.reason.set(reason);
  c.out.set(c.out.get().concat(__frame(CloseFrame, __close_payload(code, reason))));
}

pub function (c: Conn) is_open(): bool {
  c.state.get() == Open
}

pub function accept(req: HttpRequest, opts: Options, h: Handlers): Result[HttpResponse, UpgradeError] {
  __accept(req, opts, h, None)
}

pub function accept_with_push(req: HttpRequest, opts: Options, h: Handlers, push: (Conn) => ()): Result[HttpResponse, UpgradeError] {
  __accept(req, opts, h, Some(push))
}

function __accept(req: HttpRequest, opts: Options, h: Handlers, push: Option[(Conn) => ()]): Result[HttpResponse, UpgradeError] {
  if !__is_websocket(req) {
    return Err(NotWebSocket);
  }
  if !__version_13(req) {
    return Err(WrongVersion);
  }
  let key = req.headers.get("sec-websocket-key").unwrap_or("").trim();
  if !__key_ok(key) {
    return Err(KeyMissing);
  }
  let protocol = __protocol(req, opts);
  let deflated = __negotiated(req, opts);
  let conn = __conn(req, protocol, deflated.0, opts);
  let body = req.body;
  let resp = http.chunks(101, (i: i32): Option[u8[]] => __run(i, conn, body, h));
  resp = resp.with_header("Upgrade", "websocket").with_header("Sec-WebSocket-Accept", accept_key(key));
  if protocol.len() > 0 {
    resp = resp.with_header("Sec-WebSocket-Protocol", protocol);
  }
  if deflated.1.len() > 0 {
    resp = resp.with_header("Sec-WebSocket-Extensions", deflated.1);
  }
  if let Some(produce) = push {
    resp = resp.with_background((): () => produce(conn));
  }
  Ok(resp)
}
```

### `13 function __negotiated(req: HttpRequest, opts: Options): (i32, string)`

```fern
<<13 function __negotiated(req: HttpRequest, opts: Options): (i32, string)>>=
function __negotiated(req: HttpRequest, opts: Options): (i32, string) {
  if !opts.compression {
    return (0, "");
  }
  for v in req.headers.get_all("sec-websocket-extensions") {
    for offer in v.split(",") {
      let bits = __deflate_offer(offer);
      if bits > 0 {
        return (bits, "permessage-deflate; server_no_context_takeover; server_max_window_bits=" + bits.to_string());
      }
    }
  }
  (0, "")
}

function __deflate_offer(offer: string): i32 {
  let parts = offer.split(";");
  if parts.len() == 0 || parts[0].trim() != "permessage-deflate" {
    return 0;
  }
  let bits = 15;
  let seen: string[] = [];
  let i = 1;
  while i < parts.len() {
    let kv = parts[i].trim().split("=");
    let name = kv[0].trim();
    if name.len() == 0 || __seen(seen, name) {
      return 0;
    }
    seen = seen.append(name);
    bits = __deflate_param(name, kv, bits);
    if bits == 0 {
      return 0;
    }
    i += 1;
  }
  bits
}

function __seen(names: string[], name: string): bool {
  for n in names {
    if n == name {
      return true;
    }
  }
  false
}

function __window_value(v: string): i32 {
  match i32.from_text(v.trim().trim_chars("\"")) {
    Ok(n) => {
      if n < 8 || n > 15 {
        return 0;
      }
      return n;
    },
    Err(_) => {
      return 0;
    }
  }
}

function __deflate_param(name: string, kv: string[], bits: i32): i32 {
  if kv.len() > 2 {
    return 0;
  }
  let has_value = kv.len() == 2;
  if name == "server_no_context_takeover" || name == "client_no_context_takeover" {
    if has_value {
      return 0;
    }
    return bits;
  }
  if name == "client_max_window_bits" {
    if has_value && __window_value(kv[1]) == 0 {
      return 0;
    }
    return bits;
  }
  if name == "server_max_window_bits" && has_value {
    return __window_value(kv[1]);
  }
  0
}
```

### `14 pub function accept_key(key: string): string`

```fern
<<14 pub function accept_key(key: string): string>>=
pub function accept_key(key: string): string {
  base64.encode(crypto.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").as_bytes()))
}

pub function frame(fin: bool, opcode: Opcode, payload: u8[], mask: u8[]): u8[] {
  let b0 = opcode.code();
  if fin {
    b0 |= 128;
  }
  let out = [b0 as u8];
  let masked = 0;
  if mask.len() == 4 {
    masked = 128;
  }
  let n = payload.len();
  if n < 126 {
    out = out.append((masked | n) as u8);
  } else if n < 65536 {
    out = out.append((masked | 126) as u8).append((n >> 8) as u8).append((n & 255) as u8);
  } else {
    out = out.append((masked | 127) as u8).append(0 as u8).append(0 as u8).append(0 as u8).append(0 as u8);
    out = out.append((n >> 24 & 255) as u8).append((n >> 16 & 255) as u8).append((n >> 8 & 255) as u8).append((n & 255) as u8);
  }
  if mask.len() == 4 {
    return out.concat(mask).concat(__masked(payload, mask));
  }
  out.concat(payload)
}
```

### `15 function __frame(opcode: Opcode, payload: u8[]): u8[]`

```fern
<<15 function __frame(opcode: Opcode, payload: u8[]): u8[]>>=
function __frame(opcode: Opcode, payload: u8[]): u8[] {
  let none: u8[] = [];
  frame(true, opcode, payload, none)
}

function __frame_out(c: Conn, opcode: Opcode, payload: u8[]): u8[] {
  if c.window == 0 || opcode.__is_control() || payload.len() == 0 {
    return __frame(opcode, payload);
  }
  let packed = deflate.deflate_flushed(payload, c.window);
  let f = __frame(opcode, packed.take(packed.len() - 4));
  f.with(0, (f[0] as i32 | 64) as u8)
}

function __masked(payload: u8[], mask: u8[]): u8[] {
  let out: u8[] = [];
  let i = 0;
  while i < payload.len() {
    out = out.append((payload[i] as i32 ^ mask[i & 3] as i32) as u8);
    i += 1;
  }
  out
}

function __is_websocket(req: HttpRequest): bool {
  if req.method != "GET" {
    return false;
  }
  if !req.headers.get("upgrade").unwrap_or("").trim().eq_ignore_ascii_case("websocket") {
    return false;
  }
  for v in req.headers.get_all("connection") {
    for tok in v.split(",") {
      if tok.trim().eq_ignore_ascii_case("upgrade") {
        return true;
      }
    }
  }
  false
}

function __version_13(req: HttpRequest): bool {
  req.headers.get("sec-websocket-version").unwrap_or("").trim() == "13"
}

function __key_ok(key: string): bool {
  if key.len() != 24 {
    return false;
  }
  match base64.decode(key) {
    Ok(bs) => {
      return bs.len() == 16;
    },
    Err(_) => {
      return false;
    }
  }
}

function __protocol(req: HttpRequest, opts: Options): string {
  for v in req.headers.get_all("sec-websocket-protocol") {
    for tok in v.split(",") {
      let want = tok.trim();
      for have in opts.protocols {
        if want == have {
          return have;
        }
      }
    }
  }
  ""
}

function __conn(req: HttpRequest, protocol: string, window: i32, opts: Options): Conn {
  let none: u8[] = [];
  let write = (b: u8[]): i32 => -95;
  match req.body.source {
    Some(src) => {
      write = src.send;
    },
    None => {}
  }
  Conn { protocol: protocol, path: req.path, window: window, opts: opts, out: cell_new(none), state: cell_new(Open), code: cell_new(NoCode), reason: cell_new(""), pressured: cell_new(false), writing: cell_new(false), write: write }
}

function __send(c: Conn, opcode: Opcode, payload: u8[]): SendResult {
  if c.state.get() != Open {
    return Dropped;
  }
  let out = c.out.get();
  let f = __frame_out(c, opcode, payload);
  if out.len() + f.len() > c.opts.max_backpressure {
    return Dropped;
  }
  c.out.set(out.concat(f));
  if out.len() + f.len() > c.opts.backpressure {
    c.pressured.set(true);
    return Backpressure;
  }
  Sent
}

// Explicit flush supports writers that run while the reader awaits client input.
// One writer owns the transport until its entire queue drains.
pub function (c: Conn) flush(): SendResult {
  if c.writing.get() {
    return Backpressure;
  }
  c.writing.set(true);
  while c.out.get().len() > 0 {
    let bytes = c.out.get();
    c.out.set([] as u8[]);
    let send = c.write;
    if send(bytes) < 0 {
      c.writing.set(false);
      c.state.set(Broken);
      return Dropped;
    }
  }
  c.writing.set(false);
  Sent
}

function __flush(c: Conn, h: Handlers): bool {
  match c.flush() {
    Dropped => {
      return false;
    },
    Backpressure => {
      return true;
    },
    Sent => {}
  }
  if c.pressured.get() {
    c.pressured.set(false);
    let drain = h.drain;
    drain(c);
    return __flush(c, h);
  }
  true
}
```

### `16 struct __Reading`

```fern
<<16 struct __Reading>>=
// message is the opcode of the message whose fragments arrive, or None between messages.
struct __Reading { message: Option[Opcode], parts: builder.Builder, compressed: bool, need: i32, lo: i32, hi: i32, history: u8[], peer: Option[__Closed] }

struct __Closed { code: CloseCode, reason: string }

struct __Frame { fin: bool, opcode: Opcode, rsv1: bool, payload: u8[] }

enum __Read { FrameRead(__Frame), BytesEnded, Violation(CloseCode) }
```

### `17 function __run(i: i32, c: Conn, body: ByteStream, h: Handlers): Option[u8[]]`

```fern
<<17 function __run(i: i32, c: Conn, body: ByteStream, h: Handlers): Option[u8[]]>>=
function __run(i: i32, c: Conn, body: ByteStream, h: Handlers): Option[u8[]] {
  if i > 0 {
    return None;
  }
  let open = h.open;
  open(c);
  let none: u8[] = [];
  let r = __Reading { message: None, parts: builder.new(1024), compressed: false, need: 0, lo: 128, hi: 191, history: none, peer: None };
  let s = body;
  let going = __flush(c, h);
  while going {
    let step = __step(c, h, r, s);
    r = step.0;
    s = step.1;
    going = step.2;
  }
  let closed = h.close;
  let end = __ended(c, r);
  closed(c, end.code, end.reason);
  None
}

function __ended(c: Conn, r: __Reading): __Closed {
  if let Some(peer) = r.peer {
    return peer;
  }
  if c.state.get() == Closing {
    return __Closed { code: c.code.get(), reason: c.reason.get() };
  }
  __Closed { code: AbnormalClosure, reason: "" }
}

function __step(c: Conn, h: Handlers, r: __Reading, s: ByteStream): (__Reading, ByteStream, bool) {
  let read = __read_frame(s, c.opts.max_message, c.window > 0);
  s = read.1;
  match read.0 {
    FrameRead(f) => {
      let acted = __on_frame(c, h, r, f);
      let flushed = __flush(c, h);
      return (acted.0, s, acted.1 && flushed);
    },
    BytesEnded => {
      return (r, s, false);
    },
    Violation(code) => {
      c.close(code, "");
      let flushed = __flush(c, h);
      return (r, s, false);
    }
  }
}

function __on_frame(c: Conn, h: Handlers, r: __Reading, f: __Frame): (__Reading, bool) {
  match f.opcode {
    PingFrame => {
      let pong = __frame(PongFrame, f.payload);
      c.out.set(c.out.get().concat(pong));
      (r, true)
    },
    PongFrame => (r, true),
    CloseFrame => __on_close(c, r, f.payload),
    Continuation | TextFrame | BinaryFrame => __on_data(c, h, r, f),
  }
}

function __on_close(c: Conn, r: __Reading, payload: u8[]): (__Reading, bool) {
  match __parse_close(payload) {
    Ok(peer) => {
      let echo = if peer.code == NoCode { NormalClosure } else { peer.code };
      c.close(echo, "");
      return (__Reading { ...r, peer: Some(peer) }, false);
    },
    Err(code) => {
      return __violated(c, r, code);
    }
  }
}

function __parse_close(payload: u8[]): Result[__Closed, CloseCode] {
  if payload.len() == 0 {
    return Ok(__Closed { code: NoCode, reason: "" });
  }
  if payload.len() == 1 {
    return Err(ProtocolFailure);
  }
  let Some(code) = close_code(payload[0] as i32 * 256 + payload[1] as i32) else {
    return Err(ProtocolFailure);
  };
  match utf8.from_bytes(payload.slice(2, payload.len())) {
    Ok(reason) => Ok(__Closed { code: code, reason: reason }),
    Err(_) => Err(InvalidPayload),
  }
}

function __close_payload(code: CloseCode, reason: string): u8[] {
  let n = code.code();
  if close_code(n).is_none() {
    return [];
  }
  let cut = utf8.floor_char_boundary(reason, 123);
  [(n >> 8) as u8, (n & 255) as u8].concat(reason.bytes().take(cut))
}
```

### `18 function __on_data(c: Conn, h: Handlers, r: __Reading, f: __Frame): (__Reading, bool)`

```fern
<<18 function __on_data(c: Conn, h: Handlers, r: __Reading, f: __Frame): (__Reading, bool)>>=
function __on_data(c: Conn, h: Handlers, r: __Reading, f: __Frame): (__Reading, bool) {
  let Some(opcode) = __message_opcode(r, f) else {
    return __violated(c, r, ProtocolFailure);
  };
  if r.parts.len() + f.payload.len() > c.opts.max_message {
    return __violated(c, r, MessageTooBig);
  }
  r.parts.push_bytes_range(f.payload, 0, f.payload.len());
  let next = __Reading { ...r, message: Some(opcode), compressed: r.compressed || f.rsv1 };
  if opcode == TextFrame && !next.compressed {
    let checked = __text_checked(next, f);
    next = checked.0;
    if !checked.1 {
      return __violated(c, r, InvalidPayload);
    }
  }
  if !f.fin {
    return (next, true);
  }
  __message_done(c, h, next, opcode)
}

function __message_done(c: Conn, h: Handlers, r: __Reading, opcode: Opcode): (__Reading, bool) {
  let data = r.parts.take_bytes();
  let history = r.history;
  if r.compressed {
    match __inflated(c, history, data) {
      Ok(out) => {
        data = out;
      },
      Err(code) => {
        return __violated(c, r, code);
      }
    }
    history = history.concat(data).take_last(32768);
    if opcode == TextFrame && utf8.from_bytes(data).is_err() {
      return __violated(c, r, InvalidPayload);
    }
  }
  if c.state.get() == Open {
    __deliver(c, h, opcode, data);
  }
  (__Reading { ...r, message: None, compressed: false, need: 0, lo: 128, hi: 191, history: history }, true)
}

function __inflated(c: Conn, history: u8[], parts: u8[]): Result[u8[], CloseCode] {
  let closed = parts.concat([0 as u8, 0 as u8, 255 as u8, 255 as u8, 1 as u8, 0 as u8, 0 as u8, 255 as u8, 255 as u8]);
  match deflate.inflate_after(history, closed, c.opts.max_message) {
    Ok(got) => {
      return Ok(got.out);
    },
    Err(e) => {
      match e {
        deflate.OutputLimit => {
          return Err(MessageTooBig);
        },
        _ => {
          return Err(InvalidPayload);
        }
      }
    }
  }
}

// The opcode of the message that f belongs to. A first fragment must not come inside a message, and a
// continuation must come inside one.
function __message_opcode(r: __Reading, f: __Frame): Option[Opcode] {
  if f.opcode == Continuation {
    return r.message;
  }
  if r.message.is_some() { None } else { Some(f.opcode) }
}

function __text_checked(r: __Reading, f: __Frame): (__Reading, bool) {
  let checked: (__Reading, bool) = __utf8_feed(r, f.payload);
  if !checked.1 {
    return (r, false);
  }
  if f.fin && checked.0.need != 0 {
    return (r, false);
  }
  checked
}

function __deliver(c: Conn, h: Handlers, opcode: Opcode, parts: u8[]): () {
  let message: (Conn, Message) => () = h.message;
  if opcode == TextFrame {
    message(c, Text(utf8.from_bytes_lossy(parts)));
    return;
  }
  message(c, Binary(parts));
}

function __violated(c: Conn, r: __Reading, code: CloseCode): (__Reading, bool) {
  c.close(code, "");
  (r, false)
}

function __utf8_feed(r: __Reading, bytes: u8[]): (__Reading, bool) {
  let need = r.need;
  let lo = r.lo;
  let hi = r.hi;
  for b in bytes {
    let v = b as i32;
    if need > 0 {
      if v < lo || v > hi {
        return (r, false);
      }
      need -= 1;
      lo = 128;
      hi = 191;
    } else {
      let lead: (i32, i32, i32) = __utf8_lead(v);
      if lead.0 < 0 {
        return (r, false);
      }
      need = lead.0;
      lo = lead.1;
      hi = lead.2;
    }
  }
  (__Reading { ...r, need: need, lo: lo, hi: hi }, true)
}
```

### `19 function __utf8_lead(v: i32): (i32, i32, i32)`

```fern
<<19 function __utf8_lead(v: i32): (i32, i32, i32)>>=
function __utf8_lead(v: i32): (i32, i32, i32) {
  if v < 128 {
    return (0, 128, 191);
  }
  if v >= 194 && v <= 223 {
    return (1, 128, 191);
  }
  if v >= 224 && v <= 239 {
    return (2, __utf8_lo(v, 224, 160), __utf8_hi(v, 237, 159));
  }
  if v >= 240 && v <= 244 {
    return (3, __utf8_lo(v, 240, 144), __utf8_hi(v, 244, 143));
  }
  (-1, 0, 0)
}

function __utf8_lo(v: i32, lead: i32, raised: i32): i32 {
  if v == lead {
    return raised;
  }
  128
}

function __utf8_hi(v: i32, lead: i32, lowered: i32): i32 {
  if v == lead {
    return lowered;
  }
  191
}

function __read_frame(s: ByteStream, max: i32, compressing: bool): (__Read, ByteStream) {
  let head: (u8[], ByteStream) = s.read_n(2);
  s = head.1;
  if head.0.len() < 2 {
    return (BytesEnded, s);
  }
  let b0 = head.0[0] as i32;
  let b1 = head.0[1] as i32;
  let fin: bool = (b0 & 128) != 0;
  let Some(opcode) = __opcode(b0 & 15) else {
    return (Violation(ProtocolFailure), s);
  };
  if !__head_ok(b0, b1, opcode, compressing) {
    return (Violation(ProtocolFailure), s);
  }
  let length = __read_length(s, b1 & 127, max);
  s = length.1;
  let len = 0;
  match length.0 {
    Ok(Some(n)) => {
      len = n;
    },
    Ok(None()) => {
      return (BytesEnded, s);
    },
    Err(code) => {
      return (Violation(code), s);
    }
  }
  if opcode.__is_control() && (len > 125 || !fin) {
    return (Violation(ProtocolFailure), s);
  }
  let rest: (u8[], ByteStream) = s.read_n(4 + len);
  s = rest.1;
  if rest.0.len() < 4 + len {
    return (BytesEnded, s);
  }
  (FrameRead(__Frame { fin: fin, opcode: opcode, rsv1: (b0 & 64) != 0, payload: __masked(rest.0.slice(4, rest.0.len()), rest.0.take(4)) }), s)
}

function __head_ok(b0: i32, b1: i32, opcode: Opcode, compressing: bool): bool {
  if (b0 & 48) != 0 || (b1 & 128) == 0 {
    return false;
  }
  (b0 & 64) == 0 || compressing && (opcode == TextFrame || opcode == BinaryFrame)
}

// The length of a payload, or None when the bytes end before it does.
function __read_length(s: ByteStream, len7: i32, max: i32): (Result[Option[i32], CloseCode], ByteStream) {
  if len7 < 126 {
    return (Ok(Some(len7)), s);
  }
  let width = 2;
  if len7 == 127 {
    width = 8;
  }
  let ext: (u8[], ByteStream) = s.read_n(width);
  if ext.0.len() < width {
    return (Ok(None), ext.1);
  }
  if width == 8 && (ext.0[0] as i32 & 128) != 0 {
    return (Err(ProtocolFailure), ext.1);
  }
  let n = 0 as i64;
  for b in ext.0 {
    n = n * 256 + b as i64;
  }
  let floor = 126 as i64;
  if width == 8 {
    floor = 65536 as i64;
  }
  if n < floor {
    return (Err(ProtocolFailure), ext.1);
  }
  if n > max as i64 {
    return (Err(MessageTooBig), ext.1);
  }
  (Ok(Some(n as i32)), ext.1)
}
```

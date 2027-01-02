# HTTP/3 over QUIC

This module connects HTTP/3 protocol state to a QUIC connection.

## Model

The adapter owns a QUIC connection and an HTTP/3 session. It translates their progress into request, response, stream-drop, and connection-end events.

## Contracts

The caller supplies datagrams and time progress and sends the returned datagrams. Body limits bound collected request or response data. A body past `max_body` resets its stream and gives the `PastLimit` event, not `StreamDropped`.

A client sends a body in parts with `request_producing`. Each call to `write` gives a part, and `end` closes the body.

`read(datagram, now)` processes the datagram and transmits at the supplied instant. It returns the next connection, outgoing datagrams, HTTP events, session tickets, and the ECN codepoint for those datagrams together in a `Step`. Use `read_from` when the transport supplies the peer address and received ECN codepoint. Other transitions can be collected with `step()`, for example `c.tick(now).transmit(now).step()`. Continue with `step.conn` after dispatching the results.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Event>>

<<4 pub function transport(c: conn.Config): conn.Config>>

<<5 function (c: Conn) __stepped(now: time.Instant): Conn>>

<<6 function (c: Conn) __session_event(e: h3.Event): Conn>>

<<7 function __request_fields(out: http.Outgoing): qpack.Field[]>>

<<8 pub function (c: Conn) respond(id: frames.StreamId, resp: HttpResponse): Conn>>

<<9 function __find(ps: Partial[], id: frames.StreamId): Option[i32]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module connects HTTP/3 protocol state to a QUIC connection.

import "std/builder";
import "std/number_parse";
import "std/unicode";
// This module connects HTTP/3 protocol state to a QUIC connection.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/quic/conn";
import "std/quic/frames";
import "std/quic/streams";
import "std/http/h3";
import "std/http/qpack";
import "std/headers";
import "std/http";
import "std/string";
import "std/option";
import "std/result";
import "core/int";
import "std/time";
```

### `3 pub enum Event`

```fern
<<3 pub enum Event>>=
// `PastLimit`: this side reset a stream whose body passed `max_body`.
pub enum Event { Requested(frames.StreamId, HttpRequest), Responded(frames.StreamId, HttpResponse), StreamDropped(frames.StreamId, h3.ErrorCode), PastLimit(frames.StreamId), Ended(conn.Close) }

pub struct Step { conn: Conn, output: u8[][], events: Event[], tickets: conn.Ticket[], ecn: i32 }

struct Partial { id: frames.StreamId, fields: qpack.Field[], chunks: u8[][], size: i32, trailers: qpack.Field[] }

pub struct Conn { quic: conn.Conn, session: h3.Session, started: bool, stopping: bool, max_body: i64, partials: Partial[], next: i64, parked: frames.StreamId[], events: Event[], date: string, date_line: u8[] }
```

### `4 pub function transport(c: conn.Config): conn.Config`

```fern
<<4 pub function transport(c: conn.Config): conn.Config>>=
pub function transport(c: conn.Config): conn.Config {
  conn.Config { ...c, alpn: ["h3"] }.with_streams(100 as i64, 8 as i64, 1048576 as i64, 16777216 as i64)
}

pub function server(q: conn.Conn, c: h3.Config): Conn {
  Conn { quic: q, session: h3.server(c), started: false, stopping: false, max_body: 1048576 as i64, partials: [], next: 0 as i64, parked: [], events: [], date: "", date_line: [] }
}

// client starts at once when the connection sends 0-RTT, so the control
// streams go in the first flight.
pub function client(q: conn.Conn, c: h3.Config): Conn {
  let h = Conn { quic: q, session: h3.client(c), started: false, stopping: false, max_body: 1048576 as i64, partials: [], next: 0 as i64, parked: [], events: [], date: "", date_line: [] };
  if q.sending_early() {
    return h.__started();
  }
  h
}

pub function (c: Conn) with_max_body(n: i64): Conn {
  Conn { ...c, max_body: n }
}

// with_date sets the date field a response is sent with when it has none.
// The field line is coded once for each new date, not for each response.
pub function (c: Conn) with_date(date: string): Conn {
  if date == c.date {
    return c;
  }
  if date.len() == 0 {
    return Conn { ...c, date: date, date_line: [] };
  }
  Conn { ...c, date: date, date_line: c.session.enc.put([], "date", date) }
}

pub function (c: Conn) quic(): conn.Conn {
  c.quic
}

pub function (c: Conn) deadline(): Option[time.Instant] {
  c.quic.deadline()
}

pub function (c: Conn) done(): bool {
  c.quic.done()
}

pub function (c: Conn) ready(): bool {
  c.started && c.quic.connected() && c.session.goaway_received().is_none()
}

// early says a client can send a request in 0-RTT before the handshake
// ends. Only a request that is safe to replay may go early (RFC 8470
// section 2.1).
pub function (c: Conn) early(): bool {
  c.started && !c.quic.connected() && c.quic.sending_early() && c.session.goaway_received().is_none()
}

// tickets are the session tickets the connection received.
pub function (c: Conn) tickets(): conn.Ticket[] {
  c.quic.tickets()
}

pub function (c: Conn) tickets_taken(): Conn {
  Conn { ...c, quic: c.quic.tickets_taken() }
}

pub function (c: Conn) events_taken(): Conn {
  Conn { ...c, events: c.events.truncate(0) }
}

// received is the count of the body bytes of stream `id` that the connection
// holds: for a client, the body of the response so far. It is 0 before the
// first byte and after the response event.
pub function (c: Conn) received(id: frames.StreamId): i32 {
  let Some(i) = __find(c.partials, id) else {
    return 0;
  };
  c.partials[i].size
}

// Parked is a connection between requests, without its events, so a client
// pool can keep it in a cell. The events are read before it is parked.
pub struct Parked { quic: conn.Conn, session: h3.Session, started: bool, stopping: bool, max_body: i64, partials: Partial[], next: i64, parked: frames.StreamId[], date: string, date_line: u8[] }

pub function (c: Conn) park(): Parked {
  Parked { quic: c.quic, session: c.session, started: c.started, stopping: c.stopping, max_body: c.max_body, partials: c.partials, next: c.next, parked: c.parked, date: c.date, date_line: c.date_line }
}

pub function unpark(p: Parked): Conn {
  Conn { quic: p.quic, session: p.session, started: p.started, stopping: p.stopping, max_body: p.max_body, partials: p.partials, next: p.next, parked: p.parked, events: [], date: p.date, date_line: p.date_line }
}

pub function (c: Conn) datagrams(): u8[][] {
  c.quic.out
}

pub function (c: Conn) sent(): Conn {
  Conn { ...c, quic: c.quic.sent() }
}

// ecn_codepoint is the ECN codepoint to send the datagrams with.
pub function (c: Conn) ecn_codepoint(): i32 {
  c.quic.ecn_codepoint()
}

pub function (c: Conn) step(): Step {
  Step { conn: c.sent().events_taken().tickets_taken(), output: c.datagrams(), events: c.events, tickets: c.tickets(), ecn: c.ecn_codepoint() }
}

pub function (c: Conn) read(datagram: [u8], now: time.Instant): Step {
  c.receive(datagram, now).transmit(now).step()
}

pub function (c: Conn) read_from(datagram: [u8], path: [u8], ecn: i32, now: time.Instant): Step {
  c.receive_from(datagram, path, ecn, now).transmit(now).step()
}

pub function (c: Conn) receive(datagram: [u8], now: time.Instant): Conn {
  Conn { ...c, quic: c.quic.receive(datagram, now) }.__stepped(now)
}

// receive_from is receive with the address the datagram came from, for a
// server that follows a client to a new address (conn.Conn.receive_from).
pub function (c: Conn) receive_from(datagram: [u8], path: [u8], ecn: i32, now: time.Instant): Conn {
  Conn { ...c, quic: c.quic.receive_from(datagram, path, ecn, now) }.__stepped(now)
}

pub function (c: Conn) tick(now: time.Instant): Conn {
  Conn { ...c, quic: c.quic.tick(now) }.__stepped(now)
}

pub function (c: Conn) transmit(now: time.Instant): Conn {
  Conn { ...c, quic: c.quic.transmit(now) }
}

pub function (c: Conn) shutdown(): Conn {
  if !c.started || c.stopping {
    return c;
  }
  Conn { ...c, session: c.session.send_goaway(c.next), stopping: true }.__applied(time.instant_from_nanos(0))
}

pub function (c: Conn) close(now: time.Instant): Conn {
  Conn { ...c, quic: c.quic.close(frames.ApplicationClose(h3.NoError.code()), "", now) }
}
```

### `5 function (c: Conn) __stepped(now: time.Instant): Conn`

```fern
<<5 function (c: Conn) __stepped(now: time.Instant): Conn>>=
function (c: Conn) __stepped(now: time.Instant): Conn {
  let evs = c.quic.events;
  let notes = c.quic.stream_events();
  if evs.len() == 0 && notes.len() == 0 {
    return c.__applied(now);
  }
  let cur = Conn { ...c, quic: c.quic.events_taken() };
  for e in evs {
    cur = cur.__quic_event(e);
  }
  for n in notes {
    cur = cur.__stream_event(n);
  }
  cur.__applied(now)
}

function (c: Conn) __quic_event(e: conn.Event): Conn {
  match e {
    conn.Connected => {
      if c.started {
        return c;
      }
      return c.__started();
    },
    conn.Closed(why) => {
      return Conn { ...c, events: c.events.append(Ended(why)) };
    }
  }
}

function (c: Conn) __stream_event(n: streams.Event): Conn {
  match n {
    streams.Readable(id) => {
      return c.__readable(id);
    },
    streams.ResetByPeer(id, code) => {
      return Conn { ...c, session: c.session.on_reset(id, h3.error_code(code)) };
    },
    streams.StopRequested(id, code) => {
      return Conn { ...c, session: c.session.on_reset(id, h3.error_code(code)) };
    },
    streams.Opened(_) => {
      return c;
    }
  }
}

function (c: Conn) __started(): Conn {
  let Ok(a) = c.quic.open_stream(true) else {
    return c.__fatal("the peer allows too few unidirectional streams");
  };
  let Ok(b) = a.0.open_stream(true) else {
    return c.__fatal("the peer allows too few unidirectional streams");
  };
  let Ok(d) = b.0.open_stream(true) else {
    return c.__fatal("the peer allows too few unidirectional streams");
  };
  Conn { ...c, quic: d.0, session: c.session.start(a.1, b.1, d.1), started: true }
}

function (c: Conn) __fatal(why: string): Conn {
  Conn { ...c, quic: c.quic.close(frames.ApplicationClose(h3.GeneralProtocolError.code()), why, time.instant_from_nanos(0)) }
}

function (c: Conn) __readable(id: frames.StreamId): Conn {
  if c.session.waiting(id) {
    if c.parked.contains(id) {
      return c;
    }
    return Conn { ...c, parked: c.parked.append(id) };
  }
  let cur = Conn { ...c, quic: c.quic.read_into(id) };
  if cur.quic.refused() != "" {
    return cur;
  }
  let data = cur.quic.read_data();
  let fin = cur.quic.read_fin();
  Conn { ...cur, quic: cur.quic.read_taken(), session: cur.session.on_stream(id, data, fin) }.__unparked()
}

function (c: Conn) __unparked(): Conn {
  for id in c.parked {
    if !c.session.waiting(id) {
      return Conn { ...c, parked: __without_id(c.parked, id) }.__readable(id);
    }
  }
  c
}

function (c: Conn) __applied(now: time.Instant): Conn {
  let cur = c;
  while true {
    let acts = cur.session.actions;
    let evs = cur.session.events;
    if acts.len() == 0 && evs.len() == 0 {
      return cur;
    }
    cur = Conn { ...cur, session: cur.session.taken(), quic: __acts(cur.quic, acts, now) };
    let k = 0;
    while k < evs.len() {
      if let Some(id) = __ended_by(evs, k) {
        cur = cur.__whole(id, evs[k]);
        k += 2;
      } else {
        cur = cur.__session_event(evs[k]);
        k += 1;
      }
    }
  }
}

// __ended_by is the stream whose header section at evs[k] the next event
// ends, or None: a whole message with no body, taken without a Partial to
// gather one.
function __ended_by(evs: h3.Event[], k: i32): Option[frames.StreamId] {
  if k + 1 >= evs.len() {
    return None;
  }
  let Some(id) = __headers_of(evs[k]) else {
    return None;
  };
  match evs[k + 1] {
    h3.StreamEnded(end) => {
      if end == id {
        return Some(id);
      }
    },
    _ => {}
  }
  None
}

function __headers_of(e: h3.Event): Option[frames.StreamId] {
  match e {
    h3.HeadersReceived(id, _) => {
      return Some(id);
    },
    _ => {}
  }
  None
}

function __acts(q: conn.Conn, acts: h3.Action[], now: time.Instant): conn.Conn {
  let cur = q;
  for a in acts {
    cur = __act(cur, a, now);
  }
  cur
}

function __act(q: conn.Conn, a: h3.Action, now: time.Instant): conn.Conn {
  match a {
    h3.Write(id, bytes, fin) => {
      return q.written(id, bytes, fin);
    },
    h3.Abort(id, code) => {
      return q.stream_reset(id, code.code());
    },
    h3.Stop(id, code) => {
      return q.sending_stopped(id, code.code());
    },
    h3.CloseConnection(code, why) => {
      return q.close(frames.ApplicationClose(code.code()), why, now);
    }
  }
}
```

### `6 function (c: Conn) __session_event(e: h3.Event): Conn`

```fern
<<6 function (c: Conn) __session_event(e: h3.Event): Conn>>=
function (c: Conn) __session_event(e: h3.Event): Conn {
  match e {
    h3.HeadersReceived(id, fields) => {
      return c.__headers(id, fields);
    },
    h3.DataReceived(id, data) => {
      return c.__data(id, data);
    },
    h3.TrailersReceived(id, fields) => {
      return c.__with_partial(id, (p: Partial): Partial => Partial { ...p, trailers: fields });
    },
    h3.StreamEnded(id) => {
      return c.__ended(id);
    },
    h3.StreamAborted(id, code) => {
      return Conn { ...c, partials: __without(c.partials, id), events: c.events.append(StreamDropped(id, code)) };
    },
    h3.GoawayReceived(_) => {
      return c;
    }
  }
}

function (c: Conn) __headers(id: frames.StreamId, fields: qpack.Field[]): Conn {
  if c.__rejects(id) {
    return Conn { ...c, session: c.session.abort(id, h3.RequestRejected) };
  }
  let kept = __without(c.partials, id);
  Conn { ...c, partials: kept.append(Partial { id: id, fields: fields, chunks: [], size: 0, trailers: [] }), next: c.__next_for(id) }
}

// __whole takes a message whose header section, the event e, ends its
// stream.
function (c: Conn) __whole(id: frames.StreamId, e: h3.Event): Conn {
  if c.__rejects(id) {
    return Conn { ...c, session: c.session.abort(id, h3.RequestRejected) };
  }
  let none: qpack.Field[] = [];
  let next = c.__next_for(id);
  let rest = c.partials;
  if __find(rest, id).is_some() {
    rest = __without(rest, id);
  }
  match e {
    h3.HeadersReceived(_, fields) => {
      if c.session.is_server() {
        return Conn { ...c, partials: rest, next: next }.__requested(id, __request(fields, [], none));
      }
      return Conn { ...c, partials: rest, next: next, events: c.events.append(Responded(id, __response(fields, [], none))) };
    },
    _ => {}
  }
  Conn { ...c, partials: rest, next: next }
}

// __rejects says a server that is shutting down refuses request stream id.
function (c: Conn) __rejects(id: frames.StreamId): bool {
  c.session.is_server() && c.stopping && id.number >= c.next
}

// __next_for is the request stream a server's GOAWAY names once id opens.
function (c: Conn) __next_for(id: frames.StreamId): i64 {
  if c.session.is_server() && id.number + 4 > c.next {
    return id.number + 4;
  }
  c.next
}

function (c: Conn) __data(id: frames.StreamId, data: u8[]): Conn {
  let Some(i) = __find(c.partials, id) else {
    return c;
  };
  let p = c.partials[i];
  let size = p.size as i64 + data.len() as i64;
  if size > c.max_body || size > 2147483647 {
    let s = c.session.abort(id, h3.RequestRejected);
    return Conn { ...c, session: s, partials: __without(c.partials, id), events: c.events.append(PastLimit(id)) };
  }
  if data.len() == 0 {
    return c;
  }
  Conn { ...c, partials: c.partials.with(i, Partial { ...p, chunks: p.chunks.append(data), size: size as i32 }) }
}

function (c: Conn) __with_partial(id: frames.StreamId, f: (Partial) => Partial): Conn {
  let Some(i) = __find(c.partials, id) else {
    return c;
  };
  Conn { ...c, partials: c.partials.with(i, f(c.partials[i])) }
}

// Assemble the body once, when the stream ends.
function __partial_body(p: Partial): u8[] {
  if p.chunks.len() == 1 {
    return p.chunks[0];
  }
  if p.size == 0 {
    return [];
  }
  let out = builder.new(p.size);
  for chunk in p.chunks {
    out.push_bytes_range(chunk, 0, chunk.len());
  }
  let body = out.take_bytes();
  body
}

function (c: Conn) __ended(id: frames.StreamId): Conn {
  let Some(i) = __find(c.partials, id) else {
    return c;
  };
  let p = c.partials[i];
  let rest = __without(c.partials, id);
  let body = __partial_body(p);
  if c.session.is_server() {
    return Conn { ...c, partials: rest }.__requested(id, __request(p.fields, body, p.trailers));
  }
  Conn { ...c, partials: rest, events: c.events.append(Responded(id, __response(p.fields, body, p.trailers))) }
}

// __requested hands on a whole request. A request that came in 0-RTT can
// be a replay. One with a method that is not safe gets 425 Too Early
// (RFC 8470 section 5.2), and the client sends it again after the
// handshake. A safe one goes on with the field Early-Data: 1, so the
// handler knows (RFC 8470 section 5.1).
function (c: Conn) __requested(id: frames.StreamId, req: HttpRequest): Conn {
  if !c.quic.early_stream(id) {
    return Conn { ...c, events: c.events.append(Requested(id, req)) };
  }
  if !http.method_safe(req.method) {
    return c.respond(id, http.text(425, "Too Early"));
  }
  Conn { ...c, events: c.events.append(Requested(id, HttpRequest { ...req, headers: req.headers.append("early-data", "1") })) }
}

function __request(fields: qpack.Field[], body: u8[], trailers: qpack.Field[]): HttpRequest {
  let hs = headers.new();
  let authority = "";
  let method = "";
  let path = "";
  for f in fields {
    if f.name == ":method" {
      method = f.value;
    } else if f.name == ":path" {
      path = f.value;
    } else if f.name == ":authority" {
      authority = f.value;
    } else if !f.name.starts_with(":") {
      hs = hs.append(f.name, f.value);
    }
  }
  if authority.len() > 0 && !hs.has("host") {
    hs = hs.append("host", authority);
  }
  HttpRequest { method: method, path: path, body: ByteStream { data: body, pos: 0, source: None }, headers: hs, trailers: __map(trailers) }
}

function __response(fields: qpack.Field[], body: u8[], trailers: qpack.Field[]): HttpResponse {
  let status = 0;
  let hs = headers.new();
  for f in fields {
    if f.name == ":status" {
      status = i32.from_text(f.value).unwrap_or(0);
    } else if !f.name.starts_with(":") {
      hs = hs.append(f.name, f.value);
    }
  }
  HttpResponse { status: status, body: BodyBytes(body), headers: hs, trailers: __map(trailers), background: None }
}

function __map(fields: qpack.Field[]): HeaderMap {
  let hs = headers.new();
  for f in fields {
    hs = hs.append(f.name, f.value);
  }
  hs
}

// __response_section encodes a response's header section, adding the coded
// date line and content-length when the response has none, without building
// its field list.
function __response_section(enc: qpack.Encoder, resp: HttpResponse, length: Option[i64], date_line: [u8]): u8[] {
  let names = resp.headers.names;
  let room = date_line.len() + 32;
  for i in 0..names.len() {
    room = room + names[i].len() + resp.headers.values[i].len() + 4;
  }
  let out = enc.put_status(enc.section(room), resp.status);
  let has_length = false;
  let has_date = false;
  for i in 0..names.len() {
    let name = names[i].to_lower();
    has_length = has_length || name == "content-length";
    has_date = has_date || name == "date";
    if !__connection_specific(name) {
      out = enc.put(out, name, resp.headers.values[i]);
    }
  }
  if !has_date {
    out = out.concat(date_line);
  }
  if let Some(n) = length {
    if !has_length && !http.bodiless(resp.status) {
      out = enc.put_length(out, n);
    }
  }
  out
}

function __connection_specific(name: string): bool {
  name == "connection" || name == "keep-alive" || name == "proxy-connection" || name == "transfer-encoding" || name == "upgrade"
}
```

### `7 function __request_fields(out: http.Outgoing): qpack.Field[]`

```fern
<<7 function __request_fields(out: http.Outgoing): qpack.Field[]>>=
function __request_fields(out: http.Outgoing): qpack.Field[] {
  let fs: qpack.Field[] = [qpack.field(":method", out.method), qpack.field(":scheme", out.scheme), qpack.field(":authority", out.authority), qpack.field(":path", out.target)];
  let i = 0;
  while i < out.headers.names.len() {
    let name = out.headers.names[i].to_lower();
    if name != "host" && !__connection_specific(name) {
      fs = fs.append(qpack.field(name, out.headers.values[i]));
    }
    i += 1;
  }
  fs
}

function __trailer_fields(t: HeaderMap): qpack.Field[] {
  let fs: qpack.Field[] = [];
  let i = 0;
  while i < t.names.len() {
    fs = fs.append(qpack.field(t.names[i].to_lower(), t.values[i]));
    i += 1;
  }
  fs
}
```

### `8 pub function (c: Conn) respond(id: frames.StreamId, resp: HttpResponse): Conn`

```fern
<<8 pub function (c: Conn) respond(id: frames.StreamId, resp: HttpResponse): Conn>>=
pub function (c: Conn) respond(id: frames.StreamId, resp: HttpResponse): Conn {
  match resp.body {
    BodyText(s) => {
      return c.__respond_with(id, resp, s.as_bytes());
    },
    _ => {
      return c.__respond_with(id, resp, resp.body_bytes());
    }
  }
}

function (c: Conn) __respond_with(id: frames.StreamId, resp: HttpResponse, bytes: [u8]): Conn {
  let n = bytes.len();
  if http.bodiless(resp.status) {
    n = 0;
  }
  let whole = resp.trailers.names.len() == 0;
  let sent = Conn { ...c, session: c.session.send_section(id, __response_section(c.session.enc, resp, Some(n as i64), c.date_line), bytes[0:n], whole) }.__applied(time.instant_from_nanos(0));
  if whole {
    return sent;
  }
  sent.end(id, resp.trailers)
}

pub function (c: Conn) respond_head(id: frames.StreamId, resp: HttpResponse, length: Option[i64]): Conn {
  Conn { ...c, session: c.session.send_section(id, __response_section(c.session.enc, resp, length, c.date_line), [], false) }.__applied(time.instant_from_nanos(0))
}

pub function (c: Conn) write(id: frames.StreamId, bytes: [u8]): Conn {
  if bytes.len() == 0 {
    return c;
  }
  Conn { ...c, session: c.session.send_data(id, bytes, false) }.__applied(time.instant_from_nanos(0))
}

pub function (c: Conn) end(id: frames.StreamId, trailers: HeaderMap): Conn {
  if trailers.names.len() > 0 {
    return Conn { ...c, session: c.session.send_trailers(id, __trailer_fields(trailers)) }.__applied(time.instant_from_nanos(0));
  }
  Conn { ...c, session: c.session.send_data(id, [], true) }.__applied(time.instant_from_nanos(0))
}

pub function (c: Conn) abort(id: frames.StreamId, code: h3.ErrorCode): Conn {
  Conn { ...c, session: c.session.abort(id, code), partials: __without(c.partials, id) }.__applied(time.instant_from_nanos(0))
}

pub function (c: Conn) request(out: http.Outgoing): Result[(Conn, frames.StreamId), string] {
  let whole = out.body.len() == 0 && out.trailers.names.len() == 0;
  let (cur, id) = c.__asked(out, whole)?;
  if !whole {
    cur = cur.write(id, out.body).end(id, out.trailers);
  }
  Ok((cur.__applied(time.instant_from_nanos(0)), id))
}

// Opens a request whose body comes after it, in calls to `write` that a call
// to `end` follows. `out` has no body.
pub function (c: Conn) request_producing(out: http.Outgoing): Result[(Conn, frames.StreamId), string] {
  let (cur, id) = c.__asked(out, false)?;
  Ok((cur.__applied(time.instant_from_nanos(0)), id))
}

function (c: Conn) __asked(out: http.Outgoing, whole: bool): Result[(Conn, frames.StreamId), string] {
  if !c.ready() && !c.early() {
    return Err("h3: the connection takes no requests");
  }
  let (q, id) = c.quic.open_stream(false)?;
  Ok((Conn { ...c, quic: q, session: c.session.send_headers(id, __request_fields(out), whole) }, id))
}
```

### `9 function __find(ps: Partial[], id: frames.StreamId): Option[i32]`

```fern
<<9 function __find(ps: Partial[], id: frames.StreamId): Option[i32]>>=
function __find(ps: Partial[], id: frames.StreamId): Option[i32] {
  for i in 0..ps.len() {
    if ps[i].id == id {
      return Some(i);
    }
  }
  None
}

function __without_id(ids: frames.StreamId[], id: frames.StreamId): frames.StreamId[] {
  let out: frames.StreamId[] = [];
  for k in ids {
    if k != id {
      out = out.append(k);
    }
  }
  out
}

function __without(ps: Partial[], id: frames.StreamId): Partial[] {
  let out: Partial[] = [];
  for p in ps {
    if p.id != id {
      out = out.append(p);
    }
  }
  out
}
```

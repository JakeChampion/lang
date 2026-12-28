# HTTP client requests

This module provides an HTTP client.

## Model

A request value combines its method, URL, headers, body, timeouts, and decode policy. Response logic coordinates redirects and protocol transport.

## Contracts

Connection, inactivity, and total timeouts describe different phases. Body and decode limits bound resource use. Network operations return concrete fetch errors.

A request body of `BodyFile` or `BodyFileRanges` goes out from the file in pieces of at most 64 KiB. The client does not hold the whole file in memory. Such a request has a connection of its own in a task, and each attempt reads the file from its start. A file that cannot be read, or that changes during the send, gives `InvalidRequest`. `wasi:http` has no filesystem, and refuses a file body.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Phase>>

<<4 pub function (p: Phase) message(): string>>

<<5 function __later_message(e: FetchError): string>>

<<6 pub function (e: FetchError) to_string(): string>>

<<7 impl error.Error for FetchError>>

<<8 pub function timeouts(): Timeouts>>

<<9 pub struct Request>>

<<10 pub function decoding(): Decoding>>

<<11 struct __Target>>

<<12 function __target_of(raw: string, policy: Policy): Result[__Target, FetchError]>>

<<13 function __wire(req: Request, t: __Target, body: u8[], after: i64): u8[]>>

<<14 pub trait Transport>>

<<15 pub function (p: Idle) proxy_env(): ProxyEnv>>

<<16 pub struct Kept>>

<<17 pub function idle(): Idle>>

<<18 function __has_fd(marks: u8[], fd: i32): boolean>>

<<19 pub function (p: Idle) armed(fd: i32): boolean>>

<<20 pub struct Shared>>

<<21 pub function (sh: Shared) quiet(): boolean>>

<<22 pub function (sh: Shared) unwatched(): i32[]>>

<<23 function __driven_kernel(sh: Shared, at: i32, d: Driven, bytes: u8[]): Option[i32]>>

<<24 pub function (sh: Shared) event(fd: i32, readable: boolean): Option[i32]>>

<<25 function __driven_read_failed(sh: Shared, at: i32, d: Driven, e: net.NetError): Option[i32]>>

<<26 pub function (sh: Shared) expired(now: time.Instant, idle: time.Duration): i32[]>>

<<27 function __mail_answered(sh: Shared, fd: i32, events: h2.Event[], streams: i32): i32>>

<<28 pub function close_idle[T: Transport](tr: T): void>>

<<29 struct __Place>>

<<30 function __place_of(t: __Target, guard: boolean, roots: Option[verify.Roots]): __Place>>

<<31 pub struct Lookup>>

<<32 pub function sockets(): Sockets>>

<<33 impl Transport for Sockets>>

<<34 pub function send(req: Request): Result[HttpResponse, FetchError]>>

<<35 function __send_closing(policy: Policy, req: Request): Result[HttpResponse, FetchError]>>

<<36 pub struct Policy>>

<<37 pub function public_policy(): Policy>>

<<38 pub struct Allow>>

<<39 pub function allow(entries: string[]): Result[Allow, AllowError]>>

<<40 function __allow_rule(e: string): Option[__AllowRule]>>

<<41 pub function send_on[T: Transport](tr: T, req: Request, policy: Policy): Result[HttpResponse, FetchError]>>

<<the body of a response in pieces>>

<<42 function __with_jar[T: Transport](tr: T, req: Request, jar: Option[cookie.Jar]): Request>>

<<43 function __send_once[T: Transport](tr: T, req: Request, started: i64, policy: Policy): Result[HttpResponse,...>>

<<44 enum __SharedPick>>

<<45 function __shared_socket[T: Transport](tr: T, req: Request, t: __Target, started: i64, key: string, guard: ...>>

<<46 struct __H2Call>>

<<47 function __h2_answered[T: Transport](tr: T, req: Request, started: i64, call: __H2Call, stream: h2.StreamId): Resul...>>

<<48 struct __Conn>>

<<49 function __has_tls(conn: __Conn): boolean>>

<<50 enum __Record>>

<<51 function __kernel_record(sock: Socket, s: client.Session, now: time.Timestamp): __Record>>

<<52 function __handshake_read(got: Result[net.Recv, net.NetError]): Result[u8[], FetchError]>>

<<53 function __host_code(code: wasi_http.ErrorCode): FetchError>>

<<54 struct __Read>>

<<55 function __reusable(framed: http.HttpResponseFramed, from: i32, read: i32, eof: boolean): boolean>>

<<56 function __codings(h: HeaderMap): string[]>>

<<57 struct __Got>>

<<58 function __recv_bounded[T: Transport](tr: T, conn: __Conn, timeouts: Timeouts, started: i64, size: i32): Re...>>

<<59 pub struct ProxyEnv>>

<<60 pub function proxies(http_proxy: string, https_proxy: string, no_proxy: string): ProxyEnv>>

<<61 function __either(first: Option[string], second: Option[string]): Option[string]>>

<<62 pub function (p: ProxyEnv) proxy_for(target_url: string): Option[string]>>

<<63 function __proxy_for_url(p: ProxyEnv, u: url.Url): Option[string]>>

<<64 struct __Rule>>

<<65 function __rules_of(no_proxy: string): __Rule[]>>

<<66 function __rule_port(rest: string): i32>>

<<67 struct __Proxy>>

<<68 function __proxy_of(spec: string, name: string): Result[__Proxy, FetchError]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module provides an HTTP client.

import "std/number_parse";
import "std/unicode";
// This module provides an HTTP client.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/string";
import "std/async";
import "std/time";
import "std/clock";
import "std/http";
import "std/headers";
import "std/http/cookie";
import "std/url";
import "std/dns";
import "std/net";
import "std/array";
import "std/errno";
import "core/error";
import "std/base64";
import "std/brotli";
import "std/deflate";
import "std/zstd";
import "std/wasi_http";
import "std/tls";
import "std/tls/client";
import "std/tls/ktls";
import "std/tls/verify";
import "std/crypto";
import "std/hex";
import "std/envflag";
import "std/http/h2";
import "std/http/h3";
import "std/http/h3q";
import "std/quic/conn" as quic;
import "core/cmp";
```

### `3 pub enum Phase`

```fern
<<3 pub enum Phase>>=
pub enum Phase { Connecting, Inactivity, Total }

// FetchError is why a request failed. `InvalidUrl`: a URL with no scheme
// or host, a scheme other than http and https, or a path that cannot stand
// on a request line. `InvalidRequest`: a method that is not a token or a
// header that cannot be one line. `Dns`: a name that did not resolve.
// `Connect`: every address failed. `Blocked`: a host that resolves to an
// address the route may not reach. `Tls`: the TLS connection failed, with
// its `tls.TlsError`. `Timeout`: a bound passed. `Protocol`: a response
// this client cannot read. `Io`: a send or read the kernel refused.
// `Redirect`: a redirect the client would not follow. `BodyLimit`: a body
// past `HttpLimits.body`. `Decode`: a content coding the client could not
// undo. `Host`: a failure the wasi:http host reported that no other variant
// fits, with its `wasi_http.ErrorCode`. `Cancelled`: the request's task was
// cancelled while it waited.
pub enum FetchError {
  InvalidUrl(string),
  InvalidRequest(string),
  Dns(dns.DnsError),
  Connect(net.NetError),
  Blocked(string),
  Tls(tls.TlsError),
  Timeout(Phase),
  Protocol(string),
  Io(net.NetError),
  Redirect(string),
  BodyLimit,
  Decode(string),
  Host(wasi_http.ErrorCode),
  Cancelled,
}

impl cmp.Display for FetchError {}
```

### `4 pub function (p: Phase) message(): string`

```fern
<<4 pub function (p: Phase) message(): string>>=
pub function (p: Phase) message(): string {
  match (p) {
    Connecting => {
      return "connecting";
    },
    Inactivity => {
      return "waiting for the response";
    },
    Total => {
      return "in all";
    }
  }
}

pub function (e: FetchError) message(): string {
  match (e) {
    InvalidUrl(what) => {
      return "invalid URL: " + what;
    },
    InvalidRequest(what) => {
      return "invalid request: " + what;
    },
    Dns(d) => {
      return "resolve: " + d.message();
    },
    Connect(n) => {
      return "connect: " + n.message();
    },
    Tls(t) => {
      return "TLS: " + t.message();
    },
    Timeout(p) => {
      return "timed out " + p.message();
    },
    _ => {
      return __later_message(e);
    }
  }
}
```

### `5 function __later_message(e: FetchError): string`

```fern
<<5 function __later_message(e: FetchError): string>>=
function __later_message(e: FetchError): string {
  match (e) {
    Protocol(what) => {
      return "protocol: " + what;
    },
    Io(n) => {
      return "i/o: " + n.message();
    },
    Blocked(what) => {
      return "blocked: " + what;
    },
    Redirect(what) => {
      return "redirect: " + what;
    },
    BodyLimit => {
      return "response body past its limit";
    },
    Decode(what) => {
      return "decode: " + what;
    },
    Host(code) => {
      return "host: " + code.name();
    },
    Cancelled => {
      return "cancelled";
    },
    _ => {
      return "";
    }
  }
}
```

### `6 pub function (e: FetchError) to_string(): string`

```fern
<<6 pub function (e: FetchError) to_string(): string>>=
pub function (e: FetchError) to_string(): string {
  return e.message();
}
```

### `7 impl error.Error for FetchError`

```fern
<<7 impl error.Error for FetchError>>=
impl error.Error for FetchError {}

impl http.ToResponse for FetchError {
  function (self: FetchError) to_response(): HttpResponse {
    match (self) {
      Timeout(_) => {
        return http.problem(504, "", "");
      },
      InvalidRequest(_) => {
        return http.problem(500, "", "");
      },
      _ => {
        return http.problem(502, "", "");
      }
    }
  }
}

pub struct Timeouts { connect: time.Duration, inactivity: time.Duration, total: time.Duration }
```

### `8 pub function timeouts(): Timeouts`

```fern
<<8 pub function timeouts(): Timeouts>>=
pub function timeouts(): Timeouts {
  return Timeouts { connect: time.duration_seconds(10 as i64), inactivity: time.duration_seconds(30 as i64), total: time.duration_seconds(60 as i64) };
}
```

### `9 pub struct Request`

```fern
<<9 pub struct Request>>=
pub struct Request { method: string, url: string, headers: HeaderMap, body: Body, timeouts: Timeouts, limits: http.HttpLimits, redirects: i32, decoding: Decoding, ktls: boolean, http1: boolean }

pub struct Decoding { depth: i32, ratio: i32 }

const RATIO_FLOOR: i32 = 65536;
```

### `10 pub function decoding(): Decoding`

```fern
<<10 pub function decoding(): Decoding>>=
pub function decoding(): Decoding {
  return Decoding { depth: 1, ratio: 100 };
}

pub function request(method: string, url: string): Request {
  let none: u8[] = [];
  return Request { method: method, url: url, headers: headers.new(), body: BodyBytes(none), timeouts: timeouts(), limits: http.limits(), redirects: 10, decoding: decoding(), ktls: false, http1: false };
}

pub function get(url: string): Request {
  return request("GET", url);
}

pub function (r: Request) with_header(name: string, value: string): Request {
  return Request { ...r, headers: r.headers.append(name, value) };
}

pub function (r: Request) with_body(body: Body): Request {
  return Request { ...r, body: body };
}

pub function (r: Request) with_text(s: string): Request {
  return Request { ...r, body: BodyText(s) };
}

pub function (r: Request) with_bytes(bs: u8[]): Request {
  return Request { ...r, body: BodyBytes(bs) };
}

pub function (r: Request) with_timeouts(t: Timeouts): Request {
  return Request { ...r, timeouts: t };
}

pub function (r: Request) with_limits(l: http.HttpLimits): Request {
  return Request { ...r, limits: l };
}

pub function (r: Request) with_redirects(hops: i32): Request {
  return Request { ...r, redirects: hops };
}

pub function (r: Request) with_decoding(d: Decoding): Request {
  return Request { ...r, decoding: d };
}

pub function (r: Request) with_ktls(): Request {
  return Request { ...r, ktls: true };
}

// Asks for HTTP/1.1 only: the request does not go over HTTP/2 or HTTP/3.
pub function (r: Request) with_http1(): Request {
  return Request { ...r, http1: true };
}

pub function (r: HttpResponse) ok_or_status(): Result[HttpResponse, i32] {
  if (r.status >= 200 && r.status < 300) {
    return Ok(r);
  }
  return Err(r.status);
}
```

### `11 struct __Target`

```fern
<<11 struct __Target>>=
struct __Target { host: string, port: i32, target: string, host_field: string, proxy_auth: string, direct: boolean, origin: string, authority: string, tls: boolean }
```

### `12 function __target_of(raw: string, policy: Policy): Result[__Target, FetchError]`

```fern
<<12 function __target_of(raw: string, policy: Policy): Result[__Target, FetchError]>>=
function __target_of(raw: string, policy: Policy): Result[__Target, FetchError] {
  let u = __http_url(raw)?;
  let port = __permitted(policy, u.host, __effective_port(u))?;
  let tls = u.scheme == "https";
  let host_field = __host_field(u.host, port, tls);
  let target = __request_target(u)?;
  let authority = "";
  if (tls) {
    authority = u.host + ":" + port.to_string();
  }
  match (__proxy_for_url(policy.proxies, u)) {
    Some(spec) => {
      let p = __proxy_named(policy.proxies, spec, tls)?;
      return Ok(__Target { host: p.host, port: p.port, target: target, host_field: host_field, proxy_auth: p.auth, direct: false, origin: u.host, authority: authority, tls: tls });
    },
    None => {}
  }
  return Ok(__Target { host: u.host, port: port, target: target, host_field: host_field, proxy_auth: "", direct: true, origin: u.host, authority: authority, tls: tls });
}

function __http_url(raw: string): Result[url.Url, FetchError] {
  match (url.parse(raw)) {
    Ok(parsed) => {
      return __http_url_checked(raw, parsed);
    },
    Err(_) => {
      return Err(InvalidUrl(raw));
    }
  }
}

function __http_url_checked(raw: string, u: url.Url): Result[url.Url, FetchError] {
  if (u.scheme.len() == 0) {
    return Err(InvalidUrl("no scheme in " + raw));
  }
  if (u.scheme != "http" && u.scheme != "https") {
    return Err(InvalidUrl("scheme " + u.scheme + " is not http"));
  }
  if (u.host.len() == 0) {
    return Err(InvalidUrl("no host in " + raw));
  }
  if (__ambiguous_ipv4(u.host)) {
    return Err(InvalidUrl("an IPv4 address that is not four decimal octets"));
  }
  return Ok(u);
}

function __ambiguous_ipv4(host: string): boolean {
  if (host.contains(":")) {
    return false;
  }
  let end = host.len();
  if (end > 0 && host[end - 1] == 46) {
    end -= 1;
  }
  let start = end;
  while (start > 0 && host[start - 1] != 46 as u8) {
    start -= 1;
  }
  if (start >= end || host[start] < 48 || host[start] > 57) {
    return false;
  }
  return !net.is_ipv4(host);
}

function __request_target(u: url.Url): Result[string, FetchError] {
  let target = u.path;
  if (target.len() == 0) {
    target = "/";
  }
  if (u.query.len() > 0) {
    target = target + "?" + u.query;
  }
  if (!http.target_ok(target)) {
    return Err(InvalidUrl("a path or query that cannot be written on a request line"));
  }
  return Ok(target);
}

function __request_ok(req: Request): Result[void, FetchError] {
  if (!http.method_ok(req.method)) {
    return Err(InvalidRequest("the method is not a token"));
  }
  let i = 0;
  while (i < req.headers.names.len()) {
    if (!http.field_name_ok(req.headers.names[i])) {
      return Err(InvalidRequest("a header name is not a token"));
    }
    if (!http.field_value_ok(req.headers.values[i])) {
      return Err(InvalidRequest("a header value has a byte that cannot be written"));
    }
    i += 1;
  }
  return Ok(());
}

// __Upload is the body of a request that comes from a file, and how much of
// it was sent. `file` is None for a body that is in memory. `open` holds
// until the end of the body is sent.
struct __Upload { file: Option[http.FileBody], next: i32, left: i64, open: boolean }

function __no_upload(): __Upload {
  return __Upload { file: None, next: 0, left: 0 as i64, open: false };
}

function __upload(req: Request): Result[__Upload, FetchError] {
  let none: u8[] = [];
  let found: Option[http.FileBody] = None;
  match (req.body) {
    BodyFile(path) => {
      let whole: i64[] = [];
      found = http.file_body(path, whole, [none, none]);
    },
    BodyFileRanges(path, ranges, seams) => {
      if (ranges.len() == 0 || !http.file_ranges_ok(ranges, seams)) {
        return Err(InvalidRequest("the ranges of the file body do not agree with its seams"));
      }
      found = http.file_body(path, ranges, seams);
    },
    _ => {
      return Ok(__no_upload());
    }
  }
  match (found) {
    Some(f) => {
      return Ok(__Upload { file: Some(f), next: 0, left: f.len(), open: true });
    },
    None => {
      return Err(InvalidRequest("the file of the body cannot be read"));
    }
  }
}

function __file_changed(): FetchError {
  return InvalidRequest("the file of the body changed while it was sent");
}

// __in_time refuses more work on a request that is past its total bound.
function __in_time[T: Transport](tr: T, req: Request, started: i64): Result[void, FetchError] {
  if (time.instant_nanos(tr.now()) - started >= req.timeouts.total.as_nanos()) {
    return Err(Timeout(Total));
  }
  return Ok(());
}

function __host_field(host: string, port: i32, tls: boolean): string {
  let h = host;
  if (h.contains(":")) {
    h = "[" + h + "]";
  }
  let default_port = 80;
  if (tls) {
    default_port = 443;
  }
  if (port != default_port) {
    return h + ":" + port.to_string();
  }
  return h;
}
```

### `13 function __wire(req: Request, t: __Target, body: u8[], after: i64): u8[]`

```fern
<<13 function __wire(req: Request, t: __Target, body: u8[], after: i64): u8[]>>=
// `after` is the count of the bytes of the body that follow `body`, in
// later writes.
function __wire(req: Request, t: __Target, body: u8[], after: i64): u8[] {
  let b = buf_new(256 + body.len());
  buf_push(b, req.method);
  buf_push(b, " ");
  if (!t.direct && !t.tls) {
    buf_push(b, "http://");
    buf_push(b, t.host_field);
  }
  buf_push(b, t.target);
  buf_push(b, " HTTP/1.1\r\nHost: ");
  buf_push(b, t.host_field);
  buf_push(b, "\r\n");
  let h = req.headers;
  let i = 0;
  while (i < h.names.len()) {
    if (__sent(h, i)) {
      buf_push(b, h.names[i]);
      buf_push(b, ": ");
      buf_push(b, h.values[i]);
      buf_push(b, "\r\n");
    }
    i += 1;
  }
  let length = body.len() as i64 + after;
  if (__carries_length(req, length)) {
    buf_push(b, "Content-Length: ");
    buf_push(b, length.to_string());
    buf_push(b, "\r\n");
  }
  if (__asks_codings(req)) {
    buf_push(b, "Accept-Encoding: gzip, zstd, br\r\n");
  }
  if (__sends_proxy_auth(req, t)) {
    buf_push(b, "Proxy-Authorization: ");
    buf_push(b, t.proxy_auth);
    buf_push(b, "\r\n");
  }
  buf_push(b, "\r\n");
  buf_push_bytes_range(b, body, 0, body.len());
  let out = buf_take_bytes(b);
  buf_free(b);
  return out;
}

function __sent_fields(req: Request, t: __Target, body_len: i64): HeaderMap {
  let out = headers.new();
  let i = 0;
  while (i < req.headers.names.len()) {
    if (__sent(req.headers, i)) {
      out = out.append(req.headers.names[i], req.headers.values[i]);
    }
    i += 1;
  }
  if (__carries_length(req, body_len)) {
    out = out.append("Content-Length", body_len.to_string());
  }
  if (__asks_codings(req)) {
    out = out.append("Accept-Encoding", "gzip, zstd, br");
  }
  if (__sends_proxy_auth(req, t)) {
    out = out.append("Proxy-Authorization", t.proxy_auth);
  }
  return out;
}

function __sent(h: HeaderMap, i: i32): boolean {
  let name = h.names[i];
  if (http.hop_by_hop(name) || http.connection_names(h, name)) {
    return false;
  }
  let n = name.len();
  if (n == 4) {
    return !name.eq_ignore_ascii_case("host");
  }
  if (n == 14) {
    return !name.eq_ignore_ascii_case("content-length");
  }
  return true;
}

function __carries_length(req: Request, body_len: i64): boolean {
  return body_len > 0 as i64 || req.method == "POST" || req.method == "PUT" || req.method == "PATCH";
}

function __sends_proxy_auth(req: Request, t: __Target): boolean {
  return t.proxy_auth.len() > 0 && !t.tls && !__holds(req.headers.names, "proxy-authorization");
}

function __asks_codings(req: Request): boolean {
  return req.decoding.depth > 0 && !__holds(req.headers.names, "accept-encoding");
}
```

### `14 pub trait Transport`

```fern
<<14 pub trait Transport>>=
pub trait Transport {
  function (self: Self) now(): time.Instant;
  function (self: Self) wall(): time.Timestamp;
  function (self: Self) random_bytes(n: i32): u8[];
  function (self: Self) lookup(host: string, checked: boolean): Result[Lookup, dns.DnsError];
  function (self: Self) connect(addrs: net.IpAddr[], port: i32, timeout: time.Duration): Result[i32, net.NetError];
  function (self: Self) write(conn: i32, data: u8[]): i32;
  function (self: Self) read(conn: i32, max: i32, wait: time.Duration): Result[net.Recv, net.NetError];
  function (self: Self) close(conn: i32): i32;
  function (self: Self) idle(): Idle;
  function (self: Self) socket(conn: i32): Option[Socket];
  function (self: Self) datagram_open(addrs: net.IpAddr[], port: i32): Result[i32, net.NetError];
  function (self: Self) datagram_send(conn: i32, data: u8[]): i32;
  function (self: Self) datagram_recv(conn: i32, max: i32, wait: time.Duration): Result[net.Recv, net.NetError];
}

pub struct Idle { kept: Cell[Kept[]], max: i32, idle: time.Duration, shared: Option[Shared], names: dns.Resolver, proxies: Cell[Option[ProxyEnv]], armed: Option[Cell[u8[]]], socks: Cell[Option[Socket][]], alternatives: Cell[Alternative[]], tickets: Cell[Resumable[]] }

// Resumable is the last session ticket an HTTP/3 server at `place` issued.
// A ticket is used once, so a resumed session cannot be linked to the one
// before it (RFC 8446 appendix C.4).
pub struct Resumable { place: __Place, ticket: quic.Ticket }

// Alternative is an origin's HTTP/3 endpoint: the UDP port an Alt-Svc field
// or offer_h3 named. `until` None holds as long as the pool. `answered` is
// the address whose server last finished a handshake.
pub struct Alternative { host: string, port: i32, h3_port: i32, until: Option[time.Instant], answered: Option[net.IpAddr] }
```

### `15 pub function (p: Idle) proxy_env(): ProxyEnv`

```fern
<<15 pub function (p: Idle) proxy_env(): ProxyEnv>>=
pub function (p: Idle) proxy_env(): ProxyEnv {
  match (p.proxies.get()) {
    Some(env) => {
      return env;
    },
    None => {}
  }
  let env = __proxies();
  p.proxies.set(Some(env));
  return env;
}
```

### `16 pub struct Kept`

```fern
<<16 pub struct Kept>>=
pub struct Kept { place: __Place, fd: i32, since: time.Instant, tls: Option[client.Session], h2: Option[h2.Conn], h3: Option[h3q.Parked], heard: HeaderMap }
```

### `17 pub function idle(): Idle`

```fern
<<17 pub function idle(): Idle>>=
pub function idle(): Idle {
  return idle_limited(64, time.duration_seconds(90 as i64));
}

pub function idle_limited(max: i32, idle: time.Duration): Idle {
  let none: Kept[] = [];
  let no_socks: Option[Socket][] = [];
  let no_alts: Alternative[] = [];
  let no_tickets: Resumable[] = [];
  return Idle { kept: cell_new(none), max: max, idle: idle, shared: None, names: dns.resolver(), proxies: cell_new(None), armed: None, socks: cell_new(no_socks), alternatives: cell_new(no_alts), tickets: cell_new(no_tickets) };
}

pub function idle_shared(): Idle {
  let rows: Driven[] = [];
  let mail: Mail[] = [];
  let dialing: string[] = [];
  let marks: u8[] = [];
  // No count limit: the pool never holds more than the handlers held at once.
  let base = idle_limited(2147483647, time.duration_seconds(90 as i64));
  return Idle { ...base, shared: Some(Shared { rows: cell_new(rows), mail: cell_new(mail), next: cell_new(3), dialing: cell_new(dialing), socks: base.socks }), armed: Some(cell_new(marks)) };
}

pub function (p: Idle) read_interest(fd: i32): i32 {
  match (p.armed) {
    Some(c) => {
      if (__has_fd(c.get(), fd)) {
        return 1 | async.WATCHED;
      }
      __mark_fd(c, fd, 1);
      return 1 | async.KEEP;
    },
    None => {
      return 1;
    }
  }
}
```

### `18 function __has_fd(marks: u8[], fd: i32): boolean`

```fern
<<18 function __has_fd(marks: u8[], fd: i32): boolean>>=
function __has_fd(marks: u8[], fd: i32): boolean {
  return fd >= 0 && fd < marks.len() && marks[fd] != 0;
}

// The cell gives up the map before the write, so the write is in place.
function __mark_fd(c: Cell[u8[]], fd: i32, mark: u8): void {
  if (fd < 0 || mark == 0 && fd >= c.get().len()) {
    return;
  }
  let none: u8[] = [];
  let marks = c.replace(none);
  while (marks.len() <= fd) {
    marks = marks.append(0);
  }
  c.set(marks.with(fd, mark));
}

// The pool owns each socket it dials. The table is indexed by the descriptor number, which is the connection id.
function __sock_at(c: Cell[Option[Socket][]], fd: i32): Option[Socket] {
  let socks = c.get();
  if (fd < 0 || fd >= socks.len()) {
    return None;
  }
  return socks[fd];
}

function __keep_sock(c: Cell[Option[Socket][]], own sock: Socket): i32 {
  let fd = sock.fd;
  let none: Option[Socket][] = [];
  let socks = c.replace(none);
  while (socks.len() <= fd) {
    socks = socks.append(None);
  }
  c.set(socks.with(fd, Some(sock)));
  return fd;
}

function __drop_sock(c: Cell[Option[Socket][]], fd: i32): i32 {
  if (fd < 0 || fd >= c.get().len()) {
    return 0;
  }
  let none: Option[Socket][] = [];
  let socks = c.replace(none);
  let (slot, rest) = socks.swap_at(fd, None);
  c.set(rest);
  match (slot) {
    Some(sock) => {
      return tcp_close(sock);
    },
    None => {}
  }
  return 0;
}
```

### `19 pub function (p: Idle) armed(fd: i32): boolean`

```fern
<<19 pub function (p: Idle) armed(fd: i32): boolean>>=
pub function (p: Idle) armed(fd: i32): boolean {
  match (p.armed) {
    Some(c) => {
      return __has_fd(c.get(), fd);
    },
    None => {
      return false;
    }
  }
}

pub function (p: Idle) disarm(fd: i32): void {
  match (p.armed) {
    Some(c) => {
      __mark_fd(c, fd, 0);
    },
    None => {}
  }
  let rows = p.kept.get();
  let i = 0;
  while (i < rows.len()) {
    if (rows[i].fd == fd) {
      p.kept.set(__kept_without(rows, i));
      __drop_sock(p.socks, fd);
      return;
    }
    i += 1;
  }
}

pub function shared_of(pool: Idle): Shared {
  match (pool.shared) {
    Some(sh) => {
      return sh;
    },
    None => {
      let rows: Driven[] = [];
      let mail: Mail[] = [];
      let dialing: string[] = [];
      return Shared { rows: cell_new(rows), mail: cell_new(mail), next: cell_new(3), dialing: cell_new(dialing), socks: pool.socks };
    }
  }
}
```

### `20 pub struct Shared`

```fern
<<20 pub struct Shared>>=
pub struct Shared { rows: Cell[Driven[]], mail: Cell[Mail[]], next: Cell[i32], dialing: Cell[string[]], socks: Cell[Option[Socket][]] }

pub struct Driven { key: string, fd: i32, tls: client.Session, h2: h2.Conn, out: u8[], wire: u8[], streams: i32, since: time.Instant, watched: boolean, writing: boolean }

// The name of a slot that a task waits on. The number is below 0, so a set
// of descriptors that `async.wait_any` takes can hold it.
pub struct MailId { number: i32 }

pub struct Mail { id: MailId, fd: i32, stream: Option[h2.StreamId], key: string, answer: Option[Result[Answer, FetchError]] }

pub struct Answer { status: i32, headers: HeaderMap, body: u8[], trailers: HeaderMap }

pub const MAIL_INTEREST: i32 = 4;

pub const SHARED_STREAMS: i32 = 100;
```

### `21 pub function (sh: Shared) quiet(): boolean`

```fern
<<21 pub function (sh: Shared) quiet(): boolean>>=
pub function (sh: Shared) quiet(): boolean {
  return sh.rows.get().len() == 0 && sh.mail.get().len() == 0 && sh.dialing.get().len() == 0;
}

pub function (sh: Shared) owns(fd: i32): boolean {
  return __driven_at(sh.rows.get(), fd) >= 0;
}

pub function (sh: Shared) adopt(key: string, fd: i32, tls: client.Session, hc: h2.Conn, now: time.Instant): void {
  sh.rows.set(sh.rows.get().append(Driven { key: key, fd: fd, tls: tls, h2: hc, out: [], wire: [], streams: 0, since: now, watched: false, writing: false }));
}

pub function (sh: Shared) pick(key: string): Option[i32] {
  for d in sh.rows.get() {
    if (d.key == key && d.streams < SHARED_STREAMS && !d.h2.closed() && !d.h2.going_away()) {
      return Some(d.fd);
    }
  }
  return None;
}

// Sends a request on the connection `fd`. None when the connection is gone or
// takes no more requests.
pub function (sh: Shared) submit(fd: i32, out: http.Outgoing): Option[MailId] {
  let rows = sh.rows.get();
  let at = __driven_at(rows, fd);
  if (at < 0) {
    return None;
  }
  let d = rows[at];
  let (sent, opened) = d.h2.request(out);
  let Some(stream) = opened else {
    return None;
  };
  sh.rows.set(rows.with(at, Driven { ...d, h2: sent.conn, out: d.out.concat(sent.output), streams: d.streams + 1 }));
  let id = sh.next_mail();
  sh.mail.set(sh.mail.get().append(Mail { id: id, fd: fd, stream: Some(stream), key: "", answer: None }));
  return Some(id);
}

function (sh: Shared) next_mail(): MailId {
  let n = sh.next.get();
  sh.next.set(n + 1);
  return MailId { number: 0 - n };
}

pub function (sh: Shared) dialing(key: string): boolean {
  for k in sh.dialing.get() {
    if (k == key) {
      return false;
    }
  }
  sh.dialing.set(sh.dialing.get().append(key));
  return true;
}

pub function (sh: Shared) dialed(key: string): void {
  let kept: string[] = [];
  for k in sh.dialing.get() {
    if (k != key) {
      kept = kept.append(k);
    }
  }
  sh.dialing.set(kept);
  let mail = sh.mail.get();
  let i = 0;
  while (i < mail.len()) {
    if (mail[i].fd < 0 && mail[i].key == key) {
      mail = mail.with(i, Mail { ...mail[i], answer: Some(Ok(Answer { status: 0, headers: headers.new(), body: [], trailers: headers.new() })) });
    }
    i += 1;
  }
  sh.mail.set(mail);
}

pub function (sh: Shared) await_connection(key: string): MailId {
  let id = sh.next_mail();
  sh.mail.set(sh.mail.get().append(Mail { id: id, fd: 0 - 1, stream: None, key: key, answer: None }));
  return id;
}

pub function (sh: Shared) take(id: MailId): Option[Result[Answer, FetchError]] {
  let mail = sh.mail.get();
  let at = __mail_at(mail, id);
  if (at < 0) {
    return Some(Err(Protocol("HTTP/2: the stream's slot is gone")));
  }
  match (mail[at].answer) {
    Some(a) => {
      sh.mail.set(__mail_without(mail, at));
      return Some(a);
    },
    None => {
      return None;
    }
  }
}

pub function (sh: Shared) abandon(id: MailId): void {
  let mail = sh.mail.get();
  let at = __mail_at(mail, id);
  if (at < 0) {
    return;
  }
  let m = mail[at];
  sh.mail.set(__mail_without(mail, at));
  let Some(stream) = m.stream else {
    return;
  };
  let rows = sh.rows.get();
  let row = __driven_at(rows, m.fd);
  if (row < 0) {
    return;
  }
  let d = rows[row];
  let step = d.h2.reset(stream, 8);
  sh.rows.set(rows.with(row, Driven { ...d, h2: step.conn, out: d.out.concat(step.output), streams: d.streams - 1, since: clock.instant() }));
}

pub function (sh: Shared) answered(): MailId[] {
  let out: MailId[] = [];
  for m in sh.mail.get() {
    match (m.answer) {
      Some(_) => {
        out = out.append(m.id);
      },
      None => {}
    }
  }
  return out;
}
```

### `22 pub function (sh: Shared) unwatched(): i32[]`

```fern
<<22 pub function (sh: Shared) unwatched(): i32[]>>=
pub function (sh: Shared) unwatched(): i32[] {
  let rows = sh.rows.get();
  let out: i32[] = [];
  let i = 0;
  while (i < rows.len()) {
    if (!rows[i].watched) {
      out = out.append(rows[i].fd);
      rows = rows.with(i, Driven { ...rows[i], watched: true });
    }
    i += 1;
  }
  sh.rows.set(rows);
  return out;
}

pub function (sh: Shared) flush(): (i32[], i32[]) {
  let rows = sh.rows.get();
  let now_waiting: i32[] = [];
  let drained: i32[] = [];
  let i = 0;
  while (i < rows.len()) {
    let d = __sealed(rows[i]);
    if (d.wire.len() > 0) {
      match (__write_rest(sh, d.fd, d.wire)) {
        Ok(rest) => {
          d = Driven { ...d, wire: rest };
        },
        Err(e) => {
          sh.rows.set(rows);
          __driven_failed(sh, d.fd, Io(e));
          return sh.flush();
        }
      }
    }
    let waits = d.wire.len() > 0;
    if (waits && !d.writing) {
      now_waiting = now_waiting.append(d.fd);
    }
    if (!waits && d.writing) {
      drained = drained.append(d.fd);
    }
    rows = rows.with(i, Driven { ...d, writing: waits });
    i += 1;
  }
  sh.rows.set(rows);
  return (now_waiting, drained);
}

// close drops a connection the caller ended, by its descriptor number, and closes its socket.
pub function (sh: Shared) close(fd: i32): i32 {
  return __drop_sock(sh.socks, fd);
}

pub function (sh: Shared) sockets(): i32[] {
  let out: i32[] = [];
  for d in sh.rows.get() {
    out = out.append(d.fd);
  }
  return out;
}
```

### `23 function __driven_kernel(sh: Shared, at: i32, d: Driven, bytes: u8[]): Option[i32]`

```fern
<<23 function __driven_kernel(sh: Shared, at: i32, d: Driven, bytes: u8[]): Option[i32]>>=
function __driven_kernel(sh: Shared, at: i32, d: Driven, bytes: u8[]): Option[i32] {
  let session = d.tls;
  if (bytes.len() == 0) {
    match (__kernel_record_on(__sock_at(sh.socks, d.fd), d.tls, clock.now())) {
      RecordTaken(step) => {
        session = step.session;
        if (step.closed) {
          __driven_failed(sh, d.fd, __closed_early(0));
          return Some(d.fd);
        }
      },
      RecordAwaited => {
        return None;
      },
      RecordsEnded => {
        __driven_failed(sh, d.fd, __closed_early(0));
        return Some(d.fd);
      },
      RecordFailed(e) => {
        __driven_failed(sh, d.fd, e);
        return Some(d.fd);
      }
    }
  }
  let fed = d.h2.read(bytes);
  let streams = __mail_answered(sh, d.fd, fed.events, d.streams);
  sh.rows.set(sh.rows.get().with(at, Driven { ...d, tls: session, h2: fed.conn, out: d.out.concat(fed.output), streams: streams, since: clock.instant() }));
  if (fed.conn.closed()) {
    __driven_failed(sh, d.fd, Protocol("HTTP/2: the connection closed before the response ended"));
    return Some(d.fd);
  }
  return None;
}

function __sealed(d: Driven): Driven {
  if (d.out.len() == 0) {
    return d;
  }
  if (d.tls.offloaded()) {
    return Driven { ...d, out: [], wire: d.wire.concat(d.out) };
  }
  match (d.tls.write(d.out)) {
    Ok(step) => {
      return Driven { ...d, tls: step.session, out: [], wire: d.wire.concat(step.output) };
    },
    Err(e) => {
      return Driven { ...d, out: [] };
    }
  }
}
```

### `24 pub function (sh: Shared) event(fd: i32, readable: boolean): Option[i32]`

```fern
<<24 pub function (sh: Shared) event(fd: i32, readable: boolean): Option[i32]>>=
function __write_rest(sh: Shared, fd: i32, data: u8[]): Result[u8[], net.NetError] {
  match (__sock_at(sh.socks, fd)) {
    Some(sock) => {
      return net.write_rest(sock, data);
    },
    None => {}
  }
  return Err(net.Other(9));
}

function __read_up_to(sh: Shared, fd: i32, max: i32): Result[u8[], net.NetError] {
  match (__sock_at(sh.socks, fd)) {
    Some(sock) => {
      return net.read_up_to(sock, max);
    },
    None => {}
  }
  return Err(net.Other(9));
}

pub function (sh: Shared) event(fd: i32, readable: boolean): Option[i32] {
  if (!readable) {
    return None;
  }
  let rows = sh.rows.get();
  let at = __driven_at(rows, fd);
  if (at < 0) {
    return None;
  }
  let d = rows[at];
  let bytes: u8[] = [];
  match (__read_up_to(sh, fd, 65536)) {
    Ok(got) => {
      bytes = got;
    },
    Err(e) => {
      return __driven_read_failed(sh, at, d, e);
    }
  }
  if (d.tls.offloaded()) {
    return __driven_kernel(sh, at, d, bytes);
  }
  if (bytes.len() == 0) {
    __driven_failed(sh, fd, __closed_early(0));
    return Some(fd);
  }
  return __driven_feed(sh, at, d, bytes);
}
```

### `25 function __driven_read_failed(sh: Shared, at: i32, d: Driven, e: net.NetError): Option[i32]`

```fern
<<25 function __driven_read_failed(sh: Shared, at: i32, d: Driven, e: net.NetError): Option[i32]>>=
function __driven_read_failed(sh: Shared, at: i32, d: Driven, e: net.NetError): Option[i32] {
  if (d.tls.offloaded()) {
    let none: u8[] = [];
    return __driven_kernel(sh, at, d, none);
  }
  if (e.eq(net.WouldBlock)) {
    return None;
  }
  __driven_failed(sh, d.fd, Io(e));
  return Some(d.fd);
}

function __driven_feed(sh: Shared, at: i32, d: Driven, bytes: u8[]): Option[i32] {
  let fd = d.fd;
  match (d.tls.read(bytes, clock.now())) {
    Ok(step) => {
      let fed = d.h2.read(step.data);
      let streams = __mail_answered(sh, fd, fed.events, d.streams);
      sh.rows.set(sh.rows.get().with(at, Driven { ...d, tls: step.session, h2: fed.conn, out: d.out.concat(step.output).concat(fed.output), streams: streams, since: clock.instant() }));
      if (fed.conn.closed() || step.closed) {
        __driven_failed(sh, fd, Protocol("HTTP/2: the connection closed before the response ended"));
        return Some(fd);
      }
      return None;
    },
    Err(f) => {
      let sent = __write_rest(sh, fd, f.alert);
      __driven_failed(sh, fd, Tls(f.error));
      return Some(fd);
    }
  }
}
```

### `26 pub function (sh: Shared) expired(now: time.Instant, idle: time.Duration): i32[]`

```fern
<<26 pub function (sh: Shared) expired(now: time.Instant, idle: time.Duration): i32[]>>=
// Drops and returns the idle connections quiet for longer than `idle`, and those the peer is closing.
pub function (sh: Shared) expired(now: time.Instant, idle: time.Duration): i32[] {
  let rows = sh.rows.get();
  let kept: Driven[] = [];
  let gone: i32[] = [];
  for d in rows {
    if (d.streams == 0 && (now.since(d.since).cmp(idle) > 0 || d.h2.going_away() || d.h2.closed())) {
      gone = gone.append(d.fd);
    } else {
      kept = kept.append(d);
    }
  }
  sh.rows.set(kept);
  return gone;
}
```

### `27 function __mail_answered(sh: Shared, fd: i32, events: h2.Event[], streams: i32): i32`

```fern
<<27 function __mail_answered(sh: Shared, fd: i32, events: h2.Event[], streams: i32): i32>>=
function __mail_answered(sh: Shared, fd: i32, events: h2.Event[], streams: i32): i32 {
  for e in events {
    match (e) {
      h2.Answered(sid, resp) => {
        streams -= __mail_deliver(sh, fd, sid, Ok(Answer { status: resp.status, headers: http.end_to_end(resp.headers), body: resp.body_bytes(), trailers: resp.trailers }));
      },
      h2.Reset(sid, code) => {
        streams -= __mail_deliver(sh, fd, sid, Err(Protocol("HTTP/2: the server reset the stream with code " + code.to_string())));
      },
      _ => {}
    }
  }
  return streams;
}

function __mail_deliver(sh: Shared, fd: i32, stream: h2.StreamId, answer: Result[Answer, FetchError]): i32 {
  let mail = sh.mail.get();
  let i = 0;
  while (i < mail.len()) {
    if (mail[i].fd == fd && mail[i].stream.is_some_and((s: h2.StreamId): boolean => s.number == stream.number)) {
      sh.mail.set(mail.with(i, Mail { ...mail[i], answer: Some(answer) }));
      return 1;
    }
    i += 1;
  }
  return 0;
}

function __driven_failed(sh: Shared, fd: i32, e: FetchError): void {
  let rows = sh.rows.get();
  let at = __driven_at(rows, fd);
  if (at >= 0) {
    sh.rows.set(__driven_without(rows, at));
  }
  let mail = sh.mail.get();
  let i = 0;
  while (i < mail.len()) {
    if (mail[i].fd == fd) {
      match (mail[i].answer) {
        Some(_) => {},
        None => {
          mail = mail.with(i, Mail { ...mail[i], answer: Some(Err(e)) });
        }
      }
    }
    i += 1;
  }
  sh.mail.set(mail);
}

function __driven_at(rows: Driven[], fd: i32): i32 {
  let i = 0;
  while (i < rows.len()) {
    if (rows[i].fd == fd) {
      return i;
    }
    i += 1;
  }
  return -1;
}

function __driven_without(rows: Driven[], skip: i32): Driven[] {
  let next = skip + 1;
  for i in next..rows.len() {
    rows = rows.with(i - 1, rows[i]);
  }
  return rows.truncate(rows.len() - 1);
}

function __mail_at(mail: Mail[], id: MailId): i32 {
  let i = 0;
  while (i < mail.len()) {
    if (mail[i].id.number == id.number) {
      return i;
    }
    i += 1;
  }
  return -1;
}

function __mail_without(mail: Mail[], skip: i32): Mail[] {
  let next = skip + 1;
  for i in next..mail.len() {
    mail = mail.with(i - 1, mail[i]);
  }
  return mail.truncate(mail.len() - 1);
}
```

### `28 pub function close_idle[T: Transport](tr: T): void`

```fern
<<28 pub function close_idle[T: Transport](tr: T): void>>=
pub function close_idle[T: Transport](tr: T): void {
  let pool = tr.idle();
  for k in pool.kept.get() {
    __close(tr, __kept_conn(k));
  }
  let none: Kept[] = [];
  pool.kept.set(none);
}
```

### `29 struct __Place`

```fern
<<29 struct __Place>>=
struct __Place { guard: boolean, host: string, port: i32, tls: string }
```

### `30 function __place_of(t: __Target, guard: boolean, roots: Option[verify.Roots]): __Place`

```fern
<<30 function __place_of(t: __Target, guard: boolean, roots: Option[verify.Roots]): __Place>>=
function __place_of(t: __Target, guard: boolean, roots: Option[verify.Roots]): __Place {
  let tls = "";
  if (t.tls) {
    tls = t.authority + " " + __roots_key(roots);
  }
  return __Place { guard: guard, host: t.host, port: t.port, tls: tls };
}

function __place_eq(a: __Place, b: __Place): boolean {
  return a.port == b.port && a.guard == b.guard && a.host == b.host && a.tls == b.tls;
}

function __place_key(p: __Place): string {
  let route = "open ";
  if (p.guard) {
    route = "global ";
  }
  let key = route + p.host + " " + p.port.to_string();
  if (p.tls.len() > 0) {
    key = key + " tls " + p.tls;
  }
  return key;
}

<<fetch connection pool trust key>>

function __take_idle[T: Transport](tr: T, place: __Place): __Conn {
  let rows = __live_kept(tr);
  let pick = rows.len() - 1;
  while (pick >= 0 && !__place_eq(rows[pick].place, place)) {
    pick -= 1;
  }
  if (pick < 0) {
    tr.idle().kept.set(rows);
    return __no_conn();
  }
  let conn = __kept_conn(rows[pick]);
  tr.idle().kept.set(__kept_without(rows, pick));
  return conn;
}

function __park[T: Transport](tr: T, place: __Place, conn: __Conn): void {
  let rows = __live_kept(tr).append(Kept { place: place, fd: conn.fd, since: tr.now(), tls: conn.tls, h2: conn.h2, h3: __h3_parked(__tickets_kept(tr.idle(), place, conn.h3)), heard: conn.heard });
  let from = 0;
  while (rows.len() - from > tr.idle().max) {
    __close(tr, __kept_conn(rows[from]));
    from += 1;
  }
  if (from > 0) {
    rows = __kept_from(rows, from);
  }
  tr.idle().kept.set(rows);
}

// Takes the rows out of the pool, so the caller updates them in place and
// sets them back.
function __live_kept[T: Transport](tr: T): Kept[] {
  let pool = tr.idle();
  let rows = pool.kept.get();
  let none: Kept[] = [];
  pool.kept.set(none);
  if (rows.len() == 0) {
    return rows;
  }
  let now = tr.now();
  let from = 0;
  while (from < rows.len() && now.since(rows[from].since).cmp(pool.idle) > 0) {
    __close(tr, __kept_conn(rows[from]));
    from += 1;
  }
  if (from == 0) {
    return rows;
  }
  return __kept_from(rows, from);
}

function __kept_conn(k: Kept): __Conn {
  return __Conn { fd: k.fd, tls: k.tls, closed: false, early: [], h2: k.h2, h3: __h3_unparked(k.h3), heard: k.heard };
}

// __tickets_kept keeps the last ticket the connection received for the
// next connection to `place`, and returns the connection without them.
function __tickets_kept(p: Idle, place: __Place, h: Option[h3q.Conn]): Option[h3q.Conn] {
  let Some(c) = h else {
    return None;
  };
  let got = c.tickets();
  if (got.len() == 0) {
    return h;
  }
  let rows = p.tickets.get();
  let kept: Resumable[] = [];
  let from = 0;
  if (rows.len() >= TICKETS_KEPT) {
    from = rows.len() - TICKETS_KEPT + 1;
  }
  for i in from..rows.len() {
    if (!__place_eq(rows[i].place, place)) {
      kept = kept.append(rows[i]);
    }
  }
  p.tickets.set(kept.append(Resumable { place: place, ticket: got[got.len() - 1] }));
  return Some(c.tickets_taken());
}

// __ticket_taken takes the ticket kept for `place` out of the pool.
function __ticket_taken(p: Idle, place: __Place): Option[quic.Ticket] {
  let kept: Resumable[] = [];
  let found: Option[quic.Ticket] = None;
  for r in p.tickets.get() {
    if (__place_eq(r.place, place)) {
      found = Some(r.ticket);
    } else {
      kept = kept.append(r);
    }
  }
  if (found.is_some()) {
    p.tickets.set(kept);
  }
  return found;
}

function __h3_parked(h: Option[h3q.Conn]): Option[h3q.Parked] {
  let Some(c) = h else {
    return None;
  };
  return Some(c.park());
}

function __h3_unparked(p: Option[h3q.Parked]): Option[h3q.Conn] {
  let Some(k) = p else {
    return None;
  };
  return Some(h3q.unpark(k));
}

function __kept_without(rows: Kept[], skip: i32): Kept[] {
  let next = skip + 1;
  for i in next..rows.len() {
    rows = rows.with(i - 1, rows[i]);
  }
  return rows.truncate(rows.len() - 1);
}

function __kept_from(rows: Kept[], from: i32): Kept[] {
  for i in from..rows.len() {
    rows = rows.with(i - from, rows[i]);
  }
  return rows.truncate(rows.len() - from);
}

// offer_h3 records that the origin at `host` and `port` serves HTTP/3 on
// UDP port `h3_port`, as an Alt-Svc field would, for as long as the pool
// lives. A request to the origin then goes over HTTP/3 first.
pub function (p: Idle) offer_h3(host: string, port: i32, h3_port: i32): void {
  __offer_h3(p, host, port, h3_port, None);
}

// note_alt_svc applies an Alt-Svc field value the origin at `host` and
// `port` sent, read at `now`.
pub function (p: Idle) note_alt_svc(host: string, port: i32, value: string, now: time.Instant): void {
  let read = alt_svc(host, value);
  if (read.clear) {
    __forget_h3(p, host, port);
    return;
  }
  if (read.h3_port > 0) {
    __offer_h3(p, host, port, read.h3_port, Some(now.add(read.max_age)));
  }
}

// h3_offered is the UDP port the origin at `host` and `port` serves HTTP/3
// on at `now`, or 0 when it offers none.
pub function (p: Idle) h3_offered(host: string, port: i32, now: time.Instant): i32 {
  for a in p.alternatives.get() {
    if (a.port == port && a.host == host) {
      if let Some(until) = a.until {
        if (now.cmp(until) >= 0) {
          __forget_h3(p, host, port);
          return 0;
        }
      }
      return a.h3_port;
    }
  }
  return 0;
}

function __offer_h3(p: Idle, host: string, port: i32, h3_port: i32, until: Option[time.Instant]): void {
  let answered: Option[net.IpAddr] = None;
  if let Some(a) = __alternative(p, host, port) {
    if (a.h3_port == h3_port) {
      answered = a.answered;
    }
  }
  __forget_h3(p, host, port);
  p.alternatives.set(p.alternatives.get().append(Alternative { host: host, port: port, h3_port: h3_port, until: until, answered: answered }));
}

function __alternative(p: Idle, host: string, port: i32): Option[Alternative] {
  for a in p.alternatives.get() {
    if (a.port == port && a.host == host) {
      return Some(a);
    }
  }
  return None;
}

// __h3_answered_from records that the server at `addr` finished a
// handshake for the origin at `host` and `port`.
function __h3_answered_from(p: Idle, host: string, port: i32, addr: net.IpAddr): void {
  let rows = p.alternatives.get();
  for i in 0..rows.len() {
    if (rows[i].port == port && rows[i].host == host) {
      p.alternatives.set(rows.with(i, Alternative { ...rows[i], answered: Some(addr) }));
      return;
    }
  }
}

function __forget_h3(p: Idle, host: string, port: i32): void {
  let kept: Alternative[] = [];
  for a in p.alternatives.get() {
    if (a.port != port || a.host != host) {
      kept = kept.append(a);
    }
  }
  p.alternatives.set(kept);
}

// AltSvc is what an Alt-Svc field value says about HTTP/3. `h3_port` is the
// alternative's UDP port, 0 when the value names none this client can use.
// `max_age` is how long the alternative holds. `clear` says the origin
// withdraws every alternative it named before.
pub struct AltSvc { h3_port: i32, max_age: time.Duration, clear: boolean }

// alt_svc reads an Alt-Svc field value (RFC 7838 section 3) sent by the
// origin at `host`. The first `h3` alternative on the origin's own host
// counts. One on another host does not: the certificate check stays with
// the origin's name, and this client does not follow it there.
pub function alt_svc(host: string, value: string): AltSvc {
  let none = AltSvc { h3_port: 0, max_age: ALT_SVC_DAY, clear: false };
  if (value.trim() == "clear") {
    return AltSvc { ...none, clear: true };
  }
  for alt in value.split(",") {
    let parts = alt.split(";");
    let port = __alt_h3_port(host, parts[0].trim());
    if (port > 0) {
      return AltSvc { ...none, h3_port: port, max_age: __alt_max_age(parts) };
    }
  }
  return none;
}

const ALT_SVC_DAY: time.Duration = time.Duration { sec: 86400, nsec: 0 };

// TICKETS_KEPT bounds the session tickets a pool keeps, one for each origin.
const TICKETS_KEPT: i32 = 64;

function __alt_h3_port(host: string, alternative: string): i32 {
  let Some(eq) = alternative.index_of("=") else {
    return 0;
  };
  if (alternative.take(eq) != "h3") {
    return 0;
  }
  let Some(authority) = alternative.drop(eq + 1).strip_quotes() else {
    return 0;
  };
  let Some(colon) = authority.last_index_of(":") else {
    return 0;
  };
  let alt_host = authority.take(colon);
  if (alt_host.len() > 0 && !alt_host.eq_ignore_ascii_case(host)) {
    return 0;
  }
  let Ok(port) = i32.from_text(authority.drop(colon + 1)) else {
    return 0;
  };
  if (port <= 0 || port > 65535) {
    return 0;
  }
  return port;
}

function __alt_max_age(parts: string[]): time.Duration {
  for i in 1..parts.len() {
    let p = parts[i].trim();
    if (p.starts_with("ma=")) {
      let Ok(seconds) = i64.from_text(p.drop(3)) else {
        return ALT_SVC_DAY;
      };
      if (seconds >= 0) {
        return time.duration_seconds(seconds);
      }
    }
  }
  return ALT_SVC_DAY;
}
```

```fern
<<fetch connection pool trust key>>=
function __roots_key(roots: Option[verify.Roots]): string {
  match (roots) {
    Some(r) => {
      let h = crypto.sha256_new();
      if let verify.PinnedServers(pins) = r.mode {
        for pin in pins {
          if (pin.len() == 32) {
            h = h.update(pin);
          }
        }
        return "pinned " + hex.encode(h.finish());
      }
      for c in r.certs {
        h = h.update(c.raw);
      }
      return hex.encode(h.finish());
    },
    None => {
      return "system";
    }
  }
}
```

```fern test name=fetch-pool-trust-mode
import "std/crypto";
import "std/hex";
import "std/tls/verify";

<<fetch connection pool trust key>>

function main(): i32 {
  let empty = __roots_key(Some(verify.pinned([])));
  let authorities = __roots_key(Some(verify.no_roots()));
  let pinned = __roots_key(Some(verify.pinned([__alloc_u8(32)])));
  if (empty == authorities || empty == pinned || pinned == authorities) {
    return 1;
  }
  return 0;
}
```

### `31 pub struct Lookup`

```fern
<<31 pub struct Lookup>>=
pub struct Lookup { dial: net.IpAddr[], named: net.IpAddr[], judged: net.IpAddr[] }

pub struct Sockets { pool: Idle, cancel: i32 }
```

### `32 pub function sockets(): Sockets`

```fern
<<32 pub function sockets(): Sockets>>=
pub function sockets(): Sockets {
  return sockets_with(idle());
}

pub function sockets_with(pool: Idle): Sockets {
  return Sockets { pool: pool, cancel: -1 };
}
```

### `33 impl Transport for Sockets`

```fern
<<33 impl Transport for Sockets>>=
impl Transport for Sockets {
  function (self: Sockets) now(): time.Instant {
    return clock.instant();
  }
  function (self: Sockets) wall(): time.Timestamp {
    return clock.now();
  }
  function (self: Sockets) random_bytes(n: i32): u8[] {
    return random_bytes(n);
  }
  function (self: Sockets) lookup(host: string, checked: boolean): Result[Lookup, dns.DnsError] {
    let none: net.IpAddr[] = [];
    let names = self.pool.names;
    if (!checked) {
      let found = names.resolve(host)?;
      return Ok(Lookup { dial: found, named: none, judged: none });
    }
    let plain = names.resolve_plain(host)?;
    let carried: net.IpAddr[] = [];
    for a in plain {
      match (names.nat64_carried(a)) {
        Some(v4) => {
          carried = carried.append(v4);
        },
        None => {
          carried = carried.append(a);
        }
      }
    }
    return Ok(Lookup { dial: names.synthesized(plain), named: plain, judged: carried });
  }
  function (self: Sockets) connect(addrs: net.IpAddr[], port: i32, timeout: time.Duration): Result[i32, net.NetError] {
    match (dns.connect_race(addrs, port, dns.DialOptions { ...dns.dial_options(), timeout: timeout })) {
      Ok(sock) => {
        return Ok(__keep_sock(self.pool.socks, sock));
      },
      Err(e) => {
        return Err(e);
      }
    }
  }
  function (self: Sockets) write(conn: i32, data: u8[]): i32 {
    match (__sock_at(self.pool.socks, conn)) {
      Some(sock) => {
        return tcp_send_bytes(sock, data);
      },
      None => {}
    }
    return -9;
  }
  function (self: Sockets) read(conn: i32, max: i32, wait: time.Duration): Result[net.Recv, net.NetError] {
    match (__sock_at(self.pool.socks, conn)) {
      Some(sock) => {
        return net.read_watched_until(sock, max, wait, self.pool.read_interest(conn), self.cancel);
      },
      None => {}
    }
    return Err(net.Other(9));
  }
  function (self: Sockets) close(conn: i32): i32 {
    match (self.pool.armed) {
      Some(c) => {
        __mark_fd(c, conn, 0);
      },
      None => {}
    }
    return __drop_sock(self.pool.socks, conn);
  }
  function (self: Sockets) idle(): Idle {
    return self.pool;
  }
  function (self: Sockets) socket(conn: i32): Option[Socket] {
    return __sock_at(self.pool.socks, conn);
  }
  function (self: Sockets) datagram_open(addrs: net.IpAddr[], port: i32): Result[i32, net.NetError] {
    if (addrs.len() == 0) {
      return Err(net.ConnectionRefused);
    }
    let sock = net.udp_socket(__unspecified(addrs[0]))?;
    match (__datagram_peer(sock, net.socket_addr(addrs[0], port))) {
      Ok(_) => {
        return Ok(__keep_sock(self.pool.socks, sock));
      },
      Err(e) => {
        let closed = net.close(sock);
        return Err(e);
      }
    }
  }
  function (self: Sockets) datagram_send(conn: i32, data: u8[]): i32 {
    let Some(sock) = __sock_at(self.pool.socks, conn) else {
      return -9;
    };
    match (net.send(sock, data)) {
      Ok(n) => {
        return n;
      },
      Err(_) => {
        return -1;
      }
    }
  }
  function (self: Sockets) datagram_recv(conn: i32, max: i32, wait: time.Duration): Result[net.Recv, net.NetError] {
    let Some(sock) = __sock_at(self.pool.socks, conn) else {
      return Err(net.Other(9));
    };
    return __datagram_watched(sock, max, wait, self.cancel);
  }
}

// __unspecified is the address a socket binds to send `like` from.
function __unspecified(like: net.IpAddr): net.SocketAddr {
  let any = "[::]:0";
  if (like.is_v4()) {
    any = "0.0.0.0:0";
  }
  let Ok(addr) = net.socket_addr_parse(any) else {
    return net.socket_addr(like, 0);
  };
  return addr;
}

function __datagram_peer(sock: Socket, peer: net.SocketAddr): Result[void, net.NetError] {
  net.set_peer(sock, peer)?;
  return net.set_nonblocking(sock, true);
}

// __datagram_watched is one datagram, or Elapsed once `wait` has passed.
function __datagram_watched(sock: Socket, max: i32, wait: time.Duration, cancel: i32): Result[net.Recv, net.NetError] {
  let until = monotonic_ns() + wait.as_nanos();
  let buf = __alloc_u8(max);
  let read = [sock.fd, async.counted(sock.fd, 1)];
  let set = if (cancel >= 0) { [cancel, 1].concat(read) } else { read };
  while (true) {
    let at = until;
    if (at - monotonic_ns() < 1000000i64) {
      at = monotonic_ns() + 1000000i64;
    }
    match (async.wait_any(set, Some(time.instant_from_nanos(at)))) {
      async.Woke(at) => {
        if (cancel >= 0 && at == 0) {
          return Ok(net.Abandoned);
        }
      },
      async.TimedOut => {
        return Ok(net.Elapsed);
      },
      async.Cancelled => {
        return Ok(net.Abandoned);
      }
    }
    match (net.recv(sock, buf)) {
      Ok(n) => {
        return Ok(net.Chunk(buf.truncate(n)));
      },
      Err(e) => {
        if (!e.eq(net.WouldBlock)) {
          return Err(e);
        }
      }
    }
  }
}
```

### `34 pub function send(req: Request): Result[HttpResponse, FetchError]`

```fern
<<34 pub function send(req: Request): Result[HttpResponse, FetchError]>>=
pub function send(req: Request): Result[HttpResponse, FetchError] {
  return __send_closing(Policy { ...public_policy(), public_only: false }, req);
}

// Sends `req` with `roots` in place of the trust of the system, for
// example `verify.pinned` for a server with a self-signed certificate.
// Private addresses are allowed, as with `send`.
pub function send_trusting(req: Request, roots: verify.Roots): Result[HttpResponse, FetchError] {
  return __send_closing(Policy { ...public_policy(), public_only: false, roots: Some(roots) }, req);
}

pub function send_public(req: Request): Result[HttpResponse, FetchError] {
  return __send_closing(public_policy(), req);
}

// A readable cancellation descriptor ends the wait for the response.
pub function send_public_until(req: Request, cancel: i32): Result[HttpResponse, FetchError] {
  let tr = Sockets { ...sockets(), cancel: cancel };
  let answer = send_on(tr, req, public_policy());
  close_idle(tr);
  return answer;
}

pub function send_public_on[T: Transport](tr: T, req: Request): Result[HttpResponse, FetchError] {
  return send_on(tr, req, public_policy());
}
```

### `35 function __send_closing(policy: Policy, req: Request): Result[HttpResponse, FetchError]`

```fern
<<35 function __send_closing(policy: Policy, req: Request): Result[HttpResponse, FetchError]>>=
function __send_closing(policy: Policy, req: Request): Result[HttpResponse, FetchError] {
  let tr = sockets();
  if (target_os() == "wasi-http") {
    return send_on(tr, req, policy);
  } else {
    let answer = send_on(tr, req, policy);
    close_idle(tr);
    return answer;
  }
}

function __proxies(): ProxyEnv {
  if (target_os() == "wasi-http") {
    return proxies("", "", "");
  } else {
    return proxy_env();
  }
}
```

### `36 pub struct Policy`

```fern
<<36 pub struct Policy>>=
pub struct Policy { public_only: boolean, proxies: ProxyEnv, roots: Option[verify.Roots], jar: Option[cookie.Jar], allow: Option[Allow] }
```

### `37 pub function public_policy(): Policy`

```fern
<<37 pub function public_policy(): Policy>>=
pub function public_policy(): Policy {
  return public_policy_via(__proxies());
}

pub function public_policy_via(proxies: ProxyEnv): Policy {
  return Policy { public_only: true, proxies: proxies, roots: None, jar: None, allow: None };
}
```

### `38 pub struct Allow`

```fern
<<38 pub struct Allow>>=
pub struct Allow { rules: __AllowRule[] }

// AllowError is the allow-list entry `allow` refused.
pub struct AllowError { entry: string }

pub function (e: AllowError) message(): string {
  return "allow-list entry \"" + e.entry + "\" is not a host, a host:port or a *.domain";
}

pub function (e: AllowError) to_string(): string {
  return e.message();
}

impl error.Error for AllowError {}

impl cmp.Display for AllowError {}

struct __AllowRule { host: string, sub: boolean, port: i32 }
```

### `39 pub function allow(entries: string[]): Result[Allow, AllowError]`

```fern
<<39 pub function allow(entries: string[]): Result[Allow, AllowError]>>=
pub function allow(entries: string[]): Result[Allow, AllowError] {
  let rules: __AllowRule[] = [];
  for e in entries {
    match (__allow_rule(e.to_lower())) {
      Some(r) => {
        rules = rules.append(r);
      },
      None => {
        return Err(AllowError { entry: e });
      }
    }
  }
  return Ok(Allow { rules: rules });
}
```

### `40 function __allow_rule(e: string): Option[__AllowRule]`

```fern
<<40 function __allow_rule(e: string): Option[__AllowRule]>>=
function __allow_rule(e: string): Option[__AllowRule] {
  match (__allow_parts(e)) {
    Some(parts) => {
      let (named, port) = parts;
      let p: i32 = 0 - 1;
      if (port.len() > 0) {
        p = __allow_port(port);
        if (p < 0) {
          return None;
        }
      }
      return __allow_host(named, e.starts_with("["), p);
    },
    None => {}
  }
  return None;
}

function __allow_host(named: string, bracketed: boolean, port: i32): Option[__AllowRule] {
  let host = named;
  let sub = !bracketed && host.starts_with("*.");
  if (sub) {
    host = host.drop(2);
  }
  if (host.ends_with(".")) {
    host = host.take(host.len() - 1);
  }
  if (host.len() == 0 || !(bracketed || host.contains_only("abcdefghijklmnopqrstuvwxyz0123456789-."))) {
    return None;
  }
  return Some(__AllowRule { host: host, sub: sub, port: port });
}

function __allow_parts(e: string): Option[(string, string)] {
  if (e.ends_with(":")) {
    return None;
  }
  if (!e.starts_with("[")) {
    match (e.split_once(":")) {
      Some(parts) => {
        return Some(parts);
      },
      None => {
        return Some((e, ""));
      }
    }
  }
  let Some(close) = e.index_of("]") else {
    return None;
  };
  let host = e.take(close).drop(1);
  let rest = e.drop(close + 1);
  if (rest.len() > 0 && !rest.starts_with(":")) {
    return None;
  }
  if (!host.contains(":") || !host.contains_only("0123456789abcdef:.")) {
    return None;
  }
  return Some((host, rest.drop(1)));
}

function __allow_port(s: string): i32 {
  if (s.len() == 0 || s.len() > 5 || s.starts_with("0") || !s.contains_only("0123456789")) {
    return 0 - 1;
  }
  match (i32.from_text(s)) {
    Ok(n) => {
      if (n <= 65535) {
        return n;
      }
    },
    Err(_) => {}
  }
  return 0 - 1;
}

function __permitted(policy: Policy, host: string, port: i32): Result[i32, FetchError] {
  match (policy.allow) {
    None => {
      return Ok(port);
    },
    Some(a) => {
      let h = host.to_lower();
      if (h.ends_with(".")) {
        h = h.take(h.len() - 1);
      }
      for r in a.rules {
        let named = h == r.host;
        if (r.sub) {
          named = h.ends_with("." + r.host);
        }
        if (named && (r.port < 0 || r.port == port)) {
          return Ok(port);
        }
      }
      return Err(Blocked(host + ":" + port.to_string() + " is not on the allow-list"));
    }
  }
}
```

### `41 pub function send_on[T: Transport](tr: T, req: Request, policy: Policy): Result[HttpResponse, FetchError]`

```fern
<<41 pub function send_on[T: Transport](tr: T, req: Request, policy: Policy): Result[HttpResponse, FetchError]>>=
pub function send_on[T: Transport](tr: T, req: Request, policy: Policy): Result[HttpResponse, FetchError] {
  let started = time.instant_nanos(tr.now());
  let cur = req;
  let hops = 0;
  while (true) {
    let hop = __with_jar(tr, cur, policy.jar);
    let resp = __send_once(tr, hop, started, policy)?;
    __stored(tr, policy.jar, hop.url, resp.headers);
    if (!__redirects(resp.status) || req.redirects == 0) {
      return Ok(resp);
    }
    if (hops >= req.redirects) {
      return Err(Redirect("more than " + req.redirects.to_string() + " redirects"));
    }
    hops += 1;
    cur = __next_hop(cur, resp)?;
  }
}
```

### The body of a response in pieces

`open` gives the status and the headers of a response when its head arrives.
The caller then reads the body a piece at a time with `next`, so the client
does not hold the body in memory. The body limit of the request does not
apply, and the client asks for no content coding. The request goes over
HTTP/2 when the server offers it, and over HTTP/1.1 if not. It does not go
over HTTP/3, and it does not share a connection with another request. A
caller that stops before the end calls `close`. The total timeout covers
the body also.

Over HTTP/2 the server sends no more than its window lets it. Each piece
that the caller takes opens the window by its size, so the client holds
at most one window of the body.

On `wasi-http` the host gives the body to the client whole, so the body
limit applies there and `next` gives the body as one piece.

```fern
<<the body of a response in pieces>>=
// A response whose body the caller reads in pieces.
pub struct Reply { status: i32, headers: HeaderMap, pull: () => Result[Option[u8[]], FetchError], shut: () => void }

// The next piece of the body, or None at its end. After an error the
// connection is closed and each later call gives None.
pub function (r: Reply) next(): Result[Option[u8[]], FetchError] {
  let pull = r.pull;
  return pull();
}

// Closes the connection of a body that the caller did not read to its end.
pub function (r: Reply) close(): void {
  let shut = r.shut;
  shut();
}

// Sends `req` and gives the response when its head arrives. Private
// addresses are allowed, as with `send`.
pub function open(req: Request): Result[Reply, FetchError] {
  return open_on(Sockets { ...sockets(), pool: idle_limited(0, time.duration_seconds(0)) }, req, Policy { ...public_policy(), public_only: false });
}

pub function open_on[T: Transport](tr: T, req: Request, policy: Policy): Result[Reply, FetchError] {
  let started = time.instant_nanos(tr.now());
  let cur = Request { ...req, decoding: Decoding { ...req.decoding, depth: 0 } };
  let hops = 0;
  while (true) {
    let hop = __with_jar(tr, cur, policy.jar);
    let reply = __open_once(tr, hop, started, policy)?;
    __stored(tr, policy.jar, hop.url, reply.headers);
    if (!__redirects(reply.status) || req.redirects == 0) {
      return Ok(reply);
    }
    reply.close();
    if (hops >= req.redirects) {
      return Err(Redirect("more than " + req.redirects.to_string() + " redirects"));
    }
    hops += 1;
    let none: u8[] = [];
    cur = __next_hop(cur, HttpResponse { status: reply.status, body: BodyBytes(none), headers: reply.headers, trailers: headers.new(), background: None })?;
  }
}

function __open_once[T: Transport](tr: T, req: Request, started: i64, policy: Policy): Result[Reply, FetchError] {
  let t = __target_of(req.url, policy)?;
  match (__request_ok(req)) {
    Ok(_) => {},
    Err(e) => {
      return Err(e);
    }
  }
  if (target_os() == "wasi-http") {
    return Ok(reply_of(__send_hosted(req, t)?));
  } else {
    return __open_dialled(tr, req, t, started, policy);
  }
}

// A response that the program holds whole, as a Reply of one piece.
pub function reply_of(resp: HttpResponse): Reply {
  let left = cell_new(Some(resp.body_bytes()));
  return Reply { status: resp.status, headers: resp.headers, pull: (): Result[Option[u8[]], FetchError] => Ok(__taken(left)), shut: (): void => { let dropped = __taken(left); } };
}

function __taken(left: Cell[Option[u8[]]]): Option[u8[]] {
  let piece = left.get();
  left.set(None);
  if let Some(bytes) = piece {
    if (bytes.len() == 0) {
      return None;
    }
  }
  return piece;
}

function __open_dialled[T: Transport](tr: T, req: Request, t: __Target, started: i64, policy: Policy): Result[Reply, FetchError] {
  let up = __upload(req)?;
  __origin_checked(tr, t, policy)?;
  let guard = policy.public_only && t.direct;
  match (__open_attempt(tr, req, t, started, guard, policy.roots, true)) {
    Err(e) => {
      if (__reset(e) && http.method_idempotent(req.method)) {
        return __open_attempt(tr, req, t, started, guard, policy.roots, false);
      }
      return Err(e);
    },
    Ok(reply) => {
      return Ok(reply);
    }
  }
}

function __open_attempt[T: Transport](tr: T, req: Request, t: __Target, started: i64, guard: boolean, roots: Option[verify.Roots], reuse: boolean): Result[Reply, FetchError] {
  let place = __place_of(t, guard, roots);
  let conn = __no_conn();
  if (reuse && http.method_idempotent(req.method)) {
    conn = __take_idle_for(tr, place, req);
  }
  if (conn.fd < 0) {
    conn = __connect(tr, t, req, guard, roots)?;
  }
  if let Some(hc) = conn.h2 {
    return __open_h2(tr, req, t, started, place, conn, hc);
  }
  match (__h1_sent(tr, conn, req, t, started)) {
    Ok(c) => {
      conn = c;
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
  let opened = __open_head(tr, conn, req, t, started, place);
  if (opened.is_err()) {
    tr.close(conn.fd);
  }
  return opened;
}

function __open_h2[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, conn: __Conn, hc: h2.Conn): Result[Reply, FetchError] {
  let (asked, stream) = match (__h2_asked(__H2Call { conn: conn, h2: hc, out: [], up: __no_upload() }, req, t)) {
    Ok(asked) => asked,
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    },
  };
  let call = __H2Call { ...asked, h2: asked.h2.in_pieces(stream) };
  match (__h2_headed(tr, req, started, call, stream)) {
    Ok(headed) => {
      return Ok(__h2_reply(tr, t, req, started, place, headed, stream));
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
}

// What the events of a stream gave: the head of the response, the pieces of
// its body that the caller did not take, and whether the body ended.
struct __H2Got { head: Option[HttpResponse], pieces: u8[][], ended: boolean }

function __h2_sorted(events: h2.Event[], stream: h2.StreamId, got: __H2Got): Result[__H2Got, FetchError] {
  let head = got.head;
  let pieces = got.pieces;
  let ended = got.ended;
  for e in events {
    match (e) {
      h2.Answered(sid, resp) => {
        if (sid.number == stream.number) {
          head = Some(resp);
        }
      },
      h2.StreamData(sid, bytes) => {
        if (sid.number == stream.number) {
          pieces = pieces.append(bytes);
        }
      },
      h2.StreamEnd(sid, trailers) => {
        if (sid.number == stream.number) {
          ended = true;
        }
      },
      h2.Reset(sid, code) => {
        if (sid.number == stream.number) {
          return Err(Protocol("HTTP/2: the server reset the stream with code " + code.to_string()));
        }
      },
      h2.Closed(code, reason) => {
        if (!ended) {
          return Err(Protocol("HTTP/2: " + reason));
        }
      },
      _ => {}
    }
  }
  return Ok(__H2Got { head: head, pieces: pieces, ended: ended });
}

struct __H2Headed { call: __H2Call, got: __H2Got }

// Sends the request of `call`, and reads until the head of the response.
function __h2_headed[T: Transport](tr: T, req: Request, started: i64, call: __H2Call, stream: h2.StreamId): Result[__H2Headed, FetchError] {
  let got = __H2Got { head: None, pieces: [], ended: false };
  while (true) {
    let conn = __send_all(tr, call.conn, call.out)?;
    if (__h2_feeds(call, stream)) {
      call = __h2_fed(tr, req, started, __H2Call { ...call, conn: conn, out: [] }, stream)?;
      continue;
    }
    let read = __recv_bounded(tr, conn, req.timeouts, started, 65536)?;
    if (read.bytes.len() == 0) {
      return Err(__closed_early(0));
    }
    let step = call.h2.read(read.bytes);
    call = __H2Call { ...call, conn: read.conn, h2: step.conn, out: step.output };
    got = __h2_sorted(step.events, stream, got)?;
    if (got.head.is_some()) {
      return Ok(__H2Headed { call: __H2Call { ...call, conn: __send_all(tr, call.conn, call.out)?, out: [] }, got: got });
    }
    if (call.h2.closed()) {
      return Err(Protocol("HTTP/2: the connection closed before the response ended"));
    }
  }
}

// The stream of a response over HTTP/2 whose body the caller reads. `keep`
// is false when the answer came before the end of the body of the request.
struct __H2Flow { line: Cell[__Line], h2: Cell[Option[h2.Conn]], stream: h2.StreamId, pieces: Cell[u8[][]], ended: Cell[boolean], done: Cell[boolean], keep: boolean, place: __Place, timeouts: Timeouts, started: i64 }

function __h2_reply[T: Transport](tr: T, t: __Target, req: Request, started: i64, place: __Place, headed: __H2Headed, stream: h2.StreamId): Reply {
  let none: u8[][] = [];
  let f = __H2Flow { line: cell_new(__line_of(__no_conn())), h2: cell_new(None), stream: stream, pieces: cell_new(none), ended: cell_new(false), done: cell_new(false), keep: !headed.call.up.open, place: place, timeouts: req.timeouts, started: started };
  f.line.set(__line_of(headed.call.conn));
  f.h2.set(Some(headed.call.h2));
  f.pieces.set(headed.got.pieces);
  f.ended.set(headed.got.ended);
  let status = 0;
  let fields = headers.new();
  if let Some(head) = headed.got.head {
    status = head.status;
    fields = head.headers;
  }
  __note_alternatives(tr, t, fields);
  return Reply { status: status, headers: http.end_to_end(fields), pull: (): Result[Option[u8[]], FetchError] => __h2_next(tr, f), shut: (): void => __h2_end(tr, f, false) };
}

function __h2_of(f: __H2Flow): h2.Conn {
  match (f.h2.get()) {
    Some(hc) => {
      return hc;
    },
    None => {
      return h2.client(h2.config()).conn;
    }
  }
}

function __h2_conn(f: __H2Flow): __Conn {
  let l = f.line.get();
  return __Conn { ...__no_conn(), fd: l.fd, tls: l.tls, closed: l.closed, heard: l.heard };
}

// Ends the body: the connection goes to the idle set when `keep` is true
// and it can take another stream, and closes if not.
function __h2_end[T: Transport](tr: T, f: __H2Flow, keep: boolean): void {
  if (f.done.get()) {
    return;
  }
  f.done.set(true);
  let hc = __h2_of(f);
  let conn = __h2_conn(f);
  if (keep && !conn.closed && !hc.closed() && !hc.going_away()) {
    __park(tr, f.place, __Conn { ...conn, h2: Some(hc) });
  } else {
    __close(tr, conn);
  }
}

function __h2_next[T: Transport](tr: T, f: __H2Flow): Result[Option[u8[]], FetchError] {
  if (f.done.get()) {
    return Ok(None);
  }
  match (__h2_step(tr, f)) {
    Ok(piece) => {
      return Ok(piece);
    },
    Err(e) => {
      __h2_end(tr, f, false);
      return Err(e);
    }
  }
}

// The next piece that the stream holds, or the next one that the server
// sends. The bytes of a piece that the caller takes open the window of the
// server again.
function __h2_step[T: Transport](tr: T, f: __H2Flow): Result[Option[u8[]], FetchError] {
  while (true) {
    let pieces = f.pieces.get();
    if (pieces.len() > 0) {
      let piece = pieces[0];
      f.pieces.set(pieces.drop(1));
      let credit = __h2_of(f).consumed(f.stream, piece.len());
      f.h2.set(Some(credit.conn));
      f.line.set(__line_of(__send_all(tr, __h2_conn(f), credit.output)?));
      return Ok(Some(piece));
    }
    if (f.ended.get()) {
      __h2_end(tr, f, f.keep);
      return Ok(None);
    }
    let read = __recv_bounded(tr, __h2_conn(f), f.timeouts, f.started, 65536)?;
    if (read.bytes.len() == 0) {
      return Err(__closed_early(0));
    }
    let step = __h2_of(f).read(read.bytes);
    let shut = step.conn.closed();
    f.h2.set(Some(step.conn));
    f.line.set(__line_of(__send_all(tr, read.conn, step.output)?));
    let none: u8[][] = [];
    let got = __h2_sorted(step.events, f.stream, __H2Got { head: None, pieces: none, ended: false })?;
    let empty = got.pieces.len() == 0;
    f.pieces.set(got.pieces);
    if (got.ended) {
      f.ended.set(true);
    } else if (empty && shut) {
      return Err(Protocol("HTTP/2: the connection closed before the response ended"));
    }
  }
}

// An HTTP/1.x connection as a cell can hold it.
struct __Line { fd: i32, tls: Option[client.Session], closed: boolean, heard: HeaderMap }

function __line_of(conn: __Conn): __Line {
  return __Line { fd: conn.fd, tls: conn.tls, closed: conn.closed, heard: conn.heard };
}

function __conn_of(f: __Flow): __Conn {
  let l = f.line.get();
  return __Conn { ...__no_conn(), fd: l.fd, tls: l.tls, closed: l.closed, heard: l.heard };
}

struct __Flow { line: Cell[__Line], pending: Cell[u8[]], left: Cell[i64], chunks: Cell[http.ChunkDecoder], kind: http.ResponseBody, done: Cell[boolean], keep: boolean, place: __Place, timeouts: Timeouts, started: i64 }

function __open_head[T: Transport](tr: T, conn: __Conn, req: Request, t: __Target, started: i64, place: __Place): Result[Reply, FetchError] {
  let buf: u8[] = [];
  let from = 0;
  let eof = false;
  while (true) {
    match (http.parse_response_head_from(buf, from, req.method, req.limits, conn.heard)) {
      HeadComplete(head) => {
        if (head.status == 101) {
          return Err(Protocol("a protocol switch the client did not ask for"));
        }
        if (!__interim(head.status)) {
          __note_alternatives(tr, t, head.headers);
          return Ok(__reply_of(tr, __Conn { ...conn, heard: head.headers }, head, __tail(buf, from + head.len), req, started, place));
        }
        from += head.len;
        if (from > req.limits.header_bytes) {
          return Err(Protocol("interim responses past the header budget"));
        }
        continue;
      },
      HeadIncomplete => {
        if (eof) {
          return Err(__ended_short(conn, buf.len() - from));
        }
      },
      HeadMalformed(code) => {
        return Err(__rejected(code));
      }
    }
    let got = __recv_bounded(tr, conn, req.timeouts, started, __read_size(buf.len()))?;
    conn = got.conn;
    if (got.bytes.len() == 0) {
      eof = true;
    } else {
      buf = __append_bytes(buf, got.bytes);
    }
  }
}

function __tail(buf: u8[], at: i32): u8[] {
  let b = buf_new(buf.len() - at);
  buf_push_bytes_range(b, buf, at, buf.len());
  let out = buf_take_bytes(b);
  buf_free(b);
  return out;
}

function __reply_of[T: Transport](tr: T, conn: __Conn, head: http.HttpResponseHead, rest: u8[], req: Request, started: i64, place: __Place): Reply {
  let left = 0i64;
  if let BodyOfLength(n) = head.body {
    left = n;
  }
  let alone = rest.len() == 0;
  let none: u8[] = [];
  let f = __Flow { line: cell_new(__line_of(__no_conn())), pending: cell_new(none), left: cell_new(left), chunks: cell_new(http.chunk_decoder(req.limits)), kind: head.body, done: cell_new(false), keep: head.keep_alive, place: place, timeouts: req.timeouts, started: started };
  f.line.set(__line_of(conn));
  f.pending.set(rest);
  if (__no_body(head.body)) {
    __flow_end(tr, f, f.keep && alone);
  }
  return Reply { status: head.status, headers: http.end_to_end(head.headers), pull: (): Result[Option[u8[]], FetchError] => __flow_next(tr, f), shut: (): void => __flow_end(tr, f, false) };
}

function __no_body(kind: http.ResponseBody): boolean {
  match (kind) {
    BodyNone => {
      return true;
    },
    BodyOfLength(n) => {
      return n == 0i64;
    },
    _ => {
      return false;
    }
  }
}

// Ends the body: the connection goes to the idle set when `keep` is true,
// and closes if not.
function __flow_end[T: Transport](tr: T, f: __Flow, keep: boolean): void {
  if (f.done.get()) {
    return;
  }
  f.done.set(true);
  let conn = __conn_of(f);
  if (keep && !conn.closed) {
    __park(tr, f.place, conn);
  } else {
    __close(tr, conn);
  }
}

function __flow_next[T: Transport](tr: T, f: __Flow): Result[Option[u8[]], FetchError] {
  if (f.done.get()) {
    return Ok(None);
  }
  match (__flow_step(tr, f)) {
    Ok(piece) => {
      return Ok(piece);
    },
    Err(e) => {
      __flow_end(tr, f, false);
      return Err(e);
    }
  }
}

function __flow_take[T: Transport](tr: T, f: __Flow): Result[u8[], FetchError] {
  let pending = f.pending.get();
  if (pending.len() > 0) {
    let none: u8[] = [];
    f.pending.set(none);
    return Ok(pending);
  }
  let got = __recv_bounded(tr, __conn_of(f), f.timeouts, f.started, 65536)?;
  f.line.set(__line_of(got.conn));
  return Ok(got.bytes);
}

function __flow_step[T: Transport](tr: T, f: __Flow): Result[Option[u8[]], FetchError] {
  match (f.kind) {
    BodyNone => {
      return Ok(None);
    },
    BodyOfLength(n) => {
      return __flow_counted(tr, f);
    },
    BodyToClose => {
      let bytes = __flow_take(tr, f)?;
      if (bytes.len() > 0) {
        return Ok(Some(bytes));
      }
      if (__cut(__conn_of(f))) {
        return Err(Tls(tls.Truncated));
      }
      __flow_end(tr, f, false);
      return Ok(None);
    },
    BodyChunked => {
      return __flow_chunked(tr, f);
    }
  }
}

function __flow_counted[T: Transport](tr: T, f: __Flow): Result[Option[u8[]], FetchError] {
  let bytes = __flow_take(tr, f)?;
  if (bytes.len() == 0) {
    return Err(__ended_short(__conn_of(f), 1));
  }
  let left = f.left.get();
  if (bytes.len() as i64 > left) {
    // Bytes after the body: the connection is not usable again.
    let piece = bytes.slice(0, left as i32);
    __flow_end(tr, f, false);
    return Ok(Some(piece));
  }
  f.left.set(left - bytes.len() as i64);
  if (left == bytes.len() as i64) {
    __flow_end(tr, f, f.keep);
  }
  return Ok(Some(bytes));
}

function __flow_chunked[T: Transport](tr: T, f: __Flow): Result[Option[u8[]], FetchError] {
  while (true) {
    let bytes = __flow_take(tr, f)?;
    if (bytes.len() == 0) {
      return Err(__ended_short(__conn_of(f), 1));
    }
    match (f.chunks.get().feed(bytes)) {
      ChunkData(d, out) => {
        // The decoder counts the room of one body in memory. This body
        // goes to the caller, so each piece starts with the whole room.
        f.chunks.set(http.ChunkDecoder { ...d, room: 2147483647 });
        if (out.len() > 0) {
          return Ok(Some(out));
        }
      },
      ChunkEnd(out, trailers, rest) => {
        __flow_end(tr, f, f.keep && rest.len() == 0);
        if (out.len() > 0) {
          return Ok(Some(out));
        }
        return Ok(None);
      },
      ChunkRefused(code) => {
        return Err(__rejected(code));
      }
    }
  }
}
```

### `42 function __with_jar[T: Transport](tr: T, req: Request, jar: Option[cookie.Jar]): Request`

```fern
<<42 function __with_jar[T: Transport](tr: T, req: Request, jar: Option[cookie.Jar]): Request>>=
function __with_jar[T: Transport](tr: T, req: Request, jar: Option[cookie.Jar]): Request {
  match (jar) {
    Some(j) => {
      match (j.header(req.url, tr.wall())) {
        Some(v) => {
          let all = v;
          match (req.headers.get("cookie")) {
            Some(given) => {
              all = given + "; " + v;
            },
            None => {}
          }
          return Request { ...req, headers: req.headers.set("Cookie", all) };
        },
        None => {
          return req;
        }
      }
    },
    None => {
      return req;
    }
  }
}

function __stored[T: Transport](tr: T, jar: Option[cookie.Jar], request_url: string, h: HeaderMap): void {
  match (jar) {
    Some(j) => {
      j.store(request_url, h, tr.wall());
    },
    None => {}
  }
}

function __redirects(status: i32): boolean {
  return status == 301 || status == 302 || status == 303 || status == 307 || status == 308;
}

function __next_hop(cur: Request, resp: HttpResponse): Result[Request, FetchError] {
  let location = "";
  match (resp.headers.get("location")) {
    Some(l) => {
      location = l;
    },
    None => {
      return Err(Redirect("a " + resp.status.to_string() + " without a Location"));
    }
  }
  let target = "";
  match (url.resolve(cur.url, location)) {
    Ok(t) => {
      target = t;
    },
    Err(_) => {
      return Err(Redirect("a Location that is not a URL"));
    }
  }
  let next = Request { ...cur, url: target };
  if (__rewrites_to_get(resp.status, cur.method)) {
    let none: u8[] = [];
    next = Request { ...next, method: "GET", body: BodyBytes(none), headers: __without(next.headers, ["content-type", "content-length"]) };
  }
  if (!__same_origin(cur.url, target)) {
    next = Request { ...next, headers: __without(next.headers, ["authorization", "proxy-authorization", "cookie"]) };
  }
  return Ok(next);
}

function __rewrites_to_get(status: i32, method: string): boolean {
  if (status == 303) {
    return method != "HEAD";
  }
  return (status == 301 || status == 302) && method == "POST";
}

function __without(h: HeaderMap, names: string[]): HeaderMap {
  let out = headers.new();
  let i = 0;
  while (i < h.names.len()) {
    if (!__holds(names, h.names[i])) {
      out = out.append(h.names[i], h.values[i]);
    }
    i += 1;
  }
  return out;
}

function __holds(names: string[], name: string): boolean {
  for n in names {
    if (n.eq_ignore_ascii_case(name)) {
      return true;
    }
  }
  return false;
}

function __same_origin(a: string, b: string): boolean {
  let ua = url.Url { scheme: "", host: "", port: 0, path: "", query: "", fragment: "" };
  let ub = ua;
  match (url.parse(a)) {
    Ok(p) => {
      ua = p;
    },
    Err(_) => {
      return false;
    }
  }
  match (url.parse(b)) {
    Ok(p) => {
      ub = p;
    },
    Err(_) => {
      return false;
    }
  }
  return ua.scheme.to_lower() == ub.scheme.to_lower() && ua.host.to_lower() == ub.host.to_lower() && __effective_port(ua) == __effective_port(ub);
}

function __effective_port(u: url.Url): i32 {
  if (u.port != 0) {
    return u.port;
  }
  if (u.scheme == "https") {
    return 443;
  }
  return 80;
}
```

### `43 function __send_once[T: Transport](tr: T, req: Request, started: i64, policy: Policy): Result[HttpResponse,...`

```fern
<<43 function __send_once[T: Transport](tr: T, req: Request, started: i64, policy: Policy): Result[HttpResponse,...>>=
function __send_once[T: Transport](tr: T, req: Request, started: i64, policy: Policy): Result[HttpResponse, FetchError] {
  let t = __target_of(req.url, policy)?;
  match (__request_ok(req)) {
    Ok(_) => {},
    Err(e) => {
      return Err(e);
    }
  }
  if (target_os() == "wasi-http") {
    return __send_hosted(req, t);
  } else {
    return __send_dialled(tr, req, t, started, policy);
  }
}

function __send_dialled[T: Transport](tr: T, req: Request, t: __Target, started: i64, policy: Policy): Result[HttpResponse, FetchError] {
  // A file body that cannot be sent is refused before the dial.
  let up = __upload(req)?;
  __origin_checked(tr, t, policy)?;
  let guard = policy.public_only && t.direct;
  let first = __attempt(tr, req, t, started, guard, policy.roots, true);
  match (first) {
    Err(e) => {
      if (__reset(e) && http.method_idempotent(req.method)) {
        return __attempt(tr, req, t, started, guard, policy.roots, false);
      }
      return Err(e);
    },
    Ok(resp) => {
      return Ok(resp);
    }
  }
}

function __origin_checked[T: Transport](tr: T, t: __Target, policy: Policy): Result[void, FetchError] {
  if (!policy.public_only || t.direct) {
    return Ok(());
  }
  // Every transport names and judges an IPv4 literal as itself.
  if (net.is_global_ipv4(t.origin)) {
    return Ok(());
  }
  if (!t.origin.contains(":")) {
    match (net.ipv4_parse(t.origin)) {
      Ok(a) => {
        return __global_addr(a, a);
      },
      Err(_) => {}
    }
  }
  let checked = __resolve(tr, t.origin, true)?;
  return Ok(());
}

function __reset(e: FetchError): boolean {
  match (e) {
    Io(n) => {
      return n.eq(net.ConnectionReset) || n.eq(net.ConnectionAborted) || n.eq(net.Other(errno.EPIPE));
    },
    _ => {
      return false;
    }
  }
}

function __attempt[T: Transport](tr: T, req: Request, t: __Target, started: i64, guard: boolean, roots: Option[verify.Roots], reuse: boolean): Result[HttpResponse, FetchError] {
  let place = __place_of(t, guard, roots);
  if (!req.http1) {
    if let Some(r) = __over_h3(tr, req, t, started, place, guard, roots, reuse) {
      return r;
    }
  }
  let conn = __no_conn();
  if (reuse && http.method_idempotent(req.method)) {
    conn = __take_idle_for(tr, place, req);
  }
  if (conn.fd < 0) {
    if (__shares(req, t)) {
      match (tr.idle().shared) {
        Some(sh) => {
          return __attempt_shared(tr, req, t, started, place, guard, roots, sh);
        },
        None => {}
      }
    }
    conn = __connect(tr, t, req, guard, roots)?;
  }
  return __attempt_opened(tr, req, t, started, place, conn);
}

// A body from a file has a connection of its own: the task feeds the pieces,
// and a shared connection takes a whole body from its loop.
function __shares(req: Request, t: __Target): boolean {
  return t.tls && async.in_task() && !__from_file(req) && !req.http1;
}

// An idle connection for `req`. A request for HTTP/1.1 only leaves an idle
// HTTP/2 connection where it is. Each other request takes an HTTP/2
// connection before an HTTP/1.1 connection.
function __take_idle_for[T: Transport](tr: T, place: __Place, req: Request): __Conn {
  let rows = __live_kept(tr);
  let pick = -1;
  if (!req.http1) {
    pick = __kept_at(rows, place, true);
  }
  if (pick < 0) {
    pick = __kept_at(rows, place, false);
  }
  if (pick < 0) {
    tr.idle().kept.set(rows);
    return __no_conn();
  }
  let conn = __kept_conn(rows[pick]);
  tr.idle().kept.set(__kept_without(rows, pick));
  return conn;
}

// The newest row of `rows` for `place` that is an HTTP/2 connection, or
// that is not one, as `h2` says. -1 when there is none.
function __kept_at(rows: Kept[], place: __Place, h2: boolean): i32 {
  let pick = rows.len() - 1;
  while (pick >= 0) {
    if (__place_eq(rows[pick].place, place) && rows[pick].h2.is_some() == h2) {
      return pick;
    }
    pick -= 1;
  }
  return -1;
}

function __from_file(req: Request): boolean {
  match (req.body) {
    BodyFile(path) => {
      return true;
    },
    BodyFileRanges(path, ranges, seams) => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __attempt_opened[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, conn: __Conn): Result[HttpResponse, FetchError] {
  if let Some(hc) = conn.h2 {
    return __attempt_h2(tr, req, t, started, place, conn, hc);
  }
  return __attempt_h1(tr, req, t, started, place, conn);
}

function __attempt_shared[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, guard: boolean, roots: Option[verify.Roots], sh: Shared): Result[HttpResponse, FetchError] {
  let fd = -1;
  match (__shared_socket(tr, req, t, started, __place_key(place), guard, roots, sh)?) {
    OnLoop(socket) => {
      fd = socket;
    },
    OnTask(conn) => {
      return __attempt_opened(tr, req, t, started, place, conn);
    }
  }
  let Some(id) = sh.submit(fd, __outgoing(req, t)) else {
    return Err(Io(net.ConnectionReset));
  };
  let a = __shared_wait(tr, req, started, sh, id)?;
  return __decoded(HttpResponse { status: a.status, body: BodyBytes(a.body), headers: a.headers, trailers: a.trailers, background: None }, req);
}
```

### `44 enum __SharedPick`

```fern
<<44 enum __SharedPick>>=
enum __SharedPick { OnLoop(i32), OnTask(__Conn) }
```

### `45 function __shared_socket[T: Transport](tr: T, req: Request, t: __Target, started: i64, key: string, guard: ...`

```fern
<<45 function __shared_socket[T: Transport](tr: T, req: Request, t: __Target, started: i64, key: string, guard: ...>>=
function __shared_socket[T: Transport](tr: T, req: Request, t: __Target, started: i64, key: string, guard: boolean, roots: Option[verify.Roots], sh: Shared): Result[__SharedPick, FetchError] {
  while (true) {
    if let Some(fd) = sh.pick(key) {
      return Ok(OnLoop(fd));
    }
    if (sh.dialing(key)) {
      match (__connect(tr, t, req, guard, roots)) {
        Ok(conn) => {
          let adopted = __shared_adopted(sh, key, conn, tr.now());
          sh.dialed(key);
          if let Some(fd) = adopted {
            return Ok(OnLoop(fd));
          }
          return Ok(OnTask(conn));
        },
        Err(e) => {
          sh.dialed(key);
          return Err(e);
        }
      }
    }
    let woke = __shared_wait(tr, req, started, sh, sh.await_connection(key))?;
  }
}

// Gives `conn` to the loop when it is an HTTP/2 connection over TLS, and
// returns its descriptor. None when the task keeps the connection.
function __shared_adopted(sh: Shared, key: string, conn: __Conn, now: time.Instant): Option[i32] {
  let (Some(hc), Some(s)) = (conn.h2, conn.tls) else {
    return None;
  };
  sh.adopt(key, conn.fd, s, hc, now);
  return Some(conn.fd);
}

function __shared_wait[T: Transport](tr: T, req: Request, started: i64, sh: Shared, id: MailId): Result[Answer, FetchError] {
  while (true) {
    let left_ms = req.timeouts.total.as_millis() - (time.instant_nanos(tr.now()) - started) / 1000000;
    let wait_ms = req.timeouts.inactivity.as_millis();
    let bound = Inactivity;
    if (left_ms < wait_ms) {
      wait_ms = left_ms;
      bound = Total;
    }
    if (wait_ms <= 0) {
      sh.abandon(id);
      return Err(Timeout(bound));
    }
    match (async.wait_any([id.number, MAIL_INTEREST], Some(tr.now().add(time.duration_millis(wait_ms))))) {
      Woke(i) => {},
      TimedOut => {
        sh.abandon(id);
        return Err(Timeout(bound));
      },
      Cancelled => {
        sh.abandon(id);
        return Err(FetchError.Cancelled);
      }
    }
    match (sh.take(id)) {
      Some(answer) => {
        return answer;
      },
      None => {}
    }
  }
}

function __attempt_h1[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, conn: __Conn): Result[HttpResponse, FetchError] {
  match (__h1_sent(tr, conn, req, t, started)) {
    Ok(c) => {
      conn = c;
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
  match (__read_response(tr, conn, req, started)) {
    Ok(read) => {
      if (read.keep) {
        __park(tr, place, read.conn);
      } else {
        __close(tr, read.conn);
      }
      return __decoded(__noted(tr, t, read.response), req);
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
}

function __h1_sent[T: Transport](tr: T, conn: __Conn, req: Request, t: __Target, started: i64): Result[__Conn, FetchError] {
  let up = __upload(req)?;
  let Some(f) = up.file else {
    return __send_all(tr, conn, __wire(req, t, req.body.bytes(), 0 as i64));
  };
  let none: u8[] = [];
  conn = __send_all(tr, conn, __wire(req, t, none, up.left))?;
  let left = up.left;
  let i = 0;
  while (true) {
    __in_time(tr, req, started)?;
    let Some(piece) = f.piece(i) else {
      break;
    };
    conn = __send_all(tr, conn, piece)?;
    left -= piece.len() as i64;
    i += 1;
  }
  if (left != 0 as i64) {
    return Err(__file_changed());
  }
  return Ok(conn);
}

function __attempt_h2[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, conn: __Conn, hc: h2.Conn): Result[HttpResponse, FetchError] {
  let (call, stream) = match (__h2_asked(__H2Call { conn: conn, h2: hc, out: [], up: __no_upload() }, req, t)) {
    Ok(asked) => asked,
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    },
  };
  match (__h2_answered(tr, req, started, call, stream)) {
    Ok(done) => {
      // An answer that came before the end of the body leaves a stream that
      // the server can hold open.
      if (done.0.h2.closed() || done.0.h2.going_away() || done.0.up.open) {
        __close(tr, done.0.conn);
      } else {
        __park(tr, place, __Conn { ...done.0.conn, h2: Some(done.0.h2) });
      }
      return __decoded(__noted(tr, t, HttpResponse { ...done.1, headers: http.end_to_end(done.1.headers) }), req);
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
}

// __h2_asked opens the stream of the request. A body from a file comes
// after, from __h2_fed.
function __h2_asked(call: __H2Call, req: Request, t: __Target): Result[(__H2Call, h2.StreamId), FetchError] {
  let up = __upload(req)?;
  let (sent, opened) = __h2_stream(call.h2, req, t, up);
  let Some(stream) = opened else {
    return Err(Io(net.ConnectionReset));
  };
  return Ok((__H2Call { ...call, h2: sent.conn, out: sent.output, up: up }, stream));
}

function __h2_stream(hc: h2.Conn, req: Request, t: __Target, up: __Upload): (h2.Step, Option[h2.StreamId]) {
  if (up.open) {
    return hc.request_producing(__outgoing_head(req, t, up.left));
  }
  return hc.request(__outgoing(req, t));
}

// The stream takes a piece when it holds less than one. When the window of
// the server is shut, the caller reads, and waits for it to open.
function __h2_feeds(call: __H2Call, stream: h2.StreamId): boolean {
  return call.up.open && call.h2.producing(stream) && call.h2.pending(stream) < 65536;
}

// __h2_fed gives the next piece of the file to the stream, or ends the body.
function __h2_fed[T: Transport](tr: T, req: Request, started: i64, call: __H2Call, stream: h2.StreamId): Result[__H2Call, FetchError] {
  __in_time(tr, req, started)?;
  let Some(f) = call.up.file else {
    return Ok(call);
  };
  let Some(piece) = f.piece(call.up.next) else {
    if (call.up.left != 0 as i64) {
      return Err(__file_changed());
    }
    let ended = call.h2.end(stream, headers.new());
    return Ok(__H2Call { ...call, h2: ended.conn, out: ended.output, up: __Upload { ...call.up, open: false } });
  };
  let step = call.h2.write(stream, piece);
  return Ok(__H2Call { ...call, h2: step.conn, out: step.output, up: __Upload { ...call.up, next: call.up.next + 1, left: call.up.left - piece.len() as i64 } });
}

// __noted applies the Alt-Svc fields of a response read over TCP from the
// origin itself. A proxy's answer and a plain-http origin offer nothing: the
// alternative's certificate is checked against the origin's name.
function __noted[T: Transport](tr: T, t: __Target, resp: HttpResponse): HttpResponse {
  __note_alternatives(tr, t, resp.headers);
  return resp;
}

function __note_alternatives[T: Transport](tr: T, t: __Target, h: HeaderMap): void {
  if (!t.tls || !t.direct) {
    return;
  }
  for v in h.get_all("alt-svc") {
    tr.idle().note_alt_svc(t.origin, t.port, v, tr.now());
  }
}
```

### `46 struct __H2Call`

```fern
<<46 struct __H2Call>>=
struct __H2Call { conn: __Conn, h2: h2.Conn, out: u8[], up: __Upload }
```

### `47 function __h2_answered[T: Transport](tr: T, req: Request, started: i64, call: __H2Call, stream: h2.StreamId): Resul...`

```fern
<<47 function __h2_answered[T: Transport](tr: T, req: Request, started: i64, call: __H2Call, stream: h2.StreamId): Resul...>>=
function __h2_answered[T: Transport](tr: T, req: Request, started: i64, call: __H2Call, stream: h2.StreamId): Result[(__H2Call, HttpResponse), FetchError] {
  while (true) {
    let conn = __send_all(tr, call.conn, call.out)?;
    if (__h2_feeds(call, stream)) {
      call = __h2_fed(tr, req, started, __H2Call { ...call, conn: conn, out: [] }, stream)?;
      continue;
    }
    let got = __recv_bounded(tr, conn, req.timeouts, started, 65536)?;
    if (got.bytes.len() == 0) {
      return Err(__closed_early(0));
    }
    let step = call.h2.read(got.bytes);
    call = __H2Call { ...call, conn: got.conn, h2: step.conn, out: step.output };
    match (__h2_answer(step.events, stream)) {
      Some(answer) => {
        let resp = answer?;
        return Ok((__H2Call { ...call, conn: __send_all(tr, call.conn, call.out)?, out: [] }, resp));
      },
      None => {}
    }
    if (call.h2.closed()) {
      return Err(Protocol("HTTP/2: the connection closed before the response ended"));
    }
  }
}

function __h2_answer(events: h2.Event[], stream: h2.StreamId): Option[Result[HttpResponse, FetchError]] {
  for e in events {
    match (e) {
      h2.Answered(sid, resp) => {
        if (sid.number == stream.number) {
          return Some(Ok(resp));
        }
      },
      h2.Reset(sid, code) => {
        if (sid.number == stream.number) {
          return Some(Err(Protocol("HTTP/2: the server reset the stream with code " + code.to_string())));
        }
      },
      h2.Closed(code, reason) => {
        return Some(Err(Protocol("HTTP/2: " + reason)));
      },
      _ => {}
    }
  }
  return None;
}

// __over_h3 is the request over HTTP/3 when the origin itself, reached
// directly over TLS, offers it and a QUIC connection could be made.
function __over_h3[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, guard: boolean, roots: Option[verify.Roots], reuse: boolean): Option[Result[HttpResponse, FetchError]] {
  if (!t.tls || !t.direct) {
    return None;
  }
  let port = tr.idle().h3_offered(t.origin, t.port, tr.now());
  if (port <= 0) {
    return None;
  }
  return __attempt_h3(tr, req, t, started, place, guard, roots, port, reuse);
}

// __attempt_h3 is the request over HTTP/3 to the origin's alternative on UDP
// `port`. None says no QUIC connection could be made: the alternative is
// forgotten and the request goes over TCP (RFC 9114 section 3.1).
function __attempt_h3[T: Transport](tr: T, req: Request, t: __Target, started: i64, place: __Place, guard: boolean, roots: Option[verify.Roots], port: i32, reuse: boolean): Option[Result[HttpResponse, FetchError]] {
  let at = __Place { ...place, port: port, tls: place.tls + " h3" };
  let conn = __no_conn();
  if (reuse && http.method_idempotent(req.method)) {
    conn = __take_h3(tr, at);
  }
  if (conn.fd < 0) {
    match (__connect_h3(tr, t, req, guard, roots, port, __ticket_taken(tr.idle(), at))) {
      Ok(c) => {
        conn = c;
      },
      Err(e) => {
        if (__cancelled(e)) {
          return Some(Err(e));
        }
        __forget_h3(tr.idle(), t.origin, t.port);
        return None;
      }
    }
  }
  return Some(__attempt_h3_opened(tr, req, t, started, at, conn));
}

function __cancelled(e: FetchError): boolean {
  match (e) {
    FetchError.Cancelled => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

// __take_h3 is a kept HTTP/3 connection to `at` that still takes requests
// once its timers have run, or no connection.
function __take_h3[T: Transport](tr: T, at: __Place): __Conn {
  let conn = __take_idle(tr, at);
  if (conn.fd < 0) {
    return conn;
  }
  let Some(h) = conn.h3 else {
    tr.close(conn.fd);
    return __no_conn();
  };
  let now = tr.now();
  if (__h3_due(h, now)) {
    h = h.tick(now);
  }
  if (h.done() || !h.ready()) {
    tr.close(conn.fd);
    return __no_conn();
  }
  return __Conn { ...conn, h3: Some(h) };
}

function __h3_due(h: h3q.Conn, now: time.Instant): boolean {
  let Some(at) = h.deadline() else {
    return false;
  };
  return now.cmp(at) >= 0;
}

// __connect_h3 tries each address of the origin in turn, the one that
// answered last first. Each attempt has an equal share of the time left.
// A request goes in 0-RTT only to an address known to answer, because a
// dead address gives no handshake to fall back from.
function __connect_h3[T: Transport](tr: T, t: __Target, req: Request, guard: boolean, roots: Option[verify.Roots], port: i32, ticket: Option[quic.Ticket]): Result[__Conn, FetchError] {
  let deadline = time.instant_nanos(tr.now()) + __connect_bound(req.timeouts).as_nanos();
  let answered = __answered_addr(tr.idle(), t.origin, t.port);
  let addrs = __answered_first(__resolve(tr, t.host, guard)?, answered);
  let cfg = __h3_config(t, roots, ticket)?;
  let last = Timeout(Connecting);
  for i in 0..addrs.len() {
    let now = time.instant_nanos(tr.now());
    if (now >= deadline) {
      return Err(last);
    }
    let until = now + (deadline - now) / ((addrs.len() - i) as i64);
    let early = http.method_safe(req.method) && (addrs.len() == 1 || __same_addr(answered, addrs[i]));
    match (__h3_dialled(tr, addrs[i], port, cfg, early, until)) {
      Ok(c) => {
        __h3_answered_from(tr.idle(), t.origin, t.port, addrs[i]);
        return Ok(c);
      },
      Err(e) => {
        if (__cancelled(e)) {
          return Err(e);
        }
        last = e;
      }
    }
  }
  return Err(last);
}

function __h3_dialled[T: Transport](tr: T, addr: net.IpAddr, port: i32, cfg: quic.Config, early: boolean, deadline: i64): Result[__Conn, FetchError] {
  let fd = 0 - 1;
  match (tr.datagram_open([addr], port)) {
    Ok(opened) => {
      fd = opened;
    },
    Err(e) => {
      return Err(Connect(e));
    }
  }
  match (__h3_handshake(tr, fd, cfg, early, deadline)) {
    Ok(h) => {
      return Ok(__Conn { fd: fd, tls: None, closed: false, early: [], h2: None, h3: Some(h), heard: headers.new() });
    },
    Err(e) => {
      tr.close(fd);
      return Err(e);
    }
  }
}

function __answered_addr(p: Idle, host: string, port: i32): Option[net.IpAddr] {
  let Some(a) = __alternative(p, host, port) else {
    return None;
  };
  return a.answered;
}

function __answered_first(addrs: net.IpAddr[], answered: Option[net.IpAddr]): net.IpAddr[] {
  let Some(a) = answered else {
    return addrs;
  };
  let first: net.IpAddr[] = [];
  let rest: net.IpAddr[] = [];
  for x in addrs {
    if (x.to_string() == a.to_string()) {
      first = first.append(x);
    } else {
      rest = rest.append(x);
    }
  }
  return first.concat(rest);
}

function __same_addr(a: Option[net.IpAddr], b: net.IpAddr): boolean {
  let Some(x) = a else {
    return false;
  };
  return x.to_string() == b.to_string();
}

// __h3_config resumes with a ticket when the pool keeps one, and sends
// early data when the ticket allows it.
function __h3_config(t: __Target, roots: Option[verify.Roots], ticket: Option[quic.Ticket]): Result[quic.Config, FetchError] {
  let cfg = h3q.transport(quic.config([]).client_side(__tls_name(t.origin), __roots(roots)?));
  let Some(k) = ticket else {
    return Ok(cfg);
  };
  return Ok(cfg.with_ticket(k).with_early_data());
}

// __h3_handshake returns once the handshake ends, or at once when the
// request may go in 0-RTT (`early`).
function __h3_handshake[T: Transport](tr: T, fd: i32, cfg: quic.Config, early: boolean, deadline: i64): Result[h3q.Conn, FetchError] {
  let h = h3q.client(__quic_started(tr, cfg)?, h3.config());
  if (early && h.early()) {
    return Ok(h);
  }
  return __h3_ready(tr, fd, h, deadline);
}

// __h3_ready drives the handshake until the connection takes requests.
function __h3_ready[T: Transport](tr: T, fd: i32, h: h3q.Conn, deadline: i64): Result[h3q.Conn, FetchError] {
  while (!h.ready()) {
    if (h.done()) {
      return Err(__h3_closed(h, "the handshake"));
    }
    h = __h3_flush(tr, fd, h);
    let left = deadline - time.instant_nanos(tr.now());
    if (left <= 0) {
      return Err(Timeout(Connecting));
    }
    let step = __h3_pump(tr, fd, h, left)?;
    h = step.0;
  }
  return Ok(h);
}

function __quic_started[T: Transport](tr: T, cfg: quic.Config): Result[quic.Conn, FetchError] {
  match (quic.client(cfg, tr.random_bytes(quic.client_entropy(cfg)), tr.now(), tr.wall())) {
    Ok(q) => {
      return Ok(q);
    },
    Err(why) => {
      return Err(Protocol("HTTP/3: " + why));
    }
  }
}

// __h3_flush sends what the connection has to send.
function __h3_flush[T: Transport](tr: T, fd: i32, h: h3q.Conn): h3q.Conn {
  let c = h.transmit(tr.now());
  for d in c.datagrams() {
    let sent = tr.datagram_send(fd, d);
  }
  return c.sent();
}

// __h3_pump waits up to `most` nanoseconds for a datagram, or until the
// connection's next timer when that comes first, and says whether a
// datagram arrived.
function __h3_pump[T: Transport](tr: T, fd: i32, h: h3q.Conn, most: i64): Result[(h3q.Conn, boolean), FetchError] {
  let wait = most;
  if let Some(at) = h.deadline() {
    let left = time.instant_nanos(at) - time.instant_nanos(tr.now());
    if (left < wait) {
      wait = left;
    }
  }
  if (wait < 1000000) {
    wait = 1000000;
  }
  match (__io(tr.datagram_recv(fd, 65536, time.duration_nanos(wait)))?) {
    net.Chunk(d) => {
      return Ok((h.receive(d, tr.now()), true));
    },
    net.Elapsed => {
      let later = tr.now();
      if (__h3_due(h, later)) {
        return Ok((h.tick(later), false));
      }
      return Ok((h, false));
    },
    net.Abandoned => {
      return Err(FetchError.Cancelled);
    }
  }
}

function __attempt_h3_opened[T: Transport](tr: T, req: Request, t: __Target, started: i64, at: __Place, conn: __Conn): Result[HttpResponse, FetchError] {
  let Some(kept) = conn.h3 else {
    tr.close(conn.fd);
    return Err(Protocol("HTTP/3: no connection"));
  };
  let h = kept.with_max_body(req.limits.body as i64);
  let early = h.early();
  match (__h3_asked(h, req, t)) {
    Ok(asked) => {
      match (__h3_answered(tr, req, started, conn.fd, asked.0, asked.1, asked.2)) {
        Ok(done) => {
          if (early && done.1.status == 425) {
            return __h3_too_early(tr, req, t, started, at, __Conn { ...conn, h3: Some(done.0) });
          }
          let kept = __Conn { ...conn, h3: Some(done.0) };
          if (done.0.done() || !done.0.ready()) {
            __close(tr, kept);
          } else {
            __park(tr, at, kept);
          }
          return __decoded(HttpResponse { ...done.1, headers: http.end_to_end(done.1.headers) }, req);
        },
        Err(e) => {
          tr.close(conn.fd);
          return Err(e);
        }
      }
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
}

// __h3_too_early sends a request again once the handshake ends, after the
// server answered its 0-RTT copy with 425 Too Early (RFC 8470 section 5.2).
function __h3_too_early[T: Transport](tr: T, req: Request, t: __Target, started: i64, at: __Place, conn: __Conn): Result[HttpResponse, FetchError] {
  let Some(h) = conn.h3 else {
    tr.close(conn.fd);
    return Err(Protocol("HTTP/3: no connection"));
  };
  let deadline = time.instant_nanos(tr.now()) + __connect_bound(req.timeouts).as_nanos();
  match (__h3_ready(tr, conn.fd, h, deadline)) {
    Ok(ready) => {
      return __attempt_h3_opened(tr, req, t, started, at, __Conn { ...conn, h3: Some(ready) });
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
}

// __h3_asked opens the stream of the request. A body from a file comes
// after, from __h3_fed.
function __h3_asked(h: h3q.Conn, req: Request, t: __Target): Result[(h3q.Conn, i64, __Upload), FetchError] {
  let up = __upload(req)?;
  match (__h3_stream(h, req, t, up)) {
    Ok(asked) => {
      return Ok((asked.0, asked.1, up));
    },
    Err(why) => {
      return Err(Protocol("HTTP/3: " + why));
    }
  }
}

function __h3_stream(h: h3q.Conn, req: Request, t: __Target, up: __Upload): Result[(h3q.Conn, i64), string] {
  if (up.open) {
    return h.request_producing(__outgoing_head(req, t, up.left));
  }
  return h.request(__outgoing(req, t));
}

function __h3_answered[T: Transport](tr: T, req: Request, started: i64, fd: i32, h: h3q.Conn, id: i64, up: __Upload): Result[(h3q.Conn, HttpResponse), FetchError] {
  let quiet = time.instant_nanos(tr.now());
  while (true) {
    h = __h3_flush(tr, fd, h);
    let evs = h.events;
    h = h.events_taken();
    match (__h3_answer(evs, id)) {
      Some(answer) => {
        return Ok((__h3_body_left(tr, fd, h, id, up), answer?));
      },
      None => {}
    }
    if (h.done()) {
      return Err(__h3_closed(h, "the response"));
    }
    if (__h3_feeds(h, id, up)) {
      let fed = __h3_fed(tr, req, started, h, id, up)?;
      h = fed.0;
      up = fed.1;
      continue;
    }
    let step = __h3_pump(tr, fd, h, __h3_most(req.timeouts, started, quiet, time.instant_nanos(tr.now()))?)?;
    h = step.0;
    if (step.1) {
      quiet = time.instant_nanos(tr.now());
    }
  }
}

// __h3_body_left stops a body that the answer came before the end of, with
// H3_REQUEST_CANCELLED.
function __h3_body_left[T: Transport](tr: T, fd: i32, h: h3q.Conn, id: i64, up: __Upload): h3q.Conn {
  if (up.open) {
    return __h3_flush(tr, fd, h.abort(id, 268 as i64));
  }
  return h;
}

// The stream takes a piece when it holds less than one. When the server or
// the congestion window holds the bytes back, the caller waits for a datagram.
function __h3_feeds(h: h3q.Conn, id: i64, up: __Upload): boolean {
  return up.open && h.quic().buffered(id) < 65536 as i64;
}

// __h3_fed gives the next piece of the file to the stream, or ends the body.
function __h3_fed[T: Transport](tr: T, req: Request, started: i64, h: h3q.Conn, id: i64, up: __Upload): Result[(h3q.Conn, __Upload), FetchError] {
  __in_time(tr, req, started)?;
  let Some(f) = up.file else {
    return Ok((h, up));
  };
  let Some(piece) = f.piece(up.next) else {
    if (up.left != 0 as i64) {
      return Err(__file_changed());
    }
    return Ok((h.end(id, headers.new()), __Upload { ...up, open: false }));
  };
  return Ok((h.write(id, piece), __Upload { ...up, next: up.next + 1, left: up.left - piece.len() as i64 }));
}

// __h3_most is how long the response may still be waited for: the total
// bound runs from `started`, the inactivity bound from `quiet`, the last
// datagram.
function __h3_most(timeouts: Timeouts, started: i64, quiet: i64, now: i64): Result[i64, FetchError] {
  let most = started + timeouts.total.as_nanos() - now;
  if (most <= 0) {
    return Err(Timeout(Total));
  }
  let idle = quiet + timeouts.inactivity.as_nanos() - now;
  if (idle <= 0) {
    return Err(Timeout(Inactivity));
  }
  if (idle < most) {
    return Ok(idle);
  }
  return Ok(most);
}

function __h3_answer(events: h3q.Event[], id: i64): Option[Result[HttpResponse, FetchError]] {
  for e in events {
    match (e) {
      h3q.Responded(sid, resp) => {
        if (sid == id) {
          return Some(Ok(resp));
        }
      },
      h3q.StreamDropped(sid, code) => {
        if (sid == id) {
          return Some(Err(Protocol("HTTP/3: the server reset the stream with code " + code.to_string())));
        }
      },
      h3q.PastLimit(sid) => {
        if (sid == id) {
          return Some(Err(BodyLimit));
        }
      },
      h3q.Ended(why) => {
        return Some(Err(Protocol("HTTP/3: the connection closed with code " + why.code.to_string() + " before the response ended")));
      },
      _ => {}
    }
  }
  return None;
}

function __h3_closed(h: h3q.Conn, during: string): FetchError {
  let Some(why) = h.quic().closed_with() else {
    return Protocol("HTTP/3: the connection closed during " + during);
  };
  let side = "this side";
  if (why.remote) {
    side = "the server";
  }
  return Protocol("HTTP/3: " + side + " closed the connection with code " + why.code.to_string() + " during " + during);
}
```

### `48 struct __Conn`

```fern
<<48 struct __Conn>>=
// heard is the header block of the last response read on the connection.
// early is the data that came with the last flight of the TLS handshake.
struct __Conn { fd: i32, tls: Option[client.Session], closed: boolean, early: u8[], h2: Option[h2.Conn], h3: Option[h3q.Conn], heard: HeaderMap }
```

### `49 function __has_tls(conn: __Conn): boolean`

```fern
<<49 function __has_tls(conn: __Conn): boolean>>=
function __has_tls(conn: __Conn): boolean {
  match (conn.tls) {
    Some(_) => {
      return true;
    },
    None => {
      return false;
    }
  }
}

function __no_conn(): __Conn {
  return __Conn { fd: 0 - 1, tls: None, closed: false, early: [], h2: None, h3: None, heard: headers.new() };
}

function __close[T: Transport](tr: T, conn: __Conn): void {
  if let Some(s) = conn.tls {
    if let Ok(step) = s.close() {
      __send_framed(tr, conn.fd, s, step.output);
    }
  }
  if let Some(h) = conn.h3 {
    let closed = __h3_flush(tr, conn.fd, h.close(tr.now()));
  }
  tr.close(conn.fd);
}

function __send_framed[T: Transport](tr: T, fd: i32, s: client.Session, output: u8[]): void {
  if (s.offloaded()) {
    if let Some(sock) = tr.socket(fd) {
      ktls.send_records(sock, output);
    }
  } else {
    tr.write(fd, output);
  }
}

function __connect[T: Transport](tr: T, t: __Target, req: Request, guard: boolean, roots: Option[verify.Roots]): Result[__Conn, FetchError] {
  let timeouts = req.timeouts;
  let begun = time.instant_nanos(tr.now());
  let addrs = __resolve(tr, t.host, guard)?;
  match (tr.connect(addrs, t.port, __connect_bound(timeouts))) {
    Ok(fd) => {
      if (!t.tls) {
        return Ok(__Conn { fd: fd, tls: None, closed: false, early: [], h2: None, h3: None, heard: headers.new() });
      }
      match (__secured(tr, fd, t, begun + __connect_bound(timeouts).as_nanos(), roots, req)) {
        Ok(shook) => {
          let conn = __Conn { fd: fd, tls: Some(shook.session), closed: shook.closed, early: shook.early, h2: None, h3: None, heard: headers.new() };
          if (shook.session.alpn() != "h2") {
            return Ok(conn);
          }
          return __h2_opened(tr, conn);
        },
        Err(e) => {
          tr.close(fd);
          return Err(e);
        }
      }
    },
    Err(e) => {
      if (e.eq(net.TimedOut)) {
        return Err(Timeout(Connecting));
      }
      if (e.eq(net.Interrupted)) {
        return Err(FetchError.Cancelled);
      }
      return Err(Connect(e));
    }
  }
}

function __h2_opened[T: Transport](tr: T, conn: __Conn): Result[__Conn, FetchError] {
  let start = h2.client(h2.config());
  match (__send_all(tr, __Conn { ...conn, h2: Some(start.conn) }, start.output)) {
    Ok(c) => {
      return Ok(c);
    },
    Err(e) => {
      tr.close(conn.fd);
      return Err(e);
    }
  }
}

struct __Shook { session: client.Session, early: u8[], closed: boolean }

function __secured[T: Transport](tr: T, fd: i32, t: __Target, deadline: i64, roots: Option[verify.Roots], req: Request): Result[__Shook, FetchError] {
  if (!t.direct) {
    __tunnel(tr, fd, t, deadline)?;
  }
  let shook = __tls_handshake(tr, fd, t.origin, deadline, roots, req.http1)?;
  return Ok(__Shook { ...shook, session: __kernel_session(tr.socket(fd), shook.session, req)? });
}

function __kernel_session(found: Option[Socket], s: client.Session, req: Request): Result[client.Session, FetchError] {
  if (!__ktls_asked(req)) {
    return Ok(s);
  }
  if let Some(sock) = found {
    return __kernel_attach(sock, s);
  }
  return Ok(s);
}

function __kernel_attach(sock: Socket, s: client.Session): Result[client.Session, FetchError] {
  if let Some(o) = s.offload() {
    match (ktls.attach(sock, o.keys)) {
      ktls.Kernel => {
        return Ok(o.session);
      },
      ktls.Unchanged => {},
      ktls.Broken(code) => {
        return Err(Tls(tls.OffloadRefused(code)));
      }
    }
  }
  return Ok(s);
}

function __ktls_asked(req: Request): boolean {
  return req.ktls || envflag.on("FERN_KTLS");
}
```

### `50 enum __Record`

```fern
<<50 enum __Record>>=
enum __Record { RecordTaken(client.Step), RecordsEnded, RecordAwaited, RecordFailed(FetchError) }
```

### `51 function __kernel_record(sock: Socket, s: client.Session, now: time.Timestamp): __Record`

```fern
<<51 function __kernel_record(sock: Socket, s: client.Session, now: time.Timestamp): __Record>>=
function __kernel_record_on(found: Option[Socket], s: client.Session, now: time.Timestamp): __Record {
  if let Some(sock) = found {
    return __kernel_record(sock, s, now);
  }
  return RecordFailed(Tls(tls.KernelReadFailed(9)));
}

function __kernel_record(sock: Socket, s: client.Session, now: time.Timestamp): __Record {
  match (ktls.read_now(sock)) {
    ktls.Opened(t, content) => {
      match (s.read(ktls.framed(t, content), now)) {
        Ok(step) => {
          let sent = ktls.send_records(sock, step.output);
          if (sent < 0) {
            return RecordFailed(Io(net.error_from_host(sent)));
          }
          let installed = ktls.install(sock, step.rekeyed);
          if (installed < 0) {
            return RecordFailed(Tls(tls.KeysRefused(-installed)));
          }
          return RecordTaken(step);
        },
        Err(f) => {
          ktls.send_records(sock, f.alert);
          return RecordFailed(Tls(f.error));
        }
      }
    },
    ktls.StreamEnded => {
      return RecordsEnded;
    },
    ktls.ReadFailed(code) => {
      if (code == 74) {
        ktls.alert(sock, 20);
      }
      return RecordFailed(Tls(tls.KernelReadFailed(code)));
    },
    _ => {
      return RecordAwaited;
    }
  }
}

function __tunnel[T: Transport](tr: T, fd: i32, t: __Target, deadline: i64): Result[void, FetchError] {
  let ask = "CONNECT " + t.authority + " HTTP/1.1\r\nHost: " + t.authority + "\r\n";
  if (t.proxy_auth.len() > 0) {
    ask = ask + "Proxy-Authorization: " + t.proxy_auth + "\r\n";
  }
  __write_all(tr, fd, (ask + "\r\n").bytes())?;
  let got: u8[] = [];
  while (__head_end(got) < 0) {
    if (got.len() > 16384) {
      return Err(Protocol("the proxy's answer to CONNECT is past the header budget"));
    }
    let wait_ms: i64 = (deadline - time.instant_nanos(tr.now())) / 1000000;
    if (wait_ms <= 0) {
      return Err(Timeout(Connecting));
    }
    got = __append_bytes(got, __tunnel_read(__io(tr.read(fd, 16384, time.duration_millis(wait_ms)))?)?);
  }
  if (__head_end(got) != got.len()) {
    return Err(Protocol("the proxy sent bytes after its answer to CONNECT"));
  }
  unsafe {
    return __tunnel_status(string_from_bytes_unchecked(got));
  }
}

function __io(r: Result[net.Recv, net.NetError]): Result[net.Recv, FetchError] {
  match (r) {
    Ok(got) => {
      return Ok(got);
    },
    Err(e) => {
      return Err(Io(e));
    }
  }
}

function __tunnel_read(got: net.Recv): Result[u8[], FetchError] {
  match (got) {
    Chunk(b) => {
      if (b.len() == 0) {
        return Err(Protocol("the proxy closed the connection instead of opening a tunnel"));
      }
      return Ok(b);
    },
    Elapsed => {
      return Err(Timeout(Connecting));
    },
    Abandoned => {
      return Err(FetchError.Cancelled);
    }
  }
}

function __head_end(b: [u8]): i32 {
  let i = 3;
  while (i < b.len()) {
    if (b[i] == 10 && b[i - 1] == 13 && b[i - 2] == 10 && b[i - 3] == 13) {
      return i + 1;
    }
    i += 1;
  }
  return -1;
}

function __tunnel_status(head: string): Result[void, FetchError] {
  let line = head.split("\r\n")[0];
  let parts = line.split(" ");
  if (parts.len() < 2 || !parts[0].starts_with("HTTP/1.")) {
    return Err(Protocol("a malformed answer to CONNECT"));
  }
  if (!parts[1].starts_with("2") || parts[1].len() != 3) {
    return Err(Protocol("the proxy refused the tunnel with " + parts[1]));
  }
  return Ok(());
}

function __tls_handshake[T: Transport](tr: T, fd: i32, host: string, deadline: i64, given: Option[verify.Roots], http1: boolean): Result[__Shook, FetchError] {
  let roots = __roots(given)?;
  let offered = ["h2", "http/1.1"];
  if (http1) {
    offered = ["http/1.1"];
  }
  let cfg = client.config(__tls_name(host), roots).with_alpn(offered);
  let step = __tls(client.start(cfg, tr.random_bytes(client.entropy(cfg)), tr.wall()))?;
  __write_all(tr, fd, step.output)?;
  let s = step.session;
  let early: u8[] = [];
  let closed = false;
  while (!s.connected() && !closed) {
    let wait_ms: i64 = (deadline - time.instant_nanos(tr.now())) / 1000000;
    if (wait_ms <= 0) {
      return Err(Timeout(Connecting));
    }
    let input = __handshake_read(tr.read(fd, 65536, time.duration_millis(wait_ms)))?;
    let next = __tls_read(tr, fd, s, input)?;
    __write_all(tr, fd, next.output)?;
    s = next.session;
    early = next.data;
    closed = next.closed;
  }
  return Ok(__Shook { session: s, early: early, closed: closed });
}
```

### `52 function __handshake_read(got: Result[net.Recv, net.NetError]): Result[u8[], FetchError]`

```fern
<<52 function __handshake_read(got: Result[net.Recv, net.NetError]): Result[u8[], FetchError]>>=
function __handshake_read(got: Result[net.Recv, net.NetError]): Result[u8[], FetchError] {
  match (__io(got)?) {
    Chunk(b) => {
      if (b.len() == 0) {
        return Err(Tls(tls.ClosedEarly));
      }
      return Ok(b);
    },
    Elapsed => {
      return Err(Timeout(Connecting));
    },
    Abandoned => {
      return Err(FetchError.Cancelled);
    }
  }
}

function __roots(given: Option[verify.Roots]): Result[verify.Roots, FetchError] {
  if let Some(r) = given {
    return Ok(r);
  }
  match (verify.system_roots()) {
    Some(r) => {
      return Ok(r);
    },
    None => {
      return Err(Tls(tls.NoRoots));
    }
  }
}

function __tls_read[T: Transport](tr: T, fd: i32, s: client.Session, input: [u8]): Result[client.Step, FetchError] {
  match (s.read(input, tr.wall())) {
    Ok(step) => {
      return Ok(step);
    },
    Err(f) => {
      tr.write(fd, f.alert);
      return Err(Tls(f.error));
    }
  }
}

function __tls[V](r: Result[V, tls.TlsError]): Result[V, FetchError] {
  match (r) {
    Ok(v) => {
      return Ok(v);
    },
    Err(e) => {
      return Err(Tls(e));
    }
  }
}

function __tls_name(host: string): string {
  if (host.starts_with("[") && host.ends_with("]")) {
    return slice_unchecked(host, 1, host.len() - 1).to_owned();
  }
  return __host_name(host);
}

function __connect_bound(timeouts: Timeouts): time.Duration {
  if (timeouts.total.as_nanos() < timeouts.connect.as_nanos()) {
    return timeouts.total;
  }
  return timeouts.connect;
}

function __resolve[T: Transport](tr: T, host: string, guard: boolean): Result[net.IpAddr[], FetchError] {
  match (tr.lookup(host, guard)) {
    Ok(found) => {
      if (guard) {
        __global_only(found)?;
      }
      return Ok(found.dial);
    },
    Err(e) => {
      return Err(Dns(e));
    }
  }
}

function __global_only(found: Lookup): Result[void, FetchError] {
  for i in 0..found.named.len() {
    __global_addr(found.named[i], found.judged[i])?;
  }
  return Ok(());
}

function __outgoing(req: Request, t: __Target): http.Outgoing {
  let body = req.body.bytes();
  return http.Outgoing { ...__outgoing_head(req, t, body.len() as i64), body: body };
}

// __outgoing_head is the request with no body. `length` is the length of the
// body that follows it.
function __outgoing_head(req: Request, t: __Target, length: i64): http.Outgoing {
  let none: u8[] = [];
  let scheme = "http";
  if (t.tls) {
    scheme = "https";
  }
  let target = t.target;
  if (!t.direct && !t.tls) {
    target = "http://" + t.host_field + target;
  }
  return http.Outgoing { method: req.method, scheme: scheme, authority: t.host_field, target: target, headers: __sent_fields(req, t, length), body: none, trailers: headers.new() };
}

function __global_addr(named: net.IpAddr, judged: net.IpAddr): Result[void, FetchError] {
  if (!judged.is_global()) {
    return Err(Blocked(named.to_string() + " is not a global address"));
  }
  return Ok(());
}

function __send_hosted(req: Request, t: __Target): Result[HttpResponse, FetchError] {
  if (__from_file(req)) {
    return Err(InvalidRequest("wasi:http has no filesystem to read a file body from"));
  }
  let limits = wasi_http.Limits { connect: __connect_bound(req.timeouts), inactivity: req.timeouts.inactivity, body_cap: req.limits.body };
  match (wasi_http.outgoing(__outgoing(req, t), limits)) {
    Ok(resp) => {
      return __decoded(HttpResponse { ...resp, headers: http.end_to_end(resp.headers) }, req);
    },
    Err(e) => {
      return Err(__hosted_error(e));
    }
  }
}

function __hosted_error(e: wasi_http.OutgoingError): FetchError {
  match (e) {
    Code(code) => {
      return __host_code(code);
    },
    Field(name) => {
      return InvalidRequest("a field the host refuses to carry: " + name);
    },
    BodyPastCap => {
      return BodyLimit;
    },
    CutShort => {
      return Protocol("the response ended before it was complete");
    },
    Lost => {
      return Protocol("the host gave no response");
    }
  }
}
```

### `53 function __host_code(code: wasi_http.ErrorCode): FetchError`

```fern
<<53 function __host_code(code: wasi_http.ErrorCode): FetchError>>=
function __host_code(code: wasi_http.ErrorCode): FetchError {
  match (code) {
    wasi_http.DnsTimeout => {
      return Dns(dns.NoReply);
    },
    wasi_http.DnsError => {
      return Dns(dns.ServerFailure);
    },
    wasi_http.DestinationNotFound => {
      return Dns(dns.NoSuchName);
    },
    wasi_http.DestinationUnavailable => {
      return Connect(net.HostUnreachable);
    },
    wasi_http.DestinationIpProhibited => {
      return Blocked("an address the host refuses to reach");
    },
    wasi_http.DestinationIpUnroutable => {
      return Connect(net.NetworkUnreachable);
    },
    _ => {
      return __host_connect_code(code);
    }
  }
}

function __host_connect_code(code: wasi_http.ErrorCode): FetchError {
  match (code) {
    wasi_http.ConnectionRefused => {
      return Connect(net.ConnectionRefused);
    },
    wasi_http.ConnectionTerminated => {
      return Io(net.ConnectionReset);
    },
    wasi_http.ConnectionTimeout => {
      return Timeout(Connecting);
    },
    wasi_http.ConnectionReadTimeout | wasi_http.ConnectionWriteTimeout => {
      return Timeout(Inactivity);
    },
    _ => {
      return __host_request_code(code);
    }
  }
}

function __host_request_code(code: wasi_http.ErrorCode): FetchError {
  match (code) {
    wasi_http.HttpRequestLengthRequired => {
      return InvalidRequest("the host requires a length");
    },
    wasi_http.HttpRequestBodySize => {
      return InvalidRequest("the body is larger than the host sends");
    },
    wasi_http.HttpRequestMethodInvalid => {
      return InvalidRequest("the method is not one the host sends");
    },
    wasi_http.HttpRequestUriInvalid | wasi_http.HttpRequestUriTooLong => {
      return InvalidUrl("not one the host sends");
    },
    wasi_http.HttpRequestHeaderSectionSize | wasi_http.HttpRequestHeaderSize | wasi_http.HttpRequestTrailerSectionSize | wasi_http.HttpRequestTrailerSize => {
      return InvalidRequest("the fields are larger than the host sends");
    },
    _ => {
      return __host_response_code(code);
    }
  }
}

function __host_response_code(code: wasi_http.ErrorCode): FetchError {
  match (code) {
    wasi_http.HttpResponseIncomplete => {
      return Protocol("the response ended before it was complete");
    },
    wasi_http.HttpResponseHeaderSectionSize | wasi_http.HttpResponseHeaderSize | wasi_http.HttpResponseTrailerSectionSize | wasi_http.HttpResponseTrailerSize => {
      return Protocol("the response fields are larger than the host reads");
    },
    wasi_http.HttpResponseBodySize => {
      return BodyLimit;
    },
    wasi_http.HttpResponseTransferCoding => {
      return Protocol("a transfer coding the host could not read");
    },
    wasi_http.HttpResponseContentCoding => {
      return Decode("a content coding the host could not undo");
    },
    _ => {
      return __host_late_code(code);
    }
  }
}

function __host_late_code(code: wasi_http.ErrorCode): FetchError {
  match (code) {
    wasi_http.HttpResponseTimeout => {
      return Timeout(Inactivity);
    },
    wasi_http.HttpUpgradeFailed => {
      return Protocol("the upgrade failed");
    },
    wasi_http.HttpProtocolError => {
      return Protocol("the host read a malformed response");
    },
    _ => {
      return Host(code);
    }
  }
}
```

### `54 struct __Read`

```fern
<<54 struct __Read>>=
struct __Read { response: HttpResponse, keep: boolean, conn: __Conn }
```

### `55 function __reusable(framed: http.HttpResponseFramed, from: i32, read: i32, eof: boolean): boolean`

```fern
<<55 function __reusable(framed: http.HttpResponseFramed, from: i32, read: i32, eof: boolean): boolean>>=
function __reusable(framed: http.HttpResponseFramed, from: i32, read: i32, eof: boolean): boolean {
  return framed.keep_alive && !eof && from + framed.len == read;
}

function __send_all[T: Transport](tr: T, conn: __Conn, payload: u8[]): Result[__Conn, FetchError] {
  if let Some(s) = conn.tls {
    if (s.offloaded()) {
      __write_all(tr, conn.fd, payload)?;
      return Ok(conn);
    }
    let step = __tls(s.write(payload))?;
    __write_all(tr, conn.fd, step.output)?;
    return Ok(__Conn { ...conn, tls: Some(step.session) });
  }
  __write_all(tr, conn.fd, payload)?;
  return Ok(conn);
}

function __write_all[T: Transport](tr: T, conn: i32, payload: u8[]): Result[void, FetchError] {
  let at = 0;
  while (at < payload.len()) {
    let rest = payload;
    if (at > 0) {
      let b = buf_new(payload.len() - at);
      buf_push_bytes_range(b, payload, at, payload.len());
      rest = buf_take_bytes(b);
      buf_free(b);
    }
    let n = tr.write(conn, rest);
    if (n < 0) {
      return Err(Io(net.error_from_host(-n)));
    }
    if (n == 0) {
      return Err(Io(net.ConnectionReset));
    }
    at += n;
  }
  return Ok(());
}

function __read_response[T: Transport](tr: T, conn: __Conn, req: Request, started: i64): Result[__Read, FetchError] {
  let buf: u8[] = [];
  let from = 0;
  let eof = false;
  while (true) {
    match (http.parse_response_framed_from(buf, from, req.method, __clean_end(conn, eof), req.limits, conn.heard)) {
      Complete(framed) => {
        let next = __after_interim(framed, from, req.limits)?;
        if (next < 0) {
          let response = HttpResponse { ...framed.response, headers: http.end_to_end(framed.response.headers) };
          return Ok(__Read { response: response, keep: __reusable(framed, from, buf.len(), eof || conn.closed), conn: __Conn { ...conn, heard: framed.response.headers } });
        }
        from = next;
        continue;
      },
      Incomplete => {
        if (eof) {
          return Err(__ended_short(conn, buf.len() - from));
        }
      },
      Malformed(code) => {
        return Err(__rejected(code));
      }
    }
    let got = __recv_bounded(tr, conn, req.timeouts, started, __read_size(buf.len()))?;
    conn = got.conn;
    let chunk = got.bytes;
    if (chunk.len() == 0) {
      eof = true;
    } else {
      buf = __append_bytes(buf, chunk);
    }
  }
}

function __append_bytes(own buf: u8[], chunk: u8[]): u8[] {
  if (buf.len() == 0) {
    return chunk;
  }
  return buf.concat(chunk);
}

// The first read of a response asks for 8 KiB. A later read asks for what is held, up to 64 KiB.
function __read_size(held: i32): i32 {
  if (held < 8192) {
    return 8192;
  }
  if (held > 65536) {
    return 65536;
  }
  return held;
}

// A TLS stream that ends with no close_notify can be cut by an attacker
// (RFC 8446 section 6.1), so its end does not complete a response.
function __cut(conn: __Conn): boolean {
  return __has_tls(conn) && !conn.closed;
}

function __clean_end(conn: __Conn, eof: boolean): boolean {
  return eof && !__cut(conn);
}

function __ended_short(conn: __Conn, got: i32): FetchError {
  if (got > 0 && __cut(conn)) {
    return Tls(tls.Truncated);
  }
  return __closed_early(got);
}

function __closed_early(got: i32): FetchError {
  if (got == 0) {
    return Io(net.ConnectionReset);
  }
  return Protocol("the connection closed before the response ended");
}

function __decoded(resp: HttpResponse, req: Request): Result[HttpResponse, FetchError] {
  let codings = __codings(resp.headers);
  let body = resp.body_bytes();
  if (!__asks_codings(req) || codings.len() == 0 || body.len() == 0 || !__all_asked(codings)) {
    return Ok(resp);
  }
  if (codings.len() > req.decoding.depth) {
    return Err(Decode("content codings past the depth of " + req.decoding.depth.to_string()));
  }
  let encoded = body.len();
  let left = codings.len();
  while (left > 0) {
    left -= 1;
    body = __undone(codings[left], body, req.limits.body)?;
  }
  let allowed = __allowed(encoded, req.decoding.ratio);
  if (body.len() as i64 > allowed) {
    return Err(Decode("a body of " + body.len().to_string() + " bytes from " + encoded.to_string() + " encoded, past the " + (allowed as i32).to_string() + " allowed"));
  }
  return Ok(HttpResponse { ...resp, body: BodyBytes(body), headers: __without(resp.headers, ["content-encoding", "content-length"]) });
}

function __allowed(encoded: i32, ratio: i32): i64 {
  let allowed = encoded as i64 * (ratio as i64);
  if (allowed < RATIO_FLOOR as i64) {
    return RATIO_FLOOR as i64;
  }
  return allowed;
}
```

### `56 function __codings(h: HeaderMap): string[]`

```fern
<<56 function __codings(h: HeaderMap): string[]>>=
function __codings(h: HeaderMap): string[] {
  let out: string[] = [];
  for v in h.get_all("content-encoding") {
    for c in v.split(",") {
      let name = c.trim().to_lower();
      if (name.len() > 0 && name != "identity") {
        out = out.append(name);
      }
    }
  }
  return out;
}

function __all_asked(codings: string[]): boolean {
  for c in codings {
    if (c != "gzip" && c != "x-gzip" && c != "zstd" && c != "br") {
      return false;
    }
  }
  return true;
}

function __undone(coding: string, body: u8[], max_out: i32): Result[u8[], FetchError] {
  if (coding == "zstd") {
    return __unzstd(body, max_out);
  }
  if (coding == "br") {
    return __unbrotli(body, max_out);
  }
  match (deflate.gunzip(body, max_out)) {
    Ok(out) => {
      return Ok(out);
    },
    Err(e) => {
      match (e) {
        deflate.OutputLimit => {
          return Err(BodyLimit);
        },
        _ => {
          return Err(Decode("a gzip body that does not decode: " + e.message()));
        }
      }
    }
  }
}

function __unzstd(body: u8[], max_out: i32): Result[u8[], FetchError] {
  match (zstd.decompress(body, max_out)) {
    Ok(out) => {
      return Ok(out);
    },
    Err(e) => {
      match (e) {
        zstd.TooLarge => {
          return Err(BodyLimit);
        },
        _ => {
          return Err(Decode("a zstd body that does not decode: " + e.message()));
        }
      }
    }
  }
}

function __unbrotli(body: u8[], max_out: i32): Result[u8[], FetchError] {
  match (brotli.decompress(body, max_out)) {
    Ok(out) => {
      return Ok(out);
    },
    Err(e) => {
      match (e) {
        brotli.TooLarge => {
          return Err(BodyLimit);
        },
        _ => {
          return Err(Decode("a br body that does not decode: " + e.message()));
        }
      }
    }
  }
}

function __after_interim(framed: http.HttpResponseFramed, from: i32, limits: http.HttpLimits): Result[i32, FetchError] {
  if (framed.response.status == 101) {
    return Err(Protocol("a protocol switch the client did not ask for"));
  }
  if (!__interim(framed.response.status)) {
    return Ok(-1);
  }
  let next = from + framed.len;
  if (next > limits.header_bytes) {
    return Err(Protocol("interim responses past the header budget"));
  }
  return Ok(next);
}

function __interim(status: i32): boolean {
  return status >= 100 && status < 200;
}
```

### `57 struct __Got`

```fern
<<57 struct __Got>>=
struct __Got { conn: __Conn, bytes: u8[] }
```

### `58 function __recv_bounded[T: Transport](tr: T, conn: __Conn, timeouts: Timeouts, started: i64, size: i32): Re...`

```fern
<<58 function __recv_bounded[T: Transport](tr: T, conn: __Conn, timeouts: Timeouts, started: i64, size: i32): Re...>>=
function __recv_bounded[T: Transport](tr: T, conn: __Conn, timeouts: Timeouts, started: i64, size: i32): Result[__Got, FetchError] {
  if (conn.early.len() > 0) {
    return Ok(__Got { conn: __Conn { ...conn, early: [] }, bytes: conn.early });
  }
  if (conn.closed) {
    return Ok(__Got { conn: conn, bytes: [] });
  }
  match (conn.tls) {
    Some(s) => {
      if (s.offloaded()) {
        return __recv_kernel(tr, conn, s, timeouts, started, size);
      }
      return __recv_records(tr, conn, s, timeouts, started, size);
    },
    None => {
      return Ok(__Got { conn: conn, bytes: __recv_raw(tr, conn.fd, timeouts, started, size)? });
    }
  }
}

function __recv_records[T: Transport](tr: T, conn: __Conn, s: client.Session, timeouts: Timeouts, started: i64, size: i32): Result[__Got, FetchError] {
  let session = s;
  while (true) {
    let raw = __recv_raw(tr, conn.fd, timeouts, started, size)?;
    if (raw.len() == 0) {
      if (session.has_pending_record_bytes()) {
        return Err(Tls(tls.RecordCut));
      }
      return Ok(__Got { conn: __Conn { ...conn, tls: Some(session) }, bytes: [] });
    }
    let step = __tls_read(tr, conn.fd, session, raw)?;
    __write_all(tr, conn.fd, step.output)?;
    session = step.session;
    if (step.data.len() > 0 || step.closed) {
      return Ok(__Got { conn: __Conn { ...conn, tls: Some(session), closed: step.closed }, bytes: step.data });
    }
  }
}

// A read of a kernel TLS socket fails with EIO when the next record is not
// application data. An empty answer sends the caller to the record path.
function __kernel_data(got: Result[u8[], FetchError]): Result[u8[], FetchError] {
  if let Err(Io(e)) = got {
    if (e.eq(net.error_from_host(5))) {
      return Ok([]);
    }
  }
  return got;
}

function __recv_kernel[T: Transport](tr: T, conn: __Conn, s: client.Session, timeouts: Timeouts, started: i64, size: i32): Result[__Got, FetchError] {
  let session = s;
  while (true) {
    let raw = __kernel_data(__recv_raw(tr, conn.fd, timeouts, started, size))?;
    if (raw.len() > 0) {
      return Ok(__Got { conn: __Conn { ...conn, tls: Some(session) }, bytes: raw });
    }
    match (__kernel_record_on(tr.socket(conn.fd), session, tr.wall())) {
      RecordTaken(step) => {
        session = step.session;
        if (step.closed) {
          return Ok(__Got { conn: __Conn { ...conn, tls: Some(session), closed: true }, bytes: [] });
        }
      },
      RecordsEnded => {
        return Ok(__Got { conn: __Conn { ...conn, tls: Some(session) }, bytes: [] });
      },
      RecordAwaited => {},
      RecordFailed(e) => {
        return Err(e);
      }
    }
  }
}

function __recv_raw[T: Transport](tr: T, conn: i32, timeouts: Timeouts, started: i64, size: i32): Result[u8[], FetchError] {
  let ns_per_ms = 1000000;
  let left_ms = timeouts.total.as_millis() - (time.instant_nanos(tr.now()) - started) / ns_per_ms;
  if (left_ms <= 0) {
    return Err(Timeout(Total));
  }
  let wait_ms = timeouts.inactivity.as_millis();
  let bound = Inactivity;
  if (left_ms < wait_ms) {
    wait_ms = left_ms;
    bound = Total;
  }
  match (__io(tr.read(conn, size, time.duration_millis(wait_ms)))?) {
    Chunk(chunk) => {
      return Ok(chunk);
    },
    Elapsed => {
      return Err(Timeout(bound));
    },
    Abandoned => {
      return Err(FetchError.Cancelled);
    }
  }
}

function __rejected(code: i32): FetchError {
  if (code == 413) {
    return BodyLimit;
  }
  if (code == 431) {
    return Protocol("the header block or chunk framing is past its limit");
  }
  if (code == 501) {
    return Protocol("a transfer coding other than chunked");
  }
  if (code == 505) {
    return Protocol("an HTTP version other than 1");
  }
  return Protocol("a malformed response");
}
```

### `59 pub struct ProxyEnv`

```fern
<<59 pub struct ProxyEnv>>=
pub struct ProxyEnv { http_proxy: string, https_proxy: string, no_proxy: string, rules: __Rule[], http: Option[__Proxy], https: Option[__Proxy] }
```

### `60 pub function proxies(http_proxy: string, https_proxy: string, no_proxy: string): ProxyEnv`

```fern
<<60 pub function proxies(http_proxy: string, https_proxy: string, no_proxy: string): ProxyEnv>>=
pub function proxies(http_proxy: string, https_proxy: string, no_proxy: string): ProxyEnv {
  return ProxyEnv { http_proxy: http_proxy, https_proxy: https_proxy, no_proxy: no_proxy, rules: __rules_of(no_proxy), http: __proxy_read(http_proxy), https: __proxy_read(https_proxy) };
}

pub function proxy_env(): ProxyEnv {
  return proxy_env_from(config_get("http_proxy"), config_get("https_proxy"), config_get("HTTPS_PROXY"), config_get("no_proxy"), config_get("NO_PROXY"), config_get("REQUEST_METHOD"));
}

pub function proxy_env_from(http_proxy: Option[string], https_proxy: Option[string], https_proxy_upper: Option[string], no_proxy: Option[string], no_proxy_upper: Option[string], request_method: Option[string]): ProxyEnv {
  let skip = __or_empty(__either(no_proxy, no_proxy_upper));
  match (request_method) {
    Some(m) => {
      return proxies("", "", skip);
    },
    None => {}
  }
  return proxies(__or_empty(http_proxy), __or_empty(__either(https_proxy, https_proxy_upper)), skip);
}
```

### `61 function __either(first: Option[string], second: Option[string]): Option[string]`

```fern
<<61 function __either(first: Option[string], second: Option[string]): Option[string]>>=
function __either(first: Option[string], second: Option[string]): Option[string] {
  match (first) {
    Some(v) => {
      return Some(v);
    },
    None => {
      return second;
    }
  }
}

function __or_empty(v: Option[string]): string {
  match (v) {
    Some(s) => {
      return s;
    },
    None => {
      return "";
    }
  }
}
```

### `62 pub function (p: ProxyEnv) proxy_for(target_url: string): Option[string]`

```fern
<<62 pub function (p: ProxyEnv) proxy_for(target_url: string): Option[string]>>=
pub function (p: ProxyEnv) proxy_for(target_url: string): Option[string] {
  match (url.parse(target_url)) {
    Ok(u) => {
      return __proxy_for_url(p, u);
    },
    Err(_) => {
      return None;
    }
  }
}
```

### `63 function __proxy_for_url(p: ProxyEnv, u: url.Url): Option[string]`

```fern
<<63 function __proxy_for_url(p: ProxyEnv, u: url.Url): Option[string]>>=
function __proxy_for_url(p: ProxyEnv, u: url.Url): Option[string] {
  let proxy = p.http_proxy;
  if (u.scheme == "https") {
    proxy = p.https_proxy;
  }
  if (proxy.len() == 0) {
    return None;
  }
  let host = __host_name(u.host);
  let global_ipv4 = net.is_global_ipv4(host);
  let ip: Option[net.IpAddr] = None;
  if (!global_ipv4 && __address_shaped(host)) {
    ip = __canonical_ip(host);
  }
  if (__never_proxied(host, ip)) {
    return None;
  }
  let port = __effective_port(u);
  for rule in p.rules {
    if (global_ipv4 && __global_rule_needs_address(rule, port) && ip.is_none()) {
      ip = __canonical_ip(host);
    }
    if (__no_proxy_matches(rule, host, port, ip)) {
      return None;
    }
  }
  return Some(proxy);
}

// A global IPv4 literal cannot match a private or loopback address rule.
// Name rules need only text; address and CIDR rules may need its value.
function __global_rule_needs_address(rule: __Rule, port: i32): boolean {
  if (rule.port != 0 && rule.port != port) {
    return false;
  }
  match (rule.what) {
    Addr(a) => {
      return a.is_global();
    },
    Block(_, _) => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __address_shaped(host: string): boolean {
  if (host.len() == 0) {
    return false;
  }
  let b = host[0];
  return b >= 48 as u8 && b <= 57 as u8 || host.contains(":");
}

function __never_proxied(host: string, ip: Option[net.IpAddr]): boolean {
  if (host == "localhost" || host.ends_with(".localhost")) {
    return true;
  }
  match (ip) {
    Some(a) => {
      return a.is_loopback();
    },
    None => {
      return false;
    }
  }
}

function __host_name(h: string): string {
  let end = h.len();
  if (end > 1 && h[end - 1] == 46 as u8) {
    end -= 1;
  }
  let i = 0;
  while (i < end && (h[i] < 65 as u8 || h[i] > 90 as u8)) {
    i += 1;
  }
  if (i == end && end == h.len()) {
    return h;
  }
  return slice_unchecked(h, 0, end).to_owned().to_lower();
}

function __canonical_ip(text: string): Option[net.IpAddr] {
  match (net.ip_parse(text)) {
    Ok(a) => {
      return Some(a.to_canonical());
    },
    Err(_) => {
      return None;
    }
  }
}
```

### `64 struct __Rule`

```fern
<<64 struct __Rule>>=
struct __Rule { what: __Match, port: i32 }

enum __Match { Every, Named(string), Under(string), Addr(net.IpAddr), Block(u8[], i32), Nothing }
```

### `65 function __rules_of(no_proxy: string): __Rule[]`

```fern
<<65 function __rules_of(no_proxy: string): __Rule[]>>=
function __rules_of(no_proxy: string): __Rule[] {
  let out: __Rule[] = [];
  if (no_proxy.len() == 0) {
    return out;
  }
  for entry in no_proxy.split(",") {
    let e = entry.trim();
    if (e.len() > 0) {
      out = out.append(__rule_of(e));
    }
  }
  return out;
}

function __rule_of(entry: string): __Rule {
  if (entry == "*") {
    return __Rule { what: Every, port: 0 };
  }
  let split: (string, i32) = __entry_split(entry);
  let name = __host_name(split.0);
  if (name.contains("/")) {
    return __Rule { what: __block_of(name), port: split.1 };
  }
  match (__canonical_ip(name)) {
    Some(a) => {
      return __Rule { what: Addr(a), port: split.1 };
    },
    None => {}
  }
  if (name.starts_with(".")) {
    return __Rule { what: Under(name), port: split.1 };
  }
  return __Rule { what: Named(name), port: split.1 };
}

function __block_of(block: string): __Match {
  let Some(slash) = block.index_of("/") else {
    return Nothing;
  };
  let bits = -1;
  match (i32.from_radix(slice_unchecked(block, slash + 1, block.len()), 10)) {
    Ok(n) => {
      bits = n;
    },
    Err(_) => {}
  }
  match (__canonical_ip(slice_unchecked(block, 0, slash).to_owned())) {
    Some(p) => {
      let pb = p.bytes();
      if (bits < 0 || bits > pb.len() * 8) {
        return Nothing;
      }
      return Block(pb, bits);
    },
    None => {
      return Nothing;
    }
  }
}

function __no_proxy_matches(rule: __Rule, host: string, port: i32, ip: Option[net.IpAddr]): boolean {
  if (rule.port != 0 && rule.port != port) {
    return false;
  }
  match (rule.what) {
    Every => {
      return true;
    },
    Named(name) => {
      return host == name || __under(host, name);
    },
    Under(suffix) => {
      return host.ends_with(suffix);
    },
    Addr(a) => {
      return __same_ip(ip, a);
    },
    Block(prefix, bits) => {
      return __in_block(ip, prefix, bits);
    },
    Nothing => {
      return false;
    }
  }
}

function __under(host: string, name: string): boolean {
  let at = host.len() - name.len() - 1;
  return at >= 0 && host[at] == 46 as u8 && host.ends_with(name);
}

function __entry_split(entry: string): (string, i32) {
  let name = entry;
  let rest = "";
  if (entry.starts_with("[")) {
    let Some(close) = entry.index_of("]") else {
      return (entry, -1);
    };
    name = slice_unchecked(entry, 1, close).to_owned();
    rest = slice_unchecked(entry, close + 1, entry.len()).to_owned();
  } else {
    if let Some(colon) = entry.index_of(":") {
      if let Some(last) = entry.last_index_of(":") {
        if (colon == last) {
          name = slice_unchecked(entry, 0, colon).to_owned();
          rest = slice_unchecked(entry, colon, entry.len()).to_owned();
        }
      }
    }
  }
  return (__without_zone(name), __rule_port(rest));
}

function __without_zone(name: string): string {
  let Some(zone) = name.index_of("%") else {
    return name;
  };
  let after = slice_unchecked(name, zone, name.len()).to_owned();
  let Some(slash) = after.index_of("/") else {
    return slice_unchecked(name, 0, zone).to_owned();
  };
  return slice_unchecked(name, 0, zone).to_owned() + slice_unchecked(after, slash, after.len()).to_owned();
}
```

### `66 function __rule_port(rest: string): i32`

```fern
<<66 function __rule_port(rest: string): i32>>=
function __rule_port(rest: string): i32 {
  if (rest.len() == 0) {
    return 0;
  }
  if (!rest.starts_with(":")) {
    return -1;
  }
  match (i32.from_radix(slice_unchecked(rest, 1, rest.len()), 10)) {
    Ok(n) => {
      if (n > 0 && n < 65536) {
        return n;
      }
      return -1;
    },
    Err(_) => {
      return -1;
    }
  }
}

function __same_ip(ip: Option[net.IpAddr], a: net.IpAddr): boolean {
  match (ip) {
    Some(h) => {
      return h.eq(a);
    },
    None => {
      return false;
    }
  }
}

function __in_block(ip: Option[net.IpAddr], prefix: u8[], bits: i32): boolean {
  match (ip) {
    Some(a) => {
      return __prefix_matches(a.bytes(), prefix, bits);
    },
    None => {
      return false;
    }
  }
}

function __prefix_matches(ab: u8[], pb: u8[], bits: i32): boolean {
  if (ab.len() != pb.len()) {
    return false;
  }
  let i = 0;
  while (i * 8 + 8 <= bits) {
    if (ab[i] != pb[i]) {
      return false;
    }
    i += 1;
  }
  let rem = bits - i * 8;
  if (rem == 0) {
    return true;
  }
  let mask = 255 << 8 - rem & 255;
  return (ab[i] as i32 & mask) == (pb[i] as i32 & mask);
}
```

### `67 struct __Proxy`

```fern
<<67 struct __Proxy>>=
struct __Proxy { host: string, port: i32, auth: string }
```

### `68 function __proxy_of(spec: string, name: string): Result[__Proxy, FetchError]`

```fern
<<68 function __proxy_of(spec: string, name: string): Result[__Proxy, FetchError]>>=
function __proxy_of(spec: string, name: string): Result[__Proxy, FetchError] {
  let full = spec;
  if (!full.contains("://")) {
    full = "http://" + full;
  }
  let u = url.Url { scheme: "", host: "", port: 0, path: "", query: "", fragment: "" };
  match (url.parse(full)) {
    Ok(parsed) => {
      u = parsed;
    },
    Err(_) => {
      return Err(InvalidUrl(name + " is not a URL"));
    }
  }
  if (u.scheme != "http" || u.host.len() == 0) {
    return Err(InvalidUrl(name + " is not an http URL with a host"));
  }
  let port = u.port;
  if (port == 0) {
    port = 80;
  }
  return Ok(__Proxy { host: u.host, port: port, auth: __proxy_auth(full) });
}

function __proxy_read(spec: string): Option[__Proxy] {
  if (spec.len() == 0) {
    return None;
  }
  match (__proxy_of(spec, "")) {
    Ok(p) => {
      return Some(p);
    },
    Err(e) => {
      return None;
    }
  }
}

function __proxy_named(p: ProxyEnv, spec: string, tls: boolean): Result[__Proxy, FetchError] {
  let read = p.http;
  let name = "http_proxy";
  if (tls) {
    read = p.https;
    name = "https_proxy";
  }
  match (read) {
    Some(proxy) => {
      return Ok(proxy);
    },
    None => {
      return __proxy_of(spec, name);
    }
  }
}

function __proxy_auth(full: string): string {
  let Some(scheme) = full.index_of("://") else {
    return "";
  };
  let start = scheme + 3;
  let end = full.len();
  if let Some(slash) = slice_unchecked(full, start, end).to_owned().index_of("/") {
    end = start + slash;
  }
  let authority = slice_unchecked(full, start, end).to_owned();
  let Some(at) = authority.last_index_of("@") else {
    return "";
  };
  let userinfo = slice_unchecked(authority, 0, at).to_owned();
  if (!userinfo.contains(":")) {
    userinfo += ":";
  }
  return "Basic " + base64.encode(userinfo.bytes());
}
```

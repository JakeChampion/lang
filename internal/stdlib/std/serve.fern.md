# HTTP server execution

This module configures and runs HTTP servers.

## Model

Server configuration selects protocol support, transport options, and operational limits. A handler receives a request and host capabilities.

## Contracts

Server execution owns network and scheduler effects. A server listens on each address of the machine. `with_loopback` makes it listen on 127.0.0.1 only, for a server that only programs of the same machine use. TLS configuration requires an identity. Protocol upgrades and optional kernel features remain explicit configuration choices.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 function __recv_deadline_default(): time.Duration>>

<<4 pub struct Config>>

<<5 pub function config(): Config>>

<<6 function __ktls_asked(opts: Config): bool>>

<<7 pub function (c: Config) with_io_uring(): Config>>

<<8 function __loop_driver(opts: Config): async.RealDriver>>

<<9 pub function run(port: i32, opts: Config, handler: (HttpRequest, platform.Host)>>

<<10 function __serve_listener(port: i32, opts: Config): Result[__Listen, ListenError]>>

<<11 struct __Listen>>

<<12 pub struct ListenError>>

<<13 pub function run_with[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host)>>

<<14 function __every_v4(): u8[]>>

<<15 struct __Conns>>

<<16 function __pulling(c: __Conns, at: i32): Option[__Body]>>

<<17 enum __Tail>>

<<18 function __after_range(own r: Reader, rest: __Spans): Option[__Tail]>>

<<19 struct __Clock>>

<<20 function __clock_tick(clk: __Clock): __Clock>>

<<21 function __file_measured(resp: HttpResponse, path: string, ranges: i64[], seams: u8[][]): HttpResponse>>

<<23 function __wire_chunks(out: builder.Builder, version: string, resp: HttpResponse, producer: ChunkProducer, headless: ...>>

<<24 function __tail_left(c: __Conns, at: i32): i32>>

<<25 function __chunk_step(producer: ChunkProducer, index: i32, end: string, chunk: Option[u8[]]): (__Tail, u8[]...>>

<<26 function __staged_taken[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, pool: fetch.Idl...>>

<<27 const SLOT_LIMIT: i32>>

<<28 function __slot_of(slots: u8[], fd: i32): i32>>

<<29 function __serve_accept[D: async.Driver](drv: D, listener: Socket, c: __Conns, opts: Config)>>

<<30 function __serve_read_proxy[D: async.Driver](drv: D, c: __Conns, at: i32, next: Option[server.Session], hea...>>

<<31 function __serve_handshook(c: __Conns, at: i32, was: bool, done: bool, opts: Config): (__Conns, boole...>>

<<32 enum __Behind>>

<<33 function __serve_behind(fr: http.HttpFraming, none: http.HttpFramed): (__Behind, http.HttpFramed)>>

<<34 function __serve_continue[D: async.Driver](drv: D, c: __Conns, at: i32, opts: Config): __Conns>>

<<35 function __serve_drain[D: async.Driver](drv: D, c: __Conns, at: i32, opts: Config, clk: __Clock): (__Conns,...>>

<<36 enum __H2Mode>>

<<37 function __h2_mode(c: __Conns, at: i32, opts: Config): __H2Mode>>

<<38 function __h2_after_pulls[D: async.Driver](drv: D, c: __Conns, fls: __Flights, fd: i32, opts: Config): (__...>>

<<39 function __h2_framed(c: __Conns, fd: i32): bool>>

<<40 struct __H2Answered>>

<<41 function __h2_pending_max(): i32>>

<<42 function __h2_stream_reset(c: __Conns, fd: i32, sid: frame.StreamId): __Conns>>

<<43 function __h2_producer_wake[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fl: __Flight, t: ...>>

<<44 function __holds_request(buf: u8[]): bool>>

<<45 enum __Sent>>

<<46 function __serve_send[D: async.Driver](drv: D, c: __Conns, at: i32, payload: u8[], opts: Config): (__Conns,...>>

<<47 function __serve_pend[D: async.Driver](drv: D, c: __Conns, at: i32, rest: u8[], opts: Config): __Conns>>

<<48 function __zc_copy[D: async.Driver](drv: D, c: __Conns, at: i32, body: u8[], off: i32, opts: Config): (__Co...>>

<<49 const LISTENER_INTEREST: i32>>

<<50 function __stop_begin(stop: __Stop, sig: signal.Signal): __Stop>>

<<51 struct __Stop>>

<<52 function __stop_none(): __Stop>>

<<53 struct __Body>>

<<54 function __body_source(sock: Socket, head: http.HttpHead, ends: __BodyEnd, initial: u8[], opts: Config, body: __Body): BodySource>>

<<55 function __pull_read(p: __Pull, raw: u8[]): u8[]>>

<<56 function __body_live(fl: __Flight): bool>>

<<57 struct __Flight>>

<<58 function __started_again(s: __Started): __Started>>

<<59 function __serve_held_event[D: async.Driver](drv: D, c: __Conns, fls: __Flights, fi: i32, fd: i32, readine...>>

<<60 function __upgrading(resp: HttpResponse): bool>>

<<61 function __flight_pair(fl: __Flight, fd: i32): Option[i32]>>

<<62 function __shared_event[D: async.Driver](drv: D, pool: fetch.Idle, c: __Conns, fls: __Flights, fd: i32, re...>>

<<63 function __serve_loop(l: __Listen, handler: (HttpRequest, platform.Host)>>

<<64 function __serve_burst[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, at: i32, eof: bool,...>>

<<65 function __serve_loop_with[S](l: __Listen, init: S, handler: (S, HttpRequest, platform.Host)>>

<<66 pub function supervise(port: i32, opts: Config, handler: (HttpRequest, platform.Host)>>

<<67 function __supervise(port: i32, opts: Config, worker: (__Listen, Config, Option[Writer])>>

<<68 function __supervisor_fork(drv: async.RealDriver, own: __Listen, listener: i32, worker: (i32, Config, Opt...>>

<<69 function __exporter_up(ex: Option[metrics.Exporter]): bool>>

<<70 struct __Supervisor>>

<<71 function (s: __Supervisor) gave_up(): bool>>

<<72 function __port_from_env(name: string, fallback: i32): i32>>

<<73 struct __Quic>>

<<74 function __h3_pending_max(): i64>>

<<75 function __h3_sent(sock: Socket, out: u8[][], path: [u8]): ()>>

<<76 struct __H3Req>>

<<77 function __h3_touched(b: __H3Burst, serial: i32): __H3Burst>>

<<78 function __h3_start_all[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, burst: __H3Burst, handler...>>

<<79 function __h3_chunk(c: __Conns, pi: i32, chunk: Option[u8[]]): (__Conns, bool)>>

<<80 function __h3_pass[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, stop: __Stop): (__Co...>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module configures and runs HTTP servers.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/async";
import "std/builder";
import "std/number_parse";
import "std/signal";
import "core/error";
import "core/cmp";
import "std/errno";
import "std/platform";
import "std/reactor";
import "std/process/child";
import "std/fetch";
import "std/http/trace";
import "std/http/cookie";
import "std/http/forwarded";
import "std/http";
import "std/stream";
import "std/net";
import "std/time";
import "std/clock";
import "std/metrics";
import "std/tls";
import "std/tls/server";
import "std/tls/alert";
import "std/tls/ktls";
import "std/i64";
import "std/envflag";
import "std/http/grpc";
import "std/http/h2";
import "std/http/h3";
import "std/http/h3q";
import "std/array";
import "std/option";
import "std/quic/conn" as quic;
import "std/quic/frames";
import "std/quic/packet";
import "std/http/h2/frame";
```

### `3 function __recv_deadline_default(): time.Duration`

```fern
<<3 function __recv_deadline_default(): time.Duration>>=
function __recv_deadline_default(): time.Duration {
  time.duration_seconds(10 as i64)
}
```

### `4 pub struct Config`

```fern
<<4 pub struct Config>>=
pub struct Config {
  backlog: i32,
  reuse_port: bool,
  recv_deadline: time.Duration,
  min_data_rate: i32,
  data_rate_grace: time.Duration,
  response_min_data_rate: i32,
  response_data_rate_grace: time.Duration,
  keep_alive_idle: time.Duration,
  keep_alive_requests: i32,
  max_connections: i32,
  max_connections_per_ip: i32,
  max_in_flight: i32,
  workers: i32,
  shutdown_grace: time.Duration,
  readiness_path: string,
  drain_deadline: time.Duration,
  limits: http.HttpLimits,
  stop_with_parent: bool,
  stream_bodies: bool,
  tls: Option[server.Config],
  cookie_jar: bool,
  http_allow: Option[fetch.Allow],
  handler_deadline: time.Duration,
  background_deadline: time.Duration,
  trace: bool,
  proxy_protocol: bool,
  metrics: metrics.Registry,
  metrics_port: i32,
  // Called after the exporter binds. With port zero, opt in to a kernel-assigned port.
  on_metrics_listen: Option[(i32) => ()],
  h2: bool,
  io_uring: bool,
  io_uring_zc_bytes: i32,
  ktls: bool,
  h3: bool,
  h3_sock: Option[Socket],
  h3_retry_above: Option[i32],
  // Listen on 127.0.0.1 only, so no other machine reaches the server.
  loopback: bool,
}
```

### `5 pub function config(): Config`

```fern
<<5 pub function config(): Config>>=
pub function config(): Config {
  Config { backlog: 65535, reuse_port: false, recv_deadline: __recv_deadline_default(), min_data_rate: 240, data_rate_grace: time.duration_seconds(5 as i64), response_min_data_rate: 240, response_data_rate_grace: time.duration_seconds(5 as i64), keep_alive_idle: time.duration_seconds(130 as i64), keep_alive_requests: 1000, max_connections: 1024, max_connections_per_ip: 100, max_in_flight: 1024, workers: 0, shutdown_grace: time.duration_seconds(2 as i64), readiness_path: "", drain_deadline: time.duration_seconds(30 as i64), limits: http.limits(), stop_with_parent: false, stream_bodies: false, tls: None, cookie_jar: false, http_allow: None, handler_deadline: time.duration_seconds(0 as i64), background_deadline: time.duration_seconds(30 as i64), trace: false, proxy_protocol: false, metrics: metrics.registry(), metrics_port: 0, on_metrics_listen: None, h2: false, io_uring: false, io_uring_zc_bytes: 3072, ktls: false, h3: false, h3_sock: None, h3_retry_above: Some(32), loopback: false }
}

pub function (c: Config) with_tls(cfg: server.Config): Result[Config, tls.TlsError] {
  cfg.validate_ticket_key()?;
  Ok(Config { ...c, tls: Some(cfg.with_alpn(["http/1.1"])) })
}

pub function (c: Config) with_loopback(): Config {
  Config { ...c, loopback: true }
}

pub function (c: Config) with_h2(): Config {
  Config { ...c, h2: true }
}

pub function (c: Config) with_h3(): Config {
  Config { ...c, h3: true }
}

pub function (c: Config) with_ktls(): Config {
  Config { ...c, ktls: true }
}
```

### `6 function __ktls_asked(opts: Config): bool`

```fern
<<6 function __ktls_asked(opts: Config): bool>>=
function __ktls_asked(opts: Config): bool {
  opts.ktls || envflag.on("FERN_KTLS")
}
```

### `7 pub function (c: Config) with_io_uring(): Config`

```fern
<<7 pub function (c: Config) with_io_uring(): Config>>=
pub function (c: Config) with_io_uring(): Config {
  Config { ...c, io_uring: true }
}
```

### `8 function __loop_driver(opts: Config): async.RealDriver`

```fern
<<8 function __loop_driver(opts: Config): async.RealDriver>>=
function __loop_driver(opts: Config): async.RealDriver {
  if opts.io_uring || envflag.on("FERN_IO_URING") {
    return async.real_driver_io_uring();
  }
  async.real_driver()
}
```

### `9 pub function run(port: i32, opts: Config, handler: (HttpRequest, platform.Host)`

```fern
<<9 pub function run(port: i32, opts: Config, handler: (HttpRequest, platform.Host)>>=
pub function run(port: i32, opts: Config, handler: (HttpRequest, platform.Host) => HttpResponse): Result[i32, ListenError] {
  run_shutdown(port, opts, handler, (reason: string): () => {})
}

pub function run_shutdown(port: i32, opts: Config, handler: (HttpRequest, platform.Host) => HttpResponse, shutdown: (string) => ()): Result[i32, ListenError] {
  __validate_tls(port, opts)?;
  let l = __serve_listener(port, opts)?;
  __serve_loop(l, handler, opts, shutdown, None)
}
```

### `10 function __serve_listener(port: i32, opts: Config): Result[__Listen, ListenError]`

```fern
<<10 function __serve_listener(port: i32, opts: Config): Result[__Listen, ListenError]>>=
function __serve_listener(port: i32, opts: Config): Result[__Listen, ListenError] {
  let l = __listener_of(port, opts)?;
  tcp_socket_ctl(l.sock, 3, 1);
  Ok(l)
}
```

### `11 struct __Listen`

```fern
<<11 struct __Listen>>=
// h3_key seals the address-validation tokens the HTTP/3 listener's Retry
// packets carry, and the session tickets it issues. One serve.run picks
// it, so every worker it forks accepts the tokens and tickets any of them
// issued.
struct __Listen { sock: Socket, inherited: bool, h3_key: u8[] }

function __listen(sock: Socket, inherited: bool): __Listen {
  __Listen { sock: sock, inherited: inherited, h3_key: random_bytes(32) }
}

// __listen_release closes a listener serve bound itself. An inherited
// LISTEN_FDS listener stays open, so a caller can retry on it.
function __listen_release(l: __Listen): () {
  if !l.inherited {
    __shut(l.sock);
  }
}

// A descriptor this process inherited, from LISTEN_FDS or across a fork.
function __adopt(fd: i32): Socket {
  unsafe {
    return __socket_from_fd(fd);
  }
}

// The loop copies a __Listen and a __Conns, so a socket closes through a borrow, once, when its owner lets it go.
function __shut(sock: Socket): i32 {
  unsafe {
    return __tcp_close_unchecked(sock);
  }
}
```

### `12 pub struct ListenError`

The port and cause of a startup failure. For a TLS configuration error, `tls_error` carries the TLS cause and `error` reports an invalid argument.

```fern
<<12 pub struct ListenError>>=
pub struct ListenError { port: i32, error: net.NetError, tls_error: Option[tls.TlsError] }

impl cmp.Display for ListenError {}

impl error.Error for ListenError {}

pub function (e: ListenError) message(): string {
  if let Some(cause) = e.tls_error {
    return "cannot listen on port " + e.port.to_string() + ": " + cause.message();
  }
  "cannot listen on port " + e.port.to_string() + ": " + e.error.message()
}

pub function (e: ListenError) to_string(): string {
  e.message()
}

// exit_code is the status for `main` to return: the server's own, or 98
// after printing a bind failure to stderr.
pub function exit_code(r: Result[i32, ListenError]): i32 {
  match r {
    Ok(code) => {
      return code;
    },
    Err(e) => {
      eprint("serve: " + e.message());
      return 98;
    }
  }
}

function __validate_tls(port: i32, opts: Config): Result[(), ListenError] {
  if let Some(cfg) = opts.tls {
    if let Err(cause) = cfg.validate_ticket_key() {
      return Err(ListenError { port: port, error: net.error_from_host(-22), tls_error: Some(cause) });
    }
  }
  Ok(())
}

// The listener or the UDP socket of a bind, or the reason that the bind failed.
function __bound(own sock: Socket): Result[Socket, net.NetError] {
  if sock.fd < 0 { Err(net.error_from_host(sock.fd)) } else { Ok(sock) }
}

// The socket that `bind` opens on each address of the machine. A machine with
// no IPv6 gives one for IPv4.
function __on_every(bind: (u8[]) => own Socket): Result[Socket, net.NetError] {
  if target_os() != "wasi" {
    match __bound(bind(__every_v6())) {
      Ok(both) => {
        return Ok(both);
      },
      Err(e) => {
        if !e.ipv6_unavailable() {
          return Err(e);
        }
      }
    }
  }
  __bound(bind(__every_v4()))
}

function __listener_of(port: i32, opts: Config): Result[__Listen, ListenError] {
  match env("LISTEN_FDS") {
    Some(n) => {
      match n.parse_radix[i32](10) {
        Ok(count) => {
          if count >= 1 {
            return Ok(__listen(__adopt(3), true));
          }
        },
        Err(_) => {}
      }
    },
    None => {}
  }
  let bound = if opts.loopback {
    __bound(tcp_listen_with([127u8, 0u8, 0u8, 1u8], port, opts.backlog, opts.reuse_port))
  } else {
    __on_every((ip: u8[]): own Socket => tcp_listen_with(ip, port, opts.backlog, opts.reuse_port))
  };
  match bound {
    Ok(sock) => Ok(__listen(sock, false)),
    Err(e) => Err(ListenError { port: port, error: e, tls_error: None }),
  }
}
```

### `13 pub function run_with[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host)`

```fern
<<13 pub function run_with[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host)>>=
pub function run_with[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse)): Result[i32, ListenError] {
  run_with_shutdown(port, opts, init, handler, (reason: string, state: S): () => {})
}

pub function run_with_shutdown[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), shutdown: (string, S) => ()): Result[i32, ListenError] {
  __validate_tls(port, opts)?;
  let l = __serve_listener(port, opts)?;
  __serve_loop_with(l, init, handler, opts, shutdown, None)
}
```

### `14 function __every_v4(): u8[]`

```fern
<<14 function __every_v4(): u8[]>>=
function __every_v4(): u8[] {
  [0u8, 0u8, 0u8, 0u8]
}

function __every_v6(): u8[] {
  [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8]
}

function __eagain(): i32 {
  if target_os() == "darwin" {
    return 35;
  }
  if target_os() == "wasi" {
    return 6;
  }
  11
}

function __enotsup(): i32 {
  if target_os() == "darwin" {
    return 45;
  }
  if target_os() == "wasi" {
    return 58;
  }
  95
}

function __recv_room(): i32 {
  4096
}

function __recv_scratch(): u8[] {
  __alloc_u8(__recv_room())
}
```

### `15 struct __Conns`

```fern
<<15 struct __Conns>>=
// The serve loop lends its host to the request paths. The connections do
// not hold it, so the pool that it shares has one holder. The peer of the
// host is the peer of the connection that the loop lends it to.
struct __Lent { host: platform.Host }

// The loop holds the only reference to its host, so this sets the peer in
// place and allocates nothing.
function __lent_to(own lent: __Lent, peer: Option[net.SocketAddr]): own __Lent {
  __Lent { host: lent.host.with_peer(peer) }
}

// When something must happen, on the monotonic clock. NEVER is later than each
// other time.
struct __Due { ns: i64 }

const NEVER: __Due = __Due { ns: 9223372036854775807i64 };

// A span that is too long to count gives NEVER.
function __due_in(now: i64, span: time.Duration): __Due {
  __Due { ns: now +| span.as_nanos() }
}

function (d: __Due) passed(now: i64): bool {
  d.ns <= now
}

function __sooner(a: __Due, b: __Due): __Due {
  if b.ns < a.ns { b } else { a }
}

// `d` as the end of a wait of a task. None waits for an event.
function (d: __Due) until(): Option[time.Instant] {
  if d.ns == NEVER.ns { None } else { Some(time.instant_from_nanos(d.ns)) }
}

// How long to wait for `d`, in whole milliseconds and never too short. None
// waits for an event.
function __wait_for(d: __Due, now: i64): Option[time.Duration] {
  if d.ns == NEVER.ns {
    return None;
  }
  if d.passed(now) {
    return Some(time.duration_millis(0i64));
  }
  let ms: i64 = (d.ns - now + 999999i64) / 1000000i64;
  Some(time.duration_millis(if ms > 2147483647i64 { 2147483647i64 } else { ms }))
}

// When a request began, or that none has.
struct __Began { ns: i64 }

const NOT_BEGUN: __Began = __Began { ns: -1i64 };

function (b: __Began) at(): Option[i64] {
  if b.ns < 0i64 { None } else { Some(b.ns) }
}

// The index of a connection in the table, or no connection.
@derive(cmp.Eq)
struct __Row { at: i32 }

const NO_ROW: __Row = __Row { at: -1 };

// `free` is the first of the closed rows, and `offs` of each one holds the
// next. `lent` is the row whose buffer is the shared read buffer.
struct __Conns { open: i32, free: __Row, fds: i32[], socks: Socket[], slots: u8[], bufs: u8[][], offs: i32[], pending: u8[][], deadlines: __Due[], due: __Due, keep: bool[], served: i32[], backlog: bool[], queued: i32[], continued: bool[], rate_since: __Began[], rate_base: i32[], send_since: __Began[], send_base: i32[], peers: i32[], addresses: Option[net.SocketAddr][], tails: __Tail[], tls: __Tls[], framing: __Framing[], last: http.HttpFramed, out: builder.Builder, lent: __Row, parked: __Flight[], later: (() => ())[], metrics: metrics.ServerMetrics, pulls: __H2Pull[], producers: __H2Producer[], tls_reads: reactor.Interest, zc_bytes: i32, zc_held: u8[][], zc_slots: i32[], zc_free: bool[], quic: __Quic, date: string, peer_counts: __PeerCounts }

// The open connections of each peer key, in an open-addressing table whose
// size is a power of two. A zero key marks an empty slot, and no peer key is 0.
struct __PeerCounts { keys: i32[], counts: i32[], used: i32 }

enum __Tls { Plain, Secured(server.Session), Lent, Awaiting(Option[server.Session], u8[]), InKernel(server.Session) }

enum __Framing { Http1, Pulling(__Body), Http2(h2.Conn) }
```

### `16 function __pulling(c: __Conns, at: i32): Option[__Body]`

```fern
<<16 function __pulling(c: __Conns, at: i32): Option[__Body]>>=
function __pulling(c: __Conns, at: i32): Option[__Body] {
  match c.framing[at] {
    Pulling(body) => {
      return Some(body);
    },
    _ => {
      return None;
    }
  }
}
```

### `17 enum __Tail`

```fern
<<17 enum __Tail>>=
enum __Tail { NoTail, FileTail(Reader, i64, __Spans), SeamTail(Reader, u8[], __Spans), ChunkTail(ChunkProducer, i32, string), ParkedTail(ChunkProducer, i32, string), ZcTail(u8[], i32, i32) }

struct __Spans { ranges: i64[], seams: u8[][] }
```

### `18 function __after_range(own r: Reader, rest: __Spans): Option[__Tail]`

```fern
<<18 function __after_range(own r: Reader, rest: __Spans): Option[__Tail]>>=
function __after_range(own r: Reader, rest: __Spans): Option[__Tail] {
  let next = __Spans { ranges: rest.ranges, seams: __from(rest.seams, 1) };
  if rest.seams.len() > 0 && rest.seams[0].len() > 0 {
    return Some(SeamTail(r, rest.seams[0], next));
  }
  __range_tail(r, next)
}

function __range_tail(own r: Reader, sp: __Spans): Option[__Tail] {
  if sp.ranges.len() < 2 {
    let _ = r.close();
    return Some(NoTail);
  }
  let rest = __Spans { ranges: __from(sp.ranges, 2), seams: sp.seams };
  if sp.ranges[1] == 0 as i64 {
    return __after_range(r, rest);
  }
  match r.seek(sp.ranges[0], 0) {
    Ok(at) => {
      return Some(FileTail(r, sp.ranges[1], rest));
    },
    Err(e) => {
      let _ = r.close();
      return None;
    }
  }
}

function __from[T](xs: T[], from: i32): T[] {
  let out: T[] = [];
  let i = from;
  while i < xs.len() {
    out = out.append(xs[i]);
    i += 1;
  }
  out
}

function __tail_keeps(t: __Tail): bool {
  match t {
    ChunkTail(_, _, end) => {
      return end.len() > 0;
    },
    ParkedTail(_, _, end) => {
      return end.len() > 0;
    },
    _ => {}
  }
  true
}
```

### `19 struct __Clock`

```fern
<<19 struct __Clock>>=
struct __Clock { sec: i64, date: string, line: string }
```

### `20 function __clock_tick(clk: __Clock): __Clock`

```fern
<<20 function __clock_tick(clk: __Clock): __Clock>>=
function __clock_tick(clk: __Clock): __Clock {
  let sec: i64 = now_unix_ms() / 1000;
  if sec == clk.sec && clk.line.len() > 0 {
    return clk;
  }
  let date: string = time.timestamp_from_unix(sec).format_http_date();
  __Clock { sec: sec, date: date, line: "Date: " + date + "\r\n" }
}

function __serve_wire(out: builder.Builder, method: string, version: string, answer: HttpResponse, keep_alive: bool, clk: __Clock): __Tail {
  if !http.fields_ok(answer.headers) || !http.fields_ok(answer.trailers) {
    return __serve_wire(out, method, version, http.internal_error(""), keep_alive, clk);
  }
  let date = clk.line;
  if answer.headers.has("date") {
    date = "";
  }
  let headless = http.bodiless(answer.status) || method == "HEAD";
  match answer.body {
    BodyFile(path) => {
      let whole: i64[] = [];
      let none: u8[] = [];
      return __wire_file(out, method, version, answer, path, __Spans { ranges: whole, seams: [none, none] }, headless, keep_alive, clk, date);
    },
    BodyFileRanges(path, ranges, seams) => {
      if ranges.len() == 0 || !http.file_ranges_ok(ranges, seams) {
        return __serve_wire(out, method, version, http.internal_error(""), keep_alive, clk);
      }
      return __wire_file(out, method, version, answer, path, __Spans { ranges: ranges, seams: seams }, headless, keep_alive, clk, date);
    },
    BodyChunks(producer) => {
      if answer.status == 101 {
        http.serialize_response_head_into(out, version, answer, false, date);
        return ChunkTail(producer, 0, "");
      }
      return __wire_chunks(out, version, answer, producer, headless, keep_alive, date);
    },
    _ => {
      http.serialize_response_into(out, method, version, answer, keep_alive, date);
      return NoTail;
    }
  }
}

function __wire_missing_file(out: builder.Builder, method: string, version: string, keep_alive: bool, clk: __Clock): own __Tail {
  http.serialize_response_into(out, method, version, http.not_found(), keep_alive, clk.line);
  NoTail
}

function __wire_file(out: builder.Builder, method: string, version: string, resp: HttpResponse, path: string, body: __Spans, headless: bool, keep_alive: bool, clk: __Clock, date: string): own __Tail {
  match open_reader(path) {
    Ok(r) => {
      let ranges: i64[] = [];
      match r.stat() {
        Ok(st) => {
          ranges = http.file_ranges_held(st.size, body.ranges);
        },
        Err(e) => {}
      }
      if ranges.len() == 0 {
        let _ = r.close();
        return __wire_missing_file(out, method, version, keep_alive, clk);
      }
      let framing = date + "Content-Length: " + http.file_ranges_len(ranges, body.seams).to_string() + "\r\n";
      if headless {
        let _ = r.close();
        http.serialize_response_head_into(out, version, resp, keep_alive, framing);
        return NoTail;
      }
      match __range_tail(r, __Spans { ranges: ranges, seams: __from(body.seams, 1) }) {
        Some(t) => {
          http.serialize_response_head_into(out, version, resp, keep_alive, framing);
          out.push_bytes_range(body.seams[0], 0, body.seams[0].len());
          return t;
        },
        None => {
          return __wire_missing_file(out, method, version, keep_alive, clk);
        }
      }
    },
    Err(e) => {
      return __wire_missing_file(out, method, version, keep_alive, clk);
    }
  }
}

function __file_chunks(resp: HttpResponse): HttpResponse {
  let none: u8[] = [];
  let whole: i64[] = [];
  match resp.body {
    BodyFile(path) => {
      return __file_measured(resp, path, whole, [none, none]);
    },
    BodyFileRanges(path, ranges, seams) => {
      if ranges.len() == 0 || !http.file_ranges_ok(ranges, seams) {
        return http.internal_error("");
      }
      return __file_measured(resp, path, ranges, seams);
    },
    _ => {
      return resp;
    }
  }
}
```

### `21 function __file_measured(resp: HttpResponse, path: string, ranges: i64[], seams: u8[][]): HttpResponse`

```fern
<<21 function __file_measured(resp: HttpResponse, path: string, ranges: i64[], seams: u8[][]): HttpResponse>>=
function __file_measured(resp: HttpResponse, path: string, ranges: i64[], seams: u8[][]): HttpResponse {
  match http.file_body(path, ranges, seams) {
    Some(f) => {
      let fields: HeaderMap = resp.headers;
      if !http.bodiless(resp.status) {
        fields = fields.set("content-length", f.len().to_string());
      }
      let none: u8[] = [];
      let producer: ChunkProducer = ChunkProducer { next: (i: i32): Option[u8[]] => f.piece(i), idle_ms: 0, filler: none, trailers: (): HeaderMap => HeaderMap { names: [], values: [] } };
      return HttpResponse { ...resp, body: BodyChunks(producer), headers: fields };
    },
    None => {
      return http.not_found();
    }
  }
}
```

### `23 function __wire_chunks(out: builder.Builder, version: string, resp: HttpResponse, producer: ChunkProducer, headless: ...`

```fern
<<23 function __wire_chunks(out: builder.Builder, version: string, resp: HttpResponse, producer: ChunkProducer, headless: ...>>=
function __wire_chunks(out: builder.Builder, version: string, resp: HttpResponse, producer: ChunkProducer, headless: bool, keep_alive: bool, date: string): __Tail {
  if headless {
    http.serialize_response_head_into(out, version, resp, keep_alive, date);
    return NoTail;
  }
  if version == "HTTP/1.0" {
    http.serialize_response_head_into(out, version, resp, false, date);
    return ChunkTail(producer, 0, "");
  }
  let framing: string = date + "Transfer-Encoding: chunked\r\n";
  if resp.trailers.names.len() > 0 {
    framing = framing + "Trailer: " + resp.trailers.names.join(", ") + "\r\n";
  }
  http.serialize_response_head_into(out, version, resp, keep_alive, framing);
  ChunkTail(producer, 0, http.serialize_fields(resp.trailers) + "\r\n")
}

function __in_flight(c: __Conns, at: i32): bool {
  if c.pending[at].len() > 0 {
    return true;
  }
  match c.tails[at] {
    NoTail => {
      return false;
    },
    _ => {
      return true;
    }
  }
}
```

### `24 function __tail_left(c: __Conns, at: i32): i32`

```fern
<<24 function __tail_left(c: __Conns, at: i32): i32>>=
function __tail_left(c: __Conns, at: i32): i32 {
  let left: i64 = 0 as i64;
  match c.tails[at] {
    FileTail(r, n, rest) => {
      left = n + http.file_ranges_len(rest.ranges, rest.seams);
    },
    SeamTail(r, seam, rest) => {
      left = seam.len() as i64 + http.file_ranges_len(rest.ranges, rest.seams);
    },
    ZcTail(body, from, _) => {
      return body.len() - from;
    },
    _ => {
      return 0;
    }
  }
  if left > 2147483647 as i64 {
    return 2147483647;
  }
  left as i32
}

// Takes the tail out of its slot, so a reader it holds is closed once.
function __tail_drop(own c: __Conns, at: i32): __Conns {
  let (held, tails) = c.tails.swap_at(at, NoTail);
  let d = __Conns { ...c, tails: tails };
  match held {
    FileTail(r, left, rest) => {
      let _ = r.close();
    },
    SeamTail(r, seam, rest) => {
      let _ = r.close();
    },
    ZcTail(_, _, slot) => {
      d = __zc_settled(d, slot);
    },
    _ => {}
  }
  d
}

// Moves the reader of the tail at `at` past its current range or seam.
function __tail_advance(own c: __Conns, at: i32, piece: u8[]): (__Conns, u8[], bool) {
  let (held, tails) = c.tails.swap_at(at, NoTail);
  let d = __Conns { ...c, tails: tails };
  match held {
    FileTail(r, left, after) => {
      return __tail_then(d, at, __after_range(r, after), piece);
    },
    SeamTail(r, seam, after) => {
      return __tail_then(d, at, __range_tail(r, after), piece);
    },
    _ => {}
  }
  return (d, piece, false);
}

function __tail_piece[D: async.Driver](drv: D, own c: __Conns, at: i32): (__Conns, u8[], bool) {
  let none: u8[] = [];
  match c.tails[at] {
    NoTail => {
      return (c, none, true);
    },
    ParkedTail(_, _, _) => {
      return (c, none, true);
    },
    FileTail(r, left, after) => {
      return __file_piece(c, at, r, left, after);
    },
    SeamTail(r, seam, after) => {
      return __tail_advance(c, at, seam);
    },
    ZcTail(body, from, _) => {
      return (__Conns { ...c, tails: c.tails.with(at, NoTail) }, __bytes_from(body, from), true);
    },
    ChunkTail(producer, index, end) => {
      return __chunk_piece(drv, c, at, producer, index, end);
    }
  }
}

function __file_piece(own c: __Conns, at: i32, r: Reader, left: i64, after: __Spans): (__Conns, u8[], bool) {
  let none: u8[] = [];
  let want: i32 = 65536;
  if left < want as i64 {
    want = left as i32;
  }
  match r.read_chunk_bytes(want) {
    Ok(bytes) => {
      if bytes.len() == 0 {
        return (__tail_drop(c, at), none, false);
      }
      let rest: i64 = left - bytes.len() as i64;
      if rest <= 0 as i64 {
        return __tail_advance(c, at, bytes);
      }
      return (__Conns { ...c, tails: c.tails.with(at, FileTail(r, rest, after)) }, bytes, true);
    },
    Err(e) => {
      return (__tail_drop(c, at), none, false);
    }
  }
}

function __tail_then(c: __Conns, at: i32, next: Option[__Tail], piece: u8[]): (__Conns, u8[], bool) {
  match next {
    Some(t) => {
      return (__Conns { ...c, tails: c.tails.with(at, t) }, piece, true);
    },
    None => {
      return (__Conns { ...c, tails: c.tails.with(at, NoTail) }, piece, false);
    }
  }
}

function __chunk_piece[D: async.Driver](drv: D, own c: __Conns, at: i32, producer: ChunkProducer, index: i32, end: string): (__Conns, u8[], bool) {
  let none: u8[] = [];
  let next = producer.next;
  let i = index;
  while true {
    let t = async.task_new((): Option[u8[]] => next(i));
    match async.task_start(t) {
      Done(chunk) => {
        let step = __chunk_step(producer, i, end, chunk);
        if step.2 {
          return (__Conns { ...c, tails: c.tails.with(at, step.0) }, step.1, true);
        }
      },
      Suspended(w) => {
        return (__tail_park(drv, c, at, producer, i, end, t, w), none, true);
      }
    }
    i += 1;
  }
}
```

### `25 function __chunk_step(producer: ChunkProducer, index: i32, end: string, chunk: Option[u8[]]): (__Tail, u8[]...`

```fern
<<25 function __chunk_step(producer: ChunkProducer, index: i32, end: string, chunk: Option[u8[]]): (__Tail, u8[]...>>=
function __chunk_step(producer: ChunkProducer, index: i32, end: string, chunk: Option[u8[]]): (__Tail, u8[], bool) {
  match chunk {
    Some(bytes) => {
      let tail = ChunkTail(producer, index + 1, end);
      if bytes.len() == 0 {
        return (tail, bytes, false);
      }
      return (tail, __chunk_framed(bytes, end), true);
    },
    None => {
      return (NoTail, __chunk_end(producer, end), true);
    }
  }
}

function __chunk_end(producer: ChunkProducer, end: string): u8[] {
  if end.len() == 0 {
    return [];
  }
  ("0\r\n" + http.serialize_fields(producer.trailers()) + end).bytes()
}

function __chunk_framed(bytes: u8[], end: string): u8[] {
  if end.len() == 0 {
    return bytes;
  }
  (bytes.len().to_string_radix(16) + "\r\n").bytes().concat(bytes).concat("\r\n".bytes())
}

function __idle_due(producer: ChunkProducer, now: i64): __Due {
  if producer.idle_ms <= 0 || producer.filler.len() == 0 {
    return NEVER;
  }
  __due_in(now, time.duration_millis(producer.idle_ms as i64))
}

function __flight_filler[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, fi: i32, opts: Config): (__Conns, __Flights) {
  let fl = fls.all[fi];
  let Some(at) = __conns_index(c, fl.fd) else {
    return (c, __flights_idle(fls, fi, NEVER));
  };
  let piece: u8[] = [];
  match c.tails[at] {
    ParkedTail(producer, _, end) => {
      piece = __chunk_framed(producer.filler, end);
      fls = __flights_idle(fls, fi, __idle_due(producer, monotonic_ns()));
    },
    _ => {
      return (c, __flights_idle(fls, fi, NEVER));
    }
  }
  if c.pending[at].len() > 0 {
    return (c, fls);
  }
  let (sent_c, sent_how) = __serve_send(drv, c, at, piece, opts);
  match sent_how {
    Failed => {
      __flight_cancel(drv, fls.all[fi]);
      return (__serve_close(drv, sent_c, at), __flights_remove(fls, fi));
    },
    _ => {
      return (sent_c, fls);
    }
  }
}

function __tail_park[D: async.Driver](drv: D, own c: __Conns, at: i32, producer: ChunkProducer, index: i32, end: string, t: async.Task[Option[u8[]]], w: async.Wait): __Conns {
  let none: i32[] = [];
  let now: i64 = monotonic_ns();
  let fl: __Flight = __flight_watch(drv, __Flight { job: Producer(t), wait: w, fd: c.fds[at], set: none, due: NEVER, method: "", version: "", kept: false, behind: Idle, body: __pulling(c, at), idle: __idle_due(producer, now), ends: NEVER, carrier: Alone, since: NOT_BEGUN, grpc: false });
  match c.framing[at] {
    Pulling(b) => {},
    _ => {
      __rewatch(drv, c, at, __read_interest(c, c.tls[at]));
    }
  }
  __Conns { ...c, tails: c.tails.with(at, ParkedTail(producer, index, end)), deadlines: c.deadlines.with(at, NEVER), parked: c.parked.append(fl) }
}

function __producer_done[D: async.Driver](drv: D, own c: __Conns, fd: i32, chunk: Option[u8[]], opts: Config, clk: __Clock): __Conns {
  let Some(at) = __conns_index(c, fd) else {
    return c;
  };
  let piece: u8[] = [];
  match c.tails[at] {
    ParkedTail(producer, index, end) => {
      let step = __chunk_step(producer, index, end, chunk);
      c = __Conns { ...c, tails: c.tails.with(at, step.0) };
      piece = step.1;
    },
    _ => {
      return c;
    }
  }
  if piece.len() > 0 {
    let sent = __serve_send(drv, c, at, piece, opts);
    c = sent.0;
    match sent.1 {
      Partial => {
        return c;
      },
      Failed => {
        return __serve_close(drv, c, at);
      },
      Whole => {}
    }
  }
  let (drained, ready) = __serve_drain(drv, c, at, opts, clk);
  if ready { __backlog_on(drained, at) } else { drained }
}
```

### `26 function __staged_taken[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, pool: fetch.Idl...`

```fern
<<26 function __staged_taken[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, pool: fetch.Idl...>>=
function __staged_taken[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, opts: Config, pool: fetch.Idle): (__Conns, __Flights) {
  let taken = __parked_taken(c, fls);
  c = taken.0;
  fls = taken.1;
  if __upstream_busy(pool) {
    let upstreams = __shared_turn(drv, pool, c, fls, opts);
    c = upstreams.0;
    fls = upstreams.1;
  }
  if c.later.len() == 0 {
    return (c, fls);
  }
  let work = c.later;
  let none: (() => ())[] = [];
  c = __Conns { ...c, later: none };
  for w in work {
    fls = __background_start(drv, fls, w, opts);
  }
  (c, fls)
}

function __background_start[D: async.Driver](drv: D, fls: __Flights, work: () => (), opts: Config): __Flights {
  let t = async.task_new((): i32 => __background_run(work));
  match async.task_start(t) {
    Suspended(w) => {
      let none: i32[] = [];
      let now = monotonic_ns();
      return __flights_add(fls, __flight_watch(drv, __Flight { job: Background(t), wait: w, fd: -1, set: none, due: NEVER, method: "", version: "", kept: false, behind: Idle, body: None, idle: NEVER, ends: __bound_ends(opts.background_deadline, now), carrier: Alone, since: NOT_BEGUN, grpc: false }));
    },
    Done(v) => {}
  }
  fls
}

function __background_run(work: () => ()): i32 {
  work();
  0
}

function __serve_count(own c: __Conns, at: i32, method: string, status: i32): own __Conns {
  let since = c.rate_since[at];
  __serve_count_from(c, method, status, since)
}

function __serve_count_from(own c: __Conns, method: string, status: i32, since: __Began): own __Conns {
  let m = c.metrics;
  let took = match since.at() { Some(ns) => time.duration_nanos(monotonic_ns() - ns), None => time.DURATION_ZERO };
  let grown = m.request(method, status, took);
  if grown.methods.len() == m.methods.len() {
    return c;
  }
  __Conns { ...c, metrics: grown }
}

function __stage_background(own c: __Conns, resp: HttpResponse): own __Conns {
  match resp.background {
    Some(work) => {
      return __Conns { ...c, later: c.later.append(work) };
    },
    None => {
      return c;
    }
  }
}

function __parked_taken(c: __Conns, fls: __Flights): (__Conns, __Flights) {
  if c.parked.len() == 0 {
    return (c, fls);
  }
  let none: __Flight[] = [];
  let fs: __Flights = fls;
  for fl in c.parked {
    fs = __flights_add(fs, fl);
  }
  (__Conns { ...c, parked: none }, fs)
}

function __conns_index(c: __Conns, fd: i32): Option[i32] {
  if fd >= 0 && fd < SLOT_LIMIT {
    let v = __slot_of(c.slots, fd);
    if v != SLOT_FULL {
      return if v == 0 { None } else { Some(v - 1) };
    }
  }
  let i = 0;
  while i < c.fds.len() {
    if c.fds[i] == fd {
      return Some(i);
    }
    i += 1;
  }
  None
}
```

### `27 const SLOT_LIMIT: i32`

```fern
<<27 const SLOT_LIMIT: i32>>=
const SLOT_LIMIT: i32 = 65536;

const SLOT_FULL: i32 = 65535;
```

### `28 function __slot_of(slots: u8[], fd: i32): i32`

```fern
<<28 function __slot_of(slots: u8[], fd: i32): i32>>=
function __slot_of(slots: u8[], fd: i32): i32 {
  let at: i32 = fd * 2;
  if at + 1 >= slots.len() {
    return 0;
  }
  slots[at] as i32 | slots[at + 1] as i32 << 8
}

function __slot_set(slots: u8[], fd: i32, v: i32): u8[] {
  if fd < 0 || fd >= SLOT_LIMIT {
    return slots;
  }
  let at: i32 = fd * 2;
  while slots.len() <= at + 1 {
    slots = slots.append(0);
  }
  let w: i32 = v;
  if w > SLOT_FULL {
    w = SLOT_FULL;
  }
  slots.with(at, (w & 255) as u8).with(at + 1, (w >> 8) as u8)
}

function __conns_add(own c: __Conns, own sock: Socket, deadline: __Due, peer: i32, addr: Option[net.SocketAddr], tls: __Tls): __Conns {
  let fd: i32 = sock.fd;
  let empty: u8[] = [];
  let keep: bool = false;
  match tls {
    Secured(_) => {
      keep = true;
    },
    Awaiting(next, _) => {
      match next {
        Some(_) => {
          keep = true;
        },
        None => {}
      }
    },
    _ => {}
  }
  if c.free != NO_ROW {
    let k = c.free.at;
    let next = __Row { at: c.offs[k] };
    return __Conns { ...c, open: c.open + 1, free: next, fds: c.fds.with(k, fd), socks: c.socks.with(k, sock), slots: __slot_set(c.slots, fd, k + 1), bufs: c.bufs.with(k, empty), offs: c.offs.with(k, 0), pending: c.pending.with(k, empty), deadlines: c.deadlines.with(k, deadline), due: __sooner(c.due, deadline), keep: c.keep.with(k, keep), served: c.served.with(k, 0), backlog: c.backlog.with(k, false), continued: c.continued.with(k, false), rate_since: c.rate_since.with(k, NOT_BEGUN), rate_base: c.rate_base.with(k, 0), send_since: c.send_since.with(k, NOT_BEGUN), send_base: c.send_base.with(k, 0), peers: c.peers.with(k, peer), addresses: c.addresses.with(k, addr), tails: c.tails.with(k, NoTail), tls: c.tls.with(k, tls), framing: c.framing.with(k, Http1), peer_counts: __peer_raise(c.peer_counts, peer) };
  }
  __Conns { open: c.open + 1, free: c.free, fds: c.fds.append(fd), socks: c.socks.append(sock), slots: __slot_set(c.slots, fd, c.fds.len() + 1), bufs: c.bufs.append(empty), offs: c.offs.append(0), pending: c.pending.append(empty), deadlines: c.deadlines.append(deadline), due: __sooner(c.due, deadline), keep: c.keep.append(keep), served: c.served.append(0), backlog: c.backlog.append(false), queued: c.queued, continued: c.continued.append(false), rate_since: c.rate_since.append(NOT_BEGUN), rate_base: c.rate_base.append(0), send_since: c.send_since.append(NOT_BEGUN), send_base: c.send_base.append(0), peers: c.peers.append(peer), addresses: c.addresses.append(addr), tails: c.tails.append(NoTail), tls: c.tls.append(tls), framing: c.framing.append(Http1), last: c.last, out: c.out, lent: c.lent, parked: c.parked, later: c.later, metrics: c.metrics, pulls: c.pulls, producers: c.producers, tls_reads: c.tls_reads, zc_bytes: c.zc_bytes, zc_held: c.zc_held, zc_slots: c.zc_slots, zc_free: c.zc_free, quic: c.quic, date: c.date, peer_counts: __peer_raise(c.peer_counts, peer) }
}

function __peer_home(peer: i32, size: i32): i32 {
  let h: i32 = peer * -1640531535;
  (h ^ h >> 16) & size - 1
}

function __peer_slot(keys: i32[], peer: i32): i32 {
  let i: i32 = __peer_home(peer, keys.len());
  while keys[i] != 0 && keys[i] != peer {
    i = i + 1 & keys.len() - 1;
  }
  i
}

function __peer_count(t: __PeerCounts, peer: i32): i32 {
  if t.keys.len() == 0 {
    return 0;
  }
  let i: i32 = __peer_slot(t.keys, peer);
  if t.keys[i] != peer {
    return 0;
  }
  t.counts[i]
}

function __peer_raise(t: __PeerCounts, peer: i32): __PeerCounts {
  if peer == 0 {
    return t;
  }
  if (t.used + 1) * 2 > t.keys.len() {
    t = __peer_grow(t);
  }
  let i = __peer_slot(t.keys, peer);
  if t.keys[i] == peer {
    let n = t.counts[i];
    return __PeerCounts { ...t, counts: t.counts.with(i, n + 1) };
  }
  __PeerCounts { keys: t.keys.with(i, peer), counts: t.counts.with(i, 1), used: t.used + 1 }
}

function __peer_grow(t: __PeerCounts): __PeerCounts {
  let size: i32 = t.keys.len() * 2;
  if size < 16 {
    size = 16;
  }
  let keys: i32[] = [];
  let counts: i32[] = [];
  while keys.len() < size {
    keys = keys.append(0);
    counts = counts.append(0);
  }
  let i: i32 = 0;
  while i < t.keys.len() {
    let peer: i32 = t.keys[i];
    if peer != 0 {
      let at: i32 = __peer_slot(keys, peer);
      keys = keys.with(at, peer);
      counts = counts.with(at, t.counts[i]);
    }
    i = i + 1;
  }
  __PeerCounts { keys: keys, counts: counts, used: t.used }
}

// The last connection of a peer empties its slot, and later keys of the same
// probe run shift back so that no lookup stops early.
function __peer_lower(t: __PeerCounts, peer: i32): __PeerCounts {
  if peer == 0 || t.keys.len() == 0 {
    return t;
  }
  let i: i32 = __peer_slot(t.keys, peer);
  if t.keys[i] != peer {
    return t;
  }
  let n: i32 = t.counts[i];
  if n > 1 {
    return __PeerCounts { ...t, counts: t.counts.with(i, n - 1) };
  }
  let mask: i32 = t.keys.len() - 1;
  let hole: i32 = i;
  let k: i32 = i + 1 & mask;
  while t.keys[k] != 0 {
    let key: i32 = t.keys[k];
    let home: i32 = __peer_home(key, t.keys.len());
    if (k - home & mask) >= (k - hole & mask) {
      let count: i32 = t.counts[k];
      t = __PeerCounts { ...t, keys: t.keys.with(hole, key), counts: t.counts.with(hole, count) };
      hole = k;
    }
    k = k + 1 & mask;
  }
  __PeerCounts { keys: t.keys.with(hole, 0), counts: t.counts.with(hole, 0), used: t.used - 1 }
}

function __conns_remove(own c: __Conns, at: i32): __Conns {
  let fd = c.fds[at];
  let peer = c.peers[at];
  let was = c.backlog[at];
  let next = c.free;
  let lent = c.lent;
  if lent.at == at {
    lent = NO_ROW;
  }
  let empty: u8[] = [];
  let r = __Conns { ...c, open: c.open - 1, free: __Row { at: at }, fds: c.fds.with(at, -1), slots: __slot_set(c.slots, fd, 0), addresses: c.addresses.with(at, None), bufs: c.bufs.with(at, empty), offs: c.offs.with(at, next.at), pending: c.pending.with(at, empty), backlog: c.backlog.with(at, false), tails: c.tails.with(at, NoTail), tls: c.tls.with(at, Plain), framing: c.framing.with(at, Http1), lent: lent, peer_counts: __peer_lower(c.peer_counts, peer) };
  __Conns { ...r, queued: __unqueued(r.queued, fd, was), pulls: __pulls_without(r.pulls, fd), producers: __producers_without(r.producers, fd) }
}

function __backlog_on(own c: __Conns, at: i32): own __Conns {
  if c.backlog[at] {
    return c;
  }
  let fd = c.fds[at];
  __Conns { ...c, backlog: c.backlog.with(at, true), queued: c.queued.append(fd) }
}

function __unqueued(queued: i32[], fd: i32, was: bool): i32[] {
  if !was {
    return queued;
  }
  let out: i32[] = [];
  for q in queued {
    if q != fd {
      out = out.append(q);
    }
  }
  out
}

function __backlog_due(c: __Conns, at: i32): __Due {
  if !c.backlog[at] {
    return c.due;
  }
  __sooner(c.due, c.deadlines[at])
}
```

### `29 function __serve_accept[D: async.Driver](drv: D, listener: Socket, c: __Conns, opts: Config)`

```fern
<<29 function __serve_accept[D: async.Driver](drv: D, listener: Socket, c: __Conns, opts: Config)>>=
function __serve_accept[D: async.Driver](drv: D, listener: Socket, own c: __Conns, opts: Config): own __Conns {
  let sock = tcp_accept_with(listener, true);
  if sock.fd < 0 {
    return c;
  }
  let addr = __peer_of(sock);
  let peer = 0;
  if opts.max_connections_per_ip > 0 {
    peer = __peer_key_of(addr);
    if peer != 0 && __peer_count(c.peer_counts, peer) >= opts.max_connections_per_ip {
      tcp_close(sock);
      return c;
    }
  }
  tcp_socket_ctl(sock, 1, 1);
  let tls = Plain;
  match __tls_session(opts) {
    Ok(t) => {
      tls = t;
    },
    Err(_) => {
      tcp_close(sock);
      return c;
    }
  }
  if opts.proxy_protocol {
    tls = __awaiting(tls);
  }
  if drv.watch(sock.fd, __read_interest(c, tls)).is_err() {
    tcp_close(sock);
    return c;
  }
  c.metrics.accepted.inc();
  c.metrics.open.inc();
  __conns_add(c, sock, __due_in(monotonic_ns(), opts.recv_deadline), peer, addr, tls)
}

// __peer_key_of keys a peer for the per-address connection count as
// net.peer_key does: an IPv4 address as one word, an IPv6 address by its
// first eight bytes, never 0 for an address that is known.
function __peer_key_of(addr: Option[net.SocketAddr]): i32 {
  let Some(a) = addr else {
    return 0;
  };
  match a.ip {
    V4(b) => {
      return b[0] as i32 | b[1] as i32 << 8 | b[2] as i32 << 16 | b[3] as i32 << 24;
    },
    V6(b) => {
      let key: i32 = (b[0] as i32 | b[1] as i32 << 8 | b[2] as i32 << 16 | b[3] as i32 << 24) ^ (b[4] as i32 | b[5] as i32 << 8 | b[6] as i32 << 16 | b[7] as i32 << 24);
      if key == 0 {
        return 1;
      }
      return key;
    }
  }
}

function __peer_of(sock: Socket): Option[net.SocketAddr] {
  match net.peer_addr(sock) {
    Ok(a) => {
      return Some(a);
    },
    Err(e) => {
      return None;
    }
  }
}

function __tls_session(opts: Config): Result[__Tls, tls.TlsError] {
  match opts.tls {
    Some(cfg) => {
      let offered: server.Config = cfg;
      if opts.h2 {
        offered = cfg.with_alpn(["h2", "http/1.1"]);
      }
      let sess: server.Session = server.start(offered, random_bytes(server.entropy(offered)))?.session;
      return Ok(Secured(sess));
    },
    None => {
      return Ok(Plain);
    }
  }
}

function __serve_close[D: async.Driver](drv: D, own c: __Conns, at: i32): own __Conns {
  drv.unwatch(c.fds[at]);
  c.metrics.open.dec();
  match c.tls[at] {
    Secured(sess) => {
      if let Ok(step) = sess.close() {
        tcp_send_bytes(c.socks[at], step.output);
      }
    },
    InKernel(sess) => {
      if let Ok(step) = sess.close() {
        ktls.send_records(c.socks[at], step.output);
      }
    },
    Lent => {
      __lent_closed(c, at);
    },
    _ => {}
  }
  __shut(c.socks[at]);
  __conns_remove(__tail_drop(c, at), at)
}

function __serve_read[D: async.Driver](drv: D, own c: __Conns, at: i32, scratch: u8[], opts: Config): (__Conns, bool) {
  match c.tls[at] {
    Secured(_) => {
      return __serve_read_tls(drv, c, at, scratch, opts);
    },
    Awaiting(next, head) => {
      return __serve_read_proxy(drv, c, at, next, head, scratch, opts);
    },
    _ => {
      return __serve_read_plain(drv, c, at, scratch, opts);
    }
  }
}

function __awaiting(own t: __Tls): own __Tls {
  let none: u8[] = [];
  match t {
    Secured(s) => {
      return Awaiting(Some(s), none);
    },
    _ => {
      return Awaiting(None, none);
    }
  }
}
```

### `30 function __serve_read_proxy[D: async.Driver](drv: D, c: __Conns, at: i32, next: Option[server.Session], hea...`

```fern
<<30 function __serve_read_proxy[D: async.Driver](drv: D, c: __Conns, at: i32, next: Option[server.Session], hea...>>=
function __serve_read_proxy[D: async.Driver](drv: D, own c: __Conns, at: i32, next: Option[server.Session], head: u8[], scratch: u8[], opts: Config): (__Conns, bool) {
  let deadline = c.deadlines[at];
  let read: (__Conns, bool) = __serve_read_plain(drv, c, at, scratch, opts);
  let bytes: u8[] = head.concat(read.0.bufs[at]);
  let empty: u8[] = [];
  let lent = read.0.lent;
  if lent.at == at {
    lent = NO_ROW;
  }
  c = __Conns { ...read.0, bufs: read.0.bufs.with(at, empty), lent: lent, deadlines: read.0.deadlines.with(at, deadline), due: __sooner(read.0.due, deadline) };
  match forwarded.proxy_header(bytes, 0) {
    HeaderRead(src, n) => {
      return __proxied(drv, c, at, next, src, __bytes_from(bytes, n), opts, read.1);
    },
    HeaderShort => {
      return (__Conns { ...c, tls: c.tls.with(at, Awaiting(next, bytes)) }, read.1 || bytes.len() > 65551);
    },
    HeaderBad => {
      return (c, true);
    }
  }
}

function __proxied[D: async.Driver](drv: D, own c: __Conns, at: i32, next: Option[server.Session], src: Option[net.SocketAddr], rest: u8[], opts: Config, done: bool): (__Conns, bool) {
  match src {
    Some(a) => {
      c = __Conns { ...c, addresses: c.addresses.with(at, src) };
    },
    None => {}
  }
  match next {
    Some(sess) => {
      let took: (__Conns, __Tls, u8[], bool, bool) = __tls_taken(drv, c, at, Secured(sess), rest[0:rest.len()], opts);
      return (__Conns { ...took.0, bufs: took.0.bufs.with(at, took.2), tls: took.0.tls.with(at, took.1) }, done || took.3);
    },
    None => {
      return (__Conns { ...c, bufs: c.bufs.with(at, rest), tls: c.tls.with(at, Plain) }, done);
    }
  }
}

function __serve_read_plain[D: async.Driver](drv: D, c: __Conns, at: i32, scratch: u8[], opts: Config): (__Conns, bool) {
  unsafe {
    let buf = c.bufs[at];
    let was_idle = buf.len() == 0;
    let lent = c.lent;
    let done = false;
    let more = true;
    while more {
      if lent.at == at {
        buf = __bytes_from(buf, 0);
        lent = NO_ROW;
      }
      __arr_set_len(scratch, __recv_room());
      let n = drv.recv_into(c.socks[at], scratch);
      if n == 0 - __eagain() {
        more = false;
      } else if n <= 0 {
        let stopped = __plain_stopped(c, at, n);
        c = stopped.0;
        done = stopped.1;
        more = !done;
      } else {
        __arr_set_len(scratch, n);
        if buf.len() == 0 {
          buf = scratch;
          lent = __Row { at: at };
        } else {
          buf = buf.concat(scratch);
        }
        if buf.len() > http.request_bytes_cap(opts.limits) {
          more = false;
          done = true;
        } else {
          more = n == __recv_room();
        }
      }
    }
    if done || !was_idle || buf.len() == 0 {
      return (__Conns { ...c, bufs: c.bufs.with(at, buf), lent: lent }, done);
    }
    let deadline = __due_in(monotonic_ns(), opts.recv_deadline);
    return (__Conns { ...c, bufs: c.bufs.with(at, buf), lent: lent, deadlines: c.deadlines.with(at, deadline), due: __sooner(c.due, deadline) }, false);
  }
}

function __read_onto(buf: u8[], plain: u8[]): u8[] {
  if buf.len() == 0 {
    return plain;
  }
  buf.concat(plain)
}

function __serve_read_tls[D: async.Driver](drv: D, own c: __Conns, at: i32, scratch: u8[], opts: Config): (__Conns, bool) {
  unsafe {
    let buf = c.bufs[at];
    let was_idle = buf.len() == 0;
    let t = c.tls[at];
    c = __Conns { ...c, tls: c.tls.with(at, Plain) };
    let was = false;
    if let Secured(sess) = t {
      was = sess.connected();
    }
    let done = false;
    let more = true;
    let advanced = false;
    while more {
      __arr_set_len(scratch, __recv_room());
      let n = drv.recv_into(c.socks[at], scratch);
      if n == 0 - __eagain() {
        more = false;
      } else if n <= 0 {
        more = false;
        done = true;
      } else {
        let took = __tls_taken(drv, c, at, t, scratch[0:n], opts);
        c = took.0;
        t = took.1;
        buf = __read_onto(buf, took.2);
        done = took.3;
        advanced = advanced || took.4;
        more = !done && n == __recv_room() && buf.len() <= http.request_bytes_cap(opts.limits);
        if buf.len() > http.request_bytes_cap(opts.limits) {
          done = true;
        }
      }
    }
    c = __Conns { ...c, bufs: c.bufs.with(at, buf), tls: c.tls.with(at, t) };
    let off = __serve_handshook(c, at, was, done, opts);
    c = off.0;
    done = off.1;
    if let Secured(now) = t {
      advanced = advanced || !was && now.connected();
    }
    if !done && was_idle && buf.len() == 0 && advanced {
      // The handshake moved on: the deadline restarts for the peer's next
      // flight or request, so the server's own handshake work is not charged.
      let next = __due_in(monotonic_ns(), opts.recv_deadline);
      return (__Conns { ...c, deadlines: c.deadlines.with(at, next), due: __sooner(c.due, next) }, false);
    }
    if done || !was_idle || buf.len() == 0 {
      return (c, done);
    }
    let deadline = __due_in(monotonic_ns(), opts.recv_deadline);
    return (__Conns { ...c, deadlines: c.deadlines.with(at, deadline), due: __sooner(c.due, deadline) }, false);
  }
}
```

### `31 function __serve_handshook(c: __Conns, at: i32, was: bool, done: bool, opts: Config): (__Conns, boole...`

```fern
<<31 function __serve_handshook(c: __Conns, at: i32, was: bool, done: bool, opts: Config): (__Conns, boole...>>=
function __serve_handshook(c: __Conns, at: i32, was: bool, done: bool, opts: Config): (__Conns, bool) {
  if done || was || !__ktls_asked(opts) {
    return (c, done);
  }
  if let Secured(sess) = c.tls[at] {
    if sess.connected() {
      return __serve_offload(c, at, sess);
    }
  }
  (c, done)
}

function __serve_offload(c: __Conns, at: i32, sess: server.Session): (__Conns, bool) {
  if c.pending[at].len() != 0 {
    return (c, false);
  }
  if let Some(o) = sess.offload() {
    match ktls.attach(c.socks[at], o.keys) {
      ktls.Kernel => {
        return (__Conns { ...c, tls: c.tls.with(at, InKernel(o.session)) }, false);
      },
      ktls.Unchanged => {},
      ktls.Broken(_) => {
        return (c, true);
      }
    }
  }
  (c, false)
}

function __plain_stopped(c: __Conns, at: i32, n: i32): (__Conns, bool) {
  if n == -5 {
    if let InKernel(_) = c.tls[at] {
      return __kernel_record(c, at);
    }
  }
  (c, true)
}

function __kernel_record(c: __Conns, at: i32): (__Conns, bool) {
  let sock = c.socks[at];
  if let InKernel(sess) = c.tls[at] {
    match ktls.read_now(sock) {
      ktls.Opened(t, content) => {
        match sess.read(ktls.framed(t, content), clock.now()) {
          Ok(step) => {
            let c2 = __Conns { ...c, tls: c.tls.with(at, InKernel(step.session)) };
            if ktls.send_records(sock, step.output) < 0 || ktls.install(sock, step.rekeyed) < 0 {
              return (c2, true);
            }
            return (c2, step.closed);
          },
          Err(f) => {
            ktls.send_records(sock, f.alert);
            return (c, true);
          }
        }
      },
      ktls.NothingYet => {
        return (c, false);
      },
      ktls.ReadFailed(e) => {
        if e == 74 {
          ktls.send_alert(sock, alert.BadRecordMac);
        }
        return (c, true);
      },
      _ => {
        return (c, true);
      }
    }
  }
  (c, true)
}

// The fifth answer is true when the step sent the peer a handshake flight.
function __tls_taken[D: async.Driver](drv: D, own c: __Conns, at: i32, t: __Tls, raw: [u8], opts: Config): (__Conns, __Tls, u8[], bool, bool) {
  let none: u8[] = [];
  if let Secured(sess) = t {
    match sess.read(raw, clock.now()) {
      Ok(step) => {
        let done = step.closed;
        if step.output.len() > 0 {
          let sent = __serve_send_raw(drv, c, at, step.output, opts);
          c = sent.0;
          match sent.1 {
            Failed => {
              done = true;
            },
            _ => {}
          }
        }
        return (c, Secured(step.session), step.data, done, step.output.len() > 0 && !step.session.connected());
      },
      Err(f) => {
        tcp_send_bytes(c.socks[at], f.alert);
        return (c, Plain, none, true, false);
      }
    }
  }
  (c, t, none, true, false)
}

function __bytes_from(buf: u8[], from: i32): u8[] {
  __bytes_range(buf, from, buf.len())
}
```

### `32 enum __Behind`

```fern
<<32 enum __Behind>>=
enum __Behind { Pipelined, Idle, Expecting, Illformed(i32) }
```

### `33 function __serve_behind(fr: http.HttpFraming, none: http.HttpFramed): (__Behind, http.HttpFramed)`

```fern
<<33 function __serve_behind(fr: http.HttpFraming, none: http.HttpFramed): (__Behind, http.HttpFramed)>>=
function __serve_behind(fr: http.HttpFraming, none: http.HttpFramed): (__Behind, http.HttpFramed) {
  match fr {
    http.Complete(f) => {
      return (Pipelined, f);
    },
    http.Incomplete => {
      return (Idle, none);
    },
    http.Continue => {
      return (Expecting, none);
    },
    http.Malformed(status) => {
      return (Illformed(status), none);
    }
  }
}

function __tail_persists(behind: __Behind, eof: bool): bool {
  match behind {
    Pipelined => {
      return true;
    },
    Idle => {
      return !eof;
    },
    Expecting => {
      return !eof;
    },
    Illformed(_) => {
      return false;
    }
  }
}

function __serve_took(c: __Conns, at: i32, f: http.HttpFramed, opts: Config, eof: bool, stop: __Stop): (__Conns, bool, __Behind, http.HttpFramed) {
  let served: i32 = c.served[at] + 1;
  let keep: bool = f.keep_alive && served < opts.keep_alive_requests && !__serve_stopping(stop);
  let due = __backlog_due(c, at);
  let queued: i32[] = __unqueued(c.queued, c.fds[at], c.backlog[at]);
  let off: i32 = c.offs[at] + f.len;
  let last: http.HttpFramed = http.framed_kept(f);
  let parsed: (__Behind, http.HttpFramed) = (Idle, f);
  if off < c.bufs[at].len() {
    parsed = __serve_behind(http.parse_request_framed_from(c.bufs[at], off, opts.limits, last), f);
  }
  if keep {
    keep = __tail_persists(parsed.0, eof);
  }
  (__Conns { ...c, offs: c.offs.with(at, off), served: c.served.with(at, served), due: due, queued: queued, backlog: c.backlog.with(at, false), continued: c.continued.with(at, false), last: last, keep: c.keep.with(at, keep) }, keep, parsed.0, parsed.1)
}

function __serve_compact(own c: __Conns, at: i32): own __Conns {
  if c.lent.at == at {
    return __Conns { ...c, bufs: c.bufs.with(at, __bytes_from(c.bufs[at], c.offs[at])), offs: c.offs.with(at, 0), lent: NO_ROW };
  }
  if c.offs[at] == 0 {
    return c;
  }
  __Conns { ...c, bufs: c.bufs.with(at, __bytes_from(c.bufs[at], c.offs[at])), offs: c.offs.with(at, 0) }
}

function __pipeline_burst(): i32 {
  32
}

function __serve_next(own c: __Conns, at: i32, opts: Config): own __Conns {
  let now = monotonic_ns();
  let span = opts.keep_alive_idle;
  if c.bufs[at].len() > c.offs[at] {
    span = opts.recv_deadline;
  }
  let deadline = __due_in(now, span);
  c = __Conns { ...c, deadlines: c.deadlines.with(at, deadline), due: __sooner(c.due, deadline), rate_since: c.rate_since.with(at, NOT_BEGUN) };
  __body_deadline(c, at, opts, now)
}

function __body_deadline(own c: __Conns, at: i32, opts: Config, now: i64): own __Conns {
  let base = c.rate_base[at];
  let buf = c.bufs[at];
  let since = now;
  if let Some(ns) = c.rate_since[at].at() {
    since = ns;
  } else {
    if buf.len() <= c.offs[at] || !http.header_block_complete(buf, c.offs[at], opts.limits) {
      return c;
    }
    base = buf.len();
  }
  let earned = since + opts.data_rate_grace.as_nanos();
  if opts.min_data_rate > 0 {
    earned += (buf.len() - base) as i64 * (1000000000 as i64) / (opts.min_data_rate as i64);
  }
  let deadline = c.deadlines[at];
  if earned > deadline.ns {
    deadline = __Due { ns: earned };
  }
  __Conns { ...c, deadlines: c.deadlines.with(at, deadline), due: __sooner(c.due, deadline), rate_since: c.rate_since.with(at, __Began { ns: since }), rate_base: c.rate_base.with(at, base) }
}

function __serve_ready[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config, behind: __Behind, clk: __Clock): own (__Conns, bool) {
  match behind {
    Pipelined => {
      return (c, true);
    },
    Idle => {
      return (__serve_next(c, at, opts), false);
    },
    Expecting => {
      return (__serve_continue(drv, c, at, opts), false);
    },
    Illformed(status) => {
      return (__serve_refuse(drv, c, at, status, opts, clk), false);
    }
  }
}
```

### `34 function __serve_continue[D: async.Driver](drv: D, c: __Conns, at: i32, opts: Config): __Conns`

```fern
<<34 function __serve_continue[D: async.Driver](drv: D, c: __Conns, at: i32, opts: Config): __Conns>>=
function __serve_continue[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config): own __Conns {
  if c.continued[at] {
    return __serve_next(c, at, opts);
  }
  c = __Conns { ...c, continued: c.continued.with(at, true), keep: c.keep.with(at, true) };
  c.out.push("HTTP/1.1 100 Continue\r\n\r\n");
  let (sent_c, sent_how) = __serve_send_out(drv, c, at, opts);
  match sent_how {
    Partial => {
      return sent_c;
    },
    Failed => {
      return __serve_close(drv, sent_c, at);
    },
    Whole => {
      return __serve_next(sent_c, at, opts);
    }
  }
}

function __serve_refuse[D: async.Driver](drv: D, own c: __Conns, at: i32, status: i32, opts: Config, clk: __Clock): own __Conns {
  c = __Conns { ...c, metrics: c.metrics.request("", status, time.DURATION_ZERO) };
  __serve_wire(c.out, "GET", "HTTP/1.1", http.text(status, ""), false, clk);
  let (sent_c, sent_how) = __serve_send_out(drv, __Conns { ...c, keep: c.keep.with(at, false) }, at, opts);
  match sent_how {
    Partial => {
      return sent_c;
    },
    Failed => {
      return __serve_close(drv, sent_c, at);
    },
    Whole => {
      return __serve_close(drv, sent_c, at);
    }
  }
}

function __serve_respond[D: async.Driver](drv: D, own c: __Conns, at: i32, method: string, version: string, resp: HttpResponse, keep_alive: bool, opts: Config, answered: i32, behind: __Behind, clk: __Clock): (__Conns, bool) {
  resp = __with_alt_svc(c, resp);
  c = __serve_count(c, at, method, resp.status);
  c = __stage_background(c, resp);
  let rest = __serve_tail_wire(c, at, method, version, resp, keep_alive, clk);
  let keeps = c.keep[at] && keep_alive && __tail_keeps(rest);
  let corked = __corks(rest, keeps, answered, behind);
  c = __Conns { ...c, tails: c.tails.with(at, rest), keep: c.keep.with(at, keeps) };
  if corked {
    return (c, true);
  }
  let sent = __serve_send_out(drv, c, at, opts);
  c = sent.0;
  match sent.1 {
    Partial => {
      return (c, false);
    },
    Failed => {
      return (__serve_close(drv, c, at), false);
    },
    Whole => {}
  }
  let produced = __serve_produce(drv, c, at, opts);
  c = produced.0;
  match produced.1 {
    Partial => {
      return (c, false);
    },
    Failed => {
      return (__serve_close(drv, c, at), false);
    },
    Whole => {}
  }
  if !c.keep[at] {
    return (__serve_close(drv, c, at), false);
  }
  let ready = __serve_ready(drv, c, at, opts, behind, clk);
  c = ready.0;
  if !ready.1 {
    return (c, false);
  }
  if answered >= __pipeline_burst() {
    return (__backlog_on(c, at), false);
  }
  (c, true)
}

function __corks(rest: __Tail, persists: bool, answered: i32, behind: __Behind): bool {
  if !persists || answered >= __pipeline_burst() {
    return false;
  }
  match rest {
    NoTail => {},
    _ => {
      return false;
    }
  }
  match behind {
    Pipelined => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __drain_pending[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config): own (__Conns, __Sent) {
  if c.pending[at].len() == 0 {
    return (c, Whole);
  }
  let pending: u8[] = c.pending[at];
  __serve_send_raw(drv, c, at, pending, opts)
}
```

### `35 function __serve_drain[D: async.Driver](drv: D, c: __Conns, at: i32, opts: Config, clk: __Clock): (__Conns,...`

```fern
<<35 function __serve_drain[D: async.Driver](drv: D, c: __Conns, at: i32, opts: Config, clk: __Clock): (__Conns,...>>=
function __serve_drain[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config, clk: __Clock): (__Conns, bool) {
  let sent = __drain_pending(drv, c, at, opts);
  c = sent.0;
  match sent.1 {
    Partial => {
      return (c, false);
    },
    Failed => {
      return (__serve_close(drv, c, at), false);
    },
    Whole => {}
  }
  let produced = __serve_produce(drv, __Conns { ...c, pending: c.pending.with(at, []) }, at, opts);
  c = produced.0;
  match produced.1 {
    Partial => {
      return (c, false);
    },
    Failed => {
      return (__serve_close(drv, c, at), false);
    },
    Whole => {}
  }
  if !c.keep[at] {
    return (__serve_close(drv, c, at), false);
  }
  if drv.watch(c.fds[at], __read_interest(c, c.tls[at])).is_err() {
    return (__serve_close(drv, c, at), false);
  }
  let parsed = __serve_behind(http.parse_request_framed_from(c.bufs[at], c.offs[at], opts.limits, c.last), c.last);
  let ready = __serve_ready(drv, __Conns { ...c, pending: c.pending.with(at, []) }, at, opts, parsed.0, clk);
  ready
}
```

### `36 enum __H2Mode`

```fern
<<36 enum __H2Mode>>=
// Whether a connection speaks HTTP/2. `Http2Awaited` is a connection that sent
// a part of the preface.
@derive(cmp.Eq)
enum __H2Mode { Http2Absent, Http2Served, Http2Awaited }
```

### `37 function __h2_mode(c: __Conns, at: i32, opts: Config): __H2Mode`

```fern
<<37 function __h2_mode(c: __Conns, at: i32, opts: Config): __H2Mode>>=
function __h2_mode(c: __Conns, at: i32, opts: Config): __H2Mode {
  match c.framing[at] {
    Http2(conn) => {
      return Http2Served;
    },
    _ => {}
  }
  if !opts.h2 || c.served[at] > 0 {
    return Http2Absent;
  }
  if __alpn_h2(c, at) {
    return Http2Served;
  }
  let buf: u8[] = c.bufs[at];
  let from: i32 = c.offs[at];
  let want: u8[] = h2.preface();
  let i: i32 = 0;
  while i < want.len() && from + i < buf.len() {
    if buf[from + i] != want[i] {
      return Http2Absent;
    }
    i = i + 1;
  }
  if buf.len() - from < want.len() {
    return Http2Awaited;
  }
  Http2Served
}

function __alpn_h2(c: __Conns, at: i32): bool {
  match c.tls[at] {
    Secured(sess) => {
      return sess.alpn() == "h2";
    },
    InKernel(sess) => {
      return sess.alpn() == "h2";
    },
    _ => {
      return false;
    }
  }
}

function __h2_config(opts: Config, streaming: bool): h2.Config {
  h2.Config { ...h2.config(), max_header_list: opts.limits.header_bytes, max_body: opts.limits.body, max_concurrent_streams: opts.max_in_flight, stream_bodies: streaming }
}

function __h2_streaming(opts: Config): bool {
  opts.stream_bodies && async.parks()
}

function __serve_h2[D: async.Driver](drv: D, lent: __Lent, own c: __Conns, own fls: __Flights, at: i32, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop, eof: bool): (__Conns, __Flights) {
  c = __h2_opened(drv, c, at, opts, true);
  let step = __h2_fed(c, at);
  c = __h2_taken(c, at);
  let answered = __h2_more(drv, __h2_answered(drv, lent, __H2Answered { conn: step.conn, conns: c, fls: fls, out: step.output }, step.events, at, handler, opts, stop), at);
  let conn = answered.conn;
  let out = answered.out;
  let flights = answered.fls;
  let closing = conn.closed() || eof;
  c = answered.conns;
  c = __Conns { ...c, framing: c.framing.with(at, Http2(conn)), keep: c.keep.with(at, !closing) };
  __h2_flushed(drv, c, flights, at, out, opts, closing)
}

function __h2_settled[D: async.Driver](drv: D, own a: __H2Answered, at: i32, opts: Config): (__Conns, __Flights) {
  let conns = a.conns;
  conns = __Conns { ...conns, framing: conns.framing.with(at, Http2(a.conn)) };
  __h2_flushed(drv, conns, a.fls, at, a.out, opts, a.conn.closed())
}

function __h2_event[D: async.Driver](drv: D, lent: __Lent, own c: __Conns, own fls: __Flights, fd: i32, at: i32, eof: bool, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop, clk: __Clock): (__Conns, __Flights) {
  let served = __serve_h2(drv, lent, c, fls, at, handler, opts, stop, eof);
  if __flight_at(served.1, fd).is_none() {
    return served;
  }
  let woken = __h2_pulls_woken(drv, served.0, served.1, fd, opts, clk);
  __h2_after_pulls(drv, woken.0, woken.1, fd, opts)
}

function __h2_pulls_woken[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fd: i32, opts: Config, clk: __Clock): (__Conns, __Flights) {
  let streams: frame.StreamId[] = [];
  let producers: bool[] = [];
  for fl in fls.all {
    if let OnH2(stream) = fl.carrier {
      if __flight_pair(fl, fd).is_some() {
        streams = streams.append(stream);
        producers = producers.append(__is_producer(fl));
      }
    }
  }
  let i = 0;
  while i < streams.len() {
    if let Some(fi) = __flight_on_stream(fls, fd, streams[i], producers[i]) {
      let wake = __flight_woken(fls.all[fi], fd);
      let woke = __flight_wake(drv, c, fls, fi, wake, opts, clk);
      c = woke.0;
      fls = woke.1;
    }
    i += 1;
  }
  (c, fls)
}

function __is_producer(fl: __Flight): bool {
  match fl.job {
    Producer(t) => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __on_h2_stream(fl: __Flight, stream: frame.StreamId): bool {
  match fl.carrier {
    OnH2(own_stream) => own_stream.number == stream.number,
    _ => false,
  }
}

function __flight_on_stream(fls: __Flights, fd: i32, stream: frame.StreamId, producer: bool): Option[i32] {
  let i: i32 = 0;
  while i < fls.all.len() {
    if fls.all[i].fd == fd && __on_h2_stream(fls.all[i], stream) && __is_producer(fls.all[i]) == producer {
      return Some(i);
    }
    i = i + 1;
  }
  None
}
```

### `38 function __h2_after_pulls[D: async.Driver](drv: D, c: __Conns, fls: __Flights, fd: i32, opts: Config): (__...`

```fern
<<38 function __h2_after_pulls[D: async.Driver](drv: D, c: __Conns, fls: __Flights, fd: i32, opts: Config): (__...>>=
function __h2_after_pulls[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fd: i32, opts: Config): (__Conns, __Flights) {
  let Some(at) = __conns_index(c, fd) else {
    return (c, fls);
  };
  if c.pulls.len() == 0 && c.producers.len() == 0 {
    return (c, fls);
  }
  match c.framing[at] {
    Http2(conn) => {
      let a = __h2_more(drv, __h2_consumed(__H2Answered { conn: conn, conns: c, fls: fls, out: [] }, at), at);
      if a.out.len() == 0 {
        return (__Conns { ...a.conns, framing: a.conns.framing.with(at, Http2(a.conn)) }, a.fls);
      }
      return __h2_settled(drv, a, at, opts);
    },
    _ => {
      return (c, fls);
    }
  }
}

function __h2_fed(c: __Conns, at: i32): h2.Step {
  let bytes: u8[] = c.bufs[at];
  let from: i32 = c.offs[at];
  if from > 0 {
    bytes = __bytes_from(bytes, from);
  }
  match c.framing[at] {
    Http2(conn) => {
      return conn.read(bytes);
    },
    _ => {}
  }
  h2.Step { conn: h2.server(h2.config()).conn, output: [], events: [] }
}

function __h2_taken(own c: __Conns, at: i32): own __Conns {
  let lent = c.lent;
  if lent.at == at {
    lent = NO_ROW;
  }
  __Conns { ...c, bufs: c.bufs.with(at, []), offs: c.offs.with(at, 0), lent: lent }
}

function __h2_turn_with[D: async.Driver, S](drv: D, lent: __Lent, own c: __Conns, at: i32, st: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), opts: Config, stop: __Stop, eof: bool, mode: __H2Mode): (__Conns, S) {
  if mode != Http2Served {
    if eof {
      return (__serve_close(drv, c, at), st);
    }
    return (c, st);
  }
  c = __h2_opened(drv, c, at, opts, false);
  let step: h2.Step = __h2_fed(c, at);
  c = __h2_taken(c, at);
  let conn: h2.Conn = step.conn;
  let out: u8[] = step.output;
  for e in step.events {
    match e {
      h2.Request(stream, req) => {
        let stepped: (__Conns, h2.Conn, S, u8[]) = __h2_step_with(lent, c, at, conn, stream, req, st, handler, opts, stop);
        c = stepped.0;
        conn = stepped.1;
        st = stepped.2;
        out = out.concat(stepped.3);
      },
      _ => {}
    }
  }
  c = __Conns { ...c, framing: c.framing.with(at, Http2(conn)), keep: c.keep.with(at, !conn.closed() && !eof) };
  let flushed: (__Conns, __Flights) = __h2_flushed(drv, c, __flights_none(), at, out, opts, conn.closed() || eof);
  (flushed.0, st)
}

function __h2_step_with[S](lent: __Lent, own c: __Conns, at: i32, conn: h2.Conn, stream: frame.StreamId, req: HttpRequest, st: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), opts: Config, stop: __Stop): (__Conns, h2.Conn, S, u8[]) {
  c = __serve_started(c, at);
  let stepped: (S, HttpResponse) = (st, http.text(503, ""));
  if !__serve_not_ready(req, opts, stop) {
    stepped = __serve_step(handler, st, req, lent.host, opts);
  }
  c = __serve_count(c, at, req.method, stepped.1.status);
  let r: h2.Step = conn.with_date(c.date).respond(stream, __with_alt_svc(c, stepped.1));
  (c, r.conn, stepped.0, r.output)
}

function __h2_flushed[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, at: i32, out: u8[], opts: Config, closing: bool): (__Conns, __Flights) {
  if out.len() > 0 {
    let sent = __serve_send(drv, c, at, out, opts);
    c = sent.0;
    match sent.1 {
      Partial => {
        return (c, fls);
      },
      Failed => {
        return __h2_close(drv, c, fls, at);
      },
      Whole => {}
    }
  }
  if closing {
    return __h2_close(drv, c, fls, at);
  }
  c = __serve_next(c, at, opts);
  if __flight_at(fls, c.fds[at]).is_some() {
    c = __Conns { ...c, deadlines: c.deadlines.with(at, NEVER) };
  }
  (c, fls)
}

function __h2_close[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, at: i32): (__Conns, __Flights) {
  let fd = c.fds[at];
  let kept: __Flight[] = [];
  for fl in fls.all {
    if fl.fd == fd {
      __flight_cancel(drv, fl);
    } else {
      kept = kept.append(fl);
    }
  }
  (__serve_close(drv, c, at), __flights_of(kept))
}

function __h2_turn[D: async.Driver](drv: D, lent: __Lent, own c: __Conns, own fls: __Flights, at: i32, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop, eof: bool, mode: __H2Mode): (__Conns, __Flights) {
  if mode == Http2Served {
    return __serve_h2(drv, lent, c, fls, at, handler, opts, stop, eof);
  }
  if eof {
    return __h2_close(drv, c, fls, at);
  }
  (c, fls)
}
```

### `39 function __h2_framed(c: __Conns, fd: i32): bool`

```fern
<<39 function __h2_framed(c: __Conns, fd: i32): bool>>=
function __h2_framed(c: __Conns, fd: i32): bool {
  let Some(at) = __conns_index(c, fd) else {
    return false;
  };
  match c.framing[at] {
    Http2(conn) => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __flight_event[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fd: i32, readiness: i32, scratch: u8[], opts: Config, clk: __Clock, pool: fetch.Idle): (__Conns, __Flights, bool) {
  if __upstream_owned(pool, fd) {
    let upstream = __shared_event(drv, pool, c, fls, fd, readiness, opts);
    return (upstream.0, upstream.1, true);
  }
  if let Some(fi) = __flight_index(fls, fd) {
    let wake = __flight_woken(fls.all[fi], fd);
    let woke = __flight_wake(drv, c, fls, fi, wake, opts, clk);
    let taken = __staged_taken(drv, woke.0, woke.1, opts, pool);
    return (taken.0, taken.1, true);
  }
  if let Some(busy) = __flight_at(fls, fd) {
    let held = __serve_held_event(drv, c, fls, busy, fd, readiness, scratch, opts);
    let taken = __staged_taken(drv, held.0, held.1, opts, pool);
    return (taken.0, taken.1, true);
  }
  (c, fls, false)
}

function __h2_opened[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config, streamable: bool): __Conns {
  match c.framing[at] {
    Http2(open) => {
      return c;
    },
    _ => {}
  }
  let start = h2.server(__h2_config(opts, streamable && __h2_streaming(opts)));
  c = __Conns { ...c, framing: c.framing.with(at, Http2(start.conn)) };
  __serve_send(drv, c, at, start.output, opts).0
}
```

### `40 struct __H2Answered`

```fern
<<40 struct __H2Answered>>=
struct __H2Answered { conn: h2.Conn, conns: __Conns, fls: __Flights, out: u8[] }

struct __H2Body { data: Cell[u8[]], ended: Cell[i32], consumed: Cell[i32], fault: Cell[Option[StreamFault]], done: Cell[bool] }

struct __H2Pull { fd: i32, stream: frame.StreamId, body: __H2Body }

struct __H2Producer { fd: i32, stream: frame.StreamId, producer: ChunkProducer, index: i32, trailers: HeaderMap, running: bool }
```

### `41 function __h2_pending_max(): i32`

```fern
<<41 function __h2_pending_max(): i32>>=
function __h2_pending_max(): i32 {
  65536
}

function __pull_at(c: __Conns, fd: i32, stream: frame.StreamId): Option[i32] {
  let i = 0;
  while i < c.pulls.len() {
    if c.pulls[i].fd == fd && c.pulls[i].stream.number == stream.number {
      return Some(i);
    }
    i += 1;
  }
  None
}

function __producer_at(c: __Conns, fd: i32, stream: frame.StreamId): Option[i32] {
  let i = 0;
  while i < c.producers.len() {
    if c.producers[i].fd == fd && c.producers[i].stream.number == stream.number {
      return Some(i);
    }
    i += 1;
  }
  None
}

function __pulls_without(pulls: __H2Pull[], fd: i32): __H2Pull[] {
  let out: __H2Pull[] = [];
  for p in pulls {
    if p.fd != fd {
      out = out.append(p);
    }
  }
  out
}

function __producers_without(ps: __H2Producer[], fd: i32): __H2Producer[] {
  let out: __H2Producer[] = [];
  for p in ps {
    if p.fd != fd {
      out = out.append(p);
    }
  }
  out
}

function __pull_removed(pulls: __H2Pull[], at: i32): __H2Pull[] {
  let out: __H2Pull[] = [];
  let i = 0;
  while i < pulls.len() {
    if i != at {
      out = out.append(pulls[i]);
    }
    i += 1;
  }
  out
}

function __producer_removed(own ps: __H2Producer[], at: i32): __H2Producer[] {
  let out: __H2Producer[] = [];
  let i = 0;
  while i < ps.len() {
    if i != at {
      out = out.append(ps[i]);
    }
    i += 1;
  }
  out
}

function __h2_body_source(body: __H2Body, fd: i32): BodySource {
  BodySource { next: (): Option[u8[]] => __h2_body_next(body, fd), fault: body.fault, send: (bytes: u8[]): i32 => 0 - 1 }
}

function __h2_body_next(body: __H2Body, fd: i32): Option[u8[]] {
  while true {
    let d: u8[] = body.data.get();
    if d.len() > 0 {
      let empty: u8[] = [];
      body.data.set(empty);
      body.consumed.set(body.consumed.get() + d.len());
      return Some(d);
    }
    if body.ended.get() != 0 {
      return None;
    }
    let set: i32[] = [fd, 1];
    let woke: async.Wake = async.wait_any(set, None);
  }
}

function __h2_arrived(own c: __Conns, fd: i32, sid: frame.StreamId, bytes: u8[]): own __Conns {
  let Some(pi) = __pull_at(c, fd, sid) else {
    return c;
  };
  let body: __H2Body = c.pulls[pi].body;
  body.data.set(body.data.get().concat(bytes));
  c
}

function __h2_body_ended(own c: __Conns, fd: i32, sid: frame.StreamId): own __Conns {
  let Some(pi) = __pull_at(c, fd, sid) else {
    return c;
  };
  c.pulls[pi].body.ended.set(1);
  __pull_tidied(c, pi)
}

function __pull_tidied(own c: __Conns, pi: i32): own __Conns {
  let body = c.pulls[pi].body;
  if body.ended.get() != 0 && body.done.get() {
    return __Conns { ...c, pulls: __pull_removed(c.pulls, pi) };
  }
  c
}

function __h2_responded(own a: __H2Answered, at: i32, sid: frame.StreamId): own __H2Answered {
  let Some(pi) = __pull_at(a.conns, a.conns.fds[at], sid) else {
    return a;
  };
  a.conns.pulls[pi].body.done.set(true);
  __H2Answered { ...a, conns: __pull_tidied(a.conns, pi) }
}
```

### `42 function __h2_stream_reset(c: __Conns, fd: i32, sid: frame.StreamId): __Conns`

```fern
<<42 function __h2_stream_reset(c: __Conns, fd: i32, sid: frame.StreamId): __Conns>>=
function __h2_stream_reset(own c: __Conns, fd: i32, sid: frame.StreamId): own __Conns {
  if let Some(pi) = __pull_at(c, fd, sid) {
    let body = c.pulls[pi].body;
    body.ended.set(2);
    body.fault.set(Some(StreamCutShort));
    c = __Conns { ...c, pulls: __pull_removed(c.pulls, pi) };
  }
  if let Some(pr) = __producer_at(c, fd, sid) {
    c = __Conns { ...c, producers: __producer_removed(c.producers, pr) };
  }
  c
}

function __h2_streamed[D: async.Driver](drv: D, lent: __Lent, own a: __H2Answered, at: i32, sid: frame.StreamId, req: HttpRequest, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop): own __H2Answered {
  let empty: u8[] = [];
  let no_fault: Option[StreamFault] = None;
  let body = __H2Body { data: cell_new(empty), ended: cell_new(0), consumed: cell_new(0), fault: cell_new(no_fault), done: cell_new(false) };
  let fd = a.conns.fds[at];
  let streamed = HttpRequest { ...req, body: stream.from_source(__h2_body_source(body, fd)) };
  __h2_request(drv, lent, __H2Answered { ...a, conns: __Conns { ...a.conns, pulls: a.conns.pulls.append(__H2Pull { fd: fd, stream: sid, body: body }) } }, at, sid, streamed, handler, opts, stop)
}

function __joined(a: u8[], b: u8[]): u8[] {
  if a.len() == 0 {
    return b;
  }
  if b.len() == 0 {
    return a;
  }
  a.concat(b)
}

function __h2_respond[D: async.Driver](drv: D, own a: __H2Answered, at: i32, sid: frame.StreamId, resp: HttpResponse): own __H2Answered {
  resp = __with_alt_svc(a.conns, resp);
  let conn = a.conn;
  conn = conn.with_date(a.conns.date);
  let answer = __file_chunks(resp);
  match answer.body {
    BodyChunks(producer) => {
      let step = conn.respond_head(sid, answer);
      if !step.conn.producing(sid) {
        return __h2_responded(__H2Answered { ...a, conn: step.conn, out: __joined(a.out, step.output) }, at, sid);
      }
      let pr = __H2Producer { fd: a.conns.fds[at], stream: sid, producer: producer, index: 0, trailers: answer.trailers, running: false };
      return __h2_produce(drv, __H2Answered { ...a, conn: step.conn, conns: __Conns { ...a.conns, producers: a.conns.producers.append(pr) }, out: __joined(a.out, step.output) }, at, sid);
    },
    _ => {
      let step = conn.respond(sid, answer);
      return __h2_responded(__H2Answered { ...a, conn: step.conn, out: __joined(a.out, step.output) }, at, sid);
    }
  }
}

function __h2_produce[D: async.Driver](drv: D, own a: __H2Answered, at: i32, sid: frame.StreamId): own __H2Answered {
  while true {
    let fd = a.conns.fds[at];
    let Some(pi) = __producer_at(a.conns, fd, sid) else {
      return a;
    };
    let p = a.conns.producers[pi];
    if p.running || a.conn.pending(sid) >= __h2_pending_max() {
      return a;
    }
    let next = p.producer.next;
    let i = p.index;
    let t = async.task_new((): Option[u8[]] => next(i));
    match async.task_start(t) {
      Done(chunk) => {
        let stepped = __h2_chunk(a, at, pi, chunk);
        a = stepped.0;
        if stepped.1 {
          return a;
        }
      },
      Suspended(w) => {
        let running = __H2Producer { ...p, running: true };
        let none: i32[] = [];
        let fl = __flight_watch(drv, __Flight { job: Producer(t), wait: w, fd: fd, set: none, due: NEVER, method: "", version: "", kept: false, behind: Idle, body: None, idle: NEVER, ends: NEVER, carrier: OnH2(sid), since: NOT_BEGUN, grpc: false });
        return __H2Answered { conn: a.conn, conns: __Conns { ...a.conns, producers: a.conns.producers.with(pi, running) }, fls: __flights_add(a.fls, fl), out: a.out };
      }
    }
  }
}

function __h2_chunk(own a: __H2Answered, at: i32, pi: i32, chunk: Option[u8[]]): own (__H2Answered, bool) {
  let p = a.conns.producers[pi];
  match chunk {
    Some(bytes) => {
      let step = a.conn.write(p.stream, bytes);
      let advanced = __H2Producer { ...p, index: p.index + 1, running: false };
      return (__H2Answered { ...a, conn: step.conn, conns: __Conns { ...a.conns, producers: a.conns.producers.with(pi, advanced) }, out: a.out.concat(step.output) }, false);
    },
    None => {
      let step = a.conn.end(p.stream, p.trailers.concat(p.producer.trailers()));
      return (__h2_responded(__H2Answered { ...a, conn: step.conn, conns: __Conns { ...a.conns, producers: __producer_removed(a.conns.producers, pi) }, out: a.out.concat(step.output) }, at, p.stream), true);
    }
  }
}

function __h2_producer_failed(own a: __H2Answered, at: i32, pi: i32): own __H2Answered {
  let p: __H2Producer = a.conns.producers[pi];
  let step: h2.Step = a.conn.reset(p.stream, frame.Cancel);
  __h2_responded(__H2Answered { ...a, conn: step.conn, conns: __Conns { ...a.conns, producers: __producer_removed(a.conns.producers, pi) }, out: a.out.concat(step.output) }, at, p.stream)
}
```

### `43 function __h2_producer_wake[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fl: __Flight, t: ...`

```fern
<<43 function __h2_producer_wake[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fl: __Flight, t: ...>>=
function __h2_producer_wake[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fl: __Flight, stream: frame.StreamId, t: async.Task[Option[u8[]]], wake: async.Wake, opts: Config): (__Conns, __Flights) {
  let Some(at) = __conns_index(c, fl.fd) else {
    async.task_cancel(t);
    return (c, fls);
  };
  let Some(pi) = __producer_at(c, fl.fd, stream) else {
    async.task_cancel(t);
    return (c, fls);
  };
  match c.framing[at] {
    Http2(conn) => {
      match async.task_resume(t, wake) {
        Done(chunk) => {
          let stepped = __h2_chunk(__H2Answered { conn: conn, conns: c, fls: fls, out: [] }, at, pi, chunk);
          let a = stepped.0;
          if !stepped.1 {
            a = __h2_produce(drv, a, at, stream);
          }
          return __h2_settled(drv, a, at, opts);
        },
        Suspended(w) => {
          return (c, __flights_add(fls, __flight_watch(drv, __Flight { ...fl, wait: w })));
        }
      }
    },
    _ => {}
  }
  async.task_cancel(t);
  (c, fls)
}

function __h2_consumed(own a: __H2Answered, at: i32): own __H2Answered {
  let fd: i32 = a.conns.fds[at];
  for p in a.conns.pulls {
    if p.fd == fd {
      let n: i32 = p.body.consumed.get();
      if n > 0 {
        p.body.consumed.set(0);
        let step: h2.Step = a.conn.consumed(p.stream, n);
        a = __H2Answered { ...a, conn: step.conn, out: a.out.concat(step.output) };
      }
    }
  }
  a
}

function __h2_more[D: async.Driver](drv: D, own a: __H2Answered, at: i32): own __H2Answered {
  if a.conns.producers.len() == 0 {
    return a;
  }
  let fd = a.conns.fds[at];
  let streams: frame.StreamId[] = [];
  for p in a.conns.producers {
    if p.fd == fd && !p.running {
      streams = streams.append(p.stream);
    }
  }
  for sid in streams {
    a = __h2_produce(drv, a, at, sid);
  }
  a
}

function __h2_answered[D: async.Driver](drv: D, lent: __Lent, own a: __H2Answered, events: h2.Event[], at: i32, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop): own __H2Answered {
  let fd = a.conns.fds[at];
  for e in events {
    match e {
      h2.Request(sid, req) => {
        a = __h2_request(drv, lent, a, at, sid, req, handler, opts, stop);
      },
      h2.Streamed(sid, req) => {
        a = __h2_streamed(drv, lent, a, at, sid, req, handler, opts, stop);
      },
      h2.StreamData(sid, bytes) => {
        a = __H2Answered { ...a, conns: __h2_arrived(a.conns, fd, sid, bytes) };
      },
      h2.StreamEnd(sid, trailers) => {
        a = __H2Answered { ...a, conns: __h2_body_ended(a.conns, fd, sid) };
      },
      h2.Reset(sid, code) => {
        a = __H2Answered { ...a, conns: __h2_stream_reset(a.conns, fd, sid) };
      },
      _ => {}
    }
  }
  a
}

function __h2_request[D: async.Driver](drv: D, lent: __Lent, own a: __H2Answered, at: i32, stream: frame.StreamId, req: HttpRequest, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop): own __H2Answered {
  let conns = a.conns;
  conns = __serve_started(conns, at);
  match __serve_start(handler, lent.host, req, "HTTP/2", true, Idle, opts, stop) {
    HandlerDone(resp) => {
      conns = __serve_count(conns, at, req.method, resp.status);
      return __h2_respond(drv, __H2Answered { ...a, conns: conns }, at, stream, resp);
    },
    HandlerParked(fl) => {
      let parked = __flight_watch(drv, __Flight { ...fl, fd: conns.fds[at], carrier: OnH2(stream), since: conns.rate_since[at] });
      return __H2Answered { conn: a.conn, conns: conns, fls: __flights_add(a.fls, parked), out: a.out };
    }
  }
}

function __h2_answer[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, at: i32, fl: __Flight, stream: frame.StreamId, resp: HttpResponse, opts: Config): (__Conns, __Flights) {
  match c.framing[at] {
    Http2(conn) => {
      c = __serve_count_from(c, fl.method, resp.status, fl.since);
      return __h2_settled(drv, __h2_respond(drv, __H2Answered { conn: conn, conns: c, fls: fls, out: [] }, at, stream, resp), at, opts);
    },
    _ => {
      return (c, fls);
    }
  }
}

function __serve_eof[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config, clk: __Clock): own __Conns {
  if __in_flight(c, at) {
    return __Conns { ...c, keep: c.keep.with(at, false) };
  }
  if __holds_request(__bytes_from(c.bufs[at], c.offs[at])) {
    return __serve_refuse(drv, c, at, 400, opts, clk);
  }
  __serve_close(drv, c, at)
}
```

### `44 function __holds_request(buf: u8[]): bool`

```fern
<<44 function __holds_request(buf: u8[]): bool>>=
function __holds_request(buf: u8[]): bool {
  for b in buf {
    if b != 13 as u8 && b != 10 as u8 {
      return true;
    }
  }
  false
}

// The first bool is that the connection has something to serve. The second is
// that the client sent its last byte.
function __serve_event[D: async.Driver](drv: D, own c: __Conns, at: i32, scratch: u8[], opts: Config, clk: __Clock): (__Conns, bool, bool) {
  if __in_flight(c, at) {
    let fd = c.fds[at];
    let drained = __serve_drain(drv, c, at, opts, clk);
    if !__h2_framed(drained.0, fd) {
      return (drained.0, drained.1, false);
    }
    c = drained.0;
  }
  let had = c.bufs[at].len();
  let backlog = c.backlog[at];
  let read = __serve_read(drv, c, at, scratch, opts);
  if !read.1 && !backlog && read.0.bufs[at].len() == had {
    return (read.0, false, false);
  }
  (read.0, true, read.1)
}

function __serve_finish[D: async.Driver](drv: D, own c: __Conns, fd: i32, eof: bool, opts: Config, clk: __Clock): own __Conns {
  let Some(at) = __conns_index(c, fd) else {
    return c;
  };
  c = __serve_compact(c, at);
  if !eof || c.backlog[at] {
    return c;
  }
  __serve_eof(drv, c, at, opts, clk)
}

function __with_backlog(c: __Conns, own events: i32[]): i32[] {
  let n: i32 = async.ready_pairs(events);
  let reported: i32 = n * 2;
  for fd in c.queued {
    if !__reported(events, reported, fd) {
      if n * 2 + 1 < events.len() {
        events = events.with(n * 2, fd).with(n * 2 + 1, 0);
      } else {
        events = events.append(fd).append(0);
      }
      n = n + 1;
    }
  }
  async.end_pairs(events, n)
}

function __reported(events: i32[], n: i32, fd: i32): bool {
  let k: i32 = 0;
  while k + 1 < n {
    if events[k] == fd {
      return true;
    }
    k = k + 2;
  }
  false
}
```

### `45 enum __Sent`

```fern
<<45 enum __Sent>>=
enum __Sent { Whole, Partial, Failed }
```

### `46 function __serve_send[D: async.Driver](drv: D, c: __Conns, at: i32, payload: u8[], opts: Config): (__Conns,...`

```fern
<<46 function __serve_send[D: async.Driver](drv: D, c: __Conns, at: i32, payload: u8[], opts: Config): (__Conns,...>>=
function __serve_send[D: async.Driver](drv: D, own c: __Conns, at: i32, payload: u8[], opts: Config): own (__Conns, __Sent) {
  match c.tls[at] {
    Secured(sess) => {
      c = __Conns { ...c, tls: c.tls.with(at, Plain) };
      match sess.write(payload) {
        Ok(step) => {
          c = __Conns { ...c, tls: c.tls.with(at, Secured(step.session)) };
          return __serve_send_raw(drv, c, at, step.output, opts);
        },
        Err(_) => {
          return (c, Failed);
        }
      }
    },
    Lent => {
      match __lent_sealed(c, at, payload) {
        Some(sealed) => {
          return __serve_send_raw(drv, c, at, sealed, opts);
        },
        None => {
          return (c, Failed);
        }
      }
    },
    _ => {}
  }
  __serve_send_raw(drv, c, at, payload, opts)
}

function __lent_closed(c: __Conns, at: i32): () {
  match c.framing[at] {
    Pulling(body) => {
      match body.tls.get() {
        Some(sess) => {
          body.tls.set(None);
          if let Ok(step) = sess.close() {
            tcp_send_bytes(c.socks[at], step.output);
          }
        },
        None => {}
      }
    },
    _ => {}
  }
}

function __lent_sealed(c: __Conns, at: i32, payload: u8[]): Option[u8[]] {
  match c.framing[at] {
    Pulling(body) => {
      match body.tls.get() {
        Some(sess) => {
          match sess.write(payload) {
            Ok(step) => {
              body.tls.set(Some(step.session));
              return Some(step.output);
            },
            Err(_) => {
              return None;
            }
          }
        },
        None => {
          return Some(payload);
        }
      }
    },
    _ => {
      return Some(payload);
    }
  }
}

function __serve_send_raw[D: async.Driver](drv: D, own c: __Conns, at: i32, payload: u8[], opts: Config): own (__Conns, __Sent) {
  match net.write_rest(c.socks[at], payload) {
    Ok(rest) => {
      if rest.len() == 0 {
        return (c, Whole);
      }
      return (__serve_pend(drv, c, at, rest, opts), Partial);
    },
    Err(_) => {
      return (c, Failed);
    }
  }
}

// The out buffer keeps OUT_HEAD bytes ahead of what is written to it, so a TLS response is sealed as a record in
// the buffer it is taken in: the header goes there, and the content type and the tag go in OUT_TAIL bytes pushed
// behind it.
const OUT_HEAD: string = "\x00\x00\x00\x00\x00";

const OUT_TAIL: string = "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00";

function __out_new(): builder.Builder {
  let b: builder.Builder = builder.new(4096);
  b.push(OUT_HEAD);
  b
}

function __out_reset(b: builder.Builder): () {
  b.clear();
  b.push(OUT_HEAD);
}

function __serve_send_out[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config): own (__Conns, __Sent) {
  match c.tls[at] {
    Secured(sess) => {
      c.out.push(OUT_TAIL);
      let framed = c.out.take_bytes();
      c.out.push(OUT_HEAD);
      c = __Conns { ...c, tls: c.tls.with(at, Plain) };
      match sess.write_framed(framed) {
        Ok(step) => {
          c = __Conns { ...c, tls: c.tls.with(at, Secured(step.session)) };
          return __serve_send_raw(drv, c, at, step.output, opts);
        },
        Err(_) => {
          return (c, Failed);
        }
      }
    },
    _ => {}
  }
  let n = tcp_send_buf(c.socks[at], c.out.raw(), OUT_HEAD.len());
  if n >= c.out.len() - OUT_HEAD.len() {
    __out_reset(c.out);
    return (c, Whole);
  }
  if n < 0 && n != 0 - __eagain() {
    __out_reset(c.out);
    return (c, Failed);
  }
  let sent = OUT_HEAD.len();
  if n > 0 {
    sent += n;
  }
  let rest = __bytes_from(c.out.take_bytes(), sent);
  c.out.push(OUT_HEAD);
  (__serve_pend(drv, c, at, rest, opts), Partial)
}

// Changes the interest in a connection that the driver watches. When that
// fails, the deadline of the connection closes it.
function __rewatch[D: async.Driver](drv: D, c: __Conns, at: i32, interest: reactor.Interest): () {
  let _ = drv.watch(c.fds[at], interest);
}

function __pending_interest(c: __Conns, at: i32): reactor.Interest {
  match c.framing[at] {
    Http2(conn) => {
      return __read_interest(c, c.tls[at]).with(reactor.WRITE);
    },
    _ => {
      return reactor.WRITE;
    }
  }
}

function __read_interest(c: __Conns, tls: __Tls): reactor.Interest {
  if let Plain = tls {
    return __read_ahead();
  }
  c.tls_reads
}

function __tls_reads(opts: Config): reactor.Interest {
  if __ktls_asked(opts) {
    return reactor.READ;
  }
  __read_ahead()
}

function __read_ahead(): reactor.Interest {
  reactor.READ.with(reactor.AHEAD)
}
```

### `47 function __serve_pend[D: async.Driver](drv: D, c: __Conns, at: i32, rest: u8[], opts: Config): __Conns`

```fern
<<47 function __serve_pend[D: async.Driver](drv: D, c: __Conns, at: i32, rest: u8[], opts: Config): __Conns>>=
function __serve_pend[D: async.Driver](drv: D, own c: __Conns, at: i32, rest: u8[], opts: Config): own __Conns {
  __rewatch(drv, c, at, __pending_interest(c, at));
  let first = c.pending[at].len() == 0;
  __drain_deadline(__Conns { ...c, pending: c.pending.with(at, rest) }, at, opts, first)
}

function __serve_produce[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config): (__Conns, __Sent) {
  if !__in_flight(c, at) {
    return (c, Whole);
  }
  if __tail_parked(c, at) {
    return (c, Partial);
  }
  let zc = __zc_tail_send(drv, c, at, opts);
  if zc.2 {
    return (zc.0, zc.1);
  }
  let moved = __file_tail_send(drv, zc.0, at, opts);
  c = moved.0;
  if moved.2 {
    return (c, moved.1);
  }
  let produced = __tail_piece(drv, c, at);
  c = produced.0;
  if !produced.2 {
    return (c, Failed);
  }
  if __tail_parked(c, at) {
    return (c, Partial);
  }
  let sent = __serve_send(drv, c, at, produced.1, opts);
  c = sent.0;
  match sent.1 {
    Whole => {},
    _ => {
      return (c, sent.1);
    }
  }
  if !__in_flight(c, at) {
    return (c, Whole);
  }
  __rewatch(drv, c, at, __pending_interest(c, at));
  (c, Partial)
}

function __serve_tail_wire(c: __Conns, at: i32, method: string, version: string, resp: HttpResponse, keep_alive: bool, clk: __Clock): __Tail {
  match __zc_wire(c, at, method, version, resp, keep_alive, clk) {
    Some(t) => {
      return t;
    },
    None => {}
  }
  __serve_wire(c.out, method, version, resp, keep_alive, clk)
}

function __zc_wire(c: __Conns, at: i32, method: string, version: string, resp: HttpResponse, keep_alive: bool, clk: __Clock): own Option[__Tail] {
  if c.zc_bytes <= 0 || method == "HEAD" || http.bodiless(resp.status) || !__zc_conn(c, at) {
    return None;
  }
  if let BodyBytes(body) = resp.body {
    if body.len() < c.zc_bytes || !http.fields_ok(resp.headers) || !http.fields_ok(resp.trailers) {
      return None;
    }
    let date = clk.line;
    if resp.headers.has("date") {
      date = "";
    }
    http.serialize_response_head_sized_into(c.out, version, resp, keep_alive, date, body.len());
    return Some(ZcTail(body, 0, -1));
  }
  None
}

function __zc_conn(c: __Conns, at: i32): bool {
  if let Plain = c.tls[at] {
    if let Http1 = c.framing[at] {
      return true;
    }
  }
  false
}

function __zc_tail_send[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config): (__Conns, __Sent, bool) {
  if let ZcTail(body, from, slot) = c.tails[at] {
    let (landed, off, copy) = __zc_landed(drv, c, at, from, slot);
    if off == -115 {
      return (landed, Partial, true);
    }
    if off >= body.len() {
      return (__Conns { ...landed, tails: landed.tails.with(at, NoTail) }, Whole, true);
    }
    if copy {
      return __zc_copy(drv, landed, at, body, off, opts);
    }
    return __zc_write(drv, landed, at, body, off, opts);
  }
  (c, Whole, false)
}

function __zc_landed[D: async.Driver](drv: D, own c: __Conns, at: i32, from: i32, slot: i32): (__Conns, i32, bool) {
  if slot < 0 {
    return (c, from, false);
  }
  let r: i32 = drv.zc_result(slot);
  if r == 0 - 115 {
    return (c, r, false);
  }
  c = __zc_settled(c, slot);
  if r == 0 - 95 || r == 0 - 22 {
    return (__Conns { ...c, zc_bytes: 0 }, from, true);
  }
  if r < 0 {
    return (c, from, true);
  }
  (c, from + r, false)
}

function __zc_write[D: async.Driver](drv: D, own c: __Conns, at: i32, body: u8[], off: i32, opts: Config): (__Conns, __Sent, bool) {
  if c.zc_bytes > 0 {
    let s = drv.send_zc(c.socks[at], body, off);
    if s >= 0 {
      __rewatch(drv, c, at, reactor.AHEAD);
      c = __drain_deadline(c, at, opts, true);
      return (__Conns { ...c, tails: c.tails.with(at, ZcTail(body, off, s)), zc_held: c.zc_held.append(body), zc_slots: c.zc_slots.append(s), zc_free: c.zc_free.append(false) }, Partial, true);
    }
    if s == -95 {
      c = __Conns { ...c, zc_bytes: 0 };
    }
  }
  __zc_copy(drv, c, at, body, off, opts)
}
```

### `48 function __zc_copy[D: async.Driver](drv: D, c: __Conns, at: i32, body: u8[], off: i32, opts: Config): (__Co...`

```fern
<<48 function __zc_copy[D: async.Driver](drv: D, c: __Conns, at: i32, body: u8[], off: i32, opts: Config): (__Co...>>=
function __zc_copy[D: async.Driver](drv: D, own c: __Conns, at: i32, body: u8[], off: i32, opts: Config): (__Conns, __Sent, bool) {
  let sent = __serve_send(drv, __Conns { ...c, tails: c.tails.with(at, NoTail) }, at, __bytes_from(body, off), opts);
  (sent.0, sent.1, true)
}

function __zc_settled(own c: __Conns, slot: i32): own __Conns {
  let i = 0;
  while i < c.zc_slots.len() {
    if c.zc_slots[i] == slot && !c.zc_free[i] {
      return __Conns { ...c, zc_free: c.zc_free.with(i, true) };
    }
    i += 1;
  }
  c
}

function __zc_reclaim[D: async.Driver](drv: D, own c: __Conns): __Conns {
  if c.zc_held.len() == 0 {
    return c;
  }
  let held: u8[][] = [];
  let slots: i32[] = [];
  let free: bool[] = [];
  let i: i32 = 0;
  while i < c.zc_held.len() {
    if c.zc_free[i] && drv.zc_notified(c.zc_slots[i]) {
      drv.zc_release(c.zc_slots[i]);
    } else {
      held = held.append(c.zc_held[i]);
      slots = slots.append(c.zc_slots[i]);
      free = free.append(c.zc_free[i]);
    }
    i = i + 1;
  }
  __Conns { ...c, zc_held: held, zc_slots: slots, zc_free: free }
}

function __tail_parked(c: __Conns, at: i32): bool {
  match c.tails[at] {
    ParkedTail(_, _, _) => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __file_tail_send[D: async.Driver](drv: D, own c: __Conns, at: i32, opts: Config): (__Conns, __Sent, bool) {
  match c.tls[at] {
    Secured(sess) => {
      return (c, Whole, false);
    },
    _ => {}
  }
  match c.tails[at] {
    FileTail(r, left, after) => {
      let want = 65536;
      if left < want as i64 {
        want = left as i32;
      }
      let n = tcp_sendfile(c.socks[at], r.fd, want);
      if n == 0 - __enotsup() {
        return (c, Whole, false);
      }
      if n == 0 - __eagain() {
        __rewatch(drv, c, at, __pending_interest(c, at));
        return (__drain_deadline(c, at, opts, true), Partial, true);
      }
      if n <= 0 {
        return (__tail_drop(c, at), Failed, true);
      }
      let rest = left - n as i64;
      if rest <= 0 as i64 {
        return __tail_range_done(drv, c, at);
      }
      __rewatch(drv, c, at, __pending_interest(c, at));
      return (__Conns { ...c, tails: c.tails.with(at, FileTail(r, rest, after)) }, Partial, true);
    },
    _ => {
      return (c, Whole, false);
    }
  }
}

// Takes the tail out of its slot when its file range is sent, and starts
// what follows the range.
function __tail_range_done[D: async.Driver](drv: D, own c: __Conns, at: i32): (__Conns, __Sent, bool) {
  let (held, tails) = c.tails.swap_at(at, NoTail);
  let d = __Conns { ...c, tails: tails };
  match held {
    FileTail(r, _, after) => {
      return __sent_range(drv, d, at, __after_range(r, after));
    },
    _ => {}
  }
  return (d, Whole, false);
}

function __sent_range[D: async.Driver](drv: D, c: __Conns, at: i32, next: Option[__Tail]): (__Conns, __Sent, bool) {
  match next {
    Some(t) => {
      let moved: __Conns = __Conns { ...c, tails: c.tails.with(at, t) };
      match t {
        NoTail => {
          return (moved, Whole, true);
        },
        _ => {
          __rewatch(drv, c, at, __pending_interest(c, at));
          return (moved, Partial, true);
        }
      }
    },
    None => {
      return (__Conns { ...c, tails: c.tails.with(at, NoTail) }, Failed, true);
    }
  }
}

function __drain_deadline(own c: __Conns, at: i32, opts: Config, first: bool): own __Conns {
  let now = monotonic_ns();
  let since = c.send_since[at].at().unwrap_or(now);
  let base = c.send_base[at];
  let queued = tcp_socket_ctl(c.socks[at], 6, 0);
  if queued < 0 {
    queued = 0;
  }
  let outstanding = c.pending[at].len() + queued + __tail_left(c, at);
  if first {
    since = now;
    base = outstanding;
  }
  let deadline = __due_in(now, opts.recv_deadline);
  if opts.response_min_data_rate > 0 {
    deadline = __Due { ns: since + opts.response_data_rate_grace.as_nanos() + (base - outstanding) as i64 * (1000000000 as i64) / (opts.response_min_data_rate as i64) };
  }
  __Conns { ...c, deadlines: c.deadlines.with(at, deadline), due: __sooner(c.due, deadline), send_since: c.send_since.with(at, __Began { ns: since }), send_base: c.send_base.with(at, base) }
}
```

### `49 const LISTENER_INTEREST: i32`

```fern
<<49 const LISTENER_INTEREST: i32>>=
const LISTENER_INTEREST: reactor.Interest = reactor.Interest { bits: 5 };
```

### `50 function __stop_begin(stop: __Stop, sig: signal.Signal): __Stop`

```fern
<<50 function __stop_begin(stop: __Stop, sig: signal.Signal): __Stop>>=
function __stop_begin(stop: __Stop, sig: signal.Signal): __Stop {
  if __serve_stopping(stop) {
    return stop;
  }
  __Stop { ...stop, at: Some(monotonic_ns()), sig: Some(sig) }
}

// A signal that the driver cannot watch keeps its default action, which ends
// the process.
function __watch_stops(drv: async.RealDriver): () {
  let _ = drv.watch_signal(signal.SIGTERM);
  let _ = drv.watch_signal(signal.SIGINT);
}

function __serve_stop_sources(drv: async.RealDriver, opts: Config): __Stop {
  __watch_stops(drv);
  if opts.stop_with_parent {
    if let Err(e) = drv.watch_parent() {
      if errno.of(e) == errno.ESRCH {
        return __stop_begin(__stop_none(), signal.SIGTERM);
      }
    }
  }
  __stop_none()
}

// The signal that stops the server, when the ready number `fd` is one.
function __stop_signal(fd: i32): Option[signal.Signal] {
  let sig = signal.of(-fd);
  if sig == Some(signal.SIGTERM) || sig == Some(signal.SIGINT) { sig } else { None }
}

function __serve_pass_end[D: async.Driver](drv: D, listener: Socket, own c: __Conns, opts: Config, stop: __Stop, accepting: bool, parked: i32): (__Conns, __Stop, bool, bool) {
  let now = monotonic_ns();
  c = __serve_expire(drv, c, opts, now);
  if !__serve_stopping(stop) {
    accepting = __serve_gate(drv, listener, c, opts, accepting, parked);
  }
  __serve_stop_step(drv, listener, c, opts, stop, accepting, now, parked)
}
```

### `51 struct __Stop`

```fern
<<51 struct __Stop>>=
// at is when the stop began. None while the server runs.
struct __Stop { at: Option[i64], sig: Option[signal.Signal], closed: bool, aborted: bool }
```

### `52 function __stop_none(): __Stop`

```fern
<<52 function __stop_none(): __Stop>>=
function __stop_none(): __Stop {
  __Stop { at: None, sig: None, closed: false, aborted: false }
}

function __serve_stopping(stop: __Stop): bool {
  stop.at.is_some()
}

// When `span` has passed since the stop began.
function __stop_due(stop: __Stop, span: time.Duration): __Due {
  let Some(at) = stop.at else {
    return NEVER;
  };
  __due_in(at, span)
}

function __serve_stop_step[D: async.Driver](drv: D, listener: Socket, own c: __Conns, opts: Config, stop: __Stop, accepting: bool, now: i64, parked: i32): (__Conns, __Stop, bool, bool) {
  if !__serve_stopping(stop) {
    return (c, stop, accepting, false);
  }
  if !stop.closed {
    if !__stop_due(stop, opts.shutdown_grace).passed(now) {
      return (c, stop, accepting, false);
    }
    if accepting {
      drv.unwatch(listener.fd);
    }
    __shut(listener);
    stop = __Stop { ...stop, closed: true };
    accepting = false;
  }
  let past_drain = __stop_due(stop, opts.drain_deadline).passed(now);
  let swept = __stop_sweep(drv, c, stop, past_drain);
  (swept.0, swept.1, accepting, __stop_done(swept.0, parked, past_drain))
}

function __stop_done(c: __Conns, parked: i32, past_drain: bool): bool {
  c.open == 0 && (parked == 0 || past_drain)
}

function __stop_sweep[D: async.Driver](drv: D, own c: __Conns, stop: __Stop, past_drain: bool): (__Conns, __Stop) {
  let i = 0;
  while i < c.fds.len() {
    if c.fds[i] >= 0 {
      let idle = c.bufs[i].len() == 0 && !__in_flight(c, i) && !c.backlog[i];
      if idle || past_drain {
        if !idle {
          stop = __Stop { ...stop, aborted: true };
        }
        c = __serve_close(drv, c, i);
      }
    }
    i += 1;
  }
  (c, stop)
}

function __stop_code(stop: __Stop): i32 {
  if stop.aborted {
    return 1;
  }
  0
}

function __stop_reason(stop: __Stop): string {
  if stop.aborted {
    return "drain-deadline";
  }
  if stop.sig == Some(signal.SIGINT) {
    return "sigint";
  }
  "sigterm"
}

function __serve_not_ready(req: HttpRequest, opts: Config, stop: __Stop): bool {
  __serve_stopping(stop) && opts.readiness_path.len() > 0 && req.path == opts.readiness_path
}

function __serve_gate[D: async.Driver](drv: D, listener: Socket, c: __Conns, opts: Config, accepting: bool, parked: i32): bool {
  let cap: i32 = opts.max_connections;
  if cap < 1 {
    cap = 1;
  }
  let full: bool = c.open >= cap || parked >= opts.max_in_flight;
  if accepting && full {
    drv.unwatch(listener.fd);
    return false;
  }
  if !accepting && !full {
    return drv.watch(listener.fd, LISTENER_INTEREST).is_ok();
  }
  accepting
}

function __serve_expire[D: async.Driver](drv: D, own c: __Conns, opts: Config, now: i64): own __Conns {
  if !c.due.passed(now) {
    return c;
  }
  let due = NEVER;
  let i = 0;
  while i < c.fds.len() {
    if c.fds[i] >= 0 && !c.backlog[i] {
      if c.deadlines[i].passed(now) && __in_flight(c, i) {
        c = __drain_deadline(c, i, opts, false);
      }
      if c.deadlines[i].passed(now) {
        c = __serve_close(drv, c, i);
      } else {
        due = __sooner(due, c.deadlines[i]);
      }
    }
    i += 1;
  }
  __Conns { ...c, due: due }
}
```

### `53 struct __Body`

```fern
<<53 struct __Body>>=
// Where the read of a request body is.
@derive(cmp.Eq)
enum __BodyState { BodyOpen, BodyRead, BodyFaulted }

struct __Body { state: Cell[__BodyState], rest: Cell[u8[]], tls: Cell[Option[server.Session]] }

// Where a body ends: after this many more bytes, at the last chunk, or when
// the peer closes the connection.
@derive(cmp.Eq)
enum __BodyEnd { EndsAfter(i32), EndsChunked, EndsAtClose }

function __declared_end(framing: http.BodyFraming): __BodyEnd {
  match framing {
    http.Length(n) => EndsAfter(n),
    http.Chunked => EndsChunked,
  }
}

struct __Pull { fd: i32, sock: Socket, ends: Cell[__BodyEnd], part: Cell[http.ChunkPart], dheld: Cell[u8[]], dleft: Cell[i32], dbudget: Cell[i32], droom: Cell[i32], pending: Cell[u8[]], since: Cell[Option[i64]], got: Cell[i32], continue_owed: Cell[bool], opts: Config, body: __Body, fault: Cell[Option[StreamFault]] }
```

### `54 function __body_source(sock: Socket, head: http.HttpHead, ends: __BodyEnd, initial: u8[], opts: Config, body: __Body): BodySource`

```fern
<<54 function __body_source(sock: Socket, head: http.HttpHead, ends: __BodyEnd, initial: u8[], opts: Config, body: __Body): BodySource>>=
function __body_source(sock: Socket, head: http.HttpHead, ends: __BodyEnd, initial: u8[], opts: Config, body: __Body): BodySource {
  let no_fault: Option[StreamFault] = None;
  let fault = cell_new(no_fault);
  let owed = head.expects_continue && initial.len() == 0;
  let empty: u8[] = [];
  let p = __Pull { fd: sock.fd, sock: sock, ends: cell_new(ends), part: cell_new(http.SizeLine), dheld: cell_new(empty), dleft: cell_new(0), dbudget: cell_new(opts.limits.header_bytes), droom: cell_new(opts.limits.body), pending: cell_new(initial), since: cell_new(None), got: cell_new(0), continue_owed: cell_new(owed), opts: opts, body: body, fault: fault };
  BodySource { next: (): Option[u8[]] => __body_next(p), fault: fault, send: (bytes: u8[]): i32 => __pull_write(p, bytes) }
}

function __pull_write(p: __Pull, bytes: u8[]): i32 {
  let wire = bytes;
  match p.body.tls.get() {
    Some(sess) => {
      match sess.write(bytes) {
        Ok(step) => {
          p.body.tls.set(Some(step.session));
          wire = step.output;
        },
        Err(_) => {
          return -71;
        }
      }
    },
    None => {}
  }
  let at = 0;
  while at < wire.len() {
    let n = tcp_send_bytes(p.sock, __bytes_from(wire, at));
    if n > 0 {
      at += n;
      continue;
    }
    if n != 0 - __eagain() {
      return n;
    }
    let set = [p.fd, 2];
    match async.wait_any(set, __idle_end(p.opts).until()) {
      Woke(i) => {},
      TimedOut => {
        return -110;
      },
      Cancelled => {
        return -125;
      }
    }
  }
  bytes.len()
}

// The end of a wait for the peer of an idle connection, at least 1 ms from now.
function __idle_end(opts: Config): __Due {
  let least = time.duration_millis(1i64);
  let idle = opts.keep_alive_idle;
  __due_in(monotonic_ns(), if idle.cmp(least) < 0 { least } else { idle })
}

function __body_next(p: __Pull): Option[u8[]] {
  if p.body.state.get() != BodyOpen {
    return None;
  }
  if p.continue_owed.get() {
    p.continue_owed.set(false);
    __pull_send(p, "HTTP/1.1 100 Continue\r\n\r\n".bytes());
  }
  while p.body.state.get() == BodyOpen {
    let bytes = __body_take(p);
    if bytes.len() > 0 {
      let out = __body_decode(p, bytes);
      if out.len() > 0 {
        return Some(out);
      }
    }
  }
  None
}

function __body_take(p: __Pull): u8[] {
  let none: u8[] = [];
  let pending = p.pending.get();
  if pending.len() > 0 {
    p.pending.set(none);
    return pending;
  }
  while true {
    let due = __body_due(p);
    if due.passed(monotonic_ns()) {
      return __body_fault(p, StreamTimeout);
    }
    let set = [p.fd, 1];
    match async.wait_any(set, due.until()) {
      Woke(i) => {},
      TimedOut => {
        return __body_fault(p, StreamTimeout);
      },
      Cancelled => {
        return __body_fault(p, StreamCancelled);
      }
    }
    match __pull_chunk(p) {
      Some(bytes) => {
        return bytes;
      },
      None => {}
    }
  }
}

function __pull_chunk(p: __Pull): Option[u8[]] {
  let scratch = __alloc_u8(__body_recv_size(p));
  let n = tcp_recv_into(p.sock, scratch);
  if n > 0 {
    p.got.set(p.got.get() + n);
    let data = __pull_read(p, scratch.take(n));
    if data.len() > 0 || p.body.state.get() != BodyOpen {
      return Some(data);
    }
    return None;
  }
  if n != 0 - __eagain() {
    return Some(__body_fault(p, StreamCutShort));
  }
  None
}
```

### `55 function __pull_read(p: __Pull, raw: u8[]): u8[]`

```fern
<<55 function __pull_read(p: __Pull, raw: u8[]): u8[]>>=
function __pull_read(p: __Pull, raw: u8[]): u8[] {
  match p.body.tls.get() {
    Some(sess) => {
      match __pull_opened(p, sess, raw) {
        Some(data) => {
          return data;
        },
        None => {
          return __body_fault(p, StreamMalformed);
        }
      }
    },
    None => {
      return raw;
    }
  }
}

function __pull_opened(p: __Pull, sess: server.Session, raw: u8[]): Option[u8[]] {
  match sess.read(raw, clock.now()) {
    Ok(step) => {
      p.body.tls.set(Some(step.session));
      if step.output.len() > 0 {
        tcp_send_bytes(p.sock, step.output);
      }
      if step.closed {
        return None;
      }
      return Some(step.data);
    },
    Err(f) => {
      tcp_send_bytes(p.sock, f.alert);
      return None;
    }
  }
}

function __pull_send(p: __Pull, bytes: u8[]): () {
  match p.body.tls.get() {
    Some(sess) => {
      if let Ok(step) = sess.write(bytes) {
        p.body.tls.set(Some(step.session));
        tcp_send_bytes(p.sock, step.output);
      }
    },
    None => {
      tcp_send_bytes(p.sock, bytes);
    }
  }
}

function __body_due(p: __Pull): __Due {
  if p.ends.get() == EndsAtClose {
    return __idle_end(p.opts);
  }
  let since = p.since.get().unwrap_or(monotonic_ns());
  p.since.set(Some(since));
  let earned = since + p.opts.data_rate_grace.as_nanos();
  if p.opts.min_data_rate > 0 {
    earned += p.got.get() as i64 * 1000000000i64 / (p.opts.min_data_rate as i64);
  }
  __Due { ns: earned }
}

function __body_recv_size(p: __Pull): i32 {
  match p.ends.get() {
    EndsAfter(left) => if left < 4096 { left } else { 4096 },
    _ => 4096,
  }
}

function __body_decode(p: __Pull, bytes: u8[]): u8[] {
  match p.ends.get() {
    EndsAfter(left) => {
      return __body_decode_sized(p, bytes, left);
    },
    EndsChunked => {
      return __body_decode_chunked(p, bytes);
    },
    EndsAtClose => {
      return bytes;
    }
  }
}

function __body_decode_sized(p: __Pull, bytes: u8[], left: i32): u8[] {
  if bytes.len() < left {
    p.ends.set(EndsAfter(left - bytes.len()));
    return bytes;
  }
  p.ends.set(EndsAfter(0));
  p.body.state.set(BodyRead);
  if bytes.len() == left {
    return bytes;
  }
  p.body.rest.set(__bytes_from(bytes, left));
  bytes.take(left)
}

function __body_decode_chunked(p: __Pull, bytes: u8[]): u8[] {
  let d: http.ChunkDecoder = http.ChunkDecoder { part: p.part.get(), held: p.dheld.get(), left: p.dleft.get(), budget: p.dbudget.get(), room: p.droom.get(), fields: p.opts.limits.header_fields, trailers: HeaderMap { names: [], values: [] } };
  match d.feed(bytes) {
    http.ChunkData(next, data) => {
      p.part.set(next.part);
      p.dheld.set(next.held);
      p.dleft.set(next.left);
      p.dbudget.set(next.budget);
      p.droom.set(next.room);
      return data;
    },
    http.ChunkEnd(data, trailers, rest) => {
      p.body.rest.set(rest);
      p.body.state.set(BodyRead);
      return data;
    },
    http.ChunkRefused(status) => {
      return __body_fault(p, __chunk_fault(status));
    }
  }
}

function __chunk_fault(status: i32): StreamFault {
  if status == 413 {
    return StreamTooLarge;
  }
  if status == 431 {
    return StreamFramingTooLarge;
  }
  StreamMalformed
}

function __body_fault(p: __Pull, fault: StreamFault): u8[] {
  let none: u8[] = [];
  p.fault.set(Some(fault));
  p.body.state.set(BodyFaulted);
  none
}
```

### `56 function __body_live(fl: __Flight): bool`

```fern
<<56 function __body_live(fl: __Flight): bool>>=
function __body_live(fl: __Flight): bool {
  match fl.body {
    Some(b) => {
      return b.state.get() == BodyOpen;
    },
    None => {
      return false;
    }
  }
}

function __body_settled[D: async.Driver](drv: D, own c: __Conns, at: i32, body: __Body): __Conns {
  c = __tls_back(__Conns { ...c, framing: c.framing.with(at, Http1) }, at, body);
  let rest = body.rest.get();
  if rest.len() > 0 {
    c = __Conns { ...c, bufs: c.bufs.with(at, rest.concat(__bytes_from(c.bufs[at], c.offs[at]))), offs: c.offs.with(at, 0) };
  }
  __rewatch(drv, c, at, __read_interest(c, c.tls[at]));
  if body.state.get() != BodyRead {
    return __Conns { ...c, keep: c.keep.with(at, false) };
  }
  c
}

function __tls_back(own c: __Conns, at: i32, body: __Body): __Conns {
  match body.tls.get() {
    Some(sess) => {
      body.tls.set(None);
      return __Conns { ...c, tls: c.tls.with(at, Secured(sess)) };
    },
    None => {
      return c;
    }
  }
}

function __tls_regained(own c: __Conns, at: i32, fl: __Flight): __Conns {
  match fl.body {
    Some(b) => {
      return __tls_back(c, at, b);
    },
    None => {
      return c;
    }
  }
}

function __expecting(behind: __Behind): bool {
  match behind {
    Expecting => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __serve_unframed[D: async.Driver](drv: D, lent: __Lent, own c: __Conns, fls: __Flights, at: i32, expecting: bool, start: (http.HttpFramed, bool, __Stop, platform.Host) => __Started, opts: Config, stop: __Stop, count: i32, clk: __Clock, eof: bool): (__Conns, __Flights, bool, __Behind, http.HttpFramed) {
  if !opts.stream_bodies || eof {
    if expecting {
      c = __serve_continue(drv, c, at, opts);
    } else if !eof {
      c = __body_deadline(c, at, opts, monotonic_ns());
    }
    let last = c.last;
    return (c, fls, false, Idle, last);
  }
  let last = c.last;
  match http.parse_request_head_from(c.bufs[at], c.offs[at], opts.limits, last.request) {
    http.Complete(h) => {
      return __serve_stream(drv, lent, c, fls, at, h, __declared_end(h.framing), start, opts, stop, count, clk);
    },
    http.Incomplete => {
      return (__body_deadline(c, at, opts, monotonic_ns()), fls, false, Idle, last);
    },
    http.Malformed(status) => {
      return (__serve_refuse(drv, c, at, status, opts, clk), fls, false, Idle, last);
    }
  }
}

function __upgrade_head(f: http.HttpFramed): http.HttpHead {
  http.HttpHead { request: f.request, len: f.len, keep_alive: f.keep_alive, version: f.version, framing: http.Length(0), expects_continue: false }
}

function __serve_stream[D: async.Driver](drv: D, lent: __Lent, own c: __Conns, fls: __Flights, at: i32, h: http.HttpHead, ends: __BodyEnd, start: (http.HttpFramed, bool, __Stop, platform.Host) => __Started, opts: Config, stop: __Stop, count: i32, clk: __Clock): (__Conns, __Flights, bool, __Behind, http.HttpFramed) {
  let fd = c.fds[at];
  let buf = c.bufs[at];
  let empty: u8[] = [];
  let body = __Body { state: cell_new(BodyOpen), rest: cell_new(empty), tls: cell_new(None) };
  match c.tls[at] {
    Secured(sess) => {
      body.tls.set(Some(sess));
      c = __Conns { ...c, tls: c.tls.with(at, Lent) };
    },
    _ => {}
  }
  let src = __body_source(c.socks[at], h, ends, __bytes_from(buf, c.offs[at] + h.len), opts, body);
  let req = HttpRequest { ...h.request, body: stream.from_source(src) };
  let served = c.served[at] + 1;
  let keep = h.keep_alive && served < opts.keep_alive_requests && !__serve_stopping(stop);
  let due = __backlog_due(c, at);
  let queued = __unqueued(c.queued, c.fds[at], c.backlog[at]);
  c = __Conns { ...c, offs: c.offs.with(at, buf.len()), served: c.served.with(at, served), due: due, queued: queued, backlog: c.backlog.with(at, false), continued: c.continued.with(at, false), keep: c.keep.with(at, keep), framing: c.framing.with(at, Pulling(body)) };
  let f = http.HttpFramed { request: req, len: 0, keep_alive: keep, version: h.version, fields: "" };
  c = __serve_started(c, at);
  match start(f, keep, stop, lent.host) {
    HandlerDone(resp) => {
      if __upgrading(resp) {
        let last = c.last;
        let upgraded = __serve_respond(drv, c, at, h.request.method, h.version, resp, false, opts, count + 1, Idle, clk);
        return (upgraded.0, fls, false, Idle, last);
      }
      c = __body_settled(drv, c, at, body);
      if ends == EndsAtClose {
        c = __Conns { ...c, keep: c.keep.with(at, keep) };
      }
      let parsed = __serve_behind(http.parse_request_framed_from(c.bufs[at], c.offs[at], opts.limits, c.last), c.last);
      let kept = c.keep[at];
      let answered = __serve_respond(drv, c, at, h.request.method, h.version, resp, kept, opts, count + 1, parsed.0, clk);
      return (answered.0, fls, answered.1, parsed.0, parsed.1);
    },
    HandlerParked(fl) => {
      let last = c.last;
      let parked = __serve_park(drv, c, fls, at, __flight_watch(drv, __Flight { ...fl, body: Some(body) }), opts);
      return (parked.0, parked.1, false, Idle, last);
    }
  }
}
```

### `57 struct __Flight`

```fern
<<57 struct __Flight>>=
// What carries the answer of a request: the connection `fd` itself, a stream
// of that connection, or a stream of the QUIC connection with this serial.
enum __Carrier { Alone, OnH2(frame.StreamId), OnH3(i32, frames.StreamId) }

struct __Flight { job: __Job, wait: async.Wait, fd: i32, set: i32[], due: __Due, method: string, version: string, kept: bool, behind: __Behind, body: Option[__Body], idle: __Due, ends: __Due, carrier: __Carrier, since: __Began, grpc: bool }

// keys counts the flights that wait on a key or run on a connection. A spot
// names one such flight, and a lookup trusts it only when the count is 1.
// soonest is never later than the soonest deadline of any flight.
struct __Flights { all: __Flight[], keys: i64[], counts: i32[], spots: i32[], used: i32, soonest: __Due }

enum __Job { Handler(async.Call[HttpRequest, platform.Host, HttpResponse]), Producer(async.Task[Option[u8[]]]), Background(async.Task[i32]) }

enum __Started { HandlerDone(HttpResponse), HandlerParked(__Flight) }
```

### `58 function __started_again(s: __Started): __Started`

```fern
<<58 function __started_again(s: __Started): __Started>>=
function __started_again(s: __Started): __Started {
  match s {
    HandlerDone(resp) => {
      return HandlerDone(resp);
    },
    HandlerParked(fl) => {
      return HandlerParked(fl);
    }
  }
}

function __serve_start(handler: (HttpRequest, platform.Host) => HttpResponse, plat: platform.Host, req: HttpRequest, version: string, kept: bool, behind: __Behind, opts: Config, stop: __Stop): __Started {
  if __serve_not_ready(req, opts, stop) {
    return HandlerDone(http.text(503, ""));
  }
  let held = __request_host(plat, req, opts);
  plat = held.0;
  let ends = held.1;
  match async.call_start(handler, req, plat) {
    Returned(resp) => {
      return HandlerDone(__in_time(resp, ends, time.instant_nanos(plat.instant()), grpc.is_grpc(req)));
    },
    Parked(call, w) => {
      let none: i32[] = [];
      return HandlerParked(__Flight { job: Handler(call), wait: w, fd: 0, set: none, due: NEVER, method: req.method, version: version, kept: kept, behind: behind, body: None, idle: NEVER, ends: ends, carrier: Alone, since: NOT_BEGUN, grpc: grpc.is_grpc(req) });
    }
  }
}

function __bound_ends(bound: time.Duration, now: i64): __Due {
  if bound.as_nanos() <= 0i64 {
    return NEVER;
  }
  __due_in(now, bound)
}

function __in_time(resp: HttpResponse, ends: __Due, now: i64, is_grpc: bool): HttpResponse {
  if ends.passed(now) {
    return __late(is_grpc);
  }
  resp
}

function __late(is_grpc: bool): HttpResponse {
  if is_grpc {
    return grpc.error(grpc.DeadlineExceeded, "deadline exceeded");
  }
  http.text(503, "")
}

function __serve_step[S](handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), st: S, req: HttpRequest, plat: platform.Host, opts: Config): (S, HttpResponse) {
  let held = __request_host(plat, req, opts);
  let stepped = handler(st, req, held.0);
  (stepped.0, __in_time(stepped.1, held.1, time.instant_nanos(held.0.instant()), grpc.is_grpc(req)))
}

function __serve_started(own c: __Conns, at: i32): own __Conns {
  if c.rate_since[at].at().is_some() {
    return c;
  }
  __Conns { ...c, rate_since: c.rate_since.with(at, __Began { ns: monotonic_ns() }), rate_base: c.rate_base.with(at, c.bufs[at].len()) }
}

function __request_ends(req: HttpRequest, opts: Config, now: i64): __Due {
  let ends = __bound_ends(opts.handler_deadline, now);
  match grpc.timeout(req.headers) {
    Some(d) => __sooner(ends, __due_in(now, d)),
    None => ends,
  }
}

function __request_host(plat: platform.Host, req: HttpRequest, opts: Config): (platform.Host, __Due) {
  let ends = __request_ends(req, opts, time.instant_nanos(plat.instant()));
  if let Some(at) = ends.until() {
    plat = plat.with_deadline(at);
  }
  if opts.trace {
    let host: platform.Host = plat;
    plat = plat.with_trace(trace.continue_from(req.headers, (): i32 => host.next_i32()));
  }
  (plat, ends)
}

function __serve_park[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, at: i32, fl: __Flight, opts: Config): (__Conns, __Flights) {
  let fd = c.fds[at];
  if c.out.len() > OUT_HEAD.len() {
    let sent = __serve_send_out(drv, c, at, opts);
    c = sent.0;
    match sent.1 {
      Failed => {
        __flight_cancel(drv, fl);
        return (__serve_close(drv, c, at), fls);
      },
      _ => {}
    }
  }
  (__Conns { ...c, deadlines: c.deadlines.with(at, NEVER) }, __flights_add(fls, __Flight { ...fl, fd: fd, since: c.rate_since[at] }))
}
```

### `59 function __serve_held_event[D: async.Driver](drv: D, c: __Conns, fls: __Flights, fi: i32, fd: i32, readine...`

```fern
<<59 function __serve_held_event[D: async.Driver](drv: D, c: __Conns, fls: __Flights, fi: i32, fd: i32, readine...>>=
function __serve_held_event[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, fi: i32, fd: i32, readiness: i32, scratch: u8[], opts: Config): (__Conns, __Flights) {
  let Some(at) = __conns_index(c, fd) else {
    return (c, fls);
  };
  if (readiness & 4) != 0 {
    __flight_cancel(drv, fls.all[fi]);
    return (__serve_close(drv, c, at), __flights_remove(fls, fi));
  }
  if __body_live(fls.all[fi]) {
    drv.unwatch(fd);
    return (c, fls);
  }
  let read = __serve_read(drv, __tls_regained(c, at, fls.all[fi]), at, scratch, opts);
  c = __serve_compact(read.0, at);
  if read.1 {
    c = __serve_parked_eof(c, fd);
  }
  (__Conns { ...c, deadlines: c.deadlines.with(at, NEVER) }, fls)
}

function __serve_settle[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, fd: i32, eof: bool, opts: Config, clk: __Clock): __Conns {
  if eof && __flight_at(fls, fd).is_some() {
    return __serve_parked_eof(__serve_finish(drv, c, fd, false, opts, clk), fd);
  }
  __serve_finish(drv, c, fd, eof, opts, clk)
}

function __serve_parked_eof(own c: __Conns, fd: i32): __Conns {
  let Some(at) = __conns_index(c, fd) else {
    return c;
  };
  __Conns { ...c, keep: c.keep.with(at, false) }
}

function __flight_wake[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fi: i32, wake: async.Wake, opts: Config, clk: __Clock): (__Conns, __Flights) {
  let fl = fls.all[fi];
  __flight_unwatch(drv, fl, wake);
  fls = __flights_remove(fls, fi);
  match fl.job {
    Handler(call) => {
      return __handler_wake(drv, c, fls, fl, call, wake, opts, clk);
    },
    Producer(t) => {
      match fl.carrier {
        OnH3(serial, id) => {
          return __h3_producer_wake(drv, c, fls, fl, serial, id, t, wake);
        },
        OnH2(stream) => {
          return __h2_producer_wake(drv, c, fls, fl, stream, t, wake, opts);
        },
        Alone => {}
      }
      if __conns_index(c, fl.fd).is_none() {
        async.task_cancel(t);
        return (c, fls);
      }
      match async.task_resume(t, wake) {
        Done(chunk) => {
          return (__producer_done(drv, c, fl.fd, chunk, opts, clk), fls);
        },
        Suspended(w) => {
          return (c, __flights_add(fls, __flight_watch(drv, __Flight { ...fl, wait: w })));
        }
      }
    },
    Background(t) => {
      return (c, __background_wake(drv, fls, fl, t, wake));
    }
  }
}

function __handler_wake[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fl: __Flight, call: async.Call[HttpRequest, platform.Host, HttpResponse], wake: async.Wake, opts: Config, clk: __Clock): (__Conns, __Flights) {
  match async.call_resume(call, wake) {
    Done(resp) => {
      return __serve_answer(drv, c, fls, fl, __in_time(resp, fl.ends, monotonic_ns(), fl.grpc), opts, clk);
    },
    Suspended(w) => {
      return (c, __flights_add(fls, __flight_watch(drv, __Flight { ...fl, wait: w })));
    }
  }
}

function __background_wake[D: async.Driver](drv: D, fls: __Flights, fl: __Flight, t: async.Task[i32], wake: async.Wake): __Flights {
  match async.task_resume(t, wake) {
    Suspended(w) => {
      return __flights_add(fls, __flight_watch(drv, __Flight { ...fl, wait: w }));
    },
    Done(v) => {}
  }
  fls
}

function __serve_answer[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, fl: __Flight, resp: HttpResponse, opts: Config, clk: __Clock): (__Conns, __Flights) {
  if let OnH3(serial, id) = fl.carrier {
    return __h3_answer(drv, c, fls, fl, serial, id, resp);
  }
  let Some(at) = __conns_index(c, fl.fd) else {
    return (c, fls);
  };
  if let OnH2(stream) = fl.carrier {
    return __h2_answer(drv, c, fls, at, fl, stream, resp, opts);
  }
  let behind = fl.behind;
  match fl.body {
    Some(b) => {
      if __upgrading(resp) {
        return (__serve_respond(drv, c, at, fl.method, fl.version, resp, false, opts, __pipeline_burst(), Idle, clk).0, fls);
      }
      c = __body_settled(drv, c, at, b);
      behind = __serve_behind(http.parse_request_framed_from(c.bufs[at], c.offs[at], opts.limits, c.last), c.last).0;
    },
    None => {}
  }
  let kept = fl.kept && c.keep[at];
  let answered = __serve_respond(drv, c, at, fl.method, fl.version, resp, kept, opts, __pipeline_burst(), behind, clk);
  (__serve_finish(drv, answered.0, fl.fd, false, opts, clk), fls)
}
```

### `60 function __upgrading(resp: HttpResponse): bool`

```fern
<<60 function __upgrading(resp: HttpResponse): bool>>=
function __upgrading(resp: HttpResponse): bool {
  if resp.status != 101 {
    return false;
  }
  match resp.body {
    BodyChunks(p) => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

function __upgrade_request(req: HttpRequest): bool {
  if !req.headers.has("sec-websocket-key") || !req.headers.has("upgrade") {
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

function __serve_abandon[D: async.Driver](drv: D, own c: __Conns, fd: i32): __Conns {
  let Some(at) = __conns_index(c, fd) else {
    return c;
  };
  __serve_close(drv, c, at)
}

function __flight_watch[D: async.Driver](drv: D, fl: __Flight): __Flight {
  let w = fl.wait;
  let oneshot = drv.oneshot();
  let keeps = drv.keeps();
  let i = 0;
  while i + 1 < w.set.len() {
    let interest = w.set[i + 1];
    if !async.is_hole(w.set[i], interest) && !__own_connection(fl, w.set[i]) && interest != fetch.MAIL_INTEREST {
      if !__kept_pair(keeps, interest) {
        let wanted = reactor.Interest { bits: async.interest_bits(interest) };
        let _ = drv.watch(w.set[i], if oneshot { wanted.with(reactor.ONESHOT) } else { wanted });
      } else if (interest & async.WATCHED) == 0 {
        let _ = drv.watch(w.set[i], reactor.Interest { bits: async.interest_bits(interest) });
      }
    }
    i += 2;
  }
  let due = NEVER;
  if let Some(at) = w.until {
    due = __Due { ns: time.instant_nanos(at) };
  }
  // A pair whose descriptor number closed gets no event, so the wait is due.
  if async.stale(w.set).is_some() {
    due = __Due { ns: 0i64 };
  }
  __Flight { ...fl, set: w.set, due: due }
}

function __flight_unwatch[D: async.Driver](drv: D, fl: __Flight, wake: async.Wake): () {
  let oneshot = drv.oneshot();
  let keeps = drv.keeps();
  let i = 0;
  while i + 1 < fl.set.len() {
    if !async.is_hole(fl.set[i], fl.set[i + 1]) && !__own_connection(fl, fl.set[i]) && fl.set[i + 1] != fetch.MAIL_INTEREST && !(oneshot && __woke_pair(wake, i / 2)) && !__kept_pair(keeps, fl.set[i + 1]) {
      drv.unwatch(fl.set[i]);
    }
    i += 2;
  }
}

// A one-shot watch of the pair that woke the flight is already off.
function __woke_pair(wake: async.Wake, pair: i32): bool {
  match wake {
    Woke(at) => at == pair,
    TimedOut | Cancelled => false,
  }
}

function __kept_pair(keeps: bool, interest: i32): bool {
  keeps && (interest & (async.KEEP | async.WATCHED)) != 0
}

function __orphan_event[D: async.Driver](drv: D, pool: fetch.Idle, fd: i32): () {
  if pool.armed(fd) {
    drv.unwatch(fd);
    pool.disarm(fd);
  }
}

function __own_connection(fl: __Flight, fd: i32): bool {
  let shared = match fl.carrier {
    OnH2(_) => true,
    _ => false,
  };
  shared && fd == fl.fd
}

function __flight_cancel[D: async.Driver](drv: D, fl: __Flight): () {
  __flight_unwatch(drv, fl, async.Wake.Cancelled);
  match fl.job {
    Handler(call) => {
      async.call_cancel(call);
    },
    Producer(t) => {
      async.task_cancel(t);
    },
    Background(t) => {
      async.task_cancel(t);
    }
  }
}

function __flights_cancel[D: async.Driver](drv: D, fls: __Flights): () {
  for fl in fls.all {
    __flight_cancel(drv, fl);
  }
}

function __flight_index(fls: __Flights, fd: i32): Option[i32] {
  match __flights_find(fls, __flight_key(0, fd)) {
    NoFlight => {
      return None;
    },
    OneFlight(at) => {
      return Some(at);
    },
    Shared => {}
  }
  for i in 0..fls.all.len() {
    if __flight_pair(fls.all[i], fd).is_some() {
      return Some(i);
    }
  }
  None
}
```

### `61 function __flight_pair(fl: __Flight, fd: i32): Option[i32]`

```fern
<<61 function __flight_pair(fl: __Flight, fd: i32): Option[i32]>>=
function __flight_pair(fl: __Flight, fd: i32): Option[i32] {
  let i = 0;
  while i + 1 < fl.set.len() {
    if fl.set[i] == fd && !async.is_hole(fd, fl.set[i + 1]) {
      return Some(i / 2);
    }
    i += 2;
  }
  None
}

function __flight_woken(fl: __Flight, fd: i32): async.Wake {
  match __flight_pair(fl, fd) {
    Some(pair) => async.Wake.Woke(pair),
    None => async.Wake.TimedOut,
  }
}

function __flight_at(fls: __Flights, fd: i32): Option[i32] {
  match __flights_find(fls, __flight_key(1, fd)) {
    NoFlight => {
      return None;
    },
    OneFlight(at) => {
      return Some(at);
    },
    Shared => {}
  }
  for i in 0..fls.all.len() {
    if fls.all[i].fd == fd {
      return Some(i);
    }
  }
  None
}

function __flights_none(): __Flights {
  __Flights { all: [], keys: [], counts: [], spots: [], used: 0, soonest: NEVER }
}

function __flights_of(list: __Flight[]): __Flights {
  let fls: __Flights = __flights_none();
  for fl in list {
    fls = __flights_add(fls, fl);
  }
  fls
}

function __flights_add(fls: __Flights, fl: __Flight): __Flights {
  fls = __flights_room(fls, __flight_keys(fl));
  fls = __flights_count_all(fls, fl, fls.all.len());
  __Flights { ...fls, all: fls.all.append(fl), soonest: __flight_soonest(fls.soonest, fl) }
}

function __flights_idle(fls: __Flights, at: i32, idle: __Due): __Flights {
  let fl = __Flight { ...fls.all[at], idle: idle };
  __Flights { ...fls, all: fls.all.with(at, fl), soonest: __flight_soonest(fls.soonest, fl) }
}

function __flights_remove(fls: __Flights, at: i32): __Flights {
  let last = fls.all.len() - 1;
  fls = __flights_uncount_all(fls, fls.all[at], at);
  if at != last {
    let moved = fls.all[last];
    fls = __flights_respot(fls, moved, last, at);
    fls = __Flights { ...fls, all: fls.all.with(at, moved) };
  }
  __Flights { ...fls, all: fls.all.truncate(last) }
}

function __flight_key(kind: i64, k: i32): i64 {
  kind << 32 | k as i64 & 4294967295
}

function __flight_keys(fl: __Flight): i32 {
  fl.set.len() / 2 + 1
}

function __key_home(key: i64, mask: i32): i32 {
  let h: u64 = key as u64 * 0x9E3779B97F4A7C15;
  (h >> 40) as i32 & mask
}

function __key_slot(keys: i64[], key: i64): Option[i32] {
  let mask: i32 = keys.len() - 1;
  if mask < 0 {
    return None;
  }
  let i: i32 = __key_home(key, mask);
  while keys[i] >= 0 {
    if keys[i] == key {
      return Some(i);
    }
    i = i + 1 & mask;
  }
  None
}

// The flight that a key names. Shared is a key that more than one flight has,
// so the caller looks at each flight.
enum __Keyed { NoFlight, Shared, OneFlight(i32) }

function __flights_find(fls: __Flights, key: i64): __Keyed {
  let Some(s) = __key_slot(fls.keys, key) else {
    return NoFlight;
  };
  if fls.counts[s] == 1 && fls.spots[s] >= 0 { OneFlight(fls.spots[s]) } else { Shared }
}

function __flights_room(fls: __Flights, extra: i32): __Flights {
  let need = (fls.used + extra) * 2;
  if need <= fls.keys.len() {
    return fls;
  }
  let cap = 16;
  while cap < need * 2 {
    cap *= 2;
  }
  let keys: i64[] = [];
  let counts: i32[] = [];
  let spots: i32[] = [];
  while keys.len() < cap {
    keys = keys.append(-1);
    counts = counts.append(0);
    spots = spots.append(0);
  }
  let all = fls.all;
  let none: __Flight[] = [];
  let out = __Flights { all: none, keys: keys, counts: counts, spots: spots, used: 0, soonest: fls.soonest };
  for p in 0..all.len() {
    out = __flights_count_all(out, all[p], p);
  }
  __Flights { ...out, all: all }
}

function __flights_count_all(fls: __Flights, fl: __Flight, at: i32): __Flights {
  let i = 0;
  while i + 1 < fl.set.len() {
    if !async.is_hole(fl.set[i], fl.set[i + 1]) {
      fls = __flights_count(fls, __flight_key(0, fl.set[i]), at);
    }
    i += 2;
  }
  __flights_count(fls, __flight_key(1, fl.fd), at)
}

function __flights_count(fls: __Flights, key: i64, at: i32): __Flights {
  let mask = fls.keys.len() - 1;
  let i = __key_home(key, mask);
  while fls.keys[i] >= 0 {
    if fls.keys[i] == key {
      return __Flights { ...fls, counts: fls.counts.with(i, fls.counts[i] + 1), spots: fls.spots.with(i, at) };
    }
    i = i + 1 & mask;
  }
  __Flights { ...fls, keys: fls.keys.with(i, key), counts: fls.counts.with(i, 1), spots: fls.spots.with(i, at), used: fls.used + 1 }
}

function __flights_uncount_all(fls: __Flights, fl: __Flight, at: i32): __Flights {
  let i = 0;
  while i + 1 < fl.set.len() {
    if !async.is_hole(fl.set[i], fl.set[i + 1]) {
      fls = __flights_uncount(fls, __flight_key(0, fl.set[i]), at);
    }
    i += 2;
  }
  __flights_uncount(fls, __flight_key(1, fl.fd), at)
}

function __flights_uncount(fls: __Flights, key: i64, at: i32): __Flights {
  let Some(s) = __key_slot(fls.keys, key) else {
    return fls;
  };
  if fls.counts[s] > 1 {
    let spot = fls.spots[s];
    if spot == at {
      spot = -1;
    }
    return __Flights { ...fls, counts: fls.counts.with(s, fls.counts[s] - 1), spots: fls.spots.with(s, spot) };
  }
  __flights_unkey(fls, s)
}

function __flights_unkey(fls: __Flights, slot: i32): __Flights {
  let mask: i32 = fls.keys.len() - 1;
  let hole: i32 = slot;
  let j: i32 = slot + 1 & mask;
  while fls.keys[j] >= 0 {
    let home: i32 = __key_home(fls.keys[j], mask);
    if (j - home & mask) >= (j - hole & mask) {
      fls = __Flights { ...fls, keys: fls.keys.with(hole, fls.keys[j]), counts: fls.counts.with(hole, fls.counts[j]), spots: fls.spots.with(hole, fls.spots[j]) };
      hole = j;
    }
    j = j + 1 & mask;
  }
  __Flights { ...fls, keys: fls.keys.with(hole, 0 - 1), counts: fls.counts.with(hole, 0), used: fls.used - 1 }
}

function __flights_respot(fls: __Flights, fl: __Flight, from: i32, to: i32): __Flights {
  let i: i32 = 0;
  while i + 1 < fl.set.len() {
    if !async.is_hole(fl.set[i], fl.set[i + 1]) {
      fls = __flights_move_spot(fls, __flight_key(0, fl.set[i]), from, to);
    }
    i = i + 2;
  }
  __flights_move_spot(fls, __flight_key(1, fl.fd), from, to)
}

function __flights_move_spot(fls: __Flights, key: i64, from: i32, to: i32): __Flights {
  let Some(s) = __key_slot(fls.keys, key) else {
    return fls;
  };
  if fls.spots[s] != from {
    return fls;
  }
  __Flights { ...fls, spots: fls.spots.with(s, to) }
}

function __flight_soonest(best: __Due, fl: __Flight): __Due {
  __sooner(__sooner(__sooner(best, fl.due), fl.idle), fl.ends)
}

function __flights_resoon(fls: __Flights): __Flights {
  let best = NEVER;
  for fl in fls.all {
    best = __flight_soonest(best, fl);
  }
  __Flights { ...fls, soonest: best }
}

function __flights_expire[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, opts: Config, clk: __Clock): (__Conns, __Flights) {
  if !fls.soonest.passed(monotonic_ns()) {
    return (c, fls);
  }
  let again = fls.all.len() > 0;
  while again {
    again = false;
    let now = monotonic_ns();
    let i = 0;
    while i < fls.all.len() && !again {
      if fls.all[i].ends.passed(now) {
        let late = __flight_overdue(drv, c, fls, i, opts, clk);
        c = late.0;
        fls = late.1;
        again = true;
      } else if fls.all[i].due.passed(now) {
        let woke = __flight_wake(drv, c, fls, i, async.Wake.TimedOut, opts, clk);
        c = woke.0;
        fls = woke.1;
        again = true;
      } else if fls.all[i].idle.passed(now) {
        let filled = __flight_filler(drv, c, fls, i, opts);
        c = filled.0;
        fls = filled.1;
        again = true;
      }
      i += 1;
    }
  }
  (c, __flights_resoon(fls))
}

function __flight_overdue[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, i: i32, opts: Config, clk: __Clock): (__Conns, __Flights) {
  let late: __Flight = fls.all[i];
  __flight_cancel(drv, late);
  fls = __flights_remove(fls, i);
  match late.job {
    Handler(call) => {
      return __serve_answer(drv, c, fls, late, __late(late.grpc), opts, clk);
    },
    _ => {}
  }
  return (c, fls);
}

function __host_platform(reactor: i32, opts: Config, shared: bool): platform.Host {
  let host: platform.Host = platform.host();
  if reactor >= 0 {
    host = platform.host_on(reactor);
  }
  if shared && async.parks() {
    host = host.with_pool(fetch.idle_shared());
  }
  match opts.http_allow {
    Some(a) => {
      host = host.with_allow(a);
    },
    None => {}
  }
  if opts.cookie_jar {
    return host.with_jar(cookie.jar());
  }
  host
}
```

### `62 function __shared_event[D: async.Driver](drv: D, pool: fetch.Idle, c: __Conns, fls: __Flights, fd: i32, re...`

```fern
<<62 function __shared_event[D: async.Driver](drv: D, pool: fetch.Idle, c: __Conns, fls: __Flights, fd: i32, re...>>=
function __shared_event[D: async.Driver](drv: D, pool: fetch.Idle, own c: __Conns, own fls: __Flights, fd: i32, readiness: i32, opts: Config): (__Conns, __Flights) {
  let s: fetch.Shared = fetch.shared_of(pool);
  match s.event(fd, (readiness & 1) != 0) {
    Some(dead) => {
      drv.unwatch(dead);
      s.close(dead);
    },
    None => {}
  }
  __shared_woken(drv, s, c, fls, opts)
}

function __clock_none(): __Clock {
  __Clock { sec: 0 as i64, date: "", line: "" }
}

function __shared_woken[D: async.Driver](drv: D, s: fetch.Shared, own c: __Conns, own fls: __Flights, opts: Config): (__Conns, __Flights) {
  for id in s.answered() {
    if let Some(fi) = __flight_index(fls, id.number) {
      let wake = __flight_woken(fls.all[fi], id.number);
      let woke = __flight_wake(drv, c, fls, fi, wake, opts, __clock_none());
      c = woke.0;
      fls = woke.1;
    }
  }
  (c, fls)
}

function __upstream_busy(pool: fetch.Idle): bool {
  match pool.shared {
    Some(sh) => {
      return !sh.quiet();
    },
    None => {
      return false;
    }
  }
}

function __upstream_owned(pool: fetch.Idle, fd: i32): bool {
  match pool.shared {
    Some(sh) => {
      return !sh.quiet() && sh.owns(fd);
    },
    None => {
      return false;
    }
  }
}

function __shared_turn[D: async.Driver](drv: D, pool: fetch.Idle, own c: __Conns, own fls: __Flights, opts: Config): (__Conns, __Flights) {
  let s: fetch.Shared = fetch.shared_of(pool);
  let idle: time.Duration = pool.idle;
  let woken: (__Conns, __Flights) = __shared_woken(drv, s, c, fls, opts);
  c = woken.0;
  fls = woken.1;
  for fd in s.unwatched() {
    let _ = drv.watch(fd, reactor.READ);
  }
  let (writing, drained) = s.flush();
  for fd in writing {
    let _ = drv.watch(fd, reactor.READ.with(reactor.WRITE));
  }
  for fd in drained {
    let _ = drv.watch(fd, reactor.READ);
  }
  for fd in s.expired(clock.instant(), idle) {
    drv.unwatch(fd);
    s.close(fd);
  }
  (c, fls)
}

function __shared_close[D: async.Driver](drv: D, pool: fetch.Idle): () {
  match pool.shared {
    Some(s) => {
      for fd in s.sockets() {
        drv.unwatch(fd);
        s.close(fd);
      }
    },
    None => {}
  }
}

function __init_platform(): platform.Host {
  platform.host()
}
```

### `63 function __serve_loop(l: __Listen, handler: (HttpRequest, platform.Host)`

```fern
<<63 function __serve_loop(l: __Listen, handler: (HttpRequest, platform.Host)>>=
function __serve_loop(l: __Listen, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, on_stop: (string) => (), snap: Option[Writer]): Result[i32, ListenError] {
  let listener = l.sock;
  let drv = __loop_driver(opts);
  if let Err(e) = drv.watch(listener.fd, LISTENER_INTEREST) {
    drv.close();
    __listen_release(l);
    return Ok(-errno.of(e));
  }
  let ex = __loop_exporter(drv, l, opts, snap)?;
  let accepting = true;
  let stop = __serve_stop_sources(drv, opts);
  let lent = __Lent { host: __host_platform(drv.handle(), opts, true) };
  let conns = __Conns { open: 0, free: NO_ROW, fds: [], socks: [], slots: [], bufs: [], offs: [], pending: [], deadlines: [], due: NEVER, keep: [], served: [], backlog: [], queued: [], continued: [], rate_since: [], rate_base: [], send_since: [], send_base: [], peers: [], addresses: [], tails: [], tls: [], framing: [], last: http.framed_none(), out: __out_new(), lent: NO_ROW, parked: [], later: [], metrics: metrics.server_metrics(), pulls: [], producers: [], tls_reads: __tls_reads(opts), zc_bytes: opts.io_uring_zc_bytes, zc_held: [], zc_slots: [], zc_free: [], quic: __quic_none(), date: "", peer_counts: __PeerCounts { keys: [], counts: [], used: 0 } };
  let flights = __flights_none();
  let scratch = __recv_scratch();
  let clk = __Clock { sec: 0 as i64, date: "", line: "" };
  let events = async.event_room(64);
  let start = (f: http.HttpFramed, kept: bool, st: __Stop, host: platform.Host): __Started => __started_again(__serve_start(handler, host, f.request, f.version, kept, Idle, opts, st));
  conns = __Conns { ...conns, quic: __quic_open(drv, l, opts) };
  while true {
    conns = __h3_drain(conns);
    let now = monotonic_ns();
    events = __with_backlog(conns, drv.wait_into(events, __wait_for(__loop_due(conns, flights, stop, opts, snap, now), now)));
    let ends = async.ready_pairs(events) * 2;
    conns = __zc_reclaim(drv, conns);
    let second = clk.sec;
    clk = __clock_tick(clk);
    if clk.sec != second {
      conns = __Conns { ...conns, date: clk.date };
      __snapshot_send(snap, conns.metrics, opts);
    }
    let k = 0;
    while k < ends {
      let fd = events[k];
      let readiness = events[k + 1];
      k += 2;
      if let Some(sig) = __stop_signal(fd) {
        stop = __stop_begin(stop, sig);
        continue;
      }
      if __exporter_owns(ex, fd) {
        ex = __scrape_wake(drv, ex, fd, __exposition_of(conns.metrics, opts), !__serve_stopping(stop));
        continue;
      }
      if fd == listener.fd {
        conns = __serve_accept(drv, listener, conns, opts);
        continue;
      }
      if __quic_owns(conns, fd) {
        let datagrams = __h3_event(drv, conns, flights, opts, stop);
        let started = __h3_start_all(drv, datagrams.0, datagrams.1, datagrams.2, handler, opts, stop, lent);
        conns = started.0;
        flights = started.1;
        lent = started.2;
        continue;
      }
      if __h2_framed(conns, fd) {
        let Some(at) = __conns_index(conns, fd) else {
          continue;
        };
        let h2ev = __serve_event(drv, conns, at, scratch, opts, clk);
        conns = h2ev.0;
        if !h2ev.1 {
          continue;
        }
        lent = __lent_to(lent, conns.addresses[at]);
        let turned = __h2_event(drv, lent, conns, flights, fd, at, h2ev.2, handler, opts, stop, clk);
        conns = turned.0;
        flights = turned.1;
        continue;
      }
      let flown = __flight_event(drv, conns, flights, fd, readiness, scratch, opts, clk, lent.host.pool);
      conns = flown.0;
      flights = flown.1;
      if flown.2 {
        continue;
      }
      let Some(at) = __conns_index(conns, fd) else {
        __orphan_event(drv, lent.host.pool, fd);
        continue;
      };
      let ev = __serve_event(drv, conns, at, scratch, opts, clk);
      conns = ev.0;
      if !ev.1 {
        continue;
      }
      let mode = __h2_mode(conns, at, opts);
      lent = __lent_to(lent, conns.addresses[at]);
      if mode != Http2Absent {
        let served = __h2_turn(drv, lent, conns, flights, at, handler, opts, stop, ev.2, mode);
        conns = served.0;
        flights = served.1;
        continue;
      }
      let burst = __serve_burst(drv, lent, conns, flights, at, ev.2, handler, start, opts, stop, clk);
      conns = burst.0;
      flights = burst.1;
      conns = __serve_settle(drv, conns, flights, fd, ev.2, opts, clk);
      let taken = __staged_taken(drv, conns, flights, opts, lent.host.pool);
      conns = taken.0;
      flights = taken.1;
    }
    let due = __flights_expire(drv, conns, flights, opts, clk);
    conns = due.0;
    flights = due.1;
    let woken = __staged_taken(drv, conns, flights, opts, lent.host.pool);
    conns = woken.0;
    flights = woken.1;
    if __quic_on(conns) {
      let ticked = __h3_pass(drv, conns, flights, opts, stop);
      let started_late = __h3_start_all(drv, ticked.0, ticked.1, ticked.2, handler, opts, stop, lent);
      conns = started_late.0;
      flights = started_late.1;
      lent = started_late.2;
    }
    let ended = __serve_pass_end(drv, listener, conns, opts, stop, accepting, flights.all.len());
    conns = ended.0;
    stop = ended.1;
    accepting = ended.2;
    if ended.3 {
      __flights_cancel(drv, flights);
      __quic_close(drv, conns.quic);
      __shared_close(drv, lent.host.pool);
      __exporter_close(drv, ex);
      drv.close();
      on_stop(__stop_reason(stop));
      return Ok(__stop_code(stop));
    }
  }
}
```

### `64 function __serve_burst[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, at: i32, eof: bool,...`

```fern
<<64 function __serve_burst[D: async.Driver](drv: D, own c: __Conns, own fls: __Flights, at: i32, eof: bool,...>>=
function __serve_burst[D: async.Driver](drv: D, lent: __Lent, own c: __Conns, own fls: __Flights, at: i32, eof: bool, handler: (HttpRequest, platform.Host) => HttpResponse, start: (http.HttpFramed, bool, __Stop, platform.Host) => __Started, opts: Config, stop: __Stop, clk: __Clock): (__Conns, __Flights) {
  let conns = c;
  let flights = fls;
  let more = true;
  let count = 0;
  let parsed = __serve_behind(http.parse_request_framed_from(conns.bufs[at], conns.offs[at], opts.limits, conns.last), conns.last);
  let behind = parsed.0;
  let framed = parsed.1;
  while more {
    let next = Idle;
    let next_framed = framed;
    match behind {
      Pipelined => {
        let f = framed;
        if __upgrade_request(f.request) {
          let upgraded = __serve_stream(drv, lent, conns, flights, at, __upgrade_head(f), EndsAtClose, start, opts, stop, count, clk);
          conns = upgraded.0;
          flights = upgraded.1;
          more = false;
          continue;
        }
        let took = __serve_took(conns, at, f, opts, eof, stop);
        conns = __serve_started(took.0, at);
        count += 1;
        match __serve_start(handler, lent.host, f.request, f.version, took.1, took.2, opts, stop) {
          HandlerDone(resp) => {
            let answered = __serve_respond(drv, conns, at, f.request.method, f.version, resp, took.1, opts, count, took.2, clk);
            conns = answered.0;
            more = answered.1;
            next = took.2;
            next_framed = took.3;
          },
          HandlerParked(fl) => {
            let parked = __serve_park(drv, conns, flights, at, __flight_watch(drv, fl), opts);
            conns = parked.0;
            flights = parked.1;
            more = false;
          }
        }
      },
      Idle | Expecting => {
        let unframed = __serve_unframed(drv, lent, conns, flights, at, __expecting(behind), start, opts, stop, count, clk, eof);
        conns = unframed.0;
        flights = unframed.1;
        more = unframed.2;
        next = unframed.3;
        next_framed = unframed.4;
        if more {
          count += 1;
        }
      },
      Illformed(status) => {
        conns = __serve_refuse(drv, conns, at, status, opts, clk);
        more = false;
      }
    }
    behind = next;
    framed = next_framed;
  }
  (conns, flights)
}
```

### `65 function __serve_loop_with[S](l: __Listen, init: S, handler: (S, HttpRequest, platform.Host)`

```fern
<<65 function __serve_loop_with[S](l: __Listen, init: S, handler: (S, HttpRequest, platform.Host)>>=
function __serve_loop_with[S](l: __Listen, init: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), opts: Config, on_stop: (string, S) => (), snap: Option[Writer]): Result[i32, ListenError] {
  let listener = l.sock;
  let st = init;
  let drv = __loop_driver(opts);
  if let Err(e) = drv.watch(listener.fd, LISTENER_INTEREST) {
    drv.close();
    __listen_release(l);
    return Ok(-errno.of(e));
  }
  let ex = __loop_exporter(drv, l, opts, snap)?;
  let accepting = true;
  let stop = __serve_stop_sources(drv, opts);
  let lent = __Lent { host: __host_platform(drv.handle(), opts, false) };
  let conns = __Conns { open: 0, free: NO_ROW, fds: [], socks: [], slots: [], bufs: [], offs: [], pending: [], deadlines: [], due: NEVER, keep: [], served: [], backlog: [], queued: [], continued: [], rate_since: [], rate_base: [], send_since: [], send_base: [], peers: [], addresses: [], tails: [], tls: [], framing: [], last: http.framed_none(), out: __out_new(), lent: NO_ROW, parked: [], later: [], metrics: metrics.server_metrics(), pulls: [], producers: [], tls_reads: __tls_reads(opts), zc_bytes: opts.io_uring_zc_bytes, zc_held: [], zc_slots: [], zc_free: [], quic: __quic_none(), date: "", peer_counts: __PeerCounts { keys: [], counts: [], used: 0 } };
  let flights = __flights_none();
  let scratch = __recv_scratch();
  let clk = __Clock { sec: 0 as i64, date: "", line: "" };
  let events = async.event_room(64);
  conns = __Conns { ...conns, quic: __quic_open(drv, l, opts) };
  while true {
    conns = __h3_drain(conns);
    let now = monotonic_ns();
    events = __with_backlog(conns, drv.wait_into(events, __wait_for(__loop_due(conns, flights, stop, opts, snap, now), now)));
    let ends = async.ready_pairs(events) * 2;
    conns = __zc_reclaim(drv, conns);
    let second = clk.sec;
    clk = __clock_tick(clk);
    if clk.sec != second {
      conns = __Conns { ...conns, date: clk.date };
      __snapshot_send(snap, conns.metrics, opts);
    }
    let k = 0;
    while k < ends {
      let fd = events[k];
      let readiness = events[k + 1];
      k += 2;
      if let Some(sig) = __stop_signal(fd) {
        stop = __stop_begin(stop, sig);
        continue;
      }
      if __exporter_owns(ex, fd) {
        ex = __scrape_wake(drv, ex, fd, __exposition_of(conns.metrics, opts), !__serve_stopping(stop));
        continue;
      }
      if fd == listener.fd {
        conns = __serve_accept(drv, listener, conns, opts);
        continue;
      }
      if __quic_owns(conns, fd) {
        let datagrams = __h3_event(drv, conns, flights, opts, stop);
        let h3_served = __h3_start_all_with(drv, datagrams.0, datagrams.1, datagrams.2, st, handler, lent);
        conns = h3_served.0;
        flights = h3_served.1;
        st = h3_served.2;
        lent = h3_served.3;
        continue;
      }
      let flown = __flight_event(drv, conns, flights, fd, readiness, scratch, opts, clk, lent.host.pool);
      conns = flown.0;
      flights = flown.1;
      if flown.2 {
        continue;
      }
      let Some(at) = __conns_index(conns, fd) else {
        __orphan_event(drv, lent.host.pool, fd);
        continue;
      };
      let ev = __serve_event(drv, conns, at, scratch, opts, clk);
      conns = ev.0;
      if !ev.1 {
        continue;
      }
      let mode = __h2_mode(conns, at, opts);
      lent = __lent_to(lent, conns.addresses[at]);
      if mode != Http2Absent {
        let served = __h2_turn_with(drv, lent, conns, at, st, handler, opts, stop, ev.2, mode);
        conns = served.0;
        st = served.1;
        continue;
      }
      let more = true;
      let count = 0;
      let parsed = __serve_behind(http.parse_request_framed_from(conns.bufs[at], conns.offs[at], opts.limits, conns.last), conns.last);
      let behind = parsed.0;
      let framed = parsed.1;
      while more {
        let next = Idle;
        let next_framed = framed;
        match behind {
          Pipelined => {
            let f = framed;
            let took = __serve_took(conns, at, f, opts, ev.2, stop);
            conns = took.0;
            count += 1;
            conns = __serve_started(conns, at);
            let stepped = (st, http.text(503, ""));
            if !__serve_not_ready(f.request, opts, stop) {
              stepped = __serve_step(handler, st, f.request, lent.host, opts);
            }
            st = stepped.0;
            let answered = __serve_respond(drv, conns, at, f.request.method, f.version, stepped.1, took.1, opts, count, took.2, clk);
            conns = answered.0;
            more = answered.1;
            next = took.2;
            next_framed = took.3;
          },
          Idle => {
            more = false;
          },
          Expecting => {
            conns = __serve_continue(drv, conns, at, opts);
            more = false;
          },
          Illformed(status) => {
            conns = __serve_refuse(drv, conns, at, status, opts, clk);
            more = false;
          }
        }
        behind = next;
        framed = next_framed;
      }
      conns = __serve_finish(drv, conns, fd, ev.2, opts, clk);
      let taken = __staged_taken(drv, conns, flights, opts, lent.host.pool);
      conns = taken.0;
      flights = taken.1;
    }
    let due = __flights_expire(drv, conns, flights, opts, clk);
    conns = due.0;
    flights = due.1;
    let woken = __staged_taken(drv, conns, flights, opts, lent.host.pool);
    conns = woken.0;
    flights = woken.1;
    if __quic_on(conns) {
      let ticked = __h3_pass(drv, conns, flights, opts, stop);
      let h3_woken = __h3_start_all_with(drv, ticked.0, ticked.1, ticked.2, st, handler, lent);
      conns = h3_woken.0;
      flights = h3_woken.1;
      st = h3_woken.2;
      lent = h3_woken.3;
    }
    let ended = __serve_pass_end(drv, listener, conns, opts, stop, accepting, flights.all.len());
    conns = ended.0;
    stop = ended.1;
    accepting = ended.2;
    if ended.3 {
      __flights_cancel(drv, flights);
      __quic_close(drv, conns.quic);
      __exporter_close(drv, ex);
      drv.close();
      on_stop(__stop_reason(stop), st);
      return Ok(__stop_code(stop));
    }
  }
}
```

### `66 pub function supervise(port: i32, opts: Config, handler: (HttpRequest, platform.Host)`

```fern
<<66 pub function supervise(port: i32, opts: Config, handler: (HttpRequest, platform.Host)>>=
pub function supervise(port: i32, opts: Config, handler: (HttpRequest, platform.Host) => HttpResponse): Result[i32, ListenError] {
  supervise_shutdown(port, opts, handler, (reason: string): () => {})
}

pub function supervise_shutdown(port: i32, opts: Config, handler: (HttpRequest, platform.Host) => HttpResponse, shutdown: (string) => ()): Result[i32, ListenError] {
  __supervise(port, opts, (l: __Listen, worker_opts: Config, snap: Option[Writer]): Result[i32, ListenError] => __serve_loop(l, handler, worker_opts, shutdown, snap))
}

pub function supervise_with[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse)): Result[i32, ListenError] {
  supervise_with_shutdown(port, opts, init, handler, (reason: string, state: S): () => {})
}

pub function supervise_with_shutdown[S](port: i32, opts: Config, init: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), shutdown: (string, S) => ()): Result[i32, ListenError] {
  __supervise(port, opts, (l: __Listen, worker_opts: Config, snap: Option[Writer]): Result[i32, ListenError] => __serve_loop_with(l, init, handler, worker_opts, shutdown, snap))
}
```

### `67 function __supervise(port: i32, opts: Config, worker: (__Listen, Config, Option[Writer])`

```fern
<<67 function __supervise(port: i32, opts: Config, worker: (__Listen, Config, Option[Writer])>>=
function __supervise(port: i32, opts: Config, worker: (__Listen, Config, Option[Writer]) => Result[i32, ListenError]): Result[i32, ListenError] {
  __validate_tls(port, opts)?;
  let workers = opts.workers;
  if workers < 1 {
    workers = cpu_count();
  }
  if workers < 1 {
    workers = 1;
  }
  let resolved = Config { ...opts, workers: workers };
  let pool: Socket[] = [];
  let shared = if __per_worker_listeners(resolved) {
    pool = __worker_pool(port, resolved)?;
    EachOwn(random_bytes(32))
  } else {
    AllShare(__serve_listener(port, opts)?)
  };
  let bound = match shared {
    AllShare(l) => Some(l.sock),
    EachOwn(_) => __first(pool),
  };
  let sup = __Supervisor { served: [], quic_free: __h3_pool(bound, resolved), tcp_free: pool, backoff_ms: 100 as i64, fork_after: __Due { ns: 0i64 }, fast_deaths: 0, stopping: false, worst: 0, crashed: 0 };
  let drv = async.real_driver();
  // The program that started the server can ignore the signal of a child.
  let _ = signal.stop_ignoring(signal.sigchld());
  if let Err(e) = drv.watch_signal(signal.sigchld()) {
    drv.close();
    __supervisor_release(shared, sup);
    return Ok(-errno.of(e));
  }
  __watch_stops(drv);
  let ex: Option[metrics.Exporter] = None;
  while true {
    let refork = NEVER;
    let now = monotonic_ns();
    if !sup.stopping && sup.served.len() < workers {
      if sup.fork_after.passed(now) {
        match __supervisor_fork(drv, shared, worker, resolved, sup) {
          Launched(next) => {
            sup = next;
          },
          Unsupervised(next, ended) => {
            __supervisor_release(shared, next);
            return ended;
          },
          NotLaunched(e) => {
            sup = __supervisor_abandon(drv, sup);
            __exporter_close(drv, ex);
            drv.close();
            __supervisor_release(shared, sup);
            return Ok(-errno.of(e));
          }
        }
        if __metrics_enabled(opts) && !__exporter_up(ex) && sup.served.len() == 1 {
          match __exporter(drv, opts, None) {
            Ok(opened) => {
              ex = opened;
            },
            Err(e) => {
              sup = __supervisor_abandon(drv, sup);
              drv.close();
              __supervisor_release(shared, sup);
              return Err(e);
            }
          }
        }
        continue;
      }
      refork = sup.fork_after;
    }
    if sup.stopping && sup.served.len() == 0 {
      __exporter_close(drv, ex);
      drv.close();
      __supervisor_release(shared, sup);
      return Ok(sup.worst);
    }
    let events = drv.wait(8, __wait_for(refork, now));
    sup = __supervisor_events(sup, events);
    ex = __supervisor_scrapes(drv, ex, events, sup);
    if sup.gave_up() {
      sup = __supervisor_abandon(drv, sup);
      __exporter_close(drv, ex);
      drv.close();
      __supervisor_release(shared, sup);
      return Ok(sup.crashed);
    }
  }
}

function __supervisor_events(sup: __Supervisor, events: i32[]): __Supervisor {
  let k: i32 = 0;
  while k + 1 < events.len() {
    let fd: i32 = events[k];
    k = k + 2;
    if let Some(sig) = __stop_signal(fd) {
      sup = __supervisor_stop(sup, sig);
    }
    if fd == -signal.sigchld().number() {
      sup = __supervisor_reap(sup);
    }
    if let Some(i) = sup.served.position((w: __Served): bool => w.reads(fd)) {
      sup = __supervisor_snapshot(sup, i);
    }
  }
  sup
}

function __supervisor_snapshot(sup: __Supervisor, i: i32): __Supervisor {
  let w = sup.served[i];
  let got: u8[] = [];
  if let Some(r) = w.snaps {
    if let Ok(bytes) = r.read_chunk_bytes(65536) {
      got = bytes;
    }
  }
  if got.len() == 0 {
    return sup;
  }
  let (framed, partial) = metrics.frames(w.partial + unsafe { string_from_bytes_unchecked(got) });
  let snap = if framed.len() > 0 { framed[framed.len() - 1] } else { w.snap };
  __Supervisor { ...sup, served: sup.served.with(i, __Served { ...w, partial: partial, snap: snap }) }
}

function __supervisor_scrapes(drv: async.RealDriver, ex: Option[metrics.Exporter], events: i32[], sup: __Supervisor): Option[metrics.Exporter] {
  let k: i32 = 0;
  while k + 1 < events.len() {
    let fd: i32 = events[k];
    k = k + 2;
    if __exporter_owns(ex, fd) {
      ex = __scrape_wake(drv, ex, fd, __merged_of(sup.served), !sup.stopping && sup.served.len() > 0);
    }
  }
  ex
}
```

### `68 function __supervisor_fork(drv: async.RealDriver, own: __Listen, listener: i32, worker: (i32, Config, Opt...`

```fern
<<68 function __supervisor_fork(drv: async.RealDriver, own: __Listen, listener: i32, worker: (i32, Config, Opt...>>=
function __supervisor_fork(drv: async.RealDriver, shared: __Listeners, worker: (__Listen, Config, Option[Writer]) => Result[i32, ListenError], opts: Config, sup: __Supervisor): __Launch {
  let snap = __snapshot_pipe(opts);
  let quic = __first(sup.quic_free);
  let (listen, tcp) = match shared {
    AllShare(l) => (l, None),
    EachOwn(h3_key) => {
      let own = sup.tcp_free[0];
      (__Listen { sock: own, inherited: false, h3_key: h3_key }, Some(own))
    },
  };
  match child.fork() {
    Err(e) => {
      __snapshot_pipe_close(snap);
      if errno.of(e) != errno.ENOSYS {
        return NotLaunched(e);
      }
      eprint("serve: supervision unavailable; serving single-process");
      drv.unwatch_signal(signal.sigchld());
      drv.unwatch_signal(signal.SIGTERM);
      drv.unwatch_signal(signal.SIGINT);
      drv.close();
      __pool_close(sup.quic_free.drop(1));
      let alone = __Supervisor { ...sup, quic_free: [] };
      if tcp.is_some() {
        __pool_close(sup.tcp_free.drop(1));
        alone = __Supervisor { ...alone, tcp_free: [listen.sock] };
      }
      Unsupervised(alone, worker(listen, Config { ...opts, workers: 1, h3_sock: quic }, None))
    },
    Ok(child.InChild) => {
      drv.close();
      let workers = if tcp.is_some() { 1 } else { opts.workers };
      let loop_opts = Config { ...opts, stop_with_parent: true, h3_sock: quic, workers: workers };
      exit(exit_code(worker(listen, loop_opts, __snapshot_writer(snap))));
    },
    Ok(child.InParent(pid)) => {
      let reader: Option[Reader] = None;
      if let Some(q) = snap {
        let _ = q.w.close();
        let _ = drv.watch(q.r.fd, reactor.READ);
        reader = Some(q.r);
      }
      let w = __Served { pid: pid, since: monotonic_ns(), snaps: reader, partial: "", snap: "", quic: quic, tcp: tcp };
      Launched(__Supervisor { ...sup, served: sup.served.append(w), quic_free: sup.quic_free.drop(1), tcp_free: if tcp.is_some() { sup.tcp_free.drop(1) } else { sup.tcp_free } })
    },
  }
}

function __first(pool: Socket[]): Option[Socket] {
  if pool.len() > 0 { Some(pool[0]) } else { None }
}

function __metrics_enabled(opts: Config): bool {
  opts.metrics_port > 0 || opts.metrics_port == 0 && opts.on_metrics_listen.is_some()
}

function __snapshot_pipe(opts: Config): Option[Pipe] {
  if !__metrics_enabled(opts) {
    return None;
  }
  match pipe() {
    Ok(q) => {
      match q.w.set_nonblocking(true) {
        Ok(_) => {
          return Some(q);
        },
        Err(e) => {
          let _ = q.r.close();
          let _ = q.w.close();
          return None;
        }
      }
    },
    Err(e) => {
      return None;
    }
  }
}

function __snapshot_writer(own snap: Option[Pipe]): Option[Writer] {
  match snap {
    Some(q) => {
      let _ = q.r.close();
      return Some(q.w);
    },
    None => {
      return None;
    }
  }
}

function __snapshot_pipe_close(own snap: Option[Pipe]): () {
  match snap {
    Some(q) => {
      let _ = q.r.close();
      let _ = q.w.close();
    },
    None => {}
  }
}

// When a loop must run again with no event. A loop that sends snapshots runs
// each second.
function __loop_due(c: __Conns, fls: __Flights, stop: __Stop, opts: Config, snap: Option[Writer], now: i64): __Due {
  if c.queued.len() > 0 {
    return __Due { ns: now };
  }
  let due = __sooner(__sooner(c.due, fls.soonest), __quic_due(c.quic));
  due = __sooner(due, __stop_due(stop, if stop.closed { opts.drain_deadline } else { opts.shutdown_grace }));
  if snap.is_some() { __sooner(due, __due_in(now, time.duration_seconds(1i64))) } else { due }
}

function __snapshot_send(snap: Option[Writer], m: metrics.ServerMetrics, opts: Config): () {
  match snap {
    Some(w) => {
      let _ = w.write(__loop_exposition(m, opts) + metrics.EOF);
    },
    None => {}
  }
}

function __loop_exposition(m: metrics.ServerMetrics, opts: Config): string {
  m.render() + opts.metrics.render()
}

// A scrape renders its body once, when it is answered, not on each wake that writes more of it.
function __exposition_of(m: metrics.ServerMetrics, opts: Config): () => string {
  (): string => __loop_exposition(m, opts)
}

function __merged_of(served: __Served[]): () => string {
  let snaps = served.map((w: __Served): string => w.snap);
  (): string => metrics.merge(snaps)
}

function __exporter(drv: async.RealDriver, opts: Config, snap: Option[Writer]): Result[Option[metrics.Exporter], ListenError] {
  if !__metrics_enabled(opts) || snap.is_some() {
    return Ok(None);
  }
  match metrics.listen(drv, opts.metrics_port) {
    Ok(e) => {
      if let Some(report) = opts.on_metrics_listen {
        report(e.port());
      }
      return Ok(Some(e));
    },
    Err(e) => {
      return Err(ListenError { port: opts.metrics_port, error: e, tls_error: None });
    }
  }
}

// __loop_exporter closes the loop's driver, and releases its listener,
// when the exporter cannot listen.
function __loop_exporter(drv: async.RealDriver, l: __Listen, opts: Config, snap: Option[Writer]): Result[Option[metrics.Exporter], ListenError] {
  match __exporter(drv, opts, snap) {
    Ok(ex) => {
      return Ok(ex);
    },
    Err(e) => {
      drv.close();
      __listen_release(l);
      return Err(e);
    }
  }
}
```

### `69 function __exporter_up(ex: Option[metrics.Exporter]): bool`

```fern
<<69 function __exporter_up(ex: Option[metrics.Exporter]): bool>>=
function __exporter_up(ex: Option[metrics.Exporter]): bool {
  match ex {
    Some(e) => {
      return true;
    },
    None => {
      return false;
    }
  }
}

function __exporter_owns(ex: Option[metrics.Exporter], fd: i32): bool {
  match ex {
    Some(e) => {
      return e.owns(fd);
    },
    None => {
      return false;
    }
  }
}

function __scrape_wake(drv: async.RealDriver, ex: Option[metrics.Exporter], fd: i32, text: () => string, ready: bool): Option[metrics.Exporter] {
  match ex {
    Some(e) => {
      return Some(e.wake(drv, fd, (path: string): HttpResponse => metrics.scrape(path, text, ready)));
    },
    None => {
      return None;
    }
  }
}

function __exporter_close(drv: async.RealDriver, ex: Option[metrics.Exporter]): () {
  match ex {
    Some(e) => {
      e.close(drv);
    },
    None => {}
  }
}

// A listener per worker on a Linux kernel, where SO_REUSEPORT spreads
// connections: one shared queue hands most of a burst to whichever worker
// wakes first. The supervisor binds them all and keeps them open, so a dead
// worker's queued connections wait in its socket for the replacement.
function __per_worker_listeners(opts: Config): bool {
  if env("LISTEN_FDS").is_some() {
    return false;
  }
  opts.reuse_port || opts.workers > 1 && (target_os() == "linux" || target_os() == "android")
}

function __worker_pool(port: i32, opts: Config): Result[Socket[], ListenError] {
  let each = Config { ...opts, reuse_port: true };
  let pool: Socket[] = [];
  let at = port;
  for i in 0..opts.workers {
    let l = match __serve_listener(at, each) {
      Ok(l) => l,
      Err(e) => {
        __pool_close(pool);
        return Err(e);
      },
    };
    tcp_socket_ctl(l.sock, 8, 0);
    if i == 0 {
      at = tcp_local_port(l.sock);
    }
    pool = pool.append(l.sock);
  }
  Ok(pool)
}

function __supervisor_release(shared: __Listeners, sup: __Supervisor): () {
  if let AllShare(l) = shared {
    __listen_release(l);
  }
  __pool_close(sup.quic_free);
  __pool_close(sup.tcp_free);
}
```

### `70 struct __Supervisor`

```fern
<<70 struct __Supervisor>>=
// A worker that the supervisor runs, from its time of start `since`. Its
// sockets go back to the supervisor when it ends, so that they keep the
// connections that wait in them for its replacement.
struct __Served { pid: child.Pid, since: i64, snaps: Option[Reader], partial: string, snap: string, quic: Option[Socket], tcp: Option[Socket] }

// Whether the metrics of the worker come from `fd`.
function (w: __Served) reads(fd: i32): bool {
  match w.snaps {
    Some(r) => r.fd == fd,
    None => false,
  }
}

struct __Supervisor { served: __Served[], quic_free: Socket[], tcp_free: Socket[], backoff_ms: i64, fork_after: __Due, fast_deaths: i32, stopping: bool, worst: i32, crashed: i32 }

// Where the workers accept: each on the listener that they share, or each on a
// listener of its own, and then with the key of the HTTP/3 tokens.
enum __Listeners { AllShare(__Listen), EachOwn(u8[]) }

// What the start of a worker gives: the supervisor with the new worker, the
// result of the server when the target has no processes, or the error.
enum __Launch { Launched(__Supervisor), Unsupervised(__Supervisor, Result[i32, ListenError]), NotLaunched(IoError) }
```

### `71 function (s: __Supervisor) gave_up(): bool`

```fern
<<71 function (s: __Supervisor) gave_up(): bool>>=
function (s: __Supervisor) gave_up(): bool {
  s.fast_deaths >= 8
}

function __supervisor_abandon(drv: async.RealDriver, sup: __Supervisor): __Supervisor {
  let s: __Supervisor = __supervisor_stop(sup, signal.SIGTERM);
  let until = __due_in(monotonic_ns(), time.duration_seconds(5i64));
  while s.served.len() > 0 {
    let now = monotonic_ns();
    if until.passed(now) {
      break;
    }
    drv.wait(8, __wait_for(until, now));
    s = __supervisor_reap(s);
  }
  for w in s.served {
    match signal.send(w.pid, signal.SIGKILL) {
      Ok(_) => {},
      Err(_) => {}
    }
  }
  while s.served.len() > 0 {
    drv.wait(8, Some(time.duration_millis(50)));
    s = __supervisor_reap(s);
  }
  s
}

function __supervisor_stop(sup: __Supervisor, sig: signal.Signal): __Supervisor {
  if sup.stopping {
    return sup;
  }
  for w in sup.served {
    match signal.send(w.pid, sig) {
      Ok(_) => {},
      Err(_) => {}
    }
  }
  __Supervisor { ...sup, stopping: true }
}

function __supervisor_reap(sup: __Supervisor): __Supervisor {
  let i = 0;
  while i < sup.served.len() {
    let w = sup.served[i];
    let code = match child.try_wait(w.pid) {
      Ok(None()) => {
        i += 1;
        continue;
      },
      Ok(Some(end)) => end.code(),
      // Another wait of the program took the end of the worker.
      Err(_) => 134,
    };
    let lived_ms = (monotonic_ns() - w.since) / 1000000i64;
    if let Some(r) = w.snaps {
      unsafe {
        let _ = r.close_unchecked();
      }
    }
    sup = __Supervisor { ...sup, served: sup.served.take(i).concat(sup.served.drop(i + 1)), quic_free: __returned(sup.quic_free, w.quic), tcp_free: __returned(sup.tcp_free, w.tcp) };
    if sup.stopping {
      if code > sup.worst {
        sup = __Supervisor { ...sup, worst: code };
      }
      continue;
    }
    eprint("serve: worker died with exit code " + code.to_string() + "; restarting");
    sup = __Supervisor { ...sup, crashed: code };
    if lived_ms < 100 as i64 {
      sup = __Supervisor { ...sup, fast_deaths: sup.fast_deaths + 1 };
      if sup.gave_up() {
        eprint("serve: giving up after 8 consecutive fast worker deaths");
        return sup;
      }
    } else {
      sup = __Supervisor { ...sup, fast_deaths: 0, backoff_ms: 100 as i64 };
    }
    let next = sup.backoff_ms * (2 as i64);
    if next > 5000 as i64 {
      next = 5000 as i64;
    }
    sup = __Supervisor { ...sup, fork_after: __due_in(monotonic_ns(), time.duration_millis(sup.backoff_ms)), backoff_ms: next };
  }
  sup
}

// The pool with the socket that a worker had.
function __returned(pool: Socket[], had: Option[Socket]): Socket[] {
  match had {
    Some(sock) => pool.append(sock),
    None => pool,
  }
}
```

### `72 function __port_from_env(name: string, fallback: i32): i32`

```fern
<<72 function __port_from_env(name: string, fallback: i32): i32>>=
function __port_from_env(name: string, fallback: i32): i32 {
  match env(name) {
    Some(s) => {
      let n: i32 = 0;
      let i: i32 = 0;
      while i < s.len() {
        let b: i32 = s[i] as i32;
        if b < 48 || b > 57 {
          return fallback;
        }
        n = n * 10 + (b - 48);
        if n > 65535 {
          return fallback;
        }
        i = i + 1;
      }
      if i == 0 {
        return fallback;
      }
      return n;
    },
    None => {
      return fallback;
    }
  }
}
```

### `73 struct __Quic`

```fern
<<73 struct __Quic>>=
// keys[i] is every connection ID connection i answers to, read again when
// its cids_version moves; paths[i] is the address it is sent to, as the
// socket reported it, and peers[i] the same address parsed.
struct __Quic { sock: Option[Socket], port: i32, cfg: quic.Config, key: u8[], conns: h3q.Conn[], keys: u8[][][], versions: i64[], origs: u8[][], peers: net.SocketAddr[], paths: u8[][], serials: i32[], next: i32, producers: __H3Producer[], stopping: bool, inbox: net.Inbox, out: net.Batch }

struct __H3Producer { serial: i32, stream: frames.StreamId, producer: ChunkProducer, index: i32, trailers: HeaderMap, running: bool }
```

### `74 function __h3_pending_max(): i64`

```fern
<<74 function __h3_pending_max(): i64>>=
function __h3_pending_max(): i64 {
  262144 as i64
}

function __h3_burst(): i32 {
  64
}

// __h3_marked turns ECN on where the batch sends TOS bytes and the inbox
// reads them.
function __h3_marked(c: quic.Config): quic.Config {
  if target_os() == "linux" || target_os() == "android" {
    return c.with_ecn();
  }
  c
}

// __h3_slots is the messages one receive may bring. Each slot holds the
// largest datagram, or the largest run the kernel coalesces under UDP_GRO.
function __h3_slots(): i32 {
  16
}

function __quic_none(): __Quic {
  __Quic { sock: None, port: 0, cfg: quic.config([]), key: [], conns: [], keys: [], versions: [], origs: [], peers: [], paths: [], serials: [], next: 1, producers: [], stopping: false, inbox: net.inbox(0, 0), out: net.batch() }
}

function __quic_socket(port: i32): Result[Socket, net.NetError] {
  __on_every((ip: u8[]): own Socket => udp_bind_with(ip, port, true))
}

function __h3_pool(listener: Option[Socket], opts: Config): Socket[] {
  let Some(bound) = listener else {
    return [];
  };
  if !opts.h3 || opts.tls.is_none() {
    return [];
  }
  let port = tcp_local_port(bound);
  let pool: Socket[] = [];
  let i = 0;
  while i < opts.workers {
    let Ok(sock) = __quic_socket(port) else {
      __pool_close(pool);
      return [];
    };
    pool = pool.append(sock);
    i += 1;
  }
  pool
}

function __pool_close(pool: Socket[]): () {
  for sock in pool {
    __shut(sock);
  }
}

function __quic_open[D: async.Driver](drv: D, l: __Listen, opts: Config): __Quic {
  let Some(t) = opts.tls else {
    return __quic_none();
  };
  if !opts.h3 {
    return __quic_none();
  }
  let Ok(tickets) = quic.config([]).server_side(t.identity).with_tickets(l.h3_key) else {
    return __quic_none();
  };
  let port = tcp_local_port(l.sock);
  let opened = match opts.h3_sock {
    Some(shared) => Ok(__adopt(shared.fd)),
    None => __quic_socket(port),
  };
  let Ok(sock) = opened else {
    return __quic_none();
  };
  let nb = net.set_nonblocking(sock, true);
  let gro = net.set_udp_gro(sock, true);
  let marks = net.set_recv_tos(sock, true);
  if drv.watch(sock.fd, LISTENER_INTEREST).is_err() {
    __shut(sock);
    return __quic_none();
  }
  __Quic { ...__quic_none(), sock: Some(sock), port: port, cfg: __h3_marked(h3q.transport(tickets.with_early_data())), key: l.h3_key, inbox: net.inbox(__h3_slots(), 65536) }
}

function __quic_on(c: __Conns): bool {
  if let Some(_) = c.quic.sock {
    return true;
  }
  false
}

function __quic_owns(c: __Conns, fd: i32): bool {
  let Some(sock) = c.quic.sock else {
    return false;
  };
  fd == sock.fd
}

function __quic_close[D: async.Driver](drv: D, q: __Quic): () {
  let Some(sock) = q.sock else {
    return;
  };
  let pending = q.out.send(sock);
  let now: time.Instant = clock.instant();
  let i: i32 = 0;
  while i < q.conns.len() {
    let closing: h3q.Conn = q.conns[i].close(now).transmit(now);
    __h3_sent(sock, closing.datagrams(), q.paths[i]);
    i = i + 1;
  }
  drv.unwatch(sock.fd);
  __shut(sock);
}

function __quic_due(q: __Quic): __Due {
  let best = NEVER;
  for c in q.conns {
    if let Some(d) = c.deadline() {
      best = __sooner(best, __Due { ns: time.instant_nanos(d) });
    }
  }
  best
}

function __with_alt_svc(c: __Conns, resp: HttpResponse): HttpResponse {
  if !__quic_on(c) || resp.headers.has("alt-svc") {
    return resp;
  }
  HttpResponse { ...resp, headers: resp.headers.append("alt-svc", "h3=\":" + c.quic.port.to_string() + "\"; ma=86400") }
}
```

### `75 function __h3_sent(sock: Socket, out: u8[][], path: [u8]): ()`

```fern
<<75 function __h3_sent(sock: Socket, out: u8[][], path: [u8]): ()>>=
// __h3_sent sends a connection's flight to the address at path, as the
// socket reported it, in as few system calls as the host offers.
function __h3_sent(sock: Socket, out: u8[][], path: [u8]): () {
  let r = net.send_many(sock, path, out);
}
```

### `76 struct __H3Req`

```fern
<<76 struct __H3Req>>=
struct __H3Req { serial: i32, id: frames.StreamId, req: HttpRequest, peer: Option[net.SocketAddr] }

struct __H3Burst { reqs: __H3Req[], touched: i32[] }
```

### `77 function __h3_touched(b: __H3Burst, serial: i32): __H3Burst`

```fern
<<77 function __h3_touched(b: __H3Burst, serial: i32): __H3Burst>>=
function __h3_touched(b: __H3Burst, serial: i32): __H3Burst {
  if b.touched.contains(serial) {
    return b;
  }
  __H3Burst { ...b, touched: b.touched.append(serial) }
}

// __h3_event receives every datagram the socket holds, as many messages per
// call as the inbox has slots, until a call brings fewer than that, the
// socket has nothing more, or the burst is spent.
function __h3_event[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, stop: __Stop): (__Conns, __Flights, __H3Burst) {
  let cur = c;
  let fs = fls;
  let burst = __H3Burst { reqs: [], touched: [] };
  let n = 0;
  while n < __h3_burst() {
    let Some(sock) = cur.quic.sock else {
      return (cur, fs, burst);
    };
    let q = cur.quic;
    let r = q.inbox.receive(sock);
    cur = __Conns { ...cur, quic: __Quic { ...q, inbox: r.0 } };
    let Ok(got) = r.1 else {
      return (cur, fs, burst);
    };
    let i = 0;
    while i < got {
      let m = __h3_message(drv, cur, fs, i, burst, opts, stop);
      cur = m.0;
      fs = m.1;
      burst = m.2;
      i += 1;
    }
    n += got;
    if got < cur.quic.inbox.slots {
      return (cur, fs, burst);
    }
  }
  (cur, fs, burst)
}

// __h3_message hands each datagram of message i of the inbox to the
// connection it is for.
function __h3_message[D: async.Driver](drv: D, c: __Conns, fls: __Flights, i: i32, burst: __H3Burst, opts: Config, stop: __Stop): (__Conns, __Flights, __H3Burst) {
  let cur = c;
  let fs = fls;
  let b = burst;
  let from = cur.quic.inbox.sender_at(i);
  let k = 0;
  while k < cur.quic.inbox.segments(i) {
    let (at, len) = cur.quic.inbox.segment(i, k);
    let r = __h3_datagram(drv, cur, fs, cur.quic.inbox.buf[at:at + len], cur.quic.inbox.froms[from:from + net.SENDER_BYTES], cur.quic.inbox.tos_of(i), b, opts, stop);
    cur = r.0;
    fs = r.1;
    b = r.2;
    k += 1;
  }
  (cur, fs, b)
}

function __h3_datagram[D: async.Driver](drv: D, c: __Conns, fls: __Flights, d: [u8], from: [u8], tos: i32, burst: __H3Burst, opts: Config, stop: __Stop): (__Conns, __Flights, __H3Burst) {
  let cur = c;
  let i = match __h3_find(c.quic, d) {
    Some(i) => i,
    None => {
      let Some(opened) = __h3_accept(c.quic, d, from, opts, stop) else {
        return (cur, fls, burst);
      };
      cur = __Conns { ...cur, quic: cur.quic.__h3_added(opened, from, opts) };
      cur.quic.conns.len() - 1
    },
  };
  let q = cur.quic;
  let serial = q.serials[i];
  cur = __h3_repathed(__Conns { ...cur, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].receive_from(d, from, tos, clock.instant())) } }, i);
  let taken = __h3_events(cur, i, burst);
  let more = __h3_more(drv, taken.0, fls, serial);
  (more.0, more.1, __h3_touched(taken.1, serial))
}

// The connection that a datagram is for. A short header that names an ID of
// this server is matched without a parse of the header.
function __h3_find(q: __Quic, d: [u8]): Option[i32] {
  if let Some(i) = __h3_short_find(q, d) {
    return Some(i);
  }
  let Ok(h) = packet.parse(d, 0, q.cfg.cid_len) else {
    return None;
  };
  __h3_named(q, h.dcid)
}

function __h3_short_find(q: __Quic, d: [u8]): Option[i32] {
  let n = q.cfg.cid_len;
  if d.len() < 1 + n || (d[0] as i32 & 128) != 0 {
    return None;
  }
  for i in 0..q.keys.len() {
    for key in q.keys[i] {
      if __names(key, d, n) {
        return Some(i);
      }
    }
  }
  None
}

function __names(key: u8[], d: [u8], n: i32): bool {
  if key.len() != n {
    return false;
  }
  let i: i32 = 0;
  while i < n {
    if key[i] != d[1 + i] {
      return false;
    }
    i = i + 1;
  }
  true
}

// __h3_repathed brings the routing table and the peer address of connection
// i up to date after the connection issued or retired an ID or moved to
// another path.
function __h3_repathed(c: __Conns, i: i32): __Conns {
  let q = c.quic;
  let quic = q.conns[i].quic();
  let out = q;
  if quic.cids_version() != q.versions[i] {
    out = __Quic { ...out, keys: out.keys.with(i, quic.local_cids()), versions: out.versions.with(i, quic.cids_version()) };
  }
  let path = quic.path();
  if path.len() > 0 && !__bytes_same(path, out.paths[i]) {
    out = __Quic { ...out, paths: out.paths.with(i, path), peers: out.peers.with(i, net.sender(path)) };
  }
  __Conns { ...c, quic: out }
}

// The connection with the ID `dcid`.
function __h3_named(q: __Quic, dcid: u8[]): Option[i32] {
  for i in 0..q.conns.len() {
    if __bytes_same(q.origs[i], dcid) {
      return Some(i);
    }
    for key in q.keys[i] {
      if __bytes_same(key, dcid) {
        return Some(i);
      }
    }
  }
  None
}

function __bytes_same(a: u8[], b: u8[]): bool {
  if a.len() != b.len() {
    return false;
  }
  let i: i32 = 0;
  while i < a.len() {
    if a[i] != b[i] {
      return false;
    }
    i = i + 1;
  }
  true
}

function __h3_from_ip(q: __Quic, ip: net.IpAddr): i32 {
  let n: i32 = 0;
  for peer in q.peers {
    if peer.ip.eq(ip) {
      n = n + 1;
    }
  }
  n
}

// A connection that the server opened, and the ID that its first datagram
// named.
struct __H3Opened { conn: quic.Conn, orig: u8[] }

// __h3_accept opens a connection for a datagram of no connection, when it is
// an Initial and the limits permit it.
function __h3_accept(q: __Quic, d: [u8], path: [u8], opts: Config, stop: __Stop): Option[__H3Opened] {
  let Ok(h) = packet.parse(d, 0, q.cfg.cid_len) else {
    return None;
  };
  let from = net.sender(path);
  if !__h3_initial(h) || d.len() < packet.MIN_INITIAL_DATAGRAM || q.stopping || __serve_stopping(stop) || q.conns.len() >= opts.max_connections {
    return None;
  }
  if opts.max_connections_per_ip > 0 && __h3_from_ip(q, from.ip) >= opts.max_connections_per_ip {
    return None;
  }
  let Ok(odcid) = __h3_admitted(q, h, path, from, opts) else {
    return None;
  };
  let Ok(made) = __h3_opened(q, h, odcid) else {
    return None;
  };
  Some(__H3Opened { conn: made, orig: h.dcid })
}

// Adds the connection as the last one.
function (q: __Quic) __h3_added(o: __H3Opened, path: [u8], opts: Config): __Quic {
  let conn = h3q.server(o.conn, h3.config()).with_max_body(opts.limits.body as i64);
  __Quic { ...q, conns: q.conns.append(conn), keys: q.keys.append(o.conn.local_cids()), versions: q.versions.append(o.conn.cids_version()), origs: q.origs.append(o.orig), peers: q.peers.append(net.sender(path)), paths: q.paths.append(__bytes_range(path, 0, path.len())), serials: q.serials.append(q.next), next: q.next + 1 }
}

// __h3_retry_wanted is whether a new client must prove its address with a
// Retry before the server keeps state for it: when h3_retry_above or more
// connections are still in their handshake, and never when it is None. Under a flood of Initials from
// spoofed addresses the handshakes never complete, so that count is what
// grows.
function __h3_retry_wanted(q: __Quic, opts: Config): bool {
  let Some(most) = opts.h3_retry_above else {
    return false;
  };
  let n = 0;
  for c in q.conns {
    if c.quic().handshaking() {
      n += 1;
    }
  }
  n >= most
}

function __h3_initial(h: packet.Header): bool {
  match h.kind {
    packet.Initial => {
      return true;
    },
    _ => {
      return false;
    }
  }
}

// __h3_admitted decides whether the server opens a connection for an
// Initial, and answers it when not. Without a token, a client the server
// wants validated first gets a Retry and nothing is kept for it. With one,
// the token must be one a Retry issued for this address and connection ID,
// or the client gets INVALID_TOKEN. Ok carries the connection ID the
// client's first Initial named.
function __h3_admitted(q: __Quic, h: packet.Header, path: [u8], from: net.SocketAddr, opts: Config): Result[u8[], string] {
  let Some(sock) = q.sock else {
    return Err("no socket");
  };
  if h.token.len() == 0 {
    if __h3_retry_wanted(q, opts) {
      __h3_sent(sock, [quic.retry(q.cfg, q.key, random_bytes(quic.retry_entropy(q.cfg)), h, path, clock.now())], path);
      return Err("retry sent");
    }
    return Ok(h.dcid);
  }
  let Some(odcid) = quic.validated(q.key, h, path, clock.now()) else {
    __h3_sent(sock, [quic.invalid_token(h)], path);
    return Err("token refused");
  };
  Ok(odcid)
}

// __h3_opened opens the connection for an admitted Initial: one that
// carries a token continues the client's first Initial, which named odcid.
function __h3_opened(q: __Quic, h: packet.Header, odcid: u8[]): Result[quic.Conn, string] {
  let entropy = random_bytes(quic.server_entropy(q.cfg));
  if h.token.len() > 0 {
    return quic.accept_validated(q.cfg, entropy, h, odcid, clock.instant(), clock.now());
  }
  quic.accept(q.cfg, entropy, h, clock.instant(), clock.now())
}

function __h3_events(c: __Conns, i: i32, burst: __H3Burst): (__Conns, __H3Burst) {
  let q: __Quic = c.quic;
  let evs: h3q.Event[] = q.conns[i].events;
  let producers: __H3Producer[] = q.producers;
  let b: __H3Burst = burst;
  let serial: i32 = q.serials[i];
  for e in evs {
    match e {
      h3q.Requested(id, req) => {
        b = __H3Burst { ...b, reqs: b.reqs.append(__H3Req { serial: serial, id: id, req: req, peer: Some(q.peers[i]) }) };
      },
      h3q.StreamDropped(id, _) => {
        producers = __h3_producer_dropped(producers, serial, id);
      },
      _ => {}
    }
  }
  (__Conns { ...c, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].events_taken()), producers: producers } }, b)
}
```

### `78 function __h3_start_all[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, burst: __H3Burst, handler...`

```fern
<<78 function __h3_start_all[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, burst: __H3Burst, handler...>>=
function __h3_start_all[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, burst: __H3Burst, handler: (HttpRequest, platform.Host) => HttpResponse, opts: Config, stop: __Stop, own lent: __Lent): (__Conns, __Flights, __Lent) {
  if burst.reqs.len() == 0 && burst.touched.len() == 0 {
    return (c, fls, lent);
  }
  let fs = fls;
  for r in burst.reqs {
    lent = __lent_to(lent, r.peer);
    let started = __serve_start(handler, lent.host, r.req, "HTTP/3", true, Idle, opts, stop);
    let done = __h3_request(drv, c, fs, r.serial, r.id, r.req, started);
    c = done.0;
    fs = done.1;
  }
  (__h3_flush_all(c, burst.touched), fs, lent)
}

function __h3_start_all_with[D: async.Driver, S](drv: D, own c: __Conns, fls: __Flights, burst: __H3Burst, st: S, handler: (S, HttpRequest, platform.Host) => (S, HttpResponse), own lent: __Lent): (__Conns, __Flights, S, __Lent) {
  if burst.reqs.len() == 0 && burst.touched.len() == 0 {
    return (c, fls, st, lent);
  }
  let fs: __Flights = fls;
  let state: S = st;
  for r in burst.reqs {
    lent = __lent_to(lent, r.peer);
    let (next, resp) = handler(state, r.req, lent.host);
    state = next;
    let done: (__Conns, __Flights) = __h3_request(drv, c, fs, r.serial, r.id, r.req, HandlerDone(resp));
    c = done.0;
    fs = done.1;
  }
  (__h3_flush_all(c, burst.touched), fs, state, lent)
}

function __h3_flush_all(own c: __Conns, serials: i32[]): own __Conns {
  let cur = c;
  for s in serials {
    cur = __h3_flush(cur, s);
  }
  cur
}

function __h3_request[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, serial: i32, id: frames.StreamId, req: HttpRequest, started: __Started): (__Conns, __Flights) {
  let now = monotonic_ns();
  match started {
    HandlerDone(resp) => {
      let counted = __serve_count_from(c, req.method, resp.status, __Began { ns: now });
      return __h3_respond(drv, counted, fls, serial, id, req.method, resp);
    },
    HandlerParked(fl) => {
      let parked = __Flight { ...fl, fd: -1, carrier: OnH3(serial, id), since: __Began { ns: now } };
      return (c, __flights_add(fls, __flight_watch(drv, parked)));
    }
  }
}

function __h3_at(q: __Quic, serial: i32): Option[i32] {
  let i = 0;
  while i < q.serials.len() {
    if q.serials[i] == serial {
      return Some(i);
    }
    i += 1;
  }
  None
}

function __h3_respond[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, serial: i32, id: frames.StreamId, method: string, resp: HttpResponse): (__Conns, __Flights) {
  let Some(i) = __h3_at(c.quic, serial) else {
    return (c, fls);
  };
  let cur = __stage_background(c, resp);
  let q = cur.quic;
  resp = __file_chunks(resp);
  match resp.body {
    BodyChunks(producer) => {
      if method == "HEAD" || http.bodiless(resp.status) {
        return (__Conns { ...cur, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].with_date(cur.date).respond_head(id, resp, None).end(id, HeaderMap { names: [], values: [] })) } }, fls);
      }
      let p = __H3Producer { serial: serial, stream: id, producer: producer, index: 0, trailers: resp.trailers, running: false };
      cur = __Conns { ...cur, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].with_date(cur.date).respond_head(id, resp, None)), producers: q.producers.append(p) } };
      return __h3_produce(drv, cur, fls, cur.quic.producers.len() - 1);
    },
    _ => {
      if method == "HEAD" {
        return (__Conns { ...cur, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].with_date(cur.date).respond_head(id, resp, Some(resp.body_bytes().len() as i64)).end(id, HeaderMap { names: [], values: [] })) } }, fls);
      }
      return (__Conns { ...cur, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].with_date(cur.date).respond(id, resp)) } }, fls);
    }
  }
}

function __h3_produce[D: async.Driver](drv: D, c: __Conns, fls: __Flights, pi: i32): (__Conns, __Flights) {
  let cur: __Conns = c;
  let k: i32 = pi;
  while k >= 0 {
    let p: __H3Producer = cur.quic.producers[k];
    let Some(i) = __h3_at(cur.quic, p.serial) else {
      return (cur, fls);
    };
    if p.running || cur.quic.conns[i].quic().buffered(p.stream) >= __h3_pending_max() {
      return (cur, fls);
    }
    let next: (i32) => Option[u8[]] = p.producer.next;
    let index: i32 = p.index;
    let t: async.Task[Option[u8[]]] = async.task_new((): Option[u8[]] => next(index));
    match async.task_start(t) {
      Done(chunk) => {
        let r: (__Conns, bool) = __h3_chunk(cur, k, chunk);
        cur = r.0;
        if r.1 {
          return (cur, fls);
        }
      },
      Suspended(w) => {
        let q: __Quic = cur.quic;
        let none: i32[] = [];
        let fl: __Flight = __Flight { job: Producer(t), wait: w, fd: 0 - 1, set: none, due: NEVER, method: "", version: "", kept: false, behind: Idle, body: None, idle: NEVER, ends: NEVER, carrier: OnH3(p.serial, p.stream), since: NOT_BEGUN, grpc: false };
        let running: __Conns = __Conns { ...cur, quic: __Quic { ...q, producers: q.producers.with(k, __H3Producer { ...p, running: true }) } };
        return (running, __flights_add(fls, __flight_watch(drv, fl)));
      }
    }
  }
  (cur, fls)
}
```

### `79 function __h3_chunk(c: __Conns, pi: i32, chunk: Option[u8[]]): (__Conns, bool)`

```fern
<<79 function __h3_chunk(c: __Conns, pi: i32, chunk: Option[u8[]]): (__Conns, bool)>>=
function __h3_chunk(c: __Conns, pi: i32, chunk: Option[u8[]]): (__Conns, bool) {
  let q: __Quic = c.quic;
  let p: __H3Producer = q.producers[pi];
  let Some(i) = __h3_at(q, p.serial) else {
    return (__Conns { ...c, quic: __Quic { ...q, producers: __h3_producers_without(q.producers, pi) } }, true);
  };
  match chunk {
    Some(bytes) => {
      return (__Conns { ...c, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].write(p.stream, bytes)), producers: q.producers.with(pi, __H3Producer { ...p, index: p.index + 1, running: false }) } }, false);
    },
    None => {
      return (__Conns { ...c, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].end(p.stream, p.trailers.concat(p.producer.trailers()))), producers: __h3_producers_without(q.producers, pi) } }, true);
    }
  }
}

function __h3_producer_failed(own c: __Conns, pi: i32): __Conns {
  let q: __Quic = c.quic;
  let p: __H3Producer = q.producers[pi];
  let conns: h3q.Conn[] = q.conns;
  if let Some(i) = __h3_at(q, p.serial) {
    conns = conns.with(i, conns[i].abort(p.stream, h3.InternalError));
  }
  __Conns { ...c, quic: __Quic { ...q, conns: conns, producers: __h3_producers_without(q.producers, pi) } }
}

function __h3_producers_without(ps: __H3Producer[], pi: i32): __H3Producer[] {
  let out: __H3Producer[] = [];
  let k: i32 = 0;
  while k < ps.len() {
    if k != pi {
      out = out.append(ps[k]);
    }
    k = k + 1;
  }
  out
}

function __h3_producer_dropped(ps: __H3Producer[], serial: i32, id: frames.StreamId): __H3Producer[] {
  let out: __H3Producer[] = [];
  for p in ps {
    if p.serial != serial || p.stream != id {
      out = out.append(p);
    }
  }
  out
}

function __h3_producer_at(q: __Quic, serial: i32, id: frames.StreamId): Option[i32] {
  let k: i32 = 0;
  while k < q.producers.len() {
    if q.producers[k].serial == serial && q.producers[k].stream == id {
      return Some(k);
    }
    k = k + 1;
  }
  None
}

function __h3_more[D: async.Driver](drv: D, c: __Conns, fls: __Flights, serial: i32): (__Conns, __Flights) {
  let cur: __Conns = c;
  let fs: __Flights = fls;
  let k: i32 = 0;
  while k < cur.quic.producers.len() {
    let p: __H3Producer = cur.quic.producers[k];
    let before: i32 = cur.quic.producers.len();
    if p.serial == serial && !p.running {
      let r: (__Conns, __Flights) = __h3_produce(drv, cur, fs, k);
      cur = r.0;
      fs = r.1;
    }
    if cur.quic.producers.len() == before {
      k = k + 1;
    }
  }
  (cur, fs)
}

function __h3_producer_wake[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, fl: __Flight, serial: i32, id: frames.StreamId, t: async.Task[Option[u8[]]], wake: async.Wake): (__Conns, __Flights) {
  let Some(k) = __h3_producer_at(c.quic, serial, id) else {
    async.task_cancel(t);
    return (c, fls);
  };
  match async.task_resume(t, wake) {
    Done(chunk) => {
      let (chunked, ended) = __h3_chunk(c, k, chunk);
      if ended {
        return (__h3_flush(chunked, serial), fls);
      }
      let more: (__Conns, __Flights) = __h3_produce(drv, chunked, fls, k);
      return (__h3_flush(more.0, serial), more.1);
    },
    Suspended(w) => {
      return (c, __flights_add(fls, __flight_watch(drv, __Flight { ...fl, wait: w })));
    }
  }
}

function __h3_answer[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, fl: __Flight, serial: i32, id: frames.StreamId, resp: HttpResponse): (__Conns, __Flights) {
  let counted = __serve_count_from(c, fl.method, resp.status, fl.since);
  let r = __h3_respond(drv, counted, fls, serial, id, fl.method, resp);
  (__h3_flush(r.0, serial), r.1)
}

function __h3_flush(own c: __Conns, serial: i32): __Conns {
  let q = c.quic;
  let Some(i) = __h3_at(q, serial) else {
    return c;
  };
  let built = __Conns { ...c, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].transmit(clock.instant())) } };
  let b = built.quic;
  let flight = b.conns[i].datagrams();
  let mark = b.conns[i].ecn_codepoint();
  __Conns { ...built, quic: __Quic { ...b, conns: b.conns.with(i, b.conns[i].sent()), out: b.out.add(b.paths[i], flight, mark) } }
}

// __h3_drain sends every flight the pass gathered, in one call, before the
// loop waits again.
function __h3_drain(own c: __Conns): __Conns {
  let q = c.quic;
  if q.out.len() == 0 {
    return c;
  }
  let Some(sock) = q.sock else {
    return c;
  };
  let r = q.out.send(sock);
  __Conns { ...c, quic: __Quic { ...q, out: r.0 } }
}
```

### `80 function __h3_pass[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, stop: __Stop): (__Co...`

```fern
<<80 function __h3_pass[D: async.Driver](drv: D, c: __Conns, fls: __Flights, opts: Config, stop: __Stop): (__Co...>>=
function __h3_pass[D: async.Driver](drv: D, own c: __Conns, fls: __Flights, opts: Config, stop: __Stop): (__Conns, __Flights, __H3Burst) {
  let burst = __H3Burst { reqs: [], touched: [] };
  let cur = __h3_goaway(c, stop);
  let now = clock.instant();
  let i = 0;
  while i < cur.quic.conns.len() {
    let q = cur.quic;
    let due = false;
    if let Some(d) = q.conns[i].deadline() {
      due = d.cmp(now) <= 0;
    }
    if due {
      let serial = q.serials[i];
      cur = __h3_repathed(__Conns { ...cur, quic: __Quic { ...q, conns: q.conns.with(i, q.conns[i].tick(now)) } }, i);
      let before = burst.reqs.len();
      let taken = __h3_events(cur, i, burst);
      cur = __h3_flush(taken.0, serial);
      burst = taken.1;
      if burst.reqs.len() > before {
        burst = __h3_touched(burst, serial);
      }
    }
    i += 1;
  }
  (__h3_forget_done(cur), fls, burst)
}

function __h3_goaway(own c: __Conns, stop: __Stop): __Conns {
  let q = c.quic;
  if q.stopping || !__serve_stopping(stop) {
    return c;
  }
  let cur = __Conns { ...c, quic: __Quic { ...q, stopping: true, conns: __each_shutdown(q.conns) } };
  for s in q.serials {
    cur = __h3_flush(cur, s);
  }
  cur
}

function __each_shutdown(cs: h3q.Conn[]): h3q.Conn[] {
  let out: h3q.Conn[] = [];
  for c in cs {
    out = out.append(c.shutdown());
  }
  out
}

function __h3_forget_done(own c: __Conns): __Conns {
  if !__h3_any_done(c.quic.conns) {
    return c;
  }
  let q: __Quic = c.quic;
  let kept: __Quic = __Quic { ...q, conns: [], keys: [], versions: [], origs: [], peers: [], paths: [], serials: [] };
  let producers: __H3Producer[] = q.producers;
  let i: i32 = 0;
  while i < q.conns.len() {
    if q.conns[i].done() {
      producers = __h3_producers_of_gone(producers, q.serials[i]);
    } else {
      kept = __Quic { ...kept, conns: kept.conns.append(q.conns[i]), keys: kept.keys.append(q.keys[i]), versions: kept.versions.append(q.versions[i]), origs: kept.origs.append(q.origs[i]), peers: kept.peers.append(q.peers[i]), paths: kept.paths.append(q.paths[i]), serials: kept.serials.append(q.serials[i]) };
    }
    i = i + 1;
  }
  __Conns { ...c, quic: __Quic { ...kept, producers: producers } }
}

function __h3_any_done(cs: h3q.Conn[]): bool {
  for x in cs {
    if x.done() {
      return true;
    }
  }
  false
}

function __h3_producers_of_gone(ps: __H3Producer[], serial: i32): __H3Producer[] {
  let out: __H3Producer[] = [];
  for p in ps {
    if p.serial != serial {
      out = out.append(p);
    }
  }
  out
}
```

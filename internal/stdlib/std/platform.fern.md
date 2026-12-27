# Handler platform capabilities

This module defines platform capabilities for handlers.

## Model

The Platform trait groups operations that a handler obtains from its environment. A Host value adds connection, request, and client state to those capabilities.

## Contracts

Host configuration carries optional peer, deadline, cookie, access, and trace values. Tests can supply another trait implementation instead of host effects.

A `Platform` is the effect boundary for the clock and for random numbers. A handler that reads them through its `Platform` gets the simulated values under `std/sim_platform` and `std/mock_platform`. A handler that calls `std/clock` or `std/rand` directly reads the host instead.
`std/log`, `std/dns`, `std/net` and `std/io` call the host directly, and a `Platform` does not intercept them.
`now` reads the wall clock as a `time.Timestamp`. `instant` reads the monotonic clock, and a deadline is an `Instant` on that clock.

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub trait Platform>>

<<4 pub function host(): Host>>

<<5 impl Platform for Host>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module defines platform capabilities for handlers.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/fetch";
import "std/http/cookie";
import "std/async";
import "std/time";
import "std/clock";
import "std/net";
import "std/http/trace";
```

### `3 pub trait Platform`

```fern
<<3 pub trait Platform>>=
pub trait Platform {
  function (self: Self) log(msg: string): void;

  function (self: Self) now(): time.Timestamp;

  function (self: Self) instant(): time.Instant;

  function (self: Self) env(name: string): Option[string];

  function (self: Self) config(name: string): Option[string];

  function (self: Self) secret(name: string): Option[string];

  function (self: Self) next_i32(): i32;

  function (self: Self) sleep(d: time.Duration): void;

  function (self: Self) http(req: fetch.Request): Result[HttpResponse, fetch.FetchError];

  // As `http`, but gives the response when its head arrives. The caller
  // reads the body in pieces.
  function (self: Self) http_open(req: fetch.Request): Result[fetch.Reply, fetch.FetchError];

  function (self: Self) stat(path: string): Result[FileStat, IoError];

  function (self: Self) peer(): Option[net.SocketAddr];

  function (self: Self) deadline(): Option[time.Instant];

  function (self: Self) cancelled(): boolean;

  function (self: Self) trace(): Option[trace.Context];
}

pub struct Host { reactor: i32, pool: fetch.Idle, jar: Option[cookie.Jar], allow: Option[fetch.Allow], peer: Option[net.SocketAddr], deadline: Option[time.Instant], trace: Option[trace.Context] }
```

### `4 pub function host(): Host`

```fern
<<4 pub function host(): Host>>=
pub function host(): Host {
  return host_on(0);
}

pub function host_on(reactor: i32): Host {
  return Host { reactor: reactor, pool: fetch.idle(), jar: None, allow: None, peer: None, deadline: None, trace: None };
}

pub function (h: Host) with_pool(pool: fetch.Idle): Host {
  return Host { ...h, pool: pool };
}

pub function (h: Host) with_peer(addr: Option[net.SocketAddr]): Host {
  return Host { ...h, peer: addr };
}

pub function (h: Host) with_jar(jar: cookie.Jar): Host {
  return Host { ...h, jar: Some(jar) };
}

pub function (h: Host) with_allow(a: fetch.Allow): Host {
  return Host { ...h, allow: Some(a) };
}

pub function (h: Host) with_deadline(at: time.Instant): Host {
  return Host { ...h, deadline: Some(at) };
}

pub function (h: Host) with_trace(span: trace.Context): Host {
  return Host { ...h, trace: Some(span) };
}

pub function traced(req: fetch.Request, span: Option[trace.Context], random: () => i32): fetch.Request {
  match (span) {
    Some(c) => {
      if (req.headers.has("traceparent")) {
        return req;
      }
      return fetch.Request { ...req, headers: c.child(random).inject(req.headers) };
    },
    None => {
      return req;
    }
  }
}

pub function passed(deadline: Option[time.Instant], now: time.Instant): boolean {
  match (deadline) {
    Some(at) => {
      return now.cmp(at) >= 0;
    },
    None => {
      return false;
    }
  }
}
```

### `5 impl Platform for Host`

```fern
<<5 impl Platform for Host>>=
impl Platform for Host {
  function (self: Host) log(msg: string): void {
    eprint(msg);
  }

  function (self: Host) now(): time.Timestamp {
    return clock.now();
  }

  function (self: Host) instant(): time.Instant {
    return clock.instant();
  }

  function (self: Host) env(name: string): Option[string] {
    return env(name);
  }

  function (self: Host) config(name: string): Option[string] {
    return config_get(name);
  }

  function (self: Host) secret(name: string): Option[string] {
    return config_get(name);
  }

  function (self: Host) next_i32(): i32 {
    return random_i32();
  }

  function (self: Host) sleep(d: time.Duration): void {
    let none: i32[] = [];
    let woke = async.wait_any(none, Some(clock.instant().add(d)));
  }

  function (self: Host) http(req: fetch.Request): Result[HttpResponse, fetch.FetchError] {
    return fetch.send_on(fetch.sockets_with(self.pool), traced(req, self.trace, (): i32 => random_i32()), fetch.Policy { ...fetch.public_policy_via(self.pool.proxy_env()), jar: self.jar, allow: self.allow });
  }

  function (self: Host) http_open(req: fetch.Request): Result[fetch.Reply, fetch.FetchError] {
    return fetch.open_on(fetch.sockets_with(self.pool), traced(req, self.trace, (): i32 => random_i32()), fetch.Policy { ...fetch.public_policy_via(self.pool.proxy_env()), jar: self.jar, allow: self.allow });
  }

  function (self: Host) stat(path: string): Result[FileStat, IoError] {
    return stat(path);
  }

  function (self: Host) peer(): Option[net.SocketAddr] {
    return self.peer;
  }

  function (self: Host) deadline(): Option[time.Instant] {
    return self.deadline;
  }

  function (self: Host) cancelled(): boolean {
    return async.task_cancelled() || passed(self.deadline, clock.instant());
  }

  function (self: Host) trace(): Option[trace.Context] {
    return self.trace;
  }
}
```

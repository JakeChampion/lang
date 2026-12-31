# gRPC messages over HTTP/2

This module reads and writes gRPC messages, status codes, and metadata over HTTP/2.

## Model

Each gRPC message has a length prefix and a compression flag. Status and message metadata use HTTP headers and trailers.

## Contracts

The message decoder distinguishes an incomplete buffer from an invalid message. The returned remainder permits several messages in one input buffer.

## Executable example

```fern test name=std-http-grpc-example
import "std/http/grpc";

function main(): i32 {
  let bytes = grpc.frame([1 as u8, 2 as u8]);
  if (bytes.len() != 7 || grpc.number(grpc.NotFound) != 5) { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Code>>

<<4 pub function is_grpc(req: HttpRequest): bool>>

<<5 function __unit(unit: i32, n: i64): Option[time.Duration]>>

<<6 pub function frame(message: u8[]): u8[]>>

<<7 function __percent(message: string): string>>

<<8 pub function response(messages: u8[][], code: Code, message: string): HttpResponse>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads and writes gRPC messages, status codes, and metadata over HTTP/2.

import "std/unicode";
// This module reads and writes gRPC messages, status codes, and metadata over HTTP/2.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
import "std/headers";
import "std/http";
import "std/string";
import "std/time";
```

### `3 pub enum Code`

```fern
<<3 pub enum Code>>=
@derive(cmp.Eq)
pub enum Code {
  OK,
  Cancelled,
  Unknown,
  InvalidArgument,
  DeadlineExceeded,
  NotFound,
  AlreadyExists,
  PermissionDenied,
  ResourceExhausted,
  FailedPrecondition,
  Aborted,
  OutOfRange,
  Unimplemented,
  Internal,
  Unavailable,
  DataLoss,
  Unauthenticated,
}

// The number of `code` in the `Grpc-Status` header.
// One arm for each code.
// fern-lint: allow cyclomatic-complexity
pub function number(code: Code): i32 {
  return match code {
    OK => 0,
    Cancelled => 1,
    Unknown => 2,
    InvalidArgument => 3,
    DeadlineExceeded => 4,
    NotFound => 5,
    AlreadyExists => 6,
    PermissionDenied => 7,
    ResourceExhausted => 8,
    FailedPrecondition => 9,
    Aborted => 10,
    OutOfRange => 11,
    Unimplemented => 12,
    Internal => 13,
    Unavailable => 14,
    DataLoss => 15,
    Unauthenticated => 16,
  };
}

// The code with the number `n`. gRPC reads each number that it does not know
// as Unknown.
// One arm for each code.
// fern-lint: allow cyclomatic-complexity
pub function code_of(n: i32): Code {
  return match n {
    0 => OK,
    1 => Cancelled,
    3 => InvalidArgument,
    4 => DeadlineExceeded,
    5 => NotFound,
    6 => AlreadyExists,
    7 => PermissionDenied,
    8 => ResourceExhausted,
    9 => FailedPrecondition,
    10 => Aborted,
    11 => OutOfRange,
    12 => Unimplemented,
    13 => Internal,
    14 => Unavailable,
    15 => DataLoss,
    16 => Unauthenticated,
    _ => Unknown,
  };
}
```

### `4 pub function is_grpc(req: HttpRequest): bool`

```fern
<<4 pub function is_grpc(req: HttpRequest): bool>>=
pub function is_grpc(req: HttpRequest): bool {
  match req.headers.get("content-type") {
    Some(ct) => {
      let lower = ct.to_lower();
      if lower == "application/grpc" {
        return true;
      }
      return lower.starts_with("application/grpc+") || lower.starts_with("application/grpc;");
    },
    None => {
      return false;
    }
  }
}

pub function timeout(h: HeaderMap): Option[time.Duration] {
  match h.get("grpc-timeout") {
    Some(v) => {
      let b = v.bytes();
      if b.len() < 2 || b.len() > 9 {
        return None;
      }
      let n = 0 as i64;
      let i = 0;
      while i < b.len() - 1 {
        let d = b[i] as i32;
        if d < 48 || d > 57 {
          return None;
        }
        n = n * (10 as i64) + (d - 48) as i64;
        i += 1;
      }
      return __unit(b[b.len() - 1] as i32, n);
    },
    None => {
      return None;
    }
  }
}
```

### `5 function __unit(unit: i32, n: i64): Option[time.Duration]`

```fern
<<5 function __unit(unit: i32, n: i64): Option[time.Duration]>>=
function __unit(unit: i32, n: i64): Option[time.Duration] {
  if unit == 72 {
    return Some(time.duration_nanos(n * (3600000000000 as i64)));
  }
  if unit == 77 {
    return Some(time.duration_nanos(n * (60000000000 as i64)));
  }
  if unit == 83 {
    return Some(time.duration_nanos(n * (1000000000 as i64)));
  }
  if unit == 109 {
    return Some(time.duration_nanos(n * (1000000 as i64)));
  }
  if unit == 117 {
    return Some(time.duration_nanos(n * (1000 as i64)));
  }
  if unit == 110 {
    return Some(time.duration_nanos(n));
  }
  return None;
}
```

### `6 pub function frame(message: u8[]): u8[]`

```fern
<<6 pub function frame(message: u8[]): u8[]>>=
pub function frame(message: u8[]): u8[] {
  let n = message.len();
  let head = [0 as u8, (n >> 24 & 255) as u8, (n >> 16 & 255) as u8, (n >> 8 & 255) as u8, (n & 255) as u8];
  return head.concat(message);
}

pub function next_message(buffered: u8[]): Result[Option[(u8[], u8[])], string] {
  if buffered.len() < 5 {
    return Ok(None);
  }
  if buffered[0] != 0 as u8 {
    return Err("compressed message");
  }
  if buffered[1] as i32 >= 128 {
    return Err("message length past 2 GiB");
  }
  let n = buffered[1] as i32 << 24 | buffered[2] as i32 << 16 | buffered[3] as i32 << 8 | buffered[4] as i32;
  if buffered.len() < 5 + n {
    return Ok(None);
  }
  let message: u8[] = [];
  let i = 5;
  while i < 5 + n {
    message = message.append(buffered[i]);
    i += 1;
  }
  let rest: u8[] = [];
  while i < buffered.len() {
    rest = rest.append(buffered[i]);
    i += 1;
  }
  return Ok(Some((message, rest)));
}

pub function headers(): HeaderMap {
  return headers.new().append("Content-Type", "application/grpc");
}

pub function status(code: Code, message: string): HeaderMap {
  let out = headers.new().append("Grpc-Status", number(code).to_string());
  if message.len() == 0 {
    return out;
  }
  return out.append("Grpc-Message", __percent(message));
}
```

### `7 function __percent(message: string): string`

```fern
<<7 function __percent(message: string): string>>=
function __percent(message: string): string {
  let out = "";
  for b in message.bytes() {
    let c = b as i32;
    if c == 37 || c < 32 || c > 126 {
      out = out + "%" + __hex_byte(c);
    } else {
      out += unsafe { string_from_bytes_unchecked([b]) };
    }
  }
  return out;
}

function __hex_byte(c: i32): string {
  let digits = "0123456789ABCDEF";
  return unsafe { string_from_bytes_unchecked([digits[c >> 4 & 15], digits[c & 15]]) };
}
```

### `8 pub function response(messages: u8[][], code: Code, message: string): HttpResponse`

```fern
<<8 pub function response(messages: u8[][], code: Code, message: string): HttpResponse>>=
pub function response(messages: u8[][], code: Code, message: string): HttpResponse {
  let body: u8[] = [];
  for m in messages {
    body = body.concat(frame(m));
  }
  return HttpResponse { status: 200, body: BodyBytes(body), headers: headers(), trailers: status(code, message), background: None };
}

pub function error(code: Code, message: string): HttpResponse {
  return response([], code, message);
}
```

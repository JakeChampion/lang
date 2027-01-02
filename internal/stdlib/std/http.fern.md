# HTTP requests and responses

This module parses HTTP/1.1 requests and constructs responses.

## Model

The request parser separates the message start, headers, and body rules. Response constructors provide status-specific values through one response representation.

## Contracts

Limits and frame rules determine how much input belongs to a message. Protocol errors retain a status and an explanation. A response can also come from a `ToResponse` implementation.

## Executable example

```fern test name=std-http-example
import "std/http";

function main(): i32 {
  if (!http.is_success(204) || http.is_success(404)) { return 1; }
  if (http.status_text(404) != "Not Found") { return 2; }
  if (!"PUT".is_http_idempotent_method() || "PUT".is_http_safe_method()) { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<method properties>>

<<3 pub function status_text(code: i32): string>>

<<4 function __http_response_typed(status: i32, body: string, ct: string): HttpResponse>>

<<5 pub function json(body: string): HttpResponse>>

<<6 pub trait ToResponse>>

<<7 pub function respond[E: ToResponse](result: Result[HttpResponse, E]): HttpResponse>>

<<8 pub struct HttpError>>

<<9 pub function (e: HttpError) message(): string>>

<<10 impl error.Error for HttpError>>

<<11 pub function fail(status: i32, detail: string): HttpError>>

<<12 impl ToResponse for HttpError>>

<<13 pub function (e: BodyError) message(): string>>

<<14 impl error.Error for BodyError>>

<<15 function __ended_early_status(fault: StreamFault): i32>>

<<16 pub function body_json[T: json.FromJson](req: HttpRequest): Result[T, BodyError]>>

<<17 function __media_type_is_json(ct: string): bool>>

<<18 pub function path_segments(path: string): string[]>>

<<19 function __find_crlf(buf: u8[], from: i32, end: i32): Option[i32]>>

<<20 pub struct HttpLimits>>

<<21 pub function limits(): HttpLimits>>

<<22 const NOT_TCHAR: u8[]>>

<<23 function __is_token(buf: u8[], from: i32, end: i32): bool>>

<<24 function __crlf_terminated(buf: u8[], from: i32, end: i32): bool>>

<<25 pub function header_block_complete(buf: u8[], from: i32, limits: HttpLimits): bool>>

<<26 function __find_crlf_crlf(buf: u8[], from: i32, end: i32): Option[i32]>>

<<27 pub enum BodyFraming>>

<<28 function __http_body_framing(h: HeaderMap, fields: __Fields): Result[BodyFraming, i32]>>

<<29 function __chunk_size_line(buf: u8[], at: i32, budget: i32, room: i32): (__Scan, i32, i32)>>

<<30 function __chunked_trailers(buf: u8[], at: i32, budget: i32, spans: i32[], fields: i32): (__Scan, i32, i32[], ...>>

<<31 pub struct ChunkDecoder>>

<<32 pub function chunk_decoder(limits: HttpLimits): ChunkDecoder>>

<<33 function __chunk_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[])>>

<<34 pub function parse_request_bytes(buf: u8[]): Result[HttpRequest, RequestParseError]>>

<<35 pub struct HttpFramed>>

<<36 function __expectation(h: HeaderMap, slot: __Slot): __Expectation>>

<<37 pub function parse_request_framed(buf: u8[]): HttpFraming>>

<<38 function __framed_new(head: __Head, body: u8[], trailers: HeaderMap, len: i32, fields: string): HttpFramed>>

<<39 pub struct HttpHead>>

<<40 pub function parse_request_head_from(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest): Htt...>>

<<41 struct __Head>>

<<42 function __request_head(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest, fields: string): Result[__Head, __Unread]>>

<<43 pub function request_target(method: string, target: string): Result[string, i32]>>

<<44 function __target_path(buf: u8[], from: i32, end: i32, options: bool, prev: string): Result[string, i32]>>

<<45 enum __Target>>

<<46 function __target_start(buf: u8[], from: i32, end: i32, options: bool): __Target>>

<<47 function __plain_path(buf: [u8], from: i32, end: i32): bool>>

<<48 function __version_refused(buf: u8[], from: i32, end: i32): Option[i32]>>

<<49 pub function parse_request(buf: string): Result[HttpRequest, RequestParseError]>>

<<50 function __http_reason(code: i32): string>>

<<51 pub function serialize_response(resp: HttpResponse): string>>

<<52 function __push_head(b: usize, resp: HttpResponse): ()>>

<<53 pub function request(method: string, path: string): HttpRequest>>

<<54 function __query_of(path: string): string>>

<<55 pub function (r: HttpRequest) body_stream(): ByteStream>>

<<56 function __whole_body(s: ByteStream): (u8[], ByteStream)>>

<<57 pub function (r: HttpRequest) body_bytes(): u8[]>>

<<58 function __declared_length(h: HeaderMap): i32>>

<<59 pub function (r: HttpResponse) body_text_lossy(): string>>

<<60 function __chunks_joined(producer: ChunkProducer): u8[]>>

<<61 pub function (r: HttpResponse) body_len(): i32>>

<<62 function __file_ranges_read(path: string, ranges: i64[], seams: u8[][]): Option[u8[]]>>

<<63 pub function file_ranges_ok(ranges: i64[], seams: u8[][]): bool>>

<<64 function __read_span(r: Reader, offset: i64, len: i64): Option[u8[]]>>

<<65 pub function bytes(status: i32, bs: u8[]): HttpResponse>>

<<66 function __no_trailers(): HeaderMap>>

<<67 pub function chunks_idle(status: i32, next: (i32)>>

<<68 pub struct HttpResponseFramed>>

<<69 pub function parse_response_framed(buf: u8[], method: string, eof: bool, limits: HttpLimits): HttpR...>>

<<70 function __response_head_refused(buf: u8[], from: i32, shape: __Shape): Option[i32]>>

<<71 pub function hop_by_hop(name: string): bool>>

<<72 function __lists_token(value: string, want: string): bool>>

<<73 pub function (r: HttpResponse) body_text(): Result[string, BodyError]>>

<<74 function __str_is_token(s: string): bool>>

<<75 pub function method_idempotent(method: string): bool>>
```


### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/builder";
import "std/number_parse";
import "std/time";
import "core/map";
import "std/string";
import "std/headers";
import "std/io_buffered" as io_buffered;
import "std/json";
import "std/stream";
import "core/error";
import "std/platform";
import "std/url";
import "std/utf8" as utf8;
import "core/cmp";
```

### `3 pub function status_text(code: i32): string`

```fern
<<3 pub function status_text(code: i32): string>>=
pub function status_text(code: i32): string {
  let codes: i32[] = [
    100, 101, 200, 201, 202, 203, 204, 205, 206, 300, 301, 302, 303, 304, 305, 307, 308,
    400, 401, 402, 403, 404, 405, 406, 407, 408, 409, 410, 411, 412, 413, 414, 415, 416, 417, 418, 421, 422, 425, 426, 428, 429, 431,
    500, 501, 502, 503, 504, 505, 511,
  ];
  let phrases: string[] = [
    "Continue", "Switching Protocols", "OK", "Created", "Accepted", "Non-Authoritative Information", "No Content", "Reset Content", "Partial Content", "Multiple Choices", "Moved Permanently", "Found", "See Other", "Not Modified", "Use Proxy", "Temporary Redirect", "Permanent Redirect",
    "Bad Request", "Unauthorized", "Payment Required", "Forbidden", "Not Found", "Method Not Allowed", "Not Acceptable", "Proxy Authentication Required", "Request Timeout", "Conflict", "Gone", "Length Required", "Precondition Failed", "Payload Too Large", "URI Too Long", "Unsupported Media Type", "Range Not Satisfiable", "Expectation Failed", "I'm a teapot", "Misdirected Request", "Unprocessable Entity", "Too Early", "Upgrade Required", "Precondition Required", "Too Many Requests", "Request Header Fields Too Large",
    "Internal Server Error", "Not Implemented", "Bad Gateway", "Service Unavailable", "Gateway Timeout", "HTTP Version Not Supported", "Network Authentication Required",
  ];
  let i = 0;
  while i < codes.len() {
    if codes[i] == code {
      return phrases[i];
    }
    i += 1;
  }
  ""
}

pub function is_valid_http_status(code: i32): bool {
  code >= 100 && code <= 599
}

pub function is_informational(code: i32): bool {
  code >= 100 && code <= 199
}

pub function is_success(code: i32): bool {
  code >= 200 && code <= 299
}

pub function is_redirect(code: i32): bool {
  code >= 300 && code <= 399
}

pub function is_client_error(code: i32): bool {
  code >= 400 && code <= 499
}

pub function is_server_error(code: i32): bool {
  code >= 500 && code <= 599
}

pub function is_error(code: i32): bool {
  code >= 400 && code <= 599
}

pub function ok(body: string): HttpResponse {
  HttpResponse { status: 200, body: BodyText(body), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function text(status: i32, body: string): HttpResponse {
  HttpResponse { status: status, body: BodyText(body), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function not_found(): HttpResponse {
  HttpResponse { status: 404, body: BodyText("Not Found"), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function bad_request(body: string): HttpResponse {
  HttpResponse { status: 400, body: BodyText(body), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function internal_error(body: string): HttpResponse {
  HttpResponse { status: 500, body: BodyText(body), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function redirect(location: string): HttpResponse {
  let h = headers.new();
  h = h.set("Location", location);
  HttpResponse { status: 302, body: BodyText(location), headers: h, trailers: headers.new(), background: None }
}

pub function no_content(): HttpResponse {
  HttpResponse { status: 204, body: BodyText(""), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function created(body: string): HttpResponse {
  HttpResponse { status: 201, body: BodyText(body), headers: headers.new(), trailers: headers.new(), background: None }
}
```

### `4 function __http_response_typed(status: i32, body: string, ct: string): HttpResponse`

```fern
<<4 function __http_response_typed(status: i32, body: string, ct: string): HttpResponse>>=
function __http_response_typed(status: i32, body: string, ct: string): HttpResponse {
  let h = headers.new();
  h = h.set("Content-Type", ct);
  HttpResponse { status: status, body: BodyText(body), headers: h, trailers: headers.new(), background: None }
}
```

### `5 pub function json(body: string): HttpResponse`

```fern
<<5 pub function json(body: string): HttpResponse>>=
pub function json(body: string): HttpResponse {
  __http_response_typed(200, body, "application/json")
}

pub function json_status(status: i32, body: string): HttpResponse {
  __http_response_typed(status, body, "application/json")
}

pub function json_of[T: json.Json](v: T): HttpResponse {
  __http_response_typed(200, v.to_json(), "application/json")
}

pub function json_of_status[T: json.Json](status: i32, v: T): HttpResponse {
  __http_response_typed(status, v.to_json(), "application/json")
}

pub function html(body: string): HttpResponse {
  __http_response_typed(200, body, "text/html; charset=utf-8")
}

pub function plain(body: string): HttpResponse {
  __http_response_typed(200, body, "text/plain; charset=utf-8")
}
```

### `6 pub trait ToResponse`

```fern
<<6 pub trait ToResponse>>=
pub trait ToResponse {
  function (self: Self) to_response(): HttpResponse;
}
```

### `7 pub function respond[E: ToResponse](result: Result[HttpResponse, E]): HttpResponse`

```fern
<<7 pub function respond[E: ToResponse](result: Result[HttpResponse, E]): HttpResponse>>=
pub function respond[E: ToResponse](result: Result[HttpResponse, E]): HttpResponse {
  match result {
    Ok(r) => {
      return r;
    },
    Err(e) => {
      return e.to_response();
    }
  }
}

pub function respond_with[S, E: ToResponse](pair: (S, Result[HttpResponse, E])): (S, HttpResponse) {
  (pair.0, respond(pair.1))
}

pub function respond_error(result: Result[HttpResponse, dyn error.Error], plat: platform.Platform): HttpResponse {
  match result {
    Ok(r) => {
      return r;
    },
    Err(e) => {
      plat.log("handler error: " + e.message());
      return problem(500, "", "");
    }
  }
}

pub function respond_error_with[S](pair: (S, Result[HttpResponse, dyn error.Error]), plat: platform.Platform): (S, HttpResponse) {
  (pair.0, respond_error(pair.1, plat))
}

pub function problem(status: i32, title: string, detail: string): HttpResponse {
  let t = title;
  if t.len() == 0 {
    t = status_text(status);
  }
  let body = "{\"type\":\"about:blank\",\"title\":\"" + json.escape(t) + "\",\"status\":" + status.to_string();
  if detail.len() > 0 {
    body = body + ",\"detail\":\"" + json.escape(detail) + "\"";
  }
  __http_response_typed(status, body + "}", "application/problem+json")
}
```

### `8 pub struct HttpError`

```fern
<<8 pub struct HttpError>>=
pub struct HttpError { status: i32, title: string, detail: string }
```

### `9 pub function (e: HttpError) message(): string`

```fern
<<9 pub function (e: HttpError) message(): string>>=
pub function (e: HttpError) message(): string {
  let title = e.title;
  if title.len() == 0 {
    title = status_text(e.status);
  }
  if e.detail.len() > 0 {
    return title + ": " + e.detail;
  }
  title
}

pub function (e: HttpError) to_string(): string {
  e.message()
}
```

### `10 impl error.Error for HttpError`

```fern
<<10 impl error.Error for HttpError>>=
impl error.Error for HttpError {}

impl cmp.Display for HttpError {}
```

### `11 pub function fail(status: i32, detail: string): HttpError`

```fern
<<11 pub function fail(status: i32, detail: string): HttpError>>=
pub function fail(status: i32, detail: string): HttpError {
  HttpError { status: status, title: status_text(status), detail: detail }
}
```

### `12 impl ToResponse for HttpError`

```fern
<<12 impl ToResponse for HttpError>>=
impl ToResponse for HttpError {
  function (self: HttpError) to_response(): HttpResponse {
    problem(self.status, self.title, self.detail)
  }
}

impl ToResponse for json.JsonError {
  function (self: json.JsonError) to_response(): HttpResponse {
    problem(400, "Malformed JSON", self.message + " at line " + self.line.to_string() + ", column " + self.col.to_string())
  }
}

impl ToResponse for string {
  function (self: string) to_response(): HttpResponse {
    problem(500, "", "")
  }
}

pub enum BodyError {
  UnsupportedMediaType(string),
  MalformedJson(json.JsonError),
  WrongShape(string),
  NotUtf8,
  EndedEarly(StreamFault),
}
```

### `13 pub function (e: BodyError) message(): string`

```fern
<<13 pub function (e: BodyError) message(): string>>=
pub function (e: BodyError) message(): string {
  match e {
    UnsupportedMediaType(ct) => {
      if ct.len() == 0 {
        return "expected a Content-Type of application/json";
      }
      return "expected application/json, got " + ct;
    },
    MalformedJson(why) => {
      return why.to_string();
    },
    WrongShape(why) => {
      return why;
    },
    NotUtf8 => {
      return "body is not valid UTF-8";
    },
    EndedEarly(fault) => {
      return fault.message();
    }
  }
}

pub function (e: BodyError) to_string(): string {
  e.message()
}
```

### `14 impl error.Error for BodyError`

```fern
<<14 impl error.Error for BodyError>>=
impl error.Error for BodyError {}

impl cmp.Display for BodyError {}

impl ToResponse for BodyError {
  function (self: BodyError) to_response(): HttpResponse {
    match self {
      NotUtf8 => {
        return problem(400, "", "body is not valid UTF-8");
      },
      EndedEarly(fault) => {
        return problem(__ended_early_status(fault), "", fault.message());
      },
      UnsupportedMediaType(ct) => {
        if ct.len() == 0 {
          return problem(415, "", "expected a Content-Type of application/json");
        }
        return problem(415, "", "expected application/json, got " + ct);
      },
      MalformedJson(e) => {
        return problem(400, "Malformed JSON", e.to_string());
      },
      WrongShape(why) => {
        return problem(422, "", why);
      }
    }
  }
}
```

### `15 function __ended_early_status(fault: StreamFault): i32`

```fern
<<15 function __ended_early_status(fault: StreamFault): i32>>=
function __ended_early_status(fault: StreamFault): i32 {
  match fault {
    StreamTooLarge => {
      return 413;
    },
    StreamFramingTooLarge => {
      return 431;
    },
    StreamTimeout => {
      return 408;
    },
    StreamMalformed => {
      return 400;
    },
    StreamCutShort => {
      return 400;
    },
    StreamCancelled => {
      return 500;
    }
  }
}
```

### `16 pub function body_json[T: json.FromJson](req: HttpRequest): Result[T, BodyError]`

```fern
<<16 pub function body_json[T: json.FromJson](req: HttpRequest): Result[T, BodyError]>>=
pub function body_json[T: json.FromJson](req: HttpRequest): Result[T, BodyError] {
  match req.headers.get("content-type") {
    Some(ct) => {
      if !__media_type_is_json(ct) {
        return Err(UnsupportedMediaType(ct));
      }
    },
    None => {
      return Err(UnsupportedMediaType(""));
    }
  }
  let text = req.body_text()?;
  match json.parse(text) {
    Ok(v) => {
      match T.from_json_value(v) {
        Ok(t) => {
          return Ok(t);
        },
        Err(why) => {
          return Err(WrongShape(why.to_string()));
        }
      }
    },
    Err(e) => {
      return Err(MalformedJson(e));
    }
  }
}
```

### `17 function __media_type_is_json(ct: string): bool`

```fern
<<17 function __media_type_is_json(ct: string): bool>>=
function __media_type_is_json(ct: string): bool {
  let mt = ct;
  if let Some(semi) = ct.index_of(";") {
    mt = slice_unchecked(ct, 0, semi) + "";
  }
  mt = mt.trim();
  if mt.len() == 16 && mt.starts_with_ci("application/json") {
    return true;
  }
  mt.ends_with_ci("+json")
}
```

### `18 pub function path_segments(path: string): string[]`

```fern
<<18 pub function path_segments(path: string): string[]>>=
pub function path_segments(path: string): string[] {
  let n = path.len();
  if let Some(q) = path.index_of("?") {
    n = q;
  }
  let out: string[] = [];
  let i = 0;
  while i < n {
    while i < n && path[i] == 47 {
      i += 1;
    }
    if i >= n {
      return out;
    }
    let start = i;
    while i < n && path[i] != 47 {
      i += 1;
    }
    out = out.append(slice_unchecked(path, start, i) + "");
  }
  out
}

pub function url_path_only(path: string): string {
  let Some(q) = path.index_of("?") else {
    return path;
  };
  slice_unchecked(path, 0, q) + ""
}

pub function user_agent_is_bot(ua: string): bool {
  if ua.contains_ci("bot") {
    return true;
  }
  if ua.contains_ci("crawler") {
    return true;
  }
  if ua.contains_ci("spider") {
    return true;
  }
  if ua.contains_ci("slurp") {
    return true;
  }
  false
}

pub function header_value(block: string, key: string): Option[string] {
  let bs = block.bytes();
  match __parse_header_bytes(bs, 0, bs.len(), limits().header_fields, headers.new()) {
    Ok(h) => {
      return h.get(key);
    },
    Err(_) => {
      return None;
    }
  }
}
```

### `19 function __find_crlf(buf: u8[], from: i32, end: i32): Option[i32]`

```fern
<<19 function __find_crlf(buf: u8[], from: i32, end: i32): Option[i32]>>=
function __find_crlf(buf: u8[], from: i32, end: i32): Option[i32] {
  let i = __memchr_bytes(buf, 13, from);
  while i >= 0 && i + 1 < end {
    if buf[i + 1] == 10 as u8 {
      return Some(i);
    }
    i = __memchr_bytes(buf, 13, i + 1);
  }
  None
}

function __find_byte(buf: u8[], from: i32, end: i32, b: u8): Option[i32] {
  let i = __memchr_bytes(buf, b as i32, from);
  if i >= 0 && i < end {
    return Some(i);
  }
  None
}

function __line_end(buf: u8[], from: i32, end: i32): Option[i32] {
  let cr = __memchr_bytes(buf, 13, from);
  if cr < 0 || cr >= end {
    return Some(end);
  }
  if cr + 1 >= end || buf[cr + 1] != 10 as u8 {
    return None;
  }
  Some(cr)
}

function __bytes_string(buf: u8[], from: i32, end: i32): string {
  unsafe {
    return string_from_bytes_range_unchecked(buf, from, end);
  }
}

function __shared_string(buf: u8[], from: i32, end: i32, prev: string): string {
  if prev.len() == end - from && __bytes_are(buf, from, prev) {
    return prev;
  }
  __bytes_string(buf, from, end)
}
```

### `20 pub struct HttpLimits`

```fern
<<20 pub struct HttpLimits>>=
pub struct HttpLimits { request_line: i32, header_bytes: i32, header_fields: i32, body: i32 }
```

### `21 pub function limits(): HttpLimits`

```fern
<<21 pub function limits(): HttpLimits>>=
pub function limits(): HttpLimits {
  HttpLimits { request_line: 8192, header_bytes: 32768, header_fields: 100, body: 1048576 }
}

pub function request_bytes_cap(limits: HttpLimits): i32 {
  limits.header_bytes + 4 + limits.body + limits.header_bytes
}
```

### `22 const NOT_TCHAR: u8[]`

```fern
<<22 const NOT_TCHAR: u8[]>>=
const NOT_TCHAR: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 0u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 0u8, 0u8, 1u8, 0u8, 0u8, 1u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
];

const NOT_LOWER_TCHAR: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 0u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 0u8, 0u8, 1u8, 0u8, 0u8, 1u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 1u8, 0u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
];

const FIELD_CTL: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 0u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8,
];

const CR_LF: u8[] = [
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 0u8, 1u8,
];

const HTTP_SLASH: u8[] = [72u8, 84u8, 84u8, 80u8, 47u8];
```

### `23 function __is_token(buf: u8[], from: i32, end: i32): bool`

```fern
<<23 function __is_token(buf: u8[], from: i32, end: i32): bool>>=
function __is_token(buf: u8[], from: i32, end: i32): bool {
  end > from && __token_end(buf, from, end) == end
}

function __token_is(s: string, want: string): bool {
  __token_at(s, 0, s.len(), want)
}

function __token_at(s: string, from: i32, end: i32, want: string): bool {
  while from < end && __is_ows(s[from]) {
    from += 1;
  }
  while end > from && __is_ows(s[end - 1]) {
    end -= 1;
  }
  if end - from != want.len() {
    return false;
  }
  let i = 0;
  while i < want.len() {
    if __ascii_lower(s[from + i]) != __ascii_lower(want[i]) {
      return false;
    }
    i += 1;
  }
  true
}

function __is_ows(b: u8): bool {
  b == 32 as u8 || b == 9 as u8
}

function __ascii_lower(b: u8): i32 {
  let v = b as i32;
  if v >= 65 && v <= 90 {
    return v + 32;
  }
  v
}

function __field_value(buf: u8[], from: i32, end: i32, prev: HeaderMap, at: i32): Option[string] {
  while from < end && __is_ows(buf[from]) {
    from += 1;
  }
  while end > from && __is_ows(buf[end - 1]) {
    end -= 1;
  }
  if at >= 0 && prev.values[at].len() == end - from && __bytes_are(buf, from, prev.values[at]) {
    return Some(prev.values[at]);
  }
  if __scan_set_bytes(buf, from, FIELD_CTL) < end {
    return None;
  }
  let v = __bytes_string(buf, from, end);
  if !utf8.is_valid(v) {
    return None;
  }
  Some(v)
}

function __parse_header_bytes(buf: u8[], from: i32, end: i32, fields: i32, prev: HeaderMap): Result[HeaderMap, i32] {
  let h = headers.new();
  let same = true;
  let count = 0;
  let at = from;
  while at < end {
    let split = __field_line(buf, at, end);
    let col = split.0;
    let e = split.1;
    if col < 0 {
      return Err(400);
    }
    count += 1;
    if count > fields {
      return Err(431);
    }
    let i = count - 1;
    if same && i >= prev.names.len() {
      if i > 0 {
        h = __leading_fields(prev, i);
      }
      same = false;
    }
    let at_prev = -1;
    if same {
      at_prev = i;
    }
    match __field_value(buf, col + 1, e, prev, at_prev) {
      Some(v) => {
        if same {
          let name = __shared_string(buf, at, col, prev.names[i]);
          same = name == prev.names[i] && v == prev.values[i];
          if !same {
            h = __leading_fields(prev, i).append(name, v);
          }
        } else {
          h = h.append(__bytes_string(buf, at, col), v);
        }
      },
      None => {
        return Err(400);
      }
    }
    at = e + 2;
  }
  if same && count == prev.names.len() {
    return Ok(prev);
  }
  if same {
    return Ok(__leading_fields(prev, count));
  }
  Ok(h)
}

function __field_line(buf: u8[], at: i32, end: i32): (i32, i32) {
  let col = __token_end(buf, at, end);
  if col == at || col >= end || buf[col] != 58 as u8 {
    return (-1, end);
  }
  let Some(e) = __line_end(buf, col + 1, end) else {
    return (-1, end);
  };
  (col, e)
}

function __leading_fields(h: HeaderMap, n: i32): HeaderMap {
  let out = headers.new();
  let i = 0;
  while i < n {
    out = out.append(h.names[i], h.values[i]);
    i += 1;
  }
  out
}
```

### `24 function __crlf_terminated(buf: u8[], from: i32, end: i32): bool`

```fern
<<24 function __crlf_terminated(buf: u8[], from: i32, end: i32): bool>>=
function __crlf_terminated(buf: u8[], from: i32, end: i32): bool {
  let i = from;
  while true {
    let cr = __memchr_bytes(buf, 13, i);
    let lf = __memchr_bytes(buf, 10, i);
    if cr < 0 || cr >= end {
      return lf < 0 || lf >= end;
    }
    if lf >= 0 && lf < cr {
      return false;
    }
    if cr + 1 < buf.len() && buf[cr + 1] != 10 as u8 {
      return false;
    }
    i = cr + 2;
  }
}

// Where a CRLF of a head is: at an offset, not in the bytes that are here, or
// past the limit.
@derive(cmp.Eq)
struct __Mark { at: i32 }

const NOT_SEEN: __Mark = __Mark { at: -1 };

const PAST_LIMIT: __Mark = __Mark { at: -2 };

function (m: __Mark) offset(): Option[i32] {
  if m.at < 0 { None } else { Some(m.at) }
}

// `line` is the CRLF that ends the first line, and `head` is the CRLF before
// the empty line. `bare` tells of a CR or an LF that is not part of a CRLF.
struct __Shape { line: __Mark, head: __Mark, bare: bool }

function __head_shape(buf: u8[], from: i32, limits: HttpLimits): __Shape {
  let n = buf.len();
  let line_limit = from + limits.request_line + 2;
  let block_limit = from + limits.header_bytes + 4;
  let end = n;
  if block_limit < end {
    end = block_limit;
  }
  let first_crlf = NOT_SEEN;
  let headers_end = NOT_SEEN;
  let bare = false;
  let line = from;
  let after_crlf = false;
  let i = from;
  let p = __scan_set_bytes(buf, i, CR_LF);
  let kind = __line_break(buf, p, end);
  while kind != NoBreak {
    if kind == BareByte {
      bare = true;
      after_crlf = false;
      i = p + 1;
      line = i;
    } else {
      if first_crlf == NOT_SEEN {
        first_crlf = __within(p, p + 1, line_limit);
      }
      if p == line && after_crlf {
        headers_end = __within(p - 2, p + 1, block_limit);
        break;
      }
      after_crlf = true;
      i = p + 2;
      line = i;
    }
    p = __scan_set_bytes(buf, i, CR_LF);
    kind = __line_break(buf, p, end);
  }
  if first_crlf == NOT_SEEN {
    first_crlf = __line_end_past(buf, i, end, line_limit);
  }
  if headers_end == NOT_SEEN && n >= block_limit {
    headers_end = PAST_LIMIT;
  }
  __Shape { line: first_crlf, head: headers_end, bare: bare }
}

// What the CR or the LF at an offset is.
@derive(cmp.Eq)
enum __LineBreak { LineEnd, BareByte, NoBreak }

function __line_break(buf: u8[], p: i32, end: i32): __LineBreak {
  if p >= end {
    return NoBreak;
  }
  if buf[p] == 10 as u8 || p + 1 < buf.len() && buf[p + 1] != 10 as u8 {
    return BareByte;
  }
  if p + 1 >= buf.len() {
    return NoBreak;
  }
  LineEnd
}

function __within(at: i32, last: i32, limit: i32): __Mark {
  if last >= limit {
    return PAST_LIMIT;
  }
  __Mark { at: at }
}

function __line_end_past(buf: u8[], i: i32, end: i32, line_limit: i32): __Mark {
  let n = buf.len();
  if line_limit > end && end < n {
    let to = n;
    if line_limit < to {
      to = line_limit;
    }
    if let Some(at) = __find_crlf(buf, i, to) {
      return __Mark { at: at };
    }
  }
  if n >= line_limit {
    return PAST_LIMIT;
  }
  NOT_SEEN
}
```

### `25 pub function header_block_complete(buf: u8[], from: i32, limits: HttpLimits): bool`

```fern
<<25 pub function header_block_complete(buf: u8[], from: i32, limits: HttpLimits): bool>>=
pub function header_block_complete(buf: u8[], from: i32, limits: HttpLimits): bool {
  from = __past_empty_line(buf, from);
  let end = buf.len();
  if from + limits.header_bytes + 4 < end {
    end = from + limits.header_bytes + 4;
  }
  __find_crlf_crlf(buf, from, end).is_some()
}
```

### `26 function __find_crlf_crlf(buf: u8[], from: i32, end: i32): Option[i32]`

```fern
<<26 function __find_crlf_crlf(buf: u8[], from: i32, end: i32): Option[i32]>>=
function __find_crlf_crlf(buf: u8[], from: i32, end: i32): Option[i32] {
  let i = __memchr_bytes(buf, 13, from);
  while i >= 0 && i + 3 < end {
    if buf[i + 1] == 10 as u8 && buf[i + 2] == 13 as u8 && buf[i + 3] == 10 as u8 {
      return Some(i);
    }
    i = __memchr_bytes(buf, 13, i + 1);
  }
  None
}

function __field_at(h: HeaderMap, key: string, from: i32): Option[i32] {
  let i = from;
  while i < h.names.len() {
    if h.names[i].len() == key.len() && h.names[i].eq_ignore_ascii_case(key) {
      return Some(i);
    }
    i += 1;
  }
  None
}

// Where a field is in a header map: at an index, absent, or more than once.
@derive(cmp.Eq)
struct __Slot { at: i32 }

const ABSENT: __Slot = __Slot { at: -1 };

const REPEATED: __Slot = __Slot { at: -2 };

// The index of a field that is there one time.
function (s: __Slot) index(): Option[i32] {
  if s.at < 0 { None } else { Some(s.at) }
}

// The fields that decide how a message is read. `expect` and `connection` can
// be there more than once, and hold the first index.
struct __Fields { length: __Slot, coding: __Slot, host: __Slot, expect: __Slot, connection: __Slot }

function __fields_of(h: HeaderMap): __Fields {
  let cl = ABSENT;
  let te = ABSENT;
  let host = ABSENT;
  let expect = ABSENT;
  let conn = ABSENT;
  let i = 0;
  while i < h.names.len() {
    match __field_kind(h.names[i]) {
      LengthField => {
        cl = __once(cl, i);
      },
      CodingField => {
        te = __once(te, i);
      },
      HostField => {
        host = __once(host, i);
      },
      ExpectField => {
        if expect == ABSENT {
          expect = __Slot { at: i };
        }
      },
      ConnectionField => {
        if conn == ABSENT {
          conn = __Slot { at: i };
        }
      },
      OtherField => {}
    }
    i += 1;
  }
  __Fields { length: cl, coding: te, host: host, expect: expect, connection: conn }
}

function __once(slot: __Slot, i: i32): __Slot {
  if slot == ABSENT { __Slot { at: i } } else { REPEATED }
}

@derive(cmp.Eq)
enum __FieldKind { OtherField, HostField, ExpectField, ConnectionField, LengthField, CodingField }

function __field_kind(name: string): __FieldKind {
  let n = name.len();
  if n == 4 {
    return __kind_if(name, "host", HostField);
  }
  if n == 6 {
    return __kind_if(name, "expect", ExpectField);
  }
  if n == 10 {
    return __kind_if(name, "connection", ConnectionField);
  }
  if n == 14 {
    return __kind_if(name, "content-length", LengthField);
  }
  if n == 17 {
    return __kind_if(name, "transfer-encoding", CodingField);
  }
  OtherField
}

function __kind_if(name: string, want: string, kind: __FieldKind): __FieldKind {
  if name.eq_ignore_ascii_case(want) {
    return kind;
  }
  OtherField
}

function __http_content_length(h: HeaderMap, slot: __Slot): Option[i32] {
  if slot == ABSENT {
    return Some(0);
  }
  let Some(at) = slot.index() else {
    return None;
  };
  let value = h.values[at];
  if value.len() == 0 {
    return None;
  }
  let acc = 0;
  let i = 0;
  while i < value.len() {
    let b = value[i] as i32;
    if b < 48 || b > 57 {
      return None;
    }
    let digit = b - 48;
    if acc > 214748364 || acc == 214748364 && digit > 7 {
      return None;
    }
    acc = acc * 10 + digit;
    i += 1;
  }
  Some(acc)
}
```

### `27 pub enum BodyFraming`

```fern
<<27 pub enum BodyFraming>>=
// How the body of a request ends: after this many bytes, or at the last chunk.
pub enum BodyFraming { Length(i32), Chunked }
```

### `28 function __http_body_framing(h: HeaderMap, fields: __Fields): Result[BodyFraming, i32]`

```fern
<<28 function __http_body_framing(h: HeaderMap, fields: __Fields): Result[BodyFraming, i32]>>=
function __http_body_framing(h: HeaderMap, fields: __Fields): Result[BodyFraming, i32] {
  if fields.coding == ABSENT {
    match __http_content_length(h, fields.length) {
      Some(n) => {
        return Ok(Length(n));
      },
      None => {
        return Err(400);
      }
    }
  }
  if fields.length != ABSENT {
    return Err(400);
  }
  let Some(te) = fields.coding.index() else {
    return Err(400);
  };
  let codings = h.values[te].split(",");
  if !__token_is(codings[codings.len() - 1], "chunked") {
    return Err(400);
  }
  let i = 0;
  while i + 1 < codings.len() {
    if __token_is(codings[i], "chunked") {
      return Err(400);
    }
    i += 1;
  }
  if codings.len() > 1 {
    return Err(501);
  }
  Ok(Chunked)
}

function __host_ok(h: HeaderMap, slot: __Slot, version: string): bool {
  if slot == ABSENT {
    return version != "HTTP/1.1";
  }
  let Some(at) = slot.index() else {
    return false;
  };
  let host = h.values[at];
  let i = 0;
  while i < host.len() {
    let b = host[i] as i32;
    if b < 33 || b > 126 {
      return false;
    }
    i += 1;
  }
  true
}

function __hex_digit(b: u8): Option[i32] {
  if b >= 48 as u8 && b <= 57 as u8 {
    return Some(b as i32 - 48);
  }
  if b >= 97 as u8 && b <= 102 as u8 {
    return Some(b as i32 - 87);
  }
  if b >= 65 as u8 && b <= 70 as u8 {
    return Some(b as i32 - 55);
  }
  None
}

// What a read of a part of a message found: the whole part, too few bytes, or
// a fault with the status that answers it.
@derive(cmp.Eq)
enum __Scan { ScanDone, ScanShort, ScanRefused(i32) }

function __chunked_walk(buf: u8[], from: i32, limits: HttpLimits): (__Scan, i32, i32[], HeaderMap) {
  let n = buf.len();
  let at = from;
  let budget = limits.header_bytes;
  let room = limits.body;
  let spans: i32[] = [];
  let none = headers.new();
  while true {
    let line: (__Scan, i32, i32) = __chunk_size_line(buf, at, budget, room);
    if line.0 != ScanDone {
      return (line.0, 0, spans, none);
    }
    let data = line.1 + 2;
    let size = line.2;
    budget = budget - (data - at) - 2;
    if budget < 0 {
      return (ScanRefused(431), 0, spans, none);
    }
    if size == 0 {
      return __chunked_trailers(buf, data, budget + 2, spans, limits.header_fields);
    }
    let crlf = __crlf_at(buf, data + size);
    if crlf != ScanDone {
      return (crlf, 0, spans, none);
    }
    spans = spans.append(data).append(size);
    room -= size;
    at = data + size + 2;
  }
}

function __crlf_at(buf: u8[], at: i32): __Scan {
  let n = buf.len();
  if at < n && buf[at] != 13 as u8 {
    return ScanRefused(400);
  }
  if at + 1 < n && buf[at + 1] != 10 as u8 {
    return ScanRefused(400);
  }
  if at + 2 > n {
    return ScanShort;
  }
  ScanDone
}
```

### `29 function __chunk_size_line(buf: u8[], at: i32, budget: i32, room: i32): (__Scan, i32, i32)`

```fern
<<29 function __chunk_size_line(buf: u8[], at: i32, budget: i32, room: i32): (__Scan, i32, i32)>>=
function __chunk_size_line(buf: u8[], at: i32, budget: i32, room: i32): (__Scan, i32, i32) {
  let n = buf.len();
  let limit = at + budget;
  if limit > n {
    limit = n;
  }
  let found = __find_crlf(buf, at, limit);
  if !__crlf_terminated(buf, at, found.unwrap_or(limit)) {
    return (ScanRefused(400), 0, 0);
  }
  let Some(crlf) = found else {
    if n >= at + budget {
      return (ScanRefused(431), 0, 0);
    }
    return (ScanShort, 0, 0);
  };
  let size: (__Scan, i32, i32) = __chunk_size(buf, at, crlf, room);
  if size.0 != ScanDone {
    return (size.0, 0, 0);
  }
  if !__chunk_exts_ok(buf, size.2, crlf) {
    return (ScanRefused(400), 0, 0);
  }
  (ScanDone, crlf, size.1)
}

function __chunk_size(buf: u8[], at: i32, end: i32, room: i32): (__Scan, i32, i32) {
  let size = 0;
  let i = at;
  while i < end {
    let Some(d) = __hex_digit(buf[i]) else {
      break;
    };
    if size * 16 + d > room {
      return (ScanRefused(413), 0, i);
    }
    size = size * 16 + d;
    i += 1;
  }
  if i == at {
    return (ScanRefused(400), 0, i);
  }
  (ScanDone, size, i)
}

function __chunk_exts_ok(buf: u8[], from: i32, end: i32): bool {
  let i = from;
  while i < end {
    let semi = __bws_end(buf, i, end);
    if semi >= end || buf[semi] != 59 as u8 {
      return false;
    }
    i = __bws_end(buf, semi + 1, end);
    let name_end = __token_end(buf, i, end);
    if name_end == i {
      return false;
    }
    i = name_end;
    let eq = __bws_end(buf, name_end, end);
    if eq < end && buf[eq] == 61 as u8 {
      let Some(value_end) = __chunk_ext_val_end(buf, __bws_end(buf, eq + 1, end), end) else {
        return false;
      };
      i = value_end;
    }
  }
  true
}

function __bws_end(buf: u8[], from: i32, end: i32): i32 {
  let i = from;
  while i < end && __is_ows(buf[i]) {
    i += 1;
  }
  i
}

function __token_end(buf: u8[], from: i32, end: i32): i32 {
  let i = __scan_set_bytes(buf, from, NOT_TCHAR);
  if i > end {
    return end;
  }
  i
}

function __chunk_ext_val_end(buf: u8[], from: i32, end: i32): Option[i32] {
  if from >= end {
    return None;
  }
  if buf[from] != 34 as u8 {
    let tok = __token_end(buf, from, end);
    if tok == from {
      return None;
    }
    return Some(tok);
  }
  let i = from + 1;
  while i < end {
    let b = buf[i];
    if b == 34 as u8 {
      return Some(i + 1);
    }
    if b == 92 as u8 {
      i += 1;
    }
    if i >= end || !__is_quoted_byte(buf[i]) {
      return None;
    }
    i += 1;
  }
  None
}

function __is_quoted_byte(b: u8): bool {
  b == 9 as u8 || b >= 32 as u8 && b != 127 as u8
}
```

### `30 function __chunked_trailers(buf: u8[], at: i32, budget: i32, spans: i32[], fields: i32): (__Scan, i32, i32[], ...`

```fern
<<30 function __chunked_trailers(buf: u8[], at: i32, budget: i32, spans: i32[], fields: i32): (__Scan, i32, i32[], ...>>=
function __chunked_trailers(buf: u8[], at: i32, budget: i32, spans: i32[], fields: i32): (__Scan, i32, i32[], HeaderMap) {
  let n = buf.len();
  let trailers = headers.new();
  let limit = at + budget;
  if limit > n {
    limit = n;
  }
  let found = __find_crlf_crlf(buf, at - 2, limit);
  let scanned = found.unwrap_or(limit);
  if scanned > at && !__crlf_terminated(buf, at, scanned) {
    return (ScanRefused(400), 0, spans, trailers);
  }
  let Some(sep) = found else {
    if n >= at + budget {
      return (ScanRefused(431), 0, spans, trailers);
    }
    return (ScanShort, 0, spans, trailers);
  };
  if sep > at {
    match __parse_header_bytes(buf, at, sep, fields, headers.new()) {
      Ok(h) => {
        trailers = h;
      },
      Err(status) => {
        return (ScanRefused(status), 0, spans, trailers);
      }
    }
  }
  (ScanDone, sep + 4, spans, trailers)
}

function __chunked_body(buf: u8[], spans: i32[]): u8[] {
  let total = 0;
  let k = 1;
  while k < spans.len() {
    total += spans[k];
    k += 2;
  }
  let out = __alloc_u8(total);
  let o = 0;
  k = 0;
  while k + 1 < spans.len() {
    out = __bytes_into(out, o, buf, spans[k], spans[k + 1]);
    o += spans[k + 1];
    k += 2;
  }
  out
}

function __framed_body(buf: u8[], at: i32, framing: BodyFraming, version: string, limits: HttpLimits): (__Scan, u8[], i32, HeaderMap) {
  let empty: u8[] = [];
  let none = headers.new();
  match framing {
    Length(content_length) => {
      if content_length > limits.body {
        return (ScanRefused(413), empty, 0, none);
      }
      if at + content_length > buf.len() {
        return (ScanShort, empty, 0, none);
      }
      return (ScanDone, __bytes_range(buf, at, at + content_length), at + content_length, none);
    },
    Chunked => {
      if version != "HTTP/1.1" {
        return (ScanRefused(400), empty, 0, none);
      }
      let walk: (__Scan, i32, i32[], HeaderMap) = __chunked_walk(buf, at, limits);
      if walk.0 != ScanDone {
        return (walk.0, empty, 0, none);
      }
      return (ScanDone, __chunked_body(buf, walk.2), walk.1, walk.3);
    }
  }
}
```

### `31 pub struct ChunkDecoder`

```fern
<<31 pub struct ChunkDecoder>>=
// The part of a chunked body that the next byte belongs to.
@derive(cmp.Eq)
pub enum ChunkPart { SizeLine, ChunkBytes, ChunkBreak, TrailerLines, BodyEnd }

pub struct ChunkDecoder { part: ChunkPart, held: u8[], left: i32, budget: i32, room: i32, fields: i32, trailers: HeaderMap }

pub enum ChunkStep { ChunkData(ChunkDecoder, u8[]), ChunkEnd(u8[], HeaderMap, u8[]), ChunkRefused(i32) }
```

### `32 pub function chunk_decoder(limits: HttpLimits): ChunkDecoder`

```fern
<<32 pub function chunk_decoder(limits: HttpLimits): ChunkDecoder>>=
pub function chunk_decoder(limits: HttpLimits): ChunkDecoder {
  let none: u8[] = [];
  ChunkDecoder { part: SizeLine, held: none, left: 0, budget: limits.header_bytes, room: limits.body, fields: limits.header_fields, trailers: headers.new() }
}

pub function (d: ChunkDecoder) feed(bytes: u8[]): ChunkStep {
  let buf = bytes;
  if d.held.len() > 0 {
    buf = d.held.concat(bytes);
  }
  let none: u8[] = [];
  let cur = ChunkDecoder { ...d, held: none };
  let out: u8[] = [];
  let at = 0;
  while true {
    let step = __chunk_step(cur, buf, at, out);
    cur = step.1;
    at = step.2;
    out = step.3;
    match step.0 {
      ScanDone => {
        if cur.part == BodyEnd {
          return ChunkEnd(out, cur.trailers, __bytes_range(buf, at, buf.len()));
        }
      },
      ScanShort => {
        return ChunkData(ChunkDecoder { ...cur, held: __bytes_range(buf, at, buf.len()) }, out);
      },
      ScanRefused(status) => {
        return ChunkRefused(status);
      }
    }
  }
}
```

### `33 function __chunk_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[])`

```fern
<<33 function __chunk_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[])>>=
function __chunk_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[]) {
  match d.part {
    SizeLine => {
      return __chunk_size_step(d, buf, at, out);
    },
    ChunkBytes => {
      return __chunk_data_step(d, buf, at, out);
    },
    ChunkBreak => {
      let crlf = __crlf_at(buf, at);
      if crlf != ScanDone {
        return (crlf, d, at, out);
      }
      return (ScanDone, ChunkDecoder { ...d, part: SizeLine }, at + 2, out);
    },
    TrailerLines => {
      return __chunk_trailers_step(d, buf, at, out);
    },
    BodyEnd => {
      return (ScanDone, d, at, out);
    }
  }
}

function __chunk_data_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[]) {
  let take = d.left;
  if take > buf.len() - at {
    take = buf.len() - at;
  }
  let passed = out.concat(__bytes_range(buf, at, at + take));
  let next = ChunkDecoder { ...d, left: d.left - take };
  if next.left > 0 {
    return (ScanShort, next, at + take, passed);
  }
  (ScanDone, ChunkDecoder { ...next, part: ChunkBreak }, at + take, passed)
}

function __chunk_size_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[]) {
  let line: (__Scan, i32, i32) = __chunk_size_line(buf, at, d.budget, d.room);
  if line.0 != ScanDone {
    return (line.0, d, at, out);
  }
  let data = line.1 + 2;
  let size = line.2;
  let budget = d.budget - (data - at) - 2;
  if budget < 0 {
    return (ScanRefused(431), d, at, out);
  }
  if size == 0 {
    return (ScanDone, ChunkDecoder { ...d, part: TrailerLines, budget: budget }, data - 2, out);
  }
  (ScanDone, ChunkDecoder { ...d, part: ChunkBytes, left: size, budget: budget, room: d.room - size }, data, out)
}

function __chunk_trailers_step(d: ChunkDecoder, buf: u8[], at: i32, out: u8[]): (__Scan, ChunkDecoder, i32, u8[]) {
  let none: i32[] = [];
  let t: (__Scan, i32, i32[], HeaderMap) = __chunked_trailers(buf, at + 2, d.budget + 2, none, d.fields);
  if t.0 != ScanDone {
    return (t.0, d, at, out);
  }
  (ScanDone, ChunkDecoder { ...d, part: BodyEnd, trailers: t.3 }, t.1, out)
}
```

### `34 pub function parse_request_bytes(buf: u8[]): Result[HttpRequest, RequestParseError]`

```fern
<<34 pub function parse_request_bytes(buf: u8[]): Result[HttpRequest, RequestParseError]>>=
// Why a buffer is not yet, or never will be, one whole request.
pub enum RequestParseError { Incomplete, NeedsContinue, Malformed(i32) }

impl error.Error for RequestParseError {}

impl cmp.Display for RequestParseError {}

pub function (e: RequestParseError) message(): string {
  match e {
    Incomplete => {
      return "the request is incomplete";
    },
    NeedsContinue => {
      return "the request waits for 100 Continue before sending its body";
    },
    Malformed(status) => {
      return "the request is malformed (status " + status.to_string() + ")";
    }
  }
}

pub function (e: RequestParseError) to_string(): string {
  e.message()
}

pub function parse_request_bytes(buf: u8[]): Result[HttpRequest, RequestParseError] {
  match parse_request_framed(buf) {
    Complete(f) => {
      return Ok(f.request);
    },
    Incomplete => {
      return Err(Incomplete);
    },
    Continue => {
      return Err(NeedsContinue);
    },
    Malformed(status) => {
      return Err(Malformed(status));
    }
  }
}
```

### `35 pub struct HttpFramed`

```fern
<<35 pub struct HttpFramed>>=
// fields holds the bytes of the header section that request.headers came
// from, or "" when they are not known. Clear it when you change the headers.
pub struct HttpFramed { request: HttpRequest, len: i32, keep_alive: bool, version: string, fields: string }

pub enum HttpFraming { Complete(HttpFramed), Incomplete, Continue, Malformed(i32) }
```

### `36 function __expectation(h: HeaderMap, slot: __Slot): __Expectation`

```fern
<<36 function __expectation(h: HeaderMap, slot: __Slot): __Expectation>>=
// What the Expect fields of a request ask for (RFC 9110 section 10.1.1).
@derive(cmp.Eq)
enum __Expectation { NothingExpected, ContinueExpected, UnknownExpected }

function __expectation(h: HeaderMap, slot: __Slot): __Expectation {
  let next = slot.index();
  if next.is_none() {
    return NothingExpected;
  }
  while true {
    let Some(at) = next else {
      break;
    };
    if !__token_is(h.values[at], "100-continue") {
      return UnknownExpected;
    }
    next = __field_at(h, "expect", at + 1);
  }
  ContinueExpected
}

function __header_rules(h: HeaderMap, host: __Slot, expectation: __Expectation, version: string): Option[i32] {
  if !__host_ok(h, host, version) {
    return Some(400);
  }
  if expectation == UnknownExpected {
    return Some(417);
  }
  None
}

function __unframed(scan: __Scan, head: __Head): HttpFraming {
  if let ScanRefused(status) = scan {
    return HttpFraming.Malformed(status);
  }
  if head.version != "HTTP/1.0" && head.expectation == ContinueExpected {
    return Continue;
  }
  Incomplete
}

function __repeats(prev: HttpRequest, head: __Head, body: u8[], trailers: HeaderMap): bool {
  if body.len() != 0 || trailers.names.len() != 0 || prev.trailers.names.len() != 0 || !__empty_body(prev.body) {
    return false;
  }
  head.method == prev.method && head.path == prev.path && __same_fields(head.headers, prev.headers)
}

function __empty_body(s: ByteStream): bool {
  match s.source {
    Some(_) => {
      return false;
    },
    None => {
      return s.data.len() == 0 && s.pos == 0;
    }
  }
}

function __same_fields(a: HeaderMap, b: HeaderMap): bool {
  if a.names.len() != b.names.len() {
    return false;
  }
  let i = 0;
  while i < a.names.len() {
    if a.names[i] != b.names[i] || a.values[i] != b.values[i] {
      return false;
    }
    i += 1;
  }
  true
}

// The offsets of the two spaces of a request line, and the path of its target.
struct __RequestLine { sp1: i32, sp2: i32, path: string }

@noinline
function __request_line(buf: u8[], from: i32, end: i32, prev_path: string): Result[__RequestLine, i32] {
  let sp1 = __token_end(buf, from, end);
  if sp1 == from || sp1 >= end || buf[sp1] != 32 as u8 {
    return Err(400);
  }
  let Some(sp2) = __find_byte(buf, sp1 + 1, end, 32 as u8) else {
    return Err(400);
  };
  if sp2 == sp1 + 1 {
    return Err(400);
  }
  if let Some(status) = __version_refused(buf, sp2 + 1, end) {
    return Err(status);
  }
  match __target_path(buf, sp1 + 1, sp2, sp1 - from == 7 && __bytes_are(buf, from, "OPTIONS"), prev_path) {
    Ok(p) => {
      return Ok(__RequestLine { sp1: sp1, sp2: sp2, path: p });
    },
    Err(status) => {
      return Err(status);
    }
  }
}
```

### `37 pub function parse_request_framed(buf: u8[]): HttpFraming`

```fern
<<37 pub function parse_request_framed(buf: u8[]): HttpFraming>>=
pub function parse_request_framed(buf: u8[]): HttpFraming {
  let lim = limits();
  match __request_head(buf, 0, lim, framed_none().request, "") {
    Ok(head) => {
      let body = __framed_body(buf, head.len, head.framing, head.version, lim);
      if body.0 != ScanDone {
        return __unframed(body.0, head);
      }
      return Complete(__framed_new(head, body.1, body.3, body.2, ""));
    },
    Err(unread) => {
      return __head_refused(unread);
    }
  }
}

pub function framed_none(): HttpFramed {
  HttpFramed { request: HttpRequest { method: "", path: "", body: ByteStream { data: [], pos: 0, source: None }, headers: headers.new(), trailers: headers.new() }, len: 0, keep_alive: false, version: "", fields: "" }
}

pub function framed_kept(f: HttpFramed): HttpFramed {
  if __empty_body(f.request.body) && f.request.trailers.names.len() == 0 {
    return f;
  }
  let empty: u8[] = [];
  HttpFramed { ...f, request: HttpRequest { ...f.request, body: stream.from_bytes(empty), trailers: headers.new() } }
}

pub function parse_request_framed_from(buf: u8[], from: i32, limits: HttpLimits, prev: HttpFramed): HttpFraming {
  match __request_head(buf, from, limits, prev.request, prev.fields) {
    Ok(head) => {
      let body = __framed_body(buf, from + head.len, head.framing, head.version, limits);
      if body.0 != ScanDone {
        return __unframed(body.0, head);
      }
      let len = body.2 - from;
      let fields = head.fields;
      if fields.len() == 0 && __same_fields(head.headers, prev.request.headers) {
        fields = __bytes_string(buf, from + head.len - head.fields_len, from + head.len);
      }
      if len == prev.len && head.keep_alive == prev.keep_alive && head.version == prev.version && __repeats(prev.request, head, body.1, body.3) {
        if head.fields.len() != 0 {
          return Complete(prev);
        }
        return Complete(HttpFramed { ...prev, fields: fields });
      }
      return Complete(__framed_new(head, body.1, body.3, len, fields));
    },
    Err(unread) => {
      return __head_refused(unread);
    }
  }
}
```

### `38 function __framed_new(head: __Head, body: u8[], trailers: HeaderMap, len: i32, fields: string): HttpFramed`

```fern
<<38 function __framed_new(head: __Head, body: u8[], trailers: HeaderMap, len: i32, fields: string): HttpFramed>>=
function __framed_new(head: __Head, body: u8[], trailers: HeaderMap, len: i32, fields: string): HttpFramed {
  let req = HttpRequest { method: head.method, path: head.path, body: stream.from_bytes(body), headers: head.headers, trailers: trailers };
  HttpFramed { request: req, len: len, keep_alive: head.keep_alive, version: head.version, fields: fields }
}

function __head_refused(unread: __Unread): HttpFraming {
  match unread {
    HeadShort => Incomplete,
    HeadRefused(status) => Malformed(status),
  }
}
```

### `39 pub struct HttpHead`

```fern
<<39 pub struct HttpHead>>=
pub struct HttpHead { request: HttpRequest, len: i32, keep_alive: bool, version: string, framing: BodyFraming, expects_continue: bool }

pub enum HttpHeading { Complete(HttpHead), Incomplete, Malformed(i32) }
```

### `40 pub function parse_request_head_from(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest): Htt...`

```fern
<<40 pub function parse_request_head_from(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest): Htt...>>=
pub function parse_request_head_from(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest): HttpHeading {
  match __request_head(buf, from, limits, prev, "") {
    Ok(head) => {
      match head.framing {
        Length(n) => {
          if n > limits.body {
            return Malformed(413);
          }
        },
        Chunked => {
          if head.version != "HTTP/1.1" {
            return Malformed(400);
          }
        }
      }
      let empty: u8[] = [];
      let req = HttpRequest { method: head.method, path: head.path, body: stream.from_bytes(empty), headers: head.headers, trailers: headers.new() };
      let expects = head.version != "HTTP/1.0" && head.expectation == ContinueExpected;
      return Complete(HttpHead { request: req, len: head.len, keep_alive: head.keep_alive, version: head.version, framing: head.framing, expects_continue: expects });
    },
    Err(HeadShort()) => {
      return Incomplete;
    },
    Err(HeadRefused(status)) => {
      return Malformed(status);
    }
  }
}
```

### `41 struct __Head`

```fern
<<41 struct __Head>>=
// fields is the header section of the request before, when this one repeats
// its bytes. fields_len is the length of the header section in the buffer.
struct __Head { method: string, path: string, headers: HeaderMap, version: string, len: i32, keep_alive: bool, framing: BodyFraming, expectation: __Expectation, fields: string, fields_len: i32 }
```

### `42 function __request_head(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest, fields: string): Result[__Head, __Unread]`

```fern
<<42 function __request_head(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest, fields: string): Result[__Head, __Unread]>>=
// Why a head has no parse: too few bytes, or a fault with the status that
// answers it.
enum __Unread { HeadShort, HeadRefused(i32) }

function __request_head(buf: u8[], from: i32, limits: HttpLimits, prev: HttpRequest, fields: string): Result[__Head, __Unread] {
  let start = from;
  from = __past_empty_line(buf, from);
  if from >= buf.len() {
    return Err(HeadShort);
  }
  let span = __head_span(buf, from, limits, prev.headers, fields);
  if let Some(status) = span.2 {
    return Err(HeadRefused(status));
  }
  if !span.3 {
    fields = "";
  }
  let Some(first_crlf) = span.0.offset() else {
    return Err(HeadShort);
  };
  let line = match __request_line(buf, from, first_crlf, prev.path) {
    Ok(l) => l,
    Err(status) => {
      return Err(HeadRefused(status));
    },
  };
  let Some(headers_end) = span.1.offset() else {
    return Err(HeadShort);
  };
  let headers_len = headers_end + 4 - from;
  let hdr_start = first_crlf + 2;
  if hdr_start > headers_end {
    hdr_start = headers_end;
  }
  let req_headers = headers.new();
  match __head_fields(buf, hdr_start, headers_end, limits, prev.headers, span.3) {
    Ok(h) => {
      req_headers = h;
    },
    Err(status) => {
      return Err(HeadRefused(status));
    }
  }
  let version = __version_of(buf, line.sp2 + 1);
  let kinds = __fields_of(req_headers);
  let expectation = __expectation(req_headers, kinds.expect);
  if let Some(status) = __header_rules(req_headers, kinds.host, expectation, version) {
    return Err(HeadRefused(status));
  }
  let framing = Length(0);
  match __http_body_framing(req_headers, kinds) {
    Ok(f) => {
      framing = f;
    },
    Err(status) => {
      return Err(HeadRefused(status));
    }
  }
  Ok(__Head { method: __shared_string(buf, from, line.sp1, prev.method), path: line.path, headers: req_headers, version: version, len: from + headers_len - start, keep_alive: __persists(version, req_headers, kinds.connection), framing: framing, expectation: expectation, fields: fields, fields_len: headers_end + 2 - first_crlf })
}

// The offset of the CRLF that ends the request line, when the bytes after it
// are the header section `fields` that `prev` came from.
function __repeated_fields(buf: u8[], from: i32, limits: HttpLimits, prev: HeaderMap, fields: string): Option[i32] {
  let n = fields.len();
  if n == 0 || prev.names.len() > limits.header_fields {
    return None;
  }
  let p = __scan_set_bytes(buf, from, CR_LF);
  let last = p + 1 + n;
  if last >= buf.len() || last >= from + limits.header_bytes + 4 || p + 1 >= from + limits.request_line + 2 {
    return None;
  }
  if buf[p] != 13 as u8 || buf[p + 1] != 10 as u8 || !__bytes_are(buf, p + 2, fields) {
    return None;
  }
  Some(p)
}

// The offsets of the CRLF that ends the request line and of the CRLF before
// the empty line, then the status for a head to refuse, then
// whether the header section is `fields` again.
function __head_span(buf: u8[], from: i32, limits: HttpLimits, prev: HeaderMap, fields: string): (__Mark, __Mark, Option[i32], bool) {
  if let Some(at) = __repeated_fields(buf, from, limits, prev, fields) {
    return (__Mark { at: at }, __Mark { at: at + fields.len() - 2 }, None, true);
  }
  let shape = __head_shape(buf, from, limits);
  (shape.line, shape.head, __head_bounded(shape), false)
}

function __head_fields(buf: u8[], from: i32, end: i32, limits: HttpLimits, prev: HeaderMap, repeated: bool): Result[HeaderMap, i32] {
  if repeated {
    return Ok(prev);
  }
  __parse_header_bytes(buf, from, end, limits.header_fields, prev)
}

function __head_bounded(shape: __Shape): Option[i32] {
  if shape.line == PAST_LIMIT {
    return Some(414);
  }
  if shape.head == PAST_LIMIT {
    return Some(431);
  }
  if shape.bare {
    return Some(400);
  }
  None
}
```

### `43 pub function request_target(method: string, target: string): Result[string, i32]`

```fern
<<43 pub function request_target(method: string, target: string): Result[string, i32]>>=
pub function request_target(method: string, target: string): Result[string, i32] {
  if __plain_origin(target.as_bytes()) {
    return Ok(target);
  }
  let buf = target.bytes();
  let end = target.len();
  let path_from = 0;
  match __target_start(buf, 0, end, method == "OPTIONS") {
    PathAt(at) => {
      path_from = at;
    },
    Asterisk => {
      return Ok("*");
    },
    BadTarget => {
      return Err(400);
    }
  }
  let Some(path_end) = __path_end(buf, path_from, end) else {
    return Err(400);
  };
  if path_from < path_end && __plain_path(buf, path_from, path_end) {
    if path_from == 0 {
      return Ok(target);
    }
    return Ok(slice_unchecked(target, path_from, end).to_owned());
  }
  __decoded_path(buf, path_from, path_end, end)
}

// __plain_origin says the target is an origin-form path that request_target
// hands back as it is: a plain path, then a valid query or none.
function __plain_origin(view: [u8]): bool {
  if view.len() == 0 || view[0] != 47 as u8 {
    return false;
  }
  let Some(q) = __find_char(view, 0, view.len(), 63 as u8) else {
    return __plain_path(view, 0, view.len());
  };
  __query_ok(view, q + 1, view.len()) && __plain_path(view, 0, q)
}
```

### `44 function __target_path(buf: u8[], from: i32, end: i32, options: bool, prev: string): Result[string, i32]`

```fern
<<44 function __target_path(buf: u8[], from: i32, end: i32, options: bool, prev: string): Result[string, i32]>>=
function __target_path(buf: u8[], from: i32, end: i32, options: bool, prev: string): Result[string, i32] {
  let path_from = from;
  match __target_start(buf, from, end, options) {
    PathAt(at) => {
      path_from = at;
    },
    Asterisk => {
      return Ok("*");
    },
    BadTarget => {
      return Err(400);
    }
  }
  let Some(path_end) = __path_end(buf, path_from, end) else {
    return Err(400);
  };
  if path_from < path_end && __plain_path(buf, path_from, path_end) {
    return Ok(__shared_string(buf, path_from, end, prev));
  }
  __decoded_path(buf, path_from, path_end, end)
}
```

### `45 enum __Target`

```fern
<<45 enum __Target>>=
// Where the path of a request target starts.
enum __Target { PathAt(i32), Asterisk, BadTarget }
```

### `46 function __target_start(buf: u8[], from: i32, end: i32, options: bool): __Target`

```fern
<<46 function __target_start(buf: u8[], from: i32, end: i32, options: bool): __Target>>=
function __target_start(buf: u8[], from: i32, end: i32, options: bool): __Target {
  if end == from + 1 && buf[from] == 42 as u8 {
    if options {
      return Asterisk;
    }
    return BadTarget;
  }
  if end > from && buf[from] == 47 as u8 {
    return PathAt(from);
  }
  let Some(path_from) = __absolute_form_path(buf, from, end) else {
    return BadTarget;
  };
  PathAt(path_from)
}

function __path_end(buf: u8[], from: i32, end: i32): Option[i32] {
  let Some(q) = __find_char(buf, from, end, 63 as u8) else {
    return Some(end);
  };
  if !__query_ok(buf, q + 1, end) {
    return None;
  }
  Some(q)
}

function __absolute_form_path(target: [u8], from: i32, end: i32): Option[i32] {
  let at = -1;
  if __prefix_ci(target, from, end, "http://") {
    at = from + 7;
  }
  if __prefix_ci(target, from, end, "https://") {
    at = from + 8;
  }
  if at < 0 {
    return None;
  }
  let authority_end = at;
  while authority_end < end && target[authority_end] != 47 as u8 && target[authority_end] != 63 as u8 {
    if !__is_pchar(target[authority_end]) {
      return None;
    }
    authority_end += 1;
  }
  if authority_end == at {
    return None;
  }
  Some(authority_end)
}

function __prefix_ci(s: [u8], from: i32, end: i32, want: string): bool {
  if end - from < want.len() {
    return false;
  }
  let i = 0;
  while i < want.len() {
    if __ascii_lower(s[from + i]) != want[i] as i32 {
      return false;
    }
    i += 1;
  }
  true
}

function __find_char(s: [u8], from: i32, end: i32, c: u8): Option[i32] {
  let i = from;
  while i < end {
    if s[i] == c {
      return Some(i);
    }
    i += 1;
  }
  None
}

function __is_pchar(b: u8): bool {
  let v = b as i32;
  __is_unreserved(v) || __is_sub_delim(v) || v == 58 || v == 64 || v == 37
}

function __is_unreserved(b: i32): bool {
  b >= 97 && b <= 122 || b >= 65 && b <= 90 || b >= 48 && b <= 57
    || b == 45 || b == 46 || b == 95 || b == 126
}

function __is_sub_delim(b: i32): bool {
  let delims = "!$&'()*+,;=";
  let i = 0;
  while i < delims.len() {
    if delims[i] as i32 == b {
      return true;
    }
    i += 1;
  }
  false
}

function __query_ok(s: [u8], from: i32, end: i32): bool {
  let i = from;
  while i < end {
    let b = s[i];
    if b == 37 as u8 {
      if __pct_byte(s, i, end).is_none() {
        return false;
      }
      i += 3;
    } else {
      if !__is_pchar(b) && b != 47 as u8 && b != 63 as u8 {
        return false;
      }
      i += 1;
    }
  }
  true
}

function __pct_byte(s: [u8], at: i32, end: i32): Option[i32] {
  if at + 2 >= end {
    return None;
  }
  let Some(hi) = __hex_digit(s[at + 1]) else {
    return None;
  };
  let Some(lo) = __hex_digit(s[at + 2]) else {
    return None;
  };
  Some(hi * 16 + lo)
}
```

### `47 function __plain_path(buf: [u8], from: i32, end: i32): bool`

```fern
<<47 function __plain_path(buf: [u8], from: i32, end: i32): bool>>=
function __plain_path(buf: [u8], from: i32, end: i32): bool {
  let seg = from + 1;
  let i = from;
  while i < end {
    let b = buf[i];
    if b == 47 as u8 {
      if i > from && __dot_segment(buf, seg, i) > 0 {
        return false;
      }
      seg = i + 1;
    } else if b == 37 as u8 || !__is_pchar(b) {
      return false;
    }
    i += 1;
  }
  __dot_segment(buf, seg, end) == 0
}

function __dot_segment(s: [u8], from: i32, end: i32): i32 {
  let n = end - from;
  if n < 1 || n > 2 || s[from] != 46 as u8 || s[end - 1] != 46 as u8 {
    return 0;
  }
  n
}

function __decoded_path(buf: u8[], from: i32, path_end: i32, end: i32): Result[string, i32] {
  let out: u8[] = [];
  let w = 0;
  let trailing = false;
  let escaped_high = false;
  let at = from + 1;
  while at <= path_end {
    let seg = w;
    out = __put_byte(out, w, 47 as u8);
    w += 1;
    while at < path_end && buf[at] != 47 as u8 {
      let Some(b) = __path_byte(buf, at, path_end) else {
        return Err(400);
      };
      escaped_high = escaped_high || b >= 128;
      out = __put_byte(out, w, b as u8);
      w += 1;
      at += __path_byte_len(buf[at]);
    }
    trailing = at == path_end;
    let dots = __dot_segment(out, seg + 1, w);
    if dots == 0 {
      trailing = false;
    } else {
      let Some(kept) = __dropped_to(out, seg, dots, escaped_high) else {
        return Err(400);
      };
      w = kept;
    }
    at += 1;
  }
  __finished_path(out, w, trailing, escaped_high, buf, path_end, end)
}

function __path_byte(buf: u8[], at: i32, end: i32): Option[i32] {
  let b = buf[at] as i32;
  if b == 37 {
    let Some(named) = __pct_byte(buf, at, end) else {
      return None;
    };
    if named == 0 || named == 47 || named == 63 || named == 35 {
      return None;
    }
    return Some(named);
  }
  if !__is_pchar(b as u8) {
    return None;
  }
  Some(b)
}

function __path_byte_len(b: u8): i32 {
  if b == 37 as u8 {
    return 3;
  }
  1
}

function __dropped_to(out: u8[], seg: i32, dots: i32, escaped_high: bool): Option[i32] {
  if dots == 1 {
    return Some(seg);
  }
  if seg == 0 {
    return None;
  }
  let prev = seg - 1;
  while out[prev] != 47 as u8 {
    prev -= 1;
  }
  if escaped_high && !utf8.is_valid(__bytes_string(out, prev, seg)) {
    return None;
  }
  Some(prev)
}

function __finished_path(out: u8[], w: i32, trailing: bool, escaped_high: bool, buf: u8[], from: i32, end: i32): Result[string, i32] {
  if w == 0 || trailing {
    out = __put_byte(out, w, 47 as u8);
    w += 1;
  }
  let i = from;
  while i < end {
    out = __put_byte(out, w, buf[i]);
    w += 1;
    i += 1;
  }
  let path = __bytes_string(out, 0, w);
  if escaped_high && !utf8.is_valid(path) {
    return Err(400);
  }
  Ok(path)
}

function __put_byte(out: u8[], at: i32, b: u8): u8[] {
  if at < out.len() {
    return out.with(at, b);
  }
  out.append(b)
}

function __past_empty_line(buf: u8[], from: i32): i32 {
  if from + 1 < buf.len() && buf[from] == 13 as u8 && buf[from + 1] == 10 as u8 {
    return from + 2;
  }
  from
}
```

### `48 function __version_refused(buf: u8[], from: i32, end: i32): Option[i32]`

```fern
<<48 function __version_refused(buf: u8[], from: i32, end: i32): Option[i32]>>=
function __version_refused(buf: u8[], from: i32, end: i32): Option[i32] {
  if end - from != 8 || __mismatch_bytes(buf, from, HTTP_SLASH, 0, 5) != 5 {
    return Some(400);
  }
  if !__is_digit(buf[from + 5]) || buf[from + 6] != 46 as u8 || !__is_digit(buf[from + 7]) {
    return Some(400);
  }
  if buf[from + 5] != 49 as u8 {
    return Some(505);
  }
  None
}

function __version_of(buf: u8[], from: i32): string {
  if buf[from + 7] == 48 as u8 {
    return "HTTP/1.0";
  }
  "HTTP/1.1"
}

function __is_digit(b: u8): bool {
  b >= 48 as u8 && b <= 57 as u8
}

function __bytes_are(buf: u8[], from: i32, want: string): bool {
  __mismatch_bytes_str(buf, from, want, 0, want.len()) == want.len()
}

function __persists(version: string, h: HeaderMap, slot: __Slot): bool {
  let close = false;
  let keep = false;
  let next = slot.index();
  while true {
    let Some(at) = next else {
      break;
    };
    if __lists_token(h.values[at], "close") {
      close = true;
    }
    if __lists_token(h.values[at], "keep-alive") {
      keep = true;
    }
    next = __field_at(h, "connection", at + 1);
  }
  if close {
    return false;
  }
  if version == "HTTP/1.0" {
    return keep;
  }
  true
}
```

### `49 pub function parse_request(buf: string): Result[HttpRequest, RequestParseError]`

```fern
<<49 pub function parse_request(buf: string): Result[HttpRequest, RequestParseError]>>=
pub function parse_request(buf: string): Result[HttpRequest, RequestParseError] {
  parse_request_bytes(buf.bytes())
}
```

### `50 function __http_reason(code: i32): string`

```fern
<<50 function __http_reason(code: i32): string>>=
function __http_reason(code: i32): string {
  let text = status_text(code);
  if text.len() == 0 {
    return "Status";
  }
  text
}
```

### `51 pub function serialize_response(resp: HttpResponse): string`

```fern
<<51 pub function serialize_response(resp: HttpResponse): string>>=
pub function serialize_response(resp: HttpResponse): string {
  serialize_response_conn(resp, false)
}

pub function serialize_response_conn(resp: HttpResponse, keep_alive: bool): string {
  serialize_response_to("GET", "HTTP/1.1", resp, keep_alive)
}

pub function serialize_response_to(method: string, version: string, resp: HttpResponse, keep_alive: bool): string {
  if !fields_ok(resp.headers) || !fields_ok(resp.trailers) {
    return serialize_response_to(method, version, internal_error(""), keep_alive);
  }
  let no_body = bodiless(resp.status);
  let framing = "";
  let body = "";
  if !no_body {
    body = resp.body_text_lossy();
    framing = "Content-Length: " + body.len().to_string() + "\r\n";
  }
  let b = builder.new(256);
  serialize_response_head_into(b, version, resp, keep_alive, framing);
  let head = b.take();
  if no_body || method == "HEAD" {
    return head;
  }
  head + body
}

pub function serialize_response_bytes(resp: HttpResponse): u8[] {
  serialize_response_conn_bytes(resp, false)
}

pub function serialize_response_conn_bytes(resp: HttpResponse, keep_alive: bool): u8[] {
  serialize_response_to_bytes("GET", "HTTP/1.1", resp, keep_alive)
}

pub function serialize_response_to_bytes(method: string, version: string, resp: HttpResponse, keep_alive: bool): u8[] {
  if !fields_ok(resp.headers) || !fields_ok(resp.trailers) {
    return serialize_response_to_bytes(method, version, internal_error(""), keep_alive);
  }
  let cap = 256;
  match resp.body {
    BodyText(t) => {
      cap = t.len();
    },
    BodyBytes(bs) => {
      cap = bs.len();
    },
    _ => {}
  }
  if cap <= 2147483647 - 256 {
    cap += 256;
  }
  let b = builder.new(cap);
  serialize_response_into(b, method, version, resp, keep_alive, "");
  __take_wire(b)
}

pub function serialize_response_into(b: builder.Builder, method: string, version: string, resp: HttpResponse, keep_alive: bool, fields: string): () {
  if bodiless(resp.status) {
    serialize_response_head_into(b, version, resp, keep_alive, fields);
    return;
  }
  if method == "HEAD" {
    serialize_response_head_sized_into(b, version, resp, keep_alive, fields, resp.body_len());
    return;
  }
  let text = "";
  let body: u8[] = [];
  match resp.body {
    BodyText(s) => {
      text = s;
    },
    _ => {
      body = resp.body_bytes();
    }
  }
  let len = text.len() + body.len();
  serialize_response_head_sized_into(b, version, resp, keep_alive, fields, len);
  assert(len <= 2147483647 - b.len());
  b.push(text);
  b.push_bytes_range(body, 0, body.len());
}

// The status that the three digits of `value` give, from 100 to 999.
pub(package) function status_of(value: string): Option[i32] {
  if value.len() != 3 || !value.is_digits() {
    return None;
  }
  let Ok(n) = i32.from_text(value) else {
    return None;
  };
  if n >= 100 { Some(n) } else { None }
}

pub function bodiless(status: i32): bool {
  status < 200 || status == 204 || status == 304
}

pub function serialize_fields(fields: HeaderMap): string {
  let out = "";
  let i = 0;
  while i < fields.names.len() {
    out = out + fields.names[i] + ": " + fields.values[i] + "\r\n";
    i += 1;
  }
  out
}

pub function serialize_response_head_sized_into(b: builder.Builder, version: string, resp: HttpResponse, keep_alive: bool, fields: string, len: i32): () {
  __push_head(b, resp);
  b.push(fields);
  __push_length(b, len);
  __push_close(b, version, keep_alive);
}

pub function serialize_response_head_into(b: builder.Builder, version: string, resp: HttpResponse, keep_alive: bool, fields: string): () {
  __push_head(b, resp);
  b.push(fields);
  __push_conn(b, version, resp, keep_alive);
}
```

### `52 function __push_head(b: usize, resp: HttpResponse): ()`

```fern
<<52 function __push_head(b: usize, resp: HttpResponse): ()>>=
function __push_head(b: builder.Builder, resp: HttpResponse): () {
  b.push("HTTP/1.1 ");
  io_buffered.buf_push_i64(b, resp.status as i64);
  b.push(" ");
  b.push(__http_reason(resp.status));
  b.push("\r\n");
  let i = 0;
  while i < resp.headers.names.len() {
    let hname = resp.headers.names[i];
    if !hname.eq_ignore_ascii_case("content-length") && !hname.eq_ignore_ascii_case("connection") && !hname.eq_ignore_ascii_case("transfer-encoding") {
      b.push(hname);
      b.push(": ");
      b.push(resp.headers.values[i]);
      b.push("\r\n");
    }
    i += 1;
  }
}

function __push_length(b: builder.Builder, len: i32): () {
  b.push("Content-Length: ");
  io_buffered.buf_push_i64(b, len as i64);
  b.push("\r\n");
}

function __push_conn(b: builder.Builder, version: string, resp: HttpResponse, keep_alive: bool): () {
  if resp.status == 101 {
    b.push("Connection: Upgrade\r\n\r\n");
    return;
  }
  __push_close(b, version, keep_alive);
}

function __push_close(b: builder.Builder, version: string, keep_alive: bool): () {
  if !keep_alive {
    b.push("Connection: close\r\n\r\n");
    return;
  }
  if __http10(version) {
    b.push("Connection: keep-alive\r\n\r\n");
    return;
  }
  b.push("\r\n");
}

function __http10(version: string): bool {
  version.len() == 8 && version[7] == b'0'
}

function __take_wire(b: builder.Builder): u8[] {
  let wire = b.take_bytes();
  wire
}
```

### `53 pub function request(method: string, path: string): HttpRequest`

```fern
<<53 pub function request(method: string, path: string): HttpRequest>>=
pub function request(method: string, path: string): HttpRequest {
  let empty: u8[] = [];
  HttpRequest { method: method, path: path, body: stream.from_bytes(empty), headers: headers.new(), trailers: headers.new() }
}

pub function (r: HttpRequest) with_header(name: string, value: string): HttpRequest {
  HttpRequest { ...r, headers: r.headers.set(name, value) }
}

pub function (r: HttpRequest) with_bytes(body: u8[]): HttpRequest {
  HttpRequest { ...r, body: stream.from_bytes(body), headers: r.headers.set("Content-Length", body.len().to_string()) }
}

pub function (r: HttpRequest) with_text(body: string): HttpRequest {
  r.with_bytes(body.bytes())
}

pub function (r: HttpRequest) with_json(body: string): HttpRequest {
  r.with_text(body).with_header("Content-Type", "application/json")
}

pub struct Outgoing { method: string, scheme: string, authority: string, target: string, headers: HeaderMap, body: u8[], trailers: HeaderMap }

pub function outgoing(method: string, scheme: string, authority: string, target: string): Outgoing {
  let none: u8[] = [];
  Outgoing { method: method, scheme: scheme, authority: authority, target: target, headers: headers.new(), body: none, trailers: headers.new() }
}

pub function (r: HttpRequest) outgoing(scheme: string): Outgoing {
  Outgoing { method: r.method, scheme: scheme, authority: r.headers.get("host").unwrap_or(""), target: r.path, headers: r.headers, body: r.body_bytes(), trailers: r.trailers }
}

pub function (r: HttpRequest) query(name: string): Option[string] {
  url.query_get(__query_of(r.path), name)
}

pub function (r: HttpRequest) query_all(name: string): string[] {
  url.query_get_all(__query_of(r.path), name)
}
```

### `54 function __query_of(path: string): string`

```fern
<<54 function __query_of(path: string): string>>=
function __query_of(path: string): string {
  let Some(q) = path.index_of("?") else {
    return "";
  };
  slice_unchecked(path, q + 1, path.len()) + ""
}
```

### `55 pub function (r: HttpRequest) body_stream(): ByteStream`

```fern
<<55 pub function (r: HttpRequest) body_stream(): ByteStream>>=
pub function (r: HttpRequest) body_stream(): ByteStream {
  r.body
}

pub function (r: HttpRequest) body_text(): Result[string, BodyError] {
  let (bytes, rest) = __whole_body(r.body);
  if let Some(fault) = rest.fault() {
    return Err(EndedEarly(fault));
  }
  __body_utf8(bytes)
}

pub function (r: HttpRequest) body_text_lossy(): string {
  utf8.from_bytes_lossy(r.body_bytes())
}

function __body_utf8(bytes: u8[]): Result[string, BodyError] {
  match utf8.from_bytes(bytes) {
    Ok(s) => {
      return Ok(s);
    },
    Err(_) => {
      return Err(NotUtf8);
    }
  }
}
```

### `56 function __whole_body(s: ByteStream): (u8[], ByteStream)`

```fern
<<56 function __whole_body(s: ByteStream): (u8[], ByteStream)>>=
function __whole_body(s: ByteStream): (u8[], ByteStream) {
  let from_start = ByteStream { ...s, pos: 0 };
  from_start.read_all()
}
```

### `57 pub function (r: HttpRequest) body_bytes(): u8[]`

```fern
<<57 pub function (r: HttpRequest) body_bytes(): u8[]>>=
pub function (r: HttpRequest) body_bytes(): u8[] {
  let (bytes, rest) = __whole_body(r.body);
  bytes
}

pub function (r: HttpRequest) body_len(): i32 {
  match r.body.source {
    Some(src) => {
      return __declared_length(r.headers);
    },
    None => {
      return r.body.data.len();
    }
  }
}
```

### `58 function __declared_length(h: HeaderMap): i32`

```fern
<<58 function __declared_length(h: HeaderMap): i32>>=
function __declared_length(h: HeaderMap): i32 {
  match h.get("content-length") {
    Some(v) => {
      match i32.from_radix(v.trim(), 10) {
        Ok(n) => {
          return n;
        },
        Err(_) => {
          return -1;
        }
      }
    },
    None => {
      return -1;
    }
  }
}
```

### `59 pub function (r: HttpResponse) body_text_lossy(): string`

```fern
<<59 pub function (r: HttpResponse) body_text_lossy(): string>>=
pub function (r: HttpResponse) body_text_lossy(): string {
  if let BodyText(s) = r.body {
    return s;
  }
  utf8.from_bytes_lossy(r.body_bytes())
}

pub function (r: HttpResponse) body_bytes(): u8[] {
  r.body.bytes()
}

pub function (b: Body) bytes(): u8[] {
  match b {
    BodyText(s) => {
      return s.bytes();
    },
    BodyBytes(bs) => {
      return bs;
    },
    BodyStream(st) => {
      let rest: (u8[], ByteStream) = st.read_all();
      return rest.0;
    },
    BodyFile(path) => {
      let none: u8[] = [];
      return none;
    },
    BodyFileRanges(path, ranges, seams) => {
      let none: u8[] = [];
      return none;
    },
    BodyChunks(producer) => {
      return __chunks_joined(producer);
    }
  }
}
```

### `60 function __chunks_joined(producer: ChunkProducer): u8[]`

```fern
<<60 function __chunks_joined(producer: ChunkProducer): u8[]>>=
function __chunks_joined(producer: ChunkProducer): u8[] {
  let next = producer.next;
  let out: u8[] = [];
  let i = 0;
  while true {
    match next(i) {
      Some(chunk) => {
        out = out.concat(chunk);
      },
      None => {
        return out;
      }
    }
    i += 1;
  }
}
```

### `61 pub function (r: HttpResponse) body_len(): i32`

```fern
<<61 pub function (r: HttpResponse) body_len(): i32>>=
pub function (r: HttpResponse) body_len(): i32 {
  match r.body {
    BodyText(s) => {
      return s.len();
    },
    BodyBytes(bs) => {
      return bs.len();
    },
    BodyStream(st) => {
      return st.remaining();
    },
    BodyFile(path) => {
      return 0;
    },
    BodyFileRanges(path, ranges, seams) => {
      return file_ranges_len(ranges, seams) as i32;
    },
    BodyChunks(producer) => {
      return __chunks_joined(producer).len();
    }
  }
}

pub function materialize(r: HttpResponse): HttpResponse {
  match r.body {
    BodyFile(path) => {
      match read_file_bytes(path) {
        Ok(bs) => {
          return HttpResponse { ...r, body: BodyBytes(bs) };
        },
        Err(e) => {
          return not_found();
        }
      }
    },
    BodyFileRanges(path, ranges, seams) => {
      match __file_ranges_read(path, ranges, seams) {
        Some(bs) => {
          return HttpResponse { ...r, body: BodyBytes(bs) };
        },
        None => {
          return not_found();
        }
      }
    },
    _ => {
      return r;
    }
  }
}
```

### `62 function __file_ranges_read(path: string, ranges: i64[], seams: u8[][]): Option[u8[]]`

```fern
<<62 function __file_ranges_read(path: string, ranges: i64[], seams: u8[][]): Option[u8[]]>>=
function __file_ranges_read(path: string, ranges: i64[], seams: u8[][]): Option[u8[]] {
  match open_reader(path) {
    Ok(r) => {
      let got: Option[u8[]] = file_ranges_bytes(ranges, seams, (offset: i64, len: i64): Option[u8[]] => __read_span(r, offset, len));
      let _ = r.close();
      return got;
    },
    Err(e) => {
      return None;
    }
  }
}
```

### `63 pub function file_ranges_ok(ranges: i64[], seams: u8[][]): bool`

```fern
<<63 pub function file_ranges_ok(ranges: i64[], seams: u8[][]): bool>>=
pub function file_ranges_ok(ranges: i64[], seams: u8[][]): bool {
  if ranges.len() % 2 != 0 || seams.len() != ranges.len() / 2 + 1 {
    return false;
  }
  for n in ranges {
    if n < 0 as i64 {
      return false;
    }
  }
  true
}

pub function file_ranges_len(ranges: i64[], seams: u8[][]): i64 {
  let n = 0 as i64;
  let i = 1;
  while i < ranges.len() {
    n += ranges[i];
    i += 2;
  }
  for s in seams {
    n += s.len() as i64;
  }
  n
}

pub function file_ranges_bytes(ranges: i64[], seams: u8[][], read: (i64, i64) => Option[u8[]]): Option[u8[]] {
  if !file_ranges_ok(ranges, seams) {
    return None;
  }
  let out = seams[0];
  let i = 0;
  while i < ranges.len() {
    match read(ranges[i], ranges[i + 1]) {
      Some(bs) => {
        out = out.concat(bs).concat(seams[i / 2 + 1]);
      },
      None => {
        return None;
      }
    }
    i += 2;
  }
  Some(out)
}

// The ranges of a file of `size` bytes that a body with `ranges` holds: the
// whole file when `ranges` is empty, and none when a range ends after the
// end of the file.
pub function file_ranges_held(size: i64, ranges: i64[]): i64[] {
  let none: i64[] = [];
  if ranges.len() == 0 {
    return [0 as i64, size];
  }
  let i = 0;
  while i + 1 < ranges.len() {
    if ranges[i] + ranges[i + 1] > size {
      return none;
    }
    i += 2;
  }
  ranges
}

// FileBody is the body of a `BodyFile` or a `BodyFileRanges`, read from the
// file in pieces. `id` is the file at the time of `file_body`.
pub struct FileBody { path: string, id: FileStat, ranges: i64[], seams: u8[][] }

// None when the file cannot be read, or when it does not hold `ranges`.
pub function file_body(path: string, ranges: i64[], seams: u8[][]): Option[FileBody] {
  match __file_stat(path) {
    Some(st) => {
      let held = file_ranges_held(st.size, ranges);
      if held.len() == 0 {
        return None;
      }
      return Some(FileBody { path: path, id: st, ranges: held, seams: seams });
    },
    None => {
      return None;
    }
  }
}

function __file_stat(path: string): Option[FileStat] {
  match open_reader(path) {
    Ok(r) => {
      let measured = r.stat();
      let _ = r.close();
      match measured {
        Ok(st) => {
          return Some(st);
        },
        Err(e) => {
          return None;
        }
      }
    },
    Err(e) => {
      return None;
    }
  }
}

pub function (f: FileBody) len(): i64 {
  file_ranges_len(f.ranges, f.seams)
}

// Piece `i` of the body: a seam, or at most 64 KiB of a range. None after the
// last piece, and when the file is not the file that `file_body` measured.
pub function (f: FileBody) piece(i: i32): Option[u8[]] {
  let piece = 65536 as i64;
  let at = i as i64;
  let k = 0;
  while true {
    if f.seams[k].len() > 0 {
      if at == 0 as i64 {
        return Some(f.seams[k]);
      }
      at -= 1 as i64;
    }
    if 2 * k >= f.ranges.len() {
      return None;
    }
    let len = f.ranges[2 * k + 1];
    let pieces = (len + piece - 1 as i64) / piece;
    if at < pieces {
      let from = at * piece;
      let want = len - from;
      if want > piece {
        want = piece;
      }
      return __file_read(f, f.ranges[2 * k] + from, want as i32);
    }
    at -= pieces;
    k += 1;
  }
}

function __file_read(f: FileBody, offset: i64, n: i32): Option[u8[]] {
  match open_reader(f.path) {
    Ok(r) => {
      let got: Option[u8[]] = None;
      if __same_file(r, f.id) {
        got = __read_span(r, offset, n as i64);
      }
      let _ = r.close();
      return got;
    },
    Err(e) => {
      return None;
    }
  }
}

function __same_file(r: Reader, id: FileStat): bool {
  match r.stat() {
    Ok(st) => {
      return st.dev == id.dev && st.ino == id.ino && st.size == id.size && st.mtime == id.mtime && st.mtime_nsec == id.mtime_nsec;
    },
    Err(e) => {
      return false;
    }
  }
}
```

### `64 function __read_span(r: Reader, offset: i64, len: i64): Option[u8[]]`

```fern
<<64 function __read_span(r: Reader, offset: i64, len: i64): Option[u8[]]>>=
function __read_span(r: Reader, offset: i64, len: i64): Option[u8[]] {
  match r.seek(offset, 0) {
    Err(e) => {
      return None;
    },
    Ok(at) => {}
  }
  let out: u8[] = [];
  while out.len() as i64 < len {
    let want = len - out.len() as i64;
    if want > 65536 as i64 {
      want = 65536 as i64;
    }
    match r.read_chunk_bytes(want as i32) {
      Ok(piece) => {
        if piece.len() == 0 {
          return None;
        }
        out = out.concat(piece);
      },
      Err(e) => {
        return None;
      }
    }
  }
  Some(out)
}
```

### `65 pub function bytes(status: i32, bs: u8[]): HttpResponse`

```fern
<<65 pub function bytes(status: i32, bs: u8[]): HttpResponse>>=
pub function bytes(status: i32, bs: u8[]): HttpResponse {
  HttpResponse { status: status, body: BodyBytes(bs), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function stream(status: i32, s: ByteStream): HttpResponse {
  HttpResponse { status: status, body: BodyStream(s), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function file(path: string): HttpResponse {
  HttpResponse { status: 200, body: BodyFile(path), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function chunks(status: i32, next: (i32) => Option[u8[]]): HttpResponse {
  let none: u8[] = [];
  HttpResponse { status: status, body: BodyChunks(ChunkProducer { next: next, idle_ms: 0, filler: none, trailers: __no_trailers }), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function chunks_with_trailers(status: i32, next: (i32) => Option[u8[]], trailers: () => HeaderMap): HttpResponse {
  let none: u8[] = [];
  HttpResponse { status: status, body: BodyChunks(ChunkProducer { next: next, idle_ms: 0, filler: none, trailers: trailers }), headers: headers.new(), trailers: headers.new(), background: None }
}
```

### `66 function __no_trailers(): HeaderMap`

```fern
<<66 function __no_trailers(): HeaderMap>>=
function __no_trailers(): HeaderMap {
  headers.new()
}
```

### `67 pub function chunks_idle(status: i32, next: (i32)`

```fern
<<67 pub function chunks_idle(status: i32, next: (i32)>>=
pub function chunks_idle(status: i32, next: (i32) => Option[u8[]], idle: time.Duration, filler: u8[]): HttpResponse {
  let ms = idle.as_millis();
  if ms > 2147483647 as i64 {
    ms = 2147483647 as i64;
  }
  HttpResponse { status: status, body: BodyChunks(ChunkProducer { next: next, idle_ms: ms as i32, filler: filler, trailers: __no_trailers }), headers: headers.new(), trailers: headers.new(), background: None }
}

pub function (r: HttpResponse) with_header(name: string, value: string): HttpResponse {
  HttpResponse { ...r, headers: r.headers.set(name, value) }
}

pub function (r: HttpResponse) with_trailer(name: string, value: string): HttpResponse {
  HttpResponse { ...r, trailers: r.trailers.set(name, value) }
}

pub function (r: HttpResponse) with_background(work: () => ()): HttpResponse {
  match r.background {
    Some(first) => {
      return HttpResponse { ...r, background: Some(() => {
        first();
        work();
      }) };
    },
    None => {
      return HttpResponse { ...r, background: Some(work) };
    }
  }
}

pub function (r: HttpResponse) with_appended_header(name: string, value: string): HttpResponse {
  HttpResponse { ...r, headers: r.headers.append(name, value) }
}

pub function (r: HttpResponse) with_content_type(ct: string): HttpResponse {
  HttpResponse { ...r, headers: r.headers.set("Content-Type", ct) }
}
```

### `68 pub struct HttpResponseFramed`

```fern
<<68 pub struct HttpResponseFramed>>=
pub struct HttpResponseFramed { response: HttpResponse, len: i32, version: string, keep_alive: bool }

pub enum HttpResponseFraming { Complete(HttpResponseFramed), Incomplete, Malformed(i32) }
```

### `69 pub function parse_response_framed(buf: u8[], method: string, eof: bool, limits: HttpLimits): HttpR...`

```fern
<<69 pub function parse_response_framed(buf: u8[], method: string, eof: bool, limits: HttpLimits): HttpR...>>=
pub function parse_response_framed(buf: u8[], method: string, eof: bool, limits: HttpLimits): HttpResponseFraming {
  parse_response_framed_from(buf, 0, method, eof, limits, headers.new())
}

// A field of prev that a response repeats is shared, not copied.
pub function parse_response_framed_from(buf: u8[], from: i32, method: string, eof: bool, limits: HttpLimits, prev: HeaderMap): HttpResponseFraming {
  let shape = __head_shape(buf, from, limits);
  if let Some(status) = __response_head_refused(buf, from, shape) {
    return Malformed(status);
  }
  let Some(first_crlf) = shape.line.offset() else {
    return Incomplete;
  };
  let Some(headers_end) = shape.head.offset() else {
    return Incomplete;
  };
  __response_body(buf, from, first_crlf, headers_end, __status_code(buf, from), method, eof, limits, prev)
}

// How the body of a response ends on an HTTP/1.x connection.
pub enum ResponseBody { BodyNone, BodyOfLength(i64), BodyChunked, BodyToClose }

// The head of a response with no body bytes read. `len` is the size of the
// head from `from`, so the body starts at `from + len`.
pub struct HttpResponseHead { status: i32, headers: HeaderMap, len: i32, version: string, keep_alive: bool, body: ResponseBody }

pub enum HttpResponseHeading { HeadComplete(HttpResponseHead), HeadIncomplete, HeadMalformed(i32) }

// Parses the head of the response at `from`, for a caller that reads the
// body in pieces. A field of prev that the response repeats is shared.
pub function parse_response_head_from(buf: u8[], from: i32, method: string, limits: HttpLimits, prev: HeaderMap): HttpResponseHeading {
  let shape = __head_shape(buf, from, limits);
  if let Some(status) = __response_head_refused(buf, from, shape) {
    return HeadMalformed(status);
  }
  let Some(first_crlf) = shape.line.offset() else {
    return HeadIncomplete;
  };
  let Some(headers_end) = shape.head.offset() else {
    return HeadIncomplete;
  };
  let hdr_start = first_crlf + 2;
  if hdr_start > headers_end {
    hdr_start = headers_end;
  }
  let h = prev;
  match __parse_header_bytes(buf, hdr_start, headers_end, limits.header_fields, prev) {
    Ok(parsed) => {
      h = parsed;
    },
    Err(code) => {
      return HeadMalformed(code);
    }
  }
  let status = __status_code(buf, from);
  let version = __version_of(buf, from);
  let fields = __fields_of(h);
  match __response_body_kind(h, fields, status, method, version) {
    Ok(kind) => {
      let keep = __persists(version, h, fields.connection) && !__ends_at_close(status, method, fields);
      return HeadComplete(HttpResponseHead { status: status, headers: h, len: headers_end + 4 - from, version: version, keep_alive: keep, body: kind });
    },
    Err(code) => {
      return HeadMalformed(code);
    }
  }
}

function __response_body_kind(h: HeaderMap, fields: __Fields, status: i32, method: string, version: string): Result[ResponseBody, i32] {
  if method == "HEAD" || bodiless(status) {
    return Ok(BodyNone);
  }
  if fields.length == ABSENT && fields.coding == ABSENT {
    return Ok(BodyToClose);
  }
  if fields.coding == ABSENT {
    let Some(n) = __content_length_wide(h, fields.length) else {
      return Err(400);
    };
    return Ok(BodyOfLength(n));
  }
  match __http_body_framing(h, fields)? {
    Chunked => {
      if version != "HTTP/1.1" {
        return Err(400);
      }
      return Ok(BodyChunked);
    },
    Length(n) => {
      return Ok(BodyOfLength(n as i64));
    }
  }
}

// The Content-Length as 64 bits: a body that a caller reads in
// pieces can be longer than an array.
function __content_length_wide(h: HeaderMap, slot: __Slot): Option[i64] {
  let Some(at) = slot.index() else {
    return None;
  };
  let value = h.values[at];
  if value.len() == 0 || value.len() > 18 {
    return None;
  }
  let acc = 0i64;
  let i = 0;
  while i < value.len() {
    let b = value[i] as i32;
    if b < 48 || b > 57 {
      return None;
    }
    acc = acc * 10i64 + (b - 48) as i64;
    i += 1;
  }
  Some(acc)
}
```

### `70 function __response_head_refused(buf: u8[], from: i32, shape: __Shape): Option[i32]`

```fern
<<70 function __response_head_refused(buf: u8[], from: i32, shape: __Shape): Option[i32]>>=
function __response_head_refused(buf: u8[], from: i32, shape: __Shape): Option[i32] {
  if shape.line == PAST_LIMIT {
    return Some(400);
  }
  if shape.head == PAST_LIMIT {
    return Some(431);
  }
  if shape.bare {
    return Some(400);
  }
  if let Some(first_crlf) = shape.line.offset() {
    return __status_line_refused(buf, from, first_crlf);
  }
  None
}

function __status_line_refused(buf: u8[], from: i32, end: i32): Option[i32] {
  if end - from < 8 {
    return Some(400);
  }
  if let Some(status) = __version_refused(buf, from, from + 8) {
    return Some(status);
  }
  if end < from + 12 || buf[from + 8] != 32 as u8 || !__three_digits(buf, from + 9) {
    return Some(400);
  }
  if end > from + 12 && buf[from + 12] != 32 as u8 {
    return Some(400);
  }
  if !__reason_ok(buf, from + 13, end) {
    return Some(400);
  }
  None
}

function __three_digits(buf: u8[], at: i32): bool {
  __is_digit(buf[at]) && __is_digit(buf[at + 1]) && __is_digit(buf[at + 2])
}

function __reason_ok(buf: u8[], from: i32, end: i32): bool {
  let i = from;
  while i < end {
    if buf[i] < 32 as u8 && buf[i] != 9 as u8 {
      return false;
    }
    i += 1;
  }
  true
}

function __status_code(buf: u8[], from: i32): i32 {
  (buf[from + 9] as i32 - 48) * 100 + (buf[from + 10] as i32 - 48) * 10 + (buf[from + 11] as i32 - 48)
}

function __response_body(buf: u8[], from: i32, first_crlf: i32, headers_end: i32, status: i32, method: string, eof: bool, limits: HttpLimits, prev: HeaderMap): HttpResponseFraming {
  let hdr_start = first_crlf + 2;
  if hdr_start > headers_end {
    hdr_start = headers_end;
  }
  let h = prev;
  match __parse_header_bytes(buf, hdr_start, headers_end, limits.header_fields, prev) {
    Ok(parsed) => {
      h = parsed;
    },
    Err(code) => {
      return Malformed(code);
    }
  }
  let version = __version_of(buf, from);
  let at = headers_end + 4;
  let fields = __fields_of(h);
  let body: (__Scan, u8[], i32, HeaderMap) = __response_payload(buf, at, h, fields, status, method, eof, version, limits);
  match body.0 {
    ScanShort => {
      return Incomplete;
    },
    ScanRefused(code) => {
      return Malformed(code);
    },
    ScanDone => {}
  }
  let resp = HttpResponse { status: status, body: BodyBytes(body.1), headers: h, trailers: body.3, background: None };
  let keep = __persists(version, h, fields.connection) && !__ends_at_close(status, method, fields);
  Complete(HttpResponseFramed { response: resp, len: body.2 - from, version: version, keep_alive: keep })
}

// A body with no length and no chunked coding ends at the close of the
// connection, so the connection does not persist (RFC 9112 section 9.3).
function __ends_at_close(status: i32, method: string, fields: __Fields): bool {
  method != "HEAD" && !bodiless(status) && fields.length == ABSENT && fields.coding == ABSENT
}

function __response_payload(buf: u8[], at: i32, h: HeaderMap, fields: __Fields, status: i32, method: string, eof: bool, version: string, limits: HttpLimits): (__Scan, u8[], i32, HeaderMap) {
  let empty: u8[] = [];
  let none = headers.new();
  if method == "HEAD" || bodiless(status) {
    return (ScanDone, empty, at, none);
  }
  if fields.length == ABSENT && fields.coding == ABSENT {
    if buf.len() - at > limits.body {
      return (ScanRefused(413), empty, 0, none);
    }
    if !eof {
      return (ScanShort, empty, 0, none);
    }
    return (ScanDone, __bytes_range(buf, at, buf.len()), buf.len(), none);
  }
  match __http_body_framing(h, fields) {
    Ok(framing) => {
      return __framed_body(buf, at, framing, version, limits);
    },
    Err(code) => {
      return (ScanRefused(code), empty, 0, none);
    }
  }
}
```

### `71 pub function hop_by_hop(name: string): bool`

```fern
<<71 pub function hop_by_hop(name: string): bool>>=
pub function hop_by_hop(name: string): bool {
  let n = name.len();
  if n == 10 {
    return name.eq_ignore_ascii_case("connection") || name.eq_ignore_ascii_case("keep-alive");
  }
  if n == 17 {
    return name.eq_ignore_ascii_case("transfer-encoding");
  }
  if n == 16 {
    return name.eq_ignore_ascii_case("proxy-connection");
  }
  if n == 7 {
    return name.eq_ignore_ascii_case("trailer") || name.eq_ignore_ascii_case("upgrade");
  }
  n == 2 && name.eq_ignore_ascii_case("te")
}

pub function end_to_end(h: HeaderMap): HeaderMap {
  let i = 0;
  while i < h.names.len() && !hop_by_hop(h.names[i]) {
    i += 1;
  }
  if i == h.names.len() {
    return h;
  }
  let out = headers.new();
  i = 0;
  while i < h.names.len() {
    if !hop_by_hop(h.names[i]) && !connection_names(h, h.names[i]) {
      out = out.append(h.names[i], h.values[i]);
    }
    i += 1;
  }
  out
}

pub function connection_names(h: HeaderMap, name: string): bool {
  let next = __field_at(h, "connection", 0);
  while true {
    let Some(at) = next else {
      break;
    };
    if __lists_token(h.values[at], name) {
      return true;
    }
    next = __field_at(h, "connection", at + 1);
  }
  false
}
```

### `72 function __lists_token(value: string, want: string): bool`

```fern
<<72 function __lists_token(value: string, want: string): bool>>=
function __lists_token(value: string, want: string): bool {
  let from = 0;
  let n = value.len();
  while from <= n {
    let end = from;
    while end < n && value[end] != 44 as u8 {
      end += 1;
    }
    if __token_at(value, from, end, want) {
      return true;
    }
    from = end + 1;
  }
  false
}
```

### `73 pub function (r: HttpResponse) body_text(): Result[string, BodyError]`

```fern
<<73 pub function (r: HttpResponse) body_text(): Result[string, BodyError]>>=
pub function (r: HttpResponse) body_text(): Result[string, BodyError] {
  if let BodyStream(st) = r.body {
    let (bytes, rest) = st.read_all();
    if let Some(fault) = rest.fault() {
      return Err(EndedEarly(fault));
    }
    return __body_utf8(bytes);
  }
  __body_utf8(r.body_bytes())
}

pub function method_ok(method: string): bool {
  __str_is_token(method)
}
```

### `74 function __str_is_token(s: string): bool`

```fern
<<74 function __str_is_token(s: string): bool>>=
function __str_is_token(s: string): bool {
  s.len() > 0 && __scan_set(s, 0, NOT_TCHAR) == s.len()
}
```

### `75 pub function method_idempotent(method: string): bool`

```fern
<<75 pub function method_idempotent(method: string): bool>>=
pub function method_idempotent(method: string): bool {
  method == "GET" || method == "HEAD" || method == "PUT" || method == "DELETE" || method == "OPTIONS" || method == "TRACE"
}

// method_safe says a method only reads (RFC 9110 section 9.2.1).
pub function method_safe(method: string): bool {
  method == "GET" || method == "HEAD" || method == "OPTIONS" || method == "TRACE"
}

pub function target_ok(target: string): bool {
  if target.len() == 0 || target[0] != 47 as u8 {
    return false;
  }
  let bs: [u8] = target.as_bytes();
  let Some(q) = __find_char(bs, 0, bs.len(), 63 as u8) else {
    return __query_ok(bs, 0, bs.len());
  };
  __query_ok(bs, 0, q) && __query_ok(bs, q + 1, bs.len())
}

pub function field_name_ok(name: string): bool {
  __str_is_token(name)
}

pub function field_name_lower_ok(name: string): bool {
  name.len() > 0 && __scan_set(name, 0, NOT_LOWER_TCHAR) == name.len()
}

pub function fields_ok(fields: HeaderMap): bool {
  let i = 0;
  while i < fields.names.len() {
    if !field_name_ok(fields.names[i]) || !field_value_ok(fields.values[i]) {
      return false;
    }
    i += 1;
  }
  true
}

pub function field_value_ok(value: string): bool {
  __scan_set(value, 0, FIELD_CTL) == value.len()
}

// An authority is a host and an optional port: no control byte, no space,
// no userinfo and no path, query or fragment delimiter.
pub function authority_ok(value: string): bool {
  for b in value.as_bytes() {
    if b <= 32 as u8 || b == 127 as u8 || b == b'@' || b == b'/' || b == b'?' || b == b'#' || b == b'\\' {
      return false;
    }
  }
  true
}
```

### Module introduction

```fern
<<module introduction>>=
// HTTP/1.1 request parsing and response construction.
```

### HTTP method properties

The predicates accept case-sensitive method names. Safe methods are GET, HEAD, OPTIONS, and TRACE. PUT and DELETE are also idempotent.

```fern
<<method properties>>=
pub function (s: string) is_http_safe_method(): bool {
  s == "GET" || s == "HEAD" || s == "OPTIONS" || s == "TRACE"
}

pub function (s: string) is_http_idempotent_method(): bool {
  if s.is_http_safe_method() {
    return true;
  }
  s == "PUT" || s == "DELETE"
}
```

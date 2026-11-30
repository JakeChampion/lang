# A repeated header section in the HTTP/1.1 parser, 2026-11-30

This note records one change for #12887. The parser of `std/http` now keeps
the bytes of the header section of the request before. When the next request
has the same bytes there, the parser uses the headers that it has.

## Why

On the nightly, `std/serve` is behind hyper and zap on some runs at 64
connections. The gap is 0.4% to 3.5% on five of the seven runs from
2026-11-24 to 2026-11-30. `net-c64-2026-11-10.md` found that
`http.parse_request_framed_from` is the largest function of the worker.
It scans each line of the head two or three times, and it compares each
name and value with the request before.

A client sends the same header section on each request of a connection.
A load generator does, and a browser and an API client usually do. Only the
request line changes.

## The change

`HttpFramed` has a new field, `fields`. It holds the bytes of the header
section that `request.headers` came from, from the first field line through
the empty line. It is `""` when the bytes are not known.

- The parser finds the end of the request line. It compares the bytes after
  it with `prev.fields`, in one call of the mismatch kernel.
- When the bytes are equal, the request has the headers of `prev`. The
  parser does not scan the field lines. It parses the request line, and it
  applies the rules for `Host`, `Expect`, the body and the connection as
  before.
- When the bytes are not equal, the parser does all the work, as before.
  When the headers that it finds are equal to the headers of `prev`, it
  copies the header section into `fields`. So the second request with a
  header section pays for one copy, and the requests after it pay nothing.
- A caller that gives `framed_none()` each time, as `std/tcp/serve` does,
  pays nothing.

The result is the same as a parse without `prev`. The limits apply to the
request line and to the full head on the two paths.
`tests/stdlib/http_request_bytes_test.fern` compares the two paths for 19
request lines, with three header sections, three sections kept, six
endings and 16 sets of limits.

## Measurement

`scripts/net-bench.d/hello.fern` for `x86-64-linux`, one worker, under
callgrind. `oha` sent 20,000 requests, then 40,000, on 64 connections. This
is the procedure of `net-c64-2026-11-10.md`.

| worker, 60,000 requests | main dbff0d55 | with the change |
|---|--:|--:|
| instructions | 488,736,215 | 371,379,831 |
| instructions for each request | 8,145 | 6,190 |
| `http.parse_request_framed_from`, for each request | 2,766 | 985 |
| `http.__shared_string`, for each request | 431 | 151 |

That is 24.0% fewer instructions in the worker. The allocation gates did
not move: `TestSelfHostFramingAllocs` and each
`TestSelfHostServeAllocsPerRequest` test pass with their pins.

This note gives no request rate. The load generator shares the cores of
this container with the server, and three runs of each binary did not
agree. The nightly gives the rate.

## What the inliner decides

The serve loop allocates nothing for each request only while
`http.__request_head` is spliced into its two callers. The inliner splices
a function with two callers when it has 100 instructions or fewer
(`seminline.max_shared_insts`). The function had 84. The first form of
this change gave it 101, and each request then cost one allocation: the
`Length` value of the body framing, in a box. The change keeps the new
steps in `__head_span` and `__head_fields`, and the function has 92.

## What is left in the parser

| instructions for each request | where |
|--:|---|
| 125 | `__bytes_are`, for the method, the target and the header section |
| 122 | `__host_ok`, a loop on each byte of the `Host` value |
| 83 | `eq_ignore_ascii_case`, which finds `Host` and the other fields that have a rule |
| 58 | `__token_end`, for the method |

## How to rerun

Do the steps of "How to rerun" in `net-c64-2026-11-10.md`.

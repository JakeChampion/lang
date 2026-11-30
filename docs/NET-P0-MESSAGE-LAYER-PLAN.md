# P0: the per-request framing path, measured and planned

Status: [record] done; #9853 is closed, and the framing path and the serve loop allocate nothing per hello request.

Note: #12725 changed the `std/async` API that this record names: one future family over `Future[T]`, typed wakes, and deadlines as instants. `docs/ASYNC.md` describes the current surface.

What is left of #9853's byte-based message layer and its exit criterion B
(zero allocations per request in the framing path for the hello handler),
planned from a measurement of what the path allocates today. It also records
what #8635, the two-word `[u8]`, still owes P0, which turns out to be nothing.
§6 takes the serve loop's own per-request allocations to zero as well, the
count half of exit criterion A, reached at §6.2's slice 11.

## 1. What the framing path allocates today

A hello request, `GET /` with `Host`, `User-Agent` and `Accept`, parsed by
`http.parse_request_framed_from`, and an `http.ok("hello")` response
serialized by `http.serialize_response_to_bytes`. Allocations are
`__heap_alloc_count()` deltas over 1,000 iterations, x86-64, at `origin/main`
411e0f893.

| Compiler | Parse | Serialize |
| --- | ---: | ---: |
| Self-host | 69 | 17 |
| Native | 68 | 21 |

`FERN_RC_TRACE` attributes one self-host parse:

| Allocations | Where |
| ---: | --- |
| 38 | 19 strings, each built by two copies: `__bytes_string` copies the range into a fresh `u8[]`, then `string_from_bytes_unchecked` copies that array into the string |
| 7 | `HeaderMap.append` growing two string arrays, one push at a time |
| 3 | `utf8.from_bytes` on a field value, copying a range it was just handed as a copy |
| 2 | the empty body of a `GET`, built as a stream over no bytes |
| 19 | the head parse's helpers: `Result`, `Option` and tuple boxes between them, and the arrays `HeaderMap.get_all` builds |

The native trace names callers, and it shows five framing rules each calling
`HeaderMap.get_all`. Each call builds an array only to read its first element
or its length.

Of the serializer's 17, `http.ok` builds the response and accounts for 4;
that is the handler's cost. The other 13 are framing. The head is built as a
`string` by five concatenations and then copied into the builder.

The native column had one cause of its own, which slice 2 removed. Every
read of a `const` array allocated a fresh copy of it on native: 100 reads of
a four-element `u8[]` constant cost 100 allocations, where the self-host
costs 0. `std/http`'s `NOT_TCHAR` and `FIELD_CTL` scans paid it per header.

The `fip` codec of `docs/FIP-HTTP-CODEC.md` is the same work at 0 on both
compilers. Rerun on the self-host at the same commit, its baseline variant
went from the 86.4 allocations per request recorded there to 117.3. The
stricter parse rules since that record added steps, and each one allocates.

## 2. What #8635 owes this

Nothing. The epic's principle 2 (#9851 §3) already says that a small view
pins its whole buffer, so the parser's outputs into `HttpRequest` are owned
copies and only the streaming body borrows. The parse runs over the buffer
by offset, and its findings are scalars. So no view escapes into a request,
and the message layer needs neither a two-word `[u8]` nor a new escape rule.
The table above says the same: nothing in it is a view the layer could have
kept instead of copying.

The rest of #8635 has moved on since it was filed:

- **Native.** The slice header it would retire has been reference-counted
  since #8406, so it no longer leaks. Changing native's representation now
  is new native-only surface, which the freeze (`docs/NATIVE-FREEZE.md`)
  does not admit.
- **Self-host.** `[u8]` is already one tagged word with no header box
  (`docs/string-log/2026-10-02-byte-views.md`). Its escape diagnostics, E063 and
  E065, cover returns and records (`docs/string-log/2026-10-03-view-diagnostics.md`).
- **What is left.** Slicing a `[u8]` copies on the self-host. A zero-copy
  sub-range view is the one piece no shipped work covers. Nothing in P0
  needs it. P3's streaming body hands the handler owned chunks.

## 3. Slices

One PR each, in this order. Each one moves the gate in slice 1 down, never
up.

1. **The gate.** A per-request allocation census of the framing path: the
   parse and the serialize of the request in §1, counted separately. It runs
   on both compilers, in `internal/testing/e2ecompiler` with a twin in
   `internal/testing/e2e`, and pins today's counts as a ratchet that may only fall.
2. **Native: a `const` array is static.** A read of a `const` array reads one
   immortal copy instead of building a new one. This is a native bugfix,
   referenced on #4451, with its own issue, allocation-count test and PR.
   Done for #11471: the new `const.arr` op places each constant scalar
   array once in static data. The Go compiler's parse fell from 50 to 43
   allocations per request on x86-64, 60 to 53 on arm64 and 56 to 49 on
   wasm; the serialize stayed at 6.
3. **One copy per kept string.** `string_from_bytes_range_unchecked` copies a
   byte range straight into a string, so the method, path, version and each
   header name and value cost one allocation instead of two. The self-host
   parse fell from 69 to 59. The other nine double copies of the 19 are the
   lowercasing in slice 5 and the path decode. Native keeps two copies, since
   its string constructor takes an array.
4. **Lookups that do not allocate.** The framing rules walk the map by
   index instead of asking `get_all` for an array, which also stops them
   lowercasing a literal key on every lookup. The self-host parse fell from
   59 to 48, and native's from 68 to 54 on x86-64. What `append` costs as the
   map grows is still to measure.
5. **Names compared, not lowercased.** `HeaderMap` keeps a name as it came
   off the wire and compares names ASCII-case-insensitively. That removes the
   lowercasing copy per header. HTTP/1.1 field names are case-insensitive, so
   only iteration order and spelling are observable, and both keep what the
   client sent. The self-host parse fell from 48 to 42 on every target,
   and native's from 54 to 50 on x86-64.
6. **A bodiless request carries no stream.** The empty body is one shared
   value, not a stream built over zero bytes. Its first part is in the
   compiler: on the self-host a payloadless `Option` or `Result` (the
   stream's `None` source, an `Ok(())`) is one static block per tag, as a
   payloadless variant of a user enum already was, so the self-host parse fell
   from 42 to 41. `__alloc_u8(0)` is a static empty array too (#11507), as it
   is on the Go compiler, which takes the zero-length body copy off the
   self-host parse: 41 to 40. A shared `Stream` needs constant records with
   pointer fields.
7. **The head serializes into the builder.** The status line and fields are
   pushed into the one builder the body goes into, with no intermediate
   `string`. Serialize fell from 13 to 4 on the self-host and to 6 on the Go
   compiler: the builder, its storage and its result, and the boxes left
   between the helpers.
8. **What is left, then the donor boundary.** §5 attributes the residue
   after slices 2 to 7. Most of it is not what a donor would provide, so
   slice 8 is the series in §5.3, with the donor itself last.

## 4. Exit

Criterion A's count half, `__heap_alloc_count()` deltas of 0 per request,
is §6. Its gate counts the whole serve loop over 100k requests on x86-64
and 10k on arm64 under qemu, pinned at 0 on both since slice 11 (the
slices settled the figure over 2,000 rounds on x86-64 alone, since a
steady loop allocates the same number of times on every request). On
wasm it read 8.29 per request, all of it the runtime's host-call
plumbing and a re-parse after an empty read; #11770 took it to 0, and
the wasm leg over 10k requests under wasmtime pins it there
(`docs/rc-log/2026-10-07-c-the-wasm-runtimes-host-calls-take-no-block-per-call.md`). The bump
half, held over 100k requests by `TestBumpPerRequest` and
`TestSelfHostBumpPerRequest`, is unchanged.

Criterion B of #9853 is met when the gate reads 0 for the framing path on
both compilers with the hello handler, which needs slice 8. It reads 0
for the parse and the serialize on every target since §5.3's slice 8. The
Go compiler's backends were retired on 2026-10-05
(`docs/NATIVE-FREEZE.md`), so the self-host is the only compiler the
criterion still names. Slices 3 to 7
are each worth landing alone, because every server pays them per request
whatever its handler does.

## 5. The residue after slices 2 to 7

### 5.1 Measured

One parse and one serialize of the §1 request, traced allocation by
allocation at `origin/main` d1cfbd282 (`FERN_RC_TRACE=1 FERN_RC_TRACE_DEEP=1`
on the self-host, `FERN_RC_TRACE=1` on the Go compiler, resolved with
`addr2line`). The totals are the gate's pins.

| Compiler, target | Parse | Serialize |
| --- | ---: | ---: |
| Self-host, every target | 40 | 4 |
| Go compiler, x86-64 | 43 | 6 |
| Go compiler, arm64 | 53 | 6 |
| Go compiler, wasm | 49 | 6 |

Each allocation falls in one of three classes:

- **Kept.** What the handler sees: the request box, its strings, the header
  map and its arrays, the body. A reuse donor is what removes these.
- **Wrapper.** The parse's own result, `HttpFramed` and the `Framed` case
  around it, which the serve loop unpacks at once.
- **Scratch.** A temporary nothing keeps. A compiler or stdlib fix removes
  it, with no donor.

The self-host parse is 13 kept, 2 wrapper and 25 scratch:

| Allocations | Scratch | Where |
| ---: | --- | --- |
| 3 | `HeaderMap.append` takes a fresh box for `HeaderMap { ...h, … }` and frees the old one: the spread does not reuse the box it consumes | `headers.fern` `append` |
| 14 | `Option`, `Result`, tuple and `__Head` boxes returned between the head parse's helpers: `Some(v)` per field value, `Ok(h)`, `Ok(p)`, `Ok(joined)`, `Length(n)` and its `Ok`, `__Head` and its `Ok`, the request-line and `__framed_body` tuples, the `line` default tuple, the `Some(0)` length | `__field_value`, `__request_line`, `__head`, `__framed_body`, `__http_content_length` |
| 2 | `headers.new()` for a default overwritten before it is read, and for the trailers of a request that has none | `__head`, `__framed_body` |
| 6 | request-target scratch: the method and path strings built only to pass to `http.request_target`, the decoded `u8[]`, a string copy made only to check its UTF-8, the empty first segment, the segments array | `__request_line`, `__decoded_path`, `__joined_segments` |

The serialize's 4 are the builder's two blocks, the copy `buf_take_bytes`
makes of its contents, and the `phrases` `string[]` literal in
`http.status_text`, rebuilt per call because the static constant pool holds
scalar arrays but not arrays of strings.

The Go compiler's 43 on x86-64 are 8 kept, 2 wrapper and 33 scratch. It
reuses the `append` box and does not box `Some(v)`, but:

- every `string_from_bytes_range` goes through a temporary `u8[]`, 9 in
  all;
- every empty `[]` allocates, 8 in all;
- the default `Length(0)` is boxed;
- `http.status_text`'s `codes` literal is not static.

arm64 adds 10 and wasm adds 6, from strings the x86-64 backend keeps inline
and from per-target boxing of `Some(v)`.

### 5.2 What a donor buys

At most the 13 kept allocations on the self-host, and 8 on the Go
compiler. The 25 scratch allocations would still be there under a donor, so
the scratch goes first. Each piece is a fix every program gets, not only a
server, which is what slice 8 was meant to buy.

### 5.3 Slices

In this order, one PR each. Compiler slices are self-host first. A Go-compiler
twin is a needless-allocation bugfix under `docs/NATIVE-FREEZE.md`, referenced
on #4451, as slice 2 was.

1. **A record field may hold a static box.** `[]` was already a static box,
   but the self-host's static-box plan admitted only scalar fields, so
   `HeaderMap { names: [], values: [] }` was built per call. A field now
   holds another static box's address, so every `headers.new()` is one
   static box. Done, after slice 2: parse 37 to 35. The trailers' map and
   the default map are static, and the parse's own map starts from the
   static box, which its first append copies.
2. **`h = h.append(…)` reuses `h`'s box.** At every call in the parse the
   caller's `h` dies at the call, and the Go compiler already writes the
   spread `HeaderMap { ...h, … }` into it; the self-host took a fresh box.
   The self-host's ownership inference counted a parameter only when
   something anchored to it was carried out, and an update that replaces
   every reference field carries out nothing of its base. Done: a record
   update now carries its base, so `h` is counted and the update pairs with
   its box (`docs/rc-log/2026-10-04-b-an-update-carries-its-base.md`).
   Parse 40 to 37, every append reusing the fresh box the map starts from;
   once slice 1 makes that box static the first append copies it, and the
   two together reach 35.
3. **An array of string literals is static.** A string literal is a static
   box, so a field or element holding one is a constant word. `phrases` and
   any record or array of literals join the constant pool. Done: serialize
   4 to 3.
4. **The request target decodes without scratch.** A target with no `%` and
   no dot segment is the range itself, one string. One that needs decoding
   checks its UTF-8 over the bytes, not over a copy. The two strings handed to
   `http.request_target` are read as ranges of the buffer. Done: the request
   line hands `__target_path` its range of the buffer, and a path that needs
   work is decoded and has its dot segments removed in one byte array, with
   UTF-8 checked only when an escape decoded past ASCII. Parse 35 to 28 on
   the self-host.
5. **The head parse returns by writing, not by boxing.** The helpers that
   return a tuple, `Option` or `Result` once per request are the 14 rows
   above. Which fix applies is decided by the first measurement of this
   slice: a niche `Option` of a pointer, which the Go compiler already has,
   removes `Some(v)` for every program; the rest is either an unboxed
   return of a small tuple or enum through the caller's frame, or the
   `docs/FIP-PACKET-PROTOCOL.md` shape of the parse writing its findings
   into the state it threads. The compiler fix is preferred where it
   covers the case, since every caller gains. Removes 14. Parse 29 to 15.
   Done, by neither of the two return conventions. The measurement put
   the 14 in helpers each called from one place, whose box the caller
   takes apart at once, so the semantic inliner (`seminline`) now splices
   a function called from one place whatever it computes, emits no body
   for it once nothing else names it, and reads a tuple, record or variant
   built and only read off its construction, through the phis that join
   its returns, instead of allocating it. That is a fix every program
   gets on every target, wasm included, with no change to how a call
   returns. Parse 28 to 15 on the self-host. The
   gate's probe hands the request to a function that is not spliced, as a
   server hands it to its handler, so it counts what a server keeps.
6. **The donor boundary.** What is left is the kept and wrapper rows and the
   serialize's builder and copy. The connection record owns a request
   record and a write buffer. The parse fills the request in place, the
   handler borrows it, and the response is serialized into the connection's
   buffer and sent from there. Designed against the residue slices 1 to 5
   leave, which sets what has to be donated.

   The residue, traced at `origin/main` 612791ce2: the self-host parse's 15
   are 13 kept (8 strings, the method, the path and three names and
   values; the two field arrays; the field map; the body's stream; the
   request), the `HttpFramed` wrapper, and the `Ok` box
   `__parse_header_bytes` returns, which has four callers, so the inliner
   leaves it a call. The serialize's 3 are the builder's two blocks and the
   copy `buf_take_bytes` makes.

   Done for the parse, by sharing instead of filling in place. Filling in
   place needs strings and arrays a parse may rewrite, which Fern does not
   have, and a handler that keeps its request, or parks holding it, would
   make the donor shared anyway. The serve loop keeps the request it took
   last, on any connection, less any body (`http.framed_kept`), and every
   parse takes it as `prev`: a string it would copy that holds the same text as `prev`'s at
   the same place is `prev`'s, a field block repeating `prev`'s is `prev`'s
   map, and a bodiless request repeating `prev` is `prev`, framing
   included. The parse also keeps the bytes of the header section, and a
   request with the same bytes there takes `prev`'s map without a scan
   (`docs/benchmarks/net-repeated-fields-2026-11-30.md`). A value is immutable, so sharing an equal one is the same
   whoever else holds it: no uniqueness check, no new language surface and
   no compiler work, the same on both compilers and every target. Parse 15
   to 1 on the self-host, and 43, 53 and 49 to 1 on the Go compiler, for a
   client repeating its request. A request that differs pays for what
   differs: a new path costs the path, the request and its framing. The
   donor is one per loop rather than one per connection because a donor
   per connection is a head held by every idle keep-alive connection: 3.2
   KiB each in the held-connection gate, against its 1 KiB bound. A parse
   with no request before it (`http.parse_request_framed`) builds its
   request fresh, so a caller it is spliced into still keeps the request in
   registers; the checks against an empty donor cost the `http_hello`
   bench, which parses that way, 2% more instructions on x86-64, and the
   same rounds parsed with the donor cost 10% fewer than before.

   Left after it: the `Ok` box, slice 7, and the serialize's 3, slice 8.
7. **A small variant returns without a box.** `Ok(h)` of a function with
   several callers, and `Framed(f)` of the parse itself, are built only for
   each caller to take apart at once. Done on the self-host: a variant whose
   payloads fit a word, from a function whose every caller takes it apart,
   is returned as its position with the payload in a second register
   (`docs/SELFHOST-SSA-BACKEND.md`, "A variant returned in two words"), and
   is never built. Parse 1 to 0 on all three targets; the gate's probe now
   parses from two call sites, so the `Framed` of a parse that is not
   spliced into its caller is counted too, and it was 2 before. `std/serve`
   gets the `Ok` but not the `Framed`: it keeps the framing whole, holding
   the tail it parsed past a request in its tuples and in-flight records, so
   its parse stays unpaired and builds the box it hands on.
8. **The response is serialized into a buffer the connection keeps.** A
   builder cleared instead of freed, with the reply sent from it, removes
   its two blocks and the copy. Done: the serve loop keeps one builder,
   per loop rather than per connection for the reason the donor is, and
   `http.serialize_response_into` writes each reply into it. Two builtins
   carry it: `tcp_send_buf(fd, b, from)` sends the builder's bytes in
   place, and `buf_clear(b)` empties it and keeps its storage. A short
   write still copies what the kernel did not take into the connection's
   pending bytes. The burst's corked replies are what the builder holds,
   so corking no longer concatenates arrays. The loop's `Date` is a field
   line formatted once per second and written beside the handler's
   fields, where it had been added to the response with `with_header`
   after a `get_all` lookup, both of which allocated per request.
   Serialize 3 to 0 on all three targets.

## 6. The serve loop's own allocations

### 6.1 Measured

The framing gate counts the parse and the serialize, called as the loop
calls them. What the loop does around them is counted by
`TestSelfHostServeAllocsPerRequest`. It serves a hello handler on one
keep-alive connection, with `/count` answering `__heap_alloc_count()`.
Between two counts, 2,000 hello requests cost 30 allocations each on
x86-64 at `origin/main` ac29eede9, and the gate was pinned there as a
ratchet. Each slice moves the pin, and §6.2 records each move.

The rows below are attributed from a `FERN_RC_TRACE` trace of a plain
build, 1,200 keep-alive requests after 200 warm ones, each allocation's
site and caller resolved against the linked binary's symbol table (`nm -n`),
at `origin/main` 5001ec0 with the gate at 15. Every row fires exactly once
per request, so the attribution is a count, not a judgement. (A `-g` build
is not the one to attribute with: the semantic passes keep every value a
source variable names whole for the debugger, so `seminline`, `semoption`
and `sempair` all skip `dbg_vals`, and the same server allocates 43 times
per request there.)

| Allocations | Where |
| ---: | --- |
| 1 | `__fern_reactor_wait` built its kernel-facing events scratch, 792 bytes for 64 `epoll_event`s and a header, and freed it per wait (slice 6) |
| 1 | `__serve_read`'s `(conns, eof)` tuple |
| 1 | the read's one copy of what it took (`__bytes_range`) (slice 9) |
| 3 | the parse: the `Framed` box the loop kept whole until slice 11 (§5.3's slice 7), and two in `__request_head` until slice 10: its head record, and the `Length(n)` framing the record carried. A server calls two parse entry points, so `__request_head` had two callers and stayed a function, where the framing probe's one caller has it spliced and read apart |
| 3 | `__serve_start`: the `Task`, its closure and `run_task`'s `Done`, for a handler that never parks (slice 5) |
| 1 | `__serve_wire`'s `__Wire` record: the tail and whether the connection persists, which follows from the tail (slice 6) |
| 3 | `__serve_send_out`'s, `__serve_produce`'s and `__serve_ready`'s `(conns, sent)` and `(conns, more)` tuples: each has several callers, so it is not spliced, and each caller takes the tuple apart at once (slice 6, and slice 8 for the two that may suspend) |
| 2 | the handler's `http.ok`: the `HttpResponse` and its `BodyText` (the header maps were static already); a static record since slice 7 |

The trace shows no `.with` copying a connection array: every update of
`__Conns` writes its arrays in place, as the Go compiler does. The earlier
reading of the `-g` trace put four allocations there; they were the
debugger's.

### 6.2 Slices

In this order, one PR each, each lowering the pin. A fix in the compiler
is preferred where it covers a case, since every program gains.

1. **The gate and this plan.** Done.
2. **A read copies once, and compaction copies only what is left.**
   Done: a read into an empty buffer is one copy of the bytes it took, made by one
   `__alloc_u8` and written in place, where `scratch.take(n)` and
   `concat` each grew an array by appending. Compaction copies the same
   way, and a buffer whose requests were all answered becomes the shared
   empty array. 30 to 22. The read's one copy was left, a per-byte
   loop over at most one 4 KiB read where the builder pushed in bulk,
   until slice 9.
3. **The reactor fills an events array the loop keeps.** Done:
   `Driver.wait_into` writes a wait's readiness pairs into an array the
   caller passes `own`, so each `.with` writes in place, and a readiness of
   -1 ends the pairs when fewer arrive than fit. The loop makes its array
   once, with `async.event_room(64)`. `wait(max, timeout_ms)` stays, as the
   trait's default over a fresh array. 22 to 15.
4. **The per-connection arrays are updated in place.** Nothing to do: the
   §6.1 trace, resolved by symbol, shows every `.with` on a `__Conns`
   field writing in place. The row came from the `-g` build.
5. **A handler that answers at once costs no task.** Done: `async.call_start`
   runs `handler(req, plat)` under a fresh task record through a trampoline
   that takes the call's parts rather than a closure, so a handler that
   returns at once builds no closure, no `Task` and no status box, and the
   record is handed back freed; one that parks is held as an `async.Call`,
   which `call_resume` and `call_cancel` run on through the same trampoline,
   so the frames the park saved are the frames the resume rewinds. Two
   boxes stood in the way of the status returning in two words. The
   trampoline's `Done` was kept whole by `call_resume`'s body after that
   body had been spliced into its one caller: a dead body is no caller, so
   `sempair` leaves it out. `__serve_start`'s `HandlerDone` sat beside a
   two-payload `HandlerParked(flight, wait)`, so the wait now lives in the
   flight, and the streamed-body lambda, which returns the start whole and
   cannot pair, takes it apart and builds it again on its own path. 13 to
   10.
6. **The helpers' tuples and records.** By the compiler where a pairing
   or a splice covers them, otherwise by threading state the way the
   parse does. The reactor's row is done: the kernel writes its events
   into the array `wait_into` is given, behind its length word, and each
   is turned into its pair where it lies (from the last down for epoll,
   whose events are smaller than a pair; upwards for kqueue, whose are
   larger, so Darwin takes half the room per wait). 10 to 9. The wasm
   wait still builds its pollable list and slot table per wait. `__Wire`
   is gone: `__serve_wire` returns the tail alone, and whether the
   connection persists follows from it, a close-delimited tail being what
   ends it (`__tail_keeps`); the pair it returned first was refused by the
   pairing, since the file-body path reaches the reader's trait methods and
   a function that may suspend is never paired. 9 to 8. Partly
   done: a tuple of two values that each fit a word,
   returned by a function whose every caller takes it apart,
   returns in two words as a variant does (`sempair`,
   `docs/SELFHOST-SSA-BACKEND.md`), so `__serve_read` and
   `__serve_send_out` lose their boxes: 15 to 13. `__serve_produce` and
   `__serve_ready` kept theirs until slice 8: each reaches an indirect call
   (a chunk producer, the stop callback), which the suspension classifier
   counts as able to park once a program has a park in it. The three-word
   tuples are left for a splice or for threading.
7. **The handler's response.** Done for a constant response, by the
   compiler: a constructor leaf, a function that only builds its result
   from its parameters and literals, is spliced into the calls whose
   arguments are all literals (`seminline.constructor_leaves`), so
   `http.ok("hello")` in a handler is one static record, the way a nullary
   constructor's result already was. `http.ok` has two callers in the gate's
   server, so it was never spliced before and built its `HttpResponse` and
   `BodyText` per request. 8 to 6. A response built per request from what
   the request holds is the donor model of §5.3's slice 6, still to do.
8. **A function that may suspend returns in two words.** Done, by the
   compiler: the pairing refused any function the suspension classifier
   marks, because the suspend pass put its mode test, a call, between a
   paired call's result store and the read of the word beside it. The
   pass now keeps that read in the site's group with the call and its
   store (`suspend.group_end`), and `sempair` no longer asks the
   classifier, so `__serve_produce` and `__serve_ready` return their
   tuples in two words. 6 to 4.
9. **The read lends the loop's scratch.** Done: a read into an empty
   buffer lends the loop's one 4 KiB scratch to the connection for the
   event, shortened to the bytes read with the bytes floor's
   `__arr_set_len`, so a request that arrives whole and is answered
   within the event is never copied; what the event leaves unanswered is
   copied out when the event is done with the connection
   (`__serve_compact`, and a parked connection's read at once), the
   shared empty array when nothing is left. The loop stops reading at a
   short read rather than probing for `-EAGAIN`, which the level-triggered
   wait makes safe and saves the probe's syscall per request. A second
   read in one event, which only a request of 4 KiB or more makes, takes
   the scratch back first. 4 to 3. Left on the path: the parse's three.
10. **A construction read apart is spliced into its few callers.** Done,
   by the compiler: a function called from two places whose every return
   is a construction, one of them a box the pair return keeps (a record,
   a tuple of other than two, a construction holding another), is spliced
   into each caller that reads the result apart, once the functions called
   once have folded (`seminline`'s `shared_spliceable`; a copy made
   earlier carried a caller past the splice budget before the function
   called once from it was ready). The copy saves the box at that call;
   the body stays where a caller keeps the result whole. `__request_head`
   returns `Ok(head)` to the two entry points a server reaches (an entry
   point nothing calls is no caller): the `Result` was paired (§5.3's
   slice 7), the head record it carried was not, and the `Length(n)`
   framing stored in the record was passed whole to `__framed_body`. Read
   apart in `http.parse_request_framed_from`, neither is built. A record
   read by its fields counts as taken apart now (`sempair.reads_apart`),
   for the pairing's own test as for this one. The task trampolines
   `run_task` and `run_task_call`, which the suspend pass knows by name,
   are `@noinline` so the rule never splices them. 3 to 1. Left on the
   path: the `Framed` box the loop keeps whole. Cost: the self-built
   compiler grows 4.6% (`.github/selfhost-driver-sizes.txt`, a copy of
   each body spliced into a second caller) and makes 0.6% fewer
   allocations compiling itself, in the same wall time.
11. **The loop carries the parse's framing apart.** Done: 1 to 0, exit
   criterion A's count half. The loop kept the `HttpFraming` whole, as the
   `tail` its tuples, `__serve_start` and a flight carried, so the parse
   stayed unpaired and built the `Framed` box its every caller then took
   apart. `std/serve` now takes the framing apart at the parse
   (`__serve_behind`): what is behind the request as a `__Behind`
   (`Pipelined`, `Idle`, `Expecting`, `Illformed(status)`) and the framed
   request beside it, carried in the loop's locals and in `__serve_took`'s
   tuple, with a request the loop already holds standing in where there is
   none, since a fresh `http.framed_none()` is three boxes. Two compiler
   changes made that enough. A leaf may take a variant apart
   (`seminline.leaf_word`): a function under the leaf budget that reads a
   variant parameter's position and payload and builds a tuple or variant
   of words is spliced into every caller, as a scalar leaf is, so
   `__serve_behind`'s match sits at each parse call and the parse returns
   in two words. And a dying box is carried to the construction that can
   take it (`ssarc.carried_pairs`): the carry across blocks used to stop at
   the first block that built anything, so the `Illformed(status)` box on
   the malformed arm, which the connection table cannot serve, left the
   table's rebuild after the join to allocate (176 bytes per request); the
   route is now by slot count, past constructions of other counts, which
   pair with nothing while the donor is held. `TestSelfHostReuseCarry`
   pins the shape. Nothing is left on the hello path; what the loop costs
   for a body, a pipelined burst, a parked handler or a short write is
   §7's.


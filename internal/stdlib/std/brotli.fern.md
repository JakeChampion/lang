# Brotli compression and decompression

This module encodes and decodes Brotli data under RFC 7932.

## Model

The decoder reads the stream through a 64-bit bit buffer. It decodes each prefix code with a lookup table. The decoder writes literals, copies and dictionary words directly into the output. Input is a borrowed byte view.

## Contracts

`max_out` bounds the output size. Truncated input, malformed streams, and output limits produce distinct errors. A successful result owns its decompressed bytes.

A stream that ends before the decoder has the bits it needs is truncated. This rule also applies when the missing bits make the rest of the stream look malformed.

## Executable example

```fern test name=std-brotli-example
import "std/brotli";
import "std/string";

function main(): i32 {
  let text = "to be or not to be, that is the question".repeat(8).bytes();
  let packed = brotli.compress(text);
  if (packed.len() >= text.len()) { return 1; }
  let Ok(plain) = brotli.decompress(packed, 4096) else { return 2; };
  if (plain != text) { return 3; }
  match (brotli.decompress(packed, 16)) {
    Ok(bytes) => { return 4; },
    Err(e) => {}
  }
  return 0;
}
```

## Module assembly

```fern
<<*>>=
// This module decodes Brotli data under RFC 7932.
import "std/brotli/dictionary";
import "std/brotli/encoder";
import "core/cmp";
import "core/error";
import "std/array";

<<Compress a stream>>

<<Errors>>

<<Decompress a stream>>

<<Read bits>>

<<Read meta-block headers>>

<<Build prefix code tables>>

<<Read prefix codes>>

<<Read the meta-block codes>>

<<Decode commands>>

<<Expand dictionary words>>

<<Constant tables>>
```

## Errors

```fern
<<Errors>>=
pub enum BrotliError { Truncated, Malformed(string), TooLarge }

pub function (e: BrotliError) to_string(): string {
  return e.message();
}

impl error.Error for BrotliError {}

impl cmp.Display for BrotliError {}

pub function (e: BrotliError) message(): string {
  match (e) {
    Truncated => {
      return "brotli: truncated";
    },
    Malformed(what) => {
      return "brotli: malformed: " + what;
    },
    TooLarge => {
      return "brotli: output past the limit";
    }
  }
}
```

## Decompress a stream

The decoder state `__D` holds the bit reader, the output and the four last distances. It also holds the codes of the current meta-block. The functions that read headers take the state and give it back. A function that reads a value puts it in `v`. A failure sets `failed`, and each later step then gives the state back unchanged.

Before a meta-block, `__reserve` gives the output room for all of its bytes. `pos` counts the input bytes that the bit buffer took. Past the end of the input the buffer takes zero bytes, and `pos` continues to count them. Thus `__past` tells when the decoder used bits that the input does not have.

```fern
<<Decompress a stream>>=
pub function decompress(input: [u8], max_out: i32): Result[u8[], BrotliError] {
  let d = __window(__start(), input);
  let window = d.v;
  while (!d.failed && !d.last) {
    d = __mb_header(d, input);
    if (!d.failed && __past(d.pos, d.cnt, input.len())) {
      return Err(Truncated);
    }
    if (!d.failed && d.out.len() + d.v > max_out) {
      return Err(TooLarge);
    }
    d = __mb_body(d, input, window, max_out);
  }
  if (d.failed) {
    return Err(__error(d, input));
  }
  if (__past(d.pos, d.cnt, input.len())) {
    return Err(Truncated);
  }
  return Ok(d.out);
}

struct __D { pos: i32, buf: u64, cnt: i32, v: i32, failed: boolean, what: string, last: boolean, raw: boolean, lens: i32[], syms: i32[], tab: i32[], offs: i32[], cat: __Cat, m: __Mb, out: u8[], cap: i32, r0: i32, r1: i32, r2: i32, r3: i32 }

function __start(): __D {
  let none: u8[] = [];
  let c = __Cat { n: 1, types: 0, lens: 0, left: 0 };
  let m = __Mb { lit: c, cmd: c, dist: c, btab: [], postfix: 0, direct: 0, modes: [], fixed: [], lmap: [], dmap: [], ltab: [], ctab: [], coff: [], dtab: [], dcodes: [] };
  return __D { pos: 0, buf: 0u64, cnt: 0, v: 0, failed: false, what: "", last: false, raw: false, lens: [], syms: [], tab: [], offs: [], cat: c, m: m, out: none, cap: 0, r0: 4, r1: 11, r2: 15, r3: 16 };
}

function __fail(own d: __D, what: string): __D {
  if (d.failed) {
    return d;
  }
  return __D { ...d, failed: true, what: what };
}

function __error(d: __D, input: [u8]): BrotliError {
  if (__past(d.pos, d.cnt, input.len())) {
    return Truncated;
  }
  return Malformed(d.what);
}

// True when the reader used more bits than the input holds.
@inline
function __past(pos: i32, cnt: i32, n: i32): boolean {
  return pos > n && (pos - n) * 8 > cnt;
}

function __mb_body(own d: __D, input: [u8], window: i32, max_out: i32): __D {
  if (d.failed || d.v == 0) {
    return d;
  }
  let end = d.out.len() + d.v;
  d = __reserve(d, end, max_out);
  if (d.raw) {
    return __raw(d, input);
  }
  d = __mb_codes(d, input);
  if (d.failed) {
    return d;
  }
  let m = d.m;
  return __commands(d, input, m, end, window);
}

function __raw(own d: __D, input: [u8]): __D {
  let len = d.v;
  d = __align(d, input);
  if (d.failed) {
    return d;
  }
  let at = d.pos;
  if (at + len > input.len()) {
    return __fail(__D { ...d, pos: at + len }, "truncated");
  }
  let out = d.out;
  d = __D { ...d, out: [] };
  out = __joined(out, __bytes_range(input, at, at + len));
  return __D { ...d, out: out, pos: at + len };
}

// The bytes past a copy that a block of 16 bytes can write.
const SLACK: i32 = 64;

// Gives the output room for `n` bytes, so that the appends do not copy it.
// The room at least doubles, up to `limit`. Thus a stream of many small
// meta-blocks copies the output a few times only. The copy of a match
// writes 16 bytes at a time, so the room has SLACK bytes more.
function __reserve(own d: __D, n: i32, limit: i32): __D {
  unsafe {
    if (n + SLACK <= d.cap) {
      return d;
    }
    let want = cmp.max(n, cmp.min(d.cap * 2, limit)) + SLACK;
    let room = __alloc_u8(want);
    __arr_set_len(room, 0);
    let old = d.out;
    d = __D { ...d, out: [] };
    return __D { ...d, out: __joined(room, old), cap: want };
  }
}

function __joined(own out: u8[], more: u8[]): u8[] {
  let i = 0;
  while (i < more.len()) {
    out = out.append(more[i]);
    i += 1;
  }
  return out;
}
```

## Read bits

The bit buffer holds `cnt` unread bits, the least significant bit first. Bits above `cnt` are zero or are the next bits of the input. A refill reads eight bytes at once while eight bytes are left. Near the end `__tail` reads one byte at a time, and past the end it reads zero bytes. Each refill leaves at least 56 bits.

The refill functions are inline, and the compiler keeps their result in registers. Thus the decoder loop can use them without an allocation.

```fern
<<Read bits>>=
struct __Fill { pos: i32, buf: u64, cnt: i32 }

// Refills the bit buffer. `fast` is the last position that has eight input
// bytes after it. The test of `pos >= 0` lets the compiler drop the bounds
// check of the eight-byte read.
@inline
function __refill(data: [u8], pos: i32, buf: u64, cnt: i32, fast: i32): __Fill {
  if (pos >= 0 && pos <= fast) {
    return __Fill { pos: pos + (63 - cnt >> 3), buf: buf | __le64(data, pos) << cnt as u64, cnt: cnt | 56 };
  }
  let t = __tail(data, pos, buf, cnt);
  return __Fill { pos: t.pos, buf: t.buf, cnt: t.cnt };
}

// Refills the bit buffer when it holds fewer than `k` bits.
@inline
function __ensure(data: [u8], pos: i32, buf: u64, cnt: i32, fast: i32, k: i32): __Fill {
  if (cnt >= k) {
    return __Fill { pos: pos, buf: buf, cnt: cnt };
  }
  return __refill(data, pos, buf, cnt, fast);
}

function __tail(data: [u8], pos: i32, buf: u64, cnt: i32): __Fill {
  let n = data.len();
  while (cnt < 56) {
    if (pos < n) {
      buf = buf | data[pos] as u64 << cnt as u64;
    }
    pos += 1;
    cnt += 8;
  }
  return __Fill { pos: pos, buf: buf, cnt: cnt };
}

@inline
function __le64(data: [u8], at: i32): u64 {
  return data[at] as u64 | data[at + 1] as u64 << 8 | data[at + 2] as u64 << 16 | data[at + 3] as u64 << 24
    | data[at + 4] as u64 << 32 | data[at + 5] as u64 << 40 | data[at + 6] as u64 << 48 | data[at + 7] as u64 << 56;
}

function __need(own d: __D, data: [u8]): __D {
  if (d.cnt >= 32) {
    return d;
  }
  let f = __refill(data, d.pos, d.buf, d.cnt, data.len() - 8);
  return __D { ...d, pos: f.pos, buf: f.buf, cnt: f.cnt };
}

// Reads `k` bits, at most 32, into `v`.
function __get(own d: __D, data: [u8], k: i32): __D {
  d = __need(d, data);
  let v = (d.buf & (1u64 << k as u64) - 1u64) as i32;
  return __D { ...d, buf: d.buf >> k as u64, cnt: d.cnt - k, v: v };
}

// Reads one symbol of the code at `at` in `tab` into `v`.
function __sym(own d: __D, data: [u8], tab: i32[], at: i32): __D {
  d = __need(d, data);
  let e = __entry(tab, at, d.buf);
  return __D { ...d, buf: d.buf >> (e & 15) as u64, cnt: d.cnt - (e & 15), v: e >> 16 };
}

// Drops the bits up to the next byte boundary, which must be zero. The
// buffer starts at a byte boundary, so those bits are `cnt & 7`.
function __align(own d: __D, data: [u8]): __D {
  let pad = d.cnt & 7;
  d = __get(d, data, pad);
  if (d.v != 0) {
    return __fail(d, "padding");
  }
  return __D { ...d, pos: d.pos - (d.cnt >> 3), buf: 0u64, cnt: 0 };
}
```

## Read meta-block headers

`__window` gives the size of the history window. `__mb_header` sets `last` and `raw`, and puts the meta-block length in `v`. A metadata block has length zero. The header function skips its bytes.

```fern
<<Read meta-block headers>>=
function __window(own d: __D, data: [u8]): __D {
  d = __get(d, data, 1);
  let bits = 16;
  if (d.v == 1) {
    d = __get(d, data, 3);
    bits = 17 + d.v;
    if (d.v == 0) {
      d = __get(d, data, 3);
      bits = 8 + d.v;
      if (d.v == 0) {
        bits = 17;
      }
      if (d.v == 1) {
        return __fail(d, "window size");
      }
    }
  }
  return __D { ...d, v: (1 << bits) - 16 };
}

function __mb_header(own d: __D, data: [u8]): __D {
  d = __get(d, data, 1);
  let last = d.v == 1;
  if (last) {
    d = __get(d, data, 1);
    if (d.v == 1) {
      return __D { ...d, last: true, raw: false, v: 0 };
    }
  }
  d = __get(d, data, 2);
  let nibbles = [4, 5, 6, 0][d.v];
  if (nibbles == 0) {
    return __metadata(d, data, last);
  }
  d = __get(d, data, nibbles * 4);
  let len = d.v + 1;
  if (nibbles > 4 && len - 1 >> (nibbles - 1) * 4 == 0) {
    return __fail(d, "meta-block length");
  }
  let raw = false;
  if (!last) {
    d = __get(d, data, 1);
    raw = d.v == 1;
  }
  return __D { ...d, last: last, raw: raw, v: len };
}

function __metadata(own d: __D, data: [u8], last: boolean): __D {
  d = __get(d, data, 1);
  if (last || d.v != 0) {
    return __fail(d, "metadata block");
  }
  d = __get(d, data, 2);
  let bytes = d.v;
  let skip = 0;
  if (bytes > 0) {
    d = __get(d, data, bytes * 8);
    skip = d.v + 1;
    if (bytes > 1 && skip - 1 >> (bytes - 1) * 8 == 0) {
      return __fail(d, "metadata length");
    }
  }
  d = __align(d, data);
  return __D { ...d, pos: d.pos + skip, last: false, raw: false, v: 0 };
}

function __varlen(own d: __D, data: [u8]): __D {
  d = __get(d, data, 1);
  if (d.v == 0) {
    return d;
  }
  d = __get(d, data, 3);
  let n = d.v;
  if (n == 0) {
    return __D { ...d, v: 1 };
  }
  d = __get(d, data, n);
  return __D { ...d, v: d.v + (1 << n) };
}
```

## Build prefix code tables

A code has a root table that the next bits index. The root of a literal code takes LIT_ROOT bits, because many literals of a font have codes of nine or ten bits. The root of each other code takes eight bits, thus 256 entries. The code-length code has no code longer than five bits, so its root table has 32 entries and no links.

An entry holds the code length in bits 0 to 3 and the symbol from bit 16. A code longer than the root has a link in the root table. The link holds the bit count of the root plus the bit count of its second-level table. It also holds the offset of that table from the root. The second-level entries hold the code length less that of the root.

A code with one symbol uses no bits. The callers check that all other codes are complete before they build a table, so each entry is set. When no code is longer than `n` bits, the root table repeats every `1 << n` entries. The builder thus writes the first `1 << n` entries and copies them.

```fern
<<Build prefix code tables>>=
const LIT_ROOT: i32 = 10;

// Appends the table of the code with the lengths `lens` to `tab`. `syms`
// lists the symbols that have a code, in increasing order. The root table
// has `1 << root` entries, and only a root of 8 bits has links.
function __table(lens: i32[], syms: i32[], own tab: i32[], root: i32): i32[] {
  let at = tab.len();
  let count = __alloc_i32(16);
  let longest = 0;
  for s in syms {
    let l = lens[s];
    count = count.with(l, count[l] + 1);
    longest = cmp.max(longest, l);
  }
  if (syms.len() <= 1) {
    return tab.concat(__doubled([__only(syms) << 16], 1 << root));
  }
  let sorted = __sorted(lens, syms, count);
  let fill = cmp.min(longest, root);
  tab = tab.concat(__doubled(__root(__alloc_i32(1 << fill), count, sorted, fill), 1 << root));
  if (longest <= root) {
    return tab;
  }
  return __second(tab, at, count, sorted, root);
}

// Repeats the entries of `r` until it has `n` of them. A root table built
// for codes of at most `fill` bits repeats every `1 << fill` entries.
function __doubled(own r: i32[], n: i32): i32[] {
  while (r.len() < n) {
    r = r.concat(r);
  }
  return r;
}

// The one symbol of a code with at most one symbol.
function __only(syms: i32[]): i32 {
  if (syms.len() == 0) {
    return 0;
  }
  return syms[0];
}

// The symbols with a code, ordered by code length and then by symbol.
function __sorted(lens: i32[], syms: i32[], count: i32[]): i32[] {
  let next = __alloc_i32(16);
  let len = 1;
  while (len < 15) {
    next = next.with(len + 1, next[len] + count[len]);
    len += 1;
  }
  let sorted = __alloc_i32(syms.len());
  for s in syms {
    let l = lens[s];
    sorted = sorted.with(next[l], s);
    next = next.with(l, next[l] + 1);
  }
  return sorted;
}

// The symbols that have a code length, in increasing order.
function __used(lens: i32[]): i32[] {
  let syms: i32[] = [];
  let s = 0;
  while (s < lens.len()) {
    if (lens[s] > 0) {
      syms = syms.append(s);
    }
    s += 1;
  }
  return syms;
}

// The code of `len` bits after `rev`. Both have their first bit in bit 0.
@inline
function __next_code(rev: i32, len: i32): i32 {
  let free = (rev ^ (1 << len) - 1) as u32;
  if (free == 0u32) {
    return 0;
  }
  let bit = 1 << 31 - __clz32(free);
  return rev & bit - 1 | bit;
}

function __root(own tab: i32[], count: i32[], sorted: i32[], root: i32): i32[] {
  let rev = 0;
  let k = 0;
  let len = 1;
  while (len <= root) {
    let last = k + count[len];
    while (k < last) {
      let entry = sorted[k] << 16 | len;
      let j = rev;
      while (j < 1 << root) {
        tab = tab.with(j, entry);
        j += 1 << len;
      }
      rev = __next_code(rev, len);
      k += 1;
    }
    len += 1;
  }
  return tab;
}

// Adds the second-level tables. Codes with the same first `root` bits are
// next to each other in canonical order, so they share one table.
function __second(own tab: i32[], at: i32, count: i32[], sorted: i32[], root: i32): i32[] {
  let left = count;
  let code = 0;
  let k = 0;
  let len = 1;
  while (len <= root) {
    code = code + count[len] << 1;
    k += count[len];
    len += 1;
  }
  let rev = encoder.reverse(code, len);
  let low = -1;
  let sub = 0;
  let bits = 0;
  while (len <= 15) {
    while (left[len] > 0) {
      if ((rev & (1 << root) - 1) != low) {
        low = rev & (1 << root) - 1;
        bits = __sub_bits(left, len, root);
        sub = tab.len();
        tab = tab.concat(__alloc_i32(1 << bits));
        tab = tab.with(at + low, sub - at << 16 | root + bits);
      }
      let entry = sorted[k] << 16 | len - root;
      let j = rev >> root;
      while (j < 1 << bits) {
        tab = tab.with(sub + j, entry);
        j += 1 << len - root;
      }
      left = left.with(len, left[len] - 1);
      rev = __next_code(rev, len);
      k += 1;
    }
    len += 1;
  }
  return tab;
}

// The bit count of the second-level table that starts with a code of
// length `len`. `left` counts the codes that are not yet in a table.
function __sub_bits(left: i32[], len: i32, root: i32): i32 {
  let room = 1 << len - root;
  while (len < 15) {
    room -= left[len];
    if (room <= 0) {
      return len - root;
    }
    len += 1;
    room = room << 1;
  }
  return len - root;
}

// The entry for the next bits in `buf`. Its length field is the full code
// length, also for a code with a second-level entry.
@inline
function __entry(tab: i32[], at: i32, buf: u64): i32 {
  let e = tab[at + (buf & 255u64) as i32];
  if ((e & 15) <= 8) {
    return e;
  }
  let mask = (1u64 << ((e & 15) - 8) as u64) - 1u64;
  return tab[at + (e >> 16) + (buf >> 8u64 & mask) as i32] + 8;
}

// `__entry` for a table with a root of LIT_ROOT bits.
@inline
function __lit_entry(tab: i32[], at: i32, buf: u64): i32 {
  let e = tab[at + (buf & (1u64 << LIT_ROOT as u64) - 1u64) as i32];
  if ((e & 15) <= LIT_ROOT) {
    return e;
  }
  let mask = (1u64 << ((e & 15) - LIT_ROOT) as u64) - 1u64;
  return tab[at + (e >> 16) + (buf >> LIT_ROOT as u64 & mask) as i32] + LIT_ROOT;
}
```

## Read prefix codes

`__read_lens` reads one prefix code and puts the code length of each symbol in `lens`. A simple code lists up to four symbols. A complex code first gives the code lengths of the code-length alphabet. Then it gives the code lengths of the symbols with that code. The reader refuses a complex code that is not complete.

```fern
<<Read prefix codes>>=
function __read_lens(own d: __D, data: [u8], size: i32): __D {
  d = __get(d, data, 2);
  let hskip = d.v;
  if (hskip == 1) {
    return __simple(d, data, size);
  }
  return __complex(d, data, hskip, size);
}

function __simple(own d: __D, data: [u8], size: i32): __D {
  d = __get(d, data, 2);
  let n = d.v + 1;
  let width = 32 - __clz32((size - 1) as u32);
  let syms: i32[] = [];
  while (syms.len() < n) {
    d = __get(d, data, width);
    if (d.v >= size || __has(syms, d.v)) {
      return __fail(d, "simple prefix code");
    }
    syms = syms.append(d.v);
  }
  let shape = [[1], [1, 1], [1, 2, 2], [2, 2, 2, 2]][n - 1];
  if (n == 4) {
    d = __get(d, data, 1);
    if (d.v == 1) {
      shape = [1, 2, 3, 3];
    }
  }
  let lens = __alloc_i32(size);
  let k = 0;
  while (k < n) {
    lens = lens.with(syms[k], shape[k]);
    k += 1;
  }
  return __D { ...d, lens: lens, syms: __used(lens) };
}

function __has(xs: i32[], x: i32): boolean {
  for y in xs {
    if (y == x) {
      return true;
    }
  }
  return false;
}

function __complex(own d: __D, data: [u8], hskip: i32, size: i32): __D {
  let lens = __alloc_i32(18);
  let space = 32;
  let used = 0;
  let i = hskip;
  while (i < 18 && space > 0) {
    d = __need(d, data);
    let v = CL_FIXED[(d.buf & 15u64) as i32];
    d = __get(d, data, v >> 16);
    let len = v & 0xFFFF;
    lens = lens.with(CL_ORDER[i], len);
    if (len != 0) {
      space -= 32 >> len;
      used += 1;
    }
    i += 1;
  }
  if (space != 0 && used != 1) {
    return __fail(d, "code length code");
  }
  return __lengths(d, data, __table(lens, __used(lens), [], 5), size);
}

// Reads the code lengths of `size` symbols with the code-length code `clc`.
// That code has no code longer than five bits.
function __lengths(own d: __D, data: [u8], clc: i32[], size: i32): __D {
  let lens = __alloc_i32(size);
  let syms: i32[] = [];
  let pos = d.pos;
  let buf = d.buf;
  let cnt = d.cnt;
  let fast = data.len() - 8;
  let k = 0;
  let prev = 8;
  let repeat = 0;
  let rlen = 0;
  let space = 32768;
  while (k < size && space > 0) {
    let f = __ensure(data, pos, buf, cnt, fast, 8);
    pos = f.pos;
    let e = clc[(f.buf & 31u64) as i32];
    buf = f.buf >> (e & 15) as u64;
    cnt = f.cnt - (e & 15);
    let c = e >> 16;
    if (c < 16) {
      if (c != 0) {
        lens = lens.with(k, c);
        syms = syms.append(k);
        prev = c;
        space -= 32768 >> c;
      }
      k += 1;
      repeat = 0;
    } else {
      let extra = c - 14;
      let len = __repeat_value(c, prev);
      if (rlen != len) {
        repeat = 0;
      }
      let old = repeat;
      if (repeat > 0) {
        repeat = repeat - 2 << extra;
      }
      repeat = repeat + (buf & (1u64 << extra as u64) - 1u64) as i32 + 3;
      buf >>= extra as u64;
      cnt -= extra;
      let more = repeat - old;
      if (k + more > size) {
        return __fail(__D { ...d, pos: pos, buf: buf, cnt: cnt }, "code lengths");
      }
      lens = __set_run(lens, k, more, len);
      syms = __run_syms(syms, k, more, len);
      k += more;
      if (len != 0) {
        space -= more << 15 - len;
      }
      rlen = len;
    }
  }
  d = __D { ...d, pos: pos, buf: buf, cnt: cnt };
  if (space != 0) {
    return __fail(d, "incomplete prefix code");
  }
  return __D { ...d, lens: lens, syms: syms };
}

// Code 16 repeats the last length that is not zero, and code 17 repeats zero.
@inline
function __repeat_value(c: i32, prev: i32): i32 {
  if (c == 16) {
    return prev;
  }
  return 0;
}

function __run_syms(own syms: i32[], at: i32, n: i32, value: i32): i32[] {
  if (value == 0) {
    return syms;
  }
  let i = 0;
  while (i < n) {
    syms = syms.append(at + i);
    i += 1;
  }
  return syms;
}

function __set_run(own lens: i32[], at: i32, n: i32, value: i32): i32[] {
  if (value == 0) {
    return lens;
  }
  let i = 0;
  while (i < n) {
    lens = lens.with(at + i, value);
    i += 1;
  }
  return lens;
}
```

## Read the meta-block codes

A compressed meta-block gives the block types and block lengths of the three categories: literals, commands and distances. Then it gives the context modes, the two context maps and the prefix codes of each category.

The codes of one category share one table. A context map entry holds the offset of its code in that table, so a literal needs no other lookup. The block-switch codes of all three categories share the table `btab`. The table `dcodes` gives the base distance and the extra bit count of each distance code from 16. These values depend only on the meta-block header.

```fern
<<Read the meta-block codes>>=
struct __Cat { n: i32, types: i32, lens: i32, left: i32 }

struct __Mb { lit: __Cat, cmd: __Cat, dist: __Cat, btab: i32[], postfix: i32, direct: i32, modes: i32[], fixed: i32[], lmap: i32[], dmap: i32[], ltab: i32[], ctab: i64[], coff: i32[], dtab: i32[], dcodes: i64[] }

function __mb_codes(own d: __D, data: [u8]): __D {
  d = __D { ...d, tab: [] };
  d = __cat(d, data);
  let lit = d.cat;
  d = __cat(d, data);
  let cmd = d.cat;
  d = __cat(d, data);
  let dist = d.cat;
  let btab = d.tab;
  d = __get(d, data, 2);
  let postfix = d.v;
  d = __get(d, data, 4);
  let direct = d.v << postfix;
  let modes: i32[] = [];
  while (modes.len() < lit.n) {
    d = __get(d, data, 2);
    modes = modes.append(d.v << 9);
  }
  d = __cmap(d, data, 64 * lit.n);
  let lmap = d.lens;
  let ltrees = d.v;
  d = __cmap(d, data, 4 * dist.n);
  let dmap = d.lens;
  let dtrees = d.v;
  d = __group(d, data, ltrees, 256, LIT_ROOT);
  let ltab = d.tab;
  let loff = d.offs;
  d = __group(d, data, cmd.n, 704, 8);
  let ctab = d.tab;
  let coff = d.offs;
  let dsize = 16 + direct + (48 << postfix);
  d = __group(d, data, dtrees, dsize, 8);
  let dtab = d.tab;
  if (d.failed) {
    return d;
  }
  lmap = __mapped(lmap, loff);
  dmap = __mapped(dmap, d.offs);
  let m = __Mb { lit: lit, cmd: cmd, dist: dist, btab: btab, postfix: postfix, direct: direct, modes: modes, fixed: __fixed_trees(lmap, lit.n), lmap: lmap, dmap: dmap, ltab: ltab, ctab: __packed(ctab), coff: coff, dtab: dtab, dcodes: __dist_codes(direct, postfix, dsize) };
  return __D { ...d, lens: [], tab: [], offs: [], m: m };
}

// The command table with the lengths of each symbol in its entry. Bits 0 to 3
// hold the code length, as in `__table`. Bits 4 to 8 and bits 9 to 13 hold the
// extra bit counts of the insert length and of the copy length. Bit 14 is set
// when a distance follows. Bits 16 to 31 and bits 32 to 47 hold the two lengths
// with no extra bits. A link keeps its form.
function __packed(tab: i32[]): i64[] {
  let out = __alloc_i64(tab.len());
  let i = 0;
  while (i < tab.len()) {
    let e = tab[i];
    let x = e as i64;
    if ((e & 15) <= 8) {
      let c = COMMAND[e >> 16];
      let far: i64 = if (e >> 16 >= 128) { 1i64 << 14i64 } else { 0i64 };
      x = (e & 15) as i64 | (c >> 24 & 31i64) << 4 | (c >> 56 & 31i64) << 9 | far | (c & 65535i64) << 16 | (c >> 32 & 65535i64) << 32;
    }
    out = out.with(i, x);
    i += 1;
  }
  return out;
}

// `__entry` for the command table.
@inline
function __command(tab: i64[], at: i32, buf: u64): i64 {
  let e = tab[at + (buf & 255u64) as i32];
  if ((e & 15i64) <= 8i64) {
    return e;
  }
  let mask = (1u64 << ((e & 15i64) - 8i64) as u64) - 1u64;
  return tab[at + (e >> 16) as i32 + (buf >> 8u64 & mask) as i32] + 8i64;
}

// The low `k` bits of `buf`.
@inline
function __low(buf: u64, k: i64): i32 {
  return (buf & (1u64 << k as u64) - 1u64) as i32;
}

// Reads the block types of one category, with the codes of its block
// switches added to `d.tab`.
function __cat(own d: __D, data: [u8]): __D {
  d = __varlen(d, data);
  let n = d.v + 1;
  if (d.failed || n == 1) {
    return __D { ...d, cat: __Cat { n: 1, types: 0, lens: 0, left: 1 << 28 } };
  }
  let tab = d.tab;
  d = __D { ...d, tab: [] };
  d = __read_lens(d, data, n + 2);
  let types = tab.len();
  tab = __built(tab, d, 8);
  d = __read_lens(d, data, 26);
  let lens = tab.len();
  tab = __built(tab, d, 8);
  if (d.failed) {
    return __D { ...d, cat: __Cat { n: 1, types: 0, lens: 0, left: 1 << 28 } };
  }
  d = __sym(d, data, tab, lens);
  let s = d.v;
  d = __get(d, data, BL_EXTRA[s]);
  return __D { ...d, tab: tab, cat: __Cat { n: n, types: types, lens: lens, left: BL_OFFSET[s] + d.v } };
}

// Adds the table of the code that `d.lens` holds, unless a read failed.
function __built(own tab: i32[], d: __D, root: i32): i32[] {
  if (d.failed) {
    return tab;
  }
  return __table(d.lens, d.syms, tab, root);
}

// Reads `n` codes of `size` symbols into `d.tab`, with the offset of each code in `d.offs`.
function __group(own d: __D, data: [u8], n: i32, size: i32, root: i32): __D {
  let tab: i32[] = [];
  let offs: i32[] = [];
  d = __D { ...d, tab: [], offs: [] };
  while (offs.len() < n && !d.failed) {
    d = __read_lens(d, data, size);
    offs = offs.append(tab.len());
    tab = __built(tab, d, root);
  }
  return __D { ...d, tab: tab, offs: offs };
}

// Reads a context map of `size` entries into `d.lens`, and its number of
// codes into `v`. Each entry is less than that number.
function __cmap(own d: __D, data: [u8], size: i32): __D {
  d = __varlen(d, data);
  let trees = d.v + 1;
  if (trees == 1) {
    return __D { ...d, lens: __alloc_i32(size), v: 1 };
  }
  d = __get(d, data, 1);
  let rle = 0;
  if (d.v == 1) {
    d = __get(d, data, 4);
    rle = d.v + 1;
  }
  d = __read_lens(d, data, trees + rle);
  if (d.failed) {
    return d;
  }
  let code = __table(d.lens, d.syms, [], 8);
  let map = __alloc_i32(size);
  let k = 0;
  while (k < size) {
    d = __sym(d, data, code, 0);
    let s = d.v;
    if (s == 0 || s > rle) {
      map = map.with(k, cmp.max(s - rle, 0));
      k += 1;
    } else {
      d = __get(d, data, s);
      k = k + (1 << s) + d.v;
      if (k > size) {
        return __fail(d, "context map");
      }
    }
  }
  d = __get(d, data, 1);
  if (d.v == 1) {
    map = __inverse_mtf(map);
  }
  return __D { ...d, lens: map, v: trees };
}

// For each literal block type, the code of all its contexts, or -1 when
// the contexts use more than one code.
function __fixed_trees(lmap: i32[], n: i32): i32[] {
  let out = __alloc_i32(n);
  let t = 0;
  while (t < n) {
    let code = lmap[t << 6];
    let i = 1;
    while (i < 64 && lmap[(t << 6) + i] == code) {
      i += 1;
    }
    if (i < 64) {
      code = -1;
    }
    out = out.with(t, code);
    t += 1;
  }
  return out;
}

function __mapped(own map: i32[], offs: i32[]): i32[] {
  let i = 0;
  while (i < map.len()) {
    map = map.with(i, offs[map[i]]);
    i += 1;
  }
  return map;
}

function __inverse_mtf(own v: i32[]): i32[] {
  let mtf = __alloc_i32(256);
  let i = 0;
  while (i < 256) {
    mtf = mtf.with(i, i);
    i += 1;
  }
  i = 0;
  while (i < v.len()) {
    let idx = v[i];
    let value = mtf[idx];
    v = v.with(i, value);
    let k = idx;
    while (k > 0) {
      mtf = mtf.with(k, mtf[k - 1]);
      k -= 1;
    }
    mtf = mtf.with(0, value);
    i += 1;
  }
  return v;
}
```

## Decode commands

`__commands` decodes the commands of one compressed meta-block. It keeps the bit buffer, the block state of the three categories and the last distances in local values. A block switch is rare, so `__switch` does it in a separate function.

A command symbol selects the base and the extra bit count of its insert length and of its copy length. The table `COMMAND` holds all four for each symbol, and `__packed` puts them in the entries of the code. The decoder then decodes the literals into the output, and then the distance. A distance past the history selects a dictionary word.

`__fast` decodes almost all commands. It tests the input, the output and the blocks once for each command, before it takes a bit. Thus the bounds prover can remove the checks of the writes. When a command does not agree with the tests, `__fast` stops ahead of it, and the loop of `__commands` decodes that one command. `__fast` also stops at a dictionary word.

```fern
<<Decode commands>>=
// The bit buffer and the block state of one category after a block switch.
struct __Sw { buf: u64, cnt: i32, cur: i32, prev: i32, left: i32 }

// fern-lint: allow cyclomatic-complexity
function __commands(own d: __D, data: [u8], m: __Mb, end: i32, window: i32): __D {
  let out = d.out;
  let n = out.len();
  let pos = d.pos;
  let buf = d.buf;
  let cnt = d.cnt;
  let r0 = d.r0;
  let r1 = d.r1;
  let r2 = d.r2;
  let r3 = d.r3;
  d = __D { ...d, out: [] };
  out = __sized(out, end + SLACK);
  let size = data.len();
  let fast = size - 8;
  let ltab = m.ltab;
  let lmap = m.lmap;
  let ctab = m.ctab;
  let dtab = m.dtab;
  let dmap = m.dmap;
  let dcodes = m.dcodes;
  let postfix = m.postfix;
  let lt = 0;
  let lp = 1;
  let ll = m.lit.left;
  let ct = 0;
  let cp = 1;
  let cl = m.cmd.left;
  let dt = 0;
  let dp = 1;
  let dl = m.dist.left;
  let bad = 0;
  while (__more(n, end, pos, cnt, size)) {
    let q = __fast(__Fast { out: out, n: n, pos: pos, buf: buf, cnt: cnt, r0: r0, r1: r1, r2: r2, r3: r3, cl: cl, ll: ll, dl: dl, bad: 0, word: -1, copy: 0 }, data, m, m.coff[ct], lt, dt << 2, window);
    out = q.out;
    n = q.n;
    pos = q.pos;
    buf = q.buf;
    cnt = q.cnt;
    r0 = q.r0;
    r1 = q.r1;
    r2 = q.r2;
    r3 = q.r3;
    cl = q.cl;
    ll = q.ll;
    dl = q.dl;
    bad = q.bad;
    if (bad != 0) {
      break;
    }
    if (q.word >= 0) {
      bad = __word_check(q.word, q.copy, end - n);
      if (bad != 0) {
        break;
      }
      out = __word(__sized(out, n), q.word, q.copy);
      n = out.len();
      out = __sized(out, end + SLACK);
      continue;
    }
    if (!__more(n, end, pos, cnt, size)) {
      break;
    }
    let f = __refill(data, pos, buf, cnt, fast);
    let cs = __next_block(f.buf, f.cnt, m.btab, m.cmd, ct, cp, cl);
    ct = cs.cur;
    cp = cs.prev;
    cl = cs.left;
    f = __ensure(data, f.pos, cs.buf, cs.cnt, fast, 39);
    let e = __command(ctab, m.coff[ct], f.buf);
    buf = f.buf >> (e & 15i64) as u64;
    cnt = f.cnt - (e & 15i64) as i32;
    let ix = e >> 4 & 31i64;
    let insert = (e >> 16 & 65535i64) as i32 + __low(buf, ix);
    f = __ensure(data, f.pos, buf >> ix as u64, cnt - ix as i32, fast, 24);
    pos = f.pos;
    let cx = e >> 9 & 31i64;
    let copy = (e >> 32) as i32 + __low(f.buf, cx);
    buf = f.buf >> cx as u64;
    cnt = f.cnt - cx as i32;
    if (n + insert > end) {
      bad = 1;
      break;
    }
    let stop = n + insert;
    while (n < stop) {
      if (ll == 0) {
        f = __refill(data, pos, buf, cnt, fast);
        let ls = __switch(f.buf, f.cnt, m.btab, m.lit, lt, lp);
        pos = f.pos;
        buf = ls.buf;
        cnt = ls.cnt;
        lp = ls.prev;
        lt = ls.cur;
        ll = ls.left;
      }
      let run = cmp.min(stop - n, ll);
      if (run < size - 64 - pos >> 1) {
        let g = __literals(out, n, n + run, data, pos, buf, cnt as u64, m, lt);
        out = g.out;
        pos = g.pos;
        buf = g.buf;
        cnt = g.cnt as i32;
        ll -= run;
        n += run;
        continue;
      }
      ll -= 1;
      let code = lmap[(lt << 6) + (CONTEXT[m.modes[lt] + __back(out, n, 1)] as i32 | CONTEXT[m.modes[lt] + 256 + __back(out, n, 2)] as i32)];
      f = __ensure(data, pos, buf, cnt, fast, 15);
      let le = __lit_entry(ltab, code, f.buf);
      pos = f.pos;
      buf = f.buf >> (le & 15) as u64;
      cnt = f.cnt - (le & 15);
      out = out.with(n, (le >> 16) as u8);
      n += 1;
    }
    if (n >= end) {
      break;
    }
    let code = 0;
    let dist = r0;
    if ((e & 16384i64) != 0i64) {
      f = __refill(data, pos, buf, cnt, fast);
      let ds = __next_block(f.buf, f.cnt, m.btab, m.dist, dt, dp, dl);
      dt = ds.cur;
      dp = ds.prev;
      dl = ds.left;
      f = __ensure(data, f.pos, ds.buf, ds.cnt, fast, 39);
      let de = __entry(dtab, dmap[(dt << 2) + __dist_context(copy)], f.buf);
      pos = f.pos;
      buf = f.buf >> (de & 15) as u64;
      cnt = f.cnt - (de & 15);
      code = de >> 16;
      let nb = __extra_bits(code, dcodes);
      dist = __distance(code, dcodes, (buf & (1u64 << nb as u64) - 1u64) as i32 << postfix, r0, r1, r2, r3);
      buf >>= nb as u64;
      cnt -= nb;
      if (dist <= 0) {
        bad = 2;
        break;
      }
    }
    let max = __min(n, window);
    if (dist > max) {
      bad = __word_check(dist - max - 1, copy, end - n);
      if (bad != 0) {
        break;
      }
      out = __word(__sized(out, n), dist - max - 1, copy);
      n = out.len();
      out = __sized(out, end + SLACK);
    } else {
      if (n + copy > end) {
        bad = 1;
        break;
      }
      out = __copy(out, n, dist, copy);
      n += copy;
      if (code != 0) {
        r3 = r2;
        r2 = r1;
        r1 = r0;
        r0 = dist;
      }
    }
  }
  return __ended(__D { ...d, out: __sized(out, n), pos: pos, buf: buf, cnt: cnt, r0: r0, r1: r1, r2: r2, r3: r3 }, bad);
}

struct __Fast { out: u8[], n: i32, pos: i32, buf: u64, cnt: i32, r0: i32, r1: i32, r2: i32, r3: i32, cl: i32, ll: i32, dl: i32, bad: i32, word: i32, copy: i32 }

// Decodes commands while the input has room for the refills of one, no block
// can end, and the command ends before the meta-block does. It stops ahead of the
// first command that does not agree, and `__commands` decodes that one.
//
// The loop is one function, because a call in it saves and loads the 16
// values of `s`.
// fern-lint: allow cyclomatic-complexity
@noinline
function __fast(own s: __Fast, data: [u8], m: __Mb, cbase: i32, lt: i32, dbase: i32, window: i32): __Fast {
  let out = s.out;
  let n = s.n;
  let pos = s.pos;
  let buf = s.buf;
  let cnt = s.cnt as u64;
  let r0 = s.r0;
  let r1 = s.r1;
  let r2 = s.r2;
  let r3 = s.r3;
  let ll = s.ll;
  let budget = __min(s.cl, s.dl);
  let left = budget;
  let far = 0;
  s = __Fast { ...s, out: [] };
  let bad = 0;
  let word = -1;
  let copy = 0;
  let last = data.len() - 64;
  let room = out.len() - SLACK;
  let ctab = m.ctab;
  let ltab = m.ltab;
  let lmap = m.lmap;
  let dtab = m.dtab;
  let dmap = m.dmap;
  let dcodes = m.dcodes;
  let postfix = m.postfix;
  let one = m.fixed[lt];
  let lbase = lt << 6;
  let lmode = m.modes[lt];
  while (pos >= 0 && pos <= last && n >= 0 && n <= room && left > 0) {
    let b = buf | __le64(data, pos) << cnt;
    let e = __command(ctab, cbase, b);
    let ix = e >> 4 & 31i64;
    let cx = e >> 9 & 31i64;
    let used = (e & 15i64) + ix + cx;
    if (used > 56i64) {
      break;
    }
    b >>= (e & 15i64) as u64;
    let insert = (e >> 16 & 65535i64) as i32 + __low(b, ix);
    b >>= ix as u64;
    copy = (e >> 32) as i32 + __low(b, cx);
    if (insert > ll || insert > last - pos >> 1 || insert + copy > room - n) {
      break;
    }
    pos += ((cnt >> 3u64 ^ 7u64) & 7u64) as i32;
    cnt = (cnt | 56u64) - used as u64;
    buf = b >> cx as u64;
    left -= 1;
    ll -= insert;
    if (insert > 0) {
      let r = if (one >= 0) { __one_code(out, n, n + insert, data, pos, buf, cnt, ltab, one) } else { __by_context(out, n, n + insert, data, pos, buf, cnt, ltab, lmap, lbase, lmode) };
      out = r.out;
      pos = r.pos;
      buf = r.buf;
      cnt = r.cnt;
      n += insert;
    }
    let dist = r0;
    if ((e & 16384i64) != 0i64) {
      buf |= __le64(data, pos) << cnt;
      pos += ((cnt >> 3u64 ^ 7u64) & 7u64) as i32;
      cnt |= 56u64;
      far += 1;
      let d = __entry(dtab, dmap[dbase + __dist_context(copy)], buf);
      buf >>= (d & 15) as u64;
      cnt -= (d & 15) as u64;
      let code = d >> 16;
      if (code >= 16) {
        let x = dcodes[code];
        let nb = (x & 31i64) as u64;
        dist = (x >> 5) as i32 + ((buf & (1u64 << nb) - 1u64) as i32 << postfix);
        buf >>= nb;
        cnt -= nb;
      } else {
        dist = __distance(code, dcodes, 0, r0, r1, r2, r3);
        if (dist <= 0) {
          bad = 2;
          break;
        }
      }
      if (dist > n || dist > window) {
        word = dist - __min(n, window) - 1;
        break;
      }
      if (code != 0) {
        r3 = r2;
        r2 = r1;
        r1 = r0;
        r0 = dist;
      }
    }
    if (dist > n || dist > window) {
      word = dist - __min(n, window) - 1;
      break;
    }
    // This holds for each command. It tells the bounds prover that a copy is in
    // the output.
    if (n < 0 || n > room) {
      break;
    }
    out = __copy(out, n, dist, copy);
    n += copy;
  }
  return __Fast { out: out, n: n, pos: pos, buf: buf, cnt: cnt as i32, r0: r0, r1: r1, r2: r2, r3: r3, cl: s.cl - (budget - left), ll: ll, dl: s.dl - far, bad: bad, word: word, copy: copy };
}

struct __Run { out: u8[], pos: i32, buf: u64, cnt: u64 }

// Decodes the literals from `n` to `upto`, which are in a block of type `lt`.
@noinline
function __literals(own out: u8[], n: i32, upto: i32, data: [u8], pos: i32, buf: u64, cnt: u64, m: __Mb, lt: i32): __Run {
  let one = m.fixed[lt];
  if (one >= 0) {
    return __one_code(out, n, upto, data, pos, buf, cnt, m.ltab, one);
  }
  return __by_context(out, n, upto, data, pos, buf, cnt, m.ltab, m.lmap, lt << 6, m.modes[lt]);
}

// Decodes the literals from `n` to `upto` with the code at `code`. The
// input has two bytes or more for each literal, and one word more. One refill
// gives 56 bits, and three literals take at most 45.
@inline
function __one_code(own out: u8[], n: i32, upto: i32, data: [u8], pos: i32, buf: u64, cnt: u64, ltab: i32[], code: i32): __Run {
  let last = data.len() - 8;
  let room = out.len() - SLACK;
  if (pos < 0 || n < 0) {
    return __Run { out: out, pos: pos, buf: buf, cnt: cnt };
  }
  while (n < upto && pos <= last && n <= room) {
    buf |= __le64(data, pos) << cnt;
    pos += ((cnt >> 3u64 ^ 7u64) & 7u64) as i32;
    cnt |= 56u64;
    let a = __lit_entry(ltab, code, buf);
    buf >>= (a & 15) as u64;
    cnt -= (a & 15) as u64;
    out = out.with(n, (a >> 16) as u8);
    if (n + 1 >= upto) {
      break;
    }
    a = __lit_entry(ltab, code, buf);
    buf >>= (a & 15) as u64;
    cnt -= (a & 15) as u64;
    out = out.with(n + 1, (a >> 16) as u8);
    if (n + 2 >= upto) {
      break;
    }
    a = __lit_entry(ltab, code, buf);
    buf >>= (a & 15) as u64;
    cnt -= (a & 15) as u64;
    out = out.with(n + 2, (a >> 16) as u8);
    n += 3;
  }
  return __Run { out: out, pos: pos, buf: buf, cnt: cnt };
}

// Decodes the literals from `n` to `upto`, as `__one_code` does. The two bytes
// before a literal select its code, with the part of the context map from
// `lbase` on.
@inline
function __by_context(own out: u8[], n: i32, upto: i32, data: [u8], pos: i32, buf: u64, cnt: u64, ltab: i32[], lmap: i32[], lbase: i32, lmode: i32): __Run {
  let last = data.len() - 8;
  let room = out.len() - SLACK;
  if (pos < 0 || n < 0) {
    return __Run { out: out, pos: pos, buf: buf, cnt: cnt };
  }
  let p1 = __back(out, n, 1);
  let p2 = __back(out, n, 2);
  while (n < upto && pos <= last && n <= room) {
    buf |= __le64(data, pos) << cnt;
    pos += ((cnt >> 3u64 ^ 7u64) & 7u64) as i32;
    cnt |= 56u64;
    let a = __lit_entry(ltab, lmap[lbase + (CONTEXT[lmode + p1] as i32 | CONTEXT[lmode + 256 + p2] as i32)], buf);
    buf >>= (a & 15) as u64;
    cnt -= (a & 15) as u64;
    p2 = a >> 16;
    out = out.with(n, p2 as u8);
    if (n + 1 >= upto) {
      break;
    }
    a = __lit_entry(ltab, lmap[lbase + (CONTEXT[lmode + p2] as i32 | CONTEXT[lmode + 256 + p1] as i32)], buf);
    buf >>= (a & 15) as u64;
    cnt -= (a & 15) as u64;
    p1 = a >> 16;
    out = out.with(n + 1, p1 as u8);
    n += 2;
  }
  return __Run { out: out, pos: pos, buf: buf, cnt: cnt };
}

// `out` with the length `n`, which its room holds.
@inline
function __sized(own out: u8[], n: i32): u8[] {
  unsafe {
    __arr_set_len(out, n);
  }
  return out;
}

// True while the meta-block has bytes to decode and the reader has not
// used bits past the input. A stream that ends early stops here, and the
// next check of `__past` reports it.
@inline
function __more(len: i32, end: i32, pos: i32, cnt: i32, n: i32): boolean {
  return len < end && !__past(pos, cnt, n);
}

function __ended(own d: __D, bad: i32): __D {
  if (bad == 0) {
    return d;
  }
  return __fail(d, ["", "command past the meta-block", "distance", "dictionary word length", "dictionary transform"][bad]);
}

@inline
function __min(a: i32, b: i32): i32 {
  if (a < b) {
    return a;
  }
  return b;
}

// Counts down the block of a category, and decodes a block switch when the
// block ends. `buf` holds at least 54 bits.
@inline
function __next_block(buf: u64, cnt: i32, btab: i32[], c: __Cat, cur: i32, prev: i32, left: i32): __Sw {
  if (left > 0) {
    return __Sw { buf: buf, cnt: cnt, cur: cur, prev: prev, left: left - 1 };
  }
  let s = __switch(buf, cnt, btab, c, cur, prev);
  return __Sw { buf: s.buf, cnt: s.cnt, cur: s.cur, prev: s.prev, left: s.left - 1 };
}

// Decodes a block switch: the new block type and the length of its block.
// The two symbols and the extra bits take at most 54 bits of `buf`.
function __switch(buf: u64, cnt: i32, btab: i32[], c: __Cat, cur: i32, prev: i32): __Sw {
  let e = __entry(btab, c.types, buf);
  let b = buf >> (e & 15) as u64;
  let k = cnt - (e & 15);
  let t: i32 = (e >> 16) - 2;
  if (e >> 16 == 0) {
    t = prev;
  } else if (e >> 16 == 1) {
    t = cur + 1;
  }
  if (t >= c.n) {
    t -= c.n;
  }
  let l = __entry(btab, c.lens, b);
  b = b >> (l & 15) as u64;
  k -= l & 15;
  let x = BL_EXTRA[l >> 16];
  let left = BL_OFFSET[l >> 16] + (b & (1u64 << x as u64) - 1u64) as i32;
  return __Sw { buf: b >> x as u64, cnt: k - x, cur: t, prev: cur, left: left };
}

@inline
function __dist_context(copy: i32): i32 {
  if (copy > 4) {
    return 3;
  }
  return copy - 2;
}

@inline
function __extra_bits(code: i32, dcodes: i64[]): i32 {
  if (code < 16) {
    return 0;
  }
  return (dcodes[code] & 31i64) as i32;
}

// The distance of `code`. `extra` is its extra bits, shifted to their place.
// A code below 16 gives a change to one of the four last distances.
@inline
function __distance(code: i32, dcodes: i64[], extra: i32, r0: i32, r1: i32, r2: i32, r3: i32): i32 {
  if (code >= 16) {
    return (dcodes[code] >> 5) as i32 + extra;
  }
  let last = r0;
  let idx = DIST_RING[code];
  if (idx == 1) {
    last = r1;
  } else if (idx == 2) {
    last = r2;
  } else if (idx == 3) {
    last = r3;
  }
  return last + DIST_DELTA[code] - 3;
}

// For each distance code from 16: the distance with zero extra bits from
// bit 5, and the number of extra bits in bits 0 to 4.
function __dist_codes(direct: i32, postfix: i32, size: i32): i64[] {
  let t = __alloc_i64(size);
  let code = 16;
  while (code < size) {
    let x = code - direct - 16;
    let base = code - 15;
    let nb = 0;
    if (x >= 0) {
      let h = x >> postfix;
      nb = 1 + (h >> 1);
      base = ((2 + (h & 1) << nb) - 4 << postfix) + (x & (1 << postfix) - 1) + direct + 1;
    }
    t = t.with(code, base as i64 << 5 | nb as i64);
    code += 1;
  }
  return t;
}

// The byte `k` before position `n`, or zero when the output has no such byte.
function __back(out: u8[], n: i32, k: i32): i32 {
  if (n < k) {
    return 0;
  }
  return out[n - k] as i32;
}

// Copies `len` bytes from `dist` back to `n`, 16 at a time. It can write 31
// bytes past the copy. Most copies are at most 32 bytes, so the first two
// blocks need no test of the length. When the copy reads its own bytes from
// less than 16 back, the first bytes are copied one at a time, up to a multiple
// of `dist` that is at least 16. The blocks after them come from that far back.
@inline
function __copy(own out: u8[], n: i32, dist: i32, len: i32): u8[] {
  if (dist >= 16 || dist >= len) {
    let from = n - dist;
    let v = __u8x16_load(out, from);
    out = __u8x16_with(out, n, v);
    let w = __u8x16_load(out, from + 16);
    out = __u8x16_with(out, n + 16, w);
    if (len <= 32) {
      return out;
    }
    return __copy_rest(out, n, dist, len, 32);
  }
  let back = dist;
  while (back < 16) {
    back += dist;
  }
  let first = cmp.min(len, back);
  let k = 0;
  while (k < first) {
    out = out.with(n + k, out[n + k - dist]);
    k += 1;
  }
  return __copy_rest(out, n, back, len, k);
}

// The blocks of a copy from `k` on, `back` bytes back.
@inline
function __copy_rest(own out: u8[], n: i32, back: i32, len: i32, k: i32): u8[] {
  while (k < len) {
    let v = __u8x16_load(out, n + k - back);
    out = __u8x16_with(out, n + k, v);
    k += 16;
  }
  return out;
}
```

## Expand dictionary words

A distance past the history selects word `id` of length `len` in the static dictionary. The low bits of `id` select the word, and the high bits select one of 121 transforms. A transform adds a prefix and a suffix. It can also remove bytes from either end of the word, or change letters to upper case.

```fern
<<Expand dictionary words>>=
// Zero for a word that exists and fits in `room` bytes, or the code of the
// failure.
function __word_check(id: i32, len: i32, room: i32): i32 {
  if (len < 4 || len > 24) {
    return 3;
  }
  let tr = id >> DICT_BITS[len];
  if (tr >= 121) {
    return 4;
  }
  let kind = TRANSFORM_KIND[tr];
  if (AFFIX_AT[2 * tr + 2] - AFFIX_AT[2 * tr] + len - __head_cut(kind, len) - __tail_cut(kind, len) > room) {
    return 1;
  }
  return 0;
}

// The number of bytes that transform `kind` removes from the start of a word.
@inline
function __head_cut(kind: i32, len: i32): i32 {
  if (kind >= 12) {
    return cmp.min(kind - 11, len);
  }
  return 0;
}

// The number of bytes that transform `kind` removes from the end of a word.
@inline
function __tail_cut(kind: i32, len: i32): i32 {
  if (kind >= 1 && kind <= 9) {
    return cmp.min(kind, len);
  }
  return 0;
}

function __word(own out: u8[], id: i32, len: i32): u8[] {
  let bits = DICT_BITS[len];
  let tr = id >> bits;
  let at = DICT_OFFSET[len] + (id & (1 << bits) - 1) * len;
  out = __affix(out, 2 * tr);
  let kind = TRANSFORM_KIND[tr];
  let from = at + __head_cut(kind, len);
  let to = at + len - __tail_cut(kind, len);
  let start = out.len();
  let words = dictionary.WORDS;
  let n = to - from;
  let i = 0;
  while (i < n) {
    out = out.append(words[from + i]);
    i += 1;
  }
  if (kind == 10 || kind == 11) {
    out = __upper(out, start, kind == 10);
  }
  return __affix(out, 2 * tr + 1);
}

function __affix(own out: u8[], k: i32): u8[] {
  let affix = AFFIX;
  let from = AFFIX_AT[k];
  let n = AFFIX_AT[k + 1] - from;
  let i = 0;
  while (i < n) {
    out = out.append(affix[from + i]);
    i += 1;
  }
  return out;
}

// Changes the letters from `at` to upper case, or only the first when `first` is true.
function __upper(own w: u8[], at: i32, first: boolean): u8[] {
  let i = at;
  while (i < w.len()) {
    let b = w[i] as i32;
    let step = 3;
    if (b < 0xC0) {
      step = 1;
      if (b >= 97 && b <= 122) {
        w = w.with(i, (b ^ 32) as u8);
      }
    } else if (b < 0xE0) {
      step = 2;
      if (i + 1 < w.len()) {
        w = w.with(i + 1, w[i + 1] ^ 32 as u8);
      }
    } else if (i + 2 < w.len()) {
      w = w.with(i + 2, w[i + 2] ^ 5 as u8);
    }
    i += step;
    if (first) {
      i = w.len();
    }
  }
  return w;
}
```

## Constant tables

```fern
<<Constant tables>>=
// For each command symbol: the insert length with no extra bits in bits 0
// to 23, and its extra bit count from bit 24. Bit 32 starts the same two
// values for the copy length.
const COMMAND: i64[] = [8589934592, 12884901888, 17179869184, 21474836480, 25769803776, 30064771072,
  34359738368, 38654705664, 8589934593, 12884901889, 17179869185, 21474836481, 25769803777,
  30064771073, 34359738369, 38654705665, 8589934594, 12884901890, 17179869186, 21474836482,
  25769803778, 30064771074, 34359738370, 38654705666, 8589934595, 12884901891, 17179869187,
  21474836483, 25769803779, 30064771075, 34359738371, 38654705667, 8589934596, 12884901892,
  17179869188, 21474836484, 25769803780, 30064771076, 34359738372, 38654705668, 8589934597,
  12884901893, 17179869189, 21474836485, 25769803781, 30064771077, 34359738373, 38654705669,
  8606711814, 12901679110, 17196646406, 21491613702, 25786580998, 30081548294, 34376515590,
  38671482886, 8606711816, 12901679112, 17196646408, 21491613704, 25786581000, 30081548296,
  34376515592, 38671482888, 72057636987600896, 72057645577535488, 144115248205398016,
  144115265385267200, 216172876603064320, 216172910962802688, 288230539360468992,
  288230608079945728, 72057636987600897, 72057645577535489, 144115248205398017, 144115265385267201,
  216172876603064321, 216172910962802689, 288230539360468993, 288230608079945729, 72057636987600898,
  72057645577535490, 144115248205398018, 144115265385267202, 216172876603064322, 216172910962802690,
  288230539360468994, 288230608079945730, 72057636987600899, 72057645577535491, 144115248205398019,
  144115265385267203, 216172876603064323, 216172910962802691, 288230539360468995,
  288230608079945731, 72057636987600900, 72057645577535492, 144115248205398020, 144115265385267204,
  216172876603064324, 216172910962802692, 288230539360468996, 288230608079945732, 72057636987600901,
  72057645577535493, 144115248205398021, 144115265385267205, 216172876603064325, 216172910962802693,
  288230539360468997, 288230608079945733, 72057637004378118, 72057645594312710, 144115248222175238,
  144115265402044422, 216172876619841542, 216172910979579910, 288230539377246214,
  288230608096722950, 72057637004378120, 72057645594312712, 144115248222175240, 144115265402044424,
  216172876619841544, 216172910979579912, 288230539377246216, 288230608096722952, 8589934592,
  12884901888, 17179869184, 21474836480, 25769803776, 30064771072, 34359738368, 38654705664,
  8589934593, 12884901889, 17179869185, 21474836481, 25769803777, 30064771073, 34359738369,
  38654705665, 8589934594, 12884901890, 17179869186, 21474836482, 25769803778, 30064771074,
  34359738370, 38654705666, 8589934595, 12884901891, 17179869187, 21474836483, 25769803779,
  30064771075, 34359738371, 38654705667, 8589934596, 12884901892, 17179869188, 21474836484,
  25769803780, 30064771076, 34359738372, 38654705668, 8589934597, 12884901893, 17179869189,
  21474836485, 25769803781, 30064771077, 34359738373, 38654705669, 8606711814, 12901679110,
  17196646406, 21491613702, 25786580998, 30081548294, 34376515590, 38671482886, 8606711816,
  12901679112, 17196646408, 21491613704, 25786581000, 30081548296, 34376515592, 38671482888,
  72057636987600896, 72057645577535488, 144115248205398016, 144115265385267200, 216172876603064320,
  216172910962802688, 288230539360468992, 288230608079945728, 72057636987600897, 72057645577535489,
  144115248205398017, 144115265385267201, 216172876603064321, 216172910962802689,
  288230539360468993, 288230608079945729, 72057636987600898, 72057645577535490, 144115248205398018,
  144115265385267202, 216172876603064322, 216172910962802690, 288230539360468994,
  288230608079945730, 72057636987600899, 72057645577535491, 144115248205398019, 144115265385267203,
  216172876603064323, 216172910962802691, 288230539360468995, 288230608079945731, 72057636987600900,
  72057645577535492, 144115248205398020, 144115265385267204, 216172876603064324, 216172910962802692,
  288230539360468996, 288230608079945732, 72057636987600901, 72057645577535493, 144115248205398021,
  144115265385267205, 216172876603064325, 216172910962802693, 288230539360468997,
  288230608079945733, 72057637004378118, 72057645594312710, 144115248222175238, 144115265402044422,
  216172876619841542, 216172910979579910, 288230539377246214, 288230608096722950, 72057637004378120,
  72057645594312712, 144115248222175240, 144115265402044424, 216172876619841544, 216172910979579912,
  288230539377246216, 288230608096722952, 8623489034, 12918456330, 17213423626, 21508390922,
  25803358218, 30098325514, 34393292810, 38688260106, 8623489038, 12918456334, 17213423630,
  21508390926, 25803358222, 30098325518, 34393292814, 38688260110, 8640266258, 12935233554,
  17230200850, 21525168146, 25820135442, 30115102738, 34410070034, 38705037330, 8640266266,
  12935233562, 17230200858, 21525168154, 25820135450, 30115102746, 34410070042, 38705037338,
  8657043490, 12952010786, 17246978082, 21541945378, 25836912674, 30131879970, 34426847266,
  38721814562, 8657043506, 12952010802, 17246978098, 21541945394, 25836912690, 30131879986,
  34426847282, 38721814578, 8673820738, 12968788034, 17263755330, 21558722626, 25853689922,
  30148657218, 34443624514, 38738591810, 8673820770, 12968788066, 17263755362, 21558722658,
  25853689954, 30148657250, 34443624546, 38738591842, 72057637021155338, 72057645611089930,
  144115248238952458, 144115265418821642, 216172876636618762, 216172910996357130,
  288230539394023434, 288230608113500170, 72057637021155342, 72057645611089934, 144115248238952462,
  144115265418821646, 216172876636618766, 216172910996357134, 288230539394023438,
  288230608113500174, 72057637037932562, 72057645627867154, 144115248255729682, 144115265435598866,
  216172876653395986, 216172911013134354, 288230539410800658, 288230608130277394, 72057637037932570,
  72057645627867162, 144115248255729690, 144115265435598874, 216172876653395994, 216172911013134362,
  288230539410800666, 288230608130277402, 72057637054709794, 72057645644644386, 144115248272506914,
  144115265452376098, 216172876670173218, 216172911029911586, 288230539427577890,
  288230608147054626, 72057637054709810, 72057645644644402, 144115248272506930, 144115265452376114,
  216172876670173234, 216172911029911602, 288230539427577906, 288230608147054642, 72057637071487042,
  72057645661421634, 144115248289284162, 144115265469153346, 216172876686950466, 216172911046688834,
  288230539444355138, 288230608163831874, 72057637071487074, 72057645661421666, 144115248289284194,
  144115265469153378, 216172876686950498, 216172911046688866, 288230539444355170,
  288230608163831906, 360288270837350400, 360288408276303872, 432346139753185280,
  504404008669020160, 576462152462761984, 648520846012317696, 720580639073501184,
  1729391353651003392, 360288270837350401, 360288408276303873, 432346139753185281,
  504404008669020161, 576462152462761985, 648520846012317697, 720580639073501185,
  1729391353651003393, 360288270837350402, 360288408276303874, 432346139753185282,
  504404008669020162, 576462152462761986, 648520846012317698, 720580639073501186,
  1729391353651003394, 360288270837350403, 360288408276303875, 432346139753185283,
  504404008669020163, 576462152462761987, 648520846012317699, 720580639073501187,
  1729391353651003395, 360288270837350404, 360288408276303876, 432346139753185284,
  504404008669020164, 576462152462761988, 648520846012317700, 720580639073501188,
  1729391353651003396, 360288270837350405, 360288408276303877, 432346139753185285,
  504404008669020165, 576462152462761989, 648520846012317701, 720580639073501189,
  1729391353651003397, 360288270854127622, 360288408293081094, 432346139769962502,
  504404008685797382, 576462152479539206, 648520846029094918, 720580639090278406,
  1729391353667780614, 360288270854127624, 360288408293081096, 432346139769962504,
  504404008685797384, 576462152479539208, 648520846029094920, 720580639090278408,
  1729391353667780616, 8690598018, 12985565314, 17280532610, 21575499906, 25870467202, 30165434498,
  34460401794, 38755369090, 8707375298, 13002342594, 17297309890, 21592277186, 25887244482,
  30182211778, 34477179074, 38772146370, 8724152642, 13019119938, 17314087234, 21609054530,
  25904021826, 30198989122, 34493956418, 38788923714, 8740930114, 13035897410, 17330864706,
  21625832002, 25920799298, 30215766594, 34510733890, 38805701186, 8757707842, 13052675138,
  17347642434, 21642609730, 25937577026, 30232544322, 34527511618, 38822478914, 8791263298,
  13086230594, 17381197890, 21676165186, 25971132482, 30266099778, 34561067074, 38856034370,
  8824821826, 13119789122, 17414756418, 21709723714, 26004691010, 30299658306, 34594625602,
  38889592898, 8992610370, 13287577666, 17582544962, 21877512258, 26172479554, 30467446850,
  34762414146, 39057381442, 360288270870904842, 360288408309858314, 432346139786739722,
  504404008702574602, 576462152496316426, 648520846045872138, 720580639107055626,
  1729391353684557834, 360288270870904846, 360288408309858318, 432346139786739726,
  504404008702574606, 576462152496316430, 648520846045872142, 720580639107055630,
  1729391353684557838, 360288270887682066, 360288408326635538, 432346139803516946,
  504404008719351826, 576462152513093650, 648520846062649362, 720580639123832850,
  1729391353701335058, 360288270887682074, 360288408326635546, 432346139803516954,
  504404008719351834, 576462152513093658, 648520846062649370, 720580639123832858,
  1729391353701335066, 360288270904459298, 360288408343412770, 432346139820294178,
  504404008736129058, 576462152529870882, 648520846079426594, 720580639140610082,
  1729391353718112290, 360288270904459314, 360288408343412786, 432346139820294194,
  504404008736129074, 576462152529870898, 648520846079426610, 720580639140610098,
  1729391353718112306, 360288270921236546, 360288408360190018, 432346139837071426,
  504404008752906306, 576462152546648130, 648520846096203842, 720580639157387330,
  1729391353734889538, 360288270921236578, 360288408360190050, 432346139837071458,
  504404008752906338, 576462152546648162, 648520846096203874, 720580639157387362,
  1729391353734889570, 72057637088264322, 72057645678198914, 144115248306061442, 144115265485930626,
  216172876703727746, 216172911063466114, 288230539461132418, 288230608180609154, 72057637105041602,
  72057645694976194, 144115248322838722, 144115265502707906, 216172876720505026, 216172911080243394,
  288230539477909698, 288230608197386434, 72057637121818946, 72057645711753538, 144115248339616066,
  144115265519485250, 216172876737282370, 216172911097020738, 288230539494687042,
  288230608214163778, 72057637138596418, 72057645728531010, 144115248356393538, 144115265536262722,
  216172876754059842, 216172911113798210, 288230539511464514, 288230608230941250, 72057637155374146,
  72057645745308738, 144115248373171266, 144115265553040450, 216172876770837570, 216172911130575938,
  288230539528242242, 288230608247718978, 72057637188929602, 72057645778864194, 144115248406726722,
  144115265586595906, 216172876804393026, 216172911164131394, 288230539561797698,
  288230608281274434, 72057637222488130, 72057645812422722, 144115248440285250, 144115265620154434,
  216172876837951554, 216172911197689922, 288230539595356226, 288230608314832962, 72057637390276674,
  72057645980211266, 144115248608073794, 144115265787942978, 216172877005740098, 216172911365478466,
  288230539763144770, 288230608482621506, 360288270938013826, 360288408376967298,
  432346139853848706, 504404008769683586, 576462152563425410, 648520846112981122,
  720580639174164610, 1729391353751666818, 360288270954791106, 360288408393744578,
  432346139870625986, 504404008786460866, 576462152580202690, 648520846129758402,
  720580639190941890, 1729391353768444098, 360288270971568450, 360288408410521922,
  432346139887403330, 504404008803238210, 576462152596980034, 648520846146535746,
  720580639207719234, 1729391353785221442, 360288270988345922, 360288408427299394,
  432346139904180802, 504404008820015682, 576462152613757506, 648520846163313218,
  720580639224496706, 1729391353801998914, 360288271005123650, 360288408444077122,
  432346139920958530, 504404008836793410, 576462152630535234, 648520846180090946,
  720580639241274434, 1729391353818776642, 360288271038679106, 360288408477632578,
  432346139954513986, 504404008870348866, 576462152664090690, 648520846213646402,
  720580639274829890, 1729391353852332098, 360288271072237634, 360288408511191106,
  432346139988072514, 504404008903907394, 576462152697649218, 648520846247204930,
  720580639308388418, 1729391353885890626, 360288271240026178, 360288408678979650,
  432346140155861058, 504404009071695938, 576462152865437762, 648520846414993474,
  720580639476176962, 1729391354053679170];

const BL_OFFSET: i32[] = [1, 5, 9, 13, 17, 25, 33, 41, 49, 65, 81, 97, 113, 145, 177, 209, 241, 305, 369, 497, 753, 1265, 2289, 4337, 8433, 16625];

const BL_EXTRA: i32[] = [2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 7, 8, 9, 10, 11, 12, 13, 24];

const CL_ORDER: i32[] = [1, 2, 3, 4, 0, 5, 17, 6, 16, 7, 8, 9, 10, 11, 12, 13, 14, 15];

// Bit count in bits 16 and up, code length below, for the next four bits.
const CL_FIXED: i32[] = [0x020000, 0x020004, 0x020003, 0x030002, 0x020000, 0x020004, 0x020003, 0x040001, 0x020000, 0x020004, 0x020003, 0x030002, 0x020000, 0x020004, 0x020003, 0x040005];

// The last distance that distance codes 0 to 15 change, and the change plus three.
const DIST_RING: i32[] = [0, 1, 2, 3, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1];

const DIST_DELTA: i32[] = [3, 3, 3, 3, 2, 4, 1, 5, 0, 6, 2, 4, 1, 5, 0, 6];

const DICT_BITS: i32[] = [0, 0, 0, 0, 10, 10, 11, 11, 10, 10, 10, 10, 10, 9, 9, 8, 7, 7, 8, 7, 7, 6, 6, 5, 5];

const DICT_OFFSET: i32[] = [0, 0, 0, 0, 0, 4096, 9216, 21504, 35840, 44032, 53248, 63488, 74752, 87040, 93696, 100864, 104704, 106752, 108928, 113536, 115968, 118528, 119872, 121280, 122016];

<<Transform tables>>

<<Context table>>
```

The transforms come from Appendix B of RFC 7932.

```fern
<<Transform tables>>=
// The prefix of transform t is affix 2t and its suffix is affix 2t + 1.
// Affix k is AFFIX[AFFIX_AT[k]] up to AFFIX[AFFIX_AT[k + 1]].
const AFFIX: u8[] = [
  32, 32, 32, 32, 32, 116, 104, 101, 32, 32, 115, 32, 32, 32, 111, 102, 32, 32,
  97, 110, 100, 32, 44, 32, 32, 44, 32, 32, 32, 32, 105, 110, 32, 32, 116, 111, 32, 101, 32, 32, 34,
  46, 34, 62, 10, 93, 32, 102, 111, 114, 32, 32, 97, 32, 32, 116, 104, 97, 116, 32, 32, 46, 32, 46,
  32, 44, 32, 32, 119, 105, 116, 104, 32, 39, 32, 102, 114, 111, 109, 32, 32, 98, 121, 32, 32, 116,
  104, 101, 32, 46, 32, 84, 104, 101, 32, 32, 111, 110, 32, 32, 97, 115, 32, 32, 105, 115, 32, 105,
  110, 103, 32, 10, 9, 58, 32, 46, 32, 101, 100, 32, 40, 44, 32, 32, 97, 116, 32, 108, 121, 32, 32,
  116, 104, 101, 32, 32, 111, 102, 32, 32, 44, 32, 34, 46, 40, 32, 34, 62, 61, 34, 32, 46, 46, 99,
  111, 109, 47, 32, 116, 104, 101, 32, 32, 111, 102, 32, 116, 104, 101, 32, 39, 46, 32, 84, 104,
  105, 115, 32, 44, 46, 32, 40, 46, 32, 110, 111, 116, 32, 32, 61, 34, 101, 114, 32, 32, 32, 97,
  108, 32, 32, 61, 39, 34, 46, 32, 32, 40, 102, 117, 108, 32, 32, 46, 32, 105, 118, 101, 32, 108,
  101, 115, 115, 32, 39, 101, 115, 116, 32, 32, 46, 34, 62, 32, 61, 39, 44, 105, 122, 101, 32, 46,
  194, 160, 32, 44, 61, 34, 61, 34, 111, 117, 115, 32, 44, 32, 61, 39, 32, 44, 32, 61, 34, 32, 44,
  32, 44, 40, 46, 32, 32, 46, 61, 39, 32, 46, 32, 32, 61, 34, 32, 61, 39, 32, 61, 39,
];

const AFFIX_AT: i32[] = [
  0, 0, 0, 0, 1, 2, 3, 3, 3, 3, 4, 4, 9, 10, 10, 12, 13, 13, 17, 17, 17, 17,
  22, 22, 22, 22, 22, 24, 25, 25, 27, 28, 29, 29, 33, 33, 37, 39, 40, 40, 41, 41, 42, 42, 44, 44,
  45, 45, 45, 45, 46, 46, 51, 51, 51, 51, 51, 51, 54, 54, 60, 61, 61, 61, 63, 64, 64, 65, 67, 67,
  67, 67, 73, 73, 74, 74, 80, 80, 84, 84, 84, 84, 84, 89, 89, 89, 89, 89, 95, 95, 95, 95, 99, 99,
  103, 103, 107, 107, 107, 107, 111, 111, 113, 113, 114, 115, 117, 117, 120, 120, 120, 120, 120,
  120, 120, 120, 121, 121, 123, 123, 123, 123, 127, 127, 130, 135, 139, 139, 139, 139, 139, 140,
  142, 142, 143, 144, 145, 145, 146, 146, 148, 148, 150, 151, 152, 157, 157, 162, 170, 170, 171,
  171, 178, 178, 179, 180, 181, 181, 182, 182, 183, 183, 188, 189, 191, 191, 194, 195, 196, 196,
  199, 200, 200, 200, 202, 202, 203, 203, 205, 206, 207, 207, 211, 212, 214, 214, 218, 218, 223,
  223, 224, 224, 228, 229, 230, 230, 232, 233, 235, 235, 236, 236, 240, 240, 241, 243, 243, 244,
  245, 245, 247, 247, 249, 249, 253, 253, 255, 255, 257, 258, 259, 260, 262, 263, 265, 265, 266,
  266, 267, 267, 269, 270, 271, 271, 273, 274, 276, 277, 279, 280, 282, 283, 285,
];

// Kind 0 keeps the word. Kinds 1 to 9 remove that many last bytes. Kind 10
// changes the first letter to upper case, and kind 11 changes all letters.
// Kinds 12 to 20 remove 1 to 9 first bytes.
const TRANSFORM_KIND: i32[] = [
  0, 0, 0, 12, 10, 0, 0, 0, 0, 10, 0, 13, 1, 0, 0, 10, 0, 0, 0, 0, 0,
  0, 0, 3, 0, 0, 14, 2, 0, 0, 10, 0, 0, 0, 15, 0, 0, 0, 0, 16, 17, 0, 4, 0, 11, 0, 0, 0, 7, 1, 0, 0,
  0, 0, 20, 18, 6, 0, 10, 8, 0, 0, 0, 5, 9, 10, 10, 0, 11, 10, 0, 0, 0, 0, 10, 0, 0, 0, 10, 10, 0,
  0, 0, 11, 0, 11, 0, 11, 10, 0, 0, 10, 0, 0, 11, 0, 10, 11, 0, 10, 0, 11, 0, 0, 10, 11, 0, 11, 10,
  10, 11, 11, 11, 11, 11, 11, 11, 11, 10, 11, 10,
];
```

The context table gives the context ID of a literal from its two last bytes. Section 7.1 of RFC 7932 describes it.

```fern
<<Context table>>=
// For each context mode, 256 entries for the last byte and 256 for the byte before it.
const CONTEXT: u8[] = [
  0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21,
  22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45,
  46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 0, 1, 2, 3, 4, 5, 6, 7, 8,
  9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33,
  34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57,
  58, 59, 60, 61, 62, 63, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20,
  21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44,
  45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 0, 1, 2, 3, 4, 5, 6,
  7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31,
  32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55,
  56, 57, 58, 59, 60, 61, 62, 63, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 6, 6, 7, 7,
  7, 7, 8, 8, 8, 8, 9, 9, 9, 9, 10, 10, 10, 10, 11, 11, 11, 11, 12, 12, 12, 12, 13, 13, 13, 13, 14,
  14, 14, 14, 15, 15, 15, 15, 16, 16, 16, 16, 17, 17, 17, 17, 18, 18, 18, 18, 19, 19, 19, 19, 20,
  20, 20, 20, 21, 21, 21, 21, 22, 22, 22, 22, 23, 23, 23, 23, 24, 24, 24, 24, 25, 25, 25, 25, 26,
  26, 26, 26, 27, 27, 27, 27, 28, 28, 28, 28, 29, 29, 29, 29, 30, 30, 30, 30, 31, 31, 31, 31, 32,
  32, 32, 32, 33, 33, 33, 33, 34, 34, 34, 34, 35, 35, 35, 35, 36, 36, 36, 36, 37, 37, 37, 37, 38,
  38, 38, 38, 39, 39, 39, 39, 40, 40, 40, 40, 41, 41, 41, 41, 42, 42, 42, 42, 43, 43, 43, 43, 44,
  44, 44, 44, 45, 45, 45, 45, 46, 46, 46, 46, 47, 47, 47, 47, 48, 48, 48, 48, 49, 49, 49, 49, 50,
  50, 50, 50, 51, 51, 51, 51, 52, 52, 52, 52, 53, 53, 53, 53, 54, 54, 54, 54, 55, 55, 55, 55, 56,
  56, 56, 56, 57, 57, 57, 57, 58, 58, 58, 58, 59, 59, 59, 59, 60, 60, 60, 60, 61, 61, 61, 61, 62,
  62, 62, 62, 63, 63, 63, 63, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4, 4, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 8, 12, 16, 12, 12, 20, 12, 16, 24, 28, 12, 12, 32, 12, 36, 12, 44, 44, 44, 44, 44, 44, 44, 44,
  44, 44, 32, 32, 24, 40, 28, 12, 12, 48, 52, 52, 52, 48, 52, 52, 52, 48, 52, 52, 52, 52, 52, 48,
  52, 52, 52, 52, 52, 48, 52, 52, 52, 52, 52, 24, 12, 28, 12, 12, 12, 56, 60, 60, 60, 56, 60, 60,
  60, 56, 60, 60, 60, 60, 60, 56, 60, 60, 60, 60, 60, 56, 60, 60, 60, 60, 60, 24, 12, 28, 12, 0, 0,
  1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1,
  0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 2, 3, 2,
  3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3,
  2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 2, 3, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 3, 3, 3, 3, 3, 3, 3,
  3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 0, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8,
  8, 8, 8, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16,
  16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16,
  16, 16, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24,
  24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24,
  24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 24, 32, 32, 32, 32, 32, 32,
  32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32,
  32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 32,
  32, 32, 32, 32, 32, 32, 32, 32, 32, 32, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40,
  40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 40,
  40, 40, 40, 40, 40, 40, 40, 40, 40, 40, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48, 48,
  48, 56, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
  2, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
  3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 4,
  4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4,
  4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 5, 5, 5,
  5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5,
  5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 7,
];
```

## Compress a stream

The fast encoder uses LZ77 matches and fixed Huffman trees. Its match history has a fixed size.

```fern
<<Compress a stream>>=
pub function compress(input: u8[]): u8[] {
  return encoder.compress(input);
}
```

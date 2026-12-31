# The entropy codes of JPEG XL

This module reads the bits and the entropy-coded integers of a JPEG XL file. `std/jxl/decode` and its other modules use it.

## Model

Each entropy-coded part of a file starts with its codes: an optional LZ77 mode, a map from contexts to clusters, and one code for each cluster. A code is a prefix code, as in Brotli, or an ANS distribution with 4096 parts.

A symbol of a code is a token. A small token is the number itself. A larger token gives the first bits, the last bits and the count of the bits between them, which follow in the file.

`In` holds the place in the data, the state of the ANS decoder and the window of LZ77. The caller keeps the data and gives it to each function. A function puts the number that it reads in `v`.

## Contracts

A read after the end of the section gives zero bits. `ended` tells if a read went past the end. Data that no encoder can write sets `bad`. After `bad` is true the numbers have no meaning, but each function returns.

A loop that reads numbers must stop when `failed` gives true. A test for each row of an image is sufficient.

## Module assembly

```fern
<<*>>=
// The bits and the entropy codes of JPEG XL.
import "core/cmp";
import "std/i32";

<<bits>>

<<codes>>

<<ANS>>

<<prefix codes>>

<<numbers>>

<<contexts>>
```

### `bits`

The first bit of the data is the lowest bit of the first byte. `word` holds the next `n` bits. A refill gives 56 bits or more, which is sufficient for one symbol and its extra bits.

```fern
<<bits>>=
pub struct In {
  at: i32,
  end: i32,
  word: u64,
  n: i32,
  v: i32,
  state: i64,
  copies: i32,
  from: i32,
  window: i32[],
  seen: i32,
  wide: i32,
  bad: bool,
}

// The bytes of `data` from `at` to `end`.
pub function open(at: i32, end: i32): In {
  In { at: at, end: end, word: 0u64, n: 0, v: 0, state: 0i64, copies: 0, from: 0, window: [], seen: 0, wide: 0, bad: at > end }
}

@inline
function le64(data: [u8], at: i32): u64 {
  data[at] as u64 | data[at + 1] as u64 << 8 | data[at + 2] as u64 << 16 | data[at + 3] as u64 << 24
    | data[at + 4] as u64 << 32 | data[at + 5] as u64 << 40 | data[at + 6] as u64 << 48 | data[at + 7] as u64 << 56
}

function refill_end(own s: In, data: [u8]): In {
  let word = s.word;
  let n = s.n;
  let at = s.at;
  while n <= 56 {
    if at < s.end {
      word |= data[at] as u64 << n as u64;
    }
    at += 1;
    n += 8;
  }
  In { ...s, at: at, word: word, n: n }
}

@inline
pub function refill(own s: In, data: [u8]): In {
  if s.at + 8 > s.end {
    return refill_end(s, data);
  }
  In { ...s, word: s.word | le64(data, s.at) << s.n as u64, at: s.at + (63 - s.n >> 3), n: s.n | 56 }
}

// The next `n` bits, from 0 to 32.
pub function bits(own s: In, data: [u8], n: i32): In {
  let r = if s.n < n { refill(s, data) } else { s };
  In { ...r, v: (r.word & (1u64 << n as u64) - 1u64) as i32, word: r.word >> n as u64, n: r.n - n }
}

// The place of the next bit.
pub function place(s: In): i64 {
  8i64 * (s.at as i64) - s.n as i64
}

pub function ended(s: In): bool {
  place(s) > 8i64 * (s.end as i64)
}

pub function failed(s: In): bool {
  s.bad || ended(s)
}

pub function spoiled(own s: In): In {
  In { ...s, bad: true }
}

// The bits to the next byte must be zero.
pub function aligned(own s: In, data: [u8]): In {
  let n = s.n & 7;
  let r = bits(s, data, n);
  if r.v != 0 { spoiled(r) } else { r }
}

// The least `n` with `1 << n` not less than `v`, for a `v` of 1 or more.
pub function ceil_log2(v: i32): i32 {
  32 - (v - 1).leading_zeros()
}

// The signed number of the unsigned `v`: 0, -1, 1, -2, 2 and so on.
@inline
pub function signed(v: i32): i32 {
  (v as u32 >> 1u32) as i32 ^ -(v & 1)
}
```

### `codes`

`map` gives the cluster of each context. `alpha` is the binary logarithm of the size of an ANS table. `config` has three small numbers for each cluster: how a token splits.

An LZ77 token is a token of `lz_min` or more. Its number plus `lz_len` is the length of the copy, and the distance has the cluster `lz_cluster`.

```fern
<<codes>>=
pub struct Codes {
  map: i32[],
  clusters: i32,
  prefix: bool,
  alpha: i32,
  table: i64[],
  roots: i32[],
  counts: i32[],
  first: i32[],
  symbols: i32[],
  config: i32[],
  lz: bool,
  lz_min: i32,
  lz_len: i32,
  lz_config: i32,
  lz_cluster: i32,
}

pub function no_codes(): Codes {
  Codes { map: [], clusters: 0, prefix: false, alpha: 5, table: [], roots: [], counts: [], first: [], symbols: [], config: [], lz: false, lz_min: 1 << 20, lz_len: 0, lz_config: 0, lz_cluster: 0 }
}

// One of four forms: a value, or an offset and a count of bits.
pub function choice(own s: In, data: [u8], offsets: [i32], counts: [i32]): In {
  let r = bits(s, data, 2);
  let k = r.v;
  let e = bits(r, data, counts[k]);
  In { ...e, v: e.v + offsets[k] }
}

function read_config(own s: In, data: [u8], alpha: i32): In {
  let r = bits(s, data, ceil_log2(alpha + 1));
  let split = r.v;
  if split == alpha {
    return r;
  }
  if split > alpha {
    return spoiled(r);
  }
  let m = bits(r, data, ceil_log2(split + 1));
  let high = m.v;
  if high > split {
    return spoiled(m);
  }
  let l = bits(m, data, ceil_log2(split - high + 1));
  if high + l.v > split {
    return spoiled(l);
  }
  In { ...l, v: split | high << 8 | l.v << 16 }
}
```

### `ANS`

The state of the decoder has 32 bits. Its low 12 bits select one of the 4096 parts of the distribution, and an alias table gives the symbol of the part. The table has one row for each group of parts. A row holds two symbols: its own, for the parts before the cutoff, and the alias.

A row is one number of 64 bits. Its low 16 bits have the cutoff and the alias, with 8 bits each. Then come the frequency of the own symbol and the offset of the alias, with 16 bits each. The last 16 bits have the XOR of the two frequencies.

```fern
<<ANS>>=
const PARTS: i32 = 4096;

const FINAL_STATE: i64 = 1245184i64;

// A number from 0 to 255 in 1 to 11 bits, or to 65535 with `wide` of 4.
function short_number(own s: In, data: [u8], wide: i32): In {
  let r = bits(s, data, 1);
  if r.v == 0 {
    return r;
  }
  let k = bits(r, data, wide);
  let n = k.v;
  let e = bits(k, data, n);
  In { ...e, v: e.v + (1 << n) }
}

function flat(n: i32): i32[] {
  let out = __alloc_i32(n);
  for i in 0..n {
    out = out.with(i, PARTS / n + (if i < PARTS % n { 1 } else { 0 }));
  }
  out
}

function one_or_two(own s: In, data: [u8]): (i32[], In) {
  let c = bits(s, data, 1);
  let two = c.v == 1;
  let a = short_number(c, data, 3);
  let x = a.v;
  if !two {
    return (__alloc_i32(x + 1).with(x, PARTS), a);
  }
  let b = short_number(a, data, 3);
  let y = b.v;
  if x == y {
    return ([PARTS], spoiled(b));
  }
  let p = bits(b, data, 12);
  (__alloc_i32(x.max(y) + 1).with(x, p.v).with(y, PARTS - p.v), p)
}

// The code of a logarithm of a count: 3 bits, or more for the rare ones.
function log_code(own s: In, data: [u8]): In {
  let r = refill(s, data);
  let w = (r.word & 127u64) as i32;
  let (n, v) = match w & 7 {
    0 => (3, 10),
    2 => (3, 7),
    4 => (3, 6),
    5 => (3, 8),
    6 => (3, 9),
    3 => (4, if (w & 8) == 0 { 3 } else { 1 }),
    7 => (4, if (w & 8) == 0 { 5 } else { 2 }),
    _ => rare_log(w),
  };
  let e = bits(r, data, n);
  In { ...e, v: v }
}

function rare_log(w: i32): (i32, i32) {
  if (w & 8) != 0 {
    return (4, 4);
  }
  if (w & 16) != 0 {
    return (5, 0);
  }
  if (w & 32) != 0 {
    return (6, 11);
  }
  (7, if (w & 64) == 0 { 12 } else { 13 })
}

// The logarithms of the counts, and in `same` the length of each run of
// equal counts at the place where it starts.
struct Logs { logs: i32[], same: i32[], omit: i32 }

function read_logs(own s: In, data: [u8], n: i32): (Logs, In) {
  let logs = __alloc_i32(n);
  let same = __alloc_i32(n);
  let omit = -1;
  let most = -1;
  let i = 0;
  let r = s;
  while i < n {
    r = log_code(r, data);
    let v = r.v;
    logs = logs.with(i, v);
    if v == 13 {
      r = short_number(r, data, 3);
      same = same.with(i, r.v + 5);
      i += r.v + 4;
      continue;
    }
    if v > most {
      most = v;
      omit = i;
    }
    i += 1;
  }
  (Logs { logs: logs, same: same, omit: omit }, r)
}

// The count of the logarithm `log`, with fewer bits for a small `shift`.
function read_count(own s: In, data: [u8], log: i32, shift: i32): In {
  if log < 2 {
    return In { ...s, v: log };
  }
  let k = log - 1;
  let n = k.min(shift - (12 - k >> 1)).max(0);
  let r = bits(s, data, n);
  In { ...r, v: (1 << k) + (r.v << k - n) }
}

function read_shift(own s: In, data: [u8]): In {
  let r = s;
  let log = 0;
  while log < 3 {
    r = bits(r, data, 1);
    if r.v == 0 {
      break;
    }
    log += 1;
  }
  let e = bits(r, data, log);
  let shift = (e.v | 1 << log) - 1;
  if shift > 13 { spoiled(e) } else { In { ...e, v: shift } }
}

function many(own s: In, data: [u8]): (i32[], In) {
  let sh = read_shift(s, data);
  let shift = sh.v;
  let ln = short_number(sh, data, 3);
  let n = ln.v + 3;
  let (logs, r) = read_logs(ln, data, n);
  if logs.omit < 0 {
    return ([PARTS], spoiled(r));
  }
  let out = __alloc_i32(n);
  let total = 0;
  let left = 0;
  let same = 0;
  let cur = r;
  for i in 0..n {
    if logs.same[i] > 0 {
      left = logs.same[i] - 1;
      same = if i > 0 { out[i - 1] } else { 0 };
    }
    if left > 0 {
      left -= 1;
      out = out.with(i, same);
      total += same;
    } else if i != logs.omit {
      cur = read_count(cur, data, logs.logs[i], shift);
      out = out.with(i, cur.v);
      total += cur.v;
    }
  }
  if total >= PARTS {
    return ([PARTS], spoiled(cur));
  }
  (out.with(logs.omit, PARTS - total), cur)
}

function read_distribution(own s: In, data: [u8]): (i32[], In) {
  let r = bits(s, data, 1);
  if r.v == 1 {
    return one_or_two(r, data);
  }
  let f = bits(r, data, 1);
  if f.v == 1 {
    let n = short_number(f, data, 3);
    return (flat(n.v + 1), n);
  }
  many(f, data)
}

function row(cutoff: i32, alias: i32, own_count: i32, offset: i32, alias_count: i32): i64 {
  cutoff as i64 | alias as i64 << 8 | own_count as i64 << 16 | offset as i64 << 32 | (own_count ^ alias_count) as i64 << 48
}

// The place of the one symbol with all the parts, or -1.
function sole(counts: [i32]): i32 {
  for i in 0..counts.len() {
    if counts[i] == PARTS {
      return i;
    }
  }
  -1
}

function count_at(counts: [i32], i: i32): i32 {
  if i < counts.len() { counts[i] } else { 0 }
}

struct Shares { cut: i32[], alias: i32[], offset: i32[] }

// Moves the parts of the symbols with too many parts to the rows with too few.
function shared(counts: [i32], size: i32, each: i32): Shares {
  let cut = __alloc_i32(size);
  let alias = __alloc_i32(size);
  let offset = __alloc_i32(size);
  let over = __alloc_i32(size + 1);
  let under = __alloc_i32(size + 1);
  let overs = 0;
  let unders = 0;
  for i in 0..size {
    let c = count_at(counts, i);
    cut = cut.with(i, c);
    if c > each {
      over = over.with(overs, i);
      overs += 1;
    } else if c < each {
      under = under.with(unders, i);
      unders += 1;
    }
  }
  while overs > 0 && unders > 0 {
    let o = over[overs - 1];
    let u = under[unders - 1];
    overs -= 1;
    unders -= 1;
    cut = cut.with(o, cut[o] - (each - cut[u]));
    alias = alias.with(u, o);
    offset = offset.with(u, cut[o]);
    if cut[o] < each {
      under = under.with(unders, o);
      unders += 1;
    } else if cut[o] > each {
      over = over.with(overs, o);
      overs += 1;
    }
  }
  Shares { cut: cut, alias: alias, offset: offset }
}

function add_rows(own table: i64[], counts: [i32], alpha: i32): i64[] {
  let size = 1 << alpha;
  let each = PARTS >> alpha;
  let one = sole(counts);
  if one >= 0 {
    for i in 0..size {
      table = table.append(row(0, one, 0, each * i, PARTS));
    }
    return table;
  }
  let s = shared(counts, size, each);
  for i in 0..size {
    table = table.append(
      if s.cut[i] == each { row(0, i, count_at(counts, i), 0, count_at(counts, i)) } else { row(s.cut[i], s.alias[i], count_at(counts, i), s.offset[i] - s.cut[i], count_at(counts, s.alias[i])) },
    );
  }
  table
}
```

### `prefix codes`

A prefix code has the format of Brotli, with an alphabet of up to 32768 symbols and codes of up to 15 bits. `roots` has 1024 entries for each cluster: the symbol and the length of each code of up to 10 bits. The entry -1 is the start of a longer code, which `long_symbol` reads bit by bit from the counts of the lengths.

```fern
<<prefix codes>>=
const ROOT: i32 = 10;

function reversed(v: i32, n: i32): i32 {
  let out = 0;
  let rest = v;
  for _ in 0..n {
    out = out << 1 | rest & 1;
    rest >>= 1;
  }
  out
}

// Adds the code with these lengths. The lengths must fill the code space,
// unless one symbol alone has a length.
function add_prefix(own c: Codes, lens: [i32]): Codes {
  let counts = __alloc_i32(16);
  let used = 0;
  for l in lens {
    if l > 0 {
      counts = counts.with(l, counts[l] + 1);
      used += 1;
    }
  }
  let next = __alloc_i32(17);
  for l in 1..16 {
    next = next.with(l + 1, next[l] + counts[l]);
  }
  let symbols = __alloc_i32(used);
  for i in 0..lens.len() {
    let l = lens[i];
    if l > 0 {
      symbols = symbols.with(next[l], i);
      next = next.with(l, next[l] + 1);
    }
  }
  let at = c.symbols.len();
  Codes {
    ...c,
    roots: add_roots(c.roots, counts, symbols),
    first: c.first.append(at),
    counts: appended(c.counts, counts),
    symbols: appended(c.symbols, symbols),
  }
}

function appended(own xs: i32[], more: [i32]): i32[] {
  for x in more {
    xs = xs.append(x);
  }
  xs
}

function add_roots(own roots: i32[], counts: [i32], symbols: [i32]): i32[] {
  let base = roots.len();
  let size = 1 << ROOT;
  for _ in 0..size {
    roots = roots.append(if symbols.len() == 1 { symbols[0] << 4 } else { -1 });
  }
  if symbols.len() == 1 {
    return roots;
  }
  let code = 0;
  let k = 0;
  for l in 1..ROOT + 1 {
    for _ in 0..counts[l] {
      let at = reversed(code, l);
      while at < size {
        roots = roots.with(base + at, symbols[k] << 4 | l);
        at += 1 << l;
      }
      code += 1;
      k += 1;
    }
    code <<= 1;
  }
  roots
}

function long_symbol(own s: In, c: Codes, cluster: i32): In {
  let code = 0;
  let low = 0;
  let index = c.first[cluster];
  for l in 1..16 {
    code |= (s.word >> (l - 1) as u64) as i32 & 1;
    let count = c.counts[16 * cluster + l];
    if code - low < count {
      return In { ...s, v: c.symbols[index + code - low], word: s.word >> l as u64, n: s.n - l };
    }
    index += count;
    low = low + count << 1;
    code <<= 1;
  }
  spoiled(In { ...s, v: 0 })
}

@inline
function prefix_symbol(own s: In, c: Codes, cluster: i32): In {
  let e = c.roots[(cluster << ROOT) + (s.word & 1023u64) as i32];
  if e < 0 {
    return long_symbol(s, c, cluster);
  }
  In { ...s, v: e >> 4, word: s.word >> (e & 15) as u64, n: s.n - (e & 15) }
}

function sorted4(own v: i32[], from: i32, to: i32): i32[] {
  for i in from..to {
    for j in i + 1..to {
      if v[j] < v[i] {
        let t = v[i];
        v = v.with(i, v[j]).with(j, t);
      }
    }
  }
  v
}

// A code of one to four symbols, which the file lists.
function simple_lengths(own s: In, data: [u8], size: i32): (i32[], In) {
  let r = bits(s, data, 2);
  let n = r.v + 1;
  let wide = ceil_log2(size);
  let cur = r;
  let lens = __alloc_i32(size);
  let list: i32[] = [];
  for _ in 0..n {
    cur = bits(cur, data, wide);
    let sym = cur.v;
    if sym >= size || lens[sym] > 0 {
      return (lens, spoiled(cur));
    }
    lens = lens.with(sym, 1);
    list = list.append(sym);
  }
  let deep = false;
  if n == 4 {
    cur = bits(cur, data, 1);
    deep = cur.v == 1;
  }
  let shape: i32[] = if n == 3 { [1, 2, 2] } else if deep { [1, 2, 3, 3] } else if n == 4 { [2, 2, 2, 2] } else { [1, 1] };
  for i in 0..n {
    lens = lens.with(list[i], shape[i]);
  }
  (lens, cur)
}

// The count of the bits of a length at the start of `w`, and the length.
function short_length(w: i32): (i32, i32) {
  match w & 3 {
    0 => (2, 0),
    1 => (2, 4),
    2 => (2, 3),
    _ => if (w & 4) == 0 { (3, 2) } else if (w & 8) == 0 { (4, 1) } else { (4, 5) },
  }
}

// The code of the lengths: each length is in 2 to 4 bits.
function length_code(own s: In, data: [u8], skip: i32): (Codes, In) {
  let order: i32[] = [1, 2, 3, 4, 0, 5, 17, 6, 16, 7, 8, 9, 10, 11, 12, 13, 14, 15];
  let lens = __alloc_i32(18);
  let space = 32;
  let used = 0;
  let i = skip;
  let r = s;
  while i < 18 && space > 0 {
    r = refill(r, data);
    let (n, l) = short_length((r.word & 15u64) as i32);
    r = bits(r, data, n);
    lens = lens.with(order[i], l);
    if l > 0 {
      space -= 32 >> l;
      used += 1;
    }
    i += 1;
  }
  let whole = used == 1 || space == 0;
  (add_prefix(no_codes(), lens), if whole { r } else { spoiled(r) })
}

// The state of the run-length code of the lengths.
struct Runs { lens: i32[], at: i32, last: i32, run: i32, value: i32, space: i32 }

function filled(own xs: i32[], at: i32, n: i32, value: i32): i32[] {
  for i in at..at + n {
    xs = xs.with(i, value);
  }
  xs
}

function repeated(own r: Runs, own s: In, data: [u8], symbol: i32): (Runs, In) {
  let extra = symbol - 14;
  let value = if symbol == 16 { r.last } else { 0 };
  let old = if value == r.value { r.run } else { 0 };
  let e = bits(s, data, extra);
  let run = (if old > 0 { old - 2 << extra } else { 0 }) + e.v + 3;
  let more = run - old;
  if r.at + more > r.lens.len() {
    return (Runs { ...r, at: r.lens.len() }, spoiled(e));
  }
  let space = if value > 0 { r.space - (more << 15 - value) } else { r.space };
  (Runs { ...r, lens: filled(r.lens, r.at, more, value), at: r.at + more, run: run, value: value, space: space }, e)
}

function run_lengths(own s: In, data: [u8], c: Codes, size: i32): (i32[], In) {
  let r = Runs { lens: __alloc_i32(size), at: 0, last: 8, run: 0, value: 0, space: 32768 };
  let cur = s;
  while r.at < size && r.space > 0 && !failed(cur) {
    cur = prefix_symbol(refill(cur, data), c, 0);
    let v = cur.v;
    if v < 16 {
      r = Runs { ...r, lens: r.lens.with(r.at, v), at: r.at + 1, run: 0, last: if v > 0 { v } else { r.last }, space: if v > 0 { r.space - (32768 >> v) } else { r.space } };
      continue;
    }
    let (next, e) = repeated(r, cur, data, v);
    r = next;
    cur = e;
  }
  let whole = r.space == 0;
  (r.lens, if whole { cur } else { spoiled(cur) })
}

function read_prefix(own c: Codes, own s: In, data: [u8], size: i32): (Codes, In) {
  if size == 1 {
    return (add_prefix(c, [1]), s);
  }
  let r = bits(s, data, 2);
  let kind = r.v;
  let (lens, e) = if kind == 1 {
    simple_lengths(r, data, size)
  } else {
    let (code, l) = length_code(r, data, kind);
    if l.bad { ([1], l) } else { run_lengths(l, data, code, size) }
  };
  (add_prefix(c, if e.bad { [1] } else { lens }), e)
}
```

### `numbers`

`read` gives the next number of a cluster. When LZ77 is on, the numbers go into a window of 1048576 numbers, and a copy takes them from there.

A distance number below 120 is a place near the current one in an image of `wide` columns. `near` gives the place as `16 * (column + 8) + row`.

```fern
<<numbers>>=
const WINDOW: i32 = 1048576;

@inline
function ans_symbol(own s: In, c: Codes, cluster: i32): In {
  let part = s.state as i32 & PARTS - 1;
  let each = 12 - c.alpha;
  let i = part >> each;
  let pos = part & (1 << each) - 1;
  let e = c.table[(cluster << c.alpha) + i];
  let far = pos >= (e & 255i64) as i32;
  let count = e >> 16i64 & 65535i64 ^ (if far { e >> 48i64 & 65535i64 } else { 0i64 });
  let offset = if far { (e >> 32i64 & 65535i64) + pos as i64 } else { pos as i64 };
  let v = if far { (e >> 8i64) as i32 & 255 } else { i };
  let state = count * (s.state >> 12i64) + offset;
  if state < 65536i64 {
    return In { ...s, v: v, state: state << 16i64 | (s.word & 65535u64) as i64, word: s.word >> 16u64, n: s.n - 16 };
  }
  In { ...s, v: v, state: state }
}

@inline
function symbol(own s: In, c: Codes, cluster: i32): In {
  if c.prefix { prefix_symbol(s, c, cluster) } else { ans_symbol(s, c, cluster) }
}

// The number of a token of `split` or more.
function wide_number(own s: In, config: i32, token: i32): In {
  let split = config & 255;
  let high = config >> 8 & 255;
  let low = config >> 16;
  let n = split - high - low + (token - (1 << split) >> high + low) & 31;
  let top = 1 << high | token >> low & (1 << high) - 1;
  let mid = s.word & (1u64 << n as u64) - 1u64;
  let v = ((top as u64 << n as u64 | mid) << low as u64) as i32 | token & (1 << low) - 1;
  In { ...s, v: v, word: s.word >> n as u64, n: s.n - n }
}

@inline
function number(own s: In, config: i32): In {
  if s.v < 1 << (config & 255) {
    return s;
  }
  let token = s.v;
  wide_number(s, config, token)
}

// Starts a stream of numbers. `wide` is the width of an image, or 0.
pub function start(own s: In, data: [u8], c: Codes, wide: i32): In {
  let r = In { ...s, copies: 0, from: 0, window: [], seen: 0, wide: wide };
  if c.prefix {
    return In { ...r, state: FINAL_STATE };
  }
  let e = bits(r, data, 32);
  In { ...e, state: (e.v as u32) as i64 }
}

// The state at the end of a stream shows that its data is correct.
pub function finished(own s: In): In {
  if s.state != FINAL_STATE { spoiled(s) } else { s }
}

function near(k: i32): i32 {
  let list: i32[] = [
    129, 144, 145, 113, 130, 160, 146, 114, 161, 97, 162, 98, 131, 176, 147, 115, 177, 81, 163, 99,
    178, 82, 132, 192, 148, 116, 193, 65, 179, 83, 164, 100, 194, 66, 133, 180, 84, 195, 67, 208,
    149, 117, 209, 49, 165, 101, 210, 50, 196, 68, 181, 85, 211, 51, 134, 224, 150, 118, 225, 33,
    166, 102, 226, 34, 197, 69, 212, 52, 182, 86, 227, 35, 135, 240, 151, 119, 213, 53, 241, 17,
    198, 70, 228, 36, 167, 103, 242, 18, 183, 87, 243, 19, 214, 54, 229, 37, 256, 199, 71, 244,
    20, 257, 258, 230, 38, 259, 215, 55, 245, 21, 260, 231, 39, 246, 22, 261, 247, 23, 262, 263,
  ];
  list[k]
}

// The distance of a copy. The number of a far place is its distance plus 119.
function distance(v: i32, wide: i32): i32 {
  if v < 0 {
    return WINDOW;
  }
  if wide == 0 {
    return v.min(WINDOW - 1) + 1;
  }
  if v >= 120 {
    return v - 119;
  }
  let p = near(v);
  ((p >> 4) - 8 + wide * (p & 15)).max(1)
}

@inline
function kept(own s: In): In {
  let v = s.v;
  let seen = s.seen;
  In { ...s, seen: seen + 1, window: if seen < WINDOW { s.window.append(v) } else { s.window.with(seen & WINDOW - 1, v) } }
}

function copied(own s: In): In {
  let at = s.from & WINDOW - 1;
  let v = if at < s.window.len() { s.window[at] } else { 0 };
  kept(In { ...s, v: v, from: s.from + 1, copies: s.copies - 1 })
}

// Starts a copy. `s.v` is the token of the length.
function copy(own s: In, data: [u8], c: Codes): In {
  let token = s.v - c.lz_min;
  let l = number(In { ...s, v: token }, c.lz_config);
  let copies = l.v + c.lz_len;
  let d = number(symbol(refill(l, data), c, c.lz_cluster), c.config[c.lz_cluster]);
  let back = distance(d.v, d.wide).min(d.seen).min(WINDOW);
  let r = In { ...d, copies: copies, from: d.seen - back };
  if copies < 1 {
    return spoiled(In { ...r, copies: 0, v: 0 });
  }
  copied(r)
}

function read_with_copies(own s: In, data: [u8], c: Codes, cluster: i32): In {
  if s.copies > 0 {
    return copied(s);
  }
  let r = symbol(refill(s, data), c, cluster);
  if r.v >= c.lz_min {
    return copy(r, data, c);
  }
  kept(number(r, c.config[cluster]))
}

@inline
pub function read(own s: In, data: [u8], c: Codes, cluster: i32): In {
  if c.lz {
    return read_with_copies(s, data, c, cluster);
  }
  number(symbol(refill(s, data), c, cluster), c.config[cluster])
}

// The next number of a context.
pub function read_in(own s: In, data: [u8], c: Codes, context: i32): In {
  let cluster = c.map[context];
  read(s, data, c, cluster)
}

// The value of each number of the cluster when they are all equal and take
// no bits.
pub function constant(s: In, c: Codes, cluster: i32): Option[i32] {
  if c.prefix || c.lz {
    return None;
  }
  let e = c.table[cluster << c.alpha];
  let v = (e >> 8i64) as i32 & 255;
  if e >> 48i64 != 4096i64 || (e & 16777215i64) != v as i64 << 8i64 || v >= 1 << (c.config[cluster] & 255) {
    return None;
  }
  Some(v)
}
```

### `contexts`

The map from contexts to clusters is a list of small numbers, or a stream of numbers with codes of its own. Move-to-front coding can come after the stream.

```fern
<<contexts>>=
function moved_to_front(own map: i32[]): i32[] {
  let list = __alloc_i32(256);
  for i in 0..256 {
    list = list.with(i, i);
  }
  for i in 0..map.len() {
    let k = map[i];
    let v = list[k];
    map = map.with(i, v);
    let j = k;
    while j > 0 {
      list = list.with(j, list[j - 1]);
      j -= 1;
    }
    list = list.with(0, v);
  }
  map
}

// The count of the clusters, or 0 when a cluster has no context.
pub function cluster_count(map: [i32]): i32 {
  let seen = __alloc_i32(256);
  let most = 0;
  for k in map {
    seen = seen.with(k, 1);
    most = most.max(k);
  }
  for i in 0..most {
    if seen[i] == 0 {
      return 0;
    }
  }
  most + 1
}

function coded_map(own s: In, data: [u8], n: i32): (i32[], In) {
  let m = bits(s, data, 1);
  let moved = m.v == 1;
  let (c, r) = codes(m, data, 1, n > 2);
  if r.bad {
    return ([], r);
  }
  let cur = start(r, data, c, 0);
  let map = __alloc_i32(n);
  for i in 0..n {
    cur = read(cur, data, c, 0);
    if cur.v < 0 || cur.v > 255 || failed(cur) {
      return (map, spoiled(cur));
    }
    map = map.with(i, cur.v);
  }
  (if moved { moved_to_front(map) } else { map }, finished(cur))
}

// Reads the cluster of each of `n` contexts.
pub function read_map(own s: In, data: [u8], n: i32): (i32[], In) {
  let r = bits(s, data, 1);
  if r.v == 0 {
    return coded_map(r, data, n);
  }
  let w = bits(r, data, 2);
  let wide = w.v;
  let cur = w;
  let map = __alloc_i32(n);
  for i in 0..n {
    cur = bits(cur, data, wide);
    map = map.with(i, cur.v);
  }
  (map, cur)
}

// The same codes with `n` more contexts, for damaged data that goes past the
// last one.
pub function wider(own c: Codes, n: i32): Codes {
  let map = c.map;
  c = Codes { ...c, map: [] };
  for _ in 0..n {
    map = map.append(0);
  }
  Codes { ...c, map: map }
}

struct Copies { on: bool, min: i32, len: i32, config: i32 }

function read_copies(own s: In, data: [u8]): (Copies, In) {
  let r = bits(s, data, 1);
  if r.v == 0 {
    return (Copies { on: false, min: 1 << 20, len: 0, config: 0 }, r);
  }
  let m = choice(r, data, [224, 512, 4096, 8], [0, 0, 0, 15]);
  let min = m.v;
  let l = choice(m, data, [3, 4, 5, 9], [0, 0, 2, 8]);
  let len = l.v;
  let c = read_config(l, data, 8);
  (Copies { on: true, min: min, len: len, config: c.v }, c)
}

// Reads the form and the code of each cluster.
function read_clusters(own c: Codes, own s: In, data: [u8]): (Codes, In) {
  let p = bits(s, data, 1);
  let prefix = p.v == 1;
  let cur = if prefix { p } else { bits(p, data, 2) };
  let alpha = if prefix { 15 } else { cur.v + 5 };
  let config: i32[] = [];
  for _ in 0..c.clusters {
    cur = read_config(cur, data, alpha);
    config = config.append(cur.v);
  }
  c = Codes { ...c, prefix: prefix, alpha: alpha, config: config };
  if prefix { prefix_codes(c, cur, data) } else { distributions(c, cur, data) }
}

// The codes for numbers with `contexts` contexts. LZ77 can be on only when
// `copies` is true.
pub function codes(own s: In, data: [u8], contexts: i32, copies: bool): (Codes, In) {
  let (lz, r) = read_copies(s, data);
  if lz.on && !copies {
    return (no_codes(), spoiled(r));
  }
  let n = if lz.on { contexts + 1 } else { contexts };
  let (map, m) = if n > 1 { read_map(r, data, n) } else { ([0], r) };
  let clusters = cluster_count(map);
  if m.bad || clusters == 0 {
    return (no_codes(), spoiled(m));
  }
  let last = map[n - 1];
  read_clusters(Codes { ...no_codes(), map: map, clusters: clusters, lz: lz.on, lz_min: lz.min, lz_len: lz.len, lz_config: lz.config, lz_cluster: last }, m, data)
}

function prefix_codes(own c: Codes, own s: In, data: [u8]): (Codes, In) {
  let cur = s;
  let sizes: i32[] = [];
  for _ in 0..c.clusters {
    cur = short_number(cur, data, 4);
    sizes = sizes.append(cur.v + 1);
  }
  let out = c;
  for n in sizes {
    if n > 32768 || failed(cur) {
      return (no_codes(), spoiled(cur));
    }
    let (next, r) = read_prefix(out, cur, data, n);
    out = next;
    cur = r;
  }
  (out, cur)
}

function distributions(own c: Codes, own s: In, data: [u8]): (Codes, In) {
  let cur = s;
  let table: i64[] = [];
  for _ in 0..c.clusters {
    let (counts, r) = read_distribution(cur, data);
    cur = r;
    if counts.len() > 1 << c.alpha || failed(cur) {
      return (no_codes(), spoiled(cur));
    }
    table = add_rows(table, counts, c.alpha);
  }
  (Codes { ...c, table: table }, cur)
}
```

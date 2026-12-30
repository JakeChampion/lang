# Array operations and statistics

This module provides array methods.

## Model

Receiver methods extend arrays with statistics, transforms, and set operations. Specialized integer, float, and string methods retain their element types.

## Contracts

Operations that require an element use options for empty input. Integer averages retain integer arithmetic. Collection results must replace the caller value when an update is required.

`union`, `intersection`, `difference` and `distinct` need `cmp.Eq` and `cmp.Hash` on the element type.
Each one takes time that is linear in the lengths of its inputs, and keeps the first of each group of equal elements.

`chunks` and `chunks_exact` return no chunks when the size is zero or negative.
This differs from `string.chunks`, which returns one chunk for a nonempty string at those sizes.

`rotate_left` and `rotate_right` accept every i32 count and reduce it modulo the array length.
Negative counts reverse the direction. An empty array remains empty.

`xs.bounded(max_bytes)` takes ownership of an array. It returns an empty array for an empty input. For nonempty input the native and WASI compilers can reuse a backing allocation that fits the byte budget plus eight padding bytes. A negative budget counts as zero. Oversized storage is replaced with a clone of the live elements. The clone uses the usual allocation size for its element type and length. Other aliases keep their values throughout.

## Executable example

```fern test name=std-array-example
import "std/array";
import "std/option";

function main(): i32 {
  let values: i32[] = [2, 4, 6];
  if (values.avg().unwrap_or(0) != 4) { return 1; }
  let empty: i32[] = [];
  if (empty.avg().is_some()) { return 2; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub function (xs: (T: ops.Gcd + ops.Zero)[]) gcd_all(): T>>

<<4 pub function (arr: string[]) join(sep: string): string>>

<<5 pub function (arr: string[]) all_starts_with(prefix: string): bool>>

<<6 pub function (arr: f64[]) stddev(): Option[f64]>>

<<7 pub function (xs: T[]) first(): Option[T]>>

<<8 pub function (xs: T[]) min_by_key[K: cmp.Ord](key: (T)>>

<<9 pub function (xs: T[]) rposition(pred: (T)>>

<<10 pub function (xs: T[]) drop_last(n: i32): T[]>>

<<11 pub function (xs: T[]) scan[A](init: A, f: (A, T)>>

<<12 pub function (a: (T: cmp.Eq + cmp.Hash)[]) difference(b: T[]): T[]>>

<<13 pub function (xs: (T: cmp.Ord)[]) is_sorted(): bool>>

<<14 pub function (xs: (T: cmp.Eq + cmp.Hash)[]) distinct(): T[]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module provides array methods.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/cmp";
import "std/i32";
import "std/string";
import "core/ops";
```

### `3 pub function (xs: (T: ops.Gcd + ops.Zero)[]) gcd_all(): T`

```fern
<<3 pub function (xs: (T: ops.Gcd + ops.Zero)[]) gcd_all(): T>>=
pub function (xs: (T: ops.Gcd + ops.Zero)[]) gcd_all(): T {
  let g = T.zero();
  for x in xs {
    g = g.gcd(x);
  }
  return g;
}

pub function (xs: (T: ops.Gcd + ops.One)[]) lcm_all(): T {
  let l = T.one();
  for x in xs {
    l = l.lcm(x);
  }
  return l;
}

pub function (arr: i32[]) abs_each(): i32[] {
  let n = arr.len();
  let out: i32[] = [];
  let i = 0;
  while i < n {
    out = out.append(arr[i].abs());
    i += 1;
  }
  return out;
}

pub function (arr: i32[]) min_max(): Option[(i32, i32)] {
  let n = arr.len();
  if n == 0 {
    return None;
  }
  let lo = arr[0];
  let hi = arr[0];
  let i = 1;
  while i < n {
    if arr[i] < lo {
      lo = arr[i];
    }
    if arr[i] > hi {
      hi = arr[i];
    }
    i += 1;
  }
  return Some((lo, hi));
}

pub function (arr: i32[]) every_positive(): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if arr[i] <= 0 {
      return false;
    }
    i += 1;
  }
  return true;
}

pub function (arr: i32[]) sum_squared(): i32 {
  let n = arr.len();
  let s = 0;
  let i = 0;
  while i < n {
    s = s + arr[i] * arr[i];
    i += 1;
  }
  return s;
}

pub function (arr: i32[]) mode(): Option[i32] {
  let n = arr.len();
  if n == 0 {
    return None;
  }
  let best = arr[0];
  let best_count = 1;
  let i = 0;
  while i < n {
    let c = arr.count(arr[i]);
    if c > best_count {
      best = arr[i];
      best_count = c;
    }
    i += 1;
  }
  return Some(best);
}
```

### `4 pub function (arr: string[]) join(sep: string): string`

```fern
<<4 pub function (arr: string[]) join(sep: string): string>>=
// The result byte length must fit i32.
pub function (arr: string[]) join(sep: string): string {
  let n = arr.len();
  if n == 0 {
    return "";
  }
  if n == 1 {
    return arr[0];
  }
  let total = 0 as i64;
  let i = 0;
  while i < n {
    total += arr[i].len() as i64;
    i += 1;
  }
  total = total + sep.len() as i64 * ((n - 1) as i64);
  let b = buf_new(__alloc_len(total));
  i = 0;
  while i < n {
    if i > 0 {
      buf_push(b, sep);
    }
    buf_push(b, arr[i]);
    i += 1;
  }
  let out = buf_take(b);
  buf_free(b);
  return out;
}

pub function (arr: string[]) filter_non_empty(): string[] {
  let n = arr.len();
  let out: string[] = [];
  let i = 0;
  while i < n {
    if arr[i].len() > 0 {
      out = out.append(arr[i]);
    }
    i += 1;
  }
  return out;
}

pub function (arr: string[]) count_non_empty(): i32 {
  let n = arr.len();
  let c = 0;
  let i = 0;
  while i < n {
    if arr[i].len() > 0 {
      c += 1;
    }
    i += 1;
  }
  return c;
}

pub function (arr: string[]) distinct_count(): i32 {
  return arr.distinct().len();
}

pub function (arr: string[]) max_by_len(): Option[string] {
  let n = arr.len();
  if n == 0 {
    return None;
  }
  let best = arr[0];
  let i = 1;
  while i < n {
    if arr[i].len() > best.len() {
      best = arr[i];
    }
    i += 1;
  }
  return Some(best);
}

pub function (arr: string[]) min_by_len(): Option[string] {
  let n = arr.len();
  if n == 0 {
    return None;
  }
  let best = arr[0];
  let i = 1;
  while i < n {
    if arr[i].len() < best.len() {
      best = arr[i];
    }
    i += 1;
  }
  return Some(best);
}

pub function (arr: string[]) sum_lens(): i32 {
  let n = arr.len();
  let s = 0;
  let i = 0;
  while i < n {
    s += arr[i].len();
    i += 1;
  }
  return s;
}

pub function (arr: string[]) all_non_empty(): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if arr[i].len() == 0 {
      return false;
    }
    i += 1;
  }
  return true;
}

pub function (arr: string[]) any_contains(needle: string): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if arr[i].contains(needle) {
      return true;
    }
    i += 1;
  }
  return false;
}
```

### `5 pub function (arr: string[]) all_starts_with(prefix: string): bool`

```fern
<<5 pub function (arr: string[]) all_starts_with(prefix: string): bool>>=
pub function (arr: string[]) all_starts_with(prefix: string): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if !arr[i].starts_with(prefix) {
      return false;
    }
    i += 1;
  }
  return true;
}

pub function (arr: string[]) all_ends_with(suffix: string): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if !arr[i].ends_with(suffix) {
      return false;
    }
    i += 1;
  }
  return true;
}

// The result byte length must fit i32.
pub function (arr: string[]) join_with_last(sep: string, last_sep: string): string {
  let n = arr.len();
  if n == 0 {
    return "";
  }
  if n == 1 {
    return arr[0];
  }
  let total = 0 as i64;
  let i = 0;
  while i < n {
    total += arr[i].len() as i64;
    i += 1;
  }
  total = total + sep.len() as i64 * ((n - 2) as i64) + last_sep.len() as i64;
  let size = __alloc_len(total);
  if n == 2 {
    return arr[0] + last_sep + arr[1];
  }
  let buf = __alloc_u8(size);
  let pos = 0;
  i = 0;
  while i < n {
    if i > 0 {
      let sp = sep;
      if i == n - 1 {
        sp = last_sep;
      }
      let spl = sp.len();
      let j = 0;
      while j < spl {
        buf = buf.with(pos, sp[j] as u8);
        pos += 1;
        j += 1;
      }
    }
    let e = arr[i];
    let el = e.len();
    let k = 0;
    while k < el {
      buf = buf.with(pos, e[k] as u8);
      pos += 1;
      k += 1;
    }
    i += 1;
  }
  unsafe {
    return string_from_bytes_unchecked(buf);
  }
}

pub function (arr: i32[]) sum_abs(): i32 {
  let n = arr.len();
  let s = 0;
  let i = 0;
  while i < n {
    s += arr[i].abs();
    i += 1;
  }
  return s;
}

pub function (arr: i32[]) all_zero(): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if arr[i] != 0 {
      return false;
    }
    i += 1;
  }
  return true;
}

pub function (arr: string[]) all_eq_str(target: string): bool {
  let n = arr.len();
  let i = 0;
  while i < n {
    if arr[i] != target {
      return false;
    }
    i += 1;
  }
  return true;
}
```

### `6 pub function (arr: f64[]) stddev(): Option[f64]`

```fern
<<6 pub function (arr: f64[]) stddev(): Option[f64]>>=
pub function (arr: f64[]) stddev(): Option[f64] {
  match arr.variance() {
    Some(v) => {
      return Some(__sqrt_f64(v));
    },
    None => {
      return None;
    }
  }
}

pub function (arr: f64[]) norm(): f64 {
  let n = arr.len();
  let s: f64 = 0.0;
  let i = 0;
  while i < n {
    s = s + arr[i] * arr[i];
    i += 1;
  }
  return __sqrt_f64(s);
}

pub function (a: f64[]) distance(b: f64[]): f64 {
  let n = a.len();
  let m = b.len();
  if m < n {
    n = m;
  }
  let s: f64 = 0.0;
  let i = 0;
  while i < n {
    let d = a[i] - b[i];
    s = s + d * d;
    i += 1;
  }
  return __sqrt_f64(s);
}

pub function (arr: f64[]) normalize(): f64[] {
  let mag = arr.norm();
  if mag == 0.0 {
    return arr;
  }
  let out: f64[] = [];
  let n = arr.len();
  let i = 0;
  while i < n {
    out = out.append(arr[i] / mag);
    i += 1;
  }
  return out;
}

pub function (arr: f64[]) scale(k: f64): f64[] {
  return __scale_f64(arr, k);
}

pub function (a: f64[]) outer_mul(b: f64[]): f64[] {
  return __outer_mul_f64(a, b);
}

pub function (a: f64[]) inner_mul_add(b: f64[], rows: i32, extent: i32, columns: i32, init: f64): f64[] {
  return __inner_mul_add_f64(a, b, rows, extent, columns, init);
}

pub function (xs: T[]) is_empty(): bool {
  return xs.len() == 0;
}
```

### `7 pub function (xs: T[]) first(): Option[T]`

```fern
<<7 pub function (xs: T[]) first(): Option[T]>>=
// The first element, or None when the array is empty.
pub function (xs: T[]) first(): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  return Some(xs[0]);
}

pub function (xs: T[]) last(): Option[T] {
  let n = xs.len();
  if n == 0 {
    return None;
  }
  return Some(xs[n - 1]);
}

pub function (xs: T[]) get(i: i32): Option[T] {
  if i < 0 || i >= xs.len() {
    return None;
  }
  return Some(xs[i]);
}

pub function (xs: T[]) map[U](f: (T) => U): U[] {
  let out: U[] = [];
  for x in xs {
    out = out.append(f(x));
  }
  return out;
}

pub function (xs: T[]) filter(keep: (T) => bool): T[] {
  let out: T[] = [];
  for x in xs {
    if keep(x) {
      out = out.append(x);
    }
  }
  return out;
}

pub function (xs: T[]) fold[A](init: A, f: (A, T) => A): A {
  let acc = init;
  for x in xs {
    acc = f(acc, x);
  }
  return acc;
}

pub function (xs: T[]) any(pred: (T) => bool): bool {
  for x in xs {
    if pred(x) {
      return true;
    }
  }
  return false;
}

pub function (xs: T[]) all(pred: (T) => bool): bool {
  for x in xs {
    if !pred(x) {
      return false;
    }
  }
  return true;
}

pub function (xs: T[]) none(pred: (T) => bool): bool {
  for x in xs {
    if pred(x) {
      return false;
    }
  }
  return true;
}

pub function (xs: T[]) find(pred: (T) => bool): Option[T] {
  for x in xs {
    if pred(x) {
      return Some(x);
    }
  }
  return None;
}

pub function (xs: T[]) find_last(pred: (T) => bool): Option[T] {
  let i = xs.len() - 1;
  while i >= 0 {
    if pred(xs[i]) {
      return Some(xs[i]);
    }
    i -= 1;
  }
  return None;
}

pub function (xs: T[]) find_map[U](f: (T) => Option[U]): Option[U] {
  for x in xs {
    match f(x) {
      Some(v) => {
        return Some(v);
      },
      None => {}
    }
  }
  return None;
}

pub function (xs: T[]) max_by_key[K: cmp.Ord](key: (T) => K): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let best = xs[0];
  let best_k = key(best);
  let i = 1;
  while i < xs.len() {
    let k = key(xs[i]);
    if k.cmp(best_k) > 0 {
      best = xs[i];
      best_k = k;
    }
    i += 1;
  }
  return Some(best);
}
```

### `8 pub function (xs: T[]) min_by_key[K: cmp.Ord](key: (T)`

```fern
<<8 pub function (xs: T[]) min_by_key[K: cmp.Ord](key: (T)>>=
pub function (xs: T[]) min_by_key[K: cmp.Ord](key: (T) => K): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let best = xs[0];
  let best_k = key(best);
  let i = 1;
  while i < xs.len() {
    let k = key(xs[i]);
    if k.cmp(best_k) < 0 {
      best = xs[i];
      best_k = k;
    }
    i += 1;
  }
  return Some(best);
}

pub function (xs: (T: cmp.Ord)[]) max_index(): Option[i32] {
  if xs.len() == 0 {
    return None;
  }
  let best = 0;
  let i = 1;
  while i < xs.len() {
    if xs[i].cmp(xs[best]) > 0 {
      best = i;
    }
    i += 1;
  }
  return Some(best);
}

pub function (xs: (T: cmp.Ord)[]) min_index(): Option[i32] {
  if xs.len() == 0 {
    return None;
  }
  let best = 0;
  let i = 1;
  while i < xs.len() {
    if xs[i].cmp(xs[best]) < 0 {
      best = i;
    }
    i += 1;
  }
  return Some(best);
}

pub function (xs: (T: cmp.Ord)[]) running_max(): T[] {
  let out: T[] = [];
  if xs.len() == 0 {
    return out;
  }
  let best = xs[0];
  let i = 0;
  while i < xs.len() {
    if xs[i].cmp(best) > 0 {
      best = xs[i];
    }
    out = out.append(best);
    i += 1;
  }
  return out;
}

pub function (xs: (T: cmp.Ord)[]) running_min(): T[] {
  let out: T[] = [];
  if xs.len() == 0 {
    return out;
  }
  let best = xs[0];
  let i = 0;
  while i < xs.len() {
    if xs[i].cmp(best) < 0 {
      best = xs[i];
    }
    out = out.append(best);
    i += 1;
  }
  return out;
}

pub function (xs: T[]) max_by(cmp: (T, T) => i32): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let best = xs[0];
  let i = 1;
  while i < xs.len() {
    if cmp(xs[i], best) > 0 {
      best = xs[i];
    }
    i += 1;
  }
  return Some(best);
}

pub function (xs: T[]) min_by(cmp: (T, T) => i32): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let best = xs[0];
  let i = 1;
  while i < xs.len() {
    if cmp(xs[i], best) < 0 {
      best = xs[i];
    }
    i += 1;
  }
  return Some(best);
}

pub function (xs: T[]) position(pred: (T) => bool): Option[i32] {
  let i = 0;
  while i < xs.len() {
    if pred(xs[i]) {
      return Some(i);
    }
    i += 1;
  }
  return None;
}

pub function (xs: T[]) find_indices(pred: (T) => bool): i32[] {
  let out: i32[] = [];
  let i = 0;
  while i < xs.len() {
    if pred(xs[i]) {
      out = out.append(i);
    }
    i += 1;
  }
  return out;
}
```

### `9 pub function (xs: T[]) rposition(pred: (T)`

```fern
<<9 pub function (xs: T[]) rposition(pred: (T)>>=
pub function (xs: T[]) rposition(pred: (T) => bool): Option[i32] {
  let i = xs.len() - 1;
  while i >= 0 {
    if pred(xs[i]) {
      return Some(i);
    }
    i -= 1;
  }
  return None;
}

pub function (xs: T[]) count_where(pred: (T) => bool): i32 {
  let c = 0;
  let i = 0;
  while i < xs.len() {
    if pred(xs[i]) {
      c += 1;
    }
    i += 1;
  }
  return c;
}

pub function (xs: T[]) sum_by(key: (T) => i32): i32 {
  let total = 0;
  let i = 0;
  while i < xs.len() {
    total += key(xs[i]);
    i += 1;
  }
  return total;
}

pub function (xs: T[]) take_while(pred: (T) => bool): T[] {
  let out: T[] = [];
  let i = 0;
  while i < xs.len() && pred(xs[i]) {
    out = out.append(xs[i]);
    i += 1;
  }
  return out;
}

pub function (xs: T[]) drop_while(pred: (T) => bool): T[] {
  let i = 0;
  while i < xs.len() && pred(xs[i]) {
    i += 1;
  }
  let out: T[] = [];
  while i < xs.len() {
    out = out.append(xs[i]);
    i += 1;
  }
  return out;
}

pub function (xs: T[]) enumerate(): (i32, T)[] {
  let out: (i32, T)[] = [];
  let i = 0;
  for x in xs {
    out = out.append((i, x));
    i += 1;
  }
  return out;
}

pub function (xs: T[]) reverse(): T[] {
  let out: T[] = [];
  let i = xs.len() - 1;
  while i >= 0 {
    out = out.append(xs[i]);
    i -= 1;
  }
  return out;
}

pub function (xs: T[]) rotate_left(n: i32): T[] {
  let len = xs.len();
  let out: T[] = [];
  if len == 0 {
    return out;
  }
  let sh = (n % len + len) % len;
  let i = 0;
  while i < len {
    out = out.append(xs[(i + sh) % len]);
    i += 1;
  }
  return out;
}

pub function (xs: T[]) rotate_right(n: i32): T[] {
  let len = xs.len();
  if len == 0 {
    return [];
  }
  let shift = n % len;
  return xs.rotate_left(-shift);
}

// `xs` with the element at `from` moved to the index `to`. The elements
// between the two keep their order. An index outside `xs` gives `xs`.
pub function (xs: T[]) moved(from: i32, to: i32): T[] {
  let n = xs.len();
  if from < 0 || from >= n || to < 0 || to >= n {
    return xs;
  }
  let rest = xs.slice(0, from).concat(xs.slice(from + 1, n));
  return rest.slice(0, to).append(xs[from]).concat(rest.slice(to, n - 1));
}

pub function (xs: T[]) take(n: i32): T[] {
  return xs.truncate(n);
}

// A copy of `xs` in a new buffer. A later change to either array does not
// change the other, so an append to `xs` after a clone can stay in place.
pub function (xs: T[]) clone(): T[] {
  let out: T[] = [];
  return out.concat(xs);
}

// Older compilers compact every handoff.
function storage_bytes[T](xs: T[]): i32 {
  return -1;
}

// Reuse the array when its payload allocation fits the byte budget plus up to
// eight bytes of padding. Keep the handoff out of line so the caller can
// transfer its array without an extra allocation for the inlined branches.
@noinline
pub function (own xs: T[]) bounded(max_bytes: i32): T[] {
  if xs.len() == 0 {
    return [];
  }
  let size = storage_bytes(xs);
  if size >= 0 && size - 8 <= max_bytes.max(0) {
    return xs;
  }
  return xs.clone();
}

pub function (xs: T[]) drop(n: i32): T[] {
  let out: T[] = [];
  let i = n;
  if i < 0 {
    i = 0;
  }
  while i < xs.len() {
    out = out.append(xs[i]);
    i += 1;
  }
  return out;
}

// Takes the array and replacement, so each returned resource has one owner.
pub function (own xs: T[]) swap_at(i: i32, own v: T): (T, T[]) {
  return (xs[i], xs.with(i, v));
}

pub function (xs: T[]) take_last(n: i32): T[] {
  if n <= 0 {
    return [];
  }
  let start = xs.len() - n;
  if start < 0 {
    start = 0;
  }
  return xs.slice(start, xs.len());
}
```

### `10 pub function (xs: T[]) drop_last(n: i32): T[]`

```fern
<<10 pub function (xs: T[]) drop_last(n: i32): T[]>>=
pub function (xs: T[]) drop_last(n: i32): T[] {
  if n <= 0 {
    return xs.truncate(xs.len());
  }
  return xs.truncate(xs.len() - n);
}

pub function (xs: T[]) slice(start: i32, end: i32): T[] {
  let lo = start;
  let hi = end;
  if lo < 0 {
    lo = 0;
  }
  if hi > xs.len() {
    hi = xs.len();
  }
  let out: T[] = [];
  let i = lo;
  while i < hi {
    out = out.append(xs[i]);
    i += 1;
  }
  return out;
}

// Return no chunks when size is zero or negative, including for a nonempty array.
pub function (xs: T[]) chunks(size: i32): T[][] {
  let out: T[][] = [];
  if size <= 0 {
    return out;
  }
  let n = xs.len();
  let i = 0;
  while i < n {
    let hi = i + size;
    if hi > n {
      hi = n;
    }
    out = out.append(xs.slice(i, hi));
    i += size;
  }
  return out;
}

pub function (xs: T[]) chunks_exact(size: i32): T[][] {
  let out: T[][] = [];
  if size <= 0 {
    return out;
  }
  let n = xs.len();
  let i = 0;
  while i + size <= n {
    out = out.append(xs.slice(i, i + size));
    i += size;
  }
  return out;
}

pub function (xs: T[]) windows(size: i32): T[][] {
  let out: T[][] = [];
  if size <= 0 {
    return out;
  }
  let n = xs.len();
  let i = 0;
  while i + size <= n {
    out = out.append(xs.slice(i, i + size));
    i += 1;
  }
  return out;
}

pub function (xs: T[]) concat(other: [T]): T[] {
  let out = xs;
  for y in other {
    out = out.append(y);
  }
  return out;
}

pub function (xs: T[]) zip[U](other: U[]): (T, U)[] {
  let out: (T, U)[] = [];
  let n = xs.len();
  if other.len() < n {
    n = other.len();
  }
  let i = 0;
  while i < n {
    out = out.append((xs[i], other[i]));
    i += 1;
  }
  return out;
}

pub function (xs: T[]) flat_map[U](f: (T) => U[]): U[] {
  let out: U[] = [];
  for x in xs {
    for y in f(x) {
      out = out.append(y);
    }
  }
  return out;
}

pub function (xss: T[][]) flatten(): T[] {
  let out: T[] = [];
  for xs in xss {
    for x in xs {
      out = out.append(x);
    }
  }
  return out;
}

pub function (xs: T[]) partition(pred: (T) => bool): (T[], T[]) {
  let kept: T[] = [];
  let rejected: T[] = [];
  for x in xs {
    if pred(x) {
      kept = kept.append(x);
    } else {
      rejected = rejected.append(x);
    }
  }
  return (kept, rejected);
}
```

### `11 pub function (xs: T[]) scan[A](init: A, f: (A, T)`

```fern
<<11 pub function (xs: T[]) scan[A](init: A, f: (A, T)>>=
pub function (xs: T[]) scan[A](init: A, f: (A, T) => A): A[] {
  let out: A[] = [];
  let acc: A = init;
  for x in xs {
    acc = f(acc, x);
    out = out.append(acc);
  }
  return out;
}

pub function (xs: T[]) intersperse(sep: T): T[] {
  let out: T[] = [];
  let i = 0;
  let n = xs.len();
  while i < n {
    if i > 0 {
      out = out.append(sep);
    }
    out = out.append(xs[i]);
    i += 1;
  }
  return out;
}

pub function (xs: T[]) step_by(n: i32): T[] {
  let out: T[] = [];
  if n <= 0 {
    return out;
  }
  let i = 0;
  while i < xs.len() {
    out = out.append(xs[i]);
    i += n;
  }
  return out;
}

pub function (xs: T[]) reduce(f: (T, T) => T): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let acc = xs[0];
  let i = 1;
  while i < xs.len() {
    acc = f(acc, xs[i]);
    i += 1;
  }
  return Some(acc);
}

pub function (xs: (T: cmp.Ord)[]) binary_search(target: T): Option[i32] {
  let lo = 0;
  let hi = xs.len();
  while lo < hi {
    let mid = lo + (hi - lo) / 2;
    let c = xs[mid].cmp(target);
    if c == 0 {
      return Some(mid);
    }
    if c < 0 {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  return None;
}

pub function (xs: (T: cmp.Eq)[]) all_equal(): bool {
  let n = xs.len();
  if n < 2 {
    return true;
  }
  let i = 1;
  while i < n {
    if !xs[i].eq(xs[0]) {
      return false;
    }
    i += 1;
  }
  return true;
}

pub function (xs: (T: cmp.Eq)[]) dedup(): T[] {
  let out: T[] = [];
  let i = 0;
  while i < xs.len() {
    if i == 0 || !xs[i].eq(xs[i - 1]) {
      out = out.append(xs[i]);
    }
    i += 1;
  }
  return out;
}

pub function (xs: (T: cmp.Eq)[]) count(target: T): i32 {
  let c = 0;
  for x in xs {
    if x.eq(target) {
      c += 1;
    }
  }
  return c;
}

// A table of positions into an array of elements. A slot holds a position
// plus one, and 0 marks an empty slot. At most half of the slots are in use.
function __seen_table(n: i32): i32[] {
  let size = 8;
  while size / 2 < n {
    size *= 2;
  }
  return __alloc_i32(size);
}

// The slot of x in table, or the empty slot that x goes into.
function __seen_slot[T: cmp.Eq + cmp.Hash](table: i32[], kept: T[], x: T): i32 {
  let mask = table.len() - 1;
  let i = x.hash() & mask;
  while table[i] != 0 && !kept[table[i] - 1].eq(x) {
    let next = i + 1;
    i = next & mask;
  }
  return i;
}

// The table of the elements of xs.
function __seen_all[T: cmp.Eq + cmp.Hash](xs: T[]): i32[] {
  let table = __seen_table(xs.len());
  for i in 0..xs.len() {
    let at = __seen_slot(table, xs, xs[i]);
    if table[at] == 0 {
      table = table.with(at, i + 1);
    }
  }
  return table;
}

// Each element of a that is in b when keep_common is true, or that is not in
// b when it is false. An element is in the result once, in the sequence of a.
function __seen_select[T: cmp.Eq + cmp.Hash](a: T[], b: T[], keep_common: bool): T[] {
  let in_b = __seen_all(b);
  let table = __seen_table(a.len());
  let out: T[] = [];
  for x in a {
    let common = in_b[__seen_slot(in_b, b, x)] != 0;
    if common == keep_common {
      let at = __seen_slot(table, out, x);
      if table[at] == 0 {
        out = out.append(x);
        table = table.with(at, out.len());
      }
    }
  }
  return out;
}

// Each element of a and then of b, once. The time is linear in the two lengths.
pub function (a: (T: cmp.Eq + cmp.Hash)[]) union(b: T[]): T[] {
  let table = __seen_table(a.len() + b.len());
  let out: T[] = [];
  for x in a {
    let at = __seen_slot(table, out, x);
    if table[at] == 0 {
      out = out.append(x);
      table = table.with(at, out.len());
    }
  }
  for y in b {
    let at = __seen_slot(table, out, y);
    if table[at] == 0 {
      out = out.append(y);
      table = table.with(at, out.len());
    }
  }
  return out;
}

// Each element of a that is also in b, once. The time is linear in the two lengths.
pub function (a: (T: cmp.Eq + cmp.Hash)[]) intersection(b: T[]): T[] {
  return __seen_select(a, b, true);
}
```

### `12 pub function (a: (T: cmp.Eq + cmp.Hash)[]) difference(b: T[]): T[]`

```fern
<<12 pub function (a: (T: cmp.Eq + cmp.Hash)[]) difference(b: T[]): T[]>>=
pub function (a: (T: cmp.Eq + cmp.Hash)[]) difference(b: T[]): T[] {
  return __seen_select(a, b, false);
}

pub function (xs: (T: cmp.Eq)[]) index_of_last(target: T): Option[i32] {
  let i = xs.len() - 1;
  while i >= 0 {
    if xs[i].eq(target) {
      return Some(i);
    }
    i -= 1;
  }
  return None;
}

pub function (xs: (T: cmp.Eq)[]) starts_with(prefix: T[]): bool {
  if prefix.len() > xs.len() {
    return false;
  }
  let i = 0;
  while i < prefix.len() {
    if !xs[i].eq(prefix[i]) {
      return false;
    }
    i += 1;
  }
  return true;
}

pub function (xs: (T: cmp.Eq)[]) ends_with(suffix: T[]): bool {
  let n = xs.len();
  let m = suffix.len();
  if m > n {
    return false;
  }
  let i = 0;
  while i < m {
    if !xs[n - m + i].eq(suffix[i]) {
      return false;
    }
    i += 1;
  }
  return true;
}
```

### `13 pub function (xs: (T: cmp.Ord)[]) is_sorted(): bool`

```fern
<<13 pub function (xs: (T: cmp.Ord)[]) is_sorted(): bool>>=
pub function (xs: (T: cmp.Ord)[]) is_sorted(): bool {
  return cmp.is_sorted(xs);
}

pub function (xs: (T: cmp.Eq)[]) index_of(target: T): Option[i32] {
  return cmp.index_of(xs, target);
}

pub function (xs: (T: cmp.Eq)[]) contains(target: T): bool {
  return cmp.contains(xs, target);
}

pub function (xs: (T: ops.Add)[]) sum_with(zero: T): T {
  let acc = zero;
  for x in xs {
    acc = acc.add(x);
  }
  return acc;
}

pub function (xs: (T: ops.Mul)[]) product_with(one: T): T {
  let acc = one;
  for x in xs {
    acc = acc.mul(x);
  }
  return acc;
}

pub function (xs: (T: ops.Add + ops.Zero)[]) sum(): T {
  let acc = T.zero();
  for x in xs {
    acc = acc.add(x);
  }
  return acc;
}

// The element count as a T, built from One so no integer conversion is needed.
function __count[T: ops.Add + ops.Zero + ops.One](xs: T[]): T {
  let n = T.zero();
  for x in xs {
    n = n.add(T.one());
  }
  return n;
}

// The mean, summed in T as sum is, so an integer sum wraps; None when empty.
pub function (xs: (T: ops.Add + ops.Div + ops.Zero + ops.One)[]) avg(): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  return Some(xs.sum().div(__count(xs)));
}

// The population variance; None when empty.
pub function (xs: (T: ops.Num + ops.Zero + ops.One)[]) variance(): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let n = __count(xs);
  let mean = xs.sum().div(n);
  let acc = T.zero();
  for x in xs {
    let d = x.sub(mean);
    acc = acc.add(d.mul(d));
  }
  return Some(acc.div(n));
}

// The middle element of the sorted array, or the mean of the two middle
// elements when the length is even; integers truncate.
pub function (xs: (T: cmp.Ord + ops.Add + ops.Div + ops.One)[]) median(): Option[T] {
  let n = xs.len();
  if n == 0 {
    return None;
  }
  let sorted = cmp.sort(xs);
  if n % 2 == 1 {
    return Some(sorted[n / 2]);
  }
  let two = T.one().add(T.one());
  return Some(sorted[n / 2 - 1].add(sorted[n / 2]).div(two));
}

// The dot product over the shorter of the two arrays.
pub function (xs: (T: ops.Add + ops.Mul + ops.Zero)[]) dot(other: T[]): T {
  let n = xs.len();
  if other.len() < n {
    n = other.len();
  }
  let acc = T.zero();
  let i = 0;
  while i < n {
    acc = acc.add(xs[i].mul(other[i]));
    i += 1;
  }
  return acc;
}

// Elementwise sum, as long as the shorter array.
pub function (xs: (T: ops.Add)[]) add(other: T[]): T[] {
  let n = xs.len();
  if other.len() < n {
    n = other.len();
  }
  let out: T[] = [];
  let i = 0;
  while i < n {
    out = out.append(xs[i].add(other[i]));
    i += 1;
  }
  return out;
}

pub function (xs: (T: ops.Mul + ops.One)[]) product(): T {
  let acc = T.one();
  for x in xs {
    acc = acc.mul(x);
  }
  return acc;
}

pub function (xs: (T: ops.Add + ops.Zero)[]) cumsum(): T[] {
  let out: T[] = [];
  let run = T.zero();
  for x in xs {
    run = run.add(x);
    out = out.append(run);
  }
  return out;
}

pub function (xs: (T: ops.Mul + ops.One)[]) cumproduct(): T[] {
  let out: T[] = [];
  let run = T.one();
  for x in xs {
    run = run.mul(x);
    out = out.append(run);
  }
  return out;
}

pub function (xs: (T: ops.Sub)[]) adjacent_diff(): T[] {
  let out: T[] = [];
  let i = 1;
  while i < xs.len() {
    out = out.append(xs[i].sub(xs[i - 1]));
    i += 1;
  }
  return out;
}

pub function (xs: (T: cmp.Ord)[]) max(): Option[T] {
  return cmp.max_of(xs);
}

pub function (xs: (T: cmp.Ord)[]) min(): Option[T] {
  return cmp.min_of(xs);
}

pub function (xs: (T: cmp.Ord + ops.Sub)[]) spread(): Option[T] {
  if xs.len() == 0 {
    return None;
  }
  let lo = xs[0];
  let hi = xs[0];
  for x in xs {
    if x.cmp(lo) < 0 {
      lo = x;
    }
    if x.cmp(hi) > 0 {
      hi = x;
    }
  }
  return Some(hi.sub(lo));
}
```

### `14 pub function (xs: (T: cmp.Eq + cmp.Hash)[]) distinct(): T[]`

```fern
<<14 pub function (xs: (T: cmp.Eq + cmp.Hash)[]) distinct(): T[]>>=
pub function (xs: (T: cmp.Eq + cmp.Hash)[]) distinct(): T[] {
  let none: T[] = [];
  return xs.union(none);
}
```

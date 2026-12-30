# The map runtime

This module implements generic maps.

## Model

This module implements the storage operations behind generic `Map` values. Table headers record the key and value representations.

## Contracts

Updates use copy-on-write when storage has more than one owner. Lookup helpers distinguish an absent key from a stored zero value.

## Executable example

```fern test name=core-map-example
import "core/map";

function main(): i32 {
  let ages: Map[string, i32] = map.from([("ada", 36), ("bo", 9)]);
  ages = ages.insert("cy", 0);
  if (ages.len() != 3 || ages.get_or("bo", -1) != 9) { return 1; }
  if (!ages.contains("cy") || ages.get_or("cy", -1) != 0) { return 2; }
  ages = ages.update("ada", 0, (n: i32): i32 => n + 1);
  let total = ages.fold(0, (sum: i32, name: string, age: i32): i32 => sum + age);
  if (total != 46) { return 3; }
  let adults = ages.filter((name: string, age: i32): bool => age >= 18);
  if (adults.len() != 1 || !adults.contains("ada")) { return 4; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<2 pub(package) function __map_pow2_ceil(n: i32): i32>>

<<3 function __map_hdr(buf: usize): i32>>

<<4 pub(package) function __map_hash(k: i32, keyKind: i32): i32>>

<<5 function __map_own_copied_cols(buf: usize): ()>>

<<6 pub(package) function __map_clone(m: usize): usize>>

<<7 function __map_hash_scalar(k: usize): i32>>

<<8 pub(package) function __map_lookup(m: usize, k: usize): i32>>

<<9 function __map_val_kind(buf: usize): i32>>

<<10 pub(package) function __map_get_impl(m: usize, k: usize): Option[usize]>>

<<11 pub(package) function __map_cell_f64_column(m: usize, kvOffset: i32): f64[]>>

<<12 pub(package) function __map_drop_values(m: usize): usize>>

<<13 function __map_free_table(m: usize): usize>>

<<14 pub(package) function __map_key_of(m: usize, k: usize): usize>>

<<15 function __map_lookup_keyed(m: usize, k: usize, hash_fn: (usize)>>

<<16 pub(package) function __map_has_keyed_impl(m: usize, k: usize, hash_fn: (usize)>>

<<17 function __map_grow_keyed(m: usize, hash_fn: (usize)>>

<<18 pub(package) function __map_set_keyed_impl(m: usize, k: usize, v: usize, hash_fn: (usize)>>

<<19 pub(package) function __map_delete_keyed_impl(m: usize, k: usize, hash_fn: (usize)>>

<<20 Map entry snapshots>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module implements generic maps.

import "core/cmp";
import "core/iter";
```

### `2 pub(package) function __map_pow2_ceil(n: i32): i32`

```fern
<<2 pub(package) function __map_pow2_ceil(n: i32): i32>>=
pub(package) function __map_pow2_ceil(n: i32): i32 {
  if (n <= 4) {
    return 4;
  }
  let p = 4;
  while (p < n) {
    if (p >= 1073741824) {
      return p;
    }
    p = p << 1;
  }
  return p;
}

pub(package) function __map_hdr_bytes(keyKind: i32): i32 {
  return 32;
}

// The number of empty slots that an insert can take before a rehash. A
// delete does not give its slot back, so the table always has empty slots,
// and one of them ends each probe.
function __map_room(buf: usize): i32 {
  unsafe {
    return __load_i32(buf + 24);
  }
}

// Sets the room of a table of `cap` slots, which has `len_` entries and no deleted slot.
function __map_reset_room(buf: usize, cap: i32, len_: i32): () {
  unsafe {
    __store_i32(buf + 24, (cap >> 2) * 3 - 1 - len_);
  }
}
```

### `3 function __map_hdr(buf: usize): i32`

```fern
<<3 function __map_hdr(buf: usize): i32>>=
function __map_hdr(buf: usize): i32 {
  unsafe {
    return __map_hdr_bytes(__load_i32(buf + 8));
  }
}

function __map_buf_bytes(cap: i32, hdr: i32): i32 {
  return hdr + cap * (4 + 2 * __ptr_width()) + cap + 8;
}

function __map_ctrl_base(buf: usize, cap: i32): usize {
  return buf + __map_hdr(buf) as usize + (cap * (4 + 2 * __ptr_width())) as usize;
}

function __map_h2(h: i32): i32 {
  return (h as u32 >> 25 as u32) as i32;
}

function __map_swar_lo(): u64 {
  return 72340172838076673 as u64;
}

function __map_swar_hi(): u64 {
  return 9259542123273814144 as u64;
}

function __map_swar_all(): u64 {
  return 18446744073709551615 as u64;
}

function __map_ctrl_set(ctrlBase: usize, cap: i32, i: i32, v: i32): () {
  unsafe {
    let p = i;
    while (p < cap + 8) {
      let wordOff = p & 0 - 4;
      let shift = (p & 3) * 8;
      let word = __load_i32(ctrlBase + wordOff as usize);
      let keep = 255 << shift ^ 0 - 1;
      __store_i32(ctrlBase + wordOff as usize, word & keep | v << shift);
      p += cap;
    }
  }
}

function __map_seed(buf: usize): i32 {
  unsafe {
    return __load_i32(buf + 16);
  }
}

function __map_wang_mix(k: i32): i32 {
  let h = k ^ 61;
  h ^= (h as u32 >> 16 as u32) as i32;
  h += h << 3;
  h ^= (h as u32 >> 4 as u32) as i32;
  h *= 668265261;
  h ^= (h as u32 >> 15 as u32) as i32;
  return h;
}

// Each 4-byte word goes into a 64-bit product, and the high half of the
// product comes down into the low half before the next word. A change in one
// word then makes a change of the state that depends on the seed, so no two
// keys have the same hash for each seed. The length is in the first state,
// so the last 1 to 3 bytes go in as one word.
function __map_str_hash(s: string, seed: i32): i32 {
  let n = s.len();
  let k = 0x9e3779b97f4a7c15 as u64;
  let h = (2166136261 as u32 ^ seed as u32) as u64 | n as u64 << 32 as u64;
  let i = 0;
  while (i + 8 <= n) {
    let a: u32 = s[i] as u32
      | s[i + 1] as u32 << 8 as u32
      | s[i + 2] as u32 << 16 as u32
      | s[i + 3] as u32 << 24 as u32;
    let b: u32 = s[i + 4] as u32
      | s[i + 5] as u32 << 8 as u32
      | s[i + 6] as u32 << 16 as u32
      | s[i + 7] as u32 << 24 as u32;
    h = (h ^ a as u64) * k;
    h ^= h >> 32 as u64;
    h = (h ^ b as u64) * k;
    h ^= h >> 32 as u64;
    i += 8;
  }
  if (i + 4 <= n) {
    let w: u32 = s[i] as u32
      | s[i + 1] as u32 << 8 as u32
      | s[i + 2] as u32 << 16 as u32
      | s[i + 3] as u32 << 24 as u32;
    h = (h ^ w as u64) * k;
    h ^= h >> 32 as u64;
    i += 4;
  }
  if (i < n) {
    let w = s[i] as u32;
    if (i + 1 < n) {
      w |= s[i + 1] as u32 << 8 as u32;
    }
    if (i + 2 < n) {
      w |= s[i + 2] as u32 << 16 as u32;
    }
    h = (h ^ w as u64) * k;
    h ^= h >> 32 as u64;
  }
  return (h as u32) as i32;
}
```

### `4 pub(package) function __map_hash(k: i32, keyKind: i32): i32`

```fern
<<4 pub(package) function __map_hash(k: i32, keyKind: i32): i32>>=
pub(package) function __map_hash(k: i32, keyKind: i32): i32 {
  return __map_wang_mix(k);
}

pub(package) function map_new_impl(cap_hint: i32, keyTag: i32, valKind: i32): usize {
  unsafe {
    let keyKind = keyTag & 255;
    let keyCell = keyTag >> 8;
    // A word of 8 bytes holds a wide key or value itself, with no cell.
    if (__ptr_width() == 8) {
      keyCell = 0;
      if ((valKind & 255) == 0) {
        valKind = 0;
      }
    }
    let cap = __map_pow2_ceil(cap_hint);
    let hdr = __map_hdr_bytes(keyKind);
    let buf = __alloc(__map_buf_bytes(cap, hdr));
    __store_i32(buf, cap);
    __store_i32(buf + 4, 0);
    __store_i32(buf + 8, keyKind);
    __store_i32(buf + 12, valKind);
    let seed = 0;
    if (keyKind == 1) {
      seed = __map_hash_seed();
    }
    __store_i32(buf + 16, seed);
    __store_i32(buf + 20, keyCell);
    __map_reset_room(buf, cap, 0);
    __memset(buf + hdr as usize, 255, cap * 4);
    __memset(__map_ctrl_base(buf, cap), 128, cap + 8);
    let base = __alloc(16);
    __store_i32(base, 1);
    let m = base + 8;
    __store_ptr(m, buf);
    return m;
  }
}

pub(package) function __map_cow_inplace(m: usize): usize {
  unsafe {
    let rc = __load_i32(m - 8);
    if (rc <= 1) {
      return m;
    }
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let bufBytes = __map_buf_bytes(cap, __map_hdr(buf));
    let newBuf = __alloc(bufBytes);
    __memcpy(newBuf, buf, bufBytes);
    __map_own_copied_cols(newBuf);
    let base = __alloc(16);
    __store_i32(base, 1);
    let nm = base + 8;
    __store_ptr(nm, newBuf);
    return nm;
  }
}
```

### `5 function __map_own_copied_cols(buf: usize): ()`

```fern
<<5 function __map_own_copied_cols(buf: usize): ()>>=
function __map_own_copied_cols(buf: usize): () {
  unsafe {
    let ownKeys = __load_i32(buf + 8) == 1;
    let retainKeys = __load_i32(buf + 8) == 4;
    let keyCellBytes = 0;
    if (__load_i32(buf + 8) == 2) {
      keyCellBytes = __map_key_cell_bytes(buf);
    }
    let valKind = __map_val_kind(buf);
    let ownVals = valKind == 5;
    let retainVals = valKind >= 2 && !ownVals;
    let cellBytes = __map_val_cell_bytes(buf);
    if (!ownKeys && !retainKeys && !ownVals && !retainVals && cellBytes == 0 && keyCellBytes == 0) {
      return;
    }
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let i = 0;
    while (i < len_) {
      let slot = entriesBase + (i * entryStride) as usize;
      if (ownKeys) {
        __store_ptr(slot, __map_own_str_slot(__load_ptr(slot)));
      }
      if (retainKeys) {
        __fern_rc_inc(__load_ptr(slot));
      }
      if (ownVals) {
        __store_ptr(slot + ptrW as usize, __map_own_str_slot(__load_ptr(slot + ptrW as usize)));
      }
      if (retainVals) {
        __map_retain_val(buf, __load_ptr(slot + ptrW as usize));
      }
      if (cellBytes != 0) {
        let fresh = __alloc(cellBytes);
        __memcpy(fresh, __load_ptr(slot + ptrW as usize), cellBytes);
        __store_ptr(slot + ptrW as usize, fresh);
      }
      if (keyCellBytes != 0) {
        let freshKey = __alloc(keyCellBytes);
        __memcpy(freshKey, __load_ptr(slot), keyCellBytes);
        __store_ptr(slot, freshKey);
      }
      i += 1;
    }
  }
}

function __map_own_str_slot(slot: usize): usize {
  unsafe {
    let boxed = (slot as string) as usize;
    if (boxed == slot) {
      return __fern_rc_inc(slot);
    }
    if (__load_i32(boxed + (2 * __ptr_width() - 4) as usize) < 0) {
      return boxed;
    }
    __fern_rc_inc(__load_ptr(boxed));
    return boxed;
  }
}
```

### `6 pub(package) function __map_clone(m: usize): usize`

```fern
<<6 pub(package) function __map_clone(m: usize): usize>>=
pub(package) function __map_clone(m: usize): usize {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let bufBytes = __map_buf_bytes(cap, __map_hdr(buf));
    let newBuf = __alloc(bufBytes);
    __memcpy(newBuf, buf, bufBytes);
    __map_own_copied_cols(newBuf);
    let base = __alloc(16);
    __store_i32(base, 1);
    let nm = base + 8;
    __store_ptr(nm, newBuf);
    return nm;
  }
}

pub(package) function __map_len_impl(m: usize): i32 {
  unsafe {
    let buf = __load_ptr(m);
    return __load_i32(buf + 4);
  }
}
```

### `7 function __map_hash_scalar(k: usize): i32`

```fern
<<7 function __map_hash_scalar(k: usize): i32>>=
function __map_hash_scalar(k: usize): i32 {
  return __map_wang_mix(k as i32);
}

function __map_eq_scalar(a: usize, b: usize): bool {
  return a == b;
}

function __map_hash_wide(k: usize): i32 {
  unsafe {
    let w = __map_cell_load(k);
    let lo = w as i32;
    let hi = (w >> 32 as i64) as i32;
    return __map_wang_mix(lo ^ hi);
  }
}

function __map_eq_wide(a: usize, b: usize): bool {
  unsafe {
    return __map_cell_load(a) == __map_cell_load(b);
  }
}

function __map_hash_str(k: usize): i32 {
  unsafe {
    return __map_str_hash(k as string, 0);
  }
}

function __map_eq_str(a: usize, b: usize): bool {
  unsafe {
    return a as string == b as string;
  }
}

function __map_bucket_hash(k: usize, hash_fn: (usize) => i32, seed: i32): i32 {
  if (seed != 0) {
    unsafe {
      return __map_str_hash(k as string, seed);
    }
  }
  return hash_fn(k);
}
```

### `8 pub(package) function __map_lookup(m: usize, k: usize): i32`

```fern
<<8 pub(package) function __map_lookup(m: usize, k: usize): i32>>=
pub(package) function __map_lookup(m: usize, k: usize): i32 {
  unsafe {
    let keyKind = __load_i32(__load_ptr(m) + 8);
    if (keyKind == 0) {
      return __map_lookup_keyed(m, k, __map_hash_scalar, __map_eq_scalar);
    }
    if (keyKind == 2) {
      return __map_lookup_keyed(m, k, __map_hash_wide, __map_eq_wide);
    }
    return __map_lookup_keyed(m, k, __map_hash_str, __map_eq_str);
  }
}

pub(package) function __map_has_impl(m: usize, k: usize): bool {
  return __map_lookup(m, k) != -1;
}
```

### `9 function __map_val_kind(buf: usize): i32`

```fern
<<9 function __map_val_kind(buf: usize): i32>>=
function __map_val_kind(buf: usize): i32 {
  unsafe {
    return __load_i32(buf + 12) & 255;
  }
}

function __map_val_stride(buf: usize): i32 {
  unsafe {
    return __load_i32(buf + 12) >> 8;
  }
}

function __map_val_cell_bytes(buf: usize): i32 {
  unsafe {
    if (__map_val_kind(buf) != 0) {
      return 0;
    }
    return __load_i32(buf + 12) >> 8;
  }
}

function __map_key_cell_bytes(buf: usize): i32 {
  unsafe {
    return __load_i32(buf + 20);
  }
}

function __map_free_key_cell(buf: usize, k: usize): () {
  unsafe {
    let cellBytes = __map_key_cell_bytes(buf);
    if (cellBytes == 0) {
      return;
    }
    if (k == 0) {
      return;
    }
    if (__load_i32(buf + 8) == 1) {
      __fern_str_dec(k as string);
    }
    __free(k, cellBytes);
  }
}

function __map_free_val_cell(buf: usize, v: usize): () {
  unsafe {
    let cellBytes = __map_val_cell_bytes(buf);
    if (cellBytes == 0) {
      return;
    }
    if (v == 0) {
      return;
    }
    __free(v, cellBytes);
  }
}

function __map_str_val_cell_bytes(buf: usize): i32 {
  unsafe {
    if (__map_val_kind(buf) != 5) {
      return 0;
    }
    return __load_i32(buf + 12) >> 8;
  }
}

function __map_dec_value(buf: usize, v: usize): () {
  unsafe {
    let vk = __map_val_kind(buf);
    if (vk == 0) {
      __map_free_val_cell(buf, v);
      return;
    }
    if (vk == 5) {
      if (v == 0) {
        return;
      }
      __fern_str_dec(v as string);
      let cellBytes = __map_str_val_cell_bytes(buf);
      if (cellBytes != 0) {
        __free(v, cellBytes);
      }
      return;
    }
    if (vk != 2 && vk != 3) {
      return;
    }
    let stride = __map_val_stride(buf);
    if (vk == 3) {
      __fern_drop_arr_ptr(v, stride);
    } else {
      __fern_arr_dec(v, stride);
    }
  }
}

function __map_retain_val(buf: usize, v: usize): usize {
  unsafe {
    let vk = __map_val_kind(buf);
    if (vk >= 2 && vk != 5) {
      return __fern_rc_inc(v);
    }
    return v;
  }
}

function __map_val_at(m: usize, idx: i32): usize {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let ptrW = __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    return __load_ptr(entriesBase + (idx * (2 * ptrW)) as usize + ptrW as usize);
  }
}
```

### `10 pub(package) function __map_get_impl(m: usize, k: usize): Option[usize]`

```fern
<<10 pub(package) function __map_get_impl(m: usize, k: usize): Option[usize]>>=
pub(package) function __map_get_impl(m: usize, k: usize): Option[usize] {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return None;
    }
    return Some(__map_retain_val(__load_ptr(m), __map_val_at(m, idx)));
  }
}

// The value of `k` as `__map_get_or_impl` gives it, or 0 when no entry has
// `k`. It is an `Option` of a value that is never null.
pub(package) function __map_get_ref_impl(m: usize, k: usize): usize {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return 0;
    }
    return __map_retain_val(__load_ptr(m), __map_val_at(m, idx));
  }
}

// The address of the value slot of `k`, or 0 when no entry has `k`. A write
// to the map can move the slot.
pub(package) function __map_slot_impl(m: usize, k: usize): usize {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return 0;
    }
    let buf = __load_ptr(m);
    let ptrW = __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
    return entriesBase + (idx * (2 * ptrW)) as usize + ptrW as usize;
  }
}

pub(package) function __map_get_or_impl(m: usize, k: usize, fallback: usize): usize {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return __map_retain_val(__load_ptr(m), fallback);
    }
    return __map_retain_val(__load_ptr(m), __map_val_at(m, idx));
  }
}

pub(package) function __map_lookup_val(m: usize, k: usize): usize {
  let idx = __map_lookup(m, k);
  if (idx == -1) {
    return 0;
  }
  return __map_val_at(m, idx);
}

pub(package) function __map_grow(m: usize): usize {
  unsafe {
    let keyKind = __load_i32(__load_ptr(m) + 8);
    if (keyKind == 0) {
      return __map_grow_keyed(m, __map_hash_scalar);
    }
    if (keyKind == 2) {
      return __map_grow_keyed(m, __map_hash_wide);
    }
    return __map_grow_keyed(m, __map_hash_str);
  }
}

pub(package) function __map_set_impl(m: usize, k: usize, v: usize): usize {
  unsafe {
    let keyKind = __load_i32(__load_ptr(m) + 8);
    if (keyKind == 0) {
      return __map_set_keyed_impl(m, k, v, __map_hash_scalar, __map_eq_scalar);
    }
    if (keyKind == 2) {
      return __map_set_keyed_impl(m, k, v, __map_hash_wide, __map_eq_wide);
    }
    return __map_set_keyed_impl(m, k, v, __map_hash_str, __map_eq_str);
  }
}

pub(package) function __map_put_impl(m: usize, k: usize, v: usize): usize {
  unsafe {
    let keyKind = __load_i32(__load_ptr(m) + 8);
    if (keyKind == 0) {
      return __map_put_keyed(m, k, v, __map_hash_scalar, __map_eq_scalar);
    }
    if (keyKind == 2) {
      return __map_put_keyed(m, k, v, __map_hash_wide, __map_eq_wide);
    }
    return __map_put_keyed(m, k, v, __map_hash_str, __map_eq_str);
  }
}

// The insert of a string key or a wide key. Over a key that the map holds, it keeps the stored key and releases `k`.
pub(package) function __map_insert_impl(m: usize, k: usize, v: usize): usize {
  unsafe {
    let buf = __load_ptr(m);
    let keyKind = __load_i32(buf + 8);
    let before = __load_i32(buf + 4);
    let old: usize = 0;
    if (keyKind == 2) {
      old = __map_put_keyed(m, k, v, __map_hash_wide, __map_eq_wide);
    } else {
      old = __map_put_keyed(m, k, v, __map_hash_str, __map_eq_str);
    }
    buf = __load_ptr(m);
    if (__load_i32(buf + 4) == before) {
      if (keyKind == 1) {
        __fern_str_dec(k as string);
      } else {
        __map_free_key_cell(buf, k);
      }
    }
    return old;
  }
}

pub(package) function __map_i32_column(m: usize, kvOffset: i32): i32[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: i32[] = [];
    let i = 0;
    while (i < len_) {
      out = out.append(__load_i32(entriesBase + (i * entryStride) as usize + kvOffset as usize));
      i += 1;
    }
    return out;
  }
}

pub(package) function __map_cell(v: i64): usize {
  if (__ptr_width() == 8) {
    return v as usize;
  } else {
    unsafe {
      let c = __alloc(8);
      __store_i64(c, v);
      return c;
    }
  }
}

pub(package) function __map_cell_load(c: usize): i64 {
  if (__ptr_width() == 8) {
    return c as i64;
  } else {
    unsafe {
      return __load_i64(c);
    }
  }
}

pub(package) function __map_cell_free(c: usize): usize {
  if (__ptr_width() == 8) {
    return c;
  } else {
    unsafe {
      __free(c, 8);
      return c;
    }
  }
}

pub(package) function __map_get_cell_impl(m: usize, k: usize): Option[i64] {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return None;
    }
    return Some(__map_cell_load(__map_val_at(m, idx)));
  }
}

pub(package) function __map_get_cell_f64_impl(m: usize, k: usize): Option[f64] {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return None;
    }
    return Some(f64_from_bits(__map_cell_load(__map_val_at(m, idx))));
  }
}

pub(package) function __map_get_cell_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): Option[i64] {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return None;
    }
    return Some(__map_cell_load(__map_val_at(m, idx)));
  }
}

pub(package) function __map_get_cell_f64_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): Option[f64] {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return None;
    }
    return Some(f64_from_bits(__map_cell_load(__map_val_at(m, idx))));
  }
}

pub(package) function __map_cell_column(m: usize, kvOffset: i32): i64[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: i64[] = [];
    let i = 0;
    while (i < len_) {
      out = out.append(__map_cell_load(__load_ptr(entriesBase + (i * entryStride) as usize + kvOffset as usize)));
      i += 1;
    }
    return out;
  }
}
```

### `11 pub(package) function __map_cell_f64_column(m: usize, kvOffset: i32): f64[]`

```fern
<<11 pub(package) function __map_cell_f64_column(m: usize, kvOffset: i32): f64[]>>=
pub(package) function __map_cell_f64_column(m: usize, kvOffset: i32): f64[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: f64[] = [];
    let i = 0;
    while (i < len_) {
      out = out.append(f64_from_bits(__map_cell_load(__load_ptr(entriesBase + (i * entryStride) as usize + kvOffset as usize))));
      i += 1;
    }
    return out;
  }
}

pub(package) function __map_cell_f32_column(m: usize, kvOffset: i32): f32[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: f32[] = [];
    let i = 0;
    while (i < len_) {
      out = out.append(f64_from_bits(__map_cell_load(__load_ptr(entriesBase + (i * entryStride) as usize + kvOffset as usize))) as f32);
      i += 1;
    }
    return out;
  }
}

pub(package) function __map_bool_column(m: usize, kvOffset: i32): bool[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: bool[] = [];
    let i = 0;
    while (i < len_) {
      out = out.append(__load_i32(entriesBase + (i * entryStride) as usize + kvOffset as usize) != 0);
      i += 1;
    }
    return out;
  }
}

pub(package) function __map_u8_column(m: usize, kvOffset: i32): u8[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out = __alloc_u8(len_);
    let i = 0;
    while (i < len_) {
      let v32 = __load_i32(entriesBase + (i * entryStride) as usize + kvOffset as usize);
      out = out.with(i, v32 as u8);
      i += 1;
    }
    return out;
  }
}

// The column of a u16 or an i16, which an array holds in 2 bytes.
pub(package) function __map_u16_column(m: usize, kvOffset: i32): u16[] {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out = __alloc_u16(len_);
    let i = 0;
    while (i < len_) {
      let v32 = __load_i32(entriesBase + (i * entryStride) as usize + kvOffset as usize);
      out = out.with(i, v32 as u16);
      i += 1;
    }
    return out;
  }
}

pub(package) function __map_keys_impl(m: usize): usize {
  unsafe {
    let buf = __load_ptr(m);
    let keyKind = __load_i32(buf + 8);
    if (keyKind == 1) {
      return __map_string_column(m, 0);
    }
    if (keyKind == 3) {
      return __map_ptr_column(m, 0, 1);
    }
    let col = __map_i32_column(m, 0);
    return __fern_rc_inc(col as usize);
  }
}

pub(package) function __map_values_impl(m: usize): usize {
  unsafe {
    let buf = __load_ptr(m);
    let valKind = __map_val_kind(buf);
    let ptrW = __ptr_width();
    if (valKind >= 2 && valKind != 5) {
      return __map_ptr_column(m, ptrW, 1);
    }
    if (valKind == 1 || valKind == 5) {
      return __map_string_column(m, ptrW);
    }
    let col = __map_i32_column(m, ptrW);
    return __fern_rc_inc(col as usize);
  }
}

pub(package) function __map_ptr_column(m: usize, kvOffset: i32, retainVals: i32): usize {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let base = __alloc(16 + len_ * ptrW);
    __store_i32(base + 4, len_);
    __store_i32(base + 8, 1);
    __store_i32(base + 12, len_);
    let data = base + 16;
    let i = 0;
    while (i < len_) {
      let vp = __load_ptr(entriesBase + (i * entryStride) as usize + kvOffset as usize);
      if (retainVals == 1) {
        vp = __fern_rc_inc(vp);
      }
      __store_ptr(data + (i * ptrW) as usize, vp);
      i += 1;
    }
    return data;
  }
}

pub(package) function __map_string_column(m: usize, kvOffset: i32): usize {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: string[] = [];
    let i = 0;
    while (i < len_) {
      let cellPtr = __load_ptr(entriesBase + (i * entryStride) as usize + kvOffset as usize);
      let s = cellPtr as string;
      out = out.append(s);
      i += 1;
    }
    return __fern_rc_inc(out as usize);
  }
}

pub(package) function __map_box_column(m: usize, kvOffset: i32, retain: bool): usize {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let out: usize[] = [];
    let i = 0;
    while (i < len_) {
      let slot = __load_ptr(entriesBase + (i * entryStride) as usize + kvOffset as usize);
      if (retain) {
        slot = __fern_rc_inc(slot);
      }
      out = out.append(slot);
      i += 1;
    }
    return __fern_rc_inc(out as usize);
  }
}
```

### `12 pub(package) function __map_drop_values(m: usize): usize`

```fern
<<12 pub(package) function __map_drop_values(m: usize): usize>>=
pub(package) function __map_drop_values(m: usize): usize {
  unsafe {
    if (m == 0) {
      return m;
    }
    if (__load_i32(m - 8) != 1) {
      return m;
    }
    let buf = __load_ptr(m);
    let vk0 = __map_val_kind(buf);
    if (vk0 != 2 && vk0 != 3 && __map_val_cell_bytes(buf) == 0) {
      return m;
    }
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let i = 0;
    while (i < len_) {
      __map_dec_value(buf, __load_ptr(entriesBase + (i * entryStride) as usize + ptrW as usize));
      i += 1;
    }
    return m;
  }
}

pub(package) function __map_drop_impl(m: usize): usize {
  unsafe {
    if (m == 0) {
      return m;
    }
    if (__load_i32(m - 8) == 1) {
      let buf = __load_ptr(m);
      if (buf != 0 && __load_i32(buf + 8) != 1 && __map_key_cell_bytes(buf) != 0) {
        let len_ = __load_i32(buf + 4);
        let entryStride = 2 * __ptr_width();
        let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
        let i = 0;
        while (i < len_) {
          __map_free_key_cell(buf, __load_ptr(entriesBase + (i * entryStride) as usize));
          i += 1;
        }
      }
    }
    return __map_free_table(m);
  }
}
```

### `13 function __map_free_table(m: usize): usize`

```fern
<<13 function __map_free_table(m: usize): usize>>=
function __map_free_table(m: usize): usize {
  unsafe {
    if (m == 0) {
      return m;
    }
    if (__load_i32(m - 8) != 1) {
      __fern_rc_dec(m);
      return m;
    }
    let buf = __load_ptr(m);
    if (buf != 0) {
      __free(buf, __map_buf_bytes(__load_i32(buf), __map_hdr(buf)));
    }
    __fern_box_free(m, 8);
    return m;
  }
}
```

### `14 pub(package) function __map_key_of(m: usize, k: usize): usize`

```fern
<<14 pub(package) function __map_key_of(m: usize, k: usize): usize>>=
pub(package) function __map_key_of(m: usize, k: usize): usize {
  unsafe {
    let idx = __map_lookup(m, k);
    if (idx == -1) {
      return 0;
    }
    let buf = __load_ptr(m);
    let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
    return __load_ptr(entriesBase + (idx * (2 * __ptr_width())) as usize);
  }
}

pub(package) function __map_key_of_keyed(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return 0;
    }
    let buf = __load_ptr(m);
    let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
    return __load_ptr(entriesBase + (idx * (2 * __ptr_width())) as usize);
  }
}

pub(package) function __map_drop_keyed_impl(m: usize, key_release: (usize) => usize, val_release: (usize) => usize): usize {
  unsafe {
    if (m == 0) {
      return m;
    }
    if (__load_i32(m - 8) == 1) {
      let buf = __load_ptr(m);
      let len_ = __load_i32(buf + 4);
      let ptrW = __ptr_width();
      let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
      let i = 0;
      while (i < len_) {
        let slot = entriesBase + (i * (2 * ptrW)) as usize;
        key_release(__load_ptr(slot));
        val_release(__load_ptr(slot + ptrW as usize));
        i += 1;
      }
    }
    return __map_free_table(m);
  }
}

pub(package) function __map_drop_strcols_impl(m: usize): usize {
  unsafe {
    if (m == 0) {
      return m;
    }
    if (__load_i32(m - 8) == 1) {
      let buf = __load_ptr(m);
      let keys = __load_i32(buf + 8) == 1;
      let vals = __map_val_kind(buf) == 5;
      let len_ = __load_i32(buf + 4);
      let ptrW = __ptr_width();
      let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
      let i = 0;
      while (i < len_) {
        let slot = entriesBase + (i * (2 * ptrW)) as usize;
        if (keys) {
          __fern_str_dec(__load_ptr(slot) as string);
        } else {
          __map_free_key_cell(buf, __load_ptr(slot));
        }
        if (vals) {
          __fern_str_dec(__load_ptr(slot + ptrW as usize) as string);
        } else {
          __map_free_val_cell(buf, __load_ptr(slot + ptrW as usize));
        }
        i += 1;
      }
    }
    return __map_free_table(m);
  }
}

pub(package) function __map_drop_boxes_impl(m: usize, release: (usize) => usize): usize {
  unsafe {
    if (m == 0) {
      return m;
    }
    if (__load_i32(m - 8) == 1) {
      let buf = __load_ptr(m);
      let keys = __load_i32(buf + 8) == 1;
      let len_ = __load_i32(buf + 4);
      let ptrW = __ptr_width();
      let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
      let i = 0;
      while (i < len_) {
        let slot = entriesBase + (i * (2 * ptrW)) as usize;
        if (keys) {
          __fern_str_dec(__load_ptr(slot) as string);
        } else {
          __map_free_key_cell(buf, __load_ptr(slot));
        }
        release(__load_ptr(slot + ptrW as usize));
        i += 1;
      }
    }
    return __map_free_table(m);
  }
}

pub(package) function __map_delete_impl(m: usize, k: usize): bool {
  unsafe {
    let keyKind = __load_i32(__load_ptr(m) + 8);
    if (keyKind == 0) {
      return __map_delete_keyed_impl(m, k, __map_hash_scalar, __map_eq_scalar);
    }
    if (keyKind == 2) {
      return __map_delete_keyed_impl(m, k, __map_hash_wide, __map_eq_wide);
    }
    return __map_delete_keyed_impl(m, k, __map_hash_str, __map_eq_str);
  }
}

pub(package) function __map_clear_impl(m: usize): () {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    if (__map_val_cell_bytes(buf) != 0 || __map_key_cell_bytes(buf) != 0) {
      let len_ = __load_i32(buf + 4);
      let ptrW = __ptr_width();
      let entryStride = 2 * ptrW;
      let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
      let i = 0;
      while (i < len_) {
        __map_free_val_cell(buf, __load_ptr(entriesBase + (i * entryStride) as usize + ptrW as usize));
        __map_free_key_cell(buf, __load_ptr(entriesBase + (i * entryStride) as usize));
        i += 1;
      }
    }
    __store_i32(buf + 4, 0);
    __map_reset_room(buf, cap, 0);
    __memset(buf + __map_hdr(buf) as usize, 255, cap * 4);
    __memset(__map_ctrl_base(buf, cap), 128, cap + 8);
  }
}
```

### `15 function __map_lookup_keyed(m: usize, k: usize, hash_fn: (usize)`

```fern
<<15 function __map_lookup_keyed(m: usize, k: usize, hash_fn: (usize)>>=
function __map_lookup_keyed(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): i32 {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    let mask = cap - 1;
    let entryStride = 2 * __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;

    let len_ = __load_i32(buf + 4);
    if (len_ <= 8) {
      let j = 0;
      while (j < len_) {
        let scanK = __load_ptr(entriesBase + (j * entryStride) as usize);
        if (eq_fn(scanK, k)) {
          return j;
        }
        j += 1;
      }
      return -1;
    }

    let h = __map_bucket_hash(k, hash_fn, __map_seed(buf));
    let bucket = h & mask;
    let homeB = __load_i32(buf + __map_hdr(buf) as usize + (bucket * 4) as usize);
    if (homeB == -1) {
      return -1;
    }
    if (homeB >= 0) {
      if (eq_fn(__load_ptr(entriesBase + (homeB * entryStride) as usize), k)) {
        return homeB;
      }
    }
    let ctrlBase = __map_ctrl_base(buf, cap);
    let lo = __map_swar_lo();
    let hi = __map_swar_hi();
    let all = __map_swar_all();
    let h2b = __map_h2(h) as u64 * lo;
    let eb = 128 as u64 * lo;
    let probed = 0;
    while (probed < cap) {
      let w = __load_i64(ctrlBase + bucket as usize) as u64;
      let x = w ^ h2b;
      let hits = x - lo & (x ^ all) & hi;
      while (hits != 0 as u64) {
        let pos = bucket + (__ctz64(hits) >> 3) & mask;
        let b = __load_i32(buf + __map_hdr(buf) as usize + (pos * 4) as usize);
        let entryK = __load_ptr(entriesBase + (b * entryStride) as usize);
        if (eq_fn(entryK, k)) {
          return b;
        }
        hits &= hits - 1 as u64;
      }
      let y = w ^ eb;
      if ((y - lo & (y ^ all) & hi) != 0 as u64) {
        return -1;
      }
      bucket = bucket + 8 & mask;
      probed += 8;
    }
    return -1;
  }
}
```

### `16 pub(package) function __map_has_keyed_impl(m: usize, k: usize, hash_fn: (usize)`

```fern
<<16 pub(package) function __map_has_keyed_impl(m: usize, k: usize, hash_fn: (usize)>>=
pub(package) function __map_has_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): bool {
  return __map_lookup_keyed(m, k, hash_fn, eq_fn) != -1;
}

pub(package) function __map_get_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): Option[usize] {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return None;
    }
    return Some(__map_retain_val(__load_ptr(m), __map_val_at(m, idx)));
  }
}

pub(package) function __map_get_ref_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return 0;
    }
    return __map_retain_val(__load_ptr(m), __map_val_at(m, idx));
  }
}

pub(package) function __map_slot_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return 0;
    }
    let buf = __load_ptr(m);
    let ptrW = __ptr_width();
    let entriesBase = buf + __map_hdr(buf) as usize + (__load_i32(buf) * 4) as usize;
    return entriesBase + (idx * (2 * ptrW)) as usize + ptrW as usize;
  }
}

pub(package) function __map_get_or_keyed_impl(m: usize, k: usize, fallback: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  unsafe {
    let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
    if (idx == -1) {
      return __map_retain_val(__load_ptr(m), fallback);
    }
    return __map_retain_val(__load_ptr(m), __map_val_at(m, idx));
  }
}

pub(package) function __map_lookup_val_keyed(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  let idx = __map_lookup_keyed(m, k, hash_fn, eq_fn);
  if (idx == -1) {
    return 0;
  }
  return __map_val_at(m, idx);
}
```

### `17 function __map_grow_keyed(m: usize, hash_fn: (usize)`

```fern
<<17 function __map_grow_keyed(m: usize, hash_fn: (usize)>>=
function __map_grow_keyed(m: usize, hash_fn: (usize) => i32): usize {
  unsafe {
    let oldBuf = __load_ptr(m);
    let seed = __map_seed(oldBuf);
    let oldCap = __load_i32(oldBuf);
    let oldLen = __load_i32(oldBuf + 4);
    let oldKK = __load_i32(oldBuf + 8);
    let oldVK = __load_i32(oldBuf + 12);
    let hdr = __map_hdr_bytes(oldKK);
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let oldEntries = oldBuf + hdr as usize + (oldCap * 4) as usize;
    // With less than half of the capacity in use, the deleted slots filled the table.
    let newCap = if ((oldLen + 1) * 2 < oldCap) { oldCap } else { oldCap << 1 };
    let newMask = newCap - 1;
    let newBuf = __alloc(__map_buf_bytes(newCap, hdr));
    __store_i32(newBuf, newCap);
    __store_i32(newBuf + 4, oldLen);
    __store_i32(newBuf + 8, oldKK);
    __store_i32(newBuf + 12, oldVK);
    __store_i32(newBuf + 16, seed);
    __store_i32(newBuf + 20, __load_i32(oldBuf + 20));
    __map_reset_room(newBuf, newCap, oldLen);
    __memset(newBuf + hdr as usize, 255, newCap * 4);
    let newCtrl = __map_ctrl_base(newBuf, newCap);
    __memset(newCtrl, 128, newCap + 8);
    let newEntries = newBuf + hdr as usize + (newCap * 4) as usize;
    let i = 0;
    while (i < oldLen) {
      let key = __load_ptr(oldEntries + (i * entryStride) as usize);
      let val = __load_ptr(oldEntries + (i * entryStride) as usize + ptrW as usize);
      __store_ptr(newEntries + (i * entryStride) as usize, key);
      __store_ptr(newEntries + (i * entryStride) as usize + ptrW as usize, val);
      let h = __map_bucket_hash(key, hash_fn, seed);
      let bucket = h & newMask;
      while (true) {
        let b = __load_i32(newBuf + hdr as usize + (bucket * 4) as usize);
        if (b == -1) {
          __store_i32(newBuf + hdr as usize + (bucket * 4) as usize, i);
          __map_ctrl_set(newCtrl, newCap, bucket, __map_h2(h));
          break;
        }
        bucket = bucket + 1 & newMask;
      }
      i += 1;
    }
    __store_ptr(m, newBuf);
    __free(oldBuf, __map_buf_bytes(oldCap, hdr));
    return newBuf;
  }
}
```

### `18 pub(package) function __map_set_keyed_impl(m: usize, k: usize, v: usize, hash_fn: (usize)`

```fern
<<18 pub(package) function __map_set_keyed_impl(m: usize, k: usize, v: usize, hash_fn: (usize)>>=
pub(package) function __map_set_keyed_impl(m: usize, k: usize, v: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  m = __map_cow_inplace(m);
  __map_put_keyed(m, k, v, hash_fn, eq_fn);
  return m;
}

pub(package) function __map_put_keyed(m: usize, k: usize, v: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): usize {
  unsafe {
    let buf = __load_ptr(m);
    let cap = __load_i32(buf);
    if (__map_room(buf) == 0) {
      __map_grow_keyed(m, hash_fn);
      buf = __load_ptr(m);
      cap = __load_i32(buf);
    }
    let mask = cap - 1;
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let h = __map_bucket_hash(k, hash_fn, __map_seed(buf));
    let bucket = h & mask;
    let h2 = __map_h2(h);
    let ctrlBase = __map_ctrl_base(buf, cap);
    let insertSlot: i32 = 0 - 1;
    let homeB = __load_i32(buf + __map_hdr(buf) as usize + (bucket * 4) as usize);
    if (homeB == 0 - 1) {
      insertSlot = bucket;
    } else if (homeB >= 0 && eq_fn(__load_ptr(entriesBase + (homeB * entryStride) as usize), k)) {
      let old = __load_ptr(entriesBase + (homeB * entryStride) as usize + ptrW as usize);
      __map_dec_value(buf, old);
      __store_ptr(entriesBase + (homeB * entryStride) as usize + ptrW as usize, v);
      return old;
    }
    let lo = __map_swar_lo();
    let hi = __map_swar_hi();
    let all = __map_swar_all();
    let h2b = h2 as u64 * lo;
    let eb = 128 as u64 * lo;
    let tb = 254 as u64 * lo;
    let probed = 0;
    let done: bool = insertSlot != 0 - 1;
    while (!done && probed < cap) {
      let w = __load_i64(ctrlBase + bucket as usize) as u64;
      let x = w ^ h2b;
      let hits = x - lo & (x ^ all) & hi;
      while (hits != 0 as u64) {
        let pos = bucket + (__ctz64(hits) >> 3) & mask;
        let b = __load_i32(buf + __map_hdr(buf) as usize + (pos * 4) as usize);
        let entryK = __load_ptr(entriesBase + (b * entryStride) as usize);
        if (eq_fn(entryK, k)) {
          let old = __load_ptr(entriesBase + (b * entryStride) as usize + ptrW as usize);
          __map_dec_value(buf, old);
          __store_ptr(entriesBase + (b * entryStride) as usize + ptrW as usize, v);
          return old;
        }
        hits = hits & hits - 1 as u64;
      }
      let y = w ^ eb;
      let empty = y - lo & (y ^ all) & hi;
      if (insertSlot == 0 - 1) {
        let z = w ^ tb;
        let dead = empty | z - lo & (z ^ all) & hi;
        if (dead != 0 as u64) {
          insertSlot = bucket + (__ctz64(dead) >> 3) & mask;
        }
      }
      if (empty != 0 as u64) {
        done = true;
      } else {
        bucket = bucket + 8 & mask;
        probed += 8;
      }
    }
    let len_ = __load_i32(buf + 4);
    __store_ptr(entriesBase + (len_ * entryStride) as usize, k);
    __store_ptr(entriesBase + (len_ * entryStride) as usize + ptrW as usize, v);
    let slot = buf + __map_hdr(buf) as usize + (insertSlot * 4) as usize;
    if (__load_i32(slot) == 0 - 1) {
      __store_i32(buf + 24, __map_room(buf) - 1);
    }
    __store_i32(slot, len_);
    __map_ctrl_set(ctrlBase, cap, insertSlot, h2);
    __store_i32(buf + 4, len_ + 1);
    return 0;
  }
}
```

### `19 pub(package) function __map_delete_keyed_impl(m: usize, k: usize, hash_fn: (usize)`

```fern
<<19 pub(package) function __map_delete_keyed_impl(m: usize, k: usize, hash_fn: (usize)>>=
pub(package) function __map_delete_keyed_impl(m: usize, k: usize, hash_fn: (usize) => i32, eq_fn: (usize, usize) => bool): bool {
  unsafe {
    let buf = __load_ptr(m);
    let seed = __map_seed(buf);
    let cap = __load_i32(buf);
    let len_ = __load_i32(buf + 4);
    let mask = cap - 1;
    let ptrW = __ptr_width();
    let entryStride = 2 * ptrW;
    let entriesBase = buf + __map_hdr(buf) as usize + (cap * 4) as usize;
    let h = __map_bucket_hash(k, hash_fn, seed);
    let bucket = h & mask;
    let ctrlBase = __map_ctrl_base(buf, cap);
    let foundBucket: i32 = 0 - 1;
    let idx = 0;
    let homeB = __load_i32(buf + __map_hdr(buf) as usize + (bucket * 4) as usize);
    if (homeB == 0 - 1) {
      return false;
    }
    let done = false;
    if (homeB >= 0) {
      if (eq_fn(__load_ptr(entriesBase + (homeB * entryStride) as usize), k)) {
        foundBucket = bucket;
        idx = homeB;
        done = true;
      }
    }
    let lo = __map_swar_lo();
    let hi = __map_swar_hi();
    let all = __map_swar_all();
    let h2b = __map_h2(h) as u64 * lo;
    let eb = 128 as u64 * lo;
    let probed = 0;
    while (!done && probed < cap) {
      let w = __load_i64(ctrlBase + bucket as usize) as u64;
      let x = w ^ h2b;
      let hits = x - lo & (x ^ all) & hi;
      while (hits != 0 as u64) {
        let pos = bucket + (__ctz64(hits) >> 3) & mask;
        let b = __load_i32(buf + __map_hdr(buf) as usize + (pos * 4) as usize);
        let entryK = __load_ptr(entriesBase + (b * entryStride) as usize);
        if (eq_fn(entryK, k)) {
          foundBucket = pos;
          idx = b;
          done = true;
          hits = 0 as u64;
        } else {
          hits = hits & hits - 1 as u64;
        }
      }
      if (!done) {
        let y = w ^ eb;
        if ((y - lo & (y ^ all) & hi) != 0 as u64) {
          done = true;
        } else {
          bucket = bucket + 8 & mask;
          probed += 8;
        }
      }
    }
    if (foundBucket == 0 - 1) {
      return false;
    }
    __map_free_val_cell(buf, __load_ptr(entriesBase + (idx * entryStride) as usize + ptrW as usize));
    __map_free_key_cell(buf, __load_ptr(entriesBase + (idx * entryStride) as usize));
    __store_i32(buf + __map_hdr(buf) as usize + (foundBucket * 4) as usize, 0 - 2);
    __map_ctrl_set(ctrlBase, cap, foundBucket, 254);
    let last = len_ - 1;
    if (idx != last) {
      let lastKey = __load_ptr(entriesBase + (last * entryStride) as usize);
      let lastBucket = __map_bucket_hash(lastKey, hash_fn, seed) & mask;
      while (__load_i32(buf + __map_hdr(buf) as usize + (lastBucket * 4) as usize) != last) {
        lastBucket = lastBucket + 1 & mask;
      }
      let lastVal = __load_ptr(entriesBase + (last * entryStride) as usize + ptrW as usize);
      __store_ptr(entriesBase + (idx * entryStride) as usize, lastKey);
      __store_ptr(entriesBase + (idx * entryStride) as usize + ptrW as usize, lastVal);
      __store_i32(buf + __map_hdr(buf) as usize + (lastBucket * 4) as usize, idx);
    }
    __store_i32(buf + 4, last);
    return true;
  }
}
```

### `20 Map entry snapshots`

```fern
<<20 Map entry snapshots>>=
// Return an owned snapshot of all key-value pairs.
pub function (m: Map[K, V]) entries(): (K, V)[] {
  let out: (K, V)[] = [];
  // Read both columns in storage order without a hash lookup per entry.
  for (k, v) in m {
    out = out.append((k, v));
  }
  return out;
}

pub function (m: Map[K, V]) merge(other: Map[K, V]): Map[K, V] {
  let out = m;
  for (k, v) in other {
    out = out.insert(k, v);
  }
  return out;
}

pub function from[K, V](pairs: (K, V)[]): Map[K, V] {
  let m: Map[K, V] = map_new(pairs.len());
  for p in pairs {
    m = m.insert(p.0, p.1);
  }
  return m;
}

pub function (m: Map[K, V]) get_or_insert(k: K, fallback: V): (Map[K, V], V) {
  match (m.get(k)) {
    Some(v) => {
      return (m, v);
    },
    None => {
      let m2 = m.insert(k, fallback);
      return (m2, fallback);
    }
  }
}

pub function (m: Map[K, V]) update(k: K, init: V, fn: (V) => V): Map[K, V] {
  let cur = m.get_or(k, init);
  let held = m.insert(k, init);
  return held.insert(k, fn(cur));
}

pub function (m: Map[K, V]) is_empty(): bool {
  return m.len() == 0;
}

pub function (m: Map[K, V]) fold[A](init: A, f: (A, K, V) => A): A {
  let acc = init;
  for (k, v) in m {
    acc = f(acc, k, v);
  }
  return acc;
}

pub function (m: Map[K, V]) for_each(f: (K, V) => ()): () {
  for (k, v) in m {
    f(k, v);
  }
}

pub function (m: Map[K, V]) map_values[W](f: (V) => W): Map[K, W] {
  let out: Map[K, W] = map_new(m.len());
  for (k, v) in m {
    out = out.insert(k, f(v));
  }
  return out;
}

pub function (m: Map[K, V]) filter(pred: (K, V) => bool): Map[K, V] {
  let out: Map[K, V] = map_new(m.len());
  for (k, v) in m {
    if (pred(k, v)) {
      out = out.insert(k, v);
    }
  }
  return out;
}

pub function (m: Map[K, V: cmp.Eq]) contains_value(target: V): bool {
  for v in m.values() {
    if (v == target) {
      return true;
    }
  }
  return false;
}

// The pin reserves Map.iter, so its source provider has a different name.
pub function (m: Map[K, V]) __iterator(): iter.ArrayIter[(K, V)] {
  return iter.of(m.entries());
}
```

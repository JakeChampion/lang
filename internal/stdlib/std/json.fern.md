# JSON trees and documents

This module encodes and decodes JSON values.

## Model

Tree values represent JSON data as enums and ordered objects. A document instead retains source text and a compact tape for node access.

The string method `is_json_like` checks for paired outer braces or brackets after trimming whitespace. Use a parser to validate the contents.

## Contracts

Parsing and typed decoding return typed errors. Syntax errors retain their source positions. Shape errors retain field, index, or variant context.

Document traversal returns an optional node index. `first(parent)` returns `None` for an empty container or a scalar. Given a child of that parent, `next(parent, child)` returns `None` after the last child. For objects, each child is a key node and `value(key)` gives its value node.

## Executable example

```fern test name=std-json-example
import "std/json";

function main(): i32 {
  let Ok(doc) = json.parse_document("[true,null]") else { return 1; };
  if (!doc.is_array(doc.root()) || doc.len(doc.root()) != 2) { return 2; }
  if (!"  {} ".is_json_like() || "true".is_json_like()) { return 3; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<dependencies 1>>

<<json shape predicate>>

<<2 pub enum JsonValue>>

<<3 pub function object(): JsonObject>>

<<4 function __json_dedupe(keys: string[], values: JsonValue[], first: i32, index: i32[]): JsonObject>>

<<5 pub function (o: JsonObject) index_of(key: string): Option[i32]>>

<<6 function __json_member_at(o: JsonObject, key: string): i32>>

<<7 pub function (o: JsonObject) len(): i32>>

<<8 pub function (o: JsonObject) for_each(f: (string, JsonValue)>>

<<9 function __json_hex_lower(d: i32): i32>>

<<10 const JSON_ESCAPES: u8[]>>

<<11 pub function escape(s: string): string>>

<<12 function __json_escape_width(b: i32): i32>>

<<13 pub function encode(v: JsonValue): string>>

<<14 function __json_spaces(n: i32): string>>

<<15 pub function encode_pretty(v: JsonValue, indent: i32): string>>

<<16 const JSON_NOT_WS: u8[]>>

<<17 function __json_ws(s: string, i: i32): i32>>

<<18 const JSON_NOT_DIGIT: u8[]>>

<<19 function __json_append_cp(own out: u8[], cp: i32): u8[]>>

<<20 function __json_p_string(s: string, start: i32, at: Cell[i32]): string>>

<<21 const JSON_STRING_STOPS: u8[]>>

<<22 function __json_append_run(out: u8[], s: string, from: i32, stop: i32): u8[]>>

<<23 function __json_word(s: string, i: i32, word: string): boolean>>

<<24 pub struct JsonError>>

<<25 pub function (e: JsonError) message(): string>>

<<26 impl error.Error for JsonError>>

<<27 pub function (e: JsonError) to_string(): string>>

<<28 function __json_message(s: string, off: i32): string>>


<<30 pub struct Document>>

<<31 function __json_t_word(kind: i32, flags: i32, a: i32): u64>>

<<32 function __json_t_value(s: string, i: i32, own tape: u64[], depth: i32): (u64[], i32)>>

<<33 pub function parse_document(s: string): Result[Document, JsonError]>>

<<34 function __json_t_a(d: Document, n: i32): i32>>

<<35 pub function (d: Document) root(): i32>>

<<36 function __json_t_key_is(d: Document, k: i32, key: string): boolean>>

<<37 pub function (d: Document) as_bool(n: i32): Option[boolean]>>

<<38 function __json_t_elements(d: Document, n: i32): JsonValue[]>>

<<39 pub function get[T: FromJson](obj: JsonValue, key: string): Option[T]>>

<<42 function __json_number_i64(s: string): Option[i64]>>

<<43 pub function get_array(obj: JsonValue, key: string): Option[JsonValue[]]>>

<<44 function __json_ptr_unescape(tok: string): string>>

<<45 pub function pointer(doc: JsonValue, path: string): Option[JsonValue]>>

<<46 pub trait Json>>

<<47 impl[T: Json] Json for T[]>>

<<Optional JSON values>>

<<48 pub trait FromJson>>


<<49 pub function kind(v: JsonValue): string>>

<<50 impl FromJson for i32>>

<<51 impl FromJson for boolean>>

<<52 pub function decode[T: FromJson](text: string): Result[T, JsonError]>>

<<53 pub(package) function from_json_payload(v: JsonValue): JsonValue>>
<<typed decode errors>>
<<array and optional decoding>>

<<cmp impls>>
```

### `dependencies 1`

```fern
<<dependencies 1>>=
// This module encodes and decodes JSON values.
import "std/result";
import "core/map";
import "std/string";
import "std/i32";
import "std/i64";
import "std/u32";
import "std/u64";
// Float `to_string` for the `impl Json for f32 / f64` serialisers.
import "std/f32";
import "std/f64";
import "core/error";
import "core/cmp";
```

### `2 pub enum JsonValue`

```fern
<<2 pub enum JsonValue>>=
pub enum JsonValue {
  JNull,
  JBool(boolean),
  JNumber(string),
  JString(string),
  JArray(JsonValue[]),
  JObject(JsonObject),
}

pub struct JsonObject { names: string[], items: JsonValue[], index: i32[] }

const JSON_LINEAR_MAX: i32 = 8;
```

### `3 pub function object(): JsonObject`

```fern
<<3 pub function object(): JsonObject>>=
pub function object(): JsonObject {
  return JsonObject { names: [], items: [], index: [] };
}

// A repeated key retains its first position and last value.
pub function from(pairs: (string, JsonValue)[]): JsonObject {
  let keys: string[] = [];
  let values: JsonValue[] = [];
  for pair in pairs {
    keys = keys.append(pair.0);
    values = values.append(pair.1);
  }
  return object_of(keys, values);
}

pub function object_of(keys: string[], values: JsonValue[]): JsonObject {
  let n = keys.len();
  if (n <= JSON_LINEAR_MAX) {
    let i = 1;
    while (i < n) {
      if (__json_linear_find(keys, i, keys[i]) >= 0) {
        return __json_dedupe(keys, values, i, []);
      }
      i += 1;
    }
    return JsonObject { names: keys, items: values, index: [] };
  }
  let index = __json_index_new(n);
  let seed = __map_hash_seed();
  let i = 0;
  while (i < n) {
    let slot = __json_index_slot(index, keys, keys[i], seed);
    if (index[slot] != 0) {
      return __json_dedupe(keys, values, i, index);
    }
    index = index.with(slot, i + 1);
    i += 1;
  }
  return JsonObject { names: keys, items: values, index: index };
}
```

### `4 function __json_dedupe(keys: string[], values: JsonValue[], first: i32, index: i32[]): JsonObject`

```fern
<<4 function __json_dedupe(keys: string[], values: JsonValue[], first: i32, index: i32[]): JsonObject>>=
function __json_dedupe(keys: string[], values: JsonValue[], first: i32, index: i32[]): JsonObject {
  // The prefix already contains distinct keys. Keep its index if it fits
  // that prefix, since a large input can repeat just a handful of names.
  if (first <= JSON_LINEAR_MAX) {
    index = [];
  } else if (index.len() / 4 >= first) {
    index = __json_index_of(keys, first);
  }
  let o = JsonObject { names: keys.take(first), items: values.take(first), index: index };
  let i = first;
  while (i < keys.len()) {
    o = o.insert(keys[i], values[i]);
    i += 1;
  }
  return o;
}

function __json_linear_find(keys: string[], n: i32, key: string): i32 {
  let i = 0;
  while (i < n) {
    if (keys[i] == key) {
      return i;
    }
    i += 1;
  }
  return -1;
}

function __json_index_new(n: i32): i32[] {
  let cap = 16;
  while (cap < 2 * n) {
    cap *= 2;
  }
  return __alloc_i32(cap);
}

function __json_index_slot(index: i32[], keys: string[], key: string, seed: i32): i32 {
  let mask = index.len() - 1;
  let h = __map_str_hash(key, seed) & mask;
  while (true) {
    let at = index[h];
    if (at == 0 || keys[at - 1] == key) {
      return h;
    }
    h = h + 1 & mask;
  }
}

function __json_index_of(keys: string[], n: i32): i32[] {
  let index = __json_index_new(n);
  let seed = __map_hash_seed();
  let i = 0;
  while (i < n) {
    index = index.with(__json_index_slot(index, keys, keys[i], seed), i + 1);
    i += 1;
  }
  return index;
}
```

### `5 pub function (o: JsonObject) index_of(key: string): Option[i32]`

```fern
<<5 pub function (o: JsonObject) index_of(key: string): Option[i32]>>=
pub function (o: JsonObject) index_of(key: string): Option[i32] {
  let at = __json_member_at(o, key);
  if (at < 0) {
    return None;
  }
  return Some(at);
}
```

### `6 function __json_member_at(o: JsonObject, key: string): i32`

```fern
<<6 function __json_member_at(o: JsonObject, key: string): i32>>=
function __json_member_at(o: JsonObject, key: string): i32 {
  if (o.index.len() == 0) {
    return __json_linear_find(o.names, o.names.len(), key);
  }
  return o.index[__json_index_slot(o.index, o.names, key, __map_hash_seed())] - 1;
}
```

### `7 pub function (o: JsonObject) len(): i32`

```fern
<<7 pub function (o: JsonObject) len(): i32>>=
pub function (o: JsonObject) len(): i32 {
  return o.names.len();
}

pub function (o: JsonObject) is_empty(): boolean {
  return o.names.len() == 0;
}

pub function (o: JsonObject) contains(key: string): boolean {
  return __json_member_at(o, key) >= 0;
}

pub function (o: JsonObject) get(key: string): Option[JsonValue] {
  let at = __json_member_at(o, key);
  if (at < 0) {
    return None;
  }
  return Some(o.items[at]);
}

pub function (o: JsonObject) get_or(key: string, fallback: JsonValue): JsonValue {
  let at = __json_member_at(o, key);
  if (at < 0) {
    return fallback;
  }
  return o.items[at];
}

pub function (o: JsonObject) insert(key: string, value: JsonValue): JsonObject {
  let at = __json_member_at(o, key);
  if (at >= 0) {
    return JsonObject { ...o, items: o.items.with(at, value) };
  }
  let n = o.names.len();
  let keys = o.names.append(key);
  let values = o.items.append(value);
  let index = o.index;
  if (n + 1 > JSON_LINEAR_MAX) {
    if (2 * (n + 1) > index.len()) {
      index = __json_index_of(keys, n + 1);
    } else {
      index = index.with(__json_index_slot(index, keys, key, __map_hash_seed()), n + 1);
    }
  }
  return JsonObject { names: keys, items: values, index: index };
}

pub function (o: JsonObject) remove(key: string): JsonObject {
  let at = __json_member_at(o, key);
  if (at < 0) {
    return o;
  }
  let keys: string[] = [];
  let values: JsonValue[] = [];
  let i = 0;
  while (i < o.names.len()) {
    if (i != at) {
      keys = keys.append(o.names[i]);
      values = values.append(o.items[i]);
    }
    i += 1;
  }
  return object_of(keys, values);
}

pub function (o: JsonObject) update(key: string, init: JsonValue, f: (JsonValue) => JsonValue): JsonObject {
  let v = f(o.get_or(key, init));
  return o.insert(key, v);
}

pub function (o: JsonObject) merge(other: JsonObject): JsonObject {
  let out = o;
  let i = 0;
  while (i < other.names.len()) {
    out = out.insert(other.names[i], other.items[i]);
    i += 1;
  }
  return out;
}

pub function (o: JsonObject) keys(): string[] {
  return o.names;
}

pub function (o: JsonObject) values(): JsonValue[] {
  return o.items;
}

pub function (o: JsonObject) entries(): (string, JsonValue)[] {
  let out: (string, JsonValue)[] = [];
  let i = 0;
  while (i < o.names.len()) {
    out = out.append((o.names[i], o.items[i]));
    i += 1;
  }
  return out;
}

pub function (o: JsonObject) filter(pred: (string, JsonValue) => boolean): JsonObject {
  let keys: string[] = [];
  let values: JsonValue[] = [];
  let i = 0;
  while (i < o.names.len()) {
    if (pred(o.names[i], o.items[i])) {
      keys = keys.append(o.names[i]);
      values = values.append(o.items[i]);
    }
    i += 1;
  }
  return object_of(keys, values);
}

pub function (o: JsonObject) fold[A](init: A, f: (A, string, JsonValue) => A): A {
  let acc = init;
  let i = 0;
  while (i < o.names.len()) {
    acc = f(acc, o.names[i], o.items[i]);
    i += 1;
  }
  return acc;
}

pub function (o: JsonObject) map_values(f: (JsonValue) => JsonValue): JsonObject {
  let values: JsonValue[] = [];
  let i = 0;
  while (i < o.items.len()) {
    values = values.append(f(o.items[i]));
    i += 1;
  }
  return JsonObject { ...o, items: values };
}
```

### `8 pub function (o: JsonObject) for_each(f: (string, JsonValue)`

```fern
<<8 pub function (o: JsonObject) for_each(f: (string, JsonValue)>>=
pub function (o: JsonObject) for_each(f: (string, JsonValue) => void): void {
  let i = 0;
  while (i < o.names.len()) {
    f(o.names[i], o.items[i]);
    i += 1;
  }
}
```

### `9 function __json_hex_lower(d: i32): i32`

```fern
<<9 function __json_hex_lower(d: i32): i32>>=
function __json_hex_lower(d: i32): i32 {
  if (d < 10) {
    return d + 48;
  }
  return d + 87;
}
```

### `10 const JSON_ESCAPES: u8[]`

```fern
<<10 const JSON_ESCAPES: u8[]>>=
const JSON_ESCAPES: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  0u8, 0u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8,
];
```

### `11 pub function escape(s: string): string`

```fern
<<11 pub function escape(s: string): string>>=
pub function escape(s: string): string {
  let n = s.len();
  let i = __scan_set(s, 0, JSON_ESCAPES);
  if (i == n) {
    return s;
  }
  let total = n;
  while (i < n) {
    total = total + __json_escape_width(s[i] as i32) - 1;
    i = __scan_set(s, i + 1, JSON_ESCAPES);
  }
  let buf = __alloc_u8(total);
  let pos = 0;
  let from = 0;
  while (from < n) {
    let stop = __scan_set(s, from, JSON_ESCAPES);
    while (from < stop) {
      buf = buf.with(pos, s[from] as u8);
      pos += 1;
      from += 1;
    }
    if (stop < n) {
      buf = __json_put_escape(buf, pos, s[stop] as i32);
      pos += __json_escape_width(s[stop] as i32);
      from = stop + 1;
    }
  }
  unsafe {
    return string_from_bytes_unchecked(buf);
  }
}
```

### `12 function __json_escape_width(b: i32): i32`

```fern
<<12 function __json_escape_width(b: i32): i32>>=
function __json_escape_width(b: i32): i32 {
  if (b == 34 || b == 92 || b == 10 || b == 13 || b == 9) {
    return 2;
  }
  return 6;
}

function __json_put_escape(buf: u8[], pos: i32, b: i32): u8[] {
  let out = buf.with(pos, 92 as u8);
  if (b == 34 || b == 92) {
    return out.with(pos + 1, b as u8);
  }
  if (b == 10) {
    return out.with(pos + 1, 110 as u8);
  }
  if (b == 13) {
    return out.with(pos + 1, 114 as u8);
  }
  if (b == 9) {
    return out.with(pos + 1, 116 as u8);
  }
  out = out.with(pos + 1, 117 as u8);
  out = out.with(pos + 2, 48 as u8);
  out = out.with(pos + 3, 48 as u8);
  out = out.with(pos + 4, __json_hex_lower(b >> 4 & 15) as u8);
  return out.with(pos + 5, __json_hex_lower(b & 15) as u8);
}
```

### `13 pub function encode(v: JsonValue): string`

```fern
<<13 pub function encode(v: JsonValue): string>>=
pub function encode(v: JsonValue): string {
  let buf: u8[] = [];
  let i = 0;
  match (v) {
    JNull => {
      return "null";
    },
    JBool(b) => {
      if (b) {
        return "true";
      }
      return "false";
    },
    JNumber(s) => {
      return s;
    },
    JString(s) => {
      return "\"" + escape(s) + "\"";
    },
    JArray(arr) => {
      buf = buf.append(91 as u8);
      let n = arr.len();
      while (i < n) {
        if (i > 0) {
          buf = buf.append(44 as u8);
        }
        let enc = encode(arr[i]);
        let el = enc.len();
        let k = 0;
        while (k < el) {
          buf = buf.append(enc[k] as u8);
          k += 1;
        }
        i += 1;
      }
      buf = buf.append(93 as u8);
      unsafe {
        return string_from_bytes_unchecked(buf);
      }
    },
    JObject(o) => {
      buf = buf.append(123 as u8);
      let mi = 0;
      while (mi < o.names.len()) {
        if (mi > 0) {
          buf = buf.append(44 as u8);
        }
        buf = buf.append(34 as u8);
        let ek = escape(o.names[mi]);
        let ekl = ek.len();
        let kk = 0;
        while (kk < ekl) {
          buf = buf.append(ek[kk] as u8);
          kk += 1;
        }
        buf = buf.append(34 as u8);
        buf = buf.append(58 as u8);
        let ev = encode(o.items[mi]);
        let evl = ev.len();
        let vk = 0;
        while (vk < evl) {
          buf = buf.append(ev[vk] as u8);
          vk += 1;
        }
        mi += 1;
      }
      buf = buf.append(125 as u8);
      unsafe {
        return string_from_bytes_unchecked(buf);
      }
    }
  }
}
```

### `14 function __json_spaces(n: i32): string`

```fern
<<14 function __json_spaces(n: i32): string>>=
function __json_spaces(n: i32): string {
  let b: u8[] = [];
  let i = 0;
  while (i < n) {
    b = b.append(32 as u8);
    i += 1;
  }
  unsafe {
    return string_from_bytes_unchecked(b);
  }
}

function __json_append_str(buf: u8[], s: string): u8[] {
  let i = 0;
  let out = buf;
  while (i < s.len()) {
    out = out.append(s[i] as u8);
    i += 1;
  }
  return out;
}

function __json_pretty(v: JsonValue, indent: i32, depth: i32): string {
  match (v) {
    JNull => {
      return "null";
    },
    JBool(b) => {
      if (b) {
        return "true";
      }
      return "false";
    },
    JNumber(s) => {
      return s;
    },
    JString(s) => {
      return "\"" + escape(s) + "\"";
    },
    JArray(arr) => {
      let n = arr.len();
      if (n == 0) {
        return "[]";
      }
      let inner = __json_spaces((depth + 1) * indent);
      let close = __json_spaces(depth * indent);
      let buf: u8[] = [];
      buf = buf.append(91 as u8);
      buf = __json_append_str(buf, "\n");
      let i = 0;
      while (i < n) {
        if (i > 0) {
          buf = __json_append_str(buf, ",\n");
        }
        buf = __json_append_str(buf, inner);
        buf = __json_append_str(buf, __json_pretty(arr[i], indent, depth + 1));
        i += 1;
      }
      buf = __json_append_str(buf, "\n");
      buf = __json_append_str(buf, close);
      buf = buf.append(93 as u8);
      unsafe {
        return string_from_bytes_unchecked(buf);
      }
    },
    JObject(o) => {
      if (o.len() == 0) {
        return "{}";
      }
      let inner = __json_spaces((depth + 1) * indent);
      let close = __json_spaces(depth * indent);
      let buf: u8[] = [];
      buf = buf.append(123 as u8);
      buf = __json_append_str(buf, "\n");
      let mi = 0;
      while (mi < o.names.len()) {
        if (mi > 0) {
          buf = __json_append_str(buf, ",\n");
        }
        buf = __json_append_str(buf, inner);
        buf = buf.append(34 as u8);
        buf = __json_append_str(buf, escape(o.names[mi]));
        buf = buf.append(34 as u8);
        buf = __json_append_str(buf, ": ");
        buf = __json_append_str(buf, __json_pretty(o.items[mi], indent, depth + 1));
        mi += 1;
      }
      buf = __json_append_str(buf, "\n");
      buf = __json_append_str(buf, close);
      buf = buf.append(125 as u8);
      unsafe {
        return string_from_bytes_unchecked(buf);
      }
    }
  }
}
```

### `15 pub function encode_pretty(v: JsonValue, indent: i32): string`

```fern
<<15 pub function encode_pretty(v: JsonValue, indent: i32): string>>=
pub function encode_pretty(v: JsonValue, indent: i32): string {
  return __json_pretty(v, indent, 0);
}
```

### `16 const JSON_NOT_WS: u8[]`

```fern
<<16 const JSON_NOT_WS: u8[]>>=
const JSON_NOT_WS: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 0u8, 0u8, 1u8, 1u8, 0u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  0u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
];
```

### `17 function __json_ws(s: string, i: i32): i32`

```fern
<<17 function __json_ws(s: string, i: i32): i32>>=
// JSON whitespace is tab, LF, CR or space (bytes 9, 10, 13 and 32).
// Bound the shift before testing the corresponding bit.
@inline
function __json_is_ws(b: i32): boolean {
  return b <= 32 && (0x100002600u64 >> b as u64 & 1u64) != 0u64;
}

@inline
function __json_ws(s: string, i: i32): i32 {
  if (i < s.len()) {
    let b = s[i] as i32;
    if (__json_is_ws(b)) {
      return __json_ws_run(s, i + 1);
    }
  }
  return i;
}

// The end of a run of whitespace that starts before `i`.
function __json_ws_run(s: string, i: i32): i32 {
  // Most runs are one space, after a colon or a comma.
  if (i < s.len()) {
    let c = s[i] as i32;
    if (!__json_is_ws(c)) {
      return i;
    }
  }
  return __scan_set(s, i, JSON_NOT_WS);
}

function __json_byte(s: string, i: i32): i32 {
  if (i >= s.len()) {
    return 0;
  }
  return s[i] as i32;
}

function __json_fail(at: Cell[i32], pos: i32): void {
  if (at.get() >= 0) {
    at.set(-1 - pos);
  }
}

// Each byte maps to a hexadecimal digit plus one, or zero for an invalid byte.
const JSON_HEX_DIGITS: u8[] = [
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8, 8u8, 9u8, 10u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 11u8, 12u8, 13u8, 14u8, 15u8, 16u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 11u8, 12u8, 13u8, 14u8, 15u8, 16u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
];

function __json_hex_value(c: u8): i32 {
  return JSON_HEX_DIGITS[c as i32] as i32 - 1;
}

function __json_number_end(s: string, start: i32, first: i32): (i32, boolean) {
  let n = s.len();
  // The caller has consumed the sign or the first digit.
  let intStart = if (first == 45) { start + 1 } else { start };
  let i = __scan_set(s, start + 1, JSON_NOT_DIGIT);
  if (i == intStart) {
    return (-1 - i, false);
  }
  if (s[intStart] == 48 && i - intStart > 1) {
    return (-2 - intStart, false);
  }
  let whole = true;
  if (i < n && s[i] == 46) {
    let fracStart = i + 1;
    i = __scan_set(s, fracStart, JSON_NOT_DIGIT);
    if (i == fracStart) {
      return (-1 - i, false);
    }
    whole = false;
  }
  if (i < n && (s[i] | 32u8) == b'e') {
    i += 1;
    if (i < n && (s[i] == 43 || s[i] == 45)) {
      i += 1;
    }
    let expStart = i;
    i = __scan_set(s, expStart, JSON_NOT_DIGIT);
    if (i == expStart) {
      return (-1 - i, false);
    }
    whole = false;
  }
  return (i, whole);
}

function __json_p_number(s: string, start: i32, first: i32, at: Cell[i32]): JsonValue {
  let (end, _) = __json_number_end(s, start, first);
  if (end < 0) {
    __json_fail(at, -1 - end);
    return JNull;
  }
  at.set(end);
  return JNumber(slice_unchecked(s, start, end).to_owned());
}
```

### `18 const JSON_NOT_DIGIT: u8[]`

```fern
<<18 const JSON_NOT_DIGIT: u8[]>>=
const JSON_NOT_DIGIT: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
];
```

### `19 function __json_append_cp(own out: u8[], cp: i32): u8[]`

```fern
<<19 function __json_append_cp(own out: u8[], cp: i32): u8[]>>=
function __json_append_cp(own out: u8[], cp: i32): u8[] {
  if (cp < 128) {
    return out.append(cp as u8);
  }
  if (cp < 2048) {
    out = out.append((cp >> 6 | 192) as u8);
  } else {
    if (cp < 65536) {
      out = out.append((cp >> 12 | 224) as u8);
    } else {
      out = out.append((cp >> 18 | 240) as u8);
      out = out.append((cp >> 12 & 63 | 128) as u8);
    }
    out = out.append((cp >> 6 & 63 | 128) as u8);
  }
  return out.append((cp & 63 | 128) as u8);
}

function __json_p_uhex(s: string, i: i32, at: Cell[i32]): i32 {
  if (i + 4 > s.len()) {
    __json_fail(at, i);
    return -1;
  }
  let u = 0;
  let k = 0;
  while (k < 4) {
    let hv = __json_hex_value(s[i + k]);
    if (hv < 0) {
      __json_fail(at, i + k);
      return -1;
    }
    u = u << 4 | hv;
    k += 1;
  }
  return u;
}
```

### `20 function __json_p_string(s: string, start: i32, at: Cell[i32]): string`

```fern
<<20 function __json_p_string(s: string, start: i32, at: Cell[i32]): string>>=
function __json_p_string(s: string, start: i32, at: Cell[i32]): string {
  if (__json_byte(s, start) != 34) {
    __json_fail(at, start);
    return "";
  }
  let i = start + 1;
  let plain = __scan_set(s, i, JSON_STRING_STOPS);
  if (plain < s.len() && s[plain] == 34) {
    at.set(plain + 1);
    return slice_unchecked(s, i, plain).to_owned();
  }
  if (plain == s.len() || s[plain] != 92) {
    __json_fail(at, plain);
    return "";
  }
  let out: u8[] = [];
  let prefix = plain - i;
  if (prefix <= 16) {
    out = __json_append_run(out, s, i, plain);
  } else {
    out = __bytes_into(__alloc_u8(prefix), 0, s.as_bytes(), i, prefix);
  }
  i = plain;
  let n = s.len();
  let b = 0;
  while (true) {
    b = __json_byte(s, i);
    if (b < 32) {
      __json_fail(at, i);
      return "";
    }
    if (b == 34) {
      at.set(i + 1);
      unsafe {
        return string_from_bytes_unchecked(out);
      }
    }
    if (b == 92) {
      i += 1;
      let esc = __json_byte(s, i);
      if (esc == 117) {
        i += 1;
        let u = __json_p_uhex(s, i, at);
        if (u < 0) {
          return "";
        }
        i += 4;
        let cp1 = 65533;
        if (u >= 55296 && u <= 56319) {
          if (i + 6 > n
            || s[i] != 92
            || s[i + 1] != 117) {
            cp1 = 65533;
          } else {
            i += 2;
            let low = __json_p_uhex(s, i, at);
            if (low < 0) {
              return "";
            }
            i += 4;
            if (low < 56320 || low > 57343) {
              cp1 = 65533;
              i -= 6;
            } else {
              cp1 = 65536
                + (u - 55296 << 10)
                + (low - 56320);
            }
          }
        } else if (u >= 56320 && u <= 57343) {
          cp1 = 65533;
        } else {
          cp1 = u;
        }
        out = __json_append_cp(out, cp1);
      } else {
        let ch = __json_short_escape(esc);
        if (ch == 0u8) {
          __json_fail(at, i);
          return "";
        }
        out = out.append(ch);
        i += 1;
      }
    } else {
      let stop = __scan_set(s, i, JSON_STRING_STOPS);
      if (stop - i > 16 && stop < n && s[stop] == 34) {
        at.set(stop + 1);
        unsafe {
          return string_from_bytes_unchecked(out) + slice_unchecked(s, i, stop);
        }
      }
      out = __json_append_run(out, s, i, stop);
      i = stop;
    }
  }
}
```

### `21 const JSON_STRING_STOPS: u8[]`

```fern
<<21 const JSON_STRING_STOPS: u8[]>>=
const JSON_STRING_STOPS: u8[] = [
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8, 1u8,
  0u8, 0u8, 1u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 1u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
];
```

### `22 function __json_append_run(out: u8[], s: string, from: i32, stop: i32): u8[]`

```fern
<<22 function __json_append_run(out: u8[], s: string, from: i32, stop: i32): u8[]>>=
function __json_append_run(out: u8[], s: string, from: i32, stop: i32): u8[] {
  let acc = out;
  let i = from;
  while (i < stop) {
    acc = acc.append(s[i] as u8);
    i += 1;
  }
  return acc;
}

function __json_p_array(s: string, start: i32, at: Cell[i32], depth: i32): JsonValue {
  let i = __json_ws(s, start + 1);
  if (__json_byte(s, i) == 93) {
    at.set(i + 1);
    let empty: JsonValue[] = [];
    return JArray(empty);
  }
  let arr: JsonValue[] = [];
  while (true) {
    let elem = __json_p_value(s, i, at, depth);
    i = at.get();
    if (i < 0) {
      return JNull;
    }
    arr = arr.append(elem);
    let b = __json_byte(s, i);
    if (b <= 32) {
      i = __json_ws(s, i);
      b = __json_byte(s, i);
    }
    if (b == 44) {
      i += 1;
      continue;
    }
    if (b == 93) {
      at.set(i + 1);
      return JArray(arr);
    }
    __json_fail(at, i);
    return JNull;
  }
}

function __json_p_object(s: string, start: i32, at: Cell[i32], depth: i32): JsonValue {
  let i = __json_ws(s, start + 1);
  if (__json_byte(s, i) == 125) {
    at.set(i + 1);
    return JObject(object());
  }
  let keys: string[] = [];
  let values: JsonValue[] = [];
  while (true) {
    let key = __json_p_string(s, i, at);
    i = at.get();
    if (i < 0) {
      return JNull;
    }
    i = __json_ws(s, i);
    if (__json_byte(s, i) != 58) {
      __json_fail(at, i);
      return JNull;
    }
    let val = __json_p_value(s, i + 1, at, depth);
    i = at.get();
    if (i < 0) {
      return JNull;
    }
    keys = keys.append(key);
    values = values.append(val);
    let b = __json_byte(s, i);
    if (b <= 32) {
      i = __json_ws(s, i);
      b = __json_byte(s, i);
    }
    if (b == 44) {
      i = __json_ws(s, i + 1);
      continue;
    }
    if (b == 125) {
      at.set(i + 1);
      return JObject(object_of(keys, values));
    }
    __json_fail(at, i);
    return JNull;
  }
}

function __json_p_value(s: string, start: i32, at: Cell[i32], depth: i32): JsonValue {
  let i = __json_ws(s, start);
  let b = __json_byte(s, i);
  if (b == 34) {
    let str = __json_p_string(s, i, at);
    if (at.get() < 0) {
      return JNull;
    }
    return JString(str);
  }
  if (b == 45 || b >= 48 && b <= 57) {
    return __json_p_number(s, i, b, at);
  }
  if (b == 91 || b == 123) {
    if (depth >= 128) {
      __json_fail(at, i);
      return JNull;
    }
    if (b == 91) {
      return __json_p_array(s, i, at, depth + 1);
    }
    return __json_p_object(s, i, at, depth + 1);
  }
  if (b == 110 && __json_word(s, i, "null")) {
    at.set(i + 4);
    return JNull;
  }
  if (b == 116 && __json_word(s, i, "true")) {
    at.set(i + 4);
    return JBool(true);
  }
  if (b == 102 && __json_word(s, i, "false")) {
    at.set(i + 5);
    return JBool(false);
  }
  __json_fail(at, i);
  return JNull;
}
```

### `23 function __json_word(s: string, i: i32, word: string): boolean`

```fern
<<23 function __json_word(s: string, i: i32, word: string): boolean>>=
function __json_word(s: string, i: i32, word: string): boolean {
  if (i + word.len() > s.len()) {
    return false;
  }
  let k = 1;
  while (k < word.len()) {
    if (s[i + k] != word[k]) {
      return false;
    }
    k += 1;
  }
  return true;
}

function __json_line_col(s: string, off: i32): (i32, i32) {
  let stop = off.max(0).min(s.len());
  let lines = __count_byte(slice_unchecked(s, 0, stop), 10);
  if (lines == 0) {
    return (1, stop + 1);
  }
  let newline = __rmemchr(s, 10, stop - 1);
  return (lines + 1, stop - newline);
}
```

### `24 pub struct JsonError`

```fern
<<24 pub struct JsonError>>=
@derive(cmp.Eq, cmp.Hash)
pub struct JsonError {
  message: string,
  offset: i32,
  line: i32,
  col: i32,
}
```

### `25 pub function (e: JsonError) message(): string`

```fern
<<25 pub function (e: JsonError) message(): string>>=
pub function (e: JsonError) message(): string {
  return e.to_string();
}
```

### `26 impl error.Error for JsonError`

```fern
<<26 impl error.Error for JsonError>>=
impl error.Error for JsonError {}

impl cmp.Display for JsonError {}
```

### `27 pub function (e: JsonError) to_string(): string`

```fern
<<27 pub function (e: JsonError) to_string(): string>>=
pub function (e: JsonError) to_string(): string {
  if (e.offset < 0) {
    return e.message;
  }
  return e.line.to_string() + ":" + e.col.to_string() + ": " + e.message;
}
```

### `28 function __json_message(s: string, off: i32): string`

```fern
<<28 function __json_message(s: string, off: i32): string>>=
function __json_message(s: string, off: i32): string {
  if (off >= s.len()) {
    return "unexpected end of input";
  }
  let b = s[off] as i32;
  if (b < 32) {
    return "unexpected control byte in input";
  }
  if (b < 128) {
    unsafe {
      return "unexpected byte '" + string_from_bytes_unchecked([s[off]]) + "'";
    }
  }
  return "unexpected byte '\\x" + b.to_hex().pad_start(2, '0') + "'";
}
```


### `30 pub struct Document`

```fern
<<30 pub struct Document>>=
pub struct Document { text: string, tape: u64[] }

const JSON_T_NULL: i32 = 1;

const JSON_T_TRUE: i32 = 2;

const JSON_T_FALSE: i32 = 3;

const JSON_T_NUMBER: i32 = 4;

const JSON_T_STRING: i32 = 5;

const JSON_T_ARRAY: i32 = 6;

const JSON_T_OBJECT: i32 = 7;
```

### `31 function __json_t_word(kind: i32, flags: i32, a: i32): u64`

```fern
<<31 function __json_t_word(kind: i32, flags: i32, a: i32): u64>>=
function __json_t_word(kind: i32, flags: i32, a: i32): u64 {
  return kind as u64 << 56 as u64 | flags as u64 << 32 as u64 | (a as u32) as u64;
}

function __json_t_node(own tape: u64[], kind: i32, flags: i32, a: i32, b: i32): u64[] {
  return tape.append(__json_t_word(kind, flags, a)).append((b as u32) as u64);
}

function __json_t_close(own tape: u64[], node: i32, kind: i32, count: i32): u64[] {
  let next = tape.len() / 2;
  return tape.with(2 * node, __json_t_word(kind, 0, next)).with(2 * node + 1, (count as u32) as u64);
}

function __json_string_end(s: string, plain: i32): i32 {
  let i = plain;
  while (true) {
    let b = __json_byte(s, i);
    if (b == 34) {
      return i + 1;
    }
    if (b == 92) {
      i = __json_escape_end(s, i + 1);
    } else if (b < 32) {
      return -1 - i;
    } else {
      i = __scan_set(s, i, JSON_STRING_STOPS);
    }
    if (i < 0) {
      return i;
    }
  }
}

// Indexed by the ASCII byte following a backslash. Zero denotes an invalid
// short escape; the Unicode escape is handled separately by both parsers.
const JSON_SHORT_ESCAPES: u8[] = [
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 34u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 47u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 92u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 8u8, 0u8, 0u8, 0u8, 12u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 10u8, 0u8,
  0u8, 0u8, 13u8, 0u8, 9u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
  0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8,
];

function __json_short_escape(esc: i32): u8 {
  return JSON_SHORT_ESCAPES[(esc as u8) as i32];
}

function __json_escape_end(s: string, i: i32): i32 {
  let esc = __json_byte(s, i);
  if (__json_short_escape(esc) != 0u8) {
    return i + 1;
  }
  if (esc != 117) {
    return -1 - i;
  }
  let h = i + 1;
  if (h + 4 > s.len()) {
    return -1 - h;
  }
  let k = 0;
  while (k < 4) {
    if (__json_hex_value(s[h + k]) < 0) {
      return -1 - (h + k);
    }
    k += 1;
  }
  return h + 4;
}

function __json_t_scalar(s: string, i: i32, b: i32, own tape: u64[]): (u64[], i32) {
  if (b == 34) {
    return __json_t_string(s, i, tape);
  }
  if (b == 45 || b >= 48 && b <= 57) {
    let (end, whole) = __json_number_end(s, i, b);
    if (end < 0) {
      return (tape, end);
    }
    let flag = 0;
    if (whole) {
      flag = 1;
    }
    return (__json_t_node(tape, JSON_T_NUMBER, flag, i, end), end);
  }
  return __json_t_literal(s, i, b, tape);
}

function __json_t_string(s: string, i: i32, own tape: u64[]): (u64[], i32) {
  let plain = __scan_set(s, i + 1, JSON_STRING_STOPS);
  if (plain < s.len() && s[plain] == 34) {
    return (__json_t_node(tape, JSON_T_STRING, 0, i + 1, plain), plain + 1);
  }
  let end = __json_string_end(s, plain);
  if (end < 0) {
    return (tape, end);
  }
  return (__json_t_node(tape, JSON_T_STRING, 1, i + 1, end - 1), end);
}

function __json_t_literal(s: string, i: i32, b: i32, own tape: u64[]): (u64[], i32) {
  if (b == 110 && __json_word(s, i, "null")) {
    return (__json_t_node(tape, JSON_T_NULL, 0, 0, 0), i + 4);
  }
  if (b == 116 && __json_word(s, i, "true")) {
    return (__json_t_node(tape, JSON_T_TRUE, 0, 0, 0), i + 4);
  }
  if (b == 102 && __json_word(s, i, "false")) {
    return (__json_t_node(tape, JSON_T_FALSE, 0, 0, 0), i + 5);
  }
  return (tape, -1 - i);
}

function __json_t_key(s: string, i: i32, own tape: u64[]): (u64[], i32) {
  if (__json_byte(s, i) != 34) {
    return (tape, -1 - i);
  }
  let (t, end) = __json_t_string(s, i, tape);
  if (end < 0) {
    return (t, end);
  }
  // Check the adjacent colon and the single-whitespace case before a run scan.
  let b = __json_byte(s, end);
  if (b == 58) {
    return (t, end + 1);
  }
  if (!__json_is_ws(b)) {
    return (t, -1 - end);
  }
  if (__json_byte(s, end + 1) == 58) {
    return (t, end + 2);
  }
  let k = __scan_set(s, end + 1, JSON_NOT_WS);
  if (__json_byte(s, k) != 58) {
    return (t, -1 - k);
  }
  return (t, k + 1);
}

function __json_t_kind(tape: u64[], node: i32): i32 {
  return (tape[2 * node] >> 56 as u64) as i32;
}
```

### `32 function __json_t_value(s: string, i: i32, own tape: u64[], depth: i32): (u64[], i32)`

```fern
<<32 function __json_t_value(s: string, i: i32, own tape: u64[], depth: i32): (u64[], i32)>>=
function __json_t_value(s: string, i: i32, own tape: u64[], depth: i32): (u64[], i32) {
  let b = __json_byte(s, i);
  if (b != 91 && b != 123) {
    return __json_t_scalar(s, i, b, tape);
  }
  if (depth >= 128) {
    return (tape, -1 - i);
  }
  if (b == 91) {
    return __json_t_array(s, i, tape, depth + 1);
  }
  return __json_t_object(s, i, tape, depth + 1);
}

function __json_t_array(s: string, start: i32, own tape: u64[], depth: i32): (u64[], i32) {
  let node = tape.len() / 2;
  tape = __json_t_node(tape, JSON_T_ARRAY, 0, 0, 0);
  let i = __json_ws(s, start + 1);
  let count = 0;
  if (__json_byte(s, i) == 93) {
    return (__json_t_close(tape, node, JSON_T_ARRAY, 0), i + 1);
  }
  while (true) {
    let (t, end) = __json_t_value(s, i, tape, depth);
    tape = t;
    if (end < 0) {
      return (tape, end);
    }
    count += 1;
    i = end;
    if (__json_byte(s, i) != 44) {
      i = __json_ws(s, end);
      let b = __json_byte(s, i);
      if (b == 93) {
        return (__json_t_close(tape, node, JSON_T_ARRAY, count), i + 1);
      }
      if (b != 44) {
        return (tape, -1 - i);
      }
    }
    i = __json_ws(s, i + 1);
  }
}

function __json_t_object(s: string, start: i32, own tape: u64[], depth: i32): (u64[], i32) {
  let node = tape.len() / 2;
  tape = __json_t_node(tape, JSON_T_OBJECT, 0, 0, 0);
  let i = __json_ws(s, start + 1);
  let count = 0;
  if (__json_byte(s, i) == 125) {
    return (__json_t_close(tape, node, JSON_T_OBJECT, 0), i + 1);
  }
  while (true) {
    let (t, at) = __json_t_key(s, i, tape);
    tape = t;
    if (at < 0) {
      return (tape, at);
    }
    let (t2, end) = __json_t_value(s, __json_ws(s, at), tape, depth);
    tape = t2;
    if (end < 0) {
      return (tape, end);
    }
    count += 1;
    i = end;
    if (__json_byte(s, i) != 44) {
      i = __json_ws(s, end);
      let b = __json_byte(s, i);
      if (b == 125) {
        return (__json_t_close(tape, node, JSON_T_OBJECT, count), i + 1);
      }
      if (b != 44) {
        return (tape, -1 - i);
      }
    }
    i = __json_ws(s, i + 1);
  }
}
```

### `33 pub function parse_document(s: string): Result[Document, JsonError]`

```fern
<<33 pub function parse_document(s: string): Result[Document, JsonError]>>=
pub function parse_document(s: string): Result[Document, JsonError] {
  return parse_document_with_depth(s, 128);
}

// parse_document_with_depth is parse_document with a lower depth limit.
// The rule for depth is that of parse_with_depth.
pub function parse_document_with_depth(s: string, depth: i32): Result[Document, JsonError] {
  let empty: u64[] = [];
  let (tape, end) = __json_t_value(s, __json_ws(s, 0), empty, __json_start_depth(depth));
  let fail = -1 - end;
  if (end >= 0) {
    fail = __json_ws(s, end);
    if (fail == s.len()) {
      return Ok(Document { text: s, tape: tape });
    }
  }
  let (ln, cl) = __json_line_col(s, fail);
  if (end >= 0) {
    return Err(JsonError { message: "trailing content after the top-level value", offset: fail, line: ln, col: cl });
  }
  return Err(JsonError { message: __json_message(s, fail), offset: fail, line: ln, col: cl });
}
```

### `34 function __json_t_a(d: Document, n: i32): i32`

```fern
<<34 function __json_t_a(d: Document, n: i32): i32>>=
function __json_t_a(d: Document, n: i32): i32 {
  return (d.tape[2 * n] & 4294967295u64) as i32;
}

function __json_t_b(d: Document, n: i32): i32 {
  return d.tape[2 * n + 1] as i32;
}

function __json_t_flag(d: Document, n: i32): boolean {
  return (d.tape[2 * n] >> 32u64 & 1u64) == 1u64;
}

function __json_t_after(d: Document, n: i32): i32 {
  let k = __json_t_kind(d.tape, n);
  if (k == JSON_T_ARRAY || k == JSON_T_OBJECT) {
    return __json_t_a(d, n);
  }
  return n + 1;
}
```

### `35 pub function (d: Document) root(): i32`

```fern
<<35 pub function (d: Document) root(): i32>>=
pub function (d: Document) root(): i32 {
  return 0;
}

pub function (d: Document) is_null(n: i32): boolean {
  return __json_t_kind(d.tape, n) == JSON_T_NULL;
}

pub function (d: Document) is_bool(n: i32): boolean {
  let k = __json_t_kind(d.tape, n);
  return k == JSON_T_TRUE || k == JSON_T_FALSE;
}

pub function (d: Document) is_number(n: i32): boolean {
  return __json_t_kind(d.tape, n) == JSON_T_NUMBER;
}

pub function (d: Document) is_string(n: i32): boolean {
  return __json_t_kind(d.tape, n) == JSON_T_STRING;
}

pub function (d: Document) is_array(n: i32): boolean {
  return __json_t_kind(d.tape, n) == JSON_T_ARRAY;
}

pub function (d: Document) is_object(n: i32): boolean {
  return __json_t_kind(d.tape, n) == JSON_T_OBJECT;
}

pub function (d: Document) len(n: i32): i32 {
  let k = __json_t_kind(d.tape, n);
  if (k == JSON_T_ARRAY || k == JSON_T_OBJECT) {
    return __json_t_b(d, n);
  }
  return 0;
}

function __json_t_cursor(index: i32): Option[i32] {
  if (index < 0) {
    return None;
  }
  return Some(index);
}

pub function (d: Document) first(n: i32): Option[i32] {
  return __json_t_cursor(__json_t_first(d, n));
}

pub function (d: Document) next(parent: i32, c: i32): Option[i32] {
  return __json_t_cursor(__json_t_next(d, parent, c));
}

function __json_t_first(d: Document, n: i32): i32 {
  if (d.len(n) == 0) {
    return -1;
  }
  return n + 1;
}

function __json_t_next(d: Document, parent: i32, c: i32): i32 {
  let after = __json_t_after(d, c);
  if (__json_t_kind(d.tape, parent) == JSON_T_OBJECT) {
    after = __json_t_after(d, after);
  }
  if (after >= __json_t_a(d, parent)) {
    return -1;
  }
  return after;
}

pub function (d: Document) value(key: i32): i32 {
  return key + 1;
}

pub function (d: Document) at(n: i32, k: i32): Option[i32] {
  if (__json_t_kind(d.tape, n) != JSON_T_ARRAY || k < 0 || k >= __json_t_b(d, n)) {
    return None;
  }
  let c = n + 1;
  let j = 0;
  while (j < k) {
    c = __json_t_after(d, c);
    j += 1;
  }
  return Some(c);
}

pub function (d: Document) get(n: i32, key: string): Option[i32] {
  if (__json_t_kind(d.tape, n) != JSON_T_OBJECT) {
    return None;
  }
  let found = -1;
  let c = __json_t_first(d, n);
  while (c >= 0) {
    if (__json_t_key_is(d, c, key)) {
      found = c + 1;
    }
    c = __json_t_next(d, n, c);
  }
  if (found < 0) {
    return None;
  }
  return Some(found);
}
```

### `36 function __json_t_key_is(d: Document, k: i32, key: string): boolean`

```fern
<<36 function __json_t_key_is(d: Document, k: i32, key: string): boolean>>=
function __json_t_key_is(d: Document, k: i32, key: string): boolean {
  if (__json_t_flag(d, k)) {
    return __json_t_decode(d, k) == key;
  }
  let a = __json_t_a(d, k);
  let b = __json_t_b(d, k);
  return b - a == key.len() && slice_unchecked(d.text, a, b) == key;
}

function __json_t_slice(d: Document, n: i32): string {
  return slice_unchecked(d.text, __json_t_a(d, n), __json_t_b(d, n)).to_owned();
}

function __json_t_text(d: Document, n: i32): string {
  if (__json_t_flag(d, n)) {
    return __json_t_decode(d, n);
  }
  return __json_t_slice(d, n);
}

function __json_t_decode(d: Document, n: i32): string {
  return __json_p_string(d.text, __json_t_a(d, n) - 1, cell_new(0));
}
```

### `37 pub function (d: Document) as_bool(n: i32): Option[boolean]`

```fern
<<37 pub function (d: Document) as_bool(n: i32): Option[boolean]>>=
pub function (d: Document) as_bool(n: i32): Option[boolean] {
  let k = __json_t_kind(d.tape, n);
  if (k == JSON_T_TRUE) {
    return Some(true);
  }
  if (k == JSON_T_FALSE) {
    return Some(false);
  }
  return None;
}

pub function (d: Document) as_string(n: i32): Option[string] {
  if (__json_t_kind(d.tape, n) != JSON_T_STRING) {
    return None;
  }
  return Some(__json_t_text(d, n));
}

pub function (d: Document) number_text(n: i32): Option[string] {
  if (__json_t_kind(d.tape, n) != JSON_T_NUMBER) {
    return None;
  }
  return Some(__json_t_slice(d, n));
}

pub function (d: Document) as_f64(n: i32): Option[f64] {
  if (__json_t_kind(d.tape, n) != JSON_T_NUMBER) {
    return None;
  }
  return f64.parse_f64(slice_unchecked(d.text, __json_t_a(d, n), __json_t_b(d, n))).ok();
}

pub function (d: Document) as_i64(n: i32): Option[i64] {
  if (__json_t_kind(d.tape, n) != JSON_T_NUMBER || !__json_t_flag(d, n)) {
    return None;
  }
  return __json_range_i64(d.text, __json_t_a(d, n), __json_t_b(d, n));
}

pub function (d: Document) to_value(n: i32): JsonValue {
  let k = __json_t_kind(d.tape, n);
  if (k == JSON_T_NULL) {
    return JNull;
  }
  if (k == JSON_T_TRUE || k == JSON_T_FALSE) {
    return JBool(k == JSON_T_TRUE);
  }
  if (k == JSON_T_NUMBER) {
    return JNumber(__json_t_slice(d, n));
  }
  if (k == JSON_T_STRING) {
    return JString(__json_t_text(d, n));
  }
  if (k == JSON_T_ARRAY) {
    return JArray(__json_t_elements(d, n));
  }
  return JObject(__json_t_members(d, n));
}
```

### `38 function __json_t_elements(d: Document, n: i32): JsonValue[]`

```fern
<<38 function __json_t_elements(d: Document, n: i32): JsonValue[]>>=
function __json_t_elements(d: Document, n: i32): JsonValue[] {
  let arr: JsonValue[] = [];
  let c = __json_t_first(d, n);
  while (c >= 0) {
    arr = arr.append(d.to_value(c));
    c = __json_t_next(d, n, c);
  }
  return arr;
}

function __json_t_members(d: Document, n: i32): JsonObject {
  let keys: string[] = [];
  let values: JsonValue[] = [];
  let c = __json_t_first(d, n);
  while (c >= 0) {
    keys = keys.append(__json_t_text(d, c));
    values = values.append(d.to_value(c + 1));
    c = __json_t_next(d, n, c);
  }
  return object_of(keys, values);
}
```

### `39 pub function get[T: FromJson](obj: JsonValue, key: string): Option[T]`

```fern
<<39 pub function get[T: FromJson](obj: JsonValue, key: string): Option[T]>>=
// The member of obj that key names, or None when obj is not an object.
function __json_member(obj: JsonValue, key: string): Option[JsonValue] {
  match (obj) {
    JObject(m) => {
      return m.get(key);
    },
    _ => {
      return None;
    }
  }
}

// The member of obj that key names, decoded as T. A member that is
// missing or that T cannot decode gives None.
pub function get[T: FromJson](obj: JsonValue, key: string): Option[T] {
  match (__json_member(obj, key)) {
    Some(v) => {
      return T.from_json_value(v).ok();
    },
    None => {
      return None;
    }
  }
}
```


### `42 function __json_number_i64(s: string): Option[i64]`

```fern
<<42 function __json_number_i64(s: string): Option[i64]>>=
// Accumulates negatively so that -2^63 fits.
function __json_range_i64(s: string, start: i32, end: i32): Option[i64] {
  let i = start;
  let neg = i < end && s[i] == 45;
  if (neg) {
    i += 1;
  }
  if (i >= end) {
    return None;
  }
  let acc: i64 = 0;
  let floor: i64 = -922337203685477580;
  while (i < end) {
    let b = s[i] as i32;
    if (b < 48 || b > 57) {
      return None;
    }
    let digit = (b - 48) as i64;
    if (acc < floor || acc == floor && digit > 8) {
      return None;
    }
    acc = acc * 10 - digit;
    i += 1;
  }
  if (neg) {
    return Some(acc);
  }
  if (acc == -9223372036854775807 - 1) {
    return None;
  }
  return Some(-acc);
}
```

### `43 pub function get_array(obj: JsonValue, key: string): Option[JsonValue[]]`

```fern
<<43 pub function get_array(obj: JsonValue, key: string): Option[JsonValue[]]>>=
pub function get_array(obj: JsonValue, key: string): Option[JsonValue[]] {
  match (__json_member(obj, key)) {
    Some(v) => {
      match (v) {
        JArray(arr) => {
          return Some(arr);
        },
        _ => {
          return None;
        }
      }
    },
    None => {
      return None;
    }
  }
}

pub function get_object(obj: JsonValue, key: string): Option[JsonValue] {
  match (__json_member(obj, key)) {
    Some(v) => {
      match (v) {
        JObject(_) => {
          return Some(v);
        },
        _ => {
          return None;
        }
      }
    },
    None => {
      return None;
    }
  }
}
```

### `44 function __json_ptr_unescape(tok: string): string`

```fern
<<44 function __json_ptr_unescape(tok: string): string>>=
function __json_ptr_unescape(tok: string): string {
  let n = tok.len();
  let has = false;
  let i = 0;
  while (i < n) {
    if (tok[i] == 126) {
      has = true;
      i = n;
    } else {
      i += 1;
    }
  }
  if (!has) {
    return tok;
  }
  let out: u8[] = [];
  i = 0;
  while (i < n) {
    let c = tok[i] as i32;
    if (c == 126 && i + 1 < n) {
      let d = tok[i + 1] as i32;
      if (d == 49) {
        out = out.append(47 as u8);
        i += 2;
      } else if (d == 48) {
        out = out.append(126 as u8);
        i += 2;
      } else {
        out = out.append(tok[i]);
        i += 1;
      }
    } else {
      out = out.append(tok[i]);
      i += 1;
    }
  }
  unsafe {
    return string_from_bytes_unchecked(out);
  }
}

function __json_ptr_index(tok: string): i32 {
  let n = tok.len();
  if (n == 0) {
    return -1;
  }
  if (tok[0] == 48 && n > 1) {
    return -1;
  }
  let acc: i64 = 0;
  let i = 0;
  while (i < n) {
    let b = tok[i] as i32;
    if (b < 48 || b > 57) {
      return -1;
    }
    acc = acc * 10 + (b - 48) as i64;
    if (acc > 2147483647) {
      return -1;
    }
    i += 1;
  }
  return acc as i32;
}
```

### `45 pub function pointer(doc: JsonValue, path: string): Option[JsonValue]`

```fern
<<45 pub function pointer(doc: JsonValue, path: string): Option[JsonValue]>>=
pub function pointer(doc: JsonValue, path: string): Option[JsonValue] {
  let n = path.len();
  if (n == 0) {
    return Some(doc);
  }
  if (path[0] != 47) {
    return None;
  }
  let cur = doc;
  let i = 1;
  while (i <= n) {
    let j = i;
    while (j < n && path[j] != 47) {
      j += 1;
    }
    let tok = __json_ptr_unescape(slice_unchecked(path, i, j));
    match (cur) {
      JObject(m) => {
        match (m.get(tok)) {
          Some(v) => {
            cur = v;
          },
          None => {
            return None;
          }
        }
      },
      JArray(arr) => {
        let idx = __json_ptr_index(tok);
        if (idx < 0 || idx >= arr.len()) {
          return None;
        }
        cur = arr[idx];
      },
      _ => {
        return None;
      }
    }
    i = j + 1;
  }
  return Some(cur);
}

pub function is_null(v: JsonValue): boolean {
  match (v) {
    JNull => {
      return true;
    },
    _ => {
      return false;
    }
  }
}
```

### `46 pub trait Json`

```fern
<<46 pub trait Json>>=
pub trait Json {
  function (self: Self) to_json(): string;
}

impl Json for i32 {
  function (self: i32) to_json(): string {
    return self.to_string();
  }
}

impl Json for i64 {
  function (self: i64) to_json(): string {
    return self.to_string();
  }
}

impl Json for u32 {
  function (self: u32) to_json(): string {
    return self.to_string();
  }
}

impl Json for u64 {
  function (self: u64) to_json(): string {
    return self.to_string();
  }
}

impl Json for boolean {
  function (self: boolean) to_json(): string {
    if (self) {
      return "true";
    }
    return "false";
  }
}

impl Json for f64 {
  function (self: f64) to_json(): string {
    return self.to_string();
  }
}

impl Json for f32 {
  function (self: f32) to_json(): string {
    return self.to_string();
  }
}

impl Json for string {
  function (self: string) to_json(): string {
    return "\"" + escape(self) + "\"";
  }
}
```

### `47 impl[T: Json] Json for T[]`

```fern
<<47 impl[T: Json] Json for T[]>>=
impl[T: Json] Json for T[] {
  function (self: T[]) to_json(): string {
    let out: u8[] = [];
    out = out.append(91 as u8);
    let i = 0;
    while (i < self.len()) {
      if (i > 0) {
        out = out.append(44 as u8);
      }
      let e = self[i].to_json();
      let el = e.len();
      let k = 0;
      while (k < el) {
        out = out.append(e[k] as u8);
        k += 1;
      }
      i += 1;
    }
    out = out.append(93 as u8);
    unsafe {
      return string_from_bytes_unchecked(out);
    }
  }
}
```

### Optional values

An absent value encodes as JSON null. A present value uses the codec of its element type.

```fern
<<Optional JSON values>>=
// An absent value maps to JSON null. Present values keep their own codec.
impl[T: Json] Json for Option[T] {
  function (self: Option[T]) to_json(): string {
    match (self) {
      Some(inner) => {
        return inner.to_json();
      },
      None => {
        return "null";
      }
    }
  }
}
```

### `48 pub trait FromJson`

```fern
<<48 pub trait FromJson>>=
pub trait FromJson {
  function from_json_value(v: JsonValue): Result[Self, JsonError];
}
```

### `49 pub function kind(v: JsonValue): string`

```fern
<<49 pub function kind(v: JsonValue): string>>=
pub function kind(v: JsonValue): string {
  match (v) {
    JNull => {
      return "null";
    },
    JBool(b) => {
      return "a boolean";
    },
    JNumber(s) => {
      return "a number";
    },
    JString(s) => {
      return "a string";
    },
    JArray(xs) => {
      return "an array";
    },
    JObject(m) => {
      return "an object";
    }
  }
}
```

### `50 impl FromJson for i32`

```fern
<<50 impl FromJson for i32>>=
impl FromJson for i32 {
  function from_json_value(v: JsonValue): Result[i32, JsonError] {
    match (v) {
      JNumber(s) => {
        match (i32.parse_i32(s)) {
          Ok(n) => {
            return Ok(n);
          },
          Err(_) => {
            return Err(error("expected an integer in the i32 range, got " + s));
          }
        }
      },
      _ => {
        return Err(error("expected an integer, got " + kind(v)));
      }
    }
  }
}

impl FromJson for i64 {
  function from_json_value(v: JsonValue): Result[i64, JsonError] {
    match (v) {
      JNumber(s) => {
        match (i64.parse_i64(s)) {
          Ok(n) => {
            return Ok(n);
          },
          Err(_) => {
            return Err(error("expected an integer in the i64 range, got " + s));
          }
        }
      },
      _ => {
        return Err(error("expected an integer, got " + kind(v)));
      }
    }
  }
}

impl FromJson for u32 {
  function from_json_value(v: JsonValue): Result[u32, JsonError] {
    match (v) {
      JNumber(s) => {
        match (u32.parse_u32(s)) {
          Ok(n) => {
            return Ok(n);
          },
          Err(_) => {
            return Err(error("expected an integer in the u32 range, got " + s));
          }
        }
      },
      _ => {
        return Err(error("expected an integer, got " + kind(v)));
      }
    }
  }
}

impl FromJson for u64 {
  function from_json_value(v: JsonValue): Result[u64, JsonError] {
    match (v) {
      JNumber(s) => {
        match (u64.parse_u64(s)) {
          Ok(n) => {
            return Ok(n);
          },
          Err(_) => {
            return Err(error("expected an integer in the u64 range, got " + s));
          }
        }
      },
      _ => {
        return Err(error("expected an integer, got " + kind(v)));
      }
    }
  }
}

impl FromJson for f64 {
  function from_json_value(v: JsonValue): Result[f64, JsonError] {
    match (v) {
      JNumber(s) => {
        match (f64.parse_f64(s)) {
          Ok(f) => {
            return Ok(f);
          },
          Err(_) => {
            return Err(error("expected a number, got " + s));
          }
        }
      },
      _ => {
        return Err(error("expected a number, got " + kind(v)));
      }
    }
  }
}

impl FromJson for f32 {
  function from_json_value(v: JsonValue): Result[f32, JsonError] {
    match (v) {
      JNumber(s) => {
        match (f32.parse_f32(s)) {
          Ok(f) => {
            return Ok(f);
          },
          Err(_) => {
            return Err(error("expected a number, got " + s));
          }
        }
      },
      _ => {
        return Err(error("expected a number, got " + kind(v)));
      }
    }
  }
}
```

### `51 impl FromJson for boolean`

```fern
<<51 impl FromJson for boolean>>=
impl FromJson for boolean {
  function from_json_value(v: JsonValue): Result[boolean, JsonError] {
    match (v) {
      JBool(b) => {
        return Ok(b);
      },
      _ => {
        return Err(error("expected a boolean, got " + kind(v)));
      }
    }
  }
}

impl FromJson for JsonValue {
  function from_json_value(v: JsonValue): Result[JsonValue, JsonError] {
    return Ok(v);
  }
}

impl FromJson for string {
  function from_json_value(v: JsonValue): Result[string, JsonError] {
    match (v) {
      JString(s) => {
        return Ok(s);
      },
      _ => {
        return Err(error("expected a string, got " + kind(v)));
      }
    }
  }
}
```

### `52 pub function decode[T: FromJson](text: string): Result[T, JsonError]`

```fern
<<52 pub function decode[T: FromJson](text: string): Result[T, JsonError]>>=
pub function decode[T: FromJson](text: string): Result[T, JsonError] {
  return decode_with_depth(text, 128);
}

// decode_with_depth is decode with a lower depth limit. The rule for depth is
// that of parse_with_depth.
pub function decode_with_depth[T: FromJson](text: string, depth: i32): Result[T, JsonError] {
  match (parse_with_depth(text, depth)) {
    Ok(v) => {
      return T.from_json_value(v);
    },
    Err(e) => {
      return Err(e);
    }
  }
}

pub(package) function from_json_elem[T: FromJson](v: JsonValue): Result[T, JsonError] {
  return T.from_json_value(v);
}

pub(package) function from_json_array[T: FromJson](v: JsonValue): Result[T[], JsonError] {
  match (v) {
    JArray(xs) => {
      let out: T[] = [];
      let i = 0;
      while (i < xs.len()) {
        match (T.from_json_value(xs[i])) {
          Ok(x) => {
            out = out.append(x);
          },
          Err(why) => {
            return Err(from_json_index(i, why));
          }
        }
        i += 1;
      }
      return Ok(out);
    },
    _ => {
      return Err(error("expected an array, got " + kind(v)));
    }
  }
}

pub(package) function from_json_option[T: FromJson](v: Option[JsonValue]): Result[Option[T], JsonError] {
  match (v) {
    Some(jv) => {
      if let JNull = jv {
        return Ok(None);
      }
      match (T.from_json_value(jv)) {
        Ok(x) => {
          return Ok(Some(x));
        },
        Err(why) => {
          return Err(why);
        }
      }
    },
    None => {
      return Ok(None);
    }
  }
}

pub(package) function from_json_field(v: JsonValue, name: string): Result[JsonValue, JsonError] {
  match (v) {
    JObject(m) => {
      match (m.get(name)) {
        Some(fv) => {
          return Ok(fv);
        },
        None => {
          return Err(error("missing field \"" + name + "\""));
        }
      }
    },
    _ => {
      return Err(error("expected an object, got " + kind(v)));
    }
  }
}

pub(package) function from_json_optional_field(v: JsonValue, name: string): Result[Option[JsonValue], JsonError] {
  match (v) {
    JObject(m) => {
      match (m.get(name)) {
        Some(fv) => {
          match (fv) {
            JNull => {
              return Ok(None);
            },
            _ => {
              return Ok(Some(fv));
            }
          }
        },
        None => {
          return Ok(None);
        }
      }
    },
    _ => {
      return Err(error("expected an object, got " + kind(v)));
    }
  }
}

pub(package) function from_json_at(name: string, why: JsonError): JsonError {
  return JsonError { ...why, message: "field \"" + name + "\": " + why.message };
}

pub(package) function from_json_index(i: i32, why: JsonError): JsonError {
  return JsonError { ...why, message: "[" + i.to_string() + "]: " + why.message };
}

pub(package) function from_json_variant(v: JsonValue): Result[string, JsonError] {
  match (v) {
    JString(s) => {
      return Ok(s);
    },
    JObject(m) => {
      if (m.len() != 1) {
        return Err(error("expected an object with one key, got " + m.len().to_string()));
      }
      return Ok(m.names[0]);
    },
    _ => {
      return Err(error("expected a variant name or a one-key object, got " + kind(v)));
    }
  }
}
```

### `53 pub(package) function from_json_payload(v: JsonValue): JsonValue`

```fern
<<53 pub(package) function from_json_payload(v: JsonValue): JsonValue>>=
pub(package) function from_json_payload(v: JsonValue): JsonValue {
  match (v) {
    JObject(m) => {
      if (m.len() == 1) {
        return m.items[0];
      }
    },
    _ => {}
  }
  return JNull;
}

pub(package) function from_json_in(variant: string, why: JsonError): JsonError {
  return JsonError { ...why, message: "variant \"" + variant + "\": " + why.message };
}

pub(package) function from_json_unknown_variant(name: string): JsonError {
  return error("unknown variant \"" + name + "\"");
}

pub(package) function from_json_item(p: JsonValue, i: i32, n: i32): Result[JsonValue, JsonError] {
  if (n == 1) {
    return Ok(p);
  }
  match (p) {
    JArray(xs) => {
      if (xs.len() != n) {
        return Err(error("expected an array of " + n.to_string() + ", got " + xs.len().to_string()));
      }
      return Ok(xs[i]);
    },
    _ => {
      return Err(error("expected an array, got " + kind(p)));
    }
  }
}

pub(package) function from_json_optional_item(p: JsonValue, i: i32, n: i32): Result[Option[JsonValue], JsonError] {
  match (from_json_item(p, i, n)) {
    Ok(x) => {
      match (x) {
        JNull => {
          return Ok(None);
        },
        _ => {
          return Ok(Some(x));
        }
      }
    },
    Err(why) => {
      return Err(why);
    }
  }
}
```

### Typed decode errors

```fern
<<typed decode errors>>=
pub function error(message: string): JsonError {
  return JsonError { message: message, offset: -1, line: 0, col: 0 };
}

pub function parse(s: string): Result[JsonValue, JsonError] {
  return parse_with_depth(s, 128);
}

// The parsers count from this value up to 128, so a lower limit costs nothing.
function __json_start_depth(depth: i32): i32 {
  if (depth < 0) {
    return 128;
  }
  if (depth > 128) {
    return 0;
  }
  return 128 - depth;
}

// parse_with_depth is parse with a lower depth limit. depth is the number of
// arrays and objects that one value can be inside, itself included. With 0,
// only a scalar parses. A value above 128 gives 128: a caller can lower the
// limit of the module and cannot raise it.
pub function parse_with_depth(s: string, depth: i32): Result[JsonValue, JsonError] {
  let at = cell_new(0);
  let v = __json_p_value(s, 0, at, __json_start_depth(depth));
  let end = at.get();
  if (end < 0) {
    let off = -1 - end;
    let (ln, cl) = __json_line_col(s, off);
    return Err(JsonError {
      message: __json_message(s, off),
      offset: off,
      line: ln,
      col: cl,
    });
  }
  end = __json_ws(s, end);
  if (end < s.len()) {
    let (ln2, cl2) = __json_line_col(s, end);
    return Err(JsonError {
      message: "trailing content after the top-level value",
      offset: end,
      line: ln2,
      col: cl2,
    });
  }
  return Ok(v);
}

// parse_at reads one value of `s` that starts at the offset `start`, after
// any white space. It gives the value and the offset just after the value,
// and it does not read the text after the value. A stream of values reads
// one value at a time so.
pub function parse_at(s: string, start: i32): Result[(JsonValue, i32), JsonError] {
  let at = cell_new(start);
  let v = __json_p_value(s, start, at, 0);
  let end = at.get();
  if (end < 0) {
    let off = -1 - end;
    let (ln, cl) = __json_line_col(s, off);
    return Err(JsonError {
      message: __json_message(s, off),
      offset: off,
      line: ln,
      col: cl,
    });
  }
  return Ok((v, end));
}
```

### Array and optional decoding

`decode_array` decodes every array element with `FromJson`.
An invalid element retains its array index in the typed error.
`Option` decodes JSON null as `None` and other values through its element type.

```fern
<<array and optional decoding>>=
pub function decode_array[T: FromJson](text: string): Result[T[], JsonError] {
  return decode_array_with_depth(text, 128);
}

// decode_array_with_depth is decode_array with a lower depth limit. The rule
// for depth is that of parse_with_depth.
pub function decode_array_with_depth[T: FromJson](text: string, depth: i32): Result[T[], JsonError] {
  match (parse_with_depth(text, depth)) {
    Ok(v) => {
      return from_json_array[T](v);
    },
    Err(e) => {
      return Err(e);
    }
  }
}

impl[T: FromJson] FromJson for Option[T] {
  function from_json_value(v: JsonValue): Result[Self, JsonError] {
    match (v) {
      JNull => {
        return Ok(None);
      },
      _ => {
        match (T.from_json_value(v)) {
          Ok(value) => {
            return Ok(Some(value));
          },
          Err(e) => {
            return Err(e);
          }
        }
      }
    }
  }
}
```

### `cmp impls`

Two values are equal when they have the same kind and equal contents. Numbers compare by their text, so `1` and `1.0` are not equal. Objects compare without regard to the order of their members. The text of a value is the compact JSON that `encode` gives.

```fern
<<cmp impls>>=
impl cmp.Eq for JsonValue {
  function (self: JsonValue) eq(other: JsonValue): boolean {
    match (self) {
      JNull => {
        return is_null(other);
      },
      JBool(a) => {
        match (other) {
          JBool(b) => {
            return a == b;
          },
          _ => {
            return false;
          }
        }
      },
      JNumber(a) => {
        match (other) {
          JNumber(b) => {
            return a == b;
          },
          _ => {
            return false;
          }
        }
      },
      JString(a) => {
        match (other) {
          JString(b) => {
            return a == b;
          },
          _ => {
            return false;
          }
        }
      },
      JArray(xs) => {
        match (other) {
          JArray(ys) => {
            return xs == ys;
          },
          _ => {
            return false;
          }
        }
      },
      JObject(a) => {
        match (other) {
          JObject(b) => {
            return a == b;
          },
          _ => {
            return false;
          }
        }
      }
    }
  }
}

impl cmp.Eq for JsonObject {
  function (self: JsonObject) eq(other: JsonObject): boolean {
    if (self.len() != other.len()) {
      return false;
    }
    let i = 0;
    while (i < self.names.len()) {
      match (other.get(self.names[i])) {
        Some(v) => {
          if (v != self.items[i]) {
            return false;
          }
        },
        None => {
          return false;
        }
      }
      i += 1;
    }
    return true;
  }
}

impl cmp.Hash for JsonValue {
  function (self: JsonValue) hash(): i32 {
    match (self) {
      JNull => {
        return 1;
      },
      JBool(b) => {
        if (b) {
          return 3;
        }
        return 2;
      },
      JNumber(s) => {
        return 5 * 31 + s.hash();
      },
      JString(s) => {
        return 7 * 31 + s.hash();
      },
      JArray(xs) => {
        let h = 11;
        let i = 0;
        while (i < xs.len()) {
          h = h * 31 + xs[i].hash();
          i += 1;
        }
        return h;
      },
      JObject(o) => {
        return o.hash();
      }
    }
  }
}

// The sum does not depend on the order of the members, so equal objects give equal hashes.
impl cmp.Hash for JsonObject {
  function (self: JsonObject) hash(): i32 {
    return self.fold(13, (h: i32, k: string, v: JsonValue) => h + (k.hash() * 31 + v.hash()));
  }
}

impl cmp.Display for JsonValue {
  function (self: JsonValue) to_string(): string {
    return encode(self);
  }
}

impl cmp.Display for JsonObject {
  function (self: JsonObject) to_string(): string {
    return encode(JObject(self));
  }
}
```

### is_json_like

```fern
<<json shape predicate>>=
pub function (s: string) is_json_like(): boolean {
  let t = s.trim();
  let n = t.len();
  if (n < 2) {
    return false;
  }
  let first = t[0] as i32;
  let last = t[n - 1] as i32;
  if (first == 123 && last == 125) {
    return true;
  }
  if (first == 91 && last == 93) {
    return true;
  }
  return false;
}
```

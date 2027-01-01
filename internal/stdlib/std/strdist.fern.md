# String edit distance

This module calculates distances between strings.

## Model

Levenshtein distance counts the minimum edits between two strings. Similarity provides a normalized comparison derived from the distance.

`typed` prepares a text that a person typed for a search in many names. `errors` compares it with the start of a name, so it also finds a name that the person did not type to its end. Two letters in the wrong order are one error there, and two edits in `levenshtein`. The state of a comparison is the bits of a few integers (Hyyrö, 2003), so one letter of a name needs only some operations.

## Contracts

`typed` uses the first 62 letters of a text. `errors` reads valid UTF-8, and does not change the case or the accents.

Distance is zero for equal strings. The numeric result measures text difference and does not establish semantic similarity.

## Executable example

```fern test name=std-strdist-example
import "std/strdist";

function main(): i32 {
  if (strdist.levenshtein("kitten", "sitting") != 3 || strdist.levenshtein("a", "a") != 0) { return 1; }
  if strdist.typed("amsterdma").errors("amsterdam centraal".bytes(), 0, 18, 2) != 1 { return 1; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub function levenshtein(a: string, b: string): i32>>

<<typed texts>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module calculates distances between strings.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "std/utf8";
```

### `3 pub function levenshtein(a: string, b: string): i32`

```fern
<<3 pub function levenshtein(a: string, b: string): i32>>=
pub function levenshtein(a: string, b: string): i32 {
  let ca = a.chars();
  let cb = b.chars();
  let n = ca.len();
  let m = cb.len();
  if n == 0 {
    return m;
  }
  if m == 0 {
    return n;
  }
  let prev: i32[] = [];
  let j = 0;
  while j <= m {
    prev = prev.append(j);
    j += 1;
  }
  let i = 1;
  while i <= n {
    let cur: i32[] = [];
    cur = cur.append(i);
    let k = 1;
    while k <= m {
      let cost = 1;
      if ca[i - 1] == cb[k - 1] {
        cost = 0;
      }
      let del = prev[k] + 1;
      let ins = cur[k - 1] + 1;
      let sub = prev[k - 1] + cost;
      let best = del;
      if ins < best {
        best = ins;
      }
      if sub < best {
        best = sub;
      }
      cur = cur.append(best);
      k += 1;
    }
    prev = cur;
    i += 1;
  }
  prev[m]
}

pub function similarity(a: string, b: string): f64 {
  let la = a.codepoint_count();
  let lb = b.codepoint_count();
  let longer = la;
  if lb > longer {
    longer = lb;
  }
  if longer == 0 {
    return 1.0;
  }
  let d = levenshtein(a, b);
  1.0 - d as f64 / (longer as f64)
}
```

### `typed texts`

```fern
<<typed texts>>=
// A text that a person typed, ready for many comparisons. `ascii` has for each
// ASCII byte the places of the letter in the text, one bit a place. `others` and
// `masks` have the same for the other letters. `last` is the bit of the last
// letter.
pub struct Typed { ascii: i64[], others: i32[], masks: i64[], len: i32, last: i64 }

// The most letters of a typed text. The ones after them have no effect.
const __MOST_LETTERS: i32 = 62;

pub function typed(text: string): Typed {
  let ascii: i64[] = [];
  for _ in 0..128 {
    ascii = ascii.append(0i64);
  }
  let (others, masks, len) = ([] as i32[], [] as i64[], 0);
  for c in text.chars() {
    if len == __MOST_LETTERS {
      break;
    }
    let bit = 1i64 << len;
    let n = c as i32;
    len += 1;
    if n < 128 {
      ascii = ascii.with(n, ascii[n] | bit);
      continue;
    }
    let at = __index_of(others, n);
    if at < 0 {
      others = others.append(n);
      masks = masks.append(bit);
    } else {
      masks = masks.with(at, masks[at] | bit);
    }
  }
  Typed { ascii: ascii, others: others, masks: masks, len: len, last: if len == 0 { 0i64 } else { 1i64 << len - 1 } }
}

function __index_of(xs: [i32], x: i32): i32 {
  for k in 0..xs.len() {
    if xs[k] == x {
      return k;
    }
  }
  -1
}

// The least number of errors that make the typed text from a start of the bytes
// of `s` from `from` to `to`, or more than `most`. An error is a letter too many,
// a letter that is not there, a wrong letter, or two letters in the wrong order.
pub function (t: Typed) errors(s: [u8], from: i32, to: i32, most: i32): i32 {
  let (vp, vn, seen, zero) = (-1i64, 0i64, 0i64, 0i64);
  let (now, best) = (t.len, t.len);
  let end = t.len + most;
  let (at, n, strange) = (from, 0, 0);
  while at < to && n < end {
    let b = s[at] as i32;
    let here = 0i64;
    if b < 128 {
      here = t.ascii[b];
      at += 1;
    } else {
      let size = if b >= 240 { 4 } else if b >= 224 { 3 } else { 2 };
      let c = b & (if size == 2 { 31 } else if size == 3 { 15 } else { 7 });
      for k in 1..size {
        c = c << 6 | (if at + k < to { s[at + k] as i32 & 63 } else { 0 });
      }
      at += size;
      let k = __index_of(t.others, c);
      here = if k < 0 { 0i64 } else { t.masks[k] };
    }
    n += 1;
    // Each letter that the typed text does not have is an error.
    if here == 0i64 {
      strange += 1;
      if strange > most {
        break;
      }
    }
    let swapped = (~zero & here) << 1 & seen;
    zero = (here & vp) + vp ^ vp | here | vn | swapped;
    let hp = vn | ~(zero | vp);
    let hn = zero & vp;
    if (hp & t.last) != 0i64 {
      now += 1;
    }
    if (hn & t.last) != 0i64 {
      now -= 1;
    }
    best = if now < best { now } else { best };
    let up = hp << 1 | 1i64;
    vp = hn << 1 | ~(zero | up);
    vn = up & zero;
    seen = here;
  }
  best
}
```

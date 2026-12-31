# Shell-style pattern matches

This module compares strings with shell glob patterns.

## Model

The matcher interprets shell glob syntax against a supplied string. Pattern evaluation does not access the filesystem.

`is_match` reads a pattern each time it runs. In it, `*`, `?` and a class do not match `/`. `**` matches any text, and a backslash is a literal.

`compile` reads a pattern once, with the syntax of the globset crate of ripgrep. ripgrep reads ignore files, `-g` globs and file types with this syntax. The `GlobOptions` select the separator rule, the escapes and the case:

- `?` matches one byte, and `*` matches zero or more bytes. With `literal_separator`, neither matches `/`.
- `**` is recursive only as a whole path component. `**/` at the start matches zero or more directories. `/**` at the end matches what a directory holds. `/**/` matches one `/` or more directories. Elsewhere `**` is two `*`.
- `[a-z]`, `[!a-z]` and `[^a-z]` are classes. A `]` or a `-` first in a class is a literal, and so is a `-` last.
- `{a,b}` matches `a` or `b`. Groups do not nest, and an empty choice does not match.
- With `backslash_escape`, `\` makes the next character a literal.
- With `case_insensitive`, ASCII letters match in either case.

A compiled glob tests a literal pattern, a base name, or the suffix of a base name with one comparison. It tests other patterns with an automaton of the pattern. Its time is linear in the length of the text.

## Contracts

A match tests the pattern against the complete input. Callers that require filesystem expansion must enumerate paths separately.

`compile` returns a `GlobError` for a class or a group that is not closed, for a `}` with no group open, and for nested groups. The groups of one glob can give 4096 combinations at most, and `compile` returns a `GlobError` for more. It also returns one for a range whose end is before its start, and for a `\` at the end. Its `message` is that of ripgrep.

## Executable example

```fern test name=std-glob-example
import "std/glob";

function main(): i32 {
  if (!glob.is_match("*.fern", "main.fern")) { return 1; }
  if (glob.is_match("a?c", "ac")) { return 2; }
  let opts = glob.GlobOptions { literal_separator: true, backslash_escape: true, case_insensitive: false };
  let Ok(g) = glob.compile("**/*.{rs,c}", opts) else { return 3; };
  if (!g.matches("src/main.rs") || g.matches("src/main.h")) { return 4; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<2 function __glob_class(p: string, start: i32, ch: i32): (bool, i32)>>

<<3 pub function is_match(pattern: string, text: string): bool>>

<<4 pub function compile(pattern: string, opts: GlobOptions): Result[Glob, GlobError]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module compares strings with shell glob patterns.
import "core/cmp";
import "core/error";
import "std/array";
import "std/option";
import "std/u8";
import "std/utf8";
```

### `2 function __glob_class(p: string, start: i32, ch: i32): (bool, i32)`

```fern
<<2 function __glob_class(p: string, start: i32, ch: i32): (bool, i32)>>=
function __glob_class(p: string, start: i32, ch: i32): (bool, i32) {
  let i = start + 1;
  let negate = false;
  if i < p.len() && (p[i] == 33 || p[i] == 94) {
    negate = true;
    i += 1;
  }
  let matched = false;
  let first = true;
  while i < p.len() && (p[i] != 93 || first) {
    first = false;
    if i + 2 < p.len() && p[i + 1] == 45 && p[i + 2] != 93 {
      if ch >= p[i] as i32 && ch <= p[i + 2] as i32 {
        matched = true;
      }
      i += 3;
    } else {
      if ch == p[i] as i32 {
        matched = true;
      }
      i += 1;
    }
  }
  let next = i;
  if i < p.len() {
    next = i + 1;
  }
  if negate {
    return (!matched, next);
  }
  return (matched, next);
}

// Each step maps the text positions that the pattern so far can reach
// to the positions after one more pattern token.
function __glob_match(p: string, t: string): bool {
  let cur: bool[] = [true];
  for k in 0..t.len() {
    cur = cur.append(false);
  }
  let pi = 0;
  while pi < p.len() {
    let pc = p[pi] as i32;
    if pc == 42 && pi + 1 < p.len() && p[pi + 1] == 42 {
      while pi < p.len() && p[pi] == 42 {
        pi += 1;
      }
      let slash = pi < p.len() && p[pi] == 47;
      cur = __glob_globstar(cur, t, slash);
      if slash {
        pi += 1;
      }
    } else if pc == 42 {
      cur = __glob_star(cur, t);
      pi += 1;
    } else {
      cur = __glob_one(cur, p, pi, t);
      pi = pi + 1;
      if pc == 91 {
        pi = __glob_class(p, pi - 1, 0).1;
      }
    }
    if !__glob_any(cur) {
      return false;
    }
  }
  return cur[t.len()];
}

function __glob_any(cur: bool[]): bool {
  for v in cur {
    if v {
      return true;
    }
  }
  return false;
}

function __glob_globstar(cur: bool[], t: string, slash: bool): bool[] {
  let next: bool[] = [];
  let seen = false;
  for k in 0..cur.len() {
    if slash {
      next = next.append(cur[k] || seen && t[k - 1] == 47);
    } else {
      next = next.append(cur[k] || seen);
    }
    seen = seen || cur[k];
  }
  return next;
}

function __glob_star(cur: bool[], t: string): bool[] {
  let next: bool[] = [];
  let carry = false;
  for k in 0..cur.len() {
    let v = cur[k] || carry;
    carry = v && k < t.len() && t[k] != 47;
    next = next.append(v);
  }
  return next;
}

function __glob_one(cur: bool[], p: string, pi: i32, t: string): bool[] {
  let pc = p[pi] as i32;
  let next: bool[] = [false];
  for k in 0..t.len() {
    let ch = t[k] as i32;
    if !cur[k] {
      next = next.append(false);
    } else if pc == 63 {
      next = next.append(ch != 47);
    } else if pc == 91 {
      next = next.append(ch != 47 && __glob_class(p, pi, ch).0);
    } else {
      next = next.append(ch == pc);
    }
  }
  return next;
}
```

### `3 pub function is_match(pattern: string, text: string): bool`

```fern
<<3 pub function is_match(pattern: string, text: string): bool>>=
pub function is_match(pattern: string, text: string): bool {
  return __glob_match(pattern, text);
}
```

### `4 pub function compile(pattern: string, opts: GlobOptions): Result[Glob, GlobError]`

```fern
<<4 pub function compile(pattern: string, opts: GlobOptions): Result[Glob, GlobError]>>=
// The options of a compiled glob. With `literal_separator`, `*`, `?` and
// `[...]` do not match `/`. With `backslash_escape`, `\` makes the next
// character a literal. With `case_insensitive`, ASCII letters match in
// either case.
pub struct GlobOptions {
  literal_separator: bool,
  backslash_escape: bool,
  case_insensitive: bool,
}

// A glob that does not compile: the glob and the reason.
pub struct GlobError { glob: string, reason: string }

pub function (e: GlobError) message(): string {
  return f"error parsing glob '{e.glob}': {e.reason}";
}

pub function (e: GlobError) to_string(): string {
  return e.message();
}

impl error.Error for GlobError {}

impl cmp.Display for GlobError {}

// A compiled glob. It matches when one of its variants matches. A variant is
// the glob with one choice for each `{a,b}` group.
pub struct Glob { variants: GlobVariant[], classes: u8[], fold: bool, sep: bool }

// One variant: a literal test, or the states of an automaton. The literals are
// a whole path, a base name, the end of a base name, and the end of a path
// that has no `/`.
enum GlobVariant { Exact(string), Basename(string), BasenameSuffix(string), NameSuffix(string), States(Automaton) }

// One token of a parsed glob. `Class` has the index of a class, and `Group`
// the index of a `{a,b}` group. `Prefix` is `**/` at the start, `Suffix` is
// `/**` at the end, and `Middle` is `/**/`.
@derive(cmp.Eq)
enum GlobTok { Byte(u8), AnyByte, Class(i32), Star, Prefix, Suffix, Middle, Group(i32) }

// One state of an automaton. A recursive token has two states, and its loop
// comes right after its start.
@derive(cmp.Eq)
enum GlobState { TakeByte, TakeAny, TakeClass, StarLoop, PrefixStart, PrefixLoop, SuffixStart, SuffixLoop, MiddleStart, MiddleLoop, Everything, End }

// `args[i]` is the byte of a `TakeByte` at `states[i]`, or the index of the
// class of a `TakeClass`. The states have no payload, so that an array of them
// has no block for each state.
struct Automaton { states: GlobState[], args: i32[] }

// The parse state: the token lists (the glob, then each open alternative),
// the closed groups, the class tables, and the offset of the next byte.
struct GlobParse { stack: GlobTok[][], groups: GlobTok[][][], classes: u8[], at: i32 }

function __glob_err(pattern: string, reason: string): GlobError {
  return GlobError { glob: pattern, reason: reason };
}

function __glob_top(p: GlobParse): GlobTok[] {
  return p.stack[p.stack.len() - 1];
}

// `p` with `tok` at the end of the last token list, after the `n` bytes that
// the token has in the glob.
function __glob_push(own p: GlobParse, tok: GlobTok, n: i32): GlobParse {
  let k = p.stack.len() - 1;
  return GlobParse { ...p, stack: p.stack.with(k, p.stack[k].append(tok)), at: p.at + n };
}

function __glob_stars(own p: GlobParse): GlobParse {
  return __glob_push(__glob_push(p, Star, 1), Star, 1);
}

// `**` at `p.at`. As in the globset crate, `**` is recursive only as a whole
// path component. Elsewhere it is two `*`.
function __glob_double_star(own p: GlobParse, pattern: string): GlobParse {
  let after = p.at + 2;
  let peek = if after < pattern.len() { Some(pattern[after]) } else { None };
  if __glob_top(p).len() == 0 {
    return __glob_leading_stars(p, peek);
  }
  let grouped = p.stack.len() >= 2;
  if p.at == 0 || !__glob_after_component(pattern[p.at - 1], grouped) {
    return __glob_stars(p);
  }
  let suffix = __glob_before_end(peek, grouped);
  if !suffix && peek != Some(b'/') {
    return __glob_stars(p);
  }
  let n = if peek == Some(b'/') { 3 } else { 2 };
  return __glob_recursive_token(p, suffix, n);
}

// Whether `**` follows a `/`, or a `{` or a `,` of a group.
function __glob_after_component(prev: u8, grouped: bool): bool {
  return prev == b'/' || grouped && (prev == b',' || prev == b'{');
}

// Whether `**` ends the glob, or a choice of a group.
function __glob_before_end(peek: Option[u8], grouped: bool): bool {
  return match peek {
    None => true,
    Some(b) => grouped && (b == b',' || b == b'}'),
  };
}

// `**` at the start of the glob or of a choice: a recursive prefix when a
// `/` or the end follows it.
function __glob_leading_stars(own p: GlobParse, peek: Option[u8]): GlobParse {
  return match peek {
    None => __glob_push(p, Prefix, 2),
    Some(b'/') => __glob_push(p, Prefix, 3),
    Some(_) => __glob_stars(p),
  };
}

// The `/` token before `**` becomes a recursive suffix or a recursive
// middle. A recursive token before it stays.
function __glob_recursive_token(own p: GlobParse, suffix: bool, n: i32): GlobParse {
  let top = __glob_top(p);
  let last = top[top.len() - 1];
  let q = GlobParse { ...p, stack: p.stack.with(p.stack.len() - 1, top.take(top.len() - 1)) };
  return __glob_push(q, match last {
    Prefix | Suffix => last,
    _ => if suffix { Suffix } else { Middle },
  }, n);
}

function __glob_star_at(own p: GlobParse, pattern: string): GlobParse {
  if p.at + 1 < pattern.len() && pattern[p.at + 1] == b'*' {
    return __glob_double_star(p, pattern);
  }
  return __glob_push(p, Star, 1);
}

function __glob_char_end(pattern: string, at: i32): i32 {
  if pattern[at] < 128 {
    return at + 1;
  }
  let Some(decoded) = utf8.decode_at(pattern, at) else {
    return at + 1;
  };
  return at + decoded.1;
}

// Globset orders the endpoints as characters, then emits a byte regex.
// For a multi-byte endpoint only its byte next to the dash participates
// in the byte range. Its other bytes are single class members.
function __glob_add_range(ranges: (u8, u8)[], pattern: string, lo: i32, hi: i32): (u8, u8)[] {
  let last = __glob_char_end(pattern, lo) - 1;
  for i in lo..last {
    ranges = ranges.append((pattern[i], pattern[i]));
  }
  if hi == lo {
    return ranges.append((pattern[last], pattern[last]));
  }
  ranges = ranges.append((pattern[last], pattern[hi]));
  for i in hi + 1..__glob_char_end(pattern, hi) {
    ranges = ranges.append((pattern[i], pattern[i]));
  }
  return ranges;
}

// The ranges of the class that starts at `[` at `start`, the two bounds of
// each, and the offset after the `]`. As in the globset crate, a `]` or a
// `-` first is a literal, and so is a `-` last.
function __glob_ranges(pattern: string, start: i32): Result[((u8, u8)[], i32), GlobError] {
  let at = start;
  let ranges: (u8, u8)[] = [];
  // The offsets of the two bounds of the last range.
  let open: Option[(i32, i32)] = None;
  let in_range = false;
  while at < pattern.len() {
    let pos = at;
    let c = pattern[pos];
    at = __glob_char_end(pattern, pos);
    let Some((lo, hi)) = open else {
      open = Some((pos, pos));
      continue;
    };
    if c == b']' {
      ranges = __glob_add_range(ranges, pattern, lo, hi);
      if in_range {
        ranges = ranges.append((b'-', b'-'));
      }
      return Ok((ranges, at));
    }
    if in_range {
      let lower = slice_unchecked(pattern, lo, __glob_char_end(pattern, lo));
      let upper = slice_unchecked(pattern, pos, at);
      if upper < lower {
        return Err(__glob_err(pattern, f"invalid range; '{lower}' > '{upper}'"));
      }
      open = Some((lo, if lower == upper { lo } else { pos }));
      in_range = false;
    } else if c == b'-' {
      in_range = true;
    } else {
      ranges = __glob_add_range(ranges, pattern, lo, hi);
      open = Some((pos, pos));
    }
  }
  return Err(__glob_err(pattern, "unclosed character class; missing ']'"));
}

// A class from the `[` at `p.at`, added as a table of 256 bytes.
function __glob_class_at(own p: GlobParse, pattern: string, fold: bool): Result[GlobParse, GlobError] {
  let at = p.at + 1;
  let negated = at < pattern.len() && (pattern[at] == b'!' || pattern[at] == b'^');
  if negated {
    at += 1;
  }
  let (ranges, next) = __glob_ranges(pattern, at)?;
  let in_class: u8 = if negated { 0 } else { 1 };
  let table = __alloc_u8(256);
  if negated {
    for b in 0..256 {
      table = table.with(b, 1);
    }
  }
  for (lo, hi) in ranges {
    for b in lo as i32..hi as i32 + 1 {
      table = table.with(b, in_class);
      if fold {
        let byte = b as u8;
        table = table.with(byte.to_ascii_lower() as i32, in_class).with(byte.to_ascii_upper() as i32, in_class);
      }
    }
  }
  let index = p.classes.len() / 256;
  return Ok(__glob_push(GlobParse { ...p, classes: p.classes.concat(table), at: next }, Class(index), 0));
}

// A `}`: the open alternatives become one group.
function __glob_close_group(own p: GlobParse, pattern: string): Result[GlobParse, GlobError] {
  if p.stack.len() <= 1 {
    return Err(__glob_err(pattern, "unopened alternate group; use '[}]' to match an unopened alternate group"));
  }
  let alts: GlobTok[][] = [];
  for k in 1..p.stack.len() {
    if p.stack[k].len() > 0 {
      alts = alts.append(p.stack[k]);
    }
  }
  let index = p.groups.len();
  return Ok(__glob_push(GlobParse { ...p, stack: [p.stack[0]], groups: p.groups.append(alts) }, Group(index), 1));
}

function __glob_escape_at(own p: GlobParse, pattern: string, opts: GlobOptions): Result[GlobParse, GlobError] {
  if !opts.backslash_escape {
    return Ok(__glob_push(p, Byte(b'\\'), 1));
  }
  if p.at + 1 >= pattern.len() {
    return Err(__glob_err(pattern, "dangling '\\'"));
  }
  let escaped = pattern[p.at + 1];
  return Ok(__glob_push(p, Byte(escaped), 2));
}

function __glob_open(own p: GlobParse, pattern: string): Result[GlobParse, GlobError] {
  if p.stack.len() > 1 {
    return Err(__glob_err(pattern, "nested alternate groups are not allowed"));
  }
  let empty: GlobTok[] = [];
  return Ok(GlobParse { ...p, stack: p.stack.append(empty), at: p.at + 1 });
}

function __glob_comma(own p: GlobParse): GlobParse {
  if p.stack.len() <= 1 {
    return __glob_push(p, Byte(b','), 1);
  }
  let empty: GlobTok[] = [];
  return GlobParse { ...p, stack: p.stack.append(empty), at: p.at + 1 };
}

// One step of the parse at `p.at`.
function __glob_step(own p: GlobParse, pattern: string, opts: GlobOptions): Result[GlobParse, GlobError] {
  let c = pattern[p.at];
  return match c {
    b'?' => Ok(__glob_push(p, AnyByte, 1)),
    b'*' => Ok(__glob_star_at(p, pattern)),
    b'[' => __glob_class_at(p, pattern, opts.case_insensitive),
    b'{' => __glob_open(p, pattern),
    b'}' => __glob_close_group(p, pattern),
    b',' => Ok(__glob_comma(p)),
    b'\\' => __glob_escape_at(p, pattern, opts),
    _ => Ok(__glob_push(p, Byte(c), 1)),
  };
}

// The most variants of one glob. Each group multiplies the count, so a
// pattern of 24 groups of two would have 16777216.
const GLOB_MAX_VARIANTS: i32 = 4096;

// The count of the variants of `tokens`, or None for more than
// GLOB_MAX_VARIANTS.
function __glob_variant_count(tokens: GlobTok[], groups: GlobTok[][][]): Option[i32] {
  let n = 1;
  for t in tokens {
    if let Group(k) = t {
      n *= groups[k].len().max(1);
      if n > GLOB_MAX_VARIANTS {
        return None;
      }
    }
  }
  return Some(n);
}

// The token lists of the `count` variants: one choice for each group, with
// the choices of the first group in order.
function __glob_variants(tokens: GlobTok[], groups: GlobTok[][][], count: i32): GlobTok[][] {
  let out: GlobTok[][] = [];
  for i in 0..count {
    let v: GlobTok[] = [];
    let stride = count;
    for t in tokens {
      let Group(k) = t else {
        v = v.append(t);
        continue;
      };
      let alts = groups[k];
      if alts.len() > 0 {
        stride /= alts.len();
        for a in alts[i / stride % alts.len()] {
          v = v.append(a);
        }
      }
    }
    out = out.append(v);
  }
  return out;
}

// The literal of `tokens` from `from`, or None when a token is not a literal
// or, with `name`, the literal holds a `/`.
function __glob_literal(tokens: GlobTok[], from: i32, name: bool): Option[string] {
  let bytes = __alloc_u8(tokens.len() - from);
  for k in from..tokens.len() {
    let Byte(b) = tokens[k] else {
      return None;
    };
    if name && b == b'/' {
      return None;
    }
    bytes = bytes.with(k - from, b);
  }
  // The bytes are those of the pattern, less the ASCII escapes.
  return Some(unsafe { string_from_bytes_unchecked(bytes) });
}

// The fastest test for one variant. The literal forms are those of the
// globset crate: a whole path, a base name, and a suffix of a base name.
function __glob_variant(tokens: GlobTok[], sep: bool): GlobVariant {
  if let Some(lit) = __glob_literal(tokens, 0, false) {
    return Exact(lit);
  }
  return match __glob_name_form(tokens, sep) {
    Some(v) => v,
    None => States(__glob_states(tokens)),
  };
}

// The variant of `**/lit`, `**/*lit` or `*lit`, or None for other tokens.
function __glob_name_form(tokens: GlobTok[], sep: bool): Option[GlobVariant] {
  if tokens.len() < 2 || tokens[0] != Prefix && !(tokens[0] == Star && sep) {
    return None;
  }
  if tokens[0] == Star {
    return __glob_name(tokens, 1).map((lit: string): GlobVariant => NameSuffix(lit));
  }
  if tokens[1] == Star && sep {
    return __glob_name(tokens, 2).map((lit: string): GlobVariant => BasenameSuffix(lit));
  }
  return __glob_name(tokens, 1).map((lit: string): GlobVariant => Basename(lit));
}

// The literal of `tokens` from `from`, of one byte or more and with no `/`.
function __glob_name(tokens: GlobTok[], from: i32): Option[string] {
  return if tokens.len() > from { __glob_literal(tokens, from, true) } else { None };
}

// The automaton of one variant. A recursive token takes two states.
function __glob_states(tokens: GlobTok[]): Automaton {
  let states: GlobState[] = [];
  let args: i32[] = [];
  for t in tokens {
    let Some((state, arg)) = __glob_state(t) else {
      continue;
    };
    states = states.append(state);
    args = args.append(arg);
    if let Some(next) = __glob_loop(state) {
      states = states.append(next);
      args = args.append(0);
    }
  }
  return Automaton { states: states.append(End), args: args.append(0) };
}

// The first state of a token, and its `args` value, or None for a group.
// __glob_variants leaves no group.
function __glob_state(t: GlobTok): Option[(GlobState, i32)] {
  return match t {
    Byte(b) => Some((TakeByte, b as i32)),
    AnyByte => Some((TakeAny, 0)),
    Class(k) => Some((TakeClass, k)),
    Star => Some((StarLoop, 0)),
    Prefix => Some((PrefixStart, 0)),
    Suffix => Some((SuffixStart, 0)),
    Middle => Some((MiddleStart, 0)),
    Group(_) => None,
  };
}

// The state after the start of a recursive token.
function __glob_loop(s: GlobState): Option[GlobState] {
  return match s {
    PrefixStart => Some(PrefixLoop),
    SuffixStart => Some(SuffixLoop),
    MiddleStart => Some(MiddleLoop),
    _ => None,
  };
}

// Compiles `pattern` with the syntax of the globset crate: `?`, `*`, `**`,
// `[...]`, `{a,b}` and, with `backslash_escape`, `\`.
pub function compile(pattern: string, opts: GlobOptions): Result[Glob, GlobError] {
  let empty: GlobTok[] = [];
  let p = GlobParse { stack: [empty], groups: [], classes: [], at: 0 };
  while p.at < pattern.len() {
    p = __glob_step(p, pattern, opts)?;
  }
  if p.stack.len() > 1 {
    return Err(__glob_err(pattern, "unclosed alternate group; missing '}' (maybe escape '{' with '[{]'?)"));
  }
  // Only a whole recursive prefix matches every path. A prefix left by
  // expanding braces still ends at a component boundary.
  let tokens = p.stack[0];
  if tokens.len() == 1 && tokens[0] == Prefix {
    return Ok(Glob { variants: [States(Automaton { states: [Everything, End], args: [0, 0] })], classes: p.classes, fold: opts.case_insensitive, sep: opts.literal_separator });
  }
  let Some(count) = __glob_variant_count(tokens, p.groups) else {
    return Err(__glob_err(pattern, f"more than {GLOB_MAX_VARIANTS} alternates"));
  };
  let variants: GlobVariant[] = [];
  for v in __glob_variants(tokens, p.groups, count) {
    variants = variants.append(__glob_variant(v, opts.literal_separator));
  }
  return Ok(Glob { variants: variants, classes: p.classes, fold: opts.case_insensitive, sep: opts.literal_separator });
}

function __glob_eq(a: u8, b: u8, fold: bool): bool {
  return a == b || fold && a.to_ascii_lower() == b.to_ascii_lower();
}

// Whether `text` ends with `lit` from `from` on.
function __glob_ends(text: string, from: i32, lit: string, fold: bool): bool {
  let start = text.len() - lit.len();
  if start < from {
    return false;
  }
  for k in 0..lit.len() {
    if !__glob_eq(text[start + k], lit[k], fold) {
      return false;
    }
  }
  return true;
}

function __glob_base(text: string): i32 {
  if text.len() == 0 {
    return 0;
  }
  return __rmemchr(text, 47, text.len() - 1) + 1;
}

function __glob_member(g: Glob, class: i32, b: u8): bool {
  return g.classes[class * 256 + b as i32] == 1;
}

// Whether `?` and `*` take the byte `b`.
function __glob_wild(g: Glob, b: u8): bool {
  return b != (if g.sep { b'/' } else { b'\n' });
}

// The states after byte `b` from the states in `cur`, into `next`.
function __glob_step_states(g: Glob, a: Automaton, cur: u8[], own next: u8[], b: u8): u8[] {
  for i in 0..a.states.len() {
    if cur[i] == 0 {
      continue;
    }
    let rel = __glob_rel(g, a, i, b);
    for k in 0..3 {
      if (rel >> k & 1) == 1 {
        next = next.with(i + k, 1);
      }
    }
  }
  return __glob_closure(a, next);
}

// The move of a `.*`, which does not match a newline, as in the regular
// expressions of the globset crate.
function __glob_not_newline(b: u8): i32 {
  return if b == b'\n' { 0 } else { 1 };
}

// The states that state `i` reaches on byte `b`, as three bits: state i,
// state i + 1 and state i + 2. A scan is in one of the first three kinds of
// state for most bytes.
@inline
function __glob_rel(g: Glob, a: Automaton, i: i32, b: u8): i32 {
  return match a.states[i] {
    TakeByte => if __glob_eq(b, a.args[i] as u8, g.fold) { 2 } else { 0 },
    StarLoop => if __glob_wild(g, b) { 1 } else { 0 },
    PrefixLoop | MiddleLoop => if b == b'/' { 3 } else { __glob_not_newline(b) },
    _ => __glob_rel_other(g, a, i, b),
  };
}

// __glob_rel for the other states.
function __glob_rel_other(g: Glob, a: Automaton, i: i32, b: u8): i32 {
  let s = a.states[i];
  return match s {
    SuffixLoop | Everything => __glob_not_newline(b),
    TakeClass => if __glob_member(g, a.args[i], b) { 2 } else { 0 },
    TakeAny => if __glob_wild(g, b) { 2 } else { 0 },
    _ => if b == b'/' { __glob_start_slash(s) } else if s == PrefixStart { 2 * __glob_not_newline(b) } else { 0 },
  };
}

// The moves of the start of a recursive token on a `/`.
function __glob_start_slash(s: GlobState): i32 {
  return match s {
    PrefixStart | MiddleStart => 6,
    SuffixStart => 2,
    _ => 0,
  };
}

// The state that state `s` at offset 0 reaches with no byte: 1, 2, or 0
// for none.
function __glob_eps(s: GlobState): i32 {
  return match s {
    StarLoop | SuffixLoop | Everything => 1,
    PrefixStart => 2,
    _ => 0,
  };
}

// Adds the states that a state reaches with no byte. Each such move goes
// forward, so one pass in order is enough.
function __glob_closure(a: Automaton, own set: u8[]): u8[] {
  for i in 0..a.states.len() {
    let to = __glob_eps(a.states[i]);
    if set[i] == 1 && to > 0 {
      set = set.with(i + to, 1);
    }
  }
  return set;
}

// The automaton with one byte for each state. It serves an automaton of
// more than 64 states.
function __glob_run(g: Glob, a: Automaton, text: string): bool {
  let n = a.states.len();
  if n <= 64 {
    return __glob_run_bits(g, a, text);
  }
  let cur = __glob_closure(a, __alloc_u8(n).with(0, 1));
  let next = __alloc_u8(n);
  for k in 0..text.len() {
    next = __glob_step_states(g, a, cur, next, text[k]);
    if !__glob_any_u8(next) {
      return false;
    }
    let done = cur;
    cur = next;
    next = done;
    for i in 0..n {
      next = next.with(i, 0);
    }
  }
  return cur[n - 1] == 1;
}

function __glob_any_u8(set: u8[]): bool {
  for x in set {
    if x != 0 {
      return true;
    }
  }
  return false;
}

// The automaton with one bit of a u64 for each state. It allocates nothing,
// and it stops at the first byte that leaves no state.
function __glob_run_bits(g: Glob, a: Automaton, text: string): bool {
  let cur = __glob_close_bits(a, 1u64);
  for k in 0..text.len() {
    let b = text[k];
    let next = 0u64;
    let rest = cur;
    while rest != 0u64 {
      let i = __ctz64(rest);
      rest &= rest - 1u64;
      next |= __glob_rel(g, a, i, b) as u64 << i as u64;
    }
    if next == 0u64 {
      return false;
    }
    cur = __glob_close_bits(a, next);
  }
  return (cur >> (a.states.len() - 1) as u64 & 1u64) == 1u64;
}

// Adds the states that a state reaches with no byte. Each such move goes
// forward, so the loop takes each state once.
function __glob_close_bits(a: Automaton, set0: u64): u64 {
  let set = set0;
  let rest = set0;
  while rest != 0u64 {
    let i = __ctz64(rest);
    rest &= rest - 1u64;
    let to = __glob_eps(a.states[i]);
    let bit = 1u64 << (i + to) as u64;
    if to > 0 && (set & bit) == 0u64 {
      set |= bit;
      rest |= bit;
    }
  }
  return set;
}

function __glob_variant_matches(g: Glob, v: GlobVariant, text: string): bool {
  return match v {
    Exact(lit) => text.len() == lit.len() && __glob_ends(text, 0, lit, g.fold),
    Basename(lit) => text.len() - __glob_base(text) == lit.len() && __glob_ends(text, 0, lit, g.fold),
    BasenameSuffix(lit) => __glob_ends(text, __glob_base(text), lit, g.fold),
    NameSuffix(lit) => __memchr(text, 47, 0) < 0 && __glob_ends(text, 0, lit, g.fold),
    States(a) => __glob_run(g, a, text),
  };
}

// Whether `text`, a whole path, matches the compiled glob.
pub function (g: Glob) matches(text: string): bool {
  for v in g.variants {
    if __glob_variant_matches(g, v, text) {
      return true;
    }
  }
  return false;
}
```

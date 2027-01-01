# Parsing expression grammars

This module evaluates PEG patterns.

## Model

A grammar maps rule names to patterns and names a start rule. A match records its final position and named captures.

## Contracts

Grammar construction checks rule references before evaluation. A missing rule is a `GrammarError` that names it. A failed match records the furthest input position reached by the evaluator. A match that nests too deep stops the parse with a `PegError` whose `too_deep` is true. The limit is 2048 rule references, and less where the stack of the target is small, as on wasm.

A parse keeps the result of each rule at each position. A choice that comes back to a position does not run the rule again, so the time does not double at each level of nesting. A kept result takes memory until the parse ends.

## Executable example

```fern test name=std-peg-example
import "std/peg";

function main(): i32 {
  let version = PSeq([PPlus(peg.digit()), PLit("."), PPlus(peg.digit())]);
  let Ok(m) = peg.parse_pattern(version, "12.5-beta") else { return 1; };
  if (m.pos != 4) { return 2; }
  match (peg.parse_pattern(version, "12-5")) {
    Ok(m) => { return 3; },
    Err(e) => {
      if (e.furthest != 2) { return 4; }
    }
  }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies 2>>

<<3 pub enum Pattern>>

<<4 pub function (e: PegError) to_string(): string>>

<<5 impl error.Error for PegError>>

<<6 pub function (e: PegError) message(): string>>

<<7 struct Search>>

<<8 captures>>

<<9 function __peg_run>>

<<10 function __peg_check_refs(p: Pattern, rules: Map[string, Pattern]): Option[string]>>

<<11 pub function grammar(rules: Map[string, Pattern], start: string): Result[Grammar, GrammarError]>>

<<12 function __peg_result>>

<<13 pub function parse(g: Grammar, input: string): Result[PegMatch, PegError]>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module evaluates PEG patterns.
```

### `dependencies 2`

```fern
<<dependencies 2>>=
import "core/map";
import "core/cmp";
import "core/error";
import "std/utf8";
```

### `3 pub enum Pattern`

```fern
<<3 pub enum Pattern>>=
pub enum Pattern {
  PLit(string),
  PAny,
  PRange(i32, i32),
  PSet(string),
  PNotSet(string),
  PSeq(Pattern[]),
  PChoice(Pattern[]),
  PStar(Pattern),
  PPlus(Pattern),
  POpt(Pattern),
  PNot(Pattern),
  PAnd(Pattern),
  PRef(string),
  PCap(string, Pattern),
  PEof,
}

pub struct Grammar { rules: Map[string, Pattern], start: string }

pub struct PegMatch { pos: i32, caps: Map[string, string] }

pub struct PegError { furthest: i32, too_deep: bool }

pub struct GrammarError { rule: string }
```

### `4 pub function (e: PegError) to_string(): string`

```fern
<<4 pub function (e: PegError) to_string(): string>>=
pub function (e: PegError) to_string(): string {
  e.message()
}
```

### `5 impl error.Error for PegError`

```fern
<<5 impl error.Error for PegError>>=
impl error.Error for PegError {}

impl cmp.Display for PegError {}

impl error.Error for GrammarError {}

impl cmp.Display for GrammarError {}
```

### `6 pub function (e: PegError) message(): string`

```fern
<<6 pub function (e: PegError) message(): string>>=
pub function (e: PegError) message(): string {
  if e.too_deep {
    return "peg: nesting too deep (reached byte " + e.furthest.to_string() + ")";
  }
  "peg: no match (reached byte " + e.furthest.to_string() + ")"
}

pub function (e: GrammarError) message(): string {
  "peg: unknown rule \"" + e.rule + "\""
}

pub function (e: GrammarError) to_string(): string {
  e.message()
}
```

### `7 struct Search`

The results of the rules at one position are a list that starts at `head[pos]`.

A left-recursive call fails while the same rule is active at the same position. A result that depends on such a failure is right only where the same rules are active. The parse keeps it only from the first rule that is active at the position, and only for such a call.

```fern
<<7 struct Search>>=
// A parse reads and writes one Search. results has PEG_ENTRY numbers for each
// entry: the next entry of the position, the state, the end of the match, the
// furthest position and the captures. caps has PEG_NODE numbers for each node.
// Entry 0 and node 0 mean none.
struct Search {
  input: string,
  rules: Map[string, Pattern],
  furthest: Cell[i32],
  // The least position of a left-recursive call since the last reset.
  loop_at: Cell[i32],
  head: Cell[i32[]],
  results: Cell[i32[]],
  rule: Cell[string[]],
  caps: Cell[i32[]],
  cap_name: Cell[string[]],
}

const PEG_ENTRY: i32 = 5;

const PEG_STATE: i32 = 1;

const PEG_END: i32 = 2;

const PEG_FAR: i32 = 3;

const PEG_CAPS: i32 = 4;

// The states of an entry: it has no result, its rule is active, its result is
// good for each call, and its result is good where no rule is active.
const PEG_EMPTY: i32 = 0;

const PEG_ACTIVE: i32 = 1;

const PEG_DONE: i32 = 2;

const PEG_OUTER: i32 = 3;

const PEG_NODE: i32 = 3;

const PEG_NO_LOOP: i32 = 2147483647;

function __peg_search(g: Grammar, input: string): Search {
  Search {
    input: input,
    rules: g.rules,
    furthest: cell_new(0),
    loop_at: cell_new(PEG_NO_LOOP),
    head: cell_new([]),
    results: cell_new([0, PEG_EMPTY, 0, 0, 0]),
    rule: cell_new([""]),
    caps: cell_new([0, 0, 0]),
    cap_name: cell_new([""]),
  }
}

// A cell gives up its array before a write, so the write is in place.
function __peg_add_name(c: Cell[string[]], name: string): i32 {
  let none: string[] = [];
  let names = c.replace(none);
  let n = names.len();
  c.set(names.append(name));
  n
}

function __peg_reach(s: Search, pos: i32): () {
  if pos > s.furthest.get() {
    s.furthest.set(pos);
  }
}

function __peg_loop(s: Search, pos: i32): () {
  if pos < s.loop_at.get() {
    s.loop_at.set(pos);
  }
}

// A match result of -1 is a failure that the caller can backtrack from. -2 is
// the depth limit: it stops the parse, and no pattern can match after it.
function __peg_fail(s: Search, pos: i32): (i32, i32) {
  __peg_reach(s, pos);
  (-1, 0)
}

function __peg_too_deep(s: Search, pos: i32): (i32, i32) {
  __peg_reach(s, pos);
  (-2, 0)
}
```

### `8 captures`

The captures of a match are a graph, because two matches can share the captures of one kept result. A leaf is one capture from `a` to `b`. Any other node is the captures of `a` and then those of `b`.

```fern
<<8 captures>>=
function __peg_node(s: Search, name: string, leaf: bool, a: i32, b: i32): i32 {
  let id = __peg_add_name(s.cap_name, name);
  let none: i32[] = [];
  let caps = s.caps.replace(none);
  s.caps.set(caps.append(if leaf { 1 } else { 0 }).append(a).append(b));
  id
}

function __peg_join(s: Search, a: i32, b: i32): i32 {
  if a == 0 {
    return b;
  }
  if b == 0 {
    return a;
  }
  __peg_node(s, "", false, a, b)
}

// __peg_leaves are the captures under root from left to right, or from right to
// left. A capture that occurs again is there only the first time.
function __peg_leaves(s: Search, root: i32, from_right: bool): i32[] {
  let caps = s.caps.get();
  let seen: bool[] = [];
  for _ in 0..s.cap_name.get().len() {
    seen = seen.append(false);
  }
  let out: i32[] = [];
  let todo: i32[] = [root];
  while todo.len() > 0 {
    let n = todo[todo.len() - 1];
    todo = todo.truncate(todo.len() - 1);
    if n == 0 || seen[n] {
      continue;
    }
    seen = seen.with(n, true);
    let a = caps[n * PEG_NODE + 1];
    let b = caps[n * PEG_NODE + 2];
    if caps[n * PEG_NODE] == 1 {
      out = out.append(n);
    } else if from_right {
      todo = todo.append(a).append(b);
    } else {
      todo = todo.append(b).append(a);
    }
  }
  out
}
```

### `9 function __peg_run`

```fern
<<9 function __peg_run>>=
// __peg_entry is the entry of the rule name at pos, and whether no rule is
// active there.
function __peg_entry(s: Search, name: string, pos: i32): (i32, bool) {
  let none: i32[] = [];
  let head = s.head.replace(none);
  while head.len() <= pos {
    head = head.append(0);
  }
  let first = head[pos];
  let at = 0;
  let outer = true;
  let results = s.results.get();
  let rule = s.rule.get();
  let e = first;
  while e != 0 {
    if results[e * PEG_ENTRY + PEG_STATE] == PEG_ACTIVE {
      outer = false;
    }
    if at == 0 && rule[e] == name {
      at = e;
    }
    e = results[e * PEG_ENTRY];
  }
  s.head.set(head);
  (at, outer)
}

function __peg_add_entry(s: Search, name: string, pos: i32): i32 {
  let at = __peg_add_name(s.rule, name);
  let none: i32[] = [];
  let head = s.head.replace(none);
  let results = s.results.replace(none);
  s.results.set(results.append(head[pos]).append(PEG_EMPTY).append(0).append(0).append(0));
  s.head.set(head.with(pos, at));
  at
}

function __peg_set_state(s: Search, at: i32, state: i32): () {
  let none: i32[] = [];
  let results = s.results.replace(none);
  s.results.set(results.with(at * PEG_ENTRY + PEG_STATE, state));
}

// __peg_keep puts the result of a rule in its entry. state is the state that
// the entry had before the call.
function __peg_keep(s: Search, at: i32, pos: i32, outer: bool, state: i32, r: i32, caps: i32): () {
  // A call at a later position cannot loop to this one.
  let clean = s.loop_at.get() != pos;
  if r == -2 || !clean && !outer {
    __peg_set_state(s, at, state);
    return;
  }
  let none: i32[] = [];
  let b = at * PEG_ENTRY;
  let results = s.results.replace(none);
  let next = results.with(b + PEG_STATE, if clean { PEG_DONE } else { PEG_OUTER });
  s.results.set(next.with(b + PEG_END, r).with(b + PEG_FAR, s.furthest.get()).with(b + PEG_CAPS, caps));
}

function __peg_run(s: Search, p: Pattern, pos: i32, depth: i32, room: i32): (i32, i32) {
  if room <= 0 {
    return __peg_too_deep(s, pos);
  }
  match p {
    PLit(text) => {
      let n = text.len();
      if pos + n > s.input.len() {
        return __peg_fail(s, pos);
      }
      let i = 0;
      while i < n {
        if s.input[pos + i] != text[i] {
          return __peg_fail(s, pos);
        }
        i += 1;
      }
      return (pos + n, 0);
    },
    PAny => {
      if pos >= s.input.len() {
        return __peg_fail(s, pos);
      }
      return (pos + 1, 0);
    },
    PRange(lo, hi) => {
      if pos >= s.input.len() {
        return __peg_fail(s, pos);
      }
      let c = s.input[pos] as i32;
      if c < lo || c > hi {
        return __peg_fail(s, pos);
      }
      return (pos + 1, 0);
    },
    PSet(cs) => {
      if pos >= s.input.len() {
        return __peg_fail(s, pos);
      }
      let c = s.input[pos] as i32;
      let i = 0;
      while i < cs.len() {
        if cs[i] as i32 == c {
          return (pos + 1, 0);
        }
        i += 1;
      }
      return __peg_fail(s, pos);
    },
    PNotSet(cs) => {
      if pos >= s.input.len() {
        return __peg_fail(s, pos);
      }
      let c = s.input[pos] as i32;
      let i = 0;
      while i < cs.len() {
        if cs[i] as i32 == c {
          return __peg_fail(s, pos);
        }
        i += 1;
      }
      return (pos + 1, 0);
    },
    PSeq(ps) => {
      let cur = pos;
      let caps = 0;
      let i = 0;
      while i < ps.len() {
        let (r, c) = __peg_run(s, ps[i], cur, depth, room - 1);
        if r < 0 {
          return (r, 0);
        }
        cur = r;
        caps = __peg_join(s, caps, c);
        i += 1;
      }
      return (cur, caps);
    },
    PChoice(ps) => {
      let i = 0;
      while i < ps.len() {
        let (r, c) = __peg_run(s, ps[i], pos, depth, room - 1);
        if r != -1 {
          return (r, c);
        }
        i += 1;
      }
      return __peg_fail(s, pos);
    },
    PStar(sub) => {
      let cur = pos;
      let caps = 0;
      while true {
        let (r, c) = __peg_run(s, sub, cur, depth, room - 1);
        if r == -2 {
          return (r, 0);
        }
        if r < 0 {
          return (cur, caps);
        }
        caps = __peg_join(s, caps, c);
        if r == cur {
          return (cur, caps);
        }
        cur = r;
      }
    },
    PPlus(sub) => {
      let (first, c) = __peg_run(s, sub, pos, depth, room - 1);
      if first < 0 {
        return (first, 0);
      }
      let (r, rest) = __peg_run(s, PStar(sub), first, depth, room - 1);
      if r < 0 {
        return (r, 0);
      }
      return (r, __peg_join(s, c, rest));
    },
    POpt(sub) => {
      let (r, c) = __peg_run(s, sub, pos, depth, room - 1);
      if r != -1 {
        return (r, c);
      }
      return (pos, 0);
    },
    PNot(sub) => {
      let furthest = s.furthest.get();
      let (r, _) = __peg_run(s, sub, pos, depth, room - 1);
      if r == -2 {
        return (r, 0);
      }
      s.furthest.set(furthest);
      if r >= 0 {
        return __peg_fail(s, pos);
      }
      return (pos, 0);
    },
    PAnd(sub) => {
      let furthest = s.furthest.get();
      let (r, _) = __peg_run(s, sub, pos, depth, room - 1);
      if r < 0 {
        return (r, 0);
      }
      s.furthest.set(furthest);
      return (pos, 0);
    },
    PRef(name) => {
      if depth >= 2048 {
        return __peg_too_deep(s, pos);
      }
      let (at, outer) = __peg_entry(s, name, pos);
      let state = PEG_EMPTY;
      if at != 0 {
        let b = at * PEG_ENTRY;
        state = s.results.get()[b + PEG_STATE];
        if state == PEG_ACTIVE {
          __peg_loop(s, pos);
          return __peg_fail(s, pos);
        }
        if state == PEG_DONE || state == PEG_OUTER && outer {
          __peg_reach(s, s.results.get()[b + PEG_FAR]);
          return (s.results.get()[b + PEG_END], s.results.get()[b + PEG_CAPS]);
        }
      }
      let Some(body) = s.rules.get(name) else {
        return __peg_fail(s, pos);
      };
      if at == 0 {
        at = __peg_add_entry(s, name, pos);
      }
      let furthest = s.furthest.replace(0);
      let loop_at = s.loop_at.replace(PEG_NO_LOOP);
      __peg_set_state(s, at, PEG_ACTIVE);
      let (r, c) = __peg_run(s, body, pos, depth + 1, room - 1);
      __peg_keep(s, at, pos, outer, state, r, c);
      __peg_loop(s, loop_at);
      __peg_reach(s, furthest);
      return (r, c);
    },
    PCap(name, sub) => {
      let (r, c) = __peg_run(s, sub, pos, depth, room - 1);
      if r < 0 {
        return (r, 0);
      }
      return (r, __peg_join(s, c, __peg_node(s, name, true, pos, r)));
    },
    PEof => {
      if pos == s.input.len() {
        return (pos, 0);
      }
      return __peg_fail(s, pos);
    }
  }
}
```

### `10 function __peg_check_refs(p: Pattern, rules: Map[string, Pattern]): Option[string]`

```fern
<<10 function __peg_check_refs(p: Pattern, rules: Map[string, Pattern]): Option[string]>>=
function __peg_check_refs(p: Pattern, rules: Map[string, Pattern]): Option[string] {
  match p {
    PSeq(ps) => {
      return __peg_check_all(ps, rules);
    },
    PChoice(ps) => {
      return __peg_check_all(ps, rules);
    },
    PStar(sub) => {
      return __peg_check_refs(sub, rules);
    },
    PPlus(sub) => {
      return __peg_check_refs(sub, rules);
    },
    POpt(sub) => {
      return __peg_check_refs(sub, rules);
    },
    PNot(sub) => {
      return __peg_check_refs(sub, rules);
    },
    PAnd(sub) => {
      return __peg_check_refs(sub, rules);
    },
    PCap(name, sub) => {
      return __peg_check_refs(sub, rules);
    },
    PRef(name) => {
      if rules.contains(name) {
        return None;
      }
      return Some(name);
    },
    _ => {
      return None;
    }
  }
}

function __peg_check_all(ps: Pattern[], rules: Map[string, Pattern]): Option[string] {
  for p in ps {
    let Some(bad) = __peg_check_refs(p, rules) else {
      continue;
    };
    return Some(bad);
  }
  None
}
```

### `11 pub function grammar(rules: Map[string, Pattern], start: string): Result[Grammar, GrammarError]`

```fern
<<11 pub function grammar(rules: Map[string, Pattern], start: string): Result[Grammar, GrammarError]>>=
pub function grammar(rules: Map[string, Pattern], start: string): Result[Grammar, GrammarError] {
  if !rules.contains(start) {
    return Err(GrammarError { rule: start });
  }
  for name in rules.keys() {
    let Some(p) = rules.get(name) else {
      continue;
    };
    let Some(bad) = __peg_check_refs(p, rules) else {
      continue;
    };
    return Err(GrammarError { rule: bad });
  }
  Ok(Grammar { rules: rules, start: start })
}
```

### `12 function __peg_result`

```fern
<<12 function __peg_result>>=
function __peg_result(s: Search, r: i32, caps: i32): Result[PegMatch, PegError] {
  if r < 0 {
    return Err(PegError { furthest: s.furthest.get(), too_deep: r == -2 });
  }
  let nodes = s.caps.get();
  let names = s.cap_name.get();
  let last: Map[string, i32] = map_new(8);
  for n in __peg_leaves(s, caps, true) {
    let from = nodes[n * PEG_NODE + 1];
    let to = nodes[n * PEG_NODE + 2];
    if from != to && (!utf8.is_char_boundary(s.input, from) || !utf8.is_char_boundary(s.input, to)) {
      __peg_reach(s, r);
      return Err(PegError { furthest: s.furthest.get(), too_deep: false });
    }
    if !last.contains(names[n]) {
      last = last.insert(names[n], n);
    }
  }
  // A name has the place of its first capture and the text of its last one.
  let out: Map[string, string] = map_new(8);
  for n in __peg_leaves(s, caps, false) {
    if out.contains(names[n]) {
      continue;
    }
    if let Some(l) = last.get(names[n]) {
      out = out.insert(names[n], slice_unchecked(s.input, nodes[l * PEG_NODE + 1], nodes[l * PEG_NODE + 2]) + "");
    }
  }
  Ok(PegMatch { pos: r, caps: out })
}
```

### `13 pub function parse(g: Grammar, input: string): Result[PegMatch, PegError]`

```fern
<<13 pub function parse(g: Grammar, input: string): Result[PegMatch, PegError]>>=
// The most __peg_run frames that one match can use. A hosted native program
// has a stack of 1 GiB. The other targets get the stack of their host: on
// wasmtime it is 512 KiB, and a frame takes about 180 bytes.
function __peg_frames(): i32 {
  let os = target_os();
  if os == "linux" || os == "android" || os == "darwin" {
    return 1048576;
  }
  1536
}

pub function parse(g: Grammar, input: string): Result[PegMatch, PegError] {
  parse_with_depth(g, input, 2048)
}

// parse_with_depth is parse with a lower depth limit. depth is the number of
// rule references that one match can be inside, the start rule included. A
// value above 2048 gives 2048: a caller can lower the limit of the module and
// cannot raise it. A match also stops when its patterns nest deeper than the
// stack of the target can hold. Either limit stops the parse with an error
// whose too_deep is true: no choice, option, repetition or predicate continues
// after it.
pub function parse_with_depth(g: Grammar, input: string, depth: i32): Result[PegMatch, PegError] {
  let start = 0;
  if depth < 0 {
    start = 2048;
  } else if depth < 2048 {
    start = 2048 - depth;
  }
  let s = __peg_search(g, input);
  let (r, caps) = __peg_run(s, PRef(g.start), 0, start, __peg_frames());
  __peg_result(s, r, caps)
}

pub function parse_pattern(p: Pattern, input: string): Result[PegMatch, PegError] {
  let rules: Map[string, Pattern] = map_new(2);
  rules = rules.insert("__start", p);
  let g = Grammar { rules: rules, start: "__start" };
  parse(g, input)
}

pub function digit(): Pattern {
  PRange(48, 57)
}

pub function lower(): Pattern {
  PRange(97, 122)
}

pub function upper(): Pattern {
  PRange(65, 90)
}

pub function alpha(): Pattern {
  PChoice([PRange(65, 90), PRange(97, 122)])
}

pub function alnum(): Pattern {
  PChoice([PRange(48, 57), PRange(65, 90), PRange(97, 122)])
}

pub function space(): Pattern {
  PSet(" \t\r\n")
}
```

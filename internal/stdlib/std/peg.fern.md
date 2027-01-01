# Parsing expression grammars

This module evaluates PEG patterns.

## Model

A grammar maps rule names to patterns and names a start rule. A match records its final position and named captures.

## Contracts

Grammar construction checks rule references before evaluation. A missing rule is a `GrammarError` that names it. A failed match records the furthest input position reached by the evaluator. A match that nests too deep stops the parse with a `PegError` whose `too_deep` is true. The limit is 2048 rule references, and less where the stack of the target is small, as on wasm.

The time of a parse is linear in the input for a usual grammar, and no input makes it exponential. The evaluator keeps the result of each rule that refers to a rule, at each position. The memory of a parse thus also grows with the input. A left-recursive reference fails.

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

<<7 struct PegState>>

<<8 function __peg_fail(own st: PegState, pos: i32): (i32, PegState)>>

<<9 function __peg_run(run: PegRun, p: Pattern, pos: i32, own st: PegState, depth: i32, room: i32): (i32, PegState)>>

<<10 function __peg_check_refs(p: Pattern, rules: Map[string, Pattern]): Option[string]>>

<<11 pub function grammar(rules: Map[string, Pattern], start: string): Result[Grammar, GrammarError]>>

<<12 function __peg_result(r: i32, st: PegState, input: string): Result[PegMatch, PegError]>>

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

### `7 struct PegState`

```fern
<<7 struct PegState>>=
// The captures of a match are a tree in `nodes`, and `caps` is its root, or -1
// for no capture. To drop the captures of a failed branch, a pattern puts the
// old root back.
//
// `names` and `starts` hold the active rules with an id, outermost first. `cut`
// is the lowest index in them that a left recursion stopped at.
struct PegState {
  nodes: PegNode[],
  caps: i32,
  furthest: i32,
  names: string[],
  starts: i32[],
  cut: i32,
  memo: Map[i64, PegMemo],
}

// A capture of the bytes `a` to `b`, or a join of two trees: then `a` is the
// complement of the left root, and `b` is the right root.
struct PegNode { name: string, a: i32, b: i32 }

// The result of a rule at a position.
struct PegMemo { r: i32, furthest: i32, caps: i32 }

const PEG_NO_CUT: i32 = 2147483647;

// The constant inputs of a match. `ids` numbers the rules that refer to a rule,
// and only these have their results kept. A rule with no reference costs no
// more than one scan of the input at each use.
struct PegRun { g: Grammar, ids: Map[string, i32], input: string }

function __peg_ids(g: Grammar): Map[string, i32] {
  let ids: Map[string, i32] = map_new(16);
  for name in g.rules.keys() {
    if let Some(p) = g.rules.get(name) {
      if __peg_has_ref(p) {
        ids = ids.insert(name, ids.len());
      }
    }
  }
  ids
}

function __peg_has_ref(p: Pattern): bool {
  match p {
    PSeq(ps) | PChoice(ps) => ps.any((q: Pattern): bool => __peg_has_ref(q)),
    PStar(sub) | PPlus(sub) | POpt(sub) | PNot(sub) | PAnd(sub) => __peg_has_ref(sub),
    PCap(name, sub) => __peg_has_ref(sub),
    PRef(name) => true,
    _ => false,
  }
}

function __peg_join(own st: PegState, left: i32, right: i32): PegState {
  if left < 0 {
    return PegState { ...st, caps: right };
  }
  if right < 0 {
    return PegState { ...st, caps: left };
  }
  __peg_node(st, PegNode { name: "", a: -1 - left, b: right })
}

// Adds `n` and makes it the root.
function __peg_node(own st: PegState, n: PegNode): PegState {
  let at = st.nodes.len();
  PegState { ...st, nodes: st.nodes.append(n), caps: at }
}
```

### `8 function __peg_fail(own st: PegState, pos: i32): (i32, PegState)`

```fern
<<8 function __peg_fail(own st: PegState, pos: i32): (i32, PegState)>>=
function __peg_fail(own st: PegState, pos: i32): (i32, PegState) {
  if pos > st.furthest {
    return (-1, PegState { ...st, furthest: pos });
  }
  (-1, st)
}

// A match result of -1 is a failure that the caller can backtrack from. -2 is
// the depth limit: it stops the parse, and no pattern can match after it.
function __peg_too_deep(own st: PegState, pos: i32): (i32, PegState) {
  let (_, s2) = __peg_fail(st, pos);
  (-2, s2)
}
```

### `9 function __peg_run(run: PegRun, p: Pattern, pos: i32, own st: PegState, depth: i32, room: i32): (i32, PegState)`

```fern
<<9 function __peg_run(run: PegRun, p: Pattern, pos: i32, own st: PegState, depth: i32, room: i32): (i32, PegState)>>=
function __peg_run(run: PegRun, p: Pattern, pos: i32, own st: PegState, depth: i32, room: i32): (i32, PegState) {
  if room <= 0 {
    return __peg_too_deep(st, pos);
  }
  match p {
    PLit(s) => {
      let n = s.len();
      if pos + n > run.input.len() {
        return __peg_fail(st, pos);
      }
      let i = 0;
      while i < n {
        if run.input[pos + i] != s[i] {
          return __peg_fail(st, pos);
        }
        i += 1;
      }
      return (pos + n, st);
    },
    PAny => {
      if pos >= run.input.len() {
        return __peg_fail(st, pos);
      }
      return (pos + 1, st);
    },
    PRange(lo, hi) => {
      if pos >= run.input.len() {
        return __peg_fail(st, pos);
      }
      let c = run.input[pos] as i32;
      if c < lo || c > hi {
        return __peg_fail(st, pos);
      }
      return (pos + 1, st);
    },
    PSet(cs) => {
      if pos >= run.input.len() {
        return __peg_fail(st, pos);
      }
      let c = run.input[pos] as i32;
      let i = 0;
      while i < cs.len() {
        if cs[i] as i32 == c {
          return (pos + 1, st);
        }
        i += 1;
      }
      return __peg_fail(st, pos);
    },
    PNotSet(cs) => {
      if pos >= run.input.len() {
        return __peg_fail(st, pos);
      }
      let c = run.input[pos] as i32;
      let i = 0;
      while i < cs.len() {
        if cs[i] as i32 == c {
          return __peg_fail(st, pos);
        }
        i += 1;
      }
      return (pos + 1, st);
    },
    PSeq(ps) => {
      let cur = pos;
      let s2 = st;
      let i = 0;
      while i < ps.len() {
        let (r, s3) = __peg_run(run, ps[i], cur, s2, depth, room - 1);
        if r < 0 {
          return (r, s3);
        }
        cur = r;
        s2 = s3;
        i += 1;
      }
      return (cur, s2);
    },
    PChoice(ps) => {
      let caps = st.caps;
      let s2 = st;
      let i = 0;
      while i < ps.len() {
        let (r, s3) = __peg_run(run, ps[i], pos, s2, depth, room - 1);
        if r != -1 {
          return (r, s3);
        }
        s2 = PegState { ...s3, caps: caps };
        i += 1;
      }
      return __peg_fail(s2, pos);
    },
    PStar(sub) => {
      let cur = pos;
      let s2 = st;
      while true {
        let caps = s2.caps;
        let (r, s3) = __peg_run(run, sub, cur, s2, depth, room - 1);
        if r == -2 {
          return (r, s3);
        }
        if r < 0 {
          return (cur, PegState { ...s3, caps: caps });
        }
        if r == cur {
          return (cur, s3);
        }
        cur = r;
        s2 = s3;
      }
    },
    PPlus(sub) => {
      let (first, s2) = __peg_run(run, sub, pos, st, depth, room - 1);
      if first < 0 {
        return (first, s2);
      }
      return __peg_run(run, PStar(sub), first, s2, depth, room - 1);
    },
    POpt(sub) => {
      let caps = st.caps;
      let (r, s2) = __peg_run(run, sub, pos, st, depth, room - 1);
      if r != -1 {
        return (r, s2);
      }
      return (pos, PegState { ...s2, caps: caps });
    },
    PNot(sub) => {
      let caps = st.caps;
      let furthest = st.furthest;
      let (r, s2) = __peg_run(run, sub, pos, st, depth, room - 1);
      if r == -2 {
        return (r, s2);
      }
      let back = PegState { ...s2, caps: caps, furthest: furthest };
      if r >= 0 {
        return __peg_fail(back, pos);
      }
      return (pos, back);
    },
    PAnd(sub) => {
      let caps = st.caps;
      let furthest = st.furthest;
      let (r, s2) = __peg_run(run, sub, pos, st, depth, room - 1);
      if r < 0 {
        return (r, s2);
      }
      return (pos, PegState { ...s2, caps: caps, furthest: furthest });
    },
    PRef(name) => {
      if depth >= 2048 {
        return __peg_too_deep(st, pos);
      }
      let Some(rp) = run.g.rules.get(name) else {
        return __peg_fail(st, pos);
      };
      let Some(id) = run.ids.get(name) else {
        return __peg_run(run, rp, pos, st, depth + 1, room - 1);
      };
      return __peg_rule(run, name, rp, id, pos, st, depth + 1, room - 1);
    },
    PCap(name, sub) => {
      let (r, s2) = __peg_run(run, sub, pos, st, depth, room - 1);
      if r < 0 {
        return (r, s2);
      }
      let inner = s2.caps;
      let s3 = __peg_node(s2, PegNode { name: name, a: pos, b: r });
      let leaf = s3.caps;
      return (r, __peg_join(s3, inner, leaf));
    },
    PEof => {
      if pos == run.input.len() {
        return (pos, st);
      }
      return __peg_fail(st, pos);
    }
  }
}

// Matches the rule `name`, whose pattern is `p`, or gives its kept result. A
// result that depends on an active rule further out is not kept: outside that
// rule, the same rule can match at the same position.
function __peg_rule(run: PegRun, name: string, p: Pattern, id: i32, pos: i32, own st: PegState, depth: i32, room: i32): (i32, PegState) {
  let key = id as i64 * 4294967296i64 + pos as i64;
  let outer = st.caps;
  if let Some(m) = st.memo.get(key) {
    let far = if m.furthest > st.furthest { m.furthest } else { st.furthest };
    return (m.r, __peg_join(PegState { ...st, furthest: far }, outer, m.caps));
  }
  // The start positions of the active rules never decrease.
  let at = st.names.len();
  let i = at - 1;
  while i >= 0 && st.starts[i] == pos {
    if st.names[i] == name {
      let cut = if i < st.cut { i } else { st.cut };
      return __peg_fail(PegState { ...st, cut: cut }, pos);
    }
    i -= 1;
  }
  let furthest = st.furthest;
  let cut = st.cut;
  let (r, s2) = __peg_run(run, p, pos, PegState {
    ...st,
    caps: -1,
    furthest: 0,
    cut: PEG_NO_CUT,
    names: st.names.append(name),
    starts: st.starts.append(pos),
  }, depth, room);
  if r == -2 {
    return (r, if furthest > s2.furthest { PegState { ...s2, furthest: furthest } } else { s2 });
  }
  let own_caps = if r < 0 { -1 } else { s2.caps };
  let far = s2.furthest;
  let hit = s2.cut;
  let s3 = PegState {
    ...s2,
    furthest: if furthest > far { furthest } else { far },
    cut: if hit < at && hit < cut { hit } else { cut },
    names: s2.names.truncate(at),
    starts: s2.starts.truncate(at),
  };
  if hit >= at {
    s3 = PegState { ...s3, memo: s3.memo.insert(key, PegMemo { r: r, furthest: far, caps: own_caps }) };
  }
  (r, __peg_join(s3, outer, own_caps))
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

### `12 function __peg_result(r: i32, st: PegState, input: string): Result[PegMatch, PegError]`

```fern
<<12 function __peg_result(r: i32, st: PegState, input: string): Result[PegMatch, PegError]>>=
function __peg_result(r: i32, st: PegState, input: string): Result[PegMatch, PegError] {
  let caps: Map[string, string] = map_new(8);
  if r < 0 {
    return Err(PegError { furthest: st.furthest, too_deep: r == -2 });
  }
  let todo: i32[] = [];
  if st.caps >= 0 {
    todo = todo.append(st.caps);
  }
  while todo.len() > 0 {
    let n = st.nodes[todo[todo.len() - 1]];
    todo = todo.truncate(todo.len() - 1);
    if n.a < 0 {
      todo = todo.append(n.b);
      todo = todo.append(-1 - n.a);
      continue;
    }
    if n.a != n.b && (!utf8.is_char_boundary(input, n.a) || !utf8.is_char_boundary(input, n.b)) {
      let furthest = st.furthest;
      if r > furthest {
        furthest = r;
      }
      return Err(PegError { furthest: furthest, too_deep: false });
    }
    caps = caps.insert(n.name, slice_unchecked(input, n.a, n.b) + "");
  }
  Ok(PegMatch { pos: r, caps: caps })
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
  let st = PegState {
    nodes: [],
    caps: -1,
    furthest: 0,
    names: [],
    starts: [],
    cut: PEG_NO_CUT,
    memo: map_new(16),
  };
  let start = 0;
  if depth < 0 {
    start = 2048;
  } else if depth < 2048 {
    start = 2048 - depth;
  }
  let (r, s2) = __peg_run(PegRun { g: g, ids: __peg_ids(g), input: input }, PRef(g.start), 0, st, start, __peg_frames());
  __peg_result(r, s2, input)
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

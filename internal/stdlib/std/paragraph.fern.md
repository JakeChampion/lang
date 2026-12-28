# Paragraphs

This module breaks a paragraph into lines. It uses the algorithm that Donald Knuth and Michael Plass made for TeX. The algorithm looks at all the lines of a paragraph together, and it gives the lines that TeX gives.

## Model

A program that sets text in lines of one width changes the spaces of each line. A simple program fills one line and then starts the next line. Thus it can make a line whose spaces are much too wide, because it cannot change a line that it made before. The algorithm of TeX gives a cost to each possible line, and it finds the breaks that have the least total cost.

A paragraph is a list of items:

- A box has a width that does not change. A word is a box, and so is a part of a word.
- Glue is a space. It has a width, a stretch and a shrink. `fil` makes glue that stretches without a limit.
- A penalty is a place where a line can break, with a cost. A cost of 10000 or more forbids the break, and a cost of -10000 or less forces it.
- A hyphen is a place where a word can break. The line that ends there gets a hyphen of a width, and the break has a cost. `hyphen` is for a break that the patterns of a language give, such as the breaks of `std/hyphen`. `explicit_hyphen` is for a break that the text has.

A line can break at glue that follows a box or a hyphen, at a penalty, and at a hyphen. The glue and the penalties after a break do not go into the next line: the line starts at the next box or the next hyphen.

The glue of a line stretches or shrinks until the line has the width of its place. The badness of a line is about 100 times the cube of the ratio between the change and the stretch or the shrink. A line whose glue changes by its full stretch has the badness 100. A line that must shrink more than its shrink cannot be set.

The demerits of a line are the square of the sum of `line_penalty` and the badness. A positive cost of the break adds its square, and a negative cost subtracts its square. Two lines together that end at a hyphen add `double_hyphen`. A hyphen at the end of the line before the last line adds `final_hyphen`.

Each line has one of four classes: tight, decent, loose and very loose. Two lines together whose classes are not near add `adjacent`.

The algorithm makes three passes at the most. The first pass does not break at a `hyphen` item, and it permits a badness of `pretolerance`. If it finds no set of lines, the second pass breaks at each hyphen and permits a badness of `tolerance`. If that pass finds no set of lines, and `emergency_stretch` is positive, the third pass adds that stretch to each line. The last pass always gives lines.

`first_stretch` is an addition to TeX. A large `emergency_stretch` permits each line that is not too wide. But then the badness of most lines is near 0, and the pass has many active breaks. With a positive `first_stretch`, the third pass adds that smaller stretch, and only a fourth pass adds `emergency_stretch`.

`items()` starts a paragraph, and `finish()` ends it as `\par` ends a paragraph of TeX. `lines(it, width, o)` gives the lines for one width. `lines_shaped(it, widths, o)` gives the lines for a width for each line, such as the lines next to a picture. A `Line` has its first item, its break, and the ratio that sets its glue.

The module has no unit. TeX counts in scaled points, and a point has 65536 of them.

## Contracts

- The pass, the total of demerits and each break are the same as in TeX 3.141592653, for a paragraph that TeX can have. The tests compare the module with TeX.
- The module keeps a total in 64 bits and TeX keeps it in 30 bits. Thus the lines can be different for a paragraph whose total in TeX is near 2 to the power 30.
- As in TeX, the last pass gives no demerits to a line that it must take: a line with one possible start that cannot be set or that ends at a forced break. Thus `demerits` from the last pass can be less than the sum for the lines.
- A `hyphen` item is in the paragraph in each pass, although the first pass does not break there. As each hyphen, it starts the line after a break before it.
- `first_stretch` adds a pass that TeX does not have. With the value 0, the passes are those of TeX.
- The module has no `\looseness`. It has no hyphen with text after the break or with text for no break.
- The module does not add glue at the left and at the right of each line. A program subtracts such glue from the width.
- A paragraph with an item and a width always gets lines, and the last line ends after the last item. When no set of lines is in the tolerance, the badness of a line tells that it is too loose or too wide.
- A paragraph without `finish()` is permitted. Its last line fills its place as each other line does.
- Each number of an item can be any value of 32 bits, and a width can be negative. No value makes a sum that is not correct.
- The time is in proportion to the count of the items times the count of the active breaks. An active break is a break that can start a line that ends at the current item. Text in lines of a usual width has some tens of them.
- Without a limit, the time has no better limit than the square of the count of the items. A line can hold all the items when they are narrow. A program that sets text from a source that is not trusted sets `active` of the options. Then the time is in proportion to the count of the items times `active` at the most.
- With `active`, the lines can be different from those of TeX for a paragraph that has more active breaks than the limit. The module then does not try each line: it keeps the starts of a line that have the least totals of demerits.
- `lines_shaped` keeps the breaks of each line number apart for the lines that have their own width. Thus many widths make the time longer.

## Executable example

```fern test name=std-paragraph-example
import "std/paragraph";

function main(): i32 {
  // Six words of the width 10. A space has the width 3, and it can become
  // 2 wider or 1 narrower.
  let it = paragraph.items();
  for i in 0..6 {
    it = it.box(10).glue(3, 2, 1);
  }
  it = it.finish();
  // Three words and two spaces have the width 36, so no glue changes.
  let p = paragraph.lines(it, 36, paragraph.options());
  if (p.lines.len() != 2 || p.lines[0].to != 5 || p.lines[0].ratio != 0.0) {
    return 1;
  }
  // In a line of the width 38, each space gets one half of its stretch.
  let wide = paragraph.lines(it, 38, paragraph.options());
  if (wide.lines[0].ratio != 0.5) {
    return 2;
  }
  // The last line does not stretch its spaces: the glue at its end fills
  // the 2 that remain.
  return if (wide.lines[1].ratio == 0.0 && wide.lines[1].fill == 2) { 0 } else { 3 };
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<pub struct Items>>

<<pub struct Options>>

<<pub struct Paragraph>>

<<the sums of a paragraph>>

<<the badness of a line>>

<<the breaks of a pass>>

<<pub function lines>>
```

### Module introduction

The constants are those of TeX. The kinds of the items are in the order that the tests of the module use: a kind below `PENALTY` is glue or a box, and a kind from `HYPHEN` is a hyphen.

```fern
<<module introduction>>=
// This module breaks a paragraph into lines with the algorithm of TeX.

// A penalty of this cost or more forbids a break. A penalty of the negative
// cost or less forces a break.
pub const INFINITE: i32 = 10000;

// The badness of a line that cannot be set.
const INF_BAD: i32 = 10000;

// A total of demerits that no paragraph has.
const AWFUL: i64 = 0x3fffffffffffffffi64;

// The cost of the break at the end of a paragraph, or of a forced break.
const EJECT: i32 = -10000;

// The kinds of the items, as `Items.kind` has them: a box, glue, glue that
// stretches without a limit, a penalty, a hyphen of the patterns, and a
// hyphen that the text has.
pub const BOX: u8 = 0u8;

pub const GLUE: u8 = 1u8;

pub const FIL: u8 = 2u8;

pub const PENALTY: u8 = 3u8;

pub const HYPHEN: u8 = 4u8;

pub const EXPLICIT: u8 = 5u8;

// The class of a line: how much its glue stretches or shrinks.
const VERY_LOOSE: i32 = 0;

const LOOSE: i32 = 1;

const DECENT: i32 = 2;

const TIGHT: i32 = 3;
```

### The items of a paragraph

The items are in four arrays, so a paragraph of many items has four allocations. `finish` does what `\par` does in TeX. It removes a glue item at the end. Then it adds a penalty that forbids a break and glue that fills the last line.

The cost of a hyphen is a value of the item. Plain TeX uses 50 for each of the two types.

```fern
<<pub struct Items>>=
// The items of a paragraph. `kind` has the kind of each item and `width`
// has its width. `stretch` has the stretch of a glue item, or the cost of a
// penalty. `shrink` has the shrink of a glue item.
pub struct Items { kind: u8[], width: i32[], stretch: i32[], shrink: i32[] }

// A paragraph with no items.
pub function items(): Items {
  return Items { kind: [], width: [], stretch: [], shrink: [] };
}

function with_item(own it: Items, kind: u8, width: i32, stretch: i32, shrink: i32): Items {
  let kinds = it.kind;
  let widths = it.width;
  let stretches = it.stretch;
  let shrinks = it.shrink;
  it = Items { kind: [], width: [], stretch: [], shrink: [] };
  return Items { kind: kinds.append(kind), width: widths.append(width), stretch: stretches.append(stretch), shrink: shrinks.append(shrink) };
}

// `it` with a box: a part that does not break and does not change its
// width, such as a word or a part of a word.
pub function (own it: Items) box(width: i32): Items {
  return with_item(it, BOX, width, 0, 0);
}

// `it` with glue: a space that can become `stretch` wider or `shrink`
// narrower. A line can break at glue that follows a box.
pub function (own it: Items) glue(width: i32, stretch: i32, shrink: i32): Items {
  return with_item(it, GLUE, width, stretch, shrink);
}

// `it` with glue that stretches without a limit.
pub function (own it: Items) fil(width: i32): Items {
  return with_item(it, FIL, width, 0, 0);
}

// `it` with a penalty: a place where a line can break at the cost `cost`.
// A cost of `INFINITE` or more forbids the break, and a cost of the
// negative value or less forces it.
pub function (own it: Items) penalty(cost: i32): Items {
  return with_item(it, PENALTY, 0, cost, 0);
}

// `it` with a place where a word can break, as the patterns of a language
// give it. The line that ends there gets a hyphen of the width `width`. The
// first pass does not break there.
pub function (own it: Items) hyphen(width: i32, cost: i32): Items {
  return with_item(it, HYPHEN, width, cost, 0);
}

// `it` with a break of a word that the text has: a soft hyphen, or the
// place after the hyphen of a compound word, for which `width` is 0. Each
// pass can break there.
pub function (own it: Items) explicit_hyphen(width: i32, cost: i32): Items {
  return with_item(it, EXPLICIT, width, cost, 0);
}

// The count of the items.
pub function (it: Items) len(): i32 {
  return it.kind.len();
}

// `it` with the end of a paragraph, as TeX makes it: glue at the end goes,
// and the last line gets glue that fills it.
pub function (own it: Items) finish(): Items {
  let n = it.kind.len();
  if (n == 0 || it.kind[n - 1] != GLUE && it.kind[n - 1] != FIL) {
    return it.penalty(INFINITE).fil(0);
  }
  let out = items();
  for i in 0..n - 1 {
    out = with_item(out, it.kind[i], it.width[i], it.stretch[i], it.shrink[i]);
  }
  return out.penalty(INFINITE).fil(0);
}
```

### The parameters

The parameters have the names of TeX without the word `demerits`: `\pretolerance`, `\tolerance`, `\linepenalty`, `\doublehyphendemerits`, `\finalhyphendemerits`, `\adjdemerits` and `\emergencystretch`.

```fern
<<pub struct Options>>=
// The parameters of the algorithm, with the names of TeX.
//
// `pretolerance` is the largest badness of a line in the first pass, which
// does not break at a hyphen. A negative value skips the pass. `tolerance`
// is the largest badness of a line in the second pass.
//
// `line_penalty` is a cost for each line. `double_hyphen` is a cost for two
// lines together that end at a hyphen, and `final_hyphen` is a cost for a
// hyphen at the end of the line before the last line. `adjacent` is a cost
// for two lines together of which one is loose and one is tight.
//
// `emergency_stretch` is stretch that a third pass adds to each line when
// the second pass finds no set of lines.
//
// `first_stretch` is not a parameter of TeX. When it is positive and less
// than `emergency_stretch`, the third pass adds it, and a fourth pass adds
// `emergency_stretch`. 0 is no such pass, as in TeX.
//
// `active` is the largest count of active breaks. When a break makes more,
// the ones with the largest totals of demerits leave the list. 0 is no
// limit, as in TeX.
pub struct Options { pretolerance: i32, tolerance: i32, line_penalty: i32, double_hyphen: i32, final_hyphen: i32, adjacent: i32, emergency_stretch: i32, first_stretch: i32, active: i32 }

// The parameters of Plain TeX.
pub function options(): Options {
  return Options { pretolerance: 100, tolerance: 200, line_penalty: 10, double_hyphen: 10000, final_hyphen: 5000, adjacent: 10000, emergency_stretch: 0, first_stretch: 0, active: 0 };
}
```

### The lines

A program sets a line from its `ratio` and its `fill`. The algorithm does not use the two values, and it works in integers only.

```fern
<<pub struct Paragraph>>=
// One line. The line has the items from `from` to `to`, without the item
// `to`. When the item `to` is a hyphen, the line ends with the hyphen.
//
// `ratio` sets the glue: a glue item gets its width plus `ratio` times its
// stretch, or plus `ratio` times its shrink for a negative `ratio`. `fill`
// is the width that each glue item without a limit gets in addition.
//
// `badness` is 0 for a line whose glue does not change, and 10000 or more
// for a line that cannot be set.
pub struct Line { from: i32, to: i32, ratio: f64, fill: i32, badness: i32 }

// The lines of a paragraph. `demerits` is the cost that the algorithm made
// as small as possible. `pass` is the pass that found the lines, from 1 to
// 4.
// As in TeX, a line that the last pass must take adds no demerits, so the
// total from the last pass can be less than the sum for the lines.
pub struct Paragraph { lines: Line[], demerits: i64, pass: i32 }
```

### The sums of a paragraph

The width of a line is the difference between the sums at two items. TeX keeps the differences in its list of active breaks and adds them at each step. The sums give the same numbers with fewer steps.

```fern
<<the sums of a paragraph>>=
// The sums of the widths, the stretch and the shrink of the items before
// each item, and the count of the glue items without a limit. `kept` has
// the first item at each item or after it that a break does not discard.
// `ordered` tells that no width and no stretch is negative, so a line that
// starts later is not wider and cannot stretch more.
struct Sums { width: i64[], stretch: i64[], shrink: i64[], fil: i32[], kept: i32[], ordered: boolean }

// A break does not discard a box or a hyphen.
@inline
function is_kept(kind: u8): boolean {
  return kind == BOX || kind >= HYPHEN;
}

function next_kept(it: Items): i32[] {
  let n = it.kind.len();
  let out = __alloc_i32(n + 1);
  let next = n;
  out = out.with(n, n);
  let i = n - 1;
  while (i >= 0) {
    if (is_kept(it.kind[i])) {
      next = i;
    }
    out = out.with(i, next);
    i -= 1;
  }
  return out;
}

function sums_of(it: Items): Sums {
  let n = it.kind.len();
  let width = __alloc_i64(n + 1);
  let stretch = __alloc_i64(n + 1);
  let shrink = __alloc_i64(n + 1);
  let fil = __alloc_i32(n + 1);
  let ordered = true;
  for i in 0..n {
    let k = it.kind[i];
    let spaced = k <= FIL;
    ordered = ordered && (!spaced || it.width[i] >= 0) && (k != GLUE || it.stretch[i] >= 0);
    width = width.with(i + 1, width[i] + (if (spaced) { it.width[i] as i64 } else { 0i64 }));
    stretch = stretch.with(i + 1, stretch[i] + (if (k == GLUE) { it.stretch[i] as i64 } else { 0i64 }));
    shrink = shrink.with(i + 1, shrink[i] + (if (k == GLUE) { it.shrink[i] as i64 } else { 0i64 }));
    fil = fil.with(i + 1, fil[i] + (if (k == FIL) { 1 } else { 0 }));
  }
  return Sums { width: width, stretch: stretch, shrink: shrink, fil: fil, kept: next_kept(it), ordered: ordered };
}
```

### The badness of a line

`badness` is the function of TeX in integers, and it rounds as TeX does. A different value at one line can change each break of a paragraph. Most of its calls are for a line that is much too loose, or for a line with no change. For the two cases the function finds the result with no division.

`stretched` and `shrunk` give the class also. A line with a badness of 13 or more is loose or tight. A line with a badness of 100 or more is very loose.

```fern
<<the badness of a line>>=
// The badness for the quotient `r` of `badness`, which is 1290 at the most.
@inline
function cubed(r: i64): i32 {
  return (r * r * r + 0x20000i64 >> 18i64) as i32;
}

// The badness of a line that must stretch or shrink by `t` and can do so
// by `s`: about 100 times the cube of `t / s`, and 10000 at the most. The
// function gives the value that TeX gives.
function badness(t: i64, s: i64): i32 {
  if (t == 0i64) {
    return 0;
  }
  if (s <= 0i64) {
    return INF_BAD;
  }
  let r = t;
  if (t <= 7230584i64) {
    // No division is necessary for a quotient of 0, or of more than 1290.
    if (s > t * 297i64) {
      return 0;
    }
    if (s <= t * 297i64 / 1291i64) {
      return INF_BAD;
    }
    r = t * 297i64 / s;
  } else if (s >= 1663497i64) {
    r = t / (s / 297i64);
  }
  if (r > 1290i64) {
    return INF_BAD;
  }
  return cubed(r);
}

// The badness and the class of a line that is `shortfall` shorter than its
// place: the badness times 4, plus the class.
function stretched(shortfall: i64, stretch: i64, fil: i32): i32 {
  if (fil != 0) {
    return DECENT;
  }
  if (shortfall > 7230584i64 && stretch < 1663497i64) {
    return INF_BAD << 2 | VERY_LOOSE;
  }
  let b = badness(shortfall, stretch);
  return b << 2 | (if (b > 99) { VERY_LOOSE } else if (b > 12) { LOOSE } else { DECENT });
}

// Tells that a line with no glue without a limit, which is `shortfall`
// shorter than its place, has a badness of more than the threshold of the
// pass with the value `reach`. The function has no division. When it gives
// false, the badness can also be more than the threshold.
@inline
function too_loose(reach: i64, shortfall: i64, stretch: i64): boolean {
  return reach >= 0i64 && shortfall <= 7230584i64 && stretch <= 0x7fffffffi64 && shortfall * 297i64 >= reach * stretch;
}

// The same for a line that is `excess` longer than its place.
function shrunk(excess: i64, shrink: i64): i32 {
  let b = if (excess > shrink) { INF_BAD + 1 } else { badness(excess, shrink) };
  return b << 2 | (if (b > 12) { TIGHT } else { DECENT });
}
```

### The breaks of a pass

The algorithm reads the items one time. At each possible break, `try_break` tries a line from each active break to the item. It keeps the least total for each class of line. Then it makes a new node for each class whose total is near the least one. A node leaves the active list when its line is too long, because each later line from it is longer.

The nodes are in parallel arrays, and the active list is a linked list in the order of TeX: the line number first, then the item, then the class. When two paths have the same total, the order decides the result. Thus the order is a part of the contract with TeX.

When the last pass has one active node and its line cannot be set, the pass takes the line and gives it no demerits. Thus the last pass never stops with no node.

Most active nodes are too near to the item: a line from them is too loose. `try_break` does not compute the badness of such a line. `too_loose` compares two products, where the badness needs a division. Nodes that start at one item have one line, so the line is measured one time for them.

The nodes with the last line numbers are in the order of their items. When no width and no stretch is negative, a later node has a shorter line with less stretch. Thus the first line that is too loose ends the work for a break: `try_break` goes to `tail`. A forced break tries each node, because it takes each node out of the list.

```fern
<<the breaks of a pass>>=
// The possible breaks of a pass. A node is a break and the class of the
// line that ends there. `pos` is the item of the break, or -1 for the start
// of the paragraph, and `start` is the first item of the next line. `line`
// is the number of the next line, from 1. `fit` is the class of the line,
// plus 4 for a break at a hyphen. `total` is the least total of demerits
// from the start to the break, and `from` is the node before it on that
// path.
//
// `next` makes a list of the active nodes: those that can start a line
// that ends at the current item. `head` is the first one. The list is in
// the order of TeX, so equal totals give the lines of TeX. `count` is the
// count of the active nodes, and `tail` is the last of them.
//
// `least` and `place` are for the break in work. For each class of line,
// they have the least total of a path that ends with a line of the class,
// and the node where that line starts. Between two breaks each `least` is
// `AWFUL`.
struct Nodes { pos: i32[], start: i32[], line: i32[], fit: i32[], total: i64[], from: i32[], next: i32[], head: i32, tail: i32, count: i32, least: i64[], place: i32[] }

// The values of a pass that do not change. `reach` is for `too_loose`: -1
// when the pass permits each badness.
struct Pass { widths: i32[], o: Options, threshold: i32, last: boolean, extra: i64, hyphens: boolean, reach: i64 }

const END: i32 = -1;

// The result of `line_fit` for a line that is too loose for the pass.
const TOO_LOOSE: i32 = -1;

// The nodes at the start of a pass: one active node for the start of the
// paragraph.
function start_nodes(): Nodes {
  return Nodes { pos: [-1], start: [0], line: [1], fit: [DECENT], total: [0i64], from: [END], next: [END], head: 0, tail: 0, count: 1, least: [AWFUL, AWFUL, AWFUL, AWFUL], place: [0, 0, 0, 0] };
}

// The width of the line with the number `l`, from 1.
@noinline
function width_of(p: Pass, l: i32): i64 {
  let m = p.widths.len();
  return p.widths[if (l < m) { l - 1 } else { m - 1 }] as i64;
}

// The demerits of a line of the badness `b` that ends at a break of the
// cost `pi`. `both` tells that the line and the line before it end at a
// hyphen, and `apart` tells that their classes are not near.
function demerits(o: Options, b: i32, pi: i32, both: boolean, at_end: boolean, apart: boolean): i64 {
  let d = o.line_penalty as i64 + b as i64;
  d = if (d >= 10000i64 || d <= -10000i64) { 100000000i64 } else { d * d };
  let cost = pi as i64;
  if (pi > 0) {
    d += cost * cost;
  } else if (pi > EJECT) {
    d -= cost * cost;
  }
  if (both) {
    d += (if (at_end) { o.final_hyphen } else { o.double_hyphen }) as i64;
  }
  return if (apart) { d + o.adjacent as i64 } else { d };
}

// The active list of `nd` without the node `r`, which is after `prev`.
@noinline
function without(own nd: Nodes, prev: i32, r: i32): Nodes {
  let after = nd.next[r];
  let tail = if (after == END) { prev } else { nd.tail };
  if (prev == END) {
    return Nodes { ...nd, head: after, tail: tail, count: nd.count - 1 };
  }
  let next = nd.next;
  nd = Nodes { ...nd, next: [], tail: tail, count: nd.count - 1 };
  return Nodes { ...nd, next: next.with(prev, after) };
}

// `nd` with a new node for the break at `b`, in the active list after
// `prev` and before `r`. The node is the last node. `fit` is the class of
// its line, plus 4 for a break at a hyphen. `total` is its total, `via` is
// the node before it, and `line` is the number of the next line.
function with_node(own nd: Nodes, b: i32, start: i32, fit: i32, total: i64, via: i32, line: i32, prev: i32, r: i32): Nodes {
  let made = nd.pos.len();
  let pos = nd.pos;
  let starts = nd.start;
  let lines = nd.line;
  let fits = nd.fit;
  let totals = nd.total;
  let from = nd.from;
  let next = nd.next;
  let head = if (prev == END) { made } else { nd.head };
  let tail = if (r == END) { made } else { nd.tail };
  nd = Nodes { ...nd, pos: [], start: [], line: [], fit: [], total: [], from: [], next: [], tail: tail, count: nd.count + 1 };
  if (prev != END) {
    next = next.with(prev, made);
  }
  return Nodes { ...nd, pos: pos.append(b), start: starts.append(start), line: lines.append(line), fit: fits.append(fit), total: totals.append(total), from: from.append(via), next: next.append(r), head: head };
}

// `nd` with a new node for each class whose total is near the least total
// `minimum`, and with no least totals. The new nodes are in the active
// list after `prev` and before `r`.
@noinline
function with_nodes(own nd: Nodes, p: Pass, b: i32, start: i32, flag: i32, minimum: i64, prev: i32, r: i32): Nodes {
  let adjacent = if (p.o.adjacent < 0) { 0i64 - p.o.adjacent as i64 } else { p.o.adjacent as i64 };
  let limit = if (minimum + adjacent >= AWFUL) { AWFUL - 1i64 } else { minimum + adjacent };
  let last = prev;
  for fit in 0..4 {
    let total = nd.least[fit];
    if (total <= limit) {
      let via = nd.place[fit];
      let line = nd.line[via] + 1;
      nd = with_node(nd, b, start, fit | flag, total, via, line, last, r);
      last = nd.pos.len() - 1;
    }
  }
  let least = nd.least;
  nd = Nodes { ...nd, least: [] };
  return Nodes { ...nd, least: least.with(0, AWFUL).with(1, AWFUL).with(2, AWFUL).with(3, AWFUL) };
}

// `nd` with the total `d` for a line of the class `fit` from the node `r`.
@noinline
function recorded(own nd: Nodes, fit: i32, d: i64, r: i32): Nodes {
  let least = nd.least;
  let place = nd.place;
  nd = Nodes { ...nd, least: [], place: [] };
  return Nodes { ...nd, least: least.with(fit, d), place: place.with(fit, r) };
}

// The values of one break that do not change while the nodes are tried:
// the item, the cost, 4 for a break at a hyphen, the first item of the next
// line, and the sums at the break. The width has the width of the hyphen.
struct Break { at: i32, cost: i32, flag: i32, start: i32, width: i64, stretch: i64, shrink: i64, fil: i32, at_end: boolean }

function break_at(s: Sums, p: Pass, b: i32, pi: i32, flag: i32, hyphen: i64): Break {
  return Break { at: b, cost: if (pi <= -INFINITE) { EJECT } else { pi }, flag: flag, start: s.kept[if (flag != 0 && b < s.kept.len() - 1) { b + 1 } else { b }], width: s.width[b] + hyphen, stretch: s.stretch[b] + p.extra, shrink: s.shrink[b], fil: s.fil[b], at_end: b == s.kept.len() - 1 };
}

// The badness and the class of the line from the item `from` to the break
// `k`, as `stretched` gives them, for a place of the width `width`. The
// result is `TOO_LOOSE` for a line that `too_loose` finds, when `open`
// permits that result.
@inline
function line_fit(s: Sums, k: Break, from: i32, width: i64, open: boolean, reach: i64): i32 {
  let shortfall = width - (k.width - s.width[from]);
  if (shortfall > 0i64) {
    let stretch = k.stretch - s.stretch[from];
    let fil = k.fil - s.fil[from];
    if (open && fil == 0 && too_loose(reach, shortfall, stretch)) {
      return TOO_LOOSE;
    }
    return stretched(shortfall, stretch, fil);
  }
  return shrunk(-shortfall, k.shrink - s.shrink[from]);
}

// The total of demerits of the path that ends with a line of the badness
// `bad` and the class `fit` from the node `r` to the break `k`.
@inline
function total_of(nd: Nodes, o: Options, k: Break, r: i32, bad: i32, fit: i32): i64 {
  let before = nd.fit[r];
  let apart = fit - (before & 3) > 1 || (before & 3) - fit > 1;
  return nd.total[r] + demerits(o, bad, k.cost, k.flag != 0 && before >= 4, k.at_end, apart);
}

// `nd` after the break at the item `b` of the cost `pi`. `flag` is 4 for a
// break at a hyphen, and `hyphen` is the width of the hyphen.
//
// The function tries a line from each active node to the break. A node
// leaves the active list when its line is too long, because no later break
// can end its line. The nodes of one class of line numbers have lines of
// the same width. At the end of a class, the function makes the new nodes
// for the least totals of the class.
// fern-lint: allow cyclomatic-complexity
function try_break(own nd: Nodes, s: Sums, p: Pass, b: i32, pi: i32, flag: i32, hyphen: i64): Nodes {
  let k = break_at(s, p, b, pi, flag, hyphen);
  let easy = p.widths.len() - 1;
  let prev = END;
  let r = nd.head;
  let minimum = AWFUL;
  let old = 0;
  let width = 0i64;
  // A break that is not forced leaves a node that is too loose as it is.
  let open = k.cost != EJECT;
  // The nodes of one break have one line to this break: `fb` is for the
  // line from the item `seen`.
  let seen = -1;
  let fb = 0;
  while (true) {
    let l = if (r == END) { 0x7fffffff } else { nd.line[r] };
    if (l > old) {
      seen = -1;
      if (minimum < AWFUL && (old != easy || r == END)) {
        nd = with_nodes(nd, p, b, k.start, flag, minimum, prev, r);
        prev = if (r == END) { prev } else { nd.pos.len() - 1 };
        minimum = AWFUL;
      }
      if (r == END) {
        break;
      }
      old = if (l > easy) { 0x7ffffffe } else { l };
      width = width_of(p, l);
    }
    let after = nd.next[r];
    if (nd.start[r] != seen) {
      seen = nd.start[r];
      fb = line_fit(s, k, seen, width, open, p.reach);
      // The nodes of the last class are in the order of their items. When
      // the items are ordered, each later line is too loose also, unless
      // it has glue without a limit. The last node starts after the break
      // when the items between them are discarded, and then its line can
      // have a negative count of such glue.
      if (fb == TOO_LOOSE && s.ordered && l > easy && s.fil[nd.start[nd.tail]] == k.fil) {
        prev = nd.tail;
        r = END;
        continue;
      }
    }
    if (fb == TOO_LOOSE) {
      prev = r;
      r = after;
      continue;
    }
    let bad = fb >> 2;
    let ends = bad > INF_BAD || k.cost == EJECT;
    let forced = ends && p.last && minimum == AWFUL && after == END && prev == END;
    if (bad <= p.threshold || forced) {
      let d = if (forced) { nd.total[r] } else { total_of(nd, p.o, k, r, bad, fb & 3) };
      if (d <= nd.least[fb & 3]) {
        nd = recorded(nd, fb & 3, d, r);
        minimum = if (d < minimum) { d } else { minimum };
      }
    }
    if (ends) {
      nd = without(nd, prev, r);
    } else {
      prev = r;
    }
    r = after;
  }
  return nd;
}

// The cost of a break at the item `i`, or `INFINITE` when the pass `p`
// cannot break there.
@inline
function cost_at(it: Items, p: Pass, i: i32): i32 {
  let k = it.kind[i];
  if (k == BOX || k == HYPHEN && !p.hyphens) {
    return INFINITE;
  }
  if (k <= FIL) {
    return if (i > 0 && is_kept(it.kind[i - 1])) { 0 } else { INFINITE };
  }
  return it.stretch[i];
}

// `nd` with `limit` active nodes at the most. The nodes with the largest
// totals leave the list. Of the nodes with one total, the last one leaves.
@noinline
function narrowed(own nd: Nodes, limit: i32): Nodes {
  while (nd.count > limit) {
    let worst = nd.head;
    let before = END;
    let prev = nd.head;
    let r = nd.next[nd.head];
    while (r != END) {
      if (nd.total[r] >= nd.total[worst]) {
        worst = r;
        before = prev;
      }
      prev = r;
      r = nd.next[r];
    }
    nd = without(nd, before, worst);
  }
  return nd;
}

// The nodes of one pass over the items. The active list is empty when the
// pass finds no set of lines.
function pass_of(it: Items, s: Sums, p: Pass): Nodes {
  let nd = start_nodes();
  let n = it.kind.len();
  for i in 0..n {
    let cost = cost_at(it, p, i);
    if (cost >= INFINITE) {
      continue;
    }
    let at_hyphen = it.kind[i] >= HYPHEN;
    nd = try_break(nd, s, p, i, cost, if (at_hyphen) { 4 } else { 0 }, if (at_hyphen) { it.width[i] as i64 } else { 0i64 });
    if (nd.head == END) {
      return nd;
    }
    if (p.o.active > 0 && nd.count > p.o.active) {
      nd = narrowed(nd, p.o.active);
    }
  }
  return try_break(nd, s, p, n, EJECT, 4, 0i64);
}
```

### The lines of a paragraph

`best_of` takes the first active node with the least total after the last break. `path_of` goes back from that node to the start and makes the lines.

```fern
<<pub function lines>>=
// The active node of `nd` with the least total, or -1.
function best_of(nd: Nodes): i32 {
  let best = END;
  let r = nd.head;
  while (r != END) {
    if (best == END || nd.total[r] < nd.total[best]) {
      best = r;
    }
    r = nd.next[r];
  }
  return best;
}

// The line of the items from `from` to the break at `to`, for a place of
// the width `width`.
function line_of(it: Items, s: Sums, from: i32, to: i32, width: i64, extra: i64): Line {
  let hyphen = if (to < it.kind.len() && it.kind[to] >= HYPHEN) { it.width[to] as i64 } else { 0i64 };
  let shortfall = width - (s.width[to] - s.width[from] + hyphen);
  let fil = s.fil[to] - s.fil[from];
  if (shortfall > 0i64 && fil != 0) {
    return Line { from: from, to: to, ratio: 0.0, fill: (shortfall / (fil as i64)) as i32, badness: 0 };
  }
  let room = if (shortfall > 0i64) { s.stretch[to] - s.stretch[from] } else { s.shrink[to] - s.shrink[from] };
  let bad = if (shortfall > 0i64) { stretched(shortfall, room + extra, 0) >> 2 } else { shrunk(-shortfall, room) >> 2 };
  let ratio = if (room <= 0i64) { 0.0 } else { shortfall as f64 / (room as f64) };
  return Line { from: from, to: to, ratio: if (ratio < -1.0) { -1.0 } else { ratio }, fill: 0, badness: bad };
}

// The lines of the path that ends at the node `best`.
function path_of(it: Items, s: Sums, p: Pass, nd: Nodes, best: i32): Line[] {
  let ends: i32[] = [];
  let r = best;
  while (nd.from[r] != END) {
    ends = ends.append(r);
    r = nd.from[r];
  }
  let out: Line[] = [];
  let k = ends.len() - 1;
  while (k >= 0) {
    let e = ends[k];
    let from = nd.from[e];
    out = out.append(line_of(it, s, nd.start[from], nd.pos[e], width_of(p, nd.line[from]), p.extra));
    k -= 1;
  }
  return out;
}

// The least quotient of `badness` that gives a badness of more than
// `threshold`, or -1 when no badness is more.
function reach_of(threshold: i32): i64 {
  if (threshold >= INF_BAD) {
    return -1i64;
  }
  let r = 0i64;
  let step = 1024i64;
  while (step > 0i64) {
    let next = r + step;
    if (next <= 1291i64 && cubed(next - 1i64) <= threshold) {
      r = next;
    }
    step >>= 1i64;
  }
  return r;
}

// The count of the passes for `o`.
function passes(o: Options): i32 {
  if (o.emergency_stretch <= 0) {
    return 2;
  }
  return if (o.first_stretch > 0 && o.first_stretch < o.emergency_stretch) { 4 } else { 3 };
}

// The pass with the number `number`: 1 does not break at a hyphen, 2 does,
// and each later pass adds a stretch for an emergency.
function pass_at(widths: i32[], o: Options, number: i32): Pass {
  let count = passes(o);
  let stretch = if (number == 3 && count == 4) { o.first_stretch } else { o.emergency_stretch };
  let extra = if (number >= 3) { stretch as i64 } else { 0i64 };
  let threshold = if (number == 1) { o.pretolerance } else { o.tolerance };
  let most = if (threshold > INF_BAD) { INF_BAD } else { threshold };
  return Pass { widths: widths, o: o, threshold: most, last: number == count, extra: extra, hyphens: number > 1, reach: reach_of(most) };
}

// The lines of the paragraph `it`. The line with the number `k` has the
// width `widths[k]`, and each line after the last width has the last width.
// With no width, the result has no line.
//
// The function always gives lines for a paragraph with an item. When no set
// of lines is in the tolerance, some lines are too wide or too loose, and
// their badness tells so.
pub function lines_shaped(it: Items, widths: i32[], o: Options): Paragraph {
  if (widths.len() == 0 || it.kind.len() == 0) {
    return Paragraph { lines: [], demerits: 0i64, pass: 0 };
  }
  let s = sums_of(it);
  let number = if (o.pretolerance >= 0) { 1 } else { 2 };
  let count = passes(o);
  while (number <= count) {
    let p = pass_at(widths, o, number);
    let nd = pass_of(it, s, p);
    let best = best_of(nd);
    if (best != END) {
      return Paragraph { lines: path_of(it, s, p, nd, best), demerits: nd.total[best], pass: number };
    }
    number += 1;
  }
  return Paragraph { lines: [], demerits: 0i64, pass: 0 };
}

// The lines of the paragraph `it` for lines of the width `width`.
pub function lines(it: Items, width: i32, o: Options): Paragraph {
  return lines_shaped(it, [width], o);
}
```

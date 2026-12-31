# Hyphenation

This module finds the places where a word can break at the end of a line. It uses the patterns of TeX, which are available for many languages. A module for each of these languages has its patterns:

| Module | Language |
|---|---|
| `std/hyphen/da` | Danish |
| `std/hyphen/de` | German |
| `std/hyphen/en_gb` | British English |
| `std/hyphen/en_us` | American English |
| `std/hyphen/es` | Spanish |
| `std/hyphen/fr` | French |
| `std/hyphen/it` | Italian |
| `std/hyphen/nl` | Dutch |
| `std/hyphen/pl` | Polish |
| `std/hyphen/pt` | Portuguese |
| `std/hyphen/uk` | Ukrainian |

The patterns are data of other authors. `licenses/hyphen/NOTICE.txt` has their names and their licences.

## Model

A program that sets text in lines must sometimes break a word. A dictionary of all the words of a language is large, and it does not have new words. Frank Liang found a smaller answer for TeX: a list of patterns. A pattern is a short group of letters with digits between them, such as `hy3ph` or `1tion`.

A word has a place before each letter, and each place has a value. Each pattern that is in the word gives its digits to the places where it is. A place keeps the largest value that it gets. A word can break at a place with an odd value. Thus a pattern with an odd digit permits a break, and a pattern with an even digit stops one. A dot in a pattern is the start or the end of the word.

The word `hyphenation` shows how the values compete. The pattern `1na` gives the place before `na` the value 1, and the pattern `n2at` gives it the value 2. Thus the word does not break there, and the result is `hy-phen-ation`.

A language also has a short list of exceptions. An exception is a full word with a hyphen at each break, such as `ta-ble`. The patterns do not change the breaks of a word that is in the list.

`compile(patterns, exceptions)` makes a `Patterns` value from the two lists. `compile_tex(source)` makes it from a pattern file of TeX. `p.breaks(word)` gives the offsets of the breaks, and `p.hyphenated(word, mark)` gives the word with a mark at each break. `p.breaks_in(text, from, to)` gives the breaks of a part of a text, so a program does not copy each word.

A break has 2 characters at the least before it and 3 characters after it, as in TeX. `p.with_min(left, right)` gives different counts, because some languages use 2 and 2.

The module puts the patterns into a trie. Each node of the trie also has the longest end of its letters that is the start of a pattern. Thus the module reads each character of a word one time, and it does not start again at each place.

## Contracts

- A list from another program is not trusted. No list and no word makes the module read outside an array or loop without an end.
- The time for a word is in proportion to the count of its characters. The time to compile the lists is in proportion to their length, for an alphabet of a usual size.
- A `HyphenError` has a reason, an offset and the name of a list. The offset is in the list of patterns or in the list of exceptions. For `compile_tex`, the offset is in the source.
- A pattern has 64 letters at the most, and so does an exception. The lists have 510 different letters at the most.
- A character of the TeX syntax in a list is an error: a percent sign, a backslash or a brace. A control character is an error also. A pattern file of TeX goes through `compile_tex`.
- `compile_tex` reads each `\patterns` group and each `\hyphenation` group of the source. It does not read other commands. A file that makes its patterns with macros is not in the scope of the module.
- Two digits together in a pattern are an error. A pattern or an exception with no letter is an error.
- A second pattern with the same letters replaces the first one, and a second exception replaces the first one.
- A letter in upper case has the breaks of the letter in lower case. The module uses the case rules of Unicode that are the same for all languages.
- A character that no pattern has is not a letter. A pattern is not found across such a character, so a digit or a hyphen in a word stops the patterns. An apostrophe stops them also, but the patterns of French, Italian and Ukrainian have the apostrophe. A program gives each part of a compound word to the module.
- An offset of a break is in bytes, and it is the start of a character.
- A word that is not UTF-8 has no break.
- `left` and `right` count characters, not bytes. A combining mark is one character.
- The function `patterns()` of the module of a language compiles the patterns each time. Call it one time and keep the result. The least counts at the ends of a word are those of the language.
- The module does not find the words of a text, and it does not know the language of a word.

## Executable example

```fern test name=std-hyphen-example
import "std/hyphen";
import "std/hyphen/en_us";
import "std/result";

function main(): i32 {
  // The patterns of American English.
  let english = en_us.patterns();
  if (english.hyphenated("hyphenation", "-") != "hy-phen-ation") {
    return 1;
  }
  // The exception list of the language has `ta-ble`.
  if (english.hyphenated("table", "-") != "ta-ble") {
    return 2;
  }
  // A break is an offset in bytes.
  let at = english.breaks("algorithm");
  if (at.len() != 2 || at[0] != 2 || at[1] != 4) {
    return 3;
  }
  // The patterns of a program: a break before `ba` and before `na`.
  let Ok(p) = hyphen.compile("1ba 1na", "") else {
    return 4;
  };
  // A break has 2 characters before it and 3 after it, unless the program
  // gives different counts.
  if (p.hyphenated("banana", "-") != "ba-nana") {
    return 5;
  }
  return if (p.with_min(1, 1).hyphenated("banana", "-") == "ba-na-na") { 0 } else { 6 };
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<pub struct HyphenError>>

<<the alphabet>>

<<the words of a list>>

<<one word>>

<<the trie>>

<<pub struct Patterns>>

<<pub function compile>>

<<the TeX source>>

<<the classes of a word>>

<<the places of a word>>

<<pub function breaks>>
```

### Module introduction

The limits of a list. A pattern of TeX has 63 letters at the most, and no language has an alphabet of 510 letters.

```fern
<<module introduction>>=
// This module finds the places where a word can break at the end of a line.
import "core/cmp";
import "core/error";
import "std/utf8";
import "std/result";
import "std/unicode";

// The largest count of the characters of one pattern or one exception.
pub const LETTERS: i32 = 64;

// The largest count of the different letters of the patterns.
pub const ALPHABET: i32 = 510;

// The class of the dot, which is the start or the end of a word.
const DOT: i32 = 1;
```

### Errors

An error has the offset of the word or the character that is not correct, the reason, and the list that the offset is in.

```fern
<<pub struct HyphenError>>=
// `list` tells what the offset is in: "patterns", "exceptions", or "source"
// for a pattern file of TeX.
pub struct HyphenError { offset: i32, reason: string, list: string }

impl error.Error for HyphenError {}

impl cmp.Display for HyphenError {}

pub function (e: HyphenError) message(): string {
  return "hyphen: " + e.reason + " at byte " + e.offset.to_string() + " of the " + e.list;
}

pub function (e: HyphenError) to_string(): string {
  return e.message();
}

function bad(offset: i32, reason: string): HyphenError {
  return HyphenError { offset: offset, reason: reason, list: "patterns" };
}

function in_exceptions(e: HyphenError): HyphenError {
  return HyphenError { ...e, list: "exceptions" };
}

function in_source(e: HyphenError): HyphenError {
  return HyphenError { ...e, list: "source" };
}
```

### The alphabet

The module gives each letter of the lists a small number, its class. The class 0 is for each character that no list has, and the class 1 is for the dot. A trie of classes is smaller than a trie of code points, and a node can keep its children as bits.

The letters of the lists are in lower case. After the module reads the lists, it gives the upper case form of each letter the class of the letter. Thus a word needs no change of case.

```fern
<<the alphabet>>=
// The letters of the patterns. Each letter has a class, which is a number
// from 2. `ascii` has the class of each ASCII byte. `letters` has the other
// letters, and `classes` has their classes. `count` is the largest class.
struct Alphabet { ascii: i32[], letters: i32[], classes: i32[], count: i32 }

function no_letters(): Alphabet {
  return Alphabet { ascii: __alloc_i32(128), letters: [], classes: [], count: DOT };
}

// The class of the character `cp` while the alphabet grows, or 0.
function class_of(a: Alphabet, cp: i32): i32 {
  if cp < 128 {
    return a.ascii[cp];
  }
  for i in 0..a.letters.len() {
    if a.letters[i] == cp {
      return a.classes[i];
    }
  }
  return 0;
}

// `a` with the class `class` for the character `cp`.
function with_class(own a: Alphabet, cp: i32, class: i32): Alphabet {
  let count = if class > a.count { class } else { a.count };
  if cp < 128 {
    let ascii = a.ascii;
    a = Alphabet { ...a, ascii: [] };
    return Alphabet { ...a, ascii: ascii.with(cp, class), count: count };
  }
  let letters = a.letters;
  let classes = a.classes;
  a = Alphabet { ...a, letters: [], classes: [] };
  return Alphabet { ...a, letters: letters.append(cp), classes: classes.append(class), count: count };
}

// `a` with a class for the letter `cp`.
function with_letter(own a: Alphabet, cp: i32): Alphabet {
  if class_of(a, cp) != 0 {
    return a;
  }
  let class = a.count + 1;
  return with_class(a, cp, class);
}

// The upper case form of the letter `cp`.
function upper_of(cp: i32): i32 {
  return match utf8.char_from_i32(cp) { Some(c) => c.to_upper() as i32, None => cp };
}

// The lower case form of the letter `cp`.
function lower_of(cp: i32): i32 {
  if cp < 128 {
    return if cp >= 65 && cp <= 90 { cp + 32 } else { cp };
  }
  return match utf8.char_from_i32(cp) { Some(c) => c.to_lower() as i32, None => cp };
}

// `a` with the upper case form of each letter in the class of the letter.
function with_upper_case(own a: Alphabet): Alphabet {
  for cp in 97..123 {
    let class = a.ascii[cp];
    if class != 0 && a.ascii[cp - 32] == 0 {
      a = with_class(a, cp - 32, class);
    }
  }
  let count = a.letters.len();
  for i in 0..count {
    let upper = upper_of(a.letters[i]);
    let class = a.classes[i];
    if class_of(a, upper) == 0 {
      a = with_class(a, upper, class);
    }
  }
  return a;
}

// `a` with its letters that are not ASCII in order, for a binary search.
function in_order(own a: Alphabet): Alphabet {
  let letters = a.letters;
  let classes = a.classes;
  a = Alphabet { ...a, letters: [], classes: [] };
  for i in 1..letters.len() {
    let cp = letters[i];
    let class = classes[i];
    let j = i;
    while j > 0 && letters[j - 1] > cp {
      letters = letters.with(j, letters[j - 1]);
      classes = classes.with(j, classes[j - 1]);
      j -= 1;
    }
    letters = letters.with(j, cp);
    classes = classes.with(j, class);
  }
  return Alphabet { ...a, letters: letters, classes: classes };
}
```

### The words of a list

White space is between the words of a list. The first pass of the compiler reads each word and collects the letters.

```fern
<<the words of a list>>=
function is_space(b: u8): bool {
  return b == 32u8 || b >= 9u8 && b <= 13u8;
}

// The start of the word of `b` at `from` or after it, or the length of `b`.
function word_start(b: [u8], from: i32): i32 {
  let i = from;
  while i < b.len() && is_space(b[i]) {
    i += 1;
  }
  return i;
}

// The end of the word of `b` that starts at `from`.
function word_end(b: [u8], from: i32): i32 {
  let i = from;
  while i < b.len() && !is_space(b[i]) {
    i += 1;
  }
  return i;
}

// True for an ASCII character that a list cannot have: a control character
// or a character of the TeX syntax.
@inline
function is_syntax(c: i32): bool {
  return c < 32 || c == 37 || c == 92 || c == 123 || c == 125 || c == 127;
}

// The character of `b` at `i` in lower case, and its length in bytes. A
// character of the TeX syntax is an error: a pattern file must go through
// `compile_tex`.
function letter_at(b: [u8], i: i32): Result[(i32, i32), HyphenError] {
  let c = b[i] as i32;
  if c >= 128 {
    let Some((cp, size)) = utf8.decode_bytes_at(b, i) else {
      return Err(bad(i, "the text is not UTF-8"));
    };
    return Ok((lower_of(cp), size));
  }
  if is_syntax(c) {
    return Err(bad(i, "a character is not a letter"));
  }
  return Ok((if c >= 65 && c <= 90 { c + 32 } else { c }, 1));
}

// True for a character of a pattern that is not a letter: a digit or a dot.
function is_mark(cp: i32): bool {
  return cp == 46 || cp >= 48 && cp <= 57;
}

// `a` with the letters of the word of `text` from `from` to `to`.
function with_letters(own a: Alphabet, text: [u8], from: i32, to: i32, exception: bool): Result[Alphabet, HyphenError] {
  let i = from;
  let count = 0;
  while i < to {
    let (cp, size) = letter_at(text, i)?;
    i += size;
    if if exception { cp == 45 } else { is_mark(cp) } {
      continue;
    }
    count += 1;
    a = with_letter(a, cp);
  }
  if count == 0 || count > LETTERS {
    return Err(bad(from, if count == 0 { "a word has no letter" } else { "a word has too many letters" }));
  }
  if a.count > ALPHABET + 1 {
    return Err(bad(from, "the patterns have too many different letters"));
  }
  return Ok(a);
}

// `a` with the letters of each word of the list `text`.
function with_alphabet(own a: Alphabet, text: string, exception: bool): Result[Alphabet, HyphenError] {
  let b = text.as_bytes();
  let from = word_start(b, 0);
  while from < b.len() {
    let to = word_end(b, from);
    a = with_letters(a, b, from, to, exception)?;
    from = word_start(b, to);
  }
  return Ok(a);
}
```

### A pattern and an exception

The second pass makes a `Word` from each pattern and each exception.

An exception becomes a pattern of the full word, with a dot at each end. Each place between two letters gets the value 11 for a break or the value 10 for no break. The two values are larger than each digit, so the exception wins at each place.

```fern
<<one word>>=
// A pattern or an exception: the classes of its characters and its
// operations. An operation is a place in the word and a value: the place
// times 16, plus the value.
struct Word { syms: i32[], ops: i32[] }

// The pattern of `text` from `from` to `to`. A digit is the value of the
// place before the next character.
function pattern_at(a: Alphabet, text: [u8], from: i32, to: i32): Result[Word, HyphenError] {
  let syms: i32[] = [];
  let ops: i32[] = [];
  let digit = false;
  let i = from;
  while i < to {
    let (cp, size) = letter_at(text, i)?;
    let value = cp - 48;
    if value >= 0 && value <= 9 {
      if digit {
        return Err(bad(i, "a pattern has two digits together"));
      }
      if value > 0 {
        ops = ops.append(syms.len() << 4 | value);
      }
    } else {
      syms = syms.append(if cp == 46 { DOT } else { class_of(a, cp) });
    }
    digit = value >= 0 && value <= 9;
    i += size;
  }
  return Ok(Word { syms: syms, ops: ops });
}

// The value of a place of an exception: a break, or no break. The two are
// larger than each value of a pattern.
const BREAK: i32 = 11;

const NO_BREAK: i32 = 10;

// The exception of `text` from `from` to `to`, as a pattern of the full
// word that has a value for each place between two letters.
function exception_at(a: Alphabet, text: [u8], from: i32, to: i32): Result[Word, HyphenError] {
  let syms: i32[] = [DOT];
  let ops: i32[] = [];
  let value = 0;
  let i = from;
  while i < to {
    let (cp, size) = letter_at(text, i)?;
    i += size;
    if cp == 45 {
      value = BREAK;
      continue;
    }
    if value != 0 {
      ops = ops.append(syms.len() << 4 | value);
    }
    syms = syms.append(class_of(a, cp));
    value = NO_BREAK;
  }
  return Ok(Word { syms: syms.append(DOT), ops: ops });
}
```

### The trie

The trie grows one word at a time. A node keeps its children in a linked list, which is slow to read but fast to change.

```fern
<<the trie>>=
// The trie of the patterns while it grows. The node `n` is for the
// characters from the root to it. `sym[n]` is its last character,
// `child[n]` is its first child and `sibling[n]` is the next child of its
// parent. `op[n]` is the place in `ops` of the operations of the pattern
// that ends at the node, or -1. In `ops` a count comes before the
// operations of a pattern.
struct Trie { sym: i32[], child: i32[], sibling: i32[], op: i32[], ops: i32[] }

function root_only(): Trie {
  return Trie { sym: [0], child: [-1], sibling: [-1], op: [-1], ops: [] };
}

// The child of `node` for the class `sym`, or -1.
function child_of(t: Trie, node: i32, sym: i32): i32 {
  let c = t.child[node];
  while c >= 0 && t.sym[c] != sym {
    c = t.sibling[c];
  }
  return c;
}

// `t` with a new child of `node` for the class `sym`. The child is the
// last node.
function with_child(own t: Trie, node: i32, sym: i32): Trie {
  let syms = t.sym;
  let child = t.child;
  let sibling = t.sibling;
  let op = t.op;
  t = Trie { ...t, sym: [], child: [], sibling: [], op: [] };
  let made = syms.len();
  sibling = sibling.append(child[node]);
  child = child.with(node, made).append(-1);
  return Trie { ...t, sym: syms.append(sym), child: child, sibling: sibling, op: op.append(-1) };
}

// `t` with the word `w`. A second pattern of the same characters replaces
// the first one.
function with_word(own t: Trie, w: Word): Trie {
  let node = 0;
  for sym in w.syms {
    let c = child_of(t, node, sym);
    if c < 0 {
      t = with_child(t, node, sym);
      c = t.sym.len() - 1;
    }
    node = c;
  }
  let op = t.op;
  let ops = t.ops;
  t = Trie { ...t, op: [], ops: [] };
  op = op.with(node, ops.len());
  ops = ops.append(w.ops.len());
  for e in w.ops {
    ops = ops.append(e);
  }
  return Trie { ...t, op: op, ops: ops };
}

// `t` with each word of the list `text`.
function with_words(own t: Trie, a: Alphabet, text: string, exception: bool): Result[Trie, HyphenError] {
  let b = text.as_bytes();
  let from = word_start(b, 0);
  while from < b.len() {
    let to = word_end(b, from);
    let w = if exception { exception_at(a, b, from, to)? } else { pattern_at(a, b, from, to)? };
    t = with_word(t, w);
    from = word_start(b, to);
  }
  return Ok(t);
}
```

### The patterns of a language

`packed` changes the trie into arrays that are fast to read. The nodes are in the order of their depth, and the children of a node are together. A node has one bit for each class that has a child. The module counts the bits below the bit of a class to find the child for the class. Thus a step is a mask, a count of bits and an add. A language with less than 64 letters has one 64-bit word for each node.

`linked` gives each node the node to fall back to, as in the algorithm of Aho and Corasick. It also joins the operations of a node with the operations of the node that it falls back to. Thus one read at a node gives the values of each pattern that ends there.

```fern
<<pub struct Patterns>>=
// The patterns of a language, ready for words.
//
// `ascii`, `letters` and `classes` are the alphabet: the class of each
// ASCII byte, and the other letters in order with their classes.
//
// The trie has its nodes in the order of their depth, and the children of a
// node are together, in the order of their classes. For the node `s`,
// `masks` has `width` words with one bit for each class that has a child,
// and `first[s]` is the first child.
//
// `fail[s]` is the node of the longest end of the characters of `s` that
// is the start of a pattern. `out[s]` is the place in `ops` of the
// operations of each pattern that ends where `s` ends, or -1. In `ops` a
// count comes before the operations of a node. An operation is a count of
// characters back from the end, times 16, plus a value.
//
// `left` and `right` are the least counts of the characters before and
// after a break.
pub struct Patterns { ascii: i32[], letters: i32[], classes: i32[], width: i32, masks: u64[], first: i32[], fail: i32[], out: i32[], ops: i32[], left: i32, right: i32 }

// The children of `node` in the order of their classes.
function children_of(t: Trie, node: i32): i32[] {
  let kids: i32[] = [];
  let c = t.child[node];
  while c >= 0 {
    let j = kids.len();
    kids = kids.append(c);
    while j > 0 && t.sym[kids[j - 1]] > t.sym[c] {
      kids = kids.with(j, kids[j - 1]);
      j -= 1;
    }
    kids = kids.with(j, c);
    c = t.sibling[c];
  }
  return kids;
}

// `masks` with the `width` words of a node that has the children `kids`.
function with_masks(own masks: u64[], t: Trie, kids: i32[], width: i32): u64[] {
  for w in 0..width {
    let word = 0u64;
    for c in kids {
      if t.sym[c] >> 6 == w {
        word |= 1u64 << (t.sym[c] & 63) as u64;
      }
    }
    masks = masks.append(word);
  }
  return masks;
}

// The node after the node `s` for the class `c`, or -1, in a trie whose
// nodes have more than one word of bits.
function next_wide(p: Patterns, s: i32, c: i32): i32 {
  let from = s * p.width;
  let w = c >> 6;
  let bit = 1u64 << (c & 63) as u64;
  if (p.masks[from + w] & bit) == 0u64 {
    return -1;
  }
  let rank = __popcount64(p.masks[from + w] & bit - 1u64);
  for k in 0..w {
    rank += __popcount64(p.masks[from + k]);
  }
  return p.first[s] + rank;
}

// The child of the node `s` for the class `c`, or -1. The class 0 has no
// bit, so a character that no pattern has gives -1.
@inline
function next(p: Patterns, s: i32, c: i32): i32 {
  if p.width != 1 {
    return next_wide(p, s, c);
  }
  let mask = p.masks[s];
  let bit = 1u64 << c as u64;
  if (mask & bit) == 0u64 {
    return -1;
  }
  return p.first[s] + __popcount64(mask & bit - 1u64);
}

// The node after the node `s` for the class `c`: the node of the longest
// end of the characters that is the start of a pattern.
@inline
function step(p: Patterns, s: i32, c: i32): i32 {
  let at = s;
  let t = next(p, at, c);
  while t < 0 && at != 0 {
    at = p.fail[at];
    t = next(p, at, c);
  }
  return if t < 0 { 0 } else { t };
}

// The trie `t` with its nodes in the order of their depth. `order` has the
// node of `t` for each new node, and `parent` has the new parent.
struct Layout { order: i32[], parent: i32[], masks: u64[], first: i32[] }

function laid_out(t: Trie, width: i32): Layout {
  let order: i32[] = [0];
  let parent: i32[] = [0];
  let masks: u64[] = [];
  let first: i32[] = [];
  let k = 0;
  while k < order.len() {
    let kids = children_of(t, order[k]);
    first = first.append(order.len());
    masks = with_masks(masks, t, kids, width);
    for c in kids {
      order = order.append(c);
      parent = parent.append(k);
    }
    k += 1;
  }
  return Layout { order: order, parent: parent, masks: masks, first: first };
}

// `list` with the operation `e`: a place keeps its larger value.
function with_op(own list: i32[], e: i32): i32[] {
  for i in 0..list.len() {
    if list[i] >> 4 == e >> 4 {
      return if list[i] < e { list.with(i, e) } else { list };
    }
  }
  return list.append(e);
}

// `ops` with the operations of a node of the depth `depth`: those at `from`
// of the node that it falls back to, and those at `own` of the trie `t` for
// the pattern that ends at the node. `from` can be -1.
function with_ops(own ops: i32[], t: Trie, own: i32, depth: i32, from: i32): i32[] {
  let list: i32[] = [];
  if from >= 0 {
    for k in 0..ops[from] {
      list = list.append(ops[from + 1 + k]);
    }
  }
  for k in 0..t.ops[own] {
    let e = t.ops[own + 1 + k];
    list = with_op(list, depth - (e >> 4) << 4 | e & 15);
  }
  ops = ops.append(list.len());
  for e in list {
    ops = ops.append(e);
  }
  return ops;
}

// `p` with the node that each node falls back to, and the operations of
// each node. A node is after its parent and after the node that it falls
// back to, so one pass in the order of the nodes makes them.
function linked(own p: Patterns, t: Trie, l: Layout): Patterns {
  let fail: i32[] = [0];
  let out: i32[] = [-1];
  let depth: i32[] = [0];
  let ops: i32[] = [];
  for v in 1..l.order.len() {
    let u = l.parent[v];
    let f = if u == 0 { 0 } else { step(Patterns { ...p, fail: fail }, fail[u], t.sym[l.order[v]]) };
    let own = t.op[l.order[v]];
    depth = depth.append(depth[u] + 1);
    fail = fail.append(f);
    if own < 0 {
      out = out.append(out[f]);
    } else {
      out = out.append(ops.len());
      ops = with_ops(ops, t, own, depth[v], out[f]);
    }
  }
  return Patterns { ...p, fail: fail, out: out, ops: ops };
}

// The patterns of the trie `t` and the alphabet `a`.
function packed(t: Trie, a: Alphabet): Patterns {
  let width = (a.count >> 6) + 1;
  let l = laid_out(t, width);
  let p = Patterns { ascii: a.ascii, letters: a.letters, classes: a.classes, width: width, masks: l.masks, first: l.first, fail: [], out: [], ops: [], left: 2, right: 3 };
  return linked(p, t, l);
}
```

### The compiler

`compile` reads each list two times: one time for the letters and one time for the words.

```fern
<<pub function compile>>=
// The patterns of the list `patterns` and the list `exceptions`. White
// space is between the words of a list.
//
// A pattern has letters, dots and digits, as in a pattern file of TeX:
// `.hy3ph` or `1tion`. A dot is the start or the end of a word. A digit is
// the value of the place before the next letter.
//
// An exception is a word with a hyphen at each break: `ta-ble`. An
// exception with no hyphen never breaks.
pub function compile(patterns: string, exceptions: string): Result[Patterns, HyphenError] {
  let a = with_alphabet(no_letters(), patterns, false)?;
  a = with_alphabet(a, exceptions, true).map_err(in_exceptions)?;
  let t = with_words(root_only(), a, patterns, false)?;
  t = with_words(t, a, exceptions, true).map_err(in_exceptions)?;
  return Ok(packed(t, in_order(with_upper_case(a))));
}

// Patterns that break no word.
pub function none(): Patterns {
  return packed(root_only(), no_letters());
}

// `p` with `left` as the least count of the characters before a break, and
// `right` as the least count after it. Each is 1 at the least.
pub function (p: Patterns) with_min(left: i32, right: i32): Patterns {
  return Patterns { ...p, left: if left < 1 { 1 } else { left }, right: if right < 1 { 1 } else { right } };
}
```

### A pattern file of TeX

A pattern file of TeX has comments, a `\patterns` group and a `\hyphenation` group. The patterns and the exceptions in the groups have the form that `compile` reads. The module keeps the bytes of the groups in their places and puts a space in each other place. Thus the offset of an error is an offset in the source.

```fern
<<the TeX source>>=
// `source` with spaces in the place of each comment of TeX: a percent sign
// and the characters to the end of its line.
function no_comments(source: string): u8[] {
  let b = source.as_bytes();
  let out = __alloc_u8(b.len());
  let comment = false;
  for i in 0..b.len() {
    let c = b[i];
    if c == 10u8 {
      comment = false;
    } else if c == 37u8 {
      comment = true;
    }
    out = out.with(i, if comment { 32u8 } else { c });
  }
  return out;
}

// True when `b` has the bytes `n` at `i`.
function has_at(b: [u8], n: [u8], i: i32): bool {
  for k in 0..n.len() {
    if b[i + k] != n[k] {
      return false;
    }
  }
  return true;
}

// The offset of `name` in `b` at `from` or after it, or -1.
function found(b: [u8], name: string, from: i32): i32 {
  let n = name.as_bytes();
  let i = from;
  while i + n.len() <= b.len() {
    if b[i] == n[0] && has_at(b, n, i) {
      return i;
    }
    i += 1;
  }
  return -1;
}

// `b` with a space in the place of each byte that is not in a group of the
// command `name`. A group is the text from the brace after the command to
// the next closing brace. Thus an offset in the result is an offset in `b`.
function groups_of(b: [u8], name: string): Result[string, HyphenError] {
  let out = __alloc_u8(b.len());
  for i in 0..b.len() {
    out = out.with(i, 32u8);
  }
  let at = found(b, name, 0);
  while at >= 0 {
    let from = at + name.len();
    let end = from;
    while end < b.len() && b[end] != 125u8 {
      end += 1;
    }
    if end == b.len() {
      return Err(bad(at, "a group has no end"));
    }
    for i in from..end {
      out = out.with(i, b[i]);
    }
    at = found(b, name, end);
  }
  return match utf8.from_bytes(out) { Ok(text) => Ok(text), Err(e) => Err(bad(e.offset, "the text is not UTF-8")) };
}

function tex(source: string): Result[Patterns, HyphenError] {
  let b = no_comments(source);
  if found(b, "\\patterns{", 0) < 0 {
    return Err(bad(0, "the source has no patterns"));
  }
  let patterns = groups_of(b, "\\patterns{")?;
  return compile(patterns, groups_of(b, "\\hyphenation{")?);
}

// The patterns of a pattern file of TeX: the words of each `\patterns`
// group, and the words of each `\hyphenation` group as the exceptions. A
// comment starts at a percent sign. The function does not read other
// commands, and a file with no `\patterns` group is an error.
pub function compile_tex(source: string): Result[Patterns, HyphenError] {
  return tex(source).map_err(in_source);
}
```

### The classes of a word

A word with a character that is not ASCII takes this path. The module finds the class of the character with a binary search, and it records the offset of each character.

```fern
<<the classes of a word>>=
// The class of the character `cp`, which is not ASCII.
function class_at(p: Patterns, cp: i32): i32 {
  let lo = 0;
  let hi = p.letters.len();
  while lo < hi {
    let mid = lo + hi >> 1;
    if p.letters[mid] < cp {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  return if lo < p.letters.len() && p.letters[lo] == cp { p.classes[lo] } else { 0 };
}

// A word with a character that is not ASCII. `cls` has the class of a dot,
// the class of each character, and the class of a dot. `at` has the offset
// of each character and the length of the word. `cls` is empty for a word
// that is not UTF-8.
struct Read { cls: i32[], at: i32[] }

function read(p: Patterns, b: [u8]): Read {
  let cls: i32[] = [DOT];
  let at: i32[] = [];
  let i = 0;
  while i < b.len() {
    let Some((cp, size)) = utf8.decode_bytes_at(b, i) else {
      return Read { cls: [], at: [] };
    };
    cls = cls.append(if cp < 128 { p.ascii[cp] } else { class_at(p, cp) });
    at = at.append(i);
    i += size;
  }
  return Read { cls: cls.append(DOT), at: at.append(i) };
}
```

### The places of a word

`places_ascii` is the usual path. It walks the trie with the bytes of the word and makes no array of classes.

```fern
<<the places of a word>>=
// `places` with the operations at `o` of the patterns that end before the
// place `end`: each place gets the larger value.
function marked(own places: u8[], ops: i32[], o: i32, end: i32): u8[] {
  for k in 0..ops[o] {
    let e = ops[o + 1 + k];
    let at = end - (e >> 4);
    let value = (e & 15) as u8;
    if places[at] < value {
      places = places.with(at, value);
    }
  }
  return places;
}

// The value of each place of the word with the classes `cls`. The place `k`
// is before the character `k`. An odd value is a break.
function places_of(p: Patterns, cls: i32[]): u8[] {
  let n = cls.len();
  let places = __alloc_u8(n + 1);
  let s = 0;
  for j in 0..n {
    s = step(p, s, cls[j]);
    if p.out[s] >= 0 {
      places = marked(places, p.ops, p.out[s], j + 1);
    }
  }
  return places;
}

// The value of each place of the word `b` with a dot before it and a dot
// after it, as `places_of` gives it. The array is empty for a word with a
// character that is not ASCII.
function places_ascii(p: Patterns, b: [u8]): u8[] {
  let n = b.len() + 2;
  let places = __alloc_u8(n + 1);
  let s = step(p, 0, DOT);
  if p.out[s] >= 0 {
    places = marked(places, p.ops, p.out[s], 1);
  }
  for i in 0..b.len() {
    if b[i] >= 128u8 {
      return __alloc_u8(0);
    }
    s = step(p, s, p.ascii[b[i] as i32]);
    if p.out[s] >= 0 {
      places = marked(places, p.ops, p.out[s], i + 2);
    }
  }
  s = step(p, s, DOT);
  return if p.out[s] >= 0 { marked(places, p.ops, p.out[s], n) } else { places };
}
```

### The breaks of a word

```fern
<<pub function breaks>>=
// The breaks of the word `b`, which has a character that is not ASCII.
function breaks_wide(p: Patterns, b: [u8]): i32[] {
  let out: i32[] = [];
  let r = read(p, b);
  let count = r.cls.len() - 2;
  if count < p.left + p.right {
    return out;
  }
  let places = places_of(p, r.cls);
  for k in p.left..count - p.right + 1 {
    if (places[k + 1] & 1u8) != 0u8 {
      out = out.append(r.at[k]);
    }
  }
  return out;
}

// The breaks of the word `b`.
function breaks_of(p: Patterns, b: [u8]): i32[] {
  let out: i32[] = [];
  if b.len() < p.left + p.right {
    return out;
  }
  let places = places_ascii(p, b);
  if places.len() == 0 {
    return breaks_wide(p, b);
  }
  for k in p.left..b.len() - p.right + 1 {
    if (places[k + 1] & 1u8) != 0u8 {
      out = out.append(k);
    }
  }
  return out;
}

// The offsets in `word` where a line can break with a hyphen, in order.
// An offset is in bytes, and it is the start of a character.
pub function (p: Patterns) breaks(word: string): i32[] {
  return breaks_of(p, word.as_bytes());
}

// The breaks of the part of `text` from `from` to `to`, as offsets in
// `text`. A part that is not in the text has no break.
pub function (p: Patterns) breaks_in(text: string, from: i32, to: i32): i32[] {
  if from < 0 || to > text.len() || from > to {
    return [];
  }
  let out = breaks_of(p, text.as_bytes()[from:to]);
  for i in 0..out.len() {
    out = out.with(i, out[i] + from);
  }
  return out;
}

// `word` with `mark` at each break. With a soft hyphen as the mark, a
// program that shows the text can break the word.
pub function (p: Patterns) hyphenated(word: string, mark: string): string {
  let at = p.breaks(word);
  if at.len() == 0 {
    return word;
  }
  let b = word.as_bytes();
  let out = __alloc_u8(0);
  let next = 0;
  for i in 0..b.len() {
    if next < at.len() && at[next] == i {
      out = out.concat(mark.bytes());
      next += 1;
    }
    out = out.append(b[i]);
  }
  return match utf8.from_bytes(out) { Ok(text) => text, Err(_) => word };
}
```

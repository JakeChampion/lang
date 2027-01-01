# Byte-level BPE tokenizers

This module changes text to the token numbers of a language model, and token numbers to text. It reads the `tokenizer.json` file of the Hugging Face `tokenizers` library.

## Model

A tokenizer has a vocabulary of pieces, an ordered list of merges and a small set of added tokens. `encode` finds the added tokens in the text. It splits the text between them into words, and it changes each word to the pieces of its bytes. Then it joins pairs of pieces in the order of the merges. `decode` joins the bytes of the pieces.

The module supports the BPE model with byte-level pieces: the tokenizer of GPT-2 and of the models that use its form, such as SmolLM2. It also supports the form of CLIP, where the last byte of a word has its own pieces with `</w>` at the end. The split of the text into words is the split of the byte-level pre-tokenizer, or one of the patterns that the module has. The module has each split as code, because `std/regex` has no look-ahead.

## Contracts

A file can have a normalizer, a pre-tokenizer, a model, a decoder or a post-processor that the module does not have. For such a file, `parse` returns `Unsupported` with the name of the part. It does not guess.

`encode` gives the token numbers that the `tokenizers` library gives for the same file and text. It adds no token at the start or at the end, also when the post-processor of the file adds such tokens. A byte that has no piece in the vocabulary gives no token.

`decode` changes bytes that are not UTF-8 to U+FFFD. For a file of the CLIP form, the text has `</w>` after each word, as the library gives it. A `Stream` gives the text of one token at a time. It keeps the bytes of a character that is not complete until the next token. The texts of a stream, one after the other, are the text of `decode` when the tokens are the tokens of a text.

## Executable example

```fern test name=std-ai-tokenizer-example
import "std/ai/tokenizer";

function main(): i32 {
  // The pieces of the bytes "a", "b" and " ", which the file writes as U+0120.
  let file = "{\"normalizer\":null,\"pre_tokenizer\":{\"type\":\"ByteLevel\",\"add_prefix_space\":false,\"use_regex\":true},\"post_processor\":null,\"decoder\":{\"type\":\"ByteLevel\"},\"added_tokens\":[{\"id\":0,\"content\":\"<end>\",\"special\":true}],\"model\":{\"type\":\"BPE\",\"vocab\":{\"<end>\":0,\"a\":1,\"b\":2,\"\\u0120\":3,\"ab\":4,\"\\u0120ab\":5},\"merges\":[\"a b\",\"\\u0120 ab\"]}}";
  let Ok(t) = tokenizer.parse(file) else { return 1; };
  let ids = t.encode("ab ab<end>b");
  if (ids.len() != 4 || ids[0] != 4 || ids[1] != 5 || ids[2] != 0 || ids[3] != 2) { return 2; }
  if (t.decode(ids, false) != "ab ab<end>b") { return 3; }
  if (t.decode(ids, true) != "ab abb") { return 4; }
  return 0;
}
```

## Module assembly

The root chunk preserves the declaration order. The chunks below contain the complete implementation.

```fern
<<*>>=
<<module introduction>>

<<dependencies>>

<<errors>>

<<tokenizer>>

<<byte pieces>>

<<file parts>>

<<vocabulary>>

<<parse>>

<<characters>>

<<words>>

<<merges>>

<<encode>>

<<decode>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module changes text to the token numbers of a language model, and
// token numbers to text.
```

### `dependencies`

```fern
<<dependencies>>=
import "core/cmp";
import "core/error";
import "core/map";
import "std/json";
import "std/number_parse";
import "std/unicode";
import "std/utf8";
```

### `errors`

```fern
<<errors>>=
// Why a file is not a tokenizer file that this module reads.
pub enum Error {
  // The file is not a JSON object.
  NotJson,
  // The file does not have the part of the string, or the part has a wrong
  // type.
  Missing(string),
  // The part of the first string has the type or the setting of the second
  // string, which the module does not support.
  Unsupported(string, string),
  // The vocabulary does not have a piece that the string describes.
  BadPiece(string),
}

pub function (e: Error) message(): string {
  match e {
    NotJson => {
      return "tokenizer: the file is not a JSON object";
    },
    Missing(part) => {
      return "tokenizer: the file has no correct " + part;
    },
    Unsupported(part, kind) => {
      return "tokenizer: the " + part + " is " + kind + ", which is not supported";
    },
    BadPiece(what) => {
      return "tokenizer: the vocabulary has no correct " + what;
    }
  }
}

pub function (e: Error) to_string(): string {
  e.message()
}

impl error.Error for Error {}

impl cmp.Display for Error {}
```

### `tokenizer`

```fern
<<tokenizer>>=
// A token that the text has as it is, such as a mark of a chat template.
struct Added { text: string, id: i32 }

// `pieces[id]` has the bytes of the token `id`, and `special[id]` tells
// whether `decode` can leave it out. `names` has the token of each piece,
// as the file writes it. `bytes[b]` is the token of the byte `b`, and
// `ends[b]` is its token at the end of a word.
// `ranks` has the place of each merge in the list, by its pair of tokens,
// and `joined[place]` is the token that the merge makes. `added` has the
// longest text first. `late` has the added tokens that `encode` finds after
// the normalizer, also with the longest text first.
pub struct Tokenizer { pieces: u8[][], special: bool[], names: Map[string, i32], bytes: i32[], ends: i32[], ranks: Map[i64, i32], joined: i32[], added: Added[], late: Added[], steps: i32, words: i32, letters: i32[], numbers: i32[], spaces: i32[] }

// The number of tokens.
pub function (t: Tokenizer) len(): i32 {
  t.pieces.len()
}

// The token of the piece `piece`, as the file writes it.
pub function (t: Tokenizer) id_of(piece: string): Option[i32] {
  t.names.get(piece)
}
```

### `byte pieces`

```fern
<<byte pieces>>=
// A byte-level file writes each byte as one character. A byte that is a
// visible character of Latin-1 is that character. Each other byte, in
// order, is a character from U+0100.
function own_char(b: i32): bool {
  b >= 33 && b <= 126 || b >= 161 && b <= 172 || b >= 174 && b <= 255
}

// The byte of the character `cp` of a piece, or -1.
function byte_of(cp: i32): i32 {
  if own_char(cp) {
    return cp;
  }
  let n = cp - 256;
  if n >= 0 && n <= 32 {
    return n;
  }
  if n >= 33 && n <= 66 {
    return 127 + n - 33;
  }
  if n == 67 {
    return 173;
  }
  -1
}

// The bytes of the piece `piece`. A piece with a character that is not
// the character of a byte keeps its own bytes.
function piece_bytes(piece: string): u8[] {
  let raw = piece.as_bytes();
  let out: u8[] = [];
  let i = 0;
  while i < raw.len() {
    let (cp, width) = char_at(raw, i);
    let b = byte_of(cp);
    if b < 0 {
      let own: u8[] = [];
      for x in raw {
        own = own.append(x);
      }
      return own;
    }
    out = out.append(b as u8);
    i += width;
  }
  out
}
```

### `file parts`

```fern
<<file parts>>=
// The `type` of the part `v`: "null" for no part, and "" for a part with
// no type.
function kind_of(v: Option[json.JsonValue]): string {
  match v {
    None => {
      return "null";
    },
    Some(json.JNull) => {
      return "null";
    },
    Some(json.JObject(o)) => {
      let Some(json.JString(kind)) = o.get("type") else {
        return "";
      };
      return kind;
    },
    Some(_) => {
      return "";
    }
  }
}

function flag(o: json.JsonObject, name: string, fallback: bool): bool {
  let Some(json.JBool(b)) = o.get(name) else {
    return fallback;
  };
  b
}

// What the normalizer does with the text: nothing, or NFC, or NFC with one
// space for each run of white space and with small letters.
const KEPT: i32 = 0;

const COMPOSED: i32 = 1;

const FOLDED: i32 = 2;

// The field `name` of `o` when it is a string.
function text_in(o: json.JsonObject, name: string): string {
  let Some(json.JString(text)) = o.get(name) else {
    return "";
  };
  text
}

// The regular expression in the field `pattern` of `o`.
function pattern_in(o: json.JsonObject): string {
  let Some(json.JObject(p)) = o.get("pattern") else {
    return "";
  };
  text_in(p, "Regex")
}

// Whether `steps` are NFC, then one space for white space, then small
// letters.
function folds(steps: json.JsonValue[]): bool {
  if steps.len() != 3 || kind_of(Some(steps[0])) != "NFC" || kind_of(Some(steps[1])) != "Replace" || kind_of(Some(steps[2])) != "Lowercase" {
    return false;
  }
  let json.JObject(space) = steps[1] else {
    return false;
  };
  pattern_in(space) == "\\s+" && text_in(space, "content") == " "
}

function normalizer(all: json.JsonObject): Result[i32, Error] {
  let kind = kind_of(all.get("normalizer"));
  if kind == "null" {
    return Ok(KEPT);
  }
  if kind == "NFC" {
    return Ok(COMPOSED);
  }
  if kind != "Sequence" {
    return Err(Unsupported("normalizer", kind));
  }
  let Some(json.JObject(o)) = all.get("normalizer") else {
    return Err(Missing("normalizer"));
  };
  let Some(json.JArray(steps)) = o.get("normalizers") else {
    return Err(Missing("normalizer.normalizers"));
  };
  if !folds(steps) {
    return Err(Unsupported("normalizer", "a Sequence that is not NFC, Replace and Lowercase"));
  }
  Ok(FOLDED)
}

// A byte-level step must not add a space, and it must split the text.
function byte_level(v: json.JsonValue): Result[(), Error] {
  let json.JObject(o) = v else {
    return Err(Missing("pre_tokenizer"));
  };
  if kind_of(Some(v)) != "ByteLevel" {
    return Err(Unsupported("pre_tokenizer", kind_of(Some(v))));
  }
  if flag(o, "add_prefix_space", true) {
    return Err(Unsupported("pre_tokenizer", "ByteLevel with add_prefix_space"));
  }
  Ok(())
}

// How the pre-tokenizer splits the text into words: as GPT-2 does, or with
// each digit apart before that, or with the pattern `SPLIT`, or with the
// pattern `WORDS`.
const AS_GPT2: i32 = 0;

const EACH_DIGIT: i32 = 1;

const AS_PATTERN: i32 = 2;

const AS_WORDS: i32 = 3;

// The patterns of the Split step that the module has. Qwen has `SPLIT`,
// and each match is one word.
const SPLIT: string = "(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\\r\\n\\p{L}\\p{N}]?\\p{L}+|\\p{N}| ?[^\\s\\p{L}\\p{N}]+[\\r\\n]*|\\s*[\\r\\n]+|\\s+(?!\\S)|\\s+";

// CLIP has this pattern. The text that it does not match, which is white
// space, gives no word.
const WORDS: string = "<\\|startoftext\\|>|<\\|endoftext\\|>|'s|'t|'re|'ve|'m|'ll|'d|[\\p{L}]+|[\\p{N}]|[^\\s\\p{L}\\p{N}]+";

// A byte-level step that splits the text.
function byte_level_words(v: json.JsonValue): Result[(), Error] {
  byte_level(v)?;
  let json.JObject(o) = v else {
    return Err(Missing("pre_tokenizer"));
  };
  if !flag(o, "use_regex", true) {
    return Err(Unsupported("pre_tokenizer", "ByteLevel without use_regex"));
  }
  Ok(())
}

// How a Split step with a pattern of the module splits the text. The
// byte-level step after `SPLIT` must not split the text again. The one
// after `WORDS` does so, and it splits only the text of the two marks.
function split_then_bytes(split: json.JsonObject, bytes: json.JsonValue): Result[i32, Error] {
  let pattern = pattern_in(split);
  let behavior = text_in(split, "behavior");
  let invert = flag(split, "invert", false);
  if pattern == WORDS {
    if behavior != "Removed" || !invert {
      return Err(Unsupported("pre_tokenizer", "Split into words that is not Removed with invert"));
    }
    byte_level_words(bytes)?;
    return Ok(AS_WORDS);
  }
  if pattern != SPLIT {
    return Err(Unsupported("pre_tokenizer", "Split with a pattern that the module does not have"));
  }
  if behavior != "Isolated" || invert {
    return Err(Unsupported("pre_tokenizer", "Split that is not Isolated, or with invert"));
  }
  byte_level(bytes)?;
  let json.JObject(o) = bytes else {
    return Err(Missing("pre_tokenizer"));
  };
  if flag(o, "use_regex", true) {
    return Err(Unsupported("pre_tokenizer", "Split and ByteLevel with use_regex"));
  }
  Ok(AS_PATTERN)
}

// The two steps of a Sequence must be Digits, with each digit apart, and
// ByteLevel, or Split and ByteLevel.
function two_steps(o: json.JsonObject): Result[i32, Error] {
  let Some(json.JArray(steps)) = o.get("pretokenizers") else {
    return Err(Missing("pre_tokenizer.pretokenizers"));
  };
  let first = if steps.len() == 2 { kind_of(Some(steps[0])) } else { "" };
  if first != "Digits" && first != "Split" {
    return Err(Unsupported("pre_tokenizer", "a Sequence that is not Digits and ByteLevel, or Split and ByteLevel"));
  }
  let json.JObject(step) = steps[0] else {
    return Err(Missing("pre_tokenizer.pretokenizers"));
  };
  if first == "Split" {
    return split_then_bytes(step, steps[1]);
  }
  if !flag(step, "individual_digits", false) {
    return Err(Unsupported("pre_tokenizer", "Digits without individual_digits"));
  }
  byte_level_words(steps[1])?;
  Ok(EACH_DIGIT)
}

// How the pre-tokenizer splits the text into words.
function pre_tokenizer(all: json.JsonObject): Result[i32, Error] {
  let Some(v) = all.get("pre_tokenizer") else {
    return Err(Missing("pre_tokenizer"));
  };
  let json.JObject(o) = v else {
    return Err(Missing("pre_tokenizer"));
  };
  if kind_of(Some(v)) != "Sequence" {
    byte_level_words(v)?;
    return Ok(AS_GPT2);
  }
  two_steps(o)
}

function other_parts(all: json.JsonObject): Result[(), Error] {
  let decoder = kind_of(all.get("decoder"));
  if decoder != "ByteLevel" {
    return Err(Unsupported("decoder", decoder));
  }
  let post = kind_of(all.get("post_processor"));
  if post != "null" && post != "ByteLevel" && post != "RobertaProcessing" {
    return Err(Unsupported("post_processor", post));
  }
  Ok(())
}

// A setting of the model that must be empty.
function empty(model: json.JsonObject, name: string): Result[(), Error] {
  match model.get(name) {
    None => {
      return Ok(());
    },
    Some(json.JNull) => {
      return Ok(());
    },
    Some(json.JString(text)) => {
      if text == "" {
        return Ok(());
      }
      return Err(Unsupported("model", "BPE with " + name));
    },
    Some(json.JBool(b)) => {
      if !b {
        return Ok(());
      }
      return Err(Unsupported("model", "BPE with " + name));
    },
    Some(_) => {
      return Err(Unsupported("model", "BPE with " + name));
    }
  }
}

function model_of(all: json.JsonObject): Result[json.JsonObject, Error] {
  let Some(json.JObject(model)) = all.get("model") else {
    return Err(Missing("model"));
  };
  let kind = kind_of(all.get("model"));
  if kind != "BPE" {
    return Err(Unsupported("model", kind));
  }
  empty(model, "dropout")?;
  empty(model, "continuing_subword_prefix")?;
  empty(model, "byte_fallback")?;
  Ok(model)
}
```

### `vocabulary`

```fern
<<vocabulary>>=
function number(v: Option[json.JsonValue]): Option[i32] {
  let Some(json.JNumber(text)) = v else {
    return None;
  };
  let Ok(n) = text.parse[i32]() else {
    return None;
  };
  Some(n)
}

// The token of each piece of the vocabulary and of each added token, and
// the number of tokens.
function names_of(vocab: json.JsonObject, added: json.JsonValue[]): Result[(Map[string, i32], i32), Error] {
  let names: Map[string, i32] = Map { };
  let count = 0;
  for (piece, value) in vocab.entries() {
    let Some(id) = number(Some(value)) else {
      return Err(BadPiece("number for the piece " + piece));
    };
    if id < 0 {
      return Err(BadPiece("number for the piece " + piece));
    }
    names = names.insert(piece, id);
    count = count.max(id + 1);
  }
  for item in added {
    let json.JObject(o) = item else {
      return Err(Missing("added_tokens"));
    };
    let Some(json.JString(text)) = o.get("content") else {
      return Err(Missing("added_tokens.content"));
    };
    let Some(id) = number(o.get("id")) else {
      return Err(Missing("added_tokens.id"));
    };
    if id < 0 {
      return Err(Missing("added_tokens.id"));
    }
    names = names.insert(text, id);
    count = count.max(id + 1);
  }
  Ok((names, count))
}

// The token of each byte. A byte with no piece has -1. `ending` is the
// text at the end of the pieces to read.
function bytes_of(names: Map[string, i32], ending: string): i32[] {
  let bytes: i32[] = [];
  for _ in 0..256 {
    bytes = bytes.append(-1);
  }
  for (piece, id) in names.entries() {
    let size = piece.len() - ending.len();
    // The character of a byte has one byte or two.
    if size < 1 || size > 2 || !piece.ends_with(ending) {
      continue;
    }
    let own = piece_bytes(piece.take(size));
    if own.len() == 1 && bytes[own[0] as i32] < 0 {
      bytes = bytes.with(own[0] as i32, id);
    }
  }
  bytes
}

// The bytes of each token.
function pieces_of(names: Map[string, i32], count: i32): u8[][] {
  let pieces: u8[][] = [];
  let none: u8[] = [];
  for _ in 0..count {
    pieces = pieces.append(none);
  }
  for (piece, id) in names.entries() {
    pieces = pieces.with(id, piece_bytes(piece));
  }
  pieces
}

function pair(a: i32, b: i32): i64 {
  a as i64 << 32 | b as i64
}

// The two pieces of the merge `v`: one string with a space between them,
// or an array of two strings.
function merge_pieces(v: json.JsonValue): Option[(string, string)] {
  match v {
    json.JString(text) => {
      let raw = text.as_bytes();
      for i in 0..raw.len() {
        if raw[i] == 32u8 {
          return Some((text.take(i), text.drop(i + 1)));
        }
      }
      return None;
    },
    json.JArray(two) => {
      if two.len() != 2 {
        return None;
      }
      let json.JString(a) = two[0] else {
        return None;
      };
      let json.JString(b) = two[1] else {
        return None;
      };
      return Some((a, b));
    },
    _ => {
      return None;
    }
  }
}

function merges_of(model: json.JsonObject, names: Map[string, i32]): Result[(Map[i64, i32], i32[]), Error] {
  let Some(json.JArray(merges)) = model.get("merges") else {
    return Err(Missing("model.merges"));
  };
  let ranks: Map[i64, i32] = Map { };
  let joined: i32[] = [];
  for i in 0..merges.len() {
    let Some((a, b)) = merge_pieces(merges[i]) else {
      return Err(Missing("model.merges"));
    };
    let Some(first) = names.get(a) else {
      return Err(BadPiece("piece " + a + " of a merge"));
    };
    let Some(second) = names.get(b) else {
      return Err(BadPiece("piece " + b + " of a merge"));
    };
    let Some(both) = names.get(a + b) else {
      return Err(BadPiece("piece " + a + b + " of a merge"));
    };
    if !ranks.contains(pair(first, second)) {
      ranks = ranks.insert(pair(first, second), i);
    }
    joined = joined.append(both);
  }
  Ok((ranks, joined))
}

// Whether the added token `o` matches text that is not its own text.
function changes_text(o: json.JsonObject): bool {
  flag(o, "single_word", false) || flag(o, "lstrip", false) || flag(o, "rstrip", false)
}

function by_length(a: Added, b: Added): i32 {
  b.text.len() - a.text.len()
}

// The added tokens, the longest first, those that `encode` finds after the
// normalizer, and which tokens are special.
function added_of(items: json.JsonValue[], names: Map[string, i32], count: i32, steps: i32): Result[(Added[], Added[], bool[]), Error] {
  let special: bool[] = [];
  for _ in 0..count {
    special = special.append(false);
  }
  let added: Added[] = [];
  let late: Added[] = [];
  for item in items {
    let json.JObject(o) = item else {
      return Err(Missing("added_tokens"));
    };
    let Some(json.JString(text)) = o.get("content") else {
      return Err(Missing("added_tokens.content"));
    };
    if changes_text(o) {
      return Err(Unsupported("added token " + text, "one with single_word, lstrip or rstrip"));
    }
    let Some(id) = names.get(text) else {
      return Err(Missing("added_tokens.id"));
    };
    if text != "" && flag(o, "normalized", false) {
      late = late.append(Added { text: normalized(text, steps), id: id });
    } else if text != "" {
      added = added.append(Added { text: text, id: id });
    }
    special = special.with(id, flag(o, "special", false));
  }
  Ok((cmp.sort_by(added, by_length), cmp.sort_by(late, by_length), special))
}
```

### `parse`

```fern
<<parse>>=
function ranges(name: string): i32[] {
  match unicode.property_ranges(name) {
    Some(found) => {
      return found;
    },
    None => {
      let none: i32[] = [];
      return none;
    }
  }
}

function added_items(all: json.JsonObject): json.JsonValue[] {
  match all.get("added_tokens") {
    Some(json.JArray(found)) => {
      return found;
    },
    _ => {
      let none: json.JsonValue[] = [];
      return none;
    }
  }
}

// The tokenizer of the `tokenizer.json` file `text`.
pub function parse(text: string): Result[Tokenizer, Error] {
  let Ok(json.JObject(all)) = json.parse(text) else {
    return Err(NotJson);
  };
  let steps = normalizer(all)?;
  let words = pre_tokenizer(all)?;
  other_parts(all)?;
  let model = model_of(all)?;
  let Some(json.JObject(vocab)) = model.get("vocab") else {
    return Err(Missing("model.vocab"));
  };
  let items = added_items(all);
  let (names, count) = names_of(vocab, items)?;
  let bytes = bytes_of(names, "");
  let suffix = text_in(model, "end_of_word_suffix");
  let ends = if suffix == "" { bytes } else { bytes_of(names, suffix) };
  let (ranks, joined) = merges_of(model, names)?;
  let (added, late, special) = added_of(items, names, count, steps)?;
  Ok(Tokenizer { pieces: pieces_of(names, count), special: special, names: names, bytes: bytes, ends: ends, ranks: ranks, joined: joined, added: added, late: late, steps: steps, words: words, letters: ranges("L"), numbers: ranges("N"), spaces: ranges("White_Space") })
}
```

### `characters`

```fern
<<characters>>=
// The code point at the index `i` of `bytes`, and its number of bytes.
function char_at(bytes: [u8], i: i32): (i32, i32) {
  let b = bytes[i] as i32;
  if b < 128 {
    return (b, 1);
  }
  match utf8.decode_bytes_at(bytes, i) {
    Some((cp, width)) => {
      return (cp, width);
    },
    None => {
      return (b, 1);
    }
  }
}

// Whether `cp` is in the ranges `spans`: pairs of a first and a last code
// point, in order.
function within(spans: i32[], cp: i32): bool {
  let lo = 0;
  let hi = spans.len() / 2;
  while lo < hi {
    let mid = (lo + hi) / 2;
    if cp < spans[2 * mid] {
      hi = mid;
    } else if cp > spans[2 * mid + 1] {
      lo = mid + 1;
    } else {
      return true;
    }
  }
  false
}

const SPACE: i32 = 0;

const LETTER: i32 = 1;

const NUMBER: i32 = 2;

const OTHER: i32 = 3;

function ascii_class(cp: i32): i32 {
  if cp == 32 || cp >= 9 && cp <= 13 {
    return SPACE;
  }
  if cp >= 97 && cp <= 122 || cp >= 65 && cp <= 90 {
    return LETTER;
  }
  if cp >= 48 && cp <= 57 {
    return NUMBER;
  }
  OTHER
}

// The class of the code point `cp` for the split of the text into words.
function (t: Tokenizer) class_of(cp: i32): i32 {
  if cp < 128 {
    return ascii_class(cp);
  }
  if within(t.letters, cp) {
    return LETTER;
  }
  if within(t.numbers, cp) {
    return NUMBER;
  }
  if within(t.spaces, cp) {
    return SPACE;
  }
  OTHER
}
```

### `words`

```fern
<<words>>=
// Whether the bytes from the index `i` are the bytes of `word`.
function starts(bytes: [u8], i: i32, to: i32, word: [u8]): bool {
  if word.len() > to - i {
    return false;
  }
  for k in 0..word.len() {
    if bytes[i + k] != word[k] {
      return false;
    }
  }
  true
}

// The number of bytes of an English short form at the index `i`, such as
// 's or 're. 0 for none.
function short_form(bytes: [u8], i: i32, to: i32): i32 {
  if bytes[i] != 39u8 {
    return 0;
  }
  for form in ["s", "t", "re", "ve", "m", "ll", "d"] {
    if starts(bytes, i + 1, to, form.as_bytes()) {
      return 1 + form.len();
    }
  }
  0
}

// Whether the bytes from the index `i` are the ASCII letters of `word`, in
// small or in capital letters.
function starts_any_case(bytes: [u8], i: i32, to: i32, word: [u8]): bool {
  if word.len() > to - i {
    return false;
  }
  for k in 0..word.len() {
    if (bytes[i + k] | 32u8) != word[k] {
      return false;
    }
  }
  true
}

// `short_form` for small and capital letters.
function short_form_any_case(bytes: [u8], i: i32, to: i32): i32 {
  if bytes[i] != 39u8 {
    return 0;
  }
  for form in ["s", "t", "re", "ve", "m", "ll", "d"] {
    if starts_any_case(bytes, i + 1, to, form.as_bytes()) {
      return 1 + form.len();
    }
  }
  0
}

function line_end(b: u8): bool {
  b == 10u8 || b == 13u8
}

// The index after the white space that starts at the index `i`, for the
// pattern `SPLIT`. White space with a line end stops after its last line
// end. Other white space before a word leaves its last character.
function (t: Tokenizer) space_end(bytes: [u8], i: i32, to: i32): i32 {
  let (end, last) = t.run(bytes, i, to, SPACE);
  let k = end;
  while k > i {
    if line_end(bytes[k - 1]) {
      return k;
    }
    k -= 1;
  }
  if end < to && last > i {
    return last;
  }
  end
}

// The index after the characters of the class `class` from the index `i`.
// It is `i` when the text has no such character there.
function (t: Tokenizer) run_from(bytes: [u8], i: i32, to: i32, class: i32): i32 {
  let (end, _) = t.run(bytes, i, to, class);
  end
}

// The index after the marks that start at the index `i` or after one
// space there, with the line ends after them. Without such marks, it is
// the index after the white space.
function (t: Tokenizer) marks_end(bytes: [u8], i: i32, to: i32): i32 {
  let marks = if bytes[i] == 32u8 { i + 1 } else { i };
  let end = t.run_from(bytes, marks, to, OTHER);
  if end == marks {
    return t.space_end(bytes, i, to);
  }
  while end < to && line_end(bytes[end]) {
    end += 1;
  }
  end
}

// The index after the word that starts at the index `i`, for the pattern
// `SPLIT`. A word is a short form, or letters with one character before
// them that is not a number or a line end, or one number, or other marks
// with one space before them and line ends after them, or white space.
function (t: Tokenizer) pattern_end(bytes: [u8], i: i32, to: i32): i32 {
  let short = short_form_any_case(bytes, i, to);
  if short > 0 {
    return i + short;
  }
  let (cp, width) = char_at(bytes, i);
  let class = t.class_of(cp);
  let j = if class == LETTER || class == NUMBER || line_end(bytes[i]) { i } else { i + width };
  let letters = t.run_from(bytes, j, to, LETTER);
  if letters > j {
    return letters;
  }
  if class == NUMBER {
    return i + width;
  }
  t.marks_end(bytes, i, to)
}

// The index after the characters of the class `class` from the index
// `i`, and the index of the last one of them.
function (t: Tokenizer) run(bytes: [u8], i: i32, to: i32, class: i32): (i32, i32) {
  let last = i;
  while i < to {
    let (cp, width) = char_at(bytes, i);
    if t.class_of(cp) != class {
      break;
    }
    last = i;
    i += width;
  }
  (i, last)
}

// The index after the word or the white space that starts at the index
// `i`, for the pattern `WORDS`. A word is a short form, or letters, or one
// number, or other marks.
function (t: Tokenizer) mark_end(bytes: [u8], i: i32, to: i32): i32 {
  let short = short_form(bytes, i, to);
  if short > 0 {
    return i + short;
  }
  let (cp, width) = char_at(bytes, i);
  let class = t.class_of(cp);
  if class == NUMBER {
    return i + width;
  }
  t.run_from(bytes, i, to, class)
}

// The index after the word that starts at the index `i`. A word is a
// short form, or letters, or numbers, or other marks, each with one space
// before it, or white space. White space before a word gives its last
// character to that word when that character is a space.
function (t: Tokenizer) word_end(bytes: [u8], i: i32, to: i32): i32 {
  let short = short_form(bytes, i, to);
  if short > 0 {
    return i + short;
  }
  let j = if bytes[i] == 32u8 { i + 1 } else { i };
  if j < to {
    let (cp, _) = char_at(bytes, j);
    let class = t.class_of(cp);
    if class != SPACE {
      let (end, _) = t.run(bytes, j, to, class);
      return end;
    }
  }
  let (end, last) = t.run(bytes, i, to, SPACE);
  if end < to && last > i {
    return last;
  }
  end
}
```

### `merges`

```fern
<<merges>>=
// `ids` with each pair of `a` and then `b` changed to `both`.
function fused(ids: i32[], a: i32, b: i32, both: i32): i32[] {
  let out: i32[] = [];
  let i = 0;
  while i < ids.len() {
    if i + 1 < ids.len() && ids[i] == a && ids[i + 1] == b {
      out = out.append(both);
      i += 2;
    } else {
      out = out.append(ids[i]);
      i += 1;
    }
  }
  out
}

// The tokens of one word: the tokens of its bytes, with the pairs joined
// in the order of the merges.
function (t: Tokenizer) word(bytes: [u8], from: i32, to: i32): i32[] {
  let ids: i32[] = [];
  for i in from..to {
    let id = if i == to - 1 { t.ends[bytes[i] as i32] } else { t.bytes[bytes[i] as i32] };
    // The file has no token for an unknown piece, so the byte gives none.
    if id >= 0 {
      ids = ids.append(id);
    }
  }
  while ids.len() > 1 {
    let best = -1;
    let at = 0;
    for i in 0..ids.len() - 1 {
      match t.ranks.get(pair(ids[i], ids[i + 1])) {
        Some(rank) => {
          if best < 0 || rank < best {
            best = rank;
            at = i;
          }
        },
        None => {}
      }
    }
    if best < 0 {
      break;
    }
    ids = fused(ids, ids[at], ids[at + 1], t.joined[best]);
  }
  ids
}
```

### `encode`

```fern
<<encode>>=
function (t: Tokenizer) next_end(bytes: [u8], i: i32, to: i32): i32 {
  if t.words == AS_PATTERN {
    return t.pattern_end(bytes, i, to);
  }
  if t.words == AS_WORDS {
    return t.mark_end(bytes, i, to);
  }
  t.word_end(bytes, i, to)
}

function (t: Tokenizer) space_at(bytes: [u8], i: i32): bool {
  let (cp, _) = char_at(bytes, i);
  t.class_of(cp) == SPACE
}

// `out` plus the tokens of the words of the bytes from `from` to `to`.
function (t: Tokenizer) split(own out: i32[], bytes: [u8], from: i32, to: i32): i32[] {
  let i = from;
  while i < to {
    let end = t.next_end(bytes, i, to);
    if t.words != AS_WORDS || !t.space_at(bytes, i) {
      out = out.concat(t.word(bytes, i, end));
    }
    i = end;
  }
  out
}

// `out` plus the tokens of the bytes from `from` to `to`, which have no
// added token.
function (t: Tokenizer) plain(own out: i32[], bytes: [u8], from: i32, to: i32): i32[] {
  if t.words != EACH_DIGIT {
    return t.split(out, bytes, from, to);
  }
  let start = from;
  let i = from;
  while i < to {
    let (cp, width) = char_at(bytes, i);
    if t.class_of(cp) == NUMBER {
      out = t.split(out, bytes, start, i);
      out = out.concat(t.word(bytes, i, i + width));
      start = i + width;
    }
    i += width;
  }
  t.split(out, bytes, start, to)
}

// `text` after the steps of a normalizer.
function normalized(text: string, steps: i32): string {
  if steps == KEPT {
    return text;
  }
  let whole = unicode.nfc(text);
  if steps == COMPOSED {
    return whole;
  }
  // The library has the same small letter for a capital sigma at each
  // place, and `to_lower` has a different one at the end of a word.
  one_space(whole.replace("Σ", "σ").to_lower())
}

// `text` with one space for each run of white space.
function one_space(text: string): string {
  let bytes = text.as_bytes();
  let spaces = ranges("White_Space");
  let out: u8[] = [];
  let after = false;
  let i = 0;
  while i < bytes.len() {
    let (cp, width) = char_at(bytes, i);
    let space = within(spaces, cp);
    if !space {
      for k in i..i + width {
        out = out.append(bytes[k]);
      }
    } else if !after {
      out = out.append(32u8);
    }
    after = space;
    i += width;
  }
  utf8.from_bytes_lossy(out)
}

// `out` plus the tokens of the bytes from `from` to `to`, which have no
// token of `added`.
function (t: Tokenizer) normal(own out: i32[], bytes: [u8], from: i32, to: i32): i32[] {
  if from == to {
    return out;
  }
  if t.steps == KEPT && t.late.len() == 0 {
    return t.plain(out, bytes, from, to);
  }
  let part: u8[] = [];
  for i in from..to {
    part = part.append(bytes[i]);
  }
  t.around(out, normalized(utf8.from_bytes_lossy(part), t.steps).as_bytes(), true)
}

// The token of `all` whose text starts at the index `i`.
function added_at(all: Added[], bytes: [u8], i: i32): Option[Added] {
  for a in all {
    if starts(bytes, i, bytes.len(), a.text.as_bytes()) {
      return Some(a);
    }
  }
  None
}

// `out` plus the tokens of `bytes`: the added tokens, and the tokens of
// the text around them. `late` is for text after the normalizer.
function (t: Tokenizer) around(own out: i32[], bytes: [u8], late: bool): i32[] {
  let all = if late { t.late } else { t.added };
  let start = 0;
  let i = 0;
  while i < bytes.len() {
    match added_at(all, bytes, i) {
      Some(a) => {
        out = t.between(out, bytes, start, i, late);
        out = out.append(a.id);
        i += a.text.len();
        start = i;
      },
      None => {
        i += 1;
      }
    }
  }
  t.between(out, bytes, start, bytes.len(), late)
}

function (t: Tokenizer) between(own out: i32[], bytes: [u8], from: i32, to: i32, late: bool): i32[] {
  if late {
    return t.plain(out, bytes, from, to);
  }
  t.normal(out, bytes, from, to)
}

// The tokens of `text`.
pub function (t: Tokenizer) encode(text: string): i32[] {
  t.around([], text.as_bytes(), false)
}
```

### `decode`

```fern
<<decode>>=
// The text of the tokens `ids`. A token that is not in the vocabulary
// gives no text. `plain` leaves out the special tokens.
pub function (t: Tokenizer) decode(ids: [i32], plain: bool): string {
  let out: u8[] = [];
  for id in ids {
    if id < 0 || id >= t.pieces.len() || plain && t.special[id] {
      continue;
    }
    out = out.concat(t.pieces[id]);
  }
  utf8.from_bytes_lossy(out)
}

// The bytes of a character that is not complete, between two tokens.
pub struct Stream { held: u8[], plain: bool }

// A stream with no bytes. `plain` leaves out the special tokens.
pub function stream(plain: bool): Stream {
  let none: u8[] = [];
  Stream { held: none, plain: plain }
}

// The number of bytes at the end of `bytes` that start a character and do
// not complete it.
function open_tail(bytes: [u8]): i32 {
  let n = bytes.len();
  let k = 1;
  while k <= 3 && k <= n {
    let b = bytes[n - k] as i32;
    if b >= 192 {
      let need = if b >= 240 { 4 } else if b >= 224 { 3 } else { 2 };
      return if k < need { k } else { 0 };
    }
    if b < 128 {
      return 0;
    }
    k += 1;
  }
  0
}

// Gives the token `id` to the stream. The result has the stream after it,
// and the text that is complete.
pub function (t: Tokenizer) next(own s: Stream, id: i32): (Stream, string) {
  if id < 0 || id >= t.pieces.len() || s.plain && t.special[id] {
    return (s, "");
  }
  let all = s.held.concat(t.pieces[id]);
  let keep = open_tail(all);
  let ready: u8[] = [];
  for i in 0..all.len() - keep {
    ready = ready.append(all[i]);
  }
  let held: u8[] = [];
  for i in all.len() - keep..all.len() {
    held = held.append(all[i]);
  }
  (Stream { held: held, plain: s.plain }, utf8.from_bytes_lossy(ready))
}

// The text of the bytes that the stream keeps, at the end of the tokens.
pub function (s: Stream) rest(): string {
  utf8.from_bytes_lossy(s.held)
}
```

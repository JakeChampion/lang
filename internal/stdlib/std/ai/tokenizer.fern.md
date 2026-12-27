# Byte-level BPE tokenizers

This module changes text to the token numbers of a language model, and token numbers to text. It reads the `tokenizer.json` file of the Hugging Face `tokenizers` library.

## Model

A tokenizer has a vocabulary of pieces, an ordered list of merges and a small set of added tokens. `encode` finds the added tokens in the text. It splits the text between them into words, and it changes each word to the pieces of its bytes. Then it joins pairs of pieces in the order of the merges. `decode` joins the bytes of the pieces.

The module supports the BPE model with byte-level pieces: the tokenizer of GPT-2 and of the models that use its form, such as SmolLM2. The split of the text into words is the split of the byte-level pre-tokenizer. The module has that split as code, because `std/regex` has no look-ahead.

## Contracts

A file can have a normalizer, a pre-tokenizer, a model, a decoder or a post-processor that the module does not have. For such a file, `parse` returns `Unsupported` with the name of the part. It does not guess.

`encode` gives the token numbers that the `tokenizers` library gives for the same file and text. It adds no token at the start or at the end. A byte that has no piece in the vocabulary gives no token.

`decode` changes bytes that are not UTF-8 to U+FFFD. A `Stream` gives the text of one token at a time. It keeps the bytes of a character that is not complete until the next token. The texts of a stream, one after the other, are the text of `decode` when the tokens are the tokens of a text.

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
  match (e) {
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
  return e.message();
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
// as the file writes it. `bytes[b]` is the token of the byte `b`.
// `ranks` has the place of each merge in the list, by its pair of tokens,
// and `joined[place]` is the token that the merge makes. `added` has the
// longest text first.
pub struct Tokenizer { pieces: u8[][], special: boolean[], names: Map[string, i32], bytes: i32[], ranks: Map[i64, i32], joined: i32[], added: Added[], nfc: boolean, words: i32, letters: i32[], numbers: i32[], spaces: i32[] }

// The number of tokens.
pub function (t: Tokenizer) len(): i32 {
  return t.pieces.len();
}

// The token of the piece `piece`, as the file writes it.
pub function (t: Tokenizer) id_of(piece: string): Option[i32] {
  return t.names.get(piece);
}
```

### `byte pieces`

```fern
<<byte pieces>>=
// A byte-level file writes each byte as one character. A byte that is a
// visible character of Latin-1 is that character. Each other byte, in
// order, is a character from U+0100.
function own_char(b: i32): boolean {
  return b >= 33 && b <= 126 || b >= 161 && b <= 172 || b >= 174 && b <= 255;
}

// The byte of the character `cp` of a piece, or -1.
function byte_of(cp: i32): i32 {
  if (own_char(cp)) {
    return cp;
  }
  let n = cp - 256;
  if (n >= 0 && n <= 32) {
    return n;
  }
  if (n >= 33 && n <= 66) {
    return 127 + n - 33;
  }
  if (n == 67) {
    return 173;
  }
  return -1;
}

// The bytes of the piece `piece`. A piece with a character that is not
// the character of a byte keeps its own bytes.
function piece_bytes(piece: string): u8[] {
  let raw = piece.as_bytes();
  let out: u8[] = [];
  let i = 0;
  while (i < raw.len()) {
    let (cp, width) = char_at(raw, i);
    let b = byte_of(cp);
    if (b < 0) {
      let own: u8[] = [];
      for x in raw {
        own = own.append(x);
      }
      return own;
    }
    out = out.append(b as u8);
    i += width;
  }
  return out;
}
```

### `file parts`

```fern
<<file parts>>=
// The `type` of the part `v`: "null" for no part, and "" for a part with
// no type.
function kind_of(v: Option[json.JsonValue]): string {
  match (v) {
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

function flag(o: json.JsonObject, name: string, fallback: boolean): boolean {
  let Some(json.JBool(b)) = o.get(name) else {
    return fallback;
  };
  return b;
}

function normalizer(all: json.JsonObject): Result[boolean, Error] {
  let kind = kind_of(all.get("normalizer"));
  if (kind == "null") {
    return Ok(false);
  }
  if (kind == "NFC") {
    return Ok(true);
  }
  return Err(Unsupported("normalizer", kind));
}

// A byte-level step must not add a space, and it must split the text.
function byte_level(v: json.JsonValue): Result[void, Error] {
  let json.JObject(o) = v else {
    return Err(Missing("pre_tokenizer"));
  };
  if (kind_of(Some(v)) != "ByteLevel") {
    return Err(Unsupported("pre_tokenizer", kind_of(Some(v))));
  }
  if (flag(o, "add_prefix_space", true)) {
    return Err(Unsupported("pre_tokenizer", "ByteLevel with add_prefix_space"));
  }
  return Ok(());
}

// How the pre-tokenizer splits the text into words: as GPT-2 does, or with
// each digit apart before that, or with the pattern `SPLIT`.
const AS_GPT2: i32 = 0;

const EACH_DIGIT: i32 = 1;

const AS_PATTERN: i32 = 2;

// The pattern of the Split step that the module has. Qwen has this
// pattern.
const SPLIT: string = "(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\\r\\n\\p{L}\\p{N}]?\\p{L}+|\\p{N}| ?[^\\s\\p{L}\\p{N}]+[\\r\\n]*|\\s*[\\r\\n]+|\\s+(?!\\S)|\\s+";

// A byte-level step that splits the text.
function byte_level_words(v: json.JsonValue): Result[void, Error] {
  byte_level(v)?;
  let json.JObject(o) = v else {
    return Err(Missing("pre_tokenizer"));
  };
  if (!flag(o, "use_regex", true)) {
    return Err(Unsupported("pre_tokenizer", "ByteLevel without use_regex"));
  }
  return Ok(());
}

// A Split step must have the pattern `SPLIT`, and each match is one word.
// The byte-level step after it must not split the text again.
function split_then_bytes(split: json.JsonObject, bytes: json.JsonValue): Result[void, Error] {
  let pattern = "";
  if let Some(json.JObject(p)) = split.get("pattern") {
    if let Some(json.JString(text)) = p.get("Regex") {
      pattern = text;
    }
  }
  if (pattern != SPLIT) {
    return Err(Unsupported("pre_tokenizer", "Split with a pattern that the module does not have"));
  }
  let isolated = false;
  if let Some(json.JString(behavior)) = split.get("behavior") {
    isolated = behavior == "Isolated";
  }
  if (!isolated || flag(split, "invert", false)) {
    return Err(Unsupported("pre_tokenizer", "Split that is not Isolated, or with invert"));
  }
  byte_level(bytes)?;
  let json.JObject(o) = bytes else {
    return Err(Missing("pre_tokenizer"));
  };
  if (flag(o, "use_regex", true)) {
    return Err(Unsupported("pre_tokenizer", "Split and ByteLevel with use_regex"));
  }
  return Ok(());
}

// The two steps of a Sequence must be Digits, with each digit apart, and
// ByteLevel, or Split and ByteLevel.
function two_steps(o: json.JsonObject): Result[i32, Error] {
  let Some(json.JArray(steps)) = o.get("pretokenizers") else {
    return Err(Missing("pre_tokenizer.pretokenizers"));
  };
  let first = if (steps.len() == 2) { kind_of(Some(steps[0])) } else { "" };
  if (first != "Digits" && first != "Split") {
    return Err(Unsupported("pre_tokenizer", "a Sequence that is not Digits and ByteLevel, or Split and ByteLevel"));
  }
  let json.JObject(step) = steps[0] else {
    return Err(Missing("pre_tokenizer.pretokenizers"));
  };
  if (first == "Split") {
    split_then_bytes(step, steps[1])?;
    return Ok(AS_PATTERN);
  }
  if (!flag(step, "individual_digits", false)) {
    return Err(Unsupported("pre_tokenizer", "Digits without individual_digits"));
  }
  byte_level_words(steps[1])?;
  return Ok(EACH_DIGIT);
}

// How the pre-tokenizer splits the text into words.
function pre_tokenizer(all: json.JsonObject): Result[i32, Error] {
  let Some(v) = all.get("pre_tokenizer") else {
    return Err(Missing("pre_tokenizer"));
  };
  let json.JObject(o) = v else {
    return Err(Missing("pre_tokenizer"));
  };
  if (kind_of(Some(v)) != "Sequence") {
    byte_level_words(v)?;
    return Ok(AS_GPT2);
  }
  return two_steps(o);
}

function other_parts(all: json.JsonObject): Result[void, Error] {
  let decoder = kind_of(all.get("decoder"));
  if (decoder != "ByteLevel") {
    return Err(Unsupported("decoder", decoder));
  }
  let post = kind_of(all.get("post_processor"));
  if (post != "null" && post != "ByteLevel") {
    return Err(Unsupported("post_processor", post));
  }
  return Ok(());
}

// A setting of the model that must be empty.
function empty(model: json.JsonObject, name: string): Result[void, Error] {
  match (model.get(name)) {
    None => {
      return Ok(());
    },
    Some(json.JNull) => {
      return Ok(());
    },
    Some(json.JString(text)) => {
      if (text == "") {
        return Ok(());
      }
      return Err(Unsupported("model", "BPE with " + name));
    },
    Some(json.JBool(b)) => {
      if (!b) {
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
  if (kind != "BPE") {
    return Err(Unsupported("model", kind));
  }
  empty(model, "dropout")?;
  empty(model, "continuing_subword_prefix")?;
  empty(model, "end_of_word_suffix")?;
  empty(model, "byte_fallback")?;
  return Ok(model);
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
  return Some(n);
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
    if (id < 0) {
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
    if (id < 0) {
      return Err(Missing("added_tokens.id"));
    }
    names = names.insert(text, id);
    count = count.max(id + 1);
  }
  return Ok((names, count));
}

// The bytes of each token, and the token of each byte. A byte with no
// piece has -1.
function pieces_of(names: Map[string, i32], count: i32): (u8[][], i32[]) {
  let pieces: u8[][] = [];
  let none: u8[] = [];
  for _ in 0..count {
    pieces = pieces.append(none);
  }
  let bytes: i32[] = [];
  for _ in 0..256 {
    bytes = bytes.append(-1);
  }
  for (piece, id) in names.entries() {
    let own = piece_bytes(piece);
    // A piece of one character that is the character of a byte.
    if (own.len() == 1 && piece.as_bytes().len() <= 2 && bytes[own[0] as i32] < 0) {
      bytes = bytes.with(own[0] as i32, id);
    }
    pieces = pieces.with(id, own);
  }
  return (pieces, bytes);
}

function pair(a: i32, b: i32): i64 {
  return a as i64 << 32 | b as i64;
}

// The two pieces of the merge `v`: one string with a space between them,
// or an array of two strings.
function merge_pieces(v: json.JsonValue): Option[(string, string)] {
  match (v) {
    json.JString(text) => {
      let raw = text.as_bytes();
      for i in 0..raw.len() {
        if (raw[i] == 32u8) {
          return Some((text.take(i), text.drop(i + 1)));
        }
      }
      return None;
    },
    json.JArray(two) => {
      if (two.len() != 2) {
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
    if (!ranks.contains(pair(first, second))) {
      ranks = ranks.insert(pair(first, second), i);
    }
    joined = joined.append(both);
  }
  return Ok((ranks, joined));
}

// Whether the added token `o` matches text that is not its own text.
function changes_text(o: json.JsonObject): boolean {
  return flag(o, "single_word", false) || flag(o, "lstrip", false) || flag(o, "rstrip", false) || flag(o, "normalized", false);
}

function by_length(a: Added, b: Added): i32 {
  return b.text.len() - a.text.len();
}

// The added tokens, the longest first, and which tokens are special.
function added_of(items: json.JsonValue[], names: Map[string, i32], count: i32): Result[(Added[], boolean[]), Error] {
  let special: boolean[] = [];
  for _ in 0..count {
    special = special.append(false);
  }
  let added: Added[] = [];
  for item in items {
    let json.JObject(o) = item else {
      return Err(Missing("added_tokens"));
    };
    let Some(json.JString(text)) = o.get("content") else {
      return Err(Missing("added_tokens.content"));
    };
    if (changes_text(o)) {
      return Err(Unsupported("added token " + text, "one with single_word, lstrip, rstrip or normalized"));
    }
    let Some(id) = names.get(text) else {
      return Err(Missing("added_tokens.id"));
    };
    if (text != "") {
      added = added.append(Added { text: text, id: id });
    }
    special = special.with(id, flag(o, "special", false));
  }
  return Ok((cmp.sort_by(added, by_length), special));
}
```

### `parse`

```fern
<<parse>>=
function ranges(name: string): i32[] {
  match (unicode.property_ranges(name)) {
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
  match (all.get("added_tokens")) {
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
  let nfc = normalizer(all)?;
  let words = pre_tokenizer(all)?;
  other_parts(all)?;
  let model = model_of(all)?;
  let Some(json.JObject(vocab)) = model.get("vocab") else {
    return Err(Missing("model.vocab"));
  };
  let items = added_items(all);
  let (names, count) = names_of(vocab, items)?;
  let (pieces, bytes) = pieces_of(names, count);
  let (ranks, joined) = merges_of(model, names)?;
  let (added, special) = added_of(items, names, count)?;
  return Ok(Tokenizer { pieces: pieces, special: special, names: names, bytes: bytes, ranks: ranks, joined: joined, added: added, nfc: nfc, words: words, letters: ranges("L"), numbers: ranges("N"), spaces: ranges("White_Space") });
}
```

### `characters`

```fern
<<characters>>=
// The code point at the index `i` of `bytes`, and its number of bytes.
function char_at(bytes: [u8], i: i32): (i32, i32) {
  let b = bytes[i] as i32;
  if (b < 128) {
    return (b, 1);
  }
  match (utf8.decode_bytes_at(bytes, i)) {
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
function within(spans: i32[], cp: i32): boolean {
  let lo = 0;
  let hi = spans.len() / 2;
  while (lo < hi) {
    let mid = (lo + hi) / 2;
    if (cp < spans[2 * mid]) {
      hi = mid;
    } else if (cp > spans[2 * mid + 1]) {
      lo = mid + 1;
    } else {
      return true;
    }
  }
  return false;
}

const SPACE: i32 = 0;

const LETTER: i32 = 1;

const NUMBER: i32 = 2;

const OTHER: i32 = 3;

function ascii_class(cp: i32): i32 {
  if (cp == 32 || cp >= 9 && cp <= 13) {
    return SPACE;
  }
  if (cp >= 97 && cp <= 122 || cp >= 65 && cp <= 90) {
    return LETTER;
  }
  if (cp >= 48 && cp <= 57) {
    return NUMBER;
  }
  return OTHER;
}

// The class of the code point `cp` for the split of the text into words.
function (t: Tokenizer) class_of(cp: i32): i32 {
  if (cp < 128) {
    return ascii_class(cp);
  }
  if (within(t.letters, cp)) {
    return LETTER;
  }
  if (within(t.numbers, cp)) {
    return NUMBER;
  }
  if (within(t.spaces, cp)) {
    return SPACE;
  }
  return OTHER;
}
```

### `words`

```fern
<<words>>=
// Whether the bytes from the index `i` are the bytes of `word`.
function starts(bytes: [u8], i: i32, to: i32, word: [u8]): boolean {
  if (word.len() > to - i) {
    return false;
  }
  for k in 0..word.len() {
    if (bytes[i + k] != word[k]) {
      return false;
    }
  }
  return true;
}

// The number of bytes of an English short form at the index `i`, such as
// 's or 're. 0 for none.
function short_form(bytes: [u8], i: i32, to: i32): i32 {
  if (bytes[i] != 39u8) {
    return 0;
  }
  for form in ["s", "t", "re", "ve", "m", "ll", "d"] {
    if (starts(bytes, i + 1, to, form.as_bytes())) {
      return 1 + form.len();
    }
  }
  return 0;
}

// Whether the bytes from the index `i` are the ASCII letters of `word`, in
// small or in capital letters.
function starts_any_case(bytes: [u8], i: i32, to: i32, word: [u8]): boolean {
  if (word.len() > to - i) {
    return false;
  }
  for k in 0..word.len() {
    if ((bytes[i + k] | 32u8) != word[k]) {
      return false;
    }
  }
  return true;
}

// `short_form` for small and capital letters.
function short_form_any_case(bytes: [u8], i: i32, to: i32): i32 {
  if (bytes[i] != 39u8) {
    return 0;
  }
  for form in ["s", "t", "re", "ve", "m", "ll", "d"] {
    if (starts_any_case(bytes, i + 1, to, form.as_bytes())) {
      return 1 + form.len();
    }
  }
  return 0;
}

function line_end(b: u8): boolean {
  return b == 10u8 || b == 13u8;
}

// The index after the white space that starts at the index `i`, for the
// pattern `SPLIT`. White space with a line end stops after its last line
// end. Other white space before a word leaves its last character.
function (t: Tokenizer) space_end(bytes: [u8], i: i32, to: i32): i32 {
  let (end, last) = t.run(bytes, i, to, SPACE);
  let k = end;
  while (k > i) {
    if (line_end(bytes[k - 1])) {
      return k;
    }
    k -= 1;
  }
  if (end < to && last > i) {
    return last;
  }
  return end;
}

// The index after the characters of the class `class` from the index `i`.
// It is `i` when the text has no such character there.
function (t: Tokenizer) run_from(bytes: [u8], i: i32, to: i32, class: i32): i32 {
  let (end, _) = t.run(bytes, i, to, class);
  return end;
}

// The index after the marks that start at the index `i` or after one
// space there, with the line ends after them. Without such marks, it is
// the index after the white space.
function (t: Tokenizer) marks_end(bytes: [u8], i: i32, to: i32): i32 {
  let marks = if (bytes[i] == 32u8) { i + 1 } else { i };
  let end = t.run_from(bytes, marks, to, OTHER);
  if (end == marks) {
    return t.space_end(bytes, i, to);
  }
  while (end < to && line_end(bytes[end])) {
    end += 1;
  }
  return end;
}

// The index after the word that starts at the index `i`, for the pattern
// `SPLIT`. A word is a short form, or letters with one character before
// them that is not a number or a line end, or one number, or other marks
// with one space before them and line ends after them, or white space.
function (t: Tokenizer) pattern_end(bytes: [u8], i: i32, to: i32): i32 {
  let short = short_form_any_case(bytes, i, to);
  if (short > 0) {
    return i + short;
  }
  let (cp, width) = char_at(bytes, i);
  let class = t.class_of(cp);
  let j = if (class == LETTER || class == NUMBER || line_end(bytes[i])) { i } else { i + width };
  let letters = t.run_from(bytes, j, to, LETTER);
  if (letters > j) {
    return letters;
  }
  if (class == NUMBER) {
    return i + width;
  }
  return t.marks_end(bytes, i, to);
}

// The index after the characters of the class `class` from the index
// `i`, and the index of the last one of them.
function (t: Tokenizer) run(bytes: [u8], i: i32, to: i32, class: i32): (i32, i32) {
  let last = i;
  while (i < to) {
    let (cp, width) = char_at(bytes, i);
    if (t.class_of(cp) != class) {
      break;
    }
    last = i;
    i += width;
  }
  return (i, last);
}

// The index after the word that starts at the index `i`. A word is a
// short form, or letters, or numbers, or other marks, each with one space
// before it, or white space. White space before a word gives its last
// character to that word when that character is a space.
function (t: Tokenizer) word_end(bytes: [u8], i: i32, to: i32): i32 {
  let short = short_form(bytes, i, to);
  if (short > 0) {
    return i + short;
  }
  let j = if (bytes[i] == 32u8) { i + 1 } else { i };
  if (j < to) {
    let (cp, _) = char_at(bytes, j);
    let class = t.class_of(cp);
    if (class != SPACE) {
      let (end, _) = t.run(bytes, j, to, class);
      return end;
    }
  }
  let (end, last) = t.run(bytes, i, to, SPACE);
  if (end < to && last > i) {
    return last;
  }
  return end;
}
```

### `merges`

```fern
<<merges>>=
// `ids` with each pair of `a` and then `b` changed to `both`.
function fused(ids: i32[], a: i32, b: i32, both: i32): i32[] {
  let out: i32[] = [];
  let i = 0;
  while (i < ids.len()) {
    if (i + 1 < ids.len() && ids[i] == a && ids[i + 1] == b) {
      out = out.append(both);
      i += 2;
    } else {
      out = out.append(ids[i]);
      i += 1;
    }
  }
  return out;
}

// The tokens of one word: the tokens of its bytes, with the pairs joined
// in the order of the merges.
function (t: Tokenizer) word(bytes: [u8], from: i32, to: i32): i32[] {
  let ids: i32[] = [];
  for i in from..to {
    let id = t.bytes[bytes[i] as i32];
    // The file has no token for an unknown piece, so the byte gives none.
    if (id >= 0) {
      ids = ids.append(id);
    }
  }
  while (ids.len() > 1) {
    let best = -1;
    let at = 0;
    for i in 0..ids.len() - 1 {
      match (t.ranks.get(pair(ids[i], ids[i + 1]))) {
        Some(rank) => {
          if (best < 0 || rank < best) {
            best = rank;
            at = i;
          }
        },
        None => {}
      }
    }
    if (best < 0) {
      break;
    }
    ids = fused(ids, ids[at], ids[at + 1], t.joined[best]);
  }
  return ids;
}
```

### `encode`

```fern
<<encode>>=
// `out` plus the tokens of the words of the bytes from `from` to `to`.
function (t: Tokenizer) split(own out: i32[], bytes: [u8], from: i32, to: i32): i32[] {
  let i = from;
  while (i < to) {
    let end = if (t.words == AS_PATTERN) { t.pattern_end(bytes, i, to) } else { t.word_end(bytes, i, to) };
    out = out.concat(t.word(bytes, i, end));
    i = end;
  }
  return out;
}

// `out` plus the tokens of the bytes from `from` to `to`, which have no
// added token.
function (t: Tokenizer) plain(own out: i32[], bytes: [u8], from: i32, to: i32): i32[] {
  if (t.words != EACH_DIGIT) {
    return t.split(out, bytes, from, to);
  }
  let start = from;
  let i = from;
  while (i < to) {
    let (cp, width) = char_at(bytes, i);
    if (t.class_of(cp) == NUMBER) {
      out = t.split(out, bytes, start, i);
      out = out.concat(t.word(bytes, i, i + width));
      start = i + width;
    }
    i += width;
  }
  return t.split(out, bytes, start, to);
}

// `out` plus the tokens of the bytes from `from` to `to`, after the
// normalizer.
function (t: Tokenizer) normal(own out: i32[], bytes: [u8], from: i32, to: i32): i32[] {
  if (!t.nfc || from == to) {
    return t.plain(out, bytes, from, to);
  }
  let part: u8[] = [];
  for i in from..to {
    part = part.append(bytes[i]);
  }
  let text = unicode.nfc(utf8.from_bytes_lossy(part));
  return t.plain(out, text.as_bytes(), 0, text.len());
}

// The added token whose text starts at the index `i`.
function (t: Tokenizer) added_at(bytes: [u8], i: i32): Option[Added] {
  for a in t.added {
    if (starts(bytes, i, bytes.len(), a.text.as_bytes())) {
      return Some(a);
    }
  }
  return None;
}

// The tokens of `text`.
pub function (t: Tokenizer) encode(text: string): i32[] {
  let bytes = text.as_bytes();
  let out: i32[] = [];
  let start = 0;
  let i = 0;
  while (i < bytes.len()) {
    match (t.added_at(bytes, i)) {
      Some(a) => {
        out = t.normal(out, bytes, start, i);
        out = out.append(a.id);
        i += a.text.len();
        start = i;
      },
      None => {
        i += 1;
      }
    }
  }
  return t.normal(out, bytes, start, bytes.len());
}
```

### `decode`

```fern
<<decode>>=
// The text of the tokens `ids`. A token that is not in the vocabulary
// gives no text. `plain` leaves out the special tokens.
pub function (t: Tokenizer) decode(ids: [i32], plain: boolean): string {
  let out: u8[] = [];
  for id in ids {
    if (id < 0 || id >= t.pieces.len() || plain && t.special[id]) {
      continue;
    }
    out = out.concat(t.pieces[id]);
  }
  return utf8.from_bytes_lossy(out);
}

// The bytes of a character that is not complete, between two tokens.
pub struct Stream { held: u8[], plain: boolean }

// A stream with no bytes. `plain` leaves out the special tokens.
pub function stream(plain: boolean): Stream {
  let none: u8[] = [];
  return Stream { held: none, plain: plain };
}

// The number of bytes at the end of `bytes` that start a character and do
// not complete it.
function open_tail(bytes: [u8]): i32 {
  let n = bytes.len();
  let k = 1;
  while (k <= 3 && k <= n) {
    let b = bytes[n - k] as i32;
    if (b >= 192) {
      let need = if (b >= 240) { 4 } else if (b >= 224) { 3 } else { 2 };
      return if (k < need) { k } else { 0 };
    }
    if (b < 128) {
      return 0;
    }
    k += 1;
  }
  return 0;
}

// Gives the token `id` to the stream. The result has the stream after it,
// and the text that is complete.
pub function (t: Tokenizer) next(own s: Stream, id: i32): (Stream, string) {
  if (id < 0 || id >= t.pieces.len() || s.plain && t.special[id]) {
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
  return (Stream { held: held, plain: s.plain }, utf8.from_bytes_lossy(ready));
}

// The text of the bytes that the stream keeps, at the end of the tokens.
pub function (s: Stream) rest(): string {
  return utf8.from_bytes_lossy(s.held);
}
```

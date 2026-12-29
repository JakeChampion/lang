# XML documents

This module reads an XML document into a tree. It follows Extensible Markup Language (XML) 1.0, fifth edition, and Namespaces in XML 1.0, third edition.

## Model

`parse(text)` reads a text and gives a `Document`. `parse_bytes(bytes)` reads the bytes of a file. It finds the encoding of the bytes, and it decodes them.

A node of a document is a number, as a node of a `json.Document` is. The methods of the document read a node. `top()` is the node of the whole document, and `root()` is the element of the document. `first(n)` and `next(parent, child)` step through the children of a node. `children(n)` and `elements(n)` give the children as an array.

A node is an element, a text, a CDATA section, a comment, a processing instruction, or the document type declaration. `kind(n)` gives the kind.

The document keeps its text and two arrays of numbers. A node is not an object in the heap. The name of an element and the text of a node are ranges of the text of the document. A method makes a string only when the caller asks for one. The module decodes a text with a reference only when the caller reads that text.

An element and an attribute have a name, a prefix, a local name and a namespace. `named_in`, `child_in` and `attribute_in` compare a namespace and a local name, and they make no string. `named`, `child` and `attribute` compare a name with its prefix.

`value(n)` gives the text of one node. `text(n)` gives the text of an element: each text node and each CDATA section below it, in the order of the document.

## Contracts

- A document from another program is not trusted. No document makes the module read outside an array, call itself without a limit, or loop without an end.
- The module never opens a file and never connects to a network. It does not read an external entity or an external subset.
- The parser does not call itself for a child element. `Options.depth` limits the depth of the elements, and `DEPTH` is 4096.
- The namespace searches and the entities have a budget of work: 16 steps for each byte of the document, and 65536 steps more. The text that the entities of a document give has the same budget. A document above a budget gives an error.
- The module accepts a document only when its prolog and its element are well-formed. It checks each name, each character, each tag and its end tag, and each attribute and its value. It also checks each reference, each comment, each CDATA section and each processing instruction.
- With `Options.namespaces`, the module also checks the rules of Namespaces in XML. Each prefix has a declaration, and a name has one colon at most. Each declaration is correct. No two attributes of an element have the same namespace and local name. Without it, a colon is a character of a name as each other.
- A reference to one of the five entities of XML and a character reference give their characters. A reference to an entity that the internal subset declares with a value of text gives that value.
- A reference to an entity whose value has markup or a reference is an error: the module does not expand such an entity. A reference to an external entity is an error. A reference to an entity with no declaration is an error.
- With `Options.html_entities`, each named character reference of HTML that ends with `;` gives its characters, for example `&nbsp;`. An XHTML document needs this option, because its entities are in an external subset.
- Of the declarations of the internal subset, the module reads the entity declarations. It does not check the grammar of an element declaration, of an attribute list declaration or of a notation declaration. Thus it accepts some documents that are not well-formed in these declarations.
- The module does not validate a document. It does not give an element the default attributes of an attribute list declaration, and it treats the value of each attribute as `CDATA`.
- The module does not read a parameter entity. It does not use the declarations that follow a reference to a parameter entity in the internal subset. The XML specification tells a processor to do so.
- A text has a line feed for each line end of the document. The value of an attribute has a space for each tab, line feed and carriage return of the document.
- A document with the version `1.` and digits is read as XML 1.0.
- `parse_bytes` reads UTF-8, UTF-16 and each encoding of `std/encoding`. Bytes that are not correct UTF-8 are an error. Bytes that are not correct in a different encoding give the character U+FFFD.
- An XML declaration that names an encoding that the bytes do not have is an error. A name of UTF-16 is such a name for bytes that are not UTF-16. A different name is such a name for bytes that are UTF-16, and for bytes that start with the byte order mark of UTF-8.
- The offset of an `XmlError` is an offset in the text. For bytes that are not UTF-8, the text is the text that the decoder gives.

## Speed

The table has megabytes each second on one x86-64 host on 2026-12-27: the least time of 12 runs of a parse of a document in memory, with `-O`. Each document has 19 to 44 megabytes. `scripts/bench-xml` makes four such documents, and it gives the times of `std/xml`, of expat and of libxml2. A small program for each other parser gave its row.

| Parser | Records | XHTML | Prefixed names | Feed |
| --- | --- | --- | --- | --- |
| `std/xml`: tree, namespaces | 557 | 2047 | 593 | 1103 |
| pugixml 1.15: tree | 508 | 1880 | 586 | 1054 |
| quick-xml 0.37: events | 469 | 2027 | 485 | 1049 |
| quick-xml 0.37: events, namespaces | 322 | 1532 | 319 | 712 |
| expat 2.6.1: events, namespaces | 176 | 544 | 88 | 289 |
| roxmltree 0.20: tree, namespaces | 138 | 215 | 149 | 209 |
| libxml2 2.14.6: tree, namespaces | 85 | 322 | 83 | 193 |
| Go 1.27 `encoding/xml`: raw tokens | 59 | 103 | 61 | 83 |

pugixml does not check that a document is well-formed, and it has no namespaces. quick-xml gives events and builds no tree.

## Executable example

```fern test name=std-xml-example
import "std/xml";
import "std/option";
import "std/result";

function main(): i32 {
  let text = "<?xml version=\"1.0\"?>\n"
    + "<package xmlns=\"http://www.idpf.org/2007/opf\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\">\n"
    + "  <metadata><dc:title>Moby &amp; Dick</dc:title></metadata>\n"
    + "  <spine><itemref idref=\"c1\"/><itemref idref=\"c2\" linear=\"no\"/></spine>\n"
    + "</package>";
  let Ok(d) = xml.parse(text) else { return 1; };
  let opf = "http://www.idpf.org/2007/opf";
  let Some(metadata) = d.child_in(d.root(), opf, "metadata") else { return 2; };
  let Some(title) = d.child_in(metadata, "http://purl.org/dc/elements/1.1/", "title") else { return 3; };
  if (d.text(title) != "Moby & Dick" || d.name(title) != "dc:title") {
    return 4;
  }
  let Some(spine) = d.child(d.root(), "spine") else { return 5; };
  let refs = d.elements(spine);
  let Some(linear) = d.attribute(refs[refs.len() - 1], "linear") else { return 6; };
  if (refs.len() != 2 || linear != "no") {
    return 6;
  }
  match (xml.parse("<a><b></a>")) {
    Ok(_) => { return 7; },
    Err(e) => { return if (e.line == 1 && e.column == 9) { 0 } else { 8 }; },
  }
}
```

## Module assembly

```fern
<<*>>=
// This module reads XML documents.
import "core/cmp";
import "core/error";
import "std/encoding";
import "std/i32";
import "std/markdown/entities";
import "std/option";
import "std/result";
import "std/string";
import "std/utf8";

<<errors>>

<<tapes>>

<<state>>

<<bytes>>

<<names>>

<<references>>

<<byte tables>>

<<text>>

<<attributes>>

<<namespaces>>

<<elements>>

<<document type>>

<<document>>

<<api>>

<<nodes>>

<<encodings>>
```

### Errors

A parse gives one error at most: the first one of the document. `XmlError` has the place of the error and its reason. The codes are private. A caller reads the reason as text.

```fern
<<errors>>=
// Why a document does not parse, and the place of the error: the offset
// in bytes, the line, and the column in characters. The first line is 1,
// and the first column is 1.
pub struct XmlError { offset: i32, line: i32, column: i32, reason: string }

impl error.Error for XmlError {}

impl cmp.Display for XmlError {}

pub function (e: XmlError) message(): string {
  return "xml: " + e.reason + " at line " + e.line.to_string() + ", column " + e.column.to_string();
}

pub function (e: XmlError) to_string(): string {
  return e.message();
}

enum Fault {
  BadCharacter,
  NoEnd,
  BadTag,
  OtherName,
  BadAttribute,
  LessInValue,
  SameAttribute,
  BadReference,
  NoEntity,
  MarkupEntity,
  ExternalEntity,
  SectionEnd,
  BadComment,
  BadInstruction,
  BadDeclaration,
  BadDoctype,
  NoRoot,
  Outside,
  TooDeep,
  NoPrefix,
  BadNamespace,
  BadColon,
  TooMuchWork,
  TooMuchText,
  BadMarkup,
  NoEndTag,
  NoEncoding,
  BadBytes,
  OtherEncoding,
}

// fern-lint: allow cyclomatic-complexity
function reason_of(fault: Fault): string {
  return match (fault) {
    BadCharacter => "a character that XML does not allow",
    NoEnd => "the markup has no end",
    BadTag => "the tag is not correct",
    OtherName => "the end tag does not have the name of its start tag",
    BadAttribute => "the attribute is not correct",
    LessInValue => "the value of an attribute has the character <",
    SameAttribute => "the element has two attributes with the same name",
    BadReference => "the reference is not correct",
    NoEntity => "the entity has no declaration",
    MarkupEntity => "the entity has markup or a reference in its value, and the module does not expand it",
    ExternalEntity => "the entity is external, and the module does not read it",
    SectionEnd => "the text has the end of a CDATA section",
    BadComment => "the comment is not correct",
    BadInstruction => "the processing instruction is not correct",
    BadDeclaration => "the XML declaration is not correct",
    BadDoctype => "the document type declaration is not correct",
    NoRoot => "the document has no element",
    Outside => "the document has text or a second element outside its element",
    TooDeep => "the elements nest too deep",
    NoPrefix => "the prefix has no namespace",
    BadNamespace => "the namespace declaration is not correct",
    BadColon => "the name has a colon in a position that namespaces do not allow",
    TooMuchWork => "the namespaces and the entities of the document take too much time",
    TooMuchText => "the entities of the document give too much text",
    BadMarkup => "the markup is not correct",
    NoEndTag => "an element has no end tag",
    NoEncoding => "the encoding of the document is not known",
    BadBytes => "the bytes are not text in the encoding of the document",
    OtherEncoding => "the bytes are not in the encoding that the XML declaration gives",
  };
}

// The line and the column of the byte `offset` of `s`.
function place(s: string, offset: i32): (i32, i32) {
  let line = 1;
  let column = 1;
  let stop = offset.min(s.len());
  for i in 0..stop {
    let b = s[i] as i32;
    if (b == 10 || b == 13 && byte(s, i + 1) != 10) {
      line += 1;
      column = 1;
    } else if ((b & 0xC0) != 0x80 && b != 13) {
      column += 1;
    }
  }
  return (line, column);
}

function problem(s: string, offset: i32, fault: Fault): XmlError {
  let (line, column) = place(s, offset);
  return XmlError { offset: offset, line: line, column: column, reason: reason_of(fault) };
}
```

### Tapes

A document has two tapes: one for the nodes and one for the attributes. A word of a tape is a `u64` that holds two numbers of 32 bits. The table shows the words of each node. A position is an offset in the text of the document.

| Node | Word 0 | Word 1 | Word 2 | Word 3 |
| --- | --- | --- | --- | --- |
| The whole document | kind, 0 | 0, the end of the tape | | |
| Element | kind and the number of attributes, the start of the name | the end of the name, the node after the last node below the element | the first attribute, the namespace | |
| Text, CDATA section, comment | kind and flags, the start of the text | the end of the text, 0 | | |
| Processing instruction | kind and flags, the start of the target | the end of the target, the start of the data | the end of the data, 0 | |
| Document type declaration | kind, the start of the name | the end of the name, 0 | the public identifier | the system identifier |

The nodes are in the order of the document. The first child of an element is the node after the element. Thus the tape needs no pointer from a node to its first child or to its next sibling.

An attribute has three words. The first word has the start and the end of its name. The second word has the start and the end of its value. The third word has its namespace, its flags, and the start of its local name. The attributes of one element are next to each other.

A namespace is a number. 0 is no namespace, 1 is the namespace of the prefix `xml`, and 2 is the namespace of the declarations. Each namespace name of the document then has one number.

```fern
<<tapes>>=
// The kinds of the nodes on the tape, in the low bits of the first word of
// a node.
const DOCUMENT: i32 = 0;

const ELEMENT: i32 = 1;

const TEXT: i32 = 2;

const CDATA: i32 = 3;

const COMMENT: i32 = 4;

const INSTRUCTION: i32 = 5;

const DOCTYPE: i32 = 6;

const KIND: i32 = 7;

// The node or the attribute has a reference, a carriage return, or white
// space that an attribute value changes. Its text is not a part of the
// document as it is.
const CHANGED: i32 = 8;

// The text node has only white space.
const BLANK: i32 = 16;

// The attribute declares a namespace.
const DECLARES: i32 = 32;

// The number of words of a node of each kind.
const SIZES: i32[] = [2, 3, 2, 2, 2, 3, 4, 2];

// The number of words of an attribute.
const ATTRIBUTE: i32 = 3;

// A word of a tape: two numbers of 32 bits.
function pair(low: i32, high: i32): u64 {
  return (low as u32) as u64 | (high as u32) as u64 << 32 as u64;
}

function low(w: u64): i32 {
  return (w & 0xFFFFFFFFu64) as i32;
}

function high(w: u64): i32 {
  return (w >> 32 as u64) as i32;
}
```

### The state of a parse

The functions of the parser take the state `P` and give the next state. The compiler changes the state in place, because each function owns it. A function that fails sets `fault` and `at`, and each caller gives that state back at once.

```fern
<<state>>=
// The value of an entity. `PlainForm` is text, `MarkupForm` has markup or a
// reference, and `ExternalForm` is outside the document.
@derive(cmp.Eq)
enum Form { PlainForm, MarkupForm, ExternalForm }

// The entities that a document declares, and the forms of their values.
struct Known { names: string[], values: string[], forms: Form[], html: boolean }

// The namespace of the prefix `xml`, and the namespace of the declarations.
pub const XML_NAMESPACE: string = "http://www.w3.org/XML/1998/namespace";

pub const XMLNS_NAMESPACE: string = "http://www.w3.org/2000/xmlns/";

const XML_ID: i32 = 1;

const XMLNS_ID: i32 = 2;

// The state of a parse. `nodes` is the tape of the nodes, and `attrs` is
// the tape of the attributes. `stack` has two words for each open element:
// its node with the length of `scope` before its start tag, and the
// default namespace before its start tag. `scope` has the records of
// `binds` that are in effect. A record of `binds` is the key of a prefix,
// its start, its end, and the identifier of its namespace. `at` is the
// position of the parser, or of the error `fault` when there is one. `mark` is
// a second result of the last step.
struct P {
  nodes: u64[],
  attrs: u64[],
  stack: u64[],
  scope: i32[],
  binds: i32[],
  uris: string[],
  names: string[],
  values: string[],
  forms: Form[],
  html: boolean,
  top: i32,
  at: i32,
  fault: Option[Fault],
  mark: i32,
  work: i64,
  budget: i64,
  grown: i64,
  hints: i32[],
  base: i32,
  depth: i32,
  spaces: boolean,
  partial: boolean,
  noted: i32,
}

@noinline
function failed(own p: P, at: i32, fault: Fault): P {
  return P { ...p, at: at, fault: Some(fault) };
}
```

### Bytes

The scans use the kernel `__scan_set`, which finds the first byte of a set. Each set is a table of 256 entries. The comparisons of short names use a loop, because a name is frequently shorter than the fixed cost of a kernel.

```fern
<<bytes>>=
// The byte `i` of `s`, or -1 after its end.
@inline
function byte(s: string, i: i32): i32 {
  if (i >= s.len()) {
    return -1;
  }
  return s[i] as i32;
}

// The position of the first byte at or after `i` that is not white space.
function blanks(s: string, i: i32): i32 {
  return __scan_set(s, i, NOT_SPACE);
}

// The end of the white space at `i`.
@inline
function gap(s: string, i: i32): i32 {
  let size = s.len();
  if (i < 0 || i >= size || NOT_SPACE[s[i] as i32] != 0u8) {
    return i;
  }
  if (i + 1 < size && NOT_SPACE[s[i + 1] as i32] != 0u8) {
    return i + 1;
  }
  return blanks(s, i);
}

function starts(s: string, i: i32, word: string): boolean {
  let end = i + word.len();
  return end <= s.len() && slice_unchecked(s, i, end) == word;
}

// Are the `size` bytes of `s` at `a` and at `c` the same? The two ranges
// are in `s`.
function twin(s: string, a: i32, c: i32, size: i32): boolean {
  for k in 0..size {
    if (s[a + k] != s[c + k]) {
      return false;
    }
  }
  return true;
}

// Are the bytes `s[a:b]` and `s[c:d]` the same?
function same(s: string, a: i32, b: i32, c: i32, d: i32): boolean {
  return b - a == d - c && twin(s, a, c, b - a);
}

// Is the text `word` the bytes `s[a:b]`?
function reads(s: string, a: i32, b: i32, word: string): boolean {
  return b - a == word.len() && slice_unchecked(s, a, b) == word;
}

// Is `c` a character of XML?
function is_character(c: i32): boolean {
  if (c < 32) {
    return c == 9 || c == 10 || c == 13;
  }
  return c <= 0xD7FF || c >= 0xE000 && c <= 0xFFFD || c >= 0x10000 && c <= 0x10FFFF;
}

// The offset of the first U+FFFE or U+FFFF of `s`, or -1. The scans of
// the parser do not stop at these two characters.
function stray(s: string): i32 {
  let i = __memchr(s, 239, 0);
  while (i >= 0) {
    if (byte(s, i + 1) == 191 && byte(s, i + 2) >= 190) {
      return i;
    }
    i = __memchr(s, 239, i + 1);
  }
  return -1;
}
```

### Names

Most names have only ASCII characters. `ascii_name` reads such a name with one table. Its caller looks at the byte after the name. The grammar needs a given byte there. When a different byte is there, the caller reads the name again with `name_at`. `name_at` knows each character that a name can have.

```fern
<<names>>=
// The ranges of the characters above ASCII that start a name, and of the
// characters that a name has only after its start.
const STARTS: i32[] = [
  0xC0, 0xD6, 0xD8, 0xF6, 0xF8, 0x2FF, 0x370, 0x37D,
  0x37F, 0x1FFF, 0x200C, 0x200D, 0x2070, 0x218F, 0x2C00, 0x2FEF,
  0x3001, 0xD7FF, 0xF900, 0xFDCF, 0xFDF0, 0xFFFD, 0x10000, 0xEFFFF,
];

const INNERS: i32[] = [0xB7, 0xB7, 0x300, 0x36F, 0x203F, 0x2040];

function within(ranges: [i32], c: i32): boolean {
  let k = 0;
  while (k < ranges.len()) {
    if (c >= ranges[k] && c <= ranges[k + 1]) {
      return true;
    }
    k += 2;
  }
  return false;
}

// The length in bytes of the name character at `i`, which is above ASCII.
// 0 when the character is not one of a name. `first` is true for the start
// of a name.
function wide(s: string, i: i32, first: boolean): i32 {
  let Some((c, size)) = utf8.decode_at(s, i) else {
    return 0;
  };
  if (within(STARTS, c) || !first && within(INNERS, c)) {
    return size;
  }
  return 0;
}

// The end of the run of name characters at `from`. A colon stops the run.
function name_rest(s: string, from: i32): i32 {
  let at = __scan_set(s, from, NAME_STOP);
  while (byte(s, at) >= 128) {
    let size = wide(s, at, false);
    if (size == 0) {
      return at;
    }
    at = __scan_set(s, at + size, NAME_STOP);
  }
  return at;
}

// The end of the name with no colon that starts at `i`. It is `i` when no
// such name starts there.
function name_end(s: string, i: i32): i32 {
  let b = byte(s, i);
  let at = i;
  if (b >= 128) {
    at = i + wide(s, i, true);
  } else if (b >= 0 && NAME_START[b] != 0u8) {
    at = i + 1;
  }
  if (at == i) {
    return i;
  }
  return name_rest(s, at);
}

// The end of the name at `i` when a colon is a character of a name as each
// other. It is `i` when no name starts there.
function plain_name(s: string, i: i32): i32 {
  let at = name_end(s, i);
  while (byte(s, at) == 58) {
    at = name_rest(s, at + 1);
  }
  return at;
}

// The end of the qualified name at `i`, and the position of its colon or
// -1. The end is `i` when no name starts there. The end is below 0 for a
// colon in a bad position: the position is -1 minus the end.
function qualified(s: string, i: i32): (i32, i32) {
  let end = name_end(s, i);
  if (byte(s, end) != 58) {
    return (end, -1);
  }
  if (end == i) {
    return (-1 - i, -1);
  }
  let last = name_end(s, end + 1);
  if (last == end + 1 || byte(s, last) == 58) {
    return (-1 - end, -1);
  }
  return (last, end);
}

// The name at `i` as `qualified` gives it. Without namespaces, a colon is
// a character of a name, and the name has no prefix.
@noinline
function name_at(s: string, i: i32, spaces: boolean): (i32, i32) {
  if (spaces) {
    return qualified(s, i);
  }
  return (plain_name(s, i), -1);
}

// The end of the run from `from` of the ASCII characters of a name that
// are not a colon.
@inline
function name_run(s: string, from: i32): i32 {
  let size = s.len();
  let at = from;
  while (at < size && NAME_STOP[s[at] as i32] == 0u8) {
    at += 1;
  }
  return at;
}

// The end of the run at `i` of the ASCII characters of a name, and the
// colon of the name or -1, as `pair` gives two numbers. With `spaces`, the
// run can have one colon between two parts. The end is `i` when no ASCII
// character that starts a name is there. The byte at the end tells if the
// run is a name.
@inline
function ascii_name(s: string, i: i32, spaces: boolean): u64 {
  let size = s.len();
  if (i < 0 || i >= size || NAME_START[s[i] as i32] == 0u8) {
    return pair(i, -1);
  }
  let end = name_run(s, i + 1);
  if (!spaces || end + 1 >= size || s[end] != 58u8 || NAME_START[s[end + 1] as i32] == 0u8) {
    return pair(end, -1);
  }
  return pair(name_run(s, end + 2), end);
}

// The end of the name at `i` that can have no prefix: the target of a
// processing instruction, or the name of an entity.
function bare_name(s: string, i: i32, spaces: boolean): i32 {
  if (spaces) {
    return name_end(s, i);
  }
  return plain_name(s, i);
}
```

### References

The parser only checks a reference. It does not make the text of a node. `span` makes the text when the caller asks for it: it changes each reference to its characters and each line end to a line feed. In the value of an attribute, it also changes each white space character to a space.

```fern
<<references>>=
// The value of the digit `b`, or -1.
function digit(b: i32, hex: boolean): i32 {
  if (b >= 48 && b <= 57) {
    return b - 48;
  }
  let low = b | 32;
  if (hex && low >= 97 && low <= 102) {
    return low - 87;
  }
  return -1;
}

// The character reference whose number starts at `i`, after `&#`: the
// position after its `;`, and its character. The position is -1 for a
// reference that is not correct.
function character(s: string, i: i32): (i32, i32) {
  let hex = byte(s, i) == 120;
  let base = if (hex) { 16 } else { 10 };
  let start = if (hex) { i + 1 } else { i };
  let at = start;
  let c = 0;
  let d = digit(byte(s, at), hex);
  while (d >= 0) {
    c = if (c > 0x10FFFF) { c } else { c * base + d };
    at += 1;
    d = digit(byte(s, at), hex);
  }
  if (at == start || byte(s, at) != 59 || !is_character(c)) {
    return (-1, 0);
  }
  return (at + 1, c);
}

// The text of the entity `s[a:b]` that each document has, or "".
function fixed(s: string, a: i32, b: i32): string {
  let size = b - a;
  if (size == 2 && s[a + 1] == 116u8) {
    if (s[a] == 108u8) {
      return "<";
    }
    if (s[a] == 103u8) {
      return ">";
    }
  }
  if (size == 3 && reads(s, a, b, "amp")) {
    return "&";
  }
  if (size == 4 && reads(s, a, b, "apos")) {
    return "'";
  }
  if (size == 4 && reads(s, a, b, "quot")) {
    return "\"";
  }
  return "";
}

// The index of the entity `s[a:b]` in the declarations of the document,
// or -1.
function declared(names: [string], s: string, a: i32, b: i32): i32 {
  for i in 0..names.len() {
    if (reads(s, a, b, names[i])) {
      return i;
    }
  }
  return -1;
}

// The order of the bytes `s[a:b]` and the text `word`: below 0, 0, or
// above 0.
function order(s: string, a: i32, b: i32, word: string): i32 {
  let shared = (b - a).min(word.len());
  for i in 0..shared {
    let d = s[a + i] as i32 - word[i] as i32;
    if (d != 0) {
      return d;
    }
  }
  return b - a - word.len();
}

// The index of the HTML entity `s[a:b]` in the table of `std/markdown`,
// or -1.
function html_index(s: string, a: i32, b: i32): i32 {
  let low = 0;
  let high = entities.ENTITY_NAMES.len();
  while (low < high) {
    let middle = (low + high) / 2;
    let d = order(s, a, b, entities.ENTITY_NAMES[middle]);
    if (d == 0) {
      return middle;
    }
    if (d < 0) {
      high = middle;
    } else {
      low = middle + 1;
    }
  }
  return -1;
}

// Add the UTF-8 bytes of the character `c` to the buffer `h`.
function push_character(h: usize, c: i32): void {
  if (c < 0x80) {
    buf_push_byte(h, c);
  } else if (c < 0x800) {
    buf_push_byte(h, 0xC0 | c >> 6);
    buf_push_byte(h, 0x80 | c & 63);
  } else if (c < 0x10000) {
    buf_push_byte(h, 0xE0 | c >> 12);
    buf_push_byte(h, 0x80 | c >> 6 & 63);
    buf_push_byte(h, 0x80 | c & 63);
  } else {
    buf_push_byte(h, 0xF0 | c >> 18);
    buf_push_byte(h, 0x80 | c >> 12 & 63);
    buf_push_byte(h, 0x80 | c >> 6 & 63);
    buf_push_byte(h, 0x80 | c & 63);
  }
}

// Add the text of an entity to `h`. In the value of an attribute, each
// white space character of the text is a space.
function push_entity(h: usize, text: string, attribute: boolean): void {
  if (!attribute) {
    buf_push(h, text);
    return;
  }
  for i in 0..text.len() {
    let b = text[i] as i32;
    buf_push_byte(h, if (b == 9 || b == 10 || b == 13) { 32 } else { b });
  }
}

// Add the text of the entity reference `&s[a:b];` to `h`. The parser
// accepted the reference, thus the entity has text.
function push_named(k: Known, s: string, a: i32, b: i32, h: usize, attribute: boolean): void {
  let text = fixed(s, a, b);
  if (text != "") {
    buf_push(h, text);
    return;
  }
  let index = declared(k.names, s, a, b);
  if (index >= 0) {
    push_entity(h, k.values[index], attribute);
    return;
  }
  let other = html_index(s, a, b);
  if (other >= 0) {
    buf_push(h, entities.ENTITY_VALUES[other]);
  }
}

// Add the text of the reference at `at` to `h`, and give the position
// after the reference.
function push_reference(k: Known, s: string, at: i32, to: i32, h: usize, attribute: boolean): i32 {
  if (byte(s, at + 1) == 35) {
    let (end, c) = character(s, at + 2);
    if (end < 0) {
      return to;
    }
    push_character(h, c);
    return end;
  }
  let end = __memchr(s, 59, at);
  if (end < 0 || end >= to) {
    return to;
  }
  push_named(k, s, at + 1, end, h, attribute);
  return end + 1;
}

// Add the text of the byte at `at` that `TEXT_CHANGE` or `VALUE_CHANGE`
// names, and give the position after it. A carriage return and the line
// feed after it are one line feed. In the value of an attribute, a white
// space character is a space.
function push_change(k: Known, s: string, at: i32, to: i32, h: usize, mode: i32): i32 {
  let b = s[at] as i32;
  if (b == 38 && mode != RAW) {
    return push_reference(k, s, at, to, h, mode == VALUE);
  }
  if (b == 13 && at + 1 < to && s[at + 1] == 10u8) {
    return at + 1;
  }
  buf_push_byte(h, if (b == 38) { 38 } else if (mode == VALUE) { 32 } else { 10 });
  return at + 1;
}

// How `changed` reads a span: as the text of an element, as the value of
// an attribute, or as text with no references, which a comment, a CDATA
// section and a processing instruction have.
const CONTENT: i32 = 0;

const VALUE: i32 = 1;

const RAW: i32 = 2;

// The text of `s[from:to]` after its references and its line ends.
@noinline
function changed(k: Known, s: string, from: i32, to: i32, mode: i32): string {
  let view = s.as_bytes()[from:to];
  let size = to - from;
  let h = buf_new(size);
  let at = 0;
  while (at < size) {
    let stop = if (mode == VALUE) { __scan_set_bytes(view, at, VALUE_CHANGE) } else { __scan_set_bytes(view, at, TEXT_CHANGE) };
    buf_push_range(h, s, from + at, from + stop);
    at = if (stop < size) { push_change(k, s, from + stop, to, h, mode) - from } else { size };
  }
  let out = buf_take(h);
  buf_free(h);
  return out;
}

// The text of `s[from:to]` of a node or of an attribute with the flags
// `flags`. An offset outside the text gives "".
function span(k: Known, s: string, from: i32, to: i32, flags: i32, mode: i32): string {
  if (from < 0 || to < from || to > s.len()) {
    return "";
  }
  if ((flags & CHANGED) == 0) {
    return slice_unchecked(s, from, to).to_owned();
  }
  return changed(k, s, from, to, mode);
}
```

### Byte tables

Each table has 1 for the bytes of one set.

```fern
<<byte tables>>=
// 1 for each byte that is not white space.
const NOT_SPACE: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 0, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
];

// 1 for each byte that stops a run of text.
const TEXT_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of an attribute value in double quotes.
const QUOT_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of an attribute value in single quotes.
const APOS_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of a comment.
const COMMENT_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of a CDATA section.
const CDATA_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of a processing instruction.
const INSTRUCTION_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each ASCII byte that starts a name. A colon is not here.
const NAME_START: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 1,
  0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of the ASCII characters of a name.
const NAME_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 0,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
];

// 1 for each byte that can be after the name of an element in a start tag.
const TAG_NEXT: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0, 0, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that the text of a node changes.
const TEXT_CHANGE: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that the value of an attribute changes.
const VALUE_CHANGE: u8[] = [
  0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0, 0, 1, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of a declaration of a document type.
const LITERAL_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 0, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that a public identifier cannot have.
const NOT_PUBLIC: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 1, 1, 0, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 0,
  1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
];

// 1 for each control character that XML does not allow.
const CONTROL: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 0, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];

// 1 for each byte that stops a run of the value of an entity.
const ENTITY_STOP: u8[] = [
  1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1, 1, 1, 1, 1,
  1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
  0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
  0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
];
```

### Text, comments and processing instructions

A scan with `TEXT_STOP` finds the end of a run of text. The usual end is the `<` of the next tag. Each other stop goes to `text_rest`: a reference, a `]` that can start `]]>`, a carriage return, and a character that XML does not allow.

```fern
<<text>>=
// Add `steps` to the work of the parse. The parse fails above its budget.
function charged(own p: P, steps: i32): P {
  let work = p.work + steps as i64;
  if (work > p.budget) {
    return P { ...p, work: work, fault: Some(TooMuchWork) };
  }
  return P { ...p, work: work };
}

// The index of the first byte of `s[a:b]` that `set` names, or `b`.
function found(s: string, a: i32, b: i32, set: u8[]): i32 {
  return a + __scan_set_bytes(s.as_bytes()[a:b], 0, set);
}

// Fail for the name that `name_at` did not give at `i`: `end` is its
// result. `fault` is the error for no name.
@noinline
function name_failed(own p: P, end: i32, i: i32, fault: Fault): P {
  if (end < 0) {
    return failed(p, -1 - end, BadColon);
  }
  return failed(p, i, fault);
}

// Accept the reference to the entity `s[a:b]`, which is not an entity that
// each document has.
function read_entity(s: string, own p: P, a: i32, b: i32): P {
  let index = declared(p.names, s, a, b);
  if (index < 0) {
    if (p.html && html_index(s, a, b) >= 0) {
      return P { ...p, at: b + 1 };
    }
    return failed(p, a - 1, NoEntity);
  }
  match (p.forms[index]) {
    PlainForm => {},
    MarkupForm => {
      return failed(p, a - 1, MarkupEntity);
    },
    ExternalForm => {
      return failed(p, a - 1, ExternalEntity);
    }
  }
  let grown = p.grown + p.values[index].len() as i64;
  if (grown > p.budget) {
    return failed(p, a - 1, TooMuchText);
  }
  return charged(P { ...p, at: b + 1, grown: grown }, p.names.len());
}

// Accept the reference at `i`, which is `&`. `at` is then after its `;`.
@noinline
function read_reference(s: string, own p: P, i: i32): P {
  if (byte(s, i + 1) == 35) {
    let (end, _) = character(s, i + 2);
    if (end < 0) {
      return failed(p, i, BadReference);
    }
    return P { ...p, at: end };
  }
  let end = bare_name(s, i + 1, p.spaces);
  if (end == i + 1 || byte(s, end) != 59) {
    return failed(p, i, BadReference);
  }
  if (fixed(s, i + 1, end) != "") {
    return P { ...p, at: end + 1 };
  }
  return read_entity(s, p, i + 1, end);
}

// The error of the byte `b` at `at` in text, or 0. The byte is one of
// `TEXT_STOP`, and it is not `<` and not `&`.
function text_error(s: string, at: i32, b: i32): Option[Fault] {
  if (b == 13 || b == 93 && !starts(s, at, "]]>")) {
    return None;
  }
  return Some(if (b == 93) { SectionEnd } else if (b < 0) { NoEndTag } else { BadCharacter });
}

// Read on in text from `from`, where a byte of `TEXT_STOP` is. `at` is
// then the `<` that ends the text, and `mark` is the flags of the text.
@noinline
function text_rest(s: string, own p: P, from: i32): P {
  let at = from;
  let flags = 0;
  while (true) {
    let b = byte(s, at);
    if (b == 60) {
      return P { ...p, at: at, mark: flags };
    }
    if (b == 38) {
      p = read_reference(s, p, at);
      if (p.fault.is_some()) {
        return p;
      }
      at = p.at - 1;
    } else {
      if let Some(fault) = text_error(s, at, b) {
        return failed(p, at, fault);
      }
    }
    if (b != 93) {
      flags = CHANGED;
    }
    at = __scan_set(s, at + 1, TEXT_STOP);
  }
}

// Add the text node that starts at `i` in an element.
function read_text(s: string, own p: P, i: i32): P {
  let end = __scan_set(s, i, TEXT_STOP);
  let flags = 0;
  if (byte(s, end) != 60) {
    p = text_rest(s, p, end);
    if (p.fault.is_some()) {
      return p;
    }
    end = p.at;
    flags = p.mark;
  }
  if (NOT_SPACE[s[i] as i32] == 0u8 && blanks(s, i) >= end) {
    flags |= BLANK;
  }
  return P { ...p, nodes: p.nodes.append(pair(TEXT | flags, i)).append(pair(end, 0)), at: end };
}

// Where a text ends. `Closed` has the position of its end and the flags of
// the text, and `Unclosed` has the place of an error.
enum Close { Closed(i32, i32), Unclosed(i32, Fault) }

// The first position at or after `from` where `close` starts.
function until(s: string, from: i32, stops: u8[], close: string): Close {
  let at = __scan_set(s, from, stops);
  let flags = 0;
  let first = close[0] as i32;
  while (true) {
    let b = byte(s, at);
    if (b == 13) {
      flags = CHANGED;
    } else if (b < 0) {
      return Unclosed(from, NoEnd);
    } else if (b != first) {
      return Unclosed(at, BadCharacter);
    } else if (starts(s, at, close)) {
      return Closed(at, flags);
    }
    at = __scan_set(s, at + 1, stops);
  }
}

// Add the comment that starts at `i` with `<!--`.
function read_comment(s: string, own p: P, i: i32): P {
  let (end, flags) = match (until(s, i + 4, COMMENT_STOP, "--")) {
    Closed(at, seen) => (at, seen),
    Unclosed(at, fault) => {
      return failed(p, at, fault);
    },
  };
  if (byte(s, end + 2) != 62) {
    return failed(p, end, BadComment);
  }
  return P { ...p, nodes: p.nodes.append(pair(COMMENT | flags, i + 4)).append(pair(end, 0)), at: end + 3 };
}

// Add the CDATA section that starts at `i` with `<![CDATA[`.
function read_section(s: string, own p: P, i: i32): P {
  let (end, flags) = match (until(s, i + 9, CDATA_STOP, "]]>")) {
    Closed(at, seen) => (at, seen),
    Unclosed(at, fault) => {
      return failed(p, at, fault);
    },
  };
  return P { ...p, nodes: p.nodes.append(pair(CDATA | flags, i + 9)).append(pair(end, 0)), at: end + 3 };
}

// Is `s[a:b]` the name `xml` in letters of the two cases?
function is_xml(s: string, a: i32, b: i32): boolean {
  return b - a == 3 && (s[a] as i32 | 32) == 120 && (s[a + 1] as i32 | 32) == 109 && (s[a + 2] as i32 | 32) == 108;
}

// Add the processing instruction that starts at `i` with `<?`.
@noinline
function read_instruction(s: string, own p: P, i: i32): P {
  let end = bare_name(s, i + 2, p.spaces);
  if (end == i + 2 || is_xml(s, i + 2, end)) {
    return failed(p, i, BadInstruction);
  }
  let data = blanks(s, end);
  if (data == end && !starts(s, end, "?>")) {
    return failed(p, end, BadInstruction);
  }
  let (close, flags) = match (until(s, data, INSTRUCTION_STOP, "?>")) {
    Closed(at, seen) => (at, seen),
    Unclosed(at, fault) => {
      return failed(p, at, fault);
    },
  };
  return P { ...p, nodes: p.nodes.append(pair(INSTRUCTION | flags, i + 2)).append(pair(end, data)).append(pair(close, 0)), at: close + 2 };
}
```

### Attributes

`read_attribute` reads the usual form first: an ASCII name, `=`, and a value in double quotes with no reference and no white space that changes. Each other form goes to `wide_attribute`.

An attribute with a prefix gets its namespace at once when the cache of prefixes has the prefix. A start tag can declare a prefix after the attribute that uses it. Thus a tag with a namespace declaration gives each attribute its namespace again after the declarations.

```fern
<<attributes>>=
// The position of the quote that starts a value, after the name that ends
// at `end` and the `=`. Below 0 for an error: the place of the error is -1
// minus the result.
function quote_at(s: string, end: i32): i32 {
  let eq = if (byte(s, end) == 61) { end } else { blanks(s, end) };
  if (byte(s, eq) != 61) {
    return -1 - eq;
  }
  let next = byte(s, eq + 1);
  let q = if (next == 34 || next == 39) { eq + 1 } else { blanks(s, eq + 1) };
  let b = byte(s, q);
  if (b != 34 && b != 39) {
    return -1 - q;
  }
  return q;
}

// The error of the byte `b` in the value of an attribute. The byte is one
// of the stops of the value, and it is not the quote and not `&`.
function value_error(b: i32): Fault {
  if (b == 60) {
    return LessInValue;
  }
  return if (b < 0) { NoEnd } else { BadCharacter };
}

// Read on in the value of an attribute from `from`, where a byte that
// stops the value is. `at` is then the quote that ends the value.
@noinline
function value_rest(s: string, own p: P, from: i32, quote: i32): P {
  let at = from;
  while (true) {
    let b = byte(s, at);
    if (b == quote) {
      return P { ...p, at: at, mark: CHANGED };
    }
    if (b == 38) {
      p = read_reference(s, p, at);
      if (p.fault.is_some()) {
        return p;
      }
      at = p.at;
    } else if (b == 9 || b == 10 || b == 13) {
      at += 1;
    } else {
      return failed(p, at, value_error(b));
    }
    at = if (quote == 34) { __scan_set(s, at, QUOT_STOP) } else { __scan_set(s, at, APOS_STOP) };
  }
}

// The bits of `noted`. `PREFIXED`: an attribute of the start tag has a
// prefix whose namespace the tag does not have yet. `DECLARED`: an
// attribute of the start tag is a namespace declaration.
const PREFIXED: i32 = 1;

const DECLARED: i32 = 2;

// Is the name `s[i:end]` with the colon `colon` a namespace declaration?
function declares(s: string, i: i32, colon: i32, end: i32): boolean {
  return starts(s, i, "xmlns") && (end == i + 5 || colon == i + 5);
}

// Add the attribute `s[i:end]` with the colon `colon`, whose value ends
// at the double quote at `stop` and has no character that changes.
@inline
function plain_attribute(s: string, own p: P, i: i32, colon: i32, end: i32, stop: i32): P {
  let space = 0;
  let noted = p.noted;
  if (colon >= 0) {
    space = cached(s, p, i, colon);
    if (space < 0) {
      space = 0;
      noted |= PREFIXED;
    }
  }
  if (s[i] == 120u8 && declares(s, i, colon, end)) {
    noted |= DECLARED;
  }
  let local = if (colon < 0) { i } else { colon + 1 };
  return P { ...p, attrs: p.attrs.append(pair(i, end)).append(pair(end + 2, stop)).append(pair(space << 8, local)), at: stop + 1, noted: noted };
}

// Add the attribute whose name starts at `i`. `at` is then after its
// value.
function read_attribute(s: string, own p: P, i: i32): P {
  let name = ascii_name(s, i, p.spaces);
  let end = low(name);
  if (end > i && end + 2 < s.len() && s[end] == 61u8 && s[end + 1] == 34u8) {
    let stop = __scan_set(s, end + 2, QUOT_STOP);
    if (stop < s.len() && s[stop] == 34u8) {
      return plain_attribute(s, p, i, high(name), end, stop);
    }
  }
  return wide_attribute(s, p, i);
}

// Add the attribute whose name starts at `i`, in each form that an
// attribute can have.
@noinline
function wide_attribute(s: string, own p: P, i: i32): P {
  let (end, colon) = name_at(s, i, p.spaces);
  if (end <= i) {
    return name_failed(p, end, i, BadAttribute);
  }
  let q = quote_at(s, end);
  if (q < 0) {
    return failed(p, -1 - q, BadAttribute);
  }
  let quote = s[q] as i32;
  let stop = if (quote == 34) { __scan_set(s, q + 1, QUOT_STOP) } else { __scan_set(s, q + 1, APOS_STOP) };
  let flags = 0;
  if (byte(s, stop) != quote) {
    p = value_rest(s, p, stop, quote);
    if (p.fault.is_some()) {
      return p;
    }
    stop = p.at;
    flags = p.mark;
  }
  let local = if (colon < 0) { i } else { colon + 1 };
  let noted = p.noted | (if (colon < 0) { 0 } else { PREFIXED }) | (if (declares(s, i, colon, end)) { DECLARED } else { 0 });
  return P { ...p, attrs: p.attrs.append(pair(i, end)).append(pair(q + 1, stop)).append(pair(flags, local)), at: stop + 1, noted: noted };
}

// Add the attributes of the start tag whose name ends at `from`. `at` is
// then the `>` or the `/` that ends the tag.
function read_attributes(s: string, own p: P, from: i32): P {
  let i = from;
  while (true) {
    let name = gap(s, i);
    let b = byte(s, name);
    if (b == 62 || b == 47) {
      return P { ...p, at: name };
    }
    if (name == i) {
      return failed(p, i, if (b < 0) { NoEnd } else { BadTag });
    }
    p = read_attribute(s, p, name);
    if (p.fault.is_some()) {
      return p;
    }
    i = p.at;
  }
}
```

### Namespaces

`binds` has one record for each namespace declaration of the document, and `scope` has the records that are in effect. The end of an element cuts `scope` to its length before the start tag.

A prefix has a key: a number that the parser makes from its bytes. A cache of eight places gives the namespace of a key without a search of the scope. A search adds its length to the work of the parse, and a parse fails above its budget. Thus a document cannot make the searches take a time that is quadratic in its length.

Two attributes of one element must not have the same name, and must not have the same namespace and local name. The parser compares each two attributes of an element with 16 attributes at most, and sorts the attributes of an element with more.

```fern
<<namespaces>>=
// The keys of the prefixes of more than 3 bytes are above this number.
const LONG: i32 = 0x40000000;

// A number for the prefix `s[a:b]` of more than 3 bytes.
@noinline
function long_key(s: string, a: i32, b: i32): i32 {
  let key = b - a;
  for i in a..b {
    key = (key & 0x1FFFFFF) << 5 ^ key >> 20 ^ s[i] as i32;
  }
  return LONG | key & 0x3FFFFFFF;
}

// A number for the prefix `s[a:b]`, which is not empty. Two prefixes of 3
// bytes at most have the same key only when they are the same prefix.
@inline
function prefix_key(s: string, a: i32, b: i32): i32 {
  let size = b - a;
  if (size == 1) {
    return 0x1000000 | s[a] as i32;
  }
  if (size == 2) {
    return 0x2000000 | s[a] as i32 | s[a + 1] as i32 << 8;
  }
  if (size == 3) {
    return 0x3000000 | s[a] as i32 | s[a + 1] as i32 << 8 | s[a + 2] as i32 << 16;
  }
  return long_key(s, a, b);
}

// Is the record `r` of `binds` for the prefix `s[a:b]` with the key `key`?
function binds_to(s: string, binds: [i32], r: i32, key: i32, a: i32, b: i32): boolean {
  return binds[r] == key && (key < LONG || same(s, binds[r + 1], binds[r + 2], a, b));
}

// The key of the prefix `xml`.
const XML_KEY: i32 = 0x36C6D78;

// The number of the places of the cache of `lookup`, less 1.
const HINTS: i32 = 7;

// The cache of `lookup` when it has no prefix. A place has three numbers:
// the key of a prefix, its namespace, and its record of `binds`.
const NO_HINTS: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0];

// The place in the cache of the prefix with the key `key`.
@inline
function slot(key: i32): i32 {
  return ((key ^ key >> 8 ^ key >> 16 ^ key >> 24) & HINTS) * 3;
}

// The namespace of the prefix `s[a:b]` when the cache has the prefix, or
// -1.
@inline
function cached(s: string, p: P, a: i32, b: i32): i32 {
  let key = prefix_key(s, a, b);
  let at = slot(key);
  if (p.hints[at] != key) {
    return -1;
  }
  if (key >= LONG && !binds_to(s, p.binds, p.hints[at + 2], key, a, b)) {
    return -1;
  }
  return p.hints[at + 1];
}

// The cache with the namespace `id` and the record `r` for the key `key`.
function hinted(own hints: i32[], key: i32, id: i32, r: i32): i32[] {
  let at = slot(key);
  return hints.with(at, key).with(at + 1, id).with(at + 2, r);
}

// The namespace of the prefix `s[a:b]`, in `mark`. The cache does not
// have the prefix.
@noinline
function lookup(s: string, own p: P, a: i32, b: i32): P {
  let key = prefix_key(s, a, b);
  let size = p.scope.len();
  let k = size - 1;
  while (k >= 0) {
    let r = p.scope[k];
    if (binds_to(s, p.binds, r, key, a, b)) {
      let id = p.binds[r + 3];
      return charged(P { ...p, mark: id, hints: hinted(p.hints, key, id, r) }, size - k);
    }
    k -= 1;
  }
  if (key == XML_KEY) {
    return charged(P { ...p, mark: XML_ID, hints: hinted(p.hints, key, XML_ID, 0) }, size);
  }
  return charged(failed(p, a, NoPrefix), size);
}

// The identifier of the namespace `uri`, in `mark`.
function interned(own p: P, uri: string): P {
  for i in 0..p.uris.len() {
    if (p.uris[i] == uri) {
      return charged(P { ...p, mark: i }, i + 1);
    }
  }
  let id = p.uris.len();
  return charged(P { ...p, uris: p.uris.append(uri), mark: id }, id);
}

// Can a declaration give the prefix `s[from:to]` the namespace `uri`? The
// prefix is empty for the default namespace.
function bindable(s: string, from: i32, to: i32, uri: string): boolean {
  if (reads(s, from, to, "xmlns") || uri == XMLNS_NAMESPACE) {
    return false;
  }
  if (reads(s, from, to, "xml") != (uri == XML_NAMESPACE)) {
    return false;
  }
  return from == to || uri != "";
}

// Add the namespace declaration of the attribute `k` to the scope.
function bind(s: string, own p: P, k: i32): P {
  let a = low(p.attrs[k]);
  let end = high(p.attrs[k]);
  let flags = low(p.attrs[k + 2]);
  let known = Known { names: p.names, values: p.values, forms: p.forms, html: p.html };
  let uri = span(known, s, low(p.attrs[k + 1]), high(p.attrs[k + 1]), flags, VALUE);
  let from = if (end == a + 5) { end } else { a + 6 };
  if (!bindable(s, from, end, uri)) {
    return failed(p, a, BadNamespace);
  }
  p = interned(p, uri);
  if (p.fault.is_some()) {
    return p;
  }
  let id = p.mark;
  let record = p.binds.len();
  let base = if (from == end) { id } else { p.base };
  let local = high(p.attrs[k + 2]);
  return P { ...p, binds: p.binds.append(prefix_key(s, from, end)).append(from).append(end).append(id), scope: p.scope.append(record), attrs: p.attrs.with(k + 2, pair(XMLNS_ID << 8 | flags | DECLARES, local)), hints: NO_HINTS, base: base };
}

// Add the namespace declarations of the `count` attributes from `first`
// to the scope.
@noinline
function declarations(s: string, own p: P, first: i32, count: i32): P {
  for n in 0..count {
    let k = first + n * ATTRIBUTE;
    let a = low(p.attrs[k]);
    if (s[a] == 120u8 && starts(s, a, "xmlns") && (high(p.attrs[k]) == a + 5 || high(p.attrs[k + 2]) == a + 6)) {
      p = bind(s, p, k);
      if (p.fault.is_some()) {
        return p;
      }
    }
  }
  return p;
}

// The order of the bytes `s[a:b]` and `s[c:d]`: below 0, 0, or above 0.
function compared(s: string, a: i32, b: i32, c: i32, d: i32): i32 {
  let shared = (b - a).min(d - c);
  for i in 0..shared {
    let difference = s[a + i] as i32 - s[c + i] as i32;
    if (difference != 0) {
      return difference;
    }
  }
  return b - a - (d - c);
}

// The order of the names of the attributes `x` and `y`: their namespaces,
// and then their local names.
function ranked(s: string, attrs: [u64], x: i32, y: i32): i32 {
  let space = (low(attrs[x + 2]) >> 8) - (low(attrs[y + 2]) >> 8);
  if (space != 0) {
    return space;
  }
  return compared(s, high(attrs[x + 2]), high(attrs[x]), high(attrs[y + 2]), high(attrs[y]));
}

// An attribute that has the name of an attribute before it, or -1: a
// comparison of each two attributes.
function paired(s: string, attrs: [u64], first: i32, count: i32): i32 {
  for x in 1..count {
    let k = first + x * ATTRIBUTE;
    let word = attrs[k + 2];
    let end = high(attrs[k]);
    for y in 0..x {
      let other = first + y * ATTRIBUTE;
      let its = attrs[other + 2];
      if (s[high(word)] == s[high(its)] && low(word) >> 8 == low(its) >> 8 && same(s, high(word), end, high(its), high(attrs[other]))) {
        return k;
      }
    }
  }
  return -1;
}

// An attribute that has the name of a different attribute, or -1: a sort
// of the attributes.
function sorted(s: string, attrs: u64[], first: i32, count: i32): i32 {
  let ids: i32[] = [];
  for n in 0..count {
    ids = ids.append(first + n * ATTRIBUTE);
  }
  let order = cmp.sort_by(ids, (x: i32, y: i32): i32 => ranked(s, attrs, x, y));
  for n in 1..count {
    if (ranked(s, attrs, order[n - 1], order[n]) == 0) {
      return order[n];
    }
  }
  return -1;
}

// The most attributes that `paired` compares.
const PAIRS: i32 = 16;

// Fail when two of the `count` attributes from `first` have the same name.
@noinline
function distinct(s: string, own p: P, first: i32, count: i32): P {
  let twin = if (count <= PAIRS) { paired(s, p.attrs, first, count) } else { sorted(s, p.attrs, first, count) };
  if (twin >= 0) {
    let at = low(p.attrs[twin]);
    return failed(p, at, SameAttribute);
  }
  return p;
}

// Give the `count` attributes from `first` their namespaces, and fail for
// two attributes with the same name.
@noinline
function attributed(s: string, own p: P, first: i32, count: i32): P {
  for n in 0..count {
    let k = first + n * ATTRIBUTE;
    let a = low(p.attrs[k]);
    let local = high(p.attrs[k + 2]);
    let word = low(p.attrs[k + 2]);
    if (local > a && (word & DECLARES) == 0) {
      let id = cached(s, p, a, local - 1);
      if (id < 0) {
        p = lookup(s, p, a, local - 1);
        if (p.fault.is_some()) {
          return p;
        }
        id = p.mark;
      }
      p = P { ...p, attrs: p.attrs.with(k + 2, pair(id << 8 | word & 255, local)) };
    }
  }
  if (count > 1) {
    return distinct(s, p, first, count);
  }
  return p;
}

// Add the declarations of the start tag whose name is `s[i:...]` with the
// colon `colon` to the scope. `mark` is then the namespace of the element.
function spaced(s: string, own p: P, i: i32, colon: i32, first: i32, count: i32): P {
  if ((p.noted & DECLARED) != 0) {
    p = declarations(s, p, first, count);
    if (p.fault.is_some()) {
      return p;
    }
  }
  if (colon < 0) {
    return P { ...p, mark: p.base };
  }
  let id = cached(s, p, i, colon);
  if (id < 0) {
    return lookup(s, p, i, colon);
  }
  return P { ...p, mark: id };
}
```

### Elements

The parser does not call itself for a child element. `stack` has two words for each open element, and `Options.depth` limits its length.

```fern
<<elements>>=
// End the declarations of an element: the scope has `saved` records
// again, and the default namespace is `base` again.
@noinline
function unbound(own p: P, saved: i32, base: i32): P {
  return P { ...p, scope: p.scope.truncate(saved), hints: NO_HINTS, base: base };
}

// The number of words of `stack` for one open element.
const OPEN: i32 = 2;

// End the start tag of `node` at `close`, which is `>` or `/`. `saved` is
// the length of the scope before the tag, and `base` is the default
// namespace before the tag.
function opened(s: string, own p: P, node: i32, close: i32, saved: i32, base: i32): P {
  if (p.stack.len() >= OPEN * p.depth) {
    return failed(p, close, TooDeep);
  }
  if (byte(s, close) == 62) {
    return P { ...p, stack: p.stack.append(pair(node, saved)).append(pair(base, 0)), at: close + 1 };
  }
  if (byte(s, close + 1) != 62) {
    return failed(p, close, BadTag);
  }
  if (saved != p.scope.len()) {
    return unbound(P { ...p, at: close + 2 }, saved, base);
  }
  return P { ...p, at: close + 2 };
}

// The most attributes of one element.
const MOST: i32 = 8388607;

// Add the element whose start tag has its name at `i`.
function open_tag(s: string, own p: P, i: i32): P {
  let name = ascii_name(s, i, p.spaces);
  let end = low(name);
  if (end > i && TAG_NEXT[byte(s, end) & 255] != 0u8) {
    return tagged(s, p, i, high(name), end);
  }
  let (last, colon) = name_at(s, i, p.spaces);
  if (last <= i) {
    return name_failed(p, last, i, BadTag);
  }
  return tagged(s, p, i, colon, last);
}

// Add the element of the start tag whose name is `s[i:end]` with the colon
// `colon`.
function tagged(s: string, own p: P, i: i32, colon: i32, end: i32): P {
  let first = p.attrs.len();
  let saved = p.scope.len();
  let base = p.base;
  p = read_attributes(s, p, end);
  let count = (p.attrs.len() - first) / ATTRIBUTE;
  if (p.fault.is_some() || count > MOST) {
    return if (p.fault.is_some()) { p } else { failed(p, i, TooMuchWork) };
  }
  let close = p.at;
  let noted = if (p.spaces) { p.noted } else { 0 };
  let space = p.base;
  if (noted != 0 || colon >= 0) {
    p = spaced(s, p, i, colon, first, count);
    if (p.fault.is_some()) {
      return p;
    }
    space = p.mark;
  }
  let node = p.nodes.len();
  p = P { ...p, nodes: p.nodes.append(pair(ELEMENT | count << 8, i)).append(pair(end, node + 3)).append(pair(first, space)), noted: 0 };
  if (noted != 0) {
    p = attributed(s, p, first, count);
  } else if (count > 1) {
    p = distinct(s, p, first, count);
  }
  if (p.fault.is_some()) {
    return p;
  }
  return opened(s, p, node, close, saved, base);
}

// The error of an end tag at `at`, where a name or the `>` of the tag is
// not: the tag has a different name, the tag is not correct, or the text
// ends.
function close_error(s: string, at: i32): Fault {
  let b = byte(s, at);
  if (b < 0) {
    return NoEnd;
  }
  return if (b < 128 && b != 58 && NAME_STOP[b] != 0u8) { BadTag } else { OtherName };
}

// End the open element at the end tag whose name starts at `i`.
function close_tag(s: string, own p: P, i: i32): P {
  let top = p.stack.len() - OPEN;
  let node = low(p.stack[top]);
  let a = high(p.nodes[node]);
  let name_end = low(p.nodes[node + 1]);
  let end = i + name_end - a;
  if (end > s.len() || !twin(s, a, i, name_end - a)) {
    return failed(p, i, if (NAME_START[byte(s, i) & 255] != 0u8) { OtherName } else { close_error(s, i) });
  }
  let at = if (byte(s, end) == 62) { end } else { blanks(s, end) };
  if (byte(s, at) != 62) {
    if (at == end) {
      return failed(p, i, close_error(s, at));
    }
    return failed(p, at, if (at < s.len()) { BadTag } else { NoEnd });
  }
  let saved = high(p.stack[top]);
  let base = low(p.stack[top + 1]);
  let next = P { ...p, nodes: p.nodes.with(node + 1, pair(name_end, p.nodes.len())), stack: p.stack.truncate(top), at: at + 1 };
  if (saved != next.scope.len()) {
    return unbound(next, saved, base);
  }
  return next;
}

// Add the comment or the CDATA section at `i`, which starts with `<!`.
@noinline
function read_bang(s: string, own p: P, i: i32): P {
  if (starts(s, i, "<!--")) {
    return read_comment(s, p, i);
  }
  if (starts(s, i, "<![CDATA[")) {
    return read_section(s, p, i);
  }
  return failed(p, i, BadMarkup);
}

// Read one node or one end tag of the content of an element.
function step(s: string, own p: P): P {
  let i = p.at;
  if (byte(s, i) != 60) {
    return read_text(s, p, i);
  }
  let next = byte(s, i + 1);
  if (next == 47) {
    return close_tag(s, p, i + 2);
  }
  if (next == 33) {
    return read_bang(s, p, i);
  }
  if (next == 63) {
    return read_instruction(s, p, i);
  }
  return open_tag(s, p, i + 1);
}
```

### The document type declaration

The parser reads the entity declarations of the internal subset. It steps across each other declaration to the `>` that ends it, and it does not check the grammar of that declaration.

```fern
<<document type>>=
// The quoted literal after the white space at `i`: its start and its end.
// The start is -1 when no literal is there.
function literal(s: string, i: i32): (i32, i32) {
  let q = blanks(s, i);
  let quote = byte(s, q);
  if (q == i || quote != 34 && quote != 39) {
    return (-1, i);
  }
  let end = __memchr(s, quote, q + 1);
  if (end < 0) {
    return (-1, i);
  }
  return (q + 1, end);
}

// An external identifier: the public identifier `s[from:to]`, the system
// identifier, and the position after the two. A part that is not there
// is -1. `at` is -1 for an identifier that is not correct.
struct External { from: i32, to: i32, system_from: i32, system_to: i32, at: i32 }

// The external identifier after the white space at `i`. When none is
// there, `at` is `i`.
function external(s: string, i: i32): External {
  let none = External { from: -1, to: -1, system_from: -1, system_to: -1, at: i };
  let at = blanks(s, i);
  let public = starts(s, at, "PUBLIC");
  if (at == i || !public && !starts(s, at, "SYSTEM")) {
    return none;
  }
  let from = -1;
  let to = -1;
  let next = at + 6;
  if (public) {
    let (a, b) = literal(s, next);
    if (a < 0 || found(s, a, b, NOT_PUBLIC) < b) {
      return External { ...none, at: -1 };
    }
    from = a;
    to = b;
    next = b + 1;
  }
  let (c, d) = literal(s, next);
  if (c < 0 || found(s, c, d, CONTROL) < d) {
    return External { ...none, at: -1 };
  }
  return External { from: from, to: to, system_from: c, system_to: d, at: d + 1 };
}

// Add the character reference of the value of an entity at `at` to `h`.
// The result is the position after it and the form that it gives the
// entity. None is an error.
function replaced_character(s: string, at: i32, to: i32, h: usize): Option[(i32, Form)] {
  let (end, c) = character(s, at + 2);
  if (end < 0 || end > to) {
    return None;
  }
  push_character(h, c);
  return Some((end, if (c == 60 || c == 38) { MarkupForm } else { PlainForm }));
}

// Add the text of the byte of `ENTITY_STOP` at `at` to `h`, in the value
// of an entity that ends at `to`. The result is the position after it and
// the form that it gives the entity. None is an error.
function replaced(s: string, at: i32, to: i32, h: usize, spaces: boolean): Option[(i32, Form)] {
  let b = s[at] as i32;
  if (b == 60 || b == 13) {
    if (b == 60 || byte(s, at + 1) != 10) {
      buf_push_byte(h, if (b == 60) { 60 } else { 10 });
    }
    return Some((at + 1, if (b == 60) { MarkupForm } else { PlainForm }));
  }
  if (b != 38) {
    return None;
  }
  if (byte(s, at + 1) == 35) {
    return replaced_character(s, at, to, h);
  }
  let end = bare_name(s, at + 1, spaces);
  if (end == at + 1 || end >= to || s[end] != 59u8) {
    return None;
  }
  buf_push_range(h, s, at, end + 1);
  return Some((end + 1, MarkupForm));
}

// The replacement text of the entity value `s[a:b]`, and its form.
// None is a value that is not correct.
function replacement(s: string, a: i32, b: i32, spaces: boolean): Option[(string, Form)] {
  let view = s.as_bytes()[a:b];
  let size = b - a;
  let h = buf_new(size);
  let at = 0;
  let form = PlainForm;
  while (at < size) {
    let stop = __scan_set_bytes(view, at, ENTITY_STOP);
    buf_push_range(h, s, a + at, a + stop);
    at = stop;
    if (at < size) {
      let Some((next, part)) = replaced(s, a + at, b, h, spaces) else {
        buf_free(h);
        return None;
      };
      if (part != PlainForm) {
        form = part;
      }
      at = next - a;
    }
  }
  let out = buf_take(h);
  buf_free(h);
  return Some((out, form));
}

// Keep the entity `s[name:end]` with the text `text` and the form `form`.
// The first declaration of a name is its declaration. The module keeps no
// parameter entity, and no entity after a reference to a parameter entity.
function recorded(own p: P, s: string, name: i32, end: i32, percent: i32, text: string, form: Form): P {
  let steps = p.names.len();
  if (percent != 0 || p.partial || fixed(s, name, end) != "" || declared(p.names, s, name, end) >= 0) {
    return charged(p, steps);
  }
  let key = slice_unchecked(s, name, end).to_owned();
  return charged(P { ...p, names: p.names.append(key), values: p.values.append(text), forms: p.forms.append(form) }, steps);
}

// Read the value of an entity declaration, which is the literal at `q`.
function entity_value(s: string, own p: P, q: i32, name: i32, end: i32, percent: i32): P {
  let close = __memchr(s, s[q] as i32, q + 1);
  if (close < 0) {
    return failed(p, q, NoEnd);
  }
  let Some((text, form)) = replacement(s, q + 1, close, p.spaces) else {
    return failed(p, q, BadDoctype);
  };
  return recorded(P { ...p, at: close + 1 }, s, name, end, percent, text, form);
}

// Read the external identifier of an entity declaration after `end`, and
// the notation of an entity that is not parsed.
function entity_external(s: string, own p: P, end: i32, name: i32, percent: i32): P {
  let x = external(s, end);
  if (x.at < 0 || x.at == end) {
    return failed(p, end, BadDoctype);
  }
  let at = x.at;
  let data = blanks(s, at);
  if (percent == 0 && data > at && starts(s, data, "NDATA")) {
    let notation = blanks(s, data + 5);
    at = bare_name(s, notation, p.spaces);
    if (notation == data + 5 || at == notation) {
      return failed(p, data, BadDoctype);
    }
  }
  return recorded(P { ...p, at: at }, s, name, end, percent, "", ExternalForm);
}

// The name of the entity declaration at `i`: its start, its end, and 1
// for a parameter entity. The start is -1 for a declaration that is not
// correct.
function entity_name(s: string, i: i32, spaces: boolean): (i32, i32, i32) {
  let at = blanks(s, i + 8);
  let percent = byte(s, at) == 37;
  let name = if (percent) { blanks(s, at + 1) } else { at };
  let end = bare_name(s, name, spaces);
  if (at == i + 8 || percent && name == at + 1 || end == name || blanks(s, end) == end) {
    return (-1, 0, 0);
  }
  return (name, end, if (percent) { 1 } else { 0 });
}

// Read the entity declaration at `i`, which starts with `<!ENTITY`.
function entity_declaration(s: string, own p: P, i: i32): P {
  let (name, end, percent) = entity_name(s, i, p.spaces);
  if (name < 0) {
    return failed(p, i, BadDoctype);
  }
  let value = blanks(s, end);
  let quote = byte(s, value);
  p = if (quote == 34 || quote == 39) { entity_value(s, p, value, name, end, percent) } else { entity_external(s, p, end, name, percent) };
  if (p.fault.is_some()) {
    return p;
  }
  let close = blanks(s, p.at);
  if (byte(s, close) != 62) {
    return failed(p, close, BadDoctype);
  }
  return P { ...p, at: close + 1 };
}

// Go to the end of the declaration at `i`, which the module does not
// read.
function skipped(s: string, own p: P, i: i32): P {
  let at = __scan_set(s, i + 1, LITERAL_STOP);
  while (true) {
    let b = byte(s, at);
    if (b == 62) {
      return P { ...p, at: at + 1 };
    }
    if (b != 34 && b != 39) {
      return failed(p, at, if (b < 0) { NoEnd } else { BadDoctype });
    }
    let end = __memchr(s, b, at + 1);
    if (end < 0) {
      return failed(p, at, NoEnd);
    }
    at = __scan_set(s, end + 1, LITERAL_STOP);
  }
}

// Read the declaration, the comment or the processing instruction at `i`
// in the internal subset. A comment and a processing instruction of the
// subset are not nodes of the document.
function subset_part(s: string, own p: P, i: i32): P {
  let size = p.nodes.len();
  if (starts(s, i, "<!--") || starts(s, i, "<?")) {
    p = if (byte(s, i + 1) == 63) { read_instruction(s, p, i) } else { read_comment(s, p, i) };
    return P { ...p, nodes: p.nodes.truncate(size) };
  }
  if (starts(s, i, "<!ENTITY")) {
    return entity_declaration(s, p, i);
  }
  if (starts(s, i, "<!ELEMENT") || starts(s, i, "<!ATTLIST") || starts(s, i, "<!NOTATION")) {
    return skipped(s, p, i);
  }
  return failed(p, i, if (byte(s, i) < 0) { NoEnd } else { BadDoctype });
}

// Read the reference to a parameter entity at `i` in the internal subset.
function parameter(s: string, own p: P, i: i32): P {
  let end = bare_name(s, i + 1, p.spaces);
  if (end == i + 1 || byte(s, end) != 59) {
    return failed(p, i, BadDoctype);
  }
  return P { ...p, at: end + 1, partial: true };
}

// Read the internal subset from `i`. `at` is then after its `]`.
function subset(s: string, own p: P, i: i32): P {
  p = P { ...p, at: i };
  while (p.fault.is_none()) {
    let at = blanks(s, p.at);
    let b = byte(s, at);
    if (b == 93) {
      return P { ...p, at: at + 1 };
    }
    p = if (b == 37) { parameter(s, p, at) } else { subset_part(s, p, at) };
  }
  return p;
}

// Add the document type declaration that starts at `i` with `<!DOCTYPE`.
function read_doctype(s: string, own p: P, i: i32): P {
  let name = blanks(s, i + 9);
  let (end, _) = name_at(s, name, p.spaces);
  if (name == i + 9 || end <= name) {
    return failed(p, i, BadDoctype);
  }
  let x = external(s, end);
  if (x.at < 0) {
    return failed(p, end, BadDoctype);
  }
  p = P { ...p, nodes: p.nodes.append(pair(DOCTYPE, name)).append(pair(end, 0)).append(pair(x.from, x.to)).append(pair(x.system_from, x.system_to)) };
  let at = blanks(s, x.at);
  if (byte(s, at) == 91) {
    p = subset(s, p, at + 1);
    if (p.fault.is_some()) {
      return p;
    }
    at = blanks(s, p.at);
  }
  if (byte(s, at) != 62) {
    return failed(p, at, BadDoctype);
  }
  return P { ...p, at: at + 1 };
}
```

### The prolog and the document

A document is a prolog, one element, and then comments, processing instructions and white space.

```fern
<<document>>=
// Are the bytes `s[a:b]` digits, and is one there?
function digits(s: string, a: i32, b: i32): boolean {
  for i in a..b {
    if (digit(s[i] as i32, false) < 0) {
      return false;
    }
  }
  return b > a;
}

// Are the bytes `s[a:b]` the name of an encoding?
function encoding_name(s: string, a: i32, b: i32): boolean {
  if (b <= a || (s[a] as i32 | 32) < 97 || (s[a] as i32 | 32) > 122) {
    return false;
  }
  for i in a..b {
    if (s[i] >= 128u8 || NAME_STOP[s[i] as i32] != 0u8) {
      return false;
    }
  }
  return true;
}

// Is `s[a:b]` a correct value of the pseudo-attribute `name` of an XML
// declaration?
function pseudo_value(s: string, a: i32, b: i32, name: string): boolean {
  if (name == "version") {
    return starts(s, a, "1.") && digits(s, a + 2, b);
  }
  if (name == "standalone") {
    return reads(s, a, b, "yes") || reads(s, a, b, "no");
  }
  return encoding_name(s, a, b);
}

// The position after the pseudo-attribute `name` at `i` of an XML
// declaration. `i` when it is not there, and -1 when it is not correct.
function pseudo(s: string, i: i32, name: string): i32 {
  let at = blanks(s, i);
  if (at == i || !starts(s, at, name)) {
    return i;
  }
  let q = quote_at(s, at + name.len());
  if (q < 0) {
    return -1;
  }
  let end = __memchr(s, s[q] as i32, q + 1);
  if (end < 0 || !pseudo_value(s, q + 1, end, name)) {
    return -1;
  }
  return end + 1;
}

// Read the XML declaration at `i`, which starts with `<?xml` and white
// space.
function xml_declaration(s: string, own p: P, i: i32): P {
  let version = pseudo(s, i + 5, "version");
  if (version <= i + 5) {
    return failed(p, i, BadDeclaration);
  }
  let encoding = pseudo(s, version, "encoding");
  let standalone = if (encoding < 0) { -1 } else { pseudo(s, encoding, "standalone") };
  let at = if (standalone < 0) { -1 } else { blanks(s, standalone) };
  if (at < 0 || !starts(s, at, "?>")) {
    return failed(p, i, BadDeclaration);
  }
  return P { ...p, at: at + 2 };
}

// Read the byte order mark and the XML declaration.
function prolog(s: string, own p: P): P {
  let i = if (byte(s, 0) == 0xEF && byte(s, 1) == 0xBB && byte(s, 2) == 0xBF) { 3 } else { 0 };
  if (starts(s, i, "<?xml") && NOT_SPACE[byte(s, i + 5).max(0)] == 0u8) {
    return xml_declaration(s, p, i);
  }
  return P { ...p, at: i };
}

// Read the comments, the processing instructions and the white space at
// `at`, outside the element of the document. `doctype` allows one document
// type declaration. `at` is then the first byte that is none of these.
function misc(s: string, own p: P, doctype: boolean): P {
  let allowed = doctype;
  while (p.fault.is_none()) {
    let at = blanks(s, p.at);
    if (starts(s, at, "<?")) {
      p = read_instruction(s, p, at);
    } else if (starts(s, at, "<!--")) {
      p = read_comment(s, p, at);
    } else if (allowed && starts(s, at, "<!DOCTYPE")) {
      p = read_doctype(s, p, at);
      allowed = false;
    } else {
      return P { ...p, at: at };
    }
  }
  return p;
}

// The error of a document whose element does not start at `at`.
function no_element(s: string, at: i32): Fault {
  if (at >= s.len()) {
    return NoRoot;
  }
  return if (s[at] == 60u8) { BadMarkup } else { Outside };
}

// Read the document.
function document(s: string, own p: P): P {
  p = misc(s, prolog(s, p), true);
  if (p.fault.is_some()) {
    return p;
  }
  let at = p.at;
  if (byte(s, at) != 60 || byte(s, at + 1) == 33) {
    return failed(p, at, no_element(s, at));
  }
  p = open_tag(s, P { ...p, top: p.nodes.len() }, at + 1);
  while (p.fault.is_none() && p.stack.len() > 0) {
    p = step(s, p);
  }
  p = misc(s, p, false);
  if (p.fault.is_some()) {
    return p;
  }
  let end = p.at;
  if (end < s.len()) {
    return failed(p, end, Outside);
  }
  return P { ...p, nodes: p.nodes.with(1, pair(0, p.nodes.len())) };
}
```

### Options and documents

The scans do not stop at U+FFFE and U+FFFF. Thus `parse` looks for these two characters before it reads the document.

```fern
<<api>>=
// The deepest nest of elements that `parse` reads.
pub const DEPTH: i32 = 4096;

// How `parse_with` reads a document. `depth` is the deepest nest of
// elements. `namespaces` is false for a document that does not follow
// Namespaces in XML: a colon is then a character of a name as each other.
// `html_entities` is true to give the named character references of HTML
// their characters, for example `&nbsp;`.
pub struct Options { depth: i32, namespaces: boolean, html_entities: boolean }

// The options of `parse`.
pub function options(): Options {
  return Options { depth: DEPTH, namespaces: true, html_entities: false };
}

// A parsed document. A node of the document is a number, and the methods
// of the document read a node.
pub struct Document { text: string, nodes: u64[], attrs: u64[], uris: string[], known: Known, element: i32, spaces: boolean }

// The kinds of the nodes. `Top` is the node of the whole document: its
// children are the element of the document, and the comments, the
// processing instructions and the document type declaration outside it.
pub enum Kind {
  Top,
  Element,
  Text,
  CData,
  Comment,
  Instruction,
  Doctype,
}

// An attribute of an element. `namespace` is "" for an attribute with no
// namespace.
pub struct Attribute { name: string, namespace: string, local: string, value: string }

// The state of a parse before its first byte.
function start(s: string, o: Options): P {
  let budget = 16i64 * (s.len() as i64) + 65536i64;
  return P {
    nodes: [pair(DOCUMENT, 0), pair(0, 0)],
    attrs: [],
    stack: [],
    scope: [],
    binds: [],
    uris: ["", XML_NAMESPACE, XMLNS_NAMESPACE],
    names: [],
    values: [],
    forms: [],
    html: o.html_entities,
    top: 0,
    at: 0,
    fault: None,
    mark: 0,
    work: 0i64,
    budget: budget,
    grown: 0i64,
    hints: NO_HINTS,
    base: 0,
    depth: o.depth.max(1),
    spaces: o.namespaces,
    partial: false,
    noted: 0,
  };
}

// The document of the XML text `text`.
pub function parse(text: string): Result[Document, XmlError] {
  return parse_with(text, options());
}

// The document of the XML text `text`, with the options `o`.
pub function parse_with(text: string, o: Options): Result[Document, XmlError] {
  let p = document(text, start(text, o));
  if let Some(fault) = p.fault {
    return Err(problem(text, p.at, fault));
  }
  let bad = stray(text);
  if (bad >= 0) {
    return Err(problem(text, bad, BadCharacter));
  }
  let known = Known { names: p.names, values: p.values, forms: p.forms, html: p.html };
  return Ok(Document { text: text, nodes: p.nodes, attrs: p.attrs, uris: p.uris, known: known, element: p.top, spaces: p.spaces });
}
```

### Nodes

Each method accepts each number as a node. A number that is not a node of the document reads as a text node with no text. A method never reads outside a tape.

```fern
<<nodes>>=
// The word `k` of the node `n`, or 0 outside the tape.
function (d: Document) word(n: i32, k: i32): u64 {
  if (n < 0 || k >= d.nodes.len() - n) {
    return 0u64;
  }
  return d.nodes[n + k];
}

// The kind and the flags of the node `n`, with the number of its
// attributes above them. A number that is not a node of the document
// reads as a text node with no text.
function (d: Document) head(n: i32): i32 {
  let w = low(d.word(n, 0));
  if (n < 0 || SIZES[w & KIND] > d.nodes.len() - n) {
    return TEXT;
  }
  return w;
}

// The start of the name or of the text of the node `n`.
function (d: Document) from(n: i32): i32 {
  return high(d.word(n, 0));
}

// The end of the name or of the text of the node `n`.
function (d: Document) to(n: i32): i32 {
  return low(d.word(n, 1));
}

// The node after the last node below the node `n`, which is an element
// or the node of the whole document.
function (d: Document) after(n: i32): i32 {
  return high(d.word(n, 1)).min(d.nodes.len());
}

// The word `k` of the attribute at `a`, or 0 outside the tape.
function (d: Document) part(a: i32, k: i32): u64 {
  if (a < 0 || k >= d.attrs.len() - a) {
    return 0u64;
  }
  return d.attrs[a + k];
}

// The bytes `d.text[from:to]` as they are, or "" for offsets outside the
// text.
function (d: Document) raw(from: i32, to: i32): string {
  return span(d.known, d.text, from, to, 0, RAW);
}

// Is `word` the bytes `d.text[from:to]`?
function (d: Document) spells(from: i32, to: i32, word: string): boolean {
  return from >= 0 && to >= from && to <= d.text.len() && reads(d.text, from, to, word);
}

// The start of the part after the colon of the name `d.text[from:to]`, or
// `from` for a name with no colon. Without namespaces, a name has no such
// part.
function (d: Document) local_from(from: i32, to: i32): i32 {
  if (!d.spaces || from < 0 || to < from || to > d.text.len()) {
    return from;
  }
  return from + 1 + __memchr_bytes(d.text.as_bytes()[from:to], 58, 0);
}

// The namespace with the identifier `id`.
function (d: Document) uri(id: i32): string {
  if (id <= 0 || id >= d.uris.len()) {
    return "";
  }
  return d.uris[id];
}

// The node of the whole document.
pub function (d: Document) top(): i32 {
  return 0;
}

// The element of the document.
pub function (d: Document) root(): i32 {
  return d.element;
}

pub function (d: Document) kind(n: i32): Kind {
  let k = d.head(n) & KIND;
  if (k == ELEMENT) {
    return Element;
  }
  if (k == TEXT) {
    return Text;
  }
  if (k == CDATA) {
    return CData;
  }
  if (k == COMMENT) {
    return Comment;
  }
  if (k == INSTRUCTION) {
    return Instruction;
  }
  return if (k == DOCTYPE) { Doctype } else { Top };
}

// Does the node `n` have a name: is it an element, a processing
// instruction, or a document type declaration?
function (d: Document) has_name(n: i32): boolean {
  let k = d.head(n) & KIND;
  return k == ELEMENT || k == INSTRUCTION || k == DOCTYPE;
}

// Is the node `n` an element?
pub function (d: Document) is_element(n: i32): boolean {
  return (d.head(n) & KIND) == ELEMENT;
}

// The name of an element with its prefix, the target of a processing
// instruction, or the name of a document type declaration. "" for a
// different node.
pub function (d: Document) name(n: i32): string {
  if (!d.has_name(n)) {
    return "";
  }
  return d.raw(d.from(n), d.to(n));
}

// The name of an element without its prefix. For a different node, the
// result is that of `name`.
pub function (d: Document) local(n: i32): string {
  if (!d.is_element(n)) {
    return d.name(n);
  }
  return d.raw(d.local_from(d.from(n), d.to(n)), d.to(n));
}

// The prefix of the name of an element, or "".
pub function (d: Document) prefix(n: i32): string {
  let local = d.local_from(d.from(n), d.to(n));
  if (!d.is_element(n) || local <= d.from(n)) {
    return "";
  }
  return d.raw(d.from(n), local - 1);
}

// The namespace of an element, or "" for an element with no namespace.
pub function (d: Document) namespace(n: i32): string {
  if (!d.is_element(n)) {
    return "";
  }
  return d.uri(high(d.word(n, 2)));
}

// Is the node `n` an element with the name `name`? The name has the
// prefix of the element.
pub function (d: Document) named(n: i32, name: string): boolean {
  return d.is_element(n) && d.spells(d.from(n), d.to(n), name);
}

// Is the node `n` an element with the local name `local` in the namespace
// `namespace`?
pub function (d: Document) named_in(n: i32, namespace: string, local: string): boolean {
  return d.is_element(n) && d.spells(d.local_from(d.from(n), d.to(n)), d.to(n), local) && d.uri(high(d.word(n, 2))) == namespace;
}

// Does the element `n` have the local name `local`, in each namespace?
pub function (d: Document) has_local(n: i32, local: string): boolean {
  return d.is_element(n) && d.spells(d.local_from(d.from(n), d.to(n)), d.to(n), local);
}

// The first child of the node `n`.
pub function (d: Document) first(n: i32): Option[i32] {
  let k = d.head(n) & KIND;
  let child = n + SIZES[k];
  if (k != ELEMENT && k != DOCUMENT || child >= d.after(n)) {
    return None;
  }
  return Some(child);
}

// The node after the node `n` and the nodes below it.
function (d: Document) past(n: i32): i32 {
  let k = d.head(n) & KIND;
  if (k == ELEMENT) {
    return d.after(n).max(n + SIZES[k]);
  }
  return n + SIZES[k];
}

// The node after the child `child` of the node `parent`.
pub function (d: Document) next(parent: i32, child: i32): Option[i32] {
  let end = d.after(parent);
  if (child <= parent || child >= end) {
    return None;
  }
  let after = d.past(child);
  return if (after < end) { Some(after) } else { None };
}

// The children of the node `n`.
pub function (d: Document) children(n: i32): i32[] {
  let out: i32[] = [];
  let at = d.first(n);
  while (true) {
    let Some(child) = at else {
      return out;
    };
    out = out.append(child);
    at = d.next(n, child);
  }
}

// The children of the node `n` that are elements.
pub function (d: Document) elements(n: i32): i32[] {
  let out: i32[] = [];
  let at = d.first(n);
  while (true) {
    let Some(child) = at else {
      return out;
    };
    if (d.is_element(child)) {
      out = out.append(child);
    }
    at = d.next(n, child);
  }
}

// The first child of the node `n` that is an element with the name
// `name`.
pub function (d: Document) child(n: i32, name: string): Option[i32] {
  let at = d.first(n);
  while (true) {
    let Some(child) = at else {
      return None;
    };
    if (d.named(child, name)) {
      return Some(child);
    }
    at = d.next(n, child);
  }
}

// The first child of the node `n` that is an element with the local name
// `local` in the namespace `namespace`.
pub function (d: Document) child_in(n: i32, namespace: string, local: string): Option[i32] {
  let at = d.first(n);
  while (true) {
    let Some(child) = at else {
      return None;
    };
    if (d.named_in(child, namespace, local)) {
      return Some(child);
    }
    at = d.next(n, child);
  }
}

// The number of the attributes of the node `n`.
pub function (d: Document) attribute_count(n: i32): i32 {
  let w = d.head(n);
  if ((w & KIND) != ELEMENT) {
    return 0;
  }
  return w >> 8;
}

// The value of the attribute at `a`.
function (d: Document) value_at(a: i32): string {
  return span(d.known, d.text, low(d.part(a, 1)), high(d.part(a, 1)), low(d.part(a, 2)), VALUE);
}

// The value of the attribute `name` of the element `n`. The name has the
// prefix of the attribute.
pub function (d: Document) attribute(n: i32, name: string): Option[string] {
  let first = low(d.word(n, 2));
  for i in 0..d.attribute_count(n) {
    let a = first + i * ATTRIBUTE;
    if (d.spells(low(d.part(a, 0)), high(d.part(a, 0)), name)) {
      return Some(d.value_at(a));
    }
  }
  return None;
}

// The value of the attribute of the element `n` with the local name
// `local` in the namespace `namespace`. The namespace of an attribute
// with no prefix is "".
pub function (d: Document) attribute_in(n: i32, namespace: string, local: string): Option[string] {
  let first = low(d.word(n, 2));
  for i in 0..d.attribute_count(n) {
    let a = first + i * ATTRIBUTE;
    if (d.spells(high(d.part(a, 2)), high(d.part(a, 0)), local) && d.uri(low(d.part(a, 2)) >> 8) == namespace) {
      return Some(d.value_at(a));
    }
  }
  return None;
}

// The attributes of the element `n` in the order of the document. A
// namespace declaration is an attribute in the namespace
// `XMLNS_NAMESPACE`.
pub function (d: Document) attributes(n: i32): Attribute[] {
  let out: Attribute[] = [];
  let first = low(d.word(n, 2));
  for i in 0..d.attribute_count(n) {
    let a = first + i * ATTRIBUTE;
    let end = high(d.part(a, 0));
    out = out.append(Attribute { name: d.raw(low(d.part(a, 0)), end), namespace: d.uri(low(d.part(a, 2)) >> 8), local: d.raw(high(d.part(a, 2)), end), value: d.value_at(a) });
  }
  return out;
}

// The text of a text node, of a CDATA section or of a comment, or the
// data of a processing instruction. "" for a different node.
pub function (d: Document) value(n: i32): string {
  let w = d.head(n);
  let k = w & KIND;
  if (k == TEXT) {
    return span(d.known, d.text, d.from(n), d.to(n), w, CONTENT);
  }
  if (k == CDATA || k == COMMENT) {
    return span(d.known, d.text, d.from(n), d.to(n), w, RAW);
  }
  if (k == INSTRUCTION) {
    return span(d.known, d.text, high(d.word(n, 1)), low(d.word(n, 2)), w, RAW);
  }
  return "";
}

// The text of the node `n`: for an element, the text nodes and the CDATA
// sections below it in the order of the document.
pub function (d: Document) text(n: i32): string {
  let k = d.head(n) & KIND;
  if (k != ELEMENT && k != DOCUMENT) {
    return if (k == TEXT || k == CDATA) { d.value(n) } else { "" };
  }
  let h = buf_new(64);
  let at = n + SIZES[k];
  let end = d.after(n);
  while (at < end) {
    let kind = d.head(at) & KIND;
    if (kind == TEXT || kind == CDATA) {
      buf_push(h, d.value(at));
    }
    at += SIZES[kind];
  }
  let out = buf_take(h);
  buf_free(h);
  return out;
}

// Is the node `n` a text node that has only white space?
pub function (d: Document) is_blank(n: i32): boolean {
  let w = d.head(n);
  return (w & KIND) == TEXT && (w & BLANK) != 0;
}

// The offset in the text of the document of the name of the node `n`, or
// of its text when it has no name.
pub function (d: Document) offset(n: i32): i32 {
  return d.from(n);
}

// The document type declaration of the document.
pub function (d: Document) doctype(): Option[i32] {
  let at = d.first(0);
  while (true) {
    let Some(child) = at else {
      return None;
    };
    if ((d.head(child) & KIND) == DOCTYPE) {
      return Some(child);
    }
    at = d.next(0, child);
  }
}

// The public identifier of the document type declaration `n`.
pub function (d: Document) public_id(n: i32): Option[string] {
  let w = d.word(n, 2);
  if ((d.head(n) & KIND) != DOCTYPE || low(w) < 0) {
    return None;
  }
  return Some(d.raw(low(w), high(w)));
}

// The system identifier of the document type declaration `n`.
pub function (d: Document) system_id(n: i32): Option[string] {
  let w = d.word(n, 3);
  if ((d.head(n) & KIND) != DOCTYPE || low(w) < 0) {
    return None;
  }
  return Some(d.raw(low(w), high(w)));
}
```

### Encodings

`parse_bytes` finds the encoding as the appendix F of the XML specification describes: a byte order mark, then the first bytes of `<?` in UTF-16, then the name in the XML declaration.

```fern
<<encodings>>=
// Do the bytes of `b` from `at` start with the bytes `word`?
function leads(b: [u8], at: i32, word: [u8]): boolean {
  if (at + word.len() > b.len()) {
    return false;
  }
  for i in 0..word.len() {
    if (b[at + i] != word[i]) {
      return false;
    }
  }
  return true;
}

// The name of the encoding that the XML declaration of `head` gives, as
// `encoding.label` gives it. "" for no declaration or no encoding in it,
// and "?" for a name that is not known.
function declared_encoding(head: string): string {
  let i = if (byte(head, 0) == 0xEF) { 3 } else { 0 };
  if (!starts(head, i, "<?xml")) {
    return "";
  }
  let version = pseudo(head, i + 5, "version");
  let at = blanks(head, version.max(0));
  if (version < 0 || !starts(head, at, "encoding")) {
    return "";
  }
  let q = quote_at(head, at + 8);
  let end = if (q < 0) { -1 } else { __memchr(head, head[q] as i32, q + 1) };
  if (end < 0) {
    return "";
  }
  let name = encoding.label(slice_unchecked(head, q + 1, end).to_owned());
  return if (name == "") { "?" } else { name };
}

function is_utf16(name: string): boolean {
  return name == "UTF-16LE" || name == "UTF-16BE";
}

// The name of the encoding of the bytes of a document that are not
// UTF-16, from the XML declaration. "" for a name that is not known, and
// "?" for a name that the bytes cannot have.
function narrow_encoding(b: [u8]): string {
  let name = declared_encoding(utf8.from_bytes_lossy(b[0:b.len().min(1024)]));
  if (name == "?") {
    return "";
  }
  if (is_utf16(name) || leads(b, 0, [0xEFu8, 0xBBu8, 0xBFu8]) && name != "" && name != "UTF-8") {
    return "?";
  }
  return if (name == "") { "UTF-8" } else { name };
}

// The name of the encoding of the bytes of a document: from a byte order
// mark, from the first bytes of UTF-16, or from the XML declaration.
function encoding_of(b: [u8]): string {
  if (leads(b, 0, [0xFEu8, 0xFFu8]) || leads(b, 0, [0u8, 0x3Cu8, 0u8, 0x3Fu8])) {
    return "UTF-16BE";
  }
  if (leads(b, 0, [0xFFu8, 0xFEu8]) || leads(b, 0, [0x3Cu8, 0u8, 0x3Fu8, 0u8])) {
    return "UTF-16LE";
  }
  return narrow_encoding(b);
}

// The document of the text `text`, which a decoder made from the bytes of
// a document in the encoding `name`.
function parse_decoded(text: string, name: string, o: Options): Result[Document, XmlError] {
  let given = declared_encoding(text);
  if (is_utf16(name) && given != "" && !is_utf16(given)) {
    return Err(problem(text, 0, OtherEncoding));
  }
  return parse_with(text, o);
}

// The document of the bytes of an XML file.
pub function parse_bytes(bytes: [u8]): Result[Document, XmlError] {
  return parse_bytes_with(bytes, options());
}

// The document of the bytes of an XML file, with the options `o`.
pub function parse_bytes_with(bytes: [u8], o: Options): Result[Document, XmlError] {
  let name = encoding_of(bytes);
  if (name == "" || name == "?") {
    return Err(problem("", 0, if (name == "") { NoEncoding } else { OtherEncoding }));
  }
  if (name != "UTF-8") {
    return parse_decoded(encoding.decoder(name).decode_view(bytes), name, o);
  }
  match (utf8.from_bytes(bytes)) {
    Ok(text) => {
      return parse_with(text, o);
    },
    Err(e) => {
      return Err(problem(utf8.from_bytes_lossy(bytes[0:e.offset]), e.offset, BadBytes));
    }
  }
}
```

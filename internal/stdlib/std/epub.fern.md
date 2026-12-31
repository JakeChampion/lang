# EPUB books

This module reads an EPUB book: the files of its container, its package document and its table of contents. It reads EPUB 2 and EPUB 3.

## Model

An EPUB book is a ZIP archive. The file `META-INF/container.xml` names the package document. The package document has the metadata of the book, a manifest and a spine. The manifest names each file of the book. The spine gives the reading order of the content documents.

`open(bytes)` reads the archive, the container file, the package document and the table of contents. It gives a `Book`. It reads no content document.

An `Item` is one entry of the manifest. `Item.path` is the name of its file in the archive. `Book.spine` has the items of the reading order, as indexes in `Book.items`. `Book.toc` has the table of contents as a list of `Point` values in the order of the book. `Point.depth` is 0 for a top entry. `Book.cover` is the item of the cover image, or -1.

A document of the spine with a fixed layout is one page: the document gives each part its place. A comic and a book for children frequently have such pages. `Ref.fixed` tells it. `rendition:layout` of the package gives it for each document, and the properties of an entry of the spine change it for one document. An EPUB 2 book gives it with the file `META-INF/com.apple.ibooks.display-options.xml`, or with a `meta` element with the name `fixed-layout`.

The table of contents comes from the navigation document of EPUB 3. A book with no navigation document gives the table of its NCX file.

`Book.read(index)` gives the bytes of an item, and `Book.document(index)` gives a content document as an `xml.Document`. `Book.read_path(path)` reads a file that the manifest does not name. `Book.find(path)` gives the item of a file.

`resolve(from, href)` gives the file that a reference in a document names, and the fragment of the reference. A content document names its images, its style sheets and its links with such references.

## Contracts

- A book from another program is not trusted. No book makes the module read outside an array, call itself without a limit, or loop without an end.
- The module opens no file and connects to no network. A reference to a different host gives the path "".
- A reference never names a file outside the book. A path with too many `..` parts gives the path "".
- `Options.limit` is the most bytes that one file of the book can have after decompression. `LIMIT` is 256 MiB. A larger file is an error, and the module allocates no memory for it.
- `open` is an error for bytes that are not a ZIP archive, and for a book with no package document. It is also an error for a container file, a package document or an encryption file that is not well-formed XML.
- A table of contents that is absent or not correct is not an error: `Book.toc` is then empty. An entry of the table with no link has the path "".
- An entry of the spine that names no item of the manifest is not in `Book.spine`.
- The module compares the names of the elements of the package document without their namespace. Thus it reads a package document with a wrong namespace.
- An item of the manifest whose file is on a different host has the path "", and `read` is an error for it.
- The module reads a font with the font obfuscation of the EPUB specification, and a font with the obfuscation of Adobe. It also reads the font when the book compressed it before the obfuscation.
- The module does not decrypt a file with a different encryption. `read` is an error for such a file, and `Book.locked(path)` is true for it.
- The module does not check the `mimetype` file, and it does not validate the book against the EPUB specification.
- `Book.document` reads a content document with namespaces and with the named character references of HTML.

## Executable example

```fern test name=std-epub-example
import "std/epub";
import "std/result";
import "std/zip";

function main(): i32 {
  let container = "<container xmlns=\"urn:oasis:names:tc:opendocument:xmlns:container\" version=\"1.0\"><rootfiles>"
    + "<rootfile full-path=\"OPS/book.opf\" media-type=\"application/oebps-package+xml\"/></rootfiles></container>";
  let package = "<package xmlns=\"http://www.idpf.org/2007/opf\" version=\"3.0\" unique-identifier=\"id\">"
    + "<metadata xmlns:dc=\"http://purl.org/dc/elements/1.1/\"><dc:identifier id=\"id\">urn:isbn:1</dc:identifier>"
    + "<dc:title>A small book</dc:title><dc:language>en</dc:language></metadata>"
    + "<manifest><item id=\"nav\" href=\"nav.xhtml\" media-type=\"application/xhtml+xml\" properties=\"nav\"/>"
    + "<item id=\"c1\" href=\"text/one.xhtml\" media-type=\"application/xhtml+xml\"/></manifest>"
    + "<spine><itemref idref=\"c1\"/></spine></package>";
  let nav = "<html xmlns=\"http://www.w3.org/1999/xhtml\" xmlns:epub=\"http://www.idpf.org/2007/ops\"><body>"
    + "<nav epub:type=\"toc\"><ol><li><a href=\"text/one.xhtml#start\">Chapter one</a></li></ol></nav></body></html>";
  let one = "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body><p id=\"start\">Text&nbsp;here.</p></body></html>";
  let Ok(bytes) = zip.write([
    zip.File { name: "mimetype", data: "application/epub+zip".bytes() },
    zip.File { name: "META-INF/container.xml", data: container.bytes() },
    zip.File { name: "OPS/book.opf", data: package.bytes() },
    zip.File { name: "OPS/nav.xhtml", data: nav.bytes() },
    zip.File { name: "OPS/text/one.xhtml", data: one.bytes() },
  ]) else {
    return 1;
  };
  let Ok(book) = epub.open(bytes) else {
    return 2;
  };
  if (book.metadata.title != "A small book" || book.spine.len() != 1 || book.toc.len() != 1) {
    return 3;
  }
  let point = book.toc[0];
  if (point.title != "Chapter one" || point.path != "OPS/text/one.xhtml" || point.fragment != "start" || point.item != book.spine[0].item) {
    return 4;
  }
  let Ok(d) = book.document(point.item) else {
    return 5;
  };
  return if (d.text(d.root()) == "Text\u{00A0}here.") { 0 } else { 6 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads EPUB books.
import "core/cmp";
import "core/error";
import "std/crypto";
import "std/deflate";
import "std/option";
import "std/ordmap";
import "std/result";
import "std/string";
import "std/url";
import "std/xml";
import "std/zip";

<<errors>>

<<text>>

<<references>>

<<book>>

<<files>>

<<elements>>

<<package>>

<<table of contents>>

<<encryption>>

<<open>>

<<read>>
```

### Errors

An error names the file of the book that has the problem, or "" for the archive.

```fern
<<errors>>=
// Why a book does not open, or why a file does not read. `path` is the
// name of the file in the archive, or "".
pub struct EpubError { path: string, reason: string }

impl error.Error for EpubError {}

impl cmp.Display for EpubError {}

pub function (e: EpubError) message(): string {
  "epub: " + e.reason + (if e.path == "" { "" } else { " in " + e.path })
}

pub function (e: EpubError) to_string(): string {
  e.message()
}
```

### Text

A value of the metadata and a title of the table of contents can have line ends and runs of spaces. `squeezed` gives the text as a reader shows it.

```fern
<<text>>=
function is_space(b: u8): bool {
  b == 32u8 || b == 9u8 || b == 10u8 || b == 13u8
}

// `s` with each run of white space as one space, and with no white space
// at its ends.
function squeezed(s: string): string {
  let h = buf_new(s.len());
  let from = -1;
  let wrote = false;
  for i in 0..s.len() + 1 {
    let space = i == s.len() || is_space(s[i]);
    if !space && from < 0 {
      from = i;
    }
    if space && from >= 0 {
      if wrote {
        buf_push(h, " ");
      }
      buf_push(h, slice_unchecked(s, from, i));
      wrote = true;
      from = -1;
    }
  }
  let out = buf_take(h);
  buf_free(h);
  out
}

// Does the list of words `list` have the word `word`? White space is
// between the words.
function has_word(list: string, word: string): bool {
  let from = 0;
  for i in 0..list.len() + 1 {
    if i == list.len() || is_space(list[i]) {
      if i - from == word.len() && slice_unchecked(list, from, i) == word {
        return true;
      }
      from = i + 1;
    }
  }
  false
}
```

### References

A reference is a relative URL. Its path is relative to the directory of the document that has the reference. Each part of the path can have percent escapes. The parts `.` and `..` are read before the escapes, as the URL rules tell.

```fern
<<references>>=
// The position of the first byte `b` of `s`, or the length of `s`.
function first_of(s: string, b: u8): i32 {
  for i in 0..s.len() {
    if s[i] == b {
      return i;
    }
  }
  s.len()
}

// Does `href` name a different host: does it start with a scheme or with
// two slashes?
function is_remote(href: string): bool {
  if href.starts_with("//") {
    return true;
  }
  for i in 0..href.len() {
    let b = href[i];
    if b == 58u8 {
      return i > 0;
    }
    let letter = b >= 65u8 && b <= 90u8 || b >= 97u8 && b <= 122u8;
    let inner = b >= 48u8 && b <= 57u8 || b == 43u8 || b == 45u8 || b == 46u8;
    if !letter && !(inner && i > 0) {
      return false;
    }
  }
  false
}

// The parts of the directory of the file `from`.
function directory_parts(from: string): string[] {
  let parts = from.split("/");
  parts.take(parts.len() - 1)
}

// The path of the parts `parts` after the parts of the reference `path`,
// or "" for a path that leaves the book.
function joined(own parts: string[], path: string): string {
  for part in path.split("/") {
    if part == ".." {
      if parts.len() == 0 {
        return "";
      }
      parts = parts.take(parts.len() - 1);
    } else if part != "." && part != "" {
      parts = parts.append(url.decode(part));
    }
  }
  parts.join("/")
}

// The file that the reference `href` names, and the fragment of the
// reference. `from` is the name in the archive of the document that has
// the reference. The path is "" for a reference to a different host and
// for a path that leaves the book.
pub function resolve(from: string, href: string): (string, string) {
  let hash = first_of(href, 35u8);
  let fragment = if hash < href.len() { url.decode(slice_unchecked(href, hash + 1, href.len())) } else { "" };
  let whole = slice_unchecked(href, 0, hash);
  let path = slice_unchecked(whole, 0, first_of(whole, 63u8));
  if is_remote(path) {
    return ("", fragment);
  }
  if path == "" {
    return (from, fragment);
  }
  let base: string[] = if path.starts_with("/") { [] } else { directory_parts(from) };
  (joined(base, path), fragment)
}
```

### The book

```fern
<<book>>=
// The most bytes of one file of a book after decompression.
pub const LIMIT: i32 = 268435456;

// How `open_with` reads a book. `limit` is the most bytes of one file
// after decompression.
pub struct Options { limit: i32 }

// The options of `open`.
pub function options(): Options {
  Options { limit: LIMIT }
}

// One entry of the manifest. `path` is the name of its file in the
// archive, or "" for a file on a different host. `properties` is a list of
// words, for example `nav` and `cover-image`. `fallback` is the `id` of
// the item to use when a reader cannot show this one, or "".
pub struct Item { id: string, href: string, path: string, media_type: string, properties: string, fallback: string }

// One entry of the spine. `item` is an index in `Book.items`. `linear` is
// false for a document that is not a part of the reading order, for
// example a note. `fixed` is true for a document that is one page with a
// fixed layout.
pub struct Ref { item: i32, linear: bool, fixed: bool }

// One entry of the table of contents. `path` and `fragment` name the
// place in the book, and `item` is the index of the file in `Book.items`,
// or -1. An entry with no link has the path "". `depth` is 0 for a top
// entry.
pub struct Point { title: string, path: string, fragment: string, item: i32, depth: i32 }

// The metadata of the package document. `identifier` is the unique
// identifier of the book, and `identifiers` has each identifier.
// `modified` is the last change of an EPUB 3 book. A value that the book
// does not give is "".
pub struct Metadata {
  title: string,
  creators: string[],
  language: string,
  identifier: string,
  identifiers: string[],
  publisher: string,
  description: string,
  date: string,
  modified: string,
}

// How a file of the book is encrypted. `method` and `size` are the
// compression of the file before the encryption: `method` is 8 for DEFLATE, and `size` is the size after
// decompression, or -1.
struct Lock { kind: Cipher, method: i32, size: i32 }

// The archive of a book. `names` has the index of the entry of each name.
struct Source { bytes: u8[], archive: zip.Archive, names: ordmap.OrdMap[string, i32], limit: i32 }

// An open book. `package` is the name of the package document in the
// archive, and `version` is the EPUB version that it gives. `direction` is
// `ltr`, `rtl` or "". `cover` is the index of the cover image in `items`,
// or -1.
pub struct Book {
  source: Source,
  package: string,
  version: string,
  metadata: Metadata,
  direction: string,
  items: Item[],
  spine: Ref[],
  toc: Point[],
  cover: i32,
  paths: ordmap.OrdMap[string, i32],
  locks: ordmap.OrdMap[string, Lock],
}
```

### Files

```fern
<<files>>=
function failed(path: string, reason: string): EpubError {
  EpubError { path: path, reason: reason }
}

// The bytes of the file `path` of the archive, as the archive has them
// after decompression.
function (s: Source) file(path: string): Result[u8[], EpubError] {
  let Some(index) = s.names.get(path) else {
    return Err(failed(path, "the book does not have the file"));
  };
  let entry = s.archive.entries[index];
  if entry.size > s.limit {
    return Err(failed(path, "the file is larger than the limit"));
  }
  match zip.read(s.bytes, entry) {
    Ok(data) => Ok(data),
    Err(e) => Err(failed(path, e.reason)),
  }
}

// The deepest nest of elements in the files that `open` reads. The
// functions that read a table of contents call themselves for each level.
const DEPTH: i32 = 64;

// The XML document of the file `path` of the archive.
function (s: Source) parsed(path: string, depth: i32): Result[xml.Document, EpubError] {
  let data = s.file(path)?;
  match xml.parse_bytes_with(data, xml.Options { depth: depth, namespaces: true, html_entities: true }) {
    Ok(d) => Ok(d),
    Err(e) => Err(failed(path, e.reason + " at line " + e.line.to_string() + ", column " + e.column.to_string())),
  }
}
```

### Elements

```fern
<<elements>>=
// The child elements of `n` with the local name `local`.
function kids(d: xml.Document, n: i32, local: string): i32[] {
  let out: i32[] = [];
  for c in d.elements(n) {
    if d.local(c) == local {
      out = out.append(c);
    }
  }
  out
}

// The first child element of `n` with the local name `local`.
function kid(d: xml.Document, n: i32, local: string): Option[i32] {
  for c in d.elements(n) {
    if d.local(c) == local {
      return Some(c);
    }
  }
  None
}

// The value of the attribute `name` of `n`, or "".
function attr(d: xml.Document, n: i32, name: string): string {
  match d.attribute(n, name) {
    Some(value) => value,
    None => "",
  }
}

// The text of the first child element of `n` with the local name `local`,
// or "".
function kid_text(d: xml.Document, n: i32, local: string): string {
  match kid(d, n, local) {
    Some(c) => squeezed(d.text(c)),
    None => "",
  }
}
```

### The package document

The container file names the package document. A book with no container file is not correct, but some books have none. The module then reads the first file of the archive whose name ends with `.opf`.

```fern
<<package>>=
const CONTAINER: string = "META-INF/container.xml";

const PACKAGE_TYPE: string = "application/oebps-package+xml";

// The first `rootfile` element below the node `n` that names a package
// document, or the first one with a path.
function rootfile(d: xml.Document, n: i32): string {
  let first = "";
  for list in kids(d, n, "rootfiles") {
    for file in kids(d, list, "rootfile") {
      let path = attr(d, file, "full-path");
      if path != "" && attr(d, file, "media-type") == PACKAGE_TYPE {
        return path;
      }
      first = if first == "" { path } else { first };
    }
  }
  first
}

// The name in the archive of the package document.
function (s: Source) package_path(): Result[string, EpubError] {
  if s.names.contains(CONTAINER) {
    let d = s.parsed(CONTAINER, DEPTH)?;
    let (path, _) = resolve("", rootfile(d, d.root()));
    if path != "" {
      return Ok(path);
    }
    return Err(failed(CONTAINER, "the container file names no package document"));
  }
  for e in s.archive.entries {
    if e.name.ends_with(".opf") {
      return Ok(e.name);
    }
  }
  Err(failed("", "the book has no package document"))
}

// The identifier of the `metadata` element `m` whose `id` is `unique`, or
// the first identifier.
function unique_identifier(d: xml.Document, m: i32, unique: string): string {
  let first = "";
  for n in kids(d, m, "identifier") {
    let text = squeezed(d.text(n));
    if unique != "" && attr(d, n, "id") == unique {
      return text;
    }
    first = if first == "" { text } else { first };
  }
  first
}

// The text of the `meta` element of `m` with the property `property`.
function meta_property(d: xml.Document, m: i32, property: string): string {
  for n in kids(d, m, "meta") {
    if attr(d, n, "property") == property {
      return squeezed(d.text(n));
    }
  }
  ""
}

// The metadata of the `metadata` element `m`.
function metadata_of(d: xml.Document, m: i32, unique: string): Metadata {
  let creators: string[] = [];
  for n in kids(d, m, "creator") {
    creators = creators.append(squeezed(d.text(n)));
  }
  let identifiers: string[] = [];
  for n in kids(d, m, "identifier") {
    identifiers = identifiers.append(squeezed(d.text(n)));
  }
  Metadata {
    title: kid_text(d, m, "title"),
    creators: creators,
    language: kid_text(d, m, "language"),
    identifier: unique_identifier(d, m, unique),
    identifiers: identifiers,
    publisher: kid_text(d, m, "publisher"),
    description: kid_text(d, m, "description"),
    date: kid_text(d, m, "date"),
    modified: meta_property(d, m, "dcterms:modified"),
  }
}

function no_metadata(): Metadata {
  Metadata { title: "", creators: [], language: "", identifier: "", identifiers: [], publisher: "", description: "", date: "", modified: "" }
}

// The items of the `manifest` element `m` of the package document
// `package`.
function items_of(d: xml.Document, m: i32, package: string): Item[] {
  let out: Item[] = [];
  for n in kids(d, m, "item") {
    let href = attr(d, n, "href");
    let (path, _) = resolve(package, href);
    out = out.append(Item {
      id: attr(d, n, "id"),
      href: href,
      path: path,
      media_type: attr(d, n, "media-type"),
      properties: attr(d, n, "properties"),
      fallback: attr(d, n, "fallback"),
    });
  }
  out
}

// The index of each item by its `id`. The first item with an `id` has it.
function by_id(items: Item[]): ordmap.OrdMap[string, i32] {
  let out: ordmap.OrdMap[string, i32] = ordmap.new();
  for i in 0..items.len() {
    if !out.contains(items[i].id) {
      out = out.insert(items[i].id, i);
    }
  }
  out
}

// The index of each item by the name of its file.
function by_path(items: Item[]): ordmap.OrdMap[string, i32] {
  let out: ordmap.OrdMap[string, i32] = ordmap.new();
  for i in 0..items.len() {
    if items[i].path != "" && !out.contains(items[i].path) {
      out = out.insert(items[i].path, i);
    }
  }
  out
}

// The file in which a book for Apple Books tells that its pages have a
// fixed layout.
const DISPLAY_OPTIONS: string = "META-INF/com.apple.ibooks.display-options.xml";

// Does an `option` element of the file `DISPLAY_OPTIONS` ask for a fixed
// layout? A file that is not well-formed asks for nothing.
function (s: Source) displays_fixed(): bool {
  if !s.names.contains(DISPLAY_OPTIONS) {
    return false;
  }
  let Ok(d) = s.parsed(DISPLAY_OPTIONS, DEPTH) else {
    return false;
  };
  for platform in kids(d, d.root(), "platform") {
    for option in kids(d, platform, "option") {
      if attr(d, option, "name") == "fixed-layout" && squeezed(d.text(option)) == "true" {
        return true;
      }
    }
  }
  false
}

// Do the documents of the book have a fixed layout when their entries of
// the spine do not tell it? `metadata` is the `metadata` element.
function (s: Source) fixed_by_default(d: xml.Document, metadata: Option[i32]): bool {
  let Some(m) = metadata else {
    return s.displays_fixed();
  };
  let layout = meta_property(d, m, "rendition:layout");
  if layout != "" {
    return layout == "pre-paginated";
  }
  for n in kids(d, m, "meta") {
    if attr(d, n, "name") == "fixed-layout" {
      return attr(d, n, "content") == "true";
    }
  }
  s.displays_fixed()
}

// The entries of the `spine` element `s`. An entry that names no item is
// not in the result. `fixed` is the layout of an entry that tells none.
function spine_of(d: xml.Document, s: i32, ids: ordmap.OrdMap[string, i32], fixed: bool): Ref[] {
  let out: Ref[] = [];
  for n in kids(d, s, "itemref") {
    if let Some(item) = ids.get(attr(d, n, "idref")) {
      let properties = attr(d, n, "properties");
      let layout = has_word(properties, "rendition:layout-pre-paginated") || fixed && !has_word(properties, "rendition:layout-reflowable");
      out = out.append(Ref { item: item, linear: attr(d, n, "linear") != "no", fixed: layout });
    }
  }
  out
}

// The item of the cover image: the item with the property `cover-image`,
// or the item that the `meta` element with the name `cover` gives.
function cover_of(d: xml.Document, metadata: Option[i32], items: Item[], ids: ordmap.OrdMap[string, i32]): i32 {
  for i in 0..items.len() {
    if has_word(items[i].properties, "cover-image") {
      return i;
    }
  }
  let Some(m) = metadata else {
    return -1;
  };
  for n in kids(d, m, "meta") {
    if attr(d, n, "name") == "cover" {
      return ids.get_or(attr(d, n, "content"), -1);
    }
  }
  -1
}

// The direction of the pages: the `page-progression-direction` of the
// spine, or the `dir` of the package.
function direction_of(d: xml.Document, spine: Option[i32]): string {
  let pages = match spine {
    Some(s) => attr(d, s, "page-progression-direction"),
    None => "",
  };
  let found = if pages == "ltr" || pages == "rtl" { pages } else { attr(d, d.root(), "dir") };
  if found == "ltr" || found == "rtl" { found } else { "" }
}
```

### The table of contents

The navigation document of EPUB 3 is an XHTML document. Its `nav` element with the type `toc` has a list, and each entry of the list is a link with an optional list below it. The NCX file of EPUB 2 has `navPoint` elements, each with a label, a target and optional `navPoint` elements below it.

The two readers call themselves for each level. `DEPTH` limits the nest of the elements of these files, and thus the depth of the calls.

```fern
<<table of contents>>=
const OPS: string = "http://www.idpf.org/2007/ops";

// The `nav` elements below the node `n`, in the order of the document.
function navs(d: xml.Document, n: i32, own out: i32[]): i32[] {
  for c in d.elements(n) {
    if d.local(c) == "nav" {
      out = out.append(c);
    } else {
      out = navs(d, c, out);
    }
  }
  out
}

// The `nav` element of the table of contents: the first one with the type
// `toc`, or the first one.
function toc_nav(d: xml.Document): Option[i32] {
  let found = navs(d, d.root(), []);
  for n in found {
    let kind = match d.attribute_in(n, OPS, "type") {
      Some(value) => value,
      None => attr(d, n, "epub:type"),
    };
    if has_word(kind, "toc") {
      return Some(n);
    }
  }
  if found.len() > 0 { Some(found[0]) } else { None }
}

// The reader of a table of contents: the document, the name of its file,
// and the index of each item by the name of its file.
struct Toc { d: xml.Document, from: string, paths: ordmap.OrdMap[string, i32] }

// The point with the title `title` for the reference `href`. An entry
// with no reference names no place.
function (t: Toc) point(title: string, href: string, depth: i32): Point {
  if href == "" {
    return Point { title: title, path: "", fragment: "", item: -1, depth: depth };
  }
  let (path, fragment) = resolve(t.from, href);
  Point { title: title, path: path, fragment: fragment, item: t.paths.get_or(path, -1), depth: depth }
}

// `out` with the points of the list `list` of a navigation document.
function (t: Toc) listed(list: i32, depth: i32, own out: Point[]): Point[] {
  for li in kids(t.d, list, "li") {
    for c in t.d.elements(li) {
      let name = t.d.local(c);
      if name == "a" || name == "span" {
        out = out.append(t.point(squeezed(t.d.text(c)), attr(t.d, c, "href"), depth));
      } else if name == "ol" {
        out = t.listed(c, depth + 1, out);
      }
    }
  }
  out
}

// `out` with the points of the `navPoint` elements below `n` in an NCX
// file.
function (t: Toc) mapped(n: i32, depth: i32, own out: Point[]): Point[] {
  for p in kids(t.d, n, "navPoint") {
    let title = match kid(t.d, p, "navLabel") {
      Some(label) => kid_text(t.d, label, "text"),
      None => "",
    };
    let src = match kid(t.d, p, "content") {
      Some(content) => attr(t.d, content, "src"),
      None => "",
    };
    out = t.mapped(p, depth + 1, out.append(t.point(title, src, depth)));
  }
  out
}

// The table of contents of the navigation document `path`.
function (s: Source) nav_points(path: string, paths: ordmap.OrdMap[string, i32]): Point[] {
  let Ok(d) = s.parsed(path, DEPTH) else {
    return [];
  };
  let Some(nav) = toc_nav(d) else {
    return [];
  };
  let t = Toc { d: d, from: path, paths: paths };
  let out: Point[] = [];
  for list in kids(d, nav, "ol") {
    out = t.listed(list, 0, out);
  }
  out
}

// The table of contents of the NCX file `path`.
function (s: Source) ncx_points(path: string, paths: ordmap.OrdMap[string, i32]): Point[] {
  let Ok(d) = s.parsed(path, DEPTH) else {
    return [];
  };
  let Some(map) = kid(d, d.root(), "navMap") else {
    return [];
  };
  let t = Toc { d: d, from: path, paths: paths };
  t.mapped(map, 0, [])
}

// The name of the file of the navigation document, or "".
function nav_path(items: Item[]): string {
  for item in items {
    if has_word(item.properties, "nav") {
      return item.path;
    }
  }
  ""
}

// The name of the NCX file: the item that the `toc` attribute of the
// spine names, or the first item with the media type of an NCX file.
function ncx_path(items: Item[], ids: ordmap.OrdMap[string, i32], toc: string): string {
  if let Some(index) = ids.get(toc) {
    return items[index].path;
  }
  for item in items {
    if item.media_type == "application/x-dtbncx+xml" {
      return item.path;
    }
  }
  ""
}

// The table of contents of the book.
function (s: Source) toc_of(items: Item[], ids: ordmap.OrdMap[string, i32], paths: ordmap.OrdMap[string, i32], toc: string): Point[] {
  let nav = nav_path(items);
  let found: Point[] = if nav == "" { [] } else { s.nav_points(nav, paths) };
  if found.len() > 0 {
    return found;
  }
  let ncx = ncx_path(items, ids, toc);
  if ncx == "" { [] } else { s.ncx_points(ncx, paths) }
}
```

### Encryption

The file `META-INF/encryption.xml` names each file that is encrypted, with the algorithm. A book hides its fonts with one of two algorithms. Each one changes only the start of the file: the bytes are XORed with a key that comes from an identifier of the book.

```fern
<<encryption>>=
const ENCRYPTION: string = "META-INF/encryption.xml";

// `Idpf` is the font obfuscation of the EPUB specification, and `Adobe` is the
// font obfuscation of Adobe. The module does not read `OtherCipher`.
@derive(cmp.Eq)
enum Cipher { Idpf, Adobe, OtherCipher }

function lock_kind(algorithm: string): Cipher {
  if algorithm == "http://www.idpf.org/2008/embedding" {
    return Idpf;
  }
  if algorithm == "http://ns.adobe.com/pdf/enc#RC" { Adobe } else { OtherCipher }
}

// The decimal number `text`, or -1.
function number_of(text: string): i32 {
  if text.len() == 0 || text.len() > 9 {
    return -1;
  }
  let n = 0;
  for b in text.as_bytes() {
    if b < 48u8 || b > 57u8 {
      return -1;
    }
    n = n * 10 + (b - 48u8) as i32;
  }
  n
}

// The `Compression` element below the node `n`, which says how the file
// was compressed before the encryption.
function compression(d: xml.Document, n: i32): Option[i32] {
  for c in d.elements(n) {
    if d.local(c) == "Compression" {
      return Some(c);
    }
    if let Some(found) = compression(d, c) {
      return Some(found);
    }
  }
  None
}

// The lock of the `EncryptedData` element `n`, and the name of its file.
function lock_of(d: xml.Document, n: i32): (string, Lock) {
  let kind = match kid(d, n, "EncryptionMethod") {
    Some(m) => lock_kind(attr(d, m, "Algorithm")),
    None => OtherCipher,
  };
  let uri = match kid(d, n, "CipherData") {
    Some(data) => match kid(d, data, "CipherReference") {
      Some(reference) => attr(d, reference, "URI"),
      None => "",
    },
    None => "",
  };
  let (path, _) = resolve("", uri);
  match compression(d, n) {
    Some(c) => (path, Lock { kind: kind, method: number_of(attr(d, c, "Method")), size: number_of(attr(d, c, "OriginalLength")) }),
    None => (path, Lock { kind: kind, method: 0, size: -1 }),
  }
}

// The lock of each encrypted file of the book.
function (s: Source) locks(): Result[ordmap.OrdMap[string, Lock], EpubError] {
  let out: ordmap.OrdMap[string, Lock] = ordmap.new();
  if !s.names.contains(ENCRYPTION) {
    return Ok(out);
  }
  let d = s.parsed(ENCRYPTION, DEPTH)?;
  for n in kids(d, d.root(), "EncryptedData") {
    let (path, lock) = lock_of(d, n);
    if path != "" {
      out = out.insert(path, lock);
    }
  }
  Ok(out)
}

// The key of the font obfuscation of the EPUB specification: the SHA-1
// digest of the unique identifier without its white space.
function idpf_key(identifier: string): u8[] {
  let plain: u8[] = [];
  for b in identifier.as_bytes() {
    if !is_space(b) {
      plain = plain.append(b);
    }
  }
  crypto.sha1(plain)
}

// The value of the hexadecimal digit `b`, or -1.
function hex_value(b: u8): i32 {
  if b >= 48u8 && b <= 57u8 {
    return (b - 48u8) as i32;
  }
  let lower = b | 32u8;
  if lower >= 97u8 && lower <= 102u8 { (lower - 87u8) as i32 } else { -1 }
}

// The 16 bytes of the UUID in `identifier`, or no bytes when it is not a
// UUID. The text can start with `urn:uuid:`, and it can have hyphens.
function uuid_bytes(identifier: string): u8[] {
  let from = if identifier.starts_with_ci("urn:uuid:") { 9 } else { 0 };
  let out: u8[] = [];
  let high = -1;
  for i in from..identifier.len() {
    let b = identifier[i];
    let v = hex_value(b);
    if v < 0 && b != 45u8 {
      return [];
    }
    if v >= 0 && high >= 0 {
      out = out.append((high * 16 + v) as u8);
      high = -1;
    } else if v >= 0 {
      high = v;
    }
  }
  if out.len() == 16 && high < 0 { out } else { [] }
}

// The key of the font obfuscation of Adobe: the bytes of the first
// identifier that is a UUID.
function adobe_key(identifiers: string[]): u8[] {
  for identifier in identifiers {
    let key = uuid_bytes(identifier);
    if key.len() == 16 {
      return key;
    }
  }
  []
}

// `data` with its first `count` bytes XORed with the bytes of `key`.
function unmasked(own data: u8[], key: u8[], count: i32): u8[] {
  for i in 0..count.min(data.len()) {
    data = data.with(i, data[i] ^ key[i % key.len()]);
  }
  data
}
```

### Open

```fern
<<open>>=
// The index of the entry of each name of the archive. The first entry
// with a name has it.
function names_of(archive: zip.Archive): ordmap.OrdMap[string, i32] {
  let out: ordmap.OrdMap[string, i32] = ordmap.new();
  for i in 0..archive.entries.len() {
    if !out.contains(archive.entries[i].name) {
      out = out.insert(archive.entries[i].name, i);
    }
  }
  out
}

// The book of the archive `bytes`.
pub function open(bytes: u8[]): Result[Book, EpubError] {
  open_with(bytes, options())
}

// The book of the archive `bytes`, read with the options `o`.
pub function open_with(bytes: u8[], o: Options): Result[Book, EpubError] {
  let archive = match zip.parse(bytes) {
    Ok(a) => a,
    Err(e) => {
      return Err(failed("", e.reason));
    },
  };
  let source = Source { bytes: bytes, archive: archive, names: names_of(archive), limit: o.limit };
  let package = source.package_path()?;
  let d = source.parsed(package, DEPTH)?;
  let root = d.root();
  let metadata = kid(d, root, "metadata");
  let spine = kid(d, root, "spine");
  let items: Item[] = match kid(d, root, "manifest") {
    Some(m) => items_of(d, m, package),
    None => [],
  };
  let ids = by_id(items);
  let paths = by_path(items);
  let locks = source.locks()?;
  let toc = source.toc_of(items, ids, paths, match spine {
    Some(s) => attr(d, s, "toc"),
    None => "",
  });
  Ok(Book {
    source: source,
    package: package,
    version: attr(d, root, "version"),
    metadata: match metadata {
      Some(m) => metadata_of(d, m, attr(d, root, "unique-identifier")),
      None => no_metadata(),
    },
    direction: direction_of(d, spine),
    items: items,
    spine: match spine {
      Some(s) => spine_of(d, s, ids, source.fixed_by_default(d, metadata)),
      None => [],
    },
    toc: toc,
    cover: cover_of(d, metadata, items, ids),
    paths: paths,
    locks: locks,
  })
}
```

### Read

```fern
<<read>>=
// The index in `items` of the item with the file `path`.
pub function (b: Book) find(path: string): Option[i32] {
  b.paths.get(path)
}

// Is the file `path` encrypted with an encryption that the module does
// not read?
pub function (b: Book) locked(path: string): bool {
  match b.locks.get(path) {
    Some(lock) => lock.kind == OtherCipher,
    None => false,
  }
}

// The key of the lock `lock`, or no bytes when the book does not give one.
function (b: Book) key(lock: Lock): u8[] {
  match lock.kind {
    Idpf => idpf_key(b.metadata.identifier),
    Adobe => adobe_key(b.metadata.identifiers),
    OtherCipher => [],
  }
}

// The bytes `data` of the file `path` without the lock `lock`.
function (b: Book) unlocked(path: string, own data: u8[], lock: Lock): Result[u8[], EpubError] {
  let key = b.key(lock);
  if key.len() == 0 {
    return Err(failed(path, "the file is encrypted"));
  }
  let plain = unmasked(data, key, if lock.kind == Idpf { 1040 } else { 1024 });
  if lock.method != 8 {
    return Ok(plain);
  }
  if lock.size > b.source.limit {
    return Err(failed(path, "the file is larger than the limit"));
  }
  match deflate.inflate(plain, if lock.size < 0 { b.source.limit } else { lock.size }) {
    Ok(got) => Ok(got.out),
    Err(e) => Err(failed(path, e.message())),
  }
}

// The bytes of the file `path` of the book.
pub function (b: Book) read_path(path: string): Result[u8[], EpubError] {
  let data = b.source.file(path)?;
  match b.locks.get(path) {
    Some(lock) => b.unlocked(path, data, lock),
    None => Ok(data),
  }
}

// The bytes of the item `index` of `items`.
pub function (b: Book) read(index: i32): Result[u8[], EpubError] {
  if index < 0 || index >= b.items.len() {
    return Err(failed("", "the book has no such item"));
  }
  if b.items[index].path == "" {
    return Err(failed(b.items[index].href, "the file is not in the book"));
  }
  b.read_path(b.items[index].path)
}

// The item `index` of `items` as an XML document. A content document of a
// book is XHTML.
pub function (b: Book) document(index: i32): Result[xml.Document, EpubError] {
  let data = b.read(index)?;
  match xml.parse_bytes_with(data, xml.Options { ...xml.options(), html_entities: true }) {
    Ok(d) => Ok(d),
    Err(e) => Err(failed(b.items[index].path, e.reason + " at line " + e.line.to_string() + ", column " + e.column.to_string())),
  }
}
```

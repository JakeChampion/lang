# Standard library guide

Status: [reference] library conventions and links to the generated API reference.

The [generated standard library reference](https://fern-lang.netlify.app/stdlib/) is the API reference.
It includes every published module, its declarations, and its source documentation.
This guide covers conventions across modules.

Most modules are literate documents. The [literate source guide](LITERATE-STDLIB.md) tells how to find, edit and check them.
Their prose describes module behavior and contracts. Named code chunks supply the implementation, and test fences contain executable examples.

To build a local reference from this checkout:

```sh
fern -doc -o build/stdlib-reference internal/stdlib/std
fern -doc -o build/stdlib-reference internal/stdlib/core
```

Correct an API description in the comment above its declaration.
Correct a module introduction in the file's first comment block.
Keep a blank line between that introduction and the code or declaration documentation below it.

## Imports and namespaces

`std/` contains application libraries such as text processing, codecs, files, networking, and time.
`core/` contains foundations such as comparison traits, maps, iterators, and the error trait.
Big integers are in `std/bigint`.
Both namespaces have public APIs for application code.

Module function names omit the module name prefix: use `hex.encode` and `uuid.v4`.
Constructors use `new`, `of`, or `from`.
Examples include `cli.new`, `log.new`, and `log.new_json`.
Constants use uppercase names and `pub const`, such as `uuid.NIL`, `errno.ENOENT`, and `fuzz.DEFAULT_ITERATIONS`.

Import a module to use its functions and receiver methods.
A qualified call uses the final path segment, or an explicit `as` alias.
A receiver method uses the value's type to select an implementation.

Use names that read clearly after the module qualifier.
Do not repeat the module name in a function prefix.
Constructors use `new`, `of`, or `from`.
Constants use `pub const`.

```fern
import "std/array";
import "std/i32";

function main(): i32 {
  let values: i32[] = [1, 2, 3];
  let doubled: i32[] = values.map((n: i32): i32 => n * 2);
  print(doubled[2]);
  0
}
```

`print` takes a number with no import.
Built-in types such as `Option` and `Result` need no import, but their library methods do.

## Values and collections

Arrays and maps have value semantics.
An update returns a new value, and another binding retains its previous value.
The runtime can reuse storage when the old value has no other owner.
Rebind the result when you want the update to replace the current value.

Map iteration has no insertion-order guarantee after deletion.
Use `std/ordmap` when key order is part of the result.
The generated reference describes each collection's iteration and update methods.

## Absence and errors

`Option[T]` represents a value that can be absent.
`Result[T, E]` represents success or an error value.
Import `std/option` or `std/result` for their combinators.

`core/error` defines the shared `error.Error` trait and its `message()` method.
A `dyn error.Error` can hold different concrete error types that implement that trait.
See [error propagation](TRY.md) for the `?` operator and its conversion rules.

String separators, path components and JSON tape cursors use `Option`. For
example, `"=value".before("=")` returns `Some("")`, while `"value".before("=")`
returns `None`. For command-line input, `CliSpec.parse` returns a `Result`
with the argument error.

For dimensions supplied at runtime, use `ndarray.try_from_flat`,
`try_reshape` and the other checked shape operations. They return `None` on
invalid dimensions. The shorter `from_flat` and `reshape` require valid
dimensions and abort on a mismatch. See the [ndarray contracts and examples](../internal/stdlib/std/ndarray.fern.md).

`regex.compile` checks a pattern and returns `Result[Regex, CompileError]`.
Search and replacement methods use the compiled receiver. Text outputs return
`Result` for invalid UTF-8. Capture accessors also use `Option` to
distinguish absence from a matched empty string. `peg.grammar` checks the
rule references of a grammar and gives a `GrammarError` for a missing rule.
`peg.parse` and `peg.parse_pattern` report input failures with `PegError`.


## Text and bytes

A `string` contains valid UTF-8 text.
Use `u8[]` for owned bytes and `[u8]` for a byte view.
Check the reference for which representation a codec or I/O function accepts.
Use a checked UTF-8 conversion for external bytes before you treat them as text.

String byte offsets and Unicode character positions are different units.
The `std/utf8` and `std/unicode` modules describe code-point and text operations.

`std/hyphen` finds the places where a word can break at the end of a line, from the hyphenation patterns of TeX.
`hyphen.compile(patterns, exceptions)` and `hyphen.compile_tex(source)` make the patterns of a language.
`p.breaks(word)` gives the byte offsets of the breaks, and `p.hyphenated(word, mark)` gives the word with a mark at each break.
`std/hyphen/en_us` has the patterns of American English, and `std/hyphen/en_gb` has those of British English.
`da`, `de`, `es`, `fr`, `it`, `nl`, `pl`, `pt` and `uk` in the same directory have the patterns of nine more languages.

`std/paragraph` breaks a paragraph into lines with the algorithm of TeX, which gives a cost to each possible line and finds the least total.
A paragraph is a list of boxes, glue, penalties and hyphens, and `paragraph.lines(it, width, o)` gives the same lines as TeX.
`paragraph.lines_shaped(it, widths, o)` takes a width for each line.
`Options.active` is a limit of the count of the breaks that the algorithm keeps, for a paragraph that is not trusted.
`std/typeset` sets it to 256, and thus its time is in proportion to the size of the text.

`Options.first_stretch` of `std/paragraph` is a smaller stretch that a third pass adds, before the pass with `emergency_stretch`.
`std/typeset` sets it to one eighth of the width of a line.

`std/linebreak` finds the places where a line of text can break, with the Unicode Line Breaking Algorithm (UAX #14) of Unicode 18.0.0.
`linebreak.breaks(text)` gives the byte offset of each break, and it tells which breaks are mandatory.
`std/linebreak/table` has the tables, which `scripts/gen-linebreak-table.py` makes from the rules and the Unicode Character Database.

`shape.vertical_shaper(font, script)` gives the glyphs of a vertical line, for Japanese, Chinese and Korean text.
`typeset.vertical_face(font, script, size)` makes a face for vertical lines.
`std/typeset` sets the text of a paragraph in lines: it joins `std/shape`, `std/linebreak`, `std/hyphen` and `std/paragraph`.
`typeset.prepare(text, faces, options)` shapes a text that has parts in different faces, and `lines(widths)` of its result gives the lines for each width.
`typeset.prepare_with` does the same with a store of words, `typeset.words()`, so that a long document shapes each different word one time.
A text can have boxes for the pictures of a line (`add_box`) and more space after each character (`spaced`).
`joined` starts the parts in which no line ends.
`glyphs(line)` gives each glyph of a line and its place.

`text.parse[i64]()` returns `Result[i64, number_parse.ParseNumberError]` for checked decimal conversion.
It accepts an optional sign and the full signed 64-bit range.
Errors distinguish empty input, an invalid digit offset, and overflow.

`std/binary` reads and appends unsigned 32-bit and 64-bit integers in network byte order.
Reads return `Result` and reject offsets outside the input view.

`std/png.encode_rgb8(width, height, pixels)` encodes consecutive RGB triples as a PNG image.
It checks dimensions and buffer length before allocation and returns a typed encoding error.

`std/png.encode_rgba8` encodes RGBA quadruples, with the alpha as the fourth byte of each pixel.
`encode_rgb8_with_options` and `encode_rgba8_with_options` accept `png.Options` for filters and compression.
`png.options()` selects `Filter.Unfiltered` and `Compression.Balanced`, which preserve the original output.

The filters are `Unfiltered`, `Sub`, `Up`, `Average`, `Paeth`, and `Adaptive`.
`Adaptive` selects a filter for each row by the sum of absolute signed residuals.
`Compression.Fast` uses a greedy compressor with one candidate per match.
All modes preserve the input pixels.

Filter and compression choices affect both execution time and file size.

```fern
let opts: png.Options = png.Options { ...png.options(), compression: png.Compression.Fast };
let image: Result[u8[], png.EncodeError] = png.encode_rgb8_with_options(width, height, pixels, opts);
```

`std/deflate.deflate_fast(bytes)` exposes the same compressor for raw RFC 1951 streams.
It retains the 32 KiB match window and omits the predecessor chain and lazy match search.
The existing `deflate` function retains its balanced compression policy.

## CSV and conversions

`csv.parse(text)` returns `Result[string[][], csv.ParseError]`.
`csv.parse_line(text)` returns `Result[string[], csv.ParseError]` for one record.
Quoted fields can contain commas, quotes, and newlines.
The document parser accepts LF, CRLF, and CR separators between records.
The single-record parser rejects separators outside quoted fields.

A CSV error contains a zero-based byte offset and a `ParseErrorKind`.
The kinds distinguish misplaced quotes, bytes after a closing quote, unclosed quotes, and unexpected record separators.
An unclosed quote reports the input length as its offset.
CSV errors implement `error.Error` and `cmp.Display`.
The parser permits different row widths and returns no partial result on error.

`std/qr.encode(data, ecc)` encodes bytes as a QR code symbol in byte mode, in the smallest of the versions 1 to 40.
`encode_with` sets the range of versions and can set the mask.
The result is a `qr.Code`: the version, the mask, and the modules row by row.
`Code.text(border, invert)` draws the symbol with Unicode half blocks, two rows for each line of text.

`encode_message` encodes a `qr.Message`: segments in the numeric, alphanumeric, byte and kanji modes, with ECI, FNC1 and structured append.
`qr.decode(size, modules)` reads a symbol from its modules and corrects errors up to the limit of the level.

`std/qr/scan.symbols(picture)` finds the QR code symbols in a grey picture and reads them.
A symbol can have a rotation or perspective, and it can be in a mirror.
Each result has the `qr.Reading` and the four corners of the symbol in the picture.

`std/reedsolomon` adds the check symbols of a Reed-Solomon code to a block, and corrects the errors of a block.
`field(bits, polynomial)` makes a field of 4 to 4096 elements, and `code(field, checks, first)` makes a code.
`std/qr`, `std/datamatrix` and `std/aztec` use it.
`prime_code(prime, root, checks, first)` makes a code over the integers modulo a prime, which `std/pdf417` uses.
`repair_with(block, erasures)` of that code also corrects the symbols whose places are known and whose values are not.

`std/datamatrix.encode(data)` encodes bytes as a Data Matrix symbol, in the smallest square size.
`encode_with(data, shape)` can give a rectangle of ISO/IEC 16022 or of ISO/IEC 21471.
`datamatrix.decode(rows, cols, modules)` reads a symbol of each encodation from its modules and corrects its errors.
`std/datamatrix/scan.symbols(g)` finds and reads each Data Matrix symbol in a grey picture of `std/vision`, at any rotation and under perspective.

`std/aztec.encode(data)` encodes bytes as an Aztec Code symbol of ISO/IEC 24778, in the smallest compact or full size.
It selects the codes that have the fewest bits for the data.
`encode_with(data, options)` sets the shape and the quantity of error correction.
`aztec.decode(size, modules)` reads a symbol from its modules and corrects its errors.
The reading has the ECI assignments, the FNC1 mode, the structured append header and the flag of a reader initialization symbol.
`std/aztec/scan.symbols(g)` finds and reads each Aztec Code symbol in a grey picture of `std/vision`, at any rotation and under perspective.

`std/pdf417.encode(data)` encodes bytes as a PDF417 symbol of ISO/IEC 15438.
It selects the compaction modes that have the fewest codewords for the data.
`encode_with(data, options)` sets the number of data columns and the error correction level.
`pdf417.decode(width, modules)` reads a symbol from its modules and corrects its errors.
The reading has the ECI assignments and the Macro PDF417 control block.
`std/pdf417/scan.symbols(g)` finds and reads each PDF417 symbol in a grey picture of `std/vision`, at any rotation and under perspective.
It also reads a symbol that shows only one of its two patterns, and a compact symbol.

`std/pdf.document(pages)` gives the bytes of a PDF file in which each page shows one image.
`gray_image`, `rgb_image` and `mono_image` take the samples of an image, and `jpeg_image` keeps a JPEG file as it is.
A black-and-white image has the fax data of Group 4 when they are smaller than its Flate data.
`page(image, dpi)` makes a page of the size of the image, and `page_fit` puts the image in the centre of a sheet.
`pdf.File` writes a file from the objects of PDF, with its cross-reference table.

`std/pdf/read.open(bytes)` reads a PDF file from another program: its cross-reference tables and streams, its object streams and its updates.
It finds the objects by a search when the cross-reference data is bad.
`Document.object(number)` gives an object, and `Document.stream(number)` gives the bytes of a stream after its filters.
`Document.object_with_cost`, `resolved_with_cost`, `get_with_cost` and `stream_with_cost` also give the cost of the read, which a caller takes from its budget of work.
The filters are Flate, LZW, ASCII85, ASCIIHex, run length, CCITT fax and JBIG2, with the PNG and the TIFF predictors.

A stream stops at the two image filters `DCTDecode` and `JPXDecode`, and `std/pdf/render` decodes those with `std/jpeg` and `std/jpeg2000`.

`std/fax.decode(data, options)` decodes the rows of a black-and-white picture from fax data: the codes of ITU-T T.4 (Group 3) and of ITU-T T.6 (Group 4).
`fax.options(scheme, columns)` gives the options for one of the three schemes: `OneD`, `Mixed` and `TwoD`.
The result has the rows before the first error, the error, and the bit of the data after the codes of the last row.
`fax.encode_group4(rows, columns)` gives the fax data of rows in the scheme of Group 4.

`std/jbig2.decode(data, globals, max_pixels)` gives the first page of a JBIG2 image as a `Bitmap` with one bit for each pixel.
`data` is the stream of a PDF image or a JBIG2 file, and `globals` is the shared segments.
It reads generic regions with the arithmetic code and with the MMR code, symbol dictionaries, text regions and refinement regions.
It also reads pattern dictionaries and halftone regions.
A symbol dictionary and a text region can have refinement, and they can have the Huffman code with the tables of codes of the file.
`max_pixels` is the limit of the pixels of the page, and four times that value is the budget of the work of its segments.

`std/jpeg2000.decode(data, max_pixels, reduce)` gives the samples of a JPEG 2000 image, from a JP2 file or from a codestream.
It reads the 5/3 and the 9/7 wavelet transforms, tiles, tile-parts, layers, precincts, each progression order and each mode switch of the code-blocks.
It also reads a region of interest and components with fewer samples than the image.
A sample has 1 to 16 bits, with a sign or without one.

`reduce` is the count of the last levels of the transform that the decoder does not keep. Each level makes the width and the height one half, and the decode is faster.
`Image.pixels()` gives 8-bit pixels and the opacity, with the palette, the channel order and the colour space of a JP2 file.
`size_of(data)` gives the width and the height from the header only.

`max_pixels` is the limit of the samples of the image that the decoder keeps, and it also sets the budget of the work.
`decode_in_budget(data, max_pixels, reduce, work)` takes the budget of the work from the caller, and it gives the work that the decoder did.
The module does not read the code-blocks of Part 15 (HTJ2K) or the extensions of Part 2.

`std/jxl.decode(file, max_pixels)` gives the pixels of a JPEG XL picture in sRGB with alpha, 8 bits each.
It reads lossless and lossy pictures, JPEG files in JPEG XL, layers, patches, splines, noise and smaller frames that it makes larger.
It changes the colours of a different space, or of a profile with a matrix, to sRGB. A picture with a high range of brightness keeps its usual colours, and only its bright light gets darker.

Of an animation, it gives the first picture. `size_of(file)` gives the size from the start of the file.
`decode_small(file, max_pixels)` reads only the means of the blocks of 8 by 8 pixels, when the file has them, for a small picture.
`encode_rgb8` and `encode_rgba8` write a lossless file.

`std/exif.orientation(data)` and `exif.place(data)` read the turn and the place of a photo from its EXIF data.
`jpeg.exif_of(file)` finds that data in a JPEG file.
`exif.in_heif(start)` gives the part of a HEIC or AVIF file that has that data.

`std/mq` is the MQ arithmetic decoder that `std/jbig2` and `std/jpeg2000` share: the table of the states and the decode of one bit.

`std/pmtiles.open(read, most)` opens a PMTiles archive of map tiles. `Archive.tile(read, z, x, y)` gives the bytes of one tile, and it reads only the parts of the file that it needs.
`std/mvt.decode(tile)` gives the layers of a Mapbox Vector Tile: the points, the lines and the polygons, with their attributes.
`std/tessellate` changes polygons, lines and blocks into triangles for a GPU. `fill` cuts polygons with holes, `stroke` gives lines whose width a shader sets, and `raise` gives the walls and the roof of a polygon with a height.

`std/icc.parse(data)` reads an ICC profile with a matrix and a curve for each channel: a gray profile or an RGB profile.
`Profile.srgb(numbers)` gives the sRGB levels of a colour of the profile, and `Profile.table()` gives a table that changes the bytes of a picture.
The module changes a colour from the white of the profile to the white of sRGB with the Bradford method.

`icc.calibrated(white, gammas, matrix)` makes a profile from the numbers of a `CalGray` or a `CalRGB` space of PDF.
`parse` gives `Unsupported` for a profile with a table of colours and for a CMYK profile, and a caller then uses the device colour.
The colours agree with Little CMS within 2 levels for the profiles of `scripts/gen-icc-vectors.py`.

`Document.page(index)` gives the boxes, the rotation, the unit, the resources and the content streams of a page, with the values that the page tree gives it.
`open_with(bytes, options)` sets the limit of the bytes that a stream can give, and `read.text` decodes a text string.
`read.operation_at(content, at)` reads one operation of the content of a page: its operator and its operands.
`Document.outline()` gives the items of the outline: the title, the depth and the page of each, with the destinations that have names.

`Document.annotations(page)` gives the annotations of a page: the kind, the rectangle, the flags and the appearance stream of each.
`Document.links(page)` gives the links of a page: the rectangle of each, and the page of the document or the address that it goes to.
`Document.layers()` gives the state of the optional content of a document, and `Document.shows(layers, value)` tells whether content with an `OC` value shows.

The module reads a file that the standard security handler encrypts: RC4, AES with a key of 128 bits and AES with a key of 256 bits.
`open` tries the empty password, and the `password` of the options of `open_with` is the user password or the owner password.
`std/crypto/legacy/rc4.apply(key, data)` is the RC4 stream cipher, for such old formats only.

`std/pdf/text.page(document, page)` gives the text of a page, in the order of its content.
It finds the characters of each string from the font: from its `ToUnicode` map, from its encoding, or from the names of its glyphs.
It writes a space or a line feed where the place of a string shows one.
`page_with` also gives the fonts that the module read, and a caller gives them back for the next page.

`placed(document, page)` gives the text with the place of each glyph, and `cells_of(from, to)` gives the cells of the lines of a part of that text.
The module does not sort the text by its place.

`std/pdf/font.font_of(document, dict, budget)` reads a font dictionary.
A `Font` gives the length of each code of a string, the text of each code, and the width of each glyph.
A font with no widths and the name of one of the 14 standard fonts has the widths of that font.
The `look` of a font tells its family, and whether it is bold or italic.
`std/pdf/text` and `std/pdf/render` read their fonts with it.

`std/pdf/cmap.named(name)` gives a predefined character map for Chinese, Japanese or Korean text, for example `90ms-RKSJ-H`.
A `CodeMap` gives the length of a code and its character identifier, and `cmap.read_map(stream, parent)` reads a map from a stream.
`cmap.texts(collection)` gives the character of each identifier of a collection, for example `Japan1`.

`std/pdf/field.appearance(document, annotation, budget)` makes the content for a form field or a `FreeText` annotation that has no appearance stream.

`std/pdf/func.function_of(document, object, budget)` reads a function of the types 0, 2, 3 and 4.
`eval(inputs)` gives the outputs of a function.
`std/pdf/render` uses it for the tint function of a colour space and for the colours of a shading.

`std/pdf/render.page(document, page, scale)` gives the picture of a page as RGBA pixels, and `render.size_of(page, scale)` gives the size of that picture.
`render.page_matrix(page, scale)` gives the matrix from a point of the page to its pixel in that picture.
`render.section(document, page, scale, rectangle)` gives a rectangle of that picture, and it does not make the other pixels.
A reader thus shows a page at a scale whose whole picture is too large, and `render.extent_of(page, scale)` gives the size of that whole picture.
It paints the paths of the content: fills, strokes, clips, the alpha of a graphics state and form XObjects.
It applies the blend mode and the soft mask of a graphics state, and it paints a transparency group as one object.
In a group that is not isolated, a blend mode uses the pixels below the group.
In a knockout group, each element replaces the paint of the elements before it.
It reads the device colour spaces, the calibrated spaces, `ICCBased` spaces, `Lab` spaces and `Indexed` spaces.
A colour of a calibrated space, or of an `ICCBased` space whose profile `std/icc` reads, has the sRGB colour of that space.
It reads a `Separation` and a `DeviceN` space through the tint function of the space.
It paints the text of a font whose program has TrueType outlines or CFF outlines, and of a font with a Type 1 program.
It paints the text of a Type 3 font from the content streams of its glyphs.
It paints image XObjects and inline images: samples with no image filter, fax data and JPEG files, with stencils, soft masks and colour key masks.
It paints the shadings of the types 1 to 7, which include the meshes, for the operator `sh` and for a pattern with a shading.
It paints a pattern of tiles, with its own colours or with the colour of the paint.
It paints the appearance stream of each annotation of the page, after the content.
For an annotation with no such stream, it paints a mark for the usual kinds: the border of a link, a highlight, a line, a shape or a note.
It also paints the value of a form field and the text of a `FreeText` annotation, as `std/pdf/field` makes them.

`page_with` keeps the fonts and the masks of their glyphs for the next page, in a `render.Known`.
It also keeps the samples of the images, so the module reads an image one time for many paints and for many sections.
`known().with_image_limit(bytes)` sets the most bytes of those samples, and `image_bytes()` gives their count.
`known().with_substitute(family, bold, italic, program)` gives a substitute font for the fonts of a file that have no font program.
A composite font gets the glyphs of a substitute font only for the codes that have one character as their text.

`std/xml.parse(text)` reads an XML 1.0 document into a tree, and `xml.parse_bytes(bytes)` finds the encoding of the bytes first.
A node of the `Document` is a number.
The methods of the document give the name, the namespace, the attributes, the children and the text of a node.
`child_in(node, namespace, local)` and `attribute_in(node, namespace, local)` find a name in a namespace.
`parse_with(text, options)` sets the depth limit, reads a document without namespaces, or accepts the named character references of HTML.

The module reads the entity declarations of the internal subset, and it never reads an external entity.
It does not check the other declarations of the internal subset, and it does not validate a document.

`std/zip.parse(bytes)` lists the entries of a ZIP archive, and `zip.read(bytes, entry)` gives the bytes of one entry.
`zip.write(files)` gives the bytes of an archive of `files`, with DEFLATE for each file that becomes smaller.
The module does not read or write the ZIP64 format, and it does not read an encrypted entry.

`std/epub.open(bytes)` reads an EPUB 2 or EPUB 3 book from the bytes of its archive.
The `Book` has the metadata, the items of the manifest, the spine, and the table of contents from the navigation document or the NCX file.
`book.read(item)` gives the bytes of an item, and `book.document(item)` gives its XHTML as a `std/xml` document.
`epub.resolve(from, href)` gives the path in the book that a reference names.
The module gives back the fonts that a book hides with the two font obfuscation methods.
It has no key for other encryption, and `book.locked(path)` is true for such a file.

`std/type1.parse(bytes)` reads a Type 1 font program in the PFA format or in the PFB format.
A `Font` has the name of each glyph and the glyph of each code of the encoding of the program.
`font.path(glyph)` gives the outline of a glyph as a path of `std/vector`, and `font.advance(glyph)` gives its width.
The hints of a charstring have no effect.

`std/woff.decode(bytes)` gives the OpenType font of a WOFF file or a WOFF2 file, for `std/truetype` to read.
It makes the `glyf`, `loca` and `hmtx` tables of a WOFF2 file again from their transforms, and it calculates each checksum of the font.
`woff.decode_with_limit(bytes, limit)` sets the largest font that the module gives. `woff.LIMIT` is 64 MiB.
The module does not read a WOFF2 file of a font collection.

`std/vector` has the paths of vector graphics: lines and curves, and the transforms that move them.
`vector.fill(path, rule, within)` gives a mask with the coverage of each pixel that the path fills.
`vector.stroke(path, pen, matrix, within)` gives the mask of a pen that goes along the path: a `Pen` has a width, caps, corners and dashes.
`vector.fill_with` and `vector.stroke_with` take the most work of the mask from a caller with a budget, and they give its work.

The module reads no file and it draws no pixel. A reader of PDF pages or of SVG pictures gives it paths, and `mask` of `std/android/draw` blends a mask into a frame.

`std/raster` puts paint over the pixels of a picture: a `u8[]` with the red, the green, the blue and the alpha of each pixel.
`raster.painted(out, width, mask, clip, color, alpha)` puts a colour over the pixels of a mask of `std/vector`.
`raster.image(out, width, height, clip, samples, matrix, flat, alpha)` puts an image over them, with a transform.

`std/svg` paints SVG drawings: shapes, paths, strokes, gradients, clips, masks, layers, images and the CSS of a drawing.
`svg.parse(text)` gives a `Drawing` with its size in CSS pixels, and `drawing.render(width, height, images)` paints it at the size that the caller selects.
`svg.source(document, sheets)` finds the drawings of an XHTML page, and `drawing.sources()` gives the images that a drawing refers to.
`drawing.with_writer(write)` gives a drawing the program that writes its text, because the module has no fonts.
The module does not paint patterns, markers and filters.

`std/css.parse(text)` reads a CSS style sheet, and `css.parse_bytes(bytes)` finds the encoding of the bytes first.
A parse does not fail: the rules of CSS Syntax Level 3 tell what a parser drops from a text that is not correct.
A rule of the `Stylesheet` is a number, and so is a selector.
The methods give the kind, the selectors, the declarations and the inner rules of a rule.

`matches(selector, document, path)` tests a selector of Selectors Level 3 against an element of a `std/xml` document.
`specificity(selector)` gives the number that sorts two selectors.
`parse_declarations(text)` reads the value of a `style` attribute.

`css.media_matches(queries, media)` decides a list of media queries of Media Queries Level 4 for a `css.Media` value.
`css.supports(condition, can)` decides the condition of an `@supports` rule, and `sheet.active(media, can)` gives the rules that apply.

A `css.Styler` has the style sheets of a document, each with its origin.
`styler.declarations(document, path, inline)` gives the declarations that apply to an element in the order of the cascade.
A hash table of the IDs, the classes and the types of the selectors finds the selectors that the styler tries for an element.

`css.parts(value)` gives the component values of a value.
`sheet.font_face(rule)` gives the family, the weights, the style, the sources and the ranges of the characters of an `@font-face` rule.
`css.length(text)` reads a length, a percentage or a number, and `css.color(text)` reads a colour of CSS Color Level 4 without the colour spaces.
`css.expand(declaration)` gives the longhand declarations of a shorthand property of CSS 2.1, and of `text-emphasis`.
`css.quoted(value)` gives the text of a string.

`styler.style(document)` makes one pass through a document and gives a `css.Styles` value.
`styles.value(node, name)` gives the value of a longhand property for an element, with the value of the parent for an inherited property.
`styles.font_size(node)` and `styles.pixels(node, name, whole)` give CSS pixels.
The module does not replace `var()`, and it does not know the initial value of a property.
`styles.entries(place)` gives the entries of an element, for a program that reads many properties of each element.

`std/epub/flow.flow(document, styles, options)` gives the blocks of a content document: the paragraphs, the pictures and the rules.
Each `flow.Block` has the space above it as CSS collapses the margins, and its left and right edge.
It also has the values for its lines and for the pages.
`flow.options(width).in_language(tag)` gives the language of the text that no `lang` attribute applies to.
`with_height(height)` of the options permits the vertical lines of a Japanese or a Chinese book.

`Ref.fixed` of an entry of the spine of a book tells that its document is one page with a fixed layout.
`flow.viewport(document)` gives the size of such a page, and `fixed(width, height)` of the options gives its flow.

The text of a block is in runs of one style, with white space as CSS shows it, and a list item has its marker.
`flow.sheet()` is the style sheet of the defaults of XHTML.
`rubies` has the small text of each `ruby` element, and the part of the text that it is for.
It has the marks of `text-emphasis` also.
The module gives no lines: `std/epub/page` breaks the text of a block.

`std/epub/page` puts the blocks of a flow on pages.
`page.shape(flow, fonts, natural, layout)` gives each part of the text a font from a table of families, and it shapes the text with `std/typeset`.
`pages()` of its result breaks each block into lines and puts the lines on pages.
It obeys the page breaks, the widows and the orphans of the flow.
`painted(k)` gives the rows and the boxes of a page in the order to draw them.

`ink(pages, row)` gives the glyphs of a row and the place of each on the page.
`place` and `page_at` keep the place of a reader in the book when the size of the page changes.
`words(pages, row)` and `span(pages, row)` give the text of a row and its bytes in the flow, for a search and for a voice.
`boxes(pages, k, block, from, to)` gives the rectangles of a range of text on a page, for the marks of a search. `place_at(pages, k, x, y)` gives the place of the character at a point of a page, for the word that a person touches.
`shape_again` then shapes only the blocks that changed.

`fonts.outline(text, family, weight, italic, spacing, rtl)` gives a text on one line as one path, for the text of a drawing.

`std/barcode.encode(kind, text)` gives the widths of the bars and the spaces of an EAN-13, EAN-8, UPC-A, UPC-E, Code 128 or Code 39 symbol.
`barcode.line(runs)` reads each symbol of one line of a picture, in the two directions.
`barcode.code39_from_ascii(text)` and `barcode.code39_to_ascii(text)` convert a text to and from the full ASCII form of Code 39.
`barcode.upc_e_to_upc_a(text)` gives the UPC-A number of a UPC-E symbol.
`std/barcode/scan.symbols(picture)` finds those symbols in a grey picture at any rotation.
It gives a symbol only when two lines read the same text.

`std/vision` has the image kernels of a scanner.
`vision.levels(picture)` gives a level of brightness for each block of 8 by 8 pixels of a `vision.Gray`.
`levels_global` gives one level by the method of Otsu.
`Levels.mask` gives the dark pixels.

`Gray.sample` reads the brightness between pixels.
`Gray.line` reads the brightness along a line, one sample for each pixel of its length.
`vision.picture(gray)` keeps the levels and the dark pixels with the grey picture, and the `symbols_in` of each matrix scanner reads it.
`vision.quad_to_quad(from, to)` gives the perspective transform between two quadrilaterals.

`vision.Color` is a color picture: three grey pictures for the red, the green and the blue.
`vision.color_bt601(y, cb, cr)` makes one from the luma and the chroma of a camera frame.

`std/vision/page.find(picture)` gives the four corners of the page of a document in a grey picture, or `None`.
`page.find_color(y, cb, cr)` does the same for the luma and the two chroma planes of a camera frame.
It finds paper that has the brightness of the table.

`page.flatten(picture, quad, width, height)` gives a picture in which the page fills the rectangle, and `Quad.size` gives a width and a height for it.
`page.clean(picture)` makes the paper white: it removes a shadow and a gradient of light, and the text stays dark.
`page.clean_color(picture)` does the same for a `vision.Color`, and it removes the color of the light from the paper.

`std/mdns` finds and announces services on the local link with multicast DNS and DNS-based service discovery.
`mdns.browse(kind, timeout)` asks the IPv4 group one time and gives a `Sighting` for each instance that answers.
A responder opens a group socket with `mdns.open`, sends `mdns.announce`, and answers queries with `mdns.serve` or `mdns.answer_next`.
The message functions `browse_query`, `announcement`, `goodbye`, `response_to`, `legacy_response` and `sightings` open no socket, so they also work on WASI.
The responder does not probe for a name that is in use.
`std/dns` has the SRV and TXT record types, and `dns.decode_mdns` reads a message whose class fields hold the cache-flush bit. `dns.forward` sends the bytes of a question to the name servers of the system as they are, for a program that answers questions for others.

`std/wireguard` is the WireGuard protocol with no input and no output of its own.
`wireguard.device(key, peers, mtu, now, wall)` gives a `Device`, and the caller moves bytes between it, a UDP socket and a TUN device.
`Device.send` takes an IP packet, `Device.receive` takes a message from the socket, and `Device.tick` does the work of the timers.
Each of them gives the messages for the socket, and `receive` also gives the IP packet of a peer.
`std/wireguard/config` reads the configuration file that a server gives.
`std/crypto/blake2s` has the digest that the protocol uses, and `std/noise` has the handshake.

`std/ip/packet` reads and writes IP packets in memory: IPv4 and IPv6, with TCP, UDP and ICMP.
`packet.parse` gives a TCP segment, a datagram or an ICMP message, and `packet.append_tcp`, `packet.append_udp` and `packet.append_icmp` write one.
`packet.refusal` gives the answer that tells a sender that a host refuses its packet.

`std/tcp/conn` is a TCP connection with no input and no output of its own.
`conn.connect` and `conn.accept` give a `Connection`.
`Connection.receive` takes a segment from the network, and `Connection.transmit` gives the segments that the network must get at this time.
`Connection.write` and `Connection.read` move the bytes of the stream, and `Connection.due` is the time of the next `transmit`.
`std/tcp` serves such connections on a network device of a kernel.

`convert.TryFrom[T, E]` and `convert.TryInto[T, E]` preserve the concrete error type `E` in their results.
Use an error type that implements `error.Error` and `cmp.Display`.
The conversion traits do not convert errors to strings.

## Byte encodings

`std/hex`, `std/base32`, and `std/base64` encode byte views as text.
Their `decode` functions return `Result[u8[], codec.DecodeError]`.
`base64.decode_url` checks the URL-safe alphabet.

A decode error contains the encoding name, a byte offset, and an error kind.
The error kinds identify invalid bytes, invalid lengths, invalid padding, and nonzero unused bits.
An incomplete final group reports the input length as its offset.
An invalid byte or nonzero unused bits report the position of the affected byte.
Decode errors implement `error.Error` and `cmp.Display`.

Hexadecimal text accepts either case and requires complete byte pairs.
Base32 uses uppercase letters and digits from 2 through 7.
Base32 and Base64 accept complete padded or unpadded input.
All decoders accept empty input and reject malformed input without a partial result.

```fern
import "std/hex";

function main(): i32 {
  match hex.decode("4869") {
    Ok(bytes) => { print(hex.encode(bytes)); },
    Err(problem) => { eprint(problem.message()); return 1; }
  }
  0
}
```

`semver.parse` returns `Result[SemVer, semver.ParseError]`.
It checks identifier characters, empty identifiers, and numeric leading zeros.
Numeric core components must fit `i32`.
Numeric prerelease identifiers have no size limit.

`uuid.version` returns `Result[i32, uuid.ParseError]` after it checks the canonical UUID shape.
It accepts either hexadecimal case.
`uuid.v4` and `uuid.v7` create UUIDs, and `uuid.NIL` is the nil value.
Both parse error types provide a byte offset and implement `error.Error` and `cmp.Display`.

## Host capabilities

Some modules need capabilities that a target does not provide.
`fern -targets` lists the available target profiles.
A call that needs an unavailable capability produces a build diagnostic.
See [backend support](BACKEND-PARITY.md) for target formats and runtime coverage.

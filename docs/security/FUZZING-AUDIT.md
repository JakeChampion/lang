# Fuzzing the compiler's later boundaries

Status: [reference] audit and targets for [SEC-040](https://github.com/JakeChampion/lang/issues/13542).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
The generators, the differential oracles and the mutation score are in `docs/FUZZING.md`.

## What existed

`FuzzParse` and `FuzzCheck` drive the Go parser and checker in process, with committed corpora.
`FuzzSelfHostCompiler` gives hostile source to `fern -check` and to a compile for x86-64, arm64 and wasm. Each run must compile the source or give a diagnostic. A signal, a trap, an internal error, more than 20 s or more than 2 GB is a failure.
`FuzzGenerate_ExecutionAgrees`, `FuzzGenerate_StdoutAgrees` and `FuzzGenerate_ParseRoundTrips` drive fernsmith programs through the oracles.
Nothing fed hostile bytes to the boundaries after the front end: the IR verifiers, the in-process assemblers, and the readers of a native image.

## The new targets

| Target | Boundary | Driver | Accepted outcomes |
|---|---|---|---|
| `FuzzSelfHostManifest` | the reader of `fern -manifest` reads a native image | `compiler/drivers/manifest_fuzz_run.fern manifest` | `manifest N` and N fields in printable ASCII with exit 0, the first one the target |
| `FuzzSelfHostIRVerify` | the structural, stack and reference-count verifiers read an op stream | `compiler/drivers/irverify_fuzz_run.fern verify` | a problem count from each verifier, exit 0 |
| `FuzzSelfHostX86Assembler` | the x86-64 assembler reads assembly text | `compiler/drivers/asm_fuzz_run.fern x86` | a summary with exit 0, or an abort with a `fern:` cause |
| `FuzzSelfHostArm64Assembler` | the arm64 assembler reads assembly text | `compiler/drivers/asm_fuzz_run.fern arm64` | the same |
| `FuzzSelfHostX86Image` | the x86-64 assembler, the linker and the ELF writer take assembly text to a static, a `-pie` and a `-g` image | `compiler/drivers/asm_fuzz_run.fern x86-image` | the sizes with exit 0 and a `fern:` cause for each refused image, or an abort with a cause. Each image must parse with Go's `debug/elf`, keep its segments inside the file, agree in address and offset modulo the page, have no segment both writable and executable, and enter in the code |
| `FuzzSelfHostArm64Image` | the arm64 assembler, the linker and the ELF writer, the same way | `compiler/drivers/asm_fuzz_run.fern arm64-image` | the same, with the 64 KiB page of arm64 |
| `FuzzSelfHostToml` | the manifest reader and its diagnostic formatter read a `fern.toml` | `compiler/drivers/pkg_fuzz_run.fern toml` | a summary with exit 0 |
| `FuzzSelfHostLock` | the lock reader reads a `fern.lock` | `compiler/drivers/pkg_fuzz_run.fern lock` | the same |
| `FuzzSelfHostIndex` | the index reader reads a registry `index.toml` | `compiler/drivers/pkg_fuzz_run.fern index` | the same |
| `FuzzSelfHostArchive` | the unpacker reads a package archive: the gunzip, the tar reader and the entry name rules | `compiler/drivers/pkg_fuzz_run.fern archive` | the same |
| `FuzzSelfHostTangle` | the chunk grammar, the tangle of the root chunk and of the file roots, and the unused-chunk lint read a `.fern.md` document | `compiler/drivers/literate_fuzz_run.fern tangle` | the same |
| `FuzzSelfHostWeave` | the weave reads a `.fern.md` document and writes text and HTML | `compiler/drivers/literate_fuzz_run.fern weave` | the same |
| `FuzzSelfHostStdHTTP` | the HTTP/1 request framer of `std/http`, and its chunked-body decoder fed in pieces of seven bytes | `tests/fuzz/stdparse.fern http` | the same |
| `FuzzSelfHostStdHPACK` | the HPACK decoder of `std/http/hpack`, two blocks on one decoder | `tests/fuzz/stdparse.fern hpack` | the same |
| `FuzzSelfHostStdJSON` | the JSON parser of `std/json` | `tests/fuzz/stdparse.fern json` | the same |
| `FuzzSelfHostStdURL` | the URL parser and the query parser of `std/url` | `tests/fuzz/stdparse.fern url` | the same |
| `FuzzSelfHostStdUTF8` | the validator and the lossy decoder of `std/utf8` | `tests/fuzz/stdparse.fern utf8` | a summary with exit 0 that agrees with Go's `unicode/utf8`: the verdict, the offset of the first invalid sequence, and the byte and rune counts |
| `FuzzSelfHostStdH2` | the HTTP/2 frame reader of `std/http/h2/frame`, and a server connection of `std/http/h2` fed the client preface and the input in pieces of nine bytes | `tests/fuzz/stdparse.fern h2` | the same |
| `FuzzSelfHostStdQPACK` | the QPACK decoder of `std/http/qpack`: encoder-stream bytes, then one header section | `tests/fuzz/stdparse.fern qpack` | the same |
| `FuzzSelfHostStdQUIC` | the QUIC packet reader of `std/quic/packet`: the coalesced packets of a datagram, and the opening of each Initial packet with the client Initial keys | `tests/fuzz/stdparse.fern quic` | the same |
| `FuzzSelfHostStdQUICFrames` | the QUIC frame reader of `std/quic/frames` on one packet payload | `tests/fuzz/stdparse.fern frames` | the same |
| `FuzzSelfHostStdTLS` | the TLS record deframer of `std/tls/record`, the handshake message reader of `std/tls/message` on the handshake records, and the extension readers on each hello | `tests/fuzz/stdparse.fern tls` | the same |
| `FuzzSelfHostStdTLSServer` | a server handshake of `std/tls/handshake` fed the input in pieces of eleven bytes | `tests/fuzz/stdparse.fern tls-server` | the same |
| `FuzzSelfHostStdTLSClient` | a client handshake of `std/tls/handshake` fed the input as the server flight, in pieces of eleven bytes | `tests/fuzz/stdparse.fern tls-client` | the same |
| `FuzzSelfHostStdX509` | the PEM reader of `std/tls/pem`, the certificate reader of `std/tls/x509`, and the chain verifier of `std/tls/verify` with each certificate as its own root | `tests/fuzz/stdparse.fern x509` | the same |
| `FuzzSelfHostStdInflate` | the raw DEFLATE decoder of `std/deflate`, compared with Go's `compress/flate` | `tests/fuzz/stdparse.fern inflate` | the same, and agreement with Go |
| `FuzzSelfHostStdGunzip` | the gzip decoder of `std/deflate`, compared with Go's `compress/gzip` | `tests/fuzz/stdparse.fern gunzip` | the same, and agreement with Go |
| `FuzzSelfHostStdZlib` | the zlib decoder of `std/deflate`, compared with Go's `compress/zlib` | `tests/fuzz/stdparse.fern zlib` | the same, and agreement with Go |
| `FuzzSelfHostStdZstd` | the decoder of `std/zstd`, and a round trip of the input through its compressor | `tests/fuzz/stdparse.fern zstd` | the same, and a round trip that gives the input back |
| `FuzzSelfHostStdBrotli` | the decoder of `std/brotli`, and a round trip of the input through its compressor | `tests/fuzz/stdparse.fern brotli` | the same, and a round trip that gives the input back |
| `FuzzSelfHostStdDNS` | the DNS message reader of `std/dns`, and an encode and a second decode of each message it reads | `tests/fuzz/stdparse.fern dns` | the same, and a second decode that gives the same message |
| `FuzzSelfHostStdProtobuf` | the protobuf reader of `std/protobuf`, and the reader again on each length-delimited field | `tests/fuzz/stdparse.fern protobuf` | the same |
| `FuzzSelfHostStdJPEG` | the JPEG decoder of `std/jpeg` under a limit of 1048576 pixels, with the EXIF reader of `std/exif`, compared with Go's `image/jpeg` | `tests/fuzz/stdparse.fern jpeg` | the same, and the dimensions that Go reads when both accept the file |
| `FuzzSelfHostStdPNG` | the PNG decoder of `std/png` under a limit of 1048576 pixels, compared with Go's `image/png` | `tests/fuzz/stdparse.fern png` | the same, and the dimensions and the pixels that Go reads when both accept the file |
| `FuzzSelfHostStdGIF` | the GIF decoder of `std/gif` under a limit of 1048576 pixels for the canvases of the frames together, compared with Go's `image/gif` | `tests/fuzz/stdparse.fern gif` | the same, and the size of the canvas, the count of the frames, their time and their canvases that Go reads when both accept the file |
| `FuzzSelfHostStdELF` | the ELF64 reader of `std/elf`: the header, the program headers and the bytes of each segment | `tests/fuzz/stdparse.fern elf` | the same, and the summary that a second reader of the format rules gives, written in Go |
| `FuzzSelfHostStdCpio` | the cpio reader of `std/cpio`, and a read of each entry, a lookup by its name and a list of its children | `tests/fuzz/stdparse.fern cpio` | the same |
| `FuzzSelfHostStdClassFile` | the class file reader of `std/classfile`, and the descriptor readers on each field and method | `tests/fuzz/stdparse.fern classfile` | the same |
| `FuzzSelfHostStdFdt` | the device tree reader of `std/fdt`, and each read of each property of each node | `tests/fuzz/stdparse.fern fdt` | the same |
| `FuzzSelfHostStdTrueType` | the font reader of `std/truetype`: the glyph of seven characters, the metrics, a bitmap of each glyph, the color glyphs of COLR and of CBDT, and a variable axis. A prepared shaper of `std/shape` must give the run of `shape.shape`, and the character table the glyphs of the search | `tests/fuzz/stdparse.fern truetype` | the same |
| `FuzzSelfHostStdTZif` | the TZif reader of `std/tz`, and the offset and the abbreviation of the zone at each transition and at times across the range of an `i64` | `tests/fuzz/stdparse.fern tzif` | the same |
| `FuzzSelfHostStdCSV` | the CSV reader of `std/csv`, and the writer and a second read of each document that it accepts | `tests/fuzz/stdparse.fern csv` | the same, and the same rows from the second read |
| `FuzzSelfHostStdBzip2` | the bzip2 decoder of `std/bzip2` under a limit of 1048576 bytes, compared with Go's `compress/bzip2` | `tests/fuzz/stdparse.fern bzip2` | the same, and for a stream that it accepts the bytes that Go reads |
| `FuzzSelfHostStdLz4` | the LZ4 frame decoder of `std/lz4` under the same limit | `tests/fuzz/stdparse.fern lz4` | the same |
| `FuzzSelfHostStdLzw` | the decoder of `std/lzw` for the `.Z` files of compress, under the same limit | `tests/fuzz/stdparse.fern lzw` | the same |
| `FuzzSelfHostStdXz` | the xz decoder of `std/xz` under the same limit | `tests/fuzz/stdparse.fern xz` | the same |
| `FuzzSelfHostStdLzma` | the `.lzma` decoder of `std/xz` under the same limit | `tests/fuzz/stdparse.fern lzma` | the same |
| `FuzzSelfHostStdZip` | the ZIP reader of `std/zip`, and a read of each entry whose size is under the limit. Also a write and a second read of each archive whose entries all read | `tests/fuzz/stdparse.fern zip` | the same, and the same names and bytes from the second read |
| `FuzzSelfHostStdEPUB` | the EPUB reader of `std/epub` on the bytes of an archive: the container file, the package document, the two tables of contents and the encryption file. Also a read of the first items of each book that it accepts, and their XHTML | `tests/fuzz/stdparse.fern epub` | the same |
| `FuzzSelfHostStdWOFF` | the decoder of WOFF files and WOFF2 files of `std/woff`: the directory, the zlib tables, the Brotli stream, and the transforms of the `glyf`, `loca` and `hmtx` tables. Also a check of the structure of each font that it gives, and a parse of that font by `std/truetype` | `tests/fuzz/stdparse.fern woff` | a summary with exit 0. Each font has a sorted directory, tables in the font and correct checksums. A WOFF file that a decoder in Go reads gives the same font |
| `FuzzSelfHostStdPDF` | the PDF reader of `std/pdf/read` under the same limit: the cross-reference data, the object streams, the search for objects, the encryption with each revision of the standard security handler, and the first 32 objects, streams and pages. A stream with the `JBIG2Decode` filter reaches the decoder of `std/jbig2`. Also the text of those pages from `std/pdf/text`: the fonts, the character maps and the forms | `tests/fuzz/stdparse.fern pdf` | the same |
| `FuzzSelfHostStdPDFRender` | the PDF renderer of `std/pdf/render` under the same limit: the content of the first 4 pages, with the paths, the clips, the images, the shadings, the patterns, the forms and the text. An image with the `JPXDecode` filter reaches the decoder of `std/jpeg2000`. The text has each kind of font program, and a substitute font for a font with no font program. Also a section of the picture of the first page at 4 times the scale, and the outline of the file from `std/pdf/read` | `tests/fuzz/stdparse.fern pdf-render` | the same, and each picture has 4 bytes for each of its pixels. The section has the size of its rectangle |
| `FuzzSelfHostStdJBIG2` | the JBIG2 decoder of `std/jbig2` under a limit of 1048576 pixels: the segment headers, the generic regions with the arithmetic code and with the MMR code, the symbol dictionaries, the text regions, the refinement of a symbol and of a region, the pattern dictionaries, the halftone regions, the Huffman code with the tables of codes of the file, and the page. The first byte of the input divides it into the shared segments and the segments of the page | `tests/fuzz/stdparse.fern jbig2` | the same, and rows with a whole count of bytes for each row of the page |
| `FuzzSelfHostStdJPEG2000` | the JPEG 2000 decoder of `std/jpeg2000` under a limit of 1048576 pixels: the boxes of a JP2 file, the main header, the tile-parts, the packets, the code-blocks with each mode switch, the two wavelet transforms, the palette and the 8-bit pixels. The first byte of the input is the count of the levels of the transform that the decoder does not keep | `tests/fuzz/stdparse.fern jpeg2000` | the same, and an image under the limit, work in the budget of the limit, and pixels with the count of bytes that the size gives |
| `FuzzSelfHostStdJXL` | the JPEG XL decoder of `std/jxl` under a limit of 262144 pixels: the boxes of a container, the headers, the profile, the codes, the frames of integers and of blocks, the filters, the patches, the splines, the noise, the layers and the colors | `tests/fuzz/stdparse.fern jxl` | the same, and a picture under the limit, with the size that `size_of` gives and 4 bytes for each pixel |
| `FuzzSelfHostStdTiles` | the readers of map tiles: the vector tiles of `std/mvt`, and the header, the directories and the tiles of a PMTiles archive (`std/pmtiles`). Then the triangles of each shape (`std/tessellate`) | `tests/fuzz/stdparse.fern tiles` | the same, and each line, each ring and each triangle of a shape is in its points |
| `FuzzSelfHostStdICC` | the ICC profile reader of `std/icc`: the header, the tag table, the colorant tags, and the curves with a gamma, with samples and with parameters. A profile that the module reads also gives a table, and the table gives the levels of 96 colours | `tests/fuzz/stdparse.fern icc` | the same, and a profile with one channel or three, which is the count of its header. Each level of the table is within 1 of the level of the colour without the table |
| `FuzzSelfHostStdWireGuard` | two devices of `std/wireguard` with a bad network between them. The input is a script of events: packets, messages that come two times, late, changed, cut or not at all, bytes from a stranger, load, and time | `tests/fuzz/stdparse.fern wireguard` | the same. Each packet that comes out is one that the other device took, and it comes out one time. After the faults end, each device gets a packet in 300 seconds of the script |
| `FuzzSelfHostStdWireGuardConfig` | the reader of `wg-quick` files of `std/wireguard/config`, and a device from each file that it accepts | `tests/fuzz/stdparse.fern wireguard-config` | the same, and each address has a size that it permits |
| `FuzzSelfHostStdXML` | the XML parser of `std/xml` on the bytes of a document, with namespaces and without them: the encoding, the prolog, the entities of the internal subset and the tree. Also a write and a second read of each document that it accepts | `tests/fuzz/stdparse.fern xml` | the same, and the same document from the second read |
| `FuzzSelfHostStdHyphen` | the compiler of hyphenation patterns of `std/hyphen` and the breaks of a word. For an input of ASCII bytes, the breaks and each refusal are compared with a model in Go that looks for each part of the word in a map | `tests/fuzz/stdparse.fern hyphen` | the same |
| `FuzzSelfHostStdParagraph` | the line breaker of `std/paragraph`. A model in Go searches each pair of breaks with no list of active breaks. The pass, the least total of demerits and the glue of each line are compared with the model | `tests/fuzz/stdparse.fern paragraph` | the same |
| `FuzzSelfHostStdLinebreak` | the finder of line breaks of `std/linebreak`. A model in Go applies each rule of UAX #14 at each position, with no state. An input is text as it is, or a list of characters from each class. Each break and its type are compared with the model | `tests/fuzz/stdparse.fern linebreak` | the same |
| `FuzzSelfHostStdTypeset` | the typesetter of paragraphs of `std/typeset`, with a font of the tests. An input gives the width of the lines, the options and a text. A model in Go has the line break rules, the hyphenation patterns and the advances of the font. Each line must start where a line can end, no text can be lost, and the width and the count of the glyphs of each line are compared with the model. The reader also sets the text as a paragraph from right to left, and a second text in which some words have Hebrew letters and each script has its face. The direction must not change the lines or the glyphs of a line, each glyph must be in its line, and the glyphs must go from left to right. A third text has boxes, spaces after the characters and parts in which no line ends. No line must start in such a part, and a line with a box must be as high as the box | `tests/fuzz/stdparse.fern typeset` | the same |
| `FuzzSelfHostStdCSS` | the CSS parser of `std/css` on the bytes of a style sheet: the encoding, the rules, the declarations and the selectors. Also a second read of each selector and of each declaration from its text, the conditions of the `@media` and `@supports` rules, and the cascade of the style sheet for each element of a page. Also the longhand declarations of each declaration, with the colour and the length of each value, and the style of each element of the page | `tests/fuzz/stdparse.fern css` | the same, the same selector and declaration from the second read, and the declarations of the cascade with no index from the styler. A longhand declaration of a shorthand is not a shorthand, and no value is a colour and a length. The bytes of a value give the colour and the length that its tokens give. The style of an element has the value of the last declaration of its cascade |
| `FuzzSelfHostStdFlow` | the flow of `std/epub/flow` for a content document. The bytes before the first byte of 0 are the style sheet of the document, and the bytes after it are the document | `tests/fuzz/stdparse.fern flow` | the same. The runs are the parts of the text in their order, and the blocks have the runs in their order. Each place is in its list, and each length is a number. A column of a different width gives the same text |
| `FuzzSelfHostStdPage` | the pages of `std/epub/page` for a content document. The first byte gives the width of the page, and the second byte gives its height. The bytes after them are an input of `FuzzSelfHostStdFlow` | `tests/fuzz/stdparse.fern page` | the same. The rows are in the order of the blocks and of the lines, and only the first row of a page can end below the page. Each glyph has a face and a run that are in their lists. The place of each page is on that page. `shape_again` from a page of a different size gives the result of `shape` |
| `FuzzSelfHostStdSVG` | the painter of SVG drawings of `std/svg`. The input is an SVG file, and each `image` element gets an image of two pixels | `tests/fuzz/stdparse.fern svg` | the same. The picture has four bytes for each pixel, and no level is above the alpha of its pixel |

The verifier driver decodes the input bytes into ops.
The first two bytes choose the parameter and local counts.
Every later group of four bytes is one op: a kind up to 511, a small signed immediate, a width with its sign flag, and a callee name with a declaration index.
Unknown kinds and unknown callees are part of the input space, because the verifiers must refuse them.

The package readers take the bytes an attacker controls when a program depends on a package: the manifest and lock of a dependency, the index a manifest names, and the archive the index points at.
Each reader refuses a malformed input with a message, so the one accepted outcome is exit 0 with the reader's summary.
The archive target unpacks into a directory of its own under the input's directory. Its seeds carry an entry that escapes the package directory, a long name and a truncated archive.

A package can ship `.fern.md` modules, so the literate reader takes attacker bytes too.
The tangle target runs four readers over one document and prints their counts.
They are the chunk grammar, the tangle of the root chunk, the tangle of the file roots and the unused-chunk lint.
The weave target writes the document as text and as HTML.

The seeds carry an undefined reference, two chunks that reference each other, and a chunk that references itself.
They also carry an escaped reference, an unterminated fence, an empty chunk name and a `file=` path that leaves the package directory.
Two more hold bytes that are not UTF-8 and a root chunk of three thousand references.

The stdlib targets feed the parsers that a server runs on the bytes of its peers.
The shipped CLI builds `tests/fuzz/stdparse.fern`, so they fuzz the standard library as this tree compiles it.
The pinned stage0 cannot build that program, because `std/http` reaches `std/http/qpack` through `std/platform` and `std/fetch`.
The HPACK target decodes the input as two blocks on one decoder, so the second block reads the dynamic table that the first block filled.
The HTTP seeds carry a request with both a length and a chunked body, two length fields and a negative length.
They also carry a chunk size of sixteen hex digits, a folded header line and a NUL in a header value.

The HTTP/2 seeds carry a HEADERS frame with its CONTINUATION, and a CONTINUATION with no HEADERS before it.
They also carry a zero window increment, DATA on stream 0, a pad longer than its frame and a stream that depends on itself.
One seed opens and resets a thousand streams at once.
The first byte of a QPACK input gives the length of the encoder-stream bytes, and the rest is one header section on stream 0.

The QUIC seeds start from a client Initial packet that the test seals from RFC 9001 with Go's own HKDF, AES-GCM and AES.
The packet reader opens that packet, which checks the two implementations against each other.
Other seeds carry two coalesced Initial packets, a flipped tag byte and a truncated packet.
They also carry a version negotiation packet, a Retry packet, a connection ID of 21 bytes and a length past the datagram.

The frame seeds carry ACK frames with ranges and with an ECN count, and CRYPTO and STREAM frames.
They also carry a stream offset at the varint limit and a connection ID of 21 bytes.
Two more carry a close reason that is not UTF-8 and an unknown frame type.

The TLS seeds come from Go's `crypto/tls` and `crypto/x509`, so the Fern readers start from bytes that a different implementation wrote.
The test runs a Go client against a Go server over loopback TCP and records the ClientHello and the reply of the server.
The certificate seeds are self-signed certificates for `example.com` with ECDSA P-256, Ed25519 and RSA 2048 keys, and a PEM bundle of the three.

`TestSelfHostStdTLSAgainstGo` runs the readers on those bytes and checks the result.
Each Go certificate must parse and verify as its own root.
An expired certificate and a certificate for a different name must parse, but they must not verify.
The Go ClientHello must decode with no refused extension, and a server handshake must reach its request for a signature.

A client handshake must refuse the reply that Go's server wrote for a different client.
The test also sends the ClientHello of the Fern client to a Go server.
The client must read the reply of that server to the end, verify the chain and connect.

The server reader answers a request for a signature with zeros, so a hostile input can reach the next state.

Other TLS seeds carry a ClientHello for TLS 1.2 and a ChangeCipherSpec record before the ClientHello.
They also carry a message length past its record, a record over the size limit and an unknown content type.
The client seeds start from the reply of a Go server to the ClientHello of the Fern client.
The keys of that reply agree, so the flight decrypts.
They also carry a HelloRetryRequest from a Go server that accepts only P-256.

The certificate seeds carry a name of 250 bytes, a truncated certificate and a byte after the certificate.
They also carry PEM text that is not base64 and a DER length of four bytes.

The decoder targets have an oracle as well as the budgets.
Each decoder has an output limit of 1 MiB.
The DEFLATE, gzip and zlib targets decode every input with Go's `compress` packages too.
When both accept the input, the length and the CRC-32 of the two outputs must be the same.
When one accepts the input, the other must accept it too, unless the Go output passes the limit.

The gzip oracle refuses a member header with a reserved flag bit, as RFC 1952 requires and Go's `compress/gzip` does not.
Go reads the name and the comment of a header into a buffer of 512 bytes, and RFC 1952 sets no limit. So the oracle does not judge a member with a longer name or comment.

Go has no zstd or Brotli decoder, so those targets compress each input with the Fern compressor and decode it back.

The DEFLATE, gzip and zlib seeds are text, random bytes, runs and an empty input, written by Go at four levels.
Each seed also has three damaged copies: the last byte flipped, the stream cut in half, and a byte after the end.
Other seeds carry stored blocks with a good and a bad length check, two gzip members, a zlib preset dictionary and bad headers.
The zstd and Brotli seeds are the frames of the codec tests, their damaged copies, and plain inputs for the round trip.

The DNS seeds are queries and replies with compressed names, A, AAAA, CNAME, PTR, SOA and OPT records, and a pointer that points forward.
They also carry a pointer past the message, a label of 64 bytes and more questions than the message holds.
One more seed carries a record shorter than its length.
The protobuf seeds carry each wire type, nested messages, a varint at its limit and a length past the input.
They also carry the group wire types, an unknown wire type and a field number of 0.

The JPEG seeds are files that Go's encoder wrote at three qualities, the Pillow files of `tests/stdlib/image_vectors.fern` and damaged copies.
Other seeds carry a frame of 65535 by 65535 pixels, a lossless frame and a file with no frame.
`TestSelfHostStdJPEGAgainstGo` requires the dimensions that Go reads for each Go and Pillow file.

The PNG seeds are files that Go's encoder wrote, and damaged copies. There is one file for each color type at 8 and at 16 bits, and one with a palette.
`TestSelfHostStdPNGAgainstGo` requires the dimensions and the pixels that Go reads for each Go file.

The GIF seeds are an image and an animation that Go's encoder wrote, damaged copies, and the small files of `tests/stdlib/gif_vectors.fern`.
Go keeps the disposal method of a frame for the frames after it. The decoder gives a frame with no graphic control extension the disposal method 0, and the comparison does the same.
`TestSelfHostStdGIFAgainstGo` requires the canvases that Go reads for each Go file and for each vector that Go accepts.
The JBIG2 seeds are the small cases of `tests/stdlib/jbig2_vectors.fern` and damaged copies.
One seed has its page information in the shared segments, and one seed has its symbol dictionary there.
`TestSelfHostStdJBIG2Seeds` requires the page of each case, or the error of a case of data that is not valid. PDFium reads the same page from each case that a PDF file can hold.
The JPEG 2000 seeds are the cases of `tests/stdlib/jpeg2000_vectors.fern` and damaged copies. Each case is from a picture that OpenJPEG encoded.
`TestSelfHostStdJPEG2000Seeds` requires an image of the size of each case, and the samples of each case with the 5/3 transform.

The JPEG XL seeds are the cases of `tests/stdlib/jxl_vectors.fern` and damaged copies. `cjxl` and `scripts/gen-jxl-vectors.py` made the files.
`TestSelfHostStdJXLSeeds` requires a picture of the size of each case.

The seeds of the map tiles are a small archive, a tile with one line, and damaged copies. The packages `pmtiles` and `mapbox-vector-tile` of Python made the archive.
The ICC seeds are the profiles of `tests/stdlib/icc_vectors.fern` and damaged copies. `scripts/gen-icc-vectors.py` writes each profile.
`TestSelfHostStdICCSeeds` requires the count of channels of each profile that the module reads, and a refusal of each other profile.

The WireGuard seeds are scripts: a session, two devices that start at the same time, a change, a cut, a cookie, an old session and a stranger.
`TestSelfHostStdWireGuardSeeds` makes the same demands of each script as the target, and it reads a whole `wg-quick` file.

Every input runs in a child process under two budgets, 20 seconds of wall time and 512 MiB of resident memory.
A hang, a signal or a budget breach fails the input whatever the exit status.
An input that passes the wall time runs one more time, unless it reads a stdin stream.
Only two timeouts are a hang, because a stalled host also causes one timeout.
An input over 64 KiB is skipped.
The seeds are in each target's `f.Add` list. They include a window of a real image around its manifest, a manifest line without its newline, and the magic repeated. They also include the compiler's own emitted text for a small program, malformed directives, and empty input.

## Results on this host

Host: Linux 6.18.44-fc-v165, Intel(R) Xeon(R) Processor @ 2.80GHz, Go go1.27.3.
Each target ran 45 seconds after its seeds passed.

| Target | Executions | New inputs kept | Findings |
|---|---|---|---|
| `FuzzSelfHostManifest` | 33105 | 2 | none |
| `FuzzSelfHostIRVerify` | 22414 | 0 | none |
| `FuzzSelfHostX86Assembler` | 18168 | 2 | none |
| `FuzzSelfHostArm64Assembler` | 39065 | 3 | none |

The image targets ran 45 seconds each on 2026-11-09, after their seeds passed and after the four faults below were fixed.
Host: Linux 6.18.44-fc-v310, Intel Xeon 2.10GHz, 4 cores, Go go1.27.3.

| Target | Executions | New inputs kept | Findings |
|---|---|---|---|
| `FuzzSelfHostX86Image` | 42302 | 10 | none after the fixes |
| `FuzzSelfHostArm64Image` | 39511 | 2 | none after the fixes |

The package readers ran 45 seconds each on 2026-11-08 on the same kind of host, after their seeds passed.

| Target | Executions | New inputs kept | Findings |
|---|---|---|---|
| `FuzzSelfHostToml` | 33497 | 1 | none |
| `FuzzSelfHostLock` | 31774 | 1 | none |
| `FuzzSelfHostIndex` | 31382 | 0 | none |
| `FuzzSelfHostArchive` | 56102 | 2 | none |

The literate readers ran 45 seconds each on 2026-11-08 on the same kind of host, after their seeds passed.

| Target | Executions | New inputs kept | Findings |
|---|---|---|---|
| `FuzzSelfHostTangle` | 73799 | 0 | none |
| `FuzzSelfHostWeave` | 53269 | 1 | none |

The stdlib parsers ran 45 seconds each on 2026-11-08 on the same kind of host, after their seeds passed.

| Target | Executions | New inputs kept | Findings |
|---|---|---|---|
| `FuzzSelfHostStdHTTP` | 48180 | 2 | none |
| `FuzzSelfHostStdHPACK` | 48783 | 2 | none |
| `FuzzSelfHostStdJSON` | 50608 | 1 | none |
| `FuzzSelfHostStdURL` | 53437 | 1 | none |
| `FuzzSelfHostStdUTF8` | 66151 | 43 | none |
| `FuzzSelfHostStdH2` | 47447 | 1 | none |
| `FuzzSelfHostStdQPACK` | 46110 | 1 | none |
| `FuzzSelfHostStdQUIC` | 65431 | 4 | none |
| `FuzzSelfHostStdQUICFrames` | 57205 | 1 | none |
| `FuzzSelfHostStdTLS` | 45705 | 0 | none |
| `FuzzSelfHostStdTLSServer` | 48819 | 3 | none |
| `FuzzSelfHostStdTLSClient` | 47367 | 4 | none |
| `FuzzSelfHostStdX509` | 57720 | 0 | none |
| `FuzzSelfHostStdInflate` | 48612 | 23 | none |
| `FuzzSelfHostStdGunzip` | 30298 | 11 | none |
| `FuzzSelfHostStdZlib` | 17732 | 15 | none |
| `FuzzSelfHostStdZstd` | 23013 | 1 | none |
| `FuzzSelfHostStdBrotli` | 43762 | 2 | none |
| `FuzzSelfHostStdDNS` | 57088 | 2 | none |
| `FuzzSelfHostStdProtobuf` | 53336 | 1 | none |
| `FuzzSelfHostStdJPEG` | 10861 | 1 | three, fixed in this change |
| `FuzzSelfHostStdPNG` | 19755 in 150 s (2026-12-22) | 0 | none |
| `FuzzSelfHostStdGIF` | 78931 in 150 s (2026-12-30) | 0 | none |
| `FuzzSelfHostStdELF` | 5382 in 180 s (2026-11-14) | 5 | none by the target. One by the review of the loader, fixed in the same change |
| `FuzzSelfHostStdCpio` | 17466 in 120 s (2026-11-14) | 1 | none |
| `FuzzSelfHostStdClassFile` | 16916 in 120 s (2026-11-14) | 1 | none |
| `FuzzSelfHostStdFdt` | 17377 in 120 s (2026-11-14) | 1 | none |
| `FuzzSelfHostStdTrueType` | 31047 in 150 s (2026-11-14), on the repairs of main. 84675 in 330 s (2026-12-27), with the check of the prepared shaper | 2 | four, which `31960636` on main repairs. Two in the prepared shaper, fixed in the change that added the check |
| `FuzzSelfHostStdTZif` | 18543 in 120 s (2026-11-14) | 1 | none |
| `FuzzSelfHostStdCSV` | 25172 in 150 s (2026-11-14), after the repair | 1 | one, fixed in this change |
| `FuzzSelfHostStdBzip2` | 4622 in 90 s (2026-11-15), after the repair | 9 | one by the probe that came before the target, fixed in this change |
| `FuzzSelfHostStdLz4` | 10834 in 90 s (2026-11-15), after the repair | 0 | one by the same probe, fixed in this change |
| `FuzzSelfHostStdLzw` | 12103 in 90 s (2026-11-15) | 1 | none |
| `FuzzSelfHostStdXz` | 11669 in 90 s (2026-11-15) | 0 | none |
| `FuzzSelfHostStdLzma` | 11512 in 90 s (2026-11-15) | 0 | none by the target. One by the review of the decoder, fixed in this change |
| `FuzzSelfHostStdZip` | 11926 in 90 s (2026-11-15), and 37516 in 90 s with the write and the second read (2026-12-27) | 2 | none |
| `FuzzSelfHostStdPDF` | 161962 in 150 s (2026-12-30) | 0 | none by the target. Hostile files made by hand found two slow paths, fixed in this change |
| `FuzzSelfHostStdPDFRender` | 351034 in 600 s (2026-12-29), and 5360 in 150 s of the coverage-guided loop. 65316 in 150 s with the section of the first page (2026-12-30) | 1 | one by the nightly run of 2026-12-30 (#21771): `vector.fill` stopped with an index out of range. A cut at a side of a mask left an edge with no height at the last row. Hostile files made by hand found #21687: the budget of a page did not limit its time. `scripts/bench-pdf-budget` makes such files |
| `FuzzSelfHostStdJBIG2` | 59921 in 150 s (2026-12-30) | 1 | one, fixed in the change that added the target: a region of 0 by 2147472407 pixels ran for more than 20 seconds |
| `FuzzSelfHostStdJPEG2000` | 55087 in 150 s (2026-12-30) | 2 | none by the target. Changed copies of test images, made before the target, found two: a header of a very large image stopped the program with an allocation, and a level of no width read outside an array. Both are fixed in the change that added the target |
| `FuzzSelfHostStdJXL` | 28097 in 111 s of the coverage-guided loop (2026-12-31) | 2 | none by the target. About 900000 damaged copies of small files, made before the target, found faults of two kinds: a map of contexts read with codes that were not valid, and a frame with small color channels read past the end of a channel. All are fixed in the change that added the target |
| `FuzzSelfHostStdTiles` | 66415 in 150 s (2026-12-31) | 0 | none by the target. The review of the change found two inputs that stopped `tessellate.fill`: a hole with no point, and a ring with coordinates near 2^31. Both are seeds now |
| `FuzzSelfHostStdICC` | 26531 in 150 s (2026-12-30) | 3 | none |
| `FuzzSelfHostStdWireGuard` | 15961 scripts of a random generator in 240 s on three cores, and 441 in 150 s of the coverage-guided loop (2027-01-01) | 9 | one, fixed in the change that added the target: a device dropped data that came near the end of the 90 seconds of a handshake with no answer. That data now has 90 seconds of its own |
| `FuzzSelfHostStdWireGuardConfig` | 6623 in 150 s of the coverage-guided loop (2027-01-01) | 52 | none |
| `FuzzSelfHostStdXML` | 45756 in 90 s (2026-12-27), and 11099 in 150 s of the coverage-guided loop | 0 | none by the target. The test of the module found a method that read outside the tape for a very large node number, fixed in this change |
| `FuzzSelfHostStdEPUB` | 29623 in 90 s (2026-12-27), and 7320 in 150 s of the coverage-guided loop | 1 | none |
| `FuzzSelfHostStdWOFF` | 46776 in 90 s (2026-12-27), and 9709 in 150 s of the coverage-guided loop | 0 | none by the target. The review of the decoder found three limit checks that came too late, fixed in this change |
| `FuzzSelfHostStdHyphen` | 50543 in 90 s (2026-12-27), and 9929 in 150 s of the coverage-guided loop | 0 | none |
| `FuzzSelfHostStdParagraph` | 49126 in 90 s (2026-12-27), and 9861 in 150 s of the coverage-guided loop | 0 | none |
| `FuzzSelfHostStdLinebreak` | 48721 in 90 s (2026-12-27), and 8022 in 150 s of the coverage-guided loop | 0 | none |
| `FuzzSelfHostStdTypeset` | 66281 in 240 s of the coverage-guided loop (2026-12-27) | 0 | none |
| `FuzzSelfHostStdCSS` | 36391 in 90 s, 42391 in 90 s with the values (2026-12-27), and 45059 in 90 s with the style pass (2026-12-28) | 1 | one by the nightly run of 2026-12-30 (#21771), fixed in the change that added the entry: a value that ends with a backslash before a line end did not read again before `!important`. The fuzz case of the test of the module found a token of no length for a NUL byte in a name |
| `FuzzSelfHostStdFlow` | 29482 in 60 s (2026-12-28) | 0 | none by the target. `TestSelfHostStdFlowCost` found a hash of the styles that gave one key to each number above 30000, fixed in this change |
| `FuzzSelfHostStdPage` | 28384 in 60 s (2026-12-28) | 0 | none by the target. `TestSelfHostStdPageCost` found three costs that were not in proportion to the size: the line breaker for very small letters, a copy of the text of a paragraph for each run (#21491), and a `page_at` that read each row of a block. The three are fixed in this change. The hardened run of the test found a buffer that the module did not free |
| `FuzzSelfHostStdSVG` | 55301 in 120 s of the coverage-guided loop (2026-12-31) | 0 | none by the target. `TestSelfHostStdSVGCost` found two parts of the work with no limit: the box of the content of a `use` element, and the stops of a gradient. The two are fixed in this change |

An abort with a cause is an accepted outcome for the assemblers. They consume the compiler's own output, and a bounds abort on foreign text is the language's defined trap.
The run logs are in the pull request.

## Findings

The TrueType target found four faults of the font reader: a bounds trap in the reader of a GPOS feature list, a bitmap of 1.5 GB for a font with 1 unit to the em, contour end points that go down, and a composite glyph with many parts at each of its 8 levels.
Commit `31960636` on main found the same four faults in a review of the module, and its repairs are the ones in the tree. `kern_lookups` reads through the checked byte reader. `render` gives an empty bitmap for a box above 16777216 pixels. `simple` gives no outline for end points that do not rise. One glyph read 4096 glyphs at the most.
The target confirms those repairs. Its two inputs are in `testdata/fuzz/FuzzSelfHostStdTrueType/`: the second one took 1491020 KB before the repairs, and it takes 13032 KB after them. `tests/stdlib/truetype_test.fern` has a font with a feature count of 65535 and a font with 1 unit to the em.

The nightly run of the TrueType target then gave a font of 65536 bytes that ran for more than 20 seconds (#20175). The repair did not have the input of that run. The mutations of that run, on the same seeds, gave such a font again. Its character map of format 12 has a count of 1488453640 groups. The binary search added two group numbers, the sum went past 32 bits, and the search did not end. `groups_glyph` now limits the count to the groups that the font has room for.

A review of the module found more fonts of 64 KiB or less with no practical limit on their work. The outline of a glyph now reads 65536 points at the most, in place of 4096 glyphs. The tuples of `gvar` take points from the same limit. A bitmap is empty when its lines cross more than 4194304 cells. The paints of a color glyph visit 67108864 cells at the most. `parse` reads 35000 lookup indexes and 35000 subtables of the kern features at the most.

A run of the target on those fonts then gave a color glyph of 2508 bytes that took 1.2 GB. The bitmap of a color glyph now holds 2097152 pixels at the most. A paint that holds a layer for its child takes more of the 64 levels of nesting. The inputs are in `testdata/fuzz/FuzzSelfHostStdTrueType/`. `tests/stdlib/truetype_test.fern` has a font for each limit but the limit of the paints.

The target then got a check: a prepared shaper of `std/shape` must give the run of `shape.shape` for each font. It found two fonts above the memory budget in ten seconds. A corpus font with 4721 lookups in `ccmp` took 1266 MB, because the facts of prepared lookups had no bound. The lookups of one stage now share 4096 subtables with facts.

A font of 284 bytes took 2 GB, because the table of consonants of the Indic shaper grew to the largest glyph. A character map of format 12 can give the glyph 2000000000. The table now holds glyphs of 16 bits only. `tests/stdlib/shape_test.fern` has a lookup with 5000 subtables, `tests/stdlib/truetype_test.fern` has the glyph, and the second font is in `testdata/fuzz/FuzzSelfHostStdTrueType/`.

The CSV target found one document that changes after a write and a second read: one carriage return.
`parse` gives one record of one empty field for it. `serialize` wrote that record as an empty line, and `parse` takes an empty line at the end of a document for no record.
So the last record of a document was lost when it had one empty field. `serialize` now writes such a record as a pair of quotes. `tests/stdlib/csv_test.fern` has the case, and the input is in `testdata/fuzz/FuzzSelfHostStdCSV/`.

The archive decoders had no target. A probe that changed bytes of valid streams found two faults before the targets were written.
Each one stopped the program with a bounds trap.

In `std/bzip2`, a selector could name the Huffman table after the last one. The decoder accepted a run of as many 1 bits as the block has tables.
It now refuses that run, as the bzip2 tool does.

In `std/lz4`, a block can give its size as 2 GiB less one. The sum of that size and an offset wrapped, so the check that the block is inside the input passed.
The check now subtracts. A count of literals or of a copy that wraps is refused too.

The review of `std/xz` found one more. A `.lzma` header gives the size in 64 bits, and the decoder kept the low 32.
A size of 4 GiB and 3 bytes gave 3 bytes as the whole file. A size that an array cannot hold now ends at the end of the data.

The four modules had no output limit, so a stream of 49 bytes gave 3 MB.
Each one now has forms with the suffix `_with_limit` and the error `OutputLimit`, and the targets run under them.
`TestSelfHostStdArchiveLimits` pins the limit of each decoder. `tests/stdlib/compress_test.fern` has the three streams and the limits.

Go's `compress/bzip2` accepts some streams that the bzip2 tool refuses. The bzip2 target thus compares the streams that Fern accepts, and no refusal.

The review for the ELF target found one fault in `std/user_process`, the one program that loads an image through `std/elf`.
A load segment with more bytes in the file than in memory passed the range check of the loader, which uses the memory size. The loader then mapped and wrote the pages of the file bytes beyond that range.
`Segment.bytes` now refuses such a load segment, so the loader refuses the image. `tests/stdlib/elf_test.fern` has the case, and the target has three seeds for it.

The JPEG target found three ways that a hostile file stopped the decoder with a bounds trap.
Each is fixed in `std/jpeg`, and each has a test in `tests/stdlib/jpeg_test.fern` and a seed in `testdata/fuzz/FuzzSelfHostStdJPEG/`.

- A frame of 65535 by 65535 pixels. The block counts of the frame passed the range of an i32, so the coefficient buffer was too small. The decoder now counts the coefficients as i64 and refuses a frame of more pixels than its limit with `Unsupported`, before it allocates. `decode_image_limit` takes the limit.
- A segment shorter than its fields. A frame of length 0 read its fields past the end of the file. Each segment now checks its length: the frame, the quantization tables, the restart interval and the scan header. A second frame is `Corrupt`, because the coefficients were sized for the first.
- A scan that uses a Huffman table that the file does not define. The decoder read the empty table. It now decodes such a scan as corrupt data, as the module contract says for other corrupt data.

The image targets found four faults in the last step of a native compile.
They found three on their seeds and one in their first 6 seconds of fuzzing.
Each is fixed in `compiler/elfimage.fern` or `compiler/elf.fern`, and `TestSelfHostImageOfCompiledProgram` or a layout test checks it.

- The relro step stopped the compiler with exit 3 when a relocating image had no relro symbols. Text compiled without `-pie` and linked as a `-pie` image reached it. The step now refuses the image through the linker, with the same cause line, as the linker refuses its other faults.
- An arm64 image of text with no `_start` took the start of the code as its entry. With no code, the entry was past the code. The arm64 linker now refuses such an image, as the x86-64 linker does.
- On both ISAs, an image of text with a `_start` label and no instruction after it entered at the end of the code. The minimised input is `.text\n_start:`. Both linkers now refuse an image with no code at `_start`, and `testdata/fuzz/FuzzSelfHostX86Image/` and `testdata/fuzz/FuzzSelfHostArm64Image/` keep the inputs.
- The `PT_GNU_RELRO` header of a `-pie` executable and of a shared object gave its memory size as its file size. Its file range then ended past the end of the file. The file size is now the part of the range that the file holds. `TestSelfHostImagePermissions` and `TestSharedObjectLayout` check that each segment lies inside the file.

## Coverage feedback for the readers

Go's fuzzer steers by the coverage of the Go test binary.
It cannot see into the Fern process that reads each input, so it mutates the readers blind.
`TestSelfHostReaderCoverageGuidedFuzz` in `internal/testing/e2ecompiler/self_host_fuzz_cover_test.go` steers them by the coverage of that process.
It builds the program of each reader with `fern -cover`, and each run writes its counters to stderr at exit.
The loop keeps each input that reaches a counter that no earlier input reached.

The loop takes sixty-eight readers: the fifty-six of `tests/fuzz/stdparse.fern`, and the readers of five drivers in `compiler/drivers/`.
The drivers read build manifests, packages, literate documents, op streams and assembly text.
The image modes of `asm_fuzz_run.fern` write their images beside the input, so the check can read them.
The counters of a program cover the modules that it imports.

| Program | Readers | Counters |
|---|---|---|
| `tests/fuzz/stdparse.fern` | 21 | 56,362 |
| `compiler/drivers/manifest_fuzz_run.fern` | 1 | 10,080 |
| `compiler/drivers/pkg_fuzz_run.fern` | 4 | 16,969 |
| `compiler/drivers/literate_fuzz_run.fern` | 2 | 13,581 |
| `compiler/drivers/irverify_fuzz_run.fern` | 1 | 15,646 |
| `compiler/drivers/asm_fuzz_run.fern` | 4 | 32,837 |

`readerTargets` holds the program, the seeds and the check of each reader.
The Go target and the loop use the same seeds, the same budgets and the same oracle.
The loop writes a failing input to `testdata/fuzz/<Target>/` in the format of Go's fuzzer, so the Go target replays it on each pull request.
`FERN_READER_COVER_FUZZ_TIME` is the budget of each reader, and `FERN_READER_COVER_FUZZ_CORPUS` keeps the corpus of each reader between runs.

```sh
FERN_READER_COVER_FUZZ=1 FERN_READER_COVER_FUZZ_TIME=5m go test -run '^TestSelfHostReaderCoverageGuidedFuzz$/^FuzzSelfHostStdJSON$' ./internal/testing/e2ecompiler
```

`TestSelfHostReaderCoverageBeatsBlind` runs the loop twice from the seeds `""` and `"0"`, with the same random streams.
One arm keeps each input that reaches a new counter, and the other arm keeps none.
Summed over two streams of 600 runs, the arm with feedback must reach more counters.
From the readers' own seeds, 300 runs of each arm reached the same counters to within 4%, so the test uses the almost empty seeds.

| Reader | Program | Feedback, counters | Blind, counters |
|---|---|---|---|
| DEFLATE | `stdparse.fern` | 1201 | 823 |
| URL | `stdparse.fern` | 1537 | 1324 |
| protobuf | `stdparse.fern` | 536 | 509 |
| index | `pkg_fuzz_run.fern` | 524 | 427 |
| tangle | `literate_fuzz_run.fern` | 498 | 399 |
| verify | `irverify_fuzz_run.fern` | 2373 | 2129 |
| x86 | `asm_fuzz_run.fern` | 1789 | 1703 |

A run of `stdparse.fern` costs about 45 ms, and most of that time is the report.
A run of a driver costs about 15 ms.
An abort ends a program before it writes its report, so an aborted run of an assembler adds no counters.
In the CI run of 2026-11-09, each of the other thirty-two readers kept new inputs in 5 seconds from its seeds.
No run found a fault.
The `utf8` reader kept 12 new inputs in 20 seconds on the host.

## Crash triage

`go test -fuzz` minimises a failing input and writes it under `internal/testing/e2ecompiler/testdata/fuzz/<Target>/`.
Commit that file with the fix, so the per-PR run replays it.
The failure message names the budget that broke, the signal, or the exit status and the output.
A hang names the budget, and a budget breach names the resident size.

## In CI

`fuzz-diff.yml` runs the sixty-eight targets for 30 seconds each on the x86-64 runner, from the committed seeds, after the differential targets.
The drivers run natively, so the arm64 runner does not run them.
The `fuzz` job of `nightly-fuzz.yml` runs each of the sixty-eight targets on the x86-64 runner for 20 minutes.
Each target starts from a cached corpus that grows from night to night.
`fuzz-diff.yml` also runs the coverage-guided loop of the sixty-eight readers for 5 seconds each, after `TestSelfHostReaderCoverageBeatsBlind`.
Each nightly row of a reader then runs that loop for 15 minutes from its own cached corpus.

## Limits

- The manifest target reads through `compiler/imagemanifest.fern`, which `fern -manifest` also calls. `TestSelfHostManifestRefusal` and `TestSelfHostProfiles` test the CLI around that reader.
- The memory budget is a resident-size ceiling on the child, not a per-allocation count.
- The compiler reads no object file or archive from outside. So the image targets reach the linker and the ELF writer only through the assemblers. A fault that the assemblers refuse before the link stays out of reach.

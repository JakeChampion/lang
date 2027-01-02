# Adversarial security regression suite

Status: [reference] index for [SEC-047](https://github.com/JakeChampion/lang/issues/13549).
Parent: [security epic](https://github.com/JakeChampion/lang/issues/13502).
Gate: `TestAdversarialSuiteIndexNamesLiveTests` fails when a test, a fuzz target or a case this file names does not exist.

## Rule

Every row pairs an attack-shaped input with the outcome the program must have.
The outcome is a refusal with a documented diagnostic, an abort with a documented cause, or a signal the test expects.
Every negative test has a control that passes the same path with a valid input.
A test that cannot run on a host logs the reason and reports the claim as unverified.
It never reports a pass for a check it did not run.

The "Hosts" column names where the test executes.
`x86` is the native x86-64 host, `arm64` is QEMU user mode, and `wasm` is wasmtime.
QEMU establishes emulated behaviour only.

## Bounds and arithmetic

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| Index past the length, below zero, or made negative by wrapped arithmetic | `conformance/cases/oob_index_wrapped`, `conformance/cases/oob_index_below_guard`, `conformance/cases/oob_index_wrapped_guard`, `conformance/cases/oob_write_wrapped_index` | abort, exit 134 | interp, x86, arm64 |
| Slice bounds past the view, a negative start, or a wrapped end | `conformance/cases/oob_slice_negative_start`, `conformance/cases/oob_slice_wrapped_end`, `conformance/cases/oob_view_index_past_view` | abort, exit 134 | interp, x86, arm64 |
| A loop guard that proves nothing about the index | `conformance/cases/oob_loop_guard_past_length` | abort, exit 134 | interp, x86, arm64 |
| Index arithmetic that a wrapped product makes in range | `conformance/cases/index_wrapped_product_rejected` | the check reads the value | every engine |
| Bounds elision that must not remove a needed check | `TestSelfHostBoundsElideIRX86_64`, `TestSelfHostBoundsElideIRArm64`, `TestSelfHostBoundsElideIRWasm`, `TestX86_64BoundsElisionCorrect`, `TestArm64BoundsElisionCorrect`, `TestWASMBoundsElisionCorrect` | the kept check aborts | x86, arm64, wasm |
| A capacity above 2^28 words or a length past the string ceiling | `TestSelfHostArrayCeiling`, `TestSelfHostConcatPastLengthCeilingAborts`, `TestRepeatPastLengthCeilingAborts`, `TestAllocSizeOverflowAborts`, `TestArrayGrowSizeOverflowAborts` | abort with the allocation size cause | x86, arm64 |
| An allocation whose size wraps the heap pointer | `TestSelfHostAllocRefusesWrappedBump` | abort with the allocation size cause | x86, arm64 |
| A product of shape dimensions that overflows | `TestSelfHostOuterMulOverflow`, `TestOuterMulRejectsOverflowBeforeAllocation`, `TestSelfHostNdarrayProductShapeOverflow` | refusal before the allocation | x86, arm64, wasm |

## Memory lifetime

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| A read through a released box | `TestX86_64SanitizeUseAfterFreeReported`, `TestArm64SanitizeUseAfterFreeReported`, `TestX86_64SanitizeMapHandleUseAfterFree`, `TestArm64SanitizeMapHandleUseAfterFree` | `-sanitize` report, exit 134 | x86, arm64 |
| A second release of one box | `TestX86_64SanitizeDoubleFreeReported`, `TestArm64SanitizeDoubleFreeReported`, `TestSelfHostDoubleFreeSilentWithoutSanitizeX86_64` | `-sanitize` report; the release build counts and continues | x86, arm64 |
| A released block reused before the sanitizer can see it | `TestX86_64SanitizeQuarantinesFreedBlocks`, `TestArm64SanitizeQuarantinesFreedBlocks`, `TestSelfHostSanitizeBoxFreeIsQuarantined`, `TestSelfHostUafQuarantineAsmContractX86_64`, `TestSelfHostUafQuarantineAsmContractArm64`, `TestSelfHostSanitizeQuarantineGrowth` | the block stays quarantined; the growth is pinned | x86, arm64 |
| A raw write into the payload of a released block | `TestSelfHostQuarantinePolicy` | `fern-sanitizer: write-after-free`, exit 124 under `-sanitize` | x86, arm64 |
| A raw write past the end of a raw block | `TestSelfHostQuarantinePolicy` | `fern-sanitizer: heap-buffer-overflow` at the block's free, exit 124 under `-sanitize` | x86, arm64 |
| A raw write past the end of a typed box | `TestSanitizeTypedBoxOverflowReported` | `fern-sanitizer: heap-buffer-overflow` at the box's release, exit 124 under `-sanitize` | x86, arm64 |
| A raw read through a dangling pointer | `TestSelfHostQuarantinePolicy` | the poison pattern, not the stale bytes, under `-sanitize` | x86, arm64 |
| A raw free of an address outside the arena | `TestSelfHostRawFreeOutsideHeap` | abort with the out-of-heap cause | x86, arm64 |
| A second raw free of one block after other frees of its class | `TestSelfHostRawDoubleFree` | abort with the double-free cause in every profile, for a small and a large class, with up to 200 frees between the two | x86, arm64 |
| A forged free list link in a released block | `TestSelfHostFreeListLinkForgery` | abort with the corrupt-link cause under `-harden`; the control recycles twelve blocks | x86, arm64 |
| A secret left in a released block | `TestSelfHostEraseZeroesStorage` | `crypto.erase` zeroes it; the control reads it back | x86, arm64 |
| Key material a primitive copied and released | `TestSelfHostPrimitivesEraseKeyMaterial` | no copy in the arena after the call; the planted control is found | x86, arm64 |
| A leak at exit | `TestX86_64SanitizeLeakVerdict`, `TestArm64SanitizeLeakVerdict`, `TestSelfHostWasmSanitizeLeakVerdict` | `-sanitize` verdict | x86, arm64, wasm |
| A handle closed twice or used after its close or transfer | `conformance/cases/diag_e051_handle_closed_twice`, `conformance/cases/diag_e051_handle_read_after_close`, `conformance/cases/diag_e051_handle_used_after_transfer` | `E051` | both checkers |
| A closure that consumes a captured owned value the caller uses later | `conformance/cases/diag_e050_closure_consumes_captured_owned` | `E050` | both checkers |

## Stack and control flow

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| Unbounded recursion into the guard | `TestSelfHostStackOverflow`, `TestArm64DarwinStackOverflow` | `fern: stack overflow`, exit 134 | x86, arm64, darwin |
| A frame larger than the guard | `TestSelfHostFrameProbes` | the probe loop reaches the guard; overflow report | x86, arm64 |
| A write past a frame box into the saved registers | `TestSelfHostStackCanary` | `fern: stack canary mismatch`, exit 134 under `-harden` | x86, arm64 |
| A forged function pointer | `TestSelfHostForwardEdgeCFI` | `fern: indirect call to an address that is not a function`, exit 134 under `-harden` | x86, arm64 |
| A function pointer forged to a function of another signature | `TestSelfHostForwardEdgeCFI` | `fern: indirect call to a function of another signature`, exit 134 under `-harden` | x86, arm64 |
| A branch to the middle of a function on a BTI core | `TestSelfHostHardenArm64` | `SIGILL`; unverified on a host without BTI | arm64 |
| An overwritten return address | `TestSelfHostShadowStack`, `TestSelfHostHardenArm64` | `SIGSEGV` where the shadow stack or PAC is active; the test logs unverified elsewhere | x86, arm64 |
| A corrupted frame pointer during a report, above the stack or looping on itself | `TestSelfHostAbortBacktraceCorruptFrame` | the walk stops; exit 134 with the cause | x86, arm64 |
| A startup call the kernel refuses | `TestSelfHostStackMapDenial`, `TestSelfHostStackGuardDenial`, `TestSelfHostSignalStackMapDenial`, `TestSelfHostSignalStackDenial`, `TestSelfHostFaultHandlerDenial` | the cause and exit 134 before `main` | x86, arm64 |

## Image and loader

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| A store into the program's own code | `TestSelfHostImagePermissions`, `TestSelfHostX86WXExecutable` | `SIGSEGV` on every variant | x86, arm64 |
| An entry point moved into the data segment | `TestSelfHostImagePermissions` | `SIGSEGV` | x86, arm64 |
| A shared object with a writable code segment or writable dynamic tables | `TestSharedObjectLayout` | the writer emits none; `PT_GNU_RELRO` covers the tables | x86, arm64 |
| An image at a fixed address | `TestSelfHostPIE` | `-pie` images load at a random base | x86, arm64 |
| A malformed image handed to the harness inspector | `scripts/test_security_smoke.py` | the inspector refuses before it reports a property | host |
| A malformed image handed to `fern -manifest` | `FuzzSelfHostManifest` | the fields, or the refusal naming the file | x86 |

## Hostile input to the toolchain

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| Hostile source text | `FuzzParse`, `FuzzCheck`, `FuzzSelfHostCompiler` | a diagnostic, never a signal, a trap or a hang | host, x86 |
| A hostile op stream | `FuzzSelfHostIRVerify` | a problem list from every verifier | x86 |
| Hostile assembly text | `FuzzSelfHostX86Assembler`, `FuzzSelfHostArm64Assembler` | a summary or an abort with a cause | x86 |
| A hostile `fern.toml`, `fern.lock` or registry index | `FuzzSelfHostToml`, `FuzzSelfHostLock`, `FuzzSelfHostIndex` | a summary or a refusal, never a signal or a hang | x86 |
| A hostile package archive | `FuzzSelfHostArchive` | a refusal or an unpack into the package directory alone, never a signal or a hang | x86 |
| A hostile `.fern.md` document | `FuzzSelfHostTangle`, `FuzzSelfHostWeave` | a tangle, a weave or a refusal, never a signal or a hang | x86 |
| A hostile HTTP/1 request, chunked body, HPACK block, JSON document or URL | `FuzzSelfHostStdHTTP`, `FuzzSelfHostStdHPACK`, `FuzzSelfHostStdJSON`, `FuzzSelfHostStdURL` | a parse or a refusal, never a signal or a hang | x86 |
| A hostile HTTP/2 frame sequence or QPACK encoder stream and header section | `FuzzSelfHostStdH2`, `FuzzSelfHostStdQPACK` | a frame, a connection or stream error, a decode or a refusal, never a signal or a hang | x86 |
| A hostile QUIC datagram or packet payload | `FuzzSelfHostStdQUIC`, `FuzzSelfHostStdQUICFrames` | a parse, an open, a refusal or a frame error, never a signal or a hang | x86 |
| A hostile TLS record, handshake message, server flight or certificate | `FuzzSelfHostStdTLS`, `FuzzSelfHostStdTLSServer`, `FuzzSelfHostStdTLSClient`, `FuzzSelfHostStdX509`, `TestSelfHostStdTLSAgainstGo` | a decode, a handshake step, a refusal with its alert, or a verification result, never a signal or a hang | x86 |
| A hostile DEFLATE, gzip, zlib, zstd or Brotli stream | `FuzzSelfHostStdInflate`, `FuzzSelfHostStdGunzip`, `FuzzSelfHostStdZlib`, `FuzzSelfHostStdZstd`, `FuzzSelfHostStdBrotli` | the output that Go's decoder gives, a refusal where Go refuses, or a round trip that gives the input back, never a signal or a hang | x86 |
| A hostile bzip2, LZ4, compress, xz or lzma stream, or ZIP archive | `FuzzSelfHostStdBzip2`, `FuzzSelfHostStdLz4`, `FuzzSelfHostStdLzw`, `FuzzSelfHostStdXz`, `FuzzSelfHostStdLzma`, `FuzzSelfHostStdZip`, `TestSelfHostStdArchiveReaderSeeds`, `TestSelfHostStdArchiveLimits` | the bytes up to the output limit, or a refusal, never a signal or a hang | x86 |
| A hostile DNS message, protobuf message, JPEG file, PNG file or GIF file | `FuzzSelfHostStdDNS`, `FuzzSelfHostStdProtobuf`, `FuzzSelfHostStdJPEG`, `TestSelfHostStdJPEGAgainstGo`, `FuzzSelfHostStdPNG`, `TestSelfHostStdPNGAgainstGo`, `FuzzSelfHostStdGIF`, `TestSelfHostStdGIFAgainstGo` | a decode, a refusal, a DNS round trip that gives the same message, or the dimensions and the pixels that Go reads, never a signal or a hang | x86 |
| A hostile ELF64 image given to `std/elf` | `FuzzSelfHostStdELF`, `TestSelfHostStdELFSeeds` | the fields and the segment bytes that the format rules give, or a refusal at the offset that they give, never a signal or a hang | x86 |
| A hostile cpio archive, class file, device tree, font, TZif file or CSV document | `FuzzSelfHostStdCpio`, `FuzzSelfHostStdClassFile`, `FuzzSelfHostStdFdt`, `FuzzSelfHostStdTrueType`, `FuzzSelfHostStdTZif`, `FuzzSelfHostStdCSV`, `TestSelfHostStdFileReaderSeeds` | a parse and each read behind it, or a refusal, never a signal or a hang | x86 |
| A hostile PDF file | `FuzzSelfHostStdPDF`, `TestSelfHostStdPDFReaderSeeds`, the hostile cases of `tests/stdlib/pdf_read_test.fern`, of `tests/stdlib/pdf_encrypted_test.fern` and of `tests/stdlib/pdf_text_test.fern` | the objects, the pages, the bytes of each stream up to the output limit and the text of each page up to its budget, or a refusal, never a signal or a hang | x86 |
| A hostile PDF file that the renderer paints | `FuzzSelfHostStdPDFRender`, `TestSelfHostStdPDFRenderSeeds`, the cases of a budget of `tests/stdlib/pdf_render_test.fern` and the case of the work of a mask of `tests/stdlib/vector_test.fern` | the outline and a picture of each page up to its budget, or a refusal, never a signal or a hang. Each kind of work uses the budget in proportion to its time | x86 |
| A hostile JBIG2 image | `FuzzSelfHostStdJBIG2`, `TestSelfHostStdJBIG2Seeds`, the errors and the cuts of `tests/stdlib/jbig2_test.fern` | a page under the limit of the caller, or a refusal, never a signal or a hang | x86 |
| A hostile ICC profile | `FuzzSelfHostStdICC`, `TestSelfHostStdICCSeeds`, the errors, the cuts and the changed bytes of `tests/stdlib/icc_test.fern` | a profile with one channel or three, or a refusal, never a signal or a hang | x86 |
| A hostile JPEG 2000 image | `FuzzSelfHostStdJPEG2000`, `TestSelfHostStdJPEG2000Seeds`, the errors, the limits and the cuts of `tests/stdlib/jpeg2000_test.fern` | an image under the limit of the caller, or a refusal, never a signal or a hang. The work stays in the budget that the limit gives | x86 |
| A hostile peer or network of a WireGuard tunnel | `FuzzSelfHostStdWireGuard`, `FuzzSelfHostStdWireGuardConfig`, `TestSelfHostStdWireGuardSeeds`, the damage, the replays and the strangers of `tests/stdlib/wireguard_test.fern` | each packet comes out one time and only from its peer, and the tunnel works again after the faults end | x86 |
| A hostile JPEG XL picture | `FuzzSelfHostStdJXL`, `TestSelfHostStdJXLSeeds`, the errors, the limits and the damaged files of `tests/stdlib/jxl_decode_test.fern` | a picture under the limit of the caller, or a refusal, never a signal or a hang | x86 |
| A hostile map archive or a hostile vector tile | `FuzzSelfHostStdTiles`, `TestSelfHostStdTilesSeeds`, the refusals and the damaged files of `tests/stdlib/pmtiles_test.fern` and `tests/stdlib/mvt_test.fern` | layers whose lines and rings are in their points, or a refusal, never a signal or a hang | x86 |
| A hostile WOFF file or WOFF2 file | `FuzzSelfHostStdWOFF`, `TestSelfHostStdArchiveReaderSeeds`, the refusals, the hostile files and the fuzz case of `tests/stdlib/woff_test.fern` | a font with a correct structure, or a refusal that names the offset, never a signal or a hang. The font stays under the limit of the caller. A WOFF file gives the same font as a decoder in Go | x86 |
| A hostile EPUB book | `FuzzSelfHostStdEPUB`, `TestSelfHostStdArchiveReaderSeeds`, the refusals, the hostile books and the fuzz case of `tests/stdlib/epub_test.fern` | the lists of the book, or a refusal that names the file, never a signal or a hang. Each file inflates under the limit of the caller. A reference never names a path outside the book. The depth of each file that `open` reads stays in its limit | x86 |
| A hostile content document | `FuzzSelfHostStdFlow`, `TestSelfHostStdFileReaderSeeds`, `TestSelfHostStdFlowCost`, the case of documents that are not trusted and the fuzz case of `tests/stdlib/epub_flow_test.fern` | the blocks of the document, never a signal or a hang. The runs are the parts of the text in their order, and the blocks have the runs in their order. Each length is a number. The width of the column does not change the text. The time is in proportion to the size of the document for blocks, runs, styles, links, spaces, list items and hidden elements |
| A hostile content document for the pages | `FuzzSelfHostStdPage`, `TestSelfHostStdFileReaderSeeds`, `TestSelfHostStdPageCost`, the case of hostile documents and the fuzz case of `tests/stdlib/epub_page_test.fern`, and those of `tests/stdlib/epub_fixed_test.fern` | the pages of the document, never a signal or a hang. The rows are in the order of the text, and only the first row of a page can end below the page. Each glyph has a face and a run. A second shaping for a different page gives the result of a first one. A page with a fixed layout has each row and each box one time in the order to draw them. The time is in proportion to the size of the document for blocks, boxes, words, runs, fonts, pictures, forced breaks, kept blocks and pages | x86 |
| A hostile SVG file | `FuzzSelfHostStdSVG`, `TestSelfHostStdFileReaderSeeds`, `TestSelfHostStdSVGCost`, and the cases of damage and of references in a circle of `tests/stdlib/svg_test.fern` | the picture of the drawing or a refusal, never a signal or a hang. No level of a pixel is above its alpha. The paint stops at a limit of work |
| A hostile style sheet | `FuzzSelfHostStdCSS`, `TestSelfHostStdFileReaderSeeds`, `TestSelfHostStdCSSCost`, the cases of rules that are not correct and the fuzz case of `tests/stdlib/css_test.fern`, the fuzz cases of `tests/stdlib/css_cascade_test.fern`, the fuzz case of `tests/stdlib/css_values_test.fern`, the fuzz case of `tests/stdlib/css_style_test.fern` | the rules of the style sheet, never a signal or a hang. The time is in proportion to the size of the text for open blocks, open rules, tokens with no end, open conditions and the rules of one element. Each selector and each declaration reads again from its text as it is. The styler gives each element of a page the declarations of the cascade with no index. The time of the values is in proportion to their size, and a longhand declaration of a shorthand is not a shorthand. The style pass gives the style that the declarations of each element give with no pass, and its time is in proportion to the count of the declarations that apply | x86 |
| A hostile XML document | `FuzzSelfHostStdXML`, `TestSelfHostStdFileReaderSeeds`, the error cases, the limits and the fuzz case of `tests/stdlib/xml_test.fern` | the tree of the document, or a refusal with the place of the first error, never a signal or a hang. No external entity is read. The depth, the namespace searches and the text of the entities stay in their limits | x86 |
| A hostile list of hyphenation patterns, or a hostile word | `FuzzSelfHostStdHyphen`, `TestSelfHostStdHyphenSeeds`, the refusals and the cost case of `tests/stdlib/hyphen_test.fern` | the breaks that a model in Go gives, or a refusal with the offset that the model gives, never a signal or a hang | x86 |
| A hostile paragraph for the line breaker | `FuzzSelfHostStdParagraph`, `TestSelfHostStdParagraphSeeds`, the large numbers and the cost case of `tests/stdlib/paragraph_test.fern` | lines that have the least total of demerits of a model in Go, never a signal or a sum that is not correct | x86 |
| A hostile text for the finder of line breaks | `FuzzSelfHostStdLinebreak`, `TestSelfHostStdLinebreakSeeds`, the bytes that are not UTF-8 and the long text of `tests/stdlib/linebreak_test.fern` | the breaks that the rules of a model in Go give, in order, never a signal or a read out of the text | x86 |
| A hostile text for the typesetter of paragraphs | `FuzzSelfHostStdTypeset`, `TestSelfHostStdTypesetSeeds`, the fuzz case and the inputs with no line of `tests/stdlib/typeset_test.fern` | lines in the order of the text with each glyph in its line, never a signal or a read out of an array | x86 |
| An ELF file supplied as source | the probes in `ELF-INPUTS.md` | `P001` | x86 |
| A malformed attribute in a format directive | `TestSelfHostFmtWriteRefusesMalformedAttribute` | refusal | x86 |
| An unsafe function reached without an unsafe block | `conformance/cases/diag_e095`, `conformance/cases/diag_e095_unsafe_function_as_a_value`, `conformance/cases/diag_e095_import_conceals_unsafe_function`, `conformance/cases/diag_e095_reexport_conceals_unsafe_function`, `conformance/cases/diag_e095_safe_trait_method_unsafe_impl` | `E095` | both checkers |
| A raw builtin called without an unsafe block, in a safe function and after an unsafe block that ends | `conformance/cases/diag_e095_raw_builtin_outside_unsafe`, control `conformance/cases/unsafe_block_accepts_raw_builtins` | `E095` | both checkers |

## Hostile input to the standard library

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| Deep JSON, invalid UTF-8, out-of-range numbers, and a format width that asks for gigabytes | `tests/stdlib/parse_limits_test.fern` | the limit answers; the width saturates | x86, arm64, oracle |
| Oversized headers, bodies and frames at the server | `TestSelfHostServeLimits`, `TestServeH3PeerLimitX86_64` | refusal at the limit | x86 |
| A predictable temporary name, a symlink in its place, or an inherited descriptor | `TestSelfHostTempFiles` | random names, `NOFOLLOW`, `O_CLOEXEC` | x86, arm64 |

## Packages and bootstrap

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| An archive whose bytes do not match the declared hash | `TestFetchRejectsHashMismatch` | refusal, nothing unpacked | host |
| An archive entry that escapes the package root | `TestFetchRejectsEscapingEntries` | refusal | host |
| A hash spelled to reach a path outside the store | `TestDirRejectsTraversalAndMalformedHex`, `TestFetchRejectsMalformedHash`, `TestReadLockRejectsMalformedHash`, `TestParseIndexRejectsMalformedHash`, `TestLockHashOutsideStoreFailsBuild` | refusal at the parse boundary | host, x86 |
| A pinned stage0 whose bytes do not match the lock | `TestPinnedStage0WithWrongHashIsRejected` | the bootstrap refuses | host |

## Isolation

| Attack | Test or case | Outcome | Hosts |
|---|---|---|---|
| A system call outside the allowlist | `TestSeccompFilterDenies`, `TestSeccompFilterIsLoadedAtRuntime` | `SIGSYS` | x86, native arm64 |
| An executable mapping request from a sandboxed process | `TestSeccompDeniesExecutableMapping` | `SIGSYS`; a read-write request passes | x86, native arm64 |
| A netlink socket, a `TIOCSTI` ioctl, a `PR_SET_MM` prctl, a `SOL_NETLINK` or `SO_BINDTODEVICE` setsockopt, a `F_SETLK` fcntl, an `O_PATH` openat or a namespace clone from a sandboxed process | `TestSeccompDeniesArguments` | `SIGSYS`; the runtime's own argument passes | x86, native arm64 |
| A setuid helper run from a sandboxed process | `TestSeccompNoNewPrivsBlocksSetuidEscalation` | the helper keeps the caller's user | x86, native arm64 |
| A program that allocates past its quota | `TestSelfHostHeapLimit` | exit 125 with the heap exhausted cause | x86, arm64 |

## Claims that must not be false

| Claim | Test or case | How the test keeps it honest | Hosts |
|---|---|---|---|
| The processor, the kernel and the process state of PAC, BTI, MTE, the shadow stack and IBT | `TestSelfHostMitigationsReport`, `tests/stdlib/mitigations_test.fern` | every cell comes from the kernel's records; the Go test reads the same files | x86, arm64 |
| The compiled, requested and enabled state of each mitigation in a built program | `TestSelfHostProfiles` | the manifest is read from the image, the rows from the process | x86, arm64 |
| A hardware fault test | `TestSelfHostHardenArm64`, `TestSelfHostShadowStack` | the log names native or emulated execution; an unsupported feature stays unverified | x86, arm64 |
| A reproducible image | `TestSelfHostReproducibleAcrossPaths`, `TestSelfHostRemapPathPrefix` | two source roots, directories, locales and environments, byte compared. A `-g` image must differ without a remap. A malformed remap is refused | x86, arm64 |

## Gaps

- The fault tests ran on a physical host for PAC only ([GUARANTEES.md](GUARANTEES.md)). The BTI, MTE and user shadow stack rows are QEMU rows or have no run.
- The seccomp filter exists on Linux only. QEMU user mode does not emulate it, so the arm64 tests run on the native arm64 lane.
- Package archives carry a hash and no signature ([PACKAGE-INTEGRITY.md](PACKAGE-INTEGRITY.md)).

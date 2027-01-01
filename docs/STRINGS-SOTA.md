# Strings and related types — state of the art, and where Fern sits

Status: [policy] string decisions D1–D11, all landed, with the survey behind them.

Companion to `STDLIB-DESIGN-RESEARCH.md` (which surveys HTTP / JSON /
date-time / I/O depth) and `LANGUAGE-DIRECTION.md`. This one surveys the
**string layer**: representation, ownership, indexing, the "character"
question, Unicode operations, and the related types that always ship
alongside (byte views, scalar/char, paths, symbols, builders).

## Migration audit, October 2026

The producer migrations for #5714 landed through PR #11520, completing
the implementation of epic #5626. D9 requires every observable `string` to
be well-formed UTF-8, subject to the D10 OS-input contract below. The
[boundary report](string-log/2026-10-04-validity-boundaries.md) records target
coverage, bootstrap fixed points, native measurements and existing Darwin
parity exceptions. Issue #5714 tracks the final integration and closure
record; a closed epic alone is not validation evidence.

| Producer | Bytes from | What it does with ill-formed bytes |
|---|---|---|
| `read_file` | a file | `Err(InvalidUtf8)`; `read_file_bytes` is raw |
| Directory listing APIs | directory-entry names | `Err(InvalidUtf8(path))`; `Dir.entries` uses an empty error path |
| `read_link`, `getcwd`, `mounts` | link targets, current path, mount fields | `Err(InvalidUtf8)` |
| `hostname`, `uname_field` | kernel identity fields | empty text, as for a failed OS request |
| `utf8.from_bytes` | anywhere | `Err(Utf8Error)` with the offset of the first bad byte |
| `http` header values, request path | the peer | refused, 400 |
| `HttpRequest.body_text`, `HttpResponse.body_text` | the peer | `Err(BodyError.NotUtf8)`, 400 as a response; `body_bytes` is raw |
| `dns.decode_name` | the wire | `Err(Malformed)` |
| `url.decode` / `form_decode` | an escape | U+FFFD per ill-formed unit; `*_decode_bytes` are raw |
| `ByteStream.read_all_string` | a byte cursor | `Err(Utf8Error)`; `read_all` is raw |
| `ByteStream.read_line` | a byte cursor | `Err(Utf8Error)`; `Ok(None)` is the end of input |
| `BytesWriter.into_string` | the program's own `write_byte` | `Err(Utf8Error)`; `into_bytes` is raw |
| `HttpRequest.body_text_lossy`, `HttpResponse.body_text_lossy` | the caller asks for it | U+FFFD; `body_bytes` is raw |
| Regex replacements, splits and captures | byte-oriented matches | `Err(TextError)` when text would be invalid; explicit byte variants preserve raw output |
| `u8.to_ascii_string` | a byte value | empty text for bytes above 127; ASCII, including NUL, is preserved |
| `rng_bytes` / `random_bytes` | pseudorandom or system random bytes | owned `u8[]`, with no text conversion |
| `Reader.read_chunk` | one physical read | `Err(InvalidUtf8(""))`; the consumed bytes are not retried or carried into the next call; `read_chunk_bytes` is raw |
| `buf_take` | a byte builder | U+FFFD per maximal invalid subpart; drains the builder and retains its capacity; `buf_take_bytes` is raw |
| PEG captures | committed byte ranges | `ok=false` with no captures if a nonempty range splits a scalar; matching and ordered choice remain byte-oriented |
| `sim_fetch.Net.sent` | transport writes | owned `u8[]` snapshots, including binary bodies; its shared journal uses explicit ASCII hex |
| HTTP stream buffers | pending input, chunk-decoder storage and pipelined leftovers | shared `Cell[u8[]]` storage, with immutable snapshots |
| Coreutils time formats | OS-supplied format bytes | compiled formats retain `u8[]`; text rendering repairs invalid UTF-8, and byte rendering preserves raw output |

HTTP response serialization now has `*_bytes` siblings that preserve the
body and frame its byte length. The text siblings retain replacement decoding
and count the decoded bytes they emit. Both evaluate chunk producers once.
See [HTTP byte serialization](string-log/2026-10-02-http-serialization.md).

The rule the table follows: where the API has an error channel the
bytes are refused through it; where it has none they decode as U+FFFD,
one per maximal subpart (`utf8.from_bytes_lossy`, the rule the string
methods walk by); and the bytes themselves are always one sibling away.
The property test (`tests/stdlib/utf8_validity_property_test.fern`)
covers the string methods. The byte-level methods (`reverse_bytes`,
`shift_byte`, `replace_byte`, `without_byte`) return `u8[]`.

Reader and builder publication now enforce their text contracts. PEG checks
committed capture boundaries before constructing any result text, including
earlier captures overwritten under the same name. Regex keeps byte-oriented
matching: replacing `.` in `é` can
split its encoding, so the checked text result is `Err(TextError)` while the byte
variant returns the exact output.

Streamed HTTP request bodies now retain private buffers in `Cell[u8[]]`.
Reads return immutable snapshots; overwrites preserve aliases and reclaim
replaced storage. The regression suite sends every byte value through
content-length and chunked bodies, followed by another binary request on
the same connection. Invalid bodies still fail the text API.

The builder migration also exposed raw OS-format consumers in `date`, `du`,
`ls` and `pr`. Their shared formatter now stores literal byte ranges in an
owned byte array and has separate text and byte renderers. This preserves
unknown conversions that split a scalar into parser pieces without making
partial strings. Raw CLI output matches GNU; text rendering validates only
after those pieces have been joined.

The [OS text audit](string-log/2026-10-23-os-text.md) covers directory
names and the other runtime OS text producers. Native byte callers use
`read_link_bytes`, `read_dir_bytes`, and `Dir.entries_bytes` to preserve
path bytes without passing through text validation.

The OS text contract remains a deliberate exception:

- **`args()`, `environ()` and `env(name)` are assumed UTF-8, not
  validated** — the D10 position, extended from paths to the other values
  the OS hands a process. None of them has an error arm to refuse into,
  and a CLI that trapped on a stray byte in its own arguments would be
  worse than one that passed it through. Their builtin signatures say so.
  A line reader is not part of this exception: `io.read_line`,
  `LineReader.next_line` and `ByteStream.read_line` each return
  `Ok(None)` at the end of input and `Err` for a line that is not UTF-8.
- **Byte sinks have raw forms**
  (#10948): `tcp_send_bytes`, `udp_sendto_bytes` and `write_file_bytes` are
  available; wasi's `stream_write` takes `u8[]`, and Writer's byte methods
  borrow `[u8]`. DNS, `std/tcp` and `std/fetch` use byte paths for binary
  traffic. Private HTTP stream state also uses owned byte arrays.

Written because #5552 ("stdlib case ops are ASCII-only — add a Unicode
`std/unicode`") asked a question the codebase can't answer from first
principles yet: *should Unicode be a separate opt-in module, or the
default?* That's not a stdlib-packaging question. It's a question about
what `string` **is** in Fern, and it has to be answered once, explicitly,
before more of the 144-method `std/string` surface accretes against the
wrong default.

Framing note, same as the stdlib-design doc: breaking changes here are
~free today and expensive after the first non-trivial handler ships.
Strings are the type every program touches; a wrong default ossifies
faster than any other.

---

## 1. Where Fern actually is today (code-verified, 2026-07)

Not the aspiration — what's in the tree.

### Representation: already modern

| Property | Status |
|---|---|
| Encoding | UTF-8 **by convention**, not enforced anywhere |
| Layout | Two-word `(data, len)`, top-bit inline flag (`SSO-PLAN.md`) |
| Small-string inline | 15 bytes native, 7 bytes wasm32 — shipped both natives + wasm |
| Heap form | Reference-counted, Perceus (`RC-STRINGS-PLAN.md`) |
| Literals | Interned/deduped; immortal `rc = -1` sentinel |
| Borrowed view | `str` — a real type (`ast.StrType`), erased to `StringType` at the IR choke point (`ir/erase_str.go`) |
| Owned → borrowed | Implicit (`string` → `str` in any argument position) |
| Borrowed → owned | Explicit only (`.to_owned()` copies) |

This is *good*. The representation half of the string problem — UTF-8,
two-word SSO, refcounting, an owned/borrowed split — is where Rust and
Swift landed after years of migration, and Fern already has it. Nothing
below proposes changing it.

### Semantics: pre-Unicode

| Operation | Today |
|---|---|
| `s.len()` | bytes |
| `s[i]` | byte, as `u8` (the byte type — distinct from `i32`, #5629) |
| `s[a:b]` | **`Option[str]`** — `Some` of a fresh copy when `0 <= a <= b <= len` and both indices are code-point boundaries, `None` otherwise |
| `slice_unchecked(s, a, b)` | **`str`**, fresh copy — byte-indexed, no boundary check, aborts (exit 134) out of range |
| `==` | byte equality |
| `.to_upper()` / `.to_lower()` | ASCII byte fold (A–Z ↔ a–z), everything ≥ 0x80 passes through |
| `(b: i32) .to_upper()` / `.is_alpha()` / `.is_digit()` | ASCII byte classes on a bare `i32` |
| `.reverse_bytes()` | bytes — honestly named, produces invalid UTF-8 on multibyte input |
| `.bytes()` | copies into a `u8[]` (a `[u8]` *view* is listed as deferred in `LANGUAGE-DIRECTION.md`) |
| Validity | Never checked. `string_from_bytes` accepts anything |
| `std/utf8` | decode/encode, `codepoints() → char[]`, `char_at`, `is_valid_utf8`, `substring → str` |
| `std/unicode` | simple (1:1) case mapping + `is_letter`/`is_digit`/… over code points |
| Normalization | none |
| Segmentation (UAX #29) | none |
| Collation | none |
| Case folding | none (`eq_ignore_case` is simple-lowercase, not folding) |
| `std/regex` | no Unicode classes (`\p{…}`), byte-oriented |
| A `char` / scalar type | **does not exist** — code points and bytes are both bare `i32` |

### Three measurements that constrained the design

Taken on this tree, x86-64, `/tmp/fern -target x86-64-linux`. **D7 has since
landed (#5627)**; these are the numbers that set its shape, with the
post-fix figures alongside.

1. **The Unicode tables cost 176 KB of binary.** A program whose only
   Unicode call is `unicode.to_upper(s)`: **184,636 bytes**. The same
   program using the ASCII `s.to_upper()`: **8,492 bytes**. The tables
   were emitted as *code* — `_upper_keys()` was a function that
   materialised a 1450-element `i32[]` literal, ~2900 array stores
   across the upper+lower pair. *Now: 27,820 bytes.*

2. **They cost 22× at runtime, on pure ASCII.** 2000 calls over a
   34-byte ASCII string: `unicode.to_upper` **45 ms**, `s.to_upper()`
   **2 ms**. The tables were rebuilt *per call*, so every call allocated
   ~11.6 KB before touching the string. *Now: 2 ms — parity with the
   byte fold.*

3. **Static data is ~free, and the fix was available today.** A
   12,000-byte *string literal*, indexed 4000× in a loop: binary grows by
   exactly ~12 KB (20,460 vs the 8,492 baseline — 1:1, straight into
   rodata) and the loop runs in ~1 ms including 2000 calls to the
   accessor. Returning a literal from a function does not copy it.

So the shape of the engineering answer was already visible: **tables must
be static data, not constructed arrays** (§5.7), and per-function DCE
already gives Fern the "pay only for what you use" property that ICU4X
calls *data slicing* — the ASCII binary stayed at 8.5 KB.

### One bug found while measuring: the lexer was not UTF-8-aware

*(Fixed in #5628; recorded here because it is what forced the identifier
decision in D11.)*

#5552's body opens with "Fern's lexer is UTF-8-aware". It wasn't — for
identifiers. The scanner applied `unicode.IsLetter` to
`rune(l.src[l.i])`, i.e. to a single **byte** widened to a rune, so
UTF-8 continuation bytes were classified as though they were Latin-1
characters. Observable consequences:

```
let café = 7;   // error: unexpected character '©'   ← mojibake, mid-codepoint offset
let cafê = 7;   // ACCEPTED, prints 7
```

`é` is `C3 A9`; `A9` is `©` in Latin-1, not a letter → rejected, with a
diagnostic pointing at the second byte of a character and naming a
character that isn't in the source. `ê` is `C3 AA`; `AA` is `ª`
(category Lo) → *is* a letter → silently accepted. The accepted set was
"code points all of whose continuation bytes happen to be `ª`, `µ`, or
`º` in Latin-1", which is not a design. See D11 for the fix.

---

## 2. The design space

Nine axes. For each: what the field does, what it has converged on, and
what's still contested.

### 2.1 Storage encoding

| Language | Encoding |
|---|---|
| Rust, Go, Swift (5+), Julia, Zig, Elixir, Haskell `Text` (2.0+), C++ `u8string`, Roc, **Fern** | UTF-8 |
| Java, C#, JavaScript, Kotlin, MoonBit | UTF-16 |
| Python | Flexible (latin-1 / UCS-2 / UCS-4 per string, PEP 393) |
| Raku | NFG — UTF-8-ish with *synthetic* code points for grapheme clusters |

**Converged.** UTF-8 won. The UTF-16 languages are all pre-2005 designs
(or JS-compatibility-bound, which is MoonBit's case) and all of them
carry the surrogate-pair tax forever. Swift *migrated* from UTF-16 to
UTF-8 in Swift 5 — a language-wide ABI break undertaken specifically to
get here. Python's flexible representation buys O(1) code-point indexing
at the cost of three internal representations and a per-string branch on
every access.

Fern is on the winning side of the only axis that's expensive to change.

### 2.2 Ownership and views

| Language | Owned | Borrowed view | Notes |
|---|---|---|---|
| Rust | `String` | `&str` | plus `Cow<str>`, `Box<str>`, `&[u8]`, `bstr` |
| Swift | `String` | `Substring`, **`UTF8Span`** (SE-0464, Swift 6.2, 2025) | `Substring` shares storage; `UTF8Span` is a non-escapable *validated* borrow |
| Go | `string` (immutable) | `string` (slicing is O(1), shares) | `[]byte` conversions copy |
| MoonBit | `String` | `@string.View` (2025) | added specifically to stop exposing UTF-16 offsets |
| C# | `string` | `ReadOnlySpan<char>` | plus `Rune` |
| C++ | `std::string` | `string_view` | |
| **Fern** | `string` | `str` | view type exists, erased at IR |

**Converged, and recently.** Every actively-designed language added a
borrowed string view in the last decade, and the two most recent
additions — Swift's `UTF8Span` (2025) and MoonBit's `View` (2025) — are
both explicitly about letting library code work over *validated* UTF-8
bytes without allocating or copying. Swift's motivation text is worth
quoting because it's precisely Fern's `.bytes()` situation: without it,
"a developer … has to make an instance of String, which allocates …
copies all the bytes, and is reference counted".

Fern has the type. What it lacks is (a) producers that make slicing
non-copying and (b) the `[u8]` byte-view (already listed as deferred).

### 2.3 The indexing model

The genuinely contested axis.

| Model | Languages | Cost |
|---|---|---|
| **Byte offsets** | Rust, Go, Swift (opaque, but byte-backed), Julia, Zig, **Fern** | O(1) index; caller must respect boundaries |
| Code-point offsets | Python, Java/C#/JS (code *units*) | O(1) only via a fat or fixed-width representation; splits graphemes anyway |
| Grapheme offsets | Raku (NFG) | O(1) index, but requires normalizing + synthesizing code points on ingest; non-portable internal form |
| **No indexing at all** | Roc | sidesteps it; forces iterators |

**Not converged, but the trend is clear**: byte offsets plus explicit
iterators. The three positions on what happens at a *bad* index:

- **Rust**: panics on a non-boundary index; provides
  `floor_char_boundary` / `is_char_boundary` to snap safely.
- **Swift**: makes indices opaque (`String.Index`) so a bad one is
  unrepresentable — and then needs "breadcrumbs" (a cached side-table)
  to make UTF-16 offset conversion O(1) for Objective-C interop.
- **Go / Fern**: allows it. Slicing mid-codepoint yields invalid UTF-8
  and nothing complains.

Roc's argument deserves engagement rather than dismissal: getting the
n-th grapheme "is some combination of more error-prone or slower
(usually both) than doing something else that does not require taking
graphemes into consideration". Roc concludes you should *reconsider the
design* and moves code points and graphemes out of the builtins
entirely. That is a defensible position for a language with Roc's
priorities, and it is the strongest argument against putting segmentation
in the default path.

### 2.4 The "character" question — and whether a `char` type exists

| Language | The unit | Type |
|---|---|---|
| Rust | Unicode scalar value | `char` (4 bytes, distinct type) |
| Swift | **Extended grapheme cluster** | `Character`; scalars via `Unicode.Scalar` |
| Go | scalar | `rune` (an *alias* for `int32` — weak) |
| C# | scalar | `Rune` (added .NET Core 3.0, retrofit over `char` = UTF-16 unit) |
| Java | code point | `int` (no type) |
| Python | — | a 1-character `str` (a known wart) |
| JavaScript | — | a 1-code-unit string (a known wart) |
| **Fern** | — | **`i32`** — same type as a byte |

**Converged: a distinct scalar type is correct.** The languages that
didn't do it (Python, JS, Java) all regret it, and C# retrofitted `Rune`
onto a UTF-16 `char` at real cost. Go's `rune` is only an alias, which is
why `for i, r := range s` confuses newcomers about whether `i` counts
bytes or runes.

Fern *was* in the *worst* cell of this table: a byte and a code point were
the **same type**, so `s[i].to_upper()` (a byte, ASCII fold) and
`unicode.to_upper_char(cp)` (a scalar, Unicode mapping) were both
`i32 → i32` and neither the checker nor the reader could tell them apart.
That type collision — the root cause of #5552's confusion, not the missing
tables — is now **closed**: `char` is the scalar type and `u8` is the byte
type, with `s[i]` yielding `u8` and the ASCII classifiers on `u8` receivers.

Swift is the one language whose default unit is the grapheme cluster.
It's the most *correct* choice and the most expensive: `String` is not
random-access, `count` is O(n), and every index operation walks the UAX
#29 state machine. Swift can afford it; a language whose stated targets
include fast-startup CLI tools and per-request edge handlers should look
hard at that bill before signing.

### 2.5 Case mapping — simple vs full vs folding

Three distinct operations that get conflated:

- **Simple (1:1)** — one scalar in, one out. `ß` stays `ß`.
- **Full (1:N)** — `ß` → `SS`, `ﬁ` → `FI`, final-sigma context rules.
- **Folding** — case-*insensitive comparison*, not display. `ß` folds to
  `ss`; folding is not "lowercase" (`String.casefold` in Python exists
  precisely because `lower()` is the wrong tool for comparison).

Who does what for a *string*-level `to_upper`:

| Language | Behaviour |
|---|---|
| Python, JavaScript, Java | **Full** (`'ß'.upper() == 'SS'`) |
| Go (`strings.ToUpper`) | **Simple** — full mapping lives in `golang.org/x/text/cases` |
| Rust (`str::to_uppercase`) | **Full**; `char::to_uppercase` returns an *iterator* (1→N is in the type) |
| C# (`ToUpperInvariant`) | Simple (1:1 by API contract) |
| Elixir (`String.upcase/2`) | Full, with an explicit **mode** parameter: `:default`, `:ascii`, `:greek`, `:turkic` |
| **Fern `std/unicode`** | Simple |
| **Fern `std/string`** | ASCII only |

**Locale**: nearly everyone defaults to locale-*independent* mapping and
puts Turkish dotless-i behind an explicit opt-in — Elixir's `:turkic`
mode, Go's `unicode.SpecialCase`, Java's `toUpperCase(Locale)`. Java's
choice to make the *default* locale-sensitive is widely considered a
bug-generator (`"TITLE".toLowerCase()` breaks in a Turkish locale).

Rust's `char::to_uppercase → impl Iterator<Item = char>` is the most
honest signature in the survey: it makes 1→N visible in the type instead
of silently dropping the expansion.

### 2.6 Normalization and equality

| Language | `==` | Normalization API |
|---|---|---|
| Swift | **Canonical equivalence** — `"é"` (NFC) `==` `"é"` (NFD) is `true` | implicit; `String` compares under canonical equivalence |
| Raku | canonical, via NFG on ingest | implicit |
| Rust, Go, Python, JS, C#, Java, **Fern** | byte / code-unit equality | explicit (`unicodedata.normalize`, `String.prototype.normalize`, `unicode-normalization` crate, `golang.org/x/text/unicode/norm`; Fern's is `unicode.nfc` / `nfd` / `eq_canonical`) |

**Not converged, and the split is principled.** Swift's canonical `==`
is *the* correct answer for user-facing text and a large ongoing tax:
`==` is no longer a byte compare, hashing must normalize in lockstep, and
`Dictionary<String, _>` pays it on every lookup. Every systems-adjacent
language declined and made normalization an explicit call.

This matters most for exactly the cases #5552 names: search, dedup, and
username/auth comparison. Two visually identical strings comparing
unequal is a real bug — but it's a bug in *specific* code paths, and the
fix can be a call rather than a language-wide equality change.

### 2.7 Segmentation (UAX #29)

| Language | Grapheme/word segmentation |
|---|---|
| Swift | in the core — `Character` **is** a grapheme cluster |
| JavaScript | `Intl.Segmenter` (grapheme/word/sentence) — in the platform, not the language |
| C# | `StringInfo` text elements (updated to UAX #29 in .NET 5) |
| Elixir | `String.graphemes/1` in core |
| Rust | **not in std** — `unicode-segmentation` crate |
| Go | not in std — `x/text` |
| Zig | not in std at all |
| Roc | deliberately moved *out* of builtins |
| **Fern** | `std/unicode` — grapheme **and** word, opt-in and DCE'd |

**Not converged**, and the split tracks binary-size sensitivity almost
perfectly: languages with a runtime/platform already loaded (Swift, JS,
.NET, BEAM) put it in core; languages that emit standalone binaries
(Rust, Go, Zig, Roc) keep it out. Fern emits standalone binaries — and
has an explicit binary-size epic (#4109).

### 2.8 Validity — is `string` *guaranteed* well-formed?

| Language | Invariant |
|---|---|
| Rust | **Yes.** `str` is guaranteed UTF-8; construction validates or is `unsafe`. Raw bytes live in `[u8]`/`bstr` |
| Swift | **Yes.** Native storage is guaranteed-valid UTF-8; invalid input is repaired at the boundary. SE-0464 calls the absence of this guarantee a "security and safety" problem |
| Go | **No.** `string` is arbitrary bytes; ops tolerate invalid sequences (`range` yields U+FFFD) |
| JavaScript | No — lone surrogates are representable; ES2024 added `isWellFormed()`/`toWellFormed()` to cope |
| **Fern** | **No**, and nothing checks |

**Converged among the newer designs**: validate once at the boundary,
then every downstream operation can assume well-formedness ("parse,
don't validate"). The counter-consideration is real — Windows paths and
some filesystem APIs are *not* valid Unicode, which is why Rust needs
`OsStr`/WTF-8 and why Go declined the invariant.

Validation is cheap now: `simdutf`-class validators run at multiple GB/s,
and an ASCII-only fast scan is a few instructions per word.

### 2.9 Unicode data — the binary-size problem

The engineering constraint that decides *where* Unicode operations can
live:

- **ICU4X** (Unicode Consortium's Rust library, 2.0 in 2025) is the
  reference answer: data compiled into the binary as static structures,
  with **data slicing** — "static markers … allow the compiler to
  eliminate unused data when data is compiled into the binary". Reported
  footprint 50–90 % smaller than ICU4C.
- **Rust/Go/Zig** keep the tables out of std entirely; you pay by adding
  a dependency.
- **Swift/JS/Java/.NET** get them free from a platform-provided runtime.

Fern's per-function DCE already implements ICU4X's data-slicing property
(measured: §1, the ASCII binary stayed 8.5 KB). What it lacks is the
*static data* half — Fern's tables are executable code today (§1,
measurement 1), which is why they cost 176 KB and 22 µs/call.

### 2.10 Related types that ship alongside

| Type | Who has it | Fern |
|---|---|---|
| Byte string / byte view | Rust `&[u8]`/`bstr`, Go `[]byte`, Swift `UTF8Span`, Python `bytes` | `u8[]` (copy); `[u8]` view **deferred** |
| Scalar / char | Rust `char`, C# `Rune`, Swift `Unicode.Scalar` | **absent** (§2.4) |
| OS string / path | Rust `OsStr`+`Path` (WTF-8), Python `os.PathLike`+surrogateescape, Haskell `OsPath` | `std/path` over plain `string` |
| Interned symbol | compiler-internal everywhere; Ruby `Symbol`, Elixir atoms | `SELFHOST-SYMBOL-INTERNING.md` (compiler-internal) |
| Builder / rope | Go `strings.Builder`, Rust `String::push_str`, Java `StringBuilder`, editors' ropes | `buf_*` (capacity-carrying); no rope |
| Encoding-tagged string | Ruby | — (rightly) |
| Format/template type | Rust `format_args!`, Python f-strings, JS tagged templates | f-strings |

Two live gaps: the byte view (§2.2) and the scalar type (§2.4). The
builder question has been measured (#5637): `s = s + chunk` in a loop no
longer allocates per chunk. The IR recognises the self-append shape and
lowers it to `__fern_str_append`, which grows the accumulator **in place**
when its buffer is uniquely held (rc==1) and the new length still falls in
the same allocator size class — so a chunk lands in the buffer's existing
16-byte slack ~8-15 times out of 16, and the intermediate buffers are now
reclaimed rather than leaked (2000 two-byte appends: allocs 1997 → 250,
live bytes 4 MB → 0). Every backend emits it. On arm64 the two-word ABI
makes the block-fit test cheaper still: the length lives in the len word,
so the payload size at `[data-4]` that `__fern_str_dec` frees at is
untouched by a grow and nothing has to be restamped (200k eight-byte
appends: allocs 200001 → 168, 19.1 s → 0.02 s under qemu).

The same helper covers **chains**: in `a + b + c`, the inner join's
intermediate is an owned temp the outer join used to copy and then free, so
it is grown instead — a chain allocates once rather than once per join
(`out = out + "a" + "bb" + "ccc"`, 500 iterations: allocs 1496 → 686, live
bytes 757 KB → 0). That shape is the stdlib's other common one — 25 sites,
including `std/http`'s response-header assembly — against 711 single-join
self-appends.

`acc = acc + slice_unchecked(s, lo, hi)` — the hottest shape in every
line-oriented utility — takes `__fern_str_append_range`, which reads the
range straight out of the source rather than building a slice string and
copying it in (#8770): one memcpy where there were two and an allocation.
8M appends of an 8-byte range go 183 ms to 101 ms, and `cat -E` drops 16%
of its retired instructions.

A self-append whose block has no room builds a **grown box** rather than
an exact one (`__fern_str_grow_fresh`, #8770): a fused box under a 32-byte
header whose first word records the block's capacity, sized at twice the
accumulator's words or what the grown string needs, whichever is more, and
rounded to its allocator class. `__fern_str_grow` takes the next appends in
place while that capacity holds, and `__fern_str_free` returns the block at
the recorded capacity. So an accumulator re-copies its prefix once per
doubling: 3000 one-byte appends cost 26 blocks where the exact box cost one
per allocator class step, a two-byte literal append retires 51 instructions
where it retired 135, an 8-byte range append 78 where it retired 419, and
`bench/string_build.fern` retires 37% fewer. On wasm the block-size word every
heap string already carries records the headroom. Any `+` that consumes a
non-literal left operand takes this path, a one-shot `c = a + b` included,
as Rust's `String + &str` grows the buffer it consumes: the slack is at most
the length again and leaves with the string. A literal on the left, or a
left operand the frame keeps other than a field the `+` writes back to,
builds an exact box when no append takes the result. When a later `+` takes
the result as its receiver, the first `+` builds the grown box
(`ssarc.first_of_chain`), so `"a" + b + ", " + c` allocates one time.

The **capacity-carrying builder** (#8773) is the other half. A program uses it
as the `Builder` of `std/builder`. The `Builder` owns the address of a control
block that holds data, length, capacity and the reserve. So an append is a compare, a memcpy and a length store, with
no refcount check (the buffer is uniquely owned by construction) and no
size class re-derived per call. Growth doubles, so the prefix re-copy is
amortised away rather than softened.

```
builder.new(cap) / b.push(s) / b.push_range(s, lo, hi) /
b.push_bytes_range(bytes, lo, hi) /
b.push_byte(x) / b.len() / b.take() / b.take_bytes()
```

`take` returns independently owned, valid UTF-8 text. Valid input is
copied unchanged; each malformed maximal subpart becomes U+FFFD. For example,
the incomplete prefix `E2 82` becomes one replacement character, while
`E0 80 80` becomes three. Appends can split a valid scalar across calls;
validation happens when the accumulated result is taken.

Extraction resets the byte length and retains the builder's capacity.
Later appends and the release of the builder do not alter an extracted result.
Output storage is sized to the repaired text, so its allocation and release
use the same size class (#9179). A `Builder` has `mem.Drop`, so its memory goes
after its last use. The `buf_*` builtins below it are for the standard library
only (E097).

`take_bytes(): u8[]` extracts arbitrary bytes into an independently
owned array and resets the builder length while retaining its reserve.
Later pushes or the release of the builder do not change the extracted array.
`push_bytes_range(bytes, lo, hi)` borrows a `u8[]` and appends its
half-open byte range, clamping bounds to the array. Empty or inverted ranges
append nothing. It reserves once and copies packed arrays in bulk; neither
appending nor extracting requires an intermediate string.
Use this path for binary output. It never constructs a string; text callers
can validate the returned bytes with `std/utf8.from_bytes` when malformed
input must be rejected rather than replaced. In particular, an I/O API that
promises `InvalidUtf8` must validate raw bytes before any lossy extraction.

The table-based pushes also accept raw arrays:
`push_bytes_mapped`, `push_bytes_filtered`, and
`push_bytes_expanded` borrow both their input and lookup table.
The input of `push_bytes_expanded` is a `[u8]` view, so it can push a
range of an array or the bytes of a string.
`BufWriter.write_bytes_mapped`, `.write_bytes_filtered`, and
`.write_bytes_expanded` add the same operations with buffered output and
write-error handling. Missing map entries preserve the byte, nonzero filter
entries drop it, and expansion uses complete eight-entry records with a
length clamped to seven. These operations remove the text conversion from
binary translation and display loops. Target, allocation, compiler-size
and native measurements are recorded in
[the builder-transform report](string-log/2026-10-03-byte-builder-maps.md).

---

## 3. What the field has converged on

Stripping out the contested parts, the 2026 consensus for a new
statically-typed, standalone-binary language is remarkably tight:

1. UTF-8 storage. (§2.1)
2. Owned string + borrowed view, with the borrow non-allocating. (§2.2)
3. Byte indices, with the boundary hazard made visible rather than hidden. (§2.3)
4. A **distinct scalar type**, separate from both byte and string. (§2.4)
5. Validity guaranteed at the type level, validated once at the boundary. (§2.8)
6. Case/normalization/segmentation are **Unicode-correct by default**,
   with ASCII variants that *say* `ascii` in the name. (§2.5 — Rust's
   `to_uppercase` vs `to_ascii_uppercase` is the naming everyone copies)
7. Byte `==`; canonical equivalence explicit. (§2.6 — Swift dissents)
8. Segmentation opt-in for standalone-binary languages. (§2.7)
9. Unicode data as static tables with dead-data elimination. (§2.9)

Fern has 1 and 2. It is missing 4, 5, 6, 8, 9, and has 3 in its
most-hazardous form.

---

## 4. The question #5552 actually asked

> *Perhaps we make Unicode the default and not a new stdlib?*

**Yes — and the survey is unambiguous.** Point 6 above: no
actively-designed language ships an unqualified `to_upper` that means
ASCII. Rust, Go, Python, JS, Java, C#, Swift, and Elixir all make the
unqualified name Unicode-correct and put `ascii` in the name of the fast
path. C is the only mainstream counter-example, and it needs `locale.h`
to explain itself.

But "make Unicode the default" is not "delete `std/unicode`". The module
is the right *home* for the tables and for normalization/segmentation —
that's exactly what ICU4X-style data slicing (§2.9) is for. The change
is which name is the **default**:

```
                 today                       proposed
  s.to_upper()   ASCII fold                  Unicode, full mapping
  s.to_ascii_upper()  —                      ASCII fold (the fast path, named)
  unicode.to_upper(s)  Unicode, simple       (implementation; module keeps
                                              normalize / segment / fold)
```

The default becomes correct; the fast path stays available and now says
what it is; the module stops being a thing users must *know to reach
for* in order to not have a bug. And per the erasure rule, the old
unqualified ASCII spelling is **deleted**, not deprecated.

---

## 5. Decisions for Fern

### D1 — Keep UTF-8 + byte indices. No representation change.

Fern is already on the converged side of §2.1/§2.2. Explicitly reject:
Python's flexible representation, Raku's NFG, and Swift's
grapheme-default `Character`. Rationale: all three buy correctness or
O(1) grapheme indexing with a permanent per-operation tax that a
fast-startup / per-request language shouldn't sign up for.

### D2 — Add a `char` type: the Unicode scalar value.

The highest-leverage change in this document, and independent of every
table. Today a byte and a code point are both `i32` (§2.4), which is why
`.to_upper()` means two different things in two places with identical
types.

- `char` = a Unicode scalar value (0..0x10FFFF minus surrogates),
  stored in an i32 slot, distinct in the checker — **LANDED** (#5629).
  The domain is enforced on construction: `<lit> as char` outside the
  range, or naming a surrogate, is **E071**, and `n as? char` gives
  `Option[char]` for an integer of any type only known at run time
  (`utf8.char_from_i32` is the same test for an `i32`). A cast
  of a NON-literal stays unchecked on purpose — it is the reinterpret
  hatch `std/unicode` uses on values its tables have already proven are
  scalars, and `utf8_encode` keeps its own sanitiser as the last line of
  defence for "the output is always well-formed UTF-8".
- `u8` stays the byte type; `s[i]` yields `u8` — **LANDED** (#5629).
- `std/utf8`'s `codepoints() → i32[]` becomes `char[]`;
  `unicode.to_upper_char(cp: i32)` becomes `char.to_upper()` — **both
  LANDED**. `string_from_codepoint(s)` followed, since the round trip
  `string_from_codepoints(s.chars())` demands it. `std/string`'s method
  form is spelled `chars()` (#7231), not `codepoints()`.
- Deletes: the `(b: i32) to_upper/is_alpha/is_digit` byte methods move
  to `u8` as `to_ascii_upper` / `is_ascii_alpha` / `is_ascii_digit`.

This makes the ASCII/Unicode distinction a **type** distinction rather
than a naming convention, which is the only version of it that survives
contact with a 144-method stdlib.

### D3 — Unicode by default; `ascii` in the name of the fast path. — **LANDED (#5630)**

Answers §4. Specifically:

| Was | Becomes |
|---|---|
| `s.to_upper()` (ASCII) | `s.to_ascii_upper()` |
| — | `s.to_upper()` (Unicode, full mapping, ASCII fast path inside) |
| `(b: i32) b.to_upper()` | `(b: u8) b.to_ascii_upper()` |
| `s.eq_ignore_ascii_case(o)` | keep (already honest) — **kept** |
| — | `s.eq_ignore_case(o)` (Unicode, case-*folded* — §2.5) — **LANDED** |
| `s.is_alpha_only()` (ASCII) | `s.is_ascii_alpha_only()`, plus a Unicode `s.is_alpha_only()` — **LANDED** |

Implementation note, load-bearing — and this is how it was resolved.
`s.to_upper()` was **not** just a stdlib function: the self-host
compiler intercepted the method name in `irlower.fern` and lowered it to
`op_str_to_upper` → the `__fern_str_to_upper` runtime helper, while the
native compiler resolved it to `std/string`'s `__string_case_fold`. Two
implementations of one name, which would have silently diverged the
moment one side became Unicode.

The fix was **not** to delete the interception (the issue's first guess)
but to *rename what it intercepts*: the runtime helper implements a byte
fold, so it is now reached by `to_ascii_upper` / `to_ascii_lower`. That
frees `to_upper` / `to_lower` to fall through to ordinary method
resolution and land on `std/string`, which delegates to `std/unicode`.
One implementation per name, the fast path keeps its inline op, and
nothing was deleted. `std/string` → `std/unicode` → `std/utf8` →
`std/string` is a genuine import cycle; modload's load-once dedupe
resolves it, and the self-host loader compiles the whole chain
(`TestSelfHostStdlibFuncsIR`).

`swap_case`, `capitalize` and `title_case` followed in the same shape:
Unicode under the plain name, byte fold as `to_ascii_swap_case` /
`to_ascii_capitalize` / `to_ascii_title_case`. The Unicode `title_case`
also breaks words on any Unicode whitespace, where the byte version
breaks on U+0020 alone.

D3 is complete: the casing family, the caseless comparators and the
`is_*_only` predicates all follow the same shape — Unicode under the
plain name, byte-wise under an `ascii` one. `is_ascii_only` is the one
exception, and only because asking "is this confined to ASCII" has no
Unicode counterpart.

### D4 — Full (1→N) case mapping for strings; simple for `char`; locale-independent. — **LANDED (#5630)**

`"ß".to_upper() == "SS"`. This is Python/JS/Java/Rust behaviour and it's
what "correct by default" means; simple mapping (Go, C#, today's
`std/unicode`) leaves a visible wrong answer on the most-cited example
in the issue.

- `string.to_upper` / `to_lower` — **full**.
- `char.to_upper` — **simple**, returning a `char` (a 1→N expansion has
  no `char` to return). Rust's iterator-returning signature is more
  honest; a `char.to_upper_full(): string` is the escape hatch if
  someone needs it. Do not silently drop the expansion without saying so
  in the doc comment.
- **Locale-independent.** No Turkish tailoring in the default path. If a
  user ever needs it, copy Elixir's shape — an explicit mode argument
  (`:default` / `:ascii` / `:turkic`) — not Java's implicit default
  locale, which is a documented bug-generator (§2.5).

### D5 — `==` stays byte equality. Canonical equivalence is a call. **LANDED** (#5631)

Reject Swift's canonical `==` (§2.6). Rationale: `==` must stay a byte
compare so it stays O(n) and so hashing/`Map` keys don't need to
normalize in lockstep — Fern's `Map[string, V]` is on the hot path of
every handler. Shipped as:

- `unicode.nfc(s)` / `unicode.nfd(s)` — the two canonical forms
- `unicode.eq_canonical(a, b)` — normalize-and-compare
- `unicode.is_nfc(s)` / `unicode.is_nfd(s)` — quick checks that answer
  without allocating a normalized copy
- `std/string`'s header documents that `==` is byte equality and names
  the situations (search, dedup, usernames) that need normalizing first

Two departures from the sketch above, both deliberate:

- **`nfc` / `nfd` are separate entry points, not `normalize(s, form)`.**
  Per-function DCE is the reason: a program that only decomposes must not
  link the composition table. Measured — `std/unicode` without
  normalization is 9.6 KB, `+nfd` 66.5 KB, `+nfc` 81.9 KB, so the split
  keeps 15.4 KB out of decompose-only programs and *both* tables out of
  programs that never normalize.
- **NFKC/NFKD are not shipped.** They are compatibility forms, and D5
  only ever justified them "if the table cost is incremental". It is
  not — they need a second decomposition table roughly the size of the
  canonical one, for a transform that is lossy and rarely what a caller
  actually wants. Revisit only with a concrete use case.

Data comes from CPython's `unicodedata` (`cmd/unicodegen/gen_normdata.py`
regenerates `normdata.txt`), because Go's `unicode` package ships neither
canonical decompositions nor combining classes and this module has no
external dependencies. Hangul is arithmetic, not table data. Correctness
is pinned by a full differential against that oracle: every code point
that normalizes (13233), a multi-mark sequence corpus (3192), and the
quick-check predicates (513) all match exactly.

### D6 — Segmentation stays opt-in. `len()` stays bytes. **LANDED** (#5633)

Follow Rust/Go/Zig/Roc, not Swift (§2.7) — Fern emits standalone
binaries and has a binary-size epic. Shipped as:

- `s.len()` — bytes. Unchanged.
- `utf8.codepoint_count(s)` — exists. Unchanged.
- `unicode.graphemes(s)` / `unicode.grapheme_count(s)` — opt-in, tables
  DCE'd unless called. `grapheme_count` is a separate scan rather than
  `graphemes(s).len()`, so counting does not allocate the array.
- `unicode.word_segments(s)` / `unicode.words(s)` /
  `unicode.word_count(s)` — the standard's other boundary, landed with
  #5552. Same opt-in shape: `word_segments` is the lossless split
  (the pieces concatenate back to the input), `words` keeps only the
  segments holding a letter or digit, and `word_count` is a separate
  non-allocating scan.
- `reverse_bytes` keeps its name (it is already the honest one);
  `unicode.reverse_graphemes(s)` is the correct-by-default sibling.
- Roc's advice is carried as *documentation* in the `graphemes` doc
  comment: wanting the n-th grapheme is usually a design smell.

**`graphemes` returns `str[]` — views, not copies.** It shipped as
`string[]` initially, because holding `str` in a container was broken:
the elements missed the retain an owned `string` element gets, so the
container held pointers whose storage was freed underneath it. Silently
wrong on x86-64, a segfault on arm64. That was a compiler bug, not a
segmentation one (#5695, fixed by #5703 and #5708 — three type slots the
checker stamps onto expressions that the surface-type erasure never
walked), and `graphemes` was switched to `str[]` once it was fixed.

The clusters are contiguous runs of the input, so the split now copies
no text. Binary size is unchanged at 33.8 KB — the win is the per-cluster
allocation, not code size.

**Sizing note, correcting the epic's framing.** D6 was expected to be
the largest table in the epic. Measured, it is not: Grapheme_Cluster_Break
coalesces to 1376 ranges and Extended_Pictographic to 78, ~17 KB total,
against normalization's ~58 KB. Binary cost when used is 24 KB
(`graphemes`) / 20 KB (`grapheme_count`), and **zero** when unused —
a program importing `std/unicode` without segmenting is byte-identical
to one built before these tables existed.

Data comes from the UCD's `GraphemeBreakProperty.txt` and `emoji-data.txt`
via `cmd/unicodegen/gen_gcbdata.py VERSION`, at the release Go's `unicode`
tracks, since neither Go's `unicode` nor CPython's `unicodedata` exposes
these properties. It is a regeneration-time input only. The GCB
assignments are *not* frozen by a stability policy, so the emitted table
records its version.

### D7 — Unicode tables become static data. This is a prerequisite, not a follow-up. — **LANDED (#5627)**

Measured in §1: tables-as-code cost 176 KB and 22 µs/call; the same
bytes as a string literal cost 12 KB and ~0. Until this changed, "Unicode
by default" would have meant every `to_upper` caller paying 176 KB and
22×.

Both steps below shipped. Result: **176 KB → 27.8 KB** and **22× → 1×**
(parity with the raw byte fold on ASCII), with 351 case runs replacing
2900 key/value pairs, verified against Go's `unicode` for every code
point in 0..MaxRune at generation time *and* on every `go test`.

Two steps, both available today:

1. **Range-coalesce the case data.** The current table is 2900
   individual (key, value) pairs. Case mappings are overwhelmingly
   *runs* — contiguous blocks with a constant delta, plus the
   alternating even-upper/odd-lower pattern that fills Latin Extended-A.
   Go's `unicode.CaseRanges` encodes all of Unicode's simple case
   mapping in ~a few hundred entries using exactly this shape. Regenerate
   from `cmd/unicodegen` by *deriving* runs from actual `ToUpper`/
   `ToLower` results (the existing `coalesce` helper already does this
   for predicates), so correctness doesn't depend on trusting a copied
   table.
2. **Emit tables as string literals, not `i32[]` literals.** Fixed-width
   ASCII-safe encoding (e.g. 4 chars per 24-bit field over a 64-char
   alphabet — avoiding `"` and `\`), binary-searched with byte loads.
   Literals go to rodata, are interned, and cost nothing per call.

Estimated result: full simple-case data in single-digit KB, with the
per-call table construction gone entirely. The *language* fix is
const/static arrays (see `COMPTIME-BRIEF.md`); the string-literal
encoding is the version that ships without a language change, and it can
be deleted when const arrays land.

Plus an **ASCII fast path** inside every Unicode entry point: scan for
any byte ≥ 0x80 and delegate to the byte fold when there is none. That's
what keeps D3 from regressing the CLI/header workloads the constraints
section of #5552 (rightly) protects.

### D8 - Provide allocation-free `[u8]` views over strings. **IMPLEMENTED** (#5632)

Already listed as deferred in `LANGUAGE-DIRECTION.md`. This is Fern's
`UTF8Span`/`&[u8]` (§2.2), and every parser in the tree — `std/json`,
`std/csv`, `std/regex`, the self-host lexer — used to pay a full copy
through `.bytes()` to do byte-level work.

The contract is that `s.as_bytes(): [u8]` aliases the string's payload
without allocating, on both `string` and `str` receivers. Indexing is
bounds-checked. `.bytes()` remains the copying constructor for an owned
`u8[]`.

Issue #5632 added migrated consumers and differential coverage. The primary
compiler now gives string-backed byte views a tagged descriptor and preserves
ordinary array lending. Actual stage-2 allocation tests verify zero-allocation
conversion for both receivers, with balanced lifetimes through aliases,
calls and containers. The existing CRC32 consumer also loses its hidden
conversion allocation. Bounds and ownership tests pass on Linux x86-64,
Linux ARM64 and WASM. See [the runtime report](string-log/2026-10-02-byte-views.md)
for measurements and reproduction.

The lifetime rule from #4814 is now established: escaping views must refer
to parameter or static storage. Typed array-versus-view identity, explicit
lending and source anchors preserve it through calls, returns and containers.
Production lowering rejects a returned byte view over local storage.
The primary `-check` command now uses the same typed source anchors to report
E063 for array-view escapes and E065 for string-view escapes, including
generic and imported declarations. See [the diagnostic report](string-log/2026-10-03-view-diagnostics.md).
The runtime, consumer and diagnostic changes were validated and merged in
PR #11459.

### D9 - Guarantee UTF-8 validity on `string`. **IMPLEMENTED** (#5634, #5714)

The §2.8 invariant. `string` means *well-formed UTF-8*; arbitrary bytes
live in `u8[]`/`[u8]` (which D8 makes ergonomic).

#### Literals take the character-literal escapes — **LANDED** (#12666)

A string or f-string literal decodes exactly the escapes a character
literal does, appending each as UTF-8, so a literal cannot produce
malformed text. `\xNN` stops at `\x7F`: above it a byte starts no
character, and `"\xE9"` is the P001 `\xE9 is above ASCII in a string
literal; write \u{E9} for the scalar`. `\u{...}` names any Unicode scalar
value in one to six hex digits; a surrogate or anything past `10FFFF` is
refused. Bytes above ASCII belong in a `u8[]`. Before this a string
literal took `\xNN` for every byte and had no `\u{...}`, so the only
escape that reached past ASCII was the one that could break the
invariant.

#### The constructor is a split, not a signature change — **LANDED** (slice 2)

The obvious reading of "validate at `string_from_bytes`" is to change
its result to `Option[string]`. Measured against the tree, that is the
wrong shape. There were **378 standalone `string_from_bytes` call
sites** across `internal/`, `examples/` and `cmd/` — 102 in the stdlib,
43 in the self-host compiler, the rest Go-side registrations, backend
recognisers, example programs and test fixtures. By category:

| Category | Examples | Can the bytes be invalid? |
|---|---|---|
| Digit assembly | `core/int`, `std/i32`, `std/i64`, `std/f64` | No — ASCII it just built |
| Encoder output | base64/base32/hex **encode**, `url` percent-encode | No: ASCII by construction |
| Regex output | replacements, splits and captures | Yes: byte matches can split UTF-8 scalars. Text APIs return `Option`; `_bytes` variants preserve raw output. |
| PEG captures | committed named byte ranges | Yes: byte matches can split UTF-8 scalars. Final capture validation returns `ok=false` and an empty map when any nonempty range splits a character. Empty ranges remain valid. |
| Text formatting | `json` escape, `ansi`, `table`, `format` | Can contain Unicode; validity depends on preserving complete input scalars, not ASCII output. |
| Byte-preserving transforms | `std/string` case/pad/trim/repeat/replace | No — reassembles bytes of an already-valid string |
| Scalar re-encoding | `std/utf8`'s own encoder | No — it just validated the scalar |
| **Byte containers** | `crypto` digests, base64/base32/hex **decode** | Yes, and *legitimately so* |
| **Genuine ingest** | `stream.read_all_string`, reader/socket bytes | Yes |

The first four categories are the overwhelming majority and are valid
*by construction*. Returning `Option` from their constructor forces
hundreds of unwraps of something that cannot fail — which in practice
becomes `.unwrap()` noise and buys no safety at all.

So the constructor splits, on the Rust `from_utf8` /
`from_utf8_unchecked` model:

- **`string_from_bytes_unchecked(u8[]) -> string`** — the builtin,
  renamed from `string_from_bytes`. Same signature, same codegen, no
  validation. Its contract is that *the caller guarantees the bytes are
  well-formed UTF-8*.
- **`std/utf8.from_bytes(u8[]) -> Result[string, Utf8Error]`** —
  validating; the error carries the offset of the first bad byte.
  Ordinary Fern, deliberately *not* a builtin, so no backend has to
  learn to box a `Result` for it.

The old name is retired outright rather than kept as an alias, so
reaching for `string_from_bytes` is a compile error carrying a
migration hint at both replacements. The caller's guarantee is now an
unsafe obligation as well: both checkers refuse
`string_from_bytes_unchecked` and `string_from_bytes_range_unchecked`
outside an `unsafe` block (`E095`), and `unsafe { …; e }` gives a call
site its value. Safe code reaches a `string` from bytes only through
`std/utf8.from_bytes`.

#### What slice 2 does *not* do

It does not make the invariant true, and the boundary list this
decision originally carried — "`string_from_bytes`, file/socket reads,
env/args, FFI returns" — is incomplete in a way that matters. It misses
the stdlib's own **byte-container APIs**, which use `string` as a raw
byte bag and routinely hold bytes that are not UTF-8 at all:
`crypto.sha256_bytes` / `hmac_sha256` / `pbkdf2_sha256` /
`hkdf_*`, `decode`, `decode`, `decode`, and the
`tcp_recv` / `read_file` builtins (`random_bytes` has since moved to
`u8[]`). A 32-byte SHA-256
digest is essentially never valid UTF-8, so under a validating
constructor `sha256_bytes` would return `None` for almost every input.
These are not edge cases — `decode` of a PNG is the normal use.

Those APIs took the unchecked constructor when slice 2 landed. Making
the invariant *true* required migrating them off `string` to `u8[]` —
the correct end state, and exactly what D8 makes ergonomic, but a larger
change than the constructor split. That migration is **#5730**, whose
pure-Fern half is now done in three slices: std/hex decoders (#5743),
std/base64 + std/base32 decoders (#5746), and the coupled std/crypto +
encoder-input slice. Digests, derived keys, decoder outputs and encoder
inputs are all `u8[]`; the `*_hex` variants still return `string`,
because hex output genuinely is text.

The builtin half (tracked as #5714 after #5730 auto-closed) crosses the
checker and all four backends. `random_bytes` has moved: it returns
`u8[]` on every backend, in the same box shape as `__alloc_u8`.
`read_file` keeps its text signature, has its raw sibling
(`read_file_bytes(path): Result[u8[], IoError]` on every backend), and
BOTH compilers now validate: interp, x86-64, arm64 (both string ABIs,
Linux + Darwin), and wasm (preview-1 and -2) on the native
side, and the self-host's register lanes (`asmcore.rt_src_utf8_valid`,
plain Fern) plus its wasm p1/p2 lanes, all return
`Err(InvalidUtf8(path))` on malformed content — the case D9 predicted
and nothing emitted is now real on every lane. `tcp_recv(fd, max)`
returns `u8[]` (#7467). Builder and Reader text boundaries are covered in
the migration audit above.

`__memchr_bytes(bytes, byte, from)` searches a borrowed `[u8]` view without
allocating or constructing a string. The view can be an array, a range of an
array, or the bytes of a string. It returns the first matching byte index
at or after `from`, or `-1`. Negative starts clamp to zero; starts at or past
the end and byte values outside 0..255 return `-1`. Packed native arrays use
the existing vector scan kernels. Unpacked native arrays use bounded slot
reads; the primary WebAssembly implementation reads packed byte payloads.

`__rmemchr_bytes(bytes, byte, from)` searches backward in a borrowed view.
Oversized starts clamp to the final index; negative starts and invalid
needles return `-1`. It shares the packed native vector kernels and uses
bounded slot scans for unpacked arrays.

`__count_byte_bytes(bytes, byte)` counts matches in borrowed byte arrays
without allocating or constructing text. Invalid byte values return zero.
Packed native arrays reuse vector kernels; unpacked arrays use bounded
element-slot scans.

`__scan_set_bytes(bytes, from, set)` returns the first index at or after
`from` whose byte has a nonzero entry in `set`, or the input length. Its
input is a `[u8]` view, as is the input of `__scan_masks_bytes`.
Negative starts clamp to zero; bytes beyond the table are not members.
On x86-64 and arm64 the scan sorts 32 or 16 bytes at a time with two nibble
tables. A constant set gets its tables at compile time, in static data. Any
other set calls `__fern_scan_set`. That routine reads the first 16 bytes one at
a time, then it builds the tables from the set. The wasm32 kernel reads one
table entry for each input byte.
`__count_runs_bytes(bytes, inside, set)` counts transitions into membership.
Both borrow their byte arrays without constructing text.
Target, ownership, size and native measurement evidence is recorded in
[the membership-scan report](string-log/2026-10-03-byte-set-scans.md).

`__scan_masks(text, from, masks)` tests one, two or three probes at each
start. On x86-64 and arm64 the kernel reads two nibble tables for each probe.

Masks of `k` probes can give the one byte that each probe accepts, after the
tables. Such masks have 4 + 33k bytes. The kernel then compares the bytes of
the text with those bytes, which is less work for each block. Masks of each
other length use the tables. `std/regex` gives the bytes for a literal with no
letter in either case, and it uses three probes for such a literal.

`wc` keeps counted input and filename-list buffers as bytes, validates
filenames at their text boundary and preserves GNU counting rules. Target,
ownership, size and native measurements are recorded in
[the wc report](string-log/2026-10-03-wc-bytes.md).

`cat` keeps chunks and visible-character expansion tables as raw bytes.
GNU parity, ownership, size and native measurements are recorded in
[the cat report](string-log/2026-10-03-cat-bytes.md).

`tr` keeps input and operand sets as bytes and uses borrowed transformations.
GNU parity, ownership, size and native measurements are recorded in
[the tr report](string-log/2026-10-03-tr-bytes.md).

`cut` selects fields and byte ranges from raw records, accumulating long
records in a byte builder. Evidence is recorded in
[the cut report](string-log/2026-10-03-cut-bytes.md).

`fold` carries raw records and finds control bytes with one membership
scan for its selected mode. Evidence is recorded in
[the fold report](string-log/2026-10-03-fold-bytes.md).

`nl` numbers raw records and applies byte BRE matching without constructing
text from input bytes. Evidence is recorded in
[the nl report](string-log/2026-10-03-nl-bytes.md).

`od` keeps dump blocks, string searches and raw-byte diagnostics out of
text buffers, preserving the platform-specific NaN spelling. Evidence is recorded in
[the od report](string-log/2026-10-03-od-bytes.md).

`fmt` stores paragraph lines and word ranges as bytes and accumulates long
records in a builder. Evidence is recorded in
[the fmt report](string-log/2026-10-03-fmt-bytes.md).

`join` stores keys, records and disorder diagnostics as bytes, with builder
accumulation across reads. Evidence is recorded in
[the join report](string-log/2026-10-03-join-bytes.md).

`csplit` uses raw record buffers, byte BRE matching and raw output pieces. Evidence is recorded in
[the csplit report](string-log/2026-10-03-csplit-bytes.md).

BRE patterns can also be compiled directly from raw bytes, sharing the
existing parser and matching engine. Target and parser-cost evidence is in
[the raw-pattern report](string-log/2026-10-03-bre-byte-patterns.md).

`ptx` keeps records, escaped patterns, references and output ranges as bytes.
GNU parity, ownership and measured costs are recorded in
[the ptx report](string-log/2026-10-03-ptx-bytes.md).

`stat` formats escaped output, byte precision and raw diagnostics through
byte sinks. Evidence and platform limits are recorded in
[the stat report](string-log/2026-10-03-stat-bytes.md).

`printf` uses raw output for escaped bytes, character conversions, byte
precision and diagnostics. Evidence and platform limits are recorded in
[the printf report](string-log/2026-10-03-printf-bytes.md).

The shared copy engine keeps file data and sparse-block comparisons as
bytes for `cp`, `install` and cross-device `mv`. Target checks, allocation
and performance measurements are recorded in
[the copy report](string-log/2026-10-03-copy-bytes.md).

`shred` keeps overwrite buffers and partial writes in byte arrays, preserving
GNU random-source exhaustion boundaries. Target checks, size measurements,
native benchmarks and the existing Darwin terminal limitation are recorded in
[the shred report](string-log/2026-10-03-shred-bytes.md).

`uniq` keeps records and comparison keys in raw byte ranges, using a builder
for records that span reads. GNU parity, allocation checks, size and native
measurements are recorded in
[the uniq report](string-log/2026-10-03-uniq-bytes.md).

Base64, base32 and basenc keep raw input and decoded output in byte buffers
and release their lookup tables after successful runs. GNU error-prefix
corrections, target checks, size and native measurements are recorded in
[the base encoding report](string-log/2026-10-03-base-bytes.md).

`factor` scans raw tokens and quotes invalid bytes without decoding them.
Only validated ASCII digits become text for big-integer parsing. Token
carry uses a byte builder; correctness and measurements are recorded in
[the factor report](string-log/2026-10-03-factor-bytes.md).

The plain `cksum` algorithms read raw byte arrays and retain the accelerated
CRC kernel through a borrowing array intrinsic. Validation, code-size
attribution and GNU/uutils measurements are recorded in
[the cksum report](string-log/2026-10-03-cksum-bytes.md).

Streaming cryptographic digests also consume raw arrays through borrowing
entry points. Coverage and size measurements are recorded in
[the digest report](string-log/2026-10-03-digest-bytes.md).

`head` and `tail` use raw byte input, delimiter scans and output. Their
shared hold retains input blocks with a 64-bit byte count and releases
consumed blocks without repeatedly copying long records. Target checks and
allocation censuses pass; the remaining validation and measurement gates are
recorded in [the byte-stream report](string-log/2026-10-02-byte-streams.md).

`__sum_bytes_array(bytes)` and `__bsd_sum_bytes(bytes, seed)` reduce borrowed
byte arrays without converting them to text. The first wraps at 32 bits;
the second continues the 16-bit BSD checksum. Packed native arrays reuse
the existing kernels. `bsd_sum.BsdSum.update` and
`sysv_sum.SysvSum.update` borrow owned reader buffers and views through one method. Target, ownership, bootstrap, size and
native measurement evidence is recorded in
[the reduction report](string-log/2026-10-03-byte-reductions.md).

`sum` reads raw chunks and uses these array methods for both checksum
algorithms. Target, ownership, size and native measurement evidence is
recorded in [the sum report](string-log/2026-10-03-sum-bytes.md).

`__mismatch_bytes(a, ao, b, bo, n)` compares two borrowed byte ranges without
allocating or constructing strings. Each offset clamps to its array's bounds;
the count clamps to zero and the smaller remaining length. It returns the
first differing offset within those ranges, or the clamped count. Packed
native arrays share the string range-comparison vector kernels; unpacked
arrays use bounded slot reads. Either range can also be a `[u8]` view. A view
of string bytes uses the string kernel, and a view of an array uses the array
kernel. Tests cover every mismatch position around vector boundaries, all
byte values, extreme bounds, views, aliases and allocations.
`__mismatch_bytes_str(a, ao, s, bo, n)` is the same comparison between a byte
array and a string, with the same clamps and the same kernels, for a parser
matching wire bytes against a string it already holds (std/http's
`__bytes_are`).

`install -C` uses raw byte comparison. Target, ownership, bootstrap and GNU
parity checks pass. Current size and native measurements are recorded in
[the comparison report](string-log/2026-10-03-byte-compare.md).

`comm` keeps input chunks and retained line ranges in byte arrays, using the
same comparator and byte scans. Split lines accumulate in a byte builder;
diagnostics, column prefixes and totals remain text. GNU parity covers all
byte values, LF/NUL records, missing terminators, shared stdin, long common
prefixes and late ordering errors. Primary x86, ARM and wasm tests also
check balanced ownership, including the late ordering-error return.
The WASM descriptor-flags helper releases its scratch storage on both result
paths. Current target, size and native measurement evidence is recorded in
[the comm report](string-log/2026-10-03-byte-comm.md).

`expand` and `unexpand` keep input chunks and completed lines as bytes. A
partial line uses a raw builder, allocated on demand and freed when the line
is taken, so it no longer recopies its growing prefix on each read.
Current target, ownership, size and native measurement evidence is recorded
in [the tab utility report](string-log/2026-10-04-byte-tabs.md).

WASI filesystem errors retain borrowed filenames independently of their
callers. Dropping an `IoError` leaves the caller's filename valid; errors
without payloads release their temporary path. File-flags and symlink-read
helpers release scratch storage on both success and failure. Repeated
heap-path tests check the core-module allocation census, with additional
component coverage for file reads and writes.

`paste` keeps serial and parallel input chunks, pending column delimiters
and the shared stdin cursor as bytes. Delimiter cycling preserves each byte
of a UTF-8 option and skips NUL entries without changing the cycle.
Target, ownership, size and native measurement evidence is recorded in
[the paste report](string-log/2026-10-03-paste-bytes.md).

BRE patterns retain required literal prefixes as bytes, including prefixes
that end within a scalar. Its raw-input APIs share the text matching engine
and return byte offsets. `tac` uses these APIs for regex separators and raw
scans for literal separators; seekable windows, held streams and output
remain bytes. Target, ownership, size and native measurement evidence is
recorded in [the BRE report](string-log/2026-10-03-bre-bytes.md) and
[the tac report](string-log/2026-10-03-tac-bytes.md).

`Reader.read_chunk_bytes(n): Result[u8[], IoError]` provides owned raw input
on the bootstrap interpreter and native/wasm backends, and on the self-hosted
native and wasm command-module backends. It preserves NUL, malformed UTF-8
and split scalar encodings. A short read returns the bytes actually read;
EOF returns an empty array. Negative counts report an I/O error. A
zero-length read does not advance the cursor and preserves host errors,
including WASI Preview 1's possible `Interrupted` result. Closed handles
report an error. Retained arrays remain valid after subsequent reads and
closing the reader.

Whole-input helpers now preserve the same boundary. `read_all_bytes(reader)`
borrows a reader and returns owned bytes; `read_all_stdin_bytes()` consumes
and closes stdin. `read_input_bytes(path)` handles file and stdin operands.
Their text counterparts `read_all_stdin()` and `read_input(path)` return
`Result[string, IoError]`. They validate only after collecting the complete
input, so scalars split across reads remain valid. Malformed stdin returns
`InvalidUtf8("stdin")`; I/O failures never become successful partial text.
The example `tee` uses byte input and output, including true append opens
that preserve an existing file's arbitrary bytes.
Current target, bootstrap, allocation, size and native comparison evidence
is recorded in [the stdin report](string-log/2026-10-02-stdin-utf8.md).

`ByteLineReader` keeps buffered chunks and returned records in `u8[]`.
It scans for a byte delimiter, includes that delimiter when present, and
returns a final unterminated record. Records crossing chunk boundaries use
bulk builder appends. Each read answers a `Result`: `Ok` with `None` at end
of input, `Err` when the read failed. A failure that arrives behind a partial
final record is held, so the record is answered first and the error next.
Whole-input byte reads use the same bulk append operation.

`shuf` now uses bytes for input, reservoir records and random-source buffers;
echo operands remain text. Delimiter scans use `__memchr_bytes`, and regular
file sizes provide a buffer-capacity hint while reads still continue to EOF.
GNU parity covers malformed UTF-8, embedded NUL, newline and NUL delimiters,
repeat mode, reservoir sampling, missing final delimiters and long records.
The WebAssembly seek helper releases its syscall return buffer on success
and error; repeated seek tests and the file-input cases check for leaks.

Current target, ownership, bootstrap and performance results are recorded
in [the byte-line report](string-log/2026-10-02-byte-lines.md). The full unit suite
and all lint gates pass.

`ByteLineReader` keeps buffered chunks and returned records in `u8[]`.
It scans for a byte delimiter, includes that delimiter when present, and
returns a final unterminated record. Records crossing chunk boundaries use
bulk builder appends. Each read answers a `Result`: `Ok` with `None` at end
of input, `Err` when the read failed. A failure that arrives behind a partial
final record is held, so the record is answered first and the error next.
Whole-input byte reads use the same bulk append operation.

`shuf` now uses bytes for input, reservoir records and random-source buffers;
echo operands remain text. Delimiter scans use `__memchr_bytes`, and regular
file sizes provide a buffer-capacity hint while reads still continue to EOF.
GNU parity covers malformed UTF-8, embedded NUL, newline and NUL delimiters,
repeat mode, reservoir sampling, missing final delimiters and long records.
The WebAssembly seek helper releases its syscall return buffer on success
and error; repeated seek tests and the file-input cases check for leaks.

Current target, ownership, bootstrap and performance results are recorded
in [the byte-line report](string-log/2026-10-02-byte-lines.md). The full unit suite
and all lint gates pass.

The Fern interpreter also supports raw stdin reads; its file-handle opening
remains unsupported. `Reader.read_chunk(n): Result[string, IoError]` validates
the bytes returned by one physical read. Malformed or incomplete UTF-8
returns `InvalidUtf8("")` and consumes those bytes. It does not carry a partial
scalar into a later call or read beyond `n`; use the buffered `LineReader`
when scalars may cross input chunks. Binary consumers use `read_chunk_bytes`.
Valid text retains embedded NUL. Negative sizes fail before reading, and
zero-sized reads, EOF, closed handles and host I/O failures retain their
normal distinctions.

`Writer.write_bytes(bytes): Result[(), IoError]` and
`Writer.write_some_bytes(bytes): Result[i64, IoError]` borrow a byte view `[u8]`
without changing or retaining it. The former completes short writes and
reports an I/O error on zero progress; the latter returns the count from one
host write, which may be zero. Empty writes preserve host errors, and closed
handles report an error. WASI Preview 2 host writes use blocking chunks of
at most 4096 bytes. These methods have the same bootstrap
and primary compiled target coverage as the raw reader. The primary
interpreter bridges raw stdin reads and stdout/stderr writes through these
host methods, preserving arrays, counts and I/O errors. It also supports text
writes on those stdio handles. File-handle opening in that interpreter remains
outside this bridge. They never construct an unchecked string. Owned arrays
lend automatically; string and `str` byte views are accepted directly.
Primary byte-view slicing still copies, so this input contract alone does
not remove the cost of constructing a partial byte range.

`BufWriter.flush()` extracts an owned byte array and releases it after writing.
Byte writes, mappings and ranges can therefore flush arbitrary bytes or partial
scalar encodings without constructing a string. Direct string writes retain
their fast path; sticky write errors and close-error precedence are unchanged.
`BufWriter.write_bytes` borrows a raw array and retains the direct-write path
for a full block when its buffer is empty. `write_bytes_range` appends a
clamped byte range without constructing a temporary array. The write helper
borrows its input; the compiler releases fresh builder results after the
borrowing call. The shared writer corpus checks both paths, fresh arguments,
clamped/inverted ranges, retained aliases and sticky errors.

Both HTTP component adapters use `body_bytes()` and writes of at most 4096
bytes. The primary `std/wasi_http` adapter passes `u8[]` to the host's
`list<u8>` import; the bootstrap emitter forwards the packed array. Neither
converts binary bodies through a string. Each hands off the response before
writing its body, letting the host drain the stream under backpressure.
This closes the HTTP component adapters' part of #10948; the TCP, UDP and
file sinks still need byte-domain interfaces. See the
[HTTP byte validation and size report](string-log/2026-10-02-wasi-http-bytes.md).

The socket TRANSPORT followed. `tcp_recv_deadline` returns
`Option[u8[]]`, and `std/fetch` is byte-domain end to end: `send(req)`
and `plat.http(req)` answer `Result[HttpResponse, FetchError]` with the
body as `BodyBytes`, `(resp).body_text()` is the checked decode that
answers `Err(BodyError.NotUtf8)` for bytes that are not UTF-8, and `(resp).body_bytes()`
the body as it came. An upstream serves whatever bytes it likes, so a
text-typed response was a `string` this decision forbids.

The HTTP MESSAGE layer followed. A serve loop holds its buffer as
`u8[]` and parses it with `http.parse_request_bytes`; `HttpRequest.body`
is a `ByteStream` over the body's bytes, on every target and in the
wasi-http marshalling. The request line and header block are checked
where they become text: a method and a header name are tokens, so
ASCII by grammar; a header value may carry obs-text (RFC 9110 §5.5),
and it is admitted when the octets spell UTF-8 and refused with 400
when they do not; a path's escapes decode to bytes that have to spell
UTF-8 the same way (`/caf%C3%A9` is `/café`, `/%FF` is 400). The body is
read as text through `body_text(): Result[string, BodyError]`, whose
`NotUtf8` answers 400 through `ToResponse`, and `body_json` reads
through it; `body_bytes` is the body as it came.

Costs, stated honestly:

- **`s[a:b]` cannot split a code point.** It yields `Option[str]`:
  `Some` of the byte view when `0 <= a <= b <= len` AND both indices
  are code-point boundaries, `None` otherwise. Out of range is `None`
  too — the expression does not abort at all any more. The three
  options considered were error (Rust panics), snap to the nearest
  boundary (`floor_char_boundary`), and `Option[str]`; `Option[str]`
  won because Fern already prefers `Option` over trapping and it makes
  the hazard visible in the type. `spec/semantics.md` pins the rule as
  `ST-01` / `ST-02`.

  The snapping half of this **has landed** (#5634 slice 1):
  `std/utf8` ships `is_char_boundary` / `floor_char_boundary` /
  `ceil_char_boundary`. They are additive and say nothing about what
  `s[a:b]` does — they are how a caller reaches the boundary the
  expression now requires. `floor` never grows an index and `ceil`
  never shrinks one, so snapping a pair widens the slice to whole
  characters rather than truncating it, and both are total (0 and `len`
  are always boundaries) rather than `Option`-returning.

  The primitive/wrapper split for the flip **has landed too** (#5634
  slice 3, PR 1): builtin `slice_unchecked(s, a, b): str` is the OLD
  `s[a:b]` under its honest name (byte-indexed, exit-134 trap on OOB,
  no boundary check — the caller guarantees both indices are
  boundaries),
  and `std/string.slice_snap(a, b)` is the total sibling that clamps
  to `[0, len]` and snaps INWARD (`a` forward, `b` backward, `""` when
  they cross — identity on boundary indices, hence on all ASCII).
  Unlike the utf8 pair-snapping above, `slice_snap` never returns
  bytes outside the requested range. The boundary-safe bulk of the
  old `s[a:b]` callers moved to these two names under unchanged
  semantics, and the expression itself then flipped to `Option[str]`.
  The IR lowers the builtin onto the same `__str_slice` path as the
  expression's `Some` arm, so no backend carries new code for it, and
  `slice_unchecked` is now the only route to the exit-134 trap.

  The `std/string` byte-count helpers no longer split code points
  either (#5634 slice 3, PR 2): `take` / `drop` / `split_at` floor a
  mid-code-point cut to the boundary (preserving
  `take(n) + drop(n) == s`), `chunks` floor-snaps each cut and grows a
  chunk only when one code point is wider than the whole window, and
  `truncate` / `ellipsis` floor-snap the kept prefix — at most the
  requested byte budget, never more. All are identity on boundary
  counts, hence on all ASCII.

  `std/fuzz` is byte-based (#5634 slice 3, PR 3): seeds are `u8[][]`,
  targets take `u8[]`, and the corpus loaders return `Result[u8[][],
  IoError]` — the mutator's whole job is manufacturing arbitrary byte
  sequences, which a valid-UTF-8 `string` cannot carry. A target that
  parses text bridges at its own edge with `utf8.from_bytes`
  (validated) or `string_from_bytes_unchecked`.
- **Ingest paths pay a validation scan — measured, and the cost was an
  artifact.** This decision assumed the scan was near-free. As written
  it was not: `is_valid_utf8` looped over `utf8_decode_at`, whose
  `Option[(i32, i32)]` result allocates and refcounts a tuple box *per
  code point*. Validating a 346 KB ASCII JSON body cost **~48 ms** —
  1.9× the cost of *parsing* the same body — which would have been a
  bad thing to discover after committing every ingest path to it.

  The overhead was the boxed return, not the validation. Scanning
  continuation bytes inline (same strictness, same accepted language)
  took it to **~1.5 ms**, ~31× (#5723). Against a handler that reads a
  body and parses JSON (x86-64, native):

  | Body | validate | `json_parse` | validation overhead |
  |---|---|---|---|
  | 1 KB | 4 µs | 71 µs | **+5%** |
  | 16 KB | 72 µs | 1,190 µs | **+6%** |
  | 340 KB | 1.6 ms | 25.5 ms | **+6%** |

  A flat ~5–6% of parse time, which is the "cheap" this decision
  assumed. Still short of `simdutf`-class multi-GB/s — that needs SIMD
  and this is a scalar loop — but the right order of magnitude, and the
  scan is no longer the reason not to validate.

  **Those bodies are pure ASCII, and the cost is not flat once they are
  not.** Re-measured for #5634's acceptance on a handler that reads a
  4 KB body and parses it 200 times, comparing `utf8.from_bytes` against
  `string_from_bytes_unchecked` on the SAME body (x86-64, native):

  | Body | callgrind Ir | wall, best of 7 |
  |---|---|---|
  | ASCII only | +1.2% | **+0%** (4.67 vs 4.67 ms, within noise) |
  | mostly ASCII, non-ASCII text in one field | +39.6% | **+24%** (4.67 vs 3.76 ms) |

  Wall time is the number to trust where the two disagree, per
  `scripts/perf-bench`: Ir counts a 16-byte vector op as one
  instruction, so it flatters the ASCII path and overstates the
  multibyte delta.

  The cause is spacing, not volume. Only ~5% of the second body's bytes
  are non-ASCII, so a per-byte decoding cost cannot explain a 24% swing.
  `__ascii_run`, the SIMD kernel that clears the runs BETWEEN multibyte
  sequences, is tuned for "a 2-byte codepoint every 1 KB" — the run
  length its 63× came from. Prose with accented words or CJK puts one
  every ~17 bytes, about one vector block, so the kernel is re-entered
  constantly and its fixed cost stops being amortised.

  This does not reopen D9: a fifth of a parse on the least favourable
  realistic body is still a cost worth the invariant, and an ASCII body
  — the common case for machine-generated JSON — pays nothing
  measurable. It does mean the "flat ~5–6%" above should be read as the
  ASCII figure rather than the figure.

  **Where that cost actually sits, by attribution rather than by
  inference.** The paragraph above blamed `__ascii_run`'s entry cost and
  said that was the next optimisation. Profiling says otherwise, and the
  guess was wrong by an order of magnitude in priority. Callgrind over
  the two `bench/utf8_ingest_*` programs, x86-64, `-O -g` so
  symbols resolve:

  | | Ir | share of the validation delta |
  |---|---|---|
  | `is_valid_utf8` (self) | 7,283,400 | **82.7%** |
  | `__fern_ascii_run` | 1,537,400 | 17.5% |

  Delta = 30,935,190 − 22,126,190 = 8,809,000 Ir (+39.8%, which is the
  +39.6% row above reproducing). `__ascii_run` runs 33,800 times at 45.5
  Ir per call, so its whole prologue is 8.1% of the delta and shaving
  five instructions off it buys **1.9%**. That is not the next
  optimisation.

  The 82.7% is not the decode algorithm either. Disassembling the loop
  shows the default x86-64 emitter is a STACK MACHINE: one `s[i]` is 16
  instructions, including a `push`/`pop` pair to shuffle operands and a
  fresh SSO test plus data-pointer derivation, repeated per index. The
  validator reads `s[i]` several times per codepoint, so the operand
  traffic — not the branching, not the kernel — is the cost.

  That points at codegen, not at this file. `-backend ssa` is the
  existing answer (register allocation instead of the stack-machine
  emitter) and is NOT available for x86-64 today: `arm64-linux` and
  `wasm32-wasi` only. Widening it is a roadmap decision, not a
  string-layer one.
- Non-UTF-8 filesystem paths become unrepresentable. See D10.

The payoff: `std/utf8`'s `is_valid_utf8` stops being something callers
must remember, `.chars()` can skip validity checks, and the "é is a
hazard" framing in #5552 becomes "é is data".

### D10 — No `OsStr`. Document the UTF-8-path assumption instead. **LANDED** (#5635)

Rust needs `OsStr`/WTF-8 because Windows paths are UTF-16 with lone
surrogates and Unix paths are arbitrary bytes. Fern's targets are Linux,
macOS and WASI. The honest position is: **Fern assumes paths are valid
UTF-8**, that this is a deliberate simplification, and that a path
containing invalid UTF-8 is a boundary error rather than a value — the
same honesty `FLOAT-SEMANTICS.md` / `INTEGER-SEMANTICS.md` apply to
their domains.

Now written down in three places, chosen so the reader meets it where
the assumption actually bites:

- **`std/path`'s header** — the full statement: no `OsStr` and none
  planned, why (a second string type costs more across the language
  than the cases it buys), and what to do instead — work on raw bytes
  via `s.as_bytes()`'s non-copying `[u8]` view (D8) and the byte-level
  file APIs.
- **`std/io`'s header** — the syscall boundary its `path` argument
  crosses, pointing back at `std/path`.
- **`read_dir`'s builtin signature** (`internal/check/checker`) — the entry
  point where a non-UTF-8 name would actually arrive from the OS.

This is load-bearing for D9 (#5634): once `string` is guaranteed
well-formed, "what happens when `read_dir` returns a name that isn't
UTF-8" needs an answer on the record, and that slice now inherits a
decision instead of having to make one.

### D11 — Fix the lexer, and decide identifiers explicitly. — **LANDED (#5628)**

**Decided: identifiers are ASCII-only.** The lexer now classifies with
explicit ASCII predicates instead of handing raw bytes to
`unicode.IsLetter`, and reports the real character:

```
let café = 7;   // error: identifiers must be ASCII; found 'é'
let cafê = 7;   // same error — it no longer compiles
x — 1           // error: unexpected character '—'
let x = \xff;   // error: invalid UTF-8 byte 0xFF
```

Non-ASCII stays free in string literals and comments. The caret lands on
the first byte of the offending character rather than a continuation
byte. `unicode.IsSpace` on a raw byte also went — it matched 0x85 and
0xA0, which are continuation bytes, not spaces.


§1's bug. Whatever the policy, the current behaviour — Latin-1
predicates applied to UTF-8 continuation bytes, so `cafê` compiles and
`café` doesn't — is a bug.

Recommendation: **ASCII-only identifiers**, decoded properly, with a
clear diagnostic ("identifiers must be ASCII; found `é`") that points at
the *character* rather than a continuation byte. Rationale: it's what
Fern already (accidentally) almost does, it's trivially specifiable, and
it dodges the confusable/bidi security surface (UTS #39, UAX #31) that
Rust had to write an RFC and a lint for. If Unicode identifiers are
wanted later, the upgrade path is UAX #31 `XID_Start`/`XID_Continue`
plus a confusables lint — additive, and a decision worth making on
purpose rather than by byte-classification accident.

Either way the lexer must decode UTF-8 properly to produce the
diagnostic, so the fix is the same work.

### Non-goals

- **Collation** (UCA / locale-aware sorting). Enormous data, needs
  locale, and `sort` on strings by byte order is the right default for
  CLI/handler work. If it ever lands it's a separate package.
- **Encoding conversion** (latin-1, Shift-JIS, …). UTF-8 in, UTF-8 out.
- **Encoding-tagged strings** (Ruby). Universally regretted.
- **Bidi / shaping / rendering.** Not a language concern.
- **Locale-sensitive case by default** (Java's mistake). D4.

---

## 6. Sequencing

Ordered by (payoff ÷ blast radius), and by what unblocks what.

Tracked as epic #5626; issue numbers below.

| # | Slice | Depends on | Notes |
|---|---|---|---|
| 1 | **D7** (#5627) — static tables + range coalescing + ASCII fast path — **DONE** | — | Pure win; made `std/unicode` usable at all (176 KB → 27.8 KB, 22× → parity). Prerequisite for D3. |
| 2 | **D11** (#5628) — lexer UTF-8 fix + identifier policy — **DONE** | — | Self-contained bug fix; correct diagnostics. Identifiers are ASCII-only. |
| 3 | **D2** (#5629) — the `char` type — **DONE** | — | Checker + `std/utf8` + `std/unicode` signatures. Big but mechanical; unblocks honest naming everywhere. |
| 4 | **D3 + D4** (#5630) — flip the default, full case mapping — **DONE** | 1, 3 | Touches the self-host builtin (`irlower.fern` / `asmcore.fern`) **and** the native stdlib — see D3's implementation note. Differential coverage required. |
| 5 | **D5** (#5631) — normalization + `eq_canonical` — **DONE** | 1 | Shipped `nfc`/`nfd`/`eq_canonical`/`is_nfc`/`is_nfd`. NFKC/NFKD declined — a second full table for a lossy transform. |
| 6 | **D8** (#5632) - `[u8]` string view - **IMPLEMENTED** | - | Allocation-free primary runtime, consumer checks and typed frontend escape diagnostics validated and merged. |
| 7 | **D6** (#5633) — grapheme segmentation — **DONE**; word segmentation followed under #5552 | 1, 3 | Opt-in. NOT the largest table after all (~17 KB vs normalization's ~58 KB). Returns `str[]` views (was `string[]` until #5695 was fixed). Word_Break coalesces to 1085 ranges, ~13 KB; a program that does not segment words is byte-identical to one built before it existed. |
| 8 | **D9** (#5634, #5714): the UTF-8 validity invariant, **IMPLEMENTED** | 6 | Producer migrations landed, including builder/Reader boundaries, PEG captures and private HTTP buffers. The audit and linked reports record contracts and validation evidence. |
| 9 | **D10** (#5635) — document the path assumption — **DONE** | — | Doc-only. Stated in `std/path`, `std/io`, and `read_dir`'s builtin signature. |

#5552 as filed maps onto slices 1, 4, 5, 6, 7. Its step 1 (document the
ASCII contract) is already done (#5620). Its one deliverable that no
slice covered — UAX #29 **word** boundaries, which D6 scoped to
grapheme clusters — landed against #5552 directly.

---

## Sources

- [SE-0464: UTF8Span — Safe UTF-8 Processing Over Contiguous Bytes](https://github.com/swiftlang/swift-evolution/blob/main/proposals/0464-utf8span-safe-utf8-processing.md)
- [UTF-8 String — Swift.org](https://www.swift.org/blog/utf8-string/)
- [ICU4X 2.0 released — The Unicode Blog](http://blog.unicode.org/2025/05/icu4x-20-released.html)
- [ICU4X data management tutorial](https://icu4x.unicode.org/2_0/tutorials/data-management/)
- [Roc — Str builtins](https://www.roc-lang.org/builtins/Str) and [Roc FAQ](https://www.roc-lang.org/faq)
- [MoonBit updates 2025-02-10](https://www.moonbitlang.com/updates/2025/02/10/index) / [2025-03-24](https://www.moonbitlang.com/updates/2025/03/24/index) (UTF-16 storage, `@string.View`)
- Fern, in-tree: `docs/SSO-PLAN.md`, `docs/RC-STRINGS-PLAN.md`,
  `docs/LANGUAGE-DIRECTION.md`, `docs/STDLIB-ROADMAP.md` §17,
  `internal/stdlib/std/string.fern.md`, `internal/stdlib/std/utf8.fern.md`, and `internal/stdlib/std/unicode.fern`,
  `cmd/unicodegen/main.go`, `internal/syntax/lexer/lexer.go`,
  `compiler/{semsource,asmcore}.fern`

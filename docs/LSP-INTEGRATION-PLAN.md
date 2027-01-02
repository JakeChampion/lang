# The language server: `fern -lsp`

Status: [reference] shipped as `fern -lsp`.

`fern -lsp [-target T] [-embed DIR] [stdlib-root]` runs the compiler as a
language server on stdin and stdout (#6641): diagnostics, formatting, hover,
go-to-definition, completion, signature help, document symbols, inlay hints,
references, rename, semantic tokens, code actions, type definition,
implementation, document highlight, call hierarchy, workspace symbols, folding
and range formatting. The shipped `fern` carries it with its stdlib. The VS Code
extension (`editors/vscode`) spawns it, the configurations in `editors/` start it
from Neovim, Helix, Zed and Emacs, and the browser playground runs it as
`playground.wasm -lsp` (below).
Post-MVP performance work is surveyed in `IDE-COMPILATION-RESEARCH.md` and
tracked in [#4415](https://github.com/JakeChampion/lang/issues/4415).

## The server

- **The wire** is `compiler/lsp.fern`. It does Content-Length framing
  over `stdin()`, JSON-RPC through `std/json`, the UTF-16 position conversion
  (#8468) and file:// URIs to paths. It knows nothing of the compiler.
- **Diagnostics are `-check`'s findings.** `fern.fern`'s `check_source` runs
  `-check` on an entry's text and returns its findings (`Finding`, a
  `util.Diag` plus whether it is a warning) instead of printing them. `-check`
  prints that list and the server publishes it, so there is one pipeline, not
  a copy. A file:// document is checked as the file it names, so its imports
  resolve beside it.
- **A check runs in a worker** (`lsp_session`), so the server reads the next
  message while it runs. A check starts only when no message waits, so
  changes that arrive together get one check, of the last text. A change
  stops the check that runs, because its result is for an old text. The
  server checks the oldest text first. A change can name a range of the text
  (`textDocumentSync` 2) or have the whole text. The server answers
  `shutdown` after the last check, so a client that writes a whole session
  gets its diagnostics. The worker takes its heap with it, so the server
  holds only what the requests read. On WASI the check runs before the server reads the next message.
- **An edit in the body of one function gets a quick check first.** After a
  full check, the server loads the document (`Live` in `fern.fern`).
  `lspedit.edited` puts a change into that load: it parses only the changed
  function again. The quick check then checks the bodies of the changed
  functions. When one of them had a finding, the check reads the declarations
  too. For each other function it uses facts that the full check found
  in the body (`Facts` in `fern.fern`): what the function borrows, hands back
  and stores, and if it returns. The check also finds the facts of the changed
  functions. When these are new and a function that they call can reach
  them, the check reads all functions that they reach
  (`treeshake.part_of`). The server does the first kind of check itself,
  because a worker copies each page of the document that it touches. The
  second kind runs in a worker. The check publishes its
  findings together with the old findings of the other functions, at their new
  lines. The full check starts when no change comes for 150 ms, and its
  findings replace them. Thus a
  defect of the quick check cannot stay. The text of a finding can differ in
  the quick check: a list of methods has only the loaded ones. A
  literate document gets only the full check.
- **Any other edit gets a quick check that loads the text first.** This is an
  edit of a declaration, of more than one function, or of a body that does not
  parse. A worker parses the new text (`lsp_text_found`). When the imports are
  the same, it merges the text with the modules that the server has. It then
  checks the declarations, the functions that changed, and the functions that
  name a changed declaration (`lspdecls.changed_names`). The other functions
  keep their facts and findings. The full check alone reads a change that the
  facts cannot hold.
- **`FERN_DEBUG_LSP=1`** writes to stderr which check ran, and if its findings
  are new. `TestSelfHostLSPRandomEditsX86_64` uses it to compare the two
  checks after random edits.
- **Workspace mode.** Every open file:// document stands in for its file on
  disk wherever an import reaches it, a manifest dependency's modules
  included (`modloader.Buffers`). A finding belongs to the module its
  position is numbered in, a literate module's to its document. A check
  publishes the findings in every open module it loaded, not only the
  document that changed, so a module whose import changed under it is
  brought up to date at the next check that loads both. An open document
  the check did not load keeps what its own check published.
- **Formatting is `-fmt`'s** (`format_text`: a `.fern.md` document's chunk
  bodies, or the whole source). A `.fern` document that does not parse gets
  no edit; its published diagnostics carry the parse errors `-fmt` reports.
  The server gives no edit when the check of `-fmt` finds a difference
  (`fmt_difference`, `docs/FMT-CHECK.md`).
- **Hover and go-to-definition** (`compiler/lspquery.fern`) answer from what
  the server loads for the first request after a change: the bundle and each
  module's text. That request also builds the checker's view of
  the bundle (`checker.query_view`: the module as `check_module` types it and
  its tables); later requests reuse it. The name under the cursor is found
  among the module's tokens and read off the syntax tree at that token's
  position — an identifier, a qualified `alias.name`, a field or method after a
  `.`, a struct literal — or, where no node is, as a type written in an
  annotation. Its type comes from the checker's scope at that statement, walked
  with `bind_stmt` through every enclosing block, arm, loop and lambda, and a
  local is told from a global by `lexical.resolve_func`. Only the requesting
  document's own module is searched, so a sibling's name at the same position
  never answers. A literate document's positions go through its line map both
  ways. The hover text reads `(var) x: i32`,
  `function add(i32, i32): i32`, `struct Point { x: i32, y: i32 }`,
  `(variant of Color) Red`, `(method on Point) …` or `(from util) …`, with
  another module's types spelled as the importing module writes them
  (`util.Point`, or `u.Point` under `import "./util" as u`). Hover
  covers constants, a lambda's parameters and enum-qualified variants too. A
  definition lands on the declared name; one into another module names that
  module's file, one into the stdlib the stdlib file under the root; and a
  name with no declaration (`Some`) has none.
- **Completion, signature help, document symbols and inlay hints**
  (`compiler/lspassist.fern`) read the same view, tokens and scopes.
  Completion is asked again after `.`, signature help after `(` and `,`.
  Completion offers the enclosing function's bindings — every one, a loop's,
  an arm's and a lambda's included, typed where it is bound, and none once
  the cursor is past the function's body — then the module's functions,
  constants, structs, enums and variants, `Option` and `Result`, and the
  keywords, sorted by label.
  After a `.` it offers what can follow instead: a module's exports after its
  alias, an enum's variants, or the fields and methods (declared, built-in and
  std/array's) of the value before it, typed from the tree or, while the access
  does not parse yet, from the binding it names. Signature help finds the call
  from the tokens before the cursor, so strings and comments are skipped
  exactly, and resolves its callee as hover does: a function, a module's
  function or a method; a call that does not parse falls back to the function
  its spelling names. The outline lists the document's own functions, methods,
  structs with their fields, enums with their variants, and constants. An inlay
  hint is the type of each `let` that writes none, for the functions in the
  requested range. Signature help covers methods and other modules'
  functions, names a parameter by its offsets rather than by text (which
  `add(i32, i32)`'s two parameters share), and gives none inside brackets in
  the arguments. An outline entry spans its whole declaration with its name
  selected, holds methods and no built-in structs, and gives a field and a
  destructured name their own positions. A hint names an imported type as
  the document writes it (`util.Kind`). A literate document has an outline
  and hints.
- **References and rename** (`compiler/lsprefs.fern`) resolve the name at
  the position, or the declaration whose name it is, to what it names: a
  local binding (by `lexical.resolve_func`'s symbol, so shadowing is
  respected), a module-level function or constant, a struct or enum, a
  variant, a field or a method. Each kind is found where the tree has it — an
  identifier, a member after a `.` typed by the scope its statement is checked
  in, a struct literal's field (the parser now records each field name's
  position), a variant at any depth of a match arm's, `if let`'s or
  `let … else`'s pattern (the parser flattens a nested pattern into matches
  that all stand where the whole pattern does, so the pattern's tokens are
  searched) — and placed on the token spelling it, so a node synthesised at a
  borrowed position never answers. A type is found among the tokens of each
  module that can name it, bare or behind an alias. References cover every
  module the document's check loaded, so a name from another module is found
  in both, and a rename edits each file; they reach no module that check did
  not load. A declaration is placed on its name, and a request on a
  declaration's own name answers; a local is the binding a name reads, not
  every like-named local of the function, and a parameter's declaration is one
  of its places; `includeDeclaration` is honoured; and a rename to a name that
  is not an identifier, or of something with no declaration (`Some`) or
  declared in the stdlib, is refused (null). `prepareRename` gives the name and
  its place, or null for a name that a rename refuses.
- **Traits** have the same requests as types. A method of a trait is one thing
  for references and rename: the declaration in the trait, the method of each
  `impl`, and each call. A call on a value of a bounded type parameter or of a
  `dyn` type goes to the declaration in the trait. The outline shows each trait
  with its methods, and it leaves out derived and inherited methods, because
  the document has no text for them.
- **Type definition, implementation, highlights and calls**
  (`compiler/lspnav.fern`) use the same targets. The type definition of a value
  of type `Option[T]`, `T[]` and similar is the one of `T`. The implementations
  of a trait are its `impl` heads and the types that derive it. The ones of a
  method of a trait are the methods of these `impl`s. The incoming calls of a
  function have the same limit as its references: they reach only the modules
  that the check of the document loaded.
- **Folds and the order of imports** read the tokens only, so they also answer
  for a program that does not check. A code action of the kind
  `source.organizeImports` sorts each run of `import` lines by path, puts the
  modules of the package last, and removes an import that is there twice.
- **Optimization remarks** ([REMARKS.md](REMARKS.md)). The command
  `fern.remarks`, which a code action of the kind `source.remarks` gives, shows
  or hides them. A worker builds the program of the document after its full
  check. Each open document of the program then has its remarks as diagnostics
  of the severity `Information`. A change of a text removes the remarks of that
  document until the next build. Without the command, the server builds nothing.
- **Range formatting** formats the document and returns the changes that touch
  the range, each with whole lines.
- **Workspace symbols** (`compiler/lspworkspace.fern`) read the lines of each
  Fern file in the folders of the workspace. They do not parse, because a
  workspace can have thousands of files. An open document gives its own text.
  Directories that start with `.` and `node_modules` are left out. An answer
  has 256 names at most, and the exact names are first.
- **Semantic tokens** (`compiler/lsptokens.fern`) use a twelve-type legend
  with no modifiers. Each name a module writes is classified from the tree
  (identifiers by the checker's tables, members, struct literals and their
  fields, assignment targets, arm variants), then each declaration's name from
  the outline, then the types an annotation writes from the tokens, first
  classification winning. Declarations, parameters and bindings are
  classified where they are declared, a built-in function as a function and a
  type parameter as a type; what cannot be classified is left out, and
  `keyword` is never emitted.
- **Code actions** are quick fixes from a diagnostic's `data`. The checker
  attaches a fix (`util.Diag.fix`) to 21 codes. `-check` prints its title as a
  `help:` line, and `-check -fix` writes the safe ones into the files. A fix is
  a list of edits. Each edit has a position and a `util.Place`, which says what
  it replaces there or what it follows. The checker has no end positions, so
  `compiler/codefix.fern` finds the place of an edit in the text. A code action
  names the diagnostic as the client sent it.
- A publish goes out only when a document's diagnostics change, and didClose
  clears them. The exit codes are the spec's: 0 for `exit` after `shutdown`,
  1 for `exit` without it, and 2 for input that cannot be framed.

Measured on a 4-core x86-64 container on 2027-01-01, from a change to its
diagnostics. The first program has 58 lines and imports `std/array`. The second
is `examples/android/counter/app.fern`, which imports `std/android/ui`.

| | Small program | `counter` |
| --- | --: | --: |
| A change that adds an error | 0.07 s | 1.2 s |
| A change that removes it | 0.09 s | 1.9 s |
| The last of 11 changes in one second | 0.09 s | 1.6 s |
| Memory of the idle server | 12 MB | 30 MB |
| The same, after a request loaded the program | 37 MB | 115 MB |

Before, the server did each check itself, one after the other. The last of the
11 changes then took 1.9 s and 42.5 s. The server held 51 MB and 219 MB.

The requests cost, on the same container on 2027-01-02, for the 75,000-line
`compiler/checker.fern`. Each is one measurement after the first request, which
builds the view and takes 1.2 s. "Before" is the server that read the tokens of
the module again for each request.

| Request | Before | Now |
| --- | --: | --: |
| Hover | 96 ms | 12 ms |
| Definition | 87 ms | 12 ms |
| The 1,700 references of `Scope` | 350 ms | 34 ms |
| Inlay hints of 50 lines | 133 ms | 3 ms |
| The whole outline | 161 ms | 75 ms |
| The semantic tokens of the module | 636 ms | 323 ms |
| Type definition, implementation, prepared rename | | 13 to 32 ms |
| Incoming calls of `type_at`, from 45 functions | | 37 ms |
| The folds of the module, 22,033 | | 60 ms |
| Range formatting of 10 lines | | 321 ms |

The server held 324 MB after the requests of the last column, and 290 MB after
the ones of the "Before" column. A search of the workspace symbols of this
repository, 7,049 files and 95 MB, takes 0.06 to 0.17 s. The first search after a start reads the files from the disk, and one
took 9.4 s.

`internal/testing/e2ecompiler/self_host_lsp_test.go` gates it (`TEST-GATES.md` has the
row), with `self_host_lsp_hover_test.go` for hover and definition,
`self_host_lsp_complete_test.go` for completion, signature help, document
symbols and inlay hints, `self_host_lsp_refs_test.go` for references,
rename, semantic tokens and code actions, and `self_host_lsp_nav_test.go` for
the other requests, every answer written out as data.
The diagnostics are held to:

- **`-check`, across the whole conformance corpus.** Every finding in the
  document is published, at its position, with its code and message, and
  nothing else is.
- **A curated corpus of placements.** Non-ASCII before a position, CRLF, a
  positionless refusal, a top-level const, sibling and stdlib imports, a
  visibility error in a sibling, document sync, and formatting, each answer
  written out. They are the answers the Go language server gave for the same
  documents before it was deleted, on 2026-10-15.

## In the browser

The playground runs the same server: `compiler/playground_run.fern`'s `-lsp`
mode calls `fern.serve_lsp_in_memory`, which reads the stdlib from the
driver's embedded bundle as files under `/stdlib` instead of from disk. A
page hands a WASI instance its stdin as one buffer and gets nothing back until
it exits, so the page (`web/index.html`) replays a whole session per question
on its own `web/driver-worker.js`: initialize, open the document with the
editor's text, ask — a hover, a completion, or nothing when it only wants the
diagnostics — then shut down. Every session publishes the document's
diagnostics, so any answer refreshes the Problems panel too. The page has no
filesystem, so `web/wasi-shim.js` answers every path with EBADF and the
server's manifest probes find nothing, as under `wasmtime` with no `--dir`.

Replaying the protocol, rather than a request mode of the driver's own, means
the page and an editor get their answers from one implementation through one
wire; the cost is that every question re-checks the document. Measured in
Node 22 through `web/wasi-shim.js` (2026-10-15): a session for a program
importing `std/i32` takes about 0.35 s, one importing `std/platform` about
3.6 s. Carrying the server adds 0.4 MB to `playground.wasm` (11.6 MB).

What the next slices add:

1. Imports parsed once and reused across checks.
2. Completion's bindings are the whole enclosing function's; offering only
   those in scope at the cursor needs statement extents the syntax tree does
   not record. A rename edits only the modules the requesting document's check
   loaded.

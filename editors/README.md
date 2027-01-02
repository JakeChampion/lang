# Fern in editors

Each configuration here starts the language server `fern -lsp`, so `fern` must
be on the `PATH`. `make build` writes it to `bin/fern`. The section "Language
server" of the [tooling page](../site/src/content/docs/reference/tooling.md)
lists what the server does.

| Directory | Editor |
| --- | --- |
| `vscode` | Visual Studio Code: see its own README |
| `nvim` | Neovim 0.11 or later |
| `helix` | Helix 25.07 or later |
| `zed` | Zed |
| `emacs` | Emacs 29.1 or later, built with tree-sitter |
| `tree-sitter-fern` | The grammar that the last four use |

Run the commands of each section in the root of the repository.

## Neovim

Build the parser, then add the directory as a package:

```bash
mkdir -p editors/nvim/parser ~/.local/share/nvim/site/pack/fern/start
cc -shared -fPIC -O2 -I editors/tree-sitter-fern/src \
  editors/tree-sitter-fern/src/parser.c -o editors/nvim/parser/fern.so
ln -s "$PWD/editors/nvim" ~/.local/share/nvim/site/pack/fern/start/fern
```

The package gives colours, folds and the language server. A literate document
(`.fern.md`) has the filetype `markdown.fern`, with the colours of Fern in its
code.

## Helix

Build the parser, copy the queries, and add the languages to your configuration:

```bash
mkdir -p ~/.config/helix/runtime/queries ~/.config/helix/runtime/grammars
cc -shared -fPIC -O2 -I editors/tree-sitter-fern/src \
  editors/tree-sitter-fern/src/parser.c -o ~/.config/helix/runtime/grammars/fern.so
cp -r editors/helix/queries/. ~/.config/helix/runtime/queries/
cat editors/helix/languages.toml >> ~/.config/helix/languages.toml
```

`hx --health fern` shows if each part is there.

## Zed

Install Rust with `rustup`. In Zed, run the command `zed: install dev extension`
and select the directory `editors/zed`. The extension has no support for
literate documents.

## Emacs

Build the parser:

```bash
mkdir -p ~/.emacs.d/tree-sitter
cc -shared -fPIC -O2 -I editors/tree-sitter-fern/src \
  editors/tree-sitter-fern/src/parser.c -o ~/.emacs.d/tree-sitter/libtree-sitter-fern.so
```

On macOS the name of the file ends with `.dylib`. Then add this to your
configuration, with the path of the repository:

```elisp
(add-to-list 'load-path "/path/to/lang/editors/emacs")
(require 'fern-ts-mode)
(add-hook 'fern-ts-mode-hook #'eglot-ensure)
```

## The grammar

`tree-sitter-fern/grammar.js` follows `spec/grammar.ebnf`. After a change:

1. Run `tree-sitter generate --abi 14` in `tree-sitter-fern`. Emacs 29 reads no
   later version of the format.
2. Add a case to `tree-sitter-fern/test/corpus` if the shape of a tree changes.
3. Run `scripts/editor-queries`. It writes the queries of each editor from
   `tree-sitter-fern/queries`, because the editors use different names.
4. Run `go test ./internal/syntax/grammar`. It parses each Fern source of the
   repository, and it checks the generated files.

Zed gets the grammar from a commit. When a query needs a new node, set `rev` in
`zed/extension.toml` to a commit that has the new grammar.

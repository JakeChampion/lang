---
title: Install
description: Get the Fern toolchain — prebuilt binaries or a one-command build from source.
sidebar:
  order: 1
---

At the end of this page, `fern` is on your `PATH`, and one program runs
three ways: in the interpreter, as a native binary, and as WebAssembly.

There are two ways to get `fern`: download a prebuilt binary, or build
it from source with `make`.

## Option A — prebuilt binary (fastest)

A rolling [**nightly release**][nightly] is rebuilt from `main` once a
day, at 06:00 UTC, with statically-linked binaries. The install script
selects the one for your computer:

```bash
curl -fsSL https://fern-lang.netlify.app/install.sh | sh
```

The script checks the SHA-256 of the download. When the GitHub CLI is
installed and logged in, it also checks the build provenance with
`gh attestation verify`. It puts `fern` in `~/.local/bin`, and does not
change your shell configuration. `FERN_INSTALL_DIR` selects a different
directory. [Read the script](https://github.com/JakeChampion/lang/blob/main/site/public/install.sh)
before you run it. To update `fern` to the newest nightly, run the same
command again.

To do the same steps by hand, get the asset for your platform:

| Platform              | Asset                          |
| --------------------- | ------------------------------ |
| Linux x86-64          | `fern-linux-x86_64.tar.gz`     |
| Linux arm64           | `fern-linux-arm64.tar.gz`      |
| macOS (Apple Silicon) | `fern-darwin-arm64.tar.gz`     |

```bash
# Linux x86-64 — swap the asset name for your platform.
curl -fsSL -o fern.tar.gz \
  https://github.com/JakeChampion/lang/releases/download/nightly/fern-linux-x86_64.tar.gz
tar -xzf fern.tar.gz
install -m755 fern ~/.local/bin/fern    # anywhere on your $PATH
```

Each asset ships a `*.tar.gz.sha256` alongside it if you want to verify
the download. [Verify a download](../../reference/verify/) also has the command
for the signed attestation. The archive holds the one `fern` binary: the compiler, written
in Fern, with its standard library inside it, so it needs nothing beside it
and no network. On first use it unpacks that standard library into a
cache directory (`$FERN_CACHE_DIR`, else `~/Library/Caches` on macOS and
`$XDG_CACHE_HOME`, else `~/.cache`, elsewhere). [Releases](../../releases/) covers what the nightly channel
promises and how to pin a build.

## Option B — build from source

```bash
git clone https://github.com/JakeChampion/lang
cd lang
make build                           # writes bin/fern
install -m755 bin/fern ~/.local/bin/fern
```

Building needs `make`, `curl` and nothing else: `make build` downloads the
earlier compiler pinned in `bootstrap/stage0.lock` from the project's GitHub
releases, checks its sha256, compiles the compiler with it, and builds `fern`
with that (about two minutes). Compiling a Fern program needs nothing else
either — no `gcc`, no `clang`, no `ld`.

## Verify the install

```bash
fern -version    # the commit this binary was built from
fern -targets    # every compile target and what its host provides
```

`fern` is the compiler and every tool it carries: the interpreter, checker,
formatter, linter, language server, package tools, and `fern -doc`, which
generates this site's standard library reference as it does a reference for
your own modules.

## Run hello, world

Save this as `hello.fern`:

```fern
function main(): i32 {
    print("hello, world");
    0
}
```

Run it under the interpreter:

```bash
fern -interp hello.fern
```

Compile a native binary. The default target is the machine that runs `fern`.
Name a target with `-target` to build for another machine:

```bash
fern -o hello hello.fern                         # for this machine
fern -target arm64-linux -o hello hello.fern     # or x86-64-linux, arm64-darwin
./hello
```

`fern -run hello.fern` builds to a temporary binary
and runs it in one step.

Or compile to wasm and run under wasmtime:

```bash
fern -target wasm32-wasi -o hello.wasm hello.fern
wasmtime run hello.wasm
```

[Next: First steps →](../first-steps/)

[nightly]: https://github.com/JakeChampion/lang/releases/tag/nightly

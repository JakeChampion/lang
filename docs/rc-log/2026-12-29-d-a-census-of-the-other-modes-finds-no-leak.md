# A census of the other modes finds no leak

2026-12-29. No change to the compiler. This entry records a leak census at
main `ebb0d3a8`. It measures the modes that `2026-12-21-a` did not measure.

## Measured

The compiler was built with `FERN_LEAKCHECK=1` and the embedded assets. In
each row, the frees equal the allocations, and no byte is live.

| run | allocations |
|---|---:|
| `-lsp`: a session with changes and six kinds of request | 7,582,194 |
| `-lsp`: a session with each request that the server has | 6,046,135 |
| `-repl`: 12 lines, three of them with an error | 405,154 |
| `-app` of `examples/hello.fern` | 94,154 |
| `x86-64-freestanding` and `arm64-freestanding` | 54,106 and 54,952 |
| `x86-64-kernel` and `arm64-kernel` | 25,611 and 36,376 |
| `-add`, `-vendor` and `-fetch` | 356, 508 and 383 |
| `-cover-report` | 40,574 |

These programs then ran with the census on x86-64. Each census is balanced.

- 3,000 programs of fernsmith, from seed 77,000,000: 2,045,175 allocations.
- 666 programs of `tests/stdlib` and `examples`: 190,682,917 allocations. The
  other 174 files are not x86-64-linux executables.

Four programs written for this census also ran with `-sanitize` on x86-64,
arm64 and wasm. They have conditional updates of records, `dyn` values,
closures, defers and early exits. The results are the same as in the
interpreter, and each census is balanced.

## The gate

`TestSelfHostCompilerFreesWhatItAllocatesX86_64` measured compiles only. It
now also runs 13 other modes of the same compiler, the language server and
the REPL among them.

## What this does not show

- `-resolve` with a registry, and `-fetch` with a download.
- A program path that needs an argument, a file or a socket.

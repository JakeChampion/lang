# A census of the compiles for arm64 and wasm finds no leak

2027-01-01. No change to the compiler. This entry records a leak census at
main `a21ae9b9a`. The census of 2026-12-31 did not measure a compile for arm64
or wasm.

## Measured

The compiler was built with `FERN_LEAKCHECK=1`. It then compiled each of the
3,078 conformance cases for `arm64-linux` and for `wasm32-wasi`, with
`-jobs 1` and `FERN_RC_CERTIFY=0`.

| target | compiles | compiles with exit status 1 | balanced |
|---|---:|---:|---:|
| `arm64-linux` | 3,078 | 957 | 3,078 |
| `wasm32-wasi` | 3,078 | 961 | 3,077 |

In each balanced compile, the frees equal the allocations, and no byte is
live. No compile reached the limit of 120 seconds.

Four cases fail only for wasm. Three of them use a capability that the target
does not provide, and get E066.

The compile that is not balanced is `usize_wraps_at_64_bits` for `wasm32-wasi`.
The wasm backend refuses a `usize` literal that is larger than 32 bits, and
calls `exit` at that point. The census reports `from=exit`, with 21,187 blocks
live. This is not a leak: the process stops and does not return through the
passes. #22404 records that the message has no position.

## What this does not show

- A run of the compiled programs on arm64 or wasm with the census.
- A compile with more than one job. A process that emits a part of the module
  has a census of its own.
- A compile for Darwin, Android or a freestanding target.
- A program path that needs an argument, a file or a socket.

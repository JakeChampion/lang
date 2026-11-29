# Reuse field placement checks in semantic analysis

Part of #11534 and #8171.

Semantic analysis checks the types of values, results, and call contracts in their original order. It reads each type from its own array. This removes the temporary array that held the combined list.

A successful analysis also checks the fields in the record and enum tables. Later analyses reuse that result while the tables stay the same. A change to either table clears the schema flag.

## Measurement

Both compilers used the same `compiler/checker.fern` and standard library at `15e46463b422` on x86-64 Linux. Build each compiler with `FERN_LEAKCHECK=1` to measure its heap events. Run both with `FERN_RC_CERTIFY=0` and `FERN_RC_CERTIFY_MEMO=0`. Each compiler emitted the same checker assembly.

| Heap events | Base | Change |
| --- | ---: | ---: |
| Allocations | 64,080,497 | 64,072,010 |
| Frees | 64,080,497 | 64,072,010 |
| Live bytes at exit | 0 | 0 |

With the usual verification settings, the two stage-2 compilers emitted identical checker binaries for x86-64 Linux, ARM64 Linux, and WASI. The changed compiler reproduced its stage-2 binary on x86-64 Linux.

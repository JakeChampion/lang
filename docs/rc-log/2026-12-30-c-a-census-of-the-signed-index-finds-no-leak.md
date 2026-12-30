# A census of the signed index finds no leak

2026-12-30. No change to the compiler. This entry records a leak census at
main `d6b08188`. It measures the index with a signature, which `2026-12-30-b`
did not measure.

## Measured

The compiler is the shipped `fern` for x86-64 with `FERN_LEAKCHECK=1`. In
each row, the frees equal the allocations, and no byte is live.

| run | exit | allocations |
|---|---:|---:|
| `-index-keygen` | 0 | 3,884 |
| `-index-keygen` to a file that exists | 1 | 335 |
| `-sign-index` | 0 | 651 |
| `-sign-index` without a key | 1 | 246 |
| `-sign-index` with a key that is not PEM | 1 | 472 |
| `-resolve` of a signed index | 0 | 671 |
| `-resolve` again, with a lock | 0 | 712 |
| `-resolve`: the index changed after the signature | 1 | 505 |
| `-resolve`: the signature is not hex | 1 | 449 |
| `-resolve`: no signature file | 1 | 449 |
| `-resolve`: the serial is below the serial of the lock | 1 | 619 |

## The gate

`TestSelfHostCompilerFreesWhatItAllocatesX86_64` has a new block,
`signed_index`. It makes a key, signs an index and resolves it. It then
runs four refusals: a key file that exists, no key, a changed index and a
lower serial.

## What this does not show

- A download through TLS or through a proxy.

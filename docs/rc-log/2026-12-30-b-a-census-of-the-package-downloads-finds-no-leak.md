# A census of the package downloads finds no leak

2026-12-30. No change to the compiler. This entry records a leak census at
main `71d2fc1d`. It measures the two rows that `2026-12-29-d` did not
measure: `-fetch` with a download, and `-resolve` with an index.

## Measured

The shipped `fern` was built for x86-64 with `FERN_LEAKCHECK=1` and the
embedded assets. An HTTP server on the same computer gave the archives. In
each row, the frees equal the allocations, and no byte is live.

| run | exit | allocations |
|---|---:|---:|
| `-fetch` that downloads one package | 0 | 4,542 |
| `-fetch` again, with the package in the store | 0 | 627 |
| `-add` of a URL | 0 | 4,353 |
| `-add` of a URL that is not HTTP | 1 | 394 |
| `-resolve` with an index | 0 | 4,562 |
| `-fetch` from the lock that `-resolve` wrote | 0 | 916 |
| `-resolve` of a version that the index does not have | 1 | 4,073 |
| `-resolve` without its index | 1 | 3,892 |
| `-resolve` with an index that does not parse | 1 | 3,910 |
| `-fetch`: the hash is different | 1 | 4,338 |
| `-fetch`: an entry escapes the package directory | 1 | 4,482 |
| `-fetch`: an entry is a symlink | 1 | 4,523 |
| `-fetch`: the bytes are not gzip | 1 | 4,435 |
| `-fetch`: the archive is cut | 1 | 4,450 |
| `-fetch`: status 404 | 1 | 4,322 |
| `-fetch`: no server | 1 | 4,285 |

## The gate

`TestShippedFernPackageDownloadsFreeWhatTheyAllocate` runs these rows on
the host target, without the index that does not parse. The compiler of
`TestSelfHostCompilerFreesWhatItAllocatesX86_64` has no HTTP client, so the
new test builds the shipped `fern` (`e2eharness.ShippedFernCensus`).

## What this does not show

- A download through TLS or through a proxy.
- An index with a signature (`index_key`).

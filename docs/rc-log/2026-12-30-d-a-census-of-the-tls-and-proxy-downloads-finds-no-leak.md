# A census of the TLS and proxy downloads finds no leak

2026-12-30. No change to the compiler. This entry records a leak census at
main `fea0073d`. It measures the downloads that `2026-12-30-b` did not
measure.

## Measured

The compiler is the shipped `fern` for x86-64 with `FERN_LEAKCHECK=1`. The
servers are on the same computer. `SSL_CERT_FILE` names the roots, and
`http_proxy` names the proxy. In each row, the frees equal the
allocations, and no byte is live.

| run | exit | allocations |
|---|---:|---:|
| `-fetch` through TLS, with the certificate of the server as a root | 0 | 8,592 |
| `-fetch` through TLS, with a different root | 1 | 5,569 |
| `-fetch` through TLS, with no root | 1 | 4,283 |
| `-fetch` through an HTTP proxy | 0 | 4,510 |
| `-fetch` through a proxy that gives status 502 | 1 | 4,297 |

## The gate

`TestShippedFernTLSAndProxyDownloadsFreeWhatTheyAllocate` runs these rows
on the host target, without the row that has no root.

## What this does not show

- A CONNECT tunnel, which is TLS through a proxy.

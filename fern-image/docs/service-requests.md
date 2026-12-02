# Signed transformation requests

`packages/service/request.fern` is the first part of the HTTP image service (M6, #13217).
It reads and signs the target of a transformation request.
It also selects the output format and gives the `Vary` header and the cache key of a variant.
It does not fetch an origin, run a transform, or serve HTTP.

## Canonical form

A target has this form, with each key once and in this order:

```
photos/cat.png?w=300&h=200&fit=cover&fmt=auto&q=80&sig=640e…e358
```

| Key | Values |
|---|---|
| `w`, `h` | 1 to the limit. ASCII digits, no sign, no zero before the first digit. |
| `fit` | `contain`, `cover` or `fill` |
| `fmt` | `auto`, `png`, `jpeg`, `webp` or `qoi` |
| `q` | 1 to 100 |
| `sig` | 64 lowercase hexadecimal digits |

The parser refuses each other form: a different key order, a duplicate key, an unknown key, an uppercase value and a number with a zero before its first digit.
Thus each transform has one text form, and the text before `&sig=` is the canonical text.

The source is a relative path of the bytes `A-Z`, `a-z`, `0-9`, `-`, `.`, `_`, `~` and `/`.
Each segment is a name: the parser refuses an empty segment, `.` and `..`.
The parser refuses percent escapes, so a source has one text form.

## Signature

`sig` is HMAC-SHA256 of the line `fern-image-request-v1` and the canonical text.
The secret must hold at least 32 bytes.
`parse` compares the signature with `crypto.hmac_sha256_verify`, in constant time.
It returns a request only after the signature passes.

## Limits

`Limits` sets the maximum width, height, pixel count and source length.
The defaults are 8192, 8192, 40,000,000 and 1024.
`sign` and `parse` apply the same limits, so a server accepts only a target that it can sign.
The pixel count is a product in `i64`, so it cannot overflow.

## Format negotiation

`negotiate` keeps an explicit format.
For `auto`, it selects WebP when the `Accept` header names `image/webp` with a weight above zero.
A wildcard range such as `image/*` does not select WebP.
Otherwise it selects PNG for an image with alpha, and JPEG for an image without alpha.

`vary` gives `Accept` for `auto` and an empty value for an explicit format.
`cache_key` holds a version, the negotiated format and the canonical text.
Thus two clients with different `Accept` headers get different cache entries.

## Tests

`tests/service_request_test.fern` runs in the native and Wasm scripts.
It checks the signature against an HMAC from the Python `hmac` module.
Each refused form has a control that passes.

## What stays open

The other clauses of #13217 are still open.
They are origin fetch with its address checks, resource bounds, caches, quotas and the HTTP server.

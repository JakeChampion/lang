# Origin fetch

`packages/service/origin.fern` is the second part of the HTTP image service (M6, #13217).
It fetches the source of a signed request from the origin of a tenant.
It does not cache.

## Origin

`origin(base, hosts, bounds)` makes an origin.

- `base` is an `https` URL with a path that ends in `/`.
  The module refuses a user, a query, a fragment, a percent escape and a dot segment.
  Thus a base has one text form.
- `hosts` is the allow-list.
  An entry is a host, a `host:port` or a `*.domain`, as `fetch.allow` reads it.
  The host of the base must also be on the list, or `std/fetch` refuses each fetch.
- `bounds` holds the limits of a fetch. The next section gives them.

The fetched URL is the base and the source of the request, joined.
The source comes only from `request.parse`, after its signature passes.
Thus a client cannot name an origin URL. It can only name a path below the base.

## Bounds

`Bounds` has three fields. `default_bounds` gives the values in parentheses.

- `redirects` is the largest number of redirects that one fetch follows (3).
- `timeouts` holds the connect, inactivity and total limits of `std/fetch` (5 s, 10 s and 20 s).
  The total limit applies to the whole fetch, with each redirect.
  Each hop gets only the time that is left, and a fetch with no time left stops with `Timeout(Total)`.
- `input_bytes` is the largest body of one response (50 MiB).
  A larger body stops the fetch with `BodyLimit`.

## Address checks

The policy of an origin is `fetch.public_policy` with the allow-list and with no proxy.
`std/fetch` then applies these checks on each hop:

1. It refuses a host that is not on the allow-list, before it resolves the name.
2. It resolves the name and refuses the name when one address is not global.
   `net.IpAddr.is_global` refuses private, loopback, link-local, shared, documentation, multicast and reserved ranges.
   It also refuses an IPv6 address that carries one of those IPv4 addresses: mapped, NAT64 and 6to4.
3. It connects only to the addresses that it checked.
   It does not resolve the name again, so a second DNS answer cannot change the address.
   This prevents DNS rebinding.

A proxy resolves the name itself, so the origin policy has no proxy.

## Redirects

`fetch_source` sends each hop with redirects turned off in `std/fetch`, and follows a redirect itself.
For each redirect it applies these rules:

- The response must have a `Location` that resolves to a URL.
- The next URL must use `https`. `std/fetch` follows a redirect to `http`, so this module refuses it.
- The number of redirects must not be more than the limit.

The next hop goes through `std/fetch` again, so the allow-list and the address checks apply to it.
A final status that is not 2xx is an error.

## Tests

`tests/service_origin_test.fern` runs in the native and Wasm scripts.
It uses the scripted network of `std/sim_fetch` over HTTP/3 with a test certificate.
It checks a fetch from a global address, and the refusal of private, loopback, link-local and mapped addresses.
It checks that one private address in an answer refuses the name, and that a refused origin gets no connection.
It checks each redirect rule and each refused base.
It checks the body limit, and it checks that the total limit stops a chain of redirects that one hop does not reach.

## What stays open

The other clauses of #13217 are still open.
They are the bounds of a transform (decoded pixels, CPU and memory), request concurrency, caches, quotas and the HTTP server.

# The protocols of std/fetch

Status: [record] three options, and a decision not to change `std/fetch`. The code is not different.

## The decision

Question 3 below has an answer: 16 of the 689 programs of `tests/stdlib` import `std/fetch`, or a module that imports it.
A change that removes HTTP/3 from each of them saves less than one minute in a test lane.
That gain does not pay for a change to the largest network module of the standard library.

The size of the binary was the reason that remained.
A program that fetches one URL is 2.6 MB, and about 24% of its assembly is HTTP/3 and QUIC.
The owner decided on 2026-11-30 that this size is not a concern.
It is the cost of a network stack with TLS, HTTP/1.1, HTTP/2 and HTTP/3 that does not use libc.
`std/fetch` stays as it is, and the options below are a record.

## The problem

`std/fetch` is one module.
It selects HTTP/1.1, HTTP/2 or HTTP/3 while the program runs.
A server offers HTTP/3 in an `Alt-Svc` header, so the compiler cannot know that a program does not use it.
A program that fetches one `http://` URL gets the code for each protocol.

The measurements are from a program of 10 lines that imports `std/fetch`, compiled for `x86-64-linux` on 2026-11-30.
The tree shake keeps 3,148 functions.

| Part | Functions | Share |
| --- | ---: | ---: |
| TLS and cryptography | 947 | 30.1% |
| HTTP/3 and QUIC | 721 | 22.9% |
| DNS and sockets | 230 | 7.3% |
| `std/fetch` | 229 | 7.3% |
| Brotli, Zstandard and deflate | 204 | 6.5% |
| HTTP/1.1, headers and URLs | 182 | 5.8% |
| HTTP/2 | 169 | 5.4% |
| Other modules | 466 | 14.8% |

In the assembly, the QUIC connection is 13.5% of the lines, HTTP/3 is 8.2% and the QUIC streams are 1.8%.
HTTP/2 is 4.7%.

The compile takes about 12 seconds.
Each test that imports `std/fetch` pays that time, and the binary is 2.6 MB.

## What a user wants

- The default must stay easy: `fetch.send(fetch.get(url))` gets the best protocol that the server has.
- A tool that fetches one file must not carry QUIC.
- A test of HTTP/1.1 behavior must compile fast.

The three cannot all be true with one entry point, because the tree shake decides from the names that a program refers to.

## Option A: HTTP/3 is something a program asks for

`std/fetch` keeps HTTP/1.1 and HTTP/2.
The HTTP/3 code moves to `std/fetch/h3`.
A program that wants it passes a value of that module to the request, for example `fetch.get(url).with_http3(h3.enabled())`.
A program that does not import the module has no reference to QUIC.

- Gain: about 23% of the functions and 24% of the assembly for each program that does not ask.
- Cost: the default changes. A program gets HTTP/3 only when it asks. That is a change that a user can see.
- Cost: `std/fetch` must reach the HTTP/3 code through a value and not by name. That is a trait, or a record of functions.

## Option B: the program selects the protocols with a type

`fetch.send` becomes generic over a set of protocols, as it is already generic over `Transport` inside.
`fetch.send` is the name for the set with each protocol, and `fetch.send_with[P]` takes a smaller set.

- Gain: the same as option A for a program that names a smaller set.
- Cost: no change to the default. The gain is only for a program that asks for less.
- Cost: more generic code in the largest module of the standard library, so the compile of each program that uses it does more monomorphization.

## Option C: a small HTTP/1.1 client

A new module, `std/http/client`, sends one HTTP/1.1 request over a socket or a TLS session.
`std/fetch` stays as it is.

- Gain: tests and small tools compile about 180 functions for plain HTTP, and the TLS part when they use `https`.
- Cost: two clients to keep correct. Redirects, cookies, decoding and timeouts are in `std/fetch` today, and the small client has none or its own.
- Cost: no gain for a program that uses `std/fetch`.

## Recommendation

Option B, then measure.

It keeps the default that a user expects, and it uses a mechanism that the module already has.
Option A gives the same gain to more programs, but it changes what `fetch.send` does.
Option C does not help a program that wants redirects and cookies.

HTTP/2 and the three decoders can use the same mechanism later.
With HTTP/3, HTTP/2 and the decoders out, the program keeps about 2,050 of the 3,148 functions.

## How to measure it

- The count of functions that the tree shake keeps, and the lines of assembly, for the same program.
- The time of one compile, and the instruction count with `callgrind`.
- The time of the test lanes that compile `std/fetch`.

## Questions

1. Is a change to the default protocol acceptable? Option A depends on the answer.
2. Does the tree shake drop a generic instance that no call names? Option B depends on that, and a test must show it.
3. How many tests import `std/fetch` only for HTTP/1.1? That number is the gain for the test lanes.

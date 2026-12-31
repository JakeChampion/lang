# A leaf can load and store a number at an address

2026-12-31. A small function that only loads or stores a number at an address
is a leaf. The first inliner puts it into each caller.

## The defect

A program can keep its state in one block of memory. It then reads and writes
each word through a small function, such as `get(g, word)` and
`set(g, word, v)`. The parameter `g` is a record with one address.

`seminline` kept each call, for three reasons:

- `leaf_call` had no name of a store and no `__load_u8`.
- A leaf had a result, so a function with the result `()` was not a leaf.
- `calls_with_read_word` refused a load at an address that came from a field.

`ircore.inline_tiny_leaves` then took the calls of a small program. Its budget
is a tenth of a program that has more than 20,000 operations. A large program
used all of it, and the calls that remained were calls in the loops too.

## The change

- `leaf_call` accepts `numeric_load` and `numeric_store`. These two now have
  the names for one byte.
- A leaf can have the result `()`.
- `calls_with_read_word` looks only at the address of a load or a store. The
  number that a store writes can come from memory.
- `plain_address_field` accepts an address from a record parameter that has
  only numbers and no finalizer. The end of that record frees nothing.
  `sempair.scalar_params` passes the fields of such a record as numbers.

An address from a record with a finalizer keeps the call. In a spliced body,
the caller can release the record before the load.

## Measured

x86-64, instructions from callgrind. The program is the emulator of
`examples/android/gb`. Each run is 420 pictures.

| program | before | after |
|---|---:|---:|
| a game of the NES | 8,108,572,238 | 4,217,493,523 |
| a game of the SNES | 14,229,465,708 | 8,921,488,887 |
| a game of the Game Boy Advance | 13,259,823,165 | 9,638,626,618 |
| compile of `examples/regex_captures.fern` | 2,913,437,420 | 2,919,798,557 |

The emulator had more than 1,000 calls of these functions before, and has none now. Its
size without symbols went from 346,912 to 316,912 bytes. A part of that change
comes from the new code of the emulator.

## The gate

`TestSelfHostInlineRawMemory` reads the output of the first inliner. The rows
`raw-load` and `raw-store` of `TestSelfHostInlineKeepsReadWordOwner` have a
record with a finalizer that uses the same address.

# Binary patterns: the comparison and the decision

Status: [record] Fern gets no syntax for binary patterns. `std/binary` has direct readers for a fixed header.

Erlang and Elixir match the fields of a packet in a pattern. This document compares such a syntax with functions, on the DNS header (RFC 1035) and the QUIC long header (RFC 9000). Both decoders exist in the standard library.

## The candidates

**1. A bit pattern in `match`**, as in Erlang:

```text
match d {
  <<id: 16, flags: 16, qd: 16, an: 16, ns: 16, ar: 16, rest: bytes>> => ...,
  _ => return Err(CutShort),
}
```

**2. A derive that gives a struct a wire layout**, as `ffi.CLayout` does for C:

```text
@derive(binary.Layout)
struct Head { id: u16, flags: u16, qd: u16, an: u16, ns: u16, ar: u16 }
```

**3. Functions that read one field**, after one test of the length:

```fern
if d.len() < 12 {
  return Err(CutShort);
}
let id = binary.u16_be_at(d, 0);
let flags = binary.u16_be_at(d, 2);
```

## Which parts of the decoders each one can write

| Part of the decoder | Bit pattern | Layout derive | Functions |
| --- | --- | --- | --- |
| DNS: the 12 bytes of the header | yes | yes | yes |
| DNS: a name, with a pointer to an earlier offset | no | no | yes |
| DNS: the records, from the count in the header | no | no | yes |
| QUIC: the first byte and the version | yes | yes | yes |
| QUIC: a connection id with its length before it | yes | no | yes |
| QUIC: the limit of that length, which the version selects | with a guard | no | yes |
| QUIC: a variable-length integer | needs a type of its own | no | yes |
| QUIC: an error that names the part that is cut short | no | no | yes |

A bit pattern makes the fixed header shorter: one line in place of seven. The remaining parts of both decoders do not change. A pattern has one result for each failure. So the QUIC decoder loses the name of the part that is cut short.

## The generated code

The numbers are instructions for each decode on x86-64, with the call and one use of each field. `valgrind --tool=callgrind` counted them.

| Form | DNS header | QUIC first byte, version and length |
| --- | --- | --- |
| Shifts by hand | 83 | 51 |
| `binary.u16_be_at` and `binary.u32_be_at` | 83 | 51 |
| `binary.read_u16_be` and `binary.read_u32_be`, with `?` | 111 | 59 |

The compiler already changes the shifts of adjacent bytes into one load. A bit pattern lowers to the same shifts, so the first row is its limit. The direct readers are at that limit.

The guard of the QUIC decoder is `d.len() < 6 || at > d.len() - 6`. The form `at + 6 > d.len()` keeps one bounds check, because the sum can wrap to a negative number ([ARRAY-BOUNDS.md](ARRAY-BOUNDS.md)). With that form, the first two rows are 59.

## The decision

A syntax must make most of a decoder clearer, or its code faster. A bit pattern does neither. It also adds a second notation for sizes and byte order. The formatter, the checker and the oracle must then learn it.

So the direct readers `u16_be_at`, `u32_be_at`, `u64_be_at` and their `_le_at` forms are in `std/binary`. They trap outside the view. The `read_` functions return an error there. `std/dns` and `std/quic/packet` use the direct readers in place of their private copies.

Look at the decision again if a decoder appears that is mostly fixed fields that are not whole bytes. Shifts and masks are the weakest there.

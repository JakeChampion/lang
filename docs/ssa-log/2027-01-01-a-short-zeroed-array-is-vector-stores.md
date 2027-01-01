# Measured 2027-01-01: a short zeroed array on x86-64 paid the start of `rep stosq`

`__fern_alloc_u8`, `__fern_alloc_bytes`, `__fern_alloc_u16` and
`__fern_alloc_u32` filled each new array with `rep stosq`. The start of that
instruction costs about 8 ns on the machine of the measurement.

Below 1024 bytes the fill is now a loop of 32-byte stores, and one store that
ends at the last word. A fill of less than four words is a loop of 8-byte
stores. From 1024 bytes the fill is `rep stosq`, as before.

Nanoseconds for one allocation and its release, the best of three runs,
x86-64 native, main at f7adaea9:

| Bytes | Before | After |
| --- | --- | --- |
| 16 | 10.7 | 3.0 |
| 24 | 10.5 | 4.5 |
| 64 | 11.0 | 3.5 |
| 128 | 10.7 | 4.1 |
| 256 | 11.0 | 4.8 |
| 512 | 16.4 | 8.8 |
| random to 64 | 14.9 | 7.1 |
| random to 256 | 15.1 | 13.4 |
| random to 512 | 17.1 | 16.7 |

A limit of 2048 bytes was slower. An array of 1600 bytes then took 18.7 to
23.5 ns in place of 18.4 ns. An array of 2040 bytes took 29.4 ns in place of
25.5 ns.

Each of the routines has 17 more instructions.

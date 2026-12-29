# Measured 2026-12-29: a fill on x86-64 paid the start of `rep stosb`

The `__memset` builtin was `cld` and `rep stosb` on x86-64, at each length.
The fill kernels of the arrays call it for a fill of bytes and for a fill
of zeros. On arm64 the builtin was already a loop of 32-byte stores.

`rep stosb` has a cost before its first byte that grows from about 128
bytes on the machine of the measurement. From 96 to 4095 bytes the builtin
is now a call of `__fern_memset`, a routine that the backend emits when a
program has a fill. The other lengths are `rep stosb`, as before.

The routine has one store at the first byte. Then it
has a loop of two 32-byte stores at addresses that 32 divides. Two stores
that end at the last byte come last. The first store and the last two can
write a byte two times.

Each kernel that changes an array in place (`__fern_arr_fill`,
`__fern_arr_move`, `__fern_arr_write`, `__fern_arr_slide_u16`) called
`__fern_arr_sole` for each array. The kernel now reads the count of the
holders itself, and calls `__fern_arr_sole` only for an array with more
than one holder.

Nanoseconds for one fill of a `u8[]` through the kernel, the median of
seven alternate runs, x86-64 native (Xeon at 2.1 GHz, with `erms` and
`fsrm`), main at 26856df1:

| Bytes | Before | After |
| --- | --- | --- |
| 8 | 9.0 | 8.5 |
| 64 | 8.7 | 8.3 |
| 128 | 8.8 | 5.9 |
| 256 | 16.4 | 6.7 |
| 600 | 22.7 | 8.7 |
| 1024 | 24.1 | 13.4 |
| 2048 | 26.3 | 16.6 |
| 4096 | 31.4 | 31.4 |
| 16384 | 91.9 | 92.0 |

A second measurement changes the length at random from one fill to the
next. The gain is then 3% to 7%, for lengths to 4 bytes and for lengths to
1024 bytes. The branch at the end of the loop is then wrong for most
fills.

`scripts/bench-vector` has two shapes that move. The rectangle of 599 by
599 pixels goes from 58.8 to 47.5 microseconds. The circle with a radius of
290 pixels goes from 74.8 to 64.7 microseconds.

## Two forms that were slower

A routine with a path for each range of short lengths (two stores that can
write a byte two times, for 1, 2 to 3, 4 to 7, 8 to 15, 16 to 31 and 32 to
64 bytes) was faster for one fixed length: 6.0 ns against 8.4 ns for 8
bytes. With a length that changes from one fill to the next it was slower:
16.0 ns against 9.5 ns for lengths to 32 bytes. The branch for the range is
then wrong for most fills, and `rep stosb` has no such branch.

A loop with stores at the addresses of the fill, not at aligned addresses,
was slower than `rep stosb` from 2048 bytes: 33.9 ns against 25.1 ns. With
aligned stores it is 16.3 ns.

The test of the length costs a short fill about 0.4 ns. The read of the
count of the holders in the kernel gains more than that.

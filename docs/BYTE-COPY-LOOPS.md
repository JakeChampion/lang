# Bulk byte-copy loops

Status: [reference] the `compiler/sembytecopy.fern` pass as shipped, with its
fill, move and write loops.

The typed semantic pass in `compiler/sembytecopy.fern` recognizes byte walks
before ownership planning:

```fern
let i = 0;
while (i < src.len()) { a = a.append(src[i]); i = i + 1; }

let i = 0;
while (i < n) { a = a.with(at + i, src[from + i]); i = i + 1; }

let i = 0;
while (i < n) { a = a.append(a[a.len() - dist]); i = i + 1; }

for b in src { a = a.append(b); }
```

The third shape is the LZ77 back-reference copy. Its source is the receiver
itself, so when `dist` is less than `n` the appended bytes repeat the last
`dist` bytes. A read of `a[from + i]` with an invariant `from` is the same
copy. Its distance is the receiver's length before the loop minus `from`.

The counter of the first, second and fourth shapes can start at any
invariant value, as in `let i = lo; while (i < hi) { ... }`. The copy is then
`max(hi - lo, 0)` bytes from `lo` plus the offset. The pass computes the
difference in 64 bits. A difference above the largest `i32` is longer than
any array. The pass then gives the helper that `i32`, and the helper aborts
as the loop does. A back-reference loop must start at 0.

The fourth shape is the for-each loop over the source. Its lowering reads the
element at a hidden index, and increments the index in a step block between
the body and the header. The pass takes that step block as part of the body.

Each array must be an owned `u8[]` value. The source of the second shape
can also be a `[u8]` view, and the write helper reads the view in place. The
source and the offsets must be
invariant, and the body must be exactly the read, update and increment. A
count can be an invariant value, an integer literal or the length of an
invariant value. A count can also be a header computation over invariant
values, such as `c.ns[k]`. The header runs at least once, so the pass
computes it once before the call.

The pass keeps the final index, and zero for a negative count. Other reads
of the phi of the receiver keep their scalar walk. Additional effects, extra
loop-carried state and other loop shapes also keep it.

The first and fourth shapes also apply to arrays of other element types,
and to a view source of an append. The pass then does not call a byte
helper. It writes
a range concat (#15829): an `arr_concat` of the receiver, the source, the
start and the count. The source must not be the
receiver that the loop starts from. An element that is a string view keeps
the loop.

The range concat checks a range with a count above zero against the
source. A range outside the source aborts with the index error of the loop.
A count of zero or less appends nothing. The concat helper increments the
count of each counted element that it copies.

Each replacement runs in the body block of the old loop, and a phi in the
exit joins its result with the receiver. The header keeps its test, so an
empty range makes no call.

Each replacement is an ordinary typed call that consumes the receiver and
borrows the source. The unit planner and independent verifier account for
those arguments normally. A source alias of the receiver keeps its owner
alive across the call. Thus a write over the source copies the snapshot, and
later reads do not see earlier writes.

The helpers in `compiler/rtbytecopy.fern` check complete ranges once and copy
the bytes. A nonpositive count returns the receiver without checking indices.
A unique write reuses its storage. A unique append reuses spare capacity.
Shared or undersized storage allocates once, copies while the old receiver is
still alive, and releases the consumed receiver afterwards.

Native helpers use Fern ownership lowering over the packed array representation. WASM uses
the corresponding linear-memory headers and `memory.copy`.

The back-reference helper aborts when `dist` is less than 1 or more than the
receiver's length. It copies in chunks that double in size. Each chunk reads
only bytes that already hold their final values.

## Fill and move loops (#15974)

The pass also recognizes two shapes on owned arrays of `u8`, of 2-byte
elements (`u16`, `i16`), of 4-byte elements (`i32`, `u32`, `char`, `f32`) and
of 8-byte elements (`i64`, `u64`, `f64`):

```fern
for i in at..at + n { a = a.with(i, v); }

let i = 0;
while (i < n) { a = a.with(at + i, a[from + i]); i = i + 1; }
```

The first shape is a fill. The value `v` is a value from before the loop or a
constant, and the element is an integer or a `char`. The second shape is a
move inside one array. Each read sees the writes before it, as in the loop.
The offsets of both shapes are values from before the loop or constants. The
pass computes a constant of the body before the call.

When the two offsets of a move are constants, `ssabounds.grouped_accesses`
puts one probe in the body in place of the two checks. The probe checks the
indices `lo` and `lo + span`. These can be the write index and the read
index of the move. The pass then removes the probe with the loop, because
the kernel checks both ranges. `std/deflate/zlib` slides its window with such a
loop, `w.with(i, w[i + WSIZE])`.

Each shape becomes a call to `__fern_arr_fill_u8`, `_u16`, `_u32` or `_u64`,
or to `__fern_arr_move_u8`, `_u16`, `_u32` or `_u64`, by the size of the
element. The kernel checks the complete range once. When the receiver is
not unique, the kernel copies it first.

A fill of zero, or a fill of bytes, uses `memset`. On native targets, a fill
of 2-byte elements writes 8 bytes at a time.

## Write loops on wide elements

The second shape of the first section also applies to an owned array of
2-byte, 4-byte or 8-byte elements:

```fern
let i = 0;
while (i < n) { a = a.with(at + i, src[from + i]); i = i + 1; }
```

The source is an array or a view with the same element type. The offsets and
the counter follow the rules of the byte shape. The loop becomes a call to
`__fern_arr_write_u16`, `_u32` or `_u64`, by the size of the element. The
kernel checks the range of the source and the range of the receiver once. When
the receiver is not unique, the kernel copies it first. Thus a source that
shares the storage of the receiver keeps its values.

The three kernels call one routine, `__fern_arr_write`, with the size of the
element. The byte helper `__fern_bytes_write_range` stays a separate routine.

A fill of zero over a new array does nothing, and the pass removes the loop.
`__alloc_u8`, `__alloc_i32` and `__alloc_i64` make each element zero. The
rule applies when the loop starts at element 0 and its count is the value
that the allocation takes. With that count the loop cannot leave the array,
so no abort is lost.

A fill of a different value over a new i32 array keeps the loop. But the
allocation does not set each element to zero first. The pass changes
`__alloc_i32` to `__alloc_i32_uninit`, which only the compiler makes. The
rule is the same as for a fill of zero. Also, the fill must be the only read
of the new array. Thus no read sees an element before the fill sets it.

A move copies in parts that are not longer than the distance between the
two ranges. Thus each part reads only elements that hold their final values.
Below 32 bytes of distance, a move copies one element at a time, because
such parts are too short for a call to `memcpy`. On native targets, a 2-byte
element then moves as two bytes, because the result is the same. On WASM, a
move to lower indices is one `memory.copy`, because the loop then has the
result of `memmove`.

Arrays of two element types of one size share a kernel, so a function that
fills both keeps the loop of the second type. WASM uses `memory.fill` and
`memory.copy`.

`ssarc` pushes the private runtime calls in reverse parameter order. Their
physical ownership signatures consume the receiver at push slot 2, 3 or 4.
Native entry shims and WASM parameter declarations use that same convention.
The runtime need and symbol inventories include all three parent helpers.

## Slide loops

The pass also recognizes the slide of the hash chains of an LZ77 encoder on
an owned `u16[]`:

```fern
for i in lo..hi { let m = a[i]; a = a.with(i, if (m >= k) { (m - k) as u16 } else { 0 }); }
```

The value `k` is an `i32` or a `u16` from before the loop or a constant. The
compare and the subtraction can read `m` widened to `i32`. The loop becomes a
call to `__fern_arr_slide_u16`. The kernel checks the complete range once,
and copies a receiver that is not unique, as a fill does.

On the natives, a `k` from 1 to 65535 takes four elements in each 64-bit
word. For `k` = 32768, an element keeps its low 15 bits when its bit 15 is
set. For another `k`, the kernel puts each element in a 32-bit lane and sets
bit 16 of the lane. After the subtraction of `k`, bit 16 is set when the
element is at least `k`. On WASM, `i16x8.sub_sat_u` takes eight elements
at a time. Other values of `k` and the last elements take one element at a
time.

`std/deflate/zlib` slides its two tables of 32768 entries for each 32 KiB of
input. The kernel takes 13 µs for the 65536 entries on x86-64, and the loop
took 70 µs (2026-11-15).

The byte-copy tests cover these items:

- native helper bodies with reuse enabled and disabled
- all three targets, and the encoded WASI output
- exact allocation counts and balanced frees
- ordinary and sanitized execution
- bounds aborts, zero-trip behavior and observable final indices
- sequential-source and effectful-loop controls
- sparse block identities after inlining

The compiler bootstrap is a separate check over its full semantic graphs.

`bench/byte_copy_append.fern` and `bench/byte_copy_with.fern` exercise repeated
16 KiB copies and check the resulting contents. The runtime emits only the
requested kernel family and shares its borrowed clone helper. The UTF-8
ingestion benchmarks reach a copy loop in string padding, so their native
code includes a kernel.

# Array bounds checking

Status: [policy] an out-of-range index aborts the program on every backend.

Indexing an array or slice out of range — `xs[i]`, `xs.with(i, v)` or
`xs.swap(i, j)` where an index is below zero or not below `len` — **aborts
the program** on every backend.
It never reads or writes past the end and never returns a garbage
value.

```
let xs: i32[] = [10, 20, 30];
xs[5]                // aborts: fern: array index out of range
xs[0 - 1]            // aborts: negative index
xs = xs.with(7, 9)   // aborts: out-of-range write
xs = xs.swap(0, 3)   // aborts: out-of-range exchange
```

The write is spelled `.with(i, v)` rather than `xs[i] = v`: a subscript
is read-only after construction, so the assignment form never reaches
the bounds check — the checker rejects it first with `E056`. This
document showed `xs[7] = 9` until `spec/semantics.md` required an
example that runs.

The check reads the length the array records. The raw memory floor
(`__store_i32` and its siblings through `xs as usize`) writes without
checks, and a store over that length word moves the bound with it. Code
that uses the floor takes on keeping the length true. An array literal of
constant scalars can be one box shared by every equal literal in the
program, so a floor write to a literal that another function built reaches
all of them. A literal the same function hands to the floor is built fresh.

This is the same "no silent corruption" stance as the rest of the
language. Reading uninitialised adjacent memory (what an unchecked
index does) is never a defined result, so the access is checked and
the program stops.

## Behaviour per backend

The check compares the index against the array's length prefix (`[base
- 4]`) or the slice header's length field (`[slice + 4]`) before
computing the element address — a single unsigned compare that catches
both a negative index and `index >= len`.

- **x86-64 / arm64** abort with **exit code 134** (the same trap the
  string-slice helper uses).
- **wasm** prints the cause line and traps (`unreachable`). The host reports
  the trap. This is not a WASI command exit status or a component result.
- **interp** stops with **exit code 134**, `fern -interp` and
  `fern-oracle -interp` alike.

All runners print the same cause line before an out-of-bounds index aborts.

The check reads the index value, not the expression that produced it.
Ordinary `i32` arithmetic wraps, so `i + 1` for the largest `i32` is
negative and `lo + n` can wrap past a slice end. A guard on such a sum
holds, and the read at `i` or the slice at `lo` still aborts (`AB-10`,
`AB-12`). The bounds proofs in `compiler/ssabounds.fern` remove a check
only for an index that the same facts bound on both sides: a guard on
`i` proves nothing about `i - 1` (`AB-11`), a guard on `i + 1` proves
nothing about `i` (`AB-10`), and a scaled index that wraps negative fails
its own `>= 0` guard (`AB-14`). `docs/security/ARITHMETIC-AUDIT.md`
records the rules the proofs use.

## Lane loads and stores

A lane load or store of `std/simd` is an access of 16 bytes from its index.
The 16 bytes must be in the array or view: the index is not negative, and the
index plus 16 is not more than the length. A load that is not in range aborts
with the cause line of an index (`AB-15`), and so does a store (`AB-16`). The
natives, wasm and the two interpreters agree.

A float lane load reads an array or a view of floats (`__f32x4_load`,
`__f32x4_load_view` and the `f64x2` forms). It is an access of one element for
each lane. The index plus the lane count is not more than the length. For a view,
the length is the length of the view, not the length of its storage
(`oob_float_lane_view_load_past_view`).

The element forms of the integer lane types obey the same rule:
`__i32x4_load_elems(xs, i)` and `__i32x4_with_elems(xs, i, v)`, with the forms
for the lanes of 16 and 64 bits (`oob_integer_lane_elements`).

## Proofs from accesses and loop versions (#15975)

A write `a.with(i, v)` has no check when an access of the same index ran
before it. That access is earlier in the same block, or in a block that
dominates the write. Its array is `a`, or an array that a chain of `with`
makes into `a`, because `with` does not change the length. Only a write uses
this proof. `semhoist` can move a read above a write, but it does not move a
write, and a read that it moves runs earlier. It can also make a read after
a write read the result of the write. That array has the same length.

The index of the earlier access can be another value that computes the same
thing: the same i32 constant, or the same operator on operands that compute
the same things. Thus a loop that reads `a[j + len]` and then writes
`a.with(j + len, v)` checks the index one time.

`compiler/semversion.fern` makes two versions of a loop with one entry and
one latch. A counter of the loop is a header phi that the latch changes by a
constant step, up or down. A test of the counter with `<`, `<=`, `>` or `>=`
against a value from before the loop bounds the counter. Each path to the
latch and to the access must go through the true edge of that test. Then
the test holds at each access, and a step cannot move the counter out of the
i32 range unseen. A loop can have more than one counter, and it can leave
from any block.

The test of a counter that steps up can be of the counter plus a constant
above 0, such as `i + 4 <= n`. The test then holds the counter that much
lower. The sum can wrap. Thus the test before the loop also computes the
room that the i32 range leaves above two sums: the first value of the
counter plus the constant, and the value after the last step plus the
constant.

The test of a `while` loop is in the header, so the header computes a bound
such as `start + len` on each pass. Before the search for counters, pure
integer work of the header moves to the end of the block that enters the loop.
That work is a constant, or an add, subtract, multiply, shift, and, or or xor
of values from before the loop. The bound is then a value from before the loop.
A divide or a remainder stays, because it can trap.

A checked access is a candidate when its index is a counter, or a counter
times a constant, plus constants and values from before the loop. Such a value
can also be times a constant, and the test makes that product again. The one
check of a group of reads is a candidate for each element from the lowest
index of the group to the highest, and the copy of the loop has no such check. The length
of its array also must not change in the loop. The array can be a view, and
then the test reads the length of the view. An access in the header is not
a candidate, because the header runs before the test. A lane access reads or
writes more than one element: 2 for `f64x2`, 4 for `f32x4`, and 16 for an
integer lane type or a `_bytes` access. Before the loop, one test computes in
64 bits the lowest index of each candidate and the room between the length
and the highest element that the candidate reads or writes. When a step can move a counter out of the i32 range, the test also
computes the room that the range leaves.

When the OR of these values is not negative, the copy of the loop runs, and
its candidates have no checks. Otherwise the loop with the checks runs, so a
loop that leaves the array aborts at the same access. Each exit of the loop
joins the values of the two versions.

The copy doubles the code of the loop. Thus a loop of more than 160
instructions keeps one version, and so does each loop of a `-size` build. The
copies of one function add at most as many instructions as the function has.
A block after the loop can project a variant that a test in the loop
guards. The guard verifier follows that test through the phi of the exit:
on each edge into the exit, the read with the operand of that edge in place
of the phi must hold the variant.

## Allocation size (#8457)

`fern: allocation size out of range`, exit 134. A byte count computed in
i32 that overflows reaches the allocator NEGATIVE — `s.repeat(n)` sizes
its buffer `sl * n`, and `__fern_strcat` adds the two operand lengths —
and everything downstream reads the count as unsigned, so the natives
allocated against the zero-extended value and then walked off it.
`__alloc_u8` and `__fern_strcat` reject a negative count on both native
backends. Both interpreters reject it with the same cause line and exit
134. Wasm prints that line and traps.

`random_bytes` follows the same rule for a negative count. The check is
in the `__fern_random_bytes` kernels and in both interpreters, not in
`rand.bytes`. A call to `exit` there adds the exit import to each wasm
component that uses random bytes.

A size that wraps to a small NON-negative value is a different outcome
and stays one: the allocation succeeds at the wrapped size and the copy
is stopped by the element bounds check above, so it aborts with `array
index out of range` rather than this cause.

The array grow helpers (`__fern_arr_push_grow` and its element-retaining
siblings) had the same shape on every emitter (#8587): the capacity
doubling went negative past 2^30 elements — the `max(.., 4)` floor then
set cap = 4 under a length near 1e9 — and `cap * stride` wrapped past a
4 GiB payload, so every later append stored far outside the buffer. Both
natives and both SSA emitters now size the request in 64 bits; wasm32
checks the doubled total in i64 and traps.

The native ceiling lives in the box allocator, `__fern_arr_box`: a box
holds at most 2^28 - 1 words, a payload of 2^31 - 8 bytes, and a larger
request aborts with this cause before it touches memory. Every typed
allocation and every grow passes through the box allocator, so a byte
array stops at 2147483640 elements and an `i64` array at 268435455, and
no length or byte count a program can read leaves the `i32` range.
Before this ceiling the byte push path let a length reach 2^31, and the
program then held an `i32` outside its range
(`TestSelfHostArrayCeiling`).

The native emitters rely on this ceiling. They can zero-extend an i32 index,
and a negative index is then at least 2^31. So it still fails the check. The copy-on-write helpers read their capacity from a
header that already passed this guard, so they widen the arithmetic and
need no check of their own.

## What an abort prints (#5538)

The natives do not exit silently. Every abort site — bounds, slice
range, string index, allocation size, arena exhaustion, and the
sanitizer's two fatal findings — routes through `__fern_report`, which
writes a fixed cause line to stderr and then exits with the code above:

```
fern: array index out of range
backtrace:
  0x0000000000401234 shop.Basket.price at shop.fern:12
  0x0000000000401290 main at main.fern:31
```

Both interpreters print the same cause line and exit 134, with one line
of their own under it where a natively compiled program prints its
backtrace (#12691):

```
fern: array index out of range
  index 5, length 3
```

The cause lines live in `compiler/aborts.fern`, which all emitters and
the self-host interpreter read; the Go interpreter's copies are pinned to
it by `TestAbortCausesMatchTheCompiler`. A string's byte index reports the
string cause, as `slice_unchecked` does; an array, a byte view and `.with`
report the array cause, as does a map cursor's `key()` or `value()` past
its last entry; an out-of-range `buf_push_range` reports the slice cause.

Wasm command and HTTP components import stderr when their runtime can abort.
The abort helper writes the cause through the host stream and then traps.
It uses static message bytes and reserved scratch memory, so a memory-exhaustion report needs no allocation.
WASI does not permit command exit status 134, so the helper retains the trap.
Wasmtime prints its own trap trace after the cause line.

Under the header is a frame-pointer walk (the `x29` / `rbp` chain,
bounded to 64 frames). Each line has the address, the name of the
function, and the file and the line of the call. A line has no name when no
function of the program holds the address, as in the startup code. Code that
the compiler generates, such as the release of a record, has a name and no
line. A call in a body that the compiler inlined has the line of the outer
call, in the function that has the name.

With `-g`, each inlined call has a line of its own before the line of the
function, at the same address:

```
  0x00000000004001e4 pick at main.fern:3 (inlined)
  0x00000000004001e4 outer at main.fern:6 (inlined)
  0x00000000004001e4 work at main.fern:10
```

A frame has at most 7 such lines. Their table needs `-g`, because it adds about
3.3% to a large program. The calls of the trap do not need it: `-g` adds no
instruction.

Two tables in the read-only data give the names and the lines. The names add
about 0.7% to a large program. The lines add about 1.3%, and about 1.2 KB to a
small one. The table of
lines has one row for each line that makes a call (`ircore.frame_lines`).

A path starts at the directory of the entry file. A file outside that
directory has its directory and its name. Thus the image does not depend on the
place of the sources. `-remap-path-prefix OLD=NEW` sets a different start. A
path of more than 120 bytes keeps its end only.

On x86-64 most functions keep no `%rbp`. The walk reads the unwind table of
the image there, so it lists each function. It finds the table through the
program headers. When a linker gives the image no `.eh_frame_hdr`, the walk
uses the `rbp` chain alone. `-size`, a shared object and a split build also use the
chain alone.

A failed check jumps to a call of the trap at the end of its function. The
return address of that call names the function that failed. Each line with a
check has its own call, and so does each inlined call with a check. The address
thus gives the line in the inlined body too. An arm64 function
with no frame first makes a frame record there. A function that ended in a
tail call has no frame, so it is not in the list.

`-backtrace=false` (or `FERN_BACKTRACE=0` on the compiler) drops the
walk. It is a **compile-time** switch: with it off the walk, the hex
printer, and the `backtrace:` string are not emitted at all, so a
size-critical build pays nothing for a feature it does not want —
roughly 190 bytes of `.text` on x86-64 and 184 on arm64. The cause line
and every exit code are unchanged either way, so the contract above
holds in both modes. The two tables go with the walk, and `-size`
leaves them out even when `-backtrace` keeps the walk.

## Slice construction

Constructing a slice — `a[lo:hi]` — is checked the same way
(#5419): the program aborts unless `0 <= lo <= hi <= len(a)`.
`lo == hi == len` is legal (an empty slice at the boundary), and
the half-open forms check only the bound that is present (`a[lo:]`
requires `lo <= len`, `a[:hi]` requires `hi <= len`). Without the
construction check an oversized `hi` built a view extending past
the source; the access-time check compares against the slice's
*own* length, so every element of that view — including the bytes
past the source — was readable. Backends abort exactly as for an
index: natives exit 134 (the IR routes construction through the
`__slice_range(lo, hi, len)` helper), wasm traps, the interpreter
prints the slice cause line and exits 134.
The self-host backends check an array slice in its view helper
(`ssabytes.slice` / `slice_frame`), which aborts through
`__fern_slice_abort`, and a string slice in `$__fern_substr` and the
inline `str_slice` view emit. The inline emit branches to
`__fern_str_oob_abort`; the native `__fern_arr_slice` that copies a
shared array before a write is a Fern helper (#2649,
`asmcore.rt_src_arr_slice`) and calls `__fern_slice_abort`, declared
to it as a raw-floor signature. Both
are traps into the self-host's `__fern_report`, which prints the
same cause lines and backtrace as the natives' (#11405), honouring
the same `-backtrace` / `FERN_BACKTRACE=0` opt-out. Same status, same
four conditions — spelled with explicit `< 0` arms because Fern's
`i32` compares are signed where the hand-asm's were unsigned.

## Cost

Every array / slice element access carries one length load + compare +
branch. The branch is statically predictable (in-bounds is the common
path), so the steady-state cost is small; there is no `unsafe`/uncheck
escape hatch today.

## Testing

`internal/testing/e2e/array_bounds_test.go` asserts that out-of-range reads,
writes, negative indices, and slice indexing all abort on every
codegen backend, and that ordinary in-range indexing (every element
width, reads + writes, loops, slices) is unaffected.

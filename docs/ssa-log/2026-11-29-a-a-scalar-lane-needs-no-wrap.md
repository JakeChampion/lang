# A scalar lane needs no wrap on the natives

Fixes #17967. Part of #8171.

A scalar return carries each narrow integer lane as a word of 64 bits. The
callee encodes the lane with `__scalar_bits`, which `ssarc` lowers to an
extension with the signedness of the lane's type. The caller decodes it with
`__scalar_as`, a wrap with the same signedness. On x86-64 the wrap is a
`movslq` or a `movl`, and on arm64 it is a `sxtw` or a `mov`.

The extended word is already the wrapped value. So `ssa.lane_wraps` renames
the result of each `K_INT_WRAP` whose operand is a `call_word` of 64 bits to
that operand. `ssaprepare.with_selects` runs it, and only the native backends
call `with_selects`. wasm keeps the wrap, because its lanes are `i64` values.

Each producer of a 64-bit `call_word` lane extends at the source:

- `semscalarreturn.lower_return`, `set_lanes`, `tag_word` and `lane_set`
  encode with `__scalar_bits`. `lane_set` also writes the third element of
  the pair return of `(ref, ref, int)`.
- `flag_pair` packs two flags in one lane. The caller masks the word before
  its wrap, so the operand of that wrap is not a `call_word`.
- A counted lane holds a reference. Its wrap has the width of a pointer, and
  the lift drops it.

## Measurement

`bench/jpeg_decode.fern`, x86-64, `-O`, instructions from Callgrind 3.24.
Both builds exit 15.

| Compiler | Instructions |
|---|--:|
| main `4f798225` | 293,208,237 |
| main with the tuple splits of #17846, #17857 and #17874 reverted | 292,911,441 |
| main with this change | 292,902,225 |

The tuple splits moved `(Bits, i32)` from the pair return to the scalar
return, and `jpeg.decode` paid one `movslq` for each call of `jpeg.bits`.
With this change `jpeg.decode` is the same code as with the pair return.

`TestSelfHostScalarLaneNeedsNoWrap` holds the change. It checks negative and
narrow values in each kind of lane on x86-64, arm64 and wasm32. It also
checks that the callers on x86-64 have no extension of a lane.

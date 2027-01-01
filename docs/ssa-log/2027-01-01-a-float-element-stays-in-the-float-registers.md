# Measured 2027-01-01: an array element of a float type went through a general register

A load of an `f64` element on x86-64 was `movq` to a general register and
`movq` to a float register. A store was the reverse. On arm64 only the store
did this. An `f32` element did this on the two ISAs, for the load and the
store.

An `f64` element is now one `movsd` on x86-64, and an arm64 store takes the
value from the float register. For `f32`, `ssasingle` joins the access and the
move of its bits into one access with the element mark `f32`. That access is
`movss` on x86-64 and `ldr s` or `str s` on arm64.

An `f32` element that becomes an `f64` had a second fault on x86-64. The `f64`
went to a general register and back before its first use. The join removes that
too.

Retired instructions, x86-64, main at 626af671:

| Benchmark | Before | After |
| --- | --- | --- |
| `dot_f32` | 74,087,170 | 57,703,170 |
| `max_f32` | 197,244,818 | 177,659,106 |
| `array_scale_f64` | 21,287,643 | 21,283,643 |

No other row of `bench/` moves, except `jpeg_decode`, by less than 0.01%.

Wall time of a 400 by 400 matrix product, four times, x86-64 on a shared
container. Each cell has the median and the minimum in milliseconds:

| Element | Before | After |
| --- | --- | --- |
| `f64` | 200, 175 | 165, 145 |
| `f32` | 259, 188 | 222, 148 |

# The image has only the map kernels that a call names

A program that uses a map had each kernel of `core/map` in its image (#20973).
The tree shake keeps each name of `ts_routed_map_roots`, and the reach pass of `semsource` makes each runtime helper a root.
The two passes run before the lowering, and the lowering selects the kernel of each map operation (`ssarc.routed_map_site`).
So the roots are necessary before the lowering, and nothing removed a kernel that no operation selected.

`semhelperreach.select` ran after the lowering and removed each typed drop helper that no kept body reaches.
It now takes the declarations too.
`semsource.late_roots` names each declaration that is a root only for the lowering: a runtime helper that no code outside the program names.
`select` keeps such a declaration when a kept body names it.
`semlower.substitution` puts an empty body, which no backend emits, in the place of each declaration that `select` does not keep.

The pass runs only for a whole program with the reach pass on, as the reach pass of `semsource` does.

## Tests

- `TestSelfHostImageHasOnlyTheCalledMapKernels` builds a program that calls `insert` and `get_or`.
  On x86-64, arm64 and wasm32-wasi the listing has `__map_get_or_impl` and not 14 kernels that the program does not call, and the program runs.
- `TestSelfHostTypedHelperReachability` has 10 more cases for the declarations.
- `TestSelfHostTreeshakeKeepsMapRuntimeOnlyForLiveMapsX86_64`: a program that only names a map type in a signature now has no map runtime.
- `TestSelfHostTreeshakePrimitiveToString`: the generic case no longer finds `__primitive_i32_to_string` in the image.
  The listing had that body and no call to it.
  The two cases now also run the program.
- `TestSelfHostPtrWidthLiftX86_64` reads the body of `__map_lookup_keyed`.
  Its program now has a map of struct keys, because a map of integer keys calls only the specialized copies of that kernel.

## Measurement

Each compiler was built from its own tree for x86-64.
The table has the lines of the listing (`-emit asm`) and the bytes of the image.

| program | target | lines before | lines after | bytes before | bytes after |
| --- | --- | --: | --: | --: | --: |
| `bench/map_int.fern` | x86-64-linux | 10,287 | 6,004 | 35,648 | 21,280 |
| `bench/map_int.fern` | arm64-linux | 10,408 | 6,151 | 37,112 | 22,056 |
| `bench/map_int.fern` | wasm32-wasi | 14,570 | 9,254 | 34,381 | 22,606 |
| `bench/map_string.fern` | x86-64-linux | 11,565 | 7,720 | 41,120 | 28,000 |
| `bench/map_string.fern` | arm64-linux | 11,849 | 7,981 | 43,720 | 30,008 |
| `bench/map_string.fern` | wasm32-wasi | 15,402 | 10,177 | 38,116 | 26,759 |
| `bench/array_append.fern` | each of the three | no change | no change | no change | no change |

The compiler built by itself is 3,024 bytes smaller (39,396,000 to 39,392,976), because it calls most of the kernels.
It reproduces itself byte for byte.

Each runnable case of the conformance corpus gives the same result on x86-64 with the two compilers.
The 162 cases that use a map give the same result on arm64 and on wasm32-wasi.

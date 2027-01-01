# The code of Fern and of other compilers, 2027-01-01

Status: [record] the output of `scripts/compare-bench`, and what it shows.

`bench/compare/` has eight kernels in Fern, C, Rust and Go. Each language uses
the same algorithm, and each binary must print the same text. `results.json`
has the time of each run.

## Result

The least wall time in ms of 7 runs, x86_64 Linux, Intel(R) Xeon(R) Processor @ 2.30GHz.

| Kernel | Fern | GCC -O2 | Clang -O2 | Clang -O2, no vectors | Rust, LLVM | Rust, Cranelift | Go | GCC -O0 |
| --- | --: | --: | --: | --: | --: | --: | --: | --: |
| array_sum | 120 | 42 | 31 | 80 | 31 | 171 | 132 | 832 |
| calls | 188 | 136 | 165 | 166 | 179 | 316 | 277 | 477 |
| integer_loop | 330 | 262 | 217 | 215 | 232 | 388 | 299 | 555 |
| mandelbrot | 174 | 198 | 165 | 164 | 165 | 194 | 175 | 385 |
| matrix | 153 | 56 | 52 | 90 | 51 | 185 | 124 | 519 |
| shell_sort | 165 | 145 | 151 | 153 | 153 | 181 | 190 | 290 |
| sieve | 144 | 121 | 110 | 128 | 151 | 236 | 238 | 349 |
| trees | 109 | 176 | 206 | 211 | 220 | 372 | 315 | 282 |

The time of Fern as a multiple of each compiler, the geometric mean. The first row leaves out `trees`, which measures the allocator.

| Kernels | GCC -O2 | Clang -O2 | Clang -O2, no vectors | Rust, LLVM | Rust, Cranelift | Go | GCC -O0 |
| --- | --: | --: | --: | --: | --: | --: | --: |
| Code | 1.49 | 1.63 | 1.28 | 1.52 | 0.76 | 0.89 | 0.38 |
| All | 1.33 | 1.41 | 1.14 | 1.32 | 0.67 | 0.79 | 0.38 |

- Fern: fern 76613abfc57f
- GCC -O2: gcc (Ubuntu 13.3.0-6ubuntu2~24.04.2) 13.3.0
- Clang -O2: Ubuntu clang version 18.1.3 (1ubuntu1)
- Clang -O2, no vectors: Ubuntu clang version 18.1.3 (1ubuntu1)
- Rust, LLVM: rustc 1.100.1 (20ddd0171 2026-11-25)
- Rust, Cranelift: rustc 1.103.0-nightly (6537fe452 2026-12-31)
- Go: go version go1.27.5 linux/amd64
- GCC -O0: gcc (Ubuntu 13.3.0-6ubuntu2~24.04.2) 13.3.0

## What the numbers show

- Without the allocator, Fern is between Go and Clang with no vectors.
- The largest gap to GCC and Clang is `array_sum` and `matrix`. Those compilers
  make vector code from the loop, and Fern does not (#22570). Vectors are only
  a part of the gap. With no vectors, Clang takes 80 ms and 90 ms, and Fern
  takes 120 ms and 153 ms.
- `integer_loop` is 1.5 times the time of Clang. That kernel has no memory
  access, so the gap is in the code for the arithmetic and the branches.
- `trees` allocates and releases 10.5 million boxes. Fern is faster than each of
  the other compilers there. Go uses a garbage collector, and C and Rust use
  the `malloc` of glibc.

## Method and limits

- C uses `-ffp-contract=off`, and Go uses `GOAMD64=v2`. A fused multiply-add
  gives another result in `mandelbrot` and `matrix`, and then the times do not
  compare the same work.
- C and Rust with LLVM use `x86-64-v3`, which is the baseline of Fern.
- The Cranelift column is rustc with the Cranelift backend. Its standard
  library comes from LLVM, and its MIR optimizations are on.
- The kernels in C have no bounds checks. Fern, Rust and Go have them.
- The container has other load. The median of one binary was up to
  80% more than its least time. Do not read a difference of less than 15%.
- Eight small kernels do not show the speed of a large program.

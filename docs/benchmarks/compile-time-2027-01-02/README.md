# The compile time of Fern and of other compilers, 2027-01-02

Status: [record] the output of `scripts/compile-bench`, and what it shows.

The script generates one program in Fern, C, Rust, Go and Zig. It has 1,000,
10,000 or 100,000 lines. Each language has the same functions with the same
operations, and each binary must print the same number. `results.json` has the
time and the peak memory of each run.

## Result

The least wall time in seconds of 3 runs, x86_64 Linux, Intel(R) Xeon(R) Processor @ 2.30GHz.

### 1 job

| Build | Lines | Fern | GCC | Clang | Rust | Go | Zig |
| --- | --: | --: | --: | --: | --: | --: | --: |
| check | 1,000 | 0.030 | 0.011 | 0.026 | 0.043 | 0.105 | 0.201 |
| check | 10,000 | 0.167 | 0.029 | 0.064 | 0.256 | 0.166 | 0.225 |
| check | 100,000 | 2.31 | 0.222 | 0.414 | 2.59 | 1.02 | 0.463 |
| no optimization | 1,000 | 0.051 | 0.086 | 0.068 | 0.096 | 0.183 | 0.581 |
| no optimization | 10,000 | 0.407 | 0.662 | 0.253 | 0.493 | 0.504 | 0.708 |
| no optimization | 100,000 | 5.66 | 6.97 | 2.18 | 4.90 | 4.43 | 1.99 |
| optimization | 1,000 | 0.047 | 0.168 | 0.218 | 0.231 | 0.211 | 12.29 |
| optimization | 10,000 | 0.363 | 1.55 | 1.93 | 2.21 | 0.851 | 17.56 |
| optimization | 100,000 | 5.39 | 16.93 | 24.15 | 24.44 | 8.25 | 78.18 |

### 4 jobs

| Build | Lines | Fern | GCC | Clang | Rust | Go | Zig |
| --- | --: | --: | --: | --: | --: | --: | --: |
| check | 1,000 | 0.030 | 0.014 | 0.023 | 0.044 | 0.081 | 0.252 |
| check | 10,000 | 0.172 | 0.025 | 0.048 | 0.259 | 0.140 | 0.289 |
| check | 100,000 | 2.06 | 0.101 | 0.228 | 2.72 | 0.801 | 0.713 |
| no optimization | 1,000 | 0.051 | 0.060 | 0.054 | 0.098 | 0.150 | 0.308 |
| no optimization | 10,000 | 0.378 | 0.254 | 0.123 | 0.447 | 0.309 | 0.369 |
| no optimization | 100,000 | 5.44 | 2.32 | 0.587 | 4.28 | 2.64 | 1.06 |
| optimization | 1,000 | 0.047 | 0.071 | 0.100 | 0.234 | 0.155 | 12.68 |
| optimization | 10,000 | 0.348 | 0.649 | 0.673 | 1.20 | 0.413 | 16.22 |
| optimization | 100,000 | 5.12 | 6.17 | 8.01 | 11.06 | 3.76 | 81.12 |

### Peak memory in MB, 1 job

| Build | Lines | Fern | GCC | Clang | Rust | Go | Zig |
| --- | --: | --: | --: | --: | --: | --: | --: |
| check | 1,000 | 21 | 14 | 77 | 81 | 23 | 99 |
| check | 10,000 | 42 | 19 | 80 | 117 | 46 | 103 |
| check | 100,000 | 256 | 72 | 108 | 454 | 294 | 139 |
| no optimization | 1,000 | 28 | 27 | 86 | 107 | 60 | 129 |
| no optimization | 10,000 | 68 | 65 | 96 | 172 | 64 | 139 |
| no optimization | 100,000 | 443 | 315 | 211 | 810 | 315 | 223 |
| optimization | 1,000 | 30 | 33 | 92 | 112 | 60 | 335 |
| optimization | 10,000 | 66 | 102 | 104 | 160 | 74 | 385 |
| optimization | 100,000 | 436 | 355 | 214 | 602 | 497 | 1654 |

- Fern: fern 1af30f2e30fc
- GCC: gcc (Ubuntu 13.3.0-6ubuntu2~24.04.2) 13.3.0
- Clang: Ubuntu clang version 18.1.3 (1ubuntu1)
- Rust: rustc 1.100.1 (20ddd0171 2026-11-25)
- Go: go version go1.27.5 linux/amd64
- Zig: 0.17.1

## What the numbers show

**Builds with optimization.** With one job, Fern is the fastest at each size.
At 100,000 lines it takes 5.4 s. Go takes 1.5 times as long, GCC 3.1 times,
and Clang and Rust 4.5 times. Fern makes slower code than GCC, Clang and Rust,
so these builds do not do the same work. The
[comparison of the code](../compilers-2027-01-01/README.md) has those numbers.

**Four jobs.** Fern is the fastest up to 10,000 lines. At 100,000 lines Go
takes 3.8 s and Fern takes 5.1 s. Four jobs remove 5% of the time of Fern,
54% of that of Go and 64% of that of GCC. The `plan` phase is 45% of the time
of Fern and uses one job (#22619).

**Builds with no optimization.** The size is 100,000 lines, with one job.
Zig takes 2.0 s, Clang 2.2 s, Go 4.4 s and Fern 5.7 s.

- `fern -quick` is not faster than a full build here. It does not inline, so
  it writes 40% more lines of assembly for these small functions.
- A trial of `-quick` with the inliner was 15% faster on this program, and 20%
  slower on the source of the compiler. Thus `-quick` did not change.

**Checks.** At 100,000 lines Fern takes 2.3 s. Rust takes 2.6 s, Go 1.0 s,
Zig 0.46 s and GCC 0.22 s. This is the largest gap, and an editor waits for it
(#22621).

**Growth.** From 10,000 to 100,000 lines, the time of Fern grows 15 times for a
build with optimization. The instructions grow 9.6 times, so no pass does more
work for each line. The cause of the rest is probably the wait for memory, which
#11534 is about.

**Memory.** At 100,000 lines, a full build in Fern has a peak of 436 MB. Clang
has 214 MB, GCC 355 MB, Go 497 MB, Rust 602 MB and Zig 1,654 MB.

## Method and limits

- The program has structs, integer loops with branches and tables, selections
  and float functions. It has no strings, no allocation in a loop and no
  generic functions. A real program has them.
- Each build is clean. Each round has another constant in the program, and the
  caches for the program are new. The memo of the certifier of Fern is off.
- The standard library of each compiler is ready before the first round, with
  one exception. Zig compiles its library from source in each program. A Zig
  program that prints one line takes 12 s with `-OReleaseFast`.
- A build with N jobs has N processors. With four jobs, the program in C and in
  Rust has four files, because these compilers divide the work by file or
  module.
- The check of Go is `go vet -atomic`, because Go has no command that stops
  after the type check. Zig checks the functions that the program reaches. That
  is each function here.
- The peak memory is that of the largest process, with one job. A value below
  20 MB can be that of the script.
- The container has other load. Do not read a difference of less than 15%.

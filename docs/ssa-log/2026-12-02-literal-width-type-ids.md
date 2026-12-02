# Numeric type IDs for literal inference

Each literal group holds a type ID. The module holds one table of numeric types.
Each function keeps its own union parents. The table distinguishes widths, signs and polymorphic literals.

## Fixed compiler input

The base was `d296b9d07932`. The change was `62ab8726aa33`.
Each stage-2 compiler compiled the same base source for x86-64 Linux.
Callgrind counted instructions with IR verification on and the proof cache off.

| Workload | Base instructions | Type ID instructions |
| --- | ---: | ---: |
| Check the checker driver | 19,134,492,949 | 19,134,345,286 |
| Compile the checker driver | 99,362,337,555 | 99,362,265,345 |
| Compile the string sort benchmark | 1,064,991,947 | 1,064,977,142 |
| Compile the draw blend benchmark | 1,962,209,489 | 1,962,191,361 |

The full checker compile allocated 77,169,333 objects on the base and 77,168,170 with type IDs.
Both compilers freed every object and produced identical output. The stage-2 compiler grew by 2,752 bytes.
With 64 open integer locals, stage 1 used 1,767 more instructions. With 64 mixed numeric locals, it used 4,880 fewer.

An instrumented checker compared the exact type fields and union parents for 6,244 groups in 2,576 bodies.
All fields and parents matched. The corpus had 2,120 sources and three targets. Both compilers emitted 4,500 identical binaries and refused the same 1,860 inputs.
All 542 JSON diagnostic comparisons and nine target output comparisons matched.

A separate prototype gave signed i32 and i64 direct IDs. It saved another 7,617 instructions on string sort and 9,508 on draw blend.
A shared initial state cost more instructions on both benchmarks. The measurements above apply to the original type ID table.

## Integration with the type enum

The base was `248c6cf64c9f`. Both compilers used the stage-0 release for `c840eb5065ab`.
The checkout comparison covered all 5,973 compiler, standard library and conformance files on each side.

The certifier refuted 5,578 mutants, up from 5,575. One extra record for `checker__lit_settled` accounts for all three.
The other 2,436 mutant records matched. Both compilers weakened 214 mutants and missed 267.

Each compiler passed 63 focused comparisons at stage 1 and 63 at stage 2.
Six more comparisons covered numeric literals in imported functions and closures.
For each optimization mode, the two compilers produced identical binaries and execution results.
The targets were x86-64 Linux, ARM64 Linux and WASI. Both compiler lint checks passed.

For all 554 JSON diagnostic comparisons, the exit status and both output streams matched.

| Input source | Base compiler, shared appends | Type ID compiler, shared appends | Bytes copied by either compiler |
| --- | ---: | ---: | ---: |
| Base checker driver | 577,021 | 577,021 | 36,682,140 |
| Type ID checker driver | 577,335 | 577,335 | 36,691,308 |

Both compilers copied the same number of bytes for each fixed input.
The larger source added 314 shared appends and 9,168 bytes to the census.
Main already exceeded its pin of 27,989,556 bytes before this change.
The comparison against the measured base passed the 1% copy tolerance for both rows.
The earlier 31.06% difference between main and its byte pin needs a separate measurement on CI.

The strict certifier check passed all five rows. Both builds left 751 cases unproved for the native driver and 87 for the WASI checker.
Both stage-2 compilers reproduced themselves byte for byte at stage 3.
The base compiler was 22,686,576 bytes. The type ID compiler was 22,689,328 bytes.

Nine comparisons matched on Linux, Android, Darwin, WASI, WASI HTTP and the targets `arm64-freestanding` and `x86-64-freestanding`.
The full checker build allocated 73,942,665 objects, down from 73,943,522. Both compilers freed every object.
The build with 64 mixed locals allocated 77,731 objects, up from 77,729. Both pairs produced identical binaries.

| Optimized stage-2 build | Base instructions | Type ID instructions | Instructions saved |
| --- | ---: | ---: | ---: |
| String sort | 700,021,345 | 700,020,520 | 825 |
| Draw blend | 1,370,342,558 | 1,370,342,149 | 409 |

Each compiler built the same base source with the same arguments. Both benchmarks produced identical binaries.
The separate direct-ID prototype used 700,014,047 instructions for string sort and 1,370,336,051 for draw blend.
It produced the same binaries as the other compilers.

Ten focused Go tests passed. They cover literal scopes, inferred returns, numeric folds and target widths.
The first run reached its ten-minute limit after four tests. A second run completed the other six.
The formatter accepted the checker and rejected a deliberately unformatted file.

On the integrated checker driver, the trace matched for 3,117 groups in 1,285 bodies.
The comparison covered the exact type fields and the union parent of each group.

The integrated conformance comparison covered 2,150 source files and three targets.
Both compilers emitted 4,551 identical binaries and refused the same 1,899 inputs.

The integrated stage-2 compilers built the same checker driver with verification on.
The base used 62,904,777,139 instructions. The type ID build used 62,904,728,866, a reduction of 48,273 instructions.
Both emitted the binary with SHA-256 `d431c1254c92b798b278bbe60af627cec669ef3ae7418f75a907552889496663`.

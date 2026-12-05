# Numeric type IDs for literal inference

Part of #11534 and #8171.

The checker stores one numeric type ID per literal group. Each module shares a table across its function bodies and top-level statements.
The table reserves four IDs for an open group, signed i64, a polymorphic f64 literal and signed i32.
Other numeric types get an ID on first use. The lookup preserves the width, sign and polymorphic flag. Each group keeps its own union parent.

## Selection on `248c6cf64c9f`

The base was `248c6cf64c9f`. The stage-0 release was `c840eb5065ab`.
Each stage-2 compiler built the same base source with identical arguments. Callgrind counted instructions on x86-64 Linux.
IR verification and RC certification were on. The proof cache was off.

| Stage-2 workload | Base | Initial type ID table | Direct IDs for signed i32 and i64 |
| --- | ---: | ---: | ---: |
| Compile the checker driver | 62,904,777,139 | 62,904,728,866 | 62,904,695,719 |
| Compile string sort with `-O` | 700,021,345 | 700,020,520 | 700,014,047 |
| Compile draw blend with `-O` | 1,370,342,558 | 1,370,342,149 | 1,370,336,051 |

The direct IDs gave the lowest instruction count on all three builds.
They saved 81,420 instructions on `compiler/drivers/checker_check_run.fern`, 7,298 on string sort and 6,507 on draw blend.
The check-only build fell from 21,869,279,729 instructions to 21,869,163,149, a reduction of 116,580.
Each workload produced identical output across all three compilers. The checker binary had SHA-256 `d431c1254c92b798b278bbe60af627cec669ef3ae7418f75a907552889496663`.

| Metric | Base | Initial table | Direct IDs |
| --- | ---: | ---: | ---: |
| Objects allocated to compile the checker driver | 73,943,522 | 73,942,665 | 73,942,652 |
| Stage-2 compiler size in bytes | 22,686,576 | 22,689,328 | 22,689,376 |

All three compilers freed every object. The direct IDs saved 870 allocations on the checker driver.
A small program with 64 mixed numeric locals cost two extra allocations. Its output matched.

## Compiler checks

- The checkout comparison covered all 5,973 compiler, standard library and conformance files per side.
- The formatted and unformatted direct-ID sources produced identical stage-1 and stage-2 compilers. Both final stage-2 compilers reproduced themselves at stage 3.
- An instrumented checker compared the union parents and exact type fields for 3,117 groups in 1,285 bodies. Every field and parent matched.
- The conformance comparison covered 2,150 sources on x86-64 Linux, ARM64 Linux and WASI. Both compilers emitted 4,551 identical binaries and refused the same 1,899 inputs.
- All 554 JSON diagnostic comparisons matched on the exit status and both output streams. Nine fixed target outputs matched across Linux, Android, Darwin, WASI, WASI HTTP and the two bare-metal targets.
- Stage 1 and stage 2 each passed 63 focused comparisons. Six more comparisons covered imports and closures with and without optimization.
- All ten targeted Go tests and both compiler lint checks passed. The formatter accepted the final checker source and rejected an unformatted control.

## Certifier and copy counts

The certifier refuted 5,578 mutants, up from 5,575. One extra record for `checker__lit_settled` accounts for all three.
The other 2,436 records matched. Both compilers weakened 214 mutants and missed 267.
Both left 751 cases unproved for the native driver and 87 for the WASI checker. All five checks passed at zero tolerance.

| Checker source | Base compiler, shared appends | Direct-ID compiler, shared appends | Bytes copied by either compiler |
| --- | ---: | ---: | ---: |
| Base | 577,021 | 577,021 | 36,682,140 |
| Direct IDs | 577,353 | 577,353 | 36,695,676 |

The compiler change had no effect on copies for either fixed input. The changed source added 332 shared appends and 13,536 bytes.
Both rows passed the 1% tolerance against the measured base. Main already exceeded its 27,989,556-byte pin by 31.06% before this change.

## Integration on `bdce6f64d6c4`

Both compilers passed the bootstrap smoke test. Across x86-64 Linux, ARM64 Linux and WASI,
83 executable pairs matched byte for byte and produced the expected results.
Another 39 comparisons matched the expected refusals and their diagnostics.

The candidate matched all 2,385 existing per-function mutation records. The added
`checker__lit_settled` record accounts for three more refutations, bringing the
x86-64 checker total from 5,242 to 5,245. Both builds weakened 199 mutants and
missed 302. Both left 798 native values and 117 WASI values unproved.
All five certifier metrics matched their pins at zero tolerance.

The copy-on-write benchmark measured 576,041 shared appends and 28,451,356 copied
bytes on main, and 576,379 shared appends and 28,467,164 copied bytes with the
candidate. Both builds passed the existing copy-on-write limits.

## Integration on `5ff8136bd7eb`

Both compilers passed the bootstrap smoke tests. The two hexadecimal literal cases
produced byte-identical executables and the expected exit codes on x86-64 Linux,
ARM64 Linux and WASI. Both compilers rejected the two out-of-range literal cases
with identical diagnostics on all three targets.

All 2,385 existing mutation records matched. The added `checker__lit_settled`
record refuted three mutants, raising the measured checker count from 5,243 to
5,246. Both compilers weakened 199 mutants and missed 302. The native and WASI
unproved counts were 797 and 117 respectively on both builds. All five rows
passed the strict check with zero tolerance.

## Integration on `5ddac07f6719`

Both compilers passed the bootstrap smoke tests and all 39 parser checks. The
parser test binaries matched byte for byte. Five literal-width cases on each of
three targets produced identical executables or identical refusal diagnostics
and met their expected outcomes, including integer literals beside an f32.

On the source revision used for the repository pins, `0cf12fa3`, the rebuilt
compilers measured 5,246 and 5,249 refutations, respectively. Both weakened 200
mutants and missed 302. On the current source, the candidate preserved all 2,388
existing mutation records and added three refutations in `checker__lit_settled`.

| Current source | Refuted (pin) | Weakened (pin) | Missed (pin) |
| --- | --- | --- | --- |
| Main | 5,248 (5,246) | 201 (200) | 302 (302) |
| Candidate | 5,251 (5,249) | 201 (200) | 302 (302) |

Both strict checks failed the refuted and weakened rows. The additional main
record for `parser__try_payload_spelling` accounts for two refutations and one
weakened mutant since the pinned source. The native and WASI unproved counts
matched their pins of 797 and 117 on both builds.

## Integration on `3330093e313e`

All five strict certifier checks passed on both main and the candidate. Main
refuted 5,247 mutants, and the candidate refuted 5,250. All 2,388 existing
records matched. The additional record was `checker__lit_settled`. Both builds
weakened 202 mutants, missed 302, and left 797 native and 117 WASI values
unproved. Measuring the checker sources used for the upstream pins at
`43315ca2` reproduced the same mutation counts on both sides.

Both compilers passed the bootstrap smoke tests. The 41 native parser tests
passed with byte-identical test binaries. All 15 literal-width comparisons
across x86-64 Linux, ARM64 Linux and WASI matched their expected outcomes.

## Integration on `980ce88227a9`

Main refuted 5,249 mutants and the candidate refuted 5,252. The candidate
matched all 2,388 existing mutation records. The additional record for
`checker__lit_settled` accounted for the three extra refutations. Both builds
weakened 200 mutants, missed 301, and left 117 WASI values unproved.

Four of the five strict checks passed on each build. Both measured 797 native
unproved values against the zero-tolerance pin of 798. The feature branch
updates only the refuted count. All 30 literal-width and associated-call
comparisons passed across x86-64 Linux, ARM64 Linux and WASI.

## Earlier fixed input

The original table at `62ab8726aa33` preceded the type enum. Both compilers built the base source at `d296b9d07932`.

| Stage-2 workload | Base instructions | Initial table instructions |
| --- | ---: | ---: |
| Check the checker driver | 19,134,492,949 | 19,134,345,286 |
| Compile the checker driver | 99,362,337,555 | 99,362,265,345 |
| Compile string sort with `-O` | 1,064,991,947 | 1,064,977,142 |
| Compile draw blend with `-O` | 1,962,209,489 | 1,962,191,361 |

The initial table saved 1,163 allocations on the full checker build and produced the same binary.
On stage 1, 64 open integer locals cost 1,767 more instructions. The build with 64 mixed numeric locals saved 4,880 instructions.
A direct-ID prototype saved another 7,617 instructions on string sort and 9,508 on draw blend.
A shared initial state cost more instructions on both benchmarks.

All 6,360 conformance results, 542 JSON diagnostics and nine target outputs matched.
The instrumented checker matched all 6,244 groups and their parents in 2,576 bodies.

## Index expression rewrite facts on `f0828c4140b1`

The checker now uses the width table together with a per-body index of expression facts.
The index groups call arguments and receivers by source position.
Float demands use a numeric position, expression kind and name or operator.
This preserves distinct expressions that share coordinates. The first composite fact still wins.
Conflicting scalar tags still suppress the rewrite.

The pinned stage 0 built both stage-1 compilers. Each stage-1 compiler built stage 2 from its own sources.
At each stage, 227 literal, payload and generic-call fixtures produced identical binaries or diagnostics on three targets.
The new nested-call fixture also produced its expected output on x86-64 Linux, arm64 Linux and WASI.

Stage-2 Callgrind counted the instructions to check one function with repeated nested generic calls.
Each of its N statements creates an i64 array with two calls to `choose`, then adds its first element to a sum.
IR verification and certification were on. The proof cache was off.

| N | Main instructions | Candidate instructions |
| ---: | ---: | ---: |
| 16 | 156,218,748 | 156,215,458 |
| 64 | 190,940,623 | 190,288,962 |
| 256 | 369,537,411 | 357,440,037 |

The full optimized compile of the small regression fixture rose from 225,462,356 to 225,476,041 instructions.
The optimized string sort rose from 723,051,058 to 723,073,404. Both pairs emitted identical binaries.
The scaling result measures bodies with many rewrites. It does not establish a whole-compiler speedup.

The five strict certifier rows passed on each source tree. Only the refuted mutant total changed, from 5,249 to 5,262.
The old float key accounts for two removed refutations. Its replacement accounts for one.
The agreement and width functions add six. Release and drop functions for the two new record types add eight.
Both builds measured 200 weakened and 301 missed mutants, 797 native unproved values and 117 WASI unproved values.

On the same frozen main source, the full stage-2 checker-driver compile used
60,441,461,028 instructions on main and 60,442,533,225 with the expression index.
The increase was 1,072,197 instructions (0.0018%). Both compilers emitted the same binary
with SHA-256 `ef2f1939218c83f299d626e5630df4040981c926eff577915d3ad8906d5cd557`.

## Skip empty expression indexes

A trace of the frozen checker-driver build found 952 calls to `settle_lit_body`.
All 952 had empty call, receiver and float fact lists. Of those bodies, 855 still had binding
rewrite candidates. Whenever the expression fact lists are empty, the checker
shares one empty index across the three lookups and still applies binding rewrites. Bodies that contain
expression facts use the existing position index and agreement rules.

Stage-2 Callgrind used the same source for each comparison. The first index column
records the previous PR head. All emitted binaries matched main byte for byte.

| Fixed workload | Main | First index | Shared empty index | Change from main |
| --- | ---: | ---: | ---: | ---: |
| Checker driver | 60,441,461,028 | 60,442,533,225 | 60,441,218,710 | -242,318 |
| String sort, optimized | 723,051,058 | 723,073,404 | 723,045,047 | -6,011 |
| Draw blend, optimized | 1,425,581,864 | 1,425,595,070 | 1,425,578,176 | -3,688 |
| Nested-call regression, optimized | 225,462,356 | 225,476,041 | 225,464,514 | +2,158 |
| 256 nested-call statements, check only | 369,537,411 | 357,440,037 | 357,434,354 | -12,103,057 |

The 16- and 64-statement checks took 156,195,375 and 190,271,759 instructions.
The 256-statement case used 3.28% fewer instructions than main. The three executables emitted the expected sums of 80, 320 and 1,280.

Skipping only bodies without any rewrite candidates took 60,442,062,217
instructions on the checker driver. Storing the expression tables in an
`Option` took 60,441,136,951 but added one unproved ownership value in
`checker__settle_lit_body` on native and WASI. The shared index preserved all
five strict certifier counts and every per-function mutant record from the first
index. The nested-call regression had zero unpaired allocations on x86-64.

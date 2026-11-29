# Reuse the match subject type in literal inference

Part of #11534 under #8171.

Literal inference checks the subject of a match before it visits the arms. For a constructor call, it now uses that type again to infer literal widths in the payload. A call through a name in scope keeps its original type. Local declarations still check the name before they check the call. Both paths apply the same qualification rules and payload checks.

## Compiler cost

The stage-2 compilers read fixed source from `0056fdd73e01`. The compiler, standard library and conformance inputs also match main at `ed04e10b36f1`. Callgrind counted x86-64 instructions. Each pair used the same input directory, compiler path, arguments and output path.

| Workload | Main | Branch | Instructions saved |
| --- | ---: | ---: | ---: |
| Full checker compile | 98,558,054,997 | 98,557,822,254 | 232,743 |
| Check only | 15,012,859,358 | 15,012,394,000 | 465,358 |
| Constructor, 1 match | 19,349,987 | 19,346,145 | 3,842 |
| Constructor, 16 matches | 27,292,950 | 27,231,748 | 61,202 |
| Constructor, 64 matches | 56,156,901 | 55,912,152 | 244,749 |
| Function call, 64 matches | 58,095,930 | 58,089,256 | 6,674 |
| Local value, 64 matches | 50,619,372 | 50,619,162 | 210 |
| `conformance/cases/control_value_statement_arms/main.fern` | 1,163,764,454 | 1,163,758,037 | 6,417 |
| `conformance/cases/boolean_scalar_dispatch/main.fern` | 2,834,052,281 | 2,833,921,966 | 130,315 |
| `bench/hex_encode.fern` | 911,841,795 | 911,836,286 | 5,509 |
| `coreutils/sort.fern` | 6,090,057,830 | 6,089,846,822 | 211,008 |

All paired outputs matched. The full compile emitted the same checker binary with SHA-256 `9ad4290175f220e74133c3100ef4d9256737a0abed5f15950cff9179ef008146`. Main allocated and freed 74,318,420 objects. The branch allocated and freed 74,318,285 objects, or 135 fewer. The stage-2 compiler shrank by 144 bytes.

In a separate instrumented compile of the checker, 33 of 107 call subjects reused their checked type. In the compile of `coreutils/sort.fern`, 23 of 26 did. Each of the 64 constructor matches reused its type. All 64 calls through a declared function kept the original subject type. Each avoided the old allocation of a separate unknown result.

A second instrumented pair recorded the subject type before the arms, including the reason for an unknown type and the ID of an inference variable. It also recorded the ordered scalar and composite payload sites, group parents, widths and binding keys. These records matched at all 107 call subjects on the checker, all 26 on sort, and on the focused cases with scalar and composite payloads.

## Reproduce the measurements

Use the repository's pinned stage 0 to compile `compiler/fern.fern` for x86-64 Linux. Run that compiler on its own sources to build stage 2. From the fixed main tree, point `./cc` at each stage-2 compiler in turn.

```sh
export FERN_IR_VERIFY=quiet FERN_RC_CERTIFY=1 FERN_RC_CERTIFY_MEMO=0
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -target x86-64-linux -o out compiler/checker.fern internal/stdlib
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -check compiler/checker.fern internal/stdlib
```

The fixture declares `maybe(v: i32): Option[i32]` and returns `Some(v)` from it. In `main`, declare `let seed = 1;`, `let opt = Some(seed);` and `let total: i32 = 0;`. Repeat the match below the specified number of times. Return `total` minus that number. For the controls, use `maybe(seed)` or `opt` as the subject.

```fern
match (Some(seed)) {
  Some(v) => { total = total + v; },
  None => { return 1; }
}
```

## Verification

Both compilers reproduced their stage-2 binaries at stage 3. The full conformance reports matched on 6,339 rows, including 4,491 binary pairs and 1,848 refusals. The report SHA-256 was `5c3ba65f5ea8fa2ae65ab1249de1531f20ecbfa4b97159d1a890569bd7483b4c`. All 538 expected-error JSON diagnostics and nine fixed outputs matched. These outputs include the HTTP component and both freestanding assemblies.

The 144 focused comparisons covered imported and shadowed names, generic receivers, tuple and array payloads, value blocks, unknown subjects and rejected calls. They ran on x86-64 Linux, ARM64 Linux and WASI. All 18 additional sanitizer and leak comparisons ended with zero live bytes.

Eleven targeted Go tests passed. They covered the call-subject, literal-width, guard and ownership tests. All 27 comparisons of the generated fixtures passed on three targets. Both builds of the sort command matched GNU sort in four cases per target. The changed source passed the formatter and both compiler ratchets.

Both compilers passed 115 ownership certifier cases. Each reported 747 native driver and 67 WASI checker operations without an ownership proof. Each refuted 5,373 planted mutations, weakened 229 and missed 231. Of 2,371 per-function records, 2,370 matched exactly. Three refutations moved from `lit_enum_local` to `lit_checked_enum`.

Both stage-1 compilers measured 65,477,876 shared-array bytes in 1,007,523 copies on main source. On branch source both measured 65,482,788 bytes in 1,007,567 copies. The branch difference was 4,912 bytes and 44 copies. Main CI also measured 65,477,876 bytes and 67 WASI operations. Its baseline update held both rows.

# One scalar name test for the ownership proofs

Part of #11534 under #8171. Fixes #18053.

Three ownership proofs of the checker read a type as its spelling, one part at a time. `ow_value_data` proves that a type is immutable copyable data. `ow_no_handle_in` proves that a type holds no handle. `lu_primitive_array_copy` finds an array of scalars. Each proof stops at the name of a scalar type.

Each proof held its own list of 15 to 17 scalar names and searched the list with `util.has_str`. A part that names a struct failed each comparison of the list. In the check of `compiler/checker.fern` by a `-g` build, the two larger proofs made 626,827 of these searches for 85,315,030 instructions.

`typeinfo.is_scalar_type_name` now replaces the three lists. It refuses a name that is shorter than 2 bytes or longer than 7 bytes. Then it compares the name with only the scalar names that start with the same byte.

## A struct with the name of a type that the language does not have

The three lists contained `i8` and `isize`. Fern has neither type, thus a program can give these names to its structs. The proofs stopped at such a name and did not read the fields of the struct. A `@value` record accepted a field of the type `isize` when the struct `isize` held a `Cell`.

`typeinfo.is_scalar_type_name` names only the types that the language has. The conformance case `diag_e051_value_struct_with_a_scalar_like_name` gives E051 for a `@value` record that holds such a struct, directly and as an array element. The case `value_record_holds_each_scalar_type` holds a field of each scalar type and passes the record to an `own` parameter.

## Compile costs

Both stage-2 compilers read the fixed sources of `399e8be2`. Callgrind counted x86-64 instructions with verification enabled. Each pair used the same current directory, source arguments and output path.

| Workload | Main | Branch | Instructions saved |
| --- | ---: | ---: | ---: |
| Full compile of `compiler/drivers/checker_check_run.fern` | 99,215,784,649 | 99,130,841,570 | 84,943,079 |
| Check only of `compiler/checker.fern` | 14,972,748,119 | 14,900,736,003 | 72,012,116 |

The full compile emitted the same x86-64 binary on both sides. Allocation counts were not measured.

## Reproduce the measurements

Build `compiler/fern.fern` for x86-64 Linux with the pinned stage 0. Use that executable to build the compiler of each side. Set `cc` to each stage-2 compiler in turn and run these commands in the fixed source tree.

```sh
export FERN_IR_VERIFY=quiet FERN_RC_CERTIFY=1 FERN_RC_CERTIFY_MEMO=0
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -target x86-64-linux -o out compiler/drivers/checker_check_run.fern internal/stdlib
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -check compiler/checker.fern internal/stdlib
```

## Where the rest of the proof cost is

`ow_value_data` costs 426 million instructions in the check of `compiler/checker.fern`, in 1,674 walks of 159 parts each on average. A walk of one spelling reads again the declarations that the walk of a different spelling read. A result for each declaration, kept between walks, removes most of this cost. But a walk expands a generic declaration with the arguments that it meets first. Thus that change needs a proof of its own.

## Verification

The branch compiler reproduced its stage-3 binary at stage 4.

The compilers of the two sides ran `-check` on 3,844 sources: each conformance case, each file of `tests/stdlib`, the coreutils, findutils, sed and diffutils ports, the examples and each compiler module. The output and the exit code matched on each source but one. That source is the new case `diag_e051_value_struct_with_a_scalar_like_name`, which only the branch refuses.

These tests passed: `TestSelfHostCheckerCodesX86_64`, `TestSelfHostCheckerDifferentialX86_64`, `TestSelfHostCheckerBundleDifferentialX86_64`, the checker code sequence tests, `TestSelfHostVariantLender` and the `TestSelfHostOwned` tests. The `diag_e05`, `value_`, `own_` and `secret_value` cases of `TestFernFixturesSelfHostCheck` and `TestFernFixturesSelfHostX86_64` passed also, and `TestFernFixtures` passed on the two new cases.

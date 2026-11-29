# Bind the type parameters of a call only for a result that names one

Part of #11534 under #8171.

The checker gives a call of a declared function its result type in `sig_call_type`. For a generic function, it first bound each type parameter from the arguments of the call. It used the bindings only when the declared result held a type parameter. A call of `has[T](xs: T[], x: T): boolean` thus typed each argument and matched it against its parameter, and then returned `boolean`.

`inferred_sig_ret` now finds the bindings itself, and only for a declared result that holds a type parameter. It needs no bindings from its caller, and `sig_call_type` no longer makes them. A call whose result comes from `ret_typevar_arg_type` makes none.

The bindings have no other reader on this path. The diagnostic walks and the annotation pass find their own bindings, as before.

## Compile costs

Both stage-2 compilers read the fixed sources of `82b5c5a6`. Callgrind counted x86-64 instructions with verification enabled. The two compiler paths have the same length. Each pair used the same current directory, source arguments and output name.

| Workload | Main | Branch | Instructions saved |
| --- | ---: | ---: | ---: |
| Full compile of `compiler/drivers/checker_check_run.fern` | 99,444,245,698 | 99,289,600,513 | 154,645,185 |
| Check only of `compiler/checker.fern` | 15,128,786,098 | 14,970,717,321 | 158,068,777 |

The check-only workload is 1.04% smaller. On main, a debug build of the same check called `call_type_bindings` 25,416 times from `sig_call_type`. Those calls cost 325,438,651 instructions.

The full compile emitted the same x86-64 binary on both sides. The stage-2 compiler shrank by 1,536 bytes. Allocation counts were not measured.

## Reproduce the measurements

Build `compiler/fern.fern` for x86-64 Linux with the pinned stage 0. Use that executable to build the same compiler again. Set `cc` to each stage-2 compiler in turn and run these commands in the fixed source tree.

```sh
export FERN_IR_VERIFY=quiet FERN_RC_CERTIFY=1 FERN_RC_CERTIFY_MEMO=0
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -target x86-64-linux -o out compiler/drivers/checker_check_run.fern internal/stdlib
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -check compiler/checker.fern internal/stdlib
```

## Verification

The branch compiler reproduced its stage-2 binary at stage 3.

The new conformance case `a_generic_call_with_a_concrete_result_takes_its_declared_type` calls generic functions that return `i32`, `string`, `boolean` and `i64`. The arguments are literals, lambdas, generic records, generic enum values and an empty array with a written type argument. The Go oracle, the self-host interpreter and the x86-64, ARM64 and WASI outputs agree on the case. It has a row of 0 in the leak census.

These tests passed: the checker code, code sequence, differential, bundle differential, variant scope differential and hint text suites, `TestSelfHostCheckerX86_64`, `TestSelfHostCheckerWasm` and `TestConformanceLeakCensusX86_64`.

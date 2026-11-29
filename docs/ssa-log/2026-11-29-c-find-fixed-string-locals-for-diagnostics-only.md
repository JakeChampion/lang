# Find the fixed string locals for the escape diagnostics only

Part of #11534 under #8171.

The slice escape analysis of the checker walks each function for two results. The first is the set of parameters that the result of the function can view. A fixpoint over the call graph reads this set. The second is the E063 diagnostics. The check pass reads the diagnostics only for a function that returns a view, returns a record that holds a view, or stores a slice.

A `string` local that the body never assigns is local storage for the diagnostics. To find these locals, the checker typed the initialiser of each local that has no type annotation. It did this for every function before the fixpoint started.

The set of viewed parameters does not depend on local storage. Each root helper tests the parameter names before it tests the local names, and local storage sets only the `local` flag. Thus the fixpoint walk now starts with no fixed string locals. The checker finds them only for a function whose diagnostics it reads.

`slice_viewed_params` gives the first result and `slice_escape_diags` gives the second. `SlcFunction` no longer holds the list.

## Compile costs

Both stage-2 compilers read the fixed sources of `a5a9cdbe`. Callgrind counted x86-64 instructions with verification enabled. Each pair used the same compiler path, current directory, source arguments and output path.

| Workload | Main | Branch | Instructions saved |
| --- | ---: | ---: | ---: |
| Full compile of `compiler/drivers/checker_check_run.fern` | 99,612,539,486 | 99,542,828,916 | 69,710,570 |
| Check only of `compiler/checker.fern` | 15,180,877,373 | 15,122,558,307 | 58,319,066 |

On main, the calls of `check_expr` from the removed walk cost 46,227,223 instructions in 14,705 calls in the check-only workload.

The full compile emitted the same x86-64 binary on both sides. Allocation counts were not measured.

## Reproduce the measurements

Build `compiler/fern.fern` for x86-64 Linux with the pinned stage 0. Use that executable to build the same compiler again. Set `cc` to each stage-2 compiler in turn and run these commands in the fixed source tree.

```sh
export FERN_IR_VERIFY=quiet FERN_RC_CERTIFY=1 FERN_RC_CERTIFY_MEMO=0
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -target x86-64-linux -o out compiler/drivers/checker_check_run.fern internal/stdlib
valgrind --tool=callgrind --callgrind-out-file=/dev/null ./cc -check compiler/checker.fern internal/stdlib
```

## Verification

The branch compiler reproduced its stage-2 binary at stage 3.

The two stage-2 compilers ran `-check` on 3,290 sources: each conformance case, each file of `tests/stdlib`, the coreutils, findutils, sed and diffutils ports, the examples and each compiler module. The output and the exit code matched on each source. Fifteen of the sources give E063.

The new conformance case `diag_e063_callee_with_a_local_string_views_its_parameter` has a callee that holds a fixed string local and returns a view of its parameter. A caller that passes a local string gets E063, and a caller that passes its own parameter gets none. The Go oracle and the self-host checker agree on the case.

These tests passed: `TestSelfHostViewStoreX86_64`, `TestSelfHostViewStoreWasm`, `TestSelfHostTypedViewEscape` and the four checker code, code sequence and differential tests. The E063 and view escape cases of `TestFernFixtures` and `TestFernFixturesSelfHostCheck` passed also.

# 2026-12-26 — the calls of a dyn method share their tests

`semdyn.fern`, `semsource.dyn_dispatchers`.
Issue #21264.

## The shape

A method call on a `dyn` value has one test for each type that the value can
hold. Each emitter wrote the tests at each call site. A program with N types
and N call sites had N * N tests.

## The change

A call with more than eight arms goes to a dispatcher when a second site makes
the same call. The dispatcher is a semantic function that takes the operands
and makes the `dyn` call. The passes after it plan, certify and lower it as
they do each other function, so no emitter has a change.

`semsource` adds the dispatchers after the last splice, so no splice puts one
back into its callers. A call whose result holds a view stays inline, because
the source of the view is in the anchors of the caller.

## Measurement

x86-64, `FERN_RC_CERTIFY_MEMO=0`, binaries with the leak census. The program
has N types, and N functions that each call one method.

| types | time before | time after | bytes before | bytes after |
| --: | --: | --: | --: | --: |
| 50 | 0.10 s | 0.05 s | 88,912 | 30,384 |
| 200 | 1.4 s | 0.84 s | 1,042,720 | 88,576 |
| 400 | 16.9 s | 8.0 s | 3,994,848 | 166,480 |

The search for the types of a trait set takes most of the time that remains.
#21282 makes it read the impls one time. With the two changes together, 400
types compile in 0.56 s.

`TestSelfHostDynDispatcherKeepsEachResult` and
`TestSelfHostDynCallTestsGrowLinearly` hold the behavior.

## The next lead

The tests of a dispatcher are a chain. A table on the shape tag, as
`ssarc.variant_table` makes for an enum, can replace them.

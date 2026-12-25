# 2026-12-25 — the contracts of a function have an index by name

`ssasem.Calls`, `Func.calls`, `semsource.with_call`. Part of issue #21183.

## The shape

`Func.calls` holds the contract of each function that a body calls. It was a
list, and `ssasem.find_contract_in` compared a name with each name of the
list. 38 places called it. Some of them run one time for each call of a body:
`ssasem.callee_modes`, `ssaunits.call_supplied`, the instruction checks of
`ssasem.analyze` and `semsink.sink_past_lent`.

The builder of `semsource` made the same search each time that it added a
contract. `ssasem.contracts_error` made it for each contract, to find a
contract that the list has two times.

A body that calls N different functions thus made N * N / 2 comparisons in
each of these places.

## The change

`Func.calls` is a `ssasem.Calls`: the list and a `util.NameIndex` of its
names. The methods `find` and `has` use the index. `added`, `replaced` and
`with_contract` keep the index correct. `calls_of` makes the index for a
list that a pass built.

The builder state of `semsource` and the `Small` record of `seminline` hold
the same type. `ssabounds.has_contract` is gone.

`contracts_error` also compares the names of the index with the names of the
list, so a pass cannot give the index of a different list.

`find_contract_in` stays for three lists that are not the contracts of a
body.

## Measurement

x86-64, the compiler built by itself. The subject is the program of
2026-12-25-b, by its number of callees:

| callees | before | this change |
| --: | --: | --: |
| 2,000 | 0.25 s | 0.24 s |
| 8,000 | 1.60 s | 1.14 s |
| 32,000 | 29.4 s | 14.5 s |

With 4,000 callees, under Callgrind 3.22:

| compiler | Ir |
| --- | --: |
| before | 6,292,825,563 |
| this change | 4,779,123,279 (−24.1%) |

The compiler with this change and the compiler before it give the same
bytes for the compiler itself.

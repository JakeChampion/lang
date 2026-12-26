# 2026-12-25 — the drops of a function type share their tests

`ssarc.drop_children`, `ssarc.shares_tests`, `ssarc.tests_helper`,
`ssasem.type_key`. Issue #21248.

## The shape

The drop of a function value must find the closure environment of the value.
It made one test for each environment of the function type that has a child to
drop. The tests were inline at each drop site. A function with N closures of
one type and N drop sites thus had N * N tests. With 200 closures, the
certifier refused the function: `liveness: live matrix overflow`.

The drop of a `dyn` value had the same shape, with one test for each type that
the value can hold.

## The change

With more than four tests, one drop helper for the type makes them
(`__sem_drop_<T>`). Each drop site keeps its uniqueness test and calls the
helper for a unique value. With four or fewer, the code does not change.

## The trap

The first version leaked. `type_key` gave `(Box) => i32` and
`(own Box) => i32` the same key, but `semtypes.equal` finds them different.
The two types got one helper, with the environments of only one of them. The
key now has a mark for each `own` parameter and for an `own` result.

## Measurement

x86-64, `FERN_RC_CERTIFY_MEMO=0`. Each closure captures an array.

| closures | before | this change | bytes before | bytes with this change |
| --: | --: | --: | --: | --: |
| 50 | 0.12 s | 0.07 s | 106,480 | 35,440 |
| 200 | refused | 0.33 s | | 108,592 |
| 400 | refused after 7.1 s | 1.9 s | | 206,384 |

The programs of the byte columns have the leak census. For the `dyn` form, the
program has N functions that each drop an array of a `dyn` type with N types:

| types | bytes before | bytes with this change |
| --: | --: | --: |
| 50 | 92,960 | 49,040 |
| 200 | 876,480 | 163,120 |

`TestSelfHostSharedDropTestsLeakNothing` and
`TestSelfHostSharedDropTestsGrowLinearly` hold the behavior.

## The next lead

`ssarc.env_records` takes most of the time that remains with 400 closures.
#21255 makes it read the rows one time. With the two changes together, 400
closures compile in 0.35 s and 1,600 closures in 3.3 s.

A method call on a `dyn` value has one inline test for each type that the
value can hold, at each call site. That code also grows with the square.

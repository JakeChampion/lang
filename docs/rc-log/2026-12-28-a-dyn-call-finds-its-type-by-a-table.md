# 2026-12-28 — a dyn call finds its type by a table

`ssarc.dyn_site`.
Issue #21554.

## The shape

A method call on a `dyn` value tested the shape tag against each type in turn.
The time of a call increased with the count of the types.

## The change

A call with more than four struct arms finds the arm by the shape tag. The
lowering makes one of two forms:

- **A table**, when the span of the tags is less than two times the count of
  the arms. A shape in the span that has no arm goes to the default.
- **A binary search**, when the span is larger.

The arms of enums and primitives stay in the chain of the `dyn_dispatch` op.
That chain comes after the table or the search. It also traps on a shape that
no arm has. The two forms use ops that each backend has for enums, so no
emitter has a change.

## Measurement

x86-64, user time. The first three rows make 100,000,000 calls in a fixed order
of the types. The last row makes 50,000,000 calls in a random order.

| types | order | chain | search | table |
| --: | --- | --: | --: | --: |
| 4 | fixed | 0.29 s | not used | not used |
| 16 | fixed | 0.52 s | 0.25 s | 0.25 s |
| 64 | fixed | 1.39 s | 0.37 s | 0.25 s |
| 64 | random | 1.12 s | 1.18 s | 0.68 s |

The search is not faster than the chain in a random order, because the
processor cannot predict its branches. Thus the table is the first choice.

A program with 800 types and 800 call sites compiles in the same time, and its
binary is 187,360 bytes. It was 189,936 bytes.

`TestSelfHostDynSearchKeepsEachReceiver` and `TestSelfHostDynCallHasOneTable`
hold the behavior.

## The next lead

The arms of an enum stay in the chain, with one test for each variant.

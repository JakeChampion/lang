# A list that drops in a loop has no depth count

2026-12-01. Each target. The change is in `ssarc.fields_reach` and the new
`ssarc.in_chain_loop`. Refs #18180.

## The shape

```fern
enum Positions { NoPositions, Position(i32, Positions) }

enum Solutions { NoSolutions, Solution(Positions, Solutions) }
```

`bench/perceus_nqueens.fern` holds these two lists.

## The cause

`ssarc.recursive` was true for each type that a value of it can hold. The
drop helper of `Positions` takes its next node in the loop of the chain drop.
Its release thus uses one frame for a list of each length. But `Positions`
was recursive.

The helper of `Solutions` for a box that is too deep thus put each
`Positions` child on the list of late boxes. `Solutions` then got a
depth count, a `$late` helper, `__sem_late_run` and `__sem_late_push`. No
release of this program can use more than two frames.

A type whose helper has no depth count also got `__sem_late_push` and a
release closure, and nothing called them.

## The change

A field that the loop of the chain drop takes is not an edge of
`ssarc.fields_reach`: the next node, and each child that waits on the stack
of the loop. A type is then recursive only when its release can call a
release of the same type. An array that links the next nodes is still an edge. Each element but the
last drops through a call.

## The measurement

The instructions of the emitted assembly on x86-64 (`scripts/perf-bench`):

| Program | Before | After |
| --- | ---: | ---: |
| `perceus_nqueens` | 1930 | 1731 |
| `perceus_rbtree_ck` | 3282 | 3083 |
| `perceus_cfold` | 2316 | 2273 |
| `perceus_deriv` | 3062 | 3019 |
| `perceus_rbtree` | 2686 | 2643 |

A program that holds a tree, a closure or a `dyn` value keeps its count:
`http_hello`, `gather_many`, `pmap_insert`, `pvec_with`, `ordmap_insert` and
`utf8_ingest_unchecked` emit the same text as before this change.

## Tests

`TestSelfHostAListOfListsHasNoDepthCount` reads the assembly of a list of
lists. `TestSelfHostDeepDataReleasesOnABoundedStack` has two more shapes at a
depth of 200,000: a list of lists, and a list whose element holds the list.

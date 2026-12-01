# The release of deep data uses a bounded stack

2026-12-01. Each target. The change is in `ssarc.one_helper`,
`ssarc.late_helper` and the new op `ir.op_drop_state`. Refs #18144.

## The shape

```fern
enum Tree {
  Leaf(i32),
  Node(Tree[]),
  Obj(Map[string, Tree]),
}
```

A loop builds a `Tree` of depth 200,000. The deep child is the first element
of the array of a `Node`, or the value of the map of an `Obj`. No function of
the program recurses.

## The cause

`__sem_drop_Tree` called `__sem_release_Tree` for each child that is not the
last child of its node, and that helper called `__sem_drop_Tree` again. A
child in a map used three frames for each level. The native targets run on a
stack of 1 GiB. On wasm32 the engine owns the stack, and Wasmtime 51 stopped
the program with `call stack exhausted` near a depth of 5,000.

## The change

The drop helper of a recursive type counts its depth in `__fern_drop_state`.
At a depth of 256 it gives the box to `__sem_drop_<T>$late`. That helper puts
each child of a recursive type on a list, and it releases each other child.
The helper that goes back to depth zero releases the boxes of the list.
`docs/RC-DESIGN.md` section 2 has the design.

The first design put the count at each release of a child in a helper. It
was correct, but each child paid for the count, a leaf included. The count in
the drop helper runs one time for each box that has children.

## The measurement

The program of the issue with a depth of 200,000 for each shape, and five
more shapes (`TestSelfHostDeepDataReleasesOnABoundedStack`):

| Target | Before | After |
| --- | --- | --- |
| wasm32-wasi, Wasmtime 51 | `call stack exhausted` | passes, the census is balanced |
| x86-64-linux | passes | passes, the census is balanced |

A program that builds and frees a tree of 349,525 boxes 60 times, four
children for each node, on x86-64 under callgrind:

| Compiler | Instructions |
| --- | ---: |
| Before | 2,216,624,189 |
| Count at each release of a child | 2,396,213,069 |
| Count in the drop helper | 2,219,247,149 |

## What stays

A `@secret` record goes through the wipe helpers, which have no count. A
closure that holds a closure, and a `dyn` value that holds a `dyn` value, drop
through no named type that the list can release. #18157 has the two shapes.

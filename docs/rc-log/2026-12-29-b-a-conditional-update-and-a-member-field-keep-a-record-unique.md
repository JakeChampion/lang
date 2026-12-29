# 2026-12-29 — a conditional update and a member field keep a record unique

`semsink.kept_beside`, `ssaunits.retainable_read`. Issue #21651.

Two shapes made a second holder of a record. Each update then copied a list
of the record. The compiler has both shapes in its own sources.

## A conditional update

```fern
let grown = merge(facts.rows[at], loans);
if (grown.len() > facts.rows[at].len()) {
  facts = Facts { ...facts, rows: facts.rows.with(at, grown) };
}
```

`merge` returns its argument, so it takes a count of the element. The sink
pass kept the first read of `rows` for the update. It does so to let the plan
take the element out of its slot (`child_grown_in`). But `facts` is live on
the path that does not update. The plan cannot take the element there. It
held the list, and `with` copied the list.

`kept_beside` finds a path that leaves between the read and the update and
that still reads the record. The update then reads `rows` again, and the plan
takes the list out of the record.

A record of four fields or fewer does not show the problem.

## A field of a union of structs

```fern
if let ast.StmtVar(v) = body.stmts[at] {
  return lift(body, v.name);
}
```

`lift` takes `body`, and it borrows `v.name`. The caller must hold the name
past the call. `retainable_read` refused each payload of a union of structs,
because it read the payload as the box of the union. That is true of the
member (`variant_as`). A field of the member (`variant_get`) has its own count.

The plan held `body` and not the name. A hold of the member counts the box of
the union, which is correct also.

## Measurement

x86-64, instructions of a loop of 2000 updates on a list of 2000 rows.

| shape | before | after |
| :-- | --: | --: |
| conditional update | 116.7 M | 0.19 M |
| field of a union of structs | 119.5 M | 1.03 M |

The compiler compiles `checker.fern` in the same number of instructions
(13.49 G before, 13.50 G after).

## Witnessed

`TestSelfHostHeldPayloadBesideMovedRoot` runs both shapes on x86-64, arm64 and
WASI. Each allocates 0 boxes in 1000 updates and is balanced under
`-sanitize`. The compiler verifies all of its functions with
`FERN_IR_VERIFY=1` and reproduces itself.

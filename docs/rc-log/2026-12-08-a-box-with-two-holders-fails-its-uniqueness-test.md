# A box with two holders fails its uniqueness test

2026-12-08. Each target. The change is in `rccertify`. Refs #19880.

## The shape

The nightly differential found seed 219627
(`DIFF_ORACLE_SEED_BASE=219136`), which the compiler refused on x86-64 and
on arm64 with `FERN_SEM_INLINE=` (the splice stage off). The reduced
program:

```
let a: S0 = S0 { f0: first, f1: true, f2: None, f3: cells };
let b: S0 = a;
let d: i32[] = b.f3;
a = id[S0](a);
for x in d {
}
return a.f3[0i32] + b.f3[0i32] + (if (a.f1) { 1i32 } else { 0i32 });
```

```
FERN_RC_CERTIFY: main emits unbalanced reference counting (#11908):
    main: spent without a unit of v67 (borrow ld_at) in b19: released by __fern_rc_dec
```

The emitted counts are correct. `a` and `b` are two names of one box, and
the frame holds two units of it. Each name reads `f3` at its last use under
a token of its own:

```
v64 = call __fern_rc_is_unique v53
v66 = phi v53 0
v67 = ld_at 24 rc v53
if (v66 == 0) { __fern_rc_inc v67 }
... __fern_rc_dec v67
if (v66 != 0) { free the shell of v53 } else { __sem_release_S0 v53 }
```

The second name does the same with `v43`, and `v53` is a copy of `v43`. No
uniqueness test of the box can pass while the frame holds two units. Thus
each token is null, and each read is retained and released.

The certifier gives `v53` and `v43` one root. It walked the path where the
first token is the box. On that path the first read takes the field with no
retain. The second read then takes the same field again. The second read is
between the first read and each release of the shell. Thus the certifier
classed the first read as a borrow, and it reported the release of that
borrow.

## The change

Two edges carry no path, as an edge that a twin cannot take carries none
(`2026-11-25-d`):

- The edge where `__fern_rc_is_unique` is true, when the frame holds two
  units or more of the box (`shared_dead_on_edge`).
- The edge where a test finds that a token is its box, when the token is
  zero on each edge that carries a path into its block
  (`token_dead_on_edge`).

Each round decides again, so an edge carries a path again when the count or
an input edge changes.

The certifier does not make the opposite conclusion for a token. A token
that is its box on each edge can be null where the box is null.

## The guards

- `two-names-take-a-field-of-one-box` of `TestSelfHostRcCertifyCases` holds
  the graph. The certifier of main gives one finding for it.
- `two-names-take-a-field-of-one-box-unretained` holds one unit of the box.
  `two-names-take-a-field-of-one-box-read-unretained` does not retain the
  first read. The two stay findings with the change.
- `TestSelfHostCertifiesAFieldTakeFromEachNameOfASharedBox` compiles the
  program with `FERN_SEM_INLINE=` on x86-64, arm64 and wasm, and reads the
  leak census.

## Measured

The census of `scripts/certify-census`, with the certifier of main and with
the change:

| row | before | after |
| --- | ---: | ---: |
| `x86_64/fern_main.unproved` | 474 | 456 |
| `wasm32/checker.unproved` | 81 | 77 |
| `x86_64/checker.refuted` | 5395 | 5397 |
| `x86_64/checker.weakened` | 243 | 241 |
| `x86_64/checker.missed` | 243 | 243 |

The base is main at `7cfa310b`. Two mutants of `checker.fern` that the
certifier left weaker are now refuted. No function has a finding. The four
rows are re-banked in `.github/certify-baseline.txt`.

| | before | after |
| --- | --- | --- |
| compile of seed 219627 with its pass configuration | exit 5 | exit 0 |
| compile of the guard program | exit 5 | exit 0 |
| leak census of the guard program | not reached | `allocs=2 frees=2 live_bytes=0` |

## The trap

The record must not be a constant. With `f0: 5i64` the record is a static
literal, the certifier does not track it, and the fault does not show. With
the splice stage on, the record does not get a box, and the fault does not
show either.

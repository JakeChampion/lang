# An update on one arm keeps the list unique

2027-01-01. `semsink.child_grown_on_arm`. Issue #21729.

## The shape

```fern
let c = mark(w, v, depth);
let swap = c.e.a;
if to == i {
  to = -1;
} else {
  swap = swap.with(i, to);
}
Walk { ...c, e: E { ...c.e, a: swap, n: to } }
```

`mark` calls itself, so its result is a box. `c.e` is read two times: before
the branch for `swap`, and after it for the update. The second read kept the
inner record alive during `with`, so `with` copied the list.

The sink pass already made two such reads into one when a part of the record
was spent in each path to the second read. Here only one arm spends the part.
The pass now also does this when a block on a path between the two reads
updates a list of the record in place.

## What did not work

Three wider rules also repaired the shape, but they made other programs
allocate more:

- Each use of a part counted, scalar parts included. The tests of
  `examples/android/ble` allocated up to 834 more boxes.
- Each use of a part with a count counted. The same tests still did, because
  `variant_as` is a use and takes nothing.
- An element of an array counted as a field does. An HTTP/3 server allocated
  49.6 times for each request, and not 46.7. The plan takes an element only in
  the block that stores it back, and it needs the second read there.

## Measurement

x86-64, instructions.

| program | before | after |
| :-- | --: | --: |
| 20,000 updates on a list of 20,000 numbers | 183.2 M | 3.4 M |
| the compiler, on a `match` of 6,000 arms on a new value each time | 11.84 G | 10.70 G |
| the compiler, on `jxl_decode_test.fern` | 13.271 G | 13.268 G |

The compiler itself had this shape in `seminline.resolve`.

## What stays

- A program that reads `c.e.a` again in each arm still copies the list.
- So does one that reads the record out of an array: `rows[k].a`.

## Witnessed

The case `arm-update` of `TestSelfHostHeldPayloadBesideMovedRoot` runs on
x86-64, arm64 and WASI. 1000 updates allocate 0 boxes. They allocated 512
before.

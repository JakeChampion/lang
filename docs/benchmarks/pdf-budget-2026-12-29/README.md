# The time of a hostile PDF page, 2026-12-29

The budget of a page in `std/pdf/render` now limits the time of the page.
On this x86-64 host, the slowest of 24 hostile pages takes 11.3 seconds at the default budget.
Before the change, 6 of the pages took more than 120 seconds, and the slowest of the others took 72.8 seconds.
#21687 has the defect.

## Case

`scripts/bench-pdf-budget` makes 24 files with one page each.
Each page repeats one operation more times than the default budget of 256 MiB permits.
Thus the time of a page is the time of the full budget for that kind of work.
The comment at the start of the script tells the content of each page.

`bench/pdf/render.fern` paints each page one time, on one thread.
A picture has 1224 by 1584 pixels: 2 pixels for each unit of a US Letter page.
The time is that of the process, which opens the file and paints the page.

| Page | Bytes | Seconds before | Seconds after |
|---|---:|---:|---:|
| `fills` | 12,770 | 9.0 | 8.9 |
| `opaque` | 12,731 | 8.6 | 9.8 |
| `zigzag` | 238,525 | more than 120 | 4.2 |
| `thin` | 629,402 | more than 120 | 0.4 |
| `curves` | 529,484 | more than 120 | 1.8 |
| `clip` | 240,649 | more than 120 | 3.3 |
| `stroke` | 238,546 | more than 120 | 3.4 |
| `wide` | 3,346 | 9.6 | 8.7 |
| `dashes` | 1,250 | 1.7 | 1.4 |
| `forms` | 3,039 | 18.5 | 11.3 |
| `tiles` | 1,862 | 7.0 | 4.3 |
| `turned` | 1,869 | 18.8 | 8.1 |
| `smooth` | 1,866 | 13.7 | 10.1 |
| `axial` | 705 | 72.8 | 7.9 |
| `radial` | 715 | more than 120 | 10.7 |
| `boxed` | 747 | 18.6 | 5.2 |
| `pattern` | 1,822 | 60.5 | 8.8 |
| `program` | 1,316 | 46.0 | 5.2 |
| `image` | 2,680 | 42.3 | 4.9 |
| `tilted` | 3,715 | 56.3 | 5.4 |
| `inline` | 5,720 | 49.9 | 7.2 |
| `stencil` | 2,672 | 33.8 | 5.8 |
| `states` | 78,110 | 14.4 | 4.7 |
| `matrices` | 175,063 | 5.5 | 3.7 |

The host has other work, and the time of a page changes by about 30% between runs.
The two columns are from runs that follow each other.
In an earlier run of the changed library, the slowest page took 9.4 seconds.

## What changed

A fill and a clip used nothing of the budget for the lines of their paths.
`zigzag`, `thin`, `curves`, `clip` and `stroke` show this defect.
`std/vector` now gives the work of a mask, and the renderer takes it from the budget before it makes the mask.

The paint of an image, of a shading and of a turned tile does more work for each pixel than a flat fill does.
Each used the same part of the budget as the fill.
Each now uses a count of the cost of its mask: 8 for an image, 8 or 16 for a shading, and 2 or 4 for a tile.
A clip uses 2.

An operator used only its bytes, and `states` shows this defect.
Each operator now uses 16.

## The unit of the budget

The unit stays the cost of a flat fill: 1 for each 16 pixels of the rectangle of a mask.
One unit takes between 24 and 35 nanoseconds on this host, so the full budget takes between 6 and 10 seconds.
A larger charge for each operation gives a shorter time, but it also stops a legitimate page earlier.
An image uses 1 for each sample, and a colour scan at 600 dots for each inch has about 105 million samples.

Five real files give the same pictures before and after the change, in the same time.
Their pages use between 0.17 million and 8.8 million units, which is at most 3.3% of the budget.
The speed work of #21515 and #21551 makes each unit faster, and thus it also lowers the limit on the time.

## Meshes

The module now paints the shadings that are a mesh, and the script has four more pages.
`lattice` is a mesh of 262,088 triangles across the page.
`specks` has 262,144 triangles of 2 pixels each.
`slivers` has triangles that are 1 pixel wide and as high as the page.
`folds` has patches with points at three corners of the page in turn.

| Page | Bytes | Seconds |
|---|---:|---:|
| `lattice` | 539,487 | 1.3 |
| `specks` | 1,763,584 | 1.7 |
| `slivers` | 1,510,883 | 1.3 |
| `folds` | 10,721 | 0.6 |

In the same run, `axial` took 7.4 seconds and `radial` took 9.7 seconds.
A triangle uses 8 of the budget.
Each row of the box of a triangle uses 4, and each pixel of the box uses 1.
Thus one unit of the work of a mesh takes less time than one unit of a flat fill.
`slivers` and `folds` paint nothing, because their first paint needs more than the budget.
`meshes.json` holds the complete output of that run.

## Reproduction

```sh
FERN=bin/fern scripts/bench-pdf-budget
```

`report.json` holds the complete output of the two runs.
`main` is the library of main at c2648d4b, and `change` is the changed library.

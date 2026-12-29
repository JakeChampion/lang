# Fax measurements, 2026-12-29

For a page of text, `std/fax` decodes 1.35 to 1.5 times faster than libtiff 4.7.2 on this x86-64 host.
For a halftone page, the decode is between 5% slower and 6% faster.
The encoder of Group 4 is 2.8 times faster for the text and 3.4 times faster for the halftone page.
This result does not show the best speed in the world for the decode of each page.

## Case

Each page has 2480 by 3508 pixels, which is an A4 page at 300 dots for each inch.
`text` has lines of text in a font of 42 pixels.
`halftone` has a pattern of dots of 4 by 4 pixels in each part of the page, as a scan of a photograph has.

libtiff encodes each page in three schemes.
`g4` is the scheme of Group 4.
`g3` is the one-dimensional scheme of Group 3, and `g3_2d` is its two-dimensional scheme.

Each program decodes the data of one strip in memory to rows of bits, on one thread.
The table gives the least time of 30 decodes.
The time of libtiff is that of `TIFFReadEncodedStrip`, without the open of the file.

| Page | Scheme | Bytes | `std/fax` | libtiff 4.7.2 | Ratio |
|---|---|---:|---:|---:|---:|
| `text` | `g4` | 72,583 | 2.80 ms | 4.25 ms | 1.52 |
| `text` | `g3` | 158,344 | 2.45 ms | 3.30 ms | 1.35 |
| `text` | `g3_2d` | 118,146 | 2.54 ms | 3.71 ms | 1.46 |
| `halftone` | `g4` | 2,871,086 | 33.6 ms | 35.5 ms | 1.06 |
| `halftone` | `g3` | 2,355,712 | 24.3 ms | 22.9 ms | 0.95 |
| `halftone` | `g3_2d` | 2,624,731 | 28.8 ms | 27.4 ms | 0.95 |

The ratio is the time of libtiff divided by the time of `std/fax`.
The two programs give the same count of black pixels for each row of the table.

## The encoder

Each program encodes the rows of a page in the scheme of Group 4.
The table gives the least time of 30 encodes.
The time of libtiff is that of `TIFFWriteEncodedStrip`, which also writes the strip to a file in memory.
The two programs give the same count of bytes.

| Page | Bytes | `std/fax` | libtiff 4.7.2 | Ratio |
|---|---:|---:|---:|---:|
| `text` | 72,583 | 3.56 ms | 9.97 ms | 2.8 |
| `halftone` | 2,871,086 | 36.8 ms | 124.9 ms | 3.4 |

## The halftone page

The halftone page has 4.35 million runs, and its data are larger than its pixels.
A fax scheme is not the correct scheme for such a page, but a scanner can write one.
For the `g3` data, `std/fax` executes 79 instructions for each run.
The row loop has 57 of them, and the paint of the row has 15.

The compiler puts the complete decoder into the function that calls `fax.decode`.
In that function, four counters of the row loop are in stack slots: the count of the changes, the pixel, the last change and the next byte.
Each run reads and writes them in memory.
A row loop in a function of its own was not faster.
#16418 has this limit of the register allocator.

## Reproduction

```sh
FERN=bin/fern scripts/bench-fax
```

`report.json` holds the complete output.
The compiler is that of main at 26856df1.

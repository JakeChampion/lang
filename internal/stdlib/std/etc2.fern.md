# ETC2 pictures

This module compresses a picture to the blocks of ETC2, and gives the pixels of such blocks.

## Model

ETC2 is a form of a picture that a GPU draws from its memory. Each GPU with OpenGL ES 3 has it, so each Android phone that runs an app of `std/android` with OpenGL ES 3 has it. A picture takes half a byte for each pixel, which is an eighth of its size with four bytes for each pixel. Thus more pictures have room in the memory of the GPU, and the app sends a picture to the GPU in less time. `compressed` of `std/android/gl` makes a texture of the blocks.

A block has 64 bits for 4 by 4 pixels. It has one of five modes:

- **Individual and differential.** The block has two halves, and each half has a base colour and a table. Each pixel adds one of four numbers of the table to the three channels of the base. The base colours have 4 bits for each channel, or 5 bits when the two are near each other.
- **T and H.** The block has four colours, which come from two base colours and a distance.
- **Plane.** The block has the colours of three corners, and the colour changes evenly between them.

The form is that of OpenGL: `GL_COMPRESSED_RGB8_ETC2`. It has no alpha.

## Contracts

`encode` takes a width and a height from 1 to 16,384, and four bytes for each pixel. It does not look at the alpha. Other dimensions give `InvalidDimensions`, and pixels of a different length give `InvalidLength`. A picture whose sides are not multiples of 4 has blocks that go past its edge.

The encoder chooses between the modes individual, differential and plane, and does not write the modes T and H. It takes the same time for each block, about 0.9 microseconds on one thread of a cloud server with an x86-64 processor. That is 14 ms for a picture of 512 by 512 pixels. An aerial photo has a peak signal-to-noise ratio of 33 to 36 dB.

`decode` reads each mode and gives an alpha of 255. Each group of 8 bytes is a block, so the only errors are those of the dimensions and of the length.

## Executable example

```fern test name=std-etc2-example
import "std/etc2";

function main(): i32 {
  // Four by four pixels of one grey.
  let px: u8[] = [];
  for _ in 0..16 {
    px = px.append(119u8).append(119u8).append(119u8).append(255u8);
  }
  let Ok(blocks) = etc2.encode(4, 4, px) else { return 1; };
  let Ok(back) = etc2.decode(4, 4, blocks) else { return 2; };
  let far = (back[0] as i32 - 119).abs();
  return if blocks.len() == 8 && back.len() == 64 && far < 4 { 0 } else { 3 };
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<errors>>

<<blocks>>

<<encoding>>

<<decoding>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module makes and reads the blocks of ETC2, the form of a picture that a GPU
// draws from its memory.
import "core/cmp";
import "core/error";
import "std/i32";
```

### `errors`

```fern
<<errors>>=
@derive(cmp.Eq)
pub enum EtcError { InvalidDimensions, InvalidLength }

pub function (e: EtcError) message(): string {
  match e {
    InvalidDimensions => "the width and the height must be from 1 to 16384",
    InvalidLength => "the data does not have the length for the width and the height",
  }
}

const MAX_SIDE: i32 = 16384;

// The count of bytes of the blocks for a picture, 8 bytes for each 4 by 4 pixels.
pub function size(width: i32, height: i32): i32 {
  (width + 3) / 4 * ((height + 3) / 4) * 8
}
```

### `blocks`

The pixels of a block go column by column. The tables and the halves are the same for the encoder and for the decoder.

```fern
<<blocks>>=
// What a table adds to the three channels: the small and the large number.
const SMALL: i32[] = [2, 5, 9, 13, 18, 24, 33, 47];

const LARGE: i32[] = [8, 17, 29, 42, 60, 80, 106, 183];

// The weights of red, green and blue in the brightness. Their sum is 256.
const RED: i32 = 77;

const GREEN: i32 = 151;

const BLUE: i32 = 28;

function byte(v: i32): i32 {
  if v < 0 { 0 } else if v > 255 { 255 } else { v }
}

// Whether the pixel `i` of a block is in its second half. The halves are left and
// right, or top and bottom for `flip`.
function second(i: i32, flip: bool): bool {
  if flip { (i & 2) != 0 } else { i >= 8 }
}

function from_five(v: i32): i32 {
  v << 3 | v >> 2
}

function from_six(v: i32): i32 {
  v << 2 | v >> 4
}

function from_seven(v: i32): i32 {
  v << 1 | v >> 6
}

// The colour of the plane at the pixel x, y.
function on_plane(x: i32, y: i32, o: i32, h: i32, v: i32): i32 {
  byte(x * (h - o) + y * (v - o) + 4 * o + 2 >> 2)
}

// A number of three bits with a sign.
function signed(v: i32): i32 {
  if v >= 4 { v - 8 } else { v }
}
```

### `encoding`

The encoder finds the halves from the sums of the four quarters of a block. The halves with the least spread around their means have the largest squares of their sums, so the encoder does not try the two.

A number of a table moves the three channels by the same amount. The best number for a pixel is thus the one nearest to the difference of its brightness from that of the base. The encoder tries each table with these differences, and then finds the true error of the best one.

The plane is the one with the least squares of the errors. It replaces the two halves when its error is less. This makes the sky and the sea smooth.

```fern
<<encoding>>=
// The pixels of the block at the column `bx` and the row `by`: three numbers for each
// pixel, column by column. A block past the edge repeats the last pixel.
function loaded(own px: i32[], rgba: [u8], width: i32, height: i32, bx: i32, by: i32): i32[] {
  for x in 0..4 {
    let col = (4 * bx + x).min(width - 1);
    for y in 0..4 {
      let at = 4 * ((4 * by + y).min(height - 1) * width + col);
      let to = 3 * (4 * x + y);
      px = px.with(to, rgba[at] as i32).with(to + 1, rgba[at + 1] as i32).with(to + 2, rgba[at + 2] as i32);
    }
  }
  px
}

// The sum of the channel `c` in a quarter of a block. The quarters are top left, bottom
// left, top right and bottom right.
function quarter(px: [i32], q: i32, c: i32): i32 {
  let at = 3 * (8 * (q >> 1) + 2 * (q & 1)) + c;
  px[at] + px[at + 3] + px[at + 12] + px[at + 15]
}

// A block with its error.
struct Coded { bits: i64, error: i32 }

function square(v: i32): i32 {
  v * v
}

// The table for a half of a block with the base colour r, g, b, and the numbers of its
// pixels in the low 32 bits of the block.
function half(px: [i32], flip: bool, other: bool, r: i32, g: i32, b: i32): (i32, i32, i32) {
  let ds = [0, 0, 0, 0, 0, 0, 0, 0];
  let signs = 0;
  let n = 0;
  for i in 0..16 {
    if second(i, flip) == other {
      let d = RED * (px[3 * i] - r) + GREEN * (px[3 * i + 1] - g) + BLUE * (px[3 * i + 2] - b) >> 8;
      if d < 0 {
        signs |= 65536 << i;
        d = -d;
      }
      ds = ds.with(n, d);
      n += 1;
    }
  }
  let table = 0;
  let least = 2147483647;
  for t in 0..8 {
    let (small, large) = (SMALL[t], LARGE[t]);
    let middle = (small + large) / 2;
    let sum = 0;
    for k in 0..8 {
      let d = ds[k];
      sum += square(d - (if d > middle { large } else { small }));
    }
    if sum < least {
      least = sum;
      table = t;
    }
  }
  let middle = (SMALL[table] + LARGE[table]) / 2;
  let error = 0;
  n = 0;
  for i in 0..16 {
    if second(i, flip) == other {
      let add = if ds[n] > middle { LARGE[table] } else { SMALL[table] };
      if ds[n] > middle {
        signs |= 1 << i;
      }
      if (signs >> 16 + i & 1) == 1 {
        add = -add;
      }
      error += RED * square(px[3 * i] - byte(r + add)) + GREEN * square(px[3 * i + 1] - byte(g + add)) + BLUE * square(px[3 * i + 2] - byte(b + add));
      n += 1;
    }
  }
  (table, signs, error)
}

// The block with two base colours, each with a table.
function two_colours(px: [i32]): Coded {
  // The halves with the least spread around their means have the largest squares of
  // their sums.
  let (tall, wide) = (0i64, 0i64);
  for c in 0..3 {
    let (a, b, d, e) = (quarter(px, 0, c), quarter(px, 1, c), quarter(px, 2, c), quarter(px, 3, c));
    tall += (square(a + b) + square(d + e)) as i64;
    wide += (square(a + d) + square(b + e)) as i64;
  }
  let flip = wide > tall;
  let hi = if flip { 1 } else { 0 };
  let first = [0, 0, 0];
  let next = [0, 0, 0];
  let near = true;
  for c in 0..3 {
    let a = quarter(px, 0, c) + quarter(px, if flip { 2 } else { 1 }, c);
    let b = quarter(px, if flip { 1 } else { 2 }, c) + quarter(px, 3, c);
    first = first.with(c, a);
    next = next.with(c, b);
    let d = five(b) - five(a);
    near = near && d >= -4 && d <= 3;
  }
  let bases = [0, 0, 0, 0, 0, 0];
  for c in 0..3 {
    let shift = 8 * (2 - c);
    let (a, b) = if near { (five(first[c]), five(next[c])) } else { (four(first[c]), four(next[c])) };
    if near {
      hi |= a << shift + 11 | (b - a & 7) << shift + 8;
      bases = bases.with(c, from_five(a)).with(3 + c, from_five(b));
    } else {
      hi |= a << shift + 12 | b << shift + 8;
      bases = bases.with(c, 17 * a).with(3 + c, 17 * b);
    }
  }
  if near {
    hi |= 2;
  }
  let (t0, lo0, e0) = half(px, flip, false, bases[0], bases[1], bases[2]);
  let (t1, lo1, e1) = half(px, flip, true, bases[3], bases[4], bases[5]);
  hi |= t0 << 5 | t1 << 2;
  Coded { bits: hi as i64 << 32 | (lo0 | lo1) as i64 & 4294967295i64, error: e0 + e1 }
}

// The mean of a sum of 8 pixels in 5 bits and in 4 bits.
function five(sum: i32): i32 {
  (sum * 31 + 1020) / 2040
}

function four(sum: i32): i32 {
  (sum * 15 + 1020) / 2040
}

// A number with the scale 80 in the steps from 0 to `most`.
function stepped(v: i32, most: i32): i32 {
  let s = (v * most + 10200) / 20400;
  if s < 0 { 0 } else if s > most { most } else { s }
}

// The block with a colour that changes evenly: the colours at its top left corner, and
// four pixels to the right and below.
function plane(px: [i32], most: i32): Option[Coded] {
  let cs = [0, 0, 0, 0, 0, 0, 0, 0, 0];
  for c in 0..3 {
    let (sum, sx, sy) = (0, 0, 0);
    for i in 0..16 {
      let p = px[3 * i + c];
      sum += p;
      sx += (2 * (i >> 2) - 3) * p;
      sy += (2 * (i & 3) - 3) * p;
    }
    let o = 5 * sum - 3 * (sx + sy);
    let steps = if c == 1 { 127 } else { 63 };
    cs = cs.with(c, stepped(o, steps)).with(3 + c, stepped(o + 8 * sx, steps)).with(6 + c, stepped(o + 8 * sy, steps));
  }
  let (ro, go, bo) = (from_six(cs[0]), from_seven(cs[1]), from_six(cs[2]));
  let (rh, gh, bh) = (from_six(cs[3]), from_seven(cs[4]), from_six(cs[5]));
  let (rv, gv, bv) = (from_six(cs[6]), from_seven(cs[7]), from_six(cs[8]));
  let error = 0;
  for i in 0..16 {
    let (x, y) = (i >> 2, i & 3);
    error += RED * square(px[3 * i] - on_plane(x, y, ro, rh, rv)) + GREEN * square(px[3 * i + 1] - on_plane(x, y, go, gh, gv)) + BLUE * square(px[3 * i + 2] - on_plane(x, y, bo, bh, bv));
    if error >= most {
      return None;
    }
  }
  Some(Coded { bits: plane_bits(cs), error: error })
}

// The bits that are free make red and green good differences, and make blue leave its
// range. This tells a reader that the block is a plane.
function plane_bits(cs: [i32]): i64 {
  let (ro, go, bo) = (cs[0], cs[1], cs[2]);
  let red = ro << 1 | go >> 6;
  let green = (go & 63) << 1 | bo >> 5;
  if (red >> 3) + signed(red & 7) < 0 {
    red |= 128;
  }
  if (green >> 3) + signed(green & 7) < 0 {
    green |= 128;
  }
  let (b2, b3) = (bo >> 3 & 3, bo & 7);
  let blue = if b2 + (b3 >> 1) >= 4 { 7 << 5 } else { 1 << 2 };
  blue = blue | b2 << 3 | b3 >> 1;
  let low = (b3 & 1) << 7 | cs[3] >> 1 << 2 | 2 | cs[3] & 1;
  let hi = red << 24 | green << 16 | blue << 8 | low;
  let lo = cs[4] << 25 | cs[5] << 19 | cs[6] << 13 | cs[7] << 6 | cs[8];
  hi as i64 << 32 | lo as i64 & 4294967295i64
}

// The blocks of a picture with the bytes red, green, blue and alpha for each pixel. The
// blocks have no alpha.
pub function encode(width: i32, height: i32, rgba: [u8]): Result[u8[], EtcError] {
  if width < 1 || height < 1 || width > MAX_SIDE || height > MAX_SIDE {
    return Err(InvalidDimensions);
  }
  if rgba.len() as i64 != width as i64 * (height as i64) * 4i64 {
    return Err(InvalidLength);
  }
  let out = __alloc_u8(size(width, height));
  let px = __alloc_i32(48);
  let at = 0;
  for by in 0..(height + 3) / 4 {
    for bx in 0..(width + 3) / 4 {
      px = loaded(px, rgba, width, height, bx, by);
      let best = two_colours(px);
      if best.error > 0 {
        if let Some(p) = plane(px, best.error) {
          best = p;
        }
      }
      for k in 0..8 {
        out = out.with(at + k, (best.bits >> 56 - 8 * k) as u8);
      }
      at += 8;
    }
  }
  Ok(out)
}
```

### `decoding`

A block whose red base leaves the range of 5 bits has the mode T. Green gives the mode H, and blue gives the mode plane.

```fern
<<decoding>>=
// The two halves of the 64 bits of a block, the first byte in the highest bits.
function word(blocks: [u8], at: i32): i32 {
  blocks[at] as i32 << 24 | blocks[at + 1] as i32 << 16 | blocks[at + 2] as i32 << 8 | blocks[at + 3] as i32
}

// `n` bits of `w` from the bit `from`.
function bits(w: i32, from: i32, n: i32): i32 {
  w >> from & (1 << n) - 1
}

// The number of a pixel: 0 and 1 add the small and the large number, and 2 and 3
// subtract them.
function choice(lo: i32, i: i32): i32 {
  bits(lo, 16 + i, 1) << 1 | bits(lo, i, 1)
}

// The sum of a base of 5 bits and its difference.
function moved(hi: i32, at: i32): i32 {
  bits(hi, at + 3, 5) + signed(bits(hi, at, 3))
}

// The distances of the blocks with four colours.
const FAR: i32[] = [3, 6, 11, 16, 23, 32, 41, 64];

// Four colours, which are three numbers each.
function four_colours(hi: i32, sharp: bool): i32[] {
  let out: i32[] = [];
  if sharp {
    // One colour, and a line of three colours.
    let a = [bits(hi, 27, 2) << 2 | bits(hi, 24, 2), bits(hi, 20, 4), bits(hi, 16, 4)];
    let b = [bits(hi, 12, 4), bits(hi, 8, 4), bits(hi, 4, 4)];
    let far = FAR[bits(hi, 2, 2) << 1 | bits(hi, 0, 1)];
    for (base, add) in [(a, 0), (b, far), (b, 0), (b, -far)] {
      for c in base {
        out = out.append(byte(17 * c + add));
      }
    }
    return out;
  }
  let a = [bits(hi, 27, 4), bits(hi, 24, 3) << 1 | bits(hi, 20, 1), bits(hi, 19, 1) << 3 | bits(hi, 15, 3)];
  let b = [bits(hi, 11, 4), bits(hi, 7, 4), bits(hi, 3, 4)];
  let order = a[0] << 8 | a[1] << 4 | a[2];
  let least = if order >= (b[0] << 8 | b[1] << 4 | b[2]) { 1 } else { 0 };
  let far = FAR[bits(hi, 2, 1) << 2 | bits(hi, 0, 1) << 1 | least];
  for (base, add) in [(a, far), (a, -far), (b, far), (b, -far)] {
    for c in base {
      out = out.append(byte(17 * c + add));
    }
  }
  out
}

// The 16 pixels of a block, three numbers for each pixel, column by column.
function pixels_of(own px: i32[], hi: i32, lo: i32): i32[] {
  let even = bits(hi, 1, 1) == 1;
  let (r, g, b) = (moved(hi, 24), moved(hi, 16), moved(hi, 8));
  if even && (r < 0 || r > 31) {
    return painted(px, four_colours(hi, true), lo);
  }
  if even && (g < 0 || g > 31) {
    return painted(px, four_colours(hi, false), lo);
  }
  if even && (b < 0 || b > 31) {
    return flat(px, hi, lo);
  }
  let flip = bits(hi, 0, 1) == 1;
  for i in 0..16 {
    let other = second(i, flip);
    let t = bits(hi, if other { 2 } else { 5 }, 3);
    let n = choice(lo, i);
    let size = if (n & 1) == 1 { LARGE[t] } else { SMALL[t] };
    let add = if n >= 2 { -size } else { size };
    for c in 0..3 {
      let at = 8 * (2 - c) + 8;
      let base = if even { from_five(if other { moved(hi, at) } else { bits(hi, at + 3, 5) }) } else { 17 * bits(hi, if other { at } else { at + 4 }, 4) };
      px = px.with(3 * i + c, byte(base + add));
    }
  }
  px
}

function painted(own px: i32[], colours: [i32], lo: i32): i32[] {
  for i in 0..16 {
    let n = choice(lo, i);
    for c in 0..3 {
      px = px.with(3 * i + c, colours[3 * n + c]);
    }
  }
  px
}

function flat(own px: i32[], hi: i32, lo: i32): i32[] {
  let o = [from_six(bits(hi, 25, 6)), from_seven(bits(hi, 24, 1) << 6 | bits(hi, 17, 6)), from_six(bits(hi, 16, 1) << 5 | bits(hi, 11, 2) << 3 | bits(hi, 7, 3))];
  let h = [from_six(bits(hi, 2, 5) << 1 | bits(hi, 0, 1)), from_seven(bits(lo, 25, 7)), from_six(bits(lo, 19, 6))];
  let v = [from_six(bits(lo, 13, 6)), from_seven(bits(lo, 6, 7)), from_six(bits(lo, 0, 6))];
  for i in 0..16 {
    for c in 0..3 {
      px = px.with(3 * i + c, on_plane(i >> 2, i & 3, o[c], h[c], v[c]));
    }
  }
  px
}

// The pixels of a picture from its blocks: red, green, blue and alpha for each pixel.
// The alpha is 255.
pub function decode(width: i32, height: i32, blocks: [u8]): Result[u8[], EtcError] {
  if width < 1 || height < 1 || width > MAX_SIDE || height > MAX_SIDE {
    return Err(InvalidDimensions);
  }
  if blocks.len() != size(width, height) {
    return Err(InvalidLength);
  }
  let out = __alloc_u8(4 * width * height);
  let px = __alloc_i32(48);
  let wide = (width + 3) / 4;
  for k in 0..blocks.len() / 8 {
    px = pixels_of(px, word(blocks, 8 * k), word(blocks, 8 * k + 4));
    let (left, top) = (4 * (k % wide), 4 * (k / wide));
    for i in 0..16 {
      let (x, y) = (left + (i >> 2), top + (i & 3));
      if x < width && y < height {
        let to = 4 * (y * width + x);
        out = out.with(to, px[3 * i] as u8).with(to + 1, px[3 * i + 1] as u8).with(to + 2, px[3 * i + 2] as u8).with(to + 3, 255u8);
      }
    }
  }
  Ok(out)
}
```

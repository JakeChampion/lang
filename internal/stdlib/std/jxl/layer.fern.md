# The layers of JPEG XL

This module has the planes of samples that a frame gives, and the ways to mix two of them. `std/jxl/patches` and `std/jxl/decode` use it.

## Model

A `Layer` has three planes of colors and then one plane for each extra channel. The samples are 32-bit floats, and 1.0 is the largest value of an integer sample. The planes of colors are X, Y and B, or Cb, Y and Cr, or red, green and blue.

## Contracts

`raw` is true for a frame that is kept from before the change of colors. A patch can come from such a frame only.

An empty plane has the value 0 everywhere.

## Module assembly

```fern
<<*>>=
// The layers of JPEG XL.
import "std/f32";

<<layers>>

<<mixing>>
```

### `layers`

```fern
<<layers>>=
pub struct Layer { w: i32, h: i32, raw: bool, planes: f32[][] }

pub function no_layer(): Layer {
  Layer { w: 0, h: 0, raw: false, planes: [] }
}
```

### `mixing`

```fern
<<mixing>>=
// `kind` is 0 to replace, 1 to add, 2 to blend, 3 to add with alpha and 4 to
// multiply. `alpha` is true for the plane that has the alpha of the mix.
pub struct Way { kind: i32, clamp: bool, alpha: bool, premultiplied: bool }

function limited(v: f32, clamp: bool): f32 {
  if clamp { v.max(0.0f32).min(1.0f32) } else { v }
}

// Mixes `v` with the sample `under` it. `a` and `under_a` are their alpha.
pub function mix(way: Way, under: f32, v: f32, a: f32, under_a: f32): f32 {
  match way.kind {
    0 => v,
    1 => under + v,
    3 => if way.alpha { under } else { under + v * a.max(0.0f32).min(1.0f32) },
    4 => under * limited(v, way.clamp),
    _ => blended(way, under, v, limited(a, way.clamp), under_a),
  }
}

function blended(way: Way, under: f32, v: f32, a: f32, under_a: f32): f32 {
  let all = 1.0f32 - (1.0f32 - a) * (1.0f32 - under_a);
  if way.alpha {
    return all;
  }
  if way.premultiplied {
    return v + under * (1.0f32 - a);
  }
  if all > 0.0f32 { (v * a + under * under_a * (1.0f32 - a)) / all } else { 0.0f32 }
}
```

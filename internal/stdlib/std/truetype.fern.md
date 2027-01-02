# TrueType fonts

This module reads TrueType fonts and draws their glyphs as coverage maps.

## Model

`parse` reads the tables of a font: the character map, the horizontal metrics, the outlines, the kerning of the GPOS table and of the `kern` table, and the GSUB and GDEF tables. A variable font holds one set of outlines and the changes that each axis, such as the weight, makes to them. `at_axis` gives the font at a value on one axis.

`glyph` gives the glyph of a code point. `only` gives the font with a part of its code points. `advance` and `kerning` give the space between glyphs in font units. `render` scales the outline of a glyph to a size in pixels and gives the part of each pixel that the outline covers.

`render_color` draws a color glyph of the `COLR` table, with the colors of the `CPAL` table, as a color for each pixel. A glyph with no paint in `COLR` can have a color bitmap in the `CBDT` table or in the `sbix` table: a PNG image for one size or more. `render_color` draws that image.

The rasterizer adds the signed area that each line of the outline covers to the cells of a buffer. The running sum of the buffer is then the coverage of each pixel. Curves become lines first, quadratic curves of TrueType and cubic curves of CFF alike. The rasterizer uses the nonzero rule, with the coverage limited to one.

## Contracts

`parse` accepts a font with a Unicode character map of format 4 or 12. The font must have outlines or color bitmaps. The outlines are in `glyf`, in a `CFF` table or in a `CFF2` table. The color bitmaps are in the `CBDT` and `CBLC` tables, or in the `sbix` table. `parse` gives None for other fonts.

A font with color bitmaps and no outlines gives an empty bitmap from `render`. `parse_index` takes one font of a collection file, `.ttc`, by its index.

`parse_program` accepts a font that a document holds for its own text, such as the `FontFile2` stream of a PDF file. Such a font can have no Unicode character map, and no `cmap` table. `glyph` then gives 0 for each code point. `glyph_in` gives the glyph of a code in the map of a platform and an encoding, for the formats 0, 4 and 6. `has_map` tells if the font has that map. `glyph_names` gives the name of each glyph from the `post` table of the font.

`parse_cff` accepts the data of a `CFF ` table with no other table, such as the `FontFile3` stream of a PDF file. Such a font has no advances and no character map: `advance` gives 0, and `glyph` gives 0. Its font matrix gives the units of an em. `cff_charset` gives the string identifier of the name of each glyph, and `cff_string` gives the string of an identifier. For a CID-keyed font, `cff_is_cid` is true, and `cff_charset` gives the character identifier of each glyph.

`cff_encoding` gives the glyph of each of the 256 codes of a CFF font. It is empty for a CID-keyed font and for a font with no `CFF ` table. The Expert encoding gives no glyph to a code. An INDEX with an item that is not in the data has no such item.

A CFF table can use CIDs, with a font dict for each group of glyphs. The charstrings are of Type 2. They draw cubic curves, and their hints have no effect. In a variable CFF2 font, `blend` takes the place of the font on each axis that `at_axis` sets.

A code point that the font does not map gives glyph 0. The kerning comes from the pair adjustment lookups of the `kern` feature, both formats. `parse` reads 35000 lookup indexes of the `kern` features at most, and 35000 subtables of their lookups. Composite glyphs that join their parts at points, not at offsets, draw their parts with no offset. The hinting instructions of the font have no effect.

The work for one glyph has limits, because a small hostile font can ask for a large quantity of work. The outline of a glyph reads 65536 points at most: the points that its simple glyphs say they have, and the parts of its composite glyphs. A simple glyph that is not correct takes its points too. A tuple of `gvar` takes one of these points, and one more for each 256 points that it moves or lists. The points and the tuples after the limit have no effect. `render` gives an empty bitmap for a box above 16777216 pixels, and for lines that cross more than 4194304 cells.

A color bitmap comes from a strike with the glyph. That strike is the smallest that is not smaller than the size that `render_color` draws, or else the largest.

`render_color` scales a color bitmap to the size: each pixel is the mean of the part of the image that it covers. An image has 1048576 pixels at most. In `CBLC` and `CBDT`, `render_color` reads the index formats 1 to 5 and the image formats 17, 18 and 19. In `sbix`, it reads the images of the type `png ` and one level of `dupe`. The place of an `sbix` image is from the bottom left corner of the box of its glyph, when the glyph has contours.

A color bitmap of some other format gives an empty bitmap. A font with the two kinds of table draws the image of `CBDT`.

`render_color` gives an empty bitmap for a box above 2097152 pixels. The paints of a color glyph visit 67108864 cells at most, and a fill visits each pixel. The paints after the limit do not draw. The paints nest 64 levels deep at most. A paint that clips its child to a glyph holds values for each pixel, and so does a composite paint. Such a paint is one more level for each 524288 values that it holds.

`feature_lookups` gives the GSUB lookups of a feature for a script, from the default language system of the script. As in HarfBuzz, it reads the required feature and the first optional feature with the tag of the feature. `substitute` applies one lookup to a `Run` of glyphs. It reads the lookups of the types 1 to 8 in each format. The flags of a lookup can skip glyphs by their GDEF class, their mark attachment class or a mark glyph set. A context applies the lookups of its rule, which can change the count of glyphs, as HarfBuzz does.

The matching of a lookup skips a default ignorable glyph, such as a ZWJ, when that glyph does not match. As in HarfBuzz, a ZWNJ in the input of a GSUB lookup stops the match. The flags of `substitute` can make a ZWJ stop it too. With `PER_SYLLABLE`, the input matches only in the syllable of its first glyph. An input does not join marks on different parts of an earlier ligature, and a ligature merges the clusters as HarfBuzz merges them. `would_substitute` tells whether the lookups of a feature apply to a sequence of glyphs, as the Indic shaper of HarfBuzz asks it.

A font whose GDEF table has no glyph classes gives each glyph of a run the class in its properties, from the bit `CLASS_SHIFT`. The shaper gives each glyph the class of its character, and a ligature or a multiple substitution changes it as in HarfBuzz. `class_at` gives the class of a glyph of a run in each font. A lookup whose mark filtering set is not in GDEF does not filter the marks.

`vertical_advance` and `vertical_origin` give the metrics of a glyph in a vertical line, from the tables `vmtx`, `VORG` and `VVAR`. `with_vertical_advances` gives the glyphs of a run these metrics.

`with_advances` gives each glyph of a run its advance. Then `position_lookups` gives the GPOS lookups of a feature, and `position` applies one lookup. It reads the lookups of the types 1 to 9: single and pair adjustments, cursive joins, marks on bases, on ligatures and on marks, contexts and extensions. The contour points and the device tables of anchors and of value records have no effect.

`with_kern_table` applies the `kern` table of a font, of OpenType or of Apple, as the section `kern table` tells. `extents` gives the box of the ink of a glyph, for the fallback positioning of the marks in `std/shape`.

The length of a run at `run_of` limits each lookup that applies to it, as HarfBuzz limits a buffer. The run grows to 64 glyphs for each glyph, with a floor of 16384 and a ceiling of 65536. The lookups have 1024 attempts for each glyph, with a floor of 16384: each glyph that a lookup tries takes one, and so does each lookup that a context applies. The feature variations of GSUB and GPOS have no effect.

`render_color` draws the glyphs of COLR versions 0 and 1, with each paint of version 1: layers, solid colors, the three gradients, glyph clips, the transforms and the composite modes. It uses the first palette. The colors of a gradient mix in premultiplied form. A paint of a variation format draws as its static format, and the variations of COLR have no effect. A glyph draws in its clip box, or else in its advance and the line metrics of the font.

`at_axis` moves the outlines and the advances of a variable font, from the `gvar` and `HVAR` tables. It limits the value to the range of the axis. The kerning and the line metrics stay those of the default design. A font with no such axis stays as it is.

`slanted` gives a font whose outlines lean to the right, for italic text in a family that has no italic design. `render`, `path` and `extents` use the outlines that lean.

`path` gives the outline of a glyph as a path of `std/vector`, in font units with y up. A caller that draws text at an angle, or with a pen, transforms the path and gives it to `vector.fill` or to `vector.stroke`. The limits of `render` on the points of a glyph apply. A glyph with only a color bitmap gives an empty path.

The origin of a TrueType glyph is the left side of its box less its left side bearing in `hmtx`. The module moves the outline so that the origin is at x = 0, as FreeType and HarfBuzz do. Thus `render`, `path` and `extents` agree for a glyph whose left side bearing is not the left side of its box. A variable font moves the origin with the first of the four points of `gvar` that are not on the outline. A composite glyph has the origin of a part that has the `USE_MY_METRICS` flag.

## Executable example

```fern test name=std-truetype-example
import "std/truetype";

function main(): i32 {
  if let Some(_) = truetype.parse([0 as u8, 1 as u8, 0 as u8, 0 as u8]) {
    return 1;
  }
  return 0;
}
```

## Module assembly

The root chunk keeps the order of the declarations.

```fern
<<*>>=
<<module introduction>>

<<declarations>>

<<kerning>>

<<substitution>>

<<positioning>>

<<kern table>>

<<variations>>

<<outlines>>

<<cff outlines>>

<<cff programs>>

<<extents>>

<<the rasterizer>>

<<color glyphs>>

<<bitmap glyphs>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module reads TrueType fonts and draws their glyphs as coverage maps.
import "core/cmp";
import "std/array";
import "std/f64";
import "std/png";
import "std/u64";
import "std/utf8";
import "std/vector";

// A font in the bytes `data`, with the offsets of its tables. `cmap` is the
// offset of the character map subtable, of format `cmap_format`. `pairs`
// are the offsets of the GPOS pair adjustment subtables of the kern feature.
// `gsub`, `gpos`, `gdef`, `colr` and `cpal` are the offsets of the GSUB,
// GPOS, GDEF, COLR and CPAL tables, or -1. `cbdt`, `cblc` and `sbix` are
// the offsets of the tables of the color bitmaps, or -1.
// `vorg` is the offset of the `VORG` table, or -1.
// `fvar`, `avar`, `gvar`, `hvar` and `vvar` are the offsets of the tables of
// a variable font, or -1. `coords` holds the place of the font on each axis,
// from -1 to 1, and is empty at the default design.
```

### `declarations`

```fern
<<declarations>>=
pub struct Font {
  data: u8[],
  // The offset of the `cmap` table, or -1.
  maps: i32,
  cmap: i32,
  cmap_format: i32,
  loca: i32,
  glyf: i32,
  hmtx: i32,
  hmetrics: i32,
  glyphs: i32,
  long_loca: bool,
  units_per_em: i32,
  ascender: i32,
  descender: i32,
  line_gap: i32,
  // The top of the em box of an ideograph above the baseline. The box is
  // one em high.
  em_top: i32,
  pairs: i32[],
  kern: i32[],
  gsub: i32,
  gpos: i32,
  gdef: i32,
  colr: i32,
  cpal: i32,
  cbdt: i32,
  cblc: i32,
  sbix: i32,
  fvar: i32,
  avar: i32,
  gvar: i32,
  hvar: i32,
  // The offset of `vmtx` and the count of its records with an advance. The
  // offset is -1 for a font with no metrics for vertical lines.
  vmtx: i32,
  vmetrics: i32,
  vorg: i32,
  vvar: i32,
  // The offsets of the start and of the end of the `post` table, or -1.
  post: i32,
  post_end: i32,
  coords: f64[],
  cff: Cff,
  // The class of each glyph from `with_glyph_classes`, or empty.
  classes: u8[],
  // The glyph of each code point below its length, from
  // `with_character_table`, or empty.
  mapped: u16[],
  // The facts of each subtable of `pairs` and the values of their tables,
  // from `with_kerning_table`, or empty.
  kerned: Subtable[],
  kern_values: u16[],
  // The part of its height that each point moves to the right.
  slant: f64,
}

// The parts of a CFF or a CFF2 table: the offsets of the INDEX of the
// charstrings and of the global subroutines, the offset of the local
// subroutines of each font dict, and the offset of FDSelect.
// `charstrings` is -1 for a font with `glyf` outlines, and `fdselect` is
// -1 for a font with one dict. The count of an INDEX has `count_bytes`
// bytes: 2 in CFF and 4 in CFF2. A CFF2 table can have the offset of an
// item variation store, `vstore`, and the first `vsindex` of each dict.
pub struct Cff { charstrings: i32, gsubrs: i32, subrs: i32[], fdselect: i32, count_bytes: i32, vstore: i32, vsindex: i32[], top: i32 }

// The coverage of a glyph, row by row, from 0 for none to 255 for all of a
// pixel. `left` and `top` place the first pixel from the pen on the
// baseline, with y down: `top` is negative above the baseline.
pub struct Bitmap { width: i32, height: i32, left: i32, top: i32, coverage: u8[] }

function u8_at(b: [u8], at: i32): i32 {
  if at < 0 || at >= b.len() {
    return 0;
  }
  b[at] as i32
}

function u16_at(b: [u8], at: i32): i32 {
  if at >= 0 && at < b.len() - 1 {
    return b[at] as i32 << 8 | b[at + 1] as i32;
  }
  u8_at(b, at) << 8 | u8_at(b, at + 1)
}

function i16_at(b: [u8], at: i32): i32 {
  let v = u16_at(b, at);
  if v >= 32768 {
    return v - 65536;
  }
  v
}

function u32_at(b: [u8], at: i32): i32 {
  u16_at(b, at) << 16 | u16_at(b, at + 2)
}

// The offset of the table `tag` of the font whose table directory is at
// `base`, or -1.
function table(b: [u8], base: i32, tag: string): i32 {
  let r = table_record(b, base, tag);
  if r < 0 { -1 } else { u32_at(b, r + 8) }
}

// The offset of the end of the table `tag`, or -1.
function table_end(b: [u8], base: i32, tag: string): i32 {
  let r = table_record(b, base, tag);
  if r < 0 { -1 } else { u32_at(b, r + 8) + u32_at(b, r + 12) }
}

// The offset of the record of the table `tag` in the table directory at
// `base`, or -1.
function table_record(b: [u8], base: i32, tag: string): i32 {
  let n = u16_at(b, base + 4);
  for i in 0..n {
    let r = base + 12 + 16 * i;
    if b.len() >= r + 16 && b[r] == tag[0] && b[r + 1] == tag[1] && b[r + 2] == tag[2] && b[r + 3] == tag[3] {
      return r;
    }
  }
  -1
}

// The font in `data`, or None when it is not a font with outlines or with
// color bitmaps. For a collection, it is the first font.
pub function parse(data: u8[]): Option[Font] {
  parse_index(data, 0)
}

// The font number `index` of the collection in `data`, from 0. A file that
// is not a collection holds the font 0 alone. The font keeps `data`.
pub function parse_index(data: u8[], index: i32): Option[Font] {
  parsed(data, index, false)
}

// The font program in `data`: a font that a document holds for its own
// text, such as the `FontFile2` stream of a PDF file. The program needs no
// Unicode character map and no `cmap` table. `glyph` then gives 0, and the
// caller finds a glyph with `glyph_in` or has its number.
pub function parse_program(data: u8[]): Option[Font] {
  parsed(data, 0, true)
}

// The offset of the table directory of the font `index` in `b`, or -1
// when the bytes there are not a font.
function directory(b: [u8], index: i32): i32 {
  let base = font_base(b, index);
  if base < 0 || b.len() < base + 12 || !known_version(u32_at(b, base)) {
    return -1;
  }
  base
}

// The CFF or CFF2 table of the font at `base`, which has `glyphs` glyphs.
function cff_table(b: [u8], base: i32, glyphs: i32): Cff {
  let cff = cff_of(b, table(b, base, "CFF "), glyphs);
  if cff.charstrings < 0 {
    return cff2_of(b, table(b, base, "CFF2"), glyphs);
  }
  cff
}

// Whether a font has glyphs that the module can draw: outlines in a CFF
// table or in `glyf`, or color bitmaps.
function drawn(cff: Cff, glyf: bool, bitmaps: bool): bool {
  cff.charstrings >= 0 || glyf || bitmaps
}

// The font `index` in `data`. A `program` needs no Unicode character map.
function parsed(data: u8[], index: i32, program: bool): Option[Font] {
  let b = data;
  let base = directory(b, index);
  if base < 0 {
    return None;
  }
  let Some(t) = tables(b, base, ["head", "hhea", "maxp", "hmtx"]) else {
    return None;
  };
  let (head, hhea, maxp) = (t[0], t[1], t[2]);
  let maps = table(b, base, "cmap");
  let (sub, format) = if maps < 0 { (-1, 0) } else { cmap_subtable(b, maps) };
  let upem = u16_at(b, head + 18);
  let glyphs = u16_at(b, maxp + 4);
  let cff = cff_table(b, base, glyphs);
  let loca = table(b, base, "loca");
  let glyf = table(b, base, "glyf");
  let (cbdt, cblc, sbix) = bitmap_tables(b, base);
  if sub < 0 && !program || upem <= 0 || !drawn(cff, loca >= 0 && glyf >= 0, cblc >= 0 || sbix >= 0) {
    return None;
  }
  let pairs = kern_subtables(b, table(b, base, "GPOS"));
  let (vmtx, vmetrics) = vertical_metrics(b, base);
  Some(Font { data: b, maps: maps, cmap: sub, cmap_format: format, loca: loca, glyf: glyf, hmtx: t[3], hmetrics: u16_at(b, hhea + 34), glyphs: glyphs, long_loca: i16_at(b, head + 50) != 0, units_per_em: upem, ascender: i16_at(b, hhea + 4), descender: i16_at(b, hhea + 6), line_gap: i16_at(b, hhea + 8), em_top: em_top(b, table(b, base, "OS/2"), hhea, upem), pairs: pairs, kern: kern_table(b, table(b, base, "kern"), table_end(b, base, "kern")), gsub: table(b, base, "GSUB"), gpos: table(b, base, "GPOS"), gdef: table(b, base, "GDEF"), colr: table(b, base, "COLR"), cpal: table(b, base, "CPAL"), cbdt: cbdt, cblc: cblc, sbix: sbix, fvar: table(b, base, "fvar"), avar: table(b, base, "avar"), gvar: table(b, base, "gvar"), hvar: table(b, base, "HVAR"), vmtx: vmtx, vmetrics: vmetrics, vorg: table(b, base, "VORG"), vvar: table(b, base, "VVAR"), post: table(b, base, "post"), post_end: table_end(b, base, "post"), coords: [], cff: cff, classes: [], mapped: [], kerned: [], kern_values: [], slant: 0.0 })
}

// The top of the em box from the table `OS/2` at `os2`, or from the
// table `hhea` for a font with no such table or with no heights in it.
function em_top(b: [u8], os2: i32, hhea: i32, upem: i32): i32 {
  let at = if os2 >= 0 && i16_at(b, os2 + 68) > i16_at(b, os2 + 70) { os2 + 68 } else { hhea + 4 };
  let (up, down) = (i16_at(b, at), i16_at(b, at + 2));
  if up > down { (up as i64 * (upem as i64) / ((up - down) as i64)) as i32 } else { up }
}

// The offset of the `vmtx` table of the font at `base`, and the count of
// its records with an advance, or (-1, 0) for a font with no such records.
function vertical_metrics(b: [u8], base: i32): (i32, i32) {
  let (vhea, vmtx) = (table(b, base, "vhea"), table(b, base, "vmtx"));
  let count = if vhea < 0 || vmtx < 0 { 0 } else { u16_at(b, vhea + 34) };
  if count == 0 { (-1, 0) } else { (vmtx, count) }
}

// The offset of the table directory of the font `index` of a collection,
// or of a font file alone, or -1 when there is no such font.
function font_base(b: [u8], index: i32): i32 {
  if u32_at(b, 0) != TTCF {
    return if index == 0 { 0 } else { -1 };
  }
  if index < 0 || index >= u32_at(b, 8) {
    return -1;
  }
  u32_at(b, 12 + 4 * index)
}

// The versions of a TrueType font, of an Apple TrueType font, "true", and
// of an OpenType font with CFF outlines.
function known_version(v: i32): bool {
  v == 65536 || v == 1953658213 || v == OTTO
}

// The first four bytes of a collection file, "ttcf", and of an OpenType
// font with CFF outlines, "OTTO".
const TTCF: i32 = 1953784678;

const OTTO: i32 = 1330926671;

// The offsets of the tables `tags`, or None when one is missing.
function tables(b: [u8], base: i32, tags: string[]): Option[i32[]] {
  let out: i32[] = [];
  for tag in tags {
    let at = table(b, base, tag);
    if at < 0 {
      return None;
    }
    out = out.append(at);
  }
  Some(out)
}

// The Unicode subtable of the character map: format 12 for all of Unicode,
// else format 4 for the Basic Multilingual Plane.
function cmap_subtable(b: [u8], cmap: i32): (i32, i32) {
  let n = u16_at(b, cmap + 2);
  let best = -1;
  let best_format = 0;
  for i in 0..n {
    let r = cmap + 4 + 8 * i;
    let platform = u16_at(b, r);
    let encoding = u16_at(b, r + 2);
    let at = cmap + u32_at(b, r + 4);
    let format = u16_at(b, at);
    let unicode = platform == 0 || platform == 3 && (encoding == 1 || encoding == 10);
    if unicode && format == 12 {
      return (at, 12);
    }
    if unicode && format == 4 && best < 0 {
      best = at;
      best_format = 4;
    }
  }
  (best, best_format)
}

// The glyph of the code point `cp`, or 0, the glyph of a missing character.
@inline
pub function (f: Font) glyph(cp: i32): i32 {
  if cp >= 0 && cp < f.mapped.len() {
    return f.mapped[cp] as i32;
  }
  if f.cmap_format == 12 {
    return groups_glyph(f.data, f.cmap, cp);
  }
  if f.cmap_format != 4 || cp > 65535 {
    return 0;
  }
  segments_glyph(f.data, f.cmap, cp)
}

// The offset of the subtable of the character map for `platform` and
// `encoding`, or -1. The table has 64 subtables at most.
function map_of(f: Font, platform: i32, encoding: i32): i32 {
  if f.maps < 0 {
    return -1;
  }
  let b = f.data;
  for i in 0..u16_at(b, f.maps + 2).min(64) {
    let r = f.maps + 4 + 8 * i;
    if u16_at(b, r) == platform && u16_at(b, r + 2) == encoding {
      return f.maps + u32_at(b, r + 4);
    }
  }
  -1
}

// Whether the font has a character map for `platform` and `encoding`.
pub function (f: Font) has_map(platform: i32, encoding: i32): bool {
  map_of(f, platform, encoding) >= 0
}

// The glyph of the code `code` in the character map for `platform` and
// `encoding`, or 0. It reads the formats 0, 4 and 6. A font program of a
// PDF file has such maps: (3, 0) for symbols and (1, 0) for Macintosh
// Roman. Each call searches the table, so a caller keeps the result.
pub function (f: Font) glyph_in(platform: i32, encoding: i32, code: i32): i32 {
  let at = map_of(f, platform, encoding);
  if at < 0 || code < 0 || code > 65535 {
    return 0;
  }
  let g = mapped_glyph(f.data, at, code);
  if g < f.glyphs { g } else { 0 }
}

// The glyph of the code `code` in the subtable at `at` of a character
// map, or 0. The subtable has the format 0, 4 or 6.
function mapped_glyph(b: u8[], at: i32, code: i32): i32 {
  let format = u16_at(b, at);
  if format == 0 && code < 256 {
    return u8_at(b, at + 6 + code);
  }
  if format == 4 {
    return segments_glyph(b, at, code);
  }
  if format == 6 {
    let k = code - u16_at(b, at + 6);
    return if k >= 0 && k < u16_at(b, at + 8) { u16_at(b, at + 10 + 2 * k) } else { 0 };
  }
  0
}

// The names of the glyphs of the standard Macintosh order, which the
// `post` table uses.
const MAC_GLYPHS: string[] = [".notdef", ".null", "nonmarkingreturn", "space", "exclam", "quotedbl", "numbersign", "dollar", "percent", "ampersand", "quotesingle", "parenleft", "parenright", "asterisk", "plus", "comma", "hyphen", "period", "slash", "zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "colon", "semicolon", "less", "equal", "greater", "question", "at", "A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z", "bracketleft", "backslash", "bracketright", "asciicircum", "underscore", "grave", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u", "v", "w", "x", "y", "z", "braceleft", "bar", "braceright", "asciitilde", "Adieresis", "Aring", "Ccedilla", "Eacute", "Ntilde", "Odieresis", "Udieresis", "aacute", "agrave", "acircumflex", "adieresis", "atilde", "aring", "ccedilla", "eacute", "egrave", "ecircumflex", "edieresis", "iacute", "igrave", "icircumflex", "idieresis", "ntilde", "oacute", "ograve", "ocircumflex", "odieresis", "otilde", "uacute", "ugrave", "ucircumflex", "udieresis", "dagger", "degree", "cent", "sterling", "section", "bullet", "paragraph", "germandbls", "registered", "copyright", "trademark", "acute", "dieresis", "notequal", "AE", "Oslash", "infinity", "plusminus", "lessequal", "greaterequal", "yen", "mu", "partialdiff", "summation", "product", "pi", "integral", "ordfeminine", "ordmasculine", "Omega", "ae", "oslash", "questiondown", "exclamdown", "logicalnot", "radical", "florin", "approxequal", "Delta", "guillemotleft", "guillemotright", "ellipsis", "nonbreakingspace", "Agrave", "Atilde", "Otilde", "OE", "oe", "endash", "emdash", "quotedblleft", "quotedblright", "quoteleft", "quoteright", "divide", "lozenge", "ydieresis", "Ydieresis", "fraction", "currency", "guilsinglleft", "guilsinglright", "fi", "fl", "daggerdbl", "periodcentered", "quotesinglbase", "quotedblbase", "perthousand", "Acircumflex", "Ecircumflex", "Aacute", "Edieresis", "Egrave", "Iacute", "Icircumflex", "Idieresis", "Igrave", "Oacute", "Ocircumflex", "apple", "Ograve", "Uacute", "Ucircumflex", "Ugrave", "dotlessi", "circumflex", "tilde", "macron", "breve", "dotaccent", "ring", "cedilla", "hungarumlaut", "ogonek", "caron", "Lslash", "lslash", "Scaron", "scaron", "Zcaron", "zcaron", "brokenbar", "Eth", "eth", "Yacute", "yacute", "Thorn", "thorn", "minus", "multiply", "onesuperior", "twosuperior", "threesuperior", "onehalf", "onequarter", "threequarters", "franc", "Gbreve", "gbreve", "Idotaccent", "Scedilla", "scedilla", "Cacute", "cacute", "Ccaron", "ccaron", "dcroat"];

// The versions 1, 2 and 2.5 of the `post` table.
const POST_1: i32 = 0x10000;

const POST_2: i32 = 0x20000;

const POST_2_5: i32 = 0x25000;

// The strings of a `post` table of version 2, from `at` to `end`. Each
// string has its length in its first byte.
function post_strings(b: u8[], at: i32, end: i32): string[] {
  let out: string[] = [];
  let p = at;
  while p < end && p + 1 + b[p] as i32 <= end {
    let n = b[p] as i32;
    out = out.append(utf8.from_bytes_lossy(b[p + 1:p + 1 + n]));
    p += 1 + n;
  }
  out
}

// The place of the name of the glyph `g` for a `post` table at `post` of
// the version `version`. A place below 258 is in the standard order, and
// each other place is a string of the table.
function post_place(b: [u8], post: i32, version: i32, g: i32): i32 {
  if version == POST_2 {
    return u16_at(b, post + 34 + 2 * g);
  }
  if version == POST_2_5 {
    let d = u8_at(b, post + 34 + g);
    return g + (if d >= 128 { d - 256 } else { d });
  }
  g
}

function post_name(strings: [string], place: i32): string {
  if place >= 0 && place < MAC_GLYPHS.len() {
    return MAC_GLYPHS[place];
  }
  let k = place - MAC_GLYPHS.len();
  if k >= 0 && k < strings.len() { strings[k] } else { "" }
}

// The count of the glyphs with a name in a `post` table of the version
// `version` that has `room` bytes after its first 34 bytes. A table of
// version 2 or 2.5 has that count at `at`, and it has a name only for
// the glyphs whose places are in its bytes.
function post_count(b: [u8], at: i32, version: i32, room: i32): i32 {
  if version == POST_2 {
    return u16_at(b, at).min(room / 2);
  }
  if version == POST_2_5 {
    return u16_at(b, at).min(room);
  }
  if version == POST_1 { MAC_GLYPHS.len() } else { 0 }
}

// The name of each glyph of the font in its `post` table, or "" for a
// glyph with no name there. The array is empty for a font with no `post`
// table, and for a table with no names. It reads the versions 1, 2 and
// 2.5 of the table. The simple font of a PDF file can name the glyph of
// a code.
pub function (f: Font) glyph_names(): string[] {
  let b = f.data;
  let end = f.post_end.min(b.len());
  if f.post < 0 || f.post + 34 > end {
    return [];
  }
  let version = u32_at(b, f.post);
  let count = post_count(b, f.post + 32, version, end - f.post - 34);
  let strings = if version == POST_2 { post_strings(b, f.post + 34 + 2 * count, end) } else { [] };
  let out: string[] = [];
  for g in 0..count.min(f.glyphs) {
    out = out.append(post_name(strings, post_place(b, f.post, version, g)));
  }
  out
}

// The most code points in the table of `with_character_table`: those of the
// Basic Multilingual Plane.
const MAX_MAPPED: i32 = 65536;

// `f` with the glyph of each code point up to the last one that its
// character map holds in the Basic Multilingual Plane, in a table, so that
// `glyph` does not search the character map for them.
pub function (f: Font) with_character_table(): Font {
  if f.mapped.len() > 0 || f.cmap < 0 {
    return f;
  }
  let b = f.data;
  if f.cmap_format == 12 {
    return Font { ...f, mapped: groups_table(b, f.cmap) };
  }
  Font { ...f, mapped: segments_table(b, f.cmap) }
}

// `f` with only the characters of `ranges` in its character map. A range
// has its first and its last code point, and the ranges are in the order of
// the code points with no overlap. A CSS font has such ranges in its
// `unicode-range`. The new map is at the end of the bytes of the font.
pub function (f: Font) only(ranges: (i32, i32)[]): Font {
  let groups: u8[] = [];
  let count = 0;
  for (from, to) in ranges {
    let start = -1;
    let first = 0;
    for cp in from..to + 2 {
      let g = if cp <= to { f.glyph(cp) } else { 0 };
      if start >= 0 && (g == 0 || g != first + cp - start) {
        groups = with_u32(with_u32(with_u32(groups, start), cp - 1), first);
        count += 1;
        start = -1;
      }
      if start < 0 && g != 0 {
        start = cp;
        first = g;
      }
    }
  }
  // The header of a format 12 subtable: the format, the length, the
  // language and the count of the groups.
  let head = with_u32(with_u32(with_u32(with_u32([], 12 << 16), 16 + groups.len()), 0), count);
  Font { ...f, data: f.data.concat(head).concat(groups), cmap: f.data.len(), cmap_format: 12, mapped: [] }
}

function with_u32(own b: u8[], v: i32): u8[] {
  b.append((v >> 24) as u8).append((v >> 16) as u8).append((v >> 8) as u8).append(v as u8)
}

// The glyph of each code point below MAX_MAPPED in the groups of a format
// 12 cmap subtable at `t`. A group that starts before an earlier group ends
// gives no table, because the search of `groups_glyph` can then find one or
// the other. A glyph that is not in 16 bits gives no table.
function groups_table(b: u8[], t: i32): u16[] {
  let count = u32_at(b, t + 12).min((b.len() - t - 16) / 12).max(0);
  let last = -1;
  let size = 0;
  for k in 0..count {
    let g = t + 16 + 12 * k;
    let (from, to) = (u32_at(b, g), u32_at(b, g + 4));
    if from <= last || !group_fits(from, to, u32_at(b, g + 8)) {
      return [];
    }
    last = to;
    size = if from < MAX_MAPPED { to.min(MAX_MAPPED - 1) + 1 } else { size };
  }
  let out = __alloc_u16(size);
  for k in 0..count {
    let g = t + 16 + 12 * k;
    let from = u32_at(b, g);
    for cp in from..(u32_at(b, g + 4) + 1).min(out.len()) {
      out = out.with(cp, (u32_at(b, g + 8) + cp - from) as u16);
    }
  }
  out
}

// Whether the table can hold the group of the code points `from` to `to`,
// whose first glyph is `first`.
function group_fits(from: i32, to: i32, first: i32): bool {
  let most = first + to.min(MAX_MAPPED - 1) - from;
  from >= 0 && from <= to && first >= 0 && (from >= MAX_MAPPED || most <= 65535)
}

// The glyph of each code point of the segments of a format 4 cmap subtable
// at `t`. Segments that are not in order give no table.
function segments_table(b: u8[], t: i32): u16[] {
  let segs = u16_at(b, t + 6) / 2;
  let ends = t + 14;
  let starts = ends + 2 * segs + 2;
  let last = -1;
  for k in 0..segs {
    let (from, to) = (u16_at(b, starts + 2 * k), u16_at(b, ends + 2 * k));
    if from > to || from <= last {
      return [];
    }
    last = to;
  }
  let out = __alloc_u16((last + 1).min(MAX_MAPPED));
  for k in 0..segs {
    for cp in u16_at(b, starts + 2 * k)..u16_at(b, ends + 2 * k) + 1 {
      out = out.with(cp, segment_glyph(b, starts, segs, k, cp) as u16);
    }
  }
  out
}

// The glyph of `cp` in the groups of a format 12 cmap subtable at `t`. The
// count of groups is 32 bits of the font. The groups that the font has room
// for bound the search, so that the middle of two groups stays in 32 bits.
function groups_glyph(b: u8[], t: i32, cp: i32): i32 {
  let lo = 0;
  let hi = u32_at(b, t + 12).min((b.len() - t - 16) / 12) - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let g = t + 16 + 12 * mid;
    if cp < u32_at(b, g) {
      hi = mid - 1;
    } else if cp > u32_at(b, g + 4) {
      lo = mid + 1;
    } else {
      return u32_at(b, g + 8) + cp - u32_at(b, g);
    }
  }
  0
}

// The glyph of `cp` in the segments of a format 4 cmap subtable at `t`.
function segments_glyph(b: u8[], t: i32, cp: i32): i32 {
  let segs = u16_at(b, t + 6) / 2;
  let ends = t + 14;
  let starts = ends + 2 * segs + 2;
  let lo = 0;
  let hi = segs - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    if u16_at(b, ends + 2 * mid) < cp {
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  if lo >= segs {
    return 0;
  }
  segment_glyph(b, starts, segs, lo, cp)
}

// The glyph of `cp` in the segment `k` of the `segs` segments whose first
// code points are at `starts`. `cp` is not after the end of the segment.
function segment_glyph(b: u8[], starts: i32, segs: i32, k: i32, cp: i32): i32 {
  let start = u16_at(b, starts + 2 * k);
  if cp < start {
    return 0;
  }
  let deltas = starts + 2 * segs;
  let ranges = deltas + 2 * segs;
  let delta = u16_at(b, deltas + 2 * k);
  let range = u16_at(b, ranges + 2 * k);
  if range == 0 {
    return cp + delta & 65535;
  }
  let g = u16_at(b, ranges + 2 * k + range + 2 * (cp - start));
  if g == 0 {
    return 0;
  }
  g + delta & 65535
}

// The advance of glyph `g` in font units.
pub function (f: Font) advance(g: i32): i32 {
  if f.hmtx < 0 {
    return 0;
  }
  let i = g;
  if i >= f.hmetrics {
    i = f.hmetrics - 1;
  }
  let base = u16_at(f.data, f.hmtx + 4 * i);
  if f.coords.len() == 0 {
    return base;
  }
  base + (advance_delta(f, g, false) + 0.5).floor() as i32
}

// The advance of glyph `g` down a vertical line, in font units. In a font
// with no `vmtx` table, it is the distance from the ascender to the
// descender.
pub function (f: Font) vertical_advance(g: i32): i32 {
  if f.vmtx < 0 {
    return f.ascender - f.descender;
  }
  let base = u16_at(f.data, f.vmtx + 4 * g.min(f.vmetrics - 1));
  if f.coords.len() == 0 {
    return base;
  }
  base + (advance_delta(f, g, true) + 0.5).floor() as i32
}

// The height above the baseline of the point of glyph `g` that goes on the
// pen in a vertical line, in font units. The pen is on the center line of
// the text, so the point has the half of the advance of `g` as its x.
//
// The `VORG` table gives the height, or else the top side bearing of `vmtx`
// above a glyph of `glyf`. In a font with no such table, the ink of the
// glyph is in the center of its advance.
pub function (f: Font) vertical_origin(g: i32): i32 {
  if f.vorg >= 0 {
    let moved = if f.vvar >= 0 && f.coords.len() > 0 { mapped_delta(f, f.vvar, 20, g) } else { 0.0 };
    return listed_origin(f.data, f.vorg, g) + (moved + 0.5).floor() as i32;
  }
  if f.vmtx >= 0 && f.glyf >= 0 {
    return top_point(f, g);
  }
  let Some(e) = f.extents(g) else {
    return f.ascender;
  };
  e.y_bearing + (f.ascender - f.descender + e.height >> 1)
}

// The height of the vertical origin of glyph `g` in the `VORG` table at
// `at`: that of its record, or that of the font.
function listed_origin(b: [u8], at: i32, g: i32): i32 {
  let (lo, hi) = (0, u16_at(b, at + 6) - 1);
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let r = at + 8 + 4 * mid;
    let here = u16_at(b, r);
    if here == g {
      return i16_at(b, r + 2);
    }
    if here < g {
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  i16_at(b, at + 4)
}

// The height of the top point of glyph `g` of `glyf`: the top of its box and
// its top side bearing in `vmtx`, moved by `gvar`.
function top_point(f: Font, g: i32): i32 {
  let b = f.data;
  let at = if g < f.vmetrics { f.vmtx + 4 * g + 2 } else { f.vmtx + 4 * f.vmetrics + 2 * (g - f.vmetrics) };
  let (box, _) = glyph_span(f, g);
  let top = i16_at(b, at) + (if box < 0 { 0 } else { i16_at(b, box + 8) });
  if f.coords.len() == 0 {
    return top;
  }
  let (_, dy, n) = point_deltas(f, g);
  (top as f64 + dy[n + 2] + 0.5).floor() as i32
}
```

### `kerning`

```fern
<<kerning>>=
// The most lookup indexes that `parse` reads from the "kern" features, and
// the most subtables that it reads from their lookups. HarfBuzz stops a
// collection of lookups at this count. A hostile font can name one lookup
// or one subtable many times.
const MAX_KERN_VISITS: i32 = 35000;

// The pair adjustment subtables of the lookups of the "kern" feature: of
// type 2, or of type 9, an extension that holds a subtable of type 2.
function kern_subtables(b: [u8], gpos: i32): i32[] {
  let out: i32[] = [];
  if gpos < 0 {
    return out;
  }
  let lookups = gpos + u16_at(b, gpos + 8);
  let visits = 0;
  for li in kern_lookups(b, gpos + u16_at(b, gpos + 6), u16_at(b, lookups)) {
    let lk = lookups + u16_at(b, lookups + 2 + 2 * li);
    let kind = u16_at(b, lk);
    if kind != 2 && kind != 9 {
      continue;
    }
    for s in 0..u16_at(b, lk + 4) {
      if visits >= MAX_KERN_VISITS {
        return out;
      }
      visits += 1;
      let st = lk + u16_at(b, lk + 6 + 2 * s);
      if kind == 2 {
        out = out.append(st);
      } else if u16_at(b, st + 2) == 2 {
        out = out.append(st + u32_at(b, st + 4));
      }
    }
  }
  out
}

// The indices of the lookups of each "kern" feature, each once, in a list
// of `count` lookups.
function kern_lookups(b: [u8], features: i32, count: i32): i32[] {
  let out: i32[] = [];
  let seen: bool[] = [];
  for i in 0..count {
    seen = seen.append(false);
  }
  let visits = 0;
  for i in 0..u16_at(b, features) {
    let r = features + 2 + 6 * i;
    if !tag_is(b, r, "kern") {
      continue;
    }
    let ft = features + u16_at(b, r + 4);
    for k in 0..u16_at(b, ft + 2) {
      if visits >= MAX_KERN_VISITS {
        return out;
      }
      visits += 1;
      let li = u16_at(b, ft + 4 + 2 * k);
      if li < count && !seen[li] {
        seen = seen.with(li, true);
        out = out.append(li);
      }
    }
  }
  out
}

// The index of glyph `g` in a coverage table, or -1.
function coverage(b: [u8], at: i32, g: i32): i32 {
  let format = u16_at(b, at);
  let n = u16_at(b, at + 2);
  let lo = 0;
  let hi = n - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    if format == 1 {
      let v = u16_at(b, at + 4 + 2 * mid);
      if v == g {
        return mid;
      }
      if v < g {
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    } else {
      let r = at + 4 + 6 * mid;
      if g < u16_at(b, r) {
        hi = mid - 1;
      } else if g > u16_at(b, r + 2) {
        lo = mid + 1;
      } else {
        return u16_at(b, r + 4) + g - u16_at(b, r);
      }
    }
  }
  -1
}

// The class of glyph `g` in a class definition table.
function class_of(b: [u8], at: i32, g: i32): i32 {
  let format = u16_at(b, at);
  if format == 1 {
    let first = u16_at(b, at + 2);
    if g >= first && g < first + u16_at(b, at + 4) {
      return u16_at(b, at + 6 + 2 * (g - first));
    }
    return 0;
  }
  let lo = 0;
  let hi = u16_at(b, at + 2) - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let r = at + 4 + 6 * mid;
    if g < u16_at(b, r) {
      hi = mid - 1;
    } else if g > u16_at(b, r + 2) {
      lo = mid + 1;
    } else {
      return u16_at(b, r + 4);
    }
  }
  0
}

// The bytes of a value record of `format`: two for each bit.
@inline
function value_size(format: i32): i32 {
  2 * (format & 0xFF).count_ones()
}

// The field `bit` of the value record of `format` at `at`, or 0. The
// fields are, from the bit 1: the x and y placements, then the x and y
// advances.
function value_field(b: [u8], at: i32, format: i32, bit: i32): i32 {
  if (format & bit) == 0 {
    return 0;
  }
  i16_at(b, at + value_size(format & bit - 1))
}

// The offset of the first value record of the pair of `g1` and `g2` in the
// pair adjustment subtable at `st`, whose records have `size` bytes, or -1.
// `cov` is the coverage index of `g1`.
function pair_record(b: [u8], st: i32, cov: i32, g1: i32, g2: i32, size: i32): i32 {
  if u16_at(b, st) == 2 {
    return class_record(b, st, class_of(b, st + u16_at(b, st + 8), g1), class_of(b, st + u16_at(b, st + 10), g2), size);
  }
  if u16_at(b, st) != 1 || cov >= u16_at(b, st + 8) {
    return -1;
  }
  let set = st + u16_at(b, st + 10 + 2 * cov);
  let lo = 0;
  let hi = u16_at(b, set) - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let r = set + 2 + (2 + size) * mid;
    let second = u16_at(b, r);
    if second == g2 {
      return r + 2;
    }
    lo = if second < g2 { mid + 1 } else { lo };
    hi = if second < g2 { hi } else { mid - 1 };
  }
  -1
}

// The offset of the first value record of the classes `c1` and `c2` in the
// pair adjustment subtable by class at `st`, or -1.
function class_record(b: [u8], st: i32, c1: i32, c2: i32, size: i32): i32 {
  let n2 = u16_at(b, st + 14);
  if c1 < u16_at(b, st + 12) && c2 < n2 { st + 16 + (c1 * n2 + c2) * size } else { -1 }
}

// The most values that `with_kerning_table` keeps for a font.
const MAX_KERN_VALUES: i32 = 524288;

// `f` with the coverage and the classes of its pair subtables in tables, so
// that `kerning` does not search the font for them. A font with more than
// 256 subtables is unchanged.
pub function (f: Font) with_kerning_table(): Font {
  if f.pairs.len() > 256 {
    return f;
  }
  let subs: Subtable[] = [];
  let xs: u16[] = [];
  for st in f.pairs {
    let (next, sub) = with_subtable(xs, f.data, st, 2, st + u16_at(f.data, st + 2), true, MAX_KERN_VALUES);
    xs = next;
    subs = subs.append(sub);
  }
  Font { ...f, kerned: subs, kern_values: xs }
}

// The kerning between glyphs `a` and `b`, in font units.
pub function (f: Font) kerning(a: i32, g2: i32): i32 {
  let b = f.data;
  for s in 0..f.pairs.len() {
    let st = f.pairs[s];
    let sub = if s < f.kerned.len() { f.kerned[s] } else { Subtable { at: st, kind: 2, cover: st + u16_at(b, st + 2), covered: NOT_DENSE, one: NOT_DENSE, two: NOT_DENSE } };
    let cov = covered_index(b, f.kern_values, sub, a);
    if cov < 0 {
      continue;
    }
    let vf1 = u16_at(b, st + 4);
    let at = pair_at(b, f.kern_values, sub, cov, a, g2, value_size(vf1) + value_size(u16_at(b, st + 6)));
    let k = if at < 0 { 0 } else { value_field(b, at, vf1, 4) };
    if at >= 0 && (k != 0 || u16_at(b, st) == 1) {
      return k;
    }
  }
  0
}
```

### `substitution`

The GSUB table changes the glyphs of a run. A lookup replaces one glyph with one other glyph, with a sequence or with a ligature. A context lookup applies other lookups where a sequence of glyphs matches. A lookup applies to a glyph when the mask of its feature and the mask of the glyph have a bit in common. Its flags can skip the glyph by its GDEF class. `std/shape` gives the order of the features.

```fern
<<substitution>>=
// Glyphs in logical order, with the cluster of each glyph: the index of
// its first character. A lookup applies to a glyph when the mask of the
// lookup and the mask of the glyph have a bit in common. `ligs` holds the
// ligature of each glyph as HarfBuzz keeps it: the ligature id from the
// bit 5, then 16 for a ligature glyph, and its count of parts or the part
// of a mark. `props` holds the properties of each glyph, from the bits
// below. `vars` holds a value of the shaper for each glyph, which the
// lookups copy as they copy the masks. `serial` gives the next ligature id.
// `pos` is empty until `with_advances` gives each glyph its advance.
// `max_len` is the most glyphs that the run can grow to, and `ops` the
// attempts that its lookups have left.
pub struct Run { glyphs: i32[], clusters: i32[], masks: i32[], ligs: i32[], props: i32[], vars: i32[], serial: i32, pos: Positions, max_len: i32, ops: i32 }

// The properties of a glyph. The shaper gives IGNORABLE, ZWNJ, ZWJ and
// HIDDEN from the character, and the lookups set the other three. The
// class of the glyph for a font with no glyph classes in GDEF is from the
// bit CLASS_SHIFT, as `class_at` reads it. The syllable of the glyph is
// from the bit SYLLABLE_SHIFT, and 0 is no syllable.
pub const IGNORABLE: i32 = 1;

pub const ZWNJ: i32 = 2;

pub const ZWJ: i32 = 4;

pub const SUBSTITUTED: i32 = 8;

pub const LIGATED: i32 = 16;

pub const MULTIPLIED: i32 = 32;

// A default ignorable glyph that a GSUB lookup does not skip, such as the
// combining grapheme joiner.
pub const HIDDEN: i32 = 64;

pub const CLASS_SHIFT: i32 = 7;

pub const SYLLABLE_SHIFT: i32 = 9;

// The flags of a lookup for `substitute` and `position`. With PER_SYLLABLE
// a GSUB lookup matches in one syllable. With MANUAL_ZWNJ the context of a
// GSUB lookup does not skip a ZWNJ, and with MANUAL_ZWJ the input does not
// skip a ZWJ.
pub const PER_SYLLABLE: i32 = 1;

pub const MANUAL_ZWNJ: i32 = 2;

pub const MANUAL_ZWJ: i32 = 4;

// The place of each glyph of a run in font units: its advance, and its
// offset from its pen. A glyph that GPOS attaches has the distance to its
// parent glyph in `chain`, and `attach` is 1 for a mark and 2 for a
// cursive join. `rtl` is the direction of the run. With `down`, the run is
// a vertical line, and each advance moves the pen down.
pub struct Positions { advances: i32[], dx: i32[], dy: i32[], chain: i32[], attach: i32[], rtl: bool, down: bool }

// A GSUB or GPOS lookup: its type, its flags, its offset, its count of
// subtables, the offset of the coverage of its mark filtering set or -1,
// and the offset of its table. A prepared lookup has the facts of its
// subtables in `subs`, with their values in `dense`. Another lookup has none.
// `marks` has the glyphs of the mark filtering set.
// `starts` has a bit for each glyph that a subtable covers, or it is empty when
// a coverage table is not in `dense`.
// `only` is 2 when each subtable gives a sequence for a glyph and no sequence
// is empty, 4 when each one holds ligatures, and else 0. The run then changes
// its length at the end of the lookup, one time.
// `seconds` holds the second glyph of each ligature when all the subtables
// hold ligatures, else each glyph. `products` holds the
// glyphs that the lookup can give, or each glyph.
struct Lookup { kind: i32, flag: i32, at: i32, count: i32, set: i32, table: i32, gpos: bool, subs: Subtable[], dense: u16[], seconds: Digest, products: Digest, marks: Dense, only: i32, starts: u64[] }

// The three words of a digest, which `lookup_digests` tells.
struct Digest { a: u64, b: u64, c: u64 }

const NO_GLYPH: Digest = Digest { a: 0u64, b: 0u64, c: 0u64 };

const EACH_GLYPH: Digest = Digest { a: 0xffffffffffffffffu64, b: 0xffffffffffffffffu64, c: 0xffffffffffffffffu64 };

@inline
function in_digest(d: Digest, g: i32): bool {
  (d.a >> (g & 63) as u64 & d.b >> (g >> 4 & 63) as u64 & d.c >> (g >> 9 & 63) as u64 & 1u64) != 0u64
}

function with_glyph(d: Digest, g: i32): Digest {
  Digest { a: d.a | 1u64 << (g & 63) as u64, b: d.b | 1u64 << (g >> 4 & 63) as u64, c: d.c | 1u64 << (g >> 9 & 63) as u64 }
}

// Where `dense` of a lookup has the values of the glyphs of a table: the
// glyph `first` has its value at `at`, and `count` glyphs have one. A glyph
// outside them has the value 0. A `count` of -1 is a table that `dense` does
// not hold, so that a search of the font gives the value.
struct Dense { first: i32, count: i32, at: i32 }

// A subtable of a prepared lookup: its offset, its type and the offset of
// its first coverage table, or -1 when it has none. `covered` has the
// coverage index of each glyph plus 1. For a pair adjustment by class,
// `one` and `two` have the classes of the first and of the second glyph.
struct Subtable { at: i32, kind: i32, cover: i32, covered: Dense, one: Dense, two: Dense }

// How one application of a lookup runs: the mask that a glyph must have a
// bit of, the flags of `substitute`, and the count of glyphs before the
// lookup.
struct Apply { mask: i32, opts: i32, base: i32 }

// How a search for the next glyph matches, as in HarfBuzz. A glyph matches
// only when its mask has a bit of `mask` and, when `syllable` is not 0, it
// is in that syllable. A default ignorable glyph that does not match is
// skipped. A ZWNJ is skipped only with `zwnj`, and a ZWJ only with `zwj`.
struct Matcher { mask: i32, syllable: i32, zwnj: bool, zwj: bool }

// A sequence of `n` values of 16 bits at `at`. A value of `kind` 0 is a
// glyph, of 1 a class of the class definition at `table`, and of 2 the
// offset of a coverage table from `table`.
struct Seq { kind: i32, table: i32, at: i32, n: i32 }

// The most glyphs that a run can grow to.
const MAX_GLYPHS: i32 = 65536;

// The limits of a run of n glyphs, as HarfBuzz sets them for a buffer: it can
// grow to 64 glyphs for each glyph, and its lookups can make 1024 attempts for
// each glyph, each with a floor of 16384.
const LEN_FACTOR: i32 = 64;

const OPS_FACTOR: i32 = 1024;

const MIN_LIMIT: i32 = 16384;

// An attempt at one glyph takes one more attempt from the budget for each
// this many subtables that it examines. A lookup can declare 65535 subtables,
// and without this each attempt could examine each of them for nothing.
const SUBTABLES_PER_ATTEMPT: i32 = 64;

function tag_is(b: [u8], at: i32, tag: string): bool {
  tag.len() == 4 && u8_at(b, at) == tag[0] as i32 && u8_at(b, at + 1) == tag[1] as i32 && u8_at(b, at + 2) == tag[2] as i32 && u8_at(b, at + 3) == tag[3] as i32
}

// The default language system of the script `script` in the script list
// at `scripts`. A script that the font does not have takes "DFLT", then
// "dflt", then "latn". It is -1 when there is none.
function lang_sys(b: [u8], scripts: i32, script: string): i32 {
  for tag in [script, "DFLT", "dflt", "latn"] {
    for i in 0..u16_at(b, scripts) {
      let r = scripts + 2 + 6 * i;
      if tag_is(b, r, tag) {
        let s = scripts + u16_at(b, r + 4);
        let d = u16_at(b, s);
        return if d == 0 { -1 } else { s + d };
      }
    }
  }
  -1
}

// A run of the glyphs `glyphs`, with the clusters `clusters` and the masks
// `masks`, before any lookup.
pub function run_of(glyphs: i32[], clusters: i32[], masks: i32[]): Run {
  let none: i32[] = [];
  let zeros = __alloc_i32(glyphs.len());
  let n = glyphs.len().min(MAX_GLYPHS);
  Run { glyphs: glyphs, clusters: clusters, masks: masks, ligs: zeros, props: zeros, vars: zeros, serial: 0, pos: Positions { advances: none, dx: none, dy: none, chain: none, attach: none, rtl: false, down: false }, max_len: (n * LEN_FACTOR).max(MIN_LIMIT).min(MAX_GLYPHS), ops: (n * OPS_FACTOR).max(MIN_LIMIT) }
}

// The GSUB lookups of the feature `feature` for the script `script`, in
// the order of their indices, each one time.
pub function (f: Font) feature_lookups(script: string, feature: string): i32[] {
  layout_lookups(f.data, f.gsub, script, feature)
}

// The GSUB lookups of the first feature with the tag `feature`, of all of
// the scripts of the font.
pub function (f: Font) feature_lookups_anywhere(feature: string): i32[] {
  let (b, t) = (f.data, f.gsub);
  let features = t + u16_at(b, t + 6);
  for k in 0..if t < 0 { 0 } else { u16_at(b, features) } {
    let r = features + 2 + 6 * k;
    if tag_is(b, r, feature) {
      return listed_lookups(b, [features + u16_at(b, r + 4)]);
    }
  }
  []
}

// The GPOS lookups of the feature `feature` for the script `script`, as
// `feature_lookups` gives those of GSUB.
pub function (f: Font) position_lookups(script: string, feature: string): i32[] {
  layout_lookups(f.data, f.gpos, script, feature)
}

// Whether the GSUB table, or the GPOS table with `gpos`, has the script
// `script`.
pub function (f: Font) has_script(script: string, gpos: bool): bool {
  let b = f.data;
  let t = if gpos { f.gpos } else { f.gsub };
  if t < 0 {
    return false;
  }
  let scripts = t + u16_at(b, t + 4);
  for i in 0..u16_at(b, scripts) {
    if tag_is(b, scripts + 2 + 6 * i, script) {
      return true;
    }
  }
  false
}

// Whether the GSUB or the GPOS table has the feature `feature` for the
// script `script`, with lookups or without.
pub function (f: Font) has_feature(script: string, feature: string): bool {
  feature_tables(f.data, f.gsub, script, feature).len() > 0 || feature_tables(f.data, f.gpos, script, feature).len() > 0
}

// Whether the GPOS table has the feature `feature` for the script
// `script`, with lookups or without.
pub function (f: Font) has_position_feature(script: string, feature: string): bool {
  feature_tables(f.data, f.gpos, script, feature).len() > 0
}

// The lookups of the feature `feature` for the script `script` in the GSUB
// or GPOS table at `t`.
function layout_lookups(b: [u8], t: i32, script: string, feature: string): i32[] {
  listed_lookups(b, feature_tables(b, t, script, feature))
}

// The lookups of the feature tables at `tables`, in the order of their
// indices, each one time.
function listed_lookups(b: [u8], tables: i32[]): i32[] {
  let all: i32[] = [];
  for ft in tables {
    for k in 0..u16_at(b, ft + 2) {
      all = all.append(u16_at(b, ft + 4 + 2 * k));
    }
  }
  let out: i32[] = [];
  for li in cmp.sort(all) {
    if out.len() == 0 || out[out.len() - 1] != li {
      out = out.append(li);
    }
  }
  out
}

// The offsets of the feature tables of `feature` for the script `script` in
// the GSUB or GPOS table at `t`: the required feature, and the first optional
// feature, when each has the tag `feature`. HarfBuzz also reads only the
// first optional feature with the tag.
function feature_tables(b: [u8], t: i32, script: string, feature: string): i32[] {
  let out: i32[] = [];
  let ls = if t < 0 { -1 } else { lang_sys(b, t + u16_at(b, t + 4), script) };
  if ls < 0 {
    return out;
  }
  let features = t + u16_at(b, t + 6);
  let count = u16_at(b, features);
  // The required feature precedes the count and the optional feature indices.
  for k in 0..1 + u16_at(b, ls + 4) {
    let at = if k == 0 { ls + 2 } else { ls + 4 + 2 * k };
    let fi = u16_at(b, at);
    let r = features + 2 + 6 * fi;
    if fi < count && tag_is(b, r, feature) {
      out = out.append(features + u16_at(b, r + 4));
      if k > 0 {
        return out;
      }
    }
  }
  out
}

// Whether a GSUB lookup of the feature `feature` for the script `script`
// applies to the glyphs `gs` as one input, with no glyphs skipped. With
// `zero_context` a chain context with glyphs before or after its input does
// not apply.
pub function (f: Font) would_substitute(script: string, feature: string, gs: i32[], zero_context: bool): bool {
  would_substitute_lookups(f.prepared_substitutions(script, feature), gs, zero_context)
}

// A prepared lookup for each GSUB lookup of the feature `feature` for the
// script `script`.
pub function (f: Font) prepared_substitutions(script: string, feature: string): PreparedLookup[] {
  f.prepare_lookups(f.feature_lookups(script, feature), false)
}

// Whether one of the prepared GSUB lookups `ps` applies to the glyphs `gs`,
// as `would_substitute` tells it.
pub function would_substitute_lookups(ps: PreparedLookup[], gs: i32[], zero_context: bool): bool {
  if gs.len() == 0 {
    return false;
  }
  let g = gs[0];
  for p in ps {
    let ds = p.digests;
    if !digest_has(ds, 0, g) {
      continue;
    }
    let subs = p.lookup.subs;
    for s in 0..subs.len() {
      if digest_has(ds, 3 + 3 * s, g) && would_apply(p.font.data, p.lookup, subs[s], gs, zero_context) {
        return true;
      }
    }
  }
  false
}

// Whether the GSUB subtable `sub` of `l` applies to the glyphs `gs`.
function would_apply(b: [u8], l: Lookup, sub: Subtable, gs: i32[], zero_context: bool): bool {
  let (st, kind) = (sub.at, sub.kind);
  let cov = covered_index(b, l.dense, sub, gs[0]);
  if cov < 0 {
    return false;
  }
  if kind == 5 || kind == 6 {
    return context_would_apply(b, st, kind, cov, gs, zero_context);
  }
  if kind == 4 {
    return ligature_would_apply(b, st, cov, gs);
  }
  gs.len() == 1 && kind >= 1 && kind <= 8
}

// Whether a ligature of the set `cov` of the subtable `st` has the parts
// `gs`.
function ligature_would_apply(b: [u8], st: i32, cov: i32, gs: i32[]): bool {
  if cov >= u16_at(b, st + 4) {
    return false;
  }
  let set = st + u16_at(b, st + 6 + 2 * cov);
  for k in 0..u16_at(b, set) {
    let lig = set + u16_at(b, set + 2 + 2 * k);
    if u16_at(b, lig + 2) == gs.len() && seq_matches(b, Seq { kind: 0, table: 0, at: lig + 4, n: gs.len() - 1 }, gs, 1) {
      return true;
    }
  }
  false
}

// Whether a rule of the context subtable `st` has the input `gs`.
function context_would_apply(b: [u8], st: i32, kind: i32, cov: i32, gs: i32[], zero_context: bool): bool {
  let format = u16_at(b, st);
  let set = rule_set(b, st, kind, cov, gs[0], format);
  let chain = kind - 5;
  for k in 0..rule_count(b, set, format) {
    let at = rule_at(b, st, set, format, k);
    let nb = chain * u16_at(b, at);
    let input_count = at + chain * (2 + 2 * nb);
    let n = u16_at(b, input_count) - 1;
    let first = input_count + first_input(chain, format);
    let bare = nb + chain * u16_at(b, first + 2 * n) == 0;
    if (bare || !zero_context) && n + 1 == gs.len() && seq_matches(b, Seq { kind: (format - 1).min(2), table: rule_table(b, st, format, 4 + 2 * chain), at: first, n: n }, gs, 1) {
      return true;
    }
  }
  false
}

// Whether the glyphs of `gs` from `from` are the values of `s`.
function seq_matches(b: [u8], s: Seq, gs: i32[], from: i32): bool {
  for k in from..gs.len() {
    if !seq_has(b, s, k - from, gs[k]) {
      return false;
    }
  }
  true
}

// The lookup `li` of the GSUB or GPOS table at `t`.
function lookup_of(f: Font, t: i32, gpos: bool, li: i32): Lookup {
  let b = f.data;
  let list = t + u16_at(b, t + 8);
  if t < 0 || li < 0 || li >= u16_at(b, list) {
    return Lookup { kind: 0, flag: 0, at: 0, count: 0, set: -1, table: t, gpos: gpos, subs: [], dense: [], seconds: EACH_GLYPH, products: EACH_GLYPH, marks: NOT_DENSE, only: 0, starts: [] };
  }
  let lk = list + u16_at(b, list + 2 + 2 * li);
  let n = u16_at(b, lk + 4);
  let flag = u16_at(b, lk + 2);
  let set = if (flag & 16) != 0 { mark_set(f, u16_at(b, lk + 6 + 2 * n)) } else { -1 };
  Lookup { kind: u16_at(b, lk), flag: flag, at: lk, count: n, set: set, table: t, gpos: gpos, subs: [], dense: [], seconds: EACH_GLYPH, products: EACH_GLYPH, marks: NOT_DENSE, only: 0, starts: [] }
}

// The offset and the type of subtable `i` of `l`. An extension subtable,
// of type 7 in GSUB and 9 in GPOS, gives the subtable that it holds.
function subtable(b: [u8], l: Lookup, i: i32): (i32, i32) {
  let st = l.at + u16_at(b, l.at + 6 + 2 * i);
  if l.kind == (if l.gpos { 9 } else { 7 }) {
    return (st + u32_at(b, st + 4), u16_at(b, st + 2));
  }
  (st, l.kind)
}

// The GDEF class of glyph `g`: 1 base, 2 ligature, 3 mark, 4 component,
// or 0 when the font gives no class.
pub function (f: Font) glyph_class(g: i32): i32 {
  if g >= 0 && g < f.classes.len() && f.classes[g] < 255u8 {
    return f.classes[g] as i32;
  }
  gdef_class(f, 4, g)
}

// The class of `g` in the class definition at the offset `field` of GDEF.
function gdef_class(f: Font, field: i32, g: i32): i32 {
  let at = gdef_offset(f, field);
  if at == 0 { 0 } else { class_of(f.data, f.gdef + at, g) }
}

function gdef_offset(f: Font, field: i32): i32 {
  if f.gdef < 0 { 0 } else { u16_at(f.data, f.gdef + field) }
}

// The offset of the mark glyph sets of GDEF, or -1.
function mark_sets(f: Font): i32 {
  let b = f.data;
  let at = if f.gdef < 0 || u32_at(b, f.gdef) < 65538 { 0 } else { u16_at(b, f.gdef + 12) };
  if at == 0 { -1 } else { f.gdef + at }
}

// The offset of the coverage of the mark glyph set `set` of GDEF, or -1. A
// lookup whose set is not there does not filter the marks, as in HarfBuzz.
function mark_set(f: Font, set: i32): i32 {
  let sets = mark_sets(f);
  if sets < 0 || set >= u16_at(f.data, sets + 2) {
    return -1;
  }
  sets + u32_at(f.data, sets + 4 + 4 * set)
}

// Whether the GDEF table gives the glyph classes.
pub function (f: Font) has_glyph_classes(): bool {
  gdef_offset(f, 4) != 0
}

// The class of the glyph at `i` of `r`, as `glyph_class` gives it. A font
// with no glyph classes takes the class in the properties of the glyph,
// which the shaper gives and the lookups change as HarfBuzz changes them.
pub function (f: Font) class_at(r: Run, i: i32): i32 {
  let g = r.glyphs[i];
  if g >= 0 && g < f.classes.len() {
    return f.classes[g] as i32;
  }
  let at = gdef_offset(f, 4);
  if at == 0 { r.props[i] >> CLASS_SHIFT & 3 } else { class_of(f.data, f.gdef + at, g) }
}

// `f` with the class of each glyph as `glyph_class` gives it in a table of
// one byte for each glyph, so that `class_at` does not search GDEF. A class
// above 255 becomes 255, which no lookup flag names. A font with no glyph
// classes is unchanged.
pub function (f: Font) with_glyph_classes(): Font {
  let at = gdef_offset(f, 4);
  if at == 0 {
    return f;
  }
  let out = __alloc_u8(f.glyphs.max(0));
  for g in 0..out.len() {
    out = out.with(g, class_of(f.data, f.gdef + at, g).min(255) as u8);
  }
  Font { ...f, classes: out }
}

// The properties `p` with the class `c`.
function with_class(p: i32, c: i32): i32 {
  p & ~(3 << CLASS_SHIFT) | c << CLASS_SHIFT
}

// The right-to-left flag alone does not filter any glyph class.
function filters_classes(l: Lookup): bool {
  (l.flag & ~1) != 0 || l.set >= 0
}

// Whether the flags of `l` make it skip the glyph at `i` of `r`.
function skipped(f: Font, l: Lookup, r: Run, i: i32): bool {
  filters_classes(l) && skipped_class(f, l, r, i)
}

// `skipped_class`, with no call for a glyph that the class table of the font
// tells is not a mark. The flag of the bases is 2 and that of the ligatures
// is 4.
@inline
function skips(f: Font, l: Lookup, r: Run, i: i32): bool {
  let g = r.glyphs[i];
  if g >= 0 && g < f.classes.len() && f.classes[g] < 3u8 {
    return (l.flag & f.classes[g] as i32 << 1) != 0;
  }
  skipped_class(f, l, r, i)
}

function skipped_class(f: Font, l: Lookup, r: Run, i: i32): bool {
  let g = r.glyphs[i];
  let c = f.class_at(r, i);
  if c == 1 && (l.flag & 2) != 0 || c == 2 && (l.flag & 4) != 0 {
    return true;
  }
  if c != 3 {
    return false;
  }
  if (l.flag & 8) != 0 {
    return true;
  }
  if l.marks.count >= 0 {
    return dense_value(l.dense, l.marks, g) == 0;
  }
  if l.set >= 0 {
    return coverage(f.data, l.set, g) < 0;
  }
  let kind = l.flag >> 8;
  kind != 0 && gdef_class(f, 10, g) != kind
}

// The matcher of the input of `l` from the glyph at `i`, with the mask
// and the flags of `a`.
function input_matcher(r: Run, l: Lookup, a: Apply, i: i32): Matcher {
  Matcher { mask: a.mask, syllable: syllable_at(r, l, a, i), zwnj: l.gpos, zwj: (a.opts & MANUAL_ZWJ) == 0 }
}

// The matcher of the glyphs before or after the input of `l` at `i`. They
// stay in the syllable of `i` only with `same_syllable`.
function context_matcher(r: Run, l: Lookup, a: Apply, i: i32, same_syllable: bool): Matcher {
  let syllable = if same_syllable { syllable_at(r, l, a, i) } else { 0 };
  Matcher { mask: -1, syllable: syllable, zwnj: l.gpos || (a.opts & MANUAL_ZWNJ) == 0, zwj: true }
}

// The syllable that a GSUB lookup with PER_SYLLABLE keeps to at `i`, or 0.
function syllable_at(r: Run, l: Lookup, a: Apply, i: i32): i32 {
  if !l.gpos && (a.opts & PER_SYLLABLE) != 0 { r.props[i] >> SYLLABLE_SHIFT } else { 0 }
}

// The index of the glyph after `i` in the direction `step` that `m` takes,
// or -1. With `k` from 0, the glyph must be the value `k` of `s`. With `k`
// of -1, any glyph that is not skipped matches.
function next_match(f: Font, r: Run, l: Lookup, m: Matcher, i: i32, step: i32, s: Seq, k: i32): i32 {
  let j = i + step;
  while j >= 0 && j < r.glyphs.len() {
    let t = match_at(f, r, l, m, j, s, k);
    if t != 0 {
      return if t > 0 { j } else { -1 };
    }
    j += step;
  }
  -1
}

// What `m` makes of the glyph at `j`, as `next_match` asks it: 1 when the
// glyph matches, 0 when the search skips it, and -1 when it stops the
// search.
function match_at(f: Font, r: Run, l: Lookup, m: Matcher, j: i32, s: Seq, k: i32): i32 {
  if skipped(f, l, r, j) {
    return 0;
  }
  let p = r.props[j];
  let maybe = may_skip(p, m, l.gpos);
  let counts = (r.masks[j] & m.mask) != 0 && (m.syllable == 0 || p >> SYLLABLE_SHIFT == m.syllable);
  if counts && (if k < 0 { !maybe } else { seq_has(f.data, s, k, r.glyphs[j]) }) {
    return 1;
  }
  if maybe { 0 } else { -1 }
}

// Whether a glyph with the properties `p` is default ignorable. As in
// HarfBuzz, a glyph that a GSUB lookup substituted is not.
pub function is_ignorable(p: i32): bool {
  (p & IGNORABLE) != 0 && (p & SUBSTITUTED) == 0
}

// Whether a glyph with the properties `p` is a default ignorable glyph that
// the search can skip.
function may_skip(p: i32, m: Matcher, gpos: bool): bool {
  is_ignorable(p) && (m.zwnj || (p & ZWNJ) == 0) && (m.zwj || (p & ZWJ) == 0) && (gpos || (p & HIDDEN) == 0)
}

// The index of the glyph after `i` in the direction `step` that `m` takes
// with any value, or -1.
function next_any(f: Font, r: Run, l: Lookup, m: Matcher, i: i32, step: i32): i32 {
  next_match(f, r, l, m, i, step, Seq { kind: 0, table: 0, at: 0, n: 0 }, -1)
}

// The index after `i` when no matcher of `l` can skip that glyph, else -1.
@inline
function plain_next(r: Run, l: Lookup, i: i32): i32 {
  let j = i + 1;
  if j < r.glyphs.len() && !filters_classes(l) && (r.props[j] & IGNORABLE) == 0 { j } else { -1 }
}

function seq_has(b: [u8], s: Seq, k: i32, g: i32): bool {
  let v = u16_at(b, s.at + 2 * k);
  if s.kind == 0 {
    return v == g;
  }
  if s.kind == 1 {
    return class_of(b, s.table, g) == v;
  }
  coverage(b, s.table + v, g) >= 0
}

// The position of the last input glyph when the input matches `s` from the
// glyph at `i`, or -1. The glyph at `i` matched already, and `s` holds the
// glyphs after it. As in HarfBuzz, the input does not join marks on
// different parts of an earlier ligature.
function input_end(f: Font, r: Run, l: Lookup, a: Apply, i: i32, s: Seq): i32 {
  let m = input_matcher(r, l, a, i);
  let j = i;
  let base = 0;
  for k in 0..s.n {
    j = next_match(f, r, l, m, j, 1, s, k);
    if j < 0 {
      return -1;
    }
    let (fits, b) = same_ligature(f, r, l, i, j, base);
    if !fits {
      return -1;
    }
    base = b;
  }
  j
}

// The positions of the input glyphs of an input that `input_end` matched.
function input_positions(f: Font, r: Run, l: Lookup, a: Apply, i: i32, s: Seq): i32[] {
  let m = input_matcher(r, l, a, i);
  let out = [i];
  let j = i;
  for k in 0..s.n {
    j = next_match(f, r, l, m, j, 1, s, k);
    out = out.append(j);
  }
  out
}

// Whether the glyph at `j` can be in one input with the glyph at `i`, as
// match_input of HarfBuzz tells it, and what is known of the ligature base:
// 0 when it is not checked, 1 when it cannot be skipped, and 2 when the
// flags of `l` skip it. When `i` is on a part of a ligature, `j` must be on
// the same part, unless the flags skip the base of the ligature. Else `j`
// must not be on a part of another ligature.
function same_ligature(f: Font, r: Run, l: Lookup, i: i32, j: i32, base0: i32): (bool, i32) {
  let (first_id, first_part) = (lig_id(r.ligs[i]), lig_part(r.ligs[i]));
  let (this_id, this_part) = (lig_id(r.ligs[j]), lig_part(r.ligs[j]));
  if first_id == 0 || first_part == 0 {
    return (this_id == 0 || this_part == 0 || this_id == first_id, base0);
  }
  if first_id == this_id && first_part == this_part {
    return (true, base0);
  }
  let base = if base0 == 0 { ligature_base(f, r, l, i, first_id) } else { base0 };
  (base == 2, base)
}

// 2 when a glyph before `i` that is the base of the ligature `id` is
// skipped by the flags of `l`, else 1.
function ligature_base(f: Font, r: Run, l: Lookup, i: i32, id: i32): i32 {
  let k = i;
  while k > 0 && lig_id(r.ligs[k - 1]) == id {
    k -= 1;
    if lig_part(r.ligs[k]) == 0 {
      return if skipped(f, l, r, k) { 2 } else { 1 };
    }
  }
  1
}

// Whether the glyphs from `i` in the direction `step` match `s`. With
// `same_syllable` they must be in the syllable of `i`.
function matched_context(f: Font, r: Run, l: Lookup, a: Apply, i: i32, s: Seq, step: i32, same_syllable: bool): bool {
  let m = context_matcher(r, l, a, i, same_syllable);
  let j = i;
  for k in 0..s.n {
    j = next_match(f, r, l, m, j, step, s, k);
    if j < 0 {
      return false;
    }
  }
  true
}

// `l` applied to the glyph at `i` of `r`, and the index of the glyph to
// try next, or -1 when no subtable applies. Each lookup that a context
// applies takes one from `budget`, and so does each SUBTABLES_PER_ATTEMPT
// subtables that the attempt examines. The budget that is left comes last.
function applied(f: Font, own r: Run, l: Lookup, i: i32, a: Apply, budget: i32, digests: [u64]): (Run, i32, i32) {
  let b = f.data;
  for s in 0..l.count {
    if s / SUBTABLES_PER_ATTEMPT > budget {
      return (r, -1, 0);
    }
    if !digest_has(digests, 3 + 3 * s, r.glyphs[i]) {
      continue;
    }
    let prepared = l.subs.len() > 0;
    let (st, kind) = if prepared { (l.subs[s].at, l.subs[s].kind) } else { subtable(b, l, s) };
    let ctx = context_kind(l, kind);
    let cov = if prepared { covered_index(b, l.dense, l.subs[s], r.glyphs[i]) } else { first_coverage(b, st, ctx, r.glyphs[i]) };
    if cov < 0 {
      continue;
    }
    if ctx != 0 {
      let (next, at, left) = contextual(f, r, l, st, ctx, cov, i, a, budget);
      if at >= 0 {
        return (next, at, left - s / SUBTABLES_PER_ATTEMPT);
      }
      r = next;
      continue;
    }
    let (next, at) = if l.gpos { positioned(f, r, l, st, kind, cov, i, a) } else { substituted(f, r, l, st, kind, cov, i, a) };
    if at >= 0 {
      return (next, at, budget - s / SUBTABLES_PER_ATTEMPT);
    }
    r = next;
  }
  (r, -1, budget - l.count / SUBTABLES_PER_ATTEMPT)
}

// The type of a context subtable as GSUB numbers it, 5 or 6, or 0 for a
// subtable that is not a context. In GPOS a context has the type 7 or 8.
function context_kind(l: Lookup, kind: i32): i32 {
  let k = if l.gpos { kind - 2 } else { kind };
  if k == 5 || k == 6 { k } else { 0 }
}

// Format 3 stores one coverage per input glyph. In a chaining context the
// backtrack offsets precede the input count and its coverage offsets.
function first_coverage_table(b: [u8], st: i32, kind: i32): Option[i32] {
  if (kind == 5 || kind == 6) && u16_at(b, st) == 3 {
    let count_at = if kind == 5 { st + 2 } else { st + 4 + 2 * u16_at(b, st + 2) };
    if u16_at(b, count_at) == 0 {
      return None;
    }
    let first = if kind == 5 { st + 6 } else { count_at + 2 };
    return Some(st + u16_at(b, first));
  }
  Some(st + u16_at(b, st + 2))
}

function first_coverage(b: [u8], st: i32, kind: i32, g: i32): i32 {
  let Some(table) = first_coverage_table(b, st, kind) else {
    return -1;
  };
  coverage(b, table, g)
}

// `r` after the subtable `st` of type 1 to 4 at the glyph at `i`, and the
// index of the glyph to try next, or -1 when the subtable does not apply.
function substituted(f: Font, own r: Run, l: Lookup, st: i32, kind: i32, cov: i32, i: i32, a: Apply): (Run, i32) {
  let (to, used) = substitution(f, r, l, st, kind, cov, i, a);
  if used == 0 {
    return (r, -1);
  }
  if kind == 4 {
    let run = ligated(f, r, to, u16_at(f.data, used));
    let next = to[to.len() - 1] + 1;
    return if l.only == 4 { (run, next) } else { (without_joined(run), next + 1 - to.len()) };
  }
  if to.len() == 0 {
    return (deleted(r, i), i);
  }
  if r.glyphs.len() + to.len() > r.max_len {
    return (r, -1);
  }
  // A ligature that splits into more glyphs gives bases, as in HarfBuzz.
  let split = to.len() > 1 && f.class_at(r, i) == 2;
  let from = if split { Run { ...r, props: r.props.with(i, with_class(r.props[i], 1)) } } else { r };
  (replaced(from, i, to, to.len() > 1), i + to.len())
}

// What the subtable `st` of type 1 to 4 gives at the glyph at `i`, whose
// coverage index is `cov`. Types 1 to 3 give the new glyphs and 1. Type 4
// gives the positions of the parts of the ligature and the offset of the
// ligature. It gives 0 when the subtable does not apply.
function substitution(f: Font, r: Run, l: Lookup, st: i32, kind: i32, cov: i32, i: i32, a: Apply): (i32[], i32) {
  let b = f.data;
  let g = r.glyphs[i];
  let format = u16_at(b, st);
  let none: i32[] = [];
  if kind == 1 && format == 1 {
    return ([g + i16_at(b, st + 4) & 65535], 1);
  }
  if kind < 1 || kind > 4 || cov >= u16_at(b, st + 4) {
    return (none, 0);
  }
  let at = st + u16_at(b, st + 6 + 2 * cov);
  if kind == 1 {
    return ([u16_at(b, st + 6 + 2 * cov)], 1);
  }
  if kind == 2 {
    // A sequence that the run has no room for does not apply. Its glyphs
    // are not read: a font can give 65535 of them for each glyph of the run.
    if r.glyphs.len() + u16_at(b, at) > r.max_len {
      return (none, 0);
    }
    return (values(b, at), 1);
  }
  if kind == 4 {
    return ligature_parts(f, r, l, at, i, a);
  }
  if u16_at(b, at) > 0 { ([u16_at(b, at + 2)], 1) } else { (none, 0) }
}

// The values of 16 bits after their count at `at`.
function values(b: [u8], at: i32): i32[] {
  let out: i32[] = [];
  for k in 0..u16_at(b, at) {
    out = out.append(u16_at(b, at + 2 + 2 * k));
  }
  out
}

// The positions of the parts of the first ligature of the set at `at`
// that matches from the glyph at `i`, and the offset of that ligature.
function ligature_parts(f: Font, r: Run, l: Lookup, at: i32, i: i32, a: Apply): (i32[], i32) {
  let b = f.data;
  let j = plain_next(r, l, i);
  for k in 0..u16_at(b, at) {
    let lig = at + u16_at(b, at + 2 + 2 * k);
    if j >= 0 && u16_at(b, lig + 2) > 1 && u16_at(b, lig + 4) != r.glyphs[j] {
      continue;
    }
    let parts = Seq { kind: 0, table: 0, at: lig + 4, n: u16_at(b, lig + 2) - 1 };
    if input_end(f, r, l, a, i, parts) >= 0 {
      return (input_positions(f, r, l, a, i, parts), lig);
    }
  }
  let none: i32[] = [];
  (none, 0)
}

// `r` with the glyph at `i` replaced with `to`. The new glyphs take the
// cluster, the mask, the values and the ligature of the glyph at `i`, and
// they are SUBSTITUTED. With `multiplied`, they are MULTIPLIED too, and
// each one is a part of the glyph when the glyph is not in a ligature.
function replaced(own r: Run, i: i32, to: i32[], multiplied: bool): Run {
  let parts = multiplied && lig_id(r.ligs[i]) == 0;
  let prop = r.props[i] | SUBSTITUTED | (if multiplied { MULTIPLIED } else { 0 });
  let run = if to.len() == 1 { r } else { resized(r, i, to.len()) };
  for k in 0..to.len() {
    run = Run { ...run, glyphs: run.glyphs.with(i + k, to[k]), props: run.props.with(i + k, prop), ligs: if parts { run.ligs.with(i + k, k & 15) } else { run.ligs } };
  }
  run
}

// `r` with `n` copies of the glyph at `i` in its place.
function resized(own r: Run, i: i32, n: i32): Run {
  Run { ...r, glyphs: with_copies(r.glyphs, i, n), clusters: with_copies(r.clusters, i, n), masks: with_copies(r.masks, i, n), ligs: with_copies(r.ligs, i, n), props: with_copies(r.props, i, n), vars: with_copies(r.vars, i, n) }
}

// `xs` with `n` copies of the number at `i` in its place.
function with_copies(own xs: i32[], i: i32, n: i32): i32[] {
  let x = xs[i];
  let len = xs.len();
  if n == 0 {
    for k in i + 1..len {
      xs = xs.with(k - 1, xs[k]);
    }
    return xs.take(len - 1);
  }
  for _ in 1..n {
    xs = xs.append(x);
  }
  let k = len - 1;
  while k > i {
    xs = xs.with(k + n - 1, xs[k]);
    k -= 1;
  }
  for m in 0..n {
    xs = xs.with(i + m, x);
  }
  xs
}

// The ligature id, the part and the count of parts of the ligature value
// `p` of a glyph, as HarfBuzz reads them. A glyph that is not a ligature
// has one part.
pub function lig_id(p: i32): i32 {
  p >> 5
}

// The component of a ligature that a glyph with the ligature value `p` is
// on, from 1, or 0.
pub function lig_part(p: i32): i32 {
  if (p & 16) != 0 { 0 } else { p & 15 }
}

// The count of parts of the glyph at `q` of `r`.
pub function lig_parts(f: Font, r: Run, q: i32): i32 {
  let p = r.ligs[q];
  if f.class_at(r, q) == 2 && (p & 16) != 0 { p & 15 } else { 1 }
}

// The count of parts that the glyph at `q` of `r` adds to a ligature after
// its first glyph. As in HarfBuzz, a later part of a multiple substitution
// adds none: it is on the part of the first one.
function parts_in_ligature(f: Font, r: Run, q: i32): i32 {
  if (r.props[q] & MULTIPLIED) != 0 && lig_part(r.ligs[q]) != 0 { 0 } else { lig_parts(f, r, q) }
}

// `r` with no glyph at `i`. When no glyph next to it has its cluster, the
// cluster moves as HarfBuzz moves it: to the glyphs before it that have a
// later cluster, or at the start, to the glyphs after it.
function deleted(own r: Run, i: i32): Run {
  let cl = r.clusters[i];
  let out = replaced(r, i, [], false);
  if out.glyphs.len() == 0 {
    return out;
  }
  let at = if i > 0 { i - 1 } else { 0 };
  let old = out.clusters[at];
  let shared = old == cl || i > 0 && i < out.glyphs.len() && out.clusters[i] == cl;
  if shared || i > 0 && cl >= old {
    return out;
  }
  let step = if i > 0 { -1 } else { 1 };
  Run { ...out, clusters: merged(out.clusters, at, step, old, cl.min(old)) }
}

// `cs` with the cluster `cl` in place of `old`, from `at` in the
// direction `step` while the clusters are `old`.
function merged(cs: i32[], at: i32, step: i32, old: i32, cl: i32): i32[] {
  let out = cs;
  let j = at;
  while j >= 0 && j < out.len() && out[j] == old {
    out = out.with(j, cl);
    j += step;
  }
  out
}

// The glyph in the place of a part of a ligature after the first part, until
// `without_joined` takes it out of the run.
const JOINED: i32 = -1;

// `r` with the glyphs at the positions `ps` made one ligature, from the
// ligature table at `lig`. The glyph of the ligature takes the place of the
// first part, and JOINED takes the place of each other part. The glyphs that
// the lookup skipped between them then come after the ligature. The clusters
// merge as `merged_clusters` merges them. The ligature values change as
// HarfBuzz changes them.
function ligated(f: Font, own r: Run, ps: i32[], lig: i32): Run {
  let first = ps[0];
  let old = r.serial;
  let run = with_ligature_values(f, r, ps);
  let prop = lig_class((run.props[first] | SUBSTITUTED | LIGATED) & ~MULTIPLIED, run.serial != old);
  run = Run { ...run, glyphs: run.glyphs.with(first, lig), props: run.props.with(first, prop), clusters: clusters_merged(run.clusters, first, ps[ps.len() - 1] + 1) };
  for k in 1..ps.len() {
    run = Run { ...run, glyphs: run.glyphs.with(ps[k], JOINED) };
  }
  run
}

// `r` with no JOINED glyphs.
function without_joined(own r: Run): Run {
  let gs = r.glyphs;
  let n = 0;
  while n < gs.len() && gs[n] != JOINED {
    n += 1;
  }
  Run { ...r, glyphs: gs.filter((g: i32): bool => g != JOINED), clusters: kept(r.clusters, gs, n), masks: kept(r.masks, gs, n), ligs: kept(r.ligs, gs, n), props: kept(r.props, gs, n), vars: kept(r.vars, gs, n) }
}

// The numbers of `xs` whose glyph in `gs` is not JOINED. The first such glyph
// is at `n`.
function kept(own xs: i32[], gs: i32[], n: i32): i32[] {
  for i in n + 1..gs.len() {
    if gs[i] != JOINED {
      xs = xs.with(n, xs[i]);
      n += 1;
    }
  }
  xs.truncate(n)
}

// `cs` with the clusters from `start` to `end` merged, as the
// merge_clusters of HarfBuzz merges them when a lookup ligates: each takes
// the least of them. The merge goes on over the glyphs after `end` that
// have the cluster of the last one, and over those before `start` that
// have the cluster of the first one, when that cluster changes.
pub function merged_clusters(cs: i32[], start: i32, end: i32): i32[] {
  clusters_merged(cs.take(cs.len()), start, end)
}

function clusters_merged(own cs: i32[], start: i32, end: i32): i32[] {
  let cl = cs[start];
  for j in start + 1..end {
    cl = cl.min(cs[j]);
  }
  let (a, b) = (start, end);
  if cl != cs[b - 1] {
    while b < cs.len() && cs[b - 1] == cs[b] {
      b += 1;
    }
  }
  if cl != cs[a] {
    while a > 0 && cs[a - 1] == cs[start] {
      a -= 1;
    }
  }
  for j in a..b {
    cs = cs.with(j, cl);
  }
  cs
}

// `r` with the serial and the ligature values that it has after the glyphs
// at `ps` become a ligature. A base or a mark with marks after it is not a ligature
// to HarfBuzz, and takes no new id.
function with_ligature_values(f: Font, own r: Run, ps: i32[]): Run {
  let marks = true;
  for k in 1..ps.len() {
    marks = marks && f.class_at(r, ps[k]) == 3;
  }
  let c0 = f.class_at(r, ps[0]);
  let is_lig = !marks || c0 != 1 && c0 != 3;
  let serial = if is_lig { next_serial(r.serial) } else { r.serial };
  with_parts(f, Run { ...r, serial: serial }, ps, if is_lig { serial & 7 } else { 0 }, marks && c0 == 3)
}

// The properties `p` of a new ligature glyph. A glyph that is not a base or
// a mark with marks after it takes the class of a ligature.
function lig_class(p: i32, is_lig: bool): i32 {
  if is_lig { with_class(p, 2) } else { p }
}

// The serial after `serial` that gives a ligature id from 1 to 7.
function next_serial(serial: i32): i32 {
  let s = serial + 1;
  if (s & 7) == 0 { s + 1 } else { s }
}

// `r` with the ligature values that it has when the glyphs at `ps` become
// the ligature `id`, or 0 when they are a base and its marks. A skipped mark
// between two parts takes the part before it, and so do the marks after the
// last part.
function with_parts(f: Font, own r: Run, ps: i32[], id: i32, mark_lig: bool): Run {
  let run = r;
  let last_n = lig_parts(f, run, ps[0]);
  let total = last_n;
  for k in 1..ps.len() {
    total += parts_in_ligature(f, run, ps[k]);
  }
  if id != 0 {
    run = with_lig(run, ps[0], id << 5 | 16 | total & 15);
  }
  let so_far = last_n;
  for k in 1..ps.len() {
    for j in ps[k - 1] + 1..ps[k] {
      let c = lig_part(run.ligs[j]);
      let cur = if c == 0 { last_n } else { c };
      if id != 0 {
        run = with_lig(run, j, id << 5 | so_far - last_n + cur.min(last_n) & 15);
      }
    }
    last_n = parts_in_ligature(f, run, ps[k]);
    so_far += last_n;
  }
  let last = ps[ps.len() - 1];
  let last_id = lig_id(run.ligs[last]);
  if mark_lig || last_id == 0 { run } else { with_marks_after(run, last + 1, last_id, id << 5, so_far - last_n, last_n) }
}

// `r` with the marks from `j` that belong to the ligature `old` moved to the
// ligature value `id`. They come after `before` parts, and the glyph before
// them has `n` parts.
function with_marks_after(own r: Run, j: i32, old: i32, id: i32, before: i32, n: i32): Run {
  while j < r.ligs.len() && lig_id(r.ligs[j]) == old && lig_part(r.ligs[j]) != 0 {
    let part = before + lig_part(r.ligs[j]).min(n);
    r = with_lig(r, j, id | part & 15);
    j += 1;
  }
  r
}

// `r` with the ligature value `v` at `i`.
@inline
function with_lig(own r: Run, i: i32, v: i32): Run {
  Run { ...r, ligs: r.ligs.with(i, v) }
}

// `r` after the first rule of the context subtable at `st` that matches at
// `i`, and the index of the glyph after its input, or -1. It reads each part
// of a rule only when the parts before it match. `chain` is 1 in a chaining
// context, of `kind` 6, and 0 in a context, which has its input only.
function contextual(f: Font, own r: Run, l: Lookup, st: i32, kind: i32, cov: i32, i: i32, a: Apply, budget: i32): (Run, i32, i32) {
  let b = f.data;
  let format = u16_at(b, st);
  let set = rule_set(b, st, kind, cov, r.glyphs[i], format);
  let chain = kind - 5;
  let values = (format - 1).min(2);
  let first = first_input(chain, format);
  // Each part of a rule needs one glyph for each of its values.
  let after = r.glyphs.len() - 1 - i;
  for k in 0..rule_count(b, set, format) {
    let at = rule_at(b, st, set, format, k);
    let nb = chain * u16_at(b, at);
    let input_count = at + chain * (2 + 2 * nb);
    let n = u16_at(b, input_count) - 1;
    // A chaining context has the count of the glyphs after the input here.
    // A context has its lookup records here.
    let end = input_count + first + 2 * n;
    let na = chain * u16_at(b, end);
    // HarfBuzz keeps the glyphs before the input in the syllable only while
    // the lookup has not changed the count of glyphs, and the glyphs after
    // it only after an input of one glyph.
    if nb > i || n + na > after || nb > 0 && !matched_context(f, r, l, a, i, Seq { kind: values, table: rule_table(b, st, format, 4), at: at + 2, n: nb }, -1, r.glyphs.len() == a.base) {
      continue;
    }
    let ahead = Seq { kind: values, table: rule_table(b, st, format, 8), at: end + 2, n: na };
    // An input of one glyph is the glyph at `i`, so the glyphs after it can
    // refuse the rule before the input makes its list of positions.
    if n == 0 && na > 0 && !matched_context(f, r, l, a, i, ahead, 1, true) {
      continue;
    }
    let input = Seq { kind: values, table: rule_table(b, st, format, 4 + 2 * chain), at: input_count + first, n: n };
    let last = input_end(f, r, l, a, i, input);
    if last < 0 || n > 0 && na > 0 && !matched_context(f, r, l, a, last, ahead, 1, false) {
      continue;
    }
    let ps = input_positions(f, r, l, a, i, input);
    let records = end + chain * (4 + 2 * na);
    return records_applied(f, r, l, ps, records, u16_at(b, if chain == 1 { records - 2 } else { at + 2 }), a, budget);
  }
  (r, -1, budget)
}

// The rule-set offset for glyph g in context formats 1 and 2, or zero
// when absent. Format 3 stores its single rule directly in the subtable.
function rule_set(b: [u8], st: i32, kind: i32, cov: i32, g: i32, format: i32): i32 {
  let sets = st + 6;
  let index = cov;
  if format == 2 {
    let input = if kind == 5 { st + 4 } else { st + 6 };
    index = class_of(b, st + u16_at(b, input), g);
    sets += if kind == 5 { 2 } else { 6 };
  } else if format != 1 {
    return 0;
  }
  if index >= u16_at(b, sets - 2) {
    return 0;
  }
  let offset = u16_at(b, sets + 2 * index);
  if offset == 0 { 0 } else { st + offset }
}

function rule_count(b: [u8], set: i32, format: i32): i32 {
  if format == 3 {
    return 1;
  }
  if set == 0 { 0 } else { u16_at(b, set) }
}

// The offset of the first count of rule `k` of the set at `set`. A subtable
// of format 3 is its one rule.
function rule_at(b: [u8], st: i32, set: i32, format: i32, k: i32): i32 {
  if format == 3 { st + 2 } else { set + u16_at(b, set + 2 + 2 * k) }
}

// How far the first input value of a rule is after the count of its input.
// A context has the count of its lookup records between them. Format 3 has
// the coverage of the first glyph, which matched already.
function first_input(chain: i32, format: i32): i32 {
  4 - 2 * chain + (if format == 3 { 2 } else { 0 })
}

// The table that the values of a rule of the subtable `st` refer to: the
// class definition whose offset is at `field` in format 2, and the subtable
// in format 3.
function rule_table(b: [u8], st: i32, format: i32, field: i32): i32 {
  if format == 2 { st + u16_at(b, st + field) } else if format == 3 { st } else { 0 }
}

// `r` after the `count` lookup records at `records`, at the input positions
// `ps`.
// When a lookup changes the count of glyphs, the positions after it move,
// as HarfBuzz moves them. The index is that of the glyph after the input.
function records_applied(f: Font, own r: Run, l: Lookup, ps0: i32[], records: i32, count: i32, a: Apply, budget: i32): (Run, i32, i32) {
  let b = f.data;
  let ps = ps0;
  let end = ps[ps.len() - 1] + 1;
  let run = r;
  let left = budget;
  for k in 0..count {
    let idx = u16_at(b, records + 4 * k);
    if left <= 0 {
      break;
    }
    if idx >= ps.len() {
      continue;
    }
    let before = run.glyphs.len();
    let nested = lookup_of(f, l.table, l.gpos, u16_at(b, records + 4 * k + 2));
    let (next, at, rest) = applied(f, run, nested, ps[idx], a, left - 1, []);
    run = next;
    left = rest;
    let delta = run.glyphs.len() - before;
    if at < 0 || delta == 0 {
      continue;
    }
    end += delta;
    if end < ps[idx] {
      delta += ps[idx] - end;
      end = ps[idx];
    }
    ps = moved_positions(ps, idx, delta);
  }
  (run, end, left)
}

// The positions `ps` after the lookup at position `idx` adds `delta`
// glyphs, or removes them when `delta` is negative.
function moved_positions(ps: i32[], idx: i32, delta: i32): i32[] {
  let out: i32[] = [];
  for j in 0..idx + 1 {
    out = out.append(ps[j]);
  }
  for t in 1..delta + 1 {
    out = out.append(ps[idx] + t);
  }
  let from = if delta > 0 { idx + 1 } else { (idx + 1 - delta).min(ps.len()) };
  for j in from..ps.len() {
    out = out.append(ps[j] + delta);
  }
  out
}

// The most rules and sequences that `joins` reads.
const MAX_JOINS: i32 = 65536;

// A search for a glyph in the sequences of lookups. `left` is the count of
// rules that it can still read, or 0 when the glyph is in a sequence. `more`
// has the lookups that the rules apply.
struct Joins { left: i32, more: i32[] }

// Whether a lookup of `ls` in the GSUB table, or in the GPOS table with
// `gpos`, can change a glyph because of a glyph on the other side of the
// glyph `g`. With false, each lookup gives the same result for the glyphs
// before `g` and for the glyphs after it when the text ends at `g`. It is
// also true for a lookup that is too large to tell, and for a GSUB lookup
// that changes `g`.
//
// A pair adjustment is the one lookup that can have `g` and give false,
// when it does not move its second glyph.
pub function (f: Font) joins(ls: i32[], gpos: bool, g: i32): bool {
  let t = if gpos { f.gpos } else { f.gsub };
  if t < 0 {
    return false;
  }
  let class = if f.has_glyph_classes() { f.glyph_class(g) } else { 1 };
  let seen: i32[] = [];
  let next = ls;
  let left = MAX_JOINS;
  while next.len() > 0 && left > 0 {
    let more: i32[] = [];
    for li in next {
      if left > 0 && !seen.contains(li) {
        seen = seen.append(li);
        let found = lookup_joins(f, lookup_of(f, t, gpos, li), g, class, Joins { left: left, more: more });
        left = found.left - seen.len();
        more = found.more;
      }
    }
    next = more;
  }
  left <= 0
}

// Whether the flags `flag` of a lookup can skip a glyph of the class
// `class`. The flags can name a set of marks, so it is true for each mark.
function can_skip(flag: i32, class: i32): bool {
  class == 3 || class == 1 && (flag & 2) != 0 || class == 2 && (flag & 4) != 0
}

// `js` after the subtables of the lookup `l`, for the glyph `g` of the
// class `class`.
function lookup_joins(f: Font, l: Lookup, g: i32, class: i32, js: Joins): Joins {
  if can_skip(l.flag, class) || l.count >= js.left {
    return Joins { ...js, left: 0 };
  }
  for i in 0..l.count {
    let (st, kind) = subtable(f.data, l, i);
    let context = context_kind(l, kind);
    if context != 0 {
      js = context_joins(f.data, st, context, g, js);
    } else if l.gpos {
      js = if position_joins(f.data, st, kind, g) { Joins { ...js, left: 0 } } else { js };
    } else {
      js = substitution_joins(f.data, st, kind, g, js);
    }
    if js.left <= 0 {
      break;
    }
  }
  js
}

// Whether the GPOS subtable `st` of a type that has no rules can join two
// glyphs over `g`. A pair adjustment that moves its second glyph does. A
// cursive join and a mark do when they are `g`.
function position_joins(b: [u8], st: i32, kind: i32, g: i32): bool {
  match kind {
    1 => false,
    2 => u16_at(b, st + 6) != 0,
    3 => coverage(b, st + u16_at(b, st + 2), g) >= 0,
    4 => coverage(b, st + u16_at(b, st + 2), g) >= 0,
    5 => coverage(b, st + u16_at(b, st + 2), g) >= 0,
    6 => coverage(b, st + u16_at(b, st + 2), g) >= 0,
    _ => true,
  }
}

// `js` after the GSUB subtable `st` of a type that has no rules: with none
// left when the subtable has `g`.
function substitution_joins(b: [u8], st: i32, kind: i32, g: i32, js: Joins): Joins {
  if kind < 1 || kind > 8 || coverage(b, st + u16_at(b, st + 2), g) >= 0 {
    return Joins { ...js, left: 0 };
  }
  match kind {
    4 => ligature_joins(b, st, g, js),
    8 => reverse_joins(b, st, g, js),
    _ => js,
  }
}

// `js` after the reverse chaining subtable `st`: with none left when the
// glyphs before the glyph of the subtable or after it can be `g`.
function reverse_joins(b: [u8], st: i32, g: i32, js: Joins): Joins {
  let before = u16_at(b, st + 4);
  let ahead = st + 6 + 2 * before;
  let has = seq_holds(b, Seq { kind: 2, table: st, at: st + 6, n: before }, g) || seq_holds(b, Seq { kind: 2, table: st, at: ahead + 2, n: u16_at(b, ahead) }, g);
  Joins { ...js, left: if has { 0 } else { js.left - 1 } }
}

// `js` after the ligature subtable `st`: with none left when a ligature has
// `g` after its first glyph.
function ligature_joins(b: [u8], st: i32, g: i32, js: Joins): Joins {
  let left = js.left;
  for s in 0..u16_at(b, st + 4) {
    let set = st + u16_at(b, st + 6 + 2 * s);
    for k in 0..u16_at(b, set) {
      let lig = set + u16_at(b, set + 2 + 2 * k);
      let n = u16_at(b, lig + 2) - 1;
      left -= 1 + n.max(0);
      if left <= 0 || seq_holds(b, Seq { kind: 0, table: 0, at: lig + 4, n: n }, g) {
        return Joins { ...js, left: 0 };
      }
    }
  }
  Joins { ...js, left: left }
}

// Whether a value of `s` matches the glyph `g`.
function seq_holds(b: [u8], s: Seq, g: i32): bool {
  for k in 0..s.n {
    if seq_has(b, s, k, g) {
      return true;
    }
  }
  false
}

// `js` after the rules of the context subtable `st`, which is of `kind` 5
// or 6: with none left when a rule has `g`, and with the lookups that the
// rules apply.
function context_joins(b: [u8], st: i32, kind: i32, g: i32, js: Joins): Joins {
  let format = u16_at(b, st);
  if format < 1 || format > 3 || first_coverage(b, st, kind, g) >= 0 {
    return Joins { ...js, left: 0 };
  }
  if format == 3 {
    return rule_joins(b, st, kind, st + 2, g, js);
  }
  let sets = st + 6 + (if format == 1 { 0 } else if kind == 5 { 2 } else { 6 });
  for s in 0..u16_at(b, sets - 2) {
    let offset = u16_at(b, sets + 2 * s);
    js = Joins { ...js, left: js.left - 1 };
    if offset != 0 {
      js = rules_joins(b, st, kind, st + offset, g, js);
    }
    if js.left <= 0 {
      break;
    }
  }
  js
}

// `js` after the rules of the set at `set` of the context subtable `st`.
function rules_joins(b: [u8], st: i32, kind: i32, set: i32, g: i32, js: Joins): Joins {
  let format = u16_at(b, st);
  for k in 0..rule_count(b, set, format) {
    js = rule_joins(b, st, kind, rule_at(b, st, set, format, k), g, js);
    if js.left <= 0 {
      break;
    }
  }
  js
}

// `js` after the rule at `at` of the context subtable `st`.
function rule_joins(b: [u8], st: i32, kind: i32, at: i32, g: i32, js: Joins): Joins {
  let format = u16_at(b, st);
  let chain = kind - 5;
  let values = format - 1;
  let nb = chain * u16_at(b, at);
  let input_count = at + chain * (2 + 2 * nb);
  let input = input_count + first_input(chain, format);
  let n = u16_at(b, input_count) - 1;
  let end = input + 2 * n;
  let na = chain * u16_at(b, end);
  let records = end + chain * (4 + 2 * na);
  let count = u16_at(b, if chain == 1 { records - 2 } else { at + 2 });
  let left = js.left - 1 - nb - n.max(0) - na - count;
  if left <= 0 || seq_holds(b, Seq { kind: values, table: rule_table(b, st, format, 4), at: at + 2, n: nb }, g) || seq_holds(b, Seq { kind: values, table: rule_table(b, st, format, 4 + 2 * chain), at: input, n: n }, g) || seq_holds(b, Seq { kind: values, table: rule_table(b, st, format, 8), at: end + 2, n: na }, g) {
    return Joins { ...js, left: 0 };
  }
  let more = js.more;
  for r in 0..count {
    let li = u16_at(b, records + 4 * r + 2);
    if !more.contains(li) {
      more = more.append(li);
    }
  }
  Joins { left: left, more: more }
}

// Cache a lookup and its first-glyph coverage for use across text runs.
// `pairs` tells that `pairs_placed` applies the lookup.
pub struct PreparedLookup { font: Font, lookup: Lookup, reverse: bool, pairs: bool, kerns: Option[Kerns], skips: Digest, digests: u64[] }

// The most 16-bit values that `prepare_lookups` keeps for its lookups. The
// tables that come after them are searched in the font.
const MAX_DENSE: i32 = 1048576;

// The most subtables that `prepare_lookups` reads.
const MAX_SUBTABLES: i32 = 4096;

// A prepared lookup for each of the lookups `ls` of the GSUB table, or of
// the GPOS table with `gpos`. A lookup with no room for its subtables keeps
// no facts of them, and applies as a lookup with no preparation.
pub function (f: Font) prepare_lookups(ls: i32[], gpos: bool): PreparedLookup[] {
  let out: PreparedLookup[] = [];
  let room = MAX_DENSE;
  let left = MAX_SUBTABLES;
  if ls.len() == 0 {
    return out;
  }
  let classes = class_digests(f);
  for li in ls {
    let l = lookup_of(f, if gpos { f.gpos } else { f.gsub }, gpos, li);
    let reads = room > 0 && l.count <= left;
    let p = prepared_lookup(f, l, reads, room, classes);
    if reads {
      left -= l.count;
      room -= kept_values(p);
    }
    out = out.append(p);
  }
  out
}

// The count of the 16-bit values that `p` keeps.
function kept_values(p: PreparedLookup): i32 {
  let n = p.lookup.dense.len() + 4 * p.lookup.starts.len();
  match p.kerns {
    Some(k) => n + k.glyphs.len() / 2 + k.cells.len() + 4 * k.sets.len(),
    None => n,
  }
}

// The digests of the bases, the ligatures and the marks of `f`. Each of them
// holds each glyph when `f` has no table of its glyph classes.
function class_digests(f: Font): Digest[] {
  if f.classes.len() == 0 {
    return [EACH_GLYPH, EACH_GLYPH, EACH_GLYPH];
  }
  let out = [NO_GLYPH, NO_GLYPH, NO_GLYPH];
  for g in 0..f.classes.len() {
    let c = f.classes[g] as i32;
    if c >= 1 && c <= 3 {
      out = out.with(c - 1, with_glyph(out[c - 1], g));
    }
  }
  out
}

@inline
function either_digest(d: Digest, e: Digest): Digest {
  Digest { a: d.a | e.a, b: d.b | e.b, c: d.c | e.c }
}

// The digest of the glyphs that `l` can skip by its flags.
function skipped_glyphs(l: Lookup, classes: Digest[]): Digest {
  let d = if (l.flag & 2) != 0 { classes[0] } else { NO_GLYPH };
  d = if (l.flag & 4) != 0 { either_digest(d, classes[1]) } else { d };
  if (l.flag & 8) != 0 || l.set >= 0 || l.flag >> 8 != 0 { either_digest(d, classes[2]) } else { d }
}

// The lookup `l` prepared. With `reads` it keeps the facts of its subtables,
// and `room` values of their tables at most.
function prepared_lookup(f: Font, l: Lookup, reads: bool, room: i32, classes: Digest[]): PreparedLookup {
  let reverse = !l.gpos && l.count > 0 && subtable(f.data, l, 0).1 == 8;
  let skips = skipped_glyphs(l, classes);
  if !reads {
    let full = 0xffffffffffffffffu64;
    return PreparedLookup { font: f, lookup: l, reverse: reverse, pairs: false, kerns: None, skips: skips, digests: [full, full, full] };
  }
  let facts = with_subtables(f.data, l, room);
  let pairs = l.gpos && l.count > 0 && l.count < SUBTABLES_PER_ATTEMPT && facts.subs.all((sub: Subtable): bool => sub.kind == 2);
  PreparedLookup { font: f, lookup: facts, reverse: reverse, pairs: pairs, kerns: if pairs { kerns_of(f, facts) } else { None }, skips: skips, digests: lookup_digests(f.data, facts) }
}

// A pair adjustment lookup that only moves the pen after the first glyph.
// `glyphs` has KERN_SKIPS for each glyph that the flags of the lookup skip,
// and KERN_FIRST for each glyph that starts a pair of a table. `cells` has
// the numbers that the tables name. `sets` has a bit for each second glyph
// of a pair set, at its index modulo 64.
struct Kerns { glyphs: u8[], tables: KernTable[], cells: u16[], sets: u64[] }

const KERN_SKIPS: u8 = 1;

const KERN_FIRST: u8 = 2;

// A subtable of `Kerns` at `at`. The first glyphs of its pairs start at
// `first`, and `cells` has a number for each at `ones`: 1 more than the index
// of its pair set in format 1, 1 more than its class in format 2, or 0. In
// format 2, `cells` also has the class of each second glyph from `second`, at
// `twos`, and the subtable has `columns` classes of them. In format 1, the
// first pair set has its bits at `twos` of `sets`, and `columns` has no use.
struct KernTable { by_class: bool, at: i32, first: i32, count: i32, ones: i32, second: i32, seconds: i32, twos: i32, columns: i32 }

// The `Kerns` of the prepared pair adjustment `l`. There is none when the
// font has no table of its glyph classes, when a mark set filters the glyphs,
// when a subtable has no dense tables, or when a pair moves its second glyph
// or moves the first one other than along the line.
function kerns_of(f: Font, l: Lookup): Option[Kerns] {
  let b = f.data;
  if f.classes.len() == 0 || l.set >= 0 || l.flag >> 8 != 0 {
    return None;
  }
  let glyphs = skip_states(f.classes, l.flag);
  let tables: KernTable[] = [];
  let cells: u16[] = [];
  let sets: u64[] = [];
  for sub in l.subs {
    if !moves_the_pen(b, sub) {
      return None;
    }
    let by_class = u16_at(b, sub.at) == 2;
    let rows = u16_at(b, sub.at + (if by_class { 12 } else { 8 }));
    let ones = cells.len();
    let c = sub.covered;
    for g in c.first..c.first + c.count {
      let cell = first_number(l, sub, by_class, rows, g);
      cells = cells.append(cell as u16);
      glyphs = if cell > 0 { with_first(glyphs, g) } else { glyphs };
    }
    let twos = if by_class { cells.len() } else { sets.len() };
    if by_class {
      cells = with_values(cells, l.dense, sub.two);
    } else {
      sets = with_sets(sets, b, sub.at, rows);
    }
    tables = tables.append(KernTable { by_class: by_class, at: sub.at, first: c.first, count: c.count, ones: ones, second: sub.two.first, seconds: sub.two.count, twos: twos, columns: u16_at(b, sub.at + 14) });
  }
  Some(Kerns { glyphs: glyphs, tables: tables, cells: cells, sets: sets })
}

// 1 more than the index of the pair set of the first glyph `g`, or with
// `by_class` than its class, or 0 when `sub` has no pair with it. `sub` has
// `rows` pair sets or classes.
function first_number(l: Lookup, sub: Subtable, by_class: bool, rows: i32, g: i32): i32 {
  let k = dense_value(l.dense, sub.covered, g) - 1;
  let row = if k < 0 || !by_class { k } else { dense_value(l.dense, sub.one, g) };
  if row < rows { row + 1 } else { 0 }
}

// KERN_SKIPS for each glyph whose class a lookup with the flags `flag`
// ignores, and 0 for the others.
function skip_states(classes: u8[], flag: i32): u8[] {
  let out = __alloc_u8(classes.len());
  for g in 0..out.len() {
    let c = classes[g] as i32;
    if c >= 1 && c <= 3 && (flag & 1 << c) != 0 {
      out = out.with(g, KERN_SKIPS);
    }
  }
  out
}

// Whether `sub` has dense tables, and each pair of it only moves the first
// glyph along the line.
function moves_the_pen(b: [u8], sub: Subtable): bool {
  let known = match u16_at(b, sub.at) {
    1 => true,
    2 => sub.one.count >= 0 && sub.two.count >= 0,
    _ => false,
  };
  known && sub.covered.count >= 0 && u16_at(b, sub.at + 4) == 4 && u16_at(b, sub.at + 6) == 0
}

// `states` with KERN_FIRST for `g`.
function with_first(own states: u8[], g: i32): u8[] {
  if g < states.len() { states.with(g, states[g] | KERN_FIRST) } else { states }
}

// `xs` with the values that `d` has in `dense` after its values.
function with_values(own xs: u16[], dense: u16[], d: Dense): u16[] {
  for k in 0..d.count {
    xs = xs.append(dense[d.at + k]);
  }
  xs
}

// `xs` with the bits of the `rows` pair sets of the subtable at `at` after
// its values.
function with_sets(own xs: u64[], b: [u8], at: i32, rows: i32): u64[] {
  for k in 0..rows {
    xs = xs.append(set_bits(b, at + u16_at(b, at + 10 + 2 * k)));
  }
  xs
}

// The bits of `sets` for the pair set at `at`, whose records have 4 bytes.
// They only make a search faster, so a set that is too large has them all.
function set_bits(b: [u8], at: i32): u64 {
  let n = u16_at(b, at);
  if n > 256 {
    return 0xffffffffffffffffu64;
  }
  let bits = 0u64;
  for k in 0..n {
    bits |= 1u64 << (u16_at(b, at + 2 + 4 * k) & 63) as u64;
  }
  bits
}

// The number of `t` in `cells` for the glyph `g`, or 0.
@inline
function first_cell(k: Kerns, t: KernTable, g: i32): i32 {
  let at = g - t.first;
  if at >= 0 && at < t.count { k.cells[t.ones + at] as i32 } else { 0 }
}

// The offset of the movement that `t` gives for a pair of `g2` with a first
// glyph whose number is `one`, or -1 when `t` has no such pair.
@inline
function kern_at(b: [u8], k: Kerns, t: KernTable, one: i32, g1: i32, g2: i32): i32 {
  if t.by_class {
    let at = g2 - t.second;
    let two = if at >= 0 && at < t.seconds { k.cells[t.twos + at] as i32 } else { 0 };
    return if two < t.columns { t.at + 16 + ((one - 1) * t.columns + two) * 2 } else { -1 };
  }
  if (k.sets[t.twos + one - 1] >> (g2 & 63) as u64 & 1u64) == 0u64 { -1 } else { pair_record(b, t.at, one - 1, g1, g2, 2) }
}

// `kern_at` in the first of `tables` that has the pair of `g1` and `g2`.
@inline
function kern_of(b: [u8], k: Kerns, tables: KernTable[], g1: i32, g2: i32): i32 {
  for t in tables {
    let one = first_cell(k, t, g1);
    let at = if one > 0 { kern_at(b, k, t, one, g1, g2) } else { -1 };
    if at >= 0 {
      return at;
    }
  }
  -1
}

// The state of the glyph `g` in `states`. A glyph that the font does not
// have is not the first of a pair.
@inline
function kern_state(states: u8[], g: i32): u8 {
  if g >= 0 && g < states.len() { states[g] } else { 0u8 }
}

// Whether the glyph `g` at `j` can be the second of a pair with the glyph
// before it, as far as its class, its mask and its properties tell.
@inline
function pairs_directly(r: Run, states: u8[], a: Apply, j: i32, g: i32): bool {
  (kern_state(states, g) & KERN_SKIPS) == 0u8 && (r.props[j] & IGNORABLE) == 0 && (r.masks[j] & a.mask) != 0
}

// `pairs_placed` for a lookup with `Kerns`.
@noinline
function kerned(f: Font, r: Run, l: Lookup, a: Apply, k: Kerns): (Run, bool) {
  let b = f.data;
  let advances = r.pos.advances;
  let (gs, ms, states, tables) = (r.glyphs, r.masks, k.glyphs, k.tables);
  let budget = r.ops;
  let changed = false;
  let n = gs.len();
  let next = 0;
  while next < n && budget > 0 {
    let i = next;
    next += 1;
    let g = gs[i];
    let state = kern_state(states, g);
    if (ms[i] & a.mask) == 0 || (state & KERN_SKIPS) != 0u8 {
      continue;
    }
    budget -= 1;
    if (state & KERN_FIRST) == 0u8 {
      continue;
    }
    let j = next;
    let g2 = if j < n { gs[j] } else { -1 };
    if g2 < 0 || !pairs_directly(r, states, a, j, g2) {
      j = far_pair(f, r, l, a, i);
      if j < 0 {
        continue;
      }
      g2 = gs[j];
    }
    let at = kern_of(b, k, tables, g, g2);
    if at < 0 {
      continue;
    }
    advances = advances.with(i, advances[i] + i16_at(b, at));
    changed = true;
    next = j;
  }
  (Run { ...r, pos: Positions { ...r.pos, advances: advances }, ops: budget }, changed)
}

const NOT_DENSE: Dense = Dense { first: 0, count: -1, at: 0 };

const NO_VALUES: Dense = Dense { first: 0, count: 0, at: 0 };

// `xs` with the values of the subtable at `st` of the type `kind` after its
// values, and the facts of the subtable. `cover` is the offset of its first
// coverage table, or -1.
function with_subtable(own xs: u16[], b: [u8], st: i32, kind: i32, cover: i32, gpos: bool, room: i32): (u16[], Subtable) {
  let sub = Subtable { at: st, kind: kind, cover: cover, covered: NOT_DENSE, one: NOT_DENSE, two: NOT_DENSE };
  let out = xs;
  if cover >= 0 {
    let (next, covered) = with_dense(out, b, cover, true, room);
    out = next;
    sub = Subtable { ...sub, covered: covered };
  }
  if gpos && kind == 2 && u16_at(b, st) == 2 {
    let (with_one, one) = with_dense(out, b, st + u16_at(b, st + 8), false, room);
    let (with_two, two) = with_dense(with_one, b, st + u16_at(b, st + 10), false, room);
    out = with_two;
    sub = Subtable { ...sub, one: one, two: two };
  }
  (out, sub)
}

// `l` with the facts of its subtables, and with `room` values at most.
function with_subtables(b: [u8], l: Lookup, room: i32): Lookup {
  let subs: Subtable[] = [];
  let xs: u16[] = [];
  for s in 0..l.count {
    let (st, kind) = subtable(b, l, s);
    let cover = match first_coverage_table(b, st, context_kind(l, kind)) { Some(c) => c, None => -1 };
    let (next, sub) = with_subtable(xs, b, st, kind, cover, l.gpos, room);
    xs = next;
    subs = subs.append(sub);
  }
  let (all, marks) = if l.set >= 0 { with_dense(xs, b, l.set, true, room) } else { (xs, NOT_DENSE) };
  Lookup { ...l, subs: subs, dense: all, seconds: ligature_seconds(b, l.gpos, subs), products: products_of(b, l.gpos, subs), marks: marks, only: only_kind(b, l.gpos, subs), starts: starts_of(subs, all) }
}

// `starts` of a lookup with the subtables `subs` and the values `dense`.
function starts_of(subs: Subtable[], dense: u16[]): u64[] {
  let end = 1;
  for sub in subs {
    if sub.cover >= 0 && sub.covered.count < 0 {
      return [];
    }
    end = end.max(sub.covered.first + sub.covered.count);
  }
  let bits: u64[] = [];
  for _ in 0..(end + 63) / 64 {
    bits = bits.append(0u64);
  }
  for sub in subs {
    let c = sub.covered;
    for k in 0..c.count {
      let g = c.first + k;
      if dense[c.at + k] != 0u16 {
        bits = bits.with(g >> 6, bits[g >> 6] | 1u64 << (g & 63) as u64);
      }
    }
  }
  bits
}

// `only` of a lookup with the subtables `subs`.
function only_kind(b: [u8], gpos: bool, subs: Subtable[]): i32 {
  if gpos || subs.len() == 0 || subs.len() >= SUBTABLES_PER_ATTEMPT {
    return 0;
  }
  let kind = subs[0].kind;
  for sub in subs {
    if sub.kind != kind || kind != 4 && (kind != 2 || has_empty_sequence(b, sub.at)) {
      return 0;
    }
  }
  kind
}

// Whether a sequence of the subtable at `at` has no glyphs.
function has_empty_sequence(b: [u8], at: i32): bool {
  for k in 0..u16_at(b, at + 4) {
    if u16_at(b, at + u16_at(b, at + 6 + 2 * k)) == 0 {
      return true;
    }
  }
  false
}

// The most ligatures or glyphs that a digest of a lookup reads.
const MAX_READS: i32 = 4096;

// The second glyph of each ligature of the subtables `subs`, or each glyph
// when a subtable has another type, when a ligature has one part, or when the
// subtables have too many ligatures.
function ligature_seconds(b: [u8], gpos: bool, subs: Subtable[]): Digest {
  let out = NO_GLYPH;
  let left = MAX_READS;
  for sub in subs {
    if gpos || sub.kind != 4 {
      return EACH_GLYPH;
    }
    for k in 0..u16_at(b, sub.at + 4) {
      let set = sub.at + u16_at(b, sub.at + 6 + 2 * k);
      let n = u16_at(b, set);
      left -= 1 + n;
      if left < 0 {
        return EACH_GLYPH;
      }
      for m in 0..n {
        let lig = set + u16_at(b, set + 2 + 2 * m);
        if u16_at(b, lig + 2) < 2 {
          return EACH_GLYPH;
        }
        out = with_glyph(out, u16_at(b, lig + 4));
      }
    }
  }
  out
}

// The glyphs that the subtables `subs` of the types 1, 2 and 4 can give, or
// each glyph when a subtable has another type or can give too many glyphs.
function products_of(b: [u8], gpos: bool, subs: Subtable[]): Digest {
  let out = NO_GLYPH;
  let left = MAX_READS;
  for sub in subs {
    let listed = sub.kind == 1 && u16_at(b, sub.at) == 2;
    if gpos || !listed && sub.kind != 2 && sub.kind != 4 {
      return EACH_GLYPH;
    }
    for k in 0..u16_at(b, sub.at + 4) {
      let entry = u16_at(b, sub.at + 6 + 2 * k);
      let n = if listed { 1 } else { u16_at(b, sub.at + entry) };
      left -= 1 + n;
      if left < 0 {
        return EACH_GLYPH;
      }
      for m in 0..n {
        out = with_glyph(out, if listed { entry } else { product(b, sub.kind, sub.at + entry, m) });
      }
    }
  }
  out
}

// The glyph `m` of the sequence at `at`, or with `kind` 4 the glyph of the
// ligature `m` of the set at `at`.
function product(b: [u8], kind: i32, at: i32, m: i32): i32 {
  let v = u16_at(b, at + 2 + 2 * m);
  if kind == 2 { v } else { u16_at(b, at + v) }
}

// `xs` with the values of the table at `at` after its values, and their
// place. The table is a class definition, or a coverage table with `cover`.
// A table that is not in the order of its glyphs gives NOT_DENSE, and so
// does one that makes `xs` larger than `room`.
function with_dense(own xs: u16[], b: [u8], at: i32, cover: bool, room: i32): (u16[], Dense) {
  let format = u16_at(b, at);
  if !cover && format == 1 {
    return with_class_array(xs, b, at, room);
  }
  let n = u16_at(b, at + 2);
  if n == 0 {
    return (xs, NO_VALUES);
  }
  let first = u16_at(b, at + 4);
  let last = u16_at(b, at + (if format == 1 { 2 + 2 * n } else { 6 * n }));
  let d = Dense { first: first, count: last - first + 1, at: xs.len() };
  let step = if cover { 1 } else { 0 };
  if d.count < 1 || d.at + d.count > room || !in_order(b, at, n, step) {
    return (xs, NOT_DENSE);
  }
  let next = first;
  for k in 0..n {
    let (lo, hi, v) = range_of(b, at, k, step);
    xs = with_values_of(with_zeros(xs, lo - next), hi - lo + 1, v, step);
    next = hi + 1;
  }
  (xs, d)
}

// Whether the `n` ranges of the table at `at` are in the order of their
// glyphs, and each value is 16 bits. The check comes before a write, because
// a font can have many tables that are not correct.
function in_order(b: [u8], at: i32, n: i32, step: i32): bool {
  let next = 0;
  for k in 0..n {
    let (lo, hi, v) = range_of(b, at, k, step);
    if lo < next || hi < lo || v + step * (hi - lo) > 65535 {
      return false;
    }
    next = hi + 1;
  }
  true
}

// `xs` with `n` zeros after its values.
function with_zeros(own xs: u16[], n: i32): u16[] {
  for _ in 0..n {
    xs = xs.append(0 as u16);
  }
  xs
}

// `xs` with `n` values after its values: `v`, and `step` more for each one
// after it.
function with_values_of(own xs: u16[], n: i32, v: i32, step: i32): u16[] {
  for k in 0..n {
    xs = xs.append((v + step * k) as u16);
  }
  xs
}

// `with_dense` for the class definition of the format 1 at `at`, which has
// one class for each glyph.
function with_class_array(own xs: u16[], b: [u8], at: i32, room: i32): (u16[], Dense) {
  let d = Dense { first: u16_at(b, at + 2), count: u16_at(b, at + 4), at: xs.len() };
  if d.at + d.count > room {
    return (xs, NOT_DENSE);
  }
  for k in 0..d.count {
    xs = xs.append(u16_at(b, at + 6 + 2 * k) as u16);
  }
  (xs, d)
}

// The first glyph, the last glyph and the first value of the range `k` of
// the table at `at`, and `more` is added to that value. A coverage of the
// format 1 has one glyph in each range.
function range_of(b: [u8], at: i32, k: i32, more: i32): (i32, i32, i32) {
  if u16_at(b, at) == 1 {
    let g = u16_at(b, at + 4 + 2 * k);
    return (g, g, k + more);
  }
  let to = at + 4 + 6 * k;
  (u16_at(b, to), u16_at(b, to + 2), u16_at(b, to + 4) + more)
}

// The value of the glyph `g` in `d`, a table that `xs` holds, or 0.
@inline
function dense_value(xs: u16[], d: Dense, g: i32): i32 {
  let k = g - d.first;
  if k >= 0 && k < d.count { xs[d.at + k] as i32 } else { 0 }
}

// The offset of the first value record of the pair of `g1` and `g2` in the
// pair adjustment subtable `sub`, as `pair_record` gives it. `xs` holds the
// tables of `sub`.
@inline
function pair_at(b: [u8], xs: u16[], sub: Subtable, cov: i32, g1: i32, g2: i32, size: i32): i32 {
  if sub.one.count >= 0 && sub.two.count >= 0 { class_record(b, sub.at, dense_value(xs, sub.one, g1), dense_value(xs, sub.two, g2), size) } else { pair_record(b, sub.at, cov, g1, g2, size) }
}

// The index of the glyph `g` in the first coverage table of `sub`, a
// subtable whose tables `xs` holds, or -1.
@inline
function covered_index(b: [u8], xs: u16[], sub: Subtable, g: i32): i32 {
  if sub.covered.count >= 0 {
    return dense_value(xs, sub.covered, g) - 1;
  }
  if sub.cover < 0 { -1 } else { coverage(b, sub.cover, g) }
}

// A digest is three words. Each word has one bit for each value of six bits
// of a glyph: the bits from 0, from 4 and from 9, as in HarfBuzz. A glyph that
// a coverage holds has its bit in each word, so a clear bit in one word tells
// that the coverage does not hold the glyph. A set bit in each word allows an
// exact coverage check, and a collision only costs that check.
//
// The first digest is for the whole lookup. For a lookup with several
// subtables, one digest for each subtable scanned within the shared budget
// comes after it. If the budget runs out, the first digest holds each glyph
// and the remaining subtables use exact coverage checks. `l` has the facts
// of its subtables.
function lookup_digests(b: [u8], l: Lookup): u64[] {
  let full = 0xffffffffffffffffu64;
  let out: u64[] = [0u64, 0u64, 0u64];
  let left = 256;
  if l.count > left {
    return [full, full, full];
  }
  for sub in l.subs {
    let bits: u64[] = [0u64, 0u64, 0u64];
    let cov = sub.cover;
    if cov >= 0 {
      let fmt = u16_at(b, cov);
      let n = u16_at(b, cov + 2);
      if fmt != 1 && fmt != 2 || n > left {
        return out.with(0, full).with(1, full).with(2, full);
      }
      left -= n;
      for k in 0..n {
        let lo = u16_at(b, cov + 4 + (if fmt == 1 { 2 } else { 6 }) * k);
        let hi = if fmt == 1 { lo } else { u16_at(b, cov + 6 + 6 * k) };
        if hi < lo {
          return out.with(0, full).with(1, full).with(2, full);
        }
        for w in 0..3 {
          bits = bits.with(w, bits[w] | digest_bits(lo, hi, DIGEST_SHIFTS[w]));
        }
      }
    }
    for w in 0..3 {
      out = out.with(w, out[w] | bits[w]);
    }
    if l.count > 1 {
      out = out.concat(bits);
    }
  }
  out
}

const DIGEST_SHIFTS: i32[] = [0, 4, 9];

// The bits of one word of a digest for the glyphs from `lo` to `hi`.
function digest_bits(lo: i32, hi: i32, shift: i32): u64 {
  let a = lo >> shift;
  let n = (hi >> shift) - a + 1;
  if n >= 64 {
    return 0xffffffffffffffffu64;
  }
  ((1u64 << n as u64) - 1u64).rotate_left(a & 63)
}

// Whether the digest at `at` of `ds` can hold the glyph `g`. A digest that
// `ds` does not have holds each glyph.
@inline
function digest_has(ds: [u64], at: i32, g: i32): bool {
  if at + 2 >= ds.len() {
    return true;
  }
  (ds[at] & 1u64 << (g & 63) as u64) != 0u64 && (ds[at + 1] & 1u64 << (g >> 4 & 63) as u64) != 0u64 && (ds[at + 2] & 1u64 << (g >> 9 & 63) as u64) != 0u64
}

pub function (p: PreparedLookup) apply(r: Run, mask: i32, opts: i32): Run {
  if !p.reverse && p.digests.len() >= 3 && !holds_tried(p, r, mask, p.digests[0], p.digests[1], p.digests[2]) {
    return with_attempts_taken(r, attempts(p, r, mask));
  }
  applied_prepared(p, r, mask, opts).0
}

// `r` after each lookup of `ps` in turn, with the mask `masks[k]` and the
// flags `opts[k]`, as `apply` gives it. A digest of the glyphs of the run
// tells that a lookup holds none of them with no look at each glyph. Such a
// lookup still takes its attempts, and lookups in sequence with one mask and
// one class filter take the same count. The count stays until a lookup changes
// the run. The digest then takes the glyphs that the lookup can give, and
// starts again after a lookup of GSUB that does not tell them.
pub function apply_each(ps: PreparedLookup[], r: Run, masks: i32[], opts: i32[]): Run {
  let run = r;
  let known = false;
  let all = NO_GLYPH;
  let common = 0;
  let (of_mask, of_flag, of_set, counted) = (0, 0, 0, -1);
  let owed = 0;
  for k in 0..ps.len() {
    let p = ps[k];
    let mask = masks[k];
    if p.digests.len() >= 3 && !p.reverse {
      if !known {
        all = digest_of(run.glyphs);
        common = bits_of_all(run.masks);
        known = true;
        counted = -1;
      }
      if !can_hold(p, all) || !holds_tried(p, run, mask, p.digests[0], p.digests[1], p.digests[2]) {
        if counted < 0 || of_mask != mask || of_flag != p.lookup.flag || of_set != p.lookup.set {
          of_mask = mask;
          of_flag = p.lookup.flag;
          of_set = p.lookup.set;
          counted = if (common & mask) != 0 && !shares(p.skips, all) { run.glyphs.len() } else { attempts(p, run, mask) };
        }
        owed += counted;
        continue;
      }
    }
    let (next, changed) = applied_prepared(p, with_attempts_taken(run, owed), mask, opts[k]);
    run = next;
    owed = 0;
    let made = p.lookup.products;
    if changed && made.a != EACH_GLYPH.a {
      all = Digest { a: all.a | made.a, b: all.b | made.b, c: all.c | made.c };
      counted = -1;
    } else {
      known = known && (!changed || p.lookup.gpos);
    }
  }
  with_attempts_taken(run, owed)
}

// Whether a run with the digest `all` can have a glyph that `p` starts at and
// the second part of one of its ligatures.
@inline
function can_hold(p: PreparedLookup, all: Digest): bool {
  shares(Digest { a: p.digests[0], b: p.digests[1], c: p.digests[2] }, all) && shares(p.lookup.seconds, all)
}

// Whether each word of `x` and of `y` has a bit in common.
@inline
function shares(x: Digest, y: Digest): bool {
  (x.a & y.a) != 0u64 && (x.b & y.b) != 0u64 && (x.c & y.c) != 0u64
}

// The digest of the glyphs `gs`.
@noinline
function digest_of(gs: i32[]): Digest {
  let (a, b, c) = (0u64, 0u64, 0u64);
  for g in gs {
    a |= 1u64 << (g & 63) as u64;
    b |= 1u64 << (g >> 4 & 63) as u64;
    c |= 1u64 << (g >> 9 & 63) as u64;
  }
  Digest { a: a, b: b, c: c }
}

// The bits that each mask of `ms` has.
@noinline
function bits_of_all(ms: i32[]): i32 {
  let bits = -1;
  for m in ms {
    bits &= m;
  }
  bits
}

// `r` after `p` at each glyph that it tries, and whether `p` applied at one
// of them. A lookup that did not apply changed only the attempts of the run.
function applied_prepared(p: PreparedLookup, r: Run, mask: i32, opts: i32): (Run, bool) {
  let a = Apply { mask: mask, opts: opts, base: r.glyphs.len() };
  if p.reverse {
    return (reverse_substituted(p.font, r, p.lookup, a), true);
  }
  if let Some(k) = p.kerns {
    return kerned(p.font, r, p.lookup, a, k);
  }
  if p.pairs {
    return pairs_placed(p.font, r, p.lookup, a);
  }
  applied_to_each(p.font, r, p.lookup, a, p.digests)
}

// `r` after a lookup that applied at no glyph took `tried` attempts.
function with_attempts_taken(r: Run, tried: i32): Run {
  if tried == 0 || r.ops <= 0 {
    return r;
  }
  Run { ...r, ops: (r.ops - tried).max(0) }
}

// Whether the digest `d0`, `d4`, `d9` and `starts` hold a glyph of `r` that the lookup
// of `p` tries with the mask `mask`.
@noinline
function holds_tried(p: PreparedLookup, r: Run, mask: i32, d0: u64, d4: u64, d9: u64): bool {
  let (gs, ms, starts) = (r.glyphs, r.masks, p.lookup.starts);
  let filter = filters_classes(p.lookup);
  for i in 0..gs.len() {
    let g = gs[i];
    if (d0 >> (g & 63) as u64 & d4 >> (g >> 4 & 63) as u64 & d9 >> (g >> 9 & 63) as u64 & 1u64) == 0u64 {
      continue;
    }
    let word = g >> 6;
    if starts.len() > 0 && (word < 0 || word >= starts.len() || (starts[word] >> (g & 63) as u64 & 1u64) == 0u64) {
      continue;
    }
    if (ms[i] & mask) != 0 && !(filter && skips(p.font, p.lookup, r, i)) {
      return true;
    }
  }
  false
}

// The attempts that `applied_to_each` takes from the run when the lookup of
// `p` applies at no glyph. Each glyph that the lookup tries takes one.
@noinline
function attempts(p: PreparedLookup, r: Run, mask: i32): i32 {
  let (gs, ms, classes) = (r.glyphs, r.masks, p.font.classes);
  let filter = filters_classes(p.lookup);
  let flag = p.lookup.flag;
  let tried = 0;
  for i in 0..gs.len() {
    if (ms[i] & mask) == 0 {
      continue;
    }
    if !filter {
      tried += 1;
      continue;
    }
    let g = gs[i];
    let c = if g >= 0 && g < classes.len() { classes[g] as i32 } else { 3 };
    if if c < 3 { (flag & c << 1) == 0 } else { !skipped_class(p.font, p.lookup, r, i) } {
      tried += 1;
    }
  }
  tried
}

// `r` after the GSUB lookup `li` at each glyph whose mask has a bit of
// `mask`, with the flags `opts`.
pub function (f: Font) substitute(r: Run, li: i32, mask: i32, opts: i32): Run {
  let l = lookup_of(f, f.gsub, false, li);
  let a = Apply { mask: mask, opts: opts, base: r.glyphs.len() };
  if l.count > 0 && subtable(f.data, l, 0).1 == 8 {
    return reverse_substituted(f, r, l, a);
  }
  applied_to_each(f, r, l, a, []).0
}

// `r` after the GPOS lookup `li` at each glyph whose mask has a bit of
// `mask`, with the flags `opts`. `r` has its advances from `with_advances`.
pub function (f: Font) position(r: Run, li: i32, mask: i32, opts: i32): Run {
  applied_to_each(f, r, lookup_of(f, f.gpos, true, li), Apply { mask: mask, opts: opts, base: r.glyphs.len() }, []).0
}

// `r` after `l` at each glyph whose mask has a bit of `a.mask`, from the first
// glyph to the last, and whether `l` applied at one of them. Each glyph that
// `l` tries takes one from the attempts of the run, and the lookup stops when
// none are left.
function applied_to_each(f: Font, r: Run, l: Lookup, a: Apply, digests: [u64]): (Run, bool) {
  if l.only == 2 {
    return multiplied(f, r, l, a, digests);
  }
  let run = r;
  let budget = r.ops;
  let digest = if digests.len() >= 3 { Digest { a: digests[0], b: digests[1], c: digests[2] } } else { EACH_GLYPH };
  let changed = false;
  let i = 0;
  while true {
    let (from, rest) = next_tried(f, run, l, a, digest, i, budget);
    budget = rest;
    if from >= run.glyphs.len() || budget <= 0 {
      break;
    }
    let (next, at, left) = applied(f, run, l, from, a, budget - 1, digests);
    run = next;
    budget = left;
    changed = changed || at >= 0;
    i = if at < 0 { from + 1 } else { at };
  }
  if changed && l.only == 4 {
    run = without_joined(run);
  }
  (Run { ...run, ops: budget }, changed)
}

// The index of the first glyph from `i` that `l` can apply to, as far as
// `digest` and the tables of `l` tell, or the count of the glyphs, and what
// is left of `budget`. Each glyph before it that `l` tries takes one.
function next_tried(f: Font, r: Run, l: Lookup, a: Apply, digest: Digest, i: i32, budget: i32): (i32, i32) {
  let filter = filters_classes(l);
  while i < r.glyphs.len() && budget > 0 {
    if !filter {
      let (at, left) = if l.starts.len() > 0 { next_start(l, r, a.mask, i, budget) } else { next_in(digest, r.glyphs, r.masks, a.mask, i, budget) };
      i = at;
      budget = left;
      if i == r.glyphs.len() || budget <= 0 {
        break;
      }
    }
    if (r.masks[i] & a.mask) != 0 && !(filter && skips(f, l, r, i)) {
      if in_digest(digest, r.glyphs[i]) && can_try(f.data, r, l, i) {
        break;
      }
      budget -= 1;
    }
    i += 1;
  }
  (i, budget)
}

// The index of the first glyph of `gs` from `i` that `d` holds, or the count
// of the glyphs, and what is left of `budget`. Each glyph before it whose mask
// has a bit of `mask` takes one, and the search stops when none are left.
@noinline
function next_in(d: Digest, gs: i32[], ms: i32[], mask: i32, i: i32, budget: i32): (i32, i32) {
  let (a, b, c) = (d.a, d.b, d.c);
  while i < gs.len() && budget > 0 {
    let g = gs[i];
    if (a >> (g & 63) as u64 & b >> (g >> 4 & 63) as u64 & c >> (g >> 9 & 63) as u64 & 1u64) != 0u64 {
      break;
    }
    if (ms[i] & mask) != 0 {
      budget -= 1;
    }
    i += 1;
  }
  (i, budget)
}

// `next_in` for the first glyph that `l` can apply to: it has a bit in
// `starts`, and the next glyph can be the second part of a ligature.
@noinline
function next_start(l: Lookup, r: Run, mask: i32, i: i32, budget: i32): (i32, i32) {
  let (starts, gs, ms, ps) = (l.starts, r.glyphs, r.masks, r.props);
  let (a, b, c) = (l.seconds.a, l.seconds.b, l.seconds.c);
  while i < gs.len() && budget > 0 {
    let g = gs[i];
    let word = g >> 6;
    if word >= 0 && word < starts.len() && (starts[word] >> (g & 63) as u64 & 1u64) != 0u64 {
      let j = i + 1;
      if j >= gs.len() || (ps[j] & IGNORABLE) != 0 {
        break;
      }
      let h = gs[j];
      if (a >> (h & 63) as u64 & b >> (h >> 4 & 63) as u64 & c >> (h >> 9 & 63) as u64 & 1u64) != 0u64 {
        break;
      }
    }
    if (ms[i] & mask) != 0 {
      budget -= 1;
    }
    i += 1;
  }
  (i, budget)
}

// `applied_to_each` for a lookup of sequences only. It finds the sequence of
// each glyph first, and then makes room for all of them.
function multiplied(f: Font, r: Run, l: Lookup, a: Apply, digests: [u64]): (Run, bool) {
  let b = f.data;
  let run = r;
  let budget = r.ops;
  let filter = filters_classes(l);
  let more = 0;
  let at: i32[] = [];
  let sequences: i32[] = [];
  for i in 0..run.glyphs.len() {
    if budget <= 0 {
      break;
    }
    if (run.masks[i] & a.mask) == 0 || filter && skips(f, l, run, i) {
      continue;
    }
    budget -= 1;
    let g = run.glyphs[i];
    if !digest_has(digests, 0, g) {
      continue;
    }
    let to = sequence_of(b, l, g, run.max_len - run.glyphs.len() - more);
    if to < 0 {
      continue;
    }
    let n = u16_at(b, to);
    if n > 1 {
      more += n - 1;
      at = at.append(i);
      sequences = sequences.append(to);
    }
    let p = if n > 1 { split_props(f, run, i) } else { run.props[i] };
    run = Run { ...run, glyphs: run.glyphs.with(i, u16_at(b, to + 2)), props: run.props.with(i, p | SUBSTITUTED) };
  }
  if more > 0 {
    run = with_sequences(b, run, at, sequences, more);
  }
  (Run { ...run, ops: budget }, run.glyphs.len() > 0)
}

// The properties of the glyph at `i` when a sequence of more glyphs takes its
// place. A ligature gives bases, as in HarfBuzz.
function split_props(f: Font, r: Run, i: i32): i32 {
  let p = if f.class_at(r, i) == 2 { with_class(r.props[i], 1) } else { r.props[i] };
  p | MULTIPLIED
}

// The table of the first sequence of `l` for the glyph `g` that has at most
// `room` glyphs, or -1.
@inline
function sequence_of(b: [u8], l: Lookup, g: i32, room: i32): i32 {
  for sub in l.subs {
    let cov = covered_index(b, l.dense, sub, g);
    if cov >= 0 && cov < u16_at(b, sub.at + 4) {
      let to = sub.at + u16_at(b, sub.at + 6 + 2 * cov);
      if u16_at(b, to) <= room {
        return to;
      }
    }
  }
  -1
}

// `r` with each glyph at a position of `at` made the glyphs of the sequence
// table of `sequences` for it. `more` is the count of the new glyphs.
function with_sequences(b: [u8], own r: Run, at: i32[], sequences: i32[], more: i32): Run {
  let grown: i32[] = [];
  for to in sequences {
    grown = grown.append(u16_at(b, to));
  }
  let run = Run { ...r, glyphs: with_room(r.glyphs, at, grown, more), clusters: with_room(r.clusters, at, grown, more), masks: with_room(r.masks, at, grown, more), ligs: with_room(r.ligs, at, grown, more), props: with_room(r.props, at, grown, more), vars: with_room(r.vars, at, grown, more) };
  let shift = 0;
  for k in 0..at.len() {
    let start = at[k] + shift;
    let parts = lig_id(run.ligs[start]) == 0;
    for m in 0..grown[k] {
      run = Run { ...run, glyphs: run.glyphs.with(start + m, u16_at(b, sequences[k] + 2 + 2 * m)) };
      if parts {
        run = with_lig(run, start + m, m & 15);
      }
    }
    shift += grown[k] - 1;
  }
  run
}

// `xs` with `grown[k]` copies of the number at `at[k]` in its place, which
// are `more` new numbers in all.
function with_room(own xs: i32[], at: i32[], grown: i32[], more: i32): i32[] {
  let end = xs.len();
  let to = end + more;
  for _ in 0..more {
    xs = xs.append(0);
  }
  let k = at.len() - 1;
  while k >= 0 {
    while end > at[k] + 1 {
      end -= 1;
      to -= 1;
      xs = xs.with(to, xs[end]);
    }
    end -= 1;
    for _ in 0..grown[k] {
      to -= 1;
      xs = xs.with(to, xs[end]);
    }
    k -= 1;
  }
  xs
}

// `tries`, or true for a lookup that is not prepared or that has too many
// subtables for one attempt.
@inline
function can_try(b: [u8], r: Run, l: Lookup, i: i32): bool {
  let n = l.subs.len();
  n == 0 || n >= SUBTABLES_PER_ATTEMPT || tries(b, r, l, i)
}

// Whether the prepared lookup `l` can apply to the glyph at `i`: a subtable
// covers it, and the next glyph can be the second part of a ligature.
@inline
function tries(b: [u8], r: Run, l: Lookup, i: i32): bool {
  let g = r.glyphs[i];
  let j = plain_next(r, l, i);
  if j >= 0 && !in_digest(l.seconds, r.glyphs[j]) {
    return false;
  }
  for s in 0..l.subs.len() {
    if covered_index(b, l.dense, l.subs[s], g) >= 0 {
      return true;
    }
  }
  false
}

// `r` after a lookup of type 8. It goes from the last glyph to the first,
// and replaces one glyph at a time. Each glyph that the lookup tries takes
// one from the attempts of the run, and one more for each
// SUBTABLES_PER_ATTEMPT subtables that it examines. The lookup stops when
// none are left.
function reverse_substituted(f: Font, r: Run, l: Lookup, a: Apply): Run {
  let b = f.data;
  let run = r;
  let budget = r.ops;
  let i = run.glyphs.len() - 1;
  while i >= 0 && budget > 0 {
    let g = run.glyphs[i];
    if (run.masks[i] & a.mask) != 0 && !skipped(f, l, run, i) {
      let examined = l.count;
      for s in 0..l.count {
        if s / SUBTABLES_PER_ATTEMPT > budget {
          examined = s;
          break;
        }
        let st = subtable(b, l, s).0;
        let cov = coverage(b, st + u16_at(b, st + 2), g);
        let nb = u16_at(b, st + 4);
        let na = st + 6 + 2 * nb;
        let subs = na + 2 + 2 * u16_at(b, na);
        let back = Seq { kind: 2, table: st, at: st + 6, n: nb };
        let ahead = Seq { kind: 2, table: st, at: na + 2, n: u16_at(b, na) };
        if cov >= 0 && cov < u16_at(b, subs) && matched_context(f, run, l, a, i, back, -1, true) && matched_context(f, run, l, a, i, ahead, 1, true) {
          run = replaced(run, i, [u16_at(b, subs + 2 + 2 * cov)], false);
          examined = s;
          break;
        }
      }
      budget = budget - 1 - examined / SUBTABLES_PER_ATTEMPT;
    }
    i -= 1;
  }
  Run { ...run, ops: budget }
}
```

### `positioning`

The GPOS table moves the glyphs of a run. A lookup changes the advance of a glyph and its offset from its pen, alone or with the glyph after it. A cursive lookup joins the exit of a glyph to the entry of the glyph after it. A mark lookup puts the anchor of a mark on an anchor of the glyph before it. That glyph is a base, a ligature, or a mark. The context lookups apply other lookups, as in GSUB.

A lookup that attaches a glyph keeps the distance to the glyph that it attaches to. A mark takes the y offset of that glyph when it attaches. Then `std/shape` adds the x offset of the glyph that a mark attaches to, as HarfBuzz 15 does. It adds the y offset for a cursive join.

```fern
<<positioning>>=
// `r` with the advance of each glyph from the font, no offsets and no
// attachments. `rtl` is true for a run that goes from right to left.
pub function (f: Font) with_advances(r: Run, rtl: bool): Run {
  let advances = __alloc_i32(r.glyphs.len());
  let fixed = f.coords.len() == 0;
  for i in 0..r.glyphs.len() {
    let g = r.glyphs[i];
    advances = advances.with(i, if fixed { u16_at(f.data, f.hmtx + 4 * (if g < f.hmetrics { g } else { f.hmetrics - 1 })) } else { f.advance(g) });
  }
  let none = __alloc_i32(r.glyphs.len());
  Run { ...r, pos: Positions { advances: advances, dx: none, dy: none, chain: none, attach: none, rtl: rtl, down: false } }
}

// `r` with the advance of each glyph down a vertical line from the font, and
// no attachments. The offset of each glyph puts its vertical origin on the
// pen.
pub function (f: Font) with_vertical_advances(r: Run): Run {
  let n = r.glyphs.len();
  let (advances, dx, dy) = (__alloc_i32(n), __alloc_i32(n), __alloc_i32(n));
  for i in 0..n {
    let g = r.glyphs[i];
    advances = advances.with(i, f.vertical_advance(g));
    dx = dx.with(i, -(f.advance(g) / 2));
    dy = dy.with(i, -f.vertical_origin(g));
  }
  let none = __alloc_i32(n);
  Run { ...r, pos: Positions { advances: advances, dx: dx, dy: dy, chain: none, attach: none, rtl: false, down: true } }
}

// `r` after the GPOS subtable `st` of type 1 to 6 at the glyph at `i`, whose
// coverage index is `cov`, and the index of the glyph to try next, or -1
// when the subtable does not apply.
function positioned(f: Font, own r: Run, l: Lookup, st: i32, kind: i32, cov: i32, i: i32, a: Apply): (Run, i32) {
  if kind == 1 {
    return single_placed(f, r, st, cov, i);
  }
  if kind == 2 {
    return pair_placed(f, r, l, st, cov, i, a);
  }
  if kind == 3 {
    return cursive_placed(f, r, l, st, cov, i, a);
  }
  if kind >= 4 && kind <= 6 {
    return mark_placed(f, r, l, st, kind, cov, i, a);
  }
  (r, -1)
}

// `p` with the value record of `format` at `at` added to the glyph at `i`.
function valued(own p: Positions, b: [u8], at: i32, format: i32, i: i32): Positions {
  if format == 4 && !p.down {
    let v = i16_at(b, at);
    return if v == 0 { p } else { Positions { ...p, advances: p.advances.with(i, p.advances[i] + v) } };
  }
  if format == 0 {
    return p;
  }
  let dx = p.dx.with(i, p.dx[i] + value_field(b, at, format, 1));
  let dy = p.dy.with(i, p.dy[i] + value_field(b, at, format, 2));
  Positions { ...p, advances: p.advances.with(i, p.advances[i] + value_field(b, at, format, if p.down { 8 } else { 4 })), dx: dx, dy: dy }
}

// A single adjustment: one value record for each glyph, or one for all.
function single_placed(f: Font, own r: Run, st: i32, cov: i32, i: i32): (Run, i32) {
  let b = f.data;
  let format = u16_at(b, st);
  let vf = u16_at(b, st + 4);
  if format != 1 && (format != 2 || cov >= u16_at(b, st + 6)) {
    return (r, -1);
  }
  let at = if format == 1 { st + 6 } else { st + 8 + cov * value_size(vf) };
  (Run { ...r, pos: valued(r.pos, b, at, vf, i) }, i + 1)
}

// A pair adjustment of the glyph at `i` and the next glyph that `l` does
// not skip. The next glyph to try is the second one, or the glyph after
// it when the second one has a value record.
function pair_placed(f: Font, own r: Run, l: Lookup, st: i32, cov: i32, i: i32, a: Apply): (Run, i32) {
  let b = f.data;
  let j = next_any(f, r, l, input_matcher(r, l, a, i), i, 1);
  if j < 0 {
    return (r, -1);
  }
  let vf1 = u16_at(b, st + 4);
  let vf2 = u16_at(b, st + 6);
  let s1 = value_size(vf1);
  let at = pair_record(b, st, cov, r.glyphs[i], r.glyphs[j], s1 + value_size(vf2));
  if at < 0 {
    return (r, -1);
  }
  let p = valued(valued(r.pos, b, at, vf1, i), b, at + s1, vf2, j);
  (Run { ...r, pos: p }, if vf2 != 0 { j + 1 } else { j })
}

// `r` after the prepared lookup `l`, whose subtables are all pair
// adjustments, at each glyph whose mask has a bit of `a.mask`, and whether
// `l` applied at one of them, as `applied_to_each` gives it.
function pairs_placed(f: Font, r: Run, l: Lookup, a: Apply): (Run, bool) {
  let run = r;
  let budget = r.ops;
  let filter = filters_classes(l);
  let changed = false;
  let n = r.glyphs.len();
  let i = 0;
  while i < n && budget > 0 {
    if (run.masks[i] & a.mask) == 0 || filter && skips(f, l, run, i) {
      i += 1;
      continue;
    }
    budget -= 1;
    let (next, at) = placed_at(f, run, l, a, i, filter);
    run = next;
    changed = changed || at >= 0;
    i = if at < 0 { i + 1 } else { at };
  }
  (Run { ...run, ops: budget }, changed)
}

// `r` after `l` at the glyph `i`, and the index of the next glyph to try, or
// -1 when no subtable has the pair.
@inline
function placed_at(f: Font, own r: Run, l: Lookup, a: Apply, i: i32, filter: bool): (Run, i32) {
  let b = f.data;
  let j = -1;
  for s in 0..l.subs.len() {
    let sub = l.subs[s];
    let cov = covered_index(b, l.dense, sub, r.glyphs[i]);
    if cov < 0 {
      continue;
    }
    if j < 0 {
      j = next_pair(f, r, l, a, i, filter);
      if j < 0 {
        return (r, -1);
      }
    }
    let vf1 = u16_at(b, sub.at + 4);
    let vf2 = u16_at(b, sub.at + 6);
    let s1 = value_size(vf1);
    let size = s1 + value_size(vf2);
    let (g1, g2) = (r.glyphs[i], r.glyphs[j]);
    let at = pair_at(b, l.dense, sub, cov, g1, g2, size);
    if at >= 0 {
      return (Run { ...r, pos: valued(valued(r.pos, b, at, vf1, i), b, at + s1, vf2, j) }, if vf2 != 0 { j + 1 } else { j });
    }
  }
  (r, -1)
}

// The glyph that `l` pairs with the glyph at `i`, as `next_any` gives it.
@inline
function next_pair(f: Font, r: Run, l: Lookup, a: Apply, i: i32, filter: bool): i32 {
  let j = i + 1;
  if j < r.glyphs.len() && (r.props[j] & IGNORABLE) == 0 && (r.masks[j] & a.mask) != 0 && !(filter && skips(f, l, r, j)) {
    return j;
  }
  far_pair(f, r, l, a, i)
}

@noinline
function far_pair(f: Font, r: Run, l: Lookup, a: Apply, i: i32): i32 {
  next_any(f, r, l, input_matcher(r, l, a, i), i, 1)
}

// The x and y of the anchor table at `at`, of any format. The contour
// point of format 2 and the device tables of format 3 have no effect.
function anchor(b: [u8], at: i32): (i32, i32) {
  (i16_at(b, at + 2), i16_at(b, at + 4))
}

// The offset of the anchor at `field` of the entry and exit record `k` of
// the cursive subtable at `st`, or -1. The entry is at 0 and the exit at 2.
function cursive_anchor(b: [u8], st: i32, k: i32, field: i32): i32 {
  if k < 0 || k >= u16_at(b, st + 4) {
    return -1;
  }
  let at = u16_at(b, st + 6 + 4 * k + field);
  if at == 0 { -1 } else { st + at }
}

// A cursive attachment: the entry of the glyph at `i` joins the exit of the
// glyph before it, as HarfBuzz joins them.
function cursive_placed(f: Font, own r: Run, l: Lookup, st: i32, cov: i32, i: i32, a: Apply): (Run, i32) {
  let b = f.data;
  let h = next_any(f, r, l, input_matcher(r, l, a, i), i, -1);
  let entry = cursive_anchor(b, st, cov, 0);
  let exit = if h < 0 { -1 } else { cursive_anchor(b, st, coverage(b, st + u16_at(b, st + 2), r.glyphs[h]), 2) };
  if entry < 0 || exit < 0 {
    return (r, -1);
  }
  let (ex, ey) = anchor(b, exit);
  let (nx, ny) = anchor(b, entry);
  let p = r.pos;
  if p.rtl {
    let d = ex + p.dx[h];
    p = Positions { ...p, advances: p.advances.with(h, p.advances[h] - d).with(i, nx + p.dx[i]), dx: p.dx.with(h, p.dx[h] - d) };
  } else {
    let d = nx + p.dx[i];
    p = Positions { ...p, advances: p.advances.with(h, ex + p.dx[h]).with(i, p.advances[i] - d), dx: p.dx.with(i, p.dx[i] - d) };
  }
  let right_to_left = (l.flag & 1) != 0;
  let child = if right_to_left { h } else { i };
  let parent = if right_to_left { i } else { h };
  let y = if right_to_left { ny - ey } else { ey - ny };
  p = reversed_cursive(p, child, parent);
  p = Positions { ...p, attach: p.attach.with(child, 2), chain: p.chain.with(child, parent - child), dy: p.dy.with(child, y) };
  if p.chain[parent] == -p.chain[child] {
    p = Positions { ...p, chain: p.chain.with(parent, 0), dy: p.dy.with(parent, 0) };
  }
  (Run { ...r, pos: p }, i + 1)
}

// `p` with the cursive chain from `i` turned the other way, up to the glyph
// `parent`, so that `i` can attach to `parent`.
function reversed_cursive(own p: Positions, i: i32, parent: i32): Positions {
  let chain = p.chain[i];
  if chain == 0 || p.attach[i] != 2 {
    return p;
  }
  let out = Positions { ...p, chain: p.chain.with(i, 0) };
  let j = i + chain;
  if j == parent || j < 0 || j >= p.chain.len() {
    return out;
  }
  out = reversed_cursive(out, j, parent);
  Positions { ...out, dy: out.dy.with(j, -out.dy[i]), chain: out.chain.with(j, -chain), attach: out.attach.with(j, 2) }
}

// A mark attachment of the mark at `i`: of type 4 to a base, of type 5 to a
// part of a ligature, and of type 6 to the mark before it.
function mark_placed(f: Font, own r: Run, l: Lookup, st: i32, kind: i32, cov: i32, i: i32, a: Apply): (Run, i32) {
  let b = f.data;
  let k = mark_target(f, r, l, st, kind, i, input_matcher(r, l, a, i));
  let idx = if k < 0 { -1 } else { coverage(b, st + u16_at(b, st + 4), r.glyphs[k]) };
  let classes = u16_at(b, st + 6);
  let marks = st + u16_at(b, st + 8);
  let cls = u16_at(b, marks + 2 + 4 * cov);
  let target = if idx < 0 || cov >= u16_at(b, marks) || cls >= classes { -1 } else { target_anchor(b, st + u16_at(b, st + 10), kind, idx, classes, cls, r.ligs[i], r.ligs[k]) };
  if target < 0 {
    return (r, -1);
  }
  let (mx, my) = anchor(b, marks + u16_at(b, marks + 4 + 4 * cov));
  let (ax, ay) = anchor(b, target);
  let p = r.pos;
  let placed = Positions { ...p, dx: p.dx.with(i, ax - mx), dy: p.dy.with(i, ay - my + cross_offset(p, k)), attach: p.attach.with(i, 1), chain: p.chain.with(i, k - i) };
  (Run { ...r, pos: placed }, i + 1)
}

// The y offset of the glyph at `k` now, with the y offsets of the glyphs
// that its cursive joins attach it to. A mark takes it when it attaches to
// `k`, as HarfBuzz 15 does, and does not take a later move of `k` up or
// down.
function cross_offset(p: Positions, k: i32): i32 {
  let off = p.dy[k];
  let j = k;
  let n = 0;
  while p.attach[j] == 2 && p.chain[j] != 0 && n < p.chain.len() {
    j += p.chain[j];
    if j < 0 || j >= p.chain.len() {
      break;
    }
    off += p.dy[j];
    n += 1;
  }
  off
}

// The glyph that the mark at `i` attaches to, or -1. A base or a ligature
// is the glyph before the mark that is not a mark and that `m` takes. A
// base must also be the first part of a multiple substitution, or be in the
// coverage of the subtable `st`. For a mark on a mark, it is the glyph
// before it that the flags of `l` do not skip, when that glyph is a mark of
// the same part of a ligature.
function mark_target(f: Font, r: Run, l: Lookup, st: i32, kind: i32, i: i32, m: Matcher): i32 {
  if kind == 6 {
    let j = next_any(f, r, Lookup { ...l, flag: l.flag & 65521 }, m, i, -1);
    if j < 0 || f.class_at(r, j) != 3 || !same_part(r.ligs[i], r.ligs[j]) {
      return -1;
    }
    return j;
  }
  // HarfBuzz goes on past a glyph that stops other searches.
  let marks = Lookup { ...l, flag: 8, set: -1, marks: NOT_DENSE, only: 0, starts: [] };
  let none = Seq { kind: 0, table: 0, at: 0, n: 0 };
  let j = i - 1;
  while j >= 0 {
    let base = kind == 5 || first_part(f, r, j) || coverage(f.data, st + u16_at(f.data, st + 4), r.glyphs[j]) >= 0;
    if match_at(f, r, marks, m, j, none, -1) > 0 && base {
      return j;
    }
    j -= 1;
  }
  -1
}

// Whether the glyph at `j` is not a later part of a multiple substitution:
// HarfBuzz attaches a mark only to the first part, but stops at a mark in
// the sequence.
function first_part(f: Font, r: Run, j: i32): bool {
  let part = lig_part(r.ligs[j]);
  if (r.props[j] & MULTIPLIED) == 0 || part == 0 || j == 0 {
    return true;
  }
  let h = j - 1;
  f.class_at(r, h) == 3 || (r.props[h] & MULTIPLIED) == 0 || lig_id(r.ligs[j]) != lig_id(r.ligs[h]) || part != lig_part(r.ligs[h]) + 1
}

// Whether two marks with the ligature values `a` and `b` are on the same
// part of a ligature, or one of them is a ligature of marks.
function same_part(a: i32, b: i32): bool {
  let (id1, id2) = (lig_id(a), lig_id(b));
  let (c1, c2) = (lig_part(a), lig_part(b));
  if id1 == id2 {
    return id1 == 0 || c1 == c2;
  }
  id1 > 0 && c1 == 0 || id2 > 0 && c2 == 0
}

// The offset of the anchor of the class `cls` on the glyph of coverage index
// `idx` in the array at `at`, or -1. The array of a ligature has a row for
// each part, and the mark takes the part that `mark` and `lig` give.
function target_anchor(b: [u8], at: i32, kind: i32, idx: i32, classes: i32, cls: i32, mark: i32, lig: i32): i32 {
  if idx >= u16_at(b, at) {
    return -1;
  }
  let table = at;
  let row = idx;
  if kind == 5 {
    table = at + u16_at(b, at + 2 + 2 * idx);
    let parts = u16_at(b, table);
    let same = lig_id(lig) != 0 && lig_id(lig) == lig_id(mark) && lig_part(mark) > 0;
    row = if same { lig_part(mark).min(parts) - 1 } else { parts - 1 };
  }
  let off = if row < 0 { 0 } else { u16_at(b, table + 2 + 2 * (row * classes + cls)) };
  if off == 0 { -1 } else { table + off }
}
```

### `kern table`

A font with no GPOS kerning can have a `kern` table, in the version of OpenType or in that of Apple. `std/shape` applies it as HarfBuzz applies it. Each subtable for horizontal text applies in turn, to each pair of glyphs that are not marks. A right-to-left run takes the pairs in visual order.

Half of the kerning of a pair goes to the advance of the first glyph. The other half goes to the second glyph, which also moves by that half. A cross-stream subtable moves the second glyph up or down. Then each glyph takes the y offset of the glyph before it, as in a cursive join.

The subtables of format 0, 2 and 3 apply. Format 0 holds pairs of glyphs, format 2 classes of glyphs and a table of offsets, and format 3 classes and a table of indices. HarfBuzz rejects a table whose subtables go past its end, and then `std/truetype` reads no subtables. The state machines of format 1 do not apply.

```fern
<<kern table>>=
// The flags of a subtable of the kern table, as `kern_table` gives them.
const KERN_HORIZONTAL: i32 = 1;

const KERN_CROSS: i32 = 2;

const KERN_VARIATION: i32 = 4;

// The count of values for each subtable that `kern_table` gives.
const KERN_FIELDS: i32 = 5;

// The subtables of the kern table at `t`, which ends at `end0`, as HarfBuzz
// reads them. For each one, its offset, the end of its data, its format,
// its flags and the size of its header. A table that HarfBuzz rejects
// gives none. As in HarfBuzz, the data of the last subtable can go past its
// length.
function kern_table(b: [u8], t: i32, end0: i32): i32[] {
  let version = u16_at(b, t);
  let end = end0.min(b.len());
  if t < 0 || t + 8 > end || version > 1 {
    return [];
  }
  if version == 1 { kern_subtables_at(b, t + 8, u32_at(b, t + 4), end, true) } else { kern_subtables_at(b, t + 4, u16_at(b, t + 2), end, false) }
}

// The `n` subtables from `at0` of a kern table that ends at `end`, as
// `kern_table` gives them, of the version of Apple with `apple`.
function kern_subtables_at(b: [u8], at0: i32, n: i32, end: i32, apple: bool): i32[] {
  let none: i32[] = [];
  let head = if apple { 8 } else { 6 };
  let (at, out, i) = (at0, none, 0);
  while i < n {
    let (length, format, coverage) = if apple { (u32_at(b, at), u8_at(b, at + 5), u8_at(b, at + 4)) } else { (u16_at(b, at + 2), u8_at(b, at + 4), u8_at(b, at + 5)) };
    let limit = if i + 1 < n { at + length } else { end };
    if at + head > end || length < head || at + length > end || !kern_subtable_ok(b, at, at + head, format, limit) {
      return none;
    }
    out = out.concat([at, limit, format, kern_flags(coverage, apple), head]);
    at += length;
    i += 1;
  }
  out
}

// The flags of a subtable with the coverage byte `c`.
function kern_flags(c: i32, apple: bool): i32 {
  if apple {
    return (if (c & 0x80) == 0 { KERN_HORIZONTAL } else { 0 }) | (if (c & 0x40) != 0 { KERN_CROSS } else { 0 }) | (if (c & 0x20) != 0 { KERN_VARIATION } else { 0 });
  }
  (if (c & 1) != 0 { KERN_HORIZONTAL } else { 0 }) | (if (c & 4) != 0 { KERN_CROSS } else { 0 })
}

// Whether the subtable at `at` of the format `format`, with its data at
// `d`, stays before `limit`, as HarfBuzz checks it.
function kern_subtable_ok(b: [u8], at: i32, d: i32, format: i32, limit: i32): bool {
  if format == 0 {
    return d + 8 <= limit && d + 8 + 6 * u16_at(b, d) <= limit;
  }
  if format == 2 {
    return d + 8 <= limit && class_table_ok(b, at + u16_at(b, d + 2), limit) && class_table_ok(b, at + u16_at(b, d + 4), limit) && at + u16_at(b, d + 6) <= limit;
  }
  if format == 3 {
    return d + 6 <= limit && d + 6 + 2 * u8_at(b, d + 2) + 2 * u16_at(b, d) + u8_at(b, d + 3) * u8_at(b, d + 4) <= limit;
  }
  true
}

// Whether the class table of format 2 at `at` stays before `limit`.
function class_table_ok(b: [u8], at: i32, limit: i32): bool {
  at + 4 <= limit && at + 4 + 2 * u16_at(b, at + 2) <= limit
}

// Whether the font has a kern table with a subtable.
pub function (f: Font) has_kern_table(): bool {
  f.kern.len() > 0
}

// Whether a subtable of the kern table has the format `format`, or with
// `format` of -1, is cross-stream.
function kern_has(f: Font, format: i32): bool {
  let k = 0;
  while k < f.kern.len() {
    if format < 0 && (f.kern[k + 3] & KERN_CROSS) != 0 || f.kern[k + 2] == format {
      return true;
    }
    k += KERN_FIELDS;
  }
  false
}

// Whether a subtable of the kern table is a state machine, of format 1.
pub function (f: Font) has_kern_machine(): bool {
  kern_has(f, 1)
}

// Whether a subtable of the kern table moves the glyphs up or down.
pub function (f: Font) has_cross_kern(): bool {
  kern_has(f, -1)
}

// `r`, whose glyphs have their advances, after the subtables of the kern
// table for horizontal text, as HarfBuzz applies them.
pub function (f: Font) with_kern_table(r: Run): Run {
  let n = r.glyphs.len();
  let order: i32[] = [];
  for k in 0..n {
    order = order.append(if r.pos.rtl { n - 1 - k } else { k });
  }
  let p = r.pos;
  let chained = false;
  let k = 0;
  while k < f.kern.len() {
    let sub = f.kern.drop(k).take(KERN_FIELDS);
    k += KERN_FIELDS;
    if (sub[3] & KERN_HORIZONTAL) == 0 || (sub[3] & KERN_VARIATION) != 0 || !kern_touches(f, r, sub) {
      continue;
    }
    let cross = (sub[3] & KERN_CROSS) != 0;
    if cross && !chained {
      chained = true;
      p = cross_chained(p);
    }
    p = kerned_by(f, Run { ...r, pos: p }, order, sub, cross);
  }
  Run { ...r, pos: p }
}

// `p` with each glyph attached to the glyph before it in visual order, as
// a cursive join, as HarfBuzz attaches them for a cross-stream subtable.
function cross_chained(own p: Positions): Positions {
  let n = p.chain.len();
  let chain: i32[] = [];
  let attach: i32[] = [];
  for _ in 0..n {
    chain = chain.append(if p.rtl { 1 } else { -1 });
    attach = attach.append(2);
  }
  Positions { ...p, chain: chain, attach: attach }
}

// Whether a glyph of `r` is a first glyph of the subtable `sub`, which
// HarfBuzz asks before it applies the subtable.
function kern_touches(f: Font, r: Run, sub: i32[]): bool {
  let b = f.data;
  let (at, d, format) = (sub[0], sub[0] + sub[4], sub[2]);
  if format == 3 {
    return u16_at(b, d) > 0;
  }
  if format != 0 && format != 2 {
    return false;
  }
  for g in r.glyphs {
    if format == 0 && first_of_pair(b, d, g) || format == 2 && kern_class(b, at + u16_at(b, d + 2), g) >= 0 {
      return true;
    }
  }
  false
}

// Whether glyph `g` is the first glyph of a pair of the subtable of format 0
// with its data at `d`.
function first_of_pair(b: [u8], d: i32, g: i32): bool {
  let lo = 0;
  let hi = u16_at(b, d);
  while lo < hi {
    let mid = (lo + hi) / 2;
    if u16_at(b, d + 8 + 6 * mid) < g {
      lo = mid + 1;
    } else {
      hi = mid;
    }
  }
  lo < u16_at(b, d) && u16_at(b, d + 8 + 6 * lo) == g
}

// The class of glyph `g` in the class table of format 2 at `at`, or -1 when
// the table does not hold it.
function kern_class(b: [u8], at: i32, g: i32): i32 {
  let i = g - u16_at(b, at);
  if i < 0 || i >= u16_at(b, at + 2) {
    return -1;
  }
  let c = u16_at(b, at + 4 + 2 * i);
  if c == 1 { -1 } else { c }
}

// The positions of `r` after the subtable `sub`, for the glyphs in the
// visual order `order`. A pair is a glyph and the next glyph that is not a
// mark and not default ignorable.
function kerned_by(f: Font, r: Run, order: i32[], sub: i32[], cross: bool): Positions {
  let p = r.pos;
  let marks = Lookup { kind: 0, flag: 8, at: 0, count: 0, set: -1, table: 0, gpos: true, subs: [], dense: [], seconds: EACH_GLYPH, products: EACH_GLYPH, marks: NOT_DENSE, only: 0, starts: [] };
  let idx = 0;
  while idx < order.len() {
    let j = idx + 1;
    while j < order.len() && (skipped(f, marks, r, order[j]) || is_ignorable(r.props[order[j]])) {
      j += 1;
    }
    if j >= order.len() {
      break;
    }
    let (a, c) = (order[idx], order[j]);
    let kern = kern_value(f.data, sub, r.glyphs[a], r.glyphs[c]);
    if kern != 0 && cross {
      p = Positions { ...p, dy: p.dy.with(c, kern) };
    } else if kern != 0 {
      let half = kern >> 1;
      let rest = kern - half;
      p = Positions { ...p, advances: p.advances.with(a, p.advances[a] + half).with(c, p.advances[c] + rest), dx: p.dx.with(c, p.dx[c] + rest) };
    }
    idx = j;
  }
  p
}

// The kerning of the glyphs `g1` and `g2` in the subtable `sub`.
function kern_value(b: [u8], sub: i32[], g1: i32, g2: i32): i32 {
  let (at, limit, format, d) = (sub[0], sub[1], sub[2], sub[0] + sub[4]);
  if format == 0 {
    return pair_kern(b, d, g1 << 16 | g2);
  }
  if format == 2 {
    let l = kern_class(b, at + u16_at(b, d + 2), g1);
    let r = kern_class(b, at + u16_at(b, d + 4), g2);
    let array = u16_at(b, d + 6);
    if l < 0 || r < 0 || l + r < array {
      return 0;
    }
    let v = at + array + 2 * ((l + r - array) / 2);
    return if v + 2 <= limit { i16_at(b, v) } else { 0 };
  }
  class_kern(b, d, g1, g2)
}

// The kerning of the pair `key`, the first glyph and the second, in the
// sorted pairs of the subtable of format 0 with its data at `d`.
function pair_kern(b: [u8], d: i32, key: i32): i32 {
  let lo = 0;
  let hi = u16_at(b, d) - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let at = d + 8 + 6 * mid;
    let k = u32_at(b, at);
    if key < k {
      hi = mid - 1;
    } else if key > k {
      lo = mid + 1;
    } else {
      return i16_at(b, at + 4);
    }
  }
  0
}

// The kerning of `g1` and `g2` in the subtable of format 3 with its data at
// `d`. A glyph past the classes has the class 0.
function class_kern(b: [u8], d: i32, g1: i32, g2: i32): i32 {
  let glyphs = u16_at(b, d);
  let (values, lefts, rights) = (u8_at(b, d + 2), u8_at(b, d + 3), u8_at(b, d + 4));
  let left = d + 6 + 2 * values;
  let right = left + glyphs;
  let lc = if g1 < glyphs { u8_at(b, left + g1) } else { 0 };
  let rc = if g2 < glyphs { u8_at(b, right + g2) } else { 0 };
  if lc >= lefts || rc >= rights {
    return 0;
  }
  let index = u8_at(b, right + glyphs + lc * rights + rc);
  if index < values { i16_at(b, d + 6 + 2 * index) } else { 0 }
}
```

### `variations`

A variable font holds the outlines of its default design. For each glyph the `gvar` table holds lists of changes to the points, and each list applies in a region of the axes. The four points after the last point of a glyph are not on the outline. The first two hold the origin and the advance.

```fern
<<variations>>=
function fixed_at(b: [u8], at: i32): f64 {
  i16_at(b, at) as f64 + u16_at(b, at + 2) as f64 / 65536.0
}

// The index of the axis `tag`, or -1.
function axis_index(f: Font, tag: string): i32 {
  if f.fvar < 0 || tag.len() != 4 {
    return -1;
  }
  let b = f.data;
  let first = f.fvar + u16_at(b, f.fvar + 4);
  let size = u16_at(b, f.fvar + 10);
  for i in 0..u16_at(b, f.fvar + 8) {
    let r = first + size * i;
    if u8_at(b, r) == tag[0] as i32 && u8_at(b, r + 1) == tag[1] as i32 && u8_at(b, r + 2) == tag[2] as i32 && u8_at(b, r + 3) == tag[3] as i32 {
      return i;
    }
  }
  -1
}

// True when the font has the axis `tag`, such as "wght" for the weight.
pub function (f: Font) has_axis(tag: string): bool {
  axis_index(f, tag) >= 0
}

// The place of `value` on axis `i`: -1 at the least value of the axis, 0 at
// the default and 1 at the greatest.
function normalized(f: Font, i: i32, value: f64): f64 {
  let r = f.fvar + u16_at(f.data, f.fvar + 4) + u16_at(f.data, f.fvar + 10) * i;
  let low = fixed_at(f.data, r + 4);
  let base = fixed_at(f.data, r + 8);
  let high = fixed_at(f.data, r + 12);
  let v = value;
  if v < low {
    v = low;
  }
  if v > high {
    v = high;
  }
  if v < base && base > low {
    return (v - base) / (base - low);
  }
  if v > base && high > base {
    return (v - base) / (high - base);
  }
  0.0
}

// The place `v` on axis `i` after the segment map of the `avar` table.
function avar_map(b: [u8], avar: i32, i: i32, v: f64): f64 {
  if avar < 0 || i >= u16_at(b, avar + 6) {
    return v;
  }
  let p = avar + 8;
  for k in 0..i {
    p = p + 2 + 4 * u16_at(b, p);
  }
  for k in 1..u16_at(b, p) {
    let r = p + 2 + 4 * k;
    let from0 = f2dot14(b, r - 4);
    let from1 = f2dot14(b, r);
    if v <= from1 && from1 > from0 {
      return f2dot14(b, r - 2) + (v - from0) * (f2dot14(b, r + 2) - f2dot14(b, r - 2)) / (from1 - from0);
    }
  }
  v
}

// The font at `value` on the axis `tag`, in the units of the axis: 400 to
// 700 for the weights from regular to bold on "wght". The other axes keep
// their places. A font with no such axis stays as it is.
pub function (f: Font) at_axis(tag: string, value: f64): Font {
  let at = axis_index(f, tag);
  if at < 0 {
    return f;
  }
  let coords: f64[] = [];
  for i in 0..u16_at(f.data, f.fvar + 8) {
    let c = 0.0;
    if i < f.coords.len() {
      c = f.coords[i];
    }
    if i == at {
      c = avar_map(f.data, f.avar, i, normalized(f, i, value));
    }
    coords = coords.append(c);
  }
  Font { ...f, coords: coords }
}

// The part of a region that applies at the place `v` on one axis. The
// region starts at `s`, has its peak at `p` and ends at `e`.
function axis_scalar(s: f64, p: f64, e: f64, v: f64): f64 {
  if p == 0.0 || s > p || p > e || s < 0.0 && e > 0.0 {
    return 1.0;
  }
  if v < s || v > e {
    return 0.0;
  }
  if v == p {
    return 1.0;
  }
  if v < p {
    return (v - s) / (p - s);
  }
  (e - v) / (e - p)
}

// The part of a tuple of `gvar` that applies to the font. `peak` is the
// offset of the peak of each axis. `mid` is the offset of the start and
// then the end of each axis, or -1 for a region from the default to the
// peak.
function tuple_scalar(f: Font, peak: i32, mid: i32): f64 {
  let n = f.coords.len();
  let out = 1.0;
  for a in 0..n {
    let p = f2dot14(f.data, peak + 2 * a);
    let s = p.min(0.0);
    let e = p.max(0.0);
    if mid >= 0 {
      s = f2dot14(f.data, mid + 2 * a);
      e = f2dot14(f.data, mid + 2 * n + 2 * a);
    }
    out = out * axis_scalar(s, p, e, f.coords[a]);
  }
  out
}

// A list of point numbers from the font. `every` is true for the list that
// names each point of the glyph. `next` is the offset after the list.
struct PointList { points: i32[], every: bool, next: i32 }

function packed_points(b: [u8], at: i32): PointList {
  let n = u8_at(b, at);
  let p = at + 1;
  if n == 0 {
    return PointList { points: [], every: true, next: p };
  }
  if (n & 128) != 0 {
    n = (n & 127) << 8 | u8_at(b, p);
    p += 1;
  }
  let out: i32[] = [];
  let v = 0;
  while out.len() < n {
    let control = u8_at(b, p);
    p += 1;
    for r in 0..(control & 127) + 1 {
      if (control & 128) != 0 {
        v += u16_at(b, p);
        p += 2;
      } else {
        v += u8_at(b, p);
        p += 1;
      }
      out = out.append(v);
    }
  }
  PointList { points: out, every: false, next: p }
}

// `count` packed deltas from `at`, or some more where the last run is
// longer.
function packed_deltas(b: [u8], at: i32, count: i32): i32[] {
  let out: i32[] = [];
  let p = at;
  while out.len() < count {
    let control = u8_at(b, p);
    p += 1;
    for r in 0..(control & 63) + 1 {
      let d = 0;
      if (control & 128) != 0 {
        d = 0;
      } else if (control & 64) != 0 {
        d = i16_at(b, p);
        p += 2;
      } else {
        d = u8_at(b, p) << 24 >> 24;
        p += 1;
      }
      out = out.append(d);
    }
  }
  out
}

function zeros(n: i32): f64[] {
  let out: f64[] = [];
  for i in 0..n {
    out = out.append(0.0);
  }
  out
}

// The delta of a point at the coordinate `c` that the tuple does not name,
// between the named points at `ca` and `cb` with the deltas `da` and `db`.
function between(c: i32, ca: i32, cb: i32, da: f64, db: f64): f64 {
  if ca == cb {
    if da == db {
      return da;
    }
    return 0.0;
  }
  let (lo, hi, dlo, dhi) = (ca, cb, da, db);
  if cb < ca {
    lo = cb;
    hi = ca;
    dlo = db;
    dhi = da;
  }
  if c <= lo {
    return dlo;
  }
  if c >= hi {
    return dhi;
  }
  dlo + (c - lo) as f64 * (dhi - dlo) / ((hi - lo) as f64)
}

// Gives each point of the contour from `first` to `last` that the tuple
// does not name a delta from the named points before it and after it. `cs`
// holds the coordinates of the default design.
function fill_contour(own d: f64[], named: bool[], cs: i32[], first: i32, last: i32): f64[] {
  let ts: i32[] = [];
  for i in first..last + 1 {
    if named[i] {
      ts = ts.append(i);
    }
  }
  let out = d;
  for k in 0..ts.len() {
    let a = ts[k];
    let b = ts[(k + 1) % ts.len()];
    let i = a;
    for step in first..last {
      i += 1;
      if i > last {
        i = first;
      }
      if i == b {
        break;
      }
      let da = out[a];
      let db = out[b];
      out = out.with(i, between(cs[i], cs[a], cs[b], da, db));
    }
  }
  out
}

function fill(own d: f64[], named: bool[], cs: i32[], ends: i32[]): f64[] {
  let out = d;
  let first = 0;
  for e in ends {
    if e >= first && e < cs.len() {
      out = fill_contour(out, named, cs, first, e);
    }
    first = e + 1;
  }
  out
}

// The deltas of one coordinate of a tuple for each point of the glyph.
// `values` holds a delta for each of `points`, from `from`.
function tuple_deltas(l: PointList, values: i32[], from: i32, cs: i32[], ends: i32[]): f64[] {
  let total = cs.len() + 4;
  let out: f64[] = [];
  if l.every {
    for i in 0..total {
      out = out.append(values[from + i] as f64);
    }
    return out;
  }
  out = zeros(total);
  let named: bool[] = [];
  for i in 0..total {
    named = named.append(false);
  }
  for k in 0..l.points.len() {
    let i = l.points[k];
    if i < total {
      out = out.with(i, values[from + k] as f64);
      named = named.with(i, true);
    }
  }
  fill(out, named, cs, ends)
}

function add_scaled(own sum: f64[], d: f64[], s: f64): f64[] {
  let out = sum;
  for i in 0..d.len() {
    let old = out[i];
    out = out.with(i, old + s * d[i]);
  }
  out
}

// The offset of the variation data of glyph `g` in the font, or -1.
function gvar_data(f: Font, g: i32): i32 {
  let b = f.data;
  let gv = f.gvar;
  if gv < 0 || g >= u16_at(b, gv + 12) || u16_at(b, gv + 4) != f.coords.len() {
    return -1;
  }
  let start = 0;
  let end = 0;
  if (u16_at(b, gv + 14) & 1) != 0 {
    start = u32_at(b, gv + 20 + 4 * g);
    end = u32_at(b, gv + 24 + 4 * g);
  } else {
    start = 2 * u16_at(b, gv + 20 + 2 * g);
    end = 2 * u16_at(b, gv + 22 + 2 * g);
  }
  if end <= start {
    return -1;
  }
  gv + u32_at(b, gv + 16) + start
}

// The change to the x and the y of each point of glyph `g`, and of its four
// points that are not on the outline, at the place of the font. `room` is
// the count of points that the outline can still read. A tuple takes one of
// them, one more for each 256 points and axes of the glyph, and one more for
// each 256 points that it lists. The tuples after the last one with room do
// not apply. The third result is the room left.
function glyph_deltas(f: Font, g: i32, o: Outline, room: i32): (f64[], f64[], i32) {
  let total = o.xs.len() + 4;
  let dx = zeros(total);
  let dy = zeros(total);
  if f.coords.len() == 0 {
    return (dx, dy, room);
  }
  let d = gvar_data(f, g);
  if d < 0 {
    return (dx, dy, room);
  }
  let b = f.data;
  let axes = f.coords.len();
  let count = u16_at(b, d);
  let data = d + u16_at(b, d + 2);
  let shared = PointList { points: [], every: true, next: data };
  if (count & 32768) != 0 {
    shared = packed_points(b, data);
    data = shared.next;
  }
  let h = d + 4;
  let left = room;
  let cost = 1 + (total + axes) / 256;
  for t in 0..count & 4095 {
    if left < cost {
      return (dx, dy, 0);
    }
    left -= cost;
    let size = u16_at(b, h);
    let index = u16_at(b, h + 2);
    h += 4;
    let peak = f.gvar + u32_at(b, f.gvar + 8) + 2 * axes * (index & 4095);
    if (index & 32768) != 0 {
      peak = h;
      h += 2 * axes;
    }
    let mid = -1;
    if (index & 16384) != 0 {
      mid = h;
      h += 4 * axes;
    }
    let s = tuple_scalar(f, peak, mid);
    if s != 0.0 {
      let l = PointList { points: shared.points, every: shared.every, next: data };
      if (index & 8192) != 0 {
        l = packed_points(b, data);
      }
      let n = l.points.len();
      if l.every {
        n = total;
      }
      left -= l.points.len() / 256;
      if left < 0 {
        return (dx, dy, 0);
      }
      let values = packed_deltas(b, l.next, 2 * n);
      dx = add_scaled(dx, tuple_deltas(l, values, 0, o.xs, o.ends), s);
      dy = add_scaled(dy, tuple_deltas(l, values, n, o.ys, o.ends), s);
    }
    data += size;
  }
  (dx, dy, left)
}

// The part of region `region` of the list at `regions` that applies to the
// font.
function region_scalar(f: Font, regions: i32, region: i32): f64 {
  let axes = u16_at(f.data, regions);
  if axes != f.coords.len() || region >= u16_at(f.data, regions + 2) {
    return 0.0;
  }
  let r = regions + 4 + 6 * axes * region;
  let out = 1.0;
  for a in 0..axes {
    out = out * axis_scalar(f2dot14(f.data, r + 6 * a), f2dot14(f.data, r + 6 * a + 2), f2dot14(f.data, r + 6 * a + 4), f.coords[a]);
  }
  out
}

// The delta of item `inner` of the data `outer` of the variation store at
// `store`.
function store_delta(f: Font, store: i32, outer: i32, inner: i32): f64 {
  let b = f.data;
  if outer >= u16_at(b, store + 6) {
    return 0.0;
  }
  let d = store + u32_at(b, store + 8 + 4 * outer);
  let regions = u16_at(b, d + 4);
  let words = u16_at(b, d + 2) & 32767;
  let wide = 1;
  if (u16_at(b, d + 2) & 32768) != 0 {
    wide = 2;
  }
  if inner >= u16_at(b, d) || words > regions {
    return 0.0;
  }
  let p = d + 6 + 2 * regions + inner * wide * (words + regions);
  let sum = 0.0;
  for r in 0..regions {
    let size = wide;
    if r < words {
      size = 2 * wide;
    }
    let v = u8_at(b, p) << 24 >> 24;
    if size == 2 {
      v = i16_at(b, p);
    } else if size == 4 {
      v = u32_at(b, p);
    }
    p += size;
    sum += v as f64 * region_scalar(f, store + u32_at(b, store + 2), u16_at(b, d + 6 + 2 * r));
  }
  sum
}

// The data and the item of glyph `g` in the index map at `m`.
function delta_index(b: [u8], m: i32, g: i32): (i32, i32) {
  let format = u8_at(b, m + 1);
  let count = u16_at(b, m + 2);
  let data = m + 4;
  if u8_at(b, m) == 1 {
    count = u32_at(b, m + 2);
    data = m + 6;
  }
  if count <= 0 {
    return (0, g);
  }
  let size = ((format & 48) >> 4) + 1;
  let i = g;
  if i >= count {
    i = count - 1;
  }
  let at = data + size * i;
  let entry = 0;
  for k in 0..size {
    entry = entry << 8 | u8_at(b, at + k);
  }
  let bits = (format & 15) + 1;
  (entry >> bits, entry & (1 << bits) - 1)
}

// The change to the advance of glyph `g` at the place of the font: from the
// `HVAR` table, or from the points of `gvar` in a font with no such table.
// With `down`, it is the change to the advance down a vertical line, and the
// table is `VVAR`.
function advance_delta(f: Font, g: i32, down: bool): f64 {
  let at = if down { f.vvar } else { f.hvar };
  if at >= 0 {
    return mapped_delta(f, at, 8, g);
  }
  let (dx, dy, n) = point_deltas(f, g);
  if down { dy[n + 2] - dy[n + 3] } else { dx[n + 1] - dx[n] }
}

// The change to a metric of glyph `g` in the `HVAR` or `VVAR` table at
// `at`. The offset of the map of the metric is at `field` in the table. The
// advances have a record for each glyph when the table has no such map, and
// each other metric then has no change.
function mapped_delta(f: Font, at: i32, field: i32, g: i32): f64 {
  let map = u32_at(f.data, at + field);
  if map == 0 && field != 8 {
    return 0.0;
  }
  let (outer, inner) = if map == 0 { (0, g) } else { delta_index(f.data, at + map, g) };
  store_delta(f, at + u32_at(f.data, at + 4), outer, inner)
}

// The changes that `gvar` makes to the points of glyph `g`, and the count of
// the points of its outline. The four points after them are the left and
// the right end of the advance, and the top and the bottom end of the
// advance in a vertical line.
function point_deltas(f: Font, g: i32): (f64[], f64[], i32) {
  let b = f.data;
  let (at, end) = glyph_span(f, g);
  let o = Outline { xs: [], ys: [], flags: [], ends: [] };
  if at >= 0 && i16_at(b, at) < 0 {
    o = part_outline(parts(b, at + 10, MAX_GLYPH_POINTS));
  } else if at >= 0 {
    o = simple(b, at, end, i16_at(b, at));
  }
  let (dx, dy, _) = glyph_deltas(f, g, o, MAX_GLYPH_POINTS);
  (dx, dy, o.xs.len())
}
```

### `outlines`

```fern
<<outlines>>=
// A point of an outline, in font units, on the curve or a control point.
// Two control points of a cubic curve of CFF come in a row, and each has
// `cubic`.
struct Point { x: f64, y: f64, on: bool, cubic: bool }

// The points of a simple glyph in font units, the flags of each, and the
// last point of each contour. For a composite glyph, the points are the
// offsets of the parts.
struct Outline { xs: i32[], ys: i32[], flags: i32[], ends: i32[] }

// The start and exclusive end of the glyph, or (-1, -1) for an absent outline.
function glyph_span(f: Font, g: i32): (i32, i32) {
  if g < 0 || g >= f.glyphs {
    return (-1, -1);
  }
  let b = f.data;
  let start = 0;
  let end = 0;
  if f.long_loca {
    start = u32_at(b, f.loca + 4 * g);
    end = u32_at(b, f.loca + 4 * g + 4);
  } else {
    start = 2 * u16_at(b, f.loca + 2 * g);
    end = 2 * u16_at(b, f.loca + 2 * g + 2);
  }
  if f.glyf < 0 || start < 0 || end < 10 || start > end - 10 || end > b.len() - f.glyf {
    return (-1, -1);
  }
  (f.glyf + start, f.glyf + end)
}

// The most points that the outline of one glyph can read: the points of its
// simple glyphs, and each part of its composite glyphs. A font counts the
// points of a glyph in 16 bits. A composite glyph of a hostile font can name
// the same part many times at each depth.
const MAX_GLYPH_POINTS: i32 = 65536;

// The contours of glyph `g`, each a list of points.
function contours(f: Font, g: i32): Point[][] {
  let (cs, _) = contours_read(f, g);
  if f.slant == 0.0 {
    return cs;
  }
  let out: Point[][] = [];
  for c in cs {
    let moved: Point[] = [];
    for p in c {
      moved = moved.append(Point { ...p, x: p.x + f.slant * p.y });
    }
    out = out.append(moved);
  }
  out
}

// The font with each point of its outlines moved to the right by `by` of
// its height above the baseline. A font with no italic design shows
// italic text at 0.25, as Android does. The advances stay as they are.
pub function (f: Font) slanted(by: f64): Font {
  Font { ...f, slant: by }
}

// The contours of glyph `g`, and the count of points, or of charstring
// operators, that the read took.
function contours_read(f: Font, g: i32): (Point[][], i32) {
  if f.cff.charstrings >= 0 {
    return cff_contours(f, g);
  }
  let (cs, left, origin) = contours_within(f, g, 0, MAX_GLYPH_POINTS);
  (moved_left(cs, origin), MAX_GLYPH_POINTS - left)
}

// `cs` with each point moved to the left by `by`.
function moved_left(own cs: Point[][], by: f64): Point[][] {
  if by == 0.0 {
    return cs;
  }
  let out: Point[][] = [];
  for c in cs {
    let moved: Point[] = [];
    for p in c {
      moved = moved.append(Point { ...p, x: p.x - by });
    }
    out = out.append(moved);
  }
  out
}

// The x of the origin of glyph `g`, whose data is at `at`, in the
// coordinates of its points. It is the left side of the box of the glyph
// less its left side bearing. A glyph with no data has a box at 0.
function origin_of(f: Font, g: i32, at: i32): f64 {
  if g < 0 || g >= f.glyphs {
    return 0.0;
  }
  let left = if at >= 0 { i16_at(f.data, at + 2) } else { 0 };
  (left - left_bearing(f, g, left)) as f64
}

// The contours of glyph `g` and the points that remain of `room`. A glyph
// with more points than `room` gives no contours. `depth` stops composite
// glyphs that refer to themselves. The third result is the x of the origin
// of the glyph at the place of the font, in the coordinates of its points.
function contours_within(f: Font, g: i32, depth: i32, room: i32): (Point[][], i32, f64) {
  let (at, end) = glyph_span(f, g);
  if at < 0 || depth > 8 || room <= 0 {
    return ([], room, origin_of(f, g, at));
  }
  let n = i16_at(f.data, at);
  if n < 0 {
    return composite(f, g, at, depth, room);
  }
  let size = simple_size(f.data, at, end, n);
  if room < size {
    return ([], 0, 0.0);
  }
  let o = simple(f.data, at, end, n);
  let (dx, dy, left) = glyph_deltas(f, g, o, room - size.max(1));
  let pts: Point[] = [];
  for i in 0..o.xs.len() {
    pts = pts.append(Point { x: o.xs[i] as f64 + dx[i], y: o.ys[i] as f64 + dy[i], on: (o.flags[i] & 1) != 0, cubic: false });
  }
  (split_contours(pts, o.ends), left, origin_of(f, g, at) + dx[o.xs.len()])
}

// The points that the simple glyph at `at` with `n` contours says it has.
// `simple` reads no more than these points and the ends of its contours.
function simple_size(b: [u8], at: i32, end: i32, n: i32): i32 {
  if n == 0 || end - at < 12 + 2 * n {
    return 0;
  }
  (u16_at(b, at + 8 + 2 * n) + 1).max(n)
}

function simple(b: [u8], at: i32, end: i32, n: i32): Outline {
  let empty = Outline { xs: [], ys: [], flags: [], ends: [] };
  if n == 0 || end - at < 12 + 2 * n {
    return empty;
  }
  let ends: i32[] = [];
  let last = -1;
  for i in 0..n {
    let point = u16_at(b, at + 10 + 2 * i);
    if point <= last {
      return empty;
    }
    ends = ends.append(point);
    last = point;
  }
  let count = last + 1;
  let p = at + 10 + 2 * n;
  let skip = u16_at(b, p);
  if skip > end - p - 2 {
    return empty;
  }
  let (flags, p1) = read_flags(b, p + 2 + skip, end, count);
  if flags.len() != count {
    return empty;
  }
  let (xs, p2) = read_coords(b, p1, end, flags, 2, 16);
  if xs.len() != count {
    return empty;
  }
  let (ys, _) = read_coords(b, p2, end, flags, 4, 32);
  if ys.len() != count {
    return empty;
  }
  Outline { xs: xs, ys: ys, flags: flags, ends: ends }
}

// The flags of `count` points from `p`, with their repeats, and the offset
// after them.
function read_flags(b: [u8], at: i32, end: i32, count: i32): (i32[], i32) {
  let flags: i32[] = [];
  let p = at;
  while flags.len() < count && p < end {
    let fl = u8_at(b, p);
    p += 1;
    flags = flags.append(fl);
    if (fl & 8) != 0 {
      if p == end {
        return ([], p);
      }
      let rep = u8_at(b, p);
      if rep > count - flags.len() {
        return ([], p);
      }
      p += 1;
      for r in 0..rep {
        flags = flags.append(fl);
      }
    }
  }
  (flags, p)
}

// The x or the y coordinates of the points, and the offset after them. The
// flag bit `short` marks one byte, and `same` marks a positive byte, or no
// change for a coordinate of two bytes.
function read_coords(b: [u8], at: i32, end: i32, flags: i32[], short: i32, same: i32): (i32[], i32) {
  let out: i32[] = [];
  let v = 0;
  let p = at;
  for i in 0..flags.len() {
    let fl = flags[i];
    if (fl & short) != 0 {
      if p >= end {
        return ([], p);
      }
      let d = u8_at(b, p);
      p += 1;
      if (fl & same) == 0 {
        d = -d;
      }
      v += d;
    } else if (fl & same) == 0 {
      if end - p < 2 {
        return ([], p);
      }
      v += i16_at(b, p);
      p += 2;
    }
    out = out.append(v);
  }
  (out, p)
}

// The points split into contours at the last point of each.
function split_contours(pts: Point[], ends: i32[]): Point[][] {
  let out: Point[][] = [];
  let first = 0;
  for e in ends {
    let c: Point[] = [];
    for i in first..e + 1 {
      if i < pts.len() {
        c = c.append(pts[i]);
      }
    }
    out = out.append(c);
    first = e + 1;
  }
  out
}

// A part of a composite glyph: the glyph, its offset, its matrix, and the
// offset of the next part in the font, or -1 after the last part. With
// `metrics`, the composite glyph has the origin of this part.
struct Part { glyph: i32, dx: i32, dy: i32, a: f64, b: f64, c: f64, d: f64, metrics: bool, next: i32 }

function read_part(b: [u8], at0: i32): Part {
  let flags = u16_at(b, at0);
  let at = at0 + 4;
  let dx = 0;
  let dy = 0;
  if (flags & 1) != 0 {
    dx = i16_at(b, at);
    dy = i16_at(b, at + 2);
    at += 4;
  } else {
    dx = u8_at(b, at) << 24 >> 24;
    dy = u8_at(b, at + 1) << 24 >> 24;
    at += 2;
  }
  if (flags & 2) == 0 {
    // The parts join at points, not at offsets: not supported.
    dx = 0;
    dy = 0;
  }
  let (a, bb, c, d) = (1.0, 0.0, 0.0, 1.0);
  if (flags & 8) != 0 {
    a = f2dot14(b, at);
    d = a;
    at += 2;
  } else if (flags & 64) != 0 {
    a = f2dot14(b, at);
    d = f2dot14(b, at + 2);
    at += 4;
  } else if (flags & 128) != 0 {
    a = f2dot14(b, at);
    bb = f2dot14(b, at + 2);
    c = f2dot14(b, at + 4);
    d = f2dot14(b, at + 6);
    at += 8;
  }
  if (flags & 32) == 0 {
    at = -1;
  }
  Part { glyph: u16_at(b, at0 + 2), dx: dx, dy: dy, a: a, b: bb, c: c, d: d, metrics: (flags & 512) != 0, next: at }
}

// The first `most` parts of the composite glyph at `at`.
function parts(b: [u8], at: i32, most: i32): Part[] {
  let out: Part[] = [];
  let next = at;
  while next >= 0 && next < b.len() && out.len() < most {
    let part = read_part(b, next);
    out = out.append(part);
    next = part.next;
  }
  out
}

// The offsets of the parts as an outline: each part is a point and a
// contour of its own.
function part_outline(ps: Part[]): Outline {
  let o = Outline { xs: [], ys: [], flags: [], ends: [] };
  for i in 0..ps.len() {
    o = Outline { xs: o.xs.append(ps[i].dx), ys: o.ys.append(ps[i].dy), flags: o.flags, ends: o.ends.append(i) };
  }
  o
}

// A composite glyph: the contours of its parts, each moved and scaled, and
// the points that remain of `room`. The data of the glyph is at `at`. The
// third result is the x of its origin, as `contours_within` gives it.
function composite(f: Font, g: i32, at: i32, depth: i32, room: i32): (Point[][], i32, f64) {
  let out: Point[][] = [];
  let ps = parts(f.data, at + 10, room);
  let (ddx, ddy, left) = glyph_deltas(f, g, part_outline(ps), room - ps.len());
  let origin = origin_of(f, g, at) + ddx[ps.len()];
  for i in 0..ps.len() {
    if left <= 0 {
      break;
    }
    let q = ps[i];
    let dx = q.dx as f64 + ddx[i];
    let dy = q.dy as f64 + ddy[i];
    let (inner, after, within) = contours_within(f, q.glyph, depth + 1, left);
    left = after;
    if q.metrics {
      origin = within;
    }
    for part in inner {
      let moved: Point[] = [];
      for p in part {
        moved = moved.append(Point { x: q.a * p.x + q.c * p.y + dx, y: q.b * p.x + q.d * p.y + dy, on: p.on, cubic: p.cubic });
      }
      out = out.append(moved);
    }
  }
  (out, left, origin)
}

function f2dot14(b: [u8], at: i32): f64 {
  i16_at(b, at) as f64 / 16384.0
}
```

### `cff outlines`

A CFF table holds INDEX structures. An INDEX has a count, the size of an offset, the offsets of its items from 1, and the data of its items. A DICT is a list of operands, each list before its operator. A Type 2 charstring is a program for a stack machine: each number goes on the stack, and each operator takes the numbers of the stack. A subroutine is a charstring that another charstring calls by its biased number.

The first operator that clears the stack can take one more number than it needs: the width of the glyph. The widths come from `hmtx`, so the interpreter drops that number.

```fern
<<cff outlines>>=
// The number of `size` bytes at `at`, high byte first.
function offset_at(b: [u8], at: i32, size: i32): i32 {
  let v = 0;
  for i in 0..size {
    v = v << 8 | u8_at(b, at + i);
  }
  v
}

// The count of the INDEX at `at`, whose count has `cb` bytes. An INDEX
// whose offsets are not all in the bytes has no item.
function index_count(b: [u8], at: i32, cb: i32): i32 {
  let n = offset_at(b, at, cb);
  let size = u8_at(b, at + cb);
  let room = b.len() - at - cb - 1;
  if at < 0 || n <= 0 || size < 1 || size > 4 || (n as i64 + 1i64) * (size as i64) > room as i64 {
    return 0;
  }
  n
}

// The start and the end of item `i` of the INDEX at `at`. An item that
// is not in the bytes gives an empty item at 0.
function index_item(b: [u8], at: i32, cb: i32, i: i32): (i32, i32) {
  let n = index_count(b, at, cb);
  if i < 0 || i >= n {
    return (0, 0);
  }
  let size = u8_at(b, at + cb);
  let offsets = at + cb + 1;
  let data = offsets - 1 + (n + 1) * size;
  let start = data + offset_at(b, offsets + i * size, size);
  let end = data + offset_at(b, offsets + (i + 1) * size, size);
  if start < offsets || end < start || end > b.len() {
    return (0, 0);
  }
  (start, end)
}

// The offset after the INDEX at `at`.
function index_end(b: [u8], at: i32, cb: i32): i32 {
  let n = index_count(b, at, cb);
  if n == 0 {
    return at + cb;
  }
  let (_, end) = index_item(b, at, cb, n - 1);
  end
}

// The operand of a DICT at `i` and the offset after it. A real number
// counts as 0.
function dict_operand(b: [u8], i: i32): (i32, i32) {
  let b0 = u8_at(b, i);
  if b0 == 28 {
    return (i16_at(b, i + 1), i + 3);
  }
  if b0 == 29 {
    return (u32_at(b, i + 1), i + 5);
  }
  if b0 == 30 {
    return (0, real_end(b, i + 1));
  }
  short_number(b, i)
}

// A number of one or two bytes, the same in a DICT and in a charstring.
function short_number(b: [u8], i: i32): (i32, i32) {
  let b0 = u8_at(b, i);
  if b0 <= 246 {
    return (b0 - 139, i + 1);
  }
  if b0 <= 250 {
    return ((b0 - 247) * 256 + u8_at(b, i + 1) + 108, i + 2);
  }
  (-(b0 - 251) * 256 - u8_at(b, i + 1) - 108, i + 2)
}

// The offset after the nibbles of a real number, which end with 15.
function real_end(b: [u8], at: i32): i32 {
  let i = at;
  while i < b.len() {
    let v = u8_at(b, i);
    i += 1;
    if (v & 15) == 15 || v >> 4 == 15 {
      return i;
    }
  }
  i
}

// The operands of the operator `op` in the DICT from `start` up to `end`,
// or none. An operator is a byte up to 27, and the operator 12 x is
// 1200 + x. The read stays in the bytes.
function dict_operands(b: [u8], start: i32, end: i32, op: i32): i32[] {
  let args: i32[] = [];
  let i = start.max(0);
  let stop = end.min(b.len());
  while i < stop {
    let b0 = u8_at(b, i);
    if b0 > 27 {
      let (v, next) = dict_operand(b, i);
      args = args.append(v);
      i = next;
      continue;
    }
    let code = if b0 == 12 { 1200 + u8_at(b, i + 1) } else { b0 };
    if code == op {
      return args;
    }
    args = [];
    i += if b0 == 12 { 2 } else { 1 };
  }
  []
}

function no_cff(): Cff {
  Cff { charstrings: -1, gsubrs: -1, subrs: [], fdselect: -1, count_bytes: 2, vstore: -1, vsindex: [], top: -1 }
}

// The parts of the CFF table at `at`, for a font of `glyphs` glyphs.
function cff_of(b: [u8], at: i32, glyphs: i32): Cff {
  if at < 0 || u8_at(b, at) != 1 {
    return no_cff();
  }
  let tops = index_end(b, at + u8_at(b, at + 2), 2);
  let gsubrs = index_end(b, index_end(b, tops, 2), 2);
  let (ts, te) = index_item(b, tops, 2, 0);
  let cs = dict_operands(b, ts, te, 17);
  if cs.len() != 1 || index_count(b, at + cs[0], 2) < glyphs {
    return no_cff();
  }
  let fdarray = dict_operands(b, ts, te, 1236);
  let fdselect = dict_operands(b, ts, te, 1237);
  let one = Cff { ...no_cff(), charstrings: at + cs[0], gsubrs: gsubrs, subrs: [private_subrs(b, at, ts, te)], vsindex: [0], top: at };
  if fdarray.len() != 1 || fdselect.len() != 1 {
    return one;
  }
  with_dicts(b, at, one, at + fdarray[0], at + fdselect[0])
}

// The CFF2 table at `at`. Its top DICT follows the header, and the global
// subroutines follow the top DICT. It always has an FDArray.
function cff2_of(b: [u8], at: i32, glyphs: i32): Cff {
  if at < 0 || u8_at(b, at) != 2 {
    return no_cff();
  }
  let ts = at + u8_at(b, at + 2);
  let te = ts + u16_at(b, at + 3);
  let cs = dict_operands(b, ts, te, 17);
  let fdarray = dict_operands(b, ts, te, 1236);
  if cs.len() != 1 || fdarray.len() != 1 || index_count(b, at + cs[0], 4) < glyphs {
    return no_cff();
  }
  let fdselect = dict_operands(b, ts, te, 1237);
  let vstore = dict_operands(b, ts, te, 24);
  let base = Cff { ...no_cff(), charstrings: at + cs[0], gsubrs: te, count_bytes: 4, vstore: if vstore.len() == 1 { at + vstore[0] + 2 } else { -1 } };
  with_dicts(b, at, base, at + fdarray[0], if fdselect.len() == 1 { at + fdselect[0] } else { -1 })
}

// `c` with the local subroutines and the first vsindex of each font dict
// of the FDArray at `fds`, and the FDSelect at `fdselect`.
function with_dicts(b: [u8], at: i32, c: Cff, fds: i32, fdselect: i32): Cff {
  let subrs: i32[] = [];
  let vsindex: i32[] = [];
  for i in 0..index_count(b, fds, c.count_bytes) {
    let (fs, fe) = index_item(b, fds, c.count_bytes, i);
    subrs = subrs.append(private_subrs(b, at, fs, fe));
    vsindex = vsindex.append(private_vsindex(b, at, fs, fe));
  }
  Cff { ...c, subrs: subrs, vsindex: vsindex, fdselect: fdselect }
}

// The offset of the local subroutines of the Private DICT that the DICT
// from `start` up to `end` names, or -1.
function private_subrs(b: [u8], at: i32, start: i32, end: i32): i32 {
  let p = dict_operands(b, start, end, 18);
  if p.len() != 2 {
    return -1;
  }
  let ps = at + p[1];
  let s = dict_operands(b, ps, ps + p[0], 19);
  if s.len() == 1 { ps + s[0] } else { -1 }
}

// The vsindex of the Private DICT that the DICT from `start` up to `end`
// names, or 0.
function private_vsindex(b: [u8], at: i32, start: i32, end: i32): i32 {
  let p = dict_operands(b, start, end, 18);
  if p.len() != 2 {
    return 0;
  }
  let ps = at + p[1];
  let v = dict_operands(b, ps, ps + p[0], 22);
  if v.len() == 1 { v[0] } else { 0 }
}

// The font dict of glyph `g`, from FDSelect of format 0 or 3.
function fd_of(f: Font, g: i32): i32 {
  let sel = f.cff.fdselect;
  if sel < 0 {
    return 0;
  }
  let b = f.data;
  if u8_at(b, sel) == 0 {
    return u8_at(b, sel + 1 + g);
  }
  let n = u16_at(b, sel + 1);
  for i in 0..n {
    let r = sel + 3 + 3 * i;
    if g >= u16_at(b, r) && g < u16_at(b, r + 3) {
      return u8_at(b, r + 2);
    }
  }
  0
}

// The bias of the numbers of a set of `n` subroutines.
function bias(n: i32): i32 {
  if n < 1240 {
    return 107;
  }
  if n < 33900 { 1131 } else { 32768 }
}

// The state of the Type 2 interpreter: the stack, the current point, the
// contours that are done and the one that is open, the count of stems, and
// whether the width is settled. `ops` counts the operators that ran.
// `vsindex` selects the regions of a blend.
struct T2 { stack: f64[], x: f64, y: f64, cs: Point[][], cur: Point[], stems: i32, width: bool, done: bool, ops: i32, vsindex: i32 }

// The most operators of one glyph, and the depth of the calls of
// subroutines. A hostile font can call the same subroutine many times.
const MAX_T2_OPS: i32 = 65536;

const MAX_T2_DEPTH: i32 = 10;

// The contours of glyph `g` of a font with CFF outlines, and the count of
// operators that ran.
function cff_contours(f: Font, g: i32): (Point[][], i32) {
  let cb = f.cff.count_bytes;
  if g < 0 || g >= index_count(f.data, f.cff.charstrings, cb) {
    return ([], 0);
  }
  let (s, e) = index_item(f.data, f.cff.charstrings, cb, g);
  let fd = fd_of(f, g);
  let local = if fd < f.cff.subrs.len() { f.cff.subrs[fd] } else { -1 };
  let vsindex = if fd < f.cff.vsindex.len() { f.cff.vsindex[fd] } else { 0 };
  // A CFF2 charstring has no width.
  let t = run(f, local, T2 { stack: [], x: 0.0, y: 0.0, cs: [], cur: [], stems: 0, width: cb == 4, done: false, ops: 0, vsindex: vsindex }, s, e, 0);
  let ops = t.ops;
  (closed(t).cs, ops)
}

// Runs the charstring from `start` up to `end`. `local` is the offset of
// the local subroutines.
function run(f: Font, local: i32, own st: T2, start: i32, end: i32, depth: i32): T2 {
  let b = f.data;
  let t = st;
  let i = start;
  while i < end && !t.done && t.ops < MAX_T2_OPS {
    let b0 = u8_at(b, i);
    t = T2 { ...t, ops: t.ops + 1 };
    if is_number(b0) {
      let (v, next) = t2_number(b, i);
      t = T2 { ...t, stack: t.stack.append(v) };
      i = next;
    } else if is_call(b0) {
      t = called(f, local, t, if b0 == 10 { local } else { f.cff.gsubrs }, depth);
      i += 1;
    } else if b0 == 11 {
      return t;
    } else if is_mask(b0) {
      t = stemmed(t);
      i += 1 + (t.stems + 7) / 8;
    } else if b0 == 15 || b0 == 16 {
      t = varied(f, t, b0);
      i += 1;
    } else {
      t = cleared(operated(t, b0, u8_at(b, i + 1)));
      i += if b0 == 12 { 2 } else { 1 };
    }
  }
  t
}

// The first bytes of a number, of a call of a local or a global
// subroutine, and of a hint mask or a counter mask.
function is_number(b0: i32): bool {
  b0 >= 32 || b0 == 28
}

function is_call(b0: i32): bool {
  b0 == 10 || b0 == 29
}

function is_mask(b0: i32): bool {
  b0 == 19 || b0 == 20
}

// vsindex, which selects the regions of the blends after it, and blend.
// blend takes n values, n times as many deltas as there are regions, and
// n, and leaves the n values with their deltas added at the place of the
// font.
function varied(f: Font, own t: T2, op: i32): T2 {
  let s = t.stack;
  let len = s.len();
  if len == 0 {
    return t;
  }
  if op == 15 {
    return T2 { ...t, vsindex: s[len - 1] as i32, stack: [] };
  }
  let n = s[len - 1] as i32;
  let scalars = region_scalars(f, t.vsindex);
  let k = scalars.len();
  let start = len - 1 - n * (k + 1);
  if n < 0 || start < 0 {
    return T2 { ...t, stack: [] };
  }
  let out = s.take(start);
  for i in 0..n {
    let v = s[start + i];
    for j in 0..k {
      v += s[start + n + i * k + j] * scalars[j];
    }
    out = out.append(v);
  }
  T2 { ...t, stack: out }
}

// The scalar of each region of the item variation data `vsindex` of the
// CFF2 table, at the place of the font. Each is 0 at the default design.
function region_scalars(f: Font, vsindex: i32): f64[] {
  let store = f.cff.vstore;
  let b = f.data;
  if store < 0 || vsindex < 0 || vsindex >= u16_at(b, store + 6) {
    return [];
  }
  let d = store + u32_at(b, store + 8 + 4 * vsindex);
  let out: f64[] = [];
  for r in 0..u16_at(b, d + 4) {
    out = out.append(region_scalar(f, store + u32_at(b, store + 2), u16_at(b, d + 6 + 2 * r)));
  }
  out
}

// The number of a charstring at `i`, and the offset after it.
function t2_number(b: [u8], i: i32): (f64, i32) {
  let b0 = u8_at(b, i);
  if b0 == 28 {
    return (i16_at(b, i + 1) as f64, i + 3);
  }
  if b0 == 255 {
    return (u32_at(b, i + 1) as f64 / 65536.0, i + 5);
  }
  let (v, next) = short_number(b, i);
  (v as f64, next)
}

// A call of the subroutine whose biased number is on the top of the stack,
// in the set at `set`.
function called(f: Font, local: i32, own st: T2, set: i32, depth: i32): T2 {
  let n = st.stack.len();
  if n == 0 {
    return st;
  }
  let k = st.stack[n - 1] as i32;
  let t = T2 { ...st, stack: st.stack.take(n - 1) };
  if set < 0 || depth >= MAX_T2_DEPTH {
    return t;
  }
  let cb = f.cff.count_bytes;
  let (s, e) = index_item(f.data, set, cb, k + bias(index_count(f.data, set, cb)));
  if e <= s {
    return t;
  }
  run(f, local, t, s, e, depth + 1)
}

function cleared(own t: T2): T2 {
  T2 { ...t, stack: [] }
}

// The state with the width settled: the first number of the stack is the
// width when `extra` is true.
function settled(own t: T2, extra: bool): T2 {
  if t.width || !extra {
    return T2 { ...t, width: true };
  }
  T2 { ...t, stack: t.stack.drop(1), width: true }
}

// The stems of a stem operator or of a hint mask, which counts the stems of
// the numbers before it as vertical stems.
function stemmed(own t: T2): T2 {
  let odd = t.stack.len() % 2 == 1;
  let s = settled(t, odd);
  T2 { ...s, stems: s.stems + s.stack.len() / 2, stack: [] }
}

// The stem operators, the moves and the lines.
function is_stem(op: i32): bool {
  op == 1 || op == 3 || op == 18 || op == 23
}

function is_move(op: i32): bool {
  op == 21 || op == 22 || op == 4
}

function is_line(op: i32): bool {
  op == 5 || op == 6 || op == 7
}

function operated(own t: T2, op: i32, next: i32): T2 {
  if is_stem(op) {
    return stemmed(t);
  }
  if is_move(op) {
    return moved(t, op);
  }
  if is_line(op) {
    return lined(t, op);
  }
  if op == 14 {
    let odd = t.stack.len() % 2 == 1;
    let s = closed(settled(t, odd));
    return T2 { ...s, done: true };
  }
  if op == 12 {
    return flexed(t, next);
  }
  curved(t, op)
}

// The open contour added to the contours that are done.
function closed(own t: T2): T2 {
  if t.cur.len() < 2 {
    return T2 { ...t, cur: [] };
  }
  T2 { ...t, cs: t.cs.append(t.cur), cur: [] }
}

function moved(own st: T2, op: i32): T2 {
  let need = if op == 21 { 2 } else { 1 };
  let extra = st.stack.len() > need;
  let t = closed(settled(st, extra));
  let s = t.stack;
  let (dx, dy) = (0.0, 0.0);
  if op == 21 && s.len() >= 2 {
    dx = s[0];
    dy = s[1];
  } else if s.len() >= 1 {
    dx = if op == 22 { s[0] } else { 0.0 };
    dy = if op == 4 { s[0] } else { 0.0 };
  }
  let x = t.x + dx;
  let y = t.y + dy;
  T2 { ...t, x: x, y: y, cur: [Point { x: x, y: y, on: true, cubic: false }] }
}

function line_to(own t: T2, dx: f64, dy: f64): T2 {
  let x = t.x + dx;
  let y = t.y + dy;
  T2 { ...t, x: x, y: y, cur: t.cur.append(Point { x: x, y: y, on: true, cubic: false }) }
}

function curve_to(own t: T2, dx1: f64, dy1: f64, dx2: f64, dy2: f64, dx3: f64, dy3: f64): T2 {
  let (x1, y1) = (t.x + dx1, t.y + dy1);
  let (x2, y2) = (x1 + dx2, y1 + dy2);
  let (x3, y3) = (x2 + dx3, y2 + dy3);
  let cur = t.cur.append(Point { x: x1, y: y1, on: false, cubic: true }).append(Point { x: x2, y: y2, on: false, cubic: true }).append(Point { x: x3, y: y3, on: true, cubic: false });
  T2 { ...t, x: x3, y: y3, cur: cur }
}

// rlineto, hlineto and vlineto. hlineto and vlineto change between
// horizontal and vertical lines.
function lined(own st: T2, op: i32): T2 {
  let s = st.stack;
  let t = st;
  if op == 5 {
    for k in 0..s.len() / 2 {
      t = line_to(t, s[2 * k], s[2 * k + 1]);
    }
    return t;
  }
  for k in 0..s.len() {
    t = if k % 2 == 0 == (op == 6) { line_to(t, s[k], 0.0) } else { line_to(t, 0.0, s[k]) };
  }
  t
}

// rrcurveto, rcurveline, rlinecurve, hhcurveto, vvcurveto, vhcurveto and
// hvcurveto. Each other operator does nothing.
function curved(own t: T2, op: i32): T2 {
  if op == 8 || op == 24 {
    return curves_then_line(t, op == 24);
  }
  if op == 25 {
    return line_curve(t);
  }
  if op == 27 || op == 26 {
    return straight_curves(t, op == 27);
  }
  if op == 30 || op == 31 {
    return turning_curves(t, op == 31);
  }
  t
}

// rrcurveto, or rcurveline with `line` true: curves of six numbers, then a
// line from the last two.
function curves_then_line(own t: T2, line: bool): T2 {
  let s = t.stack;
  let n = s.len();
  let room = if line { n - 2 } else { n };
  let out = t;
  let k = 0;
  while k + 6 <= room {
    out = curve_to(out, s[k], s[k + 1], s[k + 2], s[k + 3], s[k + 4], s[k + 5]);
    k += 6;
  }
  if line && k + 2 == n { line_to(out, s[k], s[k + 1]) } else { out }
}

// rlinecurve: lines, then one curve from the last six numbers.
function line_curve(own t: T2): T2 {
  let s = t.stack;
  let n = s.len();
  if n < 6 {
    return t;
  }
  let out = t;
  let k = 0;
  while k + 2 <= n - 6 {
    out = line_to(out, s[k], s[k + 1]);
    k += 2;
  }
  curve_to(out, s[n - 6], s[n - 5], s[n - 4], s[n - 3], s[n - 2], s[n - 1])
}

// hhcurveto, with `across` true, or vvcurveto: curves that start and end
// horizontal, or vertical. An odd first number moves the first point
// across.
function straight_curves(own t: T2, across: bool): T2 {
  let s = t.stack;
  let n = s.len();
  let out = t;
  let k = n % 2;
  let first = if k == 1 { s[0] } else { 0.0 };
  while k + 4 <= n {
    out = if across { curve_to(out, s[k], first, s[k + 1], s[k + 2], s[k + 3], 0.0) } else { curve_to(out, first, s[k], s[k + 1], s[k + 2], 0.0, s[k + 3]) };
    first = 0.0;
    k += 4;
  }
  out
}

// hvcurveto, with `across` true, or vhcurveto: curves whose tangents change
// between horizontal and vertical. A fifth number ends the last curve.
function turning_curves(own t: T2, across: bool): T2 {
  let s = t.stack;
  let n = s.len();
  let out = t;
  let k = 0;
  let h = across;
  while k + 4 <= n {
    let last = if k + 5 == n { s[k + 4] } else { 0.0 };
    out = if h { curve_to(out, s[k], 0.0, s[k + 1], s[k + 2], last, s[k + 3]) } else { curve_to(out, 0.0, s[k], s[k + 1], s[k + 2], s[k + 3], last) };
    h = !h;
    k += 4;
  }
  out
}

// The two-byte operators 12 x: flex, hflex, hflex1 and flex1, each two
// curves. Each other operator of the set does nothing.
function flexed(own t: T2, x: i32): T2 {
  let s = t.stack;
  let n = s.len();
  if x == 35 && n >= 13 {
    return curve_to(curve_to(t, s[0], s[1], s[2], s[3], s[4], s[5]), s[6], s[7], s[8], s[9], s[10], s[11]);
  }
  if x == 34 && n >= 7 {
    return curve_to(curve_to(t, s[0], 0.0, s[1], s[2], s[3], 0.0), s[4], 0.0, s[5], 0.0 - s[2], s[6], 0.0);
  }
  if x == 36 && n >= 9 {
    return curve_to(curve_to(t, s[0], s[1], s[2], s[3], s[4], 0.0), s[5], 0.0, s[6], s[7], s[8], 0.0 - (s[1] + s[3] + s[7]));
  }
  if x == 37 && n >= 11 {
    return flex1(t);
  }
  t
}

// flex1: the last point moves along the axis on which the five points
// before it move most.
function flex1(own t: T2): T2 {
  let s = t.stack;
  let dx = s[0] + s[2] + s[4] + s[6] + s[8];
  let dy = s[1] + s[3] + s[5] + s[7] + s[9];
  let (ex, ey) = if dx.abs() > dy.abs() { (s[10], 0.0 - dy) } else { (0.0 - dx, s[10]) };
  curve_to(curve_to(t, s[0], s[1], s[2], s[3], s[4], s[5]), s[6], s[7], s[8], s[9], ex, ey)
}
```

### `cff programs`

A PDF file can hold the font program of a Type 1C font or of a CID font as the data of a `CFF ` table. Such a program has no other table. `parse_cff` reads it. It has no advances and no character map, because the PDF file gives the widths and the codes.

A CFF font names each glyph. The *charset* has the string identifier of the name of each glyph. In a CID-keyed font, the charset has the character identifier of each glyph. The *encoding* gives a code to a glyph.

```fern
<<cff programs>>=
// The standard strings of CFF, in the order of their string identifiers.
const CFF_STRINGS: string[] = [".notdef", "space", "exclam", "quotedbl", "numbersign", "dollar", "percent", "ampersand", "quoteright", "parenleft", "parenright", "asterisk", "plus", "comma", "hyphen", "period", "slash", "zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "colon", "semicolon", "less", "equal", "greater", "question", "at", "A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z", "bracketleft", "backslash", "bracketright", "asciicircum", "underscore", "quoteleft", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u", "v", "w", "x", "y", "z", "braceleft", "bar", "braceright", "asciitilde", "exclamdown", "cent", "sterling", "fraction", "yen", "florin", "section", "currency", "quotesingle", "quotedblleft", "guillemotleft", "guilsinglleft", "guilsinglright", "fi", "fl", "endash", "dagger", "daggerdbl", "periodcentered", "paragraph", "bullet", "quotesinglbase", "quotedblbase", "quotedblright", "guillemotright", "ellipsis", "perthousand", "questiondown", "grave", "acute", "circumflex", "tilde", "macron", "breve", "dotaccent", "dieresis", "ring", "cedilla", "hungarumlaut", "ogonek", "caron", "emdash", "AE", "ordfeminine", "Lslash", "Oslash", "OE", "ordmasculine", "ae", "dotlessi", "lslash", "oslash", "oe", "germandbls", "onesuperior", "logicalnot", "mu", "trademark", "Eth", "onehalf", "plusminus", "Thorn", "onequarter", "divide", "brokenbar", "degree", "thorn", "threequarters", "twosuperior", "registered", "minus", "eth", "multiply", "threesuperior", "copyright", "Aacute", "Acircumflex", "Adieresis", "Agrave", "Aring", "Atilde", "Ccedilla", "Eacute", "Ecircumflex", "Edieresis", "Egrave", "Iacute", "Icircumflex", "Idieresis", "Igrave", "Ntilde", "Oacute", "Ocircumflex", "Odieresis", "Ograve", "Otilde", "Scaron", "Uacute", "Ucircumflex", "Udieresis", "Ugrave", "Yacute", "Ydieresis", "Zcaron", "aacute", "acircumflex", "adieresis", "agrave", "aring", "atilde", "ccedilla", "eacute", "ecircumflex", "edieresis", "egrave", "iacute", "icircumflex", "idieresis", "igrave", "ntilde", "oacute", "ocircumflex", "odieresis", "ograve", "otilde", "scaron", "uacute", "ucircumflex", "udieresis", "ugrave", "yacute", "ydieresis", "zcaron", "exclamsmall", "Hungarumlautsmall", "dollaroldstyle", "dollarsuperior", "ampersandsmall", "Acutesmall", "parenleftsuperior", "parenrightsuperior", "twodotenleader", "onedotenleader", "zerooldstyle", "oneoldstyle", "twooldstyle", "threeoldstyle", "fouroldstyle", "fiveoldstyle", "sixoldstyle", "sevenoldstyle", "eightoldstyle", "nineoldstyle", "commasuperior", "threequartersemdash", "periodsuperior", "questionsmall", "asuperior", "bsuperior", "centsuperior", "dsuperior", "esuperior", "isuperior", "lsuperior", "msuperior", "nsuperior", "osuperior", "rsuperior", "ssuperior", "tsuperior", "ff", "ffi", "ffl", "parenleftinferior", "parenrightinferior", "Circumflexsmall", "hyphensuperior", "Gravesmall", "Asmall", "Bsmall", "Csmall", "Dsmall", "Esmall", "Fsmall", "Gsmall", "Hsmall", "Ismall", "Jsmall", "Ksmall", "Lsmall", "Msmall", "Nsmall", "Osmall", "Psmall", "Qsmall", "Rsmall", "Ssmall", "Tsmall", "Usmall", "Vsmall", "Wsmall", "Xsmall", "Ysmall", "Zsmall", "colonmonetary", "onefitted", "rupiah", "Tildesmall", "exclamdownsmall", "centoldstyle", "Lslashsmall", "Scaronsmall", "Zcaronsmall", "Dieresissmall", "Brevesmall", "Caronsmall", "Dotaccentsmall", "Macronsmall", "figuredash", "hypheninferior", "Ogoneksmall", "Ringsmall", "Cedillasmall", "questiondownsmall", "oneeighth", "threeeighths", "fiveeighths", "seveneighths", "onethird", "twothirds", "zerosuperior", "foursuperior", "fivesuperior", "sixsuperior", "sevensuperior", "eightsuperior", "ninesuperior", "zeroinferior", "oneinferior", "twoinferior", "threeinferior", "fourinferior", "fiveinferior", "sixinferior", "seveninferior", "eightinferior", "nineinferior", "centinferior", "dollarinferior", "periodinferior", "commainferior", "Agravesmall", "Aacutesmall", "Acircumflexsmall", "Atildesmall", "Adieresissmall", "Aringsmall", "AEsmall", "Ccedillasmall", "Egravesmall", "Eacutesmall", "Ecircumflexsmall", "Edieresissmall", "Igravesmall", "Iacutesmall", "Icircumflexsmall", "Idieresissmall", "Ethsmall", "Ntildesmall", "Ogravesmall", "Oacutesmall", "Ocircumflexsmall", "Otildesmall", "Odieresissmall", "OEsmall", "Oslashsmall", "Ugravesmall", "Uacutesmall", "Ucircumflexsmall", "Udieresissmall", "Yacutesmall", "Thornsmall", "Ydieresissmall", "001.000", "001.001", "001.002", "001.003", "Black", "Bold", "Book", "Light", "Medium", "Regular", "Roman", "Semibold"];

// The string identifier of each glyph of the Expert charset, and of the
// ExpertSubset charset.
const EXPERT: i32[] = [0, 1, 229, 230, 231, 232, 233, 234, 235, 236, 237, 238, 13, 14, 15, 99, 239, 240, 241, 242, 243, 244, 245, 246, 247, 248, 27, 28, 249, 250, 251, 252, 253, 254, 255, 256, 257, 258, 259, 260, 261, 262, 263, 264, 265, 266, 109, 110, 267, 268, 269, 270, 271, 272, 273, 274, 275, 276, 277, 278, 279, 280, 281, 282, 283, 284, 285, 286, 287, 288, 289, 290, 291, 292, 293, 294, 295, 296, 297, 298, 299, 300, 301, 302, 303, 304, 305, 306, 307, 308, 309, 310, 311, 312, 313, 314, 315, 316, 317, 318, 158, 155, 163, 319, 320, 321, 322, 323, 324, 325, 326, 150, 164, 169, 327, 328, 329, 330, 331, 332, 333, 334, 335, 336, 337, 338, 339, 340, 341, 342, 343, 344, 345, 346, 347, 348, 349, 350, 351, 352, 353, 354, 355, 356, 357, 358, 359, 360, 361, 362, 363, 364, 365, 366, 367, 368, 369, 370, 371, 372, 373, 374, 375, 376, 377, 378];

const EXPERT_SUBSET: i32[] = [0, 1, 231, 232, 235, 236, 237, 238, 13, 14, 15, 99, 239, 240, 241, 242, 243, 244, 245, 246, 247, 248, 27, 28, 249, 250, 251, 253, 254, 255, 256, 257, 258, 259, 260, 261, 262, 263, 264, 265, 266, 109, 110, 267, 268, 269, 270, 272, 300, 301, 302, 305, 314, 315, 158, 155, 163, 320, 321, 322, 323, 324, 325, 326, 150, 164, 169, 327, 328, 329, 330, 331, 332, 333, 334, 335, 336, 337, 338, 339, 340, 341, 342, 343, 344, 345, 346];

// The codes of the Standard encoding, in runs: the first code, the last
// code, and the string identifier of the first code.
const STANDARD_RUNS: i32[] = [32, 126, 1, 161, 175, 96, 177, 180, 111, 182, 189, 115, 191, 191, 123, 193, 200, 124, 202, 203, 132, 205, 208, 134, 225, 225, 138, 227, 227, 139, 232, 235, 140, 241, 241, 144, 245, 245, 145, 248, 251, 146];

// The most bytes of the name of a glyph.
const MAX_NAME: i32 = 127;

// The start and the end of the Top DICT of the CFF table at `at`.
function top_dict(b: [u8], at: i32): (i32, i32) {
  index_item(b, index_end(b, at + u8_at(b, at + 2), 2), 2, 0)
}

// A real number of a DICT while its nibbles are read: the digits as one
// number, the count of the digits after the point, and the exponent.
// `part` is 0 before the point, 1 after it, and 2 in the exponent.
struct Real { digits: f64, places: i32, exponent: i32, negative: bool, down: bool, part: i32 }

function (r: Real) with_nibble(n: i32): Real {
  if n <= 9 && r.part == 2 {
    return Real { ...r, exponent: (r.exponent * 10 + n).min(4000) };
  }
  if n <= 9 {
    return Real { ...r, digits: r.digits * 10.0 + n as f64, places: r.places + r.part };
  }
  if n == 10 {
    return Real { ...r, part: 1 };
  }
  if n == 11 || n == 12 {
    return Real { ...r, part: 2, down: n == 12 };
  }
  Real { ...r, negative: r.negative || n == 14 }
}

function (r: Real) value(): f64 {
  let power = (if r.down { -r.exponent } else { r.exponent }) - r.places;
  let v = r.digits * 10.0.pow(power as f64);
  if r.negative { -v } else { v }
}

// The real number of a DICT whose nibbles start at `at`.
function dict_real(b: [u8], at: i32): f64 {
  let r = Real { digits: 0.0, places: 0, exponent: 0, negative: false, down: false, part: 0 };
  let i = at;
  while i < b.len() {
    let v = u8_at(b, i);
    i += 1;
    if v >> 4 == 15 {
      break;
    }
    r = r.with_nibble(v >> 4);
    if (v & 15) == 15 {
      break;
    }
    r = r.with_nibble(v & 15);
  }
  r.value()
}

// The first operand of the operator `op` in the DICT from `start` up to
// `end`, or 0 for a DICT with no such operator.
function dict_first(b: [u8], start: i32, end: i32, op: i32): f64 {
  let first = 0.0;
  let count = 0;
  let i = start.max(0);
  let stop = end.min(b.len());
  while i < stop {
    let b0 = u8_at(b, i);
    if b0 > 27 {
      let (v, next) = dict_operand(b, i);
      if count == 0 {
        first = if b0 == 30 { dict_real(b, i + 1) } else { v as f64 };
      }
      count += 1;
      i = next;
      continue;
    }
    if (if b0 == 12 { 1200 + u8_at(b, i + 1) } else { b0 }) == op {
      return if count > 0 { first } else { 0.0 };
    }
    count = 0;
    i += if b0 == 12 { 2 } else { 1 };
  }
  0.0
}

// The units to the em of the CFF table at `at`, whose Top DICT is from
// `ts` up to `te`. The font matrix of the Top DICT gives them, or the
// font matrix of the first font dict. A font with no font matrix has
// 1000 units to the em.
function cff_units(b: [u8], at: i32, ts: i32, te: i32): i32 {
  let scale = dict_first(b, ts, te, 1207);
  let dicts = dict_operands(b, ts, te, 1236);
  if scale == 0.0 && dicts.len() == 1 {
    let (fs, fe) = index_item(b, at + dicts[0], 2, 0);
    scale = dict_first(b, fs, fe, 1207);
  }
  if scale > 0.0 && scale <= 1.0 {
    let units = (1.0 / scale).round();
    if units <= 65535.0 {
      return units as i32;
    }
  }
  1000
}

// A font from a CFF font program: the data of a `CFF ` table with no
// other table. None for bytes that are not such a program.
pub function parse_cff(data: u8[]): Option[Font] {
  let b = data;
  if b.len() < 4 || u8_at(b, 0) != 1 {
    return None;
  }
  let (ts, te) = top_dict(b, 0);
  let cs = dict_operands(b, ts, te, 17);
  if cs.len() != 1 {
    return None;
  }
  let glyphs = index_count(b, cs[0], 2);
  let cff = cff_of(b, 0, glyphs);
  if glyphs <= 0 || cff.charstrings < 0 {
    return None;
  }
  Some(Font { data: b, maps: -1, cmap: -1, cmap_format: 0, loca: -1, glyf: -1, hmtx: -1, hmetrics: 0, glyphs: glyphs, long_loca: false, units_per_em: cff_units(b, 0, ts, te), ascender: 0, descender: 0, line_gap: 0, em_top: 0, pairs: [], kern: [], gsub: -1, gpos: -1, gdef: -1, colr: -1, cpal: -1, cbdt: -1, cblc: -1, sbix: -1, fvar: -1, avar: -1, gvar: -1, hvar: -1, vmtx: -1, vmetrics: 0, vorg: -1, vvar: -1, post: -1, post_end: -1, coords: [], cff: cff, classes: [], mapped: [], kerned: [], kern_values: [], slant: 0.0 })
}

// Whether the font has a CID-keyed CFF table.
pub function (f: Font) cff_is_cid(): bool {
  if f.cff.top < 0 {
    return false;
  }
  let (ts, te) = top_dict(f.data, f.cff.top);
  dict_operands(f.data, ts, te, 1230).len() == 3
}

// The identifier of each of the `glyphs` glyphs of one of the three
// charsets that each CFF reader knows: ISOAdobe, Expert and ExpertSubset.
function usual_charset(kind: i32, glyphs: i32): i32[] {
  let out: i32[] = [];
  for g in 0..glyphs {
    let id = 0;
    if kind == 0 && g <= 228 {
      id = g;
    } else if kind == 1 && g < EXPERT.len() {
      id = EXPERT[g];
    } else if kind == 2 && g < EXPERT_SUBSET.len() {
      id = EXPERT_SUBSET[g];
    }
    out = out.append(id);
  }
  out
}

// `out` with the identifiers of the ranges of the charset at `at`, up to
// `glyphs` identifiers. A range has the count of the identifiers after
// its first one in two bytes with `wide`, and in one byte without it.
function with_ranges(own out: i32[], b: [u8], at: i32, glyphs: i32, wide: bool): i32[] {
  let i = at;
  while out.len() < glyphs && i < b.len() {
    let first = u16_at(b, i);
    let more = if wide { u16_at(b, i + 2) } else { u8_at(b, i + 2) };
    i += if wide { 4 } else { 3 };
    for k in 0..(more + 1).min(glyphs - out.len()) {
      out = out.append(first + k);
    }
  }
  out
}

// The identifier of each of the `glyphs` glyphs in the charset at `at`.
function charset_at(b: [u8], at: i32, glyphs: i32): i32[] {
  let out: i32[] = [0];
  let format = u8_at(b, at);
  if format == 0 {
    for g in 1..glyphs {
      out = out.append(u16_at(b, at + 2 * g - 1));
    }
  } else if format == 1 || format == 2 {
    out = with_ranges(out, b, at + 1, glyphs, format == 2);
  }
  while out.len() < glyphs {
    out = out.append(0);
  }
  out
}

// The identifier of each glyph of a font with a CFF table: the string
// identifier of its name, or its character identifier in a CID-keyed
// font. A glyph that the charset does not hold has 0. Each other font
// gives no identifier.
pub function (f: Font) cff_charset(): i32[] {
  let at = f.cff.top;
  if at < 0 || f.glyphs <= 0 {
    return [];
  }
  let (ts, te) = top_dict(f.data, at);
  let named = dict_operands(f.data, ts, te, 15);
  let offset = if named.len() == 1 { named[0] } else { 0 };
  if offset >= 0 && offset <= 2 {
    return usual_charset(offset, f.glyphs);
  }
  charset_at(f.data, at + offset, f.glyphs)
}

// The string with the identifier `sid` in a font with a CFF table: the
// name of a glyph. A string of more than 127 bytes gives "", and so does
// an identifier that the font does not have.
pub function (f: Font) cff_string(sid: i32): string {
  if sid >= 0 && sid < CFF_STRINGS.len() {
    return CFF_STRINGS[sid];
  }
  let at = f.cff.top;
  if at < 0 || sid < 0 {
    return "";
  }
  let b = f.data;
  let strings = index_end(b, index_end(b, at + u8_at(b, at + 2), 2), 2);
  let (s, e) = index_item(b, strings, 2, sid - CFF_STRINGS.len());
  if s < 0 || e > b.len() || e <= s || e - s > MAX_NAME {
    return "";
  }
  utf8.from_bytes_lossy(b[s:e])
}

// The first glyph with each identifier from 0 to 65535 in the charset
// `ids`, or 0.
function glyphs_by_id(ids: [i32]): i32[] {
  let most = 0;
  for id in ids {
    most = most.max(id.min(65535));
  }
  let out = __alloc_i32(most + 1);
  for g in 1..ids.len() {
    let id = ids[g];
    if id > 0 && id <= most && out[id] == 0 {
      out = out.with(id, g);
    }
  }
  out
}

// The glyph of the string identifier `id` in the result `by` of
// `glyphs_by_id`, or 0.
function glyph_by(by: [i32], id: i32): i32 {
  if id < by.len() { by[id] } else { 0 }
}

// The glyph of each code in the Standard encoding, for a font whose
// glyphs have the identifiers `by`.
function standard_codes(by: [i32]): i32[] {
  let out = __alloc_i32(256);
  for run in 0..STANDARD_RUNS.len() / 3 {
    let first = STANDARD_RUNS[3 * run];
    for code in first..STANDARD_RUNS[3 * run + 1] + 1 {
      out = out.with(code, glyph_by(by, STANDARD_RUNS[3 * run + 2] + code - first));
    }
  }
  out
}

// `out` with the glyph `g` for the code `code`, for a code below 256
// and a glyph below `glyphs`.
@inline
function with_coded(own out: i32[], code: i32, g: i32, glyphs: i32): i32[] {
  if code < 256 && g < glyphs { out.with(code, g) } else { out }
}

// `out` with the codes of the encoding at `at` of the format `format`,
// which has `n` codes or `n` ranges. Also the offset after them.
function with_codes(own out: i32[], b: [u8], at: i32, format: i32, n: i32, glyphs: i32): (i32[], i32) {
  if format == 0 {
    for k in 0..n {
      out = with_coded(out, u8_at(b, at + k), 1 + k, glyphs);
    }
    return (out, at + n);
  }
  let g = 1;
  for k in 0..n {
    let first = u8_at(b, at + 2 * k);
    for j in 0..u8_at(b, at + 2 * k + 1) + 1 {
      out = with_coded(out, first + j, g, glyphs);
      g += 1;
    }
  }
  (out, at + 2 * n)
}

// The glyph of each code in the encoding at `at`, for a font whose
// glyphs have the identifiers `ids`.
function encoding_at(b: [u8], at: i32, ids: [i32]): i32[] {
  let format = u8_at(b, at);
  let kind = format & 127;
  if kind > 1 {
    return __alloc_i32(256);
  }
  let (out, after) = with_codes(__alloc_i32(256), b, at + 2, kind, u8_at(b, at + 1), ids.len());
  if (format & 128) == 0 {
    return out;
  }
  let by = glyphs_by_id(ids);
  for k in 0..u8_at(b, after) {
    out = out.with(u8_at(b, after + 1 + 3 * k), glyph_by(by, u16_at(b, after + 2 + 3 * k)));
  }
  out
}

// The glyph of each of the 256 codes in the encoding of a CFF font. A
// code with no glyph has 0, and the Expert encoding gives no glyph. The
// result is empty for a CID-keyed font and for a font with no CFF table.
pub function (f: Font) cff_encoding(): i32[] {
  if f.cff.top < 0 || f.cff_is_cid() {
    return [];
  }
  let ids = f.cff_charset();
  let (ts, te) = top_dict(f.data, f.cff.top);
  let named = dict_operands(f.data, ts, te, 16);
  let offset = if named.len() == 1 { named[0] } else { 0 };
  if offset == 0 {
    return standard_codes(glyphs_by_id(ids));
  }
  if offset < 0 || offset == 1 {
    return __alloc_i32(256);
  }
  encoding_at(f.data, f.cff.top + offset, ids)
}
```

### `extents`

`extents` gives the box of the ink of a glyph, as HarfBuzz gives it. For a TrueType glyph of the default design, the box comes from the header of the glyph. Its left edge is the left side bearing of `hmtx`. For a CFF glyph, or a glyph of a variable font at an axis, the box holds each point of the outline. Each edge is rounded. An empty glyph has a box of zero size.

```fern
<<extents>>=
// The box of the ink of a glyph in font units: its left edge, its top, its
// width and its height. The height is 0 or negative, as in HarfBuzz.
pub struct Extents { x_bearing: i32, y_bearing: i32, width: i32, height: i32 }

// The box of glyph `g`, or None when the font does not have the glyph.
pub function (f: Font) extents(g: i32): Option[Extents] {
  if g < 0 || g >= f.glyphs {
    return None;
  }
  if f.cff.charstrings >= 0 || is_varied(f) || f.slant != 0.0 {
    return Some(points_extents(contours(f, g), f.cff.charstrings >= 0));
  }
  let (at, _) = glyph_span(f, g);
  let b = f.data;
  if at < 0 || i16_at(b, at) == 0 {
    return Some(Extents { x_bearing: 0, y_bearing: 0, width: 0, height: 0 });
  }
  let (x0, y0, x1, y1) = (i16_at(b, at + 2), i16_at(b, at + 4), i16_at(b, at + 6), i16_at(b, at + 8));
  Some(Extents { x_bearing: left_bearing(f, g, x0.min(x1)), y_bearing: y0.max(y1), width: x0.max(x1) - x0.min(x1), height: y0.min(y1) - y0.max(y1) })
}

// Whether the font is at a place that is not its default design.
function is_varied(f: Font): bool {
  for c in f.coords {
    if c != 0.0 {
      return true;
    }
  }
  false
}

// The left side bearing of glyph `g` in `hmtx`, or `none` when the table
// does not hold it.
function left_bearing(f: Font, g: i32, none: i32): i32 {
  let at = if g < f.hmetrics { f.hmtx + 4 * g + 2 } else { f.hmtx + 4 * f.hmetrics + 2 * (g - f.hmetrics) };
  if at + 2 <= f.data.len() { i16_at(f.data, at) } else { none }
}

// The box of the points of `cs`, each edge rounded. With `per_axis`, as
// for CFF, a box with no width or no height has 0 in place of that edge.
// Else such a box has zero size.
function points_extents(cs: Point[][], per_axis: bool): Extents {
  let (x0, y0, x1, y1) = (1.0e9, 1.0e9, -1.0e9, -1.0e9);
  for c in cs {
    for p in c {
      x0 = x0.min(p.x);
      x1 = x1.max(p.x);
      y0 = y0.min(p.y);
      y1 = y1.max(p.y);
    }
  }
  let (left, width) = rounded_span(x0, x1, x0 < x1 && (per_axis || y0 < y1));
  let (top, height) = rounded_span(y1, y0, y0 < y1 && (per_axis || x0 < x1));
  Extents { x_bearing: left, y_bearing: top, width: width, height: height }
}

// The edge `from` rounded, and the distance from it to the edge `to`
// rounded, or zeros when not `ok`.
function rounded_span(from: f64, to: f64, ok: bool): (i32, i32) {
  if !ok {
    return (0, 0);
  }
  let start = from.round() as i32;
  (start, to.round() as i32 - start)
}
```

### `the rasterizer`

```fern
<<the rasterizer>>=
// The accumulation buffer of the rasterizer: each line of an outline adds
// the signed area it covers to the cells it crosses, and the running sum of
// the buffer is then the coverage of each pixel. `cells` is the count of
// cells that the lines can still cross, or -1 after a line with no room.
struct Raster { w: i32, h: i32, acc: f64[], cells: i32 }

// The most cells that the lines of one bitmap can cross, with one more for
// each line. Each line of a hostile glyph can cross the bitmap.
const MAX_RASTER_CELLS: i32 = 4194304;

function line(r: Raster, x0: f64, y0: f64, x1: f64, y1: f64): Raster {
  if r.cells < 0 {
    return r;
  }
  if y0 == y1 {
    return Raster { ...r, cells: r.cells - 1 };
  }
  let dir = 1.0;
  let (ax, ay, bx, by) = (x0, y0, x1, y1);
  if y0 > y1 {
    dir = -1.0;
    ax = x1;
    ay = y1;
    bx = x0;
    by = y0;
  }
  let dxdy = (bx - ax) / (by - ay);
  let x = ax;
  if ay < 0.0 {
    x -= ay * dxdy;
  }
  let ystart = clampi(ay.floor() as i32, 0, r.h);
  let yend = clampi(by.ceil() as i32, 0, r.h);
  let rows = yend - ystart;
  let cost = if rows == 0 { 1.0 } else { 1.0 + rows as f64 + dxdy.abs() * (by.min(r.h as f64) - ay.max(0.0)) };
  if !(cost <= r.cells as f64) {
    return Raster { ...r, cells: -1 };
  }
  let acc = r.acc;
  for y in ystart..yend {
    let top = y as f64;
    if ay > top {
      top = ay;
    }
    let bottom = (y + 1) as f64;
    if by < bottom {
      bottom = by;
    }
    let dy = bottom - top;
    let xnext = x + dxdy * dy;
    acc = row_cells(acc, y * r.w, x, xnext, dy * dir);
    x = xnext;
  }
  Raster { w: r.w, h: r.h, acc: acc, cells: r.cells - cost as i32 }
}

function clampi(v: i32, lo: i32, hi: i32): i32 {
  if v < lo {
    return lo;
  }
  if v > hi {
    return hi;
  }
  v
}

// Adds the area of the part of a line in one row, from x to xnext and of
// height and direction d, to the cells of the row that starts at `row`.
function row_cells(own acc: f64[], row: i32, x: f64, xnext: f64, d: f64): f64[] {
  // The bitmap starts at 0. A rounding error can put an end of the line a
  // little to the left of it.
  let (from, to) = (x.max(0.0), xnext.max(0.0));
  let (xa, xb) = (from.min(to), from.max(to));
  let xaf = xa.floor();
  let xai = xaf as i32;
  let xbi = xb.ceil() as i32;
  let out = acc;
  if xbi <= xai + 1 {
    let xmf = 0.5 * (xa + xb) - xaf;
    out = add(out, row + xai, d - d * xmf);
    return add(out, row + xai + 1, d * xmf);
  }
  let s = 1.0 / (xb - xa);
  let x0f = xa - xaf;
  let a0 = 0.5 * s * (1.0 - x0f) * (1.0 - x0f);
  let x1f = xb - xb.ceil() + 1.0;
  let am = 0.5 * s * x1f * x1f;
  out = add(out, row + xai, d * a0);
  if xbi == xai + 2 {
    out = add(out, row + xai + 1, d * (1.0 - a0 - am));
  } else {
    let a1 = s * (1.5 - x0f);
    out = add(out, row + xai + 1, d * (a1 - a0));
    for xi in xai + 2..xbi - 1 {
      out = add(out, row + xi, d * s);
    }
    let a2 = a1 + (xbi - xai - 3) as f64 * s;
    out = add(out, row + xbi - 1, d * (1.0 - a2 - am));
  }
  add(out, row + xbi, d * am)
}

function add(own acc: f64[], i: i32, v: f64): f64[] {
  if i < 0 || i >= acc.len() {
    return acc;
  }
  let old = acc[i];
  acc.with(i, old + v)
}

// A quadratic curve as lines, about one for each two pixels of its length.
function curve(r: Raster, x0: f64, y0: f64, cx: f64, cy: f64, x1: f64, y1: f64): Raster {
  let ddx = x0 - 2.0 * cx + x1;
  let ddy = y0 - 2.0 * cy + y1;
  let dev = (ddx * ddx + ddy * ddy).sqrt();
  let n = 1;
  if dev > 0.333 {
    let lines = (3.0 * dev).sqrt();
    if !(lines < r.cells as f64) {
      return Raster { ...r, cells: -1 };
    }
    n = 1 + lines as i32;
  }
  let out = r;
  let (px, py) = (x0, y0);
  for i in 1..n + 1 {
    let t = i as f64 / (n as f64);
    let u = 1.0 - t;
    let qx = u * u * x0 + 2.0 * u * t * cx + t * t * x1;
    let qy = u * u * y0 + 2.0 * u * t * cy + t * t * y1;
    out = line(out, px, py, qx, qy);
    px = qx;
    py = qy;
  }
  out
}

// A cubic curve as lines, about one for each two pixels of its length.
function cubic(r: Raster, x0: f64, y0: f64, c1: Point, c2: Point, x1: f64, y1: f64): Raster {
  let ax = x0 - 2.0 * c1.x + c2.x;
  let ay = y0 - 2.0 * c1.y + c2.y;
  let bx = c1.x - 2.0 * c2.x + x1;
  let by = c1.y - 2.0 * c2.y + y1;
  let dev = (ax * ax + ay * ay).max(bx * bx + by * by).sqrt();
  let n = 1;
  if dev > 0.333 {
    let lines = (6.0 * dev).sqrt();
    if !(lines < r.cells as f64) {
      return Raster { ...r, cells: -1 };
    }
    n = 1 + lines as i32;
  }
  let out = r;
  let (px, py) = (x0, y0);
  for i in 1..n + 1 {
    let t = i as f64 / (n as f64);
    let u = 1.0 - t;
    let qx = u * u * u * x0 + 3.0 * u * u * t * c1.x + 3.0 * u * t * t * c2.x + t * t * t * x1;
    let qy = u * u * u * y0 + 3.0 * u * u * t * c1.y + 3.0 * u * t * t * c2.y + t * t * t * y1;
    out = line(out, px, py, qx, qy);
    px = qx;
    py = qy;
  }
  out
}

// The most pixels of one bitmap. The coordinates of a glyph and the size are
// input, so their product does not set the allocation.
const MAX_BITMAP_PIXELS: f64 = 16777216.0;

// The coverage of glyph `g` at `px` pixels per em, with the pen `dx` of a
// pixel to the right of a pixel edge. A glyph whose box holds more than
// 16777216 pixels gives an empty bitmap, and so does a glyph whose lines
// cross more than 4194304 cells.
pub function (f: Font) render(g: i32, px: f64, dx: f64): Bitmap {
  let none = Bitmap { width: 0, height: 0, left: 0, top: 0, coverage: [] };
  let cs = contours(f, g);
  let scale = px / (f.units_per_em as f64);
  let (minx, miny, maxx, maxy) = bounds(cs, scale, dx);
  let wide = maxx.ceil() - minx.floor() + 1.0;
  let high = maxy.ceil() - miny.floor() + 1.0;
  if maxx <= minx || maxy <= miny || !(wide * high <= MAX_BITMAP_PIXELS) {
    return none;
  }
  let left = minx.floor() as i32;
  let top = miny.floor() as i32;
  let w = wide as i32;
  let h = high as i32;
  let acc: f64[] = [];
  for i in 0..w * h + 4 {
    acc = acc.append(0.0);
  }
  let r = Raster { w: w, h: h, acc: acc, cells: MAX_RASTER_CELLS };
  let m = Affine { xx: scale, yx: 0.0, xy: 0.0, yy: 0.0 - scale, dx: dx - left as f64, dy: 0.0 - top as f64 };
  for c in cs {
    r = outline(r, c, m);
  }
  if r.cells < 0 {
    return none;
  }
  Bitmap { width: w, height: h, left: left, top: top, coverage: shade(r) }
}

// The pixel edges of the contours `cs` at `scale`, moved `dx` to the
// right, with y down: the least x and y, then the greatest.
function bounds(cs: Point[][], scale: f64, dx: f64): (f64, f64, f64, f64) {
  let minx = 1.0e9;
  let miny = 1.0e9;
  let maxx = -1.0e9;
  let maxy = -1.0e9;
  for c in cs {
    for p in c {
      let x = p.x * scale + dx;
      let y = 0.0 - p.y * scale;
      minx = minx.min(x);
      maxx = maxx.max(x);
      miny = miny.min(y);
      maxy = maxy.max(y);
    }
  }
  (minx, miny, maxx, maxy)
}

// The coverage of each pixel: the running sum of the accumulated area,
// with its size held to 1.
function shade(r: Raster): u8[] {
  let cov: u8[] = [];
  let sum = 0.0;
  for i in 0..r.w * r.h {
    sum += r.acc[i];
    let a = sum.abs().min(1.0);
    cov = cov.append((a * 255.0 + 0.5) as u8);
  }
  cov
}

// Adds one contour: its lines and its curves, with the on-curve point
// between two control points that TrueType leaves out.
function outline(r: Raster, c: Point[], m: Affine): Raster {
  let n = c.len();
  if n < 2 {
    return r;
  }
  let pts: Point[] = [];
  for p in c {
    pts = pts.append(Point { ...p, x: m.xx * p.x + m.xy * p.y + m.dx, y: m.yx * p.x + m.yy * p.y + m.dy });
  }
  let (first, sx, sy) = start_point(pts);
  let out = r;
  let (cx, cy) = (sx, sy);
  let control = false;
  let (qx, qy) = (0.0, 0.0);
  let held: Point[] = [];
  for k in 1..n + 1 {
    let p = pts[(first + k) % n];
    if p.cubic {
      held = held.append(p);
      continue;
    }
    if held.len() == 2 {
      out = cubic(out, cx, cy, held[0], held[1], p.x, p.y);
      held = [];
    } else if p.on && control {
      out = curve(out, cx, cy, qx, qy, p.x, p.y);
    } else if p.on {
      out = line(out, cx, cy, p.x, p.y);
    } else if control {
      let mx = (qx + p.x) / 2.0;
      let my = (qy + p.y) / 2.0;
      out = curve(out, cx, cy, qx, qy, mx, my);
      cx = mx;
      cy = my;
    }
    if p.on {
      cx = p.x;
      cy = p.y;
    } else {
      qx = p.x;
      qy = p.y;
    }
    control = !p.on;
  }
  if control {
    return curve(out, cx, cy, qx, qy, sx, sy);
  }
  line(out, cx, cy, sx, sy)
}

// `p` with the part of a contour that goes to the point `q`. The part
// starts after a control point at (`qx`, `qy`) when `control` is true. A
// line to the `last` point is the line that closes the contour.
function with_point(own p: vector.Path, q: Point, control: bool, qx: f64, qy: f64, last: bool): vector.Path {
  if q.on && control {
    return p.quad_to(qx, qy, q.x, q.y);
  }
  if q.on {
    return if last { p } else { p.line_to(q.x, q.y) };
  }
  if control {
    return p.quad_to(qx, qy, (qx + q.x) / 2.0, (qy + q.y) / 2.0);
  }
  p
}

// `p` with the contour `c` as one closed part. As `outline`, it adds the
// on-curve point between two control points that TrueType leaves out.
function with_contour(own p: vector.Path, c: Point[]): vector.Path {
  let n = c.len();
  if n < 2 {
    return p;
  }
  let (first, sx, sy) = start_point(c);
  p = p.move_to(sx, sy);
  let control = false;
  let (qx, qy) = (0.0, 0.0);
  let held: Point[] = [];
  for k in 1..n + 1 {
    let q = c[(first + k) % n];
    if q.cubic {
      held = held.append(q);
      continue;
    }
    if held.len() == 2 {
      p = p.cubic_to(held[0].x, held[0].y, held[1].x, held[1].y, q.x, q.y);
      held = [];
    } else {
      p = with_point(p, q, control, qx, qy, k == n);
    }
    if !q.on {
      qx = q.x;
      qy = q.y;
    }
    control = !q.on;
  }
  if control {
    p = p.quad_to(qx, qy, sx, sy);
  }
  p.close()
}

// The outline of glyph `g` as a path, in font units with y up. Each
// contour is one closed part. A glyph with no outline gives an empty path.
pub function (f: Font) path(g: i32): vector.Path {
  let p = vector.path();
  for c in contours(f, g) {
    p = with_contour(p, c);
  }
  p
}

// The point where a contour starts: its first point on the curve, or the
// middle of its first two control points when it has none.
function start_point(pts: Point[]): (i32, f64, f64) {
  for i in 0..pts.len() {
    if pts[i].on {
      return (i, pts[i].x, pts[i].y);
    }
  }
  (0, (pts[0].x + pts[1].x) / 2.0, (pts[0].y + pts[1].y) / 2.0)
}
```

### `color glyphs`

A color glyph has a paint in the `COLR` table, and its colors come from the first palette of the `CPAL` table. A glyph of version 0 is a list of layers: each layer is the outline of a glyph in one color. A glyph of version 1 is a graph of paints. A paint can fill its area with a color or a gradient. It can also clip its child to a glyph outline, move its child, put layers on top of each other, or composite two paints.

`render_color` draws a color glyph into a buffer of premultiplied colors, one for each pixel of the clip box of the glyph. A paint gets the transform from its units to the pixels, and the coverage that the glyphs above it in the graph leave. A gradient finds the place of each pixel in its own units with the inverse of the transform.

```fern
<<color glyphs>>=
// The colors of a glyph, row by row: four bytes for each pixel, red,
// green, blue and alpha, with the color multiplied by the alpha. The box is
// that of `Bitmap`.
pub struct ColorBitmap { width: i32, height: i32, left: i32, top: i32, rgba: u8[] }

// An affine map: x' = xx x + xy y + dx, and y' = yx x + yy y + dy.
struct Affine { xx: f64, yx: f64, xy: f64, yy: f64, dx: f64, dy: f64 }

// A buffer of premultiplied colors in the range 0 to 1, and the pixels of
// the paint that draws into it: four values for each pixel.
struct Layer { w: i32, h: i32, rgba: f64[] }

// The most cells that the paints of one glyph can visit, and the most
// nesting of its paints. A paint visits PAINT_CELLS cells, and each pixel of
// the bitmap for a fill. The outline of a glyph also visits a cell for each
// point that it reads and for each cell that its lines cross. A hostile font
// can fill a large bitmap many times.
const MAX_PAINT_CELLS: i32 = 67108864;

const PAINT_CELLS: i32 = 1024;

const MAX_PAINT_DEPTH: i32 = 64;

// A paint that holds values for each pixel while its child draws is one more
// level of nesting for each LEVEL_VALUES values, or a part of them. Thus the
// most nesting also limits the memory of the paints: 33554432 values.
const LEVEL_VALUES: i32 = 524288;

// The most pixels of the bitmap of a color glyph, which holds five values of
// 64 bits for each pixel.
const MAX_COLOR_PIXELS: f64 = 2097152.0;

// A palette index that takes the color of the text.
const FOREGROUND: i32 = 65535;

function u24_at(b: [u8], at: i32): i32 {
  u8_at(b, at) << 16 | u16_at(b, at + 1)
}

function fixed(b: [u8], at: i32): f64 {
  u32_at(b, at) as f64 / 65536.0
}

// m after n: n applies first.
function times(m: Affine, n: Affine): Affine {
  Affine { xx: m.xx * n.xx + m.xy * n.yx, yx: m.yx * n.xx + m.yy * n.yx, xy: m.xx * n.xy + m.xy * n.yy, yy: m.yx * n.xy + m.yy * n.yy, dx: m.xx * n.dx + m.xy * n.dy + m.dx, dy: m.yx * n.dx + m.yy * n.dy + m.dy }
}

function shifted(dx: f64, dy: f64): Affine {
  Affine { xx: 1.0, yx: 0.0, xy: 0.0, yy: 1.0, dx: dx, dy: dy }
}

// `t` about the center (cx, cy).
function about(t: Affine, cx: f64, cy: f64): Affine {
  times(shifted(cx, cy), times(t, shifted(0.0 - cx, 0.0 - cy)))
}

// The inverse of `m`, or None when it has none.
function inverse(m: Affine): Option[Affine] {
  let det = m.xx * m.yy - m.xy * m.yx;
  if det.abs() < 1.0e-12 {
    return None;
  }
  let (xx, xy, yx, yy) = (m.yy / det, 0.0 - m.xy / det, 0.0 - m.yx / det, m.xx / det);
  Some(Affine { xx: xx, yx: yx, xy: xy, yy: yy, dx: 0.0 - xx * m.dx - xy * m.dy, dy: 0.0 - yx * m.dx - yy * m.dy })
}

// The offset of the paint of glyph `g` in the base glyph list of COLR
// version 1, or -1.
function base_paint(f: Font, g: i32): i32 {
  let b = f.data;
  let list = if f.colr < 0 || u16_at(b, f.colr) < 1 { 0 } else { u32_at(b, f.colr + 14) };
  if list == 0 {
    return -1;
  }
  let at = f.colr + list;
  let lo = 0;
  // As in `groups_glyph`, the records that the font has room for bound the
  // search.
  let hi = u32_at(b, at).min((b.len() - at - 4) / 6) - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let r = at + 4 + 6 * mid;
    let v = u16_at(b, r);
    if v == g {
      return at + u32_at(b, r + 2);
    }
    lo = if v < g { mid + 1 } else { lo };
    hi = if v < g { hi } else { mid - 1 };
  }
  -1
}

// The record of glyph `g` in the base glyph records of COLR version 0, or
// -1.
function base_record(f: Font, g: i32): i32 {
  let b = f.data;
  if f.colr < 0 {
    return -1;
  }
  let at = f.colr + u32_at(b, f.colr + 4);
  let lo = 0;
  let hi = u16_at(b, f.colr + 2) - 1;
  while lo <= hi {
    let mid = (lo + hi) / 2;
    let v = u16_at(b, at + 6 * mid);
    if v == g {
      return at + 6 * mid;
    }
    lo = if v < g { mid + 1 } else { lo };
    hi = if v < g { hi } else { mid - 1 };
  }
  -1
}

// Whether glyph `g` has colors in COLR.
function (f: Font) has_paints(g: i32): bool {
  f.cpal >= 0 && (base_paint(f, g) >= 0 || base_record(f, g) >= 0)
}

// Whether glyph `g` has colors: in COLR, or as a color bitmap.
pub function (f: Font) has_colors(g: i32): bool {
  f.has_paints(g) || f.has_bitmap(g)
}

// The premultiplied color of palette entry `i` of the first palette, with
// its alpha times `alpha`. The entry 65535 takes `fg`, an ARGB color.
function palette_color(f: Font, i: i32, alpha: f64, fg: i32): (f64, f64, f64, f64) {
  let b = f.data;
  let at = f.cpal + u32_at(b, f.cpal + 8) + 4 * (u16_at(b, f.cpal + 12) + i);
  let known = i < u16_at(b, f.cpal + 2);
  let bgra = if known { u32_at(b, at) } else { 0 };
  let argb = if i == FOREGROUND { fg } else { bgra << 24 | (bgra >> 8 & 255) << 16 | (bgra >> 16 & 255) << 8 | bgra >> 24 & 255 };
  let (r, g, bl, a) = (argb >> 16 & 255, argb >> 8 & 255, argb & 255, argb >> 24 & 255);
  let al = (a as f64 / 255.0 * alpha).max(0.0).min(1.0);
  (r as f64 / 255.0 * al, g as f64 / 255.0 * al, bl as f64 / 255.0 * al, al)
}

// The box of glyph `g` in font units: its clip box in COLR, or else its
// advance and the line metrics of the font.
function color_box(f: Font, g: i32): (f64, f64, f64, f64) {
  let b = f.data;
  let clips = if f.colr < 0 || u16_at(b, f.colr) < 1 { 0 } else { u32_at(b, f.colr + 22) };
  if clips != 0 {
    let at = f.colr + clips;
    for k in 0..u32_at(b, at + 1) {
      let r = at + 5 + 7 * k;
      if g >= u16_at(b, r) && g <= u16_at(b, r + 2) {
        let box = at + u24_at(b, r + 4);
        return (i16_at(b, box + 1) as f64, i16_at(b, box + 3) as f64, i16_at(b, box + 5) as f64, i16_at(b, box + 7) as f64);
      }
    }
  }
  (0.0, f.descender as f64, f.advance(g) as f64, f.ascender as f64)
}

// The colors of glyph `g` at `px` pixels to the em, with its pen `dx`
// pixels right of a pixel edge. The palette entry 65535 takes `fg`, an
// ARGB color. A glyph with no colors gives an empty bitmap, and so does a
// glyph whose box holds more than 2097152 pixels. A glyph with no paint in
// COLR draws its color bitmap.
pub function (f: Font) render_color(g: i32, px: f64, dx: f64, fg: i32): ColorBitmap {
  let empty = ColorBitmap { width: 0, height: 0, left: 0, top: 0, rgba: [] };
  if !f.has_paints(g) {
    return f.render_bitmap(g, px, dx);
  }
  let scale = px / (f.units_per_em as f64);
  let (x0, y0, x1, y1) = color_box(f, g);
  let left = (x0 * scale + dx).floor() as i32;
  let top = (0.0 - y1 * scale).floor() as i32;
  let w = (x1 * scale + dx).ceil() as i32 - left;
  let h = (0.0 - y0 * scale).ceil() as i32 - top;
  if w <= 0 || h <= 0 || !(w as f64 * (h as f64) <= MAX_COLOR_PIXELS) {
    return empty;
  }
  let m = Affine { xx: scale, yx: 0.0, xy: 0.0, yy: 0.0 - scale, dx: dx - left as f64, dy: 0.0 - top as f64 };
  let clip = full_clip(w * h);
  let layer = Layer { w: w, h: h, rgba: zeros(4 * w * h) };
  let at = base_paint(f, g);
  let out = if at >= 0 { painted(f, at, m, clip, layer, fg, 0, MAX_PAINT_CELLS).0 } else { layers_v0(f, g, m, clip, layer, fg) };
  let bytes: u8[] = [];
  for v in out.rgba {
    bytes = bytes.append((v.max(0.0).min(1.0) * 255.0 + 0.5) as u8);
  }
  ColorBitmap { width: w, height: h, left: left, top: top, rgba: bytes }
}

function full_clip(n: i32): f64[] {
  let out: f64[] = [];
  for _ in 0..n {
    out = out.append(1.0);
  }
  out
}

// The layers of glyph `g` of COLR version 0, each a glyph in one color.
function layers_v0(f: Font, g: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32): Layer {
  let b = f.data;
  let rec = base_record(f, g);
  let layers = f.colr + u32_at(b, f.colr + 8);
  let out = dst;
  let left = MAX_PAINT_CELLS;
  for k in 0..u16_at(b, rec + 4) {
    let room = left - PAINT_CELLS - out.w * out.h;
    if room < 0 {
      break;
    }
    let lr = layers + 4 * (u16_at(b, rec + 2) + k);
    let c = palette_color(f, u16_at(b, lr + 2), 1.0, fg);
    let (cover, after) = glyph_clip(f, u16_at(b, lr), m, clip, out.w, out.h, room);
    left = after;
    out = solid_over(out, cover, c);
  }
  out
}

// `clip` times the coverage of the outline of glyph `g` through `m`, and
// the cells that remain of `room`. A glyph with no room for its pixels, its
// points and its lines has no coverage.
function glyph_clip(f: Font, g: i32, m: Affine, clip: f64[], w: i32, h: i32, room: i32): (f64[], i32) {
  let (cs, read) = contours_read(f, g);
  let left = room - w * h - read;
  let cells = left.min(MAX_RASTER_CELLS);
  let r = Raster { w: w, h: h, acc: zeros(w * h + 4), cells: cells };
  for c in cs {
    r = outline(r, c, m);
  }
  if r.cells < 0 {
    return (zeros(w * h), (left - cells).max(0));
  }
  left -= cells - r.cells;
  let out = clip;
  let sum = 0.0;
  for i in 0..w * h {
    sum += r.acc[i];
    out = out.with(i, out[i] * sum.abs().min(1.0));
  }
  (out, left)
}

// `dst` with the color `c` over it, where `cover` is above 0.
function solid_over(own dst: Layer, cover: f64[], c: (f64, f64, f64, f64)): Layer {
  let px = dst.rgba;
  let (r, g, b, a) = c;
  for i in 0..dst.w * dst.h {
    let k = cover[i];
    if k > 0.0 {
      px = blended(px, 4 * i, r * k, g * k, b * k, a * k);
    }
  }
  Layer { ...dst, rgba: px }
}

// `px` with the premultiplied color (r, g, b, a) over the pixel at `at`.
function blended(own px: f64[], at: i32, r: f64, g: f64, b: f64, a: f64): f64[] {
  let keep = 1.0 - a;
  let out = px.with(at, r + px[at] * keep).with(at + 1, g + px[at + 1] * keep);
  out.with(at + 2, b + out[at + 2] * keep).with(at + 3, a + out[at + 3] * keep)
}

// `dst` after the paint at `at`, through the transform `m` and in the
// coverage `clip`, and the cells that are left of `budget`. A paint with no
// room for PAINT_CELLS cells and one fill does not draw.
function painted(f: Font, at: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32, depth: i32, budget: i32): (Layer, i32) {
  let b = f.data;
  let format = u8_at(b, at);
  let left = budget - PAINT_CELLS - dst.w * dst.h;
  if depth >= MAX_PAINT_DEPTH || left < 0 {
    return (dst, 0);
  }
  if format == 1 {
    return colr_layers(f, at, m, clip, dst, fg, depth, budget - PAINT_CELLS);
  }
  if format >= 10 && format <= 31 {
    return child_painted(f, at, format, m, clip, dst, fg, depth, budget - PAINT_CELLS);
  }
  if format == 32 {
    return composited(f, at, m, clip, dst, fg, depth, budget - PAINT_CELLS);
  }
  (filled(f, at, format, m, clip, dst, fg), left)
}

// `dst` with a solid color or a gradient over it, or as it is for a
// format that is not one of those.
function filled(f: Font, at: i32, format: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32): Layer {
  let b = f.data;
  if format == 2 || format == 3 {
    return solid_over(dst, clip, palette_color(f, u16_at(b, at + 1), f2dot14(b, at + 3), fg));
  }
  if format >= 4 && format <= 9 { gradient_over(f, at, m, clip, dst, fg) } else { dst }
}

// `dst` after a paint of the formats 10 to 31, which paints a child: in
// the outline of a glyph, as another color glyph, or through a transform.
function child_painted(f: Font, at: i32, format: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32, depth: i32, budget: i32): (Layer, i32) {
  let b = f.data;
  if format == 10 {
    let below = child_depth(depth, dst.w * dst.h);
    if below > MAX_PAINT_DEPTH {
      return (dst, 0);
    }
    let (cover, left) = glyph_clip(f, u16_at(b, at + 4), m, clip, dst.w, dst.h, budget);
    return painted(f, at + u24_at(b, at + 1), m, cover, dst, fg, below, left);
  }
  if format == 11 {
    let base = base_paint(f, u16_at(b, at + 1));
    return if base < 0 { (dst, budget) } else { painted(f, base, m, clip, dst, fg, depth + 1, budget) };
  }
  painted(f, at + u24_at(b, at + 1), times(m, paint_transform(b, at, format)), clip, dst, fg, depth + 1, budget)
}

// The depth of the child of a paint at `depth` that holds `values` values
// while the child draws.
function child_depth(depth: i32, values: i32): i32 {
  depth + 1 + (values + LEVEL_VALUES - 1) / LEVEL_VALUES
}

// The layers of a PaintColrLayers at `at`, from the layer list of COLR.
function colr_layers(f: Font, at: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32, depth: i32, budget: i32): (Layer, i32) {
  let b = f.data;
  let list = f.colr + u32_at(b, f.colr + 18);
  let out = dst;
  let left = budget;
  for k in 0..u8_at(b, at + 1) {
    let i = u32_at(b, at + 2) + k;
    if i < 0 || i >= u32_at(b, list) {
      break;
    }
    let (next, rest) = painted(f, list + u32_at(b, list + 4 + 4 * i), m, clip, out, fg, depth + 1, left);
    out = next;
    left = rest;
  }
  (out, left)
}

// The transform of a paint of the formats 12 to 31. A format of a
// variation, an odd one, has the fields of the format before it.
function paint_transform(b: [u8], at: i32, format: i32): Affine {
  let kind = format - (format & 1);
  if kind == 12 {
    let t = at + u24_at(b, at + 4);
    return Affine { xx: fixed(b, t), yx: fixed(b, t + 4), xy: fixed(b, t + 8), yy: fixed(b, t + 12), dx: fixed(b, t + 16), dy: fixed(b, t + 20) };
  }
  if kind == 14 {
    return shifted(i16_at(b, at + 4) as f64, i16_at(b, at + 6) as f64);
  }
  if kind == 16 || kind == 18 {
    let s = Affine { xx: f2dot14(b, at + 4), yx: 0.0, xy: 0.0, yy: f2dot14(b, at + 6), dx: 0.0, dy: 0.0 };
    return if kind == 18 { about(s, i16_at(b, at + 8) as f64, i16_at(b, at + 10) as f64) } else { s };
  }
  if kind == 20 || kind == 22 {
    let k = f2dot14(b, at + 4);
    let s = Affine { xx: k, yx: 0.0, xy: 0.0, yy: k, dx: 0.0, dy: 0.0 };
    return if kind == 22 { about(s, i16_at(b, at + 6) as f64, i16_at(b, at + 8) as f64) } else { s };
  }
  turned(b, at, kind)
}

// The rotation of a paint of the formats 24 to 27, or the skew of one of
// the formats 28 to 31.
function turned(b: [u8], at: i32, kind: i32): Affine {
  let deg = 3.14159265358979323846 / 180.0;
  if kind == 24 || kind == 26 {
    let a = f2dot14(b, at + 4) * 180.0 * deg;
    let r = Affine { xx: a.cos(), yx: a.sin(), xy: 0.0 - a.sin(), yy: a.cos(), dx: 0.0, dy: 0.0 };
    return if kind == 26 { about(r, i16_at(b, at + 6) as f64, i16_at(b, at + 8) as f64) } else { r };
  }
  let s = Affine { xx: 1.0, yx: (f2dot14(b, at + 6) * 180.0 * deg).tan(), xy: 0.0 - (f2dot14(b, at + 4) * 180.0 * deg).tan(), yy: 1.0, dx: 0.0, dy: 0.0 };
  if kind == 30 { about(s, i16_at(b, at + 8) as f64, i16_at(b, at + 10) as f64) } else { s }
}

// `dst` with the result of a PaintComposite over it: the source paint and
// the backdrop paint, each drawn alone, joined with the composite mode. The
// two layers and the join visit each pixel four times.
function composited(f: Font, at: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32, depth: i32, budget: i32): (Layer, i32) {
  let b = f.data;
  let room = budget - 4 * dst.w * dst.h;
  let below = child_depth(depth, 8 * dst.w * dst.h);
  if room < 0 || below > MAX_PAINT_DEPTH {
    return (dst, 0);
  }
  let blank = Layer { w: dst.w, h: dst.h, rgba: zeros(4 * dst.w * dst.h) };
  let (src, left) = painted(f, at + u24_at(b, at + 1), m, clip, blank, fg, below, room);
  let (back, rest) = painted(f, at + u24_at(b, at + 5), m, clip, Layer { ...src, rgba: zeros(4 * dst.w * dst.h) }, fg, below, left);
  let mode = u8_at(b, at + 4);
  let px = dst.rgba;
  for i in 0..dst.w * dst.h {
    let k = 4 * i;
    let (r, g, bl, a) = joined_colors(mode, src.rgba, back.rgba, k);
    px = blended(px, k, r, g, bl, a);
  }
  (Layer { ...dst, rgba: px }, rest)
}
```

The colors of a gradient come from its color line: a list of stops, each a place and a color, and a way to extend the line past its first and last stops. The colors between two stops mix in premultiplied form.

```fern
<<color glyphs>>=
// `dst` with the gradient of the formats 4 to 9 at `at` over it.
function gradient_over(f: Font, at: i32, m: Affine, clip: f64[], own dst: Layer, fg: i32): Layer {
  let b = f.data;
  let Some(inv) = inverse(m) else {
    return dst;
  };
  let format = u8_at(b, at);
  let line = color_stops(f, at + u24_at(b, at + 1), (format & 1) != 0, fg);
  let px = dst.rgba;
  for y in 0..dst.h {
    for x in 0..dst.w {
      let i = y * dst.w + x;
      if clip[i] <= 0.0 {
        continue;
      }
      let (qx, qy) = (x as f64 + 0.5, y as f64 + 0.5);
      if let Some(t) = gradient_place(b, at, format, inv.xx * qx + inv.xy * qy + inv.dx, inv.yx * qx + inv.yy * qy + inv.dy) {
        let (r, g, bl, a) = line_color(line, t);
        let k = clip[i];
        px = blended(px, 4 * i, r * k, g * k, bl * k, a * k);
      }
    }
  }
  Layer { ...dst, rgba: px }
}

// A color line: its extend mode, then each stop as five values: its place
// and its premultiplied color, in the order of the places.
struct ColorLine { extend: i32, stops: f64[] }

function color_stops(f: Font, at: i32, var: bool, fg: i32): ColorLine {
  let b = f.data;
  let size = if var { 10 } else { 6 };
  let stops: f64[] = [];
  for k in 0..u16_at(b, at + 1) {
    let s = at + 3 + size * k;
    let (r, g, bl, a) = palette_color(f, u16_at(b, s + 2), f2dot14(b, s + 4), fg);
    stops = sorted_stop(stops, [f2dot14(b, s), r, g, bl, a]);
  }
  ColorLine { extend: u8_at(b, at), stops: stops }
}

// `stops` with `stop` after each stop of the same or an earlier place.
function sorted_stop(stops: f64[], stop: f64[]): f64[] {
  let at = stops.len();
  while at > 0 && stops[at - 5] > stop[0] {
    at -= 5;
  }
  stops.take(at).concat(stop).concat(stops.drop(at))
}

// The color of `line` at the place `t`.
function line_color(line: ColorLine, t: f64): (f64, f64, f64, f64) {
  let s = line.stops;
  let n = s.len() / 5;
  if n == 0 {
    return (0.0, 0.0, 0.0, 0.0);
  }
  let (lo, hi) = (s[0], s[5 * (n - 1)]);
  let span = hi - lo;
  let u = if span <= 0.0 || line.extend == 0 {
    t.max(lo).min(hi)
  } else if line.extend == 1 {
    lo + ((t - lo) / span - ((t - lo) / span).floor()) * span
  } else {
    let q = ((t - lo) / span).abs();
    let p = q - 2.0 * (q / 2.0).floor();
    lo + (1.0 - (1.0 - p).abs()) * span
  };
  let k = 0;
  while k + 1 < n && s[5 * (k + 1)] < u {
    k += 1;
  }
  if k + 1 >= n || u <= s[5 * k] {
    return (s[5 * k + 1], s[5 * k + 2], s[5 * k + 3], s[5 * k + 4]);
  }
  let (a, z) = (5 * k, 5 * (k + 1));
  let w = (u - s[a]) / (s[z] - s[a]);
  (s[a + 1] + (s[z + 1] - s[a + 1]) * w, s[a + 2] + (s[z + 2] - s[a + 2]) * w, s[a + 3] + (s[z + 3] - s[a + 3]) * w, s[a + 4] + (s[z + 4] - s[a + 4]) * w)
}

// The place on the color line of the point (x, y) in the units of the
// gradient at `at`, or None where the gradient draws nothing.
function gradient_place(b: [u8], at: i32, format: i32, x: f64, y: f64): Option[f64] {
  let p: f64[] = [];
  for k in 0..6 {
    p = p.append(i16_at(b, at + 4 + 2 * k) as f64);
  }
  if format <= 5 {
    // p0, p1 and p2: the line from p0 to p1, turned so that it is at a
    // right angle to the line from p0 to p2.
    let (dx, dy) = (p[4] - p[0], p[5] - p[1]);
    let (nx, ny) = (0.0 - dy, dx);
    let nn = nx * nx + ny * ny;
    let along = if nn == 0.0 { 0.0 } else { ((p[2] - p[0]) * nx + (p[3] - p[1]) * ny) / nn };
    let (vx, vy) = (nx * along, ny * along);
    let vv = vx * vx + vy * vy;
    return if vv == 0.0 { None } else { Some(((x - p[0]) * vx + (y - p[1]) * vy) / vv) };
  }
  if format <= 7 {
    return radial_place(p, x, y);
  }
  let deg = 180.0 / 3.14159265358979323846;
  let start = (f2dot14(b, at + 8) + 1.0) * 180.0;
  let end = (f2dot14(b, at + 10) + 1.0) * 180.0;
  let angle = (y - p[1]).atan2(x - p[0]) * deg;
  let a = if angle < 0.0 { angle + 360.0 } else { angle };
  if end == start { None } else { Some((a - start) / (end - start)) }
}

// The largest place t of a two-circle gradient where the circle of t,
// with a radius of 0 or more, passes through (x, y). `p` holds x0, y0,
// r0, x1, y1 and r1.
function radial_place(p: f64[], x: f64, y: f64): Option[f64] {
  let (cdx, cdy, dr) = (p[3] - p[0], p[4] - p[1], p[5] - p[2]);
  let (pdx, pdy) = (x - p[0], y - p[1]);
  let a = cdx * cdx + cdy * cdy - dr * dr;
  let bb = pdx * cdx + pdy * cdy + p[2] * dr;
  let c = pdx * pdx + pdy * pdy - p[2] * p[2];
  if a.abs() < 1.0e-9 {
    let t = if bb == 0.0 { -1.0e9 } else { c / (2.0 * bb) };
    return if bb != 0.0 && p[2] + t * dr >= 0.0 { Some(t) } else { None };
  }
  let disc = bb * bb - a * c;
  if disc < 0.0 {
    return None;
  }
  let (t1, t2) = ((bb + disc.sqrt()) / a, (bb - disc.sqrt()) / a);
  let (hi, lo) = (t1.max(t2), t1.min(t2));
  if p[2] + hi * dr >= 0.0 {
    return Some(hi);
  }
  if p[2] + lo * dr >= 0.0 { Some(lo) } else { None }
}
```

A composite mode joins a source color with a backdrop color. The modes 0 to 12 are those of Porter and Duff. The modes 13 to 23 blend each channel. The modes 24 to 27 blend the hue, the saturation and the luminosity. The W3C compositing rules give each of these modes.

```fern
<<color glyphs>>=
// The source of `src` and the backdrop of `back` at `k`, joined with the
// composite mode `mode`. The colors are premultiplied.
function joined_colors(mode: i32, src: f64[], back: f64[], k: i32): (f64, f64, f64, f64) {
  let (sa, da) = (src[k + 3], back[k + 3]);
  if mode <= 12 {
    let (fs, fd) = porter_duff(mode, sa, da);
    let mix = (c: i32): f64 => (src[k + c] * fs + back[k + c] * fd).min(1.0);
    return (mix(0), mix(1), mix(2), mix(3));
  }
  let s = unpremultiplied(src, k);
  let d = unpremultiplied(back, k);
  let mixed = if mode >= 24 { hsl_blend(mode, s, d) } else { [channel_blend(mode, s[0], d[0]), channel_blend(mode, s[1], d[1]), channel_blend(mode, s[2], d[2])] };
  let joined = (c: i32): f64 => src[k + c] * (1.0 - da) + back[k + c] * (1.0 - sa) + sa * da * mixed[c];
  (joined(0), joined(1), joined(2), sa + da - sa * da)
}

// The factors of the source and of the backdrop for a Porter-Duff mode.
function porter_duff(mode: i32, sa: f64, da: f64): (f64, f64) {
  let pairs = [(0.0, 0.0), (1.0, 0.0), (0.0, 1.0), (1.0, 1.0 - sa), (1.0 - da, 1.0), (da, 0.0), (0.0, sa), (1.0 - da, 0.0), (0.0, 1.0 - sa), (da, 1.0 - sa), (1.0 - da, sa), (1.0 - da, 1.0 - sa), (1.0, 1.0)];
  pairs[mode]
}

function unpremultiplied(px: f64[], k: i32): f64[] {
  let a = px[k + 3];
  if a <= 0.0 {
    return [0.0, 0.0, 0.0];
  }
  [(px[k] / a).min(1.0), (px[k + 1] / a).min(1.0), (px[k + 2] / a).min(1.0)]
}

// The blend of the source channel `s` and the backdrop channel `d`.
function channel_blend(mode: i32, s: f64, d: f64): f64 {
  if mode == 13 {
    return s + d - s * d;
  }
  if mode == 14 {
    return hard_light(d, s);
  }
  if mode == 15 || mode == 16 {
    return if mode == 15 { s.min(d) } else { s.max(d) };
  }
  if mode == 17 {
    return if d == 0.0 { 0.0 } else if s >= 1.0 { 1.0 } else { (d / (1.0 - s)).min(1.0) };
  }
  more_channel_blend(mode, s, d)
}

// The blend of a channel for the modes 18 to 23.
function more_channel_blend(mode: i32, s: f64, d: f64): f64 {
  if mode == 18 {
    return if d >= 1.0 { 1.0 } else if s <= 0.0 { 0.0 } else { 1.0 - ((1.0 - d) / s).min(1.0) };
  }
  if mode == 19 {
    return hard_light(s, d);
  }
  if mode == 20 {
    return soft_light(s, d);
  }
  if mode == 21 || mode == 22 {
    return if mode == 21 { (s - d).abs() } else { s + d - 2.0 * s * d };
  }
  s * d
}

function hard_light(s: f64, d: f64): f64 {
  if s <= 0.5 {
    return d * 2.0 * s;
  }
  let t = 2.0 * s - 1.0;
  d + t - d * t
}

function soft_light(s: f64, d: f64): f64 {
  if s <= 0.5 {
    return d - (1.0 - 2.0 * s) * d * (1.0 - d);
  }
  let dd = if d <= 0.25 { ((16.0 * d - 12.0) * d + 4.0) * d } else { d.sqrt() };
  d + (2.0 * s - 1.0) * (dd - d)
}

// The blend of the colors `s` and `d` by hue, saturation, color or
// luminosity.
function hsl_blend(mode: i32, s: f64[], d: f64[]): f64[] {
  if mode == 24 {
    return with_lum(with_sat(s, sat(d)), lum(d));
  }
  if mode == 25 {
    return with_lum(with_sat(d, sat(s)), lum(d));
  }
  if mode == 26 { with_lum(s, lum(d)) } else { with_lum(d, lum(s)) }
}

function lum(c: f64[]): f64 {
  0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2]
}

function sat(c: f64[]): f64 {
  c[0].max(c[1]).max(c[2]) - c[0].min(c[1]).min(c[2])
}

function with_lum(c: f64[], l: f64): f64[] {
  let d = l - lum(c);
  let m = c.map((v: f64): f64 => v + d);
  let lm = lum(m);
  let (lo, hi) = (m[0].min(m[1]).min(m[2]), m[0].max(m[1]).max(m[2]));
  m.map((v: f64): f64 => if lo < 0.0 { lm + (v - lm) * lm / (lm - lo) } else if hi > 1.0 { lm + (v - lm) * (1.0 - lm) / (hi - lm) } else { v })
}

function with_sat(c: f64[], s: f64): f64[] {
  let (lo, hi) = (c[0].min(c[1]).min(c[2]), c[0].max(c[1]).max(c[2]));
  c.map((v: f64): f64 => if hi > lo { (v - lo) * s / (hi - lo) } else { 0.0 })
}
```

### `bitmap glyphs`

The `sbix` table has a strike for each size too. A strike has the offset of the data of each glyph, and the data holds the PNG file.

The `CBLC` table has a strike for each size of the bitmaps. A strike has index subtables, each for a range of glyphs. An index subtable gives the place of the image of a glyph in the `CBDT` table. The image is a PNG file. Its metrics are in pixels of the strike: the size of the image, and the place of its top left corner from the pen on the baseline.

```fern
<<bitmap glyphs>>=
// The most pixels of the PNG image of a color bitmap.
const MAX_SBIT_PIXELS: i32 = 1048576;

function i8_at(b: [u8], at: i32): i32 {
  let v = u8_at(b, at);
  if v >= 128 { v - 256 } else { v }
}

// The image of a glyph in a strike: the offset and the length of its PNG
// file, the place of its left edge and of its top edge from the pen in
// pixels of the strike, with y up, and the pixels to the em of the strike
// on each axis. `len` is 0 for no image. With `bottom`, `top` is the place
// of the bottom edge.
struct Sbit { at: i32, len: i32, left: i32, top: i32, ppem_x: i32, ppem_y: i32, bottom: bool }

const NO_SBIT: Sbit = Sbit { at: 0, len: 0, left: 0, top: 0, ppem_x: 0, ppem_y: 0, bottom: false };

// The offset in an index subtable of format 4 or 5 of the entry of glyph
// `g`: the glyph ids start at `ids`, each in `step` bytes, and there are
// `n` of them. It gives -1 for no entry.
function sbit_entry(b: [u8], ids: i32, step: i32, n: i32, g: i32): i32 {
  for k in 0..n.min(65536) {
    if u16_at(b, ids + step * k) == g {
      return k;
    }
  }
  -1
}

// The offsets of the CBDT, the CBLC and the sbix tables of the font at
// `base`, or -1. A font has the CBDT and the CBLC tables together.
function bitmap_tables(b: [u8], base: i32): (i32, i32, i32) {
  let cbdt = table(b, base, "CBDT");
  let cblc = table(b, base, "CBLC");
  let sbix = table(b, base, "sbix");
  if cbdt >= 0 && cblc >= 0 { (cbdt, cblc, sbix) } else { (-1, -1, sbix) }
}

// Where the image of glyph `g` is, from the index subtable at `sub` whose
// first glyph is `first`: its offset, its length, and the offset of the
// metrics of each image of the subtable, or -1. `data` is the offset of
// the images of the subtable. The offset of the image is -1 for no image.
function sbit_place(b: [u8], sub: i32, data: i32, g: i32, first: i32): (i32, i32, i32) {
  let index = u16_at(b, sub);
  let k = g - first;
  if index == 1 {
    return (data + u32_at(b, sub + 8 + 4 * k), u32_at(b, sub + 12 + 4 * k) - u32_at(b, sub + 8 + 4 * k), -1);
  }
  if index == 2 {
    return (data + u32_at(b, sub + 8) * k, u32_at(b, sub + 8), sub + 12);
  }
  if index == 3 {
    return (data + u16_at(b, sub + 8 + 2 * k), u16_at(b, sub + 10 + 2 * k) - u16_at(b, sub + 8 + 2 * k), -1);
  }
  if index == 4 {
    let j = sbit_entry(b, sub + 12, 4, u32_at(b, sub + 8), g);
    return if j < 0 { (-1, 0, -1) } else { (data + u16_at(b, sub + 14 + 4 * j), u16_at(b, sub + 18 + 4 * j) - u16_at(b, sub + 14 + 4 * j), -1) };
  }
  if index == 5 {
    let j = sbit_entry(b, sub + 24, 2, u32_at(b, sub + 20), g);
    return if j < 0 { (-1, 0, -1) } else { (data + u32_at(b, sub + 8) * j, u32_at(b, sub + 8), sub + 12) };
  }
  (-1, 0, -1)
}

// The number of bytes of metrics before the length of the PNG file in the
// image format `image`, or -1 for a format with no PNG file. The image
// format 19 has its metrics in the index subtable.
function sbit_head(image: i32): i32 {
  if image == 17 { 5 } else if image == 18 { 8 } else if image == 19 { 0 } else { -1 }
}

// The image of the image format `image` in the `len` bytes at `at`, for
// the strike whose record is at `r`. `shared` is the offset of the metrics
// of each image of the subtable, or -1. The metrics start with the height
// and the width, and then the place of the left edge and of the top edge.
function sbit_png(f: Font, r: i32, image: i32, at: i32, len: i32, shared: i32): Sbit {
  let b = f.data;
  let head = sbit_head(image);
  let metrics = if head > 0 { at } else { shared };
  if head < 0 || metrics < 0 || at < f.cbdt || len <= head + 4 || len > b.len() - at {
    return NO_SBIT;
  }
  let size = u32_at(b, at + head);
  if size <= 0 || size > len - head - 4 {
    return NO_SBIT;
  }
  Sbit { at: at + head + 4, len: size, left: i8_at(b, metrics + 2), top: i8_at(b, metrics + 3), ppem_x: u8_at(b, r + 44), ppem_y: u8_at(b, r + 45), bottom: false }
}

// The image of glyph `g` in the strike whose record is at `r`.
function sbit(f: Font, r: i32, g: i32): Sbit {
  let b = f.data;
  if g < u16_at(b, r + 40) || g > u16_at(b, r + 42) {
    return NO_SBIT;
  }
  let array = f.cblc + u32_at(b, r);
  for k in 0..u32_at(b, r + 8).min(65536) {
    let e = array + 8 * k;
    let first = u16_at(b, e);
    if g < first || g > u16_at(b, e + 2) {
      continue;
    }
    let sub = array + u32_at(b, e + 4);
    let (at, len, shared) = sbit_place(b, sub, f.cbdt + u32_at(b, sub + 4), g, first);
    return sbit_png(f, r, u16_at(b, sub + 2), at, len, shared);
  }
  NO_SBIT
}

// The one of the images `best` and `s` for `px` pixels to the em: the one
// of the smallest strike that is not smaller, or else of the largest.
function better(best: Sbit, s: Sbit, px: f64): Sbit {
  if s.len <= 0 || s.ppem_x <= 0 || s.ppem_y <= 0 {
    return best;
  }
  if best.len <= 0 {
    return s;
  }
  let enough = s.ppem_y as f64 >= px;
  if enough != best.ppem_y as f64 >= px {
    return if enough { s } else { best };
  }
  if s.ppem_y != best.ppem_y && s.ppem_y < best.ppem_y == enough { s } else { best }
}

// The image of glyph `g` in the strike at `strike` of the `sbix` table.
// The data of a glyph has the place of the bottom left corner of its image,
// a type of four letters and the image. The type `dupe` gives the glyph
// that has the image, and `again` is whether to read that glyph.
function sbix_image(f: Font, strike: i32, g: i32, again: bool): Sbit {
  let b = f.data;
  let ppem = u16_at(b, strike);
  let at = strike + u32_at(b, strike + 4 + 4 * g);
  let len = u32_at(b, strike + 8 + 4 * g) - u32_at(b, strike + 4 + 4 * g);
  if g < 0 || g >= f.glyphs || at < strike || len <= 8 || len > b.len() - at {
    return NO_SBIT;
  }
  if table_tag(b, at + 4, "dupe") {
    return if again && len >= 10 { sbix_image(f, strike, u16_at(b, at + 8), false) } else { NO_SBIT };
  }
  if !table_tag(b, at + 4, "png ") {
    return NO_SBIT;
  }
  Sbit { at: at + 8, len: len - 8, left: i16_at(b, at), top: i16_at(b, at + 2), ppem_x: ppem, ppem_y: ppem, bottom: true }
}

function table_tag(b: [u8], at: i32, tag: string): bool {
  at >= 0 && b.len() >= at + 4 && b[at] == tag[0] && b[at + 1] == tag[1] && b[at + 2] == tag[2] && b[at + 3] == tag[3]
}

// The image of glyph `g` for `px` pixels to the em, from `CBDT` or else
// from `sbix`. It comes from the smallest strike with the glyph that is
// not smaller, or else from the largest.
function sbit_for(f: Font, g: i32, px: f64): Sbit {
  let b = f.data;
  let best = NO_SBIT;
  if f.cblc >= 0 {
    for i in 0..u32_at(b, f.cblc + 4).min(256) {
      best = better(best, sbit(f, f.cblc + 8 + 48 * i, g), px);
    }
  }
  if best.len <= 0 && f.sbix >= 0 {
    for i in 0..u32_at(b, f.sbix + 4).min(256) {
      best = better(best, sbix_image(f, f.sbix + u32_at(b, f.sbix + 8 + 4 * i), g, true), px);
    }
  }
  best
}

// Whether glyph `g` has a color bitmap.
pub function (f: Font) has_bitmap(g: i32): bool {
  sbit_for(f, g, 0.0).len > 0
}

// The part of the range from `from` to `to` that the cell `k` holds.
function cell_part(k: i32, from: f64, to: f64): f64 {
  (to.min((k + 1) as f64) - from.max(k as f64)).max(0.0)
}

// The premultiplied color of the pixel (x, y) of `img` at a scale of `sx`
// and `sy`: the mean of the part of the image that the pixel covers.
function mean(img: png.Image, x: i32, y: i32, sx: f64, sy: f64): (u8, u8, u8, u8) {
  let (x0, y0) = (x as f64 / sx, y as f64 / sy);
  let x1 = ((x + 1) as f64 / sx).min(img.width as f64);
  let y1 = ((y + 1) as f64 / sy).min(img.height as f64);
  let (r, g, b, a) = (0.0, 0.0, 0.0, 0.0);
  for v in y0.floor() as i32..y1.ceil() as i32 {
    let tall = cell_part(v, y0, y1);
    for u in x0.floor() as i32..x1.ceil() as i32 {
      let k = 4 * (v * img.width + u);
      let part = tall * cell_part(u, x0, x1) * (img.rgba[k + 3] as f64);
      r += part * (img.rgba[k] as f64);
      g += part * (img.rgba[k + 1] as f64);
      b += part * (img.rgba[k + 2] as f64);
      a += part;
    }
  }
  // The pixel is 1 / sx wide and 1 / sy high in the image.
  let whole = sx * sy;
  ((r * whole / 255.0 + 0.5) as u8, (g * whole / 255.0 + 0.5) as u8, (b * whole / 255.0 + 0.5) as u8, (a * whole + 0.5) as u8)
}

// The place in font units from which an `sbix` image of glyph `g` has its
// offset. As in FreeType, it is the bottom left corner of the box of a
// simple glyph, with the left side bearing as its left edge, or else the pen.
function sbix_origin(f: Font, g: i32): (i32, i32) {
  let (at, _) = if f.loca < 0 { (-1, -1) } else { glyph_span(f, g) };
  if at < 0 || i16_at(f.data, at) <= 0 {
    return (0, 0);
  }
  (left_bearing(f, g, 0), i16_at(f.data, at + 4))
}

// The color bitmap of glyph `g` at `px` pixels to the em, with its pen
// `dx` pixels right of a pixel edge. Each pixel is the mean of the part of
// the image that it covers. A glyph with no color bitmap, or with one that
// is not a PNG file of MAX_SBIT_PIXELS pixels at most, gives an empty
// bitmap.
function (f: Font) render_bitmap(g: i32, px: f64, dx: f64): ColorBitmap {
  let empty = ColorBitmap { width: 0, height: 0, left: 0, top: 0, rgba: [] };
  let s = sbit_for(f, g, px);
  if s.len <= 0 || !(px > 0.0) {
    return empty;
  }
  let Ok(img) = png.decode_rgba8(f.data[s.at:s.at + s.len], MAX_SBIT_PIXELS) else {
    return empty;
  };
  let (sx, sy) = (px / (s.ppem_x as f64), px / (s.ppem_y as f64));
  let above = if s.bottom { s.top + img.height } else { s.top };
  let (ox, oy) = if s.bottom { sbix_origin(f, g) } else { (0, 0) };
  let em = px / (f.units_per_em as f64);
  let w = (img.width as f64 * sx).ceil() as i32;
  let h = (img.height as f64 * sy).ceil() as i32;
  if w <= 0 || h <= 0 || !(w as f64 * (h as f64) <= MAX_COLOR_PIXELS) {
    return empty;
  }
  let out: u8[] = [];
  for y in 0..h {
    for x in 0..w {
      let (r, gr, b, a) = mean(img, x, y, sx, sy);
      out = out.append(r).append(gr).append(b).append(a);
    }
  }
  ColorBitmap { width: w, height: h, left: (s.left as f64 * sx + ox as f64 * em + dx).floor() as i32, top: (0.0 - above as f64 * sy - oy as f64 * em).floor() as i32, rgba: out }
}
```

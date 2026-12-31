# Text shaping

This module gives the glyphs of a font for a text, and their positions. It substitutes the glyphs for ligatures and for marks, for the joining forms of Arabic, and for the conjuncts of Indic scripts. It follows the rules of HarfBuzz for Hebrew, Thai, Lao, Khmer, Myanmar and Korean too. Its Universal Shaping Engine shapes Sinhala, Tibetan, Javanese and about ninety other scripts. Then it moves the glyphs: for the kerning, the cursive joins and the marks on their bases.

A font with no GPOS table takes the kerning of its `kern` table. Its marks go on their bases by the boxes of the glyphs, as in HarfBuzz.

## Model

`shape` takes a text in logical order and the OpenType tag of its script, such as `"arab"`, `"deva"` or `"taml"`. It gives a `truetype.Run`: the glyphs in logical order, with the cluster of each glyph and its position. A cluster is the index of the first character that the glyph shows. A mark has the cluster of its base.

`script_tag(code)` gives the tag for the ISO 15924 code that `unicode.script` and `unicode.script_runs` give.

For more than one text in the same font and script, call `shaper(font, script)` one time and use `shaper.shape(text)` for each text. The shaper gives the same result as `shape`, for each script. It keeps the lookups of each stage. Each lookup has a table of the glyphs that it can start at, so a lookup that cannot apply takes little time. A shaper takes less than half a millisecond to make for the fonts in the table below.

The table has the time for each glyph in nanoseconds on one x86-64 host on 2026-12-27, with `-O`. `scripts/bench-shape` gives it: the least of 12 runs over 800 lines of 100 words. The glyphs, the advances and the clusters of the two shapers were the same.

| Text | Font | One shaper | HarfBuzz 15.0.0 |
|---|---|---|---|
| English | Roboto | 54 | 56 |
| Arabic | a subset of Noto Naskh Arabic | 230 | 132 |
| Hindi | a subset of Noto Sans Devanagari | 658 | 377 |

A position is the advance of the glyph and its offset from its pen, in font units. A glyph goes at its pen and its offset, and the pen then moves by its advance. In a right-to-left run, the glyph that is last in logical order goes first, at the left.

`vertical_shaper(font, script)` makes a shaper for a vertical line, for Han, the kana, Hangul and the other scripts whose characters stay upright. The section "Vertical lines" tells the difference.

Shaping has these steps, in the order of HarfBuzz:

1. Each character starts a cluster. A mark, a ZWJ and the other characters that continue a grapheme take the cluster of the character before them.
2. In Thai and Lao, the sara am splits, as the section `thai` tells. In a right-to-left run, a bracket and the other mirrored characters become their mirror when the font has it.
3. A character with a canonical decomposition splits into its parts by steps. A step applies while the font has a glyph for its second part. A character that has a glyph and no mark after it stays whole. A character with no glyph and no mark after it splits by the fewest steps that give a glyph. In the Indic scripts, U+0958 and the other characters split.
4. When a mark follows the first character of the text, the marks after each base go in order. The order is that of their combining class. Among the Arabic marks, the shadda goes first. In Arabic, the modifier combining marks, such as the hamza above, then go first among the marks of the same class. In Hebrew, a sheva or a hiriq after a patah or a qamats moves after the next meteg or mark below.
5. Then a mark joins the starter before it when the two compose and the font has a glyph for the result. Thus U+064A and the hamza above become U+0626, and U+0928 and the nukta become U+0929. In a Hebrew font with no `mark` feature, a letter and a point also become their presentation form, such as U+FB2A.
6. Each character takes the glyph that the character map of the font gives. A space that the font does not have takes the glyph of the space, with the width that HarfBuzz gives it. U+2011 takes the glyph of U+2010.
7. In Arabic, each letter takes a form: isolated, initial, medial or final. It is the joining form of the letter between its neighbours, from its Unicode joining type. A mark is transparent: it does not stop the letters on its two sides from joining. The Indic scripts go through the Indic shaper, which the section "Indic scripts" tells.
8. The lookups of the GSUB features apply in stages. A lookup of a form applies only to the letters of that form. An Arabic font with no lookups of the forms takes the lookups that HarfBuzz makes from its presentation forms, as the section `arabic fallback` tells.
9. Each glyph takes its advance from the font. Then the lookups of the GPOS features apply in one stage: `abvm`, `blwm`, `curs`, `dist`, `kern`, `mark` and `mkmk`. For Hebrew, they apply only when the GPOS table has the script `hebr`. The `kern` table applies next, unless the GPOS table has the feature `kern`.
10. Each mark, of the GDEF class 3, has no advance, but in the Indic scripts a mark keeps its advance. In a font with no glyph classes, a mark is a character of the general category Mn. A default ignorable glyph, such as a ZWJ, has no advance and no offset. Each glyph that a lookup attached takes the offsets of the glyph that it attaches to. In a font with no GPOS table, the marks go on their bases, as the section `positions` tells.
11. Each default ignorable glyph becomes the glyph of the space. In a font with no space, the default ignorable glyphs go, and their clusters join those next to them.

A default ignorable glyph does not stop a lookup when the lookup can skip it. A glyph that a GSUB lookup substituted is not default ignorable, as in HarfBuzz. Thus a ligature that starts with a ZWJ shows. The flags of each feature tell which ZWNJ and ZWJ glyphs a lookup can skip, as in HarfBuzz.

The features of the direction apply in the stage after `rvrn`. They are `ltra` and `ltrm` in a run from left to right, and `rtla` and `rtlm` in a run from right to left. `rtlm` applies only to the characters that did not change to their mirror.

The Arabic stages are `rvrn`, then the features of the direction, then `ccmp` and `locl`. Then `isol`, `fina`, `medi`, `init`, `rlig` and `calt` apply one at a time, and then `liga`, `clig` and `mset`. In a font with `rclt`, the stage of `calt` also holds `rclt`, `liga`, `clig` and `mset`. Other scripts have the stage `rvrn`, then one stage of the features of the direction, `ccmp`, `locl`, `rlig`, `calt`, `clig`, `liga` and `rclt`.

## Hebrew, Thai and Lao

Hebrew (`hebr`) goes from right to left. Thai (`thai`) and Lao (`lao `, with a space) go from left to right, and take the stages of the default shaper. The differences from the default shaper are in the steps 2, 4, 5 and 9 above, and in the section `thai`. Khmer (`khmr`) and Myanmar (`mymr`) take shapers of their own, which the sections `khmer` and `myanmar` tell. The section `use` tells the Universal Shaping Engine, and the section `hangul` the Hangul shaper of Korean.

## Indic scripts

`shape` follows the Indic shaper of HarfBuzz for nine scripts. They are Devanagari (`deva`), Bengali (`beng`), Gurmukhi (`guru`), Gujarati (`gujr`), Oriya (`orya`), Tamil (`taml`), Telugu (`telu`), Kannada (`knda`) and Malayalam (`mlym`). A font with the new tag of the script, such as `dev2` or `mlm2`, takes the rules of the new Indic specification. A font with the old tag only takes the rules of the old one. A font that has neither tag, but has `DFLT` or `latn`, takes the default shaper.

Each script has the configuration that HarfBuzz gives it: its virama, where its reph goes, and how a reph forms. In Telugu a reph forms only with a ZWJ, and in Malayalam it is the dot reph U+0D4E. In Telugu and Kannada the below-base forms apply only after the base. Kannada, Malayalam and Tamil have rules of their own in the reorderings.

1. Each character has an Indic category and an Indic position, from the table that `scripts/gen-indic-table.py` writes.
2. The stage `rvrn` applies. Then the text splits into syllables with the grammar of HarfBuzz: consonant syllables, vowel syllables, standalone clusters, symbol clusters and broken clusters. Each other character is a syllable alone. The features `locl` and `ccmp` apply in each syllable.
3. A consonant whose glyph takes a below-base or post-base form with the virama, by the lookups of the font, has that position. A broken cluster gets a dotted circle at its start, when the font has one.
4. The initial reordering finds the base consonant of each syllable, and a Ra and a virama at its start that become a reph. The characters then go in the order of their positions, so that a pre-base matra comes first. Each glyph gets the masks of the features that apply to it.
5. The features `nukt`, `akhn`, `rphf`, `rkrf`, `pref`, `blwf`, `abvf`, `half`, `pstf`, `vatu` and `cjct` apply one at a time, each in one syllable.
6. The final reordering moves a pre-base matra after the half forms, and the reph to its place near the end of the syllable.
7. The features `init`, `pres`, `abvs`, `blws`, `psts`, `haln`, `rlig`, `calt`, `clig` and `rclt` apply in one stage. The GPOS features follow.

The clusters join as HarfBuzz joins them when glyphs move. The tags of the Universal Shaping Engine, such as `dev3`, are not used. The table holds the blocks that HarfBuzz gives the Indic shaper: the nine Indic blocks, Vedic Extensions and Devanagari Extended, and the placeholders and joiners of Basic Latin, Latin-1 and General Punctuation.

## Vertical lines

In a vertical line, the pen is on the center line of the text and moves down. A `Run` for such a line has `pos.down`, and each advance is the way that the pen moves down. The offset of a glyph goes from the pen to the usual origin of the glyph. It is thus the half of its advance to the left, and the height of its vertical origin down.

The feature `vert` gives the vertical form of a glyph, such as that of a comma or of a bracket. When the script has no such feature, the feature of another script in the font applies. In a font with no feature `vert`, a character takes the vertical form of Unicode, such as U+FE35, when the font has its glyph.

These features do not apply in a vertical line: `calt`, `clig`, `liga`, `rclt`, `curs`, `dist`, `kern` and the features of the direction. The `kern` table does not apply also.

Not each character stays upright. `stays_upright(c)` of a vertical shaper tells it for one character, by the property Vertical_Orientation of UAX #50. A letter of Latin turns by 90 degrees clockwise, and thus it goes in a text for a usual shaper. A bracket stays upright only when the font has a vertical form of it.

`tests/stdlib/shape_vertical_test.fern` compares the glyphs and the positions with those of HarfBuzz for the default shaper and the Hangul shaper. The other shapers do not have such a test.

## Contracts

The glyphs, the clusters and the positions are those of HarfBuzz. That is true for the GSUB lookups of the types 1 to 8 and the GPOS lookups of the types 1 to 9. The test `tests/stdlib/shape_test.fern` compares them for a set of Arabic and Devanagari words. `tests/stdlib/shape_indic_test.fern` compares them for the other Indic scripts, and `tests/stdlib/shape_script_test.fern` for Hebrew, Thai, Lao, Khmer, Myanmar, Sinhala, Balinese, Javanese, Tibetan, Mongolian, N'Ko and Korean.

An Arabic run and a Hebrew run go from right to left. So does a run of each script of the Universal Shaping Engine that HarfBuzz writes from right to left, such as N'Ko. A run of another script goes from left to right.

When no GPOS lookup applies, the marks have no positioning. That occurs for a font with no GPOS table, and for Hebrew, a font whose GPOS table has no `hebr` script. HarfBuzz then moves the marks by their combining classes and the extents of their glyphs, and `shape` does not. A character that the font does not have takes the glyph 0.

## Executable example

```fern test name=std-shape-example
import "std/shape";
import "std/truetype";

function main(): i32 {
  // A font with no GSUB table gives the glyph of each character.
  let Some(f) = truetype.parse([0 as u8, 1 as u8, 0 as u8, 0 as u8]) else {
    return 0;
  };
  return shape.shape(f, "\u{628}", "arab").glyphs.len() - 1;
}
```

## Module assembly

```fern
<<*>>=
<<module introduction>>

<<characters>>

<<marks>>

<<joining>>

<<arabic fallback>>

<<thai>>

<<stages>>

<<syllables>>

<<indic>>

<<khmer>>

<<myanmar>>

<<use>>

<<hangul>>

<<positions>>
```

### `module introduction`

```fern
<<module introduction>>=
// This module gives the glyphs of a font for a text.
import "std/shape/indic";
import "std/shape/presentation";
import "std/shape/universal";
import "std/truetype";
import "std/unicode";

// The bits of the masks of a run: one for the features that apply to each
// glyph, one for each joining form, and one for each Indic feature that
// applies to some glyphs of a syllable.
const GLOBAL: i32 = 1;

const ISOL: i32 = 2;

const FINA: i32 = 4;

const MEDI: i32 = 8;

const INIT: i32 = 16;

const RPHF: i32 = 32;

const PREF: i32 = 64;

const BLWF: i32 = 128;

const ABVF: i32 = 256;

const HALF: i32 = 512;

const PSTF: i32 = 1024;

const RTLM: i32 = 2048;

// The fields of the shaper value of a glyph: the category in the bits 0 to
// 5, the position in the bits 6 to 9, and the character from the bit 10.
const CAT_MASK: i32 = 63;

const POS_SHIFT: i32 = 6;

const CP_SHIFT: i32 = 10;

const CFAR: i32 = 4096;

const LJMO: i32 = 8192;

const VJMO: i32 = 16384;

const TJMO: i32 = 32768;

const CALT: i32 = 65536;
```

### `characters`

HarfBuzz gives each character its index as its cluster. Then a character that continues a grapheme takes the cluster of the character before it. Such a character is a mark, a ZWJ, an emoji modifier, a tag or a halfwidth katakana sound mark. A regional indicator after a regional indicator that starts a pair continues it too.

A default ignorable character gets the property `IGNORABLE` of `std/truetype`. A ZWNJ and a ZWJ get their own property too. The combining grapheme joiner, the Mongolian variation selectors and the tags are `HIDDEN`: a GSUB lookup does not skip them. After the normalization, a combining grapheme joiner that keeps no marks apart is not `HIDDEN`, as in HarfBuzz.

The Indic kind of HarfBuzz first puts a dotted circle between an independent vowel and a matra that look like another vowel together. U+0905 and U+093E are such a pair. It also puts one between a Ra and a virama, and U+0907. The pairs come from the list of invalid clusters of Microsoft, as `hb-ot-kind-vowel-constraints.cc` of HarfBuzz holds them. The dotted circle takes the cluster of the matra, and its Unicode properties too, as HarfBuzz copies them.

The normalization of HarfBuzz comes next. A character that has a glyph and no mark after it stays whole, unless it is a mark after the first character. Each other character splits by the steps of its canonical decomposition. Each step gives a first part and a second part, or one part only, as U+0341 gives U+0301. It applies only when the font has a glyph for the second part.

A character that is not in a sequence of marks stops at the first step whose first part has a glyph. A character in such a sequence goes on to the last step that it can. The Indic kind splits each character that it can, but not U+0931. When a mark follows the first character of the text, the marks go in order. Then each mark composes with the starter before it. The Indic kind does not compose a mark with a mark.

```fern
<<characters>>=
// The characters of a text, with the cluster and the mask of each one, and
// the code point whose glyph shows it. That code point is the character,
// or a code point of the private use area of a Thai font. `unicode` holds
// the character whose Unicode properties each one has, such as its general
// category and its combining class. A character that a shaper puts in the
// text takes those of the character that it copies, as in HarfBuzz.
struct Chars { cps: char[], clusters: i32[], masks: i32[], shown: i32[], unicode: char[] }

function no_chars(): Chars {
  let none: char[] = [];
  let zero: i32[] = [];
  return Chars { cps: none, clusters: zero, masks: zero, shown: zero, unicode: none };
}

// `out` with the character at `i` of `cs`.
function with_char(own out: Chars, cs: Chars, i: i32): Chars {
  return Chars { cps: out.cps.append(cs.cps[i]), clusters: out.clusters.append(cs.clusters[i]), masks: out.masks.append(cs.masks[i]), shown: out.shown.append(cs.shown[i]), unicode: out.unicode.append(cs.unicode[i]) };
}

function with_chars(own out: Chars, cs: Chars, start: i32, end: i32): Chars {
  for k in start..end {
    out = with_char(out, cs, k);
  }
  return out;
}

// `out` with the character `c`, which takes the cluster and the mask of the
// character at `i` of `cs`.
function with_new_char(own out: Chars, cs: Chars, i: i32, c: char): Chars {
  return Chars { cps: out.cps.append(c), clusters: out.clusters.append(cs.clusters[i]), masks: out.masks.append(cs.masks[i]), shown: out.shown.append(c as i32), unicode: out.unicode.append(c) };
}

// `out` with the character `c`, which takes the cluster, the mask and the
// Unicode properties of the character at `i` of `cs`.
function with_copied_char(own out: Chars, cs: Chars, i: i32, c: char): Chars {
  return Chars { cps: out.cps.append(c), clusters: out.clusters.append(cs.clusters[i]), masks: out.masks.append(cs.masks[i]), shown: out.shown.append(c as i32), unicode: out.unicode.append(cs.unicode[i]) };
}

// The characters besides the marks that continue a grapheme for HarfBuzz:
// the ZWJ, the halfwidth katakana sound marks, the emoji modifiers and the
// tags. Each range is its first and its last code point.
const GRAPHEME_EXTENDERS: i32[] = [0x200D, 0x200D, 0xFF9E, 0xFF9F, 0x1F3FB, 0x1F3FF, 0xE0020, 0xE007F];

// The default ignorable code points that HarfBuzz hides.
const DEFAULT_IGNORABLES: i32[] = [0xAD, 0xAD, 0x34F, 0x34F, 0x61C, 0x61C, 0x17B4, 0x17B5, 0x180B, 0x180F, 0x200B, 0x200F, 0x202A, 0x202E, 0x2060, 0x206F, 0xFE00, 0xFE0F, 0xFEFF, 0xFEFF, 0xFFF0, 0xFFF8, 0x1D173, 0x1D17A, 0xE0000, 0xE0FFF];

// The default ignorable code points that a GSUB lookup does not skip: the
// combining grapheme joiner, the Mongolian variation selectors and the tags.
const HIDDEN_CHARS: i32[] = [0x34F, 0x34F, 0x180B, 0x180D, 0x180F, 0x180F, 0xE0020, 0xE007F];

// The first mark of Unicode. No code point before it continues a grapheme.
const FIRST_MARK: i32 = 0x300;

// The first code point with a canonical decomposition.
const FIRST_SPLIT: i32 = 0xC0;

// The characters of `text` and their clusters.
function characters(text: string): Chars {
  let cps = text.chars();
  let clusters = __alloc_i32(cps.len());
  let masks = __alloc_i32(cps.len());
  let shown = __alloc_i32(cps.len());
  let pair = false;
  for i in 0..cps.len() {
    let c = cps[i];
    let n = c as i32;
    masks = masks.with(i, GLOBAL);
    shown = shown.with(i, n);
    if n < FIRST_MARK {
      pair = false;
      clusters = clusters.with(i, i);
      continue;
    }
    let ri = n >= 0x1F1E6 && n <= 0x1F1FF;
    let continues = i > 0 && (c.is_mark() || in_ranges(n, GRAPHEME_EXTENDERS) || ri && pair);
    pair = ri && !continues;
    clusters = clusters.with(i, if continues { clusters[i - 1] } else { i });
  }
  return Chars { cps: cps, clusters: clusters, masks: masks, shown: shown, unicode: cps };
}

// Whether `n` is in one of the ranges of `ranges`, which holds the first
// and the last code point of each range, in order.
function in_ranges(n: i32, ranges: i32[]): bool {
  let k = 0;
  while k + 1 < ranges.len() && n >= ranges[k] {
    if n <= ranges[k + 1] {
      return true;
    }
    k += 2;
  }
  return false;
}

// The properties of `c` for std/truetype.
function char_props(c: char): i32 {
  let n = c as i32;
  if !default_ignorable(n) {
    return 0;
  }
  if n == 0x200C {
    return truetype.IGNORABLE | truetype.ZWNJ;
  }
  if n == 0x200D {
    return truetype.IGNORABLE | truetype.ZWJ;
  }
  return truetype.IGNORABLE | (if in_ranges(n, HIDDEN_CHARS) { truetype.HIDDEN } else { 0 });
}

// Whether HarfBuzz hides `n`: a default ignorable code point, but not a
// Hangul filler or a shorthand format control.
pub function default_ignorable(n: i32): bool {
  return n >= 0xAD && in_ranges(n, DEFAULT_IGNORABLES);
}

function holds(xs: i32[], v: i32): bool {
  for x in xs {
    if x == v {
      return true;
    }
  }
  return false;
}

// The pairs of an independent vowel and a matra that look like another
// vowel in the script `script`, from the list of invalid clusters of
// Microsoft. Each group is a vowel, its matras, and 0.
function invalid_pairs(script: string): i32[] {
  let tags = ["deva", "beng", "guru", "gujr", "orya", "taml", "telu", "knda", "mlym", "sinh", "brah", "khoj", "sind", "tirh", "modi", "takr"];
  let pairs = [
    [0x905, 0x93A, 0x93B, 0x93E, 0x945, 0x946, 0x949, 0x94A, 0x94B, 0x94C, 0x94F, 0x956, 0x957, 0, 0x906, 0x93A, 0x945, 0x946, 0x947, 0x948, 0, 0x909, 0x941, 0, 0x90F, 0x945, 0x946, 0x947, 0],
    [0x985, 0x9BE, 0, 0x98B, 0x9C3, 0, 0x98C, 0x9E2, 0],
    [0xA05, 0xA3E, 0xA48, 0xA4C, 0, 0xA72, 0xA3F, 0xA40, 0xA47, 0, 0xA73, 0xA41, 0xA42, 0xA4B, 0],
    [0xA85, 0xABE, 0xAC5, 0xAC7, 0xAC8, 0xAC9, 0xACB, 0xACC, 0, 0xAC5, 0xABE, 0],
    [0xB05, 0xB3E, 0, 0xB0F, 0xB57, 0, 0xB13, 0xB57, 0],
    [0xB85, 0xBC2, 0],
    [0xC12, 0xC4C, 0xC55, 0, 0xC3F, 0xC55, 0, 0xC46, 0xC55, 0, 0xC4A, 0xC55, 0],
    [0xC89, 0xCBE, 0, 0xC8B, 0xCBE, 0, 0xC92, 0xCCC, 0],
    [0xD07, 0xD57, 0, 0xD09, 0xD57, 0, 0xD0E, 0xD46, 0, 0xD12, 0xD3E, 0xD57, 0],
    [0xD85, 0xDCF, 0xDD0, 0xDD1, 0, 0xD8B, 0xDDF, 0, 0xD8F, 0xDDF, 0, 0xD94, 0xDDF, 0, 0xD8D, 0xDD8, 0, 0xD91, 0xDCA, 0xDD9, 0xDDA, 0xDDC, 0xDDD, 0xDDE, 0],
    [0x11005, 0x11038, 0, 0x1100B, 0x1103E, 0, 0x1100F, 0x11042, 0],
    [0x11200, 0x1122C, 0x11231, 0x11233, 0, 0x11206, 0x1122C, 0, 0x1122C, 0x11230, 0x11231, 0, 0x11240, 0x1122E, 0],
    [0x112B0, 0x112E0, 0x112E5, 0x112E6, 0x112E7, 0x112E8, 0],
    [0x11481, 0x114B0, 0, 0x1148B, 0x114BA, 0, 0x1148D, 0x114BA, 0, 0x114AA, 0x114B5, 0x114B6, 0],
    [0x11600, 0x11639, 0x1163A, 0, 0x11601, 0x11639, 0x1163A, 0],
    [0x11680, 0x116AD, 0x116B4, 0x116B5, 0, 0x11686, 0x116B2, 0],
  ];
  for k in 0..tags.len() {
    if tags[k] == script {
      return pairs[k];
    }
  }
  let none: i32[] = [];
  return none;
}

// Whether the vowel `a` and the matra `b` are one of the pairs `pairs`.
function invalid_pair(pairs: i32[], a: i32, b: i32): bool {
  let k = 0;
  while k < pairs.len() {
    let vowel = pairs[k];
    k += 1;
    while k < pairs.len() && pairs[k] != 0 {
      if vowel == a && pairs[k] == b {
        return true;
      }
      k += 1;
    }
    k += 1;
  }
  return false;
}

// The index of the matra or the U+0907 after `i` that takes a dotted circle
// before it in the script `script`, or 0.
function circle_before(cps: char[], i: i32, script: string, pairs: i32[]): i32 {
  let n = cps.len();
  let c = cps[i] as i32;
  if script == "deva" && c == 0x930 && i + 2 < n && cps[i + 1] as i32 == 0x94D && cps[i + 2] as i32 == 0x907 {
    return i + 2;
  }
  return if i + 1 < n && invalid_pair(pairs, c, cps[i + 1] as i32) { i + 1 } else { 0 };
}

// `cs` with a dotted circle before each matra of a pair of `invalid_pairs`
// for the script `script`, and in Devanagari before a U+0907 after a Ra and
// a virama.
function vowel_constrained(cs: Chars, script: string): Chars {
  let pairs = invalid_pairs(script);
  let out = no_chars();
  let start = 0;
  let i = 0;
  while i < cs.cps.len() {
    let at = circle_before(cs.cps, i, script, pairs);
    if at == 0 {
      i += 1;
      continue;
    }
    out = with_chars(out, cs, start, at);
    out = with_char(with_copied_char(out, cs, at, 0x25CC as char), cs, at);
    start = at + 1;
    i = start;
  }
  if start == 0 {
    return cs;
  }
  return with_chars(out, cs, start, cs.cps.len());
}

// `cs` in the order of `mark_order` for the script `script`.
function ordered(cs: Chars, script: string): Chars {
  let order = mark_order(cs.unicode, script);
  let i = 0;
  while i < order.len() && order[i] == i {
    i += 1;
  }
  if i == order.len() {
    return cs;
  }
  let out = no_chars();
  for k in order {
    out = with_char(out, cs, k);
  }
  return out;
}

// How a shaper normalizes: the tag of its script, whether it is the Indic
// shaper, whether it composes the Hebrew presentation forms, whether it
// splits each character that it can, and whether it composes no mark with a
// mark. With `none`, as for Hangul, a character that has a glyph stays
// whole, and no mark composes.
struct Normalizer { script: string, indic: bool, forms: bool, splits_all: bool, marks_stay: bool, none: bool }

// The normalizer of the shapers of the syllabic scripts, other than the
// Indic shaper, for the script `script`.
function syllabic_normalizer(script: string, marks_stay: bool): Normalizer {
  return Normalizer { script: script, indic: false, forms: false, splits_all: true, marks_stay: marks_stay, none: false };
}

// The split vowels of Khmer, which split into U+17C1 and themselves.
const KHMER_SPLITS: i32[] = [0x17BE, 0x17BF, 0x17C0, 0x17C4, 0x17C5];

// One step of the decomposition of `c` for the shaper of `n`.
function step_of(c: char, n: Normalizer): char[] {
  if n.script == "khmr" && holds(KHMER_SPLITS, c as i32) {
    return [0x17C1 as char, c];
  }
  return unicode.decomposition_step(c);
}

// `cs` after the normalization of HarfBuzz with `n`. HarfBuzz sorts the
// marks and composes only in a text that holds a mark after its first
// character.
function normalized(f: truetype.Font, cs: Chars, n: Normalizer): Chars {
  let parts = decomposed(f, cs, n);
  for i in 1..cs.cps.len() {
    if cs.unicode[i].is_mark() {
      let sorted = ordered(parts, n.script);
      return if n.none { sorted } else { composed(f, sorted, n) };
    }
  }
  return parts;
}

// `cs` with each character in its canonical decomposition, as far as the
// font `f` has the glyphs of the parts. The parts keep the cluster.
function decomposed(f: truetype.Font, cs: Chars, n: Normalizer): Chars {
  let out = no_chars();
  let start = 0;
  for i in 0..cs.cps.len() {
    if let Some(parts) = parts_of(f, cs, i, n) {
      out = with_chars(out, cs, start, i);
      for part in parts {
        out = with_new_char(out, cs, i, part);
      }
      start = i + 1;
    }
  }
  if start == 0 {
    return cs;
  }
  return with_chars(out, cs, start, cs.cps.len());
}

// The characters that the character at `i` of `cs` becomes, or None if it stays whole. Outside the
// Indic shaper, a character that is not in a cluster of marks stays whole
// when the font has its glyph, and else decomposes by the fewest steps.
// The Indic shaper keeps each of KEPT_WHOLE.
function parts_of(f: truetype.Font, cs: Chars, i: i32, n: Normalizer): Option[char[]] {
  let c = cs.cps[i];
  if c as i32 < FIRST_SPLIT {
    return None;
  }
  if n.indic && holds(KEPT_WHOLE, c as i32) {
    return None;
  }
  let shortest = shortest_at(cs, i, n);
  if shortest && f.glyph(c as i32) != 0 {
    return None;
  }
  return steps_of(f, c, shortest, n);
}

// Whether the character at `i` of `cs` splits by the fewest steps: outside
// a sequence of marks, or always with `n.none`.
function shortest_at(cs: Chars, i: i32, n: Normalizer): bool {
  return n.none || !n.splits_all && (i == 0 || !cs.unicode[i].is_mark()) && (i + 1 >= cs.cps.len() || !cs.unicode[i + 1].is_mark());
}

// The decomposition of `c`, one step at a time, while the font `f` has the
// glyph of each second part, as HarfBuzz decomposes. With `shortest`, it
// stops at the first step whose first part has a glyph. It is None when
// `c` does not decompose so.
function steps_of(f: truetype.Font, c: char, shortest: bool, n: Normalizer): Option[char[]] {
  let step = step_of(c, n);
  if step[0] == c {
    return None;
  }
  let none: char[] = [];
  let tail = if step.len() == 2 { [step[1]] } else { none };
  for b in tail {
    if f.glyph(b as i32) == 0 {
      return None;
    }
  }
  let has_first = f.glyph(step[0] as i32) != 0;
  if shortest && has_first {
    return Some(step);
  }
  if let Some(parts) = steps_of(f, step[0], shortest, n) {
    return Some(parts.concat(tail));
  }
  return if has_first { Some(step) } else { None };
}

// `cs` with each mark composed with the starter before it, when no mark
// between them has the same sort class or a higher one, and the font `f`
// has a glyph for the result. In the Indic and the Khmer shapers, the
// starter must not be a mark. The characters from the starter to the mark take the first of
// their clusters.
function composed(f: truetype.Font, cs: Chars, n: Normalizer): Chars {
  let out = cs;
  let changed = false;
  let starter = 0;
  for i in 1..cs.cps.len() {
    let c = cs.unicode[i];
    let last = if changed { out.cps.len() - 1 } else { i - 1 };
    let both = composite(f, out, starter, last, cs.cps[i], c, n);
    if both != 0 {
      if !changed {
        out = with_chars(no_chars(), cs, 0, i);
        changed = true;
      }
      let cl = cs.clusters[i];
      for k in starter..out.cps.len() {
        cl = cl.min(out.clusters[k]);
      }
      let clusters = out.clusters;
      for k in starter..clusters.len() {
        clusters = clusters.with(k, cl);
      }
      out = Chars { ...out, cps: out.cps.with(starter, both as char), clusters: clusters, shown: out.shown.with(starter, both), unicode: out.unicode.with(starter, both as char) };
      continue;
    }
    if changed {
      out = with_char(out, cs, i);
    }
    if sort_class(c) == 0 {
      starter = last + 1;
    }
  }
  return out;
}

// The character that the character `c`, with the Unicode properties of
// `props`, composes to with the starter at `starter` of `out`, or 0. Only a
// mark composes.
function composite(f: truetype.Font, out: Chars, starter: i32, last: i32, c: char, props: char, n: Normalizer): i32 {
  let us = out.unicode;
  let free = props.is_mark() && !(n.marks_stay && us[starter].is_mark()) && (starter == last || sort_class(us[last]) < sort_class(props));
  let both = if free { composition_of(out.cps[starter], c, n) } else { 0 };
  return if both != 0 && f.glyph(both) != 0 { both } else { 0 };
}

// The composition of `a` and `b`. The Indic shaper also composes U+09AF
// and the nukta, which Unicode excludes. With `n.forms`, the Hebrew shaper
// composes the presentation forms that Unicode excludes.
function composition_of(a: char, b: char, n: Normalizer): i32 {
  if n.indic && a as i32 == 0x9AF && b as i32 == 0x9BC {
    return 0x9DF;
  }
  let both = unicode.composition(a, b);
  return if both == 0 && n.forms { hebrew_form(a as i32, b as i32) } else { both };
}

// The Hebrew presentation forms that HarfBuzz composes for a font with no
// mark feature, other than those of the dagesh: a letter, a point and the
// form for each one.
const HEBREW_FORMS: i32[] = [0x5D9, 0x5B4, 0xFB1D, 0x5F2, 0x5B7, 0xFB1F, 0x5D0, 0x5B7, 0xFB2E, 0x5D0, 0x5B8, 0xFB2F, 0x5D5, 0x5B9, 0xFB4B, 0xFB2A, 0x5BC, 0xFB2C, 0xFB2B, 0x5BC, 0xFB2D, 0x5D1, 0x5BF, 0xFB4C, 0x5DB, 0x5BF, 0xFB4D, 0x5E4, 0x5BF, 0xFB4E, 0x5E9, 0x5C1, 0xFB2A, 0xFB49, 0x5C1, 0xFB2C, 0x5E9, 0x5C2, 0xFB2B, 0xFB49, 0x5C2, 0xFB2D];

// The forms of the letters U+05D0 to U+05EA with a dagesh, or 0 for a
// letter that has no such form.
const DAGESH_FORMS: i32[] = [0xFB30, 0xFB31, 0xFB32, 0xFB33, 0xFB34, 0xFB35, 0xFB36, 0, 0xFB38, 0xFB39, 0xFB3A, 0xFB3B, 0xFB3C, 0, 0xFB3E, 0, 0xFB40, 0xFB41, 0, 0xFB43, 0xFB44, 0, 0xFB46, 0xFB47, 0xFB48, 0xFB49, 0xFB4A];

// The Hebrew presentation form of the letter `a` with the point `b`, or 0.
function hebrew_form(a: i32, b: i32): i32 {
  if b == 0x5BC && a >= 0x5D0 && a <= 0x5EA {
    return DAGESH_FORMS[a - 0x5D0];
  }
  let k = 0;
  while k < HEBREW_FORMS.len() {
    if HEBREW_FORMS[k] == a && HEBREW_FORMS[k + 1] == b {
      return HEBREW_FORMS[k + 2];
    }
    k += 3;
  }
  return 0;
}

// A run of the glyphs of `cs` in the font `f`, with the masks `masks` and
// the properties of the characters. The shaper value of each glyph holds
// its character from the bit CP_SHIFT. `marks` is that of the shaper.
function run_of_chars(f: truetype.Font, cs: Chars, masks: i32[], vars: i32[], marks: i32[]): truetype.Run {
  let glyphs = __alloc_i32(cs.cps.len());
  let props = __alloc_i32(cs.cps.len());
  let needs_vars = vars.len() == 0;
  let chars = __alloc_i32(if needs_vars { cs.cps.len() } else { 0 });
  for i in 0..cs.cps.len() {
    glyphs = glyphs.with(i, glyph_of(f, cs.shown[i]));
    let u = cs.unicode[i];
    let p = if keeps_marks_apart(cs, i) { char_props(u) } else { char_props(u) & ~truetype.HIDDEN };
    props = props.with(i, p | class_of_char(u, marks) << truetype.CLASS_SHIFT);
    if needs_vars {
      chars = chars.with(i, cs.cps[i] as i32 << CP_SHIFT);
    }
  }
  return truetype.Run { ...truetype.run_of(glyphs, cs.clusters, masks), props: props, vars: if needs_vars { chars } else { vars } };
}

// Whether the character at `i` of `cs` is not a CGJ that HarfBuzz makes
// skippable after the normalization: a CGJ between two characters whose
// marks would keep their order without it.
function keeps_marks_apart(cs: Chars, i: i32): bool {
  if cs.cps[i] as i32 != 0x34F || i == 0 || i + 1 >= cs.cps.len() {
    return true;
  }
  let next = sort_class(cs.unicode[i + 1]);
  return next != 0 && sort_class(cs.unicode[i - 1]) > next;
}

// The glyph class that HarfBuzz gives `c` in a font with no glyph classes:
// 3, a mark, for a character of the general category Mn that is not default
// ignorable, else 1, a base. It is 0 when `marks`, the ranges of Mn, is
// empty.
function class_of_char(c: char, marks: i32[]): i32 {
  if marks.len() == 0 {
    return 0;
  }
  return if in_sorted_ranges(c as i32, marks) && !default_ignorable(c as i32) { 3 } else { 1 };
}

// The ranges of the general category Mn, each its first and its last code
// point.
function nonspacing_marks(): i32[] {
  let Some(rs) = unicode.property_ranges("gc=Mn") else {
    return [];
  };
  return rs;
}

// Whether `n` is in one of the ranges of `ranges`, which are in order and
// hold the first and the last code point of each range.
function in_sorted_ranges(n: i32, ranges: i32[]): bool {
  let lo = 0;
  let hi = ranges.len() / 2;
  while lo < hi {
    let mid = (lo + hi) / 2;
    if n < ranges[2 * mid] {
      hi = mid;
    } else if n > ranges[2 * mid + 1] {
      lo = mid + 1;
    } else {
      return true;
    }
  }
  return false;
}

// The glyph of `n` in `f`. A space that the font does not have takes the
// glyph of the space, and U+2011 takes that of U+2010, as in HarfBuzz.
function glyph_of(f: truetype.Font, n: i32): i32 {
  let g = f.glyph(n);
  if g != 0 {
    return g;
  }
  if space_width(n) != NO_SPACE {
    return f.glyph(0x20);
  }
  return if n == 0x2011 { f.glyph(0x2010) } else { 0 };
}

// The width that HarfBuzz gives a space with no glyph of its own: the em
// divided by the number, or the width of the space (0), of a digit
// (FIGURE_SPACE), of a full stop (PUNCTUATION_SPACE), of half a space
// (NARROW_SPACE), or of 4/18 of the em (MATH_SPACE).
const NO_SPACE: i32 = -1;

const FIGURE_SPACE: i32 = -2;

const PUNCTUATION_SPACE: i32 = -3;

const NARROW_SPACE: i32 = -4;

const MATH_SPACE: i32 = -5;

const SPACES: i32[] = [0x20, 0xA0, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x202F, 0x205F, 0x3000];

const SPACE_WIDTHS: i32[] = [0, 0, 2, 1, 2, 1, 3, 4, 6, FIGURE_SPACE, PUNCTUATION_SPACE, 5, 16, NARROW_SPACE, MATH_SPACE, 1];

function space_width(n: i32): i32 {
  if n > 0x20 && n < 0x2000 && n != 0xA0 || n > 0x3000 {
    return NO_SPACE;
  }
  for k in 0..SPACES.len() {
    if SPACES[k] == n {
      return SPACE_WIDTHS[k];
    }
  }
  return NO_SPACE;
}

// `r` with the advance of each space that took the glyph of the space, as
// HarfBuzz gives it before the GPOS lookups.
function with_space_widths(f: truetype.Font, r: truetype.Run): truetype.Run {
  let p = r.pos;
  for i in 0..r.glyphs.len() {
    let n = r.vars[i] >> CP_SHIFT;
    let w = space_width(n);
    if w != NO_SPACE && w != 0 && f.glyph(n) == 0 && (r.props[i] & truetype.LIGATED) == 0 {
      p = truetype.Positions { ...p, advances: p.advances.with(i, fallback_advance(f, w, p.advances[i], p.down)) };
    }
  }
  return truetype.Run { ...r, pos: p };
}

// The advance of a space of the width `w` in `f`, from the advance
// `advance` of the space. With `down`, it is the advance down a vertical
// line.
function fallback_advance(f: truetype.Font, w: i32, advance: i32, down: bool): i32 {
  let em = f.units_per_em;
  if w > 0 {
    return (em + w / 2) / w;
  }
  if w == MATH_SPACE {
    return em * 4 / 18;
  }
  if w == NARROW_SPACE {
    return advance / 2;
  }
  let chars = if w == FIGURE_SPACE { [0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39] } else { [0x2E, 0x2C] };
  for c in chars {
    let g = f.glyph(c);
    if g != 0 {
      return if down { f.vertical_advance(g) } else { f.advance(g) };
    }
  }
  return advance;
}
```

### `marks`

HarfBuzz sorts a sequence of marks by a combining class that it changes for some scripts. For Arabic, the shadda takes the class 27 and the marks of the classes 27 to 32 move up by one. The Hebrew points take the order of their use. The Telugu length marks and the Thai vowels below go before the virama and the other marks. The sort is stable, and it does not change a sequence of more than 32 marks. After the sort, the Arabic and the Hebrew sequences change as the step 4 of the model tells.

```fern
<<marks>>=
// The most marks in a sequence that the sort changes.
const MAX_MARKS: i32 = 32;

// The classes that HarfBuzz gives the combining classes 10 to 36: the
// Hebrew points, the Arabic marks and the superscript alaph.
const MODIFIED_CLASSES: i32[] = [22, 15, 16, 17, 23, 18, 19, 20, 21, 14, 24, 12, 25, 13, 10, 11, 26, 28, 29, 30, 31, 32, 33, 27, 34, 35, 36];

// The combining class of `c`, as HarfBuzz changes it to sort the marks.
function sort_class(c: char): i32 {
  let n = c as i32;
  if n == 0x1A60 || n == 0xFC6 {
    return 254;
  }
  if n == 0xF39 {
    return 127;
  }
  let k = unicode.combining_class(c);
  if k >= 10 && k <= 36 {
    return MODIFIED_CLASSES[k - 10];
  }
  return match k {
    84 => 4,
    91 => 5,
    103 => 3,
    130 => 132,
    132 => 131,
    _ => k,
  };
}

// The modifier combining marks of Unicode Technical Report 53.
function is_mcm(c: char): bool {
  for m in [0x654, 0x655, 0x658, 0x6DC, 0x6E3, 0x6E7, 0x6E8, 0x8CA, 0x8CB, 0x8CD, 0x8CE, 0x8CF, 0x8D3, 0x8F3] {
    if c as i32 == m {
      return true;
    }
  }
  return false;
}

// The indices of `cps` in the order of their marks, for the script
// `script`. In Arabic, the modifier combining marks of each class from 220
// to 230 go first. A sequence of too many marks keeps its order.
function mark_order(cps: char[], script: string): i32[] {
  let order: i32[] = [];
  let i = 0;
  while i < cps.len() {
    let j = i;
    while j < cps.len() && unicode.combining_class(cps[j]) != 0 {
      j += 1;
    }
    if j == i {
      order = order.append(i);
      i += 1;
      continue;
    }
    let run = sorted_marks(cps, i, j);
    if j - i <= MAX_MARKS && script == "arab" {
      run = mcm_first(cps, run);
    }
    if j - i <= MAX_MARKS && script == "hebr" {
      run = hebrew_swapped(cps, run);
    }
    for k in run {
      order = order.append(k);
    }
    i = j;
  }
  return order;
}

// The indices from `i` to `j` in the order of their sort classes.
function sorted_marks(cps: char[], i: i32, j: i32): i32[] {
  let out: i32[] = [];
  for k in i..j {
    out = out.append(k);
  }
  if j - i > MAX_MARKS {
    return out;
  }
  for a in 1..out.len() {
    let b = a;
    while b > 0 && sort_class(cps[out[b - 1]]) > sort_class(cps[out[b]]) {
      let t = out[b];
      out = out.with(b, out[b - 1]).with(b - 1, t);
      b -= 1;
    }
  }
  return out;
}

// The marks `run`, with the modifier combining marks of the class 220 at
// the start, then those of the class 230 after the marks of 220.
function mcm_first(cps: char[], run: i32[]): i32[] {
  let out = run;
  let start = 0;
  let i = 0;
  for cc in [220, 230] {
    while i < out.len() && sort_class(cps[out[i]]) < cc {
      i += 1;
    }
    if i == out.len() {
      break;
    }
    if sort_class(cps[out[i]]) > cc {
      continue;
    }
    let j = i;
    while j < out.len() && sort_class(cps[out[j]]) == cc && is_mcm(cps[out[j]]) {
      j += 1;
    }
    if j == i {
      continue;
    }
    out = moved_to(out, start, i, j);
    start += j - i;
    i = j;
  }
  return out;
}

// The marks `run` with the first sheva or hiriq that comes after a patah or
// a qamats and before a meteg or a mark below moved after that mark.
function hebrew_swapped(cps: char[], run: i32[]): i32[] {
  for k in 2..run.len() {
    let a = sort_class(cps[run[k - 2]]);
    let b = sort_class(cps[run[k - 1]]);
    let c = sort_class(cps[run[k]]);
    if (a == 20 || a == 21) && (b == 22 || b == 23) && (c == 25 || c == 220) {
      return run.with(k - 1, run[k]).with(k, run[k - 1]);
    }
  }
  return run;
}

// `xs` with the items from `i` to `j` moved to the index `start`.
function moved_to(xs: i32[], start: i32, i: i32, j: i32): i32[] {
  let out: i32[] = [];
  for k in 0..start {
    out = out.append(xs[k]);
  }
  for k in i..j {
    out = out.append(xs[k]);
  }
  for k in start..i {
    out = out.append(xs[k]);
  }
  for k in j..xs.len() {
    out = out.append(xs[k]);
  }
  return out;
}
```

### `joining`

The joining type of each character comes from `std/unicode`. A letter joins the letter before it when that letter joins on its left side, as a dual-joining, left-joining or join-causing letter does. It joins the letter after it when that letter joins on its right side, as a dual-joining, right-joining or join-causing letter does. A transparent character, such as a mark, is not a neighbour. A character that does not join takes no form.

```fern
<<joining>>=
// The joining types of std/unicode.
const JT_U: i32 = 0;

const JT_C: i32 = 1;

const JT_D: i32 = 2;

const JT_R: i32 = 3;

const JT_L: i32 = 4;

const JT_T: i32 = 5;

// The form of each character of `cps`: ISOL, FINA, MEDI or INIT, or 0.
function forms(cps: char[]): i32[] {
  let out: i32[] = [];
  let prev = -1;
  let prev_type = JT_U;
  for i in 0..cps.len() {
    let t = unicode.joining_type(cps[i]);
    out = out.append(0);
    if t == JT_T {
      continue;
    }
    if t == JT_U {
      prev = -1;
      continue;
    }
    let joins_left = prev_type == JT_D || prev_type == JT_L || prev_type == JT_C;
    if prev >= 0 && joins_left && t != JT_L {
      out = out.with(i, FINA).with(prev, if out[prev] == FINA { MEDI } else { INIT });
    } else {
      out = out.with(i, ISOL);
    }
    prev = i;
    prev_type = t;
  }
  return out;
}
```

### `arabic fallback`

An Arabic font can have the presentation forms of the letters in its character map, and no lookups of `isol`, `fina`, `medi` and `init`. HarfBuzz then makes lookups of its own from the presentation forms, and `shape` makes the same lookups. They apply after the stage of `rlig`, in this order:

1. A single substitution for each of `init`, `medi`, `fina` and `isol`, which changes each letter to its form. It applies to the letters that have the mask of the form.
2. The ligatures of three letters, such as lam, meem and hah, and then those of two letters, such as lam and alef. They skip the marks.
3. The ligatures of the shadda with a mark.

A lookup holds only the glyphs that the font has. The forms and the ligatures come from `std/shape/presentation`, which `scripts/gen-arabic-table.py` writes as HarfBuzz writes its table. HarfBuzz also has lookups for the old fonts with the glyphs of the code page Windows-1256. `shape` does not have them.

```fern
<<arabic fallback>>=
// The masks of the single substitutions of the Arabic fallback, in the
// order of the columns of `presentation.form`.
const FALLBACK_MASKS: i32[] = [INIT, MEDI, FINA, ISOL];

// `shaper` with the lookups that the Arabic fallback of HarfBuzz makes for its
// font, when the GSUB and the GPOS tables have no feature of the joining
// forms for Arabic.
function with_arabic_fallback(shaper: Shaper, prepare: bool): Shaper {
  let f = shaper.font;
  for tag in ["isol", "fina", "medi", "init"] {
    if f.has_feature("arab", tag) {
      return shaper;
    }
  }
  let lookups: u8[][] = [];
  let masks: i32[] = [];
  for k in 0..4 {
    if let Some(l) = forms_lookup(f, k) {
      lookups = lookups.append(l);
      masks = masks.append(FALLBACK_MASKS[k]);
    }
  }
  for kind in 0..3 {
    if let Some(l) = ligatures_lookup(f, kind) {
      lookups = lookups.append(l);
      masks = masks.append(GLOBAL);
    }
  }
  let g = truetype.Font { ...f, data: f.data.concat(gsub_of(lookups)), gsub: f.data.len() };
  let ls: i32[] = [];
  let opts: i32[] = [];
  for i in 0..lookups.len() {
    ls = ls.append(i);
    opts = opts.append(0);
  }
  return Shaper { ...shaper, forms: g, fallback: Stage { lookups: ls, masks: masks, opts: opts, prepared: if prepare { g.prepare_lookups(ls, false) } else { [] } } };
}

// The single substitution that changes each letter to its form `k`, as
// `presentation.form` numbers the forms, or None when the font has none of
// them. It skips the marks.
function forms_lookup(f: truetype.Font, k: i32): Option[u8[]] {
  let (first, last) = presentation.letters();
  let pairs: i32[] = [];
  for u in first..last + 1 {
    let s = presentation.form(u, k);
    let (a, b) = (f.glyph(u), if s == 0 { 0 } else { f.glyph(s) });
    if a != 0 && b != 0 && a != b {
      pairs = inserted_pair(pairs, a, b);
    }
  }
  if pairs.len() == 0 {
    return None;
  }
  let n = pairs.len() / 2;
  let out = lookup_head(1, 8).concat(be16([2, 6 + 2 * n, n]));
  for k2 in 0..n {
    out = out.concat(be16([pairs[2 * k2 + 1]]));
  }
  return Some(out.concat(coverage_of(pairs, 2)));
}

// `pairs`, pairs of a glyph and its substitute in the order of the glyphs,
// with the pair `a` and `b` after the pairs of `a` and those before it. A
// pair of a glyph that is there already does not go in.
function inserted_pair(pairs: i32[], a: i32, b: i32): i32[] {
  let at = 0;
  while at < pairs.len() && pairs[at] <= a {
    if pairs[at] == a {
      return pairs;
    }
    at += 2;
  }
  return pairs.take(at).concat([a, b]).concat(pairs.drop(at));
}

// The ligature substitution of the ligatures of `presentation.ligatures`
// for `kind`, with the glyphs of the font `f`, or None when the font has
// none of them. The ligatures of letters skip the marks.
function ligatures_lookup(f: truetype.Font, kind: i32): Option[u8[]] {
  let table = presentation.ligatures(kind);
  let size = if kind == 0 { 4 } else { 3 };
  // The glyph of each first letter, then the offset of its first entry.
  let firsts: i32[] = [];
  let k = 0;
  while k < table.len() {
    let g = f.glyph(table[k]);
    if g != 0 && (k == 0 || table[k - size] != table[k]) {
      firsts = inserted_after(firsts, g, k);
    }
    k += size;
  }
  let sets: u8[][] = [];
  let glyphs: i32[] = [];
  for j in 0..firsts.len() / 2 {
    let set = ligature_set(f, table, firsts[2 * j + 1], size);
    if set.len() > 0 {
      sets = sets.append(set);
      glyphs = glyphs.concat([firsts[2 * j], 0]);
    }
  }
  if sets.len() == 0 {
    return None;
  }
  return Some(lookup_head(4, if kind == 2 { 0 } else { 8 }).concat(offset_table(be16([1, 0, sets.len()]), sets, coverage_of(glyphs, 2))));
}

// `firsts`, pairs of a glyph and an offset in the order of the glyphs, with
// the pair `g` and `at` after the pairs of `g`.
function inserted_after(firsts: i32[], g: i32, at: i32): i32[] {
  let k = 0;
  while k < firsts.len() && firsts[k] <= g {
    k += 2;
  }
  return firsts.take(k).concat([g, at]).concat(firsts.drop(k));
}

// The ligature set of the entries of `table` from `start` with the same
// first letter, each of `size` values, with the ligatures that the font has.
function ligature_set(f: truetype.Font, table: i32[], start: i32, size: i32): u8[] {
  let ligatures: u8[][] = [];
  let k = start;
  while k < table.len() && table[k] == table[start] {
    let parts = table.drop(k + 1).take(size - 2);
    let glyphs = [f.glyph(table[k + size - 1])].concat(parts.map((u: i32): i32 => f.glyph(u)));
    if !holds(glyphs, 0) {
      ligatures = ligatures.append(be16([glyphs[0], size - 1]).concat(be16(glyphs.drop(1))));
    }
    k += size;
  }
  return if ligatures.len() == 0 { [] } else { offset_table(be16([ligatures.len()]), ligatures, []) };
}

// The table `head` of 16-bit values, then an offset to each of `items` from
// the start of the table, then `items`, then `tail`. With `tail`, the
// second value of `head` becomes the offset of `tail`.
function offset_table(head: u8[], items: u8[][], tail: u8[]): u8[] {
  let at = head.len() + 2 * items.len();
  let offsets: i32[] = [];
  let body: u8[] = [];
  for item in items {
    offsets = offsets.append(at + body.len());
    body = body.concat(item);
  }
  let start = if tail.len() > 0 { head.take(2).concat(be16([at + body.len()])).concat(head.drop(4)) } else { head };
  return start.concat(be16(offsets)).concat(body).concat(tail);
}

// The header of a GSUB lookup of the type `kind` with the flags `flag` and
// one subtable, which follows it.
function lookup_head(kind: i32, flag: i32): u8[] {
  return be16([kind, flag, 1, 8]);
}

// A coverage table of format 1 of the glyphs at the even indices of
// `pairs` that are `step` values apart, in order.
function coverage_of(pairs: i32[], step: i32): u8[] {
  let glyphs: i32[] = [];
  let k = 0;
  while k < pairs.len() {
    glyphs = glyphs.append(pairs[k]);
    k += step;
  }
  return be16([1, glyphs.len()]).concat(be16(glyphs));
}

// A GSUB table that holds the lookups `lookups`, with no scripts and no
// features.
function gsub_of(lookups: u8[][]): u8[] {
  return be16([1, 0, 10, 12, 14, 0, 0]).concat(offset_table(be16([lookups.len()]), lookups, []));
}

// The values `xs` as 16-bit values, high byte first.
function be16(xs: i32[]): u8[] {
  let out: u8[] = [];
  for x in xs {
    out = out.append((x >> 8 & 255) as u8).append((x & 255) as u8);
  }
  return out;
}
```

### `thai`

Thai and Lao take the Thai kind of HarfBuzz. Before the normalization, each sara am, U+0E33 or U+0EB3, becomes a nikhahit and a sara aa. The nikhahit then moves back over the above-base marks before it. The clusters from the character before those marks to the sara aa join.

Old Thai fonts have glyphs in the private use area. When a Thai font has no Thai script in its GSUB table, HarfBuzz uses such glyphs. It shows some marks and some consonants with them, by two machines of states.

The machine of the marks above moves a tone mark down or to the left. The consonant and the marks before it tell which. The machine of the marks below moves a vowel below down, or takes the descender off a consonant. Such a glyph keeps the Unicode properties of its character.

```fern
<<thai>>=
// The above-base marks of Thai, over which a nikhahit moves back. Those of
// Lao are 0x80 after them.
const THAI_ABOVE: i32[] = [0xE31, 0xE31, 0xE34, 0xE37, 0xE3B, 0xE3B, 0xE47, 0xE4E];

// `cs` with each sara am split into a nikhahit and a sara aa, as HarfBuzz
// splits it.
function sara_am_split(cs0: Chars): Chars {
  let cs = cs0;
  let i = 0;
  while i < cs.cps.len() {
    let u = cs.cps[i] as i32;
    if u == 0xE33 || u == 0xEB3 {
      cs = am_split_at(cs, i, u);
      i += 1;
    }
    i += 1;
  }
  return cs;
}

// `cs` with the sara am `u` at `i` split, the nikhahit moved back over the
// above-base marks before it, and their clusters joined with the one before.
function am_split_at(cs0: Chars, i: i32, u: i32): Chars {
  let nikhahit = (u - 0xE33 + 0xE4D) as char;
  let cs = with_new_char(no_chars(), cs0, i, nikhahit);
  let all = no_chars();
  for k in 0..cs0.cps.len() {
    all = if k == i { with_char(all, cs, 0) } else { all };
    all = with_char(all, cs0, k);
  }
  all = Chars { ...all, cps: all.cps.with(i + 1, (u - 1) as char), shown: all.shown.with(i + 1, u - 1) };
  let end = i + 2;
  let start = i;
  while start > 0 && thai_above(all.cps[start - 1] as i32) {
    start -= 1;
  }
  if start + 2 < end {
    all = char_moved(Chars { ...all, clusters: truetype.merged_clusters(all.clusters, start, end) }, i, start);
  }
  return if start > 0 { Chars { ...all, clusters: truetype.merged_clusters(all.clusters, start - 1, end) } } else { all };
}

// Whether `n` is an above-base mark of Thai or Lao.
function thai_above(n: i32): bool {
  return in_ranges(n - (n & 0x80), THAI_ABOVE);
}

// `cs` with the character at `from` moved back to `to`.
function char_moved(cs: Chars, from: i32, to: i32): Chars {
  let out = no_chars();
  for k in 0..cs.cps.len() {
    if k == to {
      out = with_char(out, cs, from);
    }
    if k != from {
      out = with_char(out, cs, k);
    }
  }
  return out;
}

// The actions of the Thai machines: none, a shift down, a shift left, a
// shift down and left, and the removal of a descender.
const SD: i32 = 1;

const SL: i32 = 2;

const SDL: i32 = 3;

const RD: i32 = 4;

// The edges of the machine of the marks above, for each state and each
// kind of mark: an above vowel, a below vowel and a tone mark. Each edge is
// its action, times 4, and its next state.
const ABOVE_EDGES: i32[] = [3, 0, SD * 4 + 3, SL * 4 + 2, 1, SDL * 4 + 2, 3, 2, SL * 4 + 3, 3, 3, 3];

// The edges of the machine of the marks below, as ABOVE_EDGES has them.
const BELOW_EDGES: i32[] = [0, 2, 0, 1, RD * 4 + 2, 1, 2, SD * 4 + 2, 2];

// The first state of each machine for each kind of consonant: normal,
// ascender, removable descender, strict descender, and not a consonant.
const ABOVE_STARTS: i32[] = [0, 1, 0, 0, 3];

const BELOW_STARTS: i32[] = [0, 0, 1, 2, 2];

// For each action, the characters and their glyphs of the private use area:
// a character, the code point of Windows and that of the Macintosh.
const SD_GLYPHS: i32[] = [0xE48, 0xF70A, 0xF88B, 0xE49, 0xF70B, 0xF88E, 0xE4A, 0xF70C, 0xF891, 0xE4B, 0xF70D, 0xF894, 0xE4C, 0xF70E, 0xF897, 0xE38, 0xF718, 0xF89B, 0xE39, 0xF719, 0xF89C, 0xE3A, 0xF71A, 0xF89D];

const SDL_GLYPHS: i32[] = [0xE48, 0xF705, 0xF88C, 0xE49, 0xF706, 0xF88F, 0xE4A, 0xF707, 0xF892, 0xE4B, 0xF708, 0xF895, 0xE4C, 0xF709, 0xF898];

const SL_GLYPHS: i32[] = [0xE48, 0xF713, 0xF88A, 0xE49, 0xF714, 0xF88D, 0xE4A, 0xF715, 0xF890, 0xE4B, 0xF716, 0xF893, 0xE4C, 0xF717, 0xF896, 0xE31, 0xF710, 0xF884, 0xE34, 0xF701, 0xF885, 0xE35, 0xF702, 0xF886, 0xE36, 0xF703, 0xF887, 0xE37, 0xF704, 0xF888, 0xE47, 0xF712, 0xF889, 0xE4D, 0xF711, 0xF899];

const RD_GLYPHS: i32[] = [0xE0D, 0xF70F, 0xF89A, 0xE10, 0xF700, 0xF89E];

// The kind of the Thai consonant `u`: 0 normal, 1 with an ascender, 2 with
// a descender that can go, 3 with a descender that stays, or 4 for another
// character.
function consonant_kind(u: i32): i32 {
  if u == 0xE1B || u == 0xE1D || u == 0xE1F {
    return 1;
  }
  if u == 0xE0D || u == 0xE10 {
    return 2;
  }
  if u == 0xE0E || u == 0xE0F {
    return 3;
  }
  return if u >= 0xE01 && u <= 0xE2E { 0 } else { 4 };
}

// The above vowels of the machines of the Thai marks, as ranges.
const THAI_ABOVE_VOWELS: i32[] = [0xE31, 0xE31, 0xE34, 0xE37, 0xE47, 0xE47, 0xE4D, 0xE4E];

// The kind of the Thai mark `u`: 0 above vowel, 1 below vowel, 2 tone mark,
// or -1 for another character.
function thai_mark_kind(u: i32): i32 {
  if in_ranges(u, THAI_ABOVE_VOWELS) {
    return 0;
  }
  if u >= 0xE38 && u <= 0xE3A {
    return 1;
  }
  return if u >= 0xE48 && u <= 0xE4C { 2 } else { -1 };
}

// `cs` with the glyphs of the private use area that the machines give, when
// the font `f` has them.
function thai_pua(f: truetype.Font, cs: Chars): Chars {
  let shown = cs.shown;
  let above = ABOVE_STARTS[4];
  let below = BELOW_STARTS[4];
  let base = 0;
  for i in 0..cs.cps.len() {
    let u = cs.cps[i] as i32;
    let kind = thai_mark_kind(u);
    if kind < 0 {
      let ck = consonant_kind(u);
      above = ABOVE_STARTS[ck];
      below = BELOW_STARTS[ck];
      base = i;
      continue;
    }
    let up = ABOVE_EDGES[above * 3 + kind];
    let down = BELOW_EDGES[below * 3 + kind];
    above = up % 4;
    below = down % 4;
    let action = if up / 4 != 0 { up / 4 } else { down / 4 };
    let at = if action == RD { base } else { i };
    shown = shown.with(at, pua_glyph(f, shown[at], action));
  }
  return Chars { ...cs, shown: shown };
}

// The code point of the private use area that shows `u` for the action
// `action`, when the font `f` has its glyph, or else `u`.
function pua_glyph(f: truetype.Font, u: i32, action: i32): i32 {
  let table = [SD_GLYPHS, SL_GLYPHS, SDL_GLYPHS, RD_GLYPHS];
  if action == 0 {
    return u;
  }
  let t = table[action - 1];
  let k = 0;
  while k < t.len() {
    if t[k] == u {
      return if f.glyph(t[k + 1]) != 0 { t[k + 1] } else if f.glyph(t[k + 2]) != 0 { t[k + 2] } else { u };
    }
    k += 3;
  }
  return u;
}
```

### `stages`

Each feature of a stage has a mask and the flags of its lookups. A lookup of two features of a stage applies with the masks of both and the flags of both.

```fern
<<stages>>=
// A feature of a stage: its tag, the mask of the glyphs that it applies to,
// and the flags of its lookups for `truetype.substitute`.
struct Feature { tag: string, mask: i32, opts: i32 }

function feature(tag: string, mask: i32, opts: i32): Feature {
  return Feature { tag: tag, mask: mask, opts: opts };
}

// The GPOS features, which apply in one stage. The lookups of `mark` and
// `mkmk` do not skip a ZWJ.
function position_features(): Feature[] {
  let manual = truetype.MANUAL_ZWNJ | truetype.MANUAL_ZWJ;
  return [feature("abvm", GLOBAL, 0), feature("blwm", GLOBAL, 0), feature("curs", GLOBAL, 0), feature("dist", GLOBAL, 0), feature("kern", GLOBAL, 0), feature("mark", GLOBAL, manual), feature("mkmk", GLOBAL, manual)];
}

// The features of the direction of a run, which apply in the stage after
// `rvrn`. The feature `rtlm` applies to the characters that do not mirror.
function direction_features(rtl: bool): Feature[] {
  if rtl {
    return [feature("rtla", GLOBAL, 0), feature("rtlm", RTLM, 0)];
  }
  return [feature("ltra", GLOBAL, 0), feature("ltrm", GLOBAL, 0)];
}

// The features that apply only in a horizontal line.
const HORIZONTAL_FEATURES: string[] = ["ltra", "ltrm", "rtla", "rtlm", "calt", "clig", "liga", "rclt", "curs", "dist", "kern"];

// The features of `stages` that apply in a vertical line, and the feature
// `vert` in the last stage.
function downward(stages: Feature[][]): Feature[][] {
  let out = stages.map((fs: Feature[]): Feature[] => fs.filter((ft: Feature): bool => !HORIZONTAL_FEATURES.contains(ft.tag)));
  let last = out.len() - 1;
  return out.with(last, out[last].append(feature("vert", GLOBAL, 0)));
}

// The characters with a vertical form in Unicode: pairs of a character and
// its form.
const VERTICAL_FORMS: i32[] = [0x2013, 0xFE32, 0x2014, 0xFE31, 0x2025, 0xFE30, 0x2026, 0xFE19, 0x3001, 0xFE11, 0x3002, 0xFE12, 0x3008, 0xFE3F, 0x3009, 0xFE40, 0x300A, 0xFE3D, 0x300B, 0xFE3E, 0x300C, 0xFE41, 0x300D, 0xFE42, 0x300E, 0xFE43, 0x300F, 0xFE44, 0x3010, 0xFE3B, 0x3011, 0xFE3C, 0x3014, 0xFE39, 0x3015, 0xFE3A, 0x3016, 0xFE17, 0x3017, 0xFE18, 0xFE4F, 0xFE34, 0xFF01, 0xFE15, 0xFF08, 0xFE35, 0xFF09, 0xFE36, 0xFF0C, 0xFE10, 0xFF1A, 0xFE13, 0xFF1B, 0xFE14, 0xFF1F, 0xFE16, 0xFF3B, 0xFE47, 0xFF3D, 0xFE48, 0xFF3F, 0xFE33, 0xFF5B, 0xFE37, 0xFF5D, 0xFE38];

// The lookups of the feature `vert` for the script `script` in the font `f`.
// As in HarfBuzz, a script with no such feature takes the one of another
// script.
function vert_lookups(f: truetype.Font, script: string): i32[] {
  let own = f.feature_lookups(script, "vert");
  return if own.len() > 0 { own } else { f.feature_lookups_anywhere("vert") };
}

// `cs` with the vertical form of each character that has one in the font
// `f`. That is the way for a font with no feature `vert`.
function with_vertical_forms(f: truetype.Font, cs: Chars): Chars {
  let out = cs;
  for i in 0..cs.cps.len() {
    let form = pair_value(VERTICAL_FORMS, cs.cps[i] as i32, 0);
    if form != 0 && f.glyph(form) != 0 {
      out = Chars { ...out, cps: out.cps.with(i, form as char), shown: out.shown.with(i, form) };
    }
  }
  return out;
}

// The stage of `rlig` in Arabic, which the Arabic fallback follows.
const RLIG_STAGE: i32 = 7;

// The last features of the shapers of the syllabic scripts.
const LAST_FEATURES: string[] = ["rlig", "calt", "clig", "liga", "rclt"];

// The features of the first two stages of each shaper.
function first_features(rtl: bool): Feature[][] {
  return [[feature("rvrn", GLOBAL, 0)], direction_features(rtl)];
}

// The features of `tags`, for each glyph and with the flags `opts`.
function features_of(tags: string[], opts: i32): Feature[] {
  return tags.map((tag: string): Feature => feature(tag, GLOBAL, opts));
}

// The features of each stage for the script `script` in the font `f`. In
// Arabic, a ZWJ stops a ligature, and `calt` has a stage of its own only
// when the font has no `rclt`.
function default_features(f: truetype.Font, script: string, rtl: bool): Feature[][] {
  let zwj = truetype.MANUAL_ZWJ;
  if script == "arab" {
    let start = [[feature("rvrn", GLOBAL, 0)], direction_features(true), [feature("ccmp", GLOBAL, zwj), feature("locl", GLOBAL, zwj)], [feature("isol", ISOL, zwj)], [feature("fina", FINA, zwj)], [feature("medi", MEDI, zwj)], [feature("init", INIT, zwj)], [feature("rlig", GLOBAL, zwj)]];
    let last = [feature("liga", GLOBAL, zwj), feature("clig", GLOBAL, zwj), feature("mset", GLOBAL, zwj)];
    if f.has_feature(script, "rclt") {
      return start.append([feature("calt", GLOBAL, zwj), feature("rclt", GLOBAL, 0)].concat(last));
    }
    return start.append([feature("calt", GLOBAL, zwj)]).append(last);
  }
  let all = ["ccmp", "locl", "rlig", "calt", "clig", "liga", "rclt"].map((tag: string): Feature => feature(tag, GLOBAL, 0));
  return [[feature("rvrn", GLOBAL, 0)], direction_features(rtl).concat(all)];
}

// The shapers of HarfBuzz. The Indic shaper has the rules of its script.
enum Kind { Default, Khmer, Hangul, Myanmar, Universal, Indic(IndicRules) }

// What `shape` does for one script in the font `font`, as `shaper` makes
// it. `gsub` is the script of the GSUB lookups. `stages` are the stages of
// GSUB in the order of the shaper, and `positioning` is the stage of GPOS.
// `fallback` is the stage of the Arabic fallback in the font `forms`, or
// has no lookups. `marks` has the ranges of the general category Mn for a
// font with no glyph classes. With `verticals`, the characters take their
// vertical forms of Unicode.
pub struct Shaper {
  font: truetype.Font,
  script: string,
  kind: Kind,
  gsub: string,
  stages: Stage[],
  positioning: Stage,
  placing: Placing,
  forms: truetype.Font,
  fallback: Stage,
  marks: i32[],
  apart: bool,
  verticals: bool,
}

// Whether the words of a text have the same glyphs in each text. With true,
// the glyphs of a word depend only on the word, on the space before it and
// on the space after it. The glyph of a space depends only on the two words
// at its sides. The space is U+0020, and no combining mark is after it.
pub function (shaper: Shaper) has_words_apart(): bool {
  return shaper.apart;
}

// Whether `shaper` has its words apart, as `has_words_apart` tells it. The
// kern table divides the distance of a pair between the two glyphs, so a
// word does not have the full distance.
function words_apart(shaper: Shaper): bool {
  let plain = match shaper.kind {
    Default => shaper.script != "arab" && !shaper.placing.rtl && !shaper.placing.kern,
    _ => false,
  };
  let space = shaper.font.glyph(0x20);
  let f = shaper.font;
  return plain && !f.joins(shaper.positioning.lookups, true, space) && shaper.stages.all((s: Stage): bool => !f.joins(s.lookups, false, space));
}

// The glyphs of `text` in the font `f`, for the script `script`, an
// OpenType tag such as "arab", "deva" or "latn". For more than one text,
// make a shaper with `shaper`.
pub function shape(f: truetype.Font, text: string, script: string): truetype.Run {
  return shaper_of(f, script, false, false).shape(text);
}

// The shaper of the script `script` in the font `f`. It keeps the lookups of
// the script, so that `shaper.shape(text)` does not read them again for each
// text.
pub function shaper(f: truetype.Font, script: string): Shaper {
  return shaper_of(f, script, true, false);
}

// The shaper of the script `script` in the font `f` for a vertical line. Its
// glyphs are upright, and each advance moves the pen down. The pen is on the
// center line of the text.
pub function vertical_shaper(f: truetype.Font, script: string): Shaper {
  return shaper_of(f, script, true, true);
}

// Whether the character `c` stays upright in a vertical line, and thus goes
// in a text for the vertical shaper `shaper`. Each other character turns by
// 90 degrees clockwise, and goes in a text for a usual shaper.
pub function (shaper: Shaper) stays_upright(c: char): bool {
  let turn = unicode.vertical_orientation(c);
  if turn != unicode.VO_FORM_OR_ROTATED {
    return turn != unicode.VO_ROTATED;
  }
  let glyphs = shaper.shape(c.to_string()).glyphs;
  return glyphs.len() != 1 || glyphs[0] != shaper.font.glyph(c as i32);
}

// The shaper of `script` in `font`. With `prepare`, it keeps the tables that
// make each run faster. With `down`, it is for a vertical line.
function shaper_of(font: truetype.Font, script: string, prepare: bool, down: bool): Shaper {
  let f = if prepare { font.with_glyph_classes().with_character_table() } else { font };
  let (kind, gsub, gpos) = kind_of(f, script, prepare);
  let stages: Stage[] = [];
  let all = shaper_features(f, kind, script);
  for features in if down { downward(all) } else { all } {
    stages = stages.append(stage_lookups(f, gsub, features, false, prepare));
  }
  let none = Stage { lookups: [], masks: [], opts: [], prepared: [] };
  let placing = placing_of(f, kind, script, gpos, down);
  let positioning = if placing.gpos { stage_lookups(f, gpos, if down { position_features().filter((ft: Feature): bool => !HORIZONTAL_FEATURES.contains(ft.tag)) } else { position_features() }, true, prepare) } else { none };
  let shaper = Shaper { font: f, script: script, kind: kind, gsub: gsub, stages: stages, positioning: positioning, placing: placing, forms: f, fallback: none, marks: if f.has_glyph_classes() { [] } else { nonspacing_marks() }, apart: false, verticals: down && vert_lookups(f, gsub).len() == 0 };
  if script == "arab" {
    return with_arabic_fallback(shaper, prepare);
  }
  return if prepare { Shaper { ...shaper, apart: words_apart(shaper) } } else { shaper };
}

// The shaper of `script` in the font `f`, and the scripts of its GSUB and
// GPOS lookups.
function kind_of(f: truetype.Font, script: string, prepare: bool): (Kind, string, string) {
  if script == "khmr" {
    return (Khmer, script, script);
  }
  if script == "hang" {
    return (Hangul, script, script);
  }
  if script == "mymr" {
    if let Some((gsub, gpos)) = myanmar_tags(f) {
      return (Myanmar, gsub, gpos);
    }
  }
  if let Some((gsub, gpos)) = use_tags(f, script) {
    return (Universal, gsub, gpos);
  }
  if let Some(rules) = indic_rules(f, script, prepare) {
    return (Indic(rules), rules.gsub, rules.gpos);
  }
  return (Default, script, gpos_tag(f, script));
}

// The features of each stage of GSUB.
function shaper_features(f: truetype.Font, kind: Kind, script: string): Feature[][] {
  return match kind {
    Khmer => khmer_features(),
    Hangul => hangul_features(),
    Myanmar => myanmar_features(),
    Universal => use_features(rtl(script)),
    Indic(_) => indic_features(),
    Default => default_features(f, script, rtl(script)),
  };
}

// The glyphs of `text`, as `shape` gives them.
pub function (shaper: Shaper) shape(text: string): truetype.Run {
  return match shaper.kind {
    Khmer => khmer_shaped(shaper, text),
    Hangul => hangul_shaped(shaper, text),
    Myanmar => myanmar_shaped(shaper, text),
    Universal => use_shaped(shaper, text),
    Indic(rules) => indic_shaped(shaper, rules, text),
    Default => default_shaped(shaper, text),
  };
}

// `r` after the stage `k` of GSUB.
function staged(shaper: Shaper, r: truetype.Run, k: i32): truetype.Run {
  return apply_lookups(shaper.font, r, shaper.stages[k], false);
}

// `r` after the stage `rvrn` and the stage of the direction, which are the
// first two of each shaper.
function started(shaper: Shaper, r: truetype.Run): truetype.Run {
  return staged(shaper, staged(shaper, r, 0), 1);
}

// The OpenType tag of the script with the ISO 15924 code `code` in lower
// case, as `unicode.script` gives it. A tag is the code, but for the codes
// of four letters whose tag has spaces, for the kana, and for a code that
// is no script, which is "DFLT".
pub function script_tag(code: string): string {
  let codes = ["laoo", "nkoo", "vaii", "yiii", "hira", "zyyy", "zinh", "zzzz"];
  let tags = ["lao ", "nko ", "vai ", "yi  ", "kana", "DFLT", "DFLT", "DFLT"];
  for k in 0..codes.len() {
    if codes[k] == code {
      return tags[k];
    }
  }
  return code;
}

// Whether a run of the script `script` goes from right to left.
pub function rtl(script: string): bool {
  return script == "arab" || script == "hebr" || has_tag(USE_RTL, script);
}

// The glyphs of `text` from the default shaper, with the rules of HarfBuzz
// for Arabic, Hebrew, Thai and Lao.
function default_shaped(shaper: Shaper, text: string): truetype.Run {
  let f = shaper.font;
  let script = shaper.script;
  let arabic = script == "arab";
  let n = Normalizer { script: script, indic: false, forms: script == "hebr" && !f.has_feature(script, "mark"), splits_all: false, marks_stay: false, none: false };
  let chars = preprocessed(f, characters(text), script, shaper.placing.rtl);
  let cs = normalized(f, if shaper.verticals { with_vertical_forms(f, chars) } else { chars }, n);
  let r = run_of_chars(f, cs, masks_of(cs, arabic), [], shaper.marks);
  for k in 0..shaper.stages.len() {
    r = staged(shaper, r, k);
    if arabic && k == RLIG_STAGE {
      r = apply_lookups(shaper.forms, r, shaper.fallback, false);
    }
  }
  return placed(shaper, r);
}

// The mask of each character of `cs`, with its joining form in Arabic.
function masks_of(cs: Chars, arabic: bool): i32[] {
  if !arabic {
    return cs.masks;
  }
  let shapes = forms(cs.cps);
  let masks: i32[] = [];
  for i in 0..cs.cps.len() {
    masks = masks.append(cs.masks[i] | shapes[i]);
  }
  return masks;
}

// The script of the GPOS lookups of the default shaper. HarfBuzz takes the
// new Myanmar tag first.
function gpos_tag(f: truetype.Font, script: string): string {
  return if script == "mymr" && f.has_script("mym2", true) { "mym2" } else { script };
}

// `cs` after the steps of HarfBuzz before the normalization: the split of
// each sara am in Thai and Lao, the glyphs of the private use area for a
// Thai font with no Thai GSUB script, and the mirrors in a run from right
// to left.
function preprocessed(f: truetype.Font, cs: Chars, script: string, rtl: bool): Chars {
  let out = if script == "thai" || script == "lao " { sara_am_split(cs) } else { cs };
  if script == "thai" && !f.has_script("thai", false) {
    out = thai_pua(f, out);
  }
  return if rtl { mirrored(f, out) } else { out };
}

// `cs` with each character that has a mirror in the font `f` changed to
// that mirror. Each other character takes the mask RTLM.
function mirrored(f: truetype.Font, cs: Chars): Chars {
  let out = cs;
  for i in 0..cs.cps.len() {
    let c = cs.cps[i];
    let m = match unicode.bidi_mirror(c) {
      Some(m) => m,
      None => c,
    };
    if m != c && f.glyph(m as i32) != 0 {
      out = Chars { ...out, cps: out.cps.with(i, m), shown: out.shown.with(i, m as i32) };
    } else {
      out = Chars { ...out, masks: out.masks.with(i, out.masks[i] | RTLM) };
    }
  }
  return out;
}

// The lookups of the features of a stage, in the order of their indices,
// with the mask and the flags of each one.
struct Stage { lookups: i32[], masks: i32[], opts: i32[], prepared: truetype.PreparedLookup[] }

// With `prepare`, for a shaper that keeps the stage, the stage has a prepared
// lookup for each of its lookups.
function stage_lookups(f: truetype.Font, script: string, features: Feature[], gpos: bool, prepare: bool): Stage {
  let lookups: i32[] = [];
  let masks: i32[] = [];
  let opts: i32[] = [];
  // Each feature gives its lookups sorted, so a merge keeps `lookups` sorted.
  for ft in features {
    let n = lookups.len();
    let ls: i32[] = [];
    let ms: i32[] = [];
    let os: i32[] = [];
    let at = 0;
    for li in if gpos { f.position_lookups(script, ft.tag) } else if ft.tag == "vert" { vert_lookups(f, script) } else { f.feature_lookups(script, ft.tag) } {
      while at < n && lookups[at] < li {
        ls = ls.append(lookups[at]);
        ms = ms.append(masks[at]);
        os = os.append(opts[at]);
        at += 1;
      }
      let mask = ft.mask;
      let opt = ft.opts;
      if at < n && lookups[at] == li {
        mask |= masks[at];
        opt |= opts[at];
        at += 1;
      }
      ls = ls.append(li);
      ms = ms.append(mask);
      os = os.append(opt);
    }
    for k in at..n {
      ls = ls.append(lookups[k]);
      ms = ms.append(masks[k]);
      os = os.append(opts[k]);
    }
    lookups = ls;
    masks = ms;
    opts = os;
  }
  return Stage { lookups: lookups, masks: masks, opts: opts, prepared: if prepare { f.prepare_lookups(lookups, gpos) } else { [] } };
}

function apply_lookups(f: truetype.Font, r: truetype.Run, stage: Stage, gpos: bool): truetype.Run {
  if stage.prepared.len() > 0 {
    return truetype.apply_each(stage.prepared, r, stage.masks, stage.opts);
  }
  let run = r;
  for k in 0..stage.lookups.len() {
    run = if gpos { f.position(run, stage.lookups[k], stage.masks[k], stage.opts[k]) } else { f.substitute(run, stage.lookups[k], stage.masks[k], stage.opts[k]) };
  }
  return run;
}
```

### `syllables`

The grammar of the syllables is that of the Indic kind of HarfBuzz. In it, `c` is a consonant or a Ra, and `z` is a ZWJ or a ZWNJ. A `reph` is a Ra and a virama, or a repha:

```text
n = ((ZWNJ? RS)? (N N?)?)
cn = c ZWJ? n?
matra_group = z* (M | SM? MPst) N? H?
syllable_tail = (z? SM SM? ZWNJ?)? A*
halant_group = z? H (ZWJ N?)?
final_halant_group = halant_group | H ZWNJ
halant_or_matra_group = final_halant_group | matra_group*
complex_syllable_tail = (halant_group cn)* CM? halant_or_matra_group syllable_tail

consonant_syllable = (Repha | CS)? cn complex_syllable_tail
vowel_syllable = reph? V n? (ZWJ | complex_syllable_tail)
standalone_cluster = ((Repha | CS)? PLACEHOLDER | reph? DOTTEDCIRCLE) n? complex_syllable_tail
symbol_cluster = Symbol N? syllable_tail
broken_cluster = reph? n? complex_syllable_tail
```

At each character the longest match is the syllable. Of two matches of the same length, the first in the list is the syllable. A character that no rule matches is a syllable alone. Each rule here takes a list of the positions where a match can start, in order, and gives the positions where a match can end.

```fern
<<syllables>>=
// The Indic categories of HarfBuzz.
const CAT_C: i32 = 1;

const CAT_V: i32 = 2;

const CAT_N: i32 = 3;

const CAT_H: i32 = 4;

const CAT_ZWNJ: i32 = 5;

const CAT_ZWJ: i32 = 6;

const CAT_M: i32 = 7;

const CAT_SM: i32 = 8;

const CAT_A: i32 = 10;

const CAT_PLACEHOLDER: i32 = 11;

const CAT_DOTTEDCIRCLE: i32 = 12;

const CAT_RS: i32 = 13;

const CAT_MPST: i32 = 14;

const CAT_REPHA: i32 = 15;

const CAT_RA: i32 = 16;

const CAT_CM: i32 = 17;

const CAT_SYMBOL: i32 = 18;

const CAT_CS: i32 = 19;

const CAT_SMPST: i32 = 20;

// The types of syllable that the shaper tests, by the place of their rule
// in the list. A consonant syllable is 0.
const SYL_SYMBOL: i32 = 3;

const SYL_BROKEN: i32 = 4;

const SYL_OTHER: i32 = 5;

// The bit of the category `c`, for a set of categories.
function cat_bit(c: i32): i64 {
  return 1i64 << c as i64;
}

// `r` with the syllable of each glyph in its properties: the number of the
// syllable from 1, then its type in the four low bits. The grammar is that
// of the Indic, the Khmer or the Myanmar shaper, by `grammar`.
function with_syllables(r: truetype.Run, grammar: string): truetype.Run {
  let cats: i32[] = [];
  for v in r.vars {
    cats = cats.append(v & CAT_MASK);
  }
  let props = r.props;
  let serial = 1;
  let i = 0;
  while i < cats.len() {
    let (end, kind) = syllable_by(grammar, cats, i);
    for k in i..end {
      props = props.with(k, props[k] & (1 << truetype.SYLLABLE_SHIFT) - 1 | (serial << 4 | kind) << truetype.SYLLABLE_SHIFT);
    }
    serial += 1;
    i = end;
  }
  return truetype.Run { ...r, props: props };
}

// The end and the type of the syllable of the grammar `grammar` that starts
// at `i`.
function syllable_by(grammar: string, cats: i32[], i: i32): (i32, i32) {
  if grammar == "khmer" {
    return khmer_syllable_from(cats, i);
  }
  return if grammar == "myanmar" { myanmar_syllable_from(cats, i) } else { syllable_from(cats, i) };
}

// The end and the type of the syllable that starts at `i`. A lone SMPst is
// a syllable of no type, before the broken clusters.
function syllable_from(cats: i32[], i: i32): (i32, i32) {
  let at = [i];
  // Only the consonant production can consume an ordinary consonant first.
  // Ra has its own category and may instead start a reph.
  if cats[i] == CAT_C {
    let consonant = consonant_syllable(cats, at);
    return (consonant[consonant.len() - 1], 0);
  }
  let best = i;
  let kind = SYL_OTHER;
  for k in 0..=SYL_BROKEN {
    let e = match k {
      0 => consonant_syllable(cats, at),
      1 => vowel_syllable(cats, at),
      2 => standalone_cluster(cats, at),
      SYL_SYMBOL => symbol_cluster(cats, at),
      _ => broken_cluster(cats, at),
    };
    if k == SYL_BROKEN && cats[i] == CAT_SMPST && best == i {
      best = i + 1;
    }
    if e.len() > 0 && e[e.len() - 1] > best {
      best = e[e.len() - 1];
      kind = k;
      if best == cats.len() {
        return (best, kind);
      }
    }
  }
  return if best == i { (i + 1, SYL_OTHER) } else { (best, kind) };
}

// The positions after a character of a category of `set` at each position
// of `xs`.
function step(cats: i32[], xs: i32[], set: i64): i32[] {
  let out: i32[] = [];
  for x in xs {
    if steps_at(cats, x, set) {
      out = out.append(x + 1);
    }
  }
  return out;
}

// The positions of `xs` and `ys`, in order, each one time.
function either(xs: i32[], ys: i32[]): i32[] {
  if xs.len() == 0 {
    return ys;
  }
  if ys.len() == 0 || holds_all(xs, ys) {
    return xs;
  }
  if holds_all(ys, xs) {
    return ys;
  }
  let out: i32[] = [];
  let (i, j) = (0, 0);
  while i < xs.len() || j < ys.len() {
    let take_x = j >= ys.len() || i < xs.len() && xs[i] <= ys[j];
    let v = if take_x { xs[i] } else { ys[j] };
    if take_x {
      i += 1;
    } else {
      j += 1;
    }
    if out.len() == 0 || out[out.len() - 1] != v {
      out = out.append(v);
    }
  }
  return out;
}

// Whether each position of `ys` is in `xs`. Both are in order, each one time.
function holds_all(xs: i32[], ys: i32[]): bool {
  if ys.len() > xs.len() {
    return false;
  }
  let i = 0;
  for y in ys {
    while i < xs.len() && xs[i] < y {
      i += 1;
    }
    if i == xs.len() || xs[i] != y {
      return false;
    }
  }
  return true;
}

// The positions of `xs`, and those after one character of `set`.
function optional(cats: i32[], xs: i32[], set: i64): i32[] {
  let first = 0;
  while first < xs.len() && !steps_at(cats, xs[first], set) {
    first += 1;
  }
  if first == xs.len() {
    return xs;
  }
  let out: i32[] = [];
  for k in 0..xs.len() {
    let x = xs[k];
    if out.len() == 0 || out[out.len() - 1] != x {
      out = out.append(x);
    }
    if k >= first && steps_at(cats, x, set) {
      out = out.append(x + 1);
    }
  }
  return out;
}

// Whether the character at `x` is of a category of `set`.
function steps_at(cats: i32[], x: i32, set: i64): bool {
  return x < cats.len() && (set >> cats[x] as i64 & 1i64) != 0i64;
}

// The positions after any count of characters of `set`.
function any_of(cats: i32[], xs: i32[], set: i64): i32[] {
  let first = 0;
  while first < xs.len() && !steps_at(cats, xs[first], set) {
    first += 1;
  }
  if first == xs.len() {
    return xs;
  }
  let out: i32[] = [];
  let end = -1;
  for start in xs {
    // An earlier match already reached every position through end.
    if start <= end {
      continue;
    }
    end = start;
    out = out.append(end);
    while end < cats.len() && (set >> cats[end] as i64 & 1i64) != 0i64 {
      end += 1;
      out = out.append(end);
    }
  }
  return out;
}

function joiner_bits(): i64 {
  return cat_bit(CAT_ZWJ) | cat_bit(CAT_ZWNJ);
}

// n = ((ZWNJ? RS)? (N N?)?)
function modifiers(cats: i32[], xs: i32[]): i32[] {
  let a = either(xs, step(cats, optional(cats, xs, cat_bit(CAT_ZWNJ)), cat_bit(CAT_RS)));
  return either(a, optional(cats, step(cats, a, cat_bit(CAT_N)), cat_bit(CAT_N)));
}

// cn = c ZWJ? n?
function consonant_group(cats: i32[], xs: i32[]): i32[] {
  return modifiers(cats, optional(cats, step(cats, xs, cat_bit(CAT_C) | cat_bit(CAT_RA)), cat_bit(CAT_ZWJ)));
}

// reph?
function optional_reph(cats: i32[], xs: i32[]): i32[] {
  let ra = step(cats, step(cats, xs, cat_bit(CAT_RA)), cat_bit(CAT_H));
  return either(xs, either(ra, step(cats, xs, cat_bit(CAT_REPHA))));
}

// matra_group = z* (M | sm? MPst) N? H?
function matra_group(cats: i32[], xs: i32[]): i32[] {
  let a = any_of(cats, xs, joiner_bits());
  let m = either(step(cats, a, cat_bit(CAT_M)), step(cats, optional(cats, a, sm_bits()), cat_bit(CAT_MPST)));
  return optional(cats, optional(cats, m, cat_bit(CAT_N)), cat_bit(CAT_H));
}

// sm = SM | SMPst
function sm_bits(): i64 {
  return cat_bit(CAT_SM) | cat_bit(CAT_SMPST);
}

// syllable_tail = (z? sm sm? ZWNJ?)? A*
function syllable_tail(cats: i32[], xs: i32[]): i32[] {
  let a = step(cats, optional(cats, xs, joiner_bits()), sm_bits());
  let b = optional(cats, optional(cats, a, sm_bits()), cat_bit(CAT_ZWNJ));
  return any_of(cats, either(xs, b), cat_bit(CAT_A));
}

// halant_group = z? H (ZWJ N?)?
function halant_group(cats: i32[], xs: i32[]): i32[] {
  let a = step(cats, optional(cats, xs, joiner_bits()), cat_bit(CAT_H));
  return either(a, optional(cats, step(cats, a, cat_bit(CAT_ZWJ)), cat_bit(CAT_N)));
}

// halant_or_matra_group = (halant_group | H ZWNJ) | matra_group*
function halant_or_matra_group(cats: i32[], xs: i32[]): i32[] {
  let final_halant = either(halant_group(cats, xs), step(cats, step(cats, xs, cat_bit(CAT_H)), cat_bit(CAT_ZWNJ)));
  let all = xs;
  let next = xs;
  while next.len() > 0 {
    next = matra_group(cats, next);
    all = either(all, next);
  }
  return either(final_halant, all);
}

// complex_syllable_tail = (halant_group cn)* CM? halant_or_matra_group syllable_tail
function complex_tail(cats: i32[], xs: i32[]): i32[] {
  if xs.len() == 0 {
    return xs;
  }
  let all = xs;
  let next = xs;
  while next.len() > 0 {
    next = consonant_group(cats, halant_group(cats, next));
    all = either(all, next);
  }
  return syllable_tail(cats, halant_or_matra_group(cats, optional(cats, all, cat_bit(CAT_CM))));
}

// consonant_syllable = (Repha | CS)? cn complex_syllable_tail
function consonant_syllable(cats: i32[], xs: i32[]): i32[] {
  return complex_tail(cats, consonant_group(cats, optional(cats, xs, cat_bit(CAT_REPHA) | cat_bit(CAT_CS))));
}

// vowel_syllable = reph? V n? (ZWJ | complex_syllable_tail)
function vowel_syllable(cats: i32[], xs: i32[]): i32[] {
  let a = modifiers(cats, step(cats, optional_reph(cats, xs), cat_bit(CAT_V)));
  return either(step(cats, a, cat_bit(CAT_ZWJ)), complex_tail(cats, a));
}

// standalone_cluster = ((Repha | CS)? PLACEHOLDER | reph? DOTTEDCIRCLE) n? complex_syllable_tail
function standalone_cluster(cats: i32[], xs: i32[]): i32[] {
  let held = step(cats, optional(cats, xs, cat_bit(CAT_REPHA) | cat_bit(CAT_CS)), cat_bit(CAT_PLACEHOLDER));
  let circle = step(cats, optional_reph(cats, xs), cat_bit(CAT_DOTTEDCIRCLE));
  return complex_tail(cats, modifiers(cats, either(held, circle)));
}

// symbol_cluster = Symbol N? syllable_tail
function symbol_cluster(cats: i32[], xs: i32[]): i32[] {
  return syllable_tail(cats, optional(cats, step(cats, xs, cat_bit(CAT_SYMBOL)), cat_bit(CAT_N)));
}

// broken_cluster = reph? n? complex_syllable_tail
function broken_cluster(cats: i32[], xs: i32[]): i32[] {
  return complex_tail(cats, modifiers(cats, optional_reph(cats, xs)));
}
```

### `indic`

The reorderings work on a list of glyph records. The kind value of each glyph holds three fields. The bits 0 to 5 hold the category, and the bits 6 to 9 the position. The character is from the bit 10. An inserted dotted circle has the character 0.

The steps follow `hb-ot-kind-indic.cc` of HarfBuzz, for the configuration of Devanagari. The base is the last consonant that has no below-base or post-base form. The reph goes to the end of the syllable, before the syllable modifiers. A pre-base matra goes after the last halant that has no ZWJ after it.

```fern
<<indic>>=
// The Indic positions of HarfBuzz.
const POS_RA_TO_BECOME_REPH: i32 = 1;

const POS_PRE_M: i32 = 2;

const POS_PRE_C: i32 = 3;

const POS_BASE_C: i32 = 4;

const POS_AFTER_MAIN: i32 = 5;

const POS_BEFORE_SUB: i32 = 7;

const POS_BELOW_C: i32 = 8;

const POS_AFTER_SUB: i32 = 9;

const POS_POST_C: i32 = 11;

const POS_AFTER_POST: i32 = 12;

const POS_SMVD: i32 = 13;

const POS_END: i32 = 14;

// The shaper value of a dotted circle that the Indic, the Khmer and the
// Myanmar shapers put.
const INDIC_CIRCLE: i32 = CAT_DOTTEDCIRCLE | POS_END << POS_SHIFT;

// The reph positions and the reph modes of HarfBuzz.
const REPH_BEFORE_POST: i32 = 0;

const REPH_AFTER_MAIN: i32 = 1;

const REPH_BEFORE_SUB: i32 = 2;

const REPH_AFTER_SUB: i32 = 3;

const REPH_AFTER_POST: i32 = 4;

const MODE_IMPLICIT: i32 = 0;

const MODE_EXPLICIT: i32 = 1;

const MODE_LOG_REPHA: i32 = 2;

// The configuration of an Indic script: its old tag and its new tag, its
// virama, where its reph goes, how a reph forms, and whether the
// below-base forms apply only after the base.
struct Config { script: string, tag: string, virama: i32, reph_pos: i32, reph_mode: i32, post_only: bool }

// The characters that the Indic shaper does not decompose.
const KEPT_WHOLE: i32[] = [0x931, 0x9DC, 0x9DD, 0xB94];

// What the Indic shaper keeps for a font: the configuration of the script,
// the script tags of its GSUB and GPOS tables, whether the rules of the old
// specification apply, whether a context with glyphs around its input is
// left out when the shaper asks which lookups apply, the glyph of the
// virama, whether the font has the features rphf and pref, and the
// position of each consonant glyph that a prepared shaper knows. That table
// is indexed by glyph, and 0 in it is a glyph that the shaper does not know.
struct IndicRules {
  config: Config,
  gsub: string,
  gpos: string,
  old_spec: bool,
  zero: bool,
  virama: i32,
  rphf: bool,
  pref: bool,
  blwf_lookups: truetype.PreparedLookup[],
  vatu_lookups: truetype.PreparedLookup[],
  pstf_lookups: truetype.PreparedLookup[],
  pref_lookups: truetype.PreparedLookup[],
  rphf_lookups: truetype.PreparedLookup[],
  consonants: i32[],
}

// A glyph of a run, with its fields of the run. `key` holds the place of
// the glyph before a sort.
struct Glyph { id: i32, cluster: i32, mask: i32, lig: i32, prop: i32, var: i32, key: i32 }

// The configuration of the Indic script `script`, an old OpenType tag such
// as "deva", as indic_configs of HarfBuzz gives it, or None.
function indic_config(script: string): Option[Config] {
  let scripts = ["deva", "beng", "guru", "gujr", "orya", "taml", "telu", "knda", "mlym"];
  let tags = ["dev2", "bng2", "gur2", "gjr2", "ory2", "tml2", "tel2", "knd2", "mlm2"];
  let viramas = [0x94D, 0x9CD, 0xA4D, 0xACD, 0xB4D, 0xBCD, 0xC4D, 0xCCD, 0xD4D];
  let rephs = [REPH_BEFORE_POST, REPH_AFTER_SUB, REPH_BEFORE_SUB, REPH_BEFORE_POST, REPH_AFTER_MAIN, REPH_AFTER_POST, REPH_AFTER_POST, REPH_AFTER_POST, REPH_AFTER_MAIN];
  let modes = [MODE_IMPLICIT, MODE_IMPLICIT, MODE_IMPLICIT, MODE_IMPLICIT, MODE_IMPLICIT, MODE_IMPLICIT, MODE_EXPLICIT, MODE_IMPLICIT, MODE_LOG_REPHA];
  for k in 0..scripts.len() {
    if scripts[k] == script {
      let post_only = script == "telu" || script == "knda";
      return Some(Config { script: script, tag: tags[k], virama: viramas[k], reph_pos: rephs[k], reph_mode: modes[k], post_only: post_only });
    }
  }
  return None;
}

// The rules of the Indic shaper for the script of `c` in `f`, or None when
// the default shaper applies.
function rules_of(f: truetype.Font, c: Config): Option[IndicRules] {
  let gsub = if f.has_script(c.tag, false) { c.tag } else { c.script };
  let neither = gsub == c.script && !f.has_script(c.script, false);
  if neither && (f.has_script("DFLT", false) || !f.has_script("dflt", false) && f.has_script("latn", false)) {
    return None;
  }
  let gpos = if f.has_script(c.tag, true) { c.tag } else { c.script };
  let old_spec = gsub != c.tag;
  return Some(IndicRules {
    config: c, gsub: gsub, gpos: gpos, old_spec: old_spec, zero: !old_spec && c.script != "mlym",
    virama: f.glyph(c.virama), rphf: f.has_feature(gsub, "rphf"), pref: f.has_feature(gsub, "pref"),
    blwf_lookups: f.prepared_substitutions(gsub, "blwf"), vatu_lookups: f.prepared_substitutions(gsub, "vatu"),
    pstf_lookups: f.prepared_substitutions(gsub, "pstf"), pref_lookups: f.prepared_substitutions(gsub, "pref"),
    rphf_lookups: f.prepared_substitutions(gsub, "rphf"), consonants: [],
  });
}

// The features of the Indic shaper between the two reorderings, one stage
// each.
function basic_features(): Feature[] {
  let flags = truetype.PER_SYLLABLE | truetype.MANUAL_ZWNJ | truetype.MANUAL_ZWJ;
  let tags = ["nukt", "akhn", "rphf", "rkrf", "pref", "blwf", "abvf", "half", "pstf", "vatu", "cjct"];
  let masks = [GLOBAL, GLOBAL, RPHF, GLOBAL, PREF, BLWF, ABVF, HALF, PSTF, GLOBAL, GLOBAL];
  let out: Feature[] = [];
  for k in 0..tags.len() {
    out = out.append(feature(tags[k], masks[k], flags));
  }
  return out;
}

// The features of the stage after the final reordering.
function final_features(): Feature[] {
  let flags = truetype.PER_SYLLABLE | truetype.MANUAL_ZWNJ | truetype.MANUAL_ZWJ;
  let out = [feature("init", INIT, flags)];
  for tag in ["pres", "abvs", "blws", "psts", "haln"] {
    out = out.append(feature(tag, GLOBAL, flags));
  }
  for tag in ["rlig", "calt", "clig", "rclt"] {
    out = out.append(feature(tag, GLOBAL, 0));
  }
  return out;
}

// The features of each stage of the Indic shaper: the two first stages, that
// of `locl` and `ccmp`, those between the reorderings, and the last one.
function indic_features(): Feature[][] {
  let per = truetype.PER_SYLLABLE;
  let out = first_features(false).append([feature("locl", GLOBAL, per), feature("ccmp", GLOBAL, per)]);
  for ft in basic_features() {
    out = out.append([ft]);
  }
  return out.append(final_features());
}

// The rules of the Indic shaper for `script` in the font `f`, or None when
// the shaper does not apply. With `prepare`, they have the position of each
// consonant.
function indic_rules(f: truetype.Font, script: string, prepare: bool): Option[IndicRules] {
  let p = rules_of(f, indic_config(script)?)?;
  return Some(if prepare { IndicRules { ...p, consonants: consonant_table(f, p) } } else { p });
}

function indic_shaped(shaper: Shaper, p: IndicRules, text: string): truetype.Run {
  let f = shaper.font;
  let cs = normalized(f, vowel_constrained(characters(text), p.config.script), Normalizer { script: p.config.script, indic: true, forms: false, splits_all: true, marks_stay: true, none: false });
  let vars: i32[] = [];
  for c in cs.cps {
    vars = vars.append(indic.properties(c as i32) | c as i32 << CP_SHIFT);
  }
  let r = with_syllables(started(shaper, run_of_chars(f, cs, cs.masks, vars, shaper.marks)), "indic");
  r = staged(shaper, r, 2);
  r = run_of_glyphs(r, initially_reordered(f, p, glyphs_of(r)));
  let last = shaper.stages.len() - 1;
  for k in 3..last {
    r = staged(shaper, r, k);
  }
  r = run_of_glyphs(r, finally_reordered(p, glyphs_of(r)));
  return placed(shaper, staged(shaper, r, last));
}

function glyphs_of(r: truetype.Run): Glyph[] {
  let out: Glyph[] = [];
  for i in 0..r.glyphs.len() {
    out = out.append(Glyph { id: r.glyphs[i], cluster: r.clusters[i], mask: r.masks[i], lig: r.ligs[i], prop: r.props[i], var: r.vars[i], key: 0 });
  }
  return out;
}

// Reuse a shared glyph column until reordering changes one of its values.
function updated_value(own xs: i32[], at: i32, value: i32): i32[] {
  return if xs[at] == value { xs } else { xs.with(at, value) };
}

// `r` with the glyphs `gs`. `r` has no positions yet.
function run_of_glyphs(r: truetype.Run, gs: Glyph[]): truetype.Run {
  if gs.len() == r.glyphs.len() {
    let glyphs = r.glyphs;
    let clusters = r.clusters;
    let masks = r.masks;
    let ligs = r.ligs;
    let props = r.props;
    let vars = r.vars;
    for i in 0..gs.len() {
      let g = gs[i];
      glyphs = updated_value(glyphs, i, g.id);
      clusters = updated_value(clusters, i, g.cluster);
      masks = updated_value(masks, i, g.mask);
      ligs = updated_value(ligs, i, g.lig);
      props = updated_value(props, i, g.prop);
      vars = updated_value(vars, i, g.var);
    }
    return truetype.Run { ...r, glyphs: glyphs, clusters: clusters, masks: masks, ligs: ligs, props: props, vars: vars };
  }
  let ids: i32[] = [];
  let cs: i32[] = [];
  let ms: i32[] = [];
  let ls: i32[] = [];
  let ps: i32[] = [];
  let vs: i32[] = [];
  for g in gs {
    ids = ids.append(g.id);
    cs = cs.append(g.cluster);
    ms = ms.append(g.mask);
    ls = ls.append(g.lig);
    ps = ps.append(g.prop);
    vs = vs.append(g.var);
  }
  return truetype.Run { ...r, glyphs: ids, clusters: cs, masks: ms, ligs: ls, props: ps, vars: vs };
}

function cat_of(g: Glyph): i32 {
  return g.var & CAT_MASK;
}

function pos_of(g: Glyph): i32 {
  return g.var >> POS_SHIFT & 15;
}

function with_pos(g: Glyph, pos: i32): Glyph {
  return Glyph { ...g, var: g.var & ~(15 << POS_SHIFT) | pos << POS_SHIFT };
}

function syllable_of(g: Glyph): i32 {
  return g.prop >> truetype.SYLLABLE_SHIFT;
}

function has_prop(g: Glyph, prop: i32): bool {
  return (g.prop & prop) != 0;
}

// Whether `g` is of a category of `set`. A glyph that ligated is of no
// category.
function is_one_of(g: Glyph, set: i64): bool {
  return !has_prop(g, truetype.LIGATED) && (set >> cat_of(g) as i64 & 1i64) != 0i64;
}

// Whether the category of `g` is in `set`, when it ligated too.
function in_set(g: Glyph, set: i64): bool {
  return (set >> cat_of(g) as i64 & 1i64) != 0i64;
}

function consonant_bits(): i64 {
  return cat_bit(CAT_C) | cat_bit(CAT_CS) | cat_bit(CAT_RA) | cat_bit(CAT_CM) | cat_bit(CAT_V) | cat_bit(CAT_PLACEHOLDER) | cat_bit(CAT_DOTTEDCIRCLE);
}

// Whether `g` is a ligature and not the part of a multiple substitution.
function ligated_alone(g: Glyph): bool {
  return has_prop(g, truetype.LIGATED) && !has_prop(g, truetype.MULTIPLIED);
}

// The end of the syllable that starts at `start`.
function syllable_end(gs: Glyph[], start: i32): i32 {
  let end = start + 1;
  while end < gs.len() && syllable_of(gs[end]) == syllable_of(gs[start]) {
    end += 1;
  }
  return end;
}

// `gs` with the clusters from `start` to `end` joined, as the
// merge_clusters of HarfBuzz joins them: the range grows over the glyphs
// next to it that have the cluster of its ends.
function merged(gs: Glyph[], start: i32, end: i32): Glyph[] {
  if end - start < 2 {
    return gs;
  }
  let cl = gs[start].cluster;
  for i in start + 1..end {
    cl = cl.min(gs[i].cluster);
  }
  let (a, b) = (start, end);
  if cl != gs[b - 1].cluster {
    while b < gs.len() && gs[b - 1].cluster == gs[b].cluster {
      b += 1;
    }
  }
  if cl != gs[a].cluster {
    while a > 0 && gs[a - 1].cluster == gs[a].cluster {
      a -= 1;
    }
  }
  let out = gs;
  for i in a..b {
    out = out.with(i, Glyph { ...out[i], cluster: cl });
  }
  return out;
}

// `gs` with the glyph at `from` moved to `to`, and the glyphs between them
// moved by one.
function moved(gs: Glyph[], from: i32, to: i32): Glyph[] {
  let g = gs[from];
  let out = gs;
  if from < to {
    for i in from..to {
      out = out.with(i, out[i + 1]);
    }
  } else {
    let i = from;
    while i > to {
      out = out.with(i, out[i - 1]);
      i -= 1;
    }
  }
  return out.with(to, g);
}

// `gs` with the glyphs from `start` to `end` in the other order.
function reversed(gs: Glyph[], start: i32, end: i32): Glyph[] {
  let out = gs;
  for k in 0..end - start {
    out = out.with(start + k, gs[end - 1 - k]);
  }
  return out;
}

// The glyphs `gs` after the initial reordering of each syllable.
function initially_reordered(f: truetype.Font, p: IndicRules, gs0: Glyph[]): Glyph[] {
  let gs = with_dotted_circles(f, with_consonant_positions(p, gs0), SYL_BROKEN, INDIC_CIRCLE, CAT_REPHA);
  let start = 0;
  while start < gs.len() {
    let end = syllable_end(gs, start);
    let kind = syllable_of(gs[start]) & 15;
    if kind <= SYL_BROKEN && kind != SYL_SYMBOL {
      gs = reordered_syllable(p, gs, start, end);
    }
    start = end;
  }
  return gs;
}

// `gs` with the position of each consonant from the font: below the base
// when the lookups of blwf or vatu join it with the virama, and after the
// base when those of pstf or pref do.
function with_consonant_positions(p: IndicRules, gs0: Glyph[]): Glyph[] {
  if p.virama == 0 {
    return gs0;
  }
  let gs = gs0;
  let known: i32[] = [];
  let found: i32[] = [];
  for i in 0..gs.len() {
    if pos_of(gs[i]) != POS_BASE_C {
      continue;
    }
    let id = gs[i].id;
    if id >= 0 && id < p.consonants.len() && p.consonants[id] != 0 {
      gs = gs.with(i, with_pos(gs[i], p.consonants[id]));
      continue;
    }
    let k = 0;
    while k < known.len() && known[k] != gs[i].id {
      k += 1;
    }
    if k == known.len() {
      known = known.append(gs[i].id);
      found = found.append(consonant_position(p, gs[i].id));
    }
    gs = gs.with(i, with_pos(gs[i], found[k]));
  }
  return gs;
}

// The position of the glyph of each base consonant of the block of the
// script of `p`, by glyph, as `consonant_position` gives it.
function consonant_table(f: truetype.Font, p: IndicRules): i32[] {
  if p.virama == 0 {
    return [];
  }
  let block = p.config.virama & ~127;
  let ids: i32[] = [];
  let most = -1;
  for c in block..block + 128 {
    let g = f.glyph(c);
    // A format 12 character map can give a glyph that is not in 16 bits.
    if g > 0 && g <= 65535 && (indic.properties(c) >> POS_SHIFT & 15) == POS_BASE_C {
      ids = ids.append(g);
      most = most.max(g);
    }
  }
  let table = __alloc_i32(most + 1);
  for g in ids {
    table = table.with(g, consonant_position(p, g));
  }
  return table;
}

function consonant_position(p: IndicRules, g: i32): i32 {
  if with_virama(p, p.blwf_lookups, g) || with_virama(p, p.vatu_lookups, g) {
    return POS_BELOW_C;
  }
  if with_virama(p, p.pstf_lookups, g) || with_virama(p, p.pref_lookups, g) {
    return POS_POST_C;
  }
  return POS_BASE_C;
}

// Whether one of the lookups joins the virama and the glyph `g`, in either
// order: some fonts have the order of the old specification in new tables.
function with_virama(p: IndicRules, lookups: truetype.PreparedLookup[], g: i32): bool {
  if lookups.len() == 0 {
    return false;
  }
  return truetype.would_substitute_lookups(lookups, [p.virama, g], p.zero) || truetype.would_substitute_lookups(lookups, [g, p.virama], p.zero);
}

// `gs` with a dotted circle at the start of each syllable of the type
// `broken`, after the glyphs of the category `repha`, when the font has the
// glyph. The circle has the shaper value `value`.
function with_dotted_circles(f: truetype.Font, gs: Glyph[], broken: i32, value: i32, repha: i32): Glyph[] {
  let first = 0;
  while first < gs.len() && (syllable_of(gs[first]) & 15) != broken {
    first += 1;
  }
  if first == gs.len() {
    return gs;
  }
  let circle = f.glyph(0x25CC);
  if circle == 0 {
    return gs;
  }
  let out: Glyph[] = [];
  for i in 0..first {
    out = out.append(gs[i]);
  }
  let last = 0;
  let i = first;
  while i < gs.len() {
    let s = syllable_of(gs[i]);
    if s == last || (s & 15) != broken {
      out = out.append(gs[i]);
      i += 1;
      continue;
    }
    last = s;
    let g = Glyph { id: circle, cluster: gs[i].cluster, mask: gs[i].mask, lig: 0, prop: s << truetype.SYLLABLE_SHIFT, var: value, key: 0 };
    while i < gs.len() && syllable_of(gs[i]) == s && cat_of(gs[i]) == repha {
      out = out.append(gs[i]);
      i += 1;
    }
    out = out.append(g);
  }
  return out;
}

// The index of the base of the syllable from `start` to `end`, the last
// consonant that has no below-base or post-base form, and whether a reph
// forms at the start.
function base_of(p: IndicRules, gs: Glyph[], start: i32, end: i32): (i32, bool) {
  let limit = reph_limit(p, gs, start, end);
  let reph = limit > start;
  let base = base_search(gs, start, end, limit, if reph { start } else { end });
  // A Ra and a virama with no other consonant do not form a reph.
  return (base, reph && !(base == start && limit - base <= 2));
}

// The index after the reph at `start` and the joiners after it, or `start`
// when no reph forms there. In Malayalam the reph is a repha character.
function reph_limit(p: IndicRules, gs: Glyph[], start: i32, end: i32): i32 {
  let logical = p.config.reph_mode == MODE_LOG_REPHA;
  if logical && cat_of(gs[start]) != CAT_REPHA || !logical && (!p.rphf || start + 3 > end || !reph_formed(p, gs, start)) {
    return start;
  }
  let limit = start + (if logical { 1 } else { 2 });
  while limit < end && is_one_of(gs[limit], joiner_bits()) {
    limit += 1;
  }
  return limit;
}

// Whether a Ra and a virama at `start` form a reph by rphf. In Telugu a ZWJ
// must follow them.
function reph_formed(p: IndicRules, gs: Glyph[], start: i32): bool {
  let two = [gs[start].id, gs[start + 1].id];
  if p.config.reph_mode == MODE_IMPLICIT {
    return !is_one_of(gs[start + 2], joiner_bits()) && truetype.would_substitute_lookups(p.rphf_lookups, two, p.zero);
  }
  return cat_of(gs[start + 2]) == CAT_ZWJ && (truetype.would_substitute_lookups(p.rphf_lookups, two, p.zero) || truetype.would_substitute_lookups(p.rphf_lookups, two.append(gs[start + 2].id), p.zero));
}

// The base from the end of the syllable back to `limit`: the last consonant
// with no below-base form, and with no post-base form after a below-base
// one, or else the first consonant. It is `base` when there is none.
function base_search(gs: Glyph[], start: i32, end: i32, limit: i32, base0: i32): i32 {
  let base = base0;
  let i = end;
  let below = false;
  while true {
    i -= 1;
    if is_one_of(gs[i], consonant_bits()) {
      base = i;
      if full_form(pos_of(gs[i]), below) {
        break;
      }
      below = below || pos_of(gs[i]) == POS_BELOW_C;
    } else if half_requested(gs, start, i) {
      break;
    }
    if i <= limit {
      break;
    }
  }
  return base;
}

// Whether a consonant at the position `pos` can be the base.
function full_form(pos: i32, below: bool): bool {
  return pos != POS_BELOW_C && (pos != POS_POST_C || below);
}

// Whether the glyph at `i` is a ZWJ after a halant, which asks for a half
// form and stops the search for the base.
function half_requested(gs: Glyph[], start: i32, i: i32): bool {
  return start < i && cat_of(gs[i]) == CAT_ZWJ && cat_of(gs[i - 1]) == CAT_H;
}

// `gs` after the initial reordering of the syllable from `start` to `end`.
function reordered_syllable(p: IndicRules, gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = kannada_swapped(p, gs0, start, end);
  let (base, reph) = base_of(p, gs, start, end);
  for i in start..base {
    gs = gs.with(i, with_pos(gs[i], pos_of(gs[i]).min(POS_PRE_C)));
  }
  if base < end {
    gs = gs.with(base, with_pos(gs[base], POS_BASE_C));
  }
  if reph {
    gs = gs.with(start, with_pos(gs[start], POS_RA_TO_BECOME_REPH));
  }
  if p.old_spec {
    gs = halant_moved(gs, base, end, p.config.script == "knda");
  }
  gs = marks_attached(gs, start, end, base);
  gs = sorted_syllable(p, gs, start, end);
  let new_base = end;
  for i in start..end {
    if pos_of(gs[i]) == POS_BASE_C {
      new_base = i;
      break;
    }
  }
  return with_initial_masks(p, gs, start, end, new_base);
}

// In Kannada a Ra, a halant and a ZWJ at the start of a syllable act as a
// Ra, a ZWJ and a halant.
function kannada_swapped(p: IndicRules, gs: Glyph[], start: i32, end: i32): Glyph[] {
  if p.config.script != "knda" || start + 3 > end || !is_one_of(gs[start], cat_bit(CAT_RA)) || !is_one_of(gs[start + 1], cat_bit(CAT_H)) || !is_one_of(gs[start + 2], cat_bit(CAT_ZWJ)) {
    return gs;
  }
  let out = merged(gs, start + 1, start + 3);
  let t = out[start + 1];
  return out.with(start + 1, out[start + 2]).with(start + 2, t);
}

// `gs` with the first halant after the base moved after the last consonant,
// as the old specification asks. In Kannada a second halant stops the move.
function halant_moved(gs: Glyph[], base: i32, end: i32, kannada: bool): Glyph[] {
  for i in base + 1..end {
    if cat_of(gs[i]) != CAT_H {
      continue;
    }
    let j = end - 1;
    while j > i && !is_one_of(gs[j], consonant_bits()) && !(kannada && cat_of(gs[j]) == CAT_H) {
      j -= 1;
    }
    return if cat_of(gs[j]) != CAT_H && j > i { moved(gs, i, j) } else { gs };
  }
  return gs;
}

// `gs` with each joiner, nukta, register shifter, medial consonant and
// halant at the position of the character before it, and each glyph after
// the base before a post-base consonant at the position of that consonant.
function marks_attached(gs0: Glyph[], start: i32, end: i32, base: i32): Glyph[] {
  return owned_by_consonants(misc_attached(gs0, start, end), base, end);
}

function misc_attached(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = gs0;
  let misc = joiner_bits() | cat_bit(CAT_N) | cat_bit(CAT_RS) | cat_bit(CAT_CM) | cat_bit(CAT_H);
  let last_pos = 0;
  for i in start..end {
    if in_set(gs[i], misc) {
      // A halant does not move with a pre-base matra.
      let halant = cat_of(gs[i]) == CAT_H && last_pos == POS_PRE_M;
      gs = gs.with(i, with_pos(gs[i], if halant { pos_before_matras(gs, start, i) } else { last_pos }));
    } else if pos_of(gs[i]) != POS_SMVD {
      if cat_of(gs[i]) == CAT_MPST && i > start && cat_of(gs[i - 1]) == CAT_SM {
        gs = gs.with(i - 1, with_pos(gs[i - 1], pos_of(gs[i])));
      }
      last_pos = pos_of(gs[i]);
    }
  }
  return gs;
}

// The position of the last glyph before `i` that is not a pre-base matra,
// or that of a pre-base matra when there is none.
function pos_before_matras(gs: Glyph[], start: i32, i: i32): i32 {
  let j = i;
  while j > start {
    if pos_of(gs[j - 1]) != POS_PRE_M {
      return pos_of(gs[j - 1]);
    }
    j -= 1;
  }
  return POS_PRE_M;
}

// `gs` with each glyph after the base and before a post-base consonant at
// the position of that consonant, from the last consonant or matra on.
function owned_by_consonants(gs0: Glyph[], base: i32, end: i32): Glyph[] {
  let gs = gs0;
  let last = base;
  for i in base + 1..end {
    if is_one_of(gs[i], consonant_bits()) {
      for j in last + 1..i {
        if pos_of(gs[j]) < POS_SMVD {
          gs = gs.with(j, with_pos(gs[j], pos_of(gs[i])));
        }
      }
      last = i;
    } else if in_set(gs[i], cat_bit(CAT_M) | cat_bit(CAT_MPST)) {
      last = i;
    }
  }
  return gs;
}

// `gs` with the syllable from `start` to `end` in the order of the
// positions, a run of pre-base matras in the order of the text, and the
// clusters after the base joined where glyphs swapped.
function sorted_syllable(p: IndicRules, gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = by_position(gs0, start, end);
  let base = end;
  for i in start..end {
    if pos_of(gs[i]) == POS_BASE_C {
      base = i;
      break;
    }
  }
  gs = left_matras_flipped(gs, start, base);
  if p.old_spec || end - start > 127 {
    return merged(gs, base, end);
  }
  return cycles_merged(gs, start, end, base);
}

// `gs` with the glyphs from `start` to `end` in a stable sort by position.
// The key of each glyph is its place before the sort.
function by_position(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = gs0;
  for i in start..end {
    gs = gs.with(i, Glyph { ...gs[i], key: i - start });
  }
  for a in start + 1..end {
    let b = a;
    while b > start && pos_of(gs[b - 1]) > pos_of(gs[b]) {
      let t = gs[b];
      gs = gs.with(b, gs[b - 1]).with(b - 1, t);
      b -= 1;
    }
  }
  return gs;
}

// `gs` with the pre-base matras before `base` in the other order, but each
// group that ends with a matra in its own order.
function left_matras_flipped(gs: Glyph[], start: i32, base: i32): Glyph[] {
  let (first, last) = (-1, -1);
  for i in start..base {
    if pos_of(gs[i]) == POS_PRE_M {
      first = if first < 0 { i } else { first };
      last = i;
    }
  }
  if first < 0 || first == last {
    return gs;
  }
  let out = reversed(gs, first, last + 1);
  let i = first;
  for j in first..last + 1 {
    if in_set(out[j], cat_bit(CAT_M) | cat_bit(CAT_MPST)) {
      out = reversed(out, i, j + 1);
      i = j + 1;
    }
  }
  return out;
}

// `gs` with the clusters of each cycle of the sort joined, from the base on.
function cycles_merged(gs0: Glyph[], start: i32, end: i32, base: i32): Glyph[] {
  let gs = gs0;
  let done: bool[] = [];
  for _ in start..end {
    done = done.append(false);
  }
  for i in base..end {
    if done[i - start] {
      continue;
    }
    let (lo, hi) = (i, i);
    let j = start + gs[i].key;
    while j != i {
      lo = lo.min(j);
      hi = hi.max(j);
      done = done.with(j - start, true);
      j = start + gs[j].key;
    }
    gs = merged(gs, base.max(lo), hi + 1);
  }
  return gs;
}

// `gs` with the masks of the features that apply to each glyph of the
// syllable from `start` to `end` with the base at `base`.
function with_initial_masks(p: IndicRules, gs0: Glyph[], start: i32, end: i32, base: i32): Glyph[] {
  let gs = side_masked(p, gs0, start, end, base);
  if p.old_spec && p.config.script == "deva" {
    gs = eyelash_masked(gs, start, base);
  }
  if p.pref && base + 2 < end {
    gs = pref_masked(p, gs, base, end);
  }
  return zwnj_masked(gs, start, end);
}

// `gs` with the mask `m` added to the glyph at `k`.
function with_mask(gs: Glyph[], k: i32, m: i32): Glyph[] {
  return gs.with(k, Glyph { ...gs[k], mask: gs[k].mask | m });
}

// `gs` with rphf on the reph, the half forms before the base, and the
// below-base, above-base and post-base forms after it. With the new
// specification the below-base forms also apply before the base, but not
// in Telugu and Kannada.
function side_masked(p: IndicRules, gs0: Glyph[], start: i32, end: i32, base: i32): Glyph[] {
  let gs = gs0;
  let i = start;
  while i < end && pos_of(gs[i]) == POS_RA_TO_BECOME_REPH {
    gs = with_mask(gs, i, RPHF);
    i += 1;
  }
  let pre = if p.old_spec || p.config.post_only { HALF } else { HALF | BLWF };
  for k in start..base {
    gs = with_mask(gs, k, pre);
  }
  for k in base + 1..end {
    gs = with_mask(gs, k, BLWF | ABVF | PSTF);
  }
  return gs;
}

// The eyelash Ra of the old specification: a Ra and a halant before the
// base, with no ZWJ after them, take the below-base form.
function eyelash_masked(gs0: Glyph[], start: i32, base: i32): Glyph[] {
  let gs = gs0;
  for k in start..base - 1 {
    if cat_of(gs[k]) == CAT_RA && cat_of(gs[k + 1]) == CAT_H && (k + 2 == base || cat_of(gs[k + 2]) != CAT_ZWJ) {
      gs = with_mask(with_mask(gs, k, BLWF), k + 1, BLWF);
    }
  }
  return gs;
}

// `gs` with pref on the first two glyphs after the base that pref joins.
function pref_masked(p: IndicRules, gs: Glyph[], base: i32, end: i32): Glyph[] {
  for k in base + 1..end - 1 {
    if truetype.would_substitute_lookups(p.pref_lookups, [gs[k].id, gs[k + 1].id], p.zero) {
      return with_mask(with_mask(gs, k, PREF), k + 1, PREF);
    }
  }
  return gs;
}

// A ZWNJ stops the half forms before it, back to a consonant.
function zwnj_masked(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = gs0;
  for k in start + 1..end {
    if !is_one_of(gs[k], joiner_bits()) || cat_of(gs[k]) != CAT_ZWNJ {
      continue;
    }
    let j = k;
    while true {
      j -= 1;
      gs = gs.with(j, Glyph { ...gs[j], mask: gs[j].mask & ~HALF });
      if j <= start || is_one_of(gs[j], consonant_bits()) {
        break;
      }
    }
  }
  return gs;
}

// The glyphs `gs` after the final reordering of each syllable.
function finally_reordered(p: IndicRules, gs0: Glyph[]): Glyph[] {
  let gs = gs0;
  let start = 0;
  while start < gs.len() {
    let end = syllable_end(gs, start);
    gs = final_syllable(p, gs, start, end);
    start = end;
  }
  return gs;
}

// The base of the syllable from `start` to `end` after the basic features,
// and whether a pre-base-reordering consonant can still move. A pref
// candidate that did not ligate makes the glyph after its halants the base.
// In Malayalam a consonant after a halant that took no below-base form is
// the base.
function final_base(p: IndicRules, gs0: Glyph[], start: i32, end: i32): (Glyph[], i32, bool) {
  let base = start;
  while base < end && pos_of(gs0[base]) < POS_BASE_C {
    base += 1;
  }
  if base == end {
    return (gs0, adjusted_base(gs0, start, end, base), p.pref);
  }
  let (gs, b, try_pref) = pref_rebased(gs0, base, end, p.pref);
  base = b;
  if base < end && p.config.script == "mlym" {
    let (gs1, b1) = below_forms_skipped(gs, base, end);
    gs = gs1;
    base = b1;
  }
  if base < end && start < base && pos_of(gs[base]) > POS_BASE_C {
    base -= 1;
  }
  return (gs, adjusted_base(gs, start, end, base), try_pref);
}

// `gs`, the base and whether pref can still move, after a pref candidate
// that did not ligate makes the glyph after its halants the base.
function pref_rebased(gs: Glyph[], base: i32, end: i32, try_pref: bool): (Glyph[], i32, bool) {
  let to = pref_base(gs, base, end, try_pref);
  if to < 0 {
    return (gs, base, try_pref);
  }
  return (if to < end { gs.with(to, with_pos(gs[to], POS_BASE_C)) } else { gs }, to, false);
}

// `gs` and the base after the Malayalam step: each halant after the base,
// with joiners around it, that has a below-base consonant after it makes
// that consonant the base.
function below_forms_skipped(gs0: Glyph[], base0: i32, end: i32): (Glyph[], i32) {
  let gs = gs0;
  let base = base0;
  let i = base + 1;
  while i < end {
    i = after_joiners(gs, i, end);
    if i == end || !is_one_of(gs[i], cat_bit(CAT_H)) {
      break;
    }
    i = after_joiners(gs, i + 1, end);
    if i < end && is_one_of(gs[i], consonant_bits()) && pos_of(gs[i]) == POS_BELOW_C {
      base = i;
      gs = gs.with(base, with_pos(gs[base], POS_BASE_C));
    }
    i += 1;
  }
  return (gs, base);
}

// The first index from `i` that is not a joiner, or `end`.
function after_joiners(gs: Glyph[], i0: i32, end: i32): i32 {
  let i = i0;
  while i < end && is_one_of(gs[i], joiner_bits()) {
    i += 1;
  }
  return i;
}

// The glyph after the halants of a pref candidate after `base` that did not
// ligate, or -1 when the candidate ligated, or there is none.
function pref_base(gs: Glyph[], base: i32, end: i32, try_pref: bool): i32 {
  if !try_pref || base + 1 >= end {
    return -1;
  }
  for i in base + 1..end {
    if (gs[i].mask & PREF) == 0 {
      continue;
    }
    if has_prop(gs[i], truetype.SUBSTITUTED) && ligated_alone(gs[i]) {
      return -1;
    }
    let b = i;
    while b < end && is_one_of(gs[b], cat_bit(CAT_H)) {
      b += 1;
    }
    return b;
  }
  return -1;
}

// The base `base` moved back over a ZWJ at the end of the syllable, and
// over the nuktas and halants before it.
function adjusted_base(gs: Glyph[], start: i32, end: i32, base0: i32): i32 {
  let base = base0;
  if base == end && start < base && is_one_of(gs[base - 1], cat_bit(CAT_ZWJ)) {
    base -= 1;
  }
  while base < end && start < base && is_one_of(gs[base], cat_bit(CAT_N) | cat_bit(CAT_H)) {
    base -= 1;
  }
  return base;
}

// `gs` after the final reordering of the syllable from `start` to `end`.
function final_syllable(p: IndicRules, gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let (gs1, base0, try_pref) = final_base(p, viramas_restored(p, gs0, start, end), start, end);
  let gs = gs1;
  let base = base0;
  if start + 1 < end && start < base {
    let (gs2, b) = pre_matras_moved(p, gs, start, end, base);
    gs = gs2;
    base = b;
  }
  let (gs3, b3) = reph_moved(p, gs, start, end, base);
  gs = gs3;
  base = b3;
  if try_pref && base + 1 < end {
    gs = pref_moved(p, gs, start, end, base);
  }
  // A pre-base matra at the start of a word takes the init feature.
  if pos_of(gs[start]) == POS_PRE_M && (start == 0 || !letter_like(gs[start - 1].var >> CP_SHIFT)) {
    gs = with_mask(gs, start, INIT);
  }
  return gs;
}

// `gs` with each virama glyph that a ligature and a multiple substitution
// gave back made a halant again.
function viramas_restored(p: IndicRules, gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = gs0;
  for i in start..end {
    if p.virama != 0 && gs[i].id == p.virama && has_prop(gs[i], truetype.LIGATED) && has_prop(gs[i], truetype.MULTIPLIED) {
      gs = gs.with(i, Glyph { ...gs[i], var: gs[i].var & ~31 | CAT_H, prop: gs[i].prop & ~(truetype.LIGATED | truetype.MULTIPLIED) });
    }
  }
  return gs;
}

// `gs` with the reph at `start` moved to its place, and the new base. A Ra
// and a virama move only when they ligated, and a repha only when it did
// not.
function reph_moved(p: IndicRules, gs: Glyph[], start: i32, end: i32, base: i32): (Glyph[], i32) {
  let reph = start + 1 < end && pos_of(gs[start]) == POS_RA_TO_BECOME_REPH;
  if !reph || cat_of(gs[start]) == CAT_REPHA == ligated_alone(gs[start]) {
    return (gs, base);
  }
  let to = reph_target(p, gs, start, end, base);
  let b = if start < base && base <= to { base - 1 } else { base };
  return (moved(merged(gs, start, to + 1), start, to), b);
}

// `gs` with each pre-base matra moved after the last halant before the
// base that no ZWJ follows, and the new base.
function pre_matras_moved(p: IndicRules, gs0: Glyph[], start: i32, end: i32, base0: i32): (Glyph[], i32) {
  let gs = gs0;
  let base = base0;
  let new_pos = pre_matra_target(p, gs, start, end, base);
  if start < new_pos && pos_of(gs[new_pos]) != POS_PRE_M {
    let i = new_pos;
    while i > start {
      if pos_of(gs[i - 1]) == POS_PRE_M {
        let old = i - 1;
        base = if old < base && base <= new_pos { base - 1 } else { base };
        gs = merged(moved(gs, old, new_pos), new_pos, end.min(base + 1));
        new_pos -= 1;
      }
      i -= 1;
    }
    return (gs, base);
  }
  for i in start..base {
    if pos_of(gs[i]) == POS_PRE_M {
      return (merged(gs, i, end.min(base + 1)), base);
    }
  }
  return (gs, base);
}

// The place for the pre-base matras: the last halant before the base that
// does not belong to a matra and that no ZWJ follows, or `start`. In Tamil
// and Malayalam, the glyph before the base.
function pre_matra_target(p: IndicRules, gs: Glyph[], start: i32, end: i32, base: i32): i32 {
  let at = if base == end { base - 2 } else { base - 1 };
  if no_half_forms(p) {
    return at;
  }
  while true {
    at = last_mover(gs, start, at);
    if !is_one_of(gs[at], cat_bit(CAT_H)) || pos_of(gs[at]) == POS_PRE_M {
      return start;
    }
    if !(at + 1 < end && cat_of(gs[at + 1]) == CAT_ZWJ && at > start) {
      return at;
    }
    at -= 1;
  }
}

// Whether the script has no half forms or explicit viramas: what half forms
// there are Chillus or ligated viramas, which a matra goes after.
function no_half_forms(p: IndicRules): bool {
  return p.config.script == "taml" || p.config.script == "mlym";
}

// The last matra or halant from `at` back to `start`, or `start`.
function last_mover(gs: Glyph[], start: i32, at0: i32): i32 {
  let at = at0;
  while at > start && !is_one_of(gs[at], cat_bit(CAT_M) | cat_bit(CAT_MPST) | cat_bit(CAT_H)) {
    at -= 1;
  }
  return at;
}

// Where the reph at `start` goes, by the reph position of the script: after
// the first halant between it and the base, or after the main consonant,
// or before the post-base forms, or else at the end of the syllable before
// the syllable modifiers.
function reph_target(p: IndicRules, gs: Glyph[], start: i32, end: i32, base: i32): i32 {
  let rp = p.config.reph_pos;
  let after = after_halant(gs, start, base);
  if after >= 0 {
    return after;
  }
  if rp == REPH_AFTER_MAIN || rp == REPH_AFTER_SUB {
    let to = base;
    while to + 1 < end && before_reph(pos_of(gs[to + 1]), rp) {
      to += 1;
    }
    if to < end {
      return to;
    }
  }
  return reph_end(gs, start, end, base);
}

// The index after the first halant between `start` and the base, and after
// a joiner that follows it, or -1.
function after_halant(gs: Glyph[], start: i32, base: i32): i32 {
  let to = start + 1;
  while to < base && !is_one_of(gs[to], cat_bit(CAT_H)) {
    to += 1;
  }
  if to >= base {
    return -1;
  }
  return if to + 1 < base && is_one_of(gs[to + 1], joiner_bits()) { to + 1 } else { to };
}

// Whether a reph of the position `rp` goes after a glyph at `pos`.
function before_reph(pos: i32, rp: i32): bool {
  if rp == REPH_AFTER_MAIN {
    return pos <= POS_AFTER_MAIN;
  }
  return pos != POS_POST_C && pos != POS_AFTER_POST && pos != POS_SMVD;
}

// The place for a reph at the end of the syllable: before the syllable
// modifiers, and before a halant after a matra.
function reph_end(gs: Glyph[], start: i32, end: i32, base: i32): i32 {
  let to = end - 1;
  while to > start && pos_of(gs[to]) == POS_SMVD {
    to -= 1;
  }
  if !is_one_of(gs[to], cat_bit(CAT_H)) {
    return to;
  }
  let i = base + 1;
  while i < to {
    if in_set(gs[i], cat_bit(CAT_M) | cat_bit(CAT_MPST)) {
      to -= 1;
    }
    i += 1;
  }
  return to;
}

// `gs` with the pre-base-reordering consonant that pref formed moved
// before the base, after the last halant or matra before it. In Tamil and
// Malayalam it goes just before the base.
function pref_moved(p: IndicRules, gs: Glyph[], start: i32, end: i32, base: i32): Glyph[] {
  for i in base + 1..end {
    if (gs[i].mask & PREF) == 0 {
      continue;
    }
    if !ligated_alone(gs[i]) {
      return gs;
    }
    let new_pos = if no_half_forms(p) { base } else { last_mover_before(gs, start, base) };
    if new_pos > start && is_one_of(gs[new_pos - 1], cat_bit(CAT_H)) && new_pos < end && is_one_of(gs[new_pos], joiner_bits()) {
      new_pos += 1;
    }
    return moved(merged(gs, new_pos, i + 1), i, new_pos);
  }
  return gs;
}

// The index after the last matra or halant before `base`, or `start`.
function last_mover_before(gs: Glyph[], start: i32, base: i32): i32 {
  let at = base;
  while at > start && !is_one_of(gs[at - 1], cat_bit(CAT_M) | cat_bit(CAT_MPST) | cat_bit(CAT_H)) {
    at -= 1;
  }
  return at;
}

// Whether the character `cp` is of a general category that HarfBuzz counts
// as part of a word: a letter, a mark, a format character, a private use
// character, a surrogate or an unassigned code point.
function letter_like(cp: i32): bool {
  let c = cp as char;
  if c.is_letter() || c.is_mark() {
    return true;
  }
  if cp < 0x80 {
    return false;
  }
  for name in ["Cf", "Co", "Cs", "Cn"] {
    if let Some(ranges) = unicode.property_ranges(name) {
      let k = 0;
      while k + 1 < ranges.len() {
        if cp >= ranges[k] && cp <= ranges[k + 1] {
          return true;
        }
        k += 2;
      }
    }
  }
  return false;
}
```

### `khmer`

Khmer (`khmr`) takes the Khmer kind of HarfBuzz. The table of `scripts/gen-indic-table.py` gives each Khmer character its Khmer category. A vowel sign takes the category of its side: `VPre`, `VAbv`, `VBlw` or `VPst`. The split vowels, such as U+17C0, split into U+17C1 and themselves.

1. The stages `rvrn` and the features of the direction apply. Then the text splits into syllables with the Khmer grammar of HarfBuzz: consonant syllables and broken clusters. Each other character is a syllable alone.
2. A broken cluster gets a dotted circle at its start, when the font has one.
3. In each syllable, the glyphs after the first get the masks of `blwf`, `abvf` and `pstf`. A coeng and a Ro move to the start of the syllable and get the mask of `pref`. When the font has `cfar`, the glyphs after them get its mask. A pre-base vowel moves to the start too. The clusters join as HarfBuzz joins them.
4. The features `locl`, `ccmp`, `pref`, `blwf`, `abvf`, `pstf` and `cfar` apply in one stage, each in one syllable.
5. The features `pres`, `abvs`, `blws`, `psts`, `rlig`, `calt`, `clig` and `rclt` apply in one stage. The GPOS features follow. A mark keeps its advance.

```fern
<<khmer>>=
// The Khmer categories of the table.
const CAT_VABV: i32 = 21;

const CAT_VBLW: i32 = 22;

const CAT_VPRE: i32 = 23;

const CAT_VPST: i32 = 24;

const CAT_ROBATIC: i32 = 25;

const CAT_XGROUP: i32 = 26;

const CAT_YGROUP: i32 = 27;

// The end and the type of the Khmer syllable that starts at `i`.
function khmer_syllable_from(cats: i32[], i: i32): (i32, i32) {
  let at = [i];
  let ends = [khmer_consonant_syllable(cats, at), khmer_broken_cluster(cats, at)];
  let kinds = [0, SYL_BROKEN];
  let best = i;
  let kind = SYL_OTHER;
  for k in 0..ends.len() {
    let e = ends[k];
    if e.len() > 0 && e[e.len() - 1] > best {
      best = e[e.len() - 1];
      kind = kinds[k];
    }
  }
  return if best == i { (i + 1, SYL_OTHER) } else { (best, kind) };
}

// c = C | Ra | V
function khmer_c_bits(): i64 {
  return cat_bit(CAT_C) | cat_bit(CAT_RA) | cat_bit(CAT_V);
}

// cn = c ((ZWJ | ZWNJ)? Robatic)?
function khmer_cn(cats: i32[], xs: i32[]): i32[] {
  let c = step(cats, xs, khmer_c_bits());
  return either(c, step(cats, optional(cats, c, joiner_bits()), cat_bit(CAT_ROBATIC)));
}

// xgroup = (joiner* Xgroup)*
function xgroup(cats: i32[], xs: i32[]): i32[] {
  let all = xs;
  let next = xs;
  while next.len() > 0 {
    next = step(cats, any_of(cats, next, joiner_bits()), cat_bit(CAT_XGROUP));
    all = either(all, next);
  }
  return all;
}

// matra_group = VPre? xgroup VBlw? xgroup (joiner? VAbv)? xgroup VPst?
function khmer_matras(cats: i32[], xs: i32[]): i32[] {
  let a = xgroup(cats, optional(cats, xs, cat_bit(CAT_VPRE)));
  let b = xgroup(cats, optional(cats, a, cat_bit(CAT_VBLW)));
  let c = xgroup(cats, either(b, step(cats, optional(cats, b, joiner_bits()), cat_bit(CAT_VABV))));
  return optional(cats, c, cat_bit(CAT_VPST));
}

// syllable_tail = xgroup matra_group xgroup (H c)? ygroup
function khmer_tail(cats: i32[], xs: i32[]): i32[] {
  let a = xgroup(cats, khmer_matras(cats, xgroup(cats, xs)));
  let b = either(a, step(cats, step(cats, a, cat_bit(CAT_H)), khmer_c_bits()));
  return any_of(cats, b, cat_bit(CAT_YGROUP));
}

// broken_cluster = Robatic? (H cn)* (H | syllable_tail)
function khmer_broken_cluster(cats: i32[], xs: i32[]): i32[] {
  let all = optional(cats, xs, cat_bit(CAT_ROBATIC));
  let next = all;
  while next.len() > 0 {
    next = khmer_cn(cats, step(cats, next, cat_bit(CAT_H)));
    all = either(all, next);
  }
  return either(step(cats, all, cat_bit(CAT_H)), khmer_tail(cats, all));
}

// consonant_syllable = (cn | PLACEHOLDER | DOTTEDCIRCLE) broken_cluster
function khmer_consonant_syllable(cats: i32[], xs: i32[]): i32[] {
  let held = step(cats, xs, cat_bit(CAT_PLACEHOLDER) | cat_bit(CAT_DOTTEDCIRCLE));
  return khmer_broken_cluster(cats, either(khmer_cn(cats, xs), held));
}

// The glyphs of the Khmer text `text` in the font `f`.
function khmer_shaped(shaper: Shaper, text: string): truetype.Run {
  let f = shaper.font;
  let cs = normalized(f, characters(text), syllabic_normalizer("khmr", true));
  let vars: i32[] = [];
  let masks: i32[] = [];
  for c in cs.cps {
    vars = vars.append(indic.properties(c as i32) | c as i32 << CP_SHIFT);
    masks = masks.append(GLOBAL);
  }
  let r = with_syllables(started(shaper, run_of_chars(f, cs, masks, vars, shaper.marks)), "khmer");
  r = run_of_glyphs(r, khmer_reordered(f, glyphs_of(r)));
  return placed(shaper, staged(shaper, without_syllables(staged(shaper, r, 2)), 3));
}

// The features of each stage of the Khmer shaper.
function khmer_features(): Feature[][] {
  let per = truetype.PER_SYLLABLE;
  let manual = truetype.MANUAL_ZWNJ | truetype.MANUAL_ZWJ;
  let basic = [feature("locl", GLOBAL, per), feature("ccmp", GLOBAL, per), feature("pref", PREF, per | manual), feature("blwf", BLWF, per | manual), feature("abvf", ABVF, per | manual), feature("pstf", PSTF, per | manual), feature("cfar", CFAR, per | manual)];
  let last = features_of(["pres", "abvs", "blws", "psts"], manual).concat(features_of(["rlig", "calt", "clig", "rclt"], 0));
  return first_features(false).append(basic).append(last);
}

// `r` with no syllables.
function without_syllables(r: truetype.Run): truetype.Run {
  return truetype.Run { ...r, props: r.props.map((p: i32): i32 => p & (1 << truetype.SYLLABLE_SHIFT) - 1) };
}

// The glyphs `gs` with a dotted circle at the start of each broken cluster,
// and each syllable reordered.
function khmer_reordered(f: truetype.Font, gs0: Glyph[]): Glyph[] {
  let gs = with_dotted_circles(f, gs0, SYL_BROKEN, INDIC_CIRCLE, -1);
  let cfar = f.has_feature("khmr", "cfar");
  let start = 0;
  while start < gs.len() {
    let end = syllable_end(gs, start);
    let kind = syllable_of(gs[start]) & 15;
    if kind == 0 || kind == SYL_BROKEN {
      gs = khmer_syllable(gs, start, end, cfar);
    }
    start = end;
  }
  return gs;
}

// The syllable from `start` to `end` of `gs` with its masks, and with a
// coeng and a Ro, and a pre-base vowel, moved to its start.
function khmer_syllable(gs0: Glyph[], start: i32, end: i32, cfar: bool): Glyph[] {
  let gs = gs0;
  for i in start + 1..end {
    gs = with_mask(gs, i, BLWF | ABVF | PSTF);
  }
  let coengs = 0;
  for i in start + 1..end {
    let c = cat_of(gs[i]);
    if c == CAT_H && coengs <= 2 && i + 1 < end {
      coengs += 1;
      if cat_of(gs[i + 1]) == CAT_RA {
        gs = coeng_ro_moved(gs, start, end, i, cfar);
        coengs = 2;
      }
    } else if c == CAT_VPRE {
      gs = moved(merged(gs, start, i + 1), i, start);
    }
  }
  return gs;
}

// `gs` with the coeng at `i` and the Ro after it moved to `start`, with the
// mask of pref, and the glyphs after them to `end` with the mask of cfar
// when `cfar`.
function coeng_ro_moved(gs0: Glyph[], start: i32, end: i32, i: i32, cfar: bool): Glyph[] {
  let gs = with_mask(with_mask(gs0, i, PREF), i + 1, PREF);
  gs = moved(moved(merged(gs, start, i + 2), i, start), i + 1, start + 1);
  if cfar {
    for j in i + 2..end {
      gs = with_mask(gs, j, CFAR);
    }
  }
  return gs;
}
```

### `myanmar`

Myanmar takes the Myanmar kind of HarfBuzz when the GSUB table of the font has the tag `mym2`. It takes it too when the table has no script that HarfBuzz takes for Myanmar. With the old tag `mymr`, `DFLT` or `latn` it takes the default kind. `shape` takes the tag `mymr` for Myanmar.

1. The stages `rvrn` and the features of the direction apply. Then the text splits into syllables with the Myanmar grammar of HarfBuzz. The features `locl` and `ccmp` apply in each syllable.
2. A broken cluster gets a dotted circle at its start, when the font has one.
3. The base of a syllable is its first consonant after a kinzi, a Ra, an asat and a virama at its start. Each character takes a position: the kinzi after the main consonant, the medial Ra and the characters before the base before it, and a pre-base vowel before them all. The characters then go in a stable sort by position, and the clusters join as HarfBuzz joins them. A sequence of pre-base vowels keeps the order of the text.
4. The features `rphf`, `pref`, `blwf` and `pstf` apply one at a time, each in one syllable.
5. The features `pres`, `abvs`, `blws`, `psts`, `rlig`, `calt`, `clig`, `liga` and `rclt` apply in one stage. Each mark then has no advance, before the GPOS features apply.

```fern
<<myanmar>>=
// The Myanmar categories of the table. HarfBuzz gives the categories IV, DB
// and GB the numbers of V, N and PLACEHOLDER.
const CAT_AS: i32 = 28;

const CAT_MH: i32 = 29;

const CAT_MR: i32 = 30;

const CAT_MW: i32 = 31;

const CAT_MY: i32 = 32;

const CAT_PT: i32 = 33;

const CAT_VS: i32 = 34;

const CAT_ML: i32 = 35;

// The GSUB and the GPOS tags of the Myanmar shaper for the font `f`, or
// None when HarfBuzz takes the default shaper.
function myanmar_tags(f: truetype.Font): Option[(string, string)] {
  let old = f.has_script("mymr", false) || f.has_script("DFLT", false) || !f.has_script("dflt", false) && f.has_script("latn", false);
  if !f.has_script("mym2", false) && old {
    return None;
  }
  return Some(("mym2", if f.has_script("mym2", true) { "mym2" } else { "mymr" }));
}

// The end and the type of the Myanmar syllable that starts at `i`. A lone
// joiner or SMPst is a syllable of no type.
function myanmar_syllable_from(cats: i32[], i: i32): (i32, i32) {
  let at = [i];
  let best = i;
  let kind = SYL_OTHER;
  let syllable = myanmar_consonant_syllable(cats, at);
  if syllable.len() > 0 && syllable[syllable.len() - 1] > best {
    best = syllable[syllable.len() - 1];
    kind = 0;
  }
  if best == i && ((joiner_bits() | cat_bit(CAT_SMPST)) >> cats[i] as i64 & 1i64) != 0i64 {
    best = i + 1;
  }
  let broken = myanmar_broken_cluster(cats, at);
  if broken.len() > 0 && broken[broken.len() - 1] > best {
    best = broken[broken.len() - 1];
    kind = SYL_BROKEN;
  }
  return if best == i { (i + 1, SYL_OTHER) } else { (best, kind) };
}

// The positions after any count of the rule `rule` from the positions `xs`.
function repeated(cats: i32[], xs: i32[], rule: (i32[], i32[]) => i32[]): i32[] {
  let all = xs;
  let next = xs;
  while next.len() > 0 {
    next = rule(cats, next);
    all = either(all, next);
  }
  return all;
}

// (DB As?)?
function dot_below(cats: i32[], xs: i32[]): i32[] {
  return either(xs, optional(cats, step(cats, xs, cat_bit(CAT_N)), cat_bit(CAT_AS)));
}

// medial_group = MY? As? MR? ((MW MH? ML? | MH ML? | ML) As?)?
function medial_group(cats: i32[], xs: i32[]): i32[] {
  let a = optional(cats, optional(cats, optional(cats, xs, cat_bit(CAT_MY)), cat_bit(CAT_AS)), cat_bit(CAT_MR));
  let mw = optional(cats, optional(cats, step(cats, a, cat_bit(CAT_MW)), cat_bit(CAT_MH)), cat_bit(CAT_ML));
  let mh = optional(cats, step(cats, a, cat_bit(CAT_MH)), cat_bit(CAT_ML));
  let medials = either(either(mw, mh), step(cats, a, cat_bit(CAT_ML)));
  return either(a, optional(cats, medials, cat_bit(CAT_AS)));
}

// main_vowel_group = (VPre VS?)* VAbv* VBlw* A* (DB As?)?
function main_vowels(cats: i32[], xs: i32[]): i32[] {
  let pre = repeated(cats, xs, (cs: i32[], ys: i32[]): i32[] => optional(cs, step(cs, ys, cat_bit(CAT_VPRE)), cat_bit(CAT_VS)));
  return dot_below(cats, any_of(cats, any_of(cats, any_of(cats, pre, cat_bit(CAT_VABV)), cat_bit(CAT_VBLW)), cat_bit(CAT_A)));
}

// post_vowel_group = VPst MH? ML? As* VAbv* A* (DB As?)?
function post_vowels(cats: i32[], xs: i32[]): i32[] {
  let a = optional(cats, optional(cats, step(cats, xs, cat_bit(CAT_VPST)), cat_bit(CAT_MH)), cat_bit(CAT_ML));
  return dot_below(cats, any_of(cats, any_of(cats, any_of(cats, a, cat_bit(CAT_AS)), cat_bit(CAT_VABV)), cat_bit(CAT_A)));
}

// tone_group = sm | PT A* DB? As?
function tone_group(cats: i32[], xs: i32[]): i32[] {
  let pt = optional(cats, optional(cats, any_of(cats, step(cats, xs, cat_bit(CAT_PT)), cat_bit(CAT_A)), cat_bit(CAT_N)), cat_bit(CAT_AS));
  return either(step(cats, xs, sm_bits()), pt);
}

// complex_syllable_tail = As* medial_group main_vowel_group post_vowel_group* tone_group* j?
function myanmar_complex_tail(cats: i32[], xs: i32[]): i32[] {
  let a = main_vowels(cats, medial_group(cats, any_of(cats, xs, cat_bit(CAT_AS))));
  let tones = repeated(cats, repeated(cats, a, post_vowels), tone_group);
  return optional(cats, tones, joiner_bits());
}

// The bits of the consonants of the grammar: c | IV.
function myanmar_c_bits(): i64 {
  return cat_bit(CAT_C) | cat_bit(CAT_RA) | cat_bit(CAT_V);
}

// syllable_tail = (H (c | IV) VS?)* (H | complex_syllable_tail)
function myanmar_tail(cats: i32[], xs: i32[]): i32[] {
  let all = repeated(cats, xs, (cs: i32[], ys: i32[]): i32[] => optional(cs, step(cs, step(cs, ys, cat_bit(CAT_H)), myanmar_c_bits()), cat_bit(CAT_VS)));
  return either(step(cats, all, cat_bit(CAT_H)), myanmar_complex_tail(cats, all));
}

// k = Ra As H
function kinzi(cats: i32[], xs: i32[]): i32[] {
  return step(cats, step(cats, step(cats, xs, cat_bit(CAT_RA)), cat_bit(CAT_AS)), cat_bit(CAT_H));
}

// consonant_syllable = (k | CS)? (c | IV | GB | DOTTEDCIRCLE) VS? syllable_tail
function myanmar_consonant_syllable(cats: i32[], xs: i32[]): i32[] {
  let a = either(xs, either(kinzi(cats, xs), step(cats, xs, cat_bit(CAT_CS))));
  let held = myanmar_c_bits() | cat_bit(CAT_PLACEHOLDER) | cat_bit(CAT_DOTTEDCIRCLE);
  return myanmar_tail(cats, optional(cats, step(cats, a, held), cat_bit(CAT_VS)));
}

// broken_cluster = k? VS? syllable_tail
function myanmar_broken_cluster(cats: i32[], xs: i32[]): i32[] {
  return myanmar_tail(cats, optional(cats, either(xs, kinzi(cats, xs)), cat_bit(CAT_VS)));
}

// The glyphs of the Myanmar text `text` in the font `f`, with the lookups
// of the scripts `gsub` and `gpos`.
function myanmar_shaped(shaper: Shaper, text: string): truetype.Run {
  let f = shaper.font;
  let cs = normalized(f, characters(text), syllabic_normalizer("mym2", false));
  let vars: i32[] = [];
  let masks: i32[] = [];
  for c in cs.cps {
    vars = vars.append(indic.properties(c as i32) | c as i32 << CP_SHIFT);
    masks = masks.append(GLOBAL);
  }
  let r = with_syllables(started(shaper, run_of_chars(f, cs, masks, vars, shaper.marks)), "myanmar");
  r = staged(shaper, r, 2);
  r = run_of_glyphs(r, myanmar_reordered(f, glyphs_of(r)));
  let last = shaper.stages.len() - 1;
  for k in 3..last {
    r = staged(shaper, r, k);
  }
  return placed(shaper, staged(shaper, without_syllables(r), last));
}

// The features of each stage of the Myanmar shaper.
function myanmar_features(): Feature[][] {
  let per = truetype.PER_SYLLABLE;
  let zwj = truetype.MANUAL_ZWJ;
  let out = first_features(false).append(features_of(["locl", "ccmp"], per));
  for tag in ["rphf", "pref", "blwf", "pstf"] {
    out = out.append([feature(tag, GLOBAL, per | zwj)]);
  }
  return out.append(features_of(["pres", "abvs", "blws", "psts"], zwj).concat(features_of(LAST_FEATURES, 0)));
}

// The glyphs `gs` with a dotted circle at the start of each broken cluster,
// and each syllable reordered.
function myanmar_reordered(f: truetype.Font, gs0: Glyph[]): Glyph[] {
  let gs = with_dotted_circles(f, gs0, SYL_BROKEN, INDIC_CIRCLE, -1);
  let start = 0;
  while start < gs.len() {
    let end = syllable_end(gs, start);
    let kind = syllable_of(gs[start]) & 15;
    if kind == 0 || kind == SYL_BROKEN {
      gs = myanmar_left_flipped(sorted_merged(myanmar_positioned(gs, start, end), start, end), start, end);
    }
    start = end;
  }
  return gs;
}

// The consonants of the Myanmar shaper: C, CS, Ra, IV, GB and the dotted
// circle.
function myanmar_consonant_bits(): i64 {
  return cat_bit(CAT_C) | cat_bit(CAT_CS) | cat_bit(CAT_RA) | cat_bit(CAT_V) | cat_bit(CAT_PLACEHOLDER) | cat_bit(CAT_DOTTEDCIRCLE);
}

// The base of the syllable from `start` to `end` of `gs`, and whether the
// syllable starts with a kinzi.
function myanmar_base(gs: Glyph[], start: i32, end: i32): (i32, bool) {
  let kinzi = start + 3 <= end && cat_of(gs[start]) == CAT_RA && cat_of(gs[start + 1]) == CAT_AS && cat_of(gs[start + 2]) == CAT_H;
  for i in if kinzi { start + 3 } else { start }..end {
    if is_one_of(gs[i], myanmar_consonant_bits()) {
      return (i, kinzi);
    }
  }
  return (start, kinzi);
}

// `gs` with the position of each glyph of the syllable from `start` to
// `end`, as HarfBuzz gives them.
function myanmar_positioned(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let (base, kinzi) = myanmar_base(gs0, start, end);
  let gs = gs0;
  let i = start;
  while i < start + (if kinzi { 3 } else { 0 }) {
    gs = gs.with(i, with_pos(gs[i], POS_AFTER_MAIN));
    i += 1;
  }
  while i < base {
    gs = gs.with(i, with_pos(gs[i], POS_PRE_C));
    i += 1;
  }
  if i < end {
    gs = gs.with(i, with_pos(gs[i], POS_BASE_C));
    i += 1;
  }
  let pos = POS_AFTER_MAIN;
  while i < end {
    let (next, at) = myanmar_position(cat_of(gs[i]), pos, pos_of(gs[i - 1]));
    pos = next;
    gs = gs.with(i, with_pos(gs[i], at));
    i += 1;
  }
  return gs;
}

// The position state after a glyph of the category `c` after the base, and
// the position of the glyph, from the state `pos` and the position `prev`
// of the glyph before it.
function myanmar_position(c: i32, pos: i32, prev: i32): (i32, i32) {
  if c == CAT_MR {
    return (pos, POS_PRE_C);
  }
  if c == CAT_VPRE {
    return (pos, POS_PRE_M);
  }
  if c == CAT_VS {
    return (pos, prev);
  }
  if pos == POS_AFTER_MAIN && c == CAT_VBLW {
    return (POS_BELOW_C, POS_BELOW_C);
  }
  if pos == POS_BELOW_C && c == CAT_A {
    return (pos, POS_BEFORE_SUB);
  }
  if pos == POS_BELOW_C && c != CAT_VBLW {
    return (POS_AFTER_SUB, POS_AFTER_SUB);
  }
  return (pos, pos);
}

// `gs` with the glyphs from `start` to `end` in a stable sort by position.
// The clusters join over each glyph that moves, as the sort of HarfBuzz
// joins them.
function sorted_merged(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = gs0;
  for i in start + 1..end {
    let j = i;
    while j > start && pos_of(gs[j - 1]) > pos_of(gs[i]) {
      j -= 1;
    }
    if j < i {
      gs = moved(merged(gs, j, i + 1), i, j);
    }
  }
  return gs;
}

// `gs` with the pre-base vowels of the syllable from `start` to `end` in
// the other order, each with the variation selectors after it.
function myanmar_left_flipped(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let first = end;
  let last = end;
  for i in start..end {
    if pos_of(gs0[i]) == POS_PRE_M {
      first = if first == end { i } else { first };
      last = i;
    }
  }
  if first >= last {
    return gs0;
  }
  let gs = reversed(gs0, first, last + 1);
  let i = first;
  for j in first..last + 1 {
    if cat_of(gs[j]) == CAT_VPRE {
      gs = reversed(gs, i, j + 1);
      i = j + 1;
    }
  }
  return gs;
}
```

### `use`

The Universal Shaping Engine of HarfBuzz shapes about ninety scripts. Among them are Sinhala (`sinh`), Javanese (`java`), Balinese (`bali`), Tibetan (`tibt`) and Mongolian (`mong`). A font with the third Indic tag of its script, such as `dev3`, takes it for an Indic script. The table of `scripts/gen-use-table.py` gives each character its category.

1. The vowel constraints apply, as in the Indic scripts. The stages `rvrn` and the features of the direction apply.
2. The text splits into syllables with the grammar of HarfBuzz. The grammar does not see a character of the category CGJ, or a ZWNJ before a mark. Such a character joins the syllable before it.
3. The first glyphs of each syllable get the mask of `rphf`: the repha, or up to three glyphs. In a script that joins, each letter gets its joining form, as in Arabic. In each other script, each syllable gets the form `isol`, `init`, `medi` or `fina` of its place among the syllables.
4. `locl`, `ccmp`, `nukt` and `akhn` apply in each syllable. Then `rphf` applies, and a glyph that it changed becomes a repha. Then `pref` applies, and a glyph that it changed becomes a pre-base vowel. Then `rkrf`, `abvf`, `blwf`, `half`, `pstf`, `vatu` and `cjct` apply, in each syllable.
5. A broken cluster gets a dotted circle, after its repha. A repha moves before the first post-base glyph, or to the end. A pre-base vowel moves to the start of the syllable, or after the last halant before it.
6. The joining forms apply, then `abvs`, `blws`, `haln`, `pres`, `psts`, `rlig`, `calt`, `clig`, `liga` and `rclt`. Each mark then has no advance, before the GPOS features apply.

```fern
<<use>>=
// The categories of the Universal Shaping Engine, as
// hb-ot-shaper-use-machine.rl numbers them.
const U_O: i32 = 0;

const U_B: i32 = 1;

const U_N: i32 = 4;

const U_GB: i32 = 5;

const U_CGJ: i32 = 6;

const U_SUB: i32 = 11;

const U_H: i32 = 12;

const U_HN: i32 = 13;

const U_ZWNJ: i32 = 14;

const U_R: i32 = 18;

const U_VPRE: i32 = 22;

const U_VMPRE: i32 = 23;

const U_FABV: i32 = 24;

const U_FBLW: i32 = 25;

const U_FPST: i32 = 26;

const U_MABV: i32 = 27;

const U_MBLW: i32 = 28;

const U_MPST: i32 = 29;

const U_MPRE: i32 = 30;

const U_CMABV: i32 = 31;

const U_CMBLW: i32 = 32;

const U_VABV: i32 = 33;

const U_VBLW: i32 = 34;

const U_VPST: i32 = 35;

const U_VMABV: i32 = 37;

const U_VMBLW: i32 = 38;

const U_VMPST: i32 = 39;

const U_SMABV: i32 = 41;

const U_SMBLW: i32 = 42;

const U_CS: i32 = 43;

const U_IS: i32 = 44;

const U_FMABV: i32 = 45;

const U_FMBLW: i32 = 46;

const U_FMPST: i32 = 47;

const U_SK: i32 = 48;

const U_G: i32 = 49;

const U_J: i32 = 50;

const U_SB: i32 = 51;

const U_SE: i32 = 52;

const U_HVM: i32 = 53;

const U_HM: i32 = 54;

const U_HR: i32 = 55;

const U_RK: i32 = 56;

// The types of the syllables of the Universal Shaping Engine.
const USE_VIRAMA: i32 = 0;

const USE_SAKOT: i32 = 1;

const USE_STANDARD: i32 = 2;

const USE_NUMBER_JOINER: i32 = 3;

const USE_NUMERAL: i32 = 4;

const USE_SYMBOL: i32 = 5;

const USE_HIEROGLYPH: i32 = 6;

const USE_BROKEN: i32 = 7;

const USE_NON: i32 = 8;

// The OpenType tags of the scripts that HarfBuzz gives the Universal
// Shaping Engine.
const USE_SCRIPTS: string[] = ["tibt", "mong", "sinh", "buhd", "hano", "tglg", "tagb", "limb", "tale", "bugi", "khar", "sylo", "tfng", "bali", "nko ", "phag", "cham", "kali", "lepc", "rjng", "saur", "sund", "egyp", "java", "kthi", "mtei", "lana", "tavt", "batk", "brah", "mand", "cakm", "plrd", "shrd", "takr", "dupl", "gran", "khoj", "sind", "mahj", "mani", "modi", "hmng", "phlp", "sidd", "tirh", "ahom", "mult", "adlm", "bhks", "marc", "newa", "gonm", "soyo", "zanb", "dogr", "gong", "rohg", "maka", "medf", "sogo", "sogd", "elym", "nand", "hmnp", "wcho", "chrs", "diak", "kits", "yezi", "cpmn", "ougr", "tnsa", "toto", "vith", "kawi", "nagm", "gara", "gukh", "krai", "onao", "sunu", "todr", "tutg", "berf", "sidt", "tayo", "tols", "jurc", "pcun", "seal"];

// The scripts of the Universal Shaping Engine that join as Arabic joins.
const USE_JOINING: string[] = ["adlm", "chrs", "rohg", "mand", "mani", "mong", "nko ", "ougr", "phag", "phlp", "sogd"];

// The scripts of the Universal Shaping Engine that go from right to left.
const USE_RTL: string[] = ["adlm", "chrs", "elym", "gara", "rohg", "khar", "mand", "mani", "nko ", "sogo", "ougr", "phlp", "sidt", "sogd", "yezi"];

// The third Indic tag of each Indic script, which sends a font to the
// Universal Shaping Engine.
const INDIC_USE_TAGS: string[] = ["deva", "dev3", "beng", "bng3", "guru", "gur3", "gujr", "gjr3", "orya", "ory3", "taml", "tml3", "telu", "tel3", "knda", "knd3", "mlym", "mlm3"];

// Whether `xs` holds `s`.
function has_tag(xs: string[], s: string): bool {
  for x in xs {
    if x == s {
      return true;
    }
  }
  return false;
}

// The GSUB and the GPOS tags of the Universal Shaping Engine for the
// script `script` in the font `f`, or None when another shaper takes it.
// As in HarfBuzz, a font whose GSUB table has only `DFLT` or `latn` for the
// script takes the default shaper.
function use_tags(f: truetype.Font, script: string): Option[(string, string)] {
  if has_tag(USE_SCRIPTS, script) {
    let other = f.has_script("DFLT", false) || !f.has_script("dflt", false) && f.has_script("latn", false);
    return if !f.has_script(script, false) && other { None } else { Some((script, script)) };
  }
  return indic_use_tags(f, script);
}

// The GSUB and the GPOS tags of the Universal Shaping Engine for the Indic
// script `script`, when the font `f` has its third tag, or None.
function indic_use_tags(f: truetype.Font, script: string): Option[(string, string)] {
  let k = 0;
  while k < INDIC_USE_TAGS.len() && INDIC_USE_TAGS[k] != script {
    k += 2;
  }
  if k == INDIC_USE_TAGS.len() || !f.has_script(INDIC_USE_TAGS[k + 1], false) {
    return None;
  }
  let third = INDIC_USE_TAGS[k + 1];
  let second = if let Some(c) = indic_config(script) { c.tag } else { script };
  let gpos = if f.has_script(third, true) { third } else if f.has_script(second, true) { second } else { script };
  return Some((third, gpos));
}

// The glyphs of the text `text` of the script `script` in the font `f`,
// with the lookups of the scripts `gsub` and `gpos`.
function use_shaped(shaper: Shaper, text: string): truetype.Run {
  let f = shaper.font;
  let script = shaper.script;
  let joining = has_tag(USE_JOINING, script);
  let chars = vowel_constrained(characters(text), script);
  let cs = normalized(f, if shaper.placing.rtl { mirrored(f, chars) } else { chars }, syllabic_normalizer(script, true));
  let vars: i32[] = [];
  for c in cs.cps {
    vars = vars.append(universal.category(c as i32) | c as i32 << CP_SHIFT);
  }
  let masks = if joining { use_joining_masks(cs, script) } else { cs.masks };
  let r = started(shaper, run_of_chars(f, cs, masks, vars, shaper.marks));
  r = use_masked(f, with_use_syllables(r), shaper.gsub, joining);
  r = use_substituted(shaper, r);
  r = run_of_glyphs(r, use_reordered(f, glyphs_of(r)));
  return placed(shaper, staged(shaper, staged(shaper, without_syllables(r), 6), 7));
}

// The features of each stage of the USE: the two first stages, those of
// `use_substituted`, that of the joining forms, and the last one.
function use_features(rtl: bool): Feature[][] {
  let per = truetype.PER_SYLLABLE;
  let zwj = truetype.MANUAL_ZWJ;
  let before = [features_of(["locl", "ccmp", "nukt"], per).append(feature("akhn", GLOBAL, per | zwj)), [feature("rphf", RPHF, per | zwj)], [feature("pref", GLOBAL, per | zwj)], features_of(["rkrf", "abvf", "blwf", "half", "pstf", "vatu", "cjct"], per | zwj)];
  let forms = [feature("isol", ISOL, 0), feature("init", INIT, 0), feature("medi", MEDI, 0), feature("fina", FINA, 0)];
  let last = features_of(["abvs", "blws", "haln", "pres", "psts"], zwj).concat(features_of(LAST_FEATURES, 0));
  return first_features(rtl).concat(before).append(forms).append(last);
}

// The masks of `cs` with the joining form of each letter. In Mongolian, a
// free variation selector takes the form of the character before it.
function use_joining_masks(cs: Chars, script: string): i32[] {
  let masks = masks_of(cs, true);
  if script != "mong" {
    return masks;
  }
  let shapes = ISOL | FINA | MEDI | INIT;
  for i in 1..cs.cps.len() {
    let n = cs.cps[i] as i32;
    if n >= 0x180B && n <= 0x180D || n == 0x180F {
      masks = masks.with(i, masks[i] & ~shapes | masks[i - 1] & shapes);
    }
  }
  return masks;
}

// `r` after the lookups of the GSUB features of the USE before its
// reordering: those of each syllable, then rphf, which records a repha, then
// pref, which records a pre-base vowel, then the features of the
// orthographic units.
function use_substituted(shaper: Shaper, r0: truetype.Run): truetype.Run {
  let r = staged(shaper, substitutions_cleared(staged(shaper, r0, 2)), 3);
  r = if shaper.font.has_feature(shaper.gsub, "rphf") { recorded(r, U_R, RPHF) } else { r };
  r = staged(shaper, substitutions_cleared(r), 4);
  return staged(shaper, recorded(r, U_VPRE, GLOBAL), 5);
}

// `r` with no glyph marked as substituted.
function substitutions_cleared(r: truetype.Run): truetype.Run {
  return truetype.Run { ...r, props: r.props.map((p: i32): i32 => p & ~truetype.SUBSTITUTED) };
}

// `r` with the first substituted glyph of each syllable of the category
// `cat`. Only the glyphs at the start of the syllable with a bit of `mask`
// count.
function recorded(r: truetype.Run, cat: i32, mask: i32): truetype.Run {
  let vars = r.vars;
  let i = 0;
  while i < vars.len() {
    let s = r.props[i] >> truetype.SYLLABLE_SHIFT;
    let end = i;
    while end < vars.len() && r.props[end] >> truetype.SYLLABLE_SHIFT == s {
      end += 1;
    }
    let k = i;
    while k < end && (r.masks[k] & mask) != 0 && (r.props[k] & truetype.SUBSTITUTED) == 0 {
      k += 1;
    }
    if k < end && (r.masks[k] & mask) != 0 {
      vars = vars.with(k, vars[k] & ~CAT_MASK | cat);
    }
    i = end;
  }
  return truetype.Run { ...r, vars: vars };
}

// `r` with the syllable of each glyph in its properties, by the grammar of
// the Universal Shaping Engine. The grammar does not see a glyph of the
// category CGJ, or a ZWNJ before a mark, and such a glyph joins the
// syllable before it.
function with_use_syllables(r: truetype.Run): truetype.Run {
  let n = r.vars.len();
  let kept: i32[] = [];
  let cats: i32[] = [];
  for i in 0..n {
    if use_seen(r.vars, i) {
      kept = kept.append(i);
      cats = cats.append(r.vars[i] & CAT_MASK);
    }
  }
  let props = r.props;
  let serial = 1;
  let k = 0;
  while k < cats.len() {
    let (end, kind) = use_syllable_from(cats, k);
    let to = if end < kept.len() { kept[end] } else { n };
    for i in kept[k]..to {
      props = props.with(i, props[i] & (1 << truetype.SYLLABLE_SHIFT) - 1 | (serial << 4 | kind) << truetype.SYLLABLE_SHIFT);
    }
    serial += 1;
    k = end;
  }
  return truetype.Run { ...r, props: props };
}

// Whether the grammar sees the glyph at `i`, of the shaper values `vars`.
function use_seen(vars: i32[], i: i32): bool {
  let cat = vars[i] & CAT_MASK;
  if cat == U_CGJ {
    return false;
  }
  if cat != U_ZWNJ {
    return true;
  }
  for j in i + 1..vars.len() {
    if (vars[j] & CAT_MASK) != U_CGJ {
      return !((vars[j] >> CP_SHIFT) as char).is_mark();
    }
  }
  return true;
}

// The end and the type of the syllable that starts at `i` of `cats`.
function use_syllable_from(cats: i32[], i: i32): (i32, i32) {
  let at = [i];
  let ends = [use_virama_cluster(cats, at), use_sakot_cluster(cats, at), use_standard_cluster(cats, at), use_nj_cluster(cats, at), use_numeral_cluster(cats, at), use_symbol_cluster(cats, at), use_hieroglyph_cluster(cats, at)];
  let kinds = [USE_VIRAMA, USE_SAKOT, USE_STANDARD, USE_NUMBER_JOINER, USE_NUMERAL, USE_SYMBOL, USE_HIEROGLYPH];
  let best = i;
  let kind = USE_NON;
  for k in 0..ends.len() {
    let e = optional(cats, ends[k], cat_bit(U_ZWNJ));
    if e.len() > 0 && e[e.len() - 1] > best {
      best = e[e.len() - 1];
      kind = kinds[k];
    }
  }
  if best == i && cats[i] == U_FMPST {
    return (i + 1, USE_NON);
  }
  let broken = optional(cats, use_broken_cluster(cats, at), cat_bit(U_ZWNJ));
  if broken.len() > 0 && broken[broken.len() - 1] > best {
    return (broken[broken.len() - 1], USE_BROKEN);
  }
  return if best == i { (i + 1, USE_NON) } else { (best, kind) };
}

// h = H | HVM | IS | Sk
function use_h_bits(): i64 {
  return cat_bit(U_H) | cat_bit(U_HVM) | cat_bit(U_IS) | cat_bit(U_SK);
}

// The positions after any count of each category of `cats_in_order`, one
// category after the other.
function any_each(cats: i32[], xs: i32[], cats_in_order: i32[]): i32[] {
  let out = xs;
  for c in cats_in_order {
    out = any_of(cats, out, cat_bit(c));
  }
  return out;
}

// The positions after at most one of each category of `cats_in_order`, one
// category after the other.
function optional_each(cats: i32[], xs: i32[], cats_in_order: i32[]): i32[] {
  let out = xs;
  for c in cats_in_order {
    out = optional(cats, out, cat_bit(c));
  }
  return out;
}

// consonant_modifiers = CMAbv* CMBlw* ((h B | SUB) CMAbv* CMBlw*)*
function consonant_modifiers(cats: i32[], xs: i32[]): i32[] {
  let first = any_each(cats, xs, [U_CMABV, U_CMBLW]);
  return repeated(cats, first, (cs: i32[], ys: i32[]): i32[] => any_each(cs, either(step(cs, step(cs, ys, use_h_bits()), cat_bit(U_B)), step(cs, ys, cat_bit(U_SUB))), [U_CMABV, U_CMBLW]));
}

// complex_syllable_middle = consonant_modifiers medial_consonants
// dependent_vowels vowel_modifiers (Sk B)*
function syllable_middle(cats: i32[], xs: i32[]): i32[] {
  let medials = optional_each(cats, consonant_modifiers(cats, xs), [U_MPRE, U_MABV, U_MBLW, U_MPST]);
  let vowels = either(any_each(cats, medials, [U_VPRE, U_VABV, U_VBLW, U_VPST]), step(cats, medials, cat_bit(U_H)));
  let modifiers = any_each(cats, optional(cats, vowels, cat_bit(U_HVM)), [U_VMPRE, U_VMABV, U_VMBLW, U_VMPST]);
  return repeated(cats, modifiers, (cs: i32[], ys: i32[]): i32[] => step(cs, step(cs, ys, cat_bit(U_SK)), cat_bit(U_B)));
}

// complex_syllable_tail = complex_syllable_middle final_consonants final_modifiers
function syllable_tail_use(cats: i32[], xs: i32[]): i32[] {
  let finals = any_each(cats, syllable_middle(cats, xs), [U_FABV, U_FBLW, U_FPST]);
  return either(any_each(cats, finals, [U_FMABV, U_FMBLW]), optional(cats, finals, cat_bit(U_FMPST)));
}

// complex_syllable_start = (R | CS)? (B | GB)
function syllable_start(cats: i32[], xs: i32[]): i32[] {
  return step(cats, optional(cats, xs, cat_bit(U_R) | cat_bit(U_CS)), cat_bit(U_B) | cat_bit(U_GB));
}

// virama_terminated_cluster_tail = consonant_modifiers (IS | RK)
function virama_tail(cats: i32[], xs: i32[]): i32[] {
  return step(cats, consonant_modifiers(cats, xs), cat_bit(U_IS) | cat_bit(U_RK));
}

// sakot_terminated_cluster_tail = complex_syllable_middle Sk
function sakot_tail(cats: i32[], xs: i32[]): i32[] {
  return step(cats, syllable_middle(cats, xs), cat_bit(U_SK));
}

// symbol_cluster_tail = SMAbv+ SMBlw* | SMBlw+
function symbol_tail(cats: i32[], xs: i32[]): i32[] {
  let above = any_of(cats, step(cats, xs, cat_bit(U_SMABV)), cat_bit(U_SMABV));
  return either(any_of(cats, above, cat_bit(U_SMBLW)), any_of(cats, step(cats, xs, cat_bit(U_SMBLW)), cat_bit(U_SMBLW)));
}

// (HN N)*
function number_pairs(cats: i32[], xs: i32[]): i32[] {
  return repeated(cats, xs, (cs: i32[], ys: i32[]): i32[] => step(cs, step(cs, ys, cat_bit(U_HN)), cat_bit(U_N)));
}

// tail = complex_syllable_tail | sakot_terminated_cluster_tail | symbol_cluster_tail | virama_terminated_cluster_tail
function any_tail(cats: i32[], xs: i32[]): i32[] {
  return either(either(syllable_tail_use(cats, xs), sakot_tail(cats, xs)), either(symbol_tail(cats, xs), virama_tail(cats, xs)));
}

function use_virama_cluster(cats: i32[], xs: i32[]): i32[] {
  return virama_tail(cats, syllable_start(cats, xs));
}

function use_sakot_cluster(cats: i32[], xs: i32[]): i32[] {
  return sakot_tail(cats, syllable_start(cats, xs));
}

function use_standard_cluster(cats: i32[], xs: i32[]): i32[] {
  return syllable_tail_use(cats, syllable_start(cats, xs));
}

// number_joiner_terminated_cluster = N (HN N)* HN
function use_nj_cluster(cats: i32[], xs: i32[]): i32[] {
  return step(cats, number_pairs(cats, step(cats, xs, cat_bit(U_N))), cat_bit(U_HN));
}

// numeral_cluster = N ((HN N)+)?
function use_numeral_cluster(cats: i32[], xs: i32[]): i32[] {
  return number_pairs(cats, step(cats, xs, cat_bit(U_N)));
}

// symbol_cluster = (O | GB | SB) tail?
function use_symbol_cluster(cats: i32[], xs: i32[]): i32[] {
  let a = step(cats, xs, cat_bit(U_O) | cat_bit(U_GB) | cat_bit(U_SB));
  return either(a, any_tail(cats, a));
}

// G HR? HM? SE*
function hieroglyph(cats: i32[], xs: i32[]): i32[] {
  return any_of(cats, optional_each(cats, step(cats, xs, cat_bit(U_G)), [U_HR, U_HM]), cat_bit(U_SE));
}

// hieroglyph_cluster = SB* G HR? HM? SE* (J SB* (G HR? HM? SE*)?)*
function use_hieroglyph_cluster(cats: i32[], xs: i32[]): i32[] {
  let first = hieroglyph(cats, any_of(cats, xs, cat_bit(U_SB)));
  return repeated(cats, first, (cs: i32[], ys: i32[]): i32[] => {
    let a = any_of(cs, step(cs, ys, cat_bit(U_J)), cat_bit(U_SB));
    return either(a, hieroglyph(cs, a));
  });
}

// broken_cluster = R? (tail | number_joiner_terminated_cluster_tail | numeral_cluster_tail)
function use_broken_cluster(cats: i32[], xs: i32[]): i32[] {
  let a = optional(cats, xs, cat_bit(U_R));
  let numbers = number_pairs(cats, a);
  let nj = step(cats, numbers, cat_bit(U_HN));
  let numeral = number_pairs(cats, step(cats, step(cats, a, cat_bit(U_HN)), cat_bit(U_N)));
  return either(any_tail(cats, a), either(nj, numeral));
}

// `r` with the mask of rphf on the start of each syllable when the font has
// rphf, and the topographical forms of the syllables in a script that does
// not join.
function use_masked(f: truetype.Font, r: truetype.Run, gsub: string, joining: bool): truetype.Run {
  let masks = r.masks;
  let starts = syllable_starts(r);
  if f.has_feature(gsub, "rphf") {
    for k in 0..starts.len() - 1 {
      let (start, end) = (starts[k], starts[k + 1]);
      let limit = if (r.vars[start] & CAT_MASK) == U_R { 1 } else { (end - start).min(3) };
      for i in start..start + limit {
        masks = masks.with(i, masks[i] | RPHF);
      }
    }
  }
  return truetype.Run { ...r, masks: if joining { masks } else { topographical(f, r, masks, gsub, starts) } };
}

// The start of each syllable of `r`, and its end.
function syllable_starts(r: truetype.Run): i32[] {
  let out: i32[] = [];
  for i in 0..r.props.len() {
    if i == 0 || r.props[i] >> truetype.SYLLABLE_SHIFT != r.props[i - 1] >> truetype.SYLLABLE_SHIFT {
      out = out.append(i);
    }
  }
  return out.append(r.props.len());
}

// `masks` with the form of each syllable of `r` from `starts`: isolated,
// initial, medial or final among the syllables that join, as HarfBuzz gives
// them. A form that the font does not have gets no mask.
function topographical(f: truetype.Font, r: truetype.Run, masks0: i32[], gsub: string, starts: i32[]): i32[] {
  let have = form_bits(f, gsub);
  let all = have[0] | have[1] | have[2] | have[3];
  if all == 0 {
    return masks0;
  }
  let masks = masks0;
  let last = -1;
  let last_start = 0;
  for k in 0..starts.len() - 1 {
    let (start, end) = (starts[k], starts[k + 1]);
    let kind = r.props[start] >> truetype.SYLLABLE_SHIFT & 15;
    if kind == USE_HIEROGLYPH || kind == USE_NON {
      last = -1;
    } else {
      let join = last == 3 || last == 0;
      if join {
        last = if last == 3 { 2 } else { 1 };
        masks = with_form(masks, last_start, start, all, have[last]);
      }
      last = if join { 3 } else { 0 };
      masks = with_form(masks, start, end, all, have[last]);
    }
    last_start = start;
  }
  return masks;
}

// The mask of each of the forms isol, init, medi and fina, or 0 for a form
// that the font `f` does not have.
function form_bits(f: truetype.Font, gsub: string): i32[] {
  let bits = [ISOL, INIT, MEDI, FINA];
  let tags = ["isol", "init", "medi", "fina"];
  let have: i32[] = [];
  for k in 0..4 {
    have = have.append(if f.has_feature(gsub, tags[k]) { bits[k] } else { 0 });
  }
  return have;
}

// `masks` with the bits of `all` from `start` to `end` changed to `form`.
function with_form(masks0: i32[], start: i32, end: i32, all: i32, form: i32): i32[] {
  let masks = masks0;
  for i in start..end {
    masks = masks.with(i, masks[i] & ~all | form);
  }
  return masks;
}

// The glyphs `gs` with a dotted circle at the start of each broken cluster,
// and the repha and the pre-base glyphs of each syllable moved.
function use_reordered(f: truetype.Font, gs0: Glyph[]): Glyph[] {
  let gs = with_dotted_circles(f, gs0, USE_BROKEN, U_B, U_R);
  let start = 0;
  while start < gs.len() {
    let end = syllable_end(gs, start);
    let kind = syllable_of(gs[start]) & 15;
    if kind == USE_VIRAMA || kind == USE_SAKOT || kind == USE_STANDARD || kind == USE_SYMBOL || kind == USE_BROKEN {
      gs = use_pre_bases_moved(use_repha_moved(gs, start, end), start, end);
    }
    start = end;
  }
  return gs;
}

// Whether `g` is a halant of the USE that did not ligate.
function use_halant(g: Glyph): bool {
  return is_one_of(g, cat_bit(U_H) | cat_bit(U_HVM) | cat_bit(U_IS));
}

// The categories of the post-base glyphs, before which a repha goes.
function post_base_bits(): i64 {
  let out = 0i64;
  for c in [U_FABV, U_FBLW, U_FPST, U_FMABV, U_FMBLW, U_FMPST, U_MABV, U_MBLW, U_MPST, U_MPRE, U_VABV, U_VBLW, U_VPST, U_VPRE, U_VMABV, U_VMBLW, U_VMPST, U_VMPRE] {
    out |= cat_bit(c);
  }
  return out;
}

// `gs` with the repha at the start of the syllable from `start` to `end`
// moved before the first post-base glyph, or to the end.
function use_repha_moved(gs: Glyph[], start: i32, end: i32): Glyph[] {
  if cat_of(gs[start]) != U_R || end - start <= 1 {
    return gs;
  }
  let post = post_base_bits();
  for i in start + 1..end {
    let before = in_set(gs[i], post) || use_halant(gs[i]);
    if before || i == end - 1 {
      let to = if before { i - 1 } else { i };
      return moved(merged(gs, start, to + 1), start, to);
    }
  }
  return gs;
}

// `gs` with each pre-base vowel and pre-base vowel modifier of the syllable
// from `start` to `end` moved to its start, or after the last halant
// before it. Only the first part of a multiple substitution moves.
function use_pre_bases_moved(gs0: Glyph[], start: i32, end: i32): Glyph[] {
  let gs = gs0;
  let j = start;
  for i in start..end {
    if use_halant(gs[i]) {
      j = i + 1;
    } else if in_set(gs[i], cat_bit(U_VPRE) | cat_bit(U_VMPRE)) && truetype.lig_part(gs[i].lig) == 0 && j < i {
      gs = moved(merged(gs, j, i + 1), i, j);
    }
  }
  return gs;
}
```

### `hangul`

Hangul (`hang`) takes the Hangul kind of HarfBuzz. Before the normalization, each syllable of jamo composes into its Unicode syllable when the font has its glyph. Else it splits into its jamo, and they get the masks of `ljmo`, `vjmo` and `tjmo`.

A tone mark after a syllable moves before it, unless the glyph of the tone mark has no advance. A tone mark with no syllable gets a dotted circle. The normalization keeps each character that has a glyph, and composes nothing. The stages are those of the default kind, with `ljmo`, `vjmo` and `tjmo`, and `calt` does not apply to the jamo. A mark keeps its advance.

```fern
<<hangul>>=
// The jamo and the syllables of Hangul that compose, as
// hb-ot-shaper-hangul.cc gives them.
const L_BASE: i32 = 0x1100;

const V_BASE: i32 = 0x1161;

const T_BASE: i32 = 0x11A7;

const S_BASE: i32 = 0xAC00;

const N_COUNT: i32 = 588;

const T_COUNT: i32 = 28;

// The ranges of the leading, the vowel and the trailing jamo.
const L_JAMO: i32[] = [0x1100, 0x115F, 0xA960, 0xA97C];

const V_JAMO: i32[] = [0x1160, 0x11A7, 0xD7B0, 0xD7C6];

const T_JAMO: i32[] = [0x11A8, 0x11FF, 0xD7CB, 0xD7FB];

// Whether `u` is a jamo.
function is_jamo(u: i32): bool {
  return in_ranges(u, L_JAMO) || in_ranges(u, V_JAMO) || in_ranges(u, T_JAMO);
}

// Whether the leading jamo `l`, the vowel jamo `v` and the trailing jamo
// `t`, or 0, compose into a syllable of Unicode.
function jamo_compose(l: i32, v: i32, t: i32): bool {
  let t_ok = t == 0 || t > T_BASE && t < T_BASE + T_COUNT;
  return l >= L_BASE && l < L_BASE + 19 && v >= V_BASE && v < V_BASE + 21 && t_ok;
}

// Whether the glyph of `u` in the font `f` has no advance.
function zero_width(f: truetype.Font, u: i32): bool {
  let g = f.glyph(u);
  return g != 0 && f.advance(g) == 0;
}

// The glyphs of the Hangul text `text` in the font `f`.
function hangul_shaped(shaper: Shaper, text: string): truetype.Run {
  let f = shaper.font;
  let n = Normalizer { script: "hang", indic: false, forms: false, splits_all: false, marks_stay: false, none: true };
  let chars = hangul_preprocessed(f, characters(text));
  let cs = normalized(f, if shaper.verticals { with_vertical_forms(f, chars) } else { chars }, n);
  let masks: i32[] = [];
  for i in 0..cs.cps.len() {
    masks = masks.append(cs.masks[i] | (if is_jamo(cs.cps[i] as i32) { 0 } else { CALT }));
  }
  return placed(shaper, started(shaper, run_of_chars(f, cs, masks, [], shaper.marks)));
}

// The features of each stage of the Hangul shaper. The jamo take their
// features in the stage of the direction.
function hangul_features(): Feature[][] {
  let jamo = [feature("ljmo", LJMO, 0), feature("vjmo", VJMO, 0), feature("tjmo", TJMO, 0)];
  let all = features_of(["ccmp", "locl", "rlig", "clig", "liga", "rclt"], 0);
  return [[feature("rvrn", GLOBAL, 0)], direction_features(false).concat(jamo).concat(all).append(feature("calt", CALT, 0))];
}

// `cs` with each syllable of jamo composed when the font `f` has its glyph,
// or else split into its jamo with their masks, and each tone mark before
// its syllable, as HarfBuzz does.
function hangul_preprocessed(f: truetype.Font, cs: Chars): Chars {
  let all = cs;
  let pos = 0;
  let start = 0;
  let end = 0;
  while pos < all.cps.len() {
    if in_ranges(all.cps[pos] as i32, [0x302E, 0x302F]) {
      let (next, at) = tone_placed(f, all, pos, start, end);
      all = next;
      pos = at;
      start = pos;
      end = pos;
      continue;
    }
    start = pos;
    let (next, at, last) = hangul_syllable(f, all, pos);
    all = next;
    pos = at;
    end = last;
  }
  return all;
}

// `all` with the tone mark at `pos` moved before the syllable from `start`
// to `end` before it, or with a dotted circle when it has no syllable, and
// the place after it.
function tone_placed(f: truetype.Font, all: Chars, pos: i32, start: i32, end: i32): (Chars, i32) {
  let u = all.cps[pos] as i32;
  if start < end && end == pos {
    if zero_width(f, u) {
      return (all, pos + 1);
    }
    return (char_moved(Chars { ...all, clusters: truetype.merged_clusters(all.clusters, start, end + 1) }, end, start), pos + 1);
  }
  if f.glyph(0x25CC) == 0 {
    return (all, pos + 1);
  }
  let shown = if zero_width(f, u) { [0x25CC, u] } else { [u, 0x25CC] };
  return (replaced(all, pos, 1, [u as char, u as char], shown), pos + 2);
}

// `all` with the syllable at `pos` composed or split, the place after it,
// and the end of the syllable, or `pos` when no syllable starts there.
function hangul_syllable(f: truetype.Font, all: Chars, pos: i32): (Chars, i32, i32) {
  let u = all.cps[pos] as i32;
  if in_ranges(u, L_JAMO) && pos + 1 < all.cps.len() && in_ranges(all.cps[pos + 1] as i32, V_JAMO) {
    return jamo_syllable(f, all, pos);
  }
  if u >= S_BASE && u < S_BASE + 19 * N_COUNT {
    return syllable_split(f, all, pos);
  }
  return (all, pos + 1, pos);
}

// `all` with the leading and the vowel jamo at `pos`, and a trailing jamo
// after them, composed, or else with their masks.
function jamo_syllable(f: truetype.Font, all: Chars, pos: i32): (Chars, i32, i32) {
  let l = all.cps[pos] as i32;
  let v = all.cps[pos + 1] as i32;
  let t = if pos + 2 < all.cps.len() && in_ranges(all.cps[pos + 2] as i32, T_JAMO) { all.cps[pos + 2] as i32 } else { 0 };
  let k = if t != 0 { 3 } else { 2 };
  if jamo_compose(l, v, t) {
    let s = S_BASE + (l - L_BASE) * N_COUNT + (v - V_BASE) * T_COUNT + (if t != 0 { t - T_BASE } else { 0 });
    if f.glyph(s) != 0 {
      return (replaced(all, pos, k, [s as char], [s]), pos + 1, pos + 1);
    }
  }
  return (jamo_masked(all, pos, k), pos + k, pos + k);
}

// `all` with the masks of ljmo, vjmo and tjmo on the `k` jamo at `pos`,
// and their clusters joined.
function jamo_masked(all: Chars, pos: i32, k: i32): Chars {
  let bits = [LJMO, VJMO, TJMO];
  let masks = all.masks;
  for j in 0..k {
    masks = masks.with(pos + j, masks[pos + j] | bits[j]);
  }
  return Chars { ...all, masks: masks, clusters: truetype.merged_clusters(all.clusters, pos, pos + k) };
}

// `all` with the syllable of Unicode at `pos` and a trailing jamo after it
// composed, or the syllable split into its jamo when the font `f` does not
// have it or a trailing jamo that does not compose follows it.
function syllable_split(f: truetype.Font, all: Chars, pos: i32): (Chars, i32, i32) {
  if let Some(done) = lv_t_composed(f, all, pos) {
    return done;
  }
  let s = all.cps[pos] as i32;
  let has = f.glyph(s) != 0;
  let parts = jamo_of(s);
  if split_wanted(all, pos, has) && parts.all((c: i32): bool => f.glyph(c) != 0) {
    let k = parts.len() + (if has && parts.len() == 2 { 1 } else { 0 });
    let out = replaced(all, pos, 1, parts.map((c: i32): char => c as char), parts);
    return (jamo_masked(out, pos, k), pos + k, pos + k);
  }
  return (all, pos + 1, if has { pos + 1 } else { pos });
}

// `all` with the syllable of Unicode with no trailing jamo at `pos` and
// the trailing jamo after it composed, when the font `f` has the result.
function lv_t_composed(f: truetype.Font, all: Chars, pos: i32): Option[(Chars, i32, i32)] {
  let s = all.cps[pos] as i32;
  let next = if pos + 1 < all.cps.len() { all.cps[pos + 1] as i32 } else { 0 };
  let with_t = s + next - T_BASE;
  if (s - S_BASE) % T_COUNT != 0 || next <= T_BASE || next >= T_BASE + T_COUNT || f.glyph(with_t) == 0 {
    return None;
  }
  return Some((replaced(all, pos, 2, [with_t as char], [with_t]), pos + 1, pos + 1));
}

// Whether the syllable of Unicode at `pos` of `all` splits: when the font
// does not have it, by `has`, or a trailing jamo follows a syllable with
// none.
function split_wanted(all: Chars, pos: i32, has: bool): bool {
  let t = (all.cps[pos] as i32 - S_BASE) % T_COUNT;
  return !has || t == 0 && pos + 1 < all.cps.len() && in_ranges(all.cps[pos + 1] as i32, T_JAMO);
}

// The jamo of the syllable of Unicode `s`.
function jamo_of(s: i32): i32[] {
  let t = (s - S_BASE) % T_COUNT;
  let parts = [L_BASE + (s - S_BASE) / N_COUNT, V_BASE + (s - S_BASE) % N_COUNT / T_COUNT];
  return if t != 0 { parts.append(T_BASE + t) } else { parts };
}

// `all` with the `k` characters at `pos` replaced by the characters `cps`,
// which show the glyphs of `shown`. The new characters take the cluster,
// the mask and the Unicode properties of the first one, after the clusters
// of the `k` join.
function replaced(all0: Chars, pos: i32, k: i32, cps: char[], shown: i32[]): Chars {
  let all = Chars { ...all0, clusters: truetype.merged_clusters(all0.clusters, pos, pos + k) };
  let out = no_chars();
  for j in 0..pos {
    out = with_char(out, all, j);
  }
  for m in 0..cps.len() {
    out = with_copied_char(out, all, pos, cps[m]);
    out = Chars { ...out, shown: out.shown.with(out.shown.len() - 1, shown[m]) };
  }
  for j in pos + k..all.cps.len() {
    out = with_char(out, all, j);
  }
  return out;
}
```

### `positions`

Each glyph takes its advance from the font. Then the GPOS lookups apply, when the font has a GPOS table for the script. Then the default, the Arabic, the Hebrew and the Hangul shapers apply the `kern` table of the font. They do not apply it when the GPOS table has the feature `kern` for the script. The section `kern table` of `std/truetype` tells how.

A mark has no advance after the lookups. The Myanmar kind and the Universal Shaping Engine zero the marks before the lookups. The Indic, the Khmer and the Hangul shapers do not zero them. A mark is a glyph of the GDEF class 3, or in a font with no glyph classes a character of the general category Mn.

In a font with no GPOS table, a mark of a left-to-right run also moves back by its advance. Thus it stays on its base. A default ignorable glyph has no advance and no offset.

Then each glyph that a lookup attached takes an offset of the glyph that it attaches to: a mark takes the x offset, and the glyph of a cursive join the y offset. The mark took the y offset when it attached. A mark also takes the advances between the two glyphs, so that its offset is from its own pen. A right-to-left run does this from its last glyph.

In a font with no GPOS table, the shapers that apply the `kern` table also place the marks as HarfBuzz places them. A base and the marks after it make a cluster. Each mark of a combining class other than 0 goes on the box of the ink of its base, from `truetype.extents`, by its class: above or below, at the left, at the center or at the right. Marks of the same class stack, with a gap of 1/16 of the em.

HarfBuzz first changes the classes of some marks of Hebrew, Arabic, Thai, Lao and Tibetan, so that they tell where the mark goes. A mark on a ligature goes on its part of the ligature.

Last, each default ignorable glyph becomes the glyph of the space.

```fern
<<positions>>=
// The most glyphs in a chain of attachments.
const MAX_CHAIN: i32 = 64;

// How a shaper of HarfBuzz zeroes the advances of the marks: not, before
// the GPOS lookups, or after them.
const ZERO_NONE: i32 = 0;

const ZERO_EARLY: i32 = 1;

const ZERO_LATE: i32 = 2;

// How the glyphs of a run take their positions, as the positioning of
// HarfBuzz gives them. With `gpos`, the GPOS lookups apply, and with `kern`
// the kern table. `zeroing` tells when the marks lose their advance, and
// with `shift` they also move back by it. With `bases`, the marks go on
// their bases by the boxes of the glyphs, and `marks` has the ranges of Mn.
// `rtl` is the direction of the run, and with `down` the run is a vertical
// line.
struct Placing { gpos: bool, kern: bool, zeroing: i32, shift: bool, bases: bool, rtl: bool, down: bool, marks: i32[] }

// The positioning of `shaper` for `script` in the font `f`, with the GPOS
// lookups of the script `gpos`. Only the default shaper and the Hangul
// shaper apply the kern table, when the GPOS table does not apply or has no
// feature `kern`. They also put the marks on their bases in a font with no
// GPOS table, but not in Thai and Lao. With `down`, the kern table does not
// apply, and the run does not go from right to left.
function placing_of(f: truetype.Font, kind: Kind, script: string, gpos: string, down: bool): Placing {
  let (zero, fallback) = zeroing_of(kind, script);
  let positioned = is_positioned(f, script);
  let kern = !down && fallback && f.has_kern_table() && !(positioned && f.has_position_feature(gpos, "kern"));
  let adjust = !positioned && !(kern && f.has_cross_kern());
  let rtl = !down && rtl(script);
  return Placing { gpos: positioned, kern: kern, zeroing: if kern && f.has_kern_machine() { ZERO_NONE } else { zero }, shift: adjust && !rtl, bases: adjust && fallback, rtl: rtl, down: down, marks: if adjust && fallback { nonspacing_marks() } else { [] } };
}

// Whether the GPOS table of `f` applies to `script`. In Hebrew, it applies
// only when it has the script.
function is_positioned(f: truetype.Font, script: string): bool {
  return f.gpos >= 0 && (script != "hebr" || f.has_script("hebr", true));
}

// When the marks lose their advance with `shaper`, and whether it applies the
// kern table and puts the marks on their bases.
function zeroing_of(kind: Kind, script: string): (i32, bool) {
  return match kind {
    Default => (ZERO_LATE, script != "thai" && script != "lao "),
    Hangul => (ZERO_NONE, true),
    Khmer => (ZERO_NONE, false),
    Indic(_) => (ZERO_NONE, false),
    Myanmar => (ZERO_EARLY, false),
    Universal => (ZERO_EARLY, false),
  };
}

// `r` with the positions of its glyphs.
function placed(shaper: Shaper, r0: truetype.Run): truetype.Run {
  let f = shaper.font;
  let p = shaper.placing;
  let r = with_space_widths(f, if p.down { f.with_vertical_advances(r0) } else { f.with_advances(r0, p.rtl) });
  r = if p.zeroing == ZERO_EARLY { marks_zeroed(f, r, p.shift) } else { r };
  r = if p.gpos { apply_lookups(f, r, shaper.positioning, true) } else { r };
  r = if p.kern { f.with_kern_table(r) } else { r };
  r = finished(if p.zeroing == ZERO_LATE { marks_zeroed(f, r, p.shift) } else { r });
  return hidden(f, if p.bases { fallback_placed(f, r, p.shift, p.marks) } else { r });
}

// `r` with no advance and no offset for each default ignorable glyph, and
// each attachment added to the offsets of its glyph.
function finished(r: truetype.Run): truetype.Run {
  let p = r.pos;
  for i in 0..r.glyphs.len() {
    if truetype.is_ignorable(r.props[i]) {
      let dx = if p.down { p.dx } else { p.dx.with(i, 0) };
      p = truetype.Positions { ...p, advances: p.advances.with(i, 0), dx: dx, dy: p.dy.with(i, 0) };
    }
  }
  let n = r.glyphs.len();
  let rtl = p.rtl;
  for k in 0..if p.chain.any((c: i32): bool => c != 0) { n } else { 0 } {
    let i = if rtl { n - 1 - k } else { k };
    if p.chain[i] != 0 {
      p = propagated(p, i, MAX_CHAIN);
    }
  }
  return truetype.Run { ...r, pos: p };
}

// `r` with no advance for each mark, of the class 3. With `shift`, a mark
// also moves back by its advance.
function marks_zeroed(f: truetype.Font, r: truetype.Run, shift: bool): truetype.Run {
  let p = r.pos;
  let (gs, classes) = (r.glyphs, f.classes);
  for i in 0..gs.len() {
    let g = gs[i];
    if g >= 0 && g < classes.len() && classes[g] != 3u8 {
      continue;
    }
    if f.class_at(r, i) == 3 {
      p = zeroed(p, i, shift);
    }
  }
  return truetype.Run { ...r, pos: p };
}

// `p` with no advance for the glyph at `i`. With `shift`, the glyph also
// moves back by its advance.
function zeroed(own p: truetype.Positions, i: i32, shift: bool): truetype.Positions {
  let back = if shift { p.advances[i] } else { 0 };
  let advances = p.advances.with(i, 0);
  if p.down {
    return truetype.Positions { ...p, advances: advances, dy: p.dy.with(i, p.dy[i] + back) };
  }
  return truetype.Positions { ...p, advances: advances, dx: p.dx.with(i, p.dx[i] - back) };
}

// The classes that the fallback positioning of HarfBuzz gives the marks of
// Hebrew, Arabic, Thai, Lao and Tibetan: pairs of the class that sorts a
// mark and the class that places it.
const PLACING_CLASSES: i32[] = [22, 220, 15, 220, 16, 220, 17, 220, 23, 220, 18, 220, 19, 220, 20, 220, 21, 220, 24, 220, 25, 220, 13, 214, 10, 232, 11, 228, 14, 228, 26, 230, 28, 230, 29, 230, 31, 230, 32, 230, 27, 230, 34, 230, 35, 230, 36, 230, 30, 220, 33, 220, 3, 222, 107, 232, 118, 220, 122, 230, 129, 220, 132, 230, 131, 220];

// The marks of Thai and Lao of the combining class 0 that the fallback
// positioning places: pairs of a code point and its class.
const THAI_PLACING: i32[] = [0xE31, 232, 0xE34, 232, 0xE35, 232, 0xE36, 232, 0xE37, 232, 0xE47, 232, 0xE4C, 232, 0xE4D, 232, 0xE4E, 232, 0xEB1, 230, 0xEB4, 230, 0xEB5, 230, 0xEB6, 230, 0xEB7, 230, 0xEBB, 230, 0xECC, 230, 0xECD, 230, 0xEBC, 220];

// The combining classes of the fallback positioning.
const CLASS_ATTACHED_BELOW_LEFT: i32 = 200;

const CLASS_ATTACHED_BELOW: i32 = 202;

const CLASS_ATTACHED_ABOVE: i32 = 214;

const CLASS_ATTACHED_ABOVE_RIGHT: i32 = 216;

const CLASS_BELOW_LEFT: i32 = 218;

const CLASS_BELOW: i32 = 220;

const CLASS_BELOW_RIGHT: i32 = 222;

const CLASS_ABOVE_LEFT: i32 = 228;

const CLASS_ABOVE: i32 = 230;

const CLASS_ABOVE_RIGHT: i32 = 232;

const CLASS_DOUBLE_BELOW: i32 = 233;

const CLASS_DOUBLE_ABOVE: i32 = 234;

// The class by which the fallback positioning places the glyph at `i` of
// `r`, as HarfBuzz gives it: 0 for a glyph that is not a mark, and the sort
// class of a mark, which some marks of the general category Mn change.
// `mn` holds the ranges of Mn.
function placing_class(r: truetype.Run, i: i32, mn: i32[]): i32 {
  if !is_mark_at(r, i, mn) {
    return 0;
  }
  let c = char_at(r, i);
  let k = sort_class(c);
  let n = c as i32;
  if k >= 200 || !nonspacing_at(r, i, mn) {
    return k;
  }
  if n >> 8 == 0xE && k == 0 {
    return pair_value(THAI_PLACING, n, 0);
  }
  if n == 0xE3A {
    return CLASS_BELOW_RIGHT;
  }
  return pair_value(PLACING_CLASSES, k, k);
}

// The value after the key `key` in the pairs `pairs`, or `none`.
function pair_value(pairs: i32[], key: i32, none: i32): i32 {
  let k = 0;
  while k < pairs.len() {
    if pairs[k] == key {
      return pairs[k + 1];
    }
    k += 2;
  }
  return none;
}

// The character whose Unicode properties the glyph at `i` of `r` has.
function char_at(r: truetype.Run, i: i32): char {
  return (r.vars[i] >> CP_SHIFT) as char;
}

// Whether the glyph at `i` of `r` has the general category Mn. As in
// HarfBuzz, a ligature that starts with such a character is a letter.
function nonspacing_at(r: truetype.Run, i: i32, mn: i32[]): bool {
  return in_sorted_ranges(char_at(r, i) as i32, mn) && (r.ligs[i] & 16) == 0;
}

// Whether the glyph at `i` of `r` has a general category of a mark.
function is_mark_at(r: truetype.Run, i: i32, mn: i32[]): bool {
  return nonspacing_at(r, i, mn) || char_at(r, i).is_mark() && !in_sorted_ranges(char_at(r, i) as i32, mn);
}

// `r` with the marks placed on their bases by the boxes of the ink of the
// glyphs, as the fallback positioning of HarfBuzz places them. `shift` is
// that of `marks_zeroed`, and `mn` has the ranges of Mn.
function fallback_placed(f: truetype.Font, r: truetype.Run, shift: bool, mn: i32[]): truetype.Run {
  let p = r.pos;
  let start = 0;
  for i in 1..r.glyphs.len() {
    if !is_mark_at(r, i, mn) && !passed_over(r, i) {
      p = cluster_placed(f, truetype.Run { ...r, pos: p }, start, i, shift, mn);
      start = i;
    }
  }
  return truetype.Run { ...r, pos: cluster_placed(f, truetype.Run { ...r, pos: p }, start, r.glyphs.len(), shift, mn) };
}

// Whether the fallback positioning passes over the glyph at `i`: a hidden
// or a default ignorable glyph.
function passed_over(r: truetype.Run, i: i32): bool {
  return (r.props[i] & truetype.HIDDEN) != 0 || truetype.is_ignorable(r.props[i]);
}

// The positions of `r` with the marks of the cluster from `start` to `end`
// placed on the first base of each sequence of a base and its marks.
function cluster_placed(f: truetype.Font, r: truetype.Run, start: i32, end: i32, shift: bool, mn: i32[]): truetype.Positions {
  let p = r.pos;
  if end - start < 2 {
    return p;
  }
  let i = start;
  while i < end {
    if is_mark_at(r, i, mn) {
      i += 1;
      continue;
    }
    let j = i + 1;
    while j < end && (passed_over(r, j) || is_mark_at(r, j, mn)) {
      j += 1;
    }
    p = around_base(f, truetype.Run { ...r, pos: p }, i, j, shift, mn);
    i = j;
  }
  return p;
}

// The positions of `r` with the marks from `base` to `end` placed on the
// glyph at `base`.
function around_base(f: truetype.Font, r: truetype.Run, base: i32, end: i32, shift: bool, mn: i32[]): truetype.Positions {
  let p = r.pos;
  let Some(e) = f.extents(r.glyphs[base]) else {
    return nonspacing_zeroed(r, base + 1, end, shift, mn);
  };
  let box = truetype.Extents { ...e, x_bearing: 0, y_bearing: e.y_bearing + p.dy[base], width: f.advance(r.glyphs[base]) };
  let id = truetype.lig_id(r.ligs[base]);
  let parts = truetype.lig_parts(f, r, base);
  // The way from the pen of a mark back to the pen of the base.
  let back = if p.rtl { 0 } else { p.advances[base] };
  let part_box = box;
  let last_part = -1;
  let last_class = 255;
  let cluster_box = box;
  for i in base + 1..end {
    let cc = placing_class(r, i, mn);
    if cc == 0 {
      back = if p.rtl { back - p.advances[i] } else { back + p.advances[i] };
      continue;
    }
    if parts > 1 {
      let part = part_of(r, i, id, parts);
      if part != last_part {
        last_part = part;
        last_class = 255;
        let at = if p.rtl { parts - 1 - part } else { part };
        part_box = truetype.Extents { ...box, x_bearing: box.x_bearing + at * box.width / parts, width: box.width / parts };
      }
    }
    if cc != last_class {
      last_class = cc;
      cluster_box = part_box;
    }
    let (next_box, q) = mark_placed(f, p, cluster_box, r.glyphs[i], i, cc);
    cluster_box = next_box;
    let (x, y) = if q.down { (0, back) } else { (-back, 0) };
    p = truetype.Positions { ...q, advances: q.advances.with(i, 0), dx: q.dx.with(i, q.dx[i] + x), dy: q.dy.with(i, q.dy[i] + y) };
  }
  return p;
}

// The part of the ligature, from 0, that the mark at `i` goes on: its own
// part, or the last part when it is not a part of the ligature `id` of
// `parts` parts.
function part_of(r: truetype.Run, i: i32, id: i32, parts: i32): i32 {
  let part = truetype.lig_part(r.ligs[i]) - 1;
  return if id == 0 || id != truetype.lig_id(r.ligs[i]) || part >= parts { parts - 1 } else { part };
}

// The positions of `r` with no advance for each glyph of a character of
// the general category Mn from `start` to `end`. With `shift`, such a
// glyph also moves back by its advance.
function nonspacing_zeroed(r: truetype.Run, start: i32, end: i32, shift: bool, mn: i32[]): truetype.Positions {
  let p = r.pos;
  for i in start..end {
    if nonspacing_at(r, i, mn) {
      p = zeroed(p, i, shift);
    }
  }
  return p;
}

// The box `box` after the mark `g` at `i`, of the class `cc`, goes on it,
// and `p` with the offset of the mark. A mark with no box keeps its offset.
function mark_placed(f: truetype.Font, p: truetype.Positions, box: truetype.Extents, g: i32, i: i32, cc: i32): (truetype.Extents, truetype.Positions) {
  let Some(m) = f.extents(g) else {
    return (box, p);
  };
  let gap = f.units_per_em / 16;
  let (b, dy) = mark_y(box, m, cc, gap);
  return (b, truetype.Positions { ...p, dx: p.dx.with(i, mark_x(box, m, cc, p.rtl)), dy: p.dy.with(i, dy) });
}

// The x offset of the mark with the box `m` and the class `cc` on the box
// `b`: at its center, its left or its right edge.
function mark_x(b: truetype.Extents, m: truetype.Extents, cc: i32, rtl: bool): i32 {
  if cc == CLASS_DOUBLE_BELOW || cc == CLASS_DOUBLE_ABOVE {
    return if rtl { b.x_bearing - m.width / 2 - m.x_bearing } else { b.x_bearing + b.width - m.width / 2 - m.x_bearing };
  }
  if cc == CLASS_ATTACHED_BELOW_LEFT || cc == CLASS_BELOW_LEFT || cc == CLASS_ABOVE_LEFT {
    return b.x_bearing - m.x_bearing;
  }
  if cc == CLASS_ATTACHED_ABOVE_RIGHT || cc == CLASS_BELOW_RIGHT || cc == CLASS_ABOVE_RIGHT {
    return b.x_bearing + b.width - m.width - m.x_bearing;
  }
  return b.x_bearing + (b.width - m.width) / 2 - m.x_bearing;
}

// The box `b` after the mark with the box `m` and the class `cc` goes above
// or below it, and the y offset of the mark. `gap` is the space between
// a mark and the box, for the classes that are not attached.
function mark_y(b: truetype.Extents, m: truetype.Extents, cc: i32, gap: i32): (truetype.Extents, i32) {
  let below = [CLASS_DOUBLE_BELOW, CLASS_BELOW_LEFT, CLASS_BELOW, CLASS_BELOW_RIGHT];
  let above = [CLASS_DOUBLE_ABOVE, CLASS_ABOVE_LEFT, CLASS_ABOVE, CLASS_ABOVE_RIGHT];
  if holds(below, cc) || cc == CLASS_ATTACHED_BELOW_LEFT || cc == CLASS_ATTACHED_BELOW {
    return mark_below(if holds(below, cc) { truetype.Extents { ...b, height: b.height - gap } } else { b }, m, gap);
  }
  if holds(above, cc) || cc == CLASS_ATTACHED_ABOVE || cc == CLASS_ATTACHED_ABOVE_RIGHT {
    return mark_above(if holds(above, cc) { truetype.Extents { ...b, y_bearing: b.y_bearing + gap, height: b.height - gap } } else { b }, m, gap);
  }
  return (b, 0);
}

// The box `b0` after the mark with the box `m` goes below it, and the y
// offset of the mark. A mark below does not move up.
function mark_below(b0: truetype.Extents, m: truetype.Extents, gap: i32): (truetype.Extents, i32) {
  let b = b0;
  let dy = b.y_bearing + b.height - m.y_bearing;
  if gap > 0 == dy > 0 {
    b = truetype.Extents { ...b, height: b.height - dy };
    dy = 0;
  }
  return (truetype.Extents { ...b, height: b.height + m.height }, dy);
}

// The box `b0` after the mark with the box `m` goes above it, and the y
// offset of the mark. A mark above moves down by half its offset at most.
function mark_above(b0: truetype.Extents, m: truetype.Extents, gap: i32): (truetype.Extents, i32) {
  let b = b0;
  let dy = b.y_bearing - m.y_bearing - m.height;
  if gap > 0 != dy > 0 {
    let correction = -(dy / 2);
    b = truetype.Extents { ...b, y_bearing: b.y_bearing + correction, height: b.height - correction };
    dy += correction;
  }
  return (truetype.Extents { ...b, y_bearing: b.y_bearing - m.height, height: b.height + m.height }, dy);
}

// `r` with the glyph of the space for each default ignorable glyph, or with
// no default ignorable glyphs in a font with no space.
function hidden(f: truetype.Font, r: truetype.Run): truetype.Run {
  let first = 0;
  while first < r.glyphs.len() && !truetype.is_ignorable(r.props[first]) {
    first += 1;
  }
  if first == r.glyphs.len() {
    return r;
  }
  let space = f.glyph(0x20);
  if space == 0 {
    return without_ignorables(r);
  }
  let gs = r.glyphs.with(first, space);
  for i in first + 1..gs.len() {
    if truetype.is_ignorable(r.props[i]) {
      gs = gs.with(i, space);
    }
  }
  return truetype.Run { ...r, glyphs: gs };
}

// `r` with no default ignorable glyphs. A cluster that only such a glyph
// held joins the cluster before it, or at the start, the cluster after it.
// A right-to-left run does this in visual order, from its last glyph, as
// HarfBuzz does.
function without_ignorables(r: truetype.Run): truetype.Run {
  let n = r.glyphs.len();
  let order: i32[] = [];
  for k in 0..n {
    order = order.append(if r.pos.rtl { n - 1 - k } else { k });
  }
  let cs = picked(r.clusters, order);
  let keep: i32[] = [];
  let out: i32[] = [];
  for k in 0..n {
    if !truetype.is_ignorable(r.props[order[k]]) {
      keep = keep.append(order[k]);
      out = out.append(cs[k]);
    } else if k + 1 < n && cs[k + 1] == cs[k] {
      continue;
    } else if out.len() > 0 {
      out = merged_back(out, cs[k]);
    } else {
      cs = merged_forward(cs, k);
    }
  }
  if r.pos.rtl {
    return kept(r, reversed_ints(keep), reversed_ints(out));
  }
  return kept(r, keep, out);
}

// `out` with the cluster `cl` in place of its last cluster, at its end, when
// `cl` comes before it.
function merged_back(out0: i32[], cl: i32): i32[] {
  let out = out0;
  let old = out[out.len() - 1];
  let j = out.len();
  while cl < old && j > 0 && out[j - 1] == old {
    out = out.with(j - 1, cl);
    j -= 1;
  }
  return out;
}

// `cs` with the cluster after `k` joined to the cluster at `k`.
function merged_forward(cs0: i32[], k: i32): i32[] {
  let cs = cs0;
  let old = if k + 1 < cs.len() { cs[k + 1] } else { cs[k] };
  let cl = cs[k].min(old);
  let j = k + 1;
  while j < cs.len() && cs[j] == old {
    cs = cs.with(j, cl);
    j += 1;
  }
  return cs;
}

function reversed_ints(xs: i32[]): i32[] {
  let out: i32[] = [];
  let k = xs.len();
  while k > 0 {
    k -= 1;
    out = out.append(xs[k]);
  }
  return out;
}

// The glyphs of `r` at the indices `keep`, with the clusters `clusters`.
function kept(r: truetype.Run, keep: i32[], clusters: i32[]): truetype.Run {
  let p = r.pos;
  let pos = truetype.Positions { ...p, advances: picked(p.advances, keep), dx: picked(p.dx, keep), dy: picked(p.dy, keep), chain: picked(p.chain, keep), attach: picked(p.attach, keep) };
  return truetype.Run { ...r, glyphs: picked(r.glyphs, keep), clusters: clusters, masks: picked(r.masks, keep), ligs: picked(r.ligs, keep), props: picked(r.props, keep), vars: picked(r.vars, keep), pos: pos };
}

// The items of `xs` at the indices `keep`.
function picked(xs: i32[], keep: i32[]): i32[] {
  let out: i32[] = [];
  for i in keep {
    out = out.append(xs[i]);
  }
  return out;
}

// `p` with the glyph at `i` moved by the glyph that it attaches to, after
// that glyph moves by its own attachment: a mark by the x offset and the
// advances between them, and the glyph of a cursive join by the y offset.
function propagated(own p: truetype.Positions, i: i32, depth: i32): truetype.Positions {
  let chain = p.chain[i];
  if chain == 0 {
    return p;
  }
  let out = truetype.Positions { ...p, chain: p.chain.with(i, 0) };
  let j = i + chain;
  if j < 0 || j >= p.chain.len() || depth == 0 {
    return out;
  }
  out = propagated(out, j, depth - 1);
  if out.attach[i] == 2 {
    return truetype.Positions { ...out, dy: out.dy.with(i, out.dy[i] + out.dy[j]) };
  }
  let dx = out.dx[i] + out.dx[j];
  if out.down {
    let dy = out.dy[i];
    for k in j..i {
      dy += out.advances[k];
    }
    return truetype.Positions { ...out, dx: out.dx.with(i, dx), dy: out.dy.with(i, dy) };
  }
  let (from, to, sign) = if out.rtl { (j + 1, i + 1, 1) } else { (j, i, -1) };
  for k in from..to {
    dx += sign * out.advances[k];
  }
  return truetype.Positions { ...out, dx: out.dx.with(i, dx) };
}
```

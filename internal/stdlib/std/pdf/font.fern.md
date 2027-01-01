# The fonts of PDF files

This module reads the fonts of a PDF file. A font gives the length of each code of a string, the text of each code, and the width of each glyph. `std/pdf/text` and `std/pdf/render` read their fonts with this module.

## Model

The content of a page shows *strings*. A string is a list of codes, and the font of the string gives a glyph to each code. A PDF file does not hold the text of a string directly. The module finds the characters of each code from the font: from its character map, from its encoding, or from the names of its glyphs.

`font_of(d, dict, budget)` reads the font dictionary `dict` of the document `d`. `plain()` is the font for a string with no font.

A string of a simple font has one code for each byte. `values` has the value of each code, and `width(code)` gives the width of its glyph. `encoded` has the value that the encoding alone gives to each code. A program that draws the glyphs finds a glyph from that value. `names` has the glyph name that the `Differences` array gives to each code, and `based` tells if the encoding names a base encoding. `name_point` gives the code point of a glyph name, or `UNKNOWN` for a name that is not one known code point.

`look` tells the family of a font, and whether the font is bold or italic. A program that draws text with a font of its own uses it to find a font that is almost the same.

A string of a composite font has codes of one to four bytes. `length_at(b, at)` gives the length of the code at one place of a string, and `cmap.code_of` gives the code of those bytes. `value(n, code)` gives the value of a code. `code_for(point)` gives the bytes of a code for a character. `id(n, code)` gives its *character identifier*, and `wide(id)` gives the width of the glyph of that identifier.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- A code with no known text has the value `UNKNOWN`, which is the character U+FFFD.
- A simple font gets its text from its `ToUnicode` map first. It then uses its `Differences`, and then its base encoding: `WinAnsiEncoding`, `MacRomanEncoding` or `StandardEncoding`. A font with no encoding and the name Symbol or ZapfDingbats has the encoding of that font. Each other font with no encoding has `WinAnsiEncoding` when it is a TrueType font, and `StandardEncoding` when it is not.
- A composite font gets its text from its `ToUnicode` map. A font whose encoding is a `UCS2` or a `UTF16` character map has codes that are UTF-16 code units, and two surrogates are one code. Each other code has the character that its identifier has in the collection of the character map. For a map with no collection, the `CIDSystemInfo` of the font below names it.
- A `ToUnicode` map that has a code with a different number of bytes gives the text of that code.
- The encoding of a composite font is a predefined character map, which `std/pdf/cmap` has, or a stream. The `UseCMap` entry or the `usecmap` operator of a stream names the map that it starts from, to 4 maps at the most.
- A font with an encoding that is not known has codes of two bytes, or of the lengths in its `ToUnicode` map. Its codes have no identifiers, so each glyph has the `DW` width.
- A simple font with no `Widths` array and with the name of one of the 14 standard fonts has the widths of that font. A name that starts with `Arial`, `TimesNewRoman` or `CourierNew` is the name of the standard font with almost the same glyphs.
- Each other glyph with no width has the width of 0.5 of the font size. In a font whose name starts with `Courier`, the width is 0.6.
- The family of a font is from the start of its name: `Courier`, `Helvetica`, `Arial`, `Times`, `Symbol` or `ZapfDingbats`. A font with a different name has the family that the `Flags` of its font descriptor give: a font with fixed widths, or else a font with serifs, or else a font with no serifs.
- A font is bold when its name has `Bold`, or when its `Flags` have the bit `ForceBold`. A font is italic when its name has `Italic` or `Oblique`, or when its `Flags` have the bit `Italic`. The case of the letters of a name makes no difference.
- A width is in units of the font size.
- A composite font is a vertical font when the writing mode of its character map is 1. `tall(id)` gives the metrics of a glyph of such a font from the `W2` array, or else from the `DW2` array. A font with no `DW2` array has an origin 0.88 of the font size above the baseline. Its glyphs move the text down by the font size. The origin is at the middle of the width of the glyph.
- The `ascent` and the `descent` of a font are the parts of the font size above the baseline and below it. They are the `Ascent` and the `Descent` of the font descriptor, and the descent is below 0. A descent above 0 has its sign changed. A font with no such number, or with a number of 0 or of more than 2 font sizes, has 0.8 and -0.2.
- `font_of` takes the cost of its work from the budget, and gives the budget that stays. Each read of an indirect object uses the cost that `std/pdf/read` gives for it. The bytes of a character map also use the budget. A font that starts with a budget below 0 has an empty character map.

## Executable example

```fern test name=std-pdf-font-example
import "std/pdf/font";
import "std/pdf/read";
import "std/result";

function main(): i32 {
  let file = "%PDF-1.4\n"
    + "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
    + "2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n"
    + "3 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding << /Differences [65 /Omegagreek] >> >>\nendobj\n"
    + "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else { return 1; };
  let (f, left) = font.font_of(d, d.object(3), 1000i64);
  if (f.composite || f.values[65] != 0x3a9 || f.values[66] != 66) {
    return 2;
  }
  return if (f.width(65) == 0.6 && left < 1000i64) { 0 } else { 3 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads the fonts of PDF files.
import "core/cmp";
import "std/f64";
import "std/i32";
import "std/option";
import "std/pdf";
import "std/pdf/cmap";
import "std/pdf/read";
import "std/result";
import "std/string";
import "std/utf8";

<<glyph names>>

<<character maps>>

<<standard widths>>

<<fonts>>
```

### Glyph names

A simple font can name the glyph of each code. The Adobe Glyph List gives the characters of a glyph name. `NAMES` holds the names of that list for Latin, Greek and Cyrillic letters, punctuation, arrows, mathematical operators and shapes. It also holds the names of the glyphs of the fonts Symbol and ZapfDingbats.

A name can also give its characters directly. `uni` and groups of four hexadecimal digits give one character for each group. `u` and four to six digits give one character. A name with `_` between its parts is a ligature, and the characters of each part are its characters. The text after the first `.` of a name is not a part of the name.

```fern
<<glyph names>>=
// The code point of each code of StandardEncoding. 0 is a code with no character.
const STANDARD: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x0020, 0x0021, 0x0022, 0x0023, 0x0024, 0x0025, 0x0026, 0x2019, 0x0028, 0x0029, 0x002a, 0x002b, 0x002c, 0x002d, 0x002e, 0x002f, 0x0030, 0x0031, 0x0032, 0x0033, 0x0034, 0x0035, 0x0036, 0x0037, 0x0038, 0x0039, 0x003a, 0x003b, 0x003c, 0x003d, 0x003e, 0x003f, 0x0040, 0x0041, 0x0042, 0x0043, 0x0044, 0x0045, 0x0046, 0x0047, 0x0048, 0x0049, 0x004a, 0x004b, 0x004c, 0x004d, 0x004e, 0x004f, 0x0050, 0x0051, 0x0052, 0x0053, 0x0054, 0x0055, 0x0056, 0x0057, 0x0058, 0x0059, 0x005a, 0x005b, 0x005c, 0x005d, 0x005e, 0x005f, 0x2018, 0x0061, 0x0062, 0x0063, 0x0064, 0x0065, 0x0066, 0x0067, 0x0068, 0x0069, 0x006a, 0x006b, 0x006c, 0x006d, 0x006e, 0x006f, 0x0070, 0x0071, 0x0072, 0x0073, 0x0074, 0x0075, 0x0076, 0x0077, 0x0078, 0x0079, 0x007a, 0x007b, 0x007c, 0x007d, 0x007e, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x00a1, 0x00a2, 0x00a3, 0x2044, 0x00a5, 0x0192, 0x00a7, 0x00a4, 0x0027, 0x201c, 0x00ab, 0x2039, 0x203a, 0xfb01, 0xfb02, 0, 0x2013, 0x2020, 0x2021, 0x00b7, 0, 0x00b6, 0x2022, 0x201a, 0x201e, 0x201d, 0x00bb, 0x2026, 0x2030, 0, 0x00bf, 0, 0x0060, 0x00b4, 0x02c6, 0x02dc, 0x00af, 0x02d8, 0x02d9, 0x00a8, 0, 0x02da, 0x00b8, 0, 0x02dd, 0x02db, 0x02c7, 0x2014, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x00c6, 0, 0x00aa, 0, 0, 0, 0, 0x0141, 0x00d8, 0x0152, 0x00ba, 0, 0, 0, 0, 0, 0x00e6, 0, 0, 0, 0x0131, 0, 0, 0x0142, 0x00f8, 0x0153, 0x00df, 0, 0, 0, 0];

// The code point of each code of WinAnsiEncoding. 0 is a code with no character.
const WIN: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x0020, 0x0021, 0x0022, 0x0023, 0x0024, 0x0025, 0x0026, 0x0027, 0x0028, 0x0029, 0x002a, 0x002b, 0x002c, 0x002d, 0x002e, 0x002f, 0x0030, 0x0031, 0x0032, 0x0033, 0x0034, 0x0035, 0x0036, 0x0037, 0x0038, 0x0039, 0x003a, 0x003b, 0x003c, 0x003d, 0x003e, 0x003f, 0x0040, 0x0041, 0x0042, 0x0043, 0x0044, 0x0045, 0x0046, 0x0047, 0x0048, 0x0049, 0x004a, 0x004b, 0x004c, 0x004d, 0x004e, 0x004f, 0x0050, 0x0051, 0x0052, 0x0053, 0x0054, 0x0055, 0x0056, 0x0057, 0x0058, 0x0059, 0x005a, 0x005b, 0x005c, 0x005d, 0x005e, 0x005f, 0x0060, 0x0061, 0x0062, 0x0063, 0x0064, 0x0065, 0x0066, 0x0067, 0x0068, 0x0069, 0x006a, 0x006b, 0x006c, 0x006d, 0x006e, 0x006f, 0x0070, 0x0071, 0x0072, 0x0073, 0x0074, 0x0075, 0x0076, 0x0077, 0x0078, 0x0079, 0x007a, 0x007b, 0x007c, 0x007d, 0x007e, 0x2022, 0x20ac, 0x2022, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021, 0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0x2022, 0x017d, 0x2022, 0x2022, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014, 0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0x2022, 0x017e, 0x0178, 0x0020, 0x00a1, 0x00a2, 0x00a3, 0x00a4, 0x00a5, 0x00a6, 0x00a7, 0x00a8, 0x00a9, 0x00aa, 0x00ab, 0x00ac, 0x002d, 0x00ae, 0x00af, 0x00b0, 0x00b1, 0x00b2, 0x00b3, 0x00b4, 0x00b5, 0x00b6, 0x00b7, 0x00b8, 0x00b9, 0x00ba, 0x00bb, 0x00bc, 0x00bd, 0x00be, 0x00bf, 0x00c0, 0x00c1, 0x00c2, 0x00c3, 0x00c4, 0x00c5, 0x00c6, 0x00c7, 0x00c8, 0x00c9, 0x00ca, 0x00cb, 0x00cc, 0x00cd, 0x00ce, 0x00cf, 0x00d0, 0x00d1, 0x00d2, 0x00d3, 0x00d4, 0x00d5, 0x00d6, 0x00d7, 0x00d8, 0x00d9, 0x00da, 0x00db, 0x00dc, 0x00dd, 0x00de, 0x00df, 0x00e0, 0x00e1, 0x00e2, 0x00e3, 0x00e4, 0x00e5, 0x00e6, 0x00e7, 0x00e8, 0x00e9, 0x00ea, 0x00eb, 0x00ec, 0x00ed, 0x00ee, 0x00ef, 0x00f0, 0x00f1, 0x00f2, 0x00f3, 0x00f4, 0x00f5, 0x00f6, 0x00f7, 0x00f8, 0x00f9, 0x00fa, 0x00fb, 0x00fc, 0x00fd, 0x00fe, 0x00ff];

// The code point of each code of MacRomanEncoding. 0 is a code with no character.
const MAC: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x0020, 0x0021, 0x0022, 0x0023, 0x0024, 0x0025, 0x0026, 0x0027, 0x0028, 0x0029, 0x002a, 0x002b, 0x002c, 0x002d, 0x002e, 0x002f, 0x0030, 0x0031, 0x0032, 0x0033, 0x0034, 0x0035, 0x0036, 0x0037, 0x0038, 0x0039, 0x003a, 0x003b, 0x003c, 0x003d, 0x003e, 0x003f, 0x0040, 0x0041, 0x0042, 0x0043, 0x0044, 0x0045, 0x0046, 0x0047, 0x0048, 0x0049, 0x004a, 0x004b, 0x004c, 0x004d, 0x004e, 0x004f, 0x0050, 0x0051, 0x0052, 0x0053, 0x0054, 0x0055, 0x0056, 0x0057, 0x0058, 0x0059, 0x005a, 0x005b, 0x005c, 0x005d, 0x005e, 0x005f, 0x0060, 0x0061, 0x0062, 0x0063, 0x0064, 0x0065, 0x0066, 0x0067, 0x0068, 0x0069, 0x006a, 0x006b, 0x006c, 0x006d, 0x006e, 0x006f, 0x0070, 0x0071, 0x0072, 0x0073, 0x0074, 0x0075, 0x0076, 0x0077, 0x0078, 0x0079, 0x007a, 0x007b, 0x007c, 0x007d, 0x007e, 0, 0x00c4, 0x00c5, 0x00c7, 0x00c9, 0x00d1, 0x00d6, 0x00dc, 0x00e1, 0x00e0, 0x00e2, 0x00e4, 0x00e3, 0x00e5, 0x00e7, 0x00e9, 0x00e8, 0x00ea, 0x00eb, 0x00ed, 0x00ec, 0x00ee, 0x00ef, 0x00f1, 0x00f3, 0x00f2, 0x00f4, 0x00f6, 0x00f5, 0x00fa, 0x00f9, 0x00fb, 0x00fc, 0x2020, 0x00b0, 0x00a2, 0x00a3, 0x00a7, 0x2022, 0x00b6, 0x00df, 0x00ae, 0x00a9, 0x2122, 0x00b4, 0x00a8, 0x2260, 0x00c6, 0x00d8, 0x221e, 0x00b1, 0x2264, 0x2265, 0x00a5, 0x00b5, 0x2202, 0x2211, 0x220f, 0x03c0, 0x222b, 0x00aa, 0x00ba, 0x03a9, 0x00e6, 0x00f8, 0x00bf, 0x00a1, 0x00ac, 0x221a, 0x0192, 0x2248, 0x2206, 0x00ab, 0x00bb, 0x2026, 0x0020, 0x00c0, 0x00c3, 0x00d5, 0x0152, 0x0153, 0x2013, 0x2014, 0x201c, 0x201d, 0x2018, 0x2019, 0x00f7, 0x25ca, 0x00ff, 0x0178, 0x2044, 0x00a4, 0x2039, 0x203a, 0xfb01, 0xfb02, 0x2021, 0x00b7, 0x201a, 0x201e, 0x2030, 0x00c2, 0x00ca, 0x00c1, 0x00cb, 0x00c8, 0x00cd, 0x00ce, 0x00cf, 0x00cc, 0x00d3, 0x00d4, 0xf8ff, 0x00d2, 0x00da, 0x00db, 0x00d9, 0x0131, 0x02c6, 0x02dc, 0x00af, 0x02d8, 0x02d9, 0x02da, 0x00b8, 0x02dd, 0x02db, 0x02c7];

// The code point of each code of the encoding of the font Symbol. 0 is a code with no character.
const SYMBOL: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x0020, 0x0021, 0x2200, 0x0023, 0x2203, 0x0025, 0x0026, 0x220b, 0x0028, 0x0029, 0x2217, 0x002b, 0x002c, 0x2212, 0x002e, 0x002f, 0x0030, 0x0031, 0x0032, 0x0033, 0x0034, 0x0035, 0x0036, 0x0037, 0x0038, 0x0039, 0x003a, 0x003b, 0x003c, 0x003d, 0x003e, 0x003f, 0x2245, 0x0391, 0x0392, 0x03a7, 0x2206, 0x0395, 0x03a6, 0x0393, 0x0397, 0x0399, 0x03d1, 0x039a, 0x039b, 0x039c, 0x039d, 0x039f, 0x03a0, 0x0398, 0x03a1, 0x03a3, 0x03a4, 0x03a5, 0x03c2, 0x2126, 0x039e, 0x03a8, 0x0396, 0x005b, 0x2234, 0x005d, 0x22a5, 0x005f, 0xf8e5, 0x03b1, 0x03b2, 0x03c7, 0x03b4, 0x03b5, 0x03c6, 0x03b3, 0x03b7, 0x03b9, 0x03d5, 0x03ba, 0x03bb, 0x03bc, 0x03bd, 0x03bf, 0x03c0, 0x03b8, 0x03c1, 0x03c3, 0x03c4, 0x03c5, 0x03d6, 0x03c9, 0x03be, 0x03c8, 0x03b6, 0x007b, 0x007c, 0x007d, 0x223c, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x20ac, 0x03d2, 0x2032, 0x2264, 0x2044, 0x221e, 0x0192, 0x2663, 0x2666, 0x2665, 0x2660, 0x2194, 0x2190, 0x2191, 0x2192, 0x2193, 0x00b0, 0x00b1, 0x2033, 0x2265, 0x00d7, 0x221d, 0x2202, 0x2022, 0x00f7, 0x2260, 0x2261, 0x2248, 0x2026, 0xf8e6, 0xf8e7, 0x21b5, 0x2135, 0x2111, 0x211c, 0x2118, 0x2297, 0x2295, 0x2205, 0x2229, 0x222a, 0x2283, 0x2287, 0x2284, 0x2282, 0x2286, 0x2208, 0x2209, 0x2220, 0x2207, 0xf6da, 0xf6d9, 0xf6db, 0x220f, 0x221a, 0x22c5, 0x00ac, 0x2227, 0x2228, 0x21d4, 0x21d0, 0x21d1, 0x21d2, 0x21d3, 0x25ca, 0x2329, 0xf8e8, 0xf8e9, 0xf8ea, 0x2211, 0xf8eb, 0xf8ec, 0xf8ed, 0xf8ee, 0xf8ef, 0xf8f0, 0xf8f1, 0xf8f2, 0xf8f3, 0xf8f4, 0, 0x232a, 0x222b, 0x2320, 0xf8f5, 0x2321, 0xf8f6, 0xf8f7, 0xf8f8, 0xf8f9, 0xf8fa, 0xf8fb, 0xf8fc, 0xf8fd, 0xf8fe, 0];

// The code point of each code of the encoding of the font ZapfDingbats. 0 is a code with no character.
const DINGBATS: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x0020, 0x2701, 0x2702, 0x2703, 0x2704, 0x260e, 0x2706, 0x2707, 0x2708, 0x2709, 0x261b, 0x261e, 0x270c, 0x270d, 0x270e, 0x270f, 0x2710, 0x2711, 0x2712, 0x2713, 0x2714, 0x2715, 0x2716, 0x2717, 0x2718, 0x2719, 0x271a, 0x271b, 0x271c, 0x271d, 0x271e, 0x271f, 0x2720, 0x2721, 0x2722, 0x2723, 0x2724, 0x2725, 0x2726, 0x2727, 0x2605, 0x2729, 0x272a, 0x272b, 0x272c, 0x272d, 0x272e, 0x272f, 0x2730, 0x2731, 0x2732, 0x2733, 0x2734, 0x2735, 0x2736, 0x2737, 0x2738, 0x2739, 0x273a, 0x273b, 0x273c, 0x273d, 0x273e, 0x273f, 0x2740, 0x2741, 0x2742, 0x2743, 0x2744, 0x2745, 0x2746, 0x2747, 0x2748, 0x2749, 0x274a, 0x274b, 0x25cf, 0x274d, 0x25a0, 0x274f, 0x2750, 0x2751, 0x2752, 0x25b2, 0x25bc, 0x25c6, 0x2756, 0x25d7, 0x2758, 0x2759, 0x275a, 0x275b, 0x275c, 0x275d, 0x275e, 0, 0x2768, 0x2769, 0x276a, 0x276b, 0x276c, 0x276d, 0x276e, 0x276f, 0x2770, 0x2771, 0x2772, 0x2773, 0x2774, 0x2775, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x2761, 0x2762, 0x2763, 0x2764, 0x2765, 0x2766, 0x2767, 0x2663, 0x2666, 0x2665, 0x2660, 0x2460, 0x2461, 0x2462, 0x2463, 0x2464, 0x2465, 0x2466, 0x2467, 0x2468, 0x2469, 0x2776, 0x2777, 0x2778, 0x2779, 0x277a, 0x277b, 0x277c, 0x277d, 0x277e, 0x277f, 0x2780, 0x2781, 0x2782, 0x2783, 0x2784, 0x2785, 0x2786, 0x2787, 0x2788, 0x2789, 0x278a, 0x278b, 0x278c, 0x278d, 0x278e, 0x278f, 0x2790, 0x2791, 0x2792, 0x2793, 0x2794, 0x2192, 0x2194, 0x2195, 0x2798, 0x2799, 0x279a, 0x279b, 0x279c, 0x279d, 0x279e, 0x279f, 0x27a0, 0x27a1, 0x27a2, 0x27a3, 0x27a4, 0x27a5, 0x27a6, 0x27a7, 0x27a8, 0x27a9, 0x27aa, 0x27ab, 0x27ac, 0x27ad, 0x27ae, 0x27af, 0, 0x27b1, 0x27b2, 0x27b3, 0x27b4, 0x27b5, 0x27b6, 0x27b7, 0x27b8, 0x27b9, 0x27ba, 0x27bb, 0x27bc, 0x27bd, 0x27be, 0];

// The glyph names that the module knows, in the order of their bytes.
const NAMES: string[] = ["A", "AE", "AEacute", "AEmacron", "Aacute", "Abreve", "Abrevecyrillic", "Acaron", "Acircumflex", "Acyrillic", "Adblgrave", "Adieresis", "Adieresiscyrillic", "Adieresismacron", "Adotmacron", "Agrave", "Aiecyrillic", "Ainvertedbreve", "Alpha", "Alphatonos", "Amacron", "Aogonek", "Aring", "Aringacute", "Atilde", "B", "Becyrillic", "Beta", "Bhook", "Btopbar", "C", "Cacute", "Ccaron", "Ccedilla", "Ccircumflex", "Cdot", "Cdotaccent", "Cheabkhasiancyrillic", "Checyrillic", "Chedescenderabkhasiancyrillic", "Chedescendercyrillic", "Chedieresiscyrillic", "Chekhakassiancyrillic", "Cheverticalstrokecyrillic", "Chi", "Chook", "D", "DZ", "DZcaron", "Dafrican", "Dcaron", "Dcroat", "Decyrillic", "Deicoptic", "Delta", "Deltagreek", "Dhook", "Digammagreek", "Djecyrillic", "Dslash", "Dtopbar", "Dz", "Dzcaron", "Dzeabkhasiancyrillic", "Dzecyrillic", "Dzhecyrillic", "E", "Eacute", "Ebreve", "Ecaron", "Ecircumflex", "Ecyrillic", "Edblgrave", "Edieresis", "Edot", "Edotaccent", "Efcyrillic", "Egrave", "Eightroman", "Einvertedbreve", "Eiotifiedcyrillic", "Elcyrillic", "Elevenroman", "Emacron", "Emcyrillic", "Encyrillic", "Endescendercyrillic", "Eng", "Enghecyrillic", "Enhookcyrillic", "Eogonek", "Eopen", "Epsilon", "Epsilontonos", "Ercyrillic", "Ereversed", "Ereversedcyrillic", "Escyrillic", "Esdescendercyrillic", "Esh", "Eta", "Etatonos", "Eth", "Euro", "Ezh", "Ezhcaron", "Ezhreversed", "F", "Feicoptic", "Fhook", "Fitacyrillic", "Fiveroman", "Fourroman", "G", "Gacute", "Gamma", "Gammaafrican", "Gangiacoptic", "Gbreve", "Gcaron", "Gcedilla", "Gcircumflex", "Gcommaaccent", "Gdot", "Gdotaccent", "Gecyrillic", "Ghemiddlehookcyrillic", "Ghestrokecyrillic", "Gheupturncyrillic", "Ghook", "Gjecyrillic", "Gstroke", "H", "H18533", "H18543", "H18551", "H22073", "Haabkhasiancyrillic", "Hadescendercyrillic", "Hardsigncyrillic", "Hbar", "Hcircumflex", "Horicoptic", "I", "IAcyrillic", "IJ", "IUcyrillic", "Iacute", "Ibreve", "Icaron", "Icircumflex", "Icyrillic", "Idblgrave", "Idieresis", "Idieresiscyrillic", "Idot", "Idotaccent", "Iebrevecyrillic", "Iecyrillic", "Ifraktur", "Igrave", "Iicyrillic", "Iinvertedbreve", "Iishortcyrillic", "Imacron", "Imacroncyrillic", "Iocyrillic", "Iogonek", "Iota", "Iotaafrican", "Iotadieresis", "Iotatonos", "Istroke", "Itilde", "Izhitsacyrillic", "Izhitsadblgravecyrillic", "J", "Jcircumflex", "Jecyrillic", "K", "Kabashkircyrillic", "Kacyrillic", "Kadescendercyrillic", "Kahookcyrillic", "Kappa", "Kastrokecyrillic", "Kaverticalstrokecyrillic", "Kcaron", "Kcedilla", "Kcommaaccent", "Khacyrillic", "Kheicoptic", "Khook", "Kjecyrillic", "Koppacyrillic", "Koppagreek", "Ksicyrillic", "L", "LJ", "Lacute", "Lambda", "Lcaron", "Lcedilla", "Lcommaaccent", "Ldot", "Ldotaccent", "Lj", "Ljecyrillic", "Lslash", "M", "Mturned", "Mu", "N", "NJ", "Nacute", "Ncaron", "Ncedilla", "Ncommaaccent", "Nhookleft", "Nineroman", "Nj", "Njecyrillic", "Ntilde", "Nu", "O", "OE", "Oacute", "Obarredcyrillic", "Obarreddieresiscyrillic", "Obreve", "Ocaron", "Ocenteredtilde", "Ocircumflex", "Ocyrillic", "Odblacute", "Odblgrave", "Odieresis", "Odieresiscyrillic", "Ograve", "Ohm", "Ohorn", "Ohungarumlaut", "Oi", "Oinvertedbreve", "Omacron", "Omega", "Omegacyrillic", "Omegagreek", "Omegaroundcyrillic", "Omegatitlocyrillic", "Omegatonos", "Omicron", "Omicrontonos", "Oneroman", "Oogonek", "Oogonekmacron", "Oopen", "Oslash", "Oslashacute", "Ostrokeacute", "Otcyrillic", "Otilde", "P", "Pecyrillic", "Pemiddlehookcyrillic", "Phi", "Phook", "Pi", "Psi", "Psicyrillic", "Q", "R", "Racute", "Rcaron", "Rcedilla", "Rcommaaccent", "Rdblgrave", "Rfraktur", "Rho", "Rinvertedbreve", "Rsmallinvertedsuperior", "S", "Sacute", "Sampigreek", "Scaron", "Scedilla", "Schwa", "Schwacyrillic", "Schwadieresiscyrillic", "Scircumflex", "Scommaaccent", "Sevenroman", "Shacyrillic", "Shchacyrillic", "Sheicoptic", "Shhacyrillic", "Shimacoptic", "Sigma", "Sixroman", "Softsigncyrillic", "Stigmagreek", "T", "Tau", "Tbar", "Tcaron", "Tcedilla", "Tcommaaccent", "Tecyrillic", "Tedescendercyrillic", "Tenroman", "Tetsecyrillic", "Theta", "Thook", "Thorn", "Threeroman", "Tonefive", "Tonesix", "Tonetwo", "Tretroflexhook", "Tsecyrillic", "Tshecyrillic", "Twelveroman", "Tworoman", "U", "Uacute", "Ubreve", "Ucaron", "Ucircumflex", "Ucyrillic", "Udblacute", "Udblgrave", "Udieresis", "Udieresisacute", "Udieresiscaron", "Udieresiscyrillic", "Udieresisgrave", "Udieresismacron", "Ugrave", "Uhorn", "Uhungarumlaut", "Uhungarumlautcyrillic", "Uinvertedbreve", "Ukcyrillic", "Umacron", "Umacroncyrillic", "Uogonek", "Upsilon", "Upsilon1", "Upsilonacutehooksymbolgreek", "Upsilonafrican", "Upsilondieresis", "Upsilondieresishooksymbolgreek", "Upsilonhooksymbol", "Upsilontonos", "Uring", "Ushortcyrillic", "Ustraightcyrillic", "Ustraightstrokecyrillic", "Utilde", "V", "Vecyrillic", "Vhook", "W", "Wcircumflex", "X", "Xi", "Y", "Yacute", "Yatcyrillic", "Ycircumflex", "Ydieresis", "Yericyrillic", "Yerudieresiscyrillic", "Yhook", "Yicyrillic", "Yusbigcyrillic", "Yusbigiotifiedcyrillic", "Yuslittlecyrillic", "Yuslittleiotifiedcyrillic", "Z", "Zacute", "Zcaron", "Zdot", "Zdotaccent", "Zecyrillic", "Zedescendercyrillic", "Zedieresiscyrillic", "Zeta", "Zhebrevecyrillic", "Zhecyrillic", "Zhedescendercyrillic", "Zhedieresiscyrillic", "Zstroke", "a", "a1", "a10", "a100", "a101", "a102", "a103", "a104", "a105", "a106", "a107", "a108", "a109", "a11", "a110", "a111", "a112", "a117", "a118", "a119", "a12", "a120", "a121", "a122", "a123", "a124", "a125", "a126", "a127", "a128", "a129", "a13", "a130", "a131", "a132", "a133", "a134", "a135", "a136", "a137", "a138", "a139", "a14", "a140", "a141", "a142", "a143", "a144", "a145", "a146", "a147", "a148", "a149", "a15", "a150", "a151", "a152", "a153", "a154", "a155", "a156", "a157", "a158", "a159", "a16", "a160", "a161", "a162", "a163", "a164", "a165", "a166", "a167", "a168", "a169", "a17", "a170", "a171", "a172", "a173", "a174", "a175", "a176", "a177", "a178", "a179", "a18", "a180", "a181", "a182", "a183", "a184", "a185", "a186", "a187", "a188", "a189", "a19", "a190", "a191", "a192", "a193", "a194", "a195", "a196", "a197", "a198", "a199", "a2", "a20", "a200", "a201", "a202", "a203", "a204", "a205", "a206", "a21", "a22", "a23", "a24", "a25", "a26", "a27", "a28", "a29", "a3", "a30", "a31", "a32", "a33", "a34", "a35", "a36", "a37", "a38", "a39", "a4", "a40", "a41", "a42", "a43", "a44", "a45", "a46", "a47", "a48", "a49", "a5", "a50", "a51", "a52", "a53", "a54", "a55", "a56", "a57", "a58", "a59", "a6", "a60", "a61", "a62", "a63", "a64", "a65", "a66", "a67", "a68", "a69", "a7", "a70", "a71", "a72", "a73", "a74", "a75", "a76", "a77", "a78", "a79", "a8", "a81", "a82", "a83", "a84", "a85", "a86", "a87", "a88", "a89", "a9", "a90", "a91", "a92", "a93", "a94", "a95", "a96", "a97", "a98", "a99", "aacute", "abreve", "abrevecyrillic", "acaron", "acircumflex", "acute", "acutelowmod", "acyrillic", "adblgrave", "adieresis", "adieresiscyrillic", "adieresismacron", "adotmacron", "ae", "aeacute", "aemacron", "afii00208", "afii08941", "afii10017", "afii10018", "afii10019", "afii10020", "afii10021", "afii10022", "afii10023", "afii10024", "afii10025", "afii10026", "afii10027", "afii10028", "afii10029", "afii10030", "afii10031", "afii10032", "afii10033", "afii10034", "afii10035", "afii10036", "afii10037", "afii10038", "afii10039", "afii10040", "afii10041", "afii10042", "afii10043", "afii10044", "afii10045", "afii10046", "afii10047", "afii10048", "afii10049", "afii10050", "afii10051", "afii10052", "afii10053", "afii10054", "afii10055", "afii10056", "afii10057", "afii10058", "afii10059", "afii10060", "afii10061", "afii10062", "afii10065", "afii10066", "afii10067", "afii10068", "afii10069", "afii10070", "afii10071", "afii10072", "afii10073", "afii10074", "afii10075", "afii10076", "afii10077", "afii10078", "afii10079", "afii10080", "afii10081", "afii10082", "afii10083", "afii10084", "afii10085", "afii10086", "afii10087", "afii10088", "afii10089", "afii10090", "afii10091", "afii10092", "afii10093", "afii10094", "afii10095", "afii10096", "afii10097", "afii10098", "afii10099", "afii10100", "afii10101", "afii10102", "afii10103", "afii10104", "afii10105", "afii10106", "afii10107", "afii10108", "afii10109", "afii10110", "afii10145", "afii10146", "afii10147", "afii10148", "afii10193", "afii10194", "afii10195", "afii10196", "afii10846", "afii299", "afii300", "afii301", "afii57636", "afii57929", "afii61248", "afii61289", "afii61352", "afii61573", "afii61574", "afii61575", "afii61664", "afii64937", "agrave", "aiecyrillic", "ainvertedbreve", "aleph", "allequal", "alpha", "alphatonos", "amacron", "ampersand", "angle", "angleleft", "angleright", "angstrom", "anoteleia", "aogonek", "apostrophemod", "approaches", "approxequal", "approxequalorimage", "approximatelyequal", "arc", "aring", "aringacute", "arrowboth", "arrowdashdown", "arrowdashleft", "arrowdashright", "arrowdashup", "arrowdblboth", "arrowdbldown", "arrowdblleft", "arrowdblright", "arrowdblup", "arrowdown", "arrowdownleft", "arrowdownright", "arrowdownwhite", "arrowheaddownmod", "arrowheadleftmod", "arrowheadrightmod", "arrowheadupmod", "arrowhorizex", "arrowleft", "arrowleftdbl", "arrowleftdblstroke", "arrowleftoverright", "arrowleftwhite", "arrowright", "arrowrightdblstroke", "arrowrightoverleft", "arrowrightwhite", "arrowtableft", "arrowtabright", "arrowup", "arrowupdn", "arrowupdnbse", "arrowupdownbase", "arrowupleft", "arrowupleftofdown", "arrowupright", "arrowupwhite", "arrowvertex", "asciicircum", "asciitilde", "asterisk", "asteriskmath", "asterism", "asymptoticallyequal", "at", "atilde", "b", "backslash", "bar", "beamedsixteenthnotes", "because", "becyrillic", "beta", "betasymbolgreek", "blackcircle", "blackdiamond", "blackdownpointingtriangle", "blackleftpointingpointer", "blackleftpointingtriangle", "blacklowerlefttriangle", "blacklowerrighttriangle", "blackrectangle", "blackrightpointingpointer", "blackrightpointingtriangle", "blacksmallsquare", "blacksmilingface", "blacksquare", "blackstar", "blackupperlefttriangle", "blackupperrighttriangle", "blackuppointingsmalltriangle", "blackuppointingtriangle", "braceex", "braceleft", "braceleftbt", "braceleftmid", "bracelefttp", "braceright", "bracerightbt", "bracerightmid", "bracerighttp", "bracketleft", "bracketleftbt", "bracketleftex", "bracketlefttp", "bracketright", "bracketrightbt", "bracketrightex", "bracketrighttp", "breve", "brokenbar", "bstroke", "btopbar", "bullet", "bulletinverse", "bulletoperator", "bullseye", "c", "cacute", "capslock", "careof", "caron", "carriagereturn", "ccaron", "ccedilla", "ccircumflex", "cdot", "cdotaccent", "cedilla", "cent", "centigrade", "cheabkhasiancyrillic", "checyrillic", "chedescenderabkhasiancyrillic", "chedescendercyrillic", "chedieresiscyrillic", "chekhakassiancyrillic", "cheverticalstrokecyrillic", "chi", "chook", "circle", "circlemultiply", "circleot", "circleplus", "circlewithlefthalfblack", "circlewithrighthalfblack", "circumflex", "clear", "clickalveolar", "clickdental", "clicklateral", "clickretroflex", "club", "clubsuitblack", "clubsuitwhite", "colon", "colonmonetary", "colonsign", "colontriangularhalfmod", "colontriangularmod", "comma", "commareversedmod", "commaturnedmod", "compass", "congruent", "contourintegral", "control", "controlDEL", "copyright", "copyrightsans", "copyrightserif", "cruzeiro", "curlyand", "curlyor", "currency", "d", "dagger", "daggerdbl", "dasiapneumatacyrilliccmb", "dblarrowleft", "dblarrowright", "dblintegral", "dbllowline", "dblprimemod", "dblverticalbar", "dcaron", "dcroat", "decyrillic", "degree", "deicoptic", "deleteleft", "deleteright", "delta", "deltaturned", "dialytikatonos", "diamond", "diamondsuitwhite", "dieresis", "dieresistonos", "divide", "divides", "divisionslash", "djecyrillic", "dmacron", "dollar", "dong", "dotaccent", "dotlessi", "dotmath", "dottedcircle", "downtackmod", "dtopbar", "dz", "dzcaron", "dzeabkhasiancyrillic", "dzecyrillic", "dzhecyrillic", "e", "eacute", "earth", "ebreve", "ecaron", "ecircumflex", "ecyrillic", "edblgrave", "edieresis", "edot", "edotaccent", "efcyrillic", "egrave", "eight", "eighthnotebeamed", "eightinferior", "eightroman", "eightsuperior", "einvertedbreve", "eiotifiedcyrillic", "elcyrillic", "element", "elevenroman", "ellipsis", "ellipsisvertical", "emacron", "emcyrillic", "emdash", "emptyset", "encyrillic", "endash", "endescendercyrillic", "eng", "enghecyrillic", "enhookcyrillic", "enspace", "eogonek", "epsilon", "epsilontonos", "equal", "equalsuperior", "equivalence", "ercyrillic", "ereversedcyrillic", "escyrillic", "esdescendercyrillic", "eshreversedloop", "estimated", "eta", "etatonos", "eth", "eturned", "euro", "exclam", "exclamdbl", "exclamdown", "existential", "ezhcaron", "ezhreversed", "ezhtail", "f", "fahrenheit", "feicoptic", "female", "ff", "ffi", "ffl", "fi", "figuredash", "filledbox", "filledrect", "firsttonechinese", "fisheye", "fitacyrillic", "five", "fiveeighths", "fiveinferior", "fiveroman", "fivesuperior", "fl", "florin", "forall", "four", "fourinferior", "fourroman", "foursuperior", "fourthtonechinese", "fraction", "franc", "g", "gacute", "gamma", "gammasuperior", "gangiacoptic", "gbreve", "gcaron", "gcedilla", "gcircumflex", "gcommaaccent", "gdot", "gdotaccent", "gecyrillic", "geometricallyequal", "germandbls", "ghemiddlehookcyrillic", "ghestrokecyrillic", "gheupturncyrillic", "gjecyrillic", "glottalinvertedstroke", "glottalstopmod", "glottalstopreversedmod", "glottalstopreversedsuperior", "gradient", "grave", "gravelowmod", "greater", "greaterequal", "greaterequalorless", "greaterorequivalent", "greaterorless", "greateroverequal", "gstroke", "guillemotleft", "guillemotright", "guilsinglleft", "guilsinglright", "h", "haabkhasiancyrillic", "hadescendercyrillic", "hardsigncyrillic", "harpoonleftbarbup", "harpoonrightbarbup", "hbar", "hcircumflex", "heart", "heartsuitblack", "heartsuitwhite", "hhooksuperior", "horicoptic", "horizontalbar", "hotsprings", "house", "hsuperior", "hungarumlaut", "hv", "hyphen", "hyphentwo", "i", "iacute", "iacyrillic", "ibreve", "icaron", "icircumflex", "icyrillic", "idblgrave", "idieresis", "idieresiscyrillic", "iebrevecyrillic", "iecyrillic", "igrave", "iicyrillic", "iinvertedbreve", "iishortcyrillic", "ij", "ilde", "imacron", "imacroncyrillic", "imageorapproximatelyequal", "increment", "infinity", "integral", "integralbottom", "integralbt", "integralex", "integraltop", "integraltp", "intersection", "invbullet", "invcircle", "invsmileface", "iocyrillic", "iogonek", "iota", "iotadieresis", "iotadieresistonos", "iotatonos", "itilde", "iucyrillic", "izhitsacyrillic", "izhitsadblgravecyrillic", "j", "jcaron", "jcircumflex", "jecyrillic", "jsuperior", "k", "kabashkircyrillic", "kacyrillic", "kadescendercyrillic", "kahookcyrillic", "kappa", "kappasymbolgreek", "kastrokecyrillic", "kaverticalstrokecyrillic", "kcaron", "kcedilla", "kcommaaccent", "kgreenlandic", "khacyrillic", "kheicoptic", "khook", "kjecyrillic", "koppacyrillic", "ksicyrillic", "l", "lacute", "lambda", "lambdastroke", "largecircle", "lbar", "lcaron", "lcedilla", "lcommaaccent", "ldot", "ldotaccent", "less", "lessequal", "lessequalorgreater", "lessorequivalent", "lessorgreater", "lessoverequal", "lira", "lj", "ljecyrillic", "logicaland", "logicalnot", "logicalnotreversed", "logicalor", "longs", "lozenge", "lslash", "lsquare", "m", "macron", "macronlowmod", "male", "mars", "middot", "minus", "minuscircle", "minusmod", "minusplus", "minute", "mu", "mu1", "muchgreater", "muchless", "mugreek", "multiply", "musicalnote", "musicalnotedbl", "musicflatsign", "musicsharpsign", "n", "nabla", "nacute", "napostrophe", "nbspace", "ncaron", "ncedilla", "ncommaaccent", "newsheqelsign", "nine", "nineinferior", "nineroman", "ninesuperior", "nj", "njecyrillic", "nlegrightlong", "nonbreakingspace", "notcontains", "notelement", "notelementof", "notequal", "notgreater", "notgreaternorequal", "notgreaternorless", "notidentical", "notless", "notlessnorequal", "notparallel", "notprecedes", "notsubset", "notsucceeds", "notsuperset", "nsuperior", "ntilde", "nu", "numbersign", "numeralsigngreek", "numeralsignlowergreek", "numero", "o", "oacute", "obarredcyrillic", "obarreddieresiscyrillic", "obreve", "ocaron", "ocircumflex", "ocyrillic", "odblacute", "odblgrave", "odieresis", "odieresiscyrillic", "oe", "ogonek", "ograve", "ohorn", "ohungarumlaut", "oi", "oinvertedbreve", "omacron", "omega", "omega1", "omegacyrillic", "omegaroundcyrillic", "omegatitlocyrillic", "omegatonos", "omicron", "omicrontonos", "one", "onedotenleader", "oneeighth", "onehalf", "oneinferior", "onequarter", "oneroman", "onesuperior", "onethird", "oogonek", "oogonekmacron", "openbullet", "option", "ordfeminine", "ordmasculine", "orthogonal", "oslash", "oslashacute", "ostrokeacute", "otcyrillic", "otilde", "overline", "overscore", "p", "pagedown", "pageup", "palatalizationcyrilliccmb", "palochkacyrillic", "paragraph", "parallel", "parenleft", "parenleftbt", "parenleftex", "parenleftinferior", "parenleftsuperior", "parenlefttp", "parenright", "parenrightbt", "parenrightex", "parenrightinferior", "parenrightsuperior", "parenrighttp", "partialdiff", "pecyrillic", "pemiddlehookcyrillic", "percent", "period", "periodcentered", "perpendicular", "perthousand", "peseta", "phi", "phi1", "phisymbolgreek", "phook", "pi", "pisymbolgreek", "plus", "pluscircle", "plusminus", "plusmod", "plussuperior", "pointingindexdownwhite", "pointingindexleftwhite", "pointingindexrightwhite", "pointingindexupwhite", "precedes", "prescription", "primemod", "primereversed", "product", "projective", "propellor", "propersubset", "propersuperset", "proportion", "proportional", "psi", "psicyrillic", "psilipneumatacyrilliccmb", "q", "quarternote", "question", "questiondown", "questiongreek", "quotedbl", "quotedblbase", "quotedblleft", "quotedblright", "quoteleft", "quoteleftreversed", "quotereversed", "quoteright", "quoterightn", "quotesinglbase", "quotesingle", "r", "racute", "radical", "radicalex", "ratio", "rcaron", "rcedilla", "rcommaaccent", "rdblgrave", "referencemark", "reflexsubset", "reflexsuperset", "registered", "registersans", "registerserif", "reversedtilde", "revlogicalnot", "rho", "rhookturnedsuperior", "rhosymbolgreek", "rhotichookmod", "rightangle", "righttriangle", "ring", "ringhalfleft", "ringhalfleftcentered", "ringhalfright", "ringhalfrightcentered", "rinvertedbreve", "rturnedsuperior", "s", "sacute", "scaron", "scedilla", "schwacyrillic", "schwadieresiscyrillic", "scircumflex", "scommaaccent", "second", "secondtonechinese", "section", "semicolon", "seven", "seveneighths", "seveninferior", "sevenroman", "sevensuperior", "sfthyphen", "shacyrillic", "shchacyrillic", "sheicoptic", "sheqel", "sheqelhebrew", "shhacyrillic", "shimacoptic", "sigma", "sigma1", "sigmafinal", "sigmalunatesymbolgreek", "similar", "six", "sixinferior", "sixroman", "sixsuperior", "slash", "slong", "smileface", "softhyphen", "softsigncyrillic", "space", "spacehackarabic", "spade", "spadesuitblack", "spadesuitwhite", "squarediagonalcrosshatchfill", "squarehorizontalfill", "squareorthogonalcrosshatchfill", "squareupperlefttolowerrightfill", "squareupperrighttolowerleftfill", "squareverticalfill", "squarewhitewithsmallblack", "sterling", "subset", "subsetnotequal", "subsetorequal", "succeeds", "suchthat", "summation", "sun", "superset", "supersetnotequal", "supersetorequal", "t", "tackdown", "tackleft", "tau", "tbar", "tcaron", "tcedilla", "tcommaaccent", "tecyrillic", "tedescendercyrillic", "telephone", "telephoneblack", "tenroman", "tetsecyrillic", "thereexists", "therefore", "theta", "theta1", "thetasymbolgreek", "thook", "thorn", "thousandcyrillic", "three", "threeeighths", "threeinferior", "threequarters", "threeroman", "threesuperior", "tilde", "tildeoperator", "timescircle", "titlocyrilliccmb", "tonebarextrahighmod", "tonebarextralowmod", "tonebarhighmod", "tonebarlowmod", "tonebarmidmod", "tonefive", "tonesix", "tonetwo", "tonos", "tpalatalhook", "trademark", "trademarksans", "trademarkserif", "triagdn", "triaglf", "triagrt", "triagup", "tsecyrillic", "tshecyrillic", "twelveroman", "two", "twodotenleader", "twodotleader", "twoinferior", "tworoman", "twostroke", "twosuperior", "twothirds", "u", "uacute", "ubreve", "ucaron", "ucircumflex", "ucyrillic", "udblacute", "udblgrave", "udieresis", "udieresisacute", "udieresiscaron", "udieresiscyrillic", "udieresisgrave", "udieresismacron", "ugrave", "uhorn", "uhungarumlaut", "uhungarumlautcyrillic", "uinvertedbreve", "ukcyrillic", "umacron", "umacroncyrillic", "underscore", "underscoredbl", "union", "universal", "uogonek", "upsilon", "upsilondieresis", "upsilondieresistonos", "upsilontonos", "uptackmod", "uring", "ushortcyrillic", "ustraightcyrillic", "ustraightstrokecyrillic", "utilde", "v", "vecyrillic", "venus", "verticalbar", "verticallinelowmod", "verticallinemod", "w", "wcircumflex", "weierstrass", "whitebullet", "whitecircle", "whitecircleinverse", "whitediamond", "whitediamondcontainingblacksmalldiamond", "whitedownpointingsmalltriangle", "whitedownpointingtriangle", "whiteleftpointingsmalltriangle", "whiteleftpointingtriangle", "whiterightpointingsmalltriangle", "whiterightpointingtriangle", "whitesmallsquare", "whitesmilingface", "whitesquare", "whitestar", "whitetelephone", "whiteuppointingsmalltriangle", "whiteuppointingtriangle", "won", "wsuperior", "wynn", "x", "xi", "xsuperior", "y", "yacute", "yatcyrillic", "ycircumflex", "ydieresis", "yen", "yericyrillic", "yerudieresiscyrillic", "yhook", "yicyrillic", "yinyang", "yotgreek", "ypogegrammeni", "yr", "ysuperior", "yusbigcyrillic", "yusbigiotifiedcyrillic", "yuslittlecyrillic", "yuslittleiotifiedcyrillic", "z", "zacute", "zcaron", "zdot", "zdotaccent", "zecyrillic", "zedescendercyrillic", "zedieresiscyrillic", "zero", "zeroinferior", "zerosuperior", "zerowidthnonjoiner", "zerowidthspace", "zeta", "zhebrevecyrillic", "zhecyrillic", "zhedescendercyrillic", "zhedieresiscyrillic", "zstroke"];

// The code point of each name of `NAMES`.
const POINTS: i32[] = [0x0041, 0x00c6, 0x01fc, 0x01e2, 0x00c1, 0x0102, 0x04d0, 0x01cd, 0x00c2, 0x0410, 0x0200, 0x00c4, 0x04d2, 0x01de, 0x01e0, 0x00c0, 0x04d4, 0x0202, 0x0391, 0x0386, 0x0100, 0x0104, 0x00c5, 0x01fa, 0x00c3, 0x0042, 0x0411, 0x0392, 0x0181, 0x0182, 0x0043, 0x0106, 0x010c, 0x00c7, 0x0108, 0x010a, 0x010a, 0x04bc, 0x0427, 0x04be, 0x04b6, 0x04f4, 0x04cb, 0x04b8, 0x03a7, 0x0187, 0x0044, 0x01f1, 0x01c4, 0x0189, 0x010e, 0x0110, 0x0414, 0x03ee, 0x2206, 0x0394, 0x018a, 0x03dc, 0x0402, 0x0110, 0x018b, 0x01f2, 0x01c5, 0x04e0, 0x0405, 0x040f, 0x0045, 0x00c9, 0x0114, 0x011a, 0x00ca, 0x0404, 0x0204, 0x00cb, 0x0116, 0x0116, 0x0424, 0x00c8, 0x2167, 0x0206, 0x0464, 0x041b, 0x216a, 0x0112, 0x041c, 0x041d, 0x04a2, 0x014a, 0x04a4, 0x04c7, 0x0118, 0x0190, 0x0395, 0x0388, 0x0420, 0x018e, 0x042d, 0x0421, 0x04aa, 0x01a9, 0x0397, 0x0389, 0x00d0, 0x20ac, 0x01b7, 0x01ee, 0x01b8, 0x0046, 0x03e4, 0x0191, 0x0472, 0x2164, 0x2163, 0x0047, 0x01f4, 0x0393, 0x0194, 0x03ea, 0x011e, 0x01e6, 0x0122, 0x011c, 0x0122, 0x0120, 0x0120, 0x0413, 0x0494, 0x0492, 0x0490, 0x0193, 0x0403, 0x01e4, 0x0048, 0x25cf, 0x25aa, 0x25ab, 0x25a1, 0x04a8, 0x04b2, 0x042a, 0x0126, 0x0124, 0x03e8, 0x0049, 0x042f, 0x0132, 0x042e, 0x00cd, 0x012c, 0x01cf, 0x00ce, 0x0406, 0x0208, 0x00cf, 0x04e4, 0x0130, 0x0130, 0x04d6, 0x0415, 0x2111, 0x00cc, 0x0418, 0x020a, 0x0419, 0x012a, 0x04e2, 0x0401, 0x012e, 0x0399, 0x0196, 0x03aa, 0x038a, 0x0197, 0x0128, 0x0474, 0x0476, 0x004a, 0x0134, 0x0408, 0x004b, 0x04a0, 0x041a, 0x049a, 0x04c3, 0x039a, 0x049e, 0x049c, 0x01e8, 0x0136, 0x0136, 0x0425, 0x03e6, 0x0198, 0x040c, 0x0480, 0x03de, 0x046e, 0x004c, 0x01c7, 0x0139, 0x039b, 0x013d, 0x013b, 0x013b, 0x013f, 0x013f, 0x01c8, 0x0409, 0x0141, 0x004d, 0x019c, 0x039c, 0x004e, 0x01ca, 0x0143, 0x0147, 0x0145, 0x0145, 0x019d, 0x2168, 0x01cb, 0x040a, 0x00d1, 0x039d, 0x004f, 0x0152, 0x00d3, 0x04e8, 0x04ea, 0x014e, 0x01d1, 0x019f, 0x00d4, 0x041e, 0x0150, 0x020c, 0x00d6, 0x04e6, 0x00d2, 0x2126, 0x01a0, 0x0150, 0x01a2, 0x020e, 0x014c, 0x2126, 0x0460, 0x03a9, 0x047a, 0x047c, 0x038f, 0x039f, 0x038c, 0x2160, 0x01ea, 0x01ec, 0x0186, 0x00d8, 0x01fe, 0x01fe, 0x047e, 0x00d5, 0x0050, 0x041f, 0x04a6, 0x03a6, 0x01a4, 0x03a0, 0x03a8, 0x0470, 0x0051, 0x0052, 0x0154, 0x0158, 0x0156, 0x0156, 0x0210, 0x211c, 0x03a1, 0x0212, 0x02b6, 0x0053, 0x015a, 0x03e0, 0x0160, 0x015e, 0x018f, 0x04d8, 0x04da, 0x015c, 0x0218, 0x2166, 0x0428, 0x0429, 0x03e2, 0x04ba, 0x03ec, 0x03a3, 0x2165, 0x042c, 0x03da, 0x0054, 0x03a4, 0x0166, 0x0164, 0x0162, 0x0162, 0x0422, 0x04ac, 0x2169, 0x04b4, 0x0398, 0x01ac, 0x00de, 0x2162, 0x01bc, 0x0184, 0x01a7, 0x01ae, 0x0426, 0x040b, 0x216b, 0x2161, 0x0055, 0x00da, 0x016c, 0x01d3, 0x00db, 0x0423, 0x0170, 0x0214, 0x00dc, 0x01d7, 0x01d9, 0x04f0, 0x01db, 0x01d5, 0x00d9, 0x01af, 0x0170, 0x04f2, 0x0216, 0x0478, 0x016a, 0x04ee, 0x0172, 0x03a5, 0x03d2, 0x03d3, 0x01b1, 0x03ab, 0x03d4, 0x03d2, 0x038e, 0x016e, 0x040e, 0x04ae, 0x04b0, 0x0168, 0x0056, 0x0412, 0x01b2, 0x0057, 0x0174, 0x0058, 0x039e, 0x0059, 0x00dd, 0x0462, 0x0176, 0x0178, 0x042b, 0x04f8, 0x01b3, 0x0407, 0x046a, 0x046c, 0x0466, 0x0468, 0x005a, 0x0179, 0x017d, 0x017b, 0x017b, 0x0417, 0x0498, 0x04de, 0x0396, 0x04c1, 0x0416, 0x0496, 0x04dc, 0x01b5, 0x0061, 0x2701, 0x2721, 0x275e, 0x2761, 0x2762, 0x2763, 0x2764, 0x2710, 0x2765, 0x2766, 0x2767, 0x2660, 0x261b, 0x2665, 0x2666, 0x2663, 0x2709, 0x2708, 0x2707, 0x261e, 0x2460, 0x2461, 0x2462, 0x2463, 0x2464, 0x2465, 0x2466, 0x2467, 0x2468, 0x2469, 0x270c, 0x2776, 0x2777, 0x2778, 0x2779, 0x277a, 0x277b, 0x277c, 0x277d, 0x277e, 0x277f, 0x270d, 0x2780, 0x2781, 0x2782, 0x2783, 0x2784, 0x2785, 0x2786, 0x2787, 0x2788, 0x2789, 0x270e, 0x278a, 0x278b, 0x278c, 0x278d, 0x278e, 0x278f, 0x2790, 0x2791, 0x2792, 0x2793, 0x270f, 0x2794, 0x2192, 0x27a3, 0x2194, 0x2195, 0x2799, 0x279b, 0x279c, 0x279d, 0x279e, 0x2711, 0x279f, 0x27a0, 0x27a1, 0x27a2, 0x27a4, 0x27a5, 0x27a6, 0x27a7, 0x27a8, 0x27a9, 0x2712, 0x27ab, 0x27ad, 0x27af, 0x27b2, 0x27b3, 0x27b5, 0x27b8, 0x27ba, 0x27bb, 0x27bc, 0x2713, 0x27bd, 0x27be, 0x279a, 0x27aa, 0x27b6, 0x27b9, 0x2798, 0x27b4, 0x27b7, 0x27ac, 0x2702, 0x2714, 0x27ae, 0x27b1, 0x2703, 0x2750, 0x2752, 0x276e, 0x2770, 0x2715, 0x2716, 0x2717, 0x2718, 0x2719, 0x271a, 0x271b, 0x271c, 0x2722, 0x2704, 0x2723, 0x2724, 0x2725, 0x2726, 0x2727, 0x2605, 0x2729, 0x272a, 0x272b, 0x272c, 0x260e, 0x272d, 0x272e, 0x272f, 0x2730, 0x2731, 0x2732, 0x2733, 0x2734, 0x2735, 0x2736, 0x2706, 0x2737, 0x2738, 0x2739, 0x273a, 0x273b, 0x273c, 0x273d, 0x273e, 0x273f, 0x2740, 0x271d, 0x2741, 0x2742, 0x2743, 0x2744, 0x2745, 0x2746, 0x2747, 0x2748, 0x2749, 0x274a, 0x271e, 0x274b, 0x25cf, 0x274d, 0x25a0, 0x274f, 0x2751, 0x25b2, 0x25bc, 0x25c6, 0x2756, 0x271f, 0x25d7, 0x2758, 0x2759, 0x275a, 0x276f, 0x2771, 0x2772, 0x2773, 0x2768, 0x2720, 0x2769, 0x276c, 0x276d, 0x276a, 0x276b, 0x2774, 0x2775, 0x275b, 0x275c, 0x275d, 0x00e1, 0x0103, 0x04d1, 0x01ce, 0x00e2, 0x00b4, 0x02cf, 0x0430, 0x0201, 0x00e4, 0x04d3, 0x01df, 0x01e1, 0x00e6, 0x01fd, 0x01e3, 0x2015, 0x20a4, 0x0410, 0x0411, 0x0412, 0x0413, 0x0414, 0x0415, 0x0401, 0x0416, 0x0417, 0x0418, 0x0419, 0x041a, 0x041b, 0x041c, 0x041d, 0x041e, 0x041f, 0x0420, 0x0421, 0x0422, 0x0423, 0x0424, 0x0425, 0x0426, 0x0427, 0x0428, 0x0429, 0x042a, 0x042b, 0x042c, 0x042d, 0x042e, 0x042f, 0x0490, 0x0402, 0x0403, 0x0404, 0x0405, 0x0406, 0x0407, 0x0408, 0x0409, 0x040a, 0x040b, 0x040c, 0x040e, 0x0430, 0x0431, 0x0432, 0x0433, 0x0434, 0x0435, 0x0451, 0x0436, 0x0437, 0x0438, 0x0439, 0x043a, 0x043b, 0x043c, 0x043d, 0x043e, 0x043f, 0x0440, 0x0441, 0x0442, 0x0443, 0x0444, 0x0445, 0x0446, 0x0447, 0x0448, 0x0449, 0x044a, 0x044b, 0x044c, 0x044d, 0x044e, 0x044f, 0x0491, 0x0452, 0x0453, 0x0454, 0x0455, 0x0456, 0x0457, 0x0458, 0x0459, 0x045a, 0x045b, 0x045c, 0x045e, 0x040f, 0x0462, 0x0472, 0x0474, 0x045f, 0x0463, 0x0473, 0x0475, 0x04d9, 0x200e, 0x200f, 0x200d, 0x20aa, 0x02bc, 0x2105, 0x2113, 0x2116, 0x202c, 0x202d, 0x202e, 0x200c, 0x02bd, 0x00e0, 0x04d5, 0x0203, 0x2135, 0x224c, 0x03b1, 0x03ac, 0x0101, 0x0026, 0x2220, 0x2329, 0x232a, 0x212b, 0x0387, 0x0105, 0x02bc, 0x2250, 0x2248, 0x2252, 0x2245, 0x2312, 0x00e5, 0x01fb, 0x2194, 0x21e3, 0x21e0, 0x21e2, 0x21e1, 0x21d4, 0x21d3, 0x21d0, 0x21d2, 0x21d1, 0x2193, 0x2199, 0x2198, 0x21e9, 0x02c5, 0x02c2, 0x02c3, 0x02c4, 0xf8e7, 0x2190, 0x21d0, 0x21cd, 0x21c6, 0x21e6, 0x2192, 0x21cf, 0x21c4, 0x21e8, 0x21e4, 0x21e5, 0x2191, 0x2195, 0x21a8, 0x21a8, 0x2196, 0x21c5, 0x2197, 0x21e7, 0xf8e6, 0x005e, 0x007e, 0x002a, 0x2217, 0x2042, 0x2243, 0x0040, 0x00e3, 0x0062, 0x005c, 0x007c, 0x266c, 0x2235, 0x0431, 0x03b2, 0x03d0, 0x25cf, 0x25c6, 0x25bc, 0x25c4, 0x25c0, 0x25e3, 0x25e2, 0x25ac, 0x25ba, 0x25b6, 0x25aa, 0x263b, 0x25a0, 0x2605, 0x25e4, 0x25e5, 0x25b4, 0x25b2, 0xf8f4, 0x007b, 0xf8f3, 0xf8f2, 0xf8f1, 0x007d, 0xf8fe, 0xf8fd, 0xf8fc, 0x005b, 0xf8f0, 0xf8ef, 0xf8ee, 0x005d, 0xf8fb, 0xf8fa, 0xf8f9, 0x02d8, 0x00a6, 0x0180, 0x0183, 0x2022, 0x25d8, 0x2219, 0x25ce, 0x0063, 0x0107, 0x21ea, 0x2105, 0x02c7, 0x21b5, 0x010d, 0x00e7, 0x0109, 0x010b, 0x010b, 0x00b8, 0x00a2, 0x2103, 0x04bd, 0x0447, 0x04bf, 0x04b7, 0x04f5, 0x04cc, 0x04b9, 0x03c7, 0x0188, 0x25cb, 0x2297, 0x2299, 0x2295, 0x25d0, 0x25d1, 0x02c6, 0x2327, 0x01c2, 0x01c0, 0x01c1, 0x01c3, 0x2663, 0x2663, 0x2667, 0x003a, 0x20a1, 0x20a1, 0x02d1, 0x02d0, 0x002c, 0x02bd, 0x02bb, 0x263c, 0x2245, 0x222e, 0x2303, 0x007f, 0x00a9, 0xf8e9, 0xf6d9, 0x20a2, 0x22cf, 0x22ce, 0x00a4, 0x0064, 0x2020, 0x2021, 0x0485, 0x21d4, 0x21d2, 0x222c, 0x2017, 0x02ba, 0x2016, 0x010f, 0x0111, 0x0434, 0x00b0, 0x03ef, 0x232b, 0x2326, 0x03b4, 0x018d, 0x0385, 0x2666, 0x2662, 0x00a8, 0x0385, 0x00f7, 0x2223, 0x2215, 0x0452, 0x0111, 0x0024, 0x20ab, 0x02d9, 0x0131, 0x22c5, 0x25cc, 0x02d5, 0x018c, 0x01f3, 0x01c6, 0x04e1, 0x0455, 0x045f, 0x0065, 0x00e9, 0x2641, 0x0115, 0x011b, 0x00ea, 0x0454, 0x0205, 0x00eb, 0x0117, 0x0117, 0x0444, 0x00e8, 0x0038, 0x266b, 0x2088, 0x2177, 0x2078, 0x0207, 0x0465, 0x043b, 0x2208, 0x217a, 0x2026, 0x22ee, 0x0113, 0x043c, 0x2014, 0x2205, 0x043d, 0x2013, 0x04a3, 0x014b, 0x04a5, 0x04c8, 0x2002, 0x0119, 0x03b5, 0x03ad, 0x003d, 0x207c, 0x2261, 0x0440, 0x044d, 0x0441, 0x04ab, 0x01aa, 0x212e, 0x03b7, 0x03ae, 0x00f0, 0x01dd, 0x20ac, 0x0021, 0x203c, 0x00a1, 0x2203, 0x01ef, 0x01b9, 0x01ba, 0x0066, 0x2109, 0x03e5, 0x2640, 0xfb00, 0xfb03, 0xfb04, 0xfb01, 0x2012, 0x25a0, 0x25ac, 0x02c9, 0x25c9, 0x0473, 0x0035, 0x215d, 0x2085, 0x2174, 0x2075, 0xfb02, 0x0192, 0x2200, 0x0034, 0x2084, 0x2173, 0x2074, 0x02cb, 0x2044, 0x20a3, 0x0067, 0x01f5, 0x03b3, 0x02e0, 0x03eb, 0x011f, 0x01e7, 0x0123, 0x011d, 0x0123, 0x0121, 0x0121, 0x0433, 0x2251, 0x00df, 0x0495, 0x0493, 0x0491, 0x0453, 0x01be, 0x02c0, 0x02c1, 0x02e4, 0x2207, 0x0060, 0x02ce, 0x003e, 0x2265, 0x22db, 0x2273, 0x2277, 0x2267, 0x01e5, 0x00ab, 0x00bb, 0x2039, 0x203a, 0x0068, 0x04a9, 0x04b3, 0x044a, 0x21bc, 0x21c0, 0x0127, 0x0125, 0x2665, 0x2665, 0x2661, 0x02b1, 0x03e9, 0x2015, 0x2668, 0x2302, 0x02b0, 0x02dd, 0x0195, 0x002d, 0x2010, 0x0069, 0x00ed, 0x044f, 0x012d, 0x01d0, 0x00ee, 0x0456, 0x0209, 0x00ef, 0x04e5, 0x04d7, 0x0435, 0x00ec, 0x0438, 0x020b, 0x0439, 0x0133, 0x02dc, 0x012b, 0x04e3, 0x2253, 0x2206, 0x221e, 0x222b, 0x2321, 0x2321, 0xf8f5, 0x2320, 0x2320, 0x2229, 0x25d8, 0x25d9, 0x263b, 0x0451, 0x012f, 0x03b9, 0x03ca, 0x0390, 0x03af, 0x0129, 0x044e, 0x0475, 0x0477, 0x006a, 0x01f0, 0x0135, 0x0458, 0x02b2, 0x006b, 0x04a1, 0x043a, 0x049b, 0x04c4, 0x03ba, 0x03f0, 0x049f, 0x049d, 0x01e9, 0x0137, 0x0137, 0x0138, 0x0445, 0x03e7, 0x0199, 0x045c, 0x0481, 0x046f, 0x006c, 0x013a, 0x03bb, 0x019b, 0x25ef, 0x019a, 0x013e, 0x013c, 0x013c, 0x0140, 0x0140, 0x003c, 0x2264, 0x22da, 0x2272, 0x2276, 0x2266, 0x20a4, 0x01c9, 0x0459, 0x2227, 0x00ac, 0x2310, 0x2228, 0x017f, 0x25ca, 0x0142, 0x2113, 0x006d, 0x00af, 0x02cd, 0x2642, 0x2642, 0x00b7, 0x2212, 0x2296, 0x02d7, 0x2213, 0x2032, 0x00b5, 0x00b5, 0x226b, 0x226a, 0x03bc, 0x00d7, 0x266a, 0x266b, 0x266d, 0x266f, 0x006e, 0x2207, 0x0144, 0x0149, 0x00a0, 0x0148, 0x0146, 0x0146, 0x20aa, 0x0039, 0x2089, 0x2178, 0x2079, 0x01cc, 0x045a, 0x019e, 0x00a0, 0x220c, 0x2209, 0x2209, 0x2260, 0x226f, 0x2271, 0x2279, 0x2262, 0x226e, 0x2270, 0x2226, 0x2280, 0x2284, 0x2281, 0x2285, 0x207f, 0x00f1, 0x03bd, 0x0023, 0x0374, 0x0375, 0x2116, 0x006f, 0x00f3, 0x04e9, 0x04eb, 0x014f, 0x01d2, 0x00f4, 0x043e, 0x0151, 0x020d, 0x00f6, 0x04e7, 0x0153, 0x02db, 0x00f2, 0x01a1, 0x0151, 0x01a3, 0x020f, 0x014d, 0x03c9, 0x03d6, 0x0461, 0x047b, 0x047d, 0x03ce, 0x03bf, 0x03cc, 0x0031, 0x2024, 0x215b, 0x00bd, 0x2081, 0x00bc, 0x2170, 0x00b9, 0x2153, 0x01eb, 0x01ed, 0x25e6, 0x2325, 0x00aa, 0x00ba, 0x221f, 0x00f8, 0x01ff, 0x01ff, 0x047f, 0x00f5, 0x203e, 0x00af, 0x0070, 0x21df, 0x21de, 0x0484, 0x04c0, 0x00b6, 0x2225, 0x0028, 0xf8ed, 0xf8ec, 0x208d, 0x207d, 0xf8eb, 0x0029, 0xf8f8, 0xf8f7, 0x208e, 0x207e, 0xf8f6, 0x2202, 0x043f, 0x04a7, 0x0025, 0x002e, 0x00b7, 0x22a5, 0x2030, 0x20a7, 0x03c6, 0x03d5, 0x03d5, 0x01a5, 0x03c0, 0x03d6, 0x002b, 0x2295, 0x00b1, 0x02d6, 0x207a, 0x261f, 0x261c, 0x261e, 0x261d, 0x227a, 0x211e, 0x02b9, 0x2035, 0x220f, 0x2305, 0x2318, 0x2282, 0x2283, 0x2237, 0x221d, 0x03c8, 0x0471, 0x0486, 0x0071, 0x2669, 0x003f, 0x00bf, 0x037e, 0x0022, 0x201e, 0x201c, 0x201d, 0x2018, 0x201b, 0x201b, 0x2019, 0x0149, 0x201a, 0x0027, 0x0072, 0x0155, 0x221a, 0xf8e5, 0x2236, 0x0159, 0x0157, 0x0157, 0x0211, 0x203b, 0x2286, 0x2287, 0x00ae, 0xf8e8, 0xf6da, 0x223d, 0x2310, 0x03c1, 0x02b5, 0x03f1, 0x02de, 0x221f, 0x22bf, 0x02da, 0x02bf, 0x02d3, 0x02be, 0x02d2, 0x0213, 0x02b4, 0x0073, 0x015b, 0x0161, 0x015f, 0x04d9, 0x04db, 0x015d, 0x0219, 0x2033, 0x02ca, 0x00a7, 0x003b, 0x0037, 0x215e, 0x2087, 0x2176, 0x2077, 0x00ad, 0x0448, 0x0449, 0x03e3, 0x20aa, 0x20aa, 0x04bb, 0x03ed, 0x03c3, 0x03c2, 0x03c2, 0x03f2, 0x223c, 0x0036, 0x2086, 0x2175, 0x2076, 0x002f, 0x017f, 0x263a, 0x00ad, 0x044c, 0x0020, 0x0020, 0x2660, 0x2660, 0x2664, 0x25a9, 0x25a4, 0x25a6, 0x25a7, 0x25a8, 0x25a5, 0x25a3, 0x00a3, 0x2282, 0x228a, 0x2286, 0x227b, 0x220b, 0x2211, 0x263c, 0x2283, 0x228b, 0x2287, 0x0074, 0x22a4, 0x22a3, 0x03c4, 0x0167, 0x0165, 0x0163, 0x0163, 0x0442, 0x04ad, 0x2121, 0x260e, 0x2179, 0x04b5, 0x2203, 0x2234, 0x03b8, 0x03d1, 0x03d1, 0x01ad, 0x00fe, 0x0482, 0x0033, 0x215c, 0x2083, 0x00be, 0x2172, 0x00b3, 0x02dc, 0x223c, 0x2297, 0x0483, 0x02e5, 0x02e9, 0x02e6, 0x02e8, 0x02e7, 0x01bd, 0x0185, 0x01a8, 0x0384, 0x01ab, 0x2122, 0xf8ea, 0xf6db, 0x25bc, 0x25c4, 0x25ba, 0x25b2, 0x0446, 0x045b, 0x217b, 0x0032, 0x2025, 0x2025, 0x2082, 0x2171, 0x01bb, 0x00b2, 0x2154, 0x0075, 0x00fa, 0x016d, 0x01d4, 0x00fb, 0x0443, 0x0171, 0x0215, 0x00fc, 0x01d8, 0x01da, 0x04f1, 0x01dc, 0x01d6, 0x00f9, 0x01b0, 0x0171, 0x04f3, 0x0217, 0x0479, 0x016b, 0x04ef, 0x005f, 0x2017, 0x222a, 0x2200, 0x0173, 0x03c5, 0x03cb, 0x03b0, 0x03cd, 0x02d4, 0x016f, 0x045e, 0x04af, 0x04b1, 0x0169, 0x0076, 0x0432, 0x2640, 0x007c, 0x02cc, 0x02c8, 0x0077, 0x0175, 0x2118, 0x25e6, 0x25cb, 0x25d9, 0x25c7, 0x25c8, 0x25bf, 0x25bd, 0x25c3, 0x25c1, 0x25b9, 0x25b7, 0x25ab, 0x263a, 0x25a1, 0x2606, 0x260f, 0x25b5, 0x25b3, 0x20a9, 0x02b7, 0x01bf, 0x0078, 0x03be, 0x02e3, 0x0079, 0x00fd, 0x0463, 0x0177, 0x00ff, 0x00a5, 0x044b, 0x04f9, 0x01b4, 0x0457, 0x262f, 0x03f3, 0x037a, 0x01a6, 0x02b8, 0x046b, 0x046d, 0x0467, 0x0469, 0x007a, 0x017a, 0x017e, 0x017c, 0x017c, 0x0437, 0x0499, 0x04df, 0x0030, 0x2080, 0x2070, 0x200c, 0x200b, 0x03b6, 0x04c2, 0x0436, 0x0497, 0x04dd, 0x01b6];

// The order of the bytes of `a` and of `b`: below 0, 0, or above 0.
function order(a: [u8], b: [u8]): i32 {
  let n = a.len().min(b.len());
  for k in 0..n {
    if a[k] != b[k] {
      return a[k] as i32 - b[k] as i32;
    }
  }
  a.len() - b.len()
}

// The code point of the glyph name `name` in `NAMES`, or -1.
function listed(name: [u8]): i32 {
  let low = 0;
  let high = NAMES.len();
  while low < high {
    let mid = (low + high) / 2;
    let way = order(name, NAMES[mid].as_bytes());
    if way == 0 {
      return POINTS[mid];
    }
    if way < 0 {
      high = mid;
    } else {
      low = mid + 1;
    }
  }
  -1
}

// The value of the hexadecimal digit `c`, or -1.
function digit(c: u8): i32 {
  if c >= 48u8 && c <= 57u8 {
    return c as i32 - 48;
  }
  if c >= 65u8 && c <= 70u8 {
    return c as i32 - 55;
  }
  if c >= 97u8 && c <= 102u8 { c as i32 - 87 } else { -1 }
}

// The value of the hexadecimal digits of `b` from `from` to `to`, or -1
// when one of the bytes is not a digit.
function digits(b: [u8], from: i32, to: i32): i32 {
  let value = 0;
  for k in from..to {
    let d = digit(b[k]);
    if d < 0 {
      return -1;
    }
    value = value * 16 + d;
  }
  value
}

// `out` and then the code points of the groups of four digits of `part`
// after its first 3 bytes. A group that is not digits ends them.
function with_groups(own out: i32[], part: [u8]): i32[] {
  let k = 3;
  while k + 4 <= part.len() {
    let value = digits(part, k, k + 4);
    if value < 0 {
      return out;
    }
    out = out.append(value);
    k += 4;
  }
  out
}

// `out` and then the code points of one part of a glyph name.
function with_part(own out: i32[], part: [u8]): i32[] {
  let known = listed(part);
  if known >= 0 {
    return out.append(known);
  }
  let n = part.len();
  if n >= 7 && part[0] == 117u8 && part[1] == 110u8 && part[2] == 105u8 {
    return with_groups(out, part);
  }
  if n >= 5 && n <= 7 && part[0] == 117u8 {
    let value = digits(part, 1, n);
    if value >= 0 {
      return out.append(value);
    }
  }
  out
}

// The code points of the glyph name `name`. A name that the module does
// not know gives none.
function glyph_points(name: string): i32[] {
  let b = name.as_bytes();
  let end = 0;
  while end < b.len() && b[end] != 46u8 {
    end += 1;
  }
  let out: i32[] = [];
  let from = 0;
  for k in 0..end + 1 {
    if k == end || b[k] == 95u8 {
      out = with_part(out, b[from:k]);
      from = k + 1;
    }
  }
  out
}

// The text of the code points `points`.
function points_text(points: [i32]): string {
  let out: char[] = [];
  for p in points {
    if let Some(c) = utf8.char_from_i32(p) {
      out = out.append(c);
    }
  }
  utf8.encode_all(out)
}
```

### Character maps

A font can have a *character map* that gives the text of each code: its `ToUnicode` stream. The map has the syntax of PostScript, and `read.operation_at` reads it as operations.

The operands of `endcodespacerange` are the lowest and the highest code of each length of code. The operands of `endbfchar` are a code and its text. The operands of `endbfrange` are the first code and the last code of a range, and the text of the first code. The last character of that text increases through the range. The text of a range can also be an array with the text of each code.

The text of a code is UTF-16, the most significant byte first.

```fern
<<character maps>>=
// The value of a code with no known text.
pub const UNKNOWN: i32 = cmap.UNKNOWN;

// The text of the keys from `low` to `high`: the key `low + k` has the
// text `before` and then the character `last + k`. A key is a code and the
// number of its bytes.
struct Mapped { low: i64, high: i64, before: string, last: i32 }

// The character map of a font: the lengths of its codes, and the text of
// its codes in the order of their keys.
struct Chars { spaces: cmap.Codes[], maps: Mapped[] }

// The code points of the UTF-16 bytes `bytes`.
function utf16_points(bytes: [u8]): i32[] {
  let marked: u8[] = [254u8, 255u8];
  let out: i32[] = [];
  for c in read.text(marked.concat(bytes)).chars() {
    out = out.append(c as i32);
  }
  out
}

// `maps` and then the text `text` for the keys from `low` to `high`.
function with_mapped(own maps: Mapped[], low: i64, high: i64, text: [u8]): Mapped[] {
  let points = utf16_points(text);
  if points.len() == 0 || high < low {
    return maps;
  }
  let last = points.len() - 1;
  maps.append(Mapped { low: low, high: high, before: points_text(points[0:last]), last: points[last] })
}

// `maps` and then the pairs of a code and its text in `operands`.
function with_pairs(own maps: Mapped[], operands: [pdf.Object]): Mapped[] {
  let k = 0;
  while k + 1 < operands.len() {
    let code = cmap.string_of(operands[k]);
    let key = cmap.key_of(code.len(), cmap.code_of(code));
    maps = with_mapped(maps, key, key, cmap.string_of(operands[k + 1]));
    k += 2;
  }
  maps
}

// `maps` and then one range: the keys from `low` to `high`, and the text
// of the first key or an array with the text of each key.
function with_range(own maps: Mapped[], low: i64, high: i64, text: pdf.Object): Mapped[] {
  if let pdf.List(items) = text {
    for k in 0..items.len() {
      let key = low + k as i64;
      if key <= high {
        maps = with_mapped(maps, key, key, cmap.string_of(items[k]));
      }
    }
    return maps;
  }
  with_mapped(maps, low, high, cmap.string_of(text))
}

// `maps` and then the ranges in `operands`.
function with_ranges(own maps: Mapped[], operands: [pdf.Object]): Mapped[] {
  let k = 0;
  while k + 2 < operands.len() {
    let first = cmap.string_of(operands[k]);
    let low = cmap.key_of(first.len(), cmap.code_of(first));
    let high = cmap.key_of(first.len(), cmap.code_of(cmap.string_of(operands[k + 1])));
    maps = with_range(maps, low, high, operands[k + 2]);
    k += 3;
  }
  maps
}

// `maps` in the order of the first key of each.
function in_order(maps: Mapped[]): Mapped[] {
  let turns: i32[] = [];
  for k in 0..maps.len() {
    turns = turns.append(k);
  }
  let sorted = cmp.sort_by_in_place(turns, (a: i32, b: i32): i32 => {
    let by_key = maps[a].low.cmp(maps[b].low);
    if by_key == 0 { a.cmp(b) } else { by_key }
  });
  let out: Mapped[] = [];
  for k in sorted {
    out = out.append(maps[k]);
  }
  out
}

// The character map in the bytes `stream`.
function chars_of(stream: [u8]): Chars {
  let spaces: cmap.Codes[] = [];
  let maps: Mapped[] = [];
  let at = 0;
  loop {
    let Some(op) = read.operation_at(stream, at) else {
      break;
    };
    at = op.next;
    if op.operator == "endcodespacerange" {
      spaces = cmap.with_spaces(spaces, op.operands);
    } else if op.operator == "endbfchar" {
      maps = with_pairs(maps, op.operands);
    } else if op.operator == "endbfrange" {
      maps = with_ranges(maps, op.operands);
    }
  }
  Chars { spaces: spaces, maps: in_order(maps) }
}

// The last code point of the text that `m` gives to the code `code`.
function (m: Mapped) at(code: i64): i32 {
  let point = m.last as i64 + code - (m.low & 4294967295i64);
  if point > 1114111i64 { UNKNOWN } else { point as i32 }
}

// The index in `maps` of the text of the code `code` of `n` bytes, or -1.
// A map that has the code with a different number of bytes gives that
// text.
function found(maps: [Mapped], n: i32, code: i64): i32 {
  let k = mapped(maps, cmap.key_of(n, code));
  if k >= 0 || maps.len() == 0 {
    return k;
  }
  for other in 1..5 {
    let next = mapped(maps, cmap.key_of(other, code));
    if next >= 0 {
      return next;
    }
  }
  -1
}

// The index in `maps` of the text of the key `key`, or -1.
function mapped(maps: [Mapped], key: i64): i32 {
  let low = 0;
  let high = maps.len();
  while low < high {
    let mid = (low + high) / 2;
    if maps[mid].low <= key {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  if low > 0 && maps[low - 1].high >= key { low - 1 } else { -1 }
}
```

### The widths of the standard fonts

A PDF file can use 14 *standard fonts* with no widths: the reader of the file has their widths. The tables below have those widths in units of 1/1000 of the font size. They are from the font metrics of those fonts.

The four fonts with the name Courier have the width 600 for each glyph. An oblique font with the name Helvetica has the widths of the font that is not oblique. Thus eight tables give the widths of the 14 fonts.

`LATIN` has the characters of the fonts with letters, and each of those fonts has a table of the widths of those characters. The tables of Symbol and of ZapfDingbats have the width of each code in the encoding of the font.

```fern
<<standard widths>>=
// The code points of the characters of the standard Latin fonts, in order.
const LATIN: i32[] = [0x0020, 0x0021, 0x0022, 0x0023, 0x0024, 0x0025, 0x0026, 0x0027, 0x0028, 0x0029, 0x002a, 0x002b, 0x002c, 0x002d, 0x002e, 0x002f, 0x0030, 0x0031, 0x0032, 0x0033, 0x0034, 0x0035, 0x0036, 0x0037, 0x0038, 0x0039, 0x003a, 0x003b, 0x003c, 0x003d, 0x003e, 0x003f, 0x0040, 0x0041, 0x0042, 0x0043, 0x0044, 0x0045, 0x0046, 0x0047, 0x0048, 0x0049, 0x004a, 0x004b, 0x004c, 0x004d, 0x004e, 0x004f, 0x0050, 0x0051, 0x0052, 0x0053, 0x0054, 0x0055, 0x0056, 0x0057, 0x0058, 0x0059, 0x005a, 0x005b, 0x005c, 0x005d, 0x005e, 0x005f, 0x0060, 0x0061, 0x0062, 0x0063, 0x0064, 0x0065, 0x0066, 0x0067, 0x0068, 0x0069, 0x006a, 0x006b, 0x006c, 0x006d, 0x006e, 0x006f, 0x0070, 0x0071, 0x0072, 0x0073, 0x0074, 0x0075, 0x0076, 0x0077, 0x0078, 0x0079, 0x007a, 0x007b, 0x007c, 0x007d, 0x007e, 0x00a0, 0x00a1, 0x00a2, 0x00a3, 0x00a4, 0x00a5, 0x00a6, 0x00a7, 0x00a8, 0x00a9, 0x00aa, 0x00ab, 0x00ac, 0x00ad, 0x00ae, 0x00af, 0x00b0, 0x00b1, 0x00b2, 0x00b3, 0x00b4, 0x00b5, 0x00b6, 0x00b7, 0x00b8, 0x00b9, 0x00ba, 0x00bb, 0x00bc, 0x00bd, 0x00be, 0x00bf, 0x00c0, 0x00c1, 0x00c2, 0x00c3, 0x00c4, 0x00c5, 0x00c6, 0x00c7, 0x00c8, 0x00c9, 0x00ca, 0x00cb, 0x00cc, 0x00cd, 0x00ce, 0x00cf, 0x00d0, 0x00d1, 0x00d2, 0x00d3, 0x00d4, 0x00d5, 0x00d6, 0x00d7, 0x00d8, 0x00d9, 0x00da, 0x00db, 0x00dc, 0x00dd, 0x00de, 0x00df, 0x00e0, 0x00e1, 0x00e2, 0x00e3, 0x00e4, 0x00e5, 0x00e6, 0x00e7, 0x00e8, 0x00e9, 0x00ea, 0x00eb, 0x00ec, 0x00ed, 0x00ee, 0x00ef, 0x00f0, 0x00f1, 0x00f2, 0x00f3, 0x00f4, 0x00f5, 0x00f6, 0x00f7, 0x00f8, 0x00f9, 0x00fa, 0x00fb, 0x00fc, 0x00fd, 0x00fe, 0x00ff, 0x0131, 0x0141, 0x0142, 0x0152, 0x0153, 0x0160, 0x0161, 0x0178, 0x017d, 0x017e, 0x0192, 0x02c6, 0x02c7, 0x02d8, 0x02d9, 0x02da, 0x02db, 0x02dc, 0x02dd, 0x2013, 0x2014, 0x2018, 0x2019, 0x201a, 0x201c, 0x201d, 0x201e, 0x2020, 0x2021, 0x2022, 0x2026, 0x2030, 0x2039, 0x203a, 0x2044, 0x20ac, 0x2122, 0x2212, 0xfb01, 0xfb02];

// The width of each character of `LATIN` in Helvetica.
const SANS_WIDE: i32[] = [278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, 333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584, 278, 333, 556, 556, 556, 556, 260, 556, 333, 737, 370, 556, 584, 333, 737, 333, 400, 584, 333, 333, 333, 556, 537, 278, 333, 333, 365, 556, 834, 834, 834, 611, 667, 667, 667, 667, 667, 667, 1000, 722, 667, 667, 667, 667, 278, 278, 278, 278, 722, 722, 778, 778, 778, 778, 778, 584, 778, 722, 722, 722, 722, 667, 667, 611, 556, 556, 556, 556, 556, 556, 889, 500, 556, 556, 556, 556, 278, 278, 278, 278, 556, 556, 556, 556, 556, 556, 556, 584, 611, 556, 556, 556, 556, 500, 556, 500, 278, 556, 222, 1000, 944, 667, 500, 667, 611, 500, 556, 333, 333, 333, 333, 333, 333, 333, 333, 556, 1000, 222, 222, 222, 333, 333, 333, 556, 556, 350, 1000, 1000, 333, 333, 167, 556, 1000, 584, 500, 500];

// The width of each character of `LATIN` in Helvetica-Bold.
const SANS_BOLD_WIDE: i32[] = [278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611, 975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556, 333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584, 278, 333, 556, 556, 556, 556, 280, 556, 333, 737, 370, 556, 584, 333, 737, 333, 400, 584, 333, 333, 333, 611, 556, 278, 333, 333, 365, 556, 834, 834, 834, 611, 722, 722, 722, 722, 722, 722, 1000, 722, 667, 667, 667, 667, 278, 278, 278, 278, 722, 722, 778, 778, 778, 778, 778, 584, 778, 722, 722, 722, 722, 667, 667, 611, 556, 556, 556, 556, 556, 556, 889, 556, 556, 556, 556, 556, 278, 278, 278, 278, 611, 611, 611, 611, 611, 611, 611, 584, 611, 611, 611, 611, 611, 556, 611, 556, 278, 611, 278, 1000, 944, 667, 556, 667, 611, 500, 556, 333, 333, 333, 333, 333, 333, 333, 333, 556, 1000, 278, 278, 278, 500, 500, 500, 556, 556, 350, 1000, 1000, 333, 333, 167, 556, 1000, 584, 611, 611];

// The width of each character of `LATIN` in Times-Roman.
const SERIF_WIDE: i32[] = [250, 333, 408, 500, 500, 833, 778, 180, 333, 333, 500, 564, 250, 333, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 278, 278, 564, 564, 564, 444, 921, 722, 667, 667, 722, 611, 556, 722, 722, 333, 389, 722, 611, 889, 722, 722, 556, 722, 667, 556, 611, 722, 722, 944, 722, 722, 611, 333, 278, 333, 469, 500, 333, 444, 500, 444, 500, 444, 333, 500, 500, 278, 278, 500, 278, 778, 500, 500, 500, 500, 333, 389, 278, 500, 500, 722, 500, 500, 444, 480, 200, 480, 541, 250, 333, 500, 500, 500, 500, 200, 500, 333, 760, 276, 500, 564, 333, 760, 333, 400, 564, 300, 300, 333, 500, 453, 250, 333, 300, 310, 500, 750, 750, 750, 444, 722, 722, 722, 722, 722, 722, 889, 667, 611, 611, 611, 611, 333, 333, 333, 333, 722, 722, 722, 722, 722, 722, 722, 564, 722, 722, 722, 722, 722, 722, 556, 500, 444, 444, 444, 444, 444, 444, 667, 444, 444, 444, 444, 444, 278, 278, 278, 278, 500, 500, 500, 500, 500, 500, 500, 564, 500, 500, 500, 500, 500, 500, 500, 500, 278, 611, 278, 889, 722, 556, 389, 722, 611, 444, 500, 333, 333, 333, 333, 333, 333, 333, 333, 500, 1000, 333, 333, 333, 444, 444, 444, 500, 500, 350, 1000, 1000, 333, 333, 167, 500, 980, 564, 556, 556];

// The width of each character of `LATIN` in Times-Bold.
const SERIF_BOLD_WIDE: i32[] = [250, 333, 555, 500, 500, 1000, 833, 278, 333, 333, 500, 570, 250, 333, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 333, 333, 570, 570, 570, 500, 930, 722, 667, 722, 722, 667, 611, 778, 778, 389, 500, 778, 667, 944, 722, 778, 611, 778, 722, 556, 667, 722, 722, 1000, 722, 722, 667, 333, 278, 333, 581, 500, 333, 500, 556, 444, 556, 444, 333, 500, 556, 278, 333, 556, 278, 833, 556, 500, 556, 556, 444, 389, 333, 556, 500, 722, 500, 500, 444, 394, 220, 394, 520, 250, 333, 500, 500, 500, 500, 220, 500, 333, 747, 300, 500, 570, 333, 747, 333, 400, 570, 300, 300, 333, 556, 540, 250, 333, 300, 330, 500, 750, 750, 750, 500, 722, 722, 722, 722, 722, 722, 1000, 722, 667, 667, 667, 667, 389, 389, 389, 389, 722, 722, 778, 778, 778, 778, 778, 570, 778, 722, 722, 722, 722, 722, 611, 556, 500, 500, 500, 500, 500, 500, 722, 444, 444, 444, 444, 444, 278, 278, 278, 278, 500, 556, 500, 500, 500, 500, 500, 570, 500, 556, 556, 556, 556, 500, 556, 500, 278, 667, 278, 1000, 722, 556, 389, 722, 667, 444, 500, 333, 333, 333, 333, 333, 333, 333, 333, 500, 1000, 333, 333, 333, 500, 500, 500, 500, 500, 350, 1000, 1000, 333, 333, 167, 500, 1000, 570, 556, 556];

// The width of each character of `LATIN` in Times-Italic.
const SERIF_ITALIC_WIDE: i32[] = [250, 333, 420, 500, 500, 833, 778, 214, 333, 333, 500, 675, 250, 333, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 333, 333, 675, 675, 675, 500, 920, 611, 611, 667, 722, 611, 611, 722, 722, 333, 444, 667, 556, 833, 667, 722, 611, 722, 611, 500, 556, 722, 611, 833, 611, 556, 556, 389, 278, 389, 422, 500, 333, 500, 500, 444, 500, 444, 278, 500, 500, 278, 278, 444, 278, 722, 500, 500, 500, 500, 389, 389, 278, 500, 444, 667, 444, 444, 389, 400, 275, 400, 541, 250, 389, 500, 500, 500, 500, 275, 500, 333, 760, 276, 500, 675, 333, 760, 333, 400, 675, 300, 300, 333, 500, 523, 250, 333, 300, 310, 500, 750, 750, 750, 500, 611, 611, 611, 611, 611, 611, 889, 667, 611, 611, 611, 611, 333, 333, 333, 333, 722, 667, 722, 722, 722, 722, 722, 675, 722, 722, 722, 722, 722, 556, 611, 500, 500, 500, 500, 500, 500, 500, 667, 444, 444, 444, 444, 444, 278, 278, 278, 278, 500, 500, 500, 500, 500, 500, 500, 675, 500, 500, 500, 500, 500, 444, 500, 444, 278, 556, 278, 944, 667, 500, 389, 556, 556, 389, 500, 333, 333, 333, 333, 333, 333, 333, 333, 500, 889, 333, 333, 333, 556, 556, 556, 500, 500, 350, 889, 1000, 333, 333, 167, 500, 980, 675, 500, 500];

// The width of each character of `LATIN` in Times-BoldItalic.
const SERIF_BOLD_ITALIC_WIDE: i32[] = [250, 389, 555, 500, 500, 833, 778, 278, 333, 333, 500, 570, 250, 333, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 333, 333, 570, 570, 570, 500, 832, 667, 667, 667, 722, 667, 667, 722, 778, 389, 500, 667, 611, 889, 722, 722, 611, 722, 667, 556, 611, 722, 667, 889, 667, 611, 611, 333, 278, 333, 570, 500, 333, 500, 500, 444, 500, 444, 333, 500, 556, 278, 278, 500, 278, 778, 556, 500, 500, 500, 389, 389, 278, 556, 444, 667, 500, 444, 389, 348, 220, 348, 570, 250, 389, 500, 500, 500, 500, 220, 500, 333, 747, 266, 500, 606, 333, 747, 333, 400, 570, 300, 300, 333, 576, 500, 250, 333, 300, 300, 500, 750, 750, 750, 500, 667, 667, 667, 667, 667, 667, 944, 667, 667, 667, 667, 667, 389, 389, 389, 389, 722, 722, 722, 722, 722, 722, 722, 570, 722, 722, 722, 722, 722, 611, 611, 500, 500, 500, 500, 500, 500, 500, 722, 444, 444, 444, 444, 444, 278, 278, 278, 278, 500, 556, 500, 500, 500, 500, 500, 570, 500, 556, 556, 556, 556, 444, 500, 444, 278, 611, 278, 944, 722, 556, 389, 611, 611, 389, 500, 333, 333, 333, 333, 333, 333, 333, 333, 500, 1000, 333, 333, 333, 500, 500, 500, 500, 500, 350, 1000, 1000, 333, 333, 167, 500, 1000, 606, 556, 556];

// The width of each code of Symbol.
const SYMBOL_WIDE: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 250, 333, 713, 500, 549, 833, 778, 439, 333, 333, 500, 549, 250, 549, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 278, 278, 549, 549, 549, 444, 549, 722, 667, 722, 612, 611, 763, 603, 722, 333, 631, 722, 686, 889, 722, 722, 768, 741, 556, 592, 611, 690, 439, 768, 645, 795, 611, 333, 863, 333, 658, 500, 500, 631, 549, 549, 494, 439, 521, 411, 603, 329, 603, 549, 549, 576, 521, 549, 549, 521, 549, 603, 439, 576, 713, 686, 493, 686, 494, 480, 200, 480, 549, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 750, 620, 247, 549, 167, 713, 500, 753, 753, 753, 753, 1042, 987, 603, 987, 603, 400, 549, 411, 549, 549, 713, 494, 460, 549, 549, 549, 549, 1000, 603, 1000, 658, 823, 686, 795, 987, 768, 768, 823, 768, 768, 713, 713, 713, 713, 713, 713, 713, 768, 713, 790, 790, 890, 823, 549, 250, 713, 603, 603, 1042, 987, 603, 987, 603, 494, 329, 790, 790, 786, 713, 384, 384, 384, 384, 384, 384, 494, 494, 494, 494, 0, 329, 274, 686, 686, 686, 384, 384, 384, 384, 384, 384, 494, 494, 494, 0];

// The width of each code of ZapfDingbats.
const DINGBATS_WIDE: i32[] = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 278, 974, 961, 974, 980, 719, 789, 790, 791, 690, 960, 939, 549, 855, 911, 933, 911, 945, 974, 755, 846, 762, 761, 571, 677, 763, 760, 759, 754, 494, 552, 537, 577, 692, 786, 788, 788, 790, 793, 794, 816, 823, 789, 841, 823, 833, 816, 831, 923, 744, 723, 749, 790, 792, 695, 776, 768, 792, 759, 707, 708, 682, 701, 826, 815, 789, 789, 707, 687, 696, 689, 786, 787, 713, 791, 785, 791, 873, 761, 762, 762, 759, 759, 892, 892, 788, 784, 438, 138, 277, 415, 392, 392, 668, 668, 0, 390, 390, 317, 317, 276, 276, 509, 509, 410, 410, 234, 234, 334, 334, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 732, 544, 544, 910, 667, 760, 760, 776, 595, 694, 626, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 788, 894, 838, 1016, 458, 748, 924, 748, 918, 927, 928, 928, 834, 873, 828, 924, 924, 917, 930, 931, 463, 883, 836, 836, 867, 867, 696, 696, 874, 0, 874, 760, 946, 771, 865, 771, 888, 967, 888, 831, 873, 927, 970, 918, 0];

// The family of a font.
@derive(cmp.Eq)
pub enum Family { Sans, Serif, Mono, Symbol, Dingbats }

// The family of a font, and whether the font is bold or italic.
pub struct Look { family: Family, bold: bool, italic: bool }

// The family that the start of the font name `lower` tells. The name is
// in lower case.
function family_named(lower: string): Option[Family] {
  if lower.starts_with("courier") {
    return Some(Mono);
  }
  if lower.starts_with("helvetica") || lower.starts_with("arial") {
    return Some(Sans);
  }
  if lower.starts_with("times") {
    return Some(Serif);
  }
  if lower.starts_with("symbol") {
    return Some(Symbol);
  }
  if lower.starts_with("zapfdingbats") { Some(Dingbats) } else { None }
}

// The family that the flags `flags` of a font descriptor tell.
function family_flagged(flags: i32): Family {
  if (flags & 1) != 0 {
    return Mono;
  }
  if (flags & 2) != 0 { Serif } else { Sans }
}

// The look of the font with the name `base` and the flags `flags`.
function look_of(base: string, flags: i32): Look {
  let lower = base.to_ascii_lower();
  Look {
    family: family_named(lower).unwrap_or(family_flagged(flags)),
    bold: lower.contains("bold") || (flags & 262144) != 0,
    italic: lower.contains("italic") || lower.contains("oblique") || (flags & 64) != 0,
  }
}

// The index of `point` in `LATIN`, or -1.
function latin_index(point: i32): i32 {
  let low = 0;
  let high = LATIN.len();
  while low < high {
    let mid = (low + high) / 2;
    if LATIN[mid] < point {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  if low < LATIN.len() && LATIN[low] == point { low } else { -1 }
}

// The width of the character `point` in `wide`, which has the width of
// each character of `LATIN`. A character that is not there gives -1.
function latin_width(wide: [i32], point: i32): i32 {
  let k = latin_index(point);
  if k < 0 { -1 } else { wide[k] }
}

// The width of the character `point` of the code `code`. `points` has
// the character of each code of a font, and `wide` has the width of each
// code. A character that the font does not have gives -1.
function coded_width(points: [i32], wide: [i32], code: i32, point: i32): i32 {
  if point <= 0 {
    return -1;
  }
  if points[code] == point {
    return wide[code];
  }
  for other in 32..256 {
    if points[other] == point {
      return wide[other];
    }
  }
  -1
}

// The table of the widths of the standard font of `l` with letters and
// with widths that are not all the same.
function (l: Look) latin(): i32[] {
  if let Sans = l.family {
    return if l.bold { SANS_BOLD_WIDE } else { SANS_WIDE };
  }
  if l.bold {
    return if l.italic { SERIF_BOLD_ITALIC_WIDE } else { SERIF_BOLD_WIDE };
  }
  if l.italic { SERIF_ITALIC_WIDE } else { SERIF_WIDE }
}

// The width of the character `point` of the code `code` in the standard
// font of `l`, or -1.
function (l: Look) standard_width(code: i32, point: i32): i32 {
  match l.family {
    Mono => {
      return 600;
    },
    Symbol => {
      return coded_width(SYMBOL, SYMBOL_WIDE, code, point);
    },
    Dingbats => {
      return coded_width(DINGBATS, DINGBATS_WIDE, code, point);
    },
    Sans => {
      return latin_width(l.latin(), point);
    },
    Serif => {
      return latin_width(l.latin(), point);
    }
  }
}

// The width of each code of the standard font of `l`, in units of the
// font size. `encoded` has the character of each code, and a code with
// no width has `other`.
function (l: Look) standard_widths(encoded: [i32], other: f64): f64[] {
  let out: f64[] = [];
  for code in 0..256 {
    let w = l.standard_width(code, encoded[code]);
    out = out.append(if w < 0 { other } else { w as f64 * 0.001 });
  }
  out
}
```

### Fonts

A *simple font* has codes of one byte. Its encoding gives a glyph name to each code, and a character map can give the text of a code directly. A *composite font* has codes of one to four bytes, and only a character map or the name of its encoding gives the text.

The value of a code in a `Font` is a code point. A value below 0 is the index of a text of more than one character, counted from -1. The value 0 is a code with no text.

The width of a glyph moves the next glyph. A font gives its widths in units of 1/1000 of the font size.

```fern
<<fonts>>=
// The width of the glyphs of the character identifiers from `low` to
// `high`.
struct Wide { low: i32, high: i32, width: f64 }

// The metrics for vertical text of the glyphs of the character
// identifiers from `low` to `high`, as `Vertical` has them.
struct Tall { low: i32, high: i32, fall: f64, x: f64, y: f64 }

// The metrics of a glyph for vertical text, in units of the font size.
// `fall` is the move of the text after the glyph, and it is below 0 for
// a move down the page. (`x`, `y`) is the place of the origin of the
// glyph for vertical text, from its origin for horizontal text.
pub struct Vertical { fall: f64, x: f64, y: f64 }

// A font of a document.
pub struct Font {
  composite: bool,
  vertical: bool,
  // The value of each of the 256 codes of a simple font.
  values: i32[],
  texts: string[],
  // The value of each code from the encoding of a simple font only,
  // with no character map.
  encoded: i32[],
  // The glyph name that the `Differences` array of the encoding gives to
  // each code of a simple font, or "".
  names: string[],
  // Whether the encoding of a simple font names a base encoding.
  based: bool,
  look: Look,
  // The widths of the codes of a simple font from `first`, and the width
  // of each other code.
  first: i32,
  widths: f64[],
  other: f64,
  // The lengths and the character identifiers of the codes of a
  // composite font, and the characters of those identifiers.
  codes: cmap.CodeMap,
  ids: cmap.Texts,
  maps: Mapped[],
  // Whether a code is a code unit of UTF-16.
  direct: bool,
  wides: Wide[],
  // The metrics of a vertical font. `above` and `fall` are the `y` and
  // the `fall` of each glyph that `talls` does not have.
  above: f64,
  fall: f64,
  talls: Tall[],
  // The parts of the font size above the baseline and below it. The
  // descent is below 0.
  ascent: f64,
  descent: f64,
}

// The base font name `name` with no subset tag: the six letters and the
// `+` before the name.
function family(name: string): string {
  let b = name.as_bytes();
  if b.len() > 7 && b[6] == 43u8 {
    return utf8.from_bytes_lossy(b[7:b.len()]);
  }
  name
}

// The table of the encoding with the name `name`. A font with no such
// encoding has the table of its own name, or `usual`.
function table_of(name: string, base: string, usual: i32[]): i32[] {
  if name == "WinAnsiEncoding" {
    return WIN;
  }
  if name == "MacRomanEncoding" {
    return MAC;
  }
  if name == "StandardEncoding" {
    return STANDARD;
  }
  if base == "Symbol" {
    return SYMBOL;
  }
  if base == "ZapfDingbats" { DINGBATS } else { usual }
}

// The code of the code point `point` in `MacRomanEncoding`, or 0.
pub function mac_code(point: i32): i32 {
  for code in 32..256 {
    if point > 0 && MAC[code] == point {
      return code;
    }
  }
  0
}

// The values of a table of code points: a code with no character has the
// value `UNKNOWN`.
function values_of(table: [i32]): i32[] {
  let out: i32[] = [];
  for point in table {
    out = out.append(if point == 0 { UNKNOWN } else { point });
  }
  out
}

// The values and the texts of a simple font, while its encoding is read.
struct Values { values: i32[], texts: string[] }

// `v` with the code points `points` for the code `code`.
function (own v: Values) with_points(code: i32, points: [i32]): Values {
  if code < 0 || code > 255 {
    return v;
  }
  let Values { values, texts } = v;
  if points.len() == 1 {
    return Values { values: values.with(code, points[0]), texts: texts };
  }
  if points.len() == 0 {
    return Values { values: values.with(code, UNKNOWN), texts: texts };
  }
  let more = texts.append(points_text(points));
  Values { values: values.with(code, -more.len()), texts: more }
}

// `v` with the glyph names of `differences`: an integer is the code of
// the name after it, and each more name is the next code.
function (own v: Values) with_differences(differences: pdf.Object): Values {
  let pdf.List(items) = differences else {
    return v;
  };
  let code = 0;
  for item in items {
    if let pdf.Name(name) = item {
      v = v.with_points(code, glyph_points(name));
      code += 1;
    } else {
      code = read.int_of(item, code).max(0).min(256);
    }
  }
  v
}

// The glyph name that `differences` gives to each of the 256 codes, or
// "" for a code with no name.
function names_of(differences: pdf.Object): string[] {
  let out: string[] = [];
  for code in 0..256 {
    out = out.append("");
  }
  let pdf.List(items) = differences else {
    return out;
  };
  let code = 0;
  for item in items {
    if let pdf.Name(name) = item {
      out = if code < 256 { out.with(code, name) } else { out };
      code += 1;
    } else {
      code = read.int_of(item, code).max(0).min(256);
    }
  }
  out
}

// The code point of the glyph name `name`. A name that the module does
// not know gives `UNKNOWN`, and so does a name of more than one code
// point.
pub function name_point(name: string): i32 {
  let points = glyph_points(name);
  if points.len() == 1 { points[0] } else { UNKNOWN }
}

// `v` with the text that the character map `maps` gives to the codes of
// one byte.
function (own v: Values) with_maps(maps: [Mapped]): Values {
  for code in 0..256 {
    let k = found(maps, 1, code as i64);
    if k >= 0 {
      let m = maps[k];
      let points: i32[] = [];
      for c in m.before.chars() {
        points = points.append(c as i32);
      }
      v = v.with_points(code, points.append(m.at(code as i64)));
    }
  }
  v
}

// The character map of the font `dict`, and `budget` less the cost of the
// read and the bytes of its stream. A font with no such stream, and a
// budget below 0, give an empty map.
function chars_in(d: read.Document, dict: pdf.Object, budget: i64): (Chars, i64) {
  let none = Chars { spaces: [], maps: [] };
  let pdf.Ref(number) = read.get(dict, "ToUnicode") else {
    return (none, budget);
  };
  if budget < 0i64 {
    return (none, budget);
  }
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  if let Ok(data) = stream {
    return (chars_of(data.bytes), budget - cost - data.bytes.len() as i64);
  }
  (none, budget - cost)
}

// The widths of the simple font `dict` in units of the font size, and the
// width of a code that the array does not have. Also the cost of the
// read.
function widths_of(d: read.Document, dict: pdf.Object, base: string): (f64[], f64, i64) {
  let unit = 0.001;
  let (matrix, cost) = d.get_with_cost(dict, "FontMatrix");
  if let pdf.List(six) = matrix {
    if six.len() == 6 && read.name_of(read.get(dict, "Subtype")) == "Type3" {
      unit = read.real(six[0]);
    }
  }
  let out: f64[] = [];
  let (widths, more) = d.get_with_cost(dict, "Widths");
  cost += more;
  let pdf.List(items) = widths else {
    return (out, if base.starts_with("Courier") { 0.6 } else { 0.5 }, cost);
  };
  cost += items.len() as i64;
  for item in items {
    let (width, read_cost) = d.resolved_within(item, cost);
    out = out.append(read.real(width) * unit);
    cost += read_cost;
  }
  let (descriptor, third) = d.get_with_cost(dict, "FontDescriptor");
  let (missing, fourth) = d.get_with_cost(descriptor, "MissingWidth");
  (out, read.real(missing) * unit, cost + third + fourth)
}

// The name of the encoding `encoding` of a simple font, or of its base
// encoding, and the cost of the read.
function encoding_name(d: read.Document, encoding: pdf.Object): (string, i64) {
  let named = read.name_of(encoding);
  if named != "" {
    return (named, 0i64);
  }
  let (base, cost) = d.get_with_cost(encoding, "BaseEncoding");
  (read.name_of(base), cost)
}

// The ascent and the descent of a font with no such number.
const ASCENT: f64 = 0.8;

const DESCENT: f64 = -0.2;

// The part `x` of the font size above the baseline or below it, or
// `usual` for a part that a font cannot have.
function height_of(x: f64, usual: f64): f64 {
  let part = x.abs() * 0.001;
  if !(part > 0.0) || part > 2.0 {
    return usual;
  }
  if usual < 0.0 { -part } else { part }
}

// What the font descriptor of a font gives, with the name of the font
// with no subset tag.
struct Described { base: string, look: Look, ascent: f64, descent: f64 }

// What the font `dict` has in its font descriptor, and the cost of the
// read. `holder` is the dictionary with the font descriptor of the font.
function described(d: read.Document, dict: pdf.Object, holder: pdf.Object): (Described, i64) {
  let (name, first) = d.get_with_cost(dict, "BaseFont");
  let (descriptor, second) = d.get_with_cost(holder, "FontDescriptor");
  let (flags, third) = d.get_with_cost(descriptor, "Flags");
  let (up, fourth) = d.get_with_cost(descriptor, "Ascent");
  let (down, fifth) = d.get_with_cost(descriptor, "Descent");
  let base = family(read.name_of(name));
  let out = Described { base: base, look: look_of(base, read.int_of(flags, 0)), ascent: height_of(read.real(up), ASCENT), descent: height_of(read.real(down), DESCENT) };
  (out, first + second + third + fourth + fifth)
}

// The simple font `dict`, with the character map `chars`, and the cost of
// the read.
function simple(d: read.Document, dict: pdf.Object, chars: Chars): (Font, i64) {
  let (about, first) = described(d, dict, dict);
  let (base, look) = (about.base, about.look);
  let usual = if read.name_of(read.get(dict, "Subtype")) == "TrueType" { WIN } else { STANDARD };
  let (encoding, second) = d.get_with_cost(dict, "Encoding");
  let (named, third) = encoding_name(d, encoding);
  let start = Values { values: values_of(table_of(named, base, usual)), texts: [] };
  let (differences, fourth) = d.get_with_cost(encoding, "Differences");
  let named_values = start.with_differences(differences);
  let encoded = named_values.values;
  let Values { values, texts } = named_values.with_maps(chars.maps);
  let (given, other, fifth) = widths_of(d, dict, base);
  let (first_code, sixth) = d.get_with_cost(dict, "FirstChar");
  let standard = given.len() == 0 && family_named(base.to_ascii_lower()).is_some();
  let widths = if standard { look.standard_widths(encoded, other) } else { given };
  let font = Font {
    composite: false,
    vertical: false,
    values: values,
    texts: texts,
    encoded: encoded,
    names: names_of(differences),
    based: named == "WinAnsiEncoding" || named == "MacRomanEncoding" || named == "StandardEncoding",
    look: look,
    first: if standard { 0 } else { read.int_of(first_code, 0).max(0).min(256) },
    widths: widths,
    other: other,
    codes: cmap.bare([], false),
    ids: cmap.no_texts(),
    maps: [],
    direct: false,
    wides: [],
    above: ABOVE,
    fall: -1.0,
    talls: [],
    ascent: about.ascent,
    descent: about.descent,
  };
  (font, first + second + third + fourth + fifth + sixth)
}

// The character identifier `o`, or `otherwise`: from 0 to 16777215.
function identifier(o: pdf.Object, otherwise: i32): i32 {
  read.int_of(o, otherwise).max(0).min(16777215)
}

// `wides` and then the widths in `items` from `k` for the identifiers
// from `first`: an array of widths, or a last identifier and one width.
// Also the number of the items that the widths used.
function with_wides(own wides: Wide[], items: [pdf.Object], k: i32, first: i32): (Wide[], i32) {
  if let pdf.List(each) = items[k] {
    for n in 0..each.len() {
      wides = wides.append(Wide { low: first + n, high: first + n, width: read.real(each[n]) * 0.001 });
    }
    return (wides, 1);
  }
  if k + 1 < items.len() {
    wides = wides.append(Wide { low: first, high: identifier(items[k], first), width: read.real(items[k + 1]) * 0.001 });
  }
  (wides, 2)
}

// The widths of the `W` array `o`, in the order of their identifiers.
function wides_of(o: pdf.Object): Wide[] {
  let wides: Wide[] = [];
  let pdf.List(items) = o else {
    return wides;
  };
  let k = 0;
  while k + 1 < items.len() {
    let (next, used) = with_wides(wides, items, k + 1, identifier(items[k], 0));
    wides = next;
    k += 1 + used;
  }
  cmp.sort_by_in_place(wides, (a: Wide, b: Wide): i32 => a.low.cmp(b.low))
}

// The part of an em from the origin of a glyph for vertical text down to
// its baseline, in a font with no `DW2` array.
const ABOVE: f64 = 0.88;

// The `y` and the `fall` of the `DW2` array `o`. An object that is not an
// array of two numbers gives the usual numbers.
function usual_tall(o: pdf.Object): (f64, f64) {
  if let pdf.List(two) = o {
    if two.len() == 2 {
      return (read.real(two[0]) * 0.001, read.real(two[1]) * 0.001);
    }
  }
  (ABOVE, -1.0)
}

// The three numbers of `items` from `k` as the metrics of the
// identifiers from `low` to `high`.
function tall_of(items: [pdf.Object], k: i32, low: i32, high: i32): Tall {
  Tall { low: low, high: high, fall: read.real(items[k]) * 0.001, x: read.real(items[k + 1]) * 0.001, y: read.real(items[k + 2]) * 0.001 }
}

// `talls` and then the metrics in `items` from `k` for the identifiers
// from `first`: an array with three numbers for each identifier, or a
// last identifier and three numbers. Also the number of the items that
// the metrics used.
function with_talls(own talls: Tall[], items: [pdf.Object], k: i32, first: i32): (Tall[], i32) {
  if let pdf.List(each) = items[k] {
    for n in 0..each.len() / 3 {
      talls = talls.append(tall_of(each, 3 * n, first + n, first + n));
    }
    return (talls, 1);
  }
  if k + 3 < items.len() {
    talls = talls.append(tall_of(items, k + 1, first, identifier(items[k], first)));
  }
  (talls, 4)
}

// The metrics of the `W2` array `o`, in the order of their identifiers.
function talls_of(o: pdf.Object): Tall[] {
  let talls: Tall[] = [];
  let pdf.List(items) = o else {
    return talls;
  };
  let k = 0;
  while k + 1 < items.len() {
    let (next, used) = with_talls(talls, items, k + 1, identifier(items[k], 0));
    talls = next;
    k += 1 + used;
  }
  cmp.sort_by_in_place(talls, (a: Tall, b: Tall): i32 => a.low.cmp(b.low))
}

// The most maps that a stream can start from, one after the other.
const PARENTS: i32 = 4;

// The character map `encoding` of a composite font: a name or a stream.
// Also the cost of the read, which is not more than `budget` by much. A
// name that is not known gives `None`. `depth` is the count of the maps
// that started from this one.
function codes_of(d: read.Document, encoding: pdf.Object, budget: i64, depth: i32): (Option[cmap.CodeMap], i64) {
  let pdf.Ref(number) = encoding else {
    let found = cmap.known(read.name_of(encoding));
    let cost = if let Some(m) = found { m.cost() } else { 0i64 };
    return (found, cost);
  };
  if budget < 0i64 || depth > PARENTS {
    return (None, 0i64);
  }
  let (stream, first) = d.stream_with_cost(number, d.limit);
  let Ok(data) = stream else {
    let (value, second) = d.resolved_with_cost(encoding);
    let found = cmap.known(read.name_of(value));
    let third = if let Some(m) = found { m.cost() } else { 0i64 };
    return (found, first + second + third);
  };
  let cost = first + data.bytes.len() as i64;
  let (dict, second) = d.object_with_cost(number);
  let (parent, third) = codes_of(d, read.get(dict, "UseCMap"), budget - cost - second, depth + 1);
  let m = cmap.read_map(data.bytes, parent);
  let upright = m.vertical || read.int_of(read.get(dict, "WMode"), 0) == 1;
  (Some(cmap.CodeMap { ...m, vertical: upright }), cost + second + third + m.cost())
}

// The characters of the identifiers of a font, and the cost of the read.
// `collection` is the collection of its character map, or "". The font
// below it, `below`, then gives the name of its collection.
function ids_of(d: read.Document, below: pdf.Object, collection: string, budget: i64): (cmap.Texts, i64) {
  let name = collection;
  let cost = 0i64;
  if name == "" {
    let (system, first) = d.get_with_cost(below, "CIDSystemInfo");
    let (ordering, second) = d.get_with_cost(system, "Ordering");
    name = utf8.from_bytes_lossy(cmap.string_of(ordering));
    cost = first + second;
  }
  if budget >= cost {
    if let Some(ids) = cmap.texts(name) {
      return (ids, cost + ids.points.len() as i64 / 16i64);
    }
  }
  (cmap.no_texts(), cost)
}

// The width of a glyph with no width of its own, from the `DW` value
// `o`.
function usual_width(o: pdf.Object): f64 {
  if let pdf.Null = o {
    return 1.0;
  }
  read.real(o) * 0.001
}

// The font below the composite font `dict`, and the cost of the read.
pub function below_of(d: read.Document, dict: pdf.Object): (pdf.Object, i64) {
  let (fonts, cost) = d.get_with_cost(dict, "DescendantFonts");
  if let pdf.List(all) = fonts {
    if all.len() > 0 {
      let (below, more) = d.resolved_with_cost(all[0]);
      return (below, cost + more);
    }
  }
  (pdf.Null, cost)
}

// The composite font `dict`, with the character map `chars`, and the cost
// of the read.
function composite(d: read.Document, dict: pdf.Object, chars: Chars, budget: i64): (Font, i64) {
  let encoding = read.get(dict, "Encoding");
  let (named, first) = d.resolved_with_cost(encoding);
  let name = read.name_of(named);
  let (below, second) = below_of(d, dict);
  let (found, third) = codes_of(d, encoding, budget, 0);
  let direct = name.contains("UCS2") || name.contains("UTF16");
  let codes = found.unwrap_or(cmap.bare(if direct { [] } else { chars.spaces }, name.ends_with("-V")));
  let (ids, ninth) = ids_of(d, below, codes.collection, budget - first - second - third);
  let (usual, fourth) = d.get_with_cost(below, "DW");
  let (wides, fifth) = d.get_with_cost(below, "W");
  let (about, sixth) = described(d, dict, below);
  let vertical = codes.vertical;
  let (falls, seventh) = if vertical { d.get_with_cost(below, "DW2") } else { (pdf.Null, 0i64) };
  let (talls, eighth) = if vertical { d.get_with_cost(below, "W2") } else { (pdf.Null, 0i64) };
  let (above, fall) = usual_tall(falls);
  let font = Font {
    composite: true,
    vertical: vertical,
    values: [],
    texts: [],
    encoded: [],
    names: [],
    based: false,
    look: about.look,
    first: 0,
    widths: [],
    other: usual_width(usual),
    codes: codes,
    ids: ids,
    maps: chars.maps,
    direct: direct,
    wides: wides_of(wides),
    above: above,
    fall: fall,
    talls: talls_of(talls),
    ascent: about.ascent,
    descent: about.descent,
  };
  (font, first + second + third + fourth + fifth + sixth + seventh + eighth + ninth)
}

// The font of the dictionary `dict`, and `budget` less the work.
pub function font_of(d: read.Document, dict: pdf.Object, budget: i64): (Font, i64) {
  let (chars, left) = chars_in(d, dict, budget - read.entry_count(dict));
  let (font, cost) = if read.name_of(read.get(dict, "Subtype")) == "Type0" { composite(d, dict, chars, left) } else { simple(d, dict, chars) };
  (font, left - cost)
}

// The font for a string with no font.
pub function plain(): Font {
  Font {
    composite: false,
    vertical: false,
    values: values_of(WIN),
    texts: [],
    encoded: values_of(WIN),
    names: names_of(pdf.Null),
    based: true,
    look: Look { family: Sans, bold: false, italic: false },
    first: 0,
    widths: [],
    other: 0.5,
    codes: cmap.bare([], false),
    ids: cmap.no_texts(),
    maps: [],
    direct: false,
    wides: [],
    above: ABOVE,
    fall: -1.0,
    talls: [],
    ascent: ASCENT,
    descent: DESCENT,
  }
}

// The width of the glyph of the code `code` of the simple font `f`.
pub function (f: Font) width(code: i32): f64 {
  let k = code - f.first;
  if k >= 0 && k < f.widths.len() { f.widths[k] } else { f.other }
}

// The character identifier of the code `code` of `n` bytes of the
// composite font `f`. It is 0 for a code that its character map does not
// have, and -1 for each code of a map that the module does not know.
pub function (f: Font) id(n: i32, code: i64): i32 {
  f.codes.id(n, code)
}

// The metrics for vertical text of the glyph of the identifier `id` of
// the composite font `f`.
pub function (f: Font) tall(id: i32): Vertical {
  let low = 0;
  let high = f.talls.len();
  while low < high {
    let mid = (low + high) / 2;
    if f.talls[mid].low <= id {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  if low > 0 && f.talls[low - 1].high >= id {
    let t = f.talls[low - 1];
    return Vertical { fall: t.fall, x: t.x, y: t.y };
  }
  Vertical { fall: f.fall, x: 0.5 * f.wide(id), y: f.above }
}

// The width of the glyph of the identifier `id` of the composite font
// `f`.
pub function (f: Font) wide(id: i32): f64 {
  let low = 0;
  let high = f.wides.len();
  while low < high {
    let mid = (low + high) / 2;
    if f.wides[mid].low <= id {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  if low > 0 && f.wides[low - 1].high >= id { f.wides[low - 1].width } else { f.other }
}

// The number of the bytes of the code of `f` at `at` in `b`. Two
// surrogates of a UTF-16 encoding are one code of 4 bytes.
pub function (f: Font) length_at(b: [u8], at: i32): i32 {
  let left = b.len() - at;
  if f.direct && left >= 4 && b[at] >> 2u8 == 54u8 && b[at + 2] >> 2u8 == 55u8 {
    return 4;
  }
  f.codes.length_at(b, at)
}

// The value of the code `code` of `n` bytes in the composite font `f`,
// and the text before it.
pub function (f: Font) value(n: i32, code: i64): (i32, string) {
  let k = found(f.maps, n, code);
  if k >= 0 {
    return (f.maps[k].at(code), f.maps[k].before);
  }
  if f.direct && n == 4 {
    return (65536 + ((code >> 16i64) as i32 - 0xd800 << 10) + ((code & 65535i64) as i32 - 0xdc00), "");
  }
  if f.direct && code > 0i64 && code < 65536i64 {
    return (code as i32, "");
  }
  f.ids.value(f.id(n, code))
}

// The bytes of the UTF-16 code of the character `point`.
function utf16_bytes(point: i32): u8[] {
  if point < 65536 {
    return cmap.bytes_of(2, point as i64);
  }
  let (high, low) = (0xd800 + (point - 65536 >> 10), 0xdc00 + (point & 1023));
  cmap.bytes_of(2, high as i64).concat(cmap.bytes_of(2, low as i64))
}

// The bytes of a code whose identifier has the character `point`.
function (f: Font) code_by_id(point: i32): u8[] {
  for id in 1..f.ids.points.len() {
    if f.ids.points[id] == point {
      let code = f.codes.code_for(id);
      if code.len() > 0 {
        return code;
      }
    }
  }
  []
}

// The bytes of a code of `f` whose text is the character `point`, or no
// bytes for a character that `f` does not have.
pub function (f: Font) code_for(point: i32): u8[] {
  if !f.composite {
    return if let Some(code) = f.values.index_of(point) { [code as u8] } else { [] };
  }
  for m in f.maps {
    let key = m.low + (point - m.last) as i64;
    if m.before == "" && point >= m.last && key <= m.high {
      return cmap.bytes_of((key >> 32i64) as i32, key & 4294967295i64);
    }
  }
  if f.direct { utf16_bytes(point) } else { f.code_by_id(point) }
}
```

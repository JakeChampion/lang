# The text of PDF pages

This module reads the text of a page of a PDF file. `std/pdf/read` opens the file and gives the pages.

## Model

The content of a page shows *strings*. A string is a list of codes, and the font of the string gives a glyph to each code. A PDF file does not hold the text of a page directly. The module finds the characters of each code from the font: from its character map, from its encoding, or from the names of its glyphs.

The content puts each string at a place on the page. It does not say where a word or a line ends. The module follows the place of each glyph. It writes a space where a string starts some distance after the last glyph. It writes a line feed where a string starts on a different line.

`page(d, p)` gives the text of one page. `page_with(d, p, known)` gives the text and the fonts that the module read. The fonts of one page are frequently the fonts of the next page. The module does not read a font again when the caller gives the fonts back.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- The text is in the order of the content. The module does not sort the text by its place on the page.
- The module gives the text of each string, also when the page does not show it: text outside the page, invisible text, and text below an image.
- A code with no known text gives the character U+FFFD.
- A simple font gets its text from its `ToUnicode` map first. It then uses its `Differences`, and then its base encoding: `WinAnsiEncoding`, `MacRomanEncoding` or `StandardEncoding`. A font with no encoding and the name Symbol or ZapfDingbats has the encoding of that font. Each other font with no encoding has `WinAnsiEncoding` when it is a TrueType font, and `StandardEncoding` when it is not.
- A composite font gets its text from its `ToUnicode` map. A font whose encoding is a `UCS2` or a `UTF16` character map has codes that are UTF-16 code units, and two surrogates are one code.
- A character map that has a code with a different number of bytes gives the text of that code. The module does not have the predefined character maps of other encodings.
- A code of a composite font has two bytes, unless the font has a character map that gives the lengths of its codes.
- A font with no widths has the width of 0.5 of the font size for each glyph. A font whose name starts with `Courier` has 0.6. The widths only change where the module writes a space.
- The module reads the text of a form that the content paints, and of the forms in that form, 16 deep at most. It does not read a form that is in itself.
- `q` saves 256 graphics states at most.
- The module stops at the end of a budget of work for each page. The budget is the limit of the document, which is `read.LIMIT` unless the options of `read.open_with` gave a different limit. The bytes of the content, of each form and of each character map use the budget, and each `Do` uses 1024 of it. Each read of an indirect object uses the cost that `std/pdf/read` gives for it, which is the count of its bytes. A read of a named resource also uses the count of the entries of its dictionary. The text before that point is the text of the page.
- `page` gives an error when a content stream of the page does not decode.

## Executable example

```fern test name=std-pdf-text-example
import "std/pdf/read";
import "std/pdf/text";
import "std/result";
import "std/option";

function main(): i32 {
  let content = "BT /F1 12 Tf 72 720 Td (Hello) Tj 40 0 Td (world) Tj 0 -14 Td (Line 2) Tj ET";
  let file = "%PDF-1.4\n"
    + "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
    + "2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n"
    + "3 0 obj\n<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n"
    + "4 0 obj\n<< /Length " + content.len().to_string() + " >>\nstream\n" + content + "\nendstream\nendobj\n"
    + "5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n"
    + "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else { return 1; };
  let Some(p) = d.page(0) else { return 2; };
  let Ok(found) = text.page(d, p) else { return 3; };
  return if (found == "Hello world\nLine 2") { 0 } else { 4 };
}
```

## Module assembly

```fern
<<*>>=
// This module reads the text of the pages of PDF files.
import "core/cmp";
import "std/f64";
import "std/i32";
import "std/option";
import "std/pdf";
import "std/pdf/read";
import "std/result";
import "std/string";
import "std/utf8";

<<glyph names>>

<<character maps>>

<<fonts>>

<<lines>>

<<strings>>

<<content>>

<<pages>>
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
    if (a[k] != b[k]) {
      return a[k] as i32 - b[k] as i32;
    }
  }
  return a.len() - b.len();
}

// The code point of the glyph name `name` in `NAMES`, or -1.
function listed(name: [u8]): i32 {
  let low = 0;
  let high = NAMES.len();
  while (low < high) {
    let mid = (low + high) / 2;
    let way = order(name, NAMES[mid].as_bytes());
    if (way == 0) {
      return POINTS[mid];
    }
    if (way < 0) {
      high = mid;
    } else {
      low = mid + 1;
    }
  }
  return -1;
}

// The value of the hexadecimal digit `c`, or -1.
function digit(c: u8): i32 {
  if (c >= 48u8 && c <= 57u8) {
    return c as i32 - 48;
  }
  if (c >= 65u8 && c <= 70u8) {
    return c as i32 - 55;
  }
  return if (c >= 97u8 && c <= 102u8) { c as i32 - 87 } else { -1 };
}

// The value of the hexadecimal digits of `b` from `from` to `to`, or -1
// when one of the bytes is not a digit.
function digits(b: [u8], from: i32, to: i32): i32 {
  let value = 0;
  for k in from..to {
    let d = digit(b[k]);
    if (d < 0) {
      return -1;
    }
    value = value * 16 + d;
  }
  return value;
}

// `out` and then the code points of the groups of four digits of `part`
// after its first 3 bytes. A group that is not digits ends them.
function with_groups(own out: i32[], part: [u8]): i32[] {
  let k = 3;
  while (k + 4 <= part.len()) {
    let value = digits(part, k, k + 4);
    if (value < 0) {
      return out;
    }
    out = out.append(value);
    k += 4;
  }
  return out;
}

// `out` and then the code points of one part of a glyph name.
function with_part(own out: i32[], part: [u8]): i32[] {
  let known = listed(part);
  if (known >= 0) {
    return out.append(known);
  }
  let n = part.len();
  if (n >= 7 && part[0] == 117u8 && part[1] == 110u8 && part[2] == 105u8) {
    return with_groups(out, part);
  }
  if (n >= 5 && n <= 7 && part[0] == 117u8) {
    let value = digits(part, 1, n);
    if (value >= 0) {
      return out.append(value);
    }
  }
  return out;
}

// The code points of the glyph name `name`. A name that the module does
// not know gives none.
function glyph_points(name: string): i32[] {
  let b = name.as_bytes();
  let end = 0;
  while (end < b.len() && b[end] != 46u8) {
    end += 1;
  }
  let out: i32[] = [];
  let from = 0;
  for k in 0..end + 1 {
    if (k == end || b[k] == 95u8) {
      out = with_part(out, b[from:k]);
      from = k + 1;
    }
  }
  return out;
}

// The text of the code points `points`.
function points_text(points: [i32]): string {
  let out: char[] = [];
  for p in points {
    if let Some(c) = utf8.char_from_i32(p) {
      out = out.append(c);
    }
  }
  return utf8.encode_all(out);
}
```

### Character maps

A font can have a *character map* that gives the text of each code: its `ToUnicode` stream. The map has the syntax of PostScript, and `read.operation_at` reads it as operations.

The operands of `endcodespacerange` are the lowest and the highest code of each length of code. The operands of `endbfchar` are a code and its text. The operands of `endbfrange` are the first code and the last code of a range, and the text of the first code. The last character of that text increases through the range. The text of a range can also be an array with the text of each code.

The text of a code is UTF-16, the most significant byte first.

```fern
<<character maps>>=
// The character U+FFFD, for a code with no known text.
const UNKNOWN: i32 = 0xfffd;

// The codes of `bytes` bytes from `low` to `high`.
struct Codes { bytes: i32, low: i64, high: i64 }

// The text of the keys from `low` to `high`: the key `low + k` has the
// text `before` and then the character `last + k`. A key is a code and the
// number of its bytes.
struct Mapped { low: i64, high: i64, before: string, last: i32 }

// The character map of a font: the lengths of its codes, and the text of
// its codes in the order of their keys.
struct Chars { spaces: Codes[], maps: Mapped[] }

// The value of the bytes of `b`, the most significant byte first. A
// string of more than 4 bytes has the value of its last 4 bytes.
function code_of(b: [u8]): i64 {
  let value = 0i64;
  let from = (b.len() - 4).max(0);
  for k in from..b.len() {
    value = value * 256i64 + b[k] as i64;
  }
  return value;
}

// The key of the code `code` of `bytes` bytes.
function key_of(bytes: i32, code: i64): i64 {
  return bytes as i64 * 4294967296i64 + code;
}

// The bytes of the string `o`, or no bytes.
function string_of(o: pdf.Object): u8[] {
  if let pdf.Text(bytes) = o {
    return bytes;
  }
  return [];
}

// The code points of the UTF-16 bytes `bytes`.
function utf16_points(bytes: [u8]): i32[] {
  let marked: u8[] = [254u8, 255u8];
  let out: i32[] = [];
  for c in read.text(marked.concat(bytes)).chars() {
    out = out.append(c as i32);
  }
  return out;
}

// `maps` and then the text `text` for the keys from `low` to `high`.
function with_mapped(own maps: Mapped[], low: i64, high: i64, text: [u8]): Mapped[] {
  let points = utf16_points(text);
  if (points.len() == 0 || high < low) {
    return maps;
  }
  let last = points.len() - 1;
  return maps.append(Mapped { low: low, high: high, before: points_text(points[0:last]), last: points[last] });
}

// `maps` and then the pairs of a code and its text in `operands`.
function with_pairs(own maps: Mapped[], operands: [pdf.Object]): Mapped[] {
  let k = 0;
  while (k + 1 < operands.len()) {
    let code = string_of(operands[k]);
    let key = key_of(code.len(), code_of(code));
    maps = with_mapped(maps, key, key, string_of(operands[k + 1]));
    k += 2;
  }
  return maps;
}

// `maps` and then one range: the keys from `low` to `high`, and the text
// of the first key or an array with the text of each key.
function with_range(own maps: Mapped[], low: i64, high: i64, text: pdf.Object): Mapped[] {
  if let pdf.List(items) = text {
    for k in 0..items.len() {
      let key = low + k as i64;
      if (key <= high) {
        maps = with_mapped(maps, key, key, string_of(items[k]));
      }
    }
    return maps;
  }
  return with_mapped(maps, low, high, string_of(text));
}

// `maps` and then the ranges in `operands`.
function with_ranges(own maps: Mapped[], operands: [pdf.Object]): Mapped[] {
  let k = 0;
  while (k + 2 < operands.len()) {
    let first = string_of(operands[k]);
    let low = key_of(first.len(), code_of(first));
    let high = key_of(first.len(), code_of(string_of(operands[k + 1])));
    maps = with_range(maps, low, high, operands[k + 2]);
    k += 3;
  }
  return maps;
}

// `spaces` and then the ranges of codes in `operands`.
function with_spaces(own spaces: Codes[], operands: [pdf.Object]): Codes[] {
  let k = 0;
  while (k + 1 < operands.len()) {
    let low = string_of(operands[k]);
    if (low.len() >= 1 && low.len() <= 4) {
      spaces = spaces.append(Codes { bytes: low.len(), low: code_of(low), high: code_of(string_of(operands[k + 1])) });
    }
    k += 2;
  }
  return spaces;
}

// `maps` in the order of the first key of each.
function in_order(maps: Mapped[]): Mapped[] {
  let turns: i32[] = [];
  for k in 0..maps.len() {
    turns = turns.append(k);
  }
  let sorted = cmp.sort_by_in_place(turns, (a: i32, b: i32): i32 => {
    let by_key = maps[a].low.cmp(maps[b].low);
    return if (by_key == 0) { a.cmp(b) } else { by_key };
  });
  let out: Mapped[] = [];
  for k in sorted {
    out = out.append(maps[k]);
  }
  return out;
}

// The character map in the bytes `stream`.
function chars_of(stream: [u8]): Chars {
  let spaces: Codes[] = [];
  let maps: Mapped[] = [];
  let at = 0;
  loop {
    let Some(op) = read.operation_at(stream, at) else {
      break;
    };
    at = op.next;
    if (op.operator == "endcodespacerange") {
      spaces = with_spaces(spaces, op.operands);
    } else if (op.operator == "endbfchar") {
      maps = with_pairs(maps, op.operands);
    } else if (op.operator == "endbfrange") {
      maps = with_ranges(maps, op.operands);
    }
  }
  return Chars { spaces: spaces, maps: in_order(maps) };
}

// The last code point of the text that `m` gives to the code `code`.
function (m: Mapped) at(code: i64): i32 {
  let point = m.last as i64 + code - (m.low & 4294967295i64);
  return if (point > 1114111i64) { UNKNOWN } else { point as i32 };
}

// The index in `maps` of the text of the code `code` of `n` bytes, or -1.
// A map that has the code with a different number of bytes gives that
// text.
function found(maps: [Mapped], n: i32, code: i64): i32 {
  let k = mapped(maps, key_of(n, code));
  if (k >= 0 || maps.len() == 0) {
    return k;
  }
  for other in 1..5 {
    let next = mapped(maps, key_of(other, code));
    if (next >= 0) {
      return next;
    }
  }
  return -1;
}

// The index in `maps` of the text of the key `key`, or -1.
function mapped(maps: [Mapped], key: i64): i32 {
  let low = 0;
  let high = maps.len();
  while (low < high) {
    let mid = (low + high) / 2;
    if (maps[mid].low <= key) {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  return if (low > 0 && maps[low - 1].high >= key) { low - 1 } else { -1 };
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

// A font of a document.
struct Font {
  composite: boolean,
  vertical: boolean,
  // The value of each of the 256 codes of a simple font.
  values: i32[],
  texts: string[],
  // The widths of the codes of a simple font from `first`, and the width
  // of each other code.
  first: i32,
  widths: f64[],
  other: f64,
  // The lengths of the codes of a composite font. `fixed` is the one
  // length of each code, or 0.
  spaces: Codes[],
  fixed: i32,
  maps: Mapped[],
  // Whether a code is a code unit of UTF-16.
  direct: boolean,
  // Whether a code is a character identifier.
  identity: boolean,
  wides: Wide[],
}

// The fonts of a document that the module read: the object number of
// each, and the font. The first font is for text with no font.
pub struct Fonts { numbers: i32[], fonts: Font[] }

// The number `o` as a real number, or 0.
function real(o: pdf.Object): f64 {
  if let pdf.Int(n) = o {
    return n as f64;
  }
  if let pdf.Real(x) = o {
    return x;
  }
  return 0.0;
}

// The integer `o`, or `otherwise`. An integer outside the range of an
// `i32` is `otherwise`.
function whole(o: pdf.Object, otherwise: i32): i32 {
  if let pdf.Int(n) = o {
    if (n >= -2147483648i64 && n <= 2147483647i64) {
      return n as i32;
    }
  }
  return otherwise;
}

// The name `o`, or no text.
function name_of(o: pdf.Object): string {
  if let pdf.Name(name) = o {
    return name;
  }
  return "";
}

// The base font name `name` with no subset tag: the six letters and the
// `+` before the name.
function family(name: string): string {
  let b = name.as_bytes();
  if (b.len() > 7 && b[6] == 43u8) {
    return utf8.from_bytes_lossy(b[7:b.len()]);
  }
  return name;
}

// The table of the encoding with the name `name`. A font with no such
// encoding has the table of its own name, or `usual`.
function table_of(name: string, base: string, usual: i32[]): i32[] {
  if (name == "WinAnsiEncoding") {
    return WIN;
  }
  if (name == "MacRomanEncoding") {
    return MAC;
  }
  if (name == "StandardEncoding") {
    return STANDARD;
  }
  if (base == "Symbol") {
    return SYMBOL;
  }
  return if (base == "ZapfDingbats") { DINGBATS } else { usual };
}

// The values of a table of code points: a code with no character has the
// value `UNKNOWN`.
function values_of(table: [i32]): i32[] {
  let out: i32[] = [];
  for point in table {
    out = out.append(if (point == 0) { UNKNOWN } else { point });
  }
  return out;
}

// The values and the texts of a simple font, while its encoding is read.
struct Values { values: i32[], texts: string[] }

// `v` with the code points `points` for the code `code`.
function (own v: Values) with_points(code: i32, points: [i32]): Values {
  if (code < 0 || code > 255) {
    return v;
  }
  let Values { values, texts } = v;
  if (points.len() == 1) {
    return Values { values: values.with(code, points[0]), texts: texts };
  }
  if (points.len() == 0) {
    return Values { values: values.with(code, UNKNOWN), texts: texts };
  }
  let more = texts.append(points_text(points));
  return Values { values: values.with(code, -more.len()), texts: more };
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
      code = whole(item, code).max(0).min(256);
    }
  }
  return v;
}

// `v` with the text that the character map `maps` gives to the codes of
// one byte.
function (own v: Values) with_maps(maps: [Mapped]): Values {
  for code in 0..256 {
    let k = found(maps, 1, code as i64);
    if (k >= 0) {
      let m = maps[k];
      let points: i32[] = [];
      for c in m.before.chars() {
        points = points.append(c as i32);
      }
      v = v.with_points(code, points.append(m.at(code as i64)));
    }
  }
  return v;
}

// The character map of the font `dict`, and `budget` less the cost of the
// read and the bytes of its stream. A font with no such stream, and a
// budget below 0, give an empty map.
function chars_in(d: read.Document, dict: pdf.Object, budget: i64): (Chars, i64) {
  let none = Chars { spaces: [], maps: [] };
  let pdf.Ref(number) = read.get(dict, "ToUnicode") else {
    return (none, budget);
  };
  if (budget < 0i64) {
    return (none, budget);
  }
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  if let Ok(data) = stream {
    return (chars_of(data.bytes), budget - cost - data.bytes.len() as i64);
  }
  return (none, budget - cost);
}

// The widths of the simple font `dict` in units of the font size, and the
// width of a code that the array does not have. Also the cost of the
// read.
function widths_of(d: read.Document, dict: pdf.Object, base: string): (f64[], f64, i64) {
  let unit = 0.001;
  let (matrix, cost) = d.get_with_cost(dict, "FontMatrix");
  if let pdf.List(six) = matrix {
    if (six.len() == 6 && name_of(read.get(dict, "Subtype")) == "Type3") {
      unit = real(six[0]);
    }
  }
  let out: f64[] = [];
  let (widths, more) = d.get_with_cost(dict, "Widths");
  cost += more;
  let pdf.List(items) = widths else {
    return (out, if (base.starts_with("Courier")) { 0.6 } else { 0.5 }, cost);
  };
  cost += items.len() as i64;
  for item in items {
    let (width, read_cost) = d.resolved_within(item, cost);
    out = out.append(real(width) * unit);
    cost += read_cost;
  }
  let (descriptor, third) = d.get_with_cost(dict, "FontDescriptor");
  let (missing, fourth) = d.get_with_cost(descriptor, "MissingWidth");
  return (out, real(missing) * unit, cost + third + fourth);
}

// The name of the encoding `encoding` of a simple font, or of its base
// encoding, and the cost of the read.
function encoding_name(d: read.Document, encoding: pdf.Object): (string, i64) {
  let named = name_of(encoding);
  if (named != "") {
    return (named, 0i64);
  }
  let (base, cost) = d.get_with_cost(encoding, "BaseEncoding");
  return (name_of(base), cost);
}

// The simple font `dict`, with the character map `chars`, and the cost of
// the read.
function simple(d: read.Document, dict: pdf.Object, chars: Chars): (Font, i64) {
  let (name, first) = d.get_with_cost(dict, "BaseFont");
  let base = family(name_of(name));
  let usual = if (name_of(read.get(dict, "Subtype")) == "TrueType") { WIN } else { STANDARD };
  let (encoding, second) = d.get_with_cost(dict, "Encoding");
  let (named, third) = encoding_name(d, encoding);
  let start = Values { values: values_of(table_of(named, base, usual)), texts: [] };
  let (differences, fourth) = d.get_with_cost(encoding, "Differences");
  let Values { values, texts } = start.with_differences(differences).with_maps(chars.maps);
  let (widths, other, fifth) = widths_of(d, dict, base);
  let (first_code, sixth) = d.get_with_cost(dict, "FirstChar");
  let font = Font {
    composite: false,
    vertical: false,
    values: values,
    texts: texts,
    first: whole(first_code, 0).max(0).min(256),
    widths: widths,
    other: other,
    spaces: [],
    fixed: 1,
    maps: [],
    direct: false,
    identity: false,
    wides: [],
  };
  return (font, first + second + third + fourth + fifth + sixth);
}

// The character identifier `o`, or `otherwise`: from 0 to 16777215.
function identifier(o: pdf.Object, otherwise: i32): i32 {
  return whole(o, otherwise).max(0).min(16777215);
}

// `wides` and then the widths in `items` from `k` for the identifiers
// from `first`: an array of widths, or a last identifier and one width.
// Also the number of the items that the widths used.
function with_wides(own wides: Wide[], items: [pdf.Object], k: i32, first: i32): (Wide[], i32) {
  if let pdf.List(each) = items[k] {
    for n in 0..each.len() {
      wides = wides.append(Wide { low: first + n, high: first + n, width: real(each[n]) * 0.001 });
    }
    return (wides, 1);
  }
  if (k + 1 < items.len()) {
    wides = wides.append(Wide { low: first, high: identifier(items[k], first), width: real(items[k + 1]) * 0.001 });
  }
  return (wides, 2);
}

// The widths of the `W` array `o`, in the order of their identifiers.
function wides_of(o: pdf.Object): Wide[] {
  let wides: Wide[] = [];
  let pdf.List(items) = o else {
    return wides;
  };
  let k = 0;
  while (k + 1 < items.len()) {
    let (next, used) = with_wides(wides, items, k + 1, identifier(items[k], 0));
    wides = next;
    k += 1 + used;
  }
  return cmp.sort_by_in_place(wides, (a: Wide, b: Wide): i32 => a.low.cmp(b.low));
}

// The one length of the codes of `spaces`, or 0 when the lengths differ.
function fixed_of(spaces: [Codes]): i32 {
  if (spaces.len() == 0) {
    return 2;
  }
  for s in spaces {
    if (s.bytes != spaces[0].bytes) {
      return 0;
    }
  }
  return spaces[0].bytes;
}

// The lengths of the codes of a composite font whose encoding is
// `encoding`, and the cost of the read. A font with an encoding that is
// not a known name has the lengths of its character map.
function spaces_of(d: read.Document, encoding: pdf.Object, chars: Chars, budget: i64): (Codes[], i64) {
  let cost = 0i64;
  if let pdf.Ref(number) = encoding {
    if (budget >= 0i64) {
      let (stream, more) = d.stream_with_cost(number, d.limit);
      cost = more;
      if let Ok(data) = stream {
        return (chars_of(data.bytes).spaces, cost + data.bytes.len() as i64);
      }
    }
  }
  let (value, more) = d.resolved_with_cost(encoding);
  let name = name_of(value);
  if (name.starts_with("Identity") || name.contains("UCS2") || name.contains("UTF16")) {
    return ([], cost + more);
  }
  return (chars.spaces, cost + more);
}

// The width of a glyph with no width of its own, from the `DW` value
// `o`.
function usual_width(o: pdf.Object): f64 {
  if let pdf.Null = o {
    return 1.0;
  }
  return real(o) * 0.001;
}

// The font below the composite font `dict`, and the cost of the read.
function below_of(d: read.Document, dict: pdf.Object): (pdf.Object, i64) {
  let (fonts, cost) = d.get_with_cost(dict, "DescendantFonts");
  if let pdf.List(all) = fonts {
    if (all.len() > 0) {
      let (below, more) = d.resolved_with_cost(all[0]);
      return (below, cost + more);
    }
  }
  return (pdf.Null, cost);
}

// The composite font `dict`, with the character map `chars`, and the cost
// of the read.
function composite(d: read.Document, dict: pdf.Object, chars: Chars, budget: i64): (Font, i64) {
  let encoding = read.get(dict, "Encoding");
  let (named, first) = d.resolved_with_cost(encoding);
  let name = name_of(named);
  let (below, second) = below_of(d, dict);
  let (spaces, third) = spaces_of(d, encoding, chars, budget);
  let (usual, fourth) = d.get_with_cost(below, "DW");
  let (wides, fifth) = d.get_with_cost(below, "W");
  let font = Font {
    composite: true,
    vertical: name.ends_with("-V"),
    values: [],
    texts: [],
    first: 0,
    widths: [],
    other: usual_width(usual),
    spaces: spaces,
    fixed: fixed_of(spaces),
    maps: chars.maps,
    direct: name.contains("UCS2") || name.contains("UTF16"),
    identity: name.starts_with("Identity"),
    wides: wides_of(wides),
  };
  return (font, first + second + third + fourth + fifth);
}

// The font of the dictionary `dict`, and `budget` less the work.
function font_of(d: read.Document, dict: pdf.Object, budget: i64): (Font, i64) {
  let (chars, left) = chars_in(d, dict, budget - read.entry_count(dict));
  let (font, cost) = if (name_of(read.get(dict, "Subtype")) == "Type0") { composite(d, dict, chars, left) } else { simple(d, dict, chars) };
  return (font, left - cost);
}

// The fonts of no document.
pub function fonts(): Fonts {
  let plain = Font {
    composite: false,
    vertical: false,
    values: values_of(WIN),
    texts: [],
    first: 0,
    widths: [],
    other: 0.5,
    spaces: [],
    fixed: 1,
    maps: [],
    direct: false,
    identity: false,
    wides: [],
  };
  return Fonts { numbers: [-1], fonts: [plain] };
}

// The width of the glyph of the code `code` of the simple font `f`.
function (f: Font) width(code: i32): f64 {
  let k = code - f.first;
  return if (k >= 0 && k < f.widths.len()) { f.widths[k] } else { f.other };
}

// The width of the glyph of the code `code` of the composite font `f`.
function (f: Font) wide(code: i64): f64 {
  if (!f.identity || f.wides.len() == 0) {
    return f.other;
  }
  let low = 0;
  let high = f.wides.len();
  while (low < high) {
    let mid = (low + high) / 2;
    if (f.wides[mid].low as i64 <= code) {
      low = mid + 1;
    } else {
      high = mid;
    }
  }
  return if (low > 0 && f.wides[low - 1].high as i64 >= code) { f.wides[low - 1].width } else { f.other };
}

// The number of the bytes of the code of `f` at `at` in `b`. Two
// surrogates of a UTF-16 encoding are one code of 4 bytes.
function (f: Font) length_at(b: [u8], at: i32): i32 {
  let left = b.len() - at;
  if (f.direct && left >= 4 && b[at] >> 2u8 == 54u8 && b[at + 2] >> 2u8 == 55u8) {
    return 4;
  }
  if (f.fixed > 0) {
    return f.fixed.min(left);
  }
  for n in 1..5 {
    if (n <= left) {
      let code = code_of(b[at:at + n]);
      for s in f.spaces {
        if (s.bytes == n && code >= s.low && code <= s.high) {
          return n;
        }
      }
    }
  }
  return 1;
}
```

### Lines

The module writes the text in the order of the content. It keeps the *pen*: the place after the last glyph, the direction of the text there, and the size of the text.

The start of each string is a place also. The module compares that place with the pen. Three things start a new line: a place on a different line of text, a place a long way behind the pen, and text in a different direction. A place ahead of the pen by more than `GAP` of the font size is a space.

```fern
<<lines>>=
// A matrix of PDF: the point (x, y) goes to (a x + c y + e, b x + d y + f).
struct Matrix { a: f64, b: f64, c: f64, d: f64, e: f64, f: f64 }

function unit(): Matrix {
  return Matrix { a: 1.0, b: 0.0, c: 0.0, d: 1.0, e: 0.0, f: 0.0 };
}

// The matrix that does `m` and then `n`.
function (m: Matrix) then(n: Matrix): Matrix {
  return Matrix {
    a: m.a * n.a + m.b * n.c,
    b: m.a * n.b + m.b * n.d,
    c: m.c * n.a + m.d * n.c,
    d: m.c * n.b + m.d * n.d,
    e: m.e * n.a + m.f * n.c + n.e,
    f: m.e * n.b + m.f * n.d + n.f,
  };
}

// The part of the font size that is a space between two words.
const GAP: f64 = 0.17;

// The part of the font size that is a different line.
const LINE: f64 = 0.7;

// The place after the last glyph, the direction of the text as a vector
// of length 1, and the font size along the text and across it.
struct Pen { x: f64, y: f64, dx: f64, dy: f64, along: f64, across: f64 }

// The text of a page while the module writes it. `open` is true when the
// line has a glyph. `blank` is true after a space. `gap` is true when a
// space is necessary before the next glyph.
struct Out { bytes: u8[], pen: Pen, open: boolean, blank: boolean, gap: boolean }

// Where an operator shows its glyphs. The glyph at the advance `t` is at
// the origin and `t` times the axis. `pen` has the direction and the
// sizes of the text.
struct Place { ox: f64, oy: f64, ax: f64, ay: f64, pen: Pen }

// `o` at the start of a string at (x, y) of the place `p`.
function (own o: Out) moved(x: f64, y: f64, p: Place): Out {
  if (!o.open) {
    return o;
  }
  let vx = x - o.pen.x;
  let vy = y - o.pen.y;
  let ahead = vx * p.pen.dx + vy * p.pen.dy;
  let aside = (vx * p.pen.dy - vy * p.pen.dx).abs();
  let along = p.pen.along.max(o.pen.along);
  let turned = o.pen.dx * p.pen.dx + o.pen.dy * p.pen.dy < 0.9;
  if (turned || aside > LINE * p.pen.across.max(o.pen.across) || ahead < -along) {
    let Out { bytes, pen, open, blank, gap } = o;
    return Out { bytes: bytes.append(10u8), pen: pen, open: false, blank: true, gap: false };
  }
  return Out { ...o, gap: o.gap || ahead > GAP * along };
}

// `out` and then the UTF-8 bytes of the code point `point`. A surrogate
// and a number above the last code point give U+FFFD.
function with_point(own out: u8[], point: i32): u8[] {
  if (point >= 0xd800 && point < 0xe000 || point > 0x10ffff) {
    return with_point(out, UNKNOWN);
  }
  if (point < 128) {
    return out.append(point as u8);
  }
  if (point < 2048) {
    return out.append((192 | point >> 6) as u8).append((128 | point & 63) as u8);
  }
  if (point < 65536) {
    return out.append((224 | point >> 12) as u8).append((128 | point >> 6 & 63) as u8).append((128 | point & 63) as u8);
  }
  return out.append((240 | point >> 18 & 7) as u8).append((128 | point >> 12 & 63) as u8).append((128 | point >> 6 & 63) as u8).append((128 | point & 63) as u8);
}

// Whether the code point `point` is a space.
function is_blank(point: i32): boolean {
  return point > 0 && point <= 32 || point == 160;
}

// `out` and then the text of the value `value` of a font. `space` puts a
// space first, unless the text is a space.
function with_value(own out: u8[], value: i32, texts: [string], space: boolean): u8[] {
  if (value == 0) {
    return out;
  }
  if (value < 0) {
    return (if (space) { out.append(32u8) } else { out }).concat(texts[-value - 1].as_bytes());
  }
  if (is_blank(value)) {
    return out.append(32u8);
  }
  return with_point(if (space) { out.append(32u8) } else { out }, value);
}
```

### Strings

The glyphs of a string go along the axis of its place. The width of a glyph, the character spacing and the word spacing move the next glyph. The word spacing is only for the code 32 of one byte.

```fern
<<strings>>=
// The text state: the font and its size, the character spacing, the word
// spacing, the horizontal scale, the leading and the rise.
struct Style { font: i32, size: f64, spacing: f64, word: f64, scale: f64, leading: f64, rise: f64 }

// `o` and then the glyphs of the string `b` in the simple font `f`, from
// the advance `start`. Also the advance after the string.
function shown_simple(own o: Out, f: Font, t: Style, p: Place, start: f64, b: [u8]): (Out, f64) {
  let Out { bytes, pen, open, blank, gap } = o.moved(p.ox + start * p.ax, p.oy + start * p.ay, p);
  let at = start;
  for c in b {
    let code = c as i32;
    let value = f.values[code];
    bytes = with_value(bytes, value, f.texts, gap && !blank);
    blank = if (value == 0) { blank } else { is_blank(value) };
    gap = gap && value == 0;
    at += (f.width(code) * t.size + t.spacing + (if (code == 32) { t.word } else { 0.0 })) * t.scale;
  }
  let end = Pen { ...p.pen, x: p.ox + at * p.ax, y: p.oy + at * p.ay };
  return (Out { bytes: bytes, pen: if (b.len() > 0) { end } else { pen }, open: open || b.len() > 0, blank: blank, gap: gap }, at);
}

// The value of the code `code` of `n` bytes in the composite font `f`,
// and the text before it.
function (f: Font) value(n: i32, code: i64): (i32, string) {
  let k = found(f.maps, n, code);
  if (k >= 0) {
    return (f.maps[k].at(code), f.maps[k].before);
  }
  if (f.direct && n == 4) {
    return (65536 + ((code >> 16i64) as i32 - 0xd800 << 10) + ((code & 65535i64) as i32 - 0xdc00), "");
  }
  return (if (f.direct && code > 0i64 && code < 65536i64) { code as i32 } else { UNKNOWN }, "");
}

// The advance of the glyph of the code `code` of `n` bytes in the
// composite font `f`.
function (f: Font) advance(t: Style, n: i32, code: i64): f64 {
  let word = if (n == 1 && code == 32i64) { t.word } else { 0.0 };
  if (f.vertical) {
    return t.spacing + word - t.size;
  }
  return (f.wide(code) * t.size + t.spacing + word) * t.scale;
}

// As `shown_simple`, for the composite font `f`.
function shown_composite(own o: Out, f: Font, t: Style, p: Place, start: f64, b: [u8]): (Out, f64) {
  let Out { bytes, pen, open, blank, gap } = o.moved(p.ox + start * p.ax, p.oy + start * p.ay, p);
  let at = start;
  let i = 0;
  while (i < b.len()) {
    let n = f.length_at(b, i);
    let code = code_of(b[i:i + n]);
    let (value, before) = f.value(n, code);
    if (before.len() > 0) {
      bytes = (if (gap && !blank) { bytes.append(32u8) } else { bytes }).concat(before.as_bytes());
      bytes = with_point(bytes, value);
    } else {
      bytes = with_value(bytes, value, f.texts, gap && !blank);
    }
    blank = if (value == 0) { blank } else { before.len() == 0 && is_blank(value) };
    gap = gap && value == 0;
    at += f.advance(t, n, code);
    i += n;
  }
  let end = Pen { ...p.pen, x: p.ox + at * p.ax, y: p.oy + at * p.ay };
  return (Out { bytes: bytes, pen: if (b.len() > 0) { end } else { pen }, open: open || b.len() > 0, blank: blank, gap: gap }, at);
}
```

### Content

The module keeps the graphics state that moves text: the transformation matrix and the text state. `q` and `Q` save and restore them. `BT` starts a text object, with a text matrix and a line matrix. `Td`, `TD`, `Tm` and `T*` move the line. `Tj`, `TJ`, `'` and `"` show strings, and each glyph moves the text matrix.

`Do` paints an external object. A *form* is an external object with its own content, and the module reads the text of that content. A form can have its own resources.

```fern
<<content>>=
// The transformation matrix and the text state.
struct Graphics { matrix: Matrix, style: Style }

// The resources of the content: the fonts and the external objects by
// name, and the index in the fonts of the run for each font name that the
// content used.
struct Scope { resources: pdf.Object, fonts: pdf.Object, objects: pdf.Object, names: string[], slots: i32[] }

// The state of the module while it reads the content of one page.
struct Run {
  out: Out,
  g: Graphics,
  // The graphics states that `q` saved: the first `depth` of `saved`.
  saved: Graphics[],
  depth: i32,
  text: Matrix,
  line: Matrix,
  known: Fonts,
  scope: Scope,
  // The object numbers of the forms that the module is in.
  forms: i32[],
  budget: i64,
}

// The most graphics states that `q` saves.
const SAVED: i32 = 256;

// The most forms in a form.
const FORMS: i32 = 16;

// The part of the budget that each `Do` uses, with the size of its
// object.
const PAINT: i64 = 1024i64;

// The most font names of one content that the module keeps.
const NAMED: i32 = 256;

// The operand `k` of `op` as a real number, or 0.
function operand(op: read.Operation, k: i32): f64 {
  return if (k < op.operands.len()) { real(op.operands[k]) } else { 0.0 };
}

// The scope of the resources `resources`, and the cost of the read.
function scope_of(d: read.Document, resources: pdf.Object): (Scope, i64) {
  let (fonts, first) = d.get_with_cost(resources, "Font");
  let (objects, second) = d.get_with_cost(resources, "XObject");
  return (Scope { resources: resources, fonts: fonts, objects: objects, names: [], slots: [] }, first + second);
}

// The object number of the reference `o`, or -1.
function number_of(o: pdf.Object): i32 {
  if let pdf.Ref(number) = o {
    return number;
  }
  return -1;
}

// `r` with the font `name` of its resources in its fonts, and the index
// of that font.
function (own r: Run) loaded(d: read.Document, name: string): (Run, i32) {
  let value = read.get(r.scope.fonts, name);
  let number = number_of(value);
  let search = read.entry_count(r.scope.fonts) + r.known.numbers.len() as i64;
  if (number >= 0) {
    for k in 0..r.known.numbers.len() {
      if (r.known.numbers[k] == number) {
        return (Run { ...r, budget: r.budget - search }, k);
      }
    }
  }
  let (dict, cost) = d.resolved_with_cost(value);
  let pdf.Dict(_) = dict else {
    return (Run { ...r, budget: r.budget - search - cost }, 0);
  };
  let (font, left) = font_of(d, dict, r.budget - search - cost);
  let slot = r.known.fonts.len();
  return (Run { ...r, known: Fonts { numbers: r.known.numbers.append(number), fonts: r.known.fonts.append(font) }, budget: left }, slot);
}

// `r` with the font `name` and the size `size`.
function (own r: Run) with_font(d: read.Document, name: string, size: f64): Run {
  let slot = -1;
  for k in 0..r.scope.names.len() {
    if (r.scope.names[k] == name) {
      slot = r.scope.slots[k];
    }
  }
  if (slot < 0) {
    let (next, found) = r.loaded(d, name);
    r = next;
    slot = found;
    if (r.scope.names.len() < NAMED) {
      r = Run { ...r, scope: Scope { ...r.scope, names: r.scope.names.append(name), slots: r.scope.slots.append(slot) } };
    }
  }
  return Run { ...r, g: Graphics { ...r.g, style: Style { ...r.g.style, font: slot, size: size } } };
}

// `r` with the text state `style`.
function (own r: Run) with_style(style: Style): Run {
  return Run { ...r, g: Graphics { ...r.g, style: style } };
}

// `r` after an operator that sets one value of the text state.
function (own r: Run) set(d: read.Document, op: read.Operation): Run {
  let t = r.g.style;
  let x = operand(op, 0);
  if (op.operator == "Tf") {
    return r.with_font(d, if (op.operands.len() > 0) { name_of(op.operands[0]) } else { "" }, operand(op, 1));
  }
  if (op.operator == "Tc") {
    return r.with_style(Style { ...t, spacing: x });
  }
  if (op.operator == "Tw") {
    return r.with_style(Style { ...t, word: x });
  }
  if (op.operator == "Tz") {
    return r.with_style(Style { ...t, scale: x / 100.0 });
  }
  if (op.operator == "TL") {
    return r.with_style(Style { ...t, leading: x });
  }
  return if (op.operator == "Ts") { r.with_style(Style { ...t, rise: x }) } else { r };
}

// `r` with its line moved by (x, y).
function (own r: Run) lined(x: f64, y: f64): Run {
  let line = Matrix { ...r.line, e: x * r.line.a + y * r.line.c + r.line.e, f: x * r.line.b + y * r.line.d + r.line.f };
  return Run { ...r, text: line, line: line };
}

// `r` after an operator that moves the line.
function (own r: Run) placed(op: read.Operation): Run {
  if (op.operator == "Td") {
    return r.lined(operand(op, 0), operand(op, 1));
  }
  if (op.operator == "TD") {
    let down = operand(op, 1);
    let style = Style { ...r.g.style, leading: -down };
    return r.with_style(style).lined(operand(op, 0), down);
  }
  if (op.operator == "T*") {
    let down = r.g.style.leading;
    return r.lined(0.0, -down);
  }
  if (op.operator == "Tm") {
    let m = Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, text: m, line: m };
  }
  return r;
}

// The length of the vector (x, y).
function length(x: f64, y: f64): f64 {
  return (x * x + y * y).sqrt();
}

// The pen at (x, y) for text along the vector (vx, vy), with the font
// sizes `along` and `across`. A vector of no length gives the direction
// of the x axis.
function pen_at(x: f64, y: f64, vx: f64, vy: f64, along: f64, across: f64): Pen {
  let size = length(vx, vy);
  if (size == 0.0) {
    return Pen { x: x, y: y, dx: 1.0, dy: 0.0, along: along.abs(), across: across.abs() };
  }
  let way = if (along < 0.0) { -size } else { size };
  return Pen { x: x, y: y, dx: vx / way, dy: vy / way, along: along.abs() * size, across: across.abs() };
}

// Where `r` shows glyphs now, in the font `f`.
function (r: Run) place(f: Font): Place {
  let t = r.g.style;
  let m = r.text.then(r.g.matrix);
  let ox = m.e + t.rise * m.c;
  let oy = m.f + t.rise * m.d;
  if (f.vertical) {
    return Place { ox: ox, oy: oy, ax: m.c, ay: m.d, pen: pen_at(ox, oy, m.c, m.d, -t.size, t.size * t.scale * length(m.a, m.b)) };
  }
  return Place { ox: ox, oy: oy, ax: m.a, ay: m.b, pen: pen_at(ox, oy, m.a, m.b, t.size * t.scale, t.size * length(m.c, m.d)) };
}

// `r` with its text matrix moved along the text by the advance `t`.
function (own r: Run) advanced(f: Font, t: f64): Run {
  let m = r.text;
  if (f.vertical) {
    return Run { ...r, text: Matrix { ...m, e: m.e + t * m.c, f: m.f + t * m.d } };
  }
  return Run { ...r, text: Matrix { ...m, e: m.e + t * m.a, f: m.f + t * m.b } };
}

// `r` after it shows the strings and the moves of `items`. A number moves
// the next glyph back by that number of 1/1000 of the font size.
function (own r: Run) shown(items: [pdf.Object]): Run {
  let f = r.known.fonts[r.g.style.font];
  let t = r.g.style;
  let p = r.place(f);
  let Run { out, g, saved, depth, text, line, known, scope, forms, budget } = r;
  let at = 0.0;
  for item in items {
    if let pdf.Text(b) = item {
      let (next, end) = if (f.composite) { shown_composite(out, f, t, p, at, b) } else { shown_simple(out, f, t, p, at, b) };
      out = next;
      at = end;
    } else {
      at -= real(item) * 0.001 * t.size * (if (f.vertical) { 1.0 } else { t.scale });
    }
  }
  let after = Run { out: out, g: g, saved: saved, depth: depth, text: text, line: line, known: known, scope: scope, forms: forms, budget: budget };
  return after.advanced(f, at);
}

// `r` after an operator that shows text.
function (own r: Run) painted(op: read.Operation): Run {
  let n = op.operands.len();
  if (n == 0) {
    return r;
  }
  if (op.operator == "TJ") {
    if let pdf.List(items) = op.operands[n - 1] {
      return r.shown(items);
    }
    return r;
  }
  if (op.operator == "Tj") {
    return r.shown([op.operands[n - 1]]);
  }
  if (op.operator == "\"" && n >= 3) {
    let style = Style { ...r.g.style, word: operand(op, n - 3), spacing: operand(op, n - 2) };
    r = r.with_style(style);
  }
  let down = r.g.style.leading;
  return r.lined(0.0, -down).shown([op.operands[n - 1]]);
}

// `r` after an operator of the text state or of a text object.
function (own r: Run) typed(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if (name == "Tj" || name == "TJ" || name == "'" || name == "\"") {
    return r.painted(op);
  }
  if (name == "Td" || name == "TD" || name == "Tm" || name == "T*") {
    return r.placed(op);
  }
  if (name == "BT") {
    return Run { ...r, text: unit(), line: unit() };
  }
  return r.set(d, op);
}

// The matrix of the six numbers of the array `o`, or the unit matrix.
function matrix_of(o: pdf.Object): Matrix {
  if let pdf.List(n) = o {
    if (n.len() == 6) {
      return Matrix { a: real(n[0]), b: real(n[1]), c: real(n[2]), d: real(n[3]), e: real(n[4]), f: real(n[5]) };
    }
  }
  return unit();
}

// The resources of the form `dict`, or `otherwise` for a form with none,
// and the cost of the read.
function resources_of(d: read.Document, dict: pdf.Object, otherwise: pdf.Object): (pdf.Object, i64) {
  let (inside, cost) = d.get_with_cost(dict, "Resources");
  if let pdf.Dict(_) = inside {
    return (inside, cost);
  }
  return (otherwise, cost);
}

// `r` after the content of the form `number`, whose dictionary is `dict`.
// An object that is not a stream gives no text.
function (own r: Run) formed(d: read.Document, number: i32, dict: pdf.Object): Run {
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  let spent = Run { ...r, budget: r.budget - cost };
  let Ok(data) = stream else {
    return spent;
  };
  if (data.codec != "") {
    return spent;
  }
  let (g, text, line, outer) = (spent.g, spent.text, spent.line, spent.scope);
  let (resources, first) = resources_of(d, dict, outer.resources);
  let (inner, second) = scope_of(d, resources);
  let (matrix, third) = d.get_with_cost(dict, "Matrix");
  let m = matrix_of(matrix).then(g.matrix);
  let inside = spent.forms.append(number);
  let start = Run { ...spent, g: Graphics { ...g, matrix: m }, scope: inner, forms: inside, budget: spent.budget - first - second - third };
  let done = interpreted(d, start, data.bytes);
  let forms: i32[] = [];
  return Run { ...done, g: g, text: text, line: line, scope: outer, forms: forms.concat(done.forms[0:done.forms.len() - 1]) };
}

// `r` after `Do` paints the external object `name`.
function (own r: Run) painted_object(d: read.Document, name: string): Run {
  let pdf.Ref(number) = read.get(r.scope.objects, name) else {
    return Run { ...r, budget: r.budget - read.entry_count(r.scope.objects) };
  };
  let (dict, cost) = d.object_with_cost(number);
  let spent = Run { ...r, budget: r.budget - PAINT - read.entry_count(r.scope.objects) - cost };
  if (name_of(read.get(dict, "Subtype")) != "Form" || spent.forms.len() >= FORMS) {
    return spent;
  }
  for inside in spent.forms {
    if (inside == number) {
      return spent;
    }
  }
  return spent.formed(d, number, dict);
}

// `r` with its graphics state saved.
function (own r: Run) kept(): Run {
  let Run { out, g, saved, depth, text, line, known, scope, forms, budget } = r;
  let more = if (depth < saved.len()) { saved.with(depth, g) } else { saved.append(g) };
  return Run { out: out, g: g, saved: more, depth: depth + 1, text: text, line: line, known: known, scope: scope, forms: forms, budget: budget };
}

// `r` after an operator of the graphics state.
function (own r: Run) drawn(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if (name == "q" && r.depth < SAVED) {
    return r.kept();
  }
  if (name == "Q" && r.depth > 0) {
    return Run { ...r, g: r.saved[r.depth - 1], depth: r.depth - 1 };
  }
  if (name == "cm") {
    let m = Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, g: Graphics { ...r.g, matrix: m.then(r.g.matrix) } };
  }
  if (name == "Do" && op.operands.len() > 0) {
    return r.painted_object(d, name_of(op.operands[0]));
  }
  return r;
}

// `r` after the content `content`.
function interpreted(d: read.Document, own r: Run, content: [u8]): Run {
  r = Run { ...r, budget: r.budget - content.len() as i64 };
  let at = 0;
  while (r.budget >= 0i64) {
    let Some(op) = read.operation_at(content, at) else {
      break;
    };
    at = op.next;
    let first = op.operator.as_bytes()[0];
    if (first == 84u8 || first == 66u8 || first == 39u8 || first == 34u8) {
      r = r.typed(d, op);
    } else {
      r = r.drawn(d, op);
    }
  }
  return r;
}
```

### Pages

```fern
<<pages>>=
// The text of the page `p` of `d`, and `known` with the fonts of the
// page. `known` has the fonts of the pages of `d` that the module read
// before.
pub function page_with(d: read.Document, p: read.Page, own known: Fonts): Result[(string, Fonts), read.ReadError] {
  let content = d.contents(p)?;
  let style = Style { font: 0, size: 0.0, spacing: 0.0, word: 0.0, scale: 1.0, leading: 0.0, rise: 0.0 };
  let (scope, cost) = scope_of(d, p.resources);
  let start = Run {
    out: Out { bytes: [], pen: Pen { x: 0.0, y: 0.0, dx: 1.0, dy: 0.0, along: 0.0, across: 0.0 }, open: false, blank: true, gap: false },
    g: Graphics { matrix: unit(), style: style },
    saved: [],
    depth: 0,
    text: unit(),
    line: unit(),
    known: known,
    scope: scope,
    forms: [],
    budget: d.limit as i64 - cost,
  };
  let done = interpreted(d, start, content);
  return Ok((utf8.from_bytes_lossy(done.out.bytes), done.known));
}

// The text of the page `p` of `d`.
pub function page(d: read.Document, p: read.Page): Result[string, read.ReadError] {
  let (text, _) = page_with(d, p, fonts())?;
  return Ok(text);
}
```


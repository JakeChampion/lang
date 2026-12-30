# The picture of a PDF page

This module paints a page of a PDF file into pixels. `std/pdf/read` opens the file and gives the pages, and `std/vector` gives the coverage of each path. `std/pdf/font` reads the fonts, and `std/truetype` gives the outline of each glyph.

## Model

The content of a page is a list of *operations*. Some operations make a *path* of lines and curves. A paint operation then fills the path, or it strokes the path with a pen, and the path ends. The other operations change the *graphics state*: the transform, the colours, the pen and the clip.

`page(d, p, scale)` gives a `Picture` of the crop box of the page. `scale` is the number of pixels for one point, which is 1/72 of an inch. One unit of a page is one point, or the count of points that the `unit` of the page gives. The picture has four bytes for each pixel: red, green, blue and alpha. The page is white before the content paints it, and each pixel has the alpha 255.

`size_of(p, scale)` gives the width and the height of that picture, and it paints nothing. `page_matrix(p, scale)` gives the matrix that takes a point of the page to its place in that picture. A reader uses it for the rectangle of a link.

The module follows the content from its start to its end. A paint operation changes the pixels at once, so the picture is the only large memory of most pages.

A *blend mode* is a function that gives a colour from the colour of a paint and the colour below it. A paint with a blend mode goes into a *layer* first: a second picture with no paint. The layer then goes over the page with the function of the mode. A *transparency group* is a form that paints as one object, and it also uses a layer. A *soft mask* makes each paint more or less transparent at each pixel, and its values come from a group that paints in a layer.

`page_with(d, p, scale, known)` also gives what the module knows of the document: the fonts that it read, the masks of the glyphs that it painted, and the samples of the images that it read. A caller gives that back for the next page of the same document. The module then does not read a font or an image again, and it does not fill the outline of a glyph again.

Many files do not have the font programs of their fonts: the reader of the file has fonts for them. `with_substitute` gives the module a *substitute font* for such fonts. A caller gives the substitute fonts before the first page, because a font that the module read before keeps its glyphs.

An *image* is a rectangle of samples that the content paints in the unit square of the user space. The module reads the samples of an image XObject and of an inline image. It reads samples with no image filter, and the samples of a JPEG file.

A *shading* gives a colour to each point of the page. The operator `sh` paints a shading. A *pattern* is the colour of a fill, of a stroke or of text. It has a shading, or it has *tiles*: one small picture that repeats across and down.

This module paints paths, text, images, shadings and patterns. It paints the text of a font whose program has TrueType outlines or CFF outlines, and of a font with a Type 1 program. It also paints the text of a Type 3 font, whose glyphs are content streams. It does not paint the text of each other font.

## Contracts

- A file from another program is not trusted. No file makes the module read outside an array, recurse without a limit, or loop without an end.
- The picture has `ceil(width * scale)` by `ceil(height * scale)` pixels for the width and the height of the crop box in points. Each of the two is the size in the units of the page, multiplied by the `unit` of the page. A page with a rotation of 90 or 270 has the two sizes the other way. `page` gives an error for a picture with no pixels or with more than `MAX_PIXELS` pixels. It also gives an error for a scale that is not a number above 0.
- `section` gives a rectangle of the picture of a page, and it does not make the other pixels. The whole picture can then have more than `MAX_PIXELS` pixels, but each of its sides has `MAX_PIXELS` pixels at most. `section` gives an error for a rectangle with no pixels or with more than `MAX_PIXELS` pixels. It also gives an error for a rectangle with a pixel outside the whole picture.
- A section has the same pixels as the picture of the same page with its crop box at the rectangle of the section.
- A section that is the whole picture has the pixels that `page` gives.
- A section and the same rectangle of the whole picture can be different in a small number of pixels. The move of the view changes the last bit of a place. Thus a place at the edge between two pixels, or between two samples of an image, can go to the other side.
- Each `section` reads the content of the page from its start, and it has the full budget of a page.
- `page` gives an error when a content stream of the page does not decode.
- The colour spaces are `DeviceGray`, `DeviceRGB` and `DeviceCMYK`, and the spaces with a profile: `CalGray`, `CalRGB` and `ICCBased`. An `Indexed` space with one of those bases gives the colours of its table.
- A colour of a `CalGray` or a `CalRGB` space has the sRGB colour that the eye sees as the same colour. `std/icc` gives that colour from the `WhitePoint`, the `Gamma` and the `Matrix` of the space. A `CalRGB` space has a gamma of 1 when `Gamma` does not have three numbers. It has the unit matrix when `Matrix` does not have nine numbers. The module does not read the `BlackPoint`.
- A calibrated space with no white point is the device space with the same count of numbers. That is also a space with a white point that is not above 0, and the name of the family with no dictionary.
- An `ICCBased` space has the colours of its profile when `std/icc` reads the profile. That is a gray profile or an RGB profile with a matrix and curves. Its count of channels must be the `N` of the stream. Each other space with 1, 3 or 4 numbers is the device space with that count. Thus a CMYK profile, a profile with a table of colours, and data that is not a profile do not change a colour.
- A profile whose colours are the colours of sRGB within 1 level does not change a colour.
- A sample of an image in a space with a profile first becomes a level from 0 to 255. Its colour is then within 1 level of the colour of that level.
- A CMYK colour has the red `1 - min(1, c + k)`, and the green and the blue the same way from `m` and `y`.
- A colour of a `Lab` space has the sRGB colour that the eye sees as the same colour. The module changes the colour from the white point of the space to the white of sRGB with the Bradford method. A colour that sRGB does not have gets the nearest level for each of its red, its green and its blue.
- A number of a `Lab` colour that is not in its range has the nearest number of the range. The range of L* is 0 to 100, and the `Range` entry gives that of a* and of b*. A pair of that entry that is not in order is -100 and 100.
- A `Lab` space with no white point is not a space that the module reads. That is also a space with a white point that is not above 0.
- A colour of a `Separation` or a `DeviceN` space has a number for each ink. The tint function of the space gives the numbers of the colour in the second space of the space. The module reads the function with `std/pdf/func`, and the second space must be one of the spaces above. An `Indexed` space can have a table of such colours, or of `Lab` colours.
- A `Separation` space with the ink `None` paints nothing.
- A colour of a `Pattern` space names a pattern. A pattern with a shading or with tiles paints in a fill, in a stroke and in text. Each other pattern paints nothing. A stencil paints nothing when the colour of the fill is a pattern.
- A colour of each other space that the module does not read is black. That is also a space with a tint function that the module does not read.
- `sh` paints a shading on each pixel of the clip, with the alpha of the fill. The module paints the shadings of the types 1 to 7: a function of a point, a line, two circles, and the four types of mesh. A shading of each other type paints nothing.
- A mesh is a stream. Its dictionary gives `BitsPerCoordinate` from 1 to 32 and `BitsPerComponent` from 1 to 16. A mesh that is not a lattice gives `BitsPerFlag` from 2 to 8, and a lattice gives `VerticesPerRow` of 2 or more. `Decode` has two numbers for x, for y, and for each number of a colour. A mesh that does not agree with these rules paints nothing.
- A mesh with a `Function` has one number for each corner, and the function has one input. A mesh with no `Function` has the numbers of a colour of its space for each corner. The space of a mesh is not `Indexed`.
- A pixel is in a triangle of a mesh when its middle is in the triangle or on a side. A pixel is in a patch when its middle is 1/16 of a pixel or less from the patch. A later triangle or patch goes over an earlier one. The data of a mesh ends at a triangle or a patch that does not have all its numbers.
- The module reads 262144 triangles or 65536 patches of a mesh at most.
- The colour space of a shading is one of the spaces that the module reads for a colour, but not an `Indexed` space. Its `Function` entry is one function, or an array of 32 functions at most with one output each. A shading with other functions paints nothing.
- A pixel has the colour of a shading at its middle. For a shading of type 2 or 3, the module first calculates the colours of a *ramp*. The ramp has one colour for each pixel of the length of the shading and two more, and 4096 colours at most. A pixel then has a colour between the two colours of the ramp that are nearest to it. The length of a shading of type 3 is the distance between its centres plus the change of its radius.
- A point of a shading of type 3 can be on two circles of the shading. The colour is that of the later circle that has a colour. A circle has no colour when its radius is below 0, or when it is past an end that does not continue.
- A shading paints only in its `BBox`. The `Background` of the shading of a pattern paints the other pixels of the fill or the stroke. It also paints the pixels where the shading has no colour. `sh` does not paint the background.
- The matrix of a pattern takes the space of the pattern to the space at the start of the page. In a form, it is the space at the start of the form. The module does not read the `ExtGState` entry of a pattern and the `AntiAlias` entry of a shading.
- A shading paints nothing when its line has its two points at the same place, or when a radius is below 0. A shading with a matrix that has no inverse also paints nothing.
- A pattern of tiles has a content stream, a `BBox` of four numbers, an `XStep` and a `YStep`. The content paints a *cell* in the clip of the box, and the cell repeats at each step. A step below 0 is the same as the step above 0. A pattern with a step of 0 paints nothing, and so does a pattern with a matrix that has no inverse. A box of more than 1000000 steps across or down has no cells.
- A pattern with the `PaintType` 1 has the colours of its content. A pattern with the `PaintType` 2 has the colour of the paint. The numbers before the name give that colour in the second space of the `Pattern` space. Such a pattern paints nothing when the `Pattern` space has no second space. In its content, the colour operators, `sh` and an image with colours do nothing. A pattern with each other `PaintType` paints nothing.
- The content of a pattern has the resources of the pattern. A pattern with no resources has those of the content that names it. The module does not read the `TilingType` entry.
- The alpha of a paint multiplies the alpha of each pixel of a pattern of tiles. A pixel of a cell that its content does not paint lets the page show.
- The steps of a pattern of tiles are whole numbers of pixels in the picture that the module keeps for it. A pattern is *upright* when it has no turn, or a quarter of a turn. A pixel of the paint is one pixel of a cell when the pattern is upright and its steps are whole pixels on the page. For each other pattern, a pixel of the paint has the mean colour of the part of the cell under it. A shape in such a cell can be a quarter of a pixel from its place. A pattern with a turn has the mean colour less accurately.
- Patterns of tiles and forms are 16 deep at most together. A pattern that is in its own cell paints nothing there.
- A scope keeps the pictures of the last 16 patterns of tiles that its content named. Those pictures have two times the pixels of the page at most.
- A pen with the width 0 paints a line that is one pixel wide.
- The alpha of a fill is the `ca` of the graphics state, and the alpha of a stroke is its `CA`. A paint goes over the pixels below it with that alpha.
- The blend mode is the `BM` of the graphics state. The module reads the 16 modes of the PDF specification, and `Compatible` is `Normal`. An array gives its first name that the module reads. A value with no such name gives `Normal`.
- A paint with a blend mode uses the colour of the pixels below it only where they have paint. Where the page has no paint, the colour of the paint goes on the page as it is. A fill and a stroke of one operator are one paint.
- The stroke of an operator that also fills replaces the fill, also when the stroke is not opaque. A stroke with a pattern goes over the fill.
- A form with a `Group` whose `S` is `Transparency` is a transparency group. Its content starts with the alpha 1 and the blend mode `Normal`. The `ca` and the blend mode of the graphics state apply to the group one time, when it goes over the page.
- A group whose `I` is true is *isolated*. A blend mode in an isolated group uses only the paint of that group.
- An isolated group paints in a layer when the graphics state has an alpha, a blend mode or a soft mask. It also paints in a layer when a paint of its content can have a blend mode. Such content has `gs` and a graphics state with a blend mode, `Do` and a form, or `Tf` and a Type 3 font. The module reads 32 entries at most of each such dictionary of the resources, and more entries have the same result as a blend mode. The check uses the cost of the bytes of the content, and the cost of each read.
- A blend mode in a group that is not isolated also uses the pixels below the group. The module paints such a group over those pixels, and then it removes their colour from the result, as the PDF specification says. The alpha, the blend mode and the soft mask of the graphics state then apply to that colour.
- A group whose `K` is true is a *knockout* group. An element of such a group replaces the paint of the elements before it, and it uses the pixels below the group. An element is the fill or the stroke of one operator, the text of one operator, an image, a shading or a group.
- An element of a knockout group replaces the paint in its *shape*. An alpha and a soft mask do not change the shape. A pattern of tiles and a mask of an image do. The module does not read the `AIS` of a graphics state.
- An element of a knockout group paints two times when it can let the pixels below it show. The two paints use the budget as two elements, and 2 more for each pixel of the shape. Each other element paints one time.
- The soft mask is the `SMask` of the graphics state. A dictionary gives a new soft mask, and each other value removes the soft mask. `Q` gives back the soft mask that `q` saved.
- The `G` of a soft mask is a reference to its group, which is a form. The group paints in a layer when the content sets the graphics state. The matrix of the content at that time, with the `Matrix` of the form, places the group. The group starts with the graphics state of a page.
- A mask whose `S` is `Alpha` has the alpha of each pixel of its group as its value. Each other mask has the luminosity of the group over the colour `BC`: 0.30 of the red, 0.59 of the green and 0.11 of the blue. `BC` is in the `CS` of the group, or in the device space with its count of numbers. A mask with no `BC` has black.
- The `TR` of a soft mask is a function with one input, and it changes each value of the mask. Each other object changes no value.
- The value of the soft mask at a pixel multiplies the alpha of each paint there. For a transparency group, the value applies to the group one time, and the content of the group has no soft mask. The content of a cell of a pattern and of an annotation has no soft mask.
- A soft mask has no effect when it has no `G`, or when its `G` is not a stream that the module reads. A group that is in itself has no paint, and so does a group that is more than 16 deep with the forms.
- A soft mask uses 1 of the budget for each pixel of the rectangle of the clip, and the cost of its group. The group paints only in that rectangle.
- A layer has the size of the page. The module keeps one spare layer for each depth of groups. A new layer uses the cost of a mask of the page. Each paint in a layer uses 16 times the cost of the rectangle of that paint.
- The content of a group that is not isolated can paint two times: in a layer, and on the pixels below the group. That is a group with a blend mode in its content, when the graphics state has an alpha, a blend mode or a soft mask. The second paint uses the budget as the first, and 2 more for each 16 pixels of the clip.
- A clip is the coverage of its path in each pixel. The coverage of two clips is the product of the two.
- The module paints the content of a form that the content paints, and of the forms in that form, 16 deep at most. It does not paint a form that is in itself. A form clips to its `BBox`.
- The module paints the normal appearance of each annotation of the page, after the content, in the order of the `Annots` array. The appearance gets the place and the size of the rectangle of the annotation. It starts with the graphics state of the start of a page.
- An annotation with the flag `Hidden` or `NoView` does not paint, and a `Popup` does not paint. The flag `NoRotate` keeps an annotation upright on a page that turns, with its top left corner in its place. The flag `NoZoom` has no effect, because a picture has no usual size.
- An annotation with no appearance stream paints from its other keys when its kind is one of these: `Link`, `Highlight`, `Underline`, `StrikeOut`, `Squiggly`, `Square`, `Circle`, `Line`, `PolyLine`, `Polygon`, `Ink` and `Text`. Each other kind then paints nothing, for example `FreeText`, `Stamp` and `Widget`.
- The colour of such an annotation is `C`, and the colour of its inside is `IC`. An annotation with no `C` is black, but a `Highlight` and a `Text` are yellow. An empty array gives no paint. `CA` is the opacity.
- The border has the width and the dashes of `BS`, or those of `Border`. It is 1 unit wide when the annotation has neither. The border is all in the rectangle. The radii of the corners in `Border`, and the effects of `BE`, have no effect. The styles `B` and `I` paint as `S`.
- A `Highlight` multiplies the colours below it. The lines of `Underline`, `StrikeOut` and `Squiggly` have a width from the height of the text. A `Text` paints as a small sheet of paper, for each value of `Name`.
- The read of the annotations uses the cost that `std/pdf/read` gives for it. Each appearance uses 1024, and the budget of a form.
- Content in a marked-content sequence with the tag `OC` paints only when its optional content shows. The `Properties` resources of the content name its group or its membership dictionary. An image, a form and an annotation with an `OC` key paint in the same condition. `Document.layers` and `Document.shows` of `std/pdf/read` tell the state: that of the start of the document, for a page on a screen.
- Content that does not show changes the graphics state and the text state. Its clip applies to the content after it, and its text moves the text after it. Its text also goes into the clip in a text render mode that clips.
- A sequence ends at its `EMC`, or at the end of its content stream. The read of a group or of a membership dictionary uses the cost that `std/pdf/read` gives for it.
- The module paints the text of a font with a `FontFile2` stream, a `FontFile3` stream or a `FontFile` stream. The first stream is a font program with TrueType outlines. The second stream is a CFF font program, or a font with tables and CFF outlines. The third stream is a Type 1 font program, which `std/type1` reads. It also paints the text of a Type 3 font. The hints of a font program have no effect.
- A font with no font program that the module reads has the glyphs of a substitute font. That is not a Type 3 font. The module uses the substitute font with the family of the font. Of those, it uses one that is bold as the font is, and then one that is italic as the font is. With no substitute font of that family, a substitute font of a different family shows the text. `std/pdf/font` tells the family of a font, and whether it is bold or italic.
- A code of such a simple font has the glyph of the character that the encoding of the font gives to it. A code with no character there has the glyph of its text, when that text is one character. A code of such a composite font has the glyph of its text, when `std/pdf/font` gives one character for it. A character that the substitute font does not have paints nothing.
- A glyph of a substitute font that is wider than the width that the font gives to its code becomes narrower, to that width. For an italic font, the glyphs of a substitute font that is not italic slant.
- When the caller gave no substitute font, the text of such a font paints nothing. The widths of that font still move the text after it.
- A simple font with TrueType outlines and the `Nonsymbolic` flag finds a glyph from the character of a code. So does one with the encoding `WinAnsiEncoding` or `MacRomanEncoding`. It uses the Unicode map of its program, or the Macintosh map of a program with no Unicode map. A code with no glyph in that map has the glyph that the `post` table of the program names for it.
- Each other simple font with TrueType outlines finds a glyph from the code. It uses the symbol map of its program first, then the Macintosh map, then the Unicode map. A program with no map has the code as the number of the glyph.
- A simple font with CFF outlines finds a glyph from the name that its `Differences` array gives to a code. So does a simple font with a Type 1 program. A name with no glyph has the glyph of a name with the same code point. A code with no name has the glyph of its character when the font names a base encoding: `WinAnsiEncoding`, `MacRomanEncoding` or `StandardEncoding`. In each other font, such a code has the glyph that the encoding of the program gives to it.
- A composite font with a font program paints text only when its encoding is `Identity-H` or `Identity-V`. The glyph of a code is the entry of the code in the `CIDToGIDMap` stream. A font with no such stream has the code as the number of the glyph. A CID-keyed CFF program has the character identifier of each glyph, and the module does not read a `CIDToGIDMap` stream for it. The module does not read the `FontFile` stream of a composite font.
- A code with no glyph paints nothing, and the glyph 0 paints nothing.
- A glyph of a Type 3 font has the name that the encoding of the font gives to its code. The `CharProcs` entry of that name is the content stream of the glyph: its *procedure*. The `FontMatrix` takes the units of a glyph to the units of the text. A font with no `FontMatrix` of six numbers has 1000 units of a glyph in one unit of the text.
- A procedure that starts with `d1` has the colour of the text, and its colour operators do nothing. Such a procedure also does not paint an image that is not a stencil. A procedure that starts with `d0` has its own colours. In each procedure, a stroke starts with the colour of a fill. The module does not read the numbers of `d0` and `d1`: the `Widths` array of the font gives the width of a glyph.
- The module keeps an *outline* of a procedure that has one paint after `d1`: a fill with the non-zero rule, or an inline stencil of 16384 samples at most. Such a procedure can also have `q`, `Q`, `cm` and `n`, and it has no clip. The glyph then paints as a glyph of a font program does, and the module stamps it. Each run of the samples of a stencil is a rectangle of the outline.
- The module paints each other procedure from its content, each time that the text shows the glyph. The content has the resources of the font. A font with no resources has those of the content that shows the text.
- Each text render mode other than 3 paints the glyphs of a Type 3 font as their procedures give them. Such text does not change the clip at `ET`.
- Glyph procedures, patterns of tiles and forms are 16 deep at most together. Text of a Type 3 font in a glyph of that font paints nothing, and its widths still move the text.
- A vertical font has the metrics of its `W2` array and of its `DW2` array. A glyph with no such metrics moves the text down by the font size. Its origin is at the middle of its width, and 0.88 of the font size above its baseline.
- The text render modes 0, 1 and 2 fill the glyphs, stroke them, or do the two. The mode 3 paints nothing. The modes from 4 do the same, and `ET` then adds the glyphs of the text object to the clip. A text object with no such glyph does not change the clip.
- The module *stamps* upright text that a fill paints with no alpha, when the em of the font is 64 pixels at most. It paints each glyph from a mask that it keeps. The origin of such a glyph goes to the nearest 1/8 of a pixel across and the nearest 1/4 of a pixel down.
- A glyph with an outline more than 128 pixels from its origin has no mask. The module fills its outline.
- The fonts of a document keep the masks of 32 sizes at most. One size keeps 2048 masks and 1048576 bytes of masks at most.
- The glyphs of one string of each other text are one path with the non-zero rule. Thus a paint does not go two times over the pixels where two glyphs of a string overlap.
- `Do` paints an image XObject, and `BI` paints an inline image. The first row of the samples is at the top of the unit square. An image paints with the alpha `ca` of the graphics state, in the clip.
- The samples of an image have 1, 2, 4, 8 or 16 bits for each number. A sample of 16 bits has the level of its high byte. The colour space of an image is one of the spaces that the module reads for a colour. An inline image can name a colour space of the resources.
- The `Decode` array of an image gives the number of the least value and of the largest value of each part of a sample. In an `Indexed` image it gives the entry of the table. An image in a `Lab` space with no such array has the range of each number of the space.
- A stencil is an image with `ImageMask`. It paints the colour of the fill where a sample is 0, or where a sample is 1 when its `Decode` array is `[1 0]`.
- The `SMask` image of an image gives the alpha of each sample: the gray level of the sample of the mask. An image with no `SMask` reads its `Mask`. A `Mask` stencil paints the sample where the stencil paints. A `Mask` array is a colour key: a sample paints nothing when each of its values is in the range of the array.
- An image and its mask can have different sizes. The module then gives the two the larger count of columns and the larger count of rows, each from its nearest sample. That work uses 1 of the budget for each sample of the result. The page stops there when the result has more than 67108864 samples.
- An image with the filter `CCITTFaxDecode` has the rows that `std/pdf/read` gives for its fax data.
- An image with the filter `JBIG2Decode` has the rows that `std/pdf/read` gives for its JBIG2 data. JBIG2 data that `std/jbig2` does not read paint nothing.
- An image with the filter `DCTDecode` is a JPEG file. The file gives the count of its columns and of its rows, and each level of a component is a sample of 8 bits. The `Decode` array, the colour key and the colour space apply to those samples.
- A JPEG file with four components has the four numbers of a CMYK colour. Adobe software writes a level of 255 for no ink, and the `Decode` array of such an image is `[1 0 1 0 1 0 1 0]`.
- A JPEG file with three components gives its reds to a space with one number. A file with one component gives its level to each of the three numbers of a space. A file with a different count of components than the numbers of the space paints nothing.
- An image with the filter `JPXDecode` is a JPEG 2000 image, which `std/jpeg2000` decodes. The file gives the count of its columns and of its rows. Each level is a sample of 8 bits, and the `Decode` array does not apply. The image needs no `BitsPerComponent` entry.
- A JPEG 2000 image with no `ColorSpace` entry has the colour space of its file: gray, RGB or CMYK. A file with the sYCC space gives RGB levels. A file with no space is gray, RGB or CMYK for 1, 3 or 4 channels. In an `Indexed` space, the samples of the file are the entries of the table.
- The `SMaskInData` entry of a JPEG 2000 image gives the opacity of the file to the image. A value of 1 makes the opacity the alpha of each sample. A value of 2 also says that the colours have the opacity as a factor, and the module removes the factor. A value of 0 gives an opaque image. A JPEG 2000 image with `ImageMask` paints nothing.
- A pixel has the sample at its middle. When the unit square has two or more samples for each pixel across, each sample is first the mean of a block of samples. The count of the samples in a block is a power of two, and the same applies down. When the square then still has more samples than pixels, a pixel has the mean of the samples at four places in it. A sample with more alpha has more of each mean.
- An image with `Interpolate` and with fewer samples than pixels, across or down, has a colour between its samples. The colour of a pixel is between the four samples about its middle, and the middle of a sample has the colour of the sample. The alpha of a stencil and of a mask is between the samples too. An image with no such entry has the nearest sample, and so has an image with a sample or more for each pixel.
- An image paints nothing when the module does not read it. That is an image with a different count of bits, with no size, or with more than 67108864 samples. It is also an image with more than `read.LIMIT` bytes of samples. It is also an image with a colour space that the module does not read. A JPEG file with damage also paints nothing, and so does JPEG 2000 data that `std/jpeg2000` does not read.
- Data that stops before the end of an image has samples of 0 after its end.
- An image uses 1 of the budget for each sample, and the cost that `std/pdf/read` gives for its stream. A JPEG image uses the budget for the samples of its file, and its keys can give a different size. A JPEG 2000 image also uses the work of its decoder, in the units of `std/jpeg2000`. An image in a space with two or more inks also uses the steps of the tint function for each sample. The module does not read the stream of an image that needs more than the remaining budget. A mask uses the budget the same way. The paint of an image uses 8 times the cost of its mask.
- `Known` keeps the samples of the images that the module read: 64 images and 67108864 bytes at most, and `with_image_limit` gives a different count of bytes. The oldest images go first. A later paint of such an image does not read it again. That paint uses the budget of the first read, so a page has the same picture with the image and without it.
- The read of a shading uses the cost of its objects, and the cost that `std/pdf/func` gives for its functions. A ramp uses the steps of the functions for each of its colours. The paint of a shading along an axis uses 8 times the cost of its mask, and each other shading uses 16 times that cost. A shading with a `BBox` uses 2 times its count. A shading of type 1 also uses the steps of its functions for each pixel of the rectangle of the mask. The read of a mesh also uses 1 for each number that the module keeps. The paint of a mesh also uses 8 for each triangle. The box of a triangle is its part of the rectangle of the mask. The paint uses 4 for each row of the box, and 1 for each pixel of the box. A patch uses 1 for each corner of its grid, and it uses the work of the triangles of the grid. The page stops at a shading that needs more than the remaining budget, and that shading paints nothing.
- A *scope* is the content of a page or of a form. A scope keeps the last 16 shadings that its content named, each with its ramp. A shading that the scope keeps uses 1 of the budget for its read. It has a new ramp only for a different count of colours.
- A scope also keeps the last 16 colour spaces that its content named. The read of a space uses the cost of its objects, and the cost of the stream of its profile. A space that the scope keeps uses 1 of the budget.
- An operator with fewer operands than it needs does nothing. An operator with more operands than it needs uses the last of them.
- `q` saves 256 graphics states at most. A form does not take off a state that the content before it saved.
- The module stops at the end of a budget of work for each page. The budget is the limit of the document, which is `read.LIMIT` unless the options of `read.open_with` gave a different limit. The picture then has the paints before that point.
- The bytes of the content and of each form use the budget, and each operator uses 16. Each `Do` uses 1024. Each read of an indirect object uses the cost that `std/pdf/read` gives for it, which is the count of its bytes. A read of a named resource also uses the count of the entries of its dictionary.
- The *cost* of a mask is 1 for each 16 pixels of its rectangle, and 1 more. A fill uses the cost of its mask, and a clip uses 2 times that cost. A paint with a pattern of tiles uses the cost of its mask. It uses 2 times that cost when a pixel of a tile has the mean of four places. A tile with a turn uses 4 times the cost.
- Each fill, each stroke and each clip also uses the work that `std/vector` gives for its mask: 2 for each line, 1 for each row of pixels that an edge crosses, and 1 for each 8 columns. The page stops at a path that needs more work than the remaining budget, and that path paints nothing.
- The read of a glyph procedure uses the cost of its stream and the bytes of its content. It also uses 16 for each operator of a path, and the cost of an inline image with 1 more for each sample. A glyph that the module paints from its content uses that cost each time, with the cost of its paints.
- Each glyph of a string uses 1 of the budget, and 16 more for each verb of its outline. A glyph that the module stamps uses 1, and 1 more for each 16 pixels of its mask. It uses 16 for each verb of its outline, and the work of its mask, only when the module makes its mask. A glyph whose mask needs more than the remaining budget has no mask, and the page stops there. The read of a font uses the cost that `std/pdf/font` gives for it, and the cost of the read of its font program. A simple font with a program also uses 4096.
- Each edge of the pieces of a stroke uses 16 of the budget, and a stroke makes only the edges that the budget has. Thus a stroke can lose its dashes, or all its pixels, near the end of the budget. A stroke also uses 1 for each length of its pattern of dashes.

## Executable example

```fern test name=std-pdf-render-example
import "std/pdf/read";
import "std/pdf/render";
import "std/result";
import "std/option";

function main(): i32 {
  // A red square of 4 by 4 units in the lower left corner of a page of 8
  // by 8 units.
  let content = "1 0 0 rg 0 0 4 4 re f";
  let file = "%PDF-1.4\n"
    + "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
    + "2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n"
    + "3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 8 8] /Contents 4 0 R >>\nendobj\n"
    + "4 0 obj\n<< /Length " + content.len().to_string() + " >>\nstream\n" + content + "\nendstream\nendobj\n"
    + "trailer\n<< /Root 1 0 R >>\n";
  let Ok(d) = read.open(file.bytes()) else { return 1; };
  let Some(p) = d.page(0) else { return 2; };
  let Ok(picture) = render.page(d, p, 2.0) else { return 3; };
  if (picture.width != 16 || picture.height != 16) {
    return 4;
  }
  // The first pixel of the top row is white, and the first pixel of the
  // last row is red.
  let last = 4 * 16 * 15;
  if (picture.rgba[0] != 255u8 || picture.rgba[1] != 255u8 || picture.rgba[2] != 255u8) {
    return 5;
  }
  return if (picture.rgba[last] == 255u8 && picture.rgba[last + 1] == 0u8 && picture.rgba[last + 3] == 255u8) { 0 } else { 6 };
}
```

## Module assembly

```fern
<<*>>=
// This module paints the pages of PDF files into pixels.
import "core/map";
import "std/f64";
import "std/i32";
import "std/icc";
import "std/jpeg";
import "std/jpeg2000";
import "std/option";
import "std/pdf";
import "std/pdf/font";
import "std/pdf/func";
import "std/pdf/read";
import "std/result";
import "std/truetype";
import "std/type1";
import "std/vector";

<<pictures>>

<<colours>>

<<the graphics state>>

<<paths>>

<<fonts>>

<<glyph masks>>

<<paints>>

<<layers>>

<<text>>

<<images>>

<<shadings>>

<<meshes>>

<<tiles>>

<<glyph procedures>>

<<content>>

<<annotations>>

<<pub function page>>
```

### Pictures

A paint has a mask from `std/vector`, a colour and an alpha. `painted` puts the colour over each pixel of the mask. The part of the colour in a pixel is the product of three numbers: the coverage of the mask, the coverage of the clip and the alpha.

A *clip* is all the pixels of the picture, or a mask. Each paint asks `std/vector` for the pixels in the rectangle of the clip only. Thus each pixel of a paint has a place in the mask of the clip.

A paint with no clip does 4 pixels in a step, on lanes of 16 bits. The pixels are the same as those of one pixel in a step. 16 pixels with no coverage are one step. A step writes 4 pixels, and a pixel after the end of a row gets the coverage 0. Thus only the last 3 pixels of a picture can need a step of one pixel. The paint of a glyph uses the same steps.

```fern
<<pictures>>=
// The pixels of a page. Each pixel has four bytes: its red, its green, its
// blue and its alpha. The rows go down from the top of the page.
pub struct Picture { width: i32, height: i32, rgba: u8[] }

// The most pixels of a picture.
pub const MAX_PIXELS: i32 = 16777216;

// A rectangle of the picture of a page. `left` and `top` are the place of
// its top left pixel in the whole picture.
pub struct Section { left: i32, top: i32, width: i32, height: i32 }

// A colour with three levels from 0 to 255. A paint with a colour whose
// `none` is true changes no pixel.
struct Color { r: i32, g: i32, b: i32, none: bool }

// The pixels that a paint can change. `all` is true for each pixel of the
// picture. If not, `mask` has the part of each pixel that a paint can
// change, and a paint changes no pixel outside the mask.
struct Clip { all: bool, mask: vector.Mask }

// The clip that has each pixel of the picture.
function no_clip(): Clip {
  return Clip { all: true, mask: vector.Mask { left: 0, top: 0, width: 0, height: 0, coverage: [] } };
}

// The clip that has each pixel of the rectangle `box` and no other
// pixel.
function clip_of(box: vector.Region): Clip {
  let coverage = __alloc_u8(box.width * box.height);
  for i in 0..coverage.len() {
    coverage = coverage.with(i, 255u8);
  }
  return Clip { all: false, mask: vector.Mask { left: box.left, top: box.top, width: box.width, height: box.height, coverage: coverage } };
}

// The rectangle of the clip `c` in a picture of `w` by `h` pixels.
function region_of(c: Clip, w: i32, h: i32): vector.Region {
  if c.all {
    return vector.Region { left: 0, top: 0, width: w, height: h };
  }
  return vector.Region { left: c.mask.left, top: c.mask.top, width: c.mask.width, height: c.mask.height };
}

// The coverage of the clip `c` at the pixel (x, y) of its rectangle.
@inline
function clip_at(c: Clip, x: i32, y: i32): i32 {
  if c.all {
    return 255;
  }
  return c.mask.coverage[(y - c.mask.top) * c.mask.width + x - c.mask.left] as i32;
}

// The level `over` on the level `under`, with the alpha `a` from 0 to 255.
@inline
function mixed(under: u8, over: i32, a: i32): u8 {
  return ((under as i32 * (255 - a) + over * a + 127) / 255) as u8;
}

// `out` with the colour `c` over the pixel whose bytes start at `i`. The
// fourth byte of a pixel is the part of it that has paint.
@inline
function over(own out: u8[], i: i32, c: Color, a: i32): u8[] {
  if a == 255 {
    return out.with(i, c.r as u8).with(i + 1, c.g as u8).with(i + 2, c.b as u8).with(i + 3, 255u8);
  }
  let (r, g, b) = (mixed(out[i], c.r, a), mixed(out[i + 1], c.g, a), mixed(out[i + 2], c.b, a));
  return out.with(i, r).with(i + 1, g).with(i + 2, b).with(i + 3, mixed(out[i + 3], 255, a));
}

// Each lane of `x` divided by 255, for a lane from 0 to 65152.
@inline
function by_255(x: u16x8): u16x8 {
  return __u16x8_shr(x + __u16x8_shr(x, 8) + __u16x8_splat(1), 8);
}

// The 8 levels `under` with the levels `part` over them, as `mixed` gives
// them. Each lane of `cover` and of `alpha` is from 0 to 255, and the
// alpha of a level is their product divided by 255.
@inline
function mixed_lanes(under: u16x8, cover: u16x8, part: u16x8, alpha: u16x8): u16x8 {
  let half = __u16x8_splat(127);
  let a = by_255(cover * alpha + half);
  return by_255(under * (__u16x8_splat(255) - a) + part * a + half);
}

// `out` with a colour over the 4 pixels whose bytes start at `i`. The
// first 4 lanes of `cover` have the coverage of the pixels. `part` has the
// three levels of the colour two times, each with 255 after them. The
// fourth byte of a pixel thus gets the part of the pixel that has paint.
@inline
function over_four(own out: u8[], i: i32, cover: u8x16, part: u16x8, alpha: u16x8): u8[] {
  let a = __u8x16_swizzle(cover, __u8x16_of(0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 2u8, 2u8, 2u8, 2u8, 3u8, 3u8, 3u8, 3u8));
  let d = __u8x16_load_view(out, i);
  let lo = mixed_lanes(__u8x16_widen_lo(d), __u8x16_widen_lo(a), part, alpha);
  let hi = mixed_lanes(__u8x16_widen_hi(d), __u8x16_widen_hi(a), part, alpha);
  return __u8x16_with(out, i, __u16x8_narrow(lo, hi));
}

// The 16 bytes of `cov` from the index `i`, with 0 for a byte at or after
// `end`. `cov` has 16 bytes or more.
@inline
function window(cov: [u8], i: i32, end: i32): u8x16 {
  let places = __u8x16_of(0u8, 1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8, 8u8, 9u8, 10u8, 11u8, 12u8, 13u8, 14u8, 15u8);
  let back = (i + 16 - cov.len()).max(0);
  let bytes = __u8x16_swizzle(__u8x16_load_view(cov, i - back), places + __u8x16_splat(back as u8));
  return __u8x16_and(bytes, __u8x16_lt(places, __u8x16_splat((end - i).min(16) as u8)));
}

// The part of a mask that a paint uses. The first pixel of the mask is
// the pixel (left, top) of the picture. The paint uses the rows from `row`
// to before `rows`, and the columns from `col` to before `cols`.
struct Part { left: i32, top: i32, row: i32, rows: i32, col: i32, cols: i32 }

// `out` with the colour `c` over the pixels of the row `row` of the part
// `p` of the mask `m`, from the column `first`.
function painted_pixels(own out: u8[], w: i32, m: vector.Mask, p: Part, clip: Clip, c: Color, alpha: i32, row: i32, first: i32): u8[] {
  let y = p.top + row;
  for col in first..p.cols {
    let cover = m.coverage[row * m.width + col] as i32;
    if cover != 0 {
      let x = p.left + col;
      let a = (cover * clip_at(clip, x, y) * alpha + 32512) / 65025;
      out = over(out, 4 * (y * w + x), c, a);
    }
  }
  return out;
}

// The last pixels of a row of `painted_fours`, from the pixel `x` to
// before the pixel `n`. The bytes of the pixel 0 start at `to`, and its
// coverage is at the index `from` of `cov`. A step writes 4 pixels, and a
// pixel after the row gets the coverage 0. The second result is the count
// of the pixels of the row that have their colour.
@inline
function painted_ends(own out: u8[], to: i32, cov: [u8], from: i32, x: i32, n: i32, part: u16x8, alpha: u16x8): (u8[], i32) {
  while x < n && cov.len() >= 16 && to + 4 * x + 16 <= out.len() {
    let cover = window(cov, from + x, from + n);
    if (__u8x16_bitmask(__u8x16_ne(cover, __u8x16_splat(0u8))) & 15) != 0 {
      out = over_four(out, to + 4 * x, cover, part, alpha);
    }
    x += 4;
  }
  return (out, x.min(n));
}

// `painted_part` with no clip, 4 pixels at a time. 16 pixels with no
// coverage are one step. Only the last 3 pixels of `out`, and a mask with
// less than 16 pixels, use `painted_pixels`.
function painted_fours(own out: u8[], w: i32, m: vector.Mask, p: Part, clip: Clip, c: Color, alpha: i32): u8[] {
  let part = __u16x8_of(c.r, c.g, c.b, 255, c.r, c.g, c.b, 255);
  let weight = __u16x8_splat(alpha);
  let n = p.cols - p.col;
  for row in p.row..p.rows {
    let to = 4 * ((p.top + row) * w + p.left + p.col);
    let from = row * m.width + p.col;
    let x = 0;
    while x + 4 <= n && from + x + 16 <= m.coverage.len() {
      let cover = __u8x16_load_view(m.coverage, from + x);
      let found = __u8x16_bitmask(__u8x16_ne(cover, __u8x16_splat(0u8)));
      if found == 0 && x + 16 <= n {
        x += 16;
        continue;
      }
      if (found & 15) != 0 {
        out = over_four(out, to + 4 * x, cover, part, weight);
      }
      x += 4;
    }
    let (o, done) = painted_ends(out, to, m.coverage, from, x, n, part, weight);
    out = o;
    if done < n {
      out = painted_pixels(out, w, m, p, clip, c, alpha, row, p.col + done);
    }
  }
  return out;
}

// `out` with the colour `c` over the pixels of the part `p` of the mask
// `m`, which is in the rectangle of `clip`. The picture has `w` pixels in
// a row, and `alpha` is from 0 to 255.
function painted_part(own out: u8[], w: i32, m: vector.Mask, p: Part, clip: Clip, c: Color, alpha: i32): u8[] {
  if clip.all {
    return painted_fours(out, w, m, p, clip, c, alpha);
  }
  for row in p.row..p.rows {
    out = painted_pixels(out, w, m, p, clip, c, alpha, row, p.col);
  }
  return out;
}

// `out` with the colour `c` over the pixels of the mask `m`, which is in
// the rectangle of `clip`. The picture has `w` pixels in a row, and
// `alpha` is from 0 to 255.
function painted(own out: u8[], w: i32, m: vector.Mask, clip: Clip, c: Color, alpha: i32): u8[] {
  let p = Part { left: m.left, top: m.top, row: 0, rows: m.height, col: 0, cols: m.width };
  return painted_part(out, w, m, p, clip, c, alpha);
}

// The soft mask `veil` after a clip to the mask `m`.
function shaped(veil: [Veil], m: vector.Mask): Veil[] {
  let out: Veil[] = [];
  for v in veil {
    out = out.append(Veil { shape: narrowed(v.shape, m), values: v.values });
  }
  return out;
}

// The clip `c` with only the part of each pixel that is also in the mask
// `m`. The mask is in the rectangle of `c`.
function narrowed(c: Clip, m: vector.Mask): Clip {
  if c.all {
    return Clip { all: false, mask: m };
  }
  let coverage = m.coverage;
  for row in 0..m.height {
    for col in 0..m.width {
      let i = row * m.width + col;
      let both = (coverage[i] as i32 * clip_at(c, m.left + col, m.top + row) + 127) / 255;
      coverage = coverage.with(i, both as u8);
    }
  }
  return Clip { all: false, mask: vector.Mask { left: m.left, top: m.top, width: m.width, height: m.height, coverage: coverage } };
}
```

### Colours

A *space* tells how many numbers a colour has, and what they are. The module keeps the kind of the space. An `Indexed` space also keeps its table, and the kind of the space of the table.

A `Separation` space and a `DeviceN` space have *inks*. A colour has one number for each ink, and the *tint function* of the space gives the same colour in a second space. The module keeps that function and the kind of the second space. An `Indexed` space with a table of inks keeps the red, the green and the blue of each colour of the table.

A `Lab` space has the numbers L*, a* and b* of the CIE 1976 colour space. They tell a colour as the eye sees it below a light, and the *white point* of the space is the colour of that light. The picture has sRGB colours, and the white of sRGB is the light D65. Thus the module keeps one matrix for the space. The matrix changes a colour for the white of sRGB, and it gives the red, the green and the blue in linear light. `encoded` then gives the level of sRGB for a part in linear light.

```fern
<<colours>>=
const UNKNOWN: i32 = 0;

const GRAY: i32 = 1;

const RGB: i32 = 3;

const CMYK: i32 = 4;

const INDEXED: i32 = 5;

const PATTERN: i32 = 6;

const TINT: i32 = 7;

// The space of an ink that paints nothing.
const NO_INK: i32 = 8;

const LAB: i32 = 9;

// A space with a profile: a calibrated space, or a space of an ICC
// profile whose colours are not the colours of sRGB.
const PROFILE: i32 = 10;

// What a `Lab` space keeps. `range` has the least and the largest value
// of a* and of b*. `light` is a matrix in rows. It gives the red, the
// green and the blue in linear light for the three parts of the white
// point that a colour has.
struct Lab { range: f64[], light: f64[] }

// A colour space. `base` and `table` are for the kind `INDEXED`: the kind
// of the space of the table, and the numbers of its colours as bytes. A
// space of the kind `TINT` has its tint function in `tint`. Its `base` is
// the kind of the space of the outputs of that function. A space of the
// kind `LAB`, and a space whose `base` is `LAB`, has one item in `lab`.
// A space of the kind `PROFILE`, and a space whose `base` is `PROFILE`,
// has one item in `profile`.
struct Space { kind: i32, base: i32, table: u8[], tint: func.Function[], under: Space[], lab: Lab[], profile: icc.Profile[] }

@inline
function plain(kind: i32): Space {
  return Space { kind: kind, base: UNKNOWN, table: [], tint: [], under: [], lab: [], profile: [] };
}

// The level from 0 to 255 of a number from 0 to 1.
function level(x: f64): i32 {
  if !(x > 0.0) {
    return 0;
  }
  if x >= 1.0 {
    return 255;
  }
  return (x * 255.0 + 0.5) as i32;
}

@inline
function black(): Color {
  return Color { r: 0, g: 0, b: 0, none: false };
}

// The number `k` of `n`, or 0.
@inline
function part(n: f64[], k: i32): f64 {
  return if k < n.len() { n[k] } else { 0.0 };
}

// The level of one ink of a CMYK colour with the black `k`.
@inline
function ink(c: f64, k: f64): i32 {
  let both = c + k;
  return 255 - level(both);
}

// The colour of the numbers `n` in a space of the kind `kind`.
function device(kind: i32, n: f64[]): Color {
  if kind == GRAY {
    let v = level(part(n, 0));
    return Color { r: v, g: v, b: v, none: false };
  }
  if kind == RGB {
    return Color { r: level(part(n, 0)), g: level(part(n, 1)), b: level(part(n, 2)), none: false };
  }
  if kind == CMYK {
    let k = part(n, 3);
    return Color { r: ink(part(n, 0), k), g: ink(part(n, 1), k), b: ink(part(n, 2), k), none: false };
  }
  return Color { r: 0, g: 0, b: 0, none: kind == PATTERN || kind == NO_INK };
}

// The part of the white point for the value `t` of a `Lab` colour.
@inline
function uncubed(t: f64): f64 {
  return if t >= 6.0 / 29.0 { t * t * t } else { 108.0 / 841.0 * (t - 4.0 / 29.0) };
}

// The number `x`, or the nearest number from `lo` to `hi`.
@inline
function held(x: f64, lo: f64, hi: f64): f64 {
  return if x > lo { x.min(hi) } else { lo };
}

// The linear light of one of the red, the green and the blue: the row
// of the matrix `t` that starts at `row`, for the parts `x`, `y` and `z`
// of the white point.
@inline
function light_at(t: [f64], row: i32, x: f64, y: f64, z: f64): f64 {
  return t[row] * x + t[row + 1] * y + t[row + 2] * z;
}

// The colour of the numbers `n` in the `Lab` space `s`.
function lab_color(s: Lab, n: f64[]): Color {
  let m = (held(part(n, 0), 0.0, 100.0) + 16.0) / 116.0;
  let x = uncubed(m + held(part(n, 1), s.range[0], s.range[1]) / 500.0);
  let y = uncubed(m);
  let z = uncubed(m - held(part(n, 2), s.range[2], s.range[3]) / 200.0);
  let t = s.light;
  return Color { r: icc.encoded(light_at(t, 0, x, y, z)), g: icc.encoded(light_at(t, 3, x, y, z)), b: icc.encoded(light_at(t, 6, x, y, z)), none: false };
}

// The colour of the numbers `n` in the profile `p`.
function profile_color(p: icc.Profile, n: f64[]): Color {
  let (r, g, b) = p.srgb(n);
  return Color { r: r, g: g, b: b, none: false };
}

// The colour of the numbers `n` in the space that the `base` of `s` is.
function based(s: Space, n: f64[]): Color {
  if s.base == PROFILE {
    return profile_color(s.profile[0], n);
  }
  return if s.base == LAB { lab_color(s.lab[0], n) } else { device(s.base, n) };
}

// The colour of the index `i` of the table of `s`.
function indexed(s: Space, i: i32): Color {
  let size = s.base;
  let at = i.max(0) * size;
  if size < 1 || at + size > s.table.len() {
    return black();
  }
  let n: f64[] = [];
  for k in 0..size {
    n = n.append(s.table[at + k] as f64 / 255.0);
  }
  return device(s.base, n);
}

// The colour of the numbers `n` in the space `s`.
function color_in(s: Space, n: f64[]): Color {
  if s.kind == TINT {
    return based(s, s.tint[0].eval(n));
  }
  if s.kind == LAB {
    return lab_color(s.lab[0], n);
  }
  if s.kind == PROFILE {
    return profile_color(s.profile[0], n);
  }
  if s.kind != INDEXED {
    return device(s.kind, n);
  }
  let i = part(n, 0);
  return indexed(s, if i >= 0.0 && i < 256.0 { i as i32 } else { 0 });
}

// The colour that a space has before the content sets one. A space with
// inks has the number 1 for each ink.
function first_in(s: Space): Color {
  if s.kind == CMYK {
    return black();
  }
  let n: f64[] = [];
  if s.kind == TINT {
    for k in 0..s.tint[0].inputs {
      n = n.append(1.0);
    }
  }
  return color_in(s, n);
}

// The space of the family `name`, for a family that needs no more data.
function family(name: string): Space {
  if name == "DeviceGray" || name == "G" || name == "CalGray" {
    return plain(GRAY);
  }
  if name == "DeviceRGB" || name == "RGB" || name == "CalRGB" {
    return plain(RGB);
  }
  if name == "DeviceCMYK" || name == "CMYK" {
    return plain(CMYK);
  }
  return plain(if name == "Pattern" { PATTERN } else { UNKNOWN });
}

// The space of an `ICCBased` profile stream, and the cost of the read.
// A profile that `std/icc` reads gives its own colours, unless they are
// the colours of sRGB. Each other profile gives the device space of its
// count of numbers.
function profiled(d: read.Document, stream: pdf.Object): (Space, i64) {
  let (count, cost) = d.get_with_cost(stream, "N");
  let n = read.real(count) as i32;
  let device = plain(if n == GRAY || n == RGB || n == CMYK { n } else { UNKNOWN });
  let pdf.Ref(number) = stream else {
    return (device, cost);
  };
  if n != GRAY && n != RGB {
    return (device, cost);
  }
  let (data, more) = d.stream_with_cost(number, d.limit);
  let Ok(got) = data else {
    return (device, cost + more);
  };
  let Ok(p) = icc.parse(got.bytes) else {
    return (device, cost + more);
  };
  if p.channels != n || p.is_srgb() {
    return (device, cost + more);
  }
  return (Space { ...plain(PROFILE), profile: [p] }, cost + more);
}

// The gamma of a `CalGray` space: the number `o`, or 1 for no number.
function gamma_of(o: pdf.Object): f64 {
  match o {
    pdf.Null => {
      return 1.0;
    },
    _ => {
      return read.real(o);
    }
  }
}

// The space of a `CalGray` or a `CalRGB` family with the dictionary `o`,
// and the cost of the read. `parts` is the count of its numbers. A
// dictionary with no white point gives the device space.
function calibrated(d: read.Document, o: pdf.Object, parts: i32): (Space, i64) {
  let (dict, first) = d.resolved_with_cost(o);
  let (white, second) = numbers_of(d, read.get(dict, "WhitePoint"));
  let (curve, third) = d.resolved_with_cost(read.get(dict, "Gamma"));
  let (gammas, fourth) = numbers_of(d, curve);
  let (matrix, fifth) = numbers_of(d, read.get(dict, "Matrix"));
  let cost = first + second + third + fourth + fifth + read.entry_count(dict);
  let found = if parts == 1 {
    icc.calibrated(white, [gamma_of(curve)], [])
  } else {
    icc.calibrated(white, if gammas.len() == 3 { gammas } else { [1.0, 1.0, 1.0] }, if matrix.len() == 9 { matrix } else { [1.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 1.0] })
  };
  let Some(p) = found else {
    return (plain(parts), cost);
  };
  return (Space { ...plain(PROFILE), profile: [p] }, cost);
}

// The `light` matrix of a `Lab` space with the white point `w`. The
// result is empty for a white point that has no such matrix.
function light_of(w: f64[]): f64[] {
  let t = icc.light_of(w);
  let out: f64[] = [];
  for at in 0..t.len() {
    out = out.append(t[at] * w[at % 3]);
  }
  return out;
}

// The least and the largest value of a* and of b* from the `Range`
// numbers `r` of a `Lab` space. A pair that is not there, or that is
// not in order, is -100 and 100.
function lab_range(r: f64[]): f64[] {
  let out: f64[] = [];
  for k in 0..2 {
    let (lo, hi) = (part(r, 2 * k), part(r, 2 * k + 1));
    let ok = r.len() >= 2 * k + 2 && lo <= hi;
    out = out.append(if ok { lo } else { -100.0 }).append(if ok { hi } else { 100.0 });
  }
  return out;
}

// The space of a `Lab` family with the dictionary `o`, and the cost of
// the read. A space with no white point above 0 is not a space that the
// module reads.
function lab_space(d: read.Document, o: pdf.Object): (Space, i64) {
  let (dict, first) = d.resolved_with_cost(o);
  let (white, second) = numbers_of(d, read.get(dict, "WhitePoint"));
  let (range, third) = numbers_of(d, read.get(dict, "Range"));
  let cost = first + second + third + read.entry_count(dict);
  if white.len() < 3 || !(white[1] > 0.0) {
    return (plain(UNKNOWN), cost);
  }
  let light = light_of([white[0] / white[1], 1.0, white[2] / white[1]]);
  if light.len() == 0 {
    return (plain(UNKNOWN), cost);
  }
  return (Space { ...plain(LAB), lab: [Lab { range: lab_range(range), light: light }] }, cost);
}

// The bytes of the table of an `Indexed` space, which is a string or a
// stream, and the cost of the read.
function table_of(d: read.Document, o: pdf.Object): (u8[], i64) {
  if let pdf.Text(bytes) = o {
    return (bytes, 0i64);
  }
  let pdf.Ref(number) = o else {
    return ([], 0i64);
  };
  let (object, cost) = d.object_with_cost(number);
  if let pdf.Text(bytes) = object {
    return (bytes, cost);
  }
  let (stream, more) = d.stream_with_cost(number, 1024);
  if let Ok(data) = stream {
    return (if data.codec == "" { data.bytes } else { [] }, cost + more);
  }
  return ([], cost + more);
}

@inline
function is_device(kind: i32): bool {
  return kind == GRAY || kind == RGB || kind == CMYK;
}

// The space of the array `items` of a `Separation` or a `DeviceN` space,
// and the cost of the read. The array has the family, the inks, the
// second space and the tint function.
function inked(d: read.Document, items: [pdf.Object]): (Space, i64) {
  let (ink_name, first) = d.resolved_with_cost(items[1]);
  if read.name_of(ink_name) == "None" {
    return (plain(NO_INK), first);
  }
  let (other, second) = space_in(d, items[2], 2);
  if !is_device(other.kind) && other.kind != LAB && other.kind != PROFILE {
    return (plain(UNKNOWN), first + second);
  }
  let budget = d.limit as i64;
  let (found, left) = func.function_of(d, items[3], budget);
  let cost = first + second + budget - left;
  let Some(tint) = found else {
    return (plain(UNKNOWN), cost);
  };
  if tint.outputs < parts_of(other) {
    return (plain(UNKNOWN), cost);
  }
  return (Space { ...plain(TINT), base: other.kind, tint: [tint], lab: other.lab, profile: other.profile }, cost);
}

// The least and the largest number of the part `k` of a colour of `s`.
function ends_of(s: Space, k: i32): (f64, f64) {
  if s.kind != LAB {
    return (0.0, 1.0);
  }
  if k == 0 {
    return (0.0, 100.0);
  }
  let r = s.lab[0].range;
  return (r[2 * k - 2], r[2 * k - 1]);
}

// The table of an `Indexed` space whose colours are in the space `s`,
// which has inks or is a `Lab` space: the red, the green and the blue of
// each colour, as bytes.
function color_table(s: Space, table: [u8]): u8[] {
  let parts = parts_of(s);
  let out: u8[] = [];
  for i in 0..(table.len() / parts).min(256) {
    let n: f64[] = [];
    for k in 0..parts {
      let (lo, hi) = ends_of(s, k);
      n = n.append(lo + (hi - lo) * (table[i * parts + k] as f64) / 255.0);
    }
    let c = color_in(s, n);
    out = out.append(c.r as u8).append(c.g as u8).append(c.b as u8);
  }
  return out;
}

// The space of the array `items` of an `Indexed` space, and the cost of
// the read.
function tabled(d: read.Document, items: [pdf.Object]): (Space, i64) {
  let (base, cost) = space_in(d, items[1], 1);
  if parts_of(base) == 0 {
    return (plain(UNKNOWN), cost);
  }
  let (table, more) = table_of(d, items[3]);
  if !is_device(base.kind) {
    let work = if base.kind == TINT { 256i64 * base.tint[0].steps() } else { 0i64 };
    return (Space { ...plain(INDEXED), base: RGB, table: color_table(base, table) }, cost + more + work);
  }
  let most = 256 * base.kind;
  return (Space { ...plain(INDEXED), base: base.kind, table: if table.len() > most { table.truncate(most) } else { table } }, cost + more);
}

// The space of the array `items`, whose first item is the family `name`,
// and the cost of the read.
function paired(d: read.Document, items: [pdf.Object], name: string, depth: i32): (Space, i64) {
  if name != "Pattern" || items.len() < 2 || depth != 0 {
    return (family(name), 0i64);
  }
  let (under, cost) = space_in(d, items[1], 1);
  return (Space { ...plain(PATTERN), under: [under] }, cost);
}

function listed(d: read.Document, items: [pdf.Object], name: string, depth: i32): (Space, i64) {
  if items.len() > 1 && name == "ICCBased" {
    return profiled(d, items[1]);
  }
  if items.len() > 1 && (name == "CalGray" || name == "CalRGB") {
    return calibrated(d, items[1], if name == "CalGray" { GRAY } else { RGB });
  }
  if items.len() > 1 && name == "Lab" {
    return lab_space(d, items[1]);
  }
  if items.len() < 4 {
    return paired(d, items, name, depth);
  }
  return of_four(d, items, name, depth);
}

// The space of the array `items` of four items or more, whose first item
// is the family `name`, and the cost of the read.
function of_four(d: read.Document, items: [pdf.Object], name: string, depth: i32): (Space, i64) {
  if (name == "Indexed" || name == "I") && depth == 0 {
    return tabled(d, items);
  }
  if (name == "Separation" || name == "DeviceN") && depth < 2 {
    return inked(d, items);
  }
  return (family(name), 0i64);
}

// The space of the object `o`, and the cost of the read. The object is a
// name, or an array whose first item is the family. `depth` is 1 for the
// base of an `Indexed` space, which cannot be an `Indexed` space. It is 2
// for the second space of a space with inks, which cannot have inks.
function space_in(d: read.Document, o: pdf.Object, depth: i32): (Space, i64) {
  let (value, cost) = d.resolved_with_cost(o);
  if let pdf.Name(name) = value {
    return (family(name), cost);
  }
  let pdf.List(items) = value else {
    return (plain(UNKNOWN), cost);
  };
  if items.len() == 0 {
    return (plain(UNKNOWN), cost);
  }
  let (first, more) = d.resolved_with_cost(items[0]);
  let (s, inside) = listed(d, items, read.name_of(first), depth);
  return (s, cost + more + inside);
}

// The space that the content names `name`, with the `ColorSpace` part
// `spaces` of the resources, and the cost of the read.
function space_named(d: read.Document, spaces: pdf.Object, name: string): (Space, i64) {
  let known = family(name);
  if known.kind != UNKNOWN {
    return (known, 0i64);
  }
  let (s, cost) = space_in(d, read.get(spaces, name), 0);
  return (s, cost + read.entry_count(spaces));
}
```

### The graphics state

```fern
<<the graphics state>>=
// The text state. `face` is the index of the font in the fonts of the
// module, and `scale` is the horizontal scale. `mode` is the text render
// mode.
struct Style { face: i32, size: f64, spacing: f64, word: f64, scale: f64, leading: f64, rise: f64, mode: i32 }

// The soft mask of a graphics state. `shape` is the clip with no soft
// mask. `values` has the value of the mask, from 0 to 255, for each
// pixel of the rectangle of `shape`.
struct Veil { shape: Clip, values: Clip }

// What `q` saves and `Q` gives back. `matrix` takes the units of the
// content to pixels. The two alphas are from 0 to 255.
struct Graphics {
  matrix: vector.Matrix,
  fill: Color,
  stroke: Color,
  fill_space: Space,
  stroke_space: Space,
  // The pattern that is the colour of a fill or of a stroke: no item, or
  // one item.
  fill_pattern: Pattern[],
  stroke_pattern: Pattern[],
  // True in the content of a cell of a pattern that has no colours of its
  // own. That content cannot change a colour.
  fixed: bool,
  // True when a paint gives the shape of an object: each alpha is then 1,
  // and the paint uses no blend mode and no soft mask.
  solid: bool,
  fill_alpha: i32,
  stroke_alpha: i32,
  // The blend mode, as its index in `MODES`.
  blend: i32,
  pen: vector.Pen,
  // The pixels that a paint can change, with the soft mask in them.
  clip: Clip,
  // The soft mask: no item, or one item.
  veil: Veil[],
  style: Style,
}

// `g` with no soft mask.
function (g: Graphics) unveiled(): Graphics {
  if g.veil.len() == 0 {
    return g;
  }
  return Graphics { ...g, clip: g.veil[0].shape, veil: [] };
}

function cap_of(n: f64): vector.Cap {
  if n == 1.0 {
    return vector.RoundCap;
  }
  return if n == 2.0 { vector.SquareCap } else { vector.Butt };
}

function join_of(n: f64): vector.Join {
  if n == 1.0 {
    return vector.RoundJoin;
  }
  return if n == 2.0 { vector.Bevel } else { vector.Miter };
}

// The numbers of the array `o`, or an empty array, and the cost of the
// read.
function numbers_of(d: read.Document, o: pdf.Object): (f64[], i64) {
  let out: f64[] = [];
  let (value, cost) = d.resolved_with_cost(o);
  if let pdf.List(items) = value {
    cost += items.len() as i64;
    for item in items {
      let (number, more) = d.resolved_within(item, cost);
      out = out.append(read.real(number));
      cost += more;
    }
  }
  return (out, cost);
}

// `g` with the pattern of dashes `dashes` and the phase `phase`.
function (g: Graphics) dashed(dashes: f64[], phase: f64): Graphics {
  return Graphics { ...g, pen: vector.Pen { ...g.pen, dashes: dashes, phase: phase } };
}

// `g` with the key `key` of a graphics state dictionary, which has the
// number `n`.
function (g: Graphics) with_number(key: string, n: f64): Graphics {
  if key == "LW" {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, width: n } };
  }
  if key == "LC" {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, cap: cap_of(n) } };
  }
  if key == "LJ" {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, join: join_of(n) } };
  }
  if key == "ML" {
    return Graphics { ...g, pen: vector.Pen { ...g.pen, miter_limit: n } };
  }
  if key == "CA" {
    return Graphics { ...g, stroke_alpha: level(n) };
  }
  if key == "ca" {
    return Graphics { ...g, fill_alpha: level(n) };
  }
  return g;
}

// The blend modes that the module reads. `Normal` is the first.
const MODES: string[] = ["Normal", "Multiply", "Screen", "Overlay", "Darken", "Lighten", "ColorDodge", "ColorBurn", "HardLight", "SoftLight", "Difference", "Exclusion", "Hue", "Saturation", "Color", "Luminosity"];

// The index in `MODES` of the blend mode `value`, and the cost of the
// read. An array of names gives the first name that the module reads. A
// value with no such name gives `Normal`.
function mode_of(d: read.Document, value: pdf.Object): (i32, i64) {
  let pdf.List(items) = value else {
    return (MODES.index_of(read.name_of(value)).unwrap_or(0), 0i64);
  };
  let cost = 0i64;
  for item in items {
    let (name, more) = d.resolved_within(item, cost);
    cost += more + 1i64;
    if let Some(at) = MODES.index_of(read.name_of(name)) {
      return (at, cost);
    }
  }
  return (0, cost);
}

// `g` with the key `key` of a graphics state dictionary, which has the
// value `value`, and the cost of the read.
function (g: Graphics) with_entry(d: read.Document, key: string, value: pdf.Object): (Graphics, i64) {
  if key == "D" {
    if let pdf.List(items) = value {
      if items.len() == 2 {
        let (dashes, cost) = numbers_of(d, items[0]);
        let (phase, more) = d.resolved_with_cost(items[1]);
        return (g.dashed(dashes, read.real(phase)), cost + more);
      }
    }
    return (g, 0i64);
  }
  if g.solid && (key == "BM" || key == "CA" || key == "ca") {
    return (g, 0i64);
  }
  if key == "BM" {
    let (mode, cost) = mode_of(d, value);
    return (Graphics { ...g, blend: mode }, cost);
  }
  return (g.with_number(key, read.real(value)), 0i64);
}

// The keys of a graphics state dictionary that the module reads.
const STATE_KEYS: string[] = ["LW", "LC", "LJ", "ML", "CA", "ca", "D", "BM"];

// `g` with each key of the graphics state dictionary `dict` that the
// module reads, and the cost of the read.
function (g: Graphics) with_state(d: read.Document, dict: pdf.Object): (Graphics, i64) {
  let pdf.Dict(entries) = dict else {
    return (g, 0i64);
  };
  let out = g;
  let cost = entries.len() as i64;
  for e in entries {
    if cost <= d.limit as i64 && STATE_KEYS.contains(e.key) {
      let (value, read_cost) = d.resolved_with_cost(e.value);
      let (next, more) = out.with_entry(d, e.key, value);
      out = next;
      cost += read_cost + more;
    }
  }
  return (out, cost);
}

// The pen of `g` for a stroke. A pen with the width 0 gets the width of
// one pixel.
function (g: Graphics) nib(): vector.Pen {
  if g.pen.width != 0.0 {
    return g.pen;
  }
  let m = g.matrix;
  let area = (m.a * m.d - m.b * m.c).abs();
  return vector.Pen { ...g.pen, width: if area > 0.0 { 1.0 / area.sqrt() } else { 0.0 } };
}
```

### Paths

The path operations give their points in the units of the content. The module keeps the path in those units, because a stroke needs the pen and the path in the same units. `v` and `h` need the current point and the first point of the subpath, so a *trace* keeps the two.

`W` and `W*` do not change the clip at once. The clip changes after the next paint operation, with the path of that operation. `clip` keeps the rule until then.

```fern
<<paths>>=
// The path of the content before a paint operation. (x, y) is the current
// point, and (sx, sy) is the first point of the subpath. `clip` is 0, or
// 1 for a `W` and 2 for a `W*` that waits for the paint operation.
struct Trace { path: vector.Path, x: f64, y: f64, sx: f64, sy: f64, clip: i32 }

function no_trace(): Trace {
  return Trace { path: vector.path(), x: 0.0, y: 0.0, sx: 0.0, sy: 0.0, clip: 0 };
}

// The operand `k` of `op` as a real number, or 0.
function operand(op: read.Operation, k: i32): f64 {
  return if k < op.operands.len() { read.real(op.operands[k]) } else { 0.0 };
}

// `t` with a cubic curve to (x, y).
function (own t: Trace) curved(ax: f64, ay: f64, bx: f64, by: f64, x: f64, y: f64): Trace {
  let Trace { path, x: _, y: _, sx, sy, clip } = t;
  return Trace { path: path.cubic_to(ax, ay, bx, by, x, y), x: x, y: y, sx: sx, sy: sy, clip: clip };
}

// `t` after a path operation that is not a curve.
function (own t: Trace) lined(op: read.Operation): Trace {
  let Trace { path, x, y, sx, sy, clip } = t;
  let (px, py) = (operand(op, 0), operand(op, 1));
  if op.operator == "m" {
    return Trace { path: path.move_to(px, py), x: px, y: py, sx: px, sy: py, clip: clip };
  }
  if op.operator == "l" {
    return Trace { path: path.line_to(px, py), x: px, y: py, sx: sx, sy: sy, clip: clip };
  }
  if op.operator == "re" {
    return Trace { path: path.rect(px, py, operand(op, 2), operand(op, 3)), x: px, y: py, sx: px, sy: py, clip: clip };
  }
  if op.operator == "h" {
    return Trace { path: path.close(), x: sx, y: sy, sx: sx, sy: sy, clip: clip };
  }
  return Trace { path: path, x: x, y: y, sx: sx, sy: sy, clip: clip };
}

// `t` after the path operation `op`.
function (own t: Trace) traced(op: read.Operation): Trace {
  let (a, b, c, d) = (operand(op, 0), operand(op, 1), operand(op, 2), operand(op, 3));
  if op.operator == "c" {
    return t.curved(a, b, c, d, operand(op, 4), operand(op, 5));
  }
  if op.operator == "v" {
    let (x, y) = (t.x, t.y);
    return t.curved(x, y, a, b, c, d);
  }
  if op.operator == "y" {
    return t.curved(a, b, c, d, c, d);
  }
  return t.lined(op);
}
```

### Fonts

`std/pdf/font` reads the dictionary of a font: the lengths of its codes and the widths of its glyphs. A `Face` adds the font program, which has the outline of each glyph.

A simple font finds the glyph of a code in one of two ways. A font with the `Nonsymbolic` flag, or with the encoding `WinAnsiEncoding` or `MacRomanEncoding`, uses the character that its encoding gives to the code. Each other font uses the code directly, in the symbol map of its program first.

The `post` table of a program can name each glyph. A font that uses the characters of its encoding reads those names for a code with no glyph in the map. A code with a name in the `Differences` array has the glyph of that name. Each other code has the glyph whose name is a name of its character.

A code of a composite font is a character identifier. The `CIDToGIDMap` stream of the font has two bytes for the glyph of each identifier.

```fern
<<fonts>>=
// The glyphs of a Type 3 font.
struct Procedures {
  // The object number of the content stream of each glyph. The glyph 0
  // has no stream.
  procs: i32[],
  // What the module knows of each glyph: `UNREAD`, `OUTLINE` or `CONTENT`.
  kinds: i32[],
  // The outline of each glyph of the kind `OUTLINE`, in the units of the
  // text.
  outlines: vector.Path[],
  // The count of the glyphs of the kind `CONTENT`.
  contents: i32,
  // The matrix from the units of a glyph to the units of the text.
  matrix: vector.Matrix,
  // The resources of the font, or an object that is not a dictionary.
  resources: pdf.Object,
}

// A font program of the caller, and the look of the fonts that it is
// for. It shows the text of a font with no font program.
struct Substitute { look: font.Look, font: truetype.Font }

// A substitute font as the program of the font `of`. The glyph
// `(n - 1) * 65536 + k + 1` is the glyph of the code `k` of `n` bytes. A
// point of a glyph moves across by `slant` of its height.
struct Borrowed { font: truetype.Font, of: font.Font, slant: f64 }

// The font program of a font: no program, a program that `std/truetype`
// reads, a Type 1 program, the glyph procedures of a Type 3 font, or a
// substitute font.
enum Program { Absent, Tables(truetype.Font), Type1(type1.Font), Drawn(Procedures), Lent(Borrowed) }

// The outline of the glyph `g` of `b`, in the units of the substitute
// font.
// A glyph that is wider than the width of its code in `of` becomes
// narrower, to that width.
function (b: Borrowed) path(g: i32): vector.Path {
  if g < 1 {
    return vector.path();
  }
  let code = (g - 1) % 65536;
  let glyph = b.font.glyph(character_of(b.of, 1 + (g - 1) / 65536, code));
  let natural = b.font.advance(glyph) as f64 / (b.font.units_per_em as f64);
  let w = if b.of.composite { b.of.wide(code as i64) } else { b.of.width(code) };
  let across = if w > 0.0 && natural > w { w / natural } else { 1.0 };
  return b.font.path(glyph).transformed(vector.Matrix { a: across, b: 0.0, c: b.slant, d: 1.0, e: 0.0, f: 0.0 });
}

// The count of the units of `p` in one em, or 0 for no program. The
// outlines of a Type 3 font are in the units of the text.
function (p: Program) units(): i32 {
  match p {
    Tables(f) => {
      return f.units_per_em;
    },
    Type1(f) => {
      return f.units_per_em;
    },
    Drawn(_) => {
      return 1;
    },
    Lent(b) => {
      return b.font.units_per_em;
    },
    Absent => {
      return 0;
    }
  }
}

// The outline of the glyph `g` of `p`, in the units of the program.
function (p: Program) path(g: i32): vector.Path {
  match p {
    Tables(f) => {
      return f.path(g);
    },
    Type1(f) => {
      return f.path(g);
    },
    Drawn(f) => {
      return if g < f.outlines.len() { f.outlines[g] } else { vector.path() };
    },
    Lent(b) => {
      return b.path(g);
    },
    Absent => {
      return vector.path();
    }
  }
}

// A font of a document: what its dictionary gives, and its font program.
// `glyphs` has the glyph of each code of a simple font. `map` has the
// bytes of the `CIDToGIDMap` stream of a composite font.
struct Face { font: font.Font, program: Program, glyphs: i32[], map: u8[] }

// What the module knows of a document from the pages before. `numbers`
// and `faces` have the fonts that the module read: the object number of
// each, and the font. The first font is for text with no font. `strikes`
// has the masks of the glyphs of the fonts, and `turn` is the count of
// the strikes that took the place of a strike. `substitutes` has the
// substitute fonts of the caller. `images` has the samples of the images
// that the module read.
pub struct Known { numbers: i32[], faces: Face[], strikes: Strike[], turn: i32, substitutes: Substitute[], images: Images }

// What the module knows of no document, with no substitute font.
pub function known(): Known {
  return Known { numbers: [-1], faces: [no_program(font.plain())], strikes: [], turn: 0, substitutes: [], images: Images { seen: [], most: IMAGE_BYTES } };
}

// `k` with the substitute font `program` for the fonts of the family
// `family`. `bold` and `italic` tell the look of `program`.
pub function (own k: Known) with_substitute(family: font.Family, bold: bool, italic: bool, program: truetype.Font): Known {
  let look = font.Look { family: family, bold: bold, italic: italic };
  return Known { ...k, substitutes: k.substitutes.append(Substitute { look: look, font: program }) };
}

// The font `f` with no font program. Its text paints nothing.
function no_program(own f: font.Font): Face {
  return Face { font: f, program: Absent, glyphs: [], map: [] };
}

// The part of the budget that the search for the glyphs of a simple font
// uses.
const GLYPHS: i64 = 4096i64;

// How well `s` fits a font with the look `l`: the family first, then
// bold, then italic.
function (s: Substitute) fit(l: font.Look): i32 {
  let family = if s.look.family == l.family { 4 } else { 0 };
  let bold = if s.look.bold == l.bold { 2 } else { 0 };
  return family + bold + (if s.look.italic == l.italic { 1 } else { 0 });
}

// The index in `all` of the substitute font for a font with the look
// `l`: the first one that fits best. No substitute font gives -1.
function substitute_for(all: [Substitute], l: font.Look): i32 {
  let best = -1;
  let most = -1;
  for k in 0..all.len() {
    let fit = all[k].fit(l);
    if fit > most {
      best = k;
      most = fit;
    }
  }
  return best;
}

// The character of the code `code` of `n` bytes of `f` for a glyph of a
// substitute font, or 0. The encoding of a simple font gives it, or
// else the text of the code when that text is one character.
function character_of(f: font.Font, n: i32, code: i32): i32 {
  if f.composite {
    let (value, before) = f.value(n, code as i64);
    return if before == "" && value > 0 && value != font.UNKNOWN { value } else { 0 };
  }
  let point = f.encoded[code];
  if point > 0 && point != font.UNKNOWN {
    return point;
  }
  let value = f.values[code];
  return if value > 0 && value != font.UNKNOWN { value } else { 0 };
}

// The part of its height that a point of a glyph moves across, when a
// substitute font that is not italic shows an italic font.
const SLANT: f64 = 0.2;

// The font `f` with the glyphs of the substitute font `s`.
function borrowed_face(f: font.Font, s: Substitute): Face {
  let codes: i32[] = [];
  if !f.composite {
    for code in 0..256 {
      codes = codes.append(if s.font.glyph(character_of(f, 1, code)) > 0 { code + 1 } else { 0 });
    }
  }
  let slant = if f.look.italic && !s.look.italic { SLANT } else { 0.0 };
  return Face { font: f, program: Lent(Borrowed { font: s.font, of: f, slant: slant }), glyphs: codes, map: [] };
}

// The font `f`, which has no font program, with the glyphs of one of
// the substitute fonts `all`. Also the cost of the search for the glyphs
// of a simple font.
function substituted(own f: font.Font, all: [Substitute]): (Face, i64) {
  let k = substitute_for(all, f.look);
  if k < 0 {
    return (no_program(f), 0i64);
  }
  let cost = if f.composite { 0i64 } else { GLYPHS };
  return (borrowed_face(f, all[k]), cost);
}

// The object number of the stream of the font program of `descriptor`,
// or -1: a `FontFile2` stream, or else a `FontFile3` stream, or else a
// `FontFile` stream. The second part tells that the stream is a
// `FontFile` stream.
function program_number(descriptor: pdf.Object): (i32, bool) {
  if let pdf.Ref(number) = read.get(descriptor, "FontFile2") {
    return (number, false);
  }
  if let pdf.Ref(number) = read.get(descriptor, "FontFile3") {
    return (number, false);
  }
  if let pdf.Ref(number) = read.get(descriptor, "FontFile") {
    return (number, true);
  }
  return (-1, false);
}

// The program of the bytes of a `FontFile2` stream or of a `FontFile3`
// stream. Bytes that start as a font with tables are such a font, and
// each other program is a CFF font program.
function tables_of(bytes: u8[]): Program {
  let tag = if bytes.len() < 4 { 0 } else { bytes[0] as i32 << 24 | bytes[1] as i32 << 16 | bytes[2] as i32 << 8 | bytes[3] as i32 };
  let with_tables = tag == 0x00010000 || tag == 0x4f54544f || tag == 0x74727565;
  if let Some(f) = if with_tables { truetype.parse_program(bytes) } else { truetype.parse_cff(bytes) } {
    return Tables(f);
  }
  return Absent;
}

// The program of the bytes of a font program. The bytes of a `FontFile`
// stream are a Type 1 program.
function parsed_program(bytes: u8[], plain: bool): Program {
  if !plain {
    return tables_of(bytes);
  }
  if let Some(f) = type1.parse(bytes) {
    return Type1(f);
  }
  return Absent;
}

// The font program of the font descriptor `descriptor`, and the cost of
// the read.
function program_of(d: read.Document, descriptor: pdf.Object): (Program, i64) {
  let search = read.entry_count(descriptor);
  let (number, plain) = program_number(descriptor);
  if number < 0 {
    return (Absent, search);
  }
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  if let Ok(data) = stream {
    if data.codec == "" {
      return (parsed_program(data.bytes, plain), search + cost);
    }
  }
  return (Absent, search + cost);
}

// The character maps of a font program: a Unicode map, a Macintosh map
// and a symbol map.
struct Maps { unicode: bool, mac: bool, symbol: bool }

// The glyph of the code `code` in the symbol map of `p`, or 0. The codes
// of such a map start at F000, at F100, at F200 or at 0.
function symbol_glyph(p: truetype.Font, code: i32): i32 {
  for start in [0xf000, 0xf100, 0xf200, 0] {
    let g = p.glyph_in(3, 0, start + code);
    if g != 0 {
      return g;
    }
  }
  return 0;
}

// The glyph of the code `code`, whose encoding gives the value `point`.
function named_glyph(p: truetype.Font, maps: Maps, code: i32, point: i32): i32 {
  if point <= 0 || point == font.UNKNOWN {
    return 0;
  }
  if maps.unicode {
    return p.glyph(point);
  }
  if maps.mac {
    let mac = font.mac_code(point);
    return if mac == 0 { 0 } else { p.glyph_in(1, 0, mac) };
  }
  return if maps.symbol { symbol_glyph(p, code) } else { 0 };
}

// The glyph of the code `code` of a font that uses its codes directly.
function coded_glyph(p: truetype.Font, maps: Maps, code: i32): i32 {
  if maps.symbol {
    return symbol_glyph(p, code);
  }
  if maps.mac {
    return p.glyph_in(1, 0, code);
  }
  if maps.unicode {
    return p.glyph(code);
  }
  return if code < p.glyphs { code } else { 0 };
}

// The glyph of each code of the simple font `f` in its program `p`.
// `named` tells if the font uses the characters of its encoding.
function glyphs_of(p: truetype.Font, f: font.Font, named: bool): i32[] {
  let maps = Maps { unicode: p.cmap >= 0, mac: p.has_map(1, 0), symbol: p.has_map(3, 0) };
  let out: i32[] = [];
  for code in 0..256 {
    out = out.append(if named { named_glyph(p, maps, code, f.encoded[code]) } else { coded_glyph(p, maps, code) });
  }
  return if named { with_post_names(out, p.glyph_names(), f) } else { out };
}

// `glyphs` with a glyph for each code of the simple font `f` that has
// none. `each` has the name of each glyph in the `post` table of the
// program. A code with a name in the `Differences` array of the font
// gets the glyph of that name. Each other code gets the glyph with a
// name for its character.
function with_post_names(own glyphs: i32[], each: [string], f: font.Font): i32[] {
  if each.len() == 0 {
    return glyphs;
  }
  let named = named_of(each);
  for code in 0..256 {
    if glyphs[code] == 0 {
      let g = if f.names[code] != "" { named.glyph(f.names[code]) } else { named.points.get(f.encoded[code]).unwrap_or(0) };
      glyphs = glyphs.with(code, g);
    }
  }
  return glyphs;
}

// The glyphs of a font program by their names, and by the code points
// of their names.
struct Named { names: Map[string, i32], points: Map[i32, i32] }

// `points` with the glyph `g` for the code point of the name `name`. A
// name with a suffix, such as "A.small", is not the glyph of a code
// point. The first glyph of a code point stays.
function with_point(own points: Map[i32, i32], name: string, g: i32): Map[i32, i32] {
  let point = if name.contains(".") { font.UNKNOWN } else { font.name_point(name) };
  if point == font.UNKNOWN || points.contains(point) {
    return points;
  }
  return points.insert(point, g);
}

// The glyphs of a program by name. `each` has the name of each glyph of
// the program. The first glyph with a name has that name.
function named_of(each: [string]): Named {
  let names: Map[string, i32] = Map { };
  let points: Map[i32, i32] = Map { };
  for g in 1..each.len() {
    let name = each[g];
    if name != "" && !names.contains(name) {
      names = names.insert(name, g);
      points = with_point(points, name, g);
    }
  }
  return Named { names: names, points: points };
}

// The name of each glyph of the CFF program `p`.
function cff_names(p: truetype.Font): string[] {
  let out: string[] = [];
  for id in p.cff_charset() {
    out = out.append(p.cff_string(id));
  }
  return out;
}

// The glyph of `n` with the name `name`, or else with a name for the
// same code point, or 0.
function (n: Named) glyph(name: string): i32 {
  if let Some(g) = n.names.get(name) {
    return g;
  }
  return n.points.get(font.name_point(name)).unwrap_or(0);
}

// The glyph of each code of the simple font `f` in a program whose
// glyphs have names. `each` has the name of each glyph, and `built` has
// the glyph of each code in the encoding of the program. A code with a
// name in the `Differences` array of the font has the glyph of that name.
// In a font with a base encoding, each other code has the glyph of its
// character. In a font with no base encoding, it has the glyph that the
// encoding of the program gives to it.
function named_glyphs(each: [string], built: [i32], f: font.Font): i32[] {
  let named = named_of(each);
  let out: i32[] = [];
  for code in 0..256 {
    let g = 0;
    if f.names[code] != "" {
      g = named.glyph(f.names[code]);
    } else if f.based {
      g = named.points.get(f.encoded[code]).unwrap_or(0);
    } else if code < built.len() {
      g = built[code];
    }
    out = out.append(g);
  }
  return out;
}

// The glyph of each character identifier of the CID-keyed CFF program
// `p`, in two bytes, as a `CIDToGIDMap` stream has them.
function cid_map(p: truetype.Font): u8[] {
  let ids = p.cff_charset();
  let most = 0;
  for id in ids {
    most = most.max(id.min(65535));
  }
  let out = __alloc_u8(2 * most + 2);
  for g in 1..ids.len() {
    let id = ids[g];
    if id > 0 && id <= most {
      out = out.with(2 * id, (g >> 8) as u8).with(2 * id + 1, (g & 255) as u8);
    }
  }
  return out;
}

// Whether the simple font `dict` uses the characters of its encoding to
// find its glyphs, and the cost of the read.
function is_named(d: read.Document, dict: pdf.Object, descriptor: pdf.Object): (bool, i64) {
  let (flags, first) = d.get_with_cost(descriptor, "Flags");
  let (encoding, second) = d.get_with_cost(dict, "Encoding");
  let name = read.name_of(encoding);
  return ((read.int_of(flags, 0) & 32) != 0 || name == "WinAnsiEncoding" || name == "MacRomanEncoding", first + second);
}

// The bytes of the `CIDToGIDMap` stream of the font `below`, and the cost
// of the read. A font with no such stream has no bytes.
function map_of(d: read.Document, below: pdf.Object): (u8[], i64) {
  let search = read.entry_count(below);
  let pdf.Ref(number) = read.get(below, "CIDToGIDMap") else {
    return ([], search);
  };
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  if let Ok(data) = stream {
    return (data.bytes, search + cost);
  }
  return ([], search + cost);
}

// The composite font `f` of the dictionary `dict` with its program, and
// `budget` less the cost of the read.
function composite_face(d: read.Document, dict: pdf.Object, own f: font.Font, all: [Substitute], budget: i64): (Face, i64) {
  let (below, first) = font.below_of(d, dict);
  let (descriptor, second) = d.get_with_cost(below, "FontDescriptor");
  let (program, third) = program_of(d, descriptor);
  let Tables(p) = program else {
    let (face, fourth) = substituted(f, all);
    return (face, budget - first - second - third - fourth);
  };
  if p.cff_is_cid() {
    return (Face { font: f, program: program, glyphs: [], map: cid_map(p) }, budget - first - second - third);
  }
  let (map, fourth) = map_of(d, below);
  return (Face { font: f, program: program, glyphs: [], map: map }, budget - first - second - third - fourth);
}

// The Type 3 font `f` of the dictionary `dict`, and `budget` less the cost
// of the read. A glyph has the name of its entry in the `CharProcs`
// dictionary. A font with no `FontMatrix` of six numbers has 1000 units
// of a glyph in one unit of the text.
function drawn_face(d: read.Document, dict: pdf.Object, own f: font.Font, budget: i64): (Face, i64) {
  let (procs, first) = d.get_with_cost(dict, "CharProcs");
  let (matrix, second) = d.get_with_cost(dict, "FontMatrix");
  let (six, third) = numbers_of(d, matrix);
  let (resources, fourth) = d.get_with_cost(dict, "Resources");
  let left = budget - first - second - third - fourth;
  let pdf.Dict(entries) = procs else {
    return (no_program(f), left);
  };
  let names = [""];
  let numbers = [-1];
  let outlines = [vector.path()];
  for e in entries {
    if let pdf.Ref(number) = e.value {
      names = names.append(e.key);
      numbers = numbers.append(number);
      outlines = outlines.append(vector.path());
    }
  }
  let glyphs = named_glyphs(names, [], f);
  let program = Drawn(Procedures { procs: numbers, kinds: __alloc_i32(numbers.len()), outlines: outlines, contents: 0, matrix: if six.len() == 6 { matrix_of(six) } else { vector.scaling(0.001, 0.001) }, resources: resources });
  return (Face { font: f, program: program, glyphs: glyphs, map: [] }, left - GLYPHS - entries.len() as i64);
}

// The font of the dictionary `dict`, and `budget` less the cost of the
// read. A font that the budget does not have has no program. `all` has
// the substitute fonts for a font with no font program.
function face_of(d: read.Document, dict: pdf.Object, all: [Substitute], budget: i64): (Face, i64) {
  let (f, left) = font.font_of(d, dict, budget);
  if left < 0i64 {
    return (no_program(f), left);
  }
  if f.composite {
    return composite_face(d, dict, f, all, left);
  }
  if read.name_of(read.get(dict, "Subtype")) == "Type3" {
    return drawn_face(d, dict, f, left);
  }
  let (descriptor, first) = d.get_with_cost(dict, "FontDescriptor");
  let (program, second) = program_of(d, descriptor);
  if let Type1(p) = program {
    let glyphs = named_glyphs(p.names, p.encoding, f);
    return (Face { font: f, program: program, glyphs: glyphs, map: [] }, left - first - second - GLYPHS);
  }
  let Tables(p) = program else {
    let (face, third) = substituted(f, all);
    return (face, left - first - second - third);
  };
  if p.cff.top >= 0 {
    let glyphs = named_glyphs(cff_names(p), p.cff_encoding(), f);
    return (Face { font: f, program: program, glyphs: glyphs, map: [] }, left - first - second - GLYPHS);
  }
  let (named, third) = is_named(d, dict, descriptor);
  let glyphs = glyphs_of(p, f, named);
  return (Face { font: f, program: program, glyphs: glyphs, map: [] }, left - first - second - third - GLYPHS);
}

// The glyph of the code `code` of `n` bytes in `c`, or 0 for a code with
// no glyph.
function (c: Face) glyph(n: i32, code: i64): i32 {
  if code < 0i64 || code > 65535i64 {
    return 0;
  }
  let k = code as i32;
  if !c.font.composite {
    return if k < c.glyphs.len() { c.glyphs[k] } else { 0 };
  }
  if let Lent(b) = c.program {
    return if b.font.glyph(character_of(c.font, n, k)) > 0 { (n - 1) * 65536 + k + 1 } else { 0 };
  }
  if !c.font.identity {
    return 0;
  }
  if c.map.len() == 0 {
    return k;
  }
  return if 2 * k + 1 < c.map.len() { c.map[2 * k] as i32 << 8 | c.map[2 * k + 1] as i32 } else { 0 };
}
```

### Glyph masks

Most text is upright and small, and a page shows each glyph of a font many times. The module keeps the mask of such a glyph. A later paint of the glyph copies the mask into the picture, which is much less work than a fill of its outline. The masks of a font at one size are a *strike*, and the fonts of a document have 32 strikes at most.

The module takes a strike out of the fonts while an operator shows its strings, and puts it back after. Thus a new mask does not copy the strike.

The origin of a glyph is at some part of a pixel. The module moves the origin to the nearest 1/8 of a pixel across and the nearest 1/4 of a pixel down. A strike has one mask of a glyph for each such place.

A strike finds a mask with a hash table. The table has two times the entries that a strike can have masks, so a search always finds an empty entry.

```fern
<<glyph masks>>=
// The places of the origin of a glyph in a pixel: across, and down.
const ACROSS: i32 = 8;

const DOWN: i32 = 4;

// The most pixels from the origin of a glyph to a side of its mask.
const REACH: i32 = 128;

// The most pixels of the em of a font whose glyphs have masks.
const LARGEST: f64 = 64.0;

// The count of the entries of the hash table of a strike, the most masks
// of a strike, and the most bytes of those masks.
const SLOTS: i32 = 4096;

const MASKS: i32 = 2048;

const BYTES: i32 = 1048576;

// The most strikes of the fonts of a document.
const STRIKES: i32 = 32;

// The masks of the glyphs of the font `face` at one size. `a` and `d`
// are the scales from the units of the font program to pixels. An entry
// of `slots` is 0, or 1 more than an index in `keys` and `masks`. A key
// has the glyph and the place of its origin in a pixel. The place of a
// mask is from the pixel of the origin.
struct Strike { face: i32, a: f64, d: f64, slots: i32[], keys: i32[], masks: vector.Mask[], bytes: i32 }

// A strike with no mask.
function strike(face: i32, a: f64, d: f64): Strike {
  return Strike { face: face, a: a, d: d, slots: [], keys: [], masks: [], bytes: 0 };
}

@inline
function slot_of(key: i32): i32 {
  return key * 73 + (key >> 5) * 151 & SLOTS - 1;
}

// The index of the mask of `key` in `s`, or -1.
function (s: Strike) find(key: i32): i32 {
  if s.slots.len() == 0 {
    return -1;
  }
  let at = slot_of(key);
  for probe in 0..SLOTS {
    let k = s.slots[at];
    if k == 0 {
      return -1;
    }
    if s.keys[k - 1] == key {
      return k - 1;
    }
    at = at + 1 & SLOTS - 1;
  }
  return -1;
}

// `s` with the mask `m` for `key`, as its last mask. A strike with no
// more room starts again with no mask.
function (own s: Strike) with_mask(key: i32, m: vector.Mask): Strike {
  let Strike { face, a, d, slots, keys, masks, bytes } = s;
  let size = m.coverage.len();
  if slots.len() == 0 || keys.len() >= MASKS || bytes + size > BYTES {
    slots = __alloc_i32(SLOTS);
    keys = [];
    masks = [];
    bytes = 0;
  }
  let at = slot_of(key);
  while slots[at] != 0 {
    at = at + 1 & SLOTS - 1;
  }
  return Strike { face: face, a: a, d: d, slots: slots.with(at, keys.len() + 1), keys: keys.append(key), masks: masks.append(m), bytes: bytes + size };
}

// The index of the strike of the font `face` with the scales `a` and
// `d` in `strikes`, or -1.
function strike_at(strikes: [Strike], face: i32, a: f64, d: f64): i32 {
  for k in 0..strikes.len() {
    if strikes[k].face == face && strikes[k].a == a && strikes[k].d == d {
      return k;
    }
  }
  return -1;
}

// The strike `fresh` and `known` with no mask in its place, with the
// index of that place. The strike takes the place of the strike at `k`
// that has its font and its scales. For `k` below 0, it is a new strike,
// or it takes the place of the oldest strike.
function lent_strike(own known: Known, k: i32, fresh: Strike): (Strike, Known, i32) {
  let Known { numbers, faces, strikes, turn, substitutes, images } = known;
  let none = strike(fresh.face, fresh.a, fresh.d);
  if k >= 0 {
    let found = strikes[k];
    return (found, Known { numbers: numbers, faces: faces, strikes: strikes.with(k, none), turn: turn, substitutes: substitutes, images: images }, k);
  }
  if strikes.len() < STRIKES {
    let at = strikes.len();
    return (fresh, Known { numbers: numbers, faces: faces, strikes: strikes.append(none), turn: turn, substitutes: substitutes, images: images }, at);
  }
  let at = turn % STRIKES;
  return (fresh, Known { numbers: numbers, faces: faces, strikes: strikes.with(at, none), turn: turn + 1, substitutes: substitutes, images: images }, at);
}

// The mask of the glyph `g` of `p` in a strike with the scales `a` and
// `d`. The origin of the glyph is at the place (px, py) of a pixel. A
// glyph that is more than `REACH` pixels from its origin gives `None`.
// Also the part of the budget that the outline and the mask use. A mask
// that needs more than `most` has no pixel, and the cost is then more
// than `most`.
function glyph_mask(p: Program, g: i32, a: f64, d: f64, px: i32, py: i32, most: i64): (Option[vector.Mask], i64) {
  let outline = p.path(g);
  let cost = outline.verbs.len() as i64 * EDGE;
  let placed = outline.transformed(vector.Matrix { a: a, b: 0.0, c: 0.0, d: d, e: px as f64 / (ACROSS as f64), f: py as f64 / (DOWN as f64) });
  let Some(b) = placed.bounds() else {
    return (Some(vector.Mask { left: 0, top: 0, width: 0, height: 0, coverage: [] }), cost);
  };
  let reach = REACH as f64;
  if b.left >= -reach && b.top >= -reach && b.right <= reach && b.bottom <= reach {
    let (m, work) = vector.fill_with(placed, vector.NonZero, vector.Region { left: -REACH, top: -REACH, width: 2 * REACH, height: 2 * REACH }, most - cost);
    return (Some(m), cost + work);
  }
  return (None, cost);
}

// `out` with the colour `c` over the pixels of the mask `m`, moved by
// (x, y). A paint changes only the pixels in `within`, which is the
// rectangle of `clip`. The picture has `w` pixels in a row.
function stamped(own out: u8[], w: i32, m: vector.Mask, x: i32, y: i32, within: vector.Region, clip: Clip, c: Color): u8[] {
  let left = m.left + x;
  let top = m.top + y;
  let p = Part {
    left: left,
    top: top,
    row: (within.top - top).max(0),
    rows: (within.top + within.height - top).min(m.height),
    col: (within.left - left).max(0),
    cols: (within.left + within.width - left).min(m.width),
  };
  return painted_part(out, w, m, p, clip, c, 255);
}

// The pixel of the place `q`, which is a count of `parts` of a pixel, and
// the part of that pixel.
@inline
function split(q: i32, parts: i32): (i32, i32) {
  let part = (q % parts + parts) % parts;
  return ((q - part) / parts, part);
}
```

### Paints

A *run* is the state of the module while it paints one page. `paint` gives the pixels of a mask their colour, and it takes the cost of the mask from the budget. The cost is in proportion to the rectangle of the mask, because `painted` looks at each pixel of that rectangle. A kind of paint that does more work for each pixel uses a count of that cost. The counts keep the time of one unit of the budget near that of a fill. Thus the budget of a page is also a limit on its time.

```fern
<<paints>>=
// A colour space that the content named `name`.
struct Chosen { name: string, space: Space }

// The parts of the resources that the content names. `base` is the
// matrix at the start of the content, which takes the space of a pattern
// to pixels. `kept` has the shadings that the content named, and `tiles`
// has the pictures of the patterns of tiles that it named. `marks` is
// the count of the marked-content sequences that are open. `hidden` is
// that count at the start of the sequence that hides the content, or 0
// for content that shows. `chosen` has the last colour spaces that the
// content named, `KEPT` of them at most.
struct Scope {
  resources: pdf.Object,
  objects: pdf.Object,
  spaces: pdf.Object,
  states: pdf.Object,
  fonts: pdf.Object,
  patterns: pdf.Object,
  shadings: pdf.Object,
  base: vector.Matrix,
  kept: Kept[],
  tiles: Laid[],
  properties: pdf.Object,
  marks: i32,
  hidden: i32,
  chosen: Chosen[],
}

// The scope of the resources `resources` for content that starts with the
// matrix `base`, and the cost of the read.
function scope_of(d: read.Document, resources: pdf.Object, base: vector.Matrix): (Scope, i64) {
  let (objects, first) = d.get_with_cost(resources, "XObject");
  let (spaces, second) = d.get_with_cost(resources, "ColorSpace");
  let (states, third) = d.get_with_cost(resources, "ExtGState");
  let (fonts, fourth) = d.get_with_cost(resources, "Font");
  let (patterns, fifth) = d.get_with_cost(resources, "Pattern");
  let (shadings, sixth) = d.get_with_cost(resources, "Shading");
  let (properties, seventh) = d.get_with_cost(resources, "Properties");
  let scope = Scope {
    resources: resources,
    objects: objects,
    spaces: spaces,
    states: states,
    fonts: fonts,
    patterns: patterns,
    shadings: shadings,
    base: base,
    kept: [],
    tiles: [],
    properties: properties,
    marks: 0,
    hidden: 0,
    chosen: [],
  };
  return (scope, first + second + third + fourth + fifth + sixth + seventh);
}

// The state of the module while it paints the content of one page.
struct Run {
  out: u8[],
  w: i32,
  h: i32,
  g: Graphics,
  // The graphics states that `q` saved: the first `depth` of `saved`. `Q`
  // does not take off the first `floor` of them.
  saved: Graphics[],
  depth: i32,
  floor: i32,
  trace: Trace,
  scope: Scope,
  // The forms that the module is in.
  forms: i32[],
  budget: i64,
  // The text matrix, and the text matrix at the start of the line.
  text: vector.Matrix,
  line: vector.Matrix,
  // The glyphs of a text object that go into the clip at its end. Their
  // points are pixels.
  letters: vector.Path,
  known: Known,
  // The state of the optional content of the document.
  layers: read.Layers,
  // The rectangle of the paint in the pixels, and a spare layer.
  layer: Layer,
}

// The part of the budget that the mask `m` uses: 1 for each 16 pixels of
// its rectangle, and 1 more.
@inline
function cost_of(m: vector.Mask): i64 {
  return m.width as i64 * (m.height as i64) / 16i64 + 1i64;
}

// The part of the budget that each edge of a stroke uses.
const EDGE: i64 = 16i64;

// The part of the budget that each operator of the content uses.
const OPERATOR: i64 = 16i64;

// The count of the costs of a mask that a clip uses.
const CLIP: i64 = 2i64;

// The count of the costs of its mask that the paint of an image uses.
const PICTURE: i64 = 8i64;

// The count of the costs of its mask that a shading along an axis uses,
// and the count for each other kind of shading. A shading with a `BBox`
// uses 2 times the count.
const ALONG: i64 = 8i64;

const AROUND: i64 = 16i64;

// The trace of `r`, and `r` with no path.
function (own r: Run) taken(): (Trace, Run) {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  return (trace, Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: no_trace(), scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: known, layers: layers, layer: layer });
}

// `r` with the colour `c` over the pixels of the mask `m`.
function (own r: Run) paint(m: vector.Mask, c: Color, alpha: i32): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let cost = cost_of(m);
  let next = painted(out, w, m, g.clip, c, alpha);
  return Run { out: next, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: layer.with_mask(m) };
}

// Whether a fill with the graphics state of `r` has a paint.
function (r: Run) fills(): bool {
  return r.g.fill_alpha != 0 && (!r.g.fill.none || r.g.fill_pattern.len() > 0);
}

// Whether a stroke with the graphics state of `r` has a paint.
function (r: Run) draws(): bool {
  return r.g.stroke_alpha != 0 && (!r.g.stroke.none || r.g.stroke_pattern.len() > 0);
}

// The pixels of a fill of `path` with the rule `rule`, and `r` after the
// cost of them.
function (own r: Run) fill_mask(path: vector.Path, rule: vector.Rule): (Run, vector.Mask) {
  let (m, work) = vector.fill_with(path.transformed(r.g.matrix), rule, region_of(r.g.clip, r.w, r.h), r.budget);
  return (Run { ...r, budget: r.budget - work }, m);
}

// The pixels of a stroke of `path`, and `r` after the cost of them.
function (own r: Run) stroke_mask(path: vector.Path): (Run, vector.Mask) {
  let most = if r.budget / EDGE < vector.MAX_EDGES as i64 { (r.budget / EDGE) as i32 } else { vector.MAX_EDGES };
  let (m, made, work) = vector.stroke_with(path, r.g.nib(), r.g.matrix, region_of(r.g.clip, r.w, r.h), most, r.budget);
  return (Run { ...r, budget: r.budget - made as i64 * EDGE - r.g.pen.dashes.len() as i64 - work }, m);
}

// `r` after a paint of the pixels `m` with the colour or the pattern of a
// fill.
function (own r: Run) fill_in(m: vector.Mask): Run {
  if r.budget < 0i64 {
    return r;
  }
  let (c, alpha) = (r.g.fill, r.g.fill_alpha);
  if r.g.fill_pattern.len() > 0 {
    let p = r.g.fill_pattern[0];
    return r.with_pattern(m, p, alpha);
  }
  return r.paint(m, c, alpha);
}

// `r` after a paint of the pixels `m` with the colour or the pattern of a
// stroke.
function (own r: Run) stroke_in(m: vector.Mask): Run {
  if r.budget < 0i64 {
    return r;
  }
  let (c, alpha) = (r.g.stroke, r.g.stroke_alpha);
  if r.g.stroke_pattern.len() > 0 {
    let p = r.g.stroke_pattern[0];
    return r.with_pattern(m, p, alpha);
  }
  return r.paint(m, c, alpha);
}

// `r` after a fill of `path` with the rule `rule`.
function (own r: Run) filled(path: vector.Path, rule: vector.Rule): Run {
  if !r.fills() {
    return r;
  }
  let (spent, m) = r.fill_mask(path, rule);
  return spent.fill_in(m);
}

// `r` after a stroke of `path`.
function (own r: Run) stroked(path: vector.Path): Run {
  if !r.draws() {
    return r;
  }
  let (spent, m) = r.stroke_mask(path);
  return spent.stroke_in(m);
}

// The mask `m` of a paint below a paint with the mask `top` and the alpha
// `alpha`. The result has no part of the pixels of `top`. A pixel that
// `top` covers in part gets more, because the paint of `top` then takes a
// part of it.
function below(own m: vector.Mask, top: vector.Mask, alpha: i32): vector.Mask {
  let vector.Mask { left, top: first, width, height, coverage: out } = m;
  let from = left.max(top.left);
  let to = (left + width).min(top.left + top.width);
  for y in first.max(top.top)..(first + height).min(top.top + top.height) {
    let (row, over) = ((y - first) * width - left, (y - top.top) * top.width - top.left);
    for x in from..to {
      let n = top.coverage[over + x] as i32;
      if n != 0 {
        let left_over = 65025 - n * alpha;
        let share = if left_over == 0 { 0 } else { (out[row + x] as i32 * (255 - n) * 255 + left_over / 2) / left_over };
        out = out.with(row + x, share as u8);
      }
    }
  }
  return vector.Mask { left: left, top: first, width: width, height: height, coverage: out };
}

// `r` after a fill and a stroke of `path` by one operator. The stroke
// replaces the fill, also when it is not opaque.
function (own r: Run) filled_and_stroked(path: vector.Path, rule: vector.Rule): Run {
  let alpha = r.g.stroke_alpha;
  let hides = alpha == 255 && r.g.veil.len() == 0;
  if hides || !r.fills() || !r.draws() || r.g.stroke_pattern.len() > 0 {
    return r.filled(path, rule).stroked(path);
  }
  let (one, inside) = r.fill_mask(path, rule);
  let (two, line) = one.stroke_mask(path);
  if two.budget < 0i64 {
    return two;
  }
  let spent = Run { ...two, budget: two.budget - cost_of(line) };
  return spent.fill_in(below(inside, line, alpha)).stroke_in(line);
}

// `r` with a clip that has only the pixels in `path`, whose points are
// pixels.
function (own r: Run) clipped(path: vector.Path, rule: vector.Rule): Run {
  let (m, work) = vector.fill_with(path, rule, region_of(r.g.clip, r.w, r.h), r.budget);
  let veil = r.g.veil;
  let cost = work + CLIP * cost_of(m) * ((1 + veil.len()) as i64);
  let g = Graphics { ...r.g, clip: narrowed(r.g.clip, m), veil: shaped(veil, m) };
  return Run { ...r, g: g, budget: r.budget - cost };
}

// The rule of a paint operator: 1 for a fill, 2 for a fill with the
// even-odd rule, and 0 for no fill.
function fill_of(name: string): i32 {
  if name == "f" || name == "F" || name == "B" || name == "b" {
    return 1;
  }
  return if name == "f*" || name == "B*" || name == "b*" { 2 } else { 0 };
}

function strokes(name: string): bool {
  return name == "S" || name == "s" || name == "B" || name == "B*" || name == "b" || name == "b*";
}

function closes(name: string): bool {
  return name == "s" || name == "b" || name == "b*";
}

@inline
function rule_of(n: i32): vector.Rule {
  return if n == 2 { vector.EvenOdd } else { vector.NonZero };
}

// `r` after the paint operator `name`, which ends the path.
function (own r: Run) shown(name: string): Run {
  let (trace, rest) = r.taken();
  let Trace { path: open, x: _, y: _, sx: _, sy: _, clip } = trace;
  let path = if closes(name) { open.close() } else { open };
  let rule = fill_of(name);
  r = rest;
  if rule != 0 && strokes(name) {
    r = r.filled_and_stroked(path, rule_of(rule));
  } else if rule != 0 {
    r = r.filled(path, rule_of(rule));
  } else if strokes(name) {
    r = r.stroked(path);
  }
  if clip != 0 {
    let m = r.g.matrix;
    r = r.clipped(path.transformed(m), rule_of(clip));
  }
  return r;
}
```

### Layers

A *layer* has the pixels of a paint that does not go over the page directly. The pixels of a layer start with no paint. Each paint function keeps the part of a pixel that has paint in the fourth byte of the pixel. A layer thus has the alpha of each of its pixels, and its three levels have that alpha as a factor.

A blend mode other than `Normal` needs a layer. The module paints the object in the layer, and then the layer goes over the page. For each pixel, the colour of the layer and the colour of the page give a third colour by the function of the blend mode. A pixel of the page with no paint has no colour for that function: the colour of the layer goes there as it is.

A *transparency group* is a form that paints as one object. A blend mode in an *isolated* group uses only the paint of the group, so such a group paints in a layer. The alpha of the graphics state applies to the layer one time. When the graphics state has no alpha, no blend mode and no soft mask, only a blend mode in the group needs the layer. A layer has a cost for each pixel, so the module first looks for a possible blend mode in the content and its resources. When there is none, the content paints directly on the pixels below the group.

A group that is not isolated has the pixels below it as its *backdrop*: a blend mode in the group uses them. With no alpha, no blend mode and no soft mask in the graphics state, the content of such a group paints directly on those pixels. If not, the content paints in a layer first. A layer has only the paint of the group, so its colours are correct when no paint in the group had a blend mode.

When a paint had a blend mode, the content paints a second time, directly on the backdrop. The layer then gives the alpha of the group at each pixel. The second paint gives the colour, after the module removes the colour of the backdrop from it. For the alpha `b` of the backdrop and the alpha `g` of the group, the colour is `full + (full - below) * (b / g - b)`.

In a *knockout* group, each element replaces the paint of the elements before it. The module first paints the element in a spare layer with no alpha, no blend mode and no soft mask. That paint gives the *shape* of the element. It then paints the element on a *canvas*, which has the pixels below the group. For the part `s` of a pixel in the shape, the new level is `canvas + (1 - s) * (before - below)`. The levels of a pixel and its alpha have the same rule.

An element that hides the pixels below its shape has the same result from a usual paint. The module thus uses the canvas only for the other elements, and it makes the canvas at the first of them.

A blend mode uses the colour of the paint below it, without the white of the paper. The pixels of a page have that white as a part of their levels, and the pixels of a layer do not. A run thus knows which of the two its pixels are.

A *soft mask* has a value from 0 to 1 for each pixel, and that value multiplies the alpha of a paint. The values come from a group, which paints in a layer one time, when the content sets the graphics state. The module then keeps the values as a part of the clip: each paint function has the clip already. The graphics state also keeps the clip with no soft mask, for the state that removes the mask.

```fern
<<layers>>=
// A rectangle of pixels that paint changed: the columns from `left` to
// before `right`, and the rows from `top` to before `bottom`. It has no
// pixel when `right` is not more than `left`.
struct Mark { left: i32, top: i32, right: i32, bottom: i32 }

function no_mark(): Mark {
  return Mark { left: 0, top: 0, right: 0, bottom: 0 };
}

// `m` with the rectangle of `width` by `height` pixels at (left, top).
function (m: Mark) with(left: i32, top: i32, width: i32, height: i32): Mark {
  if width <= 0 || height <= 0 {
    return m;
  }
  if m.right <= m.left {
    return Mark { left: left, top: top, right: left + width, bottom: top + height };
  }
  return Mark { left: m.left.min(left), top: m.top.min(top), right: m.right.max(left + width), bottom: m.bottom.max(top + height) };
}

// True when `m` has each pixel of the rectangle of `width` by `height`
// pixels at (left, top).
function (m: Mark) has(left: i32, top: i32, width: i32, height: i32): bool {
  return left >= m.left && top >= m.top && left + width <= m.right && top + height <= m.bottom;
}

// The part of `m` in a picture of `w` by `h` pixels.
function (m: Mark) region(w: i32, h: i32): vector.Region {
  let (left, top) = (m.left.max(0), m.top.max(0));
  let (right, bottom) = (m.right.min(w), m.bottom.min(h));
  if right <= left || bottom <= top {
    return vector.Region { left: 0, top: 0, width: 0, height: 0 };
  }
  return vector.Region { left: left, top: top, width: right - left, height: bottom - top };
}

// The state of the layers of a run. `mark` is the rectangle of the paint
// in the pixels of the run. `spare` is a layer with no paint for the
// next paint that needs one, or no bytes. `paper` is true when the
// pixels of the run are those of a page, which have white paper below
// their paint. The pixels of each other run are those of a layer.
// `blends` is true when a paint in the pixels had a blend mode other
// than `Normal`.
// `knock` has the backdrop of a knockout group.
struct Layer { spare: u8[], mark: Mark, paper: bool, blends: bool, knock: Knock }

function no_layer(): Layer {
  return Layer { spare: [], mark: no_mark(), paper: false, blends: false, knock: no_knock() };
}

function (own l: Layer) with_knock(knock: Knock): Layer {
  let Layer { spare, mark, paper, blends, knock: _ } = l;
  return Layer { spare: spare, mark: mark, paper: paper, blends: blends, knock: knock };
}

function (own l: Layer) with_mark(m: Mark): Layer {
  let Layer { spare, mark, paper, blends, knock } = l;
  return Layer { spare: spare, mark: mark.with(m.left, m.top, m.right - m.left, m.bottom - m.top), paper: paper, blends: blends, knock: knock };
}

// The state of the pixels below a layer: the parts of their `Layer`
// without the spare layer.
struct Under { mark: Mark, paper: bool, blends: bool, knock: Knock }

// The pixels below a knockout group, for a run whose content is that
// group: `on` is false for each other run. `base` has the pixels of the
// rectangle `box`, or no bytes when they have no paint. `canvas` has the
// size of a layer and the same pixels in `box`. It has no bytes before
// the first element that needs it.
struct Knock { on: bool, box: vector.Region, base: u8[], canvas: u8[] }

function no_knock(): Knock {
  return Knock { on: false, box: vector.Region { left: 0, top: 0, width: 0, height: 0 }, base: [], canvas: [] };
}

function (own l: Layer) with_mask(m: vector.Mask): Layer {
  if l.mark.has(m.left, m.top, m.width, m.height) {
    return l;
  }
  let Layer { spare, mark, paper, blends, knock } = l;
  return Layer { spare: spare, mark: mark.with(m.left, m.top, m.width, m.height), paper: paper, blends: blends, knock: knock };
}

// The level of a channel of a layer with no alpha as a factor. `level`
// has the alpha `a` as a factor.
@inline
function bare(level: u8, a: i32): i32 {
  return ((level as i32 * 255 + a / 2) / a).min(255);
}

// The level of a channel of the page with no part of the white paper.
// The pixel has paint in the part `a` of 255.
@inline
function unpapered(level: u8, a: i32): i32 {
  return (((level as i32 + a - 255).max(0) * 255 + a / 2) / a).min(255);
}

@inline
function multiplied(b: i32, s: i32): i32 {
  return (b * s + 127) / 255;
}

@inline
function screened(b: i32, s: i32): i32 {
  return b + s - multiplied(b, s);
}

// `HardLight` for the level `s` over the level `b`.
@inline
function hard(b: i32, s: i32): i32 {
  return if s < 128 { multiplied(b, 2 * s) } else { screened(b, 2 * s - 255) };
}

// `SoftLight` for the level `s` over the level `b`.
function soft(b: i32, s: i32): i32 {
  let (cb, cs) = (b as f64 / 255.0, s as f64 / 255.0);
  if cs <= 0.5 {
    return ((cb - (1.0 - 2.0 * cs) * cb * (1.0 - cb)) * 255.0 + 0.5) as i32;
  }
  let d = if cb <= 0.25 { ((16.0 * cb - 12.0) * cb + 4.0) * cb } else { cb.sqrt() };
  return ((cb + (2.0 * cs - 1.0) * (d - cb)) * 255.0 + 0.5) as i32;
}

// `ColorDodge` and `ColorBurn` for the level `s` over the level `b`.
function dodged(b: i32, s: i32): i32 {
  if b == 0 {
    return 0;
  }
  return if s == 255 { 255 } else { (b * 255 / (255 - s)).min(255) };
}

function burned(b: i32, s: i32): i32 {
  if b == 255 {
    return 255;
  }
  return if s == 0 { 0 } else { 255 - ((255 - b) * 255 / s).min(255) };
}

// The level `s` over the level `b` with the blend mode `mode`, for the
// modes that have a contrast: from `Overlay` to `SoftLight` without
// `Darken` and `Lighten`.
function contrasted(mode: i32, b: i32, s: i32): i32 {
  if mode == 3 {
    return hard(s, b);
  }
  if mode == 6 {
    return dodged(b, s);
  }
  if mode == 7 {
    return burned(b, s);
  }
  return if mode == 8 { hard(b, s) } else { soft(b, s) };
}

// The level `s` over the level `b` with the blend mode `mode`, which
// uses each channel alone: a mode from `Multiply` to `Exclusion`.
function blend_level(mode: i32, b: i32, s: i32): i32 {
  if mode == 1 {
    return multiplied(b, s);
  }
  if mode == 2 {
    return screened(b, s);
  }
  if mode == 4 || mode == 5 {
    return if mode == 4 { b.min(s) } else { b.max(s) };
  }
  if mode == 10 {
    return (b - s).abs();
  }
  if mode == 11 {
    return b + s - (2 * b * s + 127) / 255;
  }
  return contrasted(mode, b, s);
}

// The lightness of a colour, and the range of its levels.
function lightness(r: f64, g: f64, b: f64): f64 {
  return 0.3 * r + 0.59 * g + 0.11 * b;
}

function range_of(c: Color): f64 {
  return (c.r.max(c.g).max(c.b) - c.r.min(c.g).min(c.b)) as f64;
}

// The level `v` of a colour with the lightness `l`, moved to the range
// from 0 to 255. `low` and `high` are the least and the greatest level
// of the colour.
function fitted_level(v: f64, l: f64, low: f64, high: f64): i32 {
  let out = v;
  if low < 0.0 {
    out = l + (out - l) * l / (l - low);
  }
  if high > 255.0 {
    out = l + (out - l) * (255.0 - l) / (high - l);
  }
  return (out + 0.5).max(0.0).min(255.0) as i32;
}

// The colour (r, g, b) with the lightness `l`.
function lit(r: f64, g: f64, b: f64, l: f64): Color {
  let d = l - lightness(r, g, b);
  let (x, y, z) = (r + d, g + d, b + d);
  let (low, high) = (x.min(y).min(z), x.max(y).max(z));
  return Color { r: fitted_level(x, l, low, high), g: fitted_level(y, l, low, high), b: fitted_level(z, l, low, high), none: false };
}

// The colour `c` with the range `range` of its levels and the lightness
// `l`.
function ranged(c: Color, range: f64, l: f64): Color {
  let low = c.r.min(c.g).min(c.b) as f64;
  let wide = range_of(c);
  if wide <= 0.0 {
    return lit(0.0, 0.0, 0.0, l);
  }
  let k = range / wide;
  return lit((c.r as f64 - low) * k, (c.g as f64 - low) * k, (c.b as f64 - low) * k, l);
}

// The colour `s` over the colour `b` with the blend mode `mode`, which
// uses the three channels together: a mode from `Hue` to `Luminosity`.
function toned(mode: i32, b: Color, s: Color): Color {
  let below = lightness(b.r as f64, b.g as f64, b.b as f64);
  if mode == 12 {
    return ranged(s, range_of(b), below);
  }
  if mode == 13 {
    return ranged(b, range_of(s), below);
  }
  if mode == 14 {
    return lit(s.r as f64, s.g as f64, s.b as f64, below);
  }
  return lit(b.r as f64, b.g as f64, b.b as f64, lightness(s.r as f64, s.g as f64, s.b as f64));
}

// The colour `s` over the colour `b` with the blend mode `mode`.
function blend_of(mode: i32, b: Color, s: Color): Color {
  if mode >= 12 {
    return toned(mode, b, s);
  }
  return Color { r: blend_level(mode, b.r, s.r), g: blend_level(mode, b.g, s.g), b: blend_level(mode, b.b, s.b), none: false };
}

// The colour of the paint of the pixel at `i` of `pixels`. The part `a`
// of the pixel has paint, and `a` is not 0. `paper` is true for the
// pixels of a page.
@inline
function paint_at(pixels: [u8], i: i32, a: i32, paper: bool): Color {
  if a == 255 {
    return Color { r: pixels[i] as i32, g: pixels[i + 1] as i32, b: pixels[i + 2] as i32, none: false };
  }
  if paper {
    return Color { r: unpapered(pixels[i], a), g: unpapered(pixels[i + 1], a), b: unpapered(pixels[i + 2], a), none: false };
  }
  return Color { r: bare(pixels[i], a), g: bare(pixels[i + 1], a), b: bare(pixels[i + 2], a), none: false };
}

// `page` with the colour `s` over its pixel at `i`, with the alpha `a`
// and the blend mode `mode`.
function blended_color(own page: u8[], i: i32, s: Color, a: i32, mode: i32, paper: bool): u8[] {
  let below = page[i + 3] as i32;
  if mode == 0 || below == 0 {
    return over(page, i, s, a);
  }
  let c = blend_of(mode, paint_at(page, i, below, paper), s);
  let none = 255 - below;
  let both = Color { r: (none * s.r + below * c.r + 127) / 255, g: (none * s.g + below * c.g + 127) / 255, b: (none * s.b + below * c.b + 127) / 255, none: false };
  return over(page, i, both, a);
}

// `page` with the pixels of the layer `layer` over it, in the rectangle
// `box`. The two have `w` pixels in a row. `alpha` is the alpha of the
// layer, and `mode` is its blend mode. `values` has the value of a soft
// mask for each pixel of the layer that has paint.
function composed(own page: u8[], layer: [u8], w: i32, box: vector.Region, mode: i32, alpha: i32, values: Clip, paper: bool): u8[] {
  let whole = alpha == 255 && values.all;
  for y in box.top..box.top + box.height {
    for x in box.left..box.left + box.width {
      let i = 4 * (y * w + x);
      let cover = layer[i + 3] as i32;
      if cover != 0 {
        let a = if whole { cover } else { (cover * ((alpha * clip_at(values, x, y) + 127) / 255) + 127) / 255 };
        page = blended_color(page, i, paint_at(layer, i, cover, false), a, mode, paper);
      }
    }
  }
  return page;
}

// The pixels of the rectangle `box` of `pixels`, which has `w` pixels in
// a row.
function pixels_in(pixels: [u8], w: i32, box: vector.Region): u8[] {
  let out = __alloc_u8(4 * box.width * box.height);
  for y in 0..box.height {
    let from = 4 * ((box.top + y) * w + box.left);
    let to = 4 * y * box.width;
    for k in 0..4 * box.width {
      out = out.with(to + k, pixels[from + k]);
    }
  }
  return out;
}

// `pixels` with the pixels `kept` of `pixels_in` in the rectangle `box`
// again.
function put_back(own pixels: u8[], w: i32, box: vector.Region, kept: [u8]): u8[] {
  for y in 0..box.height {
    let to = 4 * ((box.top + y) * w + box.left);
    let from = 4 * y * box.width;
    for k in 0..4 * box.width {
      pixels = pixels.with(to + k, kept[from + k]);
    }
  }
  return pixels;
}

// The part of the rectangle `a` that is in the rectangle `b`.
function overlap(a: vector.Region, b: vector.Region): vector.Region {
  let (left, top) = (a.left.max(b.left), a.top.max(b.top));
  let (right, bottom) = ((a.left + a.width).min(b.left + b.width), (a.top + a.height).min(b.top + b.height));
  if right <= left || bottom <= top {
    return vector.Region { left: 0, top: 0, width: 0, height: 0 };
  }
  return vector.Region { left: left, top: top, width: right - left, height: bottom - top };
}

// The level `full` of the paint of a group over a backdrop, without the
// level `below` of the backdrop. The part `a` of the pixel had paint
// before the group, and the group has the alpha `cover`.
@inline
function without(full: i32, below: i32, a: i32, cover: i32): i32 {
  return (full + (full - below) * a * (255 - cover) / (255 * cover)).clamp(0, 255);
}

// `page` with the paint of a group that is not isolated over it, in the
// rectangle `box`. `layer` has the paint of the group alone, which gives
// its alpha. `full` has the pixels of the rectangle `kept` with the
// group over the pixels of `page`, with no alpha and no blend mode of the
// group. The colour of the group at a pixel is the colour of `full`
// without the colour of `page`.
function backed(own page: u8[], layer: [u8], full: [u8], w: i32, kept: vector.Region, box: vector.Region, mode: i32, alpha: i32, values: Clip, paper: bool): u8[] {
  for y in box.top..box.top + box.height {
    for x in box.left..box.left + box.width {
      let i = 4 * (y * w + x);
      let j = 4 * ((y - kept.top) * kept.width + x - kept.left);
      let cover = layer[i + 3] as i32;
      let all = full[j + 3] as i32;
      if cover != 0 && all != 0 {
        let below = page[i + 3] as i32;
        let n = paint_at(full, j, all, paper);
        let s = n;
        if below != 0 && cover != 255 {
          let b = paint_at(page, i, below, paper);
          s = Color { r: without(n.r, b.r, below, cover), g: without(n.g, b.g, below, cover), b: without(n.b, b.b, below, cover), none: false };
        }
        let a = (cover * ((alpha * clip_at(values, x, y) + 127) / 255) + 127) / 255;
        page = blended_color(page, i, s, a, mode, paper);
      }
    }
  }
  return page;
}

// How a soft mask gets its values from the layer of its group. `back` is
// the colour below the group, for a mask of the luminosity. `table` has
// the value of the mask for each level of the alpha or of the
// luminosity.
struct Soft { luminosity: bool, back: Color, table: u8[] }

// The value of `s` for the pixel at `i` of the layer `layer`.
function (s: Soft) at(layer: [u8], i: i32): u8 {
  let cover = layer[i + 3] as i32;
  if !s.luminosity {
    return s.table[cover];
  }
  let none = 255 - cover;
  let r = layer[i] as i32 + (none * s.back.r + 127) / 255;
  let g = layer[i + 1] as i32 + (none * s.back.g + 127) / 255;
  let b = layer[i + 2] as i32 + (none * s.back.b + 127) / 255;
  return s.table[((30 * r + 59 * g + 11 * b) / 100).min(255)];
}

// The values of `s` for the pixels of the rectangle `box` of the layer
// `layer`, which has `w` pixels in a row.
function (s: Soft) values(layer: [u8], w: i32, box: vector.Region): Clip {
  let coverage = __alloc_u8(box.width * box.height);
  for y in 0..box.height {
    let row = 4 * ((box.top + y) * w + box.left);
    for x in 0..box.width {
      coverage = coverage.with(y * box.width + x, s.at(layer, row + 4 * x));
    }
  }
  return Clip { all: false, mask: vector.Mask { left: box.left, top: box.top, width: box.width, height: box.height, coverage: coverage } };
}

// `layer` with no paint in the rectangle `box`.
function cleared(own layer: u8[], w: i32, box: vector.Region): u8[] {
  for y in box.top..box.top + box.height {
    for i in 4 * (y * w + box.left)..4 * (y * w + box.left + box.width) {
      layer = layer.with(i, 0u8);
    }
  }
  return layer;
}

// The pixels below a new layer and the rectangle of their paint, and `r`
// with that layer for its paint. The paint in the layer has the blend
// mode `Normal`.
function (own r: Run) lifted(): (u8[], Under, Run) {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let Layer { spare, mark, paper, blends, knock } = layer;
  let made = spare.len() != 4 * w * h;
  let top = if made { __alloc_u8(4 * w * h) } else { spare };
  let cost = if made { (w * h / 16 + 1) as i64 } else { 0i64 };
  let plain = Graphics { ...g, blend: 0 };
  return (out, Under { mark: mark, paper: paper, blends: blends, knock: knock }, Run { out: top, w: w, h: h, g: plain, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: no_layer() });
}

// `r` with its layer over the pixels `page`, which become its pixels
// again. `under` is the rectangle of the paint in `page`. `mode` is the
// blend mode of the layer and of `r` after it, and `alpha` is the alpha
// of the layer. `values` has the values of a soft mask for the layer.
function (own r: Run) settled(own page: u8[], own under: Under, mode: i32, alpha: i32, values: Clip): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let Under { mark: before, paper, blends: had, knock } = under;
  let box = layer.mark.region(w, h);
  let next = composed(page, out, w, box, mode, alpha, values, paper);
  let spare = cleared(out, w, box);
  let cost = box.width as i64 * (box.height as i64);
  let after = Graphics { ...g, blend: mode };
  let blends = had || mode != 0;
  let both = Layer { spare: spare, mark: before.with(box.left, box.top, box.width, box.height), paper: paper, blends: blends, knock: knock };
  return Run { out: next, w: w, h: h, g: after, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: both };
}

// The values of the soft mask `soft` in the rectangle `box`, from the
// layer of `r`. Also `r` with the pixels `page` again, as they were
// before `lifted`. Each pixel of `box` uses 1 of the budget.
function (own r: Run) lowered(own page: u8[], own under: Under, soft: Soft, box: vector.Region): (Clip, Run) {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let Under { mark, paper, blends, knock } = under;
  let values = soft.values(out, w, box);
  let spare = cleared(out, w, layer.mark.region(w, h));
  let cost = box.width as i64 * (box.height as i64);
  return (values, Run { out: page, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: Layer { spare: spare, mark: mark, paper: paper, blends: blends, knock: knock } });
}
```

### Text

A text object is the content from `BT` to `ET`. The *text matrix* takes the units of the text to the units of the content. Each glyph moves that matrix by the width of the glyph. The module makes one path from the glyphs of each string, in the units of the content. It then fills or strokes that path as it does each other path.

The text render mode tells what a string does: fill, stroke, the two, or nothing. The modes from 4 also add the glyphs to a path that becomes a clip at the end of the text object.

```fern
<<text>>=
// The object number of the reference `o`, or -1.
function number_of(o: pdf.Object): i32 {
  if let pdf.Ref(number) = o {
    return number;
  }
  return -1;
}

// `r` with the font `name` of its resources in its fonts, and the index
// of that font. A name with no font gives the index 0.
function (own r: Run) loaded(d: read.Document, name: string): (Run, i32) {
  let value = read.get(r.scope.fonts, name);
  let number = number_of(value);
  let search = read.entry_count(r.scope.fonts) + r.known.numbers.len() as i64;
  if number >= 0 {
    for k in 0..r.known.numbers.len() {
      if r.known.numbers[k] == number {
        return (Run { ...r, budget: r.budget - search }, k);
      }
    }
  }
  let (dict, cost) = d.resolved_with_cost(value);
  let pdf.Dict(_) = dict else {
    return (Run { ...r, budget: r.budget - search - cost }, 0);
  };
  let (face, left) = face_of(d, dict, r.known.substitutes, r.budget - search - cost);
  let slot = r.known.faces.len();
  return (Run { ...r, known: Known { ...r.known, numbers: r.known.numbers.append(number), faces: r.known.faces.append(face) }, budget: left }, slot);
}

// `r` with the text state `style`.
function (own r: Run) with_style(style: Style): Run {
  return Run { ...r, g: Graphics { ...r.g, style: style } };
}

// `r` after `Tf` sets the font `name` and the size `size`.
function (own r: Run) with_face(d: read.Document, name: string, size: f64): Run {
  let (next, slot) = r.loaded(d, name);
  let style = Style { ...next.g.style, face: slot, size: size };
  return next.with_style(style);
}

// The text state `s` after the operator `name` sets one of its numbers
// to `n`.
function (s: Style) with_number(name: string, n: f64): Style {
  if name == "Tc" {
    return Style { ...s, spacing: n };
  }
  if name == "Tw" {
    return Style { ...s, word: n };
  }
  if name == "Tz" {
    return Style { ...s, scale: n * 0.01 };
  }
  if name == "TL" {
    return Style { ...s, leading: n };
  }
  if name == "Ts" {
    return Style { ...s, rise: n };
  }
  return Style { ...s, mode: if n >= 0.0 && n < 8.0 { n as i32 } else { 0 } };
}

// `r` with the start of a new line at (x, y) from the start of the line
// before.
function (own r: Run) lined(x: f64, y: f64): Run {
  let m = vector.translation(x, y).then(r.line);
  return Run { ...r, text: m, line: m };
}

// `r` after an operator that moves the text.
function (own r: Run) placed(op: read.Operation): Run {
  let name = op.operator;
  if name == "Td" {
    return r.lined(operand(op, 0), operand(op, 1));
  }
  if name == "TD" {
    let style = Style { ...r.g.style, leading: -operand(op, 1) };
    return r.with_style(style).lined(operand(op, 0), operand(op, 1));
  }
  if name == "Tm" {
    let m = vector.Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, text: m, line: m };
  }
  let leading = r.g.style.leading;
  return r.lined(0.0, -leading);
}

// What stays the same while one operator shows its strings. `stamps` is
// true when the module paints each glyph from the masks of a strike.
// `within` is the rectangle of `clip`, and `matrix` takes the units of
// the content to pixels.
struct Ink { stamps: bool, w: i32, within: vector.Region, clip: Clip, color: Color, matrix: vector.Matrix }

// The glyphs of the strings of one operator: the text matrix after the
// last glyph, and the part of the budget that they use. `path` has the
// glyphs in the units of the content, for text that the module does not
// stamp. `out` has the pixels of the picture and `strike` has the masks,
// for text that it stamps. `mark` is the rectangle of the pixels that the
// stamps changed.
struct Shown { path: vector.Path, text: vector.Matrix, cost: i64, out: u8[], strike: Strike, mark: Mark }

// The metrics of a glyph of a font that is not vertical.
const FLAT: font.Vertical = font.Vertical { fall: 0.0, x: 0.0, y: 0.0 };

// The matrix from the units of a program to the units of the text, for a
// glyph with the metrics `v`.
function shape_of(t: Style, upem: i32, v: font.Vertical): vector.Matrix {
  let unit = 1.0 / (upem as f64);
  return vector.Matrix { a: t.size * t.scale * unit, b: 0.0, c: 0.0, d: t.size * unit, e: -v.x * t.size * t.scale, f: t.rise - v.y * t.size };
}

// The move of the text after a glyph with the width `w` and the metrics
// `v`. `word` is the word spacing for that glyph.
function advance_of(c: Face, t: Style, w: f64, v: font.Vertical, word: f64): vector.Matrix {
  if c.font.vertical {
    return vector.translation(0.0, v.fall * t.size + t.spacing + word);
  }
  return vector.translation((w * t.size + t.spacing + word) * t.scale, 0.0);
}

// `s` with the outline of the glyph `g` of `p` in its path. `m` takes the
// units of the program to the units of the content.
function (own s: Shown) with_outline(p: Program, g: i32, m: vector.Matrix): Shown {
  let Shown { path, text, cost, out, strike, mark } = s;
  let outline = p.path(g);
  return Shown { path: path.with_path(outline, m), text: text, cost: cost + outline.verbs.len() as i64 * EDGE, out: out, strike: strike, mark: mark };
}

// The most pixels from the picture to the origin of a glyph that the
// module stamps.
const FAR: f64 = 1000000.0;

// `s` after a stamp of the glyph `g` of `p`. `m` takes the units of the
// program to pixels. A glyph with no mask in the strike gets one. A glyph
// that is too large for a mask is a fill of its outline. A glyph that
// needs more than `most` gets no mask and no pixel.
function (own s: Shown) with_stamp(p: Program, g: i32, m: vector.Matrix, ink: Ink, most: i64): Shown {
  if !(m.e.abs() < FAR && m.f.abs() < FAR) {
    return s;
  }
  let Shown { path, text, cost, out, strike, mark } = s;
  let (x, px) = split((m.e * (ACROSS as f64)).round() as i32, ACROSS);
  let (y, py) = split((m.f * (DOWN as f64)).round() as i32, DOWN);
  let key = g * (ACROSS * DOWN) + py * ACROSS + px;
  let k = strike.find(key);
  if k < 0 {
    let (made, more) = glyph_mask(p, g, strike.a, strike.d, px, py, most - cost);
    cost += more;
    if cost > most {
      return Shown { path: path, text: text, cost: cost, out: out, strike: strike, mark: mark };
    }
    if let Some(mask) = made {
      strike = strike.with_mask(key, mask);
      k = strike.keys.len() - 1;
    } else {
      let (whole, work) = vector.fill_with(p.path(g).transformed(m), vector.NonZero, ink.within, most - cost);
      cost += work + cost_of(whole);
      out = painted(out, ink.w, whole, ink.clip, ink.color, 255);
      mark = mark.with(whole.left, whole.top, whole.width, whole.height);
    }
  }
  if k >= 0 {
    let mask = strike.masks[k];
    cost += mask.coverage.len() as i64 / 16i64;
    out = stamped(out, ink.w, mask, x, y, ink.within, ink.clip, ink.color);
    mark = mark.with(mask.left + x, mask.top + y, mask.width, mask.height);
  }
  return Shown { path: path, text: text, cost: cost, out: out, strike: strike, mark: mark };
}

// `s` after the code `code` of `n` bytes in the font `c`. Each glyph
// uses 1 of the budget. A new outline uses 16 more for each of its verbs
// and the work of its mask. A stamp uses 1 more for each 16 pixels of its
// mask. `most` is the budget of the string.
function (own s: Shown) with_code(c: Face, t: Style, ink: Ink, n: i32, code: i64, most: i64): Shown {
  let w = if c.font.composite { c.font.wide(code) } else { c.font.width(code as i32) };
  let v = if c.font.vertical { c.font.tall(code) } else { FLAT };
  let g = c.glyph(n, code);
  let upem = c.program.units();
  if upem > 0 && g > 0 && t.mode != 3 {
    let shape = shape_of(t, upem, v).then(s.text);
    s = if ink.stamps { s.with_stamp(c.program, g, shape.then(ink.matrix), ink, most) } else { s.with_outline(c.program, g, shape) };
  }
  let word = if n == 1 && code == 32i64 { t.word } else { 0.0 };
  let Shown { path, text, cost, out, strike, mark } = s;
  return Shown { path: path, text: advance_of(c, t, w, v, word).then(text), cost: cost + 1i64, out: out, strike: strike, mark: mark };
}

// `s` after the string `b` in the font `c`. The string stops when its
// cost is more than `most`.
function (own s: Shown) with_string(c: Face, t: Style, ink: Ink, b: [u8], most: i64): Shown {
  let at = 0;
  while at < b.len() && s.cost <= most {
    let n = if c.font.composite { c.font.length_at(b, at) } else { 1 };
    s = s.with_code(c, t, ink, n, font.code_of(b[at:at + n]), most);
    at += n;
  }
  return s;
}

// `r` after a paint of the glyphs `path` in the text render mode `mode`.
function (own r: Run) inked(path: vector.Path, mode: i32): Run {
  if path.verbs.len() == 0 {
    return r;
  }
  if mode % 4 == 2 {
    r = r.filled_and_stroked(path, vector.NonZero);
  } else if mode % 2 == 0 {
    r = r.filled(path, vector.NonZero);
  } else if mode % 4 == 1 {
    r = r.stroked(path);
  }
  if mode >= 4 {
    let before = r.letters;
    let m = r.g.matrix;
    r = Run { ...r, letters: vector.path() };
    r = Run { ...r, letters: before.with_path(path, m) };
  }
  return r;
}

// The pixels of `r` and the strike for the text state of `r`, with `r`
// that has no pixel and no mask in that strike. Also the index of the
// strike in the fonts of `r`. `k` and `fresh` are as in `lent_strike`.
function (own r: Run) lent(k: i32, fresh: Strike): (u8[], Strike, Run, i32) {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let (strike, rest, at) = lent_strike(known, k, fresh);
  return (out, strike, Run { out: [], w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: rest, layers: layers, layer: layer }, at);
}

// `r` with the pixels `out`, and with the strike `s` at the index `k` of
// its strikes.
function (own r: Run) with_stamps(own out: u8[], s: Strike, k: i32, mark: Mark): Run {
  let Run { out: _, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let Known { numbers, faces, strikes, turn, substitutes, images } = known;
  let rest = Known { numbers: numbers, faces: faces, strikes: strikes.with(k, s), turn: turn, substitutes: substitutes, images: images };
  return Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: rest, layers: layers, layer: layer.with_mark(mark) };
}

// How `r` paints text of the font `c` in the text state `t`. The module
// stamps upright text that a fill paints with no alpha, when its em is
// `LARGEST` pixels at most. For such text, the result also has an empty
// strike. Its last part is the index of the strike with the same scales
// in the fonts, or -1.
function (r: Run) ink_of(c: Face, t: Style): (Ink, Strike, i32) {
  let ink = Ink { stamps: false, w: r.w, within: region_of(r.g.clip, r.w, r.h), clip: r.g.clip, color: r.g.fill, matrix: r.g.matrix };
  let none = strike(t.face, 0.0, 0.0);
  let upem = c.program.units();
  if upem == 0 || t.mode != 0 || r.g.fill.none || r.g.fill_alpha != 255 {
    return (ink, none, -1);
  }
  let m = shape_of(t, upem, FLAT).then(r.text).then(r.g.matrix);
  let em = upem as f64;
  if m.b == 0.0 && m.c == 0.0 && m.a.abs() * em <= LARGEST && m.d.abs() * em <= LARGEST {
    return (Ink { ...ink, stamps: true }, strike(t.face, m.a, m.d), strike_at(r.known.strikes, t.face, m.a, m.d));
  }
  return (ink, none, -1);
}

// `r` after it shows `items`: each string, and each number that moves
// the text back by a part of 1000 of the font size.
function (own r: Run) lettered(d: read.Document, items: [pdf.Object]): Run {
  let t = r.g.style;
  if let Drawn(_) = r.known.faces[t.face].program {
    return r.drawn_text(d, items);
  }
  return r.styled(items, t);
}

// `r` after it shows `items` with the text state `t`.
function (own r: Run) styled(items: [pdf.Object], t: Style): Run {
  let c = r.known.faces[t.face];
  let (ink, fresh, found) = r.ink_of(c, t);
  let pixels: u8[] = [];
  let masks = fresh;
  let index = found;
  if ink.stamps {
    let (lent, strike, rest, at) = r.lent(found, fresh);
    pixels = lent;
    masks = strike;
    r = rest;
    index = at;
  }
  let s = Shown { path: vector.path(), text: r.text, cost: 0i64, out: pixels, strike: masks, mark: no_mark() };
  for item in items {
    if let pdf.Text(b) = item {
      s = s.with_string(c, t, ink, b, r.budget);
    } else {
      let back = read.real(item) * 0.001 * t.size;
      let move = if c.font.vertical { vector.translation(0.0, -back) } else { vector.translation(-back * t.scale, 0.0) };
      s = Shown { ...s, text: move.then(s.text) };
    }
  }
  let Shown { path, text, cost, out, strike: after, mark } = s;
  r = Run { ...r, text: text, budget: r.budget - cost };
  if ink.stamps {
    return r.with_stamps(out, after, index, mark);
  }
  return r.inked(path, t.mode);
}

// `r` after an operator that shows text.
function (own r: Run) written(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if name == "\"" {
    let style = r.g.style.with_number("Tw", operand(op, 0)).with_number("Tc", operand(op, 1));
    r = r.with_style(style);
  }
  if name == "'" || name == "\"" {
    let leading = r.g.style.leading;
    r = r.lined(0.0, -leading);
  }
  let last = op.operands[op.operands.len() - 1];
  if let pdf.List(items) = last {
    return r.lettered(d, items);
  }
  return r.lettered(d, [last]);
}

// `r` at the end of a text object. The glyphs of the clip modes go into
// the clip.
function (own r: Run) ended(): Run {
  let letters = r.letters;
  if letters.verbs.len() == 0 {
    return r;
  }
  let rest = Run { ...r, letters: vector.path() };
  return rest.clipped(letters, vector.NonZero);
}

const SHOWS: string[] = ["Tj", "TJ", "'", "\""];

const MOVES: string[] = ["Td", "TD", "Tm", "T*"];

const STYLES: string[] = ["Tc", "Tw", "Tz", "TL", "Ts", "Tr"];

// Whether `name` is an operator of text.
function is_text(name: string): bool {
  return SHOWS.contains(name) || MOVES.contains(name) || STYLES.contains(name) || name == "BT" || name == "ET" || name == "Tf";
}

// `r` after the operator of text `op`.
function (own r: Run) typed(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if SHOWS.contains(name) {
    return r.written(d, op);
  }
  if MOVES.contains(name) {
    return r.placed(op);
  }
  if STYLES.contains(name) {
    let style = r.g.style.with_number(name, operand(op, 0));
    return r.with_style(style);
  }
  if name == "Tf" {
    return r.with_face(d, read.name_of(op.operands[0]), operand(op, 1));
  }
  if name == "BT" {
    return Run { ...r, text: vector.identity(), line: vector.identity(), letters: vector.path() };
  }
  return r.ended();
}
```

### Images

An image is a rectangle of *samples*. The dictionary of the image gives the count of its columns and of its rows, the bits of each number, and the colour space. The module reads the samples into bytes: one byte for each sample of a gray image, and three bytes for each sample of each other image. It also keeps one byte of alpha for each sample when the image has a mask.

The module keeps the samples of the images that it read in `Known`, with the object number of each. A page that paints one image many times reads it one time. A reader gives `Known` back for each section of a page. Each section then has the samples that the first one read.

The content paints an image in the unit square of the user space. The first row of the samples is at the top of the square. For each pixel of the square, the module finds the sample at the middle of the pixel. When the image has many more samples than the square has pixels, the module first makes a smaller image: each sample of the smaller image is the mean of a block of samples. It then takes the mean of four places in each pixel when the smaller image still has more samples than pixels.

An image with `Interpolate` that has fewer samples than pixels has a colour between the four samples about the middle of each pixel.

An image that the matrix does not turn has a faster paint for a row of pixels. The module first finds the colours of the row. It then writes 16 pixels in one step when these pixels have all their coverage. This paint is for an image with no alpha and a paint with no alpha, when the clip has each pixel of the picture.

```fern
<<images>>=
// The most samples of an image that the module reads.
const SAMPLES: i64 = 67108864i64;

// The samples of an image, row after row from its top. `data` has
// `parts` bytes for each sample: one gray level, or a red, a green and a
// blue. A stencil has 0 parts, and it paints the colour of the fill.
// `alpha` has one byte for each sample, and it is empty when each sample
// is opaque. `smooth` is true for an image with `Interpolate`.
struct Samples { width: i32, height: i32, parts: i32, data: u8[], alpha: u8[], smooth: bool }

@inline
function no_samples(): Samples {
  return Samples { width: 0, height: 0, parts: 0, data: [], alpha: [], smooth: false };
}

// What the dictionary of an image gives. `parts` is the count of the
// numbers of a sample, and `key` has the ranges of a colour key mask.
// `smooth` is the `Interpolate` entry. `jpx` is true for an image with
// the filter `JPXDecode`, and `soft` is its `SMaskInData` entry.
struct Header { width: i32, height: i32, bits: i32, stencil: bool, space: Space, parts: i32, decode: f64[], key: f64[], smooth: bool, jpx: bool, soft: i32 }

// The count of the numbers of a colour in the space `s`, or 0.
function parts_of(s: Space): i32 {
  if s.kind == INDEXED {
    return 1;
  }
  if s.kind == TINT {
    return s.tint[0].inputs;
  }
  if s.kind == LAB {
    return 3;
  }
  if s.kind == PROFILE {
    return s.profile[0].channels;
  }
  return if is_device(s.kind) { s.kind } else { 0 };
}

function is_true(o: pdf.Object): bool {
  if let pdf.Bool(b) = o {
    return b;
  }
  return false;
}

// The colour space `o` of an image, and the cost of the read. A name
// that is not a family is a name of `spaces`.
function image_space(d: read.Document, o: pdf.Object, spaces: pdf.Object): (Space, i64) {
  if let pdf.Name(name) = o {
    return space_named(d, spaces, name);
  }
  return space_in(d, o, 0);
}

// The header of the image dictionary `dict`, and the cost of the read.
// `spaces` has the colour spaces that an inline image can name.
function header_of(d: read.Document, dict: pdf.Object, spaces: pdf.Object): (Header, i64) {
  let (width, first) = d.get_with_cost(dict, "Width");
  let (height, second) = d.get_with_cost(dict, "Height");
  let (bits, third) = d.get_with_cost(dict, "BitsPerComponent");
  let (mask, fourth) = d.get_with_cost(dict, "ImageMask");
  let (decode, fifth) = numbers_of(d, read.get(dict, "Decode"));
  let (key, sixth) = numbers_of(d, read.get(dict, "Mask"));
  let stencil = is_true(mask);
  let (space, seventh) = if stencil { (plain(GRAY), 0i64) } else { image_space(d, read.get(dict, "ColorSpace"), spaces) };
  let (smooth, eighth) = d.get_with_cost(dict, "Interpolate");
  let (codec, ninth) = d.codec_with_cost(dict);
  let h = Header {
    width: read.int_of(width, 0),
    height: read.int_of(height, 0),
    bits: if stencil { 1 } else { read.int_of(bits, 0) },
    stencil: stencil,
    space: space,
    parts: parts_of(space),
    decode: decode,
    key: key,
    smooth: is_true(smooth),
    jpx: codec == "JPXDecode",
    soft: read.int_of(read.get(dict, "SMaskInData"), 0),
  };
  return (h, first + second + third + fourth + fifth + sixth + seventh + eighth + ninth);
}

// The count of the bytes of a row of the image `h`.
@inline
function (h: Header) stride(): i64 {
  return (h.width as i64 * (h.parts as i64) * (h.bits as i64) + 7i64) / 8i64;
}

// The part of the budget that the samples of the image `h` use: 1 for
// each sample. A space with inks also uses the steps of its tint function
// for each sample, or for 256 samples when it has one ink.
function (h: Header) work(): i64 {
  let count = h.width as i64 * (h.height as i64);
  if h.space.kind != TINT {
    return count;
  }
  return count + h.space.tint[0].steps() * (if h.parts == 1 { 256i64 } else { count });
}

// Whether the image `h` has a size that the module reads.
function (h: Header) is_sized(): bool {
  return h.width >= 1 && h.height >= 1 && h.width as i64 * (h.height as i64) <= SAMPLES;
}

// Whether the module reads the samples of an image with the header `h`.
// A JPEG 2000 image has its own count of bits, and it can have its own
// colour space.
function (h: Header) is_read(): bool {
  if h.jpx {
    return h.is_sized() && !h.stencil;
  }
  let bits = h.bits;
  if bits != 1 && bits != 2 && bits != 4 && bits != 8 && bits != 16 {
    return false;
  }
  return h.parts >= 1 && h.is_sized() && h.stride() * (h.height as i64) <= read.LIMIT as i64;
}

// The value of the part `i` of the row of samples that starts at the byte
// `row` of `b`. Each part has `bits` bits. A part of 16 bits gives its
// high byte.
@inline
function part_at(b: [u8], row: i32, i: i32, bits: i32): i32 {
  if bits == 8 {
    return b[row + i] as i32;
  }
  if bits == 16 {
    return b[row + 2 * i] as i32;
  }
  let bit = i * bits;
  return b[row + (bit >> 3)] as i32 >> 8 - bits - (bit & 7) & (1 << bits) - 1;
}

// The count of the values of a part of `bits` bits.
@inline
function span(bits: i32): i32 {
  return if bits >= 8 { 256 } else { 1 << bits };
}

// The number of each value of the part `k` of a sample of `h`. The
// `Decode` array gives the number of the least value and of the largest
// value. They are `least` and `most` in an image with no such array.
function numbers_from(h: Header, k: i32, least: f64, most: f64): f64[] {
  let (lo, hi) = if h.decode.len() >= 2 * k + 2 { (h.decode[2 * k], h.decode[2 * k + 1]) } else { (least, most) };
  let n = span(h.bits);
  let out: f64[] = [];
  for v in 0..n {
    out = out.append(lo + (hi - lo) * (v as f64) / ((n - 1) as f64));
  }
  return out;
}

@inline
function numbers_in(h: Header, k: i32, most: f64): f64[] {
  return numbers_from(h, k, 0.0, most);
}

// The level of each value of the part `k` of a sample of `h`.
function levels_in(h: Header, k: i32): u8[] {
  let out: u8[] = [];
  for x in numbers_in(h, k, 1.0) {
    out = out.append(level(x) as u8);
  }
  return out;
}

// One byte for each sample of the gray image `h` with the bytes `b`.
function gray_levels(h: Header, b: u8[]): u8[] {
  if h.bits == 8 && h.decode.len() == 0 {
    return if b.len() == h.width * h.height { b } else { b.take(h.width * h.height) };
  }
  let levels = levels_in(h, 0);
  let stride = h.stride() as i32;
  let out = __alloc_u8(h.width * h.height);
  for y in 0..h.height {
    for x in 0..h.width {
      out = out.with(y * h.width + x, levels[part_at(b, y * stride, x, h.bits)]);
    }
  }
  return out;
}

// The colours of the RGB image `h` with the bytes `b`.
function rgb_samples(h: Header, b: u8[]): u8[] {
  let count = 3 * h.width * h.height;
  if h.bits == 8 && h.decode.len() == 0 {
    return if b.len() == count { b } else { b.take(count) };
  }
  let (red, green, blue) = (levels_in(h, 0), levels_in(h, 1), levels_in(h, 2));
  let stride = h.stride() as i32;
  let out = __alloc_u8(count);
  for y in 0..h.height {
    let row = y * stride;
    for x in 0..h.width {
      let at = 3 * (y * h.width + x);
      out = out.with(at, red[part_at(b, row, 3 * x, h.bits)]).with(at + 1, green[part_at(b, row, 3 * x + 1, h.bits)]).with(at + 2, blue[part_at(b, row, 3 * x + 2, h.bits)]);
    }
  }
  return out;
}

// The colours of the CMYK image `h` with the bytes `b`.
function cmyk_samples(h: Header, b: [u8]): u8[] {
  let (cyan, magenta, yellow, key) = (numbers_in(h, 0, 1.0), numbers_in(h, 1, 1.0), numbers_in(h, 2, 1.0), numbers_in(h, 3, 1.0));
  let stride = h.stride() as i32;
  let out = __alloc_u8(3 * h.width * h.height);
  for y in 0..h.height {
    let row = y * stride;
    for x in 0..h.width {
      let at = 3 * (y * h.width + x);
      let k = key[part_at(b, row, 4 * x + 3, h.bits)];
      let (r, g, bl) = (ink(cyan[part_at(b, row, 4 * x, h.bits)], k), ink(magenta[part_at(b, row, 4 * x + 1, h.bits)], k), ink(yellow[part_at(b, row, 4 * x + 2, h.bits)], k));
      out = out.with(at, r as u8).with(at + 1, g as u8).with(at + 2, bl as u8);
    }
  }
  return out;
}

// The colours of the image `h` with one part in each sample and the
// bytes `b`. `table` has the three levels of the colour of each value of
// a sample.
function looked_up(h: Header, b: [u8], table: [u8]): u8[] {
  let stride = h.stride() as i32;
  let out = __alloc_u8(3 * h.width * h.height);
  for y in 0..h.height {
    for x in 0..h.width {
      let at = 3 * (y * h.width + x);
      let v = 3 * part_at(b, y * stride, x, h.bits);
      out = out.with(at, table[v]).with(at + 1, table[v + 1]).with(at + 2, table[v + 2]);
    }
  }
  return out;
}

// The colours of the image `h` with an `Indexed` space and the bytes `b`.
function indexed_samples(h: Header, b: [u8]): u8[] {
  let table: u8[] = [];
  for x in numbers_in(h, 0, (span(h.bits) - 1) as f64) {
    let c = indexed(h.space, if x >= 0.0 && x < 256.0 { x as i32 } else { 0 });
    table = table.append(c.r as u8).append(c.g as u8).append(c.b as u8);
  }
  return looked_up(h, b, table);
}

// The three levels of the colour of each of the numbers `numbers` of the
// one ink of the space `s`.
function ink_colors(s: Space, numbers: [f64]): u8[] {
  let table: u8[] = [];
  for x in numbers {
    let c = color_in(s, [x]);
    table = table.append(c.r as u8).append(c.g as u8).append(c.b as u8);
  }
  return table;
}

// The colours of the image `h` with a space of inks and the bytes `b`. A
// sample with the values of the sample before it has the same colour, and
// the module does not find that colour again.
function inked_samples(h: Header, b: [u8]): u8[] {
  if h.parts == 1 {
    return looked_up(h, b, ink_colors(h.space, numbers_in(h, 0, 1.0)));
  }
  let numbers: f64[][] = [];
  for k in 0..h.parts {
    numbers = numbers.append(numbers_in(h, k, 1.0));
  }
  let stride = h.stride() as i32;
  let out = __alloc_u8(3 * h.width * h.height);
  let last = __alloc_i32(h.parts);
  let n = __alloc_f64(h.parts);
  let c = Color { r: 0, g: 0, b: 0, none: true };
  for y in 0..h.height {
    for x in 0..h.width {
      let same = !c.none;
      for k in 0..h.parts {
        let v = part_at(b, y * stride, h.parts * x + k, h.bits);
        same = same && v == last[k];
        last = last.with(k, v);
        n = n.with(k, numbers[k][v]);
      }
      if !same {
        c = color_in(h.space, n);
      }
      let at = 3 * (y * h.width + x);
      out = out.with(at, c.r as u8).with(at + 1, c.g as u8).with(at + 2, c.b as u8);
    }
  }
  return out;
}

// The count of the steps of the table of `curve_of`.
const CURVE: i32 = 4096;

// The level of sRGB for linear light from 0 to 1 in `CURVE` equal steps.
function curve_of(): u8[] {
  let out = __alloc_u8(CURVE + 1);
  for i in 0..CURVE + 1 {
    out = out.with(i, icc.encoded(i as f64 / (CURVE as f64)) as u8);
  }
  return out;
}

// The level that `icc.encoded` gives for the linear light `x`, with the
// table `curve` of `curve_of`. Each number between two entries with the
// same level has that level, and it needs no power function.
@inline
function quick(curve: [u8], x: f64): u8 {
  if !(x > 0.0) {
    return 0u8;
  }
  if x >= 1.0 {
    return 255u8;
  }
  let i = (x * (CURVE as f64)) as i32;
  return if curve[i] == curve[i + 1] { curve[i] } else { icc.encoded(x) as u8 };
}

// What each value of a sample of an image in a `Lab` space gives. `m`
// and `y` are for a value of L*: its part of each sum, and the part `y`
// of the white point. `a` and `b` are for a value of a* and of b*: what
// it adds to `m` and what it takes from `m`.
struct Axes { m: f64[], y: f64[], a: f64[], b: f64[] }

function axes_of(h: Header): Axes {
  let range = h.space.lab[0].range;
  let out = Axes { m: [], y: [], a: [], b: [] };
  for v in numbers_from(h, 0, 0.0, 100.0) {
    let m = (held(v, 0.0, 100.0) + 16.0) / 116.0;
    out = Axes { ...out, m: out.m.append(m), y: out.y.append(uncubed(m)) };
  }
  for v in numbers_from(h, 1, range[0], range[1]) {
    out = Axes { ...out, a: out.a.append(held(v, range[0], range[1]) / 500.0) };
  }
  for v in numbers_from(h, 2, range[2], range[3]) {
    out = Axes { ...out, b: out.b.append(held(v, range[2], range[3]) / 200.0) };
  }
  return out;
}

// The colours of the image `h` with a `Lab` space and the bytes `b`.
// Each colour is the colour that `lab_color` gives.
function lab_samples(h: Header, b: [u8]): u8[] {
  let axes = axes_of(h);
  let t = h.space.lab[0].light;
  let curve = curve_of();
  let stride = h.stride() as i32;
  let out = __alloc_u8(3 * h.width * h.height);
  for row in 0..h.height {
    for column in 0..h.width {
      let value = part_at(b, row * stride, 3 * column, h.bits);
      let m = axes.m[value];
      let x = uncubed(m + axes.a[part_at(b, row * stride, 3 * column + 1, h.bits)]);
      let y = axes.y[value];
      let z = uncubed(m - axes.b[part_at(b, row * stride, 3 * column + 2, h.bits)]);
      let at = 3 * (row * h.width + column);
      out = out.with(at, quick(curve, light_at(t, 0, x, y, z))).with(at + 1, quick(curve, light_at(t, 3, x, y, z))).with(at + 2, quick(curve, light_at(t, 6, x, y, z)));
    }
  }
  return out;
}

// The sRGB level of each sample of the image `h` with the bytes `b`. The
// space of the image has a profile with one channel.
function profile_grays(h: Header, b: u8[]): u8[] {
  let levels = h.space.profile[0].table().gray;
  let out = gray_levels(h, b);
  for i in 0..out.len() {
    out = out.with(i, levels[out[i]]);
  }
  return out;
}

// The colours of the image `h` with the bytes `b`: three bytes for each
// sample.
function colors_of(h: Header, b: u8[]): u8[] {
  if h.space.kind == RGB {
    return rgb_samples(h, b);
  }
  if h.space.kind == TINT {
    return inked_samples(h, b);
  }
  if h.space.kind == LAB {
    return lab_samples(h, b);
  }
  if h.space.kind == PROFILE {
    return h.space.profile[0].table().rgb(rgb_samples(h, b), h.width * h.height);
  }
  return if h.space.kind == CMYK { cmyk_samples(h, b) } else { indexed_samples(h, b) };
}

// The alpha of each sample of the stencil `h` with the bytes `b`. A
// sample of 0 paints, or a sample of 1 when the `Decode` array is [1 0].
function stencil_alpha(h: Header, b: [u8]): u8[] {
  let paints = if h.decode.len() >= 2 && h.decode[0] > h.decode[1] { 1 } else { 0 };
  let stride = h.stride() as i32;
  let out = __alloc_u8(h.width * h.height);
  for y in 0..h.height {
    for x in 0..h.width {
      if part_at(b, y * stride, x, 1) == paints {
        out = out.with(y * h.width + x, 255u8);
      }
    }
  }
  return out;
}

// Whether each part of the sample `x` of the row at `row` is in its range
// of the colour key of `h`.
function is_keyed(h: Header, b: [u8], row: i32, x: i32): bool {
  let scale = if h.bits == 16 { 256.0 } else { 1.0 };
  for k in 0..h.parts {
    let v = part_at(b, row, h.parts * x + k, h.bits) as f64;
    if v < (h.key[2 * k] / scale).floor() || v > (h.key[2 * k + 1] / scale).floor() {
      return false;
    }
  }
  return true;
}

// The alpha of each sample of the image `h` with a colour key mask. A
// sample in the ranges of the key is not opaque. An image with no such
// mask has no alpha.
function key_alpha(h: Header, b: [u8]): u8[] {
  if h.key.len() < 2 * h.parts {
    return [];
  }
  let stride = h.stride() as i32;
  let out = __alloc_u8(h.width * h.height);
  for y in 0..h.height {
    for x in 0..h.width {
      if !is_keyed(h, b, y * stride, x) {
        out = out.with(y * h.width + x, 255u8);
      }
    }
  }
  return out;
}

// The levels of `count` samples with `parts` levels each, from the bytes
// of a JPEG file with `channels` levels for each pixel. A file with three
// components gives its reds to a sample with one level. A gray file gives
// its level to each level of a sample with three. Each other difference
// gives no levels.
function refitted(bytes: u8[], channels: i32, parts: i32, count: i32): u8[] {
  if channels == parts {
    return bytes;
  }
  if channels == 3 && parts == 1 {
    let reds = __alloc_u8(count);
    for i in 0..count {
      reds = reds.with(i, bytes[3 * i]);
    }
    return reds;
  }
  if channels != 1 || parts != 3 {
    return [];
  }
  let grays = __alloc_u8(3 * count);
  for i in 0..count {
    grays = grays.with(3 * i, bytes[i]).with(3 * i + 1, bytes[i]).with(3 * i + 2, bytes[i]);
  }
  return grays;
}

// The header of the image `h` with the data `data`. A JPEG file gives
// the size of its frame, and its samples have 8 bits. Data that is not a
// JPEG file gives a header with no size. The same applies to a JPEG
// 2000 image, which also has no `Decode` array.
function framed(h: Header, data: read.Data): Header {
  if data.codec == "JPXDecode" {
    let (width, height) = jpeg2000.size_of(data.bytes).unwrap_or((0, 0));
    return Header { ...h, width: width, height: height, bits: 8, decode: [] };
  }
  if data.codec != "DCTDecode" {
    return h;
  }
  let (width, height) = jpeg.size_of(data.bytes).unwrap_or((0, 0));
  return Header { ...h, width: width, height: height, bits: 8 };
}

// The samples of the JPEG file `b` of an image with the header `h`, which
// has the size of the frame of the file.
function jpeg_of(h: Header, b: [u8]): Samples {
  let Ok(pixels) = jpeg.decode_pixels(b, SAMPLES) else {
    return no_samples();
  };
  let jpeg.Pixels { width, height, channels, bytes } = pixels;
  let levels = refitted(bytes, channels, h.parts, width * height);
  if width != h.width || height != h.height || levels.len() == 0 {
    return no_samples();
  }
  return coloured(h, levels);
}

// The samples of the image `h` from the bytes `b` of its rows.
function coloured(h: Header, b: u8[]): Samples {
  let alpha = key_alpha(h, b);
  if h.space.kind == GRAY {
    return Samples { width: h.width, height: h.height, parts: 1, data: gray_levels(h, b), alpha: alpha, smooth: h.smooth };
  }
  if h.space.kind == PROFILE && h.parts == 1 {
    return Samples { width: h.width, height: h.height, parts: 1, data: profile_grays(h, b), alpha: alpha, smooth: h.smooth };
  }
  return Samples { width: h.width, height: h.height, parts: 3, data: colors_of(h, b), alpha: alpha, smooth: h.smooth };
}

// The entries of an `Indexed` space from the first plane of `image`: one
// byte for each sample. A plane with a different size gives no entries.
function entries_of(image: jpeg2000.Image): u8[] {
  let p = image.planes[0];
  if p.width != image.width || p.height != image.height {
    return [];
  }
  let out = __alloc_u8(p.width * p.height);
  for i in 0..out.len() {
    out = out.with(i, image.samples[p.base + i].clamp(0, 255) as u8);
  }
  return out;
}

// The levels `data` of samples with `parts` levels each, without the
// factor of the alpha `alpha`.
function unfactored(own data: u8[], alpha: [u8], parts: i32): u8[] {
  for i in 0..alpha.len() {
    let a = alpha[i] as i32;
    if a > 0 && a < 255 {
      for k in 0..parts {
        data = data.with(parts * i + k, (data[parts * i + k] as i32 * 255 / a).min(255) as u8);
      }
    }
  }
  return data;
}

// The samples `s` of a JPEG 2000 image with the opacity `alpha` of its
// file. `soft` is the `SMaskInData` entry of the image: 1 for an opacity
// that is the alpha, and 2 for colours that also have it as a factor.
function with_opacity(own s: Samples, alpha: u8[], soft: i32): Samples {
  if soft < 1 || soft > 2 || alpha.len() != s.width * s.height {
    return s;
  }
  let Samples { width, height, parts, data, alpha: _, smooth } = s;
  let levels = if soft == 2 { unfactored(data, alpha, parts) } else { data };
  return Samples { width: width, height: height, parts: parts, data: levels, alpha: alpha, smooth: smooth };
}

// The samples of the JPEG 2000 image `b` of an image with the header
// `h`, which has the size of the image of `b`. An image with no colour
// space in `h` has the space of `b`.
function jpx_samples(h: Header, image: jpeg2000.Image): Samples {
  let jpeg2000.Pixels { width, height, channels, bytes, alpha } = image.pixels();
  let space = if h.parts > 0 { h.space } else { plain(channels) };
  let real = Header { ...h, space: space, parts: parts_of(space) };
  let count = h.width * h.height;
  let levels = if space.kind == INDEXED { entries_of(image) } else { refitted(bytes, channels, real.parts, count) };
  if width != h.width || height != h.height || levels.len() != real.parts * count {
    return no_samples();
  }
  return with_opacity(coloured(real, levels), alpha, h.soft);
}

// The samples of the JPEG 2000 image `b` as `jpx_samples` gives them,
// and the work of the decoder. `left` is the budget that remains. An
// image that needs more has no samples, and a cost of more than `left`.
function jpx_of(h: Header, b: [u8], left: i64): (Samples, i64) {
  let (decoded, work) = jpeg2000.decode_in_budget(b, SAMPLES, 0, left);
  let Ok(image) = decoded else {
    return (no_samples(), if work >= left { left + 1i64 } else { work });
  };
  return (jpx_samples(h, image), work);
}

// The samples of the data `data` of an image with the header `h`. Data
// that stops early has samples of 0 after its end.
function samples_of(h: Header, data: read.Data): Samples {
  if data.codec == "DCTDecode" {
    return jpeg_of(h, data.bytes);
  }
  if data.codec != "" {
    return no_samples();
  }
  let need = (h.stride() * (h.height as i64)) as i32;
  let b = if data.bytes.len() < need { data.bytes.concat(__alloc_u8(need - data.bytes.len())) } else { data.bytes };
  if h.stencil {
    return Samples { width: h.width, height: h.height, parts: 0, data: [], alpha: stencil_alpha(h, b), smooth: h.smooth };
  }
  return coloured(h, b);
}

// The samples of the data `data` of an image with the header `h`, and
// the part of the budget that they use. `left` is the budget that
// remains. An image that needs more has no samples, and a cost of more
// than `left`.
function read_samples(h: Header, data: read.Data, left: i64): (Samples, i64) {
  let real = framed(h, data);
  if !real.is_read() {
    return (no_samples(), h.work());
  }
  let work = real.work();
  if work > left {
    return (no_samples(), left + 1i64);
  }
  if data.codec == "JPXDecode" {
    let (samples, more) = jpx_of(real, data.bytes, left - work);
    return (samples, work + more);
  }
  return (samples_of(real, data), work);
}

// The samples of the image stream `number` with the dictionary `dict`,
// and the cost of the read. An image with more samples than `budget` is
// not read, and its cost is more than `budget`.
function image_of(d: read.Document, number: i32, dict: pdf.Object, budget: i64): (Samples, i64) {
  let (h, first) = header_of(d, dict, pdf.Null);
  if !h.is_read() {
    return (no_samples(), first);
  }
  let work = h.work();
  if first + work > budget {
    return (no_samples(), budget + 1i64);
  }
  let (stream, second) = d.stream_with_cost(number, d.limit);
  let Ok(data) = stream else {
    return (no_samples(), first + second);
  };
  let (samples, used) = read_samples(h, data, budget - first - second);
  return (samples, first + second + used);
}

// The samples of the inline image with the keys `keys` and the bytes
// `bytes`, and the cost of the read. `spaces` has the colour spaces of the
// resources. An image with more samples than `budget` is not read, and
// its cost is more than `budget`.
function inline_of(d: read.Document, keys: pdf.Object, bytes: [u8], spaces: pdf.Object, budget: i64): (Samples, i64) {
  let dict = read.image_dict(keys);
  let (h, first) = header_of(d, dict, spaces);
  if !h.is_read() {
    return (no_samples(), first);
  }
  let work = h.work();
  if first + work > budget {
    return (no_samples(), budget + 1i64);
  }
  let (stream, second) = d.image_data(dict, bytes, d.limit);
  let Ok(data) = stream else {
    return (no_samples(), first + second);
  };
  let (samples, used) = read_samples(h, data, budget - first - second);
  return (samples, first + second + used);
}

// The plane `plane` of `w` by `h` samples of `n` bytes, as a plane of
// `width` by `height` samples. Each new sample is the nearest old sample.
function resized(plane: u8[], n: i32, w: i32, h: i32, width: i32, height: i32): u8[] {
  if w == width && h == height {
    return plane;
  }
  let out = __alloc_u8(n * width * height);
  for y in 0..height {
    let from = (2 * y + 1) * h / (2 * height);
    for x in 0..width {
      let at = n * (from * w + (2 * x + 1) * w / (2 * width));
      for k in 0..n {
        out = out.with(n * (y * width + x) + k, plane[at + k]);
      }
    }
  }
  return out;
}

// One byte for each sample of the mask `m`: the alpha of a stencil, or
// the level of a gray image.
function alpha_of(m: Samples): u8[] {
  if m.parts < 3 {
    return if m.parts == 0 { m.alpha } else { m.data };
  }
  let out = __alloc_u8(m.width * m.height);
  for i in 0..out.len() {
    out = out.with(i, m.data[3 * i]);
  }
  return out;
}

// The image `s` with the alpha of the mask `m`. The result has the
// larger count of columns and the larger count of rows of the two.
function (s: Samples) with_mask(m: Samples): Samples {
  let (width, height) = (s.width.max(m.width), s.height.max(m.height));
  return Samples {
    width: width,
    height: height,
    parts: s.parts,
    data: resized(s.data, s.parts, s.width, s.height, width, height),
    alpha: resized(alpha_of(m), 1, m.width, m.height, width, height),
    smooth: s.smooth,
  };
}

// The object number of the mask of the image dictionary `dict`, or -1:
// its soft mask, or else its stencil mask.
function mask_number(dict: pdf.Object): i32 {
  if let pdf.Ref(soft) = read.get(dict, "SMask") {
    return soft;
  }
  if let pdf.Ref(stencil) = read.get(dict, "Mask") {
    return stencil;
  }
  return -1;
}

// The image `s` with the alpha of the mask `m`, and the cost of the
// work. The two are not put together when the result has more samples
// than `SAMPLES` or than `budget`: the cost is then more than `budget`.
function joined(own s: Samples, m: Samples, budget: i64): (Samples, i64) {
  if m.width == 0 {
    return (s, 0i64);
  }
  let work = s.width.max(m.width) as i64 * (s.height.max(m.height) as i64);
  if work > SAMPLES || work > budget {
    return (no_samples(), budget + 1i64);
  }
  return (s.with_mask(m), work);
}

// The samples of the image stream `number` with its mask, and the cost
// of the read.
function masked_image(d: read.Document, number: i32, dict: pdf.Object, budget: i64): (Samples, i64) {
  let (s, cost) = image_of(d, number, dict, budget);
  let mask = mask_number(dict);
  if s.width == 0 || s.parts == 0 || mask < 0 {
    return (s, cost);
  }
  let (below, second) = d.object_with_cost(mask);
  let (m, third) = image_of(d, mask, below, budget - cost - second);
  let spent = cost + second + third;
  let (both, fourth) = joined(s, m, budget - spent);
  return (both, spent + fourth);
}

// The most bytes of the samples of the images that the module keeps,
// when the caller gives no other limit.
const IMAGE_BYTES: i64 = 67108864i64;

// The most images that the module keeps.
const IMAGES: i32 = 64;

// An image that the module read: the object number of its stream, its
// samples with the alpha of its mask, and the cost of its read.
struct Seen { number: i32, samples: Samples, cost: i64 }

// The images of a document that the module keeps, from the oldest.
// `most` is the most bytes of their samples.
struct Images { seen: Seen[], most: i64 }

// The count of the bytes of `s`.
function (s: Samples) bytes(): i64 {
  return s.data.len() as i64 + s.alpha.len() as i64;
}

// The count of the bytes of the samples of `all`.
function (all: Images) bytes(): i64 {
  let n = 0i64;
  for image in all.seen {
    n += image.samples.bytes();
  }
  return n;
}

// The index in `all` of the image stream `number`, or -1.
function (all: Images) find(number: i32): i32 {
  for k in 0..all.seen.len() {
    if all.seen[k].number == number {
      return k;
    }
  }
  return -1;
}

// `all` with `IMAGES` images and the bytes of its limit at most. The
// oldest images go first.
function (all: Images) trimmed(): Images {
  let first = (all.seen.len() - IMAGES).max(0);
  let total = all.bytes();
  for k in 0..first {
    total -= all.seen[k].samples.bytes();
  }
  while first < all.seen.len() && total > all.most {
    total -= all.seen[first].samples.bytes();
    first += 1;
  }
  let seen: Seen[] = [];
  for k in first..all.seen.len() {
    seen = seen.append(all.seen[k]);
  }
  return Images { seen: seen, most: all.most };
}

// `all` with the samples `s` of the image stream `number`, whose read
// had the cost `cost`. An image with more bytes than the limit is not
// kept.
function (all: Images) with_image(number: i32, s: Samples, cost: i64): Images {
  if s.bytes() > all.most {
    return all;
  }
  return Images { seen: all.seen.append(Seen { number: number, samples: s, cost: cost }), most: all.most }.trimmed();
}

// The count of the bytes of the samples of the images that `k` keeps.
pub function (k: Known) image_bytes(): i64 {
  return k.images.bytes();
}

// `k` with `most` bytes at most for the samples of the images that it
// keeps. `k` then keeps no image for a `most` of 0.
pub function (own k: Known) with_image_limit(most: i64): Known {
  let seen = k.images.seen;
  return Known { ...k, images: Images { seen: seen, most: most.max(0i64) }.trimmed() };
}

// The samples of the image stream `number` with its mask, and the cost
// of the read, as `masked_image` gives them. An image of `all` has the
// samples and the cost of its first read, and no second read. The last
// result tells that the image is new and that `all` can keep it.
function seen_image(all: Images, d: read.Document, number: i32, dict: pdf.Object, budget: i64): (Samples, i64, bool) {
  let at = all.find(number);
  if at < 0 {
    let (s, cost) = masked_image(d, number, dict, budget);
    return (s, cost, s.width != 0 && cost <= budget);
  }
  let found = all.seen[at];
  if found.cost > budget {
    return (no_samples(), budget + 1i64, false);
  }
  return (found.samples, found.cost, false);
}

// `sums` with the sums of the columns of `rows` rows of `plane`. A row has
// `count` bytes, and the first row starts at the byte `row`. `sums` gets a
// sum of 16 bits for each column, with the low byte of the sum first.
function columns_summed(own sums: u8[], plane: [u8], row: i32, count: i32, rows: i32): u8[] {
  for i in 0..count / 16 {
    let low = __u16x8_splat(0);
    let high = __u16x8_splat(0);
    for j in 0..rows {
      let v = __u8x16_load_view(plane, row + j * count + 16 * i);
      low += __u8x16_widen_lo(v);
      high += __u8x16_widen_hi(v);
    }
    sums = __u16x8_with(__u16x8_with(sums, 32 * i, low), 32 * i + 16, high);
  }
  for i in count / 16 * 16..count {
    let sum = 0;
    for j in 0..rows {
      sum += plane[row + j * count + i] as i32;
    }
    sums = sums.with(2 * i, (sum % 256) as u8).with(2 * i + 1, (sum / 256) as u8);
  }
  return sums;
}

// The sum of 16 bits at the place `i` of `sums`.
@inline
function sum_at(sums: [u8], i: i32): i32 {
  return sums[2 * i] as i32 + sums[2 * i + 1] as i32 * 256;
}

// The count of the bits of a shift that divides by `count`, or -1 when
// `count` is not a power of two.
function shift_of(count: i32): i32 {
  let bits = 0;
  while count > 1 && count % 2 == 0 {
    count /= 2;
    bits += 1;
  }
  return if count == 1 { bits } else { -1 };
}

// The mean of `count` bytes with the sum `sum`, to the nearest number.
// `shift` is as `shift_of` gives it for `count`.
@inline
function mean_of(sum: i32, count: i32, shift: i32): u8 {
  let rounded = sum + count / 2;
  return (if shift >= 0 { rounded >> shift } else { rounded / count }) as u8;
}

// `out` with the means of the blocks from `first` to before `end` of one
// row, from the byte `to`. `sums` has the sums of `rows` rows of samples
// of `n` bytes. A block has `cols` samples, and the first sample of the
// block `x` is the sample `x * kx`.
function block_means(own out: u8[], to: i32, sums: [u8], n: i32, kx: i32, cols: i32, rows: i32, first: i32, end: i32): u8[] {
  let (count, shift) = (rows * cols, shift_of(rows * cols));
  for x in first..end {
    for k in 0..n {
      let sum = 0;
      for step in 0..cols {
        sum += sum_at(sums, n * (x * kx + step) + k);
      }
      out = out.with(to + n * x + k, mean_of(sum, count, shift));
    }
  }
  return out;
}

// `sums` with the sum of each two sums of its first `count` sums, at the
// place of the first of the two. `count` is a multiple of 16, and each new
// sum has 16 bits at most.
function pairs_summed(own sums: u8[], count: i32): u8[] {
  let low = __u32x4_splat(65535u32);
  for i in 0..count / 16 {
    let a = __u32x4_load_view(sums, 32 * i);
    let b = __u32x4_load_view(sums, 32 * i + 16);
    let front = __u32x4_and(a, low) + __u32x4_shr(a, 16);
    let back = __u32x4_and(b, low) + __u32x4_shr(b, 16);
    sums = __u16x8_with(sums, 16 * i, __u32x4_narrow(front, back));
  }
  return sums;
}

// `out` with the means of the first `count` sums of `sums`, from the byte
// `to`. A mean is a sum plus `half`, shifted right by `shift` bits.
// `count` is a multiple of 16.
function means_stored(own out: u8[], to: i32, sums: [u8], count: i32, half: i32, shift: i32): u8[] {
  let add = __u16x8_splat(half as u16);
  for i in 0..count / 16 {
    let a = __u16x8_shr(__u16x8_load_view(sums, 32 * i) + add, shift);
    let b = __u16x8_shr(__u16x8_load_view(sums, 32 * i + 16) + add, shift);
    out = __u8x16_with(out, to + 16 * i, __u16x8_narrow(a, b));
  }
  return out;
}

// The count of the first samples of a row whose means `wide_means` can
// make. `w` is the count of the samples of one byte of the row, and a
// block has `kx` samples of `rows` rows. The sum of a block must have 16
// bits at most, and its count of samples must be a power of two.
function wide_samples(n: i32, w: i32, kx: i32, rows: i32): i32 {
  if n != 1 || kx < 2 || rows * kx > 256 || shift_of(kx) < 0 || shift_of(rows) < 0 {
    return 0;
  }
  return w / (16 * kx) * 16 * kx;
}

// `out` with the means of the blocks of the first `count` sums of `sums`,
// from the byte `to`, and `sums` with other numbers at those sums. `count`
// is as `wide_samples` gives it.
function wide_means(own out: u8[], to: i32, own sums: u8[], count: i32, kx: i32, rows: i32): (u8[], u8[]) {
  let left = count;
  while left > count / kx {
    sums = pairs_summed(sums, left);
    left /= 2;
  }
  return (means_stored(out, to, sums, left, rows * kx / 2, shift_of(rows * kx)), sums);
}

// `out` with one row of means from the byte `to`. `sums` has the sums of
// `rows` rows of `w` samples of `n` bytes, and each `kx` samples make one
// mean for each of the `n` bytes. The last block can have fewer samples.
// The result has `sums` too, with other numbers.
function row_means(own out: u8[], to: i32, own sums: u8[], n: i32, w: i32, kx: i32, rows: i32): (u8[], u8[]) {
  let (full, wide) = (w / kx, wide_samples(n, w, kx, rows));
  out = block_means(out, to, sums, n, kx, kx, rows, wide / kx, full);
  if w % kx != 0 {
    out = block_means(out, to, sums, n, kx, w % kx, rows, full, full + 1);
  }
  return if wide == 0 { (out, sums) } else { wide_means(out, to, sums, wide, kx, rows) };
}

// The plane `plane` of `w` by `h` samples of `n` bytes, with one sample
// for each block of `kx` columns and `ky` rows: the mean of the block.
// `ky` is 64 at most, so the sum of a column of a block has 16 bits.
function reduced_plane(plane: [u8], n: i32, w: i32, h: i32, kx: i32, ky: i32): u8[] {
  let (width, height) = ((w + kx - 1) / kx, (h + ky - 1) / ky);
  let out = __alloc_u8(n * width * height);
  let sums = __alloc_u8(2 * n * w);
  for y in 0..height {
    let rows = ky.min(h - y * ky);
    sums = columns_summed(sums, plane, n * y * ky * w, n * w, rows);
    let (next, used) = row_means(out, n * y * width, sums, n, w, kx, rows);
    out = next;
    sums = used;
  }
  return out;
}

// The sums for the sample `x` of one row of blocks: the alpha, and each
// byte of colour times its alpha. `rows` is the count of the rows of the
// block, and its first row starts at the sample `at` of `s`.
function block_sums(s: Samples, at: i32, x: i32, kx: i32, rows: i32): i32[] {
  let sums = __alloc_i32(s.parts + 1);
  for j in 0..rows {
    for step in 0..kx.min(s.width - x * kx) {
      let i = at + j * s.width + x * kx + step;
      let a = s.alpha[i] as i32;
      sums = sums.with(s.parts, sums[s.parts] + a);
      for k in 0..s.parts {
        sums = sums.with(k, sums[k] + s.data[s.parts * i + k] as i32 * a);
      }
    }
  }
  return sums;
}

// The colours of `s`, which has an alpha, with one sample for each block
// of `kx` columns and `ky` rows. A sample with more alpha has more of the
// mean of the block.
function reduced_colors(s: Samples, kx: i32, ky: i32): u8[] {
  let (width, height) = ((s.width + kx - 1) / kx, (s.height + ky - 1) / ky);
  let out = __alloc_u8(s.parts * width * height);
  for y in 0..height {
    let rows = ky.min(s.height - y * ky);
    for x in 0..width {
      let sums = block_sums(s, y * ky * s.width, x, kx, rows);
      let all = sums[s.parts];
      for k in 0..s.parts {
        out = out.with(s.parts * (y * width + x) + k, (if all == 0 { 0 } else { (sums[k] + all / 2) / all }) as u8);
      }
    }
  }
  return out;
}

// `s` with one sample for each block of `kx` columns and `ky` rows.
function (s: Samples) reduced(kx: i32, ky: i32): Samples {
  let (width, height) = ((s.width + kx - 1) / kx, (s.height + ky - 1) / ky);
  if s.alpha.len() == 0 {
    return Samples { width: width, height: height, parts: s.parts, data: reduced_plane(s.data, s.parts, s.width, s.height, kx, ky), alpha: [], smooth: s.smooth };
  }
  let alpha = reduced_plane(s.alpha, 1, s.width, s.height, kx, ky);
  return Samples { width: width, height: height, parts: s.parts, data: if s.parts == 0 { s.data } else { reduced_colors(s, kx, ky) }, alpha: alpha, smooth: s.smooth };
}

// The count of the samples of one block: the largest power of two that
// is not more than `ratio`, and 64 at most. `count` is the count of the
// samples of the image in that direction.
function block_of(ratio: f64, count: i32): i32 {
  let k = 1;
  while k < 64 && (2 * k) as f64 <= ratio && k < count {
    k = 2 * k;
  }
  return k;
}

// `s` with fewer samples: less than two columns and less than two rows
// for each pixel. `across` and `down` are the counts of the columns and
// of the rows of `s` for each pixel.
function shrunk(own s: Samples, across: f64, down: f64): Samples {
  while across >= 2.0 && s.width > 1 || down >= 2.0 && s.height > 1 {
    let (kx, ky) = (block_of(across, s.width), block_of(down, s.height));
    s = s.reduced(kx, ky);
    across /= kx as f64;
    down /= ky as f64;
  }
  return s;
}

// The number of the column of `count` columns at the place `u`. A place
// outside the image has the nearest column.
@inline
function column_at(u: f64, count: i32): i32 {
  return if u > 0.0 { (u.min(16777216.0) as i32).min(count - 1) } else { 0 };
}

// How the module finds the sample of a pixel. `to` moves a point of the
// picture to a column and a row of `s`. `flat` is the colour of a
// stencil. `taps` is 1 for the sample at the middle of a pixel, and 2 for
// the mean of four places in the pixel. It is 4 for a colour between the
// four samples about the middle of the pixel.
struct Lookup { s: Samples, to: vector.Matrix, flat: Color, taps: i32 }

// The two samples about the place `u` of `count` samples, and the part of
// the second of them from 0 to 256. The middle of the sample `i` is at
// `i` + 0.5. A place that is not between two middles has the nearest
// sample two times.
@inline
function near(u: f64, count: i32): (i32, i32, i32) {
  let t = if u > 0.0 { u.min(count as f64) - 0.5 } else { 0.0 - 0.5 };
  let low = t.floor();
  let first = low as i32;
  return (first.max(0), (first + 1).min(count - 1), ((t - low) * 256.0) as i32);
}

// The level between four levels. `a` and `b` are in one row, and `c` and
// `d` are below them. `wx` is the part of `b` and of `d` from 0 to 256,
// and `wy` is the part of `c` and of `d`.
@inline
function level_between(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): i32 {
  return (a * (256 - wx) + b * wx) * (256 - wy) + (c * (256 - wx) + d * wx) * wy + 32768 >> 16;
}

// The number of the sample of the image of `l` at the point (px, py) of
// the picture.
@inline
function (l: Lookup) at(px: f64, py: f64): i32 {
  let column = column_at(l.to.a * px + l.to.c * py + l.to.e, l.s.width);
  return column_at(l.to.b * px + l.to.d * py + l.to.f, l.s.height) * l.s.width + column;
}

// The colour of the sample `i` of the image of `l`.
@inline
function (l: Lookup) color(i: i32): Color {
  if l.s.parts == 1 {
    let v = l.s.data[i] as i32;
    return Color { r: v, g: v, b: v, none: false };
  }
  if l.s.parts == 0 {
    return l.flat;
  }
  return Color { r: l.s.data[3 * i] as i32, g: l.s.data[3 * i + 1] as i32, b: l.s.data[3 * i + 2] as i32, none: false };
}

// The alpha of the sample `i` of the image of `l`.
@inline
function (l: Lookup) alpha(i: i32): i32 {
  return if l.s.alpha.len() == 0 { 255 } else { l.s.alpha[i] as i32 };
}

// The colour and the alpha of the mean of the samples `a`, `b`, `c` and
// `d` of the image of `l`, which has an alpha. A sample with more alpha
// has more of the mean.
function (l: Lookup) weighted(a: i32, b: i32, c: i32, d: i32): (Color, i32) {
  let (red, green, blue, all) = (0, 0, 0, 0);
  for i in [a, b, c, d] {
    let (color, part) = (l.color(i), l.alpha(i));
    red += color.r * part;
    green += color.g * part;
    blue += color.b * part;
    all += part;
  }
  if all == 0 {
    return (black(), 0);
  }
  return (Color { r: (red + all / 2) / all, g: (green + all / 2) / all, b: (blue + all / 2) / all, none: false }, (all + 2) / 4);
}

// The colour and the alpha of the mean of the samples `a`, `b`, `c` and
// `d` of the image of `l`.
@inline
function (l: Lookup) mean(a: i32, b: i32, c: i32, d: i32): (Color, i32) {
  if l.s.alpha.len() != 0 {
    return l.weighted(a, b, c, d);
  }
  let data = l.s.data;
  if l.s.parts == 1 {
    let v = (data[a] as i32 + data[b] as i32 + data[c] as i32 + data[d] as i32 + 2) / 4;
    return (Color { r: v, g: v, b: v, none: false }, 255);
  }
  let red = (data[3 * a] as i32 + data[3 * b] as i32 + data[3 * c] as i32 + data[3 * d] as i32 + 2) / 4;
  let green = (data[3 * a + 1] as i32 + data[3 * b + 1] as i32 + data[3 * c + 1] as i32 + data[3 * d + 1] as i32 + 2) / 4;
  let blue = (data[3 * a + 2] as i32 + data[3 * b + 2] as i32 + data[3 * c + 2] as i32 + data[3 * d + 2] as i32 + 2) / 4;
  return (Color { r: red, g: green, b: blue, none: false }, 255);
}

// The colour between the samples `a`, `b`, `c` and `d` of the image of
// `l`, which has no alpha. `wx` and `wy` are as in `level_between`.
@inline
function (l: Lookup) blend(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): Color {
  let (p, q, r, s) = (l.color(a), l.color(b), l.color(c), l.color(d));
  return Color { r: level_between(p.r, q.r, r.r, s.r, wx, wy), g: level_between(p.g, q.g, r.g, s.g, wx, wy), b: level_between(p.b, q.b, r.b, s.b, wx, wy), none: false };
}

// The mean of the levels `a`, `b`, `c` and `d`, where each level has a
// part. `all` is the sum of the parts, and it is not 0.
@inline
function parted(a: i32, b: i32, c: i32, d: i32, parts: [i32], all: i32): i32 {
  let sum = a as i64 * (parts[0] as i64) + b as i64 * (parts[1] as i64) + c as i64 * (parts[2] as i64) + d as i64 * (parts[3] as i64);
  return ((sum + (all / 2) as i64) / (all as i64)) as i32;
}

// `blend` for an image with an alpha, and the alpha between the samples.
// A sample with more alpha has more of the colour.
function (l: Lookup) blend_alpha(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): (Color, i32) {
  let parts = [(256 - wx) * (256 - wy) * l.alpha(a), wx * (256 - wy) * l.alpha(b), (256 - wx) * wy * l.alpha(c), wx * wy * l.alpha(d)];
  let all = parts[0] + parts[1] + parts[2] + parts[3];
  if all == 0 {
    return (black(), 0);
  }
  let (p, q, r, s) = (l.color(a), l.color(b), l.color(c), l.color(d));
  return (Color { r: parted(p.r, q.r, r.r, s.r, parts, all), g: parted(p.g, q.g, r.g, s.g, parts, all), b: parted(p.b, q.b, r.b, s.b, parts, all), none: false }, all + 32768 >> 16);
}

// The colour and the alpha between the samples `a`, `b`, `c` and `d` of
// the image of `l`.
@inline
function (l: Lookup) four(a: i32, b: i32, c: i32, d: i32, wx: i32, wy: i32): (Color, i32) {
  if l.s.alpha.len() == 0 {
    return (l.blend(a, b, c, d, wx, wy), 255);
  }
  return l.blend_alpha(a, b, c, d, wx, wy);
}

// The colour and the alpha between the samples about the point (px, py)
// of the picture.
function (l: Lookup) about(px: f64, py: f64): (Color, i32) {
  let (left, right, wx) = near(l.to.a * px + l.to.c * py + l.to.e, l.s.width);
  let (above, below, wy) = near(l.to.b * px + l.to.d * py + l.to.f, l.s.height);
  let w = l.s.width;
  return l.four(above * w + left, above * w + right, below * w + left, below * w + right, wx, wy);
}

// The colour and the alpha of the image of `l` at the pixel (x, y).
function (l: Lookup) pixel(x: i32, y: i32): (Color, i32) {
  if l.taps == 4 {
    return l.about(x as f64 + 0.5, y as f64 + 0.5);
  }
  if l.taps == 1 {
    let i = l.at(x as f64 + 0.5, y as f64 + 0.5);
    return (l.color(i), l.alpha(i));
  }
  let (left, top) = (x as f64 + 0.25, y as f64 + 0.25);
  return l.mean(l.at(left, top), l.at(left + 0.5, top), l.at(left, top + 0.5), l.at(left + 0.5, top + 0.5));
}

// `out` with the colour `c` over the pixel (x, y), with the alpha `a` of
// a sample. `cover` is the coverage of the mask at the pixel.
@inline
function sampled(own out: u8[], w: i32, x: i32, y: i32, c: Color, a: i32, cover: i32, clip: Clip, alpha: i32): u8[] {
  if cover == 255 && alpha == 255 && clip.all {
    return over(out, 4 * (y * w + x), c, a);
  }
  let part = (cover * clip_at(clip, x, y) * alpha + 32512) / 65025;
  return over(out, 4 * (y * w + x), c, (part * a + 127) / 255);
}

// `out` with the image of `l` over the pixels of the mask `m`, which is
// in the rectangle of `clip`. The picture has `w` pixels in a row.
function pictured(own out: u8[], w: i32, m: vector.Mask, clip: Clip, l: Lookup, alpha: i32): u8[] {
  for row in 0..m.height {
    let y = m.top + row;
    for col in 0..m.width {
      let cover = m.coverage[row * m.width + col] as i32;
      if cover != 0 {
        let (c, a) = l.pixel(m.left + col, y);
        out = sampled(out, w, m.left + col, y, c, a, cover, clip, alpha);
      }
    }
  }
  return out;
}

// `columns_of` for a colour between samples: the two columns about the
// middle of each column of pixels, and the part of the second of them.
function columns_about(l: Lookup, m: vector.Mask): (i32[], i32[]) {
  let (out, parts) = (__alloc_i32(2 * m.width), __alloc_i32(m.width));
  for col in 0..m.width {
    let (left, right, wx) = near(l.to.a * ((m.left + col) as f64 + 0.5) + l.to.e, l.s.width);
    out = out.with(2 * col, left).with(2 * col + 1, right);
    parts = parts.with(col, wx);
  }
  return (out, parts);
}

// The columns of the image of `l` for the columns of the mask `m`: two
// for each column of pixels, at 1/4 and at 3/4 of the pixel. An image
// with one place for each pixel has the column at the middle two times.
// The second result is empty when `l` has no colour between samples.
function columns_of(l: Lookup, m: vector.Mask): (i32[], i32[]) {
  if l.taps == 4 {
    return columns_about(l, m);
  }
  let out = __alloc_i32(2 * m.width);
  let half = if l.taps == 1 { 0.0 } else { 0.25 };
  for col in 0..m.width {
    let middle = (m.left + col) as f64 + 0.5;
    out = out.with(2 * col, column_at(l.to.a * (middle - half) + l.to.e, l.s.width)).with(2 * col + 1, column_at(l.to.a * (middle + half) + l.to.e, l.s.width));
  }
  return (out, []);
}

// The rows of the samples for one row of pixels of `pictured_upright`:
// the first sample of the row at 1/4 of the pixel, and of the row at 3/4.
// `columns` and `parts` are as `columns_of` gives them. For a colour
// between samples, the rows are the two about the middle of the pixel,
// and `part` is the part of the second of them.
struct Rows { columns: i32[], parts: i32[], above: i32, below: i32, part: i32 }

// The first sample of each of the two rows of the image of `l` for a row
// of pixels with its middle at `middle`, and the `part` of `Rows`.
function (l: Lookup) rows_at(middle: f64): (i32, i32, i32) {
  if l.taps == 4 {
    let (above, below, wy) = near(l.to.d * middle + l.to.f, l.s.height);
    return (above * l.s.width, below * l.s.width, wy);
  }
  let half = if l.taps == 1 { 0.0 } else { 0.25 };
  return (column_at(l.to.d * (middle - half) + l.to.f, l.s.height) * l.s.width, column_at(l.to.d * (middle + half) + l.to.f, l.s.height) * l.s.width, 0);
}

// The colour and the alpha of the image of `l` at the column `col` of a
// row of pixels.
@inline
function (l: Lookup) sample(at: Rows, col: i32): (Color, i32) {
  let (left, right) = (at.columns[2 * col], at.columns[2 * col + 1]);
  if l.taps == 1 {
    return (l.color(at.above + left), l.alpha(at.above + left));
  }
  if l.taps == 4 {
    return l.four(at.above + left, at.above + right, at.below + left, at.below + right, at.parts[col], at.part);
  }
  return l.mean(at.above + left, at.above + right, at.below + left, at.below + right);
}

// A row of an image as the pixels of a row see it: for each byte of
// colour of each of the pixels, 256 times the level between its two
// columns, as two bytes with the low byte first. `row` is the first sample
// of the row of the image, or -1 for no row. `wide` has room for 8
// numbers more.
struct Wide { row: i32, wide: u8[] }

// `w` for the row of the image with the first sample `row`. `data` has
// the samples of a gray image, and the row has `width` pixels.
function widened(own w: Wide, data: [u8], at: Rows, row: i32, width: i32): Wide {
  if w.row == row {
    return w;
  }
  let Wide { row: _, wide } = w;
  for col in 0..width {
    let wx = at.parts[col];
    let v = data[row + at.columns[2 * col]] as i32 * (256 - wx) + data[row + at.columns[2 * col + 1]] as i32 * wx;
    wide = wide.with(2 * col, (v & 255) as u8).with(2 * col + 1, (v >> 8) as u8);
  }
  return Wide { row: row, wide: wide };
}

// `widened` for an image with three bytes for each sample. A step reads
// 16 bytes at a sample and writes 8 numbers, of which the first three are
// those of the pixel. `data` thus has 16 bytes or more after each sample
// of the row.
function widened_colours(own w: Wide, data: [u8], at: Rows, row: i32, width: i32): Wide {
  if w.row == row {
    return w;
  }
  let Wide { row: _, wide } = w;
  for col in 0..width {
    let wx = at.parts[col];
    let a = __u8x16_widen_lo(__u8x16_load_view(data, 3 * (row + at.columns[2 * col])));
    let b = __u8x16_widen_lo(__u8x16_load_view(data, 3 * (row + at.columns[2 * col + 1])));
    wide = __u16x8_with(wide, 6 * col, a * __u16x8_splat((256 - wx) as u16) + b * __u16x8_splat(wx as u16));
  }
  return Wide { row: row, wide: wide };
}

// `levels` with the level between the rows `above` and `below` for each
// of `width` numbers. `part` is the part of `below` from 0 to 256. Each
// level is the number that `level_between` gives. A step is 8 numbers,
// and `levels` has room for 16 bytes more than the numbers.
function rows_between(own levels: u8[], above: [u8], below: [u8], part: i32, width: i32): u8[] {
  let up = __u32x4_splat((256 - part) as u32);
  let down = __u32x4_splat(part as u32);
  let half = __u32x4_splat(32768u32);
  for step in 0..(width + 7) / 8 {
    let a = __u16x8_load_view(above, 16 * step);
    let b = __u16x8_load_view(below, 16 * step);
    let low = __u32x4_shr(__u16x8_widen_lo(a) * up + __u16x8_widen_lo(b) * down + half, 16);
    let high = __u32x4_shr(__u16x8_widen_hi(a) * up + __u16x8_widen_hi(b) * down + half, 16);
    let v = __u32x4_narrow(low, high);
    levels = __u8x16_with(levels, 8 * step, __u16x8_narrow(v, v));
  }
  return levels;
}

// The arrays that `plain_row` uses again for each row. `levels` has room
// for the bytes of colour of a row and 16 bytes more. `first` and
// `second` are for an image with a colour between samples.
struct Spare { levels: u8[], first: Wide, second: Wide }

// `s` with the levels of a row of `width` pixels of an image with a
// colour between samples. `data` has the samples of `parts` bytes: 1 or
// 3. The row of the image that was below is frequently the row above for
// the next row of pixels, and `s` then keeps its numbers.
function spare_between(own s: Spare, data: [u8], parts: i32, at: Rows, width: i32): Spare {
  let Spare { levels, first, second } = s;
  let turned = second.row == at.above;
  let (one, two) = if turned { (second, first) } else { (first, second) };
  let above = if parts == 1 { widened(one, data, at, at.above, width) } else { widened_colours(one, data, at, at.above, width) };
  let below = if parts == 1 { widened(two, data, at, at.below, width) } else { widened_colours(two, data, at, at.below, width) };
  let next = rows_between(levels, above.wide, below.wide, at.part, parts * width);
  return Spare { levels: next, first: above, second: below };
}

// `levels` with the gray level of each of the `width` pixels of a row.
// `data` has the samples of a gray image, and `taps` is as in `Lookup`.
function gray_row(own levels: u8[], data: [u8], at: Rows, width: i32, taps: i32): u8[] {
  if taps == 1 {
    for col in 0..width {
      levels = levels.with(col, data[at.above + at.columns[2 * col]]);
    }
    return levels;
  }
  for col in 0..width {
    let (left, right) = (at.columns[2 * col], at.columns[2 * col + 1]);
    let sum = data[at.above + left] as i32 + data[at.above + right] as i32 + data[at.below + left] as i32 + data[at.below + right] as i32;
    levels = levels.with(col, ((sum + 2) / 4) as u8);
  }
  return levels;
}

// `levels` with the three bytes of colour of each of the `width` pixels
// of a row. `data` has the samples of an image with three bytes for each
// sample, and `taps` is 1 or 2 as in `Lookup`. A step reads 16 bytes at a
// sample and writes 16 bytes, of which the first three are those of the
// pixel. `data` thus has 16 bytes or more after each sample of the rows.
function colour_row(own levels: u8[], data: [u8], at: Rows, width: i32, taps: i32): u8[] {
  if taps == 1 {
    for col in 0..width {
      levels = __u8x16_with(levels, 3 * col, __u8x16_load_view(data, 3 * (at.above + at.columns[2 * col])));
    }
    return levels;
  }
  let round = __u16x8_splat(2u16);
  for col in 0..width {
    let (left, right) = (3 * at.columns[2 * col], 3 * at.columns[2 * col + 1]);
    let top = __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.above + left)) + __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.above + right));
    let bottom = __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.below + left)) + __u8x16_widen_lo(__u8x16_load_view(data, 3 * at.below + right));
    let v = __u16x8_shr(top + bottom + round, 2);
    levels = __u8x16_with(levels, 3 * col, __u16x8_narrow(v, v));
  }
  return levels;
}

// `levels` with the three bytes of colour of each of the `width` pixels
// of a row of the image of `l`, one pixel after the other.
function colour_few(own levels: u8[], l: Lookup, at: Rows, width: i32): u8[] {
  for col in 0..width {
    let (c, _) = l.sample(at, col);
    levels = levels.with(3 * col, c.r as u8).with(3 * col + 1, c.g as u8).with(3 * col + 2, c.b as u8);
  }
  return levels;
}

// True when the image of `l` has 16 bytes or more after each sample of
// the two rows of `at`. The image has three bytes for each sample.
@inline
function (l: Lookup) roomy(at: Rows): bool {
  return 3 * (at.above.max(at.below) + l.s.width) + 16 <= l.s.data.len();
}

// `s` with the bytes of colour of a row of `width` pixels of an image
// with three bytes for each sample, in its `levels`.
function spare_colours(own s: Spare, l: Lookup, at: Rows, width: i32): Spare {
  if l.taps == 4 && l.roomy(at) {
    return spare_between(s, l.s.data, 3, at, width);
  }
  let Spare { levels, first, second } = s;
  let next = if l.roomy(at) { colour_row(levels, l.s.data, at, width, l.taps) } else { colour_few(levels, l, at, width) };
  return Spare { levels: next, first: first, second: second };
}

// `s` with the bytes of colour of a row of `width` pixels in its
// `levels`. The image of `l` has no alpha. A pixel has one byte for a
// gray image, and three bytes for an other image.
function spare_row(own s: Spare, l: Lookup, at: Rows, width: i32): Spare {
  if l.s.parts != 1 {
    return spare_colours(s, l, at, width);
  }
  if l.taps == 4 {
    return spare_between(s, l.s.data, 1, at, width);
  }
  let Spare { levels, first, second } = s;
  let next = gray_row(levels, l.s.data, at, width, l.taps);
  return Spare { levels: next, first: first, second: second };
}

// `out` with 16 pixels from the byte `to`. Each pixel has all its paint,
// and its colour is the `parts` bytes of `levels` from the byte `from`
// and after: 1 byte for a gray pixel, or 3 bytes.
function levels_stored(own out: u8[], to: i32, levels: [u8], from: i32, parts: i32): u8[] {
  let full = __u8x16_of(0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8);
  let gray = __u8x16_of(0u8, 0u8, 0u8, 128u8, 1u8, 1u8, 1u8, 128u8, 2u8, 2u8, 2u8, 128u8, 3u8, 3u8, 3u8, 128u8);
  let colours = __u8x16_of(0u8, 1u8, 2u8, 128u8, 3u8, 4u8, 5u8, 128u8, 6u8, 7u8, 8u8, 128u8, 9u8, 10u8, 11u8, 128u8);
  for q in 0..4 {
    let v = __u8x16_load_view(levels, from + 4 * parts * q);
    out = __u8x16_with(out, to + 16 * q, __u8x16_or(__u8x16_swizzle(v, if parts == 1 { gray } else { colours }), full));
  }
  return out;
}

// True when the 16 pixels from the index `i` of the coverage `cov` have
// all their coverage.
@inline
function sixteen_full(cov: [u8], i: i32): bool {
  return __u8x16_bitmask(__u8x16_eq(__u8x16_load_view(cov, i), __u8x16_splat(255u8))) == 65535;
}

// How `pictured_upright` paints: the picture has `w` pixels in a row, and
// `alpha` is the alpha of the paint. `plain` tells that a pixel with all
// its coverage gets the colour of the image with no blend.
struct Sheet { w: i32, clip: Clip, alpha: i32, plain: bool }

// `out` with the image of `l` in the pixels of the row `row` of the mask
// `m`, from the column `col` to before the column `end`.
function pictured_few(own out: u8[], k: Sheet, m: vector.Mask, l: Lookup, at: Rows, row: i32, col: i32, end: i32): u8[] {
  let y = m.top + row;
  for x in col..end {
    let cover = m.coverage[row * m.width + x] as i32;
    if cover != 0 {
      let (c, a) = l.sample(at, x);
      out = sampled(out, k.w, m.left + x, y, c, a, cover, k.clip, k.alpha);
    }
  }
  return out;
}

// `out` with the image of `l` in the pixels of the row `row` of the mask
// `m`, for a plain paint. A step is 16 pixels, and 16 pixels with all
// their coverage are 4 writes. The result has `spare` too.
function plain_row(own out: u8[], own spare: Spare, k: Sheet, m: vector.Mask, l: Lookup, at: Rows, row: i32): (u8[], Spare) {
  let Spare { levels, first: one, second: two } = spare_row(spare, l, at, m.width);
  let first = 4 * ((m.top + row) * k.w + m.left);
  for step in 0..(m.width + 15) / 16 {
    let col = 16 * step;
    if col + 16 <= m.width && sixteen_full(m.coverage, row * m.width + col) {
      out = levels_stored(out, first + 4 * col, levels, l.s.parts * col, l.s.parts);
    } else {
      out = pictured_few(out, k, m, l, at, row, col, (col + 16).min(m.width));
    }
  }
  return (out, Spare { levels: levels, first: one, second: two });
}

// The arrays for the rows of a plain paint of the image of `l` in the
// mask `m`.
function spare_of(l: Lookup, m: vector.Mask): Spare {
  let wide = if l.taps == 4 { 2 * l.s.parts * m.width + 16 } else { 0 };
  return Spare { levels: __alloc_u8(3 * m.width + 16), first: Wide { row: -1, wide: __alloc_u8(wide) }, second: Wide { row: -1, wide: __alloc_u8(wide) } };
}

// A `Spare` with no array, for a paint that is not plain.
function no_spare(): Spare {
  return Spare { levels: [], first: Wide { row: -1, wide: [] }, second: Wide { row: -1, wide: [] } };
}

// `pictured` for an image that the matrix does not turn: each row of
// pixels has two rows of samples, and each column has two columns.
function pictured_upright(own out: u8[], w: i32, m: vector.Mask, clip: Clip, l: Lookup, alpha: i32): u8[] {
  let (columns, parts) = columns_of(l, m);
  let k = Sheet { w: w, clip: clip, alpha: alpha, plain: l.s.parts != 0 && l.s.alpha.len() == 0 && alpha == 255 && clip.all };
  let spare = if k.plain { spare_of(l, m) } else { no_spare() };
  for row in 0..m.height {
    let (above, below, part) = l.rows_at((m.top + row) as f64 + 0.5);
    let at = Rows { columns: columns, parts: parts, above: above, below: below, part: part };
    if k.plain {
      let (next, used) = plain_row(out, spare, k, m, l, at, row);
      out = next;
      spare = used;
    } else {
      out = pictured_few(out, k, m, l, at, row, 0, m.width);
    }
  }
  return out;
}

// `r` after a paint of the image `s` in the unit square.
function (own r: Run) imaged(own s: Samples): Run {
  let Some(back) = r.g.matrix.inverse() else {
    return r;
  };
  if r.g.fill_alpha == 0 || s.parts == 0 && r.g.fill.none {
    return r;
  }
  let across = s.width as f64 * (back.a * back.a + back.c * back.c).sqrt();
  let down = s.height as f64 * (back.b * back.b + back.d * back.d).sqrt();
  let (width, height) = (s.width, s.height);
  let small = shrunk(s, across, down);
  let (sw, sh) = (small.width as f64, small.height as f64);
  let to = vector.Matrix { a: sw * back.a, b: 0.0 - sh * back.b, c: sw * back.c, d: 0.0 - sh * back.d, e: sw * back.e, f: sh * (1.0 - back.f) };
  let fine = across * sw > width as f64 || down * sh > height as f64;
  let taps = if fine { 2 } else if small.smooth && (across < 1.0 || down < 1.0) { 4 } else { 1 };
  let m = vector.fill(vector.path().rect(0.0, 0.0, 1.0, 1.0).transformed(r.g.matrix), vector.NonZero, region_of(r.g.clip, r.w, r.h));
  let l = Lookup { s: small, to: to, flat: r.g.fill, taps: taps };
  let cost = cost_of(m) * PICTURE;
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let next = if to.b == 0.0 && to.c == 0.0 { pictured_upright(out, w, m, g.clip, l, g.fill_alpha) } else { pictured(out, w, m, g.clip, l, g.fill_alpha) };
  return Run { out: next, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: layer.with_mask(m) };
}

// `r` after a paint of the inline image of the operation `op`.
function (own r: Run) with_inline(d: read.Document, op: read.Operation): Run {
  let pdf.Text(bytes) = op.operands[1] else {
    return r;
  };
  let (s, cost) = inline_of(d, op.operands[0], bytes, r.scope.spaces, r.budget);
  let spent = Run { ...r, budget: r.budget - PAINT - cost };
  if s.width == 0 || spent.budget < 0i64 || spent.g.fixed && s.parts != 0 {
    return spent;
  }
  return spent.imaged(s);
}

// `r` with the samples `s` of the image stream `number` in what it knows.
// The read of the image had the cost `cost`.
function (own r: Run) keeping(number: i32, s: Samples, cost: i64): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let Known { numbers, faces, strikes, turn, substitutes, images } = known;
  let rest = Known { numbers: numbers, faces: faces, strikes: strikes, turn: turn, substitutes: substitutes, images: images.with_image(number, s, cost) };
  return Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: rest, layers: layers, layer: layer };
}

// `r` after a paint of the image stream `number` with the dictionary
// `dict`.
function (own r: Run) with_image(d: read.Document, number: i32, dict: pdf.Object): Run {
  let (s, cost, fresh) = seen_image(r.known.images, d, number, dict, r.budget);
  let spent = Run { ...r, budget: r.budget - cost };
  if s.width == 0 || spent.budget < 0i64 || spent.g.fixed && s.parts != 0 {
    return spent;
  }
  let shown = if spent.g.solid && has_opacity(dict) { Samples { ...s, alpha: [] } } else { s };
  if !fresh {
    return spent.imaged(shown);
  }
  let kept = spent.keeping(number, s, cost);
  return kept.imaged(shown);
}

// Whether the image of the dictionary `dict` has a soft mask. A mask of
// each other type changes the shape of the image.
function has_opacity(dict: pdf.Object): bool {
  if let pdf.Ref(_) = read.get(dict, "SMask") {
    return true;
  }
  return read.int_of(read.get(dict, "SMaskInData"), 0) != 0;
}
```

### Shadings

A *shading* gives a colour to each point of a plane. This section has three types, and the section "Meshes" has the other four. A shading of type 1 has a function of the two coordinates of a point. A shading of type 2 changes its colour along a line between two points. A shading of type 3 changes its colour between two circles.

For the types 2 and 3, the module makes a *ramp* before the paint: the colours for some values of the parameter, at equal steps. A pixel then has a colour between the two colours of the ramp that are nearest to its parameter. The ramp has one colour for each pixel of the length of the shading and two more, and `RAMP` colours at most. For type 1, the module calculates the function for each pixel.

The parameter of an axial shading is a linear function of the pixel, and the module keeps the three numbers of that function. A point of a radial shading is on a circle of the shading for two values of the parameter at most. The colour is that of the larger value that the shading has.

The content of a page can name one shading many times. A scope keeps the last `KEPT` shadings that its content named, each with its ramp. The module makes a ramp again only for a different count of colours.

```fern
<<shadings>>=
// The most colours of a ramp.
const RAMP: i32 = 4096;

// The most shadings that a scope keeps.
const KEPT: i32 = 16;

// The parameter of a point that a shading does not paint.
const NOWHERE: f64 = -1.0;

// The types of shading: a function of a point, a line, and two circles.
const PLANE: i32 = 1;

const AXIAL: i32 = 2;

const RADIAL: i32 = 3;

// The parts of a shading that are the same for each matrix of the
// content.
struct Source {
  kind: i32,
  // For a plane, the least and the largest input of the two inputs. For
  // a line, the coordinates of its two points. For two circles, the
  // centre and the radius of each circle.
  numbers: f64[],
  // The matrix of a plane, and the matrix of a pattern.
  inner: vector.Matrix,
  outer: vector.Matrix,
  // Whether the colour of each end continues past that end.
  before: bool,
  after: bool,
  // No number, or the four numbers of the box of the shading.
  box: f64[],
  space: Space,
  functions: func.Function[],
  // The colour where the shading has no colour.
  ground: Color,
  // The inputs of the functions at the two ends.
  from: f64,
  to: f64,
  // The steps of the functions for one colour.
  work: i64,
}

// A shading that the content named `name`, and its last ramp. `pattern`
// is true for the name of a pattern.
struct Kept { pattern: bool, name: string, source: Source, ramp: u8[] }

// A shading for a paint. The parts with no comment are those of its
// source.
struct Shade {
  kind: i32,
  // The matrix from the space of the shading to pixels.
  to: vector.Matrix,
  // The matrix from a pixel to the space of the numbers of a plane or of
  // two circles.
  back: vector.Matrix,
  // The numbers of the source. But a line has the parameter at the pixel
  // (0, 0), then its change for one pixel across and for one pixel down.
  numbers: f64[],
  before: bool,
  after: bool,
  // 3 bytes for each colour of a line or of two circles, and the index
  // of the last colour. The ramp has that colour two times.
  ramp: u8[],
  last: f64,
  functions: func.Function[],
  space: Space,
  box: f64[],
  ground: Color,
  work: i64,
  // The colours of a mesh for the pixels of the paint.
  field: Field,
}

// The numbers of a colour from the functions `fs` for the inputs `x`.
function values_of(fs: [func.Function], x: [f64]): f64[] {
  if fs.len() == 1 {
    return fs[0].eval(x);
  }
  let out: f64[] = [];
  for f in fs {
    out = out.append(f.eval(x)[0]);
  }
  return out;
}

// The steps of one colour from the functions `fs`.
function steps_of(fs: [func.Function]): i64 {
  let steps = 0i64;
  for f in fs {
    steps += f.steps();
  }
  return steps;
}

// The functions of the object `o`, which is one function or an array of
// functions with one output each. Each function has `inputs` inputs, and
// the functions give `outputs` numbers or more. Also the budget that
// stays. The result is empty for other functions.
function functions_of(d: read.Document, o: pdf.Object, inputs: i32, outputs: i32, budget: i64): (func.Function[], i64) {
  let none: func.Function[] = [];
  let (value, cost) = d.resolved_with_cost(o);
  let items = [o];
  if let pdf.List(list) = value {
    items = list;
  }
  let left = budget - cost - items.len() as i64;
  if items.len() > func.MAX_OUTPUTS {
    return (none, left);
  }
  let out: func.Function[] = [];
  let count = 0;
  for item in items {
    let (found, after) = func.function_of(d, item, left);
    left = after;
    let Some(f) = found else {
      return (none, left);
    };
    if f.inputs != inputs {
      return (none, left);
    }
    count += if items.len() == 1 { f.outputs } else { 1 };
    out = out.append(f);
  }
  return (if count >= outputs { out } else { none }, left);
}

// The two flags of the `Extend` array `o`, and the cost of the read.
function flags_of(d: read.Document, o: pdf.Object): (bool, bool, i64) {
  let (value, cost) = d.resolved_with_cost(o);
  let flags = [false, false];
  if let pdf.List(items) = value {
    for k in 0..items.len().min(2) {
      let (item, more) = d.resolved_within(items[k], cost);
      cost += more;
      if let pdf.Bool(b) = item {
        flags = flags.with(k, b);
      }
    }
  }
  return (flags[0], flags[1], cost);
}

// The numbers of a shading of the type `kind` for the numbers `c` of its
// dictionary. The result is empty for a shading that paints nothing.
function numbers_for(kind: i32, c: f64[]): f64[] {
  if kind == PLANE {
    return if c.len() == 4 { c } else { [0.0, 1.0, 0.0, 1.0] };
  }
  if kind == AXIAL {
    return if c.len() == 4 { c } else { [] };
  }
  return if c.len() == 6 && c[2] >= 0.0 && c[5] >= 0.0 { c } else { [] };
}

// The colours of a shading: its space, its functions, its background and
// the inputs of the functions at the two ends.
struct Dye { space: Space, functions: func.Function[], ground: Color, from: f64, to: f64 }

// True for the object `o` of a key that a dictionary does not have.
function is_null(o: pdf.Object): bool {
  if let pdf.Null = o {
    return true;
  }
  return false;
}

// The colours of a shading of the type `kind` from its dictionary `o`,
// and the cost of the read. A mesh can have no function. `pattern` is
// true for the shading of a pattern, which can have a background.
// `budget` is the most that the read can use. The result is empty for
// colours that the module does not read.
function dye_in(d: read.Document, o: pdf.Object, kind: i32, pattern: bool, budget: i64): (Dye[], i64) {
  let (s, first) = space_in(d, read.get(o, "ColorSpace"), 0);
  let need = parts_of(s);
  if need == 0 || s.kind == INDEXED {
    return ([], first);
  }
  let wanted = kind < TRIANGLES || !is_null(read.get(o, "Function"));
  let (fs, left) = if wanted { functions_of(d, read.get(o, "Function"), if kind == PLANE { 2 } else { 1 }, need, budget - first) } else { ([], budget - first) };
  if fs.len() == 0 && wanted {
    return ([], budget - left);
  }
  let (back, second) = numbers_of(d, read.get(o, "Background"));
  let (ends, third) = numbers_of(d, read.get(o, "Domain"));
  let ground = if pattern && back.len() >= need { color_in(s, back) } else { Color { r: 0, g: 0, b: 0, none: true } };
  let (from, to) = if ends.len() == 2 { (ends[0], ends[1]) } else { (0.0, 1.0) };
  return ([Dye { space: s, functions: fs, ground: ground, from: from, to: to }], budget - left + second + third);
}

// The source of the shading of the dictionary `o`, and the cost of the
// read. `at` is the number of the object of the shading, or -1. `outer`
// is the matrix of its pattern. `pattern` and `budget` are as in
// `dye_in`. The result is empty for a shading that the module does not
// paint.
function source_in(d: read.Document, at: i32, o: pdf.Object, pattern: bool, outer: vector.Matrix, budget: i64): (Source[], i64) {
  let (number, first) = d.get_with_cost(o, "ShadingType");
  let kind = read.int_of(number, 0);
  if kind < PLANE || kind > TENSOR {
    return ([], first);
  }
  if kind >= TRIANGLES {
    let (found, more) = mesh_source(d, at, o, kind, pattern, outer, budget - first);
    return (found, first + more);
  }
  let (c, second) = numbers_of(d, read.get(o, if kind == PLANE { "Domain" } else { "Coords" }));
  let (six, third) = numbers_of(d, read.get(o, "Matrix"));
  let (flag_before, flag_after, fourth) = flags_of(d, read.get(o, "Extend"));
  let (box, fifth) = numbers_of(d, read.get(o, "BBox"));
  let cost = first + second + third + fourth + fifth;
  let numbers = numbers_for(kind, c);
  if numbers.len() == 0 {
    return ([], cost);
  }
  let (dyes, sixth) = dye_in(d, o, kind, pattern, budget - cost);
  if dyes.len() == 0 {
    return ([], cost + sixth);
  }
  let Dye { space, functions, ground, from, to } = dyes[0];
  let source = Source {
    kind: kind,
    numbers: numbers,
    inner: matrix_of(six),
    outer: outer,
    before: flag_before,
    after: flag_after,
    box: if box.len() == 4 { box } else { [] },
    space: space,
    functions: functions,
    ground: ground,
    from: from,
    to: to,
    work: steps_of(functions),
  };
  return ([source], cost + sixth);
}

// The source of the pattern `name` of the patterns `patterns`, and the
// cost of the read. The result is empty for a pattern with no shading
// that the module paints.
function pattern_source(d: read.Document, patterns: pdf.Object, name: string, budget: i64): (Source[], i64) {
  let (dict, first) = d.get_with_cost(patterns, name);
  let (number, second) = d.get_with_cost(dict, "PatternType");
  let cost = first + second + read.entry_count(patterns);
  if read.int_of(number, 0) != 2 {
    return ([], cost);
  }
  let (six, third) = numbers_of(d, read.get(dict, "Matrix"));
  let (shading, fourth) = d.get_with_cost(dict, "Shading");
  let (found, fifth) = source_in(d, number_of(read.get(dict, "Shading")), shading, true, matrix_of(six), budget - cost - third - fourth);
  return (found, cost + third + fourth + fifth);
}

// The count of the colours of the ramp of `s`, when `to` takes the space
// of the shading to pixels. A plane has no ramp, and a mesh has a ramp
// only for its function.
function colours_for(s: Source, to: vector.Matrix): i32 {
  if s.kind == PLANE {
    return 0;
  }
  if s.kind >= TRIANGLES {
    return if s.functions.len() > 0 { MESH_RAMP } else { 0 };
  }
  let c = s.numbers;
  let (dx, dy) = if s.kind == AXIAL { (c[2] - c[0], c[3] - c[1]) } else { (c[3] - c[0], c[4] - c[1]) };
  let (px, py) = (to.a * dx + to.c * dy, to.b * dx + to.d * dy);
  let (across, down) = (to.a * to.a + to.b * to.b, to.c * to.c + to.d * to.d);
  let wide = if s.kind == AXIAL { 0.0 } else { (c[5] - c[2]).abs() * (if across > down { across } else { down }).sqrt() };
  let length = (px * px + py * py).sqrt() + wide;
  if !(length + 2.0 < RAMP as f64) {
    return RAMP;
  }
  return length as i32 + 2;
}

// The ramp of `n` colours of the source `s`. The ramp has its last colour
// two times, thus each colour has a colour after it.
function ramp_of(s: Source, n: i32): u8[] {
  let out = __alloc_u8(3 * n + 3);
  let last = (n - 1) as f64;
  for i in 0..n + 1 {
    let c = color_in(s.space, values_of(s.functions, [s.from + (s.to - s.from) * (i.min(n - 1) as f64) / last]));
    out = out.with(3 * i, c.r as u8).with(3 * i + 1, c.g as u8).with(3 * i + 2, c.b as u8);
  }
  return out;
}

// The numbers of a line for the coordinates `c` of its two points, when
// `back` takes a pixel to the space of the points. The result is empty
// for two points at the same place.
function line_of(c: f64[], back: vector.Matrix): f64[] {
  let (dx, dy) = (c[2] - c[0], c[3] - c[1]);
  let length = dx * dx + dy * dy;
  if !(length > 0.0) {
    return [];
  }
  let at = ((back.e - c[0]) * dx + (back.f - c[1]) * dy) / length;
  return [at, (back.a * dx + back.b * dy) / length, (back.c * dx + back.d * dy) / length];
}

// The shading of the source `s` with the ramp `ramp`, when `to` takes
// the space of the shading to pixels. The result is empty for a matrix
// with no inverse, and for a line with its two points at the same place.
function placed(s: Source, to: vector.Matrix, ramp: u8[]): Shade[] {
  let whole = if s.kind == PLANE { s.inner.then(to) } else { to };
  let Some(back) = whole.inverse() else {
    return [];
  };
  let numbers = if s.kind == AXIAL { line_of(s.numbers, back) } else { s.numbers };
  if numbers.len() == 0 {
    return [];
  }
  let shade = Shade {
    kind: s.kind,
    to: to,
    back: back,
    numbers: numbers,
    before: s.before,
    after: s.after,
    ramp: ramp,
    last: (ramp.len() / 3 - 2) as f64,
    functions: s.functions,
    space: s.space,
    box: s.box,
    ground: s.ground,
    work: if s.kind == PLANE { s.work } else { 0i64 },
    field: no_field(),
  };
  return [shade];
}

// The parameter `t`, or the parameter of the end that continues to `t`.
// The result is `NOWHERE` when the shading has no colour at `t`.
@inline
function (s: Shade) ended(t: f64): f64 {
  if t < 0.0 {
    return if s.before { 0.0 } else { NOWHERE };
  }
  if t > 1.0 {
    return if s.after { 1.0 } else { NOWHERE };
  }
  return t;
}

// The parameter for the circle of `s` at the parameter `t`, which has
// no colour when its radius is below 0.
function (s: Shade) circled(t: f64): f64 {
  if s.numbers[2] + t * (s.numbers[5] - s.numbers[2]) < 0.0 {
    return NOWHERE;
  }
  return s.ended(t);
}

// The parameter of the point (u, v) between the two circles of `s`.
function (s: Shade) around(u: f64, v: f64): f64 {
  let c = s.numbers;
  let (dx, dy, dr) = (c[3] - c[0], c[4] - c[1], c[5] - c[2]);
  let (px, py) = (u - c[0], v - c[1]);
  // The point is on the circle of `t` when a * t * t - 2 * b * t + k is 0.
  let a = dx * dx + dy * dy - dr * dr;
  let b = px * dx + py * dy + c[2] * dr;
  let k = px * px + py * py - c[2] * c[2];
  if a == 0.0 {
    return if b == 0.0 { NOWHERE } else { s.circled(k / (2.0 * b)) };
  }
  let under = b * b - a * k;
  if !(under >= 0.0) {
    return NOWHERE;
  }
  let root = under.sqrt();
  let (first, second) = ((b + root) / a, (b - root) / a);
  let large = s.circled(if first > second { first } else { second });
  return if large >= 0.0 { large } else { s.circled(if first > second { second } else { first }) };
}

// The colour of the ramp of `s` for the parameter `t`: a colour between
// the two colours of the ramp that are nearest to `t`.
@inline
function (s: Shade) ramped(t: f64): Color {
  if !(t >= 0.0) {
    return s.ground;
  }
  let place = (t * s.last * 256.0) as i32;
  let i = 3 * (place >> 8);
  let more = place & 255;
  let less = 256 - more;
  return Color {
    r: s.ramp[i] as i32 * less + s.ramp[i + 3] as i32 * more + 128 >> 8,
    g: s.ramp[i + 1] as i32 * less + s.ramp[i + 4] as i32 * more + 128 >> 8,
    b: s.ramp[i + 2] as i32 * less + s.ramp[i + 5] as i32 * more + 128 >> 8,
    none: false,
  };
}

// The colour of `s` at the middle of the pixel (x, y).
function (s: Shade) color_at(x: i32, y: i32): Color {
  let (px, py) = (x as f64 + 0.5, y as f64 + 0.5);
  if s.kind == AXIAL {
    return s.ramped(s.ended(s.numbers[0] + s.numbers[1] * px + s.numbers[2] * py));
  }
  let (u, v) = s.back.apply(px, py);
  if s.kind == RADIAL {
    return s.ramped(s.around(u, v));
  }
  let n = s.numbers;
  if !(u >= n[0] && u <= n[1] && v >= n[2] && v <= n[3]) {
    return s.ground;
  }
  return color_in(s.space, values_of(s.functions, [u, v]));
}

// As `shaded_pixels`, for a mesh, which paints from its field. When the
// field has the box of `m`, a pixel that the mask has fully gets the
// bytes of the field directly.
function field_pixels(own out: u8[], w: i32, m: vector.Mask, clip: Clip, s: Shade, alpha: i32): u8[] {
  let f = s.field;
  let px = f.pixels;
  let direct = alpha == 255 && clip.all && f.width == m.width && f.height == m.height && f.left == m.left && f.top == m.top;
  for row in 0..m.height {
    let y = m.top + row;
    for col in 0..m.width {
      let k = row * m.width + col;
      let cover = m.coverage[k] as i32;
      if direct && cover == 255 && px[4 * k + 3] != 0u8 {
        let to = 4 * (y * w + m.left + col);
        out = out.with(to, px[4 * k]).with(to + 1, px[4 * k + 1]).with(to + 2, px[4 * k + 2]).with(to + 3, 255u8);
        continue;
      }
      if cover != 0 {
        let c = s.field.color_at(m.left + col, y, s.ground);
        if !c.none {
          out = sampled(out, w, m.left + col, y, c, 255, cover, clip, alpha);
        }
      }
    }
  }
  return out;
}

// `out` with the shading `s` over the pixels of the mask `m`, which is
// in the rectangle of `clip`. The picture has `w` pixels in a row. The
// shading is not a mesh.
function shaded_pixels(own out: u8[], w: i32, m: vector.Mask, clip: Clip, s: Shade, alpha: i32): u8[] {
  for row in 0..m.height {
    let y = m.top + row;
    for col in 0..m.width {
      let cover = m.coverage[row * m.width + col] as i32;
      if cover != 0 {
        let c = s.color_at(m.left + col, y);
        if !c.none {
          out = sampled(out, w, m.left + col, y, c, 255, cover, clip, alpha);
        }
      }
    }
  }
  return out;
}

// The mask `m` with only its part in the mask `box`, or with only its
// part outside `box` when `inside` is false.
function boxed(m: vector.Mask, box: vector.Mask, inside: bool): vector.Mask {
  let out = __alloc_u8(m.width * m.height);
  for row in 0..m.height {
    let y = m.top + row - box.top;
    for col in 0..m.width {
      let x = m.left + col - box.left;
      let in_box = if x >= 0 && x < box.width && y >= 0 && y < box.height { box.coverage[y * box.width + x] as i32 } else { 0 };
      let part = if inside { in_box } else { 255 - in_box };
      out = out.with(row * m.width + col, ((m.coverage[row * m.width + col] as i32 * part + 127) / 255) as u8);
    }
  }
  return vector.Mask { left: m.left, top: m.top, width: m.width, height: m.height, coverage: out };
}

// `out` with the shading `s` over the pixels of the mask `m`. The
// shading paints only in its box, and its background paints the other
// pixels of the mask.
function shaded_in_box(own out: u8[], w: i32, m: vector.Mask, clip: Clip, s: Shade, alpha: i32): u8[] {
  let mesh = s.kind >= TRIANGLES;
  if s.box.len() == 0 {
    return if mesh { field_pixels(out, w, m, clip, s, alpha) } else { shaded_pixels(out, w, m, clip, s, alpha) };
  }
  let b = s.box;
  let path = vector.path().rect(b[0], b[1], b[2] - b[0], b[3] - b[1]).transformed(s.to);
  let box = vector.fill(path, vector.NonZero, vector.Region { left: m.left, top: m.top, width: m.width, height: m.height });
  if !s.ground.none {
    out = painted(out, w, boxed(m, box, false), clip, s.ground, alpha);
  }
  let inside = boxed(m, box, true);
  return if mesh { field_pixels(out, w, inside, clip, s, alpha) } else { shaded_pixels(out, w, inside, clip, s, alpha) };
}

// `r` after a paint of the shading `s` over the mask `m` with the alpha
// `alpha`. A shading that needs more than the budget paints nothing.
function (own r: Run) shaded(m: vector.Mask, s: Shade, alpha: i32): Run {
  let area = m.width as i64 * (m.height as i64);
  let each = if s.kind == AXIAL { ALONG } else { AROUND };
  let plain = cost_of(m) * each * (if s.box.len() == 0 { 1i64 } else { 2i64 }) + s.work * area;
  if plain > r.budget {
    return Run { ...r, budget: r.budget - plain };
  }
  let (ready, more) = if s.kind >= TRIANGLES { s.with_field(m, r.budget - plain) } else { (s, 0i64) };
  let cost = plain + more;
  if cost > r.budget {
    return Run { ...r, budget: r.budget - cost };
  }
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let next = shaded_in_box(out, w, m, g.clip, ready, alpha);
  return Run { out: next, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: layer.with_mask(m) };
}

// The index in `kept` of the shading that the content named `name`, or
// -1.
function kept_at(kept: [Kept], pattern: bool, name: string): i32 {
  for k in 0..kept.len() {
    if kept[k].pattern == pattern && kept[k].name == name {
      return k;
    }
  }
  return -1;
}

// `kept` with the shading `k` at the index `at`. An index of -1 adds the
// shading, and the oldest shading goes when `kept` is full.
function keeping(kept: Kept[], at: i32, k: Kept): Kept[] {
  if at >= 0 {
    return kept.with(at, k);
  }
  if kept.len() < KEPT {
    return kept.append(k);
  }
  let out: Kept[] = [];
  return out.concat(kept[1:kept.len()]).append(k);
}

// The source of the shading that the content of `r` names `name`. Also
// its index in the shadings that the scope keeps, or -1, and the cost.
function (r: Run) source_of(d: read.Document, pattern: bool, name: string): (Source[], i32, i64) {
  let at = kept_at(r.scope.kept, pattern, name);
  if at >= 0 {
    return ([r.scope.kept[at].source], at, 1i64);
  }
  if pattern {
    let (found, cost) = pattern_source(d, r.scope.patterns, name, r.budget);
    return (found, -1, cost);
  }
  let (dict, first) = d.get_with_cost(r.scope.shadings, name);
  let cost = first + read.entry_count(r.scope.shadings);
  let (found, second) = source_in(d, number_of(read.get(r.scope.shadings, name)), dict, false, vector.identity(), r.budget - cost);
  return (found, -1, cost + second);
}

// `r` and the shading that its content names `name`, for a paint with
// the matrix of `r`. A pattern has its own matrix from the start of the
// content. The result has no shading when the module does not paint the
// shading, or when its ramp needs more than the budget.
function (own r: Run) with_shade(d: read.Document, pattern: bool, name: string): (Run, Shade[]) {
  let (sources, at, cost) = r.source_of(d, pattern, name);
  let spent = Run { ...r, budget: r.budget - cost };
  if sources.len() == 0 || spent.budget < 0i64 {
    return (spent, []);
  }
  let s = sources[0];
  let to = if pattern { s.outer.then(spent.scope.base) } else { spent.g.matrix };
  let n = colours_for(s, to);
  let old: u8[] = if at >= 0 { spent.scope.kept[at].ramp } else { [] };
  let fresh = n > 0 && old.len() != 3 * n + 3;
  let work = if fresh { s.work * (n as i64) } else { 0i64 };
  if work > spent.budget {
    return (Run { ...spent, budget: spent.budget - work }, []);
  }
  let ramp = if fresh { ramp_of(s, n) } else { old };
  let kept = keeping(spent.scope.kept, at, Kept { pattern: pattern, name: name, source: s, ramp: ramp });
  let scope = Scope { ...spent.scope, kept: kept };
  return (Run { ...spent, scope: scope, budget: spent.budget - work }, placed(s, to, ramp));
}

// `r` after the operator `sh` paints the shading that the content names
// `name`. The shading paints each pixel of the clip.
function (own r: Run) with_shading(d: read.Document, name: string): Run {
  if r.g.fixed {
    return r;
  }
  let (spent, found) = r.with_shade(d, false, name);
  if found.len() == 0 {
    return spent;
  }
  let within = region_of(spent.g.clip, spent.w, spent.h);
  let all = vector.path().rect(within.left as f64, within.top as f64, within.width as f64, within.height as f64);
  let alpha = spent.g.fill_alpha;
  return spent.shaded(vector.fill(all, vector.NonZero, within), found[0], alpha);
}

// `r` with the pattern that the content names `name` as the colour of a
// fill, or of a stroke when `stroke` is true. `n` has the numbers of the
// colour for a pattern that has no colours of its own.
function (own r: Run) patterned(d: read.Document, stroke: bool, name: string, n: f64[]): Run {
  let s = if stroke { r.g.stroke_space } else { r.g.fill_space };
  let g = r.g.colored(stroke, s, Color { r: 0, g: 0, b: 0, none: true });
  let plain = Run { ...r, g: g };
  if s.kind != PATTERN {
    return plain;
  }
  let ink = if s.under.len() > 0 { color_in(s.under[0], n) } else { Color { r: 0, g: 0, b: 0, none: true } };
  let (spent, found) = plain.with_named(d, name, ink);
  let next = if stroke { Graphics { ...spent.g, stroke_pattern: found } } else { Graphics { ...spent.g, fill_pattern: found } };
  return Run { ...spent, g: next };
}
```

### Meshes

A *mesh* is a shading of the types 4 to 7. The types 4 and 5 have triangles, and each corner of a triangle has a colour. The types 6 and 7 have *patches*. A patch is a surface with four curved sides, and each of its four corners has a colour.

The data of a mesh is a stream of numbers with a fixed count of bits for each number. The module reads the data one time, and it keeps triangles and patches only. A lattice of type 5 becomes triangles. A patch of type 6 has 12 points on its sides. The module calculates its four inner points, so it becomes a patch of type 7.

For a paint, the module makes a *field*: the colour of the mesh for each pixel of the mask of the paint. It paints each triangle into the field, and a later triangle goes over an earlier one. A pixel is in a triangle when its middle is in the triangle. Each number of a colour changes evenly across a triangle. Thus the module calculates its value at the first pixel of a row and its step for one pixel.

The module divides a patch into a grid of parts with four corners, and it paints each part as two triangles. The count of the parts along a side comes from the shape of the patch in pixels and from its colours. A patch with straight sides and an even change of colour is one part. A patch with a larger bend or twist has more parts. Thus a point of the grid is 1/4 of a pixel or less from its place on the patch. A side of the grid is 1/32 of a pixel or less from the curve of the side.

Two patches with a common side can have different counts of parts, and then they have different lines for that side. The two lines can have the middle of a pixel between them. Thus a triangle of a patch also has the pixels that are 1/16 of a pixel or less from it.

A mesh with a function has one number for each corner, and the function gives the colour of each number. The module makes a ramp of `MESH_RAMP` colours of the function. The number of a pixel is between the numbers of the corners of its triangle, and the ramp gives the colour. A mesh with no function has a colour for each corner. The module changes each such colour to its three levels, and the levels of a pixel are between the levels of the corners.

```fern
<<meshes>>=
// The types of shading that are a mesh: triangles, a lattice of
// triangles, and patches with 12 or with 16 points. The module keeps a
// lattice as triangles, and each patch with 16 points.
const TRIANGLES: i32 = 4;

const LATTICE: i32 = 5;

const COONS: i32 = 6;

const TENSOR: i32 = 7;

// The most triangles and the most patches that the module reads from one
// mesh.
const MOST_FACES: i32 = 262144;

const MOST_PATCHES: i32 = 65536;

// The count of the colours of the ramp of a mesh with a function.
const MESH_RAMP: i32 = 1024;

// The count of the numbers of a corner: x, y, and three numbers of its
// colour. A mesh with a function has the input of the function as the
// first of the three, from 0 to 1. Each other mesh has three levels from
// 0 to 255.
const CORNER: i32 = 5;

// The count of the numbers of a patch: the 16 points in the sequence of
// the data, and then three numbers for the colour of each of the four
// corners.
const PATCH: i32 = 44;

// For each point of a patch in rows, its index in the sequence of the
// data.
const ROWS: i32[] = [0, 1, 2, 3, 11, 12, 13, 4, 10, 15, 14, 5, 9, 8, 7, 6];

// For each inner point of a patch with 12 points, the indexes of the
// points of its sides that give it. The factors of those points are -4,
// 6, 6, -2, -2, 3, 3 and -1, and the sum is 9 times the inner point.
const INNER: i32[] = [0, 1, 11, 3, 9, 8, 4, 6, 3, 2, 4, 0, 6, 7, 11, 9, 6, 7, 5, 9, 3, 2, 10, 0, 9, 8, 10, 6, 0, 1, 5, 3];

const FACTORS: f64[] = [-4.0, 6.0, 6.0, -2.0, -2.0, 3.0, 3.0, -1.0];

// The most parts along one side of the grid of a patch.
const FINEST: i32 = 128;

// How the data of a mesh has its numbers.
struct Layout {
  // The count of the bits of a flag, of a coordinate, and of a number of
  // a colour. A lattice has no flag.
  flag: i32,
  place: i32,
  level: i32,
  // The count of the numbers of a colour in the data.
  parts: i32,
  // The least and the largest value of x, of y, and of each number of a
  // colour.
  decode: f64[],
  // The space of the colours. A mesh with a function has no space here.
  spaces: Space[],
}

// The number of the `n` bits of `b` from the bit `at`. `n` is from 0 to
// 32.
function bits_at(b: [u8], at: i64, n: i32): i64 {
  let v = 0i64;
  let k = at;
  let end = at + n as i64;
  while k < end {
    let free = 8i64 - (k & 7i64);
    let take = if end - k < free { end - k } else { free };
    let low = b[(k >> 3i64) as i32] as i64 >> free - take;
    v = v << take | low & (1i64 << take) - 1i64;
    k += take;
  }
  return v;
}

// The `n` bits of `b` from the bit `at`, as a part from 0 to 1 of the
// largest number of `n` bits.
function share_at(b: [u8], at: i64, n: i32): f64 {
  return bits_at(b, at, n) as f64 / (((1i64 << n as i64) - 1i64) as f64);
}

// The count of the bits of a point, and of a colour.
function (l: Layout) point_bits(): i64 {
  return 2i64 * (l.place as i64);
}

function (l: Layout) colour_bits(): i64 {
  return l.parts as i64 * (l.level as i64);
}

// `out` and then the point at the bit `at` of `b`.
function (l: Layout) with_point(own out: f64[], b: [u8], at: i64): f64[] {
  let d = l.decode;
  let x = d[0] + share_at(b, at, l.place) * (d[1] - d[0]);
  return out.append(x).append(d[2] + share_at(b, at + l.place as i64, l.place) * (d[3] - d[2]));
}

// `out` and then the three numbers of the colour at the bit `at` of `b`.
function (l: Layout) with_colour(own out: f64[], b: [u8], at: i64): f64[] {
  if l.spaces.len() == 0 {
    return out.append(share_at(b, at, l.level)).append(0.0).append(0.0);
  }
  let n: f64[] = [];
  for k in 0..l.parts {
    let least = l.decode[4 + 2 * k];
    n = n.append(least + share_at(b, at + k as i64 * (l.level as i64), l.level) * (l.decode[5 + 2 * k] - least));
  }
  let c = color_in(l.spaces[0], n);
  return out.append(c.r as f64).append(c.g as f64).append(c.b as f64);
}

// `out` and then the corner at the bit `at` of `b`.
function (l: Layout) with_corner(own out: f64[], b: [u8], at: i64): f64[] {
  return l.with_colour(l.with_point(out, b, at), b, at + l.point_bits());
}

// The triangles of the data `b` of a mesh of type 4: three corners each.
// Each corner has a flag. The flag 0 starts a triangle of three new
// corners. The flag 1 makes a triangle of the last two corners of the
// triangle before and the new corner. Each other flag makes a triangle
// of the first and the last corner of the triangle before and the new
// corner.
function (l: Layout) faces(b: [u8]): f64[] {
  let size = ((l.flag as i64 + l.point_bits() + l.colour_bits() + 7i64) / 8i64) as i32;
  let out: f64[] = [];
  let recent: f64[] = [];
  let wait = 0;
  for k in 0..b.len() / size {
    if out.len() >= MOST_FACES * 3 * CORNER {
      break;
    }
    let at = k as i64 * (size as i64) * 8i64;
    let flag = bits_at(b, at, l.flag);
    let from = at + l.flag as i64;
    if wait > 0 {
      recent = l.with_corner(recent, b, from);
      wait -= 1;
      out = if wait == 0 { out.concat(recent) } else { out };
    } else if flag == 0i64 || recent.len() < 3 * CORNER {
      let fresh: f64[] = [];
      recent = l.with_corner(fresh, b, from);
      wait = 2;
    } else {
      let first = if flag == 1i64 { CORNER } else { 0 };
      let next: f64[] = [];
      recent = l.with_corner(next.concat(recent[first:first + CORNER]).concat(recent[2 * CORNER:3 * CORNER]), b, from);
      out = out.concat(recent);
    }
  }
  return out;
}

// The triangles of the data `b` of a mesh of type 5, whose corners are
// in rows of `per` corners. Each four corners of two rows make two
// triangles.
function (l: Layout) lattice(b: [u8], per: i32): f64[] {
  let size = ((l.point_bits() + l.colour_bits() + 7i64) / 8i64) as i32;
  let rows = (b.len() / size / per).min(MOST_FACES / per + 2);
  let all: f64[] = [];
  for k in 0..rows * per {
    all = l.with_corner(all, b, k as i64 * (size as i64) * 8i64);
  }
  let out: f64[] = [];
  for row in 0..rows - 1 {
    for col in 0..per - 1 {
      if out.len() >= MOST_FACES * 3 * CORNER {
        return out;
      }
      let a = CORNER * (row * per + col);
      let c = a + CORNER * per;
      out = out.concat(all[a:a + 2 * CORNER]).concat(all[c:c + CORNER]);
      out = out.concat(all[a + CORNER:a + 2 * CORNER]).concat(all[c + CORNER:c + 2 * CORNER]).concat(all[c:c + CORNER]);
    }
  }
  return out;
}

// The four inner points of the patch whose sides have the 12 points
// `p`.
function inner_of(p: [f64]): f64[] {
  let out: f64[] = [];
  for k in 0..4 {
    let (x, y) = (0.0, 0.0);
    for j in 0..8 {
      let at = 2 * INNER[8 * k + j];
      x += FACTORS[j] * p[at];
      y += FACTORS[j] * p[at + 1];
    }
    out = out.append(x / 9.0).append(y / 9.0);
  }
  return out;
}

// The first four points of a patch with the flag `flag` from 1 to 3,
// and the colours of its first two corners. They are those of one side
// of the patch `last`.
function shared(last: [f64], flag: i32): (f64[], f64[]) {
  let points: f64[] = [];
  for k in 0..4 {
    let at = 2 * ((3 * flag + k) % 12);
    points = points.append(last[at]).append(last[at + 1]);
  }
  let colours: f64[] = [];
  let first = 32 + 3 * flag;
  let second = 32 + 3 * ((flag + 1) % 4);
  return (points, colours.concat(last[first:first + 3]).concat(last[second:second + 3]));
}

// The patches of the data `b` of a mesh of type 6, or of type 7 when
// `tensor` is true. A patch has a flag, its points and the colours of
// its corners, and it ends at the end of a byte. A patch with a flag
// from 1 to 3 has one side of the patch before.
function (l: Layout) patches(b: [u8], tensor: bool): f64[] {
  let total = b.len() as i64 * 8i64;
  let out: f64[] = [];
  let last: f64[] = [];
  let at = 0i64;
  while at + l.flag as i64 <= total && out.len() < MOST_PATCHES * PATCH {
    let flag = (bits_at(b, at, l.flag) & 3i64) as i32;
    let joined = flag != 0 && last.len() == PATCH;
    let points = (if tensor { 16 } else { 12 }) - (if joined { 4 } else { 0 });
    let colours = if joined { 2 } else { 4 };
    let end = at + l.flag as i64 + points as i64 * l.point_bits() + colours as i64 * l.colour_bits();
    if end > total || flag != 0 && !joined {
      break;
    }
    let none: f64[] = [];
    let (p, c) = if joined { shared(last, flag) } else { (none, none) };
    let from = at + l.flag as i64;
    for k in 0..points {
      p = l.with_point(p, b, from + k as i64 * l.point_bits());
    }
    from += points as i64 * l.point_bits();
    for k in 0..colours {
      c = l.with_colour(c, b, from + k as i64 * l.colour_bits());
    }
    let inner: f64[] = if tensor { [] } else { inner_of(p) };
    last = p.concat(inner).concat(c);
    out = out.concat(last);
    at = (end + 7i64) / 8i64 * 8i64;
  }
  return out;
}

// A count of bits from the key `key` of the dictionary `o`, and the cost
// of the read. The result is 0 for a count that is not from `least` to
// `most`.
function count_in(d: read.Document, o: pdf.Object, key: string, least: i32, most: i32): (i32, i64) {
  let (value, cost) = d.get_with_cost(o, key);
  let n = read.int_of(value, 0);
  return (if n >= least && n <= most { n } else { 0 }, cost);
}

// The layout of the data of the mesh of the type `kind` with the
// dictionary `o`, and the cost of the read. `dye` has the colours of the
// mesh. The result is empty for a layout that the module does not read.
function layout_in(d: read.Document, o: pdf.Object, kind: i32, dye: Dye): (Layout[], i64) {
  let (place, first) = count_in(d, o, "BitsPerCoordinate", 1, 32);
  let (level, second) = count_in(d, o, "BitsPerComponent", 1, 16);
  let (flag, third) = if kind == LATTICE { (0, 0i64) } else { count_in(d, o, "BitsPerFlag", 2, 8) };
  let (decode, fourth) = numbers_of(d, read.get(o, "Decode"));
  let cost = first + second + third + fourth;
  let plain = dye.functions.len() == 0;
  let parts = if plain { parts_of(dye.space) } else { 1 };
  if place == 0 || level == 0 || flag == 0 && kind != LATTICE || decode.len() < 4 + 2 * parts {
    return ([], cost);
  }
  return ([Layout { flag: flag, place: place, level: level, parts: parts, decode: decode, spaces: if plain { [dye.space] } else { [] } }], cost);
}

// The triangles or the patches of the mesh of the type `kind` from its
// data `b`. `per` is the count of the corners in a row of a lattice.
function (l: Layout) mesh_of(kind: i32, b: [u8], per: i32): f64[] {
  if kind == TRIANGLES {
    return l.faces(b);
  }
  if kind == LATTICE {
    return if per >= 2 { l.lattice(b, per) } else { [] };
  }
  return l.patches(b, kind == TENSOR);
}

// The source of the mesh of the type `kind`, and the cost of the read.
// `number` is the number of the stream of the mesh, and `o` is its
// dictionary. `pattern`, `outer` and `budget` are as in `source_in`.
function mesh_source(d: read.Document, number: i32, o: pdf.Object, kind: i32, pattern: bool, outer: vector.Matrix, budget: i64): (Source[], i64) {
  let (dyes, first) = dye_in(d, o, kind, pattern, budget);
  if dyes.len() == 0 || number < 0 {
    return ([], first);
  }
  let (layouts, second) = layout_in(d, o, kind, dyes[0]);
  let (per, third) = d.get_with_cost(o, "VerticesPerRow");
  let (box, fourth) = numbers_of(d, read.get(o, "BBox"));
  let (stream, fifth) = d.stream_with_cost(number, d.limit);
  let cost = first + second + third + fourth + fifth;
  let Ok(data) = stream else {
    return ([], cost);
  };
  if layouts.len() == 0 || cost > budget {
    return ([], cost);
  }
  let l = layouts[0];
  let numbers = l.mesh_of(kind, data.bytes, read.int_of(per, 0));
  let Dye { space, functions, ground, from: _, to: _ } = dyes[0];
  let source = Source {
    kind: if kind <= LATTICE { TRIANGLES } else { TENSOR },
    numbers: numbers,
    inner: vector.identity(),
    outer: outer,
    before: false,
    after: false,
    box: if box.len() == 4 { box } else { [] },
    space: space,
    functions: functions,
    ground: ground,
    from: l.decode[4],
    to: l.decode[5],
    work: steps_of(functions),
  };
  return ([source], cost + numbers.len() as i64);
}

// The colours of a mesh for the pixels of a rectangle. `pixels` has 4
// bytes for each pixel: the three levels of its colour, and then 1 when
// the mesh has a colour at the pixel.
struct Field { left: i32, top: i32, width: i32, height: i32, pixels: u8[] }

// The field of a shading that is not a mesh.
function no_field(): Field {
  return Field { left: 0, top: 0, width: 0, height: 0, pixels: [] };
}

// The colour of `f` at the pixel (x, y), or `ground` where the mesh has
// no colour.
function (f: Field) color_at(x: i32, y: i32, ground: Color): Color {
  let (col, row) = (x - f.left, y - f.top);
  if col < 0 || row < 0 || col >= f.width || row >= f.height {
    return ground;
  }
  let at = 4 * (row * f.width + col);
  if f.pixels[at + 3] == 0u8 {
    return ground;
  }
  return Color { r: f.pixels[at] as i32, g: f.pixels[at + 1] as i32, b: f.pixels[at + 2] as i32, none: false };
}

// A weight of a corner can be this much below 0 for a pixel in its
// triangle. Thus two triangles with a common side leave no pixel
// between them.
const INSIDE: f64 = 0.000001;

// A triangle of a patch also has the pixels that are this near to it.
// Two patches with a common side that is a curve have different lines
// for that side. This distance is more than the distance between the
// two lines.
const SEAM: f64 = 0.0625;

// The first and the last of the `count` pixels from `first` in a row
// or in a column. The middle of each is from `least` to `most`. The
// result is empty when the first pixel is after the last.
function span_of(least: f64, most: f64, first: i32, count: i32): (i32, i32) {
  let from = (least - 0.5).ceil().max(first as f64);
  let to = (most - 0.5).floor().min((first + count - 1) as f64);
  if !(from <= to) {
    return (0, -1);
  }
  return (from as i32, to as i32);
}

// The first `k` from `lo` for which `w + d * k` is not below 0, when
// `d` is more than 0. If not, `lo`.
@inline
function span_from(lo: i32, w: f64, d: f64): i32 {
  if !(d > 0.0) {
    return lo;
  }
  return (0.0 - w / d).ceil().max(lo as f64).min(1073741824.0) as i32;
}

// The last `k` to `hi` for which `w + d * k` is not below 0, when `d`
// is less than 0. A number that does not change and is below 0 gives -1.
@inline
function span_to(hi: i32, w: f64, d: f64): i32 {
  if d < 0.0 {
    return (0.0 - w / d).floor().min(hi as f64).max(-1.0) as i32;
  }
  return if d == 0.0 && w < 0.0 { -1 } else { hi };
}

// A number that changes evenly across a triangle. `at` is its value at
// the middle of the first pixel of the box of the triangle. `dx` and
// `dy` are its change for one pixel to the right and for one pixel down.
struct Plane { at: f64, dx: f64, dy: f64 }

// The value of `p` at the pixel `k` of the row `j` of the box.
@inline
function (p: Plane) value(k: f64, j: f64): f64 {
  return p.at + p.dx * k + p.dy * j;
}

// The value of `p` at the first pixel of the row `j` of the box.
@inline
function (p: Plane) first(j: f64): f64 {
  return p.at + p.dy * j;
}

// How much below 0 the weight `p` can be for a pixel of its triangle.
// The triangle also has the pixels that are `pad` or less from it.
@inline
function (p: Plane) reach(pad: f64): f64 {
  return pad * (p.dx.abs() + p.dy.abs()) + INSIDE;
}

// The plane of the number `k` of the corners at `a`, `b` and `c` of
// `v`. `wa` and `wb` are the weights of the first two corners.
function tone_of(v: [f64], a: i32, b: i32, c: i32, k: i32, wa: Plane, wb: Plane): Plane {
  let (ga, gb) = (v[a + k] - v[c + k], v[b + k] - v[c + k]);
  return Plane { at: v[c + k] + wa.at * ga + wb.at * gb, dx: wa.dx * ga + wb.dx * gb, dy: wa.dy * ga + wb.dy * gb };
}

// The level `x` as a byte.
@inline
function level_of(x: f64): u8 {
  if !(x > 0.0) {
    return 0u8;
  }
  return if x < 255.0 { (x + 0.5) as u8 } else { 255u8 };
}

// True when each level stays in the range of a byte at each pixel of a
// triangle. Its corners are at `a`, `b` and `c` of `v`. A weight of a
// corner is `p` below 0 at most for a pixel of the triangle.
function tame(v: [f64], a: i32, b: i32, c: i32, p: f64): bool {
  for k in 2..5 {
    let (least, most) = (v[a + k].min(v[b + k]).min(v[c + k]), v[a + k].max(v[b + k]).max(v[c + k]));
    let past = 2.0 * p * (most - least);
    if !(least - past >= -0.25 && most + past <= 255.25) {
      return false;
    }
  }
  return true;
}

// A level is a count of `LEVEL` units along a row of a triangle. The
// step of a level for one pixel is `MOST_STEP` units at most.
const LEVEL: f64 = 4294967296.0;

const MOST_STEP: f64 = 4611686018427387904.0;

// The step `d` of a level as a count of units.
@inline
function step_of(d: f64): i64 {
  return (d * LEVEL).max(0.0 - MOST_STEP).min(MOST_STEP) as i64;
}

// `px` with `n` pixels from the byte `at`. The first pixel has the
// levels `r`, `g` and `b`, and each pixel adds `dr`, `dg` and `db`.
// `sure` is true when each level stays in the range of a byte.
function with_levels(own px: u8[], at: i32, n: i32, r: f64, g: f64, b: f64, dr: f64, dg: f64, db: f64, sure: bool): u8[] {
  if !sure {
    for k in 0..n {
      let (to, far) = (at + 4 * k, k as f64);
      px = px.with(to, level_of(r + dr * far)).with(to + 1, level_of(g + dg * far)).with(to + 2, level_of(b + db * far)).with(to + 3, 1u8);
    }
    return px;
  }
  let (red, green, blue) = (((r + 0.5) * LEVEL) as i64, ((g + 0.5) * LEVEL) as i64, ((b + 0.5) * LEVEL) as i64);
  let (sr, sg, sb) = (step_of(dr), step_of(dg), step_of(db));
  let k = at;
  let end = at + 4 * n;
  while k < end {
    px = px.with(k, (red >> 32i64) as u8).with(k + 1, (green >> 32i64) as u8).with(k + 2, (blue >> 32i64) as u8).with(k + 3, 1u8);
    red += sr;
    green += sg;
    blue += sb;
    k += 4;
  }
  return px;
}

// As `with_levels`, for a mesh with a function. The first pixel has the
// input `t` of the function, and each pixel adds `dt`. `s` has the
// colours of the function.
function with_inputs(own px: u8[], at: i32, n: i32, t: f64, dt: f64, s: Shade): u8[] {
  for k in 0..n {
    let found = s.ramped((t + dt * (k as f64)).max(0.0).min(1.0));
    let to = at + 4 * k;
    px = px.with(to, found.r as u8).with(to + 1, found.g as u8).with(to + 2, found.b as u8).with(to + 3, 1u8);
  }
  return px;
}

// The work of a triangle, and the work of each row of its box.
const FACE_WORK: i64 = 8i64;

const ROW_WORK: i32 = 4;

// `px` with the triangle of the corners at `a`, `b` and `c` of `v`, in
// pixels. `px` has the pixels of a field in `box`, and `s` is the
// shading. The triangle also has the pixels that are `pad` or less
// from it. Also the work: `FACE_WORK`, and for each row of the box of
// the triangle `ROW_WORK` and the count of its pixels.
function with_face(own px: u8[], box: vector.Region, v: [f64], a: i32, b: i32, c: i32, s: Shade, pad: f64): (u8[], i64) {
  let (ax, ay, bx, by, cx, cy) = (v[a], v[a + 1], v[b], v[b + 1], v[c], v[c + 1]);
  let area = (bx - ax) * (cy - ay) - (cx - ax) * (by - ay);
  let (x0, x1) = span_of(ax.min(bx).min(cx) - pad, ax.max(bx).max(cx) + pad, box.left, box.width);
  let (y0, y1) = span_of(ay.min(by).min(cy) - pad, ay.max(by).max(cy) + pad, box.top, box.height);
  if x1 < x0 || y1 < y0 {
    return (px, FACE_WORK);
  }
  let (mx, my) = (x0 as f64 + 0.5, y0 as f64 + 0.5);
  let wa = Plane { at: ((bx - mx) * (cy - my) - (cx - mx) * (by - my)) / area, dx: (by - cy) / area, dy: (cx - bx) / area };
  let wb = Plane { at: ((cx - mx) * (ay - my) - (ax - mx) * (cy - my)) / area, dx: (cy - ay) / area, dy: (ax - cx) / area };
  let wc = Plane { at: 1.0 - wa.at - wb.at, dx: 0.0 - wa.dx - wb.dx, dy: 0.0 - wa.dy - wb.dy };
  // A triangle with no area, or with a weight this large in its box,
  // has the middle of no pixel.
  if !(wa.reach(1.0) + wb.reach(1.0) + wa.at.abs() + wb.at.abs() < 1000000000000.0) {
    return (px, FACE_WORK);
  }
  let (red, green, blue) = (tone_of(v, a, b, c, 2, wa, wb), tone_of(v, a, b, c, 3, wa, wb), tone_of(v, a, b, c, 4, wa, wb));
  let (pa, pb, pc) = (wa.reach(pad), wb.reach(pad), wc.reach(pad));
  let ramped = s.ramp.len() > 0;
  let sure = tame(v, a, b, c, pa.max(pb).max(pc));
  for y in y0..y1 + 1 {
    let j = (y - y0) as f64;
    let (ra, rb, rc) = (wa.first(j) + pa, wb.first(j) + pb, wc.first(j) + pc);
    let lo = span_from(span_from(span_from(0, ra, wa.dx), rb, wb.dx), rc, wc.dx);
    let hi = span_to(span_to(span_to(x1 - x0, ra, wa.dx), rb, wb.dx), rc, wc.dx);
    if lo > hi {
      continue;
    }
    let at = 4 * ((y - box.top) * box.width + x0 + lo - box.left);
    let k = lo as f64;
    px = if ramped { with_inputs(px, at, hi - lo + 1, red.value(k, j), red.dx, s) } else { with_levels(px, at, hi - lo + 1, red.value(k, j), green.value(k, j), blue.value(k, j), red.dx, green.dx, blue.dx, sure) };
  }
  return (px, (x1 - x0 + 1 + ROW_WORK) as i64 * ((y1 - y0 + 1) as i64) + FACE_WORK);
}

// The index in `v` of the point of the row `i` and the column `j` of
// the patch at `at`.
@inline
function point_at(at: i32, i: i32, j: i32): i32 {
  return at + 2 * ROWS[4 * i + j];
}

// How far the points at `p` and `t` of `v` together are from the points
// at `q` and `r` together: the sum for x and for y.
@inline
function apart(v: [f64], p: i32, q: i32, r: i32, t: i32): f64 {
  return (v[p] - v[q] - v[r] + v[t]).abs() + (v[p + 1] - v[q + 1] - v[r + 1] + v[t + 1]).abs();
}

// The bend of the patch at `at` of `v`: how far a point is from the
// middle of the points before and after it, along a row and along a
// column. The result is twice the sum of the largest of each.
function bend_of(v: [f64], at: i32): f64 {
  let (along, across) = (0.0, 0.0);
  for i in 0..4 {
    for j in 0..2 {
      let (mid, far) = (point_at(at, i, j + 1), point_at(at, j + 1, i));
      along = along.max(apart(v, point_at(at, i, j), mid, mid, point_at(at, i, j + 2)));
      across = across.max(apart(v, point_at(at, j, i), far, far, point_at(at, j + 2, i)));
    }
  }
  return along + across;
}

// The twist of the patch at `at` of `v`: how far four adjacent points
// are from the corners of a parallelogram, at most.
function twist_of(v: [f64], at: i32): f64 {
  let most = 0.0;
  for i in 0..3 {
    for j in 0..3 {
      most = most.max(apart(v, point_at(at, i, j), point_at(at, i + 1, j), point_at(at, i, j + 1), point_at(at, i + 1, j + 1)));
    }
  }
  return most;
}

// The twist of the colours of the patch at `at` of `v`, in levels: how
// far the sum of two opposite corners is from the sum of the other two.
function hue_twist(v: [f64], at: i32, ramped: bool): f64 {
  let hues = at + 32;
  let most = 0.0;
  for k in 0..3 {
    most = most.max((v[hues + k] - v[hues + 3 + k] + v[hues + 6 + k] - v[hues + 9 + k]).abs());
  }
  return if ramped { 255.0 * most } else { most };
}

// The count of the parts along one side of the grid of the patch at
// `at` of `v`, whose points are in pixels. With this count, a side of
// the grid is 1/32 of a pixel or less from the curve. A point in the
// grid is 1/4 of a pixel or less from its place. A colour is half a
// level or less from its value.
function parts_in(v: [f64], at: i32, ramped: bool): i32 {
  let need = (24.0 * bend_of(v, at)).max(9.0 * twist_of(v, at)).max(0.5 * hue_twist(v, at, ramped));
  if !(need < (FINEST * FINEST) as f64) {
    return FINEST;
  }
  return need.sqrt().ceil().max(1.0) as i32;
}

// The four weights of the points of a curve at each end of `n` equal
// parts of it.
function weights_for(n: i32): f64[] {
  let out: f64[] = [];
  for k in 0..n + 1 {
    let t = k as f64 / (n as f64);
    let u = 1.0 - t;
    out = out.append(u * u * u).append(3.0 * t * u * u).append(3.0 * t * t * u).append(t * t * t);
  }
  return out;
}

// The corners of the grid of the patch at `at` of `v`, with `n` parts
// along each side: `n + 1` rows of `n + 1` corners.
function grid_of(v: [f64], at: i32, n: i32): f64[] {
  let out: f64[] = [];
  let hues = at + 32;
  let w = weights_for(n);
  for row in 0..n + 1 {
    let u = row as f64 / (n as f64);
    // The four points of the curve of this row.
    let curve: f64[] = [];
    for j in 0..4 {
      let (x, y) = (0.0, 0.0);
      for i in 0..4 {
        let p = point_at(at, i, j);
        x += w[4 * row + i] * v[p];
        y += w[4 * row + i] * v[p + 1];
      }
      curve = curve.append(x).append(y);
    }
    for col in 0..n + 1 {
      let t = col as f64 / (n as f64);
      let f = 4 * col;
      let x = w[f] * curve[0] + w[f + 1] * curve[2] + w[f + 2] * curve[4] + w[f + 3] * curve[6];
      let y = w[f] * curve[1] + w[f + 1] * curve[3] + w[f + 2] * curve[5] + w[f + 3] * curve[7];
      out = out.append(x).append(y);
      for k in 0..3 {
        let near = (1.0 - t) * v[hues + k] + t * v[hues + 3 + k];
        let far = (1.0 - t) * v[hues + 9 + k] + t * v[hues + 6 + k];
        out = out.append((1.0 - u) * near + u * far);
      }
    }
  }
  return out;
}

// `px` with the patch at `at` of `v`, as `with_face`. The work is also
// the count of the corners of the grid of the patch.
function with_patch(own px: u8[], box: vector.Region, v: [f64], at: i32, s: Shade): (u8[], i64) {
  let n = parts_in(v, at, s.ramp.len() > 0);
  let grid = grid_of(v, at, n);
  let work = (n + 1) as i64 * ((n + 1) as i64);
  for row in 0..n {
    for col in 0..n {
      let a = CORNER * (row * (n + 1) + col);
      let c = a + CORNER * (n + 1);
      let (first, more) = with_face(px, box, grid, a, a + CORNER, c, s, SEAM);
      let (second, rest) = with_face(first, box, grid, a + CORNER, c + CORNER, c, s, SEAM);
      px = second;
      work += more + rest;
    }
  }
  return (px, work);
}

// The numbers of the mesh `v` with each point in pixels. Each `size`
// numbers have `points` points first.
function in_pixels(v: [f64], to: vector.Matrix, size: i32, points: i32): f64[] {
  let out: f64[] = [];
  out = out.concat(v);
  for at in 0..v.len() / size {
    for k in 0..points {
      let p = at * size + 2 * k;
      let (x, y) = to.apply(v[p], v[p + 1]);
      out = out.with(p, x).with(p + 1, y);
    }
  }
  return out;
}

// The mesh `s` with its field for the mask `m`, and the work. The work
// stops after `budget`, and the field is then not whole.
function (s: Shade) with_field(m: vector.Mask, budget: i64): (Shade, i64) {
  let box = vector.Region { left: m.left, top: m.top, width: m.width, height: m.height };
  let px = __alloc_u8(4 * m.width * m.height);
  let patches = s.kind == TENSOR;
  let size = if patches { PATCH } else { 3 * CORNER };
  let v = if patches { in_pixels(s.numbers, s.to, PATCH, 16) } else { in_pixels(s.numbers, s.to, CORNER, 1) };
  let work = (v.len() / 4 + m.width * m.height / 4) as i64;
  for k in 0..v.len() / size {
    if work > budget {
      break;
    }
    let at = k * size;
    let (next, more) = if patches { with_patch(px, box, v, at, s) } else { with_face(px, box, v, at, at + CORNER, at + 2 * CORNER, s, 0.0) };
    px = next;
    work += more;
  }
  return (Shade { ...s, field: Field { left: m.left, top: m.top, width: m.width, height: m.height, pixels: px } }, work);
}
```

### Tiles

A *pattern of tiles* has a *cell*: a content stream that paints in a box. The cell repeats at each step across and at each step down. A pattern can have the colours of its content. If it does not, the paint gives one colour, and the content gives only the shapes.

The module makes a *tile* before the paint: one picture of the cells for one step across and one step down. Each step has a whole number of pixels in the tile. A pixel of the paint then has the colour of a point of the tile. A pattern with no turn can have steps of whole pixels on the page. A pixel of the paint is then one pixel of the tile.

For each other pattern, the tile has two pixels for each pixel of the page across and down. A pixel of the paint then has the mean colour of the part of the tile that it covers. The module keeps such a tile with the mean of each square of two by two pixels. Thus a paint reads fewer pixels. For a pattern with a turn, a pixel of the paint is the nearest of those squares.

A tile has an alpha for each pixel. The module paints the cells in a picture with no paint, and each paint function keeps the alpha of a pixel. The levels of a pixel then have that alpha as a factor. A pattern with no colours of its own keeps only the alpha.

When a tile has more pixels than the page, the picture is the page: the module paints each cell that the page shows.

```fern
<<tiles>>=
// The pattern that is the colour of a paint.
enum Pattern { Shading(Shade), Tiles(Tile) }

// The largest index of a cell that the module paints.
const MANY: f64 = 1000000.0;

// The parts of a pattern of tiles that are the same for each paint.
struct Cell {
  // The number of the stream of the content.
  number: i32,
  // Whether the content gives the colours.
  colours: bool,
  // The least x, the least y, the largest x and the largest y of the box.
  box: f64[],
  // The step across and the step down. Each is above 0.
  across: f64,
  down: f64,
  matrix: vector.Matrix,
  resources: pdf.Object,
}

// A picture of the cells of a pattern, for a paint.
struct Tile {
  // Four bytes for each pixel: the red, the green and the blue level,
  // each times the alpha, and then the alpha. A pixel of a smooth tile
  // has the mean of four pixels of the picture: a square from its place.
  pixels: u8[],
  width: i32,
  height: i32,
  // The matrix from a pixel of the page to the cells. The cell (i, j) has
  // the points from (i, j) to (i + 1, j + 1).
  back: vector.Matrix,
  // The matrix from a point of the cell (0, 0) to a pixel of the picture.
  onto: vector.Matrix,
  // True when the picture has two pixels for each pixel of the page.
  smooth: bool,
  // True when the paint gives the colour `ink`.
  stencil: bool,
  ink: Color,
}

// The picture for the pattern that the content named `name`. `base` is
// the base of the scope for which the module made the picture. `page` is
// true for a picture of the page, which is good for that base only.
struct Laid { name: string, tile: Tile, base: vector.Matrix, page: bool }

// The place of the cells in a picture of `width` by `height` pixels.
struct Lay {
  width: i32,
  height: i32,
  // The matrix from the space of the pattern to a pixel of the picture.
  into: vector.Matrix,
  // The matrix from a pixel of the picture to the cells.
  from: vector.Matrix,
  // Three parts of the tile.
  back: vector.Matrix,
  onto: vector.Matrix,
  smooth: bool,
  // True for a picture of the page.
  page: bool,
}

// The matrix that moves a point by (x, y).
function moved(x: f64, y: f64): vector.Matrix {
  return vector.Matrix { a: 1.0, b: 0.0, c: 0.0, d: 1.0, e: x, f: y };
}

// The matrix that makes x larger `x` times and y larger `y` times.
function scaled(x: f64, y: f64): vector.Matrix {
  return vector.Matrix { a: x, b: 0.0, c: 0.0, d: y, e: 0.0, f: 0.0 };
}

// The least x, the least y, the largest x and the largest y of the four
// corners of the rectangle `b` after the matrix `m`.
function bounds(m: vector.Matrix, b: [f64]): f64[] {
  let (ax, ay) = m.apply(b[0], b[1]);
  let (bx, by) = m.apply(b[2], b[1]);
  let (cx, cy) = m.apply(b[0], b[3]);
  let (dx, dy) = m.apply(b[2], b[3]);
  return [ax.min(bx).min(cx.min(dx)), ay.min(by).min(cy.min(dy)), ax.max(bx).max(cx.max(dx)), ay.max(by).max(cy.max(dy))];
}

// The two steps of the pattern `dict`, and the cost of the read.
function steps_in(d: read.Document, dict: pdf.Object): (f64, f64, i64) {
  let (x, first) = d.get_with_cost(dict, "XStep");
  let (y, second) = d.get_with_cost(dict, "YStep");
  return (read.real(x).abs(), read.real(y).abs(), first + second);
}

// The pattern of tiles that `patterns` names `name`, and the cost of the
// read. `outer` has the resources for a pattern with no resources. There
// is no item when the pattern is not a pattern of tiles with a box and
// two steps.
function cell_named(d: read.Document, patterns: pdf.Object, name: string, outer: pdf.Object): (Cell[], i64) {
  let count = read.entry_count(patterns);
  let pdf.Ref(number) = read.get(patterns, name) else {
    return ([], count);
  };
  let (dict, first) = d.object_with_cost(number);
  let (kind, second) = d.get_with_cost(dict, "PatternType");
  let (paint, third) = d.get_with_cost(dict, "PaintType");
  let (four, fourth) = numbers_of(d, read.get(dict, "BBox"));
  let (six, fifth) = numbers_of(d, read.get(dict, "Matrix"));
  let (across, down, sixth) = steps_in(d, dict);
  let (resources, seventh) = resources_of(d, dict, outer);
  let cost = count + first + second + third + fourth + fifth + sixth + seventh;
  let colours = read.int_of(paint, 0);
  if read.int_of(kind, 0) != 1 || four.len() != 4 || !(across > 0.0 && down > 0.0) || colours != 1 && colours != 2 {
    return ([], cost);
  }
  let box = [four[0].min(four[2]), four[1].min(four[3]), four[0].max(four[2]), four[1].max(four[3])];
  return ([Cell { number: number, colours: colours == 1, box: box, across: across, down: down, matrix: matrix_of(six), resources: resources }], cost);
}

// The count of the pixels of a tile for a step of `length` pixels. The
// result is also true when the step is that whole number of pixels.
function pixels_for(length: f64): (f64, bool) {
  let n = (length + 0.5).floor().max(1.0);
  return (n, (length - n).abs() < 0.004);
}

// 1.0 for a number that is not below 0, and -1.0 for each other number.
function sign_of(v: f64): f64 {
  return if v < 0.0 { -1.0 } else { 1.0 };
}

// The matrix from a point of the cell (0, 0) to a pixel of a tile. The
// tile has `across` pixels along the first step of the pattern and `down`
// pixels along the second step. A step that goes to the left or up on
// the page goes that way in the tile. `quarter` is true when the first
// step goes up or down on the page.
function onto_of(to: vector.Matrix, across: f64, down: f64, quarter: bool): vector.Matrix {
  if quarter {
    let (first, second) = (sign_of(to.b), sign_of(to.c));
    return vector.Matrix { a: 0.0, b: first * across, c: second * down, d: 0.0, e: (1.0 - second) / 2.0 * down, f: (1.0 - first) / 2.0 * across };
  }
  let (first, second) = (sign_of(to.a), sign_of(to.d));
  return vector.Matrix { a: first * across, b: 0.0, c: 0.0, d: second * down, e: (1.0 - first) / 2.0 * across, f: (1.0 - second) / 2.0 * down };
}

// The place of the cells of `c` in the tile. When the tile has more
// pixels than a page of `w` by `h` pixels, the place is in a picture of
// the page. `to` goes from the space of the pattern to a pixel of the
// page, and `back` goes the other way.
function lay_of(c: Cell, to: vector.Matrix, back: vector.Matrix, w: i32, h: i32): Lay {
  let cells = back.then(moved(0.0 - c.box[0], 0.0 - c.box[1])).then(scaled(1.0 / c.across, 1.0 / c.down));
  let page = Lay { width: w, height: h, into: to, from: cells, back: scaled(1.0 / (w as f64), 1.0 / (h as f64)), onto: scaled(w as f64, h as f64), smooth: false, page: true };
  let (across, down) = (c.across * (to.a * to.a + to.b * to.b).sqrt(), c.down * (to.c * to.c + to.d * to.d).sqrt());
  let (even, level) = (pixels_for(across), pixels_for(down));
  let quarter = to.a == 0.0 && to.d == 0.0;
  let smooth = !(even.1 && level.1 && (quarter || to.b == 0.0 && to.c == 0.0));
  let (first, second) = if smooth { (pixels_for(2.0 * across).0, pixels_for(2.0 * down).0) } else { (even.0, level.0) };
  let onto = onto_of(to, first, second, quarter);
  let Some(from) = onto.inverse() else {
    return page;
  };
  if !(first * second <= w as f64 * (h as f64)) {
    return page;
  }
  let into = moved(0.0 - c.box[0], 0.0 - c.box[1]).then(scaled(1.0 / c.across, 1.0 / c.down)).then(onto);
  let (width, height) = if quarter { (second as i32, first as i32) } else { (first as i32, second as i32) };
  return Lay { width: width, height: height, into: into, from: from, back: cells, onto: onto, smooth: smooth, page: false };
}

// The first and the last index of the cells that touch the values from
// `low` to `high`. The box of the cell `i` has the values from `i` to
// `i + reach`. The last index is below the first index when the module
// paints none of the cells.
function cells_along(low: f64, high: f64, reach: f64): (i32, i32) {
  let first = (low - reach + 0.000000001).floor() + 1.0;
  let last = (high - 0.000000001).ceil() - 1.0;
  if !(first > 0.0 - MANY && last < MANY) {
    return (0, -1);
  }
  return (first as i32, last as i32);
}

// `r` after the content `content` of the cell (i, j) of `c` paints the
// picture of `lay`, which is the picture of `r`. The scope of `r` has the
// resources of the pattern, and it keeps its shadings and its tiles from
// one cell to the next.
function (own r: Run) with_cell(d: read.Document, c: Cell, lay: Lay, content: [u8], i: i32, j: i32): Run {
  let m = moved(i as f64 * c.across, j as f64 * c.down).then(lay.into);
  let g = Graphics { ...first_state(m), fixed: !c.colours };
  let scope = Scope { ...r.scope, base: m };
  let start = Run { ...r, g: g, saved: [], depth: 0, floor: 0, trace: no_trace(), scope: scope, budget: r.budget - PAINT, text: vector.identity(), line: vector.identity(), letters: vector.path() };
  let box = vector.path().rect(c.box[0], c.box[1], c.box[2] - c.box[0], c.box[3] - c.box[1]);
  return interpreted(d, start.clipped(box.transformed(m), vector.NonZero), content);
}

// `r` after the content `content` of each cell of `c` that touches the
// picture of `lay` paints that picture.
function (own r: Run) with_cells(d: read.Document, c: Cell, lay: Lay, content: [u8]): Run {
  let b = bounds(lay.from, [0.0, 0.0, lay.width as f64, lay.height as f64]);
  let (i0, i1) = cells_along(b[0], b[2], (c.box[2] - c.box[0]) / c.across);
  let (j0, j1) = cells_along(b[1], b[3], (c.box[3] - c.box[1]) / c.down);
  for j in j0..j1 + 1 {
    for i in i0..i1 + 1 {
      if r.budget < 0i64 {
        return r;
      }
      r = r.with_cell(d, c, lay, content, i, j);
    }
  }
  return r;
}

// The pixels of a tile with no colours of its own, from the picture
// `cells` of its cells. Each byte of a pixel gets the part of the pixel
// that has paint.
function stenciled(cells: [u8]): u8[] {
  let out = __alloc_u8(cells.len());
  for p in 0..cells.len() / 4 {
    let cover = cells[4 * p + 3];
    out = out.with(4 * p, cover).with(4 * p + 1, cover).with(4 * p + 2, cover).with(4 * p + 3, cover);
  }
  return out;
}

// The pixels `p` of a picture of `w` by `h` pixels that repeats. Each
// pixel of the result has the mean of a square of four pixels from its
// place.
function softened(p: [u8], w: i32, h: i32): u8[] {
  let out = __alloc_u8(p.len());
  for y in 0..h {
    let (row, below) = (4 * y * w, 4 * (if y + 1 < h { y + 1 } else { 0 }) * w);
    for x in 0..w {
      let (here, next) = (4 * x, 4 * (if x + 1 < w { x + 1 } else { 0 }));
      for k in 0..4 {
        let sum = p[row + here + k] as i32 + p[row + next + k] as i32 + p[below + here + k] as i32 + p[below + next + k] as i32;
        out = out.with(row + here + k, (sum + 2 >> 2) as u8);
      }
    }
  }
  return out;
}

// The pixels `p` of the picture of `lay` as a tile keeps them.
function finished(own p: u8[], lay: Lay): u8[] {
  if lay.smooth {
    return softened(p, lay.width, lay.height);
  }
  return p;
}

// The pixels of the tile of `c` that the run `r` paints, with the budget
// and the fonts of `r` after the paint. The picture of `r` has no paint.
function tile_pixels(d: read.Document, c: Cell, lay: Lay, content: [u8], own r: Run): (u8[], i64, Known) {
  let Run { out, w: _, h: _, g: _, saved: _, depth: _, floor: _, trace: _, scope: _, forms: _, budget, text: _, line: _, letters: _, known, layers: _, layer: _ } = r.with_cells(d, c, lay, content);
  let pixels = if c.colours { out } else { stenciled(out) };
  return (finished(pixels, lay), budget, known);
}

// `r` after it makes the tile of the pattern `c`, and that tile. There
// is no tile when the pattern has no cell that the module can paint.
function (own r: Run) laid(d: read.Document, c: Cell, name: string): (Run, Laid[]) {
  let base = r.scope.base;
  let to = c.matrix.then(base);
  let Some(back) = to.inverse() else {
    return (r, []);
  };
  let (stream, cost) = d.stream_with_cost(c.number, d.limit);
  let lay = lay_of(c, to, back, r.w, r.h);
  let (inner, more) = scope_of(d, c.resources, lay.into);
  let spent = Run { ...r, budget: r.budget - cost - more };
  let Ok(data) = stream else {
    return (spent, []);
  };
  if data.codec != "" {
    return (spent, []);
  }
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = spent;
  let inside = Run { out: __alloc_u8(4 * lay.width * lay.height), w: lay.width, h: lay.height, g: g, saved: [], depth: 0, floor: 0, trace: no_trace(), scope: inner, forms: forms.append(c.number), budget: budget, text: text, line: line, letters: vector.path(), known: known, layers: layers, layer: no_layer() };
  let (pixels, left, fonts) = tile_pixels(d, c, lay, data.bytes, inside);
  let tile = Tile { pixels: pixels, width: lay.width, height: lay.height, back: lay.back, onto: lay.onto, smooth: lay.smooth, stencil: !c.colours, ink: black() };
  let after = Run { out: out, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: left, text: text, line: line, letters: letters, known: fonts, layers: layers, layer: layer };
  return (after, [Laid { name: name, tile: tile, base: base, page: lay.page }]);
}

// The index in `tiles` of the picture for the pattern `name`, or -1.
function tile_at(tiles: [Laid], name: string): i32 {
  for k in 0..tiles.len() {
    if tiles[k].name == name {
      return k;
    }
  }
  return -1;
}

// The tile of `k` for a scope with the base `base`, or no tile. The
// bases of one scope are different only in where they put the cells. A
// tile of one step across and down is good for each of them.
function (k: Laid) for_base(base: vector.Matrix): Tile[] {
  if k.base.e == base.e && k.base.f == base.f {
    return [k.tile];
  }
  if k.page {
    return [];
  }
  let Some(back) = base.inverse() else {
    return [];
  };
  return [Tile { ...k.tile, back: back.then(k.base).then(k.tile.back) }];
}

// The tile that the scope `s` keeps for the pattern `name`, or no tile.
function kept_tile(s: Scope, name: string): Tile[] {
  let at = tile_at(s.tiles, name);
  if at < 0 {
    return [];
  }
  return s.tiles[at].for_base(s.base);
}

// `tiles` with no picture for the pattern `name`.
function tiles_without(tiles: Laid[], name: string): Laid[] {
  let at = tile_at(tiles, name);
  if at < 0 {
    return tiles;
  }
  let out: Laid[] = [];
  return out.concat(tiles[0:at]).concat(tiles[at + 1:tiles.len()]);
}

// `tiles` with the picture `t`, which is the only picture for its
// pattern. The result has `KEPT` pictures at most, and those pictures
// have `room` pixels at most. The oldest pictures go first.
function tiles_with(tiles: Laid[], t: Laid, room: i64): Laid[] {
  let others = tiles_without(tiles, t.name);
  let sum = t.tile.width as i64 * (t.tile.height as i64);
  let first = others.len();
  while first > 0 && others.len() - first + 2 <= KEPT {
    sum += others[first - 1].tile.width as i64 * (others[first - 1].tile.height as i64);
    if sum > room {
      break;
    }
    first -= 1;
  }
  let out: Laid[] = [];
  return out.concat(others[first:others.len()]).append(t);
}

// The pattern of the tile `t` for a paint with the colour `ink`. A tile
// with no colours of its own and no colour of the paint paints nothing.
function dyed(t: Tile, ink: Color): Pattern[] {
  if t.stencil && ink.none {
    return [];
  }
  return [Tiles(Tile { ...t, ink: ink })];
}

// `r` and the pattern of tiles that its content names `name`, for a
// paint with the colour `ink`. The result has no pattern when the module
// does not paint the pattern.
function (own r: Run) with_tile(d: read.Document, name: string, ink: Color): (Run, Pattern[]) {
  let kept = kept_tile(r.scope, name);
  if kept.len() != 0 {
    return (Run { ...r, budget: r.budget - 1i64 }, dyed(kept[0], ink));
  }
  let (cells, cost) = cell_named(d, r.scope.patterns, name, r.scope.resources);
  let spent = Run { ...r, budget: r.budget - cost };
  if cells.len() == 0 || spent.budget < 0i64 || spent.forms.len() >= FORMS || spent.forms.contains(cells[0].number) {
    return (spent, []);
  }
  let (after, made) = spent.laid(d, cells[0], name);
  if made.len() == 0 {
    return (after, []);
  }
  let scope = Scope { ...after.scope, tiles: tiles_with(after.scope.tiles, made[0], 2i64 * (after.w as i64) * (after.h as i64)) };
  return (Run { ...after, scope: scope }, dyed(made[0].tile, ink));
}

// `r` and the pattern that its content names `name`, for a paint. `ink`
// is the colour for a pattern with no colours of its own.
function (own r: Run) with_named(d: read.Document, name: string, ink: Color): (Run, Pattern[]) {
  if tile_at(r.scope.tiles, name) >= 0 {
    return r.with_tile(d, name, ink);
  }
  let (spent, found) = r.with_shade(d, true, name);
  if found.len() > 0 {
    return (spent, [Shading(found[0])]);
  }
  return spent.with_tile(d, name, ink);
}

// A number of pixels as an index from 0 to `n - 1`.
@inline
function within(v: f64, n: i32): i32 {
  let i = v as i32;
  if i < 0 {
    return 0;
  }
  return if i < n { i } else { n - 1 };
}

// The index `i` of a pixel in a row of `n` pixels that repeats.
@inline
function wrapped(i: i32, n: i32): i32 {
  let k = i % n;
  return if k < 0 { k + n } else { k };
}

// The parts of a paint of a tile over the mask `m` that are the same for
// each pixel. The picture has `w` pixels in a row.
struct Wash { w: i32, m: vector.Mask, clip: Clip, alpha: i32, stencil: bool, ink: Color }

// The level `under` after a paint of the level `paint`. `through` is the
// part of `under` that stays, and `part` is the part of the paint. Each
// part is from 0 to 255.
@inline
function tiled_level(under: u8, paint: i32, through: i32, part: i32): u8 {
  let v = (under as i32 * through + 127) / 255 + (paint * part + 127) / 255;
  return (if v > 255 { 255 } else { v }) as u8;
}

// `out` with a pixel of a tile over the pixel at `i`. The pixel of the
// tile has the alpha `a` and the levels `c`, which `a` multiplies
// already.
@inline
function tiled_over(own out: u8[], i: i32, c: Color, a: i32, part: i32): u8[] {
  let through = 255 - (a * part + 127) / 255;
  let (r, g, b) = (tiled_level(out[i], c.r, through, part), tiled_level(out[i + 1], c.g, through, part), tiled_level(out[i + 2], c.b, through, part));
  return out.with(i, r).with(i + 1, g).with(i + 2, b).with(i + 3, tiled_level(out[i + 3], a, through, part));
}

// The levels of the colour `c` times the alpha `a`.
@inline
function dimmed(c: Color, a: i32): Color {
  return Color { r: (c.r * a + 127) / 255, g: (c.g * a + 127) / 255, b: (c.b * a + 127) / 255, none: false };
}

// `out` with the pixel at `from` in `src` over the pixel (x, y) of the
// picture. `cover` is the part of the pixel that the mask covers.
@inline
function tiled_one(own out: u8[], k: Wash, x: i32, y: i32, src: [u8], from: i32, cover: i32): u8[] {
  let a = src[from + 3] as i32;
  if a == 0 || cover == 0 {
    return out;
  }
  let c = if k.stencil { dimmed(k.ink, a) } else { Color { r: src[from] as i32, g: src[from + 1] as i32, b: src[from + 2] as i32, none: false } };
  return tiled_over(out, 4 * (y * k.w + x), c, a, (cover * clip_at(k.clip, x, y) * k.alpha + 32512) / 65025);
}

// 8 levels `d` after a paint of the levels `s` with the alpha `a`. The
// mask covers the part `c` of each pixel.
@inline
function tiled_lanes(d: u16x8, s: u16x8, a: u16x8, c: u16x8): u16x8 {
  let half = __u16x8_splat(127);
  let through = __u16x8_splat(255) - by_255(a * c + half);
  return __u16x8_min(by_255(d * through + half) + by_255(s * c + half), __u16x8_splat(255));
}

// `out` with the four pixels at `from` in `src` over the four pixels at
// `to`. `cov` has the part of each pixel that the mask covers, from `at`.
// No clip and no alpha change that part.
function tiled_four(own out: u8[], to: i32, src: [u8], from: i32, cov: [u8], at: i32, k: Wash): u8[] {
  let c = __u8x16_swizzle(__u8x16_load_view(cov, at), __u8x16_of(0u8, 0u8, 0u8, 0u8, 1u8, 1u8, 1u8, 1u8, 2u8, 2u8, 2u8, 2u8, 3u8, 3u8, 3u8, 3u8));
  let s = __u8x16_load_view(src, from);
  let a = __u8x16_swizzle(s, __u8x16_of(3u8, 3u8, 3u8, 3u8, 7u8, 7u8, 7u8, 7u8, 11u8, 11u8, 11u8, 11u8, 15u8, 15u8, 15u8, 15u8));
  let least = __u8x16_min(a, c);
  if __u8x16_bitmask(__u8x16_ne(least, __u8x16_splat(0u8))) == 0 {
    return out;
  }
  if !k.stencil && __u8x16_bitmask(__u8x16_eq(least, __u8x16_splat(255u8))) == 65535 {
    return __u8x16_with(out, to, s);
  }
  let d = __u8x16_load_view(out, to);
  let lo = __u8x16_widen_lo(s);
  let hi = __u8x16_widen_hi(s);
  if k.stencil {
    let ink = __u16x8_of(k.ink.r, k.ink.g, k.ink.b, 255, k.ink.r, k.ink.g, k.ink.b, 255);
    lo = by_255(lo * ink + __u16x8_splat(127));
    hi = by_255(hi * ink + __u16x8_splat(127));
  }
  let first = tiled_lanes(__u8x16_widen_lo(d), lo, __u8x16_widen_lo(a), __u8x16_widen_lo(c));
  let second = tiled_lanes(__u8x16_widen_hi(d), hi, __u8x16_widen_hi(a), __u8x16_widen_hi(c));
  return __u8x16_with(out, to, __u16x8_narrow(first, second));
}

// `out` with the `n` pixels from `from` in `src` over the pixels of the
// row `row` of the mask of `k`, from the column `col`.
// fern-lint: allow cyclomatic-complexity
function tiled_span(own out: u8[], k: Wash, row: i32, col: i32, n: i32, src: [u8], from: i32): u8[] {
  let (x, y) = (k.m.left + col, k.m.top + row);
  let (to, at) = (4 * (y * k.w + x), row * k.m.width + col);
  let i = 0;
  if k.clip.all && k.alpha == 255 {
    while i + 4 <= n && at + i + 16 <= k.m.coverage.len() && from + 4 * i + 16 <= src.len() && to + 4 * i + 16 <= out.len() {
      out = tiled_four(out, to + 4 * i, src, from + 4 * i, k.m.coverage, at + i, k);
      i += 4;
    }
  }
  while i < n {
    out = tiled_one(out, k, x + i, y, src, from + 4 * i, k.m.coverage[at + i] as i32);
    i += 1;
  }
  return out;
}

// The place in the picture of `t` for each of `n` pixels of the page
// from the pixel `first`: across when `across` is true, and down if not.
// The tile has no turn. Thus the place across is the same in each row,
// and the place down is the same in each column.
function (t: Tile) places(first: i32, n: i32, across: bool): f64[] {
  let out = __alloc_f64(n);
  for k in 0..n {
    let middle = (first + k) as f64 + 0.5;
    let (u, v) = t.back.apply(middle, middle);
    let (px, py) = t.onto.apply(u - u.floor(), v - v.floor());
    out = out.with(k, if across { px } else { py });
  }
  return out;
}

// The length of the run that starts at each place of `xs`. Each place of
// a run is one pixel after the place before it, in a row of `n` pixels.
function runs_of(xs: [f64], n: i32): i32[] {
  let out = __alloc_i32(xs.len());
  let next = 0;
  for back in 0..xs.len() {
    let k = xs.len() - 1 - back;
    let follows = k + 1 < xs.len() && within(xs[k + 1], n) == within(xs[k], n) + 1;
    next = if follows { next + 1 } else { 1 };
    out = out.with(k, next);
  }
  return out;
}

// `out` with the tile `t` over the pixels of the mask of `k`. Each pixel
// of the paint is one pixel of the tile, and the tile has no turn.
function tiled_crisp(own out: u8[], k: Wash, t: Tile): u8[] {
  let xs = t.places(k.m.left, k.m.width, true);
  let ys = t.places(k.m.top, k.m.height, false);
  let runs = runs_of(xs, t.width);
  for row in 0..k.m.height {
    let base = 4 * within(ys[row], t.height) * t.width;
    let col = 0;
    while col < k.m.width {
      out = tiled_span(out, k, row, col, runs[col], t.pixels, base + 4 * within(xs[col], t.width));
      col += runs[col];
    }
  }
  return out;
}

// The places of two pixels in a row of `n` pixels that repeats: the pixel
// with the number `v` of pixels in it, and the next pixel. Also the
// weight of the second pixel from 0 to 255.
@inline
function two(v: f64, n: i32): (i32, i32, i32) {
  let first = v.floor();
  let a = wrapped(first as i32, n);
  return (a, if a + 1 < n { a + 1 } else { 0 }, ((v - first) * 256.0) as i32);
}

// The level between the levels at `a` and `b` in `p`, with the weight `w`
// for the second level.
@inline
function between(p: [u8], a: i32, b: i32, w: i32): u8 {
  return (p[a] as i32 * (256 - w) + p[b] as i32 * w + 128 >> 8) as u8;
}

// The pixels of the row `j` of `t` for each place of `xs`: each pixel is
// between two pixels of the row. The result goes to `rows` from `to`.
function (t: Tile) stretched(own rows: u8[], to: i32, j: i32, xs: [f64]): u8[] {
  let base = 4 * j * t.width;
  let p = t.pixels;
  for col in 0..xs.len() {
    let (a, b, w) = two(xs[col] - 1.0, t.width);
    let (x0, x1) = (base + 4 * a, base + 4 * b);
    let (red, green, blue, alpha) = (between(p, x0, x1, w), between(p, x0 + 1, x1 + 1, w), between(p, x0 + 2, x1 + 2, w), between(p, x0 + 3, x1 + 3, w));
    let i = to + 4 * col;
    rows = rows.with(i, red).with(i + 1, green).with(i + 2, blue).with(i + 3, alpha);
  }
  return rows;
}

// `line` with `n` bytes between the bytes of two rows of `rows`, which
// start at `a` and `b`. `w` is the weight of the second row.
function blended(own line: u8[], rows: [u8], a: i32, b: i32, w: i32, n: i32): u8[] {
  let first = __u16x8_splat(256 - w);
  let second = __u16x8_splat(w);
  let half = __u16x8_splat(128);
  let i = 0;
  while i + 16 <= n {
    let x = __u8x16_load_view(rows, a + i);
    let y = __u8x16_load_view(rows, b + i);
    let lo = __u16x8_shr(__u8x16_widen_lo(x) * first + __u8x16_widen_lo(y) * second + half, 8);
    let hi = __u16x8_shr(__u8x16_widen_hi(x) * first + __u8x16_widen_hi(y) * second + half, 8);
    line = __u8x16_with(line, i, __u16x8_narrow(lo, hi));
    i += 16;
  }
  while i < n {
    line = line.with(i, between(rows, a + i, b + i, w));
    i += 1;
  }
  return line;
}

// The rows of a tile that a paint made wider for its mask. `slots` has
// the place in `rows` of each row of the tile, or -1.
struct Stretch { rows: u8[], slots: i32[], used: i32 }

// `s` with the row `j` of `t` for each place of `xs`.
function (own s: Stretch) with_row(t: Tile, j: i32, xs: [f64]): Stretch {
  if s.slots[j] >= 0 {
    return s;
  }
  let Stretch { rows, slots, used } = s;
  return Stretch { rows: t.stretched(rows, used * 4 * xs.len(), j, xs), slots: slots.with(j, used), used: used + 1 };
}

// `out` with the smooth tile `t` over the pixels of the mask of `k`, for
// a tile with no turn. Each pixel of the paint has the mean colour of
// the part of the picture that it covers. A row of the mask uses two
// rows of the tile.
function tiled_smooth(own out: u8[], k: Wash, t: Tile): u8[] {
  let xs = t.places(k.m.left, k.m.width, true);
  let ys = t.places(k.m.top, k.m.height, false);
  let wide = 4 * k.m.width;
  let most = t.height.min(2 * k.m.height);
  let slots = __alloc_i32(t.height);
  for j in 0..t.height {
    slots = slots.with(j, -1);
  }
  let s = Stretch { rows: __alloc_u8(most * wide), slots: slots, used: 0 };
  let line = __alloc_u8(wide + 16);
  for row in 0..k.m.height {
    let (a, b, w) = two(ys[row] - 1.0, t.height);
    s = s.with_row(t, a, xs).with_row(t, b, xs);
    line = blended(line, s.rows, s.slots[a] * wide, s.slots[b] * wide, w, wide);
    out = tiled_span(out, k, row, 0, k.m.width, line, 0);
  }
  return out;
}

// A number of pixels as a count of the parts of a pixel, in a row of
// `limit` parts that repeats. A pixel has 65536 parts.
function sixteenths(v: f64, limit: i64): i64 {
  let whole = limit as f64 / 65536.0;
  let parts = ((v - (v / whole).floor() * whole) * 65536.0) as i64;
  return if parts < 0i64 { 0i64 } else { parts.min(limit - 1i64) };
}

// `v` in a row of `limit` parts that repeats. `v` is from 0 to before
// two times `limit`.
@inline
function lapped(v: i64, limit: i64): i64 {
  return if v >= limit { v - limit } else { v };
}

// `out` with the tile `t` over the pixels of the mask of `k`, for a tile
// with a turn. Each pixel of the paint is the pixel of the tile that is
// nearest to its middle. The place in the tile changes by the same parts
// for each pixel of a row.
function tiled_turned(own out: u8[], k: Wash, t: Tile): u8[] {
  let to = t.back.then(t.onto);
  let (wide, tall) = (t.width as i64 * 65536i64, t.height as i64 * 65536i64);
  let (dx, dy) = (sixteenths(to.a, wide), sixteenths(to.b, tall));
  let line = __alloc_u8(4 * k.m.width + 16);
  let p = t.pixels;
  for row in 0..k.m.height {
    let (u, v) = t.back.apply(k.m.left as f64 + 0.5, (k.m.top + row) as f64 + 0.5);
    let (px, py) = t.onto.apply(u - u.floor(), v - v.floor());
    let (x, y) = (sixteenths(px - 0.5, wide), sixteenths(py - 0.5, tall));
    for col in 0..k.m.width {
      let from = 4 * ((y >> 16i64) as i32 * t.width + (x >> 16i64) as i32);
      let (red, green, blue, alpha) = (p[from], p[from + 1], p[from + 2], p[from + 3]);
      line = line.with(4 * col, red).with(4 * col + 1, green).with(4 * col + 2, blue).with(4 * col + 3, alpha);
      x = lapped(x + dx, wide);
      y = lapped(y + dy, tall);
    }
    out = tiled_span(out, k, row, 0, k.m.width, line, 0);
  }
  return out;
}

// The count of the costs of its mask that the paint of the tile `t`
// uses.
function tile_costs(t: Tile, upright: bool): i64 {
  if !upright {
    return 4i64;
  }
  return if t.smooth { 2i64 } else { 1i64 };
}

// `r` after a paint of the tile `t` over the mask `m` with the alpha
// `alpha`.
function (own r: Run) tiled(m: vector.Mask, t: Tile, alpha: i32): Run {
  let upright = t.back.b == 0.0 && t.back.c == 0.0 || t.back.a == 0.0 && t.back.d == 0.0;
  let cost = cost_of(m) * tile_costs(t, upright);
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let k = Wash { w: w, m: m, clip: g.clip, alpha: alpha, stencil: t.stencil, ink: t.ink };
  let next = if !upright { tiled_turned(out, k, t) } else { if t.smooth { tiled_smooth(out, k, t) } else { tiled_crisp(out, k, t) } };
  return Run { out: next, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget - cost, text: text, line: line, letters: letters, known: known, layers: layers, layer: layer.with_mask(m) };
}

// `r` after a paint of the pattern `p` over the mask `m` with the alpha
// `alpha`.
function (own r: Run) with_pattern(m: vector.Mask, p: Pattern, alpha: i32): Run {
  match p {
    Shading(s) => {
      return r.shaded(m, s, alpha);
    },
    Tiles(t) => {
      return r.tiled(m, t, alpha);
    }
  }
}
```

### Glyph procedures

A glyph of a Type 3 font is a content stream: a *glyph procedure*. A procedure that starts with `d1` gives only a shape, and the text gives the colour. A procedure that starts with `d0` has its own colours.

Most procedures give a shape with one fill of a path, or with one stencil. The module reads such a procedure one time and keeps the shape as an outline. The glyph then paints as a glyph of each other font does, and it has masks. The outline of a stencil has a rectangle for each run of its samples that paint.

The module paints each other procedure from its content each time the text shows the glyph.

```fern
<<glyph procedures>>=
// What the module knows of a glyph of a Type 3 font: nothing, an outline,
// or that it paints the glyph from its content.
const UNREAD: i32 = 0;

const OUTLINE: i32 = 1;

const CONTENT: i32 = 2;

// The most samples of a stencil that becomes an outline.
const STENCIL: i32 = 16384;

// A glyph procedure while the module reads it as an outline. `path` has
// the shape in the units of the glyph. `m` takes the units of the content
// to the units of the glyph, and `saved` has the matrices that `q` saved.
// `paints` is the count of the paints. `plain` is false after an operator
// that an outline cannot have.
struct Sketch { path: vector.Path, trace: Trace, m: vector.Matrix, saved: vector.Matrix[], paints: i32, plain: bool, cost: i64 }

// `cell` with a rectangle for each run of the samples that paint in the
// row `y` of the stencil `s`.
function row_runs(own cell: vector.Path, s: Samples, y: i32): vector.Path {
  let start = -1;
  for x in 0..s.width + 1 {
    let on = x < s.width && s.alpha[y * s.width + x] != 0u8;
    if on && start < 0 {
      start = x;
    }
    if !on && start >= 0 {
      cell = cell.rect(start as f64, y as f64, (x - start) as f64, 1.0);
      start = -1;
    }
  }
  return cell;
}

// `path` with the samples of the stencil `s` that paint. `m` takes the
// unit square of the image to the units of the glyph.
function stencil_path(own path: vector.Path, s: Samples, m: vector.Matrix): vector.Path {
  let cell = vector.path();
  for y in 0..s.height {
    cell = row_runs(cell, s, y);
  }
  let unit = vector.Matrix { a: 1.0 / (s.width as f64), b: 0.0, c: 0.0, d: -1.0 / (s.height as f64), e: 0.0, f: 1.0 };
  return path.with_path(cell, unit.then(m));
}

// `s` after the inline image of `op`. Only a small stencil is a part of
// an outline. An image that the module does not read has no samples.
function (own s: Sketch) with_stencil(d: read.Document, op: read.Operation, budget: i64): Sketch {
  let Sketch { path, trace, m, saved, paints, plain, cost } = s;
  let pdf.Text(bytes) = op.operands[1] else {
    return Sketch { path: path, trace: trace, m: m, saved: saved, paints: paints, plain: false, cost: cost };
  };
  let (image, more) = inline_of(d, op.operands[0], bytes, pdf.Null, budget - cost);
  let is_small = image.parts == 0 && image.alpha.len() <= STENCIL;
  let next = if is_small { stencil_path(path, image, m) } else { path };
  return Sketch { path: next, trace: trace, m: m, saved: saved, paints: paints + 1, plain: plain && is_small, cost: cost + more + image.alpha.len() as i64 };
}

// `s` after an operator that ends a path. Only a fill with the non-zero
// rule is a part of an outline.
function (own s: Sketch) ended(name: string): Sketch {
  let Sketch { path, trace, m, saved, paints, plain, cost } = s;
  let is_fill = name == "f" || name == "F";
  let is_plain = plain && (is_fill || name == "n");
  let next = if is_fill { path.with_path(trace.path, m) } else { path };
  return Sketch { path: next, trace: no_trace(), m: m, saved: saved, paints: if is_fill { paints + 1 } else { paints }, plain: is_plain, cost: cost };
}

// `s` after `q`, `Q` or `cm`. An outline cannot have a `Q` with no `q`,
// and it cannot have a `cm` in a path.
function (own s: Sketch) moved(op: read.Operation): Sketch {
  let Sketch { path, trace, m, saved, paints, plain, cost } = s;
  if op.operator == "q" {
    return Sketch { path: path, trace: trace, m: m, saved: saved.append(m), paints: paints, plain: plain, cost: cost };
  }
  if op.operator == "cm" {
    let (six, _) = numbers(op);
    return Sketch { path: path, trace: trace, m: matrix_of(six).then(m), saved: saved, paints: paints, plain: plain && trace.path.verbs.len() == 0, cost: cost };
  }
  let n = saved.len();
  if n == 0 {
    return Sketch { path: path, trace: trace, m: m, saved: saved, paints: paints, plain: false, cost: cost };
  }
  let before: vector.Matrix[] = [];
  return Sketch { path: path, trace: trace, m: saved[n - 1], saved: before.concat(saved[0:n - 1]), paints: paints, plain: plain, cost: cost };
}

// `s` after the operation `op` of a glyph procedure. The colour operators
// do nothing in a procedure that starts with `d1`.
function (own s: Sketch) sketched(d: read.Document, op: read.Operation, budget: i64): Sketch {
  let name = op.operator;
  if makes_path(name) {
    let Sketch { path, trace, m, saved, paints, plain, cost } = s;
    return Sketch { path: path, trace: trace.traced(op), m: m, saved: saved, paints: paints, plain: plain, cost: cost + EDGE };
  }
  if ends_path(name) {
    return s.ended(name);
  }
  if name == "q" || name == "Q" || name == "cm" {
    return s.moved(op);
  }
  if name == "BI" {
    return s.with_stencil(d, op, budget);
  }
  if name == "d1" || sets_color(name) {
    return s;
  }
  return Sketch { ...s, plain: false };
}

// The outline of the glyph procedure with the content `content`, in the
// units of the glyph, and the cost of the read. The result is `None` for
// a procedure that is not one fill or one stencil after `d1`. It is also
// `None` when the cost is more than `budget`.
function outline_of(d: read.Document, content: [u8], budget: i64): (Option[vector.Path], i64) {
  let s = Sketch { path: vector.path(), trace: no_trace(), m: vector.identity(), saved: [], paints: 0, plain: true, cost: content.len() as i64 };
  let at = 0;
  let is_first = true;
  while s.plain && s.cost <= budget {
    let Some(before) = read.operation_at(content, at) else {
      break;
    };
    at = before.next;
    let op = trimmed(before);
    if is_first && op.operator != "d1" {
      return (None, s.cost);
    }
    is_first = false;
    if op.operands.len() >= needs(op.operator) {
      s = s.sketched(d, op, budget);
    }
  }
  if s.plain && s.paints <= 1 && s.cost <= budget {
    return (Some(s.path), s.cost);
  }
  return (None, s.cost);
}

// The kind and the outline of the glyph procedure `number`, and the cost
// of the read. `matrix` takes the units of the glyph to the units of the
// text.
function glyph_shape(d: read.Document, number: i32, matrix: vector.Matrix, budget: i64): (i32, vector.Path, i64) {
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  let Ok(data) = stream else {
    return (CONTENT, vector.path(), cost);
  };
  if data.codec != "" {
    return (CONTENT, vector.path(), cost);
  }
  let (found, more) = outline_of(d, data.bytes, budget - cost);
  if let Some(path) = found {
    return (OUTLINE, path.transformed(matrix), cost + more);
  }
  return (CONTENT, vector.path(), cost + more);
}

// The glyphs of the kind `UNREAD` that `items` show in the font `c`,
// which has the glyphs `p`.
function unread(c: Face, p: Procedures, items: [pdf.Object]): i32[] {
  let out: i32[] = [];
  for item in items {
    if let pdf.Text(b) = item {
      for code in b {
        let g = c.glyph(1, code as i64);
        if g > 0 && p.kinds[g] == UNREAD && !out.contains(g) {
          out = out.append(g);
        }
      }
    }
  }
  return out;
}

// `r` after it reads the glyphs that `items` show in the Type 3 font at
// `face`. A glyph stays `UNREAD` when the budget does not have its read.
function (own r: Run) with_shapes(d: read.Document, face: i32, items: [pdf.Object]): Run {
  let c = r.known.faces[face];
  let Drawn(p) = c.program else {
    return r;
  };
  let missing = unread(c, p, items);
  if missing.len() == 0 {
    return r;
  }
  let Procedures { procs, kinds, outlines, contents, matrix, resources } = p;
  let budget = r.budget;
  for g in missing {
    if budget < 0i64 {
      break;
    }
    let (kind, path, cost) = glyph_shape(d, procs[g], matrix, budget);
    budget -= cost;
    if budget >= 0i64 {
      kinds = kinds.with(g, kind);
      outlines = outlines.with(g, path);
      contents = if kind == CONTENT { contents + 1 } else { contents };
    }
  }
  let program = Drawn(Procedures { procs: procs, kinds: kinds, outlines: outlines, contents: contents, matrix: matrix, resources: resources });
  let faces = r.known.faces.with(face, Face { ...c, program: program });
  return Run { ...r, budget: budget, known: Known { ...r.known, faces: faces } };
}

// Whether one of the forms `forms` is a glyph procedure of `procs`.
function shows_itself(forms: [i32], procs: [i32]): bool {
  for inside in forms {
    for number in procs {
      if number == inside {
        return true;
      }
    }
  }
  return false;
}

// `r` after the content of the glyph procedure `number`. `m` takes the
// units of the glyph to pixels, and `scope` has the resources of the
// font. A stroke of the glyph starts with the
// colour of a fill. A procedure that starts with `d1` has the colour of
// the text: its colour operators do nothing. The procedure cannot change
// the text matrix of the content that shows it.
function (own r: Run) glyphed(d: read.Document, number: i32, m: vector.Matrix, scope: Scope): Run {
  if r.forms.len() >= FORMS {
    return r;
  }
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  let spent = Run { ...r, budget: r.budget - cost };
  let Ok(data) = stream else {
    return spent;
  };
  if data.codec != "" {
    return spent;
  }
  let (g, trace, outer, depth, floor) = (spent.g, spent.trace, spent.scope, spent.depth, spent.floor);
  let (text, line, letters) = (spent.text, spent.line, spent.letters);
  let fixed = g.fixed;
  if let Some(op) = read.operation_at(data.bytes, 0) {
    fixed = fixed || op.operator == "d1";
  }
  let forms = spent.forms.append(number);
  let inside = Graphics { ...g, matrix: m, fixed: fixed, stroke: g.fill, stroke_space: g.fill_space, stroke_pattern: g.fill_pattern, stroke_alpha: g.fill_alpha };
  let start = Run { ...spent, g: inside, floor: depth, trace: no_trace(), scope: Scope { ...scope, base: m }, forms: forms };
  let done = interpreted(d, start, data.bytes);
  let before: i32[] = [];
  return Run { ...done, g: g, depth: depth, floor: floor, trace: trace, scope: outer, forms: before.concat(done.forms[0:done.forms.len() - 1]), text: text, line: line, letters: letters };
}

// `r` after the code `code` of the font `c`, whose glyph is of the kind
// `CONTENT`. The glyph uses 1 of the budget, and the cost of its content.
function (own r: Run) content_glyph(d: read.Document, c: Face, p: Procedures, scope: Scope, t: Style, code: i32): Run {
  if t.mode != 3 && r.budget >= 0i64 {
    let m = p.matrix.then(shape_of(t, 1, FLAT)).then(r.text).then(r.g.matrix);
    r = r.glyphed(d, p.procs[c.glyph(1, code as i64)], m, scope);
  }
  let word = if code == 32 { t.word } else { 0.0 };
  return Run { ...r, text: advance_of(c, t, c.font.width(code), FLAT, word).then(r.text), budget: r.budget - 1i64 };
}

// The string of the bytes of `b` from `from` to `to`.
function part_of(b: [u8], from: i32, to: i32): pdf.Object {
  let out: u8[] = [];
  return pdf.Text(out.concat(b[from:to]));
}

// `r` after the string `b` in the font `c`, which has glyphs of the kind
// `CONTENT`.
function (own r: Run) mixed(d: read.Document, c: Face, p: Procedures, scope: Scope, t: Style, b: [u8]): Run {
  let from = 0;
  for k in 0..b.len() {
    let g = c.glyph(1, b[k] as i64);
    if g > 0 && p.kinds[g] == CONTENT {
      r = r.styled([part_of(b, from, k)], t);
      r = r.content_glyph(d, c, p, scope, t, b[k] as i32);
      from = k + 1;
    }
  }
  return r.styled([part_of(b, from, b.len())], t);
}

// `r` after it shows `items` in a Type 3 font. Each text render mode
// other than 3 paints the glyphs as their procedures give them. Text in
// a glyph of its own font paints nothing. A font with no resources has
// those of the content.
function (own r: Run) drawn_text(d: read.Document, items: [pdf.Object]): Run {
  let face = r.g.style.face;
  r = r.with_shapes(d, face, items);
  let c = r.known.faces[face];
  let Drawn(p) = c.program else {
    return r;
  };
  let is_hidden = r.g.style.mode == 3 || shows_itself(r.forms, p.procs);
  let t = Style { ...r.g.style, mode: if is_hidden { 3 } else { 0 } };
  if p.contents == 0 {
    return r.styled(items, t);
  }
  let resources = r.scope.resources;
  if let pdf.Dict(_) = p.resources {
    resources = p.resources;
  }
  let (scope, cost) = scope_of(d, resources, vector.identity());
  r = Run { ...r, budget: r.budget - cost };
  for item in items {
    if let pdf.Text(b) = item {
      r = r.mixed(d, c, p, scope, t, b);
    } else {
      r = r.styled([item], t);
    }
  }
  return r;
}
```

### Content

`interpreted` reads the operations of a content stream. The first byte of an operator tells which part of the module has the operator, and each part then looks at the full name.

A form is a content stream with its own resources. `formed` paints a form with the graphics state of the content that paints it, and then gives that state back. The form cannot change the saved states of that content.

```fern
<<content>>=
// The most graphics states that `q` saves.
const SAVED: i32 = 256;

// The most forms in a form.
const FORMS: i32 = 16;

// The part of the budget that each `Do` uses, with the size of its
// object.
const PAINT: i64 = 1024i64;

// The numbers of the operands of `op`, and true when an operand is a
// name.
function numbers(op: read.Operation): (f64[], bool) {
  let out: f64[] = [];
  let named = false;
  for o in op.operands {
    if let pdf.Name(_) = o {
      named = true;
    } else {
      out = out.append(read.real(o));
    }
  }
  return (out, named);
}

// `g` with the fill colour or the stroke colour `c` in the space `s`.
function (g: Graphics) colored(stroke: bool, s: Space, c: Color): Graphics {
  if stroke {
    return Graphics { ...g, stroke_space: s, stroke: c, stroke_pattern: [] };
  }
  return Graphics { ...g, fill_space: s, fill: c, fill_pattern: [] };
}

// The operators that set the numbers of a colour in the current space.
const NUMBERS: string[] = ["sc", "scn", "SC", "SCN"];

// The kind of the space that a colour operator names, or `UNKNOWN`.
function kind_of(name: string): i32 {
  if name == "g" || name == "G" {
    return GRAY;
  }
  if name == "rg" || name == "RG" {
    return RGB;
  }
  return if name == "k" || name == "K" { CMYK } else { UNKNOWN };
}

// `r` with the space that the content names `name` as the space of a
// fill, or of a stroke for `stroke`. The scope keeps the space, thus the
// module reads the profile of a space one time for each scope.
function (own r: Run) in_space(d: read.Document, stroke: bool, name: string): Run {
  for k in r.scope.chosen {
    if k.name == name {
      return Run { ...r, g: r.g.colored(stroke, k.space, first_in(k.space)), budget: r.budget - 1i64 };
    }
  }
  let (s, cost) = space_named(d, r.scope.spaces, name);
  let old = r.scope.chosen;
  let chosen: Chosen[] = [];
  chosen = chosen.concat(old[if old.len() < KEPT { 0 } else { 1 }:old.len()]).append(Chosen { name: name, space: s });
  return Run { ...r, g: r.g.colored(stroke, s, first_in(s)), scope: Scope { ...r.scope, chosen: chosen }, budget: r.budget - cost };
}

// `r` after the colour operator `op`. An operator with a capital letter
// first sets the colour of a stroke.
function (own r: Run) tinted(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  let stroke = name.as_bytes()[0] < 97u8;
  let (n, named) = numbers(op);
  let kind = kind_of(name);
  if r.g.fixed {
    return r;
  }
  if kind != UNKNOWN {
    return Run { ...r, g: r.g.colored(stroke, plain(kind), device(kind, n)) };
  }
  if name == "cs" || name == "CS" {
    return r.in_space(d, stroke, read.name_of(op.operands[0]));
  }
  if NUMBERS.contains(name) {
    if named {
      return r.patterned(d, stroke, read.name_of(op.operands[op.operands.len() - 1]), n);
    }
    let s = if stroke { r.g.stroke_space } else { r.g.fill_space };
    return Run { ...r, g: r.g.colored(stroke, s, color_in(s, n)) };
  }
  return r;
}

// The matrix of the six numbers `n`, or the unit matrix.
function matrix_of(n: f64[]): vector.Matrix {
  if n.len() != 6 {
    return vector.identity();
  }
  return vector.Matrix { a: n[0], b: n[1], c: n[2], d: n[3], e: n[4], f: n[5] };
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

// The path of the rectangle of the four numbers `n`, or `None` for a
// different count.
function box_of(n: f64[]): Option[vector.Path] {
  if n.len() != 4 {
    return None;
  }
  return Some(vector.path().rect(n[0], n[1], n[2] - n[0], n[3] - n[1]));
}

// The matrix, the resources and the box of the form `dict`, and the cost
// of the read.
struct Form { matrix: vector.Matrix, scope: Scope, box: Option[vector.Path], cost: i64 }

function form_of(d: read.Document, dict: pdf.Object, outer: pdf.Object): Form {
  let (matrix, first) = d.get_with_cost(dict, "Matrix");
  let (six, second) = numbers_of(d, matrix);
  let (box, third) = d.get_with_cost(dict, "BBox");
  let (four, fourth) = numbers_of(d, box);
  let (resources, fifth) = resources_of(d, dict, outer);
  let (scope, sixth) = scope_of(d, resources, vector.identity());
  return Form { matrix: matrix_of(six), scope: scope, box: box_of(four), cost: first + second + third + fourth + fifth + sixth };
}

// `r` after the content of the form `number`, which has the dictionary
// `dict`. An object that is not a stream paints nothing.
function (own r: Run) formed(d: read.Document, number: i32, dict: pdf.Object): Run {
  let (stream, cost) = d.stream_with_cost(number, d.limit);
  let spent = Run { ...r, budget: r.budget - cost };
  let Ok(data) = stream else {
    return spent;
  };
  if data.codec != "" {
    return spent;
  }
  let (g, trace, outer, depth, floor) = (spent.g, spent.trace, spent.scope, spent.depth, spent.floor);
  let form = form_of(d, dict, outer.resources);
  let m = form.matrix.then(g.matrix);
  let forms = spent.forms.append(number);
  let start = Run { ...spent, g: Graphics { ...g, matrix: m }, floor: depth, trace: no_trace(), scope: Scope { ...form.scope, base: m }, forms: forms, budget: spent.budget - form.cost };
  if let Some(box) = form.box {
    start = start.clipped(box.transformed(m), vector.NonZero);
  }
  let done = start.grouped(d, dict, data.bytes);
  let before: i32[] = [];
  return Run { ...done, g: g, depth: depth, floor: floor, trace: trace, scope: outer, forms: before.concat(done.forms[0:done.forms.len() - 1]) };
}

// `r` after a paint of the image `number` with a blend mode that is not
// `Normal`.
function (own r: Run) blended_image(d: read.Document, number: i32, dict: pdf.Object): Run {
  let mode = r.g.blend;
  let (page, under, top) = r.lifted();
  return top.with_image(d, number, dict).settled(page, under, mode, 255, no_clip());
}

// The state of a run before the content of a group, without its pixels
// and its path.
struct Start { g: Graphics, saved: Graphics[], depth: i32, floor: i32, scope: Scope, forms: i32[], text: vector.Matrix, line: vector.Matrix, letters: vector.Path }

// `r` with its layer over the pixels `page`, as `settled` gives it, for
// the layer of a group that is not isolated. A paint in the group had a
// blend mode, and such a paint uses the pixels below the group. The
// content `content` of the group thus paints a second time, on `page`.
// `start` has the state of `r` before the content, which starts with no
// path.
function (own r: Run) settled_on_backdrop(d: read.Document, content: [u8], own page: u8[], own under: Under, own start: Start, knocks: bool, mode: i32, alpha: i32, values: Clip): Run {
  let Run { out: group, w, h, g, saved: _, depth: _, floor: _, trace: _, scope: _, forms: _, budget, text: _, line: _, letters: _, known, layers, layer } = r;
  let Start { g: inside, saved: stack, depth: deep, floor: low, scope: names, forms: outer, text: place, line: row, letters: glyphs } = start;
  let Layer { spare: deeper, mark: painted_in, paper: _, blends: _, knock: _ } = layer;
  let Under { mark: before, paper, blends: _, knock: outside } = under;
  let kept = overlap(region_of(inside.clip, w, h), vector.Region { left: 0, top: 0, width: w, height: h });
  let area = kept.width as i64 * (kept.height as i64);
  let back = pixels_in(page, w, kept);
  let knock = if knocks { Knock { on: true, box: kept, base: back, canvas: [] } } else { no_knock() };
  let on_page = Layer { spare: deeper, mark: no_mark(), paper: paper, blends: true, knock: knock };
  let again = Run {
    out: page,
    w: w,
    h: h,
    g: inside,
    saved: stack,
    depth: deep,
    floor: low,
    trace: no_trace(),
    scope: names,
    forms: outer,
    budget: budget - area / 8i64 - 1i64,
    text: place,
    line: row,
    letters: glyphs,
    known: known,
    layers: layers,
    layer: on_page,
  };
  let second = interpreted(d, again, content);
  let Run { out: painted, w: _, h: _, g: _, saved, depth, floor, trace, scope, forms, budget: left, text, line, letters, known: fonts, layers: shown, layer: _ } = second;
  let full = pixels_in(painted, w, kept);
  let whole = painted_in.region(w, h);
  let box = overlap(whole, kept);
  let next = backed(put_back(painted, w, kept, back), group, full, w, kept, box, mode, alpha, values, paper);
  let both = Layer { spare: cleared(group, w, whole), mark: before.with(box.left, box.top, box.width, box.height), paper: paper, blends: true, knock: outside };
  let cost = box.width as i64 * (box.height as i64);
  return Run { out: next, w: w, h: h, g: Graphics { ...g, blend: mode }, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: left - cost, text: text, line: line, letters: letters, known: fonts, layers: shown, layer: both };
}

const STATES: i32 = 1;

const OBJECTS: i32 = 2;

const FONTS: i32 = 4;

// The kind of the resources of the operator with the bytes `a` and `b`, or
// 0 for each operator that uses none of the three kinds.
@inline
function kind_of_pair(a: u8, b: u8): i32 {
  if a == 103u8 && b == 115u8 {
    return STATES;
  }
  if a == 68u8 && b == 111u8 {
    return OBJECTS;
  }
  return if a == 84u8 && b == 102u8 { FONTS } else { 0 };
}

// Whether the two bytes of `content` at `i` have no regular character
// before them and after them.
function is_word(content: [u8], i: i32): bool {
  return (i == 0 || !read.is_regular(content[i - 1])) && (i + 2 == content.len() || !read.is_regular(content[i + 2]));
}

// The resources that the operators of `content` use, of those that can
// give a blend mode to a paint: the sum of `STATES` for `gs`, `OBJECTS`
// for `Do` and `FONTS` for `Tf`.
function used_in(content: [u8]): i32 {
  let found = 0;
  for i in 0..content.len() - 1 {
    let kind = kind_of_pair(content[i], content[i + 1]);
    if kind != 0 && is_word(content, i) {
      found |= kind;
    }
  }
  return found;
}

// Whether the graphics state dictionary `state` has a blend mode other
// than `Normal`, and the cost of the read.
function state_blends(d: read.Document, state: pdf.Object): (bool, i64) {
  let pdf.Dict(entries) = state else {
    return (false, 0i64);
  };
  let cost = entries.len() as i64;
  for e in entries {
    if e.key == "BM" {
      let (value, read_cost) = d.resolved_with_cost(e.value);
      let (mode, more) = mode_of(d, value);
      cost += read_cost + more;
      if mode != 0 {
        return (true, cost);
      }
    }
  }
  return (false, cost);
}

// The most entries of a dictionary of resources that `blend_in` reads.
const WALKED: i32 = 32;

// Whether an entry of the dictionary `dict` of resources can give a
// blend mode to a paint, and the cost of the read. Such an entry is a
// graphics state with a blend mode other than `Normal`, a form, or a
// Type 3 font. `kind` is `STATES`, `OBJECTS` or `FONTS`. A dictionary
// with more than `WALKED` entries has the answer true.
function blend_in(d: read.Document, dict: pdf.Object, kind: i32): (bool, i64) {
  let pdf.Dict(entries) = dict else {
    return (false, 0i64);
  };
  if entries.len() > WALKED {
    return (true, 0i64);
  }
  let cost = entries.len() as i64;
  for e in entries {
    let (value, more) = d.resolved_with_cost(e.value);
    cost += more;
    if kind == STATES {
      let (blends, third) = state_blends(d, value);
      cost += third;
      if blends {
        return (true, cost);
      }
    } else if read.name_of(read.get(value, "Subtype")) == (if kind == OBJECTS { "Form" } else { "Type3" }) {
      return (true, cost);
    }
  }
  return (false, cost);
}

// Whether a paint of the content `content` can have a blend mode other
// than `Normal`, and the cost of the answer. The content starts with the
// mode `Normal`, and `scope` has its resources. A form and a Type 3 font
// have content of their own, and the answer is true for them.
function can_blend(d: read.Document, scope: Scope, content: [u8]): (bool, i64) {
  let used = used_in(content);
  let cost = content.len() as i64;
  let dicts = [scope.states, scope.objects, scope.fonts];
  let kinds = [STATES, OBJECTS, FONTS];
  for k in 0..3 {
    if (used & kinds[k]) != 0 {
      let (found, more) = blend_in(d, dicts[k], kinds[k]);
      cost += more;
      if found {
        return (true, cost);
      }
    }
  }
  return (false, cost);
}

// An element of a knockout group: the operator of a paint, an image with
// its object number, or a group with its content.
enum Element { Act(read.Operation), Image(i32, pdf.Object), Group(pdf.Object, u8[]) }

// `r` after a paint of the element `e` over the pixels of `r`.
function (own r: Run) with_element(d: read.Document, e: Element): Run {
  match e {
    Act(op) => {
      return if r.g.blend != 0 { r.blended(d, op) } else { r.acted(d, op) };
    },
    Image(number, dict) => {
      return if r.g.blend != 0 { r.blended_image(d, number, dict) } else { r.with_image(d, number, dict) };
    },
    Group(dict, content) => {
      return r.grouped(d, dict, content);
    }
  }
}

// Whether each paint in the graphics state `g` hides the pixels below it.
function (g: Graphics) is_opaque(): bool {
  return g.blend == 0 && g.fill_alpha == 255 && g.stroke_alpha == 255 && g.veil.len() == 0;
}

// Whether the paint operator `name` hides the pixels below its shape. In
// a knockout group, such a paint has the result of a usual paint.
function (r: Run) plain_paint(name: string): bool {
  if !r.g.is_opaque() || r.g.fill_pattern.len() + r.g.stroke_pattern.len() != 0 {
    return false;
  }
  if SHOWS.contains(name) {
    if let Drawn(_) = r.known.faces[r.g.style.face].program {
      return false;
    }
  }
  return true;
}

// `r` after the content `content` of a knockout group that is not
// isolated, directly on the pixels of `r`.
function (own r: Run) knocking(d: read.Document, content: [u8]): Run {
  let whole = vector.Region { left: 0, top: 0, width: r.w, height: r.h };
  let box = overlap(region_of(r.g.clip, r.w, r.h), whole);
  let area = box.width as i64 * (box.height as i64);
  let knock = Knock { on: true, box: box, base: pixels_in(r.out, r.w, box), canvas: [] };
  let start = Run { ...r, layer: r.layer.with_knock(knock), budget: r.budget - area / 16i64 - 1i64 };
  let done = interpreted(d, start, content);
  return Run { ...done, layer: done.layer.with_knock(no_knock()) };
}

// A canvas with the pixels of `base` in `box`.
function canvas_of(base: [u8], w: i32, h: i32, box: vector.Region): u8[] {
  let out = __alloc_u8(4 * w * h);
  return if base.len() == 0 { out } else { put_back(out, w, box, base) };
}

// `out` with an element of a knockout group, in the rectangle `area`.
// `painted` has the element over the pixels below the group, `base` has
// those pixels in the rectangle `box`, and the alpha of `shape` is the
// shape of the element. The element replaces the paint that is in its
// shape.
function replaced(own out: u8[], painted: [u8], shape: [u8], base: [u8], w: i32, box: vector.Region, area: vector.Region): u8[] {
  for y in area.top..area.top + area.height {
    for x in area.left..area.left + area.width {
      let i = 4 * (y * w + x);
      let rest = 255 - shape[i + 3] as i32;
      let j = 4 * ((y - box.top) * box.width + x - box.left);
      for k in 0..4 {
        let below = if base.len() == 0 { 0 } else { base[j + k] as i32 };
        let stays = (rest * (out[i + k] as i32 - below + 255) + 127) / 255 - rest;
        out = out.with(i + k, (painted[i + k] as i32 + stays).clamp(0, 255) as u8);
      }
    }
  }
  return out;
}

// `r` after the element `e` of a knockout group. The element paints two
// times: one time to give its shape, and one time over the pixels below
// the group.
function (own r: Run) knocked(d: read.Document, e: Element): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let Layer { spare, mark, paper, blends, knock } = layer;
  let Knock { on: _, box, base, canvas: old } = knock;
  let made = old.len() == 0;
  let canvas = if made { canvas_of(base, w, h, box) } else { old };
  let blank = if spare.len() == 4 * w * h { spare } else { __alloc_u8(4 * w * h) };
  let start = if made { (w * h / 8 + 1) as i64 } else { 0i64 };
  let bare = g.unveiled();
  let outline = Run {
    out: blank,
    w: w,
    h: h,
    g: Graphics { ...bare, solid: true, fill_alpha: 255, stroke_alpha: 255, blend: 0 },
    saved: saved,
    depth: depth,
    floor: floor,
    trace: Trace { path: vector.path().with_path(trace.path, vector.identity()), x: trace.x, y: trace.y, sx: trace.sx, sy: trace.sy, clip: 0 },
    scope: scope,
    forms: forms,
    budget: budget - start,
    text: text,
    line: line,
    letters: vector.path(),
    known: known,
    layers: layers,
    layer: no_layer(),
  };
  let Run { out: shape, w: _, h: _, g: _, saved: _, depth: _, floor: _, trace: _, scope: _, forms: _, budget: left, text: _, line: _, letters: _, known: fonts, layers: shown, layer: first } = outline.with_element(d, e);
  let over = Layer { ...no_layer(), paper: paper };
  let second = Run { out: canvas, w: w, h: h, g: g, saved: saved, depth: depth, floor: floor, trace: trace, scope: scope, forms: forms, budget: left, text: text, line: line, letters: letters, known: fonts, layers: shown, layer: over }.with_element(d, e);
  let Run { out: painted, w: _, h: _, g: after, saved: stack, depth: deep, floor: low, trace: path, scope: names, forms: outer, budget: rest, text: place, line: row, letters: glyphs, known: faces, layers: seen, layer: top } = second;
  let area = overlap(first.mark.region(w, h), box);
  let next = replaced(out, painted, shape, base, w, box, area);
  let touched = overlap(top.mark.region(w, h), box);
  let clean = restored(painted, base, w, box, touched);
  let both = Layer { spare: cleared(shape, w, first.mark.region(w, h)), mark: mark.with(area.left, area.top, area.width, area.height), paper: paper, blends: blends || top.blends || g.blend != 0, knock: Knock { on: true, box: box, base: base, canvas: clean } };
  let cost = 2i64 * (area.width as i64) * (area.height as i64);
  return Run { out: next, w: w, h: h, g: after, saved: stack, depth: deep, floor: low, trace: path, scope: names, forms: outer, budget: rest - cost, text: place, line: row, letters: glyphs, known: faces, layers: seen, layer: both };
}

// `canvas` with the pixels of `base` in the rectangle `area` again.
// `base` has the pixels of the rectangle `box`.
function restored(own canvas: u8[], base: [u8], w: i32, box: vector.Region, area: vector.Region): u8[] {
  if base.len() == 0 {
    return cleared(canvas, w, area);
  }
  for y in area.top..area.top + area.height {
    let from = 4 * ((y - box.top) * box.width + area.left - box.left);
    let to = 4 * (y * w + area.left);
    for k in 0..4 * area.width {
      canvas = canvas.with(to + k, base[from + k]);
    }
  }
  return canvas;
}

// `r` after the content `content` of a transparency group, which paints
// in a layer. The group is isolated when `isolated` is true, and it is a
// knockout group when `knocks` is true.
function (own r: Run) layered(d: read.Document, content: u8[], isolated: bool, knocks: bool): Run {
  let (mode, alpha, veil) = (r.g.blend, r.g.fill_alpha, r.g.veil);
  let values = if veil.len() == 0 { no_clip() } else { veil[0].values };
  let (page, under, top) = r.lifted();
  let bare = top.g.unveiled();
  let g = Graphics { ...bare, fill_alpha: 255, stroke_alpha: 255 };
  let (saved, depth, floor) = (top.saved, top.depth, top.floor);
  let (scope, forms, text, line) = (top.scope, top.forms, top.text, top.line);
  let letters = vector.path().with_path(top.letters, vector.identity());
  let whole = vector.Region { left: 0, top: 0, width: top.w, height: top.h };
  let layer = Layer { ...no_layer(), knock: Knock { ...no_knock(), on: knocks, box: overlap(region_of(g.clip, top.w, top.h), whole) } };
  let done = interpreted(d, Run { ...top, g: g, layer: layer }, content);
  if isolated || !done.layer.blends {
    return done.settled(page, under, mode, alpha, values);
  }
  let start = Start { g: g, saved: saved, depth: depth, floor: floor, scope: scope, forms: forms, text: text, line: line, letters: letters };
  return done.settled_on_backdrop(d, content, page, under, start, knocks, mode, alpha, values);
}

// `r` after the content `content` of a form with the dictionary `dict`.
// The content of a transparency group starts with no alpha, with the
// blend mode `Normal` and with no soft mask. The content paints on the
// pixels of `r` when the graphics state has no alpha, no blend mode and
// no soft mask, and the group is not isolated or `can_blend` is false.
// If not, the content paints in a layer. For a group that is not
// isolated, `settled_on_backdrop` gives the result when a paint in the
// layer had a blend mode.
function (own r: Run) grouped(d: read.Document, dict: pdf.Object, content: u8[]): Run {
  let group = d.get(dict, "Group");
  if r.g.solid || read.name_of(d.get(group, "S")) != "Transparency" {
    return interpreted(d, r, content);
  }
  if r.layer.knock.on {
    return r.knocked(d, Group(dict, content));
  }
  let knocks = is_true(d.get(group, "K"));
  let isolated = is_true(d.get(group, "I"));
  let direct = r.g.blend == 0 && r.g.fill_alpha == 255 && r.g.veil.len() == 0;
  if direct && !isolated {
    return if knocks { r.knocking(d, content) } else { interpreted(d, r, content) };
  }
  if direct && !knocks {
    let (blends, cost) = can_blend(d, r.scope, content);
    r = Run { ...r, budget: r.budget - cost };
    if !blends {
      return interpreted(d, r, content);
    }
  }
  return r.layered(d, content, isolated, knocks);
}

// The table of a soft mask with the transfer function `o`, and the cost
// of the read. An object that is not a function with one input gives each
// level as it is.
function transfer_of(d: read.Document, o: pdf.Object): (u8[], i64) {
  let table = __alloc_u8(256);
  for k in 0..256 {
    table = table.with(k, k as u8);
  }
  let budget = d.limit as i64;
  let (found, left) = func.function_of(d, o, budget);
  let Some(f) = found else {
    return (table, budget - left);
  };
  if f.inputs != 1 || f.outputs < 1 {
    return (table, budget - left);
  }
  for k in 0..256 {
    table = table.with(k, level(f.eval([k as f64 / 255.0])[0]) as u8);
  }
  return (table, budget - left + 256i64 * f.steps());
}

// The colour below the group of a soft mask, and the cost of the read:
// the `BC` of the mask `mask` in the `CS` of the group `group`. A mask
// with no `BC` has black. A group with no `CS` that the module reads
// has the device space with the count of the numbers.
function back_of(d: read.Document, mask: pdf.Object, group: pdf.Object): (Color, i64) {
  let (array, first) = d.get_with_cost(mask, "BC");
  let (n, second) = numbers_of(d, array);
  let (about, third) = d.get_with_cost(group, "Group");
  let (named, fourth) = space_in(d, read.get(about, "CS"), 0);
  let cost = first + second + third + fourth + read.entry_count(about);
  let s = if named.kind == UNKNOWN { plain(n.len()) } else { named };
  if n.len() == 0 || s.kind == UNKNOWN || s.kind == 2 || s.kind > CMYK && named.kind == UNKNOWN {
    return (black(), cost);
  }
  return (color_in(s, n), cost);
}

// How the soft mask `mask` gets its values, and the cost of the read.
// `group` is the dictionary of its group. A mask whose `S` is not `Alpha`
// is a mask of the luminosity.
function soft_of(d: read.Document, mask: pdf.Object, group: pdf.Object): (Soft, i64) {
  let (kind, first) = d.get_with_cost(mask, "S");
  let (table, second) = transfer_of(d, read.get(mask, "TR"));
  if read.name_of(kind) == "Alpha" {
    return (Soft { luminosity: false, back: black(), table: table }, first + second);
  }
  let (back, third) = back_of(d, mask, group);
  return (Soft { luminosity: true, back: back, table: table }, first + second + third);
}

// `r` with the soft mask `soft`, whose group is the form `number` with
// the dictionary `dict` and the content `content`. The matrix of the
// group goes on the matrix of `r`, and the group starts with the graphics
// state of a page. The group paints only in the rectangle of the clip of
// `r`, because the mask has no values for the other pixels.
function (own r: Run) veiled(d: read.Document, number: i32, dict: pdf.Object, content: [u8], soft: Soft): Run {
  let (g, trace, outer, depth, floor) = (r.g, r.trace, r.scope, r.depth, r.floor);
  let form = form_of(d, dict, outer.resources);
  let m = form.matrix.then(g.matrix);
  let forms = r.forms.append(number);
  let whole = region_of(g.clip, r.w, r.h);
  let (page, under, top) = r.lifted();
  let inner = Graphics { ...first_state(m), clip: if g.clip.all { no_clip() } else { clip_of(whole) } };
  let start = Run { ...top, g: inner, floor: depth, trace: no_trace(), scope: Scope { ...form.scope, base: m }, forms: forms, budget: top.budget - form.cost };
  if let Some(box) = form.box {
    start = start.clipped(box.transformed(m), vector.NonZero);
  }
  let done = interpreted(d, start, content);
  let (values, back) = done.lowered(page, under, soft, whole);
  let masked = Graphics { ...g, clip: narrowed(g.clip, values.mask), veil: [Veil { shape: g.clip, values: values }] };
  let before: i32[] = [];
  return Run { ...back, g: masked, depth: depth, floor: floor, trace: trace, scope: outer, forms: before.concat(back.forms[0:back.forms.len() - 1]), budget: back.budget - CLIP * cost_of(values.mask) };
}

// `r` with the soft mask of the dictionary `mask`. A mask has no effect
// when its group is not a stream that the module can read. A group that
// is in itself, or that is too deep, has no paint.
function (own r: Run) with_veil(d: read.Document, mask: pdf.Object): Run {
  let pdf.Ref(number) = read.get(mask, "G") else {
    return r;
  };
  let (dict, first) = d.object_with_cost(number);
  let (stream, second) = d.stream_with_cost(number, d.limit);
  let spent = Run { ...r, budget: r.budget - PAINT - first - second };
  let Ok(data) = stream else {
    return spent;
  };
  if data.codec != "" {
    return spent;
  }
  let (soft, cost) = soft_of(d, mask, dict);
  let ready = Run { ...spent, budget: spent.budget - cost };
  let shut = ready.forms.len() >= FORMS || ready.forms.contains(number);
  return ready.veiled(d, number, dict, data.bytes[0:if shut { 0 } else { data.bytes.len() }], soft);
}

// `r` after the `SMask` of the graphics state dictionary `state`. A
// dictionary gives a new soft mask. Each other value removes the soft
// mask.
function (own r: Run) softened(d: read.Document, state: pdf.Object): Run {
  if r.g.solid {
    return r;
  }
  let (value, cost) = d.get_with_cost(state, "SMask");
  if let pdf.Null = value {
    return Run { ...r, budget: r.budget - cost };
  }
  let bare = Run { ...r, g: r.g.unveiled(), budget: r.budget - cost };
  if let pdf.Dict(_) = value {
    return bare.with_veil(d, value);
  }
  return bare;
}

// `r` after `Do` paints the external object `name`.
function (own r: Run) painted_object(d: read.Document, name: string): Run {
  let pdf.Ref(number) = read.get(r.scope.objects, name) else {
    return Run { ...r, budget: r.budget - read.entry_count(r.scope.objects) };
  };
  let (dict, cost) = d.object_with_cost(number);
  let (seen, more) = d.shows_with_cost(r.layers, read.get(dict, "OC"), 0i64);
  let spent = Run { ...r, budget: r.budget - PAINT - read.entry_count(r.scope.objects) - cost - more };
  let subtype = read.name_of(read.get(dict, "Subtype"));
  if !seen {
    return spent;
  }
  if subtype == "Image" {
    let faint = has_opacity(dict) || !spent.g.is_opaque();
    let e = Image(number, dict);
    return if spent.layer.knock.on && faint { spent.knocked(d, e) } else { spent.with_element(d, e) };
  }
  if subtype != "Form" || spent.forms.len() >= FORMS {
    return spent;
  }
  for inside in spent.forms {
    if inside == number {
      return spent;
    }
  }
  return spent.formed(d, number, dict);
}

// `r` with its graphics state saved.
function (own r: Run) kept(): Run {
  let Run { out, w, h, g, saved, depth, floor, trace, scope, forms, budget, text, line, letters, known, layers, layer } = r;
  let more = if depth < saved.len() { saved.with(depth, g) } else { saved.append(g) };
  return Run { out: out, w: w, h: h, g: g, saved: more, depth: depth + 1, floor: floor, trace: trace, scope: scope, forms: forms, budget: budget, text: text, line: line, letters: letters, known: known, layers: layers, layer: layer };
}

// `r` after an operator of the pen.
function (own r: Run) penned(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  let n = operand(op, 0);
  let pen = r.g.pen;
  if name == "w" {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, width: n } } };
  }
  if name == "J" {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, cap: cap_of(n) } } };
  }
  if name == "j" {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, join: join_of(n) } } };
  }
  if name == "M" {
    return Run { ...r, g: Graphics { ...r.g, pen: vector.Pen { ...pen, miter_limit: n } } };
  }
  if name == "d" {
    let (dashes, cost) = numbers_of(d, op.operands[0]);
    return Run { ...r, g: r.g.dashed(dashes, operand(op, 1)), budget: r.budget - cost };
  }
  return r;
}

// `r` after an operator of the graphics state.
function (own r: Run) drawn(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if name == "q" && r.depth < SAVED {
    return r.kept();
  }
  if name == "Q" && r.depth > r.floor {
    return Run { ...r, g: r.saved[r.depth - 1], depth: r.depth - 1 };
  }
  if name == "cm" {
    let m = vector.Matrix { a: operand(op, 0), b: operand(op, 1), c: operand(op, 2), d: operand(op, 3), e: operand(op, 4), f: operand(op, 5) };
    return Run { ...r, g: Graphics { ...r.g, matrix: m.then(r.g.matrix) } };
  }
  if name == "gs" {
    let (dict, cost) = d.get_with_cost(r.scope.states, read.name_of(op.operands[0]));
    let (g, more) = r.g.with_state(d, dict);
    let next = Run { ...r, g: g, budget: r.budget - cost - more };
    return next.softened(d, dict);
  }
  if name == "Do" {
    return r.painted_object(d, read.name_of(op.operands[0]));
  }
  if name == "BI" {
    return r.with_inline(d, op);
  }
  if name == "sh" {
    return r.with_shading(d, read.name_of(op.operands[0]));
  }
  return r.penned(d, op);
}

// Whether `name` is an operator that makes a path.
function makes_path(name: string): bool {
  return name == "m" || name == "l" || name == "c" || name == "v" || name == "y" || name == "h" || name == "re";
}

// Whether `name` is an operator that ends a path.
function ends_path(name: string): bool {
  return name == "n" || fill_of(name) != 0 || strokes(name);
}

// Whether `name` is an operator that sets a colour.
function sets_color(name: string): bool {
  return kind_of(name) != UNKNOWN || name == "cs" || name == "CS" || NUMBERS.contains(name);
}

// The operators that need six operands, and those that need four, three,
// two and one.
const SIX: string[] = ["c", "cm", "Tm"];

const FOUR: string[] = ["re", "v", "y", "k", "K"];

const THREE: string[] = ["rg", "RG", "\""];

const TWO: string[] = ["m", "l", "d", "Tf", "Td", "TD", "BI"];

const ONE: string[] = ["w", "J", "j", "M", "g", "G", "gs", "Do", "cs", "CS", "sc", "scn", "SC", "SCN", "sh", "Tj", "TJ", "'", "Tc", "Tw", "Tz", "TL", "Ts", "Tr"];

// The count of the operands that the operator `name` needs.
function needs(name: string): i32 {
  if SIX.contains(name) {
    return 6;
  }
  if FOUR.contains(name) {
    return 4;
  }
  if THREE.contains(name) {
    return 3;
  }
  if TWO.contains(name) {
    return 2;
  }
  return if ONE.contains(name) { 1 } else { 0 };
}

// `op` with only the last operands that its operator needs. The
// operators that set the numbers of a colour use each operand.
function trimmed(op: read.Operation): read.Operation {
  let need = needs(op.operator);
  let extra = op.operands.len() - need;
  if extra <= 0 || NUMBERS.contains(op.operator) {
    return op;
  }
  let kept: pdf.Object[] = [];
  return read.Operation { operator: op.operator, operands: kept.concat(op.operands[extra:op.operands.len()]), next: op.next };
}

// Whether `op` starts optional content, in the scope `scope`: a
// sequence with the tag `OC` in content that shows.
function starts_optional(scope: Scope, op: read.Operation): bool {
  let n = op.operands.len();
  return scope.hidden == 0 && op.operator == "BDC" && n >= 2 && read.name_of(op.operands[n - 2]) == "OC";
}

// `r` after the operator `op` of marked content: `BMC`, `BDC` or `EMC`.
// A sequence of optional content hides its content when its group or its
// membership dictionary does not show.
function (own r: Run) marked(d: read.Document, op: read.Operation): Run {
  let scope = r.scope;
  if op.operator == "EMC" {
    let marks = (scope.marks - 1).max(0);
    return Run { ...r, scope: Scope { ...scope, marks: marks, hidden: if scope.hidden > marks { 0 } else { scope.hidden } } };
  }
  let marks = scope.marks + 1;
  if !starts_optional(scope, op) {
    return Run { ...r, scope: Scope { ...scope, marks: marks } };
  }
  let name = read.name_of(op.operands[op.operands.len() - 1]);
  let (seen, cost) = d.shows_with_cost(r.layers, read.get(scope.properties, name), 0i64);
  let hidden = if seen { 0 } else { marks };
  return Run { ...r, scope: Scope { ...scope, marks: marks, hidden: hidden }, budget: r.budget - cost - read.entry_count(scope.properties) };
}

// `r` after the operation `op` in content that does not show. The
// operation changes the graphics state and the text state, and it
// paints nothing. A string moves the text, and it adds its glyphs to
// the clip in a text render mode that does so.
function (own r: Run) passed(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if ends_path(name) {
    return r.shown("n");
  }
  if name == "Do" || name == "sh" || name == "BI" {
    return r;
  }
  if !SHOWS.contains(name) {
    return r.acted(d, op);
  }
  let mode = r.g.style.mode;
  let clips = mode >= 4;
  if let Drawn(_) = r.known.faces[r.g.style.face].program {
    clips = false;
  }
  let unseen = Style { ...r.g.style, mode: if clips { 7 } else { 3 } };
  let after = r.with_style(unseen).acted(d, op);
  let style = Style { ...after.g.style, mode: mode };
  return after.with_style(style);
}

// `r` after the operation `before`.
function (own r: Run) done(d: read.Document, before: read.Operation): Run {
  let mark = before.operator;
  if mark == "BMC" || mark == "BDC" || mark == "EMC" {
    return r.marked(d, before);
  }
  let op = trimmed(before);
  if op.operands.len() < needs(op.operator) {
    return r;
  }
  if r.scope.hidden > 0 {
    return r.passed(d, op);
  }
  return if paints(op.operator) { r.with_paint(d, op) } else { r.acted(d, op) };
}

// `r` after the paint operator `op`.
function (own r: Run) with_paint(d: read.Document, op: read.Operation): Run {
  if r.layer.knock.on && !r.plain_paint(op.operator) {
    return r.knocked(d, Act(op));
  }
  return if r.g.blend != 0 { r.blended(d, op) } else { r.acted(d, op) };
}

// Whether `name` is an operator that paints. `Do` is not one of them: an
// image and a transparency group get a layer when they paint.
function paints(name: string): bool {
  return ends_path(name) && name != "n" || SHOWS.contains(name) || name == "sh" || name == "BI";
}

// `r` after the operation `op`, which paints with a blend mode that is
// not `Normal`. The paint goes into a layer, and the layer goes over the
// page with the blend mode.
function (own r: Run) blended(d: read.Document, op: read.Operation): Run {
  let mode = r.g.blend;
  let (page, under, top) = r.lifted();
  return top.acted(d, op).settled(page, under, mode, 255, no_clip());
}

// `r` after the operation `op`, which has the operands that its operator
// needs.
function (own r: Run) acted(d: read.Document, op: read.Operation): Run {
  let name = op.operator;
  if makes_path(name) {
    let (trace, rest) = r.taken();
    return Run { ...rest, trace: trace.traced(op) };
  }
  if ends_path(name) {
    return r.shown(name);
  }
  if name == "W" || name == "W*" {
    return Run { ...r, trace: Trace { ...r.trace, clip: if name == "W" { 1 } else { 2 } } };
  }
  if sets_color(name) {
    return r.tinted(d, op);
  }
  if is_text(name) {
    return r.typed(d, op);
  }
  return r.drawn(d, op);
}

// `r` after the content `content`.
function interpreted(d: read.Document, own r: Run, content: [u8]): Run {
  r = Run { ...r, budget: r.budget - content.len() as i64 };
  let at = 0;
  while r.budget >= 0i64 {
    let Some(op) = read.operation_at(content, at) else {
      break;
    };
    at = op.next;
    r = Run { ...r, budget: r.budget - OPERATOR }.done(d, op);
  }
  return r;
}
```

### Annotations

An annotation with an appearance paints after the content of the page. The appearance is a form. A matrix moves its box, after the matrix of the form, to the rectangle of the annotation.

An annotation with no appearance has the values of its *mark* in its dictionary: a colour, a width, and the points of its lines. The module makes the operators of a content stream from these values, and it paints them as the content of a page.

A mark on text has the four corners of each part of the text in `QuadPoints`. The standard gives the corners in the order of a turn from the bottom left corner. Almost all programs write the two corners at the top first, from left to right, and then the two at the bottom. The directions of the two sides show which order a file uses.

```fern
<<annotations>>=
// The matrix that moves the appearance `dict` to the rectangle `to` of
// its annotation, and the cost of the read. The box of the appearance,
// after the matrix of the appearance, gets the place and the size of the
// rectangle. `None` for a box or a rectangle with no area.
function fitted(d: read.Document, dict: pdf.Object, to: read.Box): (Option[vector.Matrix], i64) {
  let (matrix, first) = d.get_with_cost(dict, "Matrix");
  let (six, second) = numbers_of(d, matrix);
  let (box, third) = d.get_with_cost(dict, "BBox");
  let (four, fourth) = numbers_of(d, box);
  let cost = first + second + third + fourth;
  if four.len() != 4 {
    return (None, cost);
  }
  let m = matrix_of(six);
  let (x0, y0) = m.apply(four[0], four[1]);
  let (x1, y1) = m.apply(four[2], four[1]);
  let (x2, y2) = m.apply(four[2], four[3]);
  let (x3, y3) = m.apply(four[0], four[3]);
  let (left, bottom) = (x0.min(x1).min(x2).min(x3), y0.min(y1).min(y2).min(y3));
  let (w, h) = (x0.max(x1).max(x2).max(x3) - left, y0.max(y1).max(y2).max(y3) - bottom);
  if !(w > 0.0) || !(h > 0.0) || !(to.right > to.left) || !(to.top > to.bottom) {
    return (None, cost);
  }
  let (sx, sy) = ((to.right - to.left) / w, (to.top - to.bottom) / h);
  return (Some(vector.Matrix { a: sx, b: 0.0, c: 0.0, d: sy, e: to.left - left * sx, f: to.bottom - bottom * sy }), cost);
}

// The kinds of annotations that have a mark with no appearance.
const MARKED: string[] = ["Link", "Highlight", "Underline", "StrikeOut", "Squiggly", "Square", "Circle", "Line", "Polygon", "PolyLine", "Ink", "Text"];

// The kinds of the marks on the parts of a text.
const ON_TEXT: string[] = ["Highlight", "Underline", "StrikeOut", "Squiggly"];

// The kinds of the marks that are only lines.
const LINES: string[] = ["Line", "PolyLine", "Ink"];

// Whether a reader shows the annotation `a` on a screen. A `Popup` shows
// only when a person opens it.
function shows(a: read.Annotation): bool {
  return (a.flags & (read.HIDDEN | read.NO_VIEW)) == 0 && a.kind != "Popup" && (a.appearance > 0 || MARKED.contains(a.kind));
}

// The operation of the operator `name` with the numbers `numbers`.
function operation(name: string, numbers: f64[]): read.Operation {
  let operands: pdf.Object[] = [];
  for n in numbers {
    operands = operands.append(pdf.Real(n));
  }
  return read.Operation { operator: name, operands: operands, next: 0 };
}

// The number `o`, or `usual` for an object that is not a number.
function real_or(o: pdf.Object, usual: f64): f64 {
  return match o {
    pdf.Int(n) => n as f64,
    pdf.Real(x) => x,
    _ => usual,
  };
}

// The width of the line of a mark and its dashes. `under` is true for a
// line only at the bottom of a rectangle.
struct Border { width: f64, dashes: f64[], under: bool }

// The border of the annotation `dict`, and the cost of the reads. It is
// the `BS` dictionary, or the `Border` array of a file with no `BS`.
function border_of(d: read.Document, dict: pdf.Object): (Border, i64) {
  let usual = Border { width: 1.0, dashes: [], under: false };
  let (style, first) = d.get_with_cost(dict, "BS");
  if let pdf.Dict(_) = style {
    let (width, second) = d.get_with_cost(style, "W");
    let (kind, third) = d.get_with_cost(style, "S");
    let (dashes, fourth) = numbers_of(d, read.get(style, "D"));
    let name = read.name_of(kind);
    let pattern = if dashes.len() == 0 { [3.0] } else { dashes };
    let border = Border {
      width: real_or(width, 1.0),
      dashes: if name == "D" { pattern } else { [] },
      under: name == "U",
    };
    return (border, first + second + third + fourth);
  }
  let (list, second) = d.get_with_cost(dict, "Border");
  let pdf.List(items) = list else {
    return (usual, first + second);
  };
  if items.len() < 3 {
    return (usual, first + second);
  }
  let (width, third) = d.resolved_with_cost(items[2]);
  let (dashes, fourth) = if items.len() > 3 { numbers_of(d, items[3]) } else { ([], 0i64) };
  return (Border { width: read.real(width), dashes: dashes, under: false }, first + second + third + fourth);
}

// The operation that sets the colour with the numbers `c`, for a stroke
// when `line` is true. `None` for a count of numbers that gives no
// colour.
function color_operation(c: f64[], line: bool): Option[read.Operation] {
  let (fill, stroke) = if c.len() == 1 { ("g", "G") } else if c.len() == 3 { ("rg", "RG") } else if c.len() == 4 { ("k", "K") } else { ("", "") };
  return if fill == "" { None } else { Some(operation(if line { stroke } else { fill }, c)) };
}

// `r` after the operations `all`.
function (own r: Run) followed(d: read.Document, all: read.Operation[]): Run {
  for op in all {
    if r.budget < 0i64 {
      break;
    }
    r = Run { ...r, budget: r.budget - OPERATOR }.done(d, op);
  }
  return r;
}

// The numbers of the key `key` of `dict`, or `usual` when `dict` does not
// have the key, and `r` after the cost of the read.
function (own r: Run) numbers_at(d: read.Document, dict: pdf.Object, key: string, usual: f64[]): (Run, f64[]) {
  let value = read.get(dict, key);
  if let pdf.Null = value {
    return (r, usual);
  }
  let (numbers, cost) = numbers_of(d, value);
  return (Run { ...r, budget: r.budget - cost }, numbers);
}

// The operations of a path through the points of `numbers`, each an x and
// a y.
function line_through(numbers: f64[]): read.Operation[] {
  let out: read.Operation[] = [];
  let i = 0;
  while i + 2 <= numbers.len() {
    out = out.append(operation(if i == 0 { "m" } else { "l" }, [numbers[i], numbers[i + 1]]));
    i += 2;
  }
  return out;
}

// The operations of the path of an ellipse with the centre (x, y) and the
// radii `a` and `b`.
function ellipse(x: f64, y: f64, a: f64, b: f64): read.Operation[] {
  let k = 0.5522847498307936;
  let (p, q) = (k * a, k * b);
  return [
    operation("m", [x + a, y]),
    operation("c", [x + a, y + q, x + p, y + b, x, y + b]),
    operation("c", [x - p, y + b, x - a, y + q, x - a, y]),
    operation("c", [x - a, y - q, x - p, y - b, x, y - b]),
    operation("c", [x + p, y - b, x + a, y - q, x + a, y]),
    operation("h", []),
  ];
}

// The shape of the end `name` of a line, and whether it is closed. The
// numbers are an x and a y for each point. The x goes along the line to
// its end, which is at (0, 0). The unit is the size of the shape.
function end_shape(name: string): (f64[], bool) {
  return match name {
    "OpenArrow" => ([-0.866, 0.5, 0.0, 0.0, -0.866, -0.5], false),
    "ClosedArrow" => ([-0.866, 0.5, 0.0, 0.0, -0.866, -0.5], true),
    "ROpenArrow" => ([0.866, 0.5, 0.0, 0.0, 0.866, -0.5], false),
    "RClosedArrow" => ([0.866, 0.5, 0.0, 0.0, 0.866, -0.5], true),
    "Butt" => ([0.0, 0.5, 0.0, -0.5], false),
    "Slash" => ([0.25, 0.433, -0.25, -0.433], false),
    "Square" => ([-0.5, -0.5, 0.5, -0.5, 0.5, 0.5, -0.5, 0.5], true),
    "Diamond" => ([-0.5, 0.0, 0.0, -0.5, 0.5, 0.0, 0.0, 0.5], true),
    _ => ([], false),
  };
}

// The operations of the end `name` of a line. The line goes from (ax, ay)
// to its end (x, y), and the shape has the size `size`. `both` is the
// operator that paints a closed shape.
function line_end(name: string, ax: f64, ay: f64, x: f64, y: f64, size: f64, both: string): read.Operation[] {
  if name == "Circle" {
    return ellipse(x, y, 0.5 * size, 0.5 * size).append(operation(both, []));
  }
  let (shape, closed) = end_shape(name);
  let length = ((x - ax) * (x - ax) + (y - ay) * (y - ay)).sqrt();
  if shape.len() == 0 || !(length > 0.0) {
    return [];
  }
  let (ux, uy) = (size * (x - ax) / length, size * (y - ay) / length);
  let points: f64[] = [];
  let i = 0;
  while i + 2 <= shape.len() {
    let (along, across) = (shape[i], shape[i + 1]);
    points = points.append(x + along * ux - across * uy).append(y + along * uy + across * ux);
    i += 2;
  }
  let path = line_through(points);
  return if closed { path.append(operation("h", [])).append(operation(both, [])) } else { path.append(operation("S", [])) };
}

// A part of a text that has a mark: its top side from (ax, ay) to
// (bx, by), and its bottom side from (cx, cy) to (dx, dy).
struct Quad { ax: f64, ay: f64, bx: f64, by: f64, cx: f64, cy: f64, dx: f64, dy: f64 }

// The part of a text with the eight numbers of `n` from `at`. The two
// orders of the corners are in the text above.
function quad_at(n: f64[], at: i32): Quad {
  let (x0, y0, x1, y1) = (n[at], n[at + 1], n[at + 2], n[at + 3]);
  let (x2, y2, x3, y3) = (n[at + 4], n[at + 5], n[at + 6], n[at + 7]);
  if (x1 - x0) * (x3 - x2) + (y1 - y0) * (y3 - y2) < 0.0 {
    return Quad { ax: x3, ay: y3, bx: x2, by: y2, cx: x0, cy: y0, dx: x1, dy: y1 };
  }
  return Quad { ax: x0, ay: y0, bx: x1, by: y1, cx: x2, cy: y2, dx: x3, dy: y3 };
}

// The point of `q` at `along` from its left side to its right side, and
// at `up` from its bottom side to its top side. The two are from 0 to 1.
function (q: Quad) at(along: f64, up: f64): (f64, f64) {
  let (lx, ly) = (q.cx + (q.ax - q.cx) * up, q.cy + (q.ay - q.cy) * up);
  let (rx, ry) = (q.dx + (q.bx - q.dx) * up, q.dy + (q.by - q.dy) * up);
  return (lx + (rx - lx) * along, ly + (ry - ly) * along);
}

// The length of the line between two points of `q`.
function (q: Quad) between(a: (f64, f64), b: (f64, f64)): f64 {
  let ((ax, ay), (bx, by)) = (a, b);
  return ((bx - ax) * (bx - ax) + (by - ay) * (by - ay)).sqrt();
}

// The operations of a straight line in `q` at `up` of its height.
function (q: Quad) ruled(up: f64): read.Operation[] {
  let ((ax, ay), (bx, by)) = (q.at(0.0, up), q.at(1.0, up));
  let height = q.between(q.at(0.5, 0.0), q.at(0.5, 1.0));
  return [operation("w", [height / 16.0]), operation("m", [ax, ay]), operation("l", [bx, by]), operation("S", [])];
}

// The most parts of a line that goes up and down.
const WAVES: i32 = 256;

// The operations of a line at the bottom of `q` that goes up and down.
function (q: Quad) waved(): read.Operation[] {
  let height = q.between(q.at(0.5, 0.0), q.at(0.5, 1.0));
  let n = (q.between(q.at(0.0, 0.0), q.at(1.0, 0.0)) / (height / 12.0)).ceil().max(1.0).min(WAVES as f64) as i32;
  let points: f64[] = [];
  for i in 0..n + 1 {
    let (x, y) = q.at(i as f64 / (n as f64), if i % 2 == 0 { 0.03 } else { 0.12 });
    points = points.append(x).append(y);
  }
  return [operation("w", [height / 24.0])].concat(line_through(points)).append(operation("S", []));
}

// The operations of the area of `q`.
function (q: Quad) area(): read.Operation[] {
  return line_through([q.ax, q.ay, q.bx, q.by, q.dx, q.dy, q.cx, q.cy]).append(operation("h", []));
}

// `r` after the mark `a` on the parts of a text. A highlight uses the
// colours of the text below it.
function (own r: Run) text_marked(d: read.Document, a: read.Annotation): Run {
  let (s, n) = r.numbers_at(d, a.dict, "QuadPoints", []);
  if a.kind == "Highlight" {
    s = Run { ...s, g: Graphics { ...s.g, blend: MODES.index_of("Multiply").unwrap_or(0) } };
  }
  let at = 0;
  while at + 8 <= n.len() && s.budget >= 0i64 {
    let q = quad_at(n, at);
    let marks = match a.kind {
      "Highlight" => q.area(),
      "Underline" => q.ruled(0.0625),
      "StrikeOut" => q.ruled(0.5),
      _ => q.waved(),
    };
    s = s.followed(d, marks);
    at += 8;
  }
  return if a.kind == "Highlight" { s.done(d, operation("f", [])) } else { s };
}

// `r` after the mark `a` of the kind `Link`, `Square` or `Circle`: a
// border that is all in the rectangle of the annotation. `paint` is the
// operator that paints it.
function (own r: Run) boxed(d: read.Document, a: read.Annotation, b: Border, paint: string): Run {
  let (s, inset) = if a.kind == "Link" { (r, [0.0]) } else { r.numbers_at(d, a.dict, "RD", []) };
  let (left, bottom, right, top) = if inset.len() == 4 { (inset[0], inset[1], inset[2], inset[3]) } else { (0.0, 0.0, 0.0, 0.0) };
  let half = 0.5 * b.width;
  let (x0, y0) = (a.box.left + left + half, a.box.bottom + bottom + half);
  let (x1, y1) = (a.box.right - right - half, a.box.top - top - half);
  if !(x1 >= x0) || !(y1 >= y0) {
    return s;
  }
  if b.under {
    return s.followed(d, line_through([a.box.left + left, y0, a.box.right - right, y0]).append(operation("S", [])));
  }
  let path = if a.kind == "Circle" { ellipse(0.5 * (x0 + x1), 0.5 * (y0 + y1), 0.5 * (x1 - x0), 0.5 * (y1 - y0)) } else { [operation("re", [x0, y0, x1 - x0, y1 - y0])] };
  return s.followed(d, path.append(operation(paint, [])));
}

// `r` after the mark `a` of the kind `Line`, `PolyLine` or `Polygon`.
// `both` is the operator that paints a closed shape.
function (own r: Run) lines_marked(d: read.Document, a: read.Annotation, b: Border, both: string): Run {
  let (s, n) = r.numbers_at(d, a.dict, if a.kind == "Line" { "L" } else { "Vertices" }, []);
  let last = n.len() / 2 * 2 - 2;
  if last < 2 {
    return s;
  }
  let path = line_through(n);
  if a.kind == "Polygon" {
    return s.followed(d, path.append(operation("h", [])).append(operation(both, [])));
  }
  let (ends, cost) = d.get_with_cost(a.dict, "LE");
  let t = Run { ...s, budget: s.budget - cost };
  t = t.followed(d, path.append(operation("S", [])));
  let pdf.List(names) = ends else {
    return t;
  };
  if names.len() != 2 || !(b.width > 0.0) {
    return t;
  }
  let size = 6.0 * b.width;
  // The ends have no dashes.
  t = t.followed(d, [read.Operation { operator: "d", operands: [pdf.List([]), pdf.Int(0i64)], next: 0 }]);
  t = t.followed(d, line_end(read.name_of(names[0]), n[2], n[3], n[0], n[1], size, both));
  return t.followed(d, line_end(read.name_of(names[1]), n[last - 2], n[last - 1], n[last], n[last + 1], size, both));
}

// `r` after the mark `a` of the kind `Ink`: the lines of a pen, which has
// a round point.
function (own r: Run) drawn_by_pen(d: read.Document, a: read.Annotation): Run {
  let (list, first) = d.get_with_cost(a.dict, "InkList");
  let s = Run { ...r, budget: r.budget - first }.followed(d, [operation("J", [1.0]), operation("j", [1.0])]);
  let pdf.List(items) = list else {
    return s;
  };
  for item in items {
    if s.budget < 0i64 {
      break;
    }
    let (n, cost) = numbers_of(d, item);
    s = Run { ...s, budget: s.budget - cost - 1i64 };
    if n.len() >= 2 {
      // A line to its own start is a point of the pen.
      let points = if n.len() < 4 { [n[0], n[1], n[0], n[1]] } else { n };
      s = s.followed(d, line_through(points).append(operation("S", [])));
    }
  }
  return s;
}

// `r` after the mark `a` of the kind `Text`: a sheet of paper of 18 by 18
// units with three lines, at the top left corner of the rectangle.
function (own r: Run) sheet(d: read.Document, a: read.Annotation): Run {
  let (x, y) = (a.box.left, a.box.top);
  let s = r.followed(d, [operation("w", [1.0]), operation("G", [0.0]), operation("re", [x + 1.5, y - 16.5, 15.0, 15.0]), operation("B", [])]);
  for k in 0..3 {
    let at = y - 5.0 - 4.0 * (k as f64);
    s = s.followed(d, line_through([x + 4.5, at, x + 13.5, at]).append(operation("S", [])));
  }
  return s;
}

// The operator that paints a closed shape with a line, an inside or the
// two.
function closed_paint(line: bool, inside: bool): string {
  if line {
    return if inside { "B" } else { "S" };
  }
  return if inside { "f" } else { "n" };
}

// `r` after the mark `a` of a line or a shape. `colored` is true when its
// line has a colour.
function (own r: Run) shape_marked(d: read.Document, a: read.Annotation, colored: bool): Run {
  let (s, inside) = if a.kind == "Link" { (r, []) } else { r.numbers_at(d, a.dict, "IC", []) };
  let (b, cost) = border_of(d, a.dict);
  let fill = color_operation(inside, false);
  let strokes = colored && b.width > 0.0;
  if !strokes && LINES.contains(a.kind) {
    return s;
  }
  let g = Graphics { ...s.g, pen: vector.Pen { ...s.g.pen, width: b.width } };
  let t = Run { ...s, g: g.dashed(b.dashes, 0.0), budget: s.budget - cost };
  if let Some(op) = fill {
    t = t.done(d, op);
  }
  let paint = closed_paint(strokes, fill.is_some());
  return match a.kind {
    "Link" | "Square" | "Circle" => t.boxed(d, a, b, paint),
    "Ink" => t.drawn_by_pen(d, a),
    _ => t.lines_marked(d, a, b, paint),
  };
}

// `r` after the mark of the annotation `a`, which has no appearance.
function (own r: Run) marked_by(d: read.Document, a: read.Annotation): Run {
  let yellow = a.kind == "Highlight" || a.kind == "Text";
  let (s, c) = r.numbers_at(d, a.dict, "C", if yellow { [1.0, 1.0, 0.0] } else { [0.0] });
  let (alpha, cost) = d.get_with_cost(a.dict, "CA");
  let part = real_or(alpha, 1.0);
  let t = Run { ...s, g: s.g.with_number("CA", part).with_number("ca", part), budget: s.budget - cost };
  let Some(op) = color_operation(c, !yellow) else {
    return if yellow || ON_TEXT.contains(a.kind) { t } else { t.shape_marked(d, a, false) };
  };
  t = t.done(d, op);
  if a.kind == "Text" {
    return t.sheet(d, a);
  }
  return if ON_TEXT.contains(a.kind) { t.text_marked(d, a) } else { t.shape_marked(d, a, true) };
}

// The matrix that keeps the annotation `a` upright on a page that turns
// to the right by `turn` quarters of a circle. The top left corner of the
// annotation stays in its place.
function upright(a: read.Annotation, turn: i32): vector.Matrix {
  if turn == 0 || (a.flags & read.NO_ROTATE) == 0 && a.kind != "Text" {
    return vector.identity();
  }
  let (x, y) = (a.box.left, a.box.top);
  let (c, s) = if turn == 1 { (0.0, 1.0) } else if turn == 2 { (-1.0, 0.0) } else { (0.0, -1.0) };
  return vector.Matrix { a: c, b: s, c: 0.0 - s, d: c, e: x - c * x + s * y, f: y - s * x - c * y };
}

// `r` after the annotation `a` of a page whose view has the matrix `view`
// and the turn `turn`. The annotation starts with the graphics state of
// the start of a page.
function (own r: Run) noted(d: read.Document, a: read.Annotation, view: vector.Matrix, turn: i32): Run {
  if !shows(a) {
    return r;
  }
  let (seen, first) = d.shows_with_cost(r.layers, a.layer, 0i64);
  let spent = Run { ...r, budget: r.budget - PAINT - first };
  if !seen {
    return spent;
  }
  let m = upright(a, turn).then(view);
  let start = Run { ...spent, g: first_state(m), saved: [], depth: 0, floor: 0, trace: no_trace(), forms: [] };
  if a.appearance <= 0 {
    return start.marked_by(d, a);
  }
  let (dict, cost) = d.object_with_cost(a.appearance);
  let (place, more) = fitted(d, dict, a.box);
  start = Run { ...start, budget: start.budget - cost - more };
  let Some(moved) = place else {
    return start;
  };
  return Run { ...start, g: first_state(moved.then(m)) }.formed(d, a.appearance, dict);
}

// `r` after the annotations of the page `p`, in the order of the page.
function (own r: Run) annotated(d: read.Document, p: read.Page, view: vector.Matrix): Run {
  if r.budget < 0i64 {
    return r;
  }
  let (all, cost) = d.annotations_with_cost(p);
  r = Run { ...r, budget: r.budget - cost };
  for a in all {
    if r.budget < 0i64 {
      break;
    }
    r = r.noted(d, a, view, quarters(p));
  }
  return r;
}
```

### `page`

The *view* of a page is the size of the picture, and the transform from the units of the page to its pixels. The y of a page goes up, and the rows of a picture go down. A rotation of the page turns the picture to the right by that angle.

A *section* is a rectangle of the picture of a page. A reader that shows a page at a large scale asks for the section on its screen. The view of a section is the view of the page, moved by the corner of the section. Each paint asks `std/vector` for the pixels of the section only.

```fern
<<pub function page>>=
// The transform from the units of a page to pixels, and the size of the
// picture.
struct View { matrix: vector.Matrix, width: i32, height: i32 }

// The count of the pixels for the length `length`, or 0 for a count that
// is not from 1 to `MAX_PIXELS`.
function pixels_of(length: f64): i32 {
  let n = (length - 0.000001).ceil();
  return if n >= 1.0 && n <= MAX_PIXELS as f64 { n as i32 } else { 0 };
}

// The turn of the page `p` to the right, in quarters of a circle.
function quarters(p: read.Page): i32 {
  return (p.rotate / 90 % 4 + 4) % 4;
}

// The matrix of the crop box `b` at the scale `s`, for the rotation
// `turn` in quarters of a circle.
function turned(b: read.Box, s: f64, turn: i32): vector.Matrix {
  let (left, right) = (b.left.min(b.right), b.left.max(b.right));
  let (bottom, top) = (b.bottom.min(b.top), b.bottom.max(b.top));
  if turn == 1 {
    return vector.Matrix { a: 0.0, b: s, c: s, d: 0.0, e: 0.0 - bottom * s, f: 0.0 - left * s };
  }
  if turn == 2 {
    return vector.Matrix { a: 0.0 - s, b: 0.0, c: 0.0, d: s, e: right * s, f: 0.0 - bottom * s };
  }
  if turn == 3 {
    return vector.Matrix { a: 0.0, b: 0.0 - s, c: 0.0 - s, d: 0.0, e: top * s, f: right * s };
  }
  return vector.Matrix { a: s, b: 0.0, c: 0.0, d: 0.0 - s, e: 0.0 - left * s, f: top * s };
}

// The view of the whole page `p` at the scale `scale`, or `None` when a
// side of the picture is not from 1 to `MAX_PIXELS` pixels. `scale` is
// for one point, and the matrix is for one unit of the page.
function view_of(p: read.Page, scale: f64): Option[View] {
  let s = scale * p.unit;
  if !(s > 0.0) || !s.is_finite() {
    return None;
  }
  let turn = quarters(p);
  let across = (p.crop.right - p.crop.left).abs() * s;
  let up = (p.crop.top - p.crop.bottom).abs() * s;
  let (w, h) = if turn % 2 == 1 { (pixels_of(up), pixels_of(across)) } else { (pixels_of(across), pixels_of(up)) };
  if w == 0 || h == 0 {
    return None;
  }
  return Some(View { matrix: turned(p.crop, s, turn), width: w, height: h });
}

// Whether a picture can have `w` by `h` pixels.
function fits(w: i32, h: i32): bool {
  return w > 0 && h > 0 && w as i64 * (h as i64) <= MAX_PIXELS as i64;
}

// The matrix that takes a point of the page `p`, in the units of the
// page, to its place in the whole picture of the page at the scale
// `scale`. The place is in pixels from the top left corner of the
// picture. It is `None` when `extent_of` is `None`.
pub function page_matrix(p: read.Page, scale: f64): Option[vector.Matrix] {
  let Some(view) = view_of(p, scale) else {
    return None;
  };
  return Some(view.matrix);
}

// The width and the height of the picture that `page` gives for the page
// `p` at the scale `scale`. It is `None` for a picture that the module
// cannot make.
pub function size_of(p: read.Page, scale: f64): Option[(i32, i32)] {
  let Some(view) = view_of(p, scale) else {
    return None;
  };
  if !fits(view.width, view.height) {
    return None;
  }
  return Some((view.width, view.height));
}

// The width and the height of the whole picture of the page `p` at the
// scale `scale`. `section` gives a rectangle of that picture, also when the
// picture has more pixels than `page` can make. It is `None` when a side
// is not from 1 to `MAX_PIXELS` pixels.
pub function extent_of(p: read.Page, scale: f64): Option[(i32, i32)] {
  let Some(view) = view_of(p, scale) else {
    return None;
  };
  return Some((view.width, view.height));
}

// A picture of `w` by `h` white pixels with no paint.
function paper(w: i32, h: i32): u8[] {
  let out = __alloc_u8(4 * w * h);
  let four = __u8x16_of(255u8, 255u8, 255u8, 0u8, 255u8, 255u8, 255u8, 0u8, 255u8, 255u8, 255u8, 0u8, 255u8, 255u8, 255u8, 0u8);
  let i = 0;
  while i + 16 <= out.len() {
    out = __u8x16_with(out, i, four);
    i += 16;
  }
  while i < out.len() {
    out = out.with(i, 255u8).with(i + 1, 255u8).with(i + 2, 255u8);
    i += 4;
  }
  return out;
}

// The pixels `out` of a page as a picture has them: each is opaque.
function opaque(own out: u8[]): u8[] {
  let four = __u8x16_of(0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8, 0u8, 0u8, 0u8, 255u8);
  let i = 0;
  while i + 16 <= out.len() {
    out = __u8x16_with(out, i, __u8x16_or(__u8x16_load_view(out, i), four));
    i += 16;
  }
  while i < out.len() {
    out = out.with(i + 3, 255u8);
    i += 4;
  }
  return out;
}

// The graphics state at the start of a page whose view has the matrix
// `m`.
function first_state(m: vector.Matrix): Graphics {
  return Graphics {
    matrix: m,
    fill: black(),
    stroke: black(),
    fill_space: plain(GRAY),
    stroke_space: plain(GRAY),
    fill_pattern: [],
    stroke_pattern: [],
    fixed: false,
    solid: false,
    fill_alpha: 255,
    stroke_alpha: 255,
    blend: 0,
    pen: vector.pen(1.0),
    clip: no_clip(),
    veil: [],
    style: Style { face: 0, size: 0.0, spacing: 0.0, word: 0.0, scale: 1.0, leading: 0.0, rise: 0.0, mode: 0 },
  };
}

// The picture of the page `p` of `d`, with `scale` pixels for each unit
// of the page.
pub function page(d: read.Document, p: read.Page, scale: f64): Result[Picture, read.ReadError] {
  let (picture, _) = page_with(d, p, scale, known())?;
  return Ok(picture);
}

// As `page`, with the fonts `known` that the module read before. Also the
// fonts after the page.
pub function page_with(d: read.Document, p: read.Page, scale: f64, own known: Known): Result[(Picture, Known), read.ReadError] {
  let Some(view) = view_of(p, scale) else {
    return Err(no_size());
  };
  if !fits(view.width, view.height) {
    return Err(no_size());
  }
  return page_through(d, p, view.matrix, view.width, view.height, known);
}

// The rectangle `at` of the picture of the page `p` of `d` at the scale
// `scale`. `extent_of` gives the size of the whole picture.
pub function section(d: read.Document, p: read.Page, scale: f64, at: Section): Result[Picture, read.ReadError] {
  let (picture, _) = section_with(d, p, scale, at, known())?;
  return Ok(picture);
}

// As `section`, with the fonts `known` that the module read before. Also
// the fonts after the section.
pub function section_with(d: read.Document, p: read.Page, scale: f64, at: Section, own known: Known): Result[(Picture, Known), read.ReadError] {
  let Some(view) = view_of(p, scale) else {
    return Err(no_size());
  };
  let inside = at.left >= 0 && at.top >= 0 && at.left as i64 + at.width as i64 <= view.width as i64 && at.top as i64 + at.height as i64 <= view.height as i64;
  if !fits(at.width, at.height) || !inside {
    return Err(read.ReadError { offset: 0, reason: "the section is not a rectangle of the picture that the module can make", password: false });
  }
  let whole = at.left == 0 && at.top == 0;
  let moved = if whole { view.matrix } else { view.matrix.then(vector.translation(0.0 - at.left as f64, 0.0 - at.top as f64)) };
  return page_through(d, p, moved, at.width, at.height, known);
}

function no_size(): read.ReadError {
  return read.ReadError { offset: 0, reason: "the picture of the page has no size that the module can make", password: false };
}

// The picture of `w` by `h` pixels of the page `p` of `d` through the
// view `view`, and the fonts after it.
function page_through(d: read.Document, p: read.Page, view: vector.Matrix, w: i32, h: i32, own known: Known): Result[(Picture, Known), read.ReadError] {
  let content = d.contents(p)?;
  let (scope, cost) = scope_of(d, p.resources, view);
  let start = Run {
    out: paper(w, h),
    w: w,
    h: h,
    g: first_state(view),
    saved: [],
    depth: 0,
    floor: 0,
    trace: no_trace(),
    scope: scope,
    forms: [],
    budget: d.limit as i64 - cost,
    text: vector.identity(),
    line: vector.identity(),
    letters: vector.path(),
    known: known,
    layers: d.layers(),
    layer: Layer { spare: [], mark: no_mark(), paper: true, blends: false, knock: no_knock() },
  };
  let done = interpreted(d, start, content).annotated(d, p, view);
  let Run { out, w: _, h: _, g: _, saved: _, depth: _, floor: _, trace: _, scope: _, forms: _, budget: _, text: _, line: _, letters: _, known: fonts, layers: _, layer: _ } = done;
  return Ok((Picture { width: w, height: h, rgba: opaque(out) }, fonts));
}
```


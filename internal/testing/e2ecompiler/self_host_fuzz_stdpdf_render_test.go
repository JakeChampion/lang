package e2ecompiler

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The target here feeds hostile bytes to the PDF renderer of the standard
// library through tests/fuzz/stdparse.fern. A viewer paints the pages of a
// file from a stranger. The renderer reads the fonts, the images, the
// shadings, the patterns and the functions of the file, and each of them
// can ask for more work than the file has bytes. The driver paints the
// first pages in a small picture, and the renderer works under the output
// limit of the driver.

// fernString reads the Fern string literal that starts at src[at], and
// returns its value and the index after it. The vectors use two escapes.
func fernString(tb testing.TB, src string, at int) (string, int) {
	tb.Helper()
	if at >= len(src) || src[at] != '"' {
		tb.Fatalf("no string literal at %d", at)
	}
	var out strings.Builder
	for i := at + 1; i < len(src); i++ {
		switch src[i] {
		case '"':
			return out.String(), i + 1
		case '\\':
			i++
			if i < len(src) && src[i] == 'n' {
				out.WriteByte('\n')
			} else if i < len(src) && src[i] == '"' {
				out.WriteByte('"')
			} else {
				tb.Fatalf("an escape that the vectors do not use at %d", i)
			}
		default:
			out.WriteByte(src[i])
		}
	}
	tb.Fatalf("the string literal at %d has no end", at)
	return "", 0
}

// pdfVectorFiles returns the PDF file of each case of a vectors file of the
// renderer tests, as `file_with` of tests/stdlib/pdf_render_test.fern makes
// it. Only some vectors files have keys of the catalog.
func pdfVectorFiles(tb testing.TB, name string) [][]byte {
	tb.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", name))
	if err != nil {
		tb.Fatal(err)
	}
	var files [][]byte
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Case {") {
			continue
		}
		at := 0
		field := func(key string) string {
			k := strings.Index(line[at:], key+`: "`)
			if k < 0 {
				tb.Fatalf("%s: a case has no %s", name, key)
			}
			value, end := fernString(tb, line, at+k+len(key)+2)
			at = end
			return value
		}
		field("name")
		catalog := ""
		if strings.HasPrefix(line[at:], `, catalog: "`) {
			if catalog = field("catalog"); catalog != "" {
				catalog += " "
			}
		}
		page, resources, content := field("page"), field("resources"), field("content")
		k := strings.Index(line[at:], "extra: [")
		if k < 0 {
			tb.Fatalf("%s: a case has no extra objects", name)
		}
		at += k + len("extra: [")
		var file strings.Builder
		fmt.Fprintf(&file, "%%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R %s>>\nendobj\n", catalog)
		file.WriteString("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
		fmt.Fprintf(&file, "3 0 obj\n<< /Type /Page /Parent 2 0 R %s /Contents 4 0 R /Resources << %s >> >>\nendobj\n", page, resources)
		fmt.Fprintf(&file, "4 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content)
		for n := 5; at < len(line) && line[at] == '"'; n++ {
			var object string
			object, at = fernString(tb, line, at)
			fmt.Fprintf(&file, "%d 0 obj\n%s\nendobj\n", n, object)
			at = len(line) - len(strings.TrimLeft(line[at:], ", "))
		}
		file.WriteString("trailer\n<< /Root 1 0 R >>\n")
		files = append(files, []byte(file.String()))
	}
	if len(files) == 0 {
		tb.Fatalf("%s has no cases", name)
	}
	return files
}

// The text of pdfNamedFontFile. The substitute font of the driver has the
// letters A to D.
const pdfNamedShows = "BT /F1 10 Tf 4 50 Td (ABCD) Tj /F2 10 Tf 0 -11 Td (DCBA) Tj /F3 10 Tf 0 -11 Td 1 Tr (CAB) Tj 0 Tr /F4 10 Tf 0 -11 Td (abg) Tj /F5 10 Tf 40 0 Td <0001> Tj ET"

// The text of pdfDrawnFontFile.
const pdfDrawnShows = "BT /F1 12 Tf 4 8 Td (AB) Tj ET"

// pdfNamedFontFile returns a file with the page content shows, an outline,
// and fonts that have no font program: standard fonts and a composite font.
func pdfNamedFontFile(shows string) []byte {
	named := newPDF()
	named.object(1, "<< /Type /Catalog /Pages 2 0 R /Outlines 10 0 R >>")
	named.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 96 64] >>")
	named.object(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R /F3 7 0 R /F4 8 0 R /F5 9 0 R >> >> >>")
	named.stream(4, "", []byte(shows))
	named.object(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	named.object(6, "<< /Type /Font /Subtype /TrueType /BaseFont /TimesNewRoman,BoldItalic /FirstChar 65 /LastChar 68 /Widths [667 667 667 722] /FontDescriptor << /Type /FontDescriptor /FontName /TimesNewRoman,BoldItalic /Flags 98 >> >>")
	named.object(7, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier-Oblique >>")
	named.object(8, "<< /Type /Font /Subtype /Type1 /BaseFont /Symbol >>")
	named.object(9, "<< /Type /Font /Subtype /Type0 /BaseFont /Sans /Encoding /Identity-H /DescendantFonts [<< /Type /Font /Subtype /CIDFontType2 /DW 1000 >>] >>")
	named.object(10, "<< /Type /Outlines /First 11 0 R /Last 11 0 R /Count 2 >>")
	named.object(11, "<< /Title (Part) /Parent 10 0 R /First 12 0 R /Last 12 0 R /Count 1 /Dest [3 0 R /Fit] >>")
	named.object(12, "<< /Title <FEFF0050006100670065> /Parent 11 0 R /A << /S /GoTo /D [3 0 R /XYZ 0 64 0] >> >>")
	return named.table("/Root 1 0 R")
}

// pdfDrawnFontFile returns a file with the page content shows and a font
// whose glyphs are content streams.
func pdfDrawnFontFile(shows string) []byte {
	drawn := newPDF()
	drawn.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	drawn.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 64 32] >>")
	drawn.object(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>")
	drawn.stream(4, "", []byte(shows))
	drawn.object(5, "<< /Type /Font /Subtype /Type3 /FontBBox [0 0 1000 1000] /FontMatrix [0.001 0 0 0.001 0 0] /Encoding << /Type /Encoding /Differences [65 /a /b] >> /FirstChar 65 /LastChar 66 /Widths [1000 1000] /CharProcs << /a 6 0 R /b 7 0 R >> /Resources << >> >>")
	drawn.stream(6, "", []byte("1000 0 d0 0.5 g 100 100 800 800 re f"))
	drawn.stream(7, "", []byte("1000 0 0 0 1000 1000 d1 100 100 m 900 100 l 500 900 l f"))
	return drawn.table("/Root 1 0 R")
}

// The content of pdfJPXFile.
const pdfJPXPaints = "q 36 0 0 28 0 0 cm /Im1 Do Q q 36 0 0 28 36 0 cm /Im2 Do Q"

// pdfJPXFile returns a file with the page content paints and two JPEG 2000
// images of tests/stdlib/jpeg2000_vectors.fern. The first image is a
// codestream with a colour space of the PDF file. The second image is a JP2
// file with its own colour space and its opacity.
func pdfJPXFile(tb testing.TB, paints string) []byte {
	tb.Helper()
	data := map[string][]byte{}
	for _, v := range jpeg2000Vectors(tb) {
		data[v.name] = v.data
	}
	stream, file := data["one component"], data["opacity after the colours"]
	if stream == nil || file == nil {
		tb.Fatal("jpeg2000_vectors.fern does not have the two cases of the file")
	}
	w := newPDF()
	w.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	w.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 72 28] >>")
	w.object(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /XObject << /Im1 5 0 R /Im2 6 0 R >> >> >>")
	w.stream(4, "", []byte(paints))
	w.stream(5, "/Subtype /Image /Width 36 /Height 28 /ColorSpace /DeviceGray /Filter /JPXDecode", stream)
	w.stream(6, "/Subtype /Image /Width 36 /Height 28 /SMaskInData 1 /Filter /JPXDecode", file)
	return w.table("/Root 1 0 R")
}

// The content of pdfGroupsFile.
const pdfGroupPaints = "1 0.5 0 rg 0 0 40 32 re f /M gs /G1 Do /H gs /G2 Do /S gs /G3 Do"

// pdfGroupsFile returns a file with the page content paints and three
// transparency groups: a group that is not isolated, an isolated group, and
// a knockout group with the two others and a soft mask in it.
func pdfGroupsFile(paints string) []byte {
	const states = "/ExtGState << /M << /BM /Multiply >> /H << /BM /Normal /ca 0.5 /CA 0.5 >> /S << /SMask << /S /Luminosity /G 8 0 R >> >> >>"
	const group = "/Subtype /Form /BBox [0 0 64 32] /Resources << " + states + " /XObject << /G1 5 0 R /G2 6 0 R >> >> /Group << /S /Transparency"
	w := newPDF()
	w.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	w.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 64 32] >>")
	w.object(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << "+states+" /XObject << /G1 5 0 R /G2 6 0 R /G3 7 0 R >> >> >>")
	w.stream(4, "", []byte(paints))
	w.stream(5, group+" >>", []byte("/M gs 0 0 1 rg 4 4 30 20 re f"))
	w.stream(6, group+" /I true >>", []byte("/H gs 0 1 0 rg 8 8 30 20 re f /M gs 1 0 1 rg 20 2 30 20 re f"))
	w.stream(7, group+" /K true >>", []byte("/H gs 0 1 1 rg 4 w 6 6 40 20 re B /G1 Do q 0 0 32 32 re W n /S gs 0.2 g 0 0 64 16 re f Q /G2 Do"))
	w.stream(8, "/Subtype /Form /BBox [0 0 64 32] /Group << /S /Transparency /CS /DeviceGray >>", []byte("0.5 g 0 0 64 32 re f"))
	return w.table("/Root 1 0 R")
}

// The kinds of annotations that the renderer paints with no appearance, each
// with the keys of its mark.
var pdfMarks = []string{
	"/Subtype /Link /C [1 0 0] /Border [0 0 2 [4 2]] /F 16",
	"/Subtype /Highlight /C [1 1 0] /CA 0.5 /QuadPoints [4 28 40 28 4 18 40 18]",
	"/Subtype /Underline /C [0 1 0] /QuadPoints [4 18 40 18 40 28 4 28]",
	"/Subtype /StrikeOut /C [0 1 1 0] /QuadPoints [4 28 40 28 4 18 40 18]",
	"/Subtype /Squiggly /C [0.5] /QuadPoints [4 28 40 28 4 18 40 18]",
	"/Subtype /Square /C [0 0 1] /IC [0 1 0] /CA 0.5 /RD [2 2 2 2] /BS << /W 3 /S /D /D [3 1] >>",
	"/Subtype /Circle /IC [1 0 1] /BS << /W 1 >>",
	"/Subtype /Line /L [4 4 60 28] /LE [/ClosedArrow /Slash] /IC [1 0 0]",
	"/Subtype /PolyLine /Vertices [4 4 30 28 60 4] /LE [/Circle /Diamond]",
	"/Subtype /Polygon /Vertices [4 4 30 28 60 4] /IC [1 1 0]",
	"/Subtype /Ink /InkList [[4 4 30 28 60 4] [32 16]] /BS << /W 2 >>",
	"/Subtype /Text /C [1 1 0]",
}

// pdfMarksFile returns a file with a page that turns and the annotations
// marks, which have no appearance.
func pdfMarksFile(marks []string) []byte {
	w := newPDF()
	w.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	w.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 64 32] >>")
	refs := ""
	for i, mark := range marks {
		refs += fmt.Sprintf("%d 0 R ", 5+i)
		w.object(5+i, "<< /Type /Annot /Rect [4 4 60 28] "+mark+" >>")
	}
	w.object(3, "<< /Type /Page /Parent 2 0 R /Rotate 90 /Contents 4 0 R /Annots ["+refs+"] >>")
	w.stream(4, "", []byte("0.9 g 0 0 64 32 re f"))
	return w.table("/Root 1 0 R")
}

// pdfPaintedSeeds returns the files that the renderer tests compare with
// PDFium: paths, text with each kind of font program, images, shadings,
// patterns and forms. The two files with fonts that have no font program
// follow them, and then the file with JPEG 2000 images, the file with
// transparency groups and the file with annotations.
func pdfPaintedSeeds(tb testing.TB) [][]byte {
	tb.Helper()
	files := append(pdfVectorFiles(tb, "pdf_render_vectors.fern"), pdfVectorFiles(tb, "pdf_render_image_vectors.fern")...)
	return append(files, pdfNamedFontFile(pdfNamedShows), pdfDrawnFontFile(pdfDrawnShows), pdfJPXFile(tb, pdfJPXPaints), pdfGroupsFile(pdfGroupPaints), pdfMarksFile(pdfMarks))
}

func pdfRenderSeeds(tb testing.TB) [][]byte {
	return append(pdfSeeds(tb), pdfPaintedSeeds(tb)...)
}

// FuzzSelfHostStdPDFRender feeds hostile bytes to the PDF renderer, which
// reads the outline of a file that the reader accepts and paints its first
// pages.
func FuzzSelfHostStdPDFRender(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdPDFRenderSeeds runs each seed in a plain test run. A seed
// must give a summary with exit 0. The renderer must paint the page of each
// file of the renderer tests, and a section of that page.
func TestSelfHostStdPDFRenderSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range pdfSeeds(t) {
		if summary := runStdReader(t, bin, "pdf-render", in); !strings.HasPrefix(summary, "pdf-render ") {
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
	}
	painted := regexp.MustCompile(`^pdf-render ok 1 painted 1 sum \d+ section \d+$`)
	sums := map[string]bool{}
	files := pdfPaintedSeeds(t)
	for i, in := range files {
		summary := runStdReader(t, bin, "pdf-render", in)
		if !painted.MatchString(summary) {
			t.Errorf("file %d of the renderer tests: the summary is %q", i, summary)
		}
		sums[summary] = true
	}
	// A driver that painted nothing gives one checksum for each file.
	if len(sums) < len(files)/2 {
		t.Errorf("%d files of the renderer tests have only %d different pictures", len(files), len(sums))
	}
	// The text of a font with no font program has ink. The driver gives a
	// substitute font for a named font, and the other font draws its glyphs.
	for name, file := range map[string]func(string) []byte{"named": pdfNamedFontFile, "drawn": pdfDrawnFontFile} {
		shows := map[string]string{"named": pdfNamedShows, "drawn": pdfDrawnShows}[name]
		if with, blank := runStdReader(t, bin, "pdf-render", file(shows)), runStdReader(t, bin, "pdf-render", file("q Q")); with == blank {
			t.Errorf("the %s font: the page with text and the page with no text have the same picture, %q", name, with)
		}
	}
	// The JPEG 2000 images have ink.
	if with, blank := runStdReader(t, bin, "pdf-render", pdfJPXFile(t, pdfJPXPaints)), runStdReader(t, bin, "pdf-render", pdfJPXFile(t, "q Q")); with == blank {
		t.Errorf("the page with JPEG 2000 images and the page with no image have the same picture, %q", with)
	}
	// Each annotation with no appearance has ink.
	bare := runStdReader(t, bin, "pdf-render", pdfMarksFile(nil))
	for _, mark := range pdfMarks {
		if with := runStdReader(t, bin, "pdf-render", pdfMarksFile([]string{mark})); with == bare {
			t.Errorf("the page with the annotation %s and the page with none have the same picture, %q", mark, with)
		}
	}
	// The knockout group has ink.
	const before = "1 0.5 0 rg 0 0 40 32 re f"
	if with, blank := runStdReader(t, bin, "pdf-render", pdfGroupsFile(before+" /G3 Do")), runStdReader(t, bin, "pdf-render", pdfGroupsFile(before)); with == blank {
		t.Errorf("the page with a knockout group and the page with no group have the same picture, %q", with)
	}
}

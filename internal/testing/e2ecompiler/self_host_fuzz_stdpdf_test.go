package e2ecompiler

import (
	"bytes"
	"compress/lzw"
	"compress/zlib"
	"encoding/ascii85"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The target here feeds hostile bytes to the PDF reader of the standard
// library through tests/fuzz/stdparse.fern. A viewer reads a PDF file from a
// stranger. The reader runs under the output limit of the driver, so a small
// input cannot ask for more than that. Go has no PDF reader. The seeds test
// thus compares each stream with the bytes that Go gave to its own encoder.

// pdfWriter writes a PDF file object by object, and keeps the offset of each.
type pdfWriter struct {
	b       bytes.Buffer
	offsets []int
}

func newPDF() *pdfWriter {
	w := &pdfWriter{offsets: []int{0}}
	w.b.WriteString("%PDF-1.7\n")
	return w
}

func (w *pdfWriter) mark(n int) {
	for len(w.offsets) <= n {
		w.offsets = append(w.offsets, 0)
	}
	w.offsets[n] = w.b.Len()
}

func (w *pdfWriter) object(n int, body string) {
	w.mark(n)
	fmt.Fprintf(&w.b, "%d 0 obj\n%s\nendobj\n", n, body)
}

func (w *pdfWriter) stream(n int, keys string, data []byte) {
	w.mark(n)
	fmt.Fprintf(&w.b, "%d 0 obj\n<< %s /Length %d >>\nstream\n", n, keys, len(data))
	w.b.Write(data)
	w.b.WriteString("\nendstream\nendobj\n")
}

// table gives the file with a cross-reference table and the trailer keys.
func (w *pdfWriter) table(keys string) []byte {
	at := w.b.Len()
	out := append([]byte(nil), w.b.Bytes()...)
	out = fmt.Appendf(out, "xref\n0 %d\n0000000000 65535 f \n", len(w.offsets))
	for _, offset := range w.offsets[1:] {
		kind := 'n'
		if offset == 0 {
			kind = 'f'
		}
		out = fmt.Appendf(out, "%010d 00000 %c \n", offset, kind)
	}
	return fmt.Appendf(out, "trailer\n<< /Size %d %s >>\nstartxref\n%d\n%%%%EOF\n", len(w.offsets), keys, at)
}

func zlibBytes(tb testing.TB, data []byte) []byte {
	var b bytes.Buffer
	zw := zlib.NewWriter(&b)
	zw.Write(data)
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return b.Bytes()
}

// pngUp gives data with the PNG predictor Up for rows of row bytes.
func pngUp(data []byte, row int) []byte {
	var out []byte
	for y := 0; y*row < len(data); y++ {
		out = append(out, 2)
		for x := 0; x < row; x++ {
			above := byte(0)
			if y > 0 {
				above = data[(y-1)*row+x]
			}
			out = append(out, data[y*row+x]-above)
		}
	}
	return out
}

// pdfSeed is a file, and what the reader must give for it. streams has the
// bytes of each stream after its filters, by the number of its object.
type pdfSeed struct {
	name    string
	file    []byte
	objects int
	pages   int
	streams map[int][]byte
	// sums has the length and the CRC-32 of a stream whose bytes Go does
	// not have, in the words of the summary.
	sums map[int]string
	// text is the text of the pages, with a form feed after each page. An
	// empty text is not compared.
	text string
}

// pdfPlain is the data of the streams: text that repeats with a change, so
// the LZW table fills and the codes come to 12 bits.
func pdfPlain() []byte {
	return pdfPlainLines(3000)
}

func pdfPlainLines(count int) []byte {
	var b []byte
	for k := 0; k < count; k++ {
		b = fmt.Appendf(b, "%d 0 m %d %d l S\n", k*7%613, k*13%401, k*k%977)
	}
	return b
}

// pdfPages writes a catalog, a page tree and count pages as the objects 1
// to count+2. Each page has the content stream first+k.
func pdfPages(w *pdfWriter, count, first int) {
	w.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	var kids []string
	for k := 0; k < count; k++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", 3+k))
	}
	w.object(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 200 300] >>", strings.Join(kids, " "), count))
	for k := 0; k < count; k++ {
		w.object(3+k, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Contents %d 0 R >>", first+k))
	}
}

// pdfGoodSeeds gives the files that the reader must accept.
func pdfGoodSeeds(tb testing.TB) []pdfSeed {
	plain := pdfPlain()
	short := []byte("BT /F1 12 Tf (Hello) Tj ET")

	// Each filter that Go has an encoder of, on the same bytes.
	filters := newPDF()
	pdfPages(filters, 2, 5)
	var packed bytes.Buffer
	lw := lzw.NewWriter(&packed, lzw.MSB, 8)
	lw.Write(plain)
	if err := lw.Close(); err != nil {
		tb.Fatal(err)
	}
	a85 := make([]byte, ascii85.MaxEncodedLen(len(plain)))
	a85 = append(a85[:ascii85.Encode(a85, plain)], "~>"...)
	filters.stream(5, "/Filter /FlateDecode", zlibBytes(tb, plain))
	// compress/lzw makes its codes longer one code later than the LZW of
	// TIFF, which is EarlyChange 0 in PDF.
	filters.stream(6, "/Filter /LZWDecode /DecodeParms << /EarlyChange 0 >>", packed.Bytes())
	filters.stream(7, "/Filter /ASCII85Decode", a85)
	filters.stream(8, "/Filter /ASCIIHexDecode", []byte(hex.EncodeToString(short)+">"))
	filters.stream(9, "/Filter [/ASCII85Decode /LZWDecode] /DecodeParms [null << /EarlyChange 0 >>]", append(ascii85Of(packed.Bytes()), "~>"...))
	filters.stream(10, "/Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 16 >>", zlibBytes(tb, pngUp(plain[:16*1000], 16)))
	filters.stream(11, "", short)
	// testdata/pdf/lzw_early.bin is the first 1200 lines of pdfPlain from
	// the LZW encoder of libtiff 4.7.2, which is the LZW of PDF with no
	// parameters. The table fills, and the stream has a clear code.
	early, err := os.ReadFile(filepath.Join("testdata", "pdf", "lzw_early.bin"))
	if err != nil {
		tb.Fatal(err)
	}
	filters.stream(12, "/Filter /LZWDecode", early)

	// The catalog, the tree and the page are in an object stream, and the
	// cross-reference data is a stream with a predictor.
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 200] /Contents 4 0 R >>"}
	var head, body string
	for k, o := range objects {
		head += fmt.Sprintf("%d %d ", k+1, len(body))
		body += o + " "
	}
	streams := newPDF()
	streams.stream(4, "/Filter /FlateDecode", zlibBytes(tb, short))
	streams.stream(5, fmt.Sprintf("/Type /ObjStm /N 3 /First %d /Filter /FlateDecode", len(head)), zlibBytes(tb, []byte(head+body)))
	at := streams.b.Len()
	var rows []byte
	for _, e := range [][3]int{{0, 0, 255}, {2, 5, 0}, {2, 5, 1}, {2, 5, 2}, {1, streams.offsets[4], 0}, {1, streams.offsets[5], 0}, {1, at, 0}} {
		rows = append(rows, byte(e[0]), byte(e[1]>>8), byte(e[1]), byte(e[2]))
	}
	streams.stream(6, "/Type /XRef /Size 7 /W [1 2 1] /Root 1 0 R /Filter /FlateDecode /DecodeParms << /Predictor 12 /Columns 4 >>", zlibBytes(tb, pngUp(rows, 4)))
	withStreams := fmt.Appendf(streams.b.Bytes(), "startxref\n%d\n%%%%EOF\n", at)

	// A second save replaces the content of the page.
	first := newPDF()
	pdfPages(first, 1, 4)
	first.stream(4, "", []byte("q Q"))
	saved := first.table("/Root 1 0 R")
	old := bytes.LastIndex(saved, []byte("xref\n"))
	second := &pdfWriter{offsets: []int{0}}
	second.b.Write(saved)
	second.stream(4, "", short)
	at = second.b.Len()
	updated := fmt.Appendf(second.b.Bytes(), "xref\n4 1\n%010d 00000 n \ntrailer\n<< /Size 5 /Root 1 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", second.offsets[4], old, at)

	// No cross-reference data: the reader finds the objects by a search.
	bare := newPDF()
	pdfPages(bare, 1, 4)
	bare.stream(4, "", short)

	// Text in a simple font, in a composite font with a character map,
	// and in a form.
	words := newPDF()
	words.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	words.object(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	words.object(3, "<< /Type /Page /Parent 2 0 R /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R >> /XObject << /X 9 0 R >> >> >>")
	shows := []byte("BT /F1 12 Tf 72 720 Td [(Hel) -20 (lo) -300 (page)] TJ /F2 12 Tf 0 -14 Td <00010002> Tj ET q 1 0 0 1 0 -40 cm /X Do Q")
	words.stream(4, "", shows)
	words.object(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding << /BaseEncoding /WinAnsiEncoding /Differences [65 /alpha /f_i] >> /FirstChar 32 /LastChar 34 /Widths [278 278 355] >>")
	words.object(6, "<< /Type /Font /Subtype /Type0 /BaseFont /Sans /Encoding /Identity-H /DescendantFonts [7 0 R] /ToUnicode 8 0 R >>")
	words.object(7, "<< /Type /Font /Subtype /CIDFontType2 /DW 1000 /W [1 [500 600] 3 5 250] >>")
	cmap := []byte("1 begincodespacerange <0000> <FFFF> endcodespacerange 1 beginbfchar <0001> <00660066> endbfchar 1 beginbfrange <0002> <0005> <0048> endbfrange")
	words.stream(8, "", cmap)
	form := []byte("BT /F1 10 Tf 72 700 Td (form) Tj ET /X Do")
	words.stream(9, "/Subtype /Form /Matrix [1 0 0 1 0 0]", form)

	// An image with JBIG2 data, and an image with its symbol dictionary in
	// the stream of the shared segments. The rows of an image have the
	// opposite bits of the rows of the page, and 0 bits after each row.
	images := newPDF()
	pdfPages(images, 1, 4)
	images.stream(4, "", short)
	gray := "/Subtype /Image /BitsPerComponent 1 /ColorSpace /DeviceGray /Filter /JBIG2Decode"
	images.stream(5, "/Width 8 /Height 2 "+gray, jbig2Small)
	v, shared, page := jbig2Split(tb)
	var width, height int
	var sum uint32
	if _, err := fmt.Sscanf(v.want, "ok %d %d crc %d", &width, &height, &sum); err != nil {
		tb.Fatalf("the page %q has no size: %v", v.want, err)
	}
	images.stream(6, fmt.Sprintf("/Width %d /Height %d %s /DecodeParms << /JBIG2Globals 7 0 R >>", width, height, gray), page)
	images.stream(7, "", shared)
	// The CRC-32 of a XOR b is the XOR of three sums: of a, of b, and of
	// bytes of 0 of the same length. Here b has a 1 bit for each pixel.
	row := bytes.Repeat([]byte{0xff}, (width+7)/8)
	row[len(row)-1] = byte(0xff << (8*len(row) - width))
	pixels := bytes.Repeat(row, height)
	size := len(pixels)
	opposite := sum ^ crc32.ChecksumIEEE(pixels) ^ crc32.ChecksumIEEE(make([]byte, size))

	return []pdfSeed{
		{name: "words", file: words.table("/Root 1 0 R"), objects: 10, pages: 1, streams: map[int][]byte{4: shows, 8: cmap, 9: form}, text: "Hello page\nffH\nform\f"},
		{name: "filters", file: filters.table("/Root 1 0 R"), objects: 13, pages: 2, streams: map[int][]byte{5: plain, 6: plain, 7: plain, 8: short, 9: plain, 10: plain[:16*1000], 11: short, 12: pdfPlainLines(1200)}},
		{name: "streams", file: withStreams, objects: 7, pages: 1, streams: map[int][]byte{4: short}},
		{name: "update", file: updated, objects: 5, pages: 1, streams: map[int][]byte{4: short}},
		{name: "search", file: bare.b.Bytes(), objects: 5, pages: 1, streams: map[int][]byte{4: short}},
		{name: "images", file: images.table("/Root 1 0 R"), objects: 8, pages: 1, streams: map[int][]byte{4: short, 5: {0xe0, 0xe0}, 7: shared}, sums: map[int]string{6: fmt.Sprintf("%d crc %d", size, opposite)}},
	}
}

// pdfEncryptedSeeds gives the encrypted files of
// tests/stdlib/pdf_encrypted_test.fern, by the name of their constants.
// The reader program opens each with a password of its list.
func pdfEncryptedSeeds(tb testing.TB) map[string][]byte {
	tb.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "stdlib", "pdf_encrypted_test.fern"))
	if err != nil {
		tb.Fatal(err)
	}
	files := map[string][]byte{}
	for _, m := range regexp.MustCompile(`(?m)^const ([A-Z0-9_]+): string = "([A-Za-z0-9+/=]{400,})";$`).FindAllSubmatch(src, -1) {
		file, err := base64.StdEncoding.DecodeString(string(m[2]))
		if err != nil {
			tb.Fatalf("%s: %v", m[1], err)
		}
		files[string(m[1])] = file
	}
	if len(files) != 7 {
		tb.Fatalf("the test has %d encrypted files, want 7", len(files))
	}
	return files
}

func ascii85Of(data []byte) []byte {
	out := make([]byte, ascii85.MaxEncodedLen(len(data)))
	return out[:ascii85.Encode(out, data)]
}

func pdfSeeds(tb testing.TB) [][]byte {
	seeds := [][]byte{{}, []byte("%PDF-1.7\n"), []byte("%PDF-1.7\nstartxref\n0\n%%EOF\n")}
	for _, s := range pdfGoodSeeds(tb) {
		seeds = append(seeds, s.file)
		seeds = append(seeds, damaged(s.file)...)
	}
	encrypted := newPDF()
	pdfPages(encrypted, 1, 4)
	encrypted.stream(4, "", []byte("q Q"))
	encrypted.object(5, "<< /Filter /Standard /V 1 /R 2 >>")
	seeds = append(seeds, encrypted.table("/Root 1 0 R /Encrypt 5 0 R"))
	locked := pdfEncryptedSeeds(tb)
	for _, name := range slices.Sorted(maps.Keys(locked)) {
		seeds = append(seeds, locked[name])
	}
	// A page tree with a loop, and a section that names itself as the
	// section before it.
	loop := newPDF()
	loop.object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	loop.object(2, "<< /Type /Pages /Kids [2 0 R 3 0 R] /Count 9 >>")
	loop.object(3, "<< /Type /Page /Parent 2 0 R /Rotate 90 /MediaBox [0 0 10 10] >>")
	seeds = append(seeds, loop.table(fmt.Sprintf("/Root 1 0 R /Prev %d", loop.b.Len())))
	return seeds
}

// FuzzSelfHostStdPDF feeds hostile bytes to the PDF reader, and reads the
// first objects, streams and pages of a file that it accepts.
func FuzzSelfHostStdPDF(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdPDFReaderSeeds runs each seed in a plain test run. A seed
// must give a summary with exit 0. A file that Go wrote without damage must
// give its count of objects and of pages, each of its streams must have the
// bytes that Go gave to the encoder, and its pages must have their text.
func TestSelfHostStdPDFReaderSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	refused := 0
	for i, in := range pdfSeeds(t) {
		summary := runStdReader(t, bin, "pdf", in)
		switch {
		case strings.HasPrefix(summary, "pdf refused "):
			refused++
		case !strings.HasPrefix(summary, "pdf ok "):
			t.Errorf("seed %d: the summary is %q", i, summary)
		}
	}
	if refused == 0 {
		t.Errorf("the reader refuses no seed")
	}
	// Each encrypted file has the same page and the same text.
	content := []byte("BT /F1 12 Tf 20 50 Td (The page text) Tj ET")
	for name, file := range pdfEncryptedSeeds(t) {
		t.Run(name, func(t *testing.T) {
			summary := runStdReader(t, bin, "pdf", file)
			if !strings.HasPrefix(summary, "pdf ok ") {
				t.Fatalf("the summary is %q", summary)
			}
			if want := fmt.Sprintf("=%d crc %d ", len(content), crc32.ChecksumIEEE(content)); !strings.Contains(summary+" ", want) {
				t.Errorf("no stream is %q in the summary %q", want, summary)
			}
			if want := fmt.Sprintf(" text %d", crc32.ChecksumIEEE([]byte("The page text\f"))); !strings.HasSuffix(summary, want) {
				t.Errorf("the summary %q does not end with %q", summary, want)
			}
		})
	}
	for _, s := range pdfGoodSeeds(t) {
		t.Run(s.name, func(t *testing.T) {
			summary := runStdReader(t, bin, "pdf", s.file)
			if want := fmt.Sprintf("pdf ok %d %d sum ", s.objects, s.pages); !strings.HasPrefix(summary, want) {
				t.Fatalf("the summary is %q, and it does not start with %q", summary, want)
			}
			if want := fmt.Sprintf(" text %d", crc32.ChecksumIEEE([]byte(s.text))); s.text != "" && !strings.HasSuffix(summary, want) {
				t.Errorf("the text of the pages is not %q: the summary %q does not end with %q", s.text, summary, want)
			}
			for n, plain := range s.streams {
				want := fmt.Sprintf(" %d=%d crc %d", n, len(plain), crc32.ChecksumIEEE(plain))
				if !strings.Contains(summary+" ", want+" ") {
					t.Errorf("the stream %d is not %q in the summary %q", n, want, summary)
				}
			}
			for n, sum := range s.sums {
				if want := fmt.Sprintf(" %d=%s ", n, sum); !strings.Contains(summary+" ", want) {
					t.Errorf("the stream %d is not %q in the summary %q", n, want, summary)
				}
			}
		})
	}
}

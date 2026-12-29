package e2ecompiler

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"image/jpeg"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// stdPDFProgram writes one file of std/pdf to stderr in hexadecimal. The
// file has a grey page, an RGB page, a black-and-white page and a JPEG page
// of 5 by 3 pixels.
const stdPDFProgram = `import "std/hex";
import "std/jpeg";
import "std/option";
import "std/pdf";
import "std/result";

function main(): i32 {
  let gray: u8[] = [];
  let rgb: u8[] = [];
  for k in 0..15 {
    gray = gray.append((k * 17) as u8);
    rgb = rgb.append((k * 17) as u8).append((255 - k * 17) as u8).append((k * 5) as u8);
  }
  let Some(g) = pdf.gray_image(5, 3, gray) else { return 1; };
  let Some(c) = pdf.rgb_image(5, 3, rgb) else { return 2; };
  let Some(m) = pdf.mono_image(5, 3, gray, 120) else { return 3; };
  let Ok(file) = jpeg.encode_rgb8(5, 3, rgb, jpeg.options()) else { return 4; };
  let Some(j) = pdf.jpeg_image(file) else { return 5; };
  let pages = [pdf.page(g, 72.0), pdf.page(c, 72.0), pdf.page(m, 72.0), pdf.page_fit(j, 100.0, 80.0, 10.0)];
  eprint("pdf " + hex.encode(pdf.document_with(pages, pdf.Info { title: "Four pages", author: "", creator: "" })));
  return 0;
}
`

// pdfObjects reads a PDF file from its cross-reference table. It gives the
// text of each object from its number to `endobj`, and fails on a table or
// a trailer that the file does not agree with.
func pdfObjects(t *testing.T, file []byte) map[int][]byte {
	t.Helper()
	if !bytes.HasPrefix(file, []byte("%PDF-1.4\n")) || !bytes.HasSuffix(file, []byte("\n%%EOF\n")) {
		t.Fatalf("the file has no header or no end mark")
	}
	m := regexp.MustCompile(`startxref\n(\d+)\n%%EOF\n$`).FindSubmatch(file)
	if m == nil {
		t.Fatalf("the file has no startxref")
	}
	at, _ := strconv.Atoi(string(m[1]))
	table := regexp.MustCompile(`^xref\n0 (\d+)\n`).FindSubmatch(file[at:])
	if table == nil {
		t.Fatalf("startxref %d is not the offset of a table", at)
	}
	count, _ := strconv.Atoi(string(table[1]))
	entries := file[at+len(table[0]):]
	if len(entries) < 20*count || string(entries[:20]) != "0000000000 65535 f \n" {
		t.Fatalf("the table has no entry of object 0")
	}
	objects := map[int][]byte{}
	for n := 1; n < count; n++ {
		entry := string(entries[20*n : 20*n+20])
		if !regexp.MustCompile(`^\d{10} 00000 n \n$`).MatchString(entry) {
			t.Fatalf("entry %d is %q", n, entry)
		}
		offset, _ := strconv.Atoi(entry[:10])
		head := fmt.Sprintf("%d 0 obj\n", n)
		if offset >= len(file) || !bytes.HasPrefix(file[offset:], []byte(head)) {
			t.Fatalf("entry %d has the offset %d, which is not the offset of the object", n, offset)
		}
		end := bytes.Index(file[offset:], []byte("\nendobj\n"))
		if end < 0 {
			t.Fatalf("object %d has no endobj", n)
		}
		objects[n] = file[offset+len(head) : offset+end]
	}
	trailer := string(entries[20*count:])
	if !strings.HasPrefix(trailer, fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n", count, count-1)) {
		t.Fatalf("the trailer is %q", trailer)
	}
	return objects
}

// pdfStream gives the bytes of a stream object, which has the length that
// its dictionary tells.
func pdfStream(t *testing.T, object []byte) []byte {
	t.Helper()
	m := regexp.MustCompile(`/Length (\d+) >>\nstream\n`).FindSubmatchIndex(object)
	if m == nil {
		t.Fatalf("the object is not a stream: %q", object)
	}
	length, _ := strconv.Atoi(string(object[m[2]:m[3]]))
	data := object[m[1]:]
	if len(data) != length+len("\nendstream") || string(data[length:]) != "\nendstream" {
		t.Fatalf("the stream has %d bytes, and its dictionary tells %d", len(data)-len("\nendstream"), length)
	}
	return data[:length]
}

func inflated(t *testing.T, data []byte) []byte {
	t.Helper()
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("zlib: %v", err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("zlib: %v", err)
	}
	return out
}

// TestSelfHostStdPDFReadsBack reads a file of std/pdf with a reader that is
// not Fern code: the table, the length of each stream, the samples through
// compress/zlib, the fax data against the bytes of libtiff, and the JPEG file
// through image/jpeg.
func TestSelfHostStdPDFReadsBack(t *testing.T) {
	cli := buildSelfHostCLI(t)
	var gray, rgb []byte
	for k := 0; k < 15; k++ {
		gray = append(gray, byte(k*17))
		rgb = append(rgb, byte(k*17), byte(255-k*17), byte(k*5))
	}
	// A pixel of 120 or more is a bit of 1, and a row of 5 pixels is one byte.
	// Thus the rows are 0, 0b00011000 and 0b11111000. These are the bytes that
	// libtiff 4.7.2 gives for them in Group 4, where a bit of 0 is black.
	mono := []byte{0x26, 0xa7, 0x0a, 0x30, 0x01, 0x00, 0x10}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, stdPDFProgram, target, "FERN_STRICT_IR=1")
			if code != 0 {
				t.Fatalf("exit = %d\n%s", code, stderr)
			}
			m := regexp.MustCompile(`pdf ([0-9a-f]+)`).FindStringSubmatch(stderr)
			if m == nil {
				t.Fatalf("the program wrote no file\n%s", stderr)
			}
			file, err := hex.DecodeString(m[1])
			if err != nil {
				t.Fatal(err)
			}
			objects := pdfObjects(t, file)
			if len(objects) != 15 {
				t.Fatalf("the file has %d objects, not 15", len(objects))
			}
			if got := string(objects[2]); got != "<< /Type /Pages /Kids [3 0 R 6 0 R 9 0 R 12 0 R] /Count 4 >>" {
				t.Errorf("the page tree is %q", got)
			}
			if got := string(objects[15]); got != "<< /Title (Four pages) >>" {
				t.Errorf("the information is %q", got)
			}
			for k, want := range []string{"q 5 0 0 3 0 0 cm /Im0 Do Q\n", "q 5 0 0 3 0 0 cm /Im0 Do Q\n", "q 5 0 0 3 0 0 cm /Im0 Do Q\n", "q 80 0 0 48 10 16 cm /Im0 Do Q\n"} {
				if got := string(pdfStream(t, objects[4+3*k])); got != want {
					t.Errorf("the contents of page %d are %q, not %q", k+1, got, want)
				}
			}
			for k, want := range [][]byte{gray, rgb} {
				if got := inflated(t, pdfStream(t, objects[5+3*k])); !bytes.Equal(got, want) {
					t.Errorf("the samples of page %d are %v, not %v", k+1, got, want)
				}
			}
			if got := pdfStream(t, objects[11]); !bytes.Equal(got, mono) {
				t.Errorf("the fax data of page 3 are %x, not %x", got, mono)
			}
			for k, want := range []string{
				"/Width 5 /Height 3 /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode",
				"/Width 5 /Height 3 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode",
				"/Width 5 /Height 3 /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /CCITTFaxDecode /DecodeParms << /K -1 /Columns 5 /Rows 3 >>",
				"/Width 5 /Height 3 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode",
			} {
				if !bytes.Contains(objects[5+3*k], []byte("<< /Type /XObject /Subtype /Image "+want+" /Length ")) {
					t.Errorf("the image of page %d is not %q: %q", k+1, want, objects[5+3*k][:120])
				}
			}
			picture, err := jpeg.Decode(bytes.NewReader(pdfStream(t, objects[14])))
			if err != nil {
				t.Fatalf("the JPEG file of page 4: %v", err)
			}
			if b := picture.Bounds(); b.Dx() != 5 || b.Dy() != 3 {
				t.Errorf("the JPEG file of page 4 is %d by %d pixels", b.Dx(), b.Dy())
			}
		})
	}
}

package e2ecompiler

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The targets here feed hostile bytes to three more readers of the standard
// library through tests/fuzz/stdparse.fern: the DNS message reader of
// std/dns, the protobuf reader of std/protobuf, the JPEG decoder of
// std/jpeg and the PNG decoder of std/png. A resolver reads DNS replies from the network, and a program
// decodes the images and the protobuf messages that a peer sends. The DNS
// target encodes each message it decodes and decodes it again, and the two
// decodes must agree. The JPEG target decodes each input with Go's
// image/jpeg as well, and when both accept it the dimensions must agree.

// runStdReader runs one stdparse reader on input under the fuzz budgets and
// gives its summary.
func runStdReader(t *testing.T, bin, reader string, input []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, input, 0o644); err != nil {
		t.Fatal(err)
	}
	r := runUnderBudget(exec.Command(bin, reader, path))
	if failOutsideBudget(t, "stdparse "+reader, r, input) || r.code != 0 {
		t.Fatalf("stdparse %s: exit %d\nstdout: %q\nstderr: %q", reader, r.code, r.stdout, r.stderr)
	}
	return strings.TrimSpace(r.stdout)
}

// dnsName writes a domain name as length-prefixed labels.
func dnsName(name string) []byte {
	var b []byte
	for _, label := range strings.Split(name, ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	return append(b, 0)
}

// dnsMessage writes a header with the given counts and flags, then body.
func dnsMessage(id, flags uint16, qd, an, ns, ar int, body ...[]byte) []byte {
	h := make([]byte, 12)
	binary.BigEndian.PutUint16(h[0:], id)
	binary.BigEndian.PutUint16(h[2:], flags)
	binary.BigEndian.PutUint16(h[4:], uint16(qd))
	binary.BigEndian.PutUint16(h[6:], uint16(an))
	binary.BigEndian.PutUint16(h[8:], uint16(ns))
	binary.BigEndian.PutUint16(h[10:], uint16(ar))
	for _, b := range body {
		h = append(h, b...)
	}
	return h
}

func dnsRR(name []byte, rtype, class uint16, ttl uint32, data []byte) []byte {
	b := append([]byte(nil), name...)
	b = binary.BigEndian.AppendUint16(b, rtype)
	b = binary.BigEndian.AppendUint16(b, class)
	b = binary.BigEndian.AppendUint32(b, ttl)
	b = binary.BigEndian.AppendUint16(b, uint16(len(data)))
	return append(b, data...)
}

func dnsQuestion(name string, qtype uint16) []byte {
	return binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(dnsName(name), qtype), 1)
}

// FuzzSelfHostStdDNS feeds hostile bytes to the DNS message reader, and
// requires a message that it decodes to survive an encode and a second decode.
func FuzzSelfHostStdDNS(f *testing.F) {
	fuzzReaderTarget(f)
}

func dnsSeeds(testing.TB) [][]byte {
	q := dnsQuestion("example.com", 1)
	ptr := []byte{0xc0, 12}
	seeds := [][]byte{
		dnsMessage(0x1234, 0x0100, 1, 0, 0, 0, q),
		dnsMessage(0x1234, 0x8180, 1, 3, 0, 0, q,
			dnsRR(ptr, 1, 1, 300, []byte{93, 184, 216, 34}),
			dnsRR(ptr, 28, 1, 300, bytes.Repeat([]byte{0x20, 0x01}, 8)),
			dnsRR(ptr, 5, 1, 60, dnsName("www.example.org"))),
		dnsMessage(1, 0x8183, 1, 0, 1, 0, q, dnsRR(dnsName("com"), 6, 1, 900, bytes.Repeat([]byte{1}, 22))),
		dnsMessage(2, 0x8180, 1, 1, 0, 1, q, dnsRR(ptr, 12, 1, 1, []byte{3, 'f', 'o', 'o', 0xc0, 12}), dnsRR([]byte{0}, 41, 1232, 0, nil)),
		dnsMessage(3, 0x8180, 1, 1, 0, 0, q, dnsRR([]byte{0xc0, 0x1d}, 1, 1, 1, []byte{1, 2, 3, 4})),
		dnsMessage(4, 0x8180, 1, 1, 0, 0, q, dnsRR([]byte{0xc0, 0xff}, 1, 1, 1, []byte{1, 2, 3, 4})),
		dnsMessage(5, 0x0100, 1, 0, 0, 0, append([]byte{64}, bytes.Repeat([]byte{'a'}, 64)...)),
		dnsMessage(6, 0x0100, 1, 0, 0, 0, bytes.Repeat([]byte{63, 'b'}, 3)),
		dnsMessage(7, 0x0100, 9, 0, 0, 0, q),
		dnsMessage(8, 0x8180, 1, 1, 0, 0, q, dnsRR(ptr, 1, 1, 1, []byte{1, 2, 3})),
		dnsMessage(9, 0xffff, 0, 0, 0, 0),
		dnsMessage(0x1234, 0x0100, 1, 0, 0, 0, []byte{7, 'e', '^', 'a', 'm', 'p', 'l', 'e', 3, 'c', 'o', '.', 0, 0, 1, 0, 1}),
		[]byte{0x12, 0x34},
		{},
	}
	return seeds
}

func dnsRoundTrips(r readerRun) string {
	if strings.Contains(r.summary, "roundtrip broken") {
		return fmt.Sprintf("dns encodes a message it decoded into one that decodes differently: %q\ninput: %x", r.summary, r.input)
	}
	return ""
}

// pbVarint writes one protobuf varint.
func pbVarint(v uint64) []byte {
	return binary.AppendUvarint(nil, v)
}

func pbField(number, wire int, payload []byte) []byte {
	b := pbVarint(uint64(number<<3 | wire))
	if wire == 2 {
		b = append(b, pbVarint(uint64(len(payload)))...)
	}
	return append(b, payload...)
}

// FuzzSelfHostStdProtobuf feeds hostile bytes to the protobuf reader, and the
// length-delimited fields it finds to the reader again.
func FuzzSelfHostStdProtobuf(f *testing.F) {
	fuzzReaderTarget(f)
}

func protobufSeeds(testing.TB) [][]byte {
	inner := append(pbField(1, 0, pbVarint(150)), pbField(2, 2, []byte("hi"))...)
	return [][]byte{
		pbField(1, 0, pbVarint(150)),
		append(append(pbField(1, 0, pbVarint(1<<63)), pbField(2, 2, inner)...), pbField(3, 1, make([]byte, 8))...),
		pbField(4, 5, []byte{1, 2, 3, 4}),
		pbField(5, 2, bytes.Repeat(inner, 50)),
		pbField(6, 3, nil),
		pbField(7, 4, nil),
		pbField(8, 6, nil),
		append(pbVarint(9<<3|2), pbVarint(1<<40)...),
		bytes.Repeat([]byte{0xff}, 11),
		pbField(1, 1, []byte{1, 2, 3}),
		[]byte{0},
		pbVarint(uint64(1) << 32 << 3),
		{},
	}
}

// imageVectorJPEGs reads the encoded JPEG files of tests/stdlib/image_vectors.fern,
// which Pillow wrote.
func imageVectorJPEGs(f testing.TB) [][]byte {
	f.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "image_vectors.fern"))
	if err != nil {
		f.Fatal(err)
	}
	fn := regexp.MustCompile(`(?s)pub function jpeg_\w+\(\): u8\[\] \{\s*\[(.*?)\]\n\}`)
	num := regexp.MustCompile(`(\d+) as u8`)
	var out [][]byte
	for _, m := range fn.FindAllSubmatch(src, -1) {
		var b []byte
		for _, n := range num.FindAllSubmatch(m[1], -1) {
			v, err := strconv.Atoi(string(n[1]))
			if err != nil || v > 255 {
				f.Fatalf("image_vectors.fern: bad byte %q", n[1])
			}
			b = append(b, byte(v))
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		f.Fatal("image_vectors.fern has no JPEG vectors")
	}
	return out
}

// inkVectorJPEGs gives the files of tests/stdlib/jpeg_ink_vectors.fern: files
// with four components, and a file whose components are red, green and blue.
func inkVectorJPEGs(f testing.TB) [][]byte {
	f.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "jpeg_ink_vectors.fern"))
	if err != nil {
		f.Fatal(err)
	}
	var out [][]byte
	for _, m := range regexp.MustCompile(`file: "([^"]+)"`).FindAllSubmatch(src, -1) {
		b, err := base64.StdEncoding.DecodeString(string(m[1]))
		if err != nil {
			f.Fatalf("jpeg_ink_vectors.fern: %v", err)
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		f.Fatal("jpeg_ink_vectors.fern has no JPEG vectors")
	}
	return out
}

// goJPEGs gives JPEG files that Go's encoder wrote: colour gradients at three
// qualities and sizes that are not a multiple of the block size, and gray.
func goJPEGs(f testing.TB) [][]byte {
	f.Helper()
	var out [][]byte
	enc := func(img image.Image, q int) {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: q}); err != nil {
			f.Fatal(err)
		}
		out = append(out, b.Bytes())
	}
	for _, size := range [][2]int{{16, 16}, {33, 17}, {1, 1}, {64, 8}} {
		img := image.NewRGBA(image.Rect(0, 0, size[0], size[1]))
		for y := 0; y < size[1]; y++ {
			for x := 0; x < size[0]; x++ {
				img.Set(x, y, color.RGBA{uint8(x * 7), uint8(y * 13), uint8(x * y), 255})
			}
		}
		for _, q := range []int{10, 75, 100} {
			enc(img, q)
		}
	}
	gray := image.NewGray(image.Rect(0, 0, 24, 9))
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i * 3)
	}
	enc(gray, 80)
	return out
}

// hugeJPEG gives a baseline frame header that declares an image of 65535 by
// 65535 pixels, with no data after it.
func hugeJPEG(base []byte) []byte {
	b := append([]byte(nil), base...)
	for i := 0; i+8 < len(b); i++ {
		if b[i] == 0xff && (b[i+1] == 0xc0 || b[i+1] == 0xc2) {
			b[i+5], b[i+6], b[i+7], b[i+8] = 0xff, 0xff, 0xff, 0xff
			return b
		}
	}
	return b
}

// FuzzSelfHostStdJPEG feeds hostile bytes to the JPEG decoder. When Go's
// image/jpeg and the decoder both accept an input, they must agree on its
// width and height.
func FuzzSelfHostStdJPEG(f *testing.F) {
	fuzzReaderTarget(f)
}

func jpegSeeds(f testing.TB) [][]byte {
	seeds := append(goJPEGs(f), imageVectorJPEGs(f)...)
	seeds = append(seeds, inkVectorJPEGs(f)...)
	base := seeds[0]
	seeds = append(seeds, damaged(base)...)
	seeds = append(seeds,
		hugeJPEG(base),
		exifJPEG(base),
		[]byte{0xff, 0xd8},
		[]byte{0xff, 0xd8, 0xff, 0xd9},
		[]byte{0xff, 0xd8, 0xff, 0xc3, 0, 11, 8, 0, 1, 0, 1, 1, 1, 0x11, 0},
		[]byte{0, 1},
		[]byte{},
	)
	return seeds
}

// exifJPEG is base with EXIF data: the orientation 6, and a place in the
// north and the east.
func exifJPEG(base []byte) []byte {
	be := binary.BigEndian
	data := []byte("MM\x00\x2a\x00\x00\x00\x08")
	entry := func(tag, kind uint16, count uint32, value ...byte) {
		data = be.AppendUint16(data, tag)
		data = be.AppendUint16(data, kind)
		data = be.AppendUint32(data, count)
		data = append(data, value...)
	}
	data = append(data, 0, 2)
	entry(0x0112, 3, 1, 0, 6, 0, 0)
	entry(0x8825, 4, 1, 0, 0, 0, 38)
	data = append(data, 0, 0, 0, 0, 0, 4)
	entry(1, 2, 2, 'N', 0, 0, 0)
	entry(2, 5, 3, 0, 0, 0, 92)
	entry(3, 2, 2, 'E', 0, 0, 0)
	entry(4, 5, 3, 0, 0, 0, 116)
	data = append(data, 0, 0, 0, 0)
	for _, n := range []uint32{48, 1, 51, 1, 30, 1, 2, 1, 17, 1, 40, 1} {
		data = be.AppendUint32(data, n)
	}
	segment := be.AppendUint16([]byte{0xff, 0xe1}, uint16(len(data)+8))
	segment = append(append(segment, "Exif\x00\x00"...), data...)
	return slices.Concat(base[:2], segment, base[2:])
}

func jpegAgreesWithGo(r readerRun) string {
	reader, input := r.reader, r.input
	fields := strings.Fields(r.summary)
	if len(fields) < 4 || fields[1] != "ok" {
		return ""
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(input))
	if err != nil {
		return ""
	}
	if _, err := jpeg.Decode(bytes.NewReader(input)); err != nil {
		return ""
	}
	if want := strconv.Itoa(cfg.Width) + " " + strconv.Itoa(cfg.Height); fields[2]+" "+fields[3] != want {
		return fmt.Sprintf("%s decodes %d bytes as %s by %s, Go decodes them as %s\ninput: %x", reader, len(input), fields[2], fields[3], want, input)
	}
	return ""
}

// FuzzSelfHostStdPNG feeds hostile bytes to the PNG decoder. When Go's
// image/png and the decoder both accept an input, they must agree on its
// dimensions and its pixels.
func FuzzSelfHostStdPNG(f *testing.F) {
	fuzzReaderTarget(f)
}

// goPNGs returns PNG files that Go's encoder wrote: each color type that it
// writes, at 8 and at 16 bits, and a palette of 2 bits.
func goPNGs(f testing.TB) [][]byte {
	f.Helper()
	r := image.Rect(0, 0, 9, 7)
	nrgba, nrgba64 := image.NewNRGBA(r), image.NewNRGBA64(r)
	rgba, rgba64 := image.NewRGBA(r), image.NewRGBA64(r)
	gray, gray16 := image.NewGray(r), image.NewGray16(r)
	pal := image.NewPaletted(r, color.Palette{color.NRGBA{10, 20, 30, 255}, color.NRGBA{200, 0, 0, 128}, color.NRGBA{0, 0, 0, 0}})
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			v, a := uint8(x*29+y*7), uint8(255-x*y*4)
			nrgba.SetNRGBA(x, y, color.NRGBA{v, uint8(y * 31), uint8(x * y), a})
			nrgba64.SetNRGBA64(x, y, color.NRGBA64{uint16(v) * 257, uint16(x * 7000), uint16(y * 9000), uint16(a) * 201})
			rgba.SetRGBA(x, y, color.RGBA{v, uint8(y * 31), uint8(x * y), 255})
			rgba64.SetRGBA64(x, y, color.RGBA64{uint16(v) * 199, uint16(x * 7000), uint16(y * 9000), 0xffff})
			gray.SetGray(x, y, color.Gray{v})
			gray16.SetGray16(x, y, color.Gray16{uint16(v) * 211})
			pal.SetColorIndex(x, y, uint8((x+y)%3))
		}
	}
	var out [][]byte
	for _, img := range []image.Image{nrgba, nrgba64, rgba, rgba64, gray, gray16, pal} {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			f.Fatal(err)
		}
		out = append(out, b.Bytes())
	}
	return out
}

func pngSeeds(f testing.TB) [][]byte {
	seeds := goPNGs(f)
	base := seeds[0]
	seeds = append(seeds, damaged(base)...)
	seeds = append(seeds, base[:8], base[:33], []byte{0, 1}, []byte{})
	return seeds
}

// straight returns the pixels of img as RGBA bytes with straight alpha. A
// sample of 16 bits gives its high byte.
func straight(img image.Image) []byte {
	r := img.Bounds()
	out := make([]byte, 0, 4*r.Dx()*r.Dy())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			switch c := img.At(x, y).(type) {
			case color.NRGBA:
				out = append(out, c.R, c.G, c.B, c.A)
			case color.NRGBA64:
				out = append(out, uint8(c.R>>8), uint8(c.G>>8), uint8(c.B>>8), uint8(c.A>>8))
			case color.Gray:
				out = append(out, c.Y, c.Y, c.Y, 255)
			case color.Gray16:
				out = append(out, uint8(c.Y>>8), uint8(c.Y>>8), uint8(c.Y>>8), 255)
			case color.RGBA64:
				// PNG has no premultiplied alpha, so this color is opaque.
				out = append(out, uint8(c.R>>8), uint8(c.G>>8), uint8(c.B>>8), uint8(c.A>>8))
			default:
				n := color.NRGBAModel.Convert(c).(color.NRGBA)
				out = append(out, n.R, n.G, n.B, n.A)
			}
		}
	}
	return out
}

// pngAgreesWithGo decodes the input with Go's image/png. When both decoders
// accept the file, the dimensions and the pixels must agree.
func pngAgreesWithGo(r readerRun) string {
	fields := strings.Fields(r.summary)
	if len(fields) < 7 || fields[1] != "ok" {
		return ""
	}
	img, err := png.Decode(bytes.NewReader(r.input))
	if err != nil {
		return ""
	}
	pix := straight(img)
	want := fmt.Sprintf("png ok %d %d %d crc %d", img.Bounds().Dx(), img.Bounds().Dy(), len(pix), crc32.ChecksumIEEE(pix))
	if r.summary != want {
		return fmt.Sprintf("%s decodes %d bytes as %q, Go decodes them as %q\ninput: %x", r.reader, len(r.input), r.summary, want, r.input)
	}
	return ""
}

// TestSelfHostStdPNGAgainstGo decodes the files that Go's encoder wrote, and
// requires the dimensions and the pixels that Go reads.
func TestSelfHostStdPNGAgainstGo(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range goPNGs(t) {
		got := runStdReader(t, bin, "png", in)
		if !strings.HasPrefix(got, "png ok ") {
			t.Errorf("file %d: stdparse png gives %q, want a decode", i, got)
			continue
		}
		if fault := pngAgreesWithGo(readerRun{reader: "png", input: in, summary: got}); fault != "" {
			t.Errorf("file %d: %s", i, fault)
		}
	}
}

// FuzzSelfHostStdGIF feeds hostile bytes to the GIF decoder. When Go's
// image/gif and the decoder both accept an input, they must agree on the
// size of its canvas, its frames, their time and their pixels.
func FuzzSelfHostStdGIF(f *testing.F) {
	fuzzReaderTarget(f)
}

// goGIFs returns GIF files that Go's encoder wrote: one image, and an
// animation of three frames with each disposal method.
func goGIFs(f testing.TB) [][]byte {
	f.Helper()
	pal := color.Palette{color.RGBA{}, color.RGBA{200, 30, 30, 255}, color.RGBA{30, 200, 30, 255}, color.RGBA{30, 30, 200, 255}}
	frame := func(r image.Rectangle, step int) *image.Paletted {
		p := image.NewPaletted(r, pal)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				p.SetColorIndex(x, y, uint8((x+step*y)%4))
			}
		}
		return p
	}
	whole := image.Rect(0, 0, 9, 7)
	moving := &gif.GIF{
		Image:     []*image.Paletted{frame(whole, 1), frame(image.Rect(2, 1, 6, 5), 2), frame(image.Rect(0, 3, 9, 7), 3)},
		Delay:     []int{7, 0, 120},
		Disposal:  []byte{gif.DisposalBackground, gif.DisposalPrevious, gif.DisposalNone},
		LoopCount: 2,
	}
	var still, anim bytes.Buffer
	if err := gif.Encode(&still, frame(whole, 1), nil); err != nil {
		f.Fatal(err)
	}
	if err := gif.EncodeAll(&anim, moving); err != nil {
		f.Fatal(err)
	}
	return [][]byte{still.Bytes(), anim.Bytes()}
}

// gifVectors returns the files of tests/stdlib/gif_vectors.fern.
func gifVectors(f testing.TB) [][]byte {
	f.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", "gif_vectors.fern"))
	if err != nil {
		f.Fatal(err)
	}
	var out [][]byte
	for _, m := range regexp.MustCompile(`file: "([A-Za-z0-9+/=]+)"`).FindAllSubmatch(src, -1) {
		file, err := base64.StdEncoding.DecodeString(string(m[1]))
		if err != nil {
			f.Fatal(err)
		}
		out = append(out, file)
	}
	if len(out) == 0 {
		f.Fatal("gif_vectors.fern has no files")
	}
	return out
}

func gifSeeds(f testing.TB) [][]byte {
	seeds := goGIFs(f)
	base := seeds[1]
	seeds = append(seeds, damaged(base)...)
	seeds = append(seeds, base[:6], base[:13], []byte{0, 1}, []byte{})
	for _, file := range gifVectors(f) {
		if len(file) <= fuzzInputLimit/8 {
			seeds = append(seeds, file)
		}
	}
	return seeds
}

// gifControlled reports, for each image of a GIF file that Go accepts,
// whether a graphic control extension comes between the image before it
// and the image.
func gifControlled(in []byte) []bool {
	var out []bool
	seen := false
	at := 13
	if in[10]&0x80 != 0 {
		at += 3 * (2 << (in[10] & 7))
	}
	blocks := func() {
		for in[at] != 0 {
			at += 1 + int(in[at])
		}
		at++
	}
	for at < len(in) && in[at] != 0x3b {
		if in[at] == 0x21 {
			seen = seen || in[at+1] == 0xf9
			at += 2
			blocks()
			continue
		}
		out, seen = append(out, seen), false
		flags := in[at+9]
		at += 10
		if flags&0x80 != 0 {
			at += 3 * (2 << (flags & 7))
		}
		at++
		blocks()
	}
	return out
}

// gifEmptyApplication reports whether the file has an application extension
// with a first block of no bytes. Go reads the blocks after it as part of
// the extension. This decoder, Firefox, Wuffs and giflib end the extension
// there, so the two readings of such a file are different files.
func gifEmptyApplication(in []byte) bool {
	if len(in) < 13 {
		return false
	}
	at := 13
	if in[10]&0x80 != 0 {
		at += 3 * (2 << (in[10] & 7))
	}
	blocks := func() {
		for at < len(in) && in[at] != 0 {
			at += 1 + int(in[at])
		}
		at++
	}
	for at+2 < len(in) && in[at] != 0x3b {
		if in[at] == 0x21 {
			if in[at+1] == 0xff && in[at+2] == 0 {
				return true
			}
			at += 2
			blocks()
			continue
		}
		if at+9 >= len(in) {
			return false
		}
		flags := in[at+9]
		at += 10
		if flags&0x80 != 0 {
			at += 3 * (2 << (flags & 7))
		}
		at++
		blocks()
	}
	return false
}

// gifCanvases returns the canvas after each frame of g, one after the other,
// as RGBA bytes. Go keeps the disposal method of a frame for the frames after
// it. The decoder gives a frame with no graphic control extension no
// disposal method, as the specification of the format does, so this function
// does the same.
func gifCanvases(in []byte, g *gif.GIF) []byte {
	w, h := g.Config.Width, g.Config.Height
	canvas := make([]byte, 4*w*h)
	controlled := gifControlled(in)
	var all []byte
	for i, frame := range g.Image {
		before := append([]byte(nil), canvas...)
		b := frame.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if c := frame.Palette[frame.ColorIndexAt(x, y)].(color.RGBA); c.A != 0 {
					copy(canvas[4*(y*w+x):], []byte{c.R, c.G, c.B, 255})
				}
			}
		}
		all = append(all, canvas...)
		if !controlled[i] {
			continue
		}
		switch g.Disposal[i] {
		case gif.DisposalBackground:
			for y := b.Min.Y; y < b.Max.Y; y++ {
				clear(canvas[4*(y*w+b.Min.X) : 4*(y*w+b.Max.X)])
			}
		case gif.DisposalPrevious:
			canvas = before
		}
	}
	return all
}

// gifAgreesWithGo decodes the input with Go's image/gif. When both decoders
// accept the file, the size of the canvas, the count of the frames, their
// time and their canvases must agree.
func gifAgreesWithGo(r readerRun) string {
	if !strings.HasPrefix(r.summary, "gif ok ") || gifEmptyApplication(r.input) {
		return ""
	}
	g, err := gif.DecodeAll(bytes.NewReader(r.input))
	if err != nil {
		return ""
	}
	time := 0
	for _, d := range g.Delay {
		time += 10 * d
	}
	want := fmt.Sprintf("gif ok %d %d %d %d crc %d ", g.Config.Width, g.Config.Height, len(g.Image), time, crc32.ChecksumIEEE(gifCanvases(r.input, g)))
	if !strings.HasPrefix(r.summary, want) {
		return fmt.Sprintf("%s decodes %d bytes as %q, Go decodes them as %q\ninput: %x", r.reader, len(r.input), r.summary, want, r.input)
	}
	return ""
}

// TestSelfHostStdGIFAgainstGo decodes the files that Go's encoder wrote and
// the vectors, and requires the canvases that Go reads for each file that
// Go accepts.
func TestSelfHostStdGIFAgainstGo(t *testing.T) {
	bin := fuzzStdParse(t)
	written := goGIFs(t)
	compared := 0
	for i, in := range append(written, gifVectors(t)...) {
		got := runStdReader(t, bin, "gif", in)
		if !strings.HasPrefix(got, "gif ok ") {
			t.Errorf("file %d: stdparse gif gives %q, want a decode", i, got)
			continue
		}
		if _, err := gif.DecodeAll(bytes.NewReader(in)); err != nil {
			if i < len(written) {
				t.Errorf("file %d: Go refuses its own file: %v", i, err)
			}
			continue
		}
		compared++
		if fault := gifAgreesWithGo(readerRun{reader: "gif", input: in, summary: got}); fault != "" {
			t.Errorf("file %d: %s", i, fault)
		}
	}
	if compared < 20 {
		t.Errorf("Go accepts %d files, so the comparison covers too few", compared)
	}

	// An application extension with a first block of no bytes ends there.
	still := written[0]
	at := 13
	if still[10]&0x80 != 0 {
		at += 3 * (2 << (still[10] & 7))
	}
	empty := append(append(append([]byte{}, still[:at]...), 0x21, 0xff, 0x00), still[at:]...)
	if !gifEmptyApplication(empty) || gifEmptyApplication(still) {
		t.Fatal("gifEmptyApplication does not find the extension that this test adds")
	}
	if got, want := runStdReader(t, bin, "gif", empty), runStdReader(t, bin, "gif", still); got != want {
		t.Errorf("with an empty application extension before the image, stdparse gif gives %q, want %q", got, want)
	}
}

// TestSelfHostStdJPEGAgainstGo decodes the files that Go's encoder wrote and
// the Pillow vectors, and requires the dimensions that Go reads. It also
// decodes the vectors with four components.
func TestSelfHostStdJPEGAgainstGo(t *testing.T) {
	bin := fuzzStdParse(t)
	for i, in := range append(goJPEGs(t), imageVectorJPEGs(t)...) {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(in))
		if err != nil {
			t.Fatalf("file %d: Go refuses it: %v", i, err)
		}
		got := runStdReader(t, bin, "jpeg", in)
		want := "jpeg ok " + strconv.Itoa(cfg.Width) + " " + strconv.Itoa(cfg.Height) + " "
		if !strings.HasPrefix(got, want) {
			t.Errorf("file %d: stdparse jpeg gives %q, want the prefix %q", i, got, want)
		}
	}
	// Go refuses four components when only the first has more samples, so
	// the size of these files is the size of their vectors.
	for i, in := range inkVectorJPEGs(t) {
		if got := runStdReader(t, bin, "jpeg", in); !strings.HasPrefix(got, "jpeg ok 16 16 ") {
			t.Errorf("ink vector %d: stdparse jpeg gives %q, want a decode of 16 by 16 pixels", i, got)
		}
	}
	if got := runStdReader(t, bin, "jpeg", hugeJPEG(goJPEGs(t)[0])); !strings.HasPrefix(got, "jpeg refused") {
		t.Errorf("a frame of 65535 by 65535 pixels with no data gives %q, want a refusal", got)
	}
}

package e2ecompiler

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The targets here feed hostile bytes to six readers of file formats in the
// standard library through tests/fuzz/stdparse.fern: the cpio archive reader
// of std/cpio, the class file reader of std/classfile, the device tree reader
// of std/fdt, the font reader and rasteriser of std/truetype, the TZif reader
// of std/tz and the CSV reader of std/csv. A program reads these files from a
// disk, a boot loader or a peer. Each summary also reads back what the parse
// gave, because a parse that accepts a bad offset fails at the first read.

// cpioEntry writes one entry of the newc format, or of the format with a
// checksum when magic is 070702.
func cpioEntry(magic, name string, mode uint32, data []byte, check uint32) []byte {
	fields := []uint32{1, mode, 0, 0, 1, 0, uint32(len(data)), 0, 0, 0, 0, uint32(len(name) + 1), check}
	b := []byte(magic)
	for _, f := range fields {
		b = append(b, fmt.Sprintf("%08x", f)...)
	}
	b = append(append(b, name...), 0)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	b = append(b, data...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func cpioArchive(entries ...[]byte) []byte {
	var b []byte
	for _, e := range entries {
		b = append(b, e...)
	}
	return append(b, cpioEntry("070701", "TRAILER!!!", 0, nil, 0)...)
}

func cpioSeeds(testing.TB) [][]byte {
	file := cpioEntry("070701", "etc/motd", 0o100644, []byte("hello\n"), 0)
	huge := cpioEntry("070701", "big", 0o100644, nil, 0)
	copy(huge[6+6*8:], "7fffffff")
	wrap := cpioEntry("070701", "wrap", 0o100644, nil, 0)
	copy(wrap[6+6*8:], "fffffffc")
	name := cpioEntry("070701", "n", 0o100644, nil, 0)
	copy(name[6+11*8:], "ffffffff")
	return [][]byte{
		{},
		cpioArchive(),
		cpioArchive(cpioEntry("070701", "etc", 0o040755, nil, 0), file, cpioEntry("070701", "etc/link", 0o120777, []byte("motd"), 0)),
		cpioArchive(cpioEntry("070702", "sum", 0o100644, []byte("ab"), 'a'+'b')),
		cpioArchive(cpioEntry("070702", "sum", 0o100644, []byte("ab"), 1)),
		cpioArchive(cpioEntry("070701", "../../up", 0o100644, []byte("x"), 0), cpioEntry("070701", "/abs//./x", 0o100644, nil, 0)),
		// No trailer, a size beyond the bytes, a size that wraps with its
		// padding, a name size beyond the bytes, and a field that is not
		// hexadecimal.
		file,
		cpioArchive(huge),
		cpioArchive(wrap),
		cpioArchive(name),
		[]byte(strings.Replace(string(cpioArchive(file)), "00000001", "0000000g", 1)),
	}
}

// fdtBlob writes a flattened device tree of version 17 with the given
// structure block and strings block.
func fdtBlob(structure, names []byte) []byte {
	const header = 40
	b := make([]byte, header+16)
	be := binary.BigEndian
	be.PutUint32(b[0:], 0xd00dfeed)
	be.PutUint32(b[4:], uint32(header+16+len(structure)+len(names)))
	be.PutUint32(b[8:], header+16)
	be.PutUint32(b[12:], uint32(header+16+len(structure)))
	be.PutUint32(b[16:], header)
	be.PutUint32(b[20:], 17)
	be.PutUint32(b[24:], 16)
	be.PutUint32(b[32:], uint32(len(names)))
	be.PutUint32(b[36:], uint32(len(structure)))
	return append(append(b, structure...), names...)
}

func fdtWord(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func fdtPadded(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func fdtNode(name string, body ...[]byte) []byte {
	b := append(fdtWord(1), fdtPadded(append([]byte(name), 0))...)
	for _, part := range body {
		b = append(b, part...)
	}
	return append(b, fdtWord(2)...)
}

func fdtProp(nameOffset uint32, data []byte) []byte {
	b := append(fdtWord(3), fdtWord(uint32(len(data)))...)
	return append(append(b, fdtWord(nameOffset)...), fdtPadded(append([]byte(nil), data...))...)
}

func fdtSeeds(testing.TB) [][]byte {
	names := []byte("compatible\x00reg\x00#address-cells\x00#size-cells\x00")
	const compatible, reg, addressCells, sizeCells = 0, 11, 15, 30
	cells := func(vs ...uint32) []byte {
		var b []byte
		for _, v := range vs {
			b = append(b, fdtWord(v)...)
		}
		return b
	}
	uart := fdtNode("uart@9000000", fdtProp(compatible, []byte("arm,pl011\x00arm,primecell\x00")), fdtProp(reg, cells(0, 0x9000000, 0, 0x1000)))
	root := fdtNode("", fdtProp(addressCells, cells(2)), fdtProp(sizeCells, cells(2)), uart)
	tree := append(root, fdtWord(9)...)
	deep := fdtWord(9)
	for range 40 {
		deep = append(fdtNode("n", deep[:len(deep)-4]), fdtWord(9)...)
	}
	short := fdtBlob(tree, names)
	binary.BigEndian.PutUint32(short[4:], 16)
	beyond := fdtBlob(tree, names)
	binary.BigEndian.PutUint32(beyond[8:], 0xfffffff0)
	strings := fdtBlob(tree, names)
	binary.BigEndian.PutUint32(strings[12:], 0x7fffffff)
	return [][]byte{
		{},
		fdtBlob(append(fdtNode(""), fdtWord(9)...), nil),
		fdtBlob(tree, names),
		fdtBlob(deep, names),
		// A property whose length is beyond the block, one whose name is
		// beyond the strings, cells of a count that the property does not
		// hold, and a tree with no end.
		fdtBlob(append(fdtNode("", append(fdtWord(3), cells(0xfffffffc, reg)...)), fdtWord(9)...), names),
		fdtBlob(append(fdtNode("", fdtProp(0x7fffffff, cells(1))), fdtWord(9)...), names),
		fdtBlob(append(fdtNode("", fdtProp(addressCells, cells(0xffffffff)), fdtProp(sizeCells, cells(0x40000000)), fdtProp(reg, cells(1, 2, 3))), fdtWord(9)...), names),
		fdtBlob(root, names),
		short, beyond, strings,
	}
}

// classFile writes a class file with the given constant pool entries after
// the count, and the bytes that follow the pool.
func classFile(count uint16, pool, rest []byte) []byte {
	b := []byte{0xca, 0xfe, 0xba, 0xbe, 0, 0, 0, 52}
	b = binary.BigEndian.AppendUint16(b, count)
	return append(append(b, pool...), rest...)
}

func classUTF8(s string) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{1}, uint16(len(s))), s...)
}

func classSeeds(testing.TB) [][]byte {
	u16 := func(vs ...uint16) []byte {
		var b []byte
		for _, v := range vs {
			b = binary.BigEndian.AppendUint16(b, v)
		}
		return b
	}
	// 1 the class name, 2 its class, 3 Object, 4 its class, 5 a field name,
	// 6 a field descriptor, 7 a method name, 8 a method descriptor,
	// 9 ConstantValue, 10 an int.
	var pool []byte
	pool = append(pool, classUTF8("p/Thing")...)
	pool = append(pool, 7, 0, 1)
	pool = append(pool, classUTF8("java/lang/Object")...)
	pool = append(pool, 7, 0, 3)
	pool = append(pool, classUTF8("LIMIT")...)
	pool = append(pool, classUTF8("I")...)
	pool = append(pool, classUTF8("run")...)
	pool = append(pool, classUTF8("([Ljava/lang/String;J)V")...)
	pool = append(pool, classUTF8("ConstantValue")...)
	pool = append(pool, 3, 0, 0, 0, 42)
	field := append(u16(0x19, 5, 6, 1), append(u16(9), append([]byte{0, 0, 0, 2}, u16(10)...)...)...)
	method := u16(0x9, 7, 8, 0)
	body := append(u16(0x21, 2, 4, 1, 4, 1), field...)
	body = append(append(body, u16(1)...), method...)
	body = append(body, u16(0)...)
	whole := classFile(11, pool, body)
	// A long takes two slots of the pool.
	wide := classFile(4, append([]byte{5, 0, 0, 0, 0, 0, 0, 0, 7}, classUTF8("x")...), u16(0x21, 3, 3, 0, 0, 0, 0))
	seeds := [][]byte{
		{},
		{0xca, 0xfe, 0xba, 0xbe},
		whole,
		wide,
		classFile(0, nil, u16(0x21, 1, 1, 0, 0, 0, 0)),
		classFile(0xffff, pool, body),
		// A class index that is not in the pool, one that names an int, an
		// attribute length beyond the bytes, and counts with no members.
		classFile(11, pool, u16(0x21, 60, 4, 0, 0, 0, 0)),
		classFile(11, pool, u16(0x21, 10, 4, 0, 0, 0, 0)),
		classFile(11, pool, append(u16(0x21, 2, 4, 0, 1, 0x19, 5, 6, 1, 9), 0xff, 0xff, 0xff, 0xf0)),
		classFile(11, pool, u16(0x21, 2, 4, 0xffff, 0xffff, 0xffff)),
		classFile(2, append(binary.BigEndian.AppendUint16([]byte{1}, 0xffff), 'a'), nil),
	}
	for cut := 9; cut < len(whole); cut += 13 {
		seeds = append(seeds, whole[:cut])
	}
	return seeds
}

// tzifBlock writes one data block of a TZif file: transitions at the given
// times, two local time types, and the names.
func tzifBlock(version byte, width int, times []int64, types []byte, names string, counts ...uint32) []byte {
	b := make([]byte, 44)
	copy(b, "TZif")
	b[4] = version
	header := []uint32{0, 0, 0, uint32(len(times)), 2, uint32(len(names))}
	copy(header, counts)
	for i, v := range header {
		binary.BigEndian.PutUint32(b[20+4*i:], v)
	}
	for _, at := range times {
		if width == 4 {
			b = binary.BigEndian.AppendUint32(b, uint32(at))
		} else {
			b = binary.BigEndian.AppendUint64(b, uint64(at))
		}
	}
	b = append(b, types...)
	b = binary.BigEndian.AppendUint32(b, 3600)
	b = append(b, 0, 0)
	b = binary.BigEndian.AppendUint32(b, 7200)
	b = append(b, 1, 4)
	return append(b, names...)
}

func tzifSeeds(testing.TB) [][]byte {
	names := "CET\x00CEST\x00"
	times := []int64{1000, 2000, 1 << 40}
	v1 := tzifBlock(0, 4, times[:2], []byte{1, 0}, names)
	v2 := func(footer string, types []byte, counts ...uint32) []byte {
		b := append(v1, tzifBlock('2', 8, times, types, names, counts...)...)
		return append(b, footer...)
	}
	seeds := [][]byte{
		{},
		[]byte("TZif"),
		v1,
		v2("\nCET-1CEST,M3.5.0,M10.5.0/3\n", []byte{1, 0, 1}),
		v2("\n<+0330>-3:30\n", []byte{1, 0, 1}),
		v2("", []byte{1, 0, 1}),
		// A type index and a name index that are not in their tables, times
		// that are not in order, a rule with no end, and counts beyond the
		// bytes.
		v2("\nCET-1\n", []byte{1, 9, 255}),
		tzifBlock(0, 4, []int64{2000, 1000}, []byte{0, 1}, "C"),
		v2("\nCET-1CEST,M13.9.9/99999999999,J0\n", []byte{1, 0, 1}),
		v2("\n"+strings.Repeat("<", 600), []byte{1, 0, 1}),
		tzifBlock(0, 4, nil, nil, names, 0xffffffff, 0xffffffff, 0xffffffff, 0xffffffff, 0xffffffff, 0xffffffff),
		tzifBlock(0, 4, times[:2], []byte{1, 0}, names, 0, 0, 0, 0x7fffffff),
		tzifBlock(0, 4, times[:2], []byte{1, 0}, names, 0, 0, 1<<28),
	}
	// A zone of the host, when it has one below the input limit.
	for _, zone := range []string{"Europe/London", "America/New_York", "Asia/Kolkata"} {
		if b, err := os.ReadFile("/usr/share/zoneinfo/" + zone); err == nil && len(b) <= fuzzInputLimit {
			seeds = append(seeds, b)
		}
	}
	return seeds
}

// fontSeedFiles are fonts of the tree. Each is above the input limit of a
// fuzz run, so the seeds are their first bytes and their table directories.
var fontSeedFiles = [][]string{
	{"examples", "android", "paper", "testfonts", "Roboto-Regular.ttf"},
	{"site", "src", "assets", "fonts", "card", "ibm-plex-mono-500.ttf"},
}

func readFont(tb testing.TB, parts []string) []byte {
	b, err := os.ReadFile(e2eharness.RepoPath(parts...))
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func truetypeSeeds(tb testing.TB) [][]byte {
	seeds := [][]byte{{}, {0, 1, 0, 0}, {0, 1, 0, 0, 0xff, 0xff, 0, 0, 0, 0, 0, 0}}
	for _, parts := range fontSeedFiles {
		font := readFont(tb, parts)
		tables := int(binary.BigEndian.Uint16(font[4:]))
		directory := 12 + 16*tables
		seeds = append(seeds, font[:directory], font[:fuzzInputLimit], font[:fuzzInputLimit/4])
		// Each table at offset 0, at the end, and beyond the end of the
		// first bytes of the font.
		for _, offset := range []uint32{0, uint32(fuzzInputLimit/4 - 4), 0xfffffff0} {
			moved := append([]byte(nil), font[:fuzzInputLimit/4]...)
			for k := 0; k < tables; k++ {
				binary.BigEndian.PutUint32(moved[12+16*k+8:], offset)
			}
			seeds = append(seeds, moved)
		}
	}
	seeds = append(seeds, vectorFonts(tb, "bitmap_vectors.fern", `\n  "([A-Za-z0-9+/=]+)"\n`)...)
	return append(seeds, vectorFonts(tb, "shape_vertical_vectors.fern", `, "([A-Za-z0-9+/=]{100,})"\]`)...)
}

// vectorFonts returns the fonts of the file name of tests/stdlib, whose
// base64 is the group of pattern: fonts with color bitmaps and no outlines,
// or fonts with metrics for vertical lines.
func vectorFonts(tb testing.TB, name, pattern string) [][]byte {
	tb.Helper()
	src, err := os.ReadFile(e2eharness.RepoPath("tests", "stdlib", name))
	if err != nil {
		tb.Fatal(err)
	}
	var out [][]byte
	for _, m := range regexp.MustCompile(pattern).FindAllSubmatch(src, -1) {
		font, err := base64.StdEncoding.DecodeString(string(m[1]))
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, font)
	}
	if len(out) == 0 {
		tb.Fatal(name + " has no fonts")
	}
	return out
}

func csvSeeds(testing.TB) [][]byte {
	var seeds [][]byte
	for _, s := range []string{
		"", "a,b,c\n", "a,b\r\nc,d\r\n", "\"q,1\",\"two\nlines\",\"a \"\"b\"\"\"\n", ",,\n\n,\n",
		"\"open", "a\"b", "\"a\"b", "a\rb", "\xff,\xc3\n", "é,日本\n", strings.Repeat("a,", 2000), strings.Repeat("\"\"", 999),
	} {
		seeds = append(seeds, []byte(s))
	}
	return seeds
}

// csvRoundTrips requires that a document the reader accepts gives the same
// rows after the writer and a second read.
func csvRoundTrips(r readerRun) string {
	if strings.HasPrefix(r.summary, "csv ok ") && !strings.HasSuffix(r.summary, " same") {
		return fmt.Sprintf("csv reads %d bytes, and the rows change after serialize and a second parse: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	return ""
}

func FuzzSelfHostStdCpio(f *testing.F) {
	fuzzReaderTarget(f)
}

func FuzzSelfHostStdClassFile(f *testing.F) {
	fuzzReaderTarget(f)
}

func FuzzSelfHostStdFdt(f *testing.F) {
	fuzzReaderTarget(f)
}

// shaperAgrees checks that the summary of the truetype reader reports no
// difference between a prepared shaper or a character table and the search
// that each one replaces.
func shaperAgrees(r readerRun) string {
	if strings.HasPrefix(r.summary, "truetype differs") {
		return r.summary
	}
	return ""
}

func FuzzSelfHostStdTrueType(f *testing.F) {
	fuzzReaderTarget(f)
}

func FuzzSelfHostStdTZif(f *testing.F) {
	fuzzReaderTarget(f)
}

func FuzzSelfHostStdCSV(f *testing.F) {
	fuzzReaderTarget(f)
}

// utf16Of gives the text in UTF-16 with a byte order mark. The text has
// only ASCII characters.
func utf16Of(text string, big bool) []byte {
	out := []byte{0xFF, 0xFE}
	if big {
		out = []byte{0xFE, 0xFF}
	}
	for _, b := range []byte(text) {
		if big {
			out = append(out, 0, b)
		} else {
			out = append(out, b, 0)
		}
	}
	return out
}

func xmlSeeds(testing.TB) [][]byte {
	var many strings.Builder
	for i := range 40 {
		fmt.Fprintf(&many, " a%d=\"%d\" p:a%d=\"\"", i, i, i)
	}
	seeds := [][]byte{
		utf16Of(`<?xml version="1.0" encoding="UTF-16"?><a b="c">d&lt;</a>`, false),
		utf16Of(`<a>big</a>`, true),
		[]byte("\xef\xbb\xbf<a/>"),
		[]byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><a b=\"\xe9\">\xfc</a>"),
		[]byte("<a>\xff</a>"),
	}
	for _, s := range []string{
		"<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>\n<!DOCTYPE a PUBLIC \"-//X//Y\" \"a.dtd\" [\n<!ENTITY e \"v\">\n<!ENTITY m \"<b/>\">\n<!ENTITY % p SYSTEM \"x\">\n<!ELEMENT a ANY>\n<!ATTLIST a x CDATA #IMPLIED>\n]>\n<!-- c -->\n<a xmlns=\"urn:one\" xmlns:p=\"urn:two\" p:x=\"1&e;\" x='2 &#9;&#10;\t\n'><p:b xml:lang=\"en\">t&amp;&#65;&#x42;&e;<![CDATA[c<&]]]]><![CDATA[>]]><!--c--><?p d?></p:b><c xmlns=\"\"/>\r\n</a>\n<?end?>\n",
		"<a xmlns:p=\"u\"" + many.String() + "><p:b/></a>",
		"<html><body>&nbsp;&copy;&eacute;&NotEqualTilde;</body></html>",
		"<a:b:c x:y:z=\"1\" xmlns:xmlns=\"u\"><:d/></a:b:c>",
		strings.Repeat("<e>", 70) + strings.Repeat("</e>", 70),
		strings.Repeat("<e>", 5000),
		"<!DOCTYPE a [<!ENTITY e \"" + strings.Repeat("x", 3000) + "\">]><a>" + strings.Repeat("&e;", 600) + "</a>",
		"", "<a>", "<a></b>", "<a b=\"1\" b=\"2\"/>", "<a>&e;</a>", "<a>]]></a>", "<a><!-- -- --></a>", "<p:a/>", "<a xmlns:p=\"\"/>",
		"<a>\x01</a>", "<a>\ufffe</a>", "<?xml version=\"1.0\" encoding=\"x-none\"?><a/>", "<?xml version=\"1.0\" encoding=\"UTF-16\"?><a/>",
	} {
		seeds = append(seeds, []byte(s))
	}
	return seeds
}

// xmlRoundTrips requires that a document the reader accepts gives the same
// document after a write and a second read, with each set of options.
func xmlRoundTrips(r readerRun) string {
	if strings.Contains(r.summary, " different") {
		return fmt.Sprintf("xml reads %d bytes, and the document changes after a write and a second parse: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	return ""
}

// FuzzSelfHostStdXML feeds hostile documents to the XML parser of std/xml,
// with namespaces and without them.
func FuzzSelfHostStdXML(f *testing.F) {
	fuzzReaderTarget(f)
}

func cssSeeds(testing.TB) [][]byte {
	seeds := [][]byte{
		utf16Of(`a{b:c}`, false),
		utf16Of(`a{b:c}`, true),
		[]byte("\xef\xbb\xbfa{b:c}"),
		[]byte("@charset \"windows-1252\";a{b:'\xe9'}"),
		[]byte("a{b:'\xff'}"),
		{0, '{', '}', '@', 0, '{', '}', '.', 0, '{', '}'},
	}
	for _, s := range []string{
		"@namespace svg 'http://www.w3.org/2000/svg';\n@namespace 'http://www.w3.org/1999/xhtml';\nsvg|a > b ~ c + d e:not(.f, #g)[h|='i' i]:nth-child(2n + 1)::before, *|* { j: k !important; l: url(m) }",
		"@import url(a.css) screen;@import 'b.css';@media (min-width: 30em) { @supports (display: grid) { c { d: e } } }\n@font-face { font-family: f; src: url('g.woff') }\n@page :first { margin: 1in }",
		"a { b: 'c\\\nd'; e: \\66 oo; f: rgb(1, 2, 3); --g: { h: [i] }; j: k ! important }/* l */<!-- m { n: o } -->",
		":lang(en):root:empty:link:first-child:nth-last-of-type(-n+3):only-child,[a~=b],[c^=d],[e$=f],[g*=h s],#i.j.k{}",
		"a{b:'x\ny;c:d;e:f}g{h:url(i j);k:l}m{n:url( 'o' )}p{q:r;;s:t;u}v{w:x}}y{z:0}",
		"@media x{" + strings.Repeat("@media y{", 300) + "a{b:c}",
		strings.Repeat("a,", 400) + "a{" + strings.Repeat("b:c;", 400) + "}",
		"a{b:" + strings.Repeat("([{", 300) + "}",
		strings.Repeat(":not(", 200) + "a" + strings.Repeat(")", 200) + "{}",
		"", "a", "a{", "a{b", "a{b:", "@", "@a", "@a{", "}", "{}", "a{}}b{}", "/*", "a{b:c/*", "a\\", "a{b:\\", "\\{}", "#1{}", ".1{}", "a||b{}", "a>{}", ">a{}",
		":nth-child(){}", ":nth-child(n-){}", ":nth-child(99999999999999999999n+99999999999999999999){}", ":not(){}", ":not(a b){}", "::a::b{}", "::before:hover{}",
		"[a{}", "[a=]{}", "[a='b' x]{}", "x|a{}", "@namespace;a{}", "@charset \"utf-8\";a{}", "@import;", "@media{", "@font-face{a:b",
		"p{a:1}.b{a:2!important}#b{a:3}div p{a:4}.a>p+p{a:5}body.c li~li.a{a:6}*{a:7}ul p,html a[href]{a:8}p,.b,#a{a:9}.z p{a:10}a:not(.c){a:11}",
		"@media (width>=30em) and (not (height<10px)){p{a:1}}@media print,(orientation:landscape){li{a:2}}@media not all{a{a:3}}@media ((((x)))) or (color){div{a:4}}",
		"@supports (a:b) and ((c:d) or (not (e:fg))){p{a:1}}@supports selector(a>b){li{a:2}}@supports not (x:y){@media screen{a{a:3!important}}}@supports (((({p{a:4}}",
		"a{b:\";!\";c:'<!>!'}[d='>!']{e:\"}!\"}",
		"a{margin:1px 2em 3% auto;padding:0;border:thin solid hsl(120 100% 50% / .5);border-left:0;border-color:red #abc rgb(1,2,3) transparent;font:italic small-caps bold condensed 12px/1.5 'A B', serif}",
		"a{list-style:square inside url(a.png);background:url(a.png) no-repeat #fff left top fixed;margin:inherit;font:caption;border:1px var(--a);background:red, blue;width:calc(1px + 2em);color:#12345}",
		"body{font:italic 20px/150% serif;color:navy;margin:1em;--a:2em;text-indent:2em}p{font-size:1.5rem;line-height:2em;margin:inherit;color:initial;top:1px}a{font-size:smaller;color:unset;margin:unset;top:inherit}",
		"li{font-size:larger!important;color:revert;display:revert-layer}ul{font-size:200%;text-shadow:1em 1ch 2ex red;letter-spacing:.1rem}*{font-size:bad;font-size:-1px;font-size:calc(1em + 1px);INHERIT:inherit}html{font-size:10vw;font-size:inherit}",
	} {
		seeds = append(seeds, []byte(s))
	}
	return seeds
}

// cssRereads requires that each selector and each declaration of a style
// sheet reads again from its text as it is, and that a longhand declaration
// of a shorthand is not a shorthand. It also requires that the styler gives
// the declarations of the cascade with no index, and that the style of an
// element has the value of its last declaration.
func cssRereads(r readerRun) string {
	if strings.Contains(r.summary, " unstyled") {
		return fmt.Sprintf("css reads %d bytes, and the style of an element does not have the value of its last declaration: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	if strings.Contains(r.summary, " unlike") {
		return fmt.Sprintf("css reads %d bytes, and the styler and the cascade with no index give different declarations: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	if strings.Contains(r.summary, " different") {
		return fmt.Sprintf("css reads %d bytes, and a selector, a declaration or a longhand declaration changes in a second read: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	return ""
}

// FuzzSelfHostStdCSS feeds hostile style sheets to the CSS parser of std/css.
func FuzzSelfHostStdCSS(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdCSSCost runs the CSS reader on texts that are made to cost
// much. Each text has 200000 parts. A run must give the count of the rules
// of the text inside the budgets of a fuzz run.
func TestSelfHostStdCSSCost(t *testing.T) {
	bin := fuzzStdParse(t)
	const n = 200000
	many := func(part string) string { return strings.Repeat(part, n) }
	numbered := func(count int, format string) string {
		var b strings.Builder
		for i := 0; i < count; i++ {
			fmt.Fprintf(&b, format, i)
		}
		return b.String()
	}
	for _, c := range []struct {
		name, text string
		rules      int
	}{
		{"open parentheses", many("("), 0},
		{"open braces", many("{"), 0},
		{"open brackets", many("[") + "{}", 0},
		{"open negations", many(":not(") + "{}", 0},
		{"a value of open parentheses", "a{b:" + many("("), 1},
		{"a value of open blocks", "a{b:" + many("{[(") + "}", 1},
		{"open style rules", many("a{"), 1},
		{"open media rules", many("@media x{") + "a{b:c}", n + 1},
		{"close braces", many("}") + "a{}", 0},
		{"a comment with no end", "/*" + many("*"), 0},
		{"a string with no end", "a{b:'" + many(`\'`), 1},
		{"a name of backslashes", many(`\`) + "{}", 1},
		{"rules", many("a{b:c}"), n},
		{"selectors", many("a,") + "a{}", 1},
		{"declarations", "a{" + many("b:c;") + "}", 1},
		{"statements", many("@a;") + "b{}", 1},
		{"compound selectors", many("a ") + "{}", 0},
		{"pieces of a compound selector", "a" + many(".b") + "{}", 1},
		{"rules for one element", many("p{b:c}"), n},
		{"selectors for one element", many("p,") + "p{b:c}", 1},
		{"declarations for one element", "p{" + many("b:c;") + "}", 1},
		{"rules with an element above", many("div p{b:c}"), n},
		{"a media query in parentheses", "@media " + many("(") + "color" + many(")") + "{a{}}", 2},
		{"a media query of negations", "@media " + many("(not ") + "(color)" + many(")") + "{a{}}", 2},
		{"media queries", "@media " + many("x,") + "x{a{}}", 2},
		{"a condition in parentheses", "@supports " + many("(") + "a:b" + many(")") + "{a{}}", 2},
		{"a condition of terms", "@supports (a:b)" + many(" and (a:b)") + "{a{}}", 2},
		{"the sides of a margin", "a{margin:" + many("1px ") + "}", 1},
		{"the parts of a font", "a{font:" + many("normal ") + "}", 1},
		{"the family of a font", "a{font:1px " + many("a, ") + "b}", 1},
		{"the parts of a background", "a{background:" + many("repeat ") + "}", 1},
		{"the arguments of a colour", "a{color:rgb(" + many("1 ") + ")}", 1},
		{"shorthand declarations", "a{" + many("border:1px solid red;") + "}", 1},
		{"shorthand declarations for one element", "p{" + many("border:1px solid red;") + "}", 1},
		{"properties for one element", "p{" + numbered(n, "a%d:c;") + "}", 1},
		{"inherited properties for each element", "html{" + numbered(n, "--a%d:c;") + "}", 1},
		{"properties with the value of the parent", "body{" + numbered(n/2, "a%d:1em;") + "}div{" + numbered(n/2, "a%d:inherit;") + "}", 2},
		{"font sizes for one element", "p{" + many("font-size:1.01em;") + "}", 1},
		{"the lengths of an inherited value", "body{text-shadow:" + many("1em ") + "}", 1},
		{"keywords for each origin", "p{" + many("color:revert;color:inherit;color:initial;") + "}", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			summary := runStdReader(t, bin, "css", []byte(c.text))
			if !strings.HasPrefix(summary, fmt.Sprintf("css ok %d crc ", c.rules)) || !strings.HasSuffix(summary, " same") {
				t.Errorf("the text has %d rules, and the summary is %q", c.rules, summary)
			}
		})
	}
}

// flowPage is a document with the body `body`.
func flowPage(body string) string {
	return `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head><body>` + body + `</body></html>`
}

// fixedPage is a document with the body `body` that is one page of 400 by 600
// CSS pixels with a fixed layout.
func fixedPage(body string) string {
	return strings.Replace(flowPage(body), "<head>", `<head><meta name="viewport" content="width=400, height=600"/>`, 1)
}

// flowSeeds gives inputs of std/epub/flow: a style sheet, a byte of 0, and a
// document.
func flowSeeds(testing.TB) [][]byte {
	var seeds [][]byte
	for _, s := range [][2]string{
		{"", "<h1>Chapter  1</h1><p>The <em>first</em>\n line.</p><p>Second.</p>"},
		{"div{margin:10px 0;padding:5px 7px;border:2px solid} .n{border:none;padding:0} p{margin:12px 3px}", "<div><p>one</p></div><div class='n'><p>two</p><div><p>three</p></div></div><p>four</p>"},
		{".a{margin:5px 0 -20px;border-bottom:1px solid} .b{margin:10px 0 40px} p{margin:-20px 0 0}", "<div class='a'><div></div><div class='a'><div class='b'><div></div></div></div></div><p>t</p>"},
		{".a{width:200px;margin:0 auto} .b{width:50%;margin-left:auto} .e{margin:0 10%;padding:0 5%}", "<p class='a'>a</p><div class='e'><p>e</p><p class='b'>f</p></div>"},
		{".pre{white-space:pre} .line{white-space:pre-line} .c{text-transform:capitalize}", "<p>  a   b \n c  </p><p class='pre'>  a  \n c </p><p class='line'> a \n c</p><p class='c'>one <b>t</b>wo</p>"},
		{"ol{list-style-type:upper-roman} .g{list-style-type:lower-greek}", "<ul><li>a</li><li>b<ol start='3998'><li>c</li><li value='-2'>d</li><li>e</li></ol></li><li></li></ul><ol class='g'><li><p>f</p></li></ol>"},
		{"img.b{display:block;margin:10px auto} hr{width:50%}", "<p>one<br/>two <img src='a.png' alt='A' width='5'/></p><img class='b' src='b.png' height='20'/><hr/><svg xmlns='http://www.w3.org/2000/svg'><text>t</text></svg>"},
		{"p{font:italic small-caps 300 20px/1.5 'A B', serif;color:#123456;letter-spacing:.1em;text-indent:5%} b{font-weight:bolder}", "<p lang='en' id='p'>a<b>b<b>c</b></b><a href='x#y'>d <sup>e</sup></a> f</p>"},
		{".a{break-before:page} .k{break-inside:avoid;widows:3;orphans:4} h2{break-after:avoid}", "<h2>a</h2><p>b</p><div class='k'><p>c</p><p class='a'>d</p></div>"},
		{"", "<table><caption>cap</caption><tr><th>h</th><td>a <b>b</b></td></tr></table><ruby>a<rt>b</rt></ruby><script>x</script>"},
		{"p{margin:1e30px -1e30px;padding:1e308px;text-indent:1e308%;font-size:1e308px;line-height:1e308;width:1e308px} div{margin:-1e308px;height:1e308px}", "<p>a <b>b</b></p><div></div><img src='x' width='1e308' height='-1e308'/>"},
		{"html{writing-mode:vertical-rl} p{margin:1px 2px 3px 4px;padding-block-start:5px;height:50%} div{margin:auto 0;max-height:80%} img{width:50%;height:9px}", "<div><p>\u65e5\u3042, a\u0301 b<img src='a'/></p><p dir='rtl'>\u05d0 c</p><hr/><img src='b' style='display:block;margin:auto'/></div><ul><li>d</li></ul>"},
		{"html{writing-mode:vertical-rl} rt{font-size:80%} rb,rp{text-combine-upright:all} ruby,p{text-emphasis:open dot red}", "<p>a <ruby> b <rp>(</rp><rt>c</rt><rp>)</rp> d<br/>e <rt> f </rt><rt>g</rt></ruby> h<ruby><rb>i</rb><rb>j</rb><rt>k</rt><rt>l</rt><ruby>m<rt>n</rt></ruby>o<rt>p</rt></ruby></p><rt>q</rt><ruby>r<p>s</p><rt>t</rt></ruby>"},
		{"*{display:block;margin:-1px;padding:1px;float:left}", strings.Repeat("<div><span>", 40) + "x" + strings.Repeat("</span></div>", 40)},
		{"*{display:inline}", "<p>a</p><div>b<p>c</p></div>"},
		{"*{display:contents}", "<p>a</p><ul><li>b</li></ul>"},
		{"*{display:list-item;list-style-type:lower-alpha}", "<p>a</p><div>b<p>c</p></div>"},
		{"", ""}, {"", "x"}, {"p{", "<p>"},
	} {
		seeds = append(seeds, []byte(s[0]+"\x00"+flowPage(s[1])))
	}
	return append(seeds, []byte("<a>no sheet</a>"), []byte{0}, []byte("a{b:c}"))
}

// flowHolds requires that the runs of a flow are the parts of its text in
// their order, that its blocks have the runs in their order, that each
// length is a number, and that the width of the column does not change the
// text.
func flowHolds(r readerRun) string {
	if strings.HasSuffix(r.summary, " broken") {
		return fmt.Sprintf("flow reads %d bytes, and the flow does not hold: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	return ""
}

// FuzzSelfHostStdFlow feeds hostile documents and style sheets to
// std/epub/flow.
func FuzzSelfHostStdFlow(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdFlowCost runs std/epub/flow on documents that are made to
// cost much. Each document has 100000 parts. A run must give a flow that
// holds, with the count of the blocks of the document, inside the budgets of
// a fuzz run.
func TestSelfHostStdFlowCost(t *testing.T) {
	bin := fuzzStdParse(t)
	const n = 100000
	many := func(part string) string { return strings.Repeat(part, n) }
	numbered := func(format string) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, format, i)
		}
		return b.String()
	}
	for _, c := range []struct {
		name, sheet, body string
		blocks            int
	}{
		{"paragraphs", "", many("<p>a</p>"), n},
		{"empty blocks with margins", "div{margin:3px 0 -2px}", many("<div></div>") + "<p>a</p>", 1},
		{"empty blocks with borders", "div{margin:-3px 0;border-top:1px solid}", many("<div></div>") + "<p>a</p>", 1},
		{"runs of one block", "", "<p>" + many("<b>a</b> ") + "</p>", 1},
		{"a style for each run", "", "<p>" + numbered("<span style='letter-spacing:%dpx'>a</span>") + "</p>", 1},
		{"a link for each run", "", "<p>" + numbered("<a href='%d' id='i%[1]d'>a</a> ") + "</p>", 1},
		{"spaces", "", "<p>" + many(" ") + "a" + many("<i> </i>") + "b</p>", 1},
		{"line breaks", "", "<p>" + many("<br/>") + "</p>", 1},
		{"pictures", "img{display:block;margin:1px auto}", many("<img src='a'/>"), n},
		{"rules", "", many("<hr/>"), n},
		{"list items", "ol{list-style-type:upper-roman}", "<ol>" + many("<li>a</li>") + "</ol>", n},
		{"list items with no text", "", "<ul>" + many("<li></li>") + "</ul>", n},
		{"lines of a text", "p{white-space:pre-line}", "<p>" + many("a\n") + "</p>", 1},
		{"rubies", "", "<p>" + many("<ruby>a<rt>b</rt></ruby>") + "</p>", 1},
		{"marks", "p{text-emphasis:dot}", "<p>" + many("a") + "</p>", 1},
		{"marks and rubies", "p{text-emphasis:dot}", "<p>" + many("a<ruby>a<rt>b</rt></ruby>") + "</p>", 1},
		{"rubies in a ruby", "", "<p>a<ruby>" + many("b<rt>c</rt>") + "</ruby></p>", 1},
		{"texts of a ruby with no base", "", "<p><ruby>a" + many("<rt>c</rt>") + "</ruby></p>", 1},
		{"bases of a ruby", "", "<p><ruby>" + many("<rb>a</rb>") + many("<rt>c</rt>") + "</ruby></p>", 1},
		{"words with capitals", "p{text-transform:capitalize}", "<p>" + many("a ") + "</p>", 1},
		{"properties of one element", "p{" + numbered("--a%d:b;") + "}", "<p>a</p>", 1},
		{"hidden elements", "div{display:none}", many("<div>a</div>") + "<p>a</p>", 1},
		{"blocks in an inline element", "", "<span>" + many("<p>a</p>") + "</span>", n},
		{"blocks to keep on one page", "div{break-inside:avoid} p{break-after:page}", "<div>" + many("<p>a</p>") + "</div>", n},
	} {
		t.Run(c.name, func(t *testing.T) {
			summary := runStdReader(t, bin, "flow", []byte(c.sheet+"\x00"+flowPage(c.body)))
			if !strings.HasPrefix(summary, fmt.Sprintf("flow ok %d runs ", c.blocks)) || !strings.HasSuffix(summary, " holds") {
				t.Errorf("the document has %d blocks, and the summary is %q", c.blocks, summary)
			}
		})
	}
}

// pageSeeds gives inputs of std/epub/page: a byte for the width of the page,
// a byte for its height, and an input of std/epub/flow.
func pageSeeds(t testing.TB) [][]byte {
	var seeds [][]byte
	sizes := [][2]byte{{99, 149}, {0, 0}, {12, 9}, {255, 255}, {3, 200}}
	for i, s := range flowSeeds(t) {
		size := sizes[i%len(sizes)]
		seeds = append(seeds, append([]byte{size[0], size[1]}, s...))
	}
	for _, s := range [][2]string{
		{"p{text-align:justify;hyphens:auto;widows:3;orphans:3} h2{break-before:right}", "<h2>One</h2><p>" + strings.Repeat("some words of a line ", 30) + "</p><h2>Two</h2><p>x</p>"},
		{"p{direction:rtl;text-indent:2em} b{font-family:rich;font-size:30px;vertical-align:super}", "<p>abc <b>def</b> \u05d0\u05d1\u05d2 ghi\u00adjkl <img src='a' width='30' height='40'/> mno</p>"},
		{"li{break-inside:avoid;line-height:3} ol{padding-left:90%}", "<ol><li>a b c d e f</li><li><p>g</p><p>h</p></li></ol><hr/><img src='b' width='1000' height='5000'/>"},
	} {
		seeds = append(seeds, []byte("\x09\x07"+s[0]+"\x00"+flowPage(s[1])))
	}
	for _, s := range [][2]string{
		{"div{position:absolute;background:red} .a{left:10%;top:20px;z-index:-1} .b{right:3px;bottom:50%;transform:translate(-50%,-50%) scale(.5)}", "<div class='a'>a b<div class='b'>c<br/>d</div></div><p>e</p><div class='b'>f</div>"},
		{".a{position:relative;border:3px solid;margin:9px;padding:5%} .b{position:absolute;top:25%;height:50%;width:100%} img{height:40%}", "<div class='a'><p>a</p><div class='b'><img src='a' class='b'/>b</div></div><div style='height:40px;margin:-9px'><img src='b'/></div>"},
	} {
		seeds = append(seeds, []byte("\x63\x95"+s[0]+"\x00"+fixedPage(s[1])), []byte("\x09\x95"+s[0]+"\x00"+fixedPage(s[1])))
	}
	return append(seeds, []byte{}, []byte{7}, []byte{7, 7}, []byte{7, 7, 0})
}

// pageHolds requires that the rows of the pages are in order and on their
// pages, that each glyph has a face and a run that are there, that the place
// of each page is on that page, and that a second shaping gives the result of
// a first one.
func pageHolds(r readerRun) string {
	if strings.HasSuffix(r.summary, " broken") {
		return fmt.Sprintf("page reads %d bytes, and the pages do not hold: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	return ""
}

// FuzzSelfHostStdPage feeds hostile documents, style sheets and sizes of the
// page to std/epub/page.
func FuzzSelfHostStdPage(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdPageCost runs std/epub/page on documents that are made to
// cost much. Each document has 100000 texts or blocks, and its page is 400 by
// 600 CSS pixels unless the case gives a size. A run must give pages that hold inside
// the budgets of a fuzz run. A case gives the count of the pages or of the
// rows when the parts of the document give it, and -1 when the fonts give it.
func TestSelfHostStdPageCost(t *testing.T) {
	bin := fuzzStdParse(t)
	const n = 100000
	const size = "\x63\x95"
	const picture = "<img src='a' width='3' height='3'/>"
	// A sheet with this text at its start is for a page with a fixed layout.
	const fixed = "/*fixed*/"
	// The XML reader takes 4096 elements in each other.
	const depth = 4000
	many := func(part string) string { return strings.Repeat(part, n) }
	numbered := func(format string) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, format, i)
		}
		return b.String()
	}
	for _, c := range []struct {
		name, size, sheet, body string
		pages, rows             int
	}{
		{"paragraphs", size, "", many("<p>a</p>"), -1, n},
		{"words of a justified text with small letters", size, "p{text-align:justify;font-size:0.1px}", "<p>" + many("a ") + "</p>", 1, -1},
		{"runs of one block", size, "", "<p>" + many("<b>a</b> ") + "</p>", -1, -1},
		{"a font for each run", size, ".r{font-family:rich}", "<p>" + many("a <span class='r'>b</span> ") + "</p>", -1, -1},
		{"a style for each run", size, "", "<p>" + numbered("<span style='letter-spacing:%dpx'>a</span> ") + "</p>", -1, -1},
		{"changes of the direction", size, "", "<p>" + many("a \u05d0 ") + "</p>", -1, -1},
		{"text above the baseline", size, "", "<p>" + many("<sup>a</sup> ") + "</p>", -1, -1},
		{"pictures in a line", size, "", "<p>" + many(picture+" ") + "</p>", -1, -1},
		{"pictures with no space between them", size, "", "<p>" + many(picture) + "</p>", -1, -1},
		{"pictures that are blocks", size, "img{display:block}", many(picture), -1, n},
		{"rules", size, "", many("<hr/>"), -1, n},
		// A list item has two texts: its marker and its content.
		{"list items", size, "", "<ol>" + strings.Repeat("<li>a</li>", n/2) + "</ol>", -1, n / 2},
		{"soft hyphens", size, "", "<p>" + many("a\u00ad") + "</p>", -1, -1},
		{"one word", size, "", "<p>" + many("a") + "</p>", 1, 1},
		{"line breaks", size, "", "<p>" + many("a<br/>") + "</p>", -1, n},
		// A ruby has two texts, and a text above a wide base is prepared again.
		{"rubies", size, "", "<p>" + strings.Repeat("<ruby>aa<rt>b</rt></ruby>", n/2) + "</p>", -1, -1},
		{"rubies in one line", size, "p{white-space:nowrap}", "<p>" + strings.Repeat("<ruby>a<rt>bbbb</rt></ruby>", n/2) + "</p>", 1, 1},
		{"marks", size, "p{text-emphasis:dot}", "<p>" + many("a ") + "</p>", -1, -1},
		{"marks in one line", size, "p{text-emphasis:dot;white-space:nowrap}", "<p>" + many("a") + "</p>", 1, 1},
		{"one ruby", size, "", "<p><ruby>" + many("a ") + "<rt>" + many("b ") + "</rt></ruby></p>", 1, 1},
		{"a page for each block", size, "p{break-before:page}", many("<p>a</p>"), n, n},
		{"a right page for each block", size, "p{break-before:right}", many("<p>a</p>"), 2*n - 1, n},
		{"blocks to keep with the block before", size, "p{break-before:avoid}", many("<p>a</p>"), -1, n},
		{"blocks to keep on one page", size, "div{break-inside:avoid}", "<div>" + many("<p>a</p>") + "</div>", -1, n},
		{"lines to keep on one page", size, "p{orphans:99999;widows:99999}", "<p>" + many("a ") + "</p>", -1, -1},
		{"a page for each word", "\x00\x00", "", "<p>" + many("a ") + "</p>", n, n},
		{"boxes of a fixed page", size, fixed + "p{position:absolute;left:3px}", many("<p>a</p>"), 1, n},
		{"boxes with a colour in the flow", size, fixed + "p{background:red}", many("<p>a</p>"), 1, n},
		{"boxes in the order of their layers", size, fixed + "p{position:absolute}", numbered("<p style='z-index:-%d'>a</p>"), 1, n},
		{"boxes in boxes", size, fixed + "div{position:absolute;top:1%;height:99%}", strings.Repeat("<div>a", depth) + strings.Repeat("</div>", depth), 1, depth},
		{"boxes with no content", size, fixed + "div{position:relative}", many("<div></div>") + "<p>a</p>", 1, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			document := flowPage(c.body)
			sheet, isFixed := strings.CutPrefix(c.sheet, fixed)
			if isFixed {
				document = fixedPage(c.body)
			}
			summary := runStdReader(t, bin, "page", []byte(c.size+sheet+"\x00"+document))
			var pages, rows int
			var crc uint32
			var state string
			if _, err := fmt.Sscanf(summary, "page ok %d rows %d crc %d %s", &pages, &rows, &crc, &state); err != nil || state != "holds" {
				t.Fatalf("the summary is %q", summary)
			}
			if rows == 0 || c.pages >= 0 && pages != c.pages || c.rows >= 0 && rows != c.rows {
				t.Errorf("the document has %d pages and %d rows, and the summary is %q", c.pages, c.rows, summary)
			}
		})
	}
}

// svgFile is an SVG file of 40 by 40 units with the content body.
func svgFile(body string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 40 40">` + body + `</svg>`
}

// svgSeeds has a file for each part of a drawing that std/svg reads.
func svgSeeds(testing.TB) [][]byte {
	var seeds [][]byte
	for _, body := range []string{
		`<rect x="2" y="2" width="9" height="9" rx="3" fill="#c30"/><circle cx="20" cy="9" r="6"/><ellipse cx="30" cy="9" rx="5" ry="3"/><line x1="1" y1="20" x2="30" y2="22" stroke="red"/><polyline points="1,30 9,22 20,30"/><polygon points="22 30 30 22 39 39"/>`,
		`<path d="M1 1h9v9H1zM12 2c3-3 6 6 9 0s6 6 9 0q3 9 6 0t3 3A5 7 20 1 0 30 30a3,3 0 014,4L1e1.5-3z" fill-rule="evenodd" stroke="#00f" stroke-width="2" stroke-dasharray="3 1 2" stroke-dashoffset="1" stroke-linecap="round" stroke-linejoin="bevel" stroke-miterlimit="2"/>`,
		`<style>.a,g > rect{fill:hsl(9,80%,50%)} #b{stroke:lime!important}</style><g color="teal" transform="translate(3) rotate(9 5 5) skewX(3) matrix(1 0 .1 1 0 0)"><rect class="a" id="b" width="9" height="9" style="fill:currentColor;opacity:.5"/></g>`,
		`<defs><linearGradient id="a"><stop offset=".2" stop-color="red"/><stop offset="70%" stop-opacity=".3"/></linearGradient><linearGradient id="b" href="#a" gradientUnits="userSpaceOnUse" x1="3" y2="9" spreadMethod="reflect"/><radialGradient id="c" xlink:href="#b" fx=".2" fr=".1" spreadMethod="repeat" gradientTransform="scale(.5)"/></defs><rect width="40" height="20" fill="url(#b)"/><rect y="20" width="40" height="20" fill="url(#c) red" stroke="url(#a)"/>`,
		`<clipPath id="c" clipPathUnits="objectBoundingBox"><circle cx=".5" cy=".5" r=".4"/></clipPath><mask id="m" maskContentUnits="objectBoundingBox" width=".9"><rect width="1" height="1" fill="#888"/></mask><g clip-path="url(#c)" opacity=".7"><rect width="30" height="30" mask="url(#m)"/><use href="#c"/></g>`,
		`<defs><symbol id="s" viewBox="0 0 2 2" preserveAspectRatio="xMaxYMin slice"><path d="M0 0h2v2z"/></symbol></defs><use href="#s" x="3" y="3" width="50%" height="9mm"/><svg x="20" width="9" height="9" viewBox="0 0 1 1" overflow="visible"><rect width="2" height="2"/></svg><image href="a.png" width="9" height="9" preserveAspectRatio="none" opacity=".4"/><switch><a><rect width="3" height="3"/></a></switch>`,
		`<text x="2 9" y="9" dx="0 1 2" font-size="5" text-anchor="middle" letter-spacing="1">ab<tspan font-weight="bolder" baseline-shift="super" fill="red">c d</tspan><a dominant-baseline="middle" direction="rtl">e</a> f</text><clipPath id="t"><text y="1.2em" style="font:italic bold 20px a, b" xml:space="preserve"> g  h</text></clipPath><rect width="40" height="40" clip-path="url(#t)"/>`,
		`<g id="a"><use href="#b"/></g><g id="b"><use href="#a"/><rect width="9" height="9" mask="url(#m)"/></g><mask id="m" mask="url(#m)"><use href="#a"/></mask>`,
		`<rect x="-1e300" width="1e308" height="1e308" stroke="red" stroke-width="1e200" transform="scale(1e200) scale(1e200)"/><path d="M0 0L1e999 1e-999A1e300 1 9 1 1 5 5z" stroke="#000" stroke-dasharray="1e-9"/>`,
		``,
	} {
		seeds = append(seeds, []byte(svgFile(body)))
	}
	return append(seeds, []byte(`<svg/>`), []byte(`<html/>`), []byte{})
}

// svgHolds requires that the picture has a level for each part of each pixel
// and that no level is above the alpha.
func svgHolds(r readerRun) string {
	if strings.HasSuffix(r.summary, " broken") {
		return fmt.Sprintf("svg reads %d bytes, and the picture does not hold: %s\ninput: %q", len(r.input), r.summary, r.input)
	}
	return ""
}

// FuzzSelfHostStdSVG feeds hostile SVG files to std/svg.
func FuzzSelfHostStdSVG(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdSVGCost runs std/svg on drawings that are made to cost much.
// The paint has a limit of work, so each run must end inside the budgets of a
// fuzz run.
func TestSelfHostStdSVGCost(t *testing.T) {
	bin := fuzzStdParse(t)
	// Each group uses the element before it ten times.
	bomb := func(first, attributes string) string {
		var b strings.Builder
		b.WriteString("<defs>" + first)
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(&b, "<g id='a%d' %s>%s</g>", i, attributes, strings.Repeat(fmt.Sprintf("<use href='#a%d'/>", i-1), 10))
		}
		return b.String() + "</defs>"
	}
	const all = "width='40' height='40'"
	const rect = "<rect id='a0' " + all + "/>"
	const mask = "<mask id='m'><rect " + all + " fill='#fff'/></mask>"
	const use = "<use href='#a12'/>"
	many := func(format string, n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, format, i, i+1)
		}
		return b.String()
	}
	repeat := func(n int, part string) string { return strings.Repeat(part, n) }
	for _, c := range []struct{ name, body string }{
		{"uses of a shape", bomb(rect, "") + use},
		{"uses of nothing", bomb("<g id='a0'/>", "") + use},
		{"uses in layers", bomb(rect, "opacity='.9'") + use},
		{"the box of uses", bomb(rect, "") + mask + "<use href='#a12' mask='url(#m)'/>"},
		{"uses of spaces", bomb("<path id='a0' d='"+repeat(1000000, " ")+"M0 0'/>", "") + use},
		{"uses of empty lines", bomb("<path id='a0' d='"+repeat(200000, "M0 0")+"'/>", "") + use},
		{"uses with many rules", "<style>" + many("* g > * rect.c%d, *.d%d{fill:red}", 3000) + "</style>" + bomb(rect, "") + use},
		{"clips of clips", "<defs>" + many("<clipPath id='a%[2]d' clip-path='url(#a%[1]d)'><rect "+all+"/></clipPath>", 500) + "</defs>" + repeat(300, "<rect "+all+" clip-path='url(#a500)'/>")},
		{"shapes of a clip", "<clipPath id='c'>" + repeat(20000, "<circle cx='20' cy='20' r='18'/>") + "</clipPath><rect " + all + " clip-path='url(#c)'/>"},
		{"masks", mask + repeat(20000, "<rect "+all+" mask='url(#m)'/>")},
		{"stops of a gradient", "<linearGradient id='g'>" + many("<stop offset='.%05d' stop-color='#%06x'/>", 50000) + "</linearGradient>" + repeat(3000, "<rect width='2' height='2' fill='url(#g)'/>")},
		{"lines of a path", "<path d='M0 0" + repeat(100000, "L39 1 1 39 20 3") + "z' stroke='red'/>"},
		{"very short dashes", "<path d='M0 0L1e9 1e9M0 0H40' stroke='#000' stroke-dasharray='1e-9 1e-9'/>"},
		{"a long text", "<text y='20' text-anchor='end'>" + repeat(400000, "ab ") + "</text>"},
		{"a position for each character", "<text y='20' x='" + repeat(200000, "3 ") + "' dominant-baseline='middle'>" + repeat(200000, "a") + "</text>"},
		{"texts in a text", "<text>" + repeat(100000, "<tspan x='1 2 3' dy='.1'>abc</tspan>") + "</text>"},
		{"texts in texts", "<text x='1 2 3'>" + repeat(4000, "<tspan x='1 2 3'>a") + repeat(4000, "</tspan>") + "</text>"},
		{"uses of a text", bomb("<text id='a0' y='20'>"+repeat(100, "abc ")+"</text>", "") + use},
		{"texts of a clip", "<clipPath id='c'>" + repeat(20000, "<text y='20'>abc</text>") + "</clipPath><rect " + all + " clip-path='url(#c)'/>"},
		{"groups in masks", mask + repeat(40, "<g mask='url(#m)'>") + repeat(2000, "<rect width='2' height='2'/>") + repeat(40, "</g>")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if summary := runStdReader(t, bin, "svg", []byte(svgFile(c.body))); !strings.HasPrefix(summary, "svg ok 40 40 ") || !strings.HasSuffix(summary, " holds") {
				t.Fatalf("the summary is %q", summary)
			}
		})
	}
}

// TestSelfHostStdFileReaderSeeds runs each seed of the eleven readers, and each
// whole font of the tree, in a plain test run. A seed must give a summary
// with exit 0 inside the budgets of a fuzz run.
func TestSelfHostStdFileReaderSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	for _, target := range []string{"FuzzSelfHostStdCpio", "FuzzSelfHostStdClassFile", "FuzzSelfHostStdFdt", "FuzzSelfHostStdTrueType", "FuzzSelfHostStdTZif", "FuzzSelfHostStdCSV", "FuzzSelfHostStdXML", "FuzzSelfHostStdCSS", "FuzzSelfHostStdFlow", "FuzzSelfHostStdPage", "FuzzSelfHostStdSVG"} {
		r := readerTargetOf(t, target)
		t.Run(r.reader, func(t *testing.T) {
			accepted := 0
			for i, in := range r.seeds(t) {
				summary := runStdReader(t, bin, r.reader, in)
				if !strings.HasPrefix(summary, r.reader+" ") {
					t.Errorf("seed %d: the summary is %q", i, summary)
				}
				if strings.HasPrefix(summary, r.reader+" ok") {
					accepted++
				}
				if r.check != nil {
					if fault := r.check(readerRun{reader: r.reader, input: in, summary: summary}); fault != "" {
						t.Errorf("seed %d: %s", i, fault)
					}
				}
			}
			if accepted == 0 {
				t.Errorf("the reader accepts no seed, so no seed reaches the reads behind the parse")
			}
		})
	}
	for _, parts := range fontSeedFiles {
		if got := runStdReader(t, bin, "truetype", readFont(t, parts)); !strings.HasPrefix(got, "truetype ok ") {
			t.Errorf("%s: the summary is %q", parts[len(parts)-1], got)
		}
	}
}

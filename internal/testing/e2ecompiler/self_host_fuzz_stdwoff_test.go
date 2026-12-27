package e2ecompiler

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"sort"
	"strings"
	"testing"
)

// The target here feeds hostile bytes to the decoder of WOFF files and WOFF2
// files of std/woff through tests/fuzz/stdparse.fern. A browser and an EPUB
// reader take these files from a stranger. The summary has a check of the
// structure of each font that the decoder gives, and a parse of that font by
// std/truetype. The target compares each WOFF file with a decoder in Go,
// which has compress/zlib. Go has no Brotli decoder, so the fonts of WOFF2
// files have the structure check only.

// Files that tests/stdlib/woff_test.fern makes: a WOFF file with its tables
// as they are, a WOFF file with a table in the zlib form, a WOFF2 file with
// no transform, a WOFF2 file with the transform of the glyph tables, and one
// with the transform of the hmtx table also.
var woffSeedHex = []string{
	"774f46464f54544f0000012c00040000000000fc0001000000000000000000000000000000000000000000006e616d650000007c0000000700000007000000006865616400000084000000360000003600000000636d6170000000bc0000006500000065000000004f532f320000012400000005000000050000000061206e616d652e000001000000010000123456785f0f3cf5030a040b050c060d070e080f09030a040b050c060d070e080f09030a040b050c060d00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000001080209030a040b050c0600000009100a110b000000",
	"774f464600010000000000cc00040000000000fc0001000000000000000000000000000000000000000000006e616d650000007c0000000700000007000000006865616400000084000000280000003600000000636d6170000000ac0000001700000065000000004f532f32000000c400000005000000050000000061206e616d652e00789c636064606000622193b08a787e9bafcc5c2cdcac3c6cbcec7c1cfc9c583940f50c00893303e0789c6360a01560e460e264e662e166e561030001d800480009100a110b000000",
	"774f4632000100000000008e0004000000000000000000520001000000000000000000000000000000000000000000000507013600653f5445535409421500000000000700000030b8f9dd69667700000e00002a960d09ec0c6d4de900000100000001009058d43cf4e1795e81a140a04161c060c1e120e0211534710104f20021804cad238f30af089f28bf9800",
	"774f463200010000000000c000030000000000000000008800010000000000000000000000000000000000000000000001360a5a5a0b0a00e21100000000000700000030b8f9dd69667700000e0000cade0080000000800000482c6a1efaf03cafc05020d0a03060b0e07010f0900ac401084483c8441d0400000030000000040000001c000000180000008cf2c4040800f4ff0f0204840d1d08858e6ee49d6c3261020400400b800c3e0b00080804000e04890060113a0001d2002634005203",
	"774f463200010000000000d000050000000000000000009300010000000000000000000000000000000000000000000001360224430c050a5a5a0b1400021700000000000700000030b8f9dd69667700000e0000cade0080000000800000482c6a1efaf03cafc05020d0a03060b0e07010f0900aec1a001040a0191030e00b9086d6a241748b3a080000006000000008000000380000003000000018e589091000e8ff1f0408081b3a100a1dddc83bd964c2040800801600197c1600101008001c081201c06a750002a4014c6800a406",
}

// woffTable is one table of a font.
type woffTable struct {
	tag  uint32
	data []byte
}

// smallTables gives the tables of font that have max bytes at the most.
func smallTables(font []byte, max int) []woffTable {
	var tables []woffTable
	for i := 0; i < int(binary.BigEndian.Uint16(font[4:])); i++ {
		record := font[12+16*i:]
		at, size := binary.BigEndian.Uint32(record[8:]), binary.BigEndian.Uint32(record[12:])
		if int(size) <= max {
			tables = append(tables, woffTable{binary.BigEndian.Uint32(record), font[at : at+size]})
		}
	}
	return tables
}

// goWOFF writes a WOFF file of tables. A table is in the zlib form when
// that form is smaller.
func goWOFF(flavor uint32, tables []woffTable) []byte {
	directory := make([]byte, 20*len(tables))
	var data []byte
	for i, t := range tables {
		var packed bytes.Buffer
		w := zlib.NewWriter(&packed)
		w.Write(t.data)
		w.Close()
		stored := t.data
		if packed.Len() < len(stored) {
			stored = packed.Bytes()
		}
		record := directory[20*i:]
		binary.BigEndian.PutUint32(record, t.tag)
		binary.BigEndian.PutUint32(record[4:], uint32(44+len(directory)+len(data)))
		binary.BigEndian.PutUint32(record[8:], uint32(len(stored)))
		binary.BigEndian.PutUint32(record[12:], uint32(len(t.data)))
		data = append(data, stored...)
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
	}
	header := make([]byte, 44)
	copy(header, "wOFF")
	binary.BigEndian.PutUint32(header[4:], flavor)
	binary.BigEndian.PutUint32(header[8:], uint32(44+len(directory)+len(data)))
	binary.BigEndian.PutUint16(header[12:], uint16(len(tables)))
	return append(append(header, directory...), data...)
}

// woffSeeds gives the files of woffSeedHex with their damaged forms, and a
// WOFF file of the small tables of each font of fontSeedFiles.
func woffSeeds(f testing.TB) [][]byte {
	seeds := streamSeeds(woffSeedHex)(f)
	for _, parts := range fontSeedFiles {
		font := readFont(f, parts)
		file := goWOFF(binary.BigEndian.Uint32(font), smallTables(font, 4096))
		seeds = append(seeds, file, file[:len(file)/2])
	}
	return seeds
}

// sfntSum gives the sum of the 32-bit words of b, which has a length that
// is a multiple of 4.
func sfntSum(b []byte) uint32 {
	var sum uint32
	for i := 0; i+4 <= len(b); i += 4 {
		sum += binary.BigEndian.Uint32(b[i:])
	}
	return sum
}

// woffInflated gives the bytes of a table of a WOFF file from its bytes in
// the file. ok is false when Go cannot judge the table: the zlib stream is
// not correct, it has a different length, or bytes follow it.
func woffInflated(stored []byte, full int) (data []byte, ok bool) {
	if len(stored) == full {
		return stored, true
	}
	in := bytes.NewReader(stored)
	r, err := zlib.NewReader(in)
	if err != nil {
		return nil, false
	}
	data, err = io.ReadAll(io.LimitReader(r, int64(full)+1))
	return data, err == nil && len(data) == full && in.Len() == 0
}

const headTag = 0x68656164

// goSfnt gives the font of the WOFF file in, as std/woff makes it: the
// directory in the order of the tags, the tables in the order of the file,
// and each checksum. ok is false when Go cannot judge the file.
func goSfnt(in []byte) (font []byte, ok bool) {
	if len(in) < 44 || int(binary.BigEndian.Uint32(in[8:])) != len(in) {
		return nil, false
	}
	count := int(binary.BigEndian.Uint16(in[12:]))
	if count == 0 || count > 4096 || 44+20*count > len(in) {
		return nil, false
	}
	type table struct {
		tag  uint32
		data []byte
	}
	tables := make([]table, count)
	seen := map[uint32]bool{}
	total := 12 + 16*count
	for i := range tables {
		record := in[44+20*i:]
		tag := binary.BigEndian.Uint32(record)
		at, size, full := int64(binary.BigEndian.Uint32(record[4:])), int64(binary.BigEndian.Uint32(record[8:])), int64(binary.BigEndian.Uint32(record[12:]))
		total += int(min(full, stdDecodeLimit)+3) &^ 3
		if seen[tag] || size > full || at+size > int64(len(in)) || total > stdDecodeLimit || tag == headTag && full < 12 {
			return nil, false
		}
		seen[tag] = true
		data, ok := woffInflated(in[at:at+size], int(full))
		if !ok {
			return nil, false
		}
		tables[i] = table{tag, data}
	}
	order := make([]int, count)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return tables[order[a]].tag < tables[order[b]].tag })
	slot := make([]int, count)
	for place, i := range order {
		slot[i] = place
	}
	exponent := 0
	for 2<<exponent <= count {
		exponent++
	}
	font = make([]byte, 12+16*count)
	copy(font, in[4:8])
	binary.BigEndian.PutUint16(font[4:], uint16(count))
	binary.BigEndian.PutUint16(font[6:], uint16(16<<exponent))
	binary.BigEndian.PutUint16(font[8:], uint16(exponent))
	binary.BigEndian.PutUint16(font[10:], uint16(16*count-16<<exponent))
	head := -1
	for i, t := range tables {
		from := len(font)
		font = append(font, t.data...)
		for len(font)%4 != 0 {
			font = append(font, 0)
		}
		if t.tag == headTag {
			head = from
			copy(font[from+8:], []byte{0, 0, 0, 0})
		}
		record := font[12+16*slot[i]:]
		binary.BigEndian.PutUint32(record, t.tag)
		binary.BigEndian.PutUint32(record[4:], sfntSum(font[from:]))
		binary.BigEndian.PutUint32(record[8:], uint32(from))
		binary.BigEndian.PutUint32(record[12:], uint32(len(t.data)))
	}
	if head >= 0 {
		binary.BigEndian.PutUint32(font[head+8:], 0xb1b0afba-sfntSum(font))
	}
	return font, true
}

// woffAgreesWithGo requires that each font has a correct structure, and
// compares a WOFF file with goSfnt. The decoder must accept a file that Go
// reads, and it must give the same font.
func woffAgreesWithGo(r readerRun) string {
	fields := strings.Fields(r.summary)
	accepted := len(fields) == 8 && fields[1] == "ok"
	switch {
	case accepted && fields[5] != "sound":
		return fmt.Sprintf("woff on %d bytes gives a font whose structure is not correct: %q\ninput: %x", len(r.input), r.summary, r.input)
	case accepted:
	case len(fields) == 3 && fields[1] == "refused":
	default:
		return fmt.Sprintf("woff gives %q, which is not a summary", r.summary)
	}
	if !bytes.HasPrefix(r.input, []byte("wOFF")) {
		return ""
	}
	font, ok := goSfnt(r.input)
	if !ok {
		return ""
	}
	want := fmt.Sprintf("%d crc %d", len(font), crc32.ChecksumIEEE(font))
	if !accepted || strings.Join(fields[2:5], " ") != want {
		return fmt.Sprintf("woff on %d bytes gives %q, and Go gives the font %s\ninput: %x", len(r.input), r.summary, want, r.input)
	}
	return ""
}

// FuzzSelfHostStdWOFF feeds hostile bytes to the decoder of WOFF files and
// WOFF2 files, and compares each WOFF file with a decoder in Go.
func FuzzSelfHostStdWOFF(f *testing.F) {
	fuzzReaderTarget(f)
}

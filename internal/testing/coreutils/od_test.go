package coreutils

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const appleNoBinaryPrefix = "Apple's strtoumax reads no 0b prefix, which glibc 2.38 reads"

// odBinaryDefect is appleNoBinaryPrefix for a count that glibc reads as a
// binary number.
func odBinaryDefect(v string) string {
	v = strings.TrimPrefix(v, "-")
	if len(v) > 2 && v[0] == '0' && (v[1] == 'b' || v[1] == 'B') && (v[2] == '0' || v[2] == '1') {
		return appleNoBinaryPrefix
	}
	return ""
}

func odFile(t *testing.T, dir, name string, content []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func odFloats(vals []float64, size int) []byte {
	out := make([]byte, 0, len(vals)*size)
	for _, v := range vals {
		var b [8]byte
		if size == 4 {
			binary.LittleEndian.PutUint32(b[:4], math.Float32bits(float32(v)))
			out = append(out, b[:4]...)
			continue
		}
		binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
		out = append(out, b[:]...)
	}
	return out
}

func odExtended() []byte {
	type pat struct {
		lo  uint64
		exp uint16
	}
	pats := []pat{
		{0, 0},
		{0, 0x8000},
		{1, 0},
		{1 << 62, 0},
		{0x7fffffffffffffff, 0},
		{1 << 63, 0x3fff},
		{1 << 63, 0xbfff},
		{1 << 63, 0x4000},
		{0xc000000000000000, 0x4000},
		{0x8000000000000001, 0x3fff},
		{1 << 63, 1},
		{0xffffffffffffffff, 0x7ffe},
		{1 << 63, 0x7fff},
		{1 << 63, 0xffff},
		{0xc000000000000000, 0x7fff},
		{0xa000000000000000, 0xffff},
		{1 << 62, 0x3fff},
		{0, 0x7fff},
		{1, 0x7fff},
		{0x8000000000000000, 0x0002},
		{0x9a209a84fbcff798, 0x400c},
		{0xb17217f7d1cf79ab, 0x3ffe},
	}
	out := make([]byte, 0, len(pats)*16)
	for _, p := range pats {
		var b [16]byte
		binary.LittleEndian.PutUint64(b[:8], p.lo)
		binary.LittleEndian.PutUint16(b[8:10], p.exp)
		out = append(out, b[:]...)
	}
	return out
}

func init() {
	registerCorpus("od", odCases)
}

func odCases(t *testing.T) []invocation {
	dir := t.TempDir()
	hello := odFile(t, dir, "hello", []byte("Hello, World!\nSecond line here\n"))
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	allBytes := odFile(t, dir, "allbytes", all)
	dup := odFile(t, dir, "dup", []byte(strings.Repeat("A", 16)+strings.Repeat("B", 48)+
		strings.Repeat("C", 16)+strings.Repeat("B", 32)+"DDD"))
	zeros := odFile(t, dir, "zeros", make([]byte, 64))
	empty := odFile(t, dir, "empty", nil)
	short := odFile(t, dir, "short", []byte("abcdefghijklmno"))
	strs := odFile(t, dir, "strs", []byte("ABC\x00defgh\x00ij\x00ab\tcd\x01ef\x00gh\x7f\xffij\x00"))
	rnd := rand.New(rand.NewSource(8314))
	noise := make([]byte, 300)
	for i := range noise {
		noise[i] = byte(rnd.Intn(256))
	}
	random := odFile(t, dir, "random", noise)
	floatVals := []float64{
		0, math.Copysign(0, -1), 1, -1, 0.5, 1.0 / 3, 1e30, 1e-30,
		3.4028235e38, 1.1754944e-38, 5e-324, math.Inf(1), math.Inf(-1),
		math.NaN(), 123456789, 0.1, 1.5, 7, 255, 65535, 1e-300, -1e-300,
		math.Ldexp(1, -24), math.Ldexp(1, -25), math.Ldexp(1, -1022),
		2.2250738585072009e-308, 1e-310, 3 * 5e-324, 1.5e-320,
		math.MaxFloat64, 1 << 53, 1<<53 + 2, 4503599627370497,
		1e15, 1e16, 1e17, 123456789012345680, 1e21, 1e22, 1e23,
		0.3, 100, 1e5, 1e-5, 1e-4, 999999999999999.9, 9.999999999999999e22,
		0.000123456789012345678, 0.1 + 0.2, 1234567, 0.0001234,
		math.Ldexp(1, 100), math.Ldexp(1, -100), math.Ldexp(1, -30),
		math.Pow(3, 33), math.Pow(3, -33), math.Pow(7, 20) / 11,
		math.Ldexp(1, -149), math.Ldexp(1, -126), math.Ldexp(3, -24),
		16777216, 16777218, 1e10, 1e-10, math.Ldexp(1, -140),
	}
	f4 := odFile(t, dir, "f4", odFloats(floatVals, 4))
	f8 := odFile(t, dir, "f8", odFloats(floatVals, 8))
	fx := odFile(t, dir, "fx", odExtended())
	missing := filepath.Join(dir, "nosuch")
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(dir, "d")
	raw := filepath.Join(dir, rawByteNameFixture)
	if rawByteNamesHeld(t) {
		raw = odFile(t, dir, rawByteNameFixture, []byte("x\n"))
	}
	big := odFile(t, dir, "big", []byte(strings.Repeat("0123456789abcdef", 20000)))
	dupBig := odFile(t, dir, "dupbig", []byte(strings.Repeat("A", 66000)+"B"+strings.Repeat("A", 66000)+"tail"))
	strsBig := odFile(t, dir, "strsbig", []byte(strings.Repeat("A", 66000)+"\x00"+strings.Repeat("B", 10)+"\n"+
		strings.Repeat("C", 5)+"\x00"+strings.Repeat("D", 65540)+"\nabc\x00"))
	runLim := odFile(t, dir, "runlim", []byte("AAAAAAAA\x00BBBB\x00"))
	noTerm := odFile(t, dir, "noterm", []byte("AAAA"))

	cases := []invocation{
		{name: "default", args: []string{hello}},
		{name: "no operand reads stdin", stdin: "hello from stdin\n"},
		{name: "lone dash is stdin", args: []string{"-"}, stdin: "p\nq\n"},
		{name: "stdin twice", args: []string{"-", "-"}, stdin: "abcdef"},
		{name: "stdin and a file", args: []string{"-", hello}, stdin: "abc"},
		{name: "empty stdin", stdin: ""},
		{name: "empty file", args: []string{empty}},
		{name: "two files", args: []string{hello, hello}},
		{name: "a short file", args: []string{short}},
		{name: "every byte", args: []string{allBytes}},
		{name: "past a read block", args: []string{big}},

		{name: "a", args: []string{"-a", allBytes}},
		{name: "b", args: []string{"-b", allBytes}},
		{name: "c", args: []string{"-c", allBytes}},
		{name: "d", args: []string{"-d", allBytes}},
		{name: "f", args: []string{"-f", allBytes}},
		{name: "i", args: []string{"-i", allBytes}},
		{name: "l", args: []string{"-l", allBytes}},
		{name: "o", args: []string{"-o", allBytes}},
		{name: "s", args: []string{"-s", allBytes}},
		{name: "x", args: []string{"-x", allBytes}},
		{name: "hidden B", args: []string{"-B", allBytes}},
		{name: "hidden D", args: []string{"-D", allBytes}},
		{name: "hidden e", args: []string{"-e", allBytes}},
		{name: "hidden F", args: []string{"-F", allBytes}},
		{name: "hidden H", args: []string{"-H", allBytes}},
		{name: "hidden I", args: []string{"-I", allBytes}},
		{name: "hidden L", args: []string{"-L", allBytes}},
		{name: "hidden O", args: []string{"-O", allBytes}},
		{name: "hidden X", args: []string{"-X", allBytes}},
		{name: "hidden h", args: []string{"-h", allBytes}},
		{name: "letters accumulate", args: []string{"-bcdx", allBytes}},
		{name: "every letter", args: []string{"-abcdfilosx", allBytes}},
		{name: "a letter twice", args: []string{"-x", "-x", allBytes}},

		{name: "type a", args: []string{"-t", "a", allBytes}},
		{name: "type c", args: []string{"-t", "c", allBytes}},
		{name: "type d default size", args: []string{"-t", "d", allBytes}},
		{name: "type o default size", args: []string{"-t", "o", allBytes}},
		{name: "type u default size", args: []string{"-t", "u", allBytes}},
		{name: "type x default size", args: []string{"-t", "x", allBytes}},
		{name: "type f default size", args: []string{"-t", "f", allBytes}},
		{name: "d1", args: []string{"-t", "d1", allBytes}},
		{name: "d2", args: []string{"-t", "d2", allBytes}},
		{name: "d4", args: []string{"-t", "d4", allBytes}},
		{name: "d8", args: []string{"-t", "d8", allBytes}},
		{name: "o1", args: []string{"-t", "o1", allBytes}},
		{name: "o2", args: []string{"-t", "o2", allBytes}},
		{name: "o4", args: []string{"-t", "o4", allBytes}},
		{name: "o8", args: []string{"-t", "o8", allBytes}},
		{name: "u1", args: []string{"-t", "u1", allBytes}},
		{name: "u2", args: []string{"-t", "u2", allBytes}},
		{name: "u4", args: []string{"-t", "u4", allBytes}},
		{name: "u8", args: []string{"-t", "u8", allBytes}},
		{name: "x1", args: []string{"-t", "x1", allBytes}},
		{name: "x2", args: []string{"-t", "x2", allBytes}},
		{name: "x4", args: []string{"-t", "x4", allBytes}},
		{name: "x8", args: []string{"-t", "x8", allBytes}},
		{name: "size letter C", args: []string{"-t", "xC", allBytes}},
		{name: "size letter S", args: []string{"-t", "xS", allBytes}},
		{name: "size letter I", args: []string{"-t", "xI", allBytes}},
		{name: "size letter L", args: []string{"-t", "xL", allBytes}},
		{name: "size letter C signed", args: []string{"-t", "dC", allBytes}},
		{name: "size letter F", args: []string{"-t", "fF", f4}},
		{name: "size letter D", args: []string{"-t", "fD", f8}},
		{name: "size letter L float", args: []string{"-t", "fL", fx}},
		{name: "size letter H float", args: []string{"-t", "fH", allBytes}},
		{name: "size letter B float", args: []string{"-t", "fB", allBytes}},
		{name: "half and bfloat side by side", args: []string{"-t", "fH", "-t", "fB", "-t", "x2", allBytes}},
		{name: "half floats over arbitrary bytes", args: []string{"-t", "fH", random}},
		{name: "bfloats over arbitrary bytes", args: []string{"-t", "fB", random}},
		{name: "half floats big-endian", args: []string{"--endian=big", "-t", "fH", "-t", "fB", allBytes}},
		{name: "a half beside a float", args: []string{"-t", "fH", "-t", "f4", allBytes}},
		{name: "two specs in one type string", args: []string{"-t", "x1c", short}},
		{name: "two specs the other way", args: []string{"-t", "cx1", short}},
		{name: "two sizes in one type string", args: []string{"-t", "x1x2", short}},
		{name: "two -t options", args: []string{"-t", "x1", "-t", "x2", short}},
		{name: "six specs", args: []string{"-t", "c", "-t", "a", "-t", "x1", "-t", "o1", "-t", "d1", "-t", "u1", allBytes}},
		{name: "an empty type string", args: []string{"-t", "", short}},
		{name: "two invalid type strings", args: []string{"-t", "C", "-t", "S", short}},
		{name: "an invalid size and an invalid character", args: []string{"-t", "x3", "-t", "q", short}},
		{name: "an invalid type string before a valid one", args: []string{"-t", "C", "-t", "x1", short}},
		{name: "an invalid type string before an invalid count", args: []string{"-t", "C", "-N", "x", short}},
		{name: "an invalid count before an invalid type string", args: []string{"-N", "x", "-t", "C", short}},
		{name: "an invalid type string before an invalid width", args: []string{"-t", "C", "-w0", short}},
		{name: "an invalid type string before an invalid radix", args: []string{"-t", "C", "-A", "q", short}},
		{name: "an invalid type string before an unknown option", args: []string{"-t", "C", "--nosuch", short}},
		{name: "an invalid type string and a missing file", args: []string{"-t", "C", missing}},
		{name: "an invalid type string with strings", args: []string{"-t", "C", "-S", "3", short}},
		{name: "an invalid type string and too many operands", args: []string{"-t", "C", "--traditional", "a", "b", "c", "d"}},
		{name: "z trailer", args: []string{"-t", "x1z", short}},
		{name: "z trailer on a full block", args: []string{"-t", "x1z", allBytes}},
		{name: "z trailer on a named type", args: []string{"-t", "az", short}},
		{name: "z on both specs", args: []string{"-t", "czx1z", short}},
		{name: "z on the second spec", args: []string{"-t", "x1", "-t", "cz", short}},
		{name: "z on the first spec", args: []string{"-t", "cz", "-t", "x1", short}},
		{name: "z on every kind", args: []string{"-t", "az", "-t", "cz", "-t", "x1z", "-t", "d2z", "-t", "f4z", random}},

		{name: "a takes no size", args: []string{"-t", "a1", allBytes}},
		{name: "c takes no size", args: []string{"-t", "c1", allBytes}},
		{name: "three-byte integer", args: []string{"-t", "x3", allBytes}},
		{name: "sixteen-byte integer", args: []string{"-t", "x16", allBytes}},
		{name: "thirty-two-byte integer", args: []string{"-t", "x32", allBytes}},
		{name: "sixteen-byte signed", args: []string{"-t", "d16", allBytes}},
		{name: "two-byte float", args: []string{"-t", "f2", allBytes}},
		{name: "ten-byte float", args: []string{"-t", "f10", allBytes}},
		{name: "sixteen-byte float", args: []string{"-t", "f16", fx}},
		{name: "unknown type letter", args: []string{"-t", "q", allBytes}},
		{name: "a comma is not a separator", args: []string{"-t", "x1,x2", allBytes}},
		{name: "a newline in a type string", args: []string{"-t", "x\n", allBytes}},

		{name: "size over seven digits", args: []string{"-t", "x12345678", short}},
		{name: "size at i32 max", args: []string{"-t", "x2147483647", short}},
		{name: "size one past i32 max", args: []string{"-t", "x2147483648", short}},
		{name: "size past u32", args: []string{"-t", "x99999999999", short}},
		{name: "size past u64", args: []string{"-t", "u99999999999999999999", short}},
		{name: "float size past i32 max", args: []string{"-t", "f2147483648", short}},
		{name: "leading zeros do not overflow", args: []string{"-t", "d00000004", short}},

		{name: "floats", args: []string{"-t", "f4", f4}},
		{name: "floats one per line", args: []string{"-A", "n", "-t", "f4", "-w4", "-v", f4}},
		{name: "doubles", args: []string{"-t", "f8", f8}},
		{name: "doubles one per line", args: []string{"-A", "n", "-t", "f8", "-w8", "-v", f8}},
		{name: "long doubles", args: []string{"-t", "fL", fx}},
		{name: "long doubles one per line", args: []string{"-A", "n", "-t", "fL", "-w16", "-v", fx}},
		{name: "floats over arbitrary bytes", args: []string{"-t", "f4", random}},
		{name: "doubles over arbitrary bytes", args: []string{"-t", "f8", random}},
		{name: "long doubles over arbitrary bytes", args: []string{"-t", "fL", random}},
		{name: "three float widths at once", args: []string{"-t", "f4", "-t", "f8", "-t", "fL", fx}},
		{name: "a float beside its bytes", args: []string{"-t", "f4", "-t", "x4", f4}},

		{name: "address decimal", args: []string{"-A", "d", "-c", hello}},
		{name: "address hex", args: []string{"-A", "x", "-c", hello}},
		{name: "address octal", args: []string{"-A", "o", "-c", hello}},
		{name: "address none", args: []string{"-A", "n", "-c", hello}},
		{name: "address glued", args: []string{"-Ax", hello}},
		{name: "address long", args: []string{"--address-radix=d", hello}},
		{name: "only the first character counts", args: []string{"-A", "dx", hello}},
		{name: "unknown radix", args: []string{"-A", "q", hello}},
		{name: "empty radix", args: []string{"-A", "", hello}},
		{name: "address none with several specs", args: []string{"-A", "n", "-t", "x1", "-t", "c", short}},

		{name: "skip", args: []string{"-j", "4", "-t", "x1", short}},
		{name: "skip glued", args: []string{"-j4", "-t", "x1", short}},
		{name: "skip to the end", args: []string{"-j", "15", "-t", "x1", short}},
		{name: "skip past the end", args: []string{"-j", "100", "-t", "x1", short}},
		{name: "skip past an empty file", args: []string{"-j", "4", "-t", "x1", empty}},
		{name: "skip across files", args: []string{"-j", "20", "-t", "x1", short, short}},
		{name: "skip past stdin", args: []string{"-j", "20", "-t", "x1"}, stdin: "abc"},
		{name: "skip a pipe", args: []string{"-j", "2", "-t", "x1"}, stdin: "abcdef"},
		{name: "read bytes", args: []string{"-N", "4", "-t", "x1", short}},
		{name: "read no bytes", args: []string{"-N", "0", "-t", "x1", short}},
		{name: "read more than there is", args: []string{"-N", "100", "-t", "x1", short}},
		{name: "skip and read", args: []string{"-j", "2", "-N", "3", "-t", "x1", short}},
		{name: "skip and read a whole block", args: []string{"-j", "16", "-N", "32", "-t", "x1", dup}},
		{name: "hex count", args: []string{"-j", "0x10", "-N", "0x10", "-t", "x1", allBytes}},
		{name: "block suffix", args: []string{"-N", "1b", "-t", "x1", allBytes}},
		{name: "K suffix", args: []string{"-N", "1K", "-t", "x1", allBytes}},
		{name: "kB suffix", args: []string{"-N", "1kB", "-t", "x1", allBytes}},
		{name: "m suffix", args: []string{"-N", "1m", "-t", "x1", allBytes}},
		{name: "mB suffix", args: []string{"-N", "1mB", "-t", "x1", allBytes}},
		{name: "miB suffix", args: []string{"-N", "1miB", "-t", "x1", allBytes}},
		{name: "m suffix on a skip", args: []string{"-j", "1m", "-t", "x1", allBytes}},
		{name: "m suffix on strings", args: []string{"-S", "1m", allBytes}},
		{name: "mb is not a suffix", args: []string{"-N", "1mb", "-t", "x1", allBytes}},
		{name: "zero skip with a suffix too large for the type", args: []string{"-j", "0Y", "-t", "x1", allBytes}},
		{name: "zero limit with a suffix too large for the type", args: []string{"-N", "0Q", "-t", "x1", allBytes}},
		{name: "plus before a suffix alone", args: []string{"-N", "+K", "-t", "x1", allBytes}},
		{name: "KiB suffix", args: []string{"-N", "1KiB", "-t", "x1", allBytes}},
		{name: "a bare suffix is one of it", args: []string{"-N", "b", "-t", "x1", allBytes}},
		{name: "a bare suffix skipping", args: []string{"-j", "b", "-t", "x1", allBytes}},
		{name: "B is not a bare suffix", args: []string{"-j", "B", "-t", "x1", allBytes}},
		{name: "octal count", args: []string{"-N", "010", "-t", "x1", allBytes}},
		{name: "octal skip", args: []string{"-j", "010", "-N", "3", "-t", "x1", allBytes}},
		{name: "octal count with a suffix", args: []string{"-N", "010b", "-t", "x1", allBytes}},
		{name: "8 is not an octal digit", args: []string{"-N", "08", "-t", "x1", allBytes}},
		{name: "9 after an octal digit", args: []string{"-j", "019", "-t", "x1", allBytes}},
		{name: "binary count", darwinLibcDefect: appleNoBinaryPrefix, args: []string{"-N", "0b11", "-t", "x1", allBytes}},
		{name: "binary count in capitals", darwinLibcDefect: appleNoBinaryPrefix, args: []string{"-N", "0B10", "-t", "x1", allBytes}},
		{name: "binary count with a suffix", darwinLibcDefect: appleNoBinaryPrefix, args: []string{"-N", "0b1k", "-t", "x1", allBytes}},
		{name: "2 is not a binary digit", args: []string{"-N", "0b2", "-t", "x1", allBytes}},
		{name: "zero blocks", args: []string{"-N", "0b", "-t", "x1", allBytes}},
		{name: "hex prefix with no digit", args: []string{"-N", "0x", "-t", "x1", allBytes}},
		{name: "hex prefix before a letter", args: []string{"-j", "0xg", "-t", "x1", allBytes}},
		{name: "hex digits that look like suffixes", args: []string{"-N", "0xbB", "-t", "x1", allBytes}},
		{name: "hex count too large", args: []string{"-N", "0x10000000000000000", "-t", "x1", allBytes}},
		{name: "hex count above the signed range", args: []string{"-N", "0x8000000000000000", "-t", "x1", allBytes}},
		{name: "octal count at the signed limit", args: []string{"-N", "0777777777777777777777", "-t", "x1", short}},
		{name: "octal count above the signed range", args: []string{"-N", "01000000000000000000000", "-t", "x1", short}},
		{name: "count at the signed limit", args: []string{"-N", "9223372036854775807", "-t", "x1", short}},
		{name: "count above the signed range", args: []string{"-N", "9223372036854775808", "-t", "x1", short}},
		{name: "skip above the signed range", args: []string{"-j", "18446744073709551615", "-t", "x1", short}},
		{name: "suffix product above the signed range", args: []string{"-N", "8E", "-t", "x1", short}},
		{name: "large count with a bad suffix", args: []string{"-N", "99999999999999999999x", "-t", "x1", short}},
		{name: "zero with a suffix too large for the type", args: []string{"-N", "0Y", "-t", "x1", short}},
		{name: "hex zero with a suffix too large for the type", args: []string{"-j", "0x0Q", "-t", "x1", short}},
		{name: "bare m suffix", args: []string{"-j", "m", "-t", "x1", allBytes}},
		{name: "kD suffix", args: []string{"-N", "1kD", "-t", "x1", allBytes}},
		{name: "D is not a suffix", args: []string{"-N", "1D", "-t", "x1", allBytes}},
		{name: "bB is not a suffix", args: []string{"-N", "1bB", "-t", "x1", allBytes}},
		{name: "a suffix after a plus sign", args: []string{"-N", "+k", "-t", "x1", allBytes}},
		{name: "a suffix after a blank", args: []string{"-N", " k", "-t", "x1", allBytes}},
		{name: "blank and plus before an octal count", args: []string{"-N", " +010", "-t", "x1", allBytes}},
		{name: "a blank after the plus sign", args: []string{"-N", "+ 1", "-t", "x1", allBytes}},
		{name: "skip plus read above the signed range", args: []string{"-j", "9223372036854775807", "-N", "1", "-t", "x1", short}},
		{name: "skip plus read at the signed limit", args: []string{"-j", "9223372036854775806", "-N", "1", "-t", "x1", short}},
		{name: "skip with only a missing file", args: []string{"-j", "5", "-t", "x1", missing}},
		{name: "skip with two missing files", args: []string{"-j", "5", "-t", "x1", missing, missing}},
		{name: "skip with a missing file before a real one", args: []string{"-j", "5", "-t", "x1", missing, short}},
		{name: "skip past the end after a missing file", args: []string{"-j", "100", "-t", "x1", missing, short}},
		{name: "skip is not a number", args: []string{"-j", "x", "-t", "x1", allBytes}},
		{name: "read is not a number", args: []string{"-N", "x", "-t", "x1", allBytes}},
		{name: "skip has a bad suffix", args: []string{"-j", "1x", "-t", "x1", allBytes}},
		{name: "read has a bad suffix", args: []string{"-N", "1x", "-t", "x1", allBytes}},
		{name: "skip is empty", args: []string{"-j", "", "-t", "x1", allBytes}},
		{name: "read is empty", args: []string{"-N", "", "-t", "x1", allBytes}},
		{name: "skip is too large", args: []string{"-j", "99999999999999999999999", "-t", "x1", allBytes}},
		{name: "read is too large", args: []string{"-N", "99999999999999999999999", "-t", "x1", allBytes}},
		{name: "skip long", args: []string{"--skip-bytes=4", "-t", "x1", allBytes}},
		{name: "read long", args: []string{"--read-bytes=4", "-t", "x1", allBytes}},
		{name: "skip long is not a number", args: []string{"--skip-bytes=1x", "-t", "x1", allBytes}},
		{name: "read long is not a number", args: []string{"--read-bytes=x", "-t", "x1", allBytes}},
		{name: "read long abbreviated", args: []string{"--r", "4", "-t", "x1", allBytes}},

		{name: "width one", args: []string{"-w1", "-t", "x1", short}},
		{name: "width three", args: []string{"-w3", "-t", "x1", short}},
		{name: "width four", args: []string{"-w4", "-t", "x1", short}},
		{name: "width thirty-two", args: []string{"-w32", "-t", "x1", allBytes}},
		{name: "bare width is thirty-two", args: []string{"-w", "-t", "x1", allBytes}},
		{name: "width zero", args: []string{"-w0", short}},
		{name: "width zero with two digits", args: []string{"-w00", short}},
		{name: "width zero with a plus sign", args: []string{"-w+0", short}},
		{name: "long width zero", args: []string{"--width=0", short}},
		{name: "width zero then a width", args: []string{"-w0", "-w4", short}},
		{name: "width then width zero", args: []string{"-w4", "-w0", short}},
		{name: "width zero before a missing file", args: []string{"-w0", missing}},
		{name: "width with the suffix k", args: []string{"-w16k", short}},
		{name: "width with the suffix K", args: []string{"-w4K", short}},
		{name: "width with the suffix b", args: []string{"-w1b", short}},
		{name: "width with the suffix m", args: []string{"-w2m", short}},
		{name: "width with the suffix KiB", args: []string{"--width=1KiB", short}},
		{name: "width in hex", args: []string{"-w0x10", short}},
		{name: "width zero in hex", args: []string{"-w0x0", short}},
		{name: "width zero with a suffix", args: []string{"-w0k", short}},
		{name: "width with a letter", args: []string{"-w4x", short}},
		{name: "width with a point", args: []string{"-w4.", short}},
		{name: "width with a space after it", args: []string{"-w4 ", short}},
		{name: "width with a space before it", args: []string{"-w 4", "-t", "x1", short}},
		{name: "width with a tab before it", args: []string{"-w\t8", "-t", "x1", short}},
		{name: "width with a plus sign", args: []string{"-w+4", "-t", "x1", short}},
		{name: "width with a leading zero", args: []string{"-w010", "-t", "x1", short}},
		{name: "width is a sign only", args: []string{"-w+", short}},
		{name: "width is empty", args: []string{"--width=", short}},
		{name: "width too large with a suffix", args: []string{"-w99999999999999999999k", short}},
		{name: "width takes no separate argument", args: []string{"-t", "x1", "-w", "4", short}},
		{name: "width not a multiple of the unit", args: []string{"-w7", "-t", "x2", short}},
		{name: "width long", args: []string{"--width=8", "-t", "x1", allBytes}},
		{name: "width long with no value", args: []string{"--width", "-t", "x1", allBytes}},
		{name: "width long empty", args: []string{"--width=", "-t", "x1", allBytes}},
		{name: "width with a bad suffix", args: []string{"-w1x", "-t", "x1", allBytes}},
		{name: "width zero", args: []string{"-w0", "-t", "x1", allBytes}},
		{name: "width of two zeros", args: []string{"-w00", "-t", "x1", allBytes}},
		{name: "width long zero", args: []string{"--width=0", "-t", "x1", allBytes}},
		{name: "width with a leading zero is decimal", args: []string{"-w010", "-t", "x1", allBytes}},
		{name: "width takes no hex", args: []string{"-w0x10", "-t", "x1", allBytes}},
		{name: "width takes no unit", args: []string{"-w8k", "-t", "x1", allBytes}},
		{name: "width takes no block unit", args: []string{"-w0b", "-t", "x1", allBytes}},
		{name: "width with a large unit", args: []string{"-w1E", "-t", "x1", allBytes}},
		{name: "width that is a unit only", args: []string{"-wk", "-t", "x1", allBytes}},
		{name: "width with a plus sign", args: []string{"-w+4", "-t", "x1", short}},
		{name: "width past what can be held", args: []string{"-w9223372036854775807", "-t", "x1", allBytes}},
		{name: "width one with characters", args: []string{"-w1", "-t", "c", allBytes}},
		{name: "width seventeen", args: []string{"-w17", "-t", "c", allBytes}},
		{name: "width fourteen for two-byte units", args: []string{"-w14", "-t", "x2", allBytes}},

		{name: "elision", args: []string{"-t", "x1", dup}},
		{name: "elision of a whole file", args: []string{zeros}},
		{name: "no elision", args: []string{"-v", "-t", "x1", dup}},
		{name: "no elision of a whole file", args: []string{"-v", zeros}},
		{name: "no elision long", args: []string{"--output-duplicates", "-t", "x1", dup}},
		{name: "elision at a narrower width", args: []string{"-t", "x1", "-w8", dup}},
		{name: "elision at a wider width", args: []string{"-t", "x1", "-w64", dup}},
		{name: "elision cut short", args: []string{"-t", "x1", "-N", "20", dup}},
		{name: "elision starting mid file", args: []string{"-t", "x1", "-j", "16", dup}},
		{name: "elision past a read block", args: []string{"-t", "x1", big}},

		{name: "endian big", args: []string{"--endian=big", "-t", "x2", allBytes}},
		{name: "endian little", args: []string{"--endian=little", "-t", "x2", allBytes}},
		{name: "endian big four bytes", args: []string{"--endian=big", "-t", "x4", allBytes}},
		{name: "endian big eight bytes", args: []string{"--endian=big", "-t", "x8", allBytes}},
		{name: "endian big single bytes", args: []string{"--endian=big", "-t", "x1", allBytes}},
		{name: "endian big characters", args: []string{"--endian=big", "-t", "c", allBytes}},
		{name: "endian big floats", args: []string{"--endian=big", "-t", "f4", "-t", "f8", f4}},
		{name: "endian big at a partial unit", args: []string{"--endian=big", "-t", "x2", "-w4", short}},
		{name: "endian is not one of the two", args: []string{"--endian=x", "-t", "x2", allBytes}},
		{name: "endian abbreviated", args: []string{"--e=big", "-t", "x2", allBytes}},

		{name: "strings", args: []string{"-S", "3", strs}},
		{name: "strings of two", args: []string{"-S", "2", strs}},
		{name: "strings of four", args: []string{"-S", "4", strs}},
		{name: "strings of one", args: []string{"-S", "1", strs}},
		{name: "strings of none", args: []string{"-S", "0", strs}},
		{name: "strings glued", args: []string{"-S3", strs}},
		{name: "strings long", args: []string{"--strings=2", strs}},
		{name: "strings long with no value", args: []string{"--strings", strs}},
		{name: "strings needs a value in the short form", args: []string{"-S", strs}},
		{name: "strings with no address", args: []string{"-S", "3", "-A", "n", strs}},
		{name: "strings in hex addresses", args: []string{"-A", "x", "-S", "2", strs}},
		{name: "strings of every byte", args: []string{"-S", "3", allBytes}},
		{name: "strings of arbitrary bytes", args: []string{"-S", "3", random}},
		{name: "strings skipping", args: []string{"-S", "3", "-j", "4", strs}},
		{name: "strings bounded", args: []string{"-S", "3", "-N", "12", strs}},
		{name: "strings and a type", args: []string{"-S", "3", "-t", "x1", strs}},
		{name: "strings and duplicates", args: []string{"-S", "3", "-v", strs}},
		{name: "strings longer than int", args: []string{"-S", "2147483648", strs}},
		{name: "strings at int max", args: []string{"-S", "2147483647", strs}},
		{name: "strings longer than unsigned int", args: []string{"-S", "4294967296", strs}},
		{name: "strings wrapping to a short length", args: []string{"-S", "4294967299", strs}},
		{name: "strings of eight gibibytes", args: []string{"-S", "8589934592", strs}},
		{name: "strings long option longer than int", args: []string{"--strings=2147483648", strs}},
		{name: "strings at ptrdiff max", args: []string{"-S", "9223372036854775807", strs}},
		{name: "strings past ptrdiff max", args: []string{"-S", "9223372036854775808", strs}},
		{name: "strings at uintmax", args: []string{"-S", "18446744073709551615", strs}},
		{name: "strings past uintmax", args: []string{"-S", "18446744073709551616", strs}},

		{name: "x1 at width one", args: []string{"-w1", "-t", "x1", random}},
		{name: "x2 at width two", args: []string{"-w2", "-t", "x2", random}},
		{name: "x4 at width four", args: []string{"-w4", "-t", "x4", random}},
		{name: "x8 at width eight", args: []string{"-w8", "-t", "x8", random}},
		{name: "x8 at width sixty-four", args: []string{"-w64", "-t", "x8", random}},
		{name: "x1 at width sixty-four", args: []string{"-w64", "-t", "x1", random}},
		{name: "o1 at width one", args: []string{"-w1", "-t", "o1", random}},
		{name: "o2 at width two", args: []string{"-w2", "-t", "o2", random}},
		{name: "o4 at width four", args: []string{"-w4", "-t", "o4", random}},
		{name: "o8 at width eight", args: []string{"-w8", "-t", "o8", random}},
		{name: "o8 at width sixty-four", args: []string{"-w64", "-t", "o8", random}},
		{name: "o4 at width thirty-two", args: []string{"-w32", "-t", "o4", random}},
		{name: "d1 at width one", args: []string{"-w1", "-t", "d1", random}},
		{name: "d2 at width sixteen", args: []string{"-w16", "-t", "d2", random}},
		{name: "d4 at width thirty-two", args: []string{"-w32", "-t", "d4", random}},
		{name: "d8 at width sixty-four", args: []string{"-w64", "-t", "d8", random}},
		{name: "u1 at width sixty-four", args: []string{"-w64", "-t", "u1", random}},
		{name: "u2 at width two", args: []string{"-w2", "-t", "u2", random}},
		{name: "u4 at width sixteen", args: []string{"-w16", "-t", "u4", random}},
		{name: "u8 at width sixty-four", args: []string{"-w64", "-t", "u8", random}},
		{name: "signed sizes over arbitrary bytes", args: []string{"-t", "dC", "-t", "dS", "-t", "dI", "-t", "dL", random}},
		{name: "unsigned sizes over arbitrary bytes", args: []string{"-t", "uC", "-t", "uS", "-t", "uI", "-t", "uL", random}},
		{name: "octal sizes over arbitrary bytes", args: []string{"-t", "oC", "-t", "oS", "-t", "oI", "-t", "oL", random}},
		{name: "hex sizes over arbitrary bytes", args: []string{"-t", "xC", "-t", "xS", "-t", "xI", "-t", "xL", random}},
		{name: "the extremes of every signed size", args: []string{"-t", "d1", "-t", "d2", "-t", "d4", "-t", "d8", zeros, allBytes}},
		{name: "a at width one", args: []string{"-w1", "-t", "a", allBytes}},
		{name: "named characters at width sixty-four", args: []string{"-w64", "-t", "a", allBytes}},
		{name: "characters at width sixty-four", args: []string{"-w64", "-t", "c", allBytes}},

		{name: "hex padded by octal", args: []string{"-t", "x1", "-t", "o2", random}},
		{name: "octal padded by decimal", args: []string{"-t", "o8", "-t", "d1", random}},
		{name: "hex padded by characters", args: []string{"-t", "x8", "-t", "c", random}},
		{name: "decimal padded by named characters", args: []string{"-t", "d2", "-t", "a", random}},
		{name: "unsigned padded by a float", args: []string{"-t", "u4", "-t", "f8", random}},
		{name: "one type string of two hex sizes", args: []string{"-t", "x1x8", random}},
		{name: "one type string of two octal sizes", args: []string{"-t", "o1o8", random}},
		{name: "padding on a short last block", args: []string{"-t", "x1", "-t", "o8", "-t", "c", short}},

		{name: "octal label past seven digits", args: []string{"--traditional", short, "4", "20000000"}},
		{name: "hex label of seven digits", args: []string{"--traditional", "-A", "x", short, "4", "0x1000000"}},
		{name: "hex label of eight digits", args: []string{"--traditional", "-A", "x", short, "4", "0x12345678"}},
		{name: "decimal label past seven digits", args: []string{"--traditional", "-A", "d", short, "4", "12345678."}},
		{name: "no address with a label past its width", args: []string{"--traditional", "-A", "n", short, "4", "20000000"}},
		{name: "address none with octal eight-byte units", args: []string{"-A", "n", "-t", "o8", random}},
		{name: "address decimal with hex eight-byte units", args: []string{"-A", "d", "-t", "x8", big}},
		{name: "address hex with octal eight-byte units", args: []string{"-A", "x", "-t", "o8", big}},
		{name: "address decimal at width one", args: []string{"-A", "d", "-w1", "-t", "x1", short}},

		{name: "skip to the last byte", args: []string{"-j", "15", "-N", "1", "-t", "x8", short}},
		{name: "read one past a block", args: []string{"-N", "17", "-t", "x8", allBytes}},
		{name: "skip one and read a block of eight-byte units", args: []string{"-j", "1", "-N", "16", "-t", "x8", allBytes}},
		{name: "read three bytes as two-byte units", args: []string{"-N", "3", "-t", "x2", allBytes}},
		{name: "read one byte as an eight-byte octal unit", args: []string{"-N", "1", "-t", "o8", allBytes}},
		{name: "read one byte as an eight-byte signed unit", args: []string{"-N", "1", "-t", "d8", allBytes}},
		{name: "skip to a read boundary", args: []string{"-j", "65536", "-t", "x1", big}},
		{name: "skip just short of a read boundary", args: []string{"-j", "65530", "-t", "x1", big}},
		{name: "read to a read boundary", args: []string{"-N", "65536", "-t", "x8", big}},
		{name: "read past a read boundary", args: []string{"-N", "65540", "-t", "x8", big}},
		{name: "a short last block of eight-byte units at width thirty-two", args: []string{"-w32", "-t", "o8", random}},
		{name: "a short last block of eight-byte hex at width sixty-four", args: []string{"-w64", "-t", "x8", "--endian=big", random}},

		{name: "fold across a read", args: []string{"-t", "x1", dupBig}},
		{name: "fold across a read at width seven", args: []string{"-w7", "-t", "x1", dupBig}},
		{name: "fold across a read at width three", args: []string{"-w3", dupBig}},
		{name: "fold across a read at width sixty-four", args: []string{"-w64", "-t", "x8", dupBig}},
		{name: "no fold across a read", args: []string{"-v", "-t", "x8", dupBig}},
		{name: "no fold across a read at width seven", args: []string{"-v", "-w7", "-t", "x1", dupBig}},
		{name: "fold cut at the seam", args: []string{"-N", "66001", "-t", "x1", dupBig}},
		{name: "fold from the seam", args: []string{"-j", "65536", "-t", "x1", dupBig}},
		{name: "no fold of the big file", args: []string{"-v", "-t", "x8", big}},
		{name: "fold of the big file at width seven", args: []string{"-w7", "-t", "x1", big}},

		{name: "endian big octal eight bytes", args: []string{"--endian=big", "-t", "o8", random}},
		{name: "endian big signed four bytes", args: []string{"--endian=big", "-t", "d4", random}},
		{name: "endian big unsigned two bytes", args: []string{"--endian=big", "-t", "u2", random}},
		{name: "endian little hex eight bytes", args: []string{"--endian=little", "-t", "x8", random}},
		{name: "endian little signed eight bytes", args: []string{"--endian=little", "-t", "d8", random}},
		{name: "endian big at a partial eight-byte unit", args: []string{"--endian=big", "-t", "x8", "-w7", short}},
		{name: "endian big unsigned at width seven", args: []string{"--endian=big", "-t", "u2", "-w7", short}},

		{name: "z trailer at width sixty-four", args: []string{"-t", "x1z", "-w64", random}},
		{name: "z trailer at width seven", args: []string{"-t", "o2z", "-w7", short}},
		{name: "z trailer on eight-byte units", args: []string{"-t", "x8z", random}},
		{name: "z trailer with a fold", args: []string{"-t", "x1z", dupBig}},

		{name: "strings across a read", args: []string{"-S", "3", strsBig}},
		{name: "strings across a read in hex", args: []string{"-A", "x", "-S", "3", strsBig}},
		{name: "strings across a read with no address", args: []string{"-A", "n", "-S", "3", strsBig}},
		{name: "strings as long as the run across a read", args: []string{"-S", "66000", strsBig}},
		{name: "strings longer than the run across a read", args: []string{"-S", "66001", strsBig}},
		{name: "strings bounded at the seam", args: []string{"-S", "3", "-N", "65536", strsBig}},
		{name: "strings bounded just past the run", args: []string{"-S", "3", "-N", "66001", strsBig}},
		{name: "strings skipping to the seam", args: []string{"-S", "3", "-j", "65536", strsBig}},
		{name: "strings skipping into the run", args: []string{"-S", "3", "-j", "65990", strsBig}},
		{name: "strings cut by the limit", args: []string{"-S", "3", "-N", "4", runLim}},
		{name: "strings cut by the limit at N", args: []string{"-S", "3", "-N", "3", runLim}},
		{name: "strings cut by the limit at N plus one", args: []string{"-S", "3", "-N", "4", "-j", "0", runLim}},
		{name: "strings cut by a limit past the terminator", args: []string{"-S", "3", "-N", "9", runLim}},
		{name: "strings cut by the limit after a skip", args: []string{"-S", "3", "-j", "2", "-N", "4", runLim}},
		{name: "strings cut by the limit in decimal", args: []string{"-A", "d", "-S", "3", "-N", "4", runLim}},
		{name: "strings cut by the limit in hex", args: []string{"-A", "x", "-S", "3", "-N", "4", runLim}},
		{name: "strings cut by the limit with no address", args: []string{"-A", "n", "-S", "3", "-N", "4", runLim}},
		{name: "strings cut by the limit shorter than N", args: []string{"-S", "5", "-N", "4", runLim}},
		{name: "strings cut by the limit at end of file", args: []string{"-S", "3", "-N", "4", noTerm}},
		{name: "strings cut by end of file", args: []string{"-S", "3", noTerm}},
		{name: "strings cut by end of file under a limit", args: []string{"-S", "3", "-N", "5", noTerm}},
		{name: "strings cut by the limit across files", args: []string{"-S", "3", "-N", "6", noTerm, noTerm}},
		{name: "strings cut by the limit across a read", args: []string{"-S", "3", "-N", "65540", strsBig}},

		{name: "offset operand", args: []string{short, "4"}},
		{name: "signed offset operand", args: []string{short, "+4"}},
		{name: "offset operand alone", args: []string{"+4"}, stdin: "abcdefgh"},
		{name: "hex offset operand", args: []string{short, "+0x4"}},
		{name: "block offset operand", args: []string{short, "+4b"}},
		{name: "an offset with a trailing point is decimal", args: []string{short, "+4."}},
		{name: "an offset with a point before its b", args: []string{short, "+4.b"}},
		{name: "an offset with a point inside it is a file", args: []string{short, "+4.0"}},
		{name: "a hex offset with a trailing point is not hex", args: []string{short, "+0x4."}},
		{name: "an offset too large to hold", args: []string{short, "+99999999999999999999."}},
		{name: "an octal offset too large to hold", args: []string{short, "+7777777777777777777777777"}},
		{name: "an offset a traditional letter allows", args: []string{"-x", short, "4"}},
		{name: "a modern option refuses the offset", args: []string{"-t", "x1", short, "4"}},
		{name: "an offset is not read from three operands", args: []string{short, short, "+4"}},
		{name: "traditional offset", args: []string{"--traditional", "-t", "x1", short, "4"}},
		{name: "traditional offset and label", args: []string{"--traditional", short, "4", "5"}},
		{name: "traditional label in decimal", args: []string{"--traditional", "-A", "d", short, "4", "5"}},
		{name: "traditional label with no address", args: []string{"--traditional", "-A", "n", short, "4", "5"}},
		{name: "traditional label and two specs", args: []string{"--traditional", "-t", "x1", "-t", "c", short, "4", "5"}},
		{name: "traditional two offsets", args: []string{"--traditional", "4", "5"}, stdin: "abcdefghij"},
		{name: "traditional one offset", args: []string{"--traditional", "+4"}, stdin: "abcdefghij"},
		{name: "traditional one file", args: []string{"--traditional", short}},
		{name: "traditional with nothing", args: []string{"--traditional"}, stdin: "abc"},
		{name: "traditional second operand is not an offset", args: []string{"--traditional", short, short}},
		{name: "traditional third operand is not an offset", args: []string{"--traditional", short, "4", "x"}},
		{name: "traditional four operands", args: []string{"--traditional", "a", "b", "c", "d"}},
		{name: "an eight is not octal", args: []string{"--traditional", short, "4", "8"}},

		{name: "missing file", args: []string{missing}},
		{name: "two missing files", args: []string{missing, missing}},
		{name: "a missing file before a real one", args: []string{"-A", "o", "-t", "x1", missing, short}},
		{name: "a missing file and stdin", args: []string{missing, "-"}, stdin: ""},
		{name: "a directory operand", args: []string{d}},
		{name: "a directory on stdin", args: []string{"-c"}, stdinPath: d},
		{name: "a directory on stdin as an operand", args: []string{"-c", "-"}, stdinPath: d},
		{name: "a directory on stdin before a file", args: []string{"-c", "-", hello}, stdinPath: d},
		{name: "a directory on stdin before a file, narrow", args: []string{"-w4", "-t", "x1", "-", hello, hello}, stdinPath: d},
		{name: "a missing file between two files", args: []string{"-c", hello, missing, hello}},
		{name: "a missing file between two files, narrow", args: []string{"-w4", "-v", "-t", "x1", hello, missing, hello}},
		{name: "a directory on stdin after a file", args: []string{"-c", hello, "-"}, stdinPath: d},
		{name: "a directory on stdin with a skip", args: []string{"-j", "1", "-c"}, stdinPath: d},
		{name: "a directory on stdin with strings", args: []string{"-S", "1"}, stdinPath: d},
		{name: "an operand that is not valid UTF-8", args: []string{raw}},
		{name: "invalid option", args: []string{"-Q", hello}},
		{name: "unrecognized long option", args: []string{"--nope", hello}},
		{name: "ambiguous s", args: []string{"--s", hello}},
		{name: "unambiguous t", args: []string{"--t", hello}},
		{name: "unambiguous w", args: []string{"--w", hello}},
		{name: "unambiguous a", args: []string{"--a", hello}},
		{name: "unambiguous o", args: []string{"--o", hello}},
		{name: "unambiguous f", args: []string{"--f", hello}},
		{name: "format wants an argument", args: []string{"--format"}},
		{name: "radix wants an argument", args: []string{"-A"}},
		{name: "skip wants an argument", args: []string{"-j"}},
		{name: "help with a value", args: []string{"--help=x", hello}},
		{name: "version with a value", args: []string{"--vers=x", hello}},
		{name: "double dash", args: []string{"--", hello}},
		{name: "an option after the operand", args: []string{hello, "-t", "x1"}},
	}

	cases = append(cases,
		invocation{name: "posixly correct stops at the operand", args: []string{hello, "-c"}, env: []string{"POSIXLY_CORRECT=1"}},
		invocation{name: "closed stdout", args: []string{hello}, stdout: stdoutClosed},
		invocation{name: "closed stdout with nothing to write", args: []string{empty}, stdout: stdoutClosed},
		invocation{name: "full stdout", args: []string{hello}, stdout: stdoutFull},
	)
	// GNU reads a count of -j, -N and -S in the base that its prefix names,
	// with a sign, and with a suffix. Each value is one case for each option.
	counts := []string{
		"010", "0010", "077", "08", "09", "018", "0778", "+010", "-08", "+08",
		"0b", "0B", "0b1", "0B11", "0b2", "0b12", "0b1k", "0b1b", "0bb", "0b0b1", "0bk", "-0b0",
		"0x", "0X", "0xg", "0xk", "0xx", "0x1k", "0xfKB", "0xfKiB", "0xb", "0xB", "0xbB", "0x1bb", "0x0k", "0x1p3", "+0x10", "-0x1", "-0x", "0o7",
		"-0", "-00", "-0k", "-0kB", "-0Z", "-1", "-1k", "-1x", "-1Z", "-5 ", "- 5", "+5", "++5", "+-5", "+ 5", " 5", "\t5", "5 ", " -0", "  +5", " 5k", " k",
		"k", "K", "m", "M", "g", "G", "t", "T", "P", "E", "Z", "Y", "R", "Q", "+k", "-k",
		"KB", "kB", "KiB", "kiB", "MB", "mB", "MiB", "miB", "Ki", "KBB", "Kk",
		"5m", "5mB", "5miB", "5kD", "5MD", "5ki", "5kBB", "5bi", "1c", "1w", "1B", "1D", "1kb", "1bk", "1bB", "1biB", "1gB", "07b", "07B", "07kB",
		"0Z", "0Q", "00b", "0e", "1e3", "1.5", "1,", "1_0", "1 k", "1k0", "1kB0", "+", "-", " ",
	}
	limits := []string{
		"7E", "8E", "7EB", "9EB", "10EB", "8EiB", "1Z", "1ZB", "1Q", "1QiB",
		"9223372036854775807", "9223372036854775808", "18446744073709551615", "9223372036854775807k", "99999999999999999999k",
		"99999999999999999999x", "9223372036854775808x", "-99999999999999999999", "-99999999999999999999x", "-99999999999999999999k",
		"0x7fffffffffffffff", "0x8000000000000000", "0xffffffffffffffff", "0x10000000000000000",
		"0777777777777777777777", "01000000000000000000000",
		"0b111111111111111111111111111111111111111111111111111111111111111", "0b1000000000000000000000000000000000000000000000000000000000000000",
		"18014398509481983b", "18014398509481984b", "9007199254740991k", "9007199254740992k", "9223372036854775kB", "9223372036854776kB",
	}
	for _, v := range counts {
		cases = append(cases,
			invocation{name: "read count " + v, args: []string{"-N", v, "-t", "x1", allBytes}, darwinLibcDefect: odBinaryDefect(v)},
			invocation{name: "skip count " + v, args: []string{"-j", v, "-t", "x1", allBytes}, darwinLibcDefect: odBinaryDefect(v)},
		)
		// GNU allocates the count of -S, and the result of a count of 1 GiB
		// or more depends on the memory of the host.
		if v == "G" || v == "T" || v == "P" || v == "E" {
			continue
		}
		cases = append(cases,
			invocation{name: "strings count " + v, args: []string{"-S", v, strs}, darwinLibcDefect: odBinaryDefect(v)},
			invocation{name: "strings long count " + v, args: []string{"--strings=" + v, strs}, darwinLibcDefect: odBinaryDefect(v)},
		)
	}
	for _, v := range limits {
		cases = append(cases,
			invocation{name: "read limit " + v, args: []string{"--read-bytes=" + v, "-t", "x1", short}, darwinLibcDefect: odBinaryDefect(v)},
			invocation{name: "skip limit " + v, args: []string{"--skip-bytes=" + v, "-t", "x1", short}, darwinLibcDefect: odBinaryDefect(v)},
		)
	}
	// A width is a decimal number above zero, with a sign and with no suffix.
	widths := []string{
		"0", "00", "+0", "-0", "-1", "-5", "08", "09", "010", "018", "+16", " 16", "16 ", "0x10", "0x", "-0x", "0b11",
		"16k", "1k", "k", "b", "B", "4b", "4B", "4c", "1KB", "1M", "1.5", "1e1", "+", "-", "++1", "-1x", "-5 ", "x",
		"9223372036854775808", "99999999999999999999", "99999999999999999999x", "99999999999999999999k",
		"-99999999999999999999", "-99999999999999999999x", "0777777777777777777777",
	}
	for _, v := range widths {
		cases = append(cases,
			invocation{name: "width " + v, args: []string{"-w" + v, "-t", "x1", short}},
			invocation{name: "width long " + v, args: []string{"--width=" + v, short}},
		)
	}
	wide := odFile(t, dir, "wide", []byte(strings.Repeat("A", 3*8192)+"abc"))
	cases = append(cases,
		invocation{name: "wide duplicate rows and partial unit", args: []string{"-w8192", "-t", "o4x2z", wide}},
		invocation{name: "wide row across files", args: []string{"-w5100", "-t", "d4x1", short, wide}},
	)
	// Each option that names a type is refused with -S, in each order.
	for _, f := range []string{"a", "b", "c", "d", "D", "e", "f", "F", "h", "H", "i", "I", "l", "L", "o", "O", "s", "x", "X", "B"} {
		cases = append(cases,
			invocation{name: "strings with -" + f, args: []string{"-S2", "-" + f, strs}},
			invocation{name: "-" + f + " then strings", args: []string{"-" + f, "--strings", strs}},
		)
	}
	cases = append(cases,
		invocation{name: "strings with a format", args: []string{"-S", "2", "-t", "x1", strs}},
		invocation{name: "strings at the largest count", args: []string{"-S", "9223372036854775807", strs}},
		invocation{name: "strings past the largest count", args: []string{"-S", "8E", strs}},
		invocation{name: "strings at the largest hex count", args: []string{"-S", "0x7fffffffffffffff", strs}},
		invocation{name: "strings with an option that names no type", args: []string{"-S2", "-v", "-w4", "-j1", "-N12", "-Ax", "--endian=big", strs}},
	)
	return cases
}

func TestOd(t *testing.T) {
	requireParity(t, "od", odCases(t))
}

func TestOdHelpVersion(t *testing.T) {
	requireHelp(t, "od", []string{"--help"}, 0)
	requireVersion(t, "od", []string{"--version"}, 0)
}

// GNU prints a single row for this input at every width below. Pin that
// output without requiring the oracle to reserve several GiB on each runner.
func TestOdWideRowOnShortInput(t *testing.T) {
	bin := fernBin(t, "od")
	for _, width := range []string{"536870912", "1073741824", "2147483647", "2147483648", "3037000500"} {
		argv := crossArgv(bin, "-w"+width, "-tx1")
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Stdin = strings.NewReader("0123456789abcdef!")
		got, err := cmd.CombinedOutput()
		const want = "0000000 30 31 32 33 34 35 36 37 38 39 61 62 63 64 65 66 21\n0000021\n"
		if err != nil || string(got) != want {
			t.Errorf("width %s: got %q, %v; want %q", width, got, err, want)
		}
	}
}

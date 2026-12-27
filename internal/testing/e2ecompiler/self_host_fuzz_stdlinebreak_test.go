package e2ecompiler

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// linebreakPicks has a code point for each class that ASCII does not have,
// and more than one for the classes with the most rules. The reader
// `linebreak` of tests/fuzz/stdparse.fern has the same list.
var linebreakPicks = [64]rune{
	0x200D, 0x200D, 0x0301, 0x0301, 0x200B, 0x2060, 0x00A0, 0x16FE4,
	0x1F1E6, 0x1F1E7, 0x1F1E6, 0x00AB, 0x2018, 0x00BB, 0x201D, 0x275B,
	0x1B05, 0x1B05, 0x1B50, 0x1B44, 0x1B44, 0x1BF2, 0x25CC, 0x11003,
	0x05D0, 0x05D0, 0x00AD, 0x058A, 0x2014, 0x2014, 0xFFFC, 0x00B4,
	0x3000, 0x3001, 0x3008, 0xFE15, 0xFF05, 0xFF04, 0x3005, 0x203C,
	0x4E2D, 0x1B5C, 0x1F02C, 0x1F80C, 0x23E9, 0x261D, 0x270A, 0x1F3FB,
	0x1100, 0x1161, 0x11A8, 0xAC00, 0xAC01, 0x2024, 0xFE19, 0x0085,
	0x2028, 0x00E9, 0x0E01, 0x0E31, 0x1F600, 0x20A9, 0x00B0, 0x0F3B,
}

// linebreakText gives the text of an input. An even first byte gives the
// other bytes as they are. An odd first byte gives a character for each
// other byte: the ASCII character, or a code point of linebreakPicks.
func linebreakText(in []byte) []byte {
	if len(in) == 0 {
		return nil
	}
	if in[0]&1 == 0 {
		return in[1:]
	}
	var out []byte
	for _, v := range in[1:] {
		if v < 128 {
			out = append(out, v)
		} else {
			out = utf8.AppendRune(out, linebreakPicks[v&63])
		}
	}
	return out
}

func linebreakSeeds(testing.TB) [][]byte {
	var seeds [][]byte
	for _, s := range []string{
		"", "\x00", "\x00Hello world", "\x00a\nb\r\nc\rd", "\x00well-known e.g. $1,234.50 (a) [b]", "\x00\"x\" 'y' (\"z\")",
		"\x00\xe6\x97\xa5\xe6\x9c\xac\xe8\xaa\x9e\xe3\x80\x82", "\x00e\xcc\x81 x \xcc\x81a", "\x00a\xffb \xe3\x81", "\x00\xf0\x9f\x87\xa9\xf0\x9f\x87\xaa\xf0\x9f\x87\xab",
		"\x00\xed\xa0\x80 \xc0\xaf \xf4\x90\x80\x80", "\x00$(1,2) %[3] +(a)", "\x00a - b -c 1-2 \xd7\x90-b",
		"\x01a\x80\xa8b", "\x01\x88\x89\x8a\x88 x", "\x01\x8b a\x8d \x8ca\x8e", "\x01\x90\x93\x90 \x90\x94\x95", "\x01\x90\x90\x95 \x96\x93\x90",
		"\x01\x98-a \x98\x9a\x98", "\x01a\x9c\x9c b\x9d\x9e", "\x01\xa0\xa1\xa2\xa3\xa4\xa5\xa6\xa7", "\x01\xa8\xa9\xaa\xab\xac\xad\xae\xaf",
		"\x01\xb0\xb1\xb2\xb3\xb4\xb5\xb6\xb7", "\x01\xb8a\xb9\xba\xbb\xbc\xbd\xbe\xbf", "\x01\x84\x82 \x82\x80\x82", "\x01$\xa2(1.5,2)\xa4", "\x01 , 1 \x8e \x8d",
		"\x01\"\xa8\"\xa8 \xa8'a'\xa8", "\x01a\x85 b\x86 c", "\x01\xad\xaf\x80\xae",
	} {
		seeds = append(seeds, []byte(s))
	}
	return seeds
}

type lbSymbol struct {
	class         string
	east, picture bool
}

type lbTable struct {
	symbols []lbSymbol
	pages   []int
	blocks  []int
}

var (
	lbTableOnce sync.Once
	lbTableData lbTable
	lbTableErr  error
)

func lbNumbers(src, name string) ([]int, error) {
	m := regexp.MustCompile(`(?s)pub const ` + name + `: u8\[\] = \[(.*?)\];`).FindStringSubmatch(src)
	if m == nil {
		return nil, fmt.Errorf("the table has no %s", name)
	}
	var out []int
	for _, f := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		v, err := strconv.Atoi(f)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// linebreakTable reads the symbol of each code point from the table of
// std/linebreak. The model has its own copy of the rules, and it does not
// read the states of the table.
func linebreakTable() (lbTable, error) {
	lbTableOnce.Do(func() {
		raw, err := os.ReadFile(e2eharness.RepoPath("internal", "stdlib", "std", "linebreak", "table.fern"))
		if err != nil {
			lbTableErr = err
			return
		}
		src := string(raw)
		from := strings.Index(src, "rules read:\n")
		to := strings.Index(src, "pub const SYMBOLS")
		if from < 0 || to < from {
			lbTableErr = fmt.Errorf("the table has no list of symbols")
			return
		}
		list := strings.ReplaceAll(src[from+len("rules read:\n"):to], "//", " ")
		for i, entry := range strings.Split(strings.TrimSuffix(strings.Join(strings.Fields(list), " "), "."), ", ") {
			f := strings.Fields(entry)
			if len(f) < 2 || f[0] != strconv.Itoa(i) {
				lbTableErr = fmt.Errorf("the symbol %d of the table is %q", i, entry)
				return
			}
			lbTableData.symbols = append(lbTableData.symbols, lbSymbol{f[1], strings.Contains(entry, "East Asian"), strings.Contains(entry, "reserved picture")})
		}
		if lbTableData.pages, lbTableErr = lbNumbers(src, "PAGES"); lbTableErr != nil {
			return
		}
		lbTableData.blocks, lbTableErr = lbNumbers(src, "BLOCKS")
	})
	return lbTableData, lbTableErr
}

func (t lbTable) symbol(cp rune) lbSymbol {
	return t.symbols[t.blocks[t.pages[cp>>8]<<8|int(cp&255)]]
}

func lbIn(c string, list ...string) bool {
	for _, x := range list {
		if c == x {
			return true
		}
	}
	return false
}

func lbLetter(c string) bool  { return lbIn(c, "AL", "HL", "DC") }
func lbQuote(c string) bool   { return lbIn(c, "QU", "QU_PI", "QU_PF") }
func lbHard(c string) bool    { return lbIn(c, "BK", "CR", "LF", "NL") }
func lbAksara(c string) bool  { return lbIn(c, "AK", "DC", "AS") }
func lbJamo(c string) bool    { return lbIn(c, "JL", "JV", "JT", "H2", "H3") }
func lbNoMarks(c string) bool { return lbHard(c) || lbIn(c, "SP", "ZW") }

func lbBeforeInitial(c string) bool {
	return lbHard(c) || lbQuote(c) || lbIn(c, "sot", "OP", "GL", "SP", "ZW")
}

func lbAfterFinal(c string) bool {
	return lbHard(c) || lbQuote(c) || lbIn(c, "SP", "GL", "WJ", "CL", "CP", "EX", "IS", "SY", "ZW", "eot")
}

func lbBeforeHyphen(c string) bool {
	return lbHard(c) || lbIn(c, "sot", "SP", "ZW", "CB", "GL")
}

// lbRule gives the break before the unit k of us: '!', '/' for a break
// that is permitted, or 'x'. The rules are those of UAX #14 of Unicode
// 18.0.0, in their order, without LB8a.
func lbRule(us []lbSymbol, k int) byte {
	at := func(j int) string {
		if j < 0 {
			return "sot"
		}
		if j >= len(us) {
			return "eot"
		}
		return us[j].class
	}
	east := func(j int) bool { return j >= 0 && j < len(us) && us[j].east }
	numberBefore := func(j int) bool {
		for lbIn(at(j), "SY", "IS") {
			j--
		}
		return at(j) == "NU"
	}
	a, b := at(k-1), at(k)
	switch {
	case a == "BK":
		return '!'
	case a == "CR" && b == "LF":
		return 'x'
	case lbIn(a, "CR", "LF", "NL"):
		return '!'
	case lbHard(b), lbIn(b, "SP", "ZW"):
		return 'x'
	}
	p := k - 1
	for at(p) == "SP" {
		p--
	}
	q := at(p)
	idLike := func(c string) bool { return lbIn(c, "ID", "EB", "EM") }
	switch {
	case q == "ZW":
		return '/'
	case b == "WJ" || a == "WJ", a == "GL":
		return 'x'
	case !lbIn(a, "SP", "HY", "HH") && b == "GL":
		return 'x'
	case lbIn(b, "CL", "CP", "EX", "SY"), q == "OP":
		return 'x'
	case q == "QU_PI" && lbBeforeInitial(at(p-1)):
		return 'x'
	case b == "QU_PF" && lbAfterFinal(at(k+1)):
		return 'x'
	case a == "SP" && b == "IS" && at(k+1) == "NU":
		return '/'
	case b == "IS":
		return 'x'
	case b == "NS" && lbIn(q, "CL", "CP"), b == "B2" && q == "B2":
		return 'x'
	case a == "SP":
		return '/'
	case lbIn(b, "QU", "QU_PF") || lbIn(a, "QU", "QU_PI"):
		return 'x'
	case lbQuote(b) && !east(k-1), lbQuote(b) && (at(k+1) == "eot" || !east(k+1)):
		return 'x'
	case lbQuote(a) && !east(k), lbQuote(a) && (at(k-2) == "sot" || !east(k-2)):
		return 'x'
	case b == "CB" || a == "CB":
		return '/'
	case lbIn(a, "HY", "HH") && lbLetter(b) && lbBeforeHyphen(at(k-2)):
		return 'x'
	case lbIn(b, "BA", "HH", "HY", "NS") || a == "BB":
		return 'x'
	case lbIn(a, "HY", "HH") && at(k-2) == "HL" && b != "HL":
		return 'x'
	case a == "SY" && b == "HL", b == "IN":
		return 'x'
	case lbLetter(a) && b == "NU" || a == "NU" && lbLetter(b):
		return 'x'
	case a == "PR" && idLike(b) || idLike(a) && b == "PO":
		return 'x'
	case lbIn(a, "PR", "PO") && lbLetter(b) || lbLetter(a) && lbIn(b, "PR", "PO"):
		return 'x'
	case lbIn(b, "PO", "PR") && (numberBefore(k-1) || lbIn(a, "CL", "CP") && numberBefore(k-2)):
		return 'x'
	case lbIn(a, "PO", "PR") && (b == "NU" || b == "OP" && (at(k+1) == "NU" || at(k+1) == "IS" && at(k+2) == "NU")):
		return 'x'
	case lbIn(a, "HY", "IS") && b == "NU", b == "NU" && numberBefore(k-1):
		return 'x'
	case a == "JL" && lbIn(b, "JL", "JV", "H2", "H3"), lbIn(a, "JV", "H2") && lbIn(b, "JV", "JT"), lbIn(a, "JT", "H3") && b == "JT":
		return 'x'
	case lbJamo(a) && b == "PO" || a == "PR" && lbJamo(b):
		return 'x'
	case lbLetter(a) && lbLetter(b), a == "AP" && lbAksara(b), lbAksara(a) && lbIn(b, "VF", "VI"):
		return 'x'
	case a == "VI" && lbAksara(at(k-2)) && lbIn(b, "AK", "DC"):
		return 'x'
	case lbAksara(a) && lbAksara(b) && at(k+1) == "VF", a == "IS" && lbLetter(b):
		return 'x'
	case (lbLetter(a) || a == "NU") && b == "OP" && !east(k):
		return 'x'
	case a == "CP" && !east(k-1) && (lbLetter(b) || b == "NU"):
		return 'x'
	}
	if a == "RI" && b == "RI" {
		j := k - 1
		for at(j) == "RI" {
			j--
		}
		if (k-1-j)%2 == 1 {
			return 'x'
		}
	}
	if b == "EM" && (a == "EB" || us[k-1].picture) {
		return 'x'
	}
	return '/'
}

// linebreakModel gives the breaks of a text as the reader prints them. It
// applies each rule at each position, with no state.
func linebreakModel(t lbTable, text []byte) []string {
	var syms []lbSymbol
	var ends []int
	for i := 0; i < len(text); {
		cp, size := utf8.DecodeRune(text[i:])
		syms = append(syms, t.symbol(cp))
		i += size
		ends = append(ends, i)
	}
	// LB9 and LB10: a unit is a character with the marks after it, and a
	// mark with no base is a letter.
	var us []lbSymbol
	var first []int
	for i, s := range syms {
		if lbIn(s.class, "CM", "ZWJ") {
			if len(us) > 0 && !lbNoMarks(us[len(us)-1].class) {
				continue
			}
			s = lbSymbol{class: "AL"}
		}
		us = append(us, s)
		first = append(first, i)
	}
	var out []string
	for k := 1; k < len(us); k++ {
		r := lbRule(us, k)
		before := first[k] - 1
		if r == 'x' || r == '/' && syms[before].class == "ZWJ" {
			continue
		}
		mark := ""
		if r == '!' {
			mark = "!"
		}
		out = append(out, strconv.Itoa(ends[before])+mark)
	}
	if len(text) > 0 {
		out = append(out, strconv.Itoa(len(text))+"!")
	}
	return out
}

func linebreakFault(in []byte, summary string) string {
	t, err := linebreakTable()
	if err != nil {
		return err.Error()
	}
	text := linebreakText(in)
	want := "linebreak " + strconv.Itoa(len(text))
	if breaks := linebreakModel(t, text); len(breaks) > 0 {
		want += " " + strings.Join(breaks, " ")
	}
	if summary != want {
		return fmt.Sprintf("the rules give %q for the text %q", want, text)
	}
	return ""
}

func linebreakAgreesWithGo(r readerRun) string {
	if fault := linebreakFault(r.input, r.summary); fault != "" {
		return fmt.Sprintf("std/linebreak gave %q: %s\ninput: %q", r.summary, fault, r.input)
	}
	return ""
}

func FuzzSelfHostStdLinebreak(f *testing.F) {
	fuzzReaderTarget(f)
}

func TestSelfHostStdLinebreakSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	r := readerTargetOf(t, "FuzzSelfHostStdLinebreak")
	for i, in := range r.seeds(t) {
		summary := runStdReader(t, bin, r.reader, in)
		if fault := r.check(readerRun{reader: r.reader, input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
}

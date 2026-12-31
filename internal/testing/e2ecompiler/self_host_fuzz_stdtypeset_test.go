package e2ecompiler

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// typesetPicks has the character of each value of an input byte. The value
// 63 gives a soft hyphen. The reader `typeset` of tests/fuzz/stdparse.fern
// has the same list.
const typesetPicks = "aeiotnshrdlmwucfgypbxkvjzqAVTMaeiotnsh            .,;!?--\n\n()\"'"

const typesetSoftHyphen = "\u00ad"

func typesetText(in []byte) []byte {
	var out []byte
	for _, v := range in[min(1, len(in)):] {
		if v&63 == 63 {
			out = append(out, typesetSoftHyphen...)
		} else {
			out = append(out, typesetPicks[v&63])
		}
	}
	return out
}

// typesetSeed gives the input for the options `bits` and a text of the
// characters of typesetPicks.
func typesetSeed(bits byte, text string) []byte {
	out := []byte{bits}
	for _, c := range strings.ReplaceAll(text, typesetSoftHyphen, "\x00") {
		if c == 0 {
			out = append(out, 63)
		} else {
			out = append(out, byte(strings.IndexRune(typesetPicks, c)))
		}
	}
	return out
}

// typesetHebrew gives the input `in` with the bit 6 in the bytes of each
// second word, from the word `first`. The harness reads a small letter
// with that bit as a Hebrew letter.
func typesetHebrew(in []byte, first int) []byte {
	out := []byte{in[0]}
	word := 0
	for _, v := range in[1:] {
		if typesetPicks[min(int(v&63), len(typesetPicks)-1)] == ' ' {
			word++
		}
		if word%2 == first%2 {
			v |= 64
		}
		out = append(out, v)
	}
	return out
}

func typesetSeeds(testing.TB) [][]byte {
	seeds := [][]byte{nil, {0}, {0xff}}
	for _, text := range []string{
		"a hyphenation of the text", "the well-known co" + typesetSoftHyphen + "operation; that is it.", "a\n\n b  c \n", " (a b) \"c d\" e, f! g?",
		"magnificent typesetting", "\n", "   ", "a - b -c d- e--f",
	} {
		for _, bits := range []byte{0x38, 0x39, 0x3a, 0x3b, 0x0e, 0x07, 0xf8} {
			seeds = append(seeds, typesetSeed(bits, text))
		}
		seeds = append(seeds, typesetHebrew(typesetSeed(0x38, text), 2), typesetHebrew(typesetSeed(0x0b, text), 1))
	}
	return seeds
}

// typesetAdvance gives the advance of an ASCII character in the plain font
// of scripts/gen-typeset-vectors.py.
func typesetAdvance(c byte) int {
	letter := c|32 >= 'a' && c|32 <= 'z'
	switch {
	case c == '-':
		return 300
	case c == 'm' || c == 'w':
		return 750
	case c == 'i' || c == 'l' || !letter:
		return 250
	case c < 'a':
		return 700
	}
	return 500
}

var (
	typesetTableOnce sync.Once
	typesetTableData map[string][]int
	typesetTableErr  error
)

// typesetPatterns reads the patterns of std/hyphen/en_us for the model of
// the hyphen target.
func typesetPatterns() (map[string][]int, error) {
	typesetTableOnce.Do(func() {
		raw, err := os.ReadFile(e2eharness.RepoPath("internal", "stdlib", "std", "hyphen", "en_us.fern"))
		if err != nil {
			typesetTableErr = err
			return
		}
		list := func(name string) []byte {
			m := regexp.MustCompile(`pub const ` + name + `: string = "([^"]*)";`).FindSubmatch(raw)
			if m == nil {
				typesetTableErr = fmt.Errorf("std/hyphen/en_us has no %s", name)
				return nil
			}
			return m[1]
		}
		patterns := list("PATTERNS")
		exceptions := list("EXCEPTIONS")
		if typesetTableErr != nil {
			return
		}
		typesetTableData = map[string][]int{}
		for _, w := range hyphenWords(patterns) {
			key, values, _ := hyphenPattern(w.text)
			typesetTableData[key] = values
		}
		for _, w := range hyphenWords(exceptions) {
			key, values := hyphenException(w.text)
			typesetTableData[key] = values
		}
	})
	return typesetTableData, typesetTableErr
}

func typesetLetter(c byte) bool {
	return c|32 >= 'a' && c|32 <= 'z'
}

// typesetWords has the places of the patterns in each word of a text that
// a line broke, by the first byte of the word. A long word has many lines,
// and the patterns read it one time.
type typesetWords map[int][]int

// inWord tells if the patterns permit a break at the byte `at` of the
// text: 2 letters of its word at the least are before it, and 3 after.
func (w typesetWords) inWord(table map[string][]int, text []byte, at int) bool {
	from, to := at, at
	for from > 0 && typesetLetter(text[from-1]) {
		from--
	}
	for to < len(text) && typesetLetter(text[to]) {
		to++
	}
	k := at - from
	if k < 2 || k > to-from-3 {
		return false
	}
	places, found := w[from]
	if !found {
		places = hyphenPlaces(table, text[from:to])
		w[from] = places
	}
	return places[k+1]&1 == 1
}

type typesetLine struct {
	from, to, width, glyphs int
	hyphen                  bool
}

func typesetLines(rest string) ([]typesetLine, error) {
	var out []typesetLine
	for _, f := range strings.Fields(rest) {
		var l typesetLine
		bounds, sizes, found := strings.Cut(f, ":")
		bounds, l.hyphen = strings.CutSuffix(bounds, "h")
		if _, err := fmt.Sscanf(strings.ReplaceAll(bounds, "-", " ")+" "+strings.ReplaceAll(sizes, ":", " "), "%d %d %d %d", &l.from, &l.to, &l.width, &l.glyphs); err != nil || !found {
			return nil, fmt.Errorf("the line %q is not a line", f)
		}
		out = append(out, l)
	}
	return out, nil
}

// typesetModel has what the model knows of a text: the places where a line
// can end, and the bytes that no line shows. Those are the spaces and the
// line feeds before a place, but not the spaces at the start of a line that
// follows a mandatory break.
type typesetModel struct {
	text      []byte
	place     map[int]bool
	mandatory []int
	hidden    []bool
}

func typesetModelOf(text []byte) (typesetModel, error) {
	m := typesetModel{text: text, place: map[int]bool{}, hidden: make([]bool, len(text))}
	t, err := linebreakTable()
	if err != nil {
		return m, err
	}
	prev := 0
	start := true
	for _, b := range linebreakModel(t, text) {
		digits, forced := strings.CutSuffix(b, "!")
		at, err := strconv.Atoi(digits)
		if err != nil {
			return m, err
		}
		end := at
		for end > prev && (text[end-1] == ' ' || text[end-1] == '\n') {
			end--
		}
		if end > prev || forced || !start {
			for i := end; i < at; i++ {
				m.hidden[i] = true
			}
		}
		m.place[at] = true
		if forced && at < len(text) {
			m.mandatory = append(m.mandatory, at)
		}
		prev = at
		start = forced
	}
	return m, nil
}

// measure gives the width of the bytes of a line with no change of its
// spaces, the count of its glyphs, and the stretch and the shrink of its
// spaces.
func (m typesetModel) measure(l typesetLine, scale int) (width, glyphs, stretch, shrink int) {
	gap := 0
	for i := l.from; i <= l.to; i++ {
		if i == l.to || !m.hidden[i] {
			stretch += gap / 2
			shrink += gap / 3
			gap = 0
		}
		if i == l.to {
			break
		}
		c := m.text[i]
		if c >= 0x80 {
			// A soft hyphen is one glyph with no width.
			if c == typesetSoftHyphen[0] {
				glyphs++
			}
			continue
		}
		width += typesetAdvance(c) * scale
		if m.hidden[i] {
			gap += typesetAdvance(c) * scale
		} else {
			glyphs++
		}
	}
	return width, glyphs, stretch, shrink
}

func (m typesetModel) allHidden(from, to int) bool {
	for i := from; i < to; i++ {
		if !m.hidden[i] {
			return false
		}
	}
	return true
}

// orderFault checks that the lines have all the text in order: a line
// starts at a place where a line can end, or in a word after a line that
// got a hyphen, and no line shows the bytes between two lines.
func (m typesetModel) orderFault(lines []typesetLine, table map[string][]int) string {
	if len(lines) == 0 {
		if len(m.text) > 0 {
			return "a text gave no line"
		}
		return ""
	}
	if lines[0].from != 0 {
		return "the first line does not start at the start of the text"
	}
	starts := map[int]bool{}
	words := typesetWords{}
	for k, l := range lines {
		starts[l.from] = true
		if l.to < l.from || l.to > len(m.text) {
			return fmt.Sprintf("the line %d ends at %d", k, l.to)
		}
		soft := strings.HasSuffix(string(m.text[l.from:l.to]), typesetSoftHyphen)
		if l.hyphen && !soft && (table == nil || !words.inWord(table, m.text, l.to)) {
			return fmt.Sprintf("the line %d got a hyphen at %d, where no word can break", k, l.to)
		}
		next := len(m.text)
		if k+1 < len(lines) {
			next = lines[k+1].from
			if next < l.to || !m.place[next] && !(l.hyphen && next == l.to) {
				return fmt.Sprintf("the line %d starts at %d, where no line can end", k+1, next)
			}
		}
		if !m.allHidden(l.to, next) {
			return fmt.Sprintf("no line shows a part of the text from %d to %d", l.to, next)
		}
	}
	for _, at := range m.mandatory {
		if !starts[at] {
			return fmt.Sprintf("no line starts after the mandatory break at %d", at)
		}
	}
	return ""
}

// widthFault checks the width and the glyphs of a line. A justified line
// has its own width or the width of its place, or it is as narrow as its
// spaces permit.
func (m typesetModel) widthFault(l typesetLine, place, scale int, justify bool) string {
	width, glyphs, stretch, shrink := m.measure(l, scale)
	if l.hyphen {
		width += 300 * scale
		glyphs++
	}
	if l.glyphs != glyphs {
		return fmt.Sprintf("the line from %d has %d glyphs, the model %d", l.from, l.glyphs, glyphs)
	}
	sound := l.width == width
	if justify && width <= place {
		sound = sound || l.width == place && stretch > 0
	}
	if justify && width > place {
		sound = l.width == max(place, width-shrink)
	}
	if !sound {
		return fmt.Sprintf("the line from %d has the width %d, and its text has %d in a place of %d", l.from, l.width, width, place)
	}
	return ""
}

func typesetFault(in []byte, summary string) string {
	if len(in) == 0 {
		if summary != "typeset none" {
			return "an input with no byte gave lines"
		}
		return ""
	}
	bits := int(in[0])
	scale := 1 + bits>>2&1
	place := (500 + bits>>3*500) * scale
	text := typesetText(in)
	rest, found := strings.CutPrefix(summary, fmt.Sprintf("typeset %d %d", len(text), place))
	if !found {
		return fmt.Sprintf("the text has %d bytes and the place %d", len(text), place)
	}
	// The harness also lays out the text with boxes, spaces after the
	// characters and parts in which no line ends.
	rest, found = strings.CutSuffix(rest, " objects-holds/holds")
	if !found {
		return "the text with boxes and parts in which no line ends has lines that are not in order, a line that starts in such a part, or a line that is lower than its box"
	}
	// Each character of the text with Hebrew letters is on its side on a
	// vertical line.
	rest, found = strings.CutSuffix(rest, " vertical-same")
	if !found {
		return "the text with Hebrew letters has other lines in faces for vertical lines"
	}
	// The harness lays out the text with Hebrew letters, and each text as
	// a paragraph from right to left.
	rest, found = strings.CutSuffix(rest, " hebrew-same")
	if !found {
		return "the text with Hebrew letters has other lines or other glyphs from right to left, or a glyph out of its place"
	}
	rest, found = strings.CutSuffix(rest, " rtl-same")
	if !found {
		return "a paragraph from right to left has other lines or other glyphs, or a glyph out of its place"
	}
	lines, err := typesetLines(rest)
	if err != nil {
		return err.Error()
	}
	m, err := typesetModelOf(text)
	if err != nil {
		return err.Error()
	}
	var table map[string][]int
	if bits&2 != 0 {
		if table, err = typesetPatterns(); err != nil {
			return err.Error()
		}
	}
	if fault := m.orderFault(lines, table); fault != "" {
		return fault
	}
	for _, l := range lines {
		if fault := m.widthFault(l, place, scale, bits&1 == 0); fault != "" {
			return fault
		}
	}
	return ""
}

func typesetAgreesWithGo(r readerRun) string {
	if fault := typesetFault(r.input, r.summary); fault != "" {
		return fmt.Sprintf("std/typeset gave %q: %s\ntext: %q\ninput: %q", r.summary, fault, typesetText(r.input), r.input)
	}
	return ""
}

func FuzzSelfHostStdTypeset(f *testing.F) {
	fuzzReaderTarget(f)
}

func TestSelfHostStdTypesetSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	r := readerTargetOf(t, "FuzzSelfHostStdTypeset")
	for i, in := range r.seeds(t) {
		summary := runStdReader(t, bin, r.reader, in)
		if fault := r.check(readerRun{reader: r.reader, input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
}

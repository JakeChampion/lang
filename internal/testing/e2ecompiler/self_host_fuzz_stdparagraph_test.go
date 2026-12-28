package e2ecompiler

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// The reader `paragraph` of tests/fuzz/stdparse.fern takes the width of a
// line in the first byte, a bit for each choice of the parameters in the
// second byte, and an item in each two bytes after them.
func paragraphSeeds(testing.TB) [][]byte {
	word := "\x00\x09"
	space := "\x03\x53"
	var seeds [][]byte
	for _, s := range []string{
		"", "\x28", "\x28\x80", "\x28\x00" + word,
		"\x24\x00" + word + space + word + space + word + space + word + space + word + space + word,
		"\x26\x10" + word + space + word + space + word + space + word + space + word + space + word,
		"\x17\x00" + word + space + "\x00\x07\x06\x20" + space + word,
		"\x17\x01" + word + space + "\x00\x07\x06\x20" + space + word,
		"\x17\x00" + word + space + "\x00\x07\x07\x20" + space + word,
		"\x19\x02" + word + "\x03\x03" + word + "\x03\x03" + word + "\x03\x03" + word,
		"\x19\x00" + word + "\x03\x03" + word + "\x03\x03" + word + "\x03\x03" + word,
		"\x64\x00" + word + "\x07\x01\x05\x04" + word + space + word,
		"\x64\x00" + word + "\x05\x04" + word + space + word,
		"\x17\x80" + word + space + word + space + word + space + word,
		"\x14\x00\x00\x0f\x00\x0f\x00\x0f\x03\x53\x00\x0f\x00\x0f",
		"\x17\x60" + word + "\x05\x05" + space + word + "\x05\x01" + space + word + "\x05\x02" + space + word,
		"\x10\x0c" + word + "\x06\x31" + "\x06\x31" + space + "\x05\x06" + "\x05\x07" + word,
		"\x00\x00" + word + space + word, "\xff\xff\xff\xff\xff\xff\xff\xff",
		"\x1a\x46" + word + "\x03\x21" + word + "\x05\x04\x00\x00",
	} {
		seeds = append(seeds, []byte(s))
	}
	return seeds
}

const (
	paraBox = iota
	paraGlue
	paraFil
	paraPenalty
	paraHyphen
	paraExplicit
)

// A paraItem has the cost of a penalty or of a hyphen in `stretch`.
type paraItem struct{ kind, width, stretch, shrink int }

type paraInput struct {
	items  []paraItem
	widths []int
	// `more` is the emergency stretch, and `first` is the first stretch.
	pretolerance, tolerance, linePenalty, adjacent, more, first int
}

// paragraphInput reads an input as the reader does.
func paragraphInput(in []byte) paraInput {
	costs := []int{0, 50, -50, 10000, -10000, 500, 9999, -9999}
	width, bits := 40, 0
	if len(in) > 0 {
		width = int(in[0])
	}
	if len(in) > 1 {
		bits = int(in[1])
	}
	p := paraInput{widths: []int{width}, pretolerance: 100, tolerance: []int{200, 100, 1000, 10000}[bits>>2&3], linePenalty: 10, adjacent: 10000}
	if bits&1 != 0 {
		p.pretolerance = -1
	}
	if bits&2 != 0 {
		p.more = 6
	}
	if bits&16 != 0 {
		p.widths = []int{width + 7, width}
	}
	if bits&32 != 0 {
		p.adjacent = 0
	}
	if bits&64 != 0 {
		p.linePenalty = 50
	}
	if bits&66 == 66 {
		p.first = 2
	}
	for i := 2; i+1 < len(in); i += 2 {
		kind, v := int(in[i])%8, int(in[i+1])
		wide := v >> 4 & 3
		switch {
		case kind < 3:
			p.items = append(p.items, paraItem{paraBox, 1 + v&15, 0, 0})
		case kind < 5:
			p.items = append(p.items, paraItem{paraGlue, v & 7, v >> 5, min(v>>3&3, v&7)})
		case kind == 5:
			p.items = append(p.items, paraItem{paraPenalty, 0, costs[v&7], 0})
		case kind == 6:
			p.items = append(p.items, paraItem{paraHyphen, wide, costs[v&3], 0}, paraItem{paraBox, wide + 1 + v>>6, 0, 0})
		case v&1 == 1:
			p.items = append(p.items, paraItem{paraFil, v >> 1 & 7, 0, 0})
		default:
			p.items = append(p.items, paraItem{paraExplicit, wide, costs[v>>1&3], 0}, paraItem{paraBox, wide + 1 + v>>6, 0, 0})
		}
	}
	if bits&128 == 0 {
		if n := len(p.items); n > 0 && (p.items[n-1].kind == paraGlue || p.items[n-1].kind == paraFil) {
			p.items = p.items[:n-1]
		}
		p.items = append(p.items, paraItem{paraPenalty, 0, 10000, 0}, paraItem{paraFil, 0, 0, 0})
	}
	return p
}

// paraBadness is the badness of TeX (section 108 of the program).
func paraBadness(t, s int) int {
	if t == 0 {
		return 0
	}
	if s <= 0 {
		return 10000
	}
	r := t
	if t <= 7230584 {
		r = t * 297 / s
	} else if s >= 1663497 {
		r = t / (s / 297)
	}
	if r > 1290 {
		return 10000
	}
	return (r*r*r + 0400000) / 01000000
}

// A paraModel has the sums of the items before each item, and the first
// item at each item or after it that a break does not discard.
type paraModel struct {
	paraInput
	width, stretch, shrink, fil, kept []int
}

func paraKept(kind int) bool { return kind == paraBox || kind >= paraHyphen }

func paraModelOf(p paraInput) paraModel {
	n := len(p.items)
	m := paraModel{paraInput: p, width: make([]int, n+1), stretch: make([]int, n+1), shrink: make([]int, n+1), fil: make([]int, n+1), kept: make([]int, n+2)}
	for i, t := range p.items {
		m.width[i+1], m.stretch[i+1], m.shrink[i+1], m.fil[i+1] = m.width[i], m.stretch[i], m.shrink[i], m.fil[i]
		switch t.kind {
		case paraBox:
			m.width[i+1] += t.width
		case paraGlue:
			m.width[i+1] += t.width
			m.stretch[i+1] += t.stretch
			m.shrink[i+1] += t.shrink
		case paraFil:
			m.width[i+1] += t.width
			m.fil[i+1]++
		}
	}
	m.kept[n], m.kept[n+1] = n, n
	for i := n - 1; i >= 0; i-- {
		m.kept[i] = m.kept[i+1]
		if paraKept(p.items[i].kind) {
			m.kept[i] = i
		}
	}
	return m
}

// cost gives the cost of a break at the item b in a pass, and tells if a
// line can break there. The end of the paragraph is a forced break.
func (m paraModel) cost(b, pass int) (int, bool) {
	if b == len(m.items) {
		return -10000, true
	}
	t := m.items[b]
	switch t.kind {
	case paraBox:
		return 0, false
	case paraGlue, paraFil:
		return 0, b > 0 && paraKept(m.items[b-1].kind)
	case paraHyphen:
		return max(t.stretch, -10000), t.stretch < 10000 && pass > 1
	}
	return max(t.stretch, -10000), t.stretch < 10000
}

func (m paraModel) hyphenated(b int) bool {
	return b == len(m.items) || b >= 0 && m.items[b].kind >= paraHyphen
}

// start gives the first item of the line after the break a, and -1 is the
// start of the paragraph.
func (m paraModel) start(a int) int {
	if a < 0 {
		return 0
	}
	if a < len(m.items) && m.items[a].kind >= paraHyphen {
		return m.kept[a+1]
	}
	return m.kept[a]
}

// A paraLine is a line as the module sets it.
type paraLine struct{ from, to, badness, class, fill, ratio int }

// line sets the items from the break a to the break b in a place of the
// width `target`. `more` is the stretch that the pass adds.
func (m paraModel) line(a, b, target, more int) paraLine {
	from := m.start(a)
	l := paraLine{from: from, to: b, class: 2}
	natural := m.width[b] - m.width[from]
	if b < len(m.items) && m.items[b].kind >= paraHyphen {
		natural += m.items[b].width
	}
	shortfall := target - natural
	fil := m.fil[b] - m.fil[from]
	if shortfall > 0 {
		if fil != 0 {
			l.fill = shortfall / fil
			return l
		}
		room := m.stretch[b] - m.stretch[from]
		l.badness = paraBadness(shortfall, room+more)
		if l.badness > 99 {
			l.class = 0
		} else if l.badness > 12 {
			l.class = 1
		}
		if room > 0 {
			l.ratio = int(float64(shortfall) / float64(room) * 1000.0)
		}
		return l
	}
	room := m.shrink[b] - m.shrink[from]
	if -shortfall > room {
		l.badness = 10001
	} else {
		l.badness = paraBadness(-shortfall, room)
	}
	if l.badness > 12 {
		l.class = 3
	}
	if room > 0 {
		l.ratio = max(int(float64(shortfall)/float64(room)*1000.0), -1000)
	}
	return l
}

// demerits gives the demerits of the line l that follows a line of the
// class `before` (section 859 of the program).
func (m paraModel) demerits(a, before int, l paraLine, cost int) int {
	d := m.linePenalty + l.badness
	if d >= 10000 {
		d = 100000000
	} else {
		d *= d
	}
	if cost > 0 {
		d += cost * cost
	} else if cost > -10000 {
		d -= cost * cost
	}
	if m.hyphenated(a) && m.hyphenated(l.to) {
		if l.to == len(m.items) {
			d += 5000
		} else {
			d += 10000
		}
	}
	if l.class-before > 1 || before-l.class > 1 {
		d += m.adjacent
	}
	return d
}

func (m paraModel) target(a int) int {
	if a < 0 {
		return m.widths[0]
	}
	return m.widths[len(m.widths)-1]
}

const paraNone = int(^uint(0) >> 1)

// fourth tells if the paragraph has a fourth pass: the third pass then adds
// the first stretch only.
func (m paraModel) fourth() bool { return m.first > 0 && m.first < m.more }

// limits gives the largest badness of a line of a pass, and the stretch
// that the pass adds to each line.
func (m paraModel) limits(pass int) (threshold, more int) {
	switch {
	case pass == 1:
		return m.pretolerance, 0
	case pass == 2:
		return m.tolerance, 0
	case pass == 3 && m.fourth():
		return m.tolerance, m.first
	}
	return m.tolerance, m.more
}

// least gives the least total of demerits of a pass: a search of each pair
// of breaks, with no list of active breaks. The total is paraNone when no
// set of lines is in the tolerance.
func (m paraModel) least(pass int) int {
	threshold, more := m.limits(pass)
	n := len(m.items)
	// total[b+1][class] is the least total of a path to the break b that
	// ends with a line of the class.
	total := make([][4]int, n+2)
	for i := range total {
		total[i] = [4]int{paraNone, paraNone, paraNone, paraNone}
	}
	total[0][2] = 0
	for b := 0; b <= n; b++ {
		cost, legal := m.cost(b, pass)
		if !legal {
			continue
		}
		for a := b - 1; a >= -1; a-- {
			forced := false
			if a >= 0 {
				c, open := m.cost(a, pass)
				if !open {
					continue
				}
				forced = c <= -10000
			}
			l := m.line(a, b, m.target(a), more)
			if l.badness <= threshold {
				for before := 0; before < 4; before++ {
					if total[a+1][before] == paraNone {
						continue
					}
					if t := total[a+1][before] + m.demerits(a, before, l, cost); t < total[b+1][l.class] {
						total[b+1][l.class] = t
					}
				}
			}
			// No line goes across a forced break.
			if forced {
				break
			}
		}
	}
	return min(total[n+1][0], total[n+1][1], total[n+1][2], total[n+1][3])
}

// paragraphFault gives the fault of a summary of the reader, or "".
func paragraphFault(in []byte, summary string) string {
	m := paraModelOf(paragraphInput(in))
	n := len(m.items)
	fields := strings.Fields(summary)
	if len(fields) < 6 || fields[0] != "paragraph" || fields[1] != "pass" || fields[3] != "demerits" || fields[5] != "lines" {
		return "the summary is not a result"
	}
	pass, _ := strconv.Atoi(fields[2])
	demerits, _ := strconv.Atoi(fields[4])
	if n == 0 {
		if summary != "paragraph pass 0 demerits 0 lines" {
			return "a paragraph with no item has a line"
		}
		return ""
	}
	want, least := 0, paraNone
	for _, k := range []int{1, 2, 3, 4} {
		if k == 1 && m.pretolerance < 0 || k == 3 && m.more <= 0 || k == 4 && !m.fourth() {
			continue
		}
		want = k
		if least = m.least(k); least != paraNone {
			break
		}
	}
	if pass != want {
		return fmt.Sprintf("the pass is %d, the model gives %d", pass, want)
	}
	threshold, more := m.limits(pass)
	a, before, total := -1, 2, 0
	for _, field := range fields[6:] {
		var got paraLine
		if _, err := fmt.Sscanf(field, "%d-%d:%d:%d:%d", &got.from, &got.to, &got.badness, &got.fill, &got.ratio); err != nil {
			return "the line " + field + " is not a line"
		}
		cost, legal := m.cost(min(max(got.to, 0), n), pass)
		if got.to <= a || got.to > n || !legal {
			return "the line " + field + " does not end at a break after the break before it"
		}
		for b := a + 1; b < got.to; b++ {
			if c, open := m.cost(b, pass); open && c <= -10000 {
				return "the line " + field + " goes across the forced break at " + strconv.Itoa(b)
			}
		}
		l := m.line(a, got.to, m.target(a), more)
		got.class = l.class
		if got != l {
			return fmt.Sprintf("the line %s is not the line %d-%d:%d:%d:%d of the model", field, l.from, l.to, l.badness, l.fill, l.ratio)
		}
		if least != paraNone && l.badness > threshold {
			return "the line " + field + " is not in the tolerance, although a set of lines is"
		}
		total += m.demerits(a, before, l, cost)
		a, before = got.to, l.class
	}
	if a != n {
		return "the last line does not end at the end of the paragraph"
	}
	if least == paraNone {
		return ""
	}
	if total != least {
		return fmt.Sprintf("the lines have a total of %d demerits, the least total is %d", total, least)
	}
	// As in TeX, the last pass gives no demerits to a line that ends at a
	// forced break when one break only can start it.
	last := pass == 4 || pass == 3 && !m.fourth() || pass == 2 && m.more <= 0
	if demerits != total && !(last && demerits < total) {
		return fmt.Sprintf("the lines have a total of %d demerits, the result tells %d", total, demerits)
	}
	return ""
}

// paragraphAgreesWithGo requires the pass of the model, lines that have the
// least total of demerits of the model, and lines that the model sets in
// the same way.
func paragraphAgreesWithGo(r readerRun) string {
	if fault := paragraphFault(r.input, r.summary); fault != "" {
		return fmt.Sprintf("std/paragraph gave %q: %s\ninput: %q", r.summary, fault, r.input)
	}
	return ""
}

// FuzzSelfHostStdParagraph feeds hostile paragraphs to std/paragraph.
func FuzzSelfHostStdParagraph(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdParagraphSeeds runs each seed of the reader in a plain
// test run, with the check of the fuzz target.
func TestSelfHostStdParagraphSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	r := readerTargetOf(t, "FuzzSelfHostStdParagraph")
	passes := map[string]int{}
	for i, in := range r.seeds(t) {
		summary := runStdReader(t, bin, r.reader, in)
		if fields := strings.Fields(summary); len(fields) > 2 {
			passes[fields[2]]++
		}
		if fault := r.check(readerRun{reader: r.reader, input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	for _, pass := range []string{"0", "1", "2", "3", "4"} {
		if passes[pass] == 0 {
			t.Errorf("no seed gets the pass %s", pass)
		}
	}
}

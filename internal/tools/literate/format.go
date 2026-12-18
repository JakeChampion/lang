package literate

import "strings"

func (doc *Document) FormatCode(format func(code string) (string, bool)) string {
	parts := make([]string, len(doc.blocks))
	for i, blk := range doc.blocks {
		if formats(blk) {
			parts[i] = reformatFernBlock(blk, format)
		} else {
			parts[i] = blk.rawText
		}
	}
	return strings.Join(parts, "\n")
}

func formats(blk block) bool {
	return blk.isFern && (blk.chunk != "" || blk.file != "")
}

// splitFernBlock gives the lines before the code of a block, the code, and
// the closing fence line.
func splitFernBlock(blk block) (head []string, body string, tail []string, ok bool) {
	raw := strings.Split(blk.rawText, "\n")
	if len(raw) < 2 {
		return nil, "", nil, false
	}
	end := len(raw)
	last := raw[len(raw)-1]
	if isBacktickFence(last) || last == "" {
		end--
	}
	inner := raw[1:end]

	bodyStart := 0
	if blk.chunk != "" {
		for j, ln := range inner {
			if strings.TrimSpace(ln) != "" {
				bodyStart = j + 1
				break
			}
		}
	}
	if bodyStart == len(inner) {
		return nil, "", nil, false
	}
	return raw[:1+bodyStart], strings.Join(inner[bodyStart:], "\n"), raw[end:], true
}

func reformatFernBlock(blk block, format func(string) (string, bool)) string {
	head, body, tail, ok := splitFernBlock(blk)
	if !ok {
		return blk.rawText
	}
	formatted, ok := format(body)
	if !ok {
		return blk.rawText
	}
	lines := append(append([]string{}, head...), strings.TrimRight(formatted, "\n"))
	return strings.Join(append(lines, tail...), "\n")
}

// A Segment is a run of lines of a document. Code is true for the lines that
// FormatCode gives to the formatter. FormatCode keeps each other segment as
// it is.
type Segment struct {
	Text string
	Code bool
	Line int
}

func (doc *Document) Segments() []Segment {
	var out []Segment
	line := 1
	add := func(text string, code bool) {
		out = append(out, Segment{Text: text, Code: code, Line: line})
		line += strings.Count(text, "\n") + 1
	}
	for _, blk := range doc.blocks {
		head, body, tail, ok := splitFernBlock(blk)
		if !formats(blk) || !ok {
			add(blk.rawText, false)
			continue
		}
		add(strings.Join(head, "\n"), false)
		add(body, true)
		if len(tail) > 0 {
			add(strings.Join(tail, "\n"), false)
		}
	}
	return out
}

func isBacktickFence(line string) bool {
	t := strings.TrimSpace(line)
	return len(t) >= 3 && strings.Trim(t, "`") == ""
}

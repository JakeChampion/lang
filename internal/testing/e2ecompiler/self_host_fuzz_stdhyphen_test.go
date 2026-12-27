package e2ecompiler

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// The reader `hyphen` of tests/fuzz/stdparse.fern takes a word on the first
// line, a list of exceptions on the second line, and a list of patterns on
// the other lines.
func hyphenSeeds(testing.TB) [][]byte {
	var seeds [][]byte
	for _, s := range []string{
		"", "x", "banana\nba-nana xy\n1ba 1na\nn2a", "bananas\n\n1ba 1na 1s",
		"hyphenation\n\nhy3ph he2n hena4 hen5at 1na n2at 1tio 2io o2n",
		"Table\nta-ble\n.ta4b a1b 1bl", "a.b\na.b a-.b\n.a1 1b. a.b1", "a7b-c\na-7b\n7b1 b-1c",
		"x\na{\n12", "ab\n\na12b", "ab\n--\na1b", "ab\n\na1b %", "ab\n\n\\patterns{a1b}", "ab\n\na\x01b",
		"abab\n\n.ab1ab. a8b a9b b0a", strings.Repeat("a", 70) + "\n\n" + strings.Repeat("a", 64) + "1",
		"a\n\n" + strings.Repeat("a", 65), "b\xc3\xa4\xc3\x9f\xc3\xa4b\n\n\xc3\xa41 1\xc3\x9f", "\xc3\x89\xc3\x89\n\n\xc3\xa91\xc3\xa9",
		"\xff\n\xff\n\xff", "a\xffb\n\na1",
	} {
		seeds = append(seeds, []byte(s))
	}
	return seeds
}

// hyphenDot is the start or the end of a word in the model. No byte of an
// ASCII input has this value.
const hyphenDot = 0x80

type hyphenWord struct {
	at   int
	text []byte
}

// hyphenParts gives the word, the exceptions and the patterns of an input.
func hyphenParts(in []byte) (word, exceptions, patterns []byte) {
	lines := strings.SplitN(string(in), "\n", 3)
	for len(lines) < 3 {
		lines = append(lines, "")
	}
	return []byte(lines[0]), []byte(lines[1]), []byte(lines[2])
}

// hyphenWords gives the words of a list in lower case, with their offsets.
func hyphenWords(list []byte) []hyphenWord {
	var words []hyphenWord
	start := -1
	for i := 0; i <= len(list); i++ {
		space := i == len(list) || list[i] == ' ' || list[i] >= 9 && list[i] <= 13
		if space && start >= 0 {
			words = append(words, hyphenWord{start, []byte(strings.ToLower(string(list[start:i])))})
			start = -1
		}
		if !space && start < 0 {
			start = i
		}
	}
	return words
}

// hyphenLetters gives the refusal of the letters of a list, or "".
func hyphenLetters(list []byte, exception bool) string {
	name := "patterns"
	if exception {
		name = "exceptions"
	}
	for _, w := range hyphenWords(list) {
		count := 0
		for i, c := range w.text {
			if c < 32 || c == '%' || c == '\\' || c == '{' || c == '}' || c == 127 {
				return fmt.Sprintf("hyphen refused %s %d a character is not a letter", name, w.at+i)
			}
			mark := c == '-'
			if !exception {
				mark = c == '.' || c >= '0' && c <= '9'
			}
			if !mark {
				count++
			}
		}
		if count == 0 {
			return fmt.Sprintf("hyphen refused %s %d a word has no letter", name, w.at)
		}
		if count > 64 {
			return fmt.Sprintf("hyphen refused %s %d a word has too many letters", name, w.at)
		}
	}
	return ""
}

// hyphenPattern gives the letters of a pattern and the value of each place,
// or the offset in the pattern of the second of two digits together.
func hyphenPattern(text []byte) (key string, values []int, bad int) {
	values = []int{0}
	digit := false
	for i, c := range text {
		if c >= '0' && c <= '9' {
			if digit {
				return "", nil, i
			}
			values[len(values)-1] = int(c - '0')
			digit = true
			continue
		}
		digit = false
		if c == '.' {
			c = hyphenDot
		}
		key += string(rune(c))
		values = append(values, 0)
	}
	return key, values, -1
}

// hyphenException gives an exception as a pattern of the full word: 11 at a
// break and 10 at each other place between two letters.
func hyphenException(text []byte) (string, []int) {
	key := string(rune(hyphenDot))
	values := []int{0, 0}
	value := 0
	for _, c := range text {
		if c == '-' {
			value = 11
			continue
		}
		values[len(values)-1] = value
		key += string(rune(c))
		values = append(values, 0)
		value = 10
	}
	return key + string(rune(hyphenDot)), append(values, 0)
}

// hyphenPlaces gives the value of each place of a word for a table of
// patterns. An odd value at k+1 permits a break before the byte k.
func hyphenPlaces(table map[string][]int, word []byte) []int {
	dotted := []rune{hyphenDot}
	for _, c := range []byte(strings.ToLower(string(word))) {
		dotted = append(dotted, rune(c))
	}
	dotted = append(dotted, hyphenDot)
	places := make([]int, len(dotted)+1)
	longest := 0
	for key := range table {
		longest = max(longest, utf8.RuneCountInString(key))
	}
	for from := range dotted {
		for to := from + 1; to <= min(len(dotted), from+longest); to++ {
			for k, v := range table[string(dotted[from:to])] {
				places[from+k] = max(places[from+k], v)
			}
		}
	}
	return places
}

// goHyphen gives the summary of the reader for an input of ASCII bytes: it
// looks for each part of the word in a map of the patterns.
func goHyphen(in []byte) string {
	word, exceptions, patterns := hyphenParts(in)
	if refusal := hyphenLetters(patterns, false); refusal != "" {
		return refusal
	}
	if refusal := hyphenLetters(exceptions, true); refusal != "" {
		return refusal
	}
	table := map[string][]int{}
	for _, w := range hyphenWords(patterns) {
		key, values, bad := hyphenPattern(w.text)
		if bad >= 0 {
			return fmt.Sprintf("hyphen refused patterns %d a pattern has two digits together", w.at+bad)
		}
		table[key] = values
	}
	for _, w := range hyphenWords(exceptions) {
		key, values := hyphenException(w.text)
		table[key] = values
	}
	places := hyphenPlaces(table, word)
	summary := "hyphen ok"
	usual := 0
	for k := 1; k < len(word); k++ {
		if places[k+1]&1 == 0 {
			continue
		}
		summary += " " + strconv.Itoa(k)
		if k >= 2 && k <= len(word)-3 {
			usual++
		}
	}
	return summary + " usual " + strconv.Itoa(usual) + " marks same"
}

// hyphenBreaksAreSound gives the fault of a summary for an input that the
// model does not read: each break must be the start of a character of the
// word, after the break before it.
func hyphenBreaksAreSound(word []byte, summary string) string {
	rest, found := strings.CutPrefix(summary, "hyphen ok")
	if !found {
		if strings.HasPrefix(summary, "hyphen refused ") {
			return ""
		}
		return "the summary is not a result"
	}
	list, tail, found := strings.Cut(rest, " usual ")
	if !found || !strings.HasSuffix(tail, " marks same") {
		return "the word with marks has a length that is not correct"
	}
	last := 0
	for _, field := range strings.Fields(list) {
		at, err := strconv.Atoi(field)
		if err != nil || at <= last || at >= len(word) || !utf8.RuneStart(word[at]) {
			return "the break " + field + " is not in the word"
		}
		last = at
	}
	if last != 0 && !utf8.Valid(word) {
		return "a word that is not UTF-8 has a break"
	}
	return ""
}

// hyphenAgreesWithGo requires the summary of the model for an input of
// ASCII bytes, and breaks that are in the word for each other input.
func hyphenAgreesWithGo(r readerRun) string {
	for _, c := range r.input {
		if c >= 0x80 {
			word, _, _ := hyphenParts(r.input)
			if fault := hyphenBreaksAreSound(word, r.summary); fault != "" {
				return fmt.Sprintf("std/hyphen gave %q: %s\ninput: %q", r.summary, fault, r.input)
			}
			return ""
		}
	}
	if want := goHyphen(r.input); r.summary != want {
		return fmt.Sprintf("std/hyphen gave %q, the model gives %q\ninput: %q", r.summary, want, r.input)
	}
	return ""
}

// FuzzSelfHostStdHyphen feeds hostile pattern lists and words to std/hyphen.
func FuzzSelfHostStdHyphen(f *testing.F) {
	fuzzReaderTarget(f)
}

// TestSelfHostStdHyphenSeeds runs each seed of the reader in a plain test
// run, with the check of the fuzz target.
func TestSelfHostStdHyphenSeeds(t *testing.T) {
	bin := fuzzStdParse(t)
	r := readerTargetOf(t, "FuzzSelfHostStdHyphen")
	accepted := 0
	for i, in := range r.seeds(t) {
		summary := runStdReader(t, bin, r.reader, in)
		if strings.HasPrefix(summary, "hyphen ok") {
			accepted++
		}
		if fault := r.check(readerRun{reader: r.reader, input: in, summary: summary}); fault != "" {
			t.Errorf("seed %d: %s", i, fault)
		}
	}
	if accepted == 0 {
		t.Errorf("the reader accepts no seed, so no seed reaches the walk of a word")
	}
}

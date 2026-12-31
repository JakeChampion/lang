package fmtsource

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/lexer"
	"github.com/jakechampion/lang/internal/syntax/parser"
	"github.com/jakechampion/lang/internal/tools/literate"
)

// Difference is the first place where formatted output does not keep the
// program of its input.
type Difference struct {
	Line    int // in the input
	OutLine int // in the output
	Msg     string
}

func (d *Difference) Error() string {
	return fmt.Sprintf("line %d: %s (line %d of the output)", d.Line, d.Msg, d.OutLine)
}

// Verify returns nil when out has the tokens and comments of src in the same
// order, and the same syntax tree. Only the separators that the formatter is
// permitted to add or remove can differ.
func Verify(src, out string) error {
	if strings.Contains(src, "```") && literate.Parse(src).IsProgram() {
		return VerifyLiterate(src, out)
	}
	return verifySource(src, out, 0, 0)
}

func verifySource(src, out string, lineBase, outLineBase int) error {
	d, err := sourceDifference(src, out)
	if err != nil {
		return err
	}
	if d == nil {
		return nil
	}
	d.Line += lineBase
	d.OutLine += outLineBase
	return d
}

func sourceDifference(src, out string) (*Difference, error) {
	a, err := items(src)
	if err != nil {
		return nil, err
	}
	b, err := items(out)
	if err != nil {
		return nil, fmt.Errorf("the output does not lex: %w", err)
	}
	if d := itemDifference(toBlockHeads(beforeModifiers(a, b), b), b); d != nil {
		return d, nil
	}
	pa, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	pb, err := parser.Parse(out)
	if err != nil {
		return nil, fmt.Errorf("the output does not parse: %w", err)
	}
	return treeDifference(pa, pb), nil
}

type itemClass uint8

const (
	// A content token must be in the output, in the same order.
	content itemClass = iota
	// The formatter can add or remove a separator. The comparison of the two
	// syntax trees decides if that kept the program.
	separator
	brace
	comment
)

type item struct {
	line  int
	key   string
	show  string
	class itemClass
	// A trailing comment has code before it on its line.
	trailing bool
}

func items(src string) ([]item, error) {
	toks, comments, err := lexer.Tokenize(src)
	if err != nil {
		return nil, err
	}
	out := make([]item, 0, len(toks)+len(comments))
	c := 0
	for _, t := range toks {
		for c < len(comments) && before(comments[c].Pos, t.Pos) {
			out = append(out, commentItem(comments[c]))
			c++
		}
		if t.Kind != lexer.EOF {
			out = append(out, tokenItem(t))
		}
	}
	for ; c < len(comments); c++ {
		out = append(out, commentItem(comments[c]))
	}
	return withoutShorthand(out), nil
}

// A field `x: x` of a pattern or of a literal has the short form `x`. Both
// forms become the short one, as does `x: (x)`. The base of a struct update
// has the spelling `..s` or `...s`, and both become the second.
func withoutShorthand(xs []item) []item {
	out := xs[:0]
	for i := 0; i < len(xs); i++ {
		if xs[i].key == restKey && len(out) > 0 && out[len(out)-1].key == openKey && i+1 < len(xs) && xs[i+1].key != closeKey {
			xs[i].key = spreadKey
		}
		out = append(out, xs[i])
		if i+2 < len(xs) && xs[i].key[0] == 'w' && xs[i+1].key == colonKey {
			at := i + 2
			for at+1 < len(xs) && xs[at].key == lparKey {
				at++
			}
			if xs[at].key == xs[i].key {
				i = at
			}
		}
	}
	return out
}

var (
	colonKey = fmt.Sprintf("t%d : ", lexer.Punct)
	openKey  = fmt.Sprintf("t%d { ", lexer.Punct)
	closeKey = fmt.Sprintf("t%d } ", lexer.Punct)
	lparKey  = fmt.Sprintf("t%d ( ", lexer.Punct)
	rparKey  = fmt.Sprintf("t%d ) ", lexer.Punct)
	atKey    = fmt.Sprintf("t%d @ ", lexer.Punct)

	restKey   = fmt.Sprintf("t%d .. ", lexer.Punct)
	spreadKey = fmt.Sprintf("t%d ... ", lexer.Punct)
)

func before(a, b ast.Position) bool {
	return a.Line < b.Line || (a.Line == b.Line && a.Col < b.Col)
}

func commentItem(c ast.Comment) item {
	text := strings.TrimRight(c.Text, " \t\r")
	return item{line: c.Pos.Line, key: "c" + text, show: "the comment `//" + text + "`", class: comment, trailing: c.Trailing}
}

func tokenItem(t lexer.Token) item {
	it := item{line: t.Pos.Line}
	switch t.Kind {
	case lexer.FString:
		var sb strings.Builder
		sb.WriteString("f")
		for _, p := range t.FParts() {
			sb.WriteString(strconv.Quote(p.Lit))
			sb.WriteString("{" + exprKey(p.Expr) + "}")
		}
		it.key = sb.String()
		it.show = "an f-string"
	case lexer.String:
		it.key = "s" + t.Text
		it.show = "the string " + strconv.Quote(t.Text)
	case lexer.Char, lexer.Byte:
		it.key = fmt.Sprintf("q%d %d %s", t.Kind, t.Scalar, t.Suffix())
		it.show = "`" + t.Text + "`"
	case lexer.Ident, lexer.Keyword:
		it.key = "w" + t.Text
		it.show = "`" + t.Text + "`"
		if t.Text == "return" {
			it.class = separator
		}
	default:
		it.key = fmt.Sprintf("t%d %s %s", t.Kind, t.Text, t.Suffix())
		it.show = "`" + t.Text + "`"
		if t.Kind == lexer.Punct {
			switch t.Text {
			case ",", ";", "(", ")":
				it.class = separator
			case "{", "}":
				it.class = brace
			}
		}
	}
	return it
}

// The expression of an f-string hole is source text. The formatter prints it
// again, so only its tokens are compared.
func exprKey(expr string) string {
	its, err := items(expr)
	if err != nil {
		return expr
	}
	keys := make([]string, 0, len(its))
	for _, it := range its {
		if it.class == content {
			keys = append(keys, it.key)
		}
	}
	return strings.Join(keys, "\x00")
}

// itemDifference compares the content tokens in order, and the gap before
// each one. A gap holds the separators and the comments between two content
// tokens.
func itemDifference(a, b []item) *Difference {
	i, j := 0, 0
	for {
		ga, gb := gapEnd(a, i), gapEnd(b, j)
		if d := gapDifference(a[i:ga], b[j:gb], lineAt(a, i), lineAt(b, j)); d != nil {
			return d
		}
		i, j = ga, gb
		switch {
		case i == len(a) && j == len(b):
			return nil
		case i == len(a):
			return &Difference{Line: lineAt(a, i), OutLine: b[j].line, Msg: "the output adds " + b[j].show}
		case j == len(b):
			return &Difference{Line: a[i].line, OutLine: lineAt(b, j), Msg: "the output loses " + a[i].show}
		case a[i].key != b[j].key:
			return &Difference{Line: a[i].line, OutLine: b[j].line, Msg: "the input has " + a[i].show + " where the output has " + b[j].show}
		}
		i++
		j++
	}
}

// The formatter puts a comment that is between the modifiers of a
// declaration before the first modifier. beforeModifiers gives a with each
// such comment where b has it.
func beforeModifiers(a, b []item) []item {
	at := map[string][]int{}
	before := 0
	for _, it := range b {
		if it.class == comment {
			at[it.key] = append(at[it.key], before)
		}
		if it.class == content {
			before++
		}
	}
	out := append([]item(nil), a...)
	for k := range out {
		if out[k].class != comment {
			continue
		}
		start := modifiersStart(out, k)
		if start < 0 {
			continue
		}
		before = 0
		for _, it := range out[:start] {
			if it.class == content {
				before++
			}
		}
		if slices.Contains(at[out[k].key], before) {
			c := out[k]
			copy(out[start+1:k+1], out[start:k])
			out[start] = c
		}
	}
	return out
}

// modifiersStart gives the first item of the modifiers and the attributes
// that end just before the comment at k, or -1.
func modifiersStart(xs []item, k int) int {
	start := -1
	for j := k - 1; j >= 0; {
		switch {
		case xs[j].key == rparKey:
			// The arguments of `pub(package)`, of `fbip(2)` or of an attribute.
			j = matchingOpen(xs, j, rparKey, lparKey) - 1
		case xs[j].class == comment:
			j--
		case j > 0 && xs[j].key[0] == 'w' && xs[j-1].key == atKey:
			start = j - 1
			j -= 2
		case slices.Contains(modifierKeys, xs[j].key):
			start = j
			j--
		default:
			return start
		}
	}
	return start
}

var modifierKeys = []string{"wpub", "wunsafe", "wfip", "wfbip", "wasync"}

// The formatter puts a block of one line on some lines. A comment at the end
// of that line then goes after the brace that opens the block. toBlockHeads
// moves each such comment of the input to where the output has it.
func toBlockHeads(a, b []item) []item {
	heads := map[string][]int{}
	before := 0
	for k, it := range b {
		if it.class == comment && k > 0 && b[k-1].key == openKey {
			heads[it.key] = append(heads[it.key], before)
		}
		if it.class == content {
			before++
		}
	}
	if len(heads) == 0 {
		return a
	}
	contentBefore := make([]int, len(a))
	before = 0
	for k, it := range a {
		contentBefore[k] = before
		if it.class == content {
			before++
		}
	}
	out := append([]item(nil), a...)
	for k := range out {
		if out[k].class != comment || !out[k].trailing || len(heads[out[k].key]) == 0 {
			continue
		}
		if open := headOf(out, k, contentBefore, heads[out[k].key]); open >= 0 {
			c := out[k]
			copy(out[open+2:k+1], out[open+1:k])
			out[open+1] = c
		}
	}
	return out
}

// headOf gives the brace that opens a block that closes just before the
// comment at k, where the output has that comment after the same brace.
func headOf(xs []item, k int, contentBefore, heads []int) int {
	for j := k - 1; j >= 0 && xs[j].class != content && xs[j].class != comment; j-- {
		if xs[j].key != closeKey {
			continue
		}
		open := matchingOpen(xs, j, closeKey, openKey)
		if open < 0 {
			return -1
		}
		for _, h := range heads {
			if h == contentBefore[open] {
				return open
			}
		}
	}
	return -1
}

func matchingOpen(xs []item, closeAt int, closeKey, openKey string) int {
	depth := 0
	for j := closeAt; j >= 0; j-- {
		switch xs[j].key {
		case closeKey:
			depth++
		case openKey:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

func gapEnd(xs []item, i int) int {
	for i < len(xs) && xs[i].class != content {
		i++
	}
	return i
}

func lineAt(xs []item, i int) int {
	if i < len(xs) {
		return xs[i].line
	}
	if len(xs) == 0 {
		return 1
	}
	return xs[len(xs)-1].line
}

func gapDifference(a, b []item, line, outLine int) *Difference {
	ca, cb := ofClass(a, comment, comment), ofClass(b, comment, comment)
	for k := 0; k < len(ca) || k < len(cb); k++ {
		switch {
		case k == len(cb):
			return &Difference{Line: ca[k].line, OutLine: outLine, Msg: "the output loses " + ca[k].show}
		case k == len(ca):
			return &Difference{Line: line, OutLine: cb[k].line, Msg: "the output adds " + cb[k].show}
		case ca[k].key != cb[k].key:
			return &Difference{Line: ca[k].line, OutLine: cb[k].line, Msg: "the input has " + ca[k].show + " where the output has " + cb[k].show}
		case cb[k].trailing && !ca[k].trailing:
			return &Difference{Line: ca[k].line, OutLine: cb[k].line, Msg: "the output moves " + ca[k].show + " to the end of a line of code"}
		}
	}
	// Where the formatter kept the braces of a gap, each comment must stay on
	// its side of each brace.
	if sameKeys(ofClass(a, brace, brace), ofClass(b, brace, brace)) {
		xa, xb := ofClass(a, brace, comment), ofClass(b, brace, comment)
		for k := range xa {
			if xa[k].key != xb[k].key {
				c := xa[k]
				if c.class != comment {
					c = xb[k]
				}
				return &Difference{Line: xa[k].line, OutLine: xb[k].line, Msg: "the output moves " + c.show + " across a brace"}
			}
		}
	}
	return nil
}

func ofClass(xs []item, c1, c2 itemClass) []item {
	var out []item
	for _, x := range xs {
		if x.class == c1 || x.class == c2 {
			out = append(out, x)
		}
	}
	return out
}

func sameKeys(a, b []item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key != b[i].key {
			return false
		}
	}
	return true
}

// The parser names a binding that it makes after the position of its source.
var placedName = regexp.MustCompile(`__(discard|ptuple)_\d+_\d+`)

func unplaced(s string) string {
	if !strings.Contains(s, "__") {
		return s
	}
	return placedName.ReplaceAllString(s, "__$1")
}

var positionType = reflect.TypeOf(ast.Position{})

// Layout fields say where the source put a node, not what the node is.
var layoutFields = map[string]bool{"Comments": true, "BlankLines": true, "BraceCloses": true, "LineColumns": true}

type treeWalk struct {
	line, outLine int
	path          []string
}

func treeDifference(a, b *ast.Program) *Difference {
	w := &treeWalk{line: 1, outLine: 1}
	if w.same(reflect.ValueOf(a), reflect.ValueOf(b)) {
		return nil
	}
	return &Difference{Line: w.line, OutLine: w.outLine, Msg: "the syntax tree of the output differs at " + strings.Join(w.path, "")}
}

func (w *treeWalk) same(a, b reflect.Value) bool {
	if a.IsValid() != b.IsValid() {
		return false
	}
	if !a.IsValid() {
		return true
	}
	if a.Type() != b.Type() {
		w.path = append(w.path, fmt.Sprintf(" (%s in the input, %s in the output)", a.Type(), b.Type()))
		return false
	}
	switch a.Kind() {
	case reflect.Interface, reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return w.same(a.Elem(), b.Elem())
	case reflect.Struct:
		return w.sameStruct(a, b)
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			w.path = append(w.path, fmt.Sprintf(" (%d in the input, %d in the output)", a.Len(), b.Len()))
			return false
		}
		for i := 0; i < a.Len(); i++ {
			n := len(w.path)
			w.path = append(w.path, fmt.Sprintf("[%d]", i))
			if !w.same(a.Index(i), b.Index(i)) {
				return false
			}
			w.path = w.path[:n]
		}
		return true
	case reflect.Map:
		return w.sameMap(a, b)
	case reflect.String:
		return a.String() == b.String() || unplaced(a.String()) == unplaced(b.String())
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	case reflect.Float32, reflect.Float64:
		return a.Float() == b.Float() || (a.Float() != a.Float() && b.Float() != b.Float())
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return a.IsNil() == b.IsNil()
	}
	return true
}

func (w *treeWalk) sameStruct(a, b reflect.Value) bool {
	t := a.Type()
	if t == positionType {
		return true
	}
	line, outLine := w.line, w.outLine
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Type == positionType && t.Field(i).Name == "P" {
			if l := int(a.Field(i).Field(0).Int()); l > 0 {
				w.line = l
			}
			if l := int(b.Field(i).Field(0).Int()); l > 0 {
				w.outLine = l
			}
		}
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if layoutFields[f.Name] {
			continue
		}
		n := len(w.path)
		w.path = append(w.path, "."+f.Name)
		if !w.same(a.Field(i), b.Field(i)) {
			return false
		}
		w.path = w.path[:n]
	}
	w.line, w.outLine = line, outLine
	return true
}

func (w *treeWalk) sameMap(a, b reflect.Value) bool {
	if a.Len() != b.Len() {
		return false
	}
	keys := a.MapKeys()
	sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
	for _, k := range keys {
		bv := b.MapIndex(k)
		if !bv.IsValid() || !w.same(a.MapIndex(k), bv) {
			return false
		}
	}
	return true
}

// VerifyLiterate checks a literate document. The lines outside the code must
// be the same, and each run of code must pass the check of a source.
func VerifyLiterate(src, out string) error {
	a, b := literate.Parse(src).Segments(), literate.Parse(out).Segments()
	for i := 0; i < len(a) && i < len(b); i++ {
		x, y := a[i], b[i]
		if x.Code != y.Code {
			return &Difference{Line: x.Line, OutLine: y.Line, Msg: "the output has a different sequence of code blocks"}
		}
		if x.Text == y.Text {
			continue
		}
		if !x.Code {
			n := firstDifferentLine(x.Text, y.Text)
			return &Difference{Line: x.Line + n, OutLine: y.Line + n, Msg: "the output changes a line that is not code"}
		}
		if err := verifyChunk(x, y); err != nil {
			return err
		}
	}
	if len(a) != len(b) {
		return &Difference{Line: lastSegmentLine(a), OutLine: lastSegmentLine(b), Msg: "the output has a different number of blocks"}
	}
	return nil
}

func verifyChunk(x, y literate.Segment) error {
	if _, err := parser.Parse(x.Text); err == nil {
		return verifySource(x.Text, y.Text, x.Line-1, y.Line-1)
	}
	if _, err := parser.Parse(wrapOpen + x.Text + "\n}\n"); err == nil {
		return verifySource(wrapOpen+x.Text+"\n}\n", wrapOpen+y.Text+"\n}\n", x.Line-2, y.Line-2)
	}
	return &Difference{Line: x.Line, OutLine: y.Line, Msg: "the output changes code that does not parse"}
}

func firstDifferentLine(a, b string) int {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return i
		}
	}
	return min(len(x), len(y))
}

func lastSegmentLine(xs []literate.Segment) int {
	if len(xs) == 0 {
		return 1
	}
	last := xs[len(xs)-1]
	return last.Line + strings.Count(last.Text, "\n")
}

package printer

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

func Format(prog *ast.Program) string {
	blanks := make(map[int]bool, len(prog.BlankLines))
	for _, ln := range prog.BlankLines {
		blanks[ln] = true
	}
	f := &formatter{comments: prog.Comments, blanks: blanks, closes: prog.BraceCloses, columns: prog.LineColumns}
	implMethods := map[*ast.FuncDecl]bool{}
	for _, id := range prog.Impls {
		for _, m := range id.Methods {
			implMethods[m] = true
		}
	}
	type topDecl struct {
		p        ast.Position
		emit     func()
		isImport bool
	}
	decls := make([]topDecl, 0,
		len(prog.Imports)+len(prog.PubUses)+
			len(prog.Structs)+len(prog.Enums)+len(prog.Resources)+
			len(prog.Traits)+len(prog.Impls)+len(prog.Consts)+len(prog.Funcs))
	for _, imp := range prog.Imports {
		decls = append(decls, topDecl{p: imp.P, emit: func() { f.formatImport(imp) }, isImport: true})
	}
	for _, pu := range prog.PubUses {
		decls = append(decls, topDecl{p: pu.P, emit: func() { f.formatPubUse(pu) }, isImport: true})
	}
	for _, sd := range prog.Structs {
		decls = append(decls, topDecl{sd.P, func() { f.formatStructDecl(sd) }, false})
	}
	for _, ed := range prog.Enums {
		decls = append(decls, topDecl{ed.P, func() { f.formatEnumDecl(ed) }, false})
	}
	for _, rd := range prog.Resources {
		decls = append(decls, topDecl{rd.P, func() { f.formatResourceDecl(rd) }, false})
	}
	for _, td := range prog.Traits {
		decls = append(decls, topDecl{td.P, func() { f.formatTraitDecl(td) }, false})
	}
	for _, id := range prog.Impls {
		decls = append(decls, topDecl{id.P, func() { f.formatImplDecl(id) }, false})
	}
	for _, cd := range prog.Consts {
		decls = append(decls, topDecl{cd.P, func() { f.formatConstDecl(cd) }, false})
	}
	for _, fn := range prog.Funcs {
		if implMethods[fn] || fn.ContractBody {
			continue
		}
		decls = append(decls, topDecl{fn.P, func() { f.formatFunc(fn, 0) }, false})
	}
	sort.SliceStable(decls, func(i, j int) bool {
		if decls[i].p.Line != decls[j].p.Line {
			return decls[i].p.Line < decls[j].p.Line
		}
		return decls[i].p.Col < decls[j].p.Col
	})
	for i, d := range decls {
		if i > 0 && !(d.isImport && decls[i-1].isImport) {
			f.b.WriteByte('\n')
		}
		f.drainDeclLeading(d.p.Line)
		start := f.b.Len()
		d.emit()
		f.trailOneLineDecl(start, d.p.Line)
	}
	f.drainAll(0)
	return f.b.String()
}

// A declaration that takes one line keeps the trailing comment of its line.
func (f *formatter) trailOneLineDecl(start, line int) {
	if f.ci >= len(f.comments) || f.comments[f.ci].Pos.Line != line || !f.comments[f.ci].Trailing {
		return
	}
	s := f.b.String()
	if decl := s[start:]; !strings.HasSuffix(decl, "\n") || strings.Count(decl, "\n") != 1 {
		return
	}
	f.b.Reset()
	f.b.WriteString(s[:len(s)-1])
	f.emitTrailing(line)
	f.b.WriteByte('\n')
}

const formatIndent = "  "

func (f *formatter) formatImport(imp *ast.Import) {
	f.b.WriteString(`import "`)
	f.b.WriteString(imp.Path)
	f.b.WriteString(`"`)
	if imp.Alias != "" {
		f.b.WriteString(" as ")
		f.b.WriteString(imp.Alias)
	}
	f.b.WriteString(`;`)
	f.emitTrailing(imp.P.Line)
	f.b.WriteByte('\n')
}

func (f *formatter) formatPubUse(pu *ast.PubUse) {
	f.b.WriteString(`pub use "`)
	f.b.WriteString(pu.Path)
	f.b.WriteString(`".{`)
	for i, name := range pu.Names {
		if i > 0 {
			f.b.WriteString(", ")
		}
		f.b.WriteString(name)
	}
	f.b.WriteString(`};`)
	f.emitTrailing(pu.P.Line)
	f.b.WriteByte('\n')
}

type formatter struct {
	b        strings.Builder
	comments []ast.Comment
	ci       int
	blanks   map[int]bool
	depth    int
	// The line of the brace that closes the block in progress, or 0.
	closeLine int
	// The line where the code after the text in print starts, or 0. A comment
	// at the end of that line is after that code.
	limit int
	// The line of the brace that closes the last block printed, or 0.
	endLine int
	// The line of the brace that closes the brace at each position.
	closes  map[ast.Position]int
	columns map[int]ast.LineColumns
	// Set in a trial print that looks for a line break. A value in it makes no
	// trial of its own, so the time does not double at each level.
	trial bool
}

func (f *formatter) blankBefore(line int) bool {
	top := line
	if f.ci < len(f.comments) && f.comments[f.ci].Pos.Line < line {
		top = f.comments[f.ci].Pos.Line
	}
	return f.blanks[top-1]
}

func (f *formatter) drainLeading(line, depth int) {
	last := 0
	for f.ci < len(f.comments) && f.comments[f.ci].Pos.Line < line {
		if last > 0 && f.blanks[f.comments[f.ci].Pos.Line-1] {
			f.b.WriteByte('\n')
		}
		last = f.comments[f.ci].Pos.Line
		f.indent(depth)
		f.b.WriteString("//")
		f.b.WriteString(f.comments[f.ci].Text)
		f.b.WriteByte('\n')
		f.ci++
	}
}

func (f *formatter) drainDeclLeading(line int) {
	last := 0
	for f.ci < len(f.comments) && f.comments[f.ci].Pos.Line < line {
		if last > 0 && f.blanks[f.comments[f.ci].Pos.Line-1] {
			f.b.WriteByte('\n')
		}
		last = f.comments[f.ci].Pos.Line
		f.b.WriteString("//")
		f.b.WriteString(f.comments[f.ci].Text)
		f.b.WriteByte('\n')
		f.ci++
	}
	if last > 0 && f.blanks[last+1] {
		f.b.WriteByte('\n')
	}
}

// limitTo sets the limit to line, unless the limit in force is before it, and
// returns the function that restores it.
func (f *formatter) limitTo(line int) func() {
	outer := f.limit
	if line > 0 && (outer == 0 || line < outer) {
		f.limit = line
	}
	return func() { f.limit = outer }
}

// emitAfter writes the comment at the end of the text that started on line. The
// comment on the line that closes the block is not of a statement of the block.
func (f *formatter) emitAfter(line int) {
	if f.ci >= len(f.comments) {
		return
	}
	at := f.comments[f.ci].Pos.Line
	if at <= line || f.closeLine == 0 || at < f.closeLine {
		f.emitTrailing(at)
	}
}

// nextLine is the line of the element after element i, or 0.
func nextLine(es []ast.Expr, i int) int {
	if i+1 < len(es) {
		return firstLine(es[i+1])
	}
	return 0
}

// startLine is the line of the first statement, or 0 when there is none.
func startLine(stmts []ast.Stmt) int {
	if len(stmts) == 0 {
		return 0
	}
	return stmts[0].Pos().Line
}

// formatBefore writes text that has more code after it. next is the line
// where that code starts, or 0.
func (f *formatter) formatBefore(next int, write func()) {
	defer f.limitTo(next)()
	write()
}

func (f *formatter) emitTrailing(line int) {
	if (f.limit == 0 || line < f.limit) && f.ci < len(f.comments) && f.comments[f.ci].Pos.Line == line && f.comments[f.ci].Trailing {
		f.b.WriteString("  //")
		f.b.WriteString(f.comments[f.ci].Text)
		f.ci++
	}
}

func (f *formatter) innerCommentPending(declLine, last int) bool {
	for i := f.ci; i < len(f.comments); i++ {
		ln := f.comments[i].Pos.Line
		if ln > last {
			return false
		}
		if ln > declLine {
			return true
		}
	}
	return false
}

// holdsComment reports a comment between the braces of blk. Such a body stays
// a block, so that the comment stays in the lambda.
func (f *formatter) holdsComment(blk *ast.Block) bool {
	return blk != nil && blk.End.Line > blk.P.Line && f.innerCommentPending(blk.P.Line-1, blk.End.Line-1)
}

func (f *formatter) keepListLines(open, last int) bool {
	return open > 0 && last > open || f.innerCommentPending(open, last)
}

// An element after a comma on its own line stays in the group of the element
// before it.
func (f *formatter) listLines(elems []ast.Expr, lines []int) []int {
	if lines == nil {
		lines = make([]int, len(elems))
		for i, elem := range elems {
			lines[i] = firstLine(elem)
		}
	}
	for i := 1; i < len(elems); i++ {
		at := firstPos(elems[i])
		if comma := f.columns[at.Line].Comma; comma > 0 && comma < at.Col {
			lines[i] = lines[i-1]
		}
	}
	return lines
}

func (f *formatter) writtenBreak(b *ast.Binary) bool {
	op := b.P
	if op.Line == 0 {
		return false
	}
	return f.columns[op.Line].Head == op.Col || firstLine(b.Right) > op.Line
}

// written gives the call that the parser replaced with a block, or e.
func written(e ast.Expr) ast.Expr {
	if be, ok := e.(*ast.BlockExpr); ok && be.Written != nil {
		return be.Written
	}
	return e
}

// asBlock gives e when it is a block that the source has.
func asBlock(e ast.Expr) (*ast.BlockExpr, bool) {
	be, ok := e.(*ast.BlockExpr)
	return be, ok && be.Written == nil
}

func firstLine(e ast.Expr) int {
	return firstPos(e).Line
}

// firstPos gives the position of the part of e that the source writes first.
func firstPos(e ast.Expr) ast.Position {
	switch x := written(e).(type) {
	case *ast.Binary:
		return firstPos(x.Left)
	case *ast.Call:
		if x.IsPipe && len(x.Args) > 0 {
			return firstPos(x.Args[0])
		}
		return firstPos(x.Callee)
	case *ast.Index:
		return firstPos(x.Array)
	case *ast.SliceExpr:
		return firstPos(x.Source)
	case *ast.FieldAccess:
		return firstPos(x.Target)
	case *ast.CastExpr:
		return firstPos(x.Inner)
	case *ast.TryOp:
		return firstPos(x.Inner)
	}
	return e.Pos()
}

func (f *formatter) lastLine(e ast.Expr) int {
	ln := e.Pos().Line
	more := func(es ...ast.Expr) {
		for _, x := range es {
			if x != nil {
				ln = max(ln, f.lastLine(x))
			}
		}
	}
	closer := func(open, lastElem int) {
		if open > 0 && lastElem > open {
			ln++
		}
	}
	switch x := written(e).(type) {
	case *ast.Binary:
		more(x.Left, x.Right)
	case *ast.Unary:
		more(x.Operand)
	case *ast.Assign:
		more(x.Target, x.Value)
	case *ast.Call:
		more(x.Callee)
		more(x.Args...)
		if n := len(x.Args); n > 0 && !x.IsPipe {
			closer(x.P.Line, f.listLines(x.Args, nil)[n-1])
		}
	case *ast.ArrayLit:
		more(x.Elems...)
		if n := len(x.Elems); n > 0 {
			closer(x.P.Line, f.listLines(x.Elems, nil)[n-1])
		}
	case *ast.TupleLit:
		more(x.Elems...)
	case *ast.Index:
		more(x.Array, x.Idx)
	case *ast.SliceExpr:
		more(x.Source, x.Low, x.High)
	case *ast.StructLit:
		more(x.Base)
		for _, fld := range x.Fields {
			more(fld.Value)
		}
		if n := len(x.Fields); n > 0 {
			closer(x.P.Line, x.Fields[n-1].NamePos.Line)
		} else if x.Base != nil {
			closer(x.P.Line, firstLine(x.Base))
		}
	case *ast.FieldAccess:
		more(x.Target)
	case *ast.MapLit:
		for _, en := range x.Entries {
			more(en.Key, en.Value)
		}
	case *ast.CastExpr:
		more(x.Inner)
	case *ast.TryOp:
		more(x.Inner)
	}
	return ln
}

func (f *formatter) writeListLines(n int, line func(int) int, write func(int), closer string) {
	f.b.WriteByte('\n')
	f.depth++
	for i := 0; i < n; {
		ln := line(i)
		f.drainLeading(ln, f.depth)
		f.indent(f.depth)
		j := i
		for ; j < n && (j == i || line(j) == ln); j++ {
			if j > i {
				f.b.WriteString(", ")
			}
			next := 0
			if j+1 < n {
				next = line(j + 1)
			}
			f.formatBefore(next, func() { write(j) })
		}
		f.b.WriteByte(',')
		if j < n {
			f.formatBefore(line(j), func() { f.emitAfter(ln) })
		} else {
			// The line of the last element is known only where a block ends it.
			f.emitTrailing(max(ln, f.endLine))
		}
		f.b.WriteByte('\n')
		i = j
	}
	f.depth--
	f.indent(f.depth)
	f.b.WriteString(closer)
}

func (f *formatter) drainAll(depth int) {
	last := 0
	for f.ci < len(f.comments) {
		if f.blanks[f.comments[f.ci].Pos.Line-1] && (last > 0 || f.b.Len() > 0) {
			f.b.WriteByte('\n')
		}
		last = f.comments[f.ci].Pos.Line
		f.indent(depth)
		f.b.WriteString("//")
		f.b.WriteString(f.comments[f.ci].Text)
		f.b.WriteByte('\n')
		f.ci++
	}
}

func (f *formatter) indent(n int) {
	for i := 0; i < n; i++ {
		f.b.WriteString(formatIndent)
	}
}

func (f *formatter) formatConstDecl(cd *ast.ConstDecl) {
	if cd.PackageScoped {
		f.b.WriteString("pub(package) ")
	} else if cd.Public {
		f.b.WriteString("pub ")
	}
	f.b.WriteString("const ")
	f.b.WriteString(cd.Name)
	if cd.Type != nil {
		f.b.WriteString(": ")
		f.b.WriteString(formatType(cd.Type))
	}
	f.b.WriteString(" = ")
	f.formatExpr(cd.Value, precLowest)
	f.b.WriteString(";\n")
}

func (f *formatter) formatEnumDecl(ed *ast.EnumDecl) {
	f.writeDeriveAttr(ed.Derives)
	f.writeMustConsumeAttr(ed.MustConsume)
	if ed.Try {
		f.b.WriteString("@try\n")
	}
	if ed.PackageScoped {
		f.b.WriteString("pub(package) ")
	} else if ed.Public {
		f.b.WriteString("pub ")
	}
	f.b.WriteString("enum ")
	f.b.WriteString(ed.Name)
	f.writeTypeParams(ed.TypeParams, nil, nil, ed.ConstParams)
	if len(ed.Variants) > 0 && f.keepListLines(ed.P.Line, ed.Variants[len(ed.Variants)-1].P.Line) {
		f.b.WriteString(" {\n")
		for i, v := range ed.Variants {
			f.drainLeading(v.P.Line, 1)
			f.b.WriteString(formatIndent)
			f.writeEnumVariant(v)
			f.b.WriteByte(',')
			if i+1 == len(ed.Variants) || ed.Variants[i+1].P.Line != v.P.Line {
				f.emitTrailing(v.P.Line)
			}
			f.b.WriteByte('\n')
		}
		f.b.WriteString("}\n")
		return
	}
	f.b.WriteString(" { ")
	for i, v := range ed.Variants {
		if i > 0 {
			f.b.WriteString(", ")
		}
		f.writeEnumVariant(v)
	}
	f.b.WriteString(" }\n")
}

func (f *formatter) writeEnumVariant(v ast.EnumVariant) {
	f.b.WriteString(v.Name)
	if len(v.FieldNames) > 0 {
		f.b.WriteString(" { ")
		for j, fn := range v.FieldNames {
			if j > 0 {
				f.b.WriteString(", ")
			}
			f.b.WriteString(fn)
			f.b.WriteString(": ")
			f.b.WriteString(formatType(v.Payloads[j]))
		}
		f.b.WriteString(" }")
	} else if len(v.Payloads) > 0 {
		f.b.WriteByte('(')
		for j, p := range v.Payloads {
			if j > 0 {
				f.b.WriteString(", ")
			}
			f.b.WriteString(formatType(p))
		}
		f.b.WriteByte(')')
	}
}

func (f *formatter) writeDeriveAttr(derives []string) {
	if len(derives) == 0 {
		return
	}
	f.b.WriteString("@derive(")
	for i, d := range derives {
		if i > 0 {
			f.b.WriteString(", ")
		}
		f.b.WriteString(d)
	}
	f.b.WriteString(")\n")
}

func (f *formatter) writeMustConsumeAttr(mustConsume bool) {
	if !mustConsume {
		return
	}
	f.b.WriteString("@must_consume\n")
}

func (f *formatter) writeTypeParams(names []string, bounds map[string][]string, boundArgs map[string][][]ast.Type, consts []string) {
	if len(names) == 0 {
		return
	}
	f.b.WriteByte('[')
	for i, name := range names {
		if i > 0 {
			f.b.WriteString(", ")
		}
		if slices.Contains(consts, name) {
			f.b.WriteString("const " + name + ": i32")
			continue
		}
		f.b.WriteString(name)
		if bt := boundText(name, bounds, boundArgs); bt != "" {
			f.b.WriteString(": " + bt)
		}
	}
	f.b.WriteByte(']')
}

func boundText(name string, bounds map[string][]string, boundArgs map[string][][]ast.Type) string {
	var b strings.Builder
	for j, bt := range bounds[name] {
		if j > 0 {
			b.WriteString(" + ")
		}
		b.WriteString(bt)
		if args := boundArgs[name]; j < len(args) && len(args[j]) > 0 {
			b.WriteByte('[')
			for k, at := range args[j] {
				if k > 0 {
					b.WriteString(", ")
				}
				b.WriteString(formatType(at))
			}
			b.WriteByte(']')
		}
	}
	return b.String()
}

// receiverWithBounds writes the bound of each type parameter that the
// receiver type names into the receiver type, and returns the parameters
// that only the method declares.
func receiverWithBounds(recv string, fn *ast.FuncDecl) (string, []string) {
	var own []string
	for _, tp := range fn.TypeParams {
		at := typeWordAt(recv, tp)
		if at < 0 {
			own = append(own, tp)
			continue
		}
		bt := boundText(tp, fn.Bounds, fn.BoundArgs)
		if bt == "" {
			continue
		}
		k := at - 1
		for k >= 0 && recv[k] == ' ' {
			k--
		}
		if k >= 0 && strings.IndexByte("[(,", recv[k]) >= 0 {
			recv = recv[:at+len(tp)] + ": " + bt + recv[at+len(tp):]
		} else {
			recv = recv[:at] + "(" + tp + ": " + bt + ")" + recv[at+len(tp):]
		}
	}
	return recv, own
}

// typeWordAt is the index of the first unqualified name in a type
// spelling, or -1.
func typeWordAt(spelling, name string) int {
	isWord := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for i := 0; i < len(spelling); {
		if !isWord(spelling[i]) {
			i++
			continue
		}
		j := i
		for j < len(spelling) && isWord(spelling[j]) {
			j++
		}
		if spelling[i:j] == name && (i == 0 || spelling[i-1] != '.') {
			return i
		}
		i = j
	}
	return -1
}

func (f *formatter) formatStructDecl(sd *ast.StructDecl) {
	if sd.ValueType {
		f.b.WriteString("@value\n")
	}
	if sd.Secret {
		f.b.WriteString("@secret\n")
	}
	f.writeDeriveAttr(sd.Derives)
	f.writeMustConsumeAttr(sd.MustConsume)
	if sd.PackageScoped {
		f.b.WriteString("pub(package) ")
	} else if sd.Public {
		f.b.WriteString("pub ")
	}
	if sd.Opaque {
		f.b.WriteString("opaque ")
	}
	f.b.WriteString("struct ")
	f.b.WriteString(sd.Name)
	f.writeTypeParams(sd.TypeParams, nil, nil, sd.ConstParams)
	if n := len(sd.Fields); n > 0 && sd.Fields[n-1].NamePos.Line > 0 &&
		f.keepListLines(sd.P.Line, sd.Fields[n-1].NamePos.Line) {
		f.b.WriteString(" {\n")
		for i, fld := range sd.Fields {
			f.drainLeading(fld.NamePos.Line, 1)
			f.b.WriteString(formatIndent)
			f.b.WriteString(fld.Name)
			f.b.WriteString(": ")
			f.b.WriteString(formatType(fld.Type))
			f.b.WriteByte(',')
			if i+1 == len(sd.Fields) || sd.Fields[i+1].NamePos.Line != fld.NamePos.Line {
				f.emitTrailing(fld.NamePos.Line)
			}
			f.b.WriteByte('\n')
		}
		f.b.WriteString("}\n")
		return
	}
	f.b.WriteString(" { ")
	for i, fld := range sd.Fields {
		if i > 0 {
			f.b.WriteString(", ")
		}
		f.b.WriteString(fld.Name)
		f.b.WriteString(": ")
		f.b.WriteString(formatType(fld.Type))
	}
	f.b.WriteString(" }\n")
}

func (f *formatter) formatTraitDecl(td *ast.TraitDecl) {
	if td.PackageScoped {
		f.b.WriteString("pub(package) ")
	} else if td.Public {
		f.b.WriteString("pub ")
	}
	f.b.WriteString("trait ")
	f.b.WriteString(td.Name)
	f.writeTypeParams(td.TypeParams, nil, nil, td.ConstParams)
	if len(td.Supertraits) > 0 {
		f.b.WriteString(": ")
		for i, name := range td.Supertraits {
			if i > 0 {
				f.b.WriteString(" + ")
			}
			f.b.WriteString(name)
			if i < len(td.SupertraitArgs) {
				f.writeTypeArgs(td.SupertraitArgs[i])
			}
		}
	}
	if len(td.AssocTypes) == 0 && len(td.Methods) == 0 {
		f.b.WriteString(" {}\n")
		return
	}
	f.b.WriteString(" {")
	if len(td.Methods) == 0 || td.Methods[0].P.Line > td.P.Line {
		f.emitTrailing(td.P.Line)
	}
	f.b.WriteByte('\n')
	for _, at := range td.AssocTypes {
		f.indent(1)
		f.b.WriteString("type ")
		f.b.WriteString(at)
		f.b.WriteString(";\n")
	}
	for i, m := range td.Methods {
		if i > 0 && td.Methods[i-1].P.Line != m.P.Line && f.blankBefore(m.P.Line) {
			f.b.WriteByte('\n')
		}
		f.drainLeading(m.P.Line, 1)
		f.formatTraitMethod(m)
	}
	f.b.WriteString("}\n")
}

func (f *formatter) writeParams(params []ast.Param) {
	f.b.WriteByte('(')
	for i, p := range params {
		if i > 0 {
			f.b.WriteString(", ")
		}
		if p.Send {
			f.b.WriteString("send ")
		} else if p.Own {
			f.b.WriteString("own ")
		}
		f.b.WriteString(writtenName(p.Name))
		f.b.WriteString(": ")
		f.b.WriteString(formatType(p.Type))
	}
	f.b.WriteByte(')')
}

func (f *formatter) formatTraitMethod(m ast.TraitMethod) {
	f.indent(1)
	if m.Const {
		f.b.WriteString("const ")
		f.b.WriteString(m.Name)
		f.b.WriteString(": ")
		f.b.WriteString(ast.OwnedResultPrefix(m.Result, m.ResultOwn))
		f.b.WriteString(formatType(m.Result))
		if v := constBodyValue(m.Body); v != nil {
			f.b.WriteString(" = ")
			f.formatExpr(v, precLowest)
		}
		f.b.WriteByte(';')
		f.emitTrailing(m.P.Line)
		f.b.WriteByte('\n')
		return
	}
	if m.Unsafe {
		f.b.WriteString("unsafe ")
	}
	f.b.WriteString("function ")
	params := m.Params
	if m.RecvClause {
		f.writeParams(params[:1])
		f.b.WriteByte(' ')
		params = params[1:]
	}
	f.b.WriteString(m.Name)
	f.writeTypeParams(m.TypeParams, m.Bounds, m.BoundArgs, nil)
	f.writeParams(params)
	if m.Result != nil {
		f.b.WriteString(": ")
		f.b.WriteString(ast.OwnedResultPrefix(m.Result, m.ResultOwn))
		f.b.WriteString(formatType(m.Result))
	}
	if m.Body != nil {
		f.b.WriteByte(' ')
		f.formatFuncBody(m.Body, 1, givesValue(m.Result))
		f.b.WriteByte('\n')
		return
	}
	f.b.WriteByte(';')
	f.emitTrailing(m.P.Line)
	f.b.WriteByte('\n')
}

func (f *formatter) formatImplDecl(id *ast.ImplDecl) {
	f.b.WriteString("impl")
	f.writeTypeParams(id.TypeParams, id.Bounds, id.BoundArgs, id.ConstParams)
	f.b.WriteByte(' ')
	f.b.WriteString(id.Trait)
	if len(id.TraitArgs) > 0 {
		f.b.WriteByte('[')
		for i, a := range id.TraitArgs {
			if i > 0 {
				f.b.WriteString(", ")
			}
			f.b.WriteString(formatType(a))
		}
		f.b.WriteByte(']')
	}
	f.b.WriteString(" for ")
	f.b.WriteString(formatType(id.Type))
	if len(id.AssocTypeBindings) == 0 && len(id.Methods) == 0 {
		f.b.WriteString(" {}\n")
		return
	}
	f.b.WriteString(" {")
	if len(id.Methods) == 0 || id.Methods[0].P.Line > id.P.Line {
		f.emitTrailing(id.P.Line)
	}
	f.b.WriteByte('\n')
	names := make([]string, 0, len(id.AssocTypeBindings))
	for name := range id.AssocTypeBindings {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		f.indent(1)
		f.b.WriteString("type ")
		f.b.WriteString(name)
		f.b.WriteString(" = ")
		f.b.WriteString(formatType(id.AssocTypeBindings[name]))
		f.b.WriteString(";\n")
	}
	parametric := len(id.TypeParams) > 0
	for i, m := range id.Methods {
		if i > 0 && id.Methods[i-1].P.Line != m.P.Line && f.blankBefore(m.P.Line) {
			f.b.WriteByte('\n')
		}
		f.drainLeading(m.P.Line, 1)
		f.formatImplMethod(m, parametric)
	}
	f.b.WriteString("}\n")
}

func constBodyValue(b *ast.Block) ast.Expr {
	if b == nil || len(b.Stmts) != 1 {
		return nil
	}
	if r, ok := b.Stmts[0].(*ast.Return); ok {
		return r.Value
	}
	return nil
}

func (f *formatter) formatImplMethod(fn *ast.FuncDecl, parametric bool) {
	f.indent(1)
	if fn.AssocConst {
		f.b.WriteString("const ")
		f.b.WriteString(fn.Name)
		f.b.WriteString(": ")
		if fn.ImplWritten != nil {
			f.b.WriteString(formatType(fn.ImplWritten.Result))
		} else {
			f.b.WriteString(ast.OwnedResultPrefix(fn.ReturnType, fn.ReturnOwn))
			f.b.WriteString(formatType(fn.ReturnType))
		}
		if v := constBodyValue(fn.Body); v != nil {
			f.b.WriteString(" = ")
			f.formatExpr(v, precLowest)
		}
		f.b.WriteString(";\n")
		return
	}
	switch fn.InlineHint {
	case ast.InlineHintAlways:
		f.b.WriteString("@inline\n")
		f.indent(1)
	case ast.InlineHintNever:
		f.b.WriteString("@noinline\n")
		f.indent(1)
	}
	if fn.Unsafe {
		f.b.WriteString("unsafe ")
	}
	f.b.WriteString("function ")
	params := fn.Params
	if fn.Receiver != nil {
		params = append([]ast.Param{*fn.Receiver}, params...)
	}
	result := fn.ReturnType
	if fn.ImplWritten != nil {
		params = slices.Clone(params)
		for i := range params {
			params[i].Type = fn.ImplWritten.Params[i]
		}
		result = fn.ImplWritten.Result
	}
	if fn.RecvClause {
		f.writeParams(params[:1])
		f.b.WriteByte(' ')
		params = params[1:]
	}
	f.b.WriteString(fn.Name)
	if !parametric {
		f.writeTypeParams(fn.TypeParams, fn.Bounds, fn.BoundArgs, fn.ConstParams)
	}
	f.writeParams(params)
	if result != nil && !fn.ReturnUnannotated {
		f.b.WriteString(": ")
		f.b.WriteString(ast.OwnedResultPrefix(result, fn.ReturnOwn))
		f.b.WriteString(formatType(result))
	}
	body := fn.Body
	if len(fn.Clauses) > 0 {
		body = fn.Written
		f.formatClauses(fn.Clauses, 1)
	} else {
		f.b.WriteByte(' ')
	}
	f.formatFuncBody(body, 1, !fn.ReturnUnannotated && givesValue(result))
	f.b.WriteByte('\n')
}

func (f *formatter) formatResourceDecl(rd *ast.ResourceDecl) {
	if rd.ImportIface != "" {
		f.b.WriteString("@import(\"")
		f.b.WriteString(rd.ImportIface)
		f.b.WriteString("\", \"")
		f.b.WriteString(rd.ImportWITName)
		f.b.WriteString("\")\n")
	}
	f.b.WriteString("resource ")
	f.b.WriteString(rd.Name)
	f.b.WriteString(";\n")
}

func (f *formatter) formatFunc(fn *ast.FuncDecl, depth int) {
	if fn.Provides != "" {
		f.indent(depth)
		f.b.WriteString("@provide(\"")
		f.b.WriteString(fn.Provides)
		f.b.WriteString("\")\n")
	}
	if fn.Interrupt != "" {
		f.indent(depth)
		f.b.WriteString("@interrupt(\"")
		f.b.WriteString(fn.Interrupt)
		f.b.WriteString("\")\n")
	} else if fn.Early {
		f.indent(depth)
		f.b.WriteString("@early\n")
	} else if fn.Secondary {
		f.indent(depth)
		f.b.WriteString("@secondary\n")
	} else if fn.NoRC {
		f.indent(depth)
		f.b.WriteString("@norc\n")
	}
	if fn.ImportIface == ast.CallbackIface {
		f.indent(depth)
		f.b.WriteString("@callback(\"")
		f.b.WriteString(fn.ImportWITName)
		f.b.WriteString("\")\n")
	} else if fn.ImportIface != "" {
		f.indent(depth)
		f.b.WriteString("@import(\"")
		f.b.WriteString(fn.ImportIface)
		f.b.WriteString("\", \"")
		f.b.WriteString(fn.ImportWITName)
		f.b.WriteString("\"" + fn.ImportForm.Args() + ")\n")
	}
	if fn.JNIClass != "" {
		f.indent(depth)
		f.b.WriteString("@jni(\"")
		f.b.WriteString(fn.JNIClass)
		f.b.WriteString("\", \"")
		f.b.WriteString(fn.JNIDecl)
		f.b.WriteString("\")\n")
	}
	if fn.ExportIface != "" {
		f.indent(depth)
		f.b.WriteString("@export(\"")
		f.b.WriteString(fn.ExportIface)
		f.b.WriteString("\", \"")
		f.b.WriteString(fn.ExportWITName)
		f.b.WriteString("\")\n")
	}
	switch fn.InlineHint {
	case ast.InlineHintAlways:
		f.indent(depth)
		f.b.WriteString("@inline\n")
	case ast.InlineHintNever:
		f.indent(depth)
		f.b.WriteString("@noinline\n")
	}
	f.indent(depth)
	if fn.PackageScoped {
		f.b.WriteString("pub(package) ")
	} else if fn.Public {
		f.b.WriteString("pub ")
	}
	if fn.Fip || fn.Fbip {
		if fn.Fbip {
			f.b.WriteString("fbip")
		} else {
			f.b.WriteString("fip")
		}
		if fn.FipAllowance > 0 {
			f.b.WriteByte('(')
			f.b.WriteString(strconv.Itoa(fn.FipAllowance))
			f.b.WriteByte(')')
		}
		f.b.WriteByte(' ')
	}
	if fn.Async {
		f.b.WriteString("async ")
	}
	if fn.Unsafe {
		f.b.WriteString("unsafe ")
	}
	f.b.WriteString("function ")
	typeParams := fn.TypeParams
	if fn.Receiver != nil {
		recv := ""
		recv, typeParams = receiverWithBounds(formatType(fn.Receiver.Type), fn)
		f.b.WriteByte('(')
		if fn.Receiver.Own {
			f.b.WriteString("own ")
		}
		f.b.WriteString(fn.Receiver.Name)
		f.b.WriteString(": ")
		f.b.WriteString(recv)
		f.b.WriteString(") ")
	}
	f.b.WriteString(fn.Name)
	f.writeTypeParams(typeParams, fn.Bounds, fn.BoundArgs, fn.ConstParams)
	f.b.WriteByte('(')
	for i, p := range fn.Params {
		if i > 0 {
			f.b.WriteString(", ")
		}
		if p.Send {
			f.b.WriteString("send ")
		} else if p.Own {
			f.b.WriteString("own ")
		}
		if p.Pattern != nil {
			f.formatParamPattern(p)
		} else {
			f.b.WriteString(writtenName(p.Name))
		}
		f.b.WriteString(": ")
		f.b.WriteString(formatType(p.Type))
		if p.Default != nil {
			f.b.WriteString(" = ")
			f.formatExpr(p.Default, precLowest)
		}
	}
	f.b.WriteByte(')')
	if fn.ReturnType != nil && !fn.ReturnUnannotated {
		f.b.WriteString(": ")
		f.b.WriteString(ast.OwnedResultPrefix(fn.ReturnType, fn.ReturnOwn))
		f.b.WriteString(formatType(fn.ReturnType))
	}
	if fn.ImportIface != "" {
		f.b.WriteString(";\n")
		return
	}
	body := fn.Body
	if len(fn.Clauses) > 0 {
		body = fn.Written
		f.formatClauses(fn.Clauses, depth)
	} else {
		f.b.WriteByte(' ')
	}
	tail := !fn.ReturnUnannotated && givesValue(fn.ReturnType)
	if n, ok := desugarPreludeLen(fn.Params, body); ok && n > 0 {
		f.formatBlockFrom(body, depth, n, tail)
	} else {
		f.formatFuncBody(body, depth, tail)
	}
	f.b.WriteByte('\n')
}

// givesValue is true for the result type of a function that gives a value.
func givesValue(t ast.Type) bool {
	return t != nil && formatType(t) != "()"
}

func (f *formatter) formatBlockFrom(blk *ast.Block, depth, skip int, tail bool) {
	if blk == nil || skip >= len(blk.Stmts) {
		f.b.WriteString("{}")
		return
	}
	rest := &ast.Block{P: blk.P, End: blk.End, Stmts: blk.Stmts[skip:]}
	f.formatFuncBody(rest, depth, tail)
}

func (f *formatter) formatBlock(blk *ast.Block, depth int) {
	f.formatFuncBody(blk, depth, false)
}

// formatFuncBody writes a block. With tail, the block is the body of a function
// that gives a value, and its last `return e;` is written as the tail `e`.
func (f *formatter) formatFuncBody(blk *ast.Block, depth int, tail bool) {
	if blk == nil || len(blk.Stmts) == 0 {
		f.formatEmptyBlock(blk, depth)
		return
	}
	f.b.WriteByte('{')
	firstBlock, nested := blk.Stmts[0].(*ast.Block)
	if blk.End.Line > 0 && (!nested || len(firstBlock.Stmts) == 0 || firstBlock.P.Line != blk.P.Line || firstBlock.End.Line <= blk.P.Line) {
		f.emitTrailing(blk.P.Line)
	}
	f.b.WriteByte('\n')
	outer := f.closeLine
	f.closeLine = blk.End.Line
	f.formatFuncLines(blk.Stmts, depth+1, 0, tail)
	f.closeLine = outer
	f.endLine = blk.End.Line
	f.b.WriteByte('\n')
	if blk.End.Line > 0 {
		f.drainLeading(blk.End.Line, depth+1)
	}
	f.indent(depth)
	f.b.WriteByte('}')
}

// formatFuncLines writes the statements of a body, one on each line, after the
// line after. With tail, the last `return e;` is written as the tail `e`.
func (f *formatter) formatFuncLines(stmts []ast.Stmt, depth, after int, tail bool) {
	if !tail {
		f.formatStmtLines(stmts, depth, after, 0, false)
		return
	}
	stmts, value := splitTail(stmts)
	if value == nil {
		f.formatStmtLines(stmts, depth, after, 0, true)
		return
	}
	f.formatBodyContent(stmts, value, depth, after, true)
}

// splitTail parts the last `return e;` from the statements before it. The
// return of a `use` stays, because the source has no `return` there.
func splitTail(stmts []ast.Stmt) ([]ast.Stmt, ast.Expr) {
	n := len(stmts) - 1
	r, ok := stmts[n].(*ast.Return)
	if !ok || r.Value == nil {
		return stmts, nil
	}
	if n > 0 {
		if fd, ok := stmts[n-1].(*ast.FuncDecl); ok && fd.UseSource != nil && returnsCall(r, fd.UseSource) {
			return stmts, nil
		}
	}
	return stmts[:n], r.Value
}

// An empty block keeps the comments between its braces.
func (f *formatter) formatEmptyBlock(blk *ast.Block, depth int) {
	if blk == nil || blk.End.Line <= blk.P.Line || f.ci >= len(f.comments) || f.comments[f.ci].Pos.Line >= blk.End.Line {
		f.b.WriteString("{}")
		return
	}
	f.b.WriteByte('{')
	f.emitTrailing(blk.P.Line)
	f.b.WriteByte('\n')
	f.drainLeading(blk.End.Line, depth+1)
	f.indent(depth)
	f.b.WriteByte('}')
}

// formatStmtLines writes one statement to a line. after is the line of the
// statement that the first one follows, or 0 when it opens a block. end is the
// line of the value that follows the last one, or 0. With tail, the last
// statement ends the body of a function that gives a value.
func (f *formatter) formatStmtLines(stmts []ast.Stmt, depth, after, end int, tail bool) {
	for i := 0; i < len(stmts); i++ {
		s := stmts[i]
		if i > 0 {
			f.b.WriteByte('\n')
			after = stmts[i-1].Pos().Line
		}
		// The blank line above a line is above its first statement only.
		if after > 0 && after != s.Pos().Line && f.blankBefore(s.Pos().Line) {
			f.b.WriteByte('\n')
		}
		if fd, ok := s.(*ast.FuncDecl); ok && fd.UseSource != nil && i+1 < len(stmts) && returnsCall(stmts[i+1], fd.UseSource) {
			i++
			f.formatUse(fd, depth, tail && i == len(stmts)-1)
			continue
		}
		next := end
		if i+1 < len(stmts) {
			next = stmts[i+1].Pos().Line
		}
		restore := f.limitTo(next)
		f.formatStmtLine(s, depth, tail && i == len(stmts)-1)
		restore()
	}
}

func returnsCall(s ast.Stmt, call *ast.Call) bool {
	r, ok := s.(*ast.Return)
	return ok && r.Value == ast.Expr(call)
}

func (f *formatter) formatUse(fd *ast.FuncDecl, depth int, tail bool) {
	f.drainLeading(fd.P.Line, depth)
	f.indent(depth)
	f.b.WriteString("use ")
	f.b.WriteString(writtenName(fd.Params[0].Name))
	if t := fd.Params[0].Type; t != nil {
		f.b.WriteString(": ")
		f.b.WriteString(formatType(t))
	}
	f.b.WriteString(" <- ")
	call := *fd.UseSource
	call.Args = call.Args[:len(call.Args)-1]
	f.formatExpr(&call, precLowest)
	f.b.WriteByte(';')
	f.emitTrailing(fd.P.Line)
	if fd.Body != nil && len(fd.Body.Stmts) > 0 {
		f.b.WriteByte('\n')
		f.formatFuncLines(fd.Body.Stmts, depth, fd.P.Line, tail)
	}
}

func (f *formatter) formatStmtLine(s ast.Stmt, depth int, tail bool) {
	f.drainLeading(s.Pos().Line, depth)
	f.indent(depth)
	if m, ok := s.(*ast.Match); ok && m.Origin == ast.OriginLetElse && len(m.Arms) >= 2 {
		f.formatLetElse(m, depth, tail)
		return
	}
	f.formatStmt(s, depth)
	if isSingleLineStmt(s) {
		f.emitAfter(s.Pos().Line)
	}
}

func isSingleLineStmt(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.Return, *ast.Var, *ast.Destructure, *ast.ExprStmt, *ast.Break, *ast.Continue, *ast.Defer:
		return true
	}
	return false
}

// formatBranch writes an if branch whose brace is at open.
func (f *formatter) formatBranch(e ast.Expr, open ast.Position) {
	// An unsafe block is the value of the branch, not the braces of it.
	if be, ok := asBlock(e); ok && !be.Unsafe {
		f.formatValueBody(be.P, be.Stmts, be.Tail)
		return
	}
	f.formatValueBody(open, nil, e)
}

func (f *formatter) formatElseBranch(e ast.Expr, chained bool, open ast.Position) {
	f.b.WriteString(" else ")
	if chained {
		f.formatExpr(e, 0)
		return
	}
	f.formatBranch(e, open)
}

// formatArmBody writes the body of a value arm. A body that is only its value
// has no braces, unless a comment is between the braces at open.
func (f *formatter) formatArmBody(e ast.Expr, open ast.Position) {
	if be, ok := asBlock(e); ok && !be.Unsafe {
		f.formatValueBody(be.P, be.Stmts, be.Tail)
		return
	}
	if open.Line > 0 && (f.innerCommentPending(open.Line, firstLine(e)) || f.commentBeforeClose(open)) {
		f.formatValueBody(open, nil, e)
		return
	}
	f.formatExpr(e, precLowest)
}

// commentBeforeClose reports a comment between the brace at open and the
// brace that closes it.
func (f *formatter) commentBeforeClose(open ast.Position) bool {
	end := f.closes[open]
	return end > open.Line && f.innerCommentPending(open.Line, end-1)
}

// formatValueBody writes a value block as it was written: on one line, or
// with one statement on each line when its items start after the brace at
// open, or when a comment is between its braces.
func (f *formatter) formatValueBody(open ast.Position, stmts []ast.Stmt, tail ast.Expr) {
	last := 0
	if tail != nil {
		last = firstLine(tail)
	} else if len(stmts) > 0 {
		last = stmts[len(stmts)-1].Pos().Line
	}
	lines := f.spansLines(stmts) || f.keepListLines(open.Line, last) || isLetElseValue(tail) || f.commentBeforeClose(open)
	f.formatBody(stmts, tail, lines, f.closes[open])
}

// formatBody writes a value block whose closing brace is on line end, or 0.
func (f *formatter) formatBody(stmts []ast.Stmt, tail ast.Expr, lines bool, end int) {
	defer func(restore func()) {
		restore()
		f.endLine = end
	}(f.limitTo(end))
	if lines {
		f.formatBodyLines(stmts, tail, end)
		return
	}
	f.b.WriteString("{ ")
	for _, s := range stmts {
		f.formatStmt(s, 0)
		f.b.WriteByte(' ')
	}
	if tail != nil {
		f.formatTail(tail, false)
		f.b.WriteByte(' ')
	}
	f.b.WriteByte('}')
}

func (f *formatter) formatBodyLines(stmts []ast.Stmt, tail ast.Expr, end int) {
	depth := f.depth
	f.b.WriteString("{\n")
	f.formatBodyContent(stmts, tail, depth+1, 0, false)
	f.depth = depth
	f.b.WriteByte('\n')
	// The comments after the last item, before the closing brace.
	if end > 0 {
		f.drainLeading(end, depth+1)
	}
	f.indent(depth)
	f.b.WriteByte('}')
}

// formatBodyContent writes the statements and then the tail of a value body,
// one on each line at depth, after the line after. A let-else that gives the
// tail is a statement, and the rest of its block follows it. In the body of a
// function, a tail that starts with an operator of the statement before it is a
// `return`.
func (f *formatter) formatBodyContent(stmts []ast.Stmt, tail ast.Expr, depth, after int, fn bool) {
	ln := 0
	if tail != nil {
		ln = firstLine(tail)
	}
	f.formatStmtLines(stmts, depth, after, ln, false)
	if tail == nil {
		return
	}
	if len(stmts) > 0 {
		f.b.WriteByte('\n')
		after = stmts[len(stmts)-1].Pos().Line
	}
	if after > 0 && after != ln && f.blankBefore(ln) {
		f.b.WriteByte('\n')
	}
	f.drainLeading(ln, depth)
	f.indent(depth)
	defer f.atDepth(depth)()
	if m, ok := tail.(*ast.MatchExpr); ok && isLetElseValue(m) {
		f.formatLetElseValue(m, depth)
		return
	}
	f.formatTail(tail, fn && len(stmts) > 0 && takesOperand(stmts[len(stmts)-1]))
	f.emitAfter(ln)
}

// formatTail writes the tail of a body. An unsafe block at the start of a line
// is a statement, so a longer value that starts with one has parentheses. With
// operand, a tail that starts with an operator is a `return`.
func (f *formatter) formatTail(tail ast.Expr, operand bool) {
	outer := f.b
	f.b = strings.Builder{}
	f.formatExpr(tail, 0)
	value := f.b.String()
	f.b = outer
	if _, block := asBlock(tail); !block && strings.HasPrefix(value, "unsafe {") {
		value = "(" + value + ")"
	}
	if operand && strings.IndexByte("([-", value[0]) >= 0 {
		value = "return " + value + ";"
	}
	f.b.WriteString(value)
}

// takesOperand is true when a value on the next line can continue s: a match,
// or an if with an else, is also a value.
func takesOperand(s ast.Stmt) bool {
	switch x := s.(type) {
	case *ast.If:
		return x.Else != nil
	case *ast.Match:
		return x.Origin == "" || x.Origin != ast.OriginLetElse && len(x.Arms[len(x.Arms)-1].Body.Stmts) > 0
	}
	return false
}

// formatLetElseValue writes a let-else whose rest ends in the value of the
// branch: the let-else line, then the rest of the block.
func (f *formatter) formatLetElseValue(m *ast.MatchExpr, depth int) {
	f.b.WriteString("let ")
	for i, arm := range m.Arms[:len(m.Arms)-1] {
		if i > 0 {
			f.b.WriteString(" | ")
		}
		f.formatExprArmPattern(arm)
	}
	f.b.WriteString(" = ")
	f.formatExpr(m.Tag, precLowest)
	f.b.WriteString(" else ")
	els := m.Arms[len(m.Arms)-1].Body
	if be, ok := asBlock(els); ok {
		f.formatBody(be.Stmts, be.Tail, true, f.closes[be.P])
	} else {
		f.formatBody(nil, els, true, 0)
	}
	f.b.WriteByte(';')
	rest := m.Arms[0].Body
	if be, ok := asBlock(rest); ok {
		if len(be.Stmts) > 0 || be.Tail != nil {
			f.b.WriteByte('\n')
			f.formatBodyContent(be.Stmts, be.Tail, depth, m.P.Line, false)
		}
		return
	}
	f.b.WriteByte('\n')
	f.formatBodyContent(nil, rest, depth, m.P.Line, false)
}

// formatLetElse writes a let-else and the statements after it. With tail, they
// end the body of a function that gives a value.
func (f *formatter) formatLetElse(x *ast.Match, depth int, tail bool) {
	defer f.atDepth(depth)()
	rest, els := x.Arms[0].Body, x.Arms[len(x.Arms)-1].Body
	f.b.WriteString("let ")
	for i, arm := range x.Arms[:len(x.Arms)-1] {
		if i > 0 {
			f.b.WriteString(" | ")
		}
		f.formatArmPattern(arm)
	}
	f.b.WriteString(" = ")
	f.formatExpr(x.Tag, precLowest)
	f.b.WriteString(" else ")
	f.formatBefore(startLine(rest.Stmts), func() { f.formatBlock(els, depth) })
	f.b.WriteByte(';')
	if len(rest.Stmts) > 0 {
		f.b.WriteByte('\n')
		f.formatFuncLines(rest.Stmts, depth, x.P.Line, tail)
	}
}

func isLetElseValue(e ast.Expr) bool {
	m, ok := e.(*ast.MatchExpr)
	return ok && m.Origin == ast.OriginLetElse
}

func (f *formatter) spansLines(stmts []ast.Stmt) bool {
	if f.trial {
		return false
	}
	saved, ci := f.b, f.ci
	defer func() { f.b, f.ci, f.trial = saved, ci, false }()
	f.trial = true
	for _, s := range stmts {
		f.b = strings.Builder{}
		f.formatStmt(s, 0)
		if strings.Contains(f.b.String(), "\n") {
			return true
		}
	}
	return false
}

func (f *formatter) formatLoopLabel(label string) {
	if label == "" {
		return
	}
	f.b.WriteString(label)
	f.b.WriteString(": ")
}

func (f *formatter) formatJumpLabel(label string) {
	if label != "" {
		f.b.WriteByte(' ')
		f.b.WriteString(label)
	}
	f.b.WriteByte(';')
}

// formatClauses writes each contract clause on its own line, and then the
// indent of the body.
func (f *formatter) formatClauses(clauses []*ast.If, depth int) {
	for _, c := range clauses {
		f.b.WriteByte('\n')
		f.indent(depth + 1)
		f.b.WriteString(c.Clause)
		f.b.WriteByte(' ')
		f.formatCheck(c)
	}
	f.b.WriteByte('\n')
	f.indent(depth)
}

func (f *formatter) formatAssert(x *ast.If) {
	f.b.WriteString("assert(")
	f.formatCheck(x)
	f.b.WriteString(");")
}

// formatCheck writes the condition of an assert or a clause and its message.
func (f *formatter) formatCheck(x *ast.If) {
	f.formatExpr(x.Cond.(*ast.Unary).Operand, precLowest)
	eprint := x.Then.(*ast.Block).Stmts[0].(*ast.ExprStmt).Expr.(*ast.Call)
	if text, ok := eprint.Args[0].(*ast.Binary); ok {
		f.b.WriteString(", ")
		f.formatExpr(text.Right, precLowest)
	}
}

func headerNeedsParens(e ast.Expr) bool {
	switch x := written(e).(type) {
	case *ast.StructLit, *ast.MapLit, *ast.BlockExpr:
		return true
	case *ast.FieldAccess:
		return headerNeedsParens(x.Target)
	case *ast.Index:
		return headerNeedsParens(x.Array)
	case *ast.SliceExpr:
		return headerNeedsParens(x.Source)
	case *ast.Unary:
		return headerNeedsParens(x.Operand)
	case *ast.CastExpr:
		return headerNeedsParens(x.Inner)
	case *ast.DowncastExpr:
		return headerNeedsParens(x.Inner)
	case *ast.TryOp:
		return headerNeedsParens(x.Inner)
	case *ast.Binary:
		return headerNeedsParens(x.Left) || headerNeedsParens(x.Right)
	case *ast.Assign:
		return headerNeedsParens(x.Target) || headerNeedsParens(x.Value)
	case *ast.Call:
		if x.IsPipe && len(x.Args) > 0 {
			return headerNeedsParens(x.Args[max(x.PipeHole-1, 0)]) || headerNeedsParens(x.Callee)
		}
		return headerNeedsParens(x.Callee)
	}
	return false
}

func (f *formatter) formatHeaderExpr(e ast.Expr) {
	parenthesize := headerNeedsParens(e)
	if parenthesize {
		f.b.WriteByte('(')
	}
	f.formatExpr(e, precLowest)
	if parenthesize {
		f.b.WriteByte(')')
	}
}

func (f *formatter) formatForEach(fe *ast.ForEach, depth int) {
	f.formatLoopLabel(fe.Label)
	f.b.WriteString("for ")
	if fe.Pattern != nil {
		at := ""
		if fe.Var != ast.ForEachElemName(fe.ID) {
			at = fe.Var
		}
		f.formatDestructurePattern(fe.Pattern, at)
	} else {
		f.b.WriteString(fe.Var)
	}
	f.b.WriteString(" in ")
	if call, ok := fe.Iter.(*ast.Call); ok && rangeDesugarOp(call) != "" {
		// A range value keeps its parentheses: without them the header is
		// the counted loop, a different program.
		f.b.WriteByte('(')
		f.formatHeaderExpr(fe.Iter)
		f.b.WriteByte(')')
	} else {
		f.formatHeaderExpr(fe.Iter)
	}
	if fe.RangeHigh != nil {
		if fe.RangeIncl {
			f.b.WriteString("..=")
		} else {
			f.b.WriteString("..")
		}
		f.formatHeaderExpr(fe.RangeHigh)
	}
	f.b.WriteByte(' ')
	f.formatStmt(fe.Body, depth)
}

// atDepth sets the depth of a broken list, and gives the function that puts the
// depth before it back.
func (f *formatter) atDepth(depth int) func() {
	prev := f.depth
	f.depth = depth
	return func() { f.depth = prev }
}

func (f *formatter) formatStmt(s ast.Stmt, depth int) {
	defer f.atDepth(depth)()
	switch x := s.(type) {
	case *ast.Block:
		if x.Sugar != nil {
			f.formatForEach(x.Sugar, depth)
			return
		}
		if x.IsTodo {
			if x.TodoMsg != nil {
				f.b.WriteString("todo(")
				f.formatExpr(x.TodoMsg, precLowest)
				f.b.WriteString(");")
			} else {
				f.b.WriteString("todo;")
			}
			return
		}
		if x.IsUnsafe {
			f.b.WriteString("unsafe ")
		}
		f.formatBlock(x, depth)
	case *ast.ForEach:
		f.formatForEach(x, depth)
	case *ast.If:
		if x.IsAssert {
			f.formatAssert(x)
			return
		}
		f.b.WriteString("if ")
		f.formatHeaderExpr(x.Cond)
		f.b.WriteString(" ")
		next := 0
		if els, ok := x.Else.(*ast.Block); ok {
			next = startLine(els.Stmts)
		} else if x.Else != nil {
			next = x.Else.Pos().Line
		}
		f.formatBefore(next, func() { f.formatStmt(x.Then, depth) })
		if x.Else != nil {
			f.b.WriteString(" else ")
			f.formatStmt(x.Else, depth)
		}
	case *ast.While:
		f.formatLoopLabel(x.Label)
		f.b.WriteString("while ")
		f.formatHeaderExpr(x.Cond)
		f.b.WriteString(" ")
		f.formatStmt(x.Body, depth)
	case *ast.Loop:
		f.formatLoopLabel(x.Label)
		f.b.WriteString("loop ")
		f.formatStmt(x.Body, depth)
	case *ast.Break:
		f.b.WriteString("break")
		f.formatJumpLabel(x.Label)
	case *ast.Continue:
		f.b.WriteString("continue")
		f.formatJumpLabel(x.Label)
	case *ast.Return:
		f.b.WriteString("return")
		if x.Value != nil {
			f.b.WriteByte(' ')
			f.formatExpr(x.Value, precLowest)
		}
		f.b.WriteByte(';')
	case *ast.Var:
		f.b.WriteString("let ")
		f.b.WriteString(writtenName(x.Name))
		if x.Type != nil {
			f.b.WriteString(": ")
			f.b.WriteString(formatType(x.Type))
		}
		f.b.WriteString(" = ")
		f.formatExpr(x.Init, precLowest)
		f.b.WriteByte(';')
	case *ast.Destructure:
		f.b.WriteString("let ")
		f.formatDestructurePattern(x, "")
		f.b.WriteString(" = ")
		f.formatExpr(x.Init, precLowest)
		f.b.WriteByte(';')
	case *ast.ExprStmt:
		f.formatExpr(x.Expr, precLowest)
		f.b.WriteByte(';')
	case *ast.Defer:
		if x.OnError {
			f.b.WriteString("errdefer ")
		} else {
			f.b.WriteString("defer ")
		}
		if be, ok := asBlock(x.Expr); ok && !be.Unsafe {
			f.formatBody(be.Stmts, be.Tail, f.spansLines(be.Stmts), 0)
		} else {
			f.formatExpr(x.Expr, precLowest)
			f.b.WriteByte(';')
		}
	case *ast.Match:
		arms := x.Arms
		if x.Origin == ast.OriginLetElse && len(arms) >= 2 {
			f.formatLetElse(x, depth, false)
			return
		}
		if x.Origin != "" && len(arms) >= 2 {
			success, els := arms[0].Body, arms[len(arms)-1].Body
			f.b.WriteString("if let ")
			for i, arm := range arms[:len(arms)-1] {
				if i > 0 {
					f.b.WriteString(" | ")
				}
				f.formatArmPattern(arm)
			}
			f.b.WriteString(" = ")
			f.formatHeaderExpr(x.Tag)
			f.b.WriteByte(' ')
			f.formatBefore(startLine(els.Stmts), func() { f.formatBlock(success, depth) })
			if len(els.Stmts) > 0 {
				f.b.WriteString(" else ")
				if x.ElseChained && len(els.Stmts) == 1 {
					f.formatStmt(els.Stmts[0], depth)
				} else {
					f.formatBlock(els, depth)
				}
			}
			return
		}
		f.b.WriteString("match ")
		f.formatHeaderExpr(x.Tag)
		f.b.WriteString(" {")
		if x.P.Line > 0 && len(arms) > 0 && (arms[0].P.Line > x.P.Line || x.End.Line == x.P.Line) {
			f.emitTrailing(x.P.Line)
		}
		f.b.WriteByte('\n')
		for i := 0; i < len(arms); i++ {
			arm := arms[i]
			if arm.P.Line > 0 {
				f.drainLeading(arm.P.Line, depth+1)
			}
			f.indent(depth + 1)
			f.formatArmPattern(arm)
			for i+1 < len(arms) && arms[i+1].AltCont {
				i++
				f.b.WriteString(" | ")
				f.formatArmPattern(arms[i])
			}
			if arm.Guard != nil {
				f.b.WriteString(" when ")
				f.formatExpr(arm.Guard, precLowest)
			}
			f.b.WriteString(" => ")
			next := 0
			if i+1 < len(arms) {
				next = arms[i+1].P.Line
			}
			f.formatBefore(next, func() { f.formatBlock(arm.Body, depth+1) })
			if i < len(arms)-1 {
				f.b.WriteByte(',')
			}
			if arm.Body != nil && arm.Body.End.Line > 0 {
				f.emitTrailing(arm.Body.End.Line)
			}
			f.b.WriteByte('\n')
		}
		f.indent(depth)
		f.b.WriteByte('}')
	case *ast.FuncDecl:
		f.b.WriteString("function ")
		f.b.WriteString(x.Name)
		f.b.WriteByte('(')
		for i, p := range x.Params {
			if i > 0 {
				f.b.WriteString(", ")
			}
			if p.Own {
				f.b.WriteString("own ")
			}
			f.b.WriteString(writtenName(p.Name))
			f.b.WriteString(": ")
			f.b.WriteString(formatType(p.Type))
			if p.Default != nil {
				f.b.WriteString(" = ")
				f.formatExpr(p.Default, precLowest)
			}
		}
		f.b.WriteByte(')')
		if x.ReturnType != nil {
			f.b.WriteString(": ")
			f.b.WriteString(ast.OwnedResultPrefix(x.ReturnType, x.ReturnOwn))
			f.b.WriteString(formatType(x.ReturnType))
		}
		f.b.WriteByte(' ')
		f.formatFuncBody(x.Body, depth, !x.ReturnUnannotated && givesValue(x.ReturnType))
	}
}

func (f *formatter) formatArmPattern(arm *ast.MatchArm) {
	if arm.AtBinding != "" {
		f.b.WriteString(arm.AtBinding)
		f.b.WriteString(" @ ")
	}
	switch {
	case arm.IsWildcard:
		f.b.WriteByte('_')
	case arm.Literal != nil:
		f.formatExpr(arm.Literal, precLowest)
		if arm.RangeHi != nil {
			if arm.RangeInclusive {
				f.b.WriteString("..=")
			} else {
				f.b.WriteString("..")
			}
			f.formatExpr(arm.RangeHi, precLowest)
		}
	case arm.TupleElems != nil:
		f.formatTuplePatElems(arm.TupleElems)
	default:
		if q := variantQualifier(arm.VariantModule); q != "" {
			f.b.WriteString(q)
			f.b.WriteByte('.')
		}
		f.b.WriteString(arm.VariantName)
		if arm.NamedFields {
			f.b.WriteString(" { ")
			for i, b := range arm.Bindings {
				if i > 0 {
					f.b.WriteString(", ")
				}
				if i < len(arm.Payloads) && arm.Payloads[i] != nil {
					if i < len(arm.FieldNames) {
						f.b.WriteString(arm.FieldNames[i])
						f.b.WriteString(": ")
					}
					f.formatTuplePatElem(*arm.Payloads[i])
					continue
				}
				if i < len(arm.FieldNames) && arm.FieldNames[i] != "" && arm.FieldNames[i] != b {
					f.b.WriteString(arm.FieldNames[i])
					f.b.WriteString(": ")
				}
				f.b.WriteString(b)
			}
			if arm.RestWritten {
				if len(arm.Bindings) > 0 {
					f.b.WriteString(", ")
				}
				f.b.WriteString("..")
			}
			f.b.WriteString(" }")
		} else if len(arm.Bindings) > 0 {
			f.b.WriteByte('(')
			for i, b := range arm.Bindings {
				if i > 0 {
					f.b.WriteString(", ")
				}
				if i < len(arm.Payloads) && arm.Payloads[i] != nil {
					f.formatTuplePatElem(*arm.Payloads[i])
					continue
				}
				f.b.WriteString(b)
			}
			f.b.WriteByte(')')
		}
	}
}

func (f *formatter) formatTuplePatElems(elems []ast.TuplePatElem) {
	f.b.WriteByte('(')
	for i, el := range elems {
		if i > 0 {
			f.b.WriteString(", ")
		}
		f.formatTuplePatElem(el)
	}
	f.b.WriteByte(')')
}

func (f *formatter) formatTuplePatElem(el ast.TuplePatElem) {
	if el.AtBinding != "" {
		f.b.WriteString(el.AtBinding)
		f.b.WriteString(" @ ")
	}
	switch {
	case el.Nested != nil:
		f.formatTuplePatElems(el.Nested)
	case el.IsWildcard:
		f.b.WriteByte('_')
	case el.Literal != nil:
		f.formatExpr(el.Literal, precLowest)
		if el.RangeHi != nil {
			f.b.WriteString("..")
			if el.RangeInclusive {
				f.b.WriteByte('=')
			}
			f.formatExpr(el.RangeHi, precLowest)
		}
	case el.VariantName != "":
		if q := variantQualifier(el.VariantModule); q != "" {
			f.b.WriteString(q)
			f.b.WriteByte('.')
		}
		f.b.WriteString(el.VariantName)
		if el.VariantModule != "" && len(el.VariantBindings) == 0 && el.VariantFieldNames == nil && !el.RestWritten {
			return
		}
		open, close := "(", ")"
		if el.VariantFieldNames != nil || el.RestWritten {
			open, close = " { ", " }"
		}
		f.b.WriteString(open)
		for j, vb := range el.VariantBindings {
			if j > 0 {
				f.b.WriteString(", ")
			}
			hasSub := j < len(el.VariantPayloads) && el.VariantPayloads[j] != nil
			if j < len(el.VariantFieldNames) {
				f.b.WriteString(el.VariantFieldNames[j])
				if hasSub {
					f.b.WriteString(": ")
					f.formatTuplePatElem(*el.VariantPayloads[j])
				} else if el.VariantFieldNames[j] != vb {
					f.b.WriteString(": ")
					f.b.WriteString(vb)
				}
				continue
			}
			if hasSub {
				f.formatTuplePatElem(*el.VariantPayloads[j])
				continue
			}
			f.b.WriteString(vb)
		}
		if el.RestWritten {
			if len(el.VariantBindings) > 0 {
				f.b.WriteString(", ")
			}
			f.b.WriteString("..")
		}
		f.b.WriteString(close)
	default:
		f.b.WriteString(el.Name)
	}
}

func (f *formatter) formatExprArmPattern(arm *ast.MatchExprArm) {
	f.formatArmPattern(stmtShapedArm(arm))
}

func stmtShapedArm(arm *ast.MatchExprArm) *ast.MatchArm {
	if arm == nil {
		return nil
	}
	return &ast.MatchArm{
		P:              arm.P,
		VariantName:    arm.VariantName,
		VariantModule:  arm.VariantModule,
		Bindings:       arm.Bindings,
		NamedFields:    arm.NamedFields,
		FieldNames:     arm.FieldNames,
		RestWritten:    arm.RestWritten,
		IsWildcard:     arm.IsWildcard,
		Literal:        arm.Literal,
		RangeHi:        arm.RangeHi,
		RangeInclusive: arm.RangeInclusive,
		TupleElems:     arm.TupleElems,
		AtBinding:      arm.AtBinding,
		Payloads:       arm.Payloads,
	}
}

const (
	precLowest  = 0
	precAssign  = 1
	precPipe    = 2
	precIfExpr  = 3
	precRange   = 3
	precOr      = 4
	precAnd     = 5
	precEq      = 6
	precCmp     = 7
	precBitOr   = 8
	precBitXor  = 9
	precBitAnd  = 10
	precShift   = 11
	precAdd     = 12
	precMul     = 13
	precCast    = 14
	precUnary   = 15
	precPrimary = 16
)

// rangeDesugarOp is the `..` or `..=` that a range desugar call came from,
// or "" for any other call. Only the parser writes the path-qualified callee.
func rangeDesugarOp(c *ast.Call) string {
	fa, ok := c.Callee.(*ast.FieldAccess)
	if !ok || len(c.Args) != 2 {
		return ""
	}
	if id, ok := fa.Target.(*ast.Ident); !ok || id.Name != ast.RangeModule {
		return ""
	}
	switch fa.Field {
	case "range":
		return ".."
	case "range_incl":
		return "..="
	}
	return ""
}

func isBitwiseOp(op string) bool { return op == "&" || op == "|" || op == "^" }

func isComparisonOp(op string) bool {
	switch op {
	case "==", "!=", "<", "<=", ">", ">=":
		return true
	}
	return false
}

// operandPrec is the precedence to format operand of the binary op at. Where
// a bitwise operator and a comparison meet, the operand keeps its
// parentheses, so the grouping does not depend on the reader's memory of the
// table.
func operandPrec(op string, operand ast.Expr, base int) int {
	if c, ok := operand.(*ast.Binary); ok {
		if isBitwiseOp(op) && isComparisonOp(c.Op) || isComparisonOp(op) && isBitwiseOp(c.Op) {
			return precPrimary
		}
	}
	return base
}

func binaryPrec(op string) int {
	switch op {
	case "||":
		return precOr
	case "&&":
		return precAnd
	case "==", "!=":
		return precEq
	case "<", "<=", ">", ">=":
		return precCmp
	case "|":
		return precBitOr
	case "^":
		return precBitXor
	case "&":
		return precBitAnd
	case "<<", ">>", "<<|", "<<?", ">>?":
		return precShift
	case "+", "-", "+|", "-|", "+?", "-?":
		return precAdd
	case "*", "/", "%", "*|", "*?", "/?", "%?":
		return precMul
	}
	return precLowest
}

func (f *formatter) writeStringBody(lit string, fstring bool) {
	for i := 0; i < len(lit); i++ {
		c := lit[i]
		switch {
		case c == '"':
			f.b.WriteString(`\"`)
		case c == '\\':
			f.b.WriteString(`\\`)
		case c == '\n':
			f.b.WriteString(`\n`)
		case c == '\t':
			f.b.WriteString(`\t`)
		case c == '\r':
			f.b.WriteString(`\r`)
		case fstring && c == '{':
			f.b.WriteString(`{{`)
		case fstring && c == '}':
			f.b.WriteString(`}}`)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&f.b, `\x%02x`, c)
		case c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(lit[i:])
			if size > 1 && isHiddenScalar(r) {
				fmt.Fprintf(&f.b, `\u{%04X}`, r)
				i += size - 1
				continue
			}
			f.b.WriteByte(c)
		default:
			f.b.WriteByte(c)
		}
	}
}

// hiddenScalars holds the scalars that a reader cannot see, or that change the
// order of the text on the screen: the C1 controls, and the Unicode categories
// Cf, Zl, Zp and Zs. compiler/printer.fern holds the same ranges.
var hiddenScalars = [][2]rune{
	{0x80, 0xa0}, {0xad, 0xad}, {0x600, 0x605}, {0x61c, 0x61c}, {0x6dd, 0x6dd}, {0x70f, 0x70f},
	{0x890, 0x891}, {0x8e2, 0x8e2}, {0x1680, 0x1680}, {0x180e, 0x180e}, {0x2000, 0x200f},
	{0x2028, 0x202f}, {0x205f, 0x2064}, {0x2066, 0x206f}, {0x3000, 0x3000}, {0xfeff, 0xfeff},
	{0xfff9, 0xfffb}, {0x110bd, 0x110bd}, {0x110cd, 0x110cd}, {0x13430, 0x1343f},
	{0x1bca0, 0x1bca3}, {0x1d173, 0x1d17a}, {0xe0001, 0xe0001}, {0xe0020, 0xe007f},
}

func isHiddenScalar(r rune) bool {
	for _, span := range hiddenScalars {
		if r >= span[0] && r <= span[1] {
			return true
		}
	}
	return false
}

func (f *formatter) formatExpr(e ast.Expr, parentPrec int) {
	switch x := written(e).(type) {
	case *ast.CastExpr:
		needsParens := parentPrec >= precCast
		if needsParens {
			f.b.WriteByte('(')
		}
		f.formatExpr(x.Inner, precUnary)
		f.b.WriteString(" as ")
		f.b.WriteString(formatType(x.Target))
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.DowncastExpr:
		needsParens := parentPrec >= precCast
		if needsParens {
			f.b.WriteByte('(')
		}
		f.formatExpr(x.Inner, precUnary)
		f.b.WriteString(" as? ")
		f.b.WriteString(formatType(x.Target))
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.NumberLit:
		suffix := ""
		if x.Width == ast.WidthPtr {
			suffix = "usize"
		} else if x.Width != 0 {
			if x.IsUnsigned {
				suffix = fmt.Sprintf("u%d", x.Width)
			} else {
				suffix = fmt.Sprintf("i%d", x.Width)
			}
		}
		if x.Raw != "" {
			f.b.WriteString(x.Raw)
			f.b.WriteString(suffix)
		} else if x.Value < 0 {
			fmt.Fprintf(&f.b, "%s%s", strconv.FormatUint(uint64(x.Value), 10), suffix)
		} else {
			fmt.Fprintf(&f.b, "%d%s", x.Value, suffix)
		}
	case *ast.UnitLit:
		f.b.WriteString("()")
	case *ast.BoolLit:
		if x.Value {
			f.b.WriteString("true")
		} else {
			f.b.WriteString("false")
		}
	case *ast.FloatLit:
		v := x.Value
		neg := v < 0
		if neg {
			v = -v
		}
		s := fmt.Sprintf("%g", v)
		if !strings.ContainsAny(s, ".eE") {
			s += ".0"
		}
		if x.Raw != "" && !neg {
			s = x.Raw
		}
		suffix := ""
		if x.Width != 0 {
			suffix = fmt.Sprintf("f%d", x.Width)
		}
		if neg {
			needsParens := parentPrec >= precUnary
			if needsParens {
				f.b.WriteByte('(')
			}
			f.b.WriteByte('-')
			f.b.WriteString(s)
			f.b.WriteString(suffix)
			if needsParens {
				f.b.WriteByte(')')
			}
		} else {
			f.b.WriteString(s)
			f.b.WriteString(suffix)
		}
	case *ast.CharLit:
		f.b.WriteString(x.Raw)
	case *ast.StringLit:
		f.b.WriteByte('"')
		f.writeStringBody(x.Value, false)
		f.b.WriteByte('"')
	case *ast.FString:
		f.b.WriteString(`f"`)
		for _, part := range x.Parts {
			if part.Expr != nil {
				f.b.WriteByte('{')
				f.formatExpr(part.Expr, precLowest)
				f.b.WriteByte('}')
				continue
			}
			f.writeStringBody(part.Lit, true)
		}
		f.b.WriteByte('"')
	case *ast.Ident:
		f.b.WriteString(x.Name)
	case *ast.Unary:
		needsParens := parentPrec >= precUnary
		if needsParens {
			f.b.WriteByte('(')
		}
		f.b.WriteString(x.Op)
		f.formatExpr(x.Operand, precUnary)
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.Binary:
		p := binaryPrec(x.Op)
		needsParens := p < parentPrec
		if needsParens {
			f.b.WriteByte('(')
		}
		f.formatBefore(firstLine(x.Right), func() { f.formatExpr(x.Left, operandPrec(x.Op, x.Left, p)) })
		if f.writtenBreak(x) {
			f.emitTrailing(f.lastLine(x.Left))
			f.b.WriteByte('\n')
			if f.ci < len(f.comments) && f.comments[f.ci].Pos.Line > firstLine(x.Left) {
				f.drainLeading(x.P.Line, f.depth+1)
			}
			f.indent(f.depth + 1)
		} else {
			f.b.WriteByte(' ')
		}
		f.b.WriteString(x.Op)
		f.b.WriteByte(' ')
		f.formatExpr(x.Right, operandPrec(x.Op, x.Right, p+1))
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.Call:
		if dots := rangeDesugarOp(x); dots != "" {
			needsParens := parentPrec > precRange
			if needsParens {
				f.b.WriteByte('(')
			}
			f.formatExpr(x.Args[0], precRange+1)
			f.b.WriteString(dots)
			f.formatExpr(x.Args[1], precRange+1)
			if needsParens {
				f.b.WriteByte(')')
			}
			return
		}
		if x.IsPipe && len(x.Args) >= 1 {
			needsParens := parentPrec > precPipe
			if needsParens {
				f.b.WriteByte('(')
			}
			if x.PipeHole > 0 && x.PipeHole <= len(x.Args) {
				lhs := x.PipeHole - 1
				f.formatExpr(x.Args[lhs], precPipe)
				f.b.WriteString(" |> ")
				f.formatExpr(x.Callee, precPrimary)
				f.writeCallTypeArgs(x)
				f.b.WriteByte('(')
				for i, a := range x.Args {
					if i > 0 {
						f.b.WriteString(", ")
					}
					if i == lhs {
						if i < len(x.ArgNames) && x.ArgNames[i] != "" {
							f.b.WriteString(x.ArgNames[i])
							f.b.WriteString(" = ")
						}
						f.b.WriteByte('_')
					} else {
						f.writeCallArg(x, i, a)
					}
				}
				f.b.WriteByte(')')
				if needsParens {
					f.b.WriteByte(')')
				}
				return
			}
			f.formatExpr(x.Args[0], precPipe)
			f.b.WriteString(" |> ")
			f.formatExpr(x.Callee, precPrimary)
			f.writeCallTypeArgs(x)
			if len(x.Args) > 1 {
				f.b.WriteByte('(')
				for i, a := range x.Args[1:] {
					if i > 0 {
						f.b.WriteString(", ")
					}
					f.writeCallArg(x, i+1, a)
				}
				f.b.WriteByte(')')
			}
			if needsParens {
				f.b.WriteByte(')')
			}
			return
		}
		f.formatExpr(x.Callee, precPrimary)
		f.writeCallTypeArgs(x)
		f.b.WriteByte('(')
		lines := f.listLines(x.Args, nil)
		if n := len(x.Args); n > 0 && f.keepListLines(x.P.Line, lines[n-1]) {
			f.writeListLines(n, func(i int) int { return lines[i] },
				func(i int) { f.writeCallArg(x, i, x.Args[i]) }, ")")
			break
		}
		for i, a := range x.Args {
			if i > 0 {
				f.b.WriteString(", ")
			}
			f.formatBefore(nextLine(x.Args, i), func() { f.writeCallArg(x, i, a) })
		}
		f.b.WriteByte(')')
	case *ast.Index:
		f.formatExpr(x.Array, precPrimary)
		f.b.WriteByte('[')
		f.formatExpr(x.Idx, precLowest)
		f.b.WriteByte(']')
	case *ast.SliceExpr:
		f.formatExpr(x.Source, precPrimary)
		f.b.WriteByte('[')
		if x.Low != nil {
			f.formatExpr(x.Low, precLowest)
		}
		f.b.WriteByte(':')
		if x.High != nil {
			f.formatExpr(x.High, precLowest)
		}
		f.b.WriteByte(']')
	case *ast.ArrayLit:
		f.b.WriteByte('[')
		lines := f.listLines(x.Elems, nil)
		if n := len(x.Elems); n > 0 && f.keepListLines(x.P.Line, lines[n-1]) {
			f.writeListLines(n, func(i int) int { return lines[i] },
				func(i int) { f.formatExpr(x.Elems[i], precLowest) }, "]")
			break
		}
		for i, el := range x.Elems {
			if i > 0 {
				f.b.WriteString(", ")
			}
			f.formatBefore(nextLine(x.Elems, i), func() { f.formatExpr(el, precLowest) })
		}
		f.b.WriteByte(']')
	case *ast.Assign:
		needsParens := parentPrec > precAssign
		if needsParens {
			f.b.WriteByte('(')
		}
		f.formatExpr(x.Target, precPrimary)
		if bin, ok := x.Value.(*ast.Binary); ok && x.Op != "" && bin.Op == x.Op && bin.Left == x.Target {
			f.b.WriteString(" " + x.Op + "= ")
			f.formatExpr(bin.Right, precAssign)
		} else {
			f.b.WriteString(" = ")
			f.formatExpr(x.Value, precAssign)
		}
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.IfExpr:
		needsParens := parentPrec > precIfExpr
		if needsParens {
			f.b.WriteByte('(')
		}
		f.b.WriteString("if ")
		f.formatHeaderExpr(x.Cond)
		f.b.WriteString(" ")
		f.formatBranch(x.Then, x.ThenOpen)
		f.formatElseBranch(x.Else, x.ElseChained, x.ElseOpen)
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.TryOp:
		f.formatExpr(x.Inner, precUnary)
		f.b.WriteByte('?')
	case *ast.MatchExpr:
		if x.Origin == ast.OriginIfLet && len(x.Arms) >= 2 {
			f.b.WriteString("if let ")
			for i, arm := range x.Arms[:len(x.Arms)-1] {
				if i > 0 {
					f.b.WriteString(" | ")
				}
				f.formatExprArmPattern(arm)
			}
			f.b.WriteString(" = ")
			f.formatHeaderExpr(x.Tag)
			f.b.WriteByte(' ')
			f.formatBranch(x.Arms[0].Body, x.ThenOpen)
			f.formatElseBranch(x.Arms[len(x.Arms)-1].Body, x.ElseChained, x.ElseOpen)
			break
		}
		f.formatMatchExpr(x)
	case *ast.StructLit:
		f.b.WriteString(x.TypeName)
		if x.TypeArgsWritten {
			f.writeTypeArgs(x.TypeArgs)
		}
		nb := 0
		if x.Base != nil {
			nb = 1
		}
		elems := make([]ast.Expr, 0, nb+len(x.Fields))
		lines := make([]int, 0, nb+len(x.Fields))
		if x.Base != nil {
			elems = append(elems, x.Base)
			lines = append(lines, firstLine(x.Base))
		}
		for _, field := range x.Fields {
			elems = append(elems, field.Value)
			lines = append(lines, field.NamePos.Line)
		}
		lines = f.listLines(elems, lines)
		elemLine := func(i int) int { return lines[i] }
		if n := nb + len(x.Fields); n > 0 && f.keepListLines(x.P.Line, elemLine(n-1)) {
			f.b.WriteString(" {")
			f.writeListLines(n, elemLine, func(i int) {
				if i < nb {
					f.b.WriteString("...")
					f.formatExpr(x.Base, precLowest)
					return
				}
				fld := x.Fields[i-nb]
				f.b.WriteString(fld.Name)
				f.b.WriteString(": ")
				f.formatExpr(fld.Value, precLowest)
			}, "}")
			break
		}
		f.b.WriteString(" { ")
		if x.Base != nil {
			f.b.WriteString("...")
			f.formatExpr(x.Base, precLowest)
			if len(x.Fields) > 0 {
				f.b.WriteString(", ")
			}
		}
		for i, fld := range x.Fields {
			if i > 0 {
				f.b.WriteString(", ")
			}
			f.b.WriteString(fld.Name)
			f.b.WriteString(": ")
			next := 0
			if i+1 < len(x.Fields) {
				next = x.Fields[i+1].NamePos.Line
			}
			f.formatBefore(next, func() { f.formatExpr(fld.Value, precLowest) })
		}
		f.b.WriteString(" }")
	case *ast.MapLit:
		f.b.WriteString("Map {")
		for i, ent := range x.Entries {
			if i > 0 {
				f.b.WriteByte(',')
			}
			f.b.WriteByte(' ')
			f.formatExpr(ent.Key, precLowest)
			f.b.WriteString(": ")
			f.formatExpr(ent.Value, precLowest)
		}
		f.b.WriteString(" }")
	case *ast.TupleLit:
		f.b.WriteByte('(')
		for i, e := range x.Elems {
			if i > 0 {
				f.b.WriteString(", ")
			}
			f.formatBefore(nextLine(x.Elems, i), func() { f.formatExpr(e, precLowest) })
		}
		f.b.WriteByte(')')
	case *ast.FieldAccess:
		f.formatExpr(x.Target, precPrimary)
		f.b.WriteByte('.')
		f.b.WriteString(x.Field)
	case *ast.Lambda:
		needsParens := parentPrec > precAssign
		if needsParens {
			f.b.WriteByte('(')
		}
		if x.Once {
			f.b.WriteString("once ")
		}
		f.b.WriteByte('(')
		for i, p := range x.Params {
			if i > 0 {
				f.b.WriteString(", ")
			}
			if p.Own {
				f.b.WriteString("own ")
			}
			if p.Pattern != nil {
				f.formatParamPattern(p)
			} else {
				f.b.WriteString(writtenName(p.Name))
			}
			f.b.WriteString(": ")
			f.b.WriteString(formatType(p.Type))
		}
		f.b.WriteByte(')')
		if !x.ReturnUnannotated && x.ReturnType != nil {
			f.b.WriteString(": ")
			f.b.WriteString(ast.OwnedResultPrefix(x.ReturnType, x.ReturnOwn))
			f.b.WriteString(arrowReturnType(x.ReturnType))
		}
		f.b.WriteString(" => ")
		if ret, _, ok := arrowReturn(x); ok && !f.holdsComment(x.Body) {
			f.formatExpr(ret.Value, precLowest)
		} else {
			f.formatArrowBody(x)
		}
		if needsParens {
			f.b.WriteByte(')')
		}
	case *ast.BlockExpr:
		open := x.P
		if x.Unsafe {
			f.b.WriteString("unsafe ")
			open = x.Brace
		}
		f.formatValueBody(open, x.Stmts, x.Tail)
	}
}

// formatMatchExpr writes one arm group on each line when the arms were
// written on lines after the brace that opens them, or when an arm group
// does not fit on one line.
func (f *formatter) formatMatchExpr(x *ast.MatchExpr) {
	f.b.WriteString("match ")
	f.formatHeaderExpr(x.Tag)
	f.b.WriteString(" {")
	end := f.closes[x.ArmsOpen]
	defer func(restore func()) {
		restore()
		f.endLine = end
	}(f.limitTo(end))
	var groups []int
	for i, arm := range x.Arms {
		if i == 0 || !arm.AltCont {
			groups = append(groups, i)
		}
	}
	if n := len(groups); n > 0 && (f.keepListLines(x.ArmsOpen.Line, x.Arms[groups[n-1]].P.Line) || f.armsSpanLines(x.Arms, groups)) {
		f.writeArmLines(x.Arms, groups)
		return
	}
	f.b.WriteByte(' ')
	for g, i := range groups {
		if g > 0 {
			f.b.WriteString(", ")
		}
		f.formatBefore(armLine(x.Arms, groups, g+1), func() { f.formatExprArmGroup(x.Arms, i) })
	}
	f.b.WriteString(" }")
}

// armLine is the line of arm group g, or 0 when there is none.
func armLine(arms []*ast.MatchExprArm, groups []int, g int) int {
	if g < len(groups) {
		return arms[groups[g]].P.Line
	}
	return 0
}

func (f *formatter) armsSpanLines(arms []*ast.MatchExprArm, groups []int) bool {
	if f.trial {
		return false
	}
	saved, ci := f.b, f.ci
	defer func() { f.b, f.ci, f.trial = saved, ci, false }()
	f.trial = true
	for g, i := range groups {
		f.b = strings.Builder{}
		f.formatBefore(armLine(arms, groups, g+1), func() { f.formatExprArmGroup(arms, i) })
		if strings.Contains(f.b.String(), "\n") {
			return true
		}
	}
	return false
}

// writeArmLines keeps arm groups written on one source line together, but an
// arm group that spans lines ends its line.
func (f *formatter) writeArmLines(arms []*ast.MatchExprArm, groups []int) {
	f.b.WriteByte('\n')
	f.depth++
	for g := 0; g < len(groups); {
		ln := arms[groups[g]].P.Line
		f.drainLeading(ln, f.depth)
		f.indent(f.depth)
		spans := false
		h := g
		for ; h < len(groups) && (h == g || arms[groups[h]].P.Line == ln && !spans); h++ {
			if h > g {
				f.b.WriteString(", ")
			}
			start := f.b.Len()
			f.formatBefore(armLine(arms, groups, h+1), func() { f.formatExprArmGroup(arms, groups[h]) })
			spans = strings.Contains(f.b.String()[start:], "\n")
		}
		f.b.WriteByte(',')
		f.formatBefore(armLine(arms, groups, h), func() { f.emitAfter(ln) })
		f.b.WriteByte('\n')
		g = h
	}
	f.depth--
	f.indent(f.depth)
	f.b.WriteByte('}')
}

// formatExprArmGroup writes arm i and the or-pattern arms that follow it.
func (f *formatter) formatExprArmGroup(arms []*ast.MatchExprArm, i int) {
	arm := arms[i]
	f.formatExprArmPattern(arm)
	for j := i + 1; j < len(arms) && arms[j].AltCont; j++ {
		f.b.WriteString(" | ")
		f.formatExprArmPattern(arms[j])
	}
	if arm.Guard != nil {
		f.b.WriteString(" when ")
		f.formatExpr(arm.Guard, precLowest)
	}
	f.b.WriteString(" => ")
	f.formatArmBody(arm.Body, arm.BodyOpen)
}

func writtenName(name string) string {
	if strings.HasPrefix(name, "__discard_") {
		return "_"
	}
	return name
}

func desugarPreludeLen(params []ast.Param, body *ast.Block) (n int, ok bool) {
	holders := map[string]bool{}
	for _, p := range params {
		if p.Pattern != nil {
			holders[p.Name] = true
		}
	}
	if len(holders) == 0 || body == nil {
		return 0, len(holders) == 0
	}
	for n < len(body.Stmts) && len(holders) > 0 {
		d, isD := body.Stmts[n].(*ast.Destructure)
		if !isD {
			break
		}
		id, isID := d.Init.(*ast.Ident)
		if !isID || !holders[id.Name] {
			break
		}
		delete(holders, id.Name)
		n++
	}
	return n, len(holders) == 0
}

func arrowReturn(x *ast.Lambda) (ret *ast.Return, prelude int, ok bool) {
	if x.Body == nil {
		return nil, 0, false
	}
	n, okPrelude := desugarPreludeLen(x.Params, x.Body)
	if !okPrelude || n != len(x.Body.Stmts)-1 {
		return nil, 0, false
	}
	r, isR := x.Body.Stmts[n].(*ast.Return)
	if !isR || r.Value == nil {
		return nil, 0, false
	}
	return r, n, true
}

func (f *formatter) formatArrowBody(x *ast.Lambda) {
	stmts := x.Body
	if n, ok := desugarPreludeLen(x.Params, x.Body); ok && n > 0 && x.Body != nil {
		stmts = &ast.Block{Stmts: x.Body.Stmts[n:]}
	}
	if stmts != nil && len(stmts.Stmts) == 1 && isSingleLineStmt(stmts.Stmts[0]) && !f.holdsComment(x.Body) {
		f.b.WriteString("{ ")
		f.formatStmt(stmts.Stmts[0], f.depth)
		f.b.WriteString(" }")
		return
	}
	f.formatFuncBody(stmts, f.depth, true)
}

func (f *formatter) formatParamPattern(p ast.Param) {
	at := ""
	if !strings.HasPrefix(p.Name, "__ptuple_") {
		at = p.Name
	}
	f.formatDestructurePattern(p.Pattern, at)
}

func (f *formatter) formatDestructurePattern(x *ast.Destructure, at string) {
	if at == "" {
		at = x.AtName
	}
	if at != "" {
		f.b.WriteString(writtenName(at))
		f.b.WriteString(" @ ")
	}
	if x.Fields != nil {
		f.b.WriteString(writtenName(x.StructName))
		f.b.WriteString(" { ")
		for i, n := range x.Names {
			if i > 0 {
				f.b.WriteString(", ")
			}
			field := n
			if i < len(x.Fields) {
				field = x.Fields[i]
			}
			if field == n {
				f.b.WriteString(writtenName(n))
				continue
			}
			f.b.WriteString(writtenName(field))
			f.b.WriteString(": ")
			f.b.WriteString(writtenName(n))
		}
		if x.RestWritten {
			if len(x.Names) > 0 {
				f.b.WriteString(", ")
			}
			f.b.WriteString("..")
		}
		f.b.WriteString(" }")
		return
	}
	f.b.WriteByte('(')
	for i, n := range x.Names {
		if i > 0 {
			f.b.WriteString(", ")
		}
		if i < len(x.Nested) && x.Nested[i] != nil {
			f.formatDestructurePattern(x.Nested[i], "")
			continue
		}
		f.b.WriteString(writtenName(n))
	}
	f.b.WriteByte(')')
}

func (f *formatter) writeTypeArgs(args []ast.Type) {
	if len(args) == 0 {
		return
	}
	f.b.WriteByte('[')
	for i, a := range args {
		if i > 0 {
			f.b.WriteString(", ")
		}
		f.b.WriteString(formatType(a))
	}
	f.b.WriteByte(']')
}

func (f *formatter) writeCallTypeArgs(c *ast.Call) {
	if c.TypeArgsWritten {
		f.writeTypeArgs(c.TypeArgs)
	}
}

func arrowReturnType(t ast.Type) string {
	if _, isFn := t.(*ast.FuncType); isFn {
		return "(" + formatType(t) + ")"
	}
	return formatType(t)
}

func formatType(t ast.Type) string {
	switch x := t.(type) {
	case ast.NumberType:
		if x.Spelling != "" {
			return x.Spelling
		}
		return x.String()
	case ast.BoolType:
		return "bool"
	case ast.VoidType:
		return "()"
	case ast.StringType:
		return "string"
	case ast.CharType:
		return "char"
	case ast.StrType:
		return "str"
	case ast.FloatType:
		if x.Spelling != "" {
			return x.Spelling
		}
		return x.String()
	case ast.LanesType:
		return x.String()
	case ast.ConstArg:
		if x.Raw != "" {
			return x.Raw
		}
		return x.String()
	case ast.StructType:
		return x.Name
	case ast.EnumType:
		if len(x.Args) == 0 {
			return x.Name
		}
		out := x.Name + "["
		for i, a := range x.Args {
			if i > 0 {
				out += ", "
			}
			out += formatType(a)
		}
		return out + "]"
	case ast.ParamType:
		return x.Name
	case ast.ArrayType:
		if _, isFn := x.Elem.(*ast.FuncType); isFn {
			return "(" + formatType(x.Elem) + ")[]"
		}
		return formatType(x.Elem) + "[]"
	case ast.SliceType:
		return "[" + formatType(x.Elem) + "]"
	case ast.StreamType:
		return "Stream[" + formatType(x.Elem) + "]"
	case ast.TupleType:
		out := "("
		for i, e := range x.Elems {
			if i > 0 {
				out += ", "
			}
			out += formatType(e)
		}
		return out + ")"
	case *ast.FuncType:
		out := "("
		if x.Once {
			out = "once ("
		}
		for i, p := range x.Params {
			if i > 0 {
				out += ", "
			}
			if x.OwnAt(i) {
				out += "own "
			}
			if i < len(x.ParamNames) && x.ParamNames[i] != "" {
				out += x.ParamNames[i] + ": "
			}
			out += formatType(p)
		}
		out += ") => " + ast.OwnedResultPrefix(x.Result, x.ResultOwn)
		return out + formatType(x.Result)
	case ast.SelfType:
		return "Self"
	case ast.ProjType:
		return formatType(x.Base) + "::" + x.Name
	case ast.DynTraitType:
		if x.Written != nil {
			return x.Written.String()
		}
		return x.String()
	case ast.HandleType:
		if x.Borrowed {
			return "borrow " + x.Resource
		}
		return "own " + x.Resource
	}
	return ""
}

func (f *formatter) writeCallArg(x *ast.Call, i int, a ast.Expr) {
	if i < len(x.ArgNames) && x.ArgNames[i] != "" {
		f.b.WriteString(x.ArgNames[i])
		f.b.WriteString(" = ")
	}
	f.formatExpr(a, precLowest)
}

// variantQualifier is the qualifier of a variant pattern as source. The loader
// puts the path of an imported module there. A merged program has no module
// with that name, so the variant prints bare.
func variantQualifier(module string) string {
	if strings.ContainsAny(module, "/\\:") {
		return ""
	}
	return module
}

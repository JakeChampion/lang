// Command debugcensus counts the source lines and the variables that a
// debugger cannot reach in an ELF image that was built with -g.
//
// A line counts when a statement starts on it, in a function that has code in
// the image. A debugger reaches it when the line table has a row for it that
// is a statement.
//
// A variable counts once for each such line in its scope: a parameter, a
// `let`, or a name that a pattern binds. A debugger reads it there when it has
// a location at one of the rows of the line.
package main

import (
	"debug/dwarf"
	"debug/elf"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func main() {
	list := flag.Bool("list", false, "name each line and each variable that a debugger cannot reach")
	flag.Parse()
	if flag.NArg() != 3 {
		fmt.Fprintln(os.Stderr, "usage: debugcensus [-list] METRIC-PREFIX IMAGE SOURCE-DIR")
		os.Exit(2)
	}
	var detail io.Writer = io.Discard
	if *list {
		detail = os.Stderr
	}
	c, err := censusOf(flag.Arg(1), flag.Arg(2), detail)
	if err != nil {
		fmt.Fprintln(os.Stderr, "debugcensus:", err)
		os.Exit(1)
	}
	prefix := flag.Arg(0)
	fmt.Fprintf(os.Stderr, "%s: a debugger reaches %d of %d lines and reads %d of %d variables\n",
		prefix, c.lines-c.linesMissing, c.lines, c.vars-c.varsMissing, c.vars)
	fmt.Printf("%s/lines.missing\t%d\n", prefix, share(c.linesMissing, c.lines))
	fmt.Printf("%s/variables.missing\t%d\n", prefix, share(c.varsMissing, c.vars))
}

// share is n of total, in parts of 10,000, rounded up.
func share(n, total int) int {
	return (n*10000 + total - 1) / total
}

type census struct{ lines, linesMissing, vars, varsMissing int }

// A statement is the first line of one, with the names in its scope.
type statement struct {
	line  int
	scope []string
}

func censusOf(image, sourceDir string, detail io.Writer) (census, error) {
	var c census
	img, err := readImage(image)
	if err != nil {
		return c, err
	}
	dir, err := filepath.Abs(sourceDir)
	if err != nil {
		return c, err
	}
	var files []string
	for name := range img.rows {
		if strings.HasPrefix(name, dir+string(filepath.Separator)) && strings.HasSuffix(name, ".fern") {
			files = append(files, name)
		}
	}
	sort.Strings(files)
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			return c, err
		}
		prog, err := parser.Parse(string(src))
		if err != nil {
			return c, fmt.Errorf("%s: %w", name, err)
		}
		for _, fn := range prog.Funcs {
			c.add(img, name, fn, detail)
		}
	}
	if c.lines == 0 || c.vars == 0 {
		return c, fmt.Errorf("%s has no statement and variable of a source in %s", image, dir)
	}
	return c, nil
}

func (c *census) add(img *image, file string, fn *ast.FuncDecl, detail io.Writer) {
	if fn.Body == nil || !img.hasCode(file, fn.P.Line, fn.Body.End.Line) {
		return
	}
	type use struct {
		line int
		name string
	}
	lines, uses := map[int]bool{}, map[use]bool{}
	for _, st := range statements(fn) {
		pcs := img.rows[file][st.line]
		if !lines[st.line] {
			lines[st.line] = true
			c.lines++
			if len(pcs) == 0 {
				c.linesMissing++
				fmt.Fprintf(detail, "%s:%d: %s: no row\n", file, st.line, fn.Name)
			}
		}
		for _, name := range st.scope {
			if uses[use{st.line, name}] {
				continue
			}
			uses[use{st.line, name}] = true
			c.vars++
			if !img.readable(name, pcs) {
				c.varsMissing++
				fmt.Fprintf(detail, "%s:%d: %s: no value for %s\n", file, st.line, fn.Name, name)
			}
		}
	}
}

// statements gives the statements of fn in their order. The parser makes some
// statements of its own, and those declare names that start with `__`.
func statements(fn *ast.FuncDecl) []statement {
	var out []statement
	var visit func(n ast.Node, scope []string)
	sequence := func(stmts []ast.Stmt, tail ast.Expr, scope []string) {
		scope = append([]string(nil), scope...)
		for _, s := range stmts {
			visit(s, scope)
			scope = with(scope, declared(s)...)
		}
		if tail != nil {
			visit(tail, scope)
		}
	}
	visit = func(root ast.Node, scope []string) {
		if s, ok := root.(ast.Stmt); ok {
			if _, block := s.(*ast.Block); !block && s.Pos().Line > 0 {
				out = append(out, statement{line: s.Pos().Line, scope: scope})
			}
		}
		ast.Walk(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Block:
				sequence(n.Stmts, nil, scope)
				return false
			case *ast.BlockExpr:
				sequence(n.Stmts, n.Tail, scope)
				return false
			case *ast.Lambda:
				return false
			case *ast.For:
				// The parser writes the step of a range loop.
				inner := scope
				if n.Init != nil {
					visit(n.Init, scope)
					inner = with(scope, declared(n.Init)...)
				}
				if n.Cond != nil {
					visit(n.Cond, inner)
				}
				visit(n.Body, inner)
				return false
			case *ast.ForEach:
				visit(n.Iter, scope)
				inner := with(scope, n.Var)
				if n.Pattern != nil {
					inner = with(inner, declared(n.Pattern)...)
				}
				visit(n.Body, inner)
				return false
			case *ast.Match:
				visit(n.Tag, scope)
				for _, arm := range n.Arms {
					visit(arm.Body, with(scope, bound(arm.ScalarBinding, arm.AtBinding, arm.Bindings, arm.TupleElems, arm.Payloads)...))
				}
				return false
			case *ast.MatchExpr:
				visit(n.Tag, scope)
				for _, arm := range n.Arms {
					visit(arm.Body, with(scope, bound(arm.ScalarBinding, arm.AtBinding, arm.Bindings, arm.TupleElems, arm.Payloads)...))
				}
				return false
			case ast.Stmt:
				if n != root {
					visit(n, scope)
					return false
				}
			}
			return true
		})
	}
	var params []string
	for _, p := range fn.Params {
		params = with(params, p.Name)
	}
	visit(fn.Body, params)
	return out
}

// with is scope and the names of more that a program can write, without
// duplicates. It does not change scope.
func with(scope []string, more ...string) []string {
	out := append([]string(nil), scope...)
	for _, name := range more {
		known := name == "" || name == "_" || strings.HasPrefix(name, "__")
		for _, have := range out {
			known = known || have == name
		}
		if !known {
			out = append(out, name)
		}
	}
	return out
}

func declared(s ast.Stmt) []string {
	switch s := s.(type) {
	case *ast.Var:
		if !s.Const {
			return []string{s.Name}
		}
	case *ast.Destructure:
		names := append([]string{s.AtName}, s.Names...)
		for _, n := range s.Nested {
			if n != nil {
				names = append(names, declared(n)...)
			}
		}
		return names
	}
	return nil
}

func bound(scalar, at string, bindings []string, elems []ast.TuplePatElem, payloads []*ast.TuplePatElem) []string {
	names := append([]string{scalar, at}, bindings...)
	for i := range elems {
		names = append(names, elementNames(&elems[i])...)
	}
	for _, p := range payloads {
		if p != nil {
			names = append(names, elementNames(p)...)
		}
	}
	return names
}

func elementNames(e *ast.TuplePatElem) []string {
	return bound(e.Name, e.AtBinding, e.VariantBindings, e.Nested, e.VariantPayloads)
}

// An image has the addresses of the statement rows of each line of each file,
// and the scopes with their variables.
type image struct {
	rows   map[string]map[int][]uint64
	scopes []scope
}

// A scope is the code of a subprogram, of an inlined call or of a block, at its
// depth in the tree. A debugger looks for a name in the block, and then in the
// scope around it, which is outer. outer is -1 for a subprogram and for an
// inlined call.
type scope struct {
	ranges [][2]uint64
	depth  int
	outer  int
	vars   map[string][][2]uint64
}

func (img *image) hasCode(file string, lo, hi int) bool {
	for line := range img.rows[file] {
		if line >= lo && line <= hi {
			return true
		}
	}
	return false
}

func (img *image) readable(name string, pcs []uint64) bool {
	for _, pc := range pcs {
		best := -1
		for i := range img.scopes {
			if in(img.scopes[i].ranges, pc) && (best < 0 || img.scopes[i].depth > img.scopes[best].depth) {
				best = i
			}
		}
		for best >= 0 && img.scopes[best].vars[name] == nil {
			best = img.scopes[best].outer
		}
		if best >= 0 && in(img.scopes[best].vars[name], pc) {
			return true
		}
	}
	return false
}

func in(ranges [][2]uint64, pc uint64) bool {
	for _, r := range ranges {
		if pc >= r[0] && pc < r[1] {
			return true
		}
	}
	return false
}

func readImage(path string) (*image, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d, err := f.DWARF()
	if err != nil {
		return nil, err
	}
	var loc []byte
	if s := f.Section(".debug_loc"); s != nil {
		if loc, err = s.Data(); err != nil {
			return nil, err
		}
	}
	img := &image{rows: map[string]map[int][]uint64{}}
	r := d.Reader()
	// stack has the index in img.scopes of each open entry, or -1.
	var stack []int
	base := uint64(0)
	for {
		e, err := r.Next()
		if err != nil {
			return nil, err
		}
		if e == nil {
			return img, nil
		}
		if e.Tag == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		index := -1
		switch e.Tag {
		case dwarf.TagCompileUnit:
			base, _ = e.Val(dwarf.AttrLowpc).(uint64)
			if err := img.addRows(d, e); err != nil {
				return nil, err
			}
		case dwarf.TagSubprogram, dwarf.TagInlinedSubroutine, dwarf.TagLexDwarfBlock:
			ranges, err := d.Ranges(e)
			if err != nil {
				return nil, err
			}
			if len(ranges) > 0 {
				outer := -1
				if e.Tag == dwarf.TagLexDwarfBlock {
					outer = stack[len(stack)-1]
				}
				index = len(img.scopes)
				img.scopes = append(img.scopes, scope{ranges: ranges, depth: len(stack), outer: outer, vars: map[string][][2]uint64{}})
			}
		case dwarf.TagFormalParameter, dwarf.TagVariable:
			name, _ := e.Val(dwarf.AttrName).(string)
			at, listed := e.Val(dwarf.AttrLocation).(int64)
			if owner := stack[len(stack)-1]; owner >= 0 && listed {
				ranges, err := locationRanges(loc, at, base, f.ByteOrder)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				own := &img.scopes[owner]
				own.vars[name] = append(own.vars[name], ranges...)
			}
		}
		if e.Children {
			stack = append(stack, index)
		}
	}
}

func (img *image) addRows(d *dwarf.Data, unit *dwarf.Entry) error {
	lr, err := d.LineReader(unit)
	if err != nil || lr == nil {
		return err
	}
	var row dwarf.LineEntry
	for {
		if err := lr.Next(&row); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if row.EndSequence || !row.IsStmt || row.File == nil {
			continue
		}
		lines := img.rows[row.File.Name]
		if lines == nil {
			lines = map[int][]uint64{}
			img.rows[row.File.Name] = lines
		}
		lines[row.Line] = append(lines[row.Line], row.Address)
	}
}

// locationRanges gives the addresses at which the DWARF 4 location list at
// `at` has a location.
func locationRanges(loc []byte, at int64, base uint64, order binary.ByteOrder) ([][2]uint64, error) {
	var out [][2]uint64
	for {
		if at < 0 || at+16 > int64(len(loc)) {
			return nil, fmt.Errorf("a location list runs past .debug_loc")
		}
		lo, hi := order.Uint64(loc[at:]), order.Uint64(loc[at+8:])
		at += 16
		if lo == 0 && hi == 0 {
			return out, nil
		}
		if lo == ^uint64(0) {
			base = hi
			continue
		}
		if at+2 > int64(len(loc)) {
			return nil, fmt.Errorf("a location list runs past .debug_loc")
		}
		n := int64(order.Uint16(loc[at:]))
		at += 2 + n
		if n > 0 && lo < hi {
			out = append(out, [2]uint64{base + lo, base + hi})
		}
	}
}

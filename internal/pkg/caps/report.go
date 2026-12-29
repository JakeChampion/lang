package caps

import (
	"fmt"
	"runtime"
	"sort"
	"strings"

	"github.com/jakechampion/lang/internal/check/effects"
	"github.com/jakechampion/lang/internal/syntax/ast"
)

type Use struct {
	Capability string
	Chain      []string
}

type Row struct {
	Package string
	Name    string
	Uses    []Use
}

func Analyze(prog *ast.Program, pkgOf func(module string) string) []Row {
	g := effects.Build(prog, func(name string) bool {
		if _, tagged := BuiltinCaps[name]; tagged {
			return true
		}
		return DirectPrivileged[name] || Ungated[name]
	}, runtime.GOOS)

	pkgRoots := map[string][]string{}
	floor := map[string]bool{}
	imports := map[string]string{}
	var pkgOrder []string
	for _, fn := range prog.Funcs {
		if ast.IsCLibrary(fn.ImportIface) {
			imports[fn.Name] = fn.ImportWITName
		}
		p := pkgOf(fn.BodyModule())
		if p == "" {
			floor[fn.Name] = true
			continue
		}
		if _, seen := pkgRoots[p]; !seen {
			pkgOrder = append(pkgOrder, p)
		}
		pkgRoots[p] = append(pkgRoots[p], fn.Name)
	}

	rows := make([]Row, 0, len(pkgOrder))
	for _, p := range pkgOrder {
		rows = append(rows, Row{Package: p, Uses: walk(pkgRoots[p], g, floor, imports)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Package < rows[j].Package })
	return rows
}

// walk follows the calls from roots. floor names the functions of no
// package, which is the standard library: a raw builtin there does not count.
// imports maps each C import to its symbol. A C import of a package is
// privileged, as the raw builtins are.
func walk(roots []string, g *effects.Graph, floor map[string]bool, imports map[string]string) []Use {
	parent := map[string]string{}
	visited := map[string]bool{}
	var queue []string
	for _, r := range roots {
		if visited[r] {
			continue
		}
		visited[r] = true
		queue = append(queue, r)
	}
	found := map[string]Use{}
	note := func(fn, c, last string) {
		if _, done := found[c]; done {
			return
		}
		var chain []string
		for at := fn; at != ""; at = parent[at] {
			chain = append([]string{at}, chain...)
		}
		found[c] = Use{Capability: c, Chain: append(chain, last)}
	}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		for _, b := range g.Builtins[fn] {
			c, tagged := BuiltinCaps[b]
			if !tagged && !floor[fn] && DirectPrivileged[b] {
				c, tagged = "privileged", true
			}
			if tagged {
				note(fn, c, b)
			}
		}
		if sym, ok := imports[fn]; ok && !floor[fn] {
			note(fn, "privileged", sym)
		}
		for _, callee := range g.Edges[fn] {
			if visited[callee] {
				continue
			}
			visited[callee] = true
			parent[callee] = fn
			queue = append(queue, callee)
		}
	}
	uses := make([]Use, 0, len(found))
	for _, u := range found {
		uses = append(uses, u)
	}
	sort.Slice(uses, func(i, j int) bool { return uses[i].Capability < uses[j].Capability })
	return uses
}

func (r Row) DisplayName() string {
	if r.Name != "" {
		return r.Name
	}
	return r.Package
}

func Format(rows []Row) string {
	var b strings.Builder
	for _, r := range rows {
		if len(r.Uses) == 0 {
			fmt.Fprintf(&b, "%s  -\n", r.DisplayName())
			continue
		}
		names := make([]string, len(r.Uses))
		for i, u := range r.Uses {
			names[i] = u.Capability
		}
		fmt.Fprintf(&b, "%s  %s  (example: %s)\n", r.DisplayName(), strings.Join(names, ","), strings.Join(r.Uses[0].Chain, " → "))
	}
	return b.String()
}

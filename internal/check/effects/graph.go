package effects

import (
	"sort"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

type Graph struct {
	Order            []string
	Funcs            map[string]*ast.FuncDecl
	Edges            map[string][]string
	Builtins         map[string][]string
	Indirect         map[string]bool
	Escaping         map[string]bool
	EscapingBuiltins []string
}

// Build makes the call graph of prog. With os, which is a value of target_os,
// the graph leaves out each `if` branch that this value never takes. With an
// empty os, it has all the branches.
func Build(prog *ast.Program, isBuiltin func(name string) bool, os string) *Graph {
	g := &Graph{
		Funcs:    make(map[string]*ast.FuncDecl, len(prog.Funcs)),
		Edges:    map[string][]string{},
		Builtins: map[string][]string{},
		Indirect: map[string]bool{},
		Escaping: map[string]bool{},
	}
	bySimple := map[string][]string{}
	for _, fn := range prog.Funcs {
		g.Order = append(g.Order, fn.Name)
		g.Funcs[fn.Name] = fn
		if fn.MethodSimpleName != "" {
			bySimple[fn.MethodSimpleName] = append(bySimple[fn.MethodSimpleName], fn.Name)
		}
	}

	escBuiltins := map[string]bool{}
	for _, fn := range prog.Funcs {
		if fn.Body == nil {
			continue
		}
		name := fn.Name
		seenEdge := map[string]bool{}
		seenBuiltin := map[string]bool{}
		addEdge := func(callee string) {
			if callee == name || seenEdge[callee] {
				return
			}
			seenEdge[callee] = true
			g.Edges[name] = append(g.Edges[name], callee)
		}
		applied := map[ast.Node]bool{}
		calleeIdent := map[ast.Node]bool{}
		locals := map[string]bool{}
		walkTaken(fn.Body, os, func(n ast.Node) bool {
			if d, ok := n.(*ast.FuncDecl); ok && d.IsLocal {
				locals[d.Name] = true
			}
			return true
		})
		walkTaken(fn.Body, os, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Call:
				switch callee := x.Callee.(type) {
				case *ast.Ident:
					calleeIdent[callee] = true
					switch {
					case locals[callee.Name]:
					case callee.Local:
						g.Indirect[name] = true
					case g.Funcs[callee.Name] != nil:
						addEdge(callee.Name)
					case isBuiltin(callee.Name):
						if !seenBuiltin[callee.Name] {
							seenBuiltin[callee.Name] = true
							g.Builtins[name] = append(g.Builtins[name], callee.Name)
						}
					default:
						g.Indirect[name] = true
					}
				case *ast.FieldAccess:
					if x.DynTrait != "" {
						for _, m := range bySimple[callee.Field] {
							addEdge(m)
						}
					} else {
						g.Indirect[name] = true
					}
				case *ast.Lambda:
					applied[callee] = true
				default:
					g.Indirect[name] = true
				}
			case *ast.Ident:
				if calleeIdent[x] || x.Local {
					return true
				}
				if _, isFn := g.Funcs[x.Name]; isFn {
					addEdge(x.Name)
					g.Escaping[x.Name] = true
				}
			}
			return true
		})
		walkTaken(fn.Body, os, func(n ast.Node) bool {
			lam, ok := n.(*ast.Lambda)
			if !ok || applied[lam] || lam.Body == nil {
				return true
			}
			walkTaken(lam.Body, os, func(m ast.Node) bool {
				switch y := m.(type) {
				case *ast.Call:
					if id, ok := y.Callee.(*ast.Ident); ok && !id.Local {
						if g.Funcs[id.Name] != nil {
							g.Escaping[id.Name] = true
						} else if isBuiltin(id.Name) {
							escBuiltins[id.Name] = true
						}
					}
				case *ast.Ident:
					if _, isFn := g.Funcs[y.Name]; isFn && !y.Local {
						g.Escaping[y.Name] = true
					}
				}
				return true
			})
			return true
		})
	}
	for b := range escBuiltins {
		g.EscapingBuiltins = append(g.EscapingBuiltins, b)
	}
	sort.Strings(g.EscapingBuiltins)
	return g
}

// walkTaken is ast.Walk without the `if` branches that os never takes.
func walkTaken(root ast.Node, os string, fn func(ast.Node) bool) {
	ast.Walk(root, func(n ast.Node) bool {
		branch, ok := n.(*ast.If)
		if !ok || os == "" {
			return fn(n)
		}
		taken, known := onTarget(branch.Cond, os)
		if !known {
			return fn(n)
		}
		live := branch.Then
		if !taken {
			live = branch.Else
		}
		if fn(n) && live != nil {
			walkTaken(live, os, fn)
		}
		return false
	})
}

// onTarget gives the value of cond when only target_os decides it.
func onTarget(cond ast.Expr, os string) (value, known bool) {
	switch x := cond.(type) {
	case *ast.Unary:
		v, ok := onTarget(x.Operand, os)
		return !v, ok && x.Op == "!"
	case *ast.Binary:
		switch x.Op {
		case "==", "!=":
			name, ok := x.Right.(*ast.StringLit)
			call, isCall := x.Left.(*ast.Call)
			if !ok || !isCall || len(call.Args) != 0 {
				return false, false
			}
			if id, ok := call.Callee.(*ast.Ident); !ok || id.Name != "target_os" || id.Local {
				return false, false
			}
			return (name.Value == os) == (x.Op == "=="), true
		case "&&", "||":
			l, okL := onTarget(x.Left, os)
			r, okR := onTarget(x.Right, os)
			decides := x.Op == "||"
			if okL && l == decides || okR && r == decides {
				return decides, true
			}
			return !decides, okL && okR
		}
	}
	return false, false
}

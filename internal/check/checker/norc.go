package checker

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/atomics"
)

// noRCIntrinsics are the intrinsics that a @norc function may call. Each takes
// and returns scalars and touches no heap box. compiler/norc.fern's
// intrinsics() holds the same set.
var noRCIntrinsics = map[string]bool{
	"__load_u8": true, "__load_i32": true, "__load_i64": true, "__load_ptr": true,
	"__store_u8": true, "__store_i32": true, "__store_i64": true, "__store_ptr": true,
	"__mmio_load8": true, "__mmio_load16": true, "__mmio_load32": true, "__mmio_load64": true,
	"__mmio_store8": true, "__mmio_store16": true, "__mmio_store32": true, "__mmio_store64": true,
	"__mem_load8": true, "__mem_load16": true, "__mem_load32": true, "__mem_load64": true,
	"__mem_store8": true, "__mem_store16": true, "__mem_store32": true, "__mem_store64": true,
	"__fence": true, "__wfi": true, "__hvc": true, "__smc": true, "__boot_info": true, "__sysreg_read": true, "__sysreg_write": true,
	"__cache_clean": true, "__cache_flush": true, "__cache_sync_code": true, "__tlb_flush": true,
	"__atomic_add": true, "__atomic_and": true, "__atomic_cas": true, "__atomic_fence": true, "__atomic_load": true, "__atomic_or": true, "__atomic_store": true, "__atomic_swap": true, "__secondary_entry": true, "__user_run": true, "__tlb_flush_all": true, "__breakpoint": true,
	"__irq_mask": true, "__irq_unmask": true, "__irq_wait": true, "__irq_pending": true,
	"__port_in8": true, "__port_in16": true, "__port_in32": true, "__port_out8": true, "__port_out16": true, "__port_out32": true,
	"__clz32": true, "__clz64": true, "__ctz32": true, "__ctz64": true,
	"__popcount32": true, "__popcount64": true, "__mulhi_u64": true,
	"f32_bits": true, "f32_from_bits": true, "f64_bits": true, "f64_from_bits": true,
	"__abs_f64": true, "__sqrt_f64": true, "__floor_f64": true, "__ceil_f64": true, "__round_f64": true, "__trunc_f64": true,
	"__fma_f64": true, "__fma_f32": true,
}

// noRCScalars are the scalar types. is_scalar_type_name in
// compiler/typeinfo.fern holds the same set.
var noRCScalars = map[string]bool{
	"i16": true, "i32": true, "i64": true, "u8": true, "u16": true, "u32": true, "u64": true,
	"usize": true, "f32": true, "f64": true, "bool": true, "char": true,
}

// noRCMaxResults is the most scalars that a function returns in registers.
const noRCMaxResults = 4

// noRCScalarTuple is true for a tuple of two to four scalars.
// compiler/norc.fern's scalar_tuple() holds the same rule.
func noRCScalarTuple(t ast.Type) bool {
	tt, ok := t.(ast.TupleType)
	if !ok || len(tt.Elems) < 2 || len(tt.Elems) > noRCMaxResults {
		return false
	}
	for _, e := range tt.Elems {
		if !noRCScalar(e) {
			return false
		}
	}
	return true
}

func noRCScalar(t ast.Type) bool {
	return t != nil && noRCScalars[t.String()]
}

// noRCWords has the name of each struct that is one integer: it has one field,
// and a value of it is the value of that field. Such a struct has no heap box,
// so the rule reads it as a scalar. compiler/norc.fern's word_structs() holds
// the same rule.
func (c *checker) noRCWords(prog *ast.Program) map[string]bool {
	words := map[string]bool{}
	for _, sd := range prog.Structs {
		if len(sd.Fields) != 1 || sd.Secret || len(sd.TypeParams) > 0 || sd.Generic != "" || c.hasDropImpl(sd.Name) {
			continue
		}
		switch sd.Fields[0].Type.String() {
		case "i32", "u32", "i64", "u64", "usize":
			words[sd.Name] = true
		}
	}
	return words
}

func (c *checker) noRCWord(t ast.Type) bool {
	return noRCScalar(t) || t != nil && c.noRCWordStructs[t.String()]
}

const (
	noRCForText = "may not use a `for` loop that iterates a value; use a range or `while`"
	noRCArmText = "may not use a `match` arm that is not a literal or `_`"
)

// noRCMethodKey is the key of a method of a scalar, or "" for each other
// function. The receiver is the first parameter of a method that the checker
// registered.
func (c *checker) noRCMethodKey(fn *ast.FuncDecl) string {
	if !strings.HasPrefix(fn.Name, "__method_") || len(fn.Params) == 0 || !c.noRCWord(fn.Params[0].Type) {
		return ""
	}
	return fn.Params[0].Type.String() + "." + fn.MethodSimpleName
}

// noRCMethods are the methods of a scalar that a @norc function may call.
// Two modules can give one scalar a method with one name, so a key with a
// declaration that has no mark is not in the result. compiler/norc.fern's
// scalar_methods() holds the same rule.
func (c *checker) noRCMethods(prog *ast.Program) map[string]bool {
	methods := map[string]bool{}
	for _, fn := range prog.Funcs {
		if key := c.noRCMethodKey(fn); key != "" {
			if known, ok := methods[key]; !ok || known {
				methods[key] = fn.NoRC
			}
		}
	}
	return methods
}

// interruptSlots are the named slots that a handler can take: the arm64 vector
// table and the x86-64 exceptions. A number from 32 to 255 names an x86-64
// external interrupt. compiler/norc.fern's arm64_slots() and x86_vector() hold
// the same sets (TestNoRCListsMatchSelfHost).
var interruptSlots = map[string]bool{
	"sync": true, "irq": true, "fiq": true, "serror": true,
	"de": true, "db": true, "nmi": true, "bp": true, "of": true, "br": true, "ud": true, "nm": true, "df": true,
	"ts": true, "np": true, "ss": true, "gp": true, "pf": true, "mf": true, "ac": true, "mc": true, "xm": true, "ve": true, "cp": true,
}

func interruptSlot(slot string) bool {
	if interruptSlots[slot] {
		return true
	}
	n, err := strconv.Atoi(slot)
	return err == nil && n >= 32 && n <= 255 && strconv.Itoa(n) == slot
}

// checkInterruptFunctions reports E103: a handler takes no parameters and
// returns void, names a slot, and takes a slot that no other handler takes.
func (c *checker) checkInterruptFunctions(prog *ast.Program) {
	seen := map[string]bool{}
	for _, fn := range prog.Funcs {
		if fn.Interrupt == "" {
			continue
		}
		what := fmt.Sprintf("`@interrupt` function %q", fn.Name)
		if !interruptSlot(fn.Interrupt) {
			c.errfCode(fn.P, "E103", "%s names the slot %q, which is no slot of an arm64 vector table or an x86-64 IDT", what, fn.Interrupt)
		} else if seen[fn.Interrupt] {
			c.errfCode(fn.P, "E103", "%s takes the slot %q, which another handler already takes", what, fn.Interrupt)
		}
		seen[fn.Interrupt] = true
		if _, void := fn.ReturnType.(ast.VoidType); len(fn.Params) > 0 || (fn.ReturnType != nil && !void) {
			c.errfCode(fn.P, "E103", "%s must take no parameters and return ()", what)
		}
	}
}

// checkEarlyFunctions reports E104: the @early hook takes no parameters and
// returns void, and a program has at most one. compiler/norc.fern also
// refuses it on a target with no reset entry.
func (c *checker) checkEarlyFunctions(prog *ast.Program) {
	first := ""
	for _, fn := range prog.Funcs {
		if !fn.Early {
			continue
		}
		what := fmt.Sprintf("`@early` function %q", fn.Name)
		if first != "" {
			c.errfCode(fn.P, "E104", "%s is a second hook: %q is the first, and the reset entry calls one", what, first)
		} else {
			first = fn.Name
		}
		if _, void := fn.ReturnType.(ast.VoidType); len(fn.Params) > 0 || (fn.ReturnType != nil && !void) {
			c.errfCode(fn.P, "E104", "%s must take no parameters and return ()", what)
		}
	}
}

// checkSecondaryFunctions reports E105: the @secondary entry takes one usize,
// the context id, and returns void, and a program has at most one.
// compiler/norc.fern also refuses it on a target other than arm64-kernel.
func (c *checker) checkSecondaryFunctions(prog *ast.Program) {
	first := ""
	for _, fn := range prog.Funcs {
		if !fn.Secondary {
			continue
		}
		what := fmt.Sprintf("`@secondary` function %q", fn.Name)
		if first != "" {
			c.errfCode(fn.P, "E105", "%s is a second entry: %q is the first, and the secondary entry calls one", what, first)
		} else {
			first = fn.Name
		}
		_, void := fn.ReturnType.(ast.VoidType)
		usize := false
		if len(fn.Params) == 1 {
			n, ok := fn.Params[0].Type.(ast.NumberType)
			usize = ok && n.Width == ast.WidthPtr && !n.Signed
		}
		if !usize || (fn.ReturnType != nil && !void) {
			c.errfCode(fn.P, "E105", "%s must take one usize, the context id, and return ()", what)
		}
	}
}

// checkNoRCFunctions reports E102 in each @norc function: a value that is not
// a scalar, or a call to a function that is not @norc. Such a function
// allocates nothing and does no RC operation.
func (c *checker) checkNoRCFunctions(prog *ast.Program) {
	c.noRCWordStructs = c.noRCWords(prog)
	callable := map[string]bool{}
	for k := range noRCIntrinsics {
		callable[k] = true
	}
	tuples := map[string]bool{}
	any := false
	for _, fn := range prog.Funcs {
		if fn.NoRC {
			callable[fn.Name] = true
			if noRCScalarTuple(fn.ReturnType) {
				tuples[c.noRCKey(fn)] = true
			}
			any = true
		}
		if directCImport(fn) || fn.ScalarLayout {
			callable[fn.Name] = true
		}
	}
	if !any {
		return
	}
	methods := c.noRCMethods(prog)
	var fns []*ast.FuncDecl
	calls := map[string][]string{}
	for _, fn := range prog.Funcs {
		if fn.NoRC {
			fns = append(fns, fn)
			calls[c.noRCKey(fn)] = c.checkNoRC(fn, callable, methods, tuples)
		}
	}
	c.checkInterruptRecursion(fns, calls)
}

// noRCKey names fn in the calls that checkNoRC returns.
func (c *checker) noRCKey(fn *ast.FuncDecl) string {
	if key := c.noRCMethodKey(fn); key != "" {
		return key
	}
	return fn.Name
}

// checkInterruptRecursion reports E103: a handler that reaches a recursion has
// no bound for the stack that it takes from the code that it interrupts. The
// report names the first function of the recursion in the order of the source.
func (c *checker) checkInterruptRecursion(fns []*ast.FuncDecl, calls map[string][]string) {
	reached := func(from string) map[string]bool {
		out := map[string]bool{}
		next := slices.Clone(calls[from])
		for len(next) > 0 {
			key := next[0]
			next = next[1:]
			if !out[key] {
				out[key] = true
				next = append(next, calls[key]...)
			}
		}
		return out
	}
	for _, handler := range fns {
		if handler.Interrupt == "" {
			continue
		}
		from := reached(c.noRCKey(handler))
		from[c.noRCKey(handler)] = true
		var first *ast.FuncDecl
		for _, fn := range fns {
			key := c.noRCKey(fn)
			if from[key] && reached(key)[key] && (first == nil || fn.P.Line < first.P.Line || fn.P.Line == first.P.Line && fn.P.Col < first.P.Col) {
				first = fn
			}
		}
		if first != nil {
			c.errfCode(handler.P, "E103", "`@interrupt` function %q reaches %q, which can call itself again before it returns, so the handler has no bound for its stack", handler.Name, noRCName(first))
		}
	}
}

func noRCName(fn *ast.FuncDecl) string {
	if fn.MethodSimpleName != "" {
		return fn.MethodSimpleName
	}
	return fn.Name
}

// directCImport reports an import from a C library that passes at most six
// integers and returns a scalar or nothing. compiler/norc.fern's
// direct_c_import() holds the same rule.
func directCImport(fn *ast.FuncDecl) bool {
	if !ast.IsCLibrary(fn.ImportIface) || len(fn.Params) > 6 {
		return false
	}
	for _, p := range fn.Params {
		if !noRCScalar(p.Type) || p.Type.String() == "f32" || p.Type.String() == "f64" {
			return false
		}
	}
	return fn.ReturnType == nil || fn.ReturnType.String() == "()" || noRCScalar(fn.ReturnType)
}

// noRCCalled is the key of the function that call calls, and its name in the
// source.
func noRCCalled(call *ast.Call) (string, string) {
	if site := call.Method; site != nil && site.Receiver != nil {
		return site.Receiver.String() + "." + site.Field, site.Field
	}
	if id, ok := call.Callee.(*ast.Ident); ok && call.Method == nil && !id.Local {
		return id.Name, id.Name
	}
	return "", ""
}

// checkNoRC checks fn and returns the key of each function that it calls.
func (c *checker) checkNoRC(fn *ast.FuncDecl, callable, methods, tuples map[string]bool) []string {
	var calls []string
	attr := "norc"
	if fn.Interrupt != "" {
		attr = "interrupt"
	} else if fn.Early {
		attr = "early"
	} else if fn.Secondary {
		attr = "secondary"
	}
	name := noRCName(fn)
	bad := func(p ast.Position, format string, args ...any) {
		c.errfCode(p, "E102", "`@%s` function %q %s", attr, name, fmt.Sprintf(format, args...))
	}
	method := fn.Receiver != nil || fn.MethodRecv != ""
	if len(fn.TypeParams) > 0 || method && c.noRCMethodKey(fn) == "" {
		bad(fn.P, "must be a plain function or a method of a scalar, and not generic")
		return nil
	}
	for _, p := range fn.Params {
		if !c.noRCWord(p.Type) {
			bad(p.NamePos, "takes %q of type %s, which is not a scalar", p.Name, p.Type)
		}
	}
	if fn.ReturnType != nil && fn.ReturnType.String() != "()" && !c.noRCWord(fn.ReturnType) && !noRCScalarTuple(fn.ReturnType) {
		bad(fn.P, "returns %s, which is not a scalar or a tuple of two to four scalars", fn.ReturnType)
	}
	if fn.Body == nil {
		return nil
	}
	// apart holds each call whose results are taken apart, passed on or
	// dropped, so no tuple is made. returned holds each tuple that a return
	// gives in registers.
	apart := map[ast.Expr]bool{}
	returned := map[ast.Expr]bool{}
	var visit func(ast.Node) bool
	visit = func(n ast.Node) bool {
		if call, ok := n.(*ast.Call); ok && !apart[call] {
			if key, name := noRCCalled(call); tuples[key] {
				bad(call.P, "must take the results of %q apart at once, as in `let (a, b) = f();`", name)
			}
		}
		switch x := n.(type) {
		case *ast.Destructure:
			apart[x.Init] = x.AtName == ""
		case *ast.ExprStmt:
			apart[x.Expr] = true
		case *ast.Return:
			apart[x.Value] = true
			returned[x.Value] = true
		case *ast.Var:
			if x.WasAnnotated && !c.noRCWord(x.Type) {
				bad(x.P, "declares %q of type %s, which is not a scalar", x.Name, x.Type)
			}
		case *ast.Block:
			// A `for` over a range is a counter and a compare. Each other `for`
			// iterates a value.
			if x.Sugar != nil && x.Sugar.RangeHigh == nil {
				bad(x.P, noRCForText)
				return false
			}
		case *ast.For:
			if x.RangeIndex == "" {
				bad(x.P, noRCForText)
				return false
			}
		case *ast.ForEach:
			bad(x.P, noRCForText)
			return false
		case *ast.Match:
			// A `match` whose arms are literals and `_` is a chain of compares.
			for _, arm := range x.Arms {
				if arm.Literal == nil && !arm.IsWildcard {
					bad(arm.P, noRCArmText)
					return false
				}
			}
		case *ast.MatchExpr:
			for _, arm := range x.Arms {
				if arm.Literal == nil && !arm.IsWildcard {
					bad(arm.P, noRCArmText)
					return false
				}
			}
		case *ast.Assign:
			if _, ok := x.Target.(*ast.Ident); !ok {
				bad(x.P, "may not write to a field or an element")
				return false
			}
		case *ast.Ident:
			if t := c.noRCIdentTypes[x]; t != nil && !c.noRCWord(t) {
				bad(x.P, "uses %q of type %s, which is not a scalar", x.Name, t)
			}
		case *ast.CastExpr:
			if !c.noRCWord(x.Target) {
				bad(x.P, "casts to %s, which is not a scalar", x.Target)
			}
		case *ast.Call:
			if id, ok := x.Callee.(*ast.Ident); ok && x.Method == nil && !id.Local {
				if !callable[id.Name] {
					bad(x.P, "may call only `@norc` functions, C imports of at most six integers and the raw memory intrinsics, not %q", id.Name)
				}
				calls = append(calls, id.Name)
				for i, arg := range x.Args {
					// The register of a system-register intrinsic and the form of
					// an atomic one are literals that the instruction encodes.
					if i == 0 && (id.Name == "__sysreg_read" || id.Name == "__sysreg_write" || atomics.Intrinsic(id.Name)) {
						continue
					}
					ast.Walk(arg, visit)
				}
				return false
			}
			site := x.Method
			if site == nil {
				bad(x.P, "may not call a function value")
				return false
			}
			if site.Receiver == nil || !methods[site.Receiver.String()+"."+site.Field] {
				bad(x.P, "may call a method only when it is a `@norc` method of a scalar, not %q", site.Field)
				return false
			}
			calls = append(calls, site.Receiver.String()+"."+site.Field)
			if fa, ok := x.Callee.(*ast.FieldAccess); ok {
				ast.Walk(fa.Target, visit)
			}
			for _, arg := range x.Args {
				ast.Walk(arg, visit)
			}
			return false
		case *ast.StringLit, *ast.FString:
			bad(n.Pos(), "may not use a string")
			return false
		case *ast.ArrayLit:
			bad(x.P, "may not use an array literal")
			return false
		case *ast.MapLit:
			bad(x.P, "may not use a map literal")
			return false
		case *ast.StructLit:
			if x.Base != nil || !c.noRCWordStructs[x.TypeName] {
				bad(x.P, "may not use a struct literal")
				return false
			}
		case *ast.TupleLit:
			if !returned[x] {
				bad(x.P, "may not use a tuple")
				return false
			}
		case *ast.Lambda:
			bad(x.P, "may not use a closure")
			return false
		case *ast.FieldAccess:
			id, ok := x.Target.(*ast.Ident)
			if !ok || c.noRCIdentTypes[id] == nil || !c.noRCWordStructs[c.noRCIdentTypes[id].String()] {
				bad(x.P, "may not use a field access")
				return false
			}
		case *ast.Index:
			// constfold puts the literal of a constant in the place of its name.
			if lit, ok := x.Array.(*ast.ArrayLit); !ok || !lit.Const || !noRCScalar(lit.ElemType) {
				bad(x.P, "may use an index only on a constant array of scalars")
				return false
			}
			ast.Walk(x.Idx, visit)
			return false
		case *ast.SliceExpr:
			bad(x.P, "may not use a slice")
			return false
		case *ast.Defer:
			bad(x.P, "may not use this statement")
			return false
		}
		return true
	}
	ast.Walk(fn.Body, visit)
	return calls
}

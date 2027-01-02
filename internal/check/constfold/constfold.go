package constfold

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jakechampion/lang/internal/pkg/embed"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

// maxConstString is the limit of a string that a constant expression makes.
// A chain of consts that each join the one before with itself doubles the
// string at each step.
const maxConstString = 1 << 20

// maxConstElements is the limit of the scalars in an aggregate that a
// constant expression makes. A chain of consts that each hold the one before
// two times doubles the aggregate at each step.
const maxConstElements = 1 << 20

// constSize is the number of scalars in the value of the initializer e: 1 for
// a scalar, and the sum of the elements for an aggregate. A const that e
// reads has the size in sizes. The result stops one above the limit.
func constSize(e ast.Expr, sizes map[string]int) int {
	var elems []ast.Expr
	switch n := e.(type) {
	case *ast.ArrayLit:
		elems = n.Elems
	case *ast.TupleLit:
		elems = n.Elems
	case *ast.StructLit:
		for _, f := range n.Fields {
			elems = append(elems, f.Value)
		}
	case *ast.Ident:
		if size, ok := sizes[n.Name]; ok {
			return size
		}
		return 1
	default:
		return 1
	}
	total := 0
	for _, el := range elems {
		total += constSize(el, sizes)
		if total > maxConstElements {
			return maxConstElements + 1
		}
	}
	return total
}

const (
	assetBuiltin       = "__fern_asset"
	assetBytesBuiltin  = "__fern_asset_bytes"
	assetsBuiltin      = "__fern_assets"
	assetsBytesBuiltin = "__fern_assets_bytes"
)

const targetOSBuiltin = "target_os"

const targetArchBuiltin = "target_arch"

type Inputs struct {
	Assets     *embed.Set
	TargetOS   string
	TargetArch string
}

// sourceName is the name that the source wrote for a const. The const K
// of an imported module m has the bundle name m__K, and the source wrote
// m.K.
func sourceName(cd *ast.ConstDecl) string {
	if cd.SourceModule == "" || len(cd.Name) < 2 {
		return cd.Name
	}
	if cut := strings.Index(cd.Name[1:], "__"); cut >= 0 {
		return cd.Name[:cut+1] + "." + cd.Name[cut+3:]
	}
	return cd.Name
}

func Fold(prog *ast.Program, assets *embed.Set) error {
	return FoldWith(prog, Inputs{Assets: assets})
}

func FoldWith(prog *ast.Program, in Inputs) error {
	values := map[string]ast.Expr{}
	earlier := map[string]bool{}
	sizes := map[string]int{}
	var deferred, folded []*ast.ConstDecl
	var errs []error

	variants := newUnitVariants(prog)
	for _, cd := range prog.Consts {
		variants.name(&cd.Value, cd.Type, cd.SourceModule)
	}
	for _, cd := range foldOrder(prog.Consts) {
		if earlier[cd.Name] {
			errs = append(errs, &Error{Pos: cd.P, Path: cd.SourceModule, Msg: fmt.Sprintf("const %q redeclared", sourceName(cd)), ErrCode: "E006"})
			continue
		}
		if rangeErrs := checkLiteralRange(cd); len(rangeErrs) > 0 {
			errs = append(errs, rangeErrs...)
			continue
		}
		if msg := constExprErr(cd.Value, earlier, cd.Type != nil); msg != "" {
			errs = append(errs, constError(cd, errors.New(msg)))
			continue
		}
		size := constSize(cd.Value, sizes)
		if size > maxConstElements {
			errs = append(errs, constError(cd, &Error{Pos: cd.P, Msg: fmt.Sprintf("aggregate of more than %d elements in constant expression", maxConstElements)}))
			continue
		}
		val, err := evalConstTyped(cd.Value, cd.Type, values, in.Assets)
		if err == nil && cd.Type != nil {
			err = settleConstLit(cd.Type, val)
		}
		var definite *Error
		switch {
		case errors.As(err, &definite):
			errs = append(errs, constError(cd, err))
			continue
		case err == errDeferredOperand:
			deferred = append(deferred, cd)
		case err != nil:
			cd.FoldErr = "const " + cd.Name + ": " + err.Error()
			deferred = append(deferred, cd)
		default:
			values[cd.Name] = val
			sizes[cd.Name] = size
			folded = append(folded, cd)
		}
		earlier[cd.Name] = true
	}

	if len(errs) > 0 {
		return diag.Errors(errs)
	}

	libValues := map[string]ast.Expr{}
	for _, cd := range prog.Consts {
		if v, ok := values[cd.Name]; ok && (prog.EntryModule == "" || cd.SourceModule != prog.EntryModule) {
			libValues[cd.Name] = v
		}
	}
	sub := substituter{values: values, assets: in.Assets, targetOS: in.TargetOS, targetArch: in.TargetArch}
	inModule := func(module string) {
		sub.values = values
		sub.module = module
		if module != "" && module != prog.EntryModule {
			sub.values = libValues
		}
	}
	foldFunc := func(fn *ast.FuncDecl) {
		inModule(fn.BodyModule())
		sub.generic = fn.GenericNames()
		w := ast.ScopeWalker{Visit: sub.visit, AfterStmt: foldIfCond}
		w.WalkFunc(fn)
		sub.generic = nil
	}
	for _, fn := range prog.Funcs {
		foldFunc(fn)
	}
	for _, td := range prog.Traits {
		for i := range td.Methods {
			method := &td.Methods[i]
			if method.Body != nil {
				foldFunc(&ast.FuncDecl{P: method.P, TypeParams: slices.Concat(td.TypeParams, method.TypeParams), Params: method.Params, Body: method.Body, SourceModule: td.SourceModule})
			}
		}
	}
	for _, cd := range deferred {
		inModule(cd.SourceModule)
		w := ast.ScopeWalker{Visit: sub.visit}
		w.WalkExpr(&cd.Value)
	}
	// The checker types a folded initializer as written, so it keeps its
	// const reads. Its asset and target calls resolve here: the checker
	// knows neither builtin.
	builtins := substituter{assets: in.Assets, targetOS: in.TargetOS, targetArch: in.TargetArch}
	for _, cd := range folded {
		builtins.module = cd.SourceModule
		w := ast.ScopeWalker{Visit: builtins.visit}
		w.WalkExpr(&cd.Value)
	}
	sub.errs = append(sub.errs, builtins.errs...)
	prog.Consts = deferred
	prog.FoldedConsts = append(prog.FoldedConsts, folded...)
	if len(sub.errs) > 0 {
		return diag.Errors(sub.errs)
	}
	return nil
}

// foldOrder gives the consts in the order to fold them. A const comes after
// each const of another module that its initializer reads, so a module can
// use the consts of a module it imports whatever the merge order is. Within
// a module the source order stays, so a forward reference stays an error.
// Consts on a cycle keep their order and get the diagnostic they had.
func foldOrder(consts []*ast.ConstDecl) []*ast.ConstDecl {
	moduleOf := make(map[string]string, len(consts))
	for _, cd := range consts {
		if _, seen := moduleOf[cd.Name]; !seen {
			moduleOf[cd.Name] = cd.SourceModule
		}
	}
	done := make(map[string]bool, len(consts))
	ready := func(cd *ast.ConstDecl) bool {
		ok := true
		ast.Walk(cd.Value, func(n ast.Node) bool {
			if id, isID := n.(*ast.Ident); isID && id.EnumName == "" {
				if m, isConst := moduleOf[id.Name]; isConst && m != cd.SourceModule && !done[id.Name] {
					ok = false
				}
			}
			return ok
		})
		return ok
	}
	out := make([]*ast.ConstDecl, 0, len(consts))
	pending := consts
	for len(pending) > 0 {
		var next []*ast.ConstDecl
		blocked := map[string]bool{}
		for _, cd := range pending {
			if blocked[cd.SourceModule] || !ready(cd) {
				blocked[cd.SourceModule] = true
				next = append(next, cd)
				continue
			}
			out = append(out, cd)
			done[cd.Name] = true
		}
		if len(next) == len(pending) {
			return append(out, next...)
		}
		pending = next
	}
	return out
}

// errDeferredOperand marks an initializer that reads a const which was itself
// deferred to the checker; that const's own diagnostic covers both.
var errDeferredOperand = errors.New("reads a const that did not fold")

const notConstant = "expression is not a constant (only literals, earlier consts, variants with no payload, and arithmetic / comparison / logical operations and number casts on them are allowed)"

// constExprErr reports why e is outside the constant-expression grammar, or ""
// when it is inside it. Whether it is well-typed is the checker's question.
// typed is whether the const declares its type, which a variant needs.
func constExprErr(e ast.Expr, earlier map[string]bool, typed bool) string {
	switch n := e.(type) {
	case *ast.NumberLit, *ast.FloatLit, *ast.BoolLit, *ast.StringLit, *ast.CharLit:
		return ""
	case *ast.Ident:
		if n.EnumName != "" && !typed {
			return fmt.Sprintf("%q is a variant, and a const that holds a variant must declare its type", n.Name)
		}
		if n.EnumName != "" || n.VariantModule != "" || earlier[n.Name] {
			return ""
		}
		return fmt.Sprintf("%q is not a constant (must reference an earlier `const` declaration)", n.Name)
	case *ast.Unary:
		return constExprErr(n.Operand, earlier, typed)
	case *ast.CastExpr:
		if !isNumberType(n.Target) {
			return notConstant
		}
		return constExprErr(n.Inner, earlier, typed)
	case *ast.ArrayLit:
		return constElemsErr(n.Elems, earlier, typed)
	case *ast.TupleLit:
		return constElemsErr(n.Elems, earlier, typed)
	case *ast.StructLit:
		if n.Base != nil {
			return notConstant
		}
		for _, f := range n.Fields {
			if msg := constExprErr(f.Value, earlier, typed); msg != "" {
				return msg
			}
		}
		return ""
	case *ast.Binary:
		switch n.Op {
		case "+|", "-|", "*|", "<<|", "+?", "-?", "*?", "/?", "%?", "<<?", ">>?":
			return fmt.Sprintf("operator `%s` not allowed in integer constant expressions", n.Op)
		}
		if msg := constExprErr(n.Left, earlier, typed); msg != "" {
			return msg
		}
		return constExprErr(n.Right, earlier, typed)
	case *ast.Call:
		if isAssetCall(n) || isAssetsCall(n) {
			return ""
		}
	}
	return notConstant
}

func constElemsErr(elems []ast.Expr, earlier map[string]bool, typed bool) string {
	for _, el := range elems {
		if msg := constExprErr(el, earlier, typed); msg != "" {
			return msg
		}
	}
	return ""
}

// firstErr picks the error an initializer reports: the first definite one
// (a *Error, such as a zero divisor), else the first of any kind.
func firstErr(errs ...error) error {
	var first error
	for _, err := range errs {
		var definite *Error
		if errors.As(err, &definite) {
			return err
		}
		if first == nil {
			first = err
		}
	}
	return first
}

func evalElems(elems []ast.Expr, elemT func(int) ast.Type, values map[string]ast.Expr, assets *embed.Set) ([]ast.Expr, error) {
	out := make([]ast.Expr, len(elems))
	errs := make([]error, len(elems))
	for i, el := range elems {
		out[i], errs[i] = evalConstTyped(el, elemT(i), values, assets)
	}
	return out, firstErr(errs...)
}

func evalConstTyped(e ast.Expr, want ast.Type, values map[string]ast.Expr, assets *embed.Set) (ast.Expr, error) {
	if _, ok := want.(ast.FloatType); ok {
		if settled, ok := intLitsAsFloat(e); ok {
			e = settled
		}
	}
	switch n := e.(type) {
	case *ast.ArrayLit:
		var elemT ast.Type
		if at, ok := want.(ast.ArrayType); ok {
			elemT = at.Elem
		}
		elems, err := evalElems(n.Elems, func(int) ast.Type { return elemT }, values, assets)
		if err != nil {
			return nil, err
		}
		return &ast.ArrayLit{P: n.P, Elems: elems, ElemType: n.ElemType}, nil
	case *ast.TupleLit:
		var elemTs []ast.Type
		if tt, ok := want.(ast.TupleType); ok && len(tt.Elems) == len(n.Elems) {
			elemTs = tt.Elems
		}
		elems, err := evalElems(n.Elems, func(i int) ast.Type {
			if elemTs == nil {
				return nil
			}
			return elemTs[i]
		}, values, assets)
		if err != nil {
			return nil, err
		}
		return &ast.TupleLit{P: n.P, Elems: elems}, nil
	case *ast.StructLit:
		inits := make([]ast.Expr, len(n.Fields))
		for i, f := range n.Fields {
			inits[i] = f.Value
		}
		vals, err := evalElems(inits, func(int) ast.Type { return nil }, values, assets)
		if err != nil {
			return nil, err
		}
		fields := make([]ast.FieldInit, len(n.Fields))
		for i, f := range n.Fields {
			fields[i] = f
			fields[i].Value = vals[i]
		}
		return &ast.StructLit{P: n.P, TypeName: n.TypeName, Fields: fields, TypeArgs: n.TypeArgs, ConstModule: n.ConstModule}, nil
	case *ast.Call:
		if isAssetsCall(n) {
			return resolveAssets(n, assets)
		}
		if isAssetCall(n) && assetBytes(n) {
			return resolveAsset(n, assets)
		}
	case *ast.Ident:
		if v, ok := values[n.Name]; ok && n.EnumName == "" {
			return cloneLit(v, n.P), nil
		}
	}
	// A typed operand gives the type of the steps, and a destination can widen
	// the result. Only literals take the type of the destination.
	t := partTypeOf(e, values)
	if t.t == nil || t.open {
		return evalConst(e, declaredWidth(want), values, assets)
	}
	v, err := evalConst(e, declaredWidth(t.t), values, assets)
	if err != nil || isNumberType(want) {
		return v, err
	}
	return v, settleConstLit(t.t, v)
}

// takesOperandType reports an operator whose result has another type than its
// operands.
func takesOperandType(op string) bool {
	switch op {
	case "==", "!=", "<", "<=", ">", ">=":
		return true
	}
	return false
}

// intLitsAsFloat rewrites a tree of unsuffixed integer literals under unary -
// and binary + - * / with float literals, as the checker settles it for a float type.
func intLitsAsFloat(e ast.Expr) (ast.Expr, bool) {
	switch x := e.(type) {
	case *ast.NumberLit:
		if x.Width != 0 {
			return nil, false
		}
		return &ast.FloatLit{P: x.P, Value: float64(uint64(x.Value)), Raw: x.Raw}, true
	case *ast.Unary:
		if x.Op != "-" {
			return nil, false
		}
		operand, ok := intLitsAsFloat(x.Operand)
		if !ok {
			return nil, false
		}
		return &ast.Unary{P: x.P, Op: x.Op, Operand: operand}, true
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/":
		default:
			return nil, false
		}
		left, lok := intLitsAsFloat(x.Left)
		right, rok := intLitsAsFloat(x.Right)
		if !lok || !rok {
			return nil, false
		}
		return &ast.Binary{P: x.P, Op: x.Op, Left: left, Right: right}, true
	}
	return nil, false
}

func evalConst(e ast.Expr, w width, values map[string]ast.Expr, assets *embed.Set) (ast.Expr, error) {
	switch n := e.(type) {
	case *ast.NumberLit, *ast.FloatLit, *ast.BoolLit, *ast.StringLit, *ast.CharLit:
		return n, nil
	case *ast.Call:
		if isAssetsCall(n) || (isAssetCall(n) && assetBytes(n)) {
			return nil, &Error{Pos: n.P, Msg: fmt.Sprintf("%s() builds an array, which an operator cannot take in a constant expression", calleeName(n))}
		}
		return resolveAsset(n, assets)
	case *ast.Ident:
		if n.EnumName != "" {
			return n, nil
		}
		v, ok := values[n.Name]
		if !ok {
			return nil, errDeferredOperand
		}
		return v, nil
	case *ast.Unary:
		operand, err := evalConst(n.Operand, w, values, assets)
		if err != nil {
			return nil, err
		}
		return foldUnary(n, w, operand)
	case *ast.CastExpr:
		return evalCast(n, values, func(e ast.Expr, w width) (ast.Expr, error) { return evalConst(e, w, values, assets) })
	case *ast.Binary:
		rw := w
		if takesOperandType(n.Op) {
			w = declaredWidth(partTypeOf(n.Left, values).join(partTypeOf(n.Right, values)).t)
			rw = w
		} else if n.Op == "<<" || n.Op == ">>" {
			if t := partTypeOf(n.Right, values); !t.open {
				rw = declaredWidth(t.t)
			}
		}
		left, lerr := evalConst(n.Left, w, values, assets)
		right, rerr := evalConst(n.Right, rw, values, assets)
		if typedFloat(left) {
			right, rerr = besideFloat(n.Right, right, rerr, values, assets)
		} else if typedFloat(right) {
			left, lerr = besideFloat(n.Left, left, lerr, values, assets)
		}
		if err := firstErr(lerr, rerr); err != nil {
			return nil, err
		}
		return foldBinary(n, w, left, right)
	}
	return nil, errors.New(notConstant)
}

// typedFloat reports a float that has a declared width: an earlier const, or a
// value computed from one. A float literal has none.
func typedFloat(e ast.Expr) bool {
	f, ok := e.(*ast.FloatLit)
	return ok && f.Width != 0
}

// besideFloat evaluates an integer-literal operand of a typed float as a float,
// as the checker settles it.
func besideFloat(e, v ast.Expr, err error, values map[string]ast.Expr, assets *embed.Set) (ast.Expr, error) {
	if settled, ok := intLitsAsFloat(e); ok {
		return evalConst(settled, width{}, values, assets)
	}
	return v, err
}

func foldUnary(n *ast.Unary, w width, operand ast.Expr) (ast.Expr, error) {
	switch n.Op {
	case "-":
		switch v := operand.(type) {
		case *ast.NumberLit:
			// The literal range rule judges a negated literal.
			if _, literal := n.Operand.(*ast.NumberLit); !literal {
				if exact := new(big.Int).Neg(w.exact(v.Value)); !w.holds(exact) {
					return nil, w.leaves(n.P, "-("+w.exact(v.Value).String()+")")
				}
			}
			return &ast.NumberLit{P: n.P, Value: w.trunc(-v.Value), Computed: v.Computed}, nil
		case *ast.FloatLit:
			return &ast.FloatLit{P: n.P, Value: -v.Value, Width: v.Width}, nil
		}
		return nil, fmt.Errorf("unary `-` requires a number or float operand")
	case "!":
		v, ok := operand.(*ast.BoolLit)
		if !ok {
			return nil, fmt.Errorf("unary `!` requires a boolean operand")
		}
		return &ast.BoolLit{P: n.P, Value: !v.Value}, nil
	case "~":
		v, ok := operand.(*ast.NumberLit)
		if !ok {
			return nil, fmt.Errorf("unary `~` requires an integer operand")
		}
		return &ast.NumberLit{P: n.P, Value: w.trunc(^v.Value), Computed: true}, nil
	}
	return nil, fmt.Errorf("unary operator %q is not allowed in constant expressions", n.Op)
}

func foldBinary(n *ast.Binary, w width, left, right ast.Expr) (ast.Expr, error) {
	left, right = byteAsNumber(left), byteAsNumber(right)
	if lc, lok := left.(*ast.CharLit); lok {
		rc, rok := right.(*ast.CharLit)
		if !rok {
			return nil, fmt.Errorf("binary `%s` between char and non-char is not a constant expression", n.Op)
		}
		if v, ok := compare(n.Op, lc.Value, rc.Value); ok {
			return &ast.BoolLit{P: n.P, Value: v}, nil
		}
		return nil, fmt.Errorf("operator `%s` not allowed on chars in constant expressions", n.Op)
	}
	if ls, lok := left.(*ast.StringLit); lok {
		rs, rok := right.(*ast.StringLit)
		if !rok {
			return nil, fmt.Errorf("binary `%s` between string and non-string is not a constant expression", n.Op)
		}
		switch n.Op {
		case "+":
			if len(ls.Value)+len(rs.Value) > maxConstString {
				return nil, &Error{Pos: n.P, Msg: fmt.Sprintf("string of more than %d bytes in constant expression", maxConstString)}
			}
			return &ast.StringLit{P: n.P, Value: ls.Value + rs.Value}, nil
		}
		if v, ok := compare(n.Op, ls.Value, rs.Value); ok {
			return &ast.BoolLit{P: n.P, Value: v}, nil
		}
		return nil, fmt.Errorf("operator `%s` not allowed on strings in constant expressions", n.Op)
	}

	if lb, lok := left.(*ast.BoolLit); lok {
		rb, rok := right.(*ast.BoolLit)
		if !rok {
			return nil, fmt.Errorf("binary `%s` between bool and non-bool is not a constant expression", n.Op)
		}
		switch n.Op {
		case "&&":
			return &ast.BoolLit{P: n.P, Value: lb.Value && rb.Value}, nil
		case "||":
			return &ast.BoolLit{P: n.P, Value: lb.Value || rb.Value}, nil
		case "==":
			return &ast.BoolLit{P: n.P, Value: lb.Value == rb.Value}, nil
		case "!=":
			return &ast.BoolLit{P: n.P, Value: lb.Value != rb.Value}, nil
		}
		return nil, fmt.Errorf("operator `%s` not allowed on bools in constant expressions", n.Op)
	}

	if lf, lok := left.(*ast.FloatLit); lok {
		rf, rok := right.(*ast.FloatLit)
		if !rok {
			return nil, fmt.Errorf("binary `%s` mixes float with non-float; conversions must be explicit even in constants", n.Op)
		}
		return foldFloatBinary(n, lf.Value, rf.Value, max(lf.Width, rf.Width, w.float))
	}

	ln, lok := left.(*ast.NumberLit)
	rn, rok := right.(*ast.NumberLit)
	if !lok || !rok {
		return nil, fmt.Errorf("binary `%s` operands aren't both numbers", n.Op)
	}
	return foldNumberBinary(n, w, ln.Value, rn.Value)
}

// byteAsNumber gives a byte literal the u8 value it stands for.
func byteAsNumber(e ast.Expr) ast.Expr {
	if c, ok := e.(*ast.CharLit); ok && c.IsByte {
		return &ast.NumberLit{P: c.P, Value: c.Value, Width: 8, IsUnsigned: true}
	}
	return e
}

func compare[T cmp.Ordered](op string, l, r T) (bool, bool) {
	switch op {
	case "==":
		return l == r, true
	case "!=":
		return l != r, true
	case "<":
		return l < r, true
	case "<=":
		return l <= r, true
	case ">":
		return l > r, true
	case ">=":
		return l >= r, true
	}
	return false, false
}

// width is the number type of a constant step. An integer has bits, a float
// has float, and a pointer-width integer has neither, so its steps are in 64
// bits with no check.
type width struct {
	bits     int
	signed   bool
	float    int
	pointers bool
}

func declaredWidth(t ast.Type) width {
	switch n := t.(type) {
	case ast.FloatType:
		return width{float: n.NormalWidth()}
	case ast.NumberType:
		if n.IsPointerWidth() {
			return width{signed: n.IsSigned(), pointers: true}
		}
		if !n.Polymorphic {
			return width{bits: n.NormalWidth(), signed: n.IsSigned()}
		}
	}
	return width{}
}

// round gives a float the precision of the type.
func (w width) round(f float64) float64 {
	if w.float == 32 {
		return float64(float32(f))
	}
	return f
}

func (w width) known() bool { return w.bits != 0 }

func (w width) unsigned() bool { return (w.known() || w.pointers) && !w.signed }

func (w width) trunc(v int64) int64 {
	if !w.known() || w.bits >= 64 {
		return v
	}
	shift := uint(64 - w.bits)
	if w.signed {
		return v << shift >> shift
	}
	return int64(uint64(v) << shift >> shift)
}

// name is the spelling of the declared type, such as u8.
func (w width) name() string {
	if w.signed {
		return "i" + strconv.Itoa(w.bits)
	}
	return "u" + strconv.Itoa(w.bits)
}

// exact is the value of an operand of the declared type. An unsigned value of
// 64 bits is stored as its bit pattern.
func (w width) exact(v int64) *big.Int {
	if w.unsigned() && !(w.known() && w.bits < 64) {
		return new(big.Int).SetUint64(uint64(v))
	}
	return big.NewInt(v)
}

// holds reports that the declared type has the value. A const with no
// declared width folds in 64 bits and holds each value.
func (w width) holds(v *big.Int) bool {
	if !w.known() {
		return true
	}
	if !w.signed {
		return v.Sign() >= 0 && v.BitLen() <= w.bits
	}
	limit := new(big.Int).Lsh(big.NewInt(1), uint(w.bits-1))
	return v.Cmp(new(big.Int).Neg(limit)) >= 0 && v.Cmp(limit) < 0
}

// leaves is E047 for a step of a constant expression whose exact value the
// declared type does not hold.
func (w width) leaves(p ast.Position, step string) error {
	return &Error{Pos: p, Msg: step + " does not fit in " + w.name(), ErrCode: "E047"}
}

// exactBinary is the exact value of an arithmetic step, or nil for an
// operator that cannot leave the declared type.
func (w width) exactBinary(op string, l, r int64) *big.Int {
	a, b := w.exact(l), w.exact(r)
	switch op {
	case "+":
		return a.Add(a, b)
	case "-":
		return a.Sub(a, b)
	case "*":
		return a.Mul(a, b)
	case "/":
		if b.Sign() != 0 {
			return a.Quo(a, b)
		}
	case "<<":
		return a.Lsh(a, uint(r))
	}
	return nil
}

func (w width) shiftMask() uint64 {
	if !w.known() || w.bits > 32 {
		return 63
	}
	return 31
}

func foldNumberBinary(n *ast.Binary, w width, l, r int64) (ast.Expr, error) {
	num := func(v int64) (ast.Expr, error) {
		return &ast.NumberLit{P: n.P, Value: w.trunc(v), Computed: true}, nil
	}
	count := uint64(r) & w.shiftMask()
	if w.known() {
		if (n.Op == "<<" || n.Op == ">>") && (r < 0 || r >= int64(w.bits)) {
			return nil, &Error{Pos: n.P, Msg: fmt.Sprintf("shift count %d is not less than the %d bits of %s", r, w.bits, w.name()), ErrCode: "E047"}
		}
		// An operand outside the type is a literal that the literal range
		// rule reports.
		if exact := w.exactBinary(n.Op, l, r); exact != nil && w.holds(w.exact(l)) && w.holds(w.exact(r)) && !w.holds(exact) {
			return nil, w.leaves(n.P, fmt.Sprintf("%s %s %s", w.exact(l), n.Op, w.exact(r)))
		}
	}
	switch n.Op {
	case "+":
		return num(l + r)
	case "-":
		return num(l - r)
	case "*":
		return num(l * r)
	case "/":
		if r == 0 {
			return nil, &Error{Pos: n.P, Msg: "division by zero in constant expression"}
		}
		if w.unsigned() {
			return num(int64(uint64(l) / uint64(r)))
		}
		return num(l / r)
	case "%":
		if r == 0 {
			return nil, &Error{Pos: n.P, Msg: "modulo by zero in constant expression"}
		}
		if w.unsigned() {
			return num(int64(uint64(l) % uint64(r)))
		}
		return num(l % r)
	case "&":
		return num(l & r)
	case "|":
		return num(l | r)
	case "^":
		return num(l ^ r)
	case "<<":
		return num(l << count)
	case ">>":
		if w.unsigned() {
			return num(int64(uint64(l) >> count))
		}
		return num(l >> count)
	case "==":
		return &ast.BoolLit{P: n.P, Value: l == r}, nil
	case "!=":
		return &ast.BoolLit{P: n.P, Value: l != r}, nil
	case "<":
		if w.unsigned() {
			return &ast.BoolLit{P: n.P, Value: uint64(l) < uint64(r)}, nil
		}
		return &ast.BoolLit{P: n.P, Value: l < r}, nil
	case "<=":
		if w.unsigned() {
			return &ast.BoolLit{P: n.P, Value: uint64(l) <= uint64(r)}, nil
		}
		return &ast.BoolLit{P: n.P, Value: l <= r}, nil
	case ">":
		if w.unsigned() {
			return &ast.BoolLit{P: n.P, Value: uint64(l) > uint64(r)}, nil
		}
		return &ast.BoolLit{P: n.P, Value: l > r}, nil
	case ">=":
		if w.unsigned() {
			return &ast.BoolLit{P: n.P, Value: uint64(l) >= uint64(r)}, nil
		}
		return &ast.BoolLit{P: n.P, Value: l >= r}, nil
	}
	return nil, fmt.Errorf("operator `%s` not allowed in integer constant expressions", n.Op)
}

func foldFloatBinary(n *ast.Binary, l, r float64, bits int) (ast.Expr, error) {
	w := width{float: bits}
	l, r = w.round(l), w.round(r)
	switch n.Op {
	case "+":
		return &ast.FloatLit{P: n.P, Value: w.round(l + r), Width: bits}, nil
	case "-":
		return &ast.FloatLit{P: n.P, Value: w.round(l - r), Width: bits}, nil
	case "*":
		return &ast.FloatLit{P: n.P, Value: w.round(l * r), Width: bits}, nil
	case "/":
		return &ast.FloatLit{P: n.P, Value: w.round(l / r), Width: bits}, nil
	case "==":
		return &ast.BoolLit{P: n.P, Value: l == r}, nil
	case "!=":
		return &ast.BoolLit{P: n.P, Value: l != r}, nil
	case "<":
		return &ast.BoolLit{P: n.P, Value: l < r}, nil
	case "<=":
		return &ast.BoolLit{P: n.P, Value: l <= r}, nil
	case ">":
		return &ast.BoolLit{P: n.P, Value: l > r}, nil
	case ">=":
		return &ast.BoolLit{P: n.P, Value: l >= r}, nil
	}
	return nil, fmt.Errorf("operator `%s` not allowed in float constant expressions", n.Op)
}

func constError(cd *ast.ConstDecl, err error) error {
	msg, code := err.Error(), "E093"
	if e, ok := err.(*Error); ok {
		if e.literal {
			e.Path = cd.SourceModule
			return e
		}
		msg = e.Msg
		if e.ErrCode != "" {
			code = e.ErrCode
		}
	}
	return &Error{Pos: cd.P, Path: cd.SourceModule, Msg: "const " + cd.Name + ": " + msg, ErrCode: code}
}

func checkLiteralRange(cd *ast.ConstDecl) []error {
	declared, hasType := cd.Type.(ast.NumberType)
	var errs []error
	walkIntLits(cd.Value, false, true, func(lit *ast.NumberLit, negated, typed bool) {
		t := declared
		switch {
		case lit.Width != 0 && !lit.IsFloat:
			t = ast.NumberType{Width: lit.Width, Signed: !lit.IsUnsigned}
		case typed && hasType:
		case lit.ExceedsU64:
			t = ast.NumberType{Width: 64, Signed: true}
		default:
			return
		}
		if msg := ast.IntLitOutOfRange(lit, negated, t); msg != "" {
			errs = append(errs, &Error{Pos: lit.P, Msg: msg, Path: cd.SourceModule, ErrCode: "E047"})
		}
	})
	return errs
}

func walkIntLits(e ast.Expr, negated, typed bool, visit func(lit *ast.NumberLit, negated, typed bool)) {
	switch x := e.(type) {
	case *ast.NumberLit:
		visit(x, negated, typed)
	case *ast.Unary:
		switch x.Op {
		case "-":
			walkIntLits(x.Operand, !negated, typed, visit)
		case "+":
			walkIntLits(x.Operand, negated, typed, visit)
		default:
			walkIntLits(x.Operand, false, false, visit)
		}
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>":
		default:
			typed = false
		}
		walkIntLits(x.Left, false, typed, visit)
		walkIntLits(x.Right, false, typed, visit)
	}
}

func settleConstLit(want ast.Type, val ast.Expr) error {
	// The checker types a variant where the const names it.
	if id, ok := val.(*ast.Ident); ok && id.EnumName != "" {
		switch w := want.(type) {
		case ast.StructType:
			id.TypeArgs = w.Args
		case ast.EnumType:
			id.TypeArgs = w.Args
		}
		return nil
	}
	switch w := want.(type) {
	case ast.NumberType:
		lit, ok := val.(*ast.NumberLit)
		if !ok {
			break
		}
		lit.Width = w.NormalWidth()
		lit.IsUnsigned = !w.IsSigned()
		if lit.Value < 0 && declaredWidth(w).unsigned() {
			lit.ExceedsI64 = true
		}
		return nil
	case ast.FloatType:
		lit, ok := val.(*ast.FloatLit)
		if !ok {
			break
		}
		lit.Width = w.NormalWidth()
		return nil
	case ast.ArrayType:
		lit, ok := val.(*ast.ArrayLit)
		if !ok {
			break
		}
		for _, el := range lit.Elems {
			if err := settleConstLit(w.Elem, el); err != nil {
				return err
			}
		}
		lit.ElemType = w.Elem
		return nil
	case ast.TupleType:
		lit, ok := val.(*ast.TupleLit)
		if !ok || len(lit.Elems) != len(w.Elems) {
			break
		}
		for i, el := range lit.Elems {
			if err := settleConstLit(w.Elems[i], el); err != nil {
				return err
			}
		}
		return nil
	case ast.StructType:
		if lit, ok := val.(*ast.StructLit); ok && lit.TypeName == w.Name {
			return nil
		}
	}
	if got := litType(val); !ast.Equal(want, got) {
		return fmt.Errorf("declared type %s does not match initialiser type %s", want, got)
	}
	return nil
}

func litType(e ast.Expr) ast.Type {
	switch x := e.(type) {
	case *ast.ArrayLit:
		if x.ElemType != nil {
			return ast.ArrayType{Elem: x.ElemType}
		}
		if len(x.Elems) == 0 {
			return nil
		}
		return ast.ArrayType{Elem: litType(x.Elems[0])}
	case *ast.TupleLit:
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			elems[i] = litType(el)
		}
		return ast.TupleType{Elems: elems}
	}
	switch e.(type) {
	case *ast.NumberLit:
		return ast.NumberType{}
	case *ast.FloatLit:
		return ast.FloatType{}
	case *ast.BoolLit:
		return ast.BoolType{}
	case *ast.StringLit:
		return ast.StringType{}
	case *ast.CharLit:
		if e.(*ast.CharLit).IsByte {
			return ast.NumberType{Width: 8, Signed: false}
		}
		return ast.CharType{}
	}
	return nil
}

type substituter struct {
	values     map[string]ast.Expr
	assets     *embed.Set
	targetOS   string
	targetArch string
	errs       []error
	module     string
	// generic is the GenericNames of the function, which hide a const.
	generic []string
}

func foldIfCond(st ast.Stmt) {
	if x, ok := st.(*ast.If); ok {
		x.Cond = foldLiteralCond(x.Cond)
	}
}

func isTargetCall(c *ast.Call, name string) bool {
	id, ok := c.Callee.(*ast.Ident)
	return ok && id.Name == name && len(c.Args) == 0
}

func isAssetCall(c *ast.Call) bool {
	n := calleeName(c)
	return n == assetBuiltin || n == assetBytesBuiltin
}

func isAssetsCall(c *ast.Call) bool {
	n := calleeName(c)
	return n == assetsBuiltin || n == assetsBytesBuiltin
}

func assetBytes(c *ast.Call) bool {
	n := calleeName(c)
	return n == assetBytesBuiltin || n == assetsBytesBuiltin
}

func calleeName(c *ast.Call) string {
	if id, ok := c.Callee.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func resolveAsset(c *ast.Call, assets *embed.Set) (ast.Expr, error) {
	fn := calleeName(c)
	if len(c.Args) != 1 {
		return nil, assetError(c.P, "%s takes exactly one argument, got %d", fn, len(c.Args))
	}
	lit, ok := c.Args[0].(*ast.StringLit)
	if !ok {
		return nil, assetError(c.P, "%s needs a string literal — assets are resolved at compile time, so the name cannot be computed", fn)
	}
	if assets == nil {
		return nil, assetError(c.P, "%s(%q) but no assets were embedded — pass -embed DIR to the compiler", fn, lit.Value)
	}
	data, ok := assets.Lookup(lit.Value)
	if !ok {
		msg := fmt.Sprintf("no embedded asset %q under %s", lit.Value, assets.Root())
		if did := assets.Suggest(lit.Value); did != "" {
			return nil, assetError(c.P, "%s; did you mean %q?", msg, did)
		}
		return nil, assetError(c.P, "%s (%s)", msg, assets.FormatAvailable())
	}
	if assetBytes(c) {
		return bytesLit(c.P, data), nil
	}
	if !utf8.ValidString(data) {
		return nil, notText(c.P, fn, assets, lit.Value)
	}
	return &ast.StringLit{P: c.P, Value: data}, nil
}

func notText(p ast.Position, fn string, assets *embed.Set, name string) error {
	return assetError(p, "%s: embedded asset %q under %s is not valid UTF-8 — read it as u8[] with %s_bytes", fn, name, assets.Root(), fn)
}

func inModule(err error, module string) error {
	if e, ok := err.(*Error); ok && e.Path == "" {
		e.Path = module
	}
	return err
}

func assetError(p ast.Position, format string, args ...any) error {
	return &Error{Pos: p, Msg: fmt.Sprintf(format, args...), ErrCode: "E094"}
}

var u8Type = ast.NumberType{Width: 8, Signed: false}

func bytesLit(p ast.Position, data string) *ast.ArrayLit {
	elems := make([]ast.Expr, len(data))
	for i := 0; i < len(data); i++ {
		elems[i] = &ast.NumberLit{P: p, Value: int64(data[i]), Width: 8, IsUnsigned: true}
	}
	return &ast.ArrayLit{P: p, Elems: elems, ElemType: u8Type}
}

func resolveAssets(c *ast.Call, assets *embed.Set) (ast.Expr, error) {
	fn := calleeName(c)
	if len(c.Args) != 0 {
		return nil, assetError(c.P, "%s takes no arguments, got %d", fn, len(c.Args))
	}
	if assets == nil {
		return nil, assetError(c.P, "%s() but no assets were embedded — pass -embed DIR to the compiler", fn)
	}
	bytes := assetBytes(c)
	var contentT ast.Type = ast.StringType{}
	if bytes {
		contentT = ast.ArrayType{Elem: u8Type}
	}
	names := assets.Names()
	elems := make([]ast.Expr, 0, len(names))
	for _, n := range names {
		data, _ := assets.Lookup(n)
		var content ast.Expr = &ast.StringLit{P: c.P, Value: data}
		if bytes {
			content = bytesLit(c.P, data)
		} else if !utf8.ValidString(data) {
			return nil, notText(c.P, fn, assets, n)
		}
		elems = append(elems, &ast.TupleLit{P: c.P, Elems: []ast.Expr{
			&ast.StringLit{P: c.P, Value: n},
			content,
		}})
	}
	return &ast.ArrayLit{
		P:        c.P,
		Elems:    elems,
		ElemType: ast.TupleType{Elems: []ast.Type{ast.StringType{}, contentT}},
	}, nil
}

func foldLiteralCond(e ast.Expr) ast.Expr {
	switch x := e.(type) {
	case *ast.Binary:
		l := foldLiteralCond(x.Left)
		r := foldLiteralCond(x.Right)
		if isLiteralOperand(l) && isLiteralOperand(r) {
			if v, err := foldBinary(x, width{}, l, r); err == nil {
				return v
			}
		}
	case *ast.Unary:
		o := foldLiteralCond(x.Operand)
		if _, ok := o.(*ast.BoolLit); ok {
			if v, err := foldUnary(x, width{}, o); err == nil {
				return v
			}
		}
	}
	return e
}

func isLiteralOperand(e ast.Expr) bool {
	switch e.(type) {
	case *ast.StringLit, *ast.BoolLit:
		return true
	}
	return false
}

func PruneDeadArms(prog *ast.Program) {
	ast.WalkProgram(prog, func(n ast.Node) bool {
		if x, ok := n.(*ast.If); ok && !x.IsAssert {
			pruneLiteralIf(x)
		}
		return true
	})
	w := ast.ScopeWalker{Visit: pruneLiteralIfExpr}
	for _, fn := range prog.Funcs {
		w.WalkFunc(fn)
	}
}

// pruneLiteralIfExpr replaces an `if` expression whose condition is always the
// same with the arm that it takes.
func pruneLiteralIfExpr(slot *ast.Expr, _ *ast.ScopeWalker) bool {
	for {
		x, ok := (*slot).(*ast.IfExpr)
		if !ok {
			return true
		}
		value, before, ok := decided(x.Cond)
		if !ok {
			return true
		}
		taken := x.Else
		if value {
			taken = x.Then
		}
		if before != nil {
			first := &ast.If{P: x.P, Cond: before, Then: &ast.Block{P: x.P}}
			taken = &ast.BlockExpr{P: x.P, Stmts: []ast.Stmt{first}, Tail: taken}
		}
		*slot = taken
	}
}

func pruneLiteralIf(x *ast.If) {
	value, before, ok := decided(x.Cond)
	if !ok {
		return
	}
	taken := x.Then
	if !value {
		switch live := x.Else.(type) {
		case nil:
			taken = &ast.Block{P: x.P}
		case *ast.Block:
			taken = live
		default:
			taken = &ast.Block{P: x.P, Stmts: []ast.Stmt{live}}
		}
	}
	if before != nil {
		first := &ast.If{P: x.P, Cond: before, Then: &ast.Block{P: x.P}}
		taken = &ast.Block{P: x.P, Stmts: []ast.Stmt{first, taken}}
	}
	x.Cond = &ast.BoolLit{P: x.Cond.Pos(), Value: true}
	x.Then = taken
	x.Else = nil
}

// decided gives the value of a condition that has one value for each run, such
// as `n > 1 && false`, and the part that it evaluates first, if there is one.
func decided(cond ast.Expr) (value bool, before ast.Expr, ok bool) {
	cond = foldLiteralCond(cond)
	if b, lit := cond.(*ast.BoolLit); lit {
		return b.Value, nil, true
	}
	b, isBinary := cond.(*ast.Binary)
	if !isBinary || b.Op != "&&" && b.Op != "||" {
		return false, nil, false
	}
	stop := b.Op == "||"
	if value, before, ok = decided(b.Left); ok {
		if value == stop {
			return value, before, true
		}
		if before == nil {
			return decided(b.Right)
		}
		return false, nil, false
	}
	if value, before, ok = decided(b.Right); ok && value == stop && before == nil {
		return stop, b.Left, true
	}
	return false, nil, false
}

func (s *substituter) visit(slot *ast.Expr, w *ast.ScopeWalker) bool {
	switch x := (*slot).(type) {
	case *ast.Ident:
		if v, ok := s.values[x.Name]; ok && x.EnumName == "" && !w.IsBound(x.Name) && !slices.Contains(s.generic, x.Name) {
			*slot = cloneLit(v, x.P)
		}
		return false
	case *ast.Call:
		if w.IsBound(calleeName(x)) {
			return true
		}
		if s.targetOS != "" && isTargetCall(x, targetOSBuiltin) {
			*slot = &ast.StringLit{P: x.P, Value: s.targetOS}
			return false
		}
		if s.targetArch != "" && isTargetCall(x, targetArchBuiltin) {
			*slot = &ast.StringLit{P: x.P, Value: s.targetArch}
			return false
		}
		if isAssetCall(x) {
			lit, err := resolveAsset(x, s.assets)
			if err != nil {
				s.errs = append(s.errs, inModule(err, s.module))
				return false
			}
			*slot = lit
			return false
		}
		if isAssetsCall(x) {
			arr, err := resolveAssets(x, s.assets)
			if err != nil {
				s.errs = append(s.errs, inModule(err, s.module))
				return false
			}
			*slot = arr
			return false
		}
	case *ast.Assign:
		if id, ok := x.Target.(*ast.Ident); ok {
			if _, isConst := s.values[id.Name]; isConst && !w.IsBound(id.Name) && !slices.Contains(s.generic, id.Name) {
				s.errs = append(s.errs, &Error{Pos: id.P, Path: s.module, Msg: "cannot assign to const " + id.Name, ErrCode: "E091"})
				w.WalkExpr(&x.Value)
				return false
			}
		}
	}
	return true
}

func cloneLit(src ast.Expr, pos ast.Position) ast.Expr {
	switch v := src.(type) {
	case *ast.ArrayLit:
		elems := make([]ast.Expr, len(v.Elems))
		for i, el := range v.Elems {
			elems[i] = cloneLit(el, pos)
		}
		return &ast.ArrayLit{P: pos, Elems: elems, ElemType: v.ElemType, Const: true}
	case *ast.TupleLit:
		elems := make([]ast.Expr, len(v.Elems))
		for i, el := range v.Elems {
			elems[i] = cloneLit(el, pos)
		}
		return &ast.TupleLit{P: pos, Elems: elems}
	case *ast.StructLit:
		fields := make([]ast.FieldInit, len(v.Fields))
		for i, f := range v.Fields {
			fields[i] = f
			fields[i].Value = cloneLit(f.Value, pos)
		}
		return &ast.StructLit{P: pos, TypeName: v.TypeName, Fields: fields, TypeArgs: v.TypeArgs, ConstModule: v.ConstModule}
	case *ast.Ident:
		clone := *v
		clone.P = pos
		return &clone
	case *ast.NumberLit:
		return &ast.NumberLit{P: pos, Value: v.Value, Raw: v.Raw, Width: v.Width, IsUnsigned: v.IsUnsigned, ExceedsI64: v.ExceedsI64, Computed: v.Computed}
	case *ast.FloatLit:
		return &ast.FloatLit{P: pos, Value: v.Value, Width: v.Width}
	case *ast.BoolLit:
		return &ast.BoolLit{P: pos, Value: v.Value}
	case *ast.StringLit:
		return &ast.StringLit{P: pos, Value: v.Value}
	case *ast.CharLit:
		return &ast.CharLit{P: pos, Value: v.Value, Raw: v.Raw, IsByte: v.IsByte}
	}
	return src
}

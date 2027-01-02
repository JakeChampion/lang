package checker

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/jakechampion/lang/internal/check/defaultargs"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/stdlib"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/atomics"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

type Error struct {
	Pos     ast.Position
	Span    int
	Note    string
	Msg     string
	Path    string
	ErrCode string
	Fix     *diag.Suggestion
	Related []diag.Label
}

func (e *Error) Error() string          { return fmt.Sprintf("type error at %s: %s", e.Pos, e.Msg) }
func (e *Error) Position() ast.Position { return e.Pos }
func (e *Error) Length() int            { return e.Span }
func (e *Error) Hint() string           { return e.Note }
func (e *Error) File() string           { return e.Path }
func (e *Error) SetFile(p string)       { e.Path = p }
func (e *Error) Code() string           { return e.ErrCode }

func (e *Error) Suggestion() *diag.Suggestion { return e.Fix }
func (e *Error) Labels() []diag.Label {
	if len(e.Related) == 0 {
		return nil
	}
	return append([]diag.Label{{Pos: e.Pos, Length: e.Span, Kind: diag.LabelPrimary}}, e.Related...)
}

var _ diag.FileSetter = (*Error)(nil)

type Info struct {
	// ArrayFieldCopies records primitive COW array fields that cannot retain a resource alias.
	ArrayFieldCopies  map[*ast.FieldAccess]bool
	VarTypes          map[*ast.Var]ast.Type
	Target            string
	IntrinsicCalls    map[*ast.Call]IntrinsicCall
	StatefulHandler   bool
	Locals            map[*ast.FuncDecl][]*ast.Var
	FuncSigs          map[string]*ast.FuncType
	OwnFuncs          map[string][]bool
	TypeHoldsNoHandle func(ast.Type) bool
	// Never holds the functions with the result `never`.
	Never map[string]bool
	// LocalCallees holds each direct call whose callee is a local.
	LocalCallees    map[*ast.Call]bool
	Structs         map[string]*ast.StructDecl
	Enums           map[string]*ast.EnumDecl
	Resources       map[string]*ast.ResourceDecl
	Methods         map[string]string
	TraitMethods    map[string]string
	MethodOwners    map[string][]string
	MethodInsts     map[string][]string
	MethodDeclSites map[string]ast.Position
	// InherentMethods lists each module's inherent declaration of "Type.name"
	// in registration order; a call resolves among the ones its module sees.
	InherentMethods map[string][]InherentMethod
	// the inline-IR `Array.push`, and the built-in string
	MethodSources     map[string]string
	ModuleImports     map[string]map[string]bool
	ModuleReexports   map[string]map[string]bool
	DirectImports     map[string]map[string]bool
	EnumConstructions map[ast.Expr]EnumConstruction
	GenericFuncs      map[string]*ast.FuncDecl
	GenericStructs    map[string]*ast.StructDecl
	Generics          map[string]ast.GenericDecl
	Traits            map[string]*ast.TraitDecl
	Impls             map[string]map[string]bool
	// UnresolvedImpls holds, by simple trait name, each type with an impl or a
	// derive whose trait is unknown. That impl or derive has its E021, so its
	// uses report nothing more.
	UnresolvedImpls map[string]map[string]bool
	ImplDecls       map[string]map[string]*ast.ImplDecl // the declaration of each Impls entry
	ImplTraitArgs   map[string]map[string][]ast.Type
	// LaterImplTraitArgs has the type arguments of each impl after the first
	// of one trait for one type.
	LaterImplTraitArgs  map[string]map[string][][]ast.Type
	ImplForPattern      map[string]map[string]ast.Type
	AssocBindings       map[string]map[string]ast.Type
	AssocConsts         map[string]bool
	TryShapes           map[string]TryShape
	AssocBindingPattern map[string]map[string]ast.Type
	DynCoercions        map[ast.Expr]DynCoercion
	// recheckOpenLocals: a map local settled after a use that the check
	// passed over, so checkTarget checks the program again.
	recheckOpenLocals bool
	// litDefaults undoes each type that the default of a literal gave to a
	// local or a literal. A recheck infers these types again.
	litDefaults []func()
}

// constructsFailure is true when e is a constructor call of the failure variant
// of the `?`-able enum t, or a value block with one in each branch. Such a value
// gives no success type.
func (c *checker) constructsFailure(e ast.Expr, t ast.EnumType) bool {
	switch n := e.(type) {
	case *ast.IfExpr:
		return c.constructsFailure(n.Then, t) && c.constructsFailure(n.Else, t)
	case *ast.MatchExpr:
		return !slices.ContainsFunc(n.Arms, func(arm *ast.MatchExprArm) bool { return !c.constructsFailure(arm.Body, t) })
	case *ast.BlockExpr:
		return n.Tail != nil && c.constructsFailure(n.Tail, t)
	case *ast.Call:
		ed := c.info.Enums[t.Name]
		id, ok := n.Callee.(*ast.Ident)
		return ok && n.IsVariantCall && ed != nil && len(ed.Variants) == 2 && id.Name == ed.Variants[1].Name
	}
	return false
}

// tryOperandWant is the type that `e?` expects of e when want is the type that
// it expects of `e?`: the result type of the function, with want as its success
// type. It is nil when there is no such type.
func (c *checker) tryOperandWant(want ast.Type) ast.Type {
	if want == nil || c.current == nil || c.inferReturns != nil && c.current.ReturnUnannotated {
		return nil
	}
	ret, ok := c.current.ReturnType.(ast.EnumType)
	if !ok {
		return nil
	}
	if wrapped, ok := c.tryEnumWithOk(ret, want); ok {
		return wrapped
	}
	return nil
}

func (c *checker) tryEnumWithOk(t ast.EnumType, ok ast.Type) (ast.EnumType, bool) {
	shape, isTry := c.info.TryShapes[t.Name]
	if !isTry {
		return t, false
	}
	ed, haveDecl := c.info.Enums[t.Name]
	if !haveDecl || len(ed.TypeParams) != len(t.Args) {
		return t, false
	}
	var okParam string
	switch p := shape.Ok.(type) {
	case ast.ParamType:
		okParam = p.Name
	case ast.StructType:
		if len(p.Args) == 0 {
			okParam = p.Name
		}
	}
	if okParam == "" {
		return t, false
	}
	for i, tp := range ed.TypeParams {
		if tp != okParam {
			continue
		}
		args := append([]ast.Type{}, t.Args...)
		args[i] = ok
		return ast.EnumType{Name: t.Name, Args: args}, true
	}
	return t, false
}

func (c *checker) tryPayloadType(t ast.EnumType, payload ast.Type) (ast.Type, bool) {
	ed, ok := c.info.Enums[t.Name]
	if !ok {
		return nil, false
	}
	if len(ed.TypeParams) != len(t.Args) {
		return nil, false
	}
	if len(ed.TypeParams) == 0 {
		return payload, true
	}
	sub := make(map[string]ast.Type, len(ed.TypeParams))
	for i, tp := range ed.TypeParams {
		sub[tp] = t.Args[i]
	}
	return substByName(payload, sub), true
}

func (c *checker) notATryTypeMsg(t ast.Type) string {
	if et, ok := t.(ast.EnumType); ok {
		return fmt.Sprintf("`?` operator requires an Option, a Result, or an `@try` enum, got %s — mark it `@try` to make it one", demangle(et.Name))
	}
	return fmt.Sprintf("`?` operator requires an Option, a Result, or an `@try` enum, got %s", t)
}

func (c *checker) registerTryShape(ed *ast.EnumDecl) {
	if !ed.Try && !builtinEnumDecl(ed) {
		return
	}
	if len(ed.Variants) != 2 {
		c.errfCode(ed.P, "E078",
			"@try enum %s must have exactly two variants — a success variant then a failure variant — but has %d",
			ed.Name, len(ed.Variants))
		return
	}
	success, failure := ed.Variants[0], ed.Variants[1]
	if len(success.Payloads) != 1 {
		c.errfCode(ed.P, "E078",
			"@try enum %s: the success variant %q must carry exactly one payload, but carries %d",
			ed.Name, success.Name, len(success.Payloads))
		return
	}
	if len(failure.Payloads) > 1 {
		c.errfCode(ed.P, "E078",
			"@try enum %s: the failure variant %q must carry at most one payload, but carries %d",
			ed.Name, failure.Name, len(failure.Payloads))
		return
	}
	shape := TryShape{Ok: success.Payloads[0]}
	if len(failure.Payloads) == 1 {
		shape.Residual = failure.Payloads[0]
	}
	c.info.TryShapes[ed.Name] = shape
}

type TryShape struct {
	Ok       ast.Type
	Residual ast.Type
}

type DynCoercion struct {
	Trait  string
	Traits []string
	// Concrete is empty when Type is a type parameter.
	Concrete string
	Type     ast.Type
}

func IsReservedName(name string) bool {
	for _, ed := range builtinEnumDecls() {
		if ed.Name == name {
			return true
		}
	}
	for _, sd := range builtinStructDecls() {
		if sd.Name == name {
			return true
		}
	}
	return false
}

// builtinEnumDecl is true for the Option and Result that no program declares.
func builtinEnumDecl(ed *ast.EnumDecl) bool {
	return (ed.Name == "Option" || ed.Name == "Result") && ed.P == (ast.Position{})
}

func builtinEnumDecls() []*ast.EnumDecl {
	return []*ast.EnumDecl{
		{
			Name:       "Option",
			TypeParams: []string{"T"},
			Variants: []ast.EnumVariant{
				{Name: "Some", Payloads: []ast.Type{ast.ParamType{Name: "T"}}},
				{Name: "None"},
			},
		},
		{
			Name:       "Result",
			TypeParams: []string{"T", "E"},
			Variants: []ast.EnumVariant{
				{Name: "Ok", Payloads: []ast.Type{ast.ParamType{Name: "T"}}},
				{Name: "Err", Payloads: []ast.Type{ast.ParamType{Name: "E"}}},
			},
		},
		{
			Name: "IoError",
			Variants: []ast.EnumVariant{
				{Name: "NotFound", Payloads: []ast.Type{ast.StringType{}}},
				{Name: "PermissionDenied", Payloads: []ast.Type{ast.StringType{}}},
				{Name: "AlreadyExists", Payloads: []ast.Type{ast.StringType{}}},
				{Name: "InvalidUtf8", Payloads: []ast.Type{ast.StringType{}}},
				{Name: "Interrupted"},
				{Name: "Unsupported"},
				{Name: "Other", Payloads: []ast.Type{ast.StringType{}, ast.StringType{}, ast.NumberType{}}},
			},
		},
		{
			Name: "Body",
			Variants: []ast.EnumVariant{
				{Name: "BodyText", Payloads: []ast.Type{ast.StringType{}}},
				{Name: "BodyBytes", Payloads: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}}},
				{Name: "BodyStream", Payloads: []ast.Type{ast.StructType{Name: "ByteStream"}}},
				{Name: "BodyFile", Payloads: []ast.Type{ast.StringType{}}},
				{Name: "BodyChunks", Payloads: []ast.Type{ast.StructType{Name: "ChunkProducer"}}},
				{Name: "BodyFileRanges", Payloads: []ast.Type{ast.StringType{}, ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}}, ast.ArrayType{Elem: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}}}},
			},
		},
		{
			Name: "StreamFault",
			Variants: []ast.EnumVariant{
				{Name: "StreamTooLarge"},
				{Name: "StreamFramingTooLarge"},
				{Name: "StreamTimeout"},
				{Name: "StreamMalformed"},
				{Name: "StreamCutShort"},
				{Name: "StreamCancelled"},
			},
		},
	}
}

func builtinStructDecls() []*ast.StructDecl {
	return []*ast.StructDecl{
		{
			Name:   "Reader",
			Fields: []ast.Param{{Name: "fd", Type: ast.NumberType{}}},
		},
		{
			Name:   "Writer",
			Fields: []ast.Param{{Name: "fd", Type: ast.NumberType{}}},
		},
		{
			Name:   "Dir",
			Fields: []ast.Param{{Name: "fd", Type: ast.NumberType{}}},
		},
		{
			Name:   "Socket",
			Fields: []ast.Param{{Name: "fd", Type: ast.NumberType{}}},
		},
		{
			Name: "HttpRequest",
			Fields: []ast.Param{
				{Name: "method", Type: ast.StringType{}},
				{Name: "path", Type: ast.StringType{}},
				// `body` is a ByteStream, not a string: an upload is
				{Name: "body", Type: ast.StructType{Name: "ByteStream"}},
				// trailers@+24; ByteStream and HeaderMap are each a 4-byte
				{Name: "headers", Type: ast.StructType{Name: "HeaderMap"}},
				{Name: "trailers", Type: ast.StructType{Name: "HeaderMap"}},
			},
		},
		{
			Name: "HttpResponse",
			Fields: []ast.Param{
				{Name: "status", Type: ast.NumberType{}},
				{Name: "body", Type: ast.EnumType{Name: "Body"}},
				{Name: "headers", Type: ast.StructType{Name: "HeaderMap"}},
				{Name: "trailers", Type: ast.StructType{Name: "HeaderMap"}},
				{Name: "background", Type: ast.EnumType{Name: "Option", Args: []ast.Type{&ast.FuncType{Params: []ast.Type{}, Result: ast.VoidType{}}}}},
			},
		},
		{
			Name: "HeaderMap",
			Fields: []ast.Param{
				{Name: "names", Type: ast.ArrayType{Elem: ast.StringType{}}},
				{Name: "values", Type: ast.ArrayType{Elem: ast.StringType{}}},
			},
		},
		{
			Name: "ByteStream",
			Fields: []ast.Param{
				{Name: "data", Type: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
				{Name: "pos", Type: ast.NumberType{}},
				{Name: "source", Type: ast.EnumType{Name: "Option", Args: []ast.Type{ast.StructType{Name: "BodySource"}}}},
			},
		},
		{
			Name: "BodySource",
			Fields: []ast.Param{
				{Name: "next", Type: &ast.FuncType{
					Result: ast.EnumType{Name: "Option", Args: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}}},
				}},
				{Name: "fault", Type: ast.StructType{Name: "Cell", Args: []ast.Type{ast.EnumType{Name: "Option", Args: []ast.Type{ast.EnumType{Name: "StreamFault"}}}}}},
				{Name: "send", Type: &ast.FuncType{
					Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
					Result: ast.NumberType{},
				}},
			},
		},
		{
			Name: "ChunkProducer",
			Fields: []ast.Param{
				{Name: "next", Type: &ast.FuncType{
					Params: []ast.Type{ast.NumberType{}},
					Result: ast.EnumType{Name: "Option", Args: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}}},
				}},
				{Name: "idle_ms", Type: ast.NumberType{}},
				{Name: "filler", Type: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
				{Name: "trailers", Type: &ast.FuncType{Params: []ast.Type{}, Result: ast.StructType{Name: "HeaderMap"}}},
			},
		},
		{
			Name: "ProcessResult",
			Fields: []ast.Param{
				{Name: "stdout", Type: ast.StringType{}},
				{Name: "stderr", Type: ast.StringType{}},
				{Name: "exit_code", Type: ast.NumberType{}},
			},
		},
		{
			Name: "FileStat",
			Fields: []ast.Param{
				{Name: "is_file", Type: ast.BoolType{}},
				{Name: "is_dir", Type: ast.BoolType{}},
				{Name: "size", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "mode", Type: ast.NumberType{Width: 32, Signed: false}},
				{Name: "nlink", Type: ast.NumberType{Width: 32, Signed: false}},
				{Name: "uid", Type: ast.NumberType{Width: 32, Signed: false}},
				{Name: "gid", Type: ast.NumberType{Width: 32, Signed: false}},
				{Name: "dev", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "rdev", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "ino", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "blksize", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "blocks", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "atime", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "atime_nsec", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "mtime", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "mtime_nsec", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "ctime", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "ctime_nsec", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "btime", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "btime_nsec", Type: ast.NumberType{Width: 64, Signed: true}},
			},
		},
		{
			Name: "DirEntry",
			Fields: []ast.Param{
				{Name: "name", Type: ast.StringType{}},
				{Name: "ino", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "kind", Type: ast.NumberType{Width: 32, Signed: false}},
			},
		},
		{
			Name: "DirEntryBytes",
			Fields: []ast.Param{
				{Name: "name", Type: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
				{Name: "ino", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "kind", Type: ast.NumberType{Width: 32, Signed: false}},
			},
		},
		{
			Name: "FsStat",
			Fields: []ast.Param{
				{Name: "block_size", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "blocks", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "blocks_free", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "blocks_avail", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "files", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "files_free", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "name_max", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "path_max", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "fs_type", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "fsid", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "frag_size", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "fs_type_name", Type: ast.StringType{}},
			},
		},
		{
			Name: "MountEntry",
			Fields: []ast.Param{
				{Name: "source", Type: ast.StringType{}},
				{Name: "target", Type: ast.StringType{}},
				{Name: "fstype", Type: ast.StringType{}},
				{Name: "dev", Type: ast.NumberType{Width: 64, Signed: true}},
			},
		},
		{
			Name: "WinSize",
			Fields: []ast.Param{
				{Name: "rows", Type: ast.NumberType{Width: 64, Signed: true}},
				{Name: "cols", Type: ast.NumberType{Width: 64, Signed: true}},
			},
		},
		{
			Name: "Pipe",
			Fields: []ast.Param{
				{Name: "r", Type: ast.StructType{Name: "Reader"}},
				{Name: "w", Type: ast.StructType{Name: "Writer"}},
			},
		},
		{
			Name: "Pty",
			Fields: []ast.Param{
				{Name: "r", Type: ast.StructType{Name: "Reader"}},
				{Name: "w", Type: ast.StructType{Name: "Writer"}},
				{Name: "slave", Type: ast.StructType{Name: "Reader"}},
			},
		},
		{Name: "Map", TypeParams: []string{"K", "V"}},
		{Name: "Cell", TypeParams: []string{"T"}},
	}
}

func Check(prog *ast.Program) (*Info, error) {
	return CheckContext(context.Background(), prog)
}

func CheckTarget(prog *ast.Program, target string) (*Info, error) {
	return checkTarget(context.Background(), prog, target)
}

func CheckContext(ctx context.Context, prog *ast.Program) (*Info, error) {
	return checkTarget(ctx, prog, "")
}

func checkTarget(ctx context.Context, prog *ast.Program, target string) (*Info, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if hasHandleDecl(prog) {
		adaptResultHandler(prog)
	}
	if targetHasEnv(target) {
		configFromEnv(prog)
	}
	expandVecImpls(prog)
	info, err := checkImpl(ctx, prog, target)
	if info != nil && info.recheckOpenLocals {
		for _, undo := range info.litDefaults {
			undo()
		}
		info, err = checkImpl(ctx, prog, target)
	}
	if info != nil {
		info.Target = target
	}
	return info, err
}

func targetHasEnv(target string) bool {
	d := platforms.ForTarget(target)
	return d == nil || slices.Contains(d.Capabilities, "env")
}

// configFromEnv makes each config_get of the standard library a call of env. A
// config_get of a program keeps its name, because the program gets E097 for it.
func configFromEnv(prog *ast.Program) {
	for _, d := range prog.Funcs {
		if !strings.HasPrefix(d.BodyModule(), "stdlib://") {
			continue
		}
		ast.Walk(d, func(n ast.Node) bool {
			if call, ok := n.(*ast.Call); ok {
				if id, ok := call.Callee.(*ast.Ident); ok && id.Name == "config_get" {
					call.SourceCallee = id.Name
					id.Name = "env"
				}
			}
			return true
		})
	}
}

func targetSupervises(target string) bool {
	d := platforms.ForTarget(target)
	return d == nil || slices.Contains(d.Capabilities, "proc")
}

const WasiHTTPStatefulHandler = "a wasi:http handler takes `(req, plat)` and no state: the proxy world starts a fresh instance for every request, so nothing carries from one to the next; build a stateful handler for a native target"

const WasiHTTPLifecycleHook = "a wasi:http proxy does not run `%s`; its entry point is `handle(req, plat)`"

const HandlerNeedsServe = "a top-level `handle` requires `std/serve`: add `import \"std/serve\";`"

func wasiHTTPHandlerShape(n int) string {
	if n == 3 {
		return WasiHTTPStatefulHandler
	}
	return fmt.Sprintf("a wasi:http handler takes `(req, plat)`; this `handle` takes %d parameter(s)", n)
}

func checkImpl(ctx context.Context, prog *ast.Program, target string) (*Info, error) {
	supervised := targetSupervises(target)
	wasiHTTP := target == "wasm32-wasi-http"
	userEnums := map[string]*ast.EnumDecl{}
	for _, ed := range prog.Enums {
		userEnums[ed.Name] = ed
	}
	userStructs := map[string]*ast.StructDecl{}
	for _, sd := range prog.Structs {
		userStructs[sd.Name] = sd
	}
	var shadowedEnums []*ast.EnumDecl
	var shadowedStructs []*ast.StructDecl
	shadow := func(name string) bool {
		if ed, ok := userEnums[name]; ok && ed.P != (ast.Position{}) {
			shadowedEnums = append(shadowedEnums, ed)
			return true
		}
		if sd, ok := userStructs[name]; ok && sd.P != (ast.Position{}) {
			shadowedStructs = append(shadowedStructs, sd)
			return true
		}
		return false
	}
	{
		var inject []*ast.EnumDecl
		for _, ed := range builtinEnumDecls() {
			if shadow(ed.Name) {
				continue
			}
			if existing, dup := userEnums[ed.Name]; dup && existing.P == (ast.Position{}) {
				continue
			}
			inject = append(inject, ed)
		}
		if len(inject) > 0 {
			prog.Enums = append(inject, prog.Enums...)
		}
	}
	{
		var inject []*ast.StructDecl
		for _, sd := range builtinStructDecls() {
			if shadow(sd.Name) {
				continue
			}
			if existing, dup := userStructs[sd.Name]; dup && existing.P == (ast.Position{}) {
				continue
			}
			inject = append(inject, sd)
		}
		if len(inject) > 0 {
			prog.Structs = append(inject, prog.Structs...)
		}
	}
	c := &checker{
		funcSources: map[string]string{},
		entryModule: prog.EntryModule,
		info: &Info{
			VarTypes:            map[*ast.Var]ast.Type{},
			Locals:              map[*ast.FuncDecl][]*ast.Var{},
			FuncSigs:            map[string]*ast.FuncType{},
			Structs:             map[string]*ast.StructDecl{},
			Enums:               map[string]*ast.EnumDecl{},
			Resources:           map[string]*ast.ResourceDecl{},
			Methods:             map[string]string{},
			TraitMethods:        map[string]string{},
			MethodOwners:        map[string][]string{},
			MethodInsts:         map[string][]string{},
			MethodDeclSites:     map[string]ast.Position{},
			InherentMethods:     map[string][]InherentMethod{},
			MethodSources:       map[string]string{},
			ModuleImports:       prog.ModuleImports,
			ModuleReexports:     prog.ModuleReexports,
			DirectImports:       prog.DirectImports,
			GenericFuncs:        map[string]*ast.FuncDecl{},
			GenericStructs:      map[string]*ast.StructDecl{},
			Generics:            map[string]ast.GenericDecl{},
			Traits:              map[string]*ast.TraitDecl{},
			Impls:               map[string]map[string]bool{},
			ImplDecls:           map[string]map[string]*ast.ImplDecl{},
			ImplTraitArgs:       map[string]map[string][]ast.Type{},
			LaterImplTraitArgs:  map[string]map[string][][]ast.Type{},
			ImplForPattern:      map[string]map[string]ast.Type{},
			AssocBindings:       map[string]map[string]ast.Type{},
			AssocConsts:         map[string]bool{},
			TryShapes:           map[string]TryShape{},
			AssocBindingPattern: map[string]map[string]ast.Type{},
		},
		variantOf:            map[string][]variantRef{},
		shadowedGenericCalls: map[*ast.Call]bool{},
	}
	if prog.LoadedStdlibPaths != nil && !prog.LoadedStdlibPaths["stdlib://core/map.fern"] {
		c.requireMapImport = true
	}
	for _, ed := range shadowedEnums {
		c.errfCode(ed.P, "E010", "enum %q is a reserved built-in name and cannot be redeclared", ed.Name)
	}
	for _, sd := range shadowedStructs {
		c.errfCode(sd.P, "E010", "struct %q is a reserved built-in name and cannot be redeclared", sd.Name)
	}
	// Reserved names invalidate the namespace before signature resolution.
	if len(shadowedEnums)+len(shadowedStructs) > 0 {
		sourceNamed(prog, c.errors)
		return c.info, diag.Errors(c.errors)
	}
	for _, fe := range defaultargs.Fill(prog) {
		c.errfCode(fe.Pos, fe.Code, "%s", fe.Msg)
	}

	for _, sd := range prog.Structs {
		if _, dup := c.info.Structs[sd.Name]; dup {
			c.report(sd.SourceModule, sd.P, "E006", fmt.Sprintf("struct %q redeclared", sd.Name))
			continue
		}
		seen := map[string]bool{}
		for _, f := range sd.Fields {
			if seen[f.Name] {
				c.errfCode(sd.P, "E007", "duplicate field %q in struct %s", f.Name, sd.Name)
			}
			seen[f.Name] = true
		}
		c.info.Structs[sd.Name] = sd
		if len(sd.TypeParams) > 0 && !isRuntimeGenericStruct(sd.Name) {
			c.info.GenericStructs[sd.Name] = sd
			c.info.Generics[sd.Name] = sd
		}
	}

	c.reportExpandingTypes(prog)

	for _, ed := range prog.Enums {
		if _, dup := c.info.Enums[ed.Name]; dup {
			c.report(ed.SourceModule, ed.P, "E006", fmt.Sprintf("enum %q redeclared", ed.Name))
			continue
		}
		c.info.Enums[ed.Name] = ed
		seen := map[string]bool{}
		for i := range ed.Variants {
			v := &ed.Variants[i]
			if seen[v.Name] {
				c.errfCode(v.P, "E017", "duplicate variant %q in enum %s", v.Name, ed.Name)
				continue
			}
			seen[v.Name] = true
			c.variantOf[v.Name] = append(c.variantOf[v.Name], variantRef{
				enumName:  ed.Name,
				index:     i,
				payloads:  v.Payloads,
				srcModule: ed.SourceModule,
			})
		}
		c.registerTryShape(ed)
	}

	for _, rd := range prog.Resources {
		if _, dup := c.info.Resources[rd.Name]; dup {
			c.report(rd.SourceModule, rd.P, "E006", fmt.Sprintf("resource %q redeclared", rd.Name))
			continue
		}
		if _, isStruct := c.info.Structs[rd.Name]; isStruct {
			c.report(rd.SourceModule, rd.P, "E006", fmt.Sprintf("resource %q conflicts with a struct of the same name", rd.Name))
			continue
		}
		if _, isEnum := c.info.Enums[rd.Name]; isEnum {
			c.report(rd.SourceModule, rd.P, "E006", fmt.Sprintf("resource %q conflicts with an enum of the same name", rd.Name))
			continue
		}
		c.info.Resources[rd.Name] = rd
	}

	c.traitNames = desugarTraitParams(prog)

	for _, fn := range prog.Funcs {
		if fn.Receiver == nil {
			continue
		}
		var vars []string
		seen := map[string]bool{}
		for _, tp := range fn.TypeParams {
			seen[tp] = true
		}
		c.collectFreeTypeVars(fn.Receiver.Type, &vars, seen, fn.SourceModule)
		fn.TypeParams = receiverOrdered(fn.Receiver.Type, append(vars, fn.TypeParams...))
	}

	c.consts = map[string]*ast.ConstDecl{}
	c.constTypes = map[string]ast.Type{}
	c.constBusy = map[string]bool{}
	for _, cd := range prog.FoldedConsts {
		c.consts[cd.Name] = cd
	}
	for _, cd := range prog.Consts {
		c.consts[cd.Name] = cd
	}
	c.constNames = constNamesInOrder(prog)

	c.resolveTypeNames(prog)

	c.validateKnownTypes(prog)

	c.info.FuncSigs["putchar"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["print"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["write"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["eprint"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["args"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.ArrayType{Elem: ast.StringType{}},
	}
	c.info.FuncSigs["set_args"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.StringType{}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["environ"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.ArrayType{Elem: ast.StringType{}},
	}
	c.info.FuncSigs["env"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Option", Args: []ast.Type{ast.StringType{}}},
	}
	c.info.FuncSigs["config_get"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Option", Args: []ast.Type{ast.StringType{}}},
	}
	c.info.FuncSigs["exit"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.VoidType{},
	}
	bufH := ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}
	c.info.FuncSigs["buf_new"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: bufH,
	}
	c.info.FuncSigs["buf_push"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.StringType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_range"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.StringType{}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_bytes_range"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_base64"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_base32"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_decode_base32"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["buf_push_mapped"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.StringType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_bytes_mapped"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_filtered"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.StringType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_bytes_filtered"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_expanded"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.StringType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_bytes_expanded"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_byte"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_u64"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.NumberType{Width: 64, Signed: false}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_push_decimal"] = &ast.FuncType{
		Params: []ast.Type{bufH, ast.NumberType{Width: 64, Signed: false}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_len"] = &ast.FuncType{
		Params: []ast.Type{bufH},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["buf_take"] = &ast.FuncType{
		Params: []ast.Type{bufH},
		Result: ast.StringType{},
	}
	c.info.FuncSigs["buf_take_bytes"] = &ast.FuncType{
		Params: []ast.Type{bufH},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
	}
	c.info.FuncSigs["buf_free"] = &ast.FuncType{
		Params: []ast.Type{bufH},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["buf_clear"] = &ast.FuncType{
		Params: []ast.Type{bufH},
		Result: ast.VoidType{},
	}
	u8ArrType := ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}
	c.info.FuncSigs["__rc_inc"] = &ast.FuncType{
		Params: []ast.Type{u8ArrType},
		Result: u8ArrType,
	}
	c.info.FuncSigs["__rc_dec"] = &ast.FuncType{
		Params: []ast.Type{u8ArrType},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__rc_get"] = &ast.FuncType{
		Params: []ast.Type{u8ArrType},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__rc_underflow_count"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__arr_push_shared_count"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__arr_push_shared_bytes"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["__map_hash_seed"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__heap_bump_bytes"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["__stack_left"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["__alloc_len"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__heap_alloc_count"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	for _, n := range []string{"__ct_secret", "__ct_public"} {
		c.info.FuncSigs[n] = &ast.FuncType{
			Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}},
			Result: ast.VoidType{},
		}
	}
	u8View := ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}
	u8Arr := ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}
	c.info.FuncSigs["__bytes_owned"] = &ast.FuncType{Params: []ast.Type{u8View}, Result: u8Arr}
	rangeBound := ast.NumberType{Width: 32, Signed: true}
	c.info.FuncSigs["__bytes_range"] = &ast.FuncType{Params: []ast.Type{u8View, rangeBound, rangeBound}, Result: u8Arr}
	c.info.FuncSigs["__bytes_into"] = &ast.FuncType{Params: []ast.Type{u8Arr, rangeBound, u8View, rangeBound, rangeBound}, Result: u8Arr}
	c.info.FuncSigs["__aes_expand_key"] = &ast.FuncType{Params: []ast.Type{u8View}, Result: u8Arr}
	c.info.FuncSigs["__aes_ctr32"] = &ast.FuncType{Params: []ast.Type{u8View, u8View, u8View}, Result: u8Arr}
	c.info.FuncSigs["__aes_dec_blocks"] = &ast.FuncType{Params: []ast.Type{u8View, u8View}, Result: u8Arr}
	c.info.FuncSigs["__ghash"] = &ast.FuncType{Params: []ast.Type{u8View, u8View, u8View}, Result: u8Arr}
	u64 := ast.NumberType{Width: 64, Signed: false}
	for _, n := range []string{"__aes_gcm_seal_into", "__aes_gcm_open_into"} {
		c.info.FuncSigs[n] = &ast.FuncType{Params: []ast.Type{u8View, u8View, u8View, u64, u8Arr, rangeBound, rangeBound, rangeBound, rangeBound}, Result: u8Arr}
	}
	c.info.FuncSigs["__chacha20_xor_into"] = &ast.FuncType{Params: []ast.Type{u8View, u8View, u8Arr, rangeBound, rangeBound}, Result: u8Arr}
	c.info.FuncSigs["__sha256_hw_digest_block"] = &ast.FuncType{Params: []ast.Type{u8Arr, u8View}, Result: u8Arr}
	c.info.FuncSigs["__poly1305_blocks"] = &ast.FuncType{Params: []ast.Type{u8Arr, u8View, rangeBound, rangeBound}, Result: u8Arr}
	for _, n := range []string{"__chacha20_poly1305_seal_into", "__chacha20_poly1305_open_into"} {
		c.info.FuncSigs[n] = &ast.FuncType{Params: []ast.Type{u8View, u8View, u8Arr, rangeBound, rangeBound, rangeBound, rangeBound}, Result: u8Arr}
	}
	limbView := ast.SliceType{Elem: ast.NumberType{Width: 64, Signed: true}}
	limbArr := ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}}
	c.info.FuncSigs["__mont_mul"] = &ast.FuncType{Params: []ast.Type{limbView, limbView, limbView}, Result: limbArr}
	c.info.FuncSigs["__scrypt_block_mix"] = &ast.FuncType{Params: []ast.Type{limbArr, rangeBound, rangeBound, rangeBound, rangeBound}, Result: limbArr}
	f32 := ast.FloatType{Width: 32}
	c.info.FuncSigs["__half_of"] = &ast.FuncType{Params: []ast.Type{ast.SliceType{Elem: f32}}, Result: u8Arr}
	c.info.FuncSigs["__half_rows"] = &ast.FuncType{Params: []ast.Type{u8View, u8View, rangeBound, rangeBound}, Result: ast.ArrayType{Elem: f32}}
	c.info.FuncSigs["__block_rows"] = &ast.FuncType{Params: []ast.Type{u8View, u8View, rangeBound, rangeBound}, Result: ast.ArrayType{Elem: f32}}
	c.info.FuncSigs["__nibble_rows"] = &ast.FuncType{Params: []ast.Type{u8View, u8View, rangeBound, rangeBound}, Result: ast.ArrayType{Elem: f32}}
	c.info.FuncSigs["__bf16_rows"] = &ast.FuncType{Params: []ast.Type{ast.SliceType{Elem: f32}, u8View, rangeBound, rangeBound}, Result: ast.ArrayType{Elem: f32}}
	for _, n := range []string{"__attend_dots", "__attend_sums"} {
		f32View := ast.SliceType{Elem: f32}
		c.info.FuncSigs[n] = &ast.FuncType{Params: []ast.Type{f32View, f32View, rangeBound, rangeBound, rangeBound}, Result: ast.ArrayType{Elem: f32}}
	}
	c.info.FuncSigs["__sha256_hw"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.BoolType{}}
	c.info.FuncSigs["__sha256_hw_blocks"] = &ast.FuncType{Params: []ast.Type{u8View, u8View}, Result: u8Arr}
	c.info.FuncSigs["__sha1_hw"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.BoolType{}}
	c.info.FuncSigs["__sha1_hw_blocks"] = &ast.FuncType{Params: []ast.Type{u8View, u8View}, Result: u8Arr}
	c.info.FuncSigs["__sha1x8_hw"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.BoolType{}}
	c.info.FuncSigs["__sha1x8_hw_blocks"] = &ast.FuncType{Params: []ast.Type{u8View, u8View}, Result: u8Arr}
	c.info.FuncSigs["__sha256x8_hw"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.BoolType{}}
	c.info.FuncSigs["__sha256x8_hw_blocks"] = &ast.FuncType{Params: []ast.Type{u8View, u8View}, Result: u8Arr}
	for _, n := range []string{"__clz32", "__ctz32", "__popcount32"} {
		c.info.FuncSigs[n] = &ast.FuncType{
			Params: []ast.Type{ast.NumberType{Width: 32, Signed: false}},
			Result: ast.NumberType{Width: 32, Signed: true},
		}
	}
	for _, n := range []string{"__clz64", "__ctz64", "__popcount64"} {
		c.info.FuncSigs[n] = &ast.FuncType{
			Params: []ast.Type{ast.NumberType{Width: 64, Signed: false}},
			Result: ast.NumberType{Width: 32, Signed: true},
		}
	}
	c.info.FuncSigs["__mulhi_u64"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: false}, ast.NumberType{Width: 64, Signed: false}},
		Result: ast.NumberType{Width: 64, Signed: false},
	}
	c.info.FuncSigs["__memchr"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__count_byte_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8}}, ast.NumberType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__count_below_u64"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 64}}, ast.NumberType{Width: 64}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__sum_bytes_array"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8}}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	for _, name := range []string{"__crc32_cksum_array", "__crc32_ieee_array"} {
		c.info.FuncSigs[name] = &ast.FuncType{
			Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}, ast.SliceType{Elem: ast.NumberType{Width: 8}}},
			Result: ast.NumberType{Width: 32, Signed: true},
		}
	}
	c.info.FuncSigs["__bsd_sum_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8}}, ast.NumberType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__memchr_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__rmemchr_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__mismatch_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8}}, ast.NumberType{}, ast.SliceType{Elem: ast.NumberType{Width: 8}}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__mismatch_bytes_str"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8}}, ast.NumberType{}, ast.StringType{}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__ascii_run"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__scan_set"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__scan_masks"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__scan_masks_bytes"] = &ast.FuncType{
		Params: []ast.Type{
			ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}},
			ast.NumberType{Width: 32, Signed: true},
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__scan_set_bytes"] = &ast.FuncType{
		Params: []ast.Type{
			ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}},
			ast.NumberType{Width: 32, Signed: true},
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__bsd_sum"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__str_hash"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__count_runs"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__count_runs_bytes"] = &ast.FuncType{
		Params: []ast.Type{
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
			ast.NumberType{Width: 32, Signed: true},
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__rmemchr"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__count_byte"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__sum_bytes"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__scale_f64"] = &ast.FuncType{
		Params: []ast.Type{
			ast.ArrayType{Elem: ast.FloatType{Width: 64}},
			ast.FloatType{Width: 64},
		},
		Result: ast.ArrayType{Elem: ast.FloatType{Width: 64}},
	}
	c.info.FuncSigs["__outer_mul_f64"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.FloatType{Width: 64}}, ast.ArrayType{Elem: ast.FloatType{Width: 64}}},
		Result: ast.ArrayType{Elem: ast.FloatType{Width: 64}},
	}
	c.info.FuncSigs["__inner_mul_add_f64"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.FloatType{Width: 64}}, ast.ArrayType{Elem: ast.FloatType{Width: 64}}, ast.NumberType{}, ast.NumberType{}, ast.NumberType{}, ast.FloatType{Width: 64}},
		Result: ast.ArrayType{Elem: ast.FloatType{Width: 64}},
	}
	c.info.FuncSigs["__crc32_cksum"] = &ast.FuncType{
		Params: []ast.Type{
			ast.NumberType{Width: 32, Signed: true},
			ast.StringType{},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__mismatch"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__heap_mark"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["__heap_release_to"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__worker_region"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["__worker_exit"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__worker_reap"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"},
	}
	c.info.FuncSigs["__worker_unmap"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: 64, Signed: true}, ast.BoolType{}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["__heap_adopt"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: 64, Signed: true}},
		Result: ast.VoidType{},
	}
	i32T := ast.NumberType{}
	for name, sig := range map[string]*ast.FuncType{
		"__task_new":           {Params: []ast.Type{}, Result: i32T},
		"__task_free":          {Params: []ast.Type{i32T}, Result: ast.VoidType{}},
		"__task_cur":           {Params: []ast.Type{}, Result: i32T},
		"__task_enter":         {Params: []ast.Type{i32T, i32T}, Result: ast.VoidType{}},
		"__task_leave":         {Params: []ast.Type{}, Result: i32T},
		"__task_park":          {Params: []ast.Type{ast.ArrayType{Elem: i32T}, i32T}, Result: i32T},
		"__task_wait":          {Params: []ast.Type{i32T}, Result: ast.ArrayType{Elem: i32T}},
		"__task_timeout":       {Params: []ast.Type{i32T}, Result: i32T},
		"__task_park_until":    {Params: []ast.Type{ast.ArrayType{Elem: i32T}, ast.NumberType{Width: 64, Signed: true}}, Result: i32T},
		"__task_until":         {Params: []ast.Type{i32T}, Result: ast.NumberType{Width: 64, Signed: true}},
		"__task_set_ready":     {Params: []ast.Type{i32T, i32T}, Result: ast.VoidType{}},
		"__task_set_cancelled": {Params: []ast.Type{i32T}, Result: ast.VoidType{}},
		"__task_fd_gen":        {Params: []ast.Type{i32T}, Result: i32T},
		"__task_gen":           {Params: []ast.Type{i32T}, Result: i32T},
		"__task_inline":        {Params: []ast.Type{i32T}, Result: i32T},
		"__task_cancelled":     {Params: []ast.Type{}, Result: i32T},
	} {
		c.info.FuncSigs[name] = sig
	}
	c.info.FuncSigs["f32_bits"] = &ast.FuncType{
		Params: []ast.Type{ast.FloatType{Width: 32}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["f32_from_bits"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.FloatType{Width: 32},
	}
	f64ToF64Builtin := &ast.FuncType{
		Params: []ast.Type{ast.FloatType{Width: 64}},
		Result: ast.FloatType{Width: 64},
	}
	c.info.FuncSigs["__sqrt_f64"] = f64ToF64Builtin
	c.info.FuncSigs["__floor_f64"] = f64ToF64Builtin
	c.info.FuncSigs["__ceil_f64"] = f64ToF64Builtin
	c.info.FuncSigs["__round_f64"] = f64ToF64Builtin
	c.info.FuncSigs["__trunc_f64"] = f64ToF64Builtin
	c.info.FuncSigs["__abs_f64"] = f64ToF64Builtin
	c.info.FuncSigs["__fma_f64"] = &ast.FuncType{
		Params: []ast.Type{ast.FloatType{Width: 64}, ast.FloatType{Width: 64}, ast.FloatType{Width: 64}},
		Result: ast.FloatType{Width: 64},
	}
	c.info.FuncSigs["__fma_f32"] = &ast.FuncType{
		Params: []ast.Type{ast.FloatType{Width: 32}, ast.FloatType{Width: 32}, ast.FloatType{Width: 32}},
		Result: ast.FloatType{Width: 32},
	}
	c.registerLaneBuiltins()
	c.info.FuncSigs["f64_bits"] = &ast.FuncType{
		Params: []ast.Type{ast.FloatType{Width: 64}},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["f64_from_bits"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.FloatType{Width: 64},
	}
	c.info.FuncSigs["random_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
	}
	c.info.FuncSigs["random_i32"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	sock := ast.StructType{Name: "Socket"}
	c.info.FuncSigs["tcp_accept"] = &ast.FuncType{
		Params: []ast.Type{sock},
		Result: sock,
	}
	c.info.FuncSigs["tcp_accept_with"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.BoolType{}},
		Result: sock,
	}
	c.info.FuncSigs["tcp_local_port"] = &ast.FuncType{
		Params: []ast.Type{sock},
		Result: ast.NumberType{},
	}
	u8s := ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}
	c.info.FuncSigs["tcp_listen_with"] = &ast.FuncType{
		Params: []ast.Type{u8s, ast.NumberType{}, ast.NumberType{}, ast.BoolType{}},
		Result: sock,
	}
	c.info.FuncSigs["tcp_socket_ctl"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	// tcp_addr_into(fd, peer, out): number — one getsockname, or getpeername
	// when peer, written into out as the 19-byte sender record that
	// udp_recvfrom fills. 19, or -errno.
	c.info.FuncSigs["tcp_addr_into"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.BoolType{}, u8s},
		Result: ast.NumberType{},
	}
	// wasm_name_lookup(name, out): i32 — the addresses of name from
	// wasi:sockets/ip-name-lookup, as 17-byte records in out: the family
	// (4 or 6), then 16 address bytes in network order. The count, or -errno.
	c.info.FuncSigs["wasm_name_lookup"] = &ast.FuncType{
		Params: []ast.Type{u8s, u8s},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["tcp_sendfile"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["tcp_send_buf"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["tcp_connect_with"] = &ast.FuncType{
		Params: []ast.Type{u8s, ast.NumberType{}, ast.BoolType{}},
		Result: sock,
	}
	c.info.FuncSigs["unix_listen"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{}},
		Result: sock,
	}
	c.info.FuncSigs["unix_connect"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: sock,
	}
	c.info.FuncSigs["vsock_connect"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}, ast.NumberType{}},
		Result: sock,
	}
	c.info.FuncSigs["reactor_new"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["reactor_ctl"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}, ast.NumberType{}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["reactor_wait"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{}}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["ring_new"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["ring_ctl"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["ring_wait"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.ArrayType{Elem: ast.NumberType{}}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["ring_recv"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["ring_send_zc"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["tcp_ktls"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.NumberType{}, ast.NumberType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["udp_multicast"] = c.info.FuncSigs["tcp_ktls"]
	c.info.FuncSigs["tcp_recv_into"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["tcp_send_bytes"] = &ast.FuncType{
		Params: []ast.Type{sock, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["tcp_close"] = &ast.FuncType{
		Params: []ast.Type{sock},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__tcp_close_unchecked"] = &ast.FuncType{
		Params: []ast.Type{sock},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__fd_close"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__socket_from_fd"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: sock,
	}
	c.info.FuncSigs["tcp_pollable"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["poll"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{}}, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["timer_fd"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["wasm_timer_pollable"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["wasm_block"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["wasm_poll"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 32, Signed: true}}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["wasm_pollable_drop"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["udp_bind"] = &ast.FuncType{
		Params: []ast.Type{u8s, ast.NumberType{}},
		Result: sock,
	}
	c.info.FuncSigs["udp_bind_with"] = &ast.FuncType{
		Params: []ast.Type{u8s, ast.NumberType{}, ast.BoolType{}},
		Result: sock,
	}
	c.info.FuncSigs["udp_bind_shared"] = &ast.FuncType{
		Params: []ast.Type{u8s, ast.NumberType{}},
		Result: sock,
	}
	c.info.FuncSigs["udp_connect"] = &ast.FuncType{
		Params: []ast.Type{sock, u8s, ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["udp_sendto"] = &ast.FuncType{
		Params: []ast.Type{sock, u8s, ast.NumberType{}, ast.StringType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["udp_sendto_bytes"] = &ast.FuncType{
		Params: []ast.Type{sock, u8s, ast.NumberType{}, u8s},
		Result: ast.NumberType{},
	}
	// udp_sendmmsg(sock, addrs, data, lens): sendmmsg. addrs holds one 19-byte
	// address per message as udp_recvfrom writes it, or nothing for a
	// connected socket; data holds every message's bytes in order; lens holds
	// three words per message: its byte count, its UDP_SEGMENT size (0 for one
	// datagram) and its TOS byte (0 for none). Messages sent, or -errno.
	c.info.FuncSigs["udp_sendmmsg"] = &ast.FuncType{
		Params: []ast.Type{sock, u8s, u8s, ast.ArrayType{Elem: ast.NumberType{}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["udp_recvfrom"] = &ast.FuncType{
		Params: []ast.Type{sock, u8s, u8s},
		Result: ast.NumberType{},
	}
	// udp_recvmmsg(sock, buf, froms, lens): recvmmsg. lens holds three words
	// per message slot, buf is split evenly across the slots, and froms takes
	// one 19-byte address per message. The call fills, per message received,
	// its byte count, its UDP_GRO segment size (0 for a plain datagram) and
	// its TOS byte (0 unless the socket asked for it). Messages received, at
	// least one, or -errno.
	c.info.FuncSigs["udp_recvmmsg"] = &ast.FuncType{
		Params: []ast.Type{sock, u8s, u8s, ast.ArrayType{Elem: ast.NumberType{}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["read_file"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["read_file_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["write_file"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["write_file_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{ast.VoidType{}, ast.EnumType{Name: "IoError"}}},
	}
	c.info.FuncSigs["write_file_exec"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	readerType := ast.StructType{Name: "Reader"}
	writerType := ast.StructType{Name: "Writer"}
	ioErrType := ast.EnumType{Name: "IoError"}
	voidIoResult := ast.EnumType{Name: "Result", Args: []ast.Type{ast.VoidType{}, ioErrType}}
	c.info.FuncSigs["open_reader"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{readerType, ioErrType}},
	}
	c.info.FuncSigs["open_writer"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{writerType, ioErrType}},
	}
	c.info.FuncSigs["open_appender"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{writerType, ioErrType}},
	}
	c.info.FuncSigs["open_exclusive"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{writerType, ioErrType}},
	}
	c.info.FuncSigs["open_reader_with"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{readerType, ioErrType}},
	}
	c.info.FuncSigs["open_writer_with"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{writerType, ioErrType}},
	}
	c.info.FuncSigs["reader_from_fd"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{readerType, ioErrType}},
	}
	c.info.FuncSigs["now_unix_ms"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["monotonic_ns"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["now_ns"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["clock_resolution"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["clock_set"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: 64, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["sleep_ms"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["sleep_ns"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["proc_fork"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["proc_waitpid_nohang"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["proc_waitpid_status"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["proc_wait_any"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["proc_wait_any_nohang"] = c.info.FuncSigs["proc_wait_any"]
	c.info.FuncSigs["proc_exec_as"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.ArrayType{Elem: ast.StringType{}}, ast.ArrayType{Elem: ast.StringType{}}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["pipe"] = &ast.FuncType{
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{ast.StructType{Name: "Pipe"}, ioErrType}},
	}
	c.info.FuncSigs["pty_open"] = &ast.FuncType{
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{ast.StructType{Name: "Pty"}, ioErrType}},
	}
	c.info.FuncSigs["proc_new_session"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["statfs"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StructType{Name: "FsStat"},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["mounts"] = &ast.FuncType{
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.StructType{Name: "MountEntry"}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["sysctl"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 32, Signed: true}}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["rlimit_nofile"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["disable_core_dumps"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.BoolType{},
	}
	c.info.FuncSigs["prctl_query"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	i64 := ast.NumberType{Width: 64, Signed: true}
	c.info.FuncSigs["secret_map"] = &ast.FuncType{Params: []ast.Type{i64}, Result: i64}
	c.info.FuncSigs["secret_lock"] = &ast.FuncType{Params: []ast.Type{i64, i64}, Result: i64}
	c.info.FuncSigs["secret_unmap"] = &ast.FuncType{Params: []ast.Type{i64, i64}, Result: i64}
	c.info.FuncSigs["process_alive"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.BoolType{},
	}
	c.info.FuncSigs["signal_send"] = &ast.FuncType{
		Params: []ast.Type{
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["set_process_group"] = &ast.FuncType{
		Params: []ast.Type{
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["temp_dir"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["read_dir_bytes"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}}, Result: ast.EnumType{Name: "Result", Args: []ast.Type{ast.ArrayType{Elem: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}}, ast.EnumType{Name: "IoError"}}}}
	c.info.FuncSigs["read_dir"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.StringType{}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["read_dir_all"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.StringType{}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["read_dir_ino"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.StructType{Name: "DirEntry"}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["read_dir_ino_all"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.StructType{Name: "DirEntry"}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	for _, name := range []string{"read_dir_ino_bytes", "read_dir_ino_all_bytes"} {
		c.info.FuncSigs[name] = &ast.FuncType{
			Params: []ast.Type{ast.StringType{}},
			Result: ast.EnumType{Name: "Result", Args: []ast.Type{
				ast.ArrayType{Elem: ast.StructType{Name: "DirEntryBytes"}},
				ast.EnumType{Name: "IoError"},
			}},
		}
	}
	c.info.FuncSigs["stat"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StructType{Name: "FileStat"},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["lstat"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StructType{Name: "FileStat"},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["access"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["geteuid"] = &ast.FuncType{
		Params: nil,
		Result: ast.NumberType{Width: 32, Signed: false},
	}
	c.info.FuncSigs["getegid"] = &ast.FuncType{
		Params: nil,
		Result: ast.NumberType{Width: 32, Signed: false},
	}
	c.info.FuncSigs["__account_entry"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}, ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}},
		Result: ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"},
	}
	c.info.FuncSigs["getuid"] = &ast.FuncType{
		Params: nil,
		Result: ast.NumberType{Width: 32, Signed: false},
	}
	c.info.FuncSigs["getgid"] = &ast.FuncType{
		Params: nil,
		Result: ast.NumberType{Width: 32, Signed: false},
	}
	c.info.FuncSigs["getgroups"] = &ast.FuncType{
		Params: nil,
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}},
	}
	c.info.FuncSigs["hostname"] = &ast.FuncType{
		Params: nil,
		Result: ast.StringType{},
	}
	c.info.FuncSigs["uname_field"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.StringType{},
	}
	c.info.FuncSigs["getcwd"] = &ast.FuncType{
		Params: nil,
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["chdir"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["chroot"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["setgroups"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["setgid"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["setuid"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 64, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["cpu_count"] = &ast.FuncType{
		Params: nil,
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["signal_ignore"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["signal_default"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["signal_catch"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["signal_taken"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.BoolType{},
	}
	c.info.FuncSigs["signal_catch_interrupting"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["signal_raise"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["signal_mask"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}, ast.NumberType{Width: 64, Signed: true}},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["signal_disposition"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["remove_file"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["create_dir_all"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["create_dir"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["remove_dir"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["create_link"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["clone_file"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["create_symlink"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["read_link_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.EnumType{Name: "IoError"}}},
	}
	c.info.FuncSigs["read_link"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	// map_file_unchecked(path): Result[string, IoError] — the bytes of the
	// file with no UTF-8 check, so a call must be inside `unsafe`. A
	// regular file with bytes is mapped read-only on a native target, and
	// the last release of the string unmaps it. Another file is read.
	c.info.FuncSigs["map_file_unchecked"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["getxattr"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["lgetxattr"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StringType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	for _, name := range []string{"setxattr", "lsetxattr"} {
		c.info.FuncSigs[name] = &ast.FuncType{
			Params: []ast.Type{ast.StringType{}, ast.StringType{}, ast.StringType{}},
			Result: ast.EnumType{Name: "Result", Args: []ast.Type{
				ast.VoidType{},
				ast.EnumType{Name: "IoError"},
			}},
		}
	}
	for _, name := range []string{"getxattr_bytes", "lgetxattr_bytes"} {
		c.info.FuncSigs[name] = &ast.FuncType{
			Params: []ast.Type{ast.StringType{}, ast.StringType{}},
			Result: ast.EnumType{Name: "Result", Args: []ast.Type{
				ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.EnumType{Name: "IoError"},
			}},
		}
	}
	for _, name := range []string{"listxattr", "llistxattr"} {
		c.info.FuncSigs[name] = &ast.FuncType{
			Params: []ast.Type{ast.StringType{}},
			Result: ast.EnumType{Name: "Result", Args: []ast.Type{
				ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.EnumType{Name: "IoError"},
			}},
		}
	}
	for _, name := range []string{"setxattr_bytes", "lsetxattr_bytes"} {
		c.info.FuncSigs[name] = &ast.FuncType{
			Params: []ast.Type{ast.StringType{}, ast.StringType{}, ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
			Result: ast.EnumType{Name: "Result", Args: []ast.Type{
				ast.VoidType{}, ast.EnumType{Name: "IoError"},
			}},
		}
	}
	c.info.FuncSigs["rename"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["rename_noreplace"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["rename_exchange"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["chmod"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["chmod_at"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 32, Signed: true}, ast.BoolType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["truncate"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{Width: 64, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["mknod"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["chown_at"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 32, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
			ast.BoolType{},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["set_file_times"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.NumberType{Width: 64, Signed: true},
			ast.NumberType{Width: 64, Signed: true},
			ast.NumberType{Width: 64, Signed: true},
			ast.NumberType{Width: 64, Signed: true},
			ast.NumberType{Width: 32, Signed: true},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["umask"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["priority"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{Width: 32, Signed: true},
	}
	c.info.FuncSigs["set_priority"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: 32, Signed: true}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["remove_dir_all"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{},
			ast.EnumType{Name: "IoError"},
		}},
	}
	procResult := ast.StructType{Name: "ProcessResult"}
	c.info.FuncSigs["subprocess"] = &ast.FuncType{
		Params: []ast.Type{
			ast.StringType{},
			ast.ArrayType{Elem: ast.StringType{}},
			ast.StringType{},
		},
		Result: procResult,
	}
	c.info.FuncSigs["stdin"] = &ast.FuncType{Params: []ast.Type{}, Result: readerType}
	c.info.FuncSigs["stdout"] = &ast.FuncType{Params: []ast.Type{}, Result: writerType}
	c.info.FuncSigs["stderr"] = &ast.FuncType{Params: []ast.Type{}, Result: writerType}
	c.info.FuncSigs["isatty"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.BoolType{},
	}
	c.info.FuncSigs["window_size"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StructType{Name: "WinSize"},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["set_window_size"] = &ast.FuncType{
		Params: []ast.Type{
			ast.NumberType{}, ast.NumberType{}, ast.NumberType{},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{}, ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["set_extproc"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}, ast.BoolType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{}, ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["termios_get"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}},
			ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["termios_set"] = &ast.FuncType{
		Params: []ast.Type{
			ast.NumberType{},
			ast.NumberType{},
			ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}},
		},
		Result: ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.VoidType{}, ast.EnumType{Name: "IoError"},
		}},
	}
	c.info.FuncSigs["target_os"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.StringType{},
	}
	c.info.FuncSigs["target_arch"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.StringType{},
	}
	registerStructMethod := func(structName, methodName string, params []ast.Type, result ast.Type) {
		mangled := "__method_" + structName + "_" + methodName
		c.info.Methods[structName+"."+methodName] = mangled
		fullParams := append([]ast.Type{ast.StructType{Name: structName}}, params...)
		c.info.FuncSigs[mangled] = &ast.FuncType{Params: fullParams, Result: result}
	}
	registerStructMethod("Reader", "read_chunk", []ast.Type{ast.NumberType{}},
		ast.EnumType{Name: "Result", Args: []ast.Type{ast.StringType{}, ioErrType}})
	registerStructMethod("Reader", "read_chunk_bytes", []ast.Type{ast.NumberType{}},
		ast.EnumType{Name: "Result", Args: []ast.Type{u8s, ioErrType}})
	registerStructMethod("Reader", "close", nil, voidIoResult)
	fileStatResult := ast.EnumType{Name: "Result", Args: []ast.Type{
		ast.StructType{Name: "FileStat"}, ioErrType}}
	registerStructMethod("Reader", "stat", nil, fileStatResult)
	dirType := ast.StructType{Name: "Dir"}
	dirResult := ast.EnumType{Name: "Result", Args: []ast.Type{dirType, ioErrType}}
	c.info.FuncSigs["open_dir"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}}, Result: dirResult}
	registerStructMethod("Dir", "open_dir", []ast.Type{ast.StringType{}}, dirResult)
	readerResult := ast.EnumType{Name: "Result", Args: []ast.Type{ast.StructType{Name: "Reader"}, ioErrType}}
	writerResult := ast.EnumType{Name: "Result", Args: []ast.Type{ast.StructType{Name: "Writer"}, ioErrType}}
	openFlags := ast.NumberType{Width: 32, Signed: true}
	registerStructMethod("Dir", "open_reader", []ast.Type{ast.StringType{}}, readerResult)
	registerStructMethod("Dir", "open_writer", []ast.Type{ast.StringType{}}, writerResult)
	registerStructMethod("Dir", "open_reader_with", []ast.Type{ast.StringType{}, openFlags}, readerResult)
	registerStructMethod("Dir", "open_writer_with", []ast.Type{ast.StringType{}, openFlags}, writerResult)
	registerStructMethod("Dir", "entries_bytes", nil, ast.EnumType{Name: "Result", Args: []ast.Type{ast.ArrayType{Elem: u8s}, ioErrType}})
	registerStructMethod("Dir", "entries_ino", nil, ast.EnumType{Name: "Result", Args: []ast.Type{ast.ArrayType{Elem: ast.StructType{Name: "DirEntry"}}, ioErrType}})
	registerStructMethod("Dir", "entries_ino_bytes", nil, ast.EnumType{Name: "Result", Args: []ast.Type{ast.ArrayType{Elem: ast.StructType{Name: "DirEntryBytes"}}, ioErrType}})
	registerStructMethod("Dir", "entries", nil,
		ast.EnumType{Name: "Result", Args: []ast.Type{ast.ArrayType{Elem: ast.StringType{}}, ioErrType}})
	registerStructMethod("Dir", "stat", []ast.Type{ast.StringType{}}, fileStatResult)
	registerStructMethod("Dir", "lstat", []ast.Type{ast.StringType{}}, fileStatResult)
	registerStructMethod("Dir", "access", []ast.Type{ast.StringType{}, ast.NumberType{}}, voidIoResult)
	registerStructMethod("Dir", "remove_file", []ast.Type{ast.StringType{}}, voidIoResult)
	registerStructMethod("Dir", "remove_dir", []ast.Type{ast.StringType{}}, voidIoResult)
	registerStructMethod("Dir", "chmod", []ast.Type{ast.StringType{}, ast.NumberType{}, ast.BoolType{}}, voidIoResult)
	registerStructMethod("Dir", "chown", []ast.Type{ast.StringType{}, ast.NumberType{}, ast.NumberType{}, ast.BoolType{}}, voidIoResult)
	registerStructMethod("Dir", "close", nil, voidIoResult)
	registerStructMethod("Writer", "stat", nil, fileStatResult)
	seekResult := ast.EnumType{Name: "Result", Args: []ast.Type{
		ast.NumberType{Width: 64, Signed: true}, ioErrType}}
	registerStructMethod("Reader", "seek",
		[]ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{}}, seekResult)
	registerStructMethod("Writer", "seek",
		[]ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{}}, seekResult)
	registerStructMethod("Reader", "splice_to",
		[]ast.Type{writerType, ast.NumberType{}}, seekResult)
	registerStructMethod("Reader", "copy_range_to",
		[]ast.Type{writerType, ast.NumberType{}}, seekResult)
	flagsResult := ast.EnumType{Name: "Result", Args: []ast.Type{
		ast.NumberType{Width: 64, Signed: true}, ioErrType}}
	registerStructMethod("Reader", "flags", nil, flagsResult)
	registerStructMethod("Writer", "flags", nil, flagsResult)
	registerStructMethod("Reader", "isatty", nil, ast.BoolType{})
	registerStructMethod("Writer", "isatty", nil, ast.BoolType{})
	registerStructMethod("Reader", "dup_onto",
		[]ast.Type{ast.NumberType{}}, voidIoResult)
	registerStructMethod("Writer", "dup_onto",
		[]ast.Type{ast.NumberType{}}, voidIoResult)
	registerStructMethod("Reader", "window_size", nil,
		ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.StructType{Name: "WinSize"}, ioErrType}})
	registerStructMethod("Reader", "set_window_size",
		[]ast.Type{ast.NumberType{}, ast.NumberType{}}, voidIoResult)
	registerStructMethod("Reader", "termios_get", nil,
		ast.EnumType{Name: "Result", Args: []ast.Type{
			ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}}, ioErrType}})
	registerStructMethod("Reader", "termios_set",
		[]ast.Type{ast.NumberType{},
			ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}}}, voidIoResult)
	registerStructMethod("Reader", "set_extproc", []ast.Type{ast.BoolType{}}, voidIoResult)
	registerStructMethod("Writer", "write", []ast.Type{ast.StringType{}}, voidIoResult)
	registerStructMethod("Writer", "splice_forever", []ast.Type{ast.StringType{}}, voidIoResult)
	writeSomeResult := ast.EnumType{Name: "Result", Args: []ast.Type{
		ast.NumberType{Width: 64, Signed: true}, ioErrType}}
	registerStructMethod("Writer", "write_some", []ast.Type{ast.StringType{}}, writeSomeResult)
	bytes := ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}
	registerStructMethod("Writer", "write_bytes", []ast.Type{bytes}, voidIoResult)
	registerStructMethod("Writer", "write_some_bytes", []ast.Type{bytes}, writeSomeResult)
	registerStructMethod("Writer", "close", nil, voidIoResult)
	for _, h := range []string{"Reader", "Writer", "Dir"} {
		registerStructMethod(h, "close_unchecked", nil, voidIoResult)
	}
	registerStructMethod("Writer", "truncate",
		[]ast.Type{ast.NumberType{Width: 64, Signed: true}}, voidIoResult)
	registerStructMethod("Writer", "set_nonblocking", []ast.Type{ast.BoolType{}}, voidIoResult)
	registerStructMethod("Writer", "set_times", []ast.Type{
		ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: 64, Signed: true},
		ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: 64, Signed: true},
		ast.NumberType{Width: 32, Signed: true},
	}, voidIoResult)
	registerStructMethod("Reader", "fsync", nil, voidIoResult)
	registerStructMethod("Writer", "fsync", nil, voidIoResult)
	registerStructMethod("Reader", "fdatasync", nil, voidIoResult)
	registerStructMethod("Writer", "fdatasync", nil, voidIoResult)
	registerStructMethod("Reader", "syncfs", nil, voidIoResult)
	registerStructMethod("Writer", "syncfs", nil, voidIoResult)
	dropCacheArgs := []ast.Type{ast.NumberType{Width: 64, Signed: true}, ast.NumberType{Width: 64, Signed: true}}
	registerStructMethod("Reader", "drop_cache", dropCacheArgs, voidIoResult)
	registerStructMethod("Writer", "drop_cache", dropCacheArgs, voidIoResult)
	c.info.FuncSigs["sync"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.VoidType{},
	}

	keyParam := ast.ParamType{Name: "K"}
	valueParam := ast.ParamType{Name: "V"}
	mapKV := ast.StructType{Name: "Map", Args: []ast.Type{keyParam, valueParam}}
	optionV := ast.EnumType{Name: "Option", Args: []ast.Type{valueParam}}
	c.info.FuncSigs["map_new"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.StructType{Name: "Map"},
	}
	registerMapMethod := func(methodName string, params []ast.Type, result ast.Type) {
		mangled := "__method_Map_" + methodName
		c.info.Methods["Map."+methodName] = mangled
		fullParams := append([]ast.Type{mapKV}, params...)
		c.info.FuncSigs[mangled] = &ast.FuncType{Params: fullParams, Result: result}
		decl := &ast.FuncDecl{Name: mangled, TypeParams: []string{"K", "V"}, ReturnType: result, MethodRecv: "Map"}
		for _, p := range fullParams {
			decl.Params = append(decl.Params, ast.Param{Type: p})
		}
		c.info.GenericFuncs[mangled] = decl
	}
	registerMapMethod("len", nil, ast.NumberType{})
	registerMapMethod("contains", []ast.Type{keyParam}, ast.BoolType{})
	registerMapMethod("get", []ast.Type{keyParam}, optionV)
	registerMapMethod("set", []ast.Type{keyParam, valueParam}, mapKV)
	registerMapMethod("keys", nil, ast.ArrayType{Elem: keyParam})
	registerMapMethod("values", nil, ast.ArrayType{Elem: valueParam})
	registerMapMethod("remove", []ast.Type{keyParam}, mapKV)
	registerMapMethod("clear", nil, mapKV)
	registerMapMethod("get_or", []ast.Type{keyParam, valueParam}, valueParam)
	c.info.Methods["Map.insert"] = "__method_Map_set"    // m.insert(k, v) — value-returning set
	c.info.Methods["Map.cleared"] = "__method_Map_clear" // m.cleared() — value-returning clear

	arrayElemParam := ast.ParamType{Name: "T"}
	c.info.Methods["Array.push"] = "__method_Array_push"
	c.info.FuncSigs["__method_Array_push"] = &ast.FuncType{
		Params: []ast.Type{
			ast.ArrayType{Elem: arrayElemParam},
			arrayElemParam,
		},
		Result: ast.ArrayType{Elem: arrayElemParam},
	}
	c.intrinsicSigs = map[*ast.FuncType]IntrinsicKind{
		c.info.FuncSigs["__method_Array_push"]: IntrinsicArrayAppend,
		c.info.FuncSigs["exit"]:                IntrinsicExit,
	}
	c.info.Methods["Array.set"] = "__method_Array_set"
	c.info.FuncSigs["__method_Array_set"] = &ast.FuncType{
		Params: []ast.Type{
			ast.ArrayType{Elem: arrayElemParam},
			ast.NumberType{},
			arrayElemParam,
		},
		Result: ast.ArrayType{Elem: arrayElemParam},
	}
	c.info.Methods["Array.append"] = "__method_Array_push"
	c.info.Methods["Array.with"] = "__method_Array_set"
	// A built-in method that stores no element takes its type argument as a
	// declared generic method does.
	for _, keep := range []struct {
		name   string
		counts int
	}{{"truncate", 1}, {"swap", 2}} {
		mangled := "__method_Array_" + keep.name
		whole := ast.ArrayType{Elem: arrayElemParam}
		params := append([]ast.Type{whole}, slices.Repeat([]ast.Type{ast.NumberType{}}, keep.counts)...)
		c.info.Methods["Array."+keep.name] = mangled
		c.info.FuncSigs[mangled] = &ast.FuncType{Params: params, Result: whole}
		decl := &ast.FuncDecl{Name: mangled, TypeParams: []string{"T"}, ReturnType: whole, MethodRecv: "Array"}
		for _, p := range params {
			decl.Params = append(decl.Params, ast.Param{Type: p})
		}
		c.info.GenericFuncs[mangled] = decl
	}
	delete(c.info.Methods, "Map.set")
	delete(c.info.Methods, "Map.clear")
	delete(c.info.Methods, "Array.set")
	delete(c.info.Methods, "Array.push")
	c.info.Methods["Array.len"] = "__method_Array_len"
	c.info.FuncSigs["__method_Array_len"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: arrayElemParam}},
		Result: ast.NumberType{},
	}
	sliceElemParam := ast.ParamType{Name: "T"}
	c.info.Methods["slice.len"] = "__method_slice_len"
	c.info.FuncSigs["__method_slice_len"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: sliceElemParam}},
		Result: ast.NumberType{},
	}

	cellParam := ast.ParamType{Name: "T"}
	cellT := ast.StructType{Name: "Cell", Args: []ast.Type{cellParam}}
	c.info.FuncSigs["cell_new"] = &ast.FuncType{
		Params: []ast.Type{cellParam},
		Result: ast.StructType{Name: "Cell"},
	}
	// __send_copy(v) is a fresh deep copy of a send-safe value, the copy a
	// worker boundary makes; checkCall types it from its argument.
	c.info.FuncSigs["__send_copy"] = &ast.FuncType{
		Params: []ast.Type{cellParam},
		Result: cellParam,
	}
	// __send_adopt(addr) takes the box at addr as a value of the binding's
	// declared type; checkCall types it from the expected type.
	c.info.FuncSigs["__send_adopt"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}},
		Result: cellParam,
	}
	// __send_root(v) consumes a value and returns its address.
	c.info.FuncSigs["__send_release"] = &ast.FuncType{
		Params:   []ast.Type{cellParam},
		ParamOwn: []bool{true},
		Result:   ast.VoidType{},
	}
	c.info.FuncSigs["__send_root"] = &ast.FuncType{
		Params:   []ast.Type{cellParam},
		ParamOwn: []bool{true},
		Result:   ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"},
	}
	c.info.Methods["Cell.get"] = "__method_Cell_get"
	c.info.FuncSigs["__method_Cell_get"] = &ast.FuncType{
		Params: []ast.Type{cellT},
		Result: cellParam,
	}
	c.info.Methods["Cell.set"] = "__method_Cell_set"
	c.info.FuncSigs["__method_Cell_set"] = &ast.FuncType{
		Params: []ast.Type{cellT, cellParam},
		Result: ast.VoidType{},
	}
	// Cell.replace stores its argument and gives the old payload to the caller.
	c.info.Methods["Cell.replace"] = "__method_Cell_replace"
	c.info.FuncSigs["__method_Cell_replace"] = &ast.FuncType{
		Params:    []ast.Type{cellT, cellParam},
		Result:    cellParam,
		ResultOwn: true,
	}

	registerStringMethod := func(methodName string, params []ast.Type, result ast.Type) {
		mangled := "__method_string_" + methodName
		c.info.Methods["string."+methodName] = mangled
		fullParams := append([]ast.Type{ast.StringType{}}, params...)
		c.info.FuncSigs[mangled] = &ast.FuncType{Params: fullParams, Result: result}
	}
	registerStringMethod("as_bytes", nil, ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}})
	registerStringMethod("len", nil, ast.NumberType{})
	// A scalar builtin method is a signature with no Methods entry, so a
	// declared method of the name takes over the dispatch and the signature
	// (builtinScalarMethod, isScalarBuiltinMethod).
	for name, recv := range scalarToStringReceivers {
		method, _ := builtinScalarMethod(name, "to_string")
		c.info.FuncSigs[method] = &ast.FuncType{Params: []ast.Type{recv}, Result: ast.StringType{}}
	}

	c.info.FuncSigs["string_from_bytes_unchecked"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: ast.StringType{},
	}
	// share_unchecked(v) is v, as a value an own parameter accepts. It names a
	// copy that shares the handles v holds; checkCall types it from v.
	c.info.FuncSigs["share_unchecked"] = &ast.FuncType{
		Params: []ast.Type{cellParam},
		Result: cellParam,
	}
	c.info.FuncSigs["string_from_bytes_range_unchecked"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.StringType{},
	}

	c.info.FuncSigs["slice_unchecked"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, ast.NumberType{}, ast.NumberType{}},
		Result: ast.StrType{},
	}

	usizeT := ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}
	c.info.FuncSigs["__memcpy"] = &ast.FuncType{
		Params: []ast.Type{usizeT, usizeT, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__memset"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__alloc_u8"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
	}
	c.info.FuncSigs["__alloc_u8_uninit"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}},
	}
	c.info.FuncSigs["__alloc_i32"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 32, Signed: true}},
	}
	c.info.FuncSigs["__alloc_u16"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 16, Signed: false}},
	}
	c.info.FuncSigs["__alloc_i16"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 16, Signed: true}},
	}
	c.info.FuncSigs["__alloc_i64"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.NumberType{Width: 64, Signed: true}},
	}
	c.info.FuncSigs["__alloc_f64"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.FloatType{Width: 64}},
	}
	c.info.FuncSigs["__alloc_f32"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.FloatType{Width: 32}},
	}
	c.info.FuncSigs["__alloc_bool"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: ast.ArrayType{Elem: ast.BoolType{}},
	}
	c.info.FuncSigs["__alloc"] = &ast.FuncType{
		Params: []ast.Type{ast.NumberType{}},
		Result: usizeT,
	}
	c.info.FuncSigs["__fern_rc_inc"] = &ast.FuncType{
		Params: []ast.Type{usizeT},
		Result: usizeT,
	}
	c.info.FuncSigs["__fern_arr_dec"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}},
		Result: usizeT,
	}
	c.info.FuncSigs["__fern_drop_arr_ptr"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}},
		Result: usizeT,
	}
	c.info.FuncSigs["__fern_str_dec"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}},
		Result: usizeT,
	}
	c.info.FuncSigs["__free"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__fern_rc_dec"] = &ast.FuncType{
		Params: []ast.Type{usizeT},
		Result: usizeT,
	}
	c.info.FuncSigs["__fern_box_free"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}},
		Result: usizeT,
	}
	c.info.FuncSigs["__alloc_reuse"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}, ast.NumberType{}},
		Result: usizeT,
	}
	c.info.FuncSigs["__load_i32"] = &ast.FuncType{
		Params: []ast.Type{usizeT},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__store_i32"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__load_u8"] = &ast.FuncType{
		Params: []ast.Type{usizeT},
		Result: ast.NumberType{},
	}
	c.info.FuncSigs["__store_u8"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__str_bytes"] = &ast.FuncType{
		Params: []ast.Type{ast.StringType{}, usizeT},
		Result: usizeT,
	}
	c.info.FuncSigs["__bytes_data"] = &ast.FuncType{
		Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}},
		Result: usizeT,
	}
	c.info.FuncSigs["__arr_set_len"] = &ast.FuncType{
		Params: []ast.Type{ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}, ast.NumberType{}},
		Result: ast.VoidType{},
	}
	wordT := ast.NumberType{Width: 64, Signed: true}
	for n := 3; n <= 6; n++ {
		params := []ast.Type{ast.NumberType{}}
		for i := 0; i < n; i++ {
			params = append(params, wordT)
		}
		c.info.FuncSigs[fmt.Sprintf("__syscall%d", n)] = &ast.FuncType{Params: params, Result: wordT}
	}
	c.info.FuncSigs["__load_ptr"] = &ast.FuncType{
		Params: []ast.Type{usizeT},
		Result: usizeT,
	}
	c.info.FuncSigs["__store_ptr"] = &ast.FuncType{
		Params: []ast.Type{usizeT, usizeT},
		Result: ast.VoidType{},
	}
	c.info.FuncSigs["__ptr_width"] = &ast.FuncType{
		Params: []ast.Type{},
		Result: ast.NumberType{},
	}
	for n, params := range map[string]int{"__c_call0": 1, "__c_call1": 2, "__c_call2": 3, "__c_call3": 4, "__c_call4": 5, "__c_call5": 6, "__c_call6": 7} {
		ps := make([]ast.Type, params)
		for i := range ps {
			ps[i] = usizeT
		}
		c.info.FuncSigs[n] = &ast.FuncType{Params: ps, Result: usizeT}
		ps32 := make([]ast.Type, params)
		ps64 := make([]ast.Type, params)
		for i := range ps32 {
			ps32[i] = usizeT
			ps64[i] = usizeT
		}
		c.info.FuncSigs[n+"_f32"] = &ast.FuncType{Params: ps32, Result: ast.FloatType{Width: 32}}
		c.info.FuncSigs[n+"_f64"] = &ast.FuncType{Params: ps64, Result: ast.FloatType{Width: 64}}
	}
	c.info.FuncSigs["__c_callv"] = &ast.FuncType{
		Params: []ast.Type{usizeT, usizeT, usizeT, ast.NumberType{Width: 32, Signed: true}},
		Result: usizeT,
	}
	c.info.FuncSigs["__load_i64"] = &ast.FuncType{
		Params: []ast.Type{usizeT},
		Result: ast.NumberType{Width: 64, Signed: true},
	}
	c.info.FuncSigs["__store_i64"] = &ast.FuncType{
		Params: []ast.Type{usizeT, ast.NumberType{Width: 64, Signed: true}},
		Result: ast.VoidType{},
	}
	for _, bits := range []int{8, 16, 32, 64} {
		var value ast.Type = ast.NumberType{}
		if bits == 64 {
			value = ast.NumberType{Width: 64, Signed: true}
		}
		c.info.FuncSigs[fmt.Sprintf("__mmio_load%d", bits)] = &ast.FuncType{Params: []ast.Type{usizeT}, Result: value}
		c.info.FuncSigs[fmt.Sprintf("__mmio_store%d", bits)] = &ast.FuncType{Params: []ast.Type{usizeT, value}, Result: ast.VoidType{}}
		c.info.FuncSigs[fmt.Sprintf("__mem_load%d", bits)] = &ast.FuncType{Params: []ast.Type{usizeT}, Result: value}
		c.info.FuncSigs[fmt.Sprintf("__mem_store%d", bits)] = &ast.FuncType{Params: []ast.Type{usizeT, value}, Result: ast.VoidType{}}
	}
	c.info.FuncSigs["__fence"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.VoidType{}}
	c.info.FuncSigs["__wfi"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.VoidType{}}
	c.info.FuncSigs["__boot_info"] = &ast.FuncType{Params: []ast.Type{}, Result: usizeT}
	c.info.FuncSigs["__secondary_entry"] = &ast.FuncType{Params: []ast.Type{}, Result: usizeT}
	i64T := ast.NumberType{Width: 64, Signed: true}
	c.info.FuncSigs["__sysreg_read"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}}, Result: i64T}
	c.info.FuncSigs["__sysreg_write"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}, i64T}, Result: ast.VoidType{}}
	for _, name := range []string{"__cache_clean", "__cache_flush", "__cache_sync_code", "__tlb_flush"} {
		c.info.FuncSigs[name] = &ast.FuncType{Params: []ast.Type{usizeT}, Result: ast.VoidType{}}
	}
	c.info.FuncSigs["__tlb_flush_all"] = &ast.FuncType{Params: []ast.Type{}, Result: ast.VoidType{}}
	for _, name := range []string{"__breakpoint", "__irq_mask", "__irq_unmask", "__irq_wait"} {
		c.info.FuncSigs[name] = &ast.FuncType{Params: []ast.Type{}, Result: ast.VoidType{}}
	}
	c.info.FuncSigs["__irq_pending"] = &ast.FuncType{Params: []ast.Type{}, Result: usizeT}
	c.info.FuncSigs["__user_run"] = &ast.FuncType{Params: []ast.Type{usizeT}, Result: i64T}
	for _, name := range []string{"__atomic_swap", "__atomic_add", "__atomic_and", "__atomic_or"} {
		c.info.FuncSigs[name] = &ast.FuncType{Params: []ast.Type{ast.StringType{}, usizeT, i64T}, Result: i64T}
	}
	c.info.FuncSigs["__atomic_load"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}, usizeT}, Result: i64T}
	c.info.FuncSigs["__atomic_store"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}, usizeT, i64T}, Result: ast.VoidType{}}
	c.info.FuncSigs["__atomic_cas"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}, usizeT, i64T, i64T}, Result: i64T}
	c.info.FuncSigs["__atomic_fence"] = &ast.FuncType{Params: []ast.Type{ast.StringType{}}, Result: ast.VoidType{}}
	for _, name := range []string{"__hvc", "__smc"} {
		c.info.FuncSigs[name] = &ast.FuncType{Params: []ast.Type{i64T, i64T, i64T, i64T}, Result: i64T}
	}
	for _, bits := range []int{8, 16, 32} {
		c.info.FuncSigs[fmt.Sprintf("__port_in%d", bits)] = &ast.FuncType{Params: []ast.Type{ast.NumberType{}}, Result: ast.NumberType{}}
		c.info.FuncSigs[fmt.Sprintf("__port_out%d", bits)] = &ast.FuncType{Params: []ast.Type{ast.NumberType{}, ast.NumberType{}}, Result: ast.VoidType{}}
	}

	c.builtinFuncs = make(map[string]bool, len(c.info.FuncSigs))
	for name := range c.info.FuncSigs {
		c.builtinFuncs[name] = true
	}
	// A reserved function name stops the check, as a reserved type name does.
	if c.reservedFunctionNames(prog) {
		sourceNamed(prog, c.errors)
		return c.info, diag.Errors(c.errors)
	}

	for _, td := range prog.Traits {
		if _, dup := c.info.Traits[td.Name]; dup {
			c.report(td.SourceModule, td.P, "E006", fmt.Sprintf("trait %q redeclared", td.Name))
			continue
		}
		seenMethod := map[string]bool{}
		for _, m := range td.Methods {
			if seenMethod[m.Name] {
				c.report(td.SourceModule, m.P, "E006", fmt.Sprintf("trait method %q redeclared in trait %q", m.Name, td.Name))
				continue
			}
			seenMethod[m.Name] = true
		}
		c.info.Traits[td.Name] = td
	}

	c.synthesizeDerives(prog)

	c.synthesizeTraitDefaults(prog)

	for _, fn := range prog.Funcs {
		if fn.ImportIface != "" && fn.Async {
			if st, ok := fn.ReturnType.(ast.StreamType); ok && st.Elem != nil {
				fn.ReturnType = ast.ArrayType{Elem: st.Elem}
			}
			for i := range fn.Params {
				if st, ok := fn.Params[i].Type.(ast.StreamType); ok && st.Elem != nil {
					fn.Params[i].Type = ast.ArrayType{Elem: st.Elem}
				}
			}
		}
	}

	// First pass: gather all top-level signatures so functions can call
	// each other in any order. Methods are hoisted to mangled
	// top-level names (`__method_<Type>_<Name>`) with the receiver
	// prepended to the parameter list, so codegen never has to know
	// about methods.
	declaredFunctions := make(map[string]bool, len(prog.Funcs))
	c.consumingTypes = map[string]bool{}
	c.keyLaterImpls(prog.Impls)
	for _, fn := range prog.Funcs {
		if declaredName(fn) == "main" && fn.Receiver == nil && fn.AssocType == "" && fn.Body != nil {
			c.checkMainSignature(fn)
		}
		if fn.AssocType != "" {
			typeName := fn.AssocType
			implKey := methodTraitKey(fn)
			switch kind, other := c.methodDeclConflict(typeName, fn.Name, implKey); kind {
			case declDup:
				c.report(fn.BodyModule(), fn.P, "E006", fmt.Sprintf("associated function %q on %s redeclared", fn.Name, typeName))
				continue
			case declAmbiguous:
				c.errAmbiguousDecl(typeName, fn.Name,
					[]methodCand{{Trait: fn.ImplTrait, Pos: fn.P, Module: fn.BodyModule()}, other})
				continue
			}
			simpleName := fn.Name
			fn.MethodRecv = typeName
			fn.MethodSimpleName = simpleName
			fn.Name = c.mangleMethodName("__assoc_", typeName, simpleName, implKey)
			fn.AssocType = ""
			c.registerMethod(typeName, simpleName, implKey, fn.Name, fn.SourceModule, fn.P)
		} else if fn.Receiver != nil {
			var typeName string
			switch rt := fn.Receiver.Type.(type) {
			case ast.StructType:
				if _, ok := c.info.Structs[rt.Name]; !ok {
					c.errfCode(fn.P, "E021", "method receiver references unknown struct %q", rt.Name)
					hoistReceiver(fn)
					continue
				}
				typeName = rt.Name
			case ast.EnumType:
				if _, ok := c.info.Enums[rt.Name]; !ok {
					c.errfCode(fn.P, "E021", "method receiver references unknown enum %q", rt.Name)
					hoistReceiver(fn)
					continue
				}
				typeName = rt.Name
			case ast.ArrayType:
				typeName = "Array"
			case ast.SliceType:
				typeName = "slice"
			case ast.TupleType:
				typeName = ast.TupleNamespace(len(rt.Elems))
			default:
				n, ok := methodTypeName(fn.Receiver.Type)
				if !ok {
					c.errfCode(fn.P, "E021", "method receiver type must be a struct, enum, array, slice, tuple, or built-in type, got %s", fn.Receiver.Type)
					hoistReceiver(fn)
					continue
				}
				typeName = n
			}
			methodName := fn.Name
			if typeName == "Map" && methodName == "__iterator" {
				methodName = "iter"
			}
			implKey := methodTraitKey(fn)
			suffix := c.inherentModuleSuffix(typeName, methodName, fn.ImplTrait, fn.SourceModule)
			if kind, other := c.methodDeclConflict(typeName, methodName, implKey); kind != declOK && suffix == "" {
				if kind == declDup {
					c.report(fn.BodyModule(), fn.P, "E006", fmt.Sprintf("method %q on %s redeclared", fn.Name, typeName))
				} else {
					c.errAmbiguousDecl(typeName, fn.Name,
						[]methodCand{{Trait: fn.ImplTrait, Pos: fn.P, Module: fn.BodyModule()}, other})
				}
				// A trait method beside an inherent one keeps a name of its own,
				// so the impl still conforms and the E074 stands alone.
				if kind == declDup || fn.ImplTrait == "" {
					hoistReceiver(fn)
					continue
				}
			}
			simpleName := methodName
			mangled := c.mangleMethodName("__method_", typeName, fn.Name, implKey) + suffix
			fn.Name = mangled
			for _, n := range c.receiverConstParams(fn.Receiver.Type) {
				if !slices.Contains(fn.ConstParams, n) {
					fn.ConstParams = append(fn.ConstParams, n)
				}
			}
			fn.MethodRecv = typeName
			fn.MethodSimpleName = simpleName
			fn.Params = append([]ast.Param{*fn.Receiver}, fn.Params...)
			fn.Receiver = nil
			c.registerMethod(typeName, simpleName, implKey, mangled, fn.SourceModule, fn.P)
			c.recordMethodViewers(fn, mangled)
		} else if fn.MethodRecv != "" {
			// A method hoisted by an earlier check keeps its receiver as its
			// first parameter.
			if len(fn.Params) > 0 && fn.Params[0].Own {
				c.consumingTypes[fn.MethodRecv] = true
			}
			c.registerMethod(fn.MethodRecv, fn.MethodSimpleName, methodTraitKey(fn), fn.Name, fn.SourceModule, fn.P)
			c.recordMethodViewers(fn, fn.Name)
		}
		if fn.MethodRecv != "" {
			if c.methodDecls == nil {
				c.methodDecls = map[string][]*ast.FuncDecl{}
			}
			c.methodDecls[fn.MethodSimpleName] = append(c.methodDecls[fn.MethodSimpleName], fn)
		}
		// A method's receiver is its first parameter once hoisted, as a second
		// check of the same program sees it.
		if fn.MethodRecv != "" && strings.HasPrefix(fn.Name, "__method_") && len(fn.Params) > 0 && fn.Params[0].Own {
			c.consumingTypes[fn.MethodRecv] = true
		}
		if _, dup := c.info.FuncSigs[fn.Name]; dup && (!isScalarBuiltinMethod(fn.Name) || declaredFunctions[fn.Name]) {
			c.report(fn.BodyModule(), fn.P, "E006", fmt.Sprintf("function %q redeclared", fn.Name))
			continue
		}
		declaredFunctions[fn.Name] = true
		params := make([]ast.Type, len(fn.Params))
		owns := make([]bool, len(fn.Params))
		for i, p := range fn.Params {
			params[i] = p.Type
			owns[i] = p.Own
		}
		c.info.FuncSigs[fn.Name] = &ast.FuncType{Params: params, ParamOwn: ast.OwnFlags(owns, len(params)), Result: fn.ReturnType, ResultOwn: fn.ReturnOwn}
		delete(c.builtinFuncs, fn.Name)
		if fn.Never {
			if c.info.Never == nil {
				c.info.Never = map[string]bool{}
			}
			c.info.Never[fn.Name] = true
		}
		if fn.AssocConst {
			c.info.AssocConsts[fn.Name] = true
		}
		// Method dispatch already checks visibility, including calls from a
		// trait default to methods on its implementing type. The trait's
		// module need not import that type's module.
		if fn.MethodRecv == "" && !isScalarBuiltinMethod(fn.Name) {
			c.funcSources[fn.Name] = fn.SourceModule
			if fn.Public && fn.SourceModule != "" && len(fn.Params) > 0 {
				if c.publicFreeFuncs == nil {
					c.publicFreeFuncs = map[string][]publicFreeFunc{}
				}
				name := declaredName(fn)
				c.publicFreeFuncs[name] = append(c.publicFreeFuncs[name], publicFreeFunc{module: fn.SourceModule, first: fn.Params[0].Type})
			}
		}
		if len(fn.TypeParams) > 0 {
			c.info.GenericFuncs[fn.Name] = fn
			c.info.Generics[fn.Name] = fn
		}
	}
	c.unsafeFuncs = map[string]string{}
	for _, name := range UnsafeBuiltinMethods {
		c.unsafeFuncs[name] = name
	}
	for _, fn := range prog.Funcs {
		if fn.Unsafe {
			c.unsafeFuncs[fn.Name] = cmp.Or(fn.MethodSimpleName, demangle(fn.Name))
		}
	}
	c.checkUnsafeImpls(prog)

	methodOwns := map[string][]bool{}
	for _, fn := range prog.Funcs {
		flags := make([]bool, len(fn.Params))
		any := false
		for i, p := range fn.Params {
			flags[i] = p.Own
			any = any || p.Own
		}
		if any {
			methodOwns[fn.Name] = flags
		}
	}
	for _, impl := range prog.Impls {
		if name, args := namedApplication(impl.Type); c.isBuiltinVec(name, args) {
			continue
		}
		typeName, ok := receiverNamespace(impl.Type)
		if !ok {
			c.errfCode(impl.TypePos, "E021", "`impl … for %s`: type must be a struct, enum, array, slice, tuple, or built-in type", impl.Type)
			continue
		}
		td, ok := c.info.Traits[impl.Trait]
		if !ok {
			c.report(impl.SourceModule, impl.TraitPos, "E021", fmt.Sprintf("unknown trait %q in impl", demangle(impl.Trait)))
			c.unresolvedImpl(impl.Trait, typeName)
			continue
		}
		if impl.Trait == SendTrait {
			c.errfCode(impl.P, "E021", "impl %s for %s: Send is not implemented by hand; every send-safe type satisfies it", demangle(impl.Trait), demangle(typeName))
			continue
		}
		if len(impl.TraitArgs) != len(td.TypeParams) {
			c.errfCode(impl.TraitPos, "E021", "trait %s takes %d type argument(s), %d supplied",
				demangle(impl.Trait), len(td.TypeParams), len(impl.TraitArgs))
			continue
		}
		if len(td.ConstParams) > 0 || hasConstArg(impl.TraitArgs) {
			c.resolvingConsts = impl.ConstParams
			c.argKinds(td.P, td.TypeParams, td.ConstParams, implTraitArgs(impl), impl.TraitPos)
			c.resolvingConsts = nil
		}
		if c.orphanImpl(impl, td, typeName) {
			c.report(impl.SourceModule, impl.P, "E021", fmt.Sprintf(
				"orphan impl: `impl %s for %s` must be declared in the module that defines the trait or the type",
				demangle(impl.Trait), demangle(typeName)))
			continue
		}
		if c.info.Impls[impl.Trait] == nil {
			c.info.Impls[impl.Trait] = map[string]bool{}
		}
		implKey := c.implKey(impl)
		if c.laterImpls == nil {
			c.laterImpls = map[string]bool{}
		}
		if implKey == impl.Trait && c.info.Impls[impl.Trait][typeName] || c.laterImpls[implKey+" "+typeName] {
			c.report(impl.SourceModule, impl.P, "E006", fmt.Sprintf("duplicate impl: %s is already implemented for %s", demangle(impl.Trait), demangle(typeName)))
			continue
		}
		if implKey != impl.Trait {
			c.laterImpls[implKey+" "+typeName] = true
		}
		traitMethods := map[string]bool{}
		for _, m := range td.Methods {
			traitMethods[m.Name] = true
		}
		for _, mn := range impl.MethodNames {
			if !traitMethods[mn] {
				c.errfCode(impl.P, "E021", "method %q is not a member of trait %s", mn, demangle(impl.Trait))
			}
		}
		paramSub := map[string]ast.Type{}
		for _, tp := range impl.TypeParams {
			paramSub[tp] = ast.ParamType{Name: tp}
		}
		conforms := true
		for _, m := range td.Methods {
			prefix := "__method_"
			if m.Assoc {
				prefix = "__assoc_"
			}
			mangled := prefix + typeName + "_" + m.Name
			if got, _, found := c.resolveMethod(typeName, m.Name, []string{implKey}); found && strings.HasPrefix(got, prefix) {
				mangled = got
			}
			sig, ok := c.info.FuncSigs[mangled]
			if !ok && m.Body != nil && (len(m.TypeParams) > 0 || wrapsSelf(m.Result)) {
				continue
			}
			if ok && len(m.TypeParams) > 0 && !slices.ContainsFunc(append(append([]ast.Type(nil), sig.Params...), sig.Result), containsParamType) {
				continue
			}
			if !ok {
				other, declared := "__assoc_", "a method"
				if m.Assoc {
					other, declared = "__method_", "an associated function"
				}
				if m.Const {
					c.errfCode(impl.P, "E021", "%s does not implement %s: missing associated constant %q", demangle(typeName), demangle(impl.Trait), m.Name)
				} else if _, swapped := c.info.FuncSigs[other+typeName+"_"+m.Name]; swapped && slices.Contains(impl.MethodNames, m.Name) {
					written := "an associated function"
					if m.Assoc {
						written = "a method"
					}
					c.errfCode(impl.P, "E021", "%s.%s is %s, but trait %s declares %q as %s", demangle(typeName), m.Name, written, demangle(impl.Trait), m.Name, declared)
				} else {
					c.errfCode(impl.P, "E021", "%s does not implement %s: missing method %q", demangle(typeName), demangle(impl.Trait), m.Name)
				}
				conforms = false
				continue
			}
			if m.Const != c.info.AssocConsts[mangled] {
				if m.Const {
					c.errfCode(impl.P, "E021", "%s.%s is an associated constant of trait %s; bind it with `const %s: %s = …;`, not a function",
						demangle(typeName), m.Name, demangle(impl.Trait), m.Name, c.resolveProjWith(ast.SubstSelf(m.Result, impl.Type), impl.AssocTypeBindings))
				} else {
					c.errfCode(impl.P, "E021", "%s.%s is an associated function of trait %s; provide it with `function`, not a const",
						demangle(typeName), m.Name, demangle(impl.Trait))
				}
				conforms = false
				continue
			}
			traitSub := map[string]ast.Type{}
			if len(td.TypeParams) == len(impl.TraitArgs) {
				for i, tp := range td.TypeParams {
					traitSub[tp] = impl.TraitArgs[i]
				}
			}
			ownSub := map[string]ast.Type{}
			if _, renamed := renameApart(m.TypeParams, impl.TypeParams, impl.TraitArgs); len(renamed) > 0 {
				for from, to := range renamed {
					ownSub[from] = ast.ParamType{Name: to}
				}
			}
			subTrait := func(t ast.Type) ast.Type {
				if len(ownSub) > 0 {
					t = substByName(t, ownSub)
				}
				if len(traitSub) > 0 {
					t = substByName(t, traitSub)
				}
				return c.resolveProjWith(c.normalizeEnumKinds(ast.SubstSelf(t, impl.Type)), impl.AssocTypeBindings)
			}
			want := make([]ast.Type, len(m.Params))
			for i, p := range m.Params {
				want[i] = subTrait(p.Type)
			}
			wantRet := subTrait(m.Result)
			gotSig := &ast.FuncType{Params: make([]ast.Type, len(sig.Params)), Result: c.resolveProjWith(c.normalizeEnumKinds(sig.Result), impl.AssocTypeBindings)}
			for i, pt := range sig.Params {
				gotSig.Params[i] = c.resolveProjWith(c.normalizeEnumKinds(pt), impl.AssocTypeBindings)
			}
			if len(paramSub) > 0 {
				for i := range want {
					want[i] = substByName(want[i], paramSub)
				}
				wantRet = substByName(wantRet, paramSub)
				for i := range gotSig.Params {
					gotSig.Params[i] = substByName(gotSig.Params[i], paramSub)
				}
				gotSig.Result = substByName(gotSig.Result, paramSub)
			}
			for i := range want {
				want[i] = c.cloneSpelling(want[i])
			}
			wantRet = c.cloneSpelling(wantRet)
			if m.ResultOwn && !sig.ResultOwn || !sigMatches(gotSig, want, wantRet) {
				c.errfCode(impl.P, "E021",
					"%s.%s has the wrong signature for trait %s: expected %s, got %s",
					demangle(typeName), m.Name, demangle(impl.Trait),
					(&ast.FuncType{Params: want, Result: wantRet}).String(), gotSig.String())
				conforms = false
			}
			implOwns := methodOwns[mangled]
			for i, p := range m.Params {
				implOwn := i < len(implOwns) && implOwns[i]
				if p.Own != implOwn {
					verb := "must take `own` on"
					if !p.Own {
						verb = "must not take `own` on"
					}
					c.errfCode(impl.P, "E021",
						"%s.%s %s parameter %q to match trait %s",
						demangle(typeName), m.Name, verb, p.Name, demangle(impl.Trait))
					conforms = false
					break
				}
			}
		}
		if td2, ok := c.info.Traits[impl.Trait]; ok {
			declared := map[string]bool{}
			for _, at := range td2.AssocTypes {
				declared[at] = true
			}
			for _, name := range impl.AssocTypeRebound {
				c.errfCode(impl.P, "E021", "impl of %s for %s binds associated type %q more than once",
					demangle(impl.Trait), demangle(typeName), name)
				conforms = false
			}
			for name := range impl.AssocTypeBindings {
				if !declared[name] {
					c.errfCode(impl.P, "E021", "impl of %s for %s binds associated type %q which the trait does not declare",
						demangle(impl.Trait), demangle(typeName), name)
					conforms = false
				}
			}
			for _, at := range td2.AssocTypes {
				if _, ok := impl.AssocTypeBindings[at]; !ok {
					c.errfCode(impl.P, "E021", "impl of %s for %s must bind associated type %q (`type %s = …;`)",
						demangle(impl.Trait), demangle(typeName), at, at)
					conforms = false
				}
			}
			if conforms && len(impl.AssocTypeBindings) > 0 {
				if c.info.AssocBindings[typeName] == nil {
					c.info.AssocBindings[typeName] = map[string]ast.Type{}
				}
				for name, bt := range impl.AssocTypeBindings {
					c.info.AssocBindings[typeName][name] = bt
					if len(impl.TypeParams) > 0 {
						if c.info.AssocBindingPattern[typeName] == nil {
							c.info.AssocBindingPattern[typeName] = map[string]ast.Type{}
						}
						c.info.AssocBindingPattern[typeName][name] = impl.Type
					}
				}
			}
		}
		if conforms && implKey != impl.Trait {
			if c.info.LaterImplTraitArgs[impl.Trait] == nil {
				c.info.LaterImplTraitArgs[impl.Trait] = map[string][][]ast.Type{}
			}
			c.info.LaterImplTraitArgs[impl.Trait][typeName] = append(c.info.LaterImplTraitArgs[impl.Trait][typeName], impl.TraitArgs)
		}
		// The tables below hold one impl of a trait for a type: the first.
		if conforms && implKey == impl.Trait {
			c.info.Impls[impl.Trait][typeName] = true
			if c.info.ImplDecls[impl.Trait] == nil {
				c.info.ImplDecls[impl.Trait] = map[string]*ast.ImplDecl{}
			}
			c.info.ImplDecls[impl.Trait][typeName] = impl
			if len(impl.TraitArgs) > 0 {
				if c.info.ImplTraitArgs[impl.Trait] == nil {
					c.info.ImplTraitArgs[impl.Trait] = map[string][]ast.Type{}
				}
				c.info.ImplTraitArgs[impl.Trait][typeName] = impl.TraitArgs
				if len(paramSub) > 0 {
					if c.info.ImplForPattern[impl.Trait] == nil {
						c.info.ImplForPattern[impl.Trait] = map[string]ast.Type{}
					}
					c.info.ImplForPattern[impl.Trait][typeName] = substByName(impl.Type, paramSub)
				}
			}
		}
	}

	for _, td := range prog.Traits {
		for i, sup := range td.Supertraits {
			if parent, ok := c.info.Traits[sup]; !ok {
				c.errfCode(td.P, "E021", "unknown supertrait %q in trait %s", demangle(sup), demangle(td.Name))
			} else {
				var args []ast.Type
				if i < len(td.SupertraitArgs) {
					args = td.SupertraitArgs[i]
				}
				if len(args) != len(parent.TypeParams) {
					c.errfCode(td.P, "E021", "supertrait %s expects %d type arguments, got %d", demangle(sup), len(parent.TypeParams), len(args))
				}
			}
		}
		if c.traitInItsOwnSupers(td.Name) {
			c.errfCode(td.P, "E021", "cyclic supertrait: %s is (transitively) its own supertrait", demangle(td.Name))
		}
	}

	for _, impl := range prog.Impls {
		typeName, ok := receiverNamespace(impl.Type)
		if !ok {
			continue
		}
		if !c.info.Impls[impl.Trait][typeName] {
			continue
		}
		_, ok = c.info.Traits[impl.Trait]
		if !ok {
			continue
		}
		self := demangle(typeName)
		if ast.Structural(impl.Type) {
			self = impl.Type.String()
		}
		for _, requirement := range c.expandTraitRequirements([]string{impl.Trait}, [][]ast.Type{implTraitArgs(impl)}, impl.Type)[1:] {
			sup := requirement.name
			if !c.info.Impls[sup][typeName] {
				c.errfCode(impl.P, "E021",
					"impl %s for %s also requires `impl %s for %s` (supertrait of %s)",
					demangle(impl.Trait), self, demangle(sup), self, demangle(impl.Trait))
			} else if got := c.implTraitArgsFor(sup, typeName, impl.Type); !typeArgsEqual(got, requirement.args) {
				c.errfCode(impl.P, "E021", "impl %s for %s requires supertrait %s%s, got %s%s", demangle(impl.Trait), self, demangle(sup), traitArgsStr(requirement.args), demangle(sup), traitArgsStr(got))
			} else if !c.implementsWithin(normalizeParamRefs(impl.Type, paramSet(impl.TypeParams)), sup, impl) {
				c.errfCode(impl.P, "E021",
					"impl %s for %s also requires `impl %s for %s` (supertrait of %s)",
					demangle(impl.Trait), self, demangle(sup), self, demangle(impl.Trait))
			}
		}
	}

	c.resolveProjections(prog)

	c.validateMapKeyTypes(prog)

	for _, fn := range prog.Funcs {
		if len(fn.TypeParams) > 0 && fn.BoundArgs != nil {
			tpSet := make(map[string]bool, len(fn.TypeParams))
			for _, tp := range fn.TypeParams {
				tpSet[tp] = true
			}
			for _, argLists := range fn.BoundArgs {
				for i := range argLists {
					for k := range argLists[i] {
						argLists[i][k] = normalizeParamRefs(argLists[i][k], tpSet)
					}
				}
			}
		}
		for tp, traits := range fn.Bounds {
			for i, traitName := range traits {
				td, ok := c.info.Traits[traitName]
				if !ok {
					c.report(fn.BodyModule(), fn.P, "E021", fmt.Sprintf("unknown trait %q in bound on type parameter %s", demangle(traitName), tp))
					continue
				}
				var args []ast.Type
				if ba := fn.BoundArgs[tp]; i < len(ba) {
					args = ba[i]
				}
				if len(args) != len(td.TypeParams) {
					c.report(fn.BodyModule(), fn.P, "E021", fmt.Sprintf("trait %s takes %d type argument(s), %d supplied in bound on type parameter %s",
						demangle(traitName), len(td.TypeParams), len(args), tp))
				} else if len(td.ConstParams) > 0 || hasConstArg(args) {
					c.resolvingConsts = fn.ConstParams
					c.argKinds(fn.P, td.TypeParams, td.ConstParams, args, fn.P)
					c.resolvingConsts = nil
				}
			}
		}
	}

	if h := findDecl(prog, "handle"); h != nil && h.Receiver == nil && len(h.Params) == 2 &&
		findDecl(prog, WasiHandleName) == nil && findDecl(prog, "platform__host") != nil {
		prog.Funcs = append(prog.Funcs, synthesiseWasiHandle())
	}
	h := findDecl(prog, "handle")
	if h != nil && h.Receiver == nil && len(h.Params) == 3 {
		c.info.StatefulHandler = true
	}
	wasiRefused := wasiHTTP && h != nil && h.Receiver == nil && len(h.Params) != 2
	if wasiRefused {
		c.errfCode(h.P, "E075", "%s", wasiHTTPHandlerShape(len(h.Params)))
	}
	if wasiHTTP && h != nil && h.Receiver == nil && !wasiRefused {
		for _, fn := range prog.Funcs {
			if fn.Receiver == nil && (fn.Name == "init" || fn.Name == "shutdown") {
				c.errfCode(fn.P, "E075", WasiHTTPLifecycleHook, fn.Name)
				wasiRefused = true
				break
			}
		}
	}
	if hasHandleDecl(prog) && !hasMainDecl(prog) && !wasiRefused {
		if !wasiHTTP && !handlerImportsServe(prog) {
			c.errfCode(h.P, "E001", "%s", HandlerNeedsServe)
		} else if c.checkHandlerStatePairing(prog) && !wasiHTTP {
			prog.Funcs = append(prog.Funcs, synthesiseHandleMain(prog, supervised))
		}
	}

	c.validateDynTraitTypes(prog)
	c.validateResourceHandles(prog)
	c.validateExports(prog)

	c.ownFuncs = map[string][]bool{}
	c.sendFuncs = map[string][]bool{}
	c.sendLambdas = map[*ast.Lambda]string{}
	c.sendParamNames = map[string][]string{}
	for _, fn := range prog.Funcs {
		hasOwn := false
		hasSend := false
		flags := make([]bool, len(fn.Params))
		sends := make([]bool, len(fn.Params))
		names := make([]string, len(fn.Params))
		for i, p := range fn.Params {
			flags[i] = p.Own
			hasOwn = hasOwn || p.Own
			sends[i] = p.Send
			hasSend = hasSend || p.Send
			names[i] = p.Name
		}
		if hasOwn {
			c.ownFuncs[fn.Name] = flags
		}
		if hasSend {
			c.sendFuncs[fn.Name] = sends
			c.sendParamNames[fn.Name] = names
		}
	}
	// The built-in close consumes its handle: a descriptor closed once is
	// not a value the program reads again.
	for _, h := range []string{"Reader", "Writer", "Dir"} {
		c.ownFuncs["__method_"+h+"_close"] = []bool{true}
	}
	c.ownFuncs["tcp_close"] = []bool{true}
	c.info.OwnFuncs = c.ownFuncs
	// Type declarations and consuming methods are complete.
	c.handleFreeTypes = map[handleTypeKey]bool{}
	c.checkValueTypes(prog)
	c.info.TypeHoldsNoHandle = c.holdsNoHandle

	c.rewriteAssocConstReads(prog)
	c.checkConsts(prog)
	for _, fn := range prog.Funcs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !c.orphanDefaults[fn] {
			c.checkFunction(fn)
		}
	}
	c.checkNoRCFunctions(prog)
	c.checkInterruptFunctions(prog)
	c.checkEarlyFunctions(prog)
	c.checkSecondaryFunctions(prog)
	c.checkUnsettledWideLiterals()

	if len(c.errors) > 0 {
		sourceNamed(prog, c.errors)
		return c.info, diag.Errors(c.errors)
	}

	ast.RewriteProgramExprs(prog, func(e ast.Expr) ast.Expr {
		if t, ok := e.(*ast.TryOp); ok && t.Lowered != nil {
			return t.Lowered
		}
		if d, ok := e.(*ast.DowncastExpr); ok && d.Lowered != nil {
			return d.Lowered
		}
		if u, ok := e.(*ast.Unary); ok {
			if u.NegCall != nil {
				return u.NegCall
			}
			return e
		}
		b, ok := e.(*ast.Binary)
		if !ok {
			return e
		}
		if b.CheckedLowered != nil {
			return b.CheckedLowered
		}
		if b.EqCall != nil {
			if b.EqNegate {
				return &ast.Unary{P: b.P, Op: "!", Operand: b.EqCall}
			}
			return b.EqCall
		}
		if b.CmpCall != nil {
			return &ast.Binary{
				P:        b.P,
				Op:       b.Op,
				Left:     b.CmpCall,
				Right:    &ast.NumberLit{P: b.P, Value: 0, Width: 32},
				IntWidth: 32,
			}
		}
		if b.ArithCall != nil {
			return b.ArithCall
		}
		if b.IntWidth == 0 && !b.IsFloat && !b.IsLanes && !b.IsStringConcat {
			switch b.Op {
			case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "+|", "-|", "*|", "<<|":
				b.IntWidth = 32
			}
		}
		return e
	})

	ast.RewriteProgramExprs(prog, func(e ast.Expr) ast.Expr {
		if cast := c.numericCasts[e]; cast != nil {
			return cast
		}
		if r := c.armRewrites[e]; r != nil {
			return r
		}
		return e
	})
	return c.info, nil
}

func validScalarValue(v int64) bool {
	return v >= 0 && v <= 0x10FFFF && (v < 0xD800 || v > 0xDFFF)
}

func surrogateHint(v int64) string {
	if v >= 0xD800 && v <= 0xDFFF {
		return " (this is a surrogate)"
	}
	return ""
}

func methodTypeName(t ast.Type) (string, bool) { return ast.ReceiverTypeName(t) }

func definitelyScalar(t ast.Type) bool {
	switch t.(type) {
	case ast.NumberType, ast.BoolType, ast.FloatType, ast.CharType, ast.VoidType:
		return true
	}
	return false
}

func paramSig(params []ast.Param, result ast.Type, resultOwn bool) *ast.FuncType {
	types := make([]ast.Type, len(params))
	owns := make([]bool, len(params))
	for i, p := range params {
		types[i] = p.Type
		owns[i] = p.Own
	}
	return &ast.FuncType{Params: types, ParamOwn: ast.OwnFlags(owns, len(types)), Result: result, ResultOwn: resultOwn}
}

// keyLaterImpls gives a key to each impl after the first of one trait for one
// type, when its type arguments are not those of the first impl. The key has
// the arguments in it, and the methods of the impl take it as their trait.
func (c *checker) keyLaterImpls(impls []*ast.ImplDecl) {
	first := map[string]string{}
	c.implKeys = map[*ast.ImplDecl]string{}
	for _, impl := range impls {
		typeName, ok := methodTypeName(impl.Type)
		if !ok || len(impl.TraitArgs) == 0 {
			continue
		}
		spelled := make([]string, len(impl.TraitArgs))
		for i, a := range impl.TraitArgs {
			spelled[i] = a.String()
		}
		args := strings.Join(spelled, ",")
		slot := impl.Trait + " " + typeName
		if prev, seen := first[slot]; !seen {
			first[slot] = args
			continue
		} else if prev == args {
			continue
		}
		key := impl.Trait + "$" + strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return '_'
		}, args)
		c.implKeys[impl] = key
		for _, m := range impl.Methods {
			m.ImplKey = key
		}
	}
}

// implKey is the trait identity of impl: its key from keyLaterImpls, or the
// name of its trait.
func (c *checker) implKey(impl *ast.ImplDecl) string {
	if key, later := c.implKeys[impl]; later {
		return key
	}
	return impl.Trait
}

func methodTraitKey(fn *ast.FuncDecl) string {
	if fn.ImplKey != "" {
		return fn.ImplKey
	}
	return fn.ImplTrait
}

func (c *checker) mangleMethodName(prefix, typeName, name, trait string) string {
	key := typeName + "." + name
	if trait != "" {
		if _, taken := c.info.Methods[key]; taken && !slices.Contains(c.info.MethodOwners[key], trait) {
			return prefix + typeName + "__" + trait + "__" + name
		}
	}
	return prefix + typeName + "_" + name
}

// privateMethodModule is the module of a method of that name on typeName
// whose missing `pub` hides it from the current module.
func (c *checker) privateMethodModule(typeName, method string) (string, bool) {
	if c.current == nil {
		return "", false
	}
	from := c.current.BodyModule()
	for _, im := range c.info.InherentMethods[typeName+"."+method] {
		if viewers, ok := c.methodViewers[im.Mangled]; ok && !viewers[from] {
			return im.Module, true
		}
	}
	return "", false
}

func (c *checker) recordMethodViewers(fn *ast.FuncDecl, mangled string) {
	if fn.VisibleFrom == nil {
		return
	}
	if c.methodViewers == nil {
		c.methodViewers = map[string]map[string]bool{}
	}
	c.methodViewers[mangled] = fn.VisibleFrom
}

func (c *checker) registerMethod(typeName, name, trait, mangled, srcModule string, pos ast.Position) {
	key := typeName + "." + name
	site := declSiteKey(typeName, name, trait)
	if _, exists := c.info.MethodDeclSites[site]; !exists {
		c.info.MethodDeclSites[site] = pos
	}
	if !slices.Contains(c.info.MethodInsts[site], mangled) {
		c.info.MethodInsts[site] = append(c.info.MethodInsts[site], mangled)
	}
	if trait == "" {
		c.info.InherentMethods[key] = append(c.info.InherentMethods[key], InherentMethod{Mangled: mangled, Module: srcModule, Pos: pos})
		c.info.MethodSources[mangled] = srcModule
	}
	if _, exists := c.info.Methods[key]; !exists {
		c.info.Methods[key] = mangled
		c.info.MethodSources[mangled] = srcModule
	}
	if trait == "" {
		return
	}
	traitKey := trait + "." + key
	if _, exists := c.info.TraitMethods[traitKey]; exists {
		return
	}
	c.info.TraitMethods[traitKey] = mangled
	c.info.MethodSources[mangled] = srcModule
	owners := append(c.info.MethodOwners[key], trait)
	slices.Sort(owners)
	c.info.MethodOwners[key] = owners
}

func (c *checker) instForReceiver(typeName, name, trait, mangled string, recv ast.Type) string {
	switch r := recv.(type) {
	case ast.EnumType:
		if len(r.Args) == 0 {
			return mangled
		}
	case ast.ArrayType, ast.SliceType, ast.TupleType:
		// Trait instances remain after monomorphization removes their generic
		// declaration. A concrete inherent method keeps its selected declaration.
		if trait == "" {
			if _, generic := c.info.GenericFuncs[mangled]; !generic {
				return mangled
			}
		}
	default:
		return mangled
	}
	for _, inst := range c.info.MethodInsts[declSiteKey(typeName, name, trait)] {
		// Receiver specialization must preserve the module selected by visibility.
		if trait == "" && c.info.MethodSources[inst] != c.info.MethodSources[mangled] {
			continue
		}
		if sig := c.info.FuncSigs[inst]; sig != nil && len(sig.Params) > 0 && ast.Equal(sig.Params[0], recv) {
			return inst
		}
	}
	return mangled
}

func declSiteKey(typeName, name, trait string) string {
	if trait == "" {
		return typeName + "." + name
	}
	return trait + "." + typeName + "." + name
}

// InherentMethod is one module's inherent declaration of a method.
type InherentMethod struct {
	Mangled string
	Module  string
	Pos     ast.Position
}

// inherentModuleSuffix returns the mangled-name suffix for an inherent method
// that another module already declares on the same type, or "" for the first.
func (c *checker) inherentModuleSuffix(typeName, name, trait, module string) string {
	prior := c.info.InherentMethods[typeName+"."+name]
	if trait != "" || len(prior) == 0 || len(c.info.MethodOwners[typeName+"."+name]) > 0 {
		return ""
	}
	// Map's iteration protocol method stays one per program, like a built-in method.
	if typeName == "Map" && name == "iter" {
		return ""
	}
	for _, d := range prior {
		if d.Module == module {
			return ""
		}
	}
	return fmt.Sprintf("__%d", len(prior)+1)
}

// visibleInherent narrows an inherent method to the declaration the current
// module sees, nearest first: its own module, then a direct import, then the
// rest of its import closure. A tie at the nearest rank is returned as
// candidates.
func (c *checker) visibleInherent(typeName, name, mangled string) (string, []methodCand) {
	decls := c.info.InherentMethods[typeName+"."+name]
	if len(decls) < 2 || !slices.ContainsFunc(decls, func(d InherentMethod) bool { return d.Mangled == mangled }) {
		return mangled, nil
	}
	from := ""
	if c.current != nil {
		from = c.current.BodyModule()
	}
	best := -1
	var near []InherentMethod
	for _, d := range decls {
		rank := c.moduleDistance(from, d.Module)
		if rank < 0 || (best >= 0 && rank > best) {
			continue
		}
		if rank < best || best < 0 {
			best, near = rank, nil
		}
		near = append(near, d)
	}
	if len(near) == 0 {
		return mangled, nil
	}
	if len(near) == 1 {
		return near[0].Mangled, nil
	}
	cands := make([]methodCand, len(near))
	for i, d := range near {
		cands[i] = methodCand{Pos: d.Pos, Module: d.Module}
	}
	slices.SortFunc(cands, func(a, b methodCand) int {
		if la, lb := moduleFileLabel(a.Module), moduleFileLabel(b.Module); la != lb {
			return strings.Compare(la, lb)
		}
		return a.Pos.Line - b.Pos.Line
	})
	return near[0].Mangled, cands
}

// moduleDistance ranks how near decl is to from: 0 for the same module, 1 for
// a direct import, 2 for the rest of the import closure, -1 when not visible.
func (c *checker) moduleDistance(from, decl string) int {
	switch {
	case from == "" || decl == "" || from == decl:
		return 0
	case c.info.DirectImports[from][decl]:
		return 1
	case c.moduleSees(from, decl):
		return 2
	}
	return -1
}

type methodCand struct {
	Trait  string
	Pos    ast.Position
	Module string
}

const (
	declOK = iota
	declDup
	declAmbiguous
)

func (c *checker) methodDeclConflict(typeName, name, trait string) (int, methodCand) {
	key := typeName + "." + name
	if pos, dup := c.info.MethodDeclSites[declSiteKey(typeName, name, trait)]; dup {
		return declDup, methodCand{Trait: trait, Pos: pos}
	}
	if trait == "" {
		if owners := c.info.MethodOwners[key]; len(owners) > 0 {
			return declAmbiguous, c.info.methodCands(typeName, name, owners[:1])[0]
		}
	} else if _, inherent := c.info.MethodDeclSites[key]; inherent {
		return declAmbiguous, c.info.methodCands(typeName, name, []string{""})[0]
	}
	if _, taken := c.info.Methods[key]; taken && len(c.info.MethodOwners[key]) == 0 {
		return declDup, methodCand{}
	}
	return declOK, methodCand{}
}

// callsFuncField reports whether `v.f()` calls the field f of a struct, where
// the declaration named f is an associated function. A value has no such member,
// so it does not hide the field.
func (c *checker) callsFuncField(typeName, name, mangled string) bool {
	sd := c.info.Structs[typeName]
	if sd == nil || !strings.HasPrefix(mangled, "__assoc_") {
		return false
	}
	_, callable := structFieldDeclType(sd, name).(*ast.FuncType)
	return callable
}

// errAssocOnValue refuses `v.f()` where f is an associated function of v's
// type: only a first parameter named `self` makes an impl function a method.
func (c *checker) errAssocOnValue(pos ast.Position, typeName, name string) {
	t := demangle(typeName)
	c.errfCode(pos, "E043", "%s.%s is an associated function, not a method: it has no receiver, so call it as %s.%s(...)", t, name, t, name)
}

func (c *checker) errAmbiguousMethod(pos ast.Position, typeName, name string, cands []methodCand) {
	c.errfCode(pos, "E074", "%s", ambiguousMethodMessage(typeName, name, cands))
}

func ambiguousMethodMessage(typeName, name string, cands []methodCand) string {
	parts := make([]string, len(cands))
	for i, cand := range cands {
		what := "an inherent method"
		if cand.Trait != "" {
			// The key of a later impl of one trait has its type arguments.
			trait, _, _ := strings.Cut(cand.Trait, "$")
			what = "trait " + demangle(trait)
		}
		if cand.Pos == (ast.Position{}) {
			parts[i] = what
			continue
		}
		at := cand.Pos.String()
		if cand.Module != "" {
			at = moduleFileLabel(cand.Module) + ":" + at
		}
		parts[i] = what + " (declared at " + at + ")"
	}
	return fmt.Sprintf("ambiguous method %q on %s: provided by %s", name, demangle(typeName), strings.Join(parts, " and "))
}

func (c *checker) errAmbiguousDecl(typeName, name string, cands []methodCand) {
	at := cands[0]
	for _, cand := range cands {
		if !strings.HasPrefix(cand.Module, stdlibModulePrefix) {
			at = cand
			break
		}
	}
	c.report(at.Module, at.Pos, "E074", ambiguousMethodMessage(typeName, name, cands))
}

const stdlibModulePrefix = "stdlib://"

func moduleFileLabel(module string) string {
	if rest, ok := strings.CutPrefix(module, stdlibModulePrefix); ok {
		return rest
	}
	return filepath.Base(module)
}

func SimpleTraitName(name string) string {
	if i := strings.LastIndex(name, "__"); i >= 0 {
		return name[i+2:]
	}
	return name
}

func (in *Info) ResolveMethod(typeName, name string, prefer []string) (mangled, owner string, ok bool) {
	if in == nil {
		return "", "", false
	}
	key := typeName + "." + name
	owners := in.MethodOwners[key]
	if m, o, found := in.preferredMethod(key, owners, prefer); found {
		return m, o, true
	}
	mangled, ok = in.Methods[key]
	if !ok {
		return "", "", false
	}
	for _, o := range owners {
		if in.TraitMethods[o+"."+key] == mangled {
			return mangled, o, true
		}
	}
	return mangled, "", true
}

func (in *Info) preferredMethod(key string, owners, prefer []string) (mangled, owner string, ok bool) {
	for _, want := range prefer {
		if want == "" {
			continue
		}
		want = SimpleTraitName(want)
		for _, o := range owners {
			if SimpleTraitName(o) != want {
				continue
			}
			if m, found := in.TraitMethods[o+"."+key]; found {
				return m, o, true
			}
		}
	}
	return "", "", false
}

func (in *Info) traitInScope(fromModule, trait string) bool {
	td := in.Traits[trait]
	if td == nil || fromModule == "" || td.SourceModule == "" || td.SourceModule == fromModule {
		return true
	}
	if strings.HasPrefix(fromModule, "stdlib://") && strings.HasPrefix(td.SourceModule, "stdlib://") {
		return true
	}
	return in.DirectImports[fromModule][td.SourceModule]
}

func (in *Info) ResolveMethodFrom(fromModule, typeName, name string, prefer []string) (mangled, owner string, tied []string, ok bool) {
	if in == nil {
		return "", "", nil, false
	}
	key := typeName + "." + name
	owners := in.MethodOwners[key]
	if len(owners) < 2 {
		mangled, owner, ok = in.ResolveMethod(typeName, name, prefer)
		return mangled, owner, nil, ok
	}
	if m, o, found := in.preferredMethod(key, owners, prefer); found {
		return m, o, nil, true
	}
	best := make([]string, 0, len(owners))
	for _, o := range owners {
		// A later impl of one trait does not compete with the first impl:
		// the argument of the call selects between them.
		if base, _, later := strings.Cut(o, "$"); later && slices.Contains(owners, base) {
			continue
		}
		if in.traitInScope(fromModule, o) {
			best = append(best, o)
		}
	}
	if len(best) == 0 {
		best = owners
	}
	m, found := in.TraitMethods[best[0]+"."+key]
	if !found {
		mangled, owner, ok = in.ResolveMethod(typeName, name, prefer)
		return mangled, owner, nil, ok
	}
	if len(best) > 1 {
		return m, best[0], best, true
	}
	return m, best[0], nil, true
}

// implForArgument gives the impl of the associated function typeName.name
// that takes one argument of type arg, when the type implements a trait more
// than once with different type arguments.
func (in *Info) implForArgument(typeName, name string, arg ast.Type) (owner string, ok bool) {
	key := typeName + "." + name
	owners := in.MethodOwners[key]
	later := slices.ContainsFunc(owners, func(o string) bool { return strings.Contains(o, "$") })
	if !later || arg == nil {
		return "", false
	}
	for _, o := range owners {
		sig, found := in.FuncSigs[in.TraitMethods[o+"."+key]]
		if found && len(sig.Params) == 1 && ast.Equal(sig.Params[0], arg) {
			return o, true
		}
	}
	return "", false
}

// implsThatTake gives the impls whose method typeName.name takes the arguments
// args, when the type implements one trait more than once with different type
// arguments. It gives none when the type does not.
func (c *checker) implsThatTake(typeName, name string, args []ast.Expr, s *scope) []string {
	key := typeName + "." + name
	owners := c.info.MethodOwners[key]
	base := ""
	for _, o := range owners {
		if b, _, later := strings.Cut(o, "$"); later && slices.Contains(owners, b) {
			base = b
		}
	}
	if base == "" {
		return nil
	}
	types := make([]ast.Type, len(args))
	for i, arg := range args {
		types[i] = c.checkExpr(arg, s)
	}
	var takers []string
	for _, o := range owners {
		if b, _, _ := strings.Cut(o, "$"); b != base {
			continue
		}
		sig, found := c.info.FuncSigs[c.info.TraitMethods[o+"."+key]]
		if !found || len(sig.Params) != len(args)+1 {
			continue
		}
		takes := true
		for i, at := range types {
			takes = takes && at != nil && c.assignable(sig.Params[i+1], at)
		}
		if takes {
			takers = append(takers, o)
		}
	}
	return takers
}

func (in *Info) methodCands(typeName, name string, traits []string) []methodCand {
	out := make([]methodCand, len(traits))
	for i, tr := range traits {
		site := declSiteKey(typeName, name, tr)
		out[i] = methodCand{Trait: tr, Pos: in.MethodDeclSites[site]}
		if insts := in.MethodInsts[site]; len(insts) > 0 {
			out[i].Module = in.MethodSources[insts[0]]
		}
	}
	return out
}

// resolveMethodFrom resolves a method call in the current module. tied holds
// the candidates when more than one trait or module provides the method.
func (c *checker) resolveMethodFrom(typeName, name string, prefer []string) (mangled, owner string, tied []methodCand, ok bool) {
	mangled, owner, traits, ok := c.info.ResolveMethodFrom(c.currentModule(), typeName, name, prefer)
	if !ok {
		return "", "", nil, false
	}
	if len(traits) > 0 {
		return mangled, owner, c.info.methodCands(typeName, name, traits), true
	}
	if owner == "" {
		mangled, tied = c.visibleInherent(typeName, name, mangled)
	}
	return mangled, owner, tied, true
}

func (c *checker) resolveMethod(typeName, name string, prefer []string) (mangled, owner string, ok bool) {
	mangled, owner, ok = c.info.ResolveMethod(typeName, name, prefer)
	if ok && owner == "" {
		mangled, _ = c.visibleInherent(typeName, name, mangled)
	}
	return mangled, owner, ok
}

func (c *checker) currentModule() string {
	if c.current == nil {
		return ""
	}
	return c.current.BodyModule()
}

func (c *checker) setElemHintFor(e ast.Expr, dst ast.Type) {
	c.elemHint = nil
	if _, ok := e.(*ast.ArrayLit); !ok {
		return
	}
	switch at := dst.(type) {
	case ast.ArrayType:
		c.elemHint = at.Elem
	case ast.SliceType:
		c.elemHint = at.Elem
	}
}

func forEachDynTrait(t ast.Type, fn func(string)) {
	switch x := t.(type) {
	case ast.DynTraitType:
		for _, tr := range x.Traits {
			fn(tr)
		}
	case ast.ArrayType:
		forEachDynTrait(x.Elem, fn)
	case ast.SliceType:
		forEachDynTrait(x.Elem, fn)
	case ast.TupleType:
		for _, e := range x.Elems {
			forEachDynTrait(e, fn)
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			forEachDynTrait(p, fn)
		}
		forEachDynTrait(x.Result, fn)
	case ast.StructType:
		for _, a := range x.Args {
			forEachDynTrait(a, fn)
		}
	case ast.EnumType:
		for _, a := range x.Args {
			forEachDynTrait(a, fn)
		}
	}
}

func forEachDynTraitObj(t ast.Type, fn func(ast.DynTraitType)) {
	switch x := t.(type) {
	case ast.DynTraitType:
		fn(x)
		for _, args := range x.Args {
			for _, a := range args {
				forEachDynTraitObj(a, fn)
			}
		}
	case ast.ArrayType:
		forEachDynTraitObj(x.Elem, fn)
	case ast.SliceType:
		forEachDynTraitObj(x.Elem, fn)
	case ast.TupleType:
		for _, e := range x.Elems {
			forEachDynTraitObj(e, fn)
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			forEachDynTraitObj(p, fn)
		}
		forEachDynTraitObj(x.Result, fn)
	case ast.StructType:
		for _, a := range x.Args {
			forEachDynTraitObj(a, fn)
		}
	case ast.EnumType:
		for _, a := range x.Args {
			forEachDynTraitObj(a, fn)
		}
	}
}

func forEachHandle(t ast.Type, fn func(ast.HandleType)) {
	switch x := t.(type) {
	case ast.HandleType:
		fn(x)
	case ast.ArrayType:
		forEachHandle(x.Elem, fn)
	case ast.SliceType:
		forEachHandle(x.Elem, fn)
	case ast.TupleType:
		for _, e := range x.Elems {
			forEachHandle(e, fn)
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			forEachHandle(p, fn)
		}
		forEachHandle(x.Result, fn)
	case ast.StructType:
		for _, a := range x.Args {
			forEachHandle(a, fn)
		}
	case ast.EnumType:
		for _, a := range x.Args {
			forEachHandle(a, fn)
		}
	}
}

func (c *checker) validateResourceHandles(prog *ast.Program) {
	visit := func(t ast.Type, pos ast.Position) {
		forEachHandle(t, func(h ast.HandleType) {
			if _, ok := c.info.Resources[h.Resource]; !ok {
				c.errfCode(pos, "E021", "%s", handleNotResource(h))
			}
		})
	}
	for _, fn := range prog.Funcs {
		for _, p := range fn.Params {
			visit(p.Type, fn.P)
		}
		visit(fn.ReturnType, fn.P)
		if fn.Body != nil {
			c.walkDeclaredTypes(fn.Body, visit)
		}
	}
	for _, sd := range prog.Structs {
		for _, f := range sd.Fields {
			visit(f.Type, sd.P)
		}
	}
	for _, ed := range prog.Enums {
		for _, v := range ed.Variants {
			for _, t := range v.Payloads {
				visit(t, ed.P)
			}
		}
	}
}

func handleNotResource(h ast.HandleType) string {
	name := demangle(h.Resource)
	if h.Borrowed {
		return fmt.Sprintf("`%s` is not a resource, so `borrow %s` is not a handle type; a parameter borrows by default, written `name: %s`", name, name, name)
	}
	return fmt.Sprintf("`%s` is not a resource, so `own %s` is not a handle type; a consuming parameter is written `own name: %s`", name, name, name)
}

func (c *checker) validateExports(prog *ast.Program) {
	for _, fn := range prog.Funcs {
		if fn.ExportIface == "" {
			continue
		}
		if len(fn.TypeParams) > 0 {
			c.errfCode(fn.P, "E054", "@export function %q cannot be generic (a world export has a single concrete ABI)", fn.Name)
		}
		if fn.Receiver != nil || fn.MethodRecv != "" {
			c.errfCode(fn.P, "E054", "@export cannot be applied to a method (%q); use a top-level function", fn.Name)
		}
	}
}

func (c *checker) validateDynTraitTypes(prog *ast.Program) {
	reported := map[string]bool{}
	visit := func(t ast.Type, pos ast.Position) {
		forEachDynTrait(t, func(trait string) {
			if reported[trait] {
				return
			}
			if _, ok := c.info.Traits[trait]; !ok {
				reported[trait] = true
				c.errfCode(pos, "E021", "unknown trait %q in `dyn` type", demangle(trait))
			}
		})
		forEachDynTraitObj(t, func(dt ast.DynTraitType) {
			for i, trait := range dt.Traits {
				td, ok := c.info.Traits[trait]
				if !ok {
					continue
				}
				pinned := map[string]bool{}
				for _, b := range dt.AssocFor(i) {
					pinned[b.Name] = true
				}
				if safe, reason := c.objectSafe(trait, pinned); !safe {
					if !reported[trait] {
						reported[trait] = true
						c.errfCode(pos, "E021", "trait %s is not object-safe: %s, so it cannot be used as `dyn %s`",
							demangle(trait), reason, demangle(trait))
					}
					continue
				}
				if len(td.TypeParams) > 0 {
					if got := len(dt.ArgsFor(i)); got != len(td.TypeParams) {
						key := trait + "!arity"
						if reported[key] {
							continue
						}
						reported[key] = true
						c.errfCode(pos, "E021", "generic trait %s used as `dyn` must pin its type parameter(s): expected %d argument(s) (e.g. `dyn %s[...]`), got %d",
							demangle(trait), len(td.TypeParams), demangle(trait), got)
					}
				}
			}
		})
	}
	for _, fn := range prog.Funcs {
		for _, p := range fn.Params {
			visit(p.Type, fn.P)
		}
		visit(fn.ReturnType, fn.P)
		if fn.Body != nil {
			c.walkDeclaredTypes(fn.Body, visit)
		}
	}
}

func (c *checker) walkDeclaredTypes(b *ast.Block, visit func(ast.Type, ast.Position)) {
	if b == nil {
		return
	}
	ast.Walk(b, func(n ast.Node) bool {
		forEachDeclaredType(n, func(t *ast.Type, pos ast.Position) {
			if *t != nil {
				visit(*t, pos)
			}
		})
		return true
	})
}

// inferredType reports a type of n that the checker inferred. The expression
// that makes the type has the diagnostics of the type.
func inferredType(n ast.Node, t *ast.Type) bool {
	switch x := n.(type) {
	case *ast.Var:
		return !x.WasAnnotated
	case *ast.Lambda:
		return t == &x.ReturnType && x.ReturnUnannotated
	}
	return false
}

// constParamArg reports a type argument of the call n that a const parameter
// of one of takers takes. It is not a type, and constArgDiags has its
// diagnostics.
func constParamArg(takers map[string]*ast.FuncDecl, n ast.Node, t *ast.Type) bool {
	call, ok := n.(*ast.Call)
	if !ok {
		return false
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok {
		return false
	}
	fn := takers[id.Name]
	if fn == nil {
		return false
	}
	for i, tp := range fn.TypeParams {
		if i < len(call.TypeArgs) && t == &call.TypeArgs[i] {
			return slices.Contains(fn.ConstParams, tp)
		}
	}
	return false
}

func forEachDeclaredType(n ast.Node, visit func(t *ast.Type, pos ast.Position)) {
	switch x := n.(type) {
	case *ast.Var:
		visit(&x.Type, x.P)
	case *ast.FuncDecl:
		for i := range x.Params {
			visit(&x.Params[i].Type, paramPos(x.Params[i], x.P))
		}
		visit(&x.ReturnType, x.P)
	case *ast.Lambda:
		for i := range x.Params {
			visit(&x.Params[i].Type, paramPos(x.Params[i], x.P))
		}
		visit(&x.ReturnType, x.P)
	case *ast.Call:
		if x.TypeArgsWritten {
			for i := range x.TypeArgs {
				visit(&x.TypeArgs[i], x.P)
			}
		}
	case *ast.StructLit:
		if x.TypeArgsWritten {
			for i := range x.TypeArgs {
				visit(&x.TypeArgs[i], x.P)
			}
		}
	}
}

func mentionsSelf(t ast.Type) bool {
	switch x := t.(type) {
	case ast.SelfType:
		return true
	case ast.ArrayType:
		return mentionsSelf(x.Elem)
	case ast.SliceType:
		return mentionsSelf(x.Elem)
	case ast.TupleType:
		for _, e := range x.Elems {
			if mentionsSelf(e) {
				return true
			}
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			if mentionsSelf(p) {
				return true
			}
		}
		return mentionsSelf(x.Result)
	case ast.StructType:
		for _, a := range x.Args {
			if mentionsSelf(a) {
				return true
			}
		}
	case ast.EnumType:
		for _, a := range x.Args {
			if mentionsSelf(a) {
				return true
			}
		}
	}
	return false
}

func (c *checker) objectSafe(traitName string, pinned map[string]bool) (bool, string) {
	td, ok := c.info.Traits[traitName]
	if !ok {
		return false, ""
	}
	for _, at := range td.AssocTypes {
		if !pinned[at] {
			return false, fmt.Sprintf("associated type %q is not pinned — write `dyn %s[%s = ...]`", at, demangle(traitName), at)
		}
	}
	for _, m := range td.Methods {
		params := m.Params
		if !m.Assoc {
			params = params[1:]
		}
		for _, p := range params {
			if mentionsSelf(p.Type) {
				return false, fmt.Sprintf("method %q takes Self as a non-receiver parameter", m.Name)
			}
		}
		if mentionsSelf(m.Result) {
			return false, fmt.Sprintf("method %q returns Self", m.Name)
		}
	}
	return true, ""
}

func (c *checker) checkDynMethodCall(n *ast.Call, fa *ast.FieldAccess, dt ast.DynTraitType, s *scope) ast.Type {
	for i, tr := range dt.Traits {
		if _, ok := c.info.Traits[tr]; !ok {
			return nil
		}
		pinned := map[string]bool{}
		for _, b := range dt.AssocFor(i) {
			pinned[b.Name] = true
		}
		if safe, _ := c.objectSafe(tr, pinned); !safe {
			return nil
		}
	}
	var tm *ast.TraitMethod
	var ownerTrait string
	var collidingTraits []string
	for _, tr := range dt.Traits {
		td := c.info.Traits[tr]
		for i := range td.Methods {
			if td.Methods[i].Name == fa.Field {
				if tm != nil && ownerTrait != tr {
					collidingTraits = append(collidingTraits, tr)
				} else {
					tm = &td.Methods[i]
					ownerTrait = tr
				}
				break
			}
		}
	}
	if len(collidingTraits) > 0 {
		all := append([]string{ownerTrait}, collidingTraits...)
		for i := range all {
			all[i] = demangle(all[i])
		}
		c.errfCode(fa.FieldPos, "E062", "ambiguous method %q on `%s`: declared by traits %s",
			fa.Field, dt.String(), strings.Join(all, ", "))
		return nil
	}
	if tm == nil {
		c.errfCode(fa.FieldPos, "E021", "no method %q on `%s`", fa.Field, dt.String())
		return nil
	}
	c.checkUnsafeTraitCall(n, fa.Field, tm.Unsafe)
	if tm.Assoc {
		c.errfCode(fa.FieldPos, "E021",
			"%q is an associated function of trait %s, not a method; it has no receiver, so it cannot be called through a `%s` value — call it on a concrete type",
			fa.Field, demangle(ownerTrait), dt.String())
		return nil
	}
	if len(tm.TypeParams) > 0 {
		c.errfCode(fa.FieldPos, "E021",
			"method %q has its own type parameters, so it cannot be called through a `%s` value: call it on a concrete type",
			fa.Field, dt.String())
		return nil
	}
	if td := c.info.Traits[ownerTrait]; td != nil && len(td.TypeParams) > 0 {
		var args []ast.Type
		for i, tr := range dt.Traits {
			if tr == ownerTrait {
				args = dt.ArgsFor(i)
				break
			}
		}
		if len(args) == len(td.TypeParams) {
			sub := make(map[string]ast.Type, len(args))
			for i, tp := range td.TypeParams {
				sub[tp] = args[i]
			}
			pinned := substTraitMethodTypeParams(*tm, sub)
			tm = &pinned
		}
	}
	if td := c.info.Traits[ownerTrait]; td != nil && len(td.AssocTypes) > 0 {
		var binds []ast.AssocBinding
		for i, tr := range dt.Traits {
			if tr == ownerTrait {
				binds = dt.AssocFor(i)
				break
			}
		}
		if len(binds) > 0 {
			bindings := make(map[string]ast.Type, len(binds))
			for _, b := range binds {
				bindings[b.Name] = b.Type
			}
			resolved := *tm
			resolved.Params = make([]ast.Param, len(tm.Params))
			for i, p := range tm.Params {
				p.Type = c.resolveProjWith(p.Type, bindings)
				resolved.Params[i] = p
			}
			resolved.Result = c.resolveProjWith(tm.Result, bindings)
			tm = &resolved
		}
	}
	wantParams := tm.Params[1:]
	result := c.cloneSpelling(ast.SubstSelf(tm.Result, dt))
	if len(n.Args) != len(wantParams) {
		c.errfCode(n.P, "E004", "%s", arityMsg(fmt.Sprintf("method %q", fa.Field), len(wantParams), len(n.Args), "argument"))
		return result
	}
	signature := []ast.Type{result}
	for i, arg := range n.Args {
		at := c.checkExpr(arg, s)
		want := c.cloneSpelling(ast.SubstSelf(wantParams[i].Type, dt))
		signature = append(signature, want)
		if at != nil && !c.argOK(&n.Args[i], want, at, wantParams[i].Own) {
			c.errfCode(arg.Pos(), "E038", "argument %d to %q: expected %s, got %s", i+1, fa.Field, want, at)
		}
	}
	n.Method = &ast.MethodCallSite{Field: fa.Field, FieldPos: fa.FieldPos, Receiver: dt, OwnerTrait: ownerTrait, DynSignature: signature}
	n.DynTrait = ownerTrait
	return result
}

func (c *checker) normalizeEnumKinds(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.StructType:
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = c.normalizeEnumKinds(a)
		}
		if _, isEnum := c.info.Enums[x.Name]; isEnum {
			return ast.EnumType{Name: x.Name, Args: args}
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.EnumType:
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = c.normalizeEnumKinds(a)
		}
		if _, isEnum := c.info.Enums[x.Name]; !isEnum {
			if _, isStruct := c.info.Structs[x.Name]; isStruct {
				return ast.StructType{Name: x.Name, Args: args}
			}
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.ArrayType:
		return ast.ArrayType{Elem: c.normalizeEnumKinds(x.Elem)}
	case ast.SliceType:
		return ast.SliceType{Elem: c.normalizeEnumKinds(x.Elem)}
	case ast.TupleType:
		els := make([]ast.Type, len(x.Elems))
		for i, e := range x.Elems {
			els[i] = c.normalizeEnumKinds(e)
		}
		return ast.TupleType{Elems: els}
	}
	return t
}

func sigMatches(sig *ast.FuncType, want []ast.Type, wantRet ast.Type) bool {
	if len(sig.Params) != len(want) {
		return false
	}
	for i := range want {
		if !ast.Equal(sig.Params[i], want[i]) {
			return false
		}
	}
	return ast.Equal(sig.Result, wantRet)
}

const cmpImport = "`import \"core/cmp\";`"

// cmpHint says where a cmp trait for t can come from. core/cmp implements Eq,
// Ord, Hash and Debug for Option, Result, owned arrays and tuples when their parts
// do, so the hint moves to the first part that is not a scalar, or else asks
// for the import. A type that no module can implement the trait for gets
// advice on its parts, not an impl that the orphan rule refuses.
func cmpHint(t ast.Type, derive, trait string) string {
	short := strings.TrimPrefix(trait, "cmp.")
	if parts, ok := cmpParts(t); ok && trait != "cmp.Display" {
		for _, a := range parts {
			if noCmpPart(a) {
				return fmt.Sprintf("%s cannot implement `%s`: its part %s has no `%s`", t, short, a, short)
			}
			switch a.(type) {
			case ast.StructType, ast.EnumType, ast.ArrayType, ast.SliceType, ast.TupleType:
				return fmt.Sprintf("%s implements `%s` when its parts do: %s", t, short, cmpHint(a, derive, trait))
			}
		}
		return fmt.Sprintf("%s implements `%s` in core/cmp: add %s", t, short, cmpImport)
	}
	tn, _ := methodTypeName(t)
	if _, ok := cmpParts(t); ok || tn == "" || noCmpPart(t) {
		if trait != "cmp.Display" {
			return fmt.Sprintf("%s cannot implement `%s`: compare its parts instead", t, short)
		}
		return fmt.Sprintf("%s cannot implement `%s`: convert its parts to strings first", t, short)
	}
	return deriveHint(tn, derive, trait)
}

// No module can implement a cmp trait for a function, a dyn value or a Map.
func noCmpPart(t ast.Type) bool {
	switch t := t.(type) {
	case *ast.FuncType, ast.DynTraitType:
		return true
	case ast.StructType:
		return t.Name == "Map" && len(t.Args) == 2
	}
	return false
}

// cmpParts gives the parts of a type that core/cmp compares structurally.
func cmpParts(t ast.Type) ([]ast.Type, bool) {
	switch t := t.(type) {
	case ast.EnumType:
		if t.Name == "Option" || t.Name == "Result" {
			return t.Args, true
		}
	case ast.ArrayType:
		return []ast.Type{t.Elem}, true
	case ast.TupleType:
		return t.Elems, true
	}
	return nil, false
}

// displayHint is the advice of an E038 for a print of t.
func displayHint(t ast.Type) string {
	if tp, ok := t.(ast.ParamType); ok {
		return fmt.Sprintf("type parameter %s has no `Display` bound; add the bound [%s: cmp.Display]", tp.Name, tp.Name)
	}
	return cmpHint(t, "cmp.Display", "cmp.Display")
}

func deriveHint(tn, derive, trait string) string {
	mod, simple, foreign := strings.Cut(tn, "__")
	if mod == "" {
		foreign = false
	}
	if !foreign {
		simple = tn
	}
	routes := fmt.Sprintf("`@derive(%s)`", derive)
	if trait != "" {
		routes += fmt.Sprintf(" (or `impl %s for %s`)", trait, simple)
	}
	if !foreign {
		return fmt.Sprintf("add %s, which requires %s", routes, cmpImport)
	}
	orphan := ""
	if trait != "" {
		orphan = " (an impl written here instead would be an orphan impl)"
	}
	return fmt.Sprintf("add %s in module `%s`, which declares it and needs %s there%s", routes, mod, cmpImport, orphan)
}

// derivableTraits are the traits that @derive accepts, in the order that E021
// names them.
var derivableTraits = []string{"Eq", "Display", "Debug", "Ord", "Hash", "Json", "FromJson", "Default", "Arbitrary", "CLayout"}

func deriveKind(name string) string {
	if simple := SimpleTraitName(name); slices.Contains(derivableTraits, simple) {
		return simple
	}
	return ""
}

func notDerivable(name string) string {
	last := len(derivableTraits) - 1
	return fmt.Sprintf("cannot @derive(%s): only %s, and %s are derivable", demangle(name), strings.Join(derivableTraits[:last], ", "), derivableTraits[last])
}

func hasStdJson(prog *ast.Program) bool {
	for _, pf := range prog.Funcs {
		if pf.Name == "json__parse" {
			return true
		}
	}
	return false
}

func fromJsonFieldTypes(types []ast.Type) ([]ast.Type, int, bool) {
	out := make([]ast.Type, len(types))
	for i, t := range types {
		e := fromJsonElem(t)
		if container, nested := fromJsonContainer(e); nested && container != "option" {
			return nil, i, false
		}
		switch e.(type) {
		case ast.SliceType, ast.TupleType, *ast.FuncType, ast.StrType:
			return nil, i, false
		}
		out[i] = e
	}
	return out, -1, true
}

func fromJsonContainer(t ast.Type) (string, bool) {
	switch x := t.(type) {
	case ast.ArrayType:
		return "array", true
	case ast.EnumType:
		if x.Name == "Option" && len(x.Args) == 1 {
			return "option", true
		}
	}
	return "", false
}

func fromJsonElem(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.ArrayType:
		return x.Elem
	case ast.EnumType:
		if x.Name == "Option" && len(x.Args) == 1 {
			return x.Args[0]
		}
	}
	return t
}

func (c *checker) typeImplsEqAndHash(typeName string) bool {
	hasEq, hasHash := false, false
	for trait, types := range c.info.Impls {
		if !types[typeName] {
			continue
		}
		switch deriveKind(trait) {
		case "Eq":
			hasEq = true
		case "Hash":
			hasHash = true
		}
	}
	return hasEq && hasHash
}

const MapVoidValue = "map value type () is not supported — a set of keys is std/pset's `PSet`"

func (c *checker) mapKeyTypeError(k ast.Type) string {
	switch kt := k.(type) {
	case ast.NumberType, ast.CharType, ast.StringType, ast.StrType, ast.BoolType, ast.ParamType:
		return ""
	case ast.StructType:
		if c.typeImplsEqAndHash(kt.Name) {
			return ""
		}
		return fmt.Sprintf("map key type %s is not supported — a struct used as a key must derive Eq and Hash: %s", k, deriveHint(kt.Name, "cmp.Eq, cmp.Hash", ""))
	case ast.EnumType:
		if c.typeImplsEqAndHash(kt.Name) {
			return ""
		}
		return fmt.Sprintf("map key type %s is not supported — an enum used as a key must derive Eq and Hash: %s", k, deriveHint(kt.Name, "cmp.Eq, cmp.Hash", ""))
	case ast.TupleType, ast.ArrayType:
		if ast.StructuralMapKey(k) {
			return ""
		}
		return fmt.Sprintf("map key type %s is not supported — a tuple or array used as a key may hold only integers, booleans, chars, strings, and such tuples and arrays", k)
	}
	return fmt.Sprintf("map key type %s is not yet supported — use i32, string, or a struct/enum with `@derive(cmp.Eq, cmp.Hash)`, which requires %s", k, cmpImport)
}

type deriveConf struct {
	impls   map[string]map[string]bool
	methods map[string]map[string]bool
}

func newDeriveConf(prog *ast.Program) *deriveConf {
	dc := &deriveConf{impls: map[string]map[string]bool{}, methods: map[string]map[string]bool{}}
	add := func(m map[string]map[string]bool, k1, k2 string) {
		if m[k1] == nil {
			m[k1] = map[string]bool{}
		}
		m[k1][k2] = true
	}
	for _, im := range prog.Impls {
		if tn, ok := methodTypeName(im.Type); ok {
			add(dc.impls, im.Trait, tn)
		}
	}
	for _, sd := range prog.Structs {
		for _, dn := range sd.Derives {
			add(dc.impls, dn, sd.Name)
		}
	}
	for _, ed := range prog.Enums {
		for _, dn := range ed.Derives {
			add(dc.impls, dn, ed.Name)
		}
	}
	for _, fn := range prog.Funcs {
		if fn.Receiver == nil {
			continue
		}
		if tn, ok := methodTypeName(fn.Receiver.Type); ok {
			add(dc.methods, tn, fn.Name)
		}
	}
	return dc
}

func (dc *deriveConf) conforms(td *ast.TraitDecl, dn, tn string) bool {
	if dc.impls[dn][tn] {
		return true
	}
	required := false
	for _, m := range td.Methods {
		if m.Body != nil {
			continue
		}
		required = true
		if !dc.methods[tn][m.Name] {
			return false
		}
	}
	return required
}

// A deriveGap says why a field of a @derive does not implement the trait. part
// is the type that has no impl: the type of the field, or a type in it.
type deriveGap struct {
	label  string
	field  ast.Type
	part   ast.Type
	sealed bool
}

// typeGap finds the type in t that does not implement dn. The last result
// says that no module can implement dn for that type. An array, an Option, a
// Result and a tuple implement each other trait by their parts, and no
// module can implement Display for them.
func (dc *deriveConf) typeGap(td *ast.TraitDecl, dn, kind string, t ast.Type, typeParams []string) (ast.Type, bool) {
	if _, fn := t.(*ast.FuncType); fn {
		return t, true
	}
	if parts, ok := cmpParts(t); ok {
		switch kind {
		case "Display":
			return t, true
		case "Eq", "Ord", "Hash", "Debug", "Arbitrary":
			for _, part := range parts {
				if bad, sealed := dc.typeGap(td, dn, kind, part, typeParams); bad != nil {
					return bad, sealed
				}
			}
			return nil, false
		}
	}
	tn, ok := methodTypeName(t)
	if !ok || slices.Contains(typeParams, tn) || dc.conforms(td, dn, tn) {
		return nil, false
	}
	return t, tn == "Map" || tn == "Cell"
}

// deriveFieldGap finds the first field whose type does not implement dn.
func (dc *deriveConf) deriveFieldGap(td *ast.TraitDecl, dn, kind string, labels []string, types []ast.Type, typeParams []string) (deriveGap, bool) {
	for i, t := range types {
		if part, sealed := dc.typeGap(td, dn, kind, t, typeParams); part != nil {
			return deriveGap{label: labels[i], field: t, part: part, sealed: sealed}, true
		}
	}
	return deriveGap{}, false
}

// deriveTypeLabel names t in an E021 of a @derive: the name of a struct or an
// enum without its type arguments, and each other type as written.
func deriveTypeLabel(t ast.Type) string {
	_, unit := t.(ast.VoidType)
	if _, structural := cmpParts(t); !structural && !unit {
		if tn, ok := methodTypeName(t); ok {
			return demangle(tn)
		}
	}
	return t.String()
}

func (c *checker) preCheckDeriveFields(dc *deriveConf, td *ast.TraitDecl, dn, kind, what string, p ast.Position, labels []string, types []ast.Type, typeParams []string) bool {
	if kind == "" {
		return false
	}
	if kind == "Default" {
		labels, types = nominalFields(labels, types)
	}
	gap, bad := dc.deriveFieldGap(td, dn, kind, labels, types, typeParams)
	if !bad {
		return false
	}
	field := deriveTypeLabel(gap.field)
	switch {
	case gap.sealed:
		c.errfCode(p, "E021", "cannot @derive(%s) for %s: %s of type %s does not implement %s, and no module can implement it for that type — remove the derive",
			demangle(dn), demangle(what), gap.label, field, demangle(dn))
	case !ast.Equal(gap.part, gap.field):
		part := deriveTypeLabel(gap.part)
		c.errfCode(p, "E021", "cannot @derive(%s) for %s: %s of type %s does not implement %s, because its part %s does not — add `impl %s for %s` (or remove the derive)",
			demangle(dn), demangle(what), gap.label, field, demangle(dn), part, demangle(dn), part)
	default:
		c.errfCode(p, "E021", "cannot @derive(%s) for %s: %s of type %s does not implement %s — add `impl %s for %s` (or remove the derive)",
			demangle(dn), demangle(what), gap.label, field, demangle(dn), demangle(dn), field)
	}
	return true
}

func nominalFields(labels []string, types []ast.Type) ([]string, []ast.Type) {
	var ls []string
	var ts []ast.Type
	for i, t := range types {
		if _, structural := cmpParts(t); structural {
			continue
		}
		switch t.(type) {
		case ast.StructType, ast.EnumType:
			ls = append(ls, labels[i])
			ts = append(ts, t)
		}
	}
	return ls, ts
}

func (c *checker) synthesizeDerives(prog *ast.Program) {
	var dc *deriveConf
	for _, sd := range prog.Structs {
		if len(sd.Derives) > 0 {
			dc = newDeriveConf(prog)
			break
		}
	}
	if dc == nil {
		for _, ed := range prog.Enums {
			if len(ed.Derives) > 0 {
				dc = newDeriveConf(prog)
				break
			}
		}
	}
	cl := newClayouts(prog)
	for _, sd := range prog.Structs {
		if len(sd.Derives) == 0 {
			continue
		}
		derives := sd.Derives
		sd.Derives = nil
		recvType, implTypeParams := deriveRecvStruct(sd)
		for _, dn := range derives {
			td, ok := c.info.Traits[dn]
			if !ok {
				c.report(sd.SourceModule, sd.P, "E021", fmt.Sprintf("@derive(%s): unknown trait", demangle(dn)))
				c.unresolvedImpl(dn, sd.Name)
				continue
			}
			kind := deriveKind(dn)
			if kind == "" {
				c.errfCode(sd.P, "E021", "%s", notDerivable(dn))
				continue
			}
			labels := make([]string, len(sd.Fields))
			types := make([]ast.Type, len(sd.Fields))
			for i, f := range sd.Fields {
				labels[i] = "field " + f.Name
				types[i] = f.Type
			}
			if kind == "CLayout" {
				c.deriveCLayout(prog, cl, sd, dn, recvType)
				continue
			}
			if kind == "Arbitrary" && !hasStdProp(prog) {
				c.errfCode(sd.P, "E021", "cannot @derive(%s): the choices are std/prop's; import \"std/prop\"", demangle(dn))
				continue
			}
			if kind == "FromJson" {
				elems, ok := c.fromJsonDeriveTypes(prog, sd.P, dn, sd.Name, labels, types)
				if !ok {
					continue
				}
				types = elems
			}
			if c.preCheckDeriveFields(dc, td, dn, kind, sd.Name, sd.P, labels, types, sd.TypeParams) {
				continue
			}
			var method, seeded *ast.FuncDecl
			switch kind {
			case "Eq":
				method = synthEq(sd, recvType)
			case "Display":
				method = synthDisplay(sd, recvType)
			case "Debug":
				method = synthDebug(sd, recvType)
			case "Ord":
				method = synthOrd(sd, recvType)
			case "Hash":
				method = synthHash(sd, recvType)
				if td.SourceModule == "core/cmp" {
					seeded = synthHashSeeded(sd, recvType)
				}
			case "Json":
				method = synthJson(sd, recvType)
			case "FromJson":
				method = synthFromJsonValue(sd, recvType)
				text := synthFromJsonText(recvType.Name, recvType)
				text.SourceModule = sd.SourceModule
				text.ImplTrait = dn
				bindDeriveTypeParams(text, implTypeParams, dn)
				prog.Funcs = append(prog.Funcs, text)
			case "Arbitrary":
				method = synthStructArbitrary(sd, recvType)
			case "Default":
				m, badField, badType := synthDefault(sd, recvType)
				if m == nil {
					c.errfCode(sd.P, "E021", "cannot @derive(%s) for %s: field %q has type %s, which has no default; implement %s by hand", demangle(dn), demangle(sd.Name), badField, badType, demangle(dn))
					continue
				}
				method = m
			}
			names := []string{method.Name}
			for _, m := range []*ast.FuncDecl{method, seeded} {
				if m == nil {
					continue
				}
				m.SourceModule = sd.SourceModule
				m.ImplTrait = dn
				bindDeriveTypeParams(m, implTypeParams, dn)
				prog.Funcs = append(prog.Funcs, m)
			}
			if seeded != nil {
				names = append(names, seeded.Name)
			}
			prog.Impls = append(prog.Impls, &ast.ImplDecl{
				P: sd.P, Trait: dn, TraitPos: sd.P, Type: recvType, TypePos: sd.P,
				MethodNames: names, SourceModule: sd.SourceModule,
				TypeParams: implTypeParams, Bounds: deriveBounds(implTypeParams, dn),
			})
		}
	}
	for _, ed := range prog.Enums {
		if len(ed.Derives) == 0 {
			continue
		}
		derives := ed.Derives
		ed.Derives = nil
		recvType, implTypeParams := deriveRecvEnum(ed)
		for _, dn := range derives {
			td, ok := c.info.Traits[dn]
			if !ok {
				c.report(ed.SourceModule, ed.P, "E021", fmt.Sprintf("@derive(%s): unknown trait", demangle(dn)))
				c.unresolvedImpl(dn, ed.Name)
				continue
			}
			var labels []string
			var types []ast.Type
			for _, v := range ed.Variants {
				for _, pt := range v.Payloads {
					labels = append(labels, "variant "+v.Name+" payload")
					types = append(types, pt)
				}
			}
			if deriveKind(dn) == "CLayout" {
				c.errfCode(ed.P, "E021", "cannot @derive(%s) for %s: only a struct has a C layout", demangle(dn), demangle(ed.Name))
				continue
			}
			if deriveKind(dn) == "Arbitrary" && !hasStdProp(prog) {
				c.errfCode(ed.P, "E021", "cannot @derive(%s): the choices are std/prop's; import \"std/prop\"", demangle(dn))
				continue
			}
			if deriveKind(dn) == "FromJson" {
				elems, ok := c.fromJsonDeriveTypes(prog, ed.P, dn, ed.Name, labels, types)
				if !ok {
					continue
				}
				types = elems
			}
			if c.preCheckDeriveFields(dc, td, dn, deriveKind(dn), ed.Name, ed.P, labels, types, ed.TypeParams) {
				continue
			}
			var method, seeded *ast.FuncDecl
			switch deriveKind(dn) {
			case "Eq":
				method = synthEnumEq(ed, recvType)
			case "Display":
				method = synthEnumDisplay(ed, recvType)
			case "Debug":
				method = synthEnumDebug(ed, recvType)
			case "Ord":
				method = synthEnumOrd(ed, recvType)
			case "Hash":
				method = synthEnumHash(ed, recvType)
				if td.SourceModule == "core/cmp" {
					seeded = synthEnumHashSeeded(ed, recvType)
				}
			case "Json":
				method = synthEnumJson(ed, recvType)
			case "FromJson":
				method = synthEnumFromJsonValue(ed, recvType)
				text := synthFromJsonText(recvType.Name, recvType)
				text.SourceModule = ed.SourceModule
				text.ImplTrait = dn
				bindDeriveTypeParams(text, implTypeParams, dn)
				prog.Funcs = append(prog.Funcs, text)
			case "Arbitrary":
				method = synthEnumArbitrary(ed, recvType)
			case "Default":
				m, badType := synthEnumDefault(ed, recvType)
				if m == nil {
					c.errfCode(ed.P, "E021", "cannot @derive(%s) for enum %s: first variant has a payload of type %s, which has no default; implement %s by hand", demangle(dn), demangle(ed.Name), badType, demangle(dn))
					continue
				}
				method = m
			default:
				c.errfCode(ed.P, "E021", "%s", notDerivable(dn))
				continue
			}
			names := []string{method.Name}
			for _, m := range []*ast.FuncDecl{method, seeded} {
				if m == nil {
					continue
				}
				m.SourceModule = ed.SourceModule
				m.ImplTrait = dn
				bindDeriveTypeParams(m, implTypeParams, dn)
				prog.Funcs = append(prog.Funcs, m)
			}
			if seeded != nil {
				names = append(names, seeded.Name)
			}
			prog.Impls = append(prog.Impls, &ast.ImplDecl{
				P: ed.P, Trait: dn, TraitPos: ed.P, Type: recvType, TypePos: ed.P,
				MethodNames: names, SourceModule: ed.SourceModule,
				TypeParams: implTypeParams, Bounds: deriveBounds(implTypeParams, dn),
			})
		}
	}
}

// orphanImpl is true when neither td nor the type typeName is declared in the
// module of impl.
func (c *checker) orphanImpl(impl *ast.ImplDecl, td *ast.TraitDecl, typeName string) bool {
	if impl.SourceModule == "" || td.SourceModule == impl.SourceModule {
		return false
	}
	if sd, ok := c.info.Structs[typeName]; ok && sd.SourceModule == impl.SourceModule {
		return false
	}
	ed, ok := c.info.Enums[typeName]
	return !ok || ed.SourceModule != impl.SourceModule
}

func (c *checker) synthesizeTraitDefaults(prog *ast.Program) {
	for _, impl := range prog.Impls {
		td, ok := c.info.Traits[impl.Trait]
		if !ok {
			continue
		}
		typeName, named := receiverNamespace(impl.Type)
		orphan := named && c.orphanImpl(impl, td, typeName)
		self := c.normalizeEnumKinds(impl.Type)
		provided := map[string]bool{}
		for _, mn := range impl.MethodNames {
			provided[mn] = true
		}
		for _, m := range td.Methods {
			if m.Body == nil || provided[m.Name] {
				continue
			}
			method := &ast.FuncDecl{
				P:              m.P,
				NamePos:        m.P,
				Name:           m.Name,
				ReturnType:     m.Result,
				ReturnOwn:      m.ResultOwn,
				Body:           ast.CloneBlock(m.Body),
				SourceModule:   impl.SourceModule,
				SourceFile:     td.SourceModule,
				DeclName:       m.Name,
				DefiningModule: td.SourceModule,
				ImplTrait:      impl.Trait,
				TraitDefault:   impl.Trait,
				Unsafe:         m.Unsafe,
			}
			if m.Assoc {
				method.Params = append([]ast.Param(nil), m.Params...)
				method.AssocConst = m.Const
				if tn, ok := receiverNamespace(self); ok {
					method.AssocType = tn
				} else {
					method.AssocType = self.String()
				}
			} else {
				recv := m.Params[0]
				method.Receiver = &ast.Param{Name: recv.Name, Type: self, Own: recv.Own}
				method.Params = append([]ast.Param(nil), m.Params[1:]...)
			}
			own, renamed := renameApart(m.TypeParams, impl.TypeParams, impl.TraitArgs)
			ownTo := make([]ast.Type, len(own))
			for i, v := range own {
				ownTo[i] = ast.ParamType{Name: v}
			}
			substTraitArgs(method, m.TypeParams, ownTo)
			substTraitArgs(method, td.TypeParams, implTraitArgs(impl))
			substTraitConsts(method, td, implTraitArgs(impl))
			method.ReturnType = ast.SubstSelf(method.ReturnType, self)
			method.Params = substSelfParams(method.Params, self)
			ast.Walk(method.Body, func(n ast.Node) bool {
				forEachDeclaredType(n, func(t *ast.Type, _ ast.Position) {
					*t = ast.SubstSelf(*t, self)
				})
				return true
			})
			if len(impl.TypeParams) > 0 || len(own) > 0 {
				method.TypeParams = append(append([]string(nil), impl.TypeParams...), own...)
				method.ConstParams = impl.ConstParams
				method.Bounds = mergeBounds(impl.Bounds, m.Bounds, renamed)
				method.BoundArgs = mergeBounds(impl.BoundArgs, m.BoundArgs, renamed)
			}
			if orphan {
				if c.orphanDefaults == nil {
					c.orphanDefaults = map[*ast.FuncDecl]bool{}
				}
				c.orphanDefaults[method] = true
			}
			prog.Funcs = append(prog.Funcs, method)
			impl.MethodNames = append(impl.MethodNames, m.Name)
		}
	}
}

func (c *checker) cloneSpelling(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.StructType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = c.cloneSpelling(a)
		}
		if name := ast.MangleInst(x.Name, args); c.info.Structs[name] != nil {
			return ast.StructType{Name: name}
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.EnumType:
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = c.cloneSpelling(a)
		}
		if name := ast.MangleInst(x.Name, args); c.info.Enums[name] != nil {
			return ast.EnumType{Name: name}
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i, e := range x.Elems {
			out.Elems[i] = c.cloneSpelling(e)
		}
		return out
	case ast.ArrayType:
		return ast.ArrayType{Elem: c.cloneSpelling(x.Elem)}
	case ast.SliceType:
		return ast.SliceType{Elem: c.cloneSpelling(x.Elem)}
	case *ast.FuncType:
		out := &ast.FuncType{Result: c.cloneSpelling(x.Result), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, c.cloneSpelling(p))
		}
		return out
	}
	return t
}

func wrapsSelf(t ast.Type) bool {
	switch x := t.(type) {
	case ast.StructType:
		for _, a := range x.Args {
			if mentionsSelf(a) || wrapsSelf(a) {
				return true
			}
		}
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, wrapsSelf)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, wrapsSelf)
	case ast.ArrayType:
		return wrapsSelf(x.Elem)
	}
	return false
}

func renameApart(own, impl []string, args []ast.Type) ([]string, map[string]string) {
	taken := map[string]bool{}
	for _, n := range impl {
		taken[n] = true
	}
	for _, a := range args {
		taken[a.String()] = true
	}
	for _, n := range own {
		taken[n] = true
	}
	var out []string
	var renamed map[string]string
	for _, n := range own {
		fresh := n
		if slices.Contains(impl, n) || slices.ContainsFunc(args, func(a ast.Type) bool { return a.String() == n }) {
			for k := 1; taken[fresh]; k++ {
				fresh = fmt.Sprintf("%s%d", n, k)
			}
			taken[fresh] = true
			if renamed == nil {
				renamed = map[string]string{}
			}
			renamed[n] = fresh
		}
		out = append(out, fresh)
	}
	return out, renamed
}

func mergeBounds[V any](impl, own map[string]V, renamed map[string]string) map[string]V {
	if len(own) == 0 {
		return impl
	}
	out := make(map[string]V, len(impl)+len(own))
	for k, v := range impl {
		out[k] = v
	}
	for k, v := range own {
		if r, ok := renamed[k]; ok {
			k = r
		}
		out[k] = v
	}
	return out
}

// substTraitConsts puts in each read of a const parameter of td the impl's
// argument for it: the integer of `impl Fixed[8] for B`, or the name of
// `impl[const M: i32] Fixed[M] for Ring[M, i32]`.
func substTraitConsts(method *ast.FuncDecl, td *ast.TraitDecl, args []ast.Type) {
	if len(td.ConstParams) == 0 || len(args) != len(td.TypeParams) {
		return
	}
	to := map[string]ast.Expr{}
	for i, tp := range td.TypeParams {
		if !slices.Contains(td.ConstParams, tp) {
			continue
		}
		switch a := args[i].(type) {
		case ast.ConstArg:
			to[tp] = &ast.NumberLit{Value: a.Value}
		case ast.ParamType:
			to[tp] = &ast.Ident{Name: a.Name}
		case ast.StructType:
			if len(a.Args) == 0 {
				to[tp] = &ast.Ident{Name: a.Name}
			}
		}
	}
	for _, p := range method.Params {
		delete(to, p.Name)
	}
	if method.Receiver != nil {
		delete(to, method.Receiver.Name)
	}
	if len(to) == 0 {
		return
	}
	ast.RewriteBlockExprs(method.Body, func(e ast.Expr) ast.Expr {
		id, ok := e.(*ast.Ident)
		if !ok {
			return e
		}
		r, ok := to[id.Name]
		if !ok {
			return e
		}
		switch x := r.(type) {
		case *ast.NumberLit:
			return &ast.NumberLit{P: id.P, Value: x.Value}
		case *ast.Ident:
			return &ast.Ident{P: id.P, Name: x.Name}
		}
		return e
	})
}

func implTraitArgs(impl *ast.ImplDecl) []ast.Type {
	if len(impl.TypeParams) == 0 {
		return impl.TraitArgs
	}
	tps := make(map[string]bool, len(impl.TypeParams))
	for _, tp := range impl.TypeParams {
		tps[tp] = true
	}
	out := make([]ast.Type, len(impl.TraitArgs))
	for i, a := range impl.TraitArgs {
		out[i] = normalizeParamRefs(a, tps)
	}
	return out
}

func substTraitArgs(method *ast.FuncDecl, params []string, args []ast.Type) {
	if len(params) == 0 || len(params) != len(args) {
		return
	}
	sub := make(map[string]ast.Type, len(params))
	for i, p := range params {
		sub[p] = args[i]
	}
	method.ReturnType = substByName(method.ReturnType, sub)
	for i := range method.Params {
		method.Params[i].Type = substByName(method.Params[i].Type, sub)
	}
	if method.Body != nil {
		ast.Walk(method.Body, func(n ast.Node) bool {
			forEachDeclaredType(n, func(t *ast.Type, _ ast.Position) {
				*t = substByName(*t, sub)
			})
			return true
		})
	}
}

func substSelfParams(params []ast.Param, self ast.Type) []ast.Param {
	if len(params) == 0 {
		return nil
	}
	out := make([]ast.Param, len(params))
	for i, p := range params {
		out[i] = p
		out[i].Type = ast.SubstSelf(p.Type, self)
	}
	return out
}

func deriveRecvStruct(sd *ast.StructDecl) (ast.StructType, []string) {
	if len(sd.TypeParams) == 0 {
		return ast.StructType{Name: sd.Name}, nil
	}
	args := make([]ast.Type, len(sd.TypeParams))
	for i, tp := range sd.TypeParams {
		args[i] = ast.ParamType{Name: tp}
	}
	return ast.StructType{Name: sd.Name, Args: args}, sd.TypeParams
}

func deriveRecvEnum(ed *ast.EnumDecl) (ast.EnumType, []string) {
	if len(ed.TypeParams) == 0 {
		return ast.EnumType{Name: ed.Name}, nil
	}
	args := make([]ast.Type, len(ed.TypeParams))
	for i, tp := range ed.TypeParams {
		args[i] = ast.ParamType{Name: tp}
	}
	return ast.EnumType{Name: ed.Name, Args: args}, ed.TypeParams
}

// receiverOrdered puts the type parameters in tps that the receiver type t
// spells first, in the order of t, so that the type arguments of a receiver
// such as `PMap[K: cmp.Hash, V]` bind K and V in that order.
func receiverOrdered(t ast.Type, tps []string) []string {
	var out []string
	var walk func(t ast.Type)
	add := func(name string) {
		if slices.Contains(tps, name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	walk = func(t ast.Type) {
		switch x := t.(type) {
		case ast.ParamType:
			add(x.Name)
		case ast.StructType:
			add(x.Name)
			for _, a := range x.Args {
				walk(a)
			}
		case ast.EnumType:
			add(x.Name)
			for _, a := range x.Args {
				walk(a)
			}
		case ast.ArrayType:
			walk(x.Elem)
		case ast.SliceType:
			walk(x.Elem)
		case ast.TupleType:
			for _, e := range x.Elems {
				walk(e)
			}
		}
	}
	walk(t)
	for _, tp := range tps {
		if !slices.Contains(out, tp) {
			out = append(out, tp)
		}
	}
	return out
}

func (c *checker) collectFreeTypeVars(t ast.Type, out *[]string, seen map[string]bool, src string) {
	named := func(name string, args []ast.Type) {
		if !c.nominalVisibleFrom(name, src) {
			if !seen[name] {
				seen[name] = true
				*out = append(*out, name)
			}
			return
		}
		for i := range args {
			c.collectFreeTypeVars(args[i], out, seen, src)
		}
	}
	switch x := t.(type) {
	case ast.StructType:
		named(x.Name, x.Args)
	case ast.EnumType:
		named(x.Name, x.Args)
	case ast.ArrayType:
		c.collectFreeTypeVars(x.Elem, out, seen, src)
	case ast.SliceType:
		c.collectFreeTypeVars(x.Elem, out, seen, src)
	case ast.TupleType:
		for i := range x.Elems {
			c.collectFreeTypeVars(x.Elems[i], out, seen, src)
		}
	}
}

func (c *checker) nominalVisibleFrom(name, src string) bool {
	if sd, ok := c.info.Structs[name]; ok {
		return c.moduleSees(src, sd.SourceModule)
	}
	if ed, ok := c.info.Enums[name]; ok {
		return c.moduleSees(src, ed.SourceModule)
	}
	return false
}

func (c *checker) moduleSees(from, decl string) bool {
	if from == "" || decl == "" || from == decl {
		return true
	}
	if c.info.ModuleImports == nil {
		return true
	}
	return c.info.ModuleImports[from][decl]
}

func (c *checker) moduleSeesVariant(from, decl string) bool {
	if from == "" || decl == "" || from == decl {
		return true
	}
	if c.info.ModuleImports == nil {
		return true
	}
	return c.info.ModuleImports[from][decl]
}

func bindDeriveTypeParams(method *ast.FuncDecl, typeParams []string, trait string) {
	if len(typeParams) == 0 {
		return
	}
	method.TypeParams = typeParams
	method.Bounds = deriveBounds(typeParams, trait)
}

// deriveBounds bounds each type parameter of a derived impl by the derived
// trait: Box[T] derives Eq only where T has Eq.
func deriveBounds(typeParams []string, trait string) map[string][]string {
	if len(typeParams) == 0 {
		return nil
	}
	bounds := make(map[string][]string, len(typeParams))
	for _, tp := range typeParams {
		bounds[tp] = []string{trait}
	}
	return bounds
}

func synthEnumEq(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	variantEq := true
	for _, v := range ed.Variants {
		variantEq = variantEq && len(v.Payloads) == 0
		sBind := make([]string, len(v.Payloads))
		oBind := make([]string, len(v.Payloads))
		for i := range v.Payloads {
			sBind[i] = fmt.Sprintf("__s%d", i)
			oBind[i] = fmt.Sprintf("__o%d", i)
		}
		var eqExpr ast.Expr = &ast.BoolLit{Value: true}
		for i := range v.Payloads {
			cmp := methodCall(&ast.Ident{Name: sBind[i]}, "eq", &ast.Ident{Name: oBind[i]})
			if i == 0 {
				eqExpr = cmp
			} else {
				eqExpr = &ast.Binary{Op: "&&", Left: eqExpr, Right: cmp}
			}
		}
		inner := &ast.Match{Tag: &ast.Ident{Name: "other"}, Arms: []*ast.MatchArm{
			{VariantName: v.Name, Bindings: oBind, Body: &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: eqExpr}}}},
			{IsWildcard: true, Body: &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: &ast.BoolLit{Value: false}}}}},
		}}
		arms = append(arms, &ast.MatchArm{VariantName: v.Name, Bindings: sBind, Body: &ast.Block{Stmts: []ast.Stmt{inner}}})
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.BoolLit{Value: false}},
	}}
	return &ast.FuncDecl{
		Name: "eq", Receiver: &ast.Param{Name: "self", Type: recv},
		Params: []ast.Param{{Name: "other", Type: recv}}, ReturnType: ast.BoolType{}, Body: body,
		VariantEq: variantEq,
	}
}

func synthEnumDisplay(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	for _, v := range ed.Variants {
		bind := make([]string, len(v.Payloads))
		for i := range v.Payloads {
			bind[i] = fmt.Sprintf("__p%d", i)
		}
		var expr ast.Expr = &ast.StringLit{Value: v.Name}
		if len(v.FieldNames) > 0 {
			add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
			add(&ast.StringLit{Value: " { "})
			for i, fn := range v.FieldNames {
				if i > 0 {
					add(&ast.StringLit{Value: ", "})
				}
				add(&ast.StringLit{Value: fn + ": "})
				add(methodCall(&ast.Ident{Name: bind[i]}, "to_string"))
			}
			add(&ast.StringLit{Value: " }"})
		} else if len(v.Payloads) > 0 {
			add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
			add(&ast.StringLit{Value: "("})
			for i := range v.Payloads {
				if i > 0 {
					add(&ast.StringLit{Value: ", "})
				}
				add(methodCall(&ast.Ident{Name: bind[i]}, "to_string"))
			}
			add(&ast.StringLit{Value: ")"})
		}
		arms = append(arms, &ast.MatchArm{VariantName: v.Name, Bindings: bind, Body: &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}}})
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.StringLit{Value: ""}},
	}}
	return &ast.FuncDecl{
		Name: "to_string", Receiver: &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.StringType{}, Body: body,
	}
}

func synthEnumDebug(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	for _, v := range ed.Variants {
		bind := make([]string, len(v.Payloads))
		for i := range v.Payloads {
			bind[i] = fmt.Sprintf("__p%d", i)
		}
		var expr ast.Expr = &ast.StringLit{Value: v.Name}
		if len(v.FieldNames) > 0 {
			add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
			add(&ast.StringLit{Value: " { "})
			for i, fn := range v.FieldNames {
				if i > 0 {
					add(&ast.StringLit{Value: ", "})
				}
				add(&ast.StringLit{Value: fn + ": "})
				add(methodCall(&ast.Ident{Name: bind[i]}, "to_debug"))
			}
			add(&ast.StringLit{Value: " }"})
		} else if len(v.Payloads) > 0 {
			add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
			add(&ast.StringLit{Value: "("})
			for i := range v.Payloads {
				if i > 0 {
					add(&ast.StringLit{Value: ", "})
				}
				add(methodCall(&ast.Ident{Name: bind[i]}, "to_debug"))
			}
			add(&ast.StringLit{Value: ")"})
		}
		arms = append(arms, &ast.MatchArm{VariantName: v.Name, Bindings: bind, Body: &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}}})
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.StringLit{Value: ""}},
	}}
	return &ast.FuncDecl{
		Name: "to_debug", Receiver: &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.StringType{}, Body: body,
	}
}

func synthEnumOrd(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	negOne := func() ast.Expr {
		return &ast.Binary{Op: "-", Left: &ast.NumberLit{Value: 0}, Right: &ast.NumberLit{Value: 1}}
	}
	retBlock := func(e ast.Expr) *ast.Block {
		return &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: e}}}
	}
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	for i, vi := range ed.Variants {
		sBind := make([]string, len(vi.Payloads))
		for k := range vi.Payloads {
			sBind[k] = fmt.Sprintf("__s%d", k)
		}
		innerArms := make([]*ast.MatchArm, 0, len(ed.Variants))
		for j, vj := range ed.Variants {
			oBind := make([]string, len(vj.Payloads))
			for k := range vj.Payloads {
				oBind[k] = fmt.Sprintf("__o%d", k)
			}
			var body *ast.Block
			if j < i {
				body = retBlock(&ast.NumberLit{Value: 1})
			} else if j > i {
				body = retBlock(negOne())
			} else {
				var stmts []ast.Stmt
				for k := range vi.Payloads {
					cn := fmt.Sprintf("__c%d", k)
					stmts = append(stmts, &ast.Var{
						Name: cn, Type: ast.NumberType{},
						Init: methodCall(&ast.Ident{Name: sBind[k]}, "cmp", &ast.Ident{Name: oBind[k]}),
					})
					stmts = append(stmts, &ast.If{
						Cond: &ast.Binary{Op: "!=", Left: &ast.Ident{Name: cn}, Right: &ast.NumberLit{Value: 0}},
						Then: retBlock(&ast.Ident{Name: cn}),
					})
				}
				stmts = append(stmts, &ast.Return{Value: &ast.NumberLit{Value: 0}})
				body = &ast.Block{Stmts: stmts}
			}
			innerArms = append(innerArms, &ast.MatchArm{VariantName: vj.Name, Bindings: oBind, Body: body})
		}
		inner := &ast.Match{Tag: &ast.Ident{Name: "other"}, Arms: innerArms}
		arms = append(arms, &ast.MatchArm{VariantName: vi.Name, Bindings: sBind, Body: &ast.Block{Stmts: []ast.Stmt{inner}}})
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.NumberLit{Value: 0}},
	}}
	return &ast.FuncDecl{
		Name: "cmp", Receiver: &ast.Param{Name: "self", Type: recv},
		Params: []ast.Param{{Name: "other", Type: recv}}, ReturnType: ast.NumberType{}, Body: body,
	}
}

func selfField(name string) ast.Expr {
	return &ast.FieldAccess{Target: &ast.Ident{Name: "self"}, Field: name}
}
func otherField(name string) ast.Expr {
	return &ast.FieldAccess{Target: &ast.Ident{Name: "other"}, Field: name}
}

func methodCall(recv ast.Expr, m string, args ...ast.Expr) ast.Expr {
	return &ast.Call{Callee: &ast.FieldAccess{Target: recv, Field: m}, Args: args}
}

func synthEq(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	var expr ast.Expr = &ast.BoolLit{Value: true}
	for i, f := range sd.Fields {
		cmp := methodCall(selfField(f.Name), "eq", otherField(f.Name))
		if i == 0 {
			expr = cmp
		} else {
			expr = &ast.Binary{Op: "&&", Left: expr, Right: cmp}
		}
	}
	return &ast.FuncDecl{
		Name:       "eq",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		Params:     []ast.Param{{Name: "other", Type: recv}},
		ReturnType: ast.BoolType{},
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}},
	}
}

func synthDisplay(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	var expr ast.Expr = &ast.StringLit{Value: demangle(sd.Name) + " {"}
	add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
	for i, f := range sd.Fields {
		sep := " "
		if i > 0 {
			sep = ", "
		}
		add(&ast.StringLit{Value: sep + f.Name + ": "})
		add(methodCall(selfField(f.Name), "to_string"))
	}
	if len(sd.Fields) == 0 {
		add(&ast.StringLit{Value: "}"})
	} else {
		add(&ast.StringLit{Value: " }"})
	}
	return &ast.FuncDecl{
		Name:       "to_string",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.StringType{},
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}},
	}
}

func synthDebug(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	var expr ast.Expr = &ast.StringLit{Value: demangle(sd.Name) + " {"}
	add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
	for i, f := range sd.Fields {
		sep := " "
		if i > 0 {
			sep = ", "
		}
		add(&ast.StringLit{Value: sep + f.Name + ": "})
		add(methodCall(selfField(f.Name), "to_debug"))
	}
	if len(sd.Fields) == 0 {
		add(&ast.StringLit{Value: "}"})
	} else {
		add(&ast.StringLit{Value: " }"})
	}
	return &ast.FuncDecl{
		Name:       "to_debug",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.StringType{},
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}},
	}
}

func synthOrd(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	var stmts []ast.Stmt
	for i, f := range sd.Fields {
		vn := fmt.Sprintf("__c%d", i)
		stmts = append(stmts, &ast.Var{
			Name: vn, Type: ast.NumberType{},
			Init: methodCall(selfField(f.Name), "cmp", otherField(f.Name)),
		})
		stmts = append(stmts, &ast.If{
			Cond: &ast.Binary{Op: "!=", Left: &ast.Ident{Name: vn}, Right: &ast.NumberLit{Value: 0}},
			Then: &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: &ast.Ident{Name: vn}}}},
		})
	}
	stmts = append(stmts, &ast.Return{Value: &ast.NumberLit{Value: 0}})
	return &ast.FuncDecl{
		Name:       "cmp",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		Params:     []ast.Param{{Name: "other", Type: recv}},
		ReturnType: ast.NumberType{},
		Body:       &ast.Block{Stmts: stmts},
	}
}

const (
	hashSeed = 17
	hashMul  = 31
)

func hashFold(stmts []ast.Stmt, e ast.Expr) []ast.Stmt {
	return append(stmts, &ast.ExprStmt{Expr: &ast.Assign{
		Target: &ast.Ident{Name: "__h"},
		Value: &ast.Binary{
			Op:    "+",
			Left:  &ast.Binary{Op: "*", Left: &ast.Ident{Name: "__h"}, Right: &ast.NumberLit{Value: hashMul}},
			Right: methodCall(e, "hash"),
		},
	}})
}

func synthHash(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	stmts := []ast.Stmt{
		&ast.Var{Name: "__h", Type: ast.NumberType{}, Init: &ast.NumberLit{Value: hashSeed}},
	}
	for _, f := range sd.Fields {
		stmts = hashFold(stmts, selfField(f.Name))
	}
	stmts = append(stmts, &ast.Return{Value: &ast.Ident{Name: "__h"}})
	return &ast.FuncDecl{
		Name:       "hash",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.NumberType{},
		Body:       &ast.Block{Stmts: stmts},
	}
}

func synthEnumHash(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	for i, v := range ed.Variants {
		bind := make([]string, len(v.Payloads))
		for k := range v.Payloads {
			bind[k] = fmt.Sprintf("__p%d", k)
		}
		stmts := []ast.Stmt{
			&ast.Var{Name: "__h", Type: ast.NumberType{}, Init: &ast.NumberLit{Value: int64(hashSeed + i)}},
		}
		for k := range v.Payloads {
			stmts = hashFold(stmts, &ast.Ident{Name: bind[k]})
		}
		stmts = append(stmts, &ast.Return{Value: &ast.Ident{Name: "__h"}})
		arms = append(arms, &ast.MatchArm{VariantName: v.Name, Bindings: bind, Body: &ast.Block{Stmts: stmts}})
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.NumberLit{Value: 0}},
	}}
	return &ast.FuncDecl{
		Name: "hash", Receiver: &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.NumberType{}, Body: body,
	}
}

// hashSeededFold makes the hash of one part the seed of the next part.
func hashSeededFold(stmts []ast.Stmt, e ast.Expr) []ast.Stmt {
	return append(stmts, &ast.ExprStmt{Expr: &ast.Assign{
		Target: &ast.Ident{Name: "__h"},
		Value:  methodCall(e, "hash_seeded", &ast.Ident{Name: "__h"}),
	}})
}

func hashSeededDecl(recv ast.Type, body *ast.Block) *ast.FuncDecl {
	return &ast.FuncDecl{
		Name:       "hash_seeded",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		Params:     []ast.Param{{Name: "seed", Type: ast.NumberType{}}},
		ReturnType: ast.NumberType{},
		Body:       body,
	}
}

func synthHashSeeded(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	stmts := []ast.Stmt{
		&ast.Var{Name: "__h", Type: ast.NumberType{}, Init: &ast.Ident{Name: "seed"}},
	}
	for _, f := range sd.Fields {
		stmts = hashSeededFold(stmts, selfField(f.Name))
	}
	stmts = append(stmts, &ast.Return{Value: &ast.Ident{Name: "__h"}})
	return hashSeededDecl(recv, &ast.Block{Stmts: stmts})
}

func synthEnumHashSeeded(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	for i, v := range ed.Variants {
		bind := make([]string, len(v.Payloads))
		for k := range v.Payloads {
			bind[k] = fmt.Sprintf("__p%d", k)
		}
		// The index of the variant is the first part.
		stmts := []ast.Stmt{
			&ast.Var{Name: "__v", Type: ast.NumberType{}, Init: &ast.NumberLit{Value: int64(i)}},
			&ast.Var{Name: "__h", Type: ast.NumberType{}, Init: methodCall(&ast.Ident{Name: "__v"}, "hash_seeded", &ast.Ident{Name: "seed"})},
		}
		for k := range v.Payloads {
			stmts = hashSeededFold(stmts, &ast.Ident{Name: bind[k]})
		}
		stmts = append(stmts, &ast.Return{Value: &ast.Ident{Name: "__h"}})
		arms = append(arms, &ast.MatchArm{VariantName: v.Name, Bindings: bind, Body: &ast.Block{Stmts: stmts}})
	}
	return hashSeededDecl(recv, &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.Ident{Name: "seed"}},
	}})
}

func defaultDeriveExpr(t ast.Type) (ast.Expr, bool) {
	if _, structural := cmpParts(t); structural {
		return nil, false
	}
	switch ft := t.(type) {
	case ast.NumberType:
		return &ast.NumberLit{}, true
	case ast.FloatType:
		return &ast.FloatLit{}, true
	case ast.BoolType:
		return &ast.BoolLit{Value: false}, true
	case ast.StringType:
		return &ast.StringLit{Value: ""}, true
	case ast.VoidType:
		return &ast.UnitLit{}, true
	case ast.StructType:
		return defaultAssocCall(ft.Name), true
	case ast.EnumType:
		return defaultAssocCall(ft.Name), true
	case ast.ParamType:
		return defaultAssocCall(ft.Name), true
	}
	return nil, false
}

func defaultAssocCall(typeName string) ast.Expr {
	return &ast.Call{Callee: &ast.FieldAccess{Target: &ast.Ident{Name: typeName}, Field: "default"}}
}

func synthDefault(sd *ast.StructDecl, recv ast.StructType) (*ast.FuncDecl, string, ast.Type) {
	fields := make([]ast.FieldInit, 0, len(sd.Fields))
	for _, f := range sd.Fields {
		dv, ok := defaultDeriveExpr(f.Type)
		if !ok {
			return nil, f.Name, f.Type
		}
		fields = append(fields, ast.FieldInit{Name: f.Name, Value: dv})
	}
	lit := &ast.StructLit{TypeName: recv.Name, Fields: fields, TypeArgs: recv.Args}
	return &ast.FuncDecl{
		Name:       "default",
		AssocType:  recv.Name,
		ReturnType: recv,
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: lit}}},
	}, "", nil
}

func synthEnumDefault(ed *ast.EnumDecl, recv ast.EnumType) (*ast.FuncDecl, ast.Type) {
	if len(ed.Variants) == 0 {
		return nil, nil
	}
	v0 := ed.Variants[0]
	var value ast.Expr
	if len(v0.Payloads) == 0 {
		value = &ast.Ident{Name: v0.Name, EnumName: recv.Name}
	} else {
		args := make([]ast.Expr, len(v0.Payloads))
		for i, pt := range v0.Payloads {
			dv, ok := defaultDeriveExpr(pt)
			if !ok {
				return nil, pt
			}
			args[i] = dv
		}
		value = &ast.Call{Callee: &ast.Ident{Name: v0.Name, EnumName: recv.Name}, Args: args}
	}
	return &ast.FuncDecl{
		Name:       "default",
		AssocType:  recv.Name,
		ReturnType: recv,
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: value}}},
	}, nil
}

func synthJson(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	var expr ast.Expr = &ast.StringLit{Value: "{"}
	add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
	for i, f := range sd.Fields {
		sep := ""
		if i > 0 {
			sep = ","
		}
		add(&ast.StringLit{Value: sep + "\"" + f.Name + "\":"})
		add(methodCall(selfField(f.Name), "to_json"))
	}
	add(&ast.StringLit{Value: "}"})
	return &ast.FuncDecl{
		Name:       "to_json",
		Receiver:   &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.StringType{},
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}},
	}
}

func synthFromJsonValue(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	jcall, variant, ret := fjCall, fjVariant, fjReturn
	fis := make([]ast.FieldInit, len(sd.Fields))
	for i, f := range sd.Fields {
		fis[i] = ast.FieldInit{Name: f.Name, Value: &ast.Ident{Name: "__fj_" + f.Name}}
	}
	body := ret(variant("Ok", &ast.StructLit{TypeName: recv.Name, Fields: fis, TypeArgs: recv.Args}))
	for i := len(sd.Fields) - 1; i >= 0; i-- {
		f := sd.Fields[i]
		value := "__fj_v_" + f.Name
		errBind := "__fj_e_" + f.Name
		getter := "from_json_field"
		if container, _ := fromJsonContainer(f.Type); container == "option" {
			getter = "from_json_optional_field"
		}
		decode := fromJsonDecode(f.Type, value)
		inner := &ast.Match{
			Tag: decode,
			Arms: []*ast.MatchArm{
				{VariantName: "Ok", Bindings: []string{"__fj_" + f.Name}, Body: body},
				{VariantName: "Err", Bindings: []string{errBind}, Body: ret(variant("Err",
					jcall("from_json_at", &ast.StringLit{Value: f.Name}, &ast.Ident{Name: errBind})))},
			},
		}
		outer := &ast.Match{
			Tag: jcall(getter, &ast.Ident{Name: "v"}, &ast.StringLit{Value: f.Name}),
			Arms: []*ast.MatchArm{
				{VariantName: "Ok", Bindings: []string{value}, Body: &ast.Block{Stmts: []ast.Stmt{inner}}},
				{VariantName: "Err", Bindings: []string{errBind}, Body: ret(variant("Err", &ast.Ident{Name: errBind}))},
			},
		}
		body = &ast.Block{Stmts: []ast.Stmt{outer}}
	}
	return &ast.FuncDecl{
		Name:       "from_json_value",
		AssocType:  recv.Name,
		Params:     []ast.Param{{Name: "v", Type: ast.EnumType{Name: "json__JsonValue"}}},
		ReturnType: ast.EnumType{Name: "Result", Args: []ast.Type{recv, ast.StructType{Name: "json__JsonError"}}},
		Body:       body,
	}
}

func (c *checker) fromJsonDeriveTypes(prog *ast.Program, p ast.Position, dn, name string, labels []string, types []ast.Type) ([]ast.Type, bool) {
	if !hasStdJson(prog) {
		c.errfCode(p, "E021", "cannot @derive(%s): the decoder is std/json's; import \"std/json\"", demangle(dn))
		return nil, false
	}
	elems, bad, ok := fromJsonFieldTypes(types)
	if !ok {
		c.errfCode(p, "E021", "cannot @derive(%s) for %s: %s has type %s; FromJson decodes a field of a FromJson type, an array of one or an Option of one", demangle(dn), demangle(name), labels[bad], types[bad])
		return nil, false
	}
	return elems, true
}

func synthEnumFromJsonValue(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	var stmts []ast.Stmt
	for _, v := range ed.Variants {
		stmts = append(stmts, &ast.If{
			Cond: &ast.Binary{Op: "==", Left: &ast.Ident{Name: "__fj_tag"}, Right: &ast.StringLit{Value: v.Name}},
			Then: enumFromJsonVariant(v, recv),
		})
	}
	stmts = append(stmts, fjReturn(fjVariant("Err", fjCall("from_json_unknown_variant", &ast.Ident{Name: "__fj_tag"}))))
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{
			Tag: fjCall("from_json_variant", &ast.Ident{Name: "v"}),
			Arms: []*ast.MatchArm{
				{VariantName: "Ok", Bindings: []string{"__fj_tag"}, Body: &ast.Block{Stmts: stmts}},
				{VariantName: "Err", Bindings: []string{"__fj_e"}, Body: fjReturn(fjVariant("Err", &ast.Ident{Name: "__fj_e"}))},
			},
		},
		&ast.Return{Value: fjVariant("Err", fjCall("error", &ast.StringLit{Value: ""}))},
	}}
	return &ast.FuncDecl{
		Name:       "from_json_value",
		AssocType:  recv.Name,
		Params:     []ast.Param{{Name: "v", Type: ast.EnumType{Name: "json__JsonValue"}}},
		ReturnType: ast.EnumType{Name: "Result", Args: []ast.Type{recv, ast.StructType{Name: "json__JsonError"}}},
		Body:       body,
	}
}

func enumFromJsonVariant(v ast.EnumVariant, recv ast.EnumType) *ast.Block {
	n := len(v.Payloads)
	args := make([]ast.Expr, n)
	for k := range v.Payloads {
		args[k] = &ast.Ident{Name: fmt.Sprintf("__fj_%s_%d", v.Name, k)}
	}
	var value ast.Expr = &ast.Ident{Name: v.Name}
	if n > 0 {
		value = &ast.Call{Callee: &ast.Ident{Name: v.Name}, Args: args}
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Var{Name: "__fj_r", Type: recv, Init: value, WasAnnotated: true},
		&ast.Return{Value: fjVariant("Ok", &ast.Ident{Name: "__fj_r"})},
	}}
	for k := n - 1; k >= 0; k-- {
		body = enumFromJsonPayload(v, k, body)
	}
	return body
}

func enumFromJsonPayload(v ast.EnumVariant, k int, body *ast.Block) *ast.Block {
	n := len(v.Payloads)
	pt := v.Payloads[k]
	value := fmt.Sprintf("__fj_v_%s_%d", v.Name, k)
	errBind := fmt.Sprintf("__fj_e_%s_%d", v.Name, k)
	container, _ := fromJsonContainer(pt)
	payload := fjCall("from_json_payload", &ast.Ident{Name: "v"})
	var get ast.Expr
	var why ast.Expr = &ast.Ident{Name: errBind}
	switch {
	case len(v.FieldNames) > 0:
		getter := "from_json_field"
		if container == "option" {
			getter = "from_json_optional_field"
		}
		get = fjCall(getter, payload, &ast.StringLit{Value: v.FieldNames[k]})
		why = fjCall("from_json_at", &ast.StringLit{Value: v.FieldNames[k]}, why)
	default:
		getter := "from_json_item"
		if container == "option" {
			getter = "from_json_optional_item"
		}
		get = fjCall(getter, payload, &ast.NumberLit{Value: int64(k)}, &ast.NumberLit{Value: int64(n)})
		if n > 1 {
			why = fjCall("from_json_index", &ast.NumberLit{Value: int64(k)}, why)
		}
	}
	inVariant := func(e ast.Expr) *ast.Block {
		return fjReturn(fjVariant("Err", fjCall("from_json_in", &ast.StringLit{Value: v.Name}, e)))
	}
	inner := &ast.Match{
		Tag: fromJsonDecode(pt, value),
		Arms: []*ast.MatchArm{
			{VariantName: "Ok", Bindings: []string{fmt.Sprintf("__fj_%s_%d", v.Name, k)}, Body: body},
			{VariantName: "Err", Bindings: []string{errBind}, Body: inVariant(why)},
		},
	}
	return &ast.Block{Stmts: []ast.Stmt{&ast.Match{
		Tag: get,
		Arms: []*ast.MatchArm{
			{VariantName: "Ok", Bindings: []string{value}, Body: &ast.Block{Stmts: []ast.Stmt{inner}}},
			{VariantName: "Err", Bindings: []string{errBind}, Body: inVariant(&ast.Ident{Name: errBind})},
		},
	}}}
}

func fjCall(fn string, args ...ast.Expr) ast.Expr {
	return &ast.Call{Callee: &ast.Ident{Name: "json__" + fn}, Args: args}
}

func fjVariant(name string, arg ast.Expr) ast.Expr {
	return &ast.Call{Callee: &ast.Ident{Name: name}, Args: []ast.Expr{arg}}
}

func fjReturn(e ast.Expr) *ast.Block {
	return &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: e}}}
}

func fromJsonDecode(t ast.Type, value string) ast.Expr {
	arg := []ast.Expr{&ast.Ident{Name: value}}
	switch container, _ := fromJsonContainer(t); container {
	case "array":
		return &ast.Call{Callee: &ast.Ident{Name: "json__from_json_array"}, Args: arg,
			TypeArgs: []ast.Type{fromJsonElem(t)}, TypeArgsWritten: true}
	case "option":
		return &ast.Call{Callee: &ast.Ident{Name: "json__from_json_option"}, Args: arg,
			TypeArgs: []ast.Type{fromJsonElem(t)}, TypeArgsWritten: true}
	}
	return &ast.Call{Callee: &ast.FieldAccess{Target: &ast.Ident{Name: fromJsonTypeName(t)}, Field: "from_json_value"}, Args: arg}
}

func fromJsonTypeName(t ast.Type) string {
	if tn, ok := ast.ReceiverTypeName(t); ok {
		return tn
	}
	if pt, ok := t.(ast.ParamType); ok {
		return pt.Name
	}
	return fmt.Sprint(t)
}

func synthFromJsonText(name string, recv ast.Type) *ast.FuncDecl {
	call := &ast.Call{Callee: &ast.Ident{Name: "json__decode"}, Args: []ast.Expr{&ast.Ident{Name: "s"}},
		TypeArgs: []ast.Type{recv}, TypeArgsWritten: true}
	return &ast.FuncDecl{
		Name:       "from_json",
		AssocType:  name,
		Params:     []ast.Param{{Name: "s", Type: ast.StringType{}}},
		ReturnType: ast.EnumType{Name: "Result", Args: []ast.Type{recv, ast.StructType{Name: "json__JsonError"}}},
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: call}}},
	}
}

func synthEnumJson(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	arms := make([]*ast.MatchArm, 0, len(ed.Variants))
	for _, v := range ed.Variants {
		bind := make([]string, len(v.Payloads))
		for k := range v.Payloads {
			bind[k] = fmt.Sprintf("__p%d", k)
		}
		var expr ast.Expr
		add := func(e ast.Expr) { expr = &ast.Binary{Op: "+", Left: expr, Right: e} }
		if len(v.FieldNames) > 0 {
			expr = &ast.StringLit{Value: "{\"" + v.Name + "\":{"}
			for k, fn := range v.FieldNames {
				if k > 0 {
					add(&ast.StringLit{Value: ","})
				}
				add(&ast.StringLit{Value: "\"" + fn + "\":"})
				add(methodCall(&ast.Ident{Name: bind[k]}, "to_json"))
			}
			add(&ast.StringLit{Value: "}}"})
		} else {
			switch len(v.Payloads) {
			case 0:
				expr = &ast.StringLit{Value: "\"" + v.Name + "\""}
			case 1:
				expr = &ast.StringLit{Value: "{\"" + v.Name + "\":"}
				add(methodCall(&ast.Ident{Name: bind[0]}, "to_json"))
				add(&ast.StringLit{Value: "}"})
			default:
				expr = &ast.StringLit{Value: "{\"" + v.Name + "\":["}
				for k := range v.Payloads {
					if k > 0 {
						add(&ast.StringLit{Value: ","})
					}
					add(methodCall(&ast.Ident{Name: bind[k]}, "to_json"))
				}
				add(&ast.StringLit{Value: "]}"})
			}
		}
		arms = append(arms, &ast.MatchArm{VariantName: v.Name, Bindings: bind, Body: &ast.Block{Stmts: []ast.Stmt{&ast.Return{Value: expr}}}})
	}
	body := &ast.Block{Stmts: []ast.Stmt{
		&ast.Match{Tag: &ast.Ident{Name: "self"}, Arms: arms},
		&ast.Return{Value: &ast.StringLit{Value: ""}},
	}}
	return &ast.FuncDecl{
		Name: "to_json", Receiver: &ast.Param{Name: "self", Type: recv},
		ReturnType: ast.StringType{}, Body: body,
	}
}

// funcDisplayName gives the name that the source wrote for fn: a method has
// its simple name, not the mangled one.
func (c *checker) funcDisplayName(fn *ast.FuncDecl) string {
	if fn.MethodSimpleName != "" {
		return fn.MethodSimpleName
	}
	return fn.Name
}

func demangle(s string) string {
	if rest, ok := strings.CutPrefix(s, ast.EntryShadowPrefix); ok {
		return rest
	}
	if len(s) < 2 {
		return s
	}
	if cut := strings.Index(s[1:], "__"); cut >= 0 {
		cut++
		return s[:cut] + "." + s[cut+2:]
	}
	return s
}

func (c *checker) checkOpaqueAccess(sd *ast.StructDecl, pos ast.Position, what string) {
	if c.opaqueElsewhere(sd) {
		c.errfCode(pos, "E021", "cannot %s opaque type %s outside the module that defines it", what, demangle(sd.Name))
	}
}

// opaqueElsewhere reports whether sd is opaque and the current body is outside
// the module that declares it.
func (c *checker) opaqueElsewhere(sd *ast.StructDecl) bool {
	if sd == nil || !sd.Opaque || sd.SourceModule == "" {
		return false
	}
	cur := ""
	if c.current != nil {
		cur = c.current.BodyModule()
	}
	return cur != sd.SourceModule
}

func containsString(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func (c *checker) rewriteAssocConstReads(prog *ast.Program) {
	for _, fn := range prog.Funcs {
		if fn.Body == nil {
			continue
		}
		tps := map[string]bool{}
		for _, tp := range fn.TypeParams {
			tps[tp] = true
		}
		w := ast.ScopeWalker{}
		w.Visit = func(slot *ast.Expr, w *ast.ScopeWalker) bool {
			if call, ok := (*slot).(*ast.Call); ok {
				if fa, ok := call.Callee.(*ast.FieldAccess); ok {
					w.WalkExpr(&fa.Target)
					for i := range call.Args {
						w.WalkExpr(&call.Args[i])
					}
					return false
				}
				return true
			}
			fa, ok := (*slot).(*ast.FieldAccess)
			if !ok {
				return true
			}
			tid, ok := fa.Target.(*ast.Ident)
			if !ok || w.IsBound(tid.Name) || !c.assocConstBase(tid.Name, fa.Field, tps, fn.MethodRecv != "") {
				return true
			}
			*slot = &ast.Call{P: fa.P, Callee: fa, AssocConst: true}
			return false
		}
		w.WalkFunc(fn)
	}
}

func (c *checker) assocConstBase(name, field string, tps map[string]bool, inMethod bool) bool {
	if name == "Self" {
		return inMethod
	}
	if tps[name] || ast.IsPrimitiveTypeName(name) {
		return true
	}
	if _, ok := c.info.Structs[name]; ok {
		return true
	}
	if c.info.Enums[name] != nil {
		got, _, found := c.resolveMethod(name, field, nil)
		return found && strings.HasPrefix(got, "__assoc_")
	}
	return false
}

func (c *checker) assocConstReadOK(n *ast.Call, base, field string, isConst bool) bool {
	if n.AssocConst == isConst {
		return true
	}
	if n.AssocConst {
		c.errfCode(n.P, "E043", "%s.%s is an associated function, not a constant; call it as %s.%s(...)", demangle(base), field, demangle(base), field)
	} else {
		c.errfCode(n.P, "E043", "%s.%s is an associated constant; read it as %s.%s without an argument list", demangle(base), field, demangle(base), field)
	}
	return false
}

func (c *checker) resolveTraitMethodForParam(paramName, field string) (ast.TraitMethod, string, bool) {
	decl := c.typeParamDecl(paramName)
	if decl == nil {
		return ast.TraitMethod{}, "", false
	}
	return c.traitMethodIn(c.expandTraitRequirements(decl.Bounds[paramName], decl.BoundArgs[paramName], ast.ParamType{Name: paramName}), field)
}

// paramMethodOwners lists each trait in the bounds of paramName, supertraits
// included, that declares a method named field.
func (c *checker) paramMethodOwners(paramName, field string) []string {
	decl := c.typeParamDecl(paramName)
	if decl == nil {
		return nil
	}
	var owners []string
	for _, requirement := range c.expandTraitRequirements(decl.Bounds[paramName], decl.BoundArgs[paramName], ast.ParamType{Name: paramName}) {
		td, ok := c.info.Traits[requirement.name]
		if !ok || slices.Contains(owners, requirement.name) {
			continue
		}
		if slices.ContainsFunc(td.Methods, func(m ast.TraitMethod) bool { return m.Name == field }) {
			owners = append(owners, requirement.name)
		}
	}
	return owners
}

// traitList writes "trait A and trait B", or "trait A, trait B and trait C".
func traitList(traits []string) string {
	parts := make([]string, len(traits))
	for i, t := range traits {
		parts[i] = "trait " + demangle(t)
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// traitMethodIn finds field among the methods that requirements provide.
func (c *checker) traitMethodIn(requirements []traitRequirement, field string) (ast.TraitMethod, string, bool) {
	for _, requirement := range requirements {
		traitName := requirement.name
		args := requirement.args
		td, ok := c.info.Traits[traitName]
		if !ok {
			continue
		}
		for _, m := range td.Methods {
			if m.Name == field {
				if len(args) > 0 && len(td.TypeParams) == len(args) {
					sub := make(map[string]ast.Type, len(args))
					for i, tp := range td.TypeParams {
						sub[tp] = args[i]
					}
					m = substTraitMethodTypeParams(m, sub)
				}
				return m, traitName, true
			}
		}
	}
	return ast.TraitMethod{}, "", false
}

func substTraitMethodTypeParams(m ast.TraitMethod, sub map[string]ast.Type) ast.TraitMethod {
	out := m
	out.Params = make([]ast.Param, len(m.Params))
	for i, p := range m.Params {
		p.Type = substByName(p.Type, sub)
		out.Params[i] = p
	}
	out.Result = substByName(m.Result, sub)
	return out
}

type traitRequirement struct {
	name string
	args []ast.Type
}

// expandTraitRequirements substitutes arguments along each supertrait edge.
func (c *checker) expandTraitRequirements(names []string, args [][]ast.Type, self ast.Type) []traitRequirement {
	var out []traitRequirement
	seen := map[string]bool{}
	var visit func(string, []ast.Type, map[string]bool)
	visit = func(name string, values []ast.Type, path map[string]bool) {
		key := name + traitArgsStr(values)
		if path[name] || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, traitRequirement{name, values})
		td := c.info.Traits[name]
		if td == nil {
			return
		}
		next := make(map[string]bool, len(path)+1)
		for name := range path {
			next[name] = true
		}
		next[name] = true
		sub := map[string]ast.Type{}
		for i, param := range td.TypeParams {
			if i < len(values) {
				sub[param] = values[i]
			}
		}
		for i, parent := range td.Supertraits {
			var parentArgs []ast.Type
			if i < len(td.SupertraitArgs) {
				for _, arg := range td.SupertraitArgs[i] {
					parentArgs = append(parentArgs, ast.SubstSelf(substByName(arg, sub), self))
				}
			}
			visit(parent, parentArgs, next)
		}
	}
	for i, name := range names {
		var values []ast.Type
		if i < len(args) {
			values = args[i]
		}
		visit(name, values, nil)
	}
	return out
}

func (c *checker) collectTraitSupers(name string, seen map[string]bool, acc *[]string) {
	if seen[name] {
		return
	}
	seen[name] = true
	*acc = append(*acc, name)
	if td, ok := c.info.Traits[name]; ok {
		for _, sup := range td.Supertraits {
			c.collectTraitSupers(sup, seen, acc)
		}
	}
}

func (c *checker) traitInItsOwnSupers(name string) bool {
	seen := map[string]bool{}
	var stack []string
	if td, ok := c.info.Traits[name]; ok {
		stack = append(stack, td.Supertraits...)
	}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur == name {
			return true
		}
		if seen[cur] {
			continue
		}
		seen[cur] = true
		if td, ok := c.info.Traits[cur]; ok {
			stack = append(stack, td.Supertraits...)
		}
	}
	return false
}

func (c *checker) expandTraits(traits []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range traits {
		c.collectTraitSupers(t, seen, &out)
	}
	return out
}

func (c *checker) methodVisibleHere(mangled string) bool {
	if c.current == nil {
		return true
	}
	from := c.current.BodyModule()
	if viewers, ok := c.methodViewers[mangled]; ok && !viewers[from] {
		return false
	}
	return c.moduleSees(from, c.info.MethodSources[mangled])
}

func (c *checker) methodImplementsTrait(typeName, methodName string) bool {
	for traitName, td := range c.info.Traits {
		if !c.info.Impls[traitName][typeName] {
			continue
		}
		for _, m := range td.Methods {
			if m.Name == methodName {
				return true
			}
		}
	}
	return false
}

func displayDispatchTypeName(t ast.Type) string {
	tn, _ := ast.ReceiverTypeName(t)
	return tn
}

func (c *checker) typeImplementsDisplay(t ast.Type) bool {
	switch x := t.(type) {
	case ast.ParamType:
		_, _, found := c.resolveTraitMethodForParam(x.Name, "to_string")
		return found
	case ast.DynTraitType:
		for _, tr := range x.Traits {
			td, ok := c.info.Traits[tr]
			if !ok {
				continue
			}
			for _, m := range td.Methods {
				if m.Name == "to_string" {
					return true
				}
			}
		}
		return false
	}
	tn := displayDispatchTypeName(t)
	if tn == "" {
		return false
	}
	if _, builtin := builtinScalarMethod(tn, "to_string"); builtin {
		return true
	}
	return c.implementsNamed(t, "Display")
}

// scalarToStringReceivers holds each scalar type with a builtin `to_string`.
var scalarToStringReceivers = map[string]ast.Type{
	"i32": ast.NumberType{}, "i64": ast.NumberType{Width: 64, Signed: true},
	"u8": ast.NumberType{Width: 8}, "u32": ast.NumberType{Width: 32}, "u64": ast.NumberType{Width: 64},
	"usize": ast.NumberType{Width: ast.WidthPtr}, "f32": ast.FloatType{Width: 32}, "f64": ast.FloatType{Width: 64},
	"bool": ast.BoolType{}, "char": ast.CharType{}, "string": ast.StringType{},
}

// displayOwners maps a type to the type whose `to_string` shows it, as
// display_owner in compiler/typeinfo.fern does.
var displayOwners = map[string]string{"u16": "u32", "i16": "i32"}

func builtinScalarMethod(typeName, name string) (string, bool) {
	if name != "to_string" {
		return "", false
	}
	if owner, ok := displayOwners[typeName]; ok {
		typeName = owner
	}
	if _, ok := scalarToStringReceivers[typeName]; !ok {
		return "", false
	}
	if typeName == "bool" {
		return "__method_bool_to_string", true
	}
	return "__primitive_" + typeName + "_to_string", true
}

func isScalarBuiltinMethod(mangled string) bool {
	if mangled == "__method_bool_to_string" {
		return true
	}
	name := strings.TrimSuffix(strings.TrimPrefix(mangled, "__primitive_"), "_to_string")
	method, ok := builtinScalarMethod(name, "to_string")
	return ok && method == mangled
}

// IsPrimitiveDisplayMethod lets the oracle replace a builtin with its source body.
func IsPrimitiveDisplayMethod(name string) bool { return isScalarBuiltinMethod(name) }

type checker struct {
	// typed holds the type of each operand of the node that checkAround checks.
	typed map[ast.Expr]ast.Type
	// failedExprs holds each expression that has no type because its check
	// reported an error, or because a part of it failed or reads a poisoned
	// name. failures counts each time an expression fails.
	failedExprs map[ast.Expr]bool
	// refusedPayloads holds each argument of a variant call that has the E036
	// of its payload. It gives no type argument to the call.
	refusedPayloads map[ast.Expr]bool
	// orphanDefaults holds each default method that an orphan impl takes from
	// its trait. The impl has its E021, so the body is not checked.
	orphanDefaults map[*ast.FuncDecl]bool

	// failedReturns holds each function without a return type that returns a
	// value of failedExprs.
	failedReturns map[*ast.FuncDecl]bool
	failures      int
	entryModule   string
	// Retain source types until contextual settlement selects conversions.
	// Apply the casts after checking so every consumer sees the same AST.
	numericTypes map[ast.Expr]ast.Type
	numericCasts map[ast.Expr]*ast.CastExpr
	// givenCalls holds each call that takes the type arguments of its destination.
	givenCalls map[*ast.Call]bool
	// armRewrites replaces a branch of a value if or match.
	armRewrites map[ast.Expr]ast.Expr
	// branchValue is true when settleNumeric settles a branch of a value if
	// or match. The integer literal locals in its parts read as floats.
	branchValue bool
	// branchJoin is the type that the branches give the part that
	// settleNumeric settles as a branch, or nil. A part that the branches
	// do not make a float is not a branch.
	branchJoin ast.Type
	// floatArms holds each part that settleArm settled as a branch of a
	// float join. Its integer literal parts become floats.
	floatArms map[ast.Expr]bool
	// armLocals holds the integer literal local that gives a call or a read in
	// such a branch its type.
	armLocals map[ast.Expr]*litLocal
	// keptInts holds each value that reads an integer literal local and that
	// a float place did not make a float. It does not join a float branch.
	keptInts map[ast.Expr]bool
	// armJoins is the type that the branches of a value if or match agree on.
	armJoins map[ast.Expr]ast.Type
	// overLimit holds each call, tuple, array literal and struct literal that has an E106, or that holds one.
	overLimit      map[ast.Expr]bool
	noRCIdentTypes map[*ast.Ident]ast.Type
	// noRCWordStructs holds the name of each struct that is one integer.
	noRCWordStructs map[string]bool
	// litTypes holds the type each struct literal checked to.
	litTypes map[*ast.StructLit]ast.Type
	// ownLitTypes holds the type of each generic struct literal with no destination.
	ownLitTypes map[*ast.StructLit]ast.Type
	// variantLitFields holds the declared field names of the constructor call
	// that checks a variant literal.
	variantLitFields map[*ast.Call][]string
	callee           ast.Expr
	funcSources      map[string]string
	// publicFreeFuncs lists the public free functions under the name their
	// module declares, so a method call can name a function of that name.
	publicFreeFuncs map[string][]publicFreeFunc
	// methodViewers holds the modules that may call each method declared
	// without `pub`.
	methodViewers map[string]map[string]bool
	consts        map[string]*ast.ConstDecl
	constNames    []string
	constTypes    map[string]ast.Type
	constBusy     map[string]bool
	traitNames    map[string]bool
	info          *Info
	errors        []error
	intrinsicSigs map[*ast.FuncType]IntrinsicKind
	seenDiags     map[diagKey]bool
	// implKeys has the key of each impl that keyLaterImpls gave one, and
	// laterImpls has each such key that the impl loop has seen for a type.
	implKeys     map[*ast.ImplDecl]string
	laterImpls   map[string]bool
	seededParams map[string]bool
	// writtenParams holds the type parameters that unifyType keeps at the type
	// that the source gives them, also when it names a generic type bare.
	writtenParams map[string]bool
	wideLits      []wideLit
	wideSeen      map[*ast.NumberLit]bool
	negatedLits   map[*ast.NumberLit]bool
	litLocals     []*litLocal
	litLocalOf    map[*ast.Var]*litLocal
	// litRecvCalls maps a method call on an open literal receiver to the
	// numeric arguments that wait for the method of the settled width.
	litRecvCalls map[*ast.Call][]int
	// litCalls holds the literal group that a call of a lambda with an open
	// literal result reads.
	litCalls         map[*ast.Call]*litLocal
	litLambdaResults map[*ast.FuncType]*litLocal
	// litFuncValues holds the literal group of the result of a lambda value:
	// the lambda, or a name that holds it.
	litFuncValues map[ast.Expr]*litLocal
	// lambdaPlaces holds the result type that its place gives each lambda
	// argument with no written result type.
	lambdaPlaces map[*ast.Lambda]ast.Type
	// callPlaces holds the type that the place of such a lambda gives each
	// call in its result.
	callPlaces map[*ast.Call]ast.Type
	// litFuncArgs holds the arguments at parameters of function type.
	litFuncArgs map[ast.Expr]bool
	// litFuncKeep holds the lambda values whose open literal result a let,
	// a call or an argument follows. Any other use settles the result.
	litFuncKeep map[ast.Expr]bool
	// litFuncFollowed holds the arguments whose open literal result a type
	// argument follows.
	litFuncFollowed map[ast.Expr]bool
	// litFollowCalls holds the generic calls whose type argument follows
	// the first open literal argument that settles.
	litFollowCalls map[*ast.Call]bool
	// litFollowLeaders holds, for each type parameter index of such a call,
	// the literal group that the type argument follows.
	litFollowLeaders map[*ast.Call]map[int]*litLocal
	litArraySteps    map[*ast.Call]litArrayStep
	// openSteps holds the append and with calls that a read takes an element of.
	openSteps      map[*ast.Call]bool
	litIdents      map[*ast.Ident]*litLocal
	litFloatIdents map[*ast.Ident]*litLocal
	litFloatFields map[*ast.FieldAccess]*litLocal
	litCompositeOf map[*ast.Var][]*litLocal
	litNestedOf    map[*ast.Var][]*litLocal
	litFields      map[*ast.FieldAccess]*litLocal
	settledReads   map[ast.Expr]ast.Type
	// readParts holds the results of litReadParts for the scan that runs now.
	readParts         map[ast.Expr][]ast.Expr
	litCompositeReads map[*ast.Ident]*ast.Var
	openEnumLocals    map[*ast.Var]*scope
	openCallLet       *ast.Call
	// openArgDepth counts the arguments being checked whose generic parameter
	// is not yet bound. A hint there can still get its type from that call.
	openArgDepth int
	// intArgCalls holds each call that is the argument of an integer parameter.
	intArgCalls   map[*ast.Call]bool
	openStructLet *ast.StructLit
	// openArgLit is the struct literal argument of a generic call at a bare
	// type parameter. Another argument can give the element type of an
	// array literal with no element in its fields.
	openArgLit       *ast.StructLit
	pendingOpenCall  *openCall
	openGenericCalls map[*ast.Var]*openCall
	// onLitSettled runs when each literal local of the function has its type.
	onLitSettled []func()
	// joinCalls holds the calls that a value of a join can leave open, and
	// the open call of each one that does.
	joinCalls map[*ast.Call]*openCall
	// joinChains holds each value of a join that is an open chain.
	joinChains map[*ast.Call]openChain
	joinLocals map[*ast.Ident]bool
	// typedJoinLocals holds the open call locals that a join puts beside a
	// typed value. The default of a literal part of that value settles them.
	typedJoinLocals map[*ast.Var]bool
	// typedJoinCalls holds each generic call of an open value that a typed
	// value of a join settles, when a bad element of the join fails it.
	typedJoinCalls map[*ast.Call]bool
	// methodDecls holds the methods of each simple name.
	methodDecls map[string][]*ast.FuncDecl
	// argCalls holds the calls in an argument of a generic call whose
	// parameter is still open, and the open call of each one that does.
	argCalls       map[*ast.Call]*openCall
	openPassedOver map[*ast.Var]bool
	// openReceiverCalls holds, for each open local, the E040 of each method
	// call that left a type parameter of the local open.
	openReceiverCalls map[*ast.Var][]func()
	// openStoredLits holds the struct literals stored to each open local
	// that leave a type argument open.
	openStoredLits    map[*ast.Var][]openLit
	openJoinParts     map[*ast.Var][]openJoinPart
	openRecvCalls     map[*ast.Var][]*ast.Call
	openStores        map[*ast.Var][]openStore
	openBinders       map[*ast.Var]openBinder
	openBinderReads   map[*ast.Ident]*ast.Var
	letJoins          map[*ast.Ident]bool
	wideRecvs         []wideRecv
	openUsePassedOver bool
	litDefaulting     bool
	current           *ast.FuncDecl
	loopDepth         int
	unsafeDepth       int
	addressArgs       map[*ast.Call]bool
	unsafeFuncs       map[string]string
	// builtinFuncs holds the builtin functions, which a program may call but not name as a value.
	builtinFuncs map[string]bool
	tryConvN     int
	checkedN     int
	inferReturns *[]ast.Type
	loopLabels   []string
	// heldAction is "a `defer`" or "an `errdefer`" while the checker is in a
	// deferred action. heldLabels holds the labels of the loops around it.
	heldAction string
	heldLabels []string

	ownFuncs map[string][]bool
	// sendLambdas holds each closure written as the argument of a `send`
	// parameter, with the name of the parameter.
	sendLambdas map[*ast.Lambda]string

	// sendFuncs holds, per function with a `send` parameter, which parameter
	// slots are worker boundaries; sendParamNames holds their names.
	sendFuncs       map[string][]bool
	sendParamNames  map[string][]string
	handleFreeTypes map[handleTypeKey]bool
	// consumingTypes names the types with a method that consumes its
	// receiver. Such a type is a user-defined handle.
	consumingTypes map[string]bool

	shadowedGenericCalls map[*ast.Call]bool

	elemHint ast.Type
	// openArrayArg is the array literal argument being checked at a parameter
	// that its call has not bound yet. heldElemErrs holds the E034 of each
	// such array that waits for the call to bind the element type.
	openArrayArg *ast.ArrayLit
	heldElemErrs map[*ast.ArrayLit][]heldElemErr
	// unknownTypeNames holds each type name that has an E064. A value of
	// such a type has no type, and such a part fits any part.
	unknownTypeNames map[string]bool
	// joinFailedArrays holds each array literal whose elements do not join.
	joinFailedArrays map[*ast.ArrayLit]bool
	// unjoined holds each element of an array literal and each branch of a
	// value `if` or `match` that does not join with the values before it.
	// Such a value does not take the type of the join.
	unjoined map[ast.Expr]bool
	// faultedArms holds each arm of a value `if` or `match` that has no type
	// because of an error. armFaults counts the checks of such arms.
	faultedArms map[ast.Expr]bool
	// armTypes is the type of each arm of a value `if` or `match` before the join.
	armTypes  map[ast.Expr]ast.Type
	armFaults int
	// unknownReturnFuncs holds each function whose return type names an
	// unknown type. Its return values are checked without a destination.
	unknownReturnFuncs map[*ast.FuncDecl]bool

	typedRecv ast.Expr
	// interpolated holds each `to_string` call that an f-string part desugars to.
	interpolated  map[*ast.Call]bool
	typedRecvType ast.Type

	expectedType ast.Type

	requireMapImport bool
	mapErrReported   bool

	variantOf map[string][]variantRef

	captureSink  func(name string, t ast.Type)
	captureOuter *scope
	captureChain []captureEntry

	// resolvingConsts is the const parameters in scope while a declaration's
	// types are resolved: a struct's own, or a function's own and those its
	// receiver names.
	resolvingConsts []string

	// mutualRecSiblings maps a local function of a cycle to the first function of the cycle.
	mutualRecSiblings map[string]string
	lateBinders       map[*ast.FuncDecl]map[string]bool
}

type captureEntry struct {
	sink  func(name string, t ast.Type)
	scope *scope
	outer *ast.FuncDecl
	// send is the `send` parameter that the closure of this entry is the
	// argument of, or "".
	send string
}

// selfReceiver is the type that `Self` names here: the receiver type of the
// method that holds this code, through each lambda. It is "" outside a method.
func (c *checker) selfReceiver() string {
	if c.current != nil && c.current.MethodRecv != "" {
		return c.current.MethodRecv
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		if d := c.captureChain[i].outer; d != nil && d.MethodRecv != "" {
			return d.MethodRecv
		}
	}
	return ""
}

func (c *checker) typeParamDecl(name string) *ast.FuncDecl {
	if c.current != nil && containsString(c.current.TypeParams, name) {
		return c.current
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		if d := c.captureChain[i].outer; d != nil && containsString(d.TypeParams, name) {
			return d
		}
	}
	return nil
}

func (c *checker) resolveTypeNames(prog *ast.Program) {
	for _, decls := range [][]*ast.ConstDecl{prog.FoldedConsts, prog.Consts} {
		for _, cd := range decls {
			c.resolveType(&cd.Type, nil, cd.P)
		}
	}
	for _, td := range prog.Traits {
		var params map[string]bool
		if len(td.TypeParams) > 0 {
			params = make(map[string]bool, len(td.TypeParams))
			for _, n := range td.TypeParams {
				params[n] = true
			}
		}
		for i := range td.Methods {
			mparams := params
			if len(td.Methods[i].TypeParams) > 0 {
				mparams = make(map[string]bool, len(params)+len(td.Methods[i].TypeParams))
				for n := range params {
					mparams[n] = true
				}
				for _, n := range td.Methods[i].TypeParams {
					mparams[n] = true
				}
			}
			for j := range td.Methods[i].Params {
				c.resolveType(&td.Methods[i].Params[j].Type, mparams, td.Methods[i].P)
			}
			c.resolveType(&td.Methods[i].Result, mparams, td.Methods[i].P)
			c.resolveBoundArgs(td.Methods[i].BoundArgs, mparams, td.Methods[i].P)
		}
	}
	for _, fn := range prog.Funcs {
		var params map[string]bool
		if len(fn.TypeParams) > 0 {
			params = make(map[string]bool, len(fn.TypeParams))
			for _, n := range fn.TypeParams {
				params[n] = true
			}
		}
		c.resolvingConsts = fn.ConstParams
		if fn.Receiver != nil {
			c.resolvingConsts = append(slices.Clone(fn.ConstParams), c.receiverConstParams(fn.Receiver.Type)...)
			c.resolveType(&fn.Receiver.Type, params, orPos(fn.Receiver.NamePos, fn.P))
		}
		for i := range fn.Params {
			c.resolveType(&fn.Params[i].Type, params, orPos(fn.Params[i].NamePos, fn.P))
		}
		c.resolveType(&fn.ReturnType, params, fn.P)
		c.resolveBoundArgs(fn.BoundArgs, params, fn.P)
		if fn.Body != nil {
			c.resolveTypesInBlock(fn.Body, params)
		}
		c.resolvingConsts = nil
	}
	for _, sd := range prog.Structs {
		var params map[string]bool
		if len(sd.TypeParams) > 0 {
			params = make(map[string]bool, len(sd.TypeParams))
			for _, n := range sd.TypeParams {
				params[n] = true
			}
		}
		c.resolvingConsts = sd.ConstParams
		for i := range sd.Fields {
			c.resolveType(&sd.Fields[i].Type, params, orPos(sd.Fields[i].NamePos, sd.P))
		}
		c.resolvingConsts = nil
	}
	for _, ed := range prog.Enums {
		var params map[string]bool
		if len(ed.TypeParams) > 0 {
			params = make(map[string]bool, len(ed.TypeParams))
			for _, n := range ed.TypeParams {
				params[n] = true
			}
		}
		c.resolvingConsts = ed.ConstParams
		for i := range ed.Variants {
			for j := range ed.Variants[i].Payloads {
				c.resolveType(&ed.Variants[i].Payloads[j], params, orPos(ed.Variants[i].P, ed.P))
			}
		}
		c.resolvingConsts = nil
	}
	for _, impl := range prog.Impls {
		params := typeParamSet(impl.TypeParams)
		for i := range impl.TraitArgs {
			c.resolveType(&impl.TraitArgs[i], params, impl.P)
		}
		if len(impl.TypeParams) == 0 {
			continue
		}
		c.resolvingConsts = impl.ConstParams
		c.resolveType(&impl.Type, params, impl.P)
		for name, bt := range impl.AssocTypeBindings {
			c.resolveType(&bt, params, impl.P)
			impl.AssocTypeBindings[name] = bt
		}
		c.resolvingConsts = nil
	}
}

// resolveBoundArgs resolves the type arguments of each trait bound, as
// resolveType does for a parameter, so an enum argument is an EnumType.
func (c *checker) resolveBoundArgs(boundArgs map[string][][]ast.Type, params map[string]bool, pos ast.Position) {
	for _, lists := range boundArgs {
		for _, args := range lists {
			for i := range args {
				c.resolveType(&args[i], params, pos)
			}
		}
	}
}

func (c *checker) resolveTypesInBlock(b *ast.Block, params map[string]bool) {
	if b == nil {
		return
	}
	ast.Walk(b, func(n ast.Node) bool {
		forEachDeclaredType(n, func(t *ast.Type, pos ast.Position) {
			c.resolveType(t, params, pos)
		})
		return true
	})
}

func (c *checker) blockDiverges(b *ast.Block) bool {
	return b != nil && c.stmtsDiverge(b.Stmts)
}

func letElseDivergentArm(m *ast.Match, i int) bool {
	return m.Origin == ast.OriginLetElse && i == len(m.Arms)-1 && m.Arms[i].IsWildcard
}

func loopCanBreak(body ast.Stmt, label string) bool {
	found := false
	var walk func(n ast.Node, nested bool)
	walk = func(n ast.Node, nested bool) {
		ast.Walk(n, func(n ast.Node) bool {
			if found {
				return false
			}
			switch x := n.(type) {
			case *ast.Break:
				if x.Label == "" {
					found = !nested
				} else {
					found = x.Label == label
				}
				return false
			case *ast.Lambda, *ast.FuncDecl, *ast.Defer:
				return false
			case *ast.Loop:
				walk(x.Body, true)
				return false
			case *ast.While:
				walk(x.Cond, nested)
				walk(x.Body, true)
				return false
			case *ast.For:
				if x.Init != nil {
					walk(x.Init, nested)
				}
				if x.Cond != nil {
					walk(x.Cond, nested)
				}
				if x.Step != nil {
					walk(x.Step, nested)
				}
				walk(x.Body, true)
				return false
			case *ast.ForEach:
				walk(x.Iter, nested)
				walk(x.Body, true)
				return false
			}
			return true
		})
	}
	walk(body, false)
	return found
}

func (c *checker) stmtDiverges(s ast.Stmt) bool {
	switch x := s.(type) {
	case *ast.Return, *ast.Break, *ast.Continue:
		return true
	case *ast.ExprStmt:
		return c.info.callNeverReturns(x.Expr)
	case *ast.Loop:
		return !loopCanBreak(x.Body, x.Label)
	case *ast.While:
		if lit, ok := x.Cond.(*ast.BoolLit); ok && lit.Value {
			return !loopCanBreak(x.Body, x.Label)
		}
		return false
	case *ast.Block:
		return c.blockDiverges(x)
	case *ast.If:
		if lit, ok := x.Cond.(*ast.BoolLit); ok {
			if lit.Value {
				return c.stmtDiverges(x.Then)
			}
			return x.Else != nil && c.stmtDiverges(x.Else)
		}
		if x.Else == nil {
			return false
		}
		return c.stmtDiverges(x.Then) && c.stmtDiverges(x.Else)
	case *ast.Match:
		for i, arm := range x.Arms {
			if letElseDivergentArm(x, i) {
				continue
			}
			if !c.blockDiverges(arm.Body) {
				return false
			}
		}
		return len(x.Arms) > 0
	}
	return false
}

func (c *checker) funcBodyExits(b *ast.Block) bool {
	if b == nil || len(b.Stmts) == 0 {
		return false
	}
	return c.stmtExits(b.Stmts[len(b.Stmts)-1])
}

func (c *checker) stmtExits(s ast.Stmt) bool {
	switch x := s.(type) {
	case *ast.Return:
		return true
	case *ast.ExprStmt:
		return c.info.callNeverReturns(x.Expr)
	case *ast.Block:
		return c.funcBodyExits(x)
	case *ast.If:
		if x.IsAssert {
			return false // -O deletes it
		}
		if lit, ok := x.Cond.(*ast.BoolLit); ok {
			if lit.Value {
				return c.stmtExits(x.Then)
			}
			return x.Else != nil && c.stmtExits(x.Else)
		}
		return x.Else != nil && c.stmtExits(x.Then) && c.stmtExits(x.Else)
	case *ast.Match:
		if len(x.Arms) == 0 {
			return false
		}
		for i, arm := range x.Arms {
			if letElseDivergentArm(x, i) {
				continue
			}
			if !c.funcBodyExits(arm.Body) {
				return false
			}
		}
		return true
	case *ast.While:
		if lit, ok := x.Cond.(*ast.BoolLit); ok && lit.Value {
			return !loopCanBreak(x.Body, x.Label)
		}
		return false
	case *ast.Loop:
		return !loopCanBreak(x.Body, x.Label)
	}
	return false
}

// stampLambdaResult gives a lambda with no written result type the result of
// the function type that its `let` annotates.
func stampLambdaResult(init ast.Expr, declared ast.Type) {
	lam, ok := init.(*ast.Lambda)
	if !ok || !lam.ReturnUnannotated {
		return
	}
	ft, ok := declared.(*ast.FuncType)
	if !ok || ft.Result == nil {
		return
	}
	lam.ReturnType = ft.Result
	lam.ReturnOwn = ft.ResultOwn
	lam.ReturnUnannotated = false
}

// stampLambdaAt gives a lambda with no written result type the result of the
// function type of its place. fn is the generic function whose parameter is the
// place, or nil, and sub binds the type parameters that the receiver and the
// written type arguments give. The parameter types of the lambda bind more. A
// result with an open type parameter leaves the lambda as it is.
func (c *checker) stampLambdaAt(e ast.Expr, place ast.Type, fn *ast.FuncDecl, sub map[string]ast.Type) {
	lam, ok := e.(*ast.Lambda)
	if !ok && fn == nil {
		c.stampLambdaParts(e, place)
	}
	if !ok || !lam.ReturnUnannotated {
		return
	}
	ft, ok := place.(*ast.FuncType)
	if !ok || isVoidReturn(ft.Result) {
		return
	}
	result := ft.Result
	if fn != nil {
		bound := maps.Clone(sub)
		if bound == nil {
			bound = map[string]ast.Type{}
		}
		for i, p := range lam.Params {
			if i < len(ft.Params) && p.Type != nil {
				c.unifyType(ft.Params[i], p.Type, bound)
			}
		}
		if _, open := paramTypeNotIn(result, boundParams(bound)); open {
			return
		}
		result = substituteType(result, bound)
	}
	if holdsPolymorphicNumeric(result) || holdsUnboundEnumArg(result) {
		return
	}
	stampLambdaResult(e, &ast.FuncType{Params: ft.Params, Result: result, ResultOwn: ft.ResultOwn})
}

// stampLambdaParts does stampLambdaAt on each element of an array literal or a
// tuple literal e, and on each key and value of a map literal e, at the type
// that place gives the part.
func (c *checker) stampLambdaParts(e ast.Expr, place ast.Type) {
	switch lit := e.(type) {
	case *ast.ArrayLit:
		if at, ok := place.(ast.ArrayType); ok {
			for _, el := range lit.Elems {
				c.stampLambdaAt(el, at.Elem, nil, nil)
			}
		}
	case *ast.TupleLit:
		if tt, ok := place.(ast.TupleType); ok && len(tt.Elems) == len(lit.Elems) {
			for i, el := range lit.Elems {
				c.stampLambdaAt(el, tt.Elems[i], nil, nil)
			}
		}
	case *ast.MapLit:
		if mt, ok := place.(ast.StructType); ok && mt.Name == "Map" && len(mt.Args) == 2 {
			for _, ent := range lit.Entries {
				c.stampLambdaAt(ent.Key, mt.Args[0], nil, nil)
				c.stampLambdaAt(ent.Value, mt.Args[1], nil, nil)
			}
		}
	}
}

func isVoidReturn(t ast.Type) bool {
	if t == nil {
		return true
	}
	_, ok := t.(ast.VoidType)
	return ok
}

func orPos(p, fallback ast.Position) ast.Position {
	if p.Line == 0 {
		return fallback
	}
	return p
}

func (c *checker) cellPayloadRisk(t ast.Type, own []string, seen map[string]bool) ast.Type {
	switch v := t.(type) {
	case ast.NumberType, ast.FloatType, ast.BoolType, ast.StringType, ast.CharType:
		return nil
	case ast.ArrayType:
		return c.cellPayloadRisk(v.Elem, own, seen)
	case ast.TupleType:
		return c.cellPayloadRisks(v.Elems, own, seen)
	case ast.StructType:
		return c.cellNominalRisk(t, v.Name, v.Args, own, seen)
	case ast.EnumType:
		return c.cellNominalRisk(t, v.Name, v.Args, own, seen)
	case ast.ParamType:
		if slices.Contains(own, v.Name) {
			return nil
		}
		return t
	case *ast.FuncType, ast.DynTraitType, ast.HandleType, ast.StrType, ast.SliceType,
		ast.StreamType, ast.SelfType, ast.ProjType:
		return t
	}
	return nil
}

func (c *checker) cellPayloadRisks(ts []ast.Type, own []string, seen map[string]bool) ast.Type {
	for _, t := range ts {
		if r := c.cellPayloadRisk(t, own, seen); r != nil {
			return r
		}
	}
	return nil
}

func (c *checker) cellNominalRisk(t ast.Type, name string, args []ast.Type, own []string, seen map[string]bool) ast.Type {
	if len(args) == 0 && slices.Contains(own, name) {
		return nil
	}
	if name == "Cell" {
		return t
	}
	if _, ok := c.info.Resources[name]; ok {
		return t
	}
	if r := c.cellPayloadRisks(args, own, seen); r != nil || seen[name] {
		return r
	}
	seen[name] = true
	if sd, ok := c.info.Structs[name]; ok && name != "Map" {
		for _, f := range sd.Fields {
			if r := c.cellPayloadRisk(f.Type, sd.TypeParams, seen); r != nil {
				return r
			}
		}
	}
	if ed, ok := c.info.Enums[name]; ok {
		for _, variant := range ed.Variants {
			if r := c.cellPayloadRisks(variant.Payloads, ed.TypeParams, seen); r != nil {
				return r
			}
		}
	}
	return nil
}

func (c *checker) cellElemError(at ast.Position, elem ast.Type) {
	risk := c.cellPayloadRisk(elem, nil, map[string]bool{})
	if risk == nil {
		return
	}
	why := fmt.Sprintf(", and %s contains %s", elem, risk)
	if fmt.Sprint(risk) == fmt.Sprint(elem) {
		why = fmt.Sprintf(", which %s is not", elem)
	}
	c.errfCode(at, "E057", "Cell[%s] is not allowed: a cell's element must be built from scalars, strings, arrays, tuples, maps, structs and enums%s", elem, why)
}

func (c *checker) resolveType(slot *ast.Type, params map[string]bool, pos ast.Position) {
	if slot == nil || *slot == nil {
		return
	}
	switch t := (*slot).(type) {
	case ast.ProjType:
		base := t.Base
		c.resolveType(&base, params, pos)
		*slot = ast.ProjType{Base: base, Name: t.Name}
		return
	case ast.StructType:
		if params[t.Name] {
			*slot = ast.ParamType{Name: t.Name}
			return
		}
		if _, isEnum := c.info.Enums[t.Name]; isEnum {
			*slot = ast.EnumType{Name: t.Name, Args: t.Args}
			c.resolveType(slot, params, pos)
			return
		}
		if _, isResource := c.info.Resources[t.Name]; isResource && len(t.Args) == 0 {
			*slot = ast.HandleType{Resource: t.Name}
			return
		}
		if len(t.Args) > 0 {
			args := make([]ast.Type, len(t.Args))
			copy(args, t.Args)
			for i := range args {
				c.resolveType(&args[i], params, pos)
			}
			if lanes, ok := vecLanes(args); ok && c.isBuiltinVec(t.Name, args) {
				*slot = lanes
				return
			}
			*slot = ast.StructType{Name: t.Name, Args: args}
		}
	case ast.EnumType:
		args := make([]ast.Type, len(t.Args))
		copy(args, t.Args)
		for i := range args {
			c.resolveType(&args[i], params, pos)
		}
		if c.isBuiltinVec(t.Name, args) {
			if lanes, ok := vecLanes(args); ok {
				*slot = lanes
				return
			}
			*slot = ast.StructType{Name: t.Name, Args: args}
			return
		}
		if sd, ok := c.info.Structs[t.Name]; ok {
			if len(sd.TypeParams) != len(args) {
				c.errfCode(sd.P, "E019", "%s", arityMsg("struct "+t.Name, len(sd.TypeParams), len(args), "type argument"))
			} else if len(sd.ConstParams) > 0 || hasConstArg(args) {
				c.argKinds(sd.P, sd.TypeParams, sd.ConstParams, args, pos)
			}
			if t.Name == "Cell" && len(args) == 1 {
				at := pos
				if at.Line == 0 {
					at = sd.P
				}
				c.cellElemError(at, args[0])
			}
			*slot = ast.StructType{Name: t.Name, Args: args}
			return
		}
		if ed, ok := c.info.Enums[t.Name]; ok && len(args) > 0 {
			if len(ed.TypeParams) != len(args) {
				c.errfCode(ed.P, "E019", "%s", arityMsg("enum "+t.Name, len(ed.TypeParams), len(args), "type argument"))
			} else if len(ed.ConstParams) > 0 || hasConstArg(args) {
				c.argKinds(ed.P, ed.TypeParams, ed.ConstParams, args, pos)
			}
		}
		*slot = ast.EnumType{Name: t.Name, Args: args}
	case ast.ArrayType:
		elem := t.Elem
		c.resolveType(&elem, params, pos)
		*slot = ast.ArrayType{Elem: elem}
	case ast.SliceType:
		elem := t.Elem
		c.resolveType(&elem, params, pos)
		*slot = ast.SliceType{Elem: elem}
	case ast.TupleType:
		elems := make([]ast.Type, len(t.Elems))
		copy(elems, t.Elems)
		for i := range elems {
			c.resolveType(&elems[i], params, pos)
		}
		*slot = ast.TupleType{Elems: elems}
	case *ast.FuncType:
		for i := range t.Params {
			c.resolveType(&t.Params[i], params, pos)
		}
		c.resolveType(&t.Result, params, pos)
	case ast.DynTraitType:
		*slot = t.MapArgs(func(a ast.Type) ast.Type {
			c.resolveType(&a, params, pos)
			return a
		})
	}
}

// withSelf is params with `Self`, which names a type in a trait or an impl.
func withSelf(params map[string]bool, more ...string) map[string]bool {
	out := map[string]bool{"Self": true}
	for name := range params {
		out[name] = true
	}
	for _, name := range more {
		out[name] = true
	}
	return out
}

func (c *checker) validateKnownTypes(prog *ast.Program) {
	constTakers := map[string]*ast.FuncDecl{}
	for _, fn := range prog.Funcs {
		if fn.Receiver == nil && len(fn.ConstParams) > 0 {
			constTakers[fn.Name] = fn
		}
	}
	for _, fn := range prog.Funcs {
		params := typeParamSet(fn.TypeParams)
		if fn.ImplWritten != nil || fn.ImplTrait != "" || fn.TraitDefault != "" {
			params = withSelf(params)
		}
		if fn.Receiver != nil {
			c.checkTypeKnown(fn.Receiver.Type, params, fn.P)
		}
		for i := range fn.Params {
			c.checkTypeKnown(fn.Params[i].Type, params, paramPos(fn.Params[i], fn.P))
			c.lanesContained(fn.Params[i].Type, paramPos(fn.Params[i], fn.P))
		}
		before := len(c.errors)
		c.checkTypeKnown(fn.ReturnType, params, fn.P)
		if len(c.errors) > before {
			if c.unknownReturnFuncs == nil {
				c.unknownReturnFuncs = map[*ast.FuncDecl]bool{}
			}
			c.unknownReturnFuncs[fn] = true
		}
		c.lanesContained(fn.ReturnType, fn.P)
		if fn.Body != nil {
			ast.Walk(fn.Body, func(n ast.Node) bool {
				forEachDeclaredType(n, func(t *ast.Type, pos ast.Position) {
					if *t == nil || constParamArg(constTakers, n, t) {
						return
					}
					if inferredType(n, t) {
						c.checkTypeNames(*t, params, pos)
					} else {
						c.checkTypeKnown(*t, params, pos)
					}
					c.lanesContained(*t, pos)
				})
				return true
			})
		}
	}
	for _, sd := range prog.Structs {
		params := typeParamSet(sd.TypeParams)
		for i := range sd.Fields {
			if sd.Generic != "" {
				// The value that gives a clone its field types has the E106.
				c.checkTypeNames(sd.Fields[i].Type, params, paramPos(sd.Fields[i], sd.P))
			} else {
				c.checkTypeKnown(sd.Fields[i].Type, params, paramPos(sd.Fields[i], sd.P))
			}
			c.lanesHeld(sd.Fields[i].Type, paramPos(sd.Fields[i], sd.P))
		}
	}
	for _, ed := range prog.Enums {
		params := typeParamSet(ed.TypeParams)
		for i := range ed.Variants {
			for j := range ed.Variants[i].Payloads {
				c.checkTypeKnown(ed.Variants[i].Payloads[j], params, ed.Variants[i].P)
				c.lanesHeld(ed.Variants[i].Payloads[j], ed.Variants[i].P)
			}
		}
	}
	for _, impl := range prog.Impls {
		params := typeParamSet(impl.TypeParams)
		c.checkTypeKnown(impl.Type, params, impl.P)
	}
	for _, td := range prog.Traits {
		// The load keeps a trait of another module, but not each type that
		// the trait names.
		if prog.Monomorphized || td.SourceModule != "" && td.SourceModule != c.entryModule {
			continue
		}
		known := withSelf(typeParamSet(td.TypeParams), td.AssocTypes...)
		for _, m := range td.Methods {
			params := withSelf(known, m.TypeParams...)
			for i := range m.Params {
				c.checkTypeKnown(m.Params[i].Type, params, paramPos(m.Params[i], m.P))
			}
			c.checkTypeKnown(m.Result, params, m.P)
		}
	}
	for _, cd := range prog.Consts {
		c.checkTypeKnown(cd.Type, nil, cd.P)
	}
}

func (c *checker) validateMapKeyTypes(prog *ast.Program) {
	for _, fn := range prog.Funcs {
		mod := fn.BodyModule()
		if fn.Receiver != nil {
			c.checkMapKeyTypes(fn.Receiver.Type, mod, fn.P)
		}
		for i := range fn.Params {
			c.checkMapKeyTypes(fn.Params[i].Type, mod, paramPos(fn.Params[i], fn.P))
		}
		c.checkMapKeyTypes(fn.ReturnType, mod, fn.P)
		if fn.Body == nil {
			continue
		}
		ast.Walk(fn.Body, func(n ast.Node) bool {
			if v, ok := n.(*ast.Var); ok {
				if lit, isLit := v.Init.(*ast.MapLit); isLit && len(lit.Entries) > 0 {
					return true
				}
			}
			forEachDeclaredType(n, func(t *ast.Type, pos ast.Position) {
				if *t != nil {
					c.checkMapKeyTypes(*t, mod, pos)
				}
			})
			return true
		})
	}
	for _, sd := range prog.Structs {
		for i := range sd.Fields {
			c.checkMapKeyTypes(sd.Fields[i].Type, sd.SourceModule, paramPos(sd.Fields[i], sd.P))
		}
	}
	for _, ed := range prog.Enums {
		for i := range ed.Variants {
			for j := range ed.Variants[i].Payloads {
				c.checkMapKeyTypes(ed.Variants[i].Payloads[j], ed.SourceModule, ed.Variants[i].P)
			}
		}
	}
	for _, impl := range prog.Impls {
		c.checkMapKeyTypes(impl.Type, impl.SourceModule, impl.P)
	}
}

func (c *checker) checkMapKeyTypes(t ast.Type, mod string, pos ast.Position) {
	switch x := t.(type) {
	case ast.StructType:
		if x.Name == "Map" && len(x.Args) == 2 {
			if msg := c.mapKeyTypeError(x.Args[0]); msg != "" {
				c.report(mod, pos, "E045", msg)
			}
			if _, void := x.Args[1].(ast.VoidType); void {
				c.report(mod, pos, "E045", MapVoidValue)
			}
		}
		for _, a := range x.Args {
			c.checkMapKeyTypes(a, mod, pos)
		}
	case ast.EnumType:
		for _, a := range x.Args {
			c.checkMapKeyTypes(a, mod, pos)
		}
	case ast.ArrayType:
		c.checkMapKeyTypes(x.Elem, mod, pos)
	case ast.SliceType:
		c.checkMapKeyTypes(x.Elem, mod, pos)
	case ast.TupleType:
		for _, e := range x.Elems {
			c.checkMapKeyTypes(e, mod, pos)
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			c.checkMapKeyTypes(p, mod, pos)
		}
		c.checkMapKeyTypes(x.Result, mod, pos)
	}
}

func (c *checker) checkTypeKnown(t ast.Type, params map[string]bool, pos ast.Position) {
	if typeDepth(t, maxTypeDepth, c.typeParts) > maxTypeDepth {
		c.errfCode(pos, "E106", "type nests deeper than %d levels", maxTypeDepth)
		return
	}
	c.checkTypeNames(t, params, pos)
}

// checkTypeNames is checkTypeKnown without the depth limit, for a type that
// the source does not write.
func (c *checker) checkTypeNames(t ast.Type, params map[string]bool, pos ast.Position) {
	switch x := t.(type) {
	case ast.StructType:
		if c.isBuiltinVec(x.Name, x.Args) {
			if len(vecLaneTypes(x.Args)) == 0 {
				c.errfCode(pos, "E096", "%s names no lane type: supported pairs are Vec[2, f64], Vec[4, f32], Vec[16, u8], Vec[4, i32], Vec[4, u32], Vec[2, i64] and Vec[2, u64]", x)
				return
			}
			for _, a := range x.Args {
				c.checkTypeNames(a, params, pos)
			}
			return
		}
		if !c.knownTypeName(x.Name, params) {
			c.errfCode(pos, "E064", "cannot find type %q in this scope%s", demangle(x.Name), c.unknownTypeHint(x.Name))
			c.noteUnknownType(x.Name)
			return
		}
		for _, a := range x.Args {
			c.checkTypeNames(a, params, pos)
		}
	case ast.SelfType:
		if !params["Self"] {
			c.errfCode(pos, "E064", "cannot find type %q in this scope%s", "Self", c.unknownTypeHint("Self"))
			c.noteUnknownType("Self")
		}
	case ast.EnumType:
		if !c.knownTypeName(x.Name, params) {
			c.errfCode(pos, "E064", "cannot find type %q in this scope%s", demangle(x.Name), c.unknownTypeHint(x.Name))
			c.noteUnknownType(x.Name)
			return
		}
		for _, a := range x.Args {
			c.checkTypeNames(a, params, pos)
		}
	case ast.ArrayType:
		c.checkTypeNames(x.Elem, params, pos)
	case ast.SliceType:
		c.checkTypeNames(x.Elem, params, pos)
	case ast.TupleType:
		for _, e := range x.Elems {
			c.checkTypeNames(e, params, pos)
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			c.checkTypeNames(p, params, pos)
		}
		c.checkTypeNames(x.Result, params, pos)
	}
}

func (c *checker) knownTypeName(name string, params map[string]bool) bool {
	if params[name] {
		return true
	}
	if _, ok := c.info.Structs[name]; ok {
		return true
	}
	if _, ok := c.info.Enums[name]; ok {
		return true
	}
	if _, ok := c.info.Traits[name]; ok {
		return true
	}
	if _, ok := c.info.Resources[name]; ok {
		return true
	}
	return false
}

func (c *checker) noteUnknownType(name string) {
	if c.unknownTypeNames == nil {
		c.unknownTypeNames = map[string]bool{}
	}
	c.unknownTypeNames[name] = true
}

// isUnknownType reports whether t names a type that has an E064.
func (c *checker) isUnknownType(t ast.Type) bool {
	var name string
	switch x := t.(type) {
	case ast.StructType:
		name = x.Name
	case ast.EnumType:
		name = x.Name
	case ast.SelfType:
		return c.unknownTypeNames["Self"]
	default:
		return false
	}
	return c.unknownTypeNames[name] && !c.knownTypeName(name, c.typeParamsInScope())
}

// holdsUnknownType reports whether t or a part of it is an unknown type.
func (c *checker) holdsUnknownType(t ast.Type) bool {
	if len(c.unknownTypeNames) == 0 || t == nil {
		return false
	}
	if c.isUnknownType(t) {
		return true
	}
	return slices.ContainsFunc(typeChildren(t), c.holdsUnknownType)
}

// missesReturn reports whether a body that must give a result can end without
// one. A result with an unknown type has its E064 only.
func (c *checker) missesReturn(result ast.Type, body *ast.Block) bool {
	return body != nil && !isVoidReturn(result) && !c.holdsUnknownType(result) && !c.funcBodyExits(body)
}

// fillUnknownParts is t with each unknown part replaced by the part of
// other at its place.
func (c *checker) fillUnknownParts(t, other ast.Type) ast.Type {
	if other == nil {
		return t
	}
	if c.isUnknownType(t) {
		return other
	}
	switch x := t.(type) {
	case ast.ArrayType:
		if o, ok := other.(ast.ArrayType); ok && x.Elem != nil {
			return ast.ArrayType{Elem: c.fillUnknownParts(x.Elem, o.Elem)}
		}
	case ast.SliceType:
		if o, ok := other.(ast.SliceType); ok {
			return ast.SliceType{Elem: c.fillUnknownParts(x.Elem, o.Elem)}
		}
	case ast.TupleType:
		if o, ok := other.(ast.TupleType); ok && len(o.Elems) == len(x.Elems) {
			return ast.TupleType{Elems: c.fillUnknownPartsAll(x.Elems, o.Elems)}
		}
	case ast.EnumType:
		if o, ok := other.(ast.EnumType); ok && o.Name == x.Name && len(o.Args) == len(x.Args) {
			return ast.EnumType{Name: x.Name, Args: c.fillUnknownPartsAll(x.Args, o.Args)}
		}
	case ast.StructType:
		if o, ok := other.(ast.StructType); ok && o.Name == x.Name && len(o.Args) == len(x.Args) {
			return ast.StructType{Name: x.Name, Args: c.fillUnknownPartsAll(x.Args, o.Args)}
		}
	case *ast.FuncType:
		if o, ok := other.(*ast.FuncType); ok && len(o.Params) == len(x.Params) {
			f := *x
			f.Params = c.fillUnknownPartsAll(x.Params, o.Params)
			f.Result = c.fillUnknownParts(x.Result, o.Result)
			return &f
		}
	}
	return t
}

func (c *checker) fillUnknownPartsAll(ts, others []ast.Type) []ast.Type {
	out := make([]ast.Type, len(ts))
	for i := range ts {
		out[i] = c.fillUnknownParts(ts[i], others[i])
	}
	return out
}

func (c *checker) unknownTypeHint(name string) string {
	if c.traitNames[name] {
		return fmt.Sprintf(" (`%s` is a trait: a parameter of trait type makes the function generic over it; anywhere else write `dyn %s`)", demangle(name), demangle(name))
	}
	switch name {
	case "never":
		return " (`never` is only the result of a function that is not a method and not nested)"
	case "int", "long":
		return " (did you mean `i32`?)"
	case "uint":
		return " (did you mean `u32`?)"
	case "double":
		return " (did you mean `f64`?)"
	case "String":
		return " (did you mean `string`?)"
	case "boolean":
		return " (did you mean `bool`?)"
	case "void":
		return " (did you mean `()`?)"
	case "Self":
		return " (`Self` names a type only in a trait or an impl)"
	}
	return ""
}

func typeParamSet(names []string) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

func paramPos(p ast.Param, fallback ast.Position) ast.Position {
	if p.NamePos.Line > 0 {
		return p.NamePos
	}
	return fallback
}

type variantRef struct {
	enumName  string
	index     int
	payloads  []ast.Type
	srcModule string
}

func (c *checker) visibleVariants(name string) []variantRef {
	all := c.variantOf[name]
	from := c.currentModule()
	var out []variantRef
	for _, vr := range all {
		ed := c.info.Enums[vr.enumName]
		if c.moduleSeesVariant(from, vr.srcModule) && (ed.VisibleFrom == nil || ed.VisibleFrom[from]) {
			out = append(out, vr)
		}
	}
	return out
}

// nearestVariants keeps the candidates of the module of the reference, and
// the built-in ones, when that module declares one. An enum of the module
// comes before the enums that the module reaches through its imports.
func (c *checker) nearestVariants(cands []variantRef) []variantRef {
	module := func(m string) string {
		if m == c.entryModule {
			return ""
		}
		return m
	}
	from := module(c.currentModule())
	var near []variantRef
	own := false
	for _, vr := range cands {
		ed := c.info.Enums[vr.enumName]
		builtin := ed != nil && ed.P == (ast.Position{})
		if builtin {
			near = append(near, vr)
		} else if module(vr.srcModule) == from {
			near = append(near, vr)
			own = true
		}
	}
	if own {
		return near
	}
	return cands
}

func (c *checker) resolveVariant(name, enumName string) (variantRef, bool, bool) {
	cands := c.visibleVariants(name)
	if enumName != "" {
		for _, vr := range cands {
			if vr.enumName == enumName {
				return vr, true, len(cands) > 1
			}
		}
		return variantRef{}, false, false
	}
	cands = c.nearestVariants(cands)
	if len(cands) == 1 {
		return cands[0], true, false
	}
	return variantRef{}, false, len(cands) > 1
}

// expectedEnumName is the enum a destination type names, or "". A bare
// variant at that destination resolves against this enum first.
func (c *checker) expectedEnumName(dest ast.Type) string {
	et, ok := dest.(ast.EnumType)
	if !ok {
		return ""
	}
	if _, ok := c.info.Enums[et.Name]; ok {
		return et.Name
	}
	return ""
}

func (c *checker) enumHintName(name string) string {
	ed, ok := c.info.Enums[name]
	if !ok || ed.Monomorphized || ed.SourceModule == "" || ed.SourceModule == c.entryModule {
		return name
	}
	if ed.SourceModule == c.currentModule() {
		if i := strings.Index(name, "__"); i >= 0 {
			return name[i+2:]
		}
		return name
	}
	return demangle(name)
}

func (c *checker) variantHintName(ed *ast.EnumDecl, name string) string {
	if ed == nil || ed.SourceModule == "" || ed.SourceModule == c.entryModule {
		return name
	}
	if i := strings.Index(ed.Name, "__"); i > 0 && strings.HasPrefix(name, ed.Name[:i+2]) {
		return name[i+2:]
	}
	return name
}

func (c *checker) variantEnumList(name string) string {
	cands := c.nearestVariants(c.visibleVariants(name))
	if len(cands) == 0 {
		return ""
	}
	if len(cands) == 1 {
		return c.enumHintName(cands[0].enumName)
	}
	var b strings.Builder
	for i, vr := range cands {
		if i > 0 {
			if i == len(cands)-1 {
				b.WriteString(" and ")
			} else {
				b.WriteString(", ")
			}
		}
		b.WriteString(c.enumHintName(vr.enumName))
	}
	return b.String()
}

// moduleGivesEnum reports whether the module declares or re-exports the enum.
func (c *checker) moduleGivesEnum(module string, ed *ast.EnumDecl) bool {
	if ed.SourceModule == module {
		return true
	}
	given := c.info.ModuleReexports[module]
	return given[ed.Name] || ed.Generic != "" && given[ed.Generic]
}

// moduleVariantEnum is the enum of `mod.V` when the module gives two enums
// that declare V: the one that the position expects.
func (c *checker) moduleVariantEnum(pos ast.Position, name, module, suffix string, dest ast.Type) (string, bool) {
	var enums, hints []string
	for _, vr := range c.visibleVariants(name) {
		ed := c.info.Enums[vr.enumName]
		if c.moduleGivesEnum(module, ed) && (ed.SourceModule != module || ed.Public || ed.PackageScoped) {
			shown := demangle(vr.enumName)
			if i := strings.Index(vr.enumName, "__"); i > 0 && ed.SourceModule != module {
				label := strings.TrimSuffix(moduleFileLabel(module), ".md")
				shown = strings.TrimSuffix(label, ".fern") + "." + vr.enumName[i+2:]
			}
			enums = append(enums, shown)
			hints = append(hints, "`"+shown+"."+name+suffix+"`")
			if vr.enumName == c.expectedEnumName(dest) {
				return vr.enumName, true
			}
		}
	}
	c.errfCode(pos, "E036", "variant %q is declared in multiple enums (%s) — qualify the reference, e.g. %s",
		name, strings.Join(enums, ", "), strings.Join(hints, " or "))
	return "", false
}

// checkVariantLit checks a literal of a named-field variant as its constructor
// call, with the payloads in declared order. The literal still evaluates them
// in written order. It reports false when the name is not a variant.
func (c *checker) checkVariantLit(n *ast.StructLit, s *scope) (ast.Type, bool) {
	if dot := strings.LastIndexByte(n.TypeName, '.'); dot >= 0 && n.EnumName == "" {
		if _, ok := c.info.Enums[n.TypeName[:dot]]; ok {
			n.EnumName, n.TypeName = n.TypeName[:dot], n.TypeName[dot+1:]
		}
	}
	enumName := n.EnumName
	if enumName == "" && n.VariantModule != "" {
		en, ok := c.moduleVariantEnum(n.P, n.TypeName, n.VariantModule, " { ... }", c.expectedType)
		if !ok {
			c.checkLitValues(n, s)
			return nil, true
		}
		enumName = en
	}
	if enumName == "" {
		if en := c.expectedEnumName(c.expectedType); en != "" {
			if _, ok, _ := c.resolveVariant(n.TypeName, en); ok {
				enumName = en
			}
		}
	}
	vr, ok, multi := c.resolveVariant(n.TypeName, enumName)
	if !ok {
		if multi {
			c.errfCode(n.P, "E036", "variant %q is declared in multiple enums (%s) — qualify the reference, e.g. %s",
				n.TypeName, c.variantEnumList(n.TypeName), c.variantQualifierHint(n.TypeName, " { ... }"))
			return nil, true
		}
		if c.info.Enums[n.EnumName] == nil {
			return nil, false
		}
		c.errfCode(n.P, "E036", "enum %s has no variant %q", c.enumHintName(n.EnumName), n.TypeName)
		c.checkLitValues(n, s)
		return nil, true
	}
	n.EnumName = vr.enumName
	v := c.info.Enums[vr.enumName].Variants[vr.index]
	if len(v.FieldNames) == 0 {
		how := n.TypeName
		if len(v.Payloads) > 0 {
			how += "(...)"
		}
		c.errfCode(n.P, "E043", "variant %s has no named fields: build it as %s", n.TypeName, how)
		return nil, true
	}
	if n.Base != nil {
		c.errfCode(n.P, "E043", "a %s literal cannot take a base: write each field", n.TypeName)
		return nil, true
	}
	args := make([]ast.Expr, len(v.FieldNames))
	complete := true
	for _, f := range n.Fields {
		at := slices.Index(v.FieldNames, f.Name)
		switch {
		case at < 0:
			c.errfCode(n.P, "E043", "variant %s has no field %q", n.TypeName, f.Name)
			complete = false
		case args[at] != nil:
			c.errfCode(n.P, "E007", "duplicate field %q in variant literal", f.Name)
			complete = false
		default:
			args[at] = f.Value
		}
	}
	for i, name := range v.FieldNames {
		if args[i] == nil {
			c.errfCode(n.P, "E005", "missing field %q in this %s literal", name, n.TypeName)
			complete = false
		}
	}
	if !complete {
		for _, f := range n.Fields {
			c.checkExpr(f.Value, s)
		}
		return nil, true
	}
	call := &ast.Call{P: n.P, Callee: &ast.Ident{P: n.P, Name: n.TypeName, EnumName: vr.enumName}, Args: args, TypeArgs: n.TypeArgs, TypeArgsWritten: n.TypeArgsWritten}
	if c.variantLitFields == nil {
		c.variantLitFields = map[*ast.Call][]string{}
	}
	c.variantLitFields[call] = v.FieldNames
	return c.checkExprInner(call, s), true
}

// checkLitValues checks the values of a literal that names no declaration.
func (c *checker) checkLitValues(n *ast.StructLit, s *scope) {
	for _, f := range n.Fields {
		c.checkExpr(f.Value, s)
	}
	if n.Base != nil {
		c.checkExpr(n.Base, s)
	}
}

func (c *checker) variantQualifierHint(name, suffix string) string {
	cands := c.nearestVariants(c.visibleVariants(name))
	var own, rest []string
	for _, vr := range cands {
		ed, ok := c.info.Enums[vr.enumName]
		spelled := c.enumHintName(vr.enumName) + "." + name
		switch {
		case ok && ed.SourceModule != "" && ed.SourceModule == c.currentModule():
			own = append(own, "`"+spelled+suffix+"`")
			continue
		case ok && ed.SourceModule != "" && !ed.Monomorphized:
			if i := strings.Index(vr.enumName, "__"); i > 0 {
				spelled = vr.enumName[:i] + "." + name
			}
		}
		rest = append(rest, "`"+spelled+suffix+"`")
	}
	return strings.Join(append(own, rest...), " or ")
}

var arithOpMethod = map[string]string{
	"+": "add", "-": "sub", "*": "mul", "/": "div", "%": "rem",
	"&": "bitand", "|": "bitor", "^": "bitxor", "<<": "shl", ">>": "shr",
}

// arithOpTrait names the trait that each operator method binds through.
var arithOpTrait = map[string]string{
	"add": "Add", "sub": "Sub", "mul": "Mul", "div": "Div", "rem": "Rem", "neg": "Neg",
	"bitand": "BitAnd", "bitor": "BitOr", "bitxor": "BitXor", "shl": "Shl", "shr": "Shr",
}

// opTraitHint tells how a type gets the operator that method names.
func opTraitHint(typeName, method string) string {
	return fmt.Sprintf("add `impl ops.%s for %s`, which requires `import \"core/ops\";`", arithOpTrait[method], demangle(typeName))
}

func (c *checker) paramComparable(lt, rt ast.Type, method string) bool {
	pt, ok := lt.(ast.ParamType)
	if !ok || !ast.Equal(lt, rt) {
		return false
	}
	_, _, found := c.resolveTraitMethodForParam(pt.Name, method)
	return found
}

// noEqualityReason says why `==` cannot compare two values of type t, or "".
func (c *checker) noEqualityReason(t ast.Type) string {
	switch tt := t.(type) {
	case *ast.FuncType:
		return "a function value has no equality"
	case ast.DynTraitType:
		return "a dyn value has no equality; downcast it with `as?` first"
	case ast.ParamType:
		if c.typeParamDecl(tt.Name) != nil {
			return fmt.Sprintf("type parameter %s has no `Eq` bound; add the bound [%s: cmp.Eq]", tt.Name, tt.Name)
		}
	}
	return ""
}

func (c *checker) buildCheckedLowered(n *ast.Binary, t ast.NumberType, s *scope) ast.Expr {
	c.checkedN++
	p := n.P
	lN := fmt.Sprintf("__chk_l_%d", c.checkedN)
	rN := fmt.Sprintf("__chk_r_%d", c.checkedN)
	sN := fmt.Sprintf("__chk_s_%d", c.checkedN)
	id := func(name string) ast.Expr { return &ast.Ident{P: p, Name: name} }
	num := func(v int64) ast.Expr { return &ast.NumberLit{P: p, Value: v} }
	bin := func(op string, l, r ast.Expr) ast.Expr { return &ast.Binary{P: p, Op: op, Left: l, Right: r} }
	negOne := bin("-", num(0), num(1))
	baseOp := n.Op[:1]
	if len(n.Op) == 3 {
		baseOp = n.Op[:2]
	}
	unsigned := !t.IsSigned()

	var overflow ast.Expr
	switch {
	case n.Op == "<<?" || n.Op == ">>?":
		wLit := int64(t.NormalWidth())
		overflow = bin(">=", id(rN), num(wLit))
		if !unsigned {
			overflow = bin("||", bin("<", id(rN), num(0)), overflow)
		}
		if n.Op == "<<?" {
			overflow = bin("||", overflow, bin("!=", bin(">>", id(sN), id(rN)), id(lN)))
		}
	case baseOp == "/" || baseOp == "%":
		zero := bin("==", id(rN), num(0))
		if unsigned {
			overflow = zero
		} else {
			minExpr := bin("-", bin("-", num(0), num(signedMax(t))), num(1))
			overflow = bin("||", zero,
				bin("&&", bin("==", id(lN), minExpr), bin("==", id(rN), negOne)))
		}
	case unsigned && baseOp == "+":
		overflow = bin("<", id(sN), id(lN))
	case unsigned && baseOp == "-":
		overflow = bin("<", id(lN), id(rN))
	case unsigned:
		overflow = bin("&&", bin("!=", id(lN), num(0)),
			bin("!=", bin("/", id(sN), id(lN)), id(rN)))
	case baseOp == "+":
		overflow = bin("&&",
			bin(">=", bin("^", id(lN), id(rN)), num(0)),
			bin("<", bin("^", id(sN), id(lN)), num(0)))
	case baseOp == "-":
		overflow = bin("&&",
			bin("<", bin("^", id(lN), id(rN)), num(0)),
			bin("<", bin("^", id(sN), id(lN)), num(0)))
	default:
		minExpr := bin("-", bin("-", num(0), num(signedMax(t))), num(1))
		overflow = bin("&&", bin("!=", id(lN), num(0)),
			bin("||",
				bin("!=", bin("/", id(sN), id(lN)), id(rN)),
				bin("&&", bin("==", id(lN), negOne), bin("==", id(rN), minExpr))))
	}

	block := &ast.BlockExpr{P: p, Stmts: []ast.Stmt{
		&ast.Var{P: p, Name: lN, Type: t, Init: n.Left},
		&ast.Var{P: p, Name: rN, Type: t, Init: n.Right},
		&ast.Var{P: p, Name: sN, Type: t, Init: bin(baseOp, id(lN), id(rN))},
	}, Tail: &ast.IfExpr{P: p, Cond: overflow,
		Then: id("None"),
		Else: &ast.Call{P: p, Callee: id("Some"), Args: []ast.Expr{id(sN)}},
	}}
	if c.checkAround(block, s, typedExpr{n.Left, t}, typedExpr{n.Right, t}) == nil {
		return nil
	}
	return block
}

// signedMax is the greatest value of the signed integer type t.
func signedMax(t ast.NumberType) int64 {
	return int64(1)<<(t.NormalWidth()-1) - 1
}

func (c *checker) buildCheckedCast(n *ast.DowncastExpr, src, dst ast.NumberType, s *scope) ast.Expr {
	c.checkedN++
	p := n.P
	vN := fmt.Sprintf("__cvt_v_%d", c.checkedN)
	tN := fmt.Sprintf("__cvt_t_%d", c.checkedN)
	id := func(name string) ast.Expr { return &ast.Ident{P: p, Name: name} }
	bin := func(op string, l, r ast.Expr) ast.Expr { return &ast.Binary{P: p, Op: op, Left: l, Right: r} }
	zero := func() ast.Expr { return &ast.NumberLit{P: p, Value: 0} }
	fits := bin("==", &ast.CastExpr{P: p, Inner: id(tN), Target: src}, id(vN))
	if src.IsSigned() && !dst.IsSigned() {
		fits = bin("&&", bin(">=", id(vN), zero()), fits)
	}
	if !src.IsSigned() && dst.IsSigned() {
		fits = bin("&&", bin(">=", id(tN), zero()), fits)
	}
	block := &ast.BlockExpr{P: p, Stmts: []ast.Stmt{
		&ast.Var{P: p, Name: vN, Type: src, Init: n.Inner},
		&ast.Var{P: p, Name: tN, Type: dst, Init: &ast.CastExpr{P: p, Inner: id(vN), Target: dst}},
	}, Tail: &ast.IfExpr{P: p, Cond: fits,
		Then: &ast.Call{P: p, Callee: id("Some"), Args: []ast.Expr{id(tN)}},
		Else: id("None"),
	}}
	if c.checkAround(block, s, typedExpr{n.Inner, src}) == nil {
		return nil
	}
	return block
}

// buildCheckedCharCast gives Some for a Unicode scalar value, and None for each other integer.
func (c *checker) buildCheckedCharCast(n *ast.DowncastExpr, src ast.NumberType, s *scope) ast.Expr {
	c.checkedN++
	p := n.P
	vN := fmt.Sprintf("__cvt_v_%d", c.checkedN)
	wN := fmt.Sprintf("__cvt_w_%d", c.checkedN)
	id := func(name string) ast.Expr { return &ast.Ident{P: p, Name: name} }
	bin := func(op string, l, r ast.Expr) ast.Expr { return &ast.Binary{P: p, Op: op, Left: l, Right: r} }
	lit := func(v int64) ast.Expr { return &ast.NumberLit{P: p, Value: v} }
	wide := ast.NumberType{Width: 64, Signed: src.IsSigned()}
	scalar := bin("&&", bin("<=", id(wN), lit(0x10FFFF)),
		bin("||", bin("<", id(wN), lit(0xD800)), bin(">", id(wN), lit(0xDFFF))))
	if src.IsSigned() {
		scalar = bin("&&", bin(">=", id(wN), lit(0)), scalar)
	}
	block := &ast.BlockExpr{P: p, Stmts: []ast.Stmt{
		&ast.Var{P: p, Name: vN, Type: src, Init: n.Inner},
		&ast.Var{P: p, Name: wN, Type: wide, Init: &ast.CastExpr{P: p, Inner: id(vN), Target: wide}},
	}, Tail: &ast.IfExpr{P: p, Cond: scalar,
		Then: &ast.Call{P: p, Callee: id("Some"), Args: []ast.Expr{&ast.CastExpr{P: p, Inner: id(wN), Target: ast.CharType{}}}},
		Else: id("None"),
	}}
	if c.checkAround(block, s, typedExpr{n.Inner, src}) == nil {
		return nil
	}
	return block
}

func (c *checker) tryConvertErrToDyn(n *ast.TryOp, srcEnum, retEnum ast.EnumType, s *scope) (ast.Expr, bool) {
	dt, ok := retEnum.Args[1].(ast.DynTraitType)
	if !ok {
		return nil, false
	}
	if !c.canBoxInto(dt, srcEnum.Args[1]) {
		return nil, false
	}
	c.tryConvN++
	tmp := fmt.Sprintf("__try_dyn_%d", c.tryConvN)
	okBind := fmt.Sprintf("__try_ok_%d", c.tryConvN)
	errBind := fmt.Sprintf("__try_err_%d", c.tryConvN)
	p := n.P
	resultDyn := ast.EnumType{Name: "Result", Args: []ast.Type{srcEnum.Args[0], dt}}
	mapMatch := &ast.MatchExpr{P: p, Tag: n.Inner, Arms: []*ast.MatchExprArm{
		{P: p, VariantName: "Ok", Bindings: []string{okBind},
			Body: &ast.Call{P: p, Callee: &ast.Ident{P: p, Name: "Ok"}, Args: []ast.Expr{&ast.Ident{P: p, Name: okBind}}}},
		{P: p, VariantName: "Err", Bindings: []string{errBind},
			Body: &ast.Call{P: p, Callee: &ast.Ident{P: p, Name: "Err"}, Args: []ast.Expr{
				&ast.CastExpr{P: p, Inner: &ast.Ident{P: p, Name: errBind}, Target: dt}}}},
	}}
	block := &ast.BlockExpr{P: p, Stmts: []ast.Stmt{
		&ast.Var{P: p, Name: tmp, Type: resultDyn, Init: mapMatch},
	}, Tail: &ast.TryOp{P: p, Inner: &ast.Ident{P: p, Name: tmp}}}
	if t := c.checkAround(block, s, typedExpr{n.Inner, srcEnum}); t == nil {
		return nil, false
	}
	return block, true
}

func (c *checker) tryResidualMsg(srcEnum ast.EnumType, srcRes, retRes ast.Type) string {
	sl, rl := srcRes.String(), retRes.String()
	if dt, ok := retRes.(ast.DynTraitType); ok {
		return fmt.Sprintf("`?` cannot box %s into %s: %s does not implement %s", sl, rl, sl, c.missingDynTraits(dt, srcRes))
	}
	return fmt.Sprintf("`?` on %s carrying %s but the surrounding function carries %s, and %s has no `from(%s)` constructor to convert it (core/convert's `impl From[%s] for %s`)",
		demangle(srcEnum.Name), sl, rl, rl, sl, sl, rl)
}

func (c *checker) tryConvertErrViaFrom(n *ast.TryOp, srcEnum, retEnum ast.EnumType, s *scope) (ast.Expr, bool) {
	srcErr := srcEnum.Args[1]
	fnErr := retEnum.Args[1]
	tn, ok := methodTypeName(fnErr)
	if !ok {
		return nil, false
	}
	switch fnErr.(type) {
	case ast.StructType, ast.EnumType:
	default:
		return nil, false
	}
	sig, ok := c.info.FuncSigs["__assoc_"+tn+"_from"]
	if impl, found := c.info.implForArgument(tn, "from", srcErr); found {
		sig, ok = c.info.FuncSigs[c.info.TraitMethods[impl+"."+tn+".from"]]
	}
	if !ok || len(sig.Params) != 1 || !ast.Equal(sig.Params[0], srcErr) || !ast.Equal(sig.Result, fnErr) {
		return nil, false
	}
	c.tryConvN++
	tmp := fmt.Sprintf("__try_from_%d", c.tryConvN)
	okBind := fmt.Sprintf("__try_ok_%d", c.tryConvN)
	errBind := fmt.Sprintf("__try_err_%d", c.tryConvN)
	p := n.P
	resultConv := ast.EnumType{Name: "Result", Args: []ast.Type{srcEnum.Args[0], fnErr}}
	fromCall := &ast.Call{P: p,
		Callee: &ast.FieldAccess{P: p, Target: &ast.Ident{P: p, Name: tn}, Field: "from"},
		Args:   []ast.Expr{&ast.Ident{P: p, Name: errBind}}}
	mapMatch := &ast.MatchExpr{P: p, Tag: n.Inner, Arms: []*ast.MatchExprArm{
		{P: p, VariantName: "Ok", Bindings: []string{okBind},
			Body: &ast.Call{P: p, Callee: &ast.Ident{P: p, Name: "Ok"}, Args: []ast.Expr{&ast.Ident{P: p, Name: okBind}}}},
		{P: p, VariantName: "Err", Bindings: []string{errBind},
			Body: &ast.Call{P: p, Callee: &ast.Ident{P: p, Name: "Err"}, Args: []ast.Expr{fromCall}}},
	}}
	block := &ast.BlockExpr{P: p, Stmts: []ast.Stmt{
		&ast.Var{P: p, Name: tmp, Type: resultConv, Init: mapMatch},
	}, Tail: &ast.TryOp{P: p, Inner: &ast.Ident{P: p, Name: tmp}}}
	if t := c.checkAround(block, s, typedExpr{n.Inner, srcEnum}); t == nil {
		return nil, false
	}
	return block, true
}

func (c *checker) compositeOpOverload(n *ast.Binary, lt, rt ast.Type, s *scope) (ast.Type, bool) {
	if lt == nil || !ast.Equal(lt, rt) {
		return nil, false
	}
	opMethod := arithOpMethod[n.Op]
	lanes, isVec := c.genericVec(lt)
	if pt, ok := lt.(ast.ParamType); ok || isVec {
		if opMethod == "" {
			return nil, false
		}
		if isVec && len(lanes) == 0 {
			return lt, true
		}
		found := false
		if isVec {
			_, _, found = c.resolveTraitMethodForVec(lanes, lt, opMethod)
		} else {
			_, _, found = c.resolveTraitMethodForParam(pt.Name, opMethod)
		}
		if !found {
			return nil, false
		}
		call := &ast.Call{Callee: &ast.FieldAccess{Target: n.Left, Field: opMethod}, Args: []ast.Expr{n.Right}}
		rtt := c.checkAround(call, s, typedExpr{n.Left, lt}, typedExpr{n.Right, rt})
		n.ArithCall = call
		return rtt, true
	}
	switch lt.(type) {
	case ast.StructType, ast.EnumType:
	default:
		return nil, false
	}
	tn, _ := methodTypeName(lt)
	if c.implementsNamed(lt, arithOpTrait[opMethod]) {
		call := &ast.Call{Callee: &ast.FieldAccess{Target: n.Left, Field: opMethod}, Args: []ast.Expr{n.Right}}
		rtt := c.checkAround(call, s, typedExpr{n.Left, lt}, typedExpr{n.Right, rt})
		n.ArithCall = call
		return rtt, true
	}
	c.errfCode(n.P, "E009", "operator %q is not defined for %s — %s", n.Op, lt, opTraitHint(tn, opMethod))
	return lt, true
}

func (c *checker) resolveProj(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.ProjType:
		base := c.resolveProj(x.Base)
		if tn, ok := methodTypeName(base); ok {
			if m, ok := c.info.AssocBindings[tn]; ok {
				if bound, ok := m[x.Name]; ok {
					return c.resolveProj(c.substAssocBinding(tn, x.Name, bound, base))
				}
			}
		}
		return ast.ProjType{Base: base, Name: x.Name}
	case ast.ArrayType:
		return ast.ArrayType{Elem: c.resolveProj(x.Elem)}
	case ast.SliceType:
		return ast.SliceType{Elem: c.resolveProj(x.Elem)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = c.resolveProj(x.Elems[i])
		}
		return out
	case ast.StructType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = c.resolveProj(x.Args[i])
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.EnumType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = c.resolveProj(x.Args[i])
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case *ast.FuncType:
		out := &ast.FuncType{Result: c.resolveProj(x.Result), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, c.resolveProj(p))
		}
		return out
	}
	return t
}

func (c *checker) substAssocBinding(typeName, assoc string, bound, base ast.Type) ast.Type {
	pat, ok := c.info.AssocBindingPattern[typeName][assoc]
	if !ok {
		return bound
	}
	psub := map[string]ast.Type{}
	if !c.unifyType(pat, base, psub) || len(psub) == 0 {
		return bound
	}
	return substByName(bound, psub)
}

func (c *checker) resolveProjWithSub(t ast.Type, sub map[string]ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.ProjType:
		base := c.resolveProjWithSub(x.Base, sub)
		if p, ok := base.(ast.ParamType); ok {
			if bound, isBound := sub[p.Name]; isBound {
				base = bound
			}
		}
		return c.resolveProj(ast.ProjType{Base: base, Name: x.Name})
	case ast.ArrayType:
		return ast.ArrayType{Elem: c.resolveProjWithSub(x.Elem, sub)}
	case ast.SliceType:
		return ast.SliceType{Elem: c.resolveProjWithSub(x.Elem, sub)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = c.resolveProjWithSub(x.Elems[i], sub)
		}
		return out
	case ast.StructType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = c.resolveProjWithSub(x.Args[i], sub)
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.EnumType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = c.resolveProjWithSub(x.Args[i], sub)
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case *ast.FuncType:
		out := &ast.FuncType{Result: c.resolveProjWithSub(x.Result, sub), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, pp := range x.Params {
			out.Params = append(out.Params, c.resolveProjWithSub(pp, sub))
		}
		return out
	}
	return t
}

func (c *checker) resolveProjWith(t ast.Type, bindings map[string]ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.ProjType:
		if b, ok := bindings[x.Name]; ok {
			rest := make(map[string]ast.Type, len(bindings))
			for k, v := range bindings {
				if k != x.Name {
					rest[k] = v
				}
			}
			return c.resolveProjWith(b, rest)
		}
		return ast.ProjType{Base: c.resolveProjWith(x.Base, bindings), Name: x.Name}
	case ast.ArrayType:
		return ast.ArrayType{Elem: c.resolveProjWith(x.Elem, bindings)}
	case ast.SliceType:
		return ast.SliceType{Elem: c.resolveProjWith(x.Elem, bindings)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = c.resolveProjWith(x.Elems[i], bindings)
		}
		return out
	case ast.StructType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = c.resolveProjWith(x.Args[i], bindings)
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.EnumType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = c.resolveProjWith(x.Args[i], bindings)
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case *ast.FuncType:
		out := &ast.FuncType{Result: c.resolveProjWith(x.Result, bindings), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, c.resolveProjWith(p, bindings))
		}
		return out
	}
	return t
}

func (c *checker) resolveProjections(prog *ast.Program) {
	if len(c.info.AssocBindings) == 0 {
		return
	}
	for name, sig := range c.info.FuncSigs {
		c.info.FuncSigs[name] = c.resolveProj(sig).(*ast.FuncType)
	}
	for _, fn := range prog.Funcs {
		fn.ReturnType = c.resolveProj(fn.ReturnType)
		for i := range fn.Params {
			fn.Params[i].Type = c.resolveProj(fn.Params[i].Type)
		}
		if fn.Receiver != nil {
			fn.Receiver.Type = c.resolveProj(fn.Receiver.Type)
		}
		if fn.Body != nil {
			c.resolveProjInBlock(fn.Body)
		}
	}
}

func (c *checker) resolveProjInBlock(b *ast.Block) {
	if b == nil {
		return
	}
	for _, st := range b.Stmts {
		c.resolveProjInStmt(st)
	}
}

func (c *checker) resolveProjInStmt(s ast.Stmt) {
	switch x := s.(type) {
	case *ast.Var:
		if x.Type != nil {
			x.Type = c.resolveProj(x.Type)
		}
		c.resolveProjInExpr(x.Init)
	case *ast.ExprStmt:
		c.resolveProjInExpr(x.Expr)
	case *ast.Return:
		c.resolveProjInExpr(x.Value)
	case *ast.Block:
		c.resolveProjInBlock(x)
	case *ast.If:
		c.resolveProjInExpr(x.Cond)
		c.resolveProjInStmt(x.Then)
		if x.Else != nil {
			c.resolveProjInStmt(x.Else)
		}
	case *ast.While:
		c.resolveProjInExpr(x.Cond)
		c.resolveProjInStmt(x.Body)
	case *ast.Loop:
		c.resolveProjInStmt(x.Body)
	case *ast.For:
		if x.Init != nil {
			c.resolveProjInStmt(x.Init)
		}
		c.resolveProjInExpr(x.Cond)
		if x.Step != nil {
			c.resolveProjInStmt(x.Step)
		}
		c.resolveProjInStmt(x.Body)
	case *ast.Match:
		c.resolveProjInExpr(x.Tag)
		for _, arm := range x.Arms {
			for i := range arm.BindingTypes {
				if arm.BindingTypes[i] != nil {
					arm.BindingTypes[i] = c.resolveProj(arm.BindingTypes[i])
				}
			}
			c.resolveProjInBlock(arm.Body)
		}
	}
}

func (c *checker) resolveProjInExpr(e ast.Expr) {
	switch x := e.(type) {
	case nil:
		return
	case *ast.CastExpr:
		x.Target = c.resolveProj(x.Target)
		c.resolveProjInExpr(x.Inner)
	case *ast.Assign:
		c.resolveProjInExpr(x.Target)
		c.resolveProjInExpr(x.Value)
	case *ast.Lambda:
		for i := range x.Params {
			x.Params[i].Type = c.resolveProj(x.Params[i].Type)
		}
		x.ReturnType = c.resolveProj(x.ReturnType)
		c.resolveProjInBlock(x.Body)
	case *ast.Binary:
		c.resolveProjInExpr(x.Left)
		c.resolveProjInExpr(x.Right)
	case *ast.Unary:
		c.resolveProjInExpr(x.Operand)
	case *ast.Call:
		c.resolveProjInExpr(x.Callee)
		for _, a := range x.Args {
			c.resolveProjInExpr(a)
		}
	case *ast.Index:
		c.resolveProjInExpr(x.Array)
		c.resolveProjInExpr(x.Idx)
	case *ast.FieldAccess:
		c.resolveProjInExpr(x.Target)
	}
}

func substByName(t ast.Type, sub map[string]ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.StructType:
		if len(x.Args) == 0 {
			if v, ok := sub[x.Name]; ok {
				return v
			}
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = substByName(x.Args[i], sub)
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.EnumType:
		if len(x.Args) == 0 {
			if v, ok := sub[x.Name]; ok {
				return v
			}
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = substByName(x.Args[i], sub)
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.ParamType:
		if v, ok := sub[x.Name]; ok {
			return v
		}
		return x
	case ast.ArrayType:
		return ast.ArrayType{Elem: substByName(x.Elem, sub)}
	case ast.SliceType:
		return ast.SliceType{Elem: substByName(x.Elem, sub)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = substByName(x.Elems[i], sub)
		}
		return out
	case *ast.FuncType:
		out := &ast.FuncType{Result: substByName(x.Result, sub), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, substByName(p, sub))
		}
		return out
	case ast.ProjType:
		return ast.ProjType{Base: substByName(x.Base, sub), Name: x.Name}
	case ast.DynTraitType:
		return x.MapArgs(func(a ast.Type) ast.Type { return substByName(a, sub) })
	}
	return t
}

func BoundErrors(info *Info, fn *ast.FuncDecl, args []ast.Type, pos ast.Position) []error {
	if info == nil || fn == nil || len(fn.Bounds) == 0 {
		return nil
	}
	sub := make(map[string]ast.Type, len(fn.TypeParams))
	tpSet := make(map[string]bool, len(fn.TypeParams))
	for i, name := range fn.TypeParams {
		tpSet[name] = true
		if i < len(args) {
			sub[name] = args[i]
		}
	}
	c := &checker{info: info}
	c.checkTypeArgBounds(fn, args, sub, tpSet, pos)
	return c.errors
}

// boundSite names the generic function in a bound diagnostic.
func boundSite(fn *ast.FuncDecl) string {
	if fn.MethodRecv != "" {
		return demangle(fn.MethodRecv) + "." + fn.MethodSimpleName
	}
	return demangle(fn.Name)
}

func (c *checker) errUnimplementedBound(pos ast.Position, fn *ast.FuncDecl, tp string, arg ast.Type, trait string) {
	c.errfCode(pos, "E021",
		"type argument %s = %s does not implement trait %s required by %s",
		tp, demangle(arg.String()), demangle(trait), boundSite(fn))
}

func (c *checker) checkTypeArgBounds(genericFn *ast.FuncDecl, args []ast.Type, sub map[string]ast.Type, tpSet map[string]bool, pos ast.Position) {
	for i, tp := range genericFn.TypeParams {
		if pt, isParam := args[i].(ast.ParamType); isParam {
			c.checkParamArgBounds(genericFn, tp, pt, pos)
			continue
		}
		for bi, traitName := range genericFn.Bounds[tp] {
			tn, ok := receiverNamespace(args[i])
			site := boundSite(genericFn)
			dynAt := -1
			if d, isDyn := args[i].(ast.DynTraitType); isDyn {
				for k, name := range d.Traits {
					if name == traitName {
						dynAt = k
					}
				}
			}
			if dynAt < 0 && (!ok || !c.implements(args[i], traitName)) {
				c.errUnimplementedBound(pos, genericFn, tp, args[i], traitName)
				continue
			}
			var boundArgs []ast.Type
			if ba := genericFn.BoundArgs[tp]; bi < len(ba) {
				boundArgs = ba[bi]
			}
			if len(boundArgs) > 0 {
				resolved := make([]ast.Type, len(boundArgs))
				for k, baT := range boundArgs {
					resolved[k] = substBoundArg(baT, tpSet, sub)
				}
				boundArgs = resolved
				var implArgs []ast.Type
				if d, isDyn := args[i].(ast.DynTraitType); isDyn && dynAt >= 0 {
					implArgs = d.ArgsFor(dynAt)
				} else {
					implArgs = c.implTraitArgsFor(traitName, tn, args[i])
				}
				another := slices.ContainsFunc(c.info.LaterImplTraitArgs[traitName][tn], func(later []ast.Type) bool {
					return typeArgsEqual(later, boundArgs)
				})
				if !another && !typeArgsEqual(implArgs, boundArgs) {
					c.errfCode(pos, "E021",
						"type argument %s = %s implements %s%s but the bound requires %s%s (in %s)",
						tp, demangle(args[i].String()), demangle(traitName), traitArgsStr(implArgs),
						demangle(traitName), traitArgsStr(boundArgs), site)
				}
			}
		}
	}
}

// checkParamArgBounds checks a type argument that is a type parameter of the
// enclosing function: its own bounds must provide each trait that tp requires.
func (c *checker) checkParamArgBounds(genericFn *ast.FuncDecl, tp string, arg ast.ParamType, pos ast.Position) {
	decl := c.typeParamDecl(arg.Name)
	if decl == nil {
		return
	}
	have := map[string]bool{}
	for _, r := range c.expandTraitRequirements(decl.Bounds[arg.Name], decl.BoundArgs[arg.Name], arg) {
		have[SimpleTraitName(r.name)] = true
	}
	for _, traitName := range genericFn.Bounds[tp] {
		if _, known := c.info.Traits[traitName]; !known && traitName != SendTrait {
			continue
		}
		if !have[SimpleTraitName(traitName)] {
			c.errfCode(pos, "E021",
				"type argument %s = %s does not implement trait %s required by %s: add the bound [%s: %s]",
				tp, arg.Name, demangle(traitName), boundSite(genericFn), arg.Name, demangle(traitName))
		}
	}
}

// unresolvedImpl records that typeName has an impl or a derive of the unknown
// trait `trait`.
func (c *checker) unresolvedImpl(trait, typeName string) {
	simple := SimpleTraitName(trait)
	if i := strings.LastIndex(simple, "."); i >= 0 {
		simple = simple[i+1:]
	}
	if c.info.UnresolvedImpls == nil {
		c.info.UnresolvedImpls = map[string]map[string]bool{}
	}
	if c.info.UnresolvedImpls[simple] == nil {
		c.info.UnresolvedImpls[simple] = map[string]bool{}
	}
	c.info.UnresolvedImpls[simple][typeName] = true
}

// unresolvedNamed reports whether t has an impl or a derive of an unknown
// trait whose simple name is name.
func (c *checker) unresolvedNamed(t ast.Type, name string) bool {
	tn, ok := receiverNamespace(t)
	return ok && c.info.UnresolvedImpls[name][tn]
}

// implementsNamed reports whether t implements a trait whose simple name is name.
func (c *checker) implementsNamed(t ast.Type, name string) bool {
	if c.unresolvedNamed(t, name) {
		return true
	}
	for trait := range c.info.Impls {
		if SimpleTraitName(trait) == name && c.implements(t, trait) {
			return true
		}
	}
	return false
}

// implements reports whether t implements trait. A parametric impl such as
// impl[T: Eq] Eq for T[] covers t only when the parts of t bound to its type
// parameters implement their bounds in turn.
func (c *checker) implements(t ast.Type, trait string) bool {
	return c.implementsWithin(t, trait, nil)
}

// implementsWithin is implements in the impl `in`, whose bounds give its type
// parameters their traits. With no impl, a type parameter has each trait.
func (c *checker) implementsWithin(t ast.Type, trait string, in *ast.ImplDecl) bool {
	if trait == SendTrait {
		return c.sendUnsafeReason(t, nil, map[string]bool{}) == ""
	}
	if param, isParam := t.(ast.ParamType); isParam {
		return in == nil || slices.ContainsFunc(c.expandTraitRequirements(in.Bounds[param.Name], in.BoundArgs[param.Name], t),
			func(r traitRequirement) bool { return r.name == trait })
	}
	if d, isDyn := t.(ast.DynTraitType); isDyn && slices.Contains(d.Traits, trait) {
		return true
	}
	tn, ok := receiverNamespace(t)
	return ok && c.info.Impls[trait][tn] && c.implCovers(t, trait, in)
}

// implBoundsHold reports whether t's impl of trait covers t: the impl's type
// binds to t, and the parts of t meet the bounds of the impl. impl Show for
// Box[i32] does not cover Box[string]. An impl for str or string covers both.
func (c *checker) implBoundsHold(t ast.Type, trait string) bool {
	return c.implCovers(t, trait, nil)
}

// implCovers is implBoundsHold in the impl `in`: see implementsWithin.
func (c *checker) implCovers(t ast.Type, trait string, in *ast.ImplDecl) bool {
	tn, _ := receiverNamespace(t)
	impl := c.info.ImplDecls[trait][tn]
	if impl == nil {
		return true
	}
	params := make(map[string]bool, len(impl.TypeParams))
	for _, tp := range impl.TypeParams {
		params[tp] = true
	}
	sub := map[string]ast.Type{}
	if !isStringLike(impl.Type) || !isStringLike(t) {
		if !UnifyImplType(c.normalizeEnumKinds(impl.Type), c.normalizeEnumKinds(t), params, sub) {
			return false
		}
	}
	for tp, traits := range impl.Bounds {
		part, bound := sub[tp]
		for _, bt := range traits {
			if bound && !c.implementsWithin(part, bt, in) {
				return false
			}
		}
	}
	return true
}

// UnifyImplType binds the type parameters params of an impl's type pattern
// to the parts of concrete, and reports whether the two match.
func UnifyImplType(pattern, concrete ast.Type, params map[string]bool, sub map[string]ast.Type) bool {
	switch p := pattern.(type) {
	case ast.ParamType:
		if params[p.Name] {
			if ex, ok := sub[p.Name]; ok {
				return ast.Equal(ex, concrete)
			}
			sub[p.Name] = concrete
			return true
		}
		return ast.Equal(pattern, concrete)
	case ast.StructType:
		if len(p.Args) == 0 && params[p.Name] {
			if ex, ok := sub[p.Name]; ok {
				return ast.Equal(ex, concrete)
			}
			sub[p.Name] = concrete
			return true
		}
		c, ok := concrete.(ast.StructType)
		if !ok || c.Name != p.Name || len(c.Args) != len(p.Args) {
			return false
		}
		for i := range p.Args {
			if !UnifyImplType(p.Args[i], c.Args[i], params, sub) {
				return false
			}
		}
		return true
	case ast.EnumType:
		c, ok := concrete.(ast.EnumType)
		if !ok || c.Name != p.Name || len(c.Args) != len(p.Args) {
			return false
		}
		for i := range p.Args {
			if !UnifyImplType(p.Args[i], c.Args[i], params, sub) {
				return false
			}
		}
		return true
	case ast.ArrayType:
		c, ok := concrete.(ast.ArrayType)
		return ok && UnifyImplType(p.Elem, c.Elem, params, sub)
	case ast.SliceType:
		c, ok := concrete.(ast.SliceType)
		return ok && UnifyImplType(p.Elem, c.Elem, params, sub)
	case ast.TupleType:
		c, ok := concrete.(ast.TupleType)
		if !ok || len(c.Elems) != len(p.Elems) {
			return false
		}
		for i := range p.Elems {
			if !UnifyImplType(p.Elems[i], c.Elems[i], params, sub) {
				return false
			}
		}
		return true
	}
	return ast.Equal(pattern, concrete)
}

func (c *checker) implTraitArgsFor(traitName, tn string, ct ast.Type) []ast.Type {
	implArgs := c.info.ImplTraitArgs[traitName][tn]
	if len(implArgs) == 0 {
		return implArgs
	}
	pat, ok := c.info.ImplForPattern[traitName][tn]
	if !ok {
		return implArgs
	}
	psub := map[string]ast.Type{}
	if !c.unifyType(pat, ct, psub) || len(psub) == 0 {
		return implArgs
	}
	out := make([]ast.Type, len(implArgs))
	for k := range implArgs {
		out[k] = substByName(implArgs[k], psub)
	}
	return out
}

func typeArgsEqual(a, b []ast.Type) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !ast.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func normalizeParamRefs(t ast.Type, tpSet map[string]bool) ast.Type {
	switch b := t.(type) {
	case ast.StructType:
		if len(b.Args) == 0 {
			if tpSet[b.Name] {
				return ast.ParamType{Name: b.Name}
			}
			return t
		}
		na := make([]ast.Type, len(b.Args))
		for i := range b.Args {
			na[i] = normalizeParamRefs(b.Args[i], tpSet)
		}
		b.Args = na
		return b
	case ast.EnumType:
		na := make([]ast.Type, len(b.Args))
		for i := range b.Args {
			na[i] = normalizeParamRefs(b.Args[i], tpSet)
		}
		b.Args = na
		return b
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(b.Elems))}
		for i := range b.Elems {
			out.Elems[i] = normalizeParamRefs(b.Elems[i], tpSet)
		}
		return out
	case ast.ArrayType:
		return ast.ArrayType{Elem: normalizeParamRefs(b.Elem, tpSet)}
	case ast.SliceType:
		return ast.SliceType{Elem: normalizeParamRefs(b.Elem, tpSet)}
	case *ast.FuncType:
		out := &ast.FuncType{Result: normalizeParamRefs(b.Result, tpSet), ParamOwn: b.ParamOwn, ResultOwn: b.ResultOwn, Once: b.Once}
		for _, p := range b.Params {
			out.Params = append(out.Params, normalizeParamRefs(p, tpSet))
		}
		return out
	}
	return t
}

func bindBoundParam(boundArg, implArg ast.Type, tpSet map[string]bool, sub map[string]ast.Type) bool {
	bind := func(name string) bool {
		if !tpSet[name] {
			return false
		}
		existing, done := sub[name]
		if !done {
			sub[name] = implArg
			return true
		}
		if en, ok := existing.(ast.NumberType); ok && en.Polymorphic {
			if an, ok := implArg.(ast.NumberType); ok && !an.Polymorphic {
				sub[name] = implArg
				return true
			}
		}
		return false
	}
	switch b := boundArg.(type) {
	case ast.ParamType:
		return bind(b.Name)
	case ast.StructType:
		if len(b.Args) == 0 {
			return bind(b.Name)
		}
		if it, ok := implArg.(ast.StructType); ok && len(it.Args) == len(b.Args) {
			changed := false
			for i := range b.Args {
				if bindBoundParam(b.Args[i], it.Args[i], tpSet, sub) {
					changed = true
				}
			}
			return changed
		}
	}
	return false
}

func substBoundArg(t ast.Type, tpSet map[string]bool, sub map[string]ast.Type) ast.Type {
	switch b := t.(type) {
	case ast.ParamType:
		if tpSet[b.Name] {
			if v, ok := sub[b.Name]; ok {
				return v
			}
		}
	case ast.StructType:
		if len(b.Args) == 0 {
			if tpSet[b.Name] {
				if v, ok := sub[b.Name]; ok {
					return v
				}
			}
			return t
		}
		na := make([]ast.Type, len(b.Args))
		for i := range b.Args {
			na[i] = substBoundArg(b.Args[i], tpSet, sub)
		}
		b.Args = na
		return b
	}
	return t
}

func traitArgsStr(args []ast.Type) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = demangle(a.String())
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func substituteType(t ast.Type, sub map[string]ast.Type) ast.Type {
	if t == nil {
		return nil
	}
	switch x := t.(type) {
	case ast.ParamType:
		if v, ok := sub[x.Name]; ok {
			return v
		}
		return x
	case ast.EnumType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = substituteType(x.Args[i], sub)
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.StructType:
		if len(x.Args) == 0 {
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = substituteType(x.Args[i], sub)
		}
		if lanes, ok := vecLanes(args); ok && x.Name == "Vec" {
			return lanes
		}
		return ast.StructType{Name: x.Name, Args: args}
	case ast.ArrayType:
		return ast.ArrayType{Elem: substituteType(x.Elem, sub)}
	case ast.SliceType:
		return ast.SliceType{Elem: substituteType(x.Elem, sub)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = substituteType(x.Elems[i], sub)
		}
		return out
	case *ast.FuncType:
		out := &ast.FuncType{Result: substituteType(x.Result, sub), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, substituteType(p, sub))
		}
		return out
	case ast.ProjType:
		return ast.ProjType{Base: substituteType(x.Base, sub), Name: x.Name}
	case ast.DynTraitType:
		return x.MapArgs(func(a ast.Type) ast.Type { return substituteType(a, sub) })
	}
	return t
}

func isBareParam(t ast.Type) bool {
	_, ok := t.(ast.ParamType)
	return ok
}

// signedOperand is e without its unary signs.
func signedOperand(e ast.Expr) ast.Expr {
	for {
		u, ok := e.(*ast.Unary)
		if !ok || u.Op != "-" && u.Op != "+" {
			return e
		}
		e = u.Operand
	}
}

func namedTypeArity(t ast.Type) (string, int, bool) {
	switch v := t.(type) {
	case ast.EnumType:
		return v.Name, len(v.Args), true
	case ast.StructType:
		return v.Name, len(v.Args), true
	}
	return "", 0, false
}

// takeSettledParts is have, where each open number part takes the type that
// from settles. The two types are equal, and ast.Equal does not see an open
// part. An open float does not take an integer type.
func takeSettledParts(have, from ast.Type) ast.Type {
	paths, ok := numberPartPaths(have, from, nil)
	if !ok {
		return have
	}
	for _, path := range paths {
		w, h := typeAt(from, path), typeAt(have, path)
		if isPolymorphicNumeric(h) && !isPolymorphicNumeric(w) && !(isFloat(h) && isInteger(w)) {
			have = withTypeAt(have, path, w)
		}
	}
	return have
}

func (c *checker) unifyType(expected, actual ast.Type, sub map[string]ast.Type) bool {
	if expected == nil || actual == nil {
		return false
	}
	if p, ok := expected.(ast.ParamType); ok {
		if existing, bound := sub[p.Name]; bound {
			// A typed argument decides a type parameter that an open literal bound.
			if isPolymorphicNumeric(existing) && !isPolymorphicNumeric(actual) && !c.seededParams[p.Name] {
				_, eFloat := existing.(ast.FloatType)
				_, aFloat := actual.(ast.FloatType)
				_, aInt := actual.(ast.NumberType)
				if eFloat && aFloat || !eFloat && aInt {
					sub[p.Name] = actual
					return true
				}
			}
			if ast.Equal(existing, actual) {
				if !c.seededParams[p.Name] {
					sub[p.Name] = takeSettledParts(existing, actual)
				}
				return true
			}
			// A typed argument decides the open number parts that a composite literal bound.
			if !c.seededParams[p.Name] && holdsPolymorphicNumeric(existing) && openPartsTake(existing, actual) {
				sub[p.Name] = actual
				return true
			}
			if e, ok := existing.(ast.EnumType); ok {
				if a, ok := actual.(ast.EnumType); ok {
					if merged, ok := mergeEnumInference(e, a); ok {
						if c.writtenParams[p.Name] {
							return ast.Equal(merged, existing)
						}
						sub[p.Name] = merged
						return true
					}
				}
			}
			// An integer literal binds a type parameter only where no other argument does.
			if en, ok := existing.(ast.NumberType); ok && en.Polymorphic && !c.seededParams[p.Name] {
				switch a := actual.(type) {
				case ast.NumberType:
					if !a.Polymorphic {
						sub[p.Name] = actual
					}
					return true
				case ast.FloatType:
					sub[p.Name] = actual
					return true
				}
			}
			if _, ok := existing.(ast.FloatType); ok && isPolymorphicNumeric(actual) {
				return true
			}
			// Literal and open parts join with the parts that the other arguments bound.
			if holdsPolymorphicNumeric(existing) || holdsPolymorphicNumeric(actual) || c.joinsAtOpenPart(existing) || c.joinsAtOpenPart(actual) {
				if j := unifyIfArms(existing, actual); j != nil && (ast.Equal(j, existing) || !c.seededParams[p.Name] && !c.writtenParams[p.Name]) {
					sub[p.Name] = j
					return true
				}
			}
			en, ea, eok := namedTypeArity(existing)
			an, aa, aok := namedTypeArity(actual)
			if eok && aok && en == an {
				if aa == 0 {
					return true
				}
				if ea == 0 && !c.writtenParams[p.Name] {
					sub[p.Name] = actual
					return true
				}
			}
			return false
		}
		sub[p.Name] = actual
		return true
	}
	if e, ok := expected.(ast.EnumType); ok {
		a, ok := actual.(ast.EnumType)
		if !ok || a.Name != e.Name {
			return false
		}
		if len(a.Args) == 0 && len(e.Args) > 0 {
			return true
		}
		if len(a.Args) != len(e.Args) {
			return false
		}
		for i := range e.Args {
			if unboundEnumArg(a.Args[i]) {
				continue
			}
			if !c.unifyType(e.Args[i], a.Args[i], sub) {
				return false
			}
		}
		return true
	}
	if e, ok := expected.(ast.StructType); ok {
		if l, ok := actual.(ast.LanesType); ok && c.isBuiltinVec(e.Name, e.Args) {
			return c.unifyType(e.Args[0], ast.ConstArg{Value: int64(l.Lanes())}, sub) && c.unifyType(e.Args[1], l.Elem(), sub)
		}
		a, ok := actual.(ast.StructType)
		if !ok || a.Name != e.Name || len(a.Args) != len(e.Args) {
			return false
		}
		for i := range e.Args {
			if !c.unifyType(e.Args[i], a.Args[i], sub) {
				return false
			}
		}
		return true
	}
	if e, ok := expected.(ast.ArrayType); ok {
		a, ok := actual.(ast.ArrayType)
		return ok && (a.Elem == nil || c.unifyType(e.Elem, a.Elem, sub))
	}
	if e, ok := expected.(ast.SliceType); ok {
		a, ok := actual.(ast.SliceType)
		return ok && c.unifyType(e.Elem, a.Elem, sub)
	}
	if e, ok := expected.(ast.TupleType); ok {
		a, ok := actual.(ast.TupleType)
		if !ok || len(e.Elems) != len(a.Elems) {
			return false
		}
		for i := range e.Elems {
			if !c.unifyType(e.Elems[i], a.Elems[i], sub) {
				return false
			}
		}
		return true
	}
	if e, ok := expected.(*ast.FuncType); ok {
		a, ok := actual.(*ast.FuncType)
		if !ok || len(e.Params) != len(a.Params) {
			return false
		}
		for i := range e.Params {
			if e.OwnAt(i) != a.OwnAt(i) && !definitelyScalar(a.Params[i]) {
				return false
			}
			if !c.unifyType(e.Params[i], a.Params[i], sub) {
				return false
			}
		}
		return c.unifyType(e.Result, a.Result, sub) && (!e.ResultOwn || a.ResultOwn)
	}
	if e, ok := expected.(ast.DynTraitType); ok {
		a, ok := actual.(ast.DynTraitType)
		if !ok || !slices.Equal(e.Traits, a.Traits) || len(e.Args) != len(a.Args) || len(e.AssocBindings) != len(a.AssocBindings) {
			return false
		}
		for i := range e.Args {
			if len(e.Args[i]) != len(a.Args[i]) {
				return false
			}
			for j := range e.Args[i] {
				if !c.unifyType(e.Args[i][j], a.Args[i][j], sub) {
					return false
				}
			}
		}
		for i := range e.AssocBindings {
			if len(e.AssocBindings[i]) != len(a.AssocBindings[i]) {
				return false
			}
			for j, eb := range e.AssocBindings[i] {
				ab := a.AssocBindings[i][j]
				if eb.Name != ab.Name || !c.unifyType(eb.Type, ab.Type, sub) {
					return false
				}
			}
		}
		return true
	}
	return ast.Equal(expected, actual)
}

func unifyIfArms(a, b ast.Type) ast.Type {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if _, ok := a.(ast.NeverType); ok {
		return b
	}
	if _, ok := b.(ast.NeverType); ok {
		return a
	}
	// An open type argument, as in the W[_] of `W { o: Opt.None }`, takes the other type.
	if isUnbound(a) {
		return b
	}
	if isUnbound(b) {
		return a
	}
	// An empty map literal is the open Map, and a typed map gives it its types.
	if bareMap(a) && typedMap(b) {
		return b
	}
	if bareMap(b) && typedMap(a) {
		return a
	}
	if an, aok := a.(ast.NumberType); aok && an.Polymorphic {
		switch bt := b.(type) {
		case ast.NumberType:
			bt.Integral = bt.Integral || an.Integral && bt.Polymorphic
			return bt
		case ast.FloatType:
			if !an.Integral {
				return b
			}
		}
	}
	if bn, bok := b.(ast.NumberType); bok && bn.Polymorphic {
		switch a.(type) {
		case ast.NumberType:
			return a
		case ast.FloatType:
			if !bn.Integral {
				return a
			}
		}
	}
	if af, aok := a.(ast.FloatType); aok && af.Polymorphic {
		if _, ok := b.(ast.FloatType); ok {
			return b
		}
	}
	if bf, bok := b.(ast.FloatType); bok && bf.Polymorphic {
		if _, ok := a.(ast.FloatType); ok {
			return a
		}
	}
	ae, aok := a.(ast.EnumType)
	be, bok := b.(ast.EnumType)
	if aok && bok && ae.Name == be.Name {
		if merged, ok := mergeEnumInference(ae, be); ok {
			return merged
		}
	}
	if as, aok := a.(ast.StructType); aok {
		if bs, bok := b.(ast.StructType); bok && as.Name == bs.Name && len(as.Args) == len(bs.Args) && len(as.Args) > 0 {
			args := make([]ast.Type, len(as.Args))
			for i := range as.Args {
				if ast.Equal(as.Args[i], bs.Args[i]) {
					args[i] = as.Args[i]
					continue
				}
				u := unifyIfArms(as.Args[i], bs.Args[i])
				if u == nil {
					return nil
				}
				args[i] = u
			}
			return ast.StructType{Name: as.Name, Args: args}
		}
	}
	if at, aok := a.(ast.TupleType); aok {
		if bt, bok := b.(ast.TupleType); bok && len(at.Elems) == len(bt.Elems) {
			out := make([]ast.Type, len(at.Elems))
			for i := range at.Elems {
				u := unifyIfArms(at.Elems[i], bt.Elems[i])
				if u == nil {
					return nil
				}
				out[i] = u
			}
			return ast.TupleType{Elems: out}
		}
	}
	if aa, aok := a.(ast.ArrayType); aok && aa.Elem != nil {
		if ba, bok := b.(ast.ArrayType); bok && ba.Elem != nil {
			if u := unifyIfArms(aa.Elem, ba.Elem); u != nil {
				return ast.ArrayType{Elem: u}
			}
			return nil
		}
	}
	if as_, aok := a.(ast.SliceType); aok && as_.Elem != nil {
		if bs, bok := b.(ast.SliceType); bok && bs.Elem != nil {
			if u := unifyIfArms(as_.Elem, bs.Elem); u != nil {
				return ast.SliceType{Elem: u}
			}
			return nil
		}
	}
	if ast.Equal(a, b) {
		return a
	}
	if aa, aok := a.(ast.ArrayType); aok {
		if ba, bok := b.(ast.ArrayType); bok {
			if aa.Elem == nil {
				return ba
			}
			if ba.Elem == nil {
				return aa
			}
		}
	}
	if as_, aok := a.(ast.SliceType); aok {
		if bs, bok := b.(ast.SliceType); bok {
			if as_.Elem == nil {
				return bs
			}
			if bs.Elem == nil {
				return as_
			}
		}
	}
	return nil
}

func (c *checker) recordDynCoercion(e ast.Expr, dt ast.DynTraitType, concrete string, src ast.Type) {
	if c.info.DynCoercions == nil {
		c.info.DynCoercions = map[ast.Expr]DynCoercion{}
	}
	c.info.DynCoercions[e] = DynCoercion{Trait: dt.Trait0(), Traits: dt.Traits, Concrete: concrete, Type: src}
}

// BindTypeParams gives each type parameter in t its type in sub.
func BindTypeParams(t ast.Type, sub map[string]ast.Type) ast.Type { return substByName(t, sub) }

func (c *checker) maybeCoerceToDyn(dst ast.Type, holder *ast.Expr, srcType ast.Type, s *scope) ast.Type {
	if holder == nil || *holder == nil {
		return srcType
	}
	if dt, ok := dst.(ast.DynTraitType); ok {
		if _, isDyn := srcType.(ast.DynTraitType); !isDyn {
			tn, ok := receiverNamespace(srcType)
			if _, isParam := srcType.(ast.ParamType); (ok || isParam) && c.canBoxInto(dt, srcType) {
				c.recordDynCoercion(*holder, dt, tn, srcType)
			}
		}
		return srcType
	}
	if dtup, dok := dst.(ast.TupleType); dok {
		tl, isLit := (*holder).(*ast.TupleLit)
		stup, isTup := srcType.(ast.TupleType)
		if isLit && isTup && len(tl.Elems) == len(dtup.Elems) && len(stup.Elems) == len(dtup.Elems) {
			out := make([]ast.Type, len(stup.Elems))
			copy(out, stup.Elems)
			for i := range tl.Elems {
				out[i] = c.maybeCoerceToDyn(dtup.Elems[i], &tl.Elems[i], stup.Elems[i], s)
			}
			return ast.TupleType{Elems: out}
		}
		return srcType
	}
	du, dok := dst.(ast.EnumType)
	if !dok {
		return srcType
	}
	if call, ok := (*holder).(*ast.Call); ok {
		if id, idOk := call.Callee.(*ast.Ident); idOk {
			if dts, found := c.variantDynPayloadTypes(du, id.Name); found && len(dts) == len(call.Args) {
				var srcPayloads []ast.Type
				if se, seOk := srcType.(ast.EnumType); seOk {
					srcPayloads, _ = c.variantDynPayloadTypes(se, id.Name)
				}
				changed := false
				for i := range call.Args {
					dt, isDyn := dts[i].(ast.DynTraitType)
					if !isDyn {
						continue
					}
					if i < len(srcPayloads) {
						if _, srcDyn := srcPayloads[i].(ast.DynTraitType); srcDyn {
							continue
						}
					}
					if _, already := call.Args[i].(*ast.CastExpr); already {
						continue
					}
					call.Args[i] = &ast.CastExpr{P: call.Args[i].Pos(), Inner: call.Args[i], Target: dt}
					changed = true
				}
				if changed {
					return c.checkExpr(*holder, s)
				}
			}
		}
	}
	return srcType
}

func (c *checker) variantDynPayloadTypes(du ast.EnumType, variantName string) ([]ast.Type, bool) {
	ed, ok := c.info.Enums[du.Name]
	if !ok {
		return nil, false
	}
	for _, v := range ed.Variants {
		if v.Name != variantName {
			continue
		}
		out := make([]ast.Type, len(v.Payloads))
		for i, p := range v.Payloads {
			out[i] = p
			if pt, isParam := p.(ast.ParamType); isParam {
				for idx, tp := range ed.TypeParams {
					if tp == pt.Name && idx < len(du.Args) {
						out[i] = du.Args[idx]
						break
					}
				}
			}
		}
		return out, true
	}
	return nil, false
}

func (c *checker) inStdlibContext() bool {
	return c.current != nil && strings.HasPrefix(c.current.BodyModule(), "stdlib://")
}

func (c *checker) implementsAllDynTraits(dt ast.DynTraitType, tn string, src ast.Type) bool {
	for i, tr := range dt.Traits {
		if !c.info.Impls[tr][tn] || !c.implBoundsHold(src, tr) {
			return false
		}
		if want := dt.ArgsFor(i); len(want) > 0 {
			if !typeArgsEqual(c.implTraitArgsFor(tr, tn, src), want) {
				return false
			}
		}
		for _, b := range dt.AssocFor(i) {
			got, ok := c.info.AssocBindings[tn][b.Name]
			if !ok || !ast.Equal(got, b.Type) {
				return false
			}
		}
	}
	return true
}

func (c *checker) canBoxInto(dt ast.DynTraitType, src ast.Type) bool {
	param, isParam := src.(ast.ParamType)
	if !isParam {
		tn, ok := receiverNamespace(src)
		return ok && c.implementsAllDynTraits(dt, tn, src)
	}
	decl := c.typeParamDecl(param.Name)
	if decl == nil {
		return false
	}
	direct := decl.Bounds[param.Name]
	traits := c.expandTraits(direct)
	for i, trait := range dt.Traits {
		if !slices.Contains(traits, trait) {
			return false
		}
		if len(dt.AssocFor(i)) > 0 {
			return false
		}
		if want := dt.ArgsFor(i); len(want) > 0 {
			matched := false
			for j, bound := range direct {
				if args := decl.BoundArgs[param.Name]; bound == trait && j < len(args) && typeArgsEqual(args[j], want) {
					matched = true
				}
			}
			if !matched {
				return false
			}
		}
	}
	return true
}

func (c *checker) missingDynTraits(dt ast.DynTraitType, src ast.Type) string {
	if _, ok := receiverNamespace(src); !ok {
		if _, param := src.(ast.ParamType); !param {
			return demangle(dt.Trait0())
		}
	}
	var missing []string
	for i, tr := range dt.Traits {
		one := ast.NewDynTraitTypeFull([]string{tr}, [][]ast.Type{dt.ArgsFor(i)}, [][]ast.AssocBinding{dt.AssocFor(i)})
		if !c.canBoxInto(one, src) {
			missing = append(missing, demangle(tr))
		}
	}
	if len(missing) == 0 {
		return demangle(dt.Trait0())
	}
	return strings.Join(missing, " + ")
}

func (c *checker) argAssignable(want, got ast.Type, own bool) bool {
	if c.assignable(want, got) {
		return true
	}
	if own {
		return false
	}
	if isArrayViewLend(want, got) {
		return true
	}
	_, gotStr := got.(ast.StrType)
	_, wantString := want.(ast.StringType)
	return gotStr && wantString
}

func storesArgument(name string, i int) bool {
	switch name {
	case "__method_Array_push":
		return i == 1
	case "__method_Array_set":
		return i == 2
	case "__method_Map_set":
		return i == 1 || i == 2
	case "__method_Cell_set", "__method_Cell_replace":
		return i == 1
	}
	return false
}

// valueTakesBoundType settles the value e of a generic field or payload of type
// want once the other parts of the value bind each type parameter of want.
func (c *checker) valueTakesBoundType(e ast.Expr, want ast.Type, got *ast.Type, sub map[string]ast.Type) bool {
	resolved := substituteType(want, sub)
	if containsParamType(resolved) {
		return false
	}
	c.settleNumeric(e, resolved)
	*got = c.postSettleType(e, *got)
	return c.assignable(resolved, *got)
}

func (c *checker) argOK(arg *ast.Expr, want, got ast.Type, own bool) bool {
	if ft, ok := want.(ast.FloatType); ok && ft.Polymorphic && isInteger(got) && isPolymorphicNumeric(got) {
		// An integer literal is a float beside a float literal.
		c.promoteIntLiterals(*arg, want)
		return true
	}
	c.settleNumeric(*arg, want)
	got = c.postSettleType(*arg, got)
	if !c.argAssignable(want, got, own) || c.keepsBarePart(*arg, want, got) {
		return false
	}
	c.lendArrayAsView(arg, want, got, own)
	return true
}

// bindViewElem binds the parameters of a view field from an owned array that
// cannot fill it, so the refusal names the element type, not T.
func (c *checker) bindViewElem(want, got ast.Type, sub map[string]ast.Type) {
	if sl, ok := want.(ast.SliceType); ok {
		if arr, ok := got.(ast.ArrayType); ok && arr.Elem != nil {
			c.unifyType(sl.Elem, arr.Elem, sub)
		}
	}
}

type lentField struct {
	field         int
	expected, got ast.Type
}

func isArrayViewLend(want, got ast.Type) bool {
	sl, isView := want.(ast.SliceType)
	arr, isArray := got.(ast.ArrayType)
	return isView && isArray && arr.Elem != nil && ast.Equal(sl.Elem, arr.Elem)
}

func (c *checker) lendArrayAsView(arg *ast.Expr, want, got ast.Type, own bool) {
	if own || arg == nil || *arg == nil || !isArrayViewLend(want, got) {
		return
	}
	*arg = &ast.SliceExpr{P: (*arg).Pos(), Source: *arg, ElemType: got.(ast.ArrayType).Elem, Lent: true}
}

func (c *checker) unifyArrayArg(arg *ast.Expr, want, got ast.Type, sub map[string]ast.Type, own bool) bool {
	if c.unifyType(want, got, sub) {
		return true
	}
	if resolved := substituteType(want, sub); !containsParamType(resolved) {
		return c.argOK(arg, resolved, got, own)
	}
	if own {
		return false
	}
	sl, isView := want.(ast.SliceType)
	arr, isArray := got.(ast.ArrayType)
	if !isView || !isArray || arr.Elem == nil || !c.unifyType(sl.Elem, arr.Elem, sub) {
		return false
	}
	*arg = &ast.SliceExpr{P: (*arg).Pos(), Source: *arg, ElemType: arr.Elem, Lent: true}
	return true
}

func assignHint(want, got ast.Type) string {
	if h := dynElemHint(want, got); h != "" {
		return h
	}
	if _, gotStr := got.(ast.StrType); !gotStr {
		return ""
	}
	if _, wantString := want.(ast.StringType); !wantString {
		return ""
	}
	return " — `str` is a borrowed view of a string; add `.to_owned()` to copy it into an owned string"
}

func dynElemHint(want, got ast.Type) string {
	if _, direct := want.(ast.DynTraitType); direct {
		return ""
	}
	pos, ok := dynElemMismatch(want, got)
	if !ok {
		return ""
	}
	return fmt.Sprintf(" — %s is a trait object, and boxing one is a representation change that only happens at a direct coercion site, "+
		"never inside a container; rebuild it element by element (match / map the %s and coerce each payload)", pos, containerNoun(want))
}

func dynElemMismatch(want, got ast.Type) (string, bool) {
	switch w := want.(type) {
	case ast.DynTraitType:
		if _, gotDyn := got.(ast.DynTraitType); !gotDyn && got != nil {
			return w.String(), true
		}
	case ast.EnumType:
		g, ok := got.(ast.EnumType)
		if !ok || g.Name != w.Name || len(g.Args) != len(w.Args) {
			return "", false
		}
		for i := range w.Args {
			if p, found := dynElemMismatch(w.Args[i], g.Args[i]); found {
				return p, true
			}
		}
	case ast.TupleType:
		g, ok := got.(ast.TupleType)
		if !ok || len(g.Elems) != len(w.Elems) {
			return "", false
		}
		for i := range w.Elems {
			if p, found := dynElemMismatch(w.Elems[i], g.Elems[i]); found {
				return p, true
			}
		}
	}
	return "", false
}

func containerNoun(t ast.Type) string {
	if _, ok := t.(ast.TupleType); ok {
		return "tuple"
	}
	return "enum"
}

// cloneArgsAssignable reports whether dst and src are two monomorph clones
// of one generic enum, and each type argument of src goes to that of dst.
func (c *checker) cloneArgsAssignable(dst, src ast.Type) bool {
	de, dok := dst.(ast.EnumType)
	se, sok := src.(ast.EnumType)
	if !dok || !sok {
		return false
	}
	dd, sd := c.info.Enums[de.Name], c.info.Enums[se.Name]
	if dd == nil || sd == nil || dd.Generic == "" || dd.Generic != sd.Generic || len(dd.GenericArgs) != len(sd.GenericArgs) {
		return false
	}
	for i := range dd.GenericArgs {
		if !c.assignableWith(dd.GenericArgs[i], sd.GenericArgs[i], false) {
			return false
		}
	}
	return true
}

func (c *checker) assignable(dst, src ast.Type) bool {
	return c.assignableWith(dst, src, true)
}

func (c *checker) assignableWith(dst, src ast.Type, dynBox bool) bool {
	if ast.Equal(dst, src) {
		return true
	}
	if c.holdsUnknownType(dst) || c.holdsUnknownType(src) {
		// An unknown part fits the part at its place.
		dst = c.fillUnknownParts(dst, src)
		src = c.fillUnknownParts(src, dst)
		if ast.Equal(dst, src) {
			return true
		}
	}
	if d, ok := dst.(*ast.FuncType); ok {
		s, ok := src.(*ast.FuncType)
		if !ok || len(d.Params) != len(s.Params) || d.ResultOwn && !s.ResultOwn || s.Once && !d.Once {
			return false
		}
		for i := range d.Params {
			// A parameter with no type has an error of its own.
			if d.OwnAt(i) != s.OwnAt(i) || d.Params[i] != nil && s.Params[i] != nil && !ast.Equal(d.Params[i], s.Params[i]) {
				return false
			}
		}
		return c.assignableWith(d.Result, s.Result, false)
	}
	if dynBox && ast.LosslessWiden(src, dst) {
		return true
	}
	if _, ok := src.(ast.NeverType); ok {
		return true
	}
	if _, ok := dst.(ast.StrType); ok {
		_, srcIsString := src.(ast.StringType)
		return srcIsString
	}
	if _, ok := src.(ast.StrType); ok {
		return false
	}
	if dt, ok := dst.(ast.DynTraitType); ok {
		if !dynBox {
			return false
		}
		if _, isDyn := src.(ast.DynTraitType); isDyn {
			return false
		}
		return c.canBoxInto(dt, src)
	}
	if dh, ok := dst.(ast.HandleType); ok {
		sh, isHandle := src.(ast.HandleType)
		return isHandle && dh.Borrowed && !sh.Borrowed && dh.Resource == sh.Resource
	}
	if _, ok := src.(ast.HandleType); ok {
		return false
	}
	if c.inStdlibContext() {
		if dn, ok := dst.(ast.NumberType); ok && dn.IsPointerWidth() {
			switch src.(type) {
			case ast.ArrayType, ast.SliceType, ast.StringType, ast.StructType:
				return true
			}
		}
		if sn, ok := src.(ast.NumberType); ok && sn.IsPointerWidth() {
			switch dst.(type) {
			case ast.ArrayType, ast.SliceType, ast.StringType, ast.StructType:
				return true
			}
		}
		if dn, ok := dst.(ast.NumberType); ok && dn.IsPointerWidth() {
			if _, sok := src.(ast.NumberType); sok {
				return true
			}
		}
		if sn, ok := src.(ast.NumberType); ok && sn.IsPointerWidth() {
			if _, dok := dst.(ast.NumberType); dok {
				return true
			}
		}
	}
	if de, dok := dst.(ast.EnumType); dok {
		if se, sok := src.(ast.EnumType); sok && de.Name == se.Name && len(de.Args) == len(se.Args) {
			allOk := true
			for i := range de.Args {
				if unboundEnumArg(se.Args[i]) {
					continue
				}
				if unboundEnumArg(de.Args[i]) {
					allOk = false
					break
				}
				if !c.assignableWith(de.Args[i], se.Args[i], false) {
					allOk = false
					break
				}
			}
			if allOk {
				return true
			}
		}
	}
	if c.cloneArgsAssignable(dst, src) {
		return true
	}
	if da, dok := dst.(ast.ArrayType); dok {
		if sa, sok := src.(ast.ArrayType); sok && da.Elem != nil {
			if sa.Elem == nil {
				return true
			}
			return c.assignableWith(da.Elem, sa.Elem, false)
		}
	}
	d, dok := dst.(ast.EnumType)
	s, sok := src.(ast.EnumType)
	if dok && sok && d.Name == s.Name && len(s.Args) == 0 && len(d.Args) > 0 {
		return true
	}
	if dok && sok && d.Name == s.Name && len(d.Args) == len(s.Args) && len(d.Args) > 0 {
		for i := range d.Args {
			if !c.assignableWith(d.Args[i], s.Args[i], false) {
				return false
			}
		}
		return true
	}
	if dt, dok := dst.(ast.TupleType); dok {
		if st, sok := src.(ast.TupleType); sok && len(dt.Elems) == len(st.Elems) {
			for i := range dt.Elems {
				if !c.assignableWith(dt.Elems[i], st.Elems[i], false) {
					return false
				}
			}
			return true
		}
	}
	ds, dsok := dst.(ast.StructType)
	ss, ssok := src.(ast.StructType)
	if dsok && ssok && ds.Name == ss.Name && len(ss.Args) == 0 && len(ds.Args) > 0 {
		return true
	}
	if _, ok := dst.(ast.NumberType); ok {
		if sn, ok := src.(ast.NumberType); ok && sn.Polymorphic {
			return true
		}
	}
	if _, ok := dst.(ast.FloatType); ok {
		if sf, ok := src.(ast.FloatType); ok && sf.Polymorphic {
			return true
		}
	}
	return false
}

func payloadCountMsg(variant string, want, got int) string {
	values := "values"
	if want == 1 {
		values = "value"
	}
	return fmt.Sprintf("variant %s carries %d %s, but the pattern binds %d", variant, want, values, got)
}

func arityMsg(subject string, want, got int, unit string) string {
	if want != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%s takes %d %s but was given %d", subject, want, unit, got)
}

// errMixedElem reports that the element el of an array literal has the type
// got where the elements from first on have the type want. The message takes
// the width of an integer part that a literal local gives when the local has
// its type.
func (c *checker) errMixedElem(first, el ast.Expr, want, got ast.Type) {
	const format = "array element: expected %s, got %s"
	before := len(c.errors)
	c.errElem(el, format, want, got)
	if len(c.errors) == before || !holdsPolymorphicNumeric(want) && !holdsPolymorphicNumeric(got) {
		return
	}
	reported, ok := c.errors[before].(*Error)
	if !ok {
		return
	}
	c.onLitSettled = append(c.onLitSettled, func() {
		reported.Msg = fmt.Sprintf(format, c.postSettleType(first, want), c.postSettleType(el, got))
	})
}

// errElem reports the element el of an array literal, which does not join
// with the elements before it.
func (c *checker) errElem(el ast.Expr, format string, args ...any) {
	before := len(c.errors)
	c.errfCode(el.Pos(), "E034", format, args...)
	if len(c.errors) > before {
		c.markUnjoined(el)
	}
}

// errBranches reports at pos the branch of a value `if` or `match`, which
// does not join with the branches before it.
func (c *checker) errBranches(branch ast.Expr, pos ast.Position, format string, args ...any) {
	before := len(c.errors)
	c.errfCode(pos, "E031", format, args...)
	if len(c.errors) > before {
		c.markUnjoined(branch)
	}
}

func (c *checker) markUnjoined(e ast.Expr) {
	if c.unjoined == nil {
		c.unjoined = map[ast.Expr]bool{}
	}
	c.unjoined[e] = true
}

func (c *checker) errfCode(pos ast.Position, code, format string, args ...any) {
	// The call that left a type open has the E040. A use of that type adds
	// no diagnostic, and a later use can still give the type.
	if namesOpenCallResult(args) {
		c.openUsePassedOver = true
		return
	}
	c.report(c.currentModule(), pos, code, fmt.Sprintf(format, args...))
}

func firstTryOp(e ast.Expr) (ast.Position, bool) {
	var pos ast.Position
	found := false
	ast.Walk(e, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.TryOp:
			pos, found = x.P, true
			return false
		}
		return true
	})
	return pos, found
}

// failedArgBindsResult reports whether an argument that has an error binds a
// type parameter that the result type of fn names. The call then has no type.
// An array literal whose elements do not join binds nothing.
func (c *checker) failedArgBindsResult(call *ast.Call, fn *ast.FuncDecl, ft *ast.FuncType) bool {
	for i, arg := range call.Args {
		if al, ok := arg.(*ast.ArrayLit); ok && c.joinFailedArrays[al] {
			continue
		}
		if i >= len(ft.Params) || !c.failedExprs[arg] {
			continue
		}
		for _, tp := range fn.TypeParams {
			if typeMentionsParam(ft.Params[i], tp) && typeMentionsParam(ft.Result, tp) {
				return true
			}
		}
	}
	return false
}

func (c *checker) report(path string, pos ast.Position, code, msg string) *Error {
	key := diagKey{pos: pos, code: code, msg: msg, path: path}
	if c.seenDiags == nil {
		c.seenDiags = map[diagKey]bool{}
	}
	if c.seenDiags[key] {
		return nil
	}
	c.seenDiags[key] = true
	err := &Error{Pos: pos, Msg: msg, Path: path, ErrCode: code}
	c.errors = append(c.errors, err)
	return err
}

type diagKey struct {
	pos  ast.Position
	code string
	msg  string
	path string
}

func (c *checker) requireValue(e ast.Expr, t ast.Type) {
	if _, isVoid := t.(ast.VoidType); !isVoid {
		return
	}
	if _, isUnit := e.(*ast.UnitLit); isUnit {
		return
	}
	if _, isBinding := e.(*ast.Ident); isBinding {
		return
	}
	c.errfCode(e.Pos(), "E072",
		"an expression of type () is not a value here; call it as a statement, and write `()` if you meant the unit value")
}

func (c *checker) hasDropImpl(typeName string) bool {
	for trait, types := range c.info.Impls {
		if !types[typeName] {
			continue
		}
		simple := trait
		if i := strings.LastIndex(simple, "__"); i >= 0 {
			simple = simple[i+2:]
		}
		if simple == "Drop" {
			return true
		}
	}
	return false
}

var pureCollectionMutators = map[string]string{
	"__method_Map_set":        "insert",
	"__method_Map_remove":     "remove",
	"__method_Map_clear":      "cleared",
	"__method_Array_set":      "with",
	"__method_Array_push":     "append",
	"__method_Array_truncate": "truncate",
	"__method_Array_swap":     "swap",
}

var retiredCollectionSpellings = map[string]string{
	"Array.push":  "append",
	"Array.set":   "with",
	"Map.set":     "insert",
	"Map.has":     "contains",
	"Map.delete":  "remove",
	"Map.without": "remove",
	"Map.clear":   "cleared",
}

func receiverNamespace(t ast.Type) (string, bool) { return ast.ReceiverNamespace(t) }

func (c *checker) methodsOn(typeName string) []string {
	prefix := typeName + "."
	var names []string
	for k := range c.info.Methods {
		if strings.HasPrefix(k, prefix) {
			names = append(names, strings.TrimPrefix(k, prefix))
		}
	}
	sort.Strings(names)
	return names
}

func (c *checker) methodsFor(typeName string, recv ast.Type) []string {
	all := c.methodsOn(typeName)
	if recv == nil {
		return all
	}
	out := all[:0:0]
	for _, name := range all {
		mangled, ok := c.info.Methods[typeName+"."+name]
		if !ok {
			out = append(out, name)
			continue
		}
		mangled, _ = c.visibleInherent(typeName, name, mangled)
		if !c.methodVisibleHere(mangled) {
			continue
		}
		sig, ok := c.info.FuncSigs[mangled]
		if !ok {
			out = append(out, name)
			continue
		}
		if len(sig.Params) == 0 {
			continue
		}
		if containsParamType(sig.Params[0]) {
			if c.boundsAdmitReceiver(mangled, sig.Params[0], recv) {
				out = append(out, name)
			}
			continue
		}
		if c.argAssignable(sig.Params[0], recv, false) {
			out = append(out, name)
		}
	}
	return out
}

func (c *checker) boundsAdmitReceiver(mangled string, param, recv ast.Type) bool {
	fn, ok := c.info.GenericFuncs[mangled]
	if !ok || len(fn.Bounds) == 0 {
		return true
	}
	sub := map[string]ast.Type{}
	if !c.unifyType(param, recv, sub) {
		return true
	}
	for tp, traits := range fn.Bounds {
		bound, ok := sub[tp]
		if !ok {
			continue
		}
		tn, ok := methodTypeName(bound)
		if !ok {
			continue
		}
		for _, traitName := range traits {
			if !c.info.Impls[traitName][tn] {
				return false
			}
		}
	}
	return true
}

func (c *checker) stdlibReceiverMatches(typeName, method string, recv ast.Type) bool {
	pattern := stdlibMethodReceiverPatterns[typeName+"."+method]
	if pattern == nil {
		return true
	}
	sub := map[string]ast.Type{}
	return c.unifyType(pattern, recv, sub) && ast.Equal(substituteType(pattern, sub), recv)
}

func (c *checker) unknownMethodMessage(typeName, method string, recv ast.Type) string {
	msg := fmt.Sprintf("no method %q on %s", method, recv)
	if module, ok := c.privateMethodModule(typeName, method); ok {
		return fmt.Sprintf("%s — %q is declared without `pub` in module %q, so only that module can call it", msg, method, moduleBaseName(module))
	}
	if repl, ok := retiredCollectionSpellings[typeName+"."+method]; ok {
		if typeName == "Map" && (method == "has" || method == "without") {
			return fmt.Sprintf("%s — it was renamed; use %q", msg, repl)
		}
		return fmt.Sprintf("%s — the in-place spelling was removed; use %q, which returns the updated %s (assign the result back)",
			msg, repl, typeName)
	}
	declared := stdlibMethodIndex[typeName]
	if receiver := stdlibMethodReceivers[typeName][method]; receiver != "" && !c.stdlibReceiverMatches(typeName, method, recv) {
		return fmt.Sprintf("%s — %q is declared for %s in %q", msg, method, receiver, declared[method])
	}
	if mod := declared[method]; mod != "" && !c.moduleAlreadyImports(mod) {
		note := ""
		if method == "to_string" {
			note = " (an f-string like `f\"{x}\"` desugars to `x.to_string()`)"
		}
		return fmt.Sprintf("%s — add `import %q`%s", msg, mod, note)
	}
	if note := c.freeFunctionNote(method, recv); note != "" {
		return msg + note
	}
	names := c.methodsFor(typeName, recv)
	if s := diag.Suggest(method, names); s != "" {
		return fmt.Sprintf("%s — did you mean %q?", msg, s)
	}
	if s := diag.Suggest(method, slices.Sorted(maps.Keys(declared))); s != "" && c.stdlibReceiverMatches(typeName, s, recv) && !c.moduleAlreadyImports(declared[s]) {
		return fmt.Sprintf("%s — did you mean %q, which needs `import %q`?", msg, s, declared[s])
	}
	if len(declared) > 0 {
		msg += ", and no stdlib module declares one"
	}
	if len(names) > 0 {
		return fmt.Sprintf("%s (it has: %s)", msg, strings.Join(names, ", "))
	}
	return msg
}

func (c *checker) errUnknownMethod(n *ast.FieldAccess, namespace string, recv ast.Type) {
	if w := c.wideReceiver(recv, n.Target); w != nil {
		c.settleNumeric(n.Target, w)
		recv = w
	}
	e := c.report(c.currentModule(), n.P, "E043", c.unknownMethodMessage(namespace, n.Field, recv))
	if e == nil {
		return
	}
	_, retired := retiredCollectionSpellings[namespace+"."+n.Field]
	if suggestion := diag.Suggest(n.Field, c.methodsFor(namespace, recv)); suggestion != "" && !retired && n.FieldPos.Line > 0 {
		e.Fix = &diag.Suggestion{Pos: n.FieldPos, Length: len(n.Field), Replacement: suggestion,
			Title: fmt.Sprintf("replace `%s` with `%s`", n.Field, suggestion)}
	}
}

func hoistReceiver(fn *ast.FuncDecl) {
	if fn.Receiver == nil {
		return
	}
	fn.Params = append([]ast.Param{*fn.Receiver}, fn.Params...)
	fn.Receiver = nil
}

// argKinds checks the arguments of an application of a struct or an enum
// declared at decl: a const parameter takes an integer that fits in i32 (E089)
// or a const parameter in scope, and a type parameter takes a type (E090).
func (c *checker) argKinds(decl ast.Position, typeParams, constParams []string, args []ast.Type, pos ast.Position) {
	if pos.Line == 0 {
		pos = decl
	}
	for i, a := range args {
		tp := typeParams[i]
		ca, isInt := a.(ast.ConstArg)
		if !slices.Contains(constParams, tp) {
			if isInt {
				c.errfCode(pos, "E090", "type parameter %s takes a type, not the integer %s", tp, ca)
			}
			continue
		}
		if isInt {
			if ca.Value > math.MaxInt32 {
				c.errfCode(pos, "E089", "the const argument for %s must fit in i32", tp)
			}
			continue
		}
		if pt, ok := a.(ast.ParamType); ok && c.constParamDeclared(pt.Name) {
			continue
		}
		if st, ok := a.(ast.StructType); ok && len(st.Args) == 0 && c.constParamDeclared(st.Name) {
			continue
		}
		c.errfCode(pos, "E090", "const parameter %s takes an integer, not the type %s", tp, a)
	}
}

// constParamDeclared reports whether name is a const parameter of a generic
// function being checked, or of an enclosing one.
func (c *checker) constParamDeclared(name string) bool {
	if slices.Contains(c.resolvingConsts, name) {
		return true
	}
	if c.current != nil && slices.Contains(c.current.ConstParams, name) {
		return true
	}
	for _, e := range c.captureChain {
		if e.outer != nil && slices.Contains(e.outer.ConstParams, name) {
			return true
		}
	}
	return false
}

func hasConstArg(args []ast.Type) bool {
	for _, a := range args {
		if _, ok := a.(ast.ConstArg); ok {
			return true
		}
	}
	return false
}

// receiverConstParams is the names a receiver spelling gives to the const
// parameters of its struct or enum: N in `function (r: Ring[N, T]) cap()`.
func (c *checker) receiverConstParams(t ast.Type) []string {
	var name string
	var args []ast.Type
	switch rt := t.(type) {
	case ast.StructType:
		name, args = rt.Name, rt.Args
	case ast.EnumType:
		name, args = rt.Name, rt.Args
	default:
		return nil
	}
	var typeParams, constParams []string
	if sd, ok := c.info.Structs[name]; ok {
		typeParams, constParams = sd.TypeParams, sd.ConstParams
	} else if ed, ok := c.info.Enums[name]; ok {
		typeParams, constParams = ed.TypeParams, ed.ConstParams
	}
	var out []string
	for i, a := range args {
		if i >= len(typeParams) || !slices.Contains(constParams, typeParams[i]) {
			continue
		}
		switch x := a.(type) {
		case ast.StructType:
			if len(x.Args) == 0 {
				out = append(out, x.Name)
			}
		case ast.ParamType:
			out = append(out, x.Name)
		}
	}
	return out
}

func (c *checker) receiverDeclares(name, tp string) bool {
	fn, ok := c.info.GenericFuncs[name]
	if !ok || fn.MethodRecv == "" || len(fn.Params) == 0 {
		return true
	}
	return typeMentionsParam(fn.Params[0].Type, tp)
}

// receiverArgParam names the type parameter that argument i of a method's
// receiver type spells: B for i == 1 in `(p: Pair[A, B])`.
// receiverArgsCapture reports receiver type arguments of a call of the generic
// method name that name a type parameter of that method. Put into the
// parameter types, such an argument would read as the method's own when the
// call binds its type parameters. It also reports an argument that holds an
// array with no element type, because an argument of the call can give that
// type.
func (c *checker) receiverArgsCapture(name string, typeArgs []ast.Type) bool {
	fn := c.info.GenericFuncs[name]
	if fn == nil {
		return false
	}
	for _, ta := range typeArgs {
		if holdsOpenArrayPart(ta) {
			return true
		}
		for _, tp := range fn.TypeParams {
			if typeMentionsParam(ta, tp) {
				return true
			}
		}
	}
	return false
}

// receiverNestsArgs reports a generic method whose struct or enum receiver
// has a type argument that is not a type parameter, such as
// `(self: Box[Box[T]])`. The type arguments of the receiver at a call are
// then not those of the method.
func receiverNestsArgs(fn *ast.FuncDecl) bool {
	if fn == nil || len(fn.Params) == 0 {
		return false
	}
	var args []ast.Type
	switch r := fn.Params[0].Type.(type) {
	case ast.StructType:
		args = r.Args
	case ast.EnumType:
		args = r.Args
	}
	for _, a := range args {
		if _, ok := a.(ast.ParamType); !ok {
			return true
		}
	}
	return false
}

func receiverArgParam(fn *ast.FuncDecl, i int) (string, bool) {
	if len(fn.Params) == 0 {
		return "", false
	}
	var arg ast.Type
	switch r := fn.Params[0].Type.(type) {
	case ast.StructType:
		if i < len(r.Args) {
			arg = r.Args[i]
		}
	case ast.EnumType:
		if i < len(r.Args) {
			arg = r.Args[i]
		}
	case ast.ArrayType:
		if i == 0 {
			arg = r.Elem
		}
	case ast.SliceType:
		if i == 0 {
			arg = r.Elem
		}
	}
	pt, ok := arg.(ast.ParamType)
	return pt.Name, ok
}

// nestedListReceiver reports a generic method whose receiver is a list of
// lists, such as `(xss: T[][])`. The element of the receiver at a call is
// then not a type argument, and the call infers its type parameters from
// the receiver as it does from each other argument.
func (c *checker) nestedListReceiver(mangled string) bool {
	fn, ok := c.info.GenericFuncs[mangled]
	if !ok || len(fn.Params) == 0 {
		return false
	}
	var elem ast.Type
	switch r := fn.Params[0].Type.(type) {
	case ast.ArrayType:
		elem = r.Elem
	case ast.SliceType:
		elem = r.Elem
	}
	switch elem.(type) {
	case ast.ArrayType, ast.SliceType:
		return true
	}
	return false
}

// errArgMismatch reports true when the argument is the receiver of a method
// call. The method then does not apply to the call.
func (c *checker) errArgMismatch(n *ast.Call, i int, recvIsArg0 bool, expected, at ast.Type) bool {
	if mentionsUnresolvedQualifier(expected) {
		return false
	}
	// A method call that a first check lowered has its receiver as argument 0.
	recvIsArg0 = recvIsArg0 || n.Method != nil
	// The declaration of a local whose type holds an array with no element
	// type has the diagnostic. A call on the local is not a second error.
	if holdsOpenArrayPart(expected) || i < len(n.Args) && holdsOpenArrayPart(at) && readsLocal(n.Args[i]) {
		return recvIsArg0 && i == 0 && n.Method != nil
	}
	if recvIsArg0 && i == 0 && n.Method != nil {
		c.errfCode(n.Method.FieldPos, "E043", "no method %q on %s — %q is declared for %s",
			n.Method.Field, at, n.Method.Field, expected)
		return true
	}
	num := i + 1
	if recvIsArg0 {
		num = i
	}
	c.errfCode(n.Args[i].Pos(), "E038", "%s: expected %s, got %s%s",
		argSubject(n, num), expected, at, assignHint(expected, at))
	return false
}

// A type name still spelled `q.T` names a module that was never imported;
// E064 has already reported it, so an argument checked against it is not a
// second error.
func mentionsUnresolvedQualifier(t ast.Type) bool {
	switch x := t.(type) {
	case ast.StructType:
		return strings.Contains(x.Name, ".") || anyUnresolvedQualifier(x.Args)
	case ast.EnumType:
		return strings.Contains(x.Name, ".") || anyUnresolvedQualifier(x.Args)
	case ast.ArrayType:
		return mentionsUnresolvedQualifier(x.Elem)
	case ast.SliceType:
		return mentionsUnresolvedQualifier(x.Elem)
	case ast.TupleType:
		return anyUnresolvedQualifier(x.Elems)
	case *ast.FuncType:
		return mentionsUnresolvedQualifier(x.Result) || anyUnresolvedQualifier(x.Params)
	}
	return false
}

func anyUnresolvedQualifier(ts []ast.Type) bool {
	for _, t := range ts {
		if mentionsUnresolvedQualifier(t) {
			return true
		}
	}
	return false
}

func argSubject(n *ast.Call, num int) string {
	name := ""
	if n.Method != nil {
		name = n.Method.Field
	} else if n.SourceCallee != "" {
		name = n.SourceCallee
	} else if id, ok := n.Callee.(*ast.Ident); ok && (!strings.HasPrefix(id.Name, "__") || strings.HasPrefix(id.Name, ast.EntryShadowPrefix)) {
		name = demangle(cmp.Or(n.GenericCallee, id.Name))
	}
	if name == "" {
		return fmt.Sprintf("argument %d", num)
	}
	return fmt.Sprintf("argument %d to %q", num, name)
}

type publicFreeFunc struct {
	module string
	first  ast.Type
}

// freeFunctionNote names a public free function of a module the current
// module imports, when its first parameter takes the receiver.
func (c *checker) freeFunctionNote(method string, recv ast.Type) string {
	from := c.currentModule()
	want := methodNamespace(recv)
	if want == "" || c.info == nil {
		return ""
	}
	for _, fn := range c.publicFreeFuncs[method] {
		if c.info.DirectImports[from][fn.module] && methodNamespace(fn.first) == want {
			return fmt.Sprintf(" — %q is a function of module %q, not a method: pass the value as its first argument", method, moduleBaseName(fn.module))
		}
	}
	return ""
}

// moduleBaseName is the last segment of a module path, without its extension.
func moduleBaseName(module string) string {
	base := moduleFileLabel(module)
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	base = strings.TrimSuffix(base, ".md")
	return strings.TrimSuffix(base, ".fern")
}

// methodNamespace is the receiver family of t: every array is one family.
func methodNamespace(t ast.Type) string {
	if _, ok := t.(ast.ArrayType); ok {
		return "Array"
	}
	if name, ok := methodTypeName(t); ok {
		return name
	}
	return ""
}

func (c *checker) moduleAlreadyImports(mod string) bool {
	from := c.currentModule()
	if from == "" || c.info == nil {
		return false
	}
	key := stdlib.ModuleKey(mod)
	return key != "" && c.info.DirectImports[from][key]
}

// checkDiscardedResult reports a call that is a whole statement and gives a
// Result, because the statement loses the error.
func (c *checker) checkDiscardedResult(e ast.Expr, t ast.Type) {
	call, ok := e.(*ast.Call)
	if !ok {
		return
	}
	if et, ok := t.(ast.EnumType); !ok || et.Name != "Result" {
		return
	}
	c.errfCode(call.Pos(), "E111", "the `Result` of this call is unused, so its error is lost: handle it with `?` or `match`, or write `let _ = ...;` to discard it")
}

func (c *checker) checkUnusedCollectionResult(e ast.Expr) {
	call, ok := e.(*ast.Call)
	if !ok || call.Method == nil {
		return
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok {
		return
	}
	if _, isMutator := pureCollectionMutators[id.Name]; !isMutator {
		return
	}
	c.errUnusedCollection(id.P, call.Method.Field)
}

func (c *checker) errUnusedCollection(pos ast.Position, method string) {
	c.errfCode(pos, "E055",
		"result of `.%s(...)` is unused; assign it back (e.g. `x = x.%s(...)`) — collection operations return a new value, they do not mutate in place (use `let _ = …` to discard intentionally)",
		method, method)
}

// An append or a with call on an empty array literal has no resolved method.
func (c *checker) errDroppedOpenArray(e ast.Expr) {
	if call, ok := e.(*ast.Call); ok {
		if fa, ok := call.Callee.(*ast.FieldAccess); ok && litArrayStepArg(call, fa) >= 0 {
			c.errUnusedCollection(fa.P, fa.Field)
			return
		}
	}
	c.errOpenArray(e.Pos())
}

func (c *checker) needCoreMap(pos ast.Position) {
	if !c.requireMapImport || c.mapErrReported {
		return
	}
	c.mapErrReported = true
	c.errfCode(pos, "E001", "Map operations require `import \"core/map\";`")
}

// retiredName is the name that replaces a retired builtin, and the note after it in the fix.
type retiredName struct{ to, note string }

var retiredNames = map[string]retiredName{
	"string_from_bytes": {"string_from_bytes_unchecked", " inside an unsafe block (or `std/utf8.from_bytes`, which validates and returns `Result[string, Utf8Error]`)"},
}

func (c *checker) errIdent(n *ast.Ident, s *scope, format string, args ...any) {
	cands := c.collectNames(s)
	suggestion := diag.Suggest(n.Name, cands)
	retired, isRetired := retiredNames[n.Name]
	if isRetired {
		suggestion = retired.to
	}
	e := c.report(c.currentModule(), n.P, "E001", fmt.Sprintf(format, args...))
	if e == nil {
		return
	}
	e.Span = len(n.Name)
	if suggestion != "" {
		e.Fix = &diag.Suggestion{
			Pos:         n.P,
			Length:      len(n.Name),
			Replacement: suggestion,
			Title:       fmt.Sprintf("replace `%s` with `%s`%s", n.Name, suggestion, retired.note),
		}
	}
}

func (c *checker) errTypeParamAssoc(tid *ast.Ident, field string) {
	why := fmt.Sprintf("%s has no bound; bound it by a trait that declares %s()", tid.Name, field)
	if bounds := c.typeParamDecl(tid.Name).Bounds[tid.Name]; len(bounds) > 0 {
		why = fmt.Sprintf("its bound %s declares none", demangle(strings.Join(bounds, " + ")))
	}
	if e := c.report(c.currentModule(), tid.P, "E001", fmt.Sprintf("type parameter %s has no associated function %q: %s", tid.Name, field, why)); e != nil {
		e.Span = len(tid.Name)
	}
}

func (c *checker) errNoAssocFunc(typeName string, fa *ast.FieldAccess) {
	e := c.report(c.currentModule(), fa.FieldPos, "E043", fmt.Sprintf("%s has no associated function %q", typeName, fa.Field))
	if e == nil {
		return
	}
	e.Span = len(fa.Field)
	if owners := c.assocFuncTraits(fa.Field); len(owners) > 0 {
		e.Fix = &diag.Suggestion{Title: fmt.Sprintf("implement %s for %s, which declares `%s`", strings.Join(owners, " or "), typeName, fa.Field)}
	}
}

// namesDeclaredValue reports whether name is a function, a constant or a variant.
func (c *checker) namesDeclaredValue(name string) bool {
	_, isFunc := c.visibleFuncSig(name)
	_, isGeneric := c.info.GenericFuncs[name]
	_, isConst := c.consts[name]
	return isFunc || isGeneric || isConst || len(c.visibleVariants(name)) > 0
}

// assocFuncTraits names the traits in scope that declare the associated
// function field, in alphabetical order.
func (c *checker) assocFuncTraits(field string) []string {
	var out []string
	for name := range c.info.Traits {
		if !c.info.traitInScope(c.currentModule(), name) {
			continue
		}
		for _, m := range c.info.Traits[name].Methods {
			if m.Name == field && m.Assoc && !m.Const {
				out = append(out, "trait "+demangle(name))
			}
		}
	}
	slices.Sort(out)
	return out
}

func (c *checker) unknownVariantHint(name string, ed *ast.EnumDecl) string {
	if s := c.variantSpellingHint(name, ed); s != "" {
		return s
	}
	return " — a bare name in arm position is a VARIANT, not a binding;" +
		" for a catch-all use `_`, binding the scrutinee to a variable first if you need its value"
}

func (c *checker) variantSpellingHint(name string, ed *ast.EnumDecl) string {
	name = c.variantHintName(ed, name)
	best, bestD := "", 0
	max := len(name)/3 + 1
	for i := range ed.Variants {
		v := c.variantHintName(ed, ed.Variants[i].Name)
		d := editDistanceStr(name, v)
		if d <= max && (best == "" || d < bestD) {
			best, bestD = v, d
		}
	}
	if best != "" {
		return fmt.Sprintf(" (did you mean %q?)", best)
	}
	return ""
}

func editDistanceStr(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = prev[j] + 1
			if cur[j-1]+1 < cur[j] {
				cur[j] = cur[j-1] + 1
			}
			if prev[j-1]+cost < cur[j] {
				cur[j] = prev[j-1] + cost
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func (c *checker) errUnknownField(pos, namePos ast.Position, structName, field string, declared []string) {
	c.errUnknownMember(pos, namePos, structName, "field", field, declared)
}

func (c *checker) errUnknownMember(pos, namePos ast.Position, structName, noun, field string, declared []string) {
	if _, retired := retiredCollectionSpellings[structName+"."+field]; retired {
		c.errfCode(pos, "E043", "%s", c.unknownMethodMessage(structName, field, ast.StructType{Name: structName}))
		return
	}
	msg := fmt.Sprintf("struct %s has no %s %q", structName, noun, field)
	if module, ok := c.privateMethodModule(structName, field); ok {
		msg += fmt.Sprintf(" — %q is declared without `pub` in module %q, so only that module can call it", field, moduleBaseName(module))
	}
	e := c.report(c.currentModule(), pos, "E043", msg)
	if e == nil {
		return
	}
	if s := diag.Suggest(field, declared); s != "" && namePos.Line > 0 {
		e.Fix = &diag.Suggestion{
			Pos:         namePos,
			Length:      len(field),
			Replacement: s,
			Title:       fmt.Sprintf("replace `%s` with `%s`", field, s),
		}
	}
}

func (c *checker) collectNames(s *scope) []string {
	seen := map[string]bool{}
	var out []string
	for cur := s; cur != nil; cur = cur.parent {
		for i := len(cur.order) - 1; i >= 0; i-- {
			if name := cur.order[i]; !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	var funcs []string
	for name := range c.info.FuncSigs {
		if !seen[name] && c.funcVisibleHere(name) {
			funcs = append(funcs, name)
		}
	}
	slices.Sort(funcs)
	return append(out, funcs...)
}

func (c *checker) isUserFuncOrLocal(name string, s *scope) bool {
	if _, ok := s.lookup(name); ok {
		return true
	}
	if _, ok := c.visibleFuncSig(name); ok {
		return true
	}
	return false
}

func (c *checker) funcVisibleHere(name string) bool {
	return c.moduleSees(c.currentModule(), c.funcSources[name]) && !c.isTypeParamInScope(name)
}

func (c *checker) visibleFuncSig(name string) (*ast.FuncType, bool) {
	sig, ok := c.info.FuncSigs[name]
	return sig, ok && c.funcVisibleHere(name)
}

type scope struct {
	parent *scope
	names  map[string]ast.Type
	order  []string
	vars   map[string]*ast.Var
	consts map[string]bool
	// sends holds each `send` parameter that this scope binds.
	sends map[string]bool
	// rangeBody holds the range index whose loop body this scope is.
	rangeBody string
	// headers holds each name that a header pattern binds here and that no
	// later declaration has replaced.
	headers map[string]bool
	// poisoned holds each name that has no type because of an earlier error.
	poisoned map[string]bool
}

// declaredHere reports whether a declaration of name conflicts with one in
// this scope. A plain declaration can replace the name of a header pattern.
func (s *scope) declaredHere(name string, header bool) bool {
	_, dup := s.names[name]
	return dup && (header || !s.headers[name])
}

func (s *scope) markHeaders(n *ast.Destructure) {
	if s.headers == nil {
		s.headers = map[string]bool{}
	}
	for _, name := range append([]string{n.AtName}, n.Names...) {
		if _, bound := s.names[name]; bound {
			s.headers[name] = true
		}
	}
}

func (s *scope) binder(name string) *scope {
	for cur := s; cur != nil; cur = cur.parent {
		if _, ok := cur.names[name]; ok {
			return cur
		}
	}
	return nil
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, names: map[string]ast.Type{}}
}

func (s *scope) set(name string, t ast.Type) {
	if _, bound := s.names[name]; !bound {
		s.order = append(s.order, name)
	}
	delete(s.headers, name)
	s.names[name] = t
	delete(s.sends, name)
	delete(s.poisoned, name)
}

// boundLocally reports whether a parameter or a local binds name, so that
// a call of name calls that value and not the builtin of the same name.
func (c *checker) boundLocally(name string, s *scope) bool {
	if _, ok := s.lookup(name); ok {
		return true
	}
	for _, ent := range c.captureChain {
		if ent.scope != nil {
			if _, ok := ent.scope.lookup(name); ok {
				return true
			}
		}
	}
	return false
}

func (s *scope) lookup(name string) (ast.Type, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if t, ok := cur.names[name]; ok {
			return t, true
		}
	}
	return nil, false
}

func (s *scope) bindVar(name string, t ast.Type, decl *ast.Var) {
	s.set(name, t)
	if s.vars == nil {
		s.vars = map[string]*ast.Var{}
	}
	s.vars[name] = decl
}

func (s *scope) lookupVarDecl(name string) *ast.Var {
	for cur := s; cur != nil; cur = cur.parent {
		if _, ok := cur.names[name]; ok {
			return cur.vars[name]
		}
	}
	return nil
}

// bindPayload binds a name of a pattern. The never part of an open value,
// such as the payload of None, gives the name no type.
func (s *scope) bindPayload(name string, t ast.Type) {
	if _, open := t.(ast.NeverType); open {
		t = nil
	}
	s.set(name, t)
}

func (s *scope) poison(name string) {
	s.set(name, nil)
	if s.poisoned == nil {
		s.poisoned = map[string]bool{}
	}
	s.poisoned[name] = true
}

func (s *scope) poisonVar(name string, decl *ast.Var) {
	s.bindVar(name, nil, decl)
	s.poison(name)
}

func (s *scope) isPoisoned(name string) bool {
	b := s.binder(name)
	return b != nil && b.poisoned[name]
}

func (s *scope) poisonAll(names []string) {
	for _, n := range names {
		s.poison(n)
	}
}

func (c *checker) capturedType(name string, s *scope) (ast.Type, bool) {
	if _, ok := s.lookup(name); ok {
		return nil, false
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		ent := c.captureChain[i]
		if ent.scope == nil {
			continue
		}
		if t, ok := ent.scope.lookup(name); ok {
			return t, true
		}
	}
	return nil, false
}

func (c *checker) identValueBinding(name string, s *scope) (ast.Type, bool) {
	if t, ok := s.lookup(name); ok {
		return t, true
	}
	return c.capturedType(name, s)
}

// calleeBinding is identValueBinding for a callee, which a Builtin ident never names.
func (c *checker) calleeBinding(id *ast.Ident, s *scope) (ast.Type, bool) {
	if id.Builtin {
		return nil, false
	}
	return c.identValueBinding(id.Name, s)
}

// UnsafeBuiltinMethods names the built-in methods that are unsafe. Each
// close_unchecked closes a handle through a borrow, so the caller must make
// sure that no copy of the handle is used after it. compiler/checker.fern's
// unsafe_builtin_methods holds the same set (TestUnsafeIntrinsicsMatchSelfHost).
var UnsafeBuiltinMethods = []string{
	"__method_Reader_close_unchecked",
	"__method_Writer_close_unchecked",
	"__method_Dir_close_unchecked",
}

// UnsafeIntrinsics names the raw builtins that forge an address, change a
// reference count or a length, call foreign code, or call the firmware, so a
// call to one is only accepted inside an unsafe block.
// docs/security/UNSAFE-INVENTORY.md lists each one with its obligation.
// compiler/checker.fern's UNSAFE_INTRINSICS holds the same set.
var UnsafeIntrinsics = map[string]bool{
	"__alloc": true, "__alloc_reuse": true, "__alloc_u8_uninit": true, "__free": true,
	"__load_u8": true, "__load_i32": true, "__load_i64": true, "__load_ptr": true,
	"__store_u8": true, "__store_i32": true, "__f32x4_store": true, "__f64x2_store": true, "__f32x4_load_ptr": true, "__f64x2_load_ptr": true, "__f64x2_load_f32_ptr": true, "__store_i64": true, "__store_ptr": true,
	"__u8x16_load_ptr": true, "__u8x16_store": true, "__i8x16_load_ptr": true, "__i8x16_store": true,
	"__u16x8_load_ptr": true, "__u16x8_store": true, "__i16x8_load_ptr": true, "__i16x8_store": true,
	"__u32x4_load_ptr": true, "__u32x4_store": true, "__i32x4_load_ptr": true, "__i32x4_store": true,
	"__u64x2_load_ptr": true, "__u64x2_store": true, "__i64x2_load_ptr": true, "__i64x2_store": true,
	"__mmio_load8": true, "__mmio_load16": true, "__mmio_load32": true, "__mmio_load64": true,
	"__mmio_store8": true, "__mmio_store16": true, "__mmio_store32": true, "__mmio_store64": true,
	"__mem_load8": true, "__mem_load16": true, "__mem_load32": true, "__mem_load64": true,
	"__mem_store8": true, "__mem_store16": true, "__mem_store32": true, "__mem_store64": true,
	"__hvc": true, "__smc": true, "__sysreg_read": true, "__sysreg_write": true,
	"__cache_clean": true, "__cache_flush": true, "__cache_sync_code": true, "__user_run": true,
	"__atomic_add": true, "__atomic_and": true, "__atomic_cas": true, "__atomic_load": true, "__atomic_or": true, "__atomic_store": true, "__atomic_swap": true,
	"__port_in8": true, "__port_in16": true, "__port_in32": true, "__port_out8": true, "__port_out16": true, "__port_out32": true,
	"__memcpy": true, "__memset": true, "__str_bytes": true, "__bytes_data": true, "__account_entry": true,
	"string_from_bytes_unchecked": true, "string_from_bytes_range_unchecked": true, "share_unchecked": true, "map_file_unchecked": true,
	"secret_map": true, "secret_lock": true, "secret_unmap": true,
	"__fd_close": true, "__tcp_close_unchecked": true, "__socket_from_fd": true,
	"__fern_rc_inc": true, "__fern_arr_dec": true, "__fern_box_free": true, "__fern_drop_arr_ptr": true, "__fern_str_dec": true,
	"__rc_inc": true, "__rc_dec": true, "__rc_get": true, "__fern_rc_dec": true,
	"__arr_set_len": true, "__heap_mark": true, "__heap_release_to": true, "__heap_adopt": true, "__send_adopt": true, "__send_root": true, "__send_release": true, "__worker_region": true, "__worker_exit": true, "__worker_reap": true, "__worker_unmap": true,
	"__c_call0": true, "__c_call0_f32": true, "__c_call0_f64": true,
	"__c_call1": true, "__c_call1_f32": true, "__c_call1_f64": true,
	"__c_call2": true, "__c_call2_f32": true, "__c_call2_f64": true,
	"__c_call3": true, "__c_call3_f32": true, "__c_call3_f64": true,
	"__c_call4": true, "__c_call4_f32": true, "__c_call4_f64": true,
	"__c_call5": true, "__c_call5_f32": true, "__c_call5_f64": true,
	"__c_call6": true, "__c_call6_f32": true, "__c_call6_f64": true,
	"__c_callv":  true,
	"__task_new": true, "__task_free": true, "__task_enter": true, "__task_leave": true,
	"__task_park": true, "__task_wait": true, "__task_set_ready": true, "__task_set_cancelled": true,
	"__task_fd_gen":    true,
	"__task_gen":       true,
	"__task_inline":    true,
	"__task_cancelled": true, "__task_timeout": true, "__task_cur": true,
	"__task_park_until": true, "__task_until": true,
	"__syscall3": true, "__syscall4": true, "__syscall5": true, "__syscall6": true,
}

// StdlibOnlyBuiltins maps each builtin only the standard library may name to
// the std function a program calls instead. stdlib_only_wrapper in
// compiler/checker.fern holds the same pairs (TestStdlibOnlyBuiltinsMatchCompiler).
var StdlibOnlyBuiltins = map[string]string{
	"random_i32":   "rand.next_i32 from \"std/rand\"",
	"random_bytes": "rand.bytes from \"std/rand\"",
	"now_ns":       "clock.unix_nanos from \"std/clock\"",
	"now_unix_ms":  "clock.unix_millis from \"std/clock\"",
	"monotonic_ns": "clock.monotonic_nanos from \"std/clock\"",

	"clock_resolution": "clock.resolution_nanos from \"std/clock\"",
	"clock_set":        "clock.set from \"std/clock\"",
	"sleep_ms":         "clock.sleep_millis from \"std/clock\"",
	"sleep_ns":         "clock.sleep_nanos from \"std/clock\"",

	"signal_catch":              "signal.catch from \"std/signal\"",
	"signal_catch_interrupting": "signal.catch_interrupting from \"std/signal\"",
	"signal_default":            "signal.default from \"std/signal\"",
	"signal_disposition":        "signal.disposition from \"std/signal\"",
	"signal_ignore":             "signal.ignore from \"std/signal\"",
	"signal_mask":               "signal.block, signal.unblock or signal.set_blocked from \"std/signal\"",
	"signal_raise":              "signal.raise from \"std/signal\"",
	"signal_send":               "signal.send from \"std/signal\"",
	"signal_taken":              "signal.taken from \"std/signal\"",

	"unix_listen":   "net.listen_unix from \"std/net\"",
	"unix_connect":  "net.connect_unix from \"std/net\"",
	"vsock_connect": "net.connect_vsock from \"std/net\"",

	"tcp_listen_with":        "net.listen_at from \"std/net\"",
	"tcp_connect_with":       "net.connect from \"std/net\"",
	"tcp_accept":             "net.accept from \"std/net\"",
	"tcp_local_port":         "net.local_port from \"std/net\"",
	"tcp_recv_into":          "net.read from \"std/net\"",
	"tcp_send_bytes":         "net.write from \"std/net\"",
	"tcp_close":              "net.close from \"std/net\"",
	"tcp_accept_with":        "net.accept_with from \"std/net\"",
	"tcp_addr_into":          "net.addr_into from \"std/net\"",
	"wasm_name_lookup":       "dns.resolve from \"std/dns\"",
	"tcp_send_buf":           "net.write_builder from \"std/net\"",
	"tcp_sendfile":           "net.send_file from \"std/net\"",
	"tcp_socket_ctl":         "net.set_nodelay, net.set_nonblocking or net.shutdown from \"std/net\"",
	"udp_bind":               "net.udp_socket from \"std/net\"",
	"udp_bind_shared":        "net.udp_socket_shared from \"std/net\"",
	"udp_bind_with":          "net.udp_socket_with from \"std/net\"",
	"udp_connect":            "net.set_peer from \"std/net\"",
	"udp_multicast":          "net.join_group or net.leave_group from \"std/net\"",
	"udp_recvfrom":           "net.recv_from from \"std/net\"",
	"udp_recvmmsg":           "net.inbox from \"std/net\"",
	"udp_sendmmsg":           "net.send_many from \"std/net\"",
	"udp_sendto":             "net.send_to from \"std/net\"",
	"udp_sendto_bytes":       "net.send_to from \"std/net\"",
	"getuid":                 "identity.user from \"std/identity\"",
	"getgid":                 "identity.group from \"std/identity\"",
	"geteuid":                "identity.effective_user from \"std/identity\"",
	"getegid":                "identity.effective_group from \"std/identity\"",
	"getgroups":              "identity.groups from \"std/identity\"",
	"setuid":                 "identity.set_user from \"std/identity\"",
	"setgid":                 "identity.set_group from \"std/identity\"",
	"setgroups":              "identity.set_groups from \"std/identity\"",
	"isatty":                 "terminal.is_terminal from \"std/terminal\"",
	"window_size":            "terminal.size from \"std/terminal\"",
	"set_window_size":        "terminal.set_size from \"std/terminal\"",
	"termios_get":            "terminal.attributes from \"std/terminal\"",
	"termios_set":            "terminal.set_attributes from \"std/terminal\"",
	"set_extproc":            "terminal.set_external_processing from \"std/terminal\"",
	"pty_open":               "pty.open from \"std/pty\"",
	"proc_new_session":       "pty.new_session from \"std/pty\"",
	"hostname":               "system.host_name from \"std/system\"",
	"uname_field":            "system.uname from \"std/system\"",
	"cpu_count":              "system.cpus from \"std/system\"",
	"prctl_query":            "system.process_control from \"std/system\"",
	"sysctl":                 "system.kernel_variable from \"std/system\"",
	"getcwd":                 "workdir.current from \"std/workdir\"",
	"chdir":                  "workdir.change from \"std/workdir\"",
	"chroot":                 "workdir.change_root from \"std/workdir\"",
	"umask":                  "filemode.set_mask from \"std/filemode\"",
	"chmod":                  "filemode.set from \"std/filemode\"",
	"chmod_at":               "filemode.set_at from \"std/filemode\"",
	"chown_at":               "filemode.set_owner from \"std/filemode\"",
	"access":                 "filemode.check_access from \"std/filemode\"",
	"getxattr":               "xattr.get from \"std/xattr\"",
	"getxattr_bytes":         "xattr.get_bytes from \"std/xattr\"",
	"lgetxattr":              "xattr.get from \"std/xattr\"",
	"lgetxattr_bytes":        "xattr.get_bytes from \"std/xattr\"",
	"setxattr":               "xattr.set from \"std/xattr\"",
	"setxattr_bytes":         "xattr.set_bytes from \"std/xattr\"",
	"lsetxattr":              "xattr.set from \"std/xattr\"",
	"lsetxattr_bytes":        "xattr.set_bytes from \"std/xattr\"",
	"statfs":                 "filesystem.info from \"std/filesystem\"",
	"mounts":                 "filesystem.mounted from \"std/filesystem\"",
	"sync":                   "filesystem.flush from \"std/filesystem\"",
	"process_alive":          "process.is_alive from \"std/process\"",
	"set_process_group":      "process.set_group from \"std/process\"",
	"priority":               "process.niceness from \"std/process\"",
	"set_priority":           "process.set_niceness from \"std/process\"",
	"rename_noreplace":       "filesystem.rename_new from \"std/filesystem\"",
	"rename_exchange":        "filesystem.exchange from \"std/filesystem\"",
	"read_dir":               "filesystem.entries from \"std/filesystem\"",
	"read_dir_bytes":         "filesystem.entries_bytes from \"std/filesystem\"",
	"read_dir_ino":           "filesystem.entries_ino from \"std/filesystem\"",
	"read_dir_ino_bytes":     "filesystem.entries_ino_bytes from \"std/filesystem\"",
	"read_dir_all":           "filesystem.all_entries from \"std/filesystem\"",
	"read_dir_ino_all":       "filesystem.all_entries_ino from \"std/filesystem\"",
	"read_dir_ino_all_bytes": "filesystem.all_entries_ino_bytes from \"std/filesystem\"",
	"remove_file":            "filesystem.remove from \"std/filesystem\"",
	"remove_dir_all":         "filesystem.remove_tree from \"std/filesystem\"",
	"open_appender":          "filesystem.appender from \"std/filesystem\"",
	"open_exclusive":         "filesystem.new_writer from \"std/filesystem\"",
	"open_reader_with":       "filesystem.reader_with from \"std/filesystem\"",
	"open_writer_with":       "filesystem.writer_with from \"std/filesystem\"",
	"args":                   "process.arguments from \"std/process\"",
	"env":                    "process.variable from \"std/process\"",
	"stdin":                  "io.stdin from \"std/io\"",
	"stdout":                 "io.stdout from \"std/io\"",
	"stderr":                 "io.stderr from \"std/io\"",
	"open_reader":            "filesystem.reader from \"std/filesystem\"",
	"open_writer":            "filesystem.writer from \"std/filesystem\"",
	"read_file":              "filesystem.read from \"std/filesystem\"",
	"read_file_bytes":        "filesystem.read_bytes from \"std/filesystem\"",
	"write_file":             "filesystem.write from \"std/filesystem\"",
	"secret_map":             "secret.new from \"std/crypto/secret\"",
	"secret_lock":            "secret.new from \"std/crypto/secret\"",
	"secret_unmap":           "secret.new from \"std/crypto/secret\"",
	"write_file_bytes":       "filesystem.write_bytes from \"std/filesystem\"",
	"stat":                   "filesystem.metadata from \"std/filesystem\"",
	"lstat":                  "filesystem.link_metadata from \"std/filesystem\"",
	"rename":                 "filesystem.replace from \"std/filesystem\"",
	"temp_dir":               "filesystem.make_temporary_directory from \"std/filesystem\"",
	"create_dir":             "filesystem.make_directory from \"std/filesystem\"",
	"create_dir_all":         "filesystem.make_directories from \"std/filesystem\"",
	"remove_dir":             "filesystem.remove_directory from \"std/filesystem\"",
	"mknod":                  "filesystem.make_node from \"std/filesystem\"",
	"rlimit_nofile":          "process.max_open_files from \"std/process\"",
	"disable_core_dumps":     "process.disable_dumps from \"std/process\"",
	"create_link":            "filesystem.hard_link from \"std/filesystem\"",
	"create_symlink":         "filesystem.symlink from \"std/filesystem\"",
	"read_link":              "filesystem.link_target from \"std/filesystem\"",
	"read_link_bytes":        "filesystem.link_target_bytes from \"std/filesystem\"",
	"clone_file":             "filesystem.clone from \"std/filesystem\"",
	"truncate":               "filesystem.resize from \"std/filesystem\"",
	"write_file_exec":        "filesystem.write_program from \"std/filesystem\"",
	"set_file_times":         "filetime.set_with from \"std/filetime\"",
	"config_get":             "platform.host().config from \"std/platform\"",
	"tcp_ktls":               "ktls.install from \"std/tls/ktls\"",
	"map_file_unchecked":     "filesystem.map_unchecked from \"std/filesystem\"",
	"open_dir":               "filesystem.directory from \"std/filesystem\"",
	"reader_from_fd":         "process.reader_on from \"std/process\"",
	"set_args":               "process.set_arguments from \"std/process\"",
	"poll":                   "poll.wait from \"std/poll\"",
	"timer_fd":               "poll.timer from \"std/poll\"",
	"tcp_pollable":           "poll.socket from \"std/poll\"",
	"wasm_poll":              "poll.wait from \"std/poll\"",
	"wasm_block":             "poll.wait from \"std/poll\"",
	"wasm_timer_pollable":    "poll.timer from \"std/poll\"",
	"wasm_pollable_drop":     "the close method of poll.Source from \"std/poll\"",
	"reactor_new":            "reactor.open from \"std/reactor\"",
	"reactor_ctl":            "the methods of reactor.Reactor from \"std/reactor\"",
	"reactor_wait":           "the wait method of reactor.Reactor from \"std/reactor\"",
	"ring_new":               "async.real_driver_io_uring from \"std/async\"",
	"ring_ctl":               "the methods of async.RealDriver from \"std/async\"",
	"ring_wait":              "the methods of async.RealDriver from \"std/async\"",
	"ring_recv":              "the methods of async.RealDriver from \"std/async\"",
	"ring_send_zc":           "the methods of async.RealDriver from \"std/async\"",
	"subprocess":             "process.run_text from \"std/process\"",
	"environ":                "process.environment from \"std/process\"",
	"pipe":                   "process.new_pipe from \"std/process\"",
	"proc_fork":              "process.fork from \"std/process\"",
	"proc_exec_as":           "process.exec_as from \"std/process\"",
	"proc_waitpid_nohang":    "process.try_wait from \"std/process\"",
	"proc_waitpid_status":    "process.wait_for from \"std/process\"",
	"proc_wait_any":          "process.wait_any from \"std/process\"",
	"proc_wait_any_nohang":   "process.try_wait_any from \"std/process\"",

	"buf_new":                 "builder.new from \"std/builder\"",
	"buf_free":                "builder.new from \"std/builder\"",
	"buf_push":                "Builder.push from \"std/builder\"",
	"buf_push_range":          "Builder.push_range from \"std/builder\"",
	"buf_push_byte":           "Builder.push_byte from \"std/builder\"",
	"buf_push_bytes_range":    "Builder.push_bytes_range from \"std/builder\"",
	"buf_push_decimal":        "Builder.push_decimal from \"std/builder\"",
	"buf_push_u64":            "Builder.push_u64 from \"std/builder\"",
	"buf_push_mapped":         "Builder.push_mapped from \"std/builder\"",
	"buf_push_bytes_mapped":   "Builder.push_bytes_mapped from \"std/builder\"",
	"buf_push_filtered":       "Builder.push_filtered from \"std/builder\"",
	"buf_push_bytes_filtered": "Builder.push_bytes_filtered from \"std/builder\"",
	"buf_push_expanded":       "Builder.push_expanded from \"std/builder\"",
	"buf_push_bytes_expanded": "Builder.push_bytes_expanded from \"std/builder\"",
	"buf_push_base64":         "Builder.push_base64 from \"std/builder\"",
	"buf_push_base32":         "Builder.push_base32 from \"std/builder\"",
	"buf_decode_base32":       "Builder.decode_base32 from \"std/builder\"",
	"buf_len":                 "Builder.len from \"std/builder\"",
	"buf_take":                "Builder.take from \"std/builder\"",
	"buf_take_bytes":          "Builder.take_bytes from \"std/builder\"",
	"buf_clear":               "Builder.clear from \"std/builder\"",
}

func (c *checker) bytesDataCall(n *ast.Call, s *scope) bool {
	id, ok := n.Callee.(*ast.Ident)
	if !ok || id.Name != "__bytes_data" {
		return false
	}
	_, local := c.calleeBinding(id, s)
	return !local
}

// The address from __bytes_data is valid for the call that takes it as an
// argument, so that place is the only one it has. compiler/checker.fern's
// unsafe_argument holds the same rule.
func (c *checker) markAddressArgs(n *ast.Call, s *scope) {
	for _, arg := range n.Args {
		if inner, ok := arg.(*ast.Call); ok && c.bytesDataCall(inner, s) {
			if c.addressArgs == nil {
				c.addressArgs = map[*ast.Call]bool{}
			}
			c.addressArgs[inner] = true
		}
	}
}

// The unsafe boundary: an unsafe declaration states caller obligations, and only an
// unsafe block accepts them. docs/SAFETY-CONTRACT.md has the contract.
func (c *checker) checkUnsafeCallee(n *ast.Call, s *scope) {
	if c.unsafeDepth > 0 {
		// Outside an unsafe block the call has its own diagnostic.
		if c.bytesDataCall(n, s) && !c.addressArgs[n] {
			c.errfCode(n.P, "E095", "the address from %q is kept after its call; write the call as an argument of the call that uses the address", "__bytes_data")
		}
		return
	}
	id, ok := n.Callee.(*ast.Ident)
	if !ok {
		return
	}
	if _, local := c.calleeBinding(id, s); local {
		return
	}
	if UnsafeIntrinsics[id.Name] {
		c.errfCode(n.P, "E095", "raw builtin %q is called outside an unsafe block", id.Name)
		return
	}
	name := c.unsafeFuncs[id.Name]
	if name == "" {
		return
	}
	if n.Method != nil {
		name = n.Method.Field
	} else if n.SourceCallee != "" {
		name = n.SourceCallee
	}
	c.errfCode(n.P, "E095", "unsafe function %q is called outside an unsafe block", name)
}

// A cast between an integer and a heap value reads or forges an address.
func (c *checker) checkPointerCast(n *ast.CastExpr, inner ast.Type) {
	if c.unsafeDepth == 0 {
		c.errfCode(n.P, "E095", "the cast from %s to %s reinterprets a pointer outside an unsafe block", inner, n.Target)
	}
}

func (c *checker) checkUnsafeTraitCall(n *ast.Call, field string, unsafe bool) {
	if unsafe && c.unsafeDepth == 0 {
		c.errfCode(n.P, "E095", "unsafe function %q is called outside an unsafe block", field)
	}
}

// A safe trait method promises its callers no obligation, so an unsafe
// implementation cannot stand behind it.
func (c *checker) checkUnsafeImpls(prog *ast.Program) {
	for _, fn := range prog.Funcs {
		if !fn.Unsafe || fn.ImplTrait == "" {
			continue
		}
		td, ok := c.info.Traits[fn.ImplTrait]
		if !ok {
			continue
		}
		simple := fn.MethodSimpleName
		if simple == "" {
			simple = fn.DeclName
		}
		if simple == "" {
			simple = fn.Name
		}
		for _, m := range td.Methods {
			if m.Name == simple && !m.Unsafe {
				c.errfCode(fn.P, "E095", "method %q of trait %q is declared safe, so its implementation cannot be unsafe", simple, demangle(fn.ImplTrait))
			}
		}
	}
}

func (c *checker) checkFunction(fn *ast.FuncDecl) {
	c.current = fn
	defer func() { c.current = nil }()

	if fn.Body == nil {
		return
	}

	if fn.ReturnUnannotated {
		c.errMissingReturnType(fn)
	}

	infer := fn.ReturnUnannotated && fn.Receiver == nil && fn.MethodRecv == "" && fn.AssocType == "" && len(fn.TypeParams) == 0
	prevInfer := c.inferReturns
	var rets []ast.Type
	if infer {
		c.inferReturns = &rets
	} else {
		c.inferReturns = nil
	}
	defer func() { c.inferReturns = prevInfer }()

	root := newScope(nil)
	for _, p := range fn.Params {
		if _, dup := root.names[p.Name]; dup {
			c.errfCode(fn.P, "E018", "duplicate parameter %q", p.Name)
		}
		root.set(p.Name, p.Type)
		if p.Send {
			if root.sends == nil {
				root.sends = map[string]bool{}
			}
			root.sends[p.Name] = true
		}
	}
	for _, cp := range fn.ConstParams {
		if _, dup := root.names[cp]; dup {
			c.errfCode(fn.P, "E018", "duplicate parameter %q", cp)
			continue
		}
		root.set(cp, ast.NumberType{Width: 32, Signed: true})
		if root.consts == nil {
			root.consts = map[string]bool{}
		}
		root.consts[cp] = true
	}
	c.checkBlock(fn.Body, root)
	c.settleLitLocals(fn.Body)
	c.widenOpenGenericCalls(fn.Body)
	c.settleReadArrayLiterals(fn.Body)
	c.finishOpenEnumLocals()
	c.errOpenTypeArgs(fn.Body)
	if infer {
		c.inferReturnType(fn, rets)
	}
	if c.missesReturn(fn.ReturnType, fn.Body) {
		c.errfCode(fn.P, "E052", "missing return: %q has return type %s but can fall off the end without returning a value", c.funcDisplayName(fn), fn.ReturnType.String())
	}
	if fn.Never && fn.Body != nil && (c.givesResult(fn.Body) || !c.funcBodyExits(fn.Body)) {
		c.errfCode(fn.P, "E052", "%q has the result type never, but it can return", c.funcDisplayName(fn))
	}
}

// givesResult reports a return statement in b whose value is not a call that
// never returns.
func (c *checker) givesResult(b *ast.Block) bool {
	found := false
	ast.Walk(b, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Return:
			found = found || !c.info.callNeverReturns(x.Value)
		case *ast.Lambda, *ast.FuncDecl:
			return false
		}
		return !found
	})
	return found
}

func declArgs(params []string, args []ast.Type) map[string]ast.Type {
	if len(params) == 0 || len(params) != len(args) {
		return nil
	}
	sub := make(map[string]ast.Type, len(params))
	for i, p := range params {
		sub[p] = args[i]
	}
	return sub
}

// fitsOpen reports whether `open` has a type parameter that nothing in
// scope declares, and has the shape of `known` with each such parameter
// in the place of any part. A call gives such a type when nothing infers
// its type parameter yet, as for `row([text("a")])`.
func fitsOpen(open, known ast.Type, inScope map[string]bool) bool {
	if _, escaped := paramTypeNotIn(open, inScope); !escaped {
		return false
	}
	return fitsShape(open, known, inScope)
}

func fitsShape(open, known ast.Type, inScope map[string]bool) bool {
	switch o := open.(type) {
	case ast.ParamType:
		if !inScope[o.Name] {
			return true
		}
	case ast.ArrayType:
		if k, ok := known.(ast.ArrayType); ok {
			return fitsShape(o.Elem, k.Elem, inScope)
		}
	case ast.SliceType:
		if k, ok := known.(ast.SliceType); ok {
			return fitsShape(o.Elem, k.Elem, inScope)
		}
	case ast.TupleType:
		if k, ok := known.(ast.TupleType); ok {
			return fitsAll(o.Elems, k.Elems, inScope)
		}
	case ast.StructType:
		if k, ok := known.(ast.StructType); ok && k.Name == o.Name {
			return fitsAll(o.Args, k.Args, inScope)
		}
	case ast.EnumType:
		if k, ok := known.(ast.EnumType); ok && k.Name == o.Name {
			return fitsAll(o.Args, k.Args, inScope)
		}
	}
	return ast.Equal(open, known)
}

func fitsAll(open, known []ast.Type, inScope map[string]bool) bool {
	if len(open) != len(known) {
		return false
	}
	for i := range open {
		if !fitsShape(open[i], known[i], inScope) {
			return false
		}
	}
	return true
}

func (c *checker) errMissingReturnType(fn *ast.FuncDecl) {
	c.errfCode(fn.P, "E081", "missing return type on function %q; declare it explicitly (use `: ()` if it returns nothing)", fn.Name)
}

func (c *checker) inferReturnType(fn *ast.FuncDecl, rets []ast.Type) {
	var unified ast.Type
	hasVoid := false
	for _, t := range rets {
		if t == nil {
			hasVoid = true
			continue
		}
		if unified == nil {
			unified = t
			continue
		}
		if u, ok := unifyReturnType(unified, t); ok {
			unified = u
		} else {
			c.errfCode(fn.P, "E002", "cannot infer return type for %q: conflicting return types %s and %s; add an explicit return type", fn.Name, unified, t)
		}
	}
	if unified == nil {
		return
	}
	if hasVoid {
		c.errfCode(fn.P, "E012", "function %q returns a value on some paths but not others; add an explicit return type", fn.Name)
	}
	sig := c.info.FuncSigs[fn.Name]
	if sig != nil && typeMentionsSig(unified, sig) {
		c.errfCode(fn.P, "E002", "cannot infer return type for %q: it returns itself; add an explicit return type", fn.Name)
		return
	}
	fn.ReturnType = unified
	if sig != nil {
		sig.Result = unified
	}
	switch unified.(type) {
	case ast.NumberType, ast.FloatType:
	default:
		return
	}
	if isPolymorphicNumeric(unified) {
		return
	}
	ast.Walk(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Return:
			if x.Value != nil {
				c.settleNumeric(x.Value, unified)
			}
		}
		return true
	})
}

func typeMentionsSig(t ast.Type, sig *ast.FuncType) bool {
	switch x := t.(type) {
	case *ast.FuncType:
		if x == sig {
			return true
		}
		for _, p := range x.Params {
			if typeMentionsSig(p, sig) {
				return true
			}
		}
		return typeMentionsSig(x.Result, sig)
	case ast.ArrayType:
		return typeMentionsSig(x.Elem, sig)
	case ast.SliceType:
		return typeMentionsSig(x.Elem, sig)
	case ast.StreamType:
		return typeMentionsSig(x.Elem, sig)
	case ast.TupleType:
		for _, e := range x.Elems {
			if typeMentionsSig(e, sig) {
				return true
			}
		}
	case ast.StructType:
		for _, a := range x.Args {
			if typeMentionsSig(a, sig) {
				return true
			}
		}
	case ast.EnumType:
		for _, a := range x.Args {
			if typeMentionsSig(a, sig) {
				return true
			}
		}
	}
	return false
}

func unifyReturnType(a, b ast.Type) (ast.Type, bool) {
	if t, ok := settledBesideLiteral(a, b); ok {
		return t, true
	}
	if t, ok := settledBesideLiteral(b, a); ok {
		return t, true
	}
	if ast.Equal(a, b) {
		return a, true
	}
	if _, ok := a.(ast.NeverType); ok {
		return b, true
	}
	if _, ok := b.(ast.NeverType); ok {
		return a, true
	}
	ea, aok := a.(ast.EnumType)
	eb, bok := b.(ast.EnumType)
	if aok && bok && ea.Name == eb.Name {
		return mergeEnumInference(ea, eb)
	}
	// An empty array literal has no element type of its own.
	if aa, ok := a.(ast.ArrayType); ok {
		if ab, ok := b.(ast.ArrayType); ok {
			if aa.Elem == nil {
				return b, true
			}
			if ab.Elem == nil {
				return a, true
			}
		}
	}
	return a, false
}

// settleLiteralResult gives the open literal parts of the result of the
// lambda fn their default types: i32, or i64 for a literal that needs it, or
// f64.
func (c *checker) settleLiteralResult(fn *ast.FuncDecl) {
	if !holdsPolymorphicNumeric(fn.ReturnType) {
		return
	}
	var vals []ast.Expr
	ast.Walk(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Return:
			if x.Value != nil {
				vals = append(vals, x.Value)
			}
		}
		return true
	})
	w := fn.ReturnType
	for _, v := range vals {
		if wide := c.widenGenericValue(v, w); wide != nil {
			w = wide
			break
		}
	}
	if wide := c.widenCompositeByLiterals(w, vals...); wide != nil {
		w = wide
	}
	w = defaultLiteralParts(w)
	for _, v := range vals {
		c.settleNumeric(v, w)
	}
	fn.ReturnType = w
}

// defaultLiteralParts gives each open number in t its default type.
func defaultLiteralParts(t ast.Type) ast.Type {
	return mapNumberParts(t, settledLiteralType)
}

// defaultIntegerParts gives each open integer part of t its default type. An
// open float part stays open, so that a later use can still settle it.
func defaultIntegerParts(t ast.Type) ast.Type {
	return mapNumberParts(t, func(part ast.Type) ast.Type {
		if isFloat(part) {
			return part
		}
		return settledLiteralType(part)
	})
}

// mapNumberParts is t with number applied to each part that has no parts.
func mapNumberParts(t ast.Type, number func(ast.Type) ast.Type) ast.Type {
	parts := func(ts []ast.Type) []ast.Type {
		out := make([]ast.Type, len(ts))
		for i, p := range ts {
			out[i] = mapNumberParts(p, number)
		}
		return out
	}
	switch tt := t.(type) {
	case ast.TupleType:
		return ast.TupleType{Elems: parts(tt.Elems)}
	case ast.ArrayType:
		return ast.ArrayType{Elem: mapNumberParts(tt.Elem, number)}
	case ast.SliceType:
		return ast.SliceType{Elem: mapNumberParts(tt.Elem, number)}
	case ast.StructType:
		tt.Args = parts(tt.Args)
		return tt
	case ast.EnumType:
		tt.Args = parts(tt.Args)
		return tt
	}
	return number(t)
}

// fillOpenNumbers gives each open number in t the settled number type that is
// in the same place in from. t and from differ only in the types of numbers.
func fillOpenNumbers(t, from ast.Type) ast.Type {
	parts := func(ts, froms []ast.Type) []ast.Type {
		out := make([]ast.Type, len(ts))
		for i, p := range ts {
			out[i] = fillOpenNumbers(p, froms[i])
		}
		return out
	}
	switch tt := t.(type) {
	case ast.TupleType:
		return ast.TupleType{Elems: parts(tt.Elems, from.(ast.TupleType).Elems)}
	case ast.ArrayType:
		return ast.ArrayType{Elem: fillOpenNumbers(tt.Elem, from.(ast.ArrayType).Elem)}
	case ast.StructType:
		tt.Args = parts(tt.Args, from.(ast.StructType).Args)
		return tt
	case ast.EnumType:
		tt.Args = parts(tt.Args, from.(ast.EnumType).Args)
		return tt
	}
	if settled, ok := settledBesideLiteral(from, t); ok {
		return settled
	}
	return t
}

// settledBesideLiteral gives the settled number type a when b is an open
// literal of the same kind.
func settledBesideLiteral(a, b ast.Type) (ast.Type, bool) {
	switch at := a.(type) {
	case ast.NumberType:
		bt, ok := b.(ast.NumberType)
		return a, ok && bt.Polymorphic && !at.Polymorphic
	case ast.FloatType:
		bt, ok := b.(ast.FloatType)
		return a, ok && bt.Polymorphic && !at.Polymorphic
	}
	return nil, false
}

// callNeverReturns reports a call that never returns: one that resolved to
// the builtin exit, or a direct call of a function with the result `never`.
func (info *Info) callNeverReturns(e ast.Expr) bool {
	call, ok := e.(*ast.Call)
	if !ok || info == nil {
		return false
	}
	if info.IntrinsicCalls[call].Kind == IntrinsicExit {
		return true
	}
	id, ok := call.Callee.(*ast.Ident)
	return ok && !id.Builtin && !info.LocalCallees[call] && info.Never[id.Name]
}

func (c *checker) ownedExprDiverges(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BlockExpr:
		return c.blockDiverges(&ast.Block{Stmts: x.Stmts})
	case *ast.IfExpr:
		return c.ownedExprDiverges(x.Then) && c.ownedExprDiverges(x.Else)
	case *ast.MatchExpr:
		if len(x.Arms) == 0 {
			return false
		}
		for _, arm := range x.Arms {
			if !c.ownedExprDiverges(arm.Body) {
				return false
			}
		}
		return true
	}
	return c.info.callNeverReturns(e)
}

func (c *checker) checkBlock(b *ast.Block, parent *scope) {
	if b.IsUnsafe {
		c.unsafeDepth++
		defer func() { c.unsafeDepth-- }()
	}
	s := newScope(parent)
	if b.Sugar != nil && b.Sugar.RangeHigh != nil {
		c.typeRangeBounds(b, s)
	}
	prevMutualRec := c.mutualRecSiblings
	var localFns []*ast.FuncDecl
	for _, st := range b.Stmts {
		fn, ok := st.(*ast.FuncDecl)
		if !ok || !fn.IsLocal {
			continue
		}
		localFns = append(localFns, fn)
	}
	if len(localFns) > 1 {
		c.mutualRecSiblings = detectMutualRecSCCs(localFns)
		c.recordLateBinders(b)
	} else {
		c.mutualRecSiblings = nil
	}
	siblings := c.mutualRecSiblings
	for i, st := range b.Stmts {
		// Nested functions that call each other are in scope from the first of them.
		if first, ok := st.(*ast.FuncDecl); ok && first.IsLocal && siblings[first.Name] == first.Name {
			for _, fn := range localFns {
				if siblings[fn.Name] == first.Name {
					s.set(fn.Name, paramSig(fn.Params, fn.ReturnType, fn.ReturnOwn))
				}
			}
		}
		b.Stmts[i] = c.checkStmtLoweringForEach(st, s)
	}
	c.mutualRecSiblings = prevMutualRec
}

// typeRangeBounds gives the bounds and the index of a desugared range `for`
// the common type of its typed bounds.
func (c *checker) typeRangeBounds(b *ast.Block, s *scope) {
	fe := b.Sugar
	if len(b.Stmts) < 3 {
		return
	}
	lo, loOk := b.Stmts[0].(*ast.Var)
	hi, hiOk := b.Stmts[1].(*ast.Var)
	if !loOk || !hiOk {
		return
	}
	var typed []ast.Type
	for _, v := range []*ast.Var{lo, hi} {
		if c.intLiteralTree(v.Init) {
			continue
		}
		got := c.checkExpr(v.Init, s)
		if t, ok := got.(ast.NumberType); ok && t.Polymorphic {
			continue
		} else if ok {
			typed = append(typed, t)
		} else if got != nil {
			c.errfCode(v.Init.Pos(), "E009", "a range bound needs an integer type, got %s", got)
			v.Init = &ast.NumberLit{P: v.Init.Pos()}
		}
	}
	if len(typed) == 0 {
		return
	}
	t := typed[0]
	if len(typed) == 2 {
		joined, ok := ast.CommonInteger(typed[0], typed[1])
		if !ok {
			op := ".."
			if fe.RangeIncl {
				op = "..="
			}
			c.errfCode(lo.Init.Pos(), "E009", "operator %q requires both operands to share an integer type; got %s and %s — use `as` for explicit conversion", op, typed[0], typed[1])
			hi.Init = &ast.CastExpr{P: hi.Init.Pos(), Inner: hi.Init, Target: typed[0]}
			return
		}
		t = joined
	}
	for _, st := range b.Stmts {
		if v, ok := st.(*ast.Var); ok && (v == lo || v == hi || v.Name == fe.Var) {
			v.Type = t
		}
		if loop, ok := st.(*ast.For); ok {
			if v, ok := loop.Init.(*ast.Var); ok && v.Name == fe.Var {
				v.Type = t
			}
		}
	}
}

func (c *checker) checkBlockExpr(n *ast.BlockExpr, parent *scope) ast.Type {
	return c.checkBlockExprAt(n, parent, nil)
}

// checkBlockExprAt checks a block whose value is expected to be of the enum
// type want; a nil want expects nothing of it.
func (c *checker) checkBlockExprAt(n *ast.BlockExpr, parent *scope, want ast.Type) ast.Type {
	if n.Unsafe {
		c.unsafeDepth++
		defer func() { c.unsafeDepth-- }()
	}
	// The statements of the block set their own expected types, and the
	// tail gets the type that the block is expected to have.
	expected := c.expectedType
	s := newScope(parent)
	prevMutualRec := c.mutualRecSiblings
	c.mutualRecSiblings = nil
	for i, st := range n.Stmts {
		n.Stmts[i] = c.checkStmtLoweringForEach(st, s)
	}
	c.mutualRecSiblings = prevMutualRec
	if n.Tail == nil {
		if c.stmtsDiverge(n.Stmts) {
			return ast.NeverType{}
		}
		c.errfCode(n.P, "E061", "block-expression has no trailing value; a value is required here — end the block with an expression that has no `;` after it")
		return nil
	}
	if want != nil {
		return c.checkArmAt(&n.Tail, s, want)
	}
	t := c.checkExprAt(n.Tail, s, expected)
	if isCompositeType(t) {
		c.recordArmJoin(n, t)
	}
	return t
}

// checkArmAt checks a branch of a value `if` or `match` where the enum want
// is expected. A payload that the branch gives a dyn slot of want boxes to it.
// checkArmAt is the type of the arm of a value `if` or `match` at the type
// want. An arm that has no type because of an error counts in c.armFaults. A
// later check of the arm gives its diagnostic no second time, so
// c.faultedArms keeps the arm.
func (c *checker) checkArmAt(holder *ast.Expr, s *scope, want ast.Type) ast.Type {
	arm, before := *holder, len(c.errors)
	t := c.armTypeAt(holder, s, want)
	if c.armTypes == nil {
		c.armTypes = map[ast.Expr]ast.Type{}
	}
	c.armTypes[*holder] = t
	if t == nil && (len(c.errors) > before || c.faultedArms[arm]) {
		if c.faultedArms == nil {
			c.faultedArms = map[ast.Expr]bool{}
		}
		c.faultedArms[arm] = true
		c.armFaults++
	}
	return t
}

func (c *checker) armTypeAt(holder *ast.Expr, s *scope, want ast.Type) ast.Type {
	if _, isEnum := want.(ast.EnumType); !isEnum {
		return c.checkExprAt(*holder, s, want)
	}
	if b, isBlock := (*holder).(*ast.BlockExpr); isBlock {
		saved := c.expectedType
		c.expectedType = want
		t := c.checkBlockExprAt(b, s, want)
		c.expectedType = saved
		return t
	}
	return c.maybeCoerceToDyn(want, holder, c.checkExprAt(*holder, s, want), s)
}

func (c *checker) stmtsDiverge(stmts []ast.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	return c.stmtDiverges(stmts[len(stmts)-1])
}

// recordLateBinders records, for each function of a cycle in b, the names
// that b binds between the first function of the cycle and that function.
func (c *checker) recordLateBinders(b *ast.Block) {
	between := map[string]map[string]bool{}
	bind := func(own string, names ...string) {
		for first, set := range between {
			if first == own {
				continue
			}
			for _, name := range names {
				set[name] = true
			}
		}
	}
	for _, st := range b.Stmts {
		switch n := st.(type) {
		case *ast.Var:
			bind("", n.Name)
		case *ast.Destructure:
			bind("", destructureNames(n)...)
		case *ast.FuncDecl:
			if !n.IsLocal {
				continue
			}
			first := c.mutualRecSiblings[n.Name]
			bind(first, n.Name)
			if first == n.Name {
				between[first] = map[string]bool{}
			} else if len(between[first]) > 0 {
				if c.lateBinders == nil {
					c.lateBinders = map[*ast.FuncDecl]map[string]bool{}
				}
				c.lateBinders[n] = maps.Clone(between[first])
			}
		}
	}
}

func destructureNames(d *ast.Destructure) []string {
	names := append([]string{}, d.Names...)
	if d.AtName != "" {
		names = append(names, d.AtName)
	}
	for _, nested := range d.Nested {
		names = append(names, destructureNames(nested)...)
	}
	return names
}

// detectMutualRecSCCs maps each function of a cycle to the first function of the cycle in fns.
func detectMutualRecSCCs(fns []*ast.FuncDecl) map[string]string {
	order := map[string]int{}
	for i, fn := range fns {
		order[fn.Name] = i
	}
	out := map[string]string{}
	for _, group := range MutualRecGroups(fns) {
		first := group[0]
		for _, name := range group {
			if order[name] < order[first] {
				first = name
			}
		}
		for _, name := range group {
			out[name] = first
		}
	}
	return out
}

// MutualRecGroups has one list for each set of the functions of fns that call each other.
func MutualRecGroups(fns []*ast.FuncDecl) [][]string {
	siblings := map[string]*ast.FuncDecl{}
	for _, fn := range fns {
		siblings[fn.Name] = fn
	}
	adj := map[string][]string{}
	for _, fn := range fns {
		seen := map[string]bool{}
		walkBodyForNames(fn.Body, fn.Name, siblings, seen)
		out := make([]string, 0, len(seen))
		for name := range seen {
			out = append(out, name)
		}
		adj[fn.Name] = out
	}
	index := 0
	indices := map[string]int{}
	lowlinks := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var out [][]string
	var strongconnect func(name string)
	strongconnect = func(name string) {
		indices[name] = index
		lowlinks[name] = index
		index++
		stack = append(stack, name)
		onStack[name] = true
		for _, succ := range adj[name] {
			if _, ok := indices[succ]; !ok {
				strongconnect(succ)
				if lowlinks[succ] < lowlinks[name] {
					lowlinks[name] = lowlinks[succ]
				}
			} else if onStack[succ] {
				if indices[succ] < lowlinks[name] {
					lowlinks[name] = indices[succ]
				}
			}
		}
		if lowlinks[name] == indices[name] {
			var scc []string
			for {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[top] = false
				scc = append(scc, top)
				if top == name {
					break
				}
			}
			if len(scc) >= 2 {
				out = append(out, scc)
			}
		}
	}
	for _, fn := range fns {
		if _, ok := indices[fn.Name]; !ok {
			strongconnect(fn.Name)
		}
	}
	return out
}

func walkBodyForNames(b *ast.Block, selfName string, siblings map[string]*ast.FuncDecl, seen map[string]bool) {
	if b == nil {
		return
	}
	for _, st := range b.Stmts {
		walkStmtForNames(st, selfName, siblings, seen)
	}
}

func walkStmtForNames(s ast.Stmt, selfName string, siblings map[string]*ast.FuncDecl, seen map[string]bool) {
	switch n := s.(type) {
	case *ast.Block:
		walkBodyForNames(n, selfName, siblings, seen)
	case *ast.If:
		walkExprForNames(n.Cond, selfName, siblings, seen)
		walkStmtForNames(n.Then, selfName, siblings, seen)
		walkStmtForNames(n.Else, selfName, siblings, seen)
	case *ast.While:
		walkExprForNames(n.Cond, selfName, siblings, seen)
		walkStmtForNames(n.Body, selfName, siblings, seen)
	case *ast.Loop:
		walkStmtForNames(n.Body, selfName, siblings, seen)
	case *ast.For:
		walkStmtForNames(n.Init, selfName, siblings, seen)
		walkExprForNames(n.Cond, selfName, siblings, seen)
		walkStmtForNames(n.Step, selfName, siblings, seen)
		walkStmtForNames(n.Body, selfName, siblings, seen)
	case *ast.Return:
		walkExprForNames(n.Value, selfName, siblings, seen)
	case *ast.Var:
		walkExprForNames(n.Init, selfName, siblings, seen)
	case *ast.Destructure:
		walkExprForNames(n.Init, selfName, siblings, seen)
	case *ast.ExprStmt:
		walkExprForNames(n.Expr, selfName, siblings, seen)
	case *ast.Match:
		walkExprForNames(n.Tag, selfName, siblings, seen)
		for _, arm := range n.Arms {
			if arm.Literal != nil {
				walkExprForNames(arm.Literal, selfName, siblings, seen)
			}
			walkExprForNames(arm.Guard, selfName, siblings, seen)
			walkBodyForNames(arm.Body, selfName, siblings, seen)
		}
	case *ast.Defer:
		walkExprForNames(n.Expr, selfName, siblings, seen)
	}
}

func walkExprForNames(e ast.Expr, selfName string, siblings map[string]*ast.FuncDecl, seen map[string]bool) {
	if e == nil {
		return
	}
	switch n := e.(type) {
	case *ast.Ident:
		if n.Name != selfName {
			if _, ok := siblings[n.Name]; ok {
				seen[n.Name] = true
			}
		}
	case *ast.Binary:
		walkExprForNames(n.Left, selfName, siblings, seen)
		walkExprForNames(n.Right, selfName, siblings, seen)
	case *ast.Unary:
		walkExprForNames(n.Operand, selfName, siblings, seen)
	case *ast.CastExpr:
		walkExprForNames(n.Inner, selfName, siblings, seen)
	case *ast.DowncastExpr:
		walkExprForNames(n.Inner, selfName, siblings, seen)
	case *ast.SliceExpr:
		walkExprForNames(n.Source, selfName, siblings, seen)
		walkExprForNames(n.Low, selfName, siblings, seen)
		walkExprForNames(n.High, selfName, siblings, seen)
	case *ast.Call:
		walkExprForNames(n.Callee, selfName, siblings, seen)
		for _, a := range n.Args {
			walkExprForNames(a, selfName, siblings, seen)
		}
	case *ast.Index:
		walkExprForNames(n.Array, selfName, siblings, seen)
		walkExprForNames(n.Idx, selfName, siblings, seen)
	case *ast.ArrayLit:
		for _, el := range n.Elems {
			walkExprForNames(el, selfName, siblings, seen)
		}
	case *ast.Assign:
		walkExprForNames(n.Target, selfName, siblings, seen)
		walkExprForNames(n.Value, selfName, siblings, seen)
	case *ast.IfExpr:
		walkExprForNames(n.Cond, selfName, siblings, seen)
		walkExprForNames(n.Then, selfName, siblings, seen)
		walkExprForNames(n.Else, selfName, siblings, seen)
	case *ast.TryOp:
		walkExprForNames(n.Inner, selfName, siblings, seen)
	case *ast.MatchExpr:
		walkExprForNames(n.Tag, selfName, siblings, seen)
		for _, arm := range n.Arms {
			if arm.Literal != nil {
				walkExprForNames(arm.Literal, selfName, siblings, seen)
			}
			walkExprForNames(arm.Guard, selfName, siblings, seen)
			walkExprForNames(arm.Body, selfName, siblings, seen)
		}
	case *ast.BlockExpr:
		for _, st := range n.Stmts {
			walkStmtForNames(st, selfName, siblings, seen)
		}
		walkExprForNames(n.Tail, selfName, siblings, seen)
	case *ast.StructLit:
		if n.Base != nil {
			walkExprForNames(n.Base, selfName, siblings, seen)
		}
		for _, f := range n.Fields {
			walkExprForNames(f.Value, selfName, siblings, seen)
		}
	case *ast.FieldAccess:
		walkExprForNames(n.Target, selfName, siblings, seen)
	case *ast.FString:
		for _, p := range n.Parts {
			walkExprForNames(p.Expr, selfName, siblings, seen)
		}
		walkExprForNames(n.Desugared, selfName, siblings, seen)
	case *ast.TupleLit:
		for _, el := range n.Elems {
			walkExprForNames(el, selfName, siblings, seen)
		}
	case *ast.MapLit:
		for _, ent := range n.Entries {
			walkExprForNames(ent.Key, selfName, siblings, seen)
			walkExprForNames(ent.Value, selfName, siblings, seen)
		}
	case *ast.Lambda:
		walkBodyForNames(n.Body, selfName, siblings, seen)
	}
}

// wideLiteralDefault gives i64 to an open integer literal e that does not
// fit in i32, as a let does. Any other type t stays as it is.
func (c *checker) wideLiteralDefault(e ast.Expr, t ast.Type) ast.Type {
	if n, ok := t.(ast.NumberType); ok && n.Polymorphic {
		if def := c.polymorphicIntDefault(e); def.Width == 64 {
			c.settleInt(e, def)
			return def
		}
	}
	return t
}

// mapLitColumns gives the keys and the values of the map literal n.
func mapLitColumns(n *ast.MapLit) ([]ast.Expr, []ast.Expr) {
	keys := make([]ast.Expr, len(n.Entries))
	values := make([]ast.Expr, len(n.Entries))
	for i, ent := range n.Entries {
		keys[i] = ent.Key
		values[i] = ent.Value
	}
	return keys, values
}

// checkMapEntry checks a map literal entry with the key and value types that
// its map takes, and gives the types that the entry settles to.
func (c *checker) checkMapEntry(ent ast.MapEntry, key, value ast.Type, s *scope) (ast.Type, ast.Type) {
	c.expectedType = key
	kt := c.checkExpr(ent.Key, s)
	c.expectedType = value
	vt := c.checkExpr(ent.Value, s)
	c.expectedType = nil
	c.settleNumeric(ent.Key, key)
	c.settleNumeric(ent.Value, value)
	return c.postSettleType(ent.Key, kt), c.postSettleType(ent.Value, vt)
}

// mapColumnType is the type that the entry part e of type t takes in a map
// literal column of type column. A float column takes an integer literal.
func (c *checker) mapColumnType(e ast.Expr, t, column ast.Type) ast.Type {
	if isFloat(column) && c.intLiteralTree(e) {
		return column
	}
	return t
}

func (c *checker) labelInScope(label string) bool {
	return slices.Contains(c.loopLabels, label)
}

// heldExit reports a jump that leaves a deferred action.
func (c *checker) heldExit(word string, pos ast.Position) {
	c.errfCode(pos, "E079", "`%s` is not allowed to leave %s action: a deferred action must run to its end", word, c.heldAction)
}

func (c *checker) checkJump(word, label string, pos ast.Position) {
	switch {
	case c.loopDepth == 0 && c.heldAction != "":
		c.heldExit(word, pos)
	case c.loopDepth == 0:
		c.errfCode(pos, "E011", "%s outside of a loop", word)
	case label == "" || c.labelInScope(label):
	case slices.Contains(c.heldLabels, label):
		c.heldExit(word, pos)
	default:
		c.errfCode(pos, "E058", "%s label %q does not match any enclosing loop", word, label)
	}
}

func (c *checker) checkStmt(st ast.Stmt, s *scope) {
	switch n := st.(type) {
	case *ast.Block:
		c.checkBlock(n, s)
	case *ast.If:
		t := c.checkExpr(n.Cond, s)
		if t != nil && !ast.Equal(t, ast.BoolType{}) {
			c.errfCode(n.Cond.Pos(), "E008", "if condition must be bool, got %s", t)
		}
		n.Then = c.checkStmtLoweringForEach(n.Then, s)
		if n.Else != nil {
			n.Else = c.checkStmtLoweringForEach(n.Else, s)
		}
	case *ast.While:
		t := c.checkExpr(n.Cond, s)
		if t != nil && !ast.Equal(t, ast.BoolType{}) {
			c.errfCode(n.Cond.Pos(), "E008", "while condition must be bool, got %s", t)
		}
		c.loopDepth++
		if n.Label != "" {
			c.loopLabels = append(c.loopLabels, n.Label)
		}
		n.Body = c.checkStmtLoweringForEach(n.Body, s)
		if n.Label != "" {
			c.loopLabels = c.loopLabels[:len(c.loopLabels)-1]
		}
		c.loopDepth--
	case *ast.Loop:
		c.loopDepth++
		if n.Label != "" {
			c.loopLabels = append(c.loopLabels, n.Label)
		}
		n.Body = c.checkStmtLoweringForEach(n.Body, s)
		if n.Label != "" {
			c.loopLabels = c.loopLabels[:len(c.loopLabels)-1]
		}
		c.loopDepth--
	case *ast.For:
		inner := newScope(s)
		if n.Init != nil {
			c.checkStmt(n.Init, inner)
		}
		ct := c.checkExpr(n.Cond, inner)
		if ct != nil && !ast.Equal(ct, ast.BoolType{}) {
			c.errfCode(n.Cond.Pos(), "E008", "for condition must be bool, got %s", ct)
		}
		c.loopDepth++
		if n.Label != "" {
			c.loopLabels = append(c.loopLabels, n.Label)
		}
		body := inner
		if n.RangeIndex != "" {
			body = newScope(inner)
			body.rangeBody = n.RangeIndex
		}
		n.Body = c.checkStmtLoweringForEach(n.Body, body)
		if n.Step != nil {
			c.checkStmt(n.Step, inner)
		}
		if n.Label != "" {
			c.loopLabels = c.loopLabels[:len(c.loopLabels)-1]
		}
		c.loopDepth--
	case *ast.Break:
		c.checkJump("break", n.Label, n.P)
	case *ast.Continue:
		c.checkJump("continue", n.Label, n.P)
	case *ast.Return:
		if c.heldAction != "" {
			c.heldExit("return", n.P)
		}
		want := c.current.ReturnType
		if c.inferReturns != nil && c.current.ReturnUnannotated {
			if n.Value == nil {
				*c.inferReturns = append(*c.inferReturns, nil)
				return
			}
			got := c.checkExpr(n.Value, s)
			if c.failedExprs[n.Value] {
				if c.failedReturns == nil {
					c.failedReturns = map[*ast.FuncDecl]bool{}
				}
				c.failedReturns[c.current] = true
				return
			}
			got = c.postSettleType(n.Value, got)
			if isFloat(got) && !isPolymorphicNumeric(got) {
				// A float type argument is stored as f64, so a tree of open
				// float calls reads as an open float literal here.
				if locals, open := c.litFloatTreeLocals(n.Value, nil); open && len(locals) == 0 {
					got = ast.FloatType{Polymorphic: true}
				}
			}
			*c.inferReturns = append(*c.inferReturns, got)
			return
		}
		c.stampLambdaAt(n.Value, want, nil, nil)
		if c.unknownReturnFuncs[c.current] {
			if n.Value != nil {
				c.checkExpr(n.Value, s)
			}
			return
		}
		if n.Value == nil {
			if !ast.Equal(want, ast.VoidType{}) {
				c.errfCode(n.P, "E012", "return without value in function returning %s", want)
			}
			return
		}
		c.setElemHintFor(n.Value, want)
		c.expectedType = want
		c.keepLitFuncValueFor(n.Value, want)
		got := c.checkExpr(n.Value, s)
		c.expectedType = nil
		c.elemHint = nil
		c.settleNumeric(n.Value, want)
		got = c.postSettleType(n.Value, got)
		got = c.maybeCoerceToDyn(want, &n.Value, got, s)
		c.refineCallTypeArgsFromDest(n.Value, want)
		if _, isLit := n.Value.(*ast.ArrayLit); isLit && isArrayViewLend(want, got) {
			c.lendArrayAsView(&n.Value, want, got, false)
			got = want
		}
		if got != nil && !c.valueFits(n.Value, want, got) {
			c.errfCode(n.P, "E002", "return value: expected %s, got %s%s", want, got, assignHint(want, got))
		}
	case *ast.Defer:
		if pos, found := firstTryOp(n.Expr); found {
			kind := "a `defer`"
			if n.OnError {
				kind = "an `errdefer`"
			}
			c.errfCode(pos, "E079", "`?` is not allowed inside %s action: it propagates a failure to the caller, and a deferred action has no caller to propagate to", kind)
			prevInfer := c.inferReturns
			c.inferReturns = nil
			defer func() { c.inferReturns = prevInfer }()
		}
		prevDepth, prevLabels, prevHeld, prevHeldLabels := c.loopDepth, c.loopLabels, c.heldAction, c.heldLabels
		c.heldLabels = slices.Concat(c.heldLabels, c.loopLabels)
		c.loopDepth, c.loopLabels = 0, nil
		c.heldAction = "a `defer`"
		if n.OnError {
			c.heldAction = "an `errdefer`"
		}
		defer func() {
			c.loopDepth, c.loopLabels, c.heldAction, c.heldLabels = prevDepth, prevLabels, prevHeld, prevHeldLabels
		}()
		if blk, ok := n.Expr.(*ast.BlockExpr); ok {
			bs := newScope(s)
			prevMutualRec := c.mutualRecSiblings
			c.mutualRecSiblings = nil
			for i, st := range blk.Stmts {
				blk.Stmts[i] = c.checkStmtLoweringForEach(st, bs)
			}
			c.mutualRecSiblings = prevMutualRec
			if blk.Tail != nil {
				c.checkExpr(blk.Tail, bs)
			}
		} else {
			c.checkExpr(n.Expr, s)
		}
	case *ast.Var:
		if s.declaredHere(n.Name, false) {
			err := c.report(c.currentModule(), n.P, "E013", fmt.Sprintf("variable %q already declared in this scope", n.Name))
			if prior := s.vars[n.Name]; prior != nil && err != nil {
				err.Related = []diag.Label{{Pos: prior.P, Message: "previous declaration is here", Kind: diag.LabelSecondary}}
			}
		}
		// A recheck retains the inferred types. It infers again a type that
		// no use settled.
		if !n.WasAnnotated && n.Type != nil && c.holdsOpenEnum(n.Type) {
			n.Type = nil
		}
		unannotated := n.Type == nil
		stampLambdaResult(n.Init, n.Type)
		c.stampLambdaParts(n.Init, n.Type)
		c.setElemHintFor(n.Init, n.Type)
		c.expectedType = n.Type
		var openRoot *ast.Call
		var openChain []*ast.FuncType
		if unannotated {
			openRoot, openChain = c.openValueCall(n.Init, s)
			c.openCallLet = openRoot
		}
		if sl, ok := n.Init.(*ast.StructLit); ok && unannotated && !n.WasAnnotated {
			c.openStructLet = sl
		}
		c.keepLitFuncValue(n.Init)
		c.markLetJoins(n.Init)
		if n.WasAnnotated {
			c.markReadCallArgs(n.Init)
		}
		reported, recvs := len(c.errors), len(c.wideRecvs)
		got := c.checkExpr(n.Init, s)
		if n.Type == nil && len(c.wideRecvs) > recvs {
			c.settleWideReceivers(recvs)
			got = c.postSettleType(n.Init, got)
		}
		if !n.WasAnnotated && len(c.errors) > reported {
			// A type from an earlier check of a value that now fails is not kept.
			n.Type = nil
			unannotated = true
		}
		c.openCallLet = nil
		c.openStructLet = nil
		c.expectedType = nil
		c.elemHint = nil
		if n.Type != nil {
			c.settleNumeric(n.Init, n.Type)
			got = c.postSettleType(n.Init, got)
			c.stampStructTypeArgs(n.Init, n.Type)
			c.refineCallTypeArgsFromDest(n.Init, n.Type)
		}
		if n.Type == nil {
			if got == nil {
				if openArrayLit(n.Init) {
					c.errOpenArray(n.P)
				}
				if c.failedExprs[n.Init] {
					s.poisonVar(n.Name, n)
				} else {
					s.bindVar(n.Name, nil, n)
				}
				return
			}
			if c.keepsOpenArray(got, n.Init) {
				c.errOpenArray(n.P)
				s.poisonVar(n.Name, n)
				return
			}
			if widened := c.widenGenericValue(n.Init, got); widened != nil {
				got = widened
			}
			litLocal := false
			floatLocal := false
			if gn, ok := got.(ast.NumberType); ok && gn.Polymorphic {
				if def := c.polymorphicIntDefault(n.Init); def.Width == 64 {
					c.settleInt(n.Init, def)
					got = def
				} else {
					litLocal = true
				}
			} else {
				if holdsUntypedFloat(got) {
					c.promoteIntLiterals(n.Init, got)
					_, floatLocal = got.(ast.FloatType)
				}
				if widened := c.widenCompositeByLiterals(got, n.Init); widened != nil {
					c.settleNumeric(n.Init, widened)
					got = widened
				}
			}
			n.Type = got
			if emptyMapLit(n.Init) {
				n.Type = ast.StructType{Name: "Map"}
			}
			if litLocal || floatLocal {
				s.bindVar(n.Name, n.Type, n)
				c.info.VarTypes[n] = n.Type
				c.info.Locals[c.current] = append(c.info.Locals[c.current], n)
				c.beginLitLocal(n, s)
				c.litLocalOf[n].float = floatLocal
				if floatLocal {
					c.linkLitFloatTree(c.litLocalOf[n], n.Init)
				} else {
					c.linkLitPart(c.litLocalOf[n], n.Init, n.P)
				}
				return
			}
		} else if got != nil {
			if isArrayViewLend(n.Type, got) {
				c.lendArrayAsView(&n.Init, n.Type, got, false)
				got = n.Type
			}
			got = c.maybeCoerceToDyn(n.Type, &n.Init, got, s)
			if got != nil && !c.valueFits(n.Init, n.Type, got) {
				c.errfCode(n.P, "E003", "variable %q: expected %s, got %s%s", n.Name, n.Type, got, assignHint(n.Type, got))
			}
		}
		s.bindVar(n.Name, n.Type, n)
		c.info.VarTypes[n] = n.Type
		c.info.Locals[c.current] = append(c.info.Locals[c.current], n)
		if st, ok := n.Type.(ast.StructType); ok && unannotated {
			c.beginLitCompositeLocal(n, st.Args, s)
		}
		if et, ok := n.Type.(ast.EnumType); ok && unannotated {
			c.beginLitCompositeLocal(n, et.Args, s)
		}
		if unannotated {
			c.beginLitNestedLocal(n, s)
			c.defaultJoinedFloatParts(n, s)
		}
		if unannotated {
			c.beginOpenEnumLocal(n, s)
			c.beginOpenGenericCall(n, openRoot, openChain)
		}
	case *ast.Destructure:
		if n.Header {
			defer s.markHeaders(n)
		}
		got := c.checkExpr(n.Init, s)
		if widened := c.widenGenericValue(n.Init, got); widened != nil {
			got = widened
		}
		if widened := c.widenCompositeByLiterals(got, n.Init); widened != nil {
			c.settleNumeric(n.Init, widened)
			got = widened
		}
		if n.Fields != nil {
			c.checkStructDestructure(n, got, s)
			return
		}
		tup, ok := got.(ast.TupleType)
		if !ok {
			if got != nil {
				c.errfCode(n.P, "E024", "tuple destructure needs a tuple expression, got %s", got)
			} else if openArrayLit(n.Init) {
				c.errOpenArray(n.P)
			}
			s.poisonAll(n.Names)
			return
		}
		if len(tup.Elems) != len(n.Names) {
			c.errfCode(n.P, "E024", "tuple has %d elements, but %d names given", len(tup.Elems), len(n.Names))
			s.poisonAll(n.Names)
			return
		}
		if c.keepsOpenArray(tup, n.Init) {
			c.errOpenArray(n.P)
			s.poisonAll(n.Names)
			return
		}
		tempName := c.destructHolderName(n, s)
		tempVar := &ast.Var{P: n.P, Name: tempName, Type: tup, Init: n.Init}
		s.bindVar(tempName, tup, tempVar)
		c.info.VarTypes[tempVar] = tup
		c.info.Locals[c.current] = append(c.info.Locals[c.current], tempVar)
		c.beginLitNestedLocal(tempVar, s)
		for i, name := range n.Names {
			if s.declaredHere(name, n.Header) {
				c.errfCode(n.P, "E013", "variable %q already declared in this scope", name)
				continue
			}
			elemT := tup.Elems[i]
			v := &ast.Var{P: n.P, Name: name, Type: elemT}
			s.set(name, elemT)
			c.info.VarTypes[v] = elemT
			c.info.Locals[c.current] = append(c.info.Locals[c.current], v)
			c.bindDestructuredPart(tempVar, strconv.Itoa(i), v, s, nil)
		}
		for i := range n.Nested {
			if n.Nested[i] != nil {
				c.checkStmt(n.Nested[i], s)
			}
		}
	case *ast.ExprStmt:
		// No use settles a value that the statement drops.
		t := c.checkExpr(n.Expr, s)
		if t != nil && c.keepsOpenArray(t, n.Expr) {
			c.errDroppedOpenArray(n.Expr)
		}
		c.promoteIntLiterals(n.Expr, t)
		c.checkUnusedCollectionResult(n.Expr)
		c.checkDiscardedResult(n.Expr, t)
	case *ast.Match:
		c.checkMatch(n, s)
	case *ast.FuncDecl:
		c.checkLocalFunc(n, s)
	}
}

func (c *checker) destructHolderName(n *ast.Destructure, s *scope) string {
	if n.AtName == "" {
		n.TempName = c.destructTempName(n.P)
		return n.TempName
	}
	if s.declaredHere(n.AtName, n.Header) {
		c.errfCode(n.P, "E013", "variable %q already declared in this scope", n.AtName)
	}
	n.TempName = n.AtName
	return n.AtName
}

func (c *checker) destructTempName(pos ast.Position) string {
	base := fmt.Sprintf("__destruct_%d_%d", pos.Line, pos.Col)
	name := base
	for n := 1; c.localDeclared(name); n++ {
		name = fmt.Sprintf("%s_%d", base, n)
	}
	return name
}

func (c *checker) localDeclared(name string) bool {
	for _, v := range c.info.Locals[c.current] {
		if v.Name == name {
			return true
		}
	}
	return false
}

// patternNamesStruct reports whether a struct pattern that names *name
// matches a value of type st. own is the struct of the module that a bare
// name names. A pattern that names the generic struct of a monomorph clone
// takes the name of the clone.
func (c *checker) patternNamesStruct(name *string, own string, st ast.StructType) bool {
	if own != "" {
		*name = own
	}
	if *name == st.Name {
		return true
	}
	if sd := c.info.Structs[st.Name]; sd != nil && sd.Generic != "" && sd.Generic == *name {
		*name = st.Name
		return true
	}
	return false
}

func (c *checker) checkStructDestructure(n *ast.Destructure, got ast.Type, s *scope) {
	st, ok := got.(ast.StructType)
	if !ok {
		if got != nil {
			c.errfCode(n.P, "E024", "struct destructure needs a struct expression, got %s", got)
		}
		s.poisonAll(n.Names)
		return
	}
	sd := c.info.Structs[st.Name]
	if sd == nil {
		c.errfCode(n.P, "E043", "cannot find struct %q in this scope", demangle(st.Name))
		s.poisonAll(n.Names)
		return
	}
	if n.StructName != "" && !c.patternNamesStruct(&n.StructName, "", st) {
		c.errfCode(n.P, "E024", "struct destructure pattern names %s, but the expression is %s", n.StructName, st.Name)
		s.poisonAll(n.Names)
		return
	}
	c.checkOpaqueAccess(sd, n.P, "destructure a field of")
	c.checkStructPatternCovers(n.P, sd, n.Fields, n.RestWritten)
	var sub map[string]ast.Type
	if len(sd.TypeParams) > 0 && len(st.Args) == len(sd.TypeParams) {
		sub = make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = st.Args[i]
		}
	}
	tempName := c.destructHolderName(n, s)
	tempVar := &ast.Var{P: n.P, Name: tempName, Type: st, Init: n.Init}
	s.bindVar(tempName, st, tempVar)
	c.info.VarTypes[tempVar] = st
	c.info.Locals[c.current] = append(c.info.Locals[c.current], tempVar)
	c.beginLitCompositeLocal(tempVar, st.Args, s)
	c.beginLitNestedLocal(tempVar, s)
	for i, name := range n.Names {
		field := n.Fields[i]
		var ft ast.Type
		found := false
		for _, f := range sd.Fields {
			if f.Name == field {
				ft = f.Type
				if sub != nil {
					ft = substituteType(ft, sub)
				}
				found = true
				break
			}
		}
		if !found {
			declared := make([]string, 0, len(sd.Fields))
			for _, df := range sd.Fields {
				declared = append(declared, df.Name)
			}
			c.errUnknownField(n.P, n.P, st.Name, field, declared)
			s.poison(name)
			continue
		}
		if s.declaredHere(name, n.Header) {
			c.errfCode(n.P, "E013", "variable %q already declared in this scope", name)
			continue
		}
		v := &ast.Var{P: n.P, Name: name, Type: ft}
		s.set(name, ft)
		c.info.VarTypes[v] = ft
		c.info.Locals[c.current] = append(c.info.Locals[c.current], v)
		c.bindDestructuredPart(tempVar, field, v, s, nil)
	}
}

func (c *checker) payloadsExhaustive(arms []structArmPat) bool {
	var types []ast.Type
	var rows [][]coverPat
	for _, a := range arms {
		for len(types) < len(a.types) {
			types = append(types, nil)
		}
		for k, t := range a.types {
			if types[k] == nil {
				types[k] = t
			}
		}
	}
	for _, a := range arms {
		if a.guarded {
			continue
		}
		row := make([]coverPat, len(types))
		for k := range row {
			if k < len(a.payloads) {
				row[k] = c.coverPatOf(a.payloads[k])
			}
		}
		rows = append(rows, row)
	}
	return !c.coverUseful(rows, types)
}

type coverPat struct {
	ctor     string
	opaque   bool
	args     []coverPat
	argTypes []ast.Type
}

func (c *checker) coverPatOf(el *ast.TuplePatElem) coverPat {
	switch {
	case el == nil:
		return coverPat{}
	case el.IsStruct:
		sd := c.info.Structs[el.VariantName]
		if sd == nil {
			return coverPat{opaque: true}
		}
		fields := structArmPatOf(sd, el.VariantBindings, el.VariantFieldNames, el.VariantPayloads, el.VariantBindingTypes, false)
		args := make([]coverPat, len(fields.payloads))
		for i, field := range fields.payloads {
			args[i] = c.coverPatOf(field)
		}
		return coverPat{ctor: "{}", args: args, argTypes: fields.types}
	case el.Literal != nil:
		if b, ok := el.Literal.(*ast.BoolLit); ok && el.RangeHi == nil {
			return coverPat{ctor: strconv.FormatBool(b.Value)}
		}
		return coverPat{opaque: true}
	case el.VariantName != "":
		args := make([]coverPat, len(el.VariantBindings))
		for k := range args {
			if k < len(el.VariantPayloads) {
				args[k] = c.coverPatOf(el.VariantPayloads[k])
			}
		}
		return coverPat{ctor: el.VariantName, args: args, argTypes: el.VariantBindingTypes}
	case el.Nested != nil:
		args := make([]coverPat, len(el.Nested))
		for k := range el.Nested {
			args[k] = c.coverPatOf(&el.Nested[k])
		}
		return coverPat{ctor: "()", args: args, argTypes: el.NestedTypes}
	}
	return coverPat{}
}

type coverCtor struct {
	name  string
	arity int
}

func (c *checker) coverCtors(t ast.Type) []coverCtor {
	switch tt := t.(type) {
	case ast.EnumType:
		ed, ok := c.info.Enums[tt.Name]
		if !ok {
			return nil
		}
		out := make([]coverCtor, len(ed.Variants))
		for i, v := range ed.Variants {
			out[i] = coverCtor{name: v.Name, arity: len(v.Payloads)}
		}
		return out
	case ast.TupleType:
		return []coverCtor{{name: "()", arity: len(tt.Elems)}}
	case ast.StructType:
		if sd := c.info.Structs[tt.Name]; sd != nil {
			return []coverCtor{{name: "{}", arity: len(sd.Fields)}}
		}
	case ast.BoolType:
		return []coverCtor{{name: "false"}, {name: "true"}}
	}
	return nil
}

func (c *checker) coverUseful(rows [][]coverPat, types []ast.Type) bool {
	if len(types) == 0 {
		return len(rows) == 0
	}
	ctors := c.coverCtors(types[0])
	named := map[string]bool{}
	for _, r := range rows {
		if r[0].ctor != "" && !r[0].opaque {
			named[r[0].ctor] = true
		}
	}
	complete := len(ctors) > 0
	for _, k := range ctors {
		if !named[k.name] {
			complete = false
		}
	}
	if !complete {
		var rest [][]coverPat
		for _, r := range rows {
			if r[0].ctor == "" && !r[0].opaque {
				rest = append(rest, r[1:])
			}
		}
		return c.coverUseful(rest, types[1:])
	}
	for _, k := range ctors {
		argTypes := make([]ast.Type, k.arity)
		var split [][]coverPat
		for _, r := range rows {
			if r[0].opaque || r[0].ctor != "" && r[0].ctor != k.name {
				continue
			}
			args := r[0].args
			if r[0].ctor == "" || len(args) != k.arity {
				args = make([]coverPat, k.arity)
			}
			for i := range argTypes {
				if argTypes[i] == nil && i < len(r[0].argTypes) {
					argTypes[i] = r[0].argTypes[i]
				}
			}
			split = append(split, append(append([]coverPat{}, args...), r[1:]...))
		}
		if c.coverUseful(split, append(argTypes, types[1:]...)) {
			return true
		}
	}
	return false
}

func structArmPatOf(sd *ast.StructDecl, bindings, fieldNames []string, payloads []*ast.TuplePatElem, types []ast.Type, guarded bool) structArmPat {
	out := structArmPat{payloads: make([]*ast.TuplePatElem, len(sd.Fields)), types: make([]ast.Type, len(sd.Fields)), guarded: guarded}
	for k, b := range bindings {
		field := b
		if k < len(fieldNames) && fieldNames[k] != "" {
			field = fieldNames[k]
		}
		for i, f := range sd.Fields {
			if f.Name != field {
				continue
			}
			if k < len(payloads) {
				out.payloads[i] = payloads[k]
			}
			if k < len(types) {
				out.types[i] = types[k]
			}
		}
	}
	return out
}

func tupleArmPat(elems []ast.TuplePatElem, guarded bool, tup ast.TupleType) structArmPat {
	payloads := make([]*ast.TuplePatElem, len(elems))
	for k := range elems {
		payloads[k] = &elems[k]
	}
	return structArmPat{payloads: payloads, types: tup.Elems, guarded: guarded}
}

type structArmPat struct {
	payloads []*ast.TuplePatElem
	types    []ast.Type
	guarded  bool
}

func armPayloadsRefutable(payloads []*ast.TuplePatElem) bool {
	for _, el := range payloads {
		if el != nil && patElemRefutable(*el) {
			return true
		}
	}
	return false
}

func patElemRefutable(el ast.TuplePatElem) bool {
	if el.IsStruct {
		for _, sub := range el.VariantPayloads {
			if sub != nil && patElemRefutable(*sub) {
				return true
			}
		}
		return false
	}
	if el.VariantName != "" || el.Literal != nil {
		return true
	}
	for _, sub := range el.Nested {
		if patElemRefutable(sub) {
			return true
		}
	}
	return false
}

func (c *checker) bindArmPayloads(pos ast.Position, bindings []string, types []ast.Type, payloads []*ast.TuplePatElem, s, armScope *scope) {
	seen := map[string]bool{}
	for k, name := range bindings {
		var bt ast.Type
		if k < len(types) {
			bt = types[k]
		}
		if k < len(payloads) && payloads[k] != nil {
			slot := []ast.TuplePatElem{*payloads[k]}
			st := []ast.Type{bt}
			c.checkTuplePatElem(pos, slot, st, 0, bt, s, armScope, seen)
			*payloads[k] = slot[0]
			continue
		}
		if name == "" || name == "_" {
			continue
		}
		seen[name] = true
		armScope.bindPayload(name, bt)
	}
}

func scrutineeSub(ed *ast.EnumDecl, et ast.EnumType) map[string]ast.Type {
	sub := map[string]ast.Type{}
	if len(et.Args) != 0 && len(et.Args) != len(ed.TypeParams) {
		return sub
	}
	for i, p := range ed.TypeParams {
		sub[p] = ast.NeverType{}
		if len(et.Args) > 0 {
			if _, open := et.Args[i].(ast.UnboundType); !open {
				sub[p] = et.Args[i]
			}
		}
	}
	return sub
}

func (c *checker) resolveVariantBindings(pos ast.Position, ed *ast.EnumDecl, variant *ast.EnumVariant, bindings []string, sub map[string]ast.Type) ([]string, []ast.Type) {
	if len(bindings) != len(variant.Payloads) {
		c.errfCode(pos, "E015", "%s", payloadCountMsg(c.variantHintName(ed, variant.Name), len(variant.Payloads), len(bindings)))
	}
	outTypes := make([]ast.Type, len(bindings))
	for k := range bindings {
		if k < len(variant.Payloads) {
			outTypes[k] = substituteType(variant.Payloads[k], sub)
			if en, clash := c.payloadlessVariantNamed(bindings[k], outTypes[k]); clash {
				c.errPayloadlessVariantBinder(pos, bindings[k], en, "a payload slot")
			}
		}
	}
	return bindings, outTypes
}

func (c *checker) settleNamedVariantPattern(pos ast.Position, ed *ast.EnumDecl, variant *ast.EnumVariant, fields, bindings []string, payloads []*ast.TuplePatElem, rest bool) ([]string, []*ast.TuplePatElem) {
	if len(variant.FieldNames) == 0 {
		c.errfCode(pos, "E015", "variant %s has positional payloads; match it as %s(...), not %s { ... }",
			variant.Name, variant.Name, variant.Name)
		return bindings, payloads
	}
	outNames := make([]string, len(variant.FieldNames))
	var outPayloads []*ast.TuplePatElem
	bound := make([]bool, len(variant.FieldNames))
	for k, f := range fields {
		idx := slices.Index(variant.FieldNames, f)
		if idx < 0 {
			c.errfCode(pos, "E015", "variant %s has no field %q", c.variantHintName(ed, variant.Name), f)
			continue
		}
		if bound[idx] {
			c.errfCode(pos, "E015", "field %q bound more than once in pattern for %s", f, c.variantHintName(ed, variant.Name))
			continue
		}
		bound[idx] = true
		outNames[idx] = bindings[k]
		if k < len(payloads) && payloads[k] != nil {
			if outPayloads == nil {
				outPayloads = make([]*ast.TuplePatElem, len(variant.FieldNames))
			}
			outPayloads[idx] = payloads[k]
		}
	}
	omitted := false
	for i := range outNames {
		if !bound[i] {
			outNames[i] = "_"
			omitted = true
		}
	}
	if omitted && !rest {
		c.errMissingPatternFields(pos, variant.Name, variant.FieldNames)
	}
	return outNames, outPayloads
}

func (c *checker) errMissingPatternFields(pos ast.Position, name string, declared []string) {
	c.errfCode(pos, "E015", "named-field pattern for %s must bind all %d field(s) (%s), or end in `..` to leave the rest out",
		demangle(name), len(declared), strings.Join(declared, ", "))
}

func patternFields(bindings, fieldNames []string) []string {
	out := make([]string, len(bindings))
	for k, b := range bindings {
		out[k] = b
		if k < len(fieldNames) && fieldNames[k] != "" {
			out[k] = fieldNames[k]
		}
	}
	return out
}

func (c *checker) checkStructPatternCovers(pos ast.Position, sd *ast.StructDecl, fields []string, rest bool) {
	if rest {
		return
	}
	declared := make([]string, 0, len(sd.Fields))
	for _, f := range sd.Fields {
		declared = append(declared, f.Name)
	}
	for _, f := range fields {
		if !slices.Contains(declared, f) {
			return
		}
	}
	if slices.ContainsFunc(declared, func(f string) bool { return !slices.Contains(fields, f) }) {
		c.errMissingPatternFields(pos, sd.Name, declared)
	}
}

func (c *checker) errPayloadlessVariantBinder(pos ast.Position, name, enum, where string) {
	c.errfCode(pos, "E015", "%s is a payload-less variant of enum %s, but a bare name in %s is a binder that matches every value — write `%s()` to match the variant, or rename the binder",
		name, enum, where, name)
}

// missizedArmScope declares each name of a tuple pattern that has another
// number of elements than the value. A name gets no type, so the body of the
// arm has no E001 for it.
func missizedArmScope(at string, elems []ast.TuplePatElem, s *scope) *scope {
	out := newScope(s)
	if at != "" {
		out.set(at, nil)
	}
	declareUntypedPatNames(elems, out)
	return out
}

func declareUntypedPatNames(elems []ast.TuplePatElem, s *scope) {
	for i := range elems {
		el := &elems[i]
		if el.AtBinding != "" {
			s.set(el.AtBinding, nil)
		}
		switch {
		case el.Nested != nil:
			declareUntypedPatNames(el.Nested, s)
		case el.VariantName != "":
			for _, b := range el.VariantBindings {
				if b != "" && b != "_" {
					s.set(b, nil)
				}
			}
			for _, sub := range el.VariantPayloads {
				if sub != nil {
					declareUntypedPatNames([]ast.TuplePatElem{*sub}, s)
				}
			}
		case el.Literal == nil && !el.IsWildcard && el.Name != "":
			s.set(el.Name, nil)
		}
	}
}

func (c *checker) checkTuplePatElem(pos ast.Position, elems []ast.TuplePatElem, bindingTypes []ast.Type, k int, elT ast.Type, s, armScope *scope, seen map[string]bool) bool {
	el := &elems[k]
	bindingTypes[k] = elT
	if el.AtBinding != "" {
		if seen[el.AtBinding] {
			c.errfCode(pos, "E013", "variable %q already declared in this scope", el.AtBinding)
		} else {
			seen[el.AtBinding] = true
			armScope.names[el.AtBinding] = elT
		}
	}
	if el.Nested != nil {
		return c.checkTuplePatNestedElem(pos, el, k, elT, s, armScope, seen)
	}
	if el.VariantName != "" {
		if st, isStruct := elT.(ast.StructType); isStruct {
			return c.checkTuplePatStructElem(pos, el, st, s, armScope, seen)
		}
		c.checkTuplePatVariantElem(pos, el, elT, s, armScope, seen)
		return true
	}
	if el.Literal != nil {
		c.checkPatElemLiteral(pos, el.Literal, "literal pattern", k, elT, s)
		if el.RangeHi != nil {
			switch num := elT.(type) {
			case ast.NumberType:
				el.RangeUnsigned = !num.IsSigned()
			case ast.FloatType:
			default:
				c.errfCode(pos, "E035", "range patterns require a numeric scrutinee, got %s", elT)
			}
			c.checkPatElemLiteral(pos, el.RangeHi, "range pattern bound", k, elT, s)
		}
		return true
	}
	if el.IsWildcard {
		return false
	}
	if seen[el.Name] {
		c.errfCode(pos, "E013", "variable %q already declared in this scope", el.Name)
		return false
	}
	seen[el.Name] = true
	if en, clash := c.payloadlessVariantNamed(el.Name, elT); clash {
		c.errPayloadlessVariantBinder(pos, el.Name, en, "a tuple element")
	}
	armScope.bindPayload(el.Name, elT)
	return false
}

// checkPatElemLiteral settles the literal lit of a pattern part to the type elT
// of that part, and reports a literal of a different type.
func (c *checker) checkPatElemLiteral(pos ast.Position, lit ast.Expr, subject string, k int, elT ast.Type, s *scope) {
	litT := c.checkExpr(lit, s)
	if litT == nil {
		return
	}
	c.promoteIntLiterals(lit, elT)
	c.settleNumeric(lit, elT)
	litT = c.postSettleType(lit, litT)
	if !c.assignable(litT, elT) {
		c.errfCode(pos, "E035", "%s of type %s does not match tuple element %d of type %s", subject, litT, k, elT)
	}
}

func (c *checker) checkTuplePatNestedElem(pos ast.Position, el *ast.TuplePatElem, k int, elT ast.Type, s, armScope *scope, seen map[string]bool) bool {
	tup, isTuple := elT.(ast.TupleType)
	if !isTuple {
		c.errfCode(pos, "E035", "nested tuple pattern on tuple element %d, but the element has type %s", k, elT)
		declareUntypedPatNames(el.Nested, armScope)
		return true
	}
	if len(el.Nested) != len(tup.Elems) {
		c.errfCode(pos, "E035", "nested tuple pattern on element %d has %d elements, but that element is a tuple of %d", k, len(el.Nested), len(tup.Elems))
		declareUntypedPatNames(el.Nested, armScope)
		return true
	}
	el.NestedTypes = make([]ast.Type, len(el.Nested))
	refutable := false
	for j := range el.Nested {
		if c.checkTuplePatElem(pos, el.Nested, el.NestedTypes, j, tup.Elems[j], s, armScope, seen) {
			refutable = true
		}
	}
	return refutable
}

func (c *checker) checkTuplePatStructElem(pos ast.Position, el *ast.TuplePatElem, st ast.StructType, s, armScope *scope, seen map[string]bool) bool {
	if el.VariantFieldNames == nil {
		c.errfCode(pos, "E035", "a part of type %s only accepts the struct pattern `%s { … }` or `_`", st.Name, st.Name)
		poisonPatElem(el, armScope)
		return true
	}
	if !c.patternNamesStruct(&el.VariantName, el.StructName, st) {
		c.errfCode(pos, "E035", "struct pattern names %s, but the part it matches has type %s", el.VariantName, st.Name)
		poisonPatElem(el, armScope)
		return true
	}
	sd, known := c.info.Structs[st.Name]
	if !known {
		c.errfCode(pos, "E043", "cannot find struct %q in this scope", demangle(st.Name))
		return true
	}
	var sub map[string]ast.Type
	if len(sd.TypeParams) > 0 && len(st.Args) == len(sd.TypeParams) {
		sub = make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = st.Args[i]
		}
	}
	c.checkStructPatternCovers(pos, sd, patternFields(el.VariantBindings, el.VariantFieldNames), el.RestWritten)
	el.IsStruct = true
	if len(el.VariantFieldNames) > 0 {
		c.checkOpaqueAccess(sd, pos, "destructure")
	}
	el.VariantBindingTypes = make([]ast.Type, len(el.VariantBindings))
	refutable := false
	for i, b := range el.VariantBindings {
		field := b
		if i < len(el.VariantFieldNames) && el.VariantFieldNames[i] != "" {
			field = el.VariantFieldNames[i]
		}
		var ft ast.Type
		found := false
		for _, f := range sd.Fields {
			if f.Name == field {
				ft = f.Type
				if sub != nil {
					ft = substituteType(ft, sub)
				}
				found = true
				break
			}
		}
		if !found {
			declared := make([]string, 0, len(sd.Fields))
			for _, df := range sd.Fields {
				declared = append(declared, df.Name)
			}
			c.errUnknownField(pos, pos, st.Name, field, declared)
			refutable = true
			continue
		}
		el.VariantBindingTypes[i] = ft
		if i < len(el.VariantPayloads) && el.VariantPayloads[i] != nil {
			slot := []ast.TuplePatElem{*el.VariantPayloads[i]}
			types := []ast.Type{ft}
			if c.checkTuplePatElem(pos, slot, types, 0, ft, s, armScope, seen) {
				refutable = true
			}
			*el.VariantPayloads[i] = slot[0]
			continue
		}
		if en, clash := c.payloadlessVariantNamed(b, ft); clash {
			c.errPayloadlessVariantBinder(pos, b, en, "a struct field")
		}
		if b == "" || b == "_" {
			continue
		}
		if seen[b] {
			c.errfCode(pos, "E013", "variable %q already declared in this scope", b)
			continue
		}
		seen[b] = true
		armScope.set(b, ft)
	}
	return refutable
}

func (c *checker) checkTuplePatVariantElem(pos ast.Position, el *ast.TuplePatElem, elT ast.Type, s, armScope *scope, seen map[string]bool) {
	et, isEnum := elT.(ast.EnumType)
	if !isEnum {
		kind := "variant"
		if el.StructName != "" || c.info.Structs[el.VariantName] != nil {
			kind = "struct"
		}
		c.errfCode(pos, "E035", "%s pattern names %s, but the part it matches has type %s", kind, el.VariantName, elT)
		poisonPatElem(el, armScope)
		return
	}
	ed, known := c.info.Enums[et.Name]
	if !known {
		c.errfCode(pos, "E043", "unknown enum type %q", et.Name)
		return
	}
	badQualifier := c.checkVariantQualifier(pos, el.VariantModule, ed)
	var variant *ast.EnumVariant
	for j := range ed.Variants {
		if ed.Variants[j].Name == el.VariantName {
			variant = &ed.Variants[j]
			break
		}
	}
	if variant == nil {
		if !badQualifier {
			c.errfCode(pos, "E014", "variant %q is not part of enum %s%s",
				c.variantHintName(ed, el.VariantName), c.enumHintName(ed.Name), c.variantSpellingHint(el.VariantName, ed))
		}
		return
	}
	if el.VariantFieldNames != nil {
		el.VariantBindings, el.VariantPayloads = c.settleNamedVariantPattern(pos, ed, variant, el.VariantFieldNames, el.VariantBindings, el.VariantPayloads, el.RestWritten)
		el.VariantFieldNames = slices.Clone(variant.FieldNames)
	}
	el.VariantBindings, el.VariantBindingTypes = c.resolveVariantBindings(pos, ed, variant, el.VariantBindings, scrutineeSub(ed, et))
	for i, name := range el.VariantBindings {
		if i < len(el.VariantPayloads) && el.VariantPayloads[i] != nil {
			slot := []ast.TuplePatElem{*el.VariantPayloads[i]}
			types := []ast.Type{el.VariantBindingTypes[i]}
			c.checkTuplePatElem(pos, slot, types, 0, el.VariantBindingTypes[i], s, armScope, seen)
			*el.VariantPayloads[i] = slot[0]
			continue
		}
		if name == "" || name == "_" {
			continue
		}
		if seen[name] {
			c.errfCode(pos, "E013", "variable %q already declared in this scope", name)
			continue
		}
		seen[name] = true
		armScope.bindPayload(name, el.VariantBindingTypes[i])
	}
}

// poisonBindings gives each name that a failed pattern binds no type, so
// that a use of the name adds no diagnostic. A binding with a payload
// pattern binds the names of that pattern.
func poisonBindings(bindings []string, payloads []*ast.TuplePatElem, armScope *scope) {
	for i, b := range bindings {
		if i < len(payloads) && payloads[i] != nil {
			poisonPatElem(payloads[i], armScope)
		} else if b != "" && b != "_" {
			armScope.poison(b)
		}
	}
}

func poisonPatElem(el *ast.TuplePatElem, armScope *scope) {
	poisonBindings(el.VariantBindings, el.VariantPayloads, armScope)
	for i := range el.Nested {
		poisonPatElem(&el.Nested[i], armScope)
	}
	if el.Name != "" && !el.IsWildcard && el.VariantName == "" && el.Literal == nil {
		armScope.poison(el.Name)
	}
}

func (c *checker) payloadlessVariantNamed(name string, t ast.Type) (string, bool) {
	et, ok := t.(ast.EnumType)
	if !ok {
		return "", false
	}
	ed, ok := c.info.Enums[et.Name]
	if !ok {
		return "", false
	}
	for i := range ed.Variants {
		if ed.Variants[i].Name == name && len(ed.Variants[i].Payloads) == 0 {
			return ed.Name, true
		}
	}
	return "", false
}

func originLabel(origin string) string {
	if origin == ast.OriginLetElse {
		return "let-else"
	}
	return "if-let"
}

func syntheticElseArm(n *ast.Match, i int) bool {
	return n.Origin != "" && i == len(n.Arms)-1 && n.Arms[i].IsWildcard
}

func bindsVariantPattern(n *ast.Match) bool {
	for i, arm := range n.Arms {
		if syntheticElseArm(n, i) {
			continue
		}
		if arm.VariantName == "" || arm.NamedFields {
			return false
		}
	}
	return true
}

func stampRemainderArm[A matchArmLike](arms []A, ed *ast.EnumDecl) {
	for _, a := range arms {
		a.setCoversRemainder(false)
	}
	if ed == nil || len(arms) == 0 {
		return
	}
	last := arms[len(arms)-1]
	if last.isWildcard() || last.enumName() == "" || last.guard() != nil ||
		armPayloadsRefutable(last.payloads()) {
		return
	}
	covered := map[string]bool{}
	for _, a := range arms[:len(arms)-1] {
		if a.isWildcard() {
			return
		}
		if a.guard() == nil && !armPayloadsRefutable(a.payloads()) {
			covered[a.variantName()] = true
		}
	}
	for _, v := range ed.Variants {
		if v.Name == last.variantName() {
			if covered[v.Name] {
				return
			}
			continue
		}
		if !covered[v.Name] {
			return
		}
	}
	last.setCoversRemainder(true)
}

type matchArmLike interface {
	isWildcard() bool
	enumName() string
	variantName() string
	guard() ast.Expr
	payloads() []*ast.TuplePatElem
	setCoversRemainder(bool)
}

type stmtArm struct{ a *ast.MatchArm }

func (x stmtArm) isWildcard() bool              { return x.a.IsWildcard }
func (x stmtArm) enumName() string              { return x.a.EnumName }
func (x stmtArm) variantName() string           { return x.a.VariantName }
func (x stmtArm) guard() ast.Expr               { return x.a.Guard }
func (x stmtArm) payloads() []*ast.TuplePatElem { return x.a.Payloads }
func (x stmtArm) setCoversRemainder(v bool)     { x.a.CoversRemainder = v }

type exprArm struct{ a *ast.MatchExprArm }

func (x exprArm) isWildcard() bool              { return x.a.IsWildcard }
func (x exprArm) enumName() string              { return x.a.EnumName }
func (x exprArm) variantName() string           { return x.a.VariantName }
func (x exprArm) guard() ast.Expr               { return x.a.Guard }
func (x exprArm) payloads() []*ast.TuplePatElem { return x.a.Payloads }
func (x exprArm) setCoversRemainder(v bool)     { x.a.CoversRemainder = v }

func stampRemainderStmtArms(arms []*ast.MatchArm, ed *ast.EnumDecl) {
	wrapped := make([]matchArmLike, 0, len(arms))
	for _, a := range arms {
		wrapped = append(wrapped, stmtArm{a})
	}
	stampRemainderArm(wrapped, ed)
}

func stampRemainderExprArms(arms []*ast.MatchExprArm, ed *ast.EnumDecl) {
	wrapped := make([]matchArmLike, 0, len(arms))
	for _, a := range arms {
		wrapped = append(wrapped, exprArm{a})
	}
	stampRemainderArm(wrapped, ed)
}

func (c *checker) poisonedMatchScope(s *scope, binders []string, guard, tag ast.Expr) *scope {
	armScope := newScope(s)
	for _, name := range binders {
		if c.failedExprs[tag] {
			armScope.poison(name)
		} else {
			armScope.set(name, nil)
		}
	}
	if guard != nil {
		gt := c.checkExpr(guard, armScope)
		if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
			c.errfCode(guard.Pos(), "E027", "match guard must be bool, got %s", gt)
		}
	}
	return armScope
}

// The let-else check follows the arms' check: whether an else branch's
// trailing call is the builtin exit is known only once that call resolves.
func (c *checker) checkMatch(n *ast.Match, s *scope) {
	c.checkMatchArms(n, s)
	if n.Origin == ast.OriginLetElse && len(n.Arms) >= 2 {
		if els := n.Arms[len(n.Arms)-1].Body; !c.blockDiverges(els) {
			c.errfCode(els.P, "E022", "let-else: else branch must diverge (return / break / continue / exit)")
		}
	}
}

func (c *checker) checkMatchArms(n *ast.Match, s *scope) {
	for _, arm := range n.Arms {
		c.constShapedBinders(arm.P, arm.PlainBinders())
	}
	tagT := c.checkExpr(n.Tag, s)
	if tagT == nil {
		for _, arm := range n.Arms {
			c.checkBlock(arm.Body, c.poisonedMatchScope(s, arm.Binders(), arm.Guard, n.Tag))
		}
		return
	}
	tagT = c.widenGenericScrutinee(n.Tag, tagT)
	if c.keepsOpenArray(tagT, n.Tag) {
		c.errOpenArray(n.Tag.Pos())
	}
	c.followLitScrutinee(n.Tag, tagT, s, func(t ast.Type) {
		for _, arm := range n.Arms {
			c.settleLitPattern(arm.Literal, arm.RangeHi, arm.TupleElems, arm.VariantName, arm.Bindings, arm.FieldNames, arm.Payloads, t)
		}
	})
	et, ok := tagT.(ast.EnumType)
	if !ok {
		if n.Origin != "" && bindsVariantPattern(n) {
			c.errfCode(n.Tag.Pos(), "E022", "%s source must be an enum value, got %s", originLabel(n.Origin), tagT)
			for _, arm := range n.Arms {
				c.checkBlock(arm.Body, s)
			}
			return
		}
		if tup, isTup := tagT.(ast.TupleType); isTup {
			c.checkTupleMatch(n, tup, s)
			return
		}
		if st, isStruct := tagT.(ast.StructType); isStruct {
			if _, known := c.info.Structs[st.Name]; known {
				c.checkStructMatch(n, st, s)
				return
			}
		}
		c.checkLiteralMatch(n, tagT, s)
		return
	}
	ed, ok := c.info.Enums[et.Name]
	if !ok {
		c.errfCode(n.Tag.Pos(), "E023", "unknown enum %q", et.Name)
		return
	}
	sub := scrutineeSub(ed, et)
	covered := map[string]bool{}
	literalLocals := c.enumLiteralLocals(n.Tag, et, s)
	refutableByVariant := map[string][]structArmPat{}
	sawWildcard := false
	for i, arm := range n.Arms {
		if arm.IsWildcard {
			if arm.Guard == nil {
				if i != len(n.Arms)-1 {
					c.errIrrefutableArmNotLast(arm.P, "")
				}
				sawWildcard = true
			}
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, s)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			c.checkBlock(arm.Body, s)
			continue
		}
		if arm.TupleElems != nil {
			c.errfCode(arm.P, "E035", "tuple pattern requires a tuple scrutinee, got enum %s", ed.Name)
			c.checkBlock(arm.Body, s)
			continue
		}
		if arm.Literal != nil {
			c.errfCode(arm.P, "E035", "literal pattern requires a scalar scrutinee")
			c.checkBlock(arm.Body, s)
			continue
		}
		badQualifier := c.checkVariantQualifier(arm.P, arm.VariantModule, ed)
		varIdx := -1
		var variant *ast.EnumVariant
		for j := range ed.Variants {
			if ed.Variants[j].Name == arm.VariantName {
				varIdx = j
				variant = &ed.Variants[j]
				break
			}
		}
		if varIdx < 0 {
			if !badQualifier {
				c.errfCode(arm.P, "E014", "variant %q is not part of enum %s%s",
					c.variantHintName(ed, arm.VariantName), c.enumHintName(ed.Name), c.unknownVariantHint(arm.VariantName, ed))
			}
			c.checkBlock(arm.Body, s)
			continue
		}
		arm.EnumName = ed.Name
		arm.VariantIndex = varIdx
		if covered[arm.VariantName] {
			c.errfCode(arm.P, "E028", "variant %q already covered earlier in this match", c.variantHintName(ed, arm.VariantName))
		}
		if arm.NamedFields {
			arm.Bindings, arm.Payloads = c.settleNamedVariantPattern(arm.P, ed, variant, arm.FieldNames, arm.Bindings, arm.Payloads, arm.RestWritten)
			arm.FieldNames = slices.Clone(variant.FieldNames)
		}
		arm.Bindings, arm.BindingTypes = c.resolveVariantBindings(arm.P, ed, variant, arm.Bindings, sub)
		refutableByVariant[arm.VariantName] = append(refutableByVariant[arm.VariantName],
			structArmPat{payloads: arm.Payloads, types: arm.BindingTypes, guarded: arm.Guard != nil})
		armScope := newScope(s)
		if arm.AtBinding != "" {
			armScope.set(arm.AtBinding, et)
		}
		c.bindArmPayloads(arm.P, arm.Bindings, arm.BindingTypes, arm.Payloads, s, armScope)
		c.bindEnumLiteralPayloads(n.Tag, ed, variant, arm.Bindings, arm.BindingTypes, arm.Payloads, armScope, literalLocals)
		c.bindOpenPayloads(n.Tag, ed, variant, arm.Bindings, arm.Payloads, armScope)
		if arm.Guard == nil && !armPayloadsRefutable(arm.Payloads) {
			covered[arm.VariantName] = true
		}
		if arm.Guard != nil {
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		c.checkBlock(arm.Body, armScope)
	}
	if !sawWildcard {
		for name, group := range refutableByVariant {
			if !covered[name] && c.payloadsExhaustive(group) {
				covered[name] = true
			}
		}
		for _, v := range ed.Variants {
			if !covered[v.Name] {
				c.errfCode(n.P, "E030", "match does not cover variant %s of enum %s — add an arm for it, or a `_` arm",
					c.variantHintName(ed, v.Name), c.enumHintName(ed.Name))
			}
		}
	}
	stampRemainderStmtArms(n.Arms, ed)
}

func (c *checker) widenGenericScrutinee(tag ast.Expr, tagT ast.Type) ast.Type {
	if widened := c.widenGenericValue(tag, tagT); widened != nil {
		tagT = widened
	}
	if widened := c.widenCompositeByLiterals(tagT, tag); widened != nil {
		c.settleNumeric(tag, widened)
		return widened
	}
	return tagT
}

// receiverWidensFirst reports whether the wide literals in the receiver of the
// method name give its type before the method takes its type arguments. This is
// so when the type expected of the result cannot give them another width.
func (c *checker) receiverWidensFirst(name string, expected ast.Type) bool {
	fn, sig := c.info.GenericFuncs[name], c.info.FuncSigs[name]
	if sig == nil {
		return false
	}
	if !containsParamType(sig.Result) {
		return true
	}
	if fn == nil {
		return false
	}
	params := map[string]bool{}
	for _, tp := range fn.TypeParams {
		params[tp] = true
	}
	bound := map[string]ast.Type{}
	bindOpenParams(sig.Result, expected, params, bound)
	refuses := false
	for _, t := range bound {
		mapNumberParts(t, func(part ast.Type) ast.Type {
			refuses = refuses || !isInteger(part) && !isFloat(part) && !containsParamType(part)
			return part
		})
	}
	return refuses
}

// widenGenericValue widens the generic call that e of type t is, that a
// field projection or an element e reads, such as `of2([5000000000]).v`, or
// that an element of a tuple literal e or a branch of e is. It also widens
// the wide literal parts of a composite type argument, such as T in
// `first([(5000000000, 6)])`. It gives the new type of e, or nil when nothing
// widened.
func (c *checker) widenGenericValue(e ast.Expr, t ast.Type) ast.Type {
	if isFloat(t) {
		return nil
	}
	switch x := e.(type) {
	case *ast.Call:
		return c.widenGenericCallByLiterals(x)
	case *ast.FieldAccess:
		whole := c.widenGenericValue(x.Target, nil)
		if whole == nil {
			return nil
		}
		if part := c.settledProjectionType(e); part != nil {
			return part
		}
		return c.declaredFieldType(whole, x.Field)
	case *ast.Index:
		whole := c.widenGenericValue(x.Array, openArrayOf(x.ElemType))
		if whole == nil {
			return nil
		}
		if part := c.settledProjectionType(e); part != nil {
			return part
		}
		switch whole := whole.(type) {
		case ast.ArrayType:
			x.ElemType = whole.Elem
		case ast.SliceType:
			x.ElemType = whole.Elem
		}
		return x.ElemType
	case *ast.SliceExpr:
		switch whole := c.widenGenericValue(x.Source, openArrayOf(x.ElemType)).(type) {
		case ast.ArrayType:
			x.ElemType = whole.Elem
		case ast.SliceType:
			x.ElemType = whole.Elem
		default:
			return nil
		}
		return ast.SliceType{Elem: x.ElemType}
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		var wide ast.Type
		if t != nil {
			wide = c.widenCompositeByLiterals(t, e)
		}
		for _, leaf := range valueLeaves(e) {
			if wide == nil && leaf != e {
				wide = c.widenGenericValue(leaf, t)
			}
		}
		if wide != nil {
			c.settleNumeric(e, wide)
		}
		return wide
	case *ast.ArrayLit:
		at, ok := t.(ast.ArrayType)
		if !ok {
			return nil
		}
		c.promoteIntLiterals(x, at)
		for _, el := range x.Elems {
			if w := c.widenGenericValue(el, at.Elem); w != nil {
				wide := ast.ArrayType{Elem: w}
				c.settleNumeric(e, wide)
				return wide
			}
		}
	case *ast.TupleLit:
		tt, ok := t.(ast.TupleType)
		if !ok || len(tt.Elems) != len(x.Elems) {
			return nil
		}
		elems := slices.Clone(tt.Elems)
		changed := false
		for i, el := range x.Elems {
			if w := c.widenGenericValue(el, elems[i]); w != nil {
				elems[i], changed = w, true
			}
		}
		if changed {
			return ast.TupleType{Elems: elems}
		}
	}
	return nil
}

// openArrayOf is the type of an array literal with the element type elem, or
// nil when a read does not have an element type.
func openArrayOf(elem ast.Type) ast.Type {
	if elem == nil {
		return nil
	}
	return ast.ArrayType{Elem: elem}
}

func (c *checker) settlePolymorphicScrutinee(tag ast.Expr, tagT ast.Type, pats []ast.Expr) ast.Type {
	if nt, ok := tagT.(ast.NumberType); !ok || !nt.Polymorphic {
		return tagT
	}
	def := c.polymorphicIntDefault(append([]ast.Expr{tag}, pats...)...)
	if def.Width != 64 && c.openLitScrutinee(tag, tagT) != nil {
		return tagT
	}
	c.settleInt(tag, def)
	return def
}

func literalPatterns(arms []*ast.MatchArm) []ast.Expr {
	var out []ast.Expr
	for _, arm := range arms {
		if arm.Literal != nil {
			out = append(out, arm.Literal)
		}
		if arm.RangeHi != nil {
			out = append(out, arm.RangeHi)
		}
	}
	return out
}

func literalPatternExprs(arms []*ast.MatchExprArm) []ast.Expr {
	var out []ast.Expr
	for _, arm := range arms {
		if arm == nil {
			continue
		}
		if arm.Literal != nil {
			out = append(out, arm.Literal)
		}
		if arm.RangeHi != nil {
			out = append(out, arm.RangeHi)
		}
	}
	return out
}

func scalarPatternType(tagT ast.Type) bool {
	switch tagT.(type) {
	case ast.NumberType, ast.FloatType, ast.BoolType, ast.StringType, ast.StrType, ast.CharType:
		return true
	default:
		return false
	}
}

func (c *checker) scalarPatternBinding(bare bool, name string, tagT ast.Type) bool {
	return scalarPatternType(tagT) && bare && len(c.visibleVariants(name)) == 0 && c.info.Structs[name] == nil && c.info.Enums[name] == nil
}

// literalMatchPatternError is the message for a pattern that is no literal
// on a value that is no enum. A dotted name reads as the name of a constant.
func literalMatchPatternError(tagT ast.Type, path string) string {
	expected := "literal patterns or `_`"
	if scalarPatternType(tagT) {
		expected = "literal patterns, a binding name, or `_`"
	}
	named := ""
	if path != "" {
		named = fmt.Sprintf("`%s` names no constant: ", demangle(path))
	}
	return fmt.Sprintf("%smatch on non-enum value `%s` only accepts %s", named, tagT, expected)
}

// patternPath is the name of a pattern that is a dotted name and no more,
// or "" for a bare name and for a pattern with a payload or with fields.
func patternPath(bare bool, name string, bindings []string, fields bool, payloads []*ast.TuplePatElem) string {
	if bare || len(bindings) > 0 || fields || len(payloads) > 0 {
		return ""
	}
	return name
}

func (c *checker) scalarPatternScope(s *scope, tag ast.Expr, name, atBinding string, tagT ast.Type) *scope {
	armScope := newScope(s)
	c.bindScrutinee(armScope, tag, name, tagT)
	if atBinding != "" {
		c.bindScrutinee(armScope, tag, atBinding, tagT)
	}
	return armScope
}

// openLitScrutinee is the open integer literal local that tag reads, or nil.
func (c *checker) openLitScrutinee(tag ast.Expr, tagT ast.Type) *litLocal {
	id, ok := tag.(*ast.Ident)
	if nt, isNum := tagT.(ast.NumberType); !ok || !isNum || !nt.Polymorphic {
		return nil
	}
	if ll := c.litIdents[id]; ll != nil && !ll.fixed && !ll.float {
		return ll
	}
	return nil
}

// bindScrutinee binds name to the value of the scrutinee tag. A binding of an
// open literal local takes the width that the local gets.
func (c *checker) bindScrutinee(sc *scope, tag ast.Expr, name string, tagT ast.Type) {
	ll := c.openLitScrutinee(tag, tagT)
	if ll == nil {
		sc.set(name, tagT)
		return
	}
	c.bindLitPart(ll, &ast.Var{Name: name, Type: tagT, P: tag.Pos()}, sc, func(w ast.Type) { sc.set(name, w) })
}

// settlePattern settles the literal pattern e to the type of the scrutinee
// tag. A pattern on an open literal local takes the width that the local gets.
func (c *checker) settlePattern(tag, e ast.Expr, tagT ast.Type) {
	if ll := c.openLitScrutinee(tag, tagT); ll != nil {
		c.afterLitFix(ll, func() { c.settleInt(e, ll.width) })
		return
	}
	c.promoteIntLiterals(e, tagT)
	c.settleNumeric(e, tagT)
}

// checkRangeScrutinee reports a range pattern at p on a scrutinee that is not
// a number. It sets *unsigned when the bounds compare as unsigned numbers.
func (c *checker) checkRangeScrutinee(tag ast.Expr, tagT ast.Type, p ast.Position, unsigned *bool) {
	tagNum, tagIsNum := tagT.(ast.NumberType)
	_, tagIsFloat := tagT.(ast.FloatType)
	switch {
	case !tagIsNum && !tagIsFloat:
		c.errfCode(p, "E035", "range patterns require a numeric scrutinee, got %s", tagT)
	case !tagIsNum:
	case c.openLitScrutinee(tag, tagT) != nil:
		ll := c.openLitScrutinee(tag, tagT)
		c.afterLitFix(ll, func() { c.checkRangeScrutinee(tag, ll.width, p, unsigned) })
	default:
		*unsigned = !tagNum.IsSigned()
	}
}

func (c *checker) checkLiteralMatch(n *ast.Match, tagT ast.Type, s *scope) {
	tagT = c.settlePolymorphicScrutinee(n.Tag, tagT, literalPatterns(n.Arms))
	sawWildcard := false
	var closing []ast.Expr
	for i, arm := range n.Arms {
		if c.scalarPatternBinding(arm.BareName, arm.VariantName, tagT) {
			arm.ScalarBinding = arm.VariantName
			armScope := c.scalarPatternScope(s, n.Tag, arm.ScalarBinding, arm.AtBinding, tagT)
			if arm.Guard == nil {
				sawWildcard = true
				if i != len(n.Arms)-1 {
					c.errIrrefutableArmNotLast(arm.P, arm.ScalarBinding)
				}
			} else if gt := c.checkExpr(arm.Guard, armScope); gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
			c.constShapedBinders(arm.P, []string{arm.ScalarBinding})
			c.checkBlock(arm.Body, armScope)
			continue
		}
		if arm.IsWildcard {
			if arm.Guard == nil {
				if i != len(n.Arms)-1 {
					c.errIrrefutableArmNotLast(arm.P, "")
				}
				sawWildcard = true
			}
			armScope := newScope(s)
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, armScope)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			c.checkBlock(arm.Body, armScope)
			continue
		}
		if arm.Literal == nil {
			c.errfCode(arm.P, "E035", "%s", literalMatchPatternError(tagT, patternPath(arm.BareName, arm.VariantName, arm.Bindings, arm.NamedFields, arm.Payloads)))
			armScope := newScope(s)
			poisonBindings(arm.Bindings, arm.Payloads, armScope)
			c.checkBlock(arm.Body, armScope)
			continue
		}
		if arm.Guard == nil && arm.RangeHi == nil && arm.AtBinding == "" {
			closing = append(closing, arm.Literal)
		}
		litT := c.checkExpr(arm.Literal, s)
		if litT != nil {
			c.settlePattern(n.Tag, arm.Literal, tagT)
			litT = c.postSettleType(arm.Literal, litT)
			if !c.assignable(litT, tagT) && !(isStringLike(litT) && isStringLike(tagT)) {
				c.errfCode(arm.P, "E035", "literal pattern of type %s does not match scrutinee type %s", litT, tagT)
			}
		}
		if arm.RangeHi != nil {
			c.checkRangeScrutinee(n.Tag, tagT, arm.P, &arm.RangeUnsigned)
			hiT := c.checkExpr(arm.RangeHi, s)
			if hiT != nil {
				c.settlePattern(n.Tag, arm.RangeHi, tagT)
				hiT = c.postSettleType(arm.RangeHi, hiT)
				if !c.assignable(hiT, tagT) {
					c.errfCode(arm.P, "E035", "range pattern bound of type %s does not match scrutinee type %s", hiT, tagT)
				}
			}
		}
		armScope := newScope(s)
		if arm.AtBinding != "" {
			c.bindScrutinee(armScope, n.Tag, arm.AtBinding, tagT)
		}
		if arm.Guard != nil {
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		c.checkBlock(arm.Body, armScope)
	}
	if !sawWildcard && !closesBool(tagT, closing) {
		c.errfCode(n.P, "E030", "%s", literalMatchNotExhaustive(tagT))
	}
}

// constShaped is true for a name with the form of a constant name: two or
// more characters, each an upper-case letter, a digit or `_`, with a letter first.
// constNamesInOrder gives the names of the consts of prog in source order.
func constNamesInOrder(prog *ast.Program) []string {
	decls := append(append([]*ast.ConstDecl{}, prog.FoldedConsts...), prog.Consts...)
	sort.SliceStable(decls, func(i, j int) bool {
		a, b := decls[i].P, decls[j].P
		return a.Line < b.Line || a.Line == b.Line && a.Col < b.Col
	})
	seen := map[string]bool{}
	var out []string
	for _, cd := range decls {
		if !seen[cd.Name] {
			seen[cd.Name] = true
			out = append(out, cd.Name)
		}
	}
	return out
}

func constShaped(name string) bool {
	if len(name) < 2 || name[0] < 'A' || name[0] > 'Z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		ch := name[i]
		if !(ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_') {
			return false
		}
	}
	return true
}

// A const name in a pattern is a literal after the parse. A name with the
// form of a constant name that still binds names no const of its file.
func (c *checker) constShapedBinders(pos ast.Position, names []string) {
	for _, name := range names {
		if !constShaped(name) {
			continue
		}
		hint := ""
		if near := diag.Suggest(name, c.constNames); near != "" {
			hint = " — did you mean `" + near + "`?"
		}
		c.errfCode(pos, "E110", "pattern binds the new name `%s` and matches every value: no const `%s` is declared in this file%s", name, name, hint)
	}
}

// errIrrefutableArmNotLast reports an unguarded arm that matches every value
// and is not the last arm. binder is "" for a `_` arm.
func (c *checker) errIrrefutableArmNotLast(pos ast.Position, binder string) {
	if binder == "" {
		c.errfCode(pos, "E026", "wildcard `_` arm must be last in the match")
		return
	}
	c.errfCode(pos, "E026", "binding arm `%s` matches every value and must be last in the match", binder)
}

func closesBool(tagT ast.Type, lits []ast.Expr) bool {
	if _, ok := tagT.(ast.BoolType); !ok {
		return false
	}
	seen := map[bool]bool{}
	for _, l := range lits {
		if b, ok := l.(*ast.BoolLit); ok {
			seen[b.Value] = true
		}
	}
	return seen[true] && seen[false]
}

func literalMatchNotExhaustive(tagT ast.Type) string {
	if _, ok := tagT.(ast.BoolType); ok {
		return "match on bool is not exhaustive — add the missing `true` or `false` arm, or an unguarded `_`"
	}
	return "match on non-enum value is not exhaustive — add an unguarded `_` arm"
}

func (c *checker) checkTupleMatch(n *ast.Match, tup ast.TupleType, s *scope) {
	holder, tup := c.literalScrutinee(n.Tag, tup, s)
	sawIrrefutable := false
	var tupleArms []structArmPat
	for i, arm := range n.Arms {
		if sawIrrefutable && !syntheticElseArm(n, i) {
			c.errfCode(arm.P, "E026", "arm is unreachable — a preceding arm matches every value")
		}
		if arm.IsWildcard {
			if arm.Guard == nil {
				sawIrrefutable = true
			}
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, s)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			c.checkBlock(arm.Body, s)
			continue
		}
		if arm.TupleElems == nil {
			c.errfCode(arm.P, "E035", "match on tuple `%s` only accepts tuple patterns or `_`", tup)
			c.checkBlock(arm.Body, s)
			continue
		}
		if len(arm.TupleElems) != len(tup.Elems) {
			c.errfCode(arm.P, "E035", "tuple pattern has %d elements, but scrutinee tuple has %d", len(arm.TupleElems), len(tup.Elems))
			c.checkBlock(arm.Body, missizedArmScope(arm.AtBinding, arm.TupleElems, s))
			continue
		}
		armScope := newScope(s)
		if arm.AtBinding != "" {
			armScope.set(arm.AtBinding, tup)
		}
		irrefutable := true
		arm.BindingTypes = make([]ast.Type, len(arm.TupleElems))
		seen := map[string]bool{}
		for k := range arm.TupleElems {
			if c.checkTuplePatElem(arm.P, arm.TupleElems, arm.BindingTypes, k, tup.Elems[k], s, armScope, seen) {
				irrefutable = false
			}
		}
		c.bindTupleLiteralParts(n.Tag, holder, arm.TupleElems, arm.BindingTypes, armScope)
		tupleArms = append(tupleArms, tupleArmPat(arm.TupleElems, arm.Guard != nil, tup))
		if arm.Guard != nil {
			irrefutable = false
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		if irrefutable {
			sawIrrefutable = true
		}
		c.checkBlock(arm.Body, armScope)
	}
	if !sawIrrefutable && !c.payloadsExhaustive(tupleArms) {
		c.errfCode(n.P, "E030", "match on tuple is not exhaustive — add an unguarded `_` or all-binder arm")
	}
}

func payloadAt(payloads []*ast.TuplePatElem, k int) *ast.TuplePatElem {
	if k < len(payloads) {
		return payloads[k]
	}
	return nil
}

// poisonFieldBinders binds each name of a refused field pattern with no
// type, so a use of the name adds no diagnostic.
func poisonFieldBinders(armScope *scope, name string, payload *ast.TuplePatElem) {
	if payload != nil {
		armScope.poisonAll(payload.Binders())
		return
	}
	if name != "" && name != "_" {
		armScope.poison(name)
	}
}

func (c *checker) checkStructMatch(n *ast.Match, st ast.StructType, s *scope) {
	sd := c.info.Structs[st.Name]
	if sd == nil {
		c.errfCode(n.Tag.Pos(), "E043", "cannot find struct %q in this scope", demangle(st.Name))
		return
	}
	n.StructMatch = st.Name
	holder := c.structScrutinee(n.Tag, st, s)
	var sub map[string]ast.Type
	if len(sd.TypeParams) > 0 && len(st.Args) == len(sd.TypeParams) {
		sub = make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = st.Args[i]
		}
	}
	sawIrrefutable := false
	refused := false
	var structArms []structArmPat
	for i, arm := range n.Arms {
		if sawIrrefutable && !syntheticElseArm(n, i) {
			c.errfCode(arm.P, "E026", "arm is unreachable — a preceding arm matches every value")
		}
		if arm.IsWildcard {
			if arm.Guard == nil {
				sawIrrefutable = true
			} else {
				gt := c.checkExpr(arm.Guard, s)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			c.checkBlock(arm.Body, s)
			continue
		}
		if !arm.NamedFields {
			c.errfCode(arm.P, "E035", "match on struct `%s` only accepts struct patterns `%s { … }` or `_`", st.Name, st.Name)
			refused = true
			c.checkBlock(arm.Body, c.poisonedMatchScope(s, arm.Binders(), arm.Guard, n.Tag))
			continue
		}
		if !c.patternNamesStruct(&arm.VariantName, arm.StructName, st) {
			c.errfCode(arm.P, "E035", "struct pattern names %s, but the scrutinee is %s", arm.VariantName, st.Name)
			refused = true
			c.checkBlock(arm.Body, c.poisonedMatchScope(s, arm.Binders(), arm.Guard, n.Tag))
			continue
		}
		armScope := newScope(s)
		if len(arm.Bindings) > 0 {
			c.checkOpaqueAccess(sd, arm.P, "destructure")
		}
		c.checkStructPatternCovers(arm.P, sd, patternFields(arm.Bindings, arm.FieldNames), arm.RestWritten)
		if arm.AtBinding != "" {
			armScope.set(arm.AtBinding, st)
		}
		arm.BindingTypes = make([]ast.Type, len(arm.Bindings))
		seen := map[string]bool{}
		for k, b := range arm.Bindings {
			field := b
			if k < len(arm.FieldNames) && arm.FieldNames[k] != "" {
				field = arm.FieldNames[k]
			}
			var ft ast.Type
			found := false
			for _, f := range sd.Fields {
				if f.Name == field {
					ft = f.Type
					if sub != nil {
						ft = substituteType(ft, sub)
					}
					found = true
					break
				}
			}
			if !found {
				declared := make([]string, 0, len(sd.Fields))
				for _, df := range sd.Fields {
					declared = append(declared, df.Name)
				}
				c.errUnknownField(arm.P, arm.P, st.Name, field, declared)
				poisonFieldBinders(armScope, b, payloadAt(arm.Payloads, k))
				continue
			}
			arm.BindingTypes[k] = ft
			if k < len(arm.Payloads) && arm.Payloads[k] != nil {
				slot := []ast.TuplePatElem{*arm.Payloads[k]}
				st := []ast.Type{ft}
				c.checkTuplePatElem(arm.P, slot, st, 0, ft, s, armScope, seen)
				*arm.Payloads[k] = slot[0]
				c.bindStructLiteralPattern(holder, field, arm.Payloads[k], &arm.BindingTypes[k], armScope)
				continue
			}
			if en, clash := c.payloadlessVariantNamed(b, ft); clash {
				c.errPayloadlessVariantBinder(arm.P, b, en, "a struct field")
			}
			if b == "_" {
				continue
			}
			if seen[b] {
				c.errfCode(arm.P, "E013", "variable %q already declared in this scope", b)
				continue
			}
			seen[b] = true
			armScope.set(b, ft)
			c.bindStructLiteralField(holder, field, b, &arm.BindingTypes[k], armScope)
		}
		structArms = append(structArms, structArmPatOf(sd, arm.Bindings, arm.FieldNames, arm.Payloads, arm.BindingTypes, arm.Guard != nil))
		irrefutable := !armPayloadsRefutable(arm.Payloads)
		if arm.Guard != nil {
			irrefutable = false
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		if irrefutable {
			sawIrrefutable = true
		}
		c.checkBlock(arm.Body, armScope)
	}
	if !refused && !sawIrrefutable && !c.payloadsExhaustive(structArms) {
		c.errfCode(n.P, "E030", "match on struct is not exhaustive — add an unguarded struct-pattern or `_` arm")
	}
}

func (c *checker) checkLiteralMatchExpr(n *ast.MatchExpr, tagT ast.Type, s *scope, want ast.Type) ast.Type {
	tagT = c.settlePolymorphicScrutinee(n.Tag, tagT, literalPatternExprs(n.Arms))
	sawWildcard := false
	var closing []ast.Expr
	var result ast.Type
	unify := func(armT ast.Type, p ast.Position, body ast.Expr) {
		if armT == nil {
			return
		}
		if result == nil {
			result = armT
			return
		}
		if _, ok := result.(ast.NeverType); ok {
			result = armT
			return
		}
		if _, ok := armT.(ast.NeverType); ok {
			return
		}
		if unified := scalarNumericJoin(result, armT); unified != nil {
			result = unified
			return
		}
		if unified := unifyIfArms(result, armT); unified != nil {
			result = unified
			return
		}
		if c.assignable(armT, result) && !ownedBesideView(armT, result) {
			result = armT
			return
		}
		if c.assignable(result, armT) && !ownedBesideView(armT, result) {
			return
		}
		c.errBranches(body, p, "match arms have incompatible types: %s vs %s", result, armT)
	}
	for i, arm := range n.Arms {
		if c.scalarPatternBinding(arm.BareName, arm.VariantName, tagT) {
			arm.ScalarBinding = arm.VariantName
			armScope := c.scalarPatternScope(s, n.Tag, arm.ScalarBinding, arm.AtBinding, tagT)
			if arm.Guard == nil {
				sawWildcard = true
				if i != len(n.Arms)-1 {
					c.errIrrefutableArmNotLast(arm.P, arm.ScalarBinding)
				}
			} else if gt := c.checkExpr(arm.Guard, armScope); gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
			c.constShapedBinders(arm.P, []string{arm.ScalarBinding})
			unify(c.checkArmAt(&arm.Body, armScope, want), arm.P, arm.Body)
			continue
		}
		if arm.IsWildcard {
			if arm.Guard == nil {
				if i != len(n.Arms)-1 {
					c.errIrrefutableArmNotLast(arm.P, "")
				}
				sawWildcard = true
			}
			armScope := newScope(s)
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, armScope)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			unify(c.checkArmAt(&arm.Body, armScope, want), arm.P, arm.Body)
			continue
		}
		if arm.Literal == nil {
			c.errfCode(arm.P, "E035", "%s", literalMatchPatternError(tagT, patternPath(arm.BareName, arm.VariantName, arm.Bindings, arm.NamedFields, arm.Payloads)))
			continue
		}
		if arm.Guard == nil && arm.RangeHi == nil && arm.AtBinding == "" {
			closing = append(closing, arm.Literal)
		}
		litT := c.checkExpr(arm.Literal, s)
		if litT != nil {
			c.settlePattern(n.Tag, arm.Literal, tagT)
			litT = c.postSettleType(arm.Literal, litT)
			if !c.assignable(litT, tagT) && !(isStringLike(litT) && isStringLike(tagT)) {
				c.errfCode(arm.P, "E035", "literal pattern of type %s does not match scrutinee type %s", litT, tagT)
			}
		}
		if arm.RangeHi != nil {
			c.checkRangeScrutinee(n.Tag, tagT, arm.P, &arm.RangeUnsigned)
			hiT := c.checkExpr(arm.RangeHi, s)
			if hiT != nil {
				c.settlePattern(n.Tag, arm.RangeHi, tagT)
				hiT = c.postSettleType(arm.RangeHi, hiT)
				if !c.assignable(hiT, tagT) {
					c.errfCode(arm.P, "E035", "range pattern bound of type %s does not match scrutinee type %s", hiT, tagT)
				}
			}
		}
		armScope := newScope(s)
		if arm.AtBinding != "" {
			c.bindScrutinee(armScope, n.Tag, arm.AtBinding, tagT)
		}
		if arm.Guard != nil {
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		unify(c.checkArmAt(&arm.Body, armScope, want), arm.P, arm.Body)
	}
	if !sawWildcard && !closesBool(tagT, closing) {
		c.errfCode(n.P, "E030", "%s", literalMatchNotExhaustive(tagT))
	}
	return result
}

func (c *checker) checkTupleMatchExpr(n *ast.MatchExpr, tup ast.TupleType, s *scope, want ast.Type) ast.Type {
	holder, tup := c.literalScrutinee(n.Tag, tup, s)
	sawIrrefutable := false
	var tupleArms []structArmPat
	var result ast.Type
	unify := func(armT ast.Type, p ast.Position, body ast.Expr) {
		if armT == nil {
			return
		}
		if result == nil {
			result = armT
			return
		}
		if _, ok := result.(ast.NeverType); ok {
			result = armT
			return
		}
		if _, ok := armT.(ast.NeverType); ok {
			return
		}
		if unified := scalarNumericJoin(result, armT); unified != nil {
			result = unified
			return
		}
		if unified := unifyIfArms(result, armT); unified != nil {
			result = unified
			return
		}
		if c.assignable(armT, result) && !ownedBesideView(armT, result) {
			result = armT
			return
		}
		if c.assignable(result, armT) && !ownedBesideView(armT, result) {
			return
		}
		c.errBranches(body, p, "match arms have incompatible types: %s vs %s", result, armT)
	}
	for i, arm := range n.Arms {
		if sawIrrefutable && !(n.Origin != "" && i == len(n.Arms)-1 && arm.IsWildcard) {
			c.errfCode(arm.P, "E026", "arm is unreachable — a preceding arm matches every value")
		}
		if arm.IsWildcard {
			if arm.Guard == nil {
				sawIrrefutable = true
			}
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, s)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			unify(c.checkArmAt(&arm.Body, s, want), arm.P, arm.Body)
			continue
		}
		if arm.TupleElems == nil {
			c.errfCode(arm.P, "E035", "match on tuple `%s` only accepts tuple patterns or `_`", tup)
			continue
		}
		if len(arm.TupleElems) != len(tup.Elems) {
			c.errfCode(arm.P, "E035", "tuple pattern has %d elements, but scrutinee tuple has %d", len(arm.TupleElems), len(tup.Elems))
			c.checkArmAt(&arm.Body, missizedArmScope(arm.AtBinding, arm.TupleElems, s), want)
			continue
		}
		armScope := newScope(s)
		if arm.AtBinding != "" {
			armScope.set(arm.AtBinding, tup)
		}
		irrefutable := true
		arm.BindingTypes = make([]ast.Type, len(arm.TupleElems))
		seen := map[string]bool{}
		for k := range arm.TupleElems {
			if c.checkTuplePatElem(arm.P, arm.TupleElems, arm.BindingTypes, k, tup.Elems[k], s, armScope, seen) {
				irrefutable = false
			}
		}
		c.bindTupleLiteralParts(n.Tag, holder, arm.TupleElems, arm.BindingTypes, armScope)
		tupleArms = append(tupleArms, tupleArmPat(arm.TupleElems, arm.Guard != nil, tup))
		if arm.Guard != nil {
			irrefutable = false
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		if irrefutable {
			sawIrrefutable = true
		}
		unify(c.checkArmAt(&arm.Body, armScope, want), arm.P, arm.Body)
	}
	if !sawIrrefutable && !c.payloadsExhaustive(tupleArms) {
		c.errfCode(n.P, "E030", "match on tuple is not exhaustive — add an unguarded `_` or all-binder arm")
	}
	return result
}

func (c *checker) checkStructMatchExpr(n *ast.MatchExpr, st ast.StructType, s *scope, want ast.Type) ast.Type {
	sd := c.info.Structs[st.Name]
	if sd == nil {
		c.errfCode(n.Tag.Pos(), "E043", "cannot find struct %q in this scope", demangle(st.Name))
		return nil
	}
	n.StructMatch = st.Name
	holder := c.structScrutinee(n.Tag, st, s)
	var sub map[string]ast.Type
	if len(sd.TypeParams) > 0 && len(st.Args) == len(sd.TypeParams) {
		sub = make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = st.Args[i]
		}
	}
	sawIrrefutable := false
	refused := false
	var structArms []structArmPat
	var result ast.Type
	unify := func(armT ast.Type, p ast.Position, body ast.Expr) {
		if armT == nil {
			return
		}
		if result == nil {
			result = armT
			return
		}
		if unified := scalarNumericJoin(result, armT); unified != nil {
			result = unified
			return
		}
		if unified := unifyIfArms(result, armT); unified != nil {
			result = unified
			return
		}
		if !ast.Equal(result, armT) {
			if c.assignable(armT, result) && !ownedBesideView(armT, result) {
				return
			}
			if c.assignable(result, armT) && !ownedBesideView(armT, result) {
				result = armT
				return
			}
			c.errBranches(body, p, "match arms have incompatible types: %s vs %s", result, armT)
		}
	}
	for i, arm := range n.Arms {
		if sawIrrefutable && !(n.Origin != "" && i == len(n.Arms)-1 && arm.IsWildcard) {
			c.errfCode(arm.P, "E026", "arm is unreachable — a preceding arm matches every value")
		}
		if arm.IsWildcard {
			if arm.Guard == nil {
				sawIrrefutable = true
			} else {
				gt := c.checkExpr(arm.Guard, s)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			unify(c.checkArmAt(&arm.Body, s, want), arm.P, arm.Body)
			continue
		}
		if !arm.NamedFields {
			c.errfCode(arm.P, "E035", "match on struct `%s` only accepts struct patterns `%s { … }` or `_`", st.Name, st.Name)
			refused = true
			unify(c.checkArmAt(&arm.Body, c.poisonedMatchScope(s, arm.Binders(), arm.Guard, n.Tag), want), arm.P, arm.Body)
			continue
		}
		if !c.patternNamesStruct(&arm.VariantName, arm.StructName, st) {
			c.errfCode(arm.P, "E035", "struct pattern names %s, but the scrutinee is %s", arm.VariantName, st.Name)
			refused = true
			unify(c.checkArmAt(&arm.Body, c.poisonedMatchScope(s, arm.Binders(), arm.Guard, n.Tag), want), arm.P, arm.Body)
			continue
		}
		armScope := newScope(s)
		if len(arm.Bindings) > 0 {
			c.checkOpaqueAccess(sd, arm.P, "destructure")
		}
		c.checkStructPatternCovers(arm.P, sd, patternFields(arm.Bindings, arm.FieldNames), arm.RestWritten)
		if arm.AtBinding != "" {
			armScope.set(arm.AtBinding, st)
		}
		arm.BindingTypes = make([]ast.Type, len(arm.Bindings))
		seen := map[string]bool{}
		for k, b := range arm.Bindings {
			field := b
			if k < len(arm.FieldNames) && arm.FieldNames[k] != "" {
				field = arm.FieldNames[k]
			}
			var ft ast.Type
			found := false
			for _, f := range sd.Fields {
				if f.Name == field {
					ft = f.Type
					if sub != nil {
						ft = substituteType(ft, sub)
					}
					found = true
					break
				}
			}
			if !found {
				declared := make([]string, 0, len(sd.Fields))
				for _, df := range sd.Fields {
					declared = append(declared, df.Name)
				}
				c.errUnknownField(arm.P, arm.P, st.Name, field, declared)
				poisonFieldBinders(armScope, b, payloadAt(arm.Payloads, k))
				continue
			}
			arm.BindingTypes[k] = ft
			if k < len(arm.Payloads) && arm.Payloads[k] != nil {
				slot := []ast.TuplePatElem{*arm.Payloads[k]}
				st := []ast.Type{ft}
				c.checkTuplePatElem(arm.P, slot, st, 0, ft, s, armScope, seen)
				*arm.Payloads[k] = slot[0]
				c.bindStructLiteralPattern(holder, field, arm.Payloads[k], &arm.BindingTypes[k], armScope)
				continue
			}
			if en, clash := c.payloadlessVariantNamed(b, ft); clash {
				c.errPayloadlessVariantBinder(arm.P, b, en, "a struct field")
			}
			if b == "_" {
				continue
			}
			if seen[b] {
				c.errfCode(arm.P, "E013", "variable %q already declared in this scope", b)
				continue
			}
			seen[b] = true
			armScope.set(b, ft)
			c.bindStructLiteralField(holder, field, b, &arm.BindingTypes[k], armScope)
		}
		structArms = append(structArms, structArmPatOf(sd, arm.Bindings, arm.FieldNames, arm.Payloads, arm.BindingTypes, arm.Guard != nil))
		irrefutable := !armPayloadsRefutable(arm.Payloads)
		if arm.Guard != nil {
			irrefutable = false
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		if irrefutable {
			sawIrrefutable = true
		}
		unify(c.checkArmAt(&arm.Body, armScope, want), arm.P, arm.Body)
	}
	if !refused && !sawIrrefutable && !c.payloadsExhaustive(structArms) {
		c.errfCode(n.P, "E030", "match on struct is not exhaustive — add an unguarded struct-pattern or `_` arm")
	}
	if isFloat(result) {
		n.IsFloat = true
	}
	return result
}

// A value let-else is checked as the match it is, and then as a let-else.
func (c *checker) checkMatchExpr(n *ast.MatchExpr, s *scope, want ast.Type) ast.Type {
	t := c.checkMatchExprArms(n, s, want)
	if n.Origin == ast.OriginLetElse && len(n.Arms) >= 2 {
		if els := n.Arms[len(n.Arms)-1].Body; !c.ownedExprDiverges(els) {
			c.errfCode(n.P, "E022", "let-else: else branch must diverge (return / break / continue / exit)")
		}
	}
	return t
}

func (c *checker) checkMatchExprArms(n *ast.MatchExpr, s *scope, want ast.Type) ast.Type {
	for _, arm := range n.Arms {
		c.constShapedBinders(arm.P, arm.PlainBinders())
	}
	tagT := c.checkExpr(n.Tag, s)
	if tagT == nil {
		for _, arm := range n.Arms {
			c.checkExprAt(arm.Body, c.poisonedMatchScope(s, arm.Binders(), arm.Guard, n.Tag), want)
		}
		return nil
	}
	tagT = c.widenGenericScrutinee(n.Tag, tagT)
	if c.keepsOpenArray(tagT, n.Tag) {
		c.errOpenArray(n.Tag.Pos())
	}
	c.followLitScrutinee(n.Tag, tagT, s, func(t ast.Type) {
		for _, arm := range n.Arms {
			c.settleLitPattern(arm.Literal, arm.RangeHi, arm.TupleElems, arm.VariantName, arm.Bindings, arm.FieldNames, arm.Payloads, t)
		}
	})
	et, ok := tagT.(ast.EnumType)
	if !ok {
		if tup, isTup := tagT.(ast.TupleType); isTup {
			return c.checkTupleMatchExpr(n, tup, s, want)
		}
		if st, isStruct := tagT.(ast.StructType); isStruct {
			if _, known := c.info.Structs[st.Name]; known {
				return c.checkStructMatchExpr(n, st, s, want)
			}
		}
		return c.checkLiteralMatchExpr(n, tagT, s, want)
	}
	ed, ok := c.info.Enums[et.Name]
	if !ok {
		c.errfCode(n.Tag.Pos(), "E023", "unknown enum %q", et.Name)
		return nil
	}
	sub := scrutineeSub(ed, et)
	covered := map[string]bool{}
	literalLocals := c.enumLiteralLocals(n.Tag, et, s)
	refutableByVariant := map[string][]structArmPat{}
	sawWildcard := false
	var result ast.Type
	unify := func(armT ast.Type, p ast.Position, body ast.Expr) {
		if armT == nil {
			return
		}
		if result == nil {
			result = armT
			return
		}
		if unified := scalarNumericJoin(result, armT); unified != nil {
			result = unified
			return
		}
		if unified := unifyIfArms(result, armT); unified != nil {
			result = unified
			return
		}
		if !ast.Equal(result, armT) {
			c.errBranches(body, p, "match-expression arms differ: %s vs %s", result, armT)
		}
	}
	for i, arm := range n.Arms {
		if arm.IsWildcard {
			if arm.Guard == nil {
				if i != len(n.Arms)-1 {
					c.errIrrefutableArmNotLast(arm.P, "")
				}
				sawWildcard = true
			}
			if arm.Guard != nil {
				gt := c.checkExpr(arm.Guard, s)
				if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
					c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
				}
			}
			unify(c.checkArmAt(&arm.Body, s, want), arm.Body.Pos(), arm.Body)
			continue
		}
		if arm.TupleElems != nil {
			c.errfCode(arm.P, "E035", "tuple pattern requires a tuple scrutinee, got enum %s", ed.Name)
			continue
		}
		if arm.Literal != nil {
			c.errfCode(arm.P, "E035", "literal pattern requires a scalar scrutinee")
			continue
		}
		badQualifier := c.checkVariantQualifier(arm.P, arm.VariantModule, ed)
		varIdx := -1
		var variant *ast.EnumVariant
		for j := range ed.Variants {
			if ed.Variants[j].Name == arm.VariantName {
				varIdx = j
				variant = &ed.Variants[j]
				break
			}
		}
		if varIdx < 0 {
			if !badQualifier {
				c.errfCode(arm.P, "E014", "variant %q is not part of enum %s%s",
					c.variantHintName(ed, arm.VariantName), c.enumHintName(ed.Name), c.unknownVariantHint(arm.VariantName, ed))
			}
			unify(c.checkArmAt(&arm.Body, s, want), arm.Body.Pos(), arm.Body)
			continue
		}
		arm.EnumName = ed.Name
		arm.VariantIndex = varIdx
		if covered[arm.VariantName] {
			c.errfCode(arm.P, "E028", "variant %q already covered earlier in this match", c.variantHintName(ed, arm.VariantName))
		}
		if arm.NamedFields {
			arm.Bindings, arm.Payloads = c.settleNamedVariantPattern(arm.P, ed, variant, arm.FieldNames, arm.Bindings, arm.Payloads, arm.RestWritten)
			arm.FieldNames = slices.Clone(variant.FieldNames)
		}
		arm.Bindings, arm.BindingTypes = c.resolveVariantBindings(arm.P, ed, variant, arm.Bindings, sub)
		refutableByVariant[arm.VariantName] = append(refutableByVariant[arm.VariantName],
			structArmPat{payloads: arm.Payloads, types: arm.BindingTypes, guarded: arm.Guard != nil})
		armScope := newScope(s)
		if arm.AtBinding != "" {
			armScope.set(arm.AtBinding, et)
		}
		c.bindArmPayloads(arm.P, arm.Bindings, arm.BindingTypes, arm.Payloads, s, armScope)
		c.bindEnumLiteralPayloads(n.Tag, ed, variant, arm.Bindings, arm.BindingTypes, arm.Payloads, armScope, literalLocals)
		c.bindOpenPayloads(n.Tag, ed, variant, arm.Bindings, arm.Payloads, armScope)
		if arm.Guard == nil && !armPayloadsRefutable(arm.Payloads) {
			covered[arm.VariantName] = true
		}
		if arm.Guard != nil {
			gt := c.checkExpr(arm.Guard, armScope)
			if gt != nil && !ast.Equal(gt, ast.BoolType{}) {
				c.errfCode(arm.Guard.Pos(), "E027", "match guard must be bool, got %s", gt)
			}
		}
		unify(c.checkArmAt(&arm.Body, armScope, want), arm.Body.Pos(), arm.Body)
	}
	if !sawWildcard {
		for name, group := range refutableByVariant {
			if !covered[name] && c.payloadsExhaustive(group) {
				covered[name] = true
			}
		}
		for _, v := range ed.Variants {
			if !covered[v.Name] {
				c.errfCode(n.P, "E030", "match does not cover variant %s of enum %s — add an arm for it, or a `_` arm",
					c.variantHintName(ed, v.Name), c.enumHintName(ed.Name))
			}
		}
	}
	stampRemainderExprArms(n.Arms, ed)
	if isFloat(result) {
		n.IsFloat = true
	}
	return result
}

func (c *checker) calleeIsGenericFunc(id *ast.Ident, s *scope) bool {
	if _, isGen := c.info.GenericFuncs[id.Name]; !isGen || !c.funcVisibleHere(id.Name) {
		return false
	}
	_, bound := c.calleeBinding(id, s)
	return !bound
}

// calleeIsConstructor reports whether id names cell_new or an enum variant.
func (c *checker) calleeIsConstructor(id *ast.Ident, s *scope) bool {
	if id.Name == "cell_new" {
		return !c.boundLocally(id.Name, s)
	}
	return !c.isUserFuncOrLocal(id.Name, s) && len(c.visibleVariants(id.Name)) > 0
}

// writesTypeArgs reports whether the call n of the constructor name
// writes its count type arguments. A different number of them is an error.
func (c *checker) writesTypeArgs(n *ast.Call, name string, count int) bool {
	if !n.TypeArgsWritten {
		return false
	}
	if len(n.TypeArgs) != count {
		c.errfCode(n.P, "E040", "%s", arityMsg(name, count, len(n.TypeArgs), "type argument"))
		return false
	}
	return true
}

// constructorArg checks the one argument of the builtin constructor name,
// whose parameter has the type want.
func (c *checker) constructorArg(n *ast.Call, name string, want ast.Type, s *scope) {
	arg := n.Args[0]
	c.setElemHintFor(arg, want)
	c.expectedType = want
	at := c.checkExpr(arg, s)
	c.expectedType = nil
	c.elemHint = nil
	c.settleNumeric(arg, want)
	at = c.postSettleType(arg, at)
	c.stampStructTypeArgs(arg, want)
	c.refineCallTypeArgsFromDest(arg, want)
	at = c.maybeCoerceToDyn(want, &n.Args[0], at, s)
	if at != nil && !c.valueFits(arg, want, at) {
		c.errfCode(arg.Pos(), "E038", "argument 1 to %q: expected %s, got %s", name, want, at)
	}
}

func (c *checker) retagIndexAsTypeArgs(n *ast.Call, s *scope) {
	ix, ok := n.Callee.(*ast.Index)
	if !ok || len(n.TypeArgs) > 0 {
		return
	}
	if fa, ok := ix.Array.(*ast.FieldAccess); ok {
		// No value is indexed by a type, so a type in the brackets is a
		// type argument of the method.
		params := c.typeParamsInScope()
		if t, ok := c.indexAsType(ix.Idx, params, s); ok {
			c.resolveType(&t, params, ix.Idx.Pos())
			n.Callee = fa
			n.TypeArgs = []ast.Type{t}
			n.TypeArgsWritten = true
		}
		return
	}
	fn, ok := ix.Array.(*ast.Ident)
	if !ok || !c.calleeIsGenericFunc(fn, s) && !c.calleeIsConstructor(fn, s) {
		return
	}
	if gen := c.info.GenericFuncs[fn.Name]; gen != nil && len(gen.TypeParams) > 0 && slices.Contains(gen.ConstParams, gen.TypeParams[0]) {
		n.Callee = fn
		n.TypeArgs = []ast.Type{c.indexAsConstArg(ix.Idx, s)}
		n.TypeArgsWritten = true
		return
	}
	params := c.typeParamsInScope()
	t, ok := c.indexAsType(ix.Idx, params, s)
	if !ok {
		return
	}
	c.resolveType(&t, params, ix.Idx.Pos())
	n.Callee = fn
	n.TypeArgs = []ast.Type{t}
	n.TypeArgsWritten = true
}

func (c *checker) indexAsConstArg(e ast.Expr, s *scope) ast.Type {
	switch x := e.(type) {
	case *ast.NumberLit:
		if isConstArgLit(x) {
			return constArgOf(x)
		}
	case *ast.Ident:
		if c.isConstParam(x.Name, s) {
			return ast.ParamType{Name: x.Name}
		}
		if _, bound := c.identValueBinding(x.Name, s); !bound {
			t := ast.Type(ast.StructType{Name: x.Name})
			c.resolveType(&t, c.typeParamsInScope(), x.P)
			return t
		}
	}
	return ast.StructType{}
}

func isConstArgLit(n *ast.NumberLit) bool {
	return n.Width == 0 && !n.IsUnsigned && !n.IsFloat
}

func constArgOf(n *ast.NumberLit) ast.ConstArg {
	if n.ExceedsI64 || n.ExceedsU64 {
		return ast.ConstArg{Value: math.MaxInt64}
	}
	return ast.ConstArg{Value: n.Value}
}

// isRangeIndex reports a name that a scope at or above s binds as the index
// of a range `for` whose body s is in.
func (c *checker) isRangeIndex(name string, s *scope) bool {
	if found, ok := rangeIndexIn(name, s); ok {
		return found
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		if ent := c.captureChain[i]; ent.scope != nil {
			if found, ok := rangeIndexIn(name, ent.scope); ok {
				return found
			}
		}
	}
	return false
}

// rangeIndexIn walks up from s to the first scope that binds name or marks it
// as its range index.
func rangeIndexIn(name string, s *scope) (found, ok bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if cur.rangeBody == name {
			return true, true
		}
		if _, bound := cur.names[name]; bound {
			return false, true
		}
	}
	return false, false
}

// isLocalConst reports a name that a `const` in a body declares.
func (c *checker) isLocalConst(name string, s *scope) bool {
	if b := s.binder(name); b != nil {
		return b.vars[name] != nil && b.vars[name].Const
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		if ent := c.captureChain[i]; ent.scope != nil {
			if b := ent.scope.binder(name); b != nil {
				return b.vars[name] != nil && b.vars[name].Const
			}
		}
	}
	return false
}

func (c *checker) isConstParam(name string, s *scope) bool {
	if b := s.binder(name); b != nil {
		return b.consts[name]
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		if ent := c.captureChain[i]; ent.scope != nil {
			if b := ent.scope.binder(name); b != nil {
				return b.consts[name]
			}
		}
	}
	return false
}

func (c *checker) constArgDiags(fn *ast.FuncDecl, written []ast.Type, pos ast.Position, s *scope) {
	for i, ta := range written {
		if i >= len(fn.TypeParams) {
			return
		}
		tp := fn.TypeParams[i]
		_, isInt := ta.(ast.ConstArg)
		if !slices.Contains(fn.ConstParams, tp) {
			if isInt {
				c.errfCode(pos, "E090", "type parameter %s takes a type, not the integer %s", tp, ta)
			}
			continue
		}
		if ca, ok := ta.(ast.ConstArg); ok {
			if ca.Value > math.MaxInt32 {
				c.errfCode(pos, "E089", "the const argument for %s must fit in i32", tp)
			}
			continue
		}
		if pt, ok := ta.(ast.ParamType); ok && c.isConstParam(pt.Name, s) {
			continue
		}
		if st, ok := ta.(ast.StructType); ok && len(st.Args) == 0 {
			if _, bound := c.identValueBinding(st.Name, s); st.Name == "" || bound {
				c.errfCode(pos, "E089", "the const argument for %s must be an integer literal or a const parameter", tp)
				continue
			}
		}
		c.errfCode(pos, "E090", "const parameter %s takes an integer, not the type %s", tp, ta)
	}
}

func (c *checker) indexAsType(e ast.Expr, params map[string]bool, s *scope) (ast.Type, bool) {
	switch x := e.(type) {
	case *ast.Ident:
		if _, bound := c.identValueBinding(x.Name, s); bound {
			return nil, false
		}
		// Contextual primitive names are identifier tokens too. A value
		// binding above still wins over their type spelling.
		if x.Name == "char" {
			return ast.CharType{}, true
		}
		if x.Name == "str" {
			return ast.StrType{}, true
		}
		if x.Name == "bool" {
			return ast.BoolType{}, true
		}
		_, isStruct := c.info.Structs[x.Name]
		_, isEnum := c.info.Enums[x.Name]
		_, isResource := c.info.Resources[x.Name]
		if !params[x.Name] && !isStruct && !isEnum && !isResource {
			return nil, false
		}
		return ast.StructType{Name: x.Name}, true
	case *ast.Index:
		head, ok := c.indexAsType(x.Array, params, s)
		if !ok {
			return nil, false
		}
		var arg ast.Type
		if n, number := x.Idx.(*ast.NumberLit); number && isConstArgLit(n) {
			arg = constArgOf(n)
		} else if id, named := x.Idx.(*ast.Ident); named && c.isConstParam(id.Name, s) {
			arg = ast.ParamType{Name: id.Name}
		} else if arg, ok = c.indexAsType(x.Idx, params, s); !ok {
			return nil, false
		}
		st, nominal := head.(ast.StructType)
		if !nominal {
			return nil, false
		}
		return ast.StructType{Name: st.Name, Args: append(st.Args, arg)}, true
	case *ast.ArrayLit:
		// `[T]` is the type of a view of T.
		if len(x.Elems) != 1 || x.Const {
			return nil, false
		}
		elem, ok := c.indexAsType(x.Elems[0], params, s)
		if !ok {
			return nil, false
		}
		return ast.SliceType{Elem: elem}, true
	case *ast.TupleLit:
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			t, ok := c.indexAsType(el, params, s)
			if !ok {
				return nil, false
			}
			elems[i] = t
		}
		return ast.TupleType{Elems: elems}, len(elems) > 1
	}
	return nil, false
}

func (c *checker) instantiateFuncValue(n *ast.Ident, gf *ast.FuncDecl) (ast.Type, bool) {
	exp, ok := c.expectedType.(*ast.FuncType)
	if !ok {
		return nil, false
	}
	sig, ok := c.info.FuncSigs[n.Name]
	if !ok || len(sig.Params) != len(exp.Params) {
		return nil, false
	}
	sub := map[string]ast.Type{}
	for i := range sig.Params {
		c.unifyType(sig.Params[i], exp.Params[i], sub)
	}
	c.unifyType(sig.Result, exp.Result, sub)
	args := make([]ast.Type, len(gf.TypeParams))
	for i, tp := range gf.TypeParams {
		t, bound := sub[tp]
		if !bound {
			return nil, false
		}
		args[i] = t
	}
	c.checkTypeArgBounds(gf, args, sub, c.typeParamsInScope(), n.P)
	n.TypeArgs = args
	return substituteType(sig, sub), true
}

func (c *checker) errE040GenericFuncAsValue(p ast.Position, name string, fn *ast.FuncDecl) {
	tps := strings.Join(fn.TypeParams, ", ")
	plural := ""
	if len(fn.TypeParams) > 1 {
		plural = "s"
	}
	params := make([]string, 0, len(fn.Params))
	args := make([]string, 0, len(fn.Params))
	for _, pa := range fn.Params {
		params = append(params, fmt.Sprintf("%s: %s", pa.Name, pa.Type))
		args = append(args, pa.Name)
	}
	c.errfCode(p, "E040", "generic function %s cannot be used as a value — nothing here determines its type parameter%s %s. Wrap it in a lambda, which does: (%s) => %s(%s)",
		name, plural, tps, strings.Join(params, ", "), name, strings.Join(args, ", "))
}

// selfTypeArgs gives the type arguments of a call of the associated function
// name on `Self`: the type parameters of the impl, which the function that
// holds the call has too. It is nil when name has a type parameter of its own.
func (c *checker) selfTypeArgs(name string) []ast.Type {
	gd := c.info.Generics[name]
	if gd == nil {
		return nil
	}
	inScope := c.typeParamsInScope()
	var args []ast.Type
	for _, tp := range gd.GenericTypeParams() {
		if !inScope[tp] {
			return nil
		}
		args = append(args, ast.ParamType{Name: tp})
	}
	return args
}

func (c *checker) typeParamsInScope() map[string]bool {
	var set map[string]bool
	add := func(d *ast.FuncDecl) {
		if d == nil {
			return
		}
		for _, tp := range d.TypeParams {
			if set == nil {
				set = map[string]bool{}
			}
			set[tp] = true
		}
	}
	add(c.current)
	for _, e := range c.captureChain {
		add(e.outer)
	}
	return set
}

// isTypeParamInScope reports a name that hides a function and a const of the
// module.
func (c *checker) isTypeParamInScope(name string) bool {
	names := func(d *ast.FuncDecl) bool { return d != nil && slices.Contains(d.TypeParams, name) }
	return names(c.current) || slices.ContainsFunc(c.captureChain, func(e captureEntry) bool { return names(e.outer) })
}

// errOpenArgLit reports the struct literal argument e when a field is an
// array literal with no element and no other argument gave an array type for
// it. The type of the parameter after the call is want.
func (c *checker) errOpenArgLit(e ast.Expr, want ast.Type) bool {
	sl, ok := e.(*ast.StructLit)
	if !ok || sl.TypeArgsWritten {
		return false
	}
	sd := c.info.Structs[sl.TypeName]
	if sd == nil || len(sl.TypeArgs) != len(sd.TypeParams) {
		return false
	}
	final := sl.TypeArgs
	if st, isStruct := want.(ast.StructType); isStruct && st.Name == sd.Name && len(st.Args) == len(final) {
		final = st.Args
	}
	for i, tp := range sd.TypeParams {
		if !elemlessArray(sl.TypeArgs[i]) {
			continue
		}
		if elemlessArray(final[i]) {
			c.errE040StructUninferred(sl.P, tp, sd.Name)
			return true
		}
		if _, isArray := final[i].(ast.ArrayType); isArray {
			continue
		}
		for _, f := range sl.Fields {
			if _, empty := f.Value.(*ast.ArrayLit); !empty {
				continue
			}
			for _, df := range sd.Fields {
				if p, bare := df.Type.(ast.ParamType); bare && df.Name == f.Name && p.Name == tp {
					c.errfCode(f.Value.Pos(), "E043", "field %q: expected %s, got []", f.Name, final[i])
					return true
				}
			}
		}
	}
	return false
}

func (c *checker) errE040StructUninferred(p ast.Position, tp, name string) {
	c.errfCode(p, "E040", "could not infer type parameter %s for struct %s — supply it explicitly at the construction site (e.g. %s[i32] { ... }) or annotate the binding (e.g. let x: %s[i32] = ...)",
		tp, name, name, name)
}

// noTypeParams reports the type arguments that the call n writes for a callee
// with no type parameter.
func (c *checker) noTypeParams(n *ast.Call, callee string) {
	if n.TypeArgsWritten && len(n.TypeArgs) > 0 {
		c.errfCode(n.P, "E040", "%s", arityMsg(callee, 0, len(n.TypeArgs), "type argument"))
	}
}

// calleeLabel names the function id that the call n calls, with the receiver
// type of a method.
func calleeLabel(n *ast.Call, id *ast.Ident) string {
	if n.Method != nil {
		if _, ok := n.Method.Receiver.(ast.ArrayType); ok {
			return "Array." + n.Method.Field
		}
		if recv, ok := methodTypeName(n.Method.Receiver); ok {
			return demangle(recv) + "." + n.Method.Field
		}
	}
	if n.SourceCallee != "" {
		return n.SourceCallee
	}
	return demangle(id.Name)
}

func callSiteName(fn *ast.FuncDecl) (display, spelling string) {
	if fn.MethodRecv == "" || fn.MethodSimpleName == "" {
		return fn.Name, fn.Name
	}
	display = demangle(fn.MethodRecv) + "." + fn.MethodSimpleName
	if strings.HasPrefix(fn.Name, "__assoc_") {
		return display, display
	}
	return display, "." + fn.MethodSimpleName
}

// onlyOpenFieldsName is true when a field of the literal names the type
// parameter tp, and each such field has a value that holds an open unit variant.
func onlyOpenFieldsName(sd *ast.StructDecl, tp string, fields []ast.FieldInit, openField map[string]bool) bool {
	others := map[string]bool{}
	for _, p := range sd.TypeParams {
		others[p] = p != tp
	}
	declared := map[string]ast.Type{}
	for _, f := range sd.Fields {
		declared[f.Name] = f.Type
	}
	named := false
	for _, f := range fields {
		ft, ok := declared[f.Name]
		if !ok {
			continue
		}
		if _, names := paramTypeNotIn(ft, others); names {
			if !openField[f.Name] {
				return false
			}
			named = true
		}
	}
	return named
}

func boundParams(sub map[string]ast.Type) map[string]bool {
	out := make(map[string]bool, len(sub))
	for name := range sub {
		out[name] = true
	}
	return out
}

// isOpenProj reports an associated type of a type parameter, such as T::Item.
// The monomorph re-check judges an operator on it for each instance.
func isOpenProj(t ast.Type) bool {
	p, ok := t.(ast.ProjType)
	return ok && (containsParamType(p.Base) || isOpenProj(p.Base))
}

// openProjOperator gives the type of an operator with an open associated-type
// operand: bool for an order, open (nil) for arithmetic, bitwise and shift operators.
func openProjOperator(op string) (ast.Type, bool) {
	switch op {
	case "<", ">", "<=", ">=":
		return ast.BoolType{}, true
	case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>",
		"+|", "-|", "*|", "<<|", "+?", "-?", "*?", "/?", "%?", "<<?", ">>?":
		return nil, true
	}
	return nil, false
}

func containsParamType(t ast.Type) bool {
	_, found := paramTypeNotIn(t, nil)
	return found
}

func paramTypeNotIn(t ast.Type, inScope map[string]bool) (string, bool) {
	switch x := t.(type) {
	case ast.ParamType:
		if !inScope[x.Name] {
			return x.Name, true
		}
	case ast.ArrayType:
		return paramTypeNotIn(x.Elem, inScope)
	case ast.SliceType:
		return paramTypeNotIn(x.Elem, inScope)
	case ast.TupleType:
		for _, e := range x.Elems {
			if name, found := paramTypeNotIn(e, inScope); found {
				return name, true
			}
		}
	case ast.EnumType:
		for _, a := range x.Args {
			if name, found := paramTypeNotIn(a, inScope); found {
				return name, true
			}
		}
	case ast.StructType:
		for _, a := range x.Args {
			if name, found := paramTypeNotIn(a, inScope); found {
				return name, true
			}
		}
	case *ast.FuncType:
		for _, p := range x.Params {
			if name, found := paramTypeNotIn(p, inScope); found {
				return name, true
			}
		}
		return paramTypeNotIn(x.Result, inScope)
	}
	return "", false
}

func (c *checker) checkLocalFunc(fn *ast.FuncDecl, outer *scope) {
	sig := paramSig(fn.Params, fn.ReturnType, fn.ReturnOwn)
	outer.set(fn.Name, sig)
	prevInfer := c.inferReturns
	c.inferReturns = nil
	if fn.ReturnUnannotated {
		c.errMissingReturnType(fn)
		outer.poison(fn.Name)
		c.inferReturns = &[]ast.Type{}
	}

	root := newScope(nil)
	for _, p := range fn.Params {
		if _, dup := root.names[p.Name]; dup {
			c.errfCode(fn.P, "E018", "duplicate parameter %q", p.Name)
		}
		root.set(p.Name, p.Type)
	}

	captured := map[string]ast.Type{}
	var captureOrder []string

	prev := c.current
	prevSink := c.captureSink
	prevOuter := c.captureOuter
	prevLoop := c.loopDepth
	if prev != nil && fn.SourceModule == "" {
		fn.SourceModule = prev.SourceModule
	}
	c.current = fn
	c.loopDepth = 0
	prevHeld := c.heldAction
	c.heldAction = ""
	mySiblings := c.mutualRecSiblings
	c.captureSink = func(name string, t ast.Type) {
		if _, ok := captured[name]; ok {
			return
		}
		if name == fn.Name {
			return
		}
		if late := c.lateBinders[fn]; late[name] {
			delete(late, name)
			first := mySiblings[fn.Name]
			c.errfCode(fn.P, "E108", "nested function %q captures %q, but %q can call %q before the declaration of %q: declare %q before %q", fn.Name, name, first, fn.Name, name, name, first)
		}
		if mySiblings[name] != "" {
			return
		}
		captured[name] = t
		captureOrder = append(captureOrder, name)
	}
	c.captureOuter = outer
	c.captureChain = append(c.captureChain, captureEntry{sink: c.captureSink, scope: outer, outer: prev})
	defer func() {
		c.inferReturns = prevInfer
		c.current = prev
		c.captureSink = prevSink
		c.captureOuter = prevOuter
		c.captureChain = c.captureChain[:len(c.captureChain)-1]
		c.loopDepth = prevLoop
		c.heldAction = prevHeld
	}()

	c.checkBlock(fn.Body, root)
	if c.missesReturn(fn.ReturnType, fn.Body) {
		c.errfCode(fn.P, "E052", "missing return: %q has return type %s but can fall off the end without returning a value", c.funcDisplayName(fn), fn.ReturnType.String())
	}

	fn.Captures = nil
	for _, name := range captureOrder {
		fn.Captures = append(fn.Captures, ast.Param{Name: name, Type: captured[name]})
	}
	c.restampLitCaptures(fn.Captures, outer)
}

// checkConsts type-checks every const initializer, folded or not. It reports
// the folder's E093 for a const left in prog.Consts only when it is well-typed.
func (c *checker) checkConsts(prog *ast.Program) {
	for _, cd := range prog.FoldedConsts {
		c.constType(cd)
	}
	for _, cd := range prog.Consts {
		before := len(c.errors)
		c.constType(cd)
		if len(c.errors) == before && cd.FoldErr != "" {
			c.report(cd.SourceModule, cd.P, "E093", cd.FoldErr)
		}
	}
}

func (c *checker) constType(cd *ast.ConstDecl) ast.Type {
	if t, ok := c.constTypes[cd.Name]; ok {
		return t
	}
	if c.constBusy[cd.Name] {
		c.errfCode(cd.P, "E001", "const %s is defined in terms of itself", cd.Name)
		return nil
	}
	c.constBusy[cd.Name] = true
	prev := c.current
	c.current = &ast.FuncDecl{P: cd.P, SourceModule: cd.SourceModule}
	c.setElemHintFor(cd.Value, cd.Type)
	c.expectedType = cd.Type
	s := newScope(nil)
	t := c.checkExpr(cd.Value, s)
	c.expectedType = nil
	c.elemHint = nil
	if cd.Type != nil {
		c.settleNumeric(cd.Value, cd.Type)
		t = c.postSettleType(cd.Value, t)
		t = c.maybeCoerceToDyn(cd.Type, &cd.Value, t, s)
		if t != nil && !c.assignable(cd.Type, t) {
			c.errfCode(cd.P, "E002", "const %s: expected %s, got %s%s", cd.Name, cd.Type, t, assignHint(cd.Type, t))
		}
		t = cd.Type
	}
	c.current = prev
	delete(c.constBusy, cd.Name)
	c.constTypes[cd.Name] = t
	return t
}

// bareGenericCall reports a call of a generic function with no written type
// arguments.
func (c *checker) bareGenericCall(call *ast.Call) bool {
	id, ok := call.Callee.(*ast.Ident)
	return ok && len(call.TypeArgs) == 0 && c.info.GenericFuncs[id.Name] != nil
}

// givesBranches reports an if, a match or a block that gives a value.
func givesBranches(e ast.Expr) bool {
	switch e.(type) {
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		return true
	}
	return false
}

// checkExprAt checks e in a position that expects a value of type want.
func (c *checker) checkExprAt(e ast.Expr, s *scope, want ast.Type) ast.Type {
	saved := c.expectedType
	c.expectedType = want
	t := c.checkExpr(e, s)
	c.expectedType = saved
	return t
}

// typedExpr is an expression that has its check, and the type that it gave.
type typedExpr struct {
	e ast.Expr
	t ast.Type
}

// checkAround checks e, a node that the checker made around operands that have
// their check. A second check of an operand would double the time at each
// level of a nest.
func (c *checker) checkAround(e ast.Expr, s *scope, operands ...typedExpr) ast.Type {
	if c.typed == nil {
		c.typed = map[ast.Expr]ast.Type{}
	}
	for _, o := range operands {
		c.typed[o.e] = o.t
	}
	t := c.checkExpr(e, s)
	for _, o := range operands {
		delete(c.typed, o.e)
	}
	return t
}

func (c *checker) checkExpr(e ast.Expr, s *scope) ast.Type {
	if t, ok := c.typed[e]; ok {
		return t
	}
	before := len(c.errors)
	failuresBefore := c.failures
	t := c.boundedType(e, c.checkExprInner(e, s))
	if c.isUnknownType(t) {
		t = nil
		c.failures++
	}
	if t == nil && (len(c.errors) > before || c.failures > failuresBefore) {
		if c.failedExprs == nil {
			c.failedExprs = map[ast.Expr]bool{}
		}
		c.failedExprs[e] = true
		c.failures++
	}
	if nt, number := t.(ast.NumberType); number && nt.Integral {
		if _, local := e.(*ast.Ident); local {
			// A branch converts an integer local to a float.
			nt.Integral = false
			t = nt
		}
	}
	switch t.(type) {
	case ast.NumberType, ast.FloatType:
		if c.numericTypes == nil {
			c.numericTypes = make(map[ast.Expr]ast.Type)
		}
		c.numericTypes[e] = t
	}
	t = c.postNumericType(e, t)
	if field, ok := e.(*ast.FieldAccess); ok {
		if primitiveArrayCopy(t) {
			if c.info.ArrayFieldCopies == nil {
				c.info.ArrayFieldCopies = map[*ast.FieldAccess]bool{}
			}
			c.info.ArrayFieldCopies[field] = true
		} else {
			delete(c.info.ArrayFieldCopies, field)
		}
	}
	if sl, ok := e.(*ast.StructLit); ok && t != nil {
		if c.litTypes == nil {
			c.litTypes = map[*ast.StructLit]ast.Type{}
		}
		c.litTypes[sl] = t
	}
	if c.current != nil && c.current.NoRC {
		if id, ok := e.(*ast.Ident); ok {
			if c.noRCIdentTypes == nil {
				c.noRCIdentTypes = make(map[*ast.Ident]ast.Type)
			}
			c.noRCIdentTypes[id] = t
		}
	}
	return t
}

func (c *checker) checkCastTarget(target ast.Type, pos ast.Position) bool {
	before := len(c.errors)
	c.checkTypeKnown(target, c.typeParamsInScope(), pos)
	return len(c.errors) == before
}

func (c *checker) checkExprInner(e ast.Expr, s *scope) ast.Type {
	switch n := e.(type) {
	case *ast.NumberLit:
		if (n.ExceedsI64 || n.ExceedsU64) && !c.wideSeen[n] {
			if c.wideSeen == nil {
				c.wideSeen = map[*ast.NumberLit]bool{}
			}
			c.wideSeen[n] = true
			c.wideLits = append(c.wideLits, wideLit{lit: n, path: c.currentModule()})
		}
		if n.IsFloat {
			return ast.FloatType{Width: n.FloatWidth, Polymorphic: n.FloatWidth == 0}
		}
		if n.Width != 0 {
			t := ast.NumberType{Width: n.Width, Signed: !n.IsUnsigned}
			c.checkLiteralFits(n, t, c.negatedLits[n])
			return t
		}
		return ast.NumberType{Polymorphic: true}
	case *ast.DowncastExpr:
		inner := c.checkExpr(n.Inner, s)
		if !c.checkCastTarget(n.Target, n.P) {
			return nil
		}
		if st, isBareStruct := n.Target.(ast.StructType); isBareStruct && len(st.Args) == 0 {
			if _, isEnum := c.info.Enums[st.Name]; isEnum {
				n.Target = ast.EnumType{Name: st.Name}
			}
		}
		if src, ok := inner.(ast.NumberType); ok {
			dst, ok := n.Target.(ast.NumberType)
			_, toChar := n.Target.(ast.CharType)
			if !ok && !toChar {
				c.errfCode(n.P, "E060", "'as?' from %s converts only to an integer type or `char`, got %s", inner, n.Target)
				return ast.EnumType{Name: "Option", Args: []ast.Type{n.Target}}
			}
			if src.Polymorphic {
				src = ast.NumberType{Width: 64, Signed: true}
				c.settleNumeric(n.Inner, src)
			}
			if toChar {
				n.Lowered = c.buildCheckedCharCast(n, src, s)
				return ast.EnumType{Name: "Option", Args: []ast.Type{n.Target}}
			}
			n.Lowered = c.buildCheckedCast(n, src, dst, s)
			return ast.EnumType{Name: "Option", Args: []ast.Type{dst}}
		}
		dt, ok := inner.(ast.DynTraitType)
		if !ok {
			c.errfCode(n.P, "E059", "'as?' requires a 'dyn Trait' value or an integer on the left, got %s", inner)
			return ast.EnumType{Name: "Option", Args: []ast.Type{n.Target}}
		}
		n.Trait = dt.Trait0()
		n.Traits = dt.Traits
		tn, hasName := methodTypeName(n.Target)
		st, isStruct := n.Target.(ast.StructType)
		et, isEnum := n.Target.(ast.EnumType)
		// The type tag of a trait object names the declaration, not its type arguments.
		if !hasName || !(isStruct || isEnum) || len(st.Args) > 0 || len(et.Args) > 0 {
			c.errfCode(n.P, "E060", "'as?' downcast target must be a concrete struct or enum type (slice 1), got %s", n.Target)
			return nil
		}
		if !c.implementsAllDynTraits(dt, tn, n.Target) {
			c.errfCode(n.P, "E060", "%s does not implement %s, so a '%s' cannot downcast to it", n.Target, c.missingDynTraits(dt, n.Target), dt.String())
		}
		return ast.EnumType{Name: "Option", Args: []ast.Type{n.Target}}
	case *ast.CastExpr:
		// The destination of the cast is not a destination of its operand.
		savedExpected := c.expectedType
		c.expectedType = nil
		inner := c.checkExpr(n.Inner, s)
		c.expectedType = savedExpected
		if !c.checkCastTarget(n.Target, n.P) {
			return nil
		}
		if c.holdsPendingLitLocal(n.Inner) {
		} else if c.quietOpenReceiver(n.Inner) {
			// The target of a cast gives an open local no type.
		} else if c.followLitFloatCast(n) {
		} else if ft, innerIsFloat := inner.(ast.FloatType); innerIsFloat {
			if _, tgtIsInt := n.Target.(ast.NumberType); tgtIsInt || !ft.Polymorphic {
				floatHint := ast.FloatType(ft)
				if ft.Polymorphic {
					floatHint = ast.FloatType{Width: 64}
				}
				c.settleNumeric(n.Inner, floatHint)
			} else {
				c.settleNumeric(n.Inner, n.Target)
			}
		} else if _, innerIsInt := inner.(ast.NumberType); innerIsInt && isFloat(n.Target) && !isBareNumericLiteral(n.Inner) {
			c.settleNumeric(n.Inner, c.castOperandInt(inner, n.Inner))
		} else if _, tgtIsChar := n.Target.(ast.CharType); tgtIsChar {
			c.settleNumeric(n.Inner, c.castOperandInt(inner, n.Inner))
		} else if _, tgtNum := n.Target.(ast.NumberType); tgtNum && !isBareNumericLiteral(n.Inner) {
			// A literal expression computes at its own type, and the cast converts the result.
			c.settleNumeric(n.Inner, c.castOperandInt(inner, n.Inner))
		} else {
			c.settleNumeric(n.Inner, n.Target)
		}
		inner = c.postSettleType(n.Inner, inner)
		n.InnerType = inner
		_, innerIsNum := inner.(ast.NumberType)
		_, innerIsFloat := inner.(ast.FloatType)
		_, targetIsNum := n.Target.(ast.NumberType)
		_, targetIsFloat := n.Target.(ast.FloatType)
		if (innerIsNum || innerIsFloat) && (targetIsNum || targetIsFloat) {
			return n.Target
		}
		if _, tgtIsChar := n.Target.(ast.CharType); tgtIsChar && innerIsNum {
			if lit, ok := n.Inner.(*ast.NumberLit); ok && !validScalarValue(lit.Value) {
				c.errfCode(n.P, "E071", "%d is not a Unicode scalar value, so it cannot be cast to `char`: the range is 0..0x10FFFF excluding the surrogates 0xD800..0xDFFF%s — use `as? char` for a value that is only known at run time", lit.Value, surrogateHint(lit.Value))
			}
			return n.Target
		}
		if _, innerIsChar := inner.(ast.CharType); innerIsChar && targetIsNum {
			return n.Target
		}
		if nt, ok := n.Target.(ast.NumberType); ok && !descriptorType(inner) && nt.IsPointerWidth() {
			switch inner.(type) {
			case ast.ArrayType, ast.SliceType, ast.StringType, ast.StructType:
				c.checkPointerCast(n, inner)
				return n.Target
			}
		}
		if nt, ok := inner.(ast.NumberType); ok && !descriptorType(n.Target) && (nt.NormalWidth() == 32 || nt.IsPointerWidth()) {
			switch n.Target.(type) {
			case ast.ArrayType, ast.StringType, ast.StructType:
				if nt.NormalWidth() == 32 && !nt.IsPointerWidth() {
					c.errfCode(n.P, "E069", "reinterpreting a 32-bit `%s` value as the pointer-shaped type `%s` via `as` truncates the address: the high 32 bits were lost when the value became `%s`, so this recovers a corrupt pointer once the heap exceeds 4 GiB — carry pointer-shaped values in a `usize` local/param instead", inner, n.Target, inner)
				} else {
					c.checkPointerCast(n, inner)
				}
				return n.Target
			}
		}
		c.stampStructTypeArgs(n.Inner, n.Target)
		c.refineCallTypeArgsFromDest(n.Inner, n.Target)
		inner = c.maybeCoerceToDyn(n.Target, &n.Inner, inner, s)
		n.InnerType = inner
		if c.assignable(n.Target, inner) {
			return n.Target
		}
		if inner == nil {
			return n.Target
		}
		c.errfCode(n.P, "E033", "cannot cast %s to %s: `as` converts only between numeric types", inner, n.Target)
		return n.Target
	case *ast.BoolLit:
		return ast.BoolType{}
	case *ast.UnitLit:
		return ast.VoidType{}
	case *ast.StringLit:
		return ast.StringType{}
	case *ast.CharLit:
		if n.IsByte {
			return ast.NumberType{Width: 8, Signed: false}
		}
		return ast.CharType{}
	case *ast.FString:
		if n.Desugared == nil {
			if len(n.Parts) == 0 {
				n.Desugared = &ast.StringLit{P: n.P, Value: ""}
			} else {
				var built ast.Expr
				for _, part := range n.Parts {
					var piece ast.Expr
					if part.Expr != nil {
						call := &ast.Call{
							P: n.P,
							Callee: &ast.FieldAccess{
								P:      n.P,
								Target: part.Expr,
								Field:  "to_string",
							},
						}
						if c.interpolated == nil {
							c.interpolated = map[*ast.Call]bool{}
						}
						c.interpolated[call] = true
						piece = call
					} else {
						piece = &ast.StringLit{P: n.P, Value: part.Lit}
					}
					if built == nil {
						built = piece
					} else {
						built = &ast.Binary{P: n.P, Op: "+", Left: built, Right: piece}
					}
				}
				n.Desugared = built
			}
		}
		_ = c.checkExpr(n.Desugared, s)
		return ast.StringType{}
	case *ast.FloatLit:
		if n.Width != 0 {
			return ast.FloatType{Width: n.Width}
		}
		return ast.FloatType{Polymorphic: true}
	case *ast.Ident:
		// A name with an enum or a module is a variant, which no binding hides.
		bindable := !n.Builtin && n.EnumName == "" && n.VariantModule == ""
		if t, ok := s.lookup(n.Name); ok && bindable {
			n.Local = true
			n.ConstParam = s.binder(n.Name).consts[n.Name]
			if t == nil && s.isPoisoned(n.Name) {
				c.failures++
			}
			c.noteLitIdent(n, t, s.lookupVarDecl(n.Name))
			c.noteLitFuncValue(n, t)
			return t
		}
		if len(c.captureChain) > 0 && bindable {
			for i := len(c.captureChain) - 1; i >= 0; i-- {
				ent := c.captureChain[i]
				if ent.scope == nil {
					continue
				}
				if t, ok := ent.scope.lookup(n.Name); ok {
					n.Local = true
					n.ConstParam = ent.scope.binder(n.Name).consts[n.Name]
					if t == nil && ent.scope.isPoisoned(n.Name) {
						c.failures++
					}
					for j := i; j < len(c.captureChain); j++ {
						if c.captureChain[j].sink != nil {
							c.captureChain[j].sink(n.Name, t)
						}
					}
					if decl := ent.scope.lookupVarDecl(n.Name); decl != nil {
						c.noteLitIdent(n, t, decl)
					}
					c.noteLitFuncValue(n, t)
					return t
				}
			}
		}
		wrapper, reserved := StdlibOnlyBuiltins[n.Name]
		reserved = reserved && !c.inStdlibContext()
		if reserved {
			c.errfCode(n.P, "E097", "builtin %q is reserved for the standard library; call %s instead", n.Name, wrapper)
		}
		if c.unsafeFuncs[n.Name] != "" && c.callee != ast.Expr(n) && c.funcVisibleHere(n.Name) {
			c.errfCode(n.P, "E095", "unsafe function %q cannot be used as a value; a function value carries no unsafe obligation", demangle(n.Name))
		}
		if gf, isGen := c.info.GenericFuncs[n.Name]; isGen && c.funcVisibleHere(n.Name) {
			if t, ok := c.instantiateFuncValue(n, gf); ok {
				return t
			}
			c.errE040GenericFuncAsValue(n.P, n.Name, gf)
			return nil
		}
		if sig, ok := c.visibleFuncSig(n.Name); ok {
			if c.builtinFuncs[n.Name] && c.callee != ast.Expr(n) && !reserved {
				c.errfCode(n.P, "E098", "builtin %q can only be called, not used as a value", n.Name)
				return nil
			}
			if lanesInside(sig) && c.callee != ast.Expr(n) {
				c.errfCode(n.P, "E085", "function %s takes or returns a lane value and cannot be used as a value; a lane value crosses only a direct call", n.Name)
			}
			return sig
		}
		if cd, ok := c.consts[n.Name]; ok && bindable && !c.isTypeParamInScope(n.Name) && c.moduleSeesVariant(c.currentModule(), cd.SourceModule) {
			return c.constType(cd)
		}
		if n.EnumName == "" && n.VariantModule != "" {
			en, ok := c.moduleVariantEnum(n.P, n.Name, n.VariantModule, "", c.expectedType)
			if !ok {
				return nil
			}
			n.EnumName = en
		}
		if n.EnumName == "" {
			if en := c.expectedEnumName(c.expectedType); en != "" {
				if _, ok, _ := c.resolveVariant(n.Name, en); ok {
					n.EnumName = en
				}
			}
		}
		if vr, ok, multi := c.resolveVariant(n.Name, n.EnumName); ok {
			if len(vr.payloads) > 0 {
				c.errfCode(n.P, "E036", "variant %s expects %d payload argument(s); call it as %s(...)",
					n.Name, len(vr.payloads), n.Name)
				return nil
			}
			n.EnumName = vr.enumName
			t := ast.EnumType{Name: vr.enumName, Args: n.TypeArgs}
			c.recordEnumConstruction(n, vr, t, nil, c.expectedType)
			return t
		} else if multi {
			c.errfCode(n.P, "E036", "variant %q is declared in multiple enums (%s) — qualify the reference, e.g. %s",
				n.Name, c.variantEnumList(n.Name), c.variantQualifierHint(n.Name, ""))
			return nil
		} else if n.EnumName != "" {
			c.errfCode(n.P, "E036", "enum %s has no variant %q", c.enumHintName(n.EnumName), n.Name)
			return nil
		}
		if n.Name == ast.RangeModule {
			c.errfCode(n.P, "E001", "a range `a..b` outside a `for` header requires `import \"core/iter\";`")
			return nil
		}
		c.errIdent(n, s, "cannot find %q in this scope", n.Name)
		return nil
	case *ast.ArrayLit:
		hint := c.elemHint
		c.elemHint = nil
		if et, ok := n.ElemType.(ast.EnumType); ok && hint == nil && c.expectedType == nil && len(et.Args) > 0 && !c.holdsOpenPart(et) {
			// The receiver of an `eq` call keeps the type that the comparison gave it.
			hint = et
		}
		openArg := c.openArrayArg == n
		c.openArrayArg = nil
		var elemExpected ast.Type
		switch at := c.expectedType.(type) {
		case ast.ArrayType:
			elemExpected = at.Elem
		case ast.SliceType:
			elemExpected = at.Elem
		}
		c.expectedType = nil
		checkElem := func(el ast.Expr) ast.Type {
			c.expectedType = elemExpected
			t := c.checkExpr(el, s)
			c.expectedType = nil
			if c.joinExpects(elemExpected) && !c.keepsBarePart(el, elemExpected, t) && c.takeDest(el, t, elemExpected) {
				return elemExpected
			}
			return t
		}
		if dt, ok := hint.(ast.DynTraitType); ok {
			for i := range n.Elems {
				t := checkElem(n.Elems[i])
				t = c.maybeCoerceToDyn(dt, &n.Elems[i], t, s)
				if t != nil && !c.assignable(dt, t) {
					c.errfCode(n.Elems[i].Pos(), "E034",
						"array element of type %s does not implement %s, so it cannot be a `%s`",
						t, c.missingDynTraits(dt, t), dt.String())
				}
			}
			n.ElemType = dt
			return ast.ArrayType{Elem: dt}
		}
		if len(n.Elems) == 0 {
			if n.ElemType != nil {
				return ast.ArrayType{Elem: n.ElemType}
			}
			return ast.ArrayType{Elem: nil}
		}
		// A hint with an open number comes from literals, so a typed element settles it.
		if eu, ok := hint.(ast.EnumType); ok && !holdsPolymorphicNumeric(eu) {
			types := make([]ast.Type, len(n.Elems))
			var join ast.Type
			for i := range n.Elems {
				types[i] = c.maybeCoerceToDyn(eu, &n.Elems[i], checkElem(n.Elems[i]), s)
				if i == 0 {
					join = types[i]
				} else if join != nil && types[i] != nil {
					join = unifyIfArms(join, types[i])
				}
			}
			settled := make([]ast.Type, len(n.Elems))
			var misfits []int
			for i, el := range n.Elems {
				et := types[i]
				if et != nil && !c.assignable(eu, et) {
					c.settleNumeric(el, eu)
					et = c.postSettleType(el, et)
				}
				settled[i] = et
				if et != nil && !c.valueFits(el, eu, et) {
					misfits = append(misfits, i)
				}
			}
			for _, i := range misfits {
				c.errElem(n.Elems[i], "array element: expected %s, got %s", eu, settled[i])
			}
			n.ElemType = eu
			return ast.ArrayType{Elem: eu}
		}
		if _, ok := elemExpected.(ast.StrType); ok {
			for _, el := range n.Elems {
				if t := checkElem(el); t != nil && !c.assignable(elemExpected, t) {
					c.errElem(el, "array element: expected %s, got %s", elemExpected, t)
				}
			}
			n.ElemType = elemExpected
			return ast.ArrayType{Elem: elemExpected}
		}
		var joined openValues
		if !c.joinExpects(elemExpected) {
			joined = c.openJoin(n.Elems, s)
		}
		elemT := checkElem(n.Elems[0])
		elemTypes := []ast.Type{elemT}
		invalid := false
		floatDest, toFloat := elemExpected.(ast.FloatType)
		toFloat = toFloat && !floatDest.Polymorphic
		var prefix litPrefixScan
		var litLead ast.Type
		var beside []int
		for i, el := range n.Elems[1:] {
			t := checkElem(el)
			elemTypes = append(elemTypes, t)
			if t == nil || elemT == nil || holdsOpenCallResult(t) {
				continue
			}
			if holdsOpenCallResult(elemT) {
				elemT = t
				continue
			}
			if ll := c.intLitLocalBesideFloat(&prefix, n.Elems[:i+1], el, elemT, t); ll != nil {
				// At a float destination, litLocalsInFloatDest reports the element.
				if !toFloat {
					want, got := elemT, t
					c.afterLitFix(ll, func() {
						c.errElem(el, "array element: expected %s, got %s", litWidthIn(want, ll.width), litWidthIn(got, ll.width))
					})
				}
				continue
			}
			if ast.Equal(t, elemT) {
				// A typed value settles the literal parts before it.
				if holdsPolymorphicNumeric(elemT) {
					litLead = elemT
					elemT = unifyIfArms(elemT, t)
				}
				continue
			}
			if unified := nestedArrayLiteralJoin(n.Elems, elemTypes, elemT); unified != nil {
				elemT = unified
				continue
			}
			if unified := scalarNumericJoin(elemT, t); unified != nil {
				elemT = unified
				continue
			}
			if unified := unifyIfArms(elemT, t); unified != nil {
				elemT = unified
				continue
			}
			// An untyped literal does not settle the type parameter of an outer call.
			inScope := c.typeParamsInScope()
			if fitsOpen(t, elemT, inScope) {
				if holdsPolymorphicNumeric(elemT) {
					for j, et := range elemTypes[:i+1] {
						if holdsPolymorphicNumeric(et) {
							beside = append(beside, j)
						}
					}
					elemT = t
				}
				continue
			}
			if fitsOpen(elemT, t, inScope) {
				if holdsPolymorphicNumeric(t) {
					beside = append(beside, i+1)
					continue
				}
				elemT = t
				// The literals beside the open value take the type of the typed value.
				for _, j := range beside {
					if unifyIfArms(elemT, elemTypes[j]) == nil {
						c.errElem(n.Elems[j], "array element: expected %s, got %s", elemT, elemTypes[j])
						invalid = true
					}
				}
				beside = nil
				continue
			}
			if c.joinExpects(elemExpected) && c.elemsTake(n.Elems[:i+2], elemTypes, elemExpected) {
				elemT = elemExpected
				continue
			}
			invalid = true
			if openArg && (holdsPolymorphicNumeric(elemT) || holdsPolymorphicNumeric(t)) {
				// The call can still settle the literals, so it gives the label.
				c.holdElemErr(n, el.Pos(), c.literalDefaults(elemT, n.Elems[:i+1]), t)
				continue
			}
			c.errMixedElem(n.Elems[0], el, c.literalJoinAt(elemT, elemExpected, n, i+1, toFloat, floatDest), t)
		}
		typedJoin := c.typedBesideOpen(n.Elems, elemTypes, elemT)
		if !c.settleJoin(joined, n.Elems, elemT) {
			return nil
		}
		// Where the literals before the typed value could take the expected
		// type, the bad element has the only diagnostic.
		settleable := c.elemSettleable(elemT, elemExpected) || litLead != nil && c.elemSettleable(litLead, elemExpected)
		var refused ast.Type
		if toFloat && elemT != nil {
			refused = c.litLocalsInFloatDest(n, elemTypes, floatDest)
		}
		if elemT == nil {
			if invalid && typedJoin {
				c.markTypedJoinCalls(joined)
			}
			return nil
		}
		if invalid {
			if c.joinFailedArrays == nil {
				c.joinFailedArrays = map[*ast.ArrayLit]bool{}
			}
			c.joinFailedArrays[n] = true
		} else {
			delete(c.joinFailedArrays, n)
		}
		if invalid && elemExpected != nil && settleable {
			if typedJoin {
				c.markTypedJoinCalls(joined)
			}
			if w, ok := elemT.(ast.NumberType); ok && !w.Polymorphic {
				// The typed elements settle the literal locals, as they
				// settle the literals.
				c.fixElemLitLocals(n.Elems, w)
				n.ElemType = w
			}
			return nil
		}
		if at, ok := refused.(ast.ArrayType); ok {
			n.ElemType = at.Elem
			return at
		}
		if own := cmp.Or(c.errKeptIntCallElems(n.Elems, elemTypes, elemT), c.elemsKeepIntegers(n.Elems, elemTypes, elemT)); own != nil {
			n.ElemType = own
			return ast.ArrayType{Elem: own}
		}
		// A typed destination settles the literals, and the typed values widen to it.
		if c.joinExpects(elemExpected) {
			elemT = destElemType(elemT, elemExpected, n.Elems)
		}
		if w := c.wideBesideLitLocal(elemT, n.Elems); w != nil {
			elemT = w
		}
		n.ElemType = elemT
		for i, el := range n.Elems {
			if p := c.barePartValue(el, elemT, elemTypes[i]); p != nil {
				c.errfCode(p.value.Pos(), "E034", "array element: expected %s, got %s", p.want, p.got)
			}
		}
		for _, el := range n.Elems {
			c.settleNumeric(el, elemT)
		}
		c.lanesContained(ast.ArrayType{Elem: elemT}, n.P)
		return ast.ArrayType{Elem: elemT}
	case *ast.Index:
		c.markReadJoins(n.Array, s)
		if readsStep(n) {
			c.keepStepsOpen(n.Array)
			c.expectedType = stepReadHint(n, c.expectedType)
		} else if isCompositeType(c.expectedType) {
			c.expectedType = nil
		}
		at := c.checkExpr(n.Array, s)
		it := c.settleIndexOperand(n.Idx, c.checkExpr(n.Idx, s))
		if nt, ok := it.(ast.NumberType); ok {
			n.IdxUnsigned = !nt.IsSigned()
		} else if it != nil {
			c.errfCode(n.Idx.Pos(), "E034", "index must be an integer, got %s", it)
		}
		if arr, ok := at.(ast.ArrayType); ok {
			if arr.Elem == nil && !readsLocal(n.Array) {
				c.errOpenArray(n.Array.Pos())
			}
			n.ElemType = arr.Elem
			return arr.Elem
		}
		if sl, ok := at.(ast.SliceType); ok {
			n.IsSlice = true
			n.ElemType = sl.Elem
			return sl.Elem
		}
		if _, ok := at.(ast.StringType); ok {
			n.IsString = true
			return ast.NumberType{Width: 8, Signed: false}
		}
		if _, ok := at.(ast.StrType); ok {
			n.IsString = true
			return ast.NumberType{Width: 8, Signed: false}
		}
		if at != nil {
			c.errfCode(n.P, "E034", "indexing non-array value of type %s", at)
		}
		return nil
	case *ast.SliceExpr:
		st := c.checkExpr(n.Source, s)
		if n.Low != nil {
			lt := c.settleIndexOperand(n.Low, c.checkExpr(n.Low, s))
			if lt != nil && !ast.Equal(lt, ast.NumberType{}) {
				c.errfCode(n.Low.Pos(), "E037", "slice low bound must be i32, got %s", lt)
			}
		}
		if n.High != nil {
			ht := c.settleIndexOperand(n.High, c.checkExpr(n.High, s))
			if ht != nil && !ast.Equal(ht, ast.NumberType{}) {
				c.errfCode(n.High.Pos(), "E037", "slice high bound must be i32, got %s", ht)
			}
		}
		if arr, ok := st.(ast.ArrayType); ok {
			n.ElemType = arr.Elem
			return ast.SliceType{Elem: arr.Elem}
		}
		if sl, ok := st.(ast.SliceType); ok {
			n.SourceIsSlice = true
			n.ElemType = sl.Elem
			return sl
		}
		if _, ok := st.(ast.StringType); ok {
			n.IsString = true
			return ast.EnumType{Name: "Option", Args: []ast.Type{ast.StrType{}}}
		}
		if _, ok := st.(ast.StrType); ok {
			n.IsString = true
			return ast.EnumType{Name: "Option", Args: []ast.Type{ast.StrType{}}}
		}
		if st != nil {
			c.errfCode(n.P, "E037", "cannot slice value of type %s", st)
		}
		return nil
	case *ast.Call:
		// A second check sees the type that the local has now.
		c.stampLocalStep(n)
		c.keepLitFuncValue(n.Callee)
		c.noteLitFuncArgs(n, s)
		defer c.settleLitFuncArgs(n)
		c.markAddressArgs(n, s)
		c.laneIndexArg(n)
		c.sysregNameArg(n)
		c.atomicFormArg(n)
		delete(c.info.IntrinsicCalls, n)
		callExpected := c.expectedType
		if callExpected == nil {
			callExpected = c.callPlaces[n]
		}
		c.expectedType = nil
		var writtenTypeArgs []ast.Type
		recvTypeArgs := false
		c.retagIndexAsTypeArgs(n, s)
		if id, ok := n.Callee.(*ast.Ident); ok && len(n.Args) == 1 && !c.boundLocally(id.Name, s) {
			switch id.Name {
			case "print", "write", "eprint":
				c.noTypeParams(n, id.Name)
				at := c.checkExpr(n.Args[0], s)
				at = c.postSettleType(n.Args[0], at)
				if at == nil {
					return ast.VoidType{}
				}
				switch at.(type) {
				case ast.StringType, ast.StrType:
					return ast.VoidType{}
				}
				if !c.typeImplementsDisplay(at) {
					if !c.quietOpenReceiver(n.Args[0]) {
						c.errfCode(n.Args[0].Pos(), "E038",
							"argument 1 to %q: %s does not implement `Display` — %s",
							id.Name, at, displayHint(at))
					}
					return ast.VoidType{}
				}
				arg := n.Args[0]
				n.Args[0] = &ast.Call{
					P: arg.Pos(),
					Callee: &ast.FieldAccess{
						P:      arg.Pos(),
						Target: arg,
						Field:  "to_string",
					},
				}
				c.typedRecv, c.typedRecvType = arg, at
				_ = c.checkExpr(n.Args[0], s)
				c.typedRecv, c.typedRecvType = nil, nil
				return ast.VoidType{}
			}
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "map_new" {
			c.needCoreMap(n.P)
			if c.writesTypeArgs(n, id.Name, 2) && len(n.Args) == 1 {
				c.constructorArg(n, id.Name, ast.NumberType{}, s)
				return ast.StructType{Name: "Map", Args: n.TypeArgs}
			}
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "__send_adopt" {
			if len(n.Args) != 1 {
				c.errfCode(n.P, "E004", "__send_adopt expects 1 argument, got %d", len(n.Args))
				return nil
			}
			c.checkExpr(n.Args[0], s)
			if callExpected == nil {
				c.errfCode(n.P, "E003", "__send_adopt takes the declared type of its binding: write `let v: T = __send_adopt(addr)`")
				return nil
			}
			return callExpected
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "__send_root" {
			if len(n.Args) != 1 {
				c.errfCode(n.P, "E004", "__send_root expects 1 argument, got %d", len(n.Args))
				return nil
			}
			c.checkExpr(n.Args[0], s)
			return ast.NumberType{Width: ast.WidthPtr, Signed: false, Spelling: "usize"}
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "__send_release" {
			if len(n.Args) != 1 {
				c.errfCode(n.P, "E004", "__send_release expects 1 argument, got %d", len(n.Args))
				return nil
			}
			c.checkExpr(n.Args[0], s)
			return ast.VoidType{}
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "share_unchecked" {
			if len(n.Args) != 1 {
				c.errfCode(n.P, "E004", "share_unchecked expects 1 argument, got %d", len(n.Args))
				return nil
			}
			c.checkUnsafeCallee(n, s)
			return c.checkExpr(n.Args[0], s)
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "__send_copy" {
			if len(n.Args) != 1 {
				c.errfCode(n.P, "E004", "__send_copy expects 1 argument, got %d", len(n.Args))
				return nil
			}
			at := c.checkExpr(n.Args[0], s)
			c.guardSendArg(n.Args[0], "value", at, s)
			return at
		}
		if id, ok := n.Callee.(*ast.Ident); ok && id.Name == "cell_new" {
			if _, local := c.calleeBinding(id, s); !local {
				if len(n.Args) != 1 {
					c.errfCode(n.P, "E004", "cell_new expects 1 argument, got %d", len(n.Args))
					return ast.StructType{Name: "Cell"}
				}
				if c.writesTypeArgs(n, id.Name, 1) {
					elem := n.TypeArgs[0]
					c.constructorArg(n, id.Name, elem, s)
					c.cellElemError(n.Args[0].Pos(), elem)
					return ast.StructType{Name: "Cell", Args: []ast.Type{elem}}
				}
				var want ast.Type
				if ct, ok := callExpected.(ast.StructType); ok && ct.Name == "Cell" && len(ct.Args) == 1 {
					want = ct.Args[0]
				}
				c.setElemHintFor(n.Args[0], want)
				c.expectedType = want
				at := c.checkExpr(n.Args[0], s)
				c.expectedType = nil
				c.elemHint = nil
				if want != nil {
					c.settleNumeric(n.Args[0], want)
					at = c.postSettleType(n.Args[0], at)
					c.stampStructTypeArgs(n.Args[0], want)
					c.refineCallTypeArgsFromDest(n.Args[0], want)
					if at != nil && c.assignable(want, at) {
						at = want
					}
				}
				at = c.postSettleType(n.Args[0], at)
				if at == nil {
					return ast.StructType{Name: "Cell"}
				}
				c.cellElemError(n.Args[0].Pos(), at)
				n.TypeArgs = []ast.Type{at}
				return ast.StructType{Name: "Cell", Args: []ast.Type{at}}
			}
		}
		if fa, ok := n.Callee.(*ast.FieldAccess); ok {
			if tid, ok := fa.Target.(*ast.Ident); ok {
				onSelf := false
				if recv := c.selfReceiver(); tid.Name == "Self" && recv != "" {
					tid.Name = recv
					onSelf = true
				}
				if _, shadowed := c.identValueBinding(tid.Name, s); !shadowed {
					if c.typeParamDecl(tid.Name) != nil {
						tm, boundTrait, found := c.resolveTraitMethodForParam(tid.Name, fa.Field)
						if n.AssocConst && !(found && tm.Assoc) {
							c.errfCode(n.P, "E043", "%s has no associated constant %q", demangle(tid.Name), fa.Field)
							return nil
						}
						if owners := c.paramMethodOwners(tid.Name, fa.Field); found && tm.Assoc && len(owners) > 1 {
							c.errfCode(n.P, "E074", "ambiguous associated function %q on type parameter %s: provided by %s", fa.Field, tid.Name, traitList(owners))
							for _, arg := range n.Args {
								c.checkExpr(arg, s)
							}
							return nil
						}
						if found && tm.Assoc {
							if !c.assocConstReadOK(n, tid.Name, fa.Field, tm.Const) {
								return nil
							}
							tp := ast.ParamType{Name: tid.Name}
							if len(n.Args) != len(tm.Params) {
								c.errfCode(n.P, "E004", "%s", arityMsg(fmt.Sprintf("associated function %q", fa.Field), len(tm.Params), len(n.Args), "argument"))
								return ast.SubstSelf(tm.Result, tp)
							}
							n.Method = &ast.MethodCallSite{Field: fa.Field, FieldPos: fa.FieldPos, Receiver: tp, OwnerTrait: boundTrait, Assoc: true}
							return c.checkBoundTraitCall(n, tm, tm.Params, tp, callExpected, s)
						}
						c.errTypeParamAssoc(tid, fa.Field)
						for _, arg := range n.Args {
							c.checkExpr(arg, s)
						}
						return nil
					}
					if n.Method != nil && n.Method.Assoc {
						if d, isDyn := n.Method.Receiver.(ast.DynTraitType); isDyn {
							if n.AssocConst {
								c.errfCode(n.P, "E043", "%s has no associated constant %q", demangle(d.String()), fa.Field)
							} else {
								c.errfCode(tid.P, "E021", "the type argument `%s` has no associated functions: a `dyn` value has only methods, so use a concrete type as the type argument", demangle(d.String()))
							}
							return nil
						}
					}
					_, isStruct := c.info.Structs[tid.Name]
					_, isEnum := c.info.Enums[tid.Name]
					isPrim := ast.IsPrimitiveTypeName(tid.Name)
					structural := onSelf || n.Method != nil && n.Method.Assoc && ast.Structural(n.Method.Receiver)
					if isStruct || isEnum || isPrim || structural {
						var prefer []string
						if n.Method != nil && n.Method.Assoc && n.Method.OwnerTrait != "" {
							prefer = []string{n.Method.OwnerTrait}
						}
						if prefer == nil && c.current != nil && c.current.TraitDefault != "" && tid.Name == c.current.MethodRecv {
							prefer = []string{c.current.TraitDefault}
						}
						owner := tid.Name
						if owner == "str" {
							owner = "string"
						}
						if owner == "()" {
							owner = ast.TupleNamespace(0)
						}
						if len(n.Args) == 1 && len(c.info.MethodOwners[owner+"."+fa.Field]) > 1 {
							if impl, found := c.info.implForArgument(owner, fa.Field, c.checkExpr(n.Args[0], s)); found {
								// A bound names the trait, and the argument selects
								// among the impls of that trait.
								if base, _, _ := strings.Cut(impl, "$"); prefer == nil || prefer[0] == base {
									prefer = []string{impl}
								}
							}
						}
						if mangled, _, tied, ok := c.info.ResolveMethodFrom(c.currentModule(), owner, fa.Field, prefer); ok {
							if len(tied) > 0 {
								c.errAmbiguousMethod(fa.FieldPos, tid.Name, fa.Field, c.info.methodCands(owner, fa.Field, tied))
							}
							if strings.HasPrefix(mangled, "__assoc_") {
								if !c.assocConstReadOK(n, tid.Name, fa.Field, c.info.AssocConsts[mangled]) {
									return nil
								}
								n.Callee = &ast.Ident{P: fa.P, Name: mangled}
								if n.SourceCallee == "" {
									n.SourceCallee = fa.Field
								}
								if onSelf && len(n.TypeArgs) == 0 {
									n.TypeArgs = c.selfTypeArgs(mangled)
								}
							} else {
								c.errfCode(n.P, "E043", "%s.%s is a method; call it on a value (`v.%s(...)`), not on the type — only associated functions (no receiver) use `%s.%s(...)`",
									demangle(tid.Name), fa.Field, fa.Field, demangle(tid.Name), fa.Field)
								return nil
							}
						} else if n.AssocConst {
							c.errfCode(n.P, "E043", "%s has no associated constant %q", demangle(tid.Name), fa.Field)
							return nil
						} else if !isEnum && !c.namesDeclaredValue(tid.Name) {
							shown := demangle(tid.Name)
							if !isStruct && !isPrim {
								shown = "Self"
							}
							c.errNoAssocFunc(shown, fa)
							for _, arg := range n.Args {
								c.checkExpr(arg, s)
							}
							return nil
						}
					}
				}
			}
		}
		if fa, ok := n.Callee.(*ast.FieldAccess); ok {
			if tid, ok := fa.Target.(*ast.Ident); ok {
				if _, shadowed := c.identValueBinding(tid.Name, s); !shadowed && c.info.Enums[tid.Name] != nil {
					n.Callee = &ast.Ident{P: fa.P, Name: fa.Field, EnumName: tid.Name}
				}
			}
		}
		if id, ok := n.Callee.(*ast.Ident); ok {
			if id.EnumName == "" && id.VariantModule != "" {
				en, ok := c.moduleVariantEnum(id.P, id.Name, id.VariantModule, "(...)", callExpected)
				if !ok {
					for _, a := range n.Args {
						c.checkExpr(a, s)
					}
					return nil
				}
				id.EnumName = en
			}
			vr, vrOk, vrMulti := c.resolveVariant(id.Name, id.EnumName)
			nameTaken := c.isUserFuncOrLocal(id.Name, s)
			qualified := id.EnumName != ""
			// The destination type comes before the enum of the module.
			if id.EnumName == "" && !nameTaken && (vrMulti || len(c.visibleVariants(id.Name)) > 1) {
				if en := c.expectedEnumName(callExpected); en != "" {
					if vr2, ok2, _ := c.resolveVariant(id.Name, en); ok2 {
						vr, vrOk, vrMulti = vr2, true, false
						id.EnumName = en
					}
				}
			}
			isVar := vrOk && (id.EnumName != "" || !nameTaken)
			if !isVar && vrMulti && id.EnumName == "" && !c.isUserFuncOrLocal(id.Name, s) {
				c.errfCode(n.P, "E036", "variant %q is declared in multiple enums (%s) — qualify the reference, e.g. %s",
					id.Name, c.variantEnumList(id.Name), c.variantQualifierHint(id.Name, "(...)"))
				return nil
			}
			if isVar {
				if len(vr.payloads) == 0 && !qualified {
					c.errfCode(n.P, "E038", "calling non-function value of type %s", ast.EnumType{Name: vr.enumName})
					return nil
				}
				if len(n.Args) != len(vr.payloads) {
					c.errfCode(n.P, "E036", "%s", arityMsg("variant "+id.Name, len(vr.payloads), len(n.Args), "argument"))
				}
				id.EnumName = vr.enumName
				ed := c.info.Enums[vr.enumName]
				written := ed != nil && c.writesTypeArgs(n, "variant "+id.Name, len(ed.TypeParams))
				if written {
					// The written type arguments take the place of the destination.
					callExpected = ast.EnumType{Name: vr.enumName, Args: n.TypeArgs}
				}
				sub := map[string]ast.Type{}
				for i, a := range n.Args {
					if i >= len(vr.payloads) {
						break
					}
					if !containsParamType(vr.payloads[i]) {
						c.settleNumeric(a, vr.payloads[i])
					}
				}
				var destSub map[string]ast.Type
				// The destination gives each type argument of a declared enum that it settles.
				seeded, writtenParams := map[string]bool{}, map[string]bool{}
				if ed != nil {
					if da := destEnumArgs(callExpected, vr.enumName, len(ed.TypeParams)); da != nil {
						destSub = make(map[string]ast.Type, len(da))
						for i, p := range ed.TypeParams {
							destSub[p] = da[i]
							if written {
								writtenParams[p] = true
							}
							if written || !builtinEnumDecl(ed) && !unboundEnumArg(da[i]) && !containsParamType(da[i]) && !holdsPolymorphicNumeric(da[i]) {
								sub[p] = da[i]
								seeded[p] = true
							}
						}
					}
				}
				// blocked holds each type parameter that the destination or a payload
				// other than a bare T of an owned string settled. Only an unblocked one
				// can join to str.
				blocked := maps.Clone(seeded)
				var tps []string
				if ed != nil {
					tps = ed.TypeParams
				}
				for i, a := range n.Args {
					if i < len(vr.payloads) && destSub != nil {
						c.expectedType = substituteType(vr.payloads[i], destSub)
					} else if i < len(vr.payloads) {
						if hint := substituteType(vr.payloads[i], sub); !containsParamType(hint) || c.expectedEnumName(hint) != "" {
							c.expectedType = hint
						}
					}
					if c.expectedType != nil && !containsParamType(c.expectedType) {
						c.stampLambdaAt(a, c.expectedType, nil, nil)
					}
					at := c.checkExpr(a, s)
					c.expectedType = nil
					if i < len(vr.payloads) {
						if hint := substituteType(vr.payloads[i], sub); !containsParamType(hint) {
							c.settleNumeric(a, hint)
						}
						at = c.postSettleType(a, at)
					}
					if i >= len(vr.payloads) || at == nil {
						continue
					}
					c.requireValue(a, at)
					dynPayloadOK := false
					if dt, ok := substituteType(vr.payloads[i], sub).(ast.DynTraitType); ok {
						if _, srcDyn := at.(ast.DynTraitType); !srcDyn && c.assignable(dt, at) {
							if tn, ok2 := receiverNamespace(at); ok2 {
								dynPayloadOK = true
								c.recordDynCoercion(a, dt, tn, at)
							}
						}
					}
					c.seededParams, c.writtenParams = seeded, writtenParams
					fits := c.unifyType(vr.payloads[i], at, sub)
					c.seededParams, c.writtenParams = nil, nil
					fits = fits || dynPayloadOK ||
						c.joinStringParamToStr(vr.payloads[i], at, sub, tps, blocked) ||
						c.valueTakesBoundType(a, vr.payloads[i], &at, sub)
					blockSettledParams(vr.payloads[i], at, tps, blocked)
					if !fits {
						if c.refusedPayloads == nil {
							c.refusedPayloads = map[ast.Expr]bool{}
						}
						c.refusedPayloads[a] = true
						if fields := c.variantLitFields[n]; i < len(fields) {
							c.errfCode(a.Pos(), "E036", "variant %s field %q type %s, expected %s",
								id.Name, fields[i], at, substituteType(vr.payloads[i], sub))
						} else {
							c.errfCode(a.Pos(), "E036", "variant %s payload %d type %s, expected %s",
								id.Name, i, at, substituteType(vr.payloads[i], sub))
						}
					}
				}
				resolvedPayloads := make([]ast.Type, len(vr.payloads))
				for i := range vr.payloads {
					resolvedPayloads[i] = substituteType(vr.payloads[i], sub)
				}
				for i, a := range n.Args {
					if i < len(resolvedPayloads) && !containsParamType(resolvedPayloads[i]) {
						c.settleNumeric(a, resolvedPayloads[i])
					}
				}
				n.IsVariantCall = true
				if ed != nil && len(ed.TypeParams) > 0 {
					args := make([]ast.Type, len(ed.TypeParams))
					complete := true
					destArgs := destEnumArgs(callExpected, vr.enumName, len(ed.TypeParams))
					numericConflict := false
					for i, p := range ed.TypeParams {
						pinned, ok := sub[p]
						if !ok || destArgs == nil {
							continue
						}
						if ast.LosslessWiden(pinned, destArgs[i]) {
							numericConflict = true
							destArgs = nil
						}
					}
					for i, p := range ed.TypeParams {
						if v, ok := sub[p]; ok {
							args[i] = v
							continue
						}
						if destArgs != nil {
							if _, isParam := destArgs[i].(ast.ParamType); !isParam {
								args[i] = destArgs[i]
								sub[p] = destArgs[i]
								continue
							}
						}
						complete = false
						args[i] = ast.UnboundType{}
					}
					if !complete {
						if len(sub) > 0 && !numericConflict {
							result := ast.EnumType{Name: vr.enumName, Args: args}
							c.recordEnumConstruction(n, vr, result, resolvedPayloads, callExpected)
							return result
						}
						c.recordEnumConstruction(n, vr, ast.EnumType{Name: vr.enumName}, resolvedPayloads, callExpected)
						return ast.EnumType{Name: vr.enumName}
					}
					c.recordEnumConstruction(n, vr, ast.EnumType{Name: vr.enumName, Args: args}, resolvedPayloads, callExpected)
					return ast.EnumType{Name: vr.enumName, Args: args}
				}
				c.recordEnumConstruction(n, vr, ast.EnumType{Name: vr.enumName}, resolvedPayloads, callExpected)
				return ast.EnumType{Name: vr.enumName}
			}
		}
		var recvFA *ast.FieldAccess
		var recvType ast.Type
		var recvIsArg0 bool
		var openRecv *litLocal
		openPartsRecv := false
		if fa, ok := n.Callee.(*ast.FieldAccess); ok {
			c.settleOpenMapByCall(n, fa, s)
			c.settleOpenArrayByCall(n, fa, callExpected, s)
			c.settleOpenCallByMethod(n, fa, s)
			recvHint := c.settleLitArrayByCall(n, fa, callExpected, s)
			if recvHint != nil {
				c.setElemHintFor(fa.Target, recvHint)
				c.expectedType = recvHint
			} else if want := c.stepChainHint(n, fa, callExpected, s); want != nil {
				c.expectedType = want
			} else if want := c.receiverExpected(n, fa, callExpected, s); want != nil {
				c.expectedType = want
			}
			tt := c.receiverType(fa.Target, s)
			c.expectedType = nil
			if recvHint != nil {
				c.expectedType = nil
				c.elemHint = nil
				c.settleNumeric(fa.Target, recvHint)
				tt = c.postSettleType(fa.Target, tt)
			} else if want := c.stepReceiverType(n, fa, tt, callExpected, s); want != nil {
				c.settleNumeric(fa.Target, want)
				tt = c.postSettleType(fa.Target, tt)
			}
			if nt, ok := tt.(ast.NumberType); ok && nt.Polymorphic {
				if def := c.polymorphicIntDefault(fa.Target); def.Width == 64 {
					c.settleInt(fa.Target, def)
					tt = c.postSettleType(fa.Target, def)
				}
			}
			recvFA, recvType = fa, tt
			if tt == nil {
				return nil
			}
			if c.interpolated[n] && !isStringLike(tt) && !c.typeImplementsDisplay(tt) {
				c.errfCode(fa.Target.Pos(), "E038", "an interpolated value of type %s does not implement `Display` — %s", tt, displayHint(tt))
				return ast.StringType{}
			}
			if len(n.Args) == 0 && c.keepsOpenArray(tt, fa.Target) {
				// An argument can give the element type.
				c.errOpenArray(litStepRoot(fa.Target).Pos())
				return nil
			}
			if at, ok := tt.(ast.ArrayType); ok && (at.Elem == nil || litArrayStepArg(n, fa) < 0 && holdsOpenArray(tt) && openArrayLit(fa.Target)) {
				for _, arg := range n.Args {
					c.checkExpr(arg, s)
				}
				if litArrayStepArg(n, fa) >= 0 {
					return tt
				}
				if !readsLocal(litStepRoot(fa.Target)) {
					c.errOpenArray(litStepRoot(fa.Target).Pos())
				}
				return nil
			}
			vlanes, isVec := c.genericVec(tt)
			if pt, ok := tt.(ast.ParamType); ok || isVec {
				var tm ast.TraitMethod
				var boundTrait string
				var found bool
				name := pt.Name
				if isVec {
					name = tt.String()
					tm, boundTrait, found = c.resolveTraitMethodForVec(vlanes, tt, fa.Field)
				} else {
					tm, boundTrait, found = c.resolveTraitMethodForParam(pt.Name, fa.Field)
				}
				if isVec && len(vlanes) == 0 {
					return nil
				}
				if !found && isVec {
					c.errfCode(n.P, "E021", "no method %q on %s: no trait that every lane type it can be implements provides it", fa.Field, name)
					return nil
				}
				if !found {
					c.errfCode(n.P, "E021",
						"no method %q on type parameter %s; add a trait bound such as [%s: SomeTrait] that provides it",
						fa.Field, pt.Name, pt.Name)
					return nil
				}
				if !isVec {
					if owners := c.paramMethodOwners(pt.Name, fa.Field); len(owners) > 1 {
						c.errfCode(n.P, "E074", "ambiguous method %q on type parameter %s: provided by %s", fa.Field, pt.Name, traitList(owners))
						return nil
					}
				}
				if tm.Assoc {
					c.errfCode(n.P, "E021",
						"%q is an associated function of trait %s, not a method; call it as %s.%s(...)",
						fa.Field, boundTrait, name, fa.Field)
					return nil
				}
				wantParams := tm.Params[1:]
				if len(n.Args) != len(wantParams) {
					c.errfCode(n.P, "E004", "%s", arityMsg(fmt.Sprintf("method %q", fa.Field), len(wantParams), len(n.Args), "argument"))
					return ast.SubstSelf(tm.Result, tt)
				}
				n.Method = &ast.MethodCallSite{Field: fa.Field, FieldPos: fa.FieldPos, Receiver: tt, OwnerTrait: boundTrait}
				c.checkUnsafeTraitCall(n, fa.Field, tm.Unsafe)
				return c.checkBoundTraitCall(n, tm, wantParams, tt, callExpected, s)
			}
			if dt, ok := tt.(ast.DynTraitType); ok {
				return c.checkDynMethodCall(n, fa, dt, s)
			}
			// The width of a number receiver decides which method it has.
			if isPolymorphicNumeric(tt) {
				if w := c.widenGenericValue(fa.Target, tt); w != nil {
					tt = w
				}
			}
			var typeName string
			switch t := tt.(type) {
			case ast.StructType:
				typeName = t.Name
			case ast.EnumType:
				typeName = t.Name
			case ast.ArrayType:
				_ = t
				typeName = "Array"
			case ast.SliceType:
				_ = t
				typeName = "slice"
			case ast.TupleType:
				typeName = ast.TupleNamespace(len(t.Elems))
			default:
				if n, ok := methodTypeName(tt); ok {
					typeName = n
				}
			}
			if typeName != "" {
				var prefer []string
				if n.Method != nil && n.Method.OwnerTrait != "" {
					prefer = []string{n.Method.OwnerTrait}
				}
				if prefer == nil && c.current != nil && c.current.TraitDefault != "" && typeName == c.current.MethodRecv {
					prefer = []string{c.current.TraitDefault}
				}
				if takers := c.implsThatTake(typeName, fa.Field, n.Args, s); len(takers) == 1 {
					if base, _, _ := strings.Cut(takers[0], "$"); prefer == nil || prefer[0] == base {
						prefer = []string{takers[0]}
					}
				} else if len(takers) > 1 {
					c.errAmbiguousMethod(fa.FieldPos, typeName, fa.Field, c.info.methodCands(typeName, fa.Field, takers))
				}
				if mangled, ownerTrait, tied, ok := c.resolveMethodFrom(typeName, fa.Field, prefer); ok && !c.callsFuncField(typeName, fa.Field, mangled) && (c.methodVisibleHere(mangled) || c.methodImplementsTrait(typeName, fa.Field)) {
					if strings.HasPrefix(mangled, "__assoc_") {
						c.errAssocOnValue(fa.P, typeName, fa.Field)
						for _, arg := range n.Args {
							c.checkExpr(arg, s)
						}
						return nil
					}
					if len(tied) > 0 {
						c.errAmbiguousMethod(fa.FieldPos, typeName, fa.Field, tied)
					}
					if fa.Field == "drop" && c.hasDropImpl(typeName) {
						c.errfCode(fa.FieldPos, "E073",
							"`drop` is a finalizer, not a method to call: the runtime runs %s's `drop` when the value's last reference goes away, so calling it here runs the body a second time on a value that will still be finalized", typeName)
					}
					if holdsPolymorphicNumeric(tt) && c.receiverWidensFirst(mangled, callExpected) {
						if w := c.widenGenericValue(fa.Target, tt); w != nil {
							tt, recvType = w, w
						}
					}
					if w := c.wideReceiver(tt, fa.Target); w != nil {
						step := litArrayStepArg(n, fa) >= 0
						if sig := c.info.FuncSigs[mangled]; !step && sig != nil && containsParamType(sig.Result) {
							c.wideRecvs = append(c.wideRecvs, wideRecv{fa.Target, tt, w})
						} else if !step || callExpected == nil {
							c.settleNumeric(fa.Target, w)
							tt = w
						}
					}
					step := litArrayStepArg(n, fa) >= 0
					n.Method = &ast.MethodCallSite{
						Field:      fa.Field,
						FieldPos:   fa.FieldPos,
						Receiver:   tt,
						OwnerTrait: ownerTrait,
					}
					mangled = c.instForReceiver(typeName, fa.Field, ownerTrait, mangled, tt)
					n.Callee = &ast.Ident{P: fa.P, Name: mangled}
					n.Args = append([]ast.Expr{fa.Target}, n.Args...)
					recvIsArg0 = true
					c.noteLitFuncArgs(n, s)
					openRecv = c.deferLitReceiver(n, fa.Target, tt, prefer)
					// The arguments of a receiver with an open part, such as
					// `Box { v: None }`, bind its type parameters. A cell and a
					// map keep the type that they have.
					openParts := c.info.GenericFuncs[mangled] != nil && c.holdsOpenEnum(tt)
					openPartsRecv = openParts
					if st, ok := tt.(ast.StructType); ok && len(st.Args) > 0 && !openParts && !receiverNestsArgs(c.info.GenericFuncs[mangled]) {
						writtenTypeArgs = takeWrittenTypeArgs(n, writtenTypeArgs)
						n.TypeArgs, recvTypeArgs = st.Args, true
						c.followLitReceiver(n, fa.Target, tt, s)
					}
					if et, ok := tt.(ast.EnumType); ok && len(et.Args) > 0 && !openParts && c.info.GenericFuncs[mangled] != nil && !receiverNestsArgs(c.info.GenericFuncs[mangled]) {
						writtenTypeArgs = takeWrittenTypeArgs(n, writtenTypeArgs)
						n.TypeArgs, recvTypeArgs = et.Args, true
						c.followLitReceiver(n, fa.Target, tt, s)
					}
					nested := c.nestedListReceiver(mangled)
					if at, ok := tt.(ast.ArrayType); ok && !nested {
						writtenTypeArgs = takeWrittenTypeArgs(n, writtenTypeArgs)
						n.TypeArgs, recvTypeArgs = []ast.Type{at.Elem}, true
						if !step {
							c.followLitReceiver(n, fa.Target, tt, s)
						} else {
							if _, known := c.litArraySteps[n]; !known {
								c.followStepReceiver(n, fa.Target, at)
							}
							c.promoteIntLiterals(n.Args[len(n.Args)-1], at.Elem)
						}
					}
					if sl, ok := tt.(ast.SliceType); ok && !nested {
						writtenTypeArgs = takeWrittenTypeArgs(n, writtenTypeArgs)
						n.TypeArgs, recvTypeArgs = []ast.Type{sl.Elem}, true
					}
				} else if builtin, ok := builtinScalarMethod(typeName, fa.Field); ok {
					n.Method = &ast.MethodCallSite{Field: fa.Field, FieldPos: fa.FieldPos, Receiver: tt}
					n.Callee = &ast.Ident{P: fa.P, Name: builtin}
					n.Args = append([]ast.Expr{fa.Target}, n.Args...)
					recvIsArg0 = true
					openRecv = c.deferLitReceiver(n, fa.Target, tt, prefer)
				}
			}
		}
		var callee ast.Type
		if fa, ok := n.Callee.(*ast.FieldAccess); ok && fa == recvFA {
			callee = c.fieldAccessType(fa, s, recvType)
		} else if id, ok := n.Callee.(*ast.Ident); ok && c.calleeIsGenericFunc(id, s) {
			callee = c.info.FuncSigs[id.Name]
		} else {
			prevCallee := c.callee
			c.callee = n.Callee
			callee = c.checkExpr(n.Callee, s)
			c.callee = prevCallee
			if inner, ok := n.Callee.(*ast.Call); ok {
				if widened := c.widenGenericCallByLiterals(inner); widened != nil {
					callee = widened
				}
			}
		}
		ft, ok := callee.(*ast.FuncType)
		if !ok {
			if callee != nil {
				c.errfCode(n.P, "E038", "calling non-function value of type %s", callee)
			}
			return nil
		}
		if c.typeLimitMessage(ft) != "" {
			c.markOverLimit(n)
			return nil
		}
		c.checkUnsafeCallee(n, s)
		intrinsic := IntrinsicNone
		if id, direct := n.Callee.(*ast.Ident); direct {
			if _, local := c.calleeBinding(id, s); !local {
				intrinsic = c.intrinsicSigs[ft]
			} else {
				if c.info.LocalCallees == nil {
					c.info.LocalCallees = map[*ast.Call]bool{}
				}
				c.info.LocalCallees[n] = true
			}
		}
		methodSubResult := ft.Result
		declaredFt := ft
		if id, ok := n.Callee.(*ast.Ident); ok && len(n.TypeArgs) > 0 &&
			strings.HasPrefix(id.Name, "__method_") && !c.receiverArgsCapture(id.Name, n.TypeArgs) {
			typeName := ""
			if fn := c.info.GenericFuncs[id.Name]; fn != nil && fn.MethodRecv != "" {
				typeName = fn.MethodRecv
			} else if idx := strings.Index(id.Name[len("__method_"):], "_"); idx > 0 {
				typeName = id.Name[len("__method_"):][:idx]
			}
			if typeName != "" {
				var typeParams []string
				if sd := c.info.Structs[typeName]; sd != nil {
					typeParams = sd.TypeParams
				} else if ed := c.info.Enums[typeName]; ed != nil {
					typeParams = ed.TypeParams
				} else if typeName == "Array" {
					typeParams = []string{"T"}
				} else if typeName == "slice" {
					typeParams = []string{"T"}
				}
				if len(typeParams) == len(n.TypeArgs) {
					sub := make(map[string]ast.Type, len(typeParams))
					for i, tp := range typeParams {
						if c.receiverDeclares(id.Name, tp) {
							sub[tp] = n.TypeArgs[i]
						}
					}
					substitutedParams := make([]ast.Type, len(ft.Params))
					for i, p := range ft.Params {
						substitutedParams[i] = substituteType(p, sub)
					}
					ft = &ast.FuncType{
						Params:   substitutedParams,
						ParamOwn: ft.ParamOwn, ResultOwn: ft.ResultOwn,
						Result: substituteType(ft.Result, sub),
					}
					methodSubResult = ft.Result
				}
			}
		}
		_ = methodSubResult
		if len(n.Args) != len(ft.Params) {
			subject, want, got := "this function", len(ft.Params), len(n.Args)
			if recvIsArg0 && n.Method != nil {
				subject, want, got = fmt.Sprintf("method %q", n.Method.Field), want-1, got-1
			} else if id, ok := n.Callee.(*ast.Ident); ok && strings.HasPrefix(id.Name, "__assoc_") && n.SourceCallee != "" {
				subject = fmt.Sprintf("associated function %q", n.SourceCallee)
			} else if n.SourceCallee != "" {
				subject = fmt.Sprintf("function %q", n.SourceCallee)
			} else if id, ok := n.Callee.(*ast.Ident); ok {
				subject = fmt.Sprintf("function %q", demangle(id.Name))
			}
			c.errfCode(n.P, "E004", "%s", arityMsg(subject, want, got, "argument"))
		}
		if id, ok := n.Callee.(*ast.Ident); ok {
			if _, isGen := c.info.GenericFuncs[id.Name]; isGen {
				if _, isValue := c.calleeBinding(id, s); isValue {
					c.shadowedGenericCalls[n] = true
				}
			}
		}
		var sub map[string]ast.Type
		var genericFn *ast.FuncDecl
		writtenParams := map[string]bool{}
		recvRefused := false
		// A type parameter that only a refused argument binds has its report
		// in the error of that argument.
		refusedParams := map[string]bool{}
		// A type parameter that only an open call in an argument binds has its
		// report at that call.
		openParams := map[string]bool{}
		if id, ok := n.Callee.(*ast.Ident); ok && !c.shadowedGenericCalls[n] {
			if fn, isGen := c.info.GenericFuncs[id.Name]; isGen {
				genericFn = fn
				sub = make(map[string]ast.Type, len(fn.TypeParams))
				if len(n.TypeArgs) > 0 {
					recvArgs, written := n.TypeArgs, writtenTypeArgs
					if written == nil && n.TypeArgsWritten {
						recvArgs, written = nil, n.TypeArgs
					}
					count := len(n.TypeArgs)
					if written != nil {
						count = len(written)
					}
					tooMany := count > len(fn.TypeParams)
					tooFew := count < len(fn.TypeParams)
					if tooMany || (tooFew && n.Method == nil) {
						display, _ := callSiteName(fn)
						c.errfCode(n.P, "E040", "%s", arityMsg(display, len(fn.TypeParams), count, "type argument"))
					} else if n.Method == nil {
						c.constArgDiags(fn, written, n.P, s)
					}
					for i, ta := range recvArgs {
						if recvTypeArgs {
							if tp, ok := receiverArgParam(fn, i); ok {
								sub[tp] = ta
							}
						} else if i < len(fn.TypeParams) && c.receiverDeclares(id.Name, fn.TypeParams[i]) {
							sub[fn.TypeParams[i]] = ta
						}
					}
					offset := 0
					if n.Method != nil && len(written) < len(fn.TypeParams) {
						offset = len(fn.TypeParams) - len(written)
					}
					for i, ta := range written {
						if offset+i >= len(fn.TypeParams) {
							continue
						}
						if _, isInt := ta.(ast.ConstArg); isInt && !slices.Contains(fn.ConstParams, fn.TypeParams[offset+i]) {
							continue
						}
						sub[fn.TypeParams[offset+i]] = ta
						writtenParams[fn.TypeParams[offset+i]] = true
					}
				}
			} else {
				c.noTypeParams(n, calleeLabel(n, id))
			}
		}
		var calleeOwnFlags []bool
		calleeIsValue := false
		calleeName := ""
		if cid, ok := n.Callee.(*ast.Ident); ok {
			calleeName = cid.Name
			if _, isValue := c.calleeBinding(cid, s); isValue {
				calleeIsValue = true
			} else {
				calleeOwnFlags = c.info.OwnFuncs[cid.Name]
			}
		}
		if len(calleeOwnFlags) == 0 && ft != nil {
			calleeOwnFlags = ft.ParamOwn
		}
		type deferredEmptyArg struct {
			i        int
			expected ast.Type
			own      bool
		}
		var deferredArgs []deferredEmptyArg
		var heldArgs []heldArg
		type failedArrayArg struct{ expected, got ast.Type }
		var failedArrays []failedArrayArg
		// The expected type of the call binds type parameters for the
		// expected types of the arguments only. The arguments bind sub.
		hintSub := sub
		destSub := map[string]ast.Type{}
		if genericFn != nil && callExpected != nil {
			fromResult := map[string]ast.Type{}
			c.unifyType(ft.Result, callExpected, fromResult)
			c.unifyType(declaredFt.Result, callExpected, destSub)
			hintSub = maps.Clone(sub)
			for tp, bound := range fromResult {
				if _, ok := hintSub[tp]; !ok {
					hintSub[tp] = bound
				}
			}
		}
		if !calleeIsValue {
			c.markSendLambdas(n.Args, calleeName)
		}
		argTypes := make([]ast.Type, len(n.Args))
		var placeSub map[string]ast.Type
		for i := range n.Args {
			// An earlier argument binds what the expected type of the call leaves open.
			for tp, bound := range sub {
				if _, ok := hintSub[tp]; !ok {
					hintSub[tp] = bound
				}
			}
			if i == 0 || recvIsArg0 && i == 1 {
				placeSub = maps.Clone(sub)
			}
			if i < len(ft.Params) {
				c.stampLambdaAt(n.Args[i], ft.Params[i], genericFn, placeSub)
				hp := c.argHint(ft.Params[i], genericFn, sub)
				if !containsParamType(hp) && !c.holdsOpenEnum(hp) {
					c.setElemHintFor(n.Args[i], hp)
				} else {
					c.elemHint = nil
				}
			}
			at := recvType
			// A literal argument that cannot take the type that the destination
			// gives it keeps its literal type, and the destination refuses the call.
			// So does one beside a typed argument that cannot take it.
			argSub := hintSub
			if i < len(ft.Params) && (c.literalRefuses(n.Args[i], c.argHint(ft.Params[i], genericFn, hintSub), s) ||
				genericFn != nil && c.typedArgRefuses(n.Args, ft.Params, i, hintSub, s)) {
				argSub = sub
			}
			if !(recvIsArg0 && i == 0) {
				if i < len(ft.Params) {
					pt := c.argHint(ft.Params[i], genericFn, argSub)
					call, isCall := n.Args[i].(*ast.Call)
					_, isParam := pt.(ast.ParamType)
					if isCall && isInteger(pt) {
						if c.intArgCalls == nil {
							c.intArgCalls = map[*ast.Call]bool{}
						}
						c.intArgCalls[call] = true
					}
					if isCall && !containsParamType(pt) && c.mayLeaveTypeParamOpen(call, s) {
						// A typed parameter binds the open type parameters of a call argument (#20332).
						c.expectedType = pt
					} else if !isCall && c.closedHere(pt) && c.givesOpenCall(n.Args[i], s) {
						// It also binds those of a call that a value block argument gives.
						c.expectedType = pt
					} else if isCall && isParam && c.mayStayOpen(n) && c.leavesTypeParamOpen(call, s) {
						// An open call takes the hint of a bare type parameter of a call that can stay open. A use of the local settles the two calls.
						c.expectedType = pt
					} else if _, isEnum := pt.(ast.EnumType); isEnum {
						c.expectedType = pt
					} else if tuple, isTuple := pt.(ast.TupleType); isTuple {
						c.expectedType = pt
						if containsParamType(pt) {
							c.expectedType = c.openPartsHint(n.Args[i], tuple, s)
						}
					} else if st, isStruct := pt.(ast.StructType); isStruct && len(st.Args) > 0 {
						c.expectedType = pt
					} else if isArrayOrView(pt) {
						// An array argument gives the parts that an earlier argument leaves open.
						if (litArrayRooted(n.Args[i]) || c.litStepOnLocal(n.Args[i], s)) && !c.holdsOpenEnum(pt) {
							c.expectedType = pt
						}
						// A typed parameter gives its type to the branches and to a generic call, as a typed let does.
						if (givesBranches(n.Args[i]) || isCall && c.bareGenericCall(call)) && !containsParamType(ft.Params[i]) {
							c.expectedType = pt
						}
						// A typed parameter settles the open locals in the array
						// with the literals beside them, as a typed let does.
						if openRecv == nil && !containsParamType(ft.Params[i]) {
							c.markLetJoins(n.Args[i])
						}
					} else if readsStep(n.Args[i]) {
						c.expectedType = pt
					} else if _, isFn := pt.(*ast.FuncType); isFn {
						if _, isName := n.Args[i].(*ast.Ident); isName {
							// A function value binds its result. The
							// expected type of the call does not.
							c.expectedType = c.argHint(ft.Params[i], genericFn, sub)
						}
					}
				}
				openArg := genericFn != nil && i < len(ft.Params) && containsParamType(c.argHint(ft.Params[i], genericFn, argSub))
				argCall, holds := n.Args[i].(*ast.Call)
				holds = holds && openArg && c.leavesTypeParamOpen(argCall, s)
				if holds {
					if c.argCalls == nil {
						c.argCalls = map[*ast.Call]*openCall{}
					}
					c.argCalls[argCall] = nil
				}
				if openArg {
					c.openArgDepth++
				}
				// The arguments, not the destination, give the label of a bad element.
				if al, isArr := n.Args[i].(*ast.ArrayLit); isArr && genericFn != nil && i < len(ft.Params) && containsParamType(c.argHint(ft.Params[i], genericFn, sub)) {
					c.openArrayArg = al
					defer c.reportHeldElemErrs(al, ft.Params[i], &sub, c.argHint(ft.Params[i], genericFn, argSub))
				}
				if sl, isLit := n.Args[i].(*ast.StructLit); isLit && openArg && i < len(ft.Params) {
					if _, bare := ft.Params[i].(ast.ParamType); bare {
						c.openArgLit = sl
					}
				}
				fh := c.funcHint(declaredFt, i, genericFn, c.integerBindings(n.Args[:i], declaredFt, hintSub, sub, destSub), destSub)
				c.giveLambdaResult(n.Args[i], fh, c.lambdaPlace(declaredFt, i, genericFn, c.integerBindings(n.Args[:i], declaredFt, sub, sub, destSub), destSub), onlyParamNames(declaredFt, i), s)
				at = c.checkExpr(n.Args[i], s)
				c.settleLitFuncFloat(n.Args[i], fh)
				c.openArrayArg, c.openArgLit = nil, nil
				if openArg {
					c.openArgDepth--
				}
				c.expectedType = nil
				if holds {
					oc := c.argCalls[argCall]
					delete(c.argCalls, argCall)
					if oc != nil {
						// The call settles when this call binds its parameter.
						heldArgs = append(heldArgs, heldArg{i: i, oc: oc})
						argTypes[i] = at
						continue
					}
				}
			} else if genericFn != nil && receiverNestsArgs(genericFn) {
				if hp := c.argHint(ft.Params[0], genericFn, hintSub); !containsParamType(hp) {
					c.settleNumeric(n.Args[0], hp)
					at = c.postSettleType(n.Args[0], at)
				}
			}
			c.elemHint = nil
			if recvTypeArgs && recvIsArg0 && i > 0 && at != nil {
				c.defaultLitFuncWide(n.Args[i], paramAt(declaredFt, i), sub, destSub)
				c.defaultLitFuncFloat(n.Args[i], paramAt(declaredFt, i), n.Args[0], paramAt(declaredFt, 0), sub)
				if isCompositeType(at) && !c.openSteps[n] {
					// A literal that i32 does not hold decides its part of the receiver.
					if w := c.widenCompositeByLiterals(at, n.Args[i]); w != nil {
						at = w
					}
				}
				if decided := c.decideLitReceiver(n, genericFn, declaredFt, ft, i, at, callExpected, sub); decided != nil {
					ft = decided
				}
			}
			argTypes[i] = at
			if i < len(ft.Params) && at == nil && !containsParamType(ft.Params[i]) {
				// An open part that a match binds has no type. The parameter gives it one.
				c.settleOpenBinders(n.Args[i], ft.Params[i])
			}
			if i < len(ft.Params) && at != nil {
				expected := ft.Params[i]
				if sub != nil {
					expected = c.resolveProjWithSub(expected, sub)
				}
				if pt, ok := expected.(ast.ParamType); ok && sub != nil {
					if bound, isBound := sub[pt.Name]; isBound {
						switch bound.(type) {
						case ast.NumberType, ast.FloatType:
							// A binding that only literals gave does not settle an open call.
							if !(isPolymorphicNumeric(bound) && c.openGenericCall(signedOperand(n.Args[i]))) {
								c.settleNumeric(n.Args[i], bound)
								at = c.postSettleType(n.Args[i], at)
							}
						}
					}
				}
				recvWidth := openRecv != nil && (i == 0 || isPolymorphicNumeric(at))
				if recvWidth && i > 0 {
					c.litRecvCalls[n] = append(c.litRecvCalls[n], i)
				}
				// The method of a literal receiver is the method of the
				// default type.
				litRecv := (recvIsArg0 || n.Method != nil) && i == 0 && holdsPolymorphicNumeric(at)
				if !(sub != nil && containsParamType(expected)) && !recvWidth {
					if recvTypeArgs && recvIsArg0 && i > 0 {
						// A literal argument takes the float literal of its receiver.
						c.promoteIntLiterals(n.Args[i], expected)
					}
					c.litDefaulting = litRecv
					c.settleNumeric(n.Args[i], expected)
					c.litDefaulting = false
					at = c.postSettleType(n.Args[i], at)
				}
				at = c.maybeCoerceToDyn(expected, &n.Args[i], at, s)
				if sends := c.sendFuncs[calleeName]; !calleeIsValue && i < len(sends) && sends[i] {
					c.guardSendArg(n.Args[i], c.sendParamNames[calleeName][i], at, s)
				}
				if sub == nil {
					c.refineCallTypeArgsFromDest(n.Args[i], expected)
				}
				own := i < len(calleeOwnFlags) && calleeOwnFlags[i] ||
					!calleeIsValue && storesArgument(calleeName, i)
				if arr, isArr := at.(ast.ArrayType); isArr && arr.Elem == nil && sub != nil && containsParamType(expected) {
					deferredArgs = append(deferredArgs, deferredEmptyArg{i, expected, own})
					continue
				}
				if sub != nil {
					c.writtenParams = writtenParams
					hints := c.hintNames(genericFn, hintSub)
					if id, isName := n.Args[i].(*ast.Ident); isName && len(id.TypeArgs) > 0 && containsParamType(at) {
					} else if c.openEnumReceiver(n.Args[i]) && c.unifyOpenParts(expected, at, sub) {
					} else if i == 0 && genericFn.Body == nil && bareMap(at) {
						// Nothing gives a `map_new` that is not a local its key and value types.
						for _, tp := range genericFn.TypeParams {
							sub[tp] = ast.ParamType{Name: tp}
						}
					} else if al, isArr := n.Args[i].(*ast.ArrayLit); isArr && c.joinFailedArrays[al] && containsParamType(expected) {
						// Its E034 is the report, and it binds only what no other argument binds.
						failedArrays = append(failedArrays, failedArrayArg{expected, at})
					} else if c.unifyArrayArg(&n.Args[i], expected, at, sub, own) {
						// The hint binds nothing unless the call can stay open for a use, or an outer call can still bind it.
						if c.mayStayOpen(n) || c.openArgDepth == 0 {
							dropHintBindings(genericFn, hints, sub, openParams)
						}
					} else {
						want, got := sub, at
						if callExpected == nil {
							want, got = c.floatJoinedLabels(n, genericFn, i, sub, at)
						}
						recvRefused = c.errArgMismatch(n, i, recvIsArg0, substituteType(expected, want), got) || recvRefused
						for _, tp := range genericFn.TypeParams {
							if typeMentionsParam(expected, tp) {
								refusedParams[tp] = true
							}
						}
					}
					c.writtenParams = nil
					if i == 0 && (recvIsArg0 || n.Method != nil) && !c.openValue(n.Args[0], s) {
						for tp, t := range sub {
							if c.holdsBareEnum(t) {
								writtenParams[tp] = true
							}
						}
					}
				} else if recvWidth {
				} else {
					c.litDefaulting = litRecv
					ok := c.argOK(&n.Args[i], expected, at, own)
					c.litDefaulting = false
					if !ok {
						c.errArgMismatch(n, i, recvIsArg0, expected, at)
					}
				}
			}
		}
		for _, f := range failedArrays {
			bound := map[string]ast.Type{}
			c.unifyType(f.expected, f.got, bound)
			for tp, t := range bound {
				if _, ok := sub[tp]; !ok {
					sub[tp] = t
				}
			}
		}
		for i, at := range argTypes {
			if i >= len(ft.Params) || sub == nil {
				break
			}
			if want := substituteType(ft.Params[i], sub); integralAtFloat(at, want) {
				c.errArgMismatch(n, i, recvIsArg0, want, at)
			}
		}
		if genericFn != nil {
			// A method call that a first check lowered has its receiver as argument 0.
			methodRecv := recvIsArg0 || n.Method != nil
			var opened map[string]ast.Type
			if sub != nil && (!methodRecv || c.openEnumReceiver(n.Args[0])) {
				opened = c.unbindOpenVariantParams(n, ft, genericFn, sub, writtenParams, methodRecv)
				if methodRecv && len(opened) > 0 {
					// The use that gives the local its type checks this call again.
					c.passOverOpenLocal(c.litCompositeReads[n.Args[0].(*ast.Ident)])
				}
			}
			// A bare type parameter of an outer call gives no shape to a value
			// of a join. The join settles such a value.
			_, held := c.argCalls[n]
			_, joined := c.joinCalls[n]
			_, bare := callExpected.(ast.ParamType)
			if (held || joined && bare) && callExpected != nil && sub != nil {
				c.unifyOutsideHints(ft.Result, callExpected, sub)
			} else if callExpected != nil && sub != nil {
				before := maps.Clone(sub)
				c.writtenParams = writtenParams
				c.unifyType(ft.Result, callExpected, sub)
				c.writtenParams = nil
				c.keepIntegerLocalParts(genericFn, n, before, sub)
			}
			c.checkOpenedArgs(n, ft, genericFn, sub, opened, recvIsArg0)
			tpSet := make(map[string]bool, len(genericFn.TypeParams))
			for _, tp := range genericFn.TypeParams {
				tpSet[tp] = true
			}
			if sub != nil {
				for changed := true; changed; {
					changed = false
					for _, tp := range genericFn.TypeParams {
						bt, ok := sub[tp]
						if !ok {
							continue
						}
						if _, isParam := bt.(ast.ParamType); isParam {
							continue
						}
						tn, okTn := methodTypeName(bt)
						if !okTn {
							continue
						}
						for bi, traitName := range genericFn.Bounds[tp] {
							ba := genericFn.BoundArgs[tp]
							if bi >= len(ba) || len(ba[bi]) == 0 {
								continue
							}
							implArgs := c.implTraitArgsFor(traitName, tn, bt)
							if len(implArgs) != len(ba[bi]) {
								continue
							}
							for k := range ba[bi] {
								if bindBoundParam(ba[bi][k], implArgs[k], tpSet, sub) {
									changed = true
								}
							}
						}
					}
				}
			}
			c.widenBesideLitLocals(n, genericFn, sub)
			litRefused := false
			for i := range n.Args {
				if i < len(ft.Params) && containsParamType(ft.Params[i]) && !(recvIsArg0 && i == 0 && !isTuple(ft.Params[i])) {
					want := substituteType(ft.Params[i], sub)
					if !litRefused && c.errOpenArgLit(n.Args[i], want) {
						litRefused = true
					} else if !containsParamType(want) {
						c.settleNumeric(n.Args[i], want)
						// No destination, outer call or later use settles this call, so an
						// integer literal part of a composite takes the float now.
						if c.givesNoWidth(callExpected) && c.openArgDepth == 0 && !c.intArgCalls[n] && !c.mayStayOpen(n) && holdsUntypedFloat(want) {
							c.promoteIntLiterals(n.Args[i], want)
						}
					}
				}
			}
			if litRefused {
				return nil
			}
			for _, d := range deferredArgs {
				want := substituteType(d.expected, sub)
				if containsParamType(want) {
					continue
				}
				c.settleNumeric(n.Args[d.i], want)
				if !c.argOK(&n.Args[d.i], want, c.postSettleType(n.Args[d.i], ast.ArrayType{}), d.own) {
					c.errArgMismatch(n, d.i, recvIsArg0, want, ast.ArrayType{})
				}
			}
			// An open enum receiver settles at the call, so the result is not open.
			if c.mayStayOpen(n) && !recvRefused && len(refusedParams) == 0 && !(methodRecv && c.openEnumReceiver(n.Args[0])) {
				if result, open := c.openGenericResult(n, genericFn, ft, sub, opened, heldArgs); open {
					return result
				}
			}
			args := make([]ast.Type, len(genericFn.TypeParams))
			complete := true
			for i, tp := range genericFn.TypeParams {
				if v, ok := sub[tp]; ok {
					if ft, isF := v.(ast.FloatType); isF && ft.Polymorphic {
						v = ast.FloatType{Width: 64}
					}
					args[i] = v
				} else {
					complete = false
				}
			}
			if complete {
				for _, h := range heldArgs {
					argTypes[h.i] = substituteType(ft.Params[h.i], sub)
					h.oc.settle(c, argTypes[h.i])
				}
				resolveFuncValueHints(n.Args, sub)
				resolveCallHints(n.Args, sub)
				boundArgs, boundSub := c.wideLiteralTypeArgs(genericFn, n.Args, args, sub)
				c.checkTypeArgBounds(genericFn, boundArgs, boundSub, tpSet, n.P)
				if slices.ContainsFunc(args, holdsOpenCallResult) {
					// An open call local gave a type argument. The use that
					// settles the local checks the body again, and that check
					// gives the call its type arguments.
					c.openUsePassedOver = true
				} else {
					n.TypeArgs = args
				}
				if methodRecv && len(ft.Params) > 0 {
					c.fillOpenReceiver(n.Args[0], argTypes[0], substituteType(ft.Params[0], sub), s)
				}
				litFt := ft
				if c.openReceiverBesideFunc(n, genericFn, declaredFt, recvIsArg0) {
					// ft has the types of the receiver in place of the type parameters.
					litFt = declaredFt
				}
				c.followLiteralTypeArgs(n, genericFn, litFt, argTypes, recvIsArg0, sub)
				var result ast.Type
				if recvIsArg0 && len(ft.Params) > 0 && c.settleOpenEnumReceiver(n.Args[0], ft.Params[0], boundSub) {
					result = c.settleOpenReceiverCall(n, ft, genericFn.TypeParams, boundArgs)
				} else {
					result = c.resolveProj(substituteType(ft.Result, sub))
				}
				if openPartsRecv {
					// The call takes each literal part of the receiver once a use fixes it.
					c.followLitReceiver(n, n.Args[0], argTypes[0], s)
					c.followOpenReceiver(n, n.Args[0])
				}
				c.followLitArgs(n, genericFn, recvIsArg0, sub)
				c.promoteArgsOfSettledParams(n, genericFn, ft, recvIsArg0, sub)
				if c.failedArgBindsResult(n, genericFn, ft) {
					c.failures++
					return nil
				}
				return result
			}
			if !recvRefused {
				inferred := maps.Clone(sub)
				for tp := range refusedParams {
					if _, ok := inferred[tp]; !ok {
						inferred[tp] = ast.ParamType{Name: tp}
					}
				}
				if id, ok := n.Callee.(*ast.Ident); ok && recvIsArg0 && c.openEnumReceiver(n.Args[0]) {
					c.passOverOpenReceiverCall(n, id.Name, genericFn, ft, sub, inferred)
				}
				for i, arg := range n.Args {
					if i >= len(genericFn.Params) || !c.openStructLitLocal(arg) {
						continue
					}
					for _, tp := range genericFn.TypeParams {
						if _, bound := inferred[tp]; !bound && typeMentionsParam(genericFn.Params[i].Type, tp) {
							inferred[tp] = ast.ParamType{Name: tp}
						}
					}
				}
				for _, h := range heldArgs {
					h.oc.errUnbound(c)
					for _, tp := range genericFn.TypeParams {
						if _, ok := inferred[tp]; !ok && typeMentionsParam(ft.Params[h.i], tp) {
							inferred[tp] = ast.ParamType{Name: tp}
						}
					}
				}
				innerOpen := false
				for tp := range openParams {
					if _, ok := inferred[tp]; !ok {
						inferred[tp] = ast.ParamType{Name: tp}
						innerOpen = true
					}
				}
				if innerOpen {
					c.errInnermostOpenCall(n, c.typeParamsInScope())
				}
				c.errUninferredParams(n, genericFn, inferred)
			}
			return nil
		}
		if intrinsic != IntrinsicNone {
			if c.info.IntrinsicCalls == nil {
				c.info.IntrinsicCalls = make(map[*ast.Call]IntrinsicCall)
			}
			c.info.IntrinsicCalls[n] = IntrinsicCall{Kind: intrinsic, Signature: ft}
		}
		if openRecv != nil && len(ft.Params) > 0 && ast.Equal(ft.Result, ft.Params[0]) {
			return recvType
		}
		c.noteLitCall(n, ft)
		return ft.Result
	case *ast.Binary:
		// A destination settles both operands after the check. It is no hint for the left operand alone.
		c.expectedType = nil
		lt := c.checkExpr(n.Left, s)
		var rt ast.Type
		if (n.Op == "==" || n.Op == "!=") && lt != nil {
			// The left operand's type fills what the right leaves open: `o == None`.
			c.expectedType = lt
			rt = c.checkExpr(n.Right, s)
			c.expectedType = nil
			c.refineCallTypeArgsFromDest(n.Right, lt)
			if re, ok := rt.(ast.EnumType); ok && len(re.Args) == 0 {
				if le, ok := lt.(ast.EnumType); ok && le.Name == re.Name {
					rt = lt
				}
			}
		} else {
			rt = c.checkExpr(n.Right, s)
		}
		if lt == nil || rt == nil {
			return nil
		}
		if operandsShareType(n.Op) {
			lt = c.settleCompositeOperand(n.Left, lt, rt)
			rt = c.settleCompositeOperand(n.Right, rt, lt)
			lt, rt = c.fillOpenOperand(n.Left, lt, n.Right, rt, s)
			rt, lt = c.fillOpenOperand(n.Right, rt, n.Left, lt, s)
			if c.settleOpenOperand(n.Left, rt) {
				lt = c.checkExpr(n.Left, s)
			}
			if c.settleOpenOperand(n.Right, lt) {
				rt = c.checkExpr(n.Right, s)
			}
		}
		if operandsShareType(n.Op) && !isInteger(lt) {
			// Two composite literals take the width that the wider one needs.
			wide := c.widenCompositeByLiterals(lt, n.Left, n.Right)
			if wide != nil && ast.Equal(wide, c.widenCompositeByLiterals(rt, n.Left, n.Right)) {
				c.settleNumeric(n.Left, wide)
				c.settleNumeric(n.Right, wide)
				lt = c.postSettleType(n.Left, lt)
				rt = c.postSettleType(n.Right, rt)
			}
		}
		if ft, ok := lt.(ast.FloatType); ok && !ft.Polymorphic {
			if rn, ok := rt.(ast.NumberType); ok && rn.Polymorphic {
				c.settleNumeric(n.Right, ft)
				rt = c.postSettleType(n.Right, rt)
			}
		}
		if ft, ok := rt.(ast.FloatType); ok && !ft.Polymorphic {
			if ln, ok := lt.(ast.NumberType); ok && ln.Polymorphic {
				c.settleNumeric(n.Left, ft)
				lt = c.postSettleType(n.Left, lt)
			}
		}
		if c.readsFloatLitLocal(n.Left, lt) && c.intLiteralOperand(n.Right, rt) {
			c.promoteIntLiterals(n.Right, lt)
			rt = lt
		}
		if c.readsFloatLitLocal(n.Right, rt) && c.intLiteralOperand(n.Left, lt) {
			c.promoteIntLiterals(n.Left, rt)
			lt = rt
		}
		if isOpenProj(lt) || isOpenProj(rt) {
			if t, open := openProjOperator(n.Op); open {
				return t
			}
		}
		switch n.Op {
		case "+":
			if isStringLike(lt) && isStringLike(rt) {
				n.IsStringConcat = true
				return ast.StringType{}
			}
			fallthrough
		case "-", "*", "/":
			if isLanes(lt) || isLanes(rt) {
				return c.lanesArith(n, lt, rt)
			}
			if rtt, handled := c.compositeOpOverload(n, lt, rt, s); handled {
				return rtt
			}
			if n.Op == "+" && lt != nil && rt != nil && (isStringLike(lt) || isStringLike(rt)) {
				c.errfCode(n.P, "E009", "operator %q requires matching numeric or string operands, got %s and %s", n.Op, c.operandLabel(n.Left, lt), c.operandLabel(n.Right, rt))
				return nil
			}
			if isFloat(lt) || isFloat(rt) {
				c.requireFloat(n.P, c.operandLabel(n.Left, lt), n.Op)
				c.requireFloat(n.P, c.operandLabel(n.Right, rt), n.Op)
				n.IsFloat = true
				common, ok := commonFloatWidth(lt, rt)
				if !ok {
					if isFloat(lt) && isFloat(rt) {
						c.errfCode(n.P, "E009", "operator %q requires both operands to share a float type; got %s and %s — use `as` for explicit conversion", n.Op, lt, rt)
					}
					return nil
				}
				c.settleNumeric(n.Left, common)
				c.settleNumeric(n.Right, common)
				if !common.Polymorphic {
					n.FloatWidth = common.NormalWidth()
				}
				return common
			}
			c.requireInteger(n.P, lt, n.Op)
			c.requireInteger(n.P, rt, n.Op)
			common, ok := ast.CommonInteger(lt, rt)
			if !ok {
				if isInteger(lt) && isInteger(rt) {
					c.errfCode(n.P, "E009", "operator %q requires both operands to share an integer type; got %s and %s — use `as` for explicit conversion", n.Op, lt, rt)
				}
				if !isInteger(lt) || !isInteger(rt) {
					return nil
				}
				return ast.NumberType{}
			}
			c.settleNumeric(n.Left, common)
			c.settleNumeric(n.Right, common)
			if ln, ok := lt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Left, ln, common)
			}
			if rn, ok := rt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Right, rn, common)
			}
			if !common.Polymorphic {
				n.IntWidth = common.NormalWidth()
				n.IsUnsigned = !common.IsSigned()
			}
			return common
		case "+|", "-|", "*|", "<<|":
			c.requireInteger(n.P, lt, n.Op)
			c.requireInteger(n.P, rt, n.Op)
			for _, t := range []ast.Type{lt, rt} {
				if nt, ok := t.(ast.NumberType); ok && nt.IsPointerWidth() {
					c.errfCode(n.P, "E009", "saturating operator %q is not supported on `usize` — its clamp bounds are target-width-dependent; cast to a fixed-width integer (`as u64`) first", n.Op)
					return ast.NumberType{}
				}
			}
			common, ok := ast.CommonInteger(lt, rt)
			if !ok {
				if isInteger(lt) && isInteger(rt) {
					c.errfCode(n.P, "E009", "operator %q requires both operands to share an integer type; got %s and %s — use `as` for explicit conversion", n.Op, lt, rt)
				}
				if !isInteger(lt) || !isInteger(rt) {
					return nil
				}
				return ast.NumberType{}
			}
			c.settleNumeric(n.Left, common)
			c.settleNumeric(n.Right, common)
			if ln, ok := lt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Left, ln, common)
			}
			if rn, ok := rt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Right, rn, common)
			}
			if !common.Polymorphic {
				n.IntWidth = common.NormalWidth()
				n.IsUnsigned = !common.IsSigned()
			}
			common.Integral = common.Polymorphic
			return common
		case "+?", "-?", "*?", "/?", "%?", "<<?", ">>?":
			c.requireInteger(n.P, lt, n.Op)
			c.requireInteger(n.P, rt, n.Op)
			for _, t := range []ast.Type{lt, rt} {
				if nt, ok := t.(ast.NumberType); ok && nt.IsPointerWidth() {
					c.errfCode(n.P, "E009", "checked operator %q is not supported on `usize` — its overflow bound is target-width-dependent; cast to a fixed-width integer (`as u64`) first", n.Op)
					return ast.EnumType{Name: "Option", Args: []ast.Type{nt}}
				}
			}
			common, ok := ast.CommonInteger(lt, rt)
			if !ok {
				if isInteger(lt) && isInteger(rt) {
					c.errfCode(n.P, "E009", "operator %q requires both operands to share an integer type; got %s and %s — use `as` for explicit conversion", n.Op, lt, rt)
				}
				if !isInteger(lt) || !isInteger(rt) {
					return nil
				}
				return ast.EnumType{Name: "Option", Args: []ast.Type{ast.NumberType{}}}
			}
			if common.Polymorphic {
				common = ast.NumberType{Width: 32, Signed: true}
			}
			c.settleNumeric(n.Left, common)
			c.settleNumeric(n.Right, common)
			if ln, ok := lt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Left, ln, common)
			}
			if rn, ok := rt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Right, rn, common)
			}
			n.IntWidth = common.NormalWidth()
			n.IsUnsigned = !common.IsSigned()
			n.CheckedLowered = c.buildCheckedLowered(n, common, s)
			return ast.EnumType{Name: "Option", Args: []ast.Type{common}}
		case "%", "&", "|", "^", "<<", ">>":
			if rtt, handled := c.compositeOpOverload(n, lt, rt, s); handled {
				return rtt
			}
			c.requireInteger(n.P, lt, n.Op)
			c.requireInteger(n.P, rt, n.Op)
			common, ok := ast.CommonInteger(lt, rt)
			if !ok {
				if isInteger(lt) && isInteger(rt) {
					c.errfCode(n.P, "E009", "operator %q requires both operands to share an integer type; got %s and %s — use `as` for explicit conversion", n.Op, lt, rt)
				}
				if !isInteger(lt) || !isInteger(rt) {
					return nil
				}
				return ast.NumberType{}
			}
			c.settleNumeric(n.Left, common)
			c.settleNumeric(n.Right, common)
			if ln, ok := lt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Left, ln, common)
			}
			if rn, ok := rt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Right, rn, common)
			}
			if !common.Polymorphic {
				n.IntWidth = common.NormalWidth()
				n.IsUnsigned = !common.IsSigned()
			}
			common.Integral = common.Polymorphic
			return common
		case "<", ">", "<=", ">=":
			if isLanes(lt) || isLanes(rt) {
				c.lanesCompare(n, lt, rt)
				return ast.BoolType{}
			}
			if c.paramComparable(lt, rt, "cmp") {
				n.ParamCmp = true
				return ast.BoolType{}
			}
			if _, isChar := lt.(ast.CharType); isChar && ast.Equal(lt, rt) {
				return ast.BoolType{}
			}
			if lt != nil && rt != nil && ast.Equal(lt, rt) {
				switch lt.(type) {
				case ast.StructType, ast.EnumType, ast.ArrayType, ast.SliceType, ast.TupleType:
					if c.unresolvedNamed(lt, "Ord") {
						return ast.BoolType{}
					}
					if n.ParamCmp || c.implementsNamed(lt, "Ord") {
						cmpCall := &ast.Call{Callee: &ast.FieldAccess{Target: n.Left, Field: "cmp"}, Args: []ast.Expr{n.Right}}
						if rt2 := c.checkAround(cmpCall, s, typedExpr{n.Left, lt}, typedExpr{n.Right, rt}); rt2 != nil {
							if nt, isNum := rt2.(ast.NumberType); !isNum || nt.NormalWidth() != 32 {
								c.errfCode(n.P, "E041", "cannot order values of type %s with %q: its `cmp` method must return i32", lt, n.Op)
							}
						}
						n.CmpCall = cmpCall
						return ast.BoolType{}
					}
					c.errfCode(n.P, "E041", "cannot order values of type %s with %q: type does not implement `Ord` — %s, so ordering can use structural comparison", lt, n.Op, cmpHint(lt, "cmp.Ord", "cmp.Ord"))
					return ast.BoolType{}
				}
			}
			if isStringLike(lt) && isStringLike(rt) {
				n.IsStringOrd = true
				return ast.BoolType{}
			}
			if !(isInteger(lt) && isInteger(rt) || isFloat(lt) && isFloat(rt)) {
				c.errfCode(n.P, "E009", "operator %q requires matching numeric or string operands, got %s and %s", n.Op, c.operandLabel(n.Left, lt), c.operandLabel(n.Right, rt))
				return ast.BoolType{}
			}
			if isFloat(lt) || isFloat(rt) {
				c.requireFloat(n.P, c.operandLabel(n.Left, lt), n.Op)
				c.requireFloat(n.P, c.operandLabel(n.Right, rt), n.Op)
				n.IsFloat = true
				common, ok := commonFloatWidth(lt, rt)
				if !ok && isFloat(lt) && isFloat(rt) {
					c.errfCode(n.P, "E009", "operator %q requires both operands to share a float type; got %s and %s - use `as` for explicit conversion", n.Op, lt, rt)
				} else if ok && !common.Polymorphic {
					c.settleNumeric(n.Left, common)
					c.settleNumeric(n.Right, common)
					n.FloatWidth = common.NormalWidth()
				} else if ok {
					c.promoteIntLiterals(n.Left, common)
					c.promoteIntLiterals(n.Right, common)
				}
				return ast.BoolType{}
			}
			c.requireInteger(n.P, lt, n.Op)
			c.requireInteger(n.P, rt, n.Op)
			common, ok := ast.CommonInteger(lt, rt)
			if !ok {
				if isInteger(lt) && isInteger(rt) {
					c.errfCode(n.P, "E009", "operator %q requires both operands to share an integer type; got %s and %s — use `as` for explicit conversion", n.Op, lt, rt)
				}
				return ast.BoolType{}
			}
			if common.Polymorphic {
				if def := c.polymorphicIntDefault(n.Left, n.Right); def.Width == 64 {
					common = def
				} else {
					c.linkLitOperands(n.Left, n.Right, n.P)
				}
			}
			c.settleNumeric(n.Left, common)
			c.settleNumeric(n.Right, common)
			if ln, ok := lt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Left, ln, common)
			}
			if rn, ok := rt.(ast.NumberType); ok {
				c.widenIntOperand(&n.Right, rn, common)
			}
			if !common.Polymorphic {
				n.IntWidth = common.NormalWidth()
				n.IsUnsigned = !common.IsSigned()
			}
			return ast.BoolType{}
		case "==", "!=":
			if isLanes(lt) || isLanes(rt) {
				c.lanesCompare(n, lt, rt)
				return ast.BoolType{}
			}
			if common, common_ok := ast.CommonInteger(lt, rt); common_ok {
				if common.Polymorphic {
					common = c.polymorphicIntDefault(n.Left, n.Right)
					if common.Width != 64 {
						common = ast.NumberType{Polymorphic: true}
					}
				}
				if !common.Polymorphic {
					c.settleNumeric(n.Left, common)
					c.settleNumeric(n.Right, common)
					lt = c.postSettleType(n.Left, lt)
					rt = c.postSettleType(n.Right, rt)
				} else {
					c.linkLitOperands(n.Left, n.Right, n.P)
				}
			} else if common, common_ok := commonFloatWidth(lt, rt); common_ok && !common.Polymorphic {
				c.settleNumeric(n.Left, common)
				c.settleNumeric(n.Right, common)
				lt = c.postSettleType(n.Left, lt)
				rt = c.postSettleType(n.Right, rt)
			} else {
				lt, rt = c.settleComparedArrayLiteral(n, lt, rt, s)
			}
			if lt != nil && rt != nil && c.holdsOpenPart(lt) && c.holdsOpenPart(rt) {
				c.errfCode(n.P, "E041", "cannot compare %s with %s: neither side of %q gives a complete type", lt, rt, n.Op)
				return ast.BoolType{}
			}
			if lt != nil && rt != nil && !ast.Equal(lt, rt) && !(isStringLike(lt) && isStringLike(rt)) {
				c.errfCode(n.P, "E041", "cannot compare %s with %s: both sides of %q must have the same type", lt, rt, n.Op)
			}
			if c.paramComparable(lt, rt, "eq") {
				n.ParamCmp = true
				return ast.BoolType{}
			}
			if why := c.noEqualityReason(lt); why != "" && rt != nil && ast.Equal(lt, rt) {
				c.errfCode(n.P, "E041", "cannot compare values of type %s with %q: %s", lt, n.Op, why)
				return ast.BoolType{}
			}
			if lt != nil && rt != nil && ast.Equal(lt, rt) {
				switch lt.(type) {
				case ast.StructType, ast.EnumType, ast.ArrayType, ast.SliceType, ast.TupleType:
					if c.unresolvedNamed(lt, "Eq") {
						return ast.BoolType{}
					}
					if n.ParamCmp || c.implementsNamed(lt, "Eq") {
						eqCall := &ast.Call{Callee: &ast.FieldAccess{Target: n.Left, Field: "eq"}, Args: []ast.Expr{n.Right}}
						if rt2 := c.checkAround(eqCall, s, typedExpr{n.Left, lt}, typedExpr{n.Right, rt}); rt2 != nil {
							if _, isBool := rt2.(ast.BoolType); !isBool {
								c.errfCode(n.P, "E041", "cannot compare values of type %s with %q: its `eq` method must return bool", lt, n.Op)
							}
						}
						n.EqCall = eqCall
						n.EqNegate = n.Op == "!="
						return ast.BoolType{}
					}
					c.errfCode(n.P, "E041", "cannot compare values of type %s with %q: type does not implement `Eq` — %s, so `==` can use structural equality", lt, n.Op, cmpHint(lt, "cmp.Eq", "cmp.Eq"))
					return ast.BoolType{}
				}
			}
			if isStringLike(lt) && isStringLike(rt) {
				n.IsStringCmp = true
			}
			if isFloat(lt) && isFloat(rt) {
				n.IsFloat = true
				if common, ok := commonFloatWidth(lt, rt); ok && !common.Polymorphic {
					c.settleNumeric(n.Left, common)
					c.settleNumeric(n.Right, common)
					n.FloatWidth = common.NormalWidth()
				} else if ok {
					c.promoteIntLiterals(n.Left, common)
					c.promoteIntLiterals(n.Right, common)
				}
			}
			if common, ok := ast.CommonInteger(lt, rt); ok && !common.Polymorphic {
				n.IntWidth = common.NormalWidth()
			}
			return ast.BoolType{}
		case "&&", "||":
			c.requireBool(n.P, lt, n.Op)
			c.requireBool(n.P, rt, n.Op)
			return ast.BoolType{}
		}
		c.errfCode(n.P, "E041", "unknown binary operator %q", n.Op)
		return nil
	case *ast.Unary:
		c.markLiteralSign(n, false)
		t := c.checkExpr(n.Operand, s)
		n.CheckedType = t
		if t == nil || isOpenProj(t) {
			return nil
		}
		switch n.Op {
		case "-":
			if ft, ok := t.(ast.FloatType); ok {
				n.IsFloat = true
				return ft
			}
			if l, ok := t.(ast.LanesType); ok {
				if l.Kind == ast.LaneUnsigned {
					c.errfCode(n.P, "E009", "operator \"-\" is not available for %s: its lanes have no sign", t)
				}
				return t
			}
			if pt, ok := t.(ast.ParamType); ok {
				if _, _, found := c.resolveTraitMethodForParam(pt.Name, "neg"); found {
					call := &ast.Call{Callee: &ast.FieldAccess{Target: n.Operand, Field: "neg"}, Args: nil}
					rtt := c.checkAround(call, s, typedExpr{n.Operand, t})
					n.NegCall = call
					n.CheckedType = rtt
					return rtt
				}
			}
			switch t.(type) {
			case ast.StructType, ast.EnumType:
				tn, _ := methodTypeName(t)
				if c.implementsNamed(t, arithOpTrait["neg"]) {
					call := &ast.Call{Callee: &ast.FieldAccess{Target: n.Operand, Field: "neg"}, Args: nil}
					rtt := c.checkAround(call, s, typedExpr{n.Operand, t})
					n.NegCall = call
					n.CheckedType = rtt
					return rtt
				}
				c.errfCode(n.P, "E009", "unary `-` is not defined for %s — %s", t, opTraitHint(tn, "neg"))
				return nil
			}
			if _, ok := t.(ast.NumberType); !ok {
				c.requireInteger(n.P, t, n.Op)
				return nil
			}
			return t
		case "!":
			c.requireBool(n.P, t, n.Op)
			return ast.BoolType{}
		case "~":
			if _, ok := t.(ast.NumberType); !ok {
				c.requireInteger(n.P, t, n.Op)
				return nil
			}
			return t
		}
		return nil
	case *ast.Assign:
		lt := c.checkExpr(n.Target, s)
		openTarget := c.isOpenLocal(n.Target, lt, s)
		if !openTarget {
			c.stampLambdaAt(n.Value, lt, nil, nil)
			c.setElemHintFor(n.Value, lt)
			c.expectedType = lt
		}
		openCallTarget := c.openCallTarget(n.Target, openTarget, s)
		prevLet, prevStructLet := c.openCallLet, c.openStructLet
		var openRoot *ast.Call
		var openChain []*ast.FuncType
		if openCallTarget != nil {
			openRoot, openChain = c.openValueCall(n.Value, s)
			c.openCallLet = openRoot
		}
		// A later use of an open local gives the stored struct literal the
		// type arguments that its fields leave open.
		storedLit, _ := n.Value.(*ast.StructLit)
		if storedLit != nil && openTarget && !storedLit.TypeArgsWritten {
			c.openStructLet = storedLit
		}
		rt := c.checkExpr(n.Value, s)
		c.openCallLet, c.openStructLet = prevLet, prevStructLet
		if openCallTarget != nil {
			c.holdStoredOpenCall(openCallTarget, openRoot, openChain)
		}
		if st, ok := rt.(ast.StructType); ok && storedLit != nil && openTarget && c.holdsOpenEnum(rt) {
			c.holdStoredOpenLit(s.lookupVarDecl(n.Target.(*ast.Ident).Name), storedLit, st)
		}
		c.expectedType = nil
		c.elemHint = nil
		var litStore *ast.Var
		if id, ok := n.Target.(*ast.Ident); ok && (c.holdsOpenEnum(lt) || c.litNestedOf[s.lookupVarDecl(id.Name)] != nil || c.litCompositeOf[s.lookupVarDecl(id.Name)] != nil) {
			litStore = s.lookupVarDecl(id.Name)
			c.linkLitNestedParts(litStore, n.Value, n.P)
			// A typed part of the value is the first typed use of a literal part.
			c.fixLitParts(litStore, rt, n.P)
			// A use of the open local on the right side can give it its type.
			lt, _ = s.lookup(id.Name)
			// An integer literal at a float literal part of the local is a float.
			c.promoteIntLiterals(n.Value, lt)
		}
		if id, ok := n.Target.(*ast.Ident); ok && openTarget && c.typesOpenParts(lt, rt) {
			// A store of a typed value gives the open local its type.
			c.settleOpenEnumLocal(s.lookupVarDecl(id.Name), rt)
			lt, _ = s.lookup(id.Name)
		} else if openCallTarget != nil && rt != nil && !c.holdsOpenEnum(rt) && !c.readsLitLocal(n.Value) && c.typedJoinValue(n.Value) {
			// The literals of the value have their default types, as in a
			// `let` with no type.
			c.settleOpenEnumLocal(openCallTarget, settledLiteralParts(rt))
			lt, _ = s.lookup(openCallTarget.Name)
		}
		openTarget = openTarget && c.isOpenLocal(n.Target, lt, s)
		if id, ok := n.Target.(*ast.Ident); ok && c.litIdents[id] != nil {
			if rn, ok := rt.(ast.NumberType); ok && !rn.Polymorphic {
				c.fixLitLocal(c.litIdents[id], rn, n.P)
				lt = c.litIdents[id].width
			} else if ok {
				c.linkLitOperands(id, n.Value, n.P)
			}
			if c.wideCallPart(n.Value) {
				// The wide part is an i64, and the local takes its width later.
				ll := c.litIdents[id]
				ll.onFix = append(ll.onFix, func(w ast.NumberType) {
					if w.Width != 64 {
						c.errfCode(n.P, "E003", "variable %q: expected %s, got i64", id.Name, w)
					}
				})
			}
		}
		if id, ok := n.Target.(*ast.Ident); ok && c.litFloatIdents[id] != nil {
			ll := c.litFloatIdents[id]
			if rf, ok := rt.(ast.FloatType); ok && !rf.Polymorphic {
				c.fixLitFloat(ll, rf)
				lt, _ = s.lookup(id.Name)
			} else if !ll.fixed {
				// The value takes the width that a later use gives the local.
				if rn, ok := rt.(ast.NumberType); ok && c.intLiteralOperand(n.Value, rn) {
					c.promoteIntLiterals(n.Value, lt)
					rt = lt
				}
				value := n.Value
				ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { c.settleNumeric(value, w) })
			}
		}
		if lt != nil && !openTarget {
			c.settleNumeric(n.Value, lt)
			rt = c.postSettleType(n.Value, rt)
			rt = c.maybeCoerceToDyn(lt, &n.Value, rt, s)
			c.stampStructTypeArgs(n.Value, lt)
			c.refineCallTypeArgsFromDest(n.Value, lt)
		}
		if lt != nil && rt != nil && !ast.Equal(lt, rt) && !c.valueFits(n.Value, lt, rt) {
			what := "assignment"
			if id, ok := n.Target.(*ast.Ident); ok {
				what = fmt.Sprintf("variable %q", id.Name)
			}
			msg := fmt.Sprintf("%s: expected %s, got %s%s", what, lt, rt, assignHint(lt, rt))
			if !c.passOverOpenStore(n.Target, lt, rt, n.P, msg, s) {
				c.errfCode(n.P, "E003", "%s", msg)
				// A value that does not fit the local does not take its type.
				litStore = nil
			}
		}
		if id, ok := n.Target.(*ast.Ident); ok && openTarget && openCallTarget == nil {
			c.settleTypedStoreParts(s.lookupVarDecl(id.Name), lt, rt)
		}
		if litStore != nil {
			c.settleLitStore(litStore, n.Value)
		}
		if fa, ok := n.Target.(*ast.FieldAccess); ok {
			c.errfCode(fa.Pos(), "E048",
				"cannot assign to field %q: fields are immutable after construction; rebuild with `T { ...old, %s: value }`",
				fa.Field, fa.Field)
		}
		if idx, ok := n.Target.(*ast.Index); ok {
			c.errfCode(idx.Pos(), "E056",
				"cannot assign to an array element: subscripts are read-only after construction; use `arr = arr.with(i, value)`")
		}
		if id, ok := n.Target.(*ast.Ident); ok && c.isConstParam(id.Name, s) {
			c.errfCode(id.Pos(), "E091", "cannot assign to const parameter %s: it is the constant its instance is made for", id.Name)
		} else if ok && c.isLocalConst(id.Name, s) {
			c.errfCode(id.Pos(), "E091", "cannot assign to const %s", id.Name)
		} else if ok && c.isRangeIndex(id.Name, s) {
			c.errfCode(id.Pos(), "E091", "cannot assign to range index %s: the loop sets it on each turn, so use a while loop to change it", id.Name)
		}
		if id, ok := n.Target.(*ast.Ident); ok && c.isSendParam(id.Name, s) {
			c.errfCode(id.Pos(), "E100", "cannot assign to `send` parameter %q: the call that gave its argument checked that argument", id.Name)
		}
		if id, ok := n.Target.(*ast.Ident); ok {
			if pname := c.capturedAcrossSend(id.Name, s); pname != "" {
				c.errfCode(id.Pos(), "E100",
					"closure passed to `send` parameter %q assigns the captured variable %q: a worker has its own copy, so the write does not reach the variable",
					pname, id.Name)
			}
		}
		return lt
	case *ast.Lambda:
		root := newScope(nil)
		for _, p := range n.Params {
			if _, dup := root.names[p.Name]; dup {
				c.errfCode(n.P, "E018", "duplicate parameter %q", p.Name)
			}
			root.set(p.Name, p.Type)
		}
		captured := map[string]ast.Type{}
		var captureOrder []string
		prev := c.current
		prevSink := c.captureSink
		prevOuter := c.captureOuter
		prevLoop := c.loopDepth
		synth := &ast.FuncDecl{
			P:                 n.P,
			Params:            n.Params,
			ReturnType:        n.ReturnType,
			ReturnOwn:         n.ReturnOwn,
			ReturnUnannotated: n.ReturnUnannotated,
			Body:              n.Body,
		}
		if prev != nil {
			synth.SourceModule = prev.SourceModule
			synth.TraitDefault, synth.MethodRecv = prev.TraitDefault, prev.MethodRecv
		}
		n.Synthetic = synth
		c.current = synth
		prevInfer := c.inferReturns
		var lamRets []ast.Type
		if n.ReturnUnannotated {
			c.inferReturns = &lamRets
		}
		c.loopDepth = 0
		prevHeld := c.heldAction
		c.heldAction = ""
		c.captureSink = func(name string, t ast.Type) {
			if _, ok := captured[name]; ok {
				return
			}
			switch t.(type) {
			case ast.LanesType:
				c.errfCode(n.P, "E085", "a lambda cannot capture %q of type %s; a lane value lives only in a local, a parameter or a result", name, t)
			default:
				captured[name] = t
				captureOrder = append(captureOrder, name)
			}
		}
		c.captureOuter = s
		c.captureChain = append(c.captureChain, captureEntry{sink: c.captureSink, scope: s, outer: prev, send: c.sendLambdas[n]})
		c.checkBlock(n.Body, root)
		c.captureChain = c.captureChain[:len(c.captureChain)-1]
		c.captureSink = prevSink
		c.captureOuter = prevOuter
		c.loopDepth = prevLoop
		c.heldAction = prevHeld
		c.inferReturns = prevInfer
		var openResult *litLocal
		var openVals []ast.Expr
		if n.ReturnUnannotated {
			c.inferReturnType(synth, lamRets)
			if c.settleLambdaAtPlace(n, synth) {
				n.ReturnUnannotated = false
			} else if openResult, openVals = c.openLitReturn(synth); openResult == nil {
				openResult, openVals = c.openLiteralReturn(n, synth)
			}
			if openResult == nil {
				c.settleLitReturns(synth)
				c.settleLiteralResult(synth)
			}
			n.ReturnType = synth.ReturnType
		}
		if c.missesReturn(n.ReturnType, n.Body) {
			c.errfCode(n.P, "E052", "missing return: this lambda has return type %s but can fall off the end without returning a value", n.ReturnType.String())
		}
		c.current = prev
		n.Captures = nil
		for _, name := range captureOrder {
			n.Captures = append(n.Captures, ast.Param{Name: name, Type: captured[name]})
		}
		c.restampLitCaptures(n.Captures, s)
		if lanesSignature(n.Params, n.ReturnType) {
			c.errfCode(n.P, "E085", "a lambda cannot take or return a lane value; a lane value crosses only a direct call")
		}
		if c.failedReturns[synth] && len(lamRets) == 0 {
			return nil
		}
		sig := paramSig(n.Params, n.ReturnType, n.ReturnOwn)
		sig.Once = n.Once
		if openResult != nil {
			c.followLitReturn(openResult, openVals, sig, func(w ast.Type) {
				synth.ReturnType = w
				n.ReturnType = w
			})
			c.noteLitFuncValue(n, sig)
		}
		return sig
	case *ast.BlockExpr:
		return c.checkBlockExpr(n, s)
	case *ast.IfExpr:
		want := c.expectedType
		c.expectedType = nil
		ct := c.checkExpr(n.Cond, s)
		if ct != nil && !ast.Equal(ct, ast.BoolType{}) {
			c.errfCode(n.Cond.Pos(), "E008", "if-expression condition must be bool, got %s", ct)
		}
		var joined openValues
		if !c.joinExpects(want) {
			joined = c.openJoin([]ast.Expr{n.Then, n.Else}, s)
			// A type parameter of the callee in want is no type for an arm.
			if len(joined.calls) > 0 {
				want = nil
			}
		}
		faults := c.armFaults
		tt := c.checkArmAt(&n.Then, s, want)
		et := c.checkArmAt(&n.Else, s, want)
		// An arm with an error does not settle the join.
		if c.armFaults > faults {
			return nil
		}
		result := unifyIfArms(tt, et)
		if result == nil {
			result = scalarNumericJoin(tt, et)
		}
		if tt != nil && et != nil && result == nil {
			c.errBranches(n.Else, n.P, "if-expression branches differ: %s vs %s", tt, et)
			result = tt
		}
		if result == nil {
			result = tt
		}
		if result == nil {
			result = et
		}
		if !c.settleJoin(joined, []ast.Expr{n.Then, n.Else}, result) {
			return nil
		}
		result = c.floatArmsType(want, result, n.Then, n.Else)
		if isFloat(result) {
			n.IsFloat = true
		}
		if c.readsIntArrayMadeFloat(n.Then, result) || c.readsIntArrayMadeFloat(n.Else, result) {
			c.errBranches(n.Else, n.P, "if-expression branches differ: %s vs %s", tt, et)
			result = c.firstArmType(want, tt)
		} else if c.structArgsKeptIntegers(result, n.Then, n.Else) {
			first := c.armTypeAfterKeep(n.Then, tt)
			c.errBranches(n.Else, n.P, "if-expression branches differ: %s vs %s", first, c.armTypeAfterKeep(n.Else, et))
			result = c.firstArmType(want, first)
		} else if thenT, elseT := c.keptArmCallsOr(n.Then, result, nil), c.keptArmCallsOr(n.Else, result, nil); thenT != nil || elseT != nil {
			c.errBranches(n.Else, n.P, "if-expression branches differ: %s vs %s", cmp.Or(thenT, tt), cmp.Or(elseT, et))
			result = cmp.Or(thenT, tt)
		}
		c.errBarePartArm([]ast.Expr{n.Then, n.Else}, result)
		c.linkArmParts([]ast.Expr{n.Then, n.Else}, result, n.P)
		c.recordArmJoin(n, result)
		c.settleNumeric(n, result)
		return result
	case *ast.MatchExpr:
		want := c.expectedType
		c.expectedType = nil
		bodies := armBodies(n)
		var joined openValues
		if !c.joinExpects(want) {
			joined = c.openJoin(bodies, s)
			if len(joined.calls) > 0 {
				want = nil
			}
		}
		faults := c.armFaults
		result := c.checkMatchExpr(n, s, want)
		// An arm with an error does not settle the join.
		if c.armFaults > faults {
			return nil
		}
		if !c.settleJoin(joined, bodies, result) {
			return nil
		}
		result = c.floatArmsType(want, result, bodies...)
		if slices.ContainsFunc(bodies, func(body ast.Expr) bool { return c.readsIntArrayMadeFloat(body, result) }) {
			result = c.errFirstKeptArm(n, want, func(body ast.Expr) ast.Type {
				if !c.readsIntArrayMadeFloat(body, result) {
					return result
				}
				if own := c.armOwnType(body); own != nil {
					return own
				}
				return c.keptIntsType(body, result)
			})
		}
		if c.structArgsKeptIntegers(result, bodies...) {
			result = c.errFirstKeptArm(n, want, func(body ast.Expr) ast.Type { return c.armTypeAfterKeep(body, result) })
		}
		if first := c.errKeptIntCallArms(n.Arms, result); first != nil {
			result = first
		}
		c.errBarePartArm(bodies, result)
		c.linkArmParts(bodies, result, n.P)
		c.recordArmJoin(n, result)
		c.settleNumeric(n, result)
		return result
	case *ast.TryOp:
		c.expectedType = c.tryOperandWant(c.expectedType)
		inner := c.checkExpr(n.Inner, s)
		c.expectedType = nil
		if inner == nil {
			return nil
		}
		if c.current == nil {
			c.errfCode(n.P, "E042", "`?` operator can only be used inside a function")
			return nil
		}
		srcEnum, srcOK := inner.(ast.EnumType)
		if !srcOK {
			c.errfCode(n.P, "E042", "%s", c.notATryTypeMsg(inner))
			return nil
		}
		srcShape, srcTry := c.info.TryShapes[srcEnum.Name]
		if !srcTry {
			c.errfCode(n.P, "E042", "%s", c.notATryTypeMsg(inner))
			return nil
		}
		ret := c.current.ReturnType
		if c.inferReturns != nil && c.current.ReturnUnannotated {
			*c.inferReturns = append(*c.inferReturns, inner)
			ret = inner
		}
		retEnum, retOK := ret.(ast.EnumType)
		if !retOK || retEnum.Name != srcEnum.Name {
			c.errfCode(n.P, "E042",
				"`?` on %s requires the surrounding function to return %s, got %s",
				demangle(srcEnum.Name), demangle(srcEnum.Name), ret)
			return nil
		}
		srcOkT, okResolved := c.tryPayloadType(srcEnum, srcShape.Ok)
		if !okResolved || unboundEnumArg(srcOkT) || c.constructsFailure(n.Inner, srcEnum) {
			c.errfCode(n.P, "E042", "`?` on %s has no success type: its operand does not give one, so return the operand instead", demangle(srcEnum.Name))
			return nil
		}
		n.SrcEnum = srcEnum
		n.Type = srcOkT
		if srcShape.Residual == nil {
			n.Kind = ast.TryKindBuild
			return n.Type
		}
		n.Kind = ast.TryKindForward
		srcRes, srcResOK := c.tryPayloadType(srcEnum, srcShape.Residual)
		retRes, retResOK := c.tryPayloadType(retEnum, srcShape.Residual)
		if !srcResOK || !retResOK {
			c.errfCode(n.P, "E042", "malformed %s type %s", demangle(srcEnum.Name), inner)
			return nil
		}
		if !ast.Equal(srcRes, retRes) && !unboundEnumArg(srcRes) {
			if lowered, ok := c.tryConvertErrToDyn(n, srcEnum, retEnum, s); ok {
				n.Lowered = lowered
				return n.Type
			}
			if lowered, ok := c.tryConvertErrViaFrom(n, srcEnum, retEnum, s); ok {
				n.Lowered = lowered
				return n.Type
			}
			if _, toDyn := retRes.(ast.DynTraitType); !toDyn && (containsParamType(srcRes) || containsParamType(retRes)) {
				// The monomorph re-check converts the residual of each instance.
				return n.Type
			}
			c.errfCode(n.P, "E042", "%s", c.tryResidualMsg(srcEnum, srcRes, retRes))
			return nil
		}
		return n.Type
	case *ast.StructLit:
		sd, ok := c.info.Structs[n.TypeName]
		if !ok || n.EnumName != "" {
			if t, variant := c.checkVariantLit(n, s); variant {
				return t
			}
			name := n.TypeName
			if n.EnumName != "" {
				name = n.EnumName + "." + name
			}
			c.errfCode(n.P, "E043", "cannot find struct %q in this scope", demangle(name))
			c.checkLitValues(n, s)
			return nil
		}
		if builtinHandle(n.TypeName) {
			// A variant can have the name of a handle. Its literal is the variant.
			if t, variant := c.checkVariantLit(n, s); variant {
				return t
			}
		}
		if n.ConstModule == "" || n.ConstModule != sd.SourceModule {
			c.checkOpaqueAccess(sd, n.P, "construct")
		}
		if builtinHandle(n.TypeName) {
			c.errfCode(n.P, "E099", "a %s cannot be built from a literal: only the call that opens it makes one", n.TypeName)
			return ast.StructType{Name: sd.Name}
		}
		if maker := builtinBoxMaker(n.TypeName); maker != "" {
			c.errfCode(n.P, "E099", "a %s cannot be built from a literal: call %s to make one", n.TypeName, maker)
			c.checkLitValues(n, s)
			return nil
		}
		seen := map[string]bool{}
		fieldT := map[string]ast.Type{}
		for _, f := range sd.Fields {
			fieldT[f.Name] = f.Type
		}
		if n.TypeArgsWritten && len(n.TypeArgs) != len(sd.TypeParams) {
			c.errfCode(n.P, "E040", "%s", arityMsg(sd.Name, len(sd.TypeParams), len(n.TypeArgs), "type argument"))
			n.TypeArgs = nil
			n.TypeArgsWritten = false
		}
		var sub map[string]ast.Type
		seeded, writtenParams := map[string]bool{}, map[string]bool{}
		// litArgs holds each untyped literal type of the destination. It is
		// no type yet, so it gives a type argument only that no field gives.
		litArgs := map[string]ast.Type{}
		if len(sd.TypeParams) > 0 {
			sub = make(map[string]ast.Type, len(sd.TypeParams))
			if et, ok := c.expectedType.(ast.StructType); ok && et.Name == sd.Name && len(et.Args) == len(sd.TypeParams) {
				seedScope := c.typeParamsInScope()
				for i, tp := range sd.TypeParams {
					if _, escaped := paramTypeNotIn(et.Args[i], seedScope); escaped {
						continue
					}
					if holdsPolymorphicNumeric(et.Args[i]) {
						litArgs[tp] = et.Args[i]
						continue
					}
					sub[tp] = et.Args[i]
					// A field can give the type arguments that an open part does not have.
					seeded[tp] = !c.holdsOpenEnum(et.Args[i])
				}
			}
			if n.TypeArgsWritten {
				for i, tp := range sd.TypeParams {
					sub[tp] = n.TypeArgs[i]
					writtenParams[tp] = true
				}
			}
		}
		var baseArgs []ast.Type
		if n.Base != nil {
			bt := c.checkExpr(n.Base, s)
			if bt != nil {
				bst, ok := bt.(ast.StructType)
				if !ok || bst.Name != sd.Name {
					c.errfCode(n.Base.Pos(), "E003", "struct-update base must be %s, got %s", sd.Name, bt)
				} else {
					baseArgs = bst.Args
					if sub != nil {
						for i, tp := range sd.TypeParams {
							if i < len(bst.Args) {
								sub[tp] = bst.Args[i]
								seeded[tp] = true
							}
						}
					}
				}
			}
		}
		clashed := false
		// A field value with no type has its own diagnostic. The literal gets no E040 for it.
		unknown := false
		// An array literal in a generic view field binds the type parameters
		// the other fields leave open.
		var lends []lentField
		// The fields whose value holds a unit variant with no type argument, such as `Opt.None`.
		openField := map[string]bool{}
		// A field that reads an open literal local settles no later struct literal before the two types join.
		openBound := false
		openLet := c.openStructLet == n
		openArg := c.openArgLit == n
		c.openArgLit = nil
		// blocked holds each type parameter that the destination, the type
		// arguments, the base or a field other than a bare T of an owned string
		// settled. Only an unblocked one can join to str.
		blocked := maps.Clone(seeded)
		if n.TypeArgsWritten {
			for _, tp := range sd.TypeParams {
				blocked[tp] = true
			}
		}
		// ownSub binds the type parameters from the fields alone, with no destination.
		var ownSub map[string]ast.Type
		if len(sd.TypeParams) > 0 && !n.TypeArgsWritten {
			ownSub = map[string]ast.Type{}
		}
		for i := range n.Fields {
			f := n.Fields[i]
			expected, present := fieldT[f.Name]
			if !present {
				declared := make([]string, 0, len(sd.Fields))
				for _, df := range sd.Fields {
					declared = append(declared, df.Name)
				}
				c.errUnknownField(n.P, f.NamePos, sd.Name, f.Name, declared)
				continue
			}
			if seen[f.Name] {
				c.errfCode(n.P, "E007", "duplicate field %q in struct literal", f.Name)
			}
			seen[f.Name] = true
			fieldExpected := substituteType(expected, sub)
			if len(litArgs) > 0 && c.takesStepType(f.Value, s) {
				fieldExpected = substituteType(fieldExpected, litArgs)
			}
			_, unbound := paramTypeNotIn(expected, boundParams(sub))
			c.elemHint = nil
			if !unbound {
				c.setElemHintFor(f.Value, fieldExpected)
			}
			savedExpected := c.expectedType
			c.expectedType = fieldExpected
			if _, lit := f.Value.(*ast.StructLit); lit && unbound {
				c.expectedType = nil
			}
			c.keepLitFuncValueFor(f.Value, fieldExpected)
			if inner, nested := f.Value.(*ast.StructLit); nested && openLet {
				c.openStructLet = inner
			}
			if !unbound {
				c.stampLambdaAt(f.Value, fieldExpected, nil, nil)
			}
			vt := c.checkExpr(f.Value, s)
			c.expectedType = savedExpected
			if vt == nil {
				unknown = true
				continue
			}
			if own := c.ownValueType(f.Value, vt); own != nil && ownSub != nil {
				c.unifyType(expected, own, ownSub)
			}
			openField[f.Name] = c.holdsOpenEnum(vt)
			_, nested := f.Value.(*ast.StructLit)
			if !containsParamType(fieldExpected) && !(nested && openBound) {
				settled := fieldExpected
				// The value has the type arguments that an open part of the destination does not have.
				if c.holdsOpenEnum(settled) {
					if j := unifyIfArms(settled, vt); j != nil {
						settled = j
					}
				}
				c.settleNumeric(f.Value, settled)
				vt = c.postSettleType(f.Value, vt)
			}
			if _, isLit := f.Value.(*ast.ArrayLit); isLit && isArrayViewLend(fieldExpected, vt) {
				c.lendArrayAsView(&n.Fields[i].Value, fieldExpected, vt, false)
				vt = fieldExpected
			}
			vt = c.maybeCoerceToDyn(expected, &n.Fields[i].Value, vt, s)
			dynFieldOK := false
			if _, ok := fieldExpected.(ast.DynTraitType); ok {
				dynFieldOK = c.assignable(fieldExpected, vt)
			}
			if sub != nil {
				openBound = openBound || c.buildsFromLitLocal(f.Value)
				c.seededParams, c.writtenParams = seeded, writtenParams
				unified := c.unifyType(expected, vt, sub)
				c.seededParams, c.writtenParams = nil, nil
				if !unified && !dynFieldOK {
					unified = c.joinStringParamToStr(expected, vt, sub, sd.TypeParams, blocked)
				}
				blockSettledParams(expected, vt, sd.TypeParams, blocked)
				if _, isLit := f.Value.(*ast.ArrayLit); isLit && !unified && !dynFieldOK {
					lends = append(lends, lentField{i, expected, vt})
					continue
				}
				if !unified && !dynFieldOK {
					unified = c.valueTakesBoundType(f.Value, expected, &vt, sub)
				}
				if !unified && !dynFieldOK {
					c.bindViewElem(expected, vt, sub)
					c.errfCode(f.Value.Pos(), "E043", "field %q: expected %s, got %s%s", f.Name, substituteType(expected, sub), vt, assignHint(substituteType(expected, sub), vt))
					clashed = true
				}
			} else if !ast.Equal(vt, expected) && !dynFieldOK {
				c.stampStructTypeArgs(f.Value, expected)
				if !c.valueFits(f.Value, expected, vt) {
					c.errfCode(f.Value.Pos(), "E043", "field %q: expected %s, got %s%s", f.Name, expected, vt, assignHint(expected, vt))
				}
			}
		}
		for _, l := range lends {
			c.seededParams = seeded
			lent := c.unifyArrayArg(&n.Fields[l.field].Value, l.expected, l.got, sub, false)
			c.seededParams = nil
			if !lent {
				want := substituteType(l.expected, sub)
				c.errfCode(n.Fields[l.field].Value.Pos(), "E043", "field %q: expected %s, got %s%s", n.Fields[l.field].Name, want, l.got, assignHint(want, l.got))
				clashed = true
			}
		}
		if n.Base == nil {
			for _, f := range sd.Fields {
				if !seen[f.Name] {
					c.errfCode(n.P, "E005", "missing field %q in this %s literal", f.Name, demangle(n.TypeName))
				}
			}
		}
		if len(sd.TypeParams) > 0 {
			args := make([]ast.Type, len(sd.TypeParams))
			complete := true
			inScope := c.typeParamsInScope()
			for i, tp := range sd.TypeParams {
				if v, ok := sub[tp]; ok && elemlessArray(v) && openArg {
					args[i] = v
				} else if ok && elemlessArray(v) {
					// An empty array literal gives no element type, as for E020.
					if !unknown {
						c.errE040StructUninferred(n.P, tp, sd.Name)
					}
					complete = false
					continue
				} else if ok {
					args[i] = v
				} else if n.Base != nil && i < len(baseArgs) {
					args[i] = baseArgs[i]
				} else if v, ok := litArgs[tp]; ok {
					args[i] = v
				} else if openLet && n.Base == nil && onlyOpenFieldsName(sd, tp, n.Fields, openField) {
					// A later use of the local gives the type argument.
					args[i] = ast.UnboundType{}
					continue
				} else {
					if !unknown {
						c.errE040StructUninferred(n.P, tp, sd.Name)
					}
					complete = false
					continue
				}
				if _, escaped := paramTypeNotIn(args[i], inScope); escaped {
					c.errE040StructUninferred(n.P, tp, sd.Name)
					complete = false
				}
			}
			if complete && !clashed {
				for _, f := range n.Fields {
					if ft, ok := fieldT[f.Name]; ok && containsParamType(ft) {
						want := substituteType(ft, sub)
						if got := c.numericTypes[f.Value]; integralAtFloat(got, want) {
							c.errfCode(f.Value.Pos(), "E043", "field %q: expected %s, got %s", f.Name, want, got)
							clashed = true
							continue
						}
						c.settleNumeric(f.Value, want)
						if got, _ := c.keptIntCallType(f.Value, want, c.polymorphicIntDefault()); got != nil {
							c.errfCode(f.Value.Pos(), "E043", "field %q: expected %s, got %s%s", f.Name, f64Floats(want), got, assignHint(want, got))
							clashed = true
						} else {
							c.promoteIntLiterals(f.Value, want)
						}
					}
				}
				if clashed {
					return nil
				}
				n.TypeArgs = args
				if slices.ContainsFunc(args, holdsPolymorphicNumeric) {
					// A later use can settle a local in a field.
					c.onLitSettled = append(c.onLitSettled, func() {
						for _, f := range n.Fields {
							c.retypeLitStruct(n, f.Name)
						}
					})
				}
				c.recordOwnLitType(n, sd, ownSub, baseArgs)
				return ast.StructType{Name: sd.Name, Args: args}
			}
			return nil
		}
		return ast.StructType{Name: sd.Name}
	case *ast.TupleLit:
		hint, _ := c.expectedType.(ast.TupleType)
		c.expectedType = nil
		elems := make([]ast.Type, len(n.Elems))
		typed := true
		for i, e := range n.Elems {
			if i < len(hint.Elems) {
				c.expectedType = hint.Elems[i]
			}
			elems[i] = c.checkExpr(e, s)
			c.expectedType = nil
			typed = typed && elems[i] != nil
		}
		if !typed {
			return nil
		}
		c.lanesContained(ast.TupleType{Elems: elems}, n.P)
		return ast.TupleType{Elems: elems}
	case *ast.MapLit:
		c.needCoreMap(n.P)
		var keyType ast.Type = ast.NumberType{}
		var valueType ast.Type = ast.NumberType{}
		// An annotation that the first entry fits gives the entry types.
		// Otherwise the first entry gives them.
		hint, _ := c.expectedType.(ast.StructType)
		c.expectedType = nil
		annotated := hint.Name == "Map" && len(hint.Args) == 2 && !containsParamType(hint)
		keys, values := mapLitColumns(n)
		var keyJoin, valueJoin openValues
		if !annotated {
			keyJoin = c.openJoin(keys, s)
			valueJoin = c.openJoin(values, s)
		}
		if len(n.Entries) > 0 {
			var kt, vt ast.Type
			if annotated {
				kt, vt = c.checkMapEntry(n.Entries[0], hint.Args[0], hint.Args[1], s)
				annotated = kt != nil && vt != nil && ast.Equal(kt, hint.Args[0]) && ast.Equal(vt, hint.Args[1])
			} else {
				kt = c.wideLiteralDefault(n.Entries[0].Key, c.postSettleType(n.Entries[0].Key, c.checkExpr(n.Entries[0].Key, s)))
				vt = c.wideLiteralDefault(n.Entries[0].Value, c.postSettleType(n.Entries[0].Value, c.checkExpr(n.Entries[0].Value, s)))
			}
			if kt != nil {
				keyType = kt
			}
			if vt != nil {
				valueType = vt
			}
			if msg := c.mapKeyTypeError(keyType); msg != "" && !holdsOpenCallResult(keyType) {
				c.errfCode(n.Entries[0].Key.Pos(), "E045", "%s", msg)
			}
			if _, void := valueType.(ast.VoidType); void {
				c.errfCode(n.Entries[0].Value.Pos(), "E045", "%s", MapVoidValue)
			}
		}
		openKey := holdsOpenCallResult(keyType)
		for i, ent := range n.Entries {
			kt, vt := keyType, valueType
			if i > 0 && annotated {
				kt, vt = c.checkMapEntry(ent, keyType, valueType, s)
			} else if i > 0 {
				kt = c.checkExpr(ent.Key, s)
				vt = c.checkExpr(ent.Value, s)
			}
			// A typed entry gives the type of a column that an open call began.
			if kt != nil && holdsOpenCallResult(keyType) && !holdsOpenCallResult(kt) {
				keyType = kt
			}
			if vt != nil && holdsOpenCallResult(valueType) && !holdsOpenCallResult(vt) {
				valueType = vt
			}
			c.settleNumeric(ent.Key, keyType)
			c.settleNumeric(ent.Value, valueType)
			kt = c.mapColumnType(ent.Key, c.postSettleType(ent.Key, kt), keyType)
			vt = c.mapColumnType(ent.Value, c.postSettleType(ent.Value, vt), valueType)
			if kt != nil && !holdsOpenCallResult(kt) && !ast.Equal(kt, keyType) {
				c.errfCode(ent.Key.Pos(), "E045", "map key type %s, expected %s", kt, keyType)
			}
			if vt != nil && !holdsOpenCallResult(vt) && !ast.Equal(vt, valueType) {
				c.errfCode(ent.Value.Pos(), "E045", "map value type %s, expected %s", vt, valueType)
			}
		}
		if openKey && !holdsOpenCallResult(keyType) {
			if msg := c.mapKeyTypeError(keyType); msg != "" {
				c.errfCode(n.Entries[0].Key.Pos(), "E045", "%s", msg)
			}
		}
		keySettled := c.settleJoin(keyJoin, keys, keyType)
		if !c.settleJoin(valueJoin, values, valueType) || !keySettled {
			return nil
		}
		if len(n.Entries) == 0 {
			return ast.StructType{Name: "Map"}
		}
		n.KeyType = keyType
		n.ValueType = valueType
		return ast.StructType{Name: "Map", Args: []ast.Type{keyType, valueType}}
	case *ast.FieldAccess:
		if tid, ok := n.Target.(*ast.Ident); ok {
			if _, shadowed := c.identValueBinding(tid.Name, s); !shadowed && c.info.Enums[tid.Name] != nil {
				if vr, ok, _ := c.resolveVariant(n.Field, tid.Name); ok {
					if len(vr.payloads) > 0 {
						en := c.enumHintName(tid.Name)
						c.errfCode(n.P, "E036", "variant %s.%s expects %d payload argument(s); call it as %s.%s(...)",
							en, n.Field, len(vr.payloads), en, n.Field)
						return nil
					}
					c.recordEnumConstruction(n, vr, ast.EnumType{Name: vr.enumName}, nil, c.expectedType)
					return ast.EnumType{Name: vr.enumName}
				}
				c.errfCode(n.P, "E036", "enum %s has no variant %q", c.enumHintName(tid.Name), n.Field)
				return nil
			}
		}
		// The type that the field must have is not the type of its object.
		c.expectedType = c.stepFieldHint(n, c.expectedType, s)
		c.markReadJoins(n.Target, s)
		ft := c.fieldAccessType(n, s, c.checkExpr(n.Target, s))
		c.noteLitField(n, ft, s)
		return ft
	}
	return nil
}

func (c *checker) receiverType(e ast.Expr, s *scope) ast.Type {
	if c.typedRecv != nil && c.typedRecv == e {
		t := c.typedRecvType
		c.typedRecv, c.typedRecvType = nil, nil
		return t
	}
	t := c.checkExpr(e, s)
	if c.quietOpenReceiver(e) {
		return nil
	}
	return t
}

func (c *checker) fieldAccessType(n *ast.FieldAccess, s *scope, tt ast.Type) ast.Type {
	if tup, ok := tt.(ast.TupleType); ok {
		idx, err := strconv.Atoi(n.Field)
		if err != nil || idx < 0 {
			c.errfCode(n.P, "E046", "tuple field access requires a numeric index, got %q", n.Field)
			return nil
		}
		if idx >= len(tup.Elems) {
			c.errfCode(n.P, "E046", "tuple has %d elements; index %d is out of range", len(tup.Elems), idx)
			return nil
		}
		for i, elem := range tup.Elems {
			// No use of the read gives the type of another part.
			if i != idx && holdsOpenArrayPart(elem) && !readsLocal(n.Target) {
				c.errOpenArray(n.Target.Pos())
				return nil
			}
		}
		return tup.Elems[idx]
	}
	st, ok := tt.(ast.StructType)
	if !ok {
		if tt != nil {
			if tn, ok := receiverNamespace(tt); ok && (len(c.methodsOn(tn)) > 0 || len(stdlibMethodIndex[tn]) > 0) {
				c.errUnknownMethod(n, tn, tt)
				return nil
			}
			c.errfCode(n.P, "E043", "field access on non-struct value of type %s", tt)
		}
		return nil
	}
	sd := c.info.Structs[st.Name]
	if sd == nil {
		if !mentionsUnresolvedQualifier(st) {
			c.errfCode(n.P, "E043", "cannot find struct %q in this scope", demangle(st.Name))
		}
		return nil
	}
	for _, f := range sd.Fields {
		if f.Name == n.Field {
			c.checkOpaqueAccess(sd, n.P, "access a field of")
			if len(sd.TypeParams) > 0 && len(st.Args) == len(sd.TypeParams) {
				sub := make(map[string]ast.Type, len(sd.TypeParams))
				for i, tp := range sd.TypeParams {
					sub[tp] = st.Args[i]
				}
				return substituteType(f.Type, sub)
			}
			return f.Type
		}
	}
	if builtinBoxMaker(st.Name) != "" {
		c.errUnknownMethod(n, st.Name, tt)
		return nil
	}
	var declared []string
	if !c.opaqueElsewhere(sd) {
		for _, df := range sd.Fields {
			declared = append(declared, df.Name)
		}
	}
	prefix := st.Name + "."
	var methodNames []string
	for key, mangled := range c.info.Methods {
		if strings.HasPrefix(key, prefix) && c.methodVisibleHere(mangled) {
			methodNames = append(methodNames, key[len(prefix):])
		}
	}
	sort.Strings(methodNames)
	declared = append(declared, methodNames...)
	c.errUnknownMember(n.P, n.FieldPos, st.Name, "field or method", n.Field, declared)
	return nil
}

func (c *checker) requireInteger(p ast.Position, t ast.Type, op string) {
	if t == nil {
		return
	}
	if _, ok := t.(ast.NumberType); !ok {
		c.errfCode(p, "E009", "operator %q requires an integer type, got %s", op, t)
	}
}

func isRuntimeGenericStruct(name string) bool {
	// Map uses one struct and helper set across all (K, V) via a
	return name == "Map" || name == "Cell"
}

func (c *checker) stampStructTypeArgs(e ast.Expr, dst ast.Type) {
	dStruct, ok := dst.(ast.StructType)
	if !ok || len(dStruct.Args) == 0 {
		return
	}
	call, ok := e.(*ast.Call)
	if !ok || len(call.TypeArgs) > 0 {
		return
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok {
		return
	}
	if sig, ok := c.info.FuncSigs[id.Name]; ok {
		if rs, ok := sig.Result.(ast.StructType); ok && rs.Name == dStruct.Name && len(rs.Args) == 0 {
			call.TypeArgs = dStruct.Args
		}
	}
}

func takeWrittenTypeArgs(n *ast.Call, prior []ast.Type) []ast.Type {
	if prior != nil || !n.TypeArgsWritten || len(n.TypeArgs) == 0 {
		return prior
	}
	return append([]ast.Type(nil), n.TypeArgs...)
}

func destEnumArgs(dst ast.Type, name string, want int) []ast.Type {
	et, ok := dst.(ast.EnumType)
	if !ok || et.Name != name || len(et.Args) != want {
		return nil
	}
	return et.Args
}

func (c *checker) refineCallTypeArgsFromDest(e ast.Expr, dst ast.Type) {
	if e == nil || dst == nil {
		return
	}
	switch x := e.(type) {
	case *ast.Call:
		c.refineSingleCallTypeArgs(x, dst)
	case *ast.IfExpr:
		c.refineCallTypeArgsFromDest(x.Then, dst)
		c.refineCallTypeArgsFromDest(x.Else, dst)
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			if arm != nil {
				c.refineCallTypeArgsFromDest(arm.Body, dst)
			}
		}
	case *ast.TryOp:
		if want := c.tryOperandWant(dst); want != nil {
			c.refineCallTypeArgsFromDest(x.Inner, want)
		}
	}
}

func (c *checker) refineSingleCallTypeArgs(call *ast.Call, dst ast.Type) {
	id, ok := call.Callee.(*ast.Ident)
	if !ok || c.shadowedGenericCalls[call] {
		return
	}
	fn, isGen := c.info.GenericFuncs[id.Name]
	if !isGen || len(fn.TypeParams) == 0 {
		return
	}
	if len(call.TypeArgs) == 0 {
		sub := make(map[string]ast.Type, len(fn.TypeParams))
		refineParamSubFromDest(fn.ReturnType, dst, sub)
		args := make([]ast.Type, len(fn.TypeParams))
		for i, tp := range fn.TypeParams {
			v, ok := sub[tp]
			if !ok || v == nil {
				return
			}
			args[i] = v
		}
		call.TypeArgs = args
		return
	}
	if len(call.TypeArgs) != len(fn.TypeParams) {
		return
	}
	sub := make(map[string]ast.Type, len(fn.TypeParams))
	for i, tp := range fn.TypeParams {
		sub[tp] = call.TypeArgs[i]
	}
	before := maps.Clone(sub)
	refineParamSubFromDest(fn.ReturnType, dst, sub)
	c.keepIntegerLocalParts(fn, call, before, sub)
	given := make(map[string]ast.Type, len(fn.TypeParams))
	refineParamSubFromDest(fn.ReturnType, dst, given)
	for i, tp := range fn.TypeParams {
		if v, ok := sub[tp]; ok {
			// An open integer is equal to i32, so the destination settles the
			// composite here. Its literals must fit.
			if d := given[tp]; d != nil && isCompositeType(d) && ast.Equal(v, d) && holdsPolymorphicNumeric(v) && !holdsPolymorphicNumeric(d) {
				c.settleCompositeTypeArg(fn, call, tp, d)
				for j, p := range fn.Params {
					if pt, ok := p.Type.(ast.ParamType); ok && pt.Name == tp && j < len(call.Args) {
						c.refineCallTypeArgsFromDest(call.Args[j], d)
					}
				}
				v = d
			}
			call.TypeArgs[i] = v
		}
	}
}

// keepIntegerLocalParts undoes each binding that the destination of call
// made a float where an integer local in an argument gives an integer.
func (c *checker) keepIntegerLocalParts(fn *ast.FuncDecl, call *ast.Call, before, sub map[string]ast.Type) {
	for tp, was := range before {
		if now := sub[tp]; intPartToFloat(was, now) && !c.openCompositeTypeArg(fn, call, tp, was, now) {
			sub[tp] = was
		}
	}
}

// intPartToFloat is true when want has a float where have has an integer.
func intPartToFloat(have, want ast.Type) bool {
	paths, ok := numberPartPaths(have, want, nil)
	if !ok {
		return false
	}
	for _, path := range paths {
		if _, ints := typeAt(have, path).(ast.NumberType); ints && isFloat(typeAt(want, path)) {
			return true
		}
	}
	return false
}

func refineParamSubFromDest(src, dst ast.Type, sub map[string]ast.Type) {
	if src == nil || dst == nil {
		return
	}
	switch s := src.(type) {
	case ast.ParamType:
		existing, has := sub[s.Name]
		if !has {
			sub[s.Name] = dst
			return
		}
		if betterRefinement(existing, dst) {
			sub[s.Name] = dst
		}
	case ast.EnumType:
		dEnum, dok := dst.(ast.EnumType)
		if !dok || dEnum.Name != s.Name {
			return
		}
		n := len(s.Args)
		if len(dEnum.Args) < n {
			n = len(dEnum.Args)
		}
		for i := 0; i < n; i++ {
			refineParamSubFromDest(s.Args[i], dEnum.Args[i], sub)
		}
	case ast.StructType:
		dStruct, dok := dst.(ast.StructType)
		if !dok || dStruct.Name != s.Name {
			return
		}
		n := len(s.Args)
		if len(dStruct.Args) < n {
			n = len(dStruct.Args)
		}
		for i := 0; i < n; i++ {
			refineParamSubFromDest(s.Args[i], dStruct.Args[i], sub)
		}
	case ast.ArrayType:
		if dArr, ok := dst.(ast.ArrayType); ok {
			refineParamSubFromDest(s.Elem, dArr.Elem, sub)
		}
	case ast.SliceType:
		if dSlice, ok := dst.(ast.SliceType); ok {
			refineParamSubFromDest(s.Elem, dSlice.Elem, sub)
		}
	case ast.TupleType:
		dTup, dok := dst.(ast.TupleType)
		if !dok || len(dTup.Elems) != len(s.Elems) {
			return
		}
		for i := range s.Elems {
			refineParamSubFromDest(s.Elems[i], dTup.Elems[i], sub)
		}
	case *ast.FuncType:
		dFn, dok := dst.(*ast.FuncType)
		if !dok || len(dFn.Params) != len(s.Params) {
			return
		}
		for i := range s.Params {
			refineParamSubFromDest(s.Params[i], dFn.Params[i], sub)
		}
		refineParamSubFromDest(s.Result, dFn.Result, sub)
	}
}

func betterRefinement(existing, candidate ast.Type) bool {
	if existing == nil {
		return candidate != nil
	}
	switch e := existing.(type) {
	case ast.EnumType:
		c, ok := candidate.(ast.EnumType)
		if !ok || c.Name != e.Name {
			return false
		}
		merged, ok := mergeEnumInference(e, c)
		return ok && !ast.Equal(e, merged) && ast.Equal(c, merged)
	case ast.StructType:
		c, ok := candidate.(ast.StructType)
		if !ok || c.Name != e.Name {
			return false
		}
		return len(e.Args) < len(c.Args)
	case ast.ArrayType, ast.TupleType:
		if reflect.TypeOf(existing) != reflect.TypeOf(candidate) {
			return false
		}
		have, give := typeChildren(existing), typeChildren(candidate)
		if len(have) != len(give) {
			return false
		}
		better := false
		for i, h := range have {
			if h != nil && give[i] != nil && ast.Equal(h, give[i]) {
				continue
			}
			if !betterRefinement(h, give[i]) {
				return false
			}
			better = true
		}
		return better
	}
	return false
}

// armReadsIntLitLocal reports whether an arm of the value if or match e
// reads an integer literal local.
// settleScalarBranch settles arm, a branch of a value if or match. Past the
// place rule, a float hint comes from the branches, so a value nested in arm
// is a branch too, and a literal local there reads as a float.
func (c *checker) settleScalarBranch(arm ast.Expr, hint ast.Type) {
	if !isFloat(hint) {
		c.settleArm(arm, hint)
		return
	}
	for _, leaf := range valueLeaves(arm) {
		c.settleArm(leaf, hint)
	}
}

func (c *checker) armReadsIntLitLocal(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.IfExpr:
		return c.readsIntLitLocal(x.Then) || c.readsIntLitLocal(x.Else)
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			if arm != nil && c.readsIntLitLocal(arm.Body) {
				return true
			}
		}
	}
	return false
}

func (c *checker) readsIntLitLocal(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return c.litIdents[x] != nil
	case *ast.Unary:
		return c.readsIntLitLocal(x.Operand)
	case *ast.Binary:
		return c.readsIntLitLocal(x.Left) || c.readsIntLitLocal(x.Right)
	case *ast.BlockExpr:
		return x.Tail != nil && c.readsIntLitLocal(x.Tail)
	case *ast.FieldAccess, *ast.Index, *ast.TryOp:
		locals, open := c.litTreeLocals(e, nil)
		_, call := readRoot(e).(*ast.Call)
		return open && len(locals) > 0 && (call && firstLocal(locals) != nil || c.readsLiteralPart(e))
	case *ast.Call:
		locals, open := c.litTreeLocals(e, nil)
		return open && firstLocal(locals) != nil
	}
	return c.armReadsIntLitLocal(e)
}

func (c *checker) recordArmJoin(e ast.Expr, join ast.Type) {
	if c.armJoins == nil {
		c.armJoins = map[ast.Expr]ast.Type{}
	}
	c.armJoins[e] = join
}

// settleCompositeArm settles arm, a branch of the value if or match e, to
// hint. A composite place does not make a part of a literal local a float:
// only a part that the branches agree is a float reads as one.
func (c *checker) settleCompositeArm(e, arm ast.Expr, hint ast.Type) {
	for _, leaf := range valueLeaves(arm) {
		c.settleCompositeLeaf(e, leaf, hint)
	}
}

// readsIntArrayMadeFloat reports whether arm yields an integer literal local,
// or a part of one, with an integer part inside an array that join makes a
// float. The local can be an element of an array literal that arm yields. A branch can
// rebuild a tuple, but a stored array keeps its element type.
func (c *checker) readsIntArrayMadeFloat(arm ast.Expr, join ast.Type) bool {
	for _, leaf := range valueLeaves(arm) {
		if c.leafIntArrayMadeFloat(leaf, join, false) {
			return true
		}
	}
	return false
}

// leafIntArrayMadeFloat is readsIntArrayMadeFloat for one value leaf. An
// element of an array literal leaf is inside an array, as inArray marks.
func (c *checker) leafIntArrayMadeFloat(leaf ast.Expr, join ast.Type, inArray bool) bool {
	if al, ok := leaf.(*ast.ArrayLit); ok {
		ja, ok := join.(ast.ArrayType)
		if !ok {
			return false
		}
		for _, el := range al.Elems {
			for _, part := range valueLeaves(el) {
				if c.leafIntArrayMadeFloat(part, ja.Elem, true) {
					return true
				}
			}
		}
		return false
	}
	if inArray && c.partIntLocalMadeFloat(leaf, join) {
		return true
	}
	id, base := c.litPlacePath(leaf)
	if id == nil || c.litCompositeReads[id] == nil {
		return false
	}
	decl := c.litCompositeReads[id]
	read := typeAt(decl.Type, base)
	madeFloat := func(ll *litLocal, path []int) bool {
		if ll == nil || ll.float || len(path) < len(base) || !slices.Equal(path[:len(base)], base) {
			return false
		}
		rel := path[len(base):]
		return (inArray || pathCrossesStored(read, rel)) && isFloat(typeAt(join, rel))
	}
	if inArray && read != nil && c.openEnumLocals[decl] != nil && intPartToFloat(read, join) {
		return true
	}
	for _, ll := range c.litNestedOf[decl] {
		if madeFloat(ll, ll.path) {
			return true
		}
	}
	for i, ll := range c.litCompositeOf[decl] {
		if madeFloat(ll, []int{i}) {
			return true
		}
	}
	return false
}

// partIntLocalMadeFloat reports whether part, inside an array literal, reads
// an integer literal local where join is a float. A tuple literal or a variant
// call in the array is not built again either.
func (c *checker) partIntLocalMadeFloat(part ast.Expr, join ast.Type) bool {
	switch x := part.(type) {
	case *ast.TupleLit:
		jt, ok := join.(ast.TupleType)
		if !ok || len(jt.Elems) != len(x.Elems) {
			return false
		}
		for i, el := range x.Elems {
			for _, leaf := range valueLeaves(el) {
				if c.leafIntArrayMadeFloat(leaf, jt.Elems[i], true) {
					return true
				}
			}
		}
		return false
	case *ast.Call:
		if construction, ok := c.info.EnumConstructions[x]; ok {
			joins := c.payloadJoins(construction, join)
			for i, a := range x.Args {
				if i >= len(joins) || joins[i] == nil {
					continue
				}
				for _, leaf := range valueLeaves(a) {
					if c.leafIntArrayMadeFloat(leaf, joins[i], true) {
						return true
					}
				}
			}
			return false
		}
	}
	return isFloat(join) && c.readsIntLitLocal(part)
}

// keptIntsType is join with i32 at each float part that part builds from an
// integer literal local.
func (c *checker) keptIntsType(part ast.Expr, join ast.Type) ast.Type {
	switch x := part.(type) {
	case *ast.BlockExpr:
		if x.Tail != nil {
			return c.keptIntsType(x.Tail, join)
		}
	case *ast.ArrayLit:
		ja, ok := join.(ast.ArrayType)
		if !ok {
			return join
		}
		for _, el := range x.Elems {
			if t := c.keptIntsType(el, ja.Elem); !ast.Equal(t, ja.Elem) {
				ja.Elem = t
				return ja
			}
		}
		return ja
	case *ast.TupleLit:
		jt, ok := join.(ast.TupleType)
		if !ok || len(jt.Elems) != len(x.Elems) {
			return join
		}
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			elems[i] = c.keptIntsType(el, jt.Elems[i])
		}
		return ast.TupleType{Elems: elems}
	case *ast.Call:
		construction, ok := c.info.EnumConstructions[x]
		je, isEnum := join.(ast.EnumType)
		ed := c.info.Enums[construction.Type.Name]
		if !ok || !isEnum || ed == nil || len(je.Args) != len(ed.TypeParams) {
			return join
		}
		joins := c.payloadJoins(construction, join)
		args := slices.Clone(je.Args)
		for i, typ := range ed.Variants[construction.VariantIndex].Payloads {
			p, isParam := typ.(ast.ParamType)
			if !isParam || i >= len(x.Args) || joins[i] == nil {
				continue
			}
			if k := slices.Index(ed.TypeParams, p.Name); k >= 0 {
				args[k] = c.keptIntsType(x.Args[i], joins[i])
			}
		}
		je.Args = args
		return je
	}
	if isFloat(join) && c.readsIntLitLocal(part) {
		return ast.NumberType{Width: 32, Signed: true}
	}
	return join
}

// elemReadsIntMadeFloat reports whether el, an element of type have, reads an
// integer literal local, or a part of one, that join makes a float.
func (c *checker) elemReadsIntMadeFloat(el ast.Expr, have, join ast.Type) bool {
	if have == nil || !intPartToFloat(have, join) {
		return false
	}
	for _, leaf := range valueLeaves(el) {
		if c.leafIntArrayMadeFloat(leaf, join, true) {
			return true
		}
	}
	return false
}

// openEnumJoin is the type that a and b share when one of them leaves a type
// argument open, such as None, and no integer of either becomes a float. It
// is nil when there is no such type.
func openEnumJoin(a, b ast.Type) ast.Type {
	if !openEnumArg(a) && !openEnumArg(b) {
		return nil
	}
	joined := unifyIfArms(a, b)
	if joined == nil || intPartToFloat(a, joined) || intPartToFloat(b, joined) {
		return nil
	}
	return joined
}

// fillOpenReceiver checks the struct literal recv again at the receiver type
// want of its method call, when its own type t has a bare enum that the
// arguments of the call gave type arguments, as in `Box { v: None }.put(o)`.
func (c *checker) fillOpenReceiver(recv ast.Expr, t, want ast.Type, s *scope) {
	if _, lit := recv.(*ast.StructLit); !lit || !c.holdsBareEnum(t) || containsParamType(want) || ast.Equal(t, want) || !c.openValue(recv, s) {
		return
	}
	hint := c.expectedType
	c.expectedType = want
	c.checkExpr(recv, s)
	c.expectedType = hint
	c.settleNumeric(recv, want)
}

// fillOpenOperand checks the operand e again at the type of the operand from
// when its own type t leaves a type argument open, as `None` in `None == o`.
// It gives the types of e and from.
func (c *checker) fillOpenOperand(e ast.Expr, t ast.Type, from ast.Expr, other ast.Type, s *scope) (ast.Type, ast.Type) {
	call, _, _ := c.genericCallProjection(e)
	if (composedLiteral(e) || call == e && isCompositeType(t) && openPartsTake(t, other) && !c.readsLitLocal(call)) && !ast.Equal(t, other) && !c.holdsOpenPart(t) && !c.holdsOpenPart(other) && sameButNumbers(t, other) &&
		!c.floatLiteralAtInteger(from, other, t, s) && !c.floatLiteralAtInteger(e, t, other, s) {
		// The numbers in the literal take the widths of the other operand.
		given := other
		other = fillOpenNumbers(other, t)
		if wide := c.widenCompositeByLiterals(other, e, from); wide != nil {
			// A part that is open in the two operands takes the width of its widest literal.
			other = wide
			c.settleNumeric(from, wide)
			given = c.postSettleType(from, given)
		}
		other = defaultIntegerParts(other)
		c.promoteIntLiterals(e, other)
		c.expectedType = other
		c.setElemHintFor(e, other)
		took := c.checkExpr(e, s)
		c.expectedType = nil
		c.elemHint = nil
		c.settleNumeric(e, other)
		if took = c.postSettleType(e, took); took != nil {
			return took, given
		}
		return t, given
	}
	if isUnbound(t) || !c.holdsOpenPart(t) || c.holdsOpenPart(other) {
		return t, other
	}
	if filled, ok := c.fillOpenEnums(t, other); !ok || !ast.Equal(filled, other) {
		return t, other
	}
	if al, ok := e.(*ast.ArrayLit); ok && len(al.Elems) == 0 {
		al.ElemType = other.(ast.ArrayType).Elem
		return other, other
	}
	c.expectedType = other
	c.setElemHintFor(e, other)
	c.checkExpr(e, s)
	c.expectedType = nil
	c.elemHint = nil
	c.refineCallTypeArgsFromDest(e, other)
	return other, other
}

// settleCompositeOperand gives the open number parts of the literal local that
// e reads the types of the other operand, such as `t` in `t == u` with
// `u: (bool, i64)`. It gives the new type of e.
func (c *checker) settleCompositeOperand(e ast.Expr, t, other ast.Type) ast.Type {
	if t == nil || other == nil || !isCompositeType(t) || ast.Equal(t, other) || !sameButNumbers(t, other) || !c.openCompositeRead(e) {
		return t
	}
	c.settleNumeric(e, other)
	return c.postSettleType(e, t)
}

func isTuple(t ast.Type) bool {
	_, ok := t.(ast.TupleType)
	return ok
}

// composedLiteral reports a tuple, a struct, an array or a variant written in place.
func composedLiteral(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.TupleLit, *ast.StructLit, *ast.ArrayLit:
		return true
	case *ast.Call:
		return x.IsVariantCall
	}
	return false
}

// sameButNumbers reports whether a and b differ only in the types of numbers.
func sameButNumbers(a, b ast.Type) bool {
	if (isInteger(a) || isFloat(a)) && (isInteger(b) || isFloat(b)) {
		return true
	}
	xs, ys := []ast.Type(nil), []ast.Type(nil)
	switch x := a.(type) {
	case ast.TupleType:
		y, ok := b.(ast.TupleType)
		if !ok {
			return false
		}
		xs, ys = x.Elems, y.Elems
	case ast.StructType:
		y, ok := b.(ast.StructType)
		if !ok || x.Name != y.Name {
			return false
		}
		xs, ys = x.Args, y.Args
	case ast.EnumType:
		y, ok := b.(ast.EnumType)
		if !ok || x.Name != y.Name {
			return false
		}
		xs, ys = x.Args, y.Args
	case ast.ArrayType:
		y, ok := b.(ast.ArrayType)
		return ok && sameButNumbers(x.Elem, y.Elem)
	default:
		return ast.Equal(a, b)
	}
	return slices.EqualFunc(xs, ys, sameButNumbers)
}

// floatLiteralAtInteger reports whether e, of the type t, holds a float literal
// where want has an integer. That literal has no type to give to the integer.
func (c *checker) floatLiteralAtInteger(e ast.Expr, t, want ast.Type, s *scope) bool {
	if ast.Equal(t, want) {
		return false
	}
	if isInteger(want) && isFloat(t) && bareFloatLiteral(e) {
		return true
	}
	each := func(es []ast.Expr, ts, wants []ast.Type) bool {
		if len(es) != len(ts) || len(ts) != len(wants) {
			return false
		}
		for i, part := range es {
			if c.floatLiteralAtInteger(part, ts[i], wants[i], s) {
				return true
			}
		}
		return false
	}
	switch x := e.(type) {
	case *ast.TupleLit:
		tt, isTuple := t.(ast.TupleType)
		wt, wantsTuple := want.(ast.TupleType)
		return isTuple && wantsTuple && each(x.Elems, tt.Elems, wt.Elems)
	case *ast.ArrayLit:
		at, isArray := t.(ast.ArrayType)
		wt, wantsArray := want.(ast.ArrayType)
		return isArray && wantsArray && slices.ContainsFunc(x.Elems, func(el ast.Expr) bool {
			return c.floatLiteralAtInteger(el, at.Elem, wt.Elem, s)
		})
	case *ast.StructLit:
		return !x.TypeArgsWritten && slices.ContainsFunc(x.Fields, func(f ast.FieldInit) bool {
			ft, wt := c.declaredFieldType(t, f.Name), c.declaredFieldType(want, f.Name)
			return ft != nil && wt != nil && c.floatLiteralAtInteger(f.Value, ft, wt, s)
		})
	case *ast.Call:
		if id, ok := x.Callee.(*ast.Ident); ok && x.IsVariantCall {
			et, isEnum := t.(ast.EnumType)
			wt, wantsEnum := want.(ast.EnumType)
			if !isEnum || !wantsEnum {
				return false
			}
			ts, _ := c.variantPayloadsAt(et, id.Name)
			wants, _ := c.variantPayloadsAt(wt, id.Name)
			return each(x.Args, ts, wants)
		}
		call, fn, _ := c.genericCallProjection(x)
		if call == nil {
			return false
		}
		have, wanted := map[string]ast.Type{}, map[string]ast.Type{}
		if !c.unifyType(fn.ReturnType, t, have) || !c.unifyType(fn.ReturnType, want, wanted) {
			return false
		}
		for i, p := range fn.Params[:min(len(fn.Params), len(x.Args))] {
			if c.floatLiteralAtInteger(x.Args[i], substituteType(p.Type, have), substituteType(p.Type, wanted), s) {
				return true
			}
		}
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		return slices.ContainsFunc(valueLeaves(x), func(leaf ast.Expr) bool {
			return leaf != e && c.floatLiteralAtInteger(leaf, t, want, s)
		})
	}
	return false
}

// bareFloatLiteral reports a float literal, its negation, or arithmetic over
// number literals with a float in it.
func bareFloatLiteral(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.FloatLit:
		return true
	case *ast.Unary:
		return (x.Op == "-" || x.Op == "+") && bareFloatLiteral(x.Operand)
	case *ast.Binary:
		_, leftInt := x.Left.(*ast.NumberLit)
		_, rightInt := x.Right.(*ast.NumberLit)
		left, right := bareFloatLiteral(x.Left), bareFloatLiteral(x.Right)
		return (left || right) && (left || leftInt) && (right || rightInt)
	}
	return false
}

func (c *checker) holdsOpenPart(t ast.Type) bool {
	return c.holdsOpenEnum(t) || holdsOpenArrayPart(t)
}

// joinsAtOpenPart reports whether t takes a part from the type of another
// argument. A struct with an unbound type argument is the result of an open
// call, and its use gives that argument.
func (c *checker) joinsAtOpenPart(t ast.Type) bool {
	if st, ok := t.(ast.StructType); ok && slices.ContainsFunc(st.Args, isUnbound) {
		return false
	}
	return c.holdsOpenPart(t)
}

func openEnumArg(t ast.Type) bool {
	et, ok := t.(ast.EnumType)
	return ok && len(et.Args) == 0 || holdsUnboundEnumArg(t)
}

// elemsKeepIntegers reports each element of an array literal whose type
// differs from the type of the first element, when an element reads an
// integer literal local that join would make a float. Such an element has
// the type of its local.
// The result is the type of the first element, or nil when no element reads
// such a local.
func (c *checker) elemsKeepIntegers(elems []ast.Expr, types []ast.Type, join ast.Type) ast.Type {
	own := slices.Clone(types)
	kept := false
	for i, el := range elems {
		if c.elemReadsIntMadeFloat(el, types[i], join) {
			if t := c.armOwnType(el); t != nil {
				own[i] = t
			}
			kept = true
		}
	}
	if c.structArgsKeptIntegers(join, elems...) {
		kept = true
		for i, el := range elems {
			own[i] = c.armTypeAfterKeep(el, own[i])
		}
	}
	if !kept || own[0] == nil {
		return nil
	}
	first := own[0]
	for i, t := range own[1:] {
		if t == nil || ast.Equal(t, first) {
			continue
		}
		if joined := openEnumJoin(first, t); joined != nil {
			first = joined
			continue
		}
		want, got := first, t
		if holdsPolymorphicNumeric(types[0]) && ast.Equal(first, own[0]) {
			want = types[0]
		}
		if holdsPolymorphicNumeric(types[i+1]) {
			got = types[i+1]
		}
		c.errMixedElem(elems[0], elems[i+1], want, got)
	}
	return first
}

// structArgsKeptIntegers gives each open integer type argument of a struct
// literal local that an arm yields its default width when only the join makes
// it a float. A place does not make a part of a struct local a float. It
// reports whether there is such a local.
func (c *checker) structArgsKeptIntegers(join ast.Type, arms ...ast.Expr) bool {
	js, ok := join.(ast.StructType)
	if !ok {
		return false
	}
	kept := false
	for _, arm := range arms {
		for _, leaf := range valueLeaves(arm) {
			id, ok := leaf.(*ast.Ident)
			if !ok || c.litCompositeReads[id] == nil {
				continue
			}
			decl := c.litCompositeReads[id]
			if st, ok := decl.Type.(ast.StructType); !ok || st.Name != js.Name {
				continue
			}
			for i, ll := range c.litCompositeOf[decl] {
				if ll != nil && !ll.float && !ll.fixed && i < len(js.Args) && isFloat(js.Args[i]) {
					c.fixLitLocal(ll, ast.NumberType{Width: c.keptStructArgWidth(js.Name, i, arms), Signed: true}, id.P)
					kept = true
				}
			}
		}
	}
	return kept
}

// errFirstKeptArm reports the first arm of a value match whose type is not the
// type of the first arm, where own is the type of an arm body. It gives the
// type of the first arm.
func (c *checker) errFirstKeptArm(n *ast.MatchExpr, want ast.Type, own func(ast.Expr) ast.Type) ast.Type {
	// A match on an enum puts the error at the value of the arm.
	format, atBody := "match arms have incompatible types: %s vs %s", false
	for _, arm := range n.Arms {
		if arm != nil && arm.VariantName != "" && arm.ScalarBinding == "" {
			format, atBody = "match-expression arms differ: %s vs %s", true
		}
	}
	var first ast.Type
	for _, arm := range n.Arms {
		if arm == nil {
			continue
		}
		t := own(arm.Body)
		if first == nil {
			first = t
		} else if !ast.Equal(t, first) {
			pos := arm.P
			if atBody {
				pos = arm.Body.Pos()
			}
			c.errBranches(arm.Body, pos, format, first, t)
			break
		}
	}
	return c.firstArmType(want, first)
}

// firstArmType is the type of a value whose branches do not agree, where t is
// the type of the first branch. It is the type want of the place when the
// first branch fits it.
func (c *checker) firstArmType(want, t ast.Type) ast.Type {
	if want != nil && !containsParamType(want) && c.assignable(want, t) {
		return want
	}
	return defaultLiteralParts(t)
}

// keptStructArgWidth is 64 when a struct literal arm of the struct name gives
// type argument i an integer literal that does not fit i32, and 32 otherwise.
// Such an arm is linked to the struct literal local that the other arm reads.
func (c *checker) keptStructArgWidth(name string, i int, arms []ast.Expr) int {
	sd := c.info.Structs[name]
	if sd == nil || i >= len(sd.TypeParams) {
		return 32
	}
	for _, arm := range arms {
		for _, leaf := range valueLeaves(arm) {
			if sl, ok := leaf.(*ast.StructLit); ok && sl.TypeName == name {
				for _, e := range c.structParamExprs(sd, sd.TypeParams[i], []ast.Expr{sl}) {
					if wideIntegerText(e, false) {
						return 64
					}
				}
			}
		}
	}
	return 32
}

// wideIntegerText reports an integer literal tree, written without a float
// form, that holds a literal outside i32. A float place may already have
// given the literal a float type.
func wideIntegerText(e ast.Expr, negated bool) bool {
	switch x := e.(type) {
	case *ast.NumberLit:
		if strings.ContainsAny(x.Raw, ".eEpP") && !strings.HasPrefix(x.Raw, "0x") {
			return false
		}
		limit := int64(math.MaxInt32)
		if negated {
			limit++
		}
		return x.ExceedsI64 || x.Value > limit || x.Value < math.MinInt32
	case *ast.Unary:
		return (x.Op == "-" || x.Op == "+") && wideIntegerText(x.Operand, negated != (x.Op == "-"))
	case *ast.Binary:
		return wideIntegerText(x.Left, false) || wideIntegerText(x.Right, false)
	}
	return false
}

// armTypeAfterKeep is the type of the struct literal local that arm yields,
// or t when arm yields no such local.
func (c *checker) armTypeAfterKeep(arm ast.Expr, t ast.Type) ast.Type {
	if own := c.armOwnType(arm); own != nil {
		if _, ok := own.(ast.StructType); ok {
			return own
		}
	}
	return t
}

// armOwnType is the declared type of the literal local, or of the part of
// one, that arm yields. An array literal of such locals has the array type.
func (c *checker) armOwnType(arm ast.Expr) ast.Type {
	for _, leaf := range valueLeaves(arm) {
		if id, base := c.litPlacePath(leaf); id != nil && c.litCompositeReads[id] != nil {
			return typeAt(c.litCompositeReads[id].Type, base)
		}
		if al, ok := leaf.(*ast.ArrayLit); ok {
			for _, el := range al.Elems {
				if own := c.armOwnType(el); own != nil {
					return ast.ArrayType{Elem: own}
				}
			}
		}
	}
	return nil
}

// pathCrossesStored reports whether path goes through an array of t, or
// through a struct inside t. A join does not build these again.
func pathCrossesStored(t ast.Type, path []int) bool {
	for i := range path {
		switch t.(type) {
		case ast.ArrayType:
			return true
		case ast.StructType:
			if i > 0 {
				return true
			}
		}
		t = typeAt(t, path[i:i+1])
	}
	return false
}

// valueLeaves is the values that e yields: a block yields its tail, and a
// value if or match yields the values of its branches.
func valueLeaves(e ast.Expr) []ast.Expr {
	switch x := e.(type) {
	case *ast.BlockExpr:
		if x.Tail != nil {
			return valueLeaves(x.Tail)
		}
	case *ast.IfExpr:
		if x.Else == nil {
			return valueLeaves(x.Then)
		}
		return append(valueLeaves(x.Then), valueLeaves(x.Else)...)
	case *ast.MatchExpr:
		var out []ast.Expr
		for _, arm := range x.Arms {
			if arm != nil {
				out = append(out, valueLeaves(arm.Body)...)
			}
		}
		return out
	}
	return []ast.Expr{e}
}

func (c *checker) settleCompositeLeaf(e, arm ast.Expr, hint ast.Type) {
	if id, ok := arm.(*ast.Ident); ok && c.litCompositeReads[id] != nil {
		decl := c.litCompositeReads[id]
		kept := floatPartsOf(hint, c.armJoins[e])
		for _, ll := range c.litNestedOf[decl] {
			c.keepLitPartAnInteger(ll, typeAt(hint, ll.path), typeAt(kept, ll.path), id.P)
		}
		he, _ := hint.(ast.EnumType)
		ke, _ := kept.(ast.EnumType)
		for i, ll := range c.litCompositeOf[decl] {
			if ll != nil && i < len(he.Args) && i < len(ke.Args) {
				c.keepLitPartAnInteger(ll, he.Args[i], ke.Args[i], id.P)
			}
		}
		hint = kept
	}
	c.branchJoin = c.armJoins[e]
	c.settleArm(arm, hint)
}

// keepLitPartAnInteger gives the integer literal part ll its default width
// when only the place, and no branch, makes it a float.
func (c *checker) keepLitPartAnInteger(ll *litLocal, place, kept ast.Type, pos ast.Position) {
	if _, float := place.(ast.FloatType); float && !ll.fixed && !ll.float && !isFloat(kept) {
		c.fixLitLocal(ll, ast.NumberType{Width: 32, Signed: true}, pos)
	}
}

// floatPartsOf is hint with each float part that join does not hold as a
// float replaced by the part of join.
func floatPartsOf(hint, join ast.Type) ast.Type {
	if join == nil {
		return hint
	}
	switch h := hint.(type) {
	case ast.FloatType:
		if isFloat(join) {
			return hint
		}
		return join
	case ast.TupleType:
		j, ok := join.(ast.TupleType)
		if !ok || len(j.Elems) != len(h.Elems) {
			return hint
		}
		elems := make([]ast.Type, len(h.Elems))
		for i := range h.Elems {
			elems[i] = floatPartsOf(h.Elems[i], j.Elems[i])
		}
		return ast.TupleType{Elems: elems}
	case ast.ArrayType:
		j, ok := join.(ast.ArrayType)
		if !ok {
			return hint
		}
		return ast.ArrayType{Elem: floatPartsOf(h.Elem, j.Elem)}
	case ast.EnumType:
		j, ok := join.(ast.EnumType)
		if !ok || j.Name != h.Name || len(j.Args) != len(h.Args) {
			return hint
		}
		args := make([]ast.Type, len(h.Args))
		for i := range h.Args {
			args[i] = floatPartsOf(h.Args[i], j.Args[i])
		}
		return ast.EnumType{Name: h.Name, Args: args}
	}
	return hint
}

// keepSettledArgs is the type arguments of hint, less each polymorphic
// number of hint whose argument in have is settled. A field settle can fix
// a literal local whose link settles the same literal again. A float literal
// part of have does not take an integer part of hint.
func keepSettledArgs(have, hint []ast.Type) []ast.Type {
	args := append([]ast.Type{}, hint...)
	if len(have) != len(args) {
		return args
	}
	for i, a := range args {
		if isPolymorphicNumeric(a) && have[i] != nil && !isPolymorphicNumeric(have[i]) {
			args[i] = have[i]
			continue
		}
		paths, _ := numberPartPaths(have[i], a, nil)
		for _, path := range paths {
			if f, ok := typeAt(have[i], path).(ast.FloatType); ok && f.Polymorphic && isInteger(typeAt(a, path)) {
				args[i] = withTypeAt(args[i], path, f)
			}
		}
	}
	return args
}

func (c *checker) settleNumeric(e ast.Expr, hint ast.Type) {
	if c.unjoined[e] || isFloat(hint) && c.integral(e) {
		return
	}
	branch := c.branchValue
	join := c.branchJoin
	c.branchValue = false
	c.branchJoin = nil
	c.settleOpenLeaves(e, hint)
	c.settleOpenBinders(e, hint)
	c.settleLitRead(e, hint)
	from := c.numericTypes[e]
	if isPolymorphicNumeric(from) {
		from = c.postSettleType(e, from)
	}
	if ast.LosslessWiden(from, hint) {
		if c.numericCasts == nil {
			c.numericCasts = make(map[ast.Expr]*ast.CastExpr)
		}
		c.numericCasts[e] = &ast.CastExpr{P: e.Pos(), Inner: e, Target: hint, InnerType: from}
		return
	}
	if _, ints := from.(ast.NumberType); ints && isFloat(hint) && !branch && c.readsIntLitLocal(e) && !c.armReadsIntLitLocal(e) {
		// An integer local stays an integer. Only a branch reads it as a float.
		if c.keptInts == nil {
			c.keptInts = map[ast.Expr]bool{}
		}
		c.keptInts[e] = true
		return
	}
	if _, ints := from.(ast.NumberType); ints && isFloat(hint) && c.armReadsIntLitLocal(e) {
		// A float place does not make a value if of integers a float.
		c.settleInt(e, c.polymorphicIntDefault(e))
		return
	}
	if isInteger(hint) || isFloat(hint) {
		switch n := e.(type) {
		case *ast.IfExpr:
			c.settleScalarBranch(n.Then, hint)
			c.settleScalarBranch(n.Else, hint)
		case *ast.MatchExpr:
			for _, arm := range n.Arms {
				if arm != nil {
					c.settleScalarBranch(arm.Body, hint)
				}
			}
		}
	}
	if block, ok := e.(*ast.BlockExpr); ok {
		if block.Tail != nil {
			c.settleNumeric(block.Tail, hint)
		}
		return
	}
	if to, ok := e.(*ast.TryOp); ok {
		c.settleTried(to, hint)
		return
	}
	if fa, ok := e.(*ast.FieldAccess); ok {
		if hn, ok := hint.(ast.NumberType); ok && !hn.Polymorphic {
			if ll := c.litFields[fa]; ll != nil {
				c.fixLitLocal(ll, hn, fa.P)
			}
		}
		if hf, ok := hint.(ast.FloatType); ok && !hf.Polymorphic {
			if ll := c.litFloatFields[fa]; ll != nil {
				c.fixLitFloat(ll, hf)
			}
		}
		c.settleLitPlace(fa, hint)
		c.settleGenericCallByHint(fa, hint)
		c.settleWholeElement(fa, hint)
		return
	}
	if id, ok := e.(*ast.Ident); ok {
		c.settleLitCompositeLocal(id, hint)
	}
	if ix, ok := e.(*ast.Index); ok && elementSource(ix) != nil {
		c.settleReadArray(ix, hint)
		c.settleLitPlace(ix, hint)
		if isCompositeType(hint) || isFloat(hint) {
			c.settleGenericCallByHint(ix, hint)
		}
		c.settleWholeElement(ix, hint)
	}
	switch hn := hint.(type) {
	case ast.NumberType:
		if hn.Polymorphic {
			return
		}
		c.settleInt(e, hn)
	case ast.FloatType:
		if hn.Polymorphic {
			return
		}
		c.settleFloat(e, hn)
	case *ast.FuncType:
		c.settleLitFuncValue(e, hn)
	case ast.ArrayType:
		if al, ok := e.(*ast.ArrayLit); ok {
			c.settleArrayLiteral(al, hn.Elem)
		} else if call, ok := e.(*ast.Call); ok {
			c.settleGenericCallByHint(call, hint)
		} else if ie, ok := e.(*ast.IfExpr); ok {
			if ie.Then != nil {
				c.settleCompositeArm(ie, ie.Then, hint)
			}
			if ie.Else != nil {
				c.settleCompositeArm(ie, ie.Else, hint)
			}
		} else if me, ok := e.(*ast.MatchExpr); ok {
			for _, arm := range me.Arms {
				if arm == nil {
					continue
				}
				c.settleCompositeArm(me, arm.Body, hint)
			}
		}
	case ast.SliceType:
		if al, ok := e.(*ast.ArrayLit); ok {
			c.settleArrayLiteral(al, hn.Elem)
		} else if call, ok := e.(*ast.Call); ok {
			c.settleGenericCallByHint(call, hint)
		} else if ie, ok := e.(*ast.IfExpr); ok {
			if ie.Then != nil {
				c.settleNumeric(ie.Then, hint)
			}
			if ie.Else != nil {
				c.settleNumeric(ie.Else, hint)
			}
		} else if me, ok := e.(*ast.MatchExpr); ok {
			for _, arm := range me.Arms {
				if arm == nil {
					continue
				}
				c.settleNumeric(arm.Body, hint)
			}
		}
	case ast.TupleType:
		switch tl := e.(type) {
		case *ast.TupleLit:
			if len(tl.Elems) == len(hn.Elems) {
				jt, joined := join.(ast.TupleType)
				for i, el := range tl.Elems {
					var part ast.Type
					if joined && len(jt.Elems) == len(hn.Elems) {
						part = jt.Elems[i]
					}
					c.settleJoinedPart(el, hn.Elems[i], branch, part)
				}
			}
		case *ast.Call:
			c.settleGenericCallByHint(tl, hint)
		case *ast.IfExpr:
			c.settleCompositeArm(tl, tl.Then, hint)
			if tl.Else != nil {
				c.settleCompositeArm(tl, tl.Else, hint)
			}
		case *ast.MatchExpr:
			for _, arm := range tl.Arms {
				if arm == nil {
					continue
				}
				c.settleCompositeArm(tl, arm.Body, hint)
			}
		}
	case ast.StructType:
		if ml, ok := e.(*ast.MapLit); ok && hn.Name == "Map" && len(hn.Args) == 2 {
			for _, ent := range ml.Entries {
				c.settleNumeric(ent.Key, hn.Args[0])
				c.settleNumeric(ent.Value, hn.Args[1])
			}
			if len(ml.Entries) == 0 {
				ml.KeyType = hn.Args[0]
				ml.ValueType = hn.Args[1]
			}
		} else if sl, ok := e.(*ast.StructLit); ok && len(hn.Args) > 0 && !sl.TypeArgsWritten {
			if fieldT := c.instanceFieldTypes(sl, hn); fieldT != nil {
				for _, f := range sl.Fields {
					if expected := fieldT[f.Name]; expected != nil {
						c.settleNumeric(f.Value, expected)
					}
				}
				sl.TypeArgs = keepSettledArgs(sl.TypeArgs, hn.Args)
			}
		} else if call, ok := e.(*ast.Call); ok && isCellNew(call) {
			if hn.Name == "Cell" && len(hn.Args) == 1 && len(call.Args) == 1 && len(call.TypeArgs) == 1 &&
				isPolymorphicNumeric(call.TypeArgs[0]) && unsettledNumericShape(call.Args[0]) {
				c.settleNumeric(call.Args[0], hn.Args[0])
				call.TypeArgs[0] = c.postSettleType(call.Args[0], call.TypeArgs[0])
			}
		} else if call, ok := e.(*ast.Call); ok {
			c.settleGenericCallByHint(call, hint)
		} else if ie, ok := e.(*ast.IfExpr); ok {
			if ie.Then != nil {
				c.settleNumeric(ie.Then, hint)
			}
			if ie.Else != nil {
				c.settleNumeric(ie.Else, hint)
			}
		} else if me, ok := e.(*ast.MatchExpr); ok {
			for _, arm := range me.Arms {
				if arm == nil {
					continue
				}
				c.settleNumeric(arm.Body, hint)
			}
		}
	case ast.EnumType:
		if ie, ok := e.(*ast.IfExpr); ok {
			if ie.Then != nil {
				c.settleCompositeArm(ie, ie.Then, hint)
			}
			if ie.Else != nil {
				c.settleCompositeArm(ie, ie.Else, hint)
			}
			return
		}
		if me, ok := e.(*ast.MatchExpr); ok {
			for _, arm := range me.Arms {
				if arm == nil {
					continue
				}
				c.settleCompositeArm(me, arm.Body, hint)
			}
			return
		}
		construction, resolved := c.refineEnumConstruction(e, hn)
		call, ok := e.(*ast.Call)
		if !ok {
			return
		}
		if !resolved {
			c.settleGenericCallByHint(call, hint)
			return
		}
		joins := c.payloadJoins(construction, join)
		for i, a := range call.Args {
			if i < len(construction.Payloads) && !(isInteger(construction.Payloads[i]) && c.floatLitTree(a)) {
				c.settleJoinedPart(a, construction.Payloads[i], branch, joins[i])
			}
		}
	}
}

// payloadJoins is the type that the branches give each payload of the
// variant call construction, when they join to the enum type join. A
// payload is nil when join gives it no type.
func (c *checker) payloadJoins(construction EnumConstruction, join ast.Type) []ast.Type {
	out := make([]ast.Type, len(construction.Payloads))
	je, ok := join.(ast.EnumType)
	ed := c.info.Enums[construction.Type.Name]
	if !ok || ed == nil || je.Name != construction.Type.Name || len(je.Args) != len(ed.TypeParams) {
		return out
	}
	sub := make(map[string]ast.Type, len(je.Args))
	for i, param := range ed.TypeParams {
		sub[param] = je.Args[i]
	}
	for i, typ := range ed.Variants[construction.VariantIndex].Payloads {
		if i < len(out) {
			out[i] = substituteType(typ, sub)
		}
	}
	return out
}

// settleJoinedPart is settlePart for a part that the branches join to the
// type join, or to an unknown type when join is nil.
func (c *checker) settleJoinedPart(e ast.Expr, hint ast.Type, branch bool, join ast.Type) {
	if branch && join != nil && !joinHoldsFloats(join, hint) {
		branch = false
	}
	if branch {
		c.branchJoin = join
	}
	c.settlePart(e, hint, branch)
}

// settlePart settles a part of a tuple literal or a variant call. A part of
// a branch is a branch too.
func (c *checker) settlePart(e ast.Expr, hint ast.Type, branch bool) {
	if branch {
		c.settleArm(e, hint)
		return
	}
	c.settleNumeric(e, hint)
}

// settleTried settles the operand of `?` at the enum whose payload is hint.
func (c *checker) settleTried(e *ast.TryOp, hint ast.Type) {
	if src, ok := e.SrcEnum.(ast.EnumType); ok {
		if wrapped, ok := c.tryEnumWithOk(src, hint); ok {
			c.settleNumeric(e.Inner, wrapped)
		}
	}
	if e.Type == nil || isPolymorphicNumeric(e.Type) {
		e.Type = hint
	}
}

func (c *checker) settleInt(e ast.Expr, hn ast.NumberType) {
	c.settleIntSigned(e, hn, false)
}

func (c *checker) settleIntSigned(e ast.Expr, hn ast.NumberType, negated bool) {
	if c.unjoined[e] {
		return
	}
	width := hn.NormalWidth()
	isUnsigned := !hn.IsSigned()
	switch x := e.(type) {
	case *ast.NumberLit:
		if x.Width == 0 {
			c.noteLitDefault(x)
			x.Width = width
			x.IsUnsigned = isUnsigned
			c.checkLiteralFits(x, hn, negated)
		}
	case *ast.Ident:
		if ll := c.litIdents[x]; ll != nil {
			c.fixLitLocal(ll, hn, x.P)
		}
	case *ast.Unary:
		if x.Op == "-" {
			c.settleIntSigned(x.Operand, hn, !negated)
			x.CheckedType = c.postSettleType(x.Operand, x.CheckedType)
		} else if x.Op == "+" {
			c.settleIntSigned(x.Operand, hn, negated)
			x.CheckedType = c.postSettleType(x.Operand, x.CheckedType)
		}
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "+|", "-|", "*|", "<<|":
			if x.FloatWidth != 0 || x.IsFloat || x.IsStringConcat {
				return
			}
			if x.IntWidth == 0 {
				c.settleInt(x.Left, hn)
				c.settleInt(x.Right, hn)
				x.IntWidth = width
				x.IsUnsigned = isUnsigned
			}
		}
	case *ast.IfExpr:
		if x.Then != nil {
			c.settleInt(x.Then, hn)
		}
		if x.Else != nil {
			c.settleInt(x.Else, hn)
		}
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			if arm == nil {
				continue
			}
			c.settleInt(arm.Body, hn)
		}
	case *ast.BlockExpr:
		if x.Tail != nil {
			c.settleInt(x.Tail, hn)
		}
	case *ast.Call:
		if _, open := c.litRecvCalls[x]; open {
			c.settleInt(x.Args[0], hn)
		}
		if ll := c.litCalls[x]; ll != nil && !ll.float && !ll.fixed {
			c.fixLitLocal(ll, hn, x.P)
		}
		c.settleGenericCallByHint(x, hn)
	case *ast.TryOp:
		c.settleTried(x, hn)
	case *ast.FieldAccess:
		if ll := c.litFields[x]; ll != nil {
			c.fixLitLocal(ll, hn, x.P)
		}
		c.settleLitRead(x, hn)
		c.settleLitPlace(x, hn)
		c.settleGenericCallByHint(x, hn)
		c.settleWholeElement(x, hn)
	case *ast.Index:
		if elementSource(x) != nil {
			c.settleLitRead(x, hn)
			c.settleLitPlace(x, hn)
			if call, _, _ := c.genericCallProjection(x); call != nil {
				c.settleGenericCallByHint(x, hn)
			}
			c.settleWholeElement(x, hn)
		}
	}
}

// settleWholeElement settles a generic call whose type parameter a composite
// binds as a whole, at an element or a field e of its result, such as
// `idv([300, 1])[0]`, `idv((300, 1)).0` or `idv([[300]])[0][0]`.
func (c *checker) settleWholeElement(e ast.Expr, hint ast.Type) {
	target := readTarget(e)
	if target == nil {
		return
	}
	if join := c.armJoins[target]; join != nil {
		c.settleReadOfBranches(e, target, join, hint)
		return
	}
	reads := []ast.Expr{e}
	call, fn, declared := c.genericCallProjection(target)
	for call == nil {
		inner := readTarget(target)
		if inner == nil {
			return
		}
		reads = append(reads, target)
		target = inner
		call, fn, declared = c.genericCallProjection(target)
	}
	pt, ok := declared.(ast.ParamType)
	if !ok {
		return
	}
	k := slices.Index(fn.TypeParams, pt.Name)
	if k < 0 {
		return
	}
	if whole := c.wholeWithReads(call.TypeArgs[k], reads, hint); whole != nil {
		c.settleGenericCallByHint(target, whole)
	}
}

// readTarget is the value that the index, the field read or the `?` e reads from.
func readTarget(e ast.Expr) ast.Expr {
	switch x := e.(type) {
	case *ast.Index:
		return elementSource(x)
	case *ast.FieldAccess:
		return x.Target
	case *ast.TryOp:
		return x.Inner
	}
	return nil
}

// wholeWithReads is the type have with the type want at the part that reads
// yields. The last read of reads is the first one applied to have.
func (c *checker) wholeWithReads(have ast.Type, reads []ast.Expr, want ast.Type) ast.Type {
	read := reads[len(reads)-1]
	if rest := reads[:len(reads)-1]; len(rest) > 0 {
		var part ast.Type
		switch x := read.(type) {
		case *ast.Index:
			if at, ok := have.(ast.ArrayType); ok {
				part = at.Elem
			}
		case *ast.FieldAccess:
			part = c.declaredFieldType(have, x.Field)
		}
		if part == nil {
			return nil
		}
		if want = c.wholeWithReads(part, rest, want); want == nil {
			return nil
		}
	}
	switch x := read.(type) {
	case *ast.Index:
		if _, ok := have.(ast.ArrayType); ok {
			return ast.ArrayType{Elem: want}
		}
	case *ast.FieldAccess:
		return c.typeWithField(have, x.Field, want)
	}
	return nil
}

// typeWithField is the tuple or the generic struct t with the type want at
// field, or nil when no part of t gives that field its type.
func (c *checker) typeWithField(t ast.Type, field string, want ast.Type) ast.Type {
	switch tt := t.(type) {
	case ast.TupleType:
		idx, err := strconv.Atoi(field)
		if err != nil || idx < 0 || idx >= len(tt.Elems) {
			return nil
		}
		tt.Elems = slices.Clone(tt.Elems)
		tt.Elems[idx] = want
		return tt
	case ast.StructType:
		sd, ok := c.info.Structs[tt.Name]
		if !ok || len(sd.TypeParams) != len(tt.Args) {
			return nil
		}
		sub := map[string]ast.Type{}
		if decl := structFieldDeclType(sd, field); decl == nil || !c.unifyType(decl, want, sub) || len(sub) == 0 {
			return nil
		}
		tt.Args = slices.Clone(tt.Args)
		for i, tp := range sd.TypeParams {
			tt.Args[i] = cmp.Or(sub[tp], tt.Args[i])
		}
		return tt
	}
	return nil
}

func unsettledNumericShape(e ast.Expr) bool {
	return numericShapeKind(e) != shapeNone
}

const (
	shapeNone = iota
	shapeInt
	shapeFloat
	shapeMixed
)

// numericShapeKind classifies a number literal tree with no width. An
// operator with an integer and a float literal operand is an error (E009),
// so it is not a literal tree. A value if or match can join the two kinds.
func numericShapeKind(e ast.Expr) int {
	switch x := e.(type) {
	case *ast.NumberLit:
		if x.Width == 0 && !x.IsFloat {
			return shapeInt
		}
		if x.Width == 0 && x.FloatWidth == 0 {
			return shapeFloat
		}
	case *ast.FloatLit:
		if x.Width == 0 {
			return shapeFloat
		}
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			return numericShapeKind(x.Operand)
		}
	case *ast.Binary:
		if x.IntWidth != 0 || x.FloatWidth != 0 || x.IsStringConcat {
			return shapeNone
		}
		l, r := numericShapeKind(x.Left), numericShapeKind(x.Right)
		if l == shapeNone || r == shapeNone || l != r && l != shapeMixed && r != shapeMixed {
			return shapeNone
		}
		return max(l, r)
	case *ast.IfExpr:
		if x.Then == nil || x.Else == nil {
			return shapeNone
		}
		return branchShapeKind([]ast.Expr{x.Then, x.Else})
	case *ast.MatchExpr:
		bodies := make([]ast.Expr, 0, len(x.Arms))
		for _, arm := range x.Arms {
			if arm == nil {
				return shapeNone
			}
			bodies = append(bodies, arm.Body)
		}
		return branchShapeKind(bodies)
	}
	return shapeNone
}

// branchShapeKind joins the numericShapeKind of the results of the branches
// of a value if or match. A branch block yields its tail.
func branchShapeKind(branches []ast.Expr) int {
	kind := shapeNone
	for _, b := range branches {
		for {
			blk, ok := b.(*ast.BlockExpr)
			if !ok || blk.Tail == nil {
				break
			}
			b = blk.Tail
		}
		k := numericShapeKind(b)
		switch {
		case k == shapeNone:
			return shapeNone
		case kind == shapeNone:
			kind = k
		case k != kind:
			kind = shapeMixed
		}
	}
	return kind
}

func (c *checker) elemSettleable(have, want ast.Type) bool {
	if have == nil || want == nil {
		return true
	}
	if _, escaped := paramTypeNotIn(want, c.typeParamsInScope()); escaped {
		return true
	}
	if h, ok := have.(ast.ArrayType); ok {
		if w, ok := want.(ast.ArrayType); ok {
			return c.elemSettleable(h.Elem, w.Elem)
		}
	}
	if h, ok := have.(ast.SliceType); ok {
		if w, ok := want.(ast.SliceType); ok {
			return c.elemSettleable(h.Elem, w.Elem)
		}
	}
	if h, ok := have.(ast.StructType); ok {
		if w, ok := want.(ast.StructType); ok && h.Name == w.Name && len(h.Args) == len(w.Args) && len(h.Args) > 0 {
			for i := range h.Args {
				if !c.elemSettleable(h.Args[i], w.Args[i]) {
					return false
				}
			}
			return true
		}
	}
	if h, ok := have.(ast.EnumType); ok {
		if w, ok := want.(ast.EnumType); ok && h.Name == w.Name && len(h.Args) == len(w.Args) && len(h.Args) > 0 {
			for i := range h.Args {
				if !c.elemSettleable(h.Args[i], w.Args[i]) {
					return false
				}
			}
			return true
		}
	}
	if h, ok := have.(ast.TupleType); ok {
		if w, ok := want.(ast.TupleType); ok && len(h.Elems) == len(w.Elems) {
			for i := range h.Elems {
				if !c.elemSettleable(h.Elems[i], w.Elems[i]) {
					return false
				}
			}
			return true
		}
	}
	switch h := have.(type) {
	case ast.UnboundType:
		return true
	case ast.NumberType:
		if h.Polymorphic {
			switch want.(type) {
			case ast.NumberType:
				return true
			case ast.FloatType:
				return !h.Integral
			}
		}
	case ast.FloatType:
		if h.Polymorphic {
			if _, ok := want.(ast.FloatType); ok {
				return true
			}
		}
	}
	return c.assignable(want, have)
}

// integral reports an open integer that takes no float type, such as `7 % 2`.
func (c *checker) integral(e ast.Expr) bool {
	t, ok := c.numericTypes[e].(ast.NumberType)
	return ok && t.Integral
}

// integralAtFloat reports a type that has an open integer with no float form
// where want has a float.
func integralAtFloat(have, want ast.Type) bool {
	for _, path := range numberPaths(have, nil) {
		if n, ok := typeAt(have, path).(ast.NumberType); ok && n.Integral && isFloat(typeAt(want, path)) {
			return true
		}
	}
	return false
}

func isPolymorphicNumeric(t ast.Type) bool {
	if n, ok := t.(ast.NumberType); ok {
		return n.Polymorphic
	}
	if f, ok := t.(ast.FloatType); ok {
		return f.Polymorphic
	}
	return false
}

func (c *checker) settleFloat(e ast.Expr, hf ast.FloatType) {
	if c.integral(e) {
		return
	}
	width := hf.NormalWidth()
	switch x := e.(type) {
	case *ast.Ident:
		if ll := c.litFloatIdents[x]; ll != nil {
			c.fixLitFloat(ll, hf)
		}
	case *ast.FloatLit:
		if x.Width == 0 {
			c.noteLitDefault(x)
			x.Width = width
		}
	case *ast.NumberLit:
		if x.Width == 0 && x.FloatWidth == 0 {
			c.noteLitDefault(x)
			if !x.IsFloat && x.ExceedsU64 {
				c.errfCode(x.P, "E047", "literal %s does not fit in any integer type; write it as a float for %s", x.Raw, hf)
			}
			x.IsFloat = true
			if !hf.Polymorphic {
				x.FloatWidth = width
			}
		}
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			c.settleFloat(x.Operand, hf)
			x.CheckedType = c.postSettleType(x.Operand, x.CheckedType)
		}
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/":
			if x.FloatWidth == 0 && !x.IsStringConcat {
				c.settleFloat(x.Left, hf)
				c.settleFloat(x.Right, hf)
				x.IsFloat = true
				x.FloatWidth = width
			}
		}
	case *ast.IfExpr, *ast.MatchExpr:
		for _, leaf := range valueLeaves(x) {
			c.settleFloatArm(leaf, hf)
		}
	case *ast.BlockExpr:
		if x.Tail != nil {
			c.settleFloat(x.Tail, hf)
		}
	case *ast.Call:
		if ll := c.litCalls[x]; ll != nil && ll.float {
			c.fixLitFloat(ll, hf)
		}
		c.settleGenericCallByHint(x, hf)
	case *ast.TryOp:
		c.settleTried(x, hf)
	case *ast.FieldAccess:
		if ll := c.litFloatFields[x]; ll != nil {
			c.fixLitFloat(ll, hf)
		}
		c.settleLitRead(x, hf)
		c.settleGenericCallByHint(x, hf)
		c.settleWholeElement(x, hf)
	case *ast.Index:
		if elementSource(x) != nil {
			// The read takes hf only while the elements of the array are open.
			c.settleLitRead(x, hf)
			c.settleReadArray(x, hf)
			c.settleGenericCallByHint(x, hf)
			c.settleWholeElement(x, hf)
		}
	}
}

func holdsUntypedFloat(t ast.Type) bool {
	switch x := t.(type) {
	case ast.FloatType:
		return x.Polymorphic
	case ast.ArrayType:
		return holdsUntypedFloat(x.Elem)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, holdsUntypedFloat)
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, holdsUntypedFloat)
	case ast.StructType:
		return slices.ContainsFunc(x.Args, holdsUntypedFloat)
	}
	return false
}

func f64Floats(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.FloatType:
		if x.Polymorphic {
			return ast.FloatType{Width: 64}
		}
	case ast.ArrayType:
		return ast.ArrayType{Elem: f64Floats(x.Elem)}
	case ast.TupleType:
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			elems[i] = f64Floats(el)
		}
		return ast.TupleType{Elems: elems}
	case ast.EnumType:
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = f64Floats(a)
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.StructType:
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			args[i] = f64Floats(a)
		}
		return ast.StructType{Name: x.Name, Args: args}
	}
	return t
}

// instanceFieldTypes is the type of each field of the struct literal sl in
// the instance st of its generic struct. It is nil when st is not one.
func (c *checker) instanceFieldTypes(sl *ast.StructLit, st ast.StructType) map[string]ast.Type {
	sd, ok := c.info.Structs[sl.TypeName]
	if !ok || len(st.Args) == 0 || len(sd.TypeParams) != len(st.Args) {
		return nil
	}
	sub := map[string]ast.Type{}
	for i, tp := range sd.TypeParams {
		sub[tp] = st.Args[i]
	}
	fieldT := map[string]ast.Type{}
	for _, f := range sd.Fields {
		fieldT[f.Name] = substituteType(f.Type, sub)
	}
	return fieldT
}

// givesNoWidth reports an expected type that settles no float of a call: no
// type, the type of an open literal, or a type parameter that is not in scope.
func (c *checker) givesNoWidth(expected ast.Type) bool {
	return expected == nil || isPolymorphicNumeric(expected) || !c.joinExpects(expected)
}

func (c *checker) promoteIntLiterals(e ast.Expr, t ast.Type) {
	if c.unjoined[e] || !holdsUntypedFloat(t) || isFloat(t) && c.integral(e) {
		return
	}
	switch x := e.(type) {
	case *ast.NumberLit:
		c.settleFloat(x, ast.FloatType{Polymorphic: true})
	case *ast.Call:
		// A float payload of an enum local takes the width of its first use.
		if construction, ok := c.info.EnumConstructions[x]; ok && len(construction.Payloads) == len(x.Args) {
			payloads := construction.Payloads
			if et, isEnum := t.(ast.EnumType); isEnum {
				if ps, found := c.variantPayloadsAt(et, x.Callee.(*ast.Ident).Name); found {
					payloads = ps
				}
			}
			for i, a := range x.Args {
				c.promoteIntLiterals(a, payloads[i])
			}
			return
		}
		// A float call that only literal arguments bind takes the width of
		// its first use.
		if c.openFloatCall(x) || c.litCalls[x] != nil {
			return
		}
		// The parts of an open composite type argument keep their width open too.
		if slices.ContainsFunc(x.TypeArgs, openComposite) {
			c.promoteCallArgs(x)
			return
		}
		// A call that only integer literals bind acts as its literals, so it becomes such a float call.
		if c.promoteIntLiteralCall(x) {
			return
		}
		if c.promoteLiteralCallArgs(x) || c.promoteLiteralParts(x, t) {
			return
		}
		c.settleNumeric(x, f64Floats(t))
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/":
			// A tree that reads an integer literal local stays an integer,
			// unless it is a branch of a float join.
			if !x.IsStringConcat && (!c.readsIntLitLocal(x) || c.floatArms[x]) {
				// Arithmetic over literals and open calls alone is then a float.
				x.IsFloat = x.IsFloat || c.openNumericArg(x)
				c.promoteIntLiterals(x.Left, t)
				c.promoteIntLiterals(x.Right, t)
			}
		}
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			c.promoteIntLiterals(x.Operand, t)
			x.CheckedType = c.postSettleType(x.Operand, x.CheckedType)
		}
	case *ast.ArrayLit:
		if at, ok := t.(ast.ArrayType); ok {
			for _, el := range x.Elems {
				c.promoteIntLiterals(el, at.Elem)
			}
		}
	case *ast.TupleLit:
		if tt, ok := t.(ast.TupleType); ok && len(tt.Elems) == len(x.Elems) {
			for i, el := range x.Elems {
				c.promoteIntLiterals(el, tt.Elems[i])
			}
		}
	case *ast.StructLit:
		if st, ok := t.(ast.StructType); ok && !x.TypeArgsWritten {
			fieldT := c.instanceFieldTypes(x, st)
			for _, f := range x.Fields {
				if expected := fieldT[f.Name]; expected != nil {
					c.promoteIntLiterals(f.Value, expected)
				}
			}
		}
	case *ast.IfExpr:
		c.promoteIntLiterals(x.Then, t)
		c.promoteIntLiterals(x.Else, t)
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			if arm != nil {
				c.promoteIntLiterals(arm.Body, t)
			}
		}
	case *ast.BlockExpr:
		if x.Tail != nil {
			c.promoteIntLiterals(x.Tail, t)
		}
	case *ast.TryOp:
		c.promoteReadParts(x, t)
	case *ast.FieldAccess, *ast.Index:
		// A field or an element of the result of a generic call has the
		// literals of the arguments of the call.
		switch root := readRoot(x).(type) {
		case *ast.Call:
			if isFloat(t) && isInteger(c.numericTypes[x]) && c.openCallRead(x) {
				c.settleWholeElement(x, t)
			}
			if slices.ContainsFunc(root.TypeArgs, openComposite) {
				c.promoteCallArgs(root)
			} else if isFloat(t) && c.intLiteralCallPart(x) {
				c.promoteIntLiteralCall(x)
			}
		case *ast.ArrayLit:
			// A read of an array literal has the literals of its elements. An
			// integer local in the array keeps the elements integers.
			if ix, ok := x.(*ast.Index); !ok || ix.Array != root {
				c.promoteReadParts(x, t)
			} else if !slices.ContainsFunc(root.Elems, func(el ast.Expr) bool { return isInteger(c.numericTypes[el]) && c.readsLitLocal(el) }) {
				c.promoteIntLiterals(root, ast.ArrayType{Elem: t})
			}
		case *ast.TupleLit, *ast.StructLit:
			c.promoteReadParts(x, t)
		}
	}
}

// promoteIntLiteralCall makes the generic call that e is, or that e reads a
// part of, a float call when only integer literals bind its type parameter.
func (c *checker) promoteIntLiteralCall(e ast.Expr) bool {
	call, parts, k := c.literalReadArgs(e)
	if k < 0 || isFloat(call.TypeArgs[k]) {
		return false
	}
	for _, p := range parts {
		c.walkLitInitParts(p.arg, p.path, func(e ast.Expr, rest []int) {
			if len(rest) == 0 {
				c.promoteIntLiterals(e, ast.FloatType{Polymorphic: true})
			}
		})
	}
	call.TypeArgs[k] = ast.FloatType{Width: 64}
	return true
}

// promoteReadParts makes each integer literal that the read e of a composite
// literal can yield a float literal, where the read has the float type t.
func (c *checker) promoteReadParts(e ast.Expr, t ast.Type) {
	parts := append(c.litReadParts(e), c.litReadSiblings(e)...)
	if !isFloat(t) || slices.ContainsFunc(parts, func(p ast.Expr) bool { return !c.openNumericArg(p) }) {
		return
	}
	for _, p := range parts {
		c.promoteIntLiterals(p, t)
	}
	c.retypeLitStructs(e)
	c.noteSettledRead(e, t)
}

// readRoot is the value that a chain of field and element reads starts at.
func readRoot(e ast.Expr) ast.Expr {
	for {
		switch x := e.(type) {
		case *ast.FieldAccess:
			e = x.Target
		case *ast.Index:
			if x.IsString || x.IsSlice {
				return e
			}
			e = x.Array
		case *ast.TryOp:
			e = x.Inner
		default:
			return e
		}
	}
}

// promoteArgsOfSettledParams makes each integer literal of an argument of the
// generic call a float literal, where a type parameter that the result of fn
// does not name gives it a float type with no width. A use of the result can
// still settle the other type parameters.
func (c *checker) promoteArgsOfSettledParams(call *ast.Call, fn *ast.FuncDecl, ft *ast.FuncType, recvIsArg0 bool, sub map[string]ast.Type) {
	settled := map[string]ast.Type{}
	for _, tp := range fn.TypeParams {
		if bound, ok := sub[tp]; ok && !typeMentionsParam(ft.Result, tp) {
			settled[tp] = bound
		}
	}
	if len(settled) == 0 {
		return
	}
	for i, arg := range call.Args {
		if i < len(ft.Params) && !(recvIsArg0 && i == 0) {
			c.promoteIntLiterals(arg, substituteType(ft.Params[i], settled))
		}
	}
}

// promoteCallArgs makes each integer literal of an argument of the generic
// call a float literal, where the type arguments of the call give that
// argument a float type with no width.
func (c *checker) promoteCallArgs(call *ast.Call) {
	_, fn, _ := c.genericCallProjection(call)
	if fn == nil || len(call.TypeArgs) != len(fn.TypeParams) {
		return
	}
	sub := make(map[string]ast.Type, len(fn.TypeParams))
	for k, tp := range fn.TypeParams {
		sub[tp] = call.TypeArgs[k]
	}
	for j, p := range fn.Params {
		if j < len(call.Args) {
			c.promoteIntLiterals(call.Args[j], substituteType(p.Type, sub))
		}
	}
}

// openComposite is true for a composite type that holds an open number.
func openComposite(t ast.Type) bool {
	return isCompositeType(t) && holdsPolymorphicNumeric(t)
}

func isVariantCall(c *ast.Call) bool { return c.IsVariantCall }

func (c *checker) postSettleType(e ast.Expr, prior ast.Type) ast.Type {
	if cast := c.numericCasts[e]; cast != nil {
		return cast.Target
	}
	if c.keptInts[e] && isPolymorphicNumeric(prior) {
		return c.polymorphicIntDefault(e)
	}
	if holdsPolymorphicNumeric(prior) {
		if t := c.settledProjectionType(e); t != nil {
			return t
		}
	}
	switch x := e.(type) {
	case *ast.Ident:
		if ll := c.litIdents[x]; ll != nil && ll.fixed {
			return ll.width
		}
		if ll := c.litFloatIdents[x]; ll != nil && ll.fixed && ll.arg < 0 {
			return ll.fwidth
		}
		if t := c.litCompositeType(x); t != nil {
			return t
		}
		// A place gives a unit variant its type arguments.
		if unit, ok := c.info.EnumConstructions[x]; ok && len(unit.Type.Args) > 0 && !slices.Contains(unit.Type.Args, nil) && c.closedHere(unit.Type) {
			return unit.Type
		}
	case *ast.Index:
		if t := c.settledReads[x]; t != nil && readTakes(prior, t) {
			return t
		}
		if t := c.litPlaceType(x, prior); t != nil {
			return t
		}
		if t := c.stepPart(x); t != nil && !holdsPolymorphicNumeric(t) {
			return t
		}
	case *ast.FieldAccess:
		if t := c.settledReads[x]; t != nil && readTakes(prior, t) {
			return t
		}
		if ll := c.litFields[x]; ll != nil && ll.fixed {
			return ll.width
		}
		if ll := c.litFloatFields[x]; ll != nil && ll.fixed {
			return ll.fwidth
		}
		if t := c.litStructFieldType(x); t != nil {
			return t
		}
		if t := c.litPlaceType(x, prior); t != nil {
			return t
		}
		if t := c.stepPart(x); t != nil && !holdsPolymorphicNumeric(t) {
			return t
		}
	case *ast.NumberLit:
		if x.IsFloat {
			return ast.FloatType{Width: x.FloatWidth, Polymorphic: x.FloatWidth == 0}
		}
		if x.Width != 0 {
			return ast.NumberType{Width: x.Width, Signed: !x.IsUnsigned}
		}
	case *ast.FloatLit:
		if x.Width != 0 {
			return ast.FloatType{Width: x.Width}
		}
	case *ast.Binary:
		switch x.Op {
		case "==", "!=", "<", "<=", ">", ">=":
			return ast.BoolType{}
		case "+?", "-?", "*?", "/?", "%?", "<<?", ">>?":
			return prior
		}
		if x.IntWidth != 0 {
			return ast.NumberType{Width: x.IntWidth, Signed: !x.IsUnsigned}
		}
		if x.FloatWidth != 0 {
			return ast.FloatType{Width: x.FloatWidth}
		}
	case *ast.Unary:
		if prior == nil {
			return nil
		}
		return c.postSettleType(x.Operand, prior)
	case *ast.TryOp:
		if payload := c.declaredPayload(c.postSettleType(x.Inner, x.SrcEnum)); payload != nil {
			return payload
		}
	case *ast.ArrayLit:
		if x.ElemType != nil && !c.failedExprs[x] {
			return ast.ArrayType{Elem: c.settledElemType(x)}
		}
	case *ast.TupleLit:
		if tt, ok := prior.(ast.TupleType); ok && len(tt.Elems) == len(x.Elems) {
			out := make([]ast.Type, len(x.Elems))
			for i, el := range x.Elems {
				out[i] = c.postSettleType(el, tt.Elems[i])
			}
			return ast.TupleType{Elems: out}
		}
	case *ast.IfExpr:
		left := c.postSettleType(x.Then, prior)
		right := c.postSettleType(x.Else, prior)
		if joined := settledBranchJoin(left, right); joined != nil {
			return joined
		}
		return prior
	case *ast.MatchExpr:
		var result ast.Type
		for _, arm := range x.Arms {
			if arm == nil {
				continue
			}
			t := c.postSettleType(arm.Body, prior)
			joined := settledBranchJoin(result, t)
			if joined == nil && result != nil && t != nil {
				return prior
			}
			result = joined
		}
		if result != nil {
			return result
		}
	case *ast.BlockExpr:
		if x.Tail != nil {
			if t := c.postSettleType(x.Tail, prior); t != nil {
				return t
			}
		}
	case *ast.Call:
		if c.givenCalls[x] {
			return c.settledProjectionType(x)
		}
		if isCellNew(x) && len(x.TypeArgs) == 1 {
			return ast.StructType{Name: "Cell", Args: []ast.Type{x.TypeArgs[0]}}
		}
		if ll := c.litCalls[x]; ll != nil && ll.fixed {
			if ll.float {
				return ll.fwidth
			}
			return ll.width
		}
		if step, _ := c.builtinStep(x); step != nil && holdsPolymorphicNumeric(prior) {
			if t := (ast.ArrayType{Elem: step.TypeArgs[0]}); readTakes(prior, t) {
				return t
			}
		}
		if et, ok := prior.(ast.EnumType); ok && len(et.Args) > 0 && isVariantCall(x) {
			if id, ok := x.Callee.(*ast.Ident); ok {
				if vr, isVar, _ := c.resolveVariant(id.Name, id.EnumName); isVar {
					if ed := c.info.Enums[vr.enumName]; ed != nil &&
						len(ed.TypeParams) == len(et.Args) &&
						len(x.Args) == len(vr.payloads) {
						priorSub := map[string]ast.Type{}
						for i, tp := range ed.TypeParams {
							priorSub[tp] = et.Args[i]
						}
						newSub := map[string]ast.Type{}
						for i, a := range x.Args {
							declared := vr.payloads[i]
							actual := c.postSettleType(a, substituteType(declared, priorSub))
							if actual != nil && !c.refusedPayloads[a] {
								c.unifyType(declared, actual, newSub)
							}
						}
						newArgs := make([]ast.Type, len(et.Args))
						complete := true
						for i, tp := range ed.TypeParams {
							if v, ok := newSub[tp]; ok {
								newArgs[i] = v
							} else {
								newArgs[i] = et.Args[i]
							}
							if newArgs[i] == nil {
								complete = false
							}
						}
						if complete {
							return ast.EnumType{Name: et.Name, Args: newArgs}
						}
					}
				}
			}
			return prior
		}
	case *ast.MapLit:
		if st, ok := prior.(ast.StructType); ok && st.Name == "Map" && len(st.Args) == 2 && len(x.Entries) > 0 {
			ent := x.Entries[0]
			newK := c.postSettleType(ent.Key, st.Args[0])
			newV := c.postSettleType(ent.Value, st.Args[1])
			x.KeyType = newK
			x.ValueType = newV
			return ast.StructType{Name: "Map", Args: []ast.Type{newK, newV}}
		}
		if len(x.Entries) == 0 && x.KeyType != nil && x.ValueType != nil {
			return ast.StructType{Name: "Map", Args: []ast.Type{x.KeyType, x.ValueType}}
		}
	case *ast.StructLit:
		if len(x.TypeArgs) > 0 {
			return writtenLitType(x)
		}
	}
	return prior
}

// wideCallPart reports whether e, or an operand of e, reads a part of a generic
// call that holds a literal over i32, such as `mk(5000000000).v`.
func (c *checker) wideCallPart(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Unary:
		return c.wideCallPart(x.Operand)
	case *ast.Binary:
		return c.wideCallPart(x.Left) || c.wideCallPart(x.Right)
	case *ast.FieldAccess, *ast.Index, *ast.TryOp:
		_, call := readRoot(x).(*ast.Call)
		return call && c.polymorphicIntDefault(x).Width == 64
	}
	return false
}

func (c *checker) polymorphicIntDefault(es ...ast.Expr) ast.NumberType {
	for _, e := range es {
		if c.unsettledIntLitExceeds(e, false, i32Type) {
			return ast.NumberType{Width: 64, Signed: true}
		}
	}
	return ast.NumberType{Width: 32, Signed: true}
}

func (c *checker) widenCompositeByLiterals(t ast.Type, es ...ast.Expr) ast.Type {
	es = c.calledValues(c.readSources(es))
	switch tt := t.(type) {
	case ast.NumberType:
		if !tt.Polymorphic {
			return nil
		}
		if def := c.polymorphicIntDefault(es...); def.Width == 64 {
			return def
		}
	case ast.TupleType:
		elems := append([]ast.Type(nil), tt.Elems...)
		names := make([]string, len(elems))
		for i := range names {
			names[i] = strconv.Itoa(i)
		}
		open := ast.TupleType{Elems: paramTypes(names)}
		changed := false
		for i := range elems {
			parts := append(tupleElemExprs(es, i), c.calledPartExprs(es, open, names[i])...)
			if w := c.widenCompositeByLiterals(elems[i], parts...); w != nil {
				elems[i], changed = w, true
			}
		}
		if changed {
			return ast.TupleType{Elems: elems}
		}
	case ast.ArrayType:
		parts := append(arrayElemExprs(es), c.calledPartExprs(es, ast.ArrayType{Elem: ast.ParamType{Name: "T"}}, "T")...)
		if w := c.widenCompositeByLiterals(tt.Elem, parts...); w != nil {
			return ast.ArrayType{Elem: w}
		}
	case ast.SliceType:
		if w := c.widenCompositeByLiterals(tt.Elem, arrayElemExprs(es)...); w != nil {
			return ast.SliceType{Elem: w}
		}
	case ast.StructType:
		sd, ok := c.info.Structs[tt.Name]
		if !ok || len(sd.TypeParams) != len(tt.Args) {
			return nil
		}
		args := append([]ast.Type(nil), tt.Args...)
		changed := false
		for i, tp := range sd.TypeParams {
			parts := append(c.structParamExprs(sd, tp, es), c.calledPartExprs(es, ast.StructType{Name: tt.Name, Args: paramTypes(sd.TypeParams)}, tp)...)
			if w := c.widenCompositeByLiterals(args[i], parts...); w != nil {
				args[i], changed = w, true
			}
		}
		if changed {
			return ast.StructType{Name: tt.Name, Args: args}
		}
	case ast.EnumType:
		ed := c.info.Enums[tt.Name]
		if ed == nil || len(ed.TypeParams) != len(tt.Args) {
			return nil
		}
		args := append([]ast.Type(nil), tt.Args...)
		changed := false
		for i, tp := range ed.TypeParams {
			parts := c.calledPartExprs(es, ast.EnumType{Name: tt.Name, Args: paramTypes(ed.TypeParams)}, tp)
			for _, e := range valueExprs(es) {
				parts = append(parts, c.payloadsOfParam(e, ed, tp)...)
			}
			if w := c.widenCompositeByLiterals(args[i], parts...); w != nil {
				args[i], changed = w, true
			}
		}
		if changed {
			return ast.EnumType{Name: tt.Name, Args: args}
		}
	}
	return nil
}

// calledValues gives es with the arguments that bind the result of a generic
// call in place of the call, such as `(5000000000, 1)` for
// `ident((5000000000, 1))`.
func (c *checker) calledValues(es []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for _, e := range valueExprs(es) {
		call, ok := e.(*ast.Call)
		if !ok || c.genericCallOf(call) == nil || c.shadowedGenericCalls[call] {
			out = append(out, e)
			continue
		}
		fn := c.genericCallOf(call)
		whole, ok := fn.ReturnType.(ast.ParamType)
		if !ok {
			out = append(out, e)
			continue
		}
		var bound []ast.Expr
		for j, p := range fn.Params {
			if j < len(call.Args) {
				bound = append(bound, c.paramExprs(p.Type, whole.Name, []ast.Expr{call.Args[j]})...)
			}
		}
		out = append(out, c.calledValues(bound)...)
	}
	return out
}

// calledPartExprs is the arguments of the generic calls in es that give the
// part tp of t, such as the 5 of `wrap(5)` for the T of `Box[T]`.
func (c *checker) calledPartExprs(es []ast.Expr, t ast.Type, tp string) []ast.Expr {
	var out []ast.Expr
	for _, e := range valueExprs(es) {
		if call, ok := e.(*ast.Call); ok && c.genericCallOf(call) != nil && !c.shadowedGenericCalls[call] {
			out = append(out, c.callParamExprs(call, t, tp)...)
		}
	}
	return out
}

func paramTypes(names []string) []ast.Type {
	out := make([]ast.Type, len(names))
	for i, name := range names {
		out[i] = ast.ParamType{Name: name}
	}
	return out
}

func (c *checker) structParamExprs(sd *ast.StructDecl, tp string, es []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for _, f := range sd.Fields {
		var vals []ast.Expr
		for _, e := range valueExprs(es) {
			sl, ok := e.(*ast.StructLit)
			if !ok || sl.TypeName != sd.Name || sl.TypeArgsWritten {
				continue
			}
			for _, lf := range sl.Fields {
				if lf.Name == f.Name {
					vals = append(vals, lf.Value)
				}
			}
		}
		out = append(out, c.paramExprs(f.Type, tp, vals)...)
	}
	return out
}

func (c *checker) paramExprs(t ast.Type, tp string, es []ast.Expr) []ast.Expr {
	if len(es) == 0 {
		return nil
	}
	if _, bare := t.(ast.ParamType); !bare {
		var called []ast.Expr
		var rest []ast.Expr
		for _, e := range es {
			// The hint of the call settles its literal arguments. A literal local needs the group.
			if call, ok := e.(*ast.Call); ok && c.genericCallOf(call) != nil && !c.shadowedGenericCalls[call] && c.readsLitLocal(call) {
				called = append(called, c.callParamExprs(call, t, tp)...)
			} else {
				rest = append(rest, e)
			}
		}
		if len(called) > 0 {
			return append(called, c.paramExprs(t, tp, rest)...)
		}
	}
	switch tt := t.(type) {
	case ast.ParamType:
		if tt.Name == tp {
			return es
		}
	case *ast.FuncType:
		var out []ast.Expr
		for _, e := range es {
			out = append(out, c.openFuncResult(t, tp, e)...)
		}
		return out
	case ast.ArrayType:
		return c.paramExprs(tt.Elem, tp, arrayElemExprs(es))
	case ast.SliceType:
		return c.paramExprs(tt.Elem, tp, arrayElemExprs(es))
	case ast.TupleType:
		var out []ast.Expr
		for i, et := range tt.Elems {
			out = append(out, c.paramExprs(et, tp, tupleElemExprs(es, i))...)
		}
		return out
	case ast.StructType:
		sd, ok := c.info.Structs[tt.Name]
		if !ok || len(sd.TypeParams) != len(tt.Args) {
			return nil
		}
		var out []ast.Expr
		for i, inner := range sd.TypeParams {
			out = append(out, c.paramExprs(tt.Args[i], tp, c.structParamExprs(sd, inner, es))...)
		}
		return out
	case ast.EnumType:
		ed, ok := c.info.Enums[tt.Name]
		if !ok || len(ed.TypeParams) != len(tt.Args) {
			return nil
		}
		var out []ast.Expr
		for i, inner := range ed.TypeParams {
			out = append(out, c.paramExprs(tt.Args[i], tp, c.enumParamExprs(ed, inner, es))...)
		}
		return out
	}
	return nil
}

// callParamExprs is the arguments of the generic call that give the type
// parameter tp of the type t, where the result type of the call has a type
// parameter of its own at each place of tp in t.
func (c *checker) callParamExprs(call *ast.Call, t ast.Type, tp string) []ast.Expr {
	fn := c.genericCallOf(call)
	paths, ok := paramPaths(t, tp, nil)
	if !ok {
		return nil
	}
	var out []ast.Expr
	for _, path := range paths {
		for n := range len(path) + 1 {
			inner, ok := typeAt(fn.ReturnType, path[:n]).(ast.ParamType)
			if !ok {
				continue
			}
			var binders []ast.Expr
			for j, p := range fn.Params {
				if j < len(call.Args) {
					binders = append(binders, c.paramExprs(p.Type, inner.Name, []ast.Expr{call.Args[j]})...)
				}
			}
			if n < len(path) {
				binders = c.paramExprs(typeAt(t, path[:n]), tp, binders)
			}
			out = append(out, binders...)
			break
		}
	}
	return out
}

// enumParamExprs is the payloads of the variant calls of es that give the
// type parameter tp of the enum ed.
func (c *checker) enumParamExprs(ed *ast.EnumDecl, tp string, es []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for _, e := range valueExprs(es) {
		call, ok := e.(*ast.Call)
		if !ok {
			continue
		}
		construction, ok := c.info.EnumConstructions[call]
		if !ok || construction.Type.Name != ed.Name {
			continue
		}
		for p, pt := range ed.Variants[construction.VariantIndex].Payloads {
			if p < len(call.Args) {
				out = append(out, c.paramExprs(pt, tp, []ast.Expr{call.Args[p]})...)
			}
		}
	}
	return out
}

func valueExprs(es []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for _, e := range es {
		switch x := e.(type) {
		case *ast.IfExpr:
			out = append(out, valueExprs([]ast.Expr{x.Then, x.Else})...)
		case *ast.MatchExpr:
			for _, arm := range x.Arms {
				if arm != nil {
					out = append(out, valueExprs([]ast.Expr{arm.Body})...)
				}
			}
		case *ast.BlockExpr:
			out = append(out, valueExprs([]ast.Expr{x.Tail})...)
		case nil:
		default:
			out = append(out, e)
		}
	}
	return out
}

func tupleElemExprs(es []ast.Expr, i int) []ast.Expr {
	var out []ast.Expr
	for _, e := range valueExprs(es) {
		if tl, ok := e.(*ast.TupleLit); ok && i < len(tl.Elems) {
			out = append(out, tl.Elems[i])
		}
	}
	return out
}

func arrayElemExprs(es []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for _, e := range valueExprs(es) {
		if al, ok := e.(*ast.ArrayLit); ok {
			out = append(out, al.Elems...)
		}
	}
	return out
}

func (c *checker) widenGenericCallByLiterals(call *ast.Call) ast.Type {
	id, ok := call.Callee.(*ast.Ident)
	if !ok || c.shadowedGenericCalls[call] {
		return nil
	}
	fn, isGen := c.info.GenericFuncs[id.Name]
	if !isGen {
		return c.widenBuiltinStep(call)
	}
	if len(call.TypeArgs) != len(fn.TypeParams) {
		return nil
	}
	i64 := ast.NumberType{Width: 64, Signed: true}
	changed := false
	composite := map[int]bool{}
	for i, tp := range fn.TypeParams {
		if !holdsPolymorphicNumeric(call.TypeArgs[i]) {
			continue
		}
		if w := c.widenBareGenericArgs(call, fn, tp); w != nil {
			call.TypeArgs[i] = w
			changed = true
			continue
		}
		if !isPolymorphicNumeric(call.TypeArgs[i]) {
			if w, binders := c.widenCompositeTypeArg(call, fn, tp, call.TypeArgs[i]); w != nil {
				call.TypeArgs[i] = w
				for _, j := range binders {
					composite[j] = true
				}
				changed = true
			}
			continue
		}
		var bound []ast.Expr
		var parts []int
		wide, pinned := false, false
		for j, p := range fn.Params {
			if j >= len(call.Args) {
				break
			}
			exprs, ok := c.paramBoundParts(p.Type, call.Args[j], tp)
			if !ok {
				pinned = true
				continue
			}
			for _, e := range exprs {
				if !unsettledNumericShape(e) {
					pinned = true
				}
				wide = wide || c.unsettledIntLitExceeds(e, false, i32Type)
			}
			if pt, bare := p.Type.(ast.ParamType); bare && pt.Name == tp {
				bound = append(bound, call.Args[j])
			} else if len(exprs) > 0 {
				parts = append(parts, j)
			}
		}
		if pinned || !wide {
			continue
		}
		for _, a := range bound {
			c.settleInt(a, i64)
		}
		for _, j := range parts {
			composite[j] = true
		}
		call.TypeArgs[i] = i64
		changed = true
	}
	if !changed {
		return nil
	}
	sub := make(map[string]ast.Type, len(fn.TypeParams))
	for i, tp := range fn.TypeParams {
		sub[tp] = call.TypeArgs[i]
	}
	for j := range composite {
		c.settleNumeric(call.Args[j], substituteType(fn.Params[j].Type, sub))
	}
	return c.resolveProj(substituteType(fn.ReturnType, sub))
}

// builtinStep is the call e of a built-in array method that gives an array of
// the same type, such as `append`, with the signature of the method.
func (c *checker) builtinStep(e ast.Expr) (*ast.Call, *ast.FuncType) {
	call, ok := e.(*ast.Call)
	if !ok || call.Method == nil || len(call.TypeArgs) != 1 {
		return nil, nil
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok || c.info.GenericFuncs[id.Name] != nil {
		return nil, nil
	}
	sig := c.info.FuncSigs[id.Name]
	if sig == nil || len(sig.Params) != len(call.Args) || !containsParamType(sig.Result) || !ast.Equal(sig.Result, sig.Params[0]) {
		return nil, nil
	}
	return call, sig
}

// widenBuiltinStep widens the receiver of the built-in array step call, and
// its element arguments. A wide literal in the receiver or in an element
// argument gives the type.
func (c *checker) widenBuiltinStep(call *ast.Call) ast.Type {
	_, sig := c.builtinStep(call)
	if sig == nil || !holdsPolymorphicNumeric(call.TypeArgs[0]) {
		return nil
	}
	at, ok := c.widenGenericValue(call.Args[0], nil).(ast.ArrayType)
	if !ok {
		whole := ast.ArrayType{Elem: ast.ParamType{Name: "T"}}
		parts, open := c.paramBoundParts(whole, call, "T")
		if !open {
			return nil
		}
		wide := c.widenCompositeByLiterals(call.TypeArgs[0], parts...)
		if wide == nil {
			return nil
		}
		at = ast.ArrayType{Elem: wide}
		c.settleNumeric(call.Args[0], at)
	}
	call.TypeArgs[0] = at.Elem
	for i, p := range sig.Params[1:] {
		if containsParamType(p) {
			c.settleNumeric(call.Args[i+1], at.Elem)
		}
	}
	return at
}

// widenCompositeTypeArg widens each open number part of the composite type
// argument t of tp that a wide literal binds, such as the first part of T in
// `first([(5000000000, 6)])`. It also gives the arguments that bind tp.
func (c *checker) widenCompositeTypeArg(call *ast.Call, fn *ast.FuncDecl, tp string, t ast.Type) (ast.Type, []int) {
	var exprs []ast.Expr
	var binders []int
	for j, p := range fn.Params {
		if j >= len(call.Args) {
			break
		}
		parts, ok := c.paramBoundParts(p.Type, call.Args[j], tp)
		if !ok {
			return nil, nil
		}
		if len(parts) > 0 {
			exprs = append(exprs, parts...)
			binders = append(binders, j)
		}
	}
	if w := c.widenCompositeByLiterals(t, exprs...); w != nil {
		return w, binders
	}
	return nil, nil
}

// widenBareGenericArgs widens a generic value that is a bare tp argument of
// call, such as `twice(4294967296)` in `twice(twice(4294967296))`. The widened
// type is the type argument, and the open literals of the other bare tp
// arguments settle to it. It is nil when no bare tp argument widens.
func (c *checker) widenBareGenericArgs(call *ast.Call, fn *ast.FuncDecl, tp string) ast.Type {
	var widened ast.Type
	for j, p := range fn.Params {
		if j >= len(call.Args) {
			break
		}
		if pt, bare := p.Type.(ast.ParamType); bare && pt.Name == tp {
			if w := c.widenGenericValue(call.Args[j], nil); w != nil && widened == nil {
				widened = w
			}
		}
	}
	if widened == nil {
		return nil
	}
	for j, p := range fn.Params {
		if j >= len(call.Args) {
			break
		}
		if pt, bare := p.Type.(ast.ParamType); bare && pt.Name == tp && unsettledNumericShape(call.Args[j]) {
			c.settleNumeric(call.Args[j], widened)
		}
	}
	return widened
}

// paramBoundParts is the parts of the argument e that the type parameter tp
// binds through the parameter type pt, such as `5000000000` in
// `Box { v: 5000000000 }` for `b: Box[T]`. It is false when pt names tp in a
// part of e that is not a literal the walk can follow.
func (c *checker) paramBoundParts(pt ast.Type, e ast.Expr, tp string) ([]ast.Expr, bool) {
	if p, ok := pt.(ast.ParamType); ok && p.Name == tp {
		return []ast.Expr{e}, true
	}
	if !typeMentionsParam(pt, tp) {
		return nil, true
	}
	if ec, ok := c.info.EnumConstructions[e]; ok && len(ec.Payloads) == 0 {
		return nil, true
	}
	leaves := c.litReadParts(e)
	if len(leaves) == 0 {
		leaves = valueLeaves(e)
	}
	if len(leaves) != 1 || leaves[0] != e {
		var out []ast.Expr
		for _, leaf := range leaves {
			got, ok := c.paramBoundParts(pt, leaf, tp)
			if !ok {
				return nil, false
			}
			out = append(out, got...)
		}
		return out, true
	}
	if call, fn, declared := c.genericCallProjection(e); call != nil {
		return c.callBoundParts(pt, call, fn, declared, tp)
	}
	if call, sig := c.builtinStep(e); call != nil {
		at, ok := pt.(ast.ArrayType)
		if !ok {
			return nil, false
		}
		var out []ast.Expr
		for i, p := range sig.Params {
			if !containsParamType(p) {
				continue
			}
			bound := pt
			if i > 0 {
				bound = at.Elem
			}
			got, ok := c.paramBoundParts(bound, call.Args[i], tp)
			if !ok {
				return nil, false
			}
			out = append(out, got...)
		}
		return out, true
	}
	if reads := c.wholeBoundReadParts(e); len(reads) > 0 {
		var out []ast.Expr
		for _, read := range reads {
			got, ok := c.paramBoundParts(pt, read, tp)
			if !ok {
				return nil, false
			}
			out = append(out, got...)
		}
		return out, true
	}
	var parts []ast.Expr
	var types []ast.Type
	switch t := pt.(type) {
	case ast.TupleType:
		tl, ok := e.(*ast.TupleLit)
		if !ok || len(tl.Elems) != len(t.Elems) {
			return nil, false
		}
		parts, types = tl.Elems, t.Elems
	case ast.ArrayType:
		al, ok := e.(*ast.ArrayLit)
		if !ok {
			return nil, false
		}
		for _, el := range al.Elems {
			parts = append(parts, el)
			types = append(types, t.Elem)
		}
	case ast.StructType:
		sl, ok := e.(*ast.StructLit)
		if !ok || sl.Base != nil || sl.TypeName != t.Name {
			return nil, false
		}
		sd, found := c.info.Structs[t.Name]
		if !found || len(sd.TypeParams) != len(t.Args) {
			return nil, false
		}
		sub := make(map[string]ast.Type, len(sd.TypeParams))
		for i, name := range sd.TypeParams {
			sub[name] = t.Args[i]
		}
		for _, f := range sl.Fields {
			ft := structFieldDeclType(sd, f.Name)
			if ft == nil {
				return nil, false
			}
			parts = append(parts, f.Value)
			types = append(types, substituteType(ft, sub))
		}
	case ast.EnumType:
		call, ok := e.(*ast.Call)
		if !ok || !call.IsVariantCall {
			return nil, false
		}
		payloads, ok := c.variantPayloadsAt(t, variantCallName(call))
		if !ok || len(payloads) != len(call.Args) {
			return nil, false
		}
		parts, types = call.Args, payloads
	default:
		return nil, false
	}
	var out []ast.Expr
	for i := range parts {
		got, ok := c.paramBoundParts(types[i], parts[i], tp)
		if !ok {
			return nil, false
		}
		out = append(out, got...)
	}
	return out, true
}

// callBoundParts is the parts of the arguments of an open generic call that
// tp binds through pt, such as `5000000000` in `of2([5000000000])` for
// `b: Box[T]`. It is false when tp in pt is not a type parameter of the call.
func (c *checker) callBoundParts(pt ast.Type, call *ast.Call, fn *ast.FuncDecl, declared ast.Type, tp string) ([]ast.Expr, bool) {
	if whole, ok := declared.(ast.ParamType); ok && slices.Contains(fn.TypeParams, whole.Name) {
		// The result is a value that binds whole, so tp binds through that value.
		var out []ast.Expr
		for j, p := range fn.Params {
			if j >= len(call.Args) {
				break
			}
			values, ok := c.paramBoundParts(p.Type, call.Args[j], whole.Name)
			if !ok {
				return nil, false
			}
			for _, v := range values {
				got, ok := c.paramBoundParts(pt, v, tp)
				if !ok {
					return nil, false
				}
				out = append(out, got...)
			}
		}
		return out, true
	}
	probe := map[string]ast.Type{}
	if !c.unifyType(pt, declared, probe) {
		return nil, false
	}
	inner, ok := probe[tp].(ast.ParamType)
	if !ok || !slices.Contains(fn.TypeParams, inner.Name) {
		return nil, false
	}
	var out []ast.Expr
	for j, p := range fn.Params {
		if j >= len(call.Args) {
			break
		}
		got, ok := c.paramBoundParts(p.Type, call.Args[j], inner.Name)
		if !ok {
			return nil, false
		}
		out = append(out, got...)
	}
	return out, true
}

func structFieldDeclType(sd *ast.StructDecl, name string) ast.Type {
	for _, f := range sd.Fields {
		if f.Name == name {
			return f.Type
		}
	}
	return nil
}

// variantCallName is the name of the variant that a variant call builds.
func variantCallName(call *ast.Call) string {
	switch callee := call.Callee.(type) {
	case *ast.Ident:
		return callee.Name
	case *ast.FieldAccess:
		return callee.Field
	}
	return ""
}

// variantPayloadsAt is the payload types of the variant name of the enum et,
// with the type arguments of et in place of the type parameters.
func (c *checker) variantPayloadsAt(et ast.EnumType, name string) ([]ast.Type, bool) {
	ed, ok := c.info.Enums[et.Name]
	if !ok || len(ed.TypeParams) != len(et.Args) {
		return nil, false
	}
	sub := make(map[string]ast.Type, len(ed.TypeParams))
	for i, tp := range ed.TypeParams {
		sub[tp] = et.Args[i]
	}
	for _, v := range ed.Variants {
		if v.Name != name {
			continue
		}
		out := make([]ast.Type, len(v.Payloads))
		for i, p := range v.Payloads {
			out[i] = substituteType(p, sub)
		}
		return out, true
	}
	return nil, false
}

func isCellNew(call *ast.Call) bool {
	id, ok := call.Callee.(*ast.Ident)
	return ok && id.Name == "cell_new" && !id.Local
}

// holdsBareEnum reports a generic enum with no type argument in any part of t.
func (c *checker) holdsBareEnum(t ast.Type) bool {
	return c.bareEnum(t) || slices.ContainsFunc(typeChildren(t), func(child ast.Type) bool {
		return child != nil && c.holdsBareEnum(child)
	})
}

// valueFits is assignable for the value e. A type with a bare enum in a part of
// it, such as `E[]`, is a type of its own, so a value that has it does not fit
// `E[i64][]`. A literal or a generic call takes its parts from the destination.
func (c *checker) valueFits(e ast.Expr, want, got ast.Type) bool {
	return c.assignable(want, got) && !c.keepsBarePart(e, want, got)
}

func (c *checker) keepsBarePart(e ast.Expr, want, got ast.Type) bool {
	return c.barePartValue(e, want, got) != nil
}

type barePart struct {
	value     ast.Expr
	want, got ast.Type
}

// barePartValue is the value in e whose type from the source text has a bare
// enum in a part where want has type arguments. It can be e, an element of an
// array or a tuple, a payload of a variant or the value of a branch. got is the
// type of e.
func (c *checker) barePartValue(e ast.Expr, want, got ast.Type) *barePart {
	if got == nil || !c.fillsBarePart(want, got) {
		return nil
	}
	if c.hasFixedType(e) {
		return &barePart{e, want, got}
	}
	wants, gots := typeChildren(want), typeChildren(got)
	switch x := e.(type) {
	case *ast.ArrayLit:
		for _, el := range x.Elems {
			if p := c.barePartValue(el, wants[0], gots[0]); p != nil {
				return p
			}
		}
	case *ast.TupleLit:
		for i, el := range x.Elems {
			if p := c.barePartValue(el, wants[i], gots[i]); p != nil {
				return p
			}
		}
	case *ast.Call:
		id, ok := x.Callee.(*ast.Ident)
		if !ok || id.EnumName == "" {
			return nil
		}
		wants, _ := c.variantPayloadsAt(want.(ast.EnumType), id.Name)
		gots, _ := c.variantPayloadsAt(got.(ast.EnumType), id.Name)
		for i := range min(len(x.Args), len(wants), len(gots)) {
			if p := c.barePartValue(x.Args[i], wants[i], gots[i]); p != nil {
				return p
			}
		}
	case *ast.BlockExpr:
		return c.barePartValue(x.Tail, want, got)
	case *ast.IfExpr:
		return c.barePartArm([]ast.Expr{x.Then, x.Else}, want)
	case *ast.MatchExpr:
		return c.barePartArm(armBodies(x), want)
	}
	return nil
}

// barePartArm is the first barePartValue of the arms at the type want.
func (c *checker) barePartArm(arms []ast.Expr, want ast.Type) *barePart {
	for _, arm := range arms {
		if p := c.barePartValue(arm, want, c.armTypes[arm]); p != nil {
			return p
		}
	}
	return nil
}

func armBodies(n *ast.MatchExpr) []ast.Expr {
	var bodies []ast.Expr
	for _, arm := range n.Arms {
		if arm != nil {
			bodies = append(bodies, arm.Body)
		}
	}
	return bodies
}

// errBarePartArm reports each arm with a fixed type that does not fit the type
// joined of the arms.
func (c *checker) errBarePartArm(arms []ast.Expr, joined ast.Type) {
	for _, arm := range arms {
		switch x := arm.(type) {
		case *ast.IfExpr:
			c.errBarePartArm([]ast.Expr{x.Then, x.Else}, joined)
			continue
		case *ast.MatchExpr:
			c.errBarePartArm(armBodies(x), joined)
			continue
		}
		if p := c.barePartValue(arm, joined, c.armTypes[arm]); p != nil {
			c.errfCode(p.value.Pos(), "E031", "branch value: expected %s, got %s", p.want, p.got)
		}
	}
}

// fillsBarePart is true when want gives type arguments to a bare enum that is a
// part of got.
func (c *checker) fillsBarePart(want, got ast.Type) bool {
	ws, gs := typeChildren(want), typeChildren(got)
	if len(ws) != len(gs) {
		return false
	}
	for i, g := range gs {
		if g == nil || ws[i] == nil {
			continue
		}
		_, enum := ws[i].(ast.EnumType)
		if enum && c.bareEnum(g) && !c.bareEnum(ws[i]) || c.fillsBarePart(ws[i], g) {
			return true
		}
	}
	return false
}

// hasFixedType is true when e reads a value whose type the source text gives.
func (c *checker) hasFixedType(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Local && !c.openEnumReceiver(x)
	case *ast.FieldAccess:
		return c.hasFixedType(x.Target)
	case *ast.Index:
		return c.hasFixedType(x.Array)
	case *ast.Call:
		if id, ok := x.Callee.(*ast.Ident); ok && x.GenericCallee == "" && c.info.GenericFuncs[id.Name] == nil && !isCellNew(x) {
			sig := c.info.FuncSigs[id.Name]
			return sig != nil && !containsParamType(sig.Result)
		}
	}
	return false
}

func (c *checker) bareEnum(t ast.Type) bool {
	et, ok := t.(ast.EnumType)
	if !ok || len(et.Args) > 0 {
		return false
	}
	ed := c.info.Enums[et.Name]
	return ed != nil && len(ed.TypeParams) > 0
}

// openTypeArgBinders gives the arguments of call that bind the type parameter tp of
// fn: those of a bare tp parameter, and the indexes of those whose parameter
// type names tp in a part. It is false when an argument has a fixed type.
func (c *checker) openTypeArgBinders(call *ast.Call, fn *ast.FuncDecl, tp string) (bound []ast.Expr, nested []int, open bool) {
	for j, p := range fn.Params {
		if j >= len(call.Args) {
			break
		}
		if pt, ok := p.Type.(ast.ParamType); ok && pt.Name == tp {
			if !emptyMapLit(call.Args[j]) && !c.openNumericArg(call.Args[j]) {
				return nil, nil, false
			}
			bound = append(bound, call.Args[j])
		} else if typeMentionsParam(p.Type, tp) {
			if !c.openParamParts(p.Type, tp, call.Args[j]) {
				return nil, nil, false
			}
			nested = append(nested, j)
		}
	}
	return bound, nested, true
}

func (c *checker) settleGenericCallByHint(e ast.Expr, hint ast.Type) {
	call, fn, declared := c.genericCallProjection(e)
	if call == nil {
		c.settleLitArrayStepCall(e, hint)
		return
	}
	refused := map[int]map[string]ast.Type{}
	for i, tp := range fn.TypeParams {
		if whole, ok := c.compositeResultBinding(declared, hint, tp); ok && c.openCompositeTypeArg(fn, call, tp, call.TypeArgs[i], whole) {
			// A float literal does not fit an integer literal part of the
			// destination. The store of the call reports it.
			if len(c.floatArgs(call, fn, tp, settledLiteralParts(whole))) > len(c.floatArgs(call, fn, tp, whole)) || c.floatReceiver(call, fn, tp, whole) {
				continue
			}
			if c.refuseFloatArgs(call, fn, tp, whole, refused) {
				if have := call.TypeArgs[i]; c.holdsBareEnum(have) {
					// The label of an argument keeps an enum that has no type argument.
					for _, a := range c.floatArgs(call, fn, tp, whole) {
						if refused[a.j] != nil {
							refused[a.j][tp] = have
						}
					}
				}
			} else {
				c.settleCompositeTypeArg(fn, call, tp, whole)
				if c.argsRefuseTypeArg(fn, call, tp, call.TypeArgs[i], whole) {
					call.TypeArgs[i] = c.literalPartsAt(fn, call, tp, call.TypeArgs[i], whole)
					continue
				}
			}
			call.TypeArgs[i] = whole
			continue
		}
		want, ok := c.genericResultBinding(declared, hint, tp)
		// A float type argument is stored as f64, so only its arguments
		// show that it is still open.
		if !ok || !isPolymorphicNumeric(call.TypeArgs[i]) && !bareMap(call.TypeArgs[i]) && !isFloat(call.TypeArgs[i]) {
			continue
		}
		bound, nested, open := c.openTypeArgBinders(call, fn, tp)
		if !open && isInteger(want) && c.refusedBesideFunc(call, fn, tp, want, refused) {
			call.TypeArgs[i] = want
			continue
		}
		follows := isPolymorphicNumeric(call.TypeArgs[i]) && (isFloat(want) || !isFloat(call.TypeArgs[i]))
		if c.followsOpenFloat(call, i) {
			follows = isFloat(want)
		}
		if !open && settledNumeric(want) && follows && c.openBesideFunc(call, fn, tp) {
			call.TypeArgs[i] = want
			for j, p := range fn.Params {
				if j < len(call.Args) && typeMentionsParam(p.Type, tp) {
					c.settleBesideFunc(fn, call, j, tp, want)
				}
			}
			continue
		}
		// A float of the receiver, or one that a read gives, keeps its type at an
		// integer destination. The destination then refuses the result.
		ofRecv := call.Method != nil && typeMentionsParam(fn.Params[0].Type, tp) && !c.integerReceiver(call, fn, tp)
		if !open || isInteger(want) && isFloat(call.TypeArgs[i]) && (ofRecv || len(c.floatArgs(call, fn, tp, want)) == 0) {
			continue
		}
		if !c.refuseFloatArgs(call, fn, tp, want, refused) {
			for _, a := range bound {
				c.settleNumeric(a, want)
			}
			for _, j := range nested {
				c.settleParamParts(fn, call, j, tp, want)
			}
		}
		// An integer literal local does not become a float, so the type
		// argument that it binds stays an integer. The check of the instance
		// reports a read of a literal beside a float, and a local after one.
		beside := isFloat(call.TypeArgs[i])
		if isFloat(want) && slices.ContainsFunc(bound, func(a ast.Expr) bool { return c.keptInts[a] && !(beside && (a != bound[0] || c.readsLiteralPart(a))) }) {
			call.TypeArgs[i] = c.polymorphicIntDefault(bound...)
			continue
		}
		call.TypeArgs[i] = want
	}
	c.errRefusedArgs(call, fn, refused)
	if call == e && len(refused) == 0 {
		c.takeDest(call, c.settledProjectionType(call), hint)
	}
}

// promoteLiteralParts makes the integer literals of a call such as `mk(2)`
// floats with an open width, where t, the type of its result, has a float at
// the part that they bind. It reports false, with no change, when a part is
// not a literal.
func (c *checker) promoteLiteralParts(call *ast.Call, t ast.Type) bool {
	fn := c.genericCallOf(call)
	if fn == nil || c.shadowedGenericCalls[call] {
		return false
	}
	want := map[string]ast.Type{}
	if !c.unifyType(fn.ReturnType, t, want) {
		return false
	}
	var literals []ast.Expr
	var floats []int
	for k, tp := range fn.TypeParams {
		if !isFloat(want[tp]) || !isPolymorphicNumeric(call.TypeArgs[k]) {
			return false
		}
		parts, ok := typeParamArgParts(fn, call, tp)
		if !ok || len(parts) == 0 {
			return false
		}
		open := true
		for _, p := range parts {
			c.walkLitInitParts(p.arg, p.path, func(e ast.Expr, rest []int) {
				open = open && len(rest) == 0 && c.openNumericArg(e) && !c.readsIntLitLocal(e)
				literals = append(literals, e)
			})
		}
		if !open {
			return false
		}
		floats = append(floats, k)
	}
	for _, e := range literals {
		c.promoteIntLiterals(e, ast.FloatType{Polymorphic: true})
	}
	for _, k := range floats {
		call.TypeArgs[k] = ast.FloatType{Width: 64}
	}
	return len(floats) > 0
}

// promoteLiteralCallArgs makes each argument of a float call that is a call
// of integer literals, such as the `id(1)` of `pr(id(1), 2.5)`, a float call
// with an open width. It reports whether the call then has an open width.
func (c *checker) promoteLiteralCallArgs(call *ast.Call) bool {
	fn := c.genericCallOf(call)
	if fn == nil {
		return false
	}
	for k, tp := range fn.TypeParams {
		parts, ok := typeParamArgParts(fn, call, tp)
		if !ok || !isFloat(call.TypeArgs[k]) {
			continue
		}
		for _, p := range parts {
			if len(p.path) > 0 {
				continue
			}
			arg := signedOperand(p.arg)
			if sum, ok := arg.(*ast.Binary); ok && c.intLiteralTree(sum) {
				c.promoteIntLiterals(sum, ast.FloatType{Polymorphic: true})
				continue
			}
			if readRoot(arg) != arg {
				c.promoteIntLiterals(arg, ast.FloatType{Polymorphic: true})
				continue
			}
			nested, isCall := arg.(*ast.Call)
			if !isCall {
				continue
			}
			if _, at := c.literalCallArgs(nested); at >= 0 && !isFloat(nested.TypeArgs[at]) {
				c.promoteIntLiterals(nested, ast.FloatType{Polymorphic: true})
			} else {
				c.promoteLiteralCallArgs(nested)
			}
		}
	}
	return c.openFloatCall(call)
}

// errKeptIntCallElems reports each element of an array literal whose type
// differs from the type of the first element, when an element holds a generic
// call that keeps an integer type argument where join has a float. The report
// waits for the type of the literal local of such a call. It gives the type
// of the first element, or nil when no element holds such a call.
func (c *checker) errKeptIntCallElems(elems []ast.Expr, types []ast.Type, join ast.Type) ast.Type {
	var leader *litLocal
	kept := false
	own := func(i int) ast.Type {
		t, ll := c.keptIntCallsType(elems[i], join, c.polymorphicIntDefault(), false)
		if t == nil {
			return types[i]
		}
		kept = true
		leader = cmp.Or(leader, ll)
		return t
	}
	first := own(0)
	var differ []int
	for i := range elems[1:] {
		if t := own(i + 1); t != nil && first != nil && !ast.Equal(t, first) {
			differ = append(differ, i+1)
		}
	}
	if !kept || first == nil {
		return nil
	}
	for _, i := range differ {
		c.markUnjoined(elems[i])
	}
	report := func() {
		for _, i := range differ {
			c.errfCode(elems[i].Pos(), "E034", "array element: expected %s, got %s", own(0), own(i))
		}
	}
	if leader == nil || leader.fixed {
		report()
	} else {
		leader.onFix = append(leader.onFix, func(ast.NumberType) { report() })
	}
	// The type of the array follows the literal local.
	if t, _ := c.keptIntCallsType(elems[0], join, ast.NumberType{Polymorphic: true}, false); t != nil {
		return t
	}
	return first
}

// errKeptIntCallArms reports the first arm of a value match whose type
// differs from the type of the first arm, when an arm yields a generic call
// that keeps an integer type argument where join has a float. It gives the
// type of the first arm, or nil when it reports nothing.
func (c *checker) errKeptIntCallArms(arms []*ast.MatchExprArm, join ast.Type) ast.Type {
	var first ast.Type
	for _, arm := range arms {
		if arm == nil {
			continue
		}
		own := c.keptArmCallsOr(arm.Body, join, join)
		if first == nil {
			first = own
		} else if !ast.Equal(own, first) {
			c.errBranches(arm.Body, arm.P, "match arms have incompatible types: %s vs %s", first, own)
			return first
		}
	}
	return nil
}

// keptIntCallsOr is the type that keptIntCallsType gives e, or other when
// that type is nil.
func (c *checker) keptIntCallsOr(e ast.Expr, want, other ast.Type) ast.Type {
	if t, _ := c.keptIntCallsType(e, want, c.polymorphicIntDefault(), false); t != nil {
		return t
	}
	return other
}

// keptArmCallsOr is keptIntCallsOr for the branch e of a value if or match. A
// branch converts a call that is a whole number value to a float.
func (c *checker) keptArmCallsOr(e ast.Expr, want, other ast.Type) ast.Type {
	if t, _ := c.keptIntCallsType(e, want, c.polymorphicIntDefault(), true); t != nil {
		return t
	}
	return other
}

// keptIntCallsType is want with the type that keptIntCallType gives a generic
// call that e yields, as a whole value or as a part of a tuple or array
// literal. It also gives the literal group of that call. Each is nil when e
// yields no such call. arm is true for a branch of a value if or match, which
// converts a call that is a whole number value.
func (c *checker) keptIntCallsType(e ast.Expr, want, open ast.Type, arm bool) (ast.Type, *litLocal) {
	for _, leaf := range valueLeaves(e) {
		switch x := leaf.(type) {
		case *ast.TupleLit:
			wt, ok := want.(ast.TupleType)
			if !ok || len(wt.Elems) != len(x.Elems) {
				continue
			}
			var leader *litLocal
			elems := slices.Clone(wt.Elems)
			for i, el := range x.Elems {
				if t, ll := c.keptIntCallsType(el, wt.Elems[i], open, arm); t != nil {
					elems[i] = t
					leader = cmp.Or(leader, ll)
				} else if isFloat(wt.Elems[i]) && c.intLiteralTree(el) {
					// The values do not join, so an integer literal stays an integer.
					elems[i] = c.polymorphicIntDefault(el)
				}
			}
			if leader != nil {
				wt.Elems = elems
				return wt, leader
			}
		case *ast.ArrayLit:
			wa, ok := want.(ast.ArrayType)
			if !ok {
				continue
			}
			for _, el := range x.Elems {
				if t, ll := c.keptIntCallsType(el, wa.Elem, open, false); t != nil {
					wa.Elem = t
					return wa, ll
				}
			}
		default:
			if arm && isFloat(want) {
				continue
			}
			if t, ll := c.keptIntCallType(leaf, want, open); t != nil {
				return t, ll
			}
		}
	}
	return nil, nil
}

// keptIntCallType gives the type of the generic call e with its integer
// type arguments, when a type argument of e follows an integer literal local
// and want has a float at a place of that type parameter. An integer local
// does not become a float. It is nil for each other value.
func (c *checker) keptIntCallType(e ast.Expr, want, open ast.Type) (ast.Type, *litLocal) {
	call, fn, declared := c.genericCallProjection(e)
	if call == nil {
		return nil, nil
	}
	var leader *litLocal
	sub := make(map[string]ast.Type, len(fn.TypeParams))
	for k, tp := range fn.TypeParams {
		sub[tp] = call.TypeArgs[k]
		ll := c.litFollowLeaders[call][k]
		if ll == nil || ll.float {
			continue
		}
		paths, _ := paramPaths(declared, tp, nil)
		if slices.ContainsFunc(paths, func(path []int) bool { return isFloat(typeAt(want, path)) }) {
			if isPolymorphicNumeric(sub[tp]) {
				sub[tp] = open
			}
			leader = cmp.Or(leader, ll)
		}
	}
	if leader == nil {
		return nil, nil
	}
	return c.resolveProj(substituteType(declared, sub)), leader
}

// argsRefuseTypeArg reports an argument of call at a place of the type
// parameter tp of fn that does not take the type want once it is settled. The
// type argument was have before the settle.
func (c *checker) argsRefuseTypeArg(fn *ast.FuncDecl, call *ast.Call, tp string, have, want ast.Type) bool {
	for j, p := range fn.Params {
		if j >= len(call.Args) || !typeMentionsParam(p.Type, tp) {
			continue
		}
		prior := substituteType(p.Type, map[string]ast.Type{tp: have})
		got := c.postSettleType(call.Args[j], prior)
		if got != nil && !c.assignable(substituteType(p.Type, map[string]ast.Type{tp: want}), got) {
			return true
		}
	}
	return false
}

// literalPartsAt is want, a type of the type parameter tp of fn, with the
// part of have at each integer part of want where an argument of call gives
// a float literal.
func (c *checker) literalPartsAt(fn *ast.FuncDecl, call *ast.Call, tp string, have, want ast.Type) ast.Type {
	paths, ok := numberPartPaths(have, want, nil)
	parts, partsOK := typeParamArgParts(fn, call, tp)
	if !ok || !partsOK {
		return have
	}
	out := want
	for _, path := range paths {
		if !isInteger(typeAt(want, path)) {
			continue
		}
		for _, a := range parts {
			c.walkLitInitParts(a.arg, append(slices.Clone(a.path), path...), func(e ast.Expr, rest []int) {
				if len(rest) == 0 && c.floatLitTree(e) {
					out = withTypeAt(out, path, typeAt(have, path))
				}
			})
		}
	}
	return out
}

// floatJoinedLabels gives the labels of the refused argument i of call. An
// integer part that only literals give, one of them a float literal, is a
// float in the binding of its type parameter and in the type of the argument.
func (c *checker) floatJoinedLabels(call *ast.Call, fn *ast.FuncDecl, i int, sub map[string]ast.Type, at ast.Type) (map[string]ast.Type, ast.Type) {
	if len(fn.Params) != len(call.Args) {
		return sub, at
	}
	want := maps.Clone(sub)
	for _, tp := range fn.TypeParams {
		parts, ok := typeParamArgParts(fn, call, tp)
		if !ok || sub[tp] == nil || c.writtenParams[tp] {
			continue
		}
		for _, path := range numberPaths(sub[tp], nil) {
			literals, float := true, false
			for _, a := range parts {
				c.walkLitInitParts(a.arg, append(slices.Clone(a.path), path...), func(e ast.Expr, rest []int) {
					isLit, litFloat := bareNumberLit(e)
					isFloat := len(rest) == 0 && (litFloat || c.floatLitTree(e))
					literals = literals && len(rest) == 0 && !c.integral(e) && (isLit || isFloat || c.intLiteralTree(e))
					float = float || isFloat
				})
			}
			if !literals || !float {
				continue
			}
			if isInteger(typeAt(want[tp], path)) {
				want[tp] = withTypeAt(want[tp], path, ast.FloatType{Width: 64})
			}
			own, _ := paramPaths(fn.Params[i].Type, tp, nil)
			for _, pp := range own {
				if whole := append(slices.Clone(pp), path...); isInteger(typeAt(at, whole)) {
					at = withTypeAt(at, whole, ast.FloatType{Width: 64})
				}
			}
		}
	}
	return want, at
}

// bareNumberLit reports a number literal, with or without a sign, and
// whether it is a float. A literal that a join made a float is a float.
func bareNumberLit(e ast.Expr) (bool, bool) {
	if u, ok := e.(*ast.Unary); ok && (u.Op == "-" || u.Op == "+") {
		e = u.Operand
	}
	switch x := e.(type) {
	case *ast.NumberLit:
		return true, x.IsFloat || x.FloatWidth != 0
	case *ast.FloatLit:
		return true, true
	}
	return false, false
}

// numberPaths gives the path of each integer part and each float part of t.
func numberPaths(t ast.Type, path []int) [][]int {
	var parts []ast.Type
	switch x := t.(type) {
	case ast.NumberType, ast.FloatType:
		return [][]int{slices.Clone(path)}
	case ast.TupleType:
		parts = x.Elems
	case ast.ArrayType:
		parts = []ast.Type{x.Elem}
	case ast.EnumType:
		parts = x.Args
	case ast.StructType:
		parts = x.Args
	}
	var out [][]int
	for k, part := range parts {
		out = append(out, numberPaths(part, append(slices.Clone(path), k))...)
	}
	return out
}

// floatLitTree reports a tree of float literals with no integer literal. A
// read of a composite literal is not such a tree.
func (c *checker) floatLitTree(e ast.Expr) bool {
	_, isInt := c.litTreeLocals(e, nil)
	_, isFloat := c.litFloatTreeLocals(e, nil)
	return isFloat && !isInt && len(c.litReadParts(signedOperand(e))) == 0
}

// refuseFloatArgs adds to refused each argument of call that gives a float
// literal where the destination of the call gives the type parameter tp of fn an
// integer type, as want does. refused gives the label of tp for the argument.
// It is true when there is such an argument.
func (c *checker) refuseFloatArgs(call *ast.Call, fn *ast.FuncDecl, tp string, want ast.Type, refused map[int]map[string]ast.Type) bool {
	args := c.floatArgs(call, fn, tp, want)
	for _, a := range args {
		// The destination refuses the float literals of a nested open call at that call.
		if inner := signedOperand(call.Args[a.j]); isBareParam(fn.Params[a.j].Type) && c.openGenericCall(inner) {
			c.settleGenericCallByHint(inner, want)
			continue
		}
		if refused[a.j] == nil {
			refused[a.j] = map[string]ast.Type{}
		}
		refused[a.j][tp] = a.label
	}
	return len(args) > 0
}

// errRefusedArgs reports each argument in refused one time, with the type
// arguments of call for the type parameters of fn.
func (c *checker) errRefusedArgs(call *ast.Call, fn *ast.FuncDecl, refused map[int]map[string]ast.Type) {
	want := declArgs(fn.TypeParams, call.TypeArgs)
	for _, j := range slices.Sorted(maps.Keys(refused)) {
		got := maps.Clone(want)
		maps.Copy(got, refused[j])
		c.errArgMismatch(call, j, false, substituteType(fn.Params[j].Type, want), substituteType(fn.Params[j].Type, got))
	}
}

// refusedBesideFunc does refuseFloatArgs for a function call in which a lambda
// with a literal result also binds tp, such as `pick(Some(3.5), () => 4)`.
func (c *checker) refusedBesideFunc(call *ast.Call, fn *ast.FuncDecl, tp string, want ast.Type, refused map[int]map[string]ast.Type) bool {
	return call.Method == nil && c.openBesideFunc(call, fn, tp) && c.refuseFloatArgs(call, fn, tp, want, refused)
}

// openBesideFunc reports that a lambda with a literal result binds the type
// parameter tp of fn in call, and that each other argument that binds tp is open.
func (c *checker) openBesideFunc(call *ast.Call, fn *ast.FuncDecl, tp string) bool {
	beside := false
	for j, p := range fn.Params {
		if j >= len(call.Args) || !typeMentionsParam(p.Type, tp) {
			continue
		}
		if c.literalFuncResult(p.Type, tp, call.Args[j]) {
			beside = true
		} else if isBareParam(p.Type) && !c.openNumericArg(call.Args[j]) || !isBareParam(p.Type) && !c.openParamParts(p.Type, tp, call.Args[j]) {
			return false
		}
	}
	return beside
}

// settleBesideFunc gives argument j of call, a literal or a lambda with a
// literal result, the type want for the type parameter tp of fn.
func (c *checker) settleBesideFunc(fn *ast.FuncDecl, call *ast.Call, j int, tp string, want ast.Type) {
	if c.literalFuncResult(fn.Params[j].Type, tp, call.Args[j]) {
		c.settleLitFuncValue(call.Args[j], &ast.FuncType{Result: want})
		return
	}
	c.settleParamParts(fn, call, j, tp, want)
}

// floatArg is an argument j that gives a float literal where an integer
// part of a type argument is. label is that type argument with f64 at each
// such part.
type floatArg struct {
	j     int
	label ast.Type
}

// floatArgs gives each argument of call that gives a float literal where
// want, the type of the type parameter tp of fn, has an integer type.
func (c *checker) floatArgs(call *ast.Call, fn *ast.FuncDecl, tp string, want ast.Type) []floatArg {
	var args []floatArg
	for j, p := range fn.Params {
		if j >= len(call.Args) {
			break
		}
		paths, ok := paramPaths(p.Type, tp, nil)
		if !ok {
			continue
		}
		label := want
		for _, path := range paths {
			c.walkLitInitParts(call.Args[j], path, func(e ast.Expr, rest []int) {
				if len(rest) == 0 {
					label = c.floatLitParts(e, want, label, nil)
				}
			})
		}
		if !ast.Equal(label, want) {
			args = append(args, floatArg{j, label})
		}
	}
	return args
}

// floatReceiver reports a method call with a float literal in its receiver where
// want, the type of the type parameter tp of fn, has an integer type. The
// destination of the call refuses it, and the receiver keeps its type.
func (c *checker) floatReceiver(call *ast.Call, fn *ast.FuncDecl, tp string, want ast.Type) bool {
	return call.Method != nil && slices.ContainsFunc(c.floatArgs(call, fn, tp, want), func(a floatArg) bool { return a.j == 0 })
}

// integerReceiver reports a method call whose receiver gives the type parameter
// tp of fn integer literals only, such as `Some(3).unwrap_or(4.5)`.
func (c *checker) integerReceiver(call *ast.Call, fn *ast.FuncDecl, tp string) bool {
	paths, ok := paramPaths(fn.Params[0].Type, tp, nil)
	ok = ok && len(paths) > 0
	for _, path := range paths {
		c.walkLitInitParts(call.Args[0], path, func(e ast.Expr, rest []int) {
			for _, part := range c.litReadPartsOrSelf(signedOperand(e)) {
				_, isInt := c.litTreeLocals(part, nil)
				ok = ok && isInt && len(rest) == 0
			}
		})
	}
	return ok
}

// floatLitParts is label with f64 at each part at path where want, the type
// of that part, has an integer type and e has a float literal. An array
// literal that joins an integer literal with a float literal is no float
// literal, so the search does not go into it.
func (c *checker) floatLitParts(e ast.Expr, want, label ast.Type, path []int) ast.Type {
	switch w := want.(type) {
	case ast.NumberType:
		if !w.Polymorphic && c.floatLitTree(e) {
			return withTypeAt(label, path, ast.FloatType{Width: 64})
		}
	case ast.ArrayType:
		if a, ok := e.(*ast.ArrayLit); ok && !c.literalJoin(a.Elems) {
			for _, el := range a.Elems {
				label = c.floatLitParts(el, w.Elem, label, append(slices.Clone(path), 0))
			}
		}
	case ast.TupleType:
		if t, ok := e.(*ast.TupleLit); ok && len(t.Elems) == len(w.Elems) {
			for i, el := range t.Elems {
				label = c.floatLitParts(el, w.Elems[i], label, append(slices.Clone(path), i))
			}
		}
	}
	return label
}

// openNumericArg reports an argument whose type is still open: a literal
// tree, an open generic call, a read of a literal with open parts, a branch where
// each arm is open, or arithmetic over them, such as `-id(2.5)`.
func (c *checker) openNumericArg(e ast.Expr) bool {
	if unsettledNumericShape(e) || c.openGenericCall(e) || c.literalArg(e) {
		return true
	}
	switch x := e.(type) {
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		leaves := valueLeaves(x)
		return len(leaves) > 0 && !slices.ContainsFunc(leaves, func(leaf ast.Expr) bool {
			return leaf == e || !c.openNumericArg(leaf)
		})
	case *ast.FieldAccess, *ast.Index, *ast.TryOp:
		if c.openCallRead(x) {
			return true
		}
		parts := c.litReadParts(x)
		return len(parts) > 0 && !slices.ContainsFunc(parts, func(p ast.Expr) bool { return !c.openNumericArg(p) })
	case *ast.Unary:
		return (x.Op == "-" || x.Op == "+") && c.openNumericArg(x.Operand)
	case *ast.Binary:
		if x.IntWidth != 0 || x.FloatWidth != 0 || x.IsStringConcat {
			return false
		}
		switch x.Op {
		case "+", "-", "*", "/":
			return c.openNumericArg(x.Left) && c.openNumericArg(x.Right)
		}
	}
	return false
}

// openCallRead reports a read e of a part of a generic call that only literals
// bind, such as `id([2, 3])[0]`, while the part has no width.
func (c *checker) openCallRead(e ast.Expr) bool {
	call, ok := readRoot(e).(*ast.Call)
	return ok && slices.ContainsFunc(call.TypeArgs, openComposite) && isPolymorphicNumeric(c.numericTypes[e])
}

func (c *checker) openGenericCall(e ast.Expr) bool {
	call, _, _ := c.genericCallProjection(e)
	if call == nil {
		return false
	}
	for _, ta := range call.TypeArgs {
		if isPolymorphicNumeric(ta) {
			return true
		}
	}
	return c.openFloatCall(call)
}

func (c *checker) genericCallProjection(e ast.Expr) (*ast.Call, *ast.FuncDecl, ast.Type) {
	switch x := e.(type) {
	case *ast.Call:
		id, ok := x.Callee.(*ast.Ident)
		if !ok || c.shadowedGenericCalls[x] {
			return nil, nil, nil
		}
		fn, isGen := c.info.GenericFuncs[id.Name]
		if !isGen || len(x.TypeArgs) != len(fn.TypeParams) {
			return nil, nil, nil
		}
		return x, fn, fn.ReturnType
	case *ast.FieldAccess:
		call, fn, t := c.genericCallProjection(x.Target)
		if call == nil {
			return nil, nil, nil
		}
		if ft := c.declaredFieldType(t, x.Field); ft != nil {
			return call, fn, ft
		}
	case *ast.Index:
		source := elementSource(x)
		if source == nil {
			return nil, nil, nil
		}
		call, fn, t := c.genericCallProjection(source)
		if call == nil {
			return nil, nil, nil
		}
		if at, ok := t.(ast.ArrayType); ok {
			return call, fn, at.Elem
		}
	case *ast.TryOp:
		call, fn, t := c.genericCallProjection(x.Inner)
		if payload := c.declaredPayload(t); call != nil && payload != nil {
			return call, fn, payload
		}
	}
	return nil, nil, nil
}

// declaredPayload is the type that `?` reads from a value of the type t, or nil.
func (c *checker) declaredPayload(t ast.Type) ast.Type {
	et, ok := t.(ast.EnumType)
	if !ok {
		return nil
	}
	shape, ok := c.info.TryShapes[et.Name]
	if !ok {
		return nil
	}
	payload, _ := c.tryPayloadType(et, shape.Ok)
	return payload
}

func (c *checker) declaredFieldType(t ast.Type, field string) ast.Type {
	switch tt := t.(type) {
	case ast.TupleType:
		if idx, err := strconv.Atoi(field); err == nil && idx >= 0 && idx < len(tt.Elems) {
			return tt.Elems[idx]
		}
	case ast.StructType:
		sd, ok := c.info.Structs[tt.Name]
		if !ok || len(sd.TypeParams) != len(tt.Args) {
			return nil
		}
		sub := make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = tt.Args[i]
		}
		for _, f := range sd.Fields {
			if f.Name == field {
				return substituteType(f.Type, sub)
			}
		}
	}
	return nil
}

// openCallPlace is true for an open generic call, or a field or an element
// of one, such as `of2([3, 1]).v`, whose type still holds an open literal.
func (c *checker) openCallPlace(e ast.Expr) bool {
	if call, _, _ := c.genericCallProjection(e); call != nil {
		t := c.settledProjectionType(e)
		return t == nil || holdsPolymorphicNumeric(t)
	}
	part := c.partOfWhole(e)
	return part != nil && holdsPolymorphicNumeric(part)
}

// settledPartOfWhole is the type of the element or the field e of a call whose
// type parameter a composite binds as a whole, or nil while it is open.
func (c *checker) settledPartOfWhole(e ast.Expr) ast.Type {
	if part := c.partOfWhole(e); part != nil && !holdsPolymorphicNumeric(part) {
		return part
	}
	return nil
}

// partOfWhole is settledPartOfWhole for a part that can hold open numbers.
func (c *checker) partOfWhole(e ast.Expr) ast.Type {
	target := readTarget(e)
	if target == nil {
		return nil
	}
	var whole ast.Type
	if call, _, _ := c.genericCallProjection(target); call != nil {
		whole = c.settledProjectionType(target)
	} else {
		whole = c.partOfWhole(target)
	}
	if fa, ok := e.(*ast.FieldAccess); ok {
		return c.declaredFieldType(whole, fa.Field)
	}
	if _, ok := e.(*ast.TryOp); ok {
		return c.declaredPayload(whole)
	}
	if at, ok := whole.(ast.ArrayType); ok {
		return at.Elem
	}
	return nil
}

func (c *checker) settledProjectionType(e ast.Expr) ast.Type {
	call, fn, declared := c.genericCallProjection(e)
	if call == nil {
		return c.settledPartOfWhole(e)
	}
	sub := make(map[string]ast.Type, len(fn.TypeParams))
	for i, tp := range fn.TypeParams {
		if typeMentionsParam(declared, tp) && (isPolymorphicNumeric(call.TypeArgs[i]) || c.openFloatArg(call, fn, i)) {
			return nil
		}
		sub[tp] = call.TypeArgs[i]
	}
	return c.resolveProj(substituteType(declared, sub))
}

// openPartsTake reports a type that differs from want only in open number
// parts, where want has a settled number of the same kind.
func openPartsTake(have, want ast.Type) bool {
	switch h := have.(type) {
	case ast.NumberType:
		if !h.Polymorphic {
			return ast.Equal(have, want)
		}
		// An open part beside a typed part stays open.
		switch want.(type) {
		case ast.NumberType, ast.FloatType:
			return true
		}
		return false
	case ast.FloatType:
		if !h.Polymorphic {
			return ast.Equal(have, want)
		}
		_, ok := want.(ast.FloatType)
		return ok
	case ast.TupleType:
		w, ok := want.(ast.TupleType)
		if !ok || len(w.Elems) != len(h.Elems) {
			return false
		}
		for i := range h.Elems {
			if !openPartsTake(h.Elems[i], w.Elems[i]) {
				return false
			}
		}
		return true
	case ast.ArrayType:
		w, ok := want.(ast.ArrayType)
		return ok && openPartsTake(h.Elem, w.Elem)
	case ast.SliceType:
		w, ok := want.(ast.SliceType)
		return ok && openPartsTake(h.Elem, w.Elem)
	case ast.StructType:
		w, ok := want.(ast.StructType)
		if !ok || w.Name != h.Name || len(w.Args) != len(h.Args) {
			return false
		}
		for i := range h.Args {
			if !openPartsTake(h.Args[i], w.Args[i]) {
				return false
			}
		}
		return true
	case ast.EnumType:
		w, ok := want.(ast.EnumType)
		if !ok || w.Name != h.Name || len(w.Args) != len(h.Args) {
			return false
		}
		for i := range h.Args {
			// A part that the literal leaves unbound takes any type.
			if !unboundEnumArg(h.Args[i]) && !openPartsTake(h.Args[i], w.Args[i]) {
				return false
			}
		}
		return true
	}
	return ast.Equal(have, want)
}

func holdsPolymorphicNumeric(t ast.Type) bool {
	switch tt := t.(type) {
	case ast.TupleType:
		return slices.ContainsFunc(tt.Elems, holdsPolymorphicNumeric)
	case ast.ArrayType:
		return holdsPolymorphicNumeric(tt.Elem)
	case ast.SliceType:
		return holdsPolymorphicNumeric(tt.Elem)
	case ast.StructType:
		return slices.ContainsFunc(tt.Args, holdsPolymorphicNumeric)
	case ast.EnumType:
		return slices.ContainsFunc(tt.Args, holdsPolymorphicNumeric)
	}
	return isPolymorphicNumeric(t)
}

// joinStringParamToStr gives str to a type parameter that only bare T parts
// of an owned string settled, when that lets want take got. Those parts then
// lend, so the order of the parts has no effect.
func (c *checker) joinStringParamToStr(want, got ast.Type, sub map[string]ast.Type, tps []string, blocked map[string]bool) bool {
	for _, tp := range tps {
		if _, owned := sub[tp].(ast.StringType); !owned || blocked[tp] || !typeMentionsParam(want, tp) {
			continue
		}
		trial := maps.Clone(sub)
		trial[tp] = ast.StrType{}
		if c.unifyType(want, got, trial) {
			maps.Copy(sub, trial)
			return true
		}
	}
	return false
}

// blockSettledParams marks each type parameter of want that got settles in a
// position other than a bare T of an owned string.
func blockSettledParams(want, got ast.Type, tps []string, blocked map[string]bool) {
	_, owned := got.(ast.StringType)
	for _, tp := range tps {
		if typeMentionsParam(want, tp) && !(owned && ast.Equal(want, ast.ParamType{Name: tp})) {
			blocked[tp] = true
		}
	}
}

func typeMentionsParam(t ast.Type, tp string) bool {
	return !ast.Equal(substituteType(t, map[string]ast.Type{tp: ast.BoolType{}}), t)
}

// compositeResultBinding is the composite type that hint gives the type
// parameter tp of the result type declared.
func (c *checker) compositeResultBinding(declared ast.Type, hint ast.Type, tp string) (ast.Type, bool) {
	sub := map[string]ast.Type{}
	if !c.unifyType(declared, hint, sub) {
		return nil, false
	}
	want, ok := sub[tp]
	return want, ok && isCompositeType(want)
}

func (c *checker) genericResultBinding(declared ast.Type, hint ast.Type, tp string) (ast.Type, bool) {
	sub := map[string]ast.Type{}
	if !c.unifyType(declared, hint, sub) {
		return nil, false
	}
	want, ok := sub[tp]
	if !ok || isPolymorphicNumeric(want) {
		return nil, false
	}
	switch w := want.(type) {
	case ast.NumberType, ast.FloatType:
		return want, true
	case ast.StructType:
		return want, w.Name == "Map" && len(w.Args) == 2 && !c.holdsOpenEnum(want)
	}
	return nil, false
}

func (c *checker) unsettledIntLitExceeds(e ast.Expr, negated bool, t ast.NumberType) bool {
	if parts := c.litReadParts(e); len(parts) > 0 {
		return slices.ContainsFunc(parts, func(p ast.Expr) bool { return c.unsettledIntLitExceeds(p, false, t) })
	}
	switch x := e.(type) {
	case *ast.NumberLit:
		if x.IsFloat || x.Width != 0 {
			return false
		}
		return ast.IntLitOutOfRange(x, negated, t) != ""
	case *ast.Unary:
		switch x.Op {
		case "-":
			return c.unsettledIntLitExceeds(x.Operand, !negated, t)
		case "+":
			return c.unsettledIntLitExceeds(x.Operand, negated, t)
		}
	case *ast.Binary:
		if x.IntWidth != 0 || x.FloatWidth != 0 || x.IsStringConcat {
			return false
		}
		switch x.Op {
		case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "+|", "-|", "*|", "<<|":
			return c.unsettledIntLitExceeds(x.Left, false, t) || c.unsettledIntLitExceeds(x.Right, false, t)
		}
	case *ast.IfExpr:
		return c.unsettledIntLitExceeds(x.Then, false, t) || c.unsettledIntLitExceeds(x.Else, false, t)
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			if arm != nil && c.unsettledIntLitExceeds(arm.Body, false, t) {
				return true
			}
		}
	case *ast.BlockExpr:
		return c.unsettledIntLitExceeds(x.Tail, false, t)
	case *ast.Call, *ast.FieldAccess, *ast.Index, *ast.TryOp:
		call, fn, declared := c.genericCallProjection(x)
		if call == nil {
			if step, ok := x.(*ast.Call); ok && litStepRoot(step) != x {
				held := append(arrayElemExprs(step.Args[:1]), step.Args[0], step.Args[len(step.Args)-1])
				return slices.ContainsFunc(held, func(e ast.Expr) bool { return c.unsettledIntLitExceeds(e, false, t) })
			}
			if slices.ContainsFunc(c.wholeBoundReadParts(x), func(p ast.Expr) bool { return c.unsettledIntLitExceeds(p, false, t) }) {
				return true
			}
			if ix, ok := x.(*ast.Index); ok && c.unsettledIntLitExceeds(ix.Array, false, t) {
				return true
			}
			return slices.ContainsFunc(readsOfBranches(x), func(e ast.Expr) bool { return c.unsettledIntLitExceeds(e, false, t) })
		}
		for k, tp := range fn.TypeParams {
			if !typeMentionsParam(declared, tp) || !holdsPolymorphicNumeric(call.TypeArgs[k]) {
				continue
			}
			for i, p := range fn.Params {
				if i >= len(call.Args) {
					break
				}
				parts, ok := c.paramBoundParts(p.Type, call.Args[i], tp)
				if vals := c.openFuncResult(p.Type, tp, call.Args[i]); vals != nil {
					parts, ok = vals, true
				}
				if ok && slices.ContainsFunc(parts, func(e ast.Expr) bool { return c.unsettledIntLitExceeds(e, false, t) }) {
					return true
				}
			}
		}
	}
	return false
}

// wholeBoundReadParts gives the literal parts that the read e yields from a
// generic call whose result is a bare type parameter, such as `5000000000`
// in `ident([5000000000])[0]` or in `ident(((5000000000, 1), 2)).0.0`.
func (c *checker) wholeBoundReadParts(e ast.Expr) []ast.Expr {
	var target ast.Expr
	switch x := e.(type) {
	case *ast.Index:
		if x.IsString || x.IsSlice {
			return nil
		}
		target = x.Array
	case *ast.FieldAccess:
		target = x.Target
	default:
		return nil
	}
	bases := c.wholeBoundReadParts(target)
	if call, fn, declared := c.genericCallProjection(target); call != nil {
		pt, ok := declared.(ast.ParamType)
		if !ok {
			return nil
		}
		for j, p := range fn.Params {
			if j < len(call.Args) {
				parts, _ := c.paramBoundParts(p.Type, call.Args[j], pt.Name)
				bases = append(bases, parts...)
			}
		}
	}
	var out []ast.Expr
	for _, base := range bases {
		switch lit := base.(type) {
		case *ast.ArrayLit:
			if _, ok := e.(*ast.Index); ok {
				out = append(out, lit.Elems...)
			}
		case *ast.TupleLit:
			if fa, ok := e.(*ast.FieldAccess); ok {
				if k, err := strconv.Atoi(fa.Field); err == nil && k >= 0 && k < len(lit.Elems) {
					out = append(out, lit.Elems[k])
				}
			}
		case *ast.StructLit:
			if fa, ok := e.(*ast.FieldAccess); ok {
				if v := c.litStructParamField(lit, fa.Field); v != nil {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

func (c *checker) markLiteralSign(e ast.Expr, negated bool) {
	switch x := e.(type) {
	case *ast.Unary:
		switch x.Op {
		case "-":
			c.markLiteralSign(x.Operand, !negated)
		case "+":
			c.markLiteralSign(x.Operand, negated)
		}
	case *ast.NumberLit:
		if c.negatedLits == nil {
			c.negatedLits = map[*ast.NumberLit]bool{}
		}
		if _, seen := c.negatedLits[x]; !seen {
			c.negatedLits[x] = negated
		}
	}
}

func (c *checker) checkLiteralFits(lit *ast.NumberLit, t ast.NumberType, negated bool) {
	if msg := ast.IntLitOutOfRange(lit, negated, t); msg != "" {
		c.errfCode(lit.P, "E047", "%s", msg)
	}
}

type wideLit struct {
	lit  *ast.NumberLit
	path string
}

func (c *checker) checkUnsettledWideLiterals() {
	for _, w := range c.wideLits {
		lit := w.lit
		if lit.Width != 0 || lit.IsFloat {
			continue
		}
		if msg := ast.IntLitOutOfRange(lit, c.negatedLits[lit], ast.NumberType{Width: 32, Signed: true}); msg != "" {
			c.report(w.path, lit.P, "E047", msg)
		}
	}
}

func commonFloatWidth(lt, rt ast.Type) (ast.FloatType, bool) {
	ln, lOk := lt.(ast.FloatType)
	rn, rOk := rt.(ast.FloatType)
	if !lOk || !rOk {
		return ast.FloatType{}, false
	}
	if ln.Polymorphic && !rn.Polymorphic {
		return rn, true
	}
	if rn.Polymorphic && !ln.Polymorphic {
		return ln, true
	}
	if rn.NormalWidth() > ln.NormalWidth() {
		return rn, true
	}
	return ln, true
}

func (c *checker) widenIntOperand(slot *ast.Expr, srcT, targetT ast.NumberType) {
	if c.numericCasts[*slot] != nil {
		return
	}
	if srcT.Polymorphic || targetT.Polymorphic {
		return
	}
	if srcT.NormalWidth() == targetT.NormalWidth() {
		return
	}
	if nl, ok := (*slot).(*ast.NumberLit); ok && nl.Width == targetT.NormalWidth() {
		return
	}
	pos := (*slot).Pos()
	*slot = &ast.CastExpr{
		P:         pos,
		Inner:     *slot,
		Target:    targetT,
		InnerType: srcT,
	}
}

// readsFloatLitLocal reports whether e, of type t, is an open float tree that
// reads a float literal local. An integer literal beside it takes its type.
func (c *checker) readsFloatLitLocal(e ast.Expr, t ast.Type) bool {
	if ft, ok := t.(ast.FloatType); !ok || !ft.Polymorphic {
		return false
	}
	locals, open := c.litFloatTreeLocals(e, nil)
	return open && len(locals) > 0
}

// intLiteralOperand reports whether e, of type t, is an integer literal tree
// that reads no literal local.
func (c *checker) intLiteralOperand(e ast.Expr, t ast.Type) bool {
	n, ok := t.(ast.NumberType)
	return ok && n.Polymorphic && (c.intLiteralTree(e) || c.intLiteralCallPart(e))
}

// intLiteralCallPart reports whether e reads a part of a generic call whose
// arguments are all integer literals, such as `mk(2).v`.
func (c *checker) intLiteralCallPart(e ast.Expr) bool {
	if u, ok := e.(*ast.Unary); ok {
		return u.Op == "-" && c.intLiteralCallPart(u.Operand)
	}
	call, _, _ := c.genericCallProjection(readRoot(e))
	return call != nil && len(call.Args) > 0 && !slices.ContainsFunc(call.Args, func(a ast.Expr) bool {
		return !c.intLiteralLeaves(a)
	})
}

// intLiteralLeaves is intLiteralTree that also takes a composite literal and
// a part of a call, when each of their leaves is an integer literal.
func (c *checker) intLiteralLeaves(e ast.Expr) bool {
	other := func(part ast.Expr) bool { return !c.intLiteralLeaves(part) }
	switch x := e.(type) {
	case *ast.ArrayLit:
		return len(x.Elems) > 0 && !slices.ContainsFunc(x.Elems, other)
	case *ast.TupleLit:
		return !slices.ContainsFunc(x.Elems, other)
	}
	return c.intLiteralTree(e) || c.intLiteralCallPart(e)
}

// operandLabel names the type an open integer operand takes by default.
func (c *checker) operandLabel(e ast.Expr, t ast.Type) ast.Type {
	if n, ok := t.(ast.NumberType); ok && n.Polymorphic {
		return c.polymorphicIntDefault(e)
	}
	return t
}

func (c *checker) requireFloat(p ast.Position, t ast.Type, op string) {
	if t == nil {
		return
	}
	if _, ok := t.(ast.FloatType); !ok {
		c.errfCode(p, "E009", "operator %q requires float, got %s", op, t)
	}
}
func isFloat(t ast.Type) bool {
	_, ok := t.(ast.FloatType)
	return ok
}

var laneBuiltinVerbs = []string{"swap_halves", "reverse", "zip_lo", "zip_hi", "splat", "of", "lane_bits", "lane", "bitmask", "mul_add", "sqrt", "abs", "floor", "round", "min", "max", "lt", "ne", "select", "load", "load_view", "with", "load_bytes", "with_bytes", "store", "load_ptr", "from_bits", "to_bits"}

func (c *checker) registerLaneBuiltins() {
	i32 := ast.NumberType{}
	for _, lt := range []ast.LanesType{{Width: 64}, {Width: 32}} {
		p := "__" + lt.String() + "_"
		e := lt.Elem()
		arr := ast.ArrayType{Elem: e}
		bytes := ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}
		of := make([]ast.Type, lt.Lanes())
		for i := range of {
			of[i] = e
		}
		sigs := map[string]*ast.FuncType{
			"splat":      {Params: []ast.Type{e}, Result: lt},
			"of":         {Params: of, Result: lt},
			"lane":       {Params: []ast.Type{lt, i32}, Result: e},
			"lane_bits":  {Params: []ast.Type{lt, i32}, Result: ast.NumberType{Width: lt.Width, Signed: false}},
			"bitmask":    {Params: []ast.Type{lt}, Result: i32},
			"mul_add":    {Params: []ast.Type{lt, lt, lt}, Result: lt},
			"select":     {Params: []ast.Type{lt, lt, lt}, Result: lt},
			"load":       {Params: []ast.Type{arr, i32}, Result: lt},
			"load_view":  {Params: []ast.Type{ast.SliceType{Elem: e}, i32}, Result: lt},
			"with":       {Params: []ast.Type{arr, i32, lt}, Result: arr},
			"load_bytes": {Params: []ast.Type{bytes, i32}, Result: lt},
			"with_bytes": {Params: []ast.Type{bytes, i32, lt}, Result: bytes},
			"load_ptr":   {Params: []ast.Type{ast.NumberType{Width: ast.WidthPtr, Signed: false}}, Result: lt},
			"store":      {Params: []ast.Type{ast.NumberType{Width: ast.WidthPtr, Signed: false}, lt}, Result: ast.VoidType{}},
			"from_bits":  {Params: []ast.Type{ast.LanesType{Width: lt.Width, Kind: ast.LaneUnsigned}}, Result: lt},
			"to_bits":    {Params: []ast.Type{lt}, Result: ast.LanesType{Width: lt.Width, Kind: ast.LaneUnsigned}},
		}
		for _, v := range []string{"swap_halves", "reverse", "sqrt", "abs", "floor", "round"} {
			sigs[v] = &ast.FuncType{Params: []ast.Type{lt}, Result: lt}
		}
		for _, v := range []string{"zip_lo", "zip_hi", "min", "max", "lt", "ne"} {
			sigs[v] = &ast.FuncType{Params: []ast.Type{lt, lt}, Result: lt}
		}
		for _, v := range laneBuiltinVerbs {
			c.info.FuncSigs[p+v] = sigs[v]
		}
	}
	c.registerIntegerLaneBuiltins()
	wide := ast.LanesType{Width: 64}
	c.info.FuncSigs["__f64x2_load_f32_ptr"] = &ast.FuncType{Params: []ast.Type{ast.NumberType{Width: ast.WidthPtr, Signed: false}}, Result: wide}
	c.info.FuncSigs["__f32x4_pack"] = &ast.FuncType{Params: []ast.Type{wide, wide}, Result: ast.LanesType{Width: 32}}
	whole := ast.LanesType{Width: 32, Kind: ast.LaneSigned}
	c.info.FuncSigs["__f32x4_from_i32"] = &ast.FuncType{Params: []ast.Type{whole}, Result: ast.LanesType{Width: 32}}
	c.info.FuncSigs["__f32x4_to_i32"] = &ast.FuncType{Params: []ast.Type{ast.LanesType{Width: 32}}, Result: whole}
}

// integerLaneVerbs are the verbs of the builtins of an integer lane type,
// in the order of the self-hosted checker. Lanes of 64 bits have no
// minimum, maximum, absolute value or narrow: x86-64 has no instruction for
// them below AVX-512.
func integerLaneVerbs(lt ast.LanesType) []string {
	verbs := []string{"splat", "of", "lane", "bitmask"}
	if lt.Width < 64 {
		verbs = append(verbs, "min", "max")
	}
	verbs = append(verbs, "eq", "ne", "lt", "and", "or", "xor", "select", "load", "load_view", "with", "load_ptr", "store", "shl", "shr")
	if lt.Width > 8 {
		verbs = append(verbs, "load_elems", "with_elems")
	}
	if lt.Width <= 16 {
		verbs = append(verbs, "add_sat", "sub_sat")
		if lt.Kind == ast.LaneUnsigned {
			verbs = append(verbs, "avg")
		}
	}
	if lt.Kind == ast.LaneSigned && lt.Width < 64 {
		verbs = append(verbs, "abs")
	}
	if lt.Width <= 32 {
		verbs = append(verbs, "widen_lo", "widen_hi")
	}
	if lt.Width == 8 && lt.Kind == ast.LaneUnsigned {
		verbs = append(verbs, "swizzle")
	}
	if lt.Width == 16 || lt.Width == 32 {
		verbs = append(verbs, "narrow")
		if lt.Kind == ast.LaneSigned {
			verbs = append(verbs, "narrow_u")
		}
	}
	return verbs
}

func (c *checker) registerIntegerLaneBuiltins() {
	i32 := ast.NumberType{}
	addr := ast.NumberType{Width: ast.WidthPtr, Signed: false}
	bytes := ast.ArrayType{Elem: ast.NumberType{Width: 8, Signed: false}}
	for _, lt := range ast.IntegerLanes {
		e := lt.Elem()
		elem := e
		if lt.Width == 16 {
			// A lane of 16 bits is an i32 outside its array.
			elem = ast.NumberType{Width: 16, Signed: lt.Kind == ast.LaneSigned}
		}
		of := make([]ast.Type, lt.Lanes())
		for i := range of {
			of[i] = e
		}
		sigs := map[string]*ast.FuncType{
			"splat":      {Params: []ast.Type{e}, Result: lt},
			"of":         {Params: of, Result: lt},
			"lane":       {Params: []ast.Type{lt, i32}, Result: e},
			"bitmask":    {Params: []ast.Type{lt}, Result: i32},
			"select":     {Params: []ast.Type{lt, lt, lt}, Result: lt},
			"load":       {Params: []ast.Type{bytes, i32}, Result: lt},
			"load_view":  {Params: []ast.Type{ast.SliceType{Elem: ast.NumberType{Width: 8, Signed: false}}, i32}, Result: lt},
			"with":       {Params: []ast.Type{bytes, i32, lt}, Result: bytes},
			"load_elems": {Params: []ast.Type{ast.SliceType{Elem: elem}, i32}, Result: lt},
			"with_elems": {Params: []ast.Type{ast.ArrayType{Elem: elem}, i32, lt}, Result: ast.ArrayType{Elem: elem}},
			"load_ptr":   {Params: []ast.Type{addr}, Result: lt},
			"store":      {Params: []ast.Type{addr, lt}, Result: ast.VoidType{}},
			"shl":        {Params: []ast.Type{lt, i32}, Result: lt},
			"shr":        {Params: []ast.Type{lt, i32}, Result: lt},
			"abs":        {Params: []ast.Type{lt}, Result: lt},
		}
		wide := ast.LanesType{Width: lt.Width * 2, Kind: lt.Kind}
		sigs["widen_lo"] = &ast.FuncType{Params: []ast.Type{lt}, Result: wide}
		sigs["widen_hi"] = &ast.FuncType{Params: []ast.Type{lt}, Result: wide}
		sigs["narrow"] = &ast.FuncType{Params: []ast.Type{lt, lt}, Result: ast.LanesType{Width: lt.Width / 2, Kind: lt.Kind}}
		sigs["narrow_u"] = &ast.FuncType{Params: []ast.Type{lt, lt}, Result: ast.LanesType{Width: lt.Width / 2, Kind: ast.LaneUnsigned}}
		for _, v := range integerLaneVerbs(lt) {
			sig, ok := sigs[v]
			if !ok {
				sig = &ast.FuncType{Params: []ast.Type{lt, lt}, Result: lt}
			}
			c.info.FuncSigs["__"+lt.String()+"_"+v] = sig
		}
	}
}

// sysregNameArg requires the register of a system-register intrinsic to be a
// string literal. The self-hosted checker also checks the name against its
// register table.
func (c *checker) sysregNameArg(n *ast.Call) {
	id, ok := n.Callee.(*ast.Ident)
	if !ok || len(n.Args) == 0 || (id.Name != "__sysreg_read" && id.Name != "__sysreg_write") {
		return
	}
	if _, ok := n.Args[0].(*ast.StringLit); ok {
		return
	}
	c.errfCode(n.Args[0].Pos(), "E038", "argument 1 to %q: the register is a string literal that names a system register that permits the access", id.Name)
}

// atomicFormArg requires the form of an atomic intrinsic to be a string
// literal that the intrinsic permits.
func (c *checker) atomicFormArg(n *ast.Call) {
	id, ok := n.Callee.(*ast.Ident)
	if !ok || len(n.Args) == 0 || !atomics.Intrinsic(id.Name) {
		return
	}
	if lit, ok := n.Args[0].(*ast.StringLit); ok {
		if _, ok := atomics.Permitted(id.Name, lit.Value); ok {
			return
		}
	}
	c.errfCode(n.Args[0].Pos(), "E038", "argument 1 to %q: %s", id.Name, atomics.Wanted(id.Name))
}

func (c *checker) laneIndexArg(n *ast.Call) {
	id, ok := n.Callee.(*ast.Ident)
	if !ok || len(n.Args) != 2 {
		return
	}
	if !strings.HasSuffix(id.Name, "_lane") && !strings.HasSuffix(id.Name, "_lane_bits") {
		return
	}
	sig := c.info.FuncSigs[id.Name]
	if sig == nil || len(sig.Params) != 2 {
		return
	}
	lt, ok := sig.Params[0].(ast.LanesType)
	if !ok {
		return
	}
	if p := "__" + lt.String() + "_"; id.Name != p+"lane" && id.Name != p+"lane_bits" {
		return
	}
	lanes := int64(lt.Lanes())
	if lit, ok := n.Args[1].(*ast.NumberLit); ok && !lit.IsFloat && lit.Value >= 0 && lit.Value < lanes {
		return
	}
	c.errfCode(n.Args[1].Pos(), "E038", "argument 2 to %q: the lane index is an integer literal from 0 to %d", id.Name, lanes-1)
}

func lanesInside(t ast.Type) bool {
	switch x := t.(type) {
	case ast.ArrayType:
		return holdsLanes(x.Elem)
	case ast.SliceType:
		return holdsLanes(x.Elem)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, holdsLanes)
	case *ast.FuncType:
		return slices.ContainsFunc(x.Params, holdsLanes) || holdsLanes(x.Result)
	case ast.StructType:
		return slices.ContainsFunc(x.Args, holdsLanes)
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, holdsLanes)
	}
	return false
}

func holdsLanes(t ast.Type) bool {
	return isLanes(t) || lanesInside(t)
}

func lanesSignature(params []ast.Param, result ast.Type) bool {
	return isLanes(result) || slices.ContainsFunc(params, func(p ast.Param) bool { return isLanes(p.Type) })
}

func (c *checker) lanesContained(t ast.Type, pos ast.Position) {
	if t != nil && lanesInside(t) {
		c.errfCode(pos, "E085", "%s holds a lane value inside another type; a lane value lives only in a local, a parameter or a result", t)
	}
}

func (c *checker) lanesHeld(t ast.Type, pos ast.Position) {
	if t != nil && holdsLanes(t) {
		c.errfCode(pos, "E085", "a field or payload of type %s holds a lane value; a lane value lives only in a local, a parameter or a result", t)
	}
}

func isLanes(t ast.Type) bool {
	_, ok := t.(ast.LanesType)
	return ok
}

func (c *checker) lanesArith(n *ast.Binary, lt, rt ast.Type) ast.Type {
	if ast.Equal(lt, rt) {
		if l, ok := lt.(ast.LanesType); ok && l.Kind != ast.LaneFloat {
			if n.Op == "/" {
				c.errfCode(n.P, "E009", "operator \"/\" is not available for %s: integer lanes have no divide", lt)
				return lt
			}
			if n.Op == "*" && (l.Width == 8 || l.Width == 64) {
				c.errfCode(n.P, "E009", "operator \"*\" is not available for %s: lanes of %d bits have no multiply", lt, l.Width)
				return lt
			}
		}
		n.IsLanes = true
		return lt
	}
	what := "numeric"
	if n.Op == "+" {
		what = "numeric or string"
	}
	c.errfCode(n.P, "E009", "operator %q requires matching %s operands, got %s and %s", n.Op, what, lt, rt)
	return lt
}

func (c *checker) lanesCompare(n *ast.Binary, lt, rt ast.Type) {
	t := lt
	if !isLanes(t) {
		t = rt
	}
	c.errfCode(n.P, "E041", "cannot compare values of type %s with %q: a lane value compares lane by lane, through __%s_lt and __%s_ne", t, n.Op, t, t)
}

func isInteger(t ast.Type) bool {
	_, ok := t.(ast.NumberType)
	return ok
}

func isStringLike(t ast.Type) bool {
	switch t.(type) {
	case ast.StringType, ast.StrType:
		return true
	}
	return false
}

func hasHandleDecl(prog *ast.Program) bool {
	for _, fn := range prog.Funcs {
		if fn.Name == "handle" {
			return true
		}
	}
	return false
}

// declaredName is the name of fn as its module declares it, before the
// module loader gives it the prefix of its module.
func declaredName(fn *ast.FuncDecl) string {
	if fn.DeclName != "" {
		return fn.DeclName
	}
	return fn.Name
}

// reservedFunctionNames reports E010 for each free function that takes the
// name of an unsafe intrinsic, and says whether it reported one. Any other
// builtin can be shadowed.
func (c *checker) reservedFunctionNames(prog *ast.Program) bool {
	found := false
	for _, fn := range prog.Funcs {
		name := declaredName(fn)
		if fn.Receiver == nil && fn.MethodRecv == "" && fn.AssocType == "" && UnsafeIntrinsics[name] {
			c.report(fn.BodyModule(), fn.P, "E010", fmt.Sprintf("function %q is a reserved built-in name and cannot be redeclared", name))
			found = true
		}
	}
	return found
}

func (c *checker) checkMainSignature(fn *ast.FuncDecl) {
	mod := fn.BodyModule()
	if len(fn.Params) > 0 {
		c.report(mod, fn.P, "E084", "main takes no parameters; read the command line with process.arguments()")
	}
	switch fn.ReturnType.(type) {
	case ast.NumberType, ast.BoolType, ast.VoidType:
	default:
		if !fn.ReturnUnannotated {
			c.report(mod, fn.P, "E084", fmt.Sprintf("main returns an integer, a bool or (), not %s", fn.ReturnType))
		}
	}
}

func hasMainDecl(prog *ast.Program) bool {
	for _, fn := range prog.Funcs {
		if fn.Name == "main" {
			return true
		}
	}
	return false
}

func (c *checker) checkHandlerStatePairing(prog *ast.Program) bool {
	init := findDecl(prog, "init")
	handle := findDecl(prog, "handle")
	if handle == nil {
		return true
	}
	if init != nil && !initTakesPlatformOnly(init) {
		c.errfCode(init.P, "E075",
			"`init` takes %d parameters; it takes none, or the platform alone", len(init.Params))
		return false
	}
	_, initReturnsState := initReturnShape(init)
	handleTakesState := len(handle.Params) == 3
	switch {
	case handleTakesState && !initReturnsState:
		c.errfCode(handle.P, "E075",
			"handler takes a state parameter, but no `init` produces the state to thread through it")
		return false
	case initReturnsState && !handleTakesState:
		c.errfCode(init.P, "E075",
			"`init` returns a value, but the handler takes no state parameter to thread it through")
		return false
	}
	if shutdown := findDecl(prog, "shutdown"); shutdown != nil {
		switch {
		case len(shutdown.Params) == 2 && !handleTakesState:
			c.errfCode(shutdown.P, "E075",
				"`shutdown` takes a state parameter, but no `init` produces the state to hand it")
			return false
		case len(shutdown.Params) == 1 && handleTakesState:
			c.errfCode(shutdown.P, "E075",
				"`shutdown` takes no state parameter, but the handler threads a state it would drop")
			return false
		}
	}
	return true
}

func findDecl(prog *ast.Program, name string) *ast.FuncDecl {
	for _, fn := range prog.Funcs {
		if fn.Name == name && fn.Receiver == nil {
			return fn
		}
	}
	return nil
}

func initTakesPlatformOnly(init *ast.FuncDecl) bool {
	if len(init.Params) == 0 {
		return true
	}
	return len(init.Params) == 1 && IsPlatformParam(init, init.Params[0])
}

func IsPlatformParam(fn *ast.FuncDecl, p ast.Param) bool {
	var name string
	switch t := p.Type.(type) {
	case ast.ParamType:
		name = t.Name
	case ast.StructType:
		name = t.Name
	default:
		return false
	}
	if name == "platform__Host" {
		return true
	}
	for _, b := range fn.Bounds[name] {
		if b == "platform__Platform" {
			return true
		}
	}
	return false
}

func isServeConfigType(t ast.Type) bool {
	st, ok := t.(ast.StructType)
	return ok && st.Name == "serve__Config"
}

func initReturnShape(init *ast.FuncDecl) (opts, state bool) {
	if init == nil || isVoidReturn(init.ReturnType) {
		return false, false
	}
	if isServeConfigType(init.ReturnType) {
		return true, false
	}
	if tt, ok := init.ReturnType.(ast.TupleType); ok && len(tt.Elems) == 2 && isServeConfigType(tt.Elems[0]) {
		return true, true
	}
	return false, true
}

const resultHandlerName = "__fern_handle_result"

func resultHandlerShape(handle *ast.FuncDecl) bool {
	isResult := func(t ast.Type) bool {
		e, ok := t.(ast.EnumType)
		if !ok || e.Name != "Result" || len(e.Args) != 2 {
			return false
		}
		st, ok := e.Args[0].(ast.StructType)
		return ok && st.Name == "HttpResponse" && len(st.Args) == 0
	}
	switch len(handle.Params) {
	case 2:
		return isResult(handle.ReturnType)
	case 3:
		tt, ok := handle.ReturnType.(ast.TupleType)
		return ok && len(tt.Elems) == 2 && isResult(tt.Elems[1])
	}
	return false
}

func adaptResultHandler(prog *ast.Program) {
	handle := findDecl(prog, "handle")
	if handle == nil || !resultHandlerShape(handle) {
		return
	}
	handle.Name = resultHandlerName
	pos := handle.P
	resolve := func(bare, mangled string) string {
		if findDecl(prog, bare) != nil {
			return bare
		}
		if findDecl(prog, mangled) != nil {
			return mangled
		}
		return bare
	}
	adapter := "respond"
	var ret ast.Type = ast.StructType{Name: "HttpResponse"}
	result := handle.ReturnType
	if len(handle.Params) == 3 {
		adapter = "respond_with"
		ret = ast.TupleType{Elems: []ast.Type{handle.Params[0].Type, ast.StructType{Name: "HttpResponse"}}}
		result = handle.ReturnType.(ast.TupleType).Elems[1]
	}
	dynErr := isDynErrorType(result.(ast.EnumType).Args[1])
	if dynErr {
		adapter = strings.Replace(adapter, "respond", "respond_error", 1)
	}
	params := make([]ast.Param, len(handle.Params))
	args := make([]ast.Expr, len(handle.Params))
	for i, p := range handle.Params {
		params[i] = ast.Param{Name: p.Name, Type: p.Type}
		args[i] = &ast.Ident{P: pos, Name: p.Name}
	}
	inner := &ast.Call{P: pos, Callee: &ast.Ident{P: pos, Name: resultHandlerName}, Args: args}
	adapterArgs := []ast.Expr{inner}
	if dynErr {
		adapterArgs = append(adapterArgs, &ast.Ident{P: pos, Name: handle.Params[len(handle.Params)-1].Name})
	}
	call := &ast.Call{P: pos, Callee: &ast.Ident{P: pos, Name: resolve(adapter, "http__"+adapter)}, Args: adapterArgs}
	prog.Funcs = append(prog.Funcs, &ast.FuncDecl{
		P:          pos,
		Name:       "handle",
		TypeParams: slices.Clone(handle.TypeParams),
		Bounds:     maps.Clone(handle.Bounds),
		BoundArgs:  maps.Clone(handle.BoundArgs),
		Params:     params,
		ReturnType: ret,
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{P: pos, Value: call}}},
	})
}

func isDynErrorType(t ast.Type) bool {
	d, ok := t.(ast.DynTraitType)
	if !ok || len(d.Traits) != 1 {
		return false
	}
	return d.Traits[0] == "error__Error"
}

func desugarTraitParams(prog *ast.Program) map[string]bool {
	traits := map[string]bool{}
	for _, td := range prog.Traits {
		traits[td.Name] = true
	}
	for _, fn := range prog.Funcs {
		if fn.ImplTrait != "" {
			continue
		}
		for i := range fn.Params {
			var name string
			var args []ast.Type
			switch t := fn.Params[i].Type.(type) {
			case ast.StructType:
				name, args = t.Name, t.Args
			case ast.EnumType:
				name, args = t.Name, t.Args
			default:
				continue
			}
			if !traits[name] || slices.Contains(fn.TypeParams, name) {
				continue
			}
			tp := freshTraitParam("T_"+fn.Params[i].Name, fn.TypeParams)
			fn.TypeParams = append(fn.TypeParams, tp)
			if fn.Bounds == nil {
				fn.Bounds = map[string][]string{}
			}
			fn.Bounds[tp] = []string{name}
			if len(args) > 0 {
				if fn.BoundArgs == nil {
					fn.BoundArgs = map[string][][]ast.Type{}
				}
				fn.BoundArgs[tp] = [][]ast.Type{args}
			}
			fn.Params[i].Type = ast.StructType{Name: tp}
		}
	}
	return traits
}

func freshTraitParam(want string, taken []string) string {
	name := want
	for n := 1; slices.Contains(taken, name); n++ {
		name = want + strconv.Itoa(n)
	}
	return name
}

const WasiHandleName = "__fern_wasi_handle"

func synthesiseWasiHandle() *ast.FuncDecl {
	pos := ast.Position{}
	call := &ast.Call{
		P:      pos,
		Callee: &ast.Ident{P: pos, Name: "handle"},
		Args: []ast.Expr{
			&ast.Ident{P: pos, Name: "req"},
			&ast.Call{P: pos, Callee: &ast.Ident{P: pos, Name: "platform__host"}},
		},
	}
	return &ast.FuncDecl{
		P:          pos,
		Name:       WasiHandleName,
		Params:     []ast.Param{{Name: "req", Type: ast.StructType{Name: "HttpRequest"}}},
		ReturnType: ast.StructType{Name: "HttpResponse"},
		Body:       &ast.Block{Stmts: []ast.Stmt{&ast.Return{P: pos, Value: call}}},
	}
}

func handlerImportsServe(prog *ast.Program) bool {
	if fn := findDecl(prog, "serve__config"); fn != nil && fn.SourceModule == prog.EntryModule {
		return true
	}
	for path := range prog.DirectImports[prog.EntryModule] {
		path = strings.TrimSuffix(path, ".fern")
		if path == "stdlib://std/serve" || strings.HasSuffix(path, "/std/serve") {
			return true
		}
	}
	for _, imp := range prog.Imports {
		if strings.TrimSuffix(imp.Path, ".fern") == "std/serve" {
			return true
		}
	}
	return false
}

func synthesiseHandleMain(prog *ast.Program, supervised bool) *ast.FuncDecl {
	pos := ast.Position{}
	serveRef := func(name string, args ...ast.Expr) *ast.Call {
		return &ast.Call{P: pos, Callee: &ast.Ident{P: pos, Name: "serve__" + name}, Args: args}
	}
	ident := func(name string) *ast.Ident { return &ast.Ident{P: pos, Name: name} }
	portCall := serveRef("__port_from_env", &ast.StringLit{P: pos, Value: "PORT"}, &ast.NumberLit{P: pos, Value: 8080})
	init := findDecl(prog, "init")
	initCall := &ast.Call{P: pos, Callee: ident("init")}
	if init != nil && len(init.Params) == 1 {
		initCall.Args = []ast.Expr{serveRef("__init_platform")}
	}
	initOpts, initState := initReturnShape(init)

	var stmts []ast.Stmt
	var opts ast.Expr = serveRef("config")
	var state ast.Expr = initCall
	switch {
	case initOpts && initState:
		stmts = append(stmts, &ast.Destructure{P: pos, Names: []string{"__fern_opts", "__fern_state"}, Init: initCall})
		opts, state = ident("__fern_opts"), ident("__fern_state")
	case initOpts:
		opts = initCall
	case init != nil && !initState:
		stmts = append(stmts, &ast.ExprStmt{P: pos, Expr: initCall})
	}
	hasShutdown := findDecl(prog, "shutdown") != nil
	entry := func(supervisedName, singleName string) string {
		if supervised {
			return supervisedName
		}
		return singleName
	}
	var serveCall *ast.Call
	switch {
	case initState && hasShutdown:
		serveCall = serveRef(entry("supervise_with_shutdown", "run_with_shutdown"), portCall, opts, state, ident("handle"), ident("shutdown"))
	case initState:
		serveCall = serveRef(entry("supervise_with", "run_with"), portCall, opts, state, ident("handle"))
	case hasShutdown:
		serveCall = serveRef(entry("supervise_shutdown", "run_shutdown"), portCall, opts, ident("handle"), ident("shutdown"))
	default:
		serveCall = serveRef(entry("supervise", "run"), portCall, opts, ident("handle"))
	}
	stmts = append(stmts, &ast.Return{P: pos, Value: serveRef("exit_code", serveCall)})
	return &ast.FuncDecl{
		P:                        pos,
		Name:                     "main",
		Params:                   nil,
		ReturnType:               ast.NumberType{Width: 32, Signed: true},
		Body:                     &ast.Block{Stmts: stmts},
		IsSynthesisedHandlerMain: true,
	}
}

func (c *checker) requireBool(p ast.Position, t ast.Type, op string) {
	if t != nil && !ast.Equal(t, ast.BoolType{}) {
		c.errfCode(p, "E009", "operator %q requires bool, got %s", op, t)
	}
}

func (c *checker) castOperandInt(inner ast.Type, e ast.Expr) ast.NumberType {
	if in, ok := inner.(ast.NumberType); ok && !in.Polymorphic {
		return in
	}
	return c.polymorphicIntDefault(e)
}

func isBareNumericLiteral(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.NumberLit:
		return !x.Computed
	case *ast.Unary:
		return x.Op == "-" && isBareNumericLiteral(x.Operand)
	}
	return false
}

func (c *checker) checkVariantQualifier(p ast.Position, qualifier string, ed *ast.EnumDecl) bool {
	if ed.VisibleFrom != nil && !ed.VisibleFrom[c.currentModule()] {
		c.errfCode(p, "E087", "enum %s is not visible from this package", c.enumHintName(ed.Name))
		return false
	}
	if qualifier == "" || qualifier == ed.Generic {
		return false
	}
	if _, qualIsEnum := c.info.Enums[qualifier]; qualIsEnum {
		if qualifier != ed.Name {
			c.errfCode(p, "E029", "variant pattern qualifier %q does not match scrutinee enum %s",
				c.enumHintName(qualifier), c.enumHintName(ed.Name))
			return true
		}
		return false
	}
	if ed.SourceModule != "" && !c.moduleGivesEnum(qualifier, ed) {
		c.errfCode(p, "E029", "variant pattern qualifier names module %q, but enum %s lives in module %q",
			qualifier, c.enumHintName(ed.Name), ed.SourceModule)
		return true
	}
	return false
}

package gates

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/jakechampion/lang/internal/check/ambient"
	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/check/constfold"
	"github.com/jakechampion/lang/internal/check/effects"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/oracle/treeshake"
	"github.com/jakechampion/lang/internal/pkg/embed"
	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

// Warning is a finding that does not refuse the program. Path is the file Pos
// is in when that is not the entry.
type Warning struct {
	Pos  ast.Position
	Path string
	Code string
	Msg  string
}

func (w Warning) Format(name string) string {
	head := "warning[" + w.Code + "]: " + w.Msg
	if w.Pos.Line == 0 {
		return head
	}
	if w.Path != "" {
		name = w.Path
	}
	return fmt.Sprintf("%s:%d:%d: %s", name, w.Pos.Line, w.Pos.Col, head)
}

// FoldInputs gives the constants that a build for target has. With no target,
// that is a build for the host.
func FoldInputs(target string, assets *embed.Set) constfold.Inputs {
	if target == "" {
		target = platforms.Host()
	}
	in := constfold.Inputs{Assets: assets}
	if d := platforms.ForTarget(target); d != nil {
		in.TargetOS, in.TargetArch = d.Environment, d.ISA
	}
	return in
}

func Check(entry string, prog *ast.Program, target string, assets *embed.Set) ([]Warning, error) {
	if err := constfold.FoldWith(prog, FoldInputs(target, assets)); err != nil {
		return nil, err
	}
	info, err := checker.CheckTarget(prog, target)
	if err != nil {
		return nil, appendTargetFindings(err, entry, prog, info, target)
	}
	constfold.PruneDeadArms(prog)
	var warns []Warning
	if entry != "-" {
		ws, err := Capabilities(entry, prog)
		warns = ws
		if err != nil {
			return warns, err
		}
	}
	if errs := Ambient(entry, prog); errs != nil {
		return warns, errs
	}
	if errs := Providers(prog); errs != nil {
		return warns, errs
	}
	if err := monomorph.Run(prog, info); err != nil {
		return warns, err
	}
	for _, site := range prog.TodoSites {
		warns = append(warns, Warning{Pos: site, Code: "W001", Msg: "`todo` stub remaining"})
	}
	if target != "" {
		if errs := Target(entry, prog, info, target, false, ""); errs != nil {
			return warns, errs
		}
	}
	return warns, nil
}

// appendTargetFindings adds the target's findings to the checker errors of an
// ill-typed program, as the self-host `capability_diags` does.
func appendTargetFindings(err error, entry string, prog *ast.Program, info *checker.Info, target string) error {
	errs, ok := err.(diag.Errors)
	if !ok || target == "" || info == nil {
		return err
	}
	more := Providers(prog)
	if more == nil {
		constfold.PruneDeadArms(prog)
		more = Target(entry, prog, info, target, false, "")
	}
	return append(errs, more...)
}

// Providers reports each E101 of the program's capability providers.
func Providers(prog *ast.Program) diag.Errors {
	var errs diag.Errors
	for _, pp := range platforms.ProviderProblems(prog) {
		errs = append(errs, &checker.Error{Pos: pp.Pos, Msg: pp.Msg, ErrCode: "E101"})
	}
	return errs
}

func Ambient(entry string, prog *ast.Program) diag.Errors {
	vs := ambient.Enforce(prog)
	if len(vs) == 0 {
		return nil
	}
	entry = entryModule(entry)
	var errs diag.Errors
	for _, v := range vs {
		ce := &checker.Error{Pos: v.Pos, Msg: v.Message(entry), ErrCode: "E080"}
		if v.FuncModule != "" && v.FuncModule != entry {
			ce.Pos = ast.Position{}
		}
		errs = append(errs, ce)
	}
	return errs
}

func Target(entry string, prog *ast.Program, info *checker.Info, target string, shared bool, export string) diag.Errors {
	if platforms.ForTarget(target) == nil {
		return nil
	}
	if target == "wasm32-wasi-http" {
		kept := prog.Funcs[:0]
		for _, fn := range prog.Funcs {
			if fn.IsSynthesisedHandlerMain {
				continue
			}
			kept = append(kept, fn)
		}
		prog.Funcs = kept
	}
	extras := append([]string(nil), treeshake.DropImplMethods(info)...)
	if shared && export != "" {
		extras = append(extras, strings.Split(export, ",")...)
	}
	if target == "wasm32-wasi-http" {
		extras = append(extras, checker.WasiHandleName, "__method_HeaderMap_append", "__method_HttpResponse_body_bytes")
	}
	for _, fn := range prog.Funcs {
		if fn.ExportIface != "" || fn.ExportWITName != "" || (fn.Async && fn.ImportIface == "") {
			extras = append(extras, fn.Name)
		}
	}
	var preShake []*ast.FuncDecl
	if ast.CoverEnabled {
		preShake = append([]*ast.FuncDecl(nil), prog.Funcs...)
		defer func() { prog.Funcs = preShake }()
	}
	extras = append(extras, platforms.ProviderEntries(prog, target)...)
	treeshake.Run(prog, info, extras...)
	vs := platforms.Enforce(prog, target)
	if len(vs) == 0 {
		return nil
	}
	entry = entryModule(entry)
	callers := callersOf(prog)
	var errs diag.Errors
	for _, v := range vs {
		ce := &checker.Error{Pos: v.Pos, Msg: v.Message(entry), ErrCode: "E066"}
		if v.FuncModule != "" && v.FuncModule != entry {
			ce.Pos = entryCall(callers, v.FuncName, entry)
		}
		errs = append(errs, ce)
	}
	return errs
}

// callersOf maps each function to the functions that reach it, in program order.
func callersOf(prog *ast.Program) map[string][]*ast.FuncDecl {
	g := effects.Build(prog, func(string) bool { return false })
	callers := map[string][]*ast.FuncDecl{}
	for _, name := range g.Order {
		for _, callee := range g.Edges[name] {
			callers[callee] = append(callers[callee], g.Funcs[name])
		}
	}
	return callers
}

// entryCall is the position of the call in the entry module that reaches the
// function name. The nearest function of the entry wins. It is the position of
// that function when its body reaches name without a call.
func entryCall(callers map[string][]*ast.FuncDecl, name, entry string) ast.Position {
	seen := map[string]bool{name: true}
	queue := []string{name}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, fn := range callers[cur] {
			if m := fn.BodyModule(); m == "" || m == entry {
				return callPosition(fn, cur)
			}
			if !seen[fn.Name] {
				seen[fn.Name] = true
				queue = append(queue, fn.Name)
			}
		}
	}
	return ast.Position{}
}

func callPosition(fn *ast.FuncDecl, callee string) ast.Position {
	pos, found := fn.P, false
	ast.Walk(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.Call); ok && !found {
			if id, ok := call.Callee.(*ast.Ident); ok && id.Name == callee {
				pos, found = call.P, true
			}
		}
		return !found
	})
	return pos
}

func entryModule(entry string) string {
	if entry == "-" {
		return modload.SourceEntry
	}
	if abs, err := filepath.Abs(entry); err == nil {
		return abs
	}
	return entry
}

package monomorph

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

type instKey struct {
	name string
	mang string
}

const maxStructInstRounds = 64

func Run(prog *ast.Program, info *checker.Info) error {
	if len(info.Generics) == 0 {
		return nil
	}

	// A built-in method has no body to make an instance of.
	maps.DeleteFunc(info.GenericFuncs, func(_ string, fn *ast.FuncDecl) bool { return fn.Body == nil })
	generics := maps.Clone(info.GenericFuncs)
	instantiations := map[instKey][]ast.Type{}
	structInsts := map[instKey][]ast.Type{}
	dynAssoc := map[string]*ast.FuncDecl{}
	noteDynAssoc := func(gen string, args []ast.Type, inst *ast.FuncDecl) {
		if strings.HasPrefix(gen, "__assoc_") && slices.ContainsFunc(args, mentionsDyn) {
			dynAssoc[ast.MangleInst(gen, args)] = inst
		}
	}

	var boundErrs []error
	// limitErrs holds each call whose instance gives a result type over a type
	// limit. The instance is not made.
	var limitErrs []error
	// refused holds each generic function with a call that has no instance,
	// because a type argument of the call is over a type limit. The re-check
	// reports the expression that makes the type.
	refused := map[string]bool{}
	instantiate := func(id *ast.Ident, gen *ast.FuncDecl, typeArgs []ast.Type, pos ast.Position) bool {
		if hasParamType(typeArgs) {
			return false
		}
		if overTypeLimit(typeArgs) {
			refused[id.Name] = true
			return false
		}
		if err := instanceLimitError(info, gen, typeArgs, pos); err != nil {
			limitErrs = append(limitErrs, err)
			return false
		}
		boundErrs = append(boundErrs, checker.BoundErrors(info, gen, typeArgs, pos)...)
		mang := ast.MangleInst(id.Name, typeArgs)
		instantiations[instKey{name: id.Name, mang: mang}] = typeArgs
		id.Name = mang
		return true
	}
	collectCalls := func(body *ast.Block) {
		if body == nil {
			return
		}
		ast.Walk(body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Call:
				if name, margs, ok := assocCallee(prog, info, x); ok {
					x.Callee = &ast.Ident{P: x.P, Name: name}
					x.TypeArgs = margs
					x.Method = nil
				} else if x.Method != nil && x.Method.Assoc {
					// The call can be the only place that names this instance.
					if st, ok := x.Method.Receiver.(ast.StructType); ok && len(st.Args) > 0 && info.GenericStructs[st.Name] != nil && !hasParamType(st.Args) {
						structInsts[instKey{name: st.Name, mang: ast.MangleInst(st.Name, st.Args)}] = st.Args
					}
				}
				id, ok := x.Callee.(*ast.Ident)
				if !ok {
					return true
				}
				gen, isGen := info.GenericFuncs[id.Name]
				if !isGen || len(x.TypeArgs) != len(gen.TypeParams) {
					return true
				}
				written := id.Name
				if !instantiate(id, gen, x.TypeArgs, x.P) {
					return true
				}
				if x.GenericCallee == "" {
					x.GenericCallee = written
				}
				sub := make(map[string]ast.Type, len(gen.TypeParams))
				for i, name := range gen.TypeParams {
					sub[name] = x.TypeArgs[i]
				}
				for _, arg := range x.Args {
					substituteNode(arg, sub)
				}
				x.TypeArgs = nil
			case *ast.Ident:
				gen, isGen := info.GenericFuncs[x.Name]
				if !isGen || len(x.TypeArgs) != len(gen.TypeParams) {
					return true
				}
				if instantiate(x, gen, x.TypeArgs, x.P) {
					x.TypeArgs = nil
				}
			}
			return true
		})
	}

	for _, fn := range prog.Funcs {
		if fn.Body == nil {
			continue
		}
		collectCalls(fn.Body)
		walkBlockStructLits(fn.Body, func(sl *ast.StructLit) {
			if len(sl.TypeArgs) == 0 {
				return
			}
			if hasParamType(sl.TypeArgs) {
				return
			}
			gen, isGen := info.GenericStructs[sl.TypeName]
			if !isGen || len(sl.TypeArgs) != len(gen.TypeParams) {
				return
			}
			mang := ast.MangleInst(sl.TypeName, sl.TypeArgs)
			structInsts[instKey{name: sl.TypeName, mang: mang}] = sl.TypeArgs
			sl.TypeName = mang
			sl.TypeArgs = nil
		})
	}

	keys := make([]instKey, 0, len(instantiations))
	for k := range instantiations {
		keys = append(keys, k)
	}
	sortKeys(keys)
	queued := make(map[instKey]bool, len(keys))
	for _, k := range keys {
		queued[k] = true
	}
	var cloned []*ast.FuncDecl
	// The instances that an instance calls come directly after it, so a chain
	// with no last instance gets to a refused call after a small number of
	// instances. After that call the bodies of the instances are not read: a
	// function that calls itself two times has too many instances to make.
	for i := 0; i < len(keys); i++ {
		k := keys[i]
		gen := info.GenericFuncs[k.name]
		args := instantiations[k]
		sub := make(map[string]ast.Type, len(gen.TypeParams))
		for i, tp := range gen.TypeParams {
			sub[tp] = args[i]
		}
		c := instantiateFunc(info, gen, k.mang, sub)
		noteDynAssoc(k.name, args, c)
		if len(refused) == 0 {
			before := len(instantiations)
			for mk, margs := range boundImplMethods(prog, info, gen, args) {
				if _, seen := instantiations[mk]; !seen {
					instantiations[mk] = margs
				}
			}
			collectCalls(c.Body)
			if len(instantiations) != before {
				fresh := make([]instKey, 0, len(instantiations)-before)
				for nk := range instantiations {
					if !queued[nk] {
						queued[nk] = true
						fresh = append(fresh, nk)
					}
				}
				sortKeys(fresh)
				keys = slices.Insert(keys, i+1, fresh...)
			}
		}
		walkBlockStructLits(c.Body, func(sl *ast.StructLit) {
			if len(sl.TypeArgs) == 0 {
				return
			}
			if hasParamType(sl.TypeArgs) {
				return
			}
			gen, isGen := info.GenericStructs[sl.TypeName]
			if !isGen || len(sl.TypeArgs) != len(gen.TypeParams) {
				return
			}
			mang := ast.MangleInst(sl.TypeName, sl.TypeArgs)
			structInsts[instKey{name: sl.TypeName, mang: mang}] = sl.TypeArgs
			sl.TypeName = mang
			sl.TypeArgs = nil
		})
		cloned = append(cloned, c)
	}

	if len(limitErrs) > 0 {
		return diag.Errors(dedupeErrors(limitErrs))
	}
	if len(boundErrs) > 0 {
		return diag.Errors(dedupeErrors(boundErrs))
	}

	structKeys := make([]instKey, 0, len(structInsts))
	for k := range structInsts {
		structKeys = append(structKeys, k)
	}
	sortKeys(structKeys)
	var clonedStructs []*ast.StructDecl
	for _, k := range structKeys {
		gen := info.GenericStructs[k.name]
		args := structInsts[k]
		sub := make(map[string]ast.Type, len(gen.TypeParams))
		for i, tp := range gen.TypeParams {
			sub[tp] = args[i]
		}
		clonedStructs = append(clonedStructs, cloneStruct(gen, k.mang, sub))
	}

	keptMethods := map[string]bool{}
	for _, impl := range prog.Impls {
		if len(impl.TypeParams) > 0 && forKeptGenericType(impl, info) {
			recv, _ := ast.ReceiverNamespace(impl.Type)
			for _, mn := range impl.MethodNames {
				name, _, _ := info.ResolveMethod(recv, mn, []string{impl.Trait})
				keptMethods[name] = true
			}
		}
	}
	// After a refused call, a call can name a generic function, so that the
	// re-check reads its arguments.
	if len(refused) > 0 {
		for name := range generics {
			keptMethods[name] = true
		}
	}
	keptGenerics := genericsReachedFrom(prog, info, keptMethods)
	keep := prog.Funcs[:0]
	for _, fn := range prog.Funcs {
		if _, isGen := info.Generics[fn.Name]; isGen && !keptGenerics[fn.Name] {
			continue
		}
		keep = append(keep, fn)
	}
	prog.Funcs = append(keep, cloned...)
	keepStructs := prog.Structs[:0]
	for _, sd := range prog.Structs {
		if _, isGen := info.Generics[sd.Name]; isGen {
			continue
		}
		keepStructs = append(keepStructs, sd)
	}
	prog.Structs = append(keepStructs, clonedStructs...)

	keepEnums := prog.Enums[:0]
	for _, ed := range prog.Enums {
		if len(ed.TypeParams) > 0 && enumNeedsClone(ed, info) {
			continue
		}
		keepEnums = append(keepEnums, ed)
	}
	prog.Enums = keepEnums

	converged := false
	for round := 0; round < maxStructInstRounds; round++ {
		before := len(structInsts)
		rewriteGenericStructTypes(prog, info, structInsts)
		for _, k := range collectKeys(structInsts) {
			if ged := genericEnum(info, k.name); ged != nil {
				already := false
				for _, ed := range prog.Enums {
					if ed.Name == k.mang {
						already = true
						break
					}
				}
				if already {
					continue
				}
				prog.Enums = append(prog.Enums, cloneEnum(ged, k.mang, structInsts[k]))
				continue
			}
			already := false
			for _, sd := range prog.Structs {
				if sd.Name == k.mang {
					already = true
					break
				}
			}
			if already {
				continue
			}
			gen := info.GenericStructs[k.name]
			args := structInsts[k]
			sub := make(map[string]ast.Type, len(gen.TypeParams))
			for i, tp := range gen.TypeParams {
				sub[tp] = args[i]
			}
			prog.Structs = append(prog.Structs, structInstance(gen, k.mang, sub))
		}
		if len(structInsts) == before {
			converged = true
			break
		}
	}
	if !converged {
		return fmt.Errorf("monomorph: the generic struct instances did not converge in %d rounds", maxStructInstRounds)
	}

	existingFunc := func(name string) bool {
		for _, fn := range prog.Funcs {
			if fn.Name == name {
				return true
			}
		}
		return false
	}
	existingStruct := func(prog *ast.Program, name string) bool {
		for _, sd := range prog.Structs {
			if sd.Name == name {
				return true
			}
		}
		return false
	}
	mangleBodyStructLits := func(b *ast.Block) {
		walkBlockStructLits(b, func(sl *ast.StructLit) {
			if len(sl.TypeArgs) == 0 || hasParamType(sl.TypeArgs) {
				return
			}
			gen, isGen := info.GenericStructs[sl.TypeName]
			if !isGen || len(sl.TypeArgs) != len(gen.TypeParams) {
				return
			}
			mang := ast.MangleInst(sl.TypeName, sl.TypeArgs)
			structInsts[instKey{name: sl.TypeName, mang: mang}] = sl.TypeArgs
			sl.TypeName = mang
			sl.TypeArgs = nil
		})
	}
	methodDone := map[instKey]bool{}
	implDone := map[string]bool{}
	for mround := 0; mround < maxStructInstRounds; mround++ {
		progressed := false
		var methodKeys []instKey
		methodArgs := map[instKey][]ast.Type{}
		methodRecv := map[instKey]string{}
		methodSimple := map[instKey]string{}
		var newImpls []*ast.ImplDecl
		called := methodCallsOn(prog)
		for _, impl := range prog.Impls {
			if len(impl.TypeParams) == 0 {
				continue
			}
			baseName, ok := baseTypeName(impl.Type)
			if !ok {
				continue
			}
			pset := map[string]bool{}
			for _, tp := range impl.TypeParams {
				pset[tp] = true
			}
			for _, sk := range collectKeys(structInsts) {
				if sk.name != baseName || sk.mang == sk.name {
					continue
				}
				var inst ast.Type = ast.StructType{Name: baseName, Args: structInsts[sk]}
				if _, isEnum := impl.Type.(ast.EnumType); isEnum {
					inst = ast.EnumType{Name: baseName, Args: structInsts[sk]}
				}
				// An impl method can wrap its receiver, and each instance
				// then gives a larger one. The instance at the type limit
				// gets no methods, so the instances end.
				if checker.TypeOverLimit(ast.ArrayType{Elem: inst}) {
					continue
				}
				psub := map[string]ast.Type{}
				if !checker.UnifyImplType(impl.Type, inst, pset, psub) || !implBoundsHold(info, impl, psub) {
					continue
				}
				implK := impl.Trait + "/" + sk.mang
				if !implDone[implK] {
					implDone[implK] = true
					ci := *impl
					ci.TypeParams = nil
					ci.Bounds = nil
					ci.BoundArgs = nil
					if _, isEnum := impl.Type.(ast.EnumType); isEnum {
						ci.Type = ast.EnumType{Name: sk.mang}
					} else {
						ci.Type = ast.StructType{Name: sk.mang}
					}
					if len(impl.TraitArgs) > 0 {
						ta := make([]ast.Type, len(impl.TraitArgs))
						for k := range impl.TraitArgs {
							ta[k] = substTypeByName(impl.TraitArgs[k], psub)
						}
						ci.TraitArgs = ta
					}
					if len(impl.AssocTypeBindings) > 0 {
						ab := make(map[string]ast.Type, len(impl.AssocTypeBindings))
						for name, t := range impl.AssocTypeBindings {
							ab[name] = substTypeByName(t, psub)
						}
						ci.AssocTypeBindings = ab
					}
					newImpls = append(newImpls, &ci)
					progressed = true
				}
				for _, mn := range impl.MethodNames {
					genName, _, _ := info.ResolveMethod(baseName, mn, []string{impl.Trait})
					gen, isGen := info.GenericFuncs[genName]
					for _, pre := range []string{"__method_", "__assoc_"} {
						if isGen {
							break
						}
						genName = pre + baseName + "_" + mn
						gen, isGen = info.GenericFuncs[genName]
					}
					if !isGen {
						continue
					}
					prefix := "__method_"
					if strings.HasPrefix(genName, "__assoc_") {
						prefix = "__assoc_"
					}
					margs := make([]ast.Type, len(gen.TypeParams))
					complete := true
					for i, tp := range gen.TypeParams {
						if v, found := psub[tp]; found {
							margs[i] = v
						} else {
							complete = false
						}
					}
					if !complete || hasParamType(margs) {
						continue
					}
					if wrapsReceiver(gen.ReturnType, impl.Type) && !called[sk.mang+"."+mn] {
						continue
					}
					mk := instKey{name: genName, mang: prefix + sk.mang + strings.TrimPrefix(genName, prefix+baseName)}
					if methodDone[mk] {
						continue
					}
					methodDone[mk] = true
					methodKeys = append(methodKeys, mk)
					methodArgs[mk] = margs
					methodRecv[mk] = sk.mang
					methodSimple[mk] = mn
				}
			}
		}
		prog.Impls = append(prog.Impls, newImpls...)
		sortKeys(methodKeys)
		for _, mk := range methodKeys {
			gen := info.GenericFuncs[mk.name]
			margs := methodArgs[mk]
			sub := make(map[string]ast.Type, len(gen.TypeParams))
			for i, tp := range gen.TypeParams {
				sub[tp] = margs[i]
			}
			mc := instantiateFunc(info, gen, mk.mang, sub)
			mc.MethodRecv = methodRecv[mk]
			mc.MethodSimpleName = methodSimple[mk]
			noteDynAssoc(mk.name, margs, mc)
			for bk, bargs := range boundImplMethods(prog, info, gen, margs) {
				if _, seen := instantiations[bk]; !seen {
					instantiations[bk] = bargs
				}
			}
			collectCalls(mc.Body)
			mangleBodyStructLits(mc.Body)
			prog.Funcs = append(prog.Funcs, mc)
			progressed = true
		}
		for _, fk := range collectKeys(instantiations) {
			if existingFunc(fk.mang) {
				continue
			}
			gen, isGen := info.GenericFuncs[fk.name]
			if !isGen {
				continue
			}
			args := instantiations[fk]
			if len(args) != len(gen.TypeParams) || hasParamType(args) {
				continue
			}
			sub := make(map[string]ast.Type, len(gen.TypeParams))
			for i, tp := range gen.TypeParams {
				sub[tp] = args[i]
			}
			fc := instantiateFunc(info, gen, fk.mang, sub)
			noteDynAssoc(fk.name, args, fc)
			for bk, bargs := range boundImplMethods(prog, info, gen, args) {
				if _, seen := instantiations[bk]; !seen {
					instantiations[bk] = bargs
				}
			}
			collectCalls(fc.Body)
			mangleBodyStructLits(fc.Body)
			prog.Funcs = append(prog.Funcs, fc)
			progressed = true
		}
		for _, impl := range prog.Impls {
			base, args, ok := genericStructInst(impl, info)
			if !ok {
				continue
			}
			inst := rewriteType(ast.StructType{Name: base, Args: args}, info, structInsts).(ast.StructType)
			impl.Type = inst
			for _, mn := range impl.MethodNames {
				for _, pre := range []string{"__method_", "__assoc_"} {
					src := funcNamed(prog, pre+base+"_"+mn)
					name := pre + inst.Name + "_" + mn
					if src == nil || existingFunc(name) {
						continue
					}
					mc := instantiateFunc(info, src, name, nil)
					mc.MethodRecv = inst.Name
					mc.MethodSimpleName = mn
					collectCalls(mc.Body)
					mangleBodyStructLits(mc.Body)
					prog.Funcs = append(prog.Funcs, mc)
				}
			}
			progressed = true
		}
		beforeStructs := len(structInsts)
		rewriteGenericStructTypes(prog, info, structInsts)
		for _, k := range collectKeys(structInsts) {
			if ged := genericEnum(info, k.name); ged != nil {
				already := false
				for _, ed := range prog.Enums {
					if ed.Name == k.mang {
						already = true
						break
					}
				}
				if already {
					continue
				}
				prog.Enums = append(prog.Enums, cloneEnum(ged, k.mang, structInsts[k]))
				progressed = true
				continue
			}
			if existingStruct(prog, k.mang) {
				continue
			}
			gen := info.GenericStructs[k.name]
			if gen == nil {
				continue
			}
			args := structInsts[k]
			sub := make(map[string]ast.Type, len(gen.TypeParams))
			for i, tp := range gen.TypeParams {
				sub[tp] = args[i]
			}
			prog.Structs = append(prog.Structs, structInstance(gen, k.mang, sub))
			progressed = true
		}
		if !progressed && len(structInsts) == beforeStructs {
			break
		}
	}
	dropUncalled(prog, info, dynAssoc)

	keepImpls := prog.Impls[:0]
	for _, impl := range prog.Impls {
		if len(impl.TypeParams) > 0 && !forKeptGenericType(impl, info) {
			continue
		}
		keepImpls = append(keepImpls, impl)
	}
	prog.Impls = keepImpls

	clonedEnumNames := map[string]bool{}
	for name, ed := range info.Enums {
		if len(ed.TypeParams) > 0 && enumNeedsClone(ed, info) {
			clonedEnumNames[name] = true
		}
	}
	if len(clonedEnumNames) > 0 {
		ast.WalkProgram(prog, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Call:
				// Written type arguments name the instance.
				if id, ok := x.Callee.(*ast.Ident); ok && clonedEnumNames[id.EnumName] && len(x.TypeArgs) > 0 {
					id.EnumName = ast.MangleInst(id.EnumName, x.TypeArgs)
					x.TypeArgs = nil
				}
			case *ast.Ident:
				if clonedEnumNames[x.EnumName] {
					x.EnumName = ""
				}
			case *ast.EnumLit:
				if clonedEnumNames[x.EnumName] {
					x.EnumName = ""
				}
			case *ast.StructLit:
				if clonedEnumNames[x.EnumName] && len(x.TypeArgs) > 0 {
					x.EnumName = ast.MangleInst(x.EnumName, x.TypeArgs)
					x.TypeArgs = nil
				}
				if clonedEnumNames[x.EnumName] {
					x.EnumName = ""
				}
			case *ast.Match:
				for _, arm := range x.Arms {
					arm.VariantModule = unqualifiedClonedPattern(arm.VariantModule, clonedEnumNames)
					unqualifyClonedPatterns(arm.Payloads, arm.TupleElems, clonedEnumNames)
				}
			case *ast.MatchExpr:
				for _, arm := range x.Arms {
					arm.VariantModule = unqualifiedClonedPattern(arm.VariantModule, clonedEnumNames)
					unqualifyClonedPatterns(arm.Payloads, arm.TupleElems, clonedEnumNames)
				}
			}
			return true
		})
		ast.RewriteProgramExprs(prog, func(e ast.Expr) ast.Expr {
			return unqualifiedClonedVariant(e, clonedEnumNames, info)
		})
	}

	info.GenericFuncs = map[string]*ast.FuncDecl{}
	info.GenericStructs = map[string]*ast.StructDecl{}
	prog.Monomorphized = true
	newInfo, err := checker.CheckTarget(prog, info.Target)
	if len(refused) > 0 {
		// The generic functions of the refused calls are not instances, so
		// only the type limit diagnostics of this re-check are true.
		if limit := typeLimitErrors(err); len(limit) > 0 {
			return limit
		}
		name := slices.Sorted(maps.Keys(refused))[0]
		return diag.Errors{checker.InstanceDepthError(info, generics[name])}
	}
	if err != nil {
		if hasDiagnosticCode(err) {
			return err
		}
		return fmt.Errorf("monomorph: re-check failed (compiler bug): %w", err)
	}
	stateful := info.StatefulHandler
	*info = *newInfo
	info.StatefulHandler = info.StatefulHandler || stateful
	return nil
}

// instanceLimitError is the E106 of a call at pos of the generic function gen
// at typeArgs, when the result type of that instance is over a type limit.
func instanceLimitError(info *checker.Info, gen *ast.FuncDecl, typeArgs []ast.Type, pos ast.Position) error {
	if gen.ReturnType == nil {
		return nil
	}
	sub := make(map[string]ast.Type, len(gen.TypeParams))
	for i, tp := range gen.TypeParams {
		if i < len(typeArgs) {
			sub[tp] = typeArgs[i]
		}
	}
	return checker.TypeLimitError(info, pos, substituteType(gen.ReturnType, sub))
}

// overTypeLimit reports type arguments that have no instance: one over a type
// limit, or one at the limit of the levels of type arguments.
func overTypeLimit(typeArgs []ast.Type) bool {
	for _, t := range typeArgs {
		if checker.TypeArgsDepth(t) >= checker.MaxInstanceDepth || checker.TypeOverLimit(t) {
			return true
		}
	}
	return false
}

func boundImplMethods(prog *ast.Program, info *checker.Info, gen *ast.FuncDecl, args []ast.Type) map[instKey][]ast.Type {
	out := map[instKey][]ast.Type{}
	for i, tp := range gen.TypeParams {
		if i >= len(args) {
			break
		}
		if !boundImplReceiver(info, args[i]) {
			continue
		}
		for _, trait := range gen.Bounds[tp] {
			for _, impl := range prog.Impls {
				if impl.Trait != trait {
					continue
				}
				for _, mn := range impl.MethodNames {
					if k, margs, ok := implMethodInst(info, impl, args[i], mn, nil); ok {
						out[k] = margs
					}
				}
			}
		}
	}
	return out
}

// boundImplReceiver reports whether a generic impl's methods for t keep one
// declaration per instance: t is a kept generic enum, an array, a slice or a
// tuple, with no type parameter left in it.
func boundImplReceiver(info *checker.Info, t ast.Type) bool {
	if containsParamType(t) {
		return false
	}
	switch t := t.(type) {
	case ast.EnumType:
		ed, ok := info.Enums[t.Name]
		return len(t.Args) > 0 && ok && len(ed.TypeParams) > 0 && !enumNeedsClone(ed, info)
	case ast.ArrayType, ast.SliceType, ast.TupleType:
		return true
	}
	return false
}

func genericsReachedFrom(prog *ast.Program, info *checker.Info, kept map[string]bool) map[string]bool {
	byName := make(map[string]*ast.FuncDecl, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		byName[fn.Name] = fn
	}
	out := make(map[string]bool, len(kept))
	var work []string
	for name := range kept {
		out[name] = true
		work = append(work, name)
	}
	for len(work) > 0 {
		fn := byName[work[len(work)-1]]
		work = work[:len(work)-1]
		if fn == nil || fn.Body == nil {
			continue
		}
		ast.Walk(fn.Body, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			if _, isGen := info.GenericFuncs[id.Name]; isGen && !out[id.Name] {
				out[id.Name] = true
				work = append(work, id.Name)
			}
			return true
		})
	}
	return out
}

func implMethodInst(info *checker.Info, impl *ast.ImplDecl, recv ast.Type, mn string, methodArgs []ast.Type) (instKey, []ast.Type, bool) {
	ns, ok := ast.ReceiverNamespace(recv)
	if !ok || (len(impl.TypeParams) == 0 && len(methodArgs) == 0) {
		return instKey{}, nil, false
	}
	pset := map[string]bool{}
	for _, itp := range impl.TypeParams {
		pset[itp] = true
	}
	psub := map[string]ast.Type{}
	if !checker.UnifyImplType(impl.Type, recv, pset, psub) {
		return instKey{}, nil, false
	}
	genName, _, _ := info.ResolveMethod(ns, mn, []string{impl.Trait})
	mgen, isGen := info.GenericFuncs[genName]
	for _, pre := range []string{"__method_", "__assoc_"} {
		if isGen {
			break
		}
		genName = pre + ns + "_" + mn
		mgen, isGen = info.GenericFuncs[genName]
	}
	if !isGen {
		return instKey{}, nil, false
	}
	margs := make([]ast.Type, len(mgen.TypeParams))
	for k, mtp := range mgen.TypeParams {
		if v, found := psub[mtp]; found {
			margs[k] = v
		} else if len(methodArgs) > 0 {
			margs[k], methodArgs = methodArgs[0], methodArgs[1:]
		} else {
			return instKey{}, nil, false
		}
	}
	if len(methodArgs) > 0 || hasParamType(margs) {
		return instKey{}, nil, false
	}
	return instKey{name: genName, mang: ast.MangleInst(genName, margs)}, margs, true
}

func assocCallee(prog *ast.Program, info *checker.Info, c *ast.Call) (string, []ast.Type, bool) {
	if c.Method == nil || !c.Method.Assoc {
		return "", nil, false
	}
	recv := c.Method.Receiver
	if containsParamType(recv) {
		return "", nil, false
	}
	if len(c.TypeArgs) == 0 && !ast.Structural(recv) {
		et, ok := recv.(ast.EnumType)
		if !ok || len(et.Args) == 0 {
			return "", nil, false
		}
		ed := info.Enums[et.Name]
		if ed == nil || len(ed.TypeParams) == 0 {
			return "", nil, false
		}
	}
	fa, ok := c.Callee.(*ast.FieldAccess)
	if !ok {
		return "", nil, false
	}
	for _, impl := range prog.Impls {
		if c.Method.OwnerTrait != "" && impl.Trait != c.Method.OwnerTrait {
			continue
		}
		if !slices.Contains(impl.MethodNames, fa.Field) {
			continue
		}
		if k, margs, ok := implMethodInst(info, impl, recv, fa.Field, c.TypeArgs); ok {
			return k.name, margs, true
		}
	}
	return "", nil, false
}

func hasDiagnosticCode(err error) bool {
	switch e := err.(type) {
	case nil:
		return false
	case *checker.Error:
		return e.ErrCode != ""
	case diag.Errors:
		for _, one := range e {
			if hasDiagnosticCode(one) {
				return true
			}
		}
		return false
	}
	var one *checker.Error
	if errors.As(err, &one) {
		return one.ErrCode != ""
	}
	return hasDiagnosticCode(errors.Unwrap(err))
}

// typeLimitErrors is the E106 diagnostics of err.
func typeLimitErrors(err error) diag.Errors {
	var out diag.Errors
	switch e := err.(type) {
	case *checker.Error:
		if e.ErrCode == "E106" {
			out = append(out, e)
		}
	case diag.Errors:
		for _, one := range e {
			out = append(out, typeLimitErrors(one)...)
		}
	}
	return out
}

func dedupeErrors(errs []error) []error {
	seen := map[string]bool{}
	out := errs[:0:0]
	for _, e := range errs {
		if k := e.Error(); !seen[k] {
			seen[k] = true
			out = append(out, e)
		}
	}
	return out
}

// forKeptGenericType reports whether the type of a generic impl keeps its
// type arguments, so that no instance of the impl takes its place.
func forKeptGenericType(impl *ast.ImplDecl, info *checker.Info) bool {
	switch t := impl.Type.(type) {
	case ast.ArrayType, ast.SliceType, ast.TupleType:
		return true
	case ast.StructType:
		return t.Name == "Map" || t.Name == "Cell"
	case ast.EnumType:
		ed := genericEnum(info, t.Name)
		return ed != nil && !enumNeedsClone(ed, info)
	}
	return false
}

func genericEnum(info *checker.Info, name string) *ast.EnumDecl {
	ed, ok := info.Enums[name]
	if !ok || len(ed.TypeParams) == 0 {
		return nil
	}
	return ed
}

func typeRefsGenericNominal(t ast.Type, info *checker.Info) bool {
	switch x := t.(type) {
	case ast.StructType:
		if len(x.Args) > 0 {
			if _, isGen := info.GenericStructs[x.Name]; isGen {
				return true
			}
		}
		for _, a := range x.Args {
			if typeRefsGenericNominal(a, info) {
				return true
			}
		}
	case ast.EnumType:
		if len(x.Args) > 0 && genericEnum(info, x.Name) != nil {
			return true
		}
		for _, a := range x.Args {
			if typeRefsGenericNominal(a, info) {
				return true
			}
		}
	case ast.ArrayType:
		return typeRefsGenericNominal(x.Elem, info)
	case ast.SliceType:
		return typeRefsGenericNominal(x.Elem, info)
	case ast.TupleType:
		for _, e := range x.Elems {
			if typeRefsGenericNominal(e, info) {
				return true
			}
		}
	case *ast.FuncType:
		return false
	}
	return false
}

// A payload-free `Enum.Variant` of a cloned enum as the bare variant, which the
// expected type resolves to the clone.
func unqualifiedClonedVariant(e ast.Expr, cloned map[string]bool, info *checker.Info) ast.Expr {
	fa, ok := e.(*ast.FieldAccess)
	if !ok {
		return e
	}
	tid, ok := fa.Target.(*ast.Ident)
	if !ok || tid.Local || !cloned[tid.Name] {
		return e
	}
	for _, v := range info.Enums[tid.Name].Variants {
		if v.Name == fa.Field && len(v.Payloads) == 0 {
			return &ast.Ident{P: fa.P, Name: fa.Field}
		}
	}
	return e
}

// unqualifiedClonedPattern drops the qualifier of a variant pattern that names
// a cloned enum. The clone has another name, and the scrutinee gives it.
func unqualifiedClonedPattern(qualifier string, cloned map[string]bool) string {
	if cloned[qualifier] {
		return ""
	}
	return qualifier
}

func unqualifyClonedPatterns(payloads []*ast.TuplePatElem, elems []ast.TuplePatElem, cloned map[string]bool) {
	visit := func(el *ast.TuplePatElem) {
		el.VariantModule = unqualifiedClonedPattern(el.VariantModule, cloned)
		unqualifyClonedPatterns(el.VariantPayloads, el.Nested, cloned)
	}
	for _, el := range payloads {
		if el != nil {
			visit(el)
		}
	}
	for i := range elems {
		visit(&elems[i])
	}
}

func enumNeedsClone(ed *ast.EnumDecl, info *checker.Info) bool {
	for _, v := range ed.Variants {
		for _, p := range v.Payloads {
			if typeRefsGenericNominal(p, info) {
				return true
			}
		}
	}
	return false
}

func sortKeys(ks []instKey) {
	for i := 1; i < len(ks); i++ {
		j := i
		for j > 0 && (ks[j-1].name > ks[j].name ||
			(ks[j-1].name == ks[j].name && ks[j-1].mang > ks[j].mang)) {
			ks[j-1], ks[j] = ks[j], ks[j-1]
			j--
		}
	}
}

func substTypeByName(t ast.Type, sub map[string]ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.ParamType:
		if v, ok := sub[x.Name]; ok {
			return v
		}
		return x
	case ast.StructType:
		if len(x.Args) == 0 {
			if v, ok := sub[x.Name]; ok {
				return v
			}
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = substTypeByName(x.Args[i], sub)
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
			args[i] = substTypeByName(x.Args[i], sub)
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.ArrayType:
		return ast.ArrayType{Elem: substTypeByName(x.Elem, sub)}
	case ast.SliceType:
		return ast.SliceType{Elem: substTypeByName(x.Elem, sub)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = substTypeByName(x.Elems[i], sub)
		}
		return out
	case *ast.FuncType:
		out := &ast.FuncType{Result: substTypeByName(x.Result, sub), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, substTypeByName(p, sub))
		}
		return out
	case ast.ProjType:
		return ast.ProjType{Base: substTypeByName(x.Base, sub), Name: x.Name}
	case ast.DynTraitType:
		return x.MapArgs(func(a ast.Type) ast.Type { return substTypeByName(a, sub) })
	}
	return t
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
		if p, ok := x.Base.(ast.ParamType); ok {
			if v, ok := sub[p.Name+"::"+x.Name]; ok {
				return v
			}
		}
		return ast.ProjType{Base: substituteType(x.Base, sub), Name: x.Name}
	case ast.DynTraitType:
		return x.MapArgs(func(a ast.Type) ast.Type { return substituteType(a, sub) })
	}
	return t
}

func substituteBlock(b *ast.Block, sub map[string]ast.Type) {
	if b == nil {
		return
	}
	substituteNode(b, sub)
}

func substituteNode(n ast.Node, sub map[string]ast.Type) {
	if n == nil {
		return
	}
	ast.Walk(n, func(n ast.Node) bool {
		rewritePatternNodeTypes(n, func(t ast.Type) ast.Type { return substituteType(t, sub) })
		switch x := n.(type) {
		case *ast.Var:
			x.Type = substituteType(x.Type, sub)
		case *ast.StructLit:
			for i := range x.TypeArgs {
				x.TypeArgs[i] = substituteType(x.TypeArgs[i], sub)
			}
		case *ast.Call:
			for i := range x.TypeArgs {
				x.TypeArgs[i] = substituteType(x.TypeArgs[i], sub)
			}
			substituteAssocReceiver(x, sub)
			if x.Method != nil && !x.Method.Assoc && containsParamType(x.Method.Receiver) {
				site := *x.Method
				site.Receiver = substituteType(site.Receiver, sub)
				x.Method = &site
			}
			mapDynSignature(x, func(t ast.Type) ast.Type { return substituteType(t, sub) })
		case *ast.Ident:
			for i := range x.TypeArgs {
				x.TypeArgs[i] = substituteType(x.TypeArgs[i], sub)
			}
		case *ast.MapLit:
			x.KeyType = substituteType(x.KeyType, sub)
			x.ValueType = substituteType(x.ValueType, sub)
		case *ast.ArrayLit:
			x.ElemType = substituteType(x.ElemType, sub)
		case *ast.CastExpr:
			x.Target = substituteType(x.Target, sub)
		case *ast.DowncastExpr:
			x.Target = substituteType(x.Target, sub)
		case *ast.TryOp:
			x.Type = substituteType(x.Type, sub)
		case *ast.Lambda:
			for i := range x.Params {
				x.Params[i].Type = substituteType(x.Params[i].Type, sub)
			}
			x.ReturnType = substituteType(x.ReturnType, sub)
			for i := range x.Captures {
				x.Captures[i].Type = substituteType(x.Captures[i].Type, sub)
			}
		case *ast.FuncDecl:
			for i := range x.Params {
				x.Params[i].Type = substituteType(x.Params[i].Type, sub)
			}
			x.ReturnType = substituteType(x.ReturnType, sub)
		}
		return true
	})
}

// instantiateFunc is a copy of gen named name, with sub put in for its type
// parameters and its const parameters.
func instantiateFunc(info *checker.Info, gen *ast.FuncDecl, name string, sub map[string]ast.Type) *ast.FuncDecl {
	sub = withProjections(info, sub)
	c := cloneFuncDecl(gen)
	c.Name = name
	c.TypeParams = nil
	c.Instance = true
	for i := range c.Params {
		c.Params[i].Type = substituteType(c.Params[i].Type, sub)
	}
	c.ReturnType = substituteType(c.ReturnType, sub)
	if len(c.BoundArgs) > 0 {
		args := make(map[string][][]ast.Type, len(c.BoundArgs))
		for tp, lists := range c.BoundArgs {
			for _, l := range lists {
				out := make([]ast.Type, len(l))
				for i, a := range l {
					out[i] = substituteType(a, sub)
				}
				args[tp] = append(args[tp], out)
			}
		}
		c.BoundArgs = args
	}
	substituteBlock(c.Body, sub)
	substituteConstParams(c, sub)
	return c
}

// withProjections adds to sub each associated type of an argument: T::Item
// maps to what the impl for the argument of T binds Item to.
func withProjections(info *checker.Info, sub map[string]ast.Type) map[string]ast.Type {
	out := make(map[string]ast.Type, len(sub))
	for tp, arg := range sub {
		out[tp] = arg
		tn, ok := ast.ReceiverTypeName(arg)
		if !ok {
			continue
		}
		for assoc := range info.AssocBindings[tn] {
			out[tp+"::"+assoc] = checker.ResolveProjections(info, ast.ProjType{Base: arg, Name: assoc})
		}
	}
	return out
}

func substituteConstParams(fn *ast.FuncDecl, sub map[string]ast.Type) {
	if len(fn.ConstParams) == 0 {
		return
	}
	fn.ConstParams = nil
	ast.RewriteBlockExprs(fn.Body, func(e ast.Expr) ast.Expr {
		id, ok := e.(*ast.Ident)
		if !ok || !id.ConstParam {
			return e
		}
		if v, ok := sub[id.Name].(ast.ConstArg); ok {
			return &ast.NumberLit{P: id.P, Value: v.Value}
		}
		return e
	})
}

func substituteAssocReceiver(c *ast.Call, sub map[string]ast.Type) {
	if c.Method == nil || !c.Method.Assoc {
		return
	}
	pt, ok := c.Method.Receiver.(ast.ParamType)
	if !ok {
		return
	}
	fa, ok := c.Callee.(*ast.FieldAccess)
	if !ok {
		return
	}
	tid, ok := fa.Target.(*ast.Ident)
	if !ok || tid.Name != pt.Name {
		return
	}
	ct, ok := sub[pt.Name]
	if !ok {
		return
	}
	site := *c.Method
	site.Receiver = ct
	c.Method = &site
	if st, ok := ct.(ast.StructType); ok && len(st.Args) > 0 {
		fa.Target = &ast.Ident{P: tid.P, Name: ast.MangleInst(st.Name, st.Args)}
		return
	}
	name, ok := concreteTypeNameOf(ct)
	if !ok && ast.Structural(ct) {
		name, ok = ast.ReceiverNamespace(ct)
	}
	if ok {
		fa.Target = &ast.Ident{P: tid.P, Name: name}
	}
}

func methodCallsOn(prog *ast.Program) map[string]bool {
	out := map[string]bool{}
	for _, fn := range prog.Funcs {
		if fn.Body == nil {
			continue
		}
		ast.Walk(fn.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.Call); ok && c.Method != nil {
				switch r := c.Method.Receiver.(type) {
				case ast.StructType:
					out[ast.MangleInst(r.Name, r.Args)+"."+c.Method.Field] = true
				}
			}
			return true
		})
	}
	return out
}

// dropUncalled takes the body of each associated function of fns that no call
// reaches. An impl needs the function, but its body can call an associated
// function on a `dyn` type argument, which is an error only for a call.
func dropUncalled(prog *ast.Program, info *checker.Info, fns map[string]*ast.FuncDecl) {
	for dropped := true; dropped && len(fns) > 0; {
		dropped = false
		called := map[string]bool{}
		unresolved := map[string]bool{}
		for _, fn := range prog.Funcs {
			if fn.Body == nil {
				continue
			}
			ast.Walk(fn.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					called[id.Name] = true
				}
				c, ok := n.(*ast.Call)
				if !ok || c.Method == nil || !c.Method.Assoc {
					return true
				}
				recv := c.Method.Receiver
				if _, onDyn := recv.(ast.DynTraitType); onDyn || !mentionsDyn(recv) || containsParamType(recv) {
					return true
				}
				found := false
				for _, impl := range prog.Impls {
					if !slices.Contains(impl.MethodNames, c.Method.Field) {
						continue
					}
					if k, _, ok := implMethodInst(info, impl, recv, c.Method.Field, c.TypeArgs); ok {
						called[k.mang] = true
						found = true
					}
				}
				if !found {
					unresolved[c.Method.Field] = true
				}
				return true
			})
		}
		for key, fn := range fns {
			if !called[key] && !called[fn.Name] && !unresolved[fn.MethodSimpleName] {
				fn.Body = &ast.Block{P: fn.P, Stmts: []ast.Stmt{&ast.Loop{P: fn.P, Body: &ast.Block{P: fn.P}}}}
				delete(fns, key)
				dropped = true
			}
		}
	}
}

func mentionsDyn(t ast.Type) bool {
	switch x := t.(type) {
	case ast.DynTraitType:
		return true
	case ast.StructType:
		return slices.ContainsFunc(x.Args, mentionsDyn)
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, mentionsDyn)
	case ast.ArrayType:
		return mentionsDyn(x.Elem)
	case ast.SliceType:
		return mentionsDyn(x.Elem)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, mentionsDyn)
	}
	return false
}

func wrapsReceiver(t ast.Type, recv ast.Type) bool {
	switch x := t.(type) {
	case ast.StructType:
		for _, a := range x.Args {
			if mentionsType(a, recv) || wrapsReceiver(a, recv) {
				return true
			}
		}
	case ast.EnumType:
		for _, a := range x.Args {
			if wrapsReceiver(a, recv) {
				return true
			}
		}
	case ast.TupleType:
		for _, e := range x.Elems {
			if wrapsReceiver(e, recv) {
				return true
			}
		}
	case ast.ArrayType:
		return wrapsReceiver(x.Elem, recv)
	}
	return false
}

func mentionsType(t, want ast.Type) bool {
	if ast.Equal(t, want) {
		return true
	}
	switch x := t.(type) {
	case ast.StructType:
		for _, a := range x.Args {
			if mentionsType(a, want) {
				return true
			}
		}
	case ast.EnumType:
		for _, a := range x.Args {
			if mentionsType(a, want) {
				return true
			}
		}
	case ast.TupleType:
		for _, e := range x.Elems {
			if mentionsType(e, want) {
				return true
			}
		}
	case ast.ArrayType:
		return mentionsType(x.Elem, want)
	}
	return false
}

func hasParamType(types []ast.Type) bool {
	for _, t := range types {
		if containsParamType(t) {
			return true
		}
	}
	return false
}

func baseTypeName(t ast.Type) (string, bool) {
	switch x := t.(type) {
	case ast.StructType:
		return x.Name, true
	case ast.EnumType:
		return x.Name, true
	}
	return "", false
}

// implBoundsHold reports whether sub satisfies the bounds of a parametric impl.
func implBoundsHold(info *checker.Info, impl *ast.ImplDecl, sub map[string]ast.Type) bool {
	if len(impl.Bounds) == 0 {
		return true
	}
	args := make([]ast.Type, len(impl.TypeParams))
	for i, tp := range impl.TypeParams {
		v, ok := sub[tp]
		if !ok {
			return true
		}
		args[i] = v
	}
	bounds := &ast.FuncDecl{Name: impl.Trait, TypeParams: impl.TypeParams, Bounds: impl.Bounds, BoundArgs: impl.BoundArgs}
	return len(checker.BoundErrors(info, bounds, args, impl.P)) == 0
}

func containsParamType(t ast.Type) bool {
	switch x := t.(type) {
	case ast.ParamType:
		return true
	case ast.StructType:
		return hasParamType(x.Args)
	case ast.EnumType:
		return hasParamType(x.Args)
	case ast.ArrayType:
		return containsParamType(x.Elem)
	case ast.SliceType:
		return containsParamType(x.Elem)
	case ast.TupleType:
		return hasParamType(x.Elems)
	case ast.ProjType:
		return containsParamType(x.Base)
	case *ast.FuncType:
		if containsParamType(x.Result) {
			return true
		}
		return hasParamType(x.Params)
	}
	return false
}

func concreteTypeNameOf(t ast.Type) (string, bool) {
	if _, unit := t.(ast.VoidType); unit {
		return t.String(), true
	}
	return ast.ReceiverTypeName(t)
}

func cloneFuncDecl(fn *ast.FuncDecl) *ast.FuncDecl {
	c := *fn
	c.TypeParams = nil
	c.Params = append([]ast.Param(nil), fn.Params...)
	c.Body = ast.CloneBlock(fn.Body)
	// The instance re-check settles each integer width for its own types, and
	// makes the concatenation of each f-string from the parts of the instance.
	ast.Walk(c.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Binary:
			x.IntWidth, x.IsUnsigned = 0, false
		case *ast.FString:
			x.Desugared = nil
		}
		return true
	})
	return &c
}

// cloneEnum instantiates gen as the enum `name`, its type parameters
// replaced by args.
func cloneEnum(gen *ast.EnumDecl, name string, args []ast.Type) *ast.EnumDecl {
	sub := make(map[string]ast.Type, len(gen.TypeParams))
	for i, tp := range gen.TypeParams {
		sub[tp] = args[i]
	}
	c := *gen
	c.Name = name
	c.Generic = gen.Name
	c.TypeParams = nil
	c.Monomorphized = true
	c.GenericArgs = args
	c.Variants = make([]ast.EnumVariant, len(gen.Variants))
	for i, v := range gen.Variants {
		nv := v
		nv.Payloads = make([]ast.Type, len(v.Payloads))
		for j, p := range v.Payloads {
			nv.Payloads[j] = substituteType(p, sub)
		}
		c.Variants[i] = nv
	}
	return &c
}

// cloneStruct instantiates gen as the struct `name`, its type parameters
// replaced by sub.
func cloneStruct(gen *ast.StructDecl, name string, sub map[string]ast.Type) *ast.StructDecl {
	c := *gen
	c.Name = name
	c.Generic = gen.Name
	for _, tp := range gen.TypeParams {
		c.GenericArgs = append(c.GenericArgs, sub[tp])
	}
	c.TypeParams = nil
	c.Fields = make([]ast.Param, len(gen.Fields))
	for i, f := range gen.Fields {
		c.Fields[i] = ast.Param{Name: f.Name, Type: substituteType(f.Type, sub)}
	}
	return &c
}

// structInstance is the instance of gen with the name mang, or a copy of gen
// for the open instance, which keeps the name.
func structInstance(gen *ast.StructDecl, mang string, sub map[string]ast.Type) *ast.StructDecl {
	c := cloneStruct(gen, mang, sub)
	if mang == gen.Name {
		c.Generic, c.GenericArgs, c.TypeParams = gen.Generic, gen.GenericArgs, gen.TypeParams
	}
	return c
}

func walkBlockStructLits(b *ast.Block, fn func(*ast.StructLit)) {
	if b == nil {
		return
	}
	ast.Walk(b, func(n ast.Node) bool {
		if sl, ok := n.(*ast.StructLit); ok {
			fn(sl)
		}
		return true
	})
}

func rewriteGenericStructTypes(prog *ast.Program, info *checker.Info, into map[instKey][]ast.Type) {
	rewrite := func(slot *ast.Type) {
		if slot == nil {
			return
		}
		*slot = rewriteType(*slot, info, into)
	}
	for _, fn := range prog.Funcs {
		if fn.Receiver != nil {
			rewrite(&fn.Receiver.Type)
		}
		for i := range fn.Params {
			rewrite(&fn.Params[i].Type)
		}
		rewrite(&fn.ReturnType)
		rewriteBlockTypes(fn.Body, info, into)
	}
	for _, impl := range prog.Impls {
		// The methods of `impl T for Box[i32][]` name the concrete struct. An
		// impl for the instance itself is cloned through genericStructInst.
		if _, _, ok := genericStructInst(impl, info); len(impl.TypeParams) == 0 && !ok {
			rewrite(&impl.Type)
		}
	}
	for _, sd := range prog.Structs {
		for i := range sd.Fields {
			rewrite(&sd.Fields[i].Type)
		}
	}
	for _, ed := range prog.Enums {
		if len(ed.TypeParams) > 0 {
			continue
		}
		for vi := range ed.Variants {
			for pi := range ed.Variants[vi].Payloads {
				rewrite(&ed.Variants[vi].Payloads[pi])
			}
		}
	}
}

// genericStructInst is the generic struct and the type arguments that an impl
// without type parameters names, such as `impl T for Box[i32]`. The parser
// spells an applied name as an enum type.
func genericStructInst(impl *ast.ImplDecl, info *checker.Info) (string, []ast.Type, bool) {
	if len(impl.TypeParams) > 0 {
		return "", nil, false
	}
	var name string
	var args []ast.Type
	switch x := impl.Type.(type) {
	case ast.StructType:
		name, args = x.Name, x.Args
	case ast.EnumType:
		name, args = x.Name, x.Args
	}
	if _, isGen := info.GenericStructs[name]; !isGen || len(args) == 0 {
		return "", nil, false
	}
	return name, args, true
}

func funcNamed(prog *ast.Program, name string) *ast.FuncDecl {
	for _, fn := range prog.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	return nil
}

func collectKeys(m map[instKey][]ast.Type) []instKey {
	out := make([]instKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sortKeys(out)
	return out
}

func rewriteType(t ast.Type, info *checker.Info, into map[instKey][]ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.StructType:
		if len(x.Args) == 0 {
			return x
		}
		if gen := info.GenericStructs[x.Name]; gen != nil && hasParamType(x.Args) {
			// Only a kept generic function names an open instance, and it needs
			// the generic struct.
			own := make([]ast.Type, len(gen.TypeParams))
			for i, tp := range gen.TypeParams {
				own[i] = ast.ParamType{Name: tp}
			}
			into[instKey{name: x.Name, mang: x.Name}] = own
			return x
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = rewriteType(x.Args[i], info, into)
		}
		if _, isGen := info.GenericStructs[x.Name]; !isGen {
			return ast.StructType{Name: x.Name, Args: args}
		}
		mang := ast.MangleInst(x.Name, args)
		// Implementation bounds need the original arguments before nominal types become concrete names.
		into[instKey{name: x.Name, mang: mang}] = x.Args
		return ast.StructType{Name: mang}
	case ast.EnumType:
		// The parser spells an applied name as an enum type.
		if _, isStruct := info.GenericStructs[x.Name]; isStruct {
			return rewriteType(ast.StructType{Name: x.Name, Args: x.Args}, info, into)
		}
		if len(x.Args) == 0 {
			ed := genericEnum(info, x.Name)
			if ed == nil || !enumNeedsClone(ed, info) {
				return x
			}
			for range ed.TypeParams {
				x.Args = append(x.Args, ast.NeverType{})
			}
		}
		args := make([]ast.Type, len(x.Args))
		for i := range x.Args {
			args[i] = rewriteType(x.Args[i], info, into)
		}
		if ed := genericEnum(info, x.Name); ed != nil && enumNeedsClone(ed, info) {
			mang := ast.MangleInst(x.Name, args)
			into[instKey{name: x.Name, mang: mang}] = x.Args
			return ast.EnumType{Name: mang}
		}
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.ProjType:
		return ast.ProjType{Base: rewriteType(x.Base, info, into), Name: x.Name}
	case ast.DynTraitType:
		return x.MapArgs(func(a ast.Type) ast.Type { return rewriteType(a, info, into) })
	case ast.ArrayType:
		return ast.ArrayType{Elem: rewriteType(x.Elem, info, into)}
	case ast.SliceType:
		return ast.SliceType{Elem: rewriteType(x.Elem, info, into)}
	case ast.TupleType:
		out := ast.TupleType{Elems: make([]ast.Type, len(x.Elems))}
		for i := range x.Elems {
			out.Elems[i] = rewriteType(x.Elems[i], info, into)
		}
		return out
	case *ast.FuncType:
		out := &ast.FuncType{Result: rewriteType(x.Result, info, into), ParamOwn: x.ParamOwn, ResultOwn: x.ResultOwn, Once: x.Once}
		for _, p := range x.Params {
			out.Params = append(out.Params, rewriteType(p, info, into))
		}
		return out
	}
	return t
}

// mapDynSignature copies the call site, because clones of a body share it.
func mapDynSignature(call *ast.Call, f func(ast.Type) ast.Type) {
	if call.Method == nil || len(call.Method.DynSignature) == 0 {
		return
	}
	site := *call.Method
	site.DynSignature = make([]ast.Type, len(call.Method.DynSignature))
	for i, t := range call.Method.DynSignature {
		site.DynSignature[i] = f(t)
	}
	call.Method = &site
}

func rewriteBlockTypes(b *ast.Block, info *checker.Info, into map[instKey][]ast.Type) {
	if b == nil {
		return
	}
	rewrite := func(t ast.Type) ast.Type {
		if t == nil {
			return nil
		}
		return rewriteType(t, info, into)
	}
	ast.Walk(b, func(n ast.Node) bool {
		rewritePatternNodeTypes(n, rewrite)
		switch x := n.(type) {
		case *ast.Var:
			x.Type = rewrite(x.Type)
		case *ast.StructLit:
			for i := range x.TypeArgs {
				x.TypeArgs[i] = rewrite(x.TypeArgs[i])
			}
		case *ast.Call:
			for i := range x.TypeArgs {
				x.TypeArgs[i] = rewrite(x.TypeArgs[i])
			}
			mapDynSignature(x, rewrite)
		case *ast.Ident:
			for i := range x.TypeArgs {
				x.TypeArgs[i] = rewrite(x.TypeArgs[i])
			}
		case *ast.MapLit:
			x.KeyType = rewrite(x.KeyType)
			x.ValueType = rewrite(x.ValueType)
		case *ast.ArrayLit:
			x.ElemType = rewrite(x.ElemType)
		case *ast.CastExpr:
			x.Target = rewrite(x.Target)
		case *ast.DowncastExpr:
			x.Target = rewrite(x.Target)
		case *ast.TryOp:
			x.Type = rewrite(x.Type)
		case *ast.Lambda:
			for i := range x.Params {
				x.Params[i].Type = rewrite(x.Params[i].Type)
			}
			x.ReturnType = rewrite(x.ReturnType)
			for i := range x.Captures {
				x.Captures[i].Type = rewrite(x.Captures[i].Type)
			}
		case *ast.FuncDecl:
			for i := range x.Params {
				x.Params[i].Type = rewrite(x.Params[i].Type)
			}
			x.ReturnType = rewrite(x.ReturnType)
		}
		return true
	})
}

// Pattern names use the concrete struct types of their payload slots.
func rewritePatternNodeTypes(n ast.Node, rewrite func(ast.Type) ast.Type) {
	switch x := n.(type) {
	case *ast.Match:
		for _, arm := range x.Arms {
			rewritePayloadPatternTypes(arm.Payloads, arm.BindingTypes, rewrite)
			rewriteTuplePatternTypes(arm.TupleElems, arm.BindingTypes, rewrite)
		}
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			rewritePayloadPatternTypes(arm.Payloads, arm.BindingTypes, rewrite)
			rewriteTuplePatternTypes(arm.TupleElems, arm.BindingTypes, rewrite)
		}
	}
}

func rewritePayloadPatternTypes(elems []*ast.TuplePatElem, types []ast.Type, rewrite func(ast.Type) ast.Type) {
	for i, elem := range elems {
		if elem != nil && i < len(types) {
			types[i] = rewrite(types[i])
			rewritePatternElemType(elem, types[i], rewrite)
		}
	}
}

func rewriteTuplePatternTypes(elems []ast.TuplePatElem, types []ast.Type, rewrite func(ast.Type) ast.Type) {
	for i := range elems {
		if i < len(types) {
			types[i] = rewrite(types[i])
			rewritePatternElemType(&elems[i], types[i], rewrite)
		}
	}
}

func rewritePatternElemType(elem *ast.TuplePatElem, t ast.Type, rewrite func(ast.Type) ast.Type) {
	if st, ok := t.(ast.StructType); ok && elem.IsStruct {
		elem.VariantName = st.Name
	}
	rewritePayloadPatternTypes(elem.VariantPayloads, elem.VariantBindingTypes, rewrite)
	rewriteTuplePatternTypes(elem.Nested, elem.NestedTypes, rewrite)
}

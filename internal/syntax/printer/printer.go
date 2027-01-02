package printer

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

func Print(prog *ast.Program) string {
	var b strings.Builder
	for _, sd := range prog.Structs {
		printStructDecl(&b, sd)
	}
	for _, cd := range prog.Consts {
		printConstDecl(&b, cd)
	}
	for _, fn := range prog.Funcs {
		printFunc(&b, fn)
	}
	return b.String()
}

func printConstDecl(b *strings.Builder, cd *ast.ConstDecl) {
	if cd.PackageScoped {
		b.WriteString("pub(package) ")
	} else if cd.Public {
		b.WriteString("pub ")
	}
	b.WriteString("const ")
	b.WriteString(cd.Name)
	if cd.Type != nil {
		b.WriteString(": ")
		b.WriteString(printType(cd.Type))
	}
	b.WriteString(" = ")
	printExpr(b, cd.Value)
	b.WriteString(";\n")
}

func printStructDecl(b *strings.Builder, sd *ast.StructDecl) {
	if sd.ValueType {
		b.WriteString("@value\n")
	}
	if sd.Secret {
		b.WriteString("@secret\n")
	}
	if len(sd.Derives) > 0 {
		b.WriteString("@derive(")
		for i, d := range sd.Derives {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(d)
		}
		b.WriteString(")\n")
	}
	if sd.MustConsume {
		b.WriteString("@must_consume\n")
	}
	if sd.PackageScoped {
		b.WriteString("pub(package) ")
	} else if sd.Public {
		b.WriteString("pub ")
	}
	if sd.Opaque {
		b.WriteString("opaque ")
	}
	b.WriteString("struct ")
	b.WriteString(sd.Name)
	writeDeclTypeParams(b, sd.TypeParams)
	b.WriteString(" { ")
	for i, f := range sd.Fields {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(f.Name)
		b.WriteString(": ")
		b.WriteString(printType(f.Type))
	}
	b.WriteString(" }\n")
}

func printFunc(b *strings.Builder, fn *ast.FuncDecl) {
	if fn.ImportIface != "" {
		b.WriteString("@import(\"")
		b.WriteString(fn.ImportIface)
		b.WriteString("\", \"")
		b.WriteString(fn.ImportWITName)
		b.WriteString("\"" + fn.ImportForm.Args() + ")\n")
	}
	if fn.PackageScoped {
		b.WriteString("pub(package) ")
	} else if fn.Public {
		b.WriteString("pub ")
	}
	if fn.Fip || fn.Fbip {
		if fn.Fbip {
			b.WriteString("fbip")
		} else {
			b.WriteString("fip")
		}
		if fn.FipAllowance > 0 {
			b.WriteByte('(')
			b.WriteString(strconv.Itoa(fn.FipAllowance))
			b.WriteByte(')')
		}
		b.WriteByte(' ')
	}
	if fn.Async {
		b.WriteString("async ")
	}
	if fn.Unsafe {
		b.WriteString("unsafe ")
	}
	b.WriteString("function ")
	if fn.Receiver != nil {
		b.WriteByte('(')
		b.WriteString(fn.Receiver.Name)
		b.WriteString(": ")
		b.WriteString(printType(fn.Receiver.Type))
		b.WriteString(") ")
	}
	b.WriteString(fn.Name)
	b.WriteByte('(')
	for i, p := range fn.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		if p.Send {
			b.WriteString("send ")
		} else if p.Own {
			b.WriteString("own ")
		}
		b.WriteString(p.Name)
		b.WriteString(": ")
		b.WriteString(printType(p.Type))
	}
	b.WriteByte(')')
	if fn.ReturnType != nil {
		b.WriteString(": ")
		b.WriteString(ast.OwnedResultPrefix(fn.ReturnType, fn.ReturnOwn))
		b.WriteString(printType(fn.WrittenResult()))
	}
	if fn.ImportIface != "" {
		b.WriteString(";\n")
		return
	}
	b.WriteByte(' ')
	printBlock(b, fn.Body)
	b.WriteByte('\n')
}

func printBlock(b *strings.Builder, blk *ast.Block) {
	b.WriteString("{ ")
	for _, s := range blk.Stmts {
		printStmt(b, s)
		b.WriteByte(' ')
	}
	b.WriteByte('}')
}

func printStmt(b *strings.Builder, s ast.Stmt) {
	switch x := s.(type) {
	case *ast.Block:
		if x.IsUnsafe {
			b.WriteString("unsafe ")
		}
		printBlock(b, x)
	case *ast.If:
		b.WriteString("if (")
		printExpr(b, x.Cond)
		b.WriteString(") ")
		printStmt(b, x.Then)
		if x.Else != nil {
			b.WriteString(" else ")
			printStmt(b, x.Else)
		}
	case *ast.While:
		b.WriteString("while (")
		printExpr(b, x.Cond)
		b.WriteString(") ")
		printStmt(b, x.Body)
	case *ast.Loop:
		b.WriteString("loop ")
		printStmt(b, x.Body)
	case *ast.For:
		b.WriteString("for (")
		if x.Init != nil {
			printForInit(b, x.Init)
		} else {
			b.WriteByte(';')
		}
		b.WriteByte(' ')
		printExpr(b, x.Cond)
		b.WriteString("; ")
		if x.Step != nil {
			printForStep(b, x.Step)
		}
		b.WriteString(") ")
		printStmt(b, x.Body)
	case *ast.Break:
		b.WriteString("break;")
	case *ast.Continue:
		b.WriteString("continue;")
	case *ast.Return:
		b.WriteString("return")
		if x.Value != nil {
			b.WriteByte(' ')
			printExpr(b, x.Value)
		}
		b.WriteByte(';')
	case *ast.Var:
		if x.Const {
			b.WriteString("const ")
		} else {
			b.WriteString("let ")
		}
		b.WriteString(x.Name)
		if x.Type != nil {
			b.WriteString(": ")
			b.WriteString(printType(x.Type))
		}
		b.WriteString(" = ")
		printExpr(b, x.Init)
		b.WriteByte(';')
	case *ast.Destructure:
		if x.Fields != nil {
			b.WriteString("let ")
			b.WriteString(x.StructName)
			b.WriteString(" { ")
			for i, field := range x.Fields {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(field)
				if i < len(x.Names) && x.Names[i] != field {
					b.WriteString(": ")
					b.WriteString(x.Names[i])
				}
			}
			b.WriteString(" } = ")
			printExpr(b, x.Init)
			b.WriteByte(';')
			break
		}
		b.WriteString("let ")
		printDestructurePattern(b, x)
		b.WriteString(" = ")
		printExpr(b, x.Init)
		b.WriteByte(';')
	case *ast.ExprStmt:
		printExpr(b, x.Expr)
		b.WriteByte(';')
	case *ast.FuncDecl:
		b.WriteString("function ")
		b.WriteString(x.Name)
		b.WriteByte('(')
		for i, p := range x.Params {
			if i > 0 {
				b.WriteString(", ")
			}
			if p.Send {
				b.WriteString("send ")
			} else if p.Own {
				b.WriteString("own ")
			}
			b.WriteString(p.Name)
			b.WriteString(": ")
			b.WriteString(printType(p.Type))
		}
		b.WriteByte(')')
		if x.ReturnType != nil {
			b.WriteString(": ")
			b.WriteString(ast.OwnedResultPrefix(x.ReturnType, x.ReturnOwn))
			b.WriteString(printType(x.ReturnType))
		}
		b.WriteByte(' ')
		printBlock(b, x.Body)
	}
}

func printExpr(b *strings.Builder, e ast.Expr) {
	switch x := e.(type) {
	case *ast.NumberLit:
		if x.Value < 0 {
			b.WriteString("(- ")
			fmt.Fprintf(b, "%d", -x.Value)
			b.WriteByte(')')
		} else {
			fmt.Fprintf(b, "%d", x.Value)
		}
	case *ast.UnitLit:
		b.WriteString("()")
	case *ast.BoolLit:
		if x.Value {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case *ast.FloatLit:
		v := x.Value
		neg := false
		if v < 0 {
			neg = true
			v = -v
		}
		s := fmt.Sprintf("%g", v)
		if !strings.ContainsAny(s, ".eE") {
			s += ".0"
		}
		if neg {
			b.WriteString("(- ")
			b.WriteString(s)
			b.WriteByte(')')
		} else {
			b.WriteString(s)
		}
	case *ast.CharLit:
		b.WriteString(x.Raw)
	case *ast.StringLit:
		b.WriteByte('"')
		for i := 0; i < len(x.Value); i++ {
			c := x.Value[i]
			switch c {
			case '"':
				b.WriteString(`\"`)
			case '\\':
				b.WriteString(`\\`)
			case '\n':
				b.WriteString(`\n`)
			case '\t':
				b.WriteString(`\t`)
			case '\r':
				b.WriteString(`\r`)
			default:
				b.WriteByte(c)
			}
		}
		b.WriteByte('"')
	case *ast.CastExpr:
		b.WriteString("(as ")
		b.WriteString(x.Target.String())
		b.WriteByte(' ')
		printExpr(b, x.Inner)
		b.WriteByte(')')
	case *ast.DowncastExpr:
		b.WriteString("(as? ")
		b.WriteString(x.Target.String())
		b.WriteByte(' ')
		printExpr(b, x.Inner)
		b.WriteByte(')')
	case *ast.Ident:
		b.WriteString(x.Name)
	case *ast.Unary:
		b.WriteByte('(')
		b.WriteString(x.Op)
		b.WriteByte(' ')
		printExpr(b, x.Operand)
		b.WriteByte(')')
	case *ast.Binary:
		b.WriteByte('(')
		printExpr(b, x.Left)
		b.WriteByte(' ')
		b.WriteString(x.Op)
		b.WriteByte(' ')
		printExpr(b, x.Right)
		b.WriteByte(')')
	case *ast.Call:
		printExpr(b, x.Callee)
		if x.TypeArgsWritten {
			writeTypeArgs(b, x.TypeArgs)
		}
		b.WriteByte('(')
		for i, a := range x.Args {
			if i > 0 {
				b.WriteString(", ")
			}
			printExpr(b, a)
		}
		b.WriteByte(')')
	case *ast.Index:
		printExpr(b, x.Array)
		b.WriteByte('[')
		printExpr(b, x.Idx)
		b.WriteByte(']')
	case *ast.SliceExpr:
		printExpr(b, x.Source)
		b.WriteByte('[')
		if x.Low != nil {
			printExpr(b, x.Low)
		}
		b.WriteByte(':')
		if x.High != nil {
			printExpr(b, x.High)
		}
		b.WriteByte(']')
	case *ast.ArrayLit:
		b.WriteByte('[')
		for i, el := range x.Elems {
			if i > 0 {
				b.WriteString(", ")
			}
			printExpr(b, el)
		}
		b.WriteByte(']')
	case *ast.Assign:
		printExpr(b, x.Target)
		if bin, ok := x.Value.(*ast.Binary); ok && x.Op != "" && bin.Op == x.Op && bin.Left == x.Target {
			b.WriteString(" " + x.Op + "= ")
			printExpr(b, bin.Right)
			return
		}
		b.WriteString(" = ")
		printExpr(b, x.Value)
	case *ast.IfExpr:
		b.WriteString("if (")
		printExpr(b, x.Cond)
		b.WriteString(") { ")
		printExpr(b, x.Then)
		b.WriteString(" } else { ")
		printExpr(b, x.Else)
		b.WriteString(" }")
	case *ast.TryOp:
		printExpr(b, x.Inner)
		b.WriteByte('?')
	case *ast.MatchExpr:
		b.WriteString("match (")
		printExpr(b, x.Tag)
		b.WriteString(") { ")
		for i, arm := range x.Arms {
			if i > 0 {
				b.WriteString(", ")
			}
			if arm.IsWildcard {
				b.WriteByte('_')
			} else {
				if q := variantQualifier(arm.VariantModule); q != "" {
					b.WriteString(q)
					b.WriteByte('.')
				}
				b.WriteString(arm.VariantName)
				if len(arm.Bindings) > 0 {
					b.WriteByte('(')
					for j, bind := range arm.Bindings {
						if j > 0 {
							b.WriteString(", ")
						}
						b.WriteString(bind)
					}
					b.WriteByte(')')
				}
			}
			if arm.Guard != nil {
				b.WriteString(" when ")
				printExpr(b, arm.Guard)
			}
			b.WriteString(" => ")
			printExpr(b, arm.Body)
		}
		b.WriteString(" }")
	case *ast.BlockExpr:
		if x.Unsafe {
			b.WriteString("unsafe ")
		}
		b.WriteString("{ ")
		for _, st := range x.Stmts {
			printStmt(b, st)
			b.WriteByte(' ')
		}
		if x.Tail != nil {
			printExpr(b, x.Tail)
			b.WriteByte(' ')
		}
		b.WriteByte('}')
	case *ast.StructLit:
		b.WriteString(x.TypeName)
		if x.TypeArgsWritten {
			writeTypeArgs(b, x.TypeArgs)
		}
		b.WriteString(" { ")
		if x.Base != nil {
			b.WriteString("...")
			printExpr(b, x.Base)
			if len(x.Fields) > 0 {
				b.WriteString(", ")
			}
		}
		for i, f := range x.Fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(f.Name)
			b.WriteString(": ")
			printExpr(b, f.Value)
		}
		b.WriteString(" }")
	case *ast.TupleLit:
		b.WriteByte('(')
		for i, e := range x.Elems {
			if i > 0 {
				b.WriteString(", ")
			}
			printExpr(b, e)
		}
		b.WriteByte(')')
	case *ast.FieldAccess:
		printExpr(b, x.Target)
		b.WriteByte('.')
		b.WriteString(x.Field)
	}
}

func printForInit(b *strings.Builder, s ast.Stmt) {
	printStmt(b, s)
}

func printForStep(b *strings.Builder, s ast.Stmt) {
	if es, ok := s.(*ast.ExprStmt); ok {
		printExpr(b, es.Expr)
		return
	}
	printStmt(b, s)
}

func writeDeclTypeParams(b *strings.Builder, names []string) {
	if len(names) == 0 {
		return
	}
	b.WriteByte('[')
	for i, n := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(n)
	}
	b.WriteByte(']')
}

func writeTypeArgs(b *strings.Builder, args []ast.Type) {
	if len(args) == 0 {
		return
	}
	b.WriteByte('[')
	for i, a := range args {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(printType(a))
	}
	b.WriteByte(']')
}

func printType(t ast.Type) string {
	switch x := t.(type) {
	case ast.NumberType:
		if x.Spelling != "" {
			return x.Spelling
		}
		if !x.IsSigned() {
			switch x.NormalWidth() {
			case 8:
				return "u8"
			case 16:
				return "u16"
			case 32:
				return "u32"
			case 64:
				return "u64"
			}
		}
		if x.NormalWidth() == 64 {
			return "i64"
		}
		if x.NormalWidth() == 16 {
			return "i16"
		}
		return "i32"
	case ast.BoolType:
		return "bool"
	case ast.VoidType:
		return "()"
	case ast.NeverType:
		return "never"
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
		if x.NormalWidth() == 64 {
			return "f64"
		}
		return "f32"
	case ast.LanesType:
		return x.String()
	case ast.StructType:
		return x.Name
	case ast.ArrayType:
		return printType(x.Elem) + "[]"
	case ast.StreamType:
		return "Stream[" + printType(x.Elem) + "]"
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
			out += printType(p)
		}
		out += ") => " + ast.OwnedResultPrefix(x.Result, x.ResultOwn)
		return out + printType(x.Result)
	}
	return ""
}

func printDestructurePattern(b *strings.Builder, x *ast.Destructure) {
	b.WriteByte('(')
	for i, n := range x.Names {
		if i > 0 {
			b.WriteString(", ")
		}
		if i < len(x.Nested) && x.Nested[i] != nil {
			printDestructurePattern(b, x.Nested[i])
			continue
		}
		b.WriteString(n)
	}
	b.WriteByte(')')
}

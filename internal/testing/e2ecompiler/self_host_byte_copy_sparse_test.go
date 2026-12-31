package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelfHostByteCopySparseBlockIDs(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := fullSelfHostProject(t)
	if err := os.WriteFile(filepath.Join(dir, "byte_copy_sparse.fern"), []byte(byteCopySparseDriver), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "byte_copy_sparse.fern", "byte_copy_sparse")
	if out, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
		t.Fatalf("byte loop with non-contiguous block identities: %v\n%s", err, out)
	}
}

const byteCopySparseDriver = `import "./passing"; import "./ast";
import "./semsource";
import "./sembytecopy";
import "./drivers/liftedinst";
import "./ssa";
import "./ssasem";
import "./ssaunits";
import "./typeinfo";
import "./parser";
import "./lexer";

function ins(kind: ssa.InstKind, result: i32, args: i32[], imm: i32, text: string): ssa.SInst {
  return liftedinst.inst(kind, result, args, imm, text);
}
function term(kind: ssa.TermKind, target: i32): ssa.STerm {
  return ssa.STerm { kind_tag: kind, target: target, t: 0, f: 0, cond: 0, value: 0, targets: [] };
}
function main(): i32 {
  let mod = parser.parse_module(lexer.tokenize("function seed(own a: u8[], src: u8[], n: i32): u8[] { return a; }"));
  let f = semsource.build_module(mod).decls[0].func;
  let a = f.params[0]; let n = f.params[2];
  let b: typeinfo.Type = typeinfo.TypeBool(typeinfo.TypeBool { tag: 0 });
  let u: typeinfo.Type = typeinfo.TypeI32(typeinfo.TypeI32 { width: 8, unsigned: true, is_char: false, polymorphic: false });
  let values = [a, a, n, n, a, n, b, u, a, n, n];
  let blocks = [
    ssa.SBlock { id: 100, preds: [], insts: [ins(ssa.ParamIns,0,[],0,""), ins(ssa.ParamIns,1,[],1,""), ins(ssa.ParamIns,2,[],2,""), ins(ssa.ConstIntIns,3,[],0,"")], term: term(ssa.BrTerm,500) },
    ssa.SBlock { id: 500, preds: [100,700], insts: [ins(ssa.PhiIns,4,[0,8],0,""), ins(ssa.PhiIns,5,[3,10],0,""), ssa.semantic_binary(6, [5,2], 0, ast.LtOp)], term: ssa.STerm { ...term(ssa.BrIfTerm,0), cond: 6, t: 700, f: 900 } },
    ssa.SBlock { id: 700, preds: [500], insts: [ins(ssa.ArrayGetSem,7,[1,5],0,""), ins(ssa.AppendSem,8,[4,7],0,""), ins(ssa.ConstIntIns,9,[],1,""), ssa.semantic_binary(10, [5,9], 0, ast.AddOp)], term: term(ssa.BrTerm,500) },
    ssa.SBlock { id: 900, preds: [500], insts: [], term: ssa.STerm { ...term(ssa.RetTerm,0), value: 4 } },
  ];
  f = ssasem.Func { ...f, values: values, graph: ssa.SFunc { ...f.graph, blocks: blocks, entry: 100, nvals: values.len() } };
  let contracts = [
    ssasem.Contract { name: "__fern_bytes_append_range", params: [a,a,n,n], modes: [passing.Counted,passing.Borrow,passing.Value,passing.Value], result: a },
    ssasem.Contract { name: "__fern_bytes_write_range", params: [a,n,a,n,n], modes: [passing.Counted,passing.Value,passing.Borrow,passing.Value,passing.Value], result: a },
  ];
  let r = sembytecopy.rewrite(f, contracts);
  if (!r.changed) { return 1; }
  let analysis = ssasem.analyze(r.func);
  if (!analysis.ok) { eprint(analysis.why); return 2; }
  let plan = ssaunits.plan(r.func, [passing.Counted, passing.Borrow, passing.Value], ssaunits.no_view());
  if (!plan.ok) { eprint(plan.why); return 3; }
  return 0;
}
`

package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const interpSlotContractHook = `function contract_ident(name: string, slot: i32): ast.ExprIdent {
  return ast.ExprIdent { name: name, line: 1, col: 1, ty: "", builtin: false, slot: slot };
}

function contract_read(name: string, slot: i32, env: Env): string {
  return value_text(eval_ident(contract_ident(name, slot), unsafe { share_unchecked(Env { ...env }) }).value);
}

pub function contract_slot_reads(): i32 {
  let heap = interpheap.create();
  let seen = interpslots.SEEN;
  let root = new_env(heap).bind("a", v_int(1)).bind("b", v_int(2));
  let inner = scope_env(unsafe { share_unchecked(Env { ...root }) }, true).bind("c", v_int(3));
  if (contract_read("b", seen | interpslots.place_bits(1, 1), inner) != "2") { return 1; }
  if (contract_read("c", seen | interpslots.place_bits(0, 0), inner) != "3") { return 2; }
  // A place that holds a different name, or no slot, gives the scan.
  if (contract_read("a", seen | interpslots.place_bits(1, 1), inner) != "1") { return 3; }
  if (contract_read("c", seen | interpslots.place_bits(0, 9), inner) != "3") { return 4; }
  if (contract_read("c", seen | interpslots.place_bits(7, 0), inner) != "3") { return 5; }
  if (contract_read("b", seen, inner) != "2") { return 6; }
  // The first scope of a call counts from its first parameter.
  let called = Env { ...root, base: 1 };
  if (contract_read("b", seen | interpslots.place_bits(0, 0), called) != "2") { return 7; }
  let nested = scope_env(unsafe { share_unchecked(Env { ...called }) }, true);
  if (contract_read("b", seen | interpslots.place_bits(1, 0), nested) != "2") { return 8; }
  // The check refuses a place that a later binding of the name hides.
  let twice = new_env(heap).bind("a", v_int(1)).bind("a", v_int(5));
  let hidden = eval_ident(contract_ident("a", seen | interpslots.CHECK | interpslots.place_bits(0, 0)), unsafe { share_unchecked(Env { ...twice }) }).value;
  if (!is_err(hidden)) { return 9; }
  if (contract_read("a", seen | interpslots.CHECK | interpslots.place_bits(0, 1), twice) != "5") { return 10; }
  // A last use moves the value out of its slot. A read with no mark does not.
  let held = new_env(heap).bind("n", v_int(4)).bind("xs", v_arr(heap, [v_int(8)]));
  let kept = eval_ident(contract_ident("xs", seen | interpslots.place_bits(0, 1)), unsafe { share_unchecked(Env { ...held }) });
  if (is_err(kept.value) || is_err(kept.env.lookup("xs"))) { return 11; }
  let moved = eval_ident(contract_ident("xs", seen | interpslots.LAST | interpslots.place_bits(0, 1)), unsafe { share_unchecked(Env { ...held }) });
  if (is_err(moved.value) || !is_err(moved.env.lookup("xs")) || value_text(moved.env.lookup("n")) != "4") { return 12; }
  let scanned = eval_ident(contract_ident("xs", seen | interpslots.LAST), unsafe { share_unchecked(Env { ...held }) });
  if (is_err(scanned.value) || !is_err(scanned.env.lookup("xs"))) { return 13; }
  return 0;
}

struct ContractPlaces { locals: i32, placed: i32 }

function contract_count(e: ast.Expr, own acc: ContractPlaces): ContractPlaces {
  if let ast.ExprIdent(id) = e {
    if (id.name.starts_with("$binding$")) {
      return ContractPlaces { locals: acc.locals + 1, placed: acc.placed + if (interpslots.has_place(id.slot)) { 1 } else { 0 } };
    }
  }
  return acc;
}

// Each read of a local of the source on stdin has a place.
pub function contract_slot_places(source: string): i32 {
  let (mod, uses) = lowered(parser.parse_module(lexer.tokenize(source)));
  let acc = ContractPlaces { locals: 0, placed: 0 };
  for fd in mod.funcs {
    for st in interpslots.resolve(param_layout(fd).names, fd.body, interpheap.no_moves(), false) {
      acc = astwalk.fold_stmt(st, acc, contract_count);
    }
  }
  if (acc.locals < 20) { return 20; }
  if (acc.placed != acc.locals) { eprint(acc.locals - acc.placed); return 21; }
  return 0;
}
`

// Each read of a local in this source is in a scope that the pass counts.
const interpSlotPlacedSource = `enum Step { Go(i32, i32), Stop }
struct Pair { left: i32, right: i32 }
function (p: Pair) sum(extra: i32): i32 {
  let Pair { left, right } = p;
  return left + right + extra;
}
function walk(a: i32, bs: i32[]): i32 {
  let t = a;
  for x in bs {
    let y = x + t;
    if (y > a) {
      let z = y;
      t = z + x;
    }
  }
  let (p, q) = (t, a);
  while (p < q) {
    let step = 1;
    p = p + step;
  }
  let picked = if (p > q) { let d = p - q; d } else { q };
  match (Go(t, picked)) {
    Go(n, m) => { let s = n + m; t = s + p; },
    Stop => { t = q; },
  }
  let twice = (k: i32): i32 => { let w = k + k; return w; };
  return twice(t) + q;
}
function main(): i32 { return walk(1, [2, 3]) + Pair { left: 1, right: 2 }.sum(3); }
`

var interpSlotPrograms = []struct{ name, src string }{
	{"loop-rebinds", `function main():i32 {let total=0;let i=0;while(i<4){let v=i*2;let w=v+1;total=total+w;i=i+1;}if(total!=16){return 1;}return 0;}`},
	{"value-if-in-loop", `function main():i32 {let total=0;let i=0;while(i<4){total=total+if(i>1){let big=i*10;big}else{let small=i;small};i=i+1;}if(total!=51){return 1;}return 0;}`},
	{"value-match-in-loop", `enum E { A(i32), B } function pick(i:i32):E {if(i>1){return A(i);}return B;} function main():i32 {let total=0;for i in 0..4 {let got=match(pick(i)){A(n)=>{let twice=n*2;twice},B=>{let one=1;one}};total=total+got;}if(total!=12){return 1;}return 0;}`},
	{"shadow-in-arms", `enum E { A(i32, i32), B(i32) } function f(e:E, n:i32):i32 {match(e){A(n, m)=>{let n=n+m;return n;},B(m)=>{let k=n+m;return k;}}} function main():i32 {if(f(A(1,2),9)!=3 || f(B(4),9)!=13){return 1;}return 0;}`},
	{"destructure", `struct P { x:i32, y:i32 } function main():i32 {let (a,(b,c))=(1,(2,3));let P { x, y }=P { x:4, y:5 };let total=0;for (i,j) in [(1,2),(3,4)] {let s=i+j;total=total+s;}if(a+b+c+x+y+total!=25){return 1;}return 0;}`},
	{"closures", `function main():i32 {let base=10;let add=(n:i32):i32=>{let local=n+base;return local;};let fs:(()=>i32)[]=[];for k in 0..3 {let held=k;fs=fs.append(():i32=>held+base);}let total=add(1);for f in fs {total=total+f();}if(total!=44){return 1;}return 0;}`},
	{"nested-functions", `function main():i32 {let seed=3;function even(n:i32):boolean {if(n==0){return true;}return odd(n-1);}function odd(n:i32):boolean {if(n==0){return false;}return even(n-1);}let after=seed+1;if(!even(after) || odd(after)){return 1;}return 0;}`},
	{"defer", `function run(xs:i32[]):i32 {let total=0;for x in xs {defer {let last=x;total=total+last;}if(x==2){continue;}let seen=x;total=total+seen;}return total;} function main():i32 {if(run([1,2,3])!=10){return 1;}return 0;}`},
	{"iterator-for", `import "core/iter" as iter; function main():i32 {let total=0;let bias=1;for v in iter.range(0, 3) {let w=v+bias;total=total+w;}for (a, b) in iter.range(0, 2).map((n:i32):(i32, i32)=>(n, bias)) {let s=a+b;total=total+s;}if(total!=9){return 1;}return 0;}`},
	{"generic-receiver", `struct Box[T] { v:T } function (b:Box[T]) map[U](f:(T)=>U):Box[U] {let out=f(b.v);return Box { v:out };} function main():i32 {let b=Box { v:3 };let c=b.map((n:i32):i32=>{let m=n+1;return m;});if(c.v!=4){return 1;}return 0;}`},
	{"last-use-moves", `function grow(xs:i32[], n:i32):i32[] {let out=xs;let i=0;while(i<n){let next=out.append(i);out=next;i=i+1;}return out;} function main():i32 {let xs=grow([], 5);let ys=xs;let zs=ys.with(0, 9);if(xs[0]!=0 || zs[0]!=9 || zs.len()!=5){return 1;}return 0;}`},
}

// The slot of an identifier names the binding that the scan finds, and the
// interpreter runs each program with the comparison on.
func TestSelfHostInterpSlots(t *testing.T) {
	oracle := buildLangBinForInterp(t)
	cli := e2eharness.SelfHostCLI(t)
	stdlib, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatalf("abs stdlib root: %v", err)
	}
	for _, tc := range interpSlotPrograms {
		t.Run(tc.name, func(t *testing.T) {
			if code := interpExit(t, oracle, tc.src); code != 0 {
				t.Fatalf("Go interpreter: exit %d, want 0", code)
			}
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, check := range []string{"0", "1"} {
				cmd := exec.Command(cli, "-stdlib", stdlib, "-interp", src)
				cmd.Env = append(os.Environ(), "FERN_DEBUG_INTERP_SLOTS="+check)
				if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
					t.Fatalf("self-host interpreter, check %s: %v\n%s", check, err, out)
				}
			}
		})
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "interp.fern", "drivers/rundriver.fern")
	f, err := os.OpenFile(filepath.Join(dir, "interp.fern"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n" + interpSlotContractHook); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	writeResolveProject(t, dir, map[string]string{"interp_slots.fern": `import "./interp";
import "./drivers/rundriver";
function main():i32 {
 let code=interp.contract_slot_reads();
 if(code!=0){return code;}
 return interp.contract_slot_places(rundriver.read_stdin("interp_slots"));
}
`})
	bin := buildSelfHostBinFor(t, dir, "interp_slots.fern", "interp_slots", e2eharness.TargetX86_64Linux)
	cmd := mvsDriverCommand(t, e2eharness.TargetX86_64Linux, bin)
	cmd.Stdin = strings.NewReader(interpSlotPlacedSource)
	if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("slot contract: %v\n%s", err, out)
	}
}

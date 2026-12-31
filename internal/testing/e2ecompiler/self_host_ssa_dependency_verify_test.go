package e2ecompiler

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	e2eharness "github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostSSADependencyVerificationIRArm64(t *testing.T) {
	testDependencyVerificationIR(t, "arm64-linux")
}
func TestSelfHostSSADependencyVerificationIRX86_64(t *testing.T) {
	testDependencyVerificationIR(t, "x86-64-linux")
}
func TestSelfHostSSADependencyVerificationIRWasm(t *testing.T) {
	testDependencyVerificationIR(t, "wasm32-wasi")
}

func testDependencyVerificationIR(t *testing.T, target string) {
	t.Helper()
	gcc, runner := x86_64Tooling(t)
	var armGCC, armRunner, wasmtime string
	if target == "arm64-linux" {
		armGCC, armRunner = arm64Tooling(t)
	}
	if target == "wasm32-wasi" {
		var err error
		wasmtime, err = exec.LookPath("wasmtime")
		if err != nil {
			t.Skip("wasmtime not on PATH")
		}
	}
	dir := copySelfHostTree(t)
	copySelfHostDriver(t, dir, "ssadeps.fern")
	driver := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	root, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	var source, want, main strings.Builder
	source.WriteString("import \"./ast\";\nimport \"./ir\";\nimport \"./ssa\";\nimport \"./ssalive\";\nimport \"./ssadeps\";\n")
	main.WriteString("function main(): i32 {\n")
	for i, tc := range dependencyVerifyCases() {
		src := dependencyVerifySource(t, tc)
		at := strings.Index(src, "function main()")
		if at < 0 {
			t.Fatal("fixture has no main function")
		}
		source.WriteString(strings.Replace(src[at:], "function main()", fmt.Sprintf("function dependency_case_%d()", i), 1))
		fmt.Fprintf(&main, "if (dependency_case_%d() != 0) { return %d; }\n", i, i+1)
		want.WriteString(tc.want + "\n")
	}
	main.WriteString("if (dominance_reuse_checks() != 0) { return 99; }\nreturn 0;\n}\n")
	source.WriteString(dominanceReuseChecks)
	source.WriteString(main.String())
	entry := filepath.Join(dir, "dependency_fixture.fern")
	if err := os.WriteFile(entry, []byte(source.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := runX86_64Bin(runner, driver, "-target", target, "-emit", "asm", entry, root)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	output, err := cmd.Output()
	if err != nil || len(output) == 0 {
		t.Fatalf("self-host compile: %v\n%s", err, diagnostics.String())
	}
	var run *exec.Cmd
	switch target {
	case "x86-64-linux":
		run = runX86_64Bin(runner, buildBin(t, gcc, dir, "verify", string(output)))
	case "arm64-linux":
		run = runArm64Bin(armRunner, buildBinArm64(t, armGCC, dir, "verify", string(output)))
	case "wasm32-wasi":
		wat := filepath.Join(dir, "verify.wat")
		if err := os.WriteFile(wat, output, 0o644); err != nil {
			t.Fatal(err)
		}
		run = exec.Command(wasmtime, "run", "--env", e2eharness.SelfHostVerify, wat)
	}
	got, err := run.CombinedOutput()
	if err != nil || string(got) != want.String() {
		t.Fatalf("dependency verification: %v\ngot %q\nwant %q", err, got, want.String())
	}
}

type dependencyVerifyCase struct{ name, graph, change, want string }

func dependencyVerifyCases() []dependencyVerifyCase {
	return []dependencyVerifyCase{
		{"nested-projection", "nested-projection", "", ""},
		{"phi-edges", "phi-edges", "", ""},
		{"loop-anchor", "loop-anchor", "", ""},
		{"rebound-value", "rebound-value", "", ""},
		{"wide", "wide", "", ""},
		{"explicit-params-sparse", "params-sparse", `let b = f.blocks[1];
b = ssa.SBlock { ...b, insts: [
  ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ParamIns, result: 0, args: [], imm: 0, str: "", counted: false },
  ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ParamIns, result: 1, args: [], imm: 1, str: "", counted: false },
] };
f = ssa.SFunc { ...f, blocks: f.blocks.with(1, b) };`, ""},
		{"missing-transitive-root", "nested-projection", "deps = deps.with(2, [1]);", "incomplete dependency closure"},
		{"self-dependency", "nested-projection", "deps = deps.with(0, [0]);", "cyclic dependency"},
		{"cycle", "nested-projection", "deps = deps.with(0, [1]);", "cyclic dependency"},
		{"wrong-phi-edge", "phi-edges", "deps = deps.with(2, [3]);", "dependency unavailable at use"},
		{"branch-root-at-join", "phi-edges", "deps = deps.with(5, [1]);", "dependency unavailable at use"},
		{"forward-local-root", "nested-projection", "deps = deps.with(0, [1]); deps = deps.with(1, []); deps = deps.with(2, [1]);", "dependency unavailable at use"},
		{"duplicate-definition", "nested-projection", "let b = f.blocks[0]; b = ssa.SBlock { ...b, insts: b.insts.append(b.insts[0]) }; f = ssa.SFunc { ...f, blocks: f.blocks.with(0, b) };", "duplicate value definition"},
		{"undefined-operand", "nested-projection", "let b = f.blocks[0]; b = ssa.SBlock { ...b, insts: [b.insts[1], b.insts[2]] }; f = ssa.SFunc { ...f, blocks: f.blocks.with(0, b) };", "undefined value"},
		{"phi-after-use", "phi-edges", "let b = f.blocks[3]; let ins = ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ConstIntIns, result: 0 - 1, args: [], imm: 0, str: \"\", counted: false }; b = ssa.SBlock { ...b, insts: [ins, b.insts[0]] }; f = ssa.SFunc { ...f, blocks: f.blocks.with(3, b) };", "invalid phi definition"},
	}
}

func dependencyVerifySource(t *testing.T, tc dependencyVerifyCase) string {
	t.Helper()
	source, _ := lifetimeFixture(t, tc.graph)
	source = strings.Replace(source, "import \"./ssalive\";", "import \"./ssalive\";\nimport \"./ssadeps\";", 1)
	start := strings.Index(source, "let before =")
	if start < 0 {
		t.Fatal("fixture has no execution boundary")
	}
	return source[:start] + tc.change + `
let before = ssa.print_func(f);
let checked = ssadeps.analyze(f, deps);
let facts = ssadeps.check_graph(f);
if (facts.checked) {
  let reused = ssadeps.analyze_checked(f, deps, facts);
  if (reused.ok != checked.ok || reused.why != checked.why) { return 5; }
  if (checked.ok) {
    for bi in 0..f.blocks.len() {
      for v in 0..f.nvals {
        if (ssalive.live_in_has(reused, bi, v) != ssalive.live_in_has(checked, bi, v)) { return 6; }
        if (ssalive.live_out_has(reused, bi, v) != ssalive.live_out_has(checked, bi, v)) { return 7; }
      }
    }
  }
}
let err = checked.why;
if (checked.ok != (err == "")) { return 3; }
if (!checked.ok && (checked.live_in.at.len() != 0 || checked.live_out.at.len() != 0)) { return 4; }
if (ssa.print_func(f) != before) { return 2; }
print(err);
return 0;
}
`
}

func TestSelfHostSSADependencyVerification(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	t.Run("dominator-reuse", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "ssadeps.fern")
		source := "import \"./ast\"; import \"./ir\"; import \"./ssa\"; import \"./ssadeps\";\n" + dominanceReuseChecks + "\nfunction main(): i32 { return dominance_reuse_checks(); }\n"
		if err := os.WriteFile(filepath.Join(dir, "dominator_reuse.fern"), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := buildSelfHostBin(t, gcc, dir, "dominator_reuse.fern", "dominator-reuse")
		if output, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
			t.Fatalf("dominator reuse: %v\n%s", err, output)
		}
	})
	t.Run("dominators", func(t *testing.T) {
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "ssadeps.fern")
		source := "import \"./ast\"; import \"./ir\"; import \"./ssa\";\n" + dominatorChecks + "\nfunction main(): i32 { return dominator_checks(); }\n"
		if err := os.WriteFile(filepath.Join(dir, "dominators.fern"), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := buildSelfHostBin(t, gcc, dir, "dominators.fern", "dominators")
		if output, err := runX86_64Bin(runner, bin).CombinedOutput(); err != nil {
			t.Fatalf("dominators: %v\n%s", err, output)
		}
	})
	for _, tc := range dependencyVerifyCases() {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			copySelfHostDriver(t, dir, "ssadeps.fern")
			source := dependencyVerifySource(t, tc)
			if err := os.WriteFile(filepath.Join(dir, "dependency_fixture.fern"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			bin := buildSelfHostBin(t, gcc, dir, "dependency_fixture.fern", "dependencies")
			argv := append(append([]string{}, runner...), bin)
			cmd := exec.Command(argv[0], argv[1:]...)
			got, err := cmd.CombinedOutput()
			if err != nil || string(got) != tc.want+"\n" {
				t.Fatalf("dependency verification: %v\ngot %s\nwant %s", err, got, tc.want)
			}
		})
	}
}

func TestSelfHostSSADependencyVerificationOff(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	for _, name := range []string{"nested-projection", "params-sparse", "wide"} {
		t.Run(name, func(t *testing.T) {
			source, want := lifetimeFixture(t, name)
			source = strings.Replace(source, "import \"./ssalive\";", "import \"./ssalive\";\nimport \"./ssadeps\";", 1)
			source = strings.Replace(source, "let result = ssalive.compute(f, deps);", "let result = ssadeps.analyze_checked(f, deps, ssadeps.unchecked());", 1)
			dir := t.TempDir()
			copySelfHostDriver(t, dir, "ssadeps.fern")
			if err := os.WriteFile(filepath.Join(dir, "verify_off.fern"), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			bin := buildSelfHostBin(t, gcc, dir, "verify_off.fern", "verify-off")
			cmd := runX86_64Bin(runner, bin)
			cmd.Env = e2eharness.ChildEnv("FERN_IR_VERIFY=0")
			got, err := cmd.CombinedOutput()
			if err != nil || string(got) != want {
				t.Fatalf("verification-off liveness: %v\ngot %s\nwant %s", err, got, want)
			}
		})
	}
	// Checked facts come from an analysis that verifies, so they verify with the switch off.
	t.Run("checked-facts-verify", func(t *testing.T) {
		source, _ := lifetimeFixture(t, "phi-edges")
		source = strings.Replace(source, "import \"./ssalive\";", "import \"./ssalive\";\nimport \"./ssadeps\";", 1)
		source = strings.Replace(source, "let result = ssalive.compute(f, deps);", "deps = deps.with(2, [3]);\nlet result = ssadeps.analyze_checked(f, deps, ssadeps.check_graph(f));", 1)
		dir := t.TempDir()
		copySelfHostDriver(t, dir, "ssadeps.fern")
		if err := os.WriteFile(filepath.Join(dir, "checked_facts.fern"), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		bin := buildSelfHostBin(t, gcc, dir, "checked_facts.fern", "checked-facts")
		cmd := runX86_64Bin(runner, bin)
		cmd.Env = e2eharness.ChildEnv("FERN_IR_VERIFY=0")
		got, _ := cmd.CombinedOutput()
		if string(got) != "dependency unavailable at use\n" || cmd.ProcessState.ExitCode() != 1 {
			t.Fatalf("checked facts with the switch off: exit %d\ngot %q", cmd.ProcessState.ExitCode(), got)
		}
	})
}

// dominatorChecks gives immediate_dominators a loop whose edge back to the
// header enters a block that dominates its source, and an irreducible graph:
// E branches to A and D, A goes to B, D goes to C, and B and C go to each
// other. The edge from C to B comes after B in reverse postorder, and A does
// not dominate B.
const dominatorChecks = `function edge(target: i32): ssa.STerm {
  return ssa.STerm { kind_tag: ssa.BrTerm, cond: -1, target: target, t: -1, f: -1, value: -1, targets: [] };
}

function fork(t: i32, f: i32): ssa.STerm {
  return ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 0, target: -1, t: t, f: f, value: -1, targets: [] };
}

function block(id: i32, preds: i32[], term: ssa.STerm): ssa.SBlock {
  let param = ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ParamIns, result: 0, args: [], imm: 0, str: "", counted: false };
  let insts: ssa.SInst[] = if (id == 0) { [param] } else { [] };
  return ssa.SBlock { id: id, preds: preds, insts: insts, term: term };
}

function idoms(blocks: ssa.SBlock[]): i32[] {
  let f = ssa.SFunc { name: "dominators", nparams: 1, nvals: 1, entry: 0, blocks: blocks, takes_env: false };
  return ssa.immediate_dominators(f, ssa.block_positions(f));
}

function dominator_checks(): i32 {
  let ret = ssa.STerm { kind_tag: ssa.RetTerm, cond: -1, target: -1, t: -1, f: -1, value: 0, targets: [] };
  let looped = idoms([block(0, [], edge(1)), block(1, [0, 2], fork(2, 3)), block(2, [1], edge(1)), block(3, [1], ret)]);
  if (looped[0] != 0 || looped[1] != 0 || looped[2] != 1 || looped[3] != 1) { return 1; }
  let tangled = idoms([
    block(0, [], fork(1, 4)),
    block(1, [0], edge(2)),
    block(2, [1, 3], edge(3)),
    block(3, [2, 4], fork(2, 5)),
    block(4, [0], edge(3)),
    block(5, [3], ret),
  ]);
  if (tangled[0] != 0 || tangled[1] != 0 || tangled[4] != 0 || tangled[5] != 3) { return 2; }
  if (tangled[2] != 0 || tangled[3] != 0) { return 3; }
  return 0;
}
`

const dominanceReuseChecks = `function dominance_reuse_checks(): i32 {
  let ret = ssa.STerm { kind_tag: ssa.RetTerm, cond: -1, target: -1, t: -1, f: -1, value: 0, targets: [] };
  let split = ssa.STerm { kind_tag: ssa.BrIfTerm, cond: 0, target: -1, t: 11, f: 30, value: -1, targets: [] };
  let dead = ssa.STerm { kind_tag: ssa.BrTerm, cond: -1, target: 50, t: -1, f: -1, value: -1, targets: [] };
  let param = ssa.SInst { op: ast.NoOp, ir_kind: ir.NoKind, kind_tag: ssa.ParamIns, result: 0, args: [], imm: 0, str: "", counted: false };
  let blocks: ssa.SBlock[] = [
    ssa.SBlock { id: 30, preds: [7, 11], insts: [], term: ret },
    ssa.SBlock { id: 7, preds: [], insts: [param], term: split },
    ssa.SBlock { id: 11, preds: [7, 11], insts: [], term: split },
    ssa.SBlock { id: 50, preds: [50], insts: [], term: dead },
  ];
  let f = ssa.SFunc { name: "sparse_loop", nparams: 1, nvals: 1, entry: 7, blocks: blocks, takes_env: false };
  let before = ssa.print_func(f);
  let d = ssadeps.dominates_at(f, ssa.block_positions(f));
  let reach = ssadeps.reachable_from_dom(d);
  let dfs = ssadeps.reachable_blocks(f);
  for bi in 0..4 {
    if (reach[bi] != (bi != 3) || reach[bi] != dfs[bi]) { return 1; }
    if (ssadeps.dom_holds(d, bi, 1) != (bi != 3)) { return 2; }
  }
  if (ssadeps.dom_holds(d, 0, 2) || ssadeps.dom_holds(d, 3, 3)) { return 3; }
  if (d.idom[0] != 1 || d.idom[1] != 1 || d.idom[2] != 1 || d.idom[3] != -1) { return 4; }
  let order = ssa.reverse_postorder(f, ssa.block_positions(f));
  if (order.len() != 3 || order[0] != 1 || order[1] != 2 || order[2] != 0) { return 6; }
  if (ssa.print_func(f) != before) { return 5; }
  return 0;
}
`

package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSelfHostTypedHelperReachability(t *testing.T) {
	const src = `import "./ir";
import "./irtables";
import "./valueclass";
import "./physicalbody";
import "./semhelperreach";
import "./typeinfo";

function body(name: string, ops: ir.Op[]): irtables.LowerResult {
  return irtables.LowerResult { ...irtables.empty_result(name), ops: ops, result_kind: valueclass.Unknown };
}

function origins(extra: irtables.LowerResult[], typed: boolean[]): physicalbody.Origin[] {
  let out: physicalbody.Origin[] = [];
  for i in 0..typed.len() {
    let helper: Option[physicalbody.Helper] = None;
    if (typed[i]) {
      helper = Some(physicalbody.Helper { ty: typeinfo.TypeStruct(typeinfo.TypeStruct { name: "Parent", args: [] }), children_only: false });
    }
    out = out.append(physicalbody.Origin { producer: 0, symbol: extra[i].name, helper: helper });
  }
  return out;
}

function check(roots: irtables.LowerResult[], extra: irtables.LowerResult[], typed: boolean[], expected: string): boolean {
  let kept = semhelperreach.select(roots, [], extra, origins(extra, typed));
  let names = "";
  for i in 0..kept.bodies.len() {
    if (kept.bodies[i].name != extra[kept.indices[i]].name) { return false; }
    names = names + kept.bodies[i].name + ";";
  }
  return names == expected;
}

// The live declarations as a text of 1 and 0, then the names of the kept extra bodies.
function reached(decls: irtables.LowerResult[], late: string[], extra: irtables.LowerResult[], typed: boolean[]): string {
  let kept = semhelperreach.select(decls, late, extra, origins(extra, typed));
  let out = "";
  for live in kept.declared {
    out = out + if (live) { "1" } else { "0" };
  }
  for b in kept.bodies {
    out = out + ";" + b.name;
  }
  return out;
}

function late_declarations(): i32 {
  let decls = [body("main", [ir.op_call_direct("__k_get", 2)]), body("__k_get", [ir.op_call_direct("__k_probe", 2)]), body("__k_probe", []), body("__k_put", [ir.op_call_direct("__k_probe", 2)])];
  let late = ["", "__k_get", "__k_probe", "__k_put"];
  if (reached(decls, late, [], []) != "1110") { return 20; }
  if (reached(decls, [], [], []) != "1111") { return 21; }
  if (reached(decls, ["", "", "", ""], [], []) != "1111") { return 22; }
  let wrapper = [body("wrapper", [ir.op_call_direct("__k_put", 3)])];
  if (reached(decls, late, wrapper, [false]) != "1111;wrapper") { return 23; }
  if (reached(decls, late, wrapper, [true]) != "1110") { return 24; }
  let helper = [body("__sem_drop_p", [])];
  let users = decls.with(3, body("__k_put", [ir.op_call_direct("__sem_drop_p", 1)]));
  if (reached(users, late, helper, [true]) != "1110") { return 25; }
  if (reached(users.with(0, body("main", [ir.op_const_func(0, "__k_put")])), late, helper, [true]) != "1001;__sem_drop_p") { return 26; }
  let failed = decls.with(3, irtables.LowerResult { ...decls[3], ok: false, why: "failure control" });
  if (reached(failed, late, [], []) != "1111") { return 27; }
  let cycle = decls.with(2, body("__k_probe", [ir.op_call_direct("__k_put", 3)]));
  if (reached(cycle.with(0, body("main", [])), late, [], []) != "1000") { return 28; }
  if (reached(cycle, late, [], []) != "1111") { return 29; }
  return 0;
}

function main(): i32 {
  let helpers = [body("drop", []), body("release", [ir.op_call_direct("drop", 1)])];
  if (!check([body("main", [])], helpers, [true, true], "")) { return 1; }
  if (!check([body("main", [ir.op_call_direct("release", 1)])], helpers, [true, true], "drop;release;")) { return 2; }
  if (!check([body("main", [ir.op_const_func(0, "release")])], helpers, [true, true], "drop;release;")) { return 3; }
  if (!check([body("main", [ir.op_const_closure("release", 0)])], helpers, [true, true], "drop;release;")) { return 4; }
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:release}")])], helpers, [true, true], "drop;release;")) { return 5; }
  if (!check([body("main", [ir.op_dyn_dispatch(["release", "other"], 0, 1)])], helpers, [true, true], "drop;release;")) { return 6; }
  let cycle = helpers.with(0, body("drop", [ir.op_call_direct("release", 1)]));
  if (!check([], cycle, [true, true], "")) { return 7; }
  if (!check([body("main", [ir.op_call_direct("release", 1)])], cycle, [true, true], "drop;release;")) { return 8; }
  let ordinary = helpers.append(body("wrapper", [ir.op_call_direct("release", 1)]));
  if (!check([], ordinary, [true, true, false], "drop;release;wrapper;")) { return 9; }
  if (!check([], helpers, [], "drop;release;")) { return 10; }
  let failed = helpers.with(1, irtables.LowerResult { ...helpers[1], ok: false, why: "failure control" });
  if (!check([], failed, [true, true], "release;")) { return 11; }
  let superseded = [irtables.LowerResult { ...body("main", [ir.op_call_direct("release", 1)]), superseded: true }];
  if (!check(superseded, helpers, [true, true], "")) { return 12; }
  let mangled = [body("__sem_drop_p", []), body("__sem_release_p", [ir.op_call_direct("__sem_drop_p", 1)])];
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:__sem_release_p}")])], mangled, [true, true], "__sem_drop_p;__sem_release_p;")) { return 13; }
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&str|7061}")])], mangled, [true, true], "")) { return 14; }
  let mixed = [body("__sem_drop_p", []), body("plain", [])];
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:plain}")])], mixed, [true, true], "plain;")) { return 15; }
  let nested = [body("__sem_drop_p", []), body("__sem_drop_pq", []), body("__sem_drop_r", [])];
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:__sem_drop_pq}")])], nested, [true, true, true], "__sem_drop_p;__sem_drop_pq;")) { return 16; }
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:x,&fn:__sem_drop_r")])], nested, [true, true, true], "__sem_drop_r;")) { return 17; }
  let short = [body("q", []), body("__sem_drop_p", [])];
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:aqz}")])], short, [true, true], "q;")) { return 18; }
  if (!check([body("main", [ir.op_const_struct("&arr", 1, "{&fn:a}")])], nested, [true, true, true], "")) { return 19; }
  return late_declarations();
}`
	dir := writeSelfHostAsmProject(t)
	entry := filepath.Join(dir, "helper_reach.fern")
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var run *exec.Cmd
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		run = exec.Command(buildSelfHostBinArm64Darwin(t, dir, "helper_reach.fern", "helper_reach"))
	} else {
		gcc, runner := x86_64Tooling(t)
		run = runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "helper_reach.fern", "helper_reach"))
	}
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("typed helper reachability: %v\n%s", err, out)
	}
}

package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestSelfHostCheckerFallbackHint(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern")
	var driver string
	var runner []string
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		driver = buildSelfHostBinArm64Darwin(t, dir, "fern.fern", "fern")
	} else {
		var gcc string
		gcc, runner = x86_64Tooling(t)
		driver = buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	}
	native := buildLangBinForInterp(t)
	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	const dynPrelude = `trait Greet { function (self: Self) hi(): i32; }
struct Dog {}
impl Greet for Dog { function (self: Self) hi(): i32 { return 7; } }
`
	for _, tc := range []struct {
		name     string
		source   string
		fallback int
	}{
		{"enum", `enum Color { Red, Blue } function main(): i32 { let c: Color = Red; return match (c) { Red => 0, Blue => 1 }; }`, 0},
		{"generic", `function ident[T](v: T): T { return v; } function main(): i32 { return ident(0); }`, 0},
		{"option", `function main(): i32 { let o: Option[i32] = Some(3); return match (o) { Some(n) => n, None => 0 }; }`, 0},
		{"result", `function main(): i32 { let r: Result[i32, string] = Ok(3); return match (r) { Ok(n) => n, Err(_) => 0 }; }`, 0},
		{"option-match-stmt", `function f(o: Option[i32]): i32 { match (o) { Some(n) => { return n; }, None => { return 0; } } } function main(): i32 { return f(Some(3)); }`, 0},
		{"result-match-stmt", `function f(r: Result[i32, string]): i32 { match (r) { Ok(n) => { return n; }, Err(e) => { return e.len(); } } } function main(): i32 { return f(Ok(3)); }`, 0},
		{"generic-enum-match-stmt", `enum Box[T, E] { Full(T), Blank(E) } function f(b: Box[i32, string]): i32 { match (b) { Full(n) => { return n; }, Blank(s) => { return s.len(); } } } function main(): i32 { let b: Box[i32, string] = Full(5); return f(b); }`, 0},
		{"derived-on-generic-struct", `import "core/cmp"; @derive(cmp.Eq, cmp.Hash, cmp.Display) struct Pair[T] { a: T, b: T } function main(): i32 { let p: Pair[i32] = Pair[i32] { a: 1, b: 2 }; if (!p.eq(Pair[i32] { a: 1, b: 2 })) { return 1; } return p.hash() - p.hash() + p.to_string().len() - 18; }`, 0},
		{"derived-on-generic-enum", `import "core/cmp"; @derive(cmp.Eq, cmp.Hash, cmp.Display) enum Tag[T] { One(T), Two(T, T), Empty } function main(): i32 { let a: Tag[i32] = Tag.Two(1, 2); if (!a.eq(Tag.Two(1, 2))) { return 1; } return a.hash() - a.hash() + a.to_string().len() - 9; }`, 0},
		{"json-value-match-stmt", `import "std/json"; function f(v: json.JsonValue): i32 { match (v) { JNull => { return 1; }, JBool(b) => { return 2; }, _ => { return 0; } } } function main(): i32 { return f(JNull); }`, 0},
		{"map-iter-cursor", `import "core/map"; import "core/iter"; function f(m: Map[string, i32]): i32 { let it: iter.ArrayIter[(string, i32)] = m.iter(); let n: i32 = 0; for (__mapkey_it, __mapvalue_it) in it { n = n + __mapkey_it.len() + __mapvalue_it;  } return n; } function main(): i32 { return 0; }`, 0},
		{"option-literal-scrutinee", `function main(): i32 { match (Some(4)) { Some(v) => { return v + 1; }, None => { return 0; } } }`, 0},
		{"option-inferred-local", `function main(): i32 { let o = Some("ab"); match (o) { Some(v) => { return v.len(); }, None => { return 0; } } }`, 0},
		{"dyn-binding", dynPrelude + `function main(): i32 { let d: dyn Greet = Dog {}; return 0; }`, 0},
		{"dyn-method", dynPrelude + `function main(): i32 { let d: dyn Greet = Dog {}; return d.hi(); }`, 0},
		{"map-literal-arms-settle-wide", `import "core/map"; function main(): i32 { let c: boolean = true; let m: Map[string, i64] = if (c) { Map { "a": 1234567890123 } } else { Map { "a": 0 } }; return 0; }`, 0},
		{"map-literal-arms-settle-float", `import "core/map"; function main(): i32 { let c: boolean = true; let m = if (c) { Map { "a": 1 } } else { Map { "a": 2.5 } }; return 0; }`, 0},
		{"generic-struct-callable-field-call", `struct S[T] { f: (T) => T } function main(): i32 { let s = S[i32] { f: (x: i32): i32 => x }; return s.f(3); }`, 0},
		{"iife", `function main(): i32 { return ((x: i32): i32 => { return x * 2; })(4); }`, 0},
		{"iife-in-loop", `function main(): i32 {
    let n: i32 = 0;
    while (n < 3) {
        n = n + ((x: i32): i32 => { return x; })(1);
    }
    return n;
}`, 0},
		{"builtin-struct-field", `function isdir(p: string): boolean {
    let d: boolean = false;
    match (stat(p)) { Ok(st) => { d = st.is_dir; }, Err(e) => { } }
    return d;
}
function main(): i32 { if (isdir(".")) { return 0; } return ((x: i32): i32 => { return x * 2; })(4); }`, 0},
		{"generic-empty-literal-and-fn-value", `function fold[T](n: i32, acc: T, visit: (i32, T) => T): T { return visit(n, acc); }
function add(n: i32, acc: i32[]): i32[] { return acc.append(n); }
function main(): i32 { let t = 0; for u in fold(3, [], add) { t = t + u; } return t; }`, 0},
		{"union-variant-reassign", `struct Circle { r: i32 }
struct Square { s: i32 }
enum Shape { Circle(Circle), Square(Square) }
function main(): i32 { let sh: Shape = Circle(Circle { r: 1 }); sh = Square(Square { s: 2 }); return 0; }`, 0},
		{"written-type-arg-under-try", `struct Item { name: string }
enum E { Bad }
function get[T](x: i32): Result[T, E] { return Err(E.Bad); }
function create(): Result[i32, E] { let item: Item = get[Item](1)?; return Ok(0); }
function main(): i32 { return 0; }`, 0},
		{"written-type-arg-sole-binding", `function pick[T](a: T[]): T { return a[0]; }
function use64(x: i64): i64 { return x; }
function main(): i32 { use64(pick[i64]([])); return 0; }`, 0},
		{"generic-result-bound-by-destination", `trait Ident { function one(): Self; }
struct A { v: i32 }
impl Ident for A { function one(): Self { return A { v: 10 }; } }
function unit[T: Ident](): T { return T.one(); }
function geta(): A { return unit(); }
function main(): i32 { let a: A = unit(); return a.v + geta().v; }`, 0},
		{"value-if-literal-settles-at-float", `function main(): i32 { let x = if (true) { 1 } else { 2.5 }; return 0; }`, 0},
		{"value-if-literal-local-settles", `function main(): i32 { let q = 2; let x = if (true) { q } else { 2.5 }; return 0; }`, 0},
		{"value-if-literal-settles-at-i64", `function main(): i32 { let a: i64 = 5; let x = if (true) { a } else { -1 }; return 0; }`, 0},
		{"value-if-wide-array-arms", `function main(): i32 { let arr: i64[] = if (true) { [1234567890123] } else { [0, 0] }; return 0; }`, 0},
		{"value-match-literal-array-assigns", `function main(): i32 { let k: i32 = 1; let a: i64 = 2; let x = match (k) { 1 => [a], _ => [3] }; return 0; }`, 0},
		{"value-if-block-arm-settles-at-float", `function main(): i32 { let c: boolean = true; let x = if (c) { ({ 1 }) } else { 2.5 }; if (x > 2.0) { return 1; } return 0; }`, 0},
		{"value-if-block-arm-leading-statement", `function main(): i32 { let x = if (true) { ({ let q: i32 = 3; 1 }) } else { 2.5 }; return 0; }`, 0},
		{"value-if-nested-block-arm", `function main(): i32 { let x = if (true) { ({ ({ 1 }) }) } else { 2.5 }; return 0; }`, 0},
		{"value-if-block-arm-after-float", `function main(): i32 { let x = if (true) { 2.5 } else { ({ 1 }) }; return 0; }`, 0},
		{"value-if-block-arm-literal-local", `function main(): i32 { let x = if (true) { ({ let q = 2; q }) } else { 2.5 }; return 0; }`, 0},
		{"value-if-nested-arm-literal-local", `function main(): i32 { let x = if (true) { if (false) { let q = 2; q } else { 2 } } else { 2.5 }; return 0; }`, 0},
		{"value-match-block-arm", `function main(): i32 { let k: i32 = 1; let x = match (k) { 1 => ({ 1 }), _ => 2.5 }; return 0; }`, 0},
		{"value-if-block-arm-return", `function g(c: boolean): f64 { return if (c) { ({ 1 }) } else { 2.5 }; }
function main(): i32 { return 0; }`, 0},
		{"value-block-return", `function g(): f64 { return ({ 1 }); }
function main(): i32 { return 0; }`, 0},
		{"value-if-block-arm-argument", `function take(v: f64): i32 { return 0; }
function main(): i32 { return take(if (true) { ({ 1 }) } else { 2.5 }); }`, 0},
		{"value-if-tuple-elem-settles-at-float", `function main(): i32 { let c: boolean = true; let t = if (c) { (1, 2) } else { (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-tuple-elem-after-float", `function main(): i32 { let c: boolean = true; let t = if (c) { (3.5, 4) } else { (1, 2) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-tuple-typed-sibling-elem", `function main(): i32 { let c: boolean = true; let n: i32 = 4; let t = if (c) { (1, n) } else { (3.5, 4) }; if (t.0 > 0.5 && t.1 == 4) { return 1; } return 0; }`, 0},
		{"value-if-nested-tuple-elem", `function main(): i32 { let c: boolean = true; let t = if (c) { ((1, 2), 3) } else { ((3.5, 4), 5) }; if (t.0.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-match-tuple-elem", `function main(): i32 { let k: i32 = 1; let t = match (k) { 1 => (1, 2), _ => (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-block-tuple-arm", `function main(): i32 { let c: boolean = true; let t = if (c) { ({ (1, 2) }) } else { (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-block-tuple-literal-local", `function main(): i32 { let c: boolean = true; let t = if (c) { ({ let q = 2; (q, 2) }) } else { (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-nested-if-tuple-arm", `function main(): i32 { let c: boolean = true; let t = if (c) { if (false) { (1, 2) } else { (3, 4) } } else { (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-nested-if-tuple-elem", `function main(): i32 { let c: boolean = true; let t = if (c) { (if (false) { 1 } else { 2 }, 3) } else { (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-literal-tuple-widens", `function main(): i32 { let c: boolean = true; let t = if (c) { (1, 2) } else { (3, 4) }; let u: (i64, i32) = t; return 0; }`, 0},
		{"value-if-some-payload-settles-at-float", `function main(): i32 { let c: boolean = true; let o = if (c) { Some(1) } else { Some(2.5) }; match (o) { Some(v) => { if (v > 0.5) { return 1; } }, None => {} } return 0; }`, 0},
		{"value-if-some-payload-after-float", `function main(): i32 { let c: boolean = true; let o = if (c) { Some(2.5) } else { Some(1) }; match (o) { Some(v) => { if (v > 0.5) { return 1; } }, None => {} } return 0; }`, 0},
		{"value-if-some-tuple-payload", `function main(): i32 { let c: boolean = true; let o = if (c) { Some((1, 2)) } else { Some((3.5, 4)) }; match (o) { Some(v) => { if (v.0 > 0.5) { return 1; } }, None => {} } return 0; }`, 0},
		{"value-if-ok-payload-settles-at-float", `function main(): i32 { let c: boolean = true; let r = if (c) { Ok(1) } else { Ok(2.5) }; match (r) { Ok(v) => { if (v > 0.5) { return 1; } }, Err(e) => {} } return 0; }`, 0},
		{"value-if-generic-enum-payload", `enum Bx[T] { Full(T), Empty }
function main(): i32 { let c: boolean = true; let b = if (c) { Full(1) } else { Full(2.5) }; match (b) { Full(v) => { if (v > 0.5) { return 1; } }, Empty => {} } return 0; }`, 0},
		{"value-if-literal-local-arm", `function main(): i32 { let c: boolean = true; let x = 1; let y = if (c) { x } else { 2.5 }; if (y > 0.5) { return 1; } return 0; }`, 0},
		{"value-if-literal-local-tuple-elem", `function main(): i32 { let c: boolean = true; let x = 1; let t = if (c) { (x, 2) } else { (3.5, 4) }; if (t.0 > 0.5) { return 1; } return 0; }`, 0},
		{"generic-impl-operator-result", `import "core/ops";
struct Pair[T] { a: T, b: T }
impl[T] ops.Add for Pair[T] { function (self: Pair[T]) add(o: Pair[T]): Pair[T] { return Pair { a: o.a, b: self.b }; } }
impl[T] ops.Neg for Pair[T] { function (self: Pair[T]) neg(): Pair[T] { return Pair { a: self.b, b: self.a }; } }
function main(): i32 { let p: Pair[i32] = Pair { a: 1, b: 2 }; let q = -(p + p); if (q.a != 2) { return 1; } return 0; }`, 0},
		{"stdlib-generic-impl-operator-result", `import "std/simd" as simd;
function main(): i32 {
  let one: simd.DoubleDouble[f64] = simd.dd_splat(1.0);
  let back = one + one - one;
  if (back.hi != 1.0) { return 1; }
  return 0;
}`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".fern")
			if err := os.WriteFile(path, []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(native, "-check", path).CombinedOutput(); err != nil {
				t.Fatalf("native checker rejected the corpus: %v\n%s", err, out)
			}
			cmd := runX86_64Bin(runner, driver)
			cmd.Args = append(cmd.Args, "-check", path, stdlibRoot)
			out, err := cmd.CombinedOutput()
			wantCode := 0
			if tc.fallback != 0 {
				wantCode = 1
			}
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantCode {
				t.Fatalf("self-host checker: %v, want exit %d\n%s", err, wantCode, out)
			}
			if tc.fallback != 0 {
				want := tc.name + ".fern:" + strconv.Itoa(tc.fallback) + ":"
				if !strings.Contains(string(out), want) || !strings.Contains(string(out), `error: internal: the checker could not type this statement in "main" (`) {
					t.Errorf("diagnostic = %s, want %q", out, want)
				}
			} else if len(out) != 0 {
				t.Errorf("accepted program emitted a diagnostic: %s", out)
			}
		})
	}

	for _, tc := range []struct {
		name   string
		source string
		want   string
	}{
		{"try-option-in-result-fn", `function a(): Result[i32, IoError] {
  let x: Option[i32] = Some(1);
  let n: i32 = x?;
  return Ok(n);
}
function main(): i32 { return 0; }
`, "3:17: error[E042]: `?` on Option requires the surrounding function to return Option, got Result[i32, IoError]"},
		{"try-option-in-generic-fn", `function h[T](o: Option[i32]): T { let v: i32 = o?; return h[T](o); }
function main(): i32 { return 0; }
`, "1:50: error[E042]: `?` on Option requires the surrounding function to return Option, got T"},
		{"map-get-arity", `import "core/map";
function main(): i32 {
  let m: Map[string, i32] = map_new(4);
  let z = m.get();
  return 0;
}
`, `4:16: error[E004]: method "get" takes 1 argument but was given 0`},
		{"string-method-arity", `import "std/string";
function main(): i32 {
  let s: string = "abc";
  if (s.contains()) { return 1; }
  return 0;
}
`, `4:17: error[E004]: method "contains" takes 1 argument but was given 0`},
		{"method-read-as-field", `struct P { a: i32 }
function (p: P) f(): i32 { return 1; }
function main(): i32 {
  let p = P { a: 1 };
  let g = p.f;
  return 0;
}
`, `5:12: error[E043]: struct P has no field or method "f"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".fern")
			if err := os.WriteFile(path, []byte(tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			want := tc.name + ".fern:" + tc.want
			nout, _ := exec.Command(native, "-check", path).CombinedOutput()
			if !strings.Contains(string(nout), want) {
				t.Fatalf("native checker no longer reports %q, so this row pins nothing:\n%s", want, nout)
			}
			cmd := runX86_64Bin(runner, driver)
			cmd.Args = append(cmd.Args, "-check", path, stdlibRoot)
			out, _ := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
				t.Fatalf("self-host checker: want exit 1\n%s", out)
			}
			if !strings.Contains(string(out), want) || strings.Contains(string(out), "internal: ") {
				t.Errorf("diagnostic = %s, want %q and no internal error", out, want)
			}
		})
	}
}

// The hint must type the module that the check typed. On a well-typed module it
// therefore finds no statement and falls back to the module-level message.
func TestSelfHostCheckerHintQualifiesSharedVariants(t *testing.T) {
	interpBin := buildLangBinForInterp(t)
	driver, err := filepath.Abs("../../../compiler/drivers/checker_hint_run.fern")
	if err != nil {
		t.Fatal(err)
	}
	src := `enum A { Shared, OnlyA }
enum B { Shared, OnlyB }
function pick(): A { return Shared; }
function env(x: i32): i32 { return x; }
function main(): i32 { return env(0); }
`
	path := filepath.Join(t.TempDir(), "shared.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(interpBin, "-check", path).CombinedOutput(); err != nil {
		t.Fatalf("native checker rejected the program, so this test pins nothing: %v\n%s", err, out)
	}
	cmd := exec.Command(interpBin, "-interp", driver)
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("hint driver: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "rejected this module without a diagnostic") || strings.Contains(string(out), "could not type this statement") {
		t.Errorf("hint = %s, want the module-level fallback and no statement", out)
	}
}

func TestSelfHostChecksItsOwnSources(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "fern.fern")
	gcc, runner := x86_64Tooling(t)
	driver := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	src, err := filepath.Abs("../../../compiler/fern.fern")
	if err != nil {
		t.Fatal(err)
	}
	stdlib, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatal(err)
	}
	cmd := runX86_64Bin(runner, driver)
	cmd.Args = append(cmd.Args, "-check", src, stdlib)
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("fern-selfhost -check of its own sources: %v\n%s", err, out)
	}
}

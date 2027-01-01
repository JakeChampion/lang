package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func fnLabels(asm string) []string {
	re := regexp.MustCompile(`(?m)^(__fn_[A-Za-z_0-9$]+|__method_[A-Za-z_0-9$]+):`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(asm, -1) {
		out = append(out, m[1])
	}
	return out
}

// calledFns names each function a call or tail jump in the listing reaches,
// without the entry suffix after the dot.
func calledFns(asm string) []string {
	re := regexp.MustCompile(`(?m)^\s+(?:call|jmp)\s+(__fn_[A-Za-z_0-9$]+)`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(asm, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestSelfHostCLIPrunesStdlibImportClosureX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `import "std/string";
function main(): i32 {
    let s: string = "hello world";
    if (s.starts_with("hello")) { return 0; }
    return 1;
}
`
	prog := filepath.Join(dir, "ts_stdlib_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_stdlib_prog.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	asm := string(asmBytes)
	labels := fnLabels(asm)

	for _, dead := range []string{
		"__fn_string__repeat",
		"__fn_string__contains",
		"__fn_string__index_of",
		"__fn_string__last_index_of",
		"__fn_string__ends_with",
		"__fn_string__split",
	} {
		if strings.Contains(asm, "\n"+dead+":") {
			t.Errorf("%s is emitted, but nothing in the program can reach it — the import closure was not pruned", dead)
		}
	}
	for _, called := range calledFns(asm) {
		if !strings.Contains(asm, "\n"+called+":") {
			t.Errorf("%s is NOT emitted, but the program calls it — the prune dropped a reachable function", called)
		}
	}

	const ceiling = 300
	if len(labels) > ceiling {
		t.Errorf("self-host emitted %d functions for a program using one std/string method, ceiling %d — "+
			"a count this high means the transitive import closure survived to codegen", len(labels), ceiling)
	}

	bin := buildBin(t, gcc, dir, "ts_stdlib_prog", asm)
	run := exec.Command(bin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Errorf("pruned program exited %d, want 0", code)
	}
}

func TestSelfHostTreeshakeKeepsDropFinalizerX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `import "core/mem";
import "std/i32";
struct W { n: i32 }
impl mem.Drop for W {
    function (self: Self) drop(): () { print("drop " + self.n.to_string()); }
}
function main(): i32 {
    let a: W = W { n: 7 };
    return a.n - 7;
}
`
	prog := filepath.Join(dir, "ts_drop_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_drop_prog.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	if !strings.Contains(string(asmBytes), "\n__fn_W__drop:") {
		t.Errorf("__fn_W__drop is not emitted: the prune dropped the Drop finalizer, which the drop glue names")
	}
}

// The image has the finalizer of a type only when the release glue calls it.
// `text` makes a Gone, and nothing reaches `text`.
func TestSelfHostImageHasOnlyTheCalledFinalizers(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `import "core/mem";
import "std/builder";
import "std/i32";
struct Gone { n: i32 }
impl mem.Drop for Gone {
    function (self: Self) drop(): () { print("gone"); }
}
struct Inner { n: i32 }
impl mem.Drop for Inner {
    function (self: Self) drop(): () { print("inner " + self.n.to_string()); }
}
struct Outer { n: i32 }
impl mem.Drop for Outer {
    function (self: Self) drop(): () { let i = Inner { n: self.n }; print("outer " + i.n.to_string()); }
}
function text(): string {
    let g = Gone { n: 1 };
    let b = builder.new(8);
    b.push("x");
    return b.take() + g.n.to_string();
}
function main(): i32 {
    let o = Outer { n: 7 };
    return o.n - 7;
}
`
	prog := filepath.Join(dir, "ts_called_finalizers.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_called_finalizers.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	asm := string(asmBytes)
	for _, want := range []string{"__fn_Outer__drop", "__fn_Inner__drop"} {
		if !strings.Contains(asm, "\n"+want+":") {
			t.Errorf("the image does not have %s, and the release glue calls it", want)
		}
	}
	for _, label := range []string{"__fn_Gone__drop", "__fn_builder__Builder__drop", "__fern_buf_free"} {
		if strings.Contains(asm, "\n"+label+":") {
			t.Errorf("the image has %s, and no function calls it", label)
		}
	}
}

func TestSelfHostTreeshakeKeepsMapKeyMethodsX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `import "core/map";
import "core/cmp";

@derive(cmp.Eq, cmp.Hash)
struct Sku { code: i32 }

@derive(cmp.Eq, cmp.Hash)
enum Tag { A(i32), B }

struct Hand { code: i32 }
impl cmp.Eq for Hand { function (self: Self) eq(o: Self): bool { return self.code == o.code; } }
impl cmp.Hash for Hand { function (self: Self) hash(): i32 { return self.code; } }

enum Mode { On(i32), Off }
impl cmp.Eq for Mode { function (self: Self) eq(o: Self): bool { return true; } }
impl cmp.Hash for Mode { function (self: Self) hash(): i32 { return 0; } }

function main(): i32 {
    let m: Map[Sku, i32] = map_new(8);
    m = m.insert(Sku { code: 5 }, 7);
    let t: Map[Tag, i32] = map_new(8);
    t = t.insert(A(1), 2);
    let h: Map[Hand, i32] = map_new(8);
    h = h.insert(Hand { code: 3 }, 4);
    let o: Map[Mode, i32] = map_new(8);
    o = o.insert(On(1), 6);
    return m.get_or(Sku { code: 5 }, 0) - 7 + t.get_or(A(1), 0) - 2 + h.get_or(Hand { code: 3 }, 0) - 4 + o.get_or(Off, 0) - 6;
}
`
	prog := filepath.Join(dir, "ts_derive_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_derive_prog.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	asm := string(asmBytes)
	// Each `hash` is inline in the operations of its map.
	for _, ty := range []string{"Sku", "Tag", "Hand", "Mode"} {
		sym := "__fn_" + ty + "__eq"
		if !strings.Contains(asm, "\n"+sym+":") {
			t.Errorf("%s is not emitted: the prune dropped a map-key method the map lowering calls", sym)
		}
	}

	callRe := regexp.MustCompile(`(?m)^[ \t]+call[ \t]+(__fn_[A-Za-z_0-9$]+|__method_[A-Za-z_0-9$]+)(?:\.[ru])?[ \t]*$`)
	defined := map[string]bool{}
	for _, l := range fnLabels(asm) {
		defined[l] = true
	}
	var missing []string
	seen := map[string]bool{}
	for _, m := range callRe.FindAllStringSubmatch(asm, -1) {
		if !defined[m[1]] && !seen[m[1]] {
			seen[m[1]] = true
			missing = append(missing, m[1])
		}
	}
	if len(missing) != 0 {
		t.Errorf("the artifact calls %d function(s) it does not define: %s — the prune dropped something reachable",
			len(missing), strings.Join(missing, ", "))
	}
	run := exec.Command(buildBin(t, gcc, dir, "ts_derive_prog", asm))
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Errorf("the program exited %d, want 0", code)
	}
}

func TestSelfHostTreeshakeQualifiesArithmeticRootsX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `import "core/ops";

struct V { n: i32 }
impl ops.Add for V { @noinline function (self: Self) add(o: Self): Self { return V { n: self.n + o.n }; } }
impl ops.Neg for V { @noinline function (self: Self) neg(): V { return V { n: 0 - self.n }; } }

function main(): i32 {
    let a: V = V { n: 3 };
    let b: V = V { n: 4 };
    let c: V = a + b;
    let d: V = -c;
    return d.n + 7;
}
`
	prog := filepath.Join(dir, "ts_arith_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_arith_prog.s")
	compile := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib)
	compile.Env = append(os.Environ(), "FERN_NO_SEM_REACH=1")
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	asm := string(asmBytes)

	for _, live := range []string{"__fn_V__add", "__fn_V__neg", "__fn_i32__add"} {
		if !strings.Contains(asm, "\n"+live+":") {
			t.Errorf("%s is NOT emitted, but the program reaches it — the qualified root dropped a live impl", live)
		}
	}
	for _, dead := range []string{
		"__fn_bigint__BigInt__add",
		"__fn_i64__add",
		"__fn_u32__add",
		"__fn_u64__add",
		"__fn_f32__add",
		"__fn_f64__add",
	} {
		if strings.Contains(asm, "\n"+dead+":") {
			t.Errorf("%s is emitted, but nothing in the program adds that type — the root was not qualified", dead)
		}
	}

	bin := buildBin(t, gcc, dir, "ts_arith_prog", asm)
	run := exec.Command(bin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Errorf("operator-overload program exited %d, want 0", code)
	}
}

func TestSelfHostTreeshakeKeepsDisplayToStringX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `import "core/cmp";
import "std/i32";
import "std/i64";

struct Q { a: i32 }
@noinline function (q: Q) to_string(): string { return "Q!"; }
impl cmp.Display for Q {}

function main(): i32 {
    let q: Q = Q { a: 7 };
    write(q);
    return 0;
}
`
	prog := filepath.Join(dir, "ts_display_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_display_prog.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	asm := string(asmBytes)

	if !strings.Contains(asm, "\n__fn_Q__to_string:") {
		t.Errorf("__fn_Q__to_string is not emitted: the prune dropped the method the display lowering calls")
	}
	for _, dead := range []string{
		"__fn_i32__to_string",
		"__fn_i64__to_string",
		"__fn_bool__to_string",
		"__fn_bigint__BigInt__to_string",
	} {
		if strings.Contains(asm, "\n"+dead+":") {
			t.Errorf("%s is emitted, but nothing in the program displays that type — the display root was not qualified", dead)
		}
	}

	bin := buildBin(t, gcc, dir, "ts_display_prog", asm)
	run := exec.Command(bin)
	out, err := run.Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := string(out); got != "Q!" {
		t.Errorf("program printed %q, want %q — the display rewrite reached the wrong method", got, "Q!")
	}
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Errorf("display program exited %d, want 0", code)
	}
}

func TestSelfHostTreeshakeFieldReadKeepsNoMethodX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	const src = `struct Bounds { probe: i32 }
struct Dialer { tries: i32 }
function (d: Dialer) probe(): i32 {
    return d.tries + 41;
}
struct Pinger { n: i32 }
@noinline
function (p: Pinger) ping(): i32 {
    return p.n * 2;
}
function main(): i32 {
    let b: Bounds = Bounds { probe: 3 };
    let p: Pinger = Pinger { n: b.probe };
    return p.ping();
}
`
	prog := filepath.Join(dir, "ts_field_read.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_field_read.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	labels := strings.Join(fnLabels(string(asmBytes)), " ")
	if strings.Contains(labels, "probe") {
		t.Errorf("Dialer.probe is emitted, but the program only reads the field `probe`:\n%s", labels)
	}
	if !strings.Contains(labels, "ping") {
		t.Errorf("Pinger.ping is NOT emitted, but main calls it:\n%s", labels)
	}
	bin := buildBin(t, gcc, dir, "ts_field_read", string(asmBytes))
	run := exec.Command(bin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 6 {
		t.Errorf("program exited %d, want 6", code)
	}
}

func TestSelfHostTreeshakeKeepsMapDropForSignatureEnumX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}
	const src = `import "core/map";
enum E { A, B(Map[i32, i32]) }
function main(): i32 {
    function g(e: E): i32 { return 1; }
    return 3;
}
`
	prog := filepath.Join(dir, "ts_map_enum_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_map_enum_prog.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asm, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	bin := buildBin(t, gcc, dir, "ts_map_enum_prog", string(asm))
	run := exec.Command(bin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 3 {
		t.Errorf("program exited %d, want 3", code)
	}
}

func TestSelfHostTreeshakeKeepsMapRuntimeOnlyForLiveMapsX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}
	cases := []struct {
		name, src string
		maps      bool
	}{
		{"cli-without-maps", `import "std/cli";
function main(): i32 { if (cli.dim("a").len() == 0) { return 1; } return 0; }
`, false},
		{"unused-map-struct", `import "core/map";
struct S { m: Map[string, string] }
function main(): i32 { return 0; }
`, false},
		{"live-map-struct", `import "core/map";
struct Opts { m: Map[string, i32] }
function main(): i32 { let o: Opts = Opts { m: map_new(4) }; let p: Opts = Opts { m: o.m.insert("a", 1) }; return p.m.len() - 1; }
`, true},
		{"signature-only", `import "core/map";
struct S { m: Map[string, string] }
function main(): i32 {
    function g(s: S): i32 { return 1; }
    return 0;
}
`, false},
		{"self-only", `import "core/map";
struct S { m: Map[i32, i32] }
trait T { function (self: Self) get(): i32; }
impl T for S { function (self: Self) get(): i32 { return 1; } }
struct U { n: i32 }
impl T for U { function (self: Self) get(): i32 { return self.n; } }
function f(o: dyn T): i32 { return o.get(); }
function main(): i32 { return f(U { n: 0 }); }
`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prog := filepath.Join(dir, "ts_map_"+c.name+".fern")
			if err := os.WriteFile(prog, []byte(c.src), 0o644); err != nil {
				t.Fatalf("write program: %v", err)
			}
			asmPath := filepath.Join(dir, "ts_map_"+c.name+".s")
			if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
				t.Fatalf("self-host compile failed: %v\n%s", err, out)
			}
			asmBytes, err := os.ReadFile(asmPath)
			if err != nil {
				t.Fatalf("read asm: %v", err)
			}
			asm := string(asmBytes)
			if got := strings.Contains(asm, "\n__fn_map_new_impl:"); got != c.maps {
				t.Errorf("map runtime emitted = %v, want %v", got, c.maps)
			}
			bin := buildBin(t, gcc, dir, "ts_map_"+c.name, asm)
			run := exec.Command(bin)
			_ = run.Run()
			if code := run.ProcessState.ExitCode(); code != 0 {
				t.Errorf("program exited %d, want 0", code)
			}
		})
	}
}

// The lowering selects the kernel of each map operation after the tree shake.
// The image has the kernels that a call names and no other kernel.
func TestSelfHostImageHasOnlyTheCalledMapKernels(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const source = `import "core/map";

function main(): i32 {
  let m: Map[i32, i32] = Map {};
  for i in 0..100 {
    m = m.insert(i, i * 2);
  }
  let total = 0;
  for i in 0..100 {
    total += m.get_or(i, 0);
  }
  if (total != 9900) {
    return 1;
  }
  return 0;
}
`
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ target, open, shut string }{
		{"x86-64-linux", "\n__fn_", ":\n"},
		{"arm64-linux", "\n__fn_", ":\n"},
		{"wasm32-wasi", "(func $", " "},
	} {
		t.Run(c.target, func(t *testing.T) {
			listing, err := os.ReadFile(cli.emit(t, src, c.target))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"map_new_impl", "__map_get_or_impl"} {
				if !strings.Contains(string(listing), c.open+name+c.shut) {
					t.Errorf("the image has no %s, which the program calls", name)
				}
			}
			for _, name := range []string{
				"__map_get_impl", "__map_get_ref_impl", "__map_has_impl", "__map_delete_impl", "__map_delete_keyed_impl",
				"__map_put_keyed", "__map_get_or_keyed_impl", "__map_bool_column", "__map_box_column", "__map_string_column",
				"__map_cell_f64_column", "__map_get_cell_f64_keyed_impl", "__map_drop_strcols_impl", "__map_drop_keyed_impl",
			} {
				if strings.Contains(string(listing), c.open+name+c.shut) {
					t.Errorf("the image keeps %s, which no call names", name)
				}
			}
			if out, code := cli.exitOfFile(t, src, c.target, nil); code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, out)
			}
		})
	}
}

// The lowering selects the release glue after the tree shake. The image has the
// finalizer of a type that the program makes a value of. It does not have the
// finalizer of another type, nor a function that only that finalizer calls.
func TestSelfHostImageHasNoFunctionOfAnUncalledFinalizer(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const source = `import "core/mem";

struct Made { n: Cell[i32] }

struct Held { n: Cell[i32] }

struct Idle { n: i32 }

impl mem.Drop for Made {
  @noinline
  function (self: Self) drop(): () {
    made_gone(self.n);
  }
}

impl mem.Drop for Held {
  @noinline
  function (self: Self) drop(): () {
    made_gone(self.n);
  }
}

impl mem.Drop for Idle {
  @noinline
  function (self: Self) drop(): () {
    idle_gone(self.n);
  }
}

@noinline
function made_gone(n: Cell[i32]): () {
  n.set(n.get() + 1);
}

@noinline
function idle_gone(n: i32): () {
  print("idle");
  idle_gone_again(n);
}

@noinline
function idle_gone_again(n: i32): () {
  if n > 0 {
    idle_gone(n - 1);
  }
}

function idle(n: i32): Idle {
  Idle { n: n }
}

@noinline
function work(n: Cell[i32]): i32 {
  let one = Made { n: n };
  let many: Held[] = [Held { n: n }, Held { n: n }];
  one.n.get() + many.len()
}

function main(): i32 {
  let n = cell_new(0);
  if work(n) != 2 {
    return 1;
  }
  return n.get() - 3;
}
`
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ target, open, dot, shut string }{
		{"x86-64-linux", "\n__fn_", "__", ":\n"},
		{"arm64-linux", "\n__fn_", "__", ":\n"},
		{"wasm32-wasi", "(func $", ".", " "},
	} {
		t.Run(c.target, func(t *testing.T) {
			listing, err := os.ReadFile(cli.emit(t, src, c.target))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"Made" + c.dot + "drop", "Held" + c.dot + "drop", "made_gone"} {
				if !strings.Contains(string(listing), c.open+name+c.shut) {
					t.Errorf("the image has no %s, which the release of a value calls", name)
				}
			}
			for _, name := range []string{"Idle" + c.dot + "drop", "idle_gone", "idle_gone_again"} {
				if strings.Contains(string(listing), c.open+name+c.shut) {
					t.Errorf("the image keeps %s, and the program makes no Idle", name)
				}
			}
			if out, code := cli.exitOfFile(t, src, c.target, nil); code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, out)
			}
		})
	}
}

func TestSelfHostTreeshakeArrayMethodKeepsNoMapRuntimeX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("file-loading CLI test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")
	stdlib, err := filepath.Abs(filepath.Join("..", "..", "stdlib"))
	if err != nil {
		t.Fatalf("stdlib path: %v", err)
	}

	// core/map declares Map.filter, so an array filter must not keep it.
	const src = `import "core/map";
import "std/array";

function words(): string[] {
    return ["a", "b"];
}

function main(): i32 {
    let xs: i32[] = [1, 2, 3];
    let ys = xs.filter((x: i32): bool => x > 1);
    if (words().join("-") != "a-b") { return 2; }
    return ys.len() - 2;
}
`
	prog := filepath.Join(dir, "ts_array_filter_prog.fern")
	if err := os.WriteFile(prog, []byte(src), 0o644); err != nil {
		t.Fatalf("write program: %v", err)
	}
	asmPath := filepath.Join(dir, "ts_array_filter_prog.s")
	if out, err := exec.Command(driverBin, "-target", "x86-64-linux", "-emit", "asm", "-o", asmPath, prog, stdlib).CombinedOutput(); err != nil {
		t.Fatalf("self-host compile failed: %v\n%s", err, out)
	}
	asmBytes, err := os.ReadFile(asmPath)
	if err != nil {
		t.Fatalf("read asm: %v", err)
	}
	asm := string(asmBytes)
	for _, dead := range []string{"__fn_map_new_impl", "__fn___map_insert_impl", "__fn___map_drop_impl"} {
		if strings.Contains(asm, "\n"+dead+":") {
			t.Errorf("%s is emitted, but the program uses no map: an array method kept the map runtime", dead)
		}
	}
	for _, called := range calledFns(asm) {
		if !strings.Contains(asm, "\n"+called+":") {
			t.Errorf("%s is NOT emitted, but the program calls it: the prune dropped an array method", called)
		}
	}

	bin := buildBin(t, gcc, dir, "ts_array_filter_prog", asm)
	run := exec.Command(bin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Errorf("pruned program exited %d, want 0", code)
	}
}

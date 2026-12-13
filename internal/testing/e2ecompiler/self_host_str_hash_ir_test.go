package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	e2eharness "github.com/jakechampion/lang/internal/testing/e2eharness"
)

const strHashIRProg = `function word(s: string, at: i32, n: i32): i64 {
    let w: i64 = 0i64;
    let k: i32 = n - 1;
    while (k >= 0) {
        w = w << 8i64 | s[at + k] as i64;
        k = k - 1;
    }
    return w;
}
function ref(s: string, seed: i32): i32 {
    let n: i32 = s.len();
    let h: i64 = -3750763034362895579i64 ^ seed as i64 ^ n as i64;
    let i: i32 = 0;
    while (i + 8 <= n) {
        h = (h ^ word(s, i, 8)) * 1099511628211i64;
        i = i + 8;
    }
    if (i < n) {
        if (n >= 8) {
            h = (h ^ word(s, n - 8, 8)) * 1099511628211i64;
        } else {
            h = (h ^ word(s, 0, n)) * 1099511628211i64;
        }
    }
    h = h ^ (h as u64 >> 33u64) as i64;
    h = h * -49064778989728563i64;
    h = h ^ (h as u64 >> 33u64) as i64;
    h = h * -4265267296055464877i64;
    h = h ^ (h as u64 >> 33u64) as i64;
    let lo: i64 = h & 4294967295i64;
    if (lo >= 2147483648i64) {
        return (lo - 4294967296i64) as i32;
    }
    return lo as i32;
}
function main(): i32 {
    let n: i32 = 0;
    let s: string = "";
    while (n <= 40) {
        if (__str_hash(s, 0) != ref(s, 0)) { return 1; }
        if (__str_hash(s, 1) != ref(s, 1)) { return 2; }
        if (__str_hash(s, 0 - 1) != ref(s, 0 - 1)) { return 3; }
        if (__str_hash(s, 208357) != ref(s, 208357)) { return 4; }
        s = s + unsafe { string_from_bytes_unchecked([((n * 37 + 11) % 128) as u8]) };
        n = n + 1;
    }
    let high: string = "";
    let k: i32 = 0;
    while (k < 300) { high = high + unsafe { string_from_bytes_unchecked([255 as u8, 128 as u8]) }; k = k + 1; }
    if (__str_hash(high, 4660) != ref(high, 4660)) { return 5; }
    let bytes: string = unsafe { string_from_bytes_unchecked([200 as u8, 201 as u8, 202 as u8, 203 as u8, 204 as u8, 205 as u8, 206 as u8, 207 as u8, 208 as u8, 209 as u8, 210 as u8, 211 as u8, 212 as u8, 213 as u8, 214 as u8, 215 as u8, 216 as u8, 217 as u8, 218 as u8, 219 as u8, 220 as u8, 221 as u8, 222 as u8, 223 as u8, 224 as u8, 225 as u8, 226 as u8, 227 as u8, 228 as u8, 229 as u8, 230 as u8, 231 as u8, 232 as u8, 233 as u8, 234 as u8, 235 as u8, 236 as u8, 237 as u8, 238 as u8, 239 as u8, 240 as u8, 241 as u8, 242 as u8, 243 as u8, 244 as u8, 245 as u8, 246 as u8, 247 as u8, 248 as u8, 249 as u8, 250 as u8, 251 as u8, 252 as u8, 253 as u8, 254 as u8, 255 as u8]) };
    if (__str_hash("", 0) != 0 - 1164367578) { return 10; }
    if (__str_hash("a", 0) != 690280484) { return 11; }
    if (__str_hash("abcdefgh", 0) != 0 - 810889936) { return 12; }
    if (__str_hash("abcdefghi", 0) != 0 - 989501627) { return 13; }
    if (__str_hash("hello, world", 7) != 0 - 517647510) { return 14; }
    if (__str_hash("hello, world", 0 - 1) != 1691401939) { return 15; }
    if (__str_hash("__fn_ssa_lift__lift_impl", 208357) != 1848727984) { return 16; }
    if (__str_hash(bytes, 0 - 123456) != 0 - 730865203) { return 17; }
    let seeds: i32[] = [0, 1, 0 - 1, 208357, 0 - 123456];
    for seed in seeds {
        if (__str_hash("hello, world", seed) != ref("hello, world", seed)) { return 18; }
        if (__str_hash(bytes, seed) != ref(bytes, seed)) { return 19; }
    }
    return 42;
}
`

func runStrHashIR(t *testing.T, target string) int {
	t.Helper()
	var runner, runPrefix, extra []string
	var driverBin, linkGcc string
	if target == "arm64-linux" {
		var qemu string
		_, runner, driverBin = buildModloadArm64DriverX86(t)
		linkGcc, qemu = arm64Tooling(t)
		if qemu != "" {
			runPrefix = []string{qemu}
		}
		extra = []string{"-target", "arm64-linux"}
	} else {
		linkGcc, runner, driverBin = buildModloadDriverX86(t)
		runPrefix = runner
	}

	progAsm, progDir := compileSourceModload(t, runner, driverBin, strHashIRProg, extra...)
	if len(progAsm) == 0 {
		t.Fatal("self-host emitter produced 0 bytes")
	}
	progBin := buildBin(t, linkGcc, progDir, "str_hash_ir", progAsm)

	args := append(append([]string{}, runPrefix...), progBin)
	cmd := exec.Command(args[0], args[1:]...)
	_, _ = cmd.CombinedOutput()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatal("program did not exit normally")
	}
	return cmd.ProcessState.ExitCode()
}

func TestSelfHostStrHashIRX86_64(t *testing.T) {
	if got := runStrHashIR(t, "x86-64-linux"); got != 42 {
		t.Errorf("__str_hash self-host x86-64 = %d, want 42 (see strHashIRProg for what each code means)", got)
	}
}

func TestSelfHostStrHashIRArm64(t *testing.T) {
	if got := runStrHashIR(t, "arm64-linux"); got != 42 {
		t.Errorf("__str_hash self-host arm64 = %d, want 42 (see strHashIRProg for what each code means)", got)
	}
}

func TestSelfHostStrHashIRWasm(t *testing.T) {
	if _, err := exec.LookPath("wasmtime"); err != nil {
		t.Skip("wasmtime not on PATH; skipping self-host str_hash wasm IR e2e")
	}
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_ir_run.fern", "driver")

	var cmd *exec.Cmd
	if len(runner) == 0 {
		cmd = exec.Command(driverBin)
	} else {
		cmd = exec.Command(runner[0], append(append([]string{}, runner[1:]...), driverBin)...)
	}
	cmd.Stdin = strings.NewReader(strHashIRProg)
	wat, err := cmd.Output()
	if err != nil || len(wat) == 0 {
		t.Fatalf("wasm IR driver failed: %v", err)
	}
	if !bytes.Contains(wat, []byte("$__fern_str_hash")) {
		t.Fatal("emitted wat has no $__fern_str_hash helper — the op did not lower")
	}
	watFile := filepath.Join(dir, "str_hash.wat")
	if err := os.WriteFile(watFile, wat, 0o644); err != nil {
		t.Fatal(err)
	}
	run := exec.Command("wasmtime", "run", watFile)
	_, _ = run.CombinedOutput()
	if run.ProcessState == nil || !run.ProcessState.Exited() {
		t.Fatal("wasmtime did not exit normally")
	}
	if got := run.ProcessState.ExitCode(); got != 42 {
		t.Errorf("__str_hash self-host wasm = %d, want 42 (see strHashIRProg for what each code means)", got)
	}
}

const strHashBesideMapProg = `import "core/map";
function main(): i32 {
    let m: Map[string, i32] = map_new(8);
    m = m.insert("alpha", 1);
    m = m.insert("beta", 2);
    if (m.get_or("beta", 0) != 2) { return 1; }
    if (__str_hash("abcdefgh", 0) != 0 - 810889936) { return 2; }
    return 42;
}
`

func TestSelfHostStrHashBesideStringMapWasm(t *testing.T) {
	core := e2eharness.CompileSelfHostSource(t, e2eharness.TargetWasm32Wasi, strHashBesideMapProg, nil)
	cmd := e2eharness.RunWasmCore(t, core)
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("wasmtime did not exit normally:\n%s", out)
	}
	if got := cmd.ProcessState.ExitCode(); got != 42 {
		t.Errorf("exit %d, want 42\n%s", got, out)
	}
}

// A constant seed is folded into the start value of the hash, so the kernel
// reads no seed register. A seed that is not constant still goes through a
// register.
func TestSelfHostStrHashFoldsConstantSeed(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "hashseed.fern")
	prog := `@noinline function zero(s: string): i32 { return __str_hash(s, 0); }
@noinline function seven(s: string): i32 { return __str_hash(s, 7); }
@noinline function seeded(s: string, seed: i32): i32 { return __str_hash(s, seed); }
function main(): i32 {
    if (zero("hello") != seeded("hello", 0)) { return 1; }
    if (seven("hello, world") != seeded("hello, world", 7)) { return 2; }
    if (seven("hello, world") != 0 - 517647510) { return 3; }
    if (zero("") != 0 - 1164367578) { return 4; }
    if (zero("abcdefghi") != 0 - 989501627) { return 5; }
    if (seeded("hello, world", 0 - 1) != 1691401939) { return 6; }
    return 42;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	const basis int64 = -3750763034362895579
	shapes := map[string]struct {
		start        func(seed int64) string
		seedRegister string
	}{
		"x86-64-linux": {func(seed int64) string {
			return "movabsq $" + strconv.FormatInt(basis^seed, 10) + ", %rdx\n    xorq %r8, %rdx\n"
		}, "movslq %ecx, %rcx\n"},
		"arm64-linux": {func(seed int64) string {
			return "eor x2, x2, x3\n"
		}, "sxtw x1, w1\n"},
	}
	for _, tg := range h.targets {
		shape, ok := shapes[tg.target]
		if !ok {
			continue
		}
		asmPath := filepath.Join(dir, "hashseed-"+tg.target+".s")
		h.compileWith(t, tg, src, asmPath, "-backend", "ssa", "-emit", "asm")
		asm, err := os.ReadFile(asmPath)
		if err != nil {
			t.Fatal(err)
		}
		for name, seed := range map[string]int64{"__fn_zero": 0, "__fn_seven": 7} {
			fn := functionListing(string(asm), name)
			if fn == "" {
				t.Fatalf("%s: no %s in the listing:\n%s", tg.target, name, asm)
			}
			if strings.Contains(fn, shape.seedRegister) {
				t.Errorf("%s: %s reads its constant seed from a register:\n%s", tg.target, name, fn)
			}
			if !strings.Contains(fn, shape.start(seed)) {
				t.Errorf("%s: %s does not start the hash from the folded seed %d:\n%s", tg.target, name, seed, fn)
			}
		}
		fn := functionListing(string(asm), "__fn_seeded")
		if !strings.Contains(fn, shape.seedRegister) {
			t.Errorf("%s: seeded does not read its seed from a register:\n%s", tg.target, fn)
		}
		bin := filepath.Join(dir, "hashseed-"+tg.target)
		h.compileWith(t, tg, src, bin, "-backend", "ssa")
		if _, code := h.runProduced(t, tg, bin); code != 42 {
			t.Errorf("%s: exit = %d, want 42 (see the program for what each code means)", tg.target, code)
		}
	}
}

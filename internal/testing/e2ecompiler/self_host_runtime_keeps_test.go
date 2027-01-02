package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/testing/ssatext"
)

const runtimeKeepsProg = `import "core/map";

@noinline function pair(own xs: u64[], a: u64, b: u64): u64[] {
  xs.append(a).append(b)
}

@noinline function sevens(n: i32): i32[] {
  let a = __alloc_i32(n);
  for i in 0..n {
    a = a.with(i, 7);
  }
  a
}

function main(): i32 {
  let m: Map[string, i32] = Map { };
  for i in 0..100 {
    m = m.insert(f"k{i}", i);
  }
  let words: u64[] = [];
  for i in 0..10 {
    words = pair(words, i as u64, 1u64);
  }
  m.len() + words.len() + sevens(5).len()
}
`

var (
	runtimeKeepsName = regexp.MustCompile(`"(__fern_\w+)"`)
	// An entry of a routine has a suffix, and a box routine can have a size.
	runtimeEntry = regexp.MustCompile(`^(?:__fn_)?(__fern_(?:rec_box|\w+?))(?:_\d+)?(?:\.\w+)?$`)
	// The caller registers in the numbers of the allocator.
	runtimeKeepsRegs = []string{"rax", "rsi", "rdi", "r8", "r9", "r10", "rcx", "rdx", "r11"}
)

// runtimeKeepsRows gives the registers in each row of compiler/rtkeeps.fern.
func runtimeKeepsRows(t *testing.T) map[string][]string {
	t.Helper()
	gcc, runner := x86_64Tooling(t)
	dir := copySelfHostTree(t)
	table, err := os.ReadFile(filepath.Join(dir, "rtkeeps.fern"))
	if err != nil {
		t.Fatal(err)
	}
	var probe strings.Builder
	probe.WriteString(`import "./rtkeeps"; import "./ssa"; import "std/i32";
function row(name: string): () {
  let m = rtkeeps.kept(name);
  print(name + " " + (m & 511).to_string() + " " + (m & ssa.KERNEL_FLOATS).to_string());
}
function main(): i32 {
`)
	for _, m := range runtimeKeepsName.FindAllStringSubmatch(string(table), -1) {
		fmt.Fprintf(&probe, "  row(%q);\n", m[1])
	}
	probe.WriteString("  0\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "keeps_probe.fern"), []byte(probe.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(runner, buildSelfHostBin(t, gcc, dir, "keeps_probe.fern", "keeps_probe")).Output()
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		var name string
		var mask, floats int
		if _, err := fmt.Sscan(line, &name, &mask, &floats); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		for i, r := range runtimeKeepsRegs {
			if mask>>i&1 != 0 {
				rows[name] = append(rows[name], r)
			}
		}
		// The emitter keeps xmm0 to xmm2 as scratch registers.
		for i := 3; floats != 0 && i < 16; i++ {
			rows[name] = append(rows[name], fmt.Sprintf("xmm%d", i))
		}
	}
	if len(rows) < 30 {
		t.Fatalf("read %d rows, want 30 or more:\n%s", len(rows), out)
	}
	return rows
}

// Each entry of a runtime routine keeps the registers that its row in
// compiler/rtkeeps.fern names, so a caller can hold a value there.
func TestSelfHostRuntimeRoutinesKeepTheirRegisters(t *testing.T) {
	rows := runtimeKeepsRows(t)
	cli := buildSelfHostCLI(t)
	small := filepath.Join(t.TempDir(), "small.fern")
	if err := os.WriteFile(small, []byte(runtimeKeepsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	both := []string{e2eharness.RepoPath("coreutils/sort.fern"), small}
	for target, sources := range map[string][]string{"x86-64-linux": both, "x86-64-android": both, "x86-64-kernel": {small}} {
		t.Run(target, func(t *testing.T) {
			seen := map[string]bool{}
			for _, src := range sources {
				asm := filepath.Join(t.TempDir(), "out.s")
				args := []string{"-emit", "asm"}
				if target == "x86-64-kernel" {
					args = append(args, "-ram", kernelX86RAM)
				}
				if msg, err := cli.compileCmd(target, asm, src, args...).CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, msg)
				}
				text, err := os.ReadFile(asm)
				if err != nil {
					t.Fatal(err)
				}
				routine := func(label string) string {
					if m := runtimeEntry.FindStringSubmatch(label); m != nil && rows[m[1]] != nil {
						return m[1]
					}
					return ""
				}
				kept, err := ssatext.Kept(string(text), ssatext.X86, func(label string) bool { return routine(label) != "" })
				if err != nil {
					t.Fatal(err)
				}
				for label, regs := range kept {
					seen[routine(label)] = true
					for _, r := range rows[routine(label)] {
						if !slices.Contains(regs, r) {
							t.Errorf("%s: %s changes %s", filepath.Base(src), label, r)
						}
					}
				}
			}
			if target == "x86-64-kernel" {
				return
			}
			for name := range rows {
				if !seen[name] {
					t.Errorf("no program has the routine %s", name)
				}
			}
		})
	}
}

// The check of the text sees a routine that changes a register in which a
// caller holds a value.
func TestSelfHostSSATextFindsAChangedRegisterInTheRuntime(t *testing.T) {
	cli := buildSelfHostCLI(t)
	path := emitWithNotes(t, cli, "x86-64-linux", e2eharness.RepoPath("coreutils/sort.fern"))
	ssatext.Require(t, path, ssatext.X86)
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"__fern_arr_box", "__fern_rec_box_4", "__fn___fern_str_concat.r", "__fn___fern_str_eq.r"} {
		label := "\n" + entry + ":\n"
		if strings.Count(string(text), label) != 1 {
			t.Errorf("the text has no %s", entry)
			continue
		}
		r, err := ssatext.Check(strings.Replace(string(text), label, label+"    xorl %r10d, %r10d\n", 1), ssatext.X86)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Faults) == 0 {
			t.Errorf("%s changes r10, and no caller has a fault", entry)
		}
	}
}

const liveAcrossRuntimeCallProg = `
@noinline function sums(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64): i64 {
  a * 3i64 + b * 5i64 + c * 7i64 + d * 11i64 + e * 13i64 + f * 17i64
}
@noinline function boxed(a: i64, b: i64, c: i64, d: i64, e: i64, f: i64): (i64[], i64) {
  let t = [a, b];
  (t, a * 3i64 + b * 5i64 + c * 7i64 + d * 11i64 + e * 13i64 + f * 17i64)
}
@noinline function joined(a: i64, b: i64, c: i64, d: i64, e: i64, s: string): (string, i64) {
  let t = s + "!";
  (t, a * 3i64 + b * 5i64 + c * 7i64 + d * 11i64 + e * 13i64 + s.len() as i64 * 17i64)
}
function main(): i32 {
  let bad = 0;
  for i in 0..300 {
    let n = i as i64;
    let want = sums(n, n + 1i64, n + 2i64, n + 3i64, n + 4i64, 6i64);
    let (t, x) = boxed(n, n + 1i64, n + 2i64, n + 3i64, n + 4i64, 6i64);
    let (u, y) = joined(n, n + 1i64, n + 2i64, n + 3i64, n + 4i64, "abcdef");
    if x != want || y != want || t[1] != n + 1i64 || u != "abcdef!" {
      bad += 1;
    }
  }
  bad
}
`

// A call of the allocator changes three caller registers that the body needs,
// so six values live across it need no frame slot.
func TestSelfHostValuesStayInRegistersAcrossARuntimeCall(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "live.fern")
	if err := os.WriteFile(src, []byte(liveAcrossRuntimeCallProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	if body := tailCallBody(t, string(asm), "boxed"); strings.Contains(body, "(%rbp)") || !strings.Contains(body, "call __fern_arr_box") {
		t.Errorf("boxed has a frame slot, or no call of __fern_arr_box:\n%s", body)
	}
	for _, env := range [][]string{nil, {"FERN_LEAKCHECK=1"}, {"FERN_SANITIZE=1"}, {"FERN_SIZE=1"}} {
		if stderr, code := cli.exitOf(t, liveAcrossRuntimeCallProg, "x86-64-linux", env...); code != 0 {
			t.Errorf("%v: exit %d, want 0\n%s", env, code, stderr)
		}
	}
}

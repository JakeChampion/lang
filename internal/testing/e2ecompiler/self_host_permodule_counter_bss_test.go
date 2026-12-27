package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const perModuleCounterLibSrc = `@noinline pub function probe(): i32 {
    let xs: i32[] = [];
    let i: i32 = 1;
    while (i <= 3) { xs = xs.append(i); i = i + 1; }
    let mark: i64 = __heap_bump_bytes();
    if (mark <= (0 as i64)) { return 1; }
    if (xs.len() != 3) { return 2; }
    if (__arr_push_shared_bytes() != (0 as i64)) { return 3; }
    return 42 + __arr_push_shared_count();
}
`

const perModuleCounterMainSrc = `import "./counters";
function main(): i32 { return counters.probe(); }
`

func writePerModuleCounterProject(t *testing.T) string {
	t.Helper()
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "counters.fern"), []byte(perModuleCounterLibSrc), 0o644); err != nil {
		t.Fatalf("write counters.fern: %v", err)
	}
	entry := filepath.Join(proj, "main.fern")
	if err := os.WriteFile(entry, []byte(perModuleCounterMainSrc), 0o644); err != nil {
		t.Fatalf("write main.fern: %v", err)
	}
	return entry
}

func perModuleUnits(t *testing.T, runner []string, driverBin, entry string, targetArgs []string, minModules int, wantRefs []string) []string {
	t.Helper()
	drive := func(args ...string) string {
		t.Helper()
		full := append(append([]string{entry}, targetArgs...), args...)
		out, err := runX86_64Bin(runner, driverBin, full...).Output()
		if err != nil {
			t.Fatalf("driver %v: %v", args, err)
		}
		return string(out)
	}

	countOut := drive("-per-module-count")
	n, err := strconv.Atoi(strings.TrimSpace(countOut))
	if err != nil || n < minModules {
		t.Fatalf("-per-module-count = %q (n=%d err=%v), want >= %d", countOut, n, err, minModules)
	}

	var needArgs []string
	for _, ln := range strings.Split(drive("-per-module-needs"), "\n") {
		if s := strings.TrimSpace(ln); s != "" {
			needArgs = append(needArgs, "-extra-need", s)
		}
	}

	dir := filepath.Dir(entry)
	var objs []string
	sawLibRef := map[string]bool{}
	for i := 0; i < n; i++ {
		unit := drive(append([]string{"-per-module-emit", strconv.Itoa(i)}, needArgs...)...)
		if len(unit) == 0 {
			t.Fatalf("module %d emitted 0 bytes", i)
		}
		if !strings.Contains(unit, "_start:") {
			for _, sym := range wantRefs {
				if strings.Contains(unit, sym) {
					sawLibRef[sym] = true
				}
			}
		}
		p := filepath.Join(dir, "cu"+strconv.Itoa(i)+".s")
		if err := os.WriteFile(p, []byte(unit), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		objs = append(objs, p)
	}
	for _, sym := range wantRefs {
		if !sawLibRef[sym] {
			t.Fatalf("no library unit referenced %s — the test no longer drives the cross-unit shape for it", sym)
		}
	}
	return objs
}

var perModuleCounterRefs = []string{"__fern_heap_ptr", "__fern_arr_push_shared", "__fern_arr_push_copied"}

// The words that a worker process uses are in the unit that calls spawn.
var perModuleWorkerRefs = []string{"__fern_fork_mark", "__fern_freelist", "__fern_large_freelist", "__fern_image_lo", "__fern_image_hi", "__fern_rawmap", "__fern_reclaimed_used"}

const perModuleWorkerLibSrc = `import "std/worker";

@noinline pub function answer(): i32 {
    let parts: i32[] = [20, 21];
    let w = worker.spawn((): i32 => parts[0] + parts[1]);
    return w.join() + 1;
}
`

const perModuleWorkerMainSrc = `import "./jobs";
function main(): i32 { return jobs.answer(); }
`

func writePerModuleWorkerProject(t *testing.T) string {
	t.Helper()
	proj := t.TempDir()
	copyStdlibTree(t, proj)
	entry := filepath.Join(proj, "main.fern")
	for name, src := range map[string]string{"jobs.fern": perModuleWorkerLibSrc, "main.fern": perModuleWorkerMainSrc} {
		if err := os.WriteFile(filepath.Join(proj, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return entry
}

func linkPerModuleUnits(t *testing.T, gcc, entry string, objs []string) string {
	t.Helper()
	bin := filepath.Join(filepath.Dir(entry), "prog")
	linkArgs := append([]string{"-static", "-nostdlib", "-no-pie"}, append(objs, "-o", bin)...)
	if out, err := exec.Command(gcc, linkArgs...).CombinedOutput(); err != nil {
		t.Fatalf("per-module link failed (a word of the runtime data is not .globl): %v\n%s", err, out)
	}
	return bin
}

func wantExit42(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Errorf("the program exited %d, want 42\n%s", code, out)
	}
}

func TestSelfHostPerModuleRuntimeDataLinkX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostModloadProject(t)
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_modload_run.fern", "counterbss")
	t.Run("counters", func(t *testing.T) {
		entry := writePerModuleCounterProject(t)
		objs := perModuleUnits(t, runner, driverBin, entry, nil, 2, perModuleCounterRefs)
		wantExit42(t, runX86_64Bin(runner, linkPerModuleUnits(t, gcc, entry, objs)))
	})
	t.Run("worker", func(t *testing.T) {
		entry := writePerModuleWorkerProject(t)
		objs := perModuleUnits(t, runner, driverBin, entry, nil, 3, perModuleWorkerRefs)
		wantExit42(t, runX86_64Bin(runner, linkPerModuleUnits(t, gcc, entry, objs)))
	})
}

func TestSelfHostPerModuleRuntimeDataLinkArm64(t *testing.T) {
	armgcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := writeSelfHostModloadProject(t)
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_modload_run.fern", "counterbssarm64")
	target := []string{"-target", "arm64-linux"}
	t.Run("counters", func(t *testing.T) {
		entry := writePerModuleCounterProject(t)
		objs := perModuleUnits(t, x86runner, driverBin, entry, target, 2, perModuleCounterRefs)
		wantExit42(t, runArm64Bin(qemu, linkPerModuleUnits(t, armgcc, entry, objs)))
	})
	t.Run("worker", func(t *testing.T) {
		entry := writePerModuleWorkerProject(t)
		objs := perModuleUnits(t, x86runner, driverBin, entry, target, 3, perModuleWorkerRefs)
		wantExit42(t, runArm64Bin(qemu, linkPerModuleUnits(t, armgcc, entry, objs)))
	})
}

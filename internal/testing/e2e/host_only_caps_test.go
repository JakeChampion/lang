package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

func TestRingAndKTLSTargetCapabilities(t *testing.T) {
	for _, c := range []struct {
		builtin, capability, src string
		androidAllowed           bool
	}{
		{"ring_new", "uring", `function main(): i32 { if (ring_new(8) < 0 as i64) { return 1; } return 0; }`, false},
		{"tcp_ktls", "ktls", `function main(): i32 { let b: u8[] = []; unsafe { return tcp_ktls(__socket_from_fd(3), 1, 0, b); } }`, true},
	} {
		prog, err := parser.Parse(c.src)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		// Only the standard library can call these builtins (E097).
		prog.Funcs[0].SourceModule = "stdlib://std/example"
		if _, err := checker.Check(prog); err != nil {
			t.Fatalf("check: %v", err)
		}
		for _, target := range []string{"arm64-darwin", "wasm32-wasi", "wasm32-wasi-http"} {
			vs := platforms.Enforce(prog, target)
			if len(vs) == 0 || vs[0].Builtin != c.builtin || vs[0].Capability != c.capability {
				t.Errorf("%s: violations %v, want %s refused on the %s capability", target, vs, c.builtin, c.capability)
			}
		}
		for _, target := range []string{"x86-64-linux", "arm64-linux"} {
			if vs := platforms.Enforce(prog, target); len(vs) != 0 {
				t.Errorf("%s refused %s: %v", target, c.builtin, vs)
			}
		}
		for _, target := range []string{"arm64-android", "x86-64-android"} {
			vs := platforms.Enforce(prog, target)
			if c.androidAllowed {
				if len(vs) != 0 {
					t.Errorf("%s refused %s: %v", target, c.builtin, vs)
				}
			} else if len(vs) != 1 || vs[0].Builtin != c.builtin || vs[0].Capability != c.capability {
				t.Errorf("%s: violations %v, want %s refused on the %s capability", target, vs, c.builtin, c.capability)
			}
		}
	}
}

func TestPollablesRefusedOffWasi(t *testing.T) {
	for _, c := range []struct{ builtin, capability, src string }{
		{"wasm_timer_pollable", "pollable", `function main(): i32 { return wasm_timer_pollable(5i64); }`},
		{"wasm_pollable_drop", "pollable", `function main(): i32 { return wasm_pollable_drop(3); }`},
		{"wasm_block", "pollable", `function main(): i32 { return wasm_block(3); }`},
		{"wasm_poll", "pollable", `function main(): i32 { let p: i32[] = [3]; return wasm_poll(p); }`},
	} {
		prog, err := parser.Parse(c.src)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-android", "x86-64-android", "arm64-darwin", "arm64-freestanding", "x86-64-freestanding"} {
			vs := platforms.Enforce(prog, target)
			if len(vs) == 0 || vs[0].Builtin != c.builtin || vs[0].Capability != c.capability {
				t.Errorf("%s: violations %v, want %s refused on the %s capability", target, vs, c.builtin, c.capability)
			}
		}
		for _, target := range []string{"wasm32-wasi", "wasm32-wasi-http"} {
			if vs := platforms.Enforce(prog, target); len(vs) != 0 {
				t.Errorf("%s refused %s: %v", target, c.builtin, vs)
			}
		}
	}
}

func TestNameLookupOnlyOnWasiCli(t *testing.T) {
	prog, err := parser.Parse(`function main(): i32 { let out = __alloc_u8(17); let name: u8[] = [108u8]; return wasm_name_lookup(name, out); }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// Only the standard library can call this builtin (E097).
	prog.Funcs[0].SourceModule = "stdlib://std/example"
	if _, err := checker.Check(prog); err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-android", "x86-64-android", "arm64-darwin", "arm64-freestanding", "x86-64-freestanding", "wasm32-wasi-http"} {
		vs := platforms.Enforce(prog, target)
		if len(vs) == 0 || vs[0].Builtin != "wasm_name_lookup" || vs[0].Capability != "namelookup" {
			t.Errorf("%s: violations %v, want wasm_name_lookup refused on the namelookup capability", target, vs)
		}
	}
	if vs := platforms.Enforce(prog, "wasm32-wasi"); len(vs) != 0 {
		t.Errorf("wasm32-wasi refused wasm_name_lookup: %v", vs)
	}
}

func TestPollableWrappersBuildEverywhere(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "prog.fern")
	prog := `import "std/async";
import "std/clock";
function main(): i32 {
    match (async.wait_any([0, 1], Some(clock.instant()))) {
        Cancelled => {
            return 1;
        },
        _ => {}
    }
    return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	host := map[string]string{"linux/amd64": "x86-64-linux", "linux/arm64": "arm64-linux", "darwin/arm64": "arm64-darwin"}[runtime.GOOS+"/"+runtime.GOARCH]
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-android", "x86-64-android", "arm64-darwin", "wasm32-wasi"} {
		out := filepath.Join(dir, "prog-"+target)
		if o, err := exec.Command(bin, "-target", target, "-o", out, src).CombinedOutput(); err != nil {
			t.Errorf("%s: build failed: %v\n%s", target, err, o)
			continue
		}
		if target == host {
			if o, err := exec.Command(out).CombinedOutput(); err != nil {
				t.Errorf("%s: a wait with no task answered Cancelled: %v\n%s", target, err, o)
			}
		}
	}
}

func TestLinuxOnlyWrappersBuildEverywhere(t *testing.T) {
	bin := buildFernCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "prog.fern")
	prog := `import "std/async";
import "std/tls/ktls";
function three(): Socket {
    unsafe { return __socket_from_fd(3); }
}
function main(): i32 {
    let d: async.RealDriver = async.real_driver_io_uring();
    match (ktls.read_now(three())) {
        ktls.ReadFailed(_) => {},
        _ => { return 2; }
    }
    if (d.io_uring()) {
        return 1;
    }
    return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-android", "x86-64-android", "arm64-darwin", "wasm32-wasi"} {
		out := filepath.Join(dir, "prog-"+target)
		if o, err := exec.Command(bin, "-target", target, "-o", out, src).CombinedOutput(); err != nil {
			t.Errorf("%s: build failed: %v\n%s", target, err, o)
		}
	}
}

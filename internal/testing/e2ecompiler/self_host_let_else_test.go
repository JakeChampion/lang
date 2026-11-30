package e2ecompiler

import (
	"os/exec"
	"testing"
)

var letElseCases = []struct {
	name string
	src  string
	exit int
}{
	{"matched", "enum Shape { Circle(i32), Empty } function main(): i32 { let s: Shape = Circle(42); let Circle(r) = s else { return 0; }; return r; }", 42},
	{"else-path", "enum Shape { Circle(i32), Empty } function main(): i32 { let s: Shape = Empty; let Circle(r) = s else { return 7; }; return r; }", 7},
	{"named-fields-matched", "enum Shape { Rect { w: i32, h: i32 }, Empty } function main(): i32 { let s: Shape = Rect { w: 6, h: 7 }; let Rect { w, h: tall } = s else { return 0; }; return w * tall; }", 42},
	{"named-fields-else-path", "enum Shape { Rect { w: i32, h: i32 }, Empty } function main(): i32 { let s: Shape = Empty; let Rect { w, .. } = s else { return 7; }; return w; }", 7},
	{"opt-some", "import \"core/map\"; function main(): i32 { let m: Map[string,i32] = map_new(4); m = m.insert(\"k\", 42); let Some(v) = m.get(\"k\") else { return 1; }; return v; }", 42},
	{"opt-none", "import \"core/map\"; function main(): i32 { let m: Map[string,i32] = map_new(4); m = m.insert(\"k\", 42); let Some(v) = m.get(\"absent\") else { return 9; }; return v; }", 9},
	{"rest-multi", "import \"core/map\"; function main(): i32 { let m: Map[string,i32] = map_new(4); m = m.insert(\"k\", 40); let Some(v) = m.get(\"k\") else { return 1; }; let w: i32 = v + 2; return w; }", 42},
}

func TestSelfHostLetElseX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	l := newStdlibLoader(t)
	dir := t.TempDir()

	for _, tc := range letElseCases {
		t.Run(tc.name, func(t *testing.T) {
			asm := []byte(l.emit(t, tc.src))
			if len(asm) == 0 {
				t.Fatal("self-host compiler emitted 0 bytes")
			}
			progBin := buildBin(t, gcc, dir, tc.name, string(asm))
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(progBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], progBin)...)
			}
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != tc.exit {
				t.Errorf("%s exited %d, want %d", tc.name, code, tc.exit)
			}
		})
	}
}

func TestSelfHostLetElseArm64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range letElseCases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.src
			for _, target := range []string{"arm64-linux"} {
				if stderr, code := cli.exitOf(t, src, target); code != tc.exit {
					t.Errorf("%s on %s exited %d, want %d\n%s", tc.name, target, code, tc.exit, stderr)
				}
			}
		})
	}
}

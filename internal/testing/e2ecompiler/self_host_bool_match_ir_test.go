package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var boolMatchIRCases = []struct {
	name     string
	src      string
	expected int
	runtime  string
}{
	{"bool-match-computed",
		`struct Point { x: i32, y: i32 } function classify(n: i32): i32 { match (n > 5) { true => { return 1; }, false => { return 0; }, _ => { return 9; } } return 9; } function main(): i32 { let t: Point = Point { x: 1, y: 1 }; let pad: i32 = t.x - t.y; return classify(8) * 10 + classify(2) + pad; }`,
		10,
		`struct Point { x: i32, y: i32 } function classify(n: i32): i32 { match (n > 5) { true => { return 1; }, false => { return 0; }, _ => { return 9; } } return 9; } @noinline function probe(n: i32): i32 { let t: Point = Point { x: n, y: n }; let pad: i32 = t.x - t.y; return classify(n + 5) * 10 + classify(n - 1) + pad; } function main(): i32 { return probe(args().len()); }`},
	{"bool-match-param",
		`struct Point { x: i32, y: i32 } function pick(b: bool): i32 { match (b) { true => { return 7; }, false => { return 3; }, _ => { return 9; } } return 9; } function main(): i32 { let t: Point = Point { x: 2, y: 2 }; let pad: i32 = t.x - t.y; return pick(true) + pick(false) + pad; }`,
		10,
		`struct Point { x: i32, y: i32 } function pick(b: bool): i32 { match (b) { true => { return 7; }, false => { return 3; }, _ => { return 9; } } return 9; } @noinline function probe(n: i32): i32 { let t: Point = Point { x: n, y: n }; let pad: i32 = t.x - t.y; return pick(n > 0) + pick(n < 0) + pad; } function main(): i32 { return probe(args().len()); }`},
	{"bool-match-false-first",
		`struct Point { x: i32, y: i32 } function h(b: bool): i32 { match (b) { false => { return 4; }, true => { return 8; }, _ => { return 0; } } return 0; } function main(): i32 { let t: Point = Point { x: 1, y: 1 }; let pad: i32 = t.x - t.y; return h(false) + h(true) + pad; }`,
		12,
		`struct Point { x: i32, y: i32 } function h(b: bool): i32 { match (b) { false => { return 4; }, true => { return 8; }, _ => { return 0; } } return 0; } @noinline function probe(n: i32): i32 { let t: Point = Point { x: n, y: n }; let pad: i32 = t.x - t.y; return h(n < 0) + h(n > 0) + pad; } function main(): i32 { return probe(args().len()); }`},
	{"bool-match-guard",
		`struct Point { x: i32, y: i32 } function g(n: i32): i32 { match (n > 0) { true when n > 10 => { return 2; }, true => { return 1; }, false => { return 0; }, _ => { return 9; } } return 9; } function main(): i32 { let t: Point = Point { x: 3, y: 3 }; let pad: i32 = t.x - t.y; return g(20) * 100 + g(5) * 10 + g(0) + pad; }`,
		210,
		`struct Point { x: i32, y: i32 } function g(n: i32): i32 { match (n > 0) { true when n > 10 => { return 2; }, true => { return 1; }, false => { return 0; }, _ => { return 9; } } return 9; } @noinline function probe(n: i32): i32 { let t: Point = Point { x: n, y: n }; let pad: i32 = t.x - t.y; return g(n + 17) * 100 + g(n + 2) * 10 + g(n - 3) + pad; } function main(): i32 { return probe(args().len()); }`},
}

func TestSelfHostBoolMatchIRX86_64(t *testing.T) {
	boxedProbes(t)
	heapBoxes(t)
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	src, err := os.ReadFile("../../../compiler/drivers/asm_run.fern")
	if err != nil {
		t.Fatalf("read asm_run.fern: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drivers/asm_run.fern"), src, 0o644); err != nil {
		t.Fatalf("write asm_run.fern: %v", err)
	}
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")

	for _, tc := range boolMatchIRCases {
		for _, variant := range []struct {
			name string
			src  string
			heap bool
		}{{"static", tc.src, false}, {"runtime", tc.runtime, true}} {
			t.Run(tc.name+"/"+variant.name, func(t *testing.T) {
				asm := runCapture(t, gcc, runner, driverBin, []byte(variant.src))
				if len(asm) == 0 {
					t.Fatal("self-host compiler emitted 0 bytes")
				}
				if variant.heap {
					body := selfHostFnBody(t, asm, "probe")
					for _, call := range []string{"call __fern_rec_box", "call __fn___fern_box_dec"} {
						if !strings.Contains(body, call) {
							t.Errorf("probe missing %s:\n%s", call, body)
						}
					}
				} else if strings.Contains(selfHostFnBody(t, asm, "main"), "call __fern_rec_box") || strings.Contains(selfHostFnBody(t, asm, "main"), "call __fn___fern_box_dec") {
					t.Errorf("constant Point must allocate and reclaim no heap storage:\n%s", asm)
				}
				progBin := buildBin(t, gcc, dir, tc.name, string(asm))
				var cmd *exec.Cmd
				if len(runner) == 0 {
					cmd = exec.Command(progBin, "a", "b")
				} else {
					cmd = exec.Command(runner[0], append(runner[1:], progBin, "a", "b")...)
				}
				_ = cmd.Run()
				if code := cmd.ProcessState.ExitCode(); code != tc.expected {
					t.Errorf("%s exited %d, want %d", tc.name, code, tc.expected)
				}
			})
		}
	}
}

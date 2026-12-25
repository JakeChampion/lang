package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A lambda in a generic function captures a value whose type has the type
// parameter in an Option or a Result. Such a function gets its instances
// after the closure lift, so the lift must take the lambda of the generic
// function.
var genericUnionCaptureCases = []struct {
	name string
	src  string
}{
	{"option_value_called", `import "std/option";
function keep[T](n: i32, zero: Option[T]): Option[T] {
    let f = (m: i32): Option[T] => zero;
    return f(n);
}
function main(): i32 { return keep(40, Some(42)).unwrap_or(0); }`},
	{"option_value_read", `import "std/option";
function count[T](n: i32, zero: Option[T]): i32 {
    let f = (m: i32): i32 => if (zero.is_some()) { m } else { 0 };
    return f(n);
}
function main(): i32 { return count(42, Some("x")); }`},
	{"option_value_passed", `import "std/option";
function run[T](n: i32, work: (i32) => T): T { return work(n); }
function keep[T](n: i32, zero: Option[T]): Option[T] {
    return run(n, (m: i32): Option[T] => zero);
}
function main(): i32 { return keep(40, Some(42)).unwrap_or(0); }`},
	{"function_gives_option", `import "std/option";
function run[T](n: i32, work: (i32) => Option[T]): Option[T] { return work(n); }
function next[T](n: i32, work: (i32) => Option[T]): Option[T] {
    return run(n, (m: i32): Option[T] => work(m + 1));
}
function main(): i32 { return next(40, (n: i32): Option[i32] => Some(n + 1)).unwrap_or(0); }`},
	{"function_gives_result", `import "std/result";
function half(n: i32): Result[i32, string] {
    if (n % 2 != 0) { return Err("odd"); }
    return Ok(n / 2);
}
function run[T](n: i32, work: (i32) => Result[T, string]): Result[T, string] { return work(n); }
function twice[T](n: i32, work: (i32) => Result[T, string]): Result[T, string] {
    return run(n, (m: i32): Result[T, string] => work(half(m)?));
}
function main(): i32 {
    let odd = twice(6, (n: i32): Result[i32, string] => half(n)).is_err();
    let r = twice(8, (n: i32): Result[i32, string] => half(n));
    return r.unwrap_or(0) + (if (odd) { 40 } else { 0 });
}`},
}

func TestSelfHostGenericUnionCaptureIR_X86_64(t *testing.T) {
	dir, mmc, stdlibRoot, gcc, runner, interpBin := annotateF64ProjDir(t)

	for _, tc := range genericUnionCaptureCases {
		t.Run(tc.name, func(t *testing.T) {
			want := interpExit(t, interpBin, tc.src)
			if want != 42 {
				t.Fatalf("the oracle exited %d, want 42", want)
			}
			mainPath := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(mainPath, []byte(tc.src), 0o644); err != nil {
				t.Fatalf("write main.fern: %v", err)
			}
			route, derr := runX86_64Bin(runner, mmc, mainPath, stdlibRoot, "-decide").Output()
			if derr != nil {
				t.Fatalf("route decide: %v", derr)
			}
			if got := strings.TrimSpace(string(route)); got != "ir" {
				t.Fatalf("%s routed %q, want \"ir\"", tc.name, got)
			}
			asm, cerr := runX86_64Bin(runner, mmc, mainPath, stdlibRoot).Output()
			if cerr != nil || len(asm) == 0 {
				t.Fatalf("loader compile: %v, %d bytes", cerr, len(asm))
			}
			cmd := runX86_64Bin(runner, buildBin(t, gcc, dir, "genunioncap_"+tc.name, string(asm)))
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != want {
				t.Errorf("%s exited %d, want %d", tc.name, code, want)
			}
		})
	}
}

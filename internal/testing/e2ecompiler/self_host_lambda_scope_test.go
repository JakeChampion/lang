package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A lambda shares the bindings of the scope around it. Each function reads a
// name that the lambda binds again, a name of the scope around it, or a name
// that a block of that scope binds again after the lambda.
const lambdaScopeSrc = `function shadow(x: i32): i32 {
    let y = x + 1;
    let f = (x: i32): i32 => x * 10 + y;
    return f(2) + x;
}

function nested(a: i32): i32 {
    let b = a + 1;
    let f = (c: i32): i32 => {
        let d = c + b;
        let g = (b: i32): i32 => {
            let a = b + d;
            return a + c;
        };
        return g(d) + a;
    };
    return f(3) + b;
}

function later(n: i32): i32 {
    let v = n;
    let f = (k: i32): i32 => k + v;
    if (n > 0) {
        let v = f(v) * 2;
        let g = (k: i32): i32 => k + v;
        return g(1) + f(1);
    }
    return f(0);
}

function looped(xs: i32[]): i32 {
    let total = 0;
    for x in xs {
        let f = (total: i32): i32 => total + x;
        total = f(total);
    }
    return total;
}

function typed(xs: i32[]): i64 {
    let big = 3000000000;
    let small = 7;
    let f = (small: i64): i64 => small + big;
    let h = (x: i32): i32 => x + small;
    return f(1i64) + (h(xs[0]) + h(xs[1])) as i64;
}

function wide(n: i64): i64 {
    return n * 1000000000;
}

// Each body has a literal local, at a different place in each frame.
function literals(k: i32): i64 {
    let pad = k + 1;
    let a = if (k > 0) { 5 } else { 6 };
    let f = (p: i32, q: i32): i64 => {
        let r = p + q;
        let b = if (r > 0) { 7 } else { 8 };
        let g = (c: i32): i64 => {
            let d = if (c > 0) { 3 } else { 4 };
            return wide(a) + wide(b) + wide(d) + (c + r) as i64;
        };
        return g(q) + wide(b);
    };
    return f(pad, 2) + wide(a);
}

function main(): i32 {
    let got = shadow(4) + nested(5) * 3 + later(6) * 5 + looped([1, 2, 3]) * 7 + (typed([1, 2]) % 97i64) as i32 + (literals(1) % 89i64) as i32;
    return got % 251;
}
`

func TestSelfHostLambdaSharesTheScopeAroundIt(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "scope.fern")
	if err := os.WriteFile(src, []byte(lambdaScopeSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	oracle := exec.Command(h.native, "-interp", src)
	out, _ := oracle.CombinedOutput()
	if oracle.ProcessState == nil || !oracle.ProcessState.Exited() {
		t.Fatalf("the interpreter did not exit normally: %v\n%s", oracle.ProcessState, out)
	}
	want := oracle.ProcessState.ExitCode()
	if want == 1 || want == 2 {
		t.Fatalf("the interpreter refused the program:\n%s", out)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, "scope-"+tg.target)
		h.compileWith(t, tg, src, bin)
		if _, got := h.runProduced(t, tg, bin); got != want {
			t.Errorf("%s: exit %d, the interpreter's is %d", tg.target, got, want)
		}
	}
}

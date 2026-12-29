package e2ecompiler

import (
	"bytes"
	"os/exec"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const localLambdaHandle = `
struct Handle { fd: i32 }
function (own h: Handle) close(): i32 { return h.fd; }
function keep(own h: Handle): i32 { return h.close(); }
`

const localLambdaOwnedSource = `
struct Doc { name: string, parts: i32[] }
function (own d: Doc) total(): i32 {
 let n = d.name.len();
 for p in d.parts { n += p; }
 return n;
}
function keep(own d: Doc): i32 { return d.total(); }
function named(text: string): string { return text + "!"; }
function shadowed(d: Doc, inner: boolean): i32 {
 let count = d.parts.len();
 let make = (): Doc => Doc { name: named("ab"), parts: [count] };
 if (inner) {
  let make = (): Doc => Doc { name: named("abcd"), parts: [] };
  return keep(make());
 }
 return keep(make());
}
function main(): i32 {
 let base = 3;
 let make = (): Doc => Doc { name: named("ab"), parts: [1, 2] };
 if (keep(make()) != 6) { return 1; }
 let scaled = (n: i32): Doc => Doc { name: named(""), parts: [n * base, n] };
 if (keep(scaled(4)) != 17) { return 2; }
 let wrap = (own d: Doc): Doc => Doc { name: named("abc"), parts: [d.total()] };
 if (keep(wrap(Doc { name: named("x"), parts: [5] })) != 11) { return 3; }
 if (base > 0) {
  let inner = (): Doc => Doc { name: named("a"), parts: [base] };
  if (keep(inner()) != 5) { return 4; }
 }
 let lent = Doc { name: named("abcde"), parts: [1, 2, 3] };
 if (shadowed(lent, true) != 5 || shadowed(lent, false) != 6) { return 5; }
 if (keep(lent) != 12) { return 6; }
 return 0;
}
`

const localLambdaCaptureSource = localLambdaHandle + `
function bad(h: Handle): i32 {
 let f = (): Handle => h;
 return keep(f());
}
`

const localLambdaLocalSource = localLambdaHandle + `
function bad(h: Handle): i32 {
 let f = (): Handle => { let x = h; return x; };
 return keep(f());
}
`

const localLambdaFieldSource = localLambdaHandle + `
struct Box { h: Handle }
function bad(b: Box): i32 {
 let f = (): Handle => b.h;
 return keep(f());
}
`

const localLambdaAssignedSource = localLambdaHandle + `
function bad(h: Handle, c: boolean): i32 {
 let f = (): Handle => Handle { fd: 1 };
 if (c) { f = (): Handle => h; }
 return keep(f());
}
`

const localLambdaShadowSource = localLambdaHandle + `
function bad(h: Handle, c: boolean): i32 {
 let f = (): Handle => Handle { fd: 1 };
 if (c) {
  let f = (): Handle => h;
  return keep(f());
 }
 return 0;
}
`

const localLambdaArgSource = localLambdaHandle + `
function bad(h: Handle): i32 {
 let f = (x: Handle): Handle => x;
 return keep(f(h));
}
`

const localLambdaChainSource = localLambdaHandle + `
function bad(h: Handle): i32 {
 let g = (): Handle => h;
 let f = (): Handle => g();
 return keep(f());
}
`

const localLambdaParamSource = localLambdaHandle + `
function bad(h: Handle): i32 {
 let f = (): Handle => Handle { fd: 1 };
 let g = (f: () => Handle): i32 => keep(f());
 return g((): Handle => h) + f().fd;
}
`

// A name with the diag_ prefix must give E051. Each other name must give no
// diagnostic.
var localLambdaResultSources = map[string]string{
	"local_lambda_result":        localLambdaOwnedSource,
	"diag_local_lambda_capture":  localLambdaCaptureSource,
	"diag_local_lambda_local":    localLambdaLocalSource,
	"diag_local_lambda_field":    localLambdaFieldSource,
	"diag_local_lambda_assigned": localLambdaAssignedSource,
	"diag_local_lambda_shadow":   localLambdaShadowSource,
	"diag_local_lambda_argument": localLambdaArgSource,
	"diag_local_lambda_chain":    localLambdaChainSource,
	"diag_local_lambda_param":    localLambdaParamSource,
}

func TestSelfHostLocalLambdaOwnedResultRuntime(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			bin := e2eharness.CompileSelfHostSource(t, target, localLambdaOwnedSource, []string{"FERN_SANITIZE=1"})
			var cmd *exec.Cmd
			if target == e2eharness.TargetWasm32Wasi {
				cmd = e2eharness.RunWasmCore(t, bin)
			} else {
				cmd = runX86_64Bin(x86_64Runner(t), bin)
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("owned local lambda result runtime: %v\n%s", err, out)
			}
			if target == e2eharness.TargetX86_64Linux && !bytes.Contains(out, []byte("live_bytes=0")) {
				t.Fatalf("missing clean sanitizer census:\n%s", out)
			}
		})
	}
}

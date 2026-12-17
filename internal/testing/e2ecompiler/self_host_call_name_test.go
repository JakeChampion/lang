package e2ecompiler

import "testing"

// A call names a function and a variant of an enum. The function is called.
const callNamesFunctionProg = `enum Shape { Dot, Ring(i32) }
function Ring(x: i32): i32 {
    return x + 1;
}
function main(): i32 {
    let r = Ring(4);
    return r + 1;
}
`

// A call names a local closure and the builtin variant Some. The closure is
// called.
const callNamesClosureProg = `function main(): i32 {
    let Some = (x: i32): i32 => x * 3;
    let v = Some(4);
    return v;
}
`

func TestSelfHostCallNameBeforeVariant(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, tc := range []struct {
		name string
		src  string
		want int
	}{
		{"function", callNamesFunctionProg, 6},
		{"closure", callNamesClosureProg, 12},
	} {
		for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
			t.Run(tc.name+"/"+target, func(t *testing.T) {
				stderr, code := cli.exitOf(t, tc.src, target, "FERN_STRICT_IR=1")
				if code != tc.want {
					t.Fatalf("exit = %d, want %d\n%s", code, tc.want, stderr)
				}
			})
		}
	}
}

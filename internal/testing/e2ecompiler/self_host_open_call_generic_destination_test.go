package e2ecompiler

import "testing"

// The destination names a type parameter of the function that holds the
// call. The Go checker refuses these forms with E040, so no conformance case
// holds them.
const openCallGenericDestinationProgram = `struct Two[T] {
  v: T[],
}

function of2[T](xs: T[]): Two[T] {
  return Two { v: xs };
}

function none[U](): U[] {
  return [];
}

function made_for[V](): Two[V] {
  return of2(none());
}

function kept_for[V](): Two[V] {
  let p: Two[V] = of2(none());
  return p;
}

function main(): i32 {
  let a: Two[string] = made_for();
  let b: Two[i32] = kept_for();
  return a.v.append("x").len() * 10 + b.v.append(4).append(5).len() + 30;
}
`

func TestSelfHostOpenCallGenericDestination(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, openCallGenericDestinationProgram, target, "FERN_STRICT_IR=1")
			if code != 42 {
				t.Fatalf("exit = %d, want 42\n%s", code, stderr)
			}
		})
	}
}

package e2ecompiler

import "testing"

// A local with the name of an enum hides that enum in a field access.
const enumNameLocalProgram = `enum Kind { Small, Large }

struct Box { Small: i32, Large: i32 }

function pick(k: Kind): i32 {
  match (k) {
    Kind.Small => {
      return 1;
    },
    Kind.Large => {
      return 2;
    }
  }
}

function main(): i32 {
  let a = pick(Kind.Large);
  let Kind = Box { Small: 10, Large: 20 };
  let Option = Box { Small: 30, Large: 40 };
  if (a + Kind.Large + Option.Small != 52) {
    return 1;
  }
  let b = Option.Large - Kind.Small;
  if (b != 30) {
    return 2;
  }
  return 0;
}
`

func TestSelfHostEnumNameLocal(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, enumNameLocalProgram, target, "FERN_STRICT_IR=1")
			if code != 0 {
				t.Fatalf("exit = %d\n%s", code, stderr)
			}
		})
	}
}

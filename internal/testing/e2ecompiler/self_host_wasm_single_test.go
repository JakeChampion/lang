package e2ecompiler

import (
	"os"
	"strings"
	"testing"
)

const wasmSingleProgram = `import "std/f32";

@noinline
function poly(x: f32, n: i32): f32 {
  let s: f32 = 0.0;
  for i in 0..n {
    s = (s * x + 0.5f32).sqrt();
    if s > 1000.0f32 {
      s = -s;
    }
  }
  s
}

@noinline
function dot(a: f32[], b: f32[]): f32 {
  let s: f32 = 0.0;
  for i in 0..a.len() {
    s = s + a[i] * b[i];
  }
  s
}

@noinline
function product(a: f32, b: f32): f32 {
  a * b
}

@noinline
function widened(a: f32[]): f64 {
  let s = 0.0;
  for x in a {
    let v = x as f64;
    s += v * v;
  }
  s
}

function main(): i32 {
  let a = [1.5f32, 2.5f32, -3.0f32];
  let ok = poly(1.25f32, 3) > 1.0f32 && dot(a, a) == 17.5f32 && product(1.5f32, 2.0f32) == 3.0f32 && widened(a) == 17.5;
  if ok { 0 } else { 1 }
}
`

// wasmFuncText gives the text of the function `name` in a module.
func wasmFuncText(t *testing.T, wat, name string) string {
	t.Helper()
	_, rest, found := strings.Cut(wat, "(func $"+name+" ")
	if !found {
		t.Fatalf("no function %s in the module", name)
	}
	body, _, _ := strings.Cut(rest, "\n  (func ")
	return body
}

func TestSelfHostWasmF32StaysSingle(t *testing.T) {
	cli := buildSelfHostCLI(t)
	if stderr, code := cli.exitOf(t, wasmSingleProgram, "wasm32-wasi"); code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr)
	}
	src := t.TempDir() + "/main.fern"
	if err := os.WriteFile(src, []byte(wasmSingleProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(cli.emit(t, src, "wasm32-wasi"))
	if err != nil {
		t.Fatal(err)
	}
	wat := string(text)
	for name, want := range map[string][]string{
		"poly": {"f32.mul", "f32.add", "f32.sqrt", "f32.gt", "f32.neg"},
		"dot":  {"f32.mul", "f32.add"},
	} {
		body := wasmFuncText(t, wat, name)
		for _, op := range want {
			if !strings.Contains(body, op) {
				t.Errorf("%s has no %s\n%s", name, op, body)
			}
		}
		loops := strings.Split(body, "loop\n")[1:]
		if len(loops) == 0 {
			t.Errorf("%s has no loop\n%s", name, body)
		}
		for _, loop := range loops {
			loop, _, _ = strings.Cut(loop, "br 0\n")
			if strings.Contains(loop, "f32.demote_f64") || strings.Contains(loop, "f64.promote_f32") {
				t.Errorf("%s converts a value in a loop\n%s", name, loop)
			}
		}
	}
	// One product outside a loop costs more conversions in f32 than in f64.
	if body := wasmFuncText(t, wat, "product"); !strings.Contains(body, "f64.mul") || strings.Count(body, "f32.demote_f64") != 1 {
		t.Errorf("product\n%s", body)
	}
	if body := wasmFuncText(t, wat, "widened"); !strings.Contains(body, "f64.mul") || strings.Contains(body, "f32.demote_f64") {
		t.Errorf("widened\n%s", body)
	}
}

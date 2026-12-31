package e2ecompiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A write to an array that an owned struct holds does not copy the array
// (#21921). With a copy for each write, each program moves 80,000,000,000
// elements, which takes some minutes.
func TestSelfHostInterpWriteThroughAnOwnedStructIsLinear(t *testing.T) {
	cli := buildSelfHostCLI(t)
	const main = `
function main(): i32 {
  let n = 200000;
  let c = INIT;
  for r in 0..2 {
    for k in 0..n {
      CALL
    }
  }
  print(c.FIRST[n - 1]);
  print(c.SECOND);
  return 0;
}
`
	for _, tc := range []struct{ name, put, call string }{
		{"a record pattern", `function (own c: C) put(k: i32, v: i32): C {
  let C { a, n } = c;
  return C { a: a.with(k, v), n: n + 1 };
}`, "c = c.put(k, r);"},
		{"a tuple pattern", `function put(own t: (i32[], i32), k: i32, v: i32): (i32[], i32) {
  let (a, n) = t;
  return (a.with(k, v), n + 1);
}`, "c = put(c, k, r);"},
		{"a field in a local", `function (own c: C) put(k: i32, v: i32): C {
  let a = c.a;
  let n = c.n;
  return C { a: a.with(k, v), n: n + 1 };
}`, "c = c.put(k, r);"},
		{"a field read in the literal", `function (own c: C) put(k: i32, v: i32): C {
  return C { a: c.a.with(k, v), n: c.n + 1 };
}`, "c = c.put(k, r);"},
		{"a literal with a base", `function (own c: C) put(k: i32, v: i32): C {
  return C { ...c, a: c.a.with(k, v), n: c.n + 1 };
}`, "c = c.put(k, r);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "owned_struct.fern")
			parts := strings.NewReplacer("CALL", tc.call, "INIT", "C { a: __alloc_i32(n), n: 0 }", "FIRST", "a", "SECOND", "n")
			if tc.name == "a tuple pattern" {
				parts = strings.NewReplacer("CALL", tc.call, "INIT", "(__alloc_i32(n), 0)", "FIRST", "0", "SECOND", "1")
			}
			prog := "struct C { a: i32[], n: i32 }\n\n" + tc.put + "\n" + parts.Replace(main)
			if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
				t.Fatal(err)
			}
			const budget = time.Minute
			cmd := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out
			start := time.Now()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			timer := time.AfterFunc(budget, func() { cmd.Process.Kill() })
			err := cmd.Wait()
			timer.Stop()
			elapsed := time.Since(start)
			if elapsed >= budget {
				t.Fatalf("fern -interp took longer than %v for 400,000 writes to an array of 200,000 elements", budget)
			}
			if want := "1\n400000\n"; err != nil || out.String() != want {
				t.Fatalf("fern -interp: %v, output %q; want %q", err, out.String(), want)
			}
			t.Logf("400,000 writes in %v", elapsed)
		})
	}
}

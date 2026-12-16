package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nestedGenericSrc builds a generic record `depth` levels deep, one level for
// each local, and reads the scalar at the bottom.
func nestedGenericSrc(depth int) string {
	var b strings.Builder
	b.WriteString("struct P[A, B] { a: A, b: B }\n")
	b.WriteString("function main(): void {\n    let x0 = 7;\n")
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&b, "    let x%d = P { a: %d, b: x%d };\n", i, i, i-1)
	}
	fmt.Fprintf(&b, "    print(x%d%s);\n}\n", depth, strings.Repeat(".b", depth))
	return b.String()
}

// nestedNamedSrc builds `depth` different records, each in the next, in one
// expression, and reads the scalar at the bottom.
func nestedNamedSrc(depth int) string {
	var b strings.Builder
	b.WriteString("struct S0 { v: i32 }\n")
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&b, "struct S%d { a: i32, b: S%d }\n", i, i-1)
	}
	lit := "S0 { v: 7 }"
	for i := 1; i <= depth; i++ {
		lit = fmt.Sprintf("S%d { a: %d, b: %s }", i, i, lit)
	}
	fmt.Fprintf(&b, "function main(): void {\n    let x = %s;\n    print(x%s.v);\n}\n", lit, strings.Repeat(".b", depth))
	return b.String()
}

// mainLines compiles src and gives the number of lines of main in the
// assembly. A pass that reports that it did not settle fails the test.
func mainLines(t *testing.T, cli *selfHostCLI, name, src string) int {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.s")
	msg, err := runX86_64Bin(cli.runner, cli.bin, "-target", "x86-64-linux", "-emit", "asm", "-o", out, path, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: compile: %v\n%s", name, err, msg)
	}
	if strings.Contains(string(msg), "stopped after") {
		t.Fatalf("%s: a pass did not settle:\n%s", name, msg)
	}
	asm, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	_, body, found := strings.Cut(string(asm), "\n__fn_main:\n")
	if !found {
		t.Fatalf("%s: no main in the assembly", name)
	}
	body, _, found = strings.Cut(body, ".cfi_endproc")
	if !found {
		t.Fatalf("%s: main has no end in the assembly", name)
	}
	return strings.Count(body, "\n")
}

// One round of seminline.split_constructions settles a read into nested
// constructions, so the depth changes neither the report nor the code: main
// prints the constant and builds no record. With one level a round, a depth
// above the round cap left records in main (#20288).
func TestSelfHostSeminlineSplitsNestedConstructionsAtAnyDepth(t *testing.T) {
	cli := buildSelfHostCLI(t)
	shapes := []struct {
		name string
		src  func(int) string
	}{
		{"generic", nestedGenericSrc},
		{"named", nestedNamedSrc},
	}
	for _, shape := range shapes {
		want := mainLines(t, cli, shape.name+"/2", shape.src(2))
		// 63 is the deepest generic record that the type depth limit allows.
		for _, depth := range []int{8, 16, 63} {
			name := fmt.Sprintf("%s/%d", shape.name, depth)
			if got := mainLines(t, cli, name, shape.src(depth)); got != want {
				t.Errorf("%s: main has %d lines of assembly, want the %d of depth 2", name, got, want)
			}
		}
	}
}

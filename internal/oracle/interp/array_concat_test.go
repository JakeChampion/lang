package interp

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

// A concat onto an array that nothing else holds adds to it, so n of them copy
// a number of elements that is linear in n.
func TestConcatOntoItsReceiverIsLinear(t *testing.T) {
	const n = 1000
	path := filepath.Join(t.TempDir(), "main.fern")
	src := fmt.Sprintf(`import "std/array";
function add(own a: i32[], i: i32): i32[] { return a.concat([i, i + 1]); }
function main(): i32 {
	let a: i32[] = [];
	for i in 0..%d { a = add(a, i); }
	return a.len() + a[%d];
}`, n, 2*n-1)
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	prog, _, err := modload.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if _, err := checker.Check(prog); err != nil {
		t.Fatalf("check: %v", err)
	}
	ip := New()
	for _, ed := range prog.Enums {
		ip.RegisterEnum(ed)
	}
	for _, fn := range prog.Funcs {
		ip.Register(fn)
	}
	v, err := ip.CallByName("main", nil)
	if err != nil {
		t.Fatalf("call main: %v", err)
	}
	if v != Number(3*n) {
		t.Errorf("got %v, want %d", v, 3*n)
	}
	if ip.arrayGrowCopies > 8*n {
		t.Errorf("copied %d elements, want at most %d", ip.arrayGrowCopies, 8*n)
	}
}

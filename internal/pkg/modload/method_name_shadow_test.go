package modload_test

import (
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/pkg/modload"
)

func TestMethodNameDoesNotShadowFreeFunctionInsideItsModule(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"wrap.fern": `pub struct Box { v: i32 }
pub function (b: Box) print(text: string): () {
    print(text);
}
pub function show(b: Box, text: string): () {
    b.print(text);
}`,
		"main.fern": `import "wrap";
function main(): i32 {
    let b: wrap.Box = wrap.Box { v: 1 };
    wrap.show(b, "text");
    return 0;
}`,
	})
	prog, _, err := modload.Load(filepath.Join(dir, "main.fern"))
	if err != nil {
		t.Fatal(err)
	}
	if findFunc(prog, "wrap__print") != nil {
		t.Errorf("a method's name should not produce a `wrap__print` reference; got: %v", funcNames(prog))
	}
	if _, err := checker.Check(prog); err != nil {
		t.Fatalf("expected the method body's bare `print(text)` to resolve to the builtin, got %v", err)
	}
}

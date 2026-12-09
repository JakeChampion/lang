package e2e

import "testing"

// The compiler folds __ptr_width() to the word size of the target, and then
// folds the branch that tests it.
const ptrWidthFoldProg = `function main(): i32 {
  let w = __ptr_width();
  if (__ptr_width() == 8) {
    return w * 10 + 8;
  }
  return w * 10 + 4;
}
`

func TestPtrWidthFoldX86_64(t *testing.T) {
	if _, got := compileAndRunX86_64(t, ptrWidthFoldProg); got != 88 {
		t.Fatalf("x86-64 got %d, want 88", got)
	}
}

func TestPtrWidthFoldArm64(t *testing.T) {
	if _, got := compileAndRunArm64(t, ptrWidthFoldProg); got != 88 {
		t.Fatalf("arm64 got %d, want 88", got)
	}
}

func TestPtrWidthFoldWasm(t *testing.T) {
	if got := compileAndRunWasmbinMain(t, ptrWidthFoldProg); got != 44 {
		t.Fatalf("wasm got %d, want 44", got)
	}
}

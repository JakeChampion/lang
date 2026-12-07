package e2e

import (
	"os/exec"
	"runtime"
	"testing"
)

// darwinBlocksSrc gives a block to qsort_b of libSystem and to an NSArray.
// The code of each block is a Fern function that reads its context word.
const darwinBlocksSrc = `import "std/objc";

@import("/usr/lib/libSystem.B.dylib", "qsort_b")
function c_qsort_b(base: usize, count: usize, width: usize, compare: usize): void;

@callback("compare")
function compare_entry(): usize;

@callback("visit")
function visit_entry(): usize;

// The context word is 1 for an ascending sort.
function compare(block: usize, a: usize, b: usize): i32 {
  unsafe {
    let x = __load_i32(a);
    let y = __load_i32(b);
    if (x == y) {
      return 0;
    }
    if ((x < y) == (objc.block_context(block) == 1 as usize)) {
      return -1;
    }
    return 1;
  }
}

// The context word is the address of a total.
function visit(block: usize, obj: usize, index: usize, stop: usize): void {
  let total = objc.block_context(block);
  let length = objc.send0(obj, objc.selector("length")) as i64;
  unsafe {
    __store_i64(total, __load_i64(total) + 10i64 * length + index as i64);
  }
}

function sorted(ascending: usize): string {
  let block = objc.block(compare_entry(), ascending);
  unsafe {
    let data = __alloc(12);
    __store_i32(data, 3);
    __store_i32(data + 4 as usize, 1);
    __store_i32(data + 8 as usize, 2);
    c_qsort_b(data, 3 as usize, 4 as usize, block);
    let out = __load_i32(data).to_string() + " " + __load_i32(data + 4 as usize).to_string() + " " + __load_i32(data + 8 as usize).to_string();
    __free(data, 12);
    objc.free_block(block);
    return out;
  }
}

function main(): i32 {
  print(sorted(1 as usize));
  print(sorted(0 as usize));
  if (!objc.load("/System/Library/Frameworks/Foundation.framework/Foundation")) {
    return 1;
  }
  let pool = objc.pool_push();
  let list = objc.send0(objc.class_named("NSMutableArray"), objc.selector("new"));
  for word in ["alpha", "be", "gamma"] {
    let s = objc.nsstring(word);
    let _ = objc.send1(list, objc.selector("addObject:"), s);
    objc.release(s);
  }
  unsafe {
    let total = __alloc(8);
    __store_i64(total, 0i64);
    let block = objc.block(visit_entry(), total);
    let _ = objc.send1(list, objc.selector("enumerateObjectsUsingBlock:"), block);
    print(__load_i64(total).to_string());
    objc.free_block(block);
    __free(total, 8);
  }
  objc.release(list);
  objc.pool_pop(pool);
  return 0;
}
`

// std/objc makes a global block around a callback entry. On Apple Silicon
// libSystem and Foundation call the blocks.
func TestArm64DarwinBlocks(t *testing.T) {
	bin := buildCallbackExecutable(t, "arm64-darwin", darwinBlocksSrc)
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	if want := "1 2 3\n3 2 1\n123\n"; err != nil || string(out) != want {
		t.Fatalf("run: %v, output %q, want %q", err, out, want)
	}
}

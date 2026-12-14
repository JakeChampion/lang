package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A copy of no elements is the shared empty constant, not a new box. A loop
// that grows an owned array first makes the array sole, and an empty array
// that is shared, such as the constant [], takes that path: only the pushes
// allocate.
func TestSelfHostEmptyCopyAllocatesNothing(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "unique_empty.fern")
	if err := os.WriteFile(src, []byte(uniqueEmptySrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			env := []string{"FERN_STRICT_IR=1"}
			if target == "x86-64-linux" {
				env = append(env, "FERN_LEAKCHECK=1")
			}
			out, code := cli.exitOfFile(t, src, target, nil, env...)
			if code != 0 {
				t.Fatalf("exit %d, want 0 (20 means a copy of an empty array allocated):\n%s", code, out)
			}
			if target == "x86-64-linux" {
				e2eharness.CheckLeakcheckBalanced(t, out)
			}
		})
	}
}

const uniqueEmptySrc = `struct Keeps { names: i32[], spans: i32[], raw: u8[], wide: i64[], tags: string[] }

function no_keeps(): Keeps {
  return Keeps { names: [], spans: [], raw: [], wide: [], tags: [] };
}

// The recursion keeps grow a call, so its loop starts from the fields of an
// owned record.
function grow(own k: Keeps, n: i32): i32 {
  if (n > 1000) {
    return grow(k, n - 1) + 1;
  }
  let names = k.names;
  let spans = k.spans;
  let raw = k.raw;
  let wide = k.wide;
  let tags = k.tags;
  let i: i32 = 0;
  while (i < n) {
    names = names.append(i);
    spans = spans.append(i * 2);
    raw = raw.append(i as u8);
    wide = wide.append(i as i64);
    tags = tags.append("tag");
    i = i + 1;
  }
  return names.len() + spans.len() + raw.len() + wide.len() + tags.len();
}

function main(): i32 {
  let before: i64 = __heap_alloc_count();
  let total: i32 = 0;
  let z = (__heap_alloc_count() - __heap_alloc_count()) as i32;
  let i: i32 = 0;
  while (i < 100) {
    total = total + grow(no_keeps(), i % 2 + z);
    i = i + 1;
  }
  let allocs = __heap_alloc_count() - before;
  if (total != 250) {
    return 10;
  }
  if (allocs != (250 as i64)) {
    return 20;
  }
  return 0;
}
`

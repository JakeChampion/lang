package e2e

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// darwinThreadSrc gives a @norc function to a dispatch queue. That thread
// sends 1,000,000 words through a ring of std/handover while the thread of
// the program reads them and allocates.
const darwinThreadSrc = `import "std/handover";
import "std/process";

@import("/usr/lib/libSystem.B.dylib", "dispatch_get_global_queue")
function c_global_queue(priority: i64, flags: usize): usize;

@import("/usr/lib/libSystem.B.dylib", "dispatch_async_f")
function c_dispatch_async(queue: usize, context: usize, work: usize): ();

@import("/usr/lib/libSystem.B.dylib", "read")
function c_read(fd: i32, data: usize, len: usize): i64;

@callback("produce")
function produce_entry(): usize;

const WORDS: i64 = 1000000i64;

// Runs on a thread of the dispatch queue.
@norc
function produce(ring: usize): () {
  let next = 0i64;
  while (next < WORDS) {
    if (handover.send(ring, next)) {
      next = next + 1i64;
    }
  }
}

function main(): i32 {
  let Ok(wake) = process.new_pipe() else {
    return 1;
  };
  let ring = handover.new(1024, wake.w.fd);
  c_dispatch_async(c_global_queue(0i64, 0 as usize), ring, produce_entry());
  let want = 0i64;
  let garbage: string[] = [];
  unsafe {
    let byte = __alloc(8);
    while (want < WORDS) {
      match (handover.pop(ring)) {
        Some(word) => {
          if (word != want) {
            print("word " + word.to_string() + " at " + want.to_string());
            return 2;
          }
          want = want + 1i64;
          if (want % 1000i64 == 0i64) {
            garbage = [want.to_string()];
          }
        },
        None => {
          if (handover.park(ring)) {
            let n = c_read(wake.r.fd, byte, 1 as usize);
          }
        }
      }
    }
    __free(byte, 8);
  }
  handover.free(ring);
  print(want.to_string() + " words, last note " + garbage[0]);
  return 0;
}
`

// A @norc callback runs on a thread that Grand Central Dispatch made, while
// the thread of the program uses the heap.
func TestArm64DarwinForeignThread(t *testing.T) {
	bin := buildCallbackExecutable(t, "arm64-darwin", darwinThreadSrc)
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	if want := "1000000 words, last note 1000000\n"; err != nil || string(out) != want {
		t.Fatalf("run: %v, output %q, want %q", err, out, want)
	}
}

// norcImportSrc has a @norc function that calls the C import `decl`.
func norcImportSrc(lib, decl, call string) string {
	return `@import("` + lib + `", "f")
function c_f` + decl + `;

@norc
function work(at: usize): () {
  ` + call + `;
}

@callback("work")
function work_entry(): usize;

function main(): i32 {
  print(work_entry() != 0 as usize);
  return 0;
}
`
}

// A @norc function calls a C import that passes at most six integers, also
// in a shared object, where its call gives no lock back. An import with an
// argument block is refused, because the block is on the heap.
func TestNoRCCallsCImports(t *testing.T) {
	const dylib, so = "/usr/lib/libSystem.B.dylib", "libc.so.6"
	for _, tc := range []struct {
		name, src, want string
		flags           []string
	}{
		{"direct", norcImportSrc(dylib, "(a: usize, b: i32): i64", "let r = c_f(at, 1)"), "", []string{"-target", "arm64-darwin"}},
		{"float", norcImportSrc(dylib, "(a: f64): f64", "let r = c_f(1.0)"), "C imports of at most six integers and the raw memory intrinsics, not \"c_f\"", []string{"-target", "arm64-darwin"}},
		{"seven", norcImportSrc(dylib, "(a: usize, b: usize, c: usize, d: usize, e: usize, f: usize, g: usize): ()", "c_f(at, at, at, at, at, at, at)"), "not \"c_f\"", []string{"-target", "arm64-darwin"}},
		{"shared", norcImportSrc(so, "(a: usize): ()", "c_f(at)"), "", []string{"-target", "x86-64-linux", "-shared", "-export", "main"}},
		{"shared-float", norcImportSrc(so, "(a: f64): f64", "let r = c_f(1.0)"), "C imports of at most six integers and the raw memory intrinsics, not \"c_f\"", []string{"-target", "x86-64-linux", "-shared", "-export", "main"}},
		{"shared-fern", strings.Replace(norcImportSrc(so, "(a: usize): ()", "c_f(at); helper()"), "@norc", "function helper(): () {}\n\n@norc", 1), "not \"helper\"", []string{"-target", "x86-64-linux", "-shared", "-export", "main"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := dir + "/m.fern"
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			args := append(append([]string{}, tc.flags...), "-o", dir+"/out", path, e2eharness.SelfHostStdlibRoot(t))
			cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
			cmd.Env = e2eharness.ChildEnv()
			out, err := cmd.CombinedOutput()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("build: %v\n%s", err, out)
				}
				return
			}
			if err == nil || !strings.Contains(string(out), "E102") || !strings.Contains(string(out), tc.want) {
				t.Fatalf("want E102 with %q, got %v:\n%s", tc.want, err, out)
			}
		})
	}
}

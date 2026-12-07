package e2e

import (
	"debug/macho"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// darwinObjCSrc makes an NSMutableArray, adds strings and reads them. Then
// it registers a class with one method, whose code is a Fern function, and
// sends that message.
const darwinObjCSrc = `import "std/objc";

@callback("add_to")
function add_to_entry(): usize;

function add_to(self: usize, cmd: usize, a: i64, b: i64): i64 {
  return a + b;
}

function main(): i32 {
  if (!objc.load("/System/Library/Frameworks/Foundation.framework/Foundation")) {
    print("no Foundation");
    return 1;
  }
  let pool = objc.pool_push();
  let list = objc.make(objc.class_named("NSMutableArray"));
  for word in ["alpha", "beta", "gamma"] {
    let s = objc.nsstring(word);
    let added = objc.send1(list, objc.selector("addObject:"), s);
    objc.release(s);
  }
  print(objc.send0(list, objc.selector("count")).to_string());
  print(objc.text(objc.send1(list, objc.selector("objectAtIndex:"), 1 as usize)));
  let plus = objc.nsstring("+");
  print(objc.text(objc.send1(list, objc.selector("componentsJoinedByString:"), plus)));
  objc.release(plus);
  print(objc.class_named("FernNoSuchClass").to_string());
  let cls = objc.subclass("FernAdder", objc.class_named("NSObject"));
  let sel = objc.selector("add:to:");
  print(objc.add_method(cls, sel, add_to_entry(), "q@:qq").to_string());
  print(objc.add_protocol(cls, "NSCopying").to_string() + " " + objc.add_protocol(cls, "FernNoSuchProtocol").to_string());
  objc.register(cls);
  let adder = objc.make(cls);
  print(objc.send2(adder, sel, 40 as usize, 2 as usize).to_string());
  print((objc.send1(adder, objc.selector("respondsToSelector:"), sel) as i32 & 255).to_string());
  let domain = objc.nsstring("FernDomain");
  let err = objc.send3(objc.class_named("NSError"), objc.selector("errorWithDomain:code:userInfo:"), domain, 7 as usize, 0 as usize);
  print((objc.error_text(err).len() > 0).to_string() + " " + objc.error_text(0 as usize).len().to_string());
  objc.release(domain);
  objc.release(adder);
  objc.release(list);
  objc.pool_pop(pool);
  return 0;
}
`

// std/objc sends messages and makes a class through libobjc. On Apple
// Silicon the program runs.
func TestArm64DarwinObjC(t *testing.T) {
	bin := buildCallbackExecutable(t, "arm64-darwin", darwinObjCSrc)
	f, err := macho.Open(bin)
	if err != nil {
		t.Fatalf("not a Mach-O: %v", err)
	}
	libs, err := f.ImportedLibraries()
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if want := "/usr/lib/libSystem.B.dylib,/usr/lib/libobjc.A.dylib"; strings.Join(libs, ",") != want {
		t.Fatalf("LC_LOAD_DYLIB: got %v, want %s", libs, want)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	want := "3\nbeta\nalpha+beta+gamma\n0\ntrue\ntrue false\n42\n1\ntrue 0\n"
	if err != nil || string(out) != want {
		t.Fatalf("run: %v, output %q, want %q", err, out, want)
	}
}

// A target with no Objective-C runtime refuses a program that reaches
// std/objc.
func TestObjCNeedsDarwin(t *testing.T) {
	wantLinuxRefusal(t, darwinObjCSrc)
}

// wantLinuxRefusal fails the test unless x86-64-linux refuses src because of
// an import from a Darwin library.
func wantLinuxRefusal(t *testing.T, src string) {
	t.Helper()
	dir := t.TempDir()
	path := dir + "/m.fern"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", "x86-64-linux", "-o", dir+"/out", path, e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	out, err := cmd.CombinedOutput()
	if want := "-target x86-64-linux cannot import"; err == nil || !strings.Contains(string(out), want) {
		t.Fatalf("want a refusal with %q, got %v:\n%s", want, err, out)
	}
}

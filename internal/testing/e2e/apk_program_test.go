package e2e

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const apkProgramSource = `import "std/process";

function main(): i32 {
  let argv = process.arguments();
  let line = "list";
  for i in 1..argv.len() {
    line += " " + argv[i];
  }
  print(line);
  return 3;
}
`

// -apk-program builds each program as an executable for each ABI. The APK
// has it among the libraries with a library name, and the manifest tells
// Android to extract the libraries. The executable of the ABI of this
// machine runs here.
func TestApkProgram(t *testing.T) {
	dir := t.TempDir()
	tools := filepath.Join(dir, "tools")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(tools, "list.fern")
	other := filepath.Join(dir, "say-it.fern")
	for _, path := range []string{list, other} {
		if err := os.WriteFile(path, []byte(apkProgramSource), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path, raw := buildApk(t, dir, "-apk-program", list+","+other)
	if _, err := os.Stat(path + ".program"); err == nil {
		t.Errorf("the build directory %s.program is left behind", path)
	}
	zr := zipOf(t, raw)
	machines := map[string]elf.Machine{"arm64-v8a": elf.EM_AARCH64, "x86_64": elf.EM_X86_64}
	var libs []string
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "lib/") {
			continue
		}
		libs = append(libs, f.Name)
		if f.Method != zip.Store {
			t.Errorf("%s: method %d, want stored", f.Name, f.Method)
		}
		if off, err := f.DataOffset(); err != nil || off%16384 != 0 {
			t.Errorf("%s: data at %d, want a multiple of 16384 (%v)", f.Name, off, err)
		}
	}
	want := "lib/arm64-v8a/libapp.so lib/x86_64/libapp.so lib/arm64-v8a/liblist.so lib/arm64-v8a/libsay_it.so lib/x86_64/liblist.so lib/x86_64/libsay_it.so"
	if got := strings.Join(libs, " "); got != want {
		t.Errorf("libraries = %s, want %s", got, want)
	}
	for abi, machine := range machines {
		image := readZipEntry(t, zr, "lib/"+abi+"/liblist.so")
		f, err := elf.NewFile(bytes.NewReader(image))
		if err != nil {
			t.Fatalf("%s: %v", abi, err)
		}
		// A position-independent executable: a shared object type with an
		// entry point and no SONAME.
		if f.Type != elf.ET_DYN || f.Machine != machine || f.Entry == 0 {
			t.Errorf("%s: type %v machine %v entry %#x, want an ET_DYN executable for %v", abi, f.Type, f.Machine, f.Entry, machine)
		}
		if names, _ := f.DynString(elf.DT_SONAME); len(names) != 0 {
			t.Errorf("%s: the program has the SONAME %v, want an executable", abi, names)
		}
	}
	if v, ok := applicationAttr(t, readZipEntry(t, zr, "AndroidManifest.xml"), extractNativeLibsID); !ok || v != 0xffffffff {
		t.Errorf("android:extractNativeLibs = %#x (set %v), want true for an app with programs", v, ok)
	}
	verifyApkV2(t, raw)
	host := map[string]string{"amd64": "x86_64", "arm64": "arm64-v8a"}[runtime.GOARCH]
	exe := filepath.Join(dir, "liblist.so")
	if err := os.WriteFile(exe, readZipEntry(t, zr, "lib/"+host+"/liblist.so"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "one", "two")
	cmd.Env = e2eharness.ChildEnv()
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 3 || strings.TrimSpace(string(out)) != "list one two" {
		t.Errorf("the program of %s gave %q and %v, want \"list one two\" and exit status 3", host, out, err)
	}
}

// -apk-program refuses two programs with one name, a program with the name
// of the app, and a program that does not compile.
func TestApkProgramRefusals(t *testing.T) {
	dir := t.TempDir()
	write := func(parts ...string) string {
		path := filepath.Join(append([]string{dir}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(apkProgramSource), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	one := write("one", "list.fern")
	two := write("two", "list.fern")
	app := write("app.fern")
	bad := filepath.Join(dir, "bad.fern")
	if err := os.WriteFile(bad, []byte("function main(): i32 { return missing; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ list, want string }{
		{one + "," + two, "-apk-program"},
		{app, "-apk-program"},
		{bad, "bad.fern"},
		{filepath.Join(dir, "none.fern"), "none.fern"},
	} {
		out := filepath.Join(dir, "refused.apk")
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-program", c.list,
			e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(o), c.want) {
			t.Errorf("-apk-program %s: %v\n%s, want a refusal that names %s", c.list, err, o, c.want)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("-apk-program %s wrote an APK", c.list)
			os.Remove(out)
		}
		if _, err := os.Stat(out + ".program"); err == nil {
			t.Errorf("-apk-program %s left the build directory behind", c.list)
		}
	}
}

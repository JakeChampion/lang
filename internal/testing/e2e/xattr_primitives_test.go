package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const xattrProbeValue = "hello\x00world"

func xattrFixture(t *testing.T, dir string) string {
	t.Helper()
	f := filepath.Join(dir, "f")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	setUserXattr(t, f, "user.fern", xattrProbeValue)
	if err := os.Symlink("f", filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	p := func(name string) string { return filepath.Join(dir, name) }
	return fmt.Sprintf(`import "std/xattr";
function main(): i32 {
    // The value verbatim, its NUL included.
    match (xattr.get(%[1]q, "user.fern", true)) {
        Ok(v) => {
            if (v.len() != 11) { return 1; }
            if (slice_unchecked(v, 0, 5) != "hello") { return 2; }
            if (v[5] != 0 as u8) { return 3; }
            if (slice_unchecked(v, 6, 11) != "world") { return 4; }
        },
        Err(_) => { return 5; }
    }
    // With follow the call asks about f, and without it about the link.
    match (xattr.get(%[2]q, "user.fern", true)) { Ok(v) => { if (v.len() != 11) { return 6; } }, Err(_) => { return 7; } }
    match (xattr.get(%[2]q, "user.fern", false)) { Ok(_) => { return 8; }, Err(_) => {} }
    // An absent attribute carries the platform's own text.
    match (xattr.get(%[1]q, "user.absent", true)) {
        Ok(_) => { return 9; },
        Err(Other(_, m, _)) => { if (m != %[4]q) { return 10; } },
        Err(_) => { return 11; }
    }
    match (xattr.get(%[3]q, "user.fern", false)) { Ok(_) => { return 12; }, Err(NotFound(_)) => {}, Err(_) => { return 13; } }
    // A written value, NUL included, reads back whole.
    match (xattr.set(%[1]q, "user.set", "a" + "\x00" + "b", true)) { Ok(_) => {}, Err(_) => { return 14; } }
    match (xattr.get(%[1]q, "user.set", true)) { Ok(v) => { if (v.len() != 3 || v[1] != 0 as u8) { return 15; } }, Err(_) => { return 16; } }
    // An empty value is still an attribute.
    match (xattr.set(%[1]q, "user.empty", "", true)) { Ok(_) => {}, Err(_) => { return 17; } }
    match (xattr.get(%[1]q, "user.empty", true)) { Ok(v) => { if (v.len() != 0) { return 18; } }, Err(_) => { return 19; } }
    // A write with follow lands on f; one without it never does, whatever
    // the link's own filesystem says to a user attribute on a symlink.
    match (xattr.set(%[2]q, "user.via", "v", true)) { Ok(_) => {}, Err(_) => { return 20; } }
    match (xattr.set(%[2]q, "user.link", "v", false)) { Ok(_) => {}, Err(_) => {} }
    match (xattr.get(%[1]q, "user.link", true)) { Ok(_) => { return 21; }, Err(_) => {} }
    match (xattr.set(%[3]q, "user.set", "v", true)) { Ok(_) => { return 22; }, Err(NotFound(_)) => {}, Err(_) => { return 23; } }
    return 0;
}
`, p("f"), p("l"), p("missing"), xattrAbsentText)
}

func checkXattrWrites(t *testing.T, dir string) {
	t.Helper()
	f := filepath.Join(dir, "f")
	for name, want := range map[string]string{"user.set": "a\x00b", "user.empty": "", "user.via": "v"} {
		if got, ok := hostUserXattr(t, f, name); !ok || got != want {
			t.Errorf("host reads %s = %q (present %v), want %q", name, got, ok, want)
		}
	}
	if _, ok := hostUserXattr(t, f, "user.link"); ok {
		t.Errorf("a write to the link set user.link on its target")
	}
}

func TestInterpXattrPrimitives(t *testing.T) {
	dir := t.TempDir()
	if code := runInterpExit(t, xattrFixture(t, dir)); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see xattrFixture)", code)
	}
	checkXattrWrites(t, dir)
}

func TestX86_64XattrPrimitives(t *testing.T) {
	dir := t.TempDir()
	if code, out := compileRunX86_64WithSetup(t, xattrFixture(t, dir), nil); code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see xattrFixture)\n%s", code, out)
	}
	checkXattrWrites(t, dir)
}

func TestArm64XattrPrimitives(t *testing.T) {
	dir := t.TempDir()
	out, code := compileAndRunArm64(t, xattrFixture(t, dir))
	if code != 0 {
		t.Fatalf("exit = %d, want 0 — the code names the step (see xattrFixture)\n%s", code, out)
	}
	checkXattrWrites(t, dir)
}

func TestArm64DarwinXattrPrimitives(t *testing.T) {
	dir := t.TempDir()
	buildAndRunDarwin(t, dir, xattrFixture(t, dir))
	checkXattrWrites(t, dir)
}

func TestWASMXattrRefused(t *testing.T) {
	bin := buildFernCLI(t)
	for _, call := range []string{
		`xattr.get("a", "user.x", true)`, `xattr.set("a", "user.x", "v", true)`,
		`xattr.get_bytes("a", "user.x", true)`, `xattr.set_bytes("a", "user.x", [255 as u8], true)`,
	} {
		name := call[:strings.IndexByte(call, '(')]
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "prog.fern")
			prog := fmt.Sprintf("import \"std/xattr\";\nfunction main(): i32 {\n    match (%s) { Ok(_) => { return 0; }, Err(_) => { return 1; } }\n}\n", call)
			if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
				t.Fatal(err)
			}
			o, err := exec.Command(bin, "-target", "wasm32-wasi", "-o", filepath.Join(dir, "prog.wasm"), src).CombinedOutput()
			out := string(o)
			if err == nil {
				t.Fatalf("wasm32-wasi build of %s succeeded, want E066", name)
			}
			if !strings.Contains(out, "E066") || !strings.Contains(out, "xattr") {
				t.Fatalf("want E066 naming xattr, got:\n%s", out)
			}
		})
	}
}

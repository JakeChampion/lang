package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// The functions of std/jni that find a field by its name use the table entry
// of its type, and release what they make. A type that does not fit the
// function or the value throws an IllegalArgumentException, and the field
// stays as it is.
func TestStdJNIFieldsByName(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";

pub function p_length(j: usize, o: usize): i32 {
  jni.get_array_length(unsafe { jni.env_from_raw(j) }, unsafe { jni.object_from_raw(o) })
}

pub function p_read(j: usize, o: usize, k: usize): i32 {
  let (e, obj, class) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o), jni.class_from_raw(k)) };
  if jni.object_field(e, obj, "f", "Ljava/lang/String;").raw() != 95 as usize { return 1; }
  if jni.object_field(e, obj, "f", "[I").raw() != 95 as usize { return 2; }
  if !jni.boolean_field(e, obj, "f") { return 3; }
  if jni.int_field(e, obj, "f") != -100 { return 4; }
  if jni.long_field(e, obj, "f") != 5000000000i64 { return 5; }
  if jni.float_field(e, obj, "f") != 102.5f32 { return 6; }
  if jni.double_field(e, obj, "f") != 103.25 { return 7; }
  if jni.static_object_field(e, class, "f", "Ljava/lang/String;").raw() != 145 as usize { return 8; }
  if jni.static_int_field(e, class, "f") != -150 { return 9; }
  if jni.static_long_field(e, class, "f") != 5000000001i64 { return 10; }
  42
}

// Read number i of those that do not reach a field. Each gives 0.
pub function p_refused(j: usize, o: usize, k: usize, i: i32): i32 {
  let (e, obj, class) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o), jni.class_from_raw(k)) };
  match i {
    0 => jni.object_field(e, obj, "f", "I").raw() as i32,
    1 => jni.object_field(e, obj, "f", "").raw() as i32,
    2 => jni.static_object_field(e, class, "f", "J").raw() as i32,
    3 => jni.object_field(e, obj, "none", "Ljava/lang/String;").raw() as i32,
    4 => if jni.boolean_field(e, obj, "none") { 1 } else { 0 },
    5 => jni.int_field(e, obj, "none"),
    6 => jni.long_field(e, obj, "none") as i32,
    7 => jni.float_field(e, obj, "none") as i32,
    8 => jni.double_field(e, obj, "none") as i32,
    9 => jni.static_object_field(e, class, "none", "[I").raw() as i32,
    10 => jni.static_int_field(e, class, "none"),
    _ => jni.static_long_field(e, class, "none") as i32,
  }
}

pub function p_write(j: usize, o: usize, k: usize): i32 {
  let (e, obj, class) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o), jni.class_from_raw(k)) };
  let writes: (string, jni.Value)[] = [("Ljava/lang/Object;", jni.Ref(obj)), ("[I", jni.Ref(jni.null())), ("Z", jni.Bool(true)), ("B", jni.Int(-2)), ("C", jni.Int(3)), ("S", jni.Int(4)), ("I", jni.Int(-5)), ("J", jni.Long(5000000000i64)), ("F", jni.Float(1.5f32)), ("D", jni.Double(2.25))];
  for (sig, value) in writes {
    if !jni.set_field(e, obj, "f", sig, value) { return 1; }
    if !jni.set_static_field(e, class, "f", sig, value) { return 2; }
  }
  42
}

// Write number i of those that do not reach a field. Each gives false.
pub function p_kept(j: usize, o: usize, k: usize, i: i32): i32 {
  let (e, obj, class) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o), jni.class_from_raw(k)) };
  let done = match i {
    0 => jni.set_field(e, obj, "f", "Ljava/lang/Object;", jni.Int(4194304)),
    1 => jni.set_field(e, obj, "f", "I", jni.Ref(obj)),
    2 => jni.set_field(e, obj, "f", "J", jni.Int(1)),
    3 => jni.set_field(e, obj, "f", "D", jni.Float(1.0f32)),
    4 => jni.set_field(e, obj, "f", "", jni.Int(1)),
    5 => jni.set_field(e, obj, "f", "V", jni.Int(1)),
    6 => jni.set_static_field(e, class, "f", "[I", jni.Long(1i64)),
    7 => jni.set_field(e, obj, "none", "I", jni.Int(1)),
    _ => jni.set_static_field(e, class, "none", "I", jni.Int(1)),
  };
  if done { 1 } else { 0 }
}

function main(): i32 { 0 }`
	so := selfHostSharedX86(t, src, "p_length", "p_read", "p_refused", "p_write", "p_kept")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
static long calls, bad, thrown, described, classes, pending, written;
static char message[512];
static void* OBJ = (void*)0x1234;
static long find(void* e, const char* n) { if (strcmp(n, "java/lang/IllegalArgumentException")) bad++; classes++; return 99; }
static long throw_new(void* e, long k, const char* m) { if (k != 99) bad++; thrown++; pending = 77; snprintf(message, sizeof message, "%s", m); return 0; }
static long occurred(void* e) { return pending; }
static long clear(void* e) { pending = 0; return 0; }
static long describe(void* e) { described++; pending = 0; return 0; }
static long drop(void* e, long r) { if (r == 99 || r == 66) classes--; return 0; }
static long class_of(void* e, void* o) { if (o != OBJ) bad++; classes++; return 66; }
static long id(const char* n) { if (!strcmp(n, "f")) return 55; thrown++; pending = 78; return 0; }
static long id_of(void* e, long k, const char* n, const char* s) { if (k != 66) bad++; return id(n); }
static long static_id(void* e, long k, const char* n, const char* s) { if (k != 44) bad++; return id(n); }
#define G(N, T, O, X) static T g##N(void* e, void* o, long f) { if (o != (void*)(O) || f != 55) bad++; calls++; return X; }
G(95, long, OBJ, 95) G(96, long, OBJ, 0x701) G(100, long, OBJ, 0x1ffffff9cL) G(101, long, OBJ, 5000000000LL) G(102, float, OBJ, 102.5f) G(103, double, OBJ, 103.25)
G(145, long, 44, 145) G(150, long, 44, 0x1ffffff6aL) G(151, long, 44, 5000000001LL)
#define W(N, O, T, X) static long w##N(void* e, void* o, long f, T v) { if (o != (void*)(O) || f != 55 || v != (X)) bad++; calls++; written |= 1L << (N - 104); return 0; }
#define WO(N, O) static long w##N(void* e, void* o, long f, void* v) { if (o != (void*)(O) || f != 55 || (v && v != OBJ)) bad++; calls++; written |= 1L << (N - 104); return 0; }
WO(104, OBJ) W(105, OBJ, unsigned char, 1) W(106, OBJ, signed char, -2) W(107, OBJ, unsigned short, 3) W(108, OBJ, short, 4) W(109, OBJ, int, -5) W(110, OBJ, long, 5000000000LL) W(111, OBJ, float, 1.5f) W(112, OBJ, double, 2.25)
WO(154, 44) W(155, 44, unsigned char, 1) W(156, 44, signed char, -2) W(157, 44, unsigned short, 3) W(158, 44, short, 4) W(159, 44, int, -5) W(160, 44, long, 5000000000LL) W(161, 44, float, 1.5f) W(162, 44, double, 2.25)
static long length(void* e, void* a) { return a == OBJ ? 7 : 0; }
int main(int c, char** v) {
  void* h = dlopen(v[1], RTLD_NOW); if (!h) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  void* t[256] = {0};
  t[6] = find; t[14] = throw_new; t[15] = occurred; t[16] = describe; t[17] = clear; t[23] = drop; t[31] = class_of; t[94] = id_of; t[144] = static_id; t[171] = length;
  t[95] = g95; t[96] = g96; t[100] = g100; t[101] = g101; t[102] = g102; t[103] = g103; t[145] = g145; t[150] = g150; t[151] = g151;
  t[104] = w104; t[105] = w105; t[106] = w106; t[107] = w107; t[108] = w108; t[109] = w109; t[110] = w110; t[111] = w111; t[112] = w112;
  t[154] = w154; t[155] = w155; t[156] = w156; t[157] = w157; t[158] = w158; t[159] = w159; t[160] = w160; t[161] = w161; t[162] = w162;
  void* tp = t; void* env = &tp;
  int (*arr)(void*, void*) = dlsym(h, "p_length");
  if (arr(env, OBJ) != 7) return 1;
  int (*read)(void*, void*, long) = dlsym(h, "p_read");
  int r = read(env, OBJ, 44);
  if (r != 42 || bad || calls != 10 || classes || thrown) { fprintf(stderr, "read %d bad %ld calls %ld classes %ld thrown %ld %s\n", r, bad, calls, classes, thrown, message); return 2; }
  calls = 0;
  int (*refused)(void*, void*, long, int) = dlsym(h, "p_refused");
  for (int i = 0; i <= 11; i++) {
    thrown = pending = 0;
    r = refused(env, OBJ, 44, i);
    if (r || bad || calls || classes || thrown != 1 || !pending) { fprintf(stderr, "refused %d: %d bad %ld calls %ld classes %ld thrown %ld\n", i, r, bad, calls, classes, thrown); return 3; }
    if (i == 0 && strcmp(message, "the type I of the field f is not that of an object")) { fprintf(stderr, "%s\n", message); return 4; }
  }
  pending = thrown = 0;
  int (*write)(void*, void*, long) = dlsym(h, "p_write");
  r = write(env, OBJ, 44);
  if (r != 42 || bad || calls != 20 || classes || thrown || written != (0x1ffL | 0x1ffL << 50)) { fprintf(stderr, "write %d bad %ld calls %ld classes %ld thrown %ld written %lx\n", r, bad, calls, classes, thrown, written); return 5; }
  calls = 0;
  int (*kept)(void*, void*, long, int) = dlsym(h, "p_kept");
  for (int i = 0; i <= 8; i++) {
    thrown = described = 0;
    r = kept(env, OBJ, 44, i);
    if (r || bad || calls || classes || thrown != 1 || described != 1 || pending) { fprintf(stderr, "kept %d: %d bad %ld calls %ld classes %ld thrown %ld described %ld\n", i, r, bad, calls, classes, thrown, described); return 6; }
    if (i == 0 && strcmp(message, "the field f of the type Ljava/lang/Object; does not take the value (int)")) { fprintf(stderr, "%s\n", message); return 7; }
  }
  return 42;
}`
	cPath := filepath.Join(dir, "loader.c")
	if err := os.WriteFile(cPath, []byte(loader), 0o644); err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(dir, "loader")
	if out, err := exec.Command(gcc, cPath, "-ldl", "-o", ld).CombinedOutput(); err != nil {
		t.Fatalf("gcc loader: %v\n%s", err, out)
	}
	cmd := exec.Command(ld, soPath)
	out, _ := cmd.CombinedOutput()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Fatalf("fields = %d, want 42 (out=%q)", code, out)
	}
}

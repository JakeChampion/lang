package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// The calls of std/jni that find a method by name put each typed argument
// in its jvalue slot, use the table entry of the result, and release what
// they make. A call whose arguments or result do not fit the signature
// throws an IllegalArgumentException and does not reach the method.
func TestStdJNITypedCalls(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not on PATH")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("host is not amd64")
	}
	src := `import "std/jni";

const EVERY: string = "(Ljava/lang/String;[IZIJFDBSC)";

function values(o: jni.Object): jni.Value[] {
  [jni.Ref(o), jni.Ref(jni.null()), jni.Bool(true), jni.Int(-2), jni.Long(5000000000i64), jni.Float(1.5f32), jni.Double(2.25), jni.Int(3), jni.Int(4), jni.Int(5)]
}

pub function p_fits(j: usize, o: usize, k: usize): i32 {
  let (e, obj, class) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o), jni.class_from_raw(k)) };
  let v = values(obj);
  if jni.call_object(e, obj, "m", EVERY + "Ljava/lang/String;", v).raw() != 36 as usize { return 1; }
  if jni.call_object(e, obj, "m", EVERY + "[I", v).raw() != 36 as usize { return 2; }
  if !jni.call_boolean(e, obj, "m", EVERY + "Z", v) { return 3; }
  if jni.call_char(e, obj, "m", EVERY + "C", v) != 45 { return 4; }
  if jni.call_int(e, obj, "m", EVERY + "I", v) != 51 { return 5; }
  if jni.call_long(e, obj, "m", EVERY + "J", v) != 5000000000i64 { return 6; }
  if jni.call_float(e, obj, "m", EVERY + "F", v) != 57.5f32 { return 7; }
  if jni.call_double(e, obj, "m", EVERY + "D", v) != 60.25 { return 8; }
  if !jni.call_void(e, obj, "m", EVERY + "V", v) { return 9; }
  if !jni.call_super(e, obj, class, "m", EVERY + "V", v) { return 10; }
  if jni.new_object(e, class, EVERY + "V", v).raw() != 30 as usize { return 11; }
  if jni.call_static_object(e, class, "m", EVERY + "Ljava/lang/String;", v).raw() != 116 as usize { return 12; }
  if !jni.call_static_boolean(e, class, "m", EVERY + "Z", v) { return 13; }
  if jni.call_static_int(e, class, "m", EVERY + "I", v) != 131 { return 14; }
  if jni.call_static_long(e, class, "m", EVERY + "J", v) != 5000000000i64 { return 15; }
  42
}

// Call number i of those that do not fit. Each gives 0 in place of a result.
pub function p_refused(j: usize, o: usize, k: usize, i: i32): i32 {
  let (e, obj, class) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o), jni.class_from_raw(k)) };
  match i {
    0 => jni.call_object(e, obj, "m", "(Ljava/lang/Object;)Ljava/lang/Object;", [jni.Int(4194304)]).raw() as i32,
    1 => jni.call_object(e, obj, "m", "(I)Ljava/lang/Object;", [jni.Ref(obj)]).raw() as i32,
    2 => jni.call_int(e, obj, "m", "(J)I", [jni.Int(1)]),
    3 => jni.call_int(e, obj, "m", "(I)I", [jni.Long(1i64)]),
    4 => jni.call_int(e, obj, "m", "(D)I", [jni.Float(1.0f32)]),
    5 => jni.call_int(e, obj, "m", "(F)I", [jni.Double(1.0)]),
    6 => jni.call_int(e, obj, "m", "(I)I", [jni.Bool(true)]),
    7 => jni.call_int(e, obj, "m", "([I)I", [jni.Int(1)]),
    8 => jni.call_int(e, obj, "m", "(II)I", [jni.Int(1)]),
    9 => jni.call_int(e, obj, "m", "(I)I", [jni.Int(1), jni.Int(2)]),
    10 => jni.call_int(e, obj, "m", "()I", [jni.Int(1)]),
    11 => jni.call_int(e, obj, "m", "()J", []),
    12 => jni.call_object(e, obj, "m", "()I", []).raw() as i32,
    13 => jni.call_int(e, obj, "m", "", []),
    14 => jni.call_int(e, obj, "m", "(", []),
    15 => jni.call_int(e, obj, "m", "()", []),
    16 => jni.call_int(e, obj, "m", "(Ljava/lang/Object", [jni.Ref(obj)]),
    17 => jni.call_static_int(e, class, "m", "(I)I", []),
    18 => jni.new_object(e, class, "(I)V", []).raw() as i32,
    19 => jni.call_float(e, obj, "m", "()D", []) as i32,
    20 => jni.call_double(e, obj, "m", "()F", []) as i32,
    _ => if jni.call_boolean(e, obj, "m", "()I", []) { 1 } else { 0 },
  }
}

// A void call reports the refusal in the log, and gives false.
pub function p_refused_void(j: usize, o: usize): i32 {
  let (e, obj) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o)) };
  if jni.call_void(e, obj, "m", "(I)V", []) { 1 } else { 0 }
}

pub function p_churn(j: usize, o: usize, n: i32): i64 {
  let (e, obj) = unsafe { (jni.env_from_raw(j), jni.object_from_raw(o)) };
  let sum = 0;
  for i in 0..n {
    sum += jni.call_int(e, obj, "m", EVERY + "I", values(obj));
  }
  let before: i64 = __heap_bump_bytes();
  for i in 0..n {
    sum += jni.call_int(e, obj, "m", EVERY + "I", values(obj));
  }
  if sum == 0 { return -1i64; }
  __heap_bump_bytes() - before
}

function main(): i32 { 0 }`
	so := selfHostSharedX86(t, src, "p_fits", "p_refused", "p_refused_void", "p_churn")
	dir := t.TempDir()
	soPath := filepath.Join(dir, "libfern.so")
	if err := os.WriteFile(soPath, so, 0o755); err != nil {
		t.Fatal(err)
	}
	loader := `#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
#include <stdint.h>
static long calls, bad, thrown, described, classes, pending;
static char message[512];
typedef union { uint8_t z; int32_t i; int64_t j; float f; double d; void* l; } V;
static void* OBJ = (void*)0x1234;
static void args(const V* a) {
  calls++;
  if (a[0].l != OBJ || a[1].l || a[2].z != 1 || a[3].i != -2 || a[4].j != 5000000000LL || a[5].f != 1.5f || a[6].d != 2.25 || a[7].i != 3 || a[8].i != 4 || a[9].i != 5) bad++;
}
static long find(void* e, const char* n) { if (strcmp(n, "java/lang/IllegalArgumentException")) bad++; classes++; return 99; }
static long throw_new(void* e, long k, const char* m) { if (k != 99) bad++; thrown++; pending = 77; snprintf(message, sizeof message, "%s", m); return 0; }
static long occurred(void* e) { return pending; }
static long clear(void* e) { pending = 0; return 0; }
static long describe(void* e) { described++; pending = 0; return 0; }
static long drop(void* e, long r) { if (r == 99 || r == 66) classes--; return 0; }
static long class_of(void* e, void* o) { if (o != OBJ) bad++; classes++; return 66; }
static long id(void* e, long k, const char* n, const char* s) { return 55; }
#define R(N, T, X) static T f##N(void* e, void* o, long m, const V* a) { if (m != 55) bad++; args(a); return X; }
R(36, long, 36) R(39, long, 0x701) R(45, long, 0x1002d) R(51, long, 51) R(54, long, 5000000000LL) R(57, float, 57.5f) R(60, double, 60.25) R(63, long, 0)
R(30, long, 30) R(116, long, 116) R(119, long, 0x701) R(131, long, 131) R(134, long, 5000000000LL)
static long f93(void* e, void* o, long k, long m, const V* a) { if (k != 44 || m != 55) bad++; args(a); return 0; }
int main(int c, char** v) {
  void* h = dlopen(v[1], RTLD_NOW); if (!h) { fprintf(stderr, "%s\n", dlerror()); return 100; }
  void* t[256] = {0};
  t[6] = find; t[14] = throw_new; t[15] = occurred; t[16] = describe; t[17] = clear; t[23] = drop; t[31] = class_of; t[33] = id; t[113] = id;
  t[36] = f36; t[39] = f39; t[45] = f45; t[51] = f51; t[54] = f54; t[57] = f57; t[60] = f60; t[63] = f63; t[30] = f30; t[93] = f93;
  t[116] = f116; t[119] = f119; t[131] = f131; t[134] = f134;
  void* tp = t; void* env = &tp;
  int (*fits)(void*, void*, long) = dlsym(h, "p_fits");
  int r = fits(env, OBJ, 44);
  if (r != 42 || bad || calls != 15 || classes || thrown) { fprintf(stderr, "fits %d bad %ld calls %ld classes %ld thrown %ld %s\n", r, bad, calls, classes, thrown, message); return 1; }
  calls = 0;
  int (*refused)(void*, void*, long, int) = dlsym(h, "p_refused");
  for (int i = 0; i <= 21; i++) {
    thrown = pending = 0;
    r = refused(env, OBJ, 44, i);
    if (r || bad || calls || classes || thrown != 1 || !pending) { fprintf(stderr, "refused %d: %d bad %ld calls %ld classes %ld thrown %ld\n", i, r, bad, calls, classes, thrown); return 2; }
    if (i == 0 && strcmp(message, "m(Ljava/lang/Object;)Ljava/lang/Object; does not fit the call: the arguments are (int), and the result type must start with one of L[")) { fprintf(stderr, "%s\n", message); return 3; }
  }
  pending = 0;
  int (*refused_void)(void*, void*) = dlsym(h, "p_refused_void");
  if (refused_void(env, OBJ) || calls || described != 1 || pending || classes) return 4;
  long (*churn)(void*, void*, int) = dlsym(h, "p_churn");
  long grew = churn(env, OBJ, 1000);
  if (grew) { fprintf(stderr, "1000 calls grew the heap by %ld bytes\n", grew); return 5; }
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
		t.Fatalf("typed calls = %d, want 42 (out=%q)", code, out)
	}
}

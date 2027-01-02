package e2ecompiler

import "testing"

const runtimeStringClassSrc = `import "std/filesystem";
import "std/i32";
import "std/process";

function main(): i32 {
    let path: string = "/tmp/fern_string_class_test.txt";
    match (filesystem.write(path, "abcdefgh")) {
        Ok(_) => {},
        Err(_) => { return 1; }
    }
    match (filesystem.read(path)) {
        Ok(s) => { if (s != "abcdefgh") { return 2; } },
        Err(_) => { return 3; }
    }
    let _ = filesystem.remove(path);
    match (filesystem.read("/proc/self/stat")) {
        Ok(s) => { if (s.len() == 0) { return 4; } },
        Err(_) => { return 5; }
    }
    match (process.variable("FERN_STRING_CLASS_PROBE")) {
        Some(v) => { if (v != "abcdefgh") { return 6; } },
        None => { return 7; }
    }
    let pre: string = "";
    let i: i32 = 0;
    while (i < 8) {
        pre = pre + "p";
        match (filesystem.make_temporary_directory(pre)) {
            Ok(d) => { let _ = filesystem.remove_directory(d); },
            Err(_) => { return 8; }
        }
        i = i + 1;
    }
    return 42;
}`

func TestSelfHostRuntimeStringsFreeAtTheirClass(t *testing.T) {
	cli := buildSelfHostCLI(t)
	t.Setenv("FERN_STRING_CLASS_PROBE", "abcdefgh")
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, runtimeStringClassSrc, target, "FERN_LEAKCHECK=1")
			if code != 42 {
				t.Fatalf("exited %d, want 42\n%s", code, stderr)
			}
			allocs, frees, live := parseLeakcheck(t, target, stderr)
			if allocs != frees || live != 0 {
				t.Errorf("allocs=%d frees=%d live_bytes=%d: a runtime string was freed at a smaller class than its block", allocs, frees, live)
			}
		})
	}
}

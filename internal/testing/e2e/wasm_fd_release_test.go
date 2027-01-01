package e2e

import (
	"strings"
	"testing"
)

const wasmFdReleaseProgram = `
import "std/filesystem";
import "std/i32";
import "std/io";

function round(i: i32): i32 {
    let s: string = "line " + i.to_string() + "\n";
    let wrote: i32 = match (filesystem.write("f.txt", s)) { Ok(_) => 1, Err(_) => 0 };
    if (wrote == 0) { return 1; }
    let got: i32 = match (filesystem.read("f.txt")) { Ok(t) => t.len(), Err(_) => 0 - 1 };
    if (got != s.len()) { return 2; }
    let gotb: i32 = match (filesystem.read_bytes("f.txt")) { Ok(b) => b.len(), Err(_) => 0 - 1 };
    if (gotb != s.len()) { return 3; }
    match (filesystem.writer("w.txt")) {
        Ok(w) => {
            match (w.write("x")) { Err(_) => { return 4; }, Ok(_) => {} }
            match (w.close()) { Err(_) => { return 4; }, Ok(_) => {} }
        },
        Err(_) => { return 4; }
    }
    match (filesystem.appender("w.txt")) {
        Ok(w) => {
            match (w.write("y")) { Err(_) => { return 5; }, Ok(_) => {} }
            match (w.close()) { Err(_) => { return 5; }, Ok(_) => {} }
        },
        Err(_) => { return 5; }
    }
    match (filesystem.reader("w.txt")) {
        Ok(r) => {
            match (io.read_line(r)) { Ok(Some(l)) => { if (l != "xy") { return 6; } }, _ => { return 6; } }
            match (r.close()) { Err(_) => { return 6; }, Ok(_) => {} }
        },
        Err(_) => { return 6; }
    }
    let n: i32 = match (filesystem.entries(".")) { Ok(es) => es.len(), Err(_) => 0 - 1 };
    if (n < 2) { return 7; }
    let isf: bool = match (filesystem.metadata("f.txt")) { Ok(st) => st.is_file, Err(_) => false };
    if (!isf) { return 8; }
    return 0;
}

function main(): i32 {
    let i: i32 = 0;
    while (i < 200) {
        let r: i32 = round(i);
        if (r != 0) { write("FAIL " + r.to_string() + " at round " + i.to_string()); return r; }
        i = i + 1;
    }
    write("fds-released");
    return 0;
}
`

func TestWASMPreview1FileBuiltinsReleaseDescriptors(t *testing.T) {
	stdout, stderr, _, _ := runWasmInDirOpts(t, wasmFdReleaseProgram, nil, runOpts{fdLimit: 64})
	if !strings.Contains(stdout, "fds-released") {
		t.Fatalf("stdout %q stderr %q; want fds-released", stdout, stderr)
	}
}

func TestWASMFileBuiltinsReleaseDescriptors(t *testing.T) {
	stdout, stderr, _ := runCLIComponent(t, wasmFdReleaseProgram, runOpts{workDir: t.TempDir(), fdLimit: 64})
	if !strings.Contains(stdout, "fds-released") {
		t.Fatalf("stdout %q stderr %q; want fds-released", stdout, stderr)
	}
}
